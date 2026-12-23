package proxy

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/inspector"
)

type stubCLIStopper struct {
	stubCLIWaker
	pauseCalls atomic.Int32
	pauseErr   error
}

func (s *stubCLIStopper) PauseManaged(_ context.Context) (bool, error) {
	s.pauseCalls.Add(1)
	s.mu.Lock()
	wasRunning := s.status.State == inspector.CLISupervisorRunning || s.status.State == inspector.CLISupervisorStarting
	if s.pauseErr == nil {
		s.status.State = inspector.CLISupervisorPaused
		s.status.PID = 0
	}
	s.mu.Unlock()
	if s.pauseErr != nil {
		return false, s.pauseErr
	}
	return wasRunning, nil
}

func newFakeUpstreamRPCServer(t *testing.T, trajectoriesResp string) (*httptest.Server, int) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(trajectoriesResp))
	}))
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse server url: %v", err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}
	return srv, port
}

func TestUpstreamStop_DefaultDisabledAndAuthGuards(t *testing.T) {
	t.Setenv("MGY_ALLOW_REMOTE_STOP", "")
	t.Setenv("MULTIGRAVITY_ALLOW_REMOTE_STOP", "")

	_, port := newFakeUpstreamRPCServer(t, `{"trajectorySummaries":{}}`)
	disc := &dynamicDiscoverer{
		cur: &inspector.InstanceInfo{PID: 4201, Port: port, Scheme: "http", CSRFToken: "tok", IsHealthy: true},
	}
	p := NewProxy(disc)
	defer p.Shutdown()
	p.updateUpstream(*disc.cur)
	p.upstreamLaunch.probeStopCapFn = func(bool) inspector.DesktopStopCapability {
		return inspector.DesktopStopCapability{CanStop: true}
	}

	// 1. Default OFF: /gateway/status must NOT advertise can_stop_upstream.
	stRec := httptest.NewRecorder()
	p.ServeHTTP(stRec, httptest.NewRequest(http.MethodGet, "/gateway/status", nil))
	var st GatewayStatus
	if err := json.Unmarshal(stRec.Body.Bytes(), &st); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if st.Status != "connected" || st.CanStopUpstream {
		t.Fatalf("expected connected status with CanStopUpstream=false by default, got %+v", st)
	}

	// 2. GET must return 405.
	getRec := httptest.NewRecorder()
	p.ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, "/gateway/upstream/stop", nil))
	if getRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /gateway/upstream/stop = %d, want 405", getRec.Code)
	}

	// 3. Default OFF POST must return 403 remote_stop_disabled.
	disReq := httptest.NewRequest(http.MethodPost, "/gateway/upstream/stop", nil)
	disReq.Header.Set("Accept-Language", "en-US")
	disRec := httptest.NewRecorder()
	p.ServeHTTP(disRec, disReq)
	if disRec.Code != http.StatusForbidden {
		t.Fatalf("default POST /gateway/upstream/stop = %d, want 403 (body=%s)", disRec.Code, disRec.Body.String())
	}
	var disResp UpstreamStopResponse
	_ = json.Unmarshal(disRec.Body.Bytes(), &disResp)
	if disResp.Code != "remote_stop_disabled" || containsHan([]byte(disResp.Message)) {
		t.Fatalf("unexpected default-disabled response: %+v", disResp)
	}

	// 4. Enable remote stop, verify unpaired TrustLAN (`lan-*`) and Guest Share are rejected with 403.
	allowStop := true
	p.SetUpstreamLaunchConfig(UpstreamLaunchConfig{AllowRemoteStop: &allowStop})
	p.SetDeviceIDResolver(func(_ *http.Request) string { return "lan-192.168.50.10" })
	lanRec := httptest.NewRecorder()
	p.ServeHTTP(lanRec, httptest.NewRequest(http.MethodPost, "/gateway/upstream/stop", nil))
	if lanRec.Code != http.StatusForbidden {
		t.Fatalf("lan-* stop status = %d, want 403", lanRec.Code)
	}

	p.SetDeviceIDResolver(func(_ *http.Request) string { return "paired-ios-1" })
	guestReq := httptest.NewRequest(http.MethodPost, "/gateway/upstream/stop", nil)
	guestReq = guestReq.WithContext(context.WithValue(guestReq.Context(), auth.GuestShareContextKey, &auth.GuestShare{CascadeID: "c1"}))
	guestRec := httptest.NewRecorder()
	p.ServeHTTP(guestRec, guestReq)
	if guestRec.Code != http.StatusForbidden {
		t.Fatalf("guest stop status = %d, want 403", guestRec.Code)
	}
}

