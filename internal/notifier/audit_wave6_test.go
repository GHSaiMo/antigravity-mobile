package notifier

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/internal/testutil"
)

func TestWave6_WatcherHubReadSyncNoSelfDeadlockAndSingleDispatch(t *testing.T) {
	testutil.TempHome(t)

	var mu sync.Mutex
	readTime := ""

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		rt := readTime
		mu.Unlock()
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			ann := `{}`
			if rt != "" {
				ann = `{"lastUserViewTime":"` + rt + `"}`
			}
			_, _ = w.Write([]byte(`{
				"trajectorySummaries": {
					"cas_hub_read_1": {
						"summary": "Hub read sync test",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 4,
						"lastModifiedTime": "2026-12-26T10:00:00Z",
						"annotations": ` + ann + `
					}
				}
			}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
	defer p.Shutdown()
	p.SetTestUpstream(port, "test-token")

	notif := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, &mockSender{})
	var readCalls atomic.Int32
	notif.SetHubCascadeReadHook(func(cascadeID string, readAt time.Time) {
		if cascadeID == "cas_hub_read_1" {
			readCalls.Add(1)
		}
	})

	w := NewWatcher(p, notif)
	// Wire a real alertCh + worker so dispatchAlert exercises w.mu.RLock() (previously self-deadlocked).
	alertCh := make(chan func(), 16)
	doneWorker := make(chan struct{})
	go func() {
		defer close(doneWorker)
		for fn := range alertCh {
			if fn != nil {
				fn()
			}
		}
	}()
	defer func() {
		close(alertCh)
		<-doneWorker
	}()
	w.mu.Lock()
	w.alertCh = alertCh
	w.knownSessions["cas_hub_read_1"] = &sessionTrackingState{
		lastStatus: "CASCADE_RUN_STATUS_IDLE",
		lastSteps:  4,
		idleSince:  time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC),
	}
	w.hasInitialSync = true
	w.initialSyncAt = time.Now().Add(-time.Minute)
	w.mu.Unlock()

	mu.Lock()
	readTime = "2026-12-26T10:05:00Z"
	mu.Unlock()

	scanDone := make(chan struct{})
	go func() {
		defer close(scanDone)
		w.scanOnceWithMaxAge(0)
	}()

	select {
	case <-scanDone:
	case <-time.After(2 * time.Second):
		t.Fatal("scanOnceWithMaxAge deadlocked on w.mu while dispatching hub read-sync alert")
	}

	deadline := time.Now().Add(2 * time.Second)
	for readCalls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := readCalls.Load(); got != 1 {
		t.Fatalf("hub OnCascadeRead count = %d, want 1", got)
	}
}

type wave6FlakyApprovalSender struct {
	mu       sync.Mutex
	failLeft int
	calls    int
}

func (f *wave6FlakyApprovalSender) Send(_ context.Context, _ PushPayload) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.failLeft > 0 {
		f.failLeft--
		return errors.New("transient push relay 503")
	}
	return nil
}

func (f *wave6FlakyApprovalSender) IsConfigured() bool { return true }
func (f *wave6FlakyApprovalSender) Name() string       { return "wave6-flaky" }

func TestWave6_DeferredApprovalRetriesOnTransientFailureAndMarksEscalatedOnSuccess(t *testing.T) {
	origDelay := deferredEscalationRetryDelay
	origMax := maxDeferredEscalationRetries
	deferredEscalationRetryDelay = 40 * time.Millisecond
	maxDeferredEscalationRetries = 2
	t.Cleanup(func() {
		deferredEscalationRetryDelay = origDelay
		maxDeferredEscalationRetries = origMax
	})

	sender := &wave6FlakyApprovalSender{failLeft: 1}
	n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	defer n.CloseDeferredApprovals()

	n.SetDesktopPresenceDetector(NewDesktopPresenceDetectorWithProbe(func() DesktopPresenceSnapshot {
		return DesktopPresenceSnapshot{
			Supported:               true,
			ForegroundSupported:     true,
			ForegroundIsAntigravity: false, // away
			IdleDuration:            5 * time.Minute,
			CheckedAt:               time.Now(),
		}
	}))
	n.SetApprovalPendingVerifier(func(cascadeID, approvalKey string) (bool, *proxy.TrajectoryDetails) {
		return true, nil
	})

	dedupKey := "action:cas-retry:pi:1:cmd"
	n.deferredMu.Lock()
	n.deferredApprovals = map[string]*deferredApproval{
		dedupKey: {
			dedupKey:     dedupKey,
			cascadeID:    "cas-retry",
			approvalKey:  "pi:1:cmd",
			payload:      PushPayload{CascadeID: "cas-retry", Category: "antigravity_action", Title: "Approve"},
			suppressedAt: time.Now().Add(-30 * time.Second),
			dueAt:        time.Now().Add(-time.Second),
		},
	}
	n.deferredMu.Unlock()

	// First attempt fails transiently: must NOT mark escalated and must schedule retry.
	n.fireDeferredApproval(dedupKey, "timeout")
	if n.isApprovalEscalated("cas-retry") {
		t.Fatal("failed escalation must not mark cascade as escalated")
	}
	n.deferredMu.Lock()
	requeued := n.deferredApprovals[dedupKey]
	n.deferredMu.Unlock()
	if requeued == nil || requeued.retryCount != 1 {
		t.Fatalf("expected requeued deferredApproval with retryCount=1, got %+v", requeued)
	}

	// Immediate CheckDeferredApprovals while retry backoff hasn't elapsed must NOT tight-loop.
	n.CheckDeferredApprovals()
	sender.mu.Lock()
	callsBeforeDue := sender.calls
	sender.mu.Unlock()
	if callsBeforeDue != 1 {
		t.Fatalf("CheckDeferredApprovals fired retry early: calls=%d, want 1", callsBeforeDue)
	}

	// Wait for retry timer to succeed.
	deadline := time.Now().Add(1 * time.Second)
	for time.Now().Before(deadline) {
		if n.isApprovalEscalated("cas-retry") {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !n.isApprovalEscalated("cas-retry") {
		t.Fatal("expected deferred approval retry to succeed and mark escalated")
	}
	sender.mu.Lock()
	totalCalls := sender.calls
	sender.mu.Unlock()
	if totalCalls != 2 {
		t.Fatalf("expected 2 total send attempts (1 fail + 1 retry), got %d", totalCalls)
	}
}

func TestWave6_ReopenDeferredApprovalsAfterClose(t *testing.T) {
	n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, &mockSender{})
	n.CloseDeferredApprovals()

	if _, ok := n.claimApprovalDispatch("action:c1:k1", "c1", "k1"); ok {
		t.Fatal("expected claimApprovalDispatch to reject while closed")
	}
	n.reopenDeferredApprovals()
	release, ok := n.claimApprovalDispatch("action:c1:k1", "c1", "k1")
	if !ok {
		t.Fatal("expected claimApprovalDispatch to succeed after reopenDeferredApprovals")
	}
	release()
}

func TestWave6_WatcherNoDetailClearsWaitingForBackground(t *testing.T) {
	testutil.TempHome(t)

	var mu sync.Mutex
	hasSub := true

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		sub := hasSub
		mu.Unlock()
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			subField := ""
			if sub {
				subField = `,"hasRunningSubagents": true`
			}
			recentTS := time.Now().UTC().Format(time.RFC3339)
			_, _ = w.Write([]byte(`{
				"trajectorySummaries": {
					"cas_bg_1": {
						"summary": "Background subagent test",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 3,
						"lastModifiedTime": "` + recentTS + `"` + subField + `
					}
				}
			}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
	defer p.Shutdown()
	p.SetTestUpstream(port, "test-token")

	// Disabled notifier => needsDetail == false fast path.
	notif := NewNotifier(config.NotificationConfig{Enabled: false})
	w := NewWatcher(p, notif)
	w.mu.Lock()
	w.hasInitialSync = true
	w.initialSyncAt = time.Now().Add(-time.Minute)
	w.mu.Unlock()

	w.scanOnceWithMaxAge(0)
	if _, idle := w.IdleSince(); idle {
		t.Fatal("expected watcher to report busy while hasRunningSubagents=true")
	}

	mu.Lock()
	hasSub = false
	mu.Unlock()

	w.scanOnceWithMaxAge(0)
	if _, idle := w.IdleSince(); !idle {
		t.Fatal("expected waitingForBackground to clear on !needsDetail path so IdleSince reports idle")
	}
}

func TestWave6_FCMSanitizesCollapseKeyForRemoteControlIDs(t *testing.T) {
	validCollapseRe := regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,64}$`)
	var mu sync.Mutex
	var gotKeys []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req FCMRelayRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err == nil {
			mu.Lock()
			gotKeys = append(gotKeys, req.CollapseKey)
			mu.Unlock()
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"status":200}`))
	}))
	defer srv.Close()

	store, err := NewPushDeviceStore("")
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	yes := true
	if err := store.UpsertFCMToken("dev-android-1", "fcm-tok-12345", "en", &yes); err != nil {
		t.Fatalf("UpsertFCMToken: %v", err)
	}

	client := NewFCMClient(config.NotificationConfig{Enabled: true, FCMRelayURL: srv.URL})
	client.SetPushStore(store)
	rcID := "rc~node-abc~conv/123"
	if err := client.Send(context.Background(), PushPayload{
		CascadeID: rcID,
		Title:     "Done",
		Body:      "Completed",
		Category:  "antigravity_complete",
	}); err != nil {
		t.Fatalf("Send alert: %v", err)
	}
	if err := client.Send(context.Background(), PushPayload{
		CascadeID: rcID,
		Silent:    true,
		Action:    ActionDismissApproval,
	}); err != nil {
		t.Fatalf("Send silent dismiss: %v", err)
	}
	if err := client.Send(context.Background(), PushPayload{
		GatewayID: "gw~weird/id",
		Title:     "Quota",
		Body:      "Low",
		Category:  "quota_alert",
	}); err != nil {
		t.Fatalf("Send quota: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(gotKeys) != 3 {
		t.Fatalf("got %d collapse keys (%v), want 3", len(gotKeys), gotKeys)
	}
	for i, k := range gotKeys {
		if !validCollapseRe.MatchString(k) {
			t.Fatalf("collapse_key[%d]=%q violates pushrelay regex %s", i, k, validCollapseRe.String())
		}
		if strings.Contains(k, "~") {
			t.Fatalf("collapse_key[%d]=%q must not contain raw '~'", i, k)
		}
	}
}

