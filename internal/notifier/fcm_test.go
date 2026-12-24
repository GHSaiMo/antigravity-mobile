package notifier

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/proxy"
)

func TestFCMClientSend_Success(t *testing.T) {
	var receivedMsg FCMPayload
	var receivedAuth string
	var receivedContentType string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedAuth = r.Header.Get("Authorization")
		receivedContentType = r.Header.Get("Content-Type")
		if err := json.NewDecoder(r.Body).Decode(&receivedMsg); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"multicast_id":100,"success":1,"failure":0,"canonical_ids":0,"results":[{"message_id":"0:123"}]}`))
	}))
	defer server.Close()

	cfg := config.NotificationConfig{
		Enabled:        true,
		FCMEnabled:     true,
		FCMServerKey:   "test_server_key_123",
		FCMDeviceToken: "device_token_abc_xyz",
		FCMEndpoint:    server.URL,
		IconURL:        "https://example.com/icon.png",
	}

	client := NewFCMClient(cfg)
	err := client.Send(context.Background(), PushPayload{
		Title:    "⚠️ Antigravity 需要审批",
		Body:     "【项目】申请执行命令: make run",
		URL:      "antigravity://cascade/cas_123?action=review",
		Level:    "timeSensitive",
		Sound:    "alarm",
		Category: "antigravity_action",
	})

	if err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}

	if receivedAuth != "key=test_server_key_123" {
		t.Errorf("expected Authorization key=test_server_key_123, got %q", receivedAuth)
	}
	if receivedContentType != "application/json; charset=utf-8" {
		t.Errorf("expected Content-Type application/json; charset=utf-8, got %q", receivedContentType)
	}
	if receivedMsg.To != "device_token_abc_xyz" {
		t.Errorf("expected To device_token_abc_xyz, got %q", receivedMsg.To)
	}
	if receivedMsg.Priority != "high" {
		t.Errorf("expected priority high for timeSensitive, got %q", receivedMsg.Priority)
	}
	if receivedMsg.Notification == nil || receivedMsg.Notification.Title != "⚠️ Antigravity 需要审批" {
		t.Errorf("unexpected notification payload: %+v", receivedMsg.Notification)
	}
	if receivedMsg.Data["deeplink"] != "antigravity://cascade/cas_123?action=review" {
		t.Errorf("expected deeplink in data, got %q", receivedMsg.Data["deeplink"])
	}
	if receivedMsg.Data["category"] != "antigravity_action" {
		t.Errorf("expected category antigravity_action, got %q", receivedMsg.Data["category"])
	}
}

func TestFCMClientSend_Retry(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-time FCM retry backoff test in short mode")
	}
	var attempts int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		att := atomic.AddInt32(&attempts, 1)
		if att == 1 {
			http.Error(w, `{"error":"Unavailable"}`, http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"success":1}`))
	}))
	defer server.Close()

	cfg := config.NotificationConfig{
		Enabled:        true,
		FCMEnabled:     true,
		FCMServerKey:   "key",
		FCMDeviceToken: "token",
		FCMEndpoint:    server.URL,
	}

	client := NewFCMClient(cfg)
	err := client.Send(context.Background(), PushPayload{
		Title: "Test",
		Body:  "Retry",
	})

	if err != nil {
		t.Fatalf("expected successful send on retry, got: %v", err)
	}
	if atomic.LoadInt32(&attempts) != 2 {
		t.Errorf("expected 2 attempts, got %d", attempts)
	}
}

func TestFCMClientSend_MissingToken(t *testing.T) {
	cfg := config.NotificationConfig{
		Enabled:      true,
		FCMEnabled:   true,
		FCMServerKey: "key",
	}
	client := NewFCMClient(cfg)
	err := client.Send(context.Background(), PushPayload{Title: "Test"})
	if err == nil {
		t.Errorf("expected error when device token is empty, got nil")
	}
}

