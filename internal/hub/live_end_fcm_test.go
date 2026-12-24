package hub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/notifier"
)

func TestHub_LiveActivityEndForwardsSilentFCMToAndroidWithoutAPNs(t *testing.T) {
	var (
		mu   sync.Mutex
		reqs []notifier.FCMRelayRequest
		done = make(chan struct{}, 1)
	)
	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/push/fcm" {
			http.NotFound(w, r)
			return
		}
		var req notifier.FCMRelayRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		reqs = append(reqs, req)
		mu.Unlock()
		select {
		case done <- struct{}{}:
		default:
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"status":200}`))
	}))
	defer relaySrv.Close()

	store, err := notifier.NewPushDeviceStore(filepath.Join(t.TempDir(), "push_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	hubNotif := notifier.NewNotifier(config.NotificationConfig{
		Enabled:     true,
		FCMEnabled:  true,
		FCMRelayURL: relaySrv.URL,
	})
	hubNotif.SetGatewayIdentity("gw_hub_main", "HubMain")
	hubNotif.AttachPushStore(store)
	if err := hubNotif.UpsertFCMDevice("and-hub-1", "fcm_tok_hub_android_1234567890", "zh", nil, nil, ""); err != nil {
		t.Fatalf("UpsertFCMDevice: %v", err)
	}
	liveOn := true
	if err := hubNotif.UpdateFCMLiveActivitiesPreference("and-hub-1", &liveOn); err != nil {
		t.Fatalf("UpdateFCMLiveActivitiesPreference: %v", err)
	}
	// Note: NO APNs client attached (Android-only Hub).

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

	h.IngestVirtualNodeEvent(LocalCLINodeID, NodeEventPayload{
		Type:       "live_activity_end",
		CascadeID:  "cas_node_win_1",
		Title:      "Build Task",
		EndState:   "COMPLETED",
		TotalSteps: 6,
	})

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for Hub to dispatch silent FCM live-end")
	}

	mu.Lock()
	got := append([]notifier.FCMRelayRequest(nil), reqs...)
	mu.Unlock()
	if len(got) != 1 {
		t.Fatalf("expected 1 silent FCM request from Hub, got %d: %+v", len(got), got)
	}
	if !got[0].Silent ||
		got[0].Data["action"] != notifier.ActionEndLiveActivity ||
		got[0].Data["cascadeId"] != "cas_node_win_1" ||
		got[0].Data["state"] != "COMPLETED" ||
		got[0].Data["gatewayId"] != "gw_hub_main" {
		t.Fatalf("unexpected Hub silent live-end payload: %+v", got[0])
	}
}
