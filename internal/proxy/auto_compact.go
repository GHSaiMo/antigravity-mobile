package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/i18n"
)

const (
	AutoCompactModeOff    = "off"
	AutoCompactModeNotify = "notify"
	AutoCompactModeAuto   = "auto"

	DefaultAutoCompactThresholdPercent = 75
	MinAutoCompactThresholdPercent     = 50
	MaxAutoCompactThresholdPercent     = 90

	DefaultAutoCompactThresholdTokens int64 = 200000
	MinAutoCompactThresholdTokens     int64 = 50000
	MaxAutoCompactThresholdTokens     int64 = 1000000

	DefaultAutoCompactSettleSec = 90
	MinAutoCompactSettleSec     = 60
	MaxAutoCompactSettleSec     = 300

	DefaultAutoCompactIdleMinutes = 15
	MinAutoCompactIdleMinutes     = 10
	MaxAutoCompactIdleMinutes     = 60

	DefaultAutoCompactIdleMinTokens int64 = 120000
	MinAutoCompactIdleMinTokens     int64 = 50000
	MaxAutoCompactIdleMinTokens     int64 = 500000

	// Built-in hard safety guardrails (not exposed as user knobs).
	AutoCompactSessionCooldown         = 15 * time.Minute
	AutoCompactMinStepsSinceCheckpoint = 6
	AutoCompactMinReductionRatio       = 0.15
	AutoCompactMaxHourlyTriggers       = 6
	AutoCompactInFlightTimeout         = 5 * time.Minute

	AutoCompactReasonThreshold = "threshold"
	AutoCompactReasonIdle      = "idle"
)

var (
	ErrAutoCompactBusy             = errors.New("session is currently busy or awaiting user action")
	ErrAutoCompactInFlight         = errors.New("compaction is already in progress")
	ErrAutoCompactRateLimited      = errors.New("hourly auto-compact rate limit reached")
	ErrAutoCompactCommandMissing   = errors.New("upstream does not advertise /compact slash command")
	ErrAutoCompactUpstreamDisabled = errors.New("no active Antigravity upstream")
)

// NormalizeAutoCompactMode canonicalizes persisted or patched auto-compact modes.
func NormalizeAutoCompactMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case AutoCompactModeNotify:
		return AutoCompactModeNotify
	case AutoCompactModeAuto:
		return AutoCompactModeAuto
	default:
		return AutoCompactModeOff
	}
}

func clampAutoCompactThresholdPercent(v int) int {
	if v <= 0 {
		return DefaultAutoCompactThresholdPercent
	}
	if v < MinAutoCompactThresholdPercent {
		return MinAutoCompactThresholdPercent
	}
	if v > MaxAutoCompactThresholdPercent {
		return MaxAutoCompactThresholdPercent
	}
	return v
}

func clampAutoCompactThresholdTokens(v int64) int64 {
	if v <= 0 {
		return 0 // explicit 0 disables absolute token cap
	}
	if v < MinAutoCompactThresholdTokens {
		return MinAutoCompactThresholdTokens
	}
	if v > MaxAutoCompactThresholdTokens {
		return MaxAutoCompactThresholdTokens
	}
	return v
}

func clampAutoCompactSettleSec(v int) int {
	if v <= 0 {
		return DefaultAutoCompactSettleSec
	}
	if v < MinAutoCompactSettleSec {
		return MinAutoCompactSettleSec
	}
	if v > MaxAutoCompactSettleSec {
		return MaxAutoCompactSettleSec
	}
	return v
}

func clampAutoCompactIdleMinutes(v int) int {
	if v <= 0 {
		return DefaultAutoCompactIdleMinutes
	}
	if v < MinAutoCompactIdleMinutes {
		return MinAutoCompactIdleMinutes
	}
	if v > MaxAutoCompactIdleMinutes {
		return MaxAutoCompactIdleMinutes
	}
	return v
}

func clampAutoCompactIdleMinTokens(v int64) int64 {
	if v <= 0 {
		return DefaultAutoCompactIdleMinTokens
	}
	if v < MinAutoCompactIdleMinTokens {
		return MinAutoCompactIdleMinTokens
	}
	if v > MaxAutoCompactIdleMinTokens {
		return MaxAutoCompactIdleMinTokens
	}
	return v
}