func TestUpstreamStop_BlocksWhenTasksActiveOrUncertain(t *testing.T) {
	_, busyPort := newFakeUpstreamRPCServer(t, `{"trajectorySummaries":{"c1":{"status":"CASCADE_RUN_STATUS_RUNNING"},"c2":{"status":"CASCADE_RUN_STATUS_IDLE","waitingSteps":[{}]}}}`)
	disc := &dynamicDiscoverer{
		cur: &inspector.InstanceInfo{PID: 4301, Port: busyPort, Scheme: "http", CSRFToken: "tok", IsHealthy: true},
	}
	p := NewProxy(disc)
	defer p.Shutdown()
	p.updateUpstream(*disc.cur)
	allowStop := true
	p.SetUpstreamLaunchConfig(UpstreamLaunchConfig{AllowRemoteStop: &allowStop})
	p.upstreamLaunch.probeStopCapFn = func(bool) inspector.DesktopStopCapability {
		return inspector.DesktopStopCapability{CanStop: true}
	}
	var stopCalled atomic.Int32
	p.upstreamLaunch.stopDesktopFn = func(_ context.Context, _ inspector.DesktopStopOptions) error {
		stopCalled.Add(1)
		return nil
	}

	req := httptest.NewRequest(http.MethodPost, "/gateway/upstream/stop", nil)
	req.Header.Set("Accept-Language", "en-US")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("busy POST /gateway/upstream/stop = %d, want 409 (body=%s)", rec.Code, rec.Body.String())
	}
	var resp UpstreamStopResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Code != "active_tasks_running" || resp.ActiveTaskCount != 2 {
		t.Fatalf("unexpected active task block response: %+v", resp)
	}
	if stopCalled.Load() != 0 {
		t.Fatalf("stopDesktopFn must not be invoked when active tasks are running")
	}
}

func TestUpstreamStop_DesktopGracefulSuccessSuppressesAutoLaunchAndResetsOnLaunch(t *testing.T) {
	_, port := newFakeUpstreamRPCServer(t, `{"trajectorySummaries":{"c1":{"status":"CASCADE_RUN_STATUS_IDLE"}}}`)
	disc := &dynamicDiscoverer{
		cur: &inspector.InstanceInfo{PID: 4401, Port: port, Scheme: "http", CSRFToken: "tok", IsHealthy: true},
	}
	p := NewProxy(disc)
	defer p.Shutdown()
	p.updateUpstream(*disc.cur)

	allow := true
	p.SetUpstreamLaunchConfig(UpstreamLaunchConfig{
		AllowRemoteLaunch: &allow,
		AllowRemoteStop:   &allow,
		AutoLaunchMode:    "desktop",
	})
	p.upstreamLaunch.probeStopCapFn = func(bool) inspector.DesktopStopCapability {
		return inspector.DesktopStopCapability{CanStop: true}
	}
	p.upstreamLaunch.probeDesktopFn = func() inspector.DesktopLaunchCapability {
		return inspector.DesktopLaunchCapability{CanLaunch: true, AppPath: "/Applications/Antigravity.app"}
	}
	var launches atomic.Int32
	p.upstreamLaunch.launchDesktopFn = func(_ inspector.DesktopLaunchOptions) error {
		launches.Add(1)
		return nil
	}
	var stops atomic.Int32
	p.upstreamLaunch.stopDesktopFn = func(_ context.Context, opts inspector.DesktopStopOptions) error {
		stops.Add(1)
		if opts.ConnectedPID != 4401 {
			t.Errorf("ConnectedPID = %d, want 4401", opts.ConnectedPID)
		}
		disc.mu.Lock()
		disc.cur = nil
		disc.reason = inspector.ReasonAntigravityNotRunning
		disc.mu.Unlock()
		return nil
	}

	// 1. /gateway/status advertises can_stop_upstream=true, stop_target=desktop
	stRec := httptest.NewRecorder()
	p.ServeHTTP(stRec, httptest.NewRequest(http.MethodGet, "/gateway/status", nil))
	var st GatewayStatus
	_ = json.Unmarshal(stRec.Body.Bytes(), &st)
	if !st.CanStopUpstream || st.StopTarget != "desktop" {
		t.Fatalf("expected can_stop_upstream=true stop_target=desktop, got %+v", st)
	}

	// 2. POST /gateway/upstream/stop succeeds cleanly
	stopRec := httptest.NewRecorder()
	p.ServeHTTP(stopRec, httptest.NewRequest(http.MethodPost, "/gateway/upstream/stop", nil))
	if stopRec.Code != http.StatusOK {
		t.Fatalf("POST /gateway/upstream/stop = %d, want 200 (body=%s)", stopRec.Code, stopRec.Body.String())
	}
	var stopResp UpstreamStopResponse
	_ = json.Unmarshal(stopRec.Body.Bytes(), &stopResp)
	if !stopResp.OK || stopResp.Status != "stopped" || stopResp.Target != "desktop" {
		t.Fatalf("unexpected stop response: %+v", stopResp)
	}
	if stops.Load() != 1 {
		t.Fatalf("stops = %d, want 1", stops.Load())
	}

	// 3. Auto-launch must be suppressed immediately after manual remote stop!
	p.tryAutoLaunchUpstream("desktop")
	if launches.Load() != 0 {
		t.Fatalf("expected auto-launch suppressed after manual remote stop, got launches=%d", launches.Load())
	}

	// 4. Subsequent /gateway/status shows disconnected + can_launch_upstream=true, can_stop_upstream=false
	stAfterRec := httptest.NewRecorder()
	p.ServeHTTP(stAfterRec, httptest.NewRequest(http.MethodGet, "/gateway/status", nil))
	var stAfter GatewayStatus
	_ = json.Unmarshal(stAfterRec.Body.Bytes(), &stAfter)
	if stAfter.Status != "disconnected" || stAfter.CanStopUpstream || !stAfter.CanLaunchUpstream {
		t.Fatalf("expected disconnected + launchable after stop, got %+v", stAfter)
	}

	// 5. Explicit POST /gateway/upstream/launch clears manuallyStopped and launches cleanly.
	launchRec := httptest.NewRecorder()
	p.ServeHTTP(launchRec, httptest.NewRequest(http.MethodPost, "/gateway/upstream/launch", nil))
	if launchRec.Code != http.StatusAccepted || launches.Load() != 1 {
		t.Fatalf("explicit launch after stop: code=%d launches=%d body=%s", launchRec.Code, launches.Load(), launchRec.Body.String())
	}
}

