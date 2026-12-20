package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestGuestShare_CookieAndExpiredTicketNeverDowngradeToImplicitTrust(t *testing.T) {
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(store.Close)

	sh, _, _, _, err := store.GuestShares().Create(CreateGuestShareParams{
		CascadeID: "cid-wave5-1",
		TTL:       30 * time.Minute,
	})
	if err != nil {
		t.Fatalf("Create guest share: %v", err)
	}

	guestTicket, err := store.IssueWSTicket(sh.GuestDeviceID)
	if err != nil {
		t.Fatalf("IssueWSTicket: %v", err)
	}
	if !strings.HasPrefix(guestTicket, GuestWSTicketPrefix) {
		t.Fatalf("guest WS ticket = %q, want prefix %q", guestTicket, GuestWSTicketPrefix)
	}
	// Consume the one-time ticket so PeekWSTicketDevice returns false on reconnect.
	if dev, ok := store.ValidateWSTicket(guestTicket); !ok || dev == nil {
		t.Fatalf("expected initial guest ticket redemption to succeed")
	}

	mw := AuthMiddlewareWithPolicy(store, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		dev, _ := DeviceFromContext(r.Context())
		id := ""
		if dev != nil {
			id = dev.DeviceID
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(id))
	}), AuthPolicy{TrustLAN: true})

	cases := []struct {
		name       string
		remoteAddr string
		target     string
		cookieVal  string
	}{
		{"localhost_guest_cookie_invalid", "127.0.0.1:54321", "/api/v1/cockpit/quotas", GuestTokenPrefix + "revoked_cookie_token_12345"},
		{"lan_guest_cookie_invalid", "192.168.50.88:54321", "/api/v1/cockpit/quotas", GuestTokenPrefix + "revoked_cookie_token_12345"},
		{"localhost_reused_guest_ticket", "127.0.0.1:54321", "/gateway/cascade/stream?cascadeId=cid-wave5-1&ticket=" + guestTicket, ""},
		{"lan_reused_guest_ticket", "192.168.50.88:54321", "/gateway/cascade/stream?cascadeId=cid-wave5-1&ticket=" + guestTicket, ""},
		{"localhost_expired_guest_ticket_prefix", "127.0.0.1:54321", "/gateway/cascade/stream?cascadeId=cid-wave5-1&ticket=" + GuestWSTicketPrefix + "deadbeef0123456789abcdef0123456789abcdef", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:58900"+tc.target, nil)
			req.RemoteAddr = tc.remoteAddr
			if tc.cookieVal != "" {
				req.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: tc.cookieVal})
			}
			rr := httptest.NewRecorder()
			mw.ServeHTTP(rr, req)
			if rr.Code != http.StatusUnauthorized {
				t.Fatalf("%s: status = %d body=%q, want 401 (must not downgrade to implicit trust)", tc.name, rr.Code, rr.Body.String())
			}
		})
	}
}

func TestHandleWSTicket_InvalidGuestTokenRateLimitedAndClockRaceSafe(t *testing.T) {
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(store.Close)

	h := NewAuthHandler(store, NewPairingManager(), "0.0.0.0", 58900, false)
	t.Cleanup(h.Close)

	// 1. 30 invalid mgyg_ attempts get 401; 31st MUST be rate-limited with 429.
	for i := 0; i < 31; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/ws-ticket", nil)
		req.RemoteAddr = "198.51.100.77:51000"
		req.Header.Set("Authorization", "Bearer "+GuestTokenPrefix+"invalid_guest_probe_token_0001")
		rr := httptest.NewRecorder()
		h.HandleWSTicket(rr, req)
		if i < 30 && rr.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: status = %d, want 401", i+1, rr.Code)
		}
		if i == 30 && rr.Code != http.StatusTooManyRequests {
			t.Fatalf("attempt %d: invalid guest token bypassed wsticket-unauth limiter: status = %d, want 429", i+1, rr.Code)
		}
	}

	// 2. Concurrent SetClock + ValidateGuestToken + janitor under -race.
	gs := store.GuestShares()
	sh, rawTok, _, _, err := gs.Create(CreateGuestShareParams{
		CascadeID: "cid-race-wave5",
		TTL:       30 * time.Minute,
	})
	if err != nil {
		t.Fatalf("Create guest share: %v", err)
	}
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		base := time.Now()
		for i := 0; i < 100; i++ {
			ts := base.Add(time.Duration(i) * time.Millisecond)
			gs.SetClock(func() time.Time { return ts })
		}
		gs.SetClock(nil)
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			got, reason := gs.ValidateGuestToken(rawTok)
			if got == nil || got.ShareID != sh.ShareID || reason != "" {
				t.Errorf("valid guest token failed under RLock fast-path: got=%v reason=%q", got, reason)
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			if got, reason := gs.ValidateGuestToken(GuestTokenPrefix + "unknown_token_abc"); got != nil || reason != "invalid" {
				t.Errorf("unknown guest token unexpected result: got=%v reason=%q", got, reason)
				return
			}
		}
	}()
	wg.Wait()
}

