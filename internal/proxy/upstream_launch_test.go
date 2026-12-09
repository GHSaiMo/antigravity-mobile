package proxy

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
)

type stubCLIWaker struct {
	mu        sync.Mutex
	preferCLI bool
	status    inspector.CLISupervisorStatus
	wakeups   int
}

func (s *stubCLIWaker) Wakeup() {
	s.mu.Lock()
	s.wakeups++
	s.mu.Unlock()
}

func (s *stubCLIWaker) PreferCLI() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.preferCLI
}

func (s *stubCLIWaker) Status() inspector.CLISupervisorStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

func (s *stubCLIWaker) wakeupCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.wakeups
}

func TestUpstreamLaunch_MethodAndUnpairedLANRejected(t *testing.T) {
	disc := &dynamicDiscoverer{reason: inspector.ReasonAntigravityNotRunning}
	p := NewProxy(disc)
	defer p.Shutdown()

	// 1. GET must return 405
	recGet := httptest.NewRecorder()
	p.ServeHTTP(recGet, httptest.NewRequest(http.MethodGet, "/gateway/upstream/launch", nil))
	if recGet.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /gateway/upstream/launch status = %d, want 405", recGet.Code)
	}

	// 2. Unpaired TrustLAN device (lan-*) must be rejected with 403 pairing_required
	p.SetDeviceIDResolver(func(_ *http.Request) string { return "lan-192.168.50.88" })
	req := httptest.NewRequest(http.MethodPost, "/gateway/upstream/launch", nil)
	req.Header.Set("Accept-Language", "en-US")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("lan-* launch status = %d, want 403 (body=%s)", rec.Code, rec.Body.String())
	}
	var resp UpstreamLaunchResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Code != "pairing_required" || containsHan([]byte(resp.Message)) {
		t.Fatalf("unexpected lan-* response: %+v", resp)
	}
}

func TestUpstreamLaunch_DesktopSuccessCooldownAndStatusCapabilities(t *testing.T) {
	disc := &dynamicDiscoverer{reason: inspector.ReasonAntigravityNotRunning}
	p := NewProxy(disc)
	defer p.Shutdown()

	allow := true
	p.SetUpstreamLaunchConfig(UpstreamLaunchConfig{
		AllowRemoteLaunch: &allow,
	})
	now := time.Date(2026, 12, 2, 16, 0, 0, 0, time.UTC)
	p.upstreamLaunch.nowFn = func() time.Time { return now }
	p.upstreamLaunch.cooldown = 30 * time.Second
	p.upstreamLaunch.launchingWindow = 20 * time.Second
	p.upstreamLaunch.probeDelays = []time.Duration{5 * time.Millisecond}
	p.upstreamLaunch.probeDesktopFn = func() inspector.DesktopLaunchCapability {
		return inspector.DesktopLaunchCapability{CanLaunch: true, AppPath: "/Applications/Antigravity.app"}
	}
	var launches atomic.Int32
	p.upstreamLaunch.launchDesktopFn = func(_ inspector.DesktopLaunchOptions) error {
		launches.Add(1)
		return nil
	}

	// 1. /gateway/status advertises can_launch_upstream=true, launch_target=desktop
	stRec := httptest.NewRecorder()
	p.ServeHTTP(stRec, httptest.NewRequest(http.MethodGet, "/gateway/status", nil))
	var st GatewayStatus
	if err := json.Unmarshal(stRec.Body.Bytes(), &st); err != nil {
		t.Fatalf("decode /gateway/status: %v", err)
	}
	if !st.CanLaunchUpstream || st.LaunchTarget != "desktop" || st.UpstreamReason != inspector.ReasonAntigravityNotRunning {
		t.Fatalf("unexpected /gateway/status capability: %+v", st)
	}

	// 2. 503 upstream_not_connected also carries can_launch_upstream=true
	errRec := httptest.NewRecorder()
	p.ServeHTTP(errRec, httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId=cid-1", nil))
	if errRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", errRec.Code)
	}
	var errMap map[string]any
	if err := json.Unmarshal(errRec.Body.Bytes(), &errMap); err != nil {
		t.Fatalf("decode 503: %v", err)
	}
	if errMap["can_launch_upstream"] != true || errMap["launch_target"] != "desktop" {
		t.Fatalf("expected can_launch_upstream=true & launch_target=desktop in 503, got %+v", errMap)
	}

	// 3. First POST /gateway/upstream/launch succeeds with 202 launching
	rec1 := httptest.NewRecorder()
	p.ServeHTTP(rec1, httptest.NewRequest(http.MethodPost, "/gateway/upstream/launch", nil))
	if rec1.Code != http.StatusAccepted {
		t.Fatalf("first launch HTTP = %d, want 202 (body=%s)", rec1.Code, rec1.Body.String())
	}
	var r1 UpstreamLaunchResponse
	_ = json.Unmarshal(rec1.Body.Bytes(), &r1)
	if !r1.OK || r1.Status != "launching" || r1.Target != "desktop" {
		t.Fatalf("unexpected first launch response: %+v", r1)
	}
	if launches.Load() != 1 {
		t.Fatalf("launches = %d, want 1", launches.Load())
	}

	// 4. Second POST within launchingWindow (5s later) returns already_starting without double-launching
	now = now.Add(5 * time.Second)
	rec2 := httptest.NewRecorder()
	p.ServeHTTP(rec2, httptest.NewRequest(http.MethodPost, "/gateway/upstream/launch", nil))
	if rec2.Code != http.StatusAccepted {
		t.Fatalf("second launch HTTP = %d, want 202", rec2.Code)
	}
	var r2 UpstreamLaunchResponse
	_ = json.Unmarshal(rec2.Body.Bytes(), &r2)
	if !r2.OK || r2.Status != "already_starting" || launches.Load() != 1 {
		t.Fatalf("expected already_starting with launches=1, got resp=%+v launches=%d", r2, launches.Load())
	}

	// 5. Third POST in cooldown window (25s later) returns cooldown without re-launching
	now = now.Add(20 * time.Second)
	rec3 := httptest.NewRecorder()
	p.ServeHTTP(rec3, httptest.NewRequest(http.MethodPost, "/gateway/upstream/launch", nil))
	if rec3.Code != http.StatusOK {
		t.Fatalf("cooldown launch HTTP = %d, want 200", rec3.Code)
	}
	var r3 UpstreamLaunchResponse
	_ = json.Unmarshal(rec3.Body.Bytes(), &r3)
	if !r3.OK || r3.Status != "cooldown" || r3.CooldownRemainingSec <= 0 || launches.Load() != 1 {
		t.Fatalf("expected cooldown with launches=1, got resp=%+v launches=%d", r3, launches.Load())
	}

	// 6. After cooldown expires (35s total), launch is allowed again
	now = now.Add(10 * time.Second)
	rec4 := httptest.NewRecorder()
	p.ServeHTTP(rec4, httptest.NewRequest(http.MethodPost, "/gateway/upstream/launch", nil))
	if rec4.Code != http.StatusAccepted || launches.Load() != 2 {
		t.Fatalf("post-cooldown launch HTTP=%d launches=%d, want 202 and 2", rec4.Code, launches.Load())
	}
}

