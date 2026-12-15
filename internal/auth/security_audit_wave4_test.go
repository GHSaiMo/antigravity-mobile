package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/e2ee"
)

func TestQueryAuthAndWSTicket_RejectsSpoofedUpgradeHeaderAndMutatingMethods(t *testing.T) {
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(store.Close)

	tok := "tok_ws_query_guard_1234567890"
	if err := store.AddDevice(PairedDevice{
		DeviceID:   "dev-q1",
		DeviceName: "Phone",
		Platform:   "ios",
		TokenHash:  HashToken(tok),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}

	mw := AuthMiddleware(store, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	rejectedCases := []struct {
		name    string
		method  string
		path    string
		upgrade bool
	}{
		{"spoofed_upgrade_non_ws_get", http.MethodGet, "/api/v1/cockpit/quotas", true},
		{"spoofed_upgrade_non_ws_post", http.MethodPost, "/api/v1/cockpit/switch", true},
		{"spoofed_upgrade_ws_path_post", http.MethodPost, "/gateway/events", true},
		{"spoofed_upgrade_ws_path_delete", http.MethodDelete, "/gateway/cascade/stream", true},
		{"spoofed_upgrade_raw_file_post", http.MethodPost, "/api/v1/files/raw", true},
		{"spoofed_upgrade_zip_entry_delete", http.MethodDelete, "/api/v1/files/zip-entry", true},
		{"sidecar_ui_post_ticket_disallowed", http.MethodPost, "/gateway/sidecar-ui/demo/api", false},
		{"sidecar_ui_post_with_upgrade_disallowed", http.MethodPost, "/gateway/sidecar-ui/demo/api", true},
		{"spoofed_upgrade_dotdot_traversal", http.MethodGet, "/api/v1/files/raw/../gateway/status", true},
		{"spoofed_upgrade_double_slash", http.MethodGet, "//gateway/events", true},
		{"cascade_stream_prefix_confusion", http.MethodGet, "/gateway/cascade/stream-evil", false},
		{"raw_file_prefix_confusion", http.MethodGet, "/api/v1/files/raw-evil", false},
	}

	for _, tc := range rejectedCases {
		t.Run(tc.name+"_ticket", func(t *testing.T) {
			ticket, err := store.IssueWSTicket("dev-q1")
			if err != nil {
				t.Fatalf("IssueWSTicket: %v", err)
			}
			req := httptest.NewRequest(tc.method, "http://example.test"+tc.path+"?ticket="+ticket, nil)
			req.RemoteAddr = "203.0.113.10:55555"
			if tc.upgrade {
				req.Header.Set("Upgrade", "websocket")
			}
			rr := httptest.NewRecorder()
			mw.ServeHTTP(rr, req)
			if rr.Code != http.StatusUnauthorized {
				t.Fatalf("%s (?ticket=): status = %d, want 401", tc.name, rr.Code)
			}
			// Ticket must NOT have been consumed when rejected on a disallowed route/method.
			if owner, ok := store.PeekWSTicketDevice(ticket); !ok || owner != "dev-q1" {
				t.Fatalf("%s: rejected ?ticket= was unexpectedly consumed (ok=%v owner=%q)", tc.name, ok, owner)
			}
		})

		t.Run(tc.name+"_query_token", func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "http://example.test"+tc.path+"?auth_token="+tok, nil)
			req.RemoteAddr = "203.0.113.10:55555"
			if tc.upgrade {
				req.Header.Set("Upgrade", "websocket")
			}
			rr := httptest.NewRecorder()
			mw.ServeHTTP(rr, req)
			if rr.Code != http.StatusUnauthorized {
				t.Fatalf("%s (?auth_token=): status = %d, want 401", tc.name, rr.Code)
			}
		})
	}

	// Genuine canonical routes with valid methods succeed.
	allowedCases := []struct {
		name    string
		method  string
		path    string
		upgrade bool
	}{
		{"ws_events_get", http.MethodGet, "/gateway/events", true},
		{"ws_cascade_stream_get", http.MethodGet, "/gateway/cascade/stream", false},
		{"ws_sidecar_get_upgrade", http.MethodGet, "/gateway/sidecar-ui/demo/ws", true},
		{"raw_file_get", http.MethodGet, "/api/v1/files/raw", false},
		{"zip_entry_head", http.MethodHead, "/api/v1/files/zip-entry", false},
		{"sidecar_html_get", http.MethodGet, "/gateway/sidecar-ui/demo/index.html", false},
	}
	for _, tc := range allowedCases {
		t.Run("allowed_"+tc.name, func(t *testing.T) {
			ticket, err := store.IssueWSTicket("dev-q1")
			if err != nil {
				t.Fatalf("IssueWSTicket: %v", err)
			}
			req := httptest.NewRequest(tc.method, "http://example.test"+tc.path+"?ticket="+ticket, nil)
			req.RemoteAddr = "203.0.113.10:55555"
			if tc.upgrade {
				req.Header.Set("Upgrade", "websocket")
			}
			rr := httptest.NewRecorder()
			mw.ServeHTTP(rr, req)
			if rr.Code != http.StatusOK {
				t.Fatalf("allowed %s: status = %d, want 200", tc.name, rr.Code)
			}
		})
	}

	// Cookie CSWSH Origin check must still trigger broadly whenever Upgrade: websocket is sent.
	reqCrossOriginCookieWS := httptest.NewRequest(http.MethodGet, "http://example.test/api/v1/cockpit/quotas", nil)
	reqCrossOriginCookieWS.RemoteAddr = "203.0.113.10:55555"
	reqCrossOriginCookieWS.Host = "example.test"
	reqCrossOriginCookieWS.Header.Set("Upgrade", "websocket")
	reqCrossOriginCookieWS.Header.Set("Origin", "https://evil.example")
	reqCrossOriginCookieWS.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: tok})
	rrCross := httptest.NewRecorder()
	mw.ServeHTTP(rrCross, reqCrossOriginCookieWS)
	if rrCross.Code != http.StatusForbidden {
		t.Fatalf("cross-origin cookie request with Upgrade: websocket status = %d, want 403", rrCross.Code)
	}
}

