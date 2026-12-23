package notifier

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/proxy"
)

type captureNotificationSender struct {
	mu       sync.Mutex
	payloads []PushPayload
}

func (c *captureNotificationSender) Send(_ context.Context, payload PushPayload) error {
	c.mu.Lock()
	c.payloads = append(c.payloads, payload)
	c.mu.Unlock()
	return nil
}

func TestStripMarkdownForPush(t *testing.T) {
	raw := `## Summary

- Updated [auth.go](file:///Users/dev/project/auth.go#L10-L20) with **single-flight** lock.
- Added regression tests (` + "`go test ./internal/auth`" + `).

` + "```go\nfunc secret() { _ = \"ghp_1234567890abcdefghijklmnopqrstuv\" }\n```" + `

<agent-embed src="file:///tmp/chart.html"></agent-embed>

| Module | Result |
| --- | --- |
| auth | PASS |

> [!NOTE]
> Token ghp_1234567890abcdefghijklmnopqrstuv must never leak.`

	got := stripMarkdownForPush(raw)
	if !strings.Contains(got, "Summary: ") {
		t.Fatalf("expected cleaned English heading with ASCII colon+space, got: %q", got)
	}
	if strings.Contains(got, "Summary：") {
		t.Fatalf("did not expect full-width Chinese colon after English heading, got: %q", got)
	}
	if !strings.Contains(got, "Updated auth.go with single-flight lock.") {
		t.Fatalf("expected stripped markdown link & bold text, got: %q", got)
	}
	if strings.Contains(got, "agent-embed") || strings.Contains(got, "file:///") || strings.Contains(got, "```") {
		t.Fatalf("expected embeds/links/fences stripped, got: %q", got)
	}
	if strings.Contains(got, "ghp_1234567890") {
		t.Fatalf("expected credential redacted by SanitizePushText, got: %q", got)
	}
	if !strings.Contains(got, "Module · Result") || !strings.Contains(got, "auth · PASS") {
		t.Fatalf("expected markdown table compacted, got: %q", got)
	}
}

func TestStripMarkdownForPush_HeadingPunctuationAndMultiLinePEM(t *testing.T) {
	// CJK (zh / zh-Hant / ja) headings use full-width colon; Korean & non-CJK headings use ": ".
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"zh", "## 总结\n已通过全部检查。", "总结：已通过全部检查。"},
		{"zh-Hant", "## 摘要\n已完成測試。", "摘要：已完成測試。"},
		{"ja", "## 概要\nすべてのテストが成功しました。", "概要：すべてのテストが成功しました。"},
		{"ja-kana", "## まとめ\nすべて完了しました。", "まとめ：すべて完了しました。"},
		{"ko", "## 요약\n모든 테스트를 통과했습니다.", "요약: 모든 테스트를 통과했습니다."},
		{"ar", "## ملخص\nاكتملت الاختبارات.", "ملخص: اكتملت الاختبارات."},
		{"ar-punct", "## هل انتهى؟\nنعم.", "هل انتهى؟ نعم."},
		{"en", "## Result\nAll green.", "Result: All green."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := stripMarkdownForPush(tc.raw); got != tc.want {
				t.Fatalf("stripMarkdownForPush(%s) = %q, want %q", tc.name, got, tc.want)
			}
		})
	}

	// Multi-line PEM private key exceeding the 8-line preview cap must be redacted intact.
	pemLines := []string{
		"-----BEGIN RSA PRIVATE KEY-----",
		"MIIEpAIBAAKCAQEA0000000000000001",
		"MIIEpAIBAAKCAQEA0000000000000002",
		"MIIEpAIBAAKCAQEA0000000000000003",
		"MIIEpAIBAAKCAQEA0000000000000004",
		"MIIEpAIBAAKCAQEA0000000000000005",
		"MIIEpAIBAAKCAQEA0000000000000006",
		"MIIEpAIBAAKCAQEA0000000000000007",
		"MIIEpAIBAAKCAQEA0000000000000008",
		"MIIEpAIBAAKCAQEA0000000000000009",
		"-----END RSA PRIVATE KEY-----",
	}
	pemOut := stripMarkdownForPush("Key:\n" + strings.Join(pemLines, "\n"))
	if strings.Contains(pemOut, "MIIEpAIBAAKCAQEA") || !strings.Contains(pemOut, "[PRIVATE KEY REDACTED]") {
		t.Fatalf("expected multi-line PEM block fully redacted, got: %q", pemOut)
	}

	// Credentials wrapped in inline markdown markers must still be masked on the second pass.
	wrappedSecret := stripMarkdownForPush("**password**: `SuperSecretValue999`")
	if strings.Contains(wrappedSecret, "SuperSecretValue999") {
		t.Fatalf("expected markdown-wrapped secret redacted, got: %q", wrappedSecret)
	}
}

