package auth

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestWhitelist_RejectsPathTraversalAndNonCanonicalPaths(t *testing.T) {
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth_store.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	var nextHits atomic.Int32
	mw := AuthMiddlewareWithPolicy(store, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}), AuthPolicy{})

	traversals := []string{
		"/js/../api/v1/cockpit/quotas",
		"/web/../gateway/status",
		"/c/../api/v1/files/list",
		"/icons/../gateway/status",
		"/symbols-icons/../gateway/status",
		"/api/v1/devices/..",
		"/api/v1/devices/.",
		"/api/v1/devices//dev-1",
		"/js//app.js",
		`/js/..\api/v1/cockpit/quotas`,
	}

	for _, p := range traversals {
		if IsWhitelistedPath(p) {
			t.Errorf("IsWhitelistedPath(%q) = true, want false", p)
		}
		req := httptest.NewRequest(http.MethodGet, "http://gw.example.com/", nil)
		req.URL.Path = p
		req.RemoteAddr = "203.0.113.50:12345"
		if IsWhitelistedRequest(req) {
			t.Errorf("IsWhitelistedRequest(%q) = true, want false", p)
		}
		rec := httptest.NewRecorder()
		mw.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("AuthMiddleware(%q): got %d, want 401", p, rec.Code)
		}
	}
	if nextHits.Load() != 0 {
		t.Fatalf("traversal paths reached protected handler %d times", nextHits.Load())
	}

	// Ensure /api/v1/files/raw traversal does NOT allow query auth_token extraction.
	rawTraversal := httptest.NewRequest(http.MethodGet, "http://gw.example.com/?auth_token=tok_secret", nil)
	rawTraversal.URL.Path = "/api/v1/files/raw/../gateway/status"
	if tok, src := ExtractTokenWithSource(rawTraversal); tok != "" || src != TokenSourceNone {
		t.Fatalf("traversal under /api/v1/files/raw extracted query token (%q, %v)", tok, src)
	}
}

func TestMiddleware_BlocksTraversalOnTicketCookieAndCSP(t *testing.T) {
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth_store.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	const (
		devID  = "dev-sec03-trav"
		rawTok = "tok_sec03_traversal_test_0123456789"
	)
	if err := store.AddDevice(PairedDevice{
		DeviceID:   devID,
		DeviceName: "TestPhone",
		Platform:   "ios",
		TokenHash:  HashToken(rawTok),
	}); err != nil {
		t.Fatal(err)
	}

	var nextHits atomic.Int32
	mw := AuthMiddlewareWithPolicy(store, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}), AuthPolicy{})

	// 1. Traversal under /api/v1/files/raw, /api/v1/files/zip-entry, /gateway/sidecar-ui/, and
	// /gateway/cascade/stream must NOT accept one-time ?ticket= tokens or mint sidecar cookies.
	ticketPaths := []string{
		"/api/v1/files/raw/../../../gateway/status",
		"/api/v1/files/zip-entry/../gateway/status",
		"/gateway/sidecar-ui/../gateway/status",
		"/gateway/cascade/stream/../status",
	}
	for _, p := range ticketPaths {
		ticket, err := store.IssueWSTicket(devID)
		if err != nil {
			t.Fatalf("IssueWSTicket: %v", err)
		}
		req := httptest.NewRequest(http.MethodGet, "http://gw.example.com/?ticket="+ticket, nil)
		req.URL.Path = p
		req.RemoteAddr = "203.0.113.50:12345"
		rec := httptest.NewRecorder()
		mw.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("ticket traversal %q: got %d, want 401", p, rec.Code)
		}
		for _, c := range rec.Result().Cookies() {
			if c.Name == SidecarSessionCookieName {
				t.Errorf("ticket traversal %q minted %s cookie", p, SidecarSessionCookieName)
			}
		}
	}

	// 2. Traversal under /gateway/cascade/stream must NOT accept ?auth_token= query parameter.
	wsTokenReq := httptest.NewRequest(http.MethodGet, "http://gw.example.com/?auth_token="+rawTok, nil)
	wsTokenReq.URL.Path = "/gateway/cascade/stream/../status"
	wsTokenReq.RemoteAddr = "203.0.113.50:12345"
	wsTokenRec := httptest.NewRecorder()
	mw.ServeHTTP(wsTokenRec, wsTokenReq)
	if wsTokenRec.Code != http.StatusUnauthorized {
		t.Fatalf("ws query token traversal: got %d, want 401", wsTokenRec.Code)
	}

	// 3. Traversal under /gateway/sidecar-ui/ must NOT honor agy_sidecar_st session cookie.
	sidecarSess, err := store.IssueSidecarSession(devID)
	if err != nil {
		t.Fatal(err)
	}
	sidecarReq := httptest.NewRequest(http.MethodGet, "http://gw.example.com/", nil)
	sidecarReq.URL.Path = "/gateway/sidecar-ui/../gateway/status"
	sidecarReq.RemoteAddr = "203.0.113.50:12345"
	sidecarReq.AddCookie(&http.Cookie{Name: SidecarSessionCookieName, Value: sidecarSess})
	sidecarRec := httptest.NewRecorder()
	mw.ServeHTTP(sidecarRec, sidecarReq)
	if sidecarRec.Code != http.StatusUnauthorized {
		t.Fatalf("sidecar cookie traversal: got %d, want 401", sidecarRec.Code)
	}

	// 4. Traversal under /api/v1/files/raw must NOT bypass CookieWriteCSRFOK on mutating requests.
	csrfReq := httptest.NewRequest(http.MethodPost, "http://gw.example.com/", nil)
	csrfReq.URL.Path = "/api/v1/files/raw/../../../gateway/action"
	csrfReq.Host = "gw.example.com"
	csrfReq.RemoteAddr = "203.0.113.50:12345"
	csrfReq.Header.Set("Origin", "https://evil.example.com")
	csrfReq.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: rawTok})
	csrfRec := httptest.NewRecorder()
	mw.ServeHTTP(csrfRec, csrfReq)
	if csrfRec.Code != http.StatusForbidden {
		t.Fatalf("raw file CSRF traversal: got %d, want 403", csrfRec.Code)
	}

	if nextHits.Load() != 0 {
		t.Fatalf("auth traversal requests reached protected handler %d times", nextHits.Load())
	}

	// 5. SecurityHeadersMiddleware must NOT downgrade StrictPWACSP / X-Frame-Options: DENY on
	// non-canonical traversal paths under /desktop/ or /gateway/sidecar-ui/.
	secMW := SecurityHeadersMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	for _, tc := range []struct {
		name string
		path string
		q    string
	}{
		{"desktop_traversal_with_desktop_ua", "/desktop/../api/v1/status", "?view=desktop"},
		{"sidecar_traversal", "/gateway/sidecar-ui/../api/v1/status", ""},
	} {
		req := httptest.NewRequest(http.MethodGet, "http://gw.example.com/"+tc.q, nil)
		req.URL.Path = tc.path
		req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 Chrome/130.0.0.0")
		rec := httptest.NewRecorder()
		secMW.ServeHTTP(rec, req)
		if got := rec.Header().Get("Content-Security-Policy"); got != StrictPWACSP {
			t.Errorf("%s: CSP downgraded to %q, want StrictPWACSP", tc.name, got)
		}
		if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
			t.Errorf("%s: X-Frame-Options downgraded to %q, want DENY", tc.name, got)
		}
	}
}

