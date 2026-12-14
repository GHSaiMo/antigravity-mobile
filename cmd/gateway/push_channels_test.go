package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/notifier"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/internal/testutil"
	"antigravity-mobile/web"
)

func setupPushChannelsTestRouter(t *testing.T, trustLAN bool) (http.Handler, *auth.AuthStore, string) {
	t.Helper()
	tmpHome := testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ENV", "")
	t.Setenv("MULTIGRAVITY_LOAD_CWD_ENV", "")
	for _, k := range []string{
		"BARK_URL",
		"FEISHU_WEBHOOK_URL",
		"DINGTALK_WEBHOOK_URL",
		"TELEGRAM_BOT_TOKEN",
		"TELEGRAM_CHAT_ID",
		"DISCORD_WEBHOOK_URL",
		"SLACK_WEBHOOK_URL",
		"WEBHOOK_URL",
	} {
		t.Setenv(k, "")
		t.Setenv("MGY_"+k, "")
		t.Setenv("MULTIGRAVITY_"+k, "")
	}

	authStore, err := auth.NewAuthStore(filepath.Join(tmpHome, "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(authStore.Close)

	pairedToken := "mgy_test_paired_device_token_123456"
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   "paired-phone",
		DeviceName: "iPhone",
		Platform:   "ios",
		TokenHash:  auth.HashToken(pairedToken),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}

	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58900, false)
	t.Cleanup(authHandler.Close)

	insp := inspector.NewInspector(10 * time.Second)
	p := proxy.NewProxy(insp)

	notif := notifier.NewNotifier(config.NotificationConfig{})
	notif.SetGatewayIdentity("gw-api-test", "TestHost")
	chStore, err := notifier.NewWebhookChannelStore(filepath.Join(tmpHome, "push_channels.json"))
	if err != nil {
		t.Fatalf("NewWebhookChannelStore: %v", err)
	}
	disp := notifier.NewWebhookDispatcher(chStore, notifier.WebhookDispatcherOptions{
		GatewayPort: func() int { return 58900 },
	})
	notif.AttachWebhookDispatcher(disp)
	p.SetNotificationSink(notif)

	policy := auth.AuthPolicy{TrustLAN: trustLAN}
	router := buildRouter(authStore, authHandler, p, insp, time.Now(), web.Handler(), policy)
	return router, authStore, pairedToken
}

