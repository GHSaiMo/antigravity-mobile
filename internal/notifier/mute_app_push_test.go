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

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/internal/testutil"
)

func TestMuteAppPushWhenExternalActive_DefaultOffEnvAndPersistence(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	t.Setenv("MGY_MUTE_APP_PUSH_WHEN_EXTERNAL_ACTIVE", "")

	prefsPath := filepath.Join(tmpHome, ".multigravity", "notification_prefs.json")
	store := NewAlertPreferencesStore(prefsPath)

	got := store.Get()
	if got.MuteAppPushWhenExternalActive {
		t.Fatalf("expected MuteAppPushWhenExternalActive default false, got true")
	}

	// Wire JSON must always include the explicit key even when false (for client capability detection).
	rawJSON, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("marshal AlertPreferences: %v", err)
	}
	if !strings.Contains(string(rawJSON), `"mute_app_push_when_external_active":false`) {
		t.Fatalf("expected JSON key mute_app_push_when_external_active=false, got: %s", string(rawJSON))
	}

	// Env override sets default true when not persisted on disk yet.
	t.Setenv("MGY_MUTE_APP_PUSH_WHEN_EXTERNAL_ACTIVE", "1")
	if !DefaultAlertPreferences().MuteAppPushWhenExternalActive {
		t.Fatalf("expected MGY_MUTE_APP_PUSH_WHEN_EXTERNAL_ACTIVE=1 to default true")
	}
	t.Setenv("MGY_MUTE_APP_PUSH_WHEN_EXTERNAL_ACTIVE", "")

	// Persist true via Update and reload from disk.
	updated, err := store.Update(AlertPreferencesPatch{
		MuteAppPushWhenExternalActive: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("store.Update(true): %v", err)
	}
	if !updated.MuteAppPushWhenExternalActive {
		t.Fatalf("expected updated.MuteAppPushWhenExternalActive=true")
	}

	reloaded := NewAlertPreferencesStore(prefsPath).Get()
	if !reloaded.MuteAppPushWhenExternalActive {
		t.Fatalf("expected reloaded MuteAppPushWhenExternalActive=true after disk roundtrip")
	}
	if !reloaded.TaskCompletion {
		t.Fatalf("unrelated alert prefs must remain unchanged after partial patch")
	}

	// Persist false back and verify reload.
	if _, err := store.Update(AlertPreferencesPatch{
		MuteAppPushWhenExternalActive: boolPtr(false),
	}); err != nil {
		t.Fatalf("store.Update(false): %v", err)
	}
	reloadedOff := NewAlertPreferencesStore(prefsPath).Get()
	if reloadedOff.MuteAppPushWhenExternalActive {
		t.Fatalf("expected reloaded MuteAppPushWhenExternalActive=false after disabling")
	}
}