// AutoCompactConfig is the resolved, validated runtime configuration derived from AIAssistPrefs.
type AutoCompactConfig struct {
	Mode             string
	EnabledAt        time.Time
	ThresholdPercent int
	ThresholdTokens  int64 // 0 = disabled (rely on percentage only)
	SettleDuration   time.Duration
	IdleEnabled      bool
	IdleDuration     time.Duration
	IdleMinTokens    int64
	Scope            string   // shared with PostCompactRehydrateScope: ""/"all", "include", "exclude"
	ScopePaths       []string // shared with PostCompactRehydratePaths
}

// EffectiveAutoCompactConfig normalizes AIAssistPrefs into a ready-to-evaluate AutoCompactConfig.
func EffectiveAutoCompactConfig(prefs AIAssistPrefs) AutoCompactConfig {
	mode := NormalizeAutoCompactMode(prefs.AutoCompactMode)
	var enabledAt time.Time
	if ts, ok := parseSummaryTimestamp(prefs.AutoCompactEnabledAt); ok {
		enabledAt = ts
	}
	return AutoCompactConfig{
		Mode:             mode,
		EnabledAt:        enabledAt,
		ThresholdPercent: clampAutoCompactThresholdPercent(prefs.AutoCompactThresholdPercent),
		ThresholdTokens:  clampAutoCompactThresholdTokens(prefs.AutoCompactThresholdTokens),
		SettleDuration:   time.Duration(clampAutoCompactSettleSec(prefs.AutoCompactSettleSec)) * time.Second,
		IdleEnabled:      prefs.AutoCompactIdleEnabled,
		IdleDuration:     time.Duration(clampAutoCompactIdleMinutes(prefs.AutoCompactIdleMinutes)) * time.Minute,
		IdleMinTokens:    clampAutoCompactIdleMinTokens(prefs.AutoCompactIdleMinTokens),
		Scope:            normalizeRehydrateScope(prefs.PostCompactRehydrateScope),
		ScopePaths:       prefs.PostCompactRehydratePaths,
	}
}