func TestWave6_WindowsDesktopPresenceHelpers(t *testing.T) {
	// Clock jitter where dwTime is slightly ahead of GetTickCount64 must clamp to 0, not ~49.7d.
	if got := computeWindowsIdleMs(100, 105); got != 0 {
		t.Fatalf("negative tick skew = %d, want 0", got)
	}
	// Normal 32-bit wrap-around must compute exact elapsed ms.
	if got := computeWindowsIdleMs(10, 0xFFFFFFF0); got != 26 {
		t.Fatalf("32-bit wrap elapsed = %d, want 26", got)
	}
	if _, ok := validWindowsPathBufSize(0, 512); ok {
		t.Fatal("size=0 must be rejected")
	}
	if _, ok := validWindowsPathBufSize(513, 512); ok {
		t.Fatal("size > bufLen must be rejected")
	}
	if n, ok := validWindowsPathBufSize(128, 512); !ok || n != 128 {
		t.Fatalf("valid size returned (%d, %v), want (128, true)", n, ok)
	}
}

func TestWave6_DispatchSideChannelsOnlyRespectsQuietHoursForWebSink(t *testing.T) {
	n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, &mockSender{})
	n.mu.Lock()
	n.nowFunc = func() time.Time {
		return time.Date(2026, 12, 26, 23, 30, 0, 0, time.UTC)
	}
	n.mu.Unlock()
	yes := true
	qhStart := "22:00"
	qhEnd := "07:00"
	qhTZ := "UTC"
	qhAllow := "none"
	if _, err := n.UpdateAlertPreferences(AlertPreferencesPatch{
		TaskApproval:      &yes,
		QuietHoursEnabled: &yes,
		QuietHoursStart:   &qhStart,
		QuietHoursEnd:     &qhEnd,
		QuietHoursTZ:      &qhTZ,
		QuietHoursAllow:   &qhAllow,
	}); err != nil {
		t.Fatalf("UpdateAlertPreferences: %v", err)
	}

	var webCalls atomic.Int32
	n.SetWebAlertSink(func(kind, cascadeID, title, body string) {
		webCalls.Add(1)
	})
	relayMock := &mockSender{}
	n.EnableHubRelay(relayMock, nil, nil)

	n.dispatchSideChannelsOnly(context.Background(), PushPayload{
		CascadeID: "cas-qh-1",
		Category:  "antigravity_action",
		Title:     "Approval",
		Body:      "Approve command",
	})

	if webCalls.Load() != 0 {
		t.Fatalf("webAlertSink was invoked %d times during Quiet Hours, want 0", webCalls.Load())
	}
	if len(relayMock.snapshot()) != 1 {
		t.Fatalf("hub relay sender calls = %d, want 1", len(relayMock.snapshot()))
	}
}