func TestNotifier_MultiSender(t *testing.T) {
	var apnsReceived int32
	apnsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&apnsReceived, 1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"ok":true,"status":200}`))
	}))
	defer apnsServer.Close()

	var fcmReceived int32
	fcmServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&fcmReceived, 1)
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"success":1}`))
	}))
	defer fcmServer.Close()

	cfg := config.NotificationConfig{
		Enabled:        true,
		FCMEnabled:     true,
		FCMServerKey:   "fcm_key",
		FCMDeviceToken: "fcm_token",
		FCMEndpoint:    fcmServer.URL,
	}

	n := NewNotifier(cfg)
	store, _ := NewPushDeviceStore("")
	_ = store.UpsertAlertToken("dev-ios-multi", "ios", sampleHexToken("beef"), "production", nil, nil)
	n.AttachAPNsClient(NewAPNsRelayClient(apnsServer.URL, store), true)

	pi := &proxy.PendingInteraction{
		Type:      "permission",
		Action:    "run_command",
		Target:    "ls -la",
		StepIndex: 1,
	}

	err := n.NotifyAction("cas_multi", "Multi Test", pi)
	if err != nil {
		t.Fatalf("NotifyAction failed: %v", err)
	}

	// Give goroutines a brief moment to complete
	time.Sleep(50 * time.Millisecond)

	if atomic.LoadInt32(&apnsReceived) != 1 {
		t.Errorf("expected APNs to receive 1 message, got %d", apnsReceived)
	}
	if atomic.LoadInt32(&fcmReceived) != 1 {
		t.Errorf("expected FCM to receive 1 message, got %d", fcmReceived)
	}
}

func TestNotifier_UpdateFCMDeviceToken(t *testing.T) {
	var fcmCalls int32
	var lastReceivedToken string
	fcmServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&fcmCalls, 1)
		var p FCMPayload
		_ = json.NewDecoder(r.Body).Decode(&p)
		lastReceivedToken = p.To
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"success":1}`))
	}))
	defer fcmServer.Close()

	cfg := config.NotificationConfig{
		Enabled:      true,
		FCMServerKey: "fcm_key",
		FCMEndpoint:  fcmServer.URL,
		// No FCMDeviceToken initially
	}

	n := NewNotifier(cfg)
	// Dynamically register Android FCM token
	n.UpdateFCMDeviceToken("dynamic_token_999")

	if !n.IsEnabled() {
		t.Fatalf("expected Notifier to be enabled after registering token")
	}

	err := n.NotifyCompleted("cas_dynamic", "Dynamic Test", 3)
	if err != nil {
		t.Fatalf("NotifyCompleted failed: %v", err)
	}

	time.Sleep(50 * time.Millisecond)

	if atomic.LoadInt32(&fcmCalls) != 1 {
		t.Errorf("expected 1 FCM call, got %d", fcmCalls)
	}
	if lastReceivedToken != "dynamic_token_999" {
		t.Errorf("expected token dynamic_token_999, got %q", lastReceivedToken)
	}
}

func TestPushClients_RejectNonLoopbackPlainHTTP(t *testing.T) {
	fcm := NewFCMClient(config.NotificationConfig{
		Enabled:        true,
		FCMEnabled:     true,
		FCMServerKey:   "k",
		FCMDeviceToken: "tok",
		FCMEndpoint:    "http://evil.example.com/fcm/send",
	})
	if err := fcm.Send(context.Background(), PushPayload{Title: "T", Body: "B"}); err == nil {
		t.Fatal("expected FCMClient to reject non-loopback http:// endpoint")
	}

	store, _ := NewPushDeviceStore("")
	_ = store.UpsertAlertToken("dev-1", "ios", sampleHexToken("abcd"), "production", nil, nil)
	apns := NewAPNsRelayClient("http://evil.example.com", store)
	if err := apns.Send(context.Background(), PushPayload{Title: "T", Body: "B"}); err == nil {
		t.Fatal("expected APNsRelayClient to reject non-loopback http:// endpoint")
	}
}

func TestFCMClientSend_PriorityForCompletionAndPassive(t *testing.T) {
	var received []FCMPayload
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p FCMPayload
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		received = append(received, p)
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"success":1}`))
	}))
	defer server.Close()

	client := NewFCMClient(config.NotificationConfig{
		Enabled:        true,
		FCMEnabled:     true,
		FCMServerKey:   "key",
		FCMDeviceToken: "tok",
		FCMEndpoint:    server.URL,
	})

	if err := client.Send(context.Background(), PushPayload{
		Title:    "Task Completed",
		Body:     "All checks passed",
		Level:    "active",
		Category: "antigravity_complete",
	}); err != nil {
		t.Fatalf("completion send failed: %v", err)
	}

	if err := client.Send(context.Background(), PushPayload{
		Title:    "Background Digest",
		Body:     "Low priority info",
		Level:    "passive",
		Category: "antigravity_complete",
	}); err != nil {
		t.Fatalf("passive send failed: %v", err)
	}

	if len(received) != 2 {
		t.Fatalf("expected 2 FCM payloads, got %d", len(received))
	}
	if received[0].Priority != "high" {
		t.Errorf("expected high priority for active task completion to bypass Android Doze delay, got %q", received[0].Priority)
	}
	if received[1].Priority != "normal" {
		t.Errorf("expected normal priority for passive notifications, got %q", received[1].Priority)
	}
}

