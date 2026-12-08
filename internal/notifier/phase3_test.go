package notifier

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/internal/testutil"
)

func TestWebhookDispatcher_HTTP2AndSelfHostIPCache(t *testing.T) {
	testutil.TempHome(t)

	d := NewWebhookDispatcher(nil, WebhookDispatcherOptions{})
	tr, ok := d.client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("expected *http.Transport on WebhookDispatcher, got %T", d.client.Transport)
	}
	if !tr.ForceAttemptHTTP2 {
		t.Fatal("expected ForceAttemptHTTP2=true on WebhookDispatcher transport")
	}

	var calls atomic.Int32
	origFn := interfaceAddrsFn
	interfaceAddrsFn = func() ([]net.Addr, error) {
		calls.Add(1)
		return []net.Addr{
			&net.IPNet{IP: net.IPv4(192, 168, 50, 77), Mask: net.CIDRMask(24, 32)},
		}, nil
	}
	invalidateSelfHostIPCache()
	t.Cleanup(func() {
		interfaceAddrsFn = origFn
		invalidateSelfHostIPCache()
	})

	for i := 0; i < 20; i++ {
		if !isSelfHostIP(net.IPv4(192, 168, 50, 77)) {
			t.Fatalf("expected 192.168.50.77 to match cached self-host IP")
		}
		if isSelfHostIP(net.IPv4(192, 168, 50, 88)) {
			t.Fatalf("expected 192.168.50.88 not to match self-host IP")
		}
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("expected net.InterfaceAddrs to be cached for 30s (1 call), got %d", got)
	}
}

func TestFCMClient_HTTP2BoundedSemaphoreNo4xxRetryAnd429Backoff(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-time FCM HTTP/2 429 backoff test in short mode")
	}
	testutil.TempHome(t)

	// 1. Verify dedicated HTTP/2 transport config.
	fBase := NewFCMClient(config.NotificationConfig{FCMDeviceToken: "tok"})
	tr, ok := fBase.client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("expected dedicated *http.Transport on FCMClient, got %T", fBase.client.Transport)
	}
	if !tr.ForceAttemptHTTP2 || tr.MaxIdleConnsPerHost != fcmMaxConcurrency {
		t.Fatalf("unexpected FCM transport settings: ForceAttemptHTTP2=%v MaxIdleConnsPerHost=%d", tr.ForceAttemptHTTP2, tr.MaxIdleConnsPerHost)
	}

	// 2. Permanent 4xx (400/401/403) must NEVER retry.
	for _, code := range []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden} {
		var attempts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			attempts.Add(1)
			http.Error(w, "permanent client error", code)
		}))
		cli := NewFCMClient(config.NotificationConfig{
			FCMEndpoint:    srv.URL,
			FCMServerKey:   "k",
			FCMDeviceToken: "tok-1",
		})
		err := cli.Send(context.Background(), PushPayload{Title: "Hi", Body: "No retry"})
		srv.Close()
		if err == nil {
			t.Fatalf("HTTP %d expected error, got nil", code)
		}
		if got := attempts.Load(); got != 1 {
			t.Fatalf("HTTP %d must NOT retry: expected 1 attempt, got %d", code, got)
		}
	}

	// 3. 429 Too Many Requests respects Retry-After backoff and succeeds on retry.
	var attempts429 atomic.Int32
	srv429 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts429.Add(1) == 1 {
			w.Header().Set("Retry-After", "1")
			http.Error(w, "rate limited", http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":1}`))
	}))
	defer srv429.Close()

	cli429 := NewFCMClient(config.NotificationConfig{
		FCMEndpoint:    srv429.URL,
		FCMServerKey:   "k",
		FCMDeviceToken: "tok-429",
	})
	start := time.Now()
	if err := cli429.Send(context.Background(), PushPayload{Title: "Hi", Body: "429"}); err != nil {
		t.Fatalf("429 retry expected success, got %v", err)
	}
	if got := attempts429.Load(); got != 2 {
		t.Fatalf("expected 2 attempts on 429, got %d", got)
	}
	if elapsed := time.Since(start); elapsed < 900*time.Millisecond {
		t.Fatalf("expected >=1s backoff for Retry-After: 1, elapsed=%v", elapsed)
	}

	// 4. Bounded semaphore(8) fan-out across 20 Android targets.
	var inFlight atomic.Int32
	var maxInFlight atomic.Int32
	var totalSent atomic.Int32
	srvFan := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := inFlight.Add(1)
		for {
			prev := maxInFlight.Load()
			if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
				break
			}
		}
		time.Sleep(25 * time.Millisecond)
		inFlight.Add(-1)
		totalSent.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":1}`))
	}))
	defer srvFan.Close()

	store, err := NewPushDeviceStore(filepath.Join(t.TempDir(), "push_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	for i := 0; i < 20; i++ {
		if err := store.UpsertFCMToken(fmt.Sprintf("android-%02d", i), fmt.Sprintf("fcm-tok-%02d", i), "en", nil); err != nil {
			t.Fatalf("store.UpsertFCMToken: %v", err)
		}
	}
	cliFan := NewFCMClient(config.NotificationConfig{
		FCMEndpoint:  srvFan.URL,
		FCMServerKey: "k",
	})
	cliFan.SetPushStore(store)
	if err := cliFan.Send(context.Background(), PushPayload{Title: "Fanout", Body: "20 devices"}); err != nil {
		t.Fatalf("multi-target FCM Send failed: %v", err)
	}
	if got := totalSent.Load(); got != 20 {
		t.Fatalf("expected 20 FCM sends, got %d", got)
	}
	if peak := maxInFlight.Load(); peak > fcmMaxConcurrency {
		t.Fatalf("FCM fan-out exceeded bounded concurrency %d: peak=%d", fcmMaxConcurrency, peak)
	}
}

