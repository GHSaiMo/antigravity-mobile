package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/internal/testutil"
	"antigravity-mobile/web"
)

func makeTestLiveAccount(email string, gemini5hPct float64, updatedAt int64) *cockpit.AccountQuota {
	return &cockpit.AccountQuota{
		ID:               "live:" + email,
		Email:            email,
		Name:             "Test User",
		SubscriptionTier: "PRO",
		IsCurrent:        true,
		Gemini5h: &cockpit.QuotaMetric{
			RemainingFraction: gemini5hPct / 100.0,
			RemainingPercent:  gemini5hPct,
			ResetTime:         "2030-01-01T05:00:00Z",
			ResetFriendly:     "4h 12m",
		},
		UpdatedAt: updatedAt,
	}
}

func setupIsolatedGatewayQuotaTestEnv(t *testing.T) {
	t.Helper()
	testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	t.Setenv("COCKPIT_DATA_DIR", "")
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", t.TempDir())
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	t.Setenv("MGY_PROFILE", "")
	resetLiveQuotaCachesForTest()
	cockpit.InvalidateQuotaCache()
	t.Cleanup(func() {
		resetLiveQuotaCachesForTest()
		cockpit.InvalidateQuotaCache()
	})
}

func TestFetchQuotaPanelSnapshot_TransientFailureUsesStaleLastGoodAndDoesNotNegativeCache(t *testing.T) {
	setupIsolatedGatewayQuotaTestEnv(t)

	origFetcher := liveQuotaFetcher
	t.Cleanup(func() { liveQuotaFetcher = origFetcher })

	var mode atomic.Int32 // 0 = live 74%, 1 = transient error, 2 = live 68%
	var calls atomic.Int32
	initialUpdatedAt := time.Now().Add(-10 * time.Second).UnixMilli()
	recoveredUpdatedAt := time.Now().UnixMilli()

	liveQuotaFetcher = func(_ *http.Client, _ string, _ string) (*cockpit.AccountQuota, error) {
		calls.Add(1)
		switch mode.Load() {
		case 0:
			return makeTestLiveAccount("u@example.com", 74, initialUpdatedAt), nil
		case 1:
			return nil, errors.New("context deadline exceeded")
		default:
			return makeTestLiveAccount("u@example.com", 68, recoveredUpdatedAt), nil
		}
	}

	p := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
	p.SetTestUpstream(19001, "tok-1")

	// 1. Healthy live fetch populates last-known-good.
	resp1, email1, hasLive1, err := fetchQuotaPanelSnapshot(p, false)
	if err != nil || !hasLive1 || email1 != "u@example.com" || resp1 == nil || resp1.CurrentAccount == nil {
		t.Fatalf("initial live fetch failed: resp=%+v email=%q hasLive=%v err=%v", resp1, email1, hasLive1, err)
	}
	if resp1.CurrentAccount.Gemini5h == nil || resp1.CurrentAccount.Gemini5h.RemainingPercent != 74 || resp1.CurrentAccount.Gemini5h.IsStale {
		t.Fatalf("unexpected initial Gemini5h: %+v", resp1.CurrentAccount.Gemini5h)
	}

	// 2. Simulate TTL expiry + upstream transient timeout -> returns stale LKG, hasLive=false, liveEmail="".
	cockpit.InvalidateQuotaCache()
	mode.Store(1)
	resp2, email2, hasLive2, err := fetchQuotaPanelSnapshot(p, false)
	if err != nil {
		t.Fatalf("transient failure fetch returned err: %v", err)
	}
	if hasLive2 {
		t.Fatalf("expected hasLive=false on stale LKG fallback")
	}
	if email2 != "" {
		t.Fatalf("expected empty liveEmail on stale LKG fallback, got %q", email2)
	}
	if resp2 == nil || resp2.CurrentAccount == nil || resp2.CurrentAccount.Gemini5h == nil {
		t.Fatalf("expected stale LKG fallback CurrentAccount to be preserved, got %+v", resp2)
	}
	if resp2.CurrentAccount.Gemini5h.RemainingPercent != 74 {
		t.Fatalf("fallback Gemini5h = %v, want 74", resp2.CurrentAccount.Gemini5h.RemainingPercent)
	}
	if !resp2.CurrentAccount.Gemini5h.IsStale || !resp2.CurrentAccount.Gemini5h.IsCachedFallback {
		t.Fatalf("fallback metric must be marked IsStale & IsCachedFallback: %+v", resp2.CurrentAccount.Gemini5h)
	}
	if resp2.UpdatedAt != initialUpdatedAt {
		t.Fatalf("fallback UpdatedAt = %d, want original %d", resp2.UpdatedAt, initialUpdatedAt)
	}

	// 3. Upstream recovers immediately; because stale LKG was NOT written to quotaPanelCached,
	// the very next call probes upstream right away without waiting 2.5s or needing InvalidateQuotaCache.
	mode.Store(2)
	resp3, email3, hasLive3, err := fetchQuotaPanelSnapshot(p, false)
	if err != nil || !hasLive3 || email3 != "u@example.com" || resp3 == nil || resp3.CurrentAccount == nil {
		t.Fatalf("recovery fetch failed: resp=%+v email=%q hasLive=%v err=%v", resp3, email3, hasLive3, err)
	}
	if resp3.CurrentAccount.Gemini5h == nil || resp3.CurrentAccount.Gemini5h.RemainingPercent != 68 || resp3.CurrentAccount.Gemini5h.IsStale {
		t.Fatalf("expected fresh recovered Gemini5h=68%% (non-stale), got %+v", resp3.CurrentAccount.Gemini5h)
	}
	if calls.Load() != 3 {
		t.Fatalf("expected 3 upstream calls (initial, transient fail, immediate recovery), got %d", calls.Load())
	}
}

