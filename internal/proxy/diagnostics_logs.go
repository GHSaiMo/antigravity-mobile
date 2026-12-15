package proxy

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/logx"
)

const (
	defaultDiagnosticLogLines     = 120
	maxDiagnosticLogLines         = 300
	defaultDiagnosticClientLimit  = 5
	maxDiagnosticClientLimit      = 20
	maxStoredClientReports        = 20
	maxClientReportRequestBytes   = 128 * 1024
	maxClientReportBatchSize      = 5
	maxClientReportSummaryBytes   = 24 * 1024
	maxClientReportRecentLogLines = 80
	maxClientReportLogLineBytes   = 512
)

// ClientDiagnosticReport stores a sanitized crash, hang, or abnormal-exit report uploaded
// by a mobile/web client on its next launch so diagnostics survive crashes and can be exported
// from any client connected to the user's gateway.
type ClientDiagnosticReport struct {
	ID         string   `json:"id"`
	ReceivedAt string   `json:"received_at"`
	CreatedAt  string   `json:"created_at,omitempty"`
	Platform   string   `json:"platform"`
	OSVersion  string   `json:"os_version,omitempty"`
	Device     string   `json:"device,omitempty"`
	AppVersion string   `json:"app_version,omitempty"`
	Kind       string   `json:"kind"`
	Title      string   `json:"title,omitempty"`
	Screen     string   `json:"screen,omitempty"`
	MainThread *bool    `json:"main_thread,omitempty"`
	Summary    string   `json:"summary"`
	RecentLogs []string `json:"recent_logs,omitempty"`
}

// GatewayDiagnosticLogsResponse is returned by GET /gateway/diagnostics/logs.
type GatewayDiagnosticLogsResponse struct {
	GatewayVersion    string                   `json:"gateway_version"`
	GatewayID         string                   `json:"gateway_id,omitempty"`
	GatewayName       string                   `json:"gateway_name,omitempty"`
	OS                string                   `json:"os"`
	Arch              string                   `json:"arch"`
	UptimeSec         int64                    `json:"uptime_sec"`
	UpstreamConnected bool                     `json:"upstream_connected"`
	UpstreamReason    string                   `json:"upstream_reason,omitempty"`
	TotalBuffered     int                      `json:"total_buffered"`
	Lines             []string                 `json:"lines"`
	ClientReports     []ClientDiagnosticReport `json:"client_reports,omitempty"`
	GeneratedAt       string                   `json:"generated_at"`
}

type clientReportStore struct {
	mu      sync.Mutex
	loaded  bool
	path    string
	reports []ClientDiagnosticReport // newest first
}

var defaultClientReportStore = &clientReportStore{}

func clientReportsFilePath() string {
	return filepath.Join(config.GetDataDir(), "diagnostics", "client_reports.json")
}

func (s *clientReportStore) ensureLoadedLocked() {
	want := clientReportsFilePath()
	if s.loaded && s.path == want {
		return
	}
	s.path = want
	s.loaded = true
	s.reports = nil

	data, err := os.ReadFile(want)
	if err != nil || len(data) == 0 {
		return
	}
	var parsed []ClientDiagnosticReport
	if err := json.Unmarshal(data, &parsed); err != nil {
		return
	}
	if len(parsed) > maxStoredClientReports {
		parsed = parsed[:maxStoredClientReports]
	}
	s.reports = parsed
}

func (s *clientReportStore) saveLocked() error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.reports, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "client_reports-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, s.path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

func sanitizeMultilineDiagnosticText(raw string, maxBytes int) string {
	if raw == "" {
		return ""
	}
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	var sb strings.Builder
	for i, line := range lines {
		clean := logx.SanitizeDiagnosticLine(line)
		if i > 0 {
			sb.WriteByte('\n')
		}
		if maxBytes > 0 && sb.Len()+len(clean) > maxBytes {
			rem := maxBytes - sb.Len()
			if rem > 0 {
				sb.WriteString(truncateDiagnosticUTF8(clean, rem))
			}
			sb.WriteString("\n…(truncated)")
			break
		}
		sb.WriteString(clean)
	}
	return strings.TrimSpace(sb.String())
}

func truncateDiagnosticUTF8(s string, maxBytes int) string {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	out := s[:maxBytes]
	for len(out) > 0 {
		r, size := utf8.DecodeLastRuneInString(out)
		if r == utf8.RuneError && size == 1 {
			out = out[:len(out)-1]
			continue
		}
		break
	}
	return out
}

