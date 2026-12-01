package proxy

import (
	"encoding/json"
	"net/http"
	"runtime"
	"strconv"
	"time"

	"antigravity-mobile/internal/logx"
)

const (
	defaultDiagnosticLogLines = 120
	maxDiagnosticLogLines     = 300
)

// GatewayDiagnosticLogsResponse is returned by GET /gateway/diagnostics/logs.
type GatewayDiagnosticLogsResponse struct {
	GatewayVersion    string   `json:"gateway_version"`
	GatewayID         string   `json:"gateway_id,omitempty"`
	GatewayName       string   `json:"gateway_name,omitempty"`
	OS                string   `json:"os"`
	Arch              string   `json:"arch"`
	UptimeSec         int64    `json:"uptime_sec"`
	UpstreamConnected bool     `json:"upstream_connected"`
	UpstreamReason    string   `json:"upstream_reason,omitempty"`
	TotalBuffered     int      `json:"total_buffered"`
	Lines             []string `json:"lines"`
	GeneratedAt       string   `json:"generated_at"`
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

	lines, totalBuffered := logx.DefaultRingBuffer().RecentSanitizedLines(limit)

	cur := p.insp.Current()
	upstreamConnected := cur != nil && cur.IsHealthy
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