// ExtractSummaryWorkspacePaths resolves local filesystem paths from a trajectory summary map.
func ExtractSummaryWorkspacePaths(summary map[string]interface{}) []string {
	if summary == nil {
		return nil
	}
	uris := extractSummaryWorkspaceURIsFast(summary)
	if len(uris) == 0 {
		return nil
	}
	out := make([]string, 0, len(uris))
	seen := make(map[string]struct{}, len(uris))
	for _, raw := range uris {
		p := fileURIOrPathToLocalPath(raw)
		if p == "" {
			continue
		}
		if _, dup := seen[p]; dup {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	return out
}

func fileURIOrPathToLocalPath(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(raw), "file://") {
		u, err := url.Parse(raw)
		if err != nil {
			return ""
		}
		p := u.Path
		if decoded, err := url.PathUnescape(p); err == nil {
			p = decoded
		}
		// Handle both standard 3-slash (file:///C:/repo) and legacy 2-slash (file://C:/repo) Windows drive URIs.
		if len(u.Host) == 2 && isWindowsDriveLetter(u.Host[0]) && u.Host[1] == ':' {
			p = u.Host + p
		} else if len(p) >= 3 && p[0] == '/' && isWindowsDriveLetter(p[1]) && p[2] == ':' {
			p = p[1:]
		}
		if runtime.GOOS == "windows" {
			p = filepath.FromSlash(p)
		}
		return filepath.Clean(p)
	}
	return filepath.Clean(raw)
}

// MatchesAutoCompactScope evaluates whether a trajectory summary falls inside the shared
// PostCompactRehydrate project scope.
func MatchesAutoCompactScope(cfg AutoCompactConfig, summary map[string]interface{}) bool {
	if normalizeRehydrateScope(cfg.Scope) == "" {
		return true
	}
	wsPaths := ExtractSummaryWorkspacePaths(summary)
	return matchesRehydrateProjectScope(cfg.Scope, cfg.ScopePaths, wsPaths, "")
}

// AutoCompactSessionState captures per-cascade cooldown, dedup, and circuit-breaker history.
type AutoCompactSessionState struct {
	LastTriggeredAt  time.Time
	LastNotifiedAt   time.Time
	LastNotifiedStep int
	LastNotifiedKind string
	CircuitTripped   bool
	TrippedAtSteps   int
}

// AutoCompactEvalInput holds all deterministic facts needed to decide whether a session should
// alert or auto-compact.
type AutoCompactEvalInput struct {
	Now                 time.Time
	Status              string
	TotalSteps          int
	LastModifiedAt      time.Time
	IdleSince           time.Time
	ContextMeter        *ContextMeterItem
	HasPendingAction    bool
	HasCanProceed       bool
	HasQueuedMessages   bool
	HasActiveBgWork     bool
	HasActiveError      bool
	IsArchived          bool
	IsChildSubagent     bool
	IsSideQuestion      bool
	IsRemoteControl     bool
	HasActiveGuestShare bool
	IsVoiceCallActive   bool
	ScopeMatched        bool
	SessionState        AutoCompactSessionState
}

// AutoCompactDecision describes the evaluation result for a candidate session.
type AutoCompactDecision struct {
	ShouldTrigger bool
	Reason        string // AutoCompactReasonThreshold or AutoCompactReasonIdle
	SkipReason    string
	RetryAfter    time.Duration
}

// EvaluateAutoCompactCandidate deterministically evaluates all safety gates, watermarks,
// thresholds, settle delays, cold-cache idle rules, cooldowns, and circuit breakers.
func EvaluateAutoCompactCandidate(cfg AutoCompactConfig, in AutoCompactEvalInput) AutoCompactDecision {
	if cfg.Mode == AutoCompactModeOff {
		return AutoCompactDecision{SkipReason: "mode_off"}
	}
	if in.IsArchived || in.IsChildSubagent || in.IsSideQuestion || in.IsRemoteControl || in.HasActiveGuestShare || in.IsVoiceCallActive {
		return AutoCompactDecision{SkipReason: "excluded_session_type"}
	}
	if !in.ScopeMatched {
		return AutoCompactDecision{SkipReason: "scope_excluded"}
	}
	if in.HasActiveBgWork || !isAutoCompactIdleStatus(in.Status) {
		return AutoCompactDecision{SkipReason: "not_idle"}
	}
	if in.HasPendingAction || in.HasCanProceed || in.HasQueuedMessages || in.HasActiveError {
		return AutoCompactDecision{SkipReason: "blocked_by_state"}
	}
	if in.ContextMeter == nil || in.ContextMeter.UsedTokens <= 0 || in.TotalSteps <= 0 {
		return AutoCompactDecision{SkipReason: "no_context_metrics"}
	}

	now := in.Now
	if now.IsZero() {
		now = time.Now()
	}

	// Watermark guard: only conversations active strictly after enabling are eligible.
	activityAt := in.LastModifiedAt
	if activityAt.IsZero() && in.ContextMeter != nil {
		if t, ok := parseSummaryTimestamp(in.ContextMeter.LastActivityAt); ok {
			activityAt = t
		}
	}
	if !cfg.EnabledAt.IsZero() {
		if activityAt.IsZero() || !activityAt.After(cfg.EnabledAt) {
			return AutoCompactDecision{SkipReason: "before_watermark"}
		}
	}

	// Minimum new steps since last checkpoint (or session start) to avoid redundant compactions.
	stepsSinceCheckpoint := in.TotalSteps
	if in.ContextMeter.LastCheckpointStep != nil {
		stepsSinceCheckpoint = in.TotalSteps - *in.ContextMeter.LastCheckpointStep
	}
	if stepsSinceCheckpoint < AutoCompactMinStepsSinceCheckpoint {
		return AutoCompactDecision{SkipReason: "too_few_steps"}
	}

	// Per-session cooldown & circuit breaker.
	if !in.SessionState.LastTriggeredAt.IsZero() && now.Sub(in.SessionState.LastTriggeredAt) < AutoCompactSessionCooldown {
		return AutoCompactDecision{
			SkipReason: "cooldown",
			RetryAfter: AutoCompactSessionCooldown - now.Sub(in.SessionState.LastTriggeredAt),
		}
	}
	if cfg.Mode == AutoCompactModeAuto && in.SessionState.CircuitTripped && in.TotalSteps <= in.SessionState.TrippedAtSteps+1 {
		return AutoCompactDecision{SkipReason: "circuit_open"}
	}

	// Compute idle age from idleSince (falling back to LastModelCallAt / LastModifiedAt).
	idleRef := in.IdleSince
	if idleRef.IsZero() {
		if t, ok := parseSummaryTimestamp(in.ContextMeter.LastModelCallAt); ok {
			idleRef = t
		} else if !activityAt.IsZero() {
			idleRef = activityAt
		}
	}
	idleAge := time.Duration(0)
	if !idleRef.IsZero() && now.After(idleRef) {
		idleAge = now.Sub(idleRef)
	}

	// 1. Primary high-watermark rule: percentage >= ThresholdPercent OR (ThresholdTokens > 0 && used >= ThresholdTokens)
	pctHit := in.ContextMeter.MaxTokens > 0 && in.ContextMeter.Percentage >= float64(cfg.ThresholdPercent)
	tokHit := cfg.ThresholdTokens > 0 && in.ContextMeter.UsedTokens >= cfg.ThresholdTokens
	if pctHit || tokHit {
		if idleAge < cfg.SettleDuration {
			return AutoCompactDecision{
				SkipReason: "wait_settle",
				RetryAfter: cfg.SettleDuration - idleAge,
			}
		}
		if cfg.Mode == AutoCompactModeNotify &&
			in.SessionState.LastNotifiedStep == in.TotalSteps &&
			in.SessionState.LastNotifiedKind == AutoCompactReasonThreshold {
			return AutoCompactDecision{SkipReason: "already_notified"}
		}
		return AutoCompactDecision{
			ShouldTrigger: true,
			Reason:        AutoCompactReasonThreshold,
		}
	}

	// 2. Optional cold-cache idle pre-compact rule: used >= IdleMinTokens AND idle >= IdleDuration
	if cfg.IdleEnabled && in.ContextMeter.UsedTokens >= cfg.IdleMinTokens {
		coldRef := idleRef
		if t, ok := parseSummaryTimestamp(in.ContextMeter.LastModelCallAt); ok && !t.IsZero() {
			coldRef = t
		}
		coldAge := idleAge
		if !coldRef.IsZero() && now.After(coldRef) {
			coldAge = now.Sub(coldRef)
		}
		if coldAge < cfg.IdleDuration {
			return AutoCompactDecision{
				SkipReason: "wait_idle",
				RetryAfter: cfg.IdleDuration - coldAge,
			}
		}
		if cfg.Mode == AutoCompactModeNotify &&
			in.SessionState.LastNotifiedStep == in.TotalSteps &&
			in.SessionState.LastNotifiedKind == AutoCompactReasonIdle {
			return AutoCompactDecision{SkipReason: "already_notified"}
		}
		return AutoCompactDecision{
			ShouldTrigger: true,
			Reason:        AutoCompactReasonIdle,
		}
	}

	return AutoCompactDecision{SkipReason: "below_threshold"}
}

func isAutoCompactIdleStatus(status string) bool {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "CASCADE_RUN_STATUS_IDLE", "CASCADE_RUN_STATUS_COMPLETED":
		return true
	default:
		return false
	}
}

