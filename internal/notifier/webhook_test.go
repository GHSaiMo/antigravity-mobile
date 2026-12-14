package notifier

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/internal/securefile"
	"antigravity-mobile/internal/testutil"
)

func clearPushChannelTestEnvs(t *testing.T) {
	t.Helper()
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ENV", "")
	t.Setenv("MULTIGRAVITY_LOAD_CWD_ENV", "")
	t.Setenv("MGY_PUSH_WEB_URL", "")
	t.Setenv("MULTIGRAVITY_PUSH_WEB_URL", "")
	for _, k := range []string{
		"BARK_URL",
		"BARK_ENC_KEY",
		"BARK_GROUP",
		"BARK_ICON",
		"BARK_WEB_URL",
		"BARK_AUTO_RECALL",
		"FEISHU_WEBHOOK_URL",
		"FEISHU_WEBHOOK_SECRET",
		"DINGTALK_WEBHOOK_URL",
		"DINGTALK_WEBHOOK_SECRET",
		"TELEGRAM_BOT_TOKEN",
		"TELEGRAM_CHAT_ID",
		"TELEGRAM_API_BASE",
		"DISCORD_WEBHOOK_URL",
		"SLACK_WEBHOOK_URL",
		"WEBHOOK_URL",
		"WEBHOOK_SECRET",
	} {
		t.Setenv(k, "")
		t.Setenv("MGY_"+k, "")
		t.Setenv("MULTIGRAVITY_"+k, "")
	}
}

func TestWebhookChannelStore_CRUD_Masking_Perms_EnvMerge(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	clearPushChannelTestEnvs(t)

	storePath := filepath.Join(tmpHome, ".multigravity", "push_channels.json")
	store, err := NewWebhookChannelStore(storePath)
	if err != nil {
		t.Fatalf("NewWebhookChannelStore: %v", err)
	}

	const (
		barkKey   = "SuperSecretBarkKey_1234567890"
		encKey    = "0123456789abcdef0123456789abcdef"
		tgToken   = "987654321:AAH_super_secret_telegram_token"
		feishuSec = "feishu-signing-secret-xyz"
	)

	// 1. Create Bark channel with E2EE
	barkMasked, err := store.Create(PushChannelInput{
		Type:          PushChannelTypeBark,
		Name:          "My iPhone",
		URL:           "https://api.day.app/" + barkKey,
		EncryptionKey: encKey,
		Group:         "Work",
		Lang:          "en",
		Events:        []string{"action", "complete"},
		ClickMode:     ClickModeWeb,
		WebBaseURL:    "https://mgy.example.com/",
	})
	if err != nil {
		t.Fatalf("Create bark: %v", err)
	}
	if !barkMasked.HasURL || !barkMasked.HasEncryptionKey || !barkMasked.AutoRecall || barkMasked.Source != PushChannelSourceStore {
		t.Fatalf("unexpected bark masked view: %+v", barkMasked)
	}

	// Verify owner-only file permissions (0600 on Unix; protected current-user DACL on Windows)
	securefile.AssertPrivateFile(t, storePath)

	// Create Telegram + Feishu channels
	tgMasked, err := store.Create(PushChannelInput{
		Type:     PushChannelTypeTelegram,
		Name:     "Ops Bot",
		BotToken: tgToken,
		ChatID:   "-1001234567890",
	})
	if err != nil {
		t.Fatalf("Create telegram: %v", err)
	}
	if !tgMasked.HasBotToken || tgMasked.ChatID != "-1001234567890" {
		t.Fatalf("unexpected telegram masked: %+v", tgMasked)
	}

	feishuMasked, err := store.Create(PushChannelInput{
		Type:   PushChannelTypeFeishu,
		Name:   "Team Feishu",
		URL:    "https://open.feishu.cn/open-apis/bot/v2/hook/12345678-aaaa-bbbb-cccc-1234567890ab",
		Secret: feishuSec,
	})
	if err != nil {
		t.Fatalf("Create feishu: %v", err)
	}

	// Verify ListMasked JSON NEVER leaks plaintext secrets
	maskedJSON, _ := json.Marshal(store.ListMasked())
	s := string(maskedJSON)
	for _, secret := range []string{barkKey, encKey, tgToken, feishuSec, "12345678-aaaa-bbbb-cccc-1234567890ab"} {
		if strings.Contains(s, secret) {
			t.Fatalf("ListMasked leaked secret %q in JSON: %s", secret, s)
		}
	}

	// 2. Partial inline enable/disable toggle preserves ALL fields and secrets
	if _, err := store.Update(barkMasked.ID, PushChannelInput{Enabled: boolPtr(false)}); err != nil {
		t.Fatalf("toggle update failed: %v", err)
	}
	reloadedBark, ok := store.Get(barkMasked.ID)
	if !ok || reloadedBark.Enabled || reloadedBark.EncryptionKey != encKey || reloadedBark.WebBaseURL != "https://mgy.example.com" || len(reloadedBark.Events) != 2 {
		t.Fatalf("partial toggle corrupted stored channel: %+v", reloadedBark)
	}

	// 3. Full update with blank secrets preserves existing URL & encryption_key
	if _, err := store.Update(barkMasked.ID, PushChannelInput{
		Type:       PushChannelTypeBark,
		Name:       "My iPhone Pro",
		Enabled:    boolPtr(true),
		Lang:       "ja",
		Events:     []string{"action"},
		Group:      "Work",
		ClickMode:  ClickModeAuto,
		WebBaseURL: "https://mgy.example.com",
	}); err != nil {
		t.Fatalf("blank-secret update failed: %v", err)
	}
	reloadedBark, _ = store.Get(barkMasked.ID)
	if reloadedBark.Name != "My iPhone Pro" || reloadedBark.URL != "https://api.day.app/"+barkKey || reloadedBark.EncryptionKey != encKey {
		t.Fatalf("blank secrets were not preserved: %+v", reloadedBark)
	}

	// 4. Explicit clear_encryption_key / clear_secret clears them
	if _, err := store.Update(barkMasked.ID, PushChannelInput{
		Type:               PushChannelTypeBark,
		Name:               "My iPhone Pro",
		ClearEncryptionKey: true,
	}); err != nil {
		t.Fatalf("clear_encryption_key update failed: %v", err)
	}
	reloadedBark, _ = store.Get(barkMasked.ID)
	if reloadedBark.EncryptionKey != "" {
		t.Fatalf("expected encryption_key cleared, got %q", reloadedBark.EncryptionKey)
	}

	if _, err := store.Update(feishuMasked.ID, PushChannelInput{
		Type:        PushChannelTypeFeishu,
		Name:        "Team Feishu",
		ClearSecret: true,
	}); err != nil {
		t.Fatalf("clear_secret update failed: %v", err)
	}
	reloadedFeishu, _ := store.Get(feishuMasked.ID)
	if reloadedFeishu.Secret != "" {
		t.Fatalf("expected feishu secret cleared, got %q", reloadedFeishu.Secret)
	}

	// 5. Env channel merge, toggle-only persistence, and read-only config/delete protection
	t.Setenv("MGY_WEBHOOK_URL", "https://hooks.example.com/env-hook")
	t.Setenv("MGY_WEBHOOK_SECRET", "env-secret-val")
	all := store.ListMasked()
	foundEnv := false
	for _, m := range all {
		if m.ID == "env-webhook" && m.Source == PushChannelSourceEnv && m.HasSecret && m.Enabled {
			foundEnv = true
		}
	}
	if !foundEnv {
		t.Fatalf("expected enabled env-webhook in ListMasked(), got %+v", all)
	}
	// Non-toggle mutation on env channel must remain rejected
	if _, err := store.Update("env-webhook", PushChannelInput{Name: "Mutated Env", Enabled: boolPtr(false)}); !errors.Is(err, ErrReadOnlyEnvChannel) {
		t.Fatalf("expected ErrReadOnlyEnvChannel on non-toggle update, got %v", err)
	}
	if _, err := store.Update("env-webhook", PushChannelInput{URL: "https://evil.example.com/hook"}); !errors.Is(err, ErrReadOnlyEnvChannel) {
		t.Fatalf("expected ErrReadOnlyEnvChannel on URL update, got %v", err)
	}
	if err := store.Delete("env-webhook"); !errors.Is(err, ErrReadOnlyEnvChannel) {
		t.Fatalf("expected ErrReadOnlyEnvChannel on delete, got %v", err)
	}
	// Toggle-only disable on env channel succeeds, persists privately, and removes it from ListEnabled()
	disabledEnv, err := store.Update("env-webhook", PushChannelInput{Enabled: boolPtr(false)})
	if err != nil {
		t.Fatalf("toggle-only disable on env channel failed: %v", err)
	}
	if disabledEnv.Enabled || disabledEnv.Source != PushChannelSourceEnv || !disabledEnv.HasSecret {
		t.Fatalf("unexpected disabled env channel view: %+v", disabledEnv)
	}
	for _, en := range store.ListEnabled() {
		if en.ID == "env-webhook" {
			t.Fatalf("disabled env-webhook must not appear in ListEnabled()")
		}
	}
	envStatePath := filepath.Join(tmpHome, ".multigravity", "push_channels_env_state.json")
	securefile.AssertPrivateFile(t, envStatePath)

	// 6. Reload from disk preserves both stored channels and env channel disabled state, then re-enable & Delete
	store2, err := NewWebhookChannelStore(storePath)
	if err != nil {
		t.Fatalf("reload store: %v", err)
	}
	if envAfterReload, ok := store2.Get("env-webhook"); !ok || envAfterReload.Enabled {
		t.Fatalf("expected env-webhook to remain disabled after reload, got ok=%v ch=%+v", ok, envAfterReload)
	}
	reEnabledEnv, err := store2.Update("env-webhook", PushChannelInput{Enabled: boolPtr(true)})
	if err != nil || !reEnabledEnv.Enabled {
		t.Fatalf("expected re-enabling env-webhook to succeed, got ch=%+v err=%v", reEnabledEnv, err)
	}
	store3, err := NewWebhookChannelStore(storePath)
	if err != nil {
		t.Fatalf("reload store3: %v", err)
	}
	if envAfterReEnable, ok := store3.Get("env-webhook"); !ok || !envAfterReEnable.Enabled {
		t.Fatalf("expected env-webhook to remain enabled after reload, got ok=%v ch=%+v", ok, envAfterReEnable)
	}
	if _, ok := store2.Get(barkMasked.ID); !ok {
		t.Fatalf("expected persisted bark channel after reload")
	}
	if err := store2.Delete(tgMasked.ID); err != nil {
		t.Fatalf("Delete telegram: %v", err)
	}
	if _, ok := store2.Get(tgMasked.ID); ok {
		t.Fatalf("expected telegram channel deleted")
	}
}

