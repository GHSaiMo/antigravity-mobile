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
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
)

func TestEmitLiveEnd_SilentFCMRelayPayloadDedupAndChannelIsolation(t *testing.T) {
	var (
		mu       sync.Mutex
		fcmReqs  []FCMRelayRequest
		apnsHits int32
		hookHits int32
	)

	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/push/fcm":
			var req FCMRelayRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			mu.Lock()
			fcmReqs = append(fcmReqs, req)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true,"status":200,"message_id":"msg-1"}`))
		case "/v1/push/background", "/v1/push/alert", "/v1/push/live-activity":
			atomic.AddInt32(&apnsHits, 1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true,"status":200}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer relaySrv.Close()

	webhookSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hookHits, 1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"code":200,"message":"success"}`))
	}))
	defer webhookSrv.Close()

	store, err := NewPushDeviceStore(filepath.Join(t.TempDir(), "push_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	// Register an iOS alert device (no active Live Activity token for this cascade)
	// and an Android device.
	if err := store.UpsertAlertToken("dev-ios-1", "ios", sampleHexToken("abcd"), "production", nil, nil); err != nil {
		t.Fatalf("UpsertAlertToken: %v", err)
	}

	n := NewNotifier(config.NotificationConfig{
		Enabled:     true,
		FCMEnabled:  true,
		FCMRelayURL: relaySrv.URL,
	})
	n.SetGatewayIdentity("gw_win_1", "Windows-PC")
	n.AttachPushStore(store)
	n.AttachAPNsClient(NewAPNsRelayClient(relaySrv.URL, store), false)

	whStore, err := NewWebhookChannelStore(filepath.Join(t.TempDir(), "webhooks.json"))
	if err != nil {
		t.Fatalf("NewWebhookChannelStore: %v", err)
	}
	whDisp := NewWebhookDispatcher(whStore, WebhookDispatcherOptions{})
	barkEnabled := true
	if _, err := whStore.Create(PushChannelInput{
		Type:    PushChannelTypeBark,
		Name:    "Bark",
		Enabled: &barkEnabled,
		URL:     webhookSrv.URL + "/barkkey123",
	}); err != nil {
		t.Fatalf("create bark channel: %v", err)
	}
	n.AttachWebhookDispatcher(whDisp)

	if err := n.UpsertFCMDevice("dev-and-1", "fcm_tok_android_1234567890", "zh", nil, nil, ""); err != nil {
		t.Fatalf("UpsertFCMDevice: %v", err)
	}
	liveOn := true
	if err := n.UpdateFCMLiveActivitiesPreference("dev-and-1", &liveOn); err != nil {
		t.Fatalf("UpdateFCMLiveActivitiesPreference: %v", err)
	}
	// Legacy Android <= v1.3.9 device registered without live_activities_enabled capability must NOT receive
	// silent end_live_activity pushes (would render blank fallback banners on old clients).
	if err := n.UpsertFCMDevice("dev-and-legacy-139", "fcm_tok_android_legacy_139", "zh", nil, nil, ""); err != nil {
		t.Fatalf("UpsertFCMDevice(legacy): %v", err)
	}

	// 1. EmitLiveEnd sends silent high-priority data-only FCM live-end push with bounded TTL & collapse key.
	n.EmitLiveEnd(context.Background(), "cas-live-1", "Build Feature", "COMPLETED", 7)

	// 2. Duplicate call with same (cascadeId, state, totalSteps) within cooldown is deduplicated.
	n.EmitLiveEnd(context.Background(), "cas-live-1", "Build Feature", "COMPLETED", 7)

	// 3. Subsequent terminal transition on a later turn (or different state) is sent cleanly.
	n.EmitLiveEnd(context.Background(), "cas-live-1", "Build Feature", "CANCELLED", 8)

	// 4. Remote Control cascadeId with '~' sanitizes collapse_key cleanly.
	n.EmitLiveEnd(context.Background(), "rc~inst-win~51a44af8-e7dd-417a-a261-3e53c37c7219", "RC Task", "FAILED", 3)

	mu.Lock()
	got := append([]FCMRelayRequest(nil), fcmReqs...)
	mu.Unlock()

	if len(got) != 3 {
		t.Fatalf("expected 3 silent FCM live-end requests (1 deduped), got %d: %+v", len(got), got)
	}
	if atomic.LoadInt32(&apnsHits) != 0 {
		t.Fatalf("expected 0 APNs hits for Android silent live-end, got %d", apnsHits)
	}
	if atomic.LoadInt32(&hookHits) != 0 {
		t.Fatalf("expected 0 webhook hits for Android silent live-end, got %d", hookHits)
	}

	first := got[0]
	if !first.Silent || first.Priority != "high" || first.TTLSec != 300 {
		t.Fatalf("unexpected relay envelope: %+v", first)
	}
	if first.CollapseKey != "liveend-cas-live-1" {
		t.Errorf("expected collapse_key liveend-cas-live-1, got %q", first.CollapseKey)
	}
	if first.Data["action"] != ActionEndLiveActivity ||
		first.Data["category"] != CategoryLiveActivityEnd ||
		first.Data["cascadeId"] != "cas-live-1" ||
		first.Data["state"] != "COMPLETED" ||
		first.Data["gatewayId"] != "gw_win_1" ||
		first.Data["silent"] != "true" ||
		first.Data["url"] != "antigravity://cascade/cas-live-1?gw=gw_win_1" {
		t.Errorf("unexpected silent live-end data map: %+v", first.Data)
	}

	if got[1].Data["state"] != "CANCELLED" {
		t.Errorf("expected second push state=CANCELLED, got %+v", got[1].Data)
	}

	rcReq := got[2]
	if rcReq.Data["state"] != "FAILED" {
		t.Errorf("expected third push state=FAILED, got %+v", rcReq.Data)
	}
	if strings.Contains(rcReq.CollapseKey, "~") || len(rcReq.CollapseKey) > 64 || !strings.HasPrefix(rcReq.CollapseKey, "liveend-") {
		t.Errorf("expected sanitized collapse_key <=64 chars without '~', got %q", rcReq.CollapseKey)
	}
}

func TestEmitLiveEnd_BypassesDesktopActiveMuteAndRespectsLiveActivitiesToggle(t *testing.T) {
	t.Setenv("MGY_DESKTOP_ACTIVE_MUTE", "")
	t.Setenv("MGY_DESKTOP_IDLE_SECONDS", "")

	var (
		mu      sync.Mutex
		fcmReqs []FCMRelayRequest
	)
	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/push/fcm" {
			http.NotFound(w, r)
			return
		}
		var req FCMRelayRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		fcmReqs = append(fcmReqs, req)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"status":200}`))
	}))
	defer relaySrv.Close()

	store, err := NewPushDeviceStore(filepath.Join(t.TempDir(), "push_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	n := NewNotifier(config.NotificationConfig{
		Enabled:     true,
		FCMEnabled:  true,
		FCMRelayURL: relaySrv.URL,
	})
	n.SetAlertPreferencesStore(NewAlertPreferencesStore(filepath.Join(t.TempDir(), "prefs.json")))
	n.SetGatewayIdentity("gw_desktop_win", "WinPC")
	n.AttachPushStore(store)

	// Device A: loud push notifications disabled, but Live Updates enabled -> MUST receive silent live-end.
	notifOff := false
	liveOn := true
	if err := n.UpsertFCMDevice("and-live-only", "fcm_tok_live_only_1234567890", "zh", &notifOff, nil, ""); err != nil {
		t.Fatalf("UpsertFCMDevice(A): %v", err)
	}
	if err := n.UpdateFCMLiveActivitiesPreference("and-live-only", &liveOn); err != nil {
		t.Fatalf("UpdateFCMLiveActivitiesPreference(A): %v", err)
	}

	// Device B: loud push notifications enabled, but Live Updates disabled -> must NOT receive silent live-end.
	notifOn := true
	liveOff := false
	if err := n.UpsertFCMDevice("and-alerts-only", "fcm_tok_alerts_only_1234567890", "en", &notifOn, nil, ""); err != nil {
		t.Fatalf("UpsertFCMDevice(B): %v", err)
	}
	if err := n.UpdateFCMLiveActivitiesPreference("and-alerts-only", &liveOff); err != nil {
		t.Fatalf("UpdateFCMLiveActivitiesPreference(B): %v", err)
	}

	// Enable DesktopActiveMute with desktop unlocked and actively used (idle 2s < 60s).
	n.SetDesktopPresenceDetector(NewDesktopPresenceDetectorWithProbe(func() DesktopPresenceSnapshot {
		return DesktopPresenceSnapshot{Supported: true, ScreenLocked: false, IdleDuration: 2 * time.Second}
	}))
	muteDesktop := true
	idleSec := 60
	if _, err := n.UpdateAlertPreferences(AlertPreferencesPatch{
		DesktopActiveMute:  &muteDesktop,
		DesktopIdleSeconds: &idleSec,
	}); err != nil {
		t.Fatalf("UpdateAlertPreferences: %v", err)
	}

	// Loud completion alert is suppressed while desktop is active.
	if err := n.NotifyCompleted("cas-desktop-active", "Active Task", 5); err != nil {
		t.Fatalf("NotifyCompleted: %v", err)
	}
	mu.Lock()
	afterAlert := len(fcmReqs)
	mu.Unlock()
	if afterAlert != 0 {
		t.Fatalf("expected loud completion alert suppressed under DesktopActiveMute, got %d", afterAlert)
	}

	// Silent live-end MUST bypass DesktopActiveMute and target ONLY devices with LiveActivitiesEnabled=true.
	n.EmitLiveEnd(context.Background(), "cas-desktop-active", "Active Task", "COMPLETED", 5)

	mu.Lock()
	got := append([]FCMRelayRequest(nil), fcmReqs...)
	mu.Unlock()
	if len(got) != 1 {
		t.Fatalf("expected exactly 1 silent FCM live-end push, got %d: %+v", len(got), got)
	}
	if got[0].DeviceToken != "fcm_tok_live_only_1234567890" {
		t.Errorf("expected delivery only to and-live-only, got token %q", got[0].DeviceToken)
	}
	if !got[0].Silent || got[0].Data["action"] != ActionEndLiveActivity || got[0].Data["state"] != "COMPLETED" {
		t.Errorf("unexpected silent live-end payload: %+v", got[0])
	}
}

func TestWatcher_DispatchesSilentFCMLiveEndUnderDesktopActiveMuteAndCancellation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MGY_DESKTOP_ACTIVE_MUTE", "")
	t.Setenv("MGY_DESKTOP_IDLE_SECONDS", "")

	var (
		mu          sync.Mutex
		curStatus   = "CASCADE_RUN_STATUS_IDLE"
		curSteps    = 1
		curStepsRaw = `{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE"}`
		fcmReqs     []FCMRelayRequest
	)

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		st := curStatus
		steps := curSteps
		stepsBody := curStepsRaw
		mu.Unlock()

		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			_, _ = w.Write([]byte(`{
				"trajectorySummaries": {
					"cas_and_live_1": {
						"summary": "Android Fluid Cloud Sync",
						"status": "` + st + `",
						"stepCount": ` + jsonNumber(steps) + `,
						"lastModifiedTime": "2026-12-24T02:00:00Z"
					}
				}
			}`))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
			_, _ = w.Write([]byte(`{
				"status": "` + st + `",
				"trajectory": {
					"trajectoryId": "cas_and_live_1",
					"cascadeId": "cas_and_live_1",
					"steps": [` + stepsBody + `]
				}
			}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer mockUpstream.Close()

	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/push/fcm" {
			http.NotFound(w, r)
			return
		}
		var req FCMRelayRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		fcmReqs = append(fcmReqs, req)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"status":200}`))
	}))
	defer relaySrv.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
	p.SetTestUpstream(port, "test-token")

	store, err := NewPushDeviceStore(filepath.Join(t.TempDir(), "push_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	notif := NewNotifier(config.NotificationConfig{
		Enabled:     true,
		FCMEnabled:  true,
		FCMRelayURL: relaySrv.URL,
	})
	notif.SetAlertPreferencesStore(NewAlertPreferencesStore(filepath.Join(t.TempDir(), "prefs.json")))
	notif.SetGatewayIdentity("gw_win_watcher", "WinPC")
	notif.AttachPushStore(store)
	if err := notif.UpsertFCMDevice("dev-oppo", "fcm_tok_coloros_1234567890", "zh", nil, nil, ""); err != nil {
		t.Fatalf("UpsertFCMDevice: %v", err)
	}
	liveOn := true
	if err := notif.UpdateFCMLiveActivitiesPreference("dev-oppo", &liveOn); err != nil {
		t.Fatalf("UpdateFCMLiveActivitiesPreference: %v", err)
	}

	// Verify Android-only setup does NOT trigger routine iOS Live Activity updates, yet DOES enable live-end.
	if notif.HasLiveActivityTargets() {
		t.Fatalf("expected HasLiveActivityTargets=false when only Android FCM is paired")
	}
	if !notif.HasLiveEndTargets() {
		t.Fatalf("expected HasLiveEndTargets=true when Android FCM device with Live Updates is paired")
	}

	// Active desktop mutes visible completion banners.
	notif.SetDesktopPresenceDetector(NewDesktopPresenceDetectorWithProbe(func() DesktopPresenceSnapshot {
		return DesktopPresenceSnapshot{Supported: true, ScreenLocked: false, IdleDuration: 3 * time.Second}
	}))
	muteDesktop := true
	idleSec := 60
	if _, err := notif.UpdateAlertPreferences(AlertPreferencesPatch{
		DesktopActiveMute:  &muteDesktop,
		DesktopIdleSeconds: &idleSec,
	}); err != nil {
		t.Fatalf("UpdateAlertPreferences: %v", err)
	}

	w := NewWatcher(p, notif)
	w.scanOnce() // initial sync

	// Transition 1: IDLE -> RUNNING -> COMPLETED (while desktop active mutes antigravity_complete)
	mu.Lock()
	curStatus = "CASCADE_RUN_STATUS_RUNNING"
	curSteps = 2
	curStepsRaw = `{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE"},{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_RUNNING","plannerResponse":{"response":"Working"}}`
	mu.Unlock()
	proxy.ClearTrajectoryCache("cas_and_live_1")
	w.scanOnce()

	mu.Lock()
	curStatus = "CASCADE_RUN_STATUS_IDLE"
	curSteps = 3
	curStepsRaw = `{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE"},{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"Done"}}`
	mu.Unlock()
	proxy.ClearTrajectoryCache("cas_and_live_1")
	w.scanOnce()

	mu.Lock()
	snap1 := append([]FCMRelayRequest(nil), fcmReqs...)
	mu.Unlock()
	if len(snap1) != 1 {
		t.Fatalf("expected 1 silent live-end push (with loud completion suppressed by DesktopActiveMute), got %d: %+v", len(snap1), snap1)
	}
	if !snap1[0].Silent || snap1[0].Data["action"] != ActionEndLiveActivity || snap1[0].Data["state"] != "COMPLETED" || snap1[0].Data["gatewayId"] != "gw_win_watcher" {
		t.Fatalf("unexpected silent live-end after COMPLETED: %+v", snap1[0])
	}

	// Transition 2: IDLE -> RUNNING -> CANCELLED (never produces a loud completion alert, must still emit silent live-end)
	mu.Lock()
	curStatus = "CASCADE_RUN_STATUS_RUNNING"
	curSteps = 4
	curStepsRaw = `{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE"},{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_RUNNING","plannerResponse":{"response":"Turn 2"}}`
	mu.Unlock()
	proxy.ClearTrajectoryCache("cas_and_live_1")
	w.scanOnce()

	mu.Lock()
	curStatus = "CASCADE_RUN_STATUS_CANCELED"
	curSteps = 4
	curStepsRaw = `{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE"},{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_CANCELED","plannerResponse":{"response":"Stopped"}}`
	mu.Unlock()
	proxy.ClearTrajectoryCache("cas_and_live_1")
	w.scanOnce()

	mu.Lock()
	snap2 := append([]FCMRelayRequest(nil), fcmReqs...)
	mu.Unlock()
	if len(snap2) != 2 {
		t.Fatalf("expected 2 total silent live-end pushes after CANCELLED, got %d: %+v", len(snap2), snap2)
	}
	if !snap2[1].Silent || snap2[1].Data["action"] != ActionEndLiveActivity || snap2[1].Data["state"] != "CANCELLED" {
		t.Fatalf("unexpected silent live-end after CANCELLED: %+v", snap2[1])
	}
}