func TestFCMClient_SoundCategoriesAndLegacyFallback(t *testing.T) {
	var (
		mu       sync.Mutex
		received []FCMPayload
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
	defer server.Close()

	storePath := filepath.Join(t.TempDir(), "push_devices.json")
	store, err := NewPushDeviceStore(storePath)
	if err != nil {
		t.Fatalf("NewPushDeviceStore failed: %v", err)
	}

	n := NewNotifier(config.NotificationConfig{
		Enabled:       true,
		FCMEnabled:    true,
		FCMEndpoint:   server.URL,
		SoundAction:   "alarm",
		SoundComplete: "glass",
	})
	n.AttachPushStore(store)

	// Legacy Android client: never sends sound_* fields
	if err := n.UpsertFCMDevice("and-legacy", "tok_legacy", "zh", nil, nil, ""); err != nil {
		t.Fatalf("UpsertFCMDevice(legacy) failed: %v", err)
	}
	// Sound-aware Android client: custom sounds across all 3 categories
	if err := n.UpsertFCMDeviceWithSounds("and-custom", "tok_custom", "en", nil, nil, "", "chime", "electronic", "horn"); err != nil {
		t.Fatalf("UpsertFCMDeviceWithSounds(custom) failed: %v", err)
	}

	// Reload store from disk to verify sound prefs persist across restarts
	reloaded, err := NewPushDeviceStore(storePath)
	if err != nil {
		t.Fatalf("reload NewPushDeviceStore failed: %v", err)
	}
	n2 := NewNotifier(config.NotificationConfig{
		Enabled:       true,
		FCMEnabled:    true,
		FCMEndpoint:   server.URL,
		SoundAction:   "alarm",
		SoundComplete: "glass",
	})
	n2.AttachPushStore(reloaded)

	// Send events covering all 3 sound groups (complete, action, error) + quota critical/non-critical
	if err := n2.NotifyCompleted("cas-c1", "Done Task", 3); err != nil {
		t.Fatalf("NotifyCompleted: %v", err)
	}
	if err := n2.NotifyAction("cas-a1", "Action Task", &proxy.PendingInteraction{
		Type:      "run_command",
		StepIndex: 1,
		Target:    "go test ./...",
	}); err != nil {
		t.Fatalf("NotifyAction: %v", err)
	}
	if err := n2.NotifyAction("cas-a2", "High Risk Task", &proxy.PendingInteraction{
		Type:            "run_command",
		StepIndex:       2,
		Target:          "rm -rf /tmp/foo",
		ApprovalPreview: &proxy.ApprovalPreviewDetails{RiskLevel: "high"},
	}); err != nil {
		t.Fatalf("NotifyAction(high): %v", err)
	}
	if err := n2.NotifyProceed("cas-p1", "Plan Ready", 4); err != nil {
		t.Fatalf("NotifyProceed: %v", err)
	}
	if err := n2.NotifyFailed("cas-e1", "Failed Task", 5); err != nil {
		t.Fatalf("NotifyFailed: %v", err)
	}
	if err := n2.NotifyCockpitAlert("Cockpit Offline", "timeout"); err != nil {
		t.Fatalf("NotifyCockpitAlert: %v", err)
	}
	if err := n2.NotifyStallAlert("cas-s1", "Stalled Task", 12, 6); err != nil {
		t.Fatalf("NotifyStallAlert: %v", err)
	}
	if err := n2.sendToAll(context.Background(), PushPayload{
		Title:    "Cache Miss",
		Body:     "Repeated misses",
		Level:    "timeSensitive",
		Sound:    "alarm",
		Category: "cache_miss_alert",
	}); err != nil {
		t.Fatalf("cache_miss_alert send: %v", err)
	}
	if err := n2.NotifyQuotaAlert("q-crit", "Quota Critical", "5% left", true); err != nil {
		t.Fatalf("NotifyQuotaAlert(critical): %v", err)
	}
	if err := n2.NotifyQuotaAlert("q-warn", "Quota Warn", "20% left", false); err != nil {
		t.Fatalf("NotifyQuotaAlert(warn): %v", err)
	}

	mu.Lock()
	snap := append([]FCMPayload(nil), received...)
	mu.Unlock()

	if len(snap) != 20 {
		t.Fatalf("expected 20 FCM dispatches (10 events x 2 devices), got %d", len(snap))
	}

	byKey := make(map[string]FCMPayload, len(snap))
	for _, p := range snap {
		key := p.To + "|" + p.Data["category"] + "|" + p.Data["level"]
		byKey[key] = p
	}

	type expectation struct {
		cat       string
		level     string
		wantGroup string
		wantSound string
		wantChan  string
	}
	customExpectations := []expectation{
		{"antigravity_complete", "active", "complete", "chime", "antigravity_complete_chime"},
		{"antigravity_action", "timeSensitive", "action", "electronic", "antigravity_action_electronic"},
		{"antigravity_action_high", "timeSensitive", "action", "electronic", "antigravity_action_electronic"},
		{"antigravity_proceed", "timeSensitive", "action", "electronic", "antigravity_action_electronic"},
		{"antigravity_error", "timeSensitive", "error", "horn", "antigravity_error_horn"},
		{"cockpit_alert", "timeSensitive", "error", "horn", "antigravity_error_horn"},
		{"task_stall_alert", "timeSensitive", "error", "horn", "antigravity_error_horn"},
		{"cache_miss_alert", "timeSensitive", "error", "horn", "antigravity_error_horn"},
		{"quota_alert", "timeSensitive", "action", "electronic", "antigravity_action_electronic"},
		{"quota_alert", "active", "complete", "chime", "antigravity_complete_chime"},
	}

	for _, exp := range customExpectations {
		kCustom := "tok_custom|" + exp.cat + "|" + exp.level
		got, ok := byKey[kCustom]
		if !ok {
			t.Fatalf("missing custom payload for %s", kCustom)
		}
		if got.Notification == nil {
			t.Fatalf("%s: expected non-nil Notification", kCustom)
		}
		if got.Notification.ChannelID != exp.wantChan {
			t.Errorf("%s: ChannelID = %q, want %q", kCustom, got.Notification.ChannelID, exp.wantChan)
		}
		if got.Notification.Sound != exp.wantSound {
			t.Errorf("%s: Notification.Sound = %q, want %q", kCustom, got.Notification.Sound, exp.wantSound)
		}
		if got.Data["sound"] != exp.wantSound {
			t.Errorf("%s: data[sound] = %q, want %q", kCustom, got.Data["sound"], exp.wantSound)
		}
		if got.Data["androidChannelId"] != exp.wantChan {
			t.Errorf("%s: data[androidChannelId] = %q, want %q", kCustom, got.Data["androidChannelId"], exp.wantChan)
		}
		if got.Data["soundCategory"] != exp.wantGroup {
			t.Errorf("%s: data[soundCategory] = %q, want %q", kCustom, got.Data["soundCategory"], exp.wantGroup)
		}

		// Legacy device must always preserve antigravity_alerts + default notification sound
		kLegacy := "tok_legacy|" + exp.cat + "|" + exp.level
		gotLeg, ok := byKey[kLegacy]
		if !ok {
			t.Fatalf("missing legacy payload for %s", kLegacy)
		}
		if gotLeg.Notification == nil {
			t.Fatalf("%s: expected non-nil Notification", kLegacy)
		}
		if gotLeg.Notification.ChannelID != "antigravity_alerts" {
			t.Errorf("%s: legacy ChannelID = %q, want antigravity_alerts", kLegacy, gotLeg.Notification.ChannelID)
		}
		if gotLeg.Notification.Sound != "default" {
			t.Errorf("%s: legacy Notification.Sound = %q, want default", kLegacy, gotLeg.Notification.Sound)
		}
		if gotLeg.Data["androidChannelId"] != "antigravity_alerts" {
			t.Errorf("%s: legacy data[androidChannelId] = %q, want antigravity_alerts", kLegacy, gotLeg.Data["androidChannelId"])
		}
		if gotLeg.Data["soundCategory"] != exp.wantGroup {
			t.Errorf("%s: legacy data[soundCategory] = %q, want %q", kLegacy, gotLeg.Data["soundCategory"], exp.wantGroup)
		}
	}
}

func TestFCMClient_DefaultSilenceNoneAndNormalization(t *testing.T) {
	var (
		mu        sync.Mutex
		rawBodies []map[string]any
		decoded   []FCMPayload
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var raw map[string]any
		dec := json.NewDecoder(r.Body)
		if err := dec.Decode(&raw); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		b, _ := json.Marshal(raw)
		var p FCMPayload
		_ = json.Unmarshal(b, &p)
		mu.Lock()
		rawBodies = append(rawBodies, raw)
		decoded = append(decoded, p)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":1}`))
	}))
	defer server.Close()

	store, err := NewPushDeviceStore("")
	if err != nil {
		t.Fatal(err)
	}
	n := NewNotifier(config.NotificationConfig{
		Enabled:     true,
		FCMEnabled:  true,
		FCMEndpoint: server.URL,
	})
	n.AttachPushStore(store)

	// Device with default (complete), silence (action), and "none" -> normalized to silence (error)
	if err := n.UpsertFCMDeviceWithSounds("and-modes", "tok_modes", "en", nil, nil, "", "default", "silence", "none"); err != nil {
		t.Fatal(err)
	}

	if err := n.NotifyCompleted("cas-m1", "Done", 1); err != nil {
		t.Fatal(err)
	}
	if err := n.NotifyAction("cas-m2", "Approve", &proxy.PendingInteraction{Type: "run_command", StepIndex: 1, Target: "ls"}); err != nil {
		t.Fatal(err)
	}
	if err := n.NotifyFailed("cas-m3", "Failed", 2); err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	if len(decoded) != 3 {
		mu.Unlock()
		t.Fatalf("expected 3 FCM payloads, got %d", len(decoded))
	}
	pComplete, rawComplete := decoded[0], rawBodies[0]
	pAction, rawAction := decoded[1], rawBodies[1]
	pError, rawError := decoded[2], rawBodies[2]
	mu.Unlock()

	// 1. "default"
	if pComplete.Notification.ChannelID != "antigravity_complete_default" || pComplete.Notification.Sound != "default" {
		t.Errorf("default complete notification = %+v", pComplete.Notification)
	}
	if pComplete.Data["sound"] != "default" || pComplete.Data["androidChannelId"] != "antigravity_complete_default" || pComplete.Data["soundCategory"] != "complete" {
		t.Errorf("default complete data = %+v", pComplete.Data)
	}
	if notifMap, _ := rawComplete["notification"].(map[string]any); notifMap["sound"] != "default" {
		t.Errorf("expected raw notification.sound=default, got %v", notifMap["sound"])
	}

	// 2. "silence" -> Notification.Sound must be empty & omitted from JSON notification object
	if pAction.Notification.ChannelID != "antigravity_action_silence" || pAction.Notification.Sound != "" {
		t.Errorf("silence action notification = %+v", pAction.Notification)
	}
	if pAction.Data["sound"] != "silence" || pAction.Data["androidChannelId"] != "antigravity_action_silence" || pAction.Data["soundCategory"] != "action" {
		t.Errorf("silence action data = %+v", pAction.Data)
	}
	if notifMap, _ := rawAction["notification"].(map[string]any); notifMap["sound"] != nil {
		t.Errorf("expected raw notification.sound omitted for silence, got %v", notifMap["sound"])
	}

	// 3. "none" -> normalized to "silence"
	if pError.Notification.ChannelID != "antigravity_error_silence" || pError.Notification.Sound != "" {
		t.Errorf("none error notification = %+v", pError.Notification)
	}
	if pError.Data["sound"] != "silence" || pError.Data["androidChannelId"] != "antigravity_error_silence" || pError.Data["soundCategory"] != "error" {
		t.Errorf("none error data = %+v", pError.Data)
	}
	if notifMap, _ := rawError["notification"].(map[string]any); notifMap["sound"] != nil {
		t.Errorf("expected raw notification.sound omitted for none, got %v", notifMap["sound"])
	}

	// 4. Unit test normalization & partial-preference defaults directly
	partialTarget := FCMAlertTarget{DeviceID: "and-partial", Token: "tok", SoundComplete: "BELL.ogg"}
	rComp := resolveFCMSoundAndChannel(partialTarget, PushPayload{Category: "antigravity_complete"})
	if rComp.channelID != "antigravity_complete_bell" || rComp.sound != "bell" || rComp.notifSound != "bell" {
		t.Errorf("partial complete = %+v, want bell", rComp)
	}
	rAct := resolveFCMSoundAndChannel(partialTarget, PushPayload{Category: "antigravity_action"})
	if rAct.channelID != "antigravity_action_alarm" || rAct.sound != "alarm" || rAct.notifSound != "alarm" {
		t.Errorf("partial action default = %+v, want alarm", rAct)
	}
	// Even when payload.Sound is "alarm" (e.g. task_stall_alert), missing SoundError defaults to "suspense"
	rErr := resolveFCMSoundAndChannel(partialTarget, PushPayload{Category: "task_stall_alert", Sound: "alarm"})
	if rErr.channelID != "antigravity_error_suspense" || rErr.sound != "suspense" || rErr.notifSound != "suspense" {
		t.Errorf("partial error default = %+v, want suspense", rErr)
	}
	// Invalid/unrecognized sound falls back safely to group default; "failure" maps to "suspense"
	if got := normalizeFCMSound("complete", "../evil"); got != "glass" {
		t.Errorf("normalizeFCMSound(complete, ../evil) = %q, want glass", got)
	}
	if got := normalizeFCMSound("action", "unknown_tone"); got != "alarm" {
		t.Errorf("normalizeFCMSound(action, unknown_tone) = %q, want alarm", got)
	}
	if got := normalizeFCMSound("error", "failure"); got != "suspense" {
		t.Errorf("normalizeFCMSound(error, failure) = %q, want suspense", got)
	}
}