type autoCompactInFlightRecord struct {
	StartedAt          time.Time
	PreUsedTokens      int64
	PreSteps           int
	PreCheckpointCount int
	Manual             bool
	Reason             string
}

type autoCompactTracker struct {
	mu              sync.Mutex
	inFlight        map[string]autoCompactInFlightRecord
	sessions        map[string]*AutoCompactSessionState
	hourlyAutoTimes []time.Time
}

func (t *autoCompactTracker) ensureMapsLocked() {
	if t.inFlight == nil {
		t.inFlight = make(map[string]autoCompactInFlightRecord)
	}
	if t.sessions == nil {
		t.sessions = make(map[string]*AutoCompactSessionState)
	}
}

func (t *autoCompactTracker) pruneExpiredLocked(now time.Time) {
	for cid, rec := range t.inFlight {
		if now.Sub(rec.StartedAt) > AutoCompactInFlightTimeout {
			delete(t.inFlight, cid)
		}
	}
	cutoff := now.Add(-1 * time.Hour)
	kept := t.hourlyAutoTimes[:0]
	for _, ts := range t.hourlyAutoTimes {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	t.hourlyAutoTimes = kept
}

func (t *autoCompactTracker) SessionState(cascadeID string) AutoCompactSessionState {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.sessions == nil {
		return AutoCompactSessionState{}
	}
	if st, ok := t.sessions[cascadeID]; ok && st != nil {
		return *st
	}
	return AutoCompactSessionState{}
}

func (t *autoCompactTracker) RecordNotified(cascadeID string, totalSteps int, reason string, now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.ensureMapsLocked()
	st, ok := t.sessions[cascadeID]
	if !ok || st == nil {
		st = &AutoCompactSessionState{}
		t.sessions[cascadeID] = st
	}
	st.LastNotifiedAt = now
	st.LastNotifiedStep = totalSteps
	st.LastNotifiedKind = reason
}

func (t *autoCompactTracker) ObserveUserProgress(cascadeID string, totalSteps int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.sessions == nil {
		return
	}
	if st, ok := t.sessions[cascadeID]; ok && st != nil && st.CircuitTripped && totalSteps > st.TrippedAtSteps+1 {
		st.CircuitTripped = false
		st.TrippedAtSteps = 0
	}
}

func (t *autoCompactTracker) IsInFlight(cascadeID string, now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.inFlight) == 0 {
		return false
	}
	t.pruneExpiredLocked(now)
	_, ok := t.inFlight[cascadeID]
	return ok
}