func TestStripMarkdownForPush_CodeOnlyFallbackAndTruncation(t *testing.T) {
	codeOnly := "```bash\necho hello world\n```"
	got := stripMarkdownForPush(codeOnly)
	if got != "echo hello world" {
		t.Fatalf("expected code-only reply without fence language tag, got: %q", got)
	}

	tildeCodeOnly := "~~~python\nprint('ok')\n~~~"
	if gotTilde := stripMarkdownForPush(tildeCodeOnly); gotTilde != "print('ok')" {
		t.Fatalf("expected tilde code-only reply without fence tag, got: %q", gotTilde)
	}

	longText := strings.Repeat("Completed all verification checks across modules. ", 12)
	trunc := stripMarkdownForPush(longText)
	if len([]rune(trunc)) > maxCompletionPreviewRunes+3 {
		t.Fatalf("expected preview truncated around %d runes, got %d: %q", maxCompletionPreviewRunes, len([]rune(trunc)), trunc)
	}
}

func TestExtractLastAgentPreview_LatestTurnOnly(t *testing.T) {
	details := &proxy.TrajectoryDetails{
		AllMessages: []proxy.CascadeMessageItem{
			{Type: "user", Text: "First prompt"},
			{Type: "agent", Text: "Old answer from turn 1"},
			{Type: "user", Text: "Second prompt"},
			{Type: "assistant", Text: "**All checks passed** and service restarted cleanly."},
		},
	}
	got := extractLastAgentPreview(details)
	if got != "All checks passed and service restarted cleanly." {
		t.Fatalf("unexpected latest turn preview: %q", got)
	}

	// If latest turn has no agent reply yet, must not leak previous turn's answer.
	noReplyYet := &proxy.TrajectoryDetails{
		AllMessages: []proxy.CascadeMessageItem{
			{Type: "user", Text: "First prompt"},
			{Type: "agent", Text: "Old answer from turn 1"},
			{Type: "user", Text: "Second prompt"},
		},
	}
	if got := extractLastAgentPreview(noReplyYet); got != "" {
		t.Fatalf("expected empty preview when latest turn has no agent reply, got: %q", got)
	}
}

func TestNotifyCompletedWithPreview_DefaultOff(t *testing.T) {
	n := NewNotifier(config.NotificationConfig{
		Enabled: true,
	})
	cap := &captureNotificationSender{}
	n.AddSender(cap)

	if n.RichCompletionEnabled() {
		t.Fatal("expected RichCompletionEnabled() == false by default")
	}

	if err := n.NotifyCompletedWithPreview("cid-default", "Refactor OAuth Flow", 12, "Done refactoring OAuth."); err != nil {
		t.Fatalf("NotifyCompletedWithPreview: %v", err)
	}
	if len(cap.payloads) != 1 {
		t.Fatalf("expected 1 payload, got %d", len(cap.payloads))
	}
	p := cap.payloads[0]
	if p.Subtitle != "" || p.LocalizeSubtitle != nil {
		t.Fatalf("expected no subtitle when default off, got subtitle=%q localize=%v", p.Subtitle, p.LocalizeSubtitle != nil)
	}
	enTitle, enBody := p.Localize(i18n.LangEn)
	if enTitle != msgTitleCompletedFor(i18n.LangEn) {
		t.Fatalf("expected classic completed title, got %q", enTitle)
	}
	if !strings.Contains(enBody, "Refactor OAuth Flow") || strings.Contains(enBody, "Done refactoring OAuth") {
		t.Fatalf("expected classic completed body without reply preview, got %q", enBody)
	}
}

