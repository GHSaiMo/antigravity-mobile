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

func TestWebhookChannelStore_CRUD_Masking_Perms_EnvMerge(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	t.Setenv("BARK_URL", "")
	t.Setenv("FEISHU_WEBHOOK_URL", "")
	t.Setenv("DINGTALK_WEBHOOK_URL", "")
	t.Setenv("TELEGRAM_BOT_TOKEN", "")
	t.Setenv("TELEGRAM_CHAT_ID", "")
	t.Setenv("WEBHOOK_URL", "")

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
	t.Setenv("WEBHOOK_URL", "https://hooks.example.com/env-hook")
	t.Setenv("WEBHOOK_SECRET", "env-secret-val")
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
	if actReq.Icon != "https://console.example.com/icons/push-alert.png" {
		t.Fatalf("expected push-alert.png from web_base_url, got %q", actReq.Icon)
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

	// Check completed (requests[4]) -> NO recall ID, push-success.png, glass sound
	doneReq := requests[4].Body
	if doneReq.ID != "" {
		t.Fatalf("completed push must NEVER set recall ID, got %q", doneReq.ID)
	}
	if doneReq.IsArchive != "1" || doneReq.Icon != "https://console.example.com/icons/push-success.png" || doneReq.Sound != "glass" {
		t.Fatalf("unexpected completed bark payload: %+v", doneReq)
	}

	// Check quota (requests[6]) -> push-quota.png, web_base_url without #c=
	quotaReq := requests[6].Body
	if quotaReq.Icon != "https://console.example.com/icons/push-quota.png" || quotaReq.URL != "https://console.example.com" {
		t.Fatalf("unexpected quota bark payload: %+v", quotaReq)
	}

	// Verify GitHub raw icon fallback when web_base_url and icon_url are empty
	chDefault := PushChannel{Type: PushChannelTypeBark}
	if got := resolveBarkIconURL(chDefault, "antigravity_action"); got != defaultStatusIconBaseURL+"/push-action.png" {
		t.Fatalf("expected GitHub raw fallback icon, got %q", got)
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
	if enc1.DeviceKey != "MyPushDeviceKey" || len(enc1.IV) != 12 || enc1.Ciphertext == "" {
		t.Fatalf("unexpected encrypted outer envelope: %+v", enc1)
	}
	plain1, err := decryptBarkAES256GCM(enc1.Ciphertext, enc1.IV, encKey)
	if err != nil {
		t.Fatalf("decryptBarkAES256GCM failed: %v", err)
	}
	var inner1 barkPushRequest
	if err := json.Unmarshal(plain1, &inner1); err != nil {
		t.Fatalf("unmarshal decrypted inner json: %v", err)
	}
	if inner1.Title != "⚠️ Confirm Command" || inner1.ID != barkRecallID("casc-enc-1") {
		t.Fatalf("unexpected decrypted inner bark payload: %+v", inner1)
	}

	// Check 2nd post: encrypted recall decrypts to {id, delete:"1"}
	var enc2 barkEncryptedRequest
	if err := json.Unmarshal(rawPosts[1], &enc2); err != nil {
		t.Fatalf("unmarshal recall outer json: %v", err)
	}
	plain2, err := decryptBarkAES256GCM(enc2.Ciphertext, enc2.IV, encKey)
	if err != nil {
		t.Fatalf("decrypt recall failed: %v", err)
	}
	var inner2 barkPushRequest
	if err := json.Unmarshal(plain2, &inner2); err != nil {
		t.Fatalf("unmarshal recall inner json: %v", err)
	}
	if inner2.ID != inner1.ID || inner2.Delete != "1" {
		t.Fatalf("unexpected decrypted recall payload: %+v", inner2)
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
	for _, prov := range []string{"bark", "feishu", "dingtalk", "telegram", "webhook"} {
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
	t.Setenv("TELEGRAM_BOT_TOKEN", "999888:SUPER_SECRET_ENV_TG_TOKEN")
	t.Setenv("TELEGRAM_CHAT_ID", "-100999")
	t.Setenv("FEISHU_WEBHOOK_URL", "https://open.feishu.cn/open-apis/bot/v2/hook/env-feishu-hook")
	t.Setenv("FEISHU_WEBHOOK_SECRET", "SUPER_SECRET_ENV_FEISHU_HMAC")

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