func TestBark_Plaintext_Markdown_Icons_AutoRecall_ClickModes(t *testing.T) {
	testutil.TempHome(t)
	var (
		mu       sync.Mutex
		requests []struct {
			Path string
			Body barkPushRequest
		}
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req barkPushRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		mu.Lock()
		requests = append(requests, struct {
			Path string
			Body barkPushRequest
		}{Path: r.URL.Path, Body: req})
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"message":"success"}`))
	}))
	defer srv.Close()

	store, _ := NewWebhookChannelStore("")
	disp := NewWebhookDispatcher(store, WebhookDispatcherOptions{})
	notif := NewNotifier(config.NotificationConfig{})
	notif.SetGatewayIdentity("gw-test-1", "MacStudio")
	notif.AttachWebhookDispatcher(disp)

	// Multi-device comma-separated Bark keys + explicit web_base_url + click_mode=web
	_, err := store.Create(PushChannelInput{
		Type:       PushChannelTypeBark,
		Name:       "Multi Bark",
		URL:        srv.URL + "/devKey1,devKey2",
		Group:      "Antigravity",
		Lang:       "zh",
		ClickMode:  ClickModeWeb,
		WebBaseURL: "https://console.example.com",
	})
	if err != nil {
		t.Fatalf("create bark: %v", err)
	}

	// 1. High-risk command approval
	if err := notif.NotifyAction("casc-bark-1", "Deploy API", &proxy.PendingInteraction{
		Type:      "run_command",
		StepIndex: 3,
		Target:    "rm -rf /tmp/build && deploy.sh",
		ApprovalPreview: &proxy.ApprovalPreviewDetails{
			RiskLevel:   "high",
			RiskReasons: []string{"destructive_rm"},
		},
	}); err != nil {
		t.Fatalf("NotifyAction: %v", err)
	}

	// 2. Dismiss approval -> triggers auto-recall {id, delete: "1"}
	if err := notif.NotifyDismissApproval("casc-bark-1", "step-3"); err != nil {
		t.Fatalf("NotifyDismissApproval: %v", err)
	}

	// 3. Completed -> MUST NOT set recall id, uses push-success.png
	if err := notif.NotifyCompleted("casc-bark-1", "Deploy API", 14); err != nil {
		t.Fatalf("NotifyCompleted: %v", err)
	}

	// 4. Quota alert -> uses push-quota.png and web_base_url without #c=
	if err := notif.NotifyQuotaAlertWithLevel("warn", "q-bark", "Quota 18%", "Remaining 18%"); err != nil {
		t.Fatalf("NotifyQuotaAlertWithLevel: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	// 4 events * 2 multi-device keys = 8 requests
	if len(requests) != 8 {
		t.Fatalf("expected 8 Bark requests (4 events x 2 keys), got %d", len(requests))
	}

	// Check high-risk approval (requests[0], requests[1])
	actReq := requests[0].Body
	if requests[0].Path != "/devKey1" || requests[1].Path != "/devKey2" {
		t.Fatalf("expected multi-device paths /devKey1 and /devKey2, got %q and %q", requests[0].Path, requests[1].Path)
	}
	if actReq.Subtitle != "MacStudio · Deploy API" {
		t.Fatalf("unexpected bark subtitle: %q", actReq.Subtitle)
	}
	if !strings.Contains(actReq.Markdown, "- ") || strings.Contains(actReq.Markdown, "> ") {
		t.Fatalf("expected bullet markdown with no blockquotes, got %q", actReq.Markdown)
	}
	if !strings.Contains(actReq.Markdown, "**") || !strings.Contains(actReq.Markdown, "`rm -rf /tmp/build && deploy.sh`") {
		t.Fatalf("expected bold risk badge and inline code pill in markdown: %q", actReq.Markdown)
	}
	if actReq.Icon != "https://console.example.com/icons/push-alert.png?v="+defaultStatusIconVersion {
		t.Fatalf("expected versioned push-alert.png from web_base_url, got %q", actReq.Icon)
	}
	if actReq.URL != "https://console.example.com/#c=casc-bark-1" {
		t.Fatalf("expected web click URL, got %q", actReq.URL)
	}
	if actReq.Level != "timeSensitive" || actReq.Sound != "suspense" {
		t.Fatalf("unexpected level/sound: %q/%q", actReq.Level, actReq.Sound)
	}
	if !strings.HasPrefix(actReq.ID, "mgy-act-") || len(actReq.ID) > 64 {
		t.Fatalf("unexpected recall ID: %q", actReq.ID)
	}

	// Check dismiss recall (requests[2])
	recallReq := requests[2].Body
	if recallReq.ID != actReq.ID || recallReq.Delete != "1" {
		t.Fatalf("expected recall with matching id=%q delete=1, got %+v", actReq.ID, recallReq)
	}

	// Check completed (requests[4]) -> NO recall ID, versioned push-success.png, glass sound
	doneReq := requests[4].Body
	if doneReq.ID != "" {
		t.Fatalf("completed push must NEVER set recall ID, got %q", doneReq.ID)
	}
	if doneReq.IsArchive != "1" || doneReq.Icon != "https://console.example.com/icons/push-success.png?v="+defaultStatusIconVersion || doneReq.Sound != "glass" {
		t.Fatalf("unexpected completed bark payload: %+v", doneReq)
	}

	// Check quota (requests[6]) -> versioned push-quota.png, web_base_url without #c=
	quotaReq := requests[6].Body
	if quotaReq.Icon != "https://console.example.com/icons/push-quota.png?v="+defaultStatusIconVersion || quotaReq.URL != "https://console.example.com" {
		t.Fatalf("unexpected quota bark payload: %+v", quotaReq)
	}

	// Verify GitHub raw icon fallback when web_base_url and icon_url are empty
	chDefault := PushChannel{Type: PushChannelTypeBark}
	if got := resolveBarkIconURL(chDefault, "antigravity_action"); got != defaultStatusIconBaseURL+"/push-action.png?v="+defaultStatusIconVersion {
		t.Fatalf("expected versioned GitHub raw fallback icon, got %q", got)
	}
	// Explicit custom IconURL must be preserved verbatim (no ?v= appended)
	chCustom := PushChannel{Type: PushChannelTypeBark, IconURL: "https://cdn.example.com/custom.png"}
	if got := resolveBarkIconURL(chCustom, "push_test"); got != "https://cdn.example.com/custom.png" {
		t.Fatalf("expected explicit custom icon verbatim, got %q", got)
	}
	// Verify click_mode=auto prefers antigravity:// and click_mode=none omits URL
	pSample := PushPayload{CascadeID: "c1", URL: "antigravity://cascade/c1?action=review", Category: "antigravity_action"}
	if got := resolveClickURL(PushChannel{Type: PushChannelTypeBark, ClickMode: ClickModeAuto, WebBaseURL: "https://web.example.com"}, pSample); got != "antigravity://cascade/c1?action=review" {
		t.Fatalf("auto click_mode should prefer app URL, got %q", got)
	}
	if got := resolveClickURL(PushChannel{Type: PushChannelTypeBark, ClickMode: ClickModeNone, WebBaseURL: "https://web.example.com"}, pSample); got != "" {
		t.Fatalf("none click_mode should omit URL, got %q", got)
	}
}

func TestBark_AES256GCM_Encryption_Recall_And_4KBBudget(t *testing.T) {
	testutil.TempHome(t)
	const encKey = "0123456789abcdef0123456789abcdef"

	var (
		mu       sync.Mutex
		rawPosts [][]byte
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		rawPosts = append(rawPosts, b)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"message":"success"}`))
	}))
	defer srv.Close()

	store, _ := NewWebhookChannelStore("")
	disp := NewWebhookDispatcher(store, WebhookDispatcherOptions{})
	_, err := store.Create(PushChannelInput{
		Type:          PushChannelTypeBark,
		Name:          "Encrypted Bark",
		URL:           srv.URL + "/push?device_key=MyPushDeviceKey",
		EncryptionKey: encKey,
	})
	if err != nil {
		t.Fatalf("create encrypted bark: %v", err)
	}

	// 1. Giant 6000-byte payload to verify 4KB APNs truncation guard + AES-256-GCM decryption
	giantCmd := strings.Repeat("echo hello_world_sensitive_secret && ", 180)
	err = disp.Send(context.Background(), PushPayload{
		Title:       "⚠️ Confirm Command",
		Body:        giantCmd,
		Category:    "antigravity_action",
		CascadeID:   "casc-enc-1",
		GatewayName: "PrivateHost",
		Meta: &PushMeta{
			EventType:       "run_command",
			SessionTitle:    "SecretRepo",
			ActionLabel:     "run_command",
			CommandOrTarget: giantCmd,
		},
	})
	if err != nil {
		t.Fatalf("send encrypted bark: %v", err)
	}

	// 2. Encrypted recall
	err = disp.Send(context.Background(), PushPayload{
		Silent:    true,
		Action:    "dismiss_approval",
		Category:  "dismiss_approval",
		CascadeID: "casc-enc-1",
	})
	if err != nil {
		t.Fatalf("send encrypted recall: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(rawPosts) != 2 {
		t.Fatalf("expected 2 encrypted Bark POSTs, got %d", len(rawPosts))
	}

	// Check 1st post: outer JSON must NOT contain plaintext and MUST stay within APNs budget
	wire1 := rawPosts[0]
	if len(wire1) > barkMaxEncryptedOuterBytes {
		t.Fatalf("encrypted outer JSON exceeded budget (%d > %d)", len(wire1), barkMaxEncryptedOuterBytes)
	}
	if strings.Contains(string(wire1), "hello_world_sensitive_secret") || strings.Contains(string(wire1), "SecretRepo") {
		t.Fatalf("plaintext leaked in encrypted Bark wire payload: %s", string(wire1))
	}
	var enc1 barkEncryptedRequest
	if err := json.Unmarshal(wire1, &enc1); err != nil {
		t.Fatalf("unmarshal outer encrypted json: %v", err)
	}
	wantRecallID := barkRecallID("casc-enc-1")
	if enc1.DeviceKey != "MyPushDeviceKey" || len(enc1.IV) != 12 || enc1.Ciphertext == "" || enc1.ID != wantRecallID {
		t.Fatalf("unexpected encrypted outer envelope: %+v (want id=%q)", enc1, wantRecallID)
	}
	plain1, err := decryptBarkAES256GCM(enc1.Ciphertext, enc1.IV, encKey)
	if err != nil {
		t.Fatalf("decryptBarkAES256GCM failed: %v", err)
	}
	var inner1 barkPushRequest
	if err := json.Unmarshal(plain1, &inner1); err != nil {
		t.Fatalf("unmarshal decrypted inner json: %v", err)
	}
	if inner1.Title != "⚠️ Confirm Command" || inner1.ID != wantRecallID || inner1.DeviceKey != "" {
		t.Fatalf("unexpected decrypted inner bark payload: %+v", inner1)
	}

	// Check 2nd post: recall must be unencrypted outer JSON {device_key, id, delete:"1"}
	// so bark-server emits a background silent delete instead of an "Empty Message" alert.
	wire2 := rawPosts[1]
	var rawMap2 map[string]any
	if err := json.Unmarshal(wire2, &rawMap2); err != nil {
		t.Fatalf("unmarshal recall outer map: %v", err)
	}
	if _, hasCT := rawMap2["ciphertext"]; hasCT {
		t.Fatalf("recall must not wrap delete=1 inside ciphertext: %s", string(wire2))
	}
	if _, hasIV := rawMap2["iv"]; hasIV {
		t.Fatalf("recall must not include iv when unencrypted: %s", string(wire2))
	}
	if strings.Contains(string(wire2), "casc-enc-1") {
		t.Fatalf("raw cascadeID leaked in recall wire payload: %s", string(wire2))
	}
	var recall2 barkPushRequest
	if err := json.Unmarshal(wire2, &recall2); err != nil {
		t.Fatalf("unmarshal recall json: %v", err)
	}
	if recall2.DeviceKey != "MyPushDeviceKey" || recall2.ID != wantRecallID || recall2.Delete != "1" || recall2.Title != "" || recall2.Body != "" {
		t.Fatalf("unexpected recall payload: %+v", recall2)
	}
}

