package notifier

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
)

func TestPendingInteractionApprovalKey_SeparatesSubagentSourceCascade(t *testing.T) {
	parentBare := &proxy.PendingInteraction{Type: "permission", StepIndex: 3}
	childBare := &proxy.PendingInteraction{Type: "permission", StepIndex: 3, SourceCascadeID: "sub-1"}
	childOther := &proxy.PendingInteraction{Type: "permission", StepIndex: 3, SourceCascadeID: "sub-2"}

	kParent := pendingInteractionApprovalKey(parentBare)
	kChild1 := pendingInteractionApprovalKey(childBare)
	kChild2 := pendingInteractionApprovalKey(childOther)

	if kParent != "pi:3:permission" {
		t.Fatalf("legacy bare key changed: %q", kParent)
	}
	if kChild1 == kParent || kChild2 == kChild1 {
		t.Fatalf("expected distinct approval keys across parent/subagents: parent=%q child1=%q child2=%q", kParent, kChild1, kChild2)
	}
}

func TestWatcher_NotifiesOnWaitingSubagentWhenParentIdle(t *testing.T) {
	const (
		parentID   = "cid-watcher-sub-parent"
		parentTraj = "traj-watcher-sub-parent"
		childID    = "cid-watcher-sub-child"
		childTraj  = "traj-watcher-sub-child"
	)
	proxy.ClearTrajectoryCache(parentID)
	proxy.ClearTrajectoryCache(childID)
	t.Cleanup(func() {
		proxy.ClearTrajectoryCache(parentID)
		proxy.ClearTrajectoryCache(childID)
	})

	var mu sync.Mutex
	childWaiting := false
	recentBase := time.Now().UTC().Add(-2 * time.Minute)
	parentMod := recentBase.Format(time.RFC3339)
	childMod := recentBase.Add(5 * time.Second).Format(time.RFC3339)

	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		isWaiting := childWaiting
		mu.Unlock()

		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			waitingJSON := `[]`
			if isWaiting {
				waitingJSON = `[{"stepIndex": 1}]`
			}
			_, _ = w.Write([]byte(`{
				"trajectorySummaries": {
					"` + parentID + `": {
						"summary": "Parent Orchestrator",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 2,
						"lastModifiedTime": "` + parentMod + `"
					},
					"` + childID + `": {
						"summary": "Browser Worker",
						"status": "CASCADE_RUN_STATUS_RUNNING",
						"stepCount": 2,
						"parentConversationId": "` + parentID + `",
						"waitingSteps": ` + waitingJSON + `,
						"lastModifiedTime": "` + childMod + `"
					}
				}
			}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			var req struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.CascadeID == parentID {
				_, _ = w.Write([]byte(`{
					"status": "CASCADE_RUN_STATUS_IDLE",
					"numTotalSteps": 2,
					"trajectory": {
						"trajectoryId": "` + parentTraj + `",
						"cascadeId": "` + parentID + `",
						"summary": "Parent Orchestrator",
						"steps": [
							{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": {"userResponse": "Run browser"}},
							{"type": "CORTEX_STEP_TYPE_INVOKE_SUBAGENT", "status": "CORTEX_STEP_STATUS_RUNNING", "invokeSubagent": {
								"subagents": [{"typeName": "browser", "role": "Browser Worker"}],
								"results": [{"conversationId": "` + childID + `"}]
							}}
						]
					}
				}`))
				return
			}
			if req.CascadeID == childID {
				stepStatus := "CORTEX_STEP_STATUS_RUNNING"
				reqInter := "null"
				if isWaiting {
					stepStatus = "CORTEX_STEP_STATUS_WAITING"
					reqInter = `{"permission":{"resource":{"action":"custom","target":"browser_venue:local_chrome"},"actionDescription":"Allow local browser"}}`
				}
				_, _ = w.Write([]byte(`{
					"status": "CASCADE_RUN_STATUS_RUNNING",
					"numTotalSteps": 2,
					"trajectory": {
						"trajectoryId": "` + childTraj + `",
						"cascadeId": "` + childID + `",
						"metadata": {"parentConversationId": "` + parentID + `"},
						"steps": [
							{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": {"userResponse": "Open page"}},
							{"type": "CORTEX_STEP_TYPE_GENERIC", "status": "` + stepStatus + `", "requestedInteraction": ` + reqInter + `}
						]
					}
				}`))
				return
			}
			http.NotFound(w, r)
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer ts.Close()

	port := ts.Listener.Addr().(*net.TCPAddr).Port
	p := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
	p.SetTestUpstream(port, "test-token")

	sender := &mockSender{}
	n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	w := NewWatcher(p, n)

	// 1. Initial baseline sync while child is running without waiting steps.
	w.scanOnceWithMaxAge(0)
	if sender.count.Load() != 0 {
		t.Fatalf("expected 0 notifications on initial baseline sync, got %d", sender.count.Load())
	}

	// 2. Child enters waiting permission state while parent remains IDLE.
	mu.Lock()
	childWaiting = true
	mu.Unlock()
	proxy.ClearTrajectoryCache(childID)
	proxy.ClearTrajectoryCache(parentID)

	w.scanOnceWithMaxAge(0)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if sender.count.Load() > 0 {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("expected Watcher to emit approval push for waiting subagent while parent is IDLE, got 0 alerts")
}
