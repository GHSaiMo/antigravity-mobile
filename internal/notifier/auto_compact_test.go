package notifier

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
)

type capturePushSender struct {
	mu       sync.Mutex
	payloads []PushPayload
}

func (c *capturePushSender) Name() string { return "capture" }
func (c *capturePushSender) Send(_ context.Context, p PushPayload) error {
	c.mu.Lock()
	c.payloads = append(c.payloads, p)
	c.mu.Unlock()
	return nil
}

func (c *capturePushSender) snapshot() []PushPayload {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]PushPayload, len(c.payloads))
	copy(out, c.payloads)
	return out
}

func newTestProxyForNotifier(t *testing.T, srv *httptest.Server) *proxy.Proxy {
	t.Helper()
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	p := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
	p.SetTestUpstream(port, "test-csrf")
	return p
}

func TestWatcherAutoCompactNotifyAndSuppressCompletion(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MGY_AI_ASSIST_PREFS_PATH", filepath.Join(t.TempDir(), "ai_assist_prefs.json"))

	baseNow := time.Date(2026, 12, 21, 15, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	curStatus := "CASCADE_RUN_STATUS_IDLE"
	curSteps := 12
	curModTime := baseNow.Add(-5 * time.Minute).Format(time.RFC3339) // BEFORE enabling watermark initially
	var sendCalls int

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		st := curStatus
		steps := curSteps
		mod := curModTime
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"trajectorySummaries": map[string]interface{}{
					"cid-watch-ac": map[string]interface{}{
						"status":           st,
						"stepCount":        steps,
						"summary":          "Long Coding Session",
						"lastModifiedTime": mod,
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"status":        st,
				"numTotalSteps": steps,
				"trajectory": map[string]interface{}{
					"trajectoryId": "traj-watch-ac",
					"steps": []interface{}{
						map[string]interface{}{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
						map[string]interface{}{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]interface{}{"response": "Done 1."}},
						map[string]interface{}{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
						map[string]interface{}{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]interface{}{"response": "Done 2."}},
						map[string]interface{}{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
						map[string]interface{}{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]interface{}{"response": "All done."}},
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectoryGeneratorMetadata"):
			_, _ = w.Write([]byte(`{"generatorMetadata":[{"chatModel":{"model":"MODEL_PLACEHOLDER_M318","chatStartMetadata":{"contextWindowMetadata":{"maxContextTokens":"200000"}},"usage":{"inputTokens":"165000","outputTokens":"1500"}}}]}`))
		case strings.HasSuffix(r.URL.Path, "/GetSlashCommands"):
			_, _ = w.Write([]byte(`{"commands":[{"title":"Compact","info":{"name":"compact","type":"SLASH_COMMAND_TYPE_SYSTEM","modelFacingText":"COMPACT_SYS"}}]}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			mu.Lock()
			sendCalls++
			mu.Unlock()
			_, _ = w.Write([]byte(`{}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	p := newTestProxyForNotifier(t, srv)
	sender := &capturePushSender{}
	n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)

	curTime := baseNow
	w := NewWatcher(p, n)
	w.nowFunc = func() time.Time { return curTime }
	w.autoCompactEvalInterval = time.Millisecond

	// Initial sync.
	w.scanOnce()

	// Enable notify mode via HTTP handler so AutoCompactEnabledAt watermark is stamped (~time.Now()).
	patchReq := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", strings.NewReader(`{"autoCompactMode":"notify","autoCompactThresholdPercent":75,"autoCompactThresholdTokens":200000,"autoCompactSettleSec":90}`))
	patchRec := httptest.NewRecorder()
	p.HandleAIAssistPrefs(patchRec, patchReq)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("patch prefs failed: %d %s", patchRec.Code, patchRec.Body.String())
	}

	// Watermark guard: old session (lastModifiedTime before watermark) must NOT notify.
	curTime = time.Now().UTC().Add(3 * time.Minute)
	w.scanOnce()
	if got := sender.snapshot(); len(got) != 0 {
		t.Fatalf("historical session before watermark should not trigger notify, got %+v", got)
	}

	// Simulate fresh activity AFTER enabling watermark, then advance monotonically by 2 minutes (>90s settle).
	afterEnable := curTime.Add(10 * time.Second)
	mu.Lock()
	curModTime = afterEnable.Format(time.RFC3339Nano)
	mu.Unlock()
	curTime = afterEnable.Add(2 * time.Minute)
	w.scanOnce()

	pushes := sender.snapshot()
	if len(pushes) != 1 {
		t.Fatalf("expected 1 auto_compact suggestion push, got %d (%+v)", len(pushes), pushes)
	}
	if pushes[0].Category != "antigravity_auto_compact" {
		t.Fatalf("push category = %q, want antigravity_auto_compact", pushes[0].Category)
	}
	if pushes[0].Level != "active" {
		t.Fatalf("push level = %q, want active", pushes[0].Level)
	}

	// Second scan at same step count must be deduped (still 1 push).
	curTime = curTime.Add(30 * time.Second)
	w.scanOnce()
	if len(sender.snapshot()) != 1 {
		t.Fatalf("expected duplicate notify push to be suppressed, got %d", len(sender.snapshot()))
	}

	// Now verify completion suppression when an auto-compact turn runs RUNNING -> COMPLETED.
	if _, err := p.TriggerAutoCompact(context.Background(), "cid-watch-ac", proxy.AutoCompactTriggerOpts{
		Manual:        false,
		Reason:        proxy.AutoCompactReasonThreshold,
		PreUsedTokens: 165000,
		PreSteps:      12,
		Now:           curTime,
	}); err != nil {
		t.Fatalf("TriggerAutoCompact failed: %v", err)
	}
	mu.Lock()
	curStatus = "CASCADE_RUN_STATUS_RUNNING"
	curSteps = 13
	mu.Unlock()
	curTime = curTime.Add(5 * time.Second)
	w.scanOnce()

	mu.Lock()
	curStatus = "CASCADE_RUN_STATUS_COMPLETED"
	curSteps = 14
	mu.Unlock()
	curTime = curTime.Add(5 * time.Second)
	w.scanOnce()

	// No "Task Completed" push should be sent for the gateway-initiated auto-compact turn!
	if got := sender.snapshot(); len(got) != 1 {
		t.Fatalf("expected auto-compact completion push to be suppressed (still 1 total push), got %d: %+v", len(got), got)
	}
	if p.IsAutoCompactInFlight("cid-watch-ac") {
		t.Fatalf("expected in-flight state to be cleared after completion")
	}
	mu.Lock()
	if sendCalls != 1 {
		t.Fatalf("sendCalls = %d, want 1", sendCalls)
	}
	mu.Unlock()
}

func TestWatcherManualDesktopTimeoutRestartAndFailureSemantics(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	type sessionFixture struct {
		status string
		steps  []interface{}
		failAt int // >0 returns HTTP 500 for GetCascadeTrajectory
	}
	var mu sync.Mutex
	sessions := map[string]*sessionFixture{
		"cid-manual-ok": {
			status: "CASCADE_RUN_STATUS_IDLE",
			steps: []interface{}{
				map[string]interface{}{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": map[string]interface{}{"items": []interface{}{map[string]interface{}{"text": "initial task"}}}},
				map[string]interface{}{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]interface{}{"response": "done"}},
			},
		},
		"cid-manual-err": {
			status: "CASCADE_RUN_STATUS_IDLE",
			steps: []interface{}{
				map[string]interface{}{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": map[string]interface{}{"items": []interface{}{map[string]interface{}{"text": "initial"}}}},
				map[string]interface{}{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]interface{}{"response": "done"}},
			},
		},
		"cid-manual-cpfail": {
			status: "CASCADE_RUN_STATUS_IDLE",
			steps: []interface{}{
				map[string]interface{}{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": map[string]interface{}{"items": []interface{}{map[string]interface{}{"text": "initial"}}}},
				map[string]interface{}{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]interface{}{"response": "done"}},
			},
		},
		"cid-auto-err": {
			status: "CASCADE_RUN_STATUS_IDLE",
			steps: []interface{}{
				map[string]interface{}{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": map[string]interface{}{"items": []interface{}{map[string]interface{}{"text": "initial"}}}},
				map[string]interface{}{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]interface{}{"response": "done"}},
			},
		},
		"cid-desktop-implicit": {
			status: "CASCADE_RUN_STATUS_IDLE",
			steps: []interface{}{
				map[string]interface{}{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": map[string]interface{}{"items": []interface{}{map[string]interface{}{"text": "build backend"}}}},
				map[string]interface{}{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]interface{}{"response": "built"}},
			},
		},
		"cid-midturn-task": {
			status: "CASCADE_RUN_STATUS_IDLE",
			steps: []interface{}{
				map[string]interface{}{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": map[string]interface{}{"items": []interface{}{map[string]interface{}{"text": "old"}}}},
				map[string]interface{}{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]interface{}{"response": "old done"}},
			},
		},
		"cid-superseded": {
			status: "CASCADE_RUN_STATUS_IDLE",
			steps: []interface{}{
				map[string]interface{}{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": map[string]interface{}{"items": []interface{}{map[string]interface{}{"text": "old"}}}},
				map[string]interface{}{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]interface{}{"response": "old done"}},
			},
		},
		"cid-retry-fallback": {
			status: "CASCADE_RUN_STATUS_IDLE",
			steps: []interface{}{
				map[string]interface{}{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": map[string]interface{}{"items": []interface{}{map[string]interface{}{"text": "old"}}}},
				map[string]interface{}{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]interface{}{"response": "old done"}},
			},
		},
	}

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			mu.Lock()
			summaries := make(map[string]interface{}, len(sessions))
			for cid, fx := range sessions {
				summaries[cid] = map[string]interface{}{
					"status":    fx.status,
					"stepCount": len(fx.steps),
					"summary":   "Session " + cid,
				}
			}
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"trajectorySummaries": summaries})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			var body struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			fx := sessions[body.CascadeID]
			if fx == nil {
				mu.Unlock()
				http.NotFound(w, r)
				return
			}
			if fx.failAt > 0 {
				mu.Unlock()
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"error":"transient upstream failure"}`))
				return
			}
			st := fx.status
			stepsCopy := append([]interface{}(nil), fx.steps...)
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"status":        st,
				"numTotalSteps": len(stepsCopy),
				"trajectory": map[string]interface{}{
					"trajectoryId": "traj-" + body.CascadeID,
					"steps":        stepsCopy,
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetSlashCommands"):
			_, _ = w.Write([]byte(`{"commands":[{"title":"Compact","info":{"name":"compact","type":"SLASH_COMMAND_TYPE_SYSTEM","modelFacingText":"COMPACT_SYS"}}]}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	p := newTestProxyForNotifier(t, srv)
	sender := &capturePushSender{}
	n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)

	var liveMu sync.Mutex
	var liveUpdates []string
	var liveEnds []string
	n.EnableHubRelay(nil,
		func(d *proxy.TrajectoryDetails) {
			liveMu.Lock()
			liveUpdates = append(liveUpdates, d.CascadeID)
			liveMu.Unlock()
		},
		func(cascadeID, _, state string, _ int) {
			liveMu.Lock()
			liveEnds = append(liveEnds, cascadeID+":"+state)
			liveMu.Unlock()
		},
	)

	curTime := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	w := NewWatcher(p, n)
	w.nowFunc = func() time.Time { return curTime }
	w.scanOnce() // initial sync

	compactStep := map[string]interface{}{
		"type":   "CORTEX_STEP_TYPE_USER_INPUT",
		"status": "CORTEX_STEP_STATUS_DONE",
		"userInput": map[string]interface{}{
			"items": []interface{}{
				map[string]interface{}{"item": map[string]interface{}{"slashCommand": map[string]interface{}{"info": map[string]interface{}{"name": "compact"}}}},
			},
		},
	}
	cpDone := map[string]interface{}{"type": "CORTEX_STEP_TYPE_CHECKPOINT", "status": "CORTEX_STEP_STATUS_DONE", "checkpoint": map[string]interface{}{"sessionSummary": "ok"}}
	cpFailed := map[string]interface{}{"type": "CORTEX_STEP_TYPE_CHECKPOINT", "status": "CORTEX_STEP_STATUS_DONE", "checkpoint": map[string]interface{}{"modelSummarizationFailed": true}}
	errStep := map[string]interface{}{"type": "CORTEX_STEP_TYPE_ERROR_MESSAGE", "status": "CORTEX_STEP_STATUS_DONE", "errorMessage": map[string]interface{}{"shouldShowUser": true, "error": map[string]interface{}{"shortError": "compact error"}}}

	// Helper to clear the 250ms trajectory cache after mutating mock server state in rapid back-to-back scans.
	invalidate := func(cid string) {
		proxy.ClearTrajectoryCache(cid)
	}

	// 1. Manual /compact (>16m long duration so inFlight expires!) -> still silenced via trajectory detection, zero Live Updates!
	p.MarkManualCompactInFlight("cid-manual-ok", 2, curTime)
	mu.Lock()
	sessions["cid-manual-ok"].status = "CASCADE_RUN_STATUS_RUNNING"
	sessions["cid-manual-ok"].steps = append(sessions["cid-manual-ok"].steps, compactStep)
	mu.Unlock()
	invalidate("cid-manual-ok")
	curTime = curTime.Add(5 * time.Second)
	w.scanOnce()

	// Also verify OnTrajectoryUpdate suppresses Live Activity while compacting.
	n.OnTrajectoryUpdate(&proxy.TrajectoryDetails{
		CascadeID: "cid-manual-ok",
		Status:    "CASCADE_RUN_STATUS_RUNNING",
		Steps: []proxy.TrajectoryStep{
			{Type: "CORTEX_STEP_TYPE_USER_INPUT", UserInput: &proxy.TrajectoryUserInput{UserResponse: "/compact"}},
		},
	})

	// Advance 20 minutes (>15m TTL so inFlight expires) and complete with CHECKPOINT.
	curTime = curTime.Add(20 * time.Minute)
	mu.Lock()
	sessions["cid-manual-ok"].status = "CASCADE_RUN_STATUS_COMPLETED"
	sessions["cid-manual-ok"].steps = append(sessions["cid-manual-ok"].steps, cpDone)
	mu.Unlock()
	invalidate("cid-manual-ok")
	w.scanOnce()

	// 2. Manual /compact failing with ERROR_MESSAGE -> MUST keep NotifyFailed!
	p.MarkManualCompactInFlight("cid-manual-err", 2, curTime)
	mu.Lock()
	sessions["cid-manual-err"].status = "CASCADE_RUN_STATUS_RUNNING"
	sessions["cid-manual-err"].steps = append(sessions["cid-manual-err"].steps, compactStep)
	mu.Unlock()
	invalidate("cid-manual-err")
	curTime = curTime.Add(3 * time.Second)
	w.scanOnce()
	mu.Lock()
	sessions["cid-manual-err"].status = "CASCADE_RUN_STATUS_ERROR"
	sessions["cid-manual-err"].steps = append(sessions["cid-manual-err"].steps, errStep)
	mu.Unlock()
	invalidate("cid-manual-err")
	curTime = curTime.Add(3 * time.Second)
	w.scanOnce()

	// 3. Manual /compact failing with ModelSummarizationFailed (status IDLE, no ERROR_MESSAGE) -> MUST keep NotifyFailed!
	p.MarkManualCompactInFlight("cid-manual-cpfail", 2, curTime)
	mu.Lock()
	sessions["cid-manual-cpfail"].status = "CASCADE_RUN_STATUS_RUNNING"
	sessions["cid-manual-cpfail"].steps = append(sessions["cid-manual-cpfail"].steps, compactStep)
	mu.Unlock()
	invalidate("cid-manual-cpfail")
	curTime = curTime.Add(3 * time.Second)
	w.scanOnce()
	mu.Lock()
	sessions["cid-manual-cpfail"].status = "CASCADE_RUN_STATUS_IDLE"
	sessions["cid-manual-cpfail"].steps = append(sessions["cid-manual-cpfail"].steps, cpFailed)
	mu.Unlock()
	invalidate("cid-manual-cpfail")
	curTime = curTime.Add(3 * time.Second)
	w.scanOnce()

	// 4. Background auto-compact (Manual: false) failing -> MUST stay silent and trip circuit breaker!
	if _, err := p.TriggerAutoCompact(context.Background(), "cid-auto-err", proxy.AutoCompactTriggerOpts{
		Manual:        false,
		Reason:        proxy.AutoCompactReasonThreshold,
		PreUsedTokens: 170000,
		PreSteps:      2,
		Now:           curTime,
	}); err != nil {
		t.Fatalf("TriggerAutoCompact cid-auto-err failed: %v", err)
	}
	mu.Lock()
	sessions["cid-auto-err"].status = "CASCADE_RUN_STATUS_RUNNING"
	sessions["cid-auto-err"].steps = append(sessions["cid-auto-err"].steps, compactStep)
	mu.Unlock()
	invalidate("cid-auto-err")
	curTime = curTime.Add(3 * time.Second)
	w.scanOnce()
	mu.Lock()
	sessions["cid-auto-err"].status = "CASCADE_RUN_STATUS_IDLE"
	sessions["cid-auto-err"].steps = append(sessions["cid-auto-err"].steps, cpFailed)
	mu.Unlock()
	invalidate("cid-auto-err")
	curTime = curTime.Add(3 * time.Second)
	w.scanOnce()
	if !p.AutoCompactSessionState("cid-auto-err").CircuitTripped {
		t.Fatalf("expected failed auto-compact to trip circuit breaker")
	}

	// 5. Desktop implicit standalone CHECKPOINT (zero inFlight, no new USER_INPUT) -> silenced!
	mu.Lock()
	sessions["cid-desktop-implicit"].status = "CASCADE_RUN_STATUS_RUNNING"
	sessions["cid-desktop-implicit"].steps = append(sessions["cid-desktop-implicit"].steps, map[string]interface{}{"type": "CORTEX_STEP_TYPE_CHECKPOINT", "status": "CORTEX_STEP_STATUS_RUNNING"})
	mu.Unlock()
	invalidate("cid-desktop-implicit")
	curTime = curTime.Add(3 * time.Second)
	w.scanOnce()
	mu.Lock()
	sessions["cid-desktop-implicit"].status = "CASCADE_RUN_STATUS_IDLE"
	sessions["cid-desktop-implicit"].steps[len(sessions["cid-desktop-implicit"].steps)-1] = cpDone
	mu.Unlock()
	invalidate("cid-desktop-implicit")
	curTime = curTime.Add(3 * time.Second)
	w.scanOnce()

	// 6. Real coding task with mid-turn automatic upstream CHECKPOINT -> MUST notify completed AND emit Live Update!
	mu.Lock()
	sessions["cid-midturn-task"].status = "CASCADE_RUN_STATUS_RUNNING"
	sessions["cid-midturn-task"].steps = append(sessions["cid-midturn-task"].steps,
		map[string]interface{}{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": map[string]interface{}{"items": []interface{}{map[string]interface{}{"text": "refactor auth.go"}}}},
		map[string]interface{}{"type": "CORTEX_STEP_TYPE_CHECKPOINT", "status": "CORTEX_STEP_STATUS_RUNNING"},
	)
	mu.Unlock()
	invalidate("cid-midturn-task")
	curTime = curTime.Add(3 * time.Second)
	w.scanOnce()
	mu.Lock()
	sessions["cid-midturn-task"].status = "CASCADE_RUN_STATUS_COMPLETED"
	sessions["cid-midturn-task"].steps[len(sessions["cid-midturn-task"].steps)-1] = cpDone
	sessions["cid-midturn-task"].steps = append(sessions["cid-midturn-task"].steps,
		map[string]interface{}{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]interface{}{"response": "refactored auth.go cleanly"}},
	)
	mu.Unlock()
	invalidate("cid-midturn-task")
	curTime = curTime.Add(3 * time.Second)
	w.scanOnce()

	// 7. Stale inFlight superseded by user sending a real follow-up prompt right after /compact -> MUST notify completed!
	p.MarkManualCompactInFlight("cid-superseded", 2, curTime)
	mu.Lock()
	sessions["cid-superseded"].status = "CASCADE_RUN_STATUS_RUNNING"
	sessions["cid-superseded"].steps = append(sessions["cid-superseded"].steps, compactStep, cpDone,
		map[string]interface{}{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": map[string]interface{}{"items": []interface{}{map[string]interface{}{"text": "fix login bug"}}}},
	)
	mu.Unlock()
	invalidate("cid-superseded")
	curTime = curTime.Add(3 * time.Second)
	w.scanOnce()
	mu.Lock()
	sessions["cid-superseded"].status = "CASCADE_RUN_STATUS_COMPLETED"
	sessions["cid-superseded"].steps = append(sessions["cid-superseded"].steps,
		map[string]interface{}{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]interface{}{"response": "login bug fixed"}},
	)
	mu.Unlock()
	invalidate("cid-superseded")
	curTime = curTime.Add(3 * time.Second)
	w.scanOnce()

	// 8. Retry-exhausted fallback branch while inFlight compact finishes -> MUST stay silent!
	p.MarkManualCompactInFlight("cid-retry-fallback", 2, curTime)
	mu.Lock()
	sessions["cid-retry-fallback"].status = "CASCADE_RUN_STATUS_RUNNING"
	sessions["cid-retry-fallback"].failAt = 1
	mu.Unlock()
	invalidate("cid-retry-fallback")
	curTime = curTime.Add(3 * time.Second)
	w.scanOnce()
	mu.Lock()
	sessions["cid-retry-fallback"].status = "CASCADE_RUN_STATUS_COMPLETED"
	mu.Unlock()
	invalidate("cid-retry-fallback")
	for i := 0; i < 4; i++ {
		curTime = curTime.Add(3 * time.Second)
		w.scanOnce()
	}

	// Verify exact set of pushes sent!
	pushes := sender.snapshot()
	gotByKey := make(map[string]int)
	for _, pl := range pushes {
		gotByKey[pl.CascadeID+":"+pl.Category]++
	}
	wantByKey := map[string]int{
		"cid-manual-err:antigravity_error":      1,
		"cid-manual-cpfail:antigravity_error":   1,
		"cid-midturn-task:antigravity_complete": 1,
		"cid-superseded:antigravity_complete":   1,
	}
	if len(gotByKey) != len(wantByKey) {
		t.Fatalf("unexpected push set:\n got: %+v\nwant: %+v\nfull: %+v", gotByKey, wantByKey, pushes)
	}
	for k, wantCnt := range wantByKey {
		if gotByKey[k] != wantCnt {
			t.Fatalf("push %q count = %d, want %d (all=%+v)", k, gotByKey[k], wantCnt, gotByKey)
		}
	}

	// Verify Live Activity updates were NOT emitted for compact-only runs,
	// while mid-turn real task DID emit Live Activity update.
	liveMu.Lock()
	updatesCopy := append([]string(nil), liveUpdates...)
	endsCopy := append([]string(nil), liveEnds...)
	liveMu.Unlock()
	for _, cid := range updatesCopy {
		if cid == "cid-manual-ok" || cid == "cid-desktop-implicit" || cid == "cid-auto-err" {
			t.Fatalf("unexpected Live Activity update emitted for compact-only session %s (all=%v)", cid, updatesCopy)
		}
	}
	foundMidturnLive := false
	for _, cid := range updatesCopy {
		if cid == "cid-midturn-task" {
			foundMidturnLive = true
		}
	}
	if !foundMidturnLive {
		t.Fatalf("expected Live Activity update for cid-midturn-task during mid-turn checkpoint, got %v", updatesCopy)
	}
	for _, endEvt := range endsCopy {
		if strings.HasPrefix(endEvt, "cid-manual-ok:") || strings.HasPrefix(endEvt, "cid-desktop-implicit:") || strings.HasPrefix(endEvt, "cid-auto-err:") || strings.HasPrefix(endEvt, "cid-retry-fallback:") {
			t.Fatalf("unexpected Live Activity end emitted for silent compact without local active card: %s (all=%v)", endEvt, endsCopy)
		}
	}

	// 9. Gateway restart mid-compaction: fresh Watcher + fresh Proxy (zero inFlight) starts while
	//    session is already RUNNING a /compact turn, then finishes -> MUST stay silent!
	mu.Lock()
	sessions["cid-restart-compact"] = &sessionFixture{
		status: "CASCADE_RUN_STATUS_RUNNING",
		steps: []interface{}{
			map[string]interface{}{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": map[string]interface{}{"items": []interface{}{map[string]interface{}{"text": "work"}}}},
			compactStep,
		},
	}
	mu.Unlock()
	pRestart := newTestProxyForNotifier(t, srv)
	senderRestart := &capturePushSender{}
	nRestart := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, senderRestart)
	wRestart := NewWatcher(pRestart, nRestart)
	wRestart.nowFunc = func() time.Time { return curTime }
	wRestart.scanOnce() // initial sync observes cid-restart-compact already RUNNING

	mu.Lock()
	sessions["cid-restart-compact"].status = "CASCADE_RUN_STATUS_IDLE"
	sessions["cid-restart-compact"].steps = append(sessions["cid-restart-compact"].steps, cpDone)
	mu.Unlock()
	invalidate("cid-restart-compact")
	curTime = curTime.Add(5 * time.Second)
	wRestart.scanOnce()

	if got := senderRestart.snapshot(); len(got) != 0 {
		t.Fatalf("post-restart /compact completion should stay silent, got %+v", got)
	}
}

func TestWatcherCompactCleansUpPreExistingZombieLiveActivity(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var mu sync.Mutex
	curStatus := "CASCADE_RUN_STATUS_IDLE"
	steps := []interface{}{
		map[string]interface{}{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": map[string]interface{}{"items": []interface{}{map[string]interface{}{"text": "earlier task"}}}},
		map[string]interface{}{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]interface{}{"response": "done"}},
	}

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		st := curStatus
		stepsCopy := append([]interface{}(nil), steps...)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"trajectorySummaries": map[string]interface{}{
					"cid-zombie-la": map[string]interface{}{
						"status":    st,
						"stepCount": len(stepsCopy),
						"summary":   "Zombie LA Session",
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"status":        st,
				"numTotalSteps": len(stepsCopy),
				"trajectory": map[string]interface{}{
					"trajectoryId": "traj-zombie-la",
					"steps":        stepsCopy,
				},
			})
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	// Seed a local APNs LiveActivityDispatcher; register the per-cascade token AFTER initial sync
	// so startup reconciliation does not end it before our compact run starts.
	store, err := NewPushDeviceStore(filepath.Join(t.TempDir(), "push_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	apnsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer apnsSrv.Close()
	apnsClient := NewAPNsRelayClient(apnsSrv.URL, store)

	p := newTestProxyForNotifier(t, srv)
	sender := &capturePushSender{}
	n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	n.AttachAPNsClient(apnsClient, true)

	var endMu sync.Mutex
	var endedStates []string
	n.EnableHubRelay(nil, nil, func(cascadeID, _, state string, _ int) {
		endMu.Lock()
		endedStates = append(endedStates, cascadeID+":"+state)
		endMu.Unlock()
	})

	curTime := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	w := NewWatcher(p, n)
	w.nowFunc = func() time.Time { return curTime }
	w.scanOnce() // initial sync while IDLE with no active card yet

	// Register an active local Live Activity update token (simulating a card still visible on lock screen before compaction).
	if err := store.UpsertLiveActivityToken("dev-1", "ios", "cid-zombie-la", strings.Repeat("ab", 32), "sandbox"); err != nil {
		t.Fatalf("UpsertLiveActivityToken: %v", err)
	}
	n.LiveActivity().SyncFromDetails(context.Background(), &proxy.TrajectoryDetails{
		CascadeID:  "cid-zombie-la",
		Title:      "Zombie LA Session",
		Status:     "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps: 2,
	})
	if !n.HasActiveLiveActivityForCascade("cid-zombie-la") {
		t.Fatalf("expected cid-zombie-la to have an active local Live Activity card before compaction")
	}

	p.MarkManualCompactInFlight("cid-zombie-la", 2, curTime)
	mu.Lock()
	curStatus = "CASCADE_RUN_STATUS_RUNNING"
	steps = append(steps, map[string]interface{}{
		"type":      "CORTEX_STEP_TYPE_USER_INPUT",
		"status":    "CORTEX_STEP_STATUS_DONE",
		"userInput": map[string]interface{}{"items": []interface{}{map[string]interface{}{"text": "/compact"}}},
	})
	mu.Unlock()
	proxy.ClearTrajectoryCache("cid-zombie-la")
	curTime = curTime.Add(3 * time.Second)
	w.scanOnce()

	mu.Lock()
	curStatus = "CASCADE_RUN_STATUS_COMPLETED"
	steps = append(steps, map[string]interface{}{
		"type":       "CORTEX_STEP_TYPE_CHECKPOINT",
		"status":     "CORTEX_STEP_STATUS_DONE",
		"checkpoint": map[string]interface{}{"sessionSummary": "done"},
	})
	mu.Unlock()
	proxy.ClearTrajectoryCache("cid-zombie-la")
	curTime = curTime.Add(3 * time.Second)
	w.scanOnce()

	// Completion alert must stay silent, while pre-existing Live Activity card must be ended cleanly!
	if got := sender.snapshot(); len(got) != 0 {
		t.Fatalf("expected silent completion push, got %+v", got)
	}
	endMu.Lock()
	gotEnds := append([]string(nil), endedStates...)
	endMu.Unlock()
	foundEnd := false
	for _, e := range gotEnds {
		if e == "cid-zombie-la:COMPLETED" {
			foundEnd = true
		}
	}
	if !foundEnd {
		t.Fatalf("expected pre-existing Live Activity to be cleanly ended on compact completion, got ends=%v", gotEnds)
	}
}

func TestWatcherAutoCompactDoesNotLoopOnCompactedIdleSessionAcrossRestarts(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	prefsPath := filepath.Join(t.TempDir(), "ai_assist_prefs.json")
	t.Setenv("MGY_AI_ASSIST_PREFS_PATH", prefsPath)

	type sessionData struct {
		status  string
		modTime time.Time
		steps   []interface{}
	}
	baseNow := time.Now().UTC().Add(10 * time.Minute)
	makeNormalWorkSteps := func(count int) []interface{} {
		out := make([]interface{}, 0, count)
		for i := 0; i < count; i++ {
			if i%2 == 0 {
				out = append(out, map[string]interface{}{
					"type":      "CORTEX_STEP_TYPE_USER_INPUT",
					"status":    "CORTEX_STEP_STATUS_DONE",
					"userInput": map[string]interface{}{"items": []interface{}{map[string]interface{}{"text": "Implement Issue 202"}}},
				})
			} else {
				out = append(out, map[string]interface{}{
					"type":            "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
					"status":          "CORTEX_STEP_STATUS_DONE",
					"plannerResponse": map[string]interface{}{"response": "Implemented and verified clean."},
				})
			}
		}
		return out
	}

	compactUserStep := map[string]interface{}{
		"type":   "CORTEX_STEP_TYPE_USER_INPUT",
		"status": "CORTEX_STEP_STATUS_DONE",
		"userInput": map[string]interface{}{
			"items": []interface{}{
				map[string]interface{}{"item": map[string]interface{}{"slashCommand": map[string]interface{}{"info": map[string]interface{}{"name": "compact"}}}},
			},
		},
	}
	cpDoneStep := map[string]interface{}{
		"type":       "CORTEX_STEP_TYPE_CHECKPOINT",
		"status":     "CORTEX_STEP_STATUS_DONE",
		"checkpoint": map[string]interface{}{"sessionSummary": "Issue 202 completed cleanly."},
	}
	cpFailedStep := map[string]interface{}{
		"type":       "CORTEX_STEP_TYPE_CHECKPOINT",
		"status":     "CORTEX_STEP_STATUS_DONE",
		"checkpoint": map[string]interface{}{"modelSummarizationFailed": true},
	}

	var mu sync.Mutex
	sessions := map[string]*sessionData{
		"cid-issue-271": {
			status:  "CASCADE_RUN_STATUS_IDLE",
			modTime: baseNow,
			steps:   makeNormalWorkSteps(8),
		},
		"cid-failed-compact": {
			status:  "CASCADE_RUN_STATUS_IDLE",
			modTime: baseNow,
			steps:   append(makeNormalWorkSteps(8), compactUserStep, cpFailedStep),
		},
	}
	sendCounts := make(map[string]int)
	trajFetchCounts := make(map[string]int)
	var sendCh = make(chan string, 16)

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			mu.Lock()
			summaries := make(map[string]interface{}, len(sessions))
			for cid, s := range sessions {
				summaries[cid] = map[string]interface{}{
					"status":           s.status,
					"stepCount":        len(s.steps),
					"summary":          "Session " + cid,
					"lastModifiedTime": s.modTime.Format(time.RFC3339Nano),
				}
			}
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"trajectorySummaries": summaries})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			var body struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			trajFetchCounts[body.CascadeID]++
			s := sessions[body.CascadeID]
			st := s.status
			stepsCopy := append([]interface{}(nil), s.steps...)
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"status":        st,
				"numTotalSteps": len(stepsCopy),
				"trajectory": map[string]interface{}{
					"trajectoryId": "traj-" + body.CascadeID,
					"steps":        stepsCopy,
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectoryGeneratorMetadata"):
			// Mirrors upstream Antigravity: continues reporting the pre-compact 220K token count
			// on a 1M window until a brand-new real PlannerResponse runs.
			_, _ = w.Write([]byte(`{"generatorMetadata":[{"chatModel":{"model":"MODEL_PLACEHOLDER_M318","chatStartMetadata":{"contextWindowMetadata":{"maxContextTokens":"1000000"}},"usage":{"inputTokens":"218000","outputTokens":"2000"}}}]}`))
		case strings.HasSuffix(r.URL.Path, "/GetSlashCommands"):
			_, _ = w.Write([]byte(`{"commands":[{"title":"Compact","info":{"name":"compact","type":"SLASH_COMMAND_TYPE_SYSTEM","modelFacingText":"COMPACT_SYS"}}]}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			var body struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			sendCounts[body.CascadeID]++
			mu.Unlock()
			select {
			case sendCh <- body.CascadeID:
			default:
			}
			_, _ = w.Write([]byte(`{}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	newWatcherPair := func(curTime *time.Time) (*proxy.Proxy, *Watcher) {
		p := newTestProxyForNotifier(t, srv)
		n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, &capturePushSender{})
		w := NewWatcher(p, n)
		w.nowFunc = func() time.Time { return *curTime }
		w.autoCompactEvalInterval = 15 * time.Second
		return p, w
	}

	curTime := baseNow.Add(-2 * time.Minute)
	p1, w1 := newWatcherPair(&curTime)
	w1.scanOnce() // initial sync

	// Enable auto mode (75% / 200K + cold-cache idle pre-compact enabled).
	patchReq := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", strings.NewReader(`{"autoCompactMode":"auto","autoCompactThresholdPercent":75,"autoCompactThresholdTokens":200000,"autoCompactSettleSec":90,"autoCompactIdleEnabled":true,"autoCompactIdleMinutes":15,"autoCompactIdleMinTokens":120000}`))
	patchRec := httptest.NewRecorder()
	p1.HandleAIAssistPrefs(patchRec, patchReq)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("patch prefs failed: %d %s", patchRec.Code, patchRec.Body.String())
	}

	// Phase 1: Advance past settle duration; cid-issue-271 triggers once while cid-failed-compact (already ends in /compact) must NOT trigger.
	curTime = baseNow.Add(1 * time.Minute)
	w1.scanOnce() // records idleSince for post-initial-sync tick
	curTime = baseNow.Add(3 * time.Minute)
	w1.scanOnce()
	select {
	case gotCID := <-sendCh:
		if gotCID != "cid-issue-271" {
			t.Fatalf("expected cid-issue-271 to trigger, got %q", gotCID)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for initial auto-compact dispatch on cid-issue-271")
	}

	// Wait briefly for TriggerAutoCompact commit and simulate upstream RUNNING -> IDLE with /compact + CHECKPOINT.
	deadline := time.Now().Add(2 * time.Second)
	for !p1.IsAutoCompactInFlight("cid-issue-271") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	sessions["cid-issue-271"].status = "CASCADE_RUN_STATUS_RUNNING"
	sessions["cid-issue-271"].modTime = curTime.Add(2 * time.Second)
	sessions["cid-issue-271"].steps = append(sessions["cid-issue-271"].steps, compactUserStep)
	mu.Unlock()
	proxy.ClearTrajectoryCache("cid-issue-271")
	curTime = curTime.Add(2 * time.Second)
	w1.scanOnce()

	mu.Lock()
	sessions["cid-issue-271"].status = "CASCADE_RUN_STATUS_IDLE"
	sessions["cid-issue-271"].modTime = curTime.Add(3 * time.Second)
	sessions["cid-issue-271"].steps = append(sessions["cid-issue-271"].steps, cpDoneStep)
	mu.Unlock()
	proxy.ClearTrajectoryCache("cid-issue-271")
	curTime = curTime.Add(3 * time.Second)
	w1.scanOnce()

	// Phase 2: Post-compact completion must NOT falsely trip the circuit breaker even though raw meter still says 220K.
	if p1.AutoCompactSessionState("cid-issue-271").CircuitTripped {
		t.Fatalf("expected successful compaction NOT to falsely trip circuit breaker")
	}

	// Phase 3: Advance past 15m cooldown and run multiple evaluation passes -> ZERO re-triggers AND zero repeated detail fetches.
	curTime = curTime.Add(20 * time.Minute)
	w1.scanOnce() // enriches and caches post-compact meter + latestTurnCompact
	mu.Lock()
	fetchesAfterWarm := trajFetchCounts["cid-issue-271"]
	failedFetchesAfterWarm := trajFetchCounts["cid-failed-compact"]
	mu.Unlock()

	for i := 0; i < 4; i++ {
		curTime = curTime.Add(20 * time.Second)
		w1.scanOnce()
	}
	mu.Lock()
	if trajFetchCounts["cid-issue-271"] != fetchesAfterWarm {
		t.Fatalf("already-compacted idle session kept refetching trajectory details: before=%d after=%d", fetchesAfterWarm, trajFetchCounts["cid-issue-271"])
	}
	if trajFetchCounts["cid-failed-compact"] != failedFetchesAfterWarm {
		t.Fatalf("failed-compact idle session kept refetching trajectory details: before=%d after=%d", failedFetchesAfterWarm, trajFetchCounts["cid-failed-compact"])
	}
	if sendCounts["cid-issue-271"] != 1 || sendCounts["cid-failed-compact"] != 0 {
		t.Fatalf("unexpected sendCounts before restart: %+v", sendCounts)
	}
	mu.Unlock()

	// Phase 4: Simulate two gateway restarts hours later (mirroring Yesterday 09:24 -> Today 19:55 -> Today 22:18),
	// advancing past both settle (90s) and cold-cache idle (15m) windows.
	for _, gap := range []time.Duration{24 * time.Hour, 3 * time.Hour} {
		curTime = curTime.Add(gap)
		_, wRestart := newWatcherPair(&curTime)
		wRestart.scanOnce() // initial sync
		curTime = curTime.Add(20 * time.Second)
		wRestart.scanOnce() // establishes post-restart idleSince
		curTime = curTime.Add(2 * time.Minute)
		wRestart.scanOnce() // past 90s settle
		curTime = curTime.Add(20 * time.Minute)
		wRestart.scanOnce() // past 15m cold-cache idle
	}
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	if sendCounts["cid-issue-271"] != 1 {
		t.Fatalf("already-compacted idle session re-triggered after gateway restarts: sendCounts=%+v", sendCounts)
	}
	if sendCounts["cid-failed-compact"] != 0 {
		t.Fatalf("failed-compact idle session re-triggered after gateway restarts: sendCounts=%+v", sendCounts)
	}
	mu.Unlock()

	// Phase 5: Recovery check — once the user adds a substantive new turn (>=6 steps) and context stays >=200K,
	// Auto-Compact triggers cleanly again.
	curTime = curTime.Add(5 * time.Minute)
	_, wAfterWork := newWatcherPair(&curTime)
	wAfterWork.scanOnce()
	mu.Lock()
	sessions["cid-issue-271"].steps = append(sessions["cid-issue-271"].steps, makeNormalWorkSteps(6)...)
	sessions["cid-issue-271"].modTime = curTime.Add(10 * time.Second)
	mu.Unlock()
	proxy.ClearTrajectoryCache("cid-issue-271")
	curTime = curTime.Add(20 * time.Second)
	wAfterWork.scanOnce() // observes step progression and starts settle timer
	curTime = curTime.Add(2 * time.Minute)
	wAfterWork.scanOnce()
	select {
	case gotCID := <-sendCh:
		if gotCID != "cid-issue-271" {
			t.Fatalf("expected cid-issue-271 to trigger after new work, got %q", gotCID)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for auto-compact trigger after new user progress")
	}
}
