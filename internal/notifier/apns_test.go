package notifier

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/internal/securefile"
)

func sampleHexToken(prefix string) string {
	return prefix + strings.Repeat("a", 64-len(prefix))
}

func TestPushDeviceStore_PersistenceAndLifecycle(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "push_devices.json")
	store, err := NewPushDeviceStore(storePath)
	if err != nil {
		t.Fatalf("NewPushDeviceStore failed: %v", err)
	}

	alertTok := sampleHexToken("1111")
	startTok := sampleHexToken("2222")
	actTok := sampleHexToken("3333")

	if err := store.UpsertAlertToken("dev-1", "ios", alertTok, "sandbox", nil, nil); err != nil {
		t.Fatalf("UpsertAlertToken failed: %v", err)
	}
	if err := store.UpsertLiveActivityStartToken("dev-1", "ios", startTok, "sandbox", nil); err != nil {
		t.Fatalf("UpsertLiveActivityStartToken failed: %v", err)
	}
	if err := store.UpsertLiveActivityToken("dev-1", "ios", "casc-1", actTok, "sandbox"); err != nil {
		t.Fatalf("UpsertLiveActivityToken failed: %v", err)
	}

	// Verify owner-only file permissions (0600 on Unix; protected current-user DACL on Windows)
	securefile.AssertPrivateFile(t, storePath)

	// Reload from disk
	store2, err := NewPushDeviceStore(storePath)
	if err != nil {
		t.Fatalf("reload NewPushDeviceStore failed: %v", err)
	}
	alerts := store2.ListAlertTargets()
	if len(alerts) != 1 || alerts[0].Token != alertTok || alerts[0].Env != "sandbox" {
		t.Fatalf("unexpected reloaded alert targets: %+v", alerts)
	}

	// Cascade with active token returns update target (IsStart=false); new cascade returns push-to-start (IsStart=true)
	t1 := store2.ListLiveActivityTargets("casc-1", true)
	if len(t1) != 1 || t1[0].IsStart || t1[0].Token != actTok {
		t.Fatalf("expected active update token for casc-1, got %+v", t1)
	}
	t2 := store2.ListLiveActivityTargets("casc-2", true)
	if len(t2) != 1 || !t2[0].IsStart || t2[0].Token != startTok {
		t.Fatalf("expected push-to-start token for casc-2, got %+v", t2)
	}

	// Disable notifications via preferences
	off := false
	if err := store2.UpdatePreferences("dev-1", &off, nil); err != nil {
		t.Fatalf("UpdatePreferences failed: %v", err)
	}
	if store2.HasAlertTargets() {
		t.Errorf("expected HasAlertTargets=false after disabling notifications")
	}

	// RemoveDevice purges record
	store2.RemoveDevice("dev-1")
	if store2.ActiveDeviceCount() != 0 {
		t.Errorf("expected 0 devices after RemoveDevice, got %d", store2.ActiveDeviceCount())
	}
}

func TestAPNsRelayClient_AlertAnd410Cleanup(t *testing.T) {
	var (
		mu       sync.Mutex
		received []APNsRelayAlertRequest
		fail410  bool
	)

	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/push/alert" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		var req APNsRelayAlertRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		received = append(received, req)
		should410 := fail410
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		if should410 {
			w.WriteHeader(http.StatusGone)
			_ = json.NewEncoder(w).Encode(APNsRelayResponse{
				OK:           false,
				Status:       410,
				Reason:       "Unregistered",
				Unregistered: true,
			})
			return
		}
		_ = json.NewEncoder(w).Encode(APNsRelayResponse{OK: true, Status: 200, APNsID: "apns-123"})
	}))
	defer relaySrv.Close()

	store, _ := NewPushDeviceStore("")
	tok := sampleHexToken("abcd")
	_ = store.UpsertAlertToken("dev-ios", "ios", tok, "production", nil, nil)

	apns := NewAPNsRelayClient(relaySrv.URL, store)
	notif := NewNotifier(config.NotificationConfig{Enabled: false}) // Neither FCM nor other senders configured
	notif.AttachAPNsClient(apns, true)

	if !notif.IsEnabled() {
		t.Fatalf("expected Notifier.IsEnabled() == true when APNs alert device is registered")
	}

	err := notif.NotifyAction("casc-999", "Fix Build", &proxy.PendingInteraction{
		Type:      "run_command",
		StepIndex: 5,
		Target:    "go test ./...",
	})
	if err != nil {
		t.Fatalf("NotifyAction failed: %v", err)
	}

	mu.Lock()
	if len(received) != 1 {
		mu.Unlock()
		t.Fatalf("expected 1 APNs alert request, got %d", len(received))
	}
	got := received[0]
	mu.Unlock()

	if got.DeviceToken != tok || got.Env != "production" {
		t.Errorf("unexpected target: %+v", got)
	}
	if got.InterruptionLevel != "time-sensitive" {
		t.Errorf("expected time-sensitive interruption level, got %q", got.InterruptionLevel)
	}
	if got.CascadeID != "casc-999" || got.CollapseID != "cascade-casc-999" {
		t.Errorf("unexpected cascade/collapse ids: %+v", got)
	}

	// Simulate 410 Unregistered -> token must be automatically cleared
	mu.Lock()
	fail410 = true
	mu.Unlock()

	if err := notif.NotifyCompleted("casc-999", "Fix Build", 6); err != nil {
		t.Fatalf("NotifyCompleted returned unexpected error on 410 cleanup: %v", err)
	}
	if store.HasAlertTargets() {
		t.Errorf("expected stale alert token to be cleared after 410 Unregistered")
	}
}

