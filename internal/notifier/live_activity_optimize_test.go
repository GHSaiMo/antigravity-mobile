package notifier

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/proxy"
)

func TestLiveActivity_ShortTaskDebounceAndPendingBypass(t *testing.T) {
	var (
		mu       sync.Mutex
		requests []APNsLiveActivityRequest
	)
	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req APNsLiveActivityRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		requests = append(requests, req)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(APNsRelayResponse{OK: true, Status: 200})
	}))
	defer relaySrv.Close()

	store, _ := NewPushDeviceStore("")
	_ = store.UpsertLiveActivityStartToken("dev-ios", "ios", sampleHexToken("1010"), "production", nil)

	curTime := time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)
	disp := NewLiveActivityDispatcher(NewAPNsRelayClient(relaySrv.URL, store), true)
	disp.nowFunc = func() time.Time { return curTime }

	// 1. Short 10-second task finishes before 15s debounce -> 0 APNs pushes total (neither start nor end).
	shortDetails := &proxy.TrajectoryDetails{
		CascadeID:  "casc-short",
		Title:      "Quick Question",
		Status:     "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps: 1,
	}
	disp.SyncFromDetails(context.Background(), shortDetails)
	curTime = curTime.Add(10 * time.Second)
	shortDetails.TotalSteps = 2
	disp.SyncFromDetails(context.Background(), shortDetails)
	curTime = curTime.Add(2 * time.Second)
	disp.EndSession(context.Background(), "casc-short", "Quick Question", "COMPLETED", 2)

	mu.Lock()
	if len(requests) != 0 {
		mu.Unlock()
		t.Fatalf("expected 0 Live Activity pushes for short <15s task, got %d: %+v", len(requests), requests)
	}
	mu.Unlock()

	// 2. CleanupStaleTracks must NOT evict a fresh deferred track whose lastSentAt is still zero.
	longDetails := &proxy.TrajectoryDetails{
		CascadeID:  "casc-long",
		Title:      "Long Refactor",
		Status:     "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps: 1,
	}
	longStart := curTime
	disp.SyncFromDetails(context.Background(), longDetails)
	curTime = curTime.Add(10 * time.Second)
	disp.CleanupStaleTracks(30 * time.Minute)
	curTime = curTime.Add(6 * time.Second) // 16s since longStart >= 15s
	longDetails.TotalSteps = 3
	disp.SyncFromDetails(context.Background(), longDetails)

	mu.Lock()
	if len(requests) != 1 || requests[0].Event != "start" {
		mu.Unlock()
		t.Fatalf("expected Push-to-Start after 16s, got %+v", requests)
	}
	if requests[0].ContentState.StartedAt != float64(longStart.Unix()) {
		mu.Unlock()
		t.Fatalf("expected StartedAt=%d (firstSeenAt), got %.0f", longStart.Unix(), requests[0].ContentState.StartedAt)
	}
	mu.Unlock()

	// 3. Pending approval bypasses 15s debounce immediately at t=0s.
	approvalDetails := &proxy.TrajectoryDetails{
		CascadeID:  "casc-urgent",
		Title:      "Run Migration",
		Status:     "CASCADE_RUN_STATUS_WAITING_FOR_USER",
		TotalSteps: 2,
		PendingInteraction: &proxy.PendingInteraction{
			Type:      "run_command",
			StepIndex: 2,
			Target:    "go test ./...",
		},
	}
	disp.SyncFromDetails(context.Background(), approvalDetails)

	mu.Lock()
	if len(requests) != 2 || requests[1].Event != "start" || !requests[1].ContentState.HasPendingAction {
		mu.Unlock()
		t.Fatalf("expected immediate Push-to-Start on pending approval, got %+v", requests)
	}
	mu.Unlock()
}

