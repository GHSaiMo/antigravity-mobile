package notifier

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/proxy"
)

func TestAPNsRelayClient_AuthTokenHeader(t *testing.T) {
	var (
		mu          sync.Mutex
		authHeaders []string
	)
	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		authHeaders = append(authHeaders, r.Header.Get("Authorization"))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(APNsRelayResponse{OK: true, Status: 200})
	}))
	defer relaySrv.Close()

	store, err := NewPushDeviceStore("")
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	tok := sampleHexToken("1122")
	_ = store.UpsertAlertToken("dev-auth", "ios", tok, "production", nil, nil)

	// 1. Empty auth token -> Authorization header must be omitted
	clientNoAuth := NewAPNsRelayClient(relaySrv.URL, store)
	if err := clientNoAuth.Send(context.Background(), PushPayload{Title: "Hello", Body: "World"}); err != nil {
		t.Fatalf("Send without auth token failed: %v", err)
	}

	// 2. Configured auth token -> sends Authorization: Bearer <token>
	clientAuth := NewAPNsRelayClient(relaySrv.URL, store)
	clientAuth.SetAuthToken("my-private-relay-secret")
	if err := clientAuth.Send(context.Background(), PushPayload{Title: "Hello", Body: "World"}); err != nil {
		t.Fatalf("Send with auth token failed: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(authHeaders) != 2 {
		t.Fatalf("expected 2 requests, got %d", len(authHeaders))
	}
	if authHeaders[0] != "" {
		t.Errorf("expected empty Authorization header when token unset, got %q", authHeaders[0])
	}
	if authHeaders[1] != "Bearer my-private-relay-secret" {
		t.Errorf("expected Bearer header, got %q", authHeaders[1])
	}
}

func TestConfigAPNSRelayAuthTokenAndDefaultRedactOff(t *testing.T) {
	t.Setenv("MGY_PUSH_REDACT", "")
	t.Setenv("PUSH_REDACT", "")
	t.Setenv("APNS_REDACT", "")
	t.Setenv("APNS_RELAY_AUTH_TOKEN", "  relay-tok-xyz  ")

	cfg := config.GetNotificationConfig()
	if cfg.PushRedact {
		t.Fatalf("expected PushRedact to default to false")
	}
	if cfg.APNSRelayAuthToken != "relay-tok-xyz" {
		t.Fatalf("APNSRelayAuthToken = %q, want %q", cfg.APNSRelayAuthToken, "relay-tok-xyz")
	}
}

func TestAPNsAndFCMClients_BlockHTTPRedirects(t *testing.T) {
	var redirectTargetHits atomic.Int32
	evilTarget := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirectTargetHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer evilTarget.Close()

	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, evilTarget.URL+"/steal", http.StatusFound)
	}))
	defer redirector.Close()

	// 1. APNs client must NOT follow redirects
	store, _ := NewPushDeviceStore("")
	_ = store.UpsertAlertToken("dev-redir", "ios", sampleHexToken("3344"), "production", nil, nil)
	apns := NewAPNsRelayClient(redirector.URL, store)
	apns.SetAuthToken("top-secret-apns-token")
	if err := apns.Send(context.Background(), PushPayload{Title: "Test", Body: "Redirect"}); err == nil {
		t.Fatalf("expected APNs Send to fail on 302 redirect")
	}
	if redirectTargetHits.Load() != 0 {
		t.Fatalf("APNs client followed redirect (%d hits)", redirectTargetHits.Load())
	}

	// 2. FCM client must NOT follow redirects
	fcm := NewFCMClient(config.NotificationConfig{
		FCMEnabled:     true,
		FCMEndpoint:    redirector.URL,
		FCMServerKey:   "top-secret-fcm-key",
		FCMDeviceToken: "fcm-dev-tok",
	})
	if err := fcm.Send(context.Background(), PushPayload{Title: "Test", Body: "Redirect"}); err == nil {
		t.Fatalf("expected FCM Send to fail on 302 redirect")
	}
	if redirectTargetHits.Load() != 0 {
		t.Fatalf("FCM client followed redirect (%d hits)", redirectTargetHits.Load())
	}
}

