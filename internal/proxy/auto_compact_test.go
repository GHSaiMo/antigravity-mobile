package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/inspector"
)

func TestAutoCompactPrefsPersistenceAndWatermark(t *testing.T) {
	dir := t.TempDir()
	prefsPath := filepath.Join(dir, "ai_assist_prefs.json")
	t.Setenv("MGY_AI_ASSIST_PREFS_PATH", prefsPath)

	var store aiAssistPrefsStore
	got := store.Get()
	if got.AutoCompactMode != AutoCompactModeOff {
		t.Fatalf("default AutoCompactMode = %q, want %q", got.AutoCompactMode, AutoCompactModeOff)
	}
	if got.AutoCompactThresholdPercent != DefaultAutoCompactThresholdPercent ||
		got.AutoCompactThresholdTokens != DefaultAutoCompactThresholdTokens ||
		got.AutoCompactSettleSec != DefaultAutoCompactSettleSec ||
		got.AutoCompactIdleEnabled ||
		got.AutoCompactIdleMinutes != DefaultAutoCompactIdleMinutes ||
		got.AutoCompactIdleMinTokens != DefaultAutoCompactIdleMinTokens {
		t.Fatalf("unexpected default auto-compact prefs: %+v", got)
	}
	if got.AutoCompactEnabledAt != "" {
		t.Fatalf("expected empty watermark when off, got %q", got.AutoCompactEnabledAt)
	}

	// Enable notify mode + explicit 0 token cap (disable absolute cap) + idle compact.
	modeNotify := AutoCompactModeNotify
	pct := 80
	zeroCap := int64(0)
	settle := 120
	idleOn := true
	idleMin := 20
	idleTok := int64(150000)
	updated, err := store.Update(AIAssistPrefsPatch{
		AutoCompactMode:             &modeNotify,
		AutoCompactThresholdPercent: &pct,
		AutoCompactThresholdTokens:  &zeroCap,
		AutoCompactSettleSec:        &settle,
		AutoCompactIdleEnabled:      &idleOn,
		AutoCompactIdleMinutes:      &idleMin,
		AutoCompactIdleMinTokens:    &idleTok,
	})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if updated.AutoCompactMode != AutoCompactModeNotify {
		t.Fatalf("mode = %q, want notify", updated.AutoCompactMode)
	}
	if updated.AutoCompactEnabledAt == "" {
		t.Fatalf("expected watermark to be stamped when enabling auto-compact")
	}
	if updated.AutoCompactThresholdTokens != 0 {
		t.Fatalf("explicit 0 token cap should persist as 0, got %d", updated.AutoCompactThresholdTokens)
	}
	firstWatermark := updated.AutoCompactEnabledAt

	// Reload from disk in a fresh store: watermark & explicit 0 token cap must survive!
	var store2 aiAssistPrefsStore
	reloaded := store2.Get()
	if reloaded.AutoCompactMode != AutoCompactModeNotify ||
		reloaded.AutoCompactEnabledAt != firstWatermark ||
		reloaded.AutoCompactThresholdPercent != 80 ||
		reloaded.AutoCompactThresholdTokens != 0 ||
		reloaded.AutoCompactSettleSec != 120 ||
		!reloaded.AutoCompactIdleEnabled ||
		reloaded.AutoCompactIdleMinutes != 20 ||
		reloaded.AutoCompactIdleMinTokens != 150000 {
		t.Fatalf("reloaded prefs mismatch: %+v", reloaded)
	}

	// Switching notify -> auto preserves the existing watermark.
	modeAuto := AutoCompactModeAuto
	updatedAuto, err := store2.Update(AIAssistPrefsPatch{AutoCompactMode: &modeAuto})
	if err != nil {
		t.Fatalf("Update notify->auto failed: %v", err)
	}
	if updatedAuto.AutoCompactEnabledAt != firstWatermark {
		t.Fatalf("notify->auto should preserve watermark, got %q want %q", updatedAuto.AutoCompactEnabledAt, firstWatermark)
	}

	// Turning off clears watermark.
	modeOff := AutoCompactModeOff
	updatedOff, err := store2.Update(AIAssistPrefsPatch{AutoCompactMode: &modeOff})
	if err != nil {
		t.Fatalf("Update ->off failed: %v", err)
	}
	if updatedOff.AutoCompactEnabledAt != "" {
		t.Fatalf("expected cleared watermark when disabled, got %q", updatedOff.AutoCompactEnabledAt)
	}

	// Backward compatibility: older disk file without autoCompactThresholdTokens keeps default 200000.
	if err := os.WriteFile(prefsPath, []byte(`{"engineSchemaVersion":2,"autoCompactMode":"auto"}`), 0o600); err != nil {
		t.Fatalf("write legacy prefs: %v", err)
	}
	var store3 aiAssistPrefsStore
	legacy := store3.Get()
	if legacy.AutoCompactThresholdTokens != DefaultAutoCompactThresholdTokens {
		t.Fatalf("legacy file missing autoCompactThresholdTokens should default to %d, got %d", DefaultAutoCompactThresholdTokens, legacy.AutoCompactThresholdTokens)
	}
	if legacy.AutoCompactEnabledAt == "" {
		t.Fatalf("legacy enabled file without watermark should backfill watermark")
	}
}