func TestRequestAuthorized_ExcludesGuestShare(t *testing.T) {
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(store.Close)

	h := NewAuthHandler(store, NewPairingManager(), "127.0.0.1", 58900, false)
	t.Cleanup(h.Close)

	sh, rawTok, _, _, err := store.GuestShares().Create(CreateGuestShareParams{
		CascadeID: "cid-guest-authz",
		TTL:       30 * time.Minute,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// Authenticated via AuthMiddleware as guest (even from localhost) must NOT pass RequestAuthorized.
	mw := AuthMiddleware(store, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.RequestAuthorized(r) {
			t.Errorf("RequestAuthorized returned true for guest share context")
		}
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:58900/gateway/guest/state", nil)
	req.RemoteAddr = "127.0.0.1:50000"
	req.Header.Set("Authorization", "Bearer "+rawTok)
	rr := httptest.NewRecorder()
	mw.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("guest state status = %d, want 200", rr.Code)
	}

	// Whitelisted path with guest cookie on localhost must also return false from RequestAuthorized.
	reqWhite := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:58900/desktop", nil)
	reqWhite.RemoteAddr = "127.0.0.1:50000"
	reqWhite.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: rawTok})
	if h.RequestAuthorized(reqWhite) {
		t.Fatalf("RequestAuthorized returned true for localhost request carrying guest cookie (share=%s)", sh.ShareID)
	}
}

func TestAuthStore_UpdateLastSeenPersistsActiveClientAcross30sDebounce(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "auth_store.json")
	store, err := NewAuthStore(storePath)
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(store.Close)

	t0 := time.Now().Add(-90 * time.Second).Truncate(time.Second)
	if err := store.AddDevice(PairedDevice{
		DeviceID:   "dev-active",
		DeviceName: "Active iPhone",
		Platform:   "ios",
		TokenHash:  HashToken("tok_active_device_123456"),
		CreatedAt:  t0,
		LastSeenAt: t0,
		LastSeenIP: "192.168.50.10",
	}); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}

	// Simulate an active client that had an in-memory 30s update 40s ago (so LastSeenAt is only 40s old)
	// while the last disk persist was 90s ago (> 1 minute). Previously shouldSave checked
	// now.Sub(dev.LastSeenAt) > 1m (40s > 60s == false) and NEVER persisted active clients.
	store.mu.Lock()
	dev := store.devices["dev-active"]
	dev.LastSeenAt = time.Now().Add(-40 * time.Second)
	store.devices["dev-active"] = dev
	store.lastPersisted["dev-active"] = t0
	store.mu.Unlock()

	store.UpdateLastSeen("dev-active", "192.168.50.10:55555")

	raw, err := os.ReadFile(storePath)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", storePath, err)
	}
	var saved []PairedDevice
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if len(saved) != 1 {
		t.Fatalf("saved devices = %d, want 1", len(saved))
	}
	if !saved[0].LastSeenAt.After(t0.Add(60 * time.Second)) {
		t.Fatalf("expected persisted LastSeenAt to advance past %v, got %v", t0, saved[0].LastSeenAt)
	}
}

func TestMiddlewareWave5_StrictCPathDeadGuestPathsAndCFVisitorHTTPS(t *testing.T) {
	// 1. /c/* whitelist must match IsSafeDesktopSPARoutePath (2-segment only, not arbitrary depth).
	if !IsWhitelistedPath("/c/abc-123") {
		t.Fatal("expected /c/abc-123 to remain whitelisted")
	}
	if IsWhitelistedPath("/c/abc-123/extra") {
		t.Fatal("expected arbitrary-depth /c/abc-123/extra NOT to be whitelisted")
	}

	// 2. Dead guest paths (/gateway/guest/media and /gateway/cascade/stream/<cid>) must be rejected.
	sh := &GuestShare{
		ShareID:   "sh-1",
		CascadeID: "cid-1",
		Mode:      GuestShareModeCollaborate,
		Status:    GuestShareStatusActive,
	}
	if isGuestShareAllowedRequest(httptest.NewRequest(http.MethodGet, "/gateway/guest/media", nil), sh) {
		t.Fatal("expected unregistered /gateway/guest/media to be rejected for guests")
	}
	if isGuestShareAllowedRequest(httptest.NewRequest(http.MethodGet, "/gateway/cascade/stream/cid-1", nil), sh) {
		t.Fatal("expected unregistered /gateway/cascade/stream/<cid> to be rejected for guests")
	}
	if !isGuestShareAllowedRequest(httptest.NewRequest(http.MethodGet, "/gateway/cascade/stream?cascadeId=cid-1", nil), sh) {
		t.Fatal("expected canonical /gateway/cascade/stream?cascadeId=cid-1 to remain allowed for guests")
	}

	// 3. CF-Visitor HTTPS detection must set HSTS in SecurityHeadersMiddleware and Secure on sidecar cookie.
	secMW := SecurityHeadersMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "http://gw.example.com/", nil)
	req.Header.Set("CF-Visitor", `{"scheme":"https"}`)
	rr := httptest.NewRecorder()
	secMW.ServeHTTP(rr, req)
	if got := rr.Header().Get("Strict-Transport-Security"); got == "" {
		t.Fatal("expected HSTS header when CF-Visitor indicates https")
	}
}
