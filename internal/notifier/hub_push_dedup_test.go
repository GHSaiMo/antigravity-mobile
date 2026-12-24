package notifier

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"antigravity-mobile/internal/config"
)

func TestHubAndDirectPushDedup_SkipsDeliveredDevicesAndKeepsHubOnlyDevices(t *testing.T) {
	var (
		mu             sync.Mutex
		nodeAPNsTokens []string
		hubAPNsTokens  []string
		nodeFCMTokens  []string
		hubFCMTokens   []string
	)

	mkRelayServer := func(apnsDest, fcmDest *[]string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/v1/push/alert":
				var req APNsRelayAlertRequest
				_ = json.NewDecoder(r.Body).Decode(&req)
				mu.Lock()
				*apnsDest = append(*apnsDest, req.DeviceToken)
				mu.Unlock()
				_, _ = w.Write([]byte(`{"ok":true,"status":200}`))
			case "/v1/push/background":
				var req APNsRelayBackgroundRequest
				_ = json.NewDecoder(r.Body).Decode(&req)
				mu.Lock()
				*apnsDest = append(*apnsDest, "bg:"+req.DeviceToken)
				mu.Unlock()
				_, _ = w.Write([]byte(`{"ok":true,"status":200}`))
			case "/v1/push/fcm":
				var req FCMRelayRequest
				_ = json.NewDecoder(r.Body).Decode(&req)
				mu.Lock()
				if req.Silent {
					*fcmDest = append(*fcmDest, "silent:"+req.DeviceToken)
				} else {
					*fcmDest = append(*fcmDest, req.DeviceToken)
				}
				mu.Unlock()
				_, _ = w.Write([]byte(`{"ok":true,"status":200}`))
			default:
				http.NotFound(w, r)
			}
		}))
	}

	nodeRelaySrv := mkRelayServer(&nodeAPNsTokens, &nodeFCMTokens)
	defer nodeRelaySrv.Close()
	hubRelaySrv := mkRelayServer(&hubAPNsTokens, &hubFCMTokens)
	defer hubRelaySrv.Close()

	// Phone A is paired to BOTH Node and Hub; Phone B is paired ONLY to Hub.
	const (
		iosTokenA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		iosTokenB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		fcmTokenA = "fcm-token-phone-a-1234567890"
		fcmTokenB = "fcm-token-phone-b-0987654321"
	)

	tmp := t.TempDir()
	nodeStore, err := NewPushDeviceStore(filepath.Join(tmp, "node_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore(node): %v", err)
	}
	_ = nodeStore.UpsertAlertToken("dev-ios-a", "ios", iosTokenA, "production", nil, nil)
	_ = nodeStore.UpsertFCMToken("dev-and-a", fcmTokenA, "en", nil)

	hubStore, err := NewPushDeviceStore(filepath.Join(tmp, "hub_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore(hub): %v", err)
	}
	_ = hubStore.UpsertAlertToken("dev-ios-a", "ios", iosTokenA, "production", nil, nil)
	_ = hubStore.UpsertAlertToken("dev-ios-b", "ios", iosTokenB, "production", nil, nil)
	_ = hubStore.UpsertFCMToken("dev-and-a", fcmTokenA, "en", nil)
	_ = hubStore.UpsertFCMToken("dev-and-b", fcmTokenB, "en", nil)

	hubNotif := NewNotifier(config.NotificationConfig{
		Enabled:     true,
		FCMRelayURL: hubRelaySrv.URL,
	})
	hubNotif.SetGatewayIdentity("hub-gw", "Home Hub")
	hubNotif.AttachAPNsClient(NewAPNsRelayClient(hubRelaySrv.URL, hubStore), false)
	hubNotif.AttachPushStore(hubStore)

	nodeNotif := NewNotifier(config.NotificationConfig{
		Enabled:     true,
		FCMRelayURL: nodeRelaySrv.URL,
	})
	nodeNotif.SetGatewayIdentity("node-gw", "Mac Studio")
	nodeNotif.AttachAPNsClient(NewAPNsRelayClient(nodeRelaySrv.URL, nodeStore), false)
	nodeNotif.AttachPushStore(nodeStore)

	var forwardedPayload PushPayload
	nodeNotif.EnableHubRelay(senderFunc(func(ctx context.Context, payload PushPayload) error {
		forwardedPayload = payload
		return hubNotif.DispatchForwardedPush(ctx, payload)
	}), nil, nil)

	// 1. Non-silent alert: Node delivers to Phone A (iOS + Android), Hub skips Phone A and delivers only to Phone B.
	err = nodeNotif.sendToAll(context.Background(), PushPayload{
		Title:     "Task Complete",
		Body:      "Build finished",
		Category:  "antigravity_complete",
		CascadeID: "cid-dedup-1",
	})
	if err != nil {
		t.Fatalf("sendToAll failed: %v", err)
	}

	if len(forwardedPayload.SkipTargetHashes) != 2 {
		t.Fatalf("expected 2 delivered target hashes forwarded to Hub, got %v", forwardedPayload.SkipTargetHashes)
	}
	if len(nodeAPNsTokens) != 1 || nodeAPNsTokens[0] != iosTokenA {
		t.Fatalf("nodeAPNsTokens = %v, want [%s]", nodeAPNsTokens, iosTokenA)
	}
	if len(nodeFCMTokens) != 1 || nodeFCMTokens[0] != fcmTokenA {
		t.Fatalf("nodeFCMTokens = %v, want [%s]", nodeFCMTokens, fcmTokenA)
	}
	if len(hubAPNsTokens) != 1 || hubAPNsTokens[0] != iosTokenB {
		t.Fatalf("hubAPNsTokens = %v, want only Hub-only device [%s]", hubAPNsTokens, iosTokenB)
	}
	if len(hubFCMTokens) != 1 || hubFCMTokens[0] != fcmTokenB {
		t.Fatalf("hubFCMTokens = %v, want only Hub-only device [%s]", hubFCMTokens, fcmTokenB)
	}

	// 2. Silent dismiss push must NOT be deduplicated so both direct and Hub notifications dismiss cleanly.
	nodeAPNsTokens, hubAPNsTokens, nodeFCMTokens, hubFCMTokens = nil, nil, nil, nil
	err = nodeNotif.sendToAll(context.Background(), PushPayload{
		Category:  "dismiss_approval",
		Action:    "dismiss_approval",
		CascadeID: "cid-dedup-1",
		Silent:    true,
	})
	if err != nil {
		t.Fatalf("silent dismiss failed: %v", err)
	}
	if len(hubAPNsTokens) != 2 || len(hubFCMTokens) != 2 {
		t.Fatalf("silent dismiss must still reach all Hub devices, got apns=%v fcm=%v", hubAPNsTokens, hubFCMTokens)
	}
}