func TestHandlePair_RateLimitBeforeDecodeAndBodyCap(t *testing.T) {
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth_store.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	h := NewAuthHandler(store, NewPairingManager(), "0.0.0.0", 58900, false)
	defer h.Close()

	// Oversized (>16 KiB) payload must be rejected before decoding full body, and still count toward pairLimiter.
	hugeBody := `{"pairing_code":"` + strings.Repeat("A", maxAuthJSONBodyBytes+4096) + `"}`
	reqOversize := httptest.NewRequest(http.MethodPost, "/api/v1/auth/pair", strings.NewReader(hugeBody))
	reqOversize.RemoteAddr = "198.51.100.42:40000"
	recOversize := httptest.NewRecorder()
	h.HandlePair(recOversize, reqOversize)
	if recOversize.Code != http.StatusBadRequest {
		t.Fatalf("oversized pair JSON: got %d, want 400", recOversize.Code)
	}

	// Exhaust remaining 7 attempts in the 8/min window with malformed JSON (previously bypassed rate limit!).
	for i := 0; i < 7; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/pair", strings.NewReader("{bad-json"))
		req.RemoteAddr = "198.51.100.42:40001"
		rec := httptest.NewRecorder()
		h.HandlePair(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("malformed attempt #%d: got %d, want 400", i+2, rec.Code)
		}
	}

	// 9th attempt from the same IP must hit 429 BEFORE JSON parsing.
	reqLimited := httptest.NewRequest(http.MethodPost, "/api/v1/auth/pair", strings.NewReader("{bad-json"))
	reqLimited.RemoteAddr = "198.51.100.42:40002"
	recLimited := httptest.NewRecorder()
	h.HandlePair(recLimited, reqLimited)
	if recLimited.Code != http.StatusTooManyRequests {
		t.Fatalf("9th attempt: got %d, want 429 Too Many Requests", recLimited.Code)
	}
	if got := recLimited.Header().Get("Retry-After"); got != "60" {
		t.Fatalf("expected Retry-After=60, got %q", got)
	}

	// PairFromEncryptedPayload must also reject >16 KiB payload and honor pairLimiter.
	encReq := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/pair", nil)
	encReq.RemoteAddr = "198.51.100.99:50000"
	_, _, status, err := h.PairFromEncryptedPayload(bytes.Repeat([]byte("x"), maxAuthJSONBodyBytes+1), "", encReq)
	if err != nil || status != http.StatusBadRequest {
		t.Fatalf("oversized encrypted pair: status=%d err=%v, want 400", status, err)
	}
}