func TestFCMClient_SilentLiveEndLegacyDirectMode(t *testing.T) {
	var (
		mu       sync.Mutex
		received []FCMPayload
	)
	fcmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p FCMPayload
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		received = append(received, p)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":1}`))
	}))
	defer fcmSrv.Close()

	n := NewNotifier(config.NotificationConfig{
		Enabled:        true,
		FCMEnabled:     true,
		FCMEndpoint:    fcmSrv.URL,
		FCMServerKey:   "srv-key",
		FCMDeviceToken: "android-legacy-tok",
	})
	n.SetGatewayIdentity("gw_legacy", "LegacyHost")

	n.EmitLiveEnd(context.Background(), "cas-legacy-1", "Legacy Task", "FAILED", 4)

	mu.Lock()
	defer mu.Unlock()
	if len(received) != 1 {
		t.Fatalf("expected 1 legacy FCM payload, got %d", len(received))
	}
	msg := received[0]
	if msg.Notification != nil {
		t.Fatalf("silent live-end legacy FCM push must be data-only, got %+v", msg.Notification)
	}
	if msg.Priority != "high" || msg.TimeToLive != 300 || msg.CollapseKey != "liveend-cas-legacy-1" {
		t.Fatalf("unexpected legacy FCM envelope: %+v", msg)
	}
	if msg.Data["action"] != ActionEndLiveActivity || msg.Data["state"] != "FAILED" || msg.Data["gatewayId"] != "gw_legacy" {
		t.Fatalf("unexpected legacy FCM data: %+v", msg.Data)
	}
}