func TestLiveActivityDispatcher_StartThrottleCriticalAndEnd(t *testing.T) {
	var (
		mu       sync.Mutex
		requests []APNsLiveActivityRequest
	)

	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/push/live-activity" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		var req APNsLiveActivityRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		// Ensure payload stays well under Apple's 4 KB APNs ceiling
		raw, _ := json.Marshal(req)
		if len(raw) >= 4096 {
			t.Errorf("live activity payload exceeded 4KB: %d bytes", len(raw))
		}
		mu.Lock()
		requests = append(requests, req)
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(APNsRelayResponse{OK: true, Status: 200})
	}))
	defer relaySrv.Close()

	store, _ := NewPushDeviceStore("")
	startTok := sampleHexToken("5555")
	updateTok := sampleHexToken("6666")
	_ = store.UpsertLiveActivityStartToken("dev-1", "ios", startTok, "production", nil)

	apns := NewAPNsRelayClient(relaySrv.URL, store)
	disp := NewLiveActivityDispatcher(apns, true)

	curTime := time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC)
	disp.nowFunc = func() time.Time { return curTime }

	// 1. Short-task debounce: at t=0s, non-pending Push-to-Start is deferred (< 15s);
	//    once the run stays active past 15s, Push-to-Start fires with StartedAt anchored at t=0s.
	firstSeen := curTime
	details := &proxy.TrajectoryDetails{
		CascadeID:  "casc-live-1",
		Title:      strings.Repeat("超长会话标题测试", 20),
		Status:     "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps: 2,
		RunningTasks: []proxy.RunningTaskItem{
			{ID: "t1", ToolSummary: "编译测试", CommandLine: strings.Repeat("go test ", 40)},
		},
	}
	disp.SyncFromDetails(context.Background(), details)
	mu.Lock()
	if len(requests) != 0 {
		mu.Unlock()
		t.Fatalf("expected non-pending Push-to-Start to be debounced at t=0s, got %+v", requests)
	}
	mu.Unlock()

	curTime = curTime.Add(15 * time.Second)
	disp.SyncFromDetails(context.Background(), details)

	mu.Lock()
	if len(requests) != 1 || requests[0].Event != "start" || requests[0].AttributesType != "AgentActivityAttributes" || !requests[0].InputPushToken {
		mu.Unlock()
		t.Fatalf("expected push-to-start event, got %+v", requests)
	}
	if requests[0].Alert == nil || requests[0].Alert.Title == "" || requests[0].Alert.Body == "" {
		mu.Unlock()
		t.Fatalf("expected non-empty aps.alert on start event (required by iOS liveactivitiesd), got %+v", requests[0].Alert)
	}
	if requests[0].Alert.Sound != "" {
		mu.Unlock()
		t.Fatalf("expected empty sound on start event so Live Activity push-to-start is silent, got %q", requests[0].Alert.Sound)
	}
	if requests[0].ContentState.StartedAt != float64(firstSeen.Unix()) {
		mu.Unlock()
		t.Fatalf("expected StartedAt %.0f, got %.0f", float64(firstSeen.Unix()), requests[0].ContentState.StartedAt)
	}
	if requests[0].ContentState.LastUpdated != float64(curTime.Unix()) {
		mu.Unlock()
		t.Fatalf("expected Unix epoch LastUpdated %.0f, got %.0f", float64(curTime.Unix()), requests[0].ContentState.LastUpdated)
	}
	mu.Unlock()

	// 2. App reports the newly minted activity update token
	_ = store.UpsertLiveActivityToken("dev-1", "ios", "casc-live-1", updateTok, "production")

	// 3. Routine step change within 5 seconds -> must be throttled!
	curTime = curTime.Add(5 * time.Second)
	details.TotalSteps = 3
	disp.SyncFromDetails(context.Background(), details)
	mu.Lock()
	if len(requests) != 1 {
		mu.Unlock()
		t.Fatalf("expected routine update within throttle window to be skipped, got %d requests", len(requests))
	}
	mu.Unlock()

	// 4. Critical transition to WAITING_APPROVAL -> must bypass throttle with priority 10 immediately!
	curTime = curTime.Add(2 * time.Second)
	details.PendingInteraction = &proxy.PendingInteraction{
		Type:      "run_command",
		StepIndex: 3,
		Target:    "git status",
	}
	disp.SyncFromDetails(context.Background(), details)
	mu.Lock()
	if len(requests) != 2 || requests[1].Event != "update" || requests[1].Priority != 10 || !requests[1].ContentState.HasPendingAction {
		mu.Unlock()
		t.Fatalf("expected immediate priority=10 approval update, got %+v", requests)
	}
	mu.Unlock()

	// 5. Routine update within 60s throttle interval (45s) -> skipped; after 60s (62s) -> sent with priority 5!
	curTime = curTime.Add(20 * time.Second)
	details.PendingInteraction = nil
	details.TotalSteps = 4
	disp.SyncFromDetails(context.Background(), details) // status WAITING_APPROVAL -> RUNNING (critical, p=10)
	curTime = curTime.Add(45 * time.Second)
	details.TotalSteps = 5
	disp.SyncFromDetails(context.Background(), details) // routine within 60s window -> throttled
	mu.Lock()
	if len(requests) != 3 {
		mu.Unlock()
		t.Fatalf("expected routine update at 45s (< 60s window) to be throttled, got %d requests", len(requests))
	}
	mu.Unlock()

	curTime = curTime.Add(17 * time.Second) // 62s since last send >= 60s
	disp.SyncFromDetails(context.Background(), details) // routine step 4 -> 5 (p=5)

	mu.Lock()
	if len(requests) != 4 || requests[3].Priority != 5 || requests[3].ContentState.StepCount != 5 {
		mu.Unlock()
		t.Fatalf("expected routine priority=5 update at step 5, got %+v", requests)
	}
	mu.Unlock()

	// 6. EndSession retains COMPLETED state via priority=10 update, then DismissRetainedSession
	//    (or retention timer expiry) sends immediate event="end" and clears the active cascade token.
	curTime = curTime.Add(10 * time.Second)
	disp.EndSession(context.Background(), "casc-live-1", "Fix Build", "COMPLETED", 5)

	mu.Lock()
	if len(requests) != 5 || requests[4].Event != "update" || requests[4].Priority != 10 || requests[4].ContentState.Status != "COMPLETED" || requests[4].StaleDate <= curTime.Unix() {
		mu.Unlock()
		t.Fatalf("expected retained COMPLETED update event with stale_date, got %+v", requests)
	}
	mu.Unlock()

	if remaining := store.ListLiveActivityTargets("casc-live-1", false); len(remaining) != 1 {
		t.Fatalf("expected active cascade token to remain during retention window, got %+v", remaining)
	}

	curTime = curTime.Add(5 * time.Second)
	if !disp.DismissRetainedSession(context.Background(), "casc-live-1", curTime) {
		t.Fatalf("expected DismissRetainedSession to dismiss retained COMPLETED session")
	}

	mu.Lock()
	if len(requests) != 6 || requests[5].Event != "end" || requests[5].DismissalDate != curTime.Unix() {
		mu.Unlock()
		t.Fatalf("expected immediate end event after read-sync dismissal, got %+v", requests)
	}
	mu.Unlock()

	if remaining := store.ListLiveActivityTargets("casc-live-1", false); len(remaining) != 0 {
		t.Errorf("expected active cascade token to be cleared after retained end, got %+v", remaining)
	}
}

