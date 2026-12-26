package cockpit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/logx"
)

const (
	QuotaWarmupModeSmart     = "smart"
	QuotaWarmupModeScheduled = "scheduled"

	// DefaultQuotaWarmupModelID targets the lightest model in the Gemini 5h shared quota pool
	// (MODEL_PLACEHOLDER_M527). Flash/Flash-Lite aliases (M198/M530) sit outside the 5h pool
	// and do NOT start the 5h countdown clock.
	DefaultQuotaWarmupModelID = "gemini-4-hydrogen-low"

	quotaWarmupConfigFilename = "quota_warmup_config.json"
	quotaWarmupStateFilename  = "quota_warmup_state.json"

	quotaWarmupPostTriggerCooldown = 10 * time.Minute
	quotaWarmupErrorCooldown       = 15 * time.Minute
	quotaWarmupScheduleWindowMin   = 5
	quotaWarmupMaxScheduledSlots   = 4
)

var (
	// ErrQuotaWarmupAlreadyRunning is returned when a manual trigger collides with an in-flight warmup.
	ErrQuotaWarmupAlreadyRunning = errors.New("quota warmup already running")
	// ErrQuotaWarmupUnavailable is returned when no local Antigravity language server is connected.
	ErrQuotaWarmupUnavailable = errors.New("antigravity upstream unavailable")
)

// QuotaWarmupConfig stores user opt-in settings for 5h rolling quota window auto-warmup.
// Default is always disabled so the gateway never contacts upstream unprompted.
type QuotaWarmupConfig struct {
	Enabled               bool     `json:"enabled"`
	Mode                  string   `json:"mode"`                     // "smart" | "scheduled"
	ActiveStart           string   `json:"active_start"`             // "HH:MM", default "07:30"
	ActiveEnd             string   `json:"active_end"`               // "HH:MM", default "20:00"
	ScheduledTimes        []string `json:"scheduled_times"`          // up to 4 "HH:MM" slots, default ["07:30","12:35","17:40"]
	MaxTriggersPerDay     int      `json:"max_triggers_per_day"`     // 1..4, default 2
	MinWeeklyRemainingPct float64  `json:"min_weekly_remaining_pct"` // 0..50, default 5.0
	ModelID               string   `json:"model_id"`                 // default "gemini-4-hydrogen-low"
}

// QuotaWarmupConfigPatch supports partial updates from mobile/web clients.
type QuotaWarmupConfigPatch struct {
	Enabled               *bool     `json:"enabled,omitempty"`
	Mode                  *string   `json:"mode,omitempty"`
	ActiveStart           *string   `json:"active_start,omitempty"`
	ActiveEnd             *string   `json:"active_end,omitempty"`
	ScheduledTimes        *[]string `json:"scheduled_times,omitempty"`
	MaxTriggersPerDay     *int      `json:"max_triggers_per_day,omitempty"`
	MinWeeklyRemainingPct *float64  `json:"min_weekly_remaining_pct,omitempty"`
	ModelID               *string   `json:"model_id,omitempty"`
}

// QuotaWarmupStatus reflects live evaluation and last execution state of the 5h warmup engine.
type QuotaWarmupStatus struct {
	State                 string `json:"state"` // disabled | watching | running | window_active | outside_window | daily_cap_reached | weekly_low | free_tier | cooldown | triggered | error
	Reason                string `json:"reason,omitempty"`
	LastCheckAt           int64  `json:"last_check_at,omitempty"`
	LastTriggerAt         int64  `json:"last_trigger_at,omitempty"`
	LastTriggerDurationMs int64  `json:"last_trigger_duration_ms,omitempty"`
	LastTriggerModel      string `json:"last_trigger_model,omitempty"`
	LastTriggerError      string `json:"last_trigger_error,omitempty"`
	LastCleanupOK         bool   `json:"last_cleanup_ok,omitempty"`
	LastManual            bool   `json:"last_manual,omitempty"`
	TriggersToday         int    `json:"triggers_today"`
	TriggersTodayDate     string `json:"triggers_today_date,omitempty"`
	NextCheckHint         string `json:"next_check_hint,omitempty"`
}

// QuotaWarmupExecResult is returned by the upstream proxy runner after creating,
// pinging, waiting for IDLE, and deleting the ephemeral warmup cascade.
type QuotaWarmupExecResult struct {
	ModelID    string `json:"model_id"`
	ModelEnum  string `json:"model_enum,omitempty"`
	DurationMs int64  `json:"duration_ms"`
	CleanupOK  bool   `json:"cleanup_ok"`
}