func TestNotifyAction_AppendsStepQueryParamAndRedactedDowngradesCategory(t *testing.T) {
	var (
		mu   sync.Mutex
		sent []PushPayload
	)
	sender := senderFunc(func(_ context.Context, p PushPayload) error {
		mu.Lock()
		sent = append(sent, p)
		mu.Unlock()
		return nil
	})

	// 1. Default (PushRedact=false): preserves standard category and appends &step=N
	n := NewNotifierWithSender(config.NotificationConfig{Enabled: true, PushRedact: false}, sender)
	n.SetGatewayIdentity("gw_abcd1234", "Mac")
	if err := n.NotifyAction("cid-step-test", "Fix Bug", &proxy.PendingInteraction{
		Type:      "run_command",
		StepIndex: 7,
		Target:    "go test ./...",
	}); err != nil {
		t.Fatalf("NotifyAction failed: %v", err)
	}
	if err := n.NotifyProceed("cid-step-test", "Fix Bug", 9); err != nil {
		t.Fatalf("NotifyProceed failed: %v", err)
	}

	// 2. Negative stepIndex omits &step=
	if err := n.NotifyAction("cid-neg-step", "Fix Bug", &proxy.PendingInteraction{
		Type:      "run_command",
		StepIndex: -1,
		Target:    "go test",
	}); err != nil {
		t.Fatalf("NotifyAction negative step failed: %v", err)
	}

	// 3. PushRedact=true: downgrades both NotifyAction and NotifyProceed to antigravity_action_high
	nRedacted := NewNotifierWithSender(config.NotificationConfig{Enabled: true, PushRedact: true}, sender)
	if err := nRedacted.NotifyAction("cid-redact-1", "Secret", &proxy.PendingInteraction{
		Type:      "run_command",
		StepIndex: 0,
		Target:    "rm -rf /tmp/foo",
	}); err != nil {
		t.Fatalf("NotifyAction redacted failed: %v", err)
	}
	if err := nRedacted.NotifyProceed("cid-redact-2", "Secret Plan", 4); err != nil {
		t.Fatalf("NotifyProceed redacted failed: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(sent) != 5 {
		t.Fatalf("expected 5 sent payloads, got %d", len(sent))
	}

	// Check payload 0: non-redacted action with step=7
	if sent[0].Category != "antigravity_action" {
		t.Errorf("sent[0].Category = %q, want antigravity_action", sent[0].Category)
	}
	if !strings.Contains(sent[0].URL, "antigravity://cascade/cid-step-test?action=review&step=7") {
		t.Errorf("sent[0].URL = %q, want &step=7", sent[0].URL)
	}
	if gotID := extractCascadeIDFromURL(sent[0].URL); gotID != "cid-step-test" {
		t.Errorf("extractCascadeIDFromURL(%q) = %q, want cid-step-test", sent[0].URL, gotID)
	}

	// Check payload 1: non-redacted proceed
	if sent[1].Category != "antigravity_proceed" {
		t.Errorf("sent[1].Category = %q, want antigravity_proceed", sent[1].Category)
	}

	// Check payload 2: negative step omits &step=
	if strings.Contains(sent[2].URL, "step=") {
		t.Errorf("sent[2].URL = %q, expected no step param for StepIndex=-1", sent[2].URL)
	}

	// Check payload 3: redacted action (even non-high-risk!) -> antigravity_action_high + step=0
	if sent[3].Category != "antigravity_action_high" {
		t.Errorf("sent[3].Category = %q, want antigravity_action_high under PushRedact", sent[3].Category)
	}
	if sent[3].URL != "antigravity://cascade/cid-redact-1?action=review&step=0" {
		t.Errorf("sent[3].URL = %q, want step=0", sent[3].URL)
	}

	// Check payload 4: redacted proceed -> antigravity_action_high (no blind Proceed button)
	if sent[4].Category != "antigravity_action_high" {
		t.Errorf("sent[4].Category = %q, want antigravity_action_high under PushRedact", sent[4].Category)
	}
}

type senderFunc func(ctx context.Context, payload PushPayload) error

func (f senderFunc) Send(ctx context.Context, payload PushPayload) error {
	return f(ctx, payload)
}