func (t *autoCompactTracker) reserveLocked(cascadeID string, rec autoCompactInFlightRecord, now time.Time) error {
	t.ensureMapsLocked()
	t.pruneExpiredLocked(now)
	if _, dup := t.inFlight[cascadeID]; dup {
		return ErrAutoCompactInFlight
	}
	if !rec.Manual {
		if len(t.inFlight) > 0 {
			return ErrAutoCompactInFlight
		}
		if len(t.hourlyAutoTimes) >= AutoCompactMaxHourlyTriggers {
			return ErrAutoCompactRateLimited
		}
	}
	t.inFlight[cascadeID] = rec
	return nil
}

func (t *autoCompactTracker) commitSuccess(cascadeID string, manual bool, now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.ensureMapsLocked()
	st, ok := t.sessions[cascadeID]
	if !ok || st == nil {
		st = &AutoCompactSessionState{}
		t.sessions[cascadeID] = st
	}
	st.LastTriggeredAt = now
	if manual {
		st.CircuitTripped = false
		st.TrippedAtSteps = 0
	} else {
		t.hourlyAutoTimes = append(t.hourlyAutoTimes, now)
	}
}

func (t *autoCompactTracker) abortInFlight(cascadeID string, preSteps int, manual bool, now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.inFlight, cascadeID)
	if !manual {
		t.ensureMapsLocked()
		st, ok := t.sessions[cascadeID]
		if !ok || st == nil {
			st = &AutoCompactSessionState{}
			t.sessions[cascadeID] = st
		}
		st.LastTriggeredAt = now
		st.CircuitTripped = true
		st.TrippedAtSteps = preSteps
	}
}

func (t *autoCompactTracker) completeInFlight(cascadeID string, postTokens int64, postSteps int, hadError bool, now time.Time) (wasInFlight bool, circuitTripped bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pruneExpiredLocked(now)
	rec, ok := t.inFlight[cascadeID]
	if !ok {
		return false, false
	}
	delete(t.inFlight, cascadeID)

	if rec.Manual {
		return true, false
	}

	t.ensureMapsLocked()
	st, ok := t.sessions[cascadeID]
	if !ok || st == nil {
		st = &AutoCompactSessionState{}
		t.sessions[cascadeID] = st
	}
	st.LastTriggeredAt = now

	if hadError {
		st.CircuitTripped = true
		st.TrippedAtSteps = max(postSteps, rec.PreSteps)
		return true, true
	}
	if rec.PreUsedTokens > 0 && postTokens > 0 {
		reduction := float64(rec.PreUsedTokens-postTokens) / float64(rec.PreUsedTokens)
		if reduction < AutoCompactMinReductionRatio {
			st.CircuitTripped = true
			st.TrippedAtSteps = max(postSteps, rec.PreSteps)
			return true, true
		}
	}
	st.CircuitTripped = false
	st.TrippedAtSteps = 0
	return true, false
}

// Proxy-exposed helpers used by Watcher & HTTP endpoints.

func (p *Proxy) AutoCompactSessionState(cascadeID string) AutoCompactSessionState {
	if p == nil {
		return AutoCompactSessionState{}
	}
	return p.autoCompact.SessionState(cascadeID)
}

func (p *Proxy) RecordAutoCompactNotified(cascadeID string, totalSteps int, reason string, now time.Time) {
	if p == nil {
		return
	}
	p.autoCompact.RecordNotified(cascadeID, totalSteps, reason, now)
}

func (p *Proxy) ObserveAutoCompactUserProgress(cascadeID string, totalSteps int) {
	if p == nil {
		return
	}
	p.autoCompact.ObserveUserProgress(cascadeID, totalSteps)
}

func (p *Proxy) IsAutoCompactInFlight(cascadeID string) bool {
	if p == nil || strings.TrimSpace(cascadeID) == "" {
		return false
	}
	return p.autoCompact.IsInFlight(cascadeID, time.Now())
}

