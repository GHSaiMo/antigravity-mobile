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

	// 8b. Already-compacted session (Compacted=true or latest turn is /compact/CHECKPOINT) -> blocked.
	inCompacted := baseInput()
	inCompacted.ContextMeter.Compacted = true
	dec = EvaluateAutoCompactCandidate(baseCfg, inCompacted)
	if dec.ShouldTrigger || dec.SkipReason != "already_compacted" {
		t.Fatalf("expected already_compacted block when Compacted=true, got %+v", dec)
	}
	inLatestCompact := baseInput()
	inLatestCompact.ContextMeter.LastCheckpointStep = nil
	inLatestCompact.IsLatestTurnCompact = true
	dec = EvaluateAutoCompactCandidate(baseCfg, inLatestCompact)
	if dec.ShouldTrigger || dec.SkipReason != "already_compacted" {
		t.Fatalf("expected already_compacted block when IsLatestTurnCompact=true, got %+v", dec)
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

	// 11. Notify mode skips long-dormant (>24h) historical sessions even when modified after EnabledAt.
	cfgNotifyOldEnable := cfgNotify
	cfgNotifyOldEnable.EnabledAt = now.Add(-14 * 24 * time.Hour)
	inDormant := baseInput()
	inDormant.LastModifiedAt = now.Add(-36 * time.Hour)
	inDormant.IdleSince = now.Add(-36 * time.Hour)
	dec = EvaluateAutoCompactCandidate(cfgNotifyOldEnable, inDormant)
	if dec.ShouldTrigger || dec.SkipReason != "stale_session" {
		t.Fatalf("expected stale_session block for >24h dormant notify candidate, got %+v", dec)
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
	now := time.Now().UTC()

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

	// 5. HTTP POST /gateway/auto-compact/trigger succeeds (200) when session is IDLE and populates PreUsedTokens.
	upstreamStatus = "CASCADE_RUN_STATUS_IDLE"
	okReq := httptest.NewRequest(http.MethodPost, "/gateway/auto-compact/trigger", bytes.NewBufferString(`{"cascadeId":"cid-ac-1","source":"ios_notif_compact"}`))
	okRec := httptest.NewRecorder()
	p.HandleAutoCompactTrigger(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("idle session trigger status = %d, want 200 (body=%s)", okRec.Code, okRec.Body.String())
	}
	var triggerResp AutoCompactTriggerResult
	if err := json.Unmarshal(okRec.Body.Bytes(), &triggerResp); err != nil {
		t.Fatalf("decode HandleAutoCompactTrigger response: %v", err)
	}
	if triggerResp.PreUsedTokens != 181000 {
		t.Fatalf("HandleAutoCompactTrigger PreUsedTokens = %d, want 181000", triggerResp.PreUsedTokens)
	}
}

func TestEnrichContextMeterWithTrajectoryAndCompleteInFlightNoFalseCircuitTrip(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetSlashCommands"):
			_, _ = w.Write([]byte(`{"commands":[{"title":"Compact","info":{"name":"compact","type":"SLASH_COMMAND_TYPE_SYSTEM","modelFacingText":"COMPACT_SYS"}}]}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	p := NewProxy(inspector.NewInspector(10 * time.Second))
	p.SetTestUpstream(srv.Listener.Addr().(*net.TCPAddr).Port, "test-token")
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)

	rawBase := &ContextMeterItem{
		UsedTokens:      220000,
		MaxTokens:       1000000,
		Percentage:      22.0,
		TokensPerSecond: 483,
		ModelName:       "Orch Neon · High",
	}
	compactedDetails := &TrajectoryDetails{
		TotalSteps: 4,
		Steps: []TrajectoryStep{
			mustUnmarshalStep(t, `{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","metadata":{"createdAt":"2026-12-28T09:50:00Z"},"userInput":{"items":[{"text":"Implement Issue 202"}]}}`),
			mustUnmarshalStep(t, `{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","metadata":{"completedAt":"2026-12-28T09:55:00Z"},"plannerResponse":{"response":"Done."}}`),
			mustUnmarshalStep(t, `{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","metadata":{"createdAt":"2026-12-28T09:58:00Z"},"userInput":{"items":[{"item":{"slashCommand":{"info":{"name":"compact"}}}}]}}`),
			mustUnmarshalStep(t, `{"type":"CORTEX_STEP_TYPE_CHECKPOINT","status":"CORTEX_STEP_STATUS_DONE","metadata":{"completedAt":"2026-12-28T09:58:05Z"},"checkpoint":{"sessionSummary":"Implemented Issue 202 and verified clean git status."}}`),
		},
	}

	enriched := EnrichContextMeterWithTrajectory(rawBase, compactedDetails)
	if enriched == nil {
		t.Fatal("expected non-nil enriched ContextMeterItem")
	}
	if !enriched.Compacted {
		t.Fatalf("expected enriched.Compacted=true, got %+v", enriched)
	}
	if enriched.CheckpointCount != 1 || enriched.LastCheckpointStep == nil || *enriched.LastCheckpointStep != 3 {
		t.Fatalf("unexpected checkpoint metadata: count=%d last=%v", enriched.CheckpointCount, enriched.LastCheckpointStep)
	}
	if enriched.UsedTokens >= 50000 || enriched.Percentage >= 5.0 {
		t.Fatalf("expected post-compact watermark drop, got used=%d pct=%.1f", enriched.UsedTokens, enriched.Percentage)
	}
	if enriched.LastModelCallAt != "2026-12-28T09:55:00Z" || enriched.LastActivityAt != "2026-12-28T09:58:05Z" {
		t.Fatalf("unexpected timestamps: lastModelCall=%q lastActivity=%q", enriched.LastModelCallAt, enriched.LastActivityAt)
	}
	// Original cached base must never be mutated.
	if rawBase.UsedTokens != 220000 || rawBase.Compacted || rawBase.LastCheckpointStep != nil {
		t.Fatalf("rawBase was mutated: %+v", rawBase)
	}

	// CompleteAutoCompactInFlight with raw pre-compact meter (220K) + compacted trajectory
	// must recognize the post-compact reduction and NOT falsely trip the circuit breaker.
	if _, err := p.TriggerAutoCompact(context.Background(), "cid-enrich-ok", AutoCompactTriggerOpts{
		Manual:        false,
		Reason:        AutoCompactReasonThreshold,
		PreUsedTokens: 220000,
		PreSteps:      2,
		Now:           now,
	}); err != nil {
		t.Fatalf("TriggerAutoCompact failed: %v", err)
	}
	wasInFlight, tripped := p.CompleteAutoCompactInFlight("cid-enrich-ok", compactedDetails, rawBase, false, now.Add(5*time.Second))
	if !wasInFlight || tripped {
		t.Fatalf("expected clean completion without false circuit trip, got wasInFlight=%v tripped=%v", wasInFlight, tripped)
	}
	if p.AutoCompactSessionState("cid-enrich-ok").CircuitTripped {
		t.Fatalf("expected CircuitTripped=false after successful post-compact enrichment")
	}

	// Conversely, if no checkpoint succeeded (tokens still 220K), circuit breaker must still trip.
	noCPDetails := &TrajectoryDetails{
		TotalSteps: 3,
		Steps:      compactedDetails.Steps[:3],
	}
	if _, err := p.TriggerAutoCompact(context.Background(), "cid-enrich-nocp", AutoCompactTriggerOpts{
		Manual:        false,
		Reason:        AutoCompactReasonThreshold,
		PreUsedTokens: 220000,
		PreSteps:      2,
		Now:           now.Add(10 * time.Second),
	}); err != nil {
		t.Fatalf("TriggerAutoCompact cid-enrich-nocp failed: %v", err)
	}
	wasInFlight, tripped = p.CompleteAutoCompactInFlight("cid-enrich-nocp", noCPDetails, rawBase, false, now.Add(15*time.Second))
	if !wasInFlight || !tripped {
		t.Fatalf("expected circuit trip when no checkpoint reduced tokens, got wasInFlight=%v tripped=%v", wasInFlight, tripped)
	}
}

func mustUnmarshalStep(t *testing.T, raw string) TrajectoryStep {
	t.Helper()
	var s TrajectoryStep
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		t.Fatalf("unmarshal step failed: %v (raw=%s)", err, raw)
	}
	return s
}

func TestCompactTurnDetectionAndPayloadClassification(t *testing.T) {
	// 1. IsPureCompactUserInput classification.
	uiCases := []struct {
		name string
		raw  string
		want bool
	}{
		{"structured_compact", `{"items":[{"item":{"slashCommand":{"info":{"name":"compact"}}}}]}`, true},
		{"structured_compact_with_response", `{"userResponse":"/compact","items":[{"item":{"slashCommand":{"info":{"name":"compact"}}}}]}`, true},
		{"structured_compact_with_focus", `{"items":[{"item":{"slashCommand":{"info":{"name":"compact"}}}},{"text":" keep auth notes"}]}`, true},
		{"plain_text_compact", `{"items":[{"text":"/compact"}]}`, true},
		{"plain_text_compact_focus", `{"items":[{"text":"  /compact 重点保留架构决策"}]}`, true},
		{"user_response_only_compact", `{"userResponse":"/compact"}`, true},
		{"normal_question_mentioning_compact", `{"items":[{"text":"为什么 /compact 没生效"}]}`, false},
		{"different_prefix_command", `{"items":[{"text":"/compact-tool run"}]}`, false},
		{"mixed_slash_commands", `{"items":[{"item":{"slashCommand":{"info":{"name":"compact"}}}},{"item":{"slashCommand":{"info":{"name":"plan"}}}}]}`, false},
		{"compact_with_file_scope", `{"items":[{"item":{"slashCommand":{"info":{"name":"compact"}}}},{"item":{"file":{"absoluteUri":"file:///tmp/a.go"}}}]}`, false},
		{"compact_with_media", `{"items":[{"text":"/compact"}],"media":[{"uri":"file:///tmp/a.png"}]}`, false},
		{"normal_prompt", `{"items":[{"text":"refactor auth.go"}]}`, false},
	}
	for _, tc := range uiCases {
		var ui TrajectoryUserInput
		if err := json.Unmarshal([]byte(tc.raw), &ui); err != nil {
			t.Fatalf("%s: unmarshal failed: %v", tc.name, err)
		}
		if got := IsPureCompactUserInput(&ui); got != tc.want {
			t.Errorf("%s: IsPureCompactUserInput = %v, want %v", tc.name, got, tc.want)
		}
	}

	// 2. isPureCompactRawPayload classification.
	rawCases := []struct {
		name string
		raw  string
		want bool
	}{
		{"structured_slash", `{"cascadeId":"c1","items":[{"item":{"slashCommand":{"info":{"name":"compact"}}}}]}`, true},
		{"plain_items", `{"cascadeId":"c1","items":[{"text":"/compact"}]}`, true},
		{"legacy_text", `{"cascadeId":"c1","text":"/compact"}`, true},
		{"with_media", `{"cascadeId":"c1","items":[{"text":"/compact"}],"media":[{"mimeType":"image/png","inlineData":"abc"}]}`, false},
		{"other_slash", `{"cascadeId":"c1","items":[{"item":{"slashCommand":{"info":{"name":"plan"}}}}]}`, false},
		{"normal_sentence", `{"cascadeId":"c1","items":[{"text":"帮我看下 /compact 代码"}]}`, false},
	}
	for _, tc := range rawCases {
		var m map[string]interface{}
		if err := json.Unmarshal([]byte(tc.raw), &m); err != nil {
			t.Fatalf("%s: unmarshal failed: %v", tc.name, err)
		}
		if got := isPureCompactRawPayload(m); got != tc.want {
			t.Errorf("%s: isPureCompactRawPayload = %v, want %v", tc.name, got, tc.want)
		}
	}

	// 3. IsCompactOnlyTurn scenarios.
	normalUser := mustUnmarshalStep(t, `{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"items":[{"text":"重构 auth.go"}]}}`)
	normalTool := mustUnmarshalStep(t, `{"type":"CORTEX_STEP_TYPE_CODE_ACTION","status":"CORTEX_STEP_STATUS_DONE","codeAction":{"isArtifactFile":false}}`)
	normalReply := mustUnmarshalStep(t, `{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"已完成 auth.go 重构。"}}`)
	compactUser := mustUnmarshalStep(t, `{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"items":[{"item":{"slashCommand":{"info":{"name":"compact"}}}}]}}`)
	compactFocusUser := mustUnmarshalStep(t, `{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"items":[{"item":{"slashCommand":{"info":{"name":"compact"}}}},{"text":" 重点保留接口约束"}]}}`)
	cpDone := mustUnmarshalStep(t, `{"type":"CORTEX_STEP_TYPE_CHECKPOINT","status":"CORTEX_STEP_STATUS_DONE","checkpoint":{"sessionSummary":"Compacted"}}`)
	cpRunning := mustUnmarshalStep(t, `{"type":"CORTEX_STEP_TYPE_CHECKPOINT","status":"CORTEX_STEP_STATUS_RUNNING","checkpoint":{}}`)
	cpFailed := mustUnmarshalStep(t, `{"type":"CORTEX_STEP_TYPE_CHECKPOINT","status":"CORTEX_STEP_STATUS_DONE","checkpoint":{"modelSummarizationFailed":true}}`)
	errStep := mustUnmarshalStep(t, `{"type":"CORTEX_STEP_TYPE_ERROR_MESSAGE","status":"CORTEX_STEP_STATUS_DONE","errorMessage":{"shouldShowUser":true,"error":{"shortError":"compact failed"}}}`)

	// 3a. Pure /compact -> CHECKPOINT(DONE)
	if isC, failed := IsCompactOnlyTurn(&TrajectoryDetails{Steps: []TrajectoryStep{normalUser, normalReply, compactUser, cpDone}}, 2); !isC || failed {
		t.Fatalf("pure /compact: got (%v,%v), want (true,false)", isC, failed)
	}
	// 3b. /compact <focus> -> CHECKPOINT(DONE)
	if isC, failed := IsCompactOnlyTurn(&TrajectoryDetails{Steps: []TrajectoryStep{normalUser, normalReply, compactFocusUser, cpDone}}, 2); !isC || failed {
		t.Fatalf("/compact focus: got (%v,%v), want (true,false)", isC, failed)
	}
	// 3c. /compact <extra> that runs tools or replies post-checkpoint -> NOT compact-only
	if isC, _ := IsCompactOnlyTurn(&TrajectoryDetails{Steps: []TrajectoryStep{normalUser, compactFocusUser, cpDone, normalTool, normalReply}}, 1); isC {
		t.Fatalf("/compact with tools must NOT be classified as compact-only")
	}
	if isC, _ := IsCompactOnlyTurn(&TrajectoryDetails{Steps: []TrajectoryStep{normalUser, compactFocusUser, cpDone, normalReply}}, 1); isC {
		t.Fatalf("/compact <extra> with post-checkpoint reply must NOT be classified as compact-only")
	}
	// 3d. /compact with ModelSummarizationFailed or ERROR_MESSAGE -> (true, true)
	if isC, failed := IsCompactOnlyTurn(&TrajectoryDetails{Steps: []TrajectoryStep{normalUser, compactUser, cpFailed}}, 1); !isC || !failed {
		t.Fatalf("/compact ModelSummarizationFailed: got (%v,%v), want (true,true)", isC, failed)
	}
	if isC, failed := IsCompactOnlyTurn(&TrajectoryDetails{Steps: []TrajectoryStep{normalUser, compactUser, errStep}}, 1); !isC || !failed {
		t.Fatalf("/compact ERROR_MESSAGE: got (%v,%v), want (true,true)", isC, failed)
	}
	// 3e. Desktop implicit standalone CHECKPOINT without USER_INPUT (with known prevSteps=2 and restart prevSteps=0)
	if isC, failed := IsCompactOnlyTurn(&TrajectoryDetails{Steps: []TrajectoryStep{normalUser, normalReply, cpDone}}, 2); !isC || failed {
		t.Fatalf("desktop implicit compact (prevSteps=2): got (%v,%v), want (true,false)", isC, failed)
	}
	if isC, failed := IsCompactOnlyTurn(&TrajectoryDetails{Steps: []TrajectoryStep{normalUser, normalReply, cpDone}}, 0); !isC || failed {
		t.Fatalf("desktop implicit compact restart (prevSteps=0): got (%v,%v), want (true,false)", isC, failed)
	}
	// 3f. Real long task with mid-turn automatic upstream compaction -> MUST NOT be silenced!
	midTurnCompactDetails := &TrajectoryDetails{
		Steps: []TrajectoryStep{normalUser, normalTool, cpDone, normalTool, normalReply},
	}
	if isC, failed := IsCompactOnlyTurn(midTurnCompactDetails, 0); isC || failed {
		t.Fatalf("real task with mid-turn checkpoint must NOT be compact-only, got (%v,%v)", isC, failed)
	}

	// 4. IsCompactTurnRunning: suppresses running /compact and implicit desktop compact,
	//    but MUST NOT suppress a real task currently executing mid-turn CHECKPOINT!
	if !IsCompactTurnRunning(&TrajectoryDetails{Steps: []TrajectoryStep{normalUser, normalReply, compactUser, cpRunning}}, 2) {
		t.Fatalf("running /compact turn should return true")
	}
	if !IsCompactTurnRunning(&TrajectoryDetails{Steps: []TrajectoryStep{normalUser, normalReply, cpRunning}}, 2) {
		t.Fatalf("running implicit desktop compact with prevSteps=2 should return true")
	}
	if IsCompactTurnRunning(&TrajectoryDetails{Steps: []TrajectoryStep{normalUser, normalTool, cpRunning}}, 0) {
		t.Fatalf("mid-turn checkpoint inside a real user turn must NOT be treated as compact-only running")
	}
	if IsCompactTurnRunning(&TrajectoryDetails{Steps: []TrajectoryStep{normalUser, normalTool, cpRunning}}, 0) {
		t.Fatalf("mid-turn checkpoint with prevSteps=0 must return false")
	}

	// 5. IsCompactInFlightSuperseded: newer real prompt at >= preSteps supersedes stale inFlight.
	supersededDetails := &TrajectoryDetails{
		Steps: []TrajectoryStep{normalUser, normalReply, compactUser, cpDone, normalUser, normalReply},
	}
	if !IsCompactInFlightSuperseded(supersededDetails, 2) {
		t.Fatalf("expected newer non-compact USER_INPUT at idx 4 >= preSteps 2 to supersede inFlight")
	}
	if IsCompactInFlightSuperseded(&TrajectoryDetails{Steps: []TrajectoryStep{normalUser, normalReply, compactUser, cpDone}}, 2) {
		t.Fatalf("/compact USER_INPUT must NOT supersede its own inFlight marker")
	}
	if IsCompactInFlightSuperseded(&TrajectoryDetails{Steps: []TrajectoryStep{normalUser, normalReply}}, 12) {
		t.Fatalf("historical USER_INPUT at idx 0 < preSteps 12 must NOT supersede inFlight")
	}
}

func TestManualCompactInFlightConcurrencyTimeoutAndSendHandler(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if AutoCompactInFlightTimeout != 15*time.Minute {
		t.Fatalf("AutoCompactInFlightTimeout = %v, want 15m", AutoCompactInFlightTimeout)
	}

	var mu sync.Mutex
	sendStatus := http.StatusOK
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetSlashCommands"):
			_, _ = w.Write([]byte(`{"commands":[{"title":"Compact","info":{"name":"compact","type":"SLASH_COMMAND_TYPE_SYSTEM","modelFacingText":"COMPACT_SYS"}}]}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			mu.Lock()
			st := sendStatus
			mu.Unlock()
			w.WriteHeader(st)
			_, _ = w.Write([]byte(`{}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	p := NewProxy(inspector.NewInspector(10 * time.Second))
	p.SetTestUpstream(srv.Listener.Addr().(*net.TCPAddr).Port, "test-token")

	// 1. Concurrent manual compactions across multiple sessions succeed and respect 15m TTL.
	base := time.Date(2026, 12, 23, 8, 0, 0, 0, time.UTC)
	tok1 := p.MarkManualCompactInFlight("cid-m1", 10, base)
	tok2 := p.MarkManualCompactInFlight("cid-m2", 20, base)
	if tok1 == 0 || tok2 == 0 || tok1 == tok2 {
		t.Fatalf("expected distinct non-zero tokens, got %d and %d", tok1, tok2)
	}
	inF1, man1, pre1 := p.AutoCompactInFlightInfo("cid-m1", base.Add(10*time.Minute))
	if !inF1 || !man1 || pre1 != 10 {
		t.Fatalf("cid-m1 at +10m: got (%v,%v,%d), want (true,true,10)", inF1, man1, pre1)
	}
	inF2, man2, pre2 := p.AutoCompactInFlightInfo("cid-m2", base.Add(10*time.Minute))
	if !inF2 || !man2 || pre2 != 20 {
		t.Fatalf("cid-m2 at +10m: got (%v,%v,%d), want (true,true,20)", inF2, man2, pre2)
	}
	// Wrong token abort does not clear reservation; matching token does.
	p.AbortManualCompactInFlight("cid-m1", tok2)
	if inF, _, _ := p.AutoCompactInFlightInfo("cid-m1", base.Add(10*time.Minute)); !inF {
		t.Fatalf("mismatched token abort cleared cid-m1")
	}
	p.AbortManualCompactInFlight("cid-m1", tok1)
	if inF, _, _ := p.AutoCompactInFlightInfo("cid-m1", base.Add(10*time.Minute)); inF {
		t.Fatalf("matching token abort did not clear cid-m1")
	}
	// Past 15m TTL expires cleanly.
	if inF, _, _ := p.AutoCompactInFlightInfo("cid-m2", base.Add(16*time.Minute)); inF {
		t.Fatalf("expected cid-m2 to expire past 15m TTL")
	}

	// 2. HTTP SendUserCascadeMessage with plain "/compact" marks manual in-flight on 200 OK.
	reqOK := httptest.NewRequest(http.MethodPost, "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"cid-http-ok","items":[{"text":"/compact"}]}`))
	reqOK.Header.Set("Content-Type", "application/json")
	recOK := httptest.NewRecorder()
	p.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("SendUserCascadeMessage /compact status = %d, want 200 (body=%s)", recOK.Code, recOK.Body.String())
	}
	if inF, man, _ := p.AutoCompactInFlightInfo("cid-http-ok", time.Now()); !inF || !man {
		t.Fatalf("expected SendUserCascadeMessage /compact to mark manual in-flight, got (%v,%v)", inF, man)
	}

	// 3. HTTP SendUserCascadeMessage with /compact aborts manual in-flight on upstream 500 error.
	mu.Lock()
	sendStatus = http.StatusInternalServerError
	mu.Unlock()
	reqErr := httptest.NewRequest(http.MethodPost, "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"cid-http-err","items":[{"item":{"slashCommand":{"info":{"name":"compact"}}}}]}`))
	reqErr.Header.Set("Content-Type", "application/json")
	recErr := httptest.NewRecorder()
	p.ServeHTTP(recErr, reqErr)
	if recErr.Code != http.StatusInternalServerError {
		t.Fatalf("SendUserCascadeMessage error status = %d, want 500", recErr.Code)
	}
	if inF, _, _ := p.AutoCompactInFlightInfo("cid-http-err", time.Now()); inF {
		t.Fatalf("expected failed SendUserCascadeMessage /compact to abort manual in-flight marker")
	}
}
