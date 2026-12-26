package hub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/notifier"
)

func TestHub_LiveActivityRetentionAndCascadeReadImmediateDismissal(t *testing.T) {
	var (
		mu       sync.Mutex
		reqs     []notifier.APNsLiveActivityRequest
		eventCh  = make(chan notifier.APNsLiveActivityRequest, 8)
	)
	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/push/live-activity" {
			http.NotFound(w, r)
			return
		}
		var req notifier.APNsLiveActivityRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		reqs = append(reqs, req)
		mu.Unlock()
		eventCh <- req
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"status":200}`))
	}))
	defer relaySrv.Close()

	store, err := notifier.NewPushDeviceStore(filepath.Join(t.TempDir(), "push_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	tok1 := "1111" + strings.Repeat("a", 60)
	tok2 := "2222" + strings.Repeat("b", 60)
	if err := store.UpsertLiveActivityToken("ios-hub-1", "ios", "cas_hub_ret", tok1, "production"); err != nil {
		t.Fatalf("UpsertLiveActivityToken cas_hub_ret: %v", err)
	}
	if err := store.UpsertLiveActivityToken("ios-hub-1", "ios", "cas_hub_imm", tok2, "production"); err != nil {
		t.Fatalf("UpsertLiveActivityToken cas_hub_imm: %v", err)
	}

	hubNotif := notifier.NewNotifier(config.NotificationConfig{
		Enabled:                 true,
		APNSEnabled:             true,
		LiveActivityPushEnabled: true,
		APNSRelayURL:            relaySrv.URL,
	})
	hubNotif.SetGatewayIdentity("gw_hub_main", "HubMain")
	hubNotif.AttachAPNsClient(notifier.NewAPNsRelayClient(relaySrv.URL, store), true)
	hubNotif.LiveActivity().SetCompletedRetention(60 * time.Second)
	defer hubNotif.LiveActivity().StopRetainedTimers()

	h, err := NewHub(Options{
		HubID:            "gw_hub_main",
		HubName:          "HubMain",
		LocalDualMode:    true,
		DisableDiscovery: true,
		DataDir:          t.TempDir(),
		Notifier:         hubNotif,
		VirtualNodes: []VirtualNodeSpec{
			{
				ID:      LocalCLINodeID,
				Name:    "CLI",
				Handler: http.NotFoundHandler(),
			},
		},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	// 1. Non-immediate live_activity_end from node enters retention (Stage-1 COMPLETED update).
	h.IngestVirtualNodeEvent(LocalCLINodeID, NodeEventPayload{
		Type:       "live_activity_end",
		CascadeID:  "cas_hub_ret",
		Title:      "Remote Task",
		EndState:   "COMPLETED",
		TotalSteps: 6,
	})
	select {
	case req := <-eventCh:
		if req.Event != "update" || req.ContentState.Status != "COMPLETED" || req.PushToken != tok1 {
			t.Fatalf("expected retained COMPLETED update on Hub, got %+v", req)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for Hub retained COMPLETED update")
	}
	if !hubNotif.LiveActivity().IsRetained("cas_hub_ret") {
		t.Fatal("expected cas_hub_ret to be retained on Hub")
	}

	// 2. Node forwards cascade_read -> Hub immediately dismisses the retained card.
	h.IngestVirtualNodeEvent(LocalCLINodeID, NodeEventPayload{
		Type:           "cascade_read",
		CascadeID:      "cas_hub_ret",
		ReadAtUnixNano: time.Now().UnixNano(),
	})
	select {
	case req := <-eventCh:
		if req.Event != "end" || req.PushToken != tok1 {
			t.Fatalf("expected immediate end push on Hub after cascade_read, got %+v", req)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for Hub immediate end push after cascade_read")
	}
	if hubNotif.LiveActivity().IsRetained("cas_hub_ret") {
		t.Fatal("expected cas_hub_ret retention cleared after cascade_read")
	}

	// 3. Immediate live_activity_end (e.g. archived/dismissed on node) bypasses retention completely.
	h.IngestVirtualNodeEvent(LocalCLINodeID, NodeEventPayload{
		Type:       "live_activity_end",
		CascadeID:  "cas_hub_imm",
		Title:      "Archived Task",
		EndState:   "COMPLETED",
		TotalSteps: 4,
		Immediate:  true,
	})
	select {
	case req := <-eventCh:
		if req.Event != "end" || req.PushToken != tok2 {
			t.Fatalf("expected immediate end push bypassing retention, got %+v", req)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for Hub immediate live_activity_end")
	}
	if hubNotif.LiveActivity().IsRetained("cas_hub_imm") {
		t.Fatal("immediate live_activity_end must not enter retention")
	}

	// Wait for the async Hub end goroutine to finish removing the persisted token before t.TempDir cleanup.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if !store.HasLiveActivityStateForCascade("cas_hub_ret") && !store.HasLiveActivityStateForCascade("cas_hub_imm") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(reqs) != 3 {
		t.Fatalf("expected 3 total APNs requests, got %d: %+v", len(reqs), reqs)
	}
}