// QuotaWarmupTriggerResult summarizes one explicit or automatic warmup run.
type QuotaWarmupTriggerResult struct {
	OK         bool   `json:"ok"`
	ModelID    string `json:"model_id,omitempty"`
	ModelEnum  string `json:"model_enum,omitempty"`
	DurationMs int64  `json:"duration_ms,omitempty"`
	CleanupOK  bool   `json:"cleanup_ok"`
	Error      string `json:"error,omitempty"`
}

// QuotaWarmupResponse is returned by GET/POST /api/v1/cockpit/quota-warmup and /trigger.
type QuotaWarmupResponse struct {
	Config        QuotaWarmupConfig         `json:"config"`
	Status        QuotaWarmupStatus         `json:"status"`
	TriggerResult *QuotaWarmupTriggerResult `json:"trigger_result,omitempty"`
}

// QuotaWarmupRuntime injects side-effect dependencies from the gateway layer.
type QuotaWarmupRuntime struct {
	IsBusy        func() bool
	IsSwitching   func() bool
	ExecuteWarmup func(ctx context.Context, modelID string) (QuotaWarmupExecResult, error)
	RefreshAfter  func(ctx context.Context)
	Now           func() time.Time
}

type quotaWarmupStore struct {
	mu                 sync.Mutex
	loaded             bool
	cfgPath            string
	statePath          string
	cfg                QuotaWarmupConfig
	status             QuotaWarmupStatus
	running            bool
	lastFailureAt      time.Time
	firedScheduleSlots map[string]bool
	cfgSeq             uint64
	stateSeq           uint64

	saveMu        sync.Mutex
	savedCfgSeq   uint64
	savedStateSeq uint64
}

var defaultQuotaWarmup = &quotaWarmupStore{}

// DefaultQuotaWarmupConfig returns safe opt-in defaults (disabled by default).
func DefaultQuotaWarmupConfig() QuotaWarmupConfig {
	return QuotaWarmupConfig{
		Enabled:               false,
		Mode:                  QuotaWarmupModeSmart,
		ActiveStart:           "07:30",
		ActiveEnd:             "20:00",
		ScheduledTimes:        []string{"07:30", "12:35", "17:40"},
		MaxTriggersPerDay:     2,
		MinWeeklyRemainingPct: 5.0,
		ModelID:               DefaultQuotaWarmupModelID,
	}
}

func parseHHMM(raw string) (int, string, bool) {
	s := strings.TrimSpace(raw)
	parts := strings.Split(s, ":")
	if len(parts) != 2 {
		return 0, "", false
	}
	h, errH := strconv.Atoi(strings.TrimSpace(parts[0]))
	m, errM := strconv.Atoi(strings.TrimSpace(parts[1]))
	if errH != nil || errM != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, "", false
	}
	return h*60 + m, fmt.Sprintf("%02d:%02d", h, m), true
}

func normalizeWarmupModelID(raw string) string {
	m := strings.TrimSpace(strings.ToLower(raw))
	if m == "" {
		return DefaultQuotaWarmupModelID
	}
	// Never permit internal Flash / Flash-Lite aliases outside the Gemini 5h pool.
	if strings.Contains(m, "flash-lite") || strings.Contains(m, "flash_lite") ||
		m == "flash" || m == "gemini-3-flash" || m == "gemini-3.5-flash-lite" || m == "gemini-3.1-flash-lite" {
		return DefaultQuotaWarmupModelID
	}
	return m
}

func normalizeQuotaWarmupConfig(c QuotaWarmupConfig) QuotaWarmupConfig {
	def := DefaultQuotaWarmupConfig()
	mode := strings.TrimSpace(strings.ToLower(c.Mode))
	if mode != QuotaWarmupModeScheduled {
		mode = QuotaWarmupModeSmart
	}
	c.Mode = mode

	if _, norm, ok := parseHHMM(c.ActiveStart); ok {
		c.ActiveStart = norm
	} else {
		c.ActiveStart = def.ActiveStart
	}
	if _, norm, ok := parseHHMM(c.ActiveEnd); ok {
		c.ActiveEnd = norm
	} else {
		c.ActiveEnd = def.ActiveEnd
	}

	if c.ScheduledTimes == nil {
		c.ScheduledTimes = append([]string{}, def.ScheduledTimes...)
	} else {
		type slot struct {
			min int
			str string
		}
		seen := make(map[string]bool, len(c.ScheduledTimes))
		var valid []slot
		for _, item := range c.ScheduledTimes {
			mins, norm, ok := parseHHMM(item)
			if !ok || seen[norm] {
				continue
			}
			seen[norm] = true
			valid = append(valid, slot{min: mins, str: norm})
		}
		sort.Slice(valid, func(i, j int) bool { return valid[i].min < valid[j].min })
		if len(valid) > quotaWarmupMaxScheduledSlots {
			valid = valid[:quotaWarmupMaxScheduledSlots]
		}
		cleaned := make([]string, len(valid))
		for i, v := range valid {
			cleaned[i] = v.str
		}
		c.ScheduledTimes = cleaned
	}

	if c.MaxTriggersPerDay < 1 || c.MaxTriggersPerDay > 4 {
		c.MaxTriggersPerDay = def.MaxTriggersPerDay
	}
	if c.MinWeeklyRemainingPct < 0 || c.MinWeeklyRemainingPct > 50 {
		c.MinWeeklyRemainingPct = def.MinWeeklyRemainingPct
	}
	c.ModelID = normalizeWarmupModelID(c.ModelID)
	return c
}

