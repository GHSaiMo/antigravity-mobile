package notifier

import (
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
	"antigravity-mobile/internal/testutil"
)

func countPayloadsByCategory(sender *mockSender, category, cascadeID string) int {
	sender.mu.Lock()
	defer sender.mu.Unlock()
	n := 0
	for _, pl := range sender.payloads {
		if pl.Category == category && (cascadeID == "" || pl.CascadeID == cascadeID) {
			n++
		}
	}
	return n
}

func countLiveActivityEnds(mu *sync.Mutex, reqs *[]APNsLiveActivityRequest, status string) int {
	mu.Lock()
	defer mu.Unlock()
	n := 0
	for _, req := range *reqs {
		if req.Event == "end" && (status == "" || req.ContentState.Status == status) {
			n++
		}
	}
	return n
}

func TestDefaultRetryFailureGrace_EnvConfig(t *testing.T) {
	t.Setenv("MGY_RETRY_FAILURE_GRACE_SECONDS", "")
	if got := DefaultRetryFailureGrace(); got != 45*time.Second {
		t.Fatalf("default grace = %v, want 45s", got)
	}
	t.Setenv("MGY_RETRY_FAILURE_GRACE_SECONDS", "60")
	if got := DefaultRetryFailureGrace(); got != 60*time.Second {
		t.Fatalf("custom grace = %v, want 60s", got)
	}
	t.Setenv("MGY_RETRY_FAILURE_GRACE_SECONDS", "0")
	if got := DefaultRetryFailureGrace(); got != 0 {
		t.Fatalf("zero grace = %v, want 0", got)
	}
	t.Setenv("MGY_RETRY_FAILURE_GRACE_SECONDS", "999")
	if got := DefaultRetryFailureGrace(); got != 300*time.Second {
		t.Fatalf("clamped grace = %v, want 300s", got)
	}
	t.Setenv("MGY_RETRY_FAILURE_GRACE_SECONDS", "invalid")
	if got := DefaultRetryFailureGrace(); got != 45*time.Second {
		t.Fatalf("invalid grace = %v, want 45s", got)
	}
	t.Setenv("MGY_RETRY_FAILURE_GRACE_SECONDS", "-5")
	if got := DefaultRetryFailureGrace(); got != 45*time.Second {
		t.Fatalf("negative grace = %v, want 45s", got)
	}
}

