package proxy

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	translationLogMaxMemoryEntries = 250
	translationLogCompactThreshold = 500
	translationLogMaxSamples       = 3
	translationLogSampleMaxRunes   = 120
	translationLogMaxErrorRunes    = 280
)

var translationLogSeq atomic.Uint64

// TranslationLogSample stores a short source -> translated preview for diagnostics.
type TranslationLogSample struct {
	Source     string `json:"source"`
	Translated string `json:"translated,omitempty"`
}

// TranslationLogEntry captures one translation invocation or cache-hit event,
// explicitly recording which client and UI/gateway module triggered it.
type TranslationLogEntry struct {
	ID               string                 `json:"id"`
	Timestamp        string                 `json:"timestamp"`
	Client           string                 `json:"client"`         // "web" | "ios" | "gateway"
	Module           string                 `json:"module"`         // exact trigger site e.g. "ios.thought_expand", "web.tool_title_expand", "gateway.title_auto"
	Category         string                 `json:"category"`       // "title" | "step_plan" | "focus" | "step_detail"
	Kind             string                 `json:"kind,omitempty"` // item kind(s) e.g. "thought", "tool_title", "tool_body"
	CascadeID        string                 `json:"cascadeId,omitempty"`
	TargetLang       string                 `json:"targetLang,omitempty"`
	EngineMode       string                 `json:"engineMode,omitempty"`
	Provider         string                 `json:"provider,omitempty"`
	Model            string                 `json:"model,omitempty"`
	Status           string                 `json:"status"` // "ok" | "fallback_ok" | "cache_hit" | "skipped" | "error"
	Requested        int                    `json:"requested"`
	CacheHits        int                    `json:"cacheHits"`
	Translated       int                    `json:"translated"`
	DurationMs       int64                  `json:"durationMs"`
	LLMCalls         int                    `json:"llmCalls,omitempty"`
	PromptTokens     int                    `json:"promptTokens,omitempty"`
	CompletionTokens int                    `json:"completionTokens,omitempty"`
	ReasoningTokens  int                    `json:"reasoningTokens,omitempty"`
	CachedTokens     int                    `json:"cachedTokens,omitempty"`
	Force            bool                   `json:"force,omitempty"`
	Error            string                 `json:"error,omitempty"`
	Samples          []TranslationLogSample `json:"samples,omitempty"`
}

type TranslationLogsResponse struct {
	OK       bool                  `json:"ok"`
	Count    int                   `json:"count"`
	Total    int                   `json:"total"`
	LogPath  string                `json:"logPath,omitempty"`
	ByModule map[string]int        `json:"byModule,omitempty"`
	ByStatus map[string]int        `json:"byStatus,omitempty"`
	Entries  []TranslationLogEntry `json:"entries"`
}

type translationLogStore struct {
	mu        sync.Mutex
	closed    bool
	loaded    bool
	path      string
	diskLines int
	entries   []TranslationLogEntry // chronological oldest -> newest
}

func (s *translationLogStore) close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
}

func translationLogsFilePath() string {
	return filepath.Join(filepath.Dir(aiAssistPrefsFilePath()), "translation_logs.jsonl")
}

func cleanTranslationLogSnippet(raw string, maxRunes int) string {
	trimmed := redactSensitiveForAI(raw)
	if trimmed == "" {
		return ""
	}
	normalized := strings.Join(strings.Fields(trimmed), " ")
	return truncateToMaxRunes(normalized, maxRunes)
}

func (s *translationLogStore) ensureLoadedLocked() {
	wantPath := translationLogsFilePath()
	if s.loaded && s.path == wantPath {
		return
	}
	s.path = wantPath
	s.entries = nil
	s.diskLines = 0
	s.loaded = true

	f, err := os.Open(wantPath)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 512*1024)
	var loaded []TranslationLogEntry
	lines := 0
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		lines++
		var entry TranslationLogEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}
		loaded = append(loaded, entry)
		if len(loaded) > translationLogMaxMemoryEntries {
			loaded = loaded[len(loaded)-translationLogMaxMemoryEntries:]
		}
	}
	s.entries = loaded
	s.diskLines = lines
}

func (s *translationLogStore) append(entry TranslationLogEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}

	s.ensureLoadedLocked()
	s.entries = append(s.entries, entry)
	if len(s.entries) > translationLogMaxMemoryEntries {
		s.entries = s.entries[len(s.entries)-translationLogMaxMemoryEntries:]
	}

	if s.path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(s.path), 0700)

	if s.diskLines+1 > translationLogCompactThreshold {
		if s.rewriteLocked() == nil {
			s.diskLines = len(s.entries)
		}
		return
	}

	line, err := json.Marshal(entry)
	if err != nil {
		return
	}
	f, err := os.OpenFile(s.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return
	}
	_, _ = f.Write(append(line, '\n'))
	_ = f.Close()
	s.diskLines++
}

