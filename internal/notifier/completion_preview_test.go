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
	if !strings.Contains(got, "Summary：") {
		t.Fatalf("expected cleaned heading with colon, got: %q", got)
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

func TestStripMarkdownForPush_CodeOnlyFallbackAndTruncation(t *testing.T) {
	codeOnly := "```bash\necho hello world\n```"
	got := stripMarkdownForPush(codeOnly)
	if !strings.Contains(got, "echo hello world") {
		t.Fatalf("expected code-only reply to fall back to code text, got: %q", got)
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
	tokEn := sampleHexToken("a1b2")
	tokZh := sampleHexToken("c3d4")
	if err := store.UpsertAlertToken("dev-en", "ios", tokEn, "production", nil, nil); err != nil {
		t.Fatalf("UpsertAlertToken(en): %v", err)
	}
	_ = store.UpdateLanguage("dev-en", i18n.LangEn)
	if err := store.UpsertAlertToken("dev-zh", "ios", tokZh, "production", nil, nil); err != nil {
		t.Fatalf("UpsertAlertToken(zh): %v", err)
	}
	_ = store.UpdateLanguage("dev-zh", i18n.LangZh)
	showLabel := true
	_ = store.UpdateGatewayLabel("dev-zh", &showLabel, "Mac Studio")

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
	if len(reqs) != 2 {
		mu.Unlock()
		t.Fatalf("expected 2 APNs requests, got %d", len(reqs))
	}
	byToken := map[string]APNsRelayAlertRequest{}
	for _, r := range reqs {
		byToken[r.DeviceToken] = r
	}
	mu.Unlock()

	if got := byToken[tokEn].Subtitle; got != "Task completed · 5 steps" {
		t.Fatalf("en APNs subtitle = %q, want %q", got, "Task completed · 5 steps")
	}
	if got := byToken[tokZh].Subtitle; got != "Mac Studio · 任务已完成 · 5 步" {
		t.Fatalf("zh multi-gw APNs subtitle = %q, want %q", got, "Mac Studio · 任务已完成 · 5 步")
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