func TestNotifier_FCMPreferenceOnlyUpdatePersistence(t *testing.T) {
	var (
		mu       sync.Mutex
		received []FCMPayload
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
	defer server.Close()

	storePath := filepath.Join(t.TempDir(), "push_devices.json")
	store, err := NewPushDeviceStore(storePath)
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}

	n := NewNotifier(config.NotificationConfig{
		Enabled:     true,
		FCMEnabled:  true,
		FCMEndpoint: server.URL,
	})
	n.AttachPushStore(store)

	enTrue := true
	enFalse := false

	// 1. Initial token registration with default sounds
	if err := n.UpsertFCMDeviceWithSounds("and-pref", "fcm_tok_keep", "zh", &enTrue, nil, "", "glass", "alarm", "suspense"); err != nil {
		t.Fatalf("initial UpsertFCMDeviceWithSounds: %v", err)
	}

	// 2. Preference-only update (empty token) changes complete & error while preserving action & token
	if err := n.UpsertFCMDeviceWithSounds("and-pref", "", "", nil, nil, "", "fanfare", "", "bell"); err != nil {
		t.Fatalf("preference-only sound update: %v", err)
	}

	// Verify persistence across disk reload
	reloaded, err := NewPushDeviceStore(storePath)
	if err != nil {
		t.Fatalf("reload store: %v", err)
	}
	targets := reloaded.ListFCMTargets()
	if len(targets) != 1 {
		t.Fatalf("expected 1 FCM target after reload, got %d", len(targets))
	}
	if targets[0].Token != "fcm_tok_keep" || targets[0].SoundComplete != "fanfare" || targets[0].SoundAction != "alarm" || targets[0].SoundError != "bell" {
		t.Fatalf("unexpected reloaded FCM target: %+v", targets[0])
	}

	// 3. Preference-only opt-out (notifications_enabled=false) suppresses delivery without leaking to legacy token
	if err := n.UpsertFCMDeviceWithSounds("and-pref", "", "", &enFalse, nil, "", "", "", ""); err != nil {
		t.Fatalf("preference-only disable: %v", err)
	}
	if err := n.NotifyCompleted("cas-muted", "Should Not Deliver", 1); err != nil {
		t.Fatalf("NotifyCompleted while opted out returned err: %v", err)
	}
	mu.Lock()
	countWhileDisabled := len(received)
	mu.Unlock()
	if countWhileDisabled != 0 {
		t.Fatalf("expected 0 FCM sends when notifications_enabled=false, got %d", countWhileDisabled)
	}

	// 4. Simulate gateway restart while opted out, then re-enable via preference-only update + sound change
	reloaded2, err := NewPushDeviceStore(storePath)
	if err != nil {
		t.Fatalf("reload2 store: %v", err)
	}
	nRestarted := NewNotifier(config.NotificationConfig{
		Enabled:     false,
		FCMEnabled:  false,
		FCMEndpoint: server.URL,
	})
	nRestarted.AttachPushStore(reloaded2)

	if err := nRestarted.UpsertFCMDeviceWithSounds("and-pref", "", "", &enTrue, nil, "", "paymentsuccess", "anticipate", ""); err != nil {
		t.Fatalf("preference-only re-enable: %v", err)
	}
	if err := nRestarted.UpdateFCMSoundPreferences("and-pref", "", "", "silence"); err != nil {
		t.Fatalf("UpdateFCMSoundPreferences: %v", err)
	}

	if err := nRestarted.NotifyCompleted("cas-reenabled", "Back On", 2); err != nil {
		t.Fatalf("NotifyCompleted after re-enable: %v", err)
	}
	if err := nRestarted.NotifyFailed("cas-err-silent", "Silent Error", 3); err != nil {
		t.Fatalf("NotifyFailed after silence update: %v", err)
	}

	mu.Lock()
	snap := append([]FCMPayload(nil), received...)
	mu.Unlock()
	if len(snap) != 2 {
		t.Fatalf("expected 2 FCM deliveries after re-enable, got %d", len(snap))
	}
	if snap[0].Notification.ChannelID != "antigravity_complete_paymentsuccess" || snap[0].Notification.Sound != "paymentsuccess" {
		t.Errorf("re-enabled complete = %+v", snap[0].Notification)
	}
	if snap[1].Notification.ChannelID != "antigravity_error_silence" || snap[1].Notification.Sound != "" {
		t.Errorf("silent error = %+v", snap[1].Notification)
	}
}