func TestFetchQuotaPanelSnapshot_ColdEmptyResponseNotCached(t *testing.T) {
	setupIsolatedGatewayQuotaTestEnv(t)

	origFetcher := liveQuotaFetcher
	t.Cleanup(func() { liveQuotaFetcher = origFetcher })

	var failFirst atomic.Bool
	failFirst.Store(true)
	var calls atomic.Int32
	liveQuotaFetcher = func(_ *http.Client, _ string, _ string) (*cockpit.AccountQuota, error) {
		calls.Add(1)
		if failFirst.Load() {
			return nil, errors.New("dial tcp: connection refused")
		}
		return makeTestLiveAccount("cold@example.com", 90, time.Now().UnixMilli()), nil
	}

	p := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
	p.SetTestUpstream(19002, "tok-cold")

	// 1. Cold transient error returns CurrentAccount == nil and MUST NOT cache into quotaPanelCached.
	resp1, _, hasLive1, err := fetchQuotaPanelSnapshot(p, false)
	if err != nil || hasLive1 || resp1 == nil || resp1.CurrentAccount != nil {
		t.Fatalf("expected cold nil current_account without error, got resp=%+v hasLive=%v err=%v", resp1, hasLive1, err)
	}

	// 2. Immediate retry succeeds without waiting 2.5s TTL.
	failFirst.Store(false)
	resp2, email2, hasLive2, err := fetchQuotaPanelSnapshot(p, false)
	if err != nil || !hasLive2 || email2 != "cold@example.com" || resp2 == nil || resp2.CurrentAccount == nil {
		t.Fatalf("expected immediate recovery after cold empty response, got resp=%+v email=%q hasLive=%v err=%v", resp2, email2, hasLive2, err)
	}
	if calls.Load() != 2 {
		t.Fatalf("expected 2 upstream calls (no negative caching), got %d", calls.Load())
	}
}

