package notifier

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/internal/testutil"
)

func TestWatcherRunningTailPatchAndImmediateIdleTransitionNotification(t *testing.T) {
	testutil.TempHome(t)
	const cid = "cas_watcher_tail_patch_e2e"
	proxy.ClearTrajectoryCache(cid)
	t.Cleanup(func() { proxy.ClearTrajectoryCache(cid) })

	var mu sync.Mutex
	curStatus := "CASCADE_RUN_STATUS_IDLE"
	curSteps := 20
	curBgTaskCount := 0
	curReply := "baseline"

	var fullCalls atomic.Int32
	var stepCalls atomic.Int32

	buildSteps := func(count int, reply string, done bool) []proxy.TrajectoryStep {
		steps := make([]proxy.TrajectoryStep, count)
		for i := 0; i < count; i++ {
			steps[i] = proxy.TrajectoryStep{
				Type:   "CORTEX_STEP_TYPE_VIEW_FILE",
				Status: "CORTEX_STEP_STATUS_DONE",
			}
			steps[i].Metadata.CreatedAt = fmt.Sprintf("2026-12-14T00:00:%02dZ", i%60)
		}
		steps[0] = proxy.TrajectoryStep{
			Type:      "CORTEX_STEP_TYPE_USER_INPUT",
			Status:    "CORTEX_STEP_STATUS_DONE",
			UserInput: &proxy.TrajectoryUserInput{UserResponse: "Run long job"},
		}
		steps[0].Metadata.CreatedAt = "2026-12-14T00:00:00Z"
		lastStatus := "CORTEX_STEP_STATUS_GENERATING"
		if done {
			lastStatus = "CORTEX_STEP_STATUS_DONE"
		}
		steps[count-1] = proxy.TrajectoryStep{
			Type:            "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
			Status:          lastStatus,
			PlannerResponse: &proxy.TrajectoryPlannerResponse{Response: reply},
		}
		steps[count-1].Metadata.CreatedAt = fmt.Sprintf("2026-12-14T00:01:%02dZ", count%60)
		return steps
	}

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		st, cnt, bg, rep := curStatus, curSteps, curBgTaskCount, curReply
		mu.Unlock()

		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			resp := map[string]any{
				"trajectorySummaries": map[string]any{
					cid: map[string]any{
						"summary":             "Tail patch watcher e2e",
						"status":              st,
						"stepCount":           cnt,
						"backgroundTaskCount": bg,
						"lastModifiedTime":    "2026-12-14T00:02:00Z",
					},
				},
			}
			_ = json.NewEncoder(w).Encode(resp)
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			fullCalls.Add(1)
			resp := map[string]any{
				"status":        st,
				"numTotalSteps": cnt,
				"trajectory": map[string]any{
					"trajectoryId": cid,
					"cascadeId":    cid,
					"steps":        buildSteps(cnt, rep, st == "CASCADE_RUN_STATUS_IDLE"),
				},
			}
			_ = json.NewEncoder(w).Encode(resp)
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectorySteps"):
			stepCalls.Add(1)
			var req struct {
				StepOffset int `json:"stepOffset"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			all := buildSteps(cnt, rep, st == "CASCADE_RUN_STATUS_IDLE")
			if req.StepOffset < 0 || req.StepOffset > len(all) {
				_, _ = w.Write([]byte(`{"steps":[]}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"steps": all[req.StepOffset:]})
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	sender := &mockSender{}
	p := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
	p.SetTestUpstream(port, "test-token")
	notif := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	watcher := NewWatcher(p, notif)

	// 1. 初始基线同步（IDLE）
	if r := watcher.scanOnce(); r != 0 {
		t.Fatalf("expected 0 running on baseline, got %d", r)
	}

	// 2. IDLE -> RUNNING：必须走全量 GetCascadeTrajectory 建立基线缓存
	mu.Lock()
	curStatus = "CASCADE_RUN_STATUS_RUNNING"
	curSteps = 20
	curReply = "running-1"
	mu.Unlock()
	if r := watcher.scanOnceWithMaxAge(0); r != 1 {
		t.Fatalf("expected 1 running on transition to RUNNING, got %d", r)
	}
	if fullCalls.Load() != 1 || stepCalls.Load() != 0 {
		t.Fatalf("expected full fetch on IDLE->RUNNING (full=1, steps=0), got full=%d steps=%d", fullCalls.Load(), stepCalls.Load())
	}

	// 等待 250ms 轨迹缓存过期，进入稳态 RUNNING -> RUNNING 轮询
	time.Sleep(280 * time.Millisecond)

	// 3. 稳态 RUNNING -> RUNNING：必须命中尾部增量拉取，不重复全量拉取
	mu.Lock()
	curSteps = 22
	curReply = "running-2"
	mu.Unlock()
	if r := watcher.scanOnceWithMaxAge(0); r != 1 {
		t.Fatalf("expected 1 running on steady-state RUNNING, got %d", r)
	}
	if fullCalls.Load() != 1 || stepCalls.Load() != 1 {
		t.Fatalf("expected steady-state RUNNING to use tail patch (full=1, steps=1), got full=%d steps=%d", fullCalls.Load(), stepCalls.Load())
	}

	// 4. 250ms 缓存窗口内立刻发生 RUNNING -> IDLE（不等待 250ms！）：
	// 必须绕过刚才的推测性尾部缓存，走全量 FetchTrajectoryDetails 并可靠发出完成通知！
	mu.Lock()
	curStatus = "CASCADE_RUN_STATUS_IDLE"
	curSteps = 23
	curReply = "all completed!"
	mu.Unlock()
	if r := watcher.scanOnceWithMaxAge(0); r != 0 {
		t.Fatalf("expected 0 running after immediate RUNNING->IDLE transition, got %d", r)
	}
	if fullCalls.Load() != 2 {
		t.Fatalf("expected authoritative full fetch on immediate RUNNING->IDLE (full=2), got %d", fullCalls.Load())
	}
	if sender.count.Load() != 1 {
		t.Fatalf("expected 1 completion notification on immediate RUNNING->IDLE without losing alert, got %d", sender.count.Load())
	}

	// 5. 再次进入 RUNNING 且存在活跃后台任务（backgroundTaskCount > 0）：不得走尾部增量拉取
	mu.Lock()
	curStatus = "CASCADE_RUN_STATUS_RUNNING"
	curSteps = 24
	curBgTaskCount = 1
	mu.Unlock()
	_ = watcher.scanOnceWithMaxAge(0)
	time.Sleep(280 * time.Millisecond)
	fullBeforeBg := fullCalls.Load()
	stepsBeforeBg := stepCalls.Load()
	mu.Lock()
	curSteps = 25
	mu.Unlock()
	_ = watcher.scanOnceWithMaxAge(0)
	if fullCalls.Load() != fullBeforeBg+1 || stepCalls.Load() != stepsBeforeBg {
		t.Fatalf("expected backgroundTaskCount>0 to force full fetch (full=%d want=%d, steps=%d want=%d)",
			fullCalls.Load(), fullBeforeBg+1, stepCalls.Load(), stepsBeforeBg)
	}
}