func TestUpstreamLaunch_CLISupervisorCoordination(t *testing.T) {
	disc := &dynamicDiscoverer{reason: inspector.ReasonAntigravityNotRunning}
	p := NewProxy(disc)
	defer p.Shutdown()

	cliWaker := &stubCLIWaker{
		preferCLI: true,
		status:    inspector.CLISupervisorStatus{State: inspector.CLISupervisorIdle},
	}
	allow := true
	p.SetUpstreamLaunchConfig(UpstreamLaunchConfig{
		AllowRemoteLaunch: &allow,
		CLISupervisor:     cliWaker,
	})
	var desktopCalls atomic.Int32
	p.upstreamLaunch.probeDesktopFn = func() inspector.DesktopLaunchCapability {
		return inspector.DesktopLaunchCapability{CanLaunch: true, AppPath: "/Applications/Antigravity.app"}
	}
	p.upstreamLaunch.launchDesktopFn = func(_ inspector.DesktopLaunchOptions) error {
		desktopCalls.Add(1)
		return nil
	}
	p.upstreamLaunch.probeDelays = []time.Duration{5 * time.Millisecond}

	// When PreferCLI=true, target must be "cli" and wake CLISupervisor instead of opening Desktop GUI
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/gateway/upstream/launch", nil))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("CLI launch status = %d, want 202 (body=%s)", rec.Code, rec.Body.String())
	}
	var resp UpstreamLaunchResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if !resp.OK || resp.Target != "cli" || resp.Status != "launching" {
		t.Fatalf("unexpected CLI launch resp: %+v", resp)
	}
	if cliWaker.wakeupCount() != 1 || desktopCalls.Load() != 0 {
		t.Fatalf("expected cli wakeup=1 and desktop=0, got wakeup=%d desktop=%d", cliWaker.wakeupCount(), desktopCalls.Load())
	}
}