func (p *Proxy) CompleteAutoCompactInFlight(cascadeID string, details *TrajectoryDetails, meter *ContextMeterItem, hadError bool, now time.Time) (wasInFlight bool, circuitTripped bool) {
	if p == nil || strings.TrimSpace(cascadeID) == "" {
		return false, false
	}
	var postTokens int64
	var postSteps int
	if details != nil {
		postSteps = details.TotalSteps
		if details.ContextMeter != nil {
			postTokens = details.ContextMeter.UsedTokens
		}
	}
	if meter != nil && meter.UsedTokens > 0 {
		postTokens = meter.UsedTokens
	}
	if now.IsZero() {
		now = time.Now()
	}
	wasInFlight, circuitTripped = p.autoCompact.completeInFlight(cascadeID, postTokens, postSteps, hadError, now)
	if wasInFlight {
		if circuitTripped {
			slog.Warn("[AutoCompact] Circuit breaker tripped after compaction (error or <15% reduction)",
				"cascadeId", shortCascadeID(cascadeID), "postTokens", postTokens, "postSteps", postSteps, "hadError", hadError)
		} else {
			slog.Info("[AutoCompact] Compaction completed",
				"cascadeId", shortCascadeID(cascadeID), "postTokens", postTokens, "postSteps", postSteps)
		}
	}
	return wasInFlight, circuitTripped
}

// HasActiveGuestShare reports whether cascadeID currently has an active guest share session.
func (p *Proxy) HasActiveGuestShare(cascadeID string) bool {
	if p == nil || strings.TrimSpace(cascadeID) == "" {
		return false
	}
	st := p.GuestShares()
	if st == nil {
		return false
	}
	sh, exists := st.GetByCascade(cascadeID)
	return exists && sh != nil && sh.Status == auth.GuestShareStatusActive
}

// IsRemoteControlSummary reports whether a summary map represents a remote-control mirror.
func (p *Proxy) IsRemoteControlSummary(cascadeID string, summary map[string]interface{}) bool {
	if p != nil && p.IsRemoteControlCascade(cascadeID) {
		return true
	}
	return isRemoteControlMirrorSummary(summary)
}

// AutoCompactTriggerOpts configures a programmatic /compact dispatch.
type AutoCompactTriggerOpts struct {
	Manual             bool
	Reason             string
	Source             string
	PreUsedTokens      int64
	PreSteps           int
	PreCheckpointCount int
	ModelHint          string
	Now                time.Time
}

// AutoCompactTriggerResult reports the outcome of TriggerAutoCompact.
type AutoCompactTriggerResult struct {
	OK            bool   `json:"ok"`
	CascadeID     string `json:"cascadeId"`
	Reason        string `json:"reason,omitempty"`
	PreUsedTokens int64  `json:"preUsedTokens,omitempty"`
}

