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
	"antigravity-mobile/internal/proxy"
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

func TestHub_LiveActivityExistingOnlyNeverTriggersPushToStart(t *testing.T) {
	var (
		mu       sync.Mutex
		reqs     []notifier.APNsLiveActivityRequest
		updateCh = make(chan struct{}, 4)
		startCh  = make(chan struct{}, 4)
	)
	apnsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req notifier.APNsLiveActivityRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		reqs = append(reqs, req)
		mu.Unlock()
		switch req.Event {
		case "update":
			select {
			case updateCh <- struct{}{}:
			default:
			}
		case "start":
			select {
			case startCh <- struct{}{}:
			default:
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"status":200}`))
	}))
	defer apnsSrv.Close()

	store, err := notifier.NewPushDeviceStore(filepath.Join(t.TempDir(), "push_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	const cid = "cas_hub_existing_only_1"
	const startTok = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const updateTok = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	if err := store.UpsertLiveActivityStartToken("dev-hub-start", "ios", startTok, "production", nil); err != nil {
		t.Fatalf("UpsertLiveActivityStartToken: %v", err)
	}
	if err := store.UpsertLiveActivityToken("dev-hub-existing", "ios", cid, updateTok, "production"); err != nil {
		t.Fatalf("UpsertLiveActivityToken: %v", err)
	}

	hubNotif := notifier.NewNotifier(config.NotificationConfig{
		Enabled:                 true,
		APNSEnabled:             true,
		APNSRelayURL:            apnsSrv.URL,
		LiveActivityPushEnabled: true,
	})
	hubNotif.SetGatewayIdentity("gw_hub_main", "HubMain")
	hubNotif.AttachPushStore(store)
	hubNotif.AttachAPNsClient(notifier.NewAPNsRelayClient(apnsSrv.URL, store), true)
	hubNotif.LiveActivity().SetStartDelay(0)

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

	vn := notifier.NewNotifier(config.NotificationConfig{Enabled: true})
	h.AttachVirtualNodeNotifier(LocalCLINodeID, nil, vn)

	// 1. Virtual node EmitExistingLiveUpdate must propagate ExistingOnly=true ->
	// Hub updates dev-hub-existing without emitting Push-to-Start for dev-hub-start.
	vn.EmitExistingLiveUpdate(&proxy.TrajectoryDetails{
		CascadeID:  cid,
		Title:      "Pre-Restart Approval",
		Status:     "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps: 2,
		PendingInteraction: &proxy.PendingInteraction{
			Type:      "run_command",
			Target:    "go test ./...",
			StepIndex: 1,
		},
	})

	select {
	case <-updateCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for existing Live Activity update via Hub")
	}
	time.Sleep(80 * time.Millisecond)

	mu.Lock()
	for _, req := range reqs {
		if req.Event == "start" {
			mu.Unlock()
			t.Fatalf("EmitExistingLiveUpdate relayed through Hub must NOT emit Push-to-Start, got %+v", req)
		}
	}
	mu.Unlock()

	// 2. Normal EmitLiveUpdate must still allow Push-to-Start on dev-hub-start.
	vn.EmitLiveUpdate(&proxy.TrajectoryDetails{
		CascadeID:  cid,
		Title:      "New Live Turn",
		Status:     "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps: 3,
		PendingInteraction: &proxy.PendingInteraction{
			Type:      "run_command",
			Target:    "git status",
			StepIndex: 2,
		},
	})

	select {
	case <-startCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for normal Push-to-Start via Hub")
	}
}