func TestLiveActivity_SteppedRoutineBackoffAndPlanMilestoneBoost(t *testing.T) {
	var (
		mu       sync.Mutex
		requests []APNsLiveActivityRequest
	)
	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req APNsLiveActivityRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		requests = append(requests, req)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(APNsRelayResponse{OK: true, Status: 200})
	}))
	defer relaySrv.Close()

	store, _ := NewPushDeviceStore("")
	_ = store.UpsertLiveActivityToken("dev-ios", "ios", "casc-backoff", sampleHexToken("2020"), "production")

	curTime := time.Date(2026, 12, 8, 16, 0, 0, 0, time.UTC)
	disp := NewLiveActivityDispatcher(NewAPNsRelayClient(relaySrv.URL, store), true)
	disp.nowFunc = func() time.Time { return curTime }

	details := &proxy.TrajectoryDetails{
		CascadeID:  "casc-backoff",
		Title:      "Deep Refactor",
		Status:     "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps: 1,
		ActivePlan: &proxy.StepPlanItem{
			DoneCount:  0,
			TotalCount: 4,
			Items:      []proxy.StepPlanItemEntry{{Title: "Step 1", Status: "in_progress"}},
		},
	}

	// t=0: initial update (critical !hasSentOnce) -> 1
	disp.SyncFromDetails(context.Background(), details)

	// t=+65s (age 1m05s < 2m): 60s window -> allowed -> 2
	curTime = curTime.Add(65 * time.Second)
	details.TotalSteps = 3
	disp.SyncFromDetails(context.Background(), details)
	mu.Lock()
	if len(requests) != 2 {
		mu.Unlock()
		t.Fatalf("expected 2 requests at t=65s (<2m uses 60s interval), got %d", len(requests))
	}
	mu.Unlock()

	// t=+125s from start (60s since last send, age 2m05s >= 2m): medium backoff requires 180s -> throttled!
	curTime = curTime.Add(60 * time.Second)
	details.TotalSteps = 5
	disp.SyncFromDetails(context.Background(), details)
	mu.Lock()
	if len(requests) != 2 {
		mu.Unlock()
		t.Fatalf("expected routine update at age=2m05s with 60s gap to be throttled (180s interval), got %d", len(requests))
	}
	mu.Unlock()

	// t=+245s from start (180s since last send, age 4m05s): medium 180s interval satisfied -> allowed -> 3
	curTime = curTime.Add(120 * time.Second)
	details.TotalSteps = 7
	disp.SyncFromDetails(context.Background(), details)
	mu.Lock()
	if len(requests) != 3 {
		mu.Unlock()
		t.Fatalf("expected routine update after 180s medium interval, got %d", len(requests))
	}
	mu.Unlock()

	// t=+425s from start (180s since last send, age 7m05s >= 5m): long backoff requires 300s -> throttled!
	curTime = curTime.Add(180 * time.Second)
	details.TotalSteps = 9
	disp.SyncFromDetails(context.Background(), details)
	mu.Lock()
	if len(requests) != 3 {
		mu.Unlock()
		t.Fatalf("expected routine update at age=7m05s with 180s gap to be throttled (300s interval), got %d", len(requests))
	}
	mu.Unlock()

	// Plan milestone boost: DoneCount advances 0 -> 1 at 180s gap (still >= 60s floor) -> allowed -> 4!
	details.ActivePlan.DoneCount = 1
	disp.SyncFromDetails(context.Background(), details)
	mu.Lock()
	if len(requests) != 4 {
		mu.Unlock()
		t.Fatalf("expected ActivePlan milestone advancement to boost interval to 60s floor, got %d", len(requests))
	}
	mu.Unlock()

	// Without further plan progress, next send at +200s (< 300s) is throttled, while +305s (>= 300s) sends -> 5.
	curTime = curTime.Add(200 * time.Second)
	details.TotalSteps = 12
	disp.SyncFromDetails(context.Background(), details)
	mu.Lock()
	if len(requests) != 4 {
		mu.Unlock()
		t.Fatalf("expected routine update at +200s (<300s) to stay throttled, got %d", len(requests))
	}
	mu.Unlock()

	curTime = curTime.Add(105 * time.Second)
	details.TotalSteps = 14
	disp.SyncFromDetails(context.Background(), details)
	mu.Lock()
	if len(requests) != 5 {
		mu.Unlock()
		t.Fatalf("expected routine update at +305s (>=300s) to send, got %d", len(requests))
	}
	mu.Unlock()

	// Entering & leaving WAITING_APPROVAL resets routine backoff anchor so next update uses 60s again!
	curTime = curTime.Add(5 * time.Second)
	details.PendingInteraction = &proxy.PendingInteraction{Type: "run_command", StepIndex: 14, Target: "ls"}
	disp.SyncFromDetails(context.Background(), details) // +1 => 6 (p=10)
	curTime = curTime.Add(5 * time.Second)
	details.PendingInteraction = nil
	details.TotalSteps = 15
	disp.SyncFromDetails(context.Background(), details) // +1 => 7 (p=10, resets routineAnchorAt)
	curTime = curTime.Add(62 * time.Second)
	details.TotalSteps = 16
	disp.SyncFromDetails(context.Background(), details) // +1 => 8 (p=5, fresh 60s window after approval)

	mu.Lock()
	defer mu.Unlock()
	if len(requests) != 8 || requests[7].Priority != 5 || requests[7].ContentState.StepCount != 16 {
		t.Fatalf("expected 8 requests with refreshed 60s cadence after approval, got %d (last=%+v)", len(requests), requests[len(requests)-1])
	}
}

