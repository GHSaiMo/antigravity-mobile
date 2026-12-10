package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/inspector"
)

func TestProxyDetectsExternalAccountSwitchAcrossDisconnectRestart(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)

	// Upstream A: old account
	upstreamA := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetUserStatus") {
			_, _ = w.Write([]byte(`{"userStatus":{"email":"old@example.com","name":"Old User"}}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer upstreamA.Close()
	uA, _ := url.Parse(upstreamA.URL)
	portA, _ := strconv.Atoi(uA.Port())

	// Upstream B: new account (first GetUserStatus fails transiently while OAuth hydrates, then returns new email)
	var bStatusHits atomic.Int32
	upstreamB := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetUserStatus") {
			if bStatusHits.Add(1) == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"error":"hydrating"}`))
				return
			}
			_, _ = w.Write([]byte(`{"userStatus":{"email":"new@example.com","name":"New User"}}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer upstreamB.Close()
	uB, _ := url.Parse(upstreamB.URL)
	portB, _ := strconv.Atoi(uB.Port())

	disc := &dynamicDiscoverer{}
	p := NewProxy(disc)
	defer p.Shutdown()

	var (
		mu       sync.Mutex
		switched []string
	)
	p.SetHubAccountSwitchedSink(func(email string, epoch uint64, reason string) {
		mu.Lock()
		switched = append(switched, email+"|"+reason)
		mu.Unlock()
	})

	// 1. Connect to Upstream A and observe initial email.
	p.updateUpstream(inspector.InstanceInfo{
		PID:       1001,
		Port:      portA,
		CSRFToken: "tokA",
		IsHealthy: true,
	})
	emailA, _, err := p.GetActiveUserStatus()
	if err != nil || emailA != "old@example.com" {
		t.Fatalf("initial GetActiveUserStatus = (%q, %v), want old@example.com", emailA, err)
	}
	epochBefore := cockpit.CurrentAccountEpoch()

	// 2. Simulate desktop account switch: Antigravity exits first (activePort -> 0).
	p.updateUpstream(inspector.InstanceInfo{
		PID:       1001,
		Port:      portA,
		CSRFToken: "tokA",
		IsHealthy: false,
	})

	// 3. Antigravity restarts on a brand-new PID/port/token with the new account.
	p.updateUpstream(inspector.InstanceInfo{
		PID:       2002,
		Port:      portB,
		CSRFToken: "tokB",
		IsHealthy: true,
	})

	// Wait for post-reconnect probe to detect the external account switch and broadcast account_switched.
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		got := append([]string(nil), switched...)
		mu.Unlock()
		if len(got) > 0 {
			if got[0] != "new@example.com|external_switch" {
				t.Fatalf("unexpected account switch event: %v", got)
			}
			if cockpit.CurrentAccountEpoch() <= epochBefore {
				t.Fatalf("expected AccountEpoch to advance after external switch")
			}
			return
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatalf("expected external_switch broadcast after disconnect->reconnect account switch, got none (bStatusHits=%d)", bStatusHits.Load())
}

func TestProxyErrorHandlerAndStatusTriggerRescanAfterUpstreamRestart(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)

	// Live new upstream B that ForceScan will discover.
	upstreamB := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstreamB.Close()
	uB, _ := url.Parse(upstreamB.URL)
	portB, _ := strconv.Atoi(uB.Port())

	// Create and immediately close a listener to get a guaranteed dead loopback port A.
	deadServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	uA, _ := url.Parse(deadServer.URL)
	portA, _ := strconv.Atoi(uA.Port())
	deadServer.Close()

	disc := &dynamicDiscoverer{
		cur: &inspector.InstanceInfo{
			PID:       1001,
			Port:      portA,
			CSRFToken: "tokA",
			IsHealthy: true,
		},
		nextOnForce: &inspector.InstanceInfo{
			PID:       2002,
			Port:      portB,
			CSRFToken: "tokB",
			IsHealthy: true,
		},
	}
	p := NewProxy(disc)
	defer p.Shutdown()

	// 1. Proxy still thinks dead portA is active. Client sends an RPC -> gets 502 from rp.ErrorHandler,
	// which MUST immediately trigger background ForceScan so the next request connects to portB!
	req := httptest.NewRequest(http.MethodPost, "/exa.language_server_pb.LanguageServerService/GetStatus", strings.NewReader("{}"))
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 against dead portA, got %d", rec.Code)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if activePort, _ := p.ActiveUpstream(); activePort == portB {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if activePort, _ := p.ActiveUpstream(); activePort != portB {
		t.Fatalf("expected rp.ErrorHandler to trigger ForceScan and switch activePort to %d, still %d", portB, activePort)
	}

	// 2. Now simulate disconnected state and verify passive GET /gateway/status wakes background rescan.
	disc.mu.Lock()
	disc.cur = &inspector.InstanceInfo{PID: 2002, Port: portB, CSRFToken: "tokB", IsHealthy: false}
	disc.forceCalls = 0
	disc.mu.Unlock()
	p.updateUpstream(inspector.InstanceInfo{PID: 2002, Port: portB, CSRFToken: "tokB", IsHealthy: false})

	stRec := httptest.NewRecorder()
	p.ServeHTTP(stRec, httptest.NewRequest(http.MethodGet, "/gateway/status", nil))
	if stRec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/status = %d, want 200", stRec.Code)
	}
	var st GatewayStatus
	_ = json.Unmarshal(stRec.Body.Bytes(), &st)

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if activePort, _ := p.ActiveUpstream(); activePort == portB {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("expected disconnected GET /gateway/status to trigger background rescan and recover to port %d", portB)
}

func TestHandleWebSocketEnsuresUpstreamWhenDisconnected(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()
	u, _ := url.Parse(upstream.URL)
	port, _ := strconv.Atoi(u.Port())

	disc := &dynamicDiscoverer{
		cur: nil,
		nextOnForce: &inspector.InstanceInfo{
			PID:       3003,
			Port:      port,
			CSRFToken: "tokWS",
			IsHealthy: true,
		},
	}
	p := NewProxy(disc)
	defer p.Shutdown()

	// Priming fetch to /connect-websocket while disconnected must call ensureActiveUpstream -> ForceScan
	// and return 204 No Content instead of 503 Service Unavailable.
	rec := httptest.NewRecorder()
	p.HandleWebSocket(rec, httptest.NewRequest(http.MethodGet, "/connect-websocket", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("HandleWebSocket priming status = %d, want 204 (body=%s)", rec.Code, rec.Body.String())
	}
	if activePort, _ := p.ActiveUpstream(); activePort != port {
		t.Fatalf("activePort = %d, want %d after HandleWebSocket ensureActiveUpstream", activePort, port)
	}
}

func TestHandleAudioDictateEnsuresUpstreamWhenDisconnected(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()
	u, _ := url.Parse(upstream.URL)
	port, _ := strconv.Atoi(u.Port())

	disc := &dynamicDiscoverer{
		cur: nil,
		nextOnForce: &inspector.InstanceInfo{
			PID:       4004,
			Port:      port,
			CSRFToken: "tokDictate",
			IsHealthy: true,
		},
	}
	p := NewProxy(disc)
	defer p.Shutdown()

	// Non-upgrade GET to /gateway/audio/dictate while disconnected must still wake ensureActiveUpstream
	// (getting 400 from websocket upgrader rather than 503 "No upstream").
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/gateway/audio/dictate?cascadeId=cid-1", nil))
	if rec.Code == http.StatusServiceUnavailable {
		t.Fatalf("HandleAudioDictate returned 503 instead of waking upstream via ensureActiveUpstream")
	}
	if activePort, _ := p.ActiveUpstream(); activePort != port {
		t.Fatalf("activePort = %d, want %d after HandleAudioDictate ensureActiveUpstream", activePort, port)
	}
}


