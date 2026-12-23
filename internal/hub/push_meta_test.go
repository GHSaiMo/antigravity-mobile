package hub

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/notifier"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/internal/testutil"
)

func TestHubForwardedPushPreservesPushMeta(t *testing.T) {
	testutil.TempHome(t)

	sender := newCaptureSender()
	hubNotif := notifier.NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	hubNotif.SetGatewayIdentity("hub-meta-gw", "HubCentral")

	h, err := NewHub(Options{
		HubID:            "hub-meta-gw",
		HubName:          "HubCentral",
		DataDir:          t.TempDir(),
		Secret:           "meta-cluster-secret",
		DisableDiscovery: true,
		Notifier:         hubNotif,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	hubSrv := httptest.NewServer(withTestHubAuth(h.WrapHandler(http.NewServeMux())))
	defer hubSrv.Close()

	nodeNotif := notifier.NewNotifier(config.NotificationConfig{})
	nodeAgent, err := NewNodeAgent(NodeAgentOptions{
		DataDir:          t.TempDir(),
		NodeName:         "Linux-Worker",
		AdvertiseBaseURL: "http://127.0.0.1:58999",
		HubURL:           hubSrv.URL,
		HubSecret:        "meta-cluster-secret",
		DisableDiscovery: true,
		Notifier:         nodeNotif,
	})
	if err != nil {
		t.Fatalf("NewNodeAgent: %v", err)
	}
	if err := nodeAgent.RegisterWithHub(context.Background(), hubSrv.URL); err != nil {
		t.Fatalf("RegisterWithHub: %v", err)
	}

	if err := nodeNotif.NotifyAction("cid-meta-1", "API Migration", &proxy.PendingInteraction{
		Type:      "run_command",
		StepIndex: 2,
		Target:    "go test ./...",
		ApprovalPreview: &proxy.ApprovalPreviewDetails{
			RiskLevel:   "high",
			RiskReasons: []string{"test_reason"},
		},
	}); err != nil {
		t.Fatalf("node NotifyAction: %v", err)
	}

	select {
	case got := <-sender.ch:
		if got.Meta == nil {
			t.Fatalf("expected Hub forwarded PushPayload to preserve Meta, got nil")
		}
		if got.Meta.EventType != "run_command" || got.Meta.SessionTitle != "API Migration" || got.Meta.CommandOrTarget != "go test ./..." || got.Meta.RiskLevel != "high" {
			t.Fatalf("unexpected forwarded PushMeta: %+v", got.Meta)
		}
		if got.GatewayName != "Linux-Worker" {
			t.Fatalf("expected forwarded GatewayName=Linux-Worker, got %q", got.GatewayName)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for forwarded push with Meta")
	}
}

func TestHubForwardedPushPreservesRichCompletionSubtitle(t *testing.T) {
	testutil.TempHome(t)

	sender := newCaptureSender()
	hubNotif := notifier.NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	hubNotif.SetGatewayIdentity("hub-rich-gw", "HubCentral")

	h, err := NewHub(Options{
		HubID:            "hub-rich-gw",
		HubName:          "HubCentral",
		DataDir:          t.TempDir(),
		Secret:           "rich-cluster-secret",
		DisableDiscovery: true,
		Notifier:         hubNotif,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	hubSrv := httptest.NewServer(withTestHubAuth(h.WrapHandler(http.NewServeMux())))
	defer hubSrv.Close()

	nodeNotif := notifier.NewNotifier(config.NotificationConfig{
		PushRichCompletion: true,
	})
	nodeAgent, err := NewNodeAgent(NodeAgentOptions{
		DataDir:          t.TempDir(),
		NodeName:         "Build-Node",
		AdvertiseBaseURL: "http://127.0.0.1:58998",
		HubURL:           hubSrv.URL,
		HubSecret:        "rich-cluster-secret",
		DisableDiscovery: true,
		Notifier:         nodeNotif,
	})
	if err != nil {
		t.Fatalf("NewNodeAgent: %v", err)
	}
	if err := nodeAgent.RegisterWithHub(context.Background(), hubSrv.URL); err != nil {
		t.Fatalf("RegisterWithHub: %v", err)
	}

	if err := nodeNotif.NotifyCompletedWithPreview("cid-rich-hub-1", "Compile Release", 7, "All 42 unit tests passed."); err != nil {
		t.Fatalf("node NotifyCompletedWithPreview: %v", err)
	}

	select {
	case got := <-sender.ch:
		if got.Subtitle == "" {
			t.Fatalf("expected Hub forwarded PushPayload to preserve Subtitle, got empty")
		}
		if got.LocalizeSubtitle == nil {
			t.Fatalf("expected Hub forwarded PushPayload to preserve LocalizeSubtitle")
		}
		if subEn := got.LocalizeSubtitle(i18n.LangEn); subEn != "Task completed · 7 steps" {
			t.Fatalf("forwarded en subtitle = %q, want %q", subEn, "Task completed · 7 steps")
		}
		if subZh := got.LocalizeSubtitle(i18n.LangZh); subZh != "任务已完成 · 7 步" {
			t.Fatalf("forwarded zh subtitle = %q, want %q", subZh, "任务已完成 · 7 步")
		}
		for _, loc := range i18n.AllLocales() {
			sub := got.LocalizeSubtitle(loc)
			if sub == "" {
				t.Fatalf("forwarded LAN subtitle missing for locale %s", loc)
			}
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for forwarded rich completion push")
	}
}

func TestHubVirtualCLINodeForwardsRichCompletionSubtitleAll20Locales(t *testing.T) {
	testutil.TempHome(t)

	sender := newCaptureSender()
	hubNotif := notifier.NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	hubNotif.SetGatewayIdentity("hub-dual-gw", "LocalHub")

	h, err := NewHub(Options{
		HubID:            "hub-dual-gw",
		HubName:          "LocalHub",
		DataDir:          t.TempDir(),
		Secret:           "dual-secret",
		DisableDiscovery: true,
		LocalDualMode:    true,
		Notifier:         hubNotif,
		VirtualNodes: []VirtualNodeSpec{
			{
				ID:      LocalCLINodeID,
				Name:    "CLI",
				Handler: http.NewServeMux(),
			},
		},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	cliNotif := notifier.NewNotifier(config.NotificationConfig{
		Enabled:            false,
		PushRichCompletion: true,
	})
	h.AttachVirtualNodeNotifier(LocalCLINodeID, nil, cliNotif)

	if err := cliNotif.NotifyCompletedWithPreview("cli-rich-1", "CLI Build Task", 6, "Built all binaries cleanly."); err != nil {
		t.Fatalf("cliNotif.NotifyCompletedWithPreview: %v", err)
	}

	select {
	case got := <-sender.ch:
		if got.Subtitle == "" {
			t.Fatalf("expected virtual CLI forwarded PushPayload to preserve Subtitle, got empty")
		}
		if got.LocalizeSubtitle == nil {
			t.Fatalf("expected virtual CLI forwarded PushPayload to preserve LocalizeSubtitle")
		}
		if subEn := got.LocalizeSubtitle(i18n.LangEn); subEn != "Task completed · 6 steps" {
			t.Fatalf("virtual CLI en subtitle = %q, want %q", subEn, "Task completed · 6 steps")
		}
		if subJa := got.LocalizeSubtitle(i18n.LangJa); subJa != "タスク完了 · 6 ステップ" {
			t.Fatalf("virtual CLI ja subtitle = %q, want %q", subJa, "タスク完了 · 6 ステップ")
		}
		for _, loc := range i18n.AllLocales() {
			if sub := got.LocalizeSubtitle(loc); sub == "" {
				t.Fatalf("virtual CLI forwarded subtitle missing for locale %s", loc)
			}
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for virtual CLI rich completion push")
	}
}

func TestHubRedactedStripsForwardedRichCompletionSubtitle(t *testing.T) {
	testutil.TempHome(t)

	sender := newCaptureSender()
	hubNotif := notifier.NewNotifierWithSender(config.NotificationConfig{
		Enabled:    true,
		PushRedact: true,
	}, sender)
	hubNotif.SetGatewayIdentity("hub-redact-gw", "RedactedHub")

	h, err := NewHub(Options{
		HubID:            "hub-redact-gw",
		HubName:          "RedactedHub",
		DataDir:          t.TempDir(),
		Secret:           "redact-cluster-secret",
		DisableDiscovery: true,
		Notifier:         hubNotif,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	hubSrv := httptest.NewServer(withTestHubAuth(h.WrapHandler(http.NewServeMux())))
	defer hubSrv.Close()

	nodeNotif := notifier.NewNotifier(config.NotificationConfig{
		PushRichCompletion: true,
		PushRedact:         false,
	})
	nodeAgent, err := NewNodeAgent(NodeAgentOptions{
		DataDir:          t.TempDir(),
		NodeName:         "Unredacted-Node",
		AdvertiseBaseURL: "http://127.0.0.1:58997",
		HubURL:           hubSrv.URL,
		HubSecret:        "redact-cluster-secret",
		DisableDiscovery: true,
		Notifier:         nodeNotif,
	})
	if err != nil {
		t.Fatalf("NewNodeAgent: %v", err)
	}
	if err := nodeAgent.RegisterWithHub(context.Background(), hubSrv.URL); err != nil {
		t.Fatalf("RegisterWithHub: %v", err)
	}

	if err := nodeNotif.NotifyCompletedWithPreview("cid-redact-hub-1", "Top Secret Acquisition", 11, "Valuation is $900M."); err != nil {
		t.Fatalf("node NotifyCompletedWithPreview: %v", err)
	}

	select {
	case got := <-sender.ch:
		if got.Subtitle != "" || got.LocalizeSubtitle != nil {
			t.Fatalf("SECURITY VIOLATION: redacted Hub forwarded non-empty Subtitle/LocalizeSubtitle: subtitle=%q fn=%v", got.Subtitle, got.LocalizeSubtitle != nil)
		}
		if got.Title == "Top Secret Acquisition" || got.Body == "Valuation is $900M." {
			t.Fatalf("SECURITY VIOLATION: redacted Hub leaked title/body: title=%q body=%q", got.Title, got.Body)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for redacted forwarded push")
	}
}