func TestAPNsRelayClient_SoundPreferences(t *testing.T) {
	var (
		mu       sync.Mutex
		received []APNsRelayAlertRequest
	)

	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req APNsRelayAlertRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		received = append(received, req)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(APNsRelayResponse{OK: true, Status: 200, APNsID: "apns-sound"})
	}))
	defer relaySrv.Close()

	storePath := filepath.Join(t.TempDir(), "push_devices.json")
	store, err := NewPushDeviceStore(storePath)
	if err != nil {
		t.Fatalf("NewPushDeviceStore failed: %v", err)
	}
	tok1 := sampleHexToken("1111")
	tok2 := sampleHexToken("2222")
	_ = store.UpsertAlertToken("dev-default", "ios", tok1, "production", nil, nil)
	_ = store.UpsertAlertToken("dev-custom", "ios", tok2, "production", nil, nil)
	if err := store.UpdateSoundPreferences("dev-custom", "chime", "electronic", "horn"); err != nil {
		t.Fatalf("UpdateSoundPreferences failed: %v", err)
	}

	// Reload from disk to verify persistence of sound preferences
	reloaded, err := NewPushDeviceStore(storePath)
	if err != nil {
		t.Fatalf("reload NewPushDeviceStore failed: %v", err)
	}

	apns := NewAPNsRelayClient(relaySrv.URL, reloaded)
	notif := NewNotifier(config.NotificationConfig{
		SoundAction:   "alarm",
		SoundComplete: "glass",
	})
	notif.AttachAPNsClient(apns, true)

	if err := notif.NotifyAction("casc-1", "Task 1", &proxy.PendingInteraction{Type: "run_command", StepIndex: 1, Target: "ls"}); err != nil {
		t.Fatalf("NotifyAction failed: %v", err)
	}
	if err := notif.NotifyCompleted("casc-2", "Task 2", 3); err != nil {
		t.Fatalf("NotifyCompleted failed: %v", err)
	}
	if err := notif.NotifyFailed("casc-3", "Task 3", 4); err != nil {
		t.Fatalf("NotifyFailed failed: %v", err)
	}
	if err := notif.NotifyStallAlert("casc-stall", "Task Stall", 10, 5); err != nil {
		t.Fatalf("NotifyStallAlert failed: %v", err)
	}

	mu.Lock()
	snap1 := append([]APNsRelayAlertRequest(nil), received...)
	mu.Unlock()
	if len(snap1) != 8 {
		t.Fatalf("expected 8 requests (4 notifications x 2 devices), got %d", len(snap1))
	}

	soundByDeviceAndCat := make(map[string]string)
	for _, r := range snap1 {
		soundByDeviceAndCat[r.DeviceToken+"|"+r.Category] = r.Sound
	}

	if got := soundByDeviceAndCat[tok1+"|antigravity_action"]; got != "alarm.caf" {
		t.Errorf("dev-default action sound = %q, want alarm.caf", got)
	}
	if got := soundByDeviceAndCat[tok1+"|antigravity_complete"]; got != "glass.caf" {
		t.Errorf("dev-default complete sound = %q, want glass.caf", got)
	}
	if got := soundByDeviceAndCat[tok1+"|antigravity_error"]; got != "suspense.caf" {
		t.Errorf("dev-default error sound = %q, want suspense.caf", got)
	}
	if got := soundByDeviceAndCat[tok1+"|task_stall_alert"]; got != "alarm.caf" {
		t.Errorf("dev-default stall sound = %q, want alarm.caf", got)
	}
	if got := soundByDeviceAndCat[tok2+"|antigravity_action"]; got != "electronic.caf" {
		t.Errorf("dev-custom action sound = %q, want electronic.caf", got)
	}
	if got := soundByDeviceAndCat[tok2+"|antigravity_complete"]; got != "chime.caf" {
		t.Errorf("dev-custom complete sound = %q, want chime.caf", got)
	}
	if got := soundByDeviceAndCat[tok2+"|antigravity_error"]; got != "horn.caf" {
		t.Errorf("dev-custom error sound = %q, want horn.caf", got)
	}
	if got := soundByDeviceAndCat[tok2+"|task_stall_alert"]; got != "horn.caf" {
		t.Errorf("dev-custom stall sound = %q, want horn.caf", got)
	}

	// Verify silence & default normalization (including empty soundError preserving previous value)
	if err := reloaded.UpdateSoundPreferences("dev-custom", "silence", "default", ""); err != nil {
		t.Fatalf("UpdateSoundPreferences silence/default failed: %v", err)
	}
	mu.Lock()
	received = nil
	mu.Unlock()
	_ = notif.NotifyAction("casc-4", "Task 4", &proxy.PendingInteraction{Type: "run_command", StepIndex: 2, Target: "pwd"})
	_ = notif.NotifyCompleted("casc-5", "Task 5", 5)
	_ = notif.NotifyFailed("casc-6", "Task 6", 6)

	mu.Lock()
	snap2 := append([]APNsRelayAlertRequest(nil), received...)
	mu.Unlock()
	soundByDeviceAndCat = make(map[string]string)
	for _, r := range snap2 {
		soundByDeviceAndCat[r.DeviceToken+"|"+r.Category] = r.Sound
	}
	if got := soundByDeviceAndCat[tok2+"|antigravity_action"]; got != "default" {
		t.Errorf("dev-custom default action sound = %q, want default", got)
	}
	if got := soundByDeviceAndCat[tok2+"|antigravity_complete"]; got != "silence.caf" {
		t.Errorf("dev-custom silence complete sound = %q, want silence.caf", got)
	}
	if got := soundByDeviceAndCat[tok2+"|antigravity_error"]; got != "horn.caf" {
		t.Errorf("dev-custom preserved error sound = %q, want horn.caf", got)
	}

	// Verify explicit error sound silence override
	if err := reloaded.UpdateSoundPreferences("dev-custom", "", "", "silence"); err != nil {
		t.Fatalf("UpdateSoundPreferences error silence failed: %v", err)
	}
	mu.Lock()
	received = nil
	mu.Unlock()
	_ = notif.NotifyFailed("casc-7", "Task 7", 7)
	_ = notif.NotifyCockpitAlert("Cockpit Offline", "timeout")

	mu.Lock()
	snap3 := append([]APNsRelayAlertRequest(nil), received...)
	mu.Unlock()
	soundByDeviceAndCat = make(map[string]string)
	for _, r := range snap3 {
		soundByDeviceAndCat[r.DeviceToken+"|"+r.Category] = r.Sound
	}
	if got := soundByDeviceAndCat[tok2+"|antigravity_error"]; got != "silence.caf" {
		t.Errorf("dev-custom silence error sound = %q, want silence.caf", got)
	}
	if got := soundByDeviceAndCat[tok2+"|cockpit_alert"]; got != "silence.caf" {
		t.Errorf("dev-custom silence cockpit sound = %q, want silence.caf", got)
	}
	if got := soundByDeviceAndCat[tok1+"|cockpit_alert"]; got != "suspense.caf" {
		t.Errorf("dev-default cockpit sound = %q, want suspense.caf", got)
	}
}