func TestWave6_PushEndpointRejectsUserinfoAndTruncatesSanitizesRelay5xx(t *testing.T) {
	if err := validatePushEndpointURL("https://user:secret@relay.example.com/v1/push"); err == nil {
		t.Fatal("expected validatePushEndpointURL to reject embedded URL userinfo")
	}
	if err := validatePushEndpointURL("https://relay.example.com/v1/push"); err != nil {
		t.Fatalf("valid https endpoint rejected: %v", err)
	}

	hugeBody := strings.Repeat("A", 500) + " Bearer supersecret1234567890 token=mysecretval123"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(hugeBody))
	}))
	defer srv.Close()

	apnsClient := NewAPNsRelayClient(srv.URL, nil)
	parsedAPNs, err := apnsClient.postRelaySingle(context.Background(), srv.URL, "/v1/push/alert", []byte(`{}`), false)
	if err != nil {
		t.Fatalf("apns postRelaySingle err: %v", err)
	}
	if len([]rune(parsedAPNs.Error)) > 243 || strings.Contains(parsedAPNs.Error, "supersecret1234567890") {
		t.Fatalf("APNs 5xx error was not sanitized/truncated: len=%d val=%q", len([]rune(parsedAPNs.Error)), parsedAPNs.Error)
	}

	fcmClient := NewFCMClient(config.NotificationConfig{Enabled: true, FCMRelayURL: srv.URL})
	parsedFCM, _, err := fcmClient.doFCMRelayOnce(context.Background(), srv.URL+"/v1/push/fcm", "", []byte(`{}`))
	if err != nil {
		t.Fatalf("fcm doFCMRelayOnce err: %v", err)
	}
	if len([]rune(parsedFCM.Error)) > 243 || strings.Contains(parsedFCM.Error, "supersecret1234567890") {
		t.Fatalf("FCM 5xx error was not sanitized/truncated: len=%d val=%q", len([]rune(parsedFCM.Error)), parsedFCM.Error)
	}
}