func TestEvaluateAutoCompactCandidateRulesAndGuardrails(t *testing.T) {
	now := time.Date(2026, 12, 21, 15, 0, 0, 0, time.UTC)
	enabledAt := now.Add(-30 * time.Minute)
	baseCfg := AutoCompactConfig{
		Mode:             AutoCompactModeAuto,
		EnabledAt:        enabledAt,
		ThresholdPercent: 75,
		ThresholdTokens:  200000,
		SettleDuration:   90 * time.Second,
		IdleEnabled:      true,
		IdleDuration:     15 * time.Minute,
		IdleMinTokens:    120000,
	}
	cpStep := 2
	baseInput := func() AutoCompactEvalInput {
		return AutoCompactEvalInput{
			Now:            now,
			Status:         "CASCADE_RUN_STATUS_IDLE",
			TotalSteps:     10,
			LastModifiedAt: now.Add(-2 * time.Minute),
			IdleSince:      now.Add(-2 * time.Minute),
			ContextMeter: &ContextMeterItem{
				UsedTokens:         155000,
				MaxTokens:          200000,
				Percentage:         77.5,
				LastModelCallAt:    now.Add(-2 * time.Minute).Format(time.RFC3339),
				LastCheckpointStep: &cpStep,
			},
			ScopeMatched: true,
		}
	}

	// 1. 200K model hits 75% (155K) after 2m settle -> triggers threshold.
	dec := EvaluateAutoCompactCandidate(baseCfg, baseInput())
	if !dec.ShouldTrigger || dec.Reason != AutoCompactReasonThreshold {
		t.Fatalf("expected threshold trigger on 200K@77.5%%, got %+v", dec)
	}

	// 2. 1M model hits 200K cap even though percentage is only 21% -> triggers threshold.
	in1M := baseInput()
	in1M.ContextMeter.MaxTokens = 1000000
	in1M.ContextMeter.UsedTokens = 210000
	in1M.ContextMeter.Percentage = 21.0
	dec = EvaluateAutoCompactCandidate(baseCfg, in1M)
	if !dec.ShouldTrigger || dec.Reason != AutoCompactReasonThreshold {
		t.Fatalf("expected 1M model to trigger on 200K absolute cap, got %+v", dec)
	}

	// 3. Disabling absolute token cap (0) keeps 1M@21% below threshold (when idle < 15m).
	cfgNoCap := baseCfg
	cfgNoCap.ThresholdTokens = 0
	dec = EvaluateAutoCompactCandidate(cfgNoCap, in1M)
	if dec.ShouldTrigger || dec.SkipReason != "wait_idle" {
		t.Fatalf("expected wait_idle when token cap disabled and idle 2m, got %+v", dec)
	}

	// 4. Settle window (<90s) defers trigger.
	inFresh := baseInput()
	inFresh.IdleSince = now.Add(-30 * time.Second)
	dec = EvaluateAutoCompactCandidate(baseCfg, inFresh)
	if dec.ShouldTrigger || dec.SkipReason != "wait_settle" {
		t.Fatalf("expected wait_settle at 30s idle, got %+v", dec)
	}

	// 5. Cold-cache idle pre-compact: 130K on 1M window (<75% and <200K) after 16m idle -> triggers idle.
	inIdle := baseInput()
	inIdle.ContextMeter.MaxTokens = 1000000
	inIdle.ContextMeter.UsedTokens = 130000
	inIdle.ContextMeter.Percentage = 13.0
	inIdle.IdleSince = now.Add(-16 * time.Minute)
	inIdle.LastModifiedAt = now.Add(-16 * time.Minute)
	inIdle.ContextMeter.LastModelCallAt = now.Add(-16 * time.Minute).Format(time.RFC3339)
	dec = EvaluateAutoCompactCandidate(baseCfg, inIdle)
	if !dec.ShouldTrigger || dec.Reason != AutoCompactReasonIdle {
		t.Fatalf("expected cold-cache idle trigger at 130K & 16m, got %+v", dec)
	}

	// 6. Idle pre-compact disabled -> skips below_threshold.
	cfgNoIdle := baseCfg
	cfgNoIdle.IdleEnabled = false
	dec = EvaluateAutoCompactCandidate(cfgNoIdle, inIdle)
	if dec.ShouldTrigger || dec.SkipReason != "below_threshold" {
		t.Fatalf("expected below_threshold with idle disabled, got %+v", dec)
	}

	// 7. Historical session modified before EnabledAt watermark -> blocked.
	inOld := baseInput()
	inOld.LastModifiedAt = enabledAt.Add(-1 * time.Minute)
	dec = EvaluateAutoCompactCandidate(baseCfg, inOld)
	if dec.ShouldTrigger || dec.SkipReason != "before_watermark" {
		t.Fatalf("expected before_watermark block, got %+v", dec)
	}

	// 8. Too few steps since last checkpoint (<6) -> blocked.
	inFew := baseInput()
	recentCp := 7
	inFew.ContextMeter.LastCheckpointStep = &recentCp
	dec = EvaluateAutoCompactCandidate(baseCfg, inFew)
	if dec.ShouldTrigger || dec.SkipReason != "too_few_steps" {
		t.Fatalf("expected too_few_steps block, got %+v", dec)
	}

	// 9. Safety state gates: pending action, canProceed, queued messages, bg work, child subagent, guest, voice, scope.
	cases := []struct {
		name   string
		mutate func(*AutoCompactEvalInput)
		want   string
	}{
		{"pending_action", func(i *AutoCompactEvalInput) { i.HasPendingAction = true }, "blocked_by_state"},
		{"can_proceed", func(i *AutoCompactEvalInput) { i.HasCanProceed = true }, "blocked_by_state"},
		{"queued_msgs", func(i *AutoCompactEvalInput) { i.HasQueuedMessages = true }, "blocked_by_state"},
		{"active_error", func(i *AutoCompactEvalInput) { i.HasActiveError = true }, "blocked_by_state"},
		{"running", func(i *AutoCompactEvalInput) { i.Status = "CASCADE_RUN_STATUS_RUNNING" }, "not_idle"},
		{"bg_work", func(i *AutoCompactEvalInput) { i.HasActiveBgWork = true }, "not_idle"},
		{"archived", func(i *AutoCompactEvalInput) { i.IsArchived = true }, "excluded_session_type"},
		{"subagent", func(i *AutoCompactEvalInput) { i.IsChildSubagent = true }, "excluded_session_type"},
		{"btw", func(i *AutoCompactEvalInput) { i.IsSideQuestion = true }, "excluded_session_type"},
		{"remote", func(i *AutoCompactEvalInput) { i.IsRemoteControl = true }, "excluded_session_type"},
		{"guest", func(i *AutoCompactEvalInput) { i.HasActiveGuestShare = true }, "excluded_session_type"},
		{"voice", func(i *AutoCompactEvalInput) { i.IsVoiceCallActive = true }, "excluded_session_type"},
		{"scope", func(i *AutoCompactEvalInput) { i.ScopeMatched = false }, "scope_excluded"},
		{"cooldown", func(i *AutoCompactEvalInput) { i.SessionState.LastTriggeredAt = now.Add(-5 * time.Minute) }, "cooldown"},
		{"circuit", func(i *AutoCompactEvalInput) {
			i.SessionState.CircuitTripped = true
			i.SessionState.TrippedAtSteps = 10
		}, "circuit_open"},
	}
	for _, tc := range cases {
		in := baseInput()
		tc.mutate(&in)
		got := EvaluateAutoCompactCandidate(baseCfg, in)
		if got.ShouldTrigger || got.SkipReason != tc.want {
			t.Fatalf("%s: got %+v, want skip %q", tc.name, got, tc.want)
		}
	}

	// 10. Notify mode dedups repeated alerts at same step count.
	cfgNotify := baseCfg
	cfgNotify.Mode = AutoCompactModeNotify
	inNotified := baseInput()
	inNotified.SessionState.LastNotifiedStep = 10
	inNotified.SessionState.LastNotifiedKind = AutoCompactReasonThreshold
	dec = EvaluateAutoCompactCandidate(cfgNotify, inNotified)
	if dec.ShouldTrigger || dec.SkipReason != "already_notified" {
		t.Fatalf("expected already_notified dedup, got %+v", dec)
	}
}

