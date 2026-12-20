package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/web"
)

func TestGatewayCockpitMutations_RejectUnpairedTrustLANAllowPairedAndLocalhost(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	authStore, err := auth.NewAuthStore(filepath.Join(t.TempDir(), "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(authStore.Close)

	const pairedTok = "tok_paired_lan_cockpit_0123456789"
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   "dev-lan-paired",
		DeviceName: "Paired iPhone",
		Platform:   "ios",
		TokenHash:  auth.HashToken(pairedTok),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}

	authHandler := auth.NewAuthHandler(authStore, auth.NewPairingManager(), "0.0.0.0", 58900, false)
	t.Cleanup(authHandler.Close)

	insp := inspector.NewInspector(10 * time.Second)
	p := proxy.NewProxy(insp)
	router := buildRouterWithOptions(authStore, authHandler, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{TrustLAN: true}, routerOptions{})

	routes := []struct {
		path string
		body string
	}{
		{"/api/v1/cockpit/switch", `{}`},
		{"/api/v1/cockpit/claim-banked-reset", `{}`},
		{"/api/v1/cockpit/auto-switch", `{invalid`},
	}

	for _, rt := range routes {
		// 1. Unpaired LAN client under TrustLAN MUST be rejected with 403 PAIRING_REQUIRED.
		reqLAN := httptest.NewRequest(http.MethodPost, "http://192.168.50.10:58900"+rt.path, strings.NewReader(rt.body))
		reqLAN.RemoteAddr = "192.168.50.88:55555"
		rrLAN := httptest.NewRecorder()
		router.ServeHTTP(rrLAN, reqLAN)
		if rrLAN.Code != http.StatusForbidden {
			t.Fatalf("unpaired TrustLAN %s: status = %d body=%s, want 403", rt.path, rrLAN.Code, rrLAN.Body.String())
		}
		if !strings.Contains(rrLAN.Body.String(), "PAIRING_REQUIRED") {
			t.Fatalf("unpaired TrustLAN %s: body = %s, want PAIRING_REQUIRED", rt.path, rrLAN.Body.String())
		}

		// 2. Paired LAN client carrying valid Bearer token passes the unpaired-LAN guard (hits 400 validation).
		reqPaired := httptest.NewRequest(http.MethodPost, "http://192.168.50.10:58900"+rt.path, strings.NewReader(rt.body))
		reqPaired.RemoteAddr = "192.168.50.88:55555"
		reqPaired.Header.Set("Authorization", "Bearer "+pairedTok)
		rrPaired := httptest.NewRecorder()
		router.ServeHTTP(rrPaired, reqPaired)
		if rrPaired.Code != http.StatusBadRequest {
			t.Fatalf("paired TrustLAN %s: status = %d body=%s, want 400 (past 403 guard)", rt.path, rrPaired.Code, rrPaired.Body.String())
		}

		// 3. Genuine localhost admin passes the unpaired-LAN guard (hits 400 validation).
		reqLocal := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:58900"+rt.path, strings.NewReader(rt.body))
		reqLocal.RemoteAddr = "127.0.0.1:55555"
		rrLocal := httptest.NewRecorder()
		router.ServeHTTP(rrLocal, reqLocal)
		if rrLocal.Code != http.StatusBadRequest {
			t.Fatalf("localhost %s: status = %d body=%s, want 400 (past 403 guard)", rt.path, rrLocal.Code, rrLocal.Body.String())
		}
	}
}

func TestGatewayGuestShare_DoesNotLeakTopologyHeaders(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	authStore, err := auth.NewAuthStore(filepath.Join(t.TempDir(), "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(authStore.Close)

	const pairedTok = "tok_paired_topo_header_check_012345"
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   "dev-topo-1",
		DeviceName: "iPhone",
		Platform:   "ios",
		TokenHash:  auth.HashToken(pairedTok),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}

	_, guestTok, _, _, err := authStore.GuestShares().Create(auth.CreateGuestShareParams{
		CascadeID: "cid-topo-guest",
		TTL:       30 * time.Minute,
	})
	if err != nil {
		t.Fatalf("Create guest share: %v", err)
	}

	authHandler := auth.NewAuthHandler(authStore, auth.NewPairingManager(), "192.168.50.10", 58900, false)
	t.Cleanup(authHandler.Close)
	authHandler.SetCloudEndpoint("https://abcd1234.multigravity.app", "relay")

	insp := inspector.NewInspector(10 * time.Second)
	p := proxy.NewProxy(insp)
	router := buildRouterWithOptions(authStore, authHandler, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{}, routerOptions{})

	// 1. Guest request MUST NOT receive internal LAN or Cloud URL headers.
	reqGuest := httptest.NewRequest(http.MethodGet, "https://abcd1234.multigravity.app/gateway/guest/state", nil)
	reqGuest.RemoteAddr = "203.0.113.55:443"
	reqGuest.Header.Set("Authorization", "Bearer "+guestTok)
	rrGuest := httptest.NewRecorder()
	router.ServeHTTP(rrGuest, reqGuest)
	if rrGuest.Code != http.StatusOK {
		t.Fatalf("guest state status = %d body=%s, want 200", rrGuest.Code, rrGuest.Body.String())
	}
	if got := rrGuest.Header().Get("X-Antigravity-Lan-URL"); got != "" {
		t.Fatalf("guest response leaked X-Antigravity-Lan-URL=%q", got)
	}
	if got := rrGuest.Header().Get("X-Antigravity-Cloud-URL"); got != "" {
		t.Fatalf("guest response leaked X-Antigravity-Cloud-URL=%q", got)
	}

	// 2. Paired device still receives discovery headers.
	reqPaired := httptest.NewRequest(http.MethodGet, "https://abcd1234.multigravity.app/api/v1/version", nil)
	reqPaired.RemoteAddr = "203.0.113.55:443"
	reqPaired.Header.Set("Authorization", "Bearer "+pairedTok)
	rrPaired := httptest.NewRecorder()
	router.ServeHTTP(rrPaired, reqPaired)
	if got := rrPaired.Header().Get("X-Antigravity-Cloud-URL"); got != "https://abcd1234.multigravity.app" {
		t.Fatalf("paired response X-Antigravity-Cloud-URL = %q, want https://abcd1234.multigravity.app", got)
	}
	if wantLAN := authHandler.LANURL(); wantLAN != "" {
		if got := rrPaired.Header().Get("X-Antigravity-Lan-URL"); got != wantLAN {
			t.Fatalf("paired response X-Antigravity-Lan-URL = %q, want %q", got, wantLAN)
		}
	}
}

func TestGatewayDesktopRelayShell_E2EEV17AndViewModeCookieSecureAndCSPParity(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	authStore, err := auth.NewAuthStore(filepath.Join(t.TempDir(), "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(authStore.Close)
	authHandler := auth.NewAuthHandler(authStore, auth.NewPairingManager(), "0.0.0.0", 58900, false)
	t.Cleanup(authHandler.Close)
	insp := inspector.NewInspector(10 * time.Second)
	p := proxy.NewProxy(insp)
	router := buildRouterWithOptions(authStore, authHandler, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{}, routerOptions{})

	// 1. Desktop relay shell loads /js/e2ee.js?v=17 and sets DesktopWorkbenchCSP even for non-Mozilla desktop UA.
	req := httptest.NewRequest(http.MethodGet, "http://gw.example.com/?view=desktop", nil)
	req.RemoteAddr = "203.0.113.10:443"
	req.Header.Set("User-Agent", "CustomDesktopBrowser/1.0")
	req.Header.Set("CF-Visitor", `{"scheme":"https"}`)
	req = req.WithContext(e2ee.WithRelayTransport(req.Context()))
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("desktop relay shell status = %d, want 200", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), `<script src="/js/e2ee.js?v=17"></script>`) {
		t.Fatalf("desktop relay shell missing /js/e2ee.js?v=17")
	}
	if got := rr.Header().Get("Content-Security-Policy"); got != auth.DesktopWorkbenchCSP {
		t.Fatalf("desktop relay shell CSP = %q, want DesktopWorkbenchCSP", got)
	}
	var foundViewCookie bool
	for _, c := range rr.Result().Cookies() {
		if c.Name == "agy_view_mode" {
			foundViewCookie = true
			if !c.Secure {
				t.Fatalf("agy_view_mode cookie missing Secure flag under CF-Visitor https")
			}
		}
	}
	if !foundViewCookie {
		t.Fatal("expected agy_view_mode cookie to be set")
	}
}
