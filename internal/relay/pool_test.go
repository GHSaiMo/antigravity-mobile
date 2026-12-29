package relay

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPoolProvider_SelectsFastestNodeAndFailsOver(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-time relay failover integration test in short mode")
	}
	secret := "pool-test-secret"

	// Slow node A (120ms healthz delay) vs Fast node B (no delay)
	slowSrv, _ := NewServer(ServerConfig{SigningSecret: secret, ControlHosts: []string{"slow.jiuge.space"}, AllowedSuffixes: []string{".jiuge.space"}})
	defer slowSrv.Close()
	slowHTTP := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			time.Sleep(120 * time.Millisecond)
		}
		slowSrv.ServeHTTP(w, r)
	}))
	defer slowHTTP.Close()

	fastSrv, _ := NewServer(ServerConfig{SigningSecret: secret, ControlHosts: []string{"fast.jiuge.space"}, AllowedSuffixes: []string{".jiuge.space"}})
	defer fastSrv.Close()
	fastHTTP := httptest.NewServer(fastSrv)
	defer fastHTTP.Close()

	tokSlow, _ := SignToken(secret, TokenClaims{ShortID: "abcd1234", OwnerHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Domain: "r-abcd1234.slow.jiuge.space"})
	tokFast, _ := SignToken(secret, TokenClaims{ShortID: "abcd1234", OwnerHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Domain: "r-abcd1234.fast.jiuge.space"})

	switched := make(chan string, 4)
	connected := make(chan string, 4)
	ln := NewStreamListener()
	defer ln.Close()

	pool, err := NewPoolProvider(PoolConfig{
		Nodes: []NodeConfig{
			{
				ID:        "slow",
				Region:    "us",
				Priority:  10,
				Endpoint:  "ws" + strings.TrimPrefix(slowHTTP.URL, "http") + TunnelUpgradePath,
				HealthURL: slowHTTP.URL + "/healthz",
				Subdomain: "r-abcd1234.slow.jiuge.space",
				URL:       "https://r-abcd1234.slow.jiuge.space",
				Token:     tokSlow,
			},
			{
				ID:        "fast",
				Region:    "ap",
				Priority:  20,
				Endpoint:  "ws" + strings.TrimPrefix(fastHTTP.URL, "http") + TunnelUpgradePath,
				HealthURL: fastHTTP.URL + "/healthz",
				Subdomain: "r-abcd1234.fast.jiuge.space",
				URL:       "https://r-abcd1234.fast.jiuge.space",
				Token:     tokFast,
			},
		},
		Listener: ln,
		OnEndpointChanged: func(n NodeConfig) {
			switched <- n.ID
		},
		OnConnected: func(n NodeConfig) {
			connected <- n.ID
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

	// Should pick "fast" despite "slow" having lower priority number!
	if got := pool.ActiveNode().ID; got != "fast" {
		t.Fatalf("expected fastest node 'fast', got %q", got)
	}

	select {
	case id := <-connected:
		if id != "fast" {
			t.Fatalf("expected OnConnected('fast'), got %q", id)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for initial OnConnected('fast')")
	}

	deadline := time.Now().Add(3 * time.Second)
	for fastSrv.ActiveTunnels() < 1 && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}
	if fastSrv.ActiveTunnels() != 1 {
		t.Fatalf("expected fastSrv to have 1 active tunnel, got %d", fastSrv.ActiveTunnels())
	}

	// Shut down fast node -> pool must fail over to "slow" automatically!
	fastSrv.Close()
	fastHTTP.Close()

	failoverDeadline := time.Now().Add(10 * time.Second)
	for slowSrv.ActiveTunnels() < 1 && time.Now().Before(failoverDeadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if slowSrv.ActiveTunnels() != 1 {
		t.Fatalf("expected pool to fail over to slowSrv, active=%d (current=%s)", slowSrv.ActiveTunnels(), pool.ActiveNode().ID)
	}
	if got := pool.ActiveNode().ID; got != "slow" {
		t.Fatalf("expected active node switched to 'slow', got %q", got)
	}
	select {
	case id := <-connected:
		if id != "slow" {
			t.Fatalf("expected failover OnConnected('slow'), got %q", id)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for failover OnConnected('slow')")
	}
}

func TestPoolProvider_ProbeRetriesTransientFailure(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-time relay probe retry test in short mode")
	}
	var flakyCalls atomic.Int32
	fastFlaky := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if flakyCalls.Add(1) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer fastFlaky.Close()

	slowStable := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(150 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer slowStable.Close()

	ln := NewStreamListener()
	defer ln.Close()

	pool, err := NewPoolProvider(PoolConfig{
		Nodes: []NodeConfig{
			{
				ID:        "jp1-direct",
				Region:    "ap",
				Priority:  10,
				Endpoint:  "ws://127.0.0.1:1" + TunnelUpgradePath,
				HealthURL: fastFlaky.URL + "/healthz",
				Subdomain: "r-abcd1234.jp1.jiuge.space",
				URL:       "https://r-abcd1234.jp1.jiuge.space",
				Token:     "tok",
			},
			{
				ID:        "lax-cf",
				Region:    "us",
				Priority:  100,
				Endpoint:  "ws://127.0.0.1:2" + TunnelUpgradePath,
				HealthURL: slowStable.URL + "/healthz",
				Subdomain: "r-abcd1234.jiuge.space",
				URL:       "https://r-abcd1234.jiuge.space",
				Token:     "tok",
			},
		},
		Listener: ln,
	})
	if err != nil {
		t.Fatalf("NewPoolProvider: %v", err)
	}

	best, rtt := pool.selectFastestNode(context.Background(), pool.nodes)
	if best.ID != "jp1-direct" {
		t.Fatalf("expected jp1-direct to win after retrying transient 1st probe failure, got %q (rtt=%v)", best.ID, rtt)
	}
	if flakyCalls.Load() < 2 {
		t.Fatalf("expected at least 2 probe attempts on jp1-direct, got %d", flakyCalls.Load())
	}
}

func TestPoolProvider_MultiConnPoolAndSingleSlotHealing(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-time relay pool healing test in short mode")
	}
	secret := "multiconn-test-secret"
	srv, err := NewServer(ServerConfig{
		SigningSecret:   secret,
		ControlHosts:    []string{"ctl.jp1.jiuge.space"},
		AllowedSuffixes: []string{".jiuge.space"},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()

	relayHTTP := httptest.NewServer(srv)
	defer relayHTTP.Close()

	domain := "r-cafe1234.jp1.jiuge.space"
	tok, _ := SignToken(secret, TokenClaims{
		ShortID:   "cafe1234",
		OwnerHash: "cccccccccccccccccccccccccccccccc",
		Domain:    domain,
	})

	ln := NewStreamListener()
	defer ln.Close()

	localMux := http.NewServeMux()
	localMux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok:" + r.URL.Query().Get("n")))
	})
	localSrv := &http.Server{Handler: localMux}
	go func() { _ = localSrv.Serve(ln) }()
	defer localSrv.Close()

	pool, err := NewPoolProvider(PoolConfig{
		Nodes: []NodeConfig{{
			ID:        "jp1-direct",
			Region:    "ap",
			Priority:  10,
			Endpoint:  "ws" + strings.TrimPrefix(relayHTTP.URL, "http") + TunnelUpgradePath,
			HealthURL: relayHTTP.URL + "/healthz",
			Subdomain: domain,
			URL:       "https://" + domain,
			Token:     tok,
		}},
		Listener:     ln,
		ConnsPerNode: 3,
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

	deadline := time.Now().Add(4 * time.Second)
	for (srv.ActiveTunnels() < 1 || srv.ActiveConns() < 3) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if srv.ActiveTunnels() != 1 || srv.ActiveConns() != 3 {
		t.Fatalf("expected 1 active tunnel with 3 parallel conns, got tunnels=%d conns=%d", srv.ActiveTunnels(), srv.ActiveConns())
	}

	// Simulate dropping 1 physical TCP/yamux slot while sibling slots keep serving traffic cleanly
	srv.mu.RLock()
	grp := srv.tunnels[domain]
	srv.mu.RUnlock()
	grp.mu.RLock()
	victim := grp.conns[0].session
	grp.mu.RUnlock()
	_ = victim.Close()

	// Concurrent requests right after dropping slot 0 must succeed via slots 1 & 2 with zero errors
	var wg sync.WaitGroup
	errCh := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			req, _ := http.NewRequest(http.MethodGet, relayHTTP.URL+"/echo?n=hi", nil)
			req.Host = domain
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				errCh <- err
				return
			}
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK || string(body) != "ok:hi" {
				errCh <- io.ErrUnexpectedEOF
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for e := range errCh {
		t.Fatalf("request failed during single-slot drop: %v", e)
	}

	// Dropped slot should self-heal back to 3 conns automatically
	healDeadline := time.Now().Add(5 * time.Second)
	for srv.ActiveConns() < 3 && time.Now().Before(healDeadline) {
		time.Sleep(30 * time.Millisecond)
	}
	if srv.ActiveConns() != 3 {
		t.Fatalf("expected dropped slot to heal back to 3 conns, got %d", srv.ActiveConns())
	}
}

func TestPoolProvider_PrefersStableNodeOverLossyOrSpikyFastNode(t *testing.T) {
	// Case 1: Lossy fast node (fails 2 of 3 probes, succeeds once fast) vs stable 65ms node -> stable must win.
	var lossyCalls atomic.Int32
	lossyFast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := lossyCalls.Add(1)
		if n != 2 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		time.Sleep(10 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer lossyFast.Close()

	// Case 2: Jittery fast node (3/3 ok, but warm probes jump 10ms -> 280ms like evening packet loss)
	var spikyCalls atomic.Int32
	spikyFast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := spikyCalls.Add(1)
		switch n {
		case 1:
			time.Sleep(30 * time.Millisecond)
		case 2:
			time.Sleep(10 * time.Millisecond)
		default:
			time.Sleep(280 * time.Millisecond)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer spikyFast.Close()

	stableNode := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(65 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer stableNode.Close()

	ln := NewStreamListener()
	defer ln.Close()

	pool, err := NewPoolProvider(PoolConfig{
		Nodes: []NodeConfig{
			{
				ID:        "hk1-lossy",
				Region:    "ap",
				Priority:  4,
				Endpoint:  "ws://127.0.0.1:1" + TunnelUpgradePath,
				HealthURL: lossyFast.URL + "/healthz",
				Subdomain: "r-abcd1234.hk1.jiuge.space",
				URL:       "https://r-abcd1234.hk1.jiuge.space",
				Token:     "tok",
			},
			{
				ID:        "hk1-spiky",
				Region:    "ap",
				Priority:  5,
				Endpoint:  "ws://127.0.0.1:2" + TunnelUpgradePath,
				HealthURL: spikyFast.URL + "/healthz",
				Subdomain: "r-abcd1234.hk2.jiuge.space",
				URL:       "https://r-abcd1234.hk2.jiuge.space",
				Token:     "tok",
			},
			{
				ID:        "tw1-stable",
				Region:    "ap",
				Priority:  6,
				Endpoint:  "ws://127.0.0.1:3" + TunnelUpgradePath,
				HealthURL: stableNode.URL + "/healthz",
				Subdomain: "r-abcd1234.tw1.jiuge.space",
				URL:       "https://r-abcd1234.tw1.jiuge.space",
				Token:     "tok",
			},
		},
		Listener: ln,
	})
	if err != nil {
		t.Fatalf("NewPoolProvider: %v", err)
	}

	best, rtt := pool.selectFastestNode(context.Background(), pool.nodes)
	if best.ID != "tw1-stable" {
		t.Fatalf("expected tw1-stable to beat lossy and spiky nodes, got %q (rtt=%v)", best.ID, rtt)
	}
}

func TestPoolProvider_LocalReprobeMigratesOnCongestion(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-time relay reprobe migration test in short mode")
	}
	secret := "reprobe-test-secret"
	var nodeADelayMs atomic.Int64
	nodeADelayMs.Store(5) // Starts fast in daytime

	srvA, _ := NewServer(ServerConfig{SigningSecret: secret, ControlHosts: []string{"a.jiuge.space"}, AllowedSuffixes: []string{".jiuge.space"}})
	defer srvA.Close()
	httpA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			time.Sleep(time.Duration(nodeADelayMs.Load()) * time.Millisecond)
		}
		srvA.ServeHTTP(w, r)
	}))
	defer httpA.Close()

	srvB, _ := NewServer(ServerConfig{SigningSecret: secret, ControlHosts: []string{"b.jiuge.space"}, AllowedSuffixes: []string{".jiuge.space"}})
	defer srvB.Close()
	httpB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			time.Sleep(45 * time.Millisecond)
		}
		srvB.ServeHTTP(w, r)
	}))
	defer httpB.Close()

	tokA, _ := SignToken(secret, TokenClaims{ShortID: "beef1234", OwnerHash: "dddddddddddddddddddddddddddddddd", Domain: "r-beef1234.a.jiuge.space"})
	tokB, _ := SignToken(secret, TokenClaims{ShortID: "beef1234", OwnerHash: "dddddddddddddddddddddddddddddddd", Domain: "r-beef1234.b.jiuge.space"})

	ln := NewStreamListener()
	defer ln.Close()

	pool, err := NewPoolProvider(PoolConfig{
		Nodes: []NodeConfig{
			{
				ID:        "node-a",
				Region:    "ap",
				Priority:  4,
				Endpoint:  "ws" + strings.TrimPrefix(httpA.URL, "http") + TunnelUpgradePath,
				HealthURL: httpA.URL + "/healthz",
				Subdomain: "r-beef1234.a.jiuge.space",
				URL:       "https://r-beef1234.a.jiuge.space",
				Token:     tokA,
			},
			{
				ID:        "node-b",
				Region:    "ap",
				Priority:  6,
				Endpoint:  "ws" + strings.TrimPrefix(httpB.URL, "http") + TunnelUpgradePath,
				HealthURL: httpB.URL + "/healthz",
				Subdomain: "r-beef1234.b.jiuge.space",
				URL:       "https://r-beef1234.b.jiuge.space",
				Token:     tokB,
			},
		},
		Listener:        ln,
		RefreshInterval: 6 * time.Hour,
		ReprobeInterval: 180 * time.Millisecond,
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

	if got := pool.ActiveNode().ID; got != "node-a" {
		t.Fatalf("expected initial node 'node-a', got %q", got)
	}

	// Wait until node-a establishes tunnel
	d1 := time.Now().Add(3 * time.Second)
	for srvA.ActiveTunnels() < 1 && time.Now().Before(d1) {
		time.Sleep(15 * time.Millisecond)
	}
	if srvA.ActiveTunnels() < 1 {
		t.Fatalf("expected srvA active tunnel")
	}

	// Simulate evening peak congestion on node-a (5ms -> 240ms) while node-b stays 45ms.
	nodeADelayMs.Store(240)

	// Local reprobeLoop must migrate to node-b automatically without waiting for 6h RefreshInterval.
	d2 := time.Now().Add(5 * time.Second)
	for pool.ActiveNode().ID != "node-b" && time.Now().Before(d2) {
		time.Sleep(30 * time.Millisecond)
	}
	if got := pool.ActiveNode().ID; got != "node-b" {
		t.Fatalf("expected local reprobe to migrate to 'node-b' on congestion, still on %q", got)
	}
	d3 := time.Now().Add(3 * time.Second)
	for srvB.ActiveTunnels() < 1 && time.Now().Before(d3) {
		time.Sleep(20 * time.Millisecond)
	}
	if srvB.ActiveTunnels() < 1 {
		t.Fatalf("expected srvB to accept migrated tunnel")
	}
}

func TestShouldMigrateIdle_LossAndDegradedThresholds(t *testing.T) {
	// Zero-loss faster peer rescues from lossy node even when delta < 50ms
	curLossy := nodeProbeResult{node: NodeConfig{ID: "hk1"}, rtt: 110 * time.Millisecond, successes: 2, attempts: 3, ok: true}
	bestClean := nodeProbeResult{node: NodeConfig{ID: "tw1"}, rtt: 72 * time.Millisecond, successes: 3, attempts: 3, ok: true}
	if !shouldMigrateIdle(curLossy, bestClean, false) {
		t.Fatalf("expected zero-loss node to rescue from lossy current node")
	}

	// Runtime degraded watchdog lowers threshold to >=30ms & >25% improvement
	curDeg := nodeProbeResult{node: NodeConfig{ID: "jp1"}, rtt: 160 * time.Millisecond, successes: 3, attempts: 3, ok: true}
	bestDeg := nodeProbeResult{node: NodeConfig{ID: "tw1"}, rtt: 115 * time.Millisecond, successes: 3, attempts: 3, ok: true}
	if shouldMigrateIdle(curDeg, bestDeg, false) {
		t.Fatalf("normal hysteresis should not migrate for 45ms / 28%% delta")
	}
	if !shouldMigrateIdle(curDeg, bestDeg, true) {
		t.Fatalf("degraded watchdog should migrate for 45ms / 28%% delta")
	}
}

func TestPoolProvider_RefreshUpdatesActiveNodeToken(t *testing.T) {
	secret := "refresh-token-secret"
	srv, _ := NewServer(ServerConfig{
		SigningSecret:   secret,
		ControlHosts:    []string{"n1.jiuge.space"},
		AllowedSuffixes: []string{".jiuge.space"},
	})
	defer srv.Close()
	httpSrv := httptest.NewServer(srv)
	defer httpSrv.Close()

	tokOld, _ := SignToken(secret, TokenClaims{
		ShortID:   "abcd1234",
		OwnerHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Domain:    "r-abcd1234.n1.jiuge.space",
		IssuedAt:  time.Now().Add(-time.Hour).Unix(),
	})
	tokNew, _ := SignToken(secret, TokenClaims{
		ShortID:   "abcd1234",
		OwnerHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Domain:    "r-abcd1234.n1.jiuge.space",
		IssuedAt:  time.Now().Unix(),
	})
	if tokOld == tokNew {
		t.Fatalf("expected distinct old and new tokens")
	}

	baseNode := NodeConfig{
		ID:        "n1",
		Region:    "ap",
		Priority:  10,
		Endpoint:  "ws" + strings.TrimPrefix(httpSrv.URL, "http") + TunnelUpgradePath,
		HealthURL: httpSrv.URL + "/healthz",
		Subdomain: "r-abcd1234.n1.jiuge.space",
		URL:       "https://r-abcd1234.n1.jiuge.space",
		Token:     tokOld,
	}

	ln := NewStreamListener()
	defer ln.Close()
	pool, err := NewPoolProvider(PoolConfig{
		Nodes:           []NodeConfig{baseNode},
		Listener:        ln,
		RefreshInterval: 40 * time.Millisecond,
		RefreshFunc: func(ctx context.Context) ([]NodeConfig, error) {
			rotated := baseNode
			rotated.Token = tokNew
			return []NodeConfig{rotated}, nil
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

	deadline := time.Now().Add(3 * time.Second)
	for pool.ActiveNode().Token != tokNew && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if got := pool.ActiveNode().Token; got != tokNew {
		t.Fatalf("expected activeNode token to refresh to rotated token, still got old token")
	}
	pool.mu.RLock()
	rtt := pool.activeRTT
	pool.mu.RUnlock()
	if rtt <= 0 {
		t.Fatalf("expected activeRTT to be preserved across in-place token refresh, got %v", rtt)
	}
}

func TestPoolProvider_SuperviseAllNodesFailTriggersOnAllFailedWithoutPingPong(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-time relay supervision backoff test in short mode")
	}
	var tunnelAttempts atomic.Int32
	mkRejectingNode := func() *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/healthz" {
				w.WriteHeader(http.StatusOK)
				_, _ = io.WriteString(w, `{"status":"ok"}`)
				return
			}
			tunnelAttempts.Add(1)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
		}))
	}
	srvA := mkRejectingNode()
	defer srvA.Close()
	srvB := mkRejectingNode()
	defer srvB.Close()

	allFailedCh := make(chan struct{}, 2)
	ln := NewStreamListener()
	defer ln.Close()

	pool, err := NewPoolProvider(PoolConfig{
		Nodes: []NodeConfig{
			{
				ID:        "node-a",
				Region:    "ap",
				Priority:  10,
				Endpoint:  "ws" + strings.TrimPrefix(srvA.URL, "http") + TunnelUpgradePath,
				HealthURL: srvA.URL + "/healthz",
				Subdomain: "r-deadbeef.a.jiuge.space",
				URL:       "https://r-deadbeef.a.jiuge.space",
				Token:     "invalid-token-a",
			},
			{
				ID:        "node-b",
				Region:    "ap",
				Priority:  20,
				Endpoint:  "ws" + strings.TrimPrefix(srvB.URL, "http") + TunnelUpgradePath,
				HealthURL: srvB.URL + "/healthz",
				Subdomain: "r-deadbeef.b.jiuge.space",
				URL:       "https://r-deadbeef.b.jiuge.space",
				Token:     "invalid-token-b",
			},
		},
		Listener: ln,
		OnAllFailed: func() {
			select {
			case allFailedCh <- struct{}{}:
			default:
			}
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

	select {
	case <-allFailedCh:
	case <-time.After(15 * time.Second):
		t.Fatalf("expected OnAllFailed to fire after all nodes failed a full cycle (attempts=%d)", tunnelAttempts.Load())
	}

	// Verify exponential backoff is preserved instead of immediate A<->B ping-pong.
	attemptsAtFail := tunnelAttempts.Load()
	time.Sleep(1200 * time.Millisecond)
	if delta := tunnelAttempts.Load() - attemptsAtFail; delta > 0 {
		t.Fatalf("expected backoff after pool exhaustion without immediate ping-pong, saw %d extra attempts in 1.2s", delta)
	}
}

func TestPoolProvider_FallbackTierSkippedWhenDirectHealthy(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-time relay fallback probe test in short mode")
	}
	var cfProbeCalls atomic.Int32
	fastCF := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfProbeCalls.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer fastCF.Close()

	slowDirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(90 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer slowDirect.Close()

	var transientCalls atomic.Int32
	transientDirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if transientCalls.Add(1) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		time.Sleep(60 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer transientDirect.Close()

	ln := NewStreamListener()
	defer ln.Close()

	// Case 1: 90ms healthy direct node must beat 1ms lax-cf (Priority=999) and skip probing lax-cf entirely.
	// Even when lax-cf is placed first in the input slice, initial ActiveNode and probe selection must prefer direct.
	pool, err := NewPoolProvider(PoolConfig{
		Nodes: []NodeConfig{
			{
				ID:        "lax-cf",
				Region:    "global",
				Priority:  999,
				Endpoint:  "ws://127.0.0.1:1" + TunnelUpgradePath,
				HealthURL: fastCF.URL + "/healthz",
				Subdomain: "r-abcd1234.jiuge.space",
				URL:       "https://r-abcd1234.jiuge.space",
				Token:     "tok",
			},
			{
				ID:        "lax-direct",
				Region:    "us",
				Priority:  16,
				Endpoint:  "ws://127.0.0.1:2" + TunnelUpgradePath,
				HealthURL: slowDirect.URL + "/healthz",
				Subdomain: "r-abcd1234.la1.multigravity.app",
				URL:       "https://r-abcd1234.la1.multigravity.app",
				Token:     "tok",
			},
		},
		Listener: ln,
	})
	if err != nil {
		t.Fatalf("NewPoolProvider: %v", err)
	}
	if got := pool.ActiveNode().ID; got != "lax-direct" {
		t.Fatalf("expected initial ActiveNode before Start to prefer primary 'lax-direct', got %q", got)
	}

	best, rtt := pool.selectFastestNode(context.Background(), pool.nodes)
	if best.ID != "lax-direct" || rtt <= 0 {
		t.Fatalf("expected healthy primary 'lax-direct' to beat faster fallback 'lax-cf', got %q (rtt=%v)", best.ID, rtt)
	}
	if got := cfProbeCalls.Load(); got != 0 {
		t.Fatalf("expected zero health probes to fallback 'lax-cf' when primary is healthy, got %d", got)
	}

	// Case 2: 2/3 ok (non-severe transient loss) primary must still skip fallback probing.
	pool2, err := NewPoolProvider(PoolConfig{
		Nodes: []NodeConfig{
			{
				ID:        "jp2-direct",
				Region:    "ap",
				Priority:  5,
				Endpoint:  "ws://127.0.0.1:3" + TunnelUpgradePath,
				HealthURL: transientDirect.URL + "/healthz",
				Subdomain: "r-abcd1234.jp2.multigravity.app",
				URL:       "https://r-abcd1234.jp2.multigravity.app",
				Token:     "tok",
			},
			{
				ID:        "lax-cf",
				Region:    "global",
				Priority:  999,
				Endpoint:  "ws://127.0.0.1:1" + TunnelUpgradePath,
				HealthURL: fastCF.URL + "/healthz",
				Subdomain: "r-abcd1234.jiuge.space",
				URL:       "https://r-abcd1234.jiuge.space",
				Token:     "tok",
			},
		},
		Listener: ln,
	})
	if err != nil {
		t.Fatalf("NewPoolProvider(pool2): %v", err)
	}
	best2, _ := pool2.selectFastestNode(context.Background(), pool2.nodes)
	if best2.ID != "jp2-direct" {
		t.Fatalf("expected 2/3 ok primary 'jp2-direct' to beat fallback 'lax-cf', got %q", best2.ID)
	}
	if got := cfProbeCalls.Load(); got != 0 {
		t.Fatalf("expected zero health probes to fallback 'lax-cf' on non-severe primary loss, got %d", got)
	}
}

func TestPoolProvider_FallbackTierActivatesWhenDirectUnavailableOrSeverelyLossy(t *testing.T) {
	var cfProbeCalls atomic.Int32
	healthyCF := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfProbeCalls.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer healthyCF.Close()

	deadDirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer deadDirect.Close()

	var lossyCalls atomic.Int32
	severelyLossyDirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if lossyCalls.Add(1) == 2 {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer severelyLossyDirect.Close()

	ln := NewStreamListener()
	defer ln.Close()

	// Subcase A: All direct nodes unreachable -> Stage 2 activates lax-cf.
	poolA, err := NewPoolProvider(PoolConfig{
		Nodes: []NodeConfig{
			{
				ID:        "hk1-direct",
				Region:    "ap",
				Priority:  12,
				Endpoint:  "ws://127.0.0.1:1" + TunnelUpgradePath,
				HealthURL: deadDirect.URL + "/healthz",
				Subdomain: "r-abcd1234.hk1.multigravity.app",
				URL:       "https://r-abcd1234.hk1.multigravity.app",
				Token:     "tok",
			},
			{
				ID:        "lax-cf",
				Region:    "global",
				Priority:  999,
				Endpoint:  "ws://127.0.0.1:2" + TunnelUpgradePath,
				HealthURL: healthyCF.URL + "/healthz",
				Subdomain: "r-abcd1234.jiuge.space",
				URL:       "https://r-abcd1234.jiuge.space",
				Token:     "tok",
			},
		},
		Listener: ln,
	})
	if err != nil {
		t.Fatalf("NewPoolProvider(A): %v", err)
	}
	bestA, rttA := poolA.selectFastestNode(context.Background(), poolA.nodes)
	if bestA.ID != "lax-cf" || rttA <= 0 {
		t.Fatalf("expected fallback 'lax-cf' when all direct nodes fail, got %q (rtt=%v)", bestA.ID, rttA)
	}
	if cfProbeCalls.Load() == 0 {
		t.Fatalf("expected Stage 2 to probe fallback 'lax-cf' when all direct nodes fail")
	}

	// Subcase B: Only direct node is severely lossy (1/3 ok) -> Stage 2 rescues via healthy lax-cf.
	cfProbeCalls.Store(0)
	poolB, err := NewPoolProvider(PoolConfig{
		Nodes: []NodeConfig{
			{
				ID:        "hk1-direct",
				Region:    "ap",
				Priority:  12,
				Endpoint:  "ws://127.0.0.1:1" + TunnelUpgradePath,
				HealthURL: severelyLossyDirect.URL + "/healthz",
				Subdomain: "r-abcd1234.hk1.multigravity.app",
				URL:       "https://r-abcd1234.hk1.multigravity.app",
				Token:     "tok",
			},
			{
				ID:        "lax-cf",
				Region:    "global",
				Priority:  999,
				Endpoint:  "ws://127.0.0.1:2" + TunnelUpgradePath,
				HealthURL: healthyCF.URL + "/healthz",
				Subdomain: "r-abcd1234.jiuge.space",
				URL:       "https://r-abcd1234.jiuge.space",
				Token:     "tok",
			},
		},
		Listener: ln,
	})
	if err != nil {
		t.Fatalf("NewPoolProvider(B): %v", err)
	}
	bestB, rttB := poolB.selectFastestNode(context.Background(), poolB.nodes)
	if bestB.ID != "lax-cf" || rttB <= 0 {
		t.Fatalf("expected healthy fallback 'lax-cf' to rescue from 1/3 severely lossy direct node, got %q (rtt=%v)", bestB.ID, rttB)
	}
	if cfProbeCalls.Load() == 0 {
		t.Fatalf("expected Stage 2 to probe fallback 'lax-cf' on severe direct loss")
	}
}

func TestPoolProvider_EscapesFallbackToDirectOnIdleReprobe(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-time relay idle reprobe test in short mode")
	}
	secret := "escape-fallback-secret"
	var directHealthy atomic.Bool // starts false (simulating temporary direct outage)
	var cfHealthCalls atomic.Int32

	directSrv, _ := NewServer(ServerConfig{
		SigningSecret:   secret,
		ControlHosts:    []string{"ctl.hk2.multigravity.app"},
		AllowedSuffixes: []string{".multigravity.app"},
	})
	defer directSrv.Close()
	directHTTP := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			if !directHealthy.Load() {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			// Deliberately slower than lax-cf (100ms vs ~1ms) to prove escape does NOT depend on RTT advantage.
			time.Sleep(100 * time.Millisecond)
		}
		directSrv.ServeHTTP(w, r)
	}))
	defer directHTTP.Close()

	cfSrv, _ := NewServer(ServerConfig{
		SigningSecret:   secret,
		ControlHosts:    []string{"relay.multigravity.app"},
		AllowedSuffixes: []string{".jiuge.space"},
	})
	defer cfSrv.Close()
	cfHTTP := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			cfHealthCalls.Add(1)
		}
		cfSrv.ServeHTTP(w, r)
	}))
	defer cfHTTP.Close()

	tokDirect, _ := SignToken(secret, TokenClaims{ShortID: "abcd1234", OwnerHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Domain: "r-abcd1234.hk2.multigravity.app"})
	tokCF, _ := SignToken(secret, TokenClaims{ShortID: "abcd1234", OwnerHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Domain: "r-abcd1234.jiuge.space"})

	ln := NewStreamListener()
	defer ln.Close()

	pool, err := NewPoolProvider(PoolConfig{
		Nodes: []NodeConfig{
			{
				ID:        "hk2-direct",
				Region:    "ap",
				Priority:  4,
				Endpoint:  "ws" + strings.TrimPrefix(directHTTP.URL, "http") + TunnelUpgradePath,
				HealthURL: directHTTP.URL + "/healthz",
				Subdomain: "r-abcd1234.hk2.multigravity.app",
				URL:       "https://r-abcd1234.hk2.multigravity.app",
				Token:     tokDirect,
			},
			{
				ID:        "lax-cf",
				Region:    "global",
				Priority:  999,
				Endpoint:  "ws" + strings.TrimPrefix(cfHTTP.URL, "http") + TunnelUpgradePath,
				HealthURL: cfHTTP.URL + "/healthz",
				Subdomain: "r-abcd1234.jiuge.space",
				URL:       "https://r-abcd1234.jiuge.space",
				Token:     tokCF,
			},
		},
		Listener:        ln,
		RefreshInterval: 6 * time.Hour,
		ReprobeInterval: 150 * time.Millisecond,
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

	if got := pool.ActiveNode().ID; got != "lax-cf" {
		t.Fatalf("expected initial fallback to 'lax-cf' while direct is down, got %q", got)
	}
	d1 := time.Now().Add(3 * time.Second)
	for cfSrv.ActiveTunnels() < 1 && time.Now().Before(d1) {
		time.Sleep(15 * time.Millisecond)
	}
	if cfSrv.ActiveTunnels() < 1 {
		t.Fatalf("expected cfSrv active tunnel while direct is down")
	}

	// Bring direct node back online (with slower 100ms RTT than 1ms lax-cf).
	cfProbesBeforeRecovery := cfHealthCalls.Load()
	directHealthy.Store(true)

	d2 := time.Now().Add(5 * time.Second)
	for pool.ActiveNode().ID != "hk2-direct" && time.Now().Before(d2) {
		time.Sleep(25 * time.Millisecond)
	}
	if got := pool.ActiveNode().ID; got != "hk2-direct" {
		t.Fatalf("expected idle reprobe to escape 'lax-cf' back to slower healthy 'hk2-direct', still on %q", got)
	}
	d3 := time.Now().Add(3 * time.Second)
	for directSrv.ActiveTunnels() < 1 && time.Now().Before(d3) {
		time.Sleep(20 * time.Millisecond)
	}
	if directSrv.ActiveTunnels() < 1 {
		t.Fatalf("expected directSrv to accept migrated tunnel")
	}
	// Let at least one more reprobe cycle pass while on hk2-direct: lax-cf should not be probed again.
	cfProbesAfterMigration := cfHealthCalls.Load()
	time.Sleep(350 * time.Millisecond)
	if delta := cfHealthCalls.Load() - cfProbesAfterMigration; delta != 0 {
		t.Fatalf("expected 0 extra health probes on lax-cf after returning to healthy direct node, got %d (beforeRecovery=%d, afterMigration=%d)", delta, cfProbesBeforeRecovery, cfProbesAfterMigration)
	}
}

func TestPoolProvider_SuperviseFailsOverToFallbackWhenAllDirectRejectWS(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-time relay supervision failover test in short mode")
	}
	secret := "ws-dpi-fallback-secret"
	mkRejectingDirect := func() *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/healthz" {
				w.WriteHeader(http.StatusOK)
				return
			}
			http.Error(w, "ws blocked", http.StatusForbidden)
		}))
	}
	directA := mkRejectingDirect()
	defer directA.Close()
	directB := mkRejectingDirect()
	defer directB.Close()

	cfSrv, _ := NewServer(ServerConfig{
		SigningSecret:   secret,
		ControlHosts:    []string{"relay.multigravity.app"},
		AllowedSuffixes: []string{".jiuge.space"},
	})
	defer cfSrv.Close()
	cfHTTP := httptest.NewServer(cfSrv)
	defer cfHTTP.Close()

	tokCF, _ := SignToken(secret, TokenClaims{ShortID: "abcd1234", OwnerHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Domain: "r-abcd1234.jiuge.space"})
	ln := NewStreamListener()
	defer ln.Close()

	pool, err := NewPoolProvider(PoolConfig{
		Nodes: []NodeConfig{
			{
				ID:        "direct-a",
				Region:    "ap",
				Priority:  4,
				Endpoint:  "ws" + strings.TrimPrefix(directA.URL, "http") + TunnelUpgradePath,
				HealthURL: directA.URL + "/healthz",
				Subdomain: "r-abcd1234.a.multigravity.app",
				URL:       "https://r-abcd1234.a.multigravity.app",
				Token:     "tok-a",
			},
			{
				ID:        "direct-b",
				Region:    "ap",
				Priority:  5,
				Endpoint:  "ws" + strings.TrimPrefix(directB.URL, "http") + TunnelUpgradePath,
				HealthURL: directB.URL + "/healthz",
				Subdomain: "r-abcd1234.b.multigravity.app",
				URL:       "https://r-abcd1234.b.multigravity.app",
				Token:     "tok-b",
			},
			{
				ID:        "lax-cf",
				Region:    "global",
				Priority:  999,
				Endpoint:  "ws" + strings.TrimPrefix(cfHTTP.URL, "http") + TunnelUpgradePath,
				HealthURL: cfHTTP.URL + "/healthz",
				Subdomain: "r-abcd1234.jiuge.space",
				URL:       "https://r-abcd1234.jiuge.space",
				Token:     tokCF,
			},
		},
		Listener:        ln,
		RefreshInterval: 6 * time.Hour,
		ReprobeInterval: 6 * time.Hour,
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

	// Should start on a direct node (Stage 1), fail WS on both direct-a & direct-b, and then fail over to lax-cf.
	deadline := time.Now().Add(15 * time.Second)
	for cfSrv.ActiveTunnels() < 1 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if cfSrv.ActiveTunnels() != 1 || pool.ActiveNode().ID != "lax-cf" {
		t.Fatalf("expected supervise to fail over to 'lax-cf' after all direct nodes rejected WS, active=%q tunnels=%d", pool.ActiveNode().ID, cfSrv.ActiveTunnels())
	}
}

func TestShouldMigrateIdle_FallbackTierRules(t *testing.T) {
	directHealthy := nodeProbeResult{node: NodeConfig{ID: "lax-direct", Priority: 16}, rtt: 180 * time.Millisecond, successes: 3, attempts: 3, ok: true}
	directLossy2of3 := nodeProbeResult{node: NodeConfig{ID: "lax-direct", Priority: 16}, rtt: 220 * time.Millisecond, successes: 2, attempts: 3, ok: true}
	directSevere := nodeProbeResult{node: NodeConfig{ID: "lax-direct", Priority: 16}, rtt: 1120 * time.Millisecond, successes: 1, attempts: 3, ok: true}
	cfFast := nodeProbeResult{node: NodeConfig{ID: "lax-cf", Priority: 999}, rtt: 15 * time.Millisecond, successes: 3, attempts: 3, ok: true}

	if shouldMigrateIdle(directHealthy, cfFast, false) {
		t.Fatalf("must not migrate healthy direct node onto faster fallback node")
	}
	if shouldMigrateIdle(directHealthy, cfFast, true) {
		t.Fatalf("must not migrate healthy direct node onto fallback even when runtime-degraded")
	}
	if shouldMigrateIdle(directLossy2of3, cfFast, false) {
		t.Fatalf("must not migrate non-severe (2/3) direct node onto fallback node")
	}
	if !shouldMigrateIdle(directSevere, cfFast, false) {
		t.Fatalf("expected severely lossy (1/3) direct node to escape onto healthy fallback")
	}
	if !shouldMigrateIdle(cfFast, directHealthy, false) {
		t.Fatalf("expected fallback node to escape onto slower healthy direct node")
	}
	if shouldMigrateIdle(cfFast, directSevere, false) {
		t.Fatalf("must not escape healthy fallback onto severely lossy (1/3) direct node")
	}
}

func TestShouldMigrateUnderSevereCongestion(t *testing.T) {
	congested := nodeProbeResult{node: NodeConfig{ID: "hk3-direct", Priority: 10}, rtt: 780 * time.Millisecond, successes: 3, attempts: 3, ok: true}
	mildSlow := nodeProbeResult{node: NodeConfig{ID: "hk3-direct", Priority: 10}, rtt: 480 * time.Millisecond, successes: 3, attempts: 3, ok: true}
	severeLoss := nodeProbeResult{node: NodeConfig{ID: "hk3-direct", Priority: 10}, rtt: 1150 * time.Millisecond, successes: 1, attempts: 3, ok: true}
	cleanFast := nodeProbeResult{node: NodeConfig{ID: "hk2-direct", Priority: 10}, rtt: 95 * time.Millisecond, successes: 3, attempts: 3, ok: true}
	lossyFast := nodeProbeResult{node: NodeConfig{ID: "hk2-direct", Priority: 10}, rtt: 180 * time.Millisecond, successes: 2, attempts: 3, ok: true}
	cfFallback := nodeProbeResult{node: NodeConfig{ID: "lax-cf", Priority: 999}, rtt: 20 * time.Millisecond, successes: 3, attempts: 3, ok: true}

	if !shouldMigrateUnderSevereCongestion(congested, cleanFast) {
		t.Fatalf("expected active-stream escape from 780ms congested node to 95ms zero-loss peer")
	}
	if shouldMigrateUnderSevereCongestion(mildSlow, cleanFast) {
		t.Fatalf("must not preempt active streams for mild 480ms RTT")
	}
	if shouldMigrateUnderSevereCongestion(congested, lossyFast) {
		t.Fatalf("must not preempt active streams onto a lossy peer when current node has 3/3 probes")
	}
	if !shouldMigrateUnderSevereCongestion(severeLoss, lossyFast) {
		t.Fatalf("expected active-stream escape from severe loss (1/3) to healthier (2/3) peer")
	}
	if shouldMigrateUnderSevereCongestion(congested, cfFallback) {
		t.Fatalf("must not preempt active streams from congested 3/3 direct node onto emergency fallback")
	}
	if !shouldMigrateUnderSevereCongestion(cfFallback, cleanFast) {
		t.Fatalf("expected emergency fallback to migrate back to zero-loss primary direct node even while busy")
	}
}

func TestSortProbeResults_PermutationInvariantAndBoundedTieBreak(t *testing.T) {
	base := []nodeProbeResult{
		{node: NodeConfig{ID: "n0", Priority: 10}, rtt: 120 * time.Millisecond, successes: 3, attempts: 3, ok: true, idx: 0},
		{node: NodeConfig{ID: "n1", Priority: 10}, rtt: 110 * time.Millisecond, successes: 3, attempts: 3, ok: true, idx: 1},
		{node: NodeConfig{ID: "n2", Priority: 10}, rtt: 100 * time.Millisecond, successes: 3, attempts: 3, ok: true, idx: 2},
		{node: NodeConfig{ID: "n3", Priority: 10}, rtt: 90 * time.Millisecond, successes: 3, attempts: 3, ok: true, idx: 3},
	}

	// Generate all 4! = 24 permutations to simulate arbitrary concurrent arrival order from probeNodeGroup.
	var perms [][]int
	var gen func(cur []int, used uint8)
	gen = func(cur []int, used uint8) {
		if len(cur) == len(base) {
			cp := append([]int(nil), cur...)
			perms = append(perms, cp)
			return
		}
		for i := 0; i < len(base); i++ {
			if used&(1<<i) != 0 {
				continue
			}
			gen(append(cur, i), used|(1<<i))
		}
	}
	gen(nil, 0)

	minRTT := 90 * time.Millisecond
	var wantOrder []string
	for _, p := range perms {
		in := make([]nodeProbeResult, len(base))
		for i, k := range p {
			in[i] = base[k]
		}
		sortProbeResults(in)
		if in[0].node.ID != "n2" {
			t.Fatalf("perm %v: expected winner n2 (100ms, smallest idx within 15ms of 90ms), got %s (%v)", p, in[0].node.ID, in[0].rtt)
		}
		if in[0].rtt > minRTT+15*time.Millisecond {
			t.Fatalf("perm %v: winner %s (%v) exceeds minRTT+15ms (%v)", p, in[0].node.ID, in[0].rtt, minRTT+15*time.Millisecond)
		}
		gotOrder := make([]string, len(in))
		for i, r := range in {
			gotOrder[i] = r.node.ID
		}
		if wantOrder == nil {
			wantOrder = gotOrder
		} else {
			for i := range wantOrder {
				if gotOrder[i] != wantOrder[i] {
					t.Fatalf("perm %v: output order %v differs from canonical order %v", p, gotOrder, wantOrder)
				}
			}
		}
	}

	// Tie-break boundary: exact 15ms difference respects Dispatcher idx order; 16ms picks faster node.
	tie15 := []nodeProbeResult{
		{node: NodeConfig{ID: "faster-idx1", Priority: 10}, rtt: 50 * time.Millisecond, successes: 3, attempts: 3, ok: true, idx: 1},
		{node: NodeConfig{ID: "pref-idx0", Priority: 10}, rtt: 65 * time.Millisecond, successes: 3, attempts: 3, ok: true, idx: 0},
	}
	sortProbeResults(tie15)
	if tie15[0].node.ID != "pref-idx0" {
		t.Fatalf("expected 15ms tie to keep Dispatcher-preferred idx 0, got %s", tie15[0].node.ID)
	}

	over15 := []nodeProbeResult{
		{node: NodeConfig{ID: "pref-idx0", Priority: 10}, rtt: 66 * time.Millisecond, successes: 3, attempts: 3, ok: true, idx: 0},
		{node: NodeConfig{ID: "faster-idx1", Priority: 10}, rtt: 50 * time.Millisecond, successes: 3, attempts: 3, ok: true, idx: 1},
	}
	sortProbeResults(over15)
	if over15[0].node.ID != "faster-idx1" {
		t.Fatalf("expected 16ms faster node to beat idx 0, got %s", over15[0].node.ID)
	}

	// Tier isolation: tie-break promotion must never pull in a fallback or severely lossy node.
	mixed := []nodeProbeResult{
		{node: NodeConfig{ID: "fallback-fast", Priority: 999}, rtt: 20 * time.Millisecond, successes: 3, attempts: 3, ok: true, idx: 0},
		{node: NodeConfig{ID: "lossy-fast", Priority: 10}, rtt: 30 * time.Millisecond, successes: 1, attempts: 3, ok: true, idx: 1},
		{node: NodeConfig{ID: "primary-healthy", Priority: 10}, rtt: 80 * time.Millisecond, successes: 3, attempts: 3, ok: true, idx: 2},
	}
	sortProbeResults(mixed)
	if mixed[0].node.ID != "primary-healthy" {
		t.Fatalf("expected healthy primary node to win over fallback and lossy peers, got %s", mixed[0].node.ID)
	}
}

func TestPoolProvider_Auth401TriggersImmediateTokenRefreshAndCooldown(t *testing.T) {
	oldSecret := "old-lax-secret-0123456789abcdef0123"
	newSecret := "new-sg4-secret-fedcba9876543210fedc"

	srv, err := NewServer(ServerConfig{
		SigningSecret:   newSecret,
		ControlHosts:    []string{"relay.multigravity.app"},
		AllowedSuffixes: []string{".jiuge.space"},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = "relay.multigravity.app"
		srv.ServeHTTP(w, r)
	}))
	defer ts.Close()

	claims := TokenClaims{
		Version:   1,
		ShortID:   "a1b2c3d4",
		OwnerHash: "0123456789abcdef0123456789abcdef",
		Domain:    "r-a1b2c3d4.jiuge.space",
		Region:    "global",
		IssuedAt:  time.Now().Unix(),
	}
	staleTok, err := SignToken(oldSecret, claims)
	if err != nil {
		t.Fatalf("SignToken stale: %v", err)
	}
	freshTok, err := SignToken(newSecret, claims)
	if err != nil {
		t.Fatalf("SignToken fresh: %v", err)
	}

	wsEndpoint := "ws" + strings.TrimPrefix(ts.URL, "http") + TunnelUpgradePath
	healthURL := ts.URL + "/healthz"

	var refreshCalls atomic.Int32
	connectedCh := make(chan NodeConfig, 2)
	ln := NewStreamListener()
	defer ln.Close()

	pool, err := NewPoolProvider(PoolConfig{
		Nodes: []NodeConfig{{
			ID:        "lax-cf",
			Region:    "global",
			Priority:  999,
			Endpoint:  wsEndpoint,
			HealthURL: healthURL,
			Subdomain: "r-a1b2c3d4.jiuge.space",
			URL:       "https://r-a1b2c3d4.jiuge.space",
			Token:     staleTok,
		}},
		Listener:            ln,
		ConnsPerNode:        1,
		RefreshInterval:     6 * time.Hour,
		AuthRefreshCooldown: 5 * time.Second,
		RefreshFunc: func(ctx context.Context) ([]NodeConfig, error) {
			refreshCalls.Add(1)
			// Simulate cutover where lax-cf was replaced by sg4-cf sharing the same endpoint.
			return []NodeConfig{{
				ID:        "sg4-cf",
				Region:    "global",
				Priority:  999,
				Endpoint:  wsEndpoint,
				HealthURL: healthURL,
				Subdomain: "r-a1b2c3d4.jiuge.space",
				URL:       "https://r-a1b2c3d4.jiuge.space",
				Token:     freshTok,
			}}, nil
		},
		OnConnected: func(node NodeConfig) {
			select {
			case connectedCh <- node:
			default:
			}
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

	select {
	case node := <-connectedCh:
		if node.ID != "sg4-cf" {
			t.Fatalf("expected connected node sg4-cf after 401 refresh, got %s", node.ID)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for 401-triggered refresh and reconnect (refreshCalls=%d)", refreshCalls.Load())
	}
	if got := refreshCalls.Load(); got != 1 {
		t.Fatalf("expected exactly 1 reactive refresh call, got %d", got)
	}

	// Verify cooldown prevents refresh storms when server persistently returns 401.
	rejectSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, `{"status":"ok"}`)
			return
		}
		http.Error(w, `{"error":"invalid_token"}`, http.StatusUnauthorized)
	}))
	defer rejectSrv.Close()

	var stormCalls atomic.Int32
	ln2 := NewStreamListener()
	defer ln2.Close()
	pool2, err := NewPoolProvider(PoolConfig{
		Nodes: []NodeConfig{{
			ID:        "sg4-cf",
			Region:    "global",
			Priority:  999,
			Endpoint:  "ws" + strings.TrimPrefix(rejectSrv.URL, "http") + TunnelUpgradePath,
			HealthURL: rejectSrv.URL + "/healthz",
			Subdomain: "r-a1b2c3d4.jiuge.space",
			URL:       "https://r-a1b2c3d4.jiuge.space",
			Token:     staleTok,
		}},
		Listener:            ln2,
		ConnsPerNode:        1,
		RefreshInterval:     6 * time.Hour,
		AuthRefreshCooldown: 10 * time.Second,
		RefreshFunc: func(ctx context.Context) ([]NodeConfig, error) {
			stormCalls.Add(1)
			return []NodeConfig{{
				ID:        "sg4-cf",
				Region:    "global",
				Priority:  999,
				Endpoint:  "ws" + strings.TrimPrefix(rejectSrv.URL, "http") + TunnelUpgradePath,
				HealthURL: rejectSrv.URL + "/healthz",
				Subdomain: "r-a1b2c3d4.jiuge.space",
				URL:       "https://r-a1b2c3d4.jiuge.space",
				Token:     staleTok,
			}}, nil
		},
	})
	if err != nil {
		t.Fatalf("NewPoolProvider pool2: %v", err)
	}
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	if err := pool2.Start(ctx2); err != nil {
		t.Fatalf("pool2.Start: %v", err)
	}
	time.Sleep(1500 * time.Millisecond)
	pool2.Stop()
	if got := stormCalls.Load(); got != 1 {
		t.Fatalf("expected cooldown to cap 401 refreshes to 1, got %d", got)
	}
}