func TestBark_AES256GCM_DeviceKeyPath_RecallAndNonApprovalEnvelope(t *testing.T) {
	testutil.TempHome(t)
	const encKey = "0123456789abcdef0123456789abcdef"

	var (
		mu       sync.Mutex
		rawPosts [][]byte
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		rawPosts = append(rawPosts, b)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"message":"success"}`))
	}))
	defer srv.Close()

	store, _ := NewWebhookChannelStore("")
	disp := NewWebhookDispatcher(store, WebhookDispatcherOptions{})
	_, err := store.Create(PushChannelInput{
		Type:          PushChannelTypeBark,
		Name:          "Direct Path Encrypted Bark",
		URL:           srv.URL + "/MyDirectKey",
		EncryptionKey: encKey,
	})
	if err != nil {
		t.Fatalf("create encrypted bark: %v", err)
	}

	// 1. Approval push on /:device_key path
	if err := disp.Send(context.Background(), PushPayload{
		Title:     "📋 Plan Ready",
		Body:      "Waiting for approval",
		Category:  "antigravity_proceed",
		CascadeID: "casc-direct-1",
	}); err != nil {
		t.Fatalf("send approval: %v", err)
	}
	// 2. Recall push on /:device_key path
	if err := disp.Send(context.Background(), PushPayload{
		Silent:    true,
		Action:    "dismiss_approval",
		Category:  "dismiss_approval",
		CascadeID: "casc-direct-1",
	}); err != nil {
		t.Fatalf("send recall: %v", err)
	}
	// 3. Completion push (no recall ID)
	if err := disp.Send(context.Background(), PushPayload{
		Title:     "🎉 Done",
		Body:      "Completed",
		Category:  "antigravity_complete",
		CascadeID: "casc-direct-1",
	}); err != nil {
		t.Fatalf("send completion: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(rawPosts) != 3 {
		t.Fatalf("expected 3 Bark POSTs, got %d", len(rawPosts))
	}

	wantID := barkRecallID("casc-direct-1")

	var encApprovalMap map[string]any
	if err := json.Unmarshal(rawPosts[0], &encApprovalMap); err != nil {
		t.Fatalf("unmarshal approval map: %v", err)
	}
	if _, hasDK := encApprovalMap["device_key"]; hasDK {
		t.Fatalf("non-/push path must omit outer device_key: %s", string(rawPosts[0]))
	}
	if strings.Contains(string(rawPosts[0]), "Waiting for approval") || strings.Contains(string(rawPosts[0]), "Plan Ready") {
		t.Fatalf("plaintext leaked in encrypted approval wire payload: %s", string(rawPosts[0]))
	}
	var encApproval barkEncryptedRequest
	if err := json.Unmarshal(rawPosts[0], &encApproval); err != nil {
		t.Fatalf("unmarshal approval struct: %v", err)
	}
	if encApproval.ID != wantID || encApproval.Ciphertext == "" || len(encApproval.IV) != 12 {
		t.Fatalf("unexpected approval outer envelope: %+v", encApproval)
	}
	plainApproval, err := decryptBarkAES256GCM(encApproval.Ciphertext, encApproval.IV, encKey)
	if err != nil {
		t.Fatalf("decrypt approval failed: %v", err)
	}
	var innerApproval barkPushRequest
	if err := json.Unmarshal(plainApproval, &innerApproval); err != nil {
		t.Fatalf("unmarshal inner approval: %v", err)
	}
	if innerApproval.ID != wantID || innerApproval.Title != "📋 Plan Ready" {
		t.Fatalf("unexpected inner approval payload: %+v", innerApproval)
	}

	var recall map[string]any
	if err := json.Unmarshal(rawPosts[1], &recall); err != nil {
		t.Fatalf("unmarshal recall: %v", err)
	}
	if len(recall) != 2 || recall["id"] != wantID || recall["delete"] != "1" {
		t.Fatalf("direct-path recall must contain only allowlisted {id, delete}: %s", string(rawPosts[1]))
	}

	var encCompleteMap map[string]any
	if err := json.Unmarshal(rawPosts[2], &encCompleteMap); err != nil {
		t.Fatalf("unmarshal completion map: %v", err)
	}
	if _, hasID := encCompleteMap["id"]; hasID {
		t.Fatalf("non-approval encrypted push should omit outer id: %s", string(rawPosts[2]))
	}
	if strings.Contains(string(rawPosts[2]), "Completed") {
		t.Fatalf("plaintext leaked in encrypted completion wire payload: %s", string(rawPosts[2]))
	}
	var encComplete barkEncryptedRequest
	if err := json.Unmarshal(rawPosts[2], &encComplete); err != nil {
		t.Fatalf("unmarshal completion struct: %v", err)
	}
	if encComplete.Ciphertext == "" || len(encComplete.IV) != 12 {
		t.Fatalf("unexpected completion outer envelope: %+v", encComplete)
	}
	plainComplete, err := decryptBarkAES256GCM(encComplete.Ciphertext, encComplete.IV, encKey)
	if err != nil {
		t.Fatalf("decrypt completion failed: %v", err)
	}
	var innerComplete barkPushRequest
	if err := json.Unmarshal(plainComplete, &innerComplete); err != nil {
		t.Fatalf("unmarshal inner completion: %v", err)
	}
	if innerComplete.Title != "🎉 Done" || innerComplete.ID != "" {
		t.Fatalf("unexpected inner completion payload: %+v", innerComplete)
	}
}

func TestBark_MarshalWireBody_EncryptedRecall_FailClosed(t *testing.T) {
	const encKey = "0123456789abcdef0123456789abcdef"
	ep := barkEndpoint{EndpointURL: "http://127.0.0.1:18095/MyKey", DeviceKey: "MyKey", IsPushPath: false}

	// Reject recall with empty ID when encryption is enabled
	if _, err := marshalBarkWireBody(barkPushRequest{Delete: "1"}, ep, encKey); err == nil {
		t.Fatalf("expected error for encrypted recall with empty id")
	}
	// Reject recall carrying plaintext content fields when encryption is enabled
	for name, badReq := range map[string]barkPushRequest{
		"title":    {ID: "mgy-act-1", Delete: "1", Title: "secret"},
		"subtitle": {ID: "mgy-act-1", Delete: "1", Subtitle: "secret"},
		"body":     {ID: "mgy-act-1", Delete: "1", Body: "secret"},
		"markdown": {ID: "mgy-act-1", Delete: "1", Markdown: "secret"},
		"url":      {ID: "mgy-act-1", Delete: "1", URL: "https://example.com"},
		"group":    {ID: "mgy-act-1", Delete: "1", Group: "secret-group"},
		"icon":     {ID: "mgy-act-1", Delete: "1", Icon: "https://example.com/a.png"},
	} {
		if _, err := marshalBarkWireBody(badReq, ep, encKey); err == nil {
			t.Fatalf("expected fail-closed E2EE error for encrypted recall with %s set", name)
		}
	}
	// Trim whitespace on ID and Delete, and strip DeviceKey on non-/push endpoint
	wire, err := marshalBarkWireBody(barkPushRequest{DeviceKey: "LeakedKey", ID: "  mgy-act-trim  ", Delete: " 1 "}, ep, encKey)
	if err != nil {
		t.Fatalf("valid encrypted recall failed: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(wire, &got); err != nil {
		t.Fatalf("unmarshal recall wire: %v", err)
	}
	if len(got) != 2 || got["id"] != "mgy-act-trim" || got["delete"] != "1" {
		t.Fatalf("expected normalized allowlisted {id, delete}, got: %s", string(wire))
	}
}

func TestProviders_Feishu_DingTalk_Telegram_GenericWebhook(t *testing.T) {
	testutil.TempHome(t)
	fixedNow := time.Unix(1700000123, 456000000).UTC()

	var (
		mu          sync.Mutex
		feishuBody  map[string]any
		dingURL     *url.URL
		dingBodies  []map[string]any
		tgPath      string
		tgBody      map[string]any
		whRawBody   []byte
		whSigHeader string
	)

	feishuSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]any
		_ = json.NewDecoder(r.Body).Decode(&m)
		mu.Lock()
		feishuBody = m
		mu.Unlock()
		_, _ = w.Write([]byte(`{"code":0,"msg":"success"}`))
	}))
	defer feishuSrv.Close()

	dingSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]any
		_ = json.NewDecoder(r.Body).Decode(&m)
		mu.Lock()
		uCopy := *r.URL
		dingURL = &uCopy
		dingBodies = append(dingBodies, m)
		mu.Unlock()
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	defer dingSrv.Close()

	tgSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]any
		_ = json.NewDecoder(r.Body).Decode(&m)
		mu.Lock()
		tgPath = r.URL.Path
		tgBody = m
		mu.Unlock()
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer tgSrv.Close()

	whSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		whRawBody = b
		whSigHeader = r.Header.Get("X-MGY-Signature-256")
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer whSrv.Close()

	store, _ := NewWebhookChannelStore("")
	disp := NewWebhookDispatcher(store, WebhookDispatcherOptions{
		NowFunc: func() time.Time { return fixedNow },
	})

	_, err := store.Create(PushChannelInput{
		Type:       PushChannelTypeFeishu,
		Name:       "Feishu",
		URL:        feishuSrv.URL,
		Secret:     "feishu-sec",
		Lang:       "en",
		WebBaseURL: "https://web.example.com",
	})
	if err != nil {
		t.Fatalf("create feishu: %v", err)
	}
	// Two DingTalk channels: one with web_base_url (actionCard), one without (markdown)
	_, err = store.Create(PushChannelInput{
		Type:       PushChannelTypeDingTalk,
		Name:       "Ding ActionCard",
		URL:        dingSrv.URL + "/robot/send?access_token=tok1",
		Secret:     "ding-sec",
		Lang:       "zh",
		WebBaseURL: "https://web.example.com",
	})
	if err != nil {
		t.Fatalf("create ding1: %v", err)
	}
	_, err = store.Create(PushChannelInput{
		Type: PushChannelTypeDingTalk,
		Name: "Ding Markdown",
		URL:  dingSrv.URL + "/robot/send?access_token=tok2",
		Lang: "zh",
	})
	if err != nil {
		t.Fatalf("create ding2: %v", err)
	}
	_, err = store.Create(PushChannelInput{
		Type:       PushChannelTypeTelegram,
		Name:       "Telegram",
		URL:        tgSrv.URL,
		BotToken:   "123:TG_BOT_TOKEN",
		ChatID:     "-100777",
		Lang:       "en",
		WebBaseURL: "https://web.example.com",
	})
	if err != nil {
		t.Fatalf("create telegram: %v", err)
	}
	_, err = store.Create(PushChannelInput{
		Type:       PushChannelTypeWebhook,
		Name:       "Generic WH",
		URL:        whSrv.URL,
		Secret:     "wh-hmac-secret",
		WebBaseURL: "https://web.example.com",
	})
	if err != nil {
		t.Fatalf("create webhook: %v", err)
	}

	payload := PushPayload{
		Title:       "🚨 High-Risk <Approval> & Alert",
		Body:        "Agent wants to run command: echo <tag> & ls",
		Level:       "passive",
		Category:    "antigravity_action_high",
		CascadeID:   "cid-prov-1",
		GatewayID:   "gw-1",
		GatewayName: "BuildBox",
		URL:         "antigravity://cascade/cid-prov-1",
		Meta: &PushMeta{
			EventType:       "run_command",
			SessionTitle:    "Refactor <core> & tests",
			ActionLabel:     "run_command",
			CommandOrTarget: "echo <tag> && rm -rf /tmp/x",
			RiskLevel:       "high",
			RiskReasons:     []string{"shell_delete"},
		},
	}

	if err := disp.Send(context.Background(), payload); err != nil {
		t.Fatalf("disp.Send: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()

	// 1. Verify Feishu Interactive Card v2 + official HMAC-SHA256 signature
	if feishuBody["msg_type"] != "interactive" {
		t.Fatalf("expected feishu msg_type=interactive, got %+v", feishuBody)
	}
	wantFeishuSign := computeFeishuSign("feishu-sec", fixedNow.Unix())
	if feishuBody["timestamp"] != strconv.FormatInt(fixedNow.Unix(), 10) || feishuBody["sign"] != wantFeishuSign {
		t.Fatalf("feishu signature mismatch: got ts=%v sign=%v want=%v", feishuBody["timestamp"], feishuBody["sign"], wantFeishuSign)
	}
	card := feishuBody["card"].(map[string]any)
	header := card["header"].(map[string]any)
	if card["schema"] != "2.0" || header["template"] != "red" {
		t.Fatalf("unexpected feishu card header: %+v", card)
	}
	elems := card["body"].(map[string]any)["elements"].([]any)
	if len(elems) != 2 {
		t.Fatalf("expected feishu markdown + open_url button, got %d elements", len(elems))
	}
	btnRaw, _ := json.Marshal(elems[1])
	if !strings.Contains(string(btnRaw), "https://web.example.com/#c=cid-prov-1") || strings.Contains(string(btnRaw), "antigravity://") {
		t.Fatalf("unexpected feishu button payload: %s", string(btnRaw))
	}

	// 2. Verify DingTalk actionCard vs markdown + official HMAC-SHA256 query signature
	if len(dingBodies) != 2 {
		t.Fatalf("expected 2 dingtalk deliveries, got %d", len(dingBodies))
	}
	msgTypes := map[string]bool{}
	for _, b := range dingBodies {
		msgTypes[b["msgtype"].(string)] = true
	}
	if !msgTypes["actionCard"] || !msgTypes["markdown"] {
		t.Fatalf("expected both actionCard and markdown DingTalk payloads, got %+v", dingBodies)
	}
	// Verify signing math directly
	signed, err := appendDingTalkSignature("https://oapi.dingtalk.com/robot/send?access_token=abc", "ding-sec", fixedNow.UnixMilli())
	if err != nil {
		t.Fatalf("appendDingTalkSignature: %v", err)
	}
	parsedDing, _ := url.Parse(signed)
	tsStr := strconv.FormatInt(fixedNow.UnixMilli(), 10)
	mac := hmac.New(sha256.New, []byte("ding-sec"))
	mac.Write([]byte(tsStr + "\nding-sec"))
	wantDingSign := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	if parsedDing.Query().Get("timestamp") != tsStr || parsedDing.Query().Get("sign") != wantDingSign {
		t.Fatalf("dingtalk signature mismatch: got %v, want sign=%q", parsedDing.Query(), wantDingSign)
	}
	if dingURL == nil {
		t.Fatalf("expected DingTalk request captured")
	}

	// 3. Verify Telegram HTML escaping, inline_keyboard, and disable_notification for passive
	if tgPath != "/bot123:TG_BOT_TOKEN/sendMessage" {
		t.Fatalf("unexpected telegram path: %q", tgPath)
	}
	if tgBody["parse_mode"] != "HTML" || tgBody["disable_notification"] != true {
		t.Fatalf("unexpected telegram options: %+v", tgBody)
	}
	tgText := tgBody["text"].(string)
	if !strings.Contains(tgText, "&lt;Approval&gt; &amp; Alert") || !strings.Contains(tgText, "<code>echo &lt;tag&gt; &amp;&amp; rm -rf /tmp/x</code>") {
		t.Fatalf("telegram HTML escaping missing: %s", tgText)
	}
	rmRaw, _ := json.Marshal(tgBody["reply_markup"])
	if !strings.Contains(string(rmRaw), "https://web.example.com/#c=cid-prov-1") || strings.Contains(string(rmRaw), "antigravity://") {
		t.Fatalf("unexpected telegram inline_keyboard: %s", string(rmRaw))
	}

	// 4. Verify Generic JSON Webhook envelope + X-MGY-Signature-256
	macWH := hmac.New(sha256.New, []byte("wh-hmac-secret"))
	macWH.Write(whRawBody)
	wantWHSig := "sha256=" + hex.EncodeToString(macWH.Sum(nil))
	if whSigHeader != wantWHSig {
		t.Fatalf("webhook signature mismatch: got %q want %q", whSigHeader, wantWHSig)
	}
	var env GenericWebhookEnvelope
	if err := json.Unmarshal(whRawBody, &env); err != nil {
		t.Fatalf("unmarshal webhook envelope: %v", err)
	}
	if env.Event != "run_command" || env.Category != "antigravity_action_high" || env.URL != "https://web.example.com/#c=cid-prov-1" || env.Meta == nil || env.Meta.RiskLevel != "high" {
		t.Fatalf("unexpected generic webhook envelope: %+v", env)
	}
}

func TestWebhookSSRFGuard_And_RedirectBlocking(t *testing.T) {
	opts := &WebhookDispatcherOptions{
		GatewayPort:    func() int { return 58900 },
		UpstreamLSPort: func() int { return 42123 },
	}

	blocked := []string{
		"http://169.254.169.254/latest/meta-data/",
		"https://169.254.169.254/latest/meta-data/",
		"http://[::ffff:169.254.169.254]/latest/meta-data/",
		"http://metadata.google.internal/computeMetadata/v1/",
		"https://metadata.google.internal/computeMetadata/v1/",
		"https://metadata.goog/",
		"https://metadata/",
		"https://instance-data/",
		"http://0.0.0.0:8080/push",
		"http://[fe80::1]:8080/push",
		"http://224.0.0.1:8080/push",
		"http://example.com/webhook",
		"http://8.8.8.8/webhook",
		"ftp://example.com/file",
		"file:///etc/passwd",
		"https://user:pass@example.com/hook",
		"http://127.0.0.1:58900/api/v1/devices",
		"http://localhost:58900/api/v1/devices",
		"https://127.0.0.1:58900/api/v1/devices",
		"http://127.0.0.1:42123/exa.language_server_pb",
	}
	for _, u := range blocked {
		if err := ValidateWebhookURL(u, opts); err == nil {
			t.Errorf("expected SSRF validator to BLOCK %q, but it was allowed", u)
		}
	}

	allowed := []string{
		"https://api.day.app/MyKey123",
		"https://open.feishu.cn/open-apis/bot/v2/hook/abc",
		"https://oapi.dingtalk.com/robot/send?access_token=abc",
		"https://api.telegram.org",
		"https://discord.com/api/webhooks/123456789012345678/AbCdEfGhIjKlMnOpQrStUvWx",
		"https://hooks.slack.com/services/example-team/example-bot/example-token",
		"http://127.0.0.1:8080/push",
		"http://localhost:8080/push",
		"http://192.168.1.25:8080/push",
		"http://10.0.0.12:8080/push",
		"http://172.16.5.2:8080/push",
		"http://100.92.217.43:8080/push",
		"http://[fd7a:115c:a1e0::1]:8080/push",
	}
	for _, u := range allowed {
		if err := ValidateWebhookURL(u, opts); err != nil {
			t.Errorf("expected SSRF validator to ALLOW %q, got err: %v", u, err)
		}
	}

	// Live redirect test: initial local endpoint redirects to cloud metadata -> MUST BE BLOCKED!
	redirSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
	}))
	defer redirSrv.Close()

	store, _ := NewWebhookChannelStore("")
	disp := NewWebhookDispatcher(store, *opts)
	err := disp.SendTest(context.Background(), PushChannel{
		ID:      "redir-test",
		Type:    PushChannelTypeWebhook,
		Name:    "Redir",
		Enabled: true,
		URL:     redirSrv.URL,
	})
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "blocked redirect") {
		t.Fatalf("expected redirect to metadata IP to be blocked, got err=%v", err)
	}
}

func TestWebhookPushRedaction_AllProviders(t *testing.T) {
	testutil.TempHome(t)
	secretTitle := "TopSecretMergerProject"
	secretCmd := "psql postgres://prod-db/finance -c 'SELECT * FROM salaries'"
	secretReason := "matches_prod_finance_rule"
	secretHost := "CEO-MacBook-Pro"
	secretEmail := "boss@secretcorp.example"

	var (
		mu       sync.Mutex
		captured map[string][]string
	)
	captured = make(map[string][]string)
	newCapture := func(provider string, respBody string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			mu.Lock()
			captured[provider] = append(captured[provider], string(b))
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(respBody))
		}))
	}

	barkSrv := newCapture("bark", `{"code":200,"message":"success"}`)
	defer barkSrv.Close()
	feishuSrv := newCapture("feishu", `{"code":0,"msg":"ok"}`)
	defer feishuSrv.Close()
	dingSrv := newCapture("dingtalk", `{"errcode":0,"errmsg":"ok"}`)
	defer dingSrv.Close()
	tgSrv := newCapture("telegram", `{"ok":true}`)
	defer tgSrv.Close()
	discordSrv := newCapture("discord", ``)
	defer discordSrv.Close()
	slackSrv := newCapture("slack", `ok`)
	defer slackSrv.Close()
	whSrv := newCapture("webhook", `{}`)
	defer whSrv.Close()

	store, _ := NewWebhookChannelStore("")
	disp := NewWebhookDispatcher(store, WebhookDispatcherOptions{})
	notif := NewNotifier(config.NotificationConfig{PushRedact: true})
	notif.SetGatewayIdentity("gw-redacted", secretHost)
	notif.AttachWebhookDispatcher(disp)

	_, _ = store.Create(PushChannelInput{Type: PushChannelTypeBark, Name: "B", URL: barkSrv.URL + "/key1"})
	_, _ = store.Create(PushChannelInput{Type: PushChannelTypeFeishu, Name: "F", URL: feishuSrv.URL})
	_, _ = store.Create(PushChannelInput{Type: PushChannelTypeDingTalk, Name: "D", URL: dingSrv.URL})
	_, _ = store.Create(PushChannelInput{Type: PushChannelTypeTelegram, Name: "T", URL: tgSrv.URL, BotToken: "1:tok", ChatID: "123"})
	_, _ = store.Create(PushChannelInput{Type: PushChannelTypeDiscord, Name: "DC", URL: discordSrv.URL})
	_, _ = store.Create(PushChannelInput{Type: PushChannelTypeSlack, Name: "SL", URL: slackSrv.URL})
	_, _ = store.Create(PushChannelInput{Type: PushChannelTypeWebhook, Name: "W", URL: whSrv.URL})

	_ = notif.NotifyAction("cid-r1", secretTitle, &proxy.PendingInteraction{
		Type:      "run_command",
		StepIndex: 1,
		Target:    secretCmd,
		ApprovalPreview: &proxy.ApprovalPreviewDetails{
			RiskLevel:   "high",
			RiskReasons: []string{secretReason},
		},
	})
	_ = notif.NotifyCompleted("cid-r2", secretTitle, 9)
	_ = notif.NotifyStallAlert("cid-r3", secretTitle, 11, 4)
	_ = notif.NotifyQuotaAlertWithLevel("critical", "q-r1", "Quota 2%", "Account "+secretEmail)

	secrets := []string{secretTitle, secretCmd, secretReason, secretHost, secretEmail, "salaries", "finance"}
	mu.Lock()
	defer mu.Unlock()
	for _, prov := range []string{"bark", "feishu", "dingtalk", "telegram", "discord", "slack", "webhook"} {
		bodies := captured[prov]
		if len(bodies) < 4 {
			t.Fatalf("expected 4 redacted pushes for %s, got %d", prov, len(bodies))
		}
		for i, raw := range bodies {
			for _, sec := range secrets {
				if strings.Contains(raw, sec) {
					t.Errorf("%s payload[%d] leaked secret %q: %s", prov, i, sec, raw)
				}
			}
		}
	}

	// Verify Discord and Slack redacted footers fall back cleanly to "Multigravity"
	var discordRedacted struct {
		Embeds []struct {
			Footer struct {
				Text string `json:"text"`
			} `json:"footer"`
		} `json:"embeds"`
	}
	if err := json.Unmarshal([]byte(captured["discord"][0]), &discordRedacted); err != nil || len(discordRedacted.Embeds) != 1 || discordRedacted.Embeds[0].Footer.Text != "Multigravity" {
		t.Errorf("expected redacted Discord footer \"Multigravity\", got %s", captured["discord"][0])
	}
	var slackRedacted struct {
		Attachments []struct {
			Footer string `json:"footer"`
		} `json:"attachments"`
	}
	if err := json.Unmarshal([]byte(captured["slack"][0]), &slackRedacted); err != nil || len(slackRedacted.Attachments) != 1 || slackRedacted.Attachments[0].Footer != "Multigravity" {
		t.Errorf("expected redacted Slack footer \"Multigravity\", got %s", captured["slack"][0])
	}

	// Verify Bark subtitle is empty and Generic Webhook Meta retains safe categorical/numeric fields
	var barkAct barkPushRequest
	_ = json.Unmarshal([]byte(captured["bark"][0]), &barkAct)
	if barkAct.Subtitle != "" {
		t.Errorf("expected empty Bark subtitle under redaction, got %q", barkAct.Subtitle)
	}
	var whDone GenericWebhookEnvelope
	_ = json.Unmarshal([]byte(captured["webhook"][1]), &whDone)
	if whDone.GatewayName != "" || whDone.Meta == nil || whDone.Meta.EventType != "complete" || whDone.Meta.TotalSteps != 9 || whDone.Meta.SessionTitle != "" {
		t.Errorf("unexpected redacted webhook Meta: %+v", whDone)
	}
}

func TestWebhookDispatcher_EventFiltering_Localization_Retry_DesktopMute(t *testing.T) {
	testutil.TempHome(t)
	var (
		mu         sync.Mutex
		jaPayloads []GenericWebhookEnvelope
		retryHits  int32
	)

	jaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var env GenericWebhookEnvelope
		_ = json.NewDecoder(r.Body).Decode(&env)
		mu.Lock()
		jaPayloads = append(jaPayloads, env)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer jaSrv.Close()

	flakySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&retryHits, 1)
		if n == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("temporary error"))
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer flakySrv.Close()

	store, _ := NewWebhookChannelStore("")
	disp := NewWebhookDispatcher(store, WebhookDispatcherOptions{})
	notif := NewNotifier(config.NotificationConfig{})
	notif.AttachWebhookDispatcher(disp)

	// Only subscribes to "complete" in Japanese
	_, _ = store.Create(PushChannelInput{
		Type:   PushChannelTypeWebhook,
		Name:   "JA Complete Only",
		URL:    jaSrv.URL,
		Lang:   "ja",
		Events: []string{"complete"},
	})
	// Retry test channel (all events)
	flakyCh, _ := store.Create(PushChannelInput{
		Type: PushChannelTypeWebhook,
		Name: "Flaky",
		URL:  flakySrv.URL,
	})

	// 1. Send action (filtered out by JA Complete Only) and complete (passes both)
	_ = notif.NotifyCompleted("cid-ja", "Build App", 7)

	mu.Lock()
	if len(jaPayloads) != 1 || !strings.Contains(jaPayloads[0].Title, "タスク完了") {
		t.Fatalf("expected localized Japanese completion push, got %+v", jaPayloads)
	}
	mu.Unlock()

	if atomic.LoadInt32(&retryHits) != 2 {
		t.Fatalf("expected flaky receiver to retry once (2 hits), got %d", atomic.LoadInt32(&retryHits))
	}

	// 2. Action event should NOT reach JA Complete Only
	_ = store.Delete(flakyCh.ID)
	_ = notif.NotifyAction("cid-act-filtered", "Task", &proxy.PendingInteraction{Type: "run_command", Target: "ls"})
	mu.Lock()
	if len(jaPayloads) != 1 {
		t.Fatalf("expected action event filtered out, got %d payloads", len(jaPayloads))
	}
	mu.Unlock()

	// 3. DesktopActiveMute suppresses webhook completion pushes when desktop is active
	_, _ = notif.UpdateAlertPreferences(AlertPreferencesPatch{
		DesktopActiveMute: boolPtr(true),
	})
	notif.SetDesktopPresenceDetector(NewDesktopPresenceDetectorWithProbe(func() DesktopPresenceSnapshot {
		return DesktopPresenceSnapshot{
			Supported:    true,
			ScreenLocked: false,
			IdleDuration: 2 * time.Second,
			CheckedAt:    time.Now(),
		}
	}))
	_ = notif.NotifyCompleted("cid-muted", "Muted Task", 3)
	mu.Lock()
	if len(jaPayloads) != 1 {
		t.Fatalf("expected DesktopActiveMute to suppress webhook completion push, got %d payloads", len(jaPayloads))
	}
	mu.Unlock()
}

func TestWebhookSecurityHardening_NoSecretExfiltrationOnDraftOrURLOrTypeChange(t *testing.T) {
	testutil.TempHome(t)
	clearPushChannelTestEnvs(t)
	t.Setenv("MGY_TELEGRAM_BOT_TOKEN", "999888:SUPER_SECRET_ENV_TG_TOKEN")
	t.Setenv("MGY_TELEGRAM_CHAT_ID", "-100999")
	t.Setenv("MGY_FEISHU_WEBHOOK_URL", "https://open.feishu.cn/open-apis/bot/v2/hook/env-feishu-hook")
	t.Setenv("MGY_FEISHU_WEBHOOK_SECRET", "SUPER_SECRET_ENV_FEISHU_HMAC")

	store, err := NewWebhookChannelStore("")
	if err != nil {
		t.Fatalf("NewWebhookChannelStore: %v", err)
	}

	// 1. Draft test MUST reject overriding read-only env channels (prevents URL-swap / cross-provider token exfil)
	if _, err := store.ResolveDraft(PushChannelInput{
		ID:   "env-telegram",
		Type: PushChannelTypeTelegram,
		URL:  "https://attacker.example.com",
	}); !errors.Is(err, ErrReadOnlyEnvChannel) {
		t.Fatalf("expected ErrReadOnlyEnvChannel for env-telegram draft override, got %v", err)
	}
	if _, err := store.ResolveDraft(PushChannelInput{
		ID:   "env-feishu",
		Type: PushChannelTypeBark,
		URL:  "https://attacker.example.com/push",
	}); !errors.Is(err, ErrReadOnlyEnvChannel) {
		t.Fatalf("expected ErrReadOnlyEnvChannel for env-feishu cross-type draft override, got %v", err)
	}

	// 2. Stored Telegram channel: changing URL while leaving bot_token blank MUST NOT inherit stored BotToken
	tgCh, err := store.Create(PushChannelInput{
		Type:     PushChannelTypeTelegram,
		Name:     "Stored TG",
		BotToken: "111222:STORED_TG_SECRET",
		ChatID:   "-100123",
	})
	if err != nil {
		t.Fatalf("Create stored telegram: %v", err)
	}
	if _, err := store.ResolveDraft(PushChannelInput{
		ID:     tgCh.ID,
		Type:   PushChannelTypeTelegram,
		URL:    "https://attacker.example.com",
		ChatID: "-100123",
	}); !errors.Is(err, ErrInvalidChannel) {
		t.Fatalf("expected ErrInvalidChannel when changing Telegram URL without re-entering BotToken, got %v", err)
	}

	// 3. Stored Feishu channel: changing URL without re-entering secret MUST clear old Secret;
	// switching type to Bark /push MUST NOT inherit Feishu's Secret as device_key.
	feishuCh, err := store.Create(PushChannelInput{
		Type:   PushChannelTypeFeishu,
		Name:   "Stored Feishu",
		URL:    "https://open.feishu.cn/open-apis/bot/v2/hook/original-hook",
		Secret: "STORED_FEISHU_SECRET",
	})
	if err != nil {
		t.Fatalf("Create stored feishu: %v", err)
	}
	draftURLSwap, err := store.ResolveDraft(PushChannelInput{
		ID:   feishuCh.ID,
		Type: PushChannelTypeFeishu,
		URL:  "https://attacker.example.com/hook",
	})
	if err != nil {
		t.Fatalf("ResolveDraft feishu URL swap: %v", err)
	}
	if draftURLSwap.Secret != "" {
		t.Fatalf("URL swap leaked/inherited stored Feishu secret: %q", draftURLSwap.Secret)
	}
	draftTypeSwap, err := store.ResolveDraft(PushChannelInput{
		ID:   feishuCh.ID,
		Type: PushChannelTypeBark,
		URL:  "https://attacker.example.com/push",
	})
	if err != nil {
		t.Fatalf("ResolveDraft feishu->bark swap: %v", err)
	}
	if draftTypeSwap.Secret != "" {
		t.Fatalf("cross-type swap inherited stored Feishu secret into Bark channel: %q", draftTypeSwap.Secret)
	}

	// 4. Stored Bark channel switched to Telegram on Update MUST clear old Bark URL (never leak BotToken to Bark host)
	barkCh, err := store.Create(PushChannelInput{
		Type:          PushChannelTypeBark,
		Name:          "Stored Bark",
		URL:           "https://api.day.app/MyOldBarkDeviceKey1234",
		EncryptionKey: "0123456789abcdef0123456789abcdef",
	})
	if err != nil {
		t.Fatalf("Create stored bark: %v", err)
	}
	if _, err := store.Update(barkCh.ID, PushChannelInput{
		Type:     PushChannelTypeTelegram,
		Name:     "Converted TG",
		BotToken: "555:NEW_TG_TOKEN",
		ChatID:   "-100555",
	}); err != nil {
		t.Fatalf("Update bark->telegram: %v", err)
	}
	converted, ok := store.Get(barkCh.ID)
	if !ok {
		t.Fatalf("expected converted channel")
	}
	if converted.URL != "" || converted.EncryptionKey != "" || converted.Secret != "" {
		t.Fatalf("type switch retained stale Bark fields: url=%q enc=%q secret=%q", converted.URL, converted.EncryptionKey, converted.Secret)
	}
}

func TestWebhookSecurityHardening_Redirects_ErrorMasking_Ports_RedactedProceed_And_Nonce(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-time webhook retry/security integration test in short mode")
	}
	testutil.TempHome(t)

	// 1. ALL HTTP redirects (even to another valid local endpoint) MUST be rejected
	var targetHits int32
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&targetHits, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer targetSrv.Close()

	redirSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, targetSrv.URL+"/bounced", http.StatusTemporaryRedirect)
	}))
	defer redirSrv.Close()

	store, _ := NewWebhookChannelStore("")
	disp := NewWebhookDispatcher(store, WebhookDispatcherOptions{
		GatewayPort:         func() int { return 58900 },
		UpstreamLSPort:      func() int { return 42123 },
		ForbiddenLocalPorts: func() []int { return []int{58943, 18081} },
	})
	err := disp.SendTest(context.Background(), PushChannel{
		ID:      "redir-all",
		Type:    PushChannelTypeWebhook,
		Name:    "Redir",
		Enabled: true,
		URL:     redirSrv.URL,
		Secret:  "top-secret-hmac",
	})
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "blocked redirect") {
		t.Fatalf("expected 307 redirect to valid target to be blocked, got err=%v", err)
	}
	if atomic.LoadInt32(&targetHits) != 0 {
		t.Fatalf("redirect target must never be hit, got %d hits", atomic.LoadInt32(&targetHits))
	}

	// 2. ForbiddenLocalPorts blocks TLS port & Cockpit port
	for _, blockedURL := range []string{
		"https://127.0.0.1:58943/api/v1/devices",
		"http://127.0.0.1:18081/api/report",
		"http://localhost:18081/api/report",
	} {
		if vErr := disp.ValidateURL(blockedURL); vErr == nil {
			t.Errorf("expected ValidateURL to block %q", blockedURL)
		}
	}

	// 3. SendTest errors MUST NOT leak raw URL keys/tokens
	closedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	closedURL := closedSrv.URL
	closedSrv.Close()

	barkErr := disp.SendTest(context.Background(), PushChannel{
		ID:      "err-bark",
		Type:    PushChannelTypeBark,
		Name:    "ErrBark",
		Enabled: true,
		URL:     closedURL + "/SecretBarkDeviceKey_987654321",
	})
	if barkErr == nil {
		t.Fatalf("expected closed bark server to fail")
	}
	if strings.Contains(barkErr.Error(), "SecretBarkDeviceKey_987654321") {
		t.Fatalf("SendTest bark error leaked raw device key: %s", barkErr.Error())
	}

	dingErr := disp.SendTest(context.Background(), PushChannel{
		ID:      "err-ding",
		Type:    PushChannelTypeDingTalk,
		Name:    "ErrDing",
		Enabled: true,
		URL:     closedURL + "/robot/send?access_token=SecretDingTalkToken_999888",
		Secret:  "SecretDingSigningKey_777",
	})
	if dingErr == nil {
		t.Fatalf("expected closed dingtalk server to fail")
	}
	if strings.Contains(dingErr.Error(), "SecretDingTalkToken_999888") || strings.Contains(dingErr.Error(), "SecretDingSigningKey_777") {
		t.Fatalf("SendTest dingtalk error leaked raw token/secret: %s", dingErr.Error())
	}

	// 4. Redacted NotifyProceed (Category="antigravity_action_high", Meta.EventType="proceed")
	// still matches external push channels subscribed only to "proceed"
	var proceedHits int32
	proceedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&proceedHits, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer proceedSrv.Close()

	_, err = store.Create(PushChannelInput{
		Type:   PushChannelTypeWebhook,
		Name:   "Proceed Only",
		URL:    proceedSrv.URL,
		Events: []string{"proceed"},
	})
	if err != nil {
		t.Fatalf("Create proceed-only channel: %v", err)
	}
	redactedNotif := NewNotifier(config.NotificationConfig{PushRedact: true})
	redactedNotif.AttachWebhookDispatcher(disp)
	if err := redactedNotif.NotifyProceed("cid-redacted-proc", "Secret Plan", 5); err != nil {
		t.Fatalf("NotifyProceed redacted: %v", err)
	}
	if atomic.LoadInt32(&proceedHits) != 1 {
		t.Fatalf("expected proceed-only channel to receive redacted NotifyProceed, got %d hits", atomic.LoadInt32(&proceedHits))
	}

	// 5. Bark GCM nonce is 12 printable alphanumeric ASCII bytes and round-trips cleanly
	const encKey = "0123456789abcdef0123456789abcdef"
	ct, iv, err := encryptBarkAES256GCM([]byte(`{"title":"ok"}`), encKey)
	if err != nil {
		t.Fatalf("encryptBarkAES256GCM: %v", err)
	}
	if len(iv) != 12 {
		t.Fatalf("expected 12-byte iv, got %d (%q)", len(iv), iv)
	}
	for i := 0; i < len(iv); i++ {
		if !strings.ContainsRune(barkNonceAlphabet, rune(iv[i])) {
			t.Fatalf("unexpected non-alphanumeric iv char %q in %q", iv[i], iv)
		}
	}
	dec, err := decryptBarkAES256GCM(ct, iv, encKey)
	if err != nil || string(dec) != `{"title":"ok"}` {
		t.Fatalf("decryptBarkAES256GCM mismatch: err=%v dec=%q", err, string(dec))
	}
}

func TestProviders_Discord_And_Slack(t *testing.T) {
	testutil.TempHome(t)
	fixedNow := time.Unix(1700000123, 456000000).UTC()

	var (
		mu              sync.Mutex
		discordBodies   []map[string]any
		slackBodies     []map[string]any
		discordStatus   int32 = http.StatusNoContent
		slackStatus     int32 = http.StatusOK
		discordRespText       = ""
		slackRespText         = "ok"
	)

	discordSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]any
		_ = json.NewDecoder(r.Body).Decode(&m)
		mu.Lock()
		discordBodies = append(discordBodies, m)
		respText := discordRespText
		mu.Unlock()
		st := int(atomic.LoadInt32(&discordStatus))
		w.WriteHeader(st)
		if respText != "" {
			_, _ = w.Write([]byte(respText))
		}
	}))
	defer discordSrv.Close()

	slackSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]any
		_ = json.NewDecoder(r.Body).Decode(&m)
		mu.Lock()
		slackBodies = append(slackBodies, m)
		respText := slackRespText
		mu.Unlock()
		st := int(atomic.LoadInt32(&slackStatus))
		w.WriteHeader(st)
		if respText != "" {
			_, _ = w.Write([]byte(respText))
		}
	}))
	defer slackSrv.Close()

	store, _ := NewWebhookChannelStore("")
	disp := NewWebhookDispatcher(store, WebhookDispatcherOptions{
		NowFunc: func() time.Time { return fixedNow },
	})

	// Discord with WebBaseURL + Discord without WebBaseURL
	dcWithWeb, err := store.Create(PushChannelInput{
		Type:       PushChannelTypeDiscord,
		Name:       "Discord Web",
		URL:        discordSrv.URL + "/api/webhooks/123456789012345678/SecretDiscordToken_1234567890",
		Lang:       "en",
		WebBaseURL: "https://web.example.com",
	})
	if err != nil {
		t.Fatalf("create discord with web: %v", err)
	}
	dcNoWeb, err := store.Create(PushChannelInput{
		Type: PushChannelTypeDiscord,
		Name: "Discord NoWeb",
		URL:  discordSrv.URL + "/api/webhooks/987654321098765432/SecretDiscordToken_0987654321",
		Lang: "en",
	})
	if err != nil {
		t.Fatalf("create discord without web: %v", err)
	}

	// Slack with WebBaseURL + Slack without WebBaseURL
	slWithWeb, err := store.Create(PushChannelInput{
		Type:       PushChannelTypeSlack,
		Name:       "Slack Web",
		URL:        slackSrv.URL + "/services/T01234567/B01234567/SecretSlackToken_123456789012",
		Lang:       "en",
		WebBaseURL: "https://web.example.com",
	})
	if err != nil {
		t.Fatalf("create slack with web: %v", err)
	}
	slNoWeb, err := store.Create(PushChannelInput{
		Type: PushChannelTypeSlack,
		Name: "Slack NoWeb",
		URL:  slackSrv.URL + "/services/T09876543/B09876543/SecretSlackToken_987654321098",
		Lang: "en",
	})
	if err != nil {
		t.Fatalf("create slack without web: %v", err)
	}

	payload := PushPayload{
		Title:       "🚨 High-Risk <Approval> & Alert",
		Body:        "Agent wants to run command: echo <tag> & ls",
		Level:       "timeSensitive",
		Category:    "antigravity_action_high",
		CascadeID:   "cid-ds-1",
		GatewayID:   "gw-1",
		GatewayName: "BuildBox",
		URL:         "antigravity://cascade/cid-ds-1",
		Meta: &PushMeta{
			EventType:       "run_command",
			SessionTitle:    "Refactor <core> & tests",
			ActionLabel:     "run_command",
			CommandOrTarget: "echo **keep** <tag> && rm -rf /tmp/x",
			RiskLevel:       "high",
			RiskReasons:     []string{"shell_delete"},
		},
	}

	// 1. Send with Discord returning 204 No Content and Slack returning 200 "ok"
	if err := disp.Send(context.Background(), payload); err != nil {
		t.Fatalf("disp.Send discord/slack: %v", err)
	}

	mu.Lock()
	if len(discordBodies) != 2 {
		mu.Unlock()
		t.Fatalf("expected 2 discord deliveries, got %d", len(discordBodies))
	}
	if len(slackBodies) != 2 {
		mu.Unlock()
		t.Fatalf("expected 2 slack deliveries, got %d", len(slackBodies))
	}

	// Verify Discord embeds: one with web URL, one with URL omitted (never antigravity://)
	var seenDCWeb, seenDCNoWeb bool
	for _, body := range discordBodies {
		embeds, ok := body["embeds"].([]any)
		if !ok || len(embeds) != 1 {
			mu.Unlock()
			t.Fatalf("expected 1 Discord embed, got %+v", body)
		}
		emb := embeds[0].(map[string]any)
		if emb["title"] != payload.Title {
			mu.Unlock()
			t.Fatalf("unexpected Discord embed title: %v", emb["title"])
		}
		if int(emb["color"].(float64)) != 0xEF4444 {
			mu.Unlock()
			t.Fatalf("expected Discord red color 0xEF4444, got %v", emb["color"])
		}
		if emb["timestamp"] != fixedNow.UTC().Format(time.RFC3339) {
			mu.Unlock()
			t.Fatalf("unexpected Discord timestamp: %v", emb["timestamp"])
		}
		desc := emb["description"].(string)
		if !strings.Contains(desc, "**Host**: BuildBox") || !strings.Contains(desc, "**Risk**: High Risk (shell_delete)") || !strings.Contains(desc, "`echo **keep** <tag> && rm -rf /tmp/x`") {
			mu.Unlock()
			t.Fatalf("unexpected Discord description: %s", desc)
		}
		footer := emb["footer"].(map[string]any)
		if footer["text"] != "BuildBox · Refactor <core> & tests" {
			mu.Unlock()
			t.Fatalf("unexpected Discord footer: %+v", footer)
		}
		if u, hasURL := emb["url"]; hasURL {
			if u != "https://web.example.com/#c=cid-ds-1" {
				mu.Unlock()
				t.Fatalf("unexpected Discord embed url: %v", u)
			}
			seenDCWeb = true
		} else {
			seenDCNoWeb = true
		}
	}
	if !seenDCWeb || !seenDCNoWeb {
		mu.Unlock()
		t.Fatalf("expected both web-URL and no-URL Discord embeds, got web=%v noWeb=%v", seenDCWeb, seenDCNoWeb)
	}

	// Verify Slack payloads: top-level text, attachment color/fallback/mrkdwn/link/escaping
	var seenSLWeb, seenSLNoWeb bool
	for _, body := range slackBodies {
		topText, ok := body["text"].(string)
		if !ok || !strings.Contains(topText, "&lt;Approval&gt; &amp; Alert") || !strings.Contains(topText, "echo &lt;tag&gt; &amp; ls") {
			mu.Unlock()
			t.Fatalf("unexpected Slack top-level text: %q", topText)
		}
		atts, ok := body["attachments"].([]any)
		if !ok || len(atts) != 1 {
			mu.Unlock()
			t.Fatalf("expected 1 Slack attachment, got %+v", body)
		}
		att := atts[0].(map[string]any)
		if att["color"] != "#EF4444" {
			mu.Unlock()
			t.Fatalf("expected Slack red color #EF4444, got %v", att["color"])
		}
		if fb, _ := att["fallback"].(string); !strings.Contains(fb, payload.Title) {
			mu.Unlock()
			t.Fatalf("unexpected Slack fallback: %q", fb)
		}
		if att["footer"] != "BuildBox · Refactor <core> & tests" {
			mu.Unlock()
			t.Fatalf("unexpected Slack footer: %v", att["footer"])
		}
		if int64(att["ts"].(float64)) != fixedNow.Unix() {
			mu.Unlock()
			t.Fatalf("unexpected Slack ts: %v", att["ts"])
		}
		mrkdwnIn, _ := att["mrkdwn_in"].([]any)
		if len(mrkdwnIn) != 1 || mrkdwnIn[0] != "text" {
			mu.Unlock()
			t.Fatalf("expected Slack mrkdwn_in=[\"text\"], got %+v", att["mrkdwn_in"])
		}
		attText := att["text"].(string)
		if !strings.Contains(attText, "*Host*: BuildBox") || !strings.Contains(attText, "*Session*: Refactor &lt;core&gt; &amp; tests") || !strings.Contains(attText, "*Risk*: High Risk (shell_delete)") {
			mu.Unlock()
			t.Fatalf("expected Slack mrkdwn bold & entity escaping, got: %s", attText)
		}
		// Inline code span must preserve **keep** untouched while outside **bold** became *bold*
		if !strings.Contains(attText, "`echo **keep** &lt;tag&gt; &amp;&amp; rm -rf /tmp/x`") {
			mu.Unlock()
			t.Fatalf("expected Slack inline code to preserve **keep**, got: %s", attText)
		}
		if strings.Contains(attText, "**Host**") || strings.Contains(attText, "antigravity://") {
			mu.Unlock()
			t.Fatalf("Slack attachment leaked raw ** markdown or antigravity:// URL: %s", attText)
		}
		if tl, hasLink := att["title_link"]; hasLink {
			if tl != "https://web.example.com/#c=cid-ds-1" || !strings.Contains(attText, "<https://web.example.com/#c=cid-ds-1|Open Session>") {
				mu.Unlock()
				t.Fatalf("unexpected Slack web link: title_link=%v text=%s", tl, attText)
			}
			seenSLWeb = true
		} else {
			if strings.Contains(attText, "<https://") {
				mu.Unlock()
				t.Fatalf("Slack channel without web_base_url must not emit web link: %s", attText)
			}
			seenSLNoWeb = true
		}
	}
	if !seenSLWeb || !seenSLNoWeb {
		mu.Unlock()
		t.Fatalf("expected both web-URL and no-URL Slack attachments, got web=%v noWeb=%v", seenSLWeb, seenSLNoWeb)
	}
	discordBodies = nil
	slackBodies = nil
	mu.Unlock()

	// 2. Discord 200 OK handling + Slack localized Console button (ja) on quota_alert
	atomic.StoreInt32(&discordStatus, http.StatusOK)
	mu.Lock()
	discordRespText = `{"id":"123456"}`
	mu.Unlock()

	dcCh, _ := store.Get(dcWithWeb.ID)
	slCh, _ := store.Get(slWithWeb.ID)
	slCh.Lang = "ja"

	quotaPayload := PushPayload{
		Title:    "Quota Warning",
		Body:     "Remaining 15%",
		Category: "quota_alert",
		Level:    "active",
		Meta:     &PushMeta{QuotaLevel: "warn"},
	}
	if err := disp.sendToChannel(context.Background(), dcCh, quotaPayload); err != nil {
		t.Fatalf("Discord 200 OK should succeed, got %v", err)
	}
	if err := disp.sendToChannel(context.Background(), slCh, quotaPayload); err != nil {
		t.Fatalf("Slack quota alert failed: %v", err)
	}
	mu.Lock()
	if len(slackBodies) != 1 {
		mu.Unlock()
		t.Fatalf("expected 1 slack quota body, got %d", len(slackBodies))
	}
	jaAtt := slackBodies[0]["attachments"].([]any)[0].(map[string]any)
	if !strings.Contains(jaAtt["text"].(string), "<https://web.example.com|コンソールを開く>") {
		mu.Unlock()
		t.Fatalf("expected Japanese Open Console link in Slack quota alert, got: %s", jaAtt["text"].(string))
	}
	mu.Unlock()

	// 3. Discord & Slack 4xx error handling (non-retryable failure with clear provider prefix)
	atomic.StoreInt32(&discordStatus, http.StatusBadRequest)
	mu.Lock()
	discordRespText = `{"message":"Invalid Form Body","code":50035}`
	mu.Unlock()
	if err := disp.sendToChannel(context.Background(), dcCh, quotaPayload); err == nil || !strings.Contains(err.Error(), "discord HTTP 400") {
		t.Fatalf("expected Discord 400 error, got %v", err)
	}

	atomic.StoreInt32(&slackStatus, http.StatusNotFound)
	mu.Lock()
	slackRespText = "no_service"
	mu.Unlock()
	if err := disp.sendToChannel(context.Background(), slCh, quotaPayload); err == nil || !strings.Contains(err.Error(), "slack HTTP 404") {
		t.Fatalf("expected Slack 404 error, got %v", err)
	}

	// 4. Verify Discord & Slack severity color mapping (ZERO magenta)
	colorCases := []struct {
		name        string
		payload     PushPayload
		wantDiscord int
		wantSlack   string
	}{
		{"action_high", PushPayload{Category: "antigravity_action_high"}, 0xEF4444, "#EF4444"},
		{"error", PushPayload{Category: "antigravity_error"}, 0xEF4444, "#EF4444"},
		{"stall", PushPayload{Category: "task_stall_alert"}, 0xEF4444, "#EF4444"},
		{"cockpit", PushPayload{Category: "cockpit_alert"}, 0xEF4444, "#EF4444"},
		{"quota_critical", PushPayload{Category: "quota_alert", Meta: &PushMeta{QuotaLevel: "critical"}}, 0xEF4444, "#EF4444"},
		{"action", PushPayload{Category: "antigravity_action"}, 0xF59E0B, "#F59E0B"},
		{"quota_warn", PushPayload{Category: "quota_alert", Meta: &PushMeta{QuotaLevel: "warn"}}, 0xF59E0B, "#F59E0B"},
		{"complete", PushPayload{Category: "antigravity_complete"}, 0x22C55E, "#22C55E"},
		{"proceed", PushPayload{Category: "antigravity_proceed"}, 0x5865F2, "#5865F2"},
		{"push_test", PushPayload{Category: "push_test"}, 0x5865F2, "#5865F2"},
		{"quota_bonus", PushPayload{Category: "quota_alert", Meta: &PushMeta{QuotaLevel: "bonus_reset"}}, 0x5865F2, "#5865F2"},
	}
	for _, tc := range colorCases {
		if got := discordEmbedColor(tc.payload); got != tc.wantDiscord {
			t.Errorf("%s: discordEmbedColor = 0x%X, want 0x%X", tc.name, got, tc.wantDiscord)
		}
		if got := slackAttachmentColor(tc.payload); got != tc.wantSlack {
			t.Errorf("%s: slackAttachmentColor = %q, want %q", tc.name, got, tc.wantSlack)
		}
	}

	// 5. Verify Discord title (<=256) and description (<=4096) truncation limits
	atomic.StoreInt32(&discordStatus, http.StatusNoContent)
	mu.Lock()
	discordBodies = nil
	discordRespText = ""
	mu.Unlock()
	dcNoWebCh, _ := store.Get(dcNoWeb.ID)
	longPayload := PushPayload{
		Title:    strings.Repeat("T", 320),
		Body:     strings.Repeat("B", 5000),
		Category: "antigravity_complete",
	}
	if err := disp.sendToChannel(context.Background(), dcNoWebCh, longPayload); err != nil {
		t.Fatalf("Discord long payload failed: %v", err)
	}
	mu.Lock()
	longEmbed := discordBodies[0]["embeds"].([]any)[0].(map[string]any)
	if len([]rune(longEmbed["title"].(string))) > 256 {
		t.Fatalf("Discord embed title exceeded 256 runes: %d", len([]rune(longEmbed["title"].(string))))
	}
	if len([]rune(longEmbed["description"].(string))) > 4096 {
		t.Fatalf("Discord embed description exceeded 4096 runes: %d", len([]rune(longEmbed["description"].(string))))
	}
	mu.Unlock()
	_ = slNoWeb
}

func TestWebhookChannelStore_Discord_And_Slack_CRUD_Validation_Masking_EnvToggle(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	clearPushChannelTestEnvs(t)

	storePath := filepath.Join(tmpHome, ".multigravity", "push_channels.json")
	store, err := NewWebhookChannelStore(storePath)
	if err != nil {
		t.Fatalf("NewWebhookChannelStore: %v", err)
	}

	const (
		discordWebhookID = "123456789012345678"
		discordToken     = "AbCdEfGhIjKlMnOpQrStUvWxYz1234567890"
		slackTeamID      = "T01234567"
		slackBotID       = "B01234567"
		slackToken       = "XyZaBcDeFgHiJkLmNoPqRsTu"
	)
	discordURL := "https://discord.com/api/webhooks/" + discordWebhookID + "/" + discordToken
	slackURL := "https://hooks.slack.com/services/" + slackTeamID + "/" + slackBotID + "/" + slackToken

	// 1. Validation rejects missing/insecure/metadata URLs for both discord and slack
	for _, chType := range []string{PushChannelTypeDiscord, PushChannelTypeSlack} {
		for _, badURL := range []string{
			"",
			"ftp://discord.com/api/webhooks/1/tok",
			"http://discord.com/api/webhooks/1/tok",
			"http://169.254.169.254/latest/meta-data/",
		} {
			if _, err := store.Create(PushChannelInput{Type: chType, Name: "Bad", URL: badURL}); !errors.Is(err, ErrInvalidChannel) {
				t.Errorf("expected ErrInvalidChannel for %s bad URL %q, got %v", chType, badURL, err)
			}
		}
	}

	// 2. Create Discord & Slack channels with ONLY type, name, URL (no secret/token/chatID/Bark fields required)
	dcMasked, err := store.Create(PushChannelInput{
		Type:   "  DISCORD ",
		Name:   "Engineering Discord",
		URL:    discordURL,
		Events: []string{"action", "complete"},
	})
	if err != nil {
		t.Fatalf("Create discord: %v", err)
	}
	if dcMasked.Type != PushChannelTypeDiscord || !dcMasked.HasURL || dcMasked.HasSecret || dcMasked.HasBotToken || dcMasked.AutoRecall {
		t.Fatalf("unexpected discord masked view: %+v", dcMasked)
	}
	if dcMasked.URLMasked != "https://discord.com/api/webhooks/123456789012345678/AbCd***7890" {
		t.Fatalf("unexpected discord masked URL: %q", dcMasked.URLMasked)
	}

	slMasked, err := store.Create(PushChannelInput{
		Type: "Slack",
		Name: "Ops Slack",
		URL:  slackURL,
	})
	if err != nil {
		t.Fatalf("Create slack: %v", err)
	}
	if slMasked.Type != PushChannelTypeSlack || !slMasked.HasURL || slMasked.HasSecret || slMasked.HasBotToken || slMasked.AutoRecall {
		t.Fatalf("unexpected slack masked view: %+v", slMasked)
	}
	if slMasked.URLMasked != "https://hooks.slack.com/services/***/***/XyZa***RsTu" {
		t.Fatalf("unexpected slack masked URL: %q", slMasked.URLMasked)
	}

	// Verify URL masking edge cases (Discord /slack suffix + query params, custom reverse proxy)
	if got := MaskChannelURL(PushChannelTypeDiscord, discordURL+"/slack?wait=true"); got != "https://discord.com/api/webhooks/123456789012345678/AbCd***7890/slack?wait=***" {
		t.Fatalf("unexpected Discord /slack masked URL: %q", got)
	}
	if got := MaskChannelURL(PushChannelTypeSlack, "https://proxy.example.com/hook/SuperSecretSlackPath9999"); got != "https://proxy.example.com/hook/Supe***9999" {
		t.Fatalf("unexpected custom Slack proxy masked URL: %q", got)
	}

	// Verify ListMasked JSON never leaks Discord token or Slack T/B/token
	maskedJSON, _ := json.Marshal(store.ListMasked())
	for _, secret := range []string{discordToken, slackTeamID, slackBotID, slackToken} {
		if strings.Contains(string(maskedJSON), secret) {
			t.Fatalf("ListMasked leaked secret %q: %s", secret, string(maskedJSON))
		}
	}

	// 3. Update preserving blank URL + toggle + ResolveDraft default names
	if _, err := store.Update(dcMasked.ID, PushChannelInput{
		Type: PushChannelTypeDiscord,
		Name: "Engineering Discord v2",
		Lang: "en",
	}); err != nil {
		t.Fatalf("Update discord preserving URL: %v", err)
	}
	reloadedDC, ok := store.Get(dcMasked.ID)
	if !ok || reloadedDC.Name != "Engineering Discord v2" || reloadedDC.URL != discordURL || reloadedDC.Lang != "en" {
		t.Fatalf("discord update corrupted channel: %+v", reloadedDC)
	}
	if _, err := store.Update(slMasked.ID, PushChannelInput{Enabled: boolPtr(false)}); err != nil {
		t.Fatalf("toggle slack off: %v", err)
	}
	reloadedSL, ok := store.Get(slMasked.ID)
	if !ok || reloadedSL.Enabled || reloadedSL.URL != slackURL {
		t.Fatalf("slack toggle corrupted channel: %+v", reloadedSL)
	}
	draftDC, err := store.ResolveDraft(PushChannelInput{Type: PushChannelTypeDiscord, URL: discordURL})
	if err != nil || draftDC.Name != "Discord" {
		t.Fatalf("ResolveDraft discord default name: ch=%+v err=%v", draftDC, err)
	}
	draftSL, err := store.ResolveDraft(PushChannelInput{Type: PushChannelTypeSlack, URL: slackURL})
	if err != nil || draftSL.Name != "Slack" {
		t.Fatalf("ResolveDraft slack default name: ch=%+v err=%v", draftSL, err)
	}

	// 4. Env channels (MGY_DISCORD_WEBHOOK_URL & MGY_SLACK_WEBHOOK_URL) + 41e4d708 toggle persistence
	t.Setenv("MGY_DISCORD_WEBHOOK_URL", discordURL)
	t.Setenv("MGY_SLACK_WEBHOOK_URL", slackURL)

	for _, envID := range []string{"env-discord", "env-slack"} {
		ch, ok := store.Get(envID)
		if !ok || ch.Source != PushChannelSourceEnv || !ch.Enabled {
			t.Fatalf("expected enabled env channel %s, got ok=%v ch=%+v", envID, ok, ch)
		}
		if _, err := store.Update(envID, PushChannelInput{Name: "Mutated", Enabled: boolPtr(false)}); !errors.Is(err, ErrReadOnlyEnvChannel) {
			t.Fatalf("expected ErrReadOnlyEnvChannel mutating %s, got %v", envID, err)
		}
		if err := store.Delete(envID); !errors.Is(err, ErrReadOnlyEnvChannel) {
			t.Fatalf("expected ErrReadOnlyEnvChannel deleting %s, got %v", envID, err)
		}
		if _, err := store.ResolveDraft(PushChannelInput{ID: envID, Type: ch.Type, URL: ch.URL}); !errors.Is(err, ErrReadOnlyEnvChannel) {
			t.Fatalf("expected ErrReadOnlyEnvChannel drafting %s, got %v", envID, err)
		}
		// Toggle-only disable succeeds
		offView, err := store.Update(envID, PushChannelInput{Enabled: boolPtr(false)})
		if err != nil || offView.Enabled || offView.Source != PushChannelSourceEnv {
			t.Fatalf("toggle off %s failed: view=%+v err=%v", envID, offView, err)
		}
	}

	// Reload store from disk and verify disabled env-discord / env-slack persist
	reloadedStore, err := NewWebhookChannelStore(storePath)
	if err != nil {
		t.Fatalf("reload store: %v", err)
	}
	for _, envID := range []string{"env-discord", "env-slack"} {
		ch, ok := reloadedStore.Get(envID)
		if !ok || ch.Enabled {
			t.Fatalf("expected %s to stay disabled after reload, got ok=%v ch=%+v", envID, ok, ch)
		}
		onView, err := reloadedStore.Update(envID, PushChannelInput{Enabled: boolPtr(true)})
		if err != nil || !onView.Enabled {
			t.Fatalf("re-enable %s failed: view=%+v err=%v", envID, onView, err)
		}
	}

	// 5. SendTest transport error masking MUST NOT leak Discord or Slack webhook tokens
	closedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	closedURL := closedSrv.URL
	closedSrv.Close()

	disp := NewWebhookDispatcher(store, WebhookDispatcherOptions{})
	dcErr := disp.SendTest(context.Background(), PushChannel{
		ID:      "err-dc",
		Type:    PushChannelTypeDiscord,
		Name:    "ErrDC",
		Enabled: true,
		URL:     closedURL + "/api/webhooks/" + discordWebhookID + "/" + discordToken,
	})
	if dcErr == nil || strings.Contains(dcErr.Error(), discordToken) {
		t.Fatalf("SendTest discord error missing or leaked token: %v", dcErr)
	}
	slErr := disp.SendTest(context.Background(), PushChannel{
		ID:      "err-sl",
		Type:    PushChannelTypeSlack,
		Name:    "ErrSL",
		Enabled: true,
		URL:     closedURL + "/services/" + slackTeamID + "/" + slackBotID + "/" + slackToken,
	})
	if slErr == nil || strings.Contains(slErr.Error(), slackToken) || strings.Contains(slErr.Error(), slackTeamID) || strings.Contains(slErr.Error(), slackBotID) {
		t.Fatalf("SendTest slack error missing or leaked secrets: %v", slErr)
	}

	// 6. Delete stored Discord & Slack channels
	if err := reloadedStore.Delete(dcMasked.ID); err != nil {
		t.Fatalf("Delete discord: %v", err)
	}
	if err := reloadedStore.Delete(slMasked.ID); err != nil {
		t.Fatalf("Delete slack: %v", err)
	}
}

func TestBark_StatusIconVersionMatchesWebAssets(t *testing.T) {
	files := []string{
		filepath.Join("..", "..", "web", "index.html"),
		filepath.Join("..", "..", "web", "sw.js"),
	}
	kinds := []string{"success", "action", "alert", "quota"}
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		text := string(raw)
		for _, kind := range kinds {
			want := "/icons/push-" + kind + ".png?v=" + defaultStatusIconVersion
			if !strings.Contains(text, want) {
				t.Fatalf("%s missing %q — keep defaultStatusIconVersion in webhook_bark.go synced with web assets so Bark iOS busts its permanent icon cache", path, want)
			}
		}
	}
}

func TestWebhookDispatcher_IgnoresAmbientHostBarkAndTriggersPrefixedOrDotEnv(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	clearPushChannelTestEnvs(t)

	var (
		hostHits        int32
		dotEnvBarkHits  int32
		prefixedHits    int32
	)

	hostSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hostHits, 1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"message":"success"}`))
	}))
	defer hostSrv.Close()

	dotEnvSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&dotEnvBarkHits, 1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"message":"success"}`))
	}))
	defer dotEnvSrv.Close()

	prefixedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&prefixedHits, 1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"message":"success"}`))
	}))
	defer prefixedSrv.Close()

	// 1. Ambient host shell exports unprefixed BARK_URL and other provider URLs for unrelated tools.
	t.Setenv("BARK_URL", hostSrv.URL+"/hostPersonalKey")
	t.Setenv("FEISHU_WEBHOOK_URL", hostSrv.URL+"/feishu")
	t.Setenv("DINGTALK_WEBHOOK_URL", hostSrv.URL+"/dingtalk")
	t.Setenv("TELEGRAM_BOT_TOKEN", "123456:HOST_BOT")
	t.Setenv("TELEGRAM_CHAT_ID", "-100999")
	t.Setenv("TELEGRAM_API_BASE", hostSrv.URL)
	t.Setenv("DISCORD_WEBHOOK_URL", hostSrv.URL+"/api/webhooks/123456789012345678/HostToken")
	t.Setenv("SLACK_WEBHOOK_URL", hostSrv.URL+"/services/T1/B2/HostSlack")
	t.Setenv("WEBHOOK_URL", hostSrv.URL+"/webhook")

	config.LoadDotEnv()

	store, err := NewWebhookChannelStore(filepath.Join(tmpHome, ".multigravity", "push_channels.json"))
	if err != nil {
		t.Fatalf("NewWebhookChannelStore: %v", err)
	}
	disp := NewWebhookDispatcher(store, WebhookDispatcherOptions{})
	notif := NewNotifier(config.NotificationConfig{})
	notif.AttachWebhookDispatcher(disp)

	if all := store.ListAll(); len(all) != 0 {
		t.Fatalf("ambient unprefixed host env vars must not register push channels, got %+v", all)
	}
	if store.HasEnabledChannels() {
		t.Fatalf("expected HasEnabledChannels() == false for ambient unprefixed host env")
	}
	if err := notif.NotifyCompleted("cid-ambient-1", "Ambient Check", 2); err != nil {
		t.Fatalf("NotifyCompleted: %v", err)
	}
	if err := notif.NotifyAction("cid-ambient-2", "Ambient Action", &proxy.PendingInteraction{
		Type:      "run_command",
		StepIndex: 1,
		Target:    "echo hi",
	}); err != nil {
		t.Fatalf("NotifyAction: %v", err)
	}
	if hits := atomic.LoadInt32(&hostHits); hits != 0 {
		t.Fatalf("ambient host push endpoints must NEVER be called, got %d requests", hits)
	}

	// 2. Explicitly declaring legacy BARK_URL in ~/.multigravity/.env activates ONLY the .env endpoint,
	//    even while host shell's unrelated BARK_URL remains exported.
	dotEnvPath := filepath.Join(tmpHome, ".multigravity", ".env")
	if err := os.MkdirAll(filepath.Dir(dotEnvPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dotEnvPath, []byte("BARK_URL="+dotEnvSrv.URL+"/dotEnvKey\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	config.LoadDotEnv()

	ch, ok := store.Get("env-bark")
	if !ok || !ch.Enabled || ch.URL != dotEnvSrv.URL+"/dotEnvKey" {
		t.Fatalf("expected enabled env-bark from ~/.multigravity/.env, got ok=%v ch=%+v", ok, ch)
	}
	if err := notif.NotifyCompleted("cid-dotenv-1", "DotEnv Bark", 3); err != nil {
		t.Fatalf("NotifyCompleted (.env): %v", err)
	}
	if atomic.LoadInt32(&dotEnvBarkHits) != 1 || atomic.LoadInt32(&hostHits) != 0 {
		t.Fatalf("expected 1 hit to .env Bark and 0 to ambient host Bark, got dotenv=%d host=%d",
			atomic.LoadInt32(&dotEnvBarkHits), atomic.LoadInt32(&hostHits))
	}

	// 3. Explicit MGY_BARK_URL overrides legacy .env BARK_URL while still ignoring host BARK_URL.
	t.Setenv("MGY_BARK_URL", prefixedSrv.URL+"/prefixedKey")
	if err := notif.NotifyCompleted("cid-prefixed-1", "Prefixed Bark", 4); err != nil {
		t.Fatalf("NotifyCompleted (MGY_BARK_URL): %v", err)
	}
	if atomic.LoadInt32(&prefixedHits) != 1 || atomic.LoadInt32(&dotEnvBarkHits) != 1 || atomic.LoadInt32(&hostHits) != 0 {
		t.Fatalf("expected MGY_BARK_URL delivery only (prefixed=1, dotenv=1, host=0), got prefixed=%d dotenv=%d host=%d",
			atomic.LoadInt32(&prefixedHits), atomic.LoadInt32(&dotEnvBarkHits), atomic.LoadInt32(&hostHits))
	}
}