func TestLiveActivityDispatcher_NoDuplicateStartAcrossRestartAndConcurrentSessions(t *testing.T) {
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

	storePath := filepath.Join(t.TempDir(), "push_devices.json")
	store, err := NewPushDeviceStore(storePath)
	if err != nil {
		t.Fatalf("NewPushDeviceStore failed: %v", err)
	}
	startTok := sampleHexToken("7777")
	updateTokB := sampleHexToken("8888")
	_ = store.UpsertLiveActivityStartToken("dev-1", "ios", startTok, "production", nil)

	curTime := time.Now().UTC().Truncate(time.Second)
	disp1 := NewLiveActivityDispatcher(NewAPNsRelayClient(relaySrv.URL, store), true)
	disp1.SetStartDelay(0)
	disp1.nowFunc = func() time.Time { return curTime }

	// 1. Two concurrent working sessions A and B -> each gets exactly 1 Push-to-Start
	detailsA := &proxy.TrajectoryDetails{
		CascadeID:  "casc-A",
		Title:      "Session A",
		Status:     "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps: 2,
	}
	detailsB := &proxy.TrajectoryDetails{
		CascadeID:  "casc-B",
		Title:      "Session B",
		Status:     "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps: 1,
	}
	// Subagent should be ignored
	detailsSub := &proxy.TrajectoryDetails{
		CascadeID:          "casc-sub",
		Title:              "Subagent",
		Status:             "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps:         1,
		ParentConversation: "casc-A",
	}

	disp1.SyncFromDetails(context.Background(), detailsA)
	disp1.SyncFromDetails(context.Background(), detailsB)
	disp1.SyncFromDetails(context.Background(), detailsSub)

	mu.Lock()
	if len(requests) != 2 {
		mu.Unlock()
		t.Fatalf("expected exactly 2 start requests (A and B, not subagent), got %d", len(requests))
	}
	mu.Unlock()

	// 2. Simulate gateway restart 15 minutes later (past old 10m cooldown), with A still lacking update token and B having update token
	storeReloaded, err := NewPushDeviceStore(storePath)
	if err != nil {
		t.Fatalf("reload store failed: %v", err)
	}
	_ = storeReloaded.UpsertLiveActivityToken("dev-1", "ios", "casc-B", updateTokB, "production")

	curTime = curTime.Add(15 * time.Minute)
	disp2 := NewLiveActivityDispatcher(NewAPNsRelayClient(relaySrv.URL, storeReloaded), true)
	disp2.SetStartDelay(0)
	disp2.nowFunc = func() time.Time { return curTime }

	detailsA.TotalSteps = 5
	detailsB.TotalSteps = 4
	disp2.SyncFromDetails(context.Background(), detailsA) // MUST NOT send duplicate start!
	disp2.SyncFromDetails(context.Background(), detailsB) // MUST send update on updateTokB

	mu.Lock()
	if len(requests) != 3 {
		mu.Unlock()
		t.Fatalf("expected 3 total requests (no duplicate start for A, 1 update for B), got %d: %+v", len(requests), requests)
	}
	if requests[2].Event != "update" || requests[2].PushToken != updateTokB {
		mu.Unlock()
		t.Fatalf("expected update for casc-B on updateTokB, got %+v", requests[2])
	}
	mu.Unlock()

	// 3. EndSession for A clears A's persisted start marker even without an update token; B remains intact
	curTime = curTime.Add(1 * time.Minute)
	disp2.EndSession(context.Background(), "casc-A", "Session A", "COMPLETED", 5)

	if storeReloaded.HasLiveActivityStateForCascade("casc-A") {
		t.Errorf("expected casc-A live activity state to be cleared after EndSession")
	}
	if !storeReloaded.HasLiveActivityStateForCascade("casc-B") {
		t.Errorf("expected casc-B live activity state to remain active")
	}

	// 4. Subsequent working run of A can Push-to-Start cleanly again
	curTime = curTime.Add(10 * time.Second)
	detailsA.TotalSteps = 6
	disp2.SyncFromDetails(context.Background(), detailsA)

	mu.Lock()
	if len(requests) != 4 || requests[3].Event != "start" || requests[3].Attributes == nil || requests[3].Attributes.CascadeID != "casc-A" {
		mu.Unlock()
		t.Fatalf("expected fresh start for new run of casc-A, got %+v", requests)
	}
	mu.Unlock()
}