func TestRequestAuthorizedAndE2EEReadyContextFastPath(t *testing.T) {
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth_store.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	h := NewAuthHandler(store, NewPairingManager(), "0.0.0.0", 58900, false)
	defer h.Close()

	// Unauthenticated request without context or token returns false.
	unauthReq := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
	unauthReq.RemoteAddr = "203.0.113.10:1234"
	if h.RequestAuthorized(unauthReq) {
		t.Fatal("expected unauthenticated request to return false")
	}

	// Request carrying authenticated device in context uses O(1) fast path without Authorization header.
	ctxReq := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
	ctxReq.RemoteAddr = "203.0.113.10:1234"
	ctxReq = ctxReq.WithContext(context.WithValue(ctxReq.Context(), DeviceContextKey, &PairedDevice{
		DeviceID:  "dev-fast-1",
		Platform:  "ios",
		E2EEReady: true,
	}))
	if !h.RequestAuthorized(ctxReq) {
		t.Fatal("expected DeviceContextKey fast-path to return true")
	}
	if !h.requestDeviceE2EEReady(ctxReq) {
		t.Fatal("expected requestDeviceE2EEReady to return true from DeviceContextKey")
	}

	// Paired device with E2EEReady=false in context must return false immediately without fallback re-hash.
	ctxNotReady := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
	ctxNotReady = ctxNotReady.WithContext(context.WithValue(ctxNotReady.Context(), DeviceContextKey, &PairedDevice{
		DeviceID:  "dev-fast-2",
		Platform:  "ios",
		E2EEReady: false,
	}))
	if h.requestDeviceE2EEReady(ctxNotReady) {
		t.Fatal("expected requestDeviceE2EEReady to return false for E2EEReady=false device in context")
	}
}

func TestResolveLANHost_SingleflightCoalescesConcurrentRefresh(t *testing.T) {
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth_store.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	h := NewAuthHandler(store, NewPairingManager(), "0.0.0.0", 58900, false)
	defer h.Close()

	var calls atomic.Int32
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	h.SetLANIPResolver(func() string {
		if calls.Add(1) == 1 {
			started <- struct{}{}
			<-release
		}
		return "192.168.50.88"
	})

	// Force TTL expiration so concurrent callers all trigger a refresh simultaneously.
	h.mu.Lock()
	h.lanHostRefreshedAt = time.Now().Add(-2 * lanHostRefreshTTL)
	h.mu.Unlock()

	const workers = 32
	results := make([]string, workers)
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(idx int) {
			defer wg.Done()
			results[idx] = h.resolveLANHost()
		}(i)
	}

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for first resolver call")
	}
	time.Sleep(30 * time.Millisecond)
	close(release)
	wg.Wait()

	if got := calls.Load(); got != 1 {
		t.Fatalf("resolver invoked %d times under %d concurrent callers, want 1", got, workers)
	}
	for i, res := range results {
		if res != "192.168.50.88" {
			t.Fatalf("caller %d got %q, want 192.168.50.88", i, res)
		}
	}
}

func BenchmarkRequestAuthorized(b *testing.B) {
	store, err := NewAuthStore(filepath.Join(b.TempDir(), "auth_store.json"))
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()

	rawTok := "tok_bench_request_authorized_0123456789abcdef"
	dev := PairedDevice{
		DeviceID:   "dev-bench-1",
		DeviceName: "iPhone",
		Platform:   "ios",
		TokenHash:  HashToken(rawTok),
		E2EEReady:  true,
	}
	if err := store.AddDevice(dev); err != nil {
		b.Fatal(err)
	}
	h := NewAuthHandler(store, NewPairingManager(), "0.0.0.0", 58900, false)
	defer h.Close()

	b.Run("ContextFastPath", func(b *testing.B) {
		req := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
		req.RemoteAddr = "203.0.113.10:1234"
		req.Header.Set("Authorization", "Bearer "+rawTok)
		req = req.WithContext(context.WithValue(req.Context(), DeviceContextKey, &dev))
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			if !h.RequestAuthorized(req) {
				b.Fatal("expected authorized")
			}
		}
	})

	b.Run("TokenHashFallback", func(b *testing.B) {
		req := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
		req.RemoteAddr = "203.0.113.10:1234"
		req.Header.Set("Authorization", "Bearer "+rawTok)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			if !h.RequestAuthorized(req) {
				b.Fatal("expected authorized")
			}
		}
	})
}