func TestWatcher_RecoverableRetryWhileRunning_RecoversWithoutFalseFailure(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	const cid = "cas_retry_running_recover"
	proxy.ClearTrajectoryCache(cid)
	t.Cleanup(func() { proxy.ClearTrajectoryCache(cid) })

	var mu sync.Mutex
	curStatus := "CASCADE_RUN_STATUS_IDLE"
	curSteps := []map[string]any{
		{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": map[string]any{"userResponse": "hello"}},
		{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": map[string]any{"response": "hi"}},
	}

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		st := curStatus
		stepsCopy := make([]map[string]any, len(curSteps))
		copy(stepsCopy, curSteps)
		mu.Unlock()

		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"trajectorySummaries": map[string]any{
					cid: map[string]any{
						"summary":          "Backoff Retry Recovery",
						"status":           st,
						"stepCount":        len(stepsCopy),
						"lastModifiedTime": "2026-12-30T14:05:19Z",
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":        st,
				"numTotalSteps": len(stepsCopy),
				"trajectory": map[string]any{
					"trajectoryId": cid,
					"cascadeId":    cid,
					"steps":        stepsCopy,
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockUpstream.Close()

	var laMu sync.Mutex
	var laRequests []APNsLiveActivityRequest
	apnsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req APNsLiveActivityRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		laMu.Lock()
		laRequests = append(laRequests, req)
		laMu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer apnsSrv.Close()

	store, err := NewPushDeviceStore(filepath.Join(tmpHome, "push_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	sender := &mockSender{}
	p := proxy.NewProxy(inspector.NewInspector(time.Hour))
	defer p.Shutdown()
	p.SetTestUpstream(port, "test-token")

	notif := NewNotifierWithSender(config.NotificationConfig{
		Enabled:                 true,
		APNSEnabled:             true,
		APNSRelayURL:            apnsSrv.URL,
		LiveActivityPushEnabled: true,
	}, sender)
	notif.AttachPushStore(store)
	notif.AttachAPNsClient(NewAPNsRelayClient(apnsSrv.URL, store), true)
	notif.LiveActivity().SetCompletedRetention(0)

	curNow := time.Date(2026, 12, 30, 22, 5, 19, 0, time.UTC)
	watcher := NewWatcher(p, notif)
	watcher.nowFunc = func() time.Time { return curNow }
	watcher.SetRetryFailureGrace(45 * time.Second)

	// 1. Baseline IDLE
	watcher.scanOnceWithMaxAge(0)

	// Register active iOS Live Activity token once the new turn starts
	if err := store.UpsertLiveActivityToken("dev-retry-1", "ios", cid, strings.Repeat("aa", 32), "production"); err != nil {
		t.Fatalf("UpsertLiveActivityToken: %v", err)
	}

	// 2. New turn starts RUNNING and hits TLS handshake timeout on attempt 1 (retrying in 4s)
	mu.Lock()
	curStatus = "CASCADE_RUN_STATUS_RUNNING"
	curSteps = append(curSteps,
		map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": map[string]any{"userResponse": "分析线上慢查询"}},
		map[string]any{
			"type":   "CORTEX_STEP_TYPE_ERROR_MESSAGE",
			"status": "CORTEX_STEP_STATUS_DONE",
			"errorMessage": map[string]any{
				"error":          map[string]any{"shortError": "API error (attempt 1): request failed: net/http: TLS handshake timeout"},
				"shouldShowUser": true,
			},
		},
	)
	mu.Unlock()
	proxy.ClearTrajectoryCache(cid)

	if r := watcher.scanOnceWithMaxAge(0); r != 1 {
		t.Fatalf("expected runningCount=1 during attempt 1 backoff, got %d", r)
	}
	// 3s later (still inside 4s backoff window): must NOT fire NotifyFailed or end Live Activity!
	curNow = curNow.Add(3 * time.Second)
	proxy.ClearTrajectoryCache(cid)
	if r := watcher.scanOnceWithMaxAge(0); r != 1 {
		t.Fatalf("expected runningCount=1 at +3s backoff, got %d", r)
	}
	if got := countPayloadsByCategory(sender, "antigravity_error", cid); got != 0 {
		t.Fatalf("expected 0 failure alerts during backoff retry, got %d", got)
	}
	if got := countLiveActivityEnds(&laMu, &laRequests, "FAILED"); got != 0 {
		t.Fatalf("expected 0 FAILED Live Activity ends during backoff retry, got %d", got)
	}

	// 3. +13s: language_server retry succeeded and step is now GENERATING
	curNow = curNow.Add(10 * time.Second)
	mu.Lock()
	curSteps = append(curSteps, map[string]any{
		"type":            "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
		"status":          "CORTEX_STEP_STATUS_GENERATING",
		"plannerResponse": map[string]any{"response": "正在汇总慢查询结果..."},
	})
	mu.Unlock()
	proxy.ClearTrajectoryCache(cid)
	if r := watcher.scanOnceWithMaxAge(0); r != 1 {
		t.Fatalf("expected runningCount=1 when GENERATING resumes, got %d", r)
	}
	if got := countPayloadsByCategory(sender, "antigravity_error", cid); got != 0 {
		t.Fatalf("expected 0 failure alerts after GENERATING resumed, got %d", got)
	}

	// 4. +20s: task finishes cleanly
	curNow = curNow.Add(7 * time.Second)
	mu.Lock()
	curStatus = "CASCADE_RUN_STATUS_IDLE"
	curSteps[len(curSteps)-1] = map[string]any{
		"type":            "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
		"status":          "CORTEX_STEP_STATUS_DONE",
		"plannerResponse": map[string]any{"response": "已完成慢查询分析并给出索引优化方案。"},
	}
	mu.Unlock()
	proxy.ClearTrajectoryCache(cid)

	if r := watcher.scanOnceWithMaxAge(0); r != 0 {
		t.Fatalf("expected runningCount=0 after clean completion, got %d", r)
	}
	if got := countPayloadsByCategory(sender, "antigravity_error", cid); got != 0 {
		t.Fatalf("expected 0 failure alerts after clean completion, got %d", got)
	}
	if got := countPayloadsByCategory(sender, "antigravity_complete", cid); got != 1 {
		t.Fatalf("expected 1 completion alert after recovery, got %d", got)
	}
	if got := countLiveActivityEnds(&laMu, &laRequests, "COMPLETED"); got != 1 {
		t.Fatalf("expected 1 COMPLETED Live Activity end, got %d", got)
	}
}

func TestWatcher_RecoverableRetryWhileRunning_StuckPastGraceAlertsOnce(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	const cid = "cas_retry_running_stuck_timeout"
	proxy.ClearTrajectoryCache(cid)
	t.Cleanup(func() { proxy.ClearTrajectoryCache(cid) })

	var mu sync.Mutex
	curStatus := "CASCADE_RUN_STATUS_IDLE"
	curSteps := []map[string]any{
		{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": map[string]any{"userResponse": "init"}},
	}

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		st := curStatus
		stepsCopy := make([]map[string]any, len(curSteps))
		copy(stepsCopy, curSteps)
		mu.Unlock()

		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"trajectorySummaries": map[string]any{
					cid: map[string]any{
						"summary":          "Stuck Retry Timeout",
						"status":           st,
						"stepCount":        len(stepsCopy),
						"lastModifiedTime": "2026-12-31T03:49:33Z",
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":        st,
				"numTotalSteps": len(stepsCopy),
				"trajectory": map[string]any{
					"trajectoryId": cid,
					"cascadeId":    cid,
					"steps":        stepsCopy,
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockUpstream.Close()

	var laMu sync.Mutex
	var laRequests []APNsLiveActivityRequest
	apnsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req APNsLiveActivityRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		laMu.Lock()
		laRequests = append(laRequests, req)
		laMu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer apnsSrv.Close()

	store, err := NewPushDeviceStore(filepath.Join(tmpHome, "push_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	sender := &mockSender{}
	p := proxy.NewProxy(inspector.NewInspector(time.Hour))
	defer p.Shutdown()
	p.SetTestUpstream(port, "test-token")

	notif := NewNotifierWithSender(config.NotificationConfig{
		Enabled:                 true,
		APNSEnabled:             true,
		APNSRelayURL:            apnsSrv.URL,
		LiveActivityPushEnabled: true,
	}, sender)
	notif.AttachPushStore(store)
	notif.AttachAPNsClient(NewAPNsRelayClient(apnsSrv.URL, store), true)
	notif.LiveActivity().SetCompletedRetention(0)

	curNow := time.Date(2026, 12, 31, 3, 49, 33, 0, time.UTC)
	watcher := NewWatcher(p, notif)
	watcher.nowFunc = func() time.Time { return curNow }
	watcher.SetRetryFailureGrace(30 * time.Second)

	// Baseline sync
	watcher.scanOnceWithMaxAge(0)

	// Register active iOS Live Activity token once the run begins
	if err := store.UpsertLiveActivityToken("dev-stuck-retry", "ios", cid, strings.Repeat("cc", 32), "production"); err != nil {
		t.Fatalf("UpsertLiveActivityToken: %v", err)
	}

	// Enter RUNNING with recoverable trailing network error
	mu.Lock()
	curStatus = "CASCADE_RUN_STATUS_RUNNING"
	curSteps = append(curSteps, map[string]any{
		"type":   "CORTEX_STEP_TYPE_ERROR_MESSAGE",
		"status": "CORTEX_STEP_STATUS_DONE",
		"errorMessage": map[string]any{
			"error":          map[string]any{"shortError": "API error (attempt 1): request failed: connection reset by peer"},
			"shouldShowUser": true,
		},
	})
	mu.Unlock()
	proxy.ClearTrajectoryCache(cid)

	// t = 0s, +15s, +29s: must suppress failure notification
	for _, delta := range []time.Duration{0, 15 * time.Second, 14 * time.Second} {
		curNow = curNow.Add(delta)
		proxy.ClearTrajectoryCache(cid)
		if r := watcher.scanOnceWithMaxAge(0); r != 1 {
			t.Fatalf("at %v: expected runningCount=1 while inside grace window, got %d", curNow, r)
		}
		if got := countPayloadsByCategory(sender, "antigravity_error", cid); got != 0 {
			t.Fatalf("at %v: expected 0 failure alerts before grace timeout, got %d", curNow, got)
		}
	}

	// t = +31s: grace window expired with zero progress -> must notify failure and end Live Activity!
	curNow = curNow.Add(2 * time.Second)
	proxy.ClearTrajectoryCache(cid)
	if r := watcher.scanOnceWithMaxAge(0); r != 0 {
		t.Fatalf("expected runningCount=0 once stuck RUNNING retry escalates to failure, got %d", r)
	}
	if got := countPayloadsByCategory(sender, "antigravity_error", cid); got != 1 {
		t.Fatalf("expected 1 failure alert after grace window expired, got %d", got)
	}
	if got := countLiveActivityEnds(&laMu, &laRequests, "FAILED"); got != 1 {
		t.Fatalf("expected 1 FAILED Live Activity end, got %d", got)
	}

	// t = +45s (still stuck RUNNING) and t = +50s (upstream finally flips to ERROR): must NOT duplicate!
	laMu.Lock()
	laCountAfterFail := len(laRequests)
	laMu.Unlock()

	curNow = curNow.Add(14 * time.Second)
	proxy.ClearTrajectoryCache(cid)
	_ = watcher.scanOnceWithMaxAge(0)

	curNow = curNow.Add(5 * time.Second)
	mu.Lock()
	curStatus = "CASCADE_RUN_STATUS_ERROR"
	mu.Unlock()
	proxy.ClearTrajectoryCache(cid)
	_ = watcher.scanOnceWithMaxAge(0)

	if got := countPayloadsByCategory(sender, "antigravity_error", cid); got != 1 {
		t.Fatalf("expected still 1 failure alert after repeated ticks and late ERROR flip, got %d", got)
	}
	laMu.Lock()
	laCountAfterFlip := len(laRequests)
	laMu.Unlock()
	if laCountAfterFlip != laCountAfterFail {
		t.Fatalf("expected no duplicate Live Activity traffic after failure escalation: before=%d after=%d", laCountAfterFail, laCountAfterFlip)
	}
}

func TestWatcher_RecoverableErrorTransition_GraceWindowRecoversAndExpires(t *testing.T) {
	t.Run("recovers directly to COMPLETED within grace window without false failure", func(t *testing.T) {
		testutil.TempHome(t)
		const cid = "cas_err_transition_recover"
		proxy.ClearTrajectoryCache(cid)
		t.Cleanup(func() { proxy.ClearTrajectoryCache(cid) })

		var mu sync.Mutex
		curStatus := "CASCADE_RUN_STATUS_IDLE"
		curSteps := []map[string]any{
			{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": map[string]any{"userResponse": "start"}},
		}

		mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			mu.Lock()
			st := curStatus
			stepsCopy := make([]map[string]any, len(curSteps))
			copy(stepsCopy, curSteps)
			mu.Unlock()

			switch {
			case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
				_ = json.NewEncoder(w).Encode(map[string]any{
					"trajectorySummaries": map[string]any{
						cid: map[string]any{
							"summary":          "Recover After Error Transition",
							"status":           st,
							"stepCount":        len(stepsCopy),
							"lastModifiedTime": "2026-12-31T03:59:19Z",
						},
					},
				})
			case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status":        st,
					"numTotalSteps": len(stepsCopy),
					"trajectory": map[string]any{
						"trajectoryId": cid,
						"cascadeId":    cid,
						"steps":        stepsCopy,
					},
				})
			default:
				http.NotFound(w, r)
			}
		}))
		defer mockUpstream.Close()

		port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
		sender := &mockSender{}
		p := proxy.NewProxy(inspector.NewInspector(time.Hour))
		defer p.Shutdown()
		p.SetTestUpstream(port, "test-token")

		notif := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
		curNow := time.Date(2026, 12, 31, 3, 59, 19, 0, time.UTC)
		watcher := NewWatcher(p, notif)
		watcher.nowFunc = func() time.Time { return curNow }
		watcher.SetRetryFailureGrace(30 * time.Second)

		// Baseline IDLE -> RUNNING
		watcher.scanOnceWithMaxAge(0)
		mu.Lock()
		curStatus = "CASCADE_RUN_STATUS_RUNNING"
		mu.Unlock()
		proxy.ClearTrajectoryCache(cid)
		watcher.scanOnceWithMaxAge(0)

		// Upstream transiently transitions to ERROR with recoverable connection reset
		curNow = curNow.Add(2 * time.Second)
		mu.Lock()
		curStatus = "CASCADE_RUN_STATUS_ERROR"
		curSteps = append(curSteps, map[string]any{
			"type":   "CORTEX_STEP_TYPE_ERROR_MESSAGE",
			"status": "CORTEX_STEP_STATUS_DONE",
			"errorMessage": map[string]any{
				"error":          map[string]any{"shortError": "read tcp: connection reset by peer"},
				"shouldShowUser": true,
			},
		})
		mu.Unlock()
		proxy.ClearTrajectoryCache(cid)

		if r := watcher.scanOnceWithMaxAge(0); r != 1 {
			t.Fatalf("expected runningCount=1 while holding recoverable ERROR transition, got %d", r)
		}
		if _, idle := watcher.IdleSince(); idle {
			t.Fatalf("expected IdleSince()=false while session is in recoverable failure grace window")
		}
		if got := countPayloadsByCategory(sender, "antigravity_error", cid); got != 0 {
			t.Fatalf("expected 0 failure alerts during grace window, got %d", got)
		}

		// 10s later: retry succeeds and task finishes cleanly as IDLE with assistant response
		curNow = curNow.Add(10 * time.Second)
		mu.Lock()
		curStatus = "CASCADE_RUN_STATUS_IDLE"
		curSteps = append(curSteps, map[string]any{
			"type":            "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
			"status":          "CORTEX_STEP_STATUS_DONE",
			"plannerResponse": map[string]any{"response": "重试成功，任务已全部完成！"},
		})
		mu.Unlock()
		proxy.ClearTrajectoryCache(cid)

		if r := watcher.scanOnceWithMaxAge(0); r != 0 {
			t.Fatalf("expected runningCount=0 after recovered completion, got %d", r)
		}
		if got := countPayloadsByCategory(sender, "antigravity_error", cid); got != 0 {
			t.Fatalf("expected 0 failure alerts after recovery, got %d", got)
		}
		if got := countPayloadsByCategory(sender, "antigravity_complete", cid); got != 1 {
			t.Fatalf("expected 1 completion alert after recovery, got %d", got)
		}
	})

	t.Run("progress extends per-attempt window then notifies after timeout", func(t *testing.T) {
		testutil.TempHome(t)
		const cid = "cas_err_transition_expire"
		proxy.ClearTrajectoryCache(cid)
		t.Cleanup(func() { proxy.ClearTrajectoryCache(cid) })

		var mu sync.Mutex
		curStatus := "CASCADE_RUN_STATUS_IDLE"
		curSteps := []map[string]any{
			{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": map[string]any{"userResponse": "start"}},
		}

		mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			mu.Lock()
			st := curStatus
			stepsCopy := make([]map[string]any, len(curSteps))
			copy(stepsCopy, curSteps)
			mu.Unlock()

			switch {
			case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
				_ = json.NewEncoder(w).Encode(map[string]any{
					"trajectorySummaries": map[string]any{
						cid: map[string]any{
							"summary":          "Expire After Multi-Attempt",
							"status":           st,
							"stepCount":        len(stepsCopy),
							"lastModifiedTime": "2026-12-31T04:00:00Z",
						},
					},
				})
			case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status":        st,
					"numTotalSteps": len(stepsCopy),
					"trajectory": map[string]any{
						"trajectoryId": cid,
						"cascadeId":    cid,
						"steps":        stepsCopy,
					},
				})
			default:
				http.NotFound(w, r)
			}
		}))
		defer mockUpstream.Close()

		port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
		sender := &mockSender{}
		p := proxy.NewProxy(inspector.NewInspector(time.Hour))
		defer p.Shutdown()
		p.SetTestUpstream(port, "test-token")

		notif := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
		curNow := time.Date(2026, 12, 31, 4, 0, 0, 0, time.UTC)
		watcher := NewWatcher(p, notif)
		watcher.nowFunc = func() time.Time { return curNow }
		watcher.SetRetryFailureGrace(30 * time.Second)

		// Baseline IDLE -> RUNNING
		watcher.scanOnceWithMaxAge(0)
		mu.Lock()
		curStatus = "CASCADE_RUN_STATUS_RUNNING"
		mu.Unlock()
		proxy.ClearTrajectoryCache(cid)
		watcher.scanOnceWithMaxAge(0)

		// t = 0s: attempt 1 fails with ERROR status -> held
		mu.Lock()
		curStatus = "CASCADE_RUN_STATUS_ERROR"
		curSteps = append(curSteps, map[string]any{
			"type":   "CORTEX_STEP_TYPE_ERROR_MESSAGE",
			"status": "CORTEX_STEP_STATUS_DONE",
			"errorMessage": map[string]any{
				"error":          map[string]any{"shortError": "API error (attempt 1): request failed: TLS handshake timeout"},
				"shouldShowUser": true,
			},
		})
		mu.Unlock()
		proxy.ClearTrajectoryCache(cid)
		if r := watcher.scanOnceWithMaxAge(0); r != 1 {
			t.Fatalf("expected runningCount=1 on attempt 1, got %d", r)
		}

		// t = +20s: attempt 2 arrives -> progress advances and resets per-attempt timer
		curNow = curNow.Add(20 * time.Second)
		mu.Lock()
		curSteps = append(curSteps, map[string]any{
			"type":   "CORTEX_STEP_TYPE_ERROR_MESSAGE",
			"status": "CORTEX_STEP_STATUS_DONE",
			"errorMessage": map[string]any{
				"error":          map[string]any{"shortError": "API error (attempt 2): request failed: TLS handshake timeout"},
				"shouldShowUser": true,
			},
		})
		mu.Unlock()
		proxy.ClearTrajectoryCache(cid)
		if r := watcher.scanOnceWithMaxAge(0); r != 1 {
			t.Fatalf("expected runningCount=1 on attempt 2, got %d", r)
		}

		// t = +40s (20s since attempt 2 < 30s grace): still suppressed!
		curNow = curNow.Add(20 * time.Second)
		proxy.ClearTrajectoryCache(cid)
		if r := watcher.scanOnceWithMaxAge(0); r != 1 {
			t.Fatalf("expected runningCount=1 at 20s since attempt 2, got %d", r)
		}
		if got := countPayloadsByCategory(sender, "antigravity_error", cid); got != 0 {
			t.Fatalf("expected 0 failure alerts while attempt 2 still within grace, got %d", got)
		}

		// t = +51s (31s since attempt 2 >= 30s grace): must notify failure!
		curNow = curNow.Add(11 * time.Second)
		proxy.ClearTrajectoryCache(cid)
		if r := watcher.scanOnceWithMaxAge(0); r != 0 {
			t.Fatalf("expected runningCount=0 after attempt 2 grace expired, got %d", r)
		}
		if got := countPayloadsByCategory(sender, "antigravity_error", cid); got != 1 {
			t.Fatalf("expected 1 failure alert after grace expired, got %d", got)
		}
	})

	t.Run("recovers when authoritative details resume RUNNING while summary lags in ERROR", func(t *testing.T) {
		testutil.TempHome(t)
		const cid = "cas_err_lagging_summary_recover"
		proxy.ClearTrajectoryCache(cid)
		t.Cleanup(func() { proxy.ClearTrajectoryCache(cid) })

		var mu sync.Mutex
		summaryStatus := "CASCADE_RUN_STATUS_IDLE"
		detailStatus := "CASCADE_RUN_STATUS_IDLE"
		curSteps := []map[string]any{
			{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": map[string]any{"userResponse": "start"}},
		}

		mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			mu.Lock()
			sSt, dSt := summaryStatus, detailStatus
			stepsCopy := make([]map[string]any, len(curSteps))
			copy(stepsCopy, curSteps)
			mu.Unlock()

			switch {
			case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
				_ = json.NewEncoder(w).Encode(map[string]any{
					"trajectorySummaries": map[string]any{
						cid: map[string]any{
							"summary":          "Lagging Summary Recovery",
							"status":           sSt,
							"stepCount":        len(stepsCopy),
							"lastModifiedTime": "2026-12-31T04:10:00Z",
						},
					},
				})
			case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status":        dSt,
					"numTotalSteps": len(stepsCopy),
					"trajectory": map[string]any{
						"trajectoryId": cid,
						"cascadeId":    cid,
						"steps":        stepsCopy,
					},
				})
			default:
				http.NotFound(w, r)
			}
		}))
		defer mockUpstream.Close()

		port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
		sender := &mockSender{}
		p := proxy.NewProxy(inspector.NewInspector(time.Hour))
		defer p.Shutdown()
		p.SetTestUpstream(port, "test-token")

		notif := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
		curNow := time.Date(2026, 12, 31, 4, 10, 0, 0, time.UTC)
		watcher := NewWatcher(p, notif)
		watcher.nowFunc = func() time.Time { return curNow }
		watcher.SetRetryFailureGrace(30 * time.Second)

		// Baseline IDLE -> RUNNING
		watcher.scanOnceWithMaxAge(0)
		mu.Lock()
		summaryStatus = "CASCADE_RUN_STATUS_RUNNING"
		detailStatus = "CASCADE_RUN_STATUS_RUNNING"
		mu.Unlock()
		proxy.ClearTrajectoryCache(cid)
		watcher.scanOnceWithMaxAge(0)

		// Transient ERROR held in grace window
		mu.Lock()
		summaryStatus = "CASCADE_RUN_STATUS_ERROR"
		detailStatus = "CASCADE_RUN_STATUS_ERROR"
		curSteps = append(curSteps, map[string]any{
			"type":   "CORTEX_STEP_TYPE_ERROR_MESSAGE",
			"status": "CORTEX_STEP_STATUS_DONE",
			"errorMessage": map[string]any{
				"error":          map[string]any{"shortError": "Post \"https://example.com\": EOF"},
				"shouldShowUser": true,
			},
		})
		mu.Unlock()
		proxy.ClearTrajectoryCache(cid)
		if r := watcher.scanOnceWithMaxAge(0); r != 1 {
			t.Fatalf("expected runningCount=1 while holding transient ERROR, got %d", r)
		}

		// +8s: detail resumes RUNNING with GENERATING step while summary still lags at ERROR
		curNow = curNow.Add(8 * time.Second)
		mu.Lock()
		detailStatus = "CASCADE_RUN_STATUS_RUNNING"
		curSteps = append(curSteps, map[string]any{
			"type":            "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
			"status":          "CORTEX_STEP_STATUS_GENERATING",
			"plannerResponse": map[string]any{"response": "已恢复生成"},
		})
		mu.Unlock()
		proxy.ClearTrajectoryCache(cid)
		if r := watcher.scanOnceWithMaxAge(0); r != 1 {
			t.Fatalf("expected runningCount=1 once details resume RUNNING, got %d", r)
		}

		// +40s (well past 30s grace): completes cleanly with 0 failure alerts and 1 completion alert
		curNow = curNow.Add(32 * time.Second)
		mu.Lock()
		summaryStatus = "CASCADE_RUN_STATUS_IDLE"
		detailStatus = "CASCADE_RUN_STATUS_IDLE"
		curSteps[len(curSteps)-1] = map[string]any{
			"type":            "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
			"status":          "CORTEX_STEP_STATUS_DONE",
			"plannerResponse": map[string]any{"response": "任务最终完成"},
		}
		mu.Unlock()
		proxy.ClearTrajectoryCache(cid)
		if r := watcher.scanOnceWithMaxAge(0); r != 0 {
			t.Fatalf("expected runningCount=0 after completion, got %d", r)
		}
		if got := countPayloadsByCategory(sender, "antigravity_error", cid); got != 0 {
			t.Fatalf("expected 0 failure alerts, got %d", got)
		}
		if got := countPayloadsByCategory(sender, "antigravity_complete", cid); got != 1 {
			t.Fatalf("expected 1 completion alert, got %d", got)
		}
	})
}

func TestWatcher_NonRecoverableAndExhaustedErrors_NotifyImmediately(t *testing.T) {
	cases := []struct {
		name           string
		upstreamStatus string
		shortErr       string
	}{
		{"auth_expired", "CASCADE_RUN_STATUS_RUNNING", "API error (attempt 1): HTTP 401 unauthenticated invalid_grant"},
		{"api_key_error", "CASCADE_RUN_STATUS_ERROR", "Gemini API key invalid: API_KEY_INVALID"},
		{"invalid_request", "CASCADE_RUN_STATUS_ERROR", "HTTP 400 invalid_argument: unsupported model"},
		{"context_overflow", "CASCADE_RUN_STATUS_IDLE", "prompt is too long: maximum context length exceeded"},
		{"rolling_limit_5h", "CASCADE_RUN_STATUS_ERROR", "5-hour rolling usage limit exceeded"},
		{"hub_window_required", "CASCADE_RUN_STATUS_ERROR", "conversation is not open in any Hub window"},
		{"exhausted_attempts", "CASCADE_RUN_STATUS_RUNNING", "API error (attempt 9/9): request failed: net/http: TLS handshake timeout"},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			testutil.TempHome(t)
			cid := "cas_fatal_immediate_" + tc.name
			proxy.ClearTrajectoryCache(cid)
			t.Cleanup(func() { proxy.ClearTrajectoryCache(cid) })

			var mu sync.Mutex
			curStatus := "CASCADE_RUN_STATUS_IDLE"
			curSteps := []map[string]any{
				{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": map[string]any{"userResponse": "run"}},
			}

			mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				mu.Lock()
				st := curStatus
				stepsCopy := make([]map[string]any, len(curSteps))
				copy(stepsCopy, curSteps)
				mu.Unlock()

				switch {
				case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
					_ = json.NewEncoder(w).Encode(map[string]any{
						"trajectorySummaries": map[string]any{
							cid: map[string]any{
								"summary":          "Immediate Fatal " + tc.name,
								"status":           st,
								"stepCount":        len(stepsCopy),
								"lastModifiedTime": "2026-12-31T05:00:00Z",
							},
						},
					})
				case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
					_ = json.NewEncoder(w).Encode(map[string]any{
						"status":        st,
						"numTotalSteps": len(stepsCopy),
						"trajectory": map[string]any{
							"trajectoryId": cid,
							"cascadeId":    cid,
							"steps":        stepsCopy,
						},
					})
				default:
					http.NotFound(w, r)
				}
			}))
			defer mockUpstream.Close()

			port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
			sender := &mockSender{}
			p := proxy.NewProxy(inspector.NewInspector(time.Hour))
			defer p.Shutdown()
			p.SetTestUpstream(port, "test-token")

			notif := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
			curNow := time.Date(2026, 12, 31, 5, 0, 0, 0, time.UTC)
			watcher := NewWatcher(p, notif)
			watcher.nowFunc = func() time.Time { return curNow }
			watcher.SetRetryFailureGrace(60 * time.Second)

			// Baseline IDLE -> RUNNING
			watcher.scanOnceWithMaxAge(0)
			mu.Lock()
			curStatus = "CASCADE_RUN_STATUS_RUNNING"
			mu.Unlock()
			proxy.ClearTrajectoryCache(cid)
			watcher.scanOnceWithMaxAge(0)

			// Fatal or exhausted error arrives -> MUST notify immediately at t = 0s (zero delay!)
			mu.Lock()
			curStatus = tc.upstreamStatus
			curSteps = append(curSteps, map[string]any{
				"type":   "CORTEX_STEP_TYPE_ERROR_MESSAGE",
				"status": "CORTEX_STEP_STATUS_DONE",
				"errorMessage": map[string]any{
					"error":          map[string]any{"shortError": tc.shortErr},
					"shouldShowUser": true,
				},
			})
			mu.Unlock()
			proxy.ClearTrajectoryCache(cid)

			if r := watcher.scanOnceWithMaxAge(0); r != 0 {
				t.Fatalf("expected runningCount=0 for immediate fatal %s, got %d", tc.name, r)
			}
			if got := countPayloadsByCategory(sender, "antigravity_error", cid); got != 1 {
				t.Fatalf("expected immediate failure alert (1) for %s without grace delay, got %d", tc.name, got)
			}
		})
	}
}