func TestUpstreamLaunch_DisabledHeadlessSessionZeroAndNonLaunchableReasons(t *testing.T) {
	prev := i18n.GetNativeLocale()
	t.Cleanup(func() { i18n.SetNativeLocale(prev) })
	i18n.SetNativeLocale("zh-CN")

	// 1. Remote launch disabled => 403 remote_launch_disabled + can_launch_upstream=false
	disc := &dynamicDiscoverer{reason: inspector.ReasonAntigravityNotRunning}
	p := NewProxy(disc)
	defer p.Shutdown()
	deny := false
	p.SetUpstreamLaunchConfig(UpstreamLaunchConfig{AllowRemoteLaunch: &deny})
	p.upstreamLaunch.probeDesktopFn = func() inspector.DesktopLaunchCapability {
		return inspector.DesktopLaunchCapability{CanLaunch: true}
	}

	req := httptest.NewRequest(http.MethodPost, "/gateway/upstream/launch", nil)
	req.Header.Set("Accept-Language", "en-US")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("disabled launch HTTP = %d, want 403", rec.Code)
	}
	var rDisabled UpstreamLaunchResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &rDisabled)
	if rDisabled.Code != "remote_launch_disabled" || containsHan([]byte(rDisabled.Message)) {
		t.Fatalf("unexpected disabled response: %+v", rDisabled)
	}

	reqTr := httptest.NewRequest(http.MethodPost, "/gateway/upstream/launch", nil)
	reqTr.Header.Set("Accept-Language", "tr-TR")
	recTr := httptest.NewRecorder()
	p.ServeHTTP(recTr, reqTr)
	var rDisabledTr UpstreamLaunchResponse
	_ = json.Unmarshal(recTr.Body.Bytes(), &rDisabledTr)
	if rDisabledTr.Code != "remote_launch_disabled" || containsHan([]byte(rDisabledTr.Message)) || !strings.Contains(rDisabledTr.Message, "devre dışı") {
		t.Fatalf("unexpected Turkish disabled response: %+v", rDisabledTr)
	}

	// 2. Headless Hub => 409 headless_hub
	allow := true
	p.SetUpstreamLaunchConfig(UpstreamLaunchConfig{Headless: true, AllowRemoteLaunch: &allow})
	recHeadless := httptest.NewRecorder()
	p.ServeHTTP(recHeadless, httptest.NewRequest(http.MethodPost, "/gateway/upstream/launch", nil))
	if recHeadless.Code != http.StatusConflict {
		t.Fatalf("headless launch HTTP = %d, want 409", recHeadless.Code)
	}
	var rHeadless UpstreamLaunchResponse
	_ = json.Unmarshal(recHeadless.Body.Bytes(), &rHeadless)
	if rHeadless.Code != "headless_hub" {
		t.Fatalf("headless code = %q, want headless_hub", rHeadless.Code)
	}

	// 3. Windows Session 0 non-interactive => 409 non_interactive_session (zero Han leak for en-US)
	p.SetUpstreamLaunchConfig(UpstreamLaunchConfig{Headless: false, AllowRemoteLaunch: &allow})
	p.upstreamLaunch.probeDesktopFn = func() inspector.DesktopLaunchCapability {
		return inspector.DesktopLaunchCapability{CanLaunch: false, Reason: inspector.LaunchReasonNonInteractiveSession}
	}
	reqS0 := httptest.NewRequest(http.MethodPost, "/gateway/upstream/launch", nil)
	reqS0.Header.Set("Accept-Language", "en-US")
	recS0 := httptest.NewRecorder()
	p.ServeHTTP(recS0, reqS0)
	if recS0.Code != http.StatusConflict {
		t.Fatalf("session0 HTTP = %d, want 409", recS0.Code)
	}
	var rS0 UpstreamLaunchResponse
	_ = json.Unmarshal(recS0.Body.Bytes(), &rS0)
	if rS0.Code != inspector.LaunchReasonNonInteractiveSession || containsHan([]byte(rS0.Message)) || !strings.Contains(rS0.Message, "Session 0") {
		t.Fatalf("unexpected session0 response: %+v", rS0)
	}

	// 4. Launch runtime error (ErrDesktopGUISessionUnavailable) maps to 409 gui_session_unavailable
	p.upstreamLaunch.probeDesktopFn = func() inspector.DesktopLaunchCapability {
		return inspector.DesktopLaunchCapability{CanLaunch: true}
	}
	p.upstreamLaunch.launchDesktopFn = func(_ inspector.DesktopLaunchOptions) error {
		return inspector.ErrDesktopGUISessionUnavailable
	}
	recGUI := httptest.NewRecorder()
	p.ServeHTTP(recGUI, httptest.NewRequest(http.MethodPost, "/gateway/upstream/launch", nil))
	if recGUI.Code != http.StatusConflict {
		t.Fatalf("gui unavailable HTTP = %d, want 409", recGUI.Code)
	}
	var rGUI UpstreamLaunchResponse
	_ = json.Unmarshal(recGUI.Body.Bytes(), &rGUI)
	if rGUI.Code != inspector.LaunchReasonGUISessionUnavailable {
		t.Fatalf("gui code = %q, want %s", rGUI.Code, inspector.LaunchReasonGUISessionUnavailable)
	}

	// 5. ls_not_ready short-circuits to 200 already_starting without launching
	discNotReady := &dynamicDiscoverer{reason: inspector.ReasonLSNotReady}
	pNR := NewProxy(discNotReady)
	defer pNR.Shutdown()
	pNR.SetUpstreamLaunchConfig(UpstreamLaunchConfig{AllowRemoteLaunch: &allow})
	pNR.upstreamLaunch.probeDesktopFn = func() inspector.DesktopLaunchCapability {
		return inspector.DesktopLaunchCapability{CanLaunch: true}
	}
	pNR.upstreamLaunch.launchDesktopFn = func(_ inspector.DesktopLaunchOptions) error {
		return errors.New("must not be called for ls_not_ready")
	}
	pNR.upstreamLaunch.probeDelays = []time.Duration{5 * time.Millisecond}
	recNR := httptest.NewRecorder()
	pNR.ServeHTTP(recNR, httptest.NewRequest(http.MethodPost, "/gateway/upstream/launch", nil))
	if recNR.Code != http.StatusOK {
		t.Fatalf("ls_not_ready HTTP = %d, want 200", recNR.Code)
	}
	var rNR UpstreamLaunchResponse
	_ = json.Unmarshal(recNR.Body.Bytes(), &rNR)
	if !rNR.OK || rNR.Status != "already_starting" {
		t.Fatalf("ls_not_ready resp = %+v, want already_starting", rNR)
	}
}