func TestAuthHandler_WhitelistedRoutesEnforceE2EEDeviceIdentity(t *testing.T) {
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(store.Close)

	const (
		adminTok = "admin_secret_wave4_0123456789abcdef"
		tokA     = "tok_wave4_dev_a_0123456789abcdef"
		tokB     = "tok_wave4_dev_b_0123456789abcdef"
	)
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", adminTok)

	for _, d := range []PairedDevice{
		{DeviceID: "dev-a", DeviceName: "Device A", Platform: "ios", TokenHash: HashToken(tokA), CreatedAt: time.Now()},
		{DeviceID: "dev-b", DeviceName: "Device B", Platform: "ios", TokenHash: HashToken(tokB), CreatedAt: time.Now()},
	} {
		if err := store.AddDevice(d); err != nil {
			t.Fatalf("AddDevice %s: %v", d.DeviceID, err)
		}
	}

	pm := NewPairingManager()
	h := NewAuthHandler(store, pm, "127.0.0.1", 58900, false)
	t.Cleanup(h.Close)
	h.SetAuthPolicy(AuthPolicy{ListenLoopback: true, TrustLAN: true})

	wrapE2EE := func(r *http.Request) *http.Request {
		ctx := e2ee.WithRelayTransport(r.Context())
		ctx = e2ee.WithE2EEDecrypted(ctx, "dev-a")
		return r.WithContext(ctx)
	}

	// 1. Direct non-E2EE Bearer admin_token still works on HandleDevices (no regression).
	reqAdminDirect := httptest.NewRequest(http.MethodGet, "/api/v1/devices", nil)
	reqAdminDirect.RemoteAddr = "127.0.0.1:54321"
	reqAdminDirect.Header.Set("Authorization", "Bearer "+adminTok)
	rrAdminDirect := httptest.NewRecorder()
	h.HandleDevices(rrAdminDirect, reqAdminDirect)
	if rrAdminDirect.Code != http.StatusOK {
		t.Fatalf("direct admin GET /api/v1/devices status = %d, want 200", rrAdminDirect.Code)
	}

	// 2. Smuggled admin_token over E2EE or Relay transport rejected on HandleDevices & HandleNewPairingSession.
	for _, tc := range []struct {
		name string
		wrap func(*http.Request) *http.Request
	}{
		{"e2ee_decrypted", wrapE2EE},
		{"relay_transport", func(r *http.Request) *http.Request { return r.WithContext(e2ee.WithRelayTransport(r.Context())) }},
	} {
		reqDev := tc.wrap(httptest.NewRequest(http.MethodGet, "/api/v1/devices", nil))
		reqDev.RemoteAddr = "127.0.0.1:54321"
		reqDev.Header.Set("Authorization", "Bearer "+adminTok)
		rrDev := httptest.NewRecorder()
		h.HandleDevices(rrDev, reqDev)
		if rrDev.Code != http.StatusUnauthorized {
			t.Fatalf("%s admin GET /api/v1/devices status = %d, want 401", tc.name, rrDev.Code)
		}

		reqSess := tc.wrap(httptest.NewRequest(http.MethodPost, "/api/v1/auth/session", nil))
		reqSess.RemoteAddr = "127.0.0.1:54321"
		reqSess.Header.Set("Authorization", "Bearer "+adminTok)
		rrSess := httptest.NewRecorder()
		h.HandleNewPairingSession(rrSess, reqSess)
		if rrSess.Code != http.StatusUnauthorized {
			t.Fatalf("%s admin POST /api/v1/auth/session status = %d, want 401", tc.name, rrSess.Code)
		}
	}

	// 3. HandleWSTicket under E2EE("dev-a"): rejects implicit localhost, admin_token, and dev-b; allows dev-a.
	for _, tc := range []struct {
		name       string
		authHeader string
	}{
		{"implicit_localhost", ""},
		{"smuggled_admin_token", "Bearer " + adminTok},
		{"cross_device_dev_b", "Bearer " + tokB},
	} {
		req := wrapE2EE(httptest.NewRequest(http.MethodPost, "/api/v1/auth/ws-ticket", nil))
		req.Host = "127.0.0.1:58900"
		req.RemoteAddr = "127.0.0.1:54321"
		if tc.authHeader != "" {
			req.Header.Set("Authorization", tc.authHeader)
		}
		rr := httptest.NewRecorder()
		h.HandleWSTicket(rr, req)
		if rr.Code != http.StatusUnauthorized && rr.Code != http.StatusForbidden {
			t.Fatalf("HandleWSTicket E2EE %s: status = %d body=%s, want 401/403", tc.name, rr.Code, rr.Body.String())
		}
	}

	reqOwnTicket := wrapE2EE(httptest.NewRequest(http.MethodPost, "/api/v1/auth/ws-ticket", nil))
	reqOwnTicket.Host = "127.0.0.1:58900"
	reqOwnTicket.RemoteAddr = "127.0.0.1:54321"
	reqOwnTicket.Header.Set("Authorization", "Bearer "+tokA)
	rrOwnTicket := httptest.NewRecorder()
	h.HandleWSTicket(rrOwnTicket, reqOwnTicket)
	if rrOwnTicket.Code != http.StatusOK {
		t.Fatalf("HandleWSTicket E2EE own dev-a token: status = %d body=%s, want 200", rrOwnTicket.Code, rrOwnTicket.Body.String())
	}
	var ticketResp struct {
		Ticket string `json:"ticket"`
	}
	if err := json.Unmarshal(rrOwnTicket.Body.Bytes(), &ticketResp); err != nil || ticketResp.Ticket == "" {
		t.Fatalf("invalid ticket response: %s", rrOwnTicket.Body.String())
	}
	if owner, ok := store.PeekWSTicketDevice(ticketResp.Ticket); !ok || owner != "dev-a" {
		t.Fatalf("issued WS ticket owner = %q (ok=%v), want dev-a", owner, ok)
	}

	// 4. RequestAuthorized / isAuthenticated under E2EE("dev-a"): reject implicit localhost, admin_token, dev-b; accept dev-a.
	reqImplicit := wrapE2EE(httptest.NewRequest(http.MethodGet, "/desktop", nil))
	reqImplicit.Host = "127.0.0.1:58900"
	reqImplicit.RemoteAddr = "127.0.0.1:54321"
	if h.RequestAuthorized(reqImplicit) {
		t.Fatal("RequestAuthorized must reject implicit localhost trust inside E2EE envelope")
	}

	reqAdminAuth := wrapE2EE(httptest.NewRequest(http.MethodGet, "/desktop", nil))
	reqAdminAuth.RemoteAddr = "127.0.0.1:54321"
	reqAdminAuth.Header.Set("Authorization", "Bearer "+adminTok)
	if h.RequestAuthorized(reqAdminAuth) || h.isAuthenticated(reqAdminAuth) {
		t.Fatal("RequestAuthorized/isAuthenticated must reject smuggled admin_token inside E2EE envelope")
	}

	reqOtherDev := wrapE2EE(httptest.NewRequest(http.MethodGet, "/desktop", nil))
	reqOtherDev.RemoteAddr = "127.0.0.1:54321"
	reqOtherDev.Header.Set("Authorization", "Bearer "+tokB)
	if h.RequestAuthorized(reqOtherDev) || h.isAuthenticated(reqOtherDev) {
		t.Fatal("RequestAuthorized/isAuthenticated must reject cross-device token inside E2EE envelope")
	}

	reqOwnDev := wrapE2EE(httptest.NewRequest(http.MethodGet, "/desktop", nil))
	reqOwnDev.RemoteAddr = "127.0.0.1:54321"
	reqOwnDev.Header.Set("Authorization", "Bearer "+tokA)
	if !h.RequestAuthorized(reqOwnDev) || !h.isAuthenticated(reqOwnDev) {
		t.Fatal("RequestAuthorized/isAuthenticated must accept matching E2EE device token")
	}

	// 5. HandleLogout & HandleUnpair under E2EE("dev-a") reject admin_token and dev-b without removing dev-b.
	for _, tc := range []struct {
		name     string
		handler  http.HandlerFunc
		path     string
		body     string
		token    string
		asCookie bool
	}{
		{"logout_admin", h.HandleLogout, "/api/v1/auth/logout", "", adminTok, false},
		{"logout_dev_b", h.HandleLogout, "/api/v1/auth/logout", "", tokB, false},
		{"unpair_admin_bearer", h.HandleUnpair, "/api/v1/auth/unpair", `{"device_id":"dev-b"}`, adminTok, false},
		{"unpair_admin_cookie", h.HandleUnpair, "/api/v1/auth/unpair", "", adminTok, true},
		{"unpair_dev_b", h.HandleUnpair, "/api/v1/auth/unpair", `{"device_id":"dev-b"}`, tokB, false},
	} {
		req := wrapE2EE(httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body)))
		req.Host = "127.0.0.1:58900"
		req.RemoteAddr = "127.0.0.1:54321"
		if tc.asCookie {
			req.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: tc.token})
			req.Header.Set("Origin", "http://127.0.0.1:58900")
		} else {
			req.Header.Set("Authorization", "Bearer "+tc.token)
		}
		rr := httptest.NewRecorder()
		tc.handler(rr, req)
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("%s: status = %d body=%s, want 401", tc.name, rr.Code, rr.Body.String())
		}
	}
	if devB, ok := store.ValidateToken(tokB); !ok || devB == nil {
		t.Fatal("dev-b must remain paired after rejected cross-device E2EE logout/unpair attempts")
	}
}