func TestLiveActivityDispatcher_CapThreeCardsApprovalPriority(t *testing.T) {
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

	store, err := NewPushDeviceStore(filepath.Join(t.TempDir(), "push_devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	_ = store.UpsertLiveActivityStartToken("dev-1", "ios", sampleHexToken("7777"), "production", nil)

	curTime := time.Now().UTC().Truncate(time.Second)
	disp := NewLiveActivityDispatcher(NewAPNsRelayClient(relaySrv.URL, store), true)
	disp.SetStartDelay(0)
	disp.nowFunc = func() time.Time { return curTime }

	mk := func(id string) *proxy.TrajectoryDetails {
		return &proxy.TrajectoryDetails{CascadeID: id, Title: id, Status: "CASCADE_RUN_STATUS_RUNNING", TotalSteps: 3}
	}
	starts := func() map[string]bool {
		mu.Lock()
		defer mu.Unlock()
		m := map[string]bool{}
		for _, r := range requests {
			if r.Event == "start" && r.Attributes != nil {
				m[r.Attributes.CascadeID] = true
			}
		}
		return m
	}

	// 5 working sessions -> only first 3 get a card
	for _, id := range []string{"c1", "c2", "c3", "c4", "c5"} {
		disp.SyncFromDetails(context.Background(), mk(id))
		curTime = curTime.Add(time.Second)
	}
	if got := starts(); len(got) != 3 || !got["c1"] || !got["c2"] || !got["c3"] {
		t.Fatalf("expected starts for c1..c3 only, got %v", got)
	}

	// c4 needs approval -> evicts least-recent non-pending (c1), c1 gets an end
	pend := mk("c4")
	pend.CanProceed = true
	disp.SyncFromDetails(context.Background(), pend)
	if got := starts(); len(got) != 4 || !got["c4"] {
		t.Fatalf("expected c4 started after eviction, got %v", got)
	}
	if store.HasLiveActivityStateForCascade("c1") {
		t.Errorf("evicted c1 state should be cleared")
	}
	// c1 stays denied while full
	curTime = curTime.Add(10 * time.Second)
	disp.SyncFromDetails(context.Background(), mk("c1"))
	if len(starts()) != 4 {
		t.Fatalf("c1 must not be re-started while cap is full")
	}
}

func TestLiveActivityDispatcher_FailureExponentialBackoffNoStorm(t *testing.T) {
	var (
		mu       sync.Mutex
		hits     int
		respCode = http.StatusTooManyRequests
		reason   = "TooManyRequests"
	)
	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits++
		code := respCode
		rsn := reason
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(APNsRelayResponse{
			OK:     code == http.StatusOK,
			Status: code,
			Reason: rsn,
		})
	}))
	defer relaySrv.Close()

	store, _ := NewPushDeviceStore("")
	_ = store.UpsertLiveActivityStartToken("dev-storm", "ios", sampleHexToken("8888"), "production", nil)

	curTime := time.Date(2026, 11, 22, 3, 0, 0, 0, time.UTC)
	apns := NewAPNsRelayClient(relaySrv.URL, store)
	apns.nowFunc = func() time.Time { return curTime }
	disp := NewLiveActivityDispatcher(apns, true)
	disp.SetStartDelay(0)
	disp.nowFunc = func() time.Time { return curTime }

	details := &proxy.TrajectoryDetails{
		CascadeID:  "casc-storm",
		Title:      "Storm Guard",
		Status:     "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps: 2,
	}

	// First attempt hits 429
	disp.SyncFromDetails(context.Background(), details)
	mu.Lock()
	if hits != 1 {
		mu.Unlock()
		t.Fatalf("expected 1 hit on initial 429, got %d", hits)
	}
	mu.Unlock()

	// 50 rapid 100ms summary wakeups (5 seconds total) MUST produce 0 network calls!
	for i := 0; i < 50; i++ {
		curTime = curTime.Add(100 * time.Millisecond)
		details.TotalSteps = 2 + i
		disp.SyncFromDetails(context.Background(), details)
	}
	mu.Lock()
	if hits != 1 {
		mu.Unlock()
		t.Fatalf("expected 0 retries during 15s backoff window, got %d total hits", hits)
	}
	mu.Unlock()

	// Advance past 15s backoff and simulate BadEnvironmentKeyInToken -> must auto-clear bad token!
	curTime = curTime.Add(16 * time.Second)
	mu.Lock()
	respCode = http.StatusBadRequest
	reason = "BadEnvironmentKeyInToken"
	mu.Unlock()
	disp.SyncFromDetails(context.Background(), details)

	if store.HasLiveActivityTargets() {
		t.Fatalf("expected mismatched BadEnvironmentKeyInToken push-to-start token to be cleared automatically")
	}
}