func cloneWarmupTimes(src []string) []string {
	if len(src) == 0 {
		return []string{}
	}
	out := make([]string, len(src))
	copy(out, src)
	return out
}

func quotaWarmupDurableEqual(a, b QuotaWarmupStatus) bool {
	return a.State == b.State &&
		a.Reason == b.Reason &&
		a.LastTriggerAt == b.LastTriggerAt &&
		a.LastTriggerDurationMs == b.LastTriggerDurationMs &&
		a.LastTriggerModel == b.LastTriggerModel &&
		a.LastTriggerError == b.LastTriggerError &&
		a.LastCleanupOK == b.LastCleanupOK &&
		a.LastManual == b.LastManual &&
		a.TriggersToday == b.TriggersToday &&
		a.TriggersTodayDate == b.TriggersTodayDate &&
		a.NextCheckHint == b.NextCheckHint
}

func (s *quotaWarmupStore) ensureLoadedLocked() {
	dir := strings.TrimSpace(config.GetDataDir())
	wantCfg := ""
	wantState := ""
	if dir != "" {
		wantCfg = filepath.Join(dir, quotaWarmupConfigFilename)
		wantState = filepath.Join(dir, quotaWarmupStateFilename)
	}
	if s.loaded && s.cfgPath == wantCfg && s.statePath == wantState {
		return
	}
	s.loaded = true
	s.cfgPath = wantCfg
	s.statePath = wantState
	s.cfg = DefaultQuotaWarmupConfig()
	s.status = QuotaWarmupStatus{State: "disabled"}
	s.lastFailureAt = time.Time{}
	s.firedScheduleSlots = make(map[string]bool)

	if wantCfg != "" {
		if raw, err := os.ReadFile(wantCfg); err == nil {
			var disk QuotaWarmupConfig
			if json.Unmarshal(raw, &disk) == nil {
				s.cfg = normalizeQuotaWarmupConfig(disk)
			}
		}
	}
	if wantState != "" {
		if raw, err := os.ReadFile(wantState); err == nil {
			var st QuotaWarmupStatus
			if json.Unmarshal(raw, &st) == nil && st.State != "" {
				s.status = st
			}
		}
	}
	if !s.cfg.Enabled {
		s.status.State = "disabled"
	} else if s.status.State == "" || s.status.State == "disabled" || s.status.State == "running" {
		s.status.State = "watching"
	}
}