func TestFetchQuotaPanelSnapshot_ExplicitSignOutClearsLastGoodAndBumpsEpoch(t *testing.T) {
	setupIsolatedGatewayQuotaTestEnv(t)

	origFetcher := liveQuotaFetcher
	t.Cleanup(func() { liveQuotaFetcher = origFetcher })

	var state atomic.Int32 // 0 = signed in, 1 = signed out, 2 = transient err
	liveQuotaFetcher = func(_ *http.Client, _ string, _ string) (*cockpit.AccountQuota, error) {
		switch state.Load() {
		case 0:
			return makeTestLiveAccount("signout@example.com", 82, time.Now().UnixMilli()), nil
		case 1:
			return nil, cockpit.ErrNoSignedInUser
		default:
			return nil, errors.New("upstream timeout")
		}
	}

	p := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
	p.SetTestUpstream(19003, "tok-signout")

	resp1, _, hasLive1, err := fetchQuotaPanelSnapshot(p, false)
	if err != nil || !hasLive1 || resp1.CurrentAccount == nil {
		t.Fatalf("initial signed-in fetch failed: resp=%+v hasLive=%v err=%v", resp1, hasLive1, err)
	}
	epochBefore := resp1.AccountEpoch

	// Explicit sign-out must NOT return LKG and must bump AccountEpoch once so clients clear old quota.
	cockpit.InvalidateQuotaCache()
	state.Store(1)
	resp2, _, hasLive2, err := fetchQuotaPanelSnapshot(p, false)
	if err != nil || hasLive2 || resp2 == nil {
		t.Fatalf("sign-out fetch failed: resp=%+v hasLive=%v err=%v", resp2, hasLive2, err)
	}
	if resp2.CurrentAccount != nil {
		t.Fatalf("explicit sign-out must return CurrentAccount=nil, got %+v", resp2.CurrentAccount)
	}
	if resp2.AccountEpoch <= epochBefore {
		t.Fatalf("explicit sign-out must bump AccountEpoch (>%d), got %d", epochBefore, resp2.AccountEpoch)
	}
	epochAfterSignOut := resp2.AccountEpoch

	// Repeated sign-out poll must not endlessly bump AccountEpoch.
	resp3, _, _, err := fetchQuotaPanelSnapshot(p, false)
	if err != nil || resp3.CurrentAccount != nil {
		t.Fatalf("second sign-out poll unexpected: resp=%+v err=%v", resp3, err)
	}
	if resp3.AccountEpoch != epochAfterSignOut {
		t.Fatalf("repeated sign-out poll bumped AccountEpoch from %d to %d", epochAfterSignOut, resp3.AccountEpoch)
	}

	// Follow-up transient error must NOT resurrect the signed-out account.
	state.Store(2)
	resp4, _, _, err := fetchQuotaPanelSnapshot(p, false)
	if err != nil || resp4.CurrentAccount != nil {
		t.Fatalf("transient error after sign-out resurrected old account: %+v err=%v", resp4, err)
	}
}

func TestFetchQuotaPanelSnapshot_AccountSwitchAndNewUpstreamRejectLastGood(t *testing.T) {
	setupIsolatedGatewayQuotaTestEnv(t)

	origFetcher := liveQuotaFetcher
	t.Cleanup(func() { liveQuotaFetcher = origFetcher })

	var fail atomic.Bool
	liveQuotaFetcher = func(_ *http.Client, _ string, _ string) (*cockpit.AccountQuota, error) {
		if fail.Load() {
			return nil, errors.New("upstream unavailable")
		}
		return makeTestLiveAccount("old@example.com", 77, time.Now().UnixMilli()), nil
	}

	p := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
	p.SetTestUpstream(19004, "tok-a")

	// Seed LKG.
	if resp, _, hasLive, err := fetchQuotaPanelSnapshot(p, false); err != nil || !hasLive || resp.CurrentAccount == nil {
		t.Fatalf("seed LKG failed: resp=%+v hasLive=%v err=%v", resp, hasLive, err)
	}

	// 1. Account switch bumps epoch -> old epoch LKG must NEVER leak into new epoch.
	cockpit.BumpAccountEpoch()
	fail.Store(true)
	respAfterSwitch, _, _, err := fetchQuotaPanelSnapshot(p, false)
	if err != nil {
		t.Fatalf("post-switch fetch err: %v", err)
	}
	if respAfterSwitch.CurrentAccount != nil {
		t.Fatalf("LKG leaked across AccountEpoch bump: %+v", respAfterSwitch.CurrentAccount)
	}

	// 2. Re-seed LKG on (19004, tok-a), then switch to a new LS instance (19005, tok-b) before epoch bump.
	fail.Store(false)
	if resp, _, hasLive, err := fetchQuotaPanelSnapshot(p, false); err != nil || !hasLive || resp.CurrentAccount == nil {
		t.Fatalf("re-seed LKG failed: resp=%+v hasLive=%v err=%v", resp, hasLive, err)
	}
	p.SetTestUpstream(19005, "tok-b")
	fail.Store(true)
	respNewUpstream, _, _, err := fetchQuotaPanelSnapshot(p, false)
	if err != nil {
		t.Fatalf("new upstream fetch err: %v", err)
	}
	if respNewUpstream.CurrentAccount != nil {
		t.Fatalf("LKG leaked across new upstream (port/token) process: %+v", respNewUpstream.CurrentAccount)
	}
}