func TestPoolProvider_ProbeAndDialFallbackToDetectedLocalProxy(t *testing.T) {
	for _, k := range []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "ALL_PROXY", "all_proxy", "NO_PROXY", "no_proxy"} {
		t.Setenv(k, "")
	}

	secret := "proxy-fallback-secret-0123456789abcdef"
	srv, err := NewServer(ServerConfig{
		SigningSecret:   secret,
		ControlHosts:    []string{"relay.multigravity.app"},
		AllowedSuffixes: []string{".jiuge.space"},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()

	relayTS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = "relay.multigravity.app"
		srv.ServeHTTP(w, r)
	}))
	defer relayTS.Close()
	relayAddr := strings.TrimPrefix(relayTS.URL, "http://")

	// Start a closed local listener to simulate an unreachable direct target.
	deadLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	deadAddr := deadLn.Addr().String()
	_ = deadLn.Close()

	// Local test proxy: forwards plain HTTP GET (/healthz) and HTTP CONNECT (WebSocket) to relayTS.
	var httpProxyHits atomic.Int32
	var connectProxyHits atomic.Int32
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodConnect {
			connectProxyHits.Add(1)
			hj, ok := w.(http.Hijacker)
			if !ok {
				http.Error(w, "hijack unsupported", http.StatusInternalServerError)
				return
			}
			upstreamConn, dialErr := net.DialTimeout("tcp", relayAddr, 3*time.Second)
			if dialErr != nil {
				http.Error(w, dialErr.Error(), http.StatusBadGateway)
				return
			}
			clientConn, rw, hjErr := hj.Hijack()
			if hjErr != nil {
				_ = upstreamConn.Close()
				return
			}
			_, _ = rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
			_ = rw.Flush()
			go func() {
				defer upstreamConn.Close()
				defer clientConn.Close()
				_, _ = io.Copy(upstreamConn, rw)
			}()
			go func() {
				defer upstreamConn.Close()
				defer clientConn.Close()
				_, _ = io.Copy(clientConn, upstreamConn)
			}()
			return
		}

		httpProxyHits.Add(1)
		upURL := relayTS.URL + r.URL.Path
		if r.URL.RawQuery != "" {
			upURL += "?" + r.URL.RawQuery
		}
		upReq, reqErr := http.NewRequestWithContext(r.Context(), r.Method, upURL, nil)
		if reqErr != nil {
			http.Error(w, reqErr.Error(), http.StatusBadRequest)
			return
		}
		resp, doErr := http.DefaultClient.Do(upReq)
		if doErr != nil {
			http.Error(w, doErr.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}))
	defer proxySrv.Close()

	proxyURL, err := url.Parse(proxySrv.URL)
	if err != nil {
		t.Fatal(err)
	}

	fallbackProxyResolverMu.RLock()
	origResolve := fallbackProxyResolver
	fallbackProxyResolverMu.RUnlock()
	t.Cleanup(func() { SetFallbackProxyResolver(origResolve) })
	SetFallbackProxyResolver(func(rawURL string) *url.URL {
		return proxyURL
	})

	tok, err := SignToken(secret, TokenClaims{
		Version:   1,
		ShortID:   "a1f2a3b4",
		OwnerHash: "0123456789abcdef0123456789abcdef",
		Domain:    "r-a1f2a3b4.jiuge.space",
		Region:    "jp",
		IssuedAt:  time.Now().Unix(),
	})
	if err != nil {
		t.Fatalf("SignToken: %v", err)
	}

	node := NodeConfig{
		ID:        "jp2-proxy",
		Region:    "jp",
		Priority:  10,
		Endpoint:  "ws://" + deadAddr + TunnelUpgradePath,
		HealthURL: "http://" + deadAddr + "/healthz",
		Subdomain: "r-a1f2a3b4.jiuge.space",
		URL:       "https://r-a1f2a3b4.jiuge.space",
		Token:     tok,
	}

	ln := NewStreamListener()
	defer ln.Close()
	pool, err := NewPoolProvider(PoolConfig{
		Nodes:        []NodeConfig{node},
		Listener:     ln,
		ConnsPerNode: 1,
	})
	if err != nil {
		t.Fatalf("NewPoolProvider: %v", err)
	}

	// 1. probeNode must fall back to detected local proxy when direct probe fails.
	probeRes := pool.probeNode(context.Background(), node, 0)
	if !probeRes.ok {
		t.Fatalf("expected probeNode to succeed via local proxy fallback, got %+v", probeRes)
	}
	if httpProxyHits.Load() == 0 {
		t.Fatalf("expected HTTP healthz probe to traverse fallback proxy")
	}

	// 2. dialSlot must fall back to detected local proxy when direct WebSocket dial fails.
	wsc, sess, _, dialErr := pool.dialSlot(context.Background(), node, "gen1", 0)
	if dialErr != nil {
		t.Fatalf("expected dialSlot to succeed via local proxy fallback, got %v", dialErr)
	}
	_ = sess.Close()
	_ = wsc.Close()
	if connectProxyHits.Load() == 0 {
		t.Fatalf("expected WebSocket dialSlot to traverse fallback CONNECT proxy")
	}

	// 3. Single-node Client.connectAndServe must also fall back to detected local proxy when direct dial fails.
	hitsBeforeClient := connectProxyHits.Load()
	clientCtx, cancelClient := context.WithCancel(context.Background())
	defer cancelClient()
	connectedCh := make(chan struct{}, 1)
	cli, err := NewClient(ClientConfig{
		RelayEndpoint: node.Endpoint,
		Token:         tok,
		LocalAddr:     "127.0.0.1:58900",
		PublicURL:     node.URL,
		Subdomain:     node.Subdomain,
		OnConnected: func() {
			select {
			case connectedCh <- struct{}{}:
			default:
			}
			cancelClient()
		},
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	errCh := make(chan error, 1)
	go func() {
		errCh <- cli.connectAndServe(clientCtx)
	}()
	select {
	case <-connectedCh:
	case cliErr := <-errCh:
		t.Fatalf("expected Client.connectAndServe to connect via local proxy fallback, got early return: %v", cliErr)
	case <-time.After(5 * time.Second):
		cancelClient()
		t.Fatal("timed out waiting for Client.connectAndServe to connect via local proxy fallback")
	}
	<-errCh
	if connectProxyHits.Load() <= hitsBeforeClient {
		t.Fatalf("expected Client.connectAndServe to traverse fallback CONNECT proxy")
	}
}