func TestLiveActivityDispatcher_SuppressesRoutinePushWhileDeviceStreaming(t *testing.T) {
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
	tok1 := sampleHexToken("1111")
	tok2 := sampleHexToken("2222")
	_ = store.UpsertLiveActivityToken("dev-fg", "ios", "casc-stream", tok1, "production")
	_ = store.UpsertLiveActivityToken("dev-bg", "ios", "casc-stream", tok2, "production")

	apns := NewAPNsRelayClient(relaySrv.URL, store)
	disp := NewLiveActivityDispatcher(apns, true)
	curTime := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	disp.nowFunc = func() time.Time { return curTime }

	streaming := map[string]bool{"dev-fg": true}
	disp.SetActiveStreamChecker(func(deviceID, cascadeID string) bool {
		return cascadeID == "casc-stream" && streaming[deviceID]
	})

	details := &proxy.TrajectoryDetails{
		CascadeID:  "casc-stream",
		Title:      "Stream Dedup",
		Status:     "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps: 1,
	}

	// 1. Initial critical transition (!exists) notifies both devices once.
	disp.SyncFromDetails(context.Background(), details)
	mu.Lock()
	if len(requests) != 2 {
		mu.Unlock()
		t.Fatalf("expected 2 initial pushes, got %d", len(requests))
	}
	mu.Unlock()

	// 2. Routine progress update after 65s: dev-fg is actively streaming -> skipped; dev-bg still receives it!
	curTime = curTime.Add(65 * time.Second)
	details.TotalSteps = 4
	disp.SyncFromDetails(context.Background(), details)
	mu.Lock()
	if len(requests) != 3 {
		mu.Unlock()
		t.Fatalf("expected only background device to receive routine update (total 3), got %d", len(requests))
	}
	if requests[2].PushToken != tok2 || requests[2].Priority != 5 {
		mu.Unlock()
		t.Fatalf("expected routine push only for dev-bg (%s), got %+v", tok2, requests[2])
	}
	mu.Unlock()

	// 2b. Routine status flip RUNNING <-> TASK_RUNNING within 60s MUST NOT bypass throttle or active-stream suppression!
	curTime = curTime.Add(10 * time.Second)
	details.Status = "CASCADE_RUN_STATUS_IDLE"
	details.RunningTasks = []proxy.RunningTaskItem{{ID: "cmd-1", ToolSummary: "go test ./..."}}
	disp.SyncFromDetails(context.Background(), details) // RUNNING -> TASK_RUNNING (routine, within 60s -> suppressed for both)
	curTime = curTime.Add(10 * time.Second)
	details.Status = "CASCADE_RUN_STATUS_RUNNING"
	details.RunningTasks = nil
	disp.SyncFromDetails(context.Background(), details) // TASK_RUNNING -> RUNNING (routine, within 60s -> suppressed for both)
	mu.Lock()
	if len(requests) != 3 {
		mu.Unlock()
		t.Fatalf("expected RUNNING <-> TASK_RUNNING flips within 60s to stay throttled (total 3), got %d", len(requests))
	}
	mu.Unlock()

	// 3. Critical transition (WAITING_APPROVAL) MUST bypass active-stream suppression for both devices.
	curTime = curTime.Add(5 * time.Second)
	details.PendingInteraction = &proxy.PendingInteraction{Type: "run_command", StepIndex: 4, Target: "go test"}
	disp.SyncFromDetails(context.Background(), details)
	mu.Lock()
	if len(requests) != 5 {
		mu.Unlock()
		t.Fatalf("expected critical WAITING_APPROVAL to notify both devices (total 5), got %d", len(requests))
	}
	mu.Unlock()

	// 4. Return to RUNNING, suppress routine push while dev-fg stays streaming, then disconnect dev-fg
	// and verify the very next routine tick syncs the missed step to dev-fg.
	curTime = curTime.Add(5 * time.Second)
	details.PendingInteraction = nil
	details.TotalSteps = 5
	disp.SyncFromDetails(context.Background(), details) // critical transition (WAITING_APPROVAL -> RUNNING): +2 => 7

	curTime = curTime.Add(65 * time.Second)
	details.TotalSteps = 8
	disp.SyncFromDetails(context.Background(), details) // routine: dev-fg skipped, dev-bg gets step 8: +1 => 8

	streaming["dev-fg"] = false
	curTime = curTime.Add(65 * time.Second)
	disp.SyncFromDetails(context.Background(), details) // dev-fg disconnected: hash mismatch triggers sync for dev-fg, dev-bg unchanged -> +1 => 9

	mu.Lock()
	defer mu.Unlock()
	if len(requests) != 9 {
		t.Fatalf("expected 9 total pushes after dev-fg disconnect resync, got %d", len(requests))
	}
	if requests[8].PushToken != tok1 || requests[8].ContentState.StepCount != 8 {
		t.Fatalf("expected dev-fg resync at step 8, got %+v", requests[8])
	}
}

