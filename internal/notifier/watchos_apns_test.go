package notifier

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestWatchOSAPNsCoexistenceAndTopicSuffix(t *testing.T) {
	store, err := NewPushDeviceStore("")
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}

	iosToken := strings.Repeat("aa", 32)
	watchToken := strings.Repeat("bb", 32)
	enabled := true

	if err := store.UpsertAlertToken("dev-ios-1", "ios", iosToken, "production", &enabled, &enabled); err != nil {
		t.Fatalf("UpsertAlertToken ios: %v", err)
	}
	if err := store.UpsertAlertToken("dev-watch-1", "watchos", watchToken, "production", &enabled, nil); err != nil {
		t.Fatalf("UpsertAlertToken watchos: %v", err)
	}

	targets := store.ListAlertTargets()
	if len(targets) != 2 {
		t.Fatalf("expected 2 alert targets (ios + watchos), got %d", len(targets))
	}

	var mu sync.Mutex
	var alertReqs []APNsRelayAlertRequest
	var bgReqs []APNsRelayBackgroundRequest

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/v1/push/alert":
			var req APNsRelayAlertRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("decode alert: %v", err)
			}
			alertReqs = append(alertReqs, req)
		case "/v1/push/background":
			var req APNsRelayBackgroundRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("decode bg: %v", err)
			}
			bgReqs = append(bgReqs, req)
		default:
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"status":200,"apns_id":"ok-1"}`))
	}))
	defer srv.Close()

	client := NewAPNsRelayClient(srv.URL, store)
	if err := client.Send(context.Background(), PushPayload{
		Title:     "Approval needed",
		Body:      "Run go test",
		Category:  "antigravity_action",
		CascadeID: "cas-watch-1",
	}); err != nil {
		t.Fatalf("Send alert: %v", err)
	}

	if err := client.Send(context.Background(), PushPayload{
		Silent:    true,
		Action:    "dismiss_approval",
		CascadeID: "cas-watch-1",
	}); err != nil {
		t.Fatalf("Send background: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()

	if len(alertReqs) != 2 {
		t.Fatalf("expected 2 alert requests, got %d", len(alertReqs))
	}
	seenSuffix := map[string]string{}
	for _, req := range alertReqs {
		seenSuffix[req.DeviceToken] = req.TopicSuffix
	}
	if seenSuffix[iosToken] != "" {
		t.Errorf("iOS alert topic_suffix = %q, want empty", seenSuffix[iosToken])
	}
	if seenSuffix[watchToken] != ".watchkitapp" {
		t.Errorf("watchOS alert topic_suffix = %q, want .watchkitapp", seenSuffix[watchToken])
	}

	if len(bgReqs) != 2 {
		t.Fatalf("expected 2 background requests, got %d", len(bgReqs))
	}
	seenBGSuffix := map[string]string{}
	for _, req := range bgReqs {
		seenBGSuffix[req.DeviceToken] = req.TopicSuffix
	}
	if seenBGSuffix[iosToken] != "" {
		t.Errorf("iOS bg topic_suffix = %q, want empty", seenBGSuffix[iosToken])
	}
	if seenBGSuffix[watchToken] != ".watchkitapp" {
		t.Errorf("watchOS bg topic_suffix = %q, want .watchkitapp", seenBGSuffix[watchToken])
	}
}