func TestUpstreamLaunch_OptInAutoLaunchOnActiveRPCOnly(t *testing.T) {
	disc := &dynamicDiscoverer{reason: inspector.ReasonAntigravityNotRunning}
	p := NewProxy(disc)
	defer p.Shutdown()

	allow := true
	p.SetUpstreamLaunchConfig(UpstreamLaunchConfig{
		AllowRemoteLaunch: &allow,
		AutoLaunchMode:    "desktop",
	})
	p.upstreamLaunch.probeDesktopFn = func() inspector.DesktopLaunchCapability {
		return inspector.DesktopLaunchCapability{CanLaunch: true}
	}
	p.upstreamLaunch.probeDelays = []time.Duration{5 * time.Millisecond}

	launchedCh := make(chan struct{}, 2)
	var launches atomic.Int32
	p.upstreamLaunch.launchDesktopFn = func(_ inspector.DesktopLaunchOptions) error {
		launches.Add(1)
		launchedCh <- struct{}{}
		return nil
	}

	// 1. Passive /gateway/status poll MUST NOT trigger auto-launch
	p.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/gateway/status", nil))
	time.Sleep(25 * time.Millisecond)
	if launches.Load() != 0 {
		t.Fatalf("passive /gateway/status triggered auto-launch (count=%d)", launches.Load())
	}

	// 2. Active RPC (/gateway/cascade/messages) DOES trigger async auto-launch once
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId=cid-auto", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 while launching, got %d", rec.Code)
	}
	select {
	case <-launchedCh:
	case <-time.After(1 * time.Second):
		t.Fatal("expected opt-in auto-launch to trigger on active RPC")
	}
	if launches.Load() != 1 {
		t.Fatalf("launches = %d, want 1", launches.Load())
	}
}

func TestUpstreamLaunch_TypedNilCLISupervisorIgnored(t *testing.T) {
	disc := &dynamicDiscoverer{reason: inspector.ReasonAntigravityNotRunning}
	p := NewProxy(disc)
	defer p.Shutdown()

	allow := true
	var nilSup *inspector.CLISupervisor
	p.SetUpstreamLaunchConfig(UpstreamLaunchConfig{
		AllowRemoteLaunch: &allow,
		CLISupervisor:     nilSup,
	})
	p.upstreamLaunch.probeDesktopFn = func() inspector.DesktopLaunchCapability {
		return inspector.DesktopLaunchCapability{
			CanLaunch: false,
			Reason:    inspector.LaunchReasonAppNotFound,
		}
	}

	capInfo := p.inspectUpstreamLaunchCapability(false)
	if capInfo.CanLaunch || capInfo.Target != "desktop" || capInfo.Reason != inspector.LaunchReasonAppNotFound {
		t.Fatalf("typed-nil CLISupervisor must not advertise CLI fallback launch; got %+v", capInfo)
	}

	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/gateway/upstream/launch", nil))
	if rec.Code != http.StatusConflict {
		t.Fatalf("POST /gateway/upstream/launch status = %d, want 409 (body=%s)", rec.Code, rec.Body.String())
	}
	var resp UpstreamLaunchResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.OK || resp.Code != inspector.LaunchReasonAppNotFound {
		t.Fatalf("unexpected response for typed-nil CLISupervisor: %+v", resp)
	}
}