func TestNotifyCompletedWithPreview_RichOptInAndStrictRedactPrecedence(t *testing.T) {
	// 1. Opt-in ON with PushRedact=false -> rich title + localized subtitle + cleaned preview body.
	nRich := NewNotifier(config.NotificationConfig{
		Enabled:            true,
		PushRichCompletion: true,
		PushRedact:         false,
	})
	capRich := &captureNotificationSender{}
	nRich.AddSender(capRich)

	if !nRich.RichCompletionEnabled() {
		t.Fatal("expected RichCompletionEnabled() == true when opt-in enabled and PushRedact=false")
	}

	if err := nRich.NotifyCompletedWithPreview("cid-rich", "Fix Auth Race", 8, "**Fixed** the token lock and passed all unit tests."); err != nil {
		t.Fatalf("NotifyCompletedWithPreview (rich): %v", err)
	}
	if len(capRich.payloads) != 1 {
		t.Fatalf("expected 1 payload, got %d", len(capRich.payloads))
	}
	p := capRich.payloads[0]
	enTitle, enBody := p.Localize(i18n.LangEn)
	if enTitle != "Fix Auth Race" {
		t.Fatalf("rich title = %q, want %q", enTitle, "Fix Auth Race")
	}
	if enBody != "Fixed the token lock and passed all unit tests." {
		t.Fatalf("rich body = %q", enBody)
	}
	if p.LocalizeSubtitle == nil {
		t.Fatal("expected LocalizeSubtitle to be set in rich mode")
	}
	if got := p.LocalizeSubtitle(i18n.LangEn); got != "Task completed · 8 steps" {
		t.Fatalf("en subtitle = %q, want %q", got, "Task completed · 8 steps")
	}
	if got := p.LocalizeSubtitle(i18n.LangZh); got != "任务已完成 · 8 步" {
		t.Fatalf("zh subtitle = %q, want %q", got, "任务已完成 · 8 步")
	}
	if got := p.LocalizeSubtitle(i18n.LangPl); got != "Zadanie ukończone · 8 kroków" {
		t.Fatalf("pl subtitle = %q, want %q", got, "Zadanie ukończone · 8 kroków")
	}
	// Verify all 20 locales produce non-empty subtitles without raw placeholders.
	for _, loc := range i18n.AllLocales() {
		sub := p.LocalizeSubtitle(loc)
		if strings.TrimSpace(sub) == "" || strings.Contains(sub, "{p1}") {
			t.Fatalf("invalid rich subtitle for locale %s: %q", loc, sub)
		}
	}

	// 2. Fallback when title & preview are empty.
	if err := nRich.NotifyCompletedWithPreview("cid-rich-empty", MsgUntitledSession, 0, ""); err != nil {
		t.Fatalf("NotifyCompletedWithPreview (empty): %v", err)
	}
	pEmpty := capRich.payloads[1]
	fbTitle, fbBody := pEmpty.Localize(i18n.LangEn)
	if fbTitle != "Antigravity Task Completed" {
		t.Fatalf("fallback title = %q", fbTitle)
	}
	if fbBody != msgRedactedCompletedBodyFor(i18n.LangEn, 0) {
		t.Fatalf("fallback body = %q", fbBody)
	}
	if got := pEmpty.LocalizeSubtitle(i18n.LangEn); got != "Task completed" {
		t.Fatalf("0-step subtitle = %q, want %q", got, "Task completed")
	}

	// 3. Strict PushRedact=true MUST override PushRichCompletion=true (never leak title or reply).
	nRedacted := NewNotifier(config.NotificationConfig{
		Enabled:            true,
		PushRichCompletion: true,
		PushRedact:         true,
	})
	capRedacted := &captureNotificationSender{}
	nRedacted.AddSender(capRedacted)

	if nRedacted.RichCompletionEnabled() {
		t.Fatal("expected RichCompletionEnabled() == false when PushRedact=true")
	}

	if err := nRedacted.NotifyCompletedWithPreview("cid-secret", "Confidential Merger Plan", 9, "Offer price is $500M."); err != nil {
		t.Fatalf("NotifyCompletedWithPreview (redacted): %v", err)
	}
	pRed := capRedacted.payloads[0]
	if pRed.Subtitle != "" || pRed.LocalizeSubtitle != nil {
		t.Fatalf("redacted push must not carry rich subtitle, got %q", pRed.Subtitle)
	}
	rTitle, rBody := pRed.Localize(i18n.LangEn)
	if strings.Contains(rTitle, "Confidential") || strings.Contains(rBody, "Confidential") || strings.Contains(rBody, "500M") {
		t.Fatalf("redacted push leaked sensitive content: title=%q body=%q", rTitle, rBody)
	}
}

