package notifier

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/proxy"
)

func TestSyncFromDetails_BlocksTerminalStatusesFromPushToStartAndUpdates(t *testing.T) {
	var (
		mu       sync.Mutex
		requests []APNsLiveActivityRequest
	)
	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req APNsLiveActivityRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		mu.Lock()
		requests = append(requests, req)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer relaySrv.Close()

	store, err := NewPushDeviceStore(filepath.Join(t.TempDir(), "push_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore failed: %v", err)
	}
	if err := store.UpsertLiveActivityStartToken("dev-start", "ios", sampleHexToken("1111"), "production", nil); err != nil {
		t.Fatalf("UpsertLiveActivityStartToken failed: %v", err)
	}
	if err := store.UpsertLiveActivityToken("dev-update", "ios", "casc-done", sampleHexToken("2222"), "production"); err != nil {
		t.Fatalf("UpsertLiveActivityToken failed: %v", err)
	}

	curTime := time.Date(2026, 12, 15, 22, 0, 0, 0, time.UTC)
	disp := NewLiveActivityDispatcher(NewAPNsRelayClient(relaySrv.URL, store), true)
	disp.SetStartDelay(0)
	disp.nowFunc = func() time.Time { return curTime }

	// 1. Terminal states (COMPLETED / FAILED / CANCELLED) must NEVER Push-to-Start or emit non-end updates.
	terminalCases := []*proxy.TrajectoryDetails{
		{CascadeID: "casc-done", Title: "Old Completed", Status: "CASCADE_RUN_STATUS_IDLE", TotalSteps: 42},
		{CascadeID: "casc-done", Title: "Old Completed", Status: "CASCADE_RUN_STATUS_COMPLETED", TotalSteps: 42},
		{CascadeID: "casc-done", Title: "Old Failed", Status: "CASCADE_RUN_STATUS_ERROR", HasError: true, TotalSteps: 42},
		{CascadeID: "casc-done", Title: "Old Cancelled", Status: "CASCADE_RUN_STATUS_CANCELLED", TotalSteps: 42},
	}
	for _, tc := range terminalCases {
		disp.SyncFromDetails(context.Background(), tc)
	}

	mu.Lock()
	if len(requests) != 0 {
		t.Fatalf("expected 0 APNs pushes for terminal statuses, got %+v", requests)
	}
	mu.Unlock()

	if store.HasLiveActivityStateForCascade("casc-never-started") {
		t.Fatalf("unexpected persisted state for unstarted cascade")
	}

	// 2. Parent IDLE while a subagent is genuinely running -> TASK_RUNNING (non-terminal) IS allowed.
	subParent := &proxy.TrajectoryDetails{
		CascadeID:           "casc-sub-parent",
		Title:               "Active Subagent Parent",
		Status:              "CASCADE_RUN_STATUS_IDLE",
		HasRunningSubagents: true,
		TotalSteps:          12,
	}
	disp.SyncFromDetails(context.Background(), subParent)

	mu.Lock()
	defer mu.Unlock()
	if len(requests) != 1 || requests[0].Event != "start" || requests[0].ContentState.Status != "TASK_RUNNING" {
		t.Fatalf("expected TASK_RUNNING push-to-start for active subagent parent, got %+v", requests)
	}
}

func TestSyncExistingFromDetails_NeverFiresPushToStart(t *testing.T) {
	var (
		mu       sync.Mutex
		requests []APNsLiveActivityRequest
	)
	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req APNsLiveActivityRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		mu.Lock()
		requests = append(requests, req)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer relaySrv.Close()

	store, err := NewPushDeviceStore(filepath.Join(t.TempDir(), "push_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore failed: %v", err)
	}
	_ = store.UpsertLiveActivityStartToken("dev-start-only", "ios", sampleHexToken("3333"), "production", nil)
	_ = store.UpsertLiveActivityToken("dev-existing", "ios", "casc-wait", sampleHexToken("4444"), "production")

	curTime := time.Date(2026, 12, 15, 22, 10, 0, 0, time.UTC)
	disp := NewLiveActivityDispatcher(NewAPNsRelayClient(relaySrv.URL, store), true)
	disp.SetStartDelay(0)
	disp.nowFunc = func() time.Time { return curTime }

	waiting := &proxy.TrajectoryDetails{
		CascadeID:  "casc-wait",
		Title:      "Old Waiting Plan",
		Status:     "CASCADE_RUN_STATUS_IDLE",
		TotalSteps: 20,
		CanProceed: true,
	}
	disp.SyncExistingFromDetails(context.Background(), waiting)

	mu.Lock()
	defer mu.Unlock()
	if len(requests) != 1 {
		t.Fatalf("expected only existing update token to receive update, got %d requests: %+v", len(requests), requests)
	}
	if requests[0].Event != "update" || requests[0].PushToken != sampleHexToken("4444") {
		t.Fatalf("expected event=update on existing token only (never Push-to-Start), got %+v", requests[0])
	}
}