func TestUpdateFCMLiveActivitiesPreference_ReattachesFCMClientAfterRestartWithAlertsOff(t *testing.T) {
	var (
		mu      sync.Mutex
		fcmReqs []FCMRelayRequest
	)
	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/push/fcm" {
			http.NotFound(w, r)
			return
		}
		var req FCMRelayRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		fcmReqs = append(fcmReqs, req)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"status":200}`))
	}))
	defer relaySrv.Close()

	storePath := filepath.Join(t.TempDir(), "push_devices.json")
	store1, err := NewPushDeviceStore(storePath)
	if err != nil {
		t.Fatalf("NewPushDeviceStore(1): %v", err)
	}
	notifOff := false
	liveOff := false
	if err := store1.UpsertFCMToken("and-restart-1", "fcm_tok_restart_1234567890", "zh", &notifOff); err != nil {
		t.Fatalf("UpsertFCMToken: %v", err)
	}
	if err := store1.UpdateFCMLiveActivitiesPreference("and-restart-1", &liveOff); err != nil {
		t.Fatalf("UpdateFCMLiveActivitiesPreference(off): %v", err)
	}

	// Simulate gateway restart: both alerts and live updates are off, so AttachPushStore attaches NO FCMClient.
	store2, err := NewPushDeviceStore(storePath)
	if err != nil {
		t.Fatalf("NewPushDeviceStore(2): %v", err)
	}
	n := NewNotifier(config.NotificationConfig{
		Enabled:     false,
		FCMEnabled:  false,
		FCMRelayURL: relaySrv.URL,
	})
	n.SetGatewayIdentity("gw_restart", "WinPC")
	n.AttachPushStore(store2)
	if n.HasLiveEndTargets() {
		t.Fatalf("expected HasLiveEndTargets=false while both alerts and live updates are disabled")
	}

	// User toggles Live Updates ON via preferences (empty token, notifications still false).
	if err := n.UpsertFCMDeviceWithSounds("and-restart-1", "", "zh", &notifOff, nil, "", "", "", ""); err != nil {
		t.Fatalf("UpsertFCMDeviceWithSounds: %v", err)
	}
	liveOn := true
	if err := n.UpdateFCMLiveActivitiesPreference("and-restart-1", &liveOn); err != nil {
		t.Fatalf("UpdateFCMLiveActivitiesPreference(on): %v", err)
	}

	if n.IsEnabled() {
		t.Fatalf("expected loud Notifier.IsEnabled() to remain false when notifications_enabled=false")
	}
	if !n.HasLiveEndTargets() {
		t.Fatalf("expected HasLiveEndTargets=true after re-enabling Live Updates without gateway restart")
	}

	n.EmitLiveEnd(context.Background(), "cas-restart-1", "Restart Task", "COMPLETED", 2)

	mu.Lock()
	got := append([]FCMRelayRequest(nil), fcmReqs...)
	mu.Unlock()
	if len(got) != 1 || !got[0].Silent || got[0].DeviceToken != "fcm_tok_restart_1234567890" {
		t.Fatalf("expected 1 silent live-end push after re-enabling Live Updates, got %+v", got)
	}
}

func TestEmitLiveEnd_DedupsPerDeviceWithin5sAfterTerminalLoudFCMAndFallsBackOnError(t *testing.T) {
	var (
		mu       sync.Mutex
		fcmReqs  []FCMRelayRequest
		failLoud atomic.Bool
	)
	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/push/fcm" {
			http.NotFound(w, r)
			return
		}
		var req FCMRelayRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if !req.Silent && failLoud.Load() {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"ok":false,"status":502,"error":"upstream unavailable"}`))
			return
		}
		mu.Lock()
		fcmReqs = append(fcmReqs, req)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"status":200,"message_id":"msg-ok"}`))
	}))
	defer relaySrv.Close()

	store, err := NewPushDeviceStore(filepath.Join(t.TempDir(), "push_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	n := NewNotifier(config.NotificationConfig{
		Enabled:     true,
		FCMEnabled:  true,
		FCMRelayURL: relaySrv.URL,
	})
	n.SetGatewayIdentity("gw_dedup", "WinPC")
	n.AttachPushStore(store)

	notifOn := true
	notifOff := false
	liveOn := true
	// Device A: loud push ON + live updates ON
	if err := n.UpsertFCMDevice("and-both", "fcm_tok_both_1234567890", "zh", &notifOn, nil, ""); err != nil {
		t.Fatalf("UpsertFCMDevice(A): %v", err)
	}
	if err := n.UpdateFCMLiveActivitiesPreference("and-both", &liveOn); err != nil {
		t.Fatalf("UpdateFCMLiveActivitiesPreference(A): %v", err)
	}
	// Device B: loud push OFF + live updates ON
	if err := n.UpsertFCMDevice("and-live-only", "fcm_tok_liveonly_1234567890", "zh", &notifOff, nil, ""); err != nil {
		t.Fatalf("UpsertFCMDevice(B): %v", err)
	}
	if err := n.UpdateFCMLiveActivitiesPreference("and-live-only", &liveOn); err != nil {
		t.Fatalf("UpdateFCMLiveActivitiesPreference(B): %v", err)
	}

	// 1. Loud completion succeeds for Device A -> EmitLiveEnd skips Device A and sends silent live-end ONLY to Device B.
	if err := n.NotifyCompleted("cas-dedup-1", "Task 1", 5); err != nil {
		t.Fatalf("NotifyCompleted: %v", err)
	}
	n.EmitLiveEnd(context.Background(), "cas-dedup-1", "Task 1", "COMPLETED", 5)

	mu.Lock()
	snap1 := append([]FCMRelayRequest(nil), fcmReqs...)
	fcmReqs = nil
	mu.Unlock()
	if len(snap1) != 2 {
		t.Fatalf("expected 2 FCM requests total (1 loud to A + 1 silent to B), got %d: %+v", len(snap1), snap1)
	}
	if snap1[0].Silent || snap1[0].DeviceToken != "fcm_tok_both_1234567890" {
		t.Fatalf("expected first request to be loud completion to Device A, got %+v", snap1[0])
	}
	if !snap1[1].Silent || snap1[1].DeviceToken != "fcm_tok_liveonly_1234567890" {
		t.Fatalf("expected second request to be silent live-end ONLY to Device B, got %+v", snap1[1])
	}

	// 2. Subsequent CANCELLED on a new turn within 5s must NOT be suppressed for Device A.
	n.EmitLiveEnd(context.Background(), "cas-dedup-1", "Task 1", "CANCELLED", 6)
	mu.Lock()
	snap2 := append([]FCMRelayRequest(nil), fcmReqs...)
	fcmReqs = nil
	mu.Unlock()
	if len(snap2) != 2 {
		t.Fatalf("expected CANCELLED silent live-end delivered to both A and B, got %d: %+v", len(snap2), snap2)
	}

	// 3. When loud completion FAILS for Device A, EmitLiveEnd must fall back and deliver silent live-end to Device A as well.
	failLoud.Store(true)
	_ = n.NotifyCompleted("cas-dedup-2", "Task 2", 9)
	failLoud.Store(false)
	n.EmitLiveEnd(context.Background(), "cas-dedup-2", "Task 2", "COMPLETED", 9)

	mu.Lock()
	snap3 := append([]FCMRelayRequest(nil), fcmReqs...)
	mu.Unlock()
	if len(snap3) != 2 {
		t.Fatalf("expected silent live-end fallback for BOTH A and B after loud failure, got %d: %+v", len(snap3), snap3)
	}
	for _, r := range snap3 {
		if !r.Silent || r.Data["action"] != ActionEndLiveActivity {
			t.Fatalf("expected silent live-end fallback, got %+v", r)
		}
	}
}