func TestAPNsRichCompletionSubtitleLocalizationAndGatewayLabel(t *testing.T) {
	var (
		mu   sync.Mutex
		reqs []APNsRelayAlertRequest
	)
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req APNsRelayAlertRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err == nil {
			mu.Lock()
			reqs = append(reqs, req)
			mu.Unlock()
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer relay.Close()

	store, err := NewPushDeviceStore(filepath.Join(t.TempDir(), "push_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	locales := i18n.AllLocales()
	tokenByLoc := make(map[string]string, len(locales))
	for idx, loc := range locales {
		devID := "dev-" + loc
		tok := sampleHexToken(fmt.Sprintf("%04x", idx+1))
		tokenByLoc[loc] = tok
		if err := store.UpsertAlertToken(devID, "ios", tok, "production", nil, nil); err != nil {
			t.Fatalf("UpsertAlertToken(%s): %v", loc, err)
		}
		_ = store.UpdateLanguage(devID, loc)
	}
	showLabel := true
	_ = store.UpdateGatewayLabel("dev-"+i18n.LangZh, &showLabel, "Mac Studio")

	client := NewAPNsRelayClient(relay.URL, store)
	payload := PushPayload{
		Title:       "Fix Auth Race",
		Subtitle:    "Task completed · 5 steps",
		Body:        "All tests green.",
		Category:    "antigravity_complete",
		CascadeID:   "cid-apns-1",
		GatewayID:   "gw-1",
		GatewayName: "Mac Studio",
		Localize: func(lang string) (string, string) {
			return "Fix Auth Race", "All tests green."
		},
		LocalizeSubtitle: func(lang string) string {
			return msgRichCompletedSubtitleFor(lang, 5)
		},
	}
	if err := client.Send(context.Background(), payload); err != nil {
		t.Fatalf("APNs Send: %v", err)
	}

	mu.Lock()
	if len(reqs) != len(locales) {
		mu.Unlock()
		t.Fatalf("expected %d APNs requests, got %d", len(locales), len(reqs))
	}
	byToken := map[string]APNsRelayAlertRequest{}
	for _, r := range reqs {
		byToken[r.DeviceToken] = r
	}
	mu.Unlock()

	for _, loc := range locales {
		want := truncateString(msgRichCompletedSubtitleFor(loc, 5), 64)
		if loc == i18n.LangZh {
			want = truncateString("Mac Studio · "+msgRichCompletedSubtitleFor(loc, 5), 64)
		}
		if got := byToken[tokenByLoc[loc]].Subtitle; got != want {
			t.Fatalf("APNs subtitle[%s] = %q, want %q", loc, got, want)
		}
	}

	// With redact enabled on APNs client, subtitle must be stripped completely.
	mu.Lock()
	reqs = nil
	mu.Unlock()
	client.SetRedact(true)
	if err := client.Send(context.Background(), payload); err != nil {
		t.Fatalf("APNs Send (redacted): %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, r := range reqs {
		if r.Subtitle != "" {
			t.Fatalf("expected empty APNs subtitle under redact, got %q", r.Subtitle)
		}
	}
}

func TestBuildBarkSubtitle_RichCompletionAvoidsDuplicateTitle(t *testing.T) {
	payload := PushPayload{
		Title:       "Fix Auth Race",
		Subtitle:    "Task completed · 6 steps",
		Body:        "All unit tests passed.",
		GatewayName: "Workstation",
		Meta: &PushMeta{
			EventType:    "complete",
			SessionTitle: "Fix Auth Race",
			TotalSteps:   6,
		},
	}
	if got := buildBarkSubtitle(payload, false); got != "Workstation · Task completed · 6 steps" {
		t.Fatalf("buildBarkSubtitle (rich) = %q", got)
	}
	if got := buildBarkSubtitle(payload, true); got != "" {
		t.Fatalf("buildBarkSubtitle (redacted) = %q, want empty", got)
	}
}

func TestRichCompletion_All20LocalesCatalogAndPlurals(t *testing.T) {
	locales := i18n.AllLocales()
	if len(locales) != 20 {
		t.Fatalf("expected 20 locales, got %d", len(locales))
	}
	for _, loc := range locales {
		fb := msgRichCompletedFallbackTitleFor(loc)
		if strings.TrimSpace(fb) == "" {
			t.Fatalf("empty fallback title for %s", loc)
		}
		for _, steps := range []int{0, 1, 2, 3, 5, 11, 21} {
			sub := msgRichCompletedSubtitleFor(loc, steps)
			if strings.TrimSpace(sub) == "" || strings.Contains(sub, "{p1}") {
				t.Fatalf("invalid rich subtitle for %s (steps=%d): %q", loc, steps, sub)
			}
		}
	}
	if got := msgRichCompletedSubtitleFor(i18n.LangPl, 1); got != "Zadanie ukończone · 1 krok" {
		t.Fatalf("pl 1 step = %q", got)
	}
	if got := msgRichCompletedSubtitleFor(i18n.LangPl, 2); got != "Zadanie ukończone · 2 kroki" {
		t.Fatalf("pl 2 steps = %q", got)
	}
	if got := msgRichCompletedSubtitleFor(i18n.LangUk, 1); got != "Завдання виконано · 1 крок" {
		t.Fatalf("uk 1 step = %q", got)
	}
	if got := msgRichCompletedSubtitleFor(i18n.LangUk, 3); got != "Завдання виконано · 3 кроки" {
		t.Fatalf("uk 3 steps = %q", got)
	}
	if got := msgRichCompletedSubtitleFor(i18n.LangAr, 2); got != "اكتملت المهمة · خطوتان" {
		t.Fatalf("ar 2 steps = %q", got)
	}
	if got := msgRichCompletedSubtitleFor(i18n.LangHe, 2); got != "המשימה הושלמה · שני שלבים" {
		t.Fatalf("he 2 steps = %q", got)
	}
}

func TestFCMRichCompletionSubtitle_All20LocalesAndRedact(t *testing.T) {
	var (
		mu        sync.Mutex
		relayReqs []FCMRelayRequest
	)
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req FCMRelayRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err == nil {
			mu.Lock()
			relayReqs = append(relayReqs, req)
			mu.Unlock()
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"status":200}`))
	}))
	defer relay.Close()

	store, err := NewPushDeviceStore(filepath.Join(t.TempDir(), "push_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}

	locales := i18n.AllLocales()
	tokenByLoc := make(map[string]string, len(locales))
	for _, loc := range locales {
		devID := "android-" + loc
		tok := "fcm-tok-" + loc
		tokenByLoc[loc] = tok
		if err := store.UpsertFCMToken(devID, tok, loc, nil); err != nil {
			t.Fatalf("UpsertFCMToken(%s): %v", loc, err)
		}
	}
	// Enable multi-gateway label on zh device to verify host + localized subtitle composition.
	showLabel := true
	if err := store.UpdateGatewayLabel("android-"+i18n.LangZh, &showLabel, "Mac Studio"); err != nil {
		t.Fatalf("UpdateGatewayLabel(zh): %v", err)
	}

	client := NewFCMClient(config.NotificationConfig{
		FCMEnabled:  true,
		FCMRelayURL: relay.URL,
	})
	client.SetPushStore(store)

	payload := PushPayload{
		Title:       "Fix Auth Race",
		Subtitle:    msgRichCompletedSubtitleFor(i18n.LangEn, 5),
		Body:        "All tests green.",
		Category:    "antigravity_complete",
		CascadeID:   "cid-fcm-20",
		GatewayID:   "gw-1",
		GatewayName: "Mac Studio",
		Localize: func(lang string) (string, string) {
			return "Fix Auth Race", "All tests green."
		},
		LocalizeSubtitle: func(lang string) string {
			return msgRichCompletedSubtitleFor(lang, 5)
		},
	}

	if err := client.Send(context.Background(), payload); err != nil {
		t.Fatalf("FCM relay Send: %v", err)
	}

	mu.Lock()
	if len(relayReqs) != len(locales) {
		mu.Unlock()
		t.Fatalf("expected %d FCM relay requests, got %d", len(locales), len(relayReqs))
	}
	byToken := make(map[string]FCMRelayRequest, len(relayReqs))
	for _, r := range relayReqs {
		byToken[r.DeviceToken] = r
	}
	mu.Unlock()

	for _, loc := range locales {
		req, ok := byToken[tokenByLoc[loc]]
		if !ok {
			t.Fatalf("missing FCM relay request for locale %s", loc)
		}
		want := truncateString(msgRichCompletedSubtitleFor(loc, 5), 64)
		if loc == i18n.LangZh {
			want = truncateString("Mac Studio · "+msgRichCompletedSubtitleFor(loc, 5), 64)
		}
		if got := req.Data["gatewayLabel"]; got != want {
			t.Fatalf("FCM relay gatewayLabel[%s] = %q, want %q", loc, got, want)
		}
	}

	// Under redact=true, FCM must strip gatewayLabel / subtitle completely.
	mu.Lock()
	relayReqs = nil
	mu.Unlock()
	client.SetRedact(true)
	if err := client.Send(context.Background(), payload); err != nil {
		t.Fatalf("FCM relay Send (redacted): %v", err)
	}
	mu.Lock()
	for _, r := range relayReqs {
		if got := r.Data["gatewayLabel"]; got != "" {
			mu.Unlock()
			t.Fatalf("expected empty FCM gatewayLabel under redact, got %q", got)
		}
	}
	mu.Unlock()

	// Also verify legacy direct FCM mode (sendOne) applies the same subtitle label logic.
	var legacyGot FCMPayload
	legacySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&legacyGot)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":1}`))
	}))
	defer legacySrv.Close()

	legacyClient := NewFCMClient(config.NotificationConfig{
		FCMEnabled:     true,
		FCMEndpoint:    legacySrv.URL,
		FCMServerKey:   "legacy-key",
		FCMDeviceToken: "legacy-tok-ja",
	})
	legacyClient.SetDeviceLang(i18n.LangJa)
	if err := legacyClient.Send(context.Background(), payload); err != nil {
		t.Fatalf("FCM legacy Send: %v", err)
	}
	if got, want := legacyGot.Data["gatewayLabel"], msgRichCompletedSubtitleFor(i18n.LangJa, 5); got != want {
		t.Fatalf("FCM legacy gatewayLabel[ja] = %q, want %q", got, want)
	}
}

