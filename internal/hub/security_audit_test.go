package hub

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/e2ee"
)

func TestLocalAdminCaller_BlocksDNSRebindingAndE2EEDecrypted(t *testing.T) {
	// 1. Genuine loopback request with matching loopback Host succeeds.
	okReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:58900/api/v1/hub/pair-code", nil)
	okReq.RemoteAddr = "127.0.0.1:51234"
	if !isLocalAdminCaller(okReq) {
		t.Fatal("expected genuine loopback request to pass isLocalAdminCaller")
	}

	// 2. DNS-rebound Host header on loopback MUST be rejected.
	rebindReq := httptest.NewRequest(http.MethodPost, "http://attacker.example.com/api/v1/hub/pair-code", nil)
	rebindReq.RemoteAddr = "127.0.0.1:51234"
	if isLocalAdminCaller(rebindReq) {
		t.Fatal("expected DNS-rebound Host on loopback to be rejected")
	}

	// 3. Cross-origin browser request on loopback MUST be rejected.
	crossOriginReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:58900/api/v1/hub/pair-code", nil)
	crossOriginReq.RemoteAddr = "127.0.0.1:51234"
	crossOriginReq.Header.Set("Origin", "https://evil.example.com")
	if isLocalAdminCaller(crossOriginReq) {
		t.Fatal("expected cross-origin loopback request to be rejected")
	}

	// 4. Non-relay E2EE-decrypted request (e.g. mobile paired device over LAN E2EE) MUST be rejected.
	e2eeReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:58900/api/v1/hub/pair-code", nil)
	e2eeReq.RemoteAddr = "127.0.0.1:51234"
	e2eeReq = e2eeReq.WithContext(e2ee.WithE2EEDecrypted(e2eeReq.Context(), "dev-mobile-1"))
	if isLocalAdminCaller(e2eeReq) {
		t.Fatal("expected E2EE-decrypted request to be rejected by isLocalAdminCaller")
	}
	if isDirectLANOrLoopback(e2eeReq) {
		t.Fatal("expected E2EE-decrypted request to be rejected by isDirectLANOrLoopback")
	}

	// 5. Explicit admin bearer token still authenticates local admin CLI callers.
	const adminTok = "mgy_test_admin_token_audit_0123456789"
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", adminTok)
	tokReq := httptest.NewRequest(http.MethodGet, "http://192.168.50.10:58900/api/v1/hub/links", nil)
	tokReq.RemoteAddr = "192.168.50.10:51234"
	tokReq.Header.Set("Authorization", "Bearer "+adminTok)
	if !isLocalAdminCaller(tokReq) {
		t.Fatal("expected valid admin bearer token to pass isLocalAdminCaller")
	}
}

func TestSlidingRateLimiter_BoundedKeysUnderFlood(t *testing.T) {
	l := newSlidingRateLimiter()

	// Saturate a real tracked key first so we can prove flooding cannot evict it.
	for i := 0; i < 2; i++ {
		if !l.Allow("victim-ip", 2, time.Minute) {
			t.Fatalf("victim-ip attempt %d unexpectedly rejected", i+1)
		}
	}
	if l.Allow("victim-ip", 2, time.Minute) {
		t.Fatal("victim-ip 3rd attempt should be throttled")
	}

	// Flood 2000 distinct spoofed keys within the same 1-minute window.
	for i := 0; i < 2000; i++ {
		_ = l.Allow(fmt.Sprintf("spoof-%d", i), 5, time.Minute)
	}

	l.mu.Lock()
	bucketCount := len(l.buckets)
	l.mu.Unlock()
	if bucketCount > maxSlidingRateLimiterKeys {
		t.Fatalf("buckets grew to %d, want <= %d", bucketCount, maxSlidingRateLimiterKeys)
	}

	// New unknown key beyond hard cap must fail closed.
	if l.Allow("overflow-new-key", 5, time.Minute) {
		t.Fatal("expected new key above maxSlidingRateLimiterKeys to fail closed")
	}

	// Original throttled key must STILL be throttled (not evicted by flood).
	if l.Allow("victim-ip", 2, time.Minute) {
		t.Fatal("victim-ip bucket was evicted by key flood")
	}
}

