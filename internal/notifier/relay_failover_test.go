package notifier

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
)

func TestAPNsRelayClient_AutomaticFailoverCooldownAndNo429Leak(t *testing.T) {
	var (
		primaryCalls  atomic.Int32
		fallbackCalls atomic.Int32
		primaryStatus atomic.Int32
	)
	primaryStatus.Store(http.StatusOK)

	primarySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		primaryCalls.Add(1)
		st := int(primaryStatus.Load())
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(st)
		switch st {
		case http.StatusOK:
			_, _ = w.Write([]byte(`{"ok":true,"status":200,"apns_id":"pri-1"}`))
		case http.StatusTooManyRequests:
			w.Header().Set("Retry-After", "15")
			_, _ = w.Write([]byte(`{"ok":false,"status":429,"reason":"RelayRateLimited","source":"relay","retry_after":15}`))
		default:
			_, _ = w.Write([]byte(`{"ok":false,"status":503,"error":"origin unavailable"}`))
		}
	}))
	defer primarySrv.Close()

	fallbackSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fallbackCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true,"status":200,"apns_id":"fb-1"}`))
	}))
	defer fallbackSrv.Close()

	store, err := NewPushDeviceStore("")
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	_ = store.UpsertAlertToken("dev-ios-fo", "ios", sampleHexToken("1234"), "production", nil, nil)

	fakeNow := time.Unix(1_800_000_000, 0)
	client := NewAPNsRelayClient(primarySrv.URL, store)
	client.nowFunc = func() time.Time { return fakeNow }
	client.SetFallbackRelayURL(fallbackSrv.URL)

	// 1. Primary healthy -> 0 fallback calls
	if err := client.Send(context.Background(), PushPayload{Title: "Healthy", Body: "Primary OK"}); err != nil {
		t.Fatalf("Send healthy: %v", err)
	}
	if primaryCalls.Load() != 1 || fallbackCalls.Load() != 0 {
		t.Fatalf("healthy send: primary=%d fallback=%d, want 1/0", primaryCalls.Load(), fallbackCalls.Load())
	}

	// 2. Primary 429 rate-limit -> MUST NOT failover to fallback (protects CF Worker quota)
	primaryStatus.Store(http.StatusTooManyRequests)
	if err := client.Send(context.Background(), PushPayload{Title: "RateLimited", Body: "Stay on primary"}); err == nil {
		t.Fatalf("expected error on 429")
	}
	if primaryCalls.Load() != 2 || fallbackCalls.Load() != 0 {
		t.Fatalf("429 must NEVER failover: primary=%d fallback=%d, want 2/0", primaryCalls.Load(), fallbackCalls.Load())
	}

	// Clear client rate-limit window before testing 503 outage failover
	fakeNow = fakeNow.Add(30 * time.Second)

	// 3. Primary 503 outage -> immediate failover to fallback + enters 2-min cooldown
	primaryStatus.Store(http.StatusServiceUnavailable)
	if err := client.Send(context.Background(), PushPayload{Title: "Outage", Body: "Failover"}); err != nil {
		t.Fatalf("Send during 503 outage should succeed via fallback, got: %v", err)
	}
	if primaryCalls.Load() != 3 || fallbackCalls.Load() != 1 {
		t.Fatalf("outage failover: primary=%d fallback=%d, want 3/1", primaryCalls.Load(), fallbackCalls.Load())
	}

	// 4. Subsequent push within 2-min cooldown goes straight to fallback (0 primary probes)
	fakeNow = fakeNow.Add(30 * time.Second)
	if err := client.Send(context.Background(), PushPayload{Title: "Cooldown", Body: "Direct fallback"}); err != nil {
		t.Fatalf("Send during cooldown: %v", err)
	}
	if primaryCalls.Load() != 3 || fallbackCalls.Load() != 2 {
		t.Fatalf("cooldown send should skip primary: primary=%d fallback=%d, want 3/2", primaryCalls.Load(), fallbackCalls.Load())
	}

	// 5. After 2-min cooldown expires and primary recovers -> traffic automatically returns to primary
	primaryStatus.Store(http.StatusOK)
	fakeNow = fakeNow.Add(2 * time.Minute)
	if err := client.Send(context.Background(), PushPayload{Title: "Recovered", Body: "Back to primary"}); err != nil {
		t.Fatalf("Send after recovery: %v", err)
	}
	if primaryCalls.Load() != 4 || fallbackCalls.Load() != 2 {
		t.Fatalf("post-recovery should return to primary: primary=%d fallback=%d, want 4/2", primaryCalls.Load(), fallbackCalls.Load())
	}
}

func TestFCMClient_StatelessRelayModeFailoverAndUnregisteredCleanup(t *testing.T) {
	var (
		mu             sync.Mutex
		primaryReqs    []FCMRelayRequest
		fallbackReqs   []FCMRelayRequest
		primaryAuth    string
		primaryStatus  atomic.Int32
		primaryUnreg   atomic.Bool
	)
	primaryStatus.Store(http.StatusOK)

	primarySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/push/fcm" {
			http.Error(w, "wrong path", http.StatusNotFound)
			return
		}
		var req FCMRelayRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		mu.Lock()
		primaryReqs = append(primaryReqs, req)
		primaryAuth = r.Header.Get("Authorization")
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		if primaryUnreg.Swap(false) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"ok":false,"status":404,"reason":"UNREGISTERED","source":"fcm","unregistered":true}`))
			return
		}
		st := int(primaryStatus.Load())
		w.WriteHeader(st)
		if st == http.StatusOK {
			_, _ = w.Write([]byte(`{"ok":true,"status":200,"message_id":"projects/p/messages/1"}`))
		} else {
			_, _ = w.Write([]byte(`{"ok":false,"status":502,"error":"bad gateway"}`))
		}
	}))
	defer primarySrv.Close()

	fallbackSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/push/fcm" {
			http.Error(w, "wrong path", http.StatusNotFound)
			return
		}
		var req FCMRelayRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		mu.Lock()
		fallbackReqs = append(fallbackReqs, req)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true,"status":200,"message_id":"projects/p/messages/fb-1"}`))
	}))
	defer fallbackSrv.Close()

	store, err := NewPushDeviceStore("")
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	enTrue := true
	_ = store.UpsertFCMToken("and-relay-1", "fcm_tok_relay_1234567890:APA91b_abc", "zh", &enTrue)

	fakeNow := time.Unix(1_800_100_000, 0)
	fcm := NewFCMClient(config.NotificationConfig{
		Enabled:             true,
		FCMEnabled:          true,
		FCMRelayURL:         primarySrv.URL,
		FCMRelayFallbackURL: fallbackSrv.URL,
		FCMRelayAuthToken:   "shared-relay-secret",
	})
	fcm.nowFunc = func() time.Time { return fakeNow }
	fcm.SetPushStore(store)

	if !fcm.IsRelayMode() {
		t.Fatalf("expected FCMClient to run in stateless relay mode")
	}

	// 1. Primary healthy -> Data-only payload delivered to primary /v1/push/fcm with Bearer auth; 0 fallback hits
	err = fcm.Send(context.Background(), PushPayload{
		Title:     "需要审批",
		Body:      "允许执行 go test",
		URL:       "antigravity://cascade/cas_99?action=review&step=5",
		Level:     "timeSensitive",
		Category:  "antigravity_action",
		CascadeID: "cas_99",
		GatewayID: "gw_abcd1234",
	})
	if err != nil {
		t.Fatalf("FCM relay Send failed: %v", err)
	}
	mu.Lock()
	if len(primaryReqs) != 1 || len(fallbackReqs) != 0 {
		mu.Unlock()
		t.Fatalf("expected 1 primary / 0 fallback, got %d / %d", len(primaryReqs), len(fallbackReqs))
	}
	if primaryAuth != "Bearer shared-relay-secret" {
		mu.Unlock()
		t.Fatalf("expected Bearer auth header, got %q", primaryAuth)
	}
	gotReq := primaryReqs[0]
	mu.Unlock()
	if gotReq.Priority != "high" || gotReq.CollapseKey != "cascade-cas_99" || gotReq.TTLSec != 3600 || gotReq.Silent {
		t.Fatalf("unexpected FCMRelayRequest: %+v", gotReq)
	}
	if gotReq.Data["title"] != "需要审批" || gotReq.Data["category"] != "antigravity_action" || gotReq.Data["deeplink"] != "antigravity://cascade/cas_99?action=review&step=5" {
		t.Fatalf("unexpected FCMRelayRequest.Data: %+v", gotReq.Data)
	}

	// 2. Primary returns 502 -> immediate failover to fallback
	primaryStatus.Store(http.StatusBadGateway)
	err = fcm.Send(context.Background(), PushPayload{
		Silent:    true,
		Action:    "dismiss_approval",
		Category:  "dismiss_approval",
		CascadeID: "cas_99",
	})
	if err != nil {
		t.Fatalf("FCM silent failover failed: %v", err)
	}
	mu.Lock()
	if len(fallbackReqs) != 1 || !fallbackReqs[0].Silent || fallbackReqs[0].CollapseKey != "dismiss-cas_99" || fallbackReqs[0].TTLSec != 300 {
		mu.Unlock()
		t.Fatalf("unexpected fallback silent req: %+v", fallbackReqs)
	}
	mu.Unlock()

	// 3. After cooldown expires, primary returns UNREGISTERED -> clears device token from PushDeviceStore
	fakeNow = fakeNow.Add(3 * time.Minute)
	primaryStatus.Store(http.StatusOK)
	primaryUnreg.Store(true)
	err = fcm.Send(context.Background(), PushPayload{Title: "Cleanup", Body: "Uninstalled"})
	if err != nil {
		t.Fatalf("expected nil error on UNREGISTERED token cleanup, got %v", err)
	}
	if store.HasFCMTargets() {
		t.Fatalf("expected unregistered FCM token to be cleared from PushDeviceStore")
	}
}

func TestNotifier_FCMDisabledOptOut(t *testing.T) {
	store, err := NewPushDeviceStore("")
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	n := NewNotifier(config.NotificationConfig{
		FCMDisabled: true,
	})
	n.AttachPushStore(store)
	if err := n.UpsertFCMDevice("and-optout", "fcm_tok_optout_1234567890", "en", nil, nil, ""); err != nil {
		t.Fatalf("UpsertFCMDevice: %v", err)
	}
	if len(n.Senders()) != 0 {
		t.Fatalf("expected 0 senders when FCMDisabled=true, got %d", len(n.Senders()))
	}
}