func (s *translationLogStore) rewriteLocked() error {
	if s.path == "" {
		return nil
	}
	var sb strings.Builder
	for _, entry := range s.entries {
		b, err := json.Marshal(entry)
		if err != nil {
			continue
		}
		sb.Write(b)
		sb.WriteByte('\n')
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, []byte(sb.String()), 0600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func (s *translationLogStore) list(limit int, categoryFilter, moduleFilter, statusFilter string) ([]TranslationLogEntry, int, map[string]int, map[string]int, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()

	total := len(s.entries)
	byModule := make(map[string]int)
	byStatus := make(map[string]int)
	for _, e := range s.entries {
		if e.Module != "" {
			byModule[e.Module]++
		}
		if e.Status != "" {
			byStatus[e.Status]++
		}
	}

	catLower := strings.ToLower(strings.TrimSpace(categoryFilter))
	modLower := strings.ToLower(strings.TrimSpace(moduleFilter))
	stLower := strings.ToLower(strings.TrimSpace(statusFilter))

	if limit <= 0 {
		limit = 100
	}
	if limit > translationLogMaxMemoryEntries {
		limit = translationLogMaxMemoryEntries
	}

	out := make([]TranslationLogEntry, 0, min(limit, total))
	for i := len(s.entries) - 1; i >= 0 && len(out) < limit; i-- {
		e := s.entries[i]
		if catLower != "" && strings.ToLower(e.Category) != catLower {
			continue
		}
		if modLower != "" && !strings.Contains(strings.ToLower(e.Module), modLower) {
			continue
		}
		if stLower != "" && strings.ToLower(e.Status) != stLower {
			continue
		}
		out = append(out, e)
	}
	return out, total, byModule, byStatus, s.path
}

func (s *translationLogStore) clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	s.entries = nil
	s.diskLines = 0
	if s.path == "" {
		return nil
	}
	if err := os.Remove(s.path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func inferProviderLabel(mode, baseURL string) string {
	if isOpenAIMTMode(mode) {
		u, err := url.Parse(strings.TrimSpace(baseURL))
		if err == nil && u.Host != "" {
			return u.Host
		}
		return "OpenAI-MT"
	}
	if name := machineNames[mode]; name != "" {
		return name
	}
	switch normalizeAIAssistEngineMode(mode) {
	case AIAssistEngineGemini:
		return "Gemini API"
	case AIAssistEngineAnthropic:
		return "Anthropic"
	case AIAssistEngineOpenAI:
		u, err := url.Parse(strings.TrimSpace(baseURL))
		if err == nil && u.Host != "" {
			return u.Host
		}
		return "OpenAI-Compat"
	default:
		return "Antigravity"
	}
}

func (p *Proxy) activeTranslationEngineLogMeta(usedModel AIAssistModelInfo) (engineMode, provider, model string) {
	return p.translationSnapshot().logMeta(usedModel)
}

func (snap translationSnapshot) logMeta(usedModel AIAssistModelInfo) (engineMode, provider, model string) {
	engineMode = snap.mode
	provider = inferProviderLabel(engineMode, snap.base)
	if strings.TrimSpace(usedModel.Name) != "" {
		model = strings.TrimSpace(usedModel.Name)
	} else if strings.TrimSpace(usedModel.ID) != "" {
		model = strings.TrimSpace(usedModel.ID)
	} else if engineMode != AIAssistEngineBuiltin && (!isMachineMode(engineMode) || machineUsesModel(engineMode)) {
		model = strings.TrimSpace(snap.model)
	}
	return engineMode, provider, model
}

func (p *Proxy) activeAIAssistEngineLogMeta(usedModel AIAssistModelInfo) (engineMode, provider, model string) {
	return p.activeTranslationEngineLogMeta(usedModel)
}

func inferClientFromRequest(r *http.Request, explicit string) string {
	c := strings.ToLower(strings.TrimSpace(explicit))
	if c == "ios" || c == "web" || c == "desktop" || c == "android" || c == "gateway" {
		return c
	}
	if r != nil {
		ua := strings.ToLower(r.UserAgent())
		switch {
		case strings.Contains(ua, "multigravity") || strings.Contains(ua, "cfnetwork") || strings.Contains(ua, "darwin"):
			return "ios"
		case strings.Contains(ua, "okhttp") || strings.Contains(ua, "android"):
			return "android"
		case strings.Contains(ua, "mozilla") || strings.Contains(ua, "webkit") || strings.Contains(ua, "chrome") || strings.Contains(ua, "safari"):
			return "web"
		}
	}
	return "gateway"
}

func (p *Proxy) recordTranslationLog(entry TranslationLogEntry) {
	if p == nil {
		return
	}
	now := time.Now().UTC()
	if entry.ID == "" {
		entry.ID = fmt.Sprintf("tr-%d-%d", now.UnixMilli(), translationLogSeq.Add(1))
	}
	if entry.Timestamp == "" {
		entry.Timestamp = now.Format(time.RFC3339)
	}
	if entry.Client == "" {
		entry.Client = "gateway"
	}
	if entry.Module == "" {
		entry.Module = entry.Client + "." + entry.Category
	}
	if entry.CascadeID != "" {
		entry.CascadeID = shortCascadeID(entry.CascadeID)
	}
	if entry.EngineMode == "" || entry.Provider == "" {
		mode, prov, mdl := p.activeTranslationEngineLogMeta(AIAssistModelInfo{})
		if entry.EngineMode == "" {
			entry.EngineMode = mode
		}
		if entry.Provider == "" {
			entry.Provider = prov
		}
		if entry.Model == "" {
			entry.Model = mdl
		}
	}
	if entry.Error != "" {
		entry.Error = cleanTranslationLogSnippet(entry.Error, translationLogMaxErrorRunes)
	}
	if len(entry.Samples) > translationLogMaxSamples {
		entry.Samples = entry.Samples[:translationLogMaxSamples]
	}
	for i := range entry.Samples {
		entry.Samples[i].Source = cleanTranslationLogSnippet(entry.Samples[i].Source, translationLogSampleMaxRunes)
		entry.Samples[i].Translated = cleanTranslationLogSnippet(entry.Samples[i].Translated, translationLogSampleMaxRunes)
	}

	p.translationLogs.append(entry)

	// Emit concise gateway stderr/stdout log for errors and actual model calls so `mgy` logs are never silent.
	switch entry.Status {
	case "error":
		slog.Warn("[TranslateLog]",
			"module", entry.Module,
			"client", entry.Client,
			"category", entry.Category,
			"kind", entry.Kind,
			"cascade_id", entry.CascadeID,
			"provider", entry.Provider,
			"model", entry.Model,
			"lang", entry.TargetLang,
			"requested", entry.Requested,
			"cache_hits", entry.CacheHits,
			"translated", entry.Translated,
			"duration_ms", entry.DurationMs,
			"err", entry.Error,
		)
	case "ok", "fallback_ok":
		slog.Info("[TranslateLog]",
			"module", entry.Module,
			"client", entry.Client,
			"category", entry.Category,
			"kind", entry.Kind,
			"cascade_id", entry.CascadeID,
			"provider", entry.Provider,
			"model", entry.Model,
			"lang", entry.TargetLang,
			"status", entry.Status,
			"requested", entry.Requested,
			"cache_hits", entry.CacheHits,
			"translated", entry.Translated,
			"llm_calls", entry.LLMCalls,
			"prompt_tokens", entry.PromptTokens,
			"completion_tokens", entry.CompletionTokens,
			"reasoning_tokens", entry.ReasoningTokens,
			"cached_tokens", entry.CachedTokens,
			"duration_ms", entry.DurationMs,
		)
	}
}

// HandleAIAssistLogs serves GET and DELETE /gateway/ai-assist/logs for inspecting or clearing translation logs.
func (p *Proxy) HandleAIAssistLogs(w http.ResponseWriter, r *http.Request) {
	if p == nil {
		writeJSONError(w, "proxy unavailable", http.StatusServiceUnavailable)
		return
	}
	switch r.Method {
	case http.MethodGet:
		limit := 100
		if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil && n > 0 {
				limit = n
			}
		}
		entries, total, byModule, byStatus, logPath := p.translationLogs.list(
			limit,
			r.URL.Query().Get("category"),
			r.URL.Query().Get("module"),
			r.URL.Query().Get("status"),
		)
		writeJSONOK(w, TranslationLogsResponse{
			OK:       true,
			Count:    len(entries),
			Total:    total,
			LogPath:  logPath,
			ByModule: byModule,
			ByStatus: byStatus,
			Entries:  entries,
		})
	case http.MethodDelete:
		if err := p.translationLogs.clear(); err != nil {
			writeJSONError(w, "failed to clear translation logs: "+err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSONOK(w, map[string]any{"ok": true})
	default:
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
	}
}