func TestHasHardLiveProgressSignals_DistinguishesSoftHeuristics(t *testing.T) {
	// Transitional text or stale summary notFullyIdle alone is a soft heuristic, NOT hard runtime activity.
	softDetails := &proxy.TrajectoryDetails{
		CascadeID: "casc-soft",
		Status:    "CASCADE_RUN_STATUS_IDLE",
		Steps: []proxy.TrajectoryStep{
			{
				Type:   "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
				Status: "CORTEX_STEP_STATUS_DONE",
				PlannerResponse: &proxy.TrajectoryPlannerResponse{
					Response: "正在等待测试完成...",
				},
			},
		},
	}
	softSig := CascadeProgressSignals{SummaryNotFullyIdle: true}
	if inProg, _ := IsCascadeInProgressWithSignals(softDetails, softSig); !inProg {
		t.Fatal("expected soft signals to initially hold completion")
	}
	if hasHardLiveProgressSignals(softDetails, softSig) {
		t.Fatal("expected transitional text / summary notFullyIdle alone NOT to be treated as hard live progress")
	}

	// Non-daemon blocking task IS a hard live signal.
	hardDetails := &proxy.TrajectoryDetails{
		CascadeID: "casc-hard",
		Status:    "CASCADE_RUN_STATUS_IDLE",
		RunningTasks: []proxy.RunningTaskItem{
			{ID: "t1", ToolSummary: "go test ./...", IsDaemon: false},
		},
	}
	if !hasHardLiveProgressSignals(hardDetails, CascadeProgressSignals{}) {
		t.Fatal("expected active non-daemon task to be treated as hard live progress")
	}

	// Standing daemon alone is NOT a hard live signal.
	daemonDetails := &proxy.TrajectoryDetails{
		CascadeID: "casc-daemon",
		Status:    "CASCADE_RUN_STATUS_IDLE",
		RunningTasks: []proxy.RunningTaskItem{
			{ID: "d1", ToolSummary: "npm run dev", IsDaemon: true},
		},
	}
	if hasHardLiveProgressSignals(daemonDetails, CascadeProgressSignals{}) {
		t.Fatal("expected standing daemon alone NOT to be treated as hard live progress")
	}
}

func TestHasHardLiveProgressSignals_IgnoresStaleAndResolvedSteps(t *testing.T) {
	mustDecodeSteps := func(raw string) []proxy.TrajectoryStep {
		t.Helper()
		var steps []proxy.TrajectoryStep
		if err := json.Unmarshal([]byte(raw), &steps); err != nil {
			t.Fatalf("unmarshal steps: %v", err)
		}
		return steps
	}

	softSig := CascadeProgressSignals{SummaryNotFullyIdle: true}

	// 1. Stale prior-turn RUNNING step + soft summary signal must NOT count as hard live work
	// (otherwise softBgHoldTTL would reset forever and leak the sleep guard / Live Activity).
	stalePriorTurn := &proxy.TrajectoryDetails{
		CascadeID: "casc-stale-prior",
		Status:    "CASCADE_RUN_STATUS_IDLE",
		Steps: mustDecodeSteps(`[
			{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE"},
			{"type":"CORTEX_STEP_TYPE_RUN_COMMAND","status":"CORTEX_STEP_STATUS_RUNNING","taskDetails":{"id":"old-task","description":"stale build"}},
			{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE"},
			{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"Done."}}
		]`),
	}
	if inProg, _ := IsCascadeInProgressWithSignals(stalePriorTurn, softSig); !inProg {
		t.Fatal("expected soft summary signal to hold initially")
	}
	if hasHardLiveProgressSignals(stalePriorTurn, softSig) {
		t.Fatal("expected stale prior-turn RUNNING step NOT to be treated as hard live progress")
	}

	// 2. Current-turn RUNNING step already resolved by a subsequent SYSTEM_MESSAGE must NOT count as hard live work.
	resolvedCurrentTurn := &proxy.TrajectoryDetails{
		CascadeID: "casc-resolved-cur",
		Status:    "CASCADE_RUN_STATUS_IDLE",
		Steps: mustDecodeSteps(`[
			{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE"},
			{"type":"CORTEX_STEP_TYPE_RUN_COMMAND","status":"CORTEX_STEP_STATUS_RUNNING","taskDetails":{"id":"task-55","description":"go test"}},
			{"type":"CORTEX_STEP_TYPE_SYSTEM_MESSAGE","status":"CORTEX_STEP_STATUS_DONE","systemMessage":{"content":"Task id \"conv/task-55\" finished with result: ok"}},
			{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"Done."}}
		]`),
	}
	if hasHardLiveProgressSignals(resolvedCurrentTurn, softSig) {
		t.Fatal("expected resolved current-turn RUNNING step NOT to be treated as hard live progress")
	}

	// 3. Unresolved current-turn RUNNING step MUST still count as hard live work.
	activeCurrentTurn := &proxy.TrajectoryDetails{
		CascadeID: "casc-active-cur",
		Status:    "CASCADE_RUN_STATUS_IDLE",
		Steps: mustDecodeSteps(`[
			{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE"},
			{"type":"CORTEX_STEP_TYPE_RUN_COMMAND","status":"CORTEX_STEP_STATUS_RUNNING","taskDetails":{"id":"task-77","description":"building"}}
		]`),
	}
	if !hasHardLiveProgressSignals(activeCurrentTurn, CascadeProgressSignals{}) {
		t.Fatal("expected unresolved current-turn RUNNING step to be treated as hard live progress")
	}
}