func TestHubPushDedup_NodeFailureFallsBackToHubDelivery(t *testing.T) {
	failingSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream outage", http.StatusBadGateway)
	}))
	defer failingSrv.Close()

	var hubDelivered []string
	hubSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req APNsRelayAlertRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		hubDelivered = append(hubDelivered, req.DeviceToken)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"status":200}`))
	}))
	defer hubSrv.Close()

	const iosTokenA = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	tmp := t.TempDir()
	nodeStore, err := NewPushDeviceStore(filepath.Join(tmp, "node_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore(node): %v", err)
	}
	_ = nodeStore.UpsertAlertToken("dev-a", "ios", iosTokenA, "production", nil, nil)
	hubStore, err := NewPushDeviceStore(filepath.Join(tmp, "hub_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore(hub): %v", err)
	}
	_ = hubStore.UpsertAlertToken("dev-a", "ios", iosTokenA, "production", nil, nil)

	hubNotif := NewNotifier(config.NotificationConfig{Enabled: false})
	hubNotif.AttachAPNsClient(NewAPNsRelayClient(hubSrv.URL, hubStore), false)

	nodeNotif := NewNotifier(config.NotificationConfig{Enabled: false})
	nodeNotif.AttachAPNsClient(NewAPNsRelayClient(failingSrv.URL, nodeStore), false)
	nodeNotif.EnableHubRelay(senderFunc(func(ctx context.Context, payload PushPayload) error {
		return hubNotif.DispatchForwardedPush(ctx, payload)
	}), nil, nil)

	if err := nodeNotif.sendToAll(context.Background(), PushPayload{
		Title:     "Approval",
		Body:      "Run command",
		Category:  "antigravity_action",
		CascadeID: "cid-fallback-1",
	}); err != nil {
		t.Fatalf("sendToAll should succeed via Hub fallback: %v", err)
	}
	if len(hubDelivered) != 1 || hubDelivered[0] != iosTokenA {
		t.Fatalf("Hub must still deliver to Phone A when Node local APNs failed, got %v", hubDelivered)
	}
}

func TestSanitizeAndWebhookTargetHashNormalization(t *testing.T) {
	h1 := HashWebhookChannelTarget(PushChannel{Type: PushChannelTypeBark, URL: "HTTPS://api.day.app/MyKey/"})
	h2 := HashWebhookChannelTarget(PushChannel{Type: PushChannelTypeBark, URL: "https://API.DAY.APP/MyKey"})
	if h1 == "" || h1 != h2 {
		t.Fatalf("expected identical Bark URL hashes, got %q vs %q", h1, h2)
	}
	if !strings.HasPrefix(h1, "webhook:") {
		t.Fatalf("unexpected prefix: %q", h1)
	}
	clean := SanitizeTargetHashes([]string{h1, h1, "invalid:123", "apns:nothexzzzzzzzzzzzzzzzzzzzzzzzzzz"})
	if len(clean) != 1 || clean[0] != h1 {
		t.Fatalf("SanitizeTargetHashes = %v, want [%s]", clean, h1)
	}
}

func TestDispatchForwardedPush_RewritesGatewayQueryParamToHubID(t *testing.T) {
	hubCapture := &capturePushSender{}
	hubNotif := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, hubCapture)
	hubNotif.SetGatewayIdentity("hub-gw-999", "Home Hub")
	hubNotif.SetDesktopPresenceDetector(NewDesktopPresenceDetectorWithProbe(func() DesktopPresenceSnapshot {
		return DesktopPresenceSnapshot{Supported: false}
	}))

	nodeCapture := &capturePushSender{}
	nodeNotif := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, nodeCapture)
	nodeNotif.SetGatewayIdentity("node-gw-111", "Remote Node")
	nodeNotif.SetDesktopPresenceDetector(NewDesktopPresenceDetectorWithProbe(func() DesktopPresenceSnapshot {
		return DesktopPresenceSnapshot{Supported: false}
	}))
	nodeNotif.EnableHubRelay(senderFunc(func(ctx context.Context, payload PushPayload) error {
		return hubNotif.DispatchForwardedPush(ctx, payload)
	}), nil, nil)

	// 1. Node dispatches approval with antigravity:// deep link; Node attaches gw=node-gw-111,
	//    and Hub MUST rewrite gw= to hub-gw-999 while preserving action and step query params.
	if err := nodeNotif.sendToAll(context.Background(), PushPayload{
		Title:     "Approve",
		Body:      "Run tests",
		URL:       "antigravity://cascade/cid-url-1?action=review&step=4",
		Category:  "antigravity_action",
		CascadeID: "cid-url-1",
	}); err != nil {
		t.Fatalf("node sendToAll failed: %v", err)
	}

	got := hubCapture.snapshot()
	if len(got) != 1 {
		t.Fatalf("expected 1 Hub-dispatched payload, got %d", len(got))
	}
	if got[0].GatewayID != "hub-gw-999" {
		t.Fatalf("expected GatewayID=hub-gw-999, got %q", got[0].GatewayID)
	}
	parsed, err := url.Parse(got[0].URL)
	if err != nil {
		t.Fatalf("url.Parse(%q): %v", got[0].URL, err)
	}
	q := parsed.Query()
	if q.Get("gw") != "hub-gw-999" {
		t.Fatalf("expected Hub-forwarded URL gw=hub-gw-999, got URL=%q (gw=%q)", got[0].URL, q.Get("gw"))
	}
	if q.Get("action") != "review" || q.Get("step") != "4" {
		t.Fatalf("expected existing deep-link params preserved, got URL=%q", got[0].URL)
	}
}