func (s *quotaWarmupStore) persistConfig(path string, cfg QuotaWarmupConfig, seq uint64) error {
	if path == "" {
		return nil
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	if seq > 0 && seq <= s.savedCfgSeq {
		return nil
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	_ = os.MkdirAll(filepath.Dir(path), 0700)
	if err := writeFileAtomic0600(path, append(b, '\n')); err != nil {
		return err
	}
	if seq > s.savedCfgSeq {
		s.savedCfgSeq = seq
	}
	return nil
}

func (s *quotaWarmupStore) persistState(path string, st QuotaWarmupStatus, seq uint64) {
	if path == "" {
		return
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	if seq > 0 && seq <= s.savedStateSeq {
		return
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0700)
	if writeFileAtomic0600(path, append(b, '\n')) == nil && seq > s.savedStateSeq {
		s.savedStateSeq = seq
	}
}

// ResetQuotaWarmupForTest resets in-memory warmup state for isolated unit tests.
func ResetQuotaWarmupForTest() {
	defaultQuotaWarmup.mu.Lock()
	defaultQuotaWarmup.loaded = false
	defaultQuotaWarmup.cfgPath = ""
	defaultQuotaWarmup.statePath = ""
	defaultQuotaWarmup.running = false
	defaultQuotaWarmup.lastFailureAt = time.Time{}
	defaultQuotaWarmup.firedScheduleSlots = nil
	defaultQuotaWarmup.cfgSeq = 0
	defaultQuotaWarmup.stateSeq = 0
	defaultQuotaWarmup.mu.Unlock()

	defaultQuotaWarmup.saveMu.Lock()
	defaultQuotaWarmup.savedCfgSeq = 0
	defaultQuotaWarmup.savedStateSeq = 0
	defaultQuotaWarmup.saveMu.Unlock()
}

// GetQuotaWarmupResponse returns the current 5h warmup config & live status snapshot.
func GetQuotaWarmupResponse() QuotaWarmupResponse {
	defaultQuotaWarmup.mu.Lock()
	defaultQuotaWarmup.ensureLoadedLocked()
	today := time.Now().Format("2006-01-02")
	if defaultQuotaWarmup.status.TriggersTodayDate != "" && defaultQuotaWarmup.status.TriggersTodayDate != today {
		defaultQuotaWarmup.status.TriggersToday = 0
		defaultQuotaWarmup.status.TriggersTodayDate = today
	}
	cfg := defaultQuotaWarmup.cfg
	cfg.ScheduledTimes = cloneWarmupTimes(cfg.ScheduledTimes)
	st := defaultQuotaWarmup.status
	defaultQuotaWarmup.mu.Unlock()
	return QuotaWarmupResponse{
		Config: cfg,
		Status: st,
	}
}

// UpdateQuotaWarmupConfig applies a partial patch, persists to disk, and returns the updated snapshot.
func UpdateQuotaWarmupConfig(patch QuotaWarmupConfigPatch) (QuotaWarmupResponse, error) {
	defaultQuotaWarmup.mu.Lock()
	defaultQuotaWarmup.ensureLoadedLocked()

	cfg := defaultQuotaWarmup.cfg
	if patch.Enabled != nil {
		cfg.Enabled = *patch.Enabled
	}
	if patch.Mode != nil {
		cfg.Mode = *patch.Mode
	}
	if patch.ActiveStart != nil {
		cfg.ActiveStart = *patch.ActiveStart
	}
	if patch.ActiveEnd != nil {
		cfg.ActiveEnd = *patch.ActiveEnd
	}
	if patch.ScheduledTimes != nil {
		cfg.ScheduledTimes = cloneWarmupTimes(*patch.ScheduledTimes)
	}
	if patch.MaxTriggersPerDay != nil {
		cfg.MaxTriggersPerDay = *patch.MaxTriggersPerDay
	}
	if patch.MinWeeklyRemainingPct != nil {
		cfg.MinWeeklyRemainingPct = *patch.MinWeeklyRemainingPct
	}
	if patch.ModelID != nil {
		cfg.ModelID = *patch.ModelID
	}
	cfg = normalizeQuotaWarmupConfig(cfg)
	defaultQuotaWarmup.cfg = cfg

	if !cfg.Enabled {
		defaultQuotaWarmup.status.State = "disabled"
		defaultQuotaWarmup.status.Reason = ""
		defaultQuotaWarmup.status.NextCheckHint = ""
		defaultQuotaWarmup.lastFailureAt = time.Time{}
	} else {
		if defaultQuotaWarmup.status.State == "disabled" || defaultQuotaWarmup.status.State == "" || defaultQuotaWarmup.status.State == "error" {
			defaultQuotaWarmup.status.State = "watching"
			defaultQuotaWarmup.status.Reason = ""
		}
		defaultQuotaWarmup.lastFailureAt = time.Time{}
	}
	defaultQuotaWarmup.cfgSeq++
	cfgSeq := defaultQuotaWarmup.cfgSeq
	defaultQuotaWarmup.stateSeq++
	stateSeq := defaultQuotaWarmup.stateSeq
	cfgPath := defaultQuotaWarmup.cfgPath
	statePath := defaultQuotaWarmup.statePath
	cfgCopy := cfg
	cfgCopy.ScheduledTimes = cloneWarmupTimes(cfg.ScheduledTimes)
	stCopy := defaultQuotaWarmup.status
	defaultQuotaWarmup.mu.Unlock()

	if err := defaultQuotaWarmup.persistConfig(cfgPath, cfgCopy, cfgSeq); err != nil {
		return QuotaWarmupResponse{}, err
	}
	defaultQuotaWarmup.persistState(statePath, stCopy, stateSeq)
	return QuotaWarmupResponse{
		Config: cfgCopy,
		Status: stCopy,
	}, nil
}

// isGemini5hWindowIdle reports true strictly when the Gemini 5h bucket is at ~100%
// and has NO active future reset countdown ticking.
func isGemini5hWindowIdle(metric *QuotaMetric, now time.Time) bool {
	if metric == nil || metric.IsPlaceholder || metric.IsCachedFallback {
		return false
	}
	if metric.RemainingPercent < 99.5 {
		return false
	}
	rt := strings.TrimSpace(metric.ResetTime)
	if rt == "" {
		return true
	}
	parsed, ok := parseQuotaResetTimestamp(rt)
	if !ok {
		// Unparseable non-empty resetTime: fail safe (assume active so we don't spam upstream).
		return false
	}
	return !parsed.After(now.Add(15 * time.Second))
}

func parseQuotaResetTimestamp(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05Z07:00"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func isWithinActiveWindow(now time.Time, startStr, endStr string) bool {
	startMin, _, okS := parseHHMM(startStr)
	endMin, _, okE := parseHHMM(endStr)
	if !okS || !okE {
		return true
	}
	cur := now.Hour()*60 + now.Minute()
	if startMin == endMin {
		return true
	}
	if startMin < endMin {
		return cur >= startMin && cur <= endMin
	}
	// Overnight window (e.g. 22:00 -> 06:00).
	return cur >= startMin || cur <= endMin
}

func matchScheduledSlot(now time.Time, slots []string, fired map[string]bool) (matchedKey string, nextHint string) {
	if len(slots) == 0 {
		return "", ""
	}
	today := now.Format("2006-01-02")
	curMin := now.Hour()*60 + now.Minute()
	for _, raw := range slots {
		slotMin, norm, ok := parseHHMM(raw)
		if !ok {
			continue
		}
		diff := curMin - slotMin
		key := today + " " + norm
		if diff >= 0 && diff <= quotaWarmupScheduleWindowMin && !fired[key] {
			matchedKey = key
		}
		if slotMin > curMin && nextHint == "" {
			nextHint = norm
		}
	}
	if nextHint == "" && len(slots) > 0 {
		if _, norm, ok := parseHHMM(slots[0]); ok {
			nextHint = norm
		}
	}
	return matchedKey, nextHint
}

// EvaluateQuotaWarmup runs inside the gateway's 30s live quota poll loop.
// It enforces every safety guardrail and never fires unless explicitly enabled by the user.
func EvaluateQuotaWarmup(ctx context.Context, resp *CockpitQuotaResponse, liveEmail string, rt QuotaWarmupRuntime) QuotaWarmupStatus {
	now := time.Now()
	if rt.Now != nil {
		now = rt.Now()
	}
	today := now.Format("2006-01-02")

	defaultQuotaWarmup.mu.Lock()
	defaultQuotaWarmup.ensureLoadedLocked()
	prevStatus := defaultQuotaWarmup.status
	cfg := defaultQuotaWarmup.cfg
	cfg.ScheduledTimes = cloneWarmupTimes(cfg.ScheduledTimes)

	if defaultQuotaWarmup.status.TriggersTodayDate != today {
		defaultQuotaWarmup.status.TriggersToday = 0
		defaultQuotaWarmup.status.TriggersTodayDate = today
		defaultQuotaWarmup.firedScheduleSlots = make(map[string]bool)
	}
	if defaultQuotaWarmup.firedScheduleSlots == nil {
		defaultQuotaWarmup.firedScheduleSlots = make(map[string]bool)
	}

	commitStatusLocked := func(state, reason, nextHint string) (QuotaWarmupStatus, string, uint64, bool) {
		defaultQuotaWarmup.status.State = state
		defaultQuotaWarmup.status.Reason = reason
		defaultQuotaWarmup.status.NextCheckHint = nextHint
		defaultQuotaWarmup.status.LastCheckAt = now.UnixMilli()
		changed := !quotaWarmupDurableEqual(prevStatus, defaultQuotaWarmup.status)
		var seq uint64
		if changed {
			defaultQuotaWarmup.stateSeq++
			seq = defaultQuotaWarmup.stateSeq
		}
		return defaultQuotaWarmup.status, defaultQuotaWarmup.statePath, seq, changed
	}

	if !cfg.Enabled {
		st, path, seq, changed := commitStatusLocked("disabled", "", "")
		defaultQuotaWarmup.mu.Unlock()
		if changed {
			defaultQuotaWarmup.persistState(path, st, seq)
		}
		return st
	}
	if defaultQuotaWarmup.running {
		st := defaultQuotaWarmup.status
		defaultQuotaWarmup.mu.Unlock()
		return st
	}
	if resp == nil || resp.CurrentAccount == nil {
		st, path, seq, changed := commitStatusLocked("watching", "waiting_live_quota", "")
		defaultQuotaWarmup.mu.Unlock()
		if changed {
			defaultQuotaWarmup.persistState(path, st, seq)
		}
		return st
	}

	acc := resp.CurrentAccount
	liveEmailTrim := strings.TrimSpace(liveEmail)
	if liveEmailTrim == "" {
		st, path, seq, changed := commitStatusLocked("watching", "waiting_live_quota", "")
		defaultQuotaWarmup.mu.Unlock()
		if changed {
			defaultQuotaWarmup.persistState(path, st, seq)
		}
		return st
	}
	if acc.Email != "" && !strings.EqualFold(liveEmailTrim, strings.TrimSpace(acc.Email)) {
		st, path, seq, changed := commitStatusLocked("watching", "active_email_mismatch", "")
		defaultQuotaWarmup.mu.Unlock()
		if changed {
			defaultQuotaWarmup.persistState(path, st, seq)
		}
		return st
	}

	if strings.EqualFold(strings.TrimSpace(acc.SubscriptionTier), "FREE") || acc.Gemini5h == nil {
		st, path, seq, changed := commitStatusLocked("free_tier", "no_5h_window", "")
		defaultQuotaWarmup.mu.Unlock()
		if changed {
			defaultQuotaWarmup.persistState(path, st, seq)
		}
		return st
	}
	if acc.Gemini5h.IsPlaceholder || acc.Gemini5h.IsCachedFallback {
		st, path, seq, changed := commitStatusLocked("watching", "waiting_live_quota", "")
		defaultQuotaWarmup.mu.Unlock()
		if changed {
			defaultQuotaWarmup.persistState(path, st, seq)
		}
		return st
	}

	// Daily trigger cap guardrail
	if defaultQuotaWarmup.status.TriggersToday >= cfg.MaxTriggersPerDay {
		st, path, seq, changed := commitStatusLocked("daily_cap_reached", "", "")
		defaultQuotaWarmup.mu.Unlock()
		if changed {
			defaultQuotaWarmup.persistState(path, st, seq)
		}
		return st
	}

	// Weekly quota safety floor guardrail
	if cfg.MinWeeklyRemainingPct > 0 && acc.GeminiWeekly != nil {
		if acc.GeminiWeekly.IsPlaceholder || acc.GeminiWeekly.IsCachedFallback {
			st, path, seq, changed := commitStatusLocked("watching", "waiting_live_quota", "")
			defaultQuotaWarmup.mu.Unlock()
			if changed {
				defaultQuotaWarmup.persistState(path, st, seq)
			}
			return st
		}
		if acc.GeminiWeekly.RemainingPercent <= cfg.MinWeeklyRemainingPct {
			st, path, seq, changed := commitStatusLocked("weekly_low", fmt.Sprintf("weekly_%.1f_pct", acc.GeminiWeekly.RemainingPercent), "")
			defaultQuotaWarmup.mu.Unlock()
			if changed {
				defaultQuotaWarmup.persistState(path, st, seq)
			}
			return st
		}
	}

	// Post-trigger settle cooldown (prevents double-fire before upstream 5h resetTime updates)
	if defaultQuotaWarmup.status.LastTriggerAt > 0 {
		sinceTrigger := now.Sub(time.UnixMilli(defaultQuotaWarmup.status.LastTriggerAt))
		if sinceTrigger >= 0 && sinceTrigger < quotaWarmupPostTriggerCooldown {
			st, path, seq, changed := commitStatusLocked("cooldown", "", "")
			defaultQuotaWarmup.mu.Unlock()
			if changed {
				defaultQuotaWarmup.persistState(path, st, seq)
			}
			return st
		}
	}

	// Error backoff cooldown (fail-closed, never spin-loop)
	if !defaultQuotaWarmup.lastFailureAt.IsZero() && now.Sub(defaultQuotaWarmup.lastFailureAt) < quotaWarmupErrorCooldown {
		st, path, seq, changed := commitStatusLocked("error", defaultQuotaWarmup.status.LastTriggerError, "")
		defaultQuotaWarmup.mu.Unlock()
		if changed {
			defaultQuotaWarmup.persistState(path, st, seq)
		}
		return st
	}

	// Already ticking 5h countdown -> skip!
	if !isGemini5hWindowIdle(acc.Gemini5h, now) {
		st, path, seq, changed := commitStatusLocked("window_active", "", "")
		defaultQuotaWarmup.mu.Unlock()
		if changed {
			defaultQuotaWarmup.persistState(path, st, seq)
		}
		return st
	}

	// Mode schedule check
	var matchedSlotKey string
	var nextHint string
	if cfg.Mode == QuotaWarmupModeScheduled {
		matchedSlotKey, nextHint = matchScheduledSlot(now, cfg.ScheduledTimes, defaultQuotaWarmup.firedScheduleSlots)
		if matchedSlotKey == "" {
			st, path, seq, changed := commitStatusLocked("watching", "", nextHint)
			defaultQuotaWarmup.mu.Unlock()
			if changed {
				defaultQuotaWarmup.persistState(path, st, seq)
			}
			return st
		}
	} else {
		if !isWithinActiveWindow(now, cfg.ActiveStart, cfg.ActiveEnd) {
			st, path, seq, changed := commitStatusLocked("outside_window", "", cfg.ActiveStart)
			defaultQuotaWarmup.mu.Unlock()
			if changed {
				defaultQuotaWarmup.persistState(path, st, seq)
			}
			return st
		}
	}

	// Never interfere with active user task or account switch
	if (rt.IsSwitching != nil && rt.IsSwitching()) || (rt.IsBusy != nil && rt.IsBusy()) {
		st, path, seq, changed := commitStatusLocked("watching", "busy_or_switching", nextHint)
		defaultQuotaWarmup.mu.Unlock()
		if changed {
			defaultQuotaWarmup.persistState(path, st, seq)
		}
		return st
	}
	if rt.ExecuteWarmup == nil {
		st, path, seq, changed := commitStatusLocked("watching", "runner_unconfigured", nextHint)
		defaultQuotaWarmup.mu.Unlock()
		if changed {
			defaultQuotaWarmup.persistState(path, st, seq)
		}
		return st
	}

	// Reserve single-flight execution slot
	defaultQuotaWarmup.running = true
	defaultQuotaWarmup.status.State = "running"
	defaultQuotaWarmup.status.Reason = ""
	defaultQuotaWarmup.status.LastCheckAt = now.UnixMilli()
	modelID := cfg.ModelID
	defaultQuotaWarmup.mu.Unlock()

	if ctx == nil {
		ctx = context.Background()
	}
	res, runErr := runWarmupSafe(ctx, rt.ExecuteWarmup, modelID)

	finishNow := time.Now()
	if rt.Now != nil {
		finishNow = rt.Now()
	}

	defaultQuotaWarmup.mu.Lock()
	defaultQuotaWarmup.running = false
	defaultQuotaWarmup.status.LastCheckAt = finishNow.UnixMilli()
	if runErr != nil {
		defaultQuotaWarmup.lastFailureAt = finishNow
		defaultQuotaWarmup.status.LastTriggerError = runErr.Error()
		defaultQuotaWarmup.status.LastCleanupOK = res.CleanupOK
		if defaultQuotaWarmup.cfg.Enabled {
			defaultQuotaWarmup.status.State = "error"
			defaultQuotaWarmup.status.Reason = runErr.Error()
		} else {
			defaultQuotaWarmup.status.State = "disabled"
		}
		slog.Warn("[QuotaWarmup] automatic warmup failed", "email", logx.MaskEmail(liveEmail), "model", modelID, "err", runErr)
	} else {
		defaultQuotaWarmup.lastFailureAt = time.Time{}
		defaultQuotaWarmup.status.LastTriggerAt = finishNow.UnixMilli()
		defaultQuotaWarmup.status.LastTriggerDurationMs = res.DurationMs
		defaultQuotaWarmup.status.LastTriggerModel = res.ModelID
		defaultQuotaWarmup.status.LastTriggerError = ""
		defaultQuotaWarmup.status.LastCleanupOK = res.CleanupOK
		defaultQuotaWarmup.status.LastManual = false
		if defaultQuotaWarmup.status.TriggersTodayDate != today {
			defaultQuotaWarmup.status.TriggersToday = 0
			defaultQuotaWarmup.status.TriggersTodayDate = today
		}
		defaultQuotaWarmup.status.TriggersToday++
		if matchedSlotKey != "" {
			if defaultQuotaWarmup.firedScheduleSlots == nil {
				defaultQuotaWarmup.firedScheduleSlots = make(map[string]bool)
			}
			defaultQuotaWarmup.firedScheduleSlots[matchedSlotKey] = true
		}
		if defaultQuotaWarmup.cfg.Enabled {
			defaultQuotaWarmup.status.State = "triggered"
			defaultQuotaWarmup.status.Reason = ""
			defaultQuotaWarmup.status.NextCheckHint = nextHint
		} else {
			defaultQuotaWarmup.status.State = "disabled"
		}
		slog.Info("[QuotaWarmup] 5h window warmed up",
			"email", logx.MaskEmail(liveEmail),
			"mode", cfg.Mode,
			"model", res.ModelID,
			"enum", res.ModelEnum,
			"duration_ms", res.DurationMs,
			"cleanup_ok", res.CleanupOK,
			"triggers_today", defaultQuotaWarmup.status.TriggersToday,
		)
	}
	defaultQuotaWarmup.stateSeq++
	seq := defaultQuotaWarmup.stateSeq
	stCopy := defaultQuotaWarmup.status
	statePath := defaultQuotaWarmup.statePath
	defaultQuotaWarmup.mu.Unlock()

	defaultQuotaWarmup.persistState(statePath, stCopy, seq)
	if runErr == nil && rt.RefreshAfter != nil {
		rt.RefreshAfter(ctx)
	}
	return stCopy
}

// TriggerQuotaWarmupNow runs one explicit user-initiated warmup test ("立即测试").
func TriggerQuotaWarmupNow(ctx context.Context, rt QuotaWarmupRuntime) (QuotaWarmupResponse, error) {
	if rt.ExecuteWarmup == nil {
		return QuotaWarmupResponse{}, ErrQuotaWarmupUnavailable
	}
	now := time.Now()
	if rt.Now != nil {
		now = rt.Now()
	}
	today := now.Format("2006-01-02")

	defaultQuotaWarmup.mu.Lock()
	defaultQuotaWarmup.ensureLoadedLocked()
	if defaultQuotaWarmup.running {
		defaultQuotaWarmup.mu.Unlock()
		return QuotaWarmupResponse{}, ErrQuotaWarmupAlreadyRunning
	}
	defaultQuotaWarmup.running = true
	defaultQuotaWarmup.status.State = "running"
	defaultQuotaWarmup.status.LastCheckAt = now.UnixMilli()
	modelID := defaultQuotaWarmup.cfg.ModelID
	defaultQuotaWarmup.mu.Unlock()

	if ctx == nil {
		ctx = context.Background()
	}
	res, runErr := runWarmupSafe(ctx, rt.ExecuteWarmup, modelID)

	finishNow := time.Now()
	if rt.Now != nil {
		finishNow = rt.Now()
	}

	defaultQuotaWarmup.mu.Lock()
	defaultQuotaWarmup.running = false
	defaultQuotaWarmup.status.LastCheckAt = finishNow.UnixMilli()
	if defaultQuotaWarmup.status.TriggersTodayDate != today {
		defaultQuotaWarmup.status.TriggersToday = 0
		defaultQuotaWarmup.status.TriggersTodayDate = today
	}
	var trigRes *QuotaWarmupTriggerResult
	if runErr != nil {
		defaultQuotaWarmup.status.LastTriggerError = runErr.Error()
		defaultQuotaWarmup.status.LastCleanupOK = res.CleanupOK
		defaultQuotaWarmup.status.LastManual = true
		if defaultQuotaWarmup.cfg.Enabled {
			defaultQuotaWarmup.status.State = "error"
			defaultQuotaWarmup.status.Reason = runErr.Error()
		} else {
			defaultQuotaWarmup.status.State = "disabled"
		}
		trigRes = &QuotaWarmupTriggerResult{
			OK:         false,
			ModelID:    res.ModelID,
			ModelEnum:  res.ModelEnum,
			DurationMs: res.DurationMs,
			CleanupOK:  res.CleanupOK,
			Error:      runErr.Error(),
		}
	} else {
		defaultQuotaWarmup.lastFailureAt = time.Time{}
		defaultQuotaWarmup.status.LastTriggerAt = finishNow.UnixMilli()
		defaultQuotaWarmup.status.LastTriggerDurationMs = res.DurationMs
		defaultQuotaWarmup.status.LastTriggerModel = res.ModelID
		defaultQuotaWarmup.status.LastTriggerError = ""
		defaultQuotaWarmup.status.LastCleanupOK = res.CleanupOK
		defaultQuotaWarmup.status.LastManual = true
		defaultQuotaWarmup.status.TriggersToday++
		if defaultQuotaWarmup.cfg.Enabled {
			defaultQuotaWarmup.status.State = "triggered"
			defaultQuotaWarmup.status.Reason = ""
		} else {
			defaultQuotaWarmup.status.State = "disabled"
		}
		trigRes = &QuotaWarmupTriggerResult{
			OK:         true,
			ModelID:    res.ModelID,
			ModelEnum:  res.ModelEnum,
			DurationMs: res.DurationMs,
			CleanupOK:  res.CleanupOK,
		}
	}
	defaultQuotaWarmup.stateSeq++
	seq := defaultQuotaWarmup.stateSeq
	cfgCopy := defaultQuotaWarmup.cfg
	cfgCopy.ScheduledTimes = cloneWarmupTimes(cfgCopy.ScheduledTimes)
	stCopy := defaultQuotaWarmup.status
	statePath := defaultQuotaWarmup.statePath
	defaultQuotaWarmup.mu.Unlock()

	defaultQuotaWarmup.persistState(statePath, stCopy, seq)
	if runErr == nil && rt.RefreshAfter != nil {
		rt.RefreshAfter(ctx)
	}
	return QuotaWarmupResponse{
		Config:        cfgCopy,
		Status:        stCopy,
		TriggerResult: trigRes,
	}, runErr
}

func runWarmupSafe(ctx context.Context, fn func(context.Context, string) (QuotaWarmupExecResult, error), modelID string) (res QuotaWarmupExecResult, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("quota warmup panic: %v", r)
		}
	}()
	return fn(ctx, modelID)
}