func TestLiveActivity_AntigravityForegroundRelaxesRoutineInterval(t *testing.T) {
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
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(APNsRelayResponse{OK: true, Status: 200})
	}))
	defer relaySrv.Close()

	store, _ := NewPushDeviceStore("")
	_ = store.UpsertLiveActivityToken("dev-ios", "ios", "casc-fg-agy", sampleHexToken("3030"), "production")

	n := NewNotifier(config.NotificationConfig{
		Enabled:                 true,
		APNSEnabled:             true,
		APNSRelayURL:            relaySrv.URL,
		LiveActivityPushEnabled: true,
	})
	// DesktopActiveMute stays false, but Antigravity Desktop is frontmost and user is active.
	n.SetDesktopPresenceDetector(NewDesktopPresenceDetectorWithProbe(func() DesktopPresenceSnapshot {
		return DesktopPresenceSnapshot{
			Supported:               true,
			ScreenLocked:            false,
			IdleDuration:            5 * time.Second,
			ForegroundSupported:     true,
			ForegroundApp:           "Antigravity",
			ForegroundIsAntigravity: true,
		}
	}))
	n.AttachAPNsClient(NewAPNsRelayClient(relaySrv.URL, store), true)

	disp := n.LiveActivity()
	curTime := time.Date(2026, 12, 8, 17, 0, 0, 0, time.UTC)
	disp.nowFunc = func() time.Time { return curTime }

	details := &proxy.TrajectoryDetails{
		CascadeID:  "casc-fg-agy",
		Title:      "Desktop Coding",
		Status:     "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps: 1,
	}
	disp.SyncFromDetails(context.Background(), details) // initial -> 1

	// At +120s (< 300s): throttled because Antigravity Desktop is frontmost active.
	curTime = curTime.Add(120 * time.Second)
	details.TotalSteps = 4
	disp.SyncFromDetails(context.Background(), details)
	mu.Lock()
	if len(requests) != 1 {
		mu.Unlock()
		t.Fatalf("expected routine update at +120s to be relaxed to 300s while Antigravity is frontmost, got %d", len(requests))
	}
	mu.Unlock()

	// At +305s (>= 300s): allowed -> 2.
	curTime = curTime.Add(185 * time.Second)
	details.TotalSteps = 6
	disp.SyncFromDetails(context.Background(), details)
	mu.Lock()
	defer mu.Unlock()
	if len(requests) != 2 {
		t.Fatalf("expected routine update after 300s while Antigravity frontmost, got %d", len(requests))
	}
}