func TestWave6_WebhookProxiedMultiIPSharesBudgetAndReadsBodyCleanly(t *testing.T) {
	// 1. Verify successful proxied response body stays readable (sharedCancel transferred to Body.Close).
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":"ok","payload":"full-body-preserved"}`))
	}))
	defer targetSrv.Close()

	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Forward plain HTTP proxy request directly to targetSrv.
		fwdReq, err := http.NewRequestWithContext(r.Context(), r.Method, targetSrv.URL+r.URL.Path, r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		resp, err := http.DefaultClient.Do(fwdReq)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write([]byte(`{"status":"ok","payload":"full-body-preserved"}`))
	}))
	defer proxySrv.Close()

	proxyURL, _ := url.Parse(proxySrv.URL)
	origProxyFn := proxyFromEnvFn
	origLookupFn := lookupIPAddrFn
	proxyFromEnvFn = func(*http.Request) (*url.URL, error) { return proxyURL, nil }
	lookupIPAddrFn = func(_ context.Context, _ string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("93.184.216.34")}}, nil
	}
	t.Cleanup(func() {
		proxyFromEnvFn = origProxyFn
		lookupIPAddrFn = origLookupFn
	})

	d := NewWebhookDispatcher(nil, WebhookDispatcherOptions{})
	d.client.Timeout = 4 * time.Second
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "http://webhook.example.test/hook", strings.NewReader(`{"x":1}`))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}

	resp, err := d.doWebhookHTTP(req)
	if err != nil {
		t.Fatalf("doWebhookHTTP via proxy failed: %v", err)
	}
	defer resp.Body.Close()
	buf := make([]byte, 256)
	n, _ := resp.Body.Read(buf)
	if !strings.Contains(string(buf[:n]), "full-body-preserved") {
		t.Fatalf("proxied response body truncated/cancelled prematurely: %q", string(buf[:n]))
	}

	// 1b. Verify a 6-IP proxied webhook whose first IP responds in ~300ms (under Timeout=1s,
	// where splitting 1s/6 would have prematurely aborted & duplicated the POST) succeeds on
	// attempt 1 with hits == 1 and an intact response body.
	var slowOKHits atomic.Int32
	slowOKProxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slowOKHits.Add(1)
		select {
		case <-r.Context().Done():
			return
		case <-time.After(300 * time.Millisecond):
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true,"attempt":"first-ip-preserved"}`))
	}))
	defer slowOKProxySrv.Close()
	slowOKProxyURL, _ := url.Parse(slowOKProxySrv.URL)
	proxyFromEnvFn = func(*http.Request) (*url.URL, error) { return slowOKProxyURL, nil }
	lookupIPAddrFn = func(_ context.Context, _ string) ([]net.IPAddr, error) {
		return []net.IPAddr{
			{IP: net.ParseIP("93.184.216.11")},
			{IP: net.ParseIP("93.184.216.12")},
			{IP: net.ParseIP("93.184.216.13")},
			{IP: net.ParseIP("93.184.216.14")},
			{IP: net.ParseIP("93.184.216.15")},
			{IP: net.ParseIP("93.184.216.16")},
		}, nil
	}
	d.client.Timeout = 1 * time.Second
	reqMultiOK, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, "http://webhook.example.test/hook", strings.NewReader(`{"x":11}`))
	respMultiOK, errMultiOK := d.doWebhookHTTP(reqMultiOK)
	if errMultiOK != nil {
		t.Fatalf("6-IP proxied POST responding in 300ms under 1s timeout failed: %v", errMultiOK)
	}
	defer respMultiOK.Body.Close()
	bufMulti := make([]byte, 256)
	nMulti, _ := respMultiOK.Body.Read(bufMulti)
	if !strings.Contains(string(bufMulti[:nMulti]), "first-ip-preserved") {
		t.Fatalf("6-IP proxied response body corrupted: %q", string(bufMulti[:nMulti]))
	}
	if slowOKHits.Load() != 1 {
		t.Fatalf("expected exactly 1 proxied POST attempt (no duplicate retry), got %d", slowOKHits.Load())
	}

	// 2. Verify multi-IP stalled proxy shares a single overall timeout budget (no N*Timeout multiplication).
	var slowHits atomic.Int32
	slowProxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slowHits.Add(1)
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
		}
	}))
	defer slowProxySrv.Close()
	slowProxyURL, _ := url.Parse(slowProxySrv.URL)
	proxyFromEnvFn = func(*http.Request) (*url.URL, error) { return slowProxyURL, nil }
	lookupIPAddrFn = func(_ context.Context, _ string) ([]net.IPAddr, error) {
		return []net.IPAddr{
			{IP: net.ParseIP("93.184.216.1")},
			{IP: net.ParseIP("93.184.216.2")},
			{IP: net.ParseIP("93.184.216.3")},
			{IP: net.ParseIP("93.184.216.4")},
			{IP: net.ParseIP("93.184.216.5")},
			{IP: net.ParseIP("93.184.216.6")},
			{IP: net.ParseIP("93.184.216.7")},
			{IP: net.ParseIP("93.184.216.8")},
		}, nil
	}
	d.client.Timeout = 450 * time.Millisecond
	req2, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, "http://webhook.example.test/hook", strings.NewReader(`{"x":2}`))
	start := time.Now()
	_, err2 := d.doWebhookHTTP(req2)
	elapsed := time.Since(start)
	if err2 == nil {
		t.Fatal("expected stalled multi-IP proxied webhook to fail on timeout")
	}
	if elapsed > 1500*time.Millisecond {
		t.Fatalf("multi-IP proxied webhook multiplied timeout: elapsed=%v (budget=450ms, hits=%d)", elapsed, slowHits.Load())
	}
	if slowHits.Load() > maxWebhookCandidateIPs {
		t.Fatalf("expected at most %d candidate IP attempts, got %d", maxWebhookCandidateIPs, slowHits.Load())
	}
}

func TestWave6_PushDeviceStoreNoOpUpsertSkipsDiskRewrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "push_devices.json")
	store, err := NewPushDeviceStore(path)
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}

	tok := strings.Repeat("a", 64)
	yes := true
	if err := store.UpsertAlertToken("dev-1", "ios", tok, "production", &yes, &yes); err != nil {
		t.Fatalf("UpsertAlertToken: %v", err)
	}
	seq1 := store.saveSeq
	if seq1 != 1 {
		t.Fatalf("saveSeq after first insert = %d, want 1", seq1)
	}

	// Repeating identical upsert must skip disk write completely.
	if err := store.UpsertAlertToken("dev-1", "ios", tok, "production", &yes, &yes); err != nil {
		t.Fatalf("repeat UpsertAlertToken: %v", err)
	}
	if store.saveSeq != seq1 {
		t.Fatalf("no-op UpsertAlertToken incremented saveSeq from %d to %d", seq1, store.saveSeq)
	}

	if err := store.UpdatePreferences("dev-1", &yes, &yes); err != nil {
		t.Fatalf("no-op UpdatePreferences: %v", err)
	}
	if store.saveSeq != seq1 {
		t.Fatalf("no-op UpdatePreferences incremented saveSeq from %d to %d", seq1, store.saveSeq)
	}

	// Same check for Android FCM token & Live Activities preference.
	if err := store.UpsertFCMToken("dev-android", "fcm-abc", "zh", &yes); err != nil {
		t.Fatalf("UpsertFCMToken: %v", err)
	}
	seq2 := store.saveSeq
	if err := store.UpsertFCMToken("dev-android", "fcm-abc", "zh", &yes); err != nil {
		t.Fatalf("repeat UpsertFCMToken: %v", err)
	}
	if store.saveSeq != seq2 {
		t.Fatalf("no-op UpsertFCMToken incremented saveSeq from %d to %d", seq2, store.saveSeq)
	}
	if err := store.UpdateFCMLiveActivitiesPreference("dev-android", &yes); err != nil {
		t.Fatalf("UpdateFCMLiveActivitiesPreference: %v", err)
	}
	seq3 := store.saveSeq
	if err := store.UpdateFCMLiveActivitiesPreference("dev-android", &yes); err != nil {
		t.Fatalf("repeat UpdateFCMLiveActivitiesPreference: %v", err)
	}
	if store.saveSeq != seq3 {
		t.Fatalf("no-op UpdateFCMLiveActivitiesPreference incremented saveSeq from %d to %d", seq3, store.saveSeq)
	}

	// Concurrent readers & writers under -race must stay consistent.
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				_ = store.ListAlertTargets()
				_ = store.ListFCMTargets()
			}
		}()
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				_ = store.UpdateSoundPreferences("dev-1", "chime", "ping", "alert")
			}
		}(i)
	}
	wg.Wait()
}