func TestFetchQuotaPanelSnapshot_LastGoodExpiresAfterTTL(t *testing.T) {
	setupIsolatedGatewayQuotaTestEnv(t)

	origFetcher := liveQuotaFetcher
	origTTL := liveQuotaLastGoodTTL
	t.Cleanup(func() {
		liveQuotaFetcher = origFetcher
		liveQuotaLastGoodTTL = origTTL
	})
	liveQuotaLastGoodTTL = 35 * time.Millisecond

	var fail atomic.Bool
	liveQuotaFetcher = func(_ *http.Client, _ string, _ string) (*cockpit.AccountQuota, error) {
		if fail.Load() {
			return nil, errors.New("timeout")
		}
		return makeTestLiveAccount("ttl@example.com", 55, time.Now().UnixMilli()), nil
	}

	p := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
	p.SetTestUpstream(19006, "tok-ttl")

	if resp, _, hasLive, err := fetchQuotaPanelSnapshot(p, false); err != nil || !hasLive || resp.CurrentAccount == nil {
		t.Fatalf("seed LKG failed: resp=%+v hasLive=%v err=%v", resp, hasLive, err)
	}

	time.Sleep(50 * time.Millisecond)
	cockpit.InvalidateQuotaCache()
	fail.Store(true)

	respExpired, _, hasLiveExpired, err := fetchQuotaPanelSnapshot(p, false)
	if err != nil || hasLiveExpired {
		t.Fatalf("expired fetch unexpected: resp=%+v hasLive=%v err=%v", respExpired, hasLiveExpired, err)
	}
	if respExpired.CurrentAccount != nil {
		t.Fatalf("expected LKG to expire after TTL, got %+v", respExpired.CurrentAccount)
	}
}

func TestFetchQuotaPanelSnapshot_BucketlessLiveBackfillsStaleBuckets(t *testing.T) {
	setupIsolatedGatewayQuotaTestEnv(t)

	origFetcher := liveQuotaFetcher
	t.Cleanup(func() { liveQuotaFetcher = origFetcher })

	var mode atomic.Int32 // 0 = full 74%, 1 = bucketless same email, 2 = full 70%
	liveQuotaFetcher = func(_ *http.Client, _ string, _ string) (*cockpit.AccountQuota, error) {
		switch mode.Load() {
		case 0:
			return makeTestLiveAccount("partial@example.com", 74, time.Now().Add(-5*time.Second).UnixMilli()), nil
		case 1:
			return &cockpit.AccountQuota{
				ID:               "live:partial@example.com",
				Email:            "partial@example.com",
				Name:             "Test User",
				SubscriptionTier: "PRO",
				IsCurrent:        true,
				UpdatedAt:        time.Now().UnixMilli(),
			}, nil
		default:
			return makeTestLiveAccount("partial@example.com", 70, time.Now().UnixMilli()), nil
		}
	}

	p := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
	p.SetTestUpstream(19007, "tok-partial")

	if resp, _, hasLive, err := fetchQuotaPanelSnapshot(p, false); err != nil || !hasLive || resp.CurrentAccount == nil {
		t.Fatalf("seed failed: resp=%+v hasLive=%v err=%v", resp, hasLive, err)
	}

	cockpit.InvalidateQuotaCache()
	mode.Store(1)
	respDegraded, _, hasLiveDegraded, err := fetchQuotaPanelSnapshot(p, false)
	if err != nil || hasLiveDegraded {
		t.Fatalf("expected degraded response with hasLive=false, got hasLive=%v err=%v", hasLiveDegraded, err)
	}
	if respDegraded.CurrentAccount == nil || respDegraded.CurrentAccount.Gemini5h == nil ||
		respDegraded.CurrentAccount.Gemini5h.RemainingPercent != 74 || !respDegraded.CurrentAccount.Gemini5h.IsStale {
		t.Fatalf("expected stale backfilled Gemini5h=74%%, got %+v", respDegraded.CurrentAccount)
	}

	// Degraded response must not be cached in quotaPanelCached -> immediate recovery on next call.
	mode.Store(2)
	respRecovered, _, hasLiveRecovered, err := fetchQuotaPanelSnapshot(p, false)
	if err != nil || !hasLiveRecovered || respRecovered.CurrentAccount == nil ||
		respRecovered.CurrentAccount.Gemini5h == nil || respRecovered.CurrentAccount.Gemini5h.RemainingPercent != 70 {
		t.Fatalf("expected immediate recovery to 70%%, got resp=%+v hasLive=%v err=%v", respRecovered, hasLiveRecovered, err)
	}
}

