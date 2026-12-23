package notifier

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/proxy"
)

type phase2CaptureSender struct {
	mu       sync.Mutex
	payloads []PushPayload
	failErr  error
}

func (c *phase2CaptureSender) Name() string { return "phase2-capture" }
func (c *phase2CaptureSender) Send(_ context.Context, p PushPayload) error {
	c.mu.Lock()
	c.payloads = append(c.payloads, p)
	err := c.failErr
	c.mu.Unlock()
	return err
}

func TestWebhookSafeProxyFuncBlocksMetadataAndBypassesPrivateResolvedHosts(t *testing.T) {
	// 1. Metadata IP checks.
	for _, blocked := range []string{"169.254.169.254", "100.100.100.200", "fd00:ec2::254", "0.0.0.0"} {
		if !isBlockedSSRFIP(net.ParseIP(blocked)) {
			t.Fatalf("expected %s to be blocked by isBlockedSSRFIP", blocked)
		}
	}

	fakeProxyURL, _ := url.Parse("http://198.51.100.10:8080")
	origProxyFn := proxyFromEnvFn
	defer func() { proxyFromEnvFn = origProxyFn }()
	proxyFromEnvFn = func(_ *http.Request) (*url.URL, error) {
		return fakeProxyURL, nil
	}

	origLookup := lookupIPAddrFn
	defer func() { lookupIPAddrFn = origLookup }()

	lookupIPAddrFn = func(_ context.Context, host string) ([]net.IPAddr, error) {
		switch host {
		case "meta-ali.example":
			return []net.IPAddr{{IP: net.ParseIP("100.100.100.200")}}, nil
		case "meta-aws6.example":
			return []net.IPAddr{{IP: net.ParseIP("fd00:ec2::254")}}, nil
		case "local-rebind.example":
			return []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}, nil
		case "lan-internal.example":
			return []net.IPAddr{{IP: net.ParseIP("10.0.0.8")}}, nil
		case "public-hook.example":
			return []net.IPAddr{{IP: net.ParseIP("93.184.216.34")}}, nil
		default:
			return nil, errors.New("nxdomain")
		}
	}

	d := &WebhookDispatcher{}
	pf := d.safeProxyFunc()

	reqFor := func(rawURL string) *http.Request {
		u, _ := url.Parse(rawURL)
		return &http.Request{URL: u}
	}

	// Metadata-resolving and unresolvable hostnames must error (blocked before proxy).
	for _, u := range []string{"https://meta-ali.example/hook", "https://meta-aws6.example/hook", "https://unresolvable.example/hook"} {
		if pu, err := pf(reqFor(u)); err == nil {
			t.Fatalf("expected %s to be blocked before proxy, got proxy=%v", u, pu)
		}
	}
	// Loopback/private-resolving hostnames must bypass proxy (return nil, nil) so safeDialContext runs.
	for _, u := range []string{"https://local-rebind.example/hook", "https://lan-internal.example/hook"} {
		pu, err := pf(reqFor(u))
		if err != nil || pu != nil {
			t.Fatalf("expected %s to bypass proxy (nil, nil), got proxy=%v err=%v", u, pu, err)
		}
	}
	// Public hostname resolves to public IP -> allowed to use HTTP_PROXY.
	pu, err := pf(reqFor("https://public-hook.example/hook"))
	if err != nil || pu == nil || pu.Host != "198.51.100.10:8080" {
		t.Fatalf("expected public host to use configured proxy, got proxy=%v err=%v", pu, err)
	}
}

func TestDispatchForwardedPushRedactsWhenHubRedacted(t *testing.T) {
	capSender := &phase2CaptureSender{}
	n := NewNotifier(config.NotificationConfig{Enabled: true, PushRedact: true})
	n.AddSender(capSender)

	err := n.DispatchForwardedPush(context.Background(), PushPayload{
		Title:     "Run secret command: rm -rf /tmp/prod-secrets",
		Subtitle:  "Secret Subtitle · prod-secrets",
		Body:      "Password=SuperSecretValue12345",
		Category:  "antigravity_action",
		CascadeID: "casc-redact-1",
		Meta:      &PushMeta{EventType: "run_command", ActionLabel: "run_command", CommandOrTarget: "rm -rf /tmp/prod-secrets"},
		LocalizeSubtitle: func(lang string) string {
			return "Localized Secret Subtitle"
		},
	})
	if err != nil {
		t.Fatalf("DispatchForwardedPush failed: %v", err)
	}
	capSender.mu.Lock()
	defer capSender.mu.Unlock()
	if len(capSender.payloads) != 1 {
		t.Fatalf("expected 1 dispatched payload, got %d", len(capSender.payloads))
	}
	got := capSender.payloads[0]
	if strings.Contains(got.Title, "prod-secrets") || strings.Contains(got.Body, "SuperSecretValue12345") {
		t.Fatalf("SECURITY VIOLATION: forwarded push leaked unredacted text under PushRedact=true: title=%q body=%q", got.Title, got.Body)
	}
	if got.Subtitle != "" || got.LocalizeSubtitle != nil {
		t.Fatalf("SECURITY VIOLATION: forwarded push leaked Subtitle/LocalizeSubtitle under PushRedact=true: subtitle=%q fn=%v", got.Subtitle, got.LocalizeSubtitle != nil)
	}
	if got.Category != "antigravity_action_high" {
		t.Fatalf("expected redacted action category antigravity_action_high, got %q", got.Category)
	}
}