func TestMatchesAutoCompactScopeSharedWithRehydrate(t *testing.T) {
	wsDir := t.TempDir()
	otherDir := t.TempDir()

	summary := map[string]interface{}{
		"workspaces": []interface{}{
			map[string]interface{}{
				"workspaceFolderAbsoluteUri": localPathToFileURI(wsDir),
			},
		},
	}

	cfgIncludeMatch := AutoCompactConfig{Scope: RehydrateScopeInclude, ScopePaths: []string{wsDir}}
	if !MatchesAutoCompactScope(cfgIncludeMatch, summary) {
		t.Fatalf("expected include scope to match %s", wsDir)
	}
	cfgIncludeMiss := AutoCompactConfig{Scope: RehydrateScopeInclude, ScopePaths: []string{otherDir}}
	if MatchesAutoCompactScope(cfgIncludeMiss, summary) {
		t.Fatalf("expected include scope to reject %s", wsDir)
	}
	cfgExclude := AutoCompactConfig{Scope: RehydrateScopeExclude, ScopePaths: []string{wsDir}}
	if MatchesAutoCompactScope(cfgExclude, summary) {
		t.Fatalf("expected exclude scope to reject %s", wsDir)
	}

	// Verify both standard 3-slash and legacy 2-slash Windows drive URIs decode with their drive letter intact.
	for _, rawURI := range []string{
		"file:///C:/Users/alice/repo",
		"file:///C%3A/Users/alice/repo",
		"file://C:/Users/alice/repo",
	} {
		got := filepath.ToSlash(fileURIOrPathToLocalPath(rawURI))
		if got != "C:/Users/alice/repo" {
			t.Fatalf("fileURIOrPathToLocalPath(%q) = %q, want %q", rawURI, got, "C:/Users/alice/repo")
		}
	}
}

