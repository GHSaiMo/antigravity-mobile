package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/testutil"
)

func TestAdminToken_BearerOnlyAndRelayRejected(t *testing.T) {
	testutil.TempHome(t)
	const adminTok = "admin-secret-wave9-token-0123456789abcdef"
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", adminTok)

	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth_store.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(store.Close)

	pm := NewPairingManager()
	h := NewAuthHandler(store, pm, "127.0.0.1", 58900, false)
	t.Cleanup(h.Close)
	h.SetAuthPolicy(AuthPolicy{TunnelEnabled: true, ListenLoopback: true})

	mw := AuthMiddlewareWithPolicy(store, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		dev, _ := r.Context().Value(DeviceContextKey).(*PairedDevice)
		if dev == nil {
			http.Error(w, "no device", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(dev.DeviceID))
	}), AuthPolicy{TunnelEnabled: true, ListenLoopback: true})

	// 1. Direct Authorization: Bearer <admin_token> succeeds on AuthMiddleware.
	reqDirect := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
	reqDirect.RemoteAddr = "198.51.100.10:50000"
	reqDirect.Header.Set("Authorization", "Bearer "+adminTok)
	rrDirect := httptest.NewRecorder()
	mw.ServeHTTP(rrDirect, reqDirect)
	if rrDirect.Code != http.StatusOK || rrDirect.Body.String() != "admin-local" {
		t.Fatalf("direct Bearer admin_token: status=%d body=%q, want 200 admin-local", rrDirect.Code, rrDirect.Body.String())
	}

	// 2. AuthMiddleware MUST reject admin_token via Cookie, WS query, raw-file query, Relay transport, and E2EE.
	mwRejectCases := []struct {
		name string
		req  func() *http.Request
	}{
		{
			name: "cookie_agy_dt",
			req: func() *http.Request {
				r := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
				r.RemoteAddr = "198.51.100.10:50000"
				r.Host = "127.0.0.1:58900"
				r.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: adminTok})
				return r
			},
		},
		{
			name: "ws_query_token",
			req: func() *http.Request {
				r := httptest.NewRequest(http.MethodGet, "/gateway/events?token="+adminTok, nil)
				r.RemoteAddr = "198.51.100.10:50000"
				r.Header.Set("Upgrade", "websocket")
				r.Header.Set("Connection", "Upgrade")
				return r
			},
		},
		{
			name: "ws_query_auth_token",
			req: func() *http.Request {
				r := httptest.NewRequest(http.MethodGet, "/gateway/events?auth_token="+adminTok, nil)
				r.RemoteAddr = "198.51.100.10:50000"
				r.Header.Set("Upgrade", "websocket")
				r.Header.Set("Connection", "Upgrade")
				return r
			},
		},
		{
			name: "raw_file_query_token",
			req: func() *http.Request {
				r := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?path=/tmp/a&token="+adminTok, nil)
				r.RemoteAddr = "198.51.100.10:50000"
				return r
			},
		},
		{
			name: "relay_transport_bearer_without_e2ee_device",
			req: func() *http.Request {
				r := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
				r.RemoteAddr = "127.0.0.1:50000"
				r.Header.Set("Authorization", "Bearer "+adminTok)
				return r.WithContext(e2ee.WithRelayTransport(r.Context()))
			},
		},
		{
			name: "e2ee_decrypted_bearer",
			req: func() *http.Request {
				r := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
				r.RemoteAddr = "127.0.0.1:50000"
				r.Header.Set("Authorization", "Bearer "+adminTok)
				return r.WithContext(e2ee.WithE2EEDecrypted(r.Context(), "dev-a"))
			},
		},
	}
	for _, tc := range mwRejectCases {
		t.Run("middleware_"+tc.name, func(t *testing.T) {
			rr := httptest.NewRecorder()
			mw.ServeHTTP(rr, tc.req())
			if rr.Code != http.StatusUnauthorized {
				t.Fatalf("%s: status=%d body=%s, want 401", tc.name, rr.Code, rr.Body.String())
			}
		})
	}

	// 3. HandleWSTicket: direct Bearer admin_token issues admin-local ticket; Cookie and Relay transport rejected.
	reqTicketOK := httptest.NewRequest(http.MethodPost, "/api/v1/auth/ws-ticket", nil)
	reqTicketOK.RemoteAddr = "198.51.100.10:50000"
	reqTicketOK.Header.Set("Authorization", "Bearer "+adminTok)
	rrTicketOK := httptest.NewRecorder()
	h.HandleWSTicket(rrTicketOK, reqTicketOK)
	if rrTicketOK.Code != http.StatusOK {
		t.Fatalf("HandleWSTicket direct Bearer admin_token: status=%d body=%s, want 200", rrTicketOK.Code, rrTicketOK.Body.String())
	}
	var ticketResp struct {
		Ticket string `json:"ticket"`
	}
	if err := json.Unmarshal(rrTicketOK.Body.Bytes(), &ticketResp); err != nil || ticketResp.Ticket == "" {
		t.Fatalf("HandleWSTicket unexpected body: %s", rrTicketOK.Body.String())
	}
	if owner, ok := store.PeekWSTicketDevice(ticketResp.Ticket); !ok || owner != "admin-local" {
		t.Fatalf("ticket owner=%q ok=%v, want admin-local", owner, ok)
	}

	reqTicketCookie := httptest.NewRequest(http.MethodPost, "/api/v1/auth/ws-ticket", nil)
	reqTicketCookie.RemoteAddr = "198.51.100.10:50000"
	reqTicketCookie.Host = "127.0.0.1:58900"
	reqTicketCookie.Header.Set("Origin", "http://127.0.0.1:58900")
	reqTicketCookie.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: adminTok})
	rrTicketCookie := httptest.NewRecorder()
	h.HandleWSTicket(rrTicketCookie, reqTicketCookie)
	if rrTicketCookie.Code != http.StatusUnauthorized {
		t.Fatalf("HandleWSTicket cookie admin_token: status=%d body=%s, want 401", rrTicketCookie.Code, rrTicketCookie.Body.String())
	}

	reqTicketRelay := httptest.NewRequest(http.MethodPost, "/api/v1/auth/ws-ticket", nil)
	reqTicketRelay.RemoteAddr = "127.0.0.1:50000"
	reqTicketRelay.Header.Set("Authorization", "Bearer "+adminTok)
	reqTicketRelay = reqTicketRelay.WithContext(e2ee.WithRelayTransport(reqTicketRelay.Context()))
	rrTicketRelay := httptest.NewRecorder()
	h.HandleWSTicket(rrTicketRelay, reqTicketRelay)
	if rrTicketRelay.Code != http.StatusUnauthorized {
		t.Fatalf("HandleWSTicket relay admin_token: status=%d body=%s, want 401", rrTicketRelay.Code, rrTicketRelay.Body.String())
	}

	// 4. RequestAuthorized (hasValidToken): direct Bearer accepted; Cookie, Query, Relay rejected.
	reqAuthDirect := httptest.NewRequest(http.MethodGet, "/desktop", nil)
	reqAuthDirect.RemoteAddr = "198.51.100.10:50000"
	reqAuthDirect.Header.Set("Authorization", "Bearer "+adminTok)
	if !h.RequestAuthorized(reqAuthDirect) {
		t.Fatal("RequestAuthorized should accept direct Bearer admin_token")
	}

	reqAuthCookie := httptest.NewRequest(http.MethodGet, "/desktop", nil)
	reqAuthCookie.RemoteAddr = "198.51.100.10:50000"
	reqAuthCookie.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: adminTok})
	if h.RequestAuthorized(reqAuthCookie) {
		t.Fatal("RequestAuthorized must reject admin_token via agy_dt cookie")
	}

	reqAuthQuery := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?path=/tmp/a&token="+adminTok, nil)
	reqAuthQuery.RemoteAddr = "198.51.100.10:50000"
	if h.RequestAuthorized(reqAuthQuery) {
		t.Fatal("RequestAuthorized must reject admin_token via URL query string")
	}

	reqAuthRelay := httptest.NewRequest(http.MethodGet, "/desktop", nil)
	reqAuthRelay.RemoteAddr = "127.0.0.1:50000"
	reqAuthRelay.Header.Set("Authorization", "Bearer "+adminTok)
	reqAuthRelay = reqAuthRelay.WithContext(e2ee.WithRelayTransport(reqAuthRelay.Context()))
	if h.RequestAuthorized(reqAuthRelay) {
		t.Fatal("RequestAuthorized must reject admin_token over Relay transport")
	}
}