func TestBarkDismissApprovalEventFilterAndNoOpWebhookDoesNotMaskError(t *testing.T) {
	// 1. Bark channel configured only for ["done"] must NOT match dismiss_approval.
	doneOnlyBark := PushChannel{
		Type:       PushChannelTypeBark,
		Enabled:    true,
		Events:     []string{"complete"},
		AutoRecall: boolPtr(true),
	}
	dismissPayload := PushPayload{
		Silent:    true,
		Action:    "dismiss_approval",
		Category:  "dismiss_approval",
		CascadeID: "casc-1",
	}
	if matchesChannelEvents(doneOnlyBark, dismissPayload) {
		t.Fatalf("Bark channel subscribed only to 'done' must NOT match dismiss_approval")
	}
	actionBark := doneOnlyBark
	actionBark.Events = []string{"action"}
	if !matchesChannelEvents(actionBark, dismissPayload) {
		t.Fatalf("Bark channel subscribed to 'action' should match dismiss_approval")
	}

	// 2. When webhook has an enabled channel that does NOT match the payload, a failing
	//    primary sender must NOT be masked as success.
	storePath := filepath.Join(t.TempDir(), "webhooks.json")
	store, err := NewWebhookChannelStore(storePath)
	if err != nil {
		t.Fatalf("NewWebhookChannelStore: %v", err)
	}
	_, err = store.Create(PushChannelInput{
		Name:    "DoneOnlyBark",
		Type:    PushChannelTypeBark,
		Enabled: boolPtr(true),
		URL:     "https://api.day.app/testkey",
		Events:  []string{"complete"},
	})
	if err != nil {
		t.Fatalf("store.Create: %v", err)
	}
	wh := NewWebhookDispatcher(store, WebhookDispatcherOptions{})
	failingPrimary := &phase2CaptureSender{failErr: errors.New("apns down")}

	n := NewNotifier(config.NotificationConfig{Enabled: true})
	n.mu.Lock()
	n.desktopPresence = nil
	n.mu.Unlock()
	n.AddSender(failingPrimary)
	n.AttachWebhookDispatcher(wh)

	actionPayload := PushPayload{
		Title:     "Approval",
		Body:      "Run go test",
		Category:  "antigravity_action",
		CascadeID: "casc-err-1",
	}
	if err := n.sendToAll(context.Background(), actionPayload); err == nil {
		t.Fatalf("expected primary sender failure to be returned when webhook does not match payload")
	}
}

func TestNotifyDismissApprovalForwardsToHubRelayWhenLocalDeferredSkipped(t *testing.T) {
	hubRelay := &phase2CaptureSender{}
	n := NewNotifier(config.NotificationConfig{Enabled: true})
	n.mu.Lock()
	n.hubRelaySender = hubRelay
	n.mu.Unlock()

	// Simulate an unpushed deferred approval entry registered locally.
	n.deferredMu.Lock()
	if n.deferredApprovals == nil {
		n.deferredApprovals = make(map[string]*deferredApproval)
	}
	n.deferredApprovals["action:casc-hub-1:k1"] = &deferredApproval{
		dedupKey:    "action:casc-hub-1:k1",
		cascadeID:   "casc-hub-1",
		approvalKey: "k1",
		timer:       time.NewTimer(time.Hour),
	}
	n.deferredMu.Unlock()
	defer n.CloseDeferredApprovals()

	if err := n.NotifyDismissApproval("casc-hub-1", "k1"); err != nil {
		t.Fatalf("NotifyDismissApproval: %v", err)
	}
	hubRelay.mu.Lock()
	defer hubRelay.mu.Unlock()
	if len(hubRelay.payloads) != 1 || hubRelay.payloads[0].Action != "dismiss_approval" || !hubRelay.payloads[0].Silent {
		t.Fatalf("expected dismiss_approval forwarded to hubRelaySender even when local deferred push skipped, got %+v", hubRelay.payloads)
	}
}

func TestAlertPreferencesStoreRollbackOnWriteFailure(t *testing.T) {
	tmp := t.TempDir()
	// Create a regular file where the parent directory would be so WriteFileAtomic fails.
	blockerFile := filepath.Join(tmp, "not-a-dir")
	if err := os.WriteFile(blockerFile, []byte("x"), 0600); err != nil {
		t.Fatalf("write blocker: %v", err)
	}
	store := NewAlertPreferencesStore(filepath.Join(blockerFile, "prefs.json"))
	before := store.Get()
	wantVal := !before.TaskCompletion
	_, err := store.Update(AlertPreferencesPatch{TaskCompletion: &wantVal})
	if err == nil {
		t.Fatalf("expected Update to fail when path parent is a file")
	}
	after := store.Get()
	if after.TaskCompletion != before.TaskCompletion {
		t.Fatalf("expected in-memory prefs rolled back to %v on write error, got %v", before.TaskCompletion, after.TaskCompletion)
	}
}