func TestPushChannelsRESTAPI_CRUD_Test_SSRF_And_LANRejection(t *testing.T) {
	router, _, pairedToken := setupPushChannelsTestRouter(t, true)

	var testHits int32
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&testHits, 1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"message":"success"}`))
	}))
	defer receiver.Close()

	doReq := func(method, path string, body any, bearer string, remoteAddr string) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Host = "192.168.1.10:58900"
		req.Header.Set("Content-Type", "application/json")
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		if remoteAddr != "" {
			req.RemoteAddr = remoteAddr
		} else {
			req.RemoteAddr = "192.168.1.42:54321"
		}
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		return rr
	}

	// 1. Verify embedded 4 status PNG icons are served cleanly via web.Handler() (both bare and ?v=2 cache-busted URLs)
	for _, icon := range []string{
		"/icons/push-success.png", "/icons/push-action.png", "/icons/push-alert.png", "/icons/push-quota.png",
		"/icons/push-success.png?v=2", "/icons/push-action.png?v=2", "/icons/push-alert.png?v=2", "/icons/push-quota.png?v=2",
	} {
		rec := doReq(http.MethodGet, icon, nil, pairedToken, "")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), "image/png") {
			t.Fatalf("expected 200 image/png for %s, got code=%d ct=%q", icon, rec.Code, rec.Header().Get("Content-Type"))
		}
	}

	// 2. GET /api/v1/push/channels returns empty array initially
	rec := doReq(http.MethodGet, "/api/v1/push/channels", nil, pairedToken, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"channels":[]`) {
		t.Fatalf("expected empty channels array, got %d %s", rec.Code, rec.Body.String())
	}

	// 3. Unpaired LAN client (lan-*) MUST get 403 on all mutating & test routes
	lanChecks := []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodPost, "/api/v1/push/channels", map[string]any{"type": "bark", "name": "X", "url": receiver.URL + "/k"}},
		{http.MethodPut, "/api/v1/push/channels/ch-1", map[string]any{"enabled": false}},
		{http.MethodDelete, "/api/v1/push/channels/ch-1", nil},
		{http.MethodPost, "/api/v1/push/channels/ch-1/test", nil},
		{http.MethodPost, "/api/v1/push/channels/test", map[string]any{"type": "bark", "url": receiver.URL + "/k"}},
	}
	for _, tc := range lanChecks {
		rr := doReq(tc.method, tc.path, tc.body, "", "192.168.1.99:40000")
		if rr.Code != http.StatusForbidden {
			t.Errorf("expected 403 for lan-* on %s %s, got %d body=%s", tc.method, tc.path, rr.Code, rr.Body.String())
		}
	}

	// 4. SSRF URLs rejected with 400 Bad Request
	for _, badURL := range []string{
		"http://169.254.169.254/latest/meta-data/",
		"http://example.com/hook",
		"http://127.0.0.1:58900/api/v1/devices",
	} {
		rr := doReq(http.MethodPost, "/api/v1/push/channels", map[string]any{
			"type": "webhook",
			"name": "Bad",
			"url":  badURL,
		}, pairedToken, "")
		if rr.Code != http.StatusBadRequest {
			t.Errorf("expected 400 for SSRF URL %q, got %d body=%s", badURL, rr.Code, rr.Body.String())
		}
	}

	// 5. Create channel via POST
	const secretKey = "0123456789abcdef0123456789abcdef"
	createRR := doReq(http.MethodPost, "/api/v1/push/channels", map[string]any{
		"type":           "bark",
		"name":           "Main Bark",
		"url":            receiver.URL + "/SuperSecretKey_99999",
		"encryption_key": secretKey,
		"events":         []string{"action", "complete"},
	}, pairedToken, "")
	if createRR.Code != http.StatusOK {
		t.Fatalf("POST create failed: %d %s", createRR.Code, createRR.Body.String())
	}
	if strings.Contains(createRR.Body.String(), "SuperSecretKey_99999") || strings.Contains(createRR.Body.String(), secretKey) {
		t.Fatalf("POST response leaked plaintext secrets: %s", createRR.Body.String())
	}
	var createResp struct {
		Channel notifier.MaskedPushChannel `json:"channel"`
	}
	if err := json.Unmarshal(createRR.Body.Bytes(), &createResp); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	chID := createResp.Channel.ID
	if chID == "" || !createResp.Channel.HasEncryptionKey || !createResp.Channel.HasURL {
		t.Fatalf("unexpected created channel: %+v", createResp.Channel)
	}

	// 6. PUT update preserving blank secret
	putRR := doReq(http.MethodPut, "/api/v1/push/channels/"+chID, map[string]any{
		"type": "bark",
		"name": "Main Bark Renamed",
	}, pairedToken, "")
	if putRR.Code != http.StatusOK {
		t.Fatalf("PUT update failed: %d %s", putRR.Code, putRR.Body.String())
	}
	var putResp struct {
		Channel notifier.MaskedPushChannel `json:"channel"`
	}
	_ = json.Unmarshal(putRR.Body.Bytes(), &putResp)
	if putResp.Channel.Name != "Main Bark Renamed" || !putResp.Channel.HasEncryptionKey || !putResp.Channel.HasURL {
		t.Fatalf("PUT did not preserve secrets: %+v", putResp.Channel)
	}

	// 7. POST /{id}/test delivers to mock receiver
	testRR := doReq(http.MethodPost, "/api/v1/push/channels/"+chID+"/test", nil, pairedToken, "")
	if testRR.Code != http.StatusOK || !strings.Contains(testRR.Body.String(), `"status":"ok"`) {
		t.Fatalf("POST /{id}/test failed: %d %s", testRR.Code, testRR.Body.String())
	}

	// 8. POST /test draft config merges stored secrets when id is supplied
	draftRR := doReq(http.MethodPost, "/api/v1/push/channels/test", map[string]any{
		"id":   chID,
		"type": "bark",
		"name": "Draft Preview",
	}, pairedToken, "")
	if draftRR.Code != http.StatusOK {
		t.Fatalf("POST /test draft with id failed: %d %s", draftRR.Code, draftRR.Body.String())
	}
	if atomic.LoadInt32(&testHits) != 2 {
		t.Fatalf("expected 2 live test deliveries, got %d", atomic.LoadInt32(&testHits))
	}

	// 9. Ambient unprefixed host BARK_URL is ignored (not exposed via GET and cannot be test-fired);
	//    prefixed MGY_WEBHOOK_URL is visible, supports toggle-only PUT, blocks config PUT/DELETE/draft /test (403), and allows /{id}/test (200).
	t.Setenv("BARK_URL", receiver.URL+"/ambient-host-bark")
	ambientList := doReq(http.MethodGet, "/api/v1/push/channels", nil, pairedToken, "")
	if ambientList.Code != http.StatusOK || strings.Contains(ambientList.Body.String(), `"env-bark"`) {
		t.Fatalf("ambient unprefixed BARK_URL must not appear in GET /api/v1/push/channels: %d %s", ambientList.Code, ambientList.Body.String())
	}
	ambientTest := doReq(http.MethodPost, "/api/v1/push/channels/env-bark/test", nil, pairedToken, "")
	if ambientTest.Code != http.StatusNotFound {
		t.Fatalf("ambient unprefixed BARK_URL must not be testable via /env-bark/test, got %d %s", ambientTest.Code, ambientTest.Body.String())
	}

	t.Setenv("MGY_WEBHOOK_URL", receiver.URL+"/env-hook")
	envMutateRR := doReq(http.MethodPut, "/api/v1/push/channels/env-webhook", map[string]any{
		"name":    "Renamed Env",
		"enabled": false,
	}, pairedToken, "")
	if envMutateRR.Code != http.StatusForbidden {
		t.Fatalf("expected 403 mutating env channel config, got %d %s", envMutateRR.Code, envMutateRR.Body.String())
	}
	envToggleOffRR := doReq(http.MethodPut, "/api/v1/push/channels/env-webhook", map[string]any{
		"enabled": false,
	}, pairedToken, "")
	if envToggleOffRR.Code != http.StatusOK || !strings.Contains(envToggleOffRR.Body.String(), `"enabled":false`) {
		t.Fatalf("expected 200 toggling env channel off, got %d %s", envToggleOffRR.Code, envToggleOffRR.Body.String())
	}
	envListAfterOff := doReq(http.MethodGet, "/api/v1/push/channels", nil, pairedToken, "")
	if envListAfterOff.Code != http.StatusOK || !strings.Contains(envListAfterOff.Body.String(), `"id":"env-webhook"`) || !strings.Contains(envListAfterOff.Body.String(), `"enabled":false`) {
		t.Fatalf("expected GET channels to reflect disabled env-webhook, got %d %s", envListAfterOff.Code, envListAfterOff.Body.String())
	}
	// Connectivity test still works even while disabled
	envTestRR := doReq(http.MethodPost, "/api/v1/push/channels/env-webhook/test", nil, pairedToken, "")
	if envTestRR.Code != http.StatusOK {
		t.Fatalf("expected 200 testing disabled env channel, got %d %s", envTestRR.Code, envTestRR.Body.String())
	}
	envToggleOnRR := doReq(http.MethodPut, "/api/v1/push/channels/env-webhook", map[string]any{
		"enabled": true,
	}, pairedToken, "")
	if envToggleOnRR.Code != http.StatusOK || !strings.Contains(envToggleOnRR.Body.String(), `"enabled":true`) {
		t.Fatalf("expected 200 toggling env channel back on, got %d %s", envToggleOnRR.Code, envToggleOnRR.Body.String())
	}
	envDelRR := doReq(http.MethodDelete, "/api/v1/push/channels/env-webhook", nil, pairedToken, "")
	if envDelRR.Code != http.StatusForbidden {
		t.Fatalf("expected 403 deleting env channel, got %d %s", envDelRR.Code, envDelRR.Body.String())
	}
	envDraftRR := doReq(http.MethodPost, "/api/v1/push/channels/test", map[string]any{
		"id":   "env-webhook",
		"type": "webhook",
		"url":  receiver.URL + "/evil",
	}, pairedToken, "")
	if envDraftRR.Code != http.StatusForbidden {
		t.Fatalf("expected 403 overriding env channel via /test draft, got %d %s", envDraftRR.Code, envDraftRR.Body.String())
	}

	// 10. DELETE stored channel succeeds
	delRR := doReq(http.MethodDelete, "/api/v1/push/channels/"+chID, nil, pairedToken, "")
	if delRR.Code != http.StatusOK || !strings.Contains(delRR.Body.String(), chID) {
		t.Fatalf("DELETE channel failed: %d %s", delRR.Code, delRR.Body.String())
	}

	// 11. GET/POST /api/v1/push/preferences exposes and updates mute_app_push_when_external_active
	prefsGet := doReq(http.MethodGet, "/api/v1/push/preferences", nil, pairedToken, "")
	if prefsGet.Code != http.StatusOK || !strings.Contains(prefsGet.Body.String(), `"mute_app_push_when_external_active":false`) {
		t.Fatalf("expected mute_app_push_when_external_active=false in GET preferences, got %d %s", prefsGet.Code, prefsGet.Body.String())
	}
	prefsLanPost := doReq(http.MethodPost, "/api/v1/push/preferences", map[string]any{
		"mute_app_push_when_external_active": true,
	}, "", "192.168.1.99:40000")
	if prefsLanPost.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for lan-* on POST /api/v1/push/preferences, got %d %s", prefsLanPost.Code, prefsLanPost.Body.String())
	}
	prefsPost := doReq(http.MethodPost, "/api/v1/push/preferences", map[string]any{
		"mute_app_push_when_external_active": true,
	}, pairedToken, "")
	if prefsPost.Code != http.StatusOK || !strings.Contains(prefsPost.Body.String(), `"mute_app_push_when_external_active":true`) {
		t.Fatalf("expected mute_app_push_when_external_active=true after POST, got %d %s", prefsPost.Code, prefsPost.Body.String())
	}
	prefsGetAfter := doReq(http.MethodGet, "/api/v1/push/preferences", nil, pairedToken, "")
	if prefsGetAfter.Code != http.StatusOK || !strings.Contains(prefsGetAfter.Body.String(), `"mute_app_push_when_external_active":true`) {
		t.Fatalf("expected mute_app_push_when_external_active=true on subsequent GET, got %d %s", prefsGetAfter.Code, prefsGetAfter.Body.String())
	}

	// 12. Native Discord (204 No Content) and Slack (200 "ok") REST CRUD + Test + Env Toggle
	var discordHits, slackHits int32
	discordSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&discordHits, 1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer discordSrv.Close()
	slackSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&slackHits, 1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer slackSrv.Close()

	const (
		dcRawTok = "SuperSecretDiscordWebhookToken_999"
		slRawTok = "SuperSecretSlackWebhookToken_888"
	)
	dcCreate := doReq(http.MethodPost, "/api/v1/push/channels", map[string]any{
		"type": "discord",
		"name": "Dev Discord",
		"url":  discordSrv.URL + "/api/webhooks/123456789012345678/" + dcRawTok,
	}, pairedToken, "")
	if dcCreate.Code != http.StatusOK || strings.Contains(dcCreate.Body.String(), dcRawTok) {
		t.Fatalf("POST discord failed or leaked token: %d %s", dcCreate.Code, dcCreate.Body.String())
	}
	var dcResp struct {
		Channel notifier.MaskedPushChannel `json:"channel"`
	}
	_ = json.Unmarshal(dcCreate.Body.Bytes(), &dcResp)
	if dcResp.Channel.Type != notifier.PushChannelTypeDiscord || !dcResp.Channel.HasURL {
		t.Fatalf("unexpected discord channel response: %+v", dcResp.Channel)
	}
	if rr := doReq(http.MethodPost, "/api/v1/push/channels/"+dcResp.Channel.ID+"/test", nil, pairedToken, ""); rr.Code != http.StatusOK {
		t.Fatalf("POST discord /{id}/test failed: %d %s", rr.Code, rr.Body.String())
	}
	if rr := doReq(http.MethodDelete, "/api/v1/push/channels/"+dcResp.Channel.ID, nil, pairedToken, ""); rr.Code != http.StatusOK {
		t.Fatalf("DELETE discord failed: %d %s", rr.Code, rr.Body.String())
	}

	slCreate := doReq(http.MethodPost, "/api/v1/push/channels", map[string]any{
		"type": "slack",
		"name": "Ops Slack",
		"url":  slackSrv.URL + "/services/T01234567/B01234567/" + slRawTok,
	}, pairedToken, "")
	if slCreate.Code != http.StatusOK || strings.Contains(slCreate.Body.String(), slRawTok) || strings.Contains(slCreate.Body.String(), "T01234567") {
		t.Fatalf("POST slack failed or leaked secrets: %d %s", slCreate.Code, slCreate.Body.String())
	}
	var slResp struct {
		Channel notifier.MaskedPushChannel `json:"channel"`
	}
	_ = json.Unmarshal(slCreate.Body.Bytes(), &slResp)
	if slResp.Channel.Type != notifier.PushChannelTypeSlack || !slResp.Channel.HasURL {
		t.Fatalf("unexpected slack channel response: %+v", slResp.Channel)
	}
	if rr := doReq(http.MethodPost, "/api/v1/push/channels/"+slResp.Channel.ID+"/test", nil, pairedToken, ""); rr.Code != http.StatusOK {
		t.Fatalf("POST slack /{id}/test failed: %d %s", rr.Code, rr.Body.String())
	}
	if rr := doReq(http.MethodDelete, "/api/v1/push/channels/"+slResp.Channel.ID, nil, pairedToken, ""); rr.Code != http.StatusOK {
		t.Fatalf("DELETE slack failed: %d %s", rr.Code, rr.Body.String())
	}
	if atomic.LoadInt32(&discordHits) != 1 || atomic.LoadInt32(&slackHits) != 1 {
		t.Fatalf("expected 1 discord & 1 slack live test hit, got discord=%d slack=%d", atomic.LoadInt32(&discordHits), atomic.LoadInt32(&slackHits))
	}

	// Env-configured Discord & Slack support toggle-only PUT while blocking config mutation
	t.Setenv("MGY_DISCORD_WEBHOOK_URL", discordSrv.URL+"/api/webhooks/123456789012345678/"+dcRawTok)
	t.Setenv("MGY_SLACK_WEBHOOK_URL", slackSrv.URL+"/services/T01234567/B01234567/"+slRawTok)
	for _, envID := range []string{"env-discord", "env-slack"} {
		if rr := doReq(http.MethodPut, "/api/v1/push/channels/"+envID, map[string]any{"enabled": false}, pairedToken, ""); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"enabled":false`) {
			t.Fatalf("toggle off %s failed: %d %s", envID, rr.Code, rr.Body.String())
		}
		if rr := doReq(http.MethodPut, "/api/v1/push/channels/"+envID, map[string]any{"name": "Illegal"}, pairedToken, ""); rr.Code != http.StatusForbidden {
			t.Fatalf("expected 403 mutating %s, got %d %s", envID, rr.Code, rr.Body.String())
		}
		if rr := doReq(http.MethodPut, "/api/v1/push/channels/"+envID, map[string]any{"enabled": true}, pairedToken, ""); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"enabled":true`) {
			t.Fatalf("toggle on %s failed: %d %s", envID, rr.Code, rr.Body.String())
		}
	}
}