func TestMuteAppPushWhenExternalActive_DispatchSemantics(t *testing.T) {
	testutil.TempHome(t)
	t.Setenv("MGY_MUTE_APP_PUSH_WHEN_EXTERNAL_ACTIVE", "")
	t.Setenv("BARK_URL", "")
	t.Setenv("FEISHU_WEBHOOK_URL", "")
	t.Setenv("DINGTALK_WEBHOOK_URL", "")
	t.Setenv("TELEGRAM_BOT_TOKEN", "")
	t.Setenv("TELEGRAM_CHAT_ID", "")
	t.Setenv("DISCORD_WEBHOOK_URL", "")
	t.Setenv("SLACK_WEBHOOK_URL", "")
	t.Setenv("WEBHOOK_URL", "")

	var (
		apnsHits    int32
		webhookHits int32
		barkHits    int32
		webSinkHits int32
	)

	apnsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&apnsHits, 1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(APNsRelayResponse{OK: true, Status: 200, APNsID: "apns-mute-test"})
	}))
	defer apnsSrv.Close()

	webhookSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/bark/") {
			atomic.AddInt32(&barkHits, 1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":200,"message":"success"}`))
			return
		}
		atomic.AddInt32(&webhookHits, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer webhookSrv.Close()

	var (
		appMu      sync.Mutex
		appSent    []PushPayload
		relayMu    sync.Mutex
		relaySent  []PushPayload
	)
	appSender := funcSender(func(_ context.Context, p PushPayload) error {
		appMu.Lock()
		appSent = append(appSent, p)
		appMu.Unlock()
		return nil
	})
	relaySender := funcSender(func(_ context.Context, p PushPayload) error {
		relayMu.Lock()
		relaySent = append(relaySent, p)
		relayMu.Unlock()
		return nil
	})

	countApp := func() int {
		appMu.Lock()
		defer appMu.Unlock()
		return len(appSent)
	}
	countRelay := func() int {
		relayMu.Lock()
		defer relayMu.Unlock()
		return len(relaySent)
	}

	devStore, err := NewPushDeviceStore("")
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	if err := devStore.UpsertAlertToken("ios-dev-1", "ios", sampleHexToken("beef"), "production", nil, nil); err != nil {
		t.Fatalf("UpsertAlertToken: %v", err)
	}

	chStore, err := NewWebhookChannelStore("")
	if err != nil {
		t.Fatalf("NewWebhookChannelStore: %v", err)
	}
	disp := NewWebhookDispatcher(chStore, WebhookDispatcherOptions{})

	notif := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, appSender)
	notif.AttachAPNsClient(NewAPNsRelayClient(apnsSrv.URL, devStore), false)
	notif.AttachWebhookDispatcher(disp)
	notif.SetWebAlertSink(func(_, _, _, _ string) {
		atomic.AddInt32(&webSinkHits, 1)
	})
	notif.EnableHubRelay(relaySender, nil, nil)

	ch, err := chStore.Create(PushChannelInput{
		Type:   PushChannelTypeWebhook,
		Name:   "All Events Hook",
		URL:    webhookSrv.URL + "/hook",
		Events: nil, // subscribes to all events
	})
	if err != nil {
		t.Fatalf("create webhook channel: %v", err)
	}

	// 1. Default OFF: both App native senders (FCM + APNs) AND external webhook receive push.
	if err := notif.NotifyCompleted("cid-default-off", "Task 1", 3); err != nil {
		t.Fatalf("NotifyCompleted (default off): %v", err)
	}
	if countApp() != 1 || atomic.LoadInt32(&apnsHits) != 1 || atomic.LoadInt32(&webhookHits) != 1 {
		t.Fatalf("default OFF must deliver to all channels: app=%d apns=%d webhook=%d",
			countApp(), atomic.LoadInt32(&apnsHits), atomic.LoadInt32(&webhookHits))
	}
	if atomic.LoadInt32(&webSinkHits) != 1 || countRelay() != 1 {
		t.Fatalf("side channels must also fire: web=%d relay=%d", atomic.LoadInt32(&webSinkHits), countRelay())
	}

	// 2. Enable MuteAppPushWhenExternalActive: matching enabled external channel mutes App (FCM + APNs),
	//    while external webhook, webSink, and hubRelaySender still fire.
	if _, err := notif.UpdateAlertPreferences(AlertPreferencesPatch{
		MuteAppPushWhenExternalActive: boolPtr(true),
	}); err != nil {
		t.Fatalf("UpdateAlertPreferences(true): %v", err)
	}
	if err := notif.NotifyCompleted("cid-muted-on", "Task 2", 4); err != nil {
		t.Fatalf("NotifyCompleted (muted on): %v", err)
	}
	if countApp() != 1 || atomic.LoadInt32(&apnsHits) != 1 {
		t.Fatalf("expected App FCM/APNs to be skipped when external channel matches: app=%d apns=%d",
			countApp(), atomic.LoadInt32(&apnsHits))
	}
	if atomic.LoadInt32(&webhookHits) != 2 || atomic.LoadInt32(&webSinkHits) != 2 || countRelay() != 2 {
		t.Fatalf("expected webhook/webSink/hubRelay to still deliver: webhook=%d web=%d relay=%d",
			atomic.LoadInt32(&webhookHits), atomic.LoadInt32(&webSinkHits), countRelay())
	}

	// 3. Unsubscribed event category -> safe fallback to App FCM + APNs.
	if _, err := chStore.Update(ch.ID, PushChannelInput{
		Type:   PushChannelTypeWebhook,
		Name:   "Complete Only Hook",
		URL:    webhookSrv.URL + "/hook",
		Events: []string{"complete"},
	}); err != nil {
		t.Fatalf("update channel to complete-only: %v", err)
	}
	if err := notif.NotifyAction("cid-unsubscribed-act", "Need Approval", &proxy.PendingInteraction{
		Type:      "run_command",
		StepIndex: 1,
		Target:    "go test ./...",
	}); err != nil {
		t.Fatalf("NotifyAction (unsubscribed): %v", err)
	}
	if countApp() != 2 || atomic.LoadInt32(&apnsHits) != 2 {
		t.Fatalf("expected safe fallback to App FCM/APNs for unsubscribed action event: app=%d apns=%d",
			countApp(), atomic.LoadInt32(&apnsHits))
	}
	if atomic.LoadInt32(&webhookHits) != 2 {
		t.Fatalf("complete-only webhook must not receive action event: webhook=%d", atomic.LoadInt32(&webhookHits))
	}

	// 4. MGY_PUSH_REDACT=1 compatibility: NotifyProceed sets category="antigravity_action_high"
	//    with Meta.EventType="proceed". A channel subscribed only to "action" must NOT mute proceed!
	notif.SetPushRedact(true)
	if _, err := chStore.Update(ch.ID, PushChannelInput{
		Type:   PushChannelTypeWebhook,
		Name:   "Action Only Hook",
		URL:    webhookSrv.URL + "/hook",
		Events: []string{"action"},
	}); err != nil {
		t.Fatalf("update channel to action-only: %v", err)
	}
	if err := notif.NotifyProceed("cid-redacted-proceed-fallback", "Plan A", 5); err != nil {
		t.Fatalf("NotifyProceed (redacted fallback): %v", err)
	}
	if countApp() != 3 || atomic.LoadInt32(&apnsHits) != 3 {
		t.Fatalf("redacted proceed must NOT be muted by action-only channel: app=%d apns=%d",
			countApp(), atomic.LoadInt32(&apnsHits))
	}
	// Subscribing to "proceed" under redaction DOES mute App and delivers to webhook.
	if _, err := chStore.Update(ch.ID, PushChannelInput{
		Type:   PushChannelTypeWebhook,
		Name:   "Proceed Hook",
		URL:    webhookSrv.URL + "/hook",
		Events: []string{"proceed"},
	}); err != nil {
		t.Fatalf("update channel to proceed: %v", err)
	}
	if err := notif.NotifyProceed("cid-redacted-proceed-muted", "Plan B", 6); err != nil {
		t.Fatalf("NotifyProceed (redacted muted): %v", err)
	}
	if countApp() != 3 || atomic.LoadInt32(&apnsHits) != 3 || atomic.LoadInt32(&webhookHits) != 3 {
		t.Fatalf("redacted proceed with proceed-subscribed channel must mute App and hit webhook: app=%d apns=%d webhook=%d",
			countApp(), atomic.LoadInt32(&apnsHits), atomic.LoadInt32(&webhookHits))
	}
	notif.SetPushRedact(false)

	// 5. Disabled external channel -> safe fallback to App FCM + APNs.
	if _, err := chStore.Update(ch.ID, PushChannelInput{Enabled: boolPtr(false)}); err != nil {
		t.Fatalf("disable channel: %v", err)
	}
	if err := notif.NotifyCompleted("cid-disabled-fallback", "Task 3", 5); err != nil {
		t.Fatalf("NotifyCompleted (channel disabled): %v", err)
	}
	if countApp() != 4 || atomic.LoadInt32(&apnsHits) != 4 {
		t.Fatalf("disabled external channel must fall back to App FCM/APNs: app=%d apns=%d",
			countApp(), atomic.LoadInt32(&apnsHits))
	}

	// 6. Silent recall push (payload.Silent == true) is NEVER muted, even when an enabled Bark
	//    channel with AutoRecall=true matches dismiss_approval.
	if _, err := chStore.Create(PushChannelInput{
		Type:       PushChannelTypeBark,
		Name:       "Bark With AutoRecall",
		URL:        webhookSrv.URL + "/bark/devKey",
		AutoRecall: boolPtr(true),
	}); err != nil {
		t.Fatalf("create bark channel: %v", err)
	}
	beforeSilentApp := countApp()
	beforeSilentAPNs := atomic.LoadInt32(&apnsHits)
	beforeSilentRelay := countRelay()
	if err := notif.NotifyDismissApproval("cid-silent-recall", "step-1"); err != nil {
		t.Fatalf("NotifyDismissApproval: %v", err)
	}
	if countApp() != beforeSilentApp+1 || atomic.LoadInt32(&apnsHits) != beforeSilentAPNs+1 {
		t.Fatalf("silent dismiss push must NEVER be muted: app=%d->%d apns=%d->%d",
			beforeSilentApp, countApp(), beforeSilentAPNs, atomic.LoadInt32(&apnsHits))
	}
	if atomic.LoadInt32(&barkHits) != 1 {
		t.Fatalf("Bark auto-recall should also receive dismiss_approval, got %d", atomic.LoadInt32(&barkHits))
	}
	if countRelay() != beforeSilentRelay+1 {
		t.Fatalf("hubRelaySender must also receive silent dismiss push, got %d->%d", beforeSilentRelay, countRelay())
	}

	// 7. Env-configured channel also activates muting for matching events.
	for _, m := range chStore.ListMasked() {
		if m.Source == PushChannelSourceStore {
			_ = chStore.Delete(m.ID)
		}
	}
	t.Setenv("WEBHOOK_URL", webhookSrv.URL+"/env-hook")
	if !disp.HasEnabledChannelForPayload(PushPayload{Category: "antigravity_complete"}) {
		t.Fatalf("expected HasEnabledChannelForPayload=true for env webhook")
	}
	beforeEnvApp := countApp()
	beforeEnvAPNs := atomic.LoadInt32(&apnsHits)
	beforeEnvWH := atomic.LoadInt32(&webhookHits)
	if err := notif.NotifyCompleted("cid-env-muted", "Env Task", 2); err != nil {
		t.Fatalf("NotifyCompleted (env channel): %v", err)
	}
	if countApp() != beforeEnvApp || atomic.LoadInt32(&apnsHits) != beforeEnvAPNs {
		t.Fatalf("env external channel should mute App push when enabled: app=%d->%d apns=%d->%d",
			beforeEnvApp, countApp(), beforeEnvAPNs, atomic.LoadInt32(&apnsHits))
	}
	if atomic.LoadInt32(&webhookHits) != beforeEnvWH+1 {
		t.Fatalf("env external channel should receive push: webhook=%d->%d",
			beforeEnvWH, atomic.LoadInt32(&webhookHits))
	}

	// 7b. Toggling the env-configured channel OFF immediately stops webhook delivery and restores App FCM + APNs.
	if _, err := chStore.Update("env-webhook", PushChannelInput{Enabled: boolPtr(false)}); err != nil {
		t.Fatalf("disable env channel: %v", err)
	}
	if disp.HasEnabledChannelForPayload(PushPayload{Category: "antigravity_complete"}) {
		t.Fatalf("expected HasEnabledChannelForPayload=false after disabling env webhook")
	}
	beforeDisabledEnvApp := countApp()
	beforeDisabledEnvAPNs := atomic.LoadInt32(&apnsHits)
	beforeDisabledEnvWH := atomic.LoadInt32(&webhookHits)
	if err := notif.NotifyCompleted("cid-env-disabled", "Env Disabled Task", 3); err != nil {
		t.Fatalf("NotifyCompleted (env channel disabled): %v", err)
	}
	if countApp() != beforeDisabledEnvApp+1 || atomic.LoadInt32(&apnsHits) != beforeDisabledEnvAPNs+1 {
		t.Fatalf("disabling env external channel must restore App push: app=%d->%d apns=%d->%d",
			beforeDisabledEnvApp, countApp(), beforeDisabledEnvAPNs, atomic.LoadInt32(&apnsHits))
	}
	if atomic.LoadInt32(&webhookHits) != beforeDisabledEnvWH {
		t.Fatalf("disabled env external channel must not receive push: webhook=%d->%d",
			beforeDisabledEnvWH, atomic.LoadInt32(&webhookHits))
	}
	if _, err := chStore.Update("env-webhook", PushChannelInput{Enabled: boolPtr(true)}); err != nil {
		t.Fatalf("re-enable env channel: %v", err)
	}

	// 8. Standalone webhook-only Notifier keeps IsEnabled() == true regardless of MuteAppPushWhenExternalActive.
	webhookOnly := NewNotifier(config.NotificationConfig{Enabled: false})
	webhookOnly.AttachWebhookDispatcher(disp)
	_, _ = webhookOnly.UpdateAlertPreferences(AlertPreferencesPatch{MuteAppPushWhenExternalActive: boolPtr(true)})
	if !webhookOnly.IsEnabled() {
		t.Fatalf("expected IsEnabled() == true when only external push channel is enabled")
	}
}

type funcSender func(ctx context.Context, payload PushPayload) error

func (f funcSender) Send(ctx context.Context, payload PushPayload) error {
	return f(ctx, payload)
}