func TestLiveActivityDispatcher_NonRateLimit4xxUsesExtendedBackoff(t *testing.T) {
	var (
		mu   sync.Mutex
		hits int
	)
	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(APNsRelayResponse{
			OK:     false,
			Status: http.StatusBadRequest,
			Reason: "PayloadTooLarge",
		})
	}))
	defer relaySrv.Close()

	store, _ := NewPushDeviceStore("")
	_ = store.UpsertLiveActivityToken("dev-400", "ios", "casc-400", sampleHexToken("9999"), "production")

	curTime := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	apns := NewAPNsRelayClient(relaySrv.URL, store)
	apns.nowFunc = func() time.Time { return curTime }
	disp := NewLiveActivityDispatcher(apns, true)
	disp.SetStartDelay(0)
	disp.nowFunc = func() time.Time { return curTime }

	details := &proxy.TrajectoryDetails{
		CascadeID:  "casc-400",
		Title:      "4xx Guard",
		Status:     "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps: 2,
	}

	// First attempt returns 400 PayloadTooLarge (non-unregistered 4xx) -> 2m backoff.
	disp.SyncFromDetails(context.Background(), details)
	mu.Lock()
	if hits != 1 {
		mu.Unlock()
		t.Fatalf("expected 1 initial attempt, got %d", hits)
	}
	mu.Unlock()

	// Advancing 90s (past old 15s backoff, under 2m client-error backoff) MUST NOT retry.
	curTime = curTime.Add(90 * time.Second)
	details.TotalSteps = 3
	disp.SyncFromDetails(context.Background(), details)
	mu.Lock()
	if hits != 1 {
		mu.Unlock()
		t.Fatalf("expected 0 retries within 2m 4xx backoff, got %d", hits)
	}
	mu.Unlock()

	// Advancing past 2m allows retry.
	curTime = curTime.Add(35 * time.Second)
	details.TotalSteps = 4
	disp.SyncFromDetails(context.Background(), details)
	mu.Lock()
	if hits != 2 {
		mu.Unlock()
		t.Fatalf("expected retry after 2m 4xx backoff, got %d", hits)
	}
	mu.Unlock()
}