func TestLiveActivityDispatcher_ParallelSendsAndVictimEvictionLockSafety(t *testing.T) {
	testutil.TempHome(t)

	var inFlight atomic.Int32
	var maxInFlight atomic.Int32
	var mu sync.Mutex
	eventsByCascade := make(map[string][]string)

	apnsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := inFlight.Add(1)
		for {
			prev := maxInFlight.Load()
			if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
				break
			}
		}
		var req APNsLiveActivityRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		time.Sleep(20 * time.Millisecond)
		inFlight.Add(-1)

		cid := req.CollapseID
		if cid == "" && req.Attributes != nil {
			cid = req.Attributes.CascadeID
		}
		mu.Lock()
		eventsByCascade[cid] = append(eventsByCascade[cid], req.Event)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(APNsRelayResponse{OK: true, Status: 200})
	}))
	defer apnsSrv.Close()

	store, err := NewPushDeviceStore(filepath.Join(t.TempDir(), "la_devices.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	for i := 0; i < 4; i++ {
		devID := fmt.Sprintf("ios-%d", i)
		if err := store.UpsertLiveActivityStartToken(devID, "ios", sampleHexToken(fmt.Sprintf("a%d00", i)), "production", nil); err != nil {
			t.Fatalf("UpsertLiveActivityStartToken: %v", err)
		}
		for c := 1; c <= 4; c++ {
			cid := fmt.Sprintf("cid-evict-%d", c)
			if err := store.UpsertLiveActivityToken(devID, "ios", cid, sampleHexToken(fmt.Sprintf("b%d%d0", i, c)), "production"); err != nil {
				t.Fatalf("UpsertLiveActivityToken: %v", err)
			}
		}
	}

	apnsClient := NewAPNsRelayClient(apnsSrv.URL, store)
	disp := NewLiveActivityDispatcher(apnsClient, true)

	// 1. Admit 3 non-pending active cards with increasing timestamps so cid-evict-1 is clearly oldest.
	baseNow := time.Now().UTC()
	var nowOffset atomic.Int64
	disp.nowFunc = func() time.Time {
		return baseNow.Add(time.Duration(nowOffset.Load()) * time.Second)
	}
	for i := 1; i <= 3; i++ {
		nowOffset.Store(int64(i * 10))
		cid := fmt.Sprintf("cid-evict-%d", i)
		disp.SyncFromDetails(context.Background(), &proxy.TrajectoryDetails{
			CascadeID:  cid,
			Title:      "Task " + cid,
			Status:     "CASCADE_RUN_STATUS_RUNNING",
			TotalSteps: i,
		})
	}
	if peak := maxInFlight.Load(); peak < 2 {
		t.Fatalf("expected parallel per-device Live Activity sends (peak >= 2), got peak=%d", peak)
	}

	// 2. Concurrent pending approval on cid-evict-4 (evicting an older non-pending victim)
	//    racing with updates on cid-evict-1 must complete with ZERO deadlock or race.
	nowOffset.Store(40)
	stepIdx := 5
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		disp.SyncFromDetails(context.Background(), &proxy.TrajectoryDetails{
			CascadeID:  "cid-evict-4",
			Title:      "Urgent Approval",
			Status:     "CASCADE_RUN_STATUS_WAITING_FOR_USER",
			TotalSteps: 5,
			PendingInteraction: &proxy.PendingInteraction{
				StepIndex: stepIdx,
				Type:      "RUN_COMMAND",
			},
		})
	}()
	go func() {
		defer wg.Done()
		disp.SyncFromDetails(context.Background(), &proxy.TrajectoryDetails{
			CascadeID:  "cid-evict-1",
			Title:      "Task cid-evict-1",
			Status:     "CASCADE_RUN_STATUS_RUNNING",
			TotalSteps: 2,
		})
	}()
	wg.Wait()

	mu.Lock()
	sawEnd := false
	for _, cid := range []string{"la-cid-evict-1", "la-cid-evict-2", "la-cid-evict-3"} {
		for _, ev := range eventsByCascade[cid] {
			if ev == "end" {
				sawEnd = true
				break
			}
		}
	}
	allEvents := fmt.Sprintf("%v", eventsByCascade)
	mu.Unlock()
	if !sawEnd {
		t.Fatalf("expected evicted victim cascade to receive 'end' event, got %s", allEvents)
	}
}
