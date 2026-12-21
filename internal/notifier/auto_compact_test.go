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