func TestFCMUnregisteredClearsMirroredLegacyTokenAndStopsResending(t *testing.T) {
	t.Run("relay_mode", func(t *testing.T) {
		var hits atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"ok":false,"status":404,"reason":"UNREGISTERED","source":"fcm","unregistered":true}`))
		}))
		defer srv.Close()

		store, err := NewPushDeviceStore("")
		if err != nil {
			t.Fatalf("NewPushDeviceStore: %v", err)
		}
		n := NewNotifier(config.NotificationConfig{
			Enabled:     true,
			FCMEnabled:  true,
			FCMRelayURL: srv.URL,
		})
		n.AttachPushStore(store)
		if err := n.UpsertFCMDevice("and-dead", "fcm_dead_tok_1", "en", nil, nil, ""); err != nil {
			t.Fatalf("UpsertFCMDevice: %v", err)
		}

		// 1st push discovers UNREGISTERED and clears the dead token.
		if err := n.NotifyCompleted("cas-dead-1", "Task 1", 1); err != nil {
			t.Fatalf("1st NotifyCompleted should handle UNREGISTERED cleanly, got: %v", err)
		}
		if got := hits.Load(); got != 1 {
			t.Fatalf("expected 1 relay hit on initial UNREGISTERED, got %d", got)
		}
		if store.HasAnyFCMDevice() {
			t.Fatalf("expected store FCM token cleared after UNREGISTERED")
		}

		// 2nd push MUST NOT fall back to the mirrored legacy deviceToken and resend to relay.
		_ = n.NotifyCompleted("cas-dead-2", "Task 2", 2)
		if got := hits.Load(); got != 1 {
			t.Fatalf("expected 0 additional relay hits after token was cleared, got %d total hits", got)
		}
	})

	t.Run("legacy_direct_mode_long_body", func(t *testing.T) {
		var hits atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			w.WriteHeader(http.StatusBadRequest)
			// Place NotRegistered past the 240-char snippet truncation threshold.
			_, _ = w.Write([]byte(`{"padding":"` + strings.Repeat("x", 260) + `","error":"NotRegistered"}`))
		}))
		defer srv.Close()

		store, err := NewPushDeviceStore("")
		if err != nil {
			t.Fatalf("NewPushDeviceStore: %v", err)
		}
		n := NewNotifier(config.NotificationConfig{
			Enabled:      true,
			FCMEnabled:   true,
			FCMEndpoint:  srv.URL,
			FCMServerKey: "legacy-key",
		})
		n.AttachPushStore(store)
		if err := n.UpsertFCMDevice("and-legacy-dead", "fcm_legacy_dead_1", "en", nil, nil, ""); err != nil {
			t.Fatalf("UpsertFCMDevice: %v", err)
		}

		if err := n.NotifyCompleted("cas-ld-1", "Task 1", 1); err != nil {
			t.Fatalf("1st legacy NotifyCompleted should clear NotRegistered token, got: %v", err)
		}
		if store.HasAnyFCMDevice() {
			t.Fatalf("expected store FCM token cleared after legacy NotRegistered")
		}
		_ = n.NotifyCompleted("cas-ld-2", "Task 2", 2)
		if got := hits.Load(); got != 1 {
			t.Fatalf("expected 0 additional direct FCM hits after token cleared, got %d total hits", got)
		}
	})
}

func TestFCMRelayRoute404DoesNotWipeValidDeviceToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Simulate an older self-hosted push relay without /v1/push/fcm returning route 404.
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"ok":false,"error":"not found"}`))
	}))
	defer srv.Close()

	store, err := NewPushDeviceStore("")
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	if err := store.UpsertFCMToken("and-valid", "valid_fcm_token_keep", "en", nil); err != nil {
		t.Fatalf("UpsertFCMToken: %v", err)
	}

	client := NewFCMClient(config.NotificationConfig{
		Enabled:     true,
		FCMEnabled:  true,
		FCMRelayURL: srv.URL,
	})
	client.SetPushStore(store)

	err = client.Send(context.Background(), PushPayload{
		Title:    "Done",
		Body:     "Task finished",
		Category: "antigravity_complete",
	})
	if err == nil {
		t.Fatalf("expected relay route 404 to return an error, got nil")
	}
	targets := store.ListFCMTargets()
	if len(targets) != 1 || targets[0].Token != "valid_fcm_token_keep" {
		t.Fatalf("expected valid FCM token preserved on relay route 404, got targets=%+v", targets)
	}
}
