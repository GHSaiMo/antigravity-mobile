package relay

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func fetchHealthzMap(t *testing.T, srvURL, ctrlHost string) map[string]any {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, srvURL+"/healthz", nil)
	if err != nil {
		t.Fatalf("new healthz req: %v", err)
	}
	req.Host = ctrlHost
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do healthz: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("healthz status = %d, want 200", resp.StatusCode)
	}
	var m map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		t.Fatalf("decode healthz: %v", err)
	}
	return m
}

func startLocalTestBackend(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("biz:" + r.URL.Path))
	}))
}

func waitUntil(t *testing.T, timeout time.Duration, cond func() bool, desc string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for: %s", desc)
}

func TestEcoHealthzMetricsAndBusinessPathExclusion(t *testing.T) {
	const secret = "eco-metrics-secret-123456"
	const ctrlHost = "relay.test.local"

	var clockMu sync.Mutex
	curTime := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	nowFn := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return curTime
	}
	advance := func(d time.Duration) {
		clockMu.Lock()
		curTime = curTime.Add(d)
		clockMu.Unlock()
	}

	srv, err := NewServer(ServerConfig{
		SigningSecret:          secret,
		ControlHosts:           []string{ctrlHost},
		AllowedSuffixes:        []string{".test.local"},
		IdleEvictTimeout:       -1,
		IdleEvictSweepInterval: -1,
		SIDStatsSweepInterval:  -1,
		NowFunc:                nowFn,
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()

	ts := httptest.NewServer(srv)
	defer ts.Close()
	wsBase := "ws" + strings.TrimPrefix(ts.URL, "http") + TunnelUpgradePath

	backend := startLocalTestBackend(t)
	defer backend.Close()
	localAddr := strings.TrimPrefix(backend.URL, "http://")

	ecoDomain := "r-aaaa1111.test.local"
	ecoTok, err := SignToken(secret, TokenClaims{ShortID: "aaaa1111", OwnerHash: "0123456789abcdef0123456789abcdef", Domain: ecoDomain, Region: "ap"})
	if err != nil {
		t.Fatalf("SignToken eco: %v", err)
	}
	legacyDomain := "r-bbbb2222.test.local"
	legacyTok, err := SignToken(secret, TokenClaims{ShortID: "bbbb2222", OwnerHash: "fedcba9876543210fedcba9876543210", Domain: legacyDomain, Region: "ap"})
	if err != nil {
		t.Fatalf("SignToken legacy: %v", err)
	}

	ecoPool, err := NewPoolProvider(PoolConfig{
		Nodes: []NodeConfig{{
			ID: "n1", Region: "ap", Priority: 1,
			Endpoint: wsBase, HealthURL: ts.URL + "/healthz",
			Subdomain: ecoDomain, URL: "http://" + ecoDomain, Token: ecoTok,
		}},
		LocalAddr:         localAddr,
		ConnsPerNode:      1,
		EnableEcoProtocol: true,
	})
	if err != nil {
		t.Fatalf("NewPoolProvider eco: %v", err)
	}
	legacyPool, err := NewPoolProvider(PoolConfig{
		Nodes: []NodeConfig{{
			ID: "n1", Region: "ap", Priority: 1,
			Endpoint: wsBase, HealthURL: ts.URL + "/healthz",
			Subdomain: legacyDomain, URL: "http://" + legacyDomain, Token: legacyTok,
		}},
		LocalAddr:         localAddr,
		ConnsPerNode:      1,
		EnableEcoProtocol: false,
	})
	if err != nil {
		t.Fatalf("NewPoolProvider legacy: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := ecoPool.Start(ctx); err != nil {
		t.Fatalf("ecoPool.Start: %v", err)
	}
	defer ecoPool.Stop()
	if err := legacyPool.Start(ctx); err != nil {
		t.Fatalf("legacyPool.Start: %v", err)
	}
	defer legacyPool.Stop()

	waitUntil(t, 5*time.Second, func() bool { return srv.ActiveTunnels() == 2 }, "both tunnels connected")

	hz := fetchHealthzMap(t, ts.URL, ctrlHost)
	if int(hz["eco_capable_tunnels"].(float64)) != 1 || int(hz["legacy_protocol_tunnels"].(float64)) != 1 {
		t.Fatalf("unexpected protocol split: eco=%v legacy=%v", hz["eco_capable_tunnels"], hz["legacy_protocol_tunnels"])
	}
	if int(hz["active_1h_tunnels"].(float64)) != 0 {
		t.Fatalf("expected active_1h_tunnels=0 before traffic, got %v", hz["active_1h_tunnels"])
	}

	// Send /healthz through ecoDomain: must NOT mark tunnel as business-active.
	probeReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/healthz", nil)
	probeReq.Host = ecoDomain
	probeResp, err := http.DefaultClient.Do(probeReq)
	if err != nil {
		t.Fatalf("proxy /healthz: %v", err)
	}
	_, _ = io.Copy(io.Discard, probeResp.Body)
	probeResp.Body.Close()
	if probeResp.StatusCode != http.StatusOK {
		t.Fatalf("proxy /healthz status = %d", probeResp.StatusCode)
	}

	advance(5 * time.Second) // bust healthz 2s cache
	hz = fetchHealthzMap(t, ts.URL, ctrlHost)
	if int(hz["active_1h_tunnels"].(float64)) != 0 {
		t.Fatalf("/healthz probe must not count as business stream: active_1h=%v", hz["active_1h_tunnels"])
	}

	// Send real business request through ecoDomain.
	bizReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/conversations", nil)
	bizReq.Host = ecoDomain
	bizResp, err := http.DefaultClient.Do(bizReq)
	if err != nil {
		t.Fatalf("proxy business: %v", err)
	}
	body, _ := io.ReadAll(bizResp.Body)
	bizResp.Body.Close()
	if bizResp.StatusCode != http.StatusOK || string(body) != "biz:/api/v1/conversations" {
		t.Fatalf("unexpected business response: status=%d body=%q", bizResp.StatusCode, string(body))
	}

	advance(5 * time.Second)
	hz = fetchHealthzMap(t, ts.URL, ctrlHost)
	if int(hz["active_1h_tunnels"].(float64)) != 1 {
		t.Fatalf("expected active_1h_tunnels=1 after business traffic, got %v", hz["active_1h_tunnels"])
	}

	// Advance 25 hours: both tunnels should be idle_24h=2, active_1h=0.
	advance(25 * time.Hour)
	hz = fetchHealthzMap(t, ts.URL, ctrlHost)
	if int(hz["idle_24h_tunnels"].(float64)) != 2 || int(hz["active_1h_tunnels"].(float64)) != 0 {
		t.Fatalf("after 25h expected idle_24h=2 active_1h=0, got idle_24h=%v active_1h=%v", hz["idle_24h_tunnels"], hz["active_1h_tunnels"])
	}

	// Advance another 7 days: both tunnels should be idle_7d=2.
	advance(7 * 24 * time.Hour)
	hz = fetchHealthzMap(t, ts.URL, ctrlHost)
	if int(hz["idle_7d_tunnels"].(float64)) != 2 {
		t.Fatalf("after 8d expected idle_7d=2, got %v", hz["idle_7d_tunnels"])
	}
}

func TestPoolEcoDownscaleAndZeroMsScaleUp(t *testing.T) {
	const secret = "eco-downscale-secret-123456"
	const ctrlHost = "relay.test.local"

	srv, err := NewServer(ServerConfig{
		SigningSecret:          secret,
		ControlHosts:           []string{ctrlHost},
		AllowedSuffixes:        []string{".test.local"},
		IdleEvictTimeout:       -1,
		IdleEvictSweepInterval: -1,
		SIDStatsSweepInterval:  -1,
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()

	ts := httptest.NewServer(srv)
	defer ts.Close()
	wsBase := "ws" + strings.TrimPrefix(ts.URL, "http") + TunnelUpgradePath

	backend := startLocalTestBackend(t)
	defer backend.Close()
	localAddr := strings.TrimPrefix(backend.URL, "http://")

	domain := "r-cccc3333.test.local"
	tok, err := SignToken(secret, TokenClaims{ShortID: "cccc3333", OwnerHash: "11112222333344445555666677778888", Domain: domain, Region: "ap"})
	if err != nil {
		t.Fatalf("SignToken: %v", err)
	}

	pool, err := NewPoolProvider(PoolConfig{
		Nodes: []NodeConfig{{
			ID: "n1", Region: "ap", Priority: 1,
			Endpoint: wsBase, HealthURL: ts.URL + "/healthz",
			Subdomain: domain, URL: "http://" + domain, Token: tok,
		}},
		LocalAddr:         localAddr,
		ConnsPerNode:      3,
		EnableEcoProtocol: true,
		IdleEcoDelay:      180 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewPoolProvider: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := pool.Start(ctx); err != nil {
		t.Fatalf("pool.Start: %v", err)
	}
	defer pool.Stop()

	// L0 full speed: 3 parallel connections.
	waitUntil(t, 4*time.Second, func() bool { return srv.ActiveConns() == 3 }, "L0 3 active conns")
	if pool.IsEcoStandby() {
		t.Fatalf("expected L0 active state initially")
	}

	// Idle past IdleEcoDelay -> downscale to L1 single-slot (1 active conn, tunnel stays online).
	waitUntil(t, 4*time.Second, func() bool {
		return pool.IsEcoStandby() && srv.ActiveConns() == 1 && srv.ActiveTunnels() == 1
	}, "L1 downscale to 1 conn")

	// First business request succeeds with 0ms reconnect wait over slot 0.
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/ping", nil)
	req.Host = domain
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request over L1 slot 0: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != "biz:/api/v1/ping" {
		t.Fatalf("unexpected L1 response: status=%d body=%q", resp.StatusCode, string(body))
	}

	// Business activity signal scales back up to 3 parallel connections asynchronously.
	pool.NoteBusinessActivity()
	waitUntil(t, 4*time.Second, func() bool {
		return !pool.IsEcoStandby() && srv.ActiveConns() == 3
	}, "L1 -> L0 async scale-up to 3 conns")
}

func TestServerIdleEvictionClose4000ProtectsLegacyAndAvoidsFailoverStorm(t *testing.T) {
	const secret = "eco-evict-secret-123456"
	const ctrlHostA = "relay-a.test.local"
	const ctrlHostB = "relay-b.test.local"

	var clockMu sync.Mutex
	curTime := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	nowFn := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return curTime
	}

	srvA, err := NewServer(ServerConfig{
		SigningSecret:          secret,
		ControlHosts:           []string{ctrlHostA},
		AllowedSuffixes:        []string{".a.test.local"},
		IdleEvictTimeout:       1 * time.Hour,
		IdleEvictSweepInterval: -1,
		IdleEvictHighWaterPct:  -1,
		SIDStatsSweepInterval:  -1,
		NowFunc:                nowFn,
	})
	if err != nil {
		t.Fatalf("NewServer A: %v", err)
	}
	defer srvA.Close()
	tsA := httptest.NewServer(srvA)
	defer tsA.Close()

	srvB, err := NewServer(ServerConfig{
		SigningSecret:          secret,
		ControlHosts:           []string{ctrlHostB},
		AllowedSuffixes:        []string{".b.test.local"},
		IdleEvictTimeout:       -1,
		IdleEvictSweepInterval: -1,
		SIDStatsSweepInterval:  -1,
		NowFunc:                nowFn,
	})
	if err != nil {
		t.Fatalf("NewServer B: %v", err)
	}
	defer srvB.Close()
	tsB := httptest.NewServer(srvB)
	defer tsB.Close()

	backend := startLocalTestBackend(t)
	defer backend.Close()
	localAddr := strings.TrimPrefix(backend.URL, "http://")

	ecoDomainA := "r-dddd4444.a.test.local"
	ecoDomainB := "r-dddd4444.b.test.local"
	ecoTokA, _ := SignToken(secret, TokenClaims{ShortID: "dddd4444", OwnerHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Domain: ecoDomainA, Region: "ap"})
	ecoTokB, _ := SignToken(secret, TokenClaims{ShortID: "dddd4444", OwnerHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Domain: ecoDomainB, Region: "ap"})

	legacyDomainA := "r-eeee5555.a.test.local"
	legacyTokA, _ := SignToken(secret, TokenClaims{ShortID: "eeee5555", OwnerHash: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", Domain: legacyDomainA, Region: "ap"})

	var standbyCalls atomic.Int32
	var allFailedCalls atomic.Int32
	var standbyReason atomic.Value

	ecoPool, err := NewPoolProvider(PoolConfig{
		Nodes: []NodeConfig{
			{
				ID: "node-a", Region: "ap", Priority: 1,
				Endpoint:  "ws" + strings.TrimPrefix(tsA.URL, "http") + TunnelUpgradePath,
				HealthURL: tsA.URL + "/healthz", Subdomain: ecoDomainA, URL: "http://" + ecoDomainA, Token: ecoTokA,
			},
			{
				ID: "node-b", Region: "ap", Priority: 2,
				Endpoint:  "ws" + strings.TrimPrefix(tsB.URL, "http") + TunnelUpgradePath,
				HealthURL: tsB.URL + "/healthz", Subdomain: ecoDomainB, URL: "http://" + ecoDomainB, Token: ecoTokB,
			},
		},
		LocalAddr:         localAddr,
		ConnsPerNode:      2,
		EnableEcoProtocol: true,
		OnServerIdleStandby: func(_ NodeConfig, reason string) time.Duration {
			standbyReason.Store(reason)
			standbyCalls.Add(1)
			return 0 // transition directly to L2 dormant
		},
		OnAllFailed: func() {
			allFailedCalls.Add(1)
		},
	})
	if err != nil {
		t.Fatalf("NewPoolProvider eco: %v", err)
	}

	legacyPool, err := NewPoolProvider(PoolConfig{
		Nodes: []NodeConfig{{
			ID: "node-a", Region: "ap", Priority: 1,
			Endpoint:  "ws" + strings.TrimPrefix(tsA.URL, "http") + TunnelUpgradePath,
			HealthURL: tsA.URL + "/healthz", Subdomain: legacyDomainA, URL: "http://" + legacyDomainA, Token: legacyTokA,
		}},
		LocalAddr:         localAddr,
		ConnsPerNode:      1,
		EnableEcoProtocol: false,
	})
	if err != nil {
		t.Fatalf("NewPoolProvider legacy: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := ecoPool.Start(ctx); err != nil {
		t.Fatalf("ecoPool.Start: %v", err)
	}
	defer ecoPool.Stop()
	if err := legacyPool.Start(ctx); err != nil {
		t.Fatalf("legacyPool.Start: %v", err)
	}
	defer legacyPool.Stop()

	// Ensure ecoPool pins to node-a (priority 1, same localhost RTT).
	waitUntil(t, 4*time.Second, func() bool {
		return srvA.ActiveTunnels() == 2 && srvA.ActiveConns() == 3
	}, "eco + legacy connected to node-a")

	// Advance clock past 1h idle eviction threshold and sweep.
	clockMu.Lock()
	curTime = curTime.Add(2 * time.Hour)
	nowAfter := curTime
	clockMu.Unlock()

	evicted := srvA.SweepIdleTunnels(nowAfter)
	if evicted != 1 {
		t.Fatalf("expected exactly 1 eco tunnel evicted (legacy protected), got %d", evicted)
	}

	// Eco client receives Close 4000 -> enters dormant without failing over to node-b or calling OnAllFailed.
	waitUntil(t, 4*time.Second, func() bool {
		return ecoPool.IsDormant() && standbyCalls.Load() == 1 && srvA.ActiveTunnels() == 1
	}, "ecoPool enters dormant on Close 4000 while legacy remains connected")

	time.Sleep(150 * time.Millisecond)
	if srvB.ActiveTunnels() != 0 {
		t.Fatalf("Close 4000 must NOT fail over to sibling node-b; node-b active_tunnels=%d", srvB.ActiveTunnels())
	}
	if allFailedCalls.Load() != 0 {
		t.Fatalf("Close 4000 must NOT trigger OnAllFailed; got %d", allFailedCalls.Load())
	}
	if gotReason, _ := standbyReason.Load().(string); gotReason != "idle_timeout" {
		t.Fatalf("standby reason = %q, want idle_timeout", gotReason)
	}

	// Wake ecoPool -> reconnects cleanly and serves traffic again.
	ecoPool.Wake("user_resumed")
	waitUntil(t, 4*time.Second, func() bool {
		return !ecoPool.IsDormant() && srvA.ActiveTunnels() == 2
	}, "ecoPool reconnected after Wake")

	req, _ := http.NewRequest(http.MethodGet, tsA.URL+"/api/v1/reconnected", nil)
	req.Host = ecoDomainA
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("proxy after wake: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != "biz:/api/v1/reconnected" {
		t.Fatalf("unexpected response after wake: status=%d body=%q", resp.StatusCode, string(body))
	}
}

func TestServerHighWaterLRUEviction(t *testing.T) {
	const secret = "eco-lru-secret-123456"
	const ctrlHost = "relay.test.local"

	var clockMu sync.Mutex
	curTime := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	nowFn := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return curTime
	}

	srv, err := NewServer(ServerConfig{
		SigningSecret:          secret,
		ControlHosts:           []string{ctrlHost},
		AllowedSuffixes:        []string{".test.local"},
		MaxTunnels:             4,
		IdleEvictTimeout:       -1, // test high-water LRU independently of hard timeout
		IdleEvictSweepInterval: -1,
		IdleEvictHighWaterPct:  75, // 75% of 4 = 3 tunnels triggers eviction down to 2
		HighWaterMinIdle:       10 * time.Minute,
		SIDStatsSweepInterval:  -1,
		NowFunc:                nowFn,
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()
	ts := httptest.NewServer(srv)
	defer ts.Close()
	wsBase := "ws" + strings.TrimPrefix(ts.URL, "http") + TunnelUpgradePath

	backend := startLocalTestBackend(t)
	defer backend.Close()
	localAddr := strings.TrimPrefix(backend.URL, "http://")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	makeEco := func(sid string) (*PoolProvider, string) {
		dom := "r-" + sid + ".test.local"
		tok, _ := SignToken(secret, TokenClaims{ShortID: sid, OwnerHash: sid + sid + sid + sid, Domain: dom, Region: "ap"})
		p, pErr := NewPoolProvider(PoolConfig{
			Nodes: []NodeConfig{{
				ID: "n1", Region: "ap", Priority: 1,
				Endpoint: wsBase, HealthURL: ts.URL + "/healthz",
				Subdomain: dom, URL: "http://" + dom, Token: tok,
			}},
			LocalAddr:         localAddr,
			ConnsPerNode:      1,
			EnableEcoProtocol: true,
			OnServerIdleStandby: func(_ NodeConfig, _ string) time.Duration {
				return 0
			},
		})
		if pErr != nil {
			t.Fatalf("NewPoolProvider %s: %v", sid, pErr)
		}
		if err := p.Start(ctx); err != nil {
			t.Fatalf("Start %s: %v", sid, err)
		}
		t.Cleanup(p.Stop)
		return p, dom
	}

	// Connect T1 at t=0, T2 at t=+15m, T3 at t=+35m.
	p1, _ := makeEco("11110001")
	waitUntil(t, 4*time.Second, func() bool { return srv.ActiveTunnels() == 1 }, "T1 connected")

	clockMu.Lock()
	curTime = curTime.Add(15 * time.Minute)
	clockMu.Unlock()
	p2, _ := makeEco("22220002")
	waitUntil(t, 4*time.Second, func() bool { return srv.ActiveTunnels() == 2 }, "T2 connected")

	clockMu.Lock()
	curTime = curTime.Add(20 * time.Minute) // now t=+35m (T1 idle 35m, T2 idle 20m, T3 idle 0m)
	nowSweep := curTime
	clockMu.Unlock()
	p3, _ := makeEco("33330003")
	waitUntil(t, 4*time.Second, func() bool { return srv.ActiveTunnels() == 3 }, "T3 connected")

	evicted := srv.SweepIdleTunnels(nowSweep)
	if evicted != 1 {
		t.Fatalf("expected 1 LRU eviction at 75%% high-water, got %d", evicted)
	}
	waitUntil(t, 4*time.Second, func() bool {
		return p1.IsDormant() && !p2.IsDormant() && !p3.IsDormant() && srv.ActiveTunnels() == 2
	}, "oldest idle tunnel T1 evicted while newer T2 and T3 remain online")
}

func TestPoolStartDormantZeroNetworkUntilWake(t *testing.T) {
	const secret = "eco-dormant-boot-secret-123"
	const ctrlHost = "relay.test.local"

	srv, err := NewServer(ServerConfig{
		SigningSecret:          secret,
		ControlHosts:           []string{ctrlHost},
		AllowedSuffixes:        []string{".test.local"},
		IdleEvictTimeout:       -1,
		IdleEvictSweepInterval: -1,
		SIDStatsSweepInterval:  -1,
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()
	ts := httptest.NewServer(srv)
	defer ts.Close()
	wsBase := "ws" + strings.TrimPrefix(ts.URL, "http") + TunnelUpgradePath

	backend := startLocalTestBackend(t)
	defer backend.Close()
	localAddr := strings.TrimPrefix(backend.URL, "http://")

	domain := "r-ffff6666.test.local"
	tok, _ := SignToken(secret, TokenClaims{ShortID: "ffff6666", OwnerHash: "cccccccccccccccccccccccccccccccc", Domain: domain, Region: "ap"})

	var probeHits atomic.Int32
	var refreshHits atomic.Int32
	probeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		probeHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer probeSrv.Close()

	node := NodeConfig{
		ID: "n1", Region: "ap", Priority: 1,
		Endpoint: wsBase, HealthURL: probeSrv.URL + "/healthz",
		Subdomain: domain, URL: "http://" + domain, Token: tok,
	}

	pool, err := NewPoolProvider(PoolConfig{
		Nodes:             []NodeConfig{node},
		LocalAddr:         localAddr,
		ConnsPerNode:      1,
		EnableEcoProtocol: true,
		StartDormant:      true,
		ReprobeInterval:   30 * time.Millisecond,
		RefreshInterval:   30 * time.Millisecond,
		RefreshFunc: func(_ context.Context) ([]NodeConfig, error) {
			refreshHits.Add(1)
			return []NodeConfig{node}, nil
		},
	})
	if err != nil {
		t.Fatalf("NewPoolProvider: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := pool.Start(ctx); err != nil {
		t.Fatalf("pool.Start: %v", err)
	}
	defer pool.Stop()

	time.Sleep(150 * time.Millisecond)
	if !pool.IsDormant() {
		t.Fatalf("expected pool to start in dormant state")
	}
	if probeHits.Load() != 0 || refreshHits.Load() != 0 || srv.ActiveTunnels() != 0 {
		t.Fatalf("StartDormant must perform zero network activity: probes=%d refreshes=%d tunnels=%d",
			probeHits.Load(), refreshHits.Load(), srv.ActiveTunnels())
	}

	// Wake triggers initial refresh, probe, and tunnel connect.
	pool.Wake("pair_session")
	waitUntil(t, 4*time.Second, func() bool {
		return !pool.IsDormant() && srv.ActiveTunnels() == 1
	}, "pool wakes and connects on Wake()")
	if refreshHits.Load() == 0 {
		t.Fatalf("expected wakeup to refresh pool nodes at least once")
	}
}

func TestMultiTenantNoMgyKeepAliveHeaderLeak(t *testing.T) {
	srv, err := NewServer(ServerConfig{
		SigningSecret:          "mgy-secret-1234567890",
		ControlHosts:           []string{"relay.mgy.local"},
		AllowedSuffixes:        []string{".mgy.local"},
		IdleEvictSweepInterval: -1,
		SIDStatsSweepInterval:  -1,
		Tenants: []TenantConfig{{
			ID:              "modex",
			ServiceName:     "mdx-relay",
			TokenPrefix:     "mdxr1",
			UpgradePath:     "/_mdx_tunnel",
			PoolMaxHeader:   "X-Mdx-Relay-Pool-Max",
			ProxyHeader:     "X-Mdx-Relay",
			SigningSecret:   "mdx-secret-1234567890",
			ControlHosts:    []string{"relay.modex.local"},
			AllowedSuffixes: []string{".modex.local"},
		}},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()
	ts := httptest.NewServer(srv)
	defer ts.Close()

	// Default tenant with eco=1 gets X-Mgy-Relay-Keepalive-Sec.
	mgyTok, _ := SignToken("mgy-secret-1234567890", TokenClaims{ShortID: "1234abcd", OwnerHash: "dddddddddddddddddddddddddddddddd", Domain: "r-1234abcd.mgy.local"})
	hdr := http.Header{"Authorization": []string{"Bearer " + mgyTok}, "Host": []string{"relay.mgy.local"}}
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + TunnelUpgradePath + "?conn=0&gen=g1&eco=1"
	c1, r1, err := websocket.DefaultDialer.Dial(wsURL, hdr)
	if err != nil {
		t.Fatalf("dial mgy eco: %v", err)
	}
	defer c1.Close()
	if got := r1.Header.Get(HeaderKeepAliveSec); got == "" {
		t.Fatalf("expected %s header for default tenant eco=1", HeaderKeepAliveSec)
	}

	// Secondary tenant with eco=1 must NOT leak X-Mgy-* headers.
	mdxTok, _ := SignTokenWithPrefix("mdxr1", "mdx-secret-1234567890", TokenClaims{ShortID: "5678efab", OwnerHash: "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee", Domain: "r-5678efab.modex.local"})
	mdxHdr := http.Header{"Authorization": []string{"Bearer " + mdxTok}, "Host": []string{"relay.modex.local"}}
	mdxURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/_mdx_tunnel?conn=0&gen=g1&eco=1"
	c2, r2, err := websocket.DefaultDialer.Dial(mdxURL, mdxHdr)
	if err != nil {
		t.Fatalf("dial modex eco: %v", err)
	}
	defer c2.Close()
	if got := r2.Header.Get(HeaderKeepAliveSec); got != "" {
		t.Fatalf("secondary tenant leaked %s=%q", HeaderKeepAliveSec, got)
	}
}