func TestWebhookDispatcherRichCompletionSubtitle_All20LocalesAndRedact(t *testing.T) {
	store, err := NewWebhookChannelStore(filepath.Join(t.TempDir(), "push_channels.json"))
	if err != nil {
		t.Fatalf("NewWebhookChannelStore: %v", err)
	}
	d := NewWebhookDispatcher(store, WebhookDispatcherOptions{})
	payload := PushPayload{
		Title:       "Fix Auth Race",
		Subtitle:    msgRichCompletedSubtitleFor(i18n.LangEn, 4),
		Body:        "All tests green.",
		Category:    "antigravity_complete",
		GatewayName: "Workstation",
		Meta: &PushMeta{
			EventType:    "complete",
			SessionTitle: "Fix Auth Race",
			TotalSteps:   4,
		},
		Localize: func(lang string) (string, string) {
			return "Fix Auth Race", "All tests green."
		},
		LocalizeSubtitle: func(lang string) string {
			return msgRichCompletedSubtitleFor(lang, 4)
		},
	}

	for _, loc := range i18n.AllLocales() {
		out, resolvedLang := d.prepareChannelPayload(PushChannel{Lang: loc}, payload)
		if resolvedLang != loc {
			t.Fatalf("resolvedLang = %q, want %q", resolvedLang, loc)
		}
		wantSub := msgRichCompletedSubtitleFor(loc, 4)
		if out.Subtitle != wantSub {
			t.Fatalf("webhook subtitle[%s] = %q, want %q", loc, out.Subtitle, wantSub)
		}
		barkSub := buildBarkSubtitle(out, false)
		if strings.Contains(barkSub, "Fix Auth Race") || !strings.Contains(barkSub, wantSub) {
			t.Fatalf("bark subtitle[%s] = %q, want host + %q without duplicate title", loc, barkSub, wantSub)
		}
	}

	d.SetRedact(true)
	outRed, _ := d.prepareChannelPayload(PushChannel{Lang: i18n.LangJa}, payload)
	if outRed.Subtitle != "" {
		t.Fatalf("expected empty webhook subtitle under redact, got %q", outRed.Subtitle)
	}
}