func sanitizeShortField(s string, maxLen int) string {
	clean := strings.TrimSpace(logx.SanitizeDiagnosticLine(strings.ReplaceAll(strings.ReplaceAll(s, "\r", " "), "\n", " ")))
	if maxLen > 0 && len(clean) > maxLen {
		clean = truncateDiagnosticUTF8(clean, maxLen)
	}
	return clean
}

func randomReportID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err == nil {
		return "cr_" + hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("cr_%d", time.Now().UnixNano())
}

func normalizeClientDiagnosticReport(in ClientDiagnosticReport, now time.Time) (ClientDiagnosticReport, bool) {
	summary := sanitizeMultilineDiagnosticText(in.Summary, maxClientReportSummaryBytes)
	logs := make([]string, 0, min(len(in.RecentLogs), maxClientReportRecentLogLines))
	startIdx := 0
	if len(in.RecentLogs) > maxClientReportRecentLogLines {
		startIdx = len(in.RecentLogs) - maxClientReportRecentLogLines
	}
	for _, line := range in.RecentLogs[startIdx:] {
		clean := sanitizeShortField(line, maxClientReportLogLineBytes)
		if clean != "" {
			logs = append(logs, clean)
		}
	}
	title := sanitizeShortField(in.Title, 180)
	if summary == "" && len(logs) == 0 && title == "" {
		return ClientDiagnosticReport{}, false
	}

	id := sanitizeShortField(in.ID, 96)
	if id == "" {
		id = randomReportID()
	}
	platform := sanitizeShortField(in.Platform, 32)
	if platform == "" {
		platform = "unknown"
	}
	kind := strings.ToLower(sanitizeShortField(in.Kind, 32))
	if kind == "" {
		kind = "crash"
	}
	receivedAt := now.UTC().Format(time.RFC3339)
	createdAt := sanitizeShortField(in.CreatedAt, 64)
	if createdAt == "" {
		createdAt = receivedAt
	}

	return ClientDiagnosticReport{
		ID:         id,
		ReceivedAt: receivedAt,
		CreatedAt:  createdAt,
		Platform:   platform,
		OSVersion:  sanitizeShortField(in.OSVersion, 64),
		Device:     sanitizeShortField(in.Device, 80),
		AppVersion: sanitizeShortField(in.AppVersion, 64),
		Kind:       kind,
		Title:      title,
		Screen:     sanitizeShortField(in.Screen, 64),
		MainThread: in.MainThread,
		Summary:    summary,
		RecentLogs: logs,
	}, true
}

func (s *clientReportStore) Add(incoming []ClientDiagnosticReport) ([]ClientDiagnosticReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()

	now := time.Now()
	saved := make([]ClientDiagnosticReport, 0, len(incoming))
	for _, raw := range incoming {
		norm, ok := normalizeClientDiagnosticReport(raw, now)
		if !ok {
			continue
		}
		filtered := s.reports[:0]
		for _, existing := range s.reports {
			if existing.ID != norm.ID {
				filtered = append(filtered, existing)
			}
		}
		s.reports = append([]ClientDiagnosticReport{norm}, filtered...)
		if len(s.reports) > maxStoredClientReports {
			s.reports = s.reports[:maxStoredClientReports]
		}
		saved = append(saved, norm)
	}
	if len(saved) == 0 {
		return nil, nil
	}
	if err := s.saveLocked(); err != nil {
		return saved, err
	}
	return saved, nil
}

func (s *clientReportStore) List(limit int) []ClientDiagnosticReport {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()

	if limit <= 0 || len(s.reports) == 0 {
		return nil
	}
	if limit > len(s.reports) {
		limit = len(s.reports)
	}
	out := make([]ClientDiagnosticReport, limit)
	for i := 0; i < limit; i++ {
		r := s.reports[i]
		r.Title = sanitizeShortField(r.Title, 180)
		r.Summary = sanitizeMultilineDiagnosticText(r.Summary, maxClientReportSummaryBytes)
		if len(r.RecentLogs) > 0 {
			cleanLogs := make([]string, len(r.RecentLogs))
			for j, l := range r.RecentLogs {
				cleanLogs[j] = sanitizeShortField(l, maxClientReportLogLineBytes)
			}
			r.RecentLogs = cleanLogs
		}
		out[i] = r
	}
	return out
}