func TestRefreshEndpoint_TransientFailureRetainsLastGoodQuota(t *testing.T) {
	setupIsolatedGatewayQuotaTestEnv(t)

	origFetcher := liveQuotaFetcher
	t.Cleanup(func() { liveQuotaFetcher = origFetcher })

	var fail atomic.Bool
	liveQuotaFetcher = func(_ *http.Client, _ string, _ string) (*cockpit.AccountQuota, error) {
		if fail.Load() {
			return nil, errors.New("temporary upstream blip")
		}
		return makeTestLiveAccount("refresh@example.com", 74, time.Now().UnixMilli()), nil
	}

	tmpDir := t.TempDir()
	authStore, err := auth.NewAuthStore(filepath.Join(tmpDir, "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(authStore.Close)
	const rawToken = "tok_quota_refresh_lkg_test"
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   "dev-refresh-lkg",
		DeviceName: "iPhone",
		Platform:   "ios",
		TokenHash:  auth.HashToken(rawToken),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}

	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58902, false)
	t.Cleanup(authHandler.Close)
	insp := inspector.NewInspector(10 * time.Second)
	p := proxy.NewProxy(insp)
	p.SetTestUpstream(19008, "tok-refresh")
	router := buildRouter(authStore, authHandler, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{})

	newAuthedReq := func(method, path string) *http.Request {
		req := httptest.NewRequest(method, path, nil)
		req.RemoteAddr = "127.0.0.1:43210"
		req.Header.Set("Authorization", "Bearer "+rawToken)
		return req
	}

	// 1. Initial GET populates LKG.
	rr1 := httptest.NewRecorder()
	router.ServeHTTP(rr1, newAuthedReq(http.MethodGet, "/api/v1/cockpit/quotas"))
	if rr1.Code != http.StatusOK {
		t.Fatalf("GET quotas status=%d body=%s", rr1.Code, rr1.Body.String())
	}

	// 2. POST /api/v1/cockpit/refresh hits transient failure -> must preserve LKG marked stale.
	fail.Store(true)
	rr2 := httptest.NewRecorder()
	router.ServeHTTP(rr2, newAuthedReq(http.MethodPost, "/api/v1/cockpit/refresh?mode=manual"))
	if rr2.Code != http.StatusOK {
		t.Fatalf("POST refresh status=%d body=%s", rr2.Code, rr2.Body.String())
	}
	var refreshed cockpit.CockpitQuotaResponse
	if err := json.Unmarshal(rr2.Body.Bytes(), &refreshed); err != nil {
		t.Fatalf("decode refresh response: %v", err)
	}
	if refreshed.CurrentAccount == nil || refreshed.CurrentAccount.Gemini5h == nil {
		t.Fatalf("POST /cockpit/refresh wiped CurrentAccount on transient blip: %s", rr2.Body.String())
	}
	if refreshed.CurrentAccount.Gemini5h.RemainingPercent != 74 || !refreshed.CurrentAccount.Gemini5h.IsStale {
		t.Fatalf("expected stale LKG 74%% from POST /cockpit/refresh, got %+v", refreshed.CurrentAccount.Gemini5h)
	}
}