func TestNotifierCentralRedactionAndSubtitleSanitization(t *testing.T) {
	// 1. Unredacted dispatch still sanitizes credentials embedded in Subtitle.
	nPlain := NewNotifier(config.NotificationConfig{Enabled: true})
	capPlain := &captureNotificationSender{}
	nPlain.AddSender(capPlain)
	if err := nPlain.sendToAll(context.Background(), PushPayload{
		Title:    "Done",
		Subtitle: "Bearer ghp_1234567890abcdefghijklmnopqrstuv",
		Body:     "ok",
		Category: "antigravity_complete",
	}); err != nil {
		t.Fatalf("sendToAll(plain): %v", err)
	}
	if strings.Contains(capPlain.payloads[0].Subtitle, "ghp_1234567890") {
		t.Fatalf("expected preparePayloadForDispatch to sanitize Subtitle, got %q", capPlain.payloads[0].Subtitle)
	}

	// 2. Redacted Notifier clears Subtitle & LocalizeSubtitle centrally in both sendToAll and DispatchForwardedPush.
	nRedacted := NewNotifier(config.NotificationConfig{Enabled: true, PushRedact: true})
	capRedacted := &captureNotificationSender{}
	nRedacted.AddSender(capRedacted)

	richForwarded := PushPayload{
		Title:    "Secret Project",
		Subtitle: "Task completed · 9 steps",
		Body:     "Secret final answer",
		Category: "antigravity_complete",
		Meta:     &PushMeta{EventType: "complete", SessionTitle: "Secret Project", TotalSteps: 9},
		LocalizeSubtitle: func(lang string) string {
			return msgRichCompletedSubtitleFor(lang, 9)
		},
	}
	if err := nRedacted.DispatchForwardedPush(context.Background(), richForwarded); err != nil {
		t.Fatalf("DispatchForwardedPush(redacted): %v", err)
	}
	if err := nRedacted.sendToAll(context.Background(), richForwarded); err != nil {
		t.Fatalf("sendToAll(redacted): %v", err)
	}
	if len(capRedacted.payloads) != 2 {
		t.Fatalf("expected 2 captured redacted payloads, got %d", len(capRedacted.payloads))
	}
	for i, got := range capRedacted.payloads {
		if got.Subtitle != "" || got.LocalizeSubtitle != nil {
			t.Fatalf("payload[%d] leaked Subtitle/LocalizeSubtitle under PushRedact=true: subtitle=%q fn=%v", i, got.Subtitle, got.LocalizeSubtitle != nil)
		}
	}
}

func TestNotifyCompletedPreCleanedDoesNotDoubleStrip(t *testing.T) {
	n := NewNotifier(config.NotificationConfig{
		Enabled:            true,
		PushRichCompletion: true,
	})
	cap := &captureNotificationSender{}
	n.AddSender(cap)

	// Already-cleaned code preview starting with "# " must not be stripped a second time.
	if err := n.notifyCompletedWithPreview("cid-preclean", "CLI Script", 3, "# exported flag -v", true); err != nil {
		t.Fatalf("notifyCompletedWithPreview: %v", err)
	}
	if len(cap.payloads) != 1 {
		t.Fatalf("expected 1 payload, got %d", len(cap.payloads))
	}
	if got := cap.payloads[0].Body; got != "# exported flag -v" {
		t.Fatalf("pre-cleaned preview was mutated: %q", got)
	}
}