func TestGuestShareStore_RegisterCallbacksMultiListener(t *testing.T) {
	st := NewGuestShareStore()
	t.Cleanup(st.Close)

	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	st.SetClock(func() time.Time { return now })

	var desktopExp, desktopRev, desktopUpd atomic.Int32
	var cliExp, cliRev, cliUpd atomic.Int32

	st.RegisterCallbacks(
		"proxy:desktop",
		func(*GuestShare) { desktopExp.Add(1) },
		func(*GuestShare) { desktopRev.Add(1) },
		func(*GuestShare) { desktopUpd.Add(1) },
	)
	st.RegisterCallbacks(
		"proxy:cli",
		func(*GuestShare) { cliExp.Add(1) },
		func(*GuestShare) { cliRev.Add(1) },
		func(*GuestShare) { cliUpd.Add(1) },
	)
	// Re-registering same ownerKey replaces in place without duplicating callbacks.
	st.RegisterCallbacks(
		"proxy:cli",
		func(*GuestShare) { cliExp.Add(1) },
		func(*GuestShare) { cliRev.Add(1) },
		func(*GuestShare) { cliUpd.Add(1) },
	)

	sh, _, _, _, err := st.Create(CreateGuestShareParams{
		CascadeID:                "cas-dual-1",
		FromStepIndex:            0,
		TTL:                      30 * time.Minute,
		OriginalPermissionPreset: "auto",
		OwnerUpstream:            "desktop",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if sh.OwnerUpstream != "desktop" {
		t.Fatalf("OwnerUpstream = %q, want desktop", sh.OwnerUpstream)
	}
	if desktopUpd.Load() != 1 || cliUpd.Load() != 1 {
		t.Fatalf("onUpdated counts: desktop=%d cli=%d, want 1 and 1", desktopUpd.Load(), cliUpd.Load())
	}

	// Expire share: BOTH listeners must fire once.
	now = now.Add(31 * time.Minute)
	st.Sweep(now)
	if desktopExp.Load() != 1 || cliExp.Load() != 1 {
		t.Fatalf("onExpired counts: desktop=%d cli=%d, want 1 and 1", desktopExp.Load(), cliExp.Load())
	}

	// Revoke share: BOTH listeners must fire once.
	if _, ok := st.Revoke(sh.ShareID); !ok {
		t.Fatal("Revoke returned false")
	}
	if desktopRev.Load() != 1 || cliRev.Load() != 1 {
		t.Fatalf("onRevoked counts: desktop=%d cli=%d, want 1 and 1", desktopRev.Load(), cliRev.Load())
	}
}