// TriggerAutoCompact sends an authoritative /compact slash command to cascadeID via
// SendUserCascadeMessage while preserving the session's active model and cascadeConfig.
func (p *Proxy) TriggerAutoCompact(ctx context.Context, cascadeID string, opts AutoCompactTriggerOpts) (*AutoCompactTriggerResult, error) {
	if p == nil {
		return nil, ErrAutoCompactUpstreamDisabled
	}
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" {
		return nil, fmt.Errorf("missing cascadeId")
	}
	port, _ := p.ActiveUpstream()
	if port == 0 {
		return nil, ErrAutoCompactUpstreamDisabled
	}

	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}

	// Resolve authoritative /compact slash command metadata from upstream before reserving.
	_, infoByName, _, _, err := p.slashCommandsSnapshotAll(ctx, false)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve /compact command: %w", err)
	}
	compactInfoRaw, ok := infoByName["compact"]
	if !ok || len(compactInfoRaw) == 0 {
		_, freshInfo, _, _, rerr := p.slashCommandsSnapshotAll(ctx, true)
		if rerr == nil {
			compactInfoRaw, ok = freshInfo["compact"]
		}
	}
	if !ok || len(compactInfoRaw) == 0 {
		return nil, ErrAutoCompactCommandMissing
	}
	var compactInfoDecoded interface{}
	if err := json.Unmarshal(compactInfoRaw, &compactInfoDecoded); err != nil {
		return nil, fmt.Errorf("invalid /compact slash command metadata: %w", err)
	}

	p.autoCompact.mu.Lock()
	resErr := p.autoCompact.reserveLocked(cascadeID, autoCompactInFlightRecord{
		StartedAt:          now,
		PreUsedTokens:      opts.PreUsedTokens,
		PreSteps:           opts.PreSteps,
		PreCheckpointCount: opts.PreCheckpointCount,
		Manual:             opts.Manual,
		Reason:             opts.Reason,
	}, now)
	p.autoCompact.mu.Unlock()
	if resErr != nil {
		return nil, resErr
	}

	msgMap := map[string]interface{}{
		"cascadeId": cascadeID,
		"items": []interface{}{
			map[string]interface{}{
				"item": map[string]interface{}{
					"slashCommand": map[string]interface{}{
						"info": compactInfoDecoded,
					},
				},
			},
		},
	}

	// Preserve the session's active model & cascadeConfig verbatim so /compact never switches models.
	targetModel, cfgBytes := GetCascadeModel(cascadeID)
	targetModel = strings.TrimSpace(targetModel)
	if targetModel == "" {
		targetModel = strings.TrimSpace(opts.ModelHint)
	}
	if len(cfgBytes) == 0 {
		defaultTrajCache.lastKnownConfigMu.RLock()
		cfgBytes = defaultTrajCache.lastKnownConfig
		defaultTrajCache.lastKnownConfigMu.RUnlock()
	}
	isCLI := p.IsCLIUpstream()
	allowSynth := p.allowSyntheticOrchestrator()
	var cfgObj interface{}
	if len(cfgBytes) > 0 {
		_ = json.Unmarshal(cfgBytes, &cfgObj)
	}
	if targetModel != "" {
		resolved := liveModels.resolveSendableModelForUpstream(targetModel, isCLI)
		if resolved.Enum != "" {
			canon := resolved.CanonicalName
			if canon == "" {
				canon = targetModel
			}
			cfgObj = applyModelToCascadeConfigForMode(cfgObj, resolved.Enum, canon, allowSynth)
		}
	} else if cfgObj != nil {
		if patched, _, changed := sanitizeCascadeConfigModelForSendMode(cfgObj, cascadeID, "AutoCompact", isCLI); changed {
			cfgObj = patched
		}
	}
	if cfgObj != nil {
		cfgObj = stripPermissionFieldsFromCascadeConfig(cfgObj)
		msgMap["cascadeConfig"] = cfgObj
		applyOrchestratorAgentSpec(msgMap, cfgObj)
	}

	sendCtx, cancel := context.WithTimeout(ctx, sendUserCascadeUpstreamTimeout)
	defer cancel()
	respRaw, statusCode, sendErr := p.callUpstreamRPCLong(sendCtx, "SendUserCascadeMessage", msgMap)
	if sendErr != nil || statusCode != http.StatusOK {
		p.autoCompact.abortInFlight(cascadeID, opts.PreSteps, opts.Manual, now)
		if sendErr != nil {
			slog.Warn("[AutoCompact] SendUserCascadeMessage failed", "cascadeId", shortCascadeID(cascadeID), "err", sendErr)
			return nil, sendErr
		}
		errMsg := strings.TrimSpace(string(respRaw))
		slog.Warn("[AutoCompact] SendUserCascadeMessage returned non-200", "cascadeId", shortCascadeID(cascadeID), "status", statusCode, "body", errMsg)
		return nil, fmt.Errorf("upstream returned HTTP %d: %s", statusCode, errMsg)
	}

	p.autoCompact.commitSuccess(cascadeID, opts.Manual, now)
	ClearTrajectoryCache(cascadeID)
	MarkCascadeMutated(cascadeID, 4*time.Second)
	p.notifyStreamTouch(cascadeID)

	slog.Info("[AutoCompact] Dispatched /compact",
		"cascadeId", shortCascadeID(cascadeID),
		"manual", opts.Manual,
		"reason", opts.Reason,
		"source", opts.Source,
		"preUsedTokens", opts.PreUsedTokens,
	)
	return &AutoCompactTriggerResult{
		OK:            true,
		CascadeID:     cascadeID,
		Reason:        opts.Reason,
		PreUsedTokens: opts.PreUsedTokens,
	}, nil
}