func TestUpstreamStop_GracefulTimeoutAndManagedCLIPause(t *testing.T) {
	_, port := newFakeUpstreamRPCServer(t, `{"trajectorySummaries":{}}`)
	disc := &dynamicDiscoverer{
		cur: &inspector.InstanceInfo{PID: 4501, Port: port, Scheme: "http", CSRFToken: "tok", IsHealthy: true},
	}
	p := NewProxy(disc)
	defer p.Shutdown()
	p.updateUpstream(*disc.cur)
	allow := true
	p.SetUpstreamLaunchConfig(UpstreamLaunchConfig{AllowRemoteStop: &allow})
	p.upstreamLaunch.probeStopCapFn = func(bool) inspector.DesktopStopCapability {
		return inspector.DesktopStopCapability{CanStop: true}
	}
	p.upstreamLaunch.stopDesktopFn = func(_ context.Context, _ inspector.DesktopStopOptions) error {
		return inspector.ErrDesktopStopTimedOut
	}

	// 1. Timeout returns 409 stop_timed_out (no force kill!) and leaves proxy connected.
	req := httptest.NewRequest(http.MethodPost, "/gateway/upstream/stop", nil)
	req.Header.Set("Accept-Language", "en-US")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("timeout stop code = %d, want 409", rec.Code)
	}
	var resp UpstreamStopResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Code != "stop_timed_out" || resp.OK {
		t.Fatalf("unexpected timeout response: %+v", resp)
	}
	if strings.Contains(resp.Message, "Keep in menu bar") {
		t.Fatalf("generic macOS/Linux timeout message should not mention Keep in menu bar: %q", resp.Message)
	}
	if activePort, _ := p.ActiveUpstream(); activePort != port {
		t.Fatalf("expected upstream still active after graceful timeout, got port=%d", activePort)
	}

	// 1b. Windows Keep in menu bar confirmed -> still 409 stop_timed_out (client-compatible), with exact Keep in menu bar guidance.
	p.upstreamLaunch.stopDesktopFn = func(_ context.Context, _ inspector.DesktopStopOptions) error {
		return inspector.ErrDesktopStopKeepInMenuBar
	}
	for _, tc := range []struct {
		lang string
		want string
	}{
		{"en-US", "Keep in menu bar"},
		{"de-DE", "Keep in menu bar"},
		{"zh-CN", "Keep in menu bar"},
	} {
		kReq := httptest.NewRequest(http.MethodPost, "/gateway/upstream/stop", nil)
		kReq.Header.Set("Accept-Language", tc.lang)
		kRec := httptest.NewRecorder()
		p.ServeHTTP(kRec, kReq)
		if kRec.Code != http.StatusConflict {
			t.Fatalf("keep_in_menu_bar (%s) code = %d, want 409", tc.lang, kRec.Code)
		}
		var kResp UpstreamStopResponse
		_ = json.Unmarshal(kRec.Body.Bytes(), &kResp)
		if kResp.Code != "stop_timed_out" || kResp.OK || !strings.Contains(kResp.Message, tc.want) {
			t.Fatalf("keep_in_menu_bar (%s) unexpected response: %+v", tc.lang, kResp)
		}
	}

	// 1c. Windows generic timeout fallback also mentions Keep in menu bar alongside unsaved changes/dialogs.
	p.upstreamLaunch.stopDesktopFn = func(_ context.Context, _ inspector.DesktopStopOptions) error {
		return inspector.ErrDesktopStopWindowsTimedOut
	}
	wReq := httptest.NewRequest(http.MethodPost, "/gateway/upstream/stop", nil)
	wReq.Header.Set("Accept-Language", "en-US")
	wRec := httptest.NewRecorder()
	p.ServeHTTP(wRec, wReq)
	var wResp UpstreamStopResponse
	_ = json.Unmarshal(wRec.Body.Bytes(), &wResp)
	if wRec.Code != http.StatusConflict || wResp.Code != "stop_timed_out" || !strings.Contains(wResp.Message, "Keep in menu bar") {
		t.Fatalf("windows timeout unexpected response (status=%d): %+v", wRec.Code, wResp)
	}

	// 2. Managed CLI stop dispatches to CLISupervisor.PauseManaged without touching Desktop.
	cliSup := &stubCLIStopper{
		stubCLIWaker: stubCLIWaker{
			preferCLI: true,
			status:    inspector.CLISupervisorStatus{State: inspector.CLISupervisorRunning, PID: 4601},
		},
	}
	discCLI := &dynamicDiscoverer{
		cur: &inspector.InstanceInfo{PID: 4601, Port: port, Scheme: "http", CSRFToken: "tok", IsHealthy: true, IsCLI: true},
	}
	pCLI := NewProxy(discCLI)
	defer pCLI.Shutdown()
	pCLI.updateUpstream(*discCLI.cur)
	pCLI.SetUpstreamLaunchConfig(UpstreamLaunchConfig{
		AllowRemoteStop: &allow,
		CLISupervisor:   cliSup,
	})
	var deskCalls atomic.Int32
	pCLI.upstreamLaunch.stopDesktopFn = func(_ context.Context, _ inspector.DesktopStopOptions) error {
		deskCalls.Add(1)
		return nil
	}

	cliRec := httptest.NewRecorder()
	pCLI.ServeHTTP(cliRec, httptest.NewRequest(http.MethodPost, "/gateway/upstream/stop", nil))
	if cliRec.Code != http.StatusOK || cliSup.pauseCalls.Load() != 1 || deskCalls.Load() != 0 {
		t.Fatalf("managed CLI stop: code=%d pauseCalls=%d deskCalls=%d body=%s",
			cliRec.Code, cliSup.pauseCalls.Load(), deskCalls.Load(), cliRec.Body.String())
	}

	// 3. Singleflight concurrent stop returns 202 stopping.
	discSF := &dynamicDiscoverer{
		cur: &inspector.InstanceInfo{PID: 4701, Port: port, Scheme: "http", CSRFToken: "tok", IsHealthy: true},
	}
	pSF := NewProxy(discSF)
	defer pSF.Shutdown()
	pSF.updateUpstream(*discSF.cur)
	pSF.SetUpstreamLaunchConfig(UpstreamLaunchConfig{AllowRemoteStop: &allow})
	pSF.upstreamLaunch.probeStopCapFn = func(bool) inspector.DesktopStopCapability {
		return inspector.DesktopStopCapability{CanStop: true}
	}
	started := make(chan struct{})
	release := make(chan struct{})
	pSF.upstreamLaunch.stopDesktopFn = func(_ context.Context, _ inspector.DesktopStopOptions) error {
		close(started)
		<-release
		discSF.mu.Lock()
		discSF.cur = nil
		discSF.reason = inspector.ReasonAntigravityNotRunning
		discSF.mu.Unlock()
		return nil
	}

	var wg sync.WaitGroup
	rec1 := httptest.NewRecorder()
	wg.Add(1)
	go func() {
		defer wg.Done()
		pSF.ServeHTTP(rec1, httptest.NewRequest(http.MethodPost, "/gateway/upstream/stop", nil))
	}()
	<-started
	rec2 := httptest.NewRecorder()
	pSF.ServeHTTP(rec2, httptest.NewRequest(http.MethodPost, "/gateway/upstream/stop", nil))
	if rec2.Code != http.StatusAccepted {
		t.Fatalf("concurrent stop code = %d, want 202 (body=%s)", rec2.Code, rec2.Body.String())
	}
	close(release)
	wg.Wait()
	if rec1.Code != http.StatusOK {
		t.Fatalf("primary stop code = %d, want 200", rec1.Code)
	}
}