func TestLiveActivity_DeviceLevelForegroundSuppressionAndLockResync(t *testing.T) {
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
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(APNsRelayResponse{OK: true, Status: 200})
	}))
	defer relaySrv.Close()

	store, _ := NewPushDeviceStore("")
	startTok := sampleHexToken("4040")
	updateTok := sampleHexToken("5050")
	_ = store.UpsertLiveActivityStartToken("dev-ios", "ios", startTok, "production", nil)
	_ = store.UpsertLiveActivityToken("dev-ios", "ios", "casc-other", updateTok, "production")

	curTime := time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC)
	disp := NewLiveActivityDispatcher(NewAPNsRelayClient(relaySrv.URL, store), true)
	disp.nowFunc = func() time.Time { return curTime }

	deviceOpen := true
	disp.SetActiveDeviceChecker(func(deviceID string) bool {
		return deviceID == "dev-ios" && deviceOpen
	})

	// 1. Non-pending Push-to-Start on casc-new is skipped while dev-ios has an active foreground WS
	//    even after the 15s debounce window elapses.
	newDetails := &proxy.TrajectoryDetails{
		CascadeID:  "casc-new",
		Title:      "Background Task",
		Status:     "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps: 2,
	}
	disp.SyncFromDetails(context.Background(), newDetails)
	curTime = curTime.Add(20 * time.Second)
	disp.SyncFromDetails(context.Background(), newDetails)
	mu.Lock()
	if len(requests) != 0 {
		mu.Unlock()
		t.Fatalf("expected non-pending Push-to-Start skipped while device is open in foreground, got %+v", requests)
	}
	mu.Unlock()

	// 2. Existing card on casc-other gets initial baseline, then skips routine updates while device stays open
	//    even across 4 minutes (no per-cascade chat stream needed — device-level events WS suffices).
	otherDetails := &proxy.TrajectoryDetails{
		CascadeID:  "casc-other",
		Title:      "List Screen Task",
		Status:     "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps: 1,
	}
	disp.SyncFromDetails(context.Background(), otherDetails) // initial -> 1
	curTime = curTime.Add(4 * time.Minute)
	otherDetails.TotalSteps = 10
	disp.SyncFromDetails(context.Background(), otherDetails) // foreground device -> skipped!
	mu.Lock()
	if len(requests) != 1 {
		mu.Unlock()
		t.Fatalf("expected routine update on casc-other skipped while device open in foreground, got %d", len(requests))
	}
	mu.Unlock()

	// 3. User locks iPhone (deviceOpen=false):
	//    - casc-new immediately fires Push-to-Start (already past 15s firstSeenAt)
	//    - casc-other immediately resyncs missed step 10 (deferredSync bypasses long backoff once >= 60s)
	deviceOpen = false
	curTime = curTime.Add(2 * time.Second)
	disp.SyncFromDetails(context.Background(), newDetails)
	disp.SyncFromDetails(context.Background(), otherDetails)

	mu.Lock()
	defer mu.Unlock()
	if len(requests) != 3 {
		t.Fatalf("expected 3 total requests after locking phone (initial + start + resync), got %d: %+v", len(requests), requests)
	}
	if requests[1].Event != "start" || requests[1].Attributes == nil || requests[1].Attributes.CascadeID != "casc-new" {
		t.Fatalf("expected Push-to-Start for casc-new upon phone lock, got %+v", requests[1])
	}
	if requests[2].Event != "update" || requests[2].ContentState.StepCount != 10 {
		t.Fatalf("expected immediate resync at step 10 for casc-other upon phone lock, got %+v", requests[2])
	}
}

func TestLiveActivity_StartDelayEnvOverride(t *testing.T) {
	t.Setenv("LIVE_ACTIVITY_START_DELAY_SEC", "0")
	if got := defaultLiveActivityStartDelay(); got != 0 {
		t.Fatalf("expected 0 start delay when env=0, got %v", got)
	}
	t.Setenv("LIVE_ACTIVITY_START_DELAY_SEC", "25")
	if got := defaultLiveActivityStartDelay(); got != 25*time.Second {
		t.Fatalf("expected 25s start delay when env=25, got %v", got)
	}
	t.Setenv("LIVE_ACTIVITY_START_DELAY_SEC", "999")
	if got := defaultLiveActivityStartDelay(); got != liveActivityMaxStartDelay {
		t.Fatalf("expected clamped start delay %v, got %v", liveActivityMaxStartDelay, got)
	}
}