func TestUpdateLiveQuotaCacheAfterClaim_InvalidatesPanelCacheAndBlocksStaleInflightWriteback(t *testing.T) {
	t.Run("invalidates cached pre-claim quotaPanelCached immediately", func(t *testing.T) {
		setupIsolatedGatewayQuotaTestEnv(t)

		origFetcher := liveQuotaFetcher
		t.Cleanup(func() { liveQuotaFetcher = origFetcher })

		var calls atomic.Int32
		liveQuotaFetcher = func(_ *http.Client, _ string, _ string) (*cockpit.AccountQuota, error) {
			calls.Add(1)
			return makeTestLiveAccount("claim@example.com", 0, time.Now().UnixMilli()), nil
		}

		p := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
		p.SetTestUpstream(19021, "tok-claim-1")

		// 1. Populate both liveQuotaCached and quotaPanelCached with pre-claim 0%.
		respBefore, _, hasLive, err := fetchQuotaPanelSnapshot(p, false)
		if err != nil || !hasLive || respBefore == nil || respBefore.CurrentAccount == nil || respBefore.CurrentAccount.Gemini5h == nil {
			t.Fatalf("pre-claim fetch failed: resp=%+v hasLive=%v err=%v", respBefore, hasLive, err)
		}
		if respBefore.CurrentAccount.Gemini5h.RemainingPercent != 0 {
			t.Fatalf("expected pre-claim 0%%, got %.1f%%", respBefore.CurrentAccount.Gemini5h.RemainingPercent)
		}

		// 2. Apply authoritative post-claim 100% snapshot via updateLiveQuotaCacheAfterClaim.
		postClaim := makeTestLiveAccount("claim@example.com", 100, time.Now().UnixMilli())
		updateLiveQuotaCacheAfterClaim(p, postClaim)

		// 3. Immediate fetchQuotaPanelSnapshot must reflect 100% without hitting stale 0% panel cache or re-fetching stale 0% upstream.
		respAfter, _, hasLiveAfter, err := fetchQuotaPanelSnapshot(p, false)
		if err != nil || !hasLiveAfter || respAfter == nil || respAfter.CurrentAccount == nil || respAfter.CurrentAccount.Gemini5h == nil {
			t.Fatalf("post-claim fetch failed: resp=%+v hasLive=%v err=%v", respAfter, hasLiveAfter, err)
		}
		if respAfter.CurrentAccount.Gemini5h.RemainingPercent != 100 {
			t.Fatalf("expected post-claim 100%% immediately, got %.1f%% (upstream calls=%d)", respAfter.CurrentAccount.Gemini5h.RemainingPercent, calls.Load())
		}
		if calls.Load() != 1 {
			t.Fatalf("expected post-claim snapshot to serve from refreshed live cache (1 upstream call), got %d", calls.Load())
		}
	})

	t.Run("blocks stale in-flight panel snapshot from poisoning cache after claim", func(t *testing.T) {
		setupIsolatedGatewayQuotaTestEnv(t)

		origFetcher := liveQuotaFetcher
		t.Cleanup(func() { liveQuotaFetcher = origFetcher })

		entered := make(chan struct{})
		release := make(chan struct{})
		var calls atomic.Int32
		liveQuotaFetcher = func(_ *http.Client, _ string, _ string) (*cockpit.AccountQuota, error) {
			n := calls.Add(1)
			if n == 1 {
				close(entered)
				<-release
			}
			return makeTestLiveAccount("claim@example.com", 0, time.Now().UnixMilli()), nil
		}

		p := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
		p.SetTestUpstream(19022, "tok-claim-2")

		// 1. Start an in-flight pre-claim quotaPanelSnapshot that will resolve to 0%.
		done := make(chan struct{})
		go func() {
			defer close(done)
			_, _, _, _ = fetchQuotaPanelSnapshot(p, false)
		}()
		<-entered

		// 2. While the stale 0% snapshot is in flight, claim succeeds and updates cache to 100%.
		postClaim := makeTestLiveAccount("claim@example.com", 100, time.Now().UnixMilli())
		updateLiveQuotaCacheAfterClaim(p, postClaim)

		// 3. Let the stale pre-claim flight finish; it must NOT overwrite quotaPanelCached or liveQuotaLastGood with 0%.
		close(release)
		<-done

		respAfter, _, hasLiveAfter, err := fetchQuotaPanelSnapshot(p, false)
		if err != nil || !hasLiveAfter || respAfter == nil || respAfter.CurrentAccount == nil || respAfter.CurrentAccount.Gemini5h == nil {
			t.Fatalf("post-claim fetch failed: resp=%+v hasLive=%v err=%v", respAfter, hasLiveAfter, err)
		}
		if respAfter.CurrentAccount.Gemini5h.RemainingPercent != 100 {
			t.Fatalf("stale in-flight pre-claim snapshot poisoned cache: got %.1f%%, want 100%%", respAfter.CurrentAccount.Gemini5h.RemainingPercent)
		}
		lkg, _, ok := lookupLastGoodLiveQuota(p, 19022, "tok-claim-2", cockpit.CurrentAccountEpoch(), time.Now())
		if !ok || lkg == nil || lkg.Gemini5h == nil || lkg.Gemini5h.RemainingPercent != 100 {
			t.Fatalf("stale in-flight pre-claim snapshot poisoned last-known-good: ok=%v lkg=%+v", ok, lkg)
		}
	})

	t.Run("stale post-claim fallback clears liveQuotaCached and only refreshes LKG", func(t *testing.T) {
		setupIsolatedGatewayQuotaTestEnv(t)

		origFetcher := liveQuotaFetcher
		t.Cleanup(func() { liveQuotaFetcher = origFetcher })

		var mode atomic.Int32
		var calls atomic.Int32
		liveQuotaFetcher = func(_ *http.Client, _ string, _ string) (*cockpit.AccountQuota, error) {
			calls.Add(1)
			if mode.Load() == 0 {
				return makeTestLiveAccount("claim-stale@example.com", 0, time.Now().UnixMilli()), nil
			}
			return makeTestLiveAccount("claim-stale@example.com", 100, time.Now().UnixMilli()), nil
		}

		p := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
		p.SetTestUpstream(19023, "tok-claim-3")

		// 1. Populate both caches with pre-claim 0%.
		if resp, _, hasLive, err := fetchQuotaPanelSnapshot(p, false); err != nil || !hasLive || resp == nil {
			t.Fatalf("pre-claim fetch failed: resp=%+v hasLive=%v err=%v", resp, hasLive, err)
		}

		// 2. Apply a partially-stale post-claim snapshot (e.g. LKG fallback with partial overlay).
		partialStale := makeTestLiveAccount("claim-stale@example.com", 100, time.Now().UnixMilli())
		partialStale.Claude5h = &cockpit.QuotaMetric{
			RemainingFraction: 0.4,
			RemainingPercent:  40,
			IsStale:           true,
			IsCachedFallback:  true,
		}
		updateLiveQuotaCacheAfterClaim(p, partialStale)

		// liveQuotaCached must be cleared (not populated with stale metrics), while LKG gets 100%.
		liveQuotaCacheMu.Lock()
		cachedAfter := liveQuotaCached
		liveQuotaCacheMu.Unlock()
		if cachedAfter != nil {
			t.Fatalf("expected liveQuotaCached to be cleared for stale post-claim fallback, got %+v", cachedAfter)
		}
		lkg, _, ok := lookupLastGoodLiveQuota(p, 19023, "tok-claim-3", cockpit.CurrentAccountEpoch(), time.Now())
		if !ok || lkg == nil || lkg.Gemini5h == nil || lkg.Gemini5h.RemainingPercent != 100 {
			t.Fatalf("expected LKG to reflect post-claim 100%%, ok=%v lkg=%+v", ok, lkg)
		}

		// 3. Next fetch must probe upstream (not serve stale fallback as fresh live cache).
		mode.Store(1)
		respAfter, _, hasLiveAfter, err := fetchQuotaPanelSnapshot(p, false)
		if err != nil || !hasLiveAfter || respAfter == nil || respAfter.CurrentAccount == nil || respAfter.CurrentAccount.Gemini5h == nil {
			t.Fatalf("post-claim recovery fetch failed: resp=%+v hasLive=%v err=%v", respAfter, hasLiveAfter, err)
		}
		if respAfter.CurrentAccount.Gemini5h.RemainingPercent != 100 {
			t.Fatalf("expected recovered 100%%, got %.1f%%", respAfter.CurrentAccount.Gemini5h.RemainingPercent)
		}
		if calls.Load() != 2 {
			t.Fatalf("expected 2 upstream calls (initial + probe after clearing stale cache), got %d", calls.Load())
		}
	})
}