func TestAPNsRelayClient_Routine429DoesNotBlockCriticalOrBackground(t *testing.T) {
	var (
		mu             sync.Mutex
		paths          []string
		laRequests     []APNsLiveActivityRequest
		failRoutine429 = true
	)

	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		shouldFail := failRoutine429
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/push/live-activity" {
			var req APNsLiveActivityRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			mu.Lock()
			laRequests = append(laRequests, req)
			mu.Unlock()
			if shouldFail && req.Event == "update" && req.Priority == 5 {
				w.Header().Set("Retry-After", "15")
				w.WriteHeader(http.StatusTooManyRequests)
				_ = json.NewEncoder(w).Encode(APNsRelayResponse{
					OK:         false,
					Status:     429,
					Reason:     "RelayRateLimited",
					Source:     "relay",
					RetryAfter: 15,
				})
				return
			}
		}
		_ = json.NewEncoder(w).Encode(APNsRelayResponse{OK: true, Status: 200})
	}))
	defer relaySrv.Close()

	store, _ := NewPushDeviceStore("")
	_ = store.UpsertAlertToken("dev-iso", "ios", sampleHexToken("1234"), "production", nil, nil)
	_ = store.UpsertLiveActivityToken("dev-iso", "ios", "casc-iso", sampleHexToken("5678"), "production")

	curTime := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	apns := NewAPNsRelayClient(relaySrv.URL, store)
	apns.nowFunc = func() time.Time { return curTime }

	target := APNsLiveActivityTarget{
		DeviceID:  "dev-iso",
		CascadeID: "casc-iso",
		Token:     sampleHexToken("5678"),
		Env:       "production",
	}

	// 1. Routine p=5 hits relay 429 -> marks ONLY routine backoff
	err := apns.SendLiveActivity(context.Background(), target, APNsLiveActivityRequest{
		Event:      "update",
		Priority:   5,
		CollapseID: "la-casc-iso",
	})
	if err == nil {
		t.Fatalf("expected error on routine 429")
	}

	// 2. Second routine p=5 within 15s is locally skipped without hitting server
	err = apns.SendLiveActivity(context.Background(), target, APNsLiveActivityRequest{
		Event:    "update",
		Priority: 5,
	})
	if err == nil || !strings.Contains(err.Error(), "routine rate-limited") {
		t.Fatalf("expected local routine rate-limit backoff error, got: %v", err)
	}

	// 3. Critical p=10 Live Activity, /v1/push/alert, /v1/push/background, and end MUST ALL still pass!
	if err := apns.SendLiveActivity(context.Background(), target, APNsLiveActivityRequest{
		Event:      "update",
		Priority:   10,
		CollapseID: "la-casc-iso",
	}); err != nil {
		t.Fatalf("critical Live Activity update must NOT be blocked by routine 429: %v", err)
	}
	if err := apns.Send(context.Background(), PushPayload{
		Title:     "Approval",
		Body:      "Run command",
		Level:     "timeSensitive",
		CascadeID: "casc-iso",
	}); err != nil {
		t.Fatalf("alert push must NOT be blocked by routine 429: %v", err)
	}
	if err := apns.Send(context.Background(), PushPayload{
		Silent:    true,
		Action:    "dismiss_approval",
		Category:  "dismiss_approval",
		CascadeID: "casc-iso",
	}); err != nil {
		t.Fatalf("silent background push must NOT be blocked by routine 429: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	// Expect 4 server calls: 1 routine (429), 1 critical LA (200), 1 alert (200), 1 background (200)
	if len(paths) != 4 {
		t.Fatalf("expected 4 server calls (2nd routine skipped, critical/alert/bg allowed), got %d: %v", len(paths), paths)
	}
	if laRequests[0].CollapseID != "la-casc-iso" || laRequests[1].CollapseID != "la-casc-iso" {
		t.Fatalf("expected collapse_id la-casc-iso on updates, got %+v", laRequests)
	}
}

func TestAPNsRelayClient_UpstreamAPNs429HonorsExtendedRetryAfter(t *testing.T) {
	var (
		mu   sync.Mutex
		hits int
	)
	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits++
		h := hits
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if h == 1 {
			w.Header().Set("Retry-After", "60")
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(APNsRelayResponse{
				OK:         false,
				Status:     429,
				Reason:     "TooManyRequests",
				Source:     "apns",
				RetryAfter: 60,
			})
			return
		}
		_ = json.NewEncoder(w).Encode(APNsRelayResponse{OK: true, Status: 200})
	}))
	defer relaySrv.Close()

	store, _ := NewPushDeviceStore("")
	_ = store.UpsertLiveActivityToken("dev-apns429", "ios", "casc-a429", sampleHexToken("abcd"), "production")

	curTime := time.Date(2026, 12, 3, 11, 0, 0, 0, time.UTC)
	apns := NewAPNsRelayClient(relaySrv.URL, store)
	apns.nowFunc = func() time.Time { return curTime }

	target := APNsLiveActivityTarget{
		DeviceID:  "dev-apns429",
		CascadeID: "casc-a429",
		Token:     sampleHexToken("abcd"),
		Env:       "production",
	}

	// First call triggers Apple-side 429 with 60s Retry-After -> escalates critical backoff to 60s
	if err := apns.SendLiveActivity(context.Background(), target, APNsLiveActivityRequest{Event: "update", Priority: 5}); err == nil {
		t.Fatalf("expected error on upstream apns 429")
	}

	// At +20s (past legacy 15s, inside 60s Apple backoff), critical update still backs off
	curTime = curTime.Add(20 * time.Second)
	if err := apns.SendLiveActivity(context.Background(), target, APNsLiveActivityRequest{Event: "update", Priority: 10}); err == nil {
		t.Fatalf("expected critical update to respect 60s upstream APNs Retry-After at +20s")
	}
	mu.Lock()
	if hits != 1 {
		mu.Unlock()
		t.Fatalf("expected 1 total hit during 60s APNs backoff, got %d", hits)
	}
	mu.Unlock()

	// At +61s, retry succeeds
	curTime = curTime.Add(41 * time.Second)
	if err := apns.SendLiveActivity(context.Background(), target, APNsLiveActivityRequest{Event: "update", Priority: 10}); err != nil {
		t.Fatalf("expected retry after 60s APNs backoff to succeed, got: %v", err)
	}
	mu.Lock()
	if hits != 2 {
		mu.Unlock()
		t.Fatalf("expected 2 total hits after backoff elapsed, got %d", hits)
	}
	mu.Unlock()
}