func TestTriggerAutoCompactAndHTTPHandlerAndCircuitBreaker(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var mu sync.Mutex
	var capturedPayloads []map[string]interface{}
	upstreamStatus := "CASCADE_RUN_STATUS_IDLE"

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetSlashCommands"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"commands":[{"title":"Compact","description":"Compact context","info":{"name":"compact","type":"SLASH_COMMAND_TYPE_SYSTEM","modelFacingText":"COMPACT_SYS"}}]}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			raw, _ := io.ReadAll(r.Body)
			var payload map[string]interface{}
			_ = json.Unmarshal(raw, &payload)
			mu.Lock()
			capturedPayloads = append(capturedPayloads, payload)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			w.Header().Set("Content-Type", "application/json")
			resp := map[string]interface{}{
				"status":   upstreamStatus,
				"numSteps": 12,
				"trajectory": map[string]interface{}{
					"trajectoryId": "traj-ac-1",
					"steps":        []interface{}{},
				},
			}
			_ = json.NewEncoder(w).Encode(resp)
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectoryGeneratorMetadata"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"generatorMetadata":[{"chatModel":{"model":"MODEL_PLACEHOLDER_M318","usage":{"inputTokens":"180000","outputTokens":"1000"}}}]}`))
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	p := NewProxy(inspector.NewInspector(10 * time.Second))
	p.SetTestUpstream(srv.Listener.Addr().(*net.TCPAddr).Port, "test-token")
	now := time.Date(2026, 12, 21, 15, 0, 0, 0, time.UTC)

	// 1. Trigger automatic /compact and verify payload + in-flight tracking + concurrency guard.
	res, err := p.TriggerAutoCompact(context.Background(), "cid-ac-1", AutoCompactTriggerOpts{
		Manual:        false,
		Reason:        AutoCompactReasonThreshold,
		Source:        "test",
		PreUsedTokens: 180000,
		PreSteps:      12,
		Now:           now,
	})
	if err != nil || res == nil || !res.OK {
		t.Fatalf("TriggerAutoCompact failed: res=%+v err=%v", res, err)
	}
	if !p.IsAutoCompactInFlight("cid-ac-1") {
		t.Fatalf("expected cid-ac-1 to be marked in-flight")
	}

	// Second concurrent auto trigger for another cascade must be rejected (max 1 concurrent).
	if _, err := p.TriggerAutoCompact(context.Background(), "cid-ac-2", AutoCompactTriggerOpts{
		Manual: false,
		Reason: AutoCompactReasonThreshold,
		Now:    now.Add(time.Second),
	}); err != ErrAutoCompactInFlight {
		t.Fatalf("expected ErrAutoCompactInFlight for concurrent auto compact, got %v", err)
	}

	mu.Lock()
	if len(capturedPayloads) != 1 {
		t.Fatalf("capturedPayloads = %d, want 1", len(capturedPayloads))
	}
	rawPayload, _ := json.Marshal(capturedPayloads[0])
	mu.Unlock()
	if !strings.Contains(string(rawPayload), `"COMPACT_SYS"`) || !strings.Contains(string(rawPayload), `"cid-ac-1"`) {
		t.Fatalf("unexpected SendUserCascadeMessage payload: %s", string(rawPayload))
	}

	// 2. Completing with <15% reduction trips the circuit breaker.
	wasInFlight, tripped := p.CompleteAutoCompactInFlight("cid-ac-1", &TrajectoryDetails{TotalSteps: 13}, &ContextMeterItem{UsedTokens: 170000}, false, now.Add(10*time.Second))
	if !wasInFlight || !tripped {
		t.Fatalf("expected in-flight completion to trip circuit breaker on <15%% drop, got wasInFlight=%v tripped=%v", wasInFlight, tripped)
	}
	if !p.AutoCompactSessionState("cid-ac-1").CircuitTripped {
		t.Fatalf("expected CircuitTripped=true")
	}
	// User advancing session beyond trippedAtSteps+1 clears the circuit breaker.
	p.ObserveAutoCompactUserProgress("cid-ac-1", 15)
	if p.AutoCompactSessionState("cid-ac-1").CircuitTripped {
		t.Fatalf("expected user progress to clear CircuitTripped")
	}

	// 3. HTTP POST /gateway/auto-compact/trigger rejects guests with 403.
	guestReq := httptest.NewRequest(http.MethodPost, "/gateway/auto-compact/trigger", bytes.NewBufferString(`{"cascadeId":"cid-ac-1"}`))
	guestReq = guestReq.WithContext(context.WithValue(guestReq.Context(), auth.DeviceContextKey, &auth.PairedDevice{DeviceID: auth.GuestDevicePrefix + "1", Platform: "guest"}))
	guestRec := httptest.NewRecorder()
	p.HandleAutoCompactTrigger(guestRec, guestReq)
	if guestRec.Code != http.StatusForbidden {
		t.Fatalf("guest trigger status = %d, want 403", guestRec.Code)
	}

	// 4. HTTP POST /gateway/auto-compact/trigger returns 409 when session is RUNNING.
	upstreamStatus = "CASCADE_RUN_STATUS_RUNNING"
	busyReq := httptest.NewRequest(http.MethodPost, "/gateway/auto-compact/trigger", bytes.NewBufferString(`{"cascadeId":"cid-ac-1","source":"ios_notif_compact"}`))
	busyRec := httptest.NewRecorder()
	p.HandleAutoCompactTrigger(busyRec, busyReq)
	if busyRec.Code != http.StatusConflict {
		t.Fatalf("running session trigger status = %d, want 409 (body=%s)", busyRec.Code, busyRec.Body.String())
	}

	// 5. HTTP POST /gateway/auto-compact/trigger succeeds (200) when session is IDLE.
	upstreamStatus = "CASCADE_RUN_STATUS_IDLE"
	okReq := httptest.NewRequest(http.MethodPost, "/gateway/auto-compact/trigger", bytes.NewBufferString(`{"cascadeId":"cid-ac-1","source":"ios_notif_compact"}`))
	okRec := httptest.NewRecorder()
	p.HandleAutoCompactTrigger(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("idle session trigger status = %d, want 200 (body=%s)", okRec.Code, okRec.Body.String())
	}
}