func TestNodeAgent_HandleDiscoveredHub_BoundedConcurrencyAndCooldown(t *testing.T) {
	var inFlight atomic.Int32
	var maxInFlight atomic.Int32
	var totalHits atomic.Int32
	release := make(chan struct{})
	firstHit := make(chan struct{}, 1)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := inFlight.Add(1)
		for {
			prev := maxInFlight.Load()
			if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
				break
			}
		}
		if totalHits.Add(1) == 1 {
			firstHit <- struct{}{}
		}
		<-release
		inFlight.Add(-1)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	agent, err := NewNodeAgent(NodeAgentOptions{
		DataDir:          t.TempDir(),
		NodeName:         "probe-test-node",
		HTTPPort:         58901,
		HubSecret:        "shared-secret-123",
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 1. First call for srv.URL starts a probe; immediate duplicate calls are deduplicated.
	if !agent.handleDiscoveredHub(ctx, srv.URL) {
		t.Fatal("first handleDiscoveredHub should be accepted")
	}
	if agent.handleDiscoveredHub(ctx, srv.URL) {
		t.Fatal("duplicate in-flight handleDiscoveredHub for same URL must be rejected")
	}

	// Wait until the first probe hits srv, then flood distinct bogus loopback URLs to test semaphore cap.
	select {
	case <-firstHit:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for probe request")
	}

	// Fill remaining semaphore slots with probes targeting the same slow server using distinct pathless query/host aliases
	// or distinct ports; since NormalizeBaseURL strips paths, use distinct servers to saturate concurrency cap.
	extraSrvs := make([]*httptest.Server, 6)
	for i := range extraSrvs {
		extraSrvs[i] = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cur := inFlight.Add(1)
			for {
				prev := maxInFlight.Load()
				if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
					break
				}
			}
			<-release
			inFlight.Add(-1)
			w.WriteHeader(http.StatusUnauthorized)
		}))
		defer extraSrvs[i].Close()
	}

	acceptedExtra := 0
	for _, s := range extraSrvs {
		if agent.handleDiscoveredHub(ctx, s.URL) {
			acceptedExtra++
		}
	}
	if acceptedExtra != nodeHubProbeMaxConcurrency-1 {
		t.Fatalf("accepted %d extra concurrent probes, want %d (total cap %d)", acceptedExtra, nodeHubProbeMaxConcurrency-1, nodeHubProbeMaxConcurrency)
	}

	// While semaphore is saturated, pre-fill hubProbeLastAttempt to capacity and verify
	// rejected spoofed probes do NOT evict active cooldown entries.
	const sentinelURL = "http://127.0.0.1:59999"
	agent.hubProbeMu.Lock()
	agent.hubProbeLastAttempt[sentinelURL] = time.Now().Add(-time.Second)
	for i := 0; len(agent.hubProbeLastAttempt) < nodeHubProbeMaxTrackedURLs; i++ {
		agent.hubProbeLastAttempt[fmt.Sprintf("http://127.0.0.1:%d", 50000+i)] = time.Now()
	}
	agent.hubProbeMu.Unlock()

	if agent.handleDiscoveredHub(ctx, "http://127.0.0.1:59998") {
		t.Fatal("probe while semaphore is full must be rejected")
	}
	agent.hubProbeMu.Lock()
	_, sentinelStillTracked := agent.hubProbeLastAttempt[sentinelURL]
	agent.hubProbeMu.Unlock()
	if !sentinelStillTracked {
		t.Fatal("rejected probe while semaphore full evicted active cooldown entry")
	}

	// Release all blocked probes and verify peak concurrency never exceeded cap.
	close(release)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		agent.hubProbeMu.Lock()
		n := len(agent.hubProbeInFlight)
		agent.hubProbeMu.Unlock()
		if n == 0 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	if peak := maxInFlight.Load(); peak > nodeHubProbeMaxConcurrency {
		t.Fatalf("peak concurrent hub probes = %d, want <= %d", peak, nodeHubProbeMaxConcurrency)
	}

	// Immediate retry of srv.URL after completion must be rejected by 5s cooldown.
	if agent.handleDiscoveredHub(ctx, srv.URL) {
		t.Fatal("immediate retry within cooldown window must be rejected")
	}
}