func (p *Proxy) handleClientDiagnosticReports(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		limit := defaultDiagnosticClientLimit
		if raw := r.URL.Query().Get("limit"); raw != "" {
			if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
				limit = parsed
			}
		}
		if limit > maxDiagnosticClientLimit {
			limit = maxDiagnosticClientLimit
		}
		reports := defaultClientReportStore.List(limit)
		if reports == nil {
			reports = []ClientDiagnosticReport{}
		}
		data, err := json.Marshal(map[string]any{
			"reports": reports,
			"count":   len(reports),
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)

	case http.MethodPost:
		body, err := io.ReadAll(io.LimitReader(r.Body, maxClientReportRequestBytes+1))
		if err != nil {
			http.Error(w, "failed to read request body", http.StatusBadRequest)
			return
		}
		if len(body) > maxClientReportRequestBytes {
			http.Error(w, "diagnostic report payload too large", http.StatusRequestEntityTooLarge)
			return
		}
		var incoming []ClientDiagnosticReport
		var batch struct {
			Reports []ClientDiagnosticReport `json:"reports"`
		}
		if err := json.Unmarshal(body, &batch); err == nil && len(batch.Reports) > 0 {
			incoming = batch.Reports
		} else {
			var single ClientDiagnosticReport
			if err := json.Unmarshal(body, &single); err != nil {
				http.Error(w, "invalid diagnostic report json", http.StatusBadRequest)
				return
			}
			incoming = []ClientDiagnosticReport{single}
		}
		if len(incoming) > maxClientReportBatchSize {
			incoming = incoming[:maxClientReportBatchSize]
		}
		saved, saveErr := defaultClientReportStore.Add(incoming)
		if saveErr != nil {
			slog.Warn("[DiagClient] failed to persist client report", "err", saveErr)
			http.Error(w, "failed to persist diagnostic report", http.StatusInternalServerError)
			return
		}
		ids := make([]string, 0, len(saved))
		for _, rep := range saved {
			ids = append(ids, rep.ID)
			mt := "unknown"
			if rep.MainThread != nil {
				if *rep.MainThread {
					mt = "true"
				} else {
					mt = "false"
				}
			}
			slog.Warn("[DiagClient] archived client report",
				"id", rep.ID,
				"platform", rep.Platform,
				"kind", rep.Kind,
				"screen", rep.Screen,
				"mainThread", mt,
				"app", rep.AppVersion,
				"title", rep.Title,
			)
		}
		data, err := json.Marshal(map[string]any{
			"ok":    true,
			"saved": len(saved),
			"ids":   ids,
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func (p *Proxy) handleDiagnosticLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	limit := defaultDiagnosticLogLines
	if raw := r.URL.Query().Get("lines"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	if limit > maxDiagnosticLogLines {
		limit = maxDiagnosticLogLines
	}

	reportLimit := defaultDiagnosticClientLimit
	if raw := r.URL.Query().Get("reports"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed >= 0 {
			reportLimit = parsed
		}
	}
	if reportLimit > maxDiagnosticClientLimit {
		reportLimit = maxDiagnosticClientLimit
	}

	lines, totalBuffered := logx.DefaultRingBuffer().RecentSanitizedLines(limit)
	clientReports := defaultClientReportStore.List(reportLimit)

	var upstreamConnected bool
	if p.insp != nil {
		if cur := p.insp.Current(); cur != nil && cur.IsHealthy {
			upstreamConnected = true
		}
	}
	upstreamReason := ""
	if !upstreamConnected {
		upstreamReason = p.upstreamFailureReason()
	}

	gwID, gwName := p.GatewayIdentity()
	p.mu.RLock()
	gwVersion := p.gatewayVersion
	p.mu.RUnlock()

	uptime := int64(0)
	if !p.startTime.IsZero() {
		uptime = int64(time.Since(p.startTime).Seconds())
		if uptime < 0 {
			uptime = 0
		}
	}

	resp := GatewayDiagnosticLogsResponse{
		GatewayVersion:    gwVersion,
		GatewayID:         gwID,
		GatewayName:       gwName,
		OS:                runtime.GOOS,
		Arch:              runtime.GOARCH,
		UptimeSec:         uptime,
		UpstreamConnected: upstreamConnected,
		UpstreamReason:    upstreamReason,
		TotalBuffered:     totalBuffered,
		Lines:             lines,
		ClientReports:     clientReports,
		GeneratedAt:       time.Now().Format(time.RFC3339),
	}

	data, err := json.Marshal(resp)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