// HandleAutoCompactTrigger serves POST /gateway/auto-compact/trigger for authenticated
// one-tap compaction from push notifications or settings actions.
func (p *Proxy) HandleAutoCompactTrigger(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if _, isGuest := auth.GuestShareFromContext(r.Context()); isGuest {
		writeJSONError(w, "forbidden: guest share cannot trigger compact", http.StatusForbidden)
		return
	}
	if dev, ok := auth.DeviceFromContext(r.Context()); ok && dev != nil {
		if dev.Platform == "guest" || strings.HasPrefix(dev.DeviceID, auth.GuestDevicePrefix) {
			writeJSONError(w, "forbidden: guest share cannot trigger compact", http.StatusForbidden)
			return
		}
	}

	uiLang := resolveRequestUILang(r)
	var req struct {
		CascadeID string `json:"cascadeId"`
		Source    string `json:"source,omitempty"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
		writeJSONError(w, "invalid JSON payload", http.StatusBadRequest)
		return
	}
	cascadeID := strings.TrimSpace(req.CascadeID)
	if cascadeID == "" {
		writeJSONError(w, "missing cascadeId", http.StatusBadRequest)
		return
	}

	// Verify live session state before sending /compact so lock-screen taps never collide with active runs.
	details, err := p.FetchTrajectoryDetails(cascadeID, 0)
	if err != nil || details == nil {
		status := http.StatusBadGateway
		if errors.Is(err, ErrUpstreamCascadeNotFound) {
			status = http.StatusNotFound
		} else if port, _ := p.ActiveUpstream(); port == 0 {
			status = http.StatusServiceUnavailable
		}
		msg := "failed to inspect session state"
		if err != nil {
			msg = err.Error()
		}
		writeJSONError(w, msg, status)
		return
	}

	busy := !isAutoCompactIdleStatus(details.Status) ||
		details.PendingInteraction != nil ||
		(details.CanProceed && !details.ProceedDismissed) ||
		len(details.QueuedMessages) > 0 ||
		HasActiveNonDaemonTasks(details.RunningTasks) ||
		details.HasRunningSubagents
	if busy {
		writeJSONError(w, i18n.T20For(
			uiLang,
			"会话正在运行或等待确认，暂无法压缩上下文",
			"會話正在執行或等待確認，暫無法壓縮上下文",
			"Session is currently running or awaiting confirmation; cannot compact right now",
			"セッションが実行中または確認待ちのため、今は圧縮できません",
			"Oturum şu anda çalışıyor veya onay bekliyor; şu an sıkıştırılamaz",
			"Phiên đang chạy hoặc chờ xác nhận, hiện không thể nén ngữ cảnh",
			"세션이 실행 중이거나 확인 대기 중이라 지금 압축할 수 없습니다",
			"A sessão está em execução ou aguardando confirmação; não é possível compactar agora",
			"Сессия выполняется или ожидает подтверждения — сейчас сжатие невозможно",
			"La sesión está en ejecución o esperando confirmación; no se puede compactar ahora",
			"Die Sitzung läuft gerade oder wartet auf Bestätigung; Komprimierung derzeit nicht möglich",
			"La session est en cours d'exécution ou en attente de confirmation ; impossible de compacter",
			"Sesi sedang berjalan atau menunggu konfirmasi; tidak dapat memadatkan sekarang",
			"เซสชันกำลังทำงานหรือรอการยืนยัน ยังไม่สามารถบีบอัดบริบทได้",
			"La sessione è in esecuzione o in attesa di conferma; impossibile compattare ora",
			"Sesja jest w trakcie działania lub czeka na potwierdzenie; nie można teraz skompaktować",
			"الجلسة قيد التشغيل أو بانتظار التأكيد؛ لا يمكن الضغط الآن",
			"Сесія виконується або очікує підтвердження — зараз стискання неможливе",
			"השיחה פועלת כעת או ממתינה לאישור; לא ניתן לדחוס כרגע",
			"Sesi sedang berjalan atau menunggu pengesahan; tidak boleh memadatkan sekarang",
		), http.StatusConflict)
		return
	}

	var preTokens int64
	var preCheckpoints int
	var modelHint string
	if details.ContextMeter != nil {
		preTokens = details.ContextMeter.UsedTokens
		preCheckpoints = details.ContextMeter.CheckpointCount
		modelHint = details.ContextMeter.ModelName
	}
	res, trigErr := p.TriggerAutoCompact(r.Context(), cascadeID, AutoCompactTriggerOpts{
		Manual:             true,
		Reason:             "manual_push",
		Source:             strings.TrimSpace(req.Source),
		PreUsedTokens:      preTokens,
		PreSteps:           details.TotalSteps,
		PreCheckpointCount: preCheckpoints,
		ModelHint:          modelHint,
	})
	if trigErr != nil {
		status := http.StatusBadGateway
		switch {
		case errors.Is(trigErr, ErrAutoCompactInFlight):
			status = http.StatusConflict
		case errors.Is(trigErr, ErrAutoCompactUpstreamDisabled):
			status = http.StatusServiceUnavailable
		case errors.Is(trigErr, ErrAutoCompactCommandMissing):
			status = http.StatusNotImplemented
		}
		writeJSONError(w, trigErr.Error(), status)
		return
	}
	writeJSONOK(w, res)
}