func TestLiveActivityPerDeviceCriticalTransitionPreservedOnFailure(t *testing.T) {
	var (
		mu          sync.Mutex
		callsByDev  = make(map[string]int)
		priorities  = make(map[string][]int)
		failDev1Yet = true
	)

	mockRelay := newTestLiveActivityServer(t, func(devTok string, priority int) int {
		mu.Lock()
		defer mu.Unlock()
		callsByDev[devTok]++
		priorities[devTok] = append(priorities[devTok], priority)
		if devTok == strings.Repeat("a", 64) && failDev1Yet {
			failDev1Yet = false
			return http.StatusInternalServerError
		}
		return http.StatusOK
	})
	defer mockRelay.Close()

	store, err := NewPushDeviceStore(filepath.Join(t.TempDir(), "push.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}
	tok1 := strings.Repeat("a", 64)
	tok2 := strings.Repeat("b", 64)
	if err := store.UpsertLiveActivityToken("dev-1", "ios", "casc-la-1", tok1, "production"); err != nil {
		t.Fatalf("UpsertLiveActivityToken dev-1: %v", err)
	}
	if err := store.UpsertLiveActivityToken("dev-2", "ios", "casc-la-1", tok2, "production"); err != nil {
		t.Fatalf("UpsertLiveActivityToken dev-2: %v", err)
	}

	apnsClient := NewAPNsRelayClient(mockRelay.URL, store)
	fakeNow := time.Unix(1_800_000_000, 0)
	disp := NewLiveActivityDispatcher(apnsClient, true)
	disp.nowFunc = func() time.Time { return fakeNow }
	// Mark dev-1 as foreground so routine updates would be suppressed if critical state were lost!
	disp.SetActiveDeviceChecker(func(deviceID string) bool { return deviceID == "dev-1" })

	details := &proxy.TrajectoryDetails{
		CascadeID:          "casc-la-1",
		Status:             "CASCADE_RUN_STATUS_WAITING_FOR_USER",
		Title:              "Approve command",
		TotalSteps:         3,
		PendingInteraction: &proxy.PendingInteraction{Type: "run_command", Target: "go test"},
	}

	// First sync: dev-1 fails (500), dev-2 succeeds (200).
	disp.SyncFromDetails(context.Background(), details)

	// Advance past failure backoff (liveActivityFailBaseBackoff = 15s -> advance 20s) and sync again.
	fakeNow = fakeNow.Add(20 * time.Second)
	disp.SyncFromDetails(context.Background(), details)

	mu.Lock()
	defer mu.Unlock()
	if callsByDev[tok1] != 2 {
		t.Fatalf("expected dev-1 to retry critical WAITING_APPROVAL even while foreground, got %d calls", callsByDev[tok1])
	}
	if len(priorities[tok1]) < 2 || priorities[tok1][1] != 10 {
		t.Fatalf("expected dev-1 retry to keep priority=10 critical transition, got %v", priorities[tok1])
	}
}

func newTestLiveActivityServer(t *testing.T, handler func(tok string, priority int) int) *httpTestServerWrap {
	t.Helper()
	srv := &httpTestServerWrap{}
	srv.start(t, handler)
	return srv
}

type httpTestServerWrap struct {
	URL   string
	close func()
}

func (w *httpTestServerWrap) Close() {
	if w.close != nil {
		w.close()
	}
}

func (w *httpTestServerWrap) start(t *testing.T, fn func(tok string, priority int) int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/push/live-activity", func(rw http.ResponseWriter, r *http.Request) {
		var body struct {
			PushToken string `json:"push_token"`
			Priority  int    `json:"priority"`
		}
		_ = decodeJSONBody(r, &body)
		status := fn(body.PushToken, body.Priority)
		rw.Header().Set("Content-Type", "application/json")
		rw.WriteHeader(status)
		if status == http.StatusOK {
			_, _ = rw.Write([]byte(`{"ok":true,"status":200}`))
		} else {
			_, _ = rw.Write([]byte(`{"ok":false,"status":500,"reason":"InternalServerError"}`))
		}
	})
	s := &http.Server{Handler: mux}
	go func() { _ = s.Serve(ln) }()
	w.URL = "http://" + ln.Addr().String()
	w.close = func() { _ = s.Close() }
}

func decodeJSONBody(r *http.Request, dst any) error {
	defer r.Body.Close()
	buf := make([]byte, 0, 1024)
	tmp := make([]byte, 512)
	for {
		n, err := r.Body.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
		}
		if err != nil {
			break
		}
	}
	return json.Unmarshal(buf, dst)
}
