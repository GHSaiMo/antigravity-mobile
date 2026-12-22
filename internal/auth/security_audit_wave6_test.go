package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHandleWSTicket_GuestCookieNeverEscalatesToImplicitAdminTrust(t *testing.T) {
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(store.Close)

	h := NewAuthHandler(store, NewPairingManager(), "0.0.0.0", 58900, false)
	h.SetAuthPolicy(AuthPolicy{TrustLAN: true})
	t.Cleanup(h.Close)

	shActive, activeTok, _, _, err := store.GuestShares().Create(CreateGuestShareParams{
		CascadeID: "cid-wave6-active",
		TTL:       30 * time.Minute,
	})
	if err != nil {
		t.Fatalf("Create active share: %v", err)
	}

	shExpired, expiredTok, _, _, err := store.GuestShares().Create(CreateGuestShareParams{
		CascadeID: "cid-wave6-expired",
		TTL:       30 * time.Minute,
	})
	if err != nil {
		t.Fatalf("Create expired share: %v", err)
	}
	store.GuestShares().mu.Lock()
	store.GuestShares().sharesByID[shExpired.ShareID].ExpiresAt = time.Now().Add(-time.Minute)
	store.GuestShares().mu.Unlock()

	revokedTok := GuestTokenPrefix + "revoked_cookie_token_wave6_0001"

	for _, remoteAddr := range []string{"127.0.0.1:54321", "192.168.50.88:54321"} {
		t.Run("active_guest_cookie_"+remoteAddr, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:58900/api/v1/auth/ws-ticket", nil)
			req.RemoteAddr = remoteAddr
			req.Header.Set("Origin", "http://127.0.0.1:58900")
			req.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: activeTok})
			rr := httptest.NewRecorder()
			h.HandleWSTicket(rr, req)
			if rr.Code != http.StatusOK {
				t.Fatalf("status = %d body=%s, want 200", rr.Code, rr.Body.String())
			}
			var body struct {
				Ticket string `json:"ticket"`
			}
			if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if !strings.HasPrefix(body.Ticket, GuestWSTicketPrefix) {
				t.Fatalf("ticket = %q, want guest prefix %q (must NOT mint admin-local/lan ticket)", body.Ticket, GuestWSTicketPrefix)
			}
			devID, ok := store.PeekWSTicketDevice(body.Ticket)
			if !ok || devID != shActive.GuestDeviceID {
				t.Fatalf("PeekWSTicketDevice = (%q, %v), want (%q, true)", devID, ok, shActive.GuestDeviceID)
			}
		})

		t.Run("expired_guest_cookie_"+remoteAddr, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:58900/api/v1/auth/ws-ticket", nil)
			req.RemoteAddr = remoteAddr
			req.Header.Set("Origin", "http://127.0.0.1:58900")
			req.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: expiredTok})
			rr := httptest.NewRecorder()
			h.HandleWSTicket(rr, req)
			if rr.Code != http.StatusGone {
				t.Fatalf("expired guest cookie status = %d body=%s, want 410", rr.Code, rr.Body.String())
			}
		})

		t.Run("revoked_guest_cookie_"+remoteAddr, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:58900/api/v1/auth/ws-ticket", nil)
			req.RemoteAddr = remoteAddr
			req.Header.Set("Origin", "http://127.0.0.1:58900")
			req.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: revokedTok})
			rr := httptest.NewRecorder()
			h.HandleWSTicket(rr, req)
			if rr.Code != http.StatusUnauthorized {
				t.Fatalf("revoked guest cookie status = %d body=%s, want 401", rr.Code, rr.Body.String())
			}
		})

		t.Run("cross_origin_guest_cookie_"+remoteAddr, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:58900/api/v1/auth/ws-ticket", nil)
			req.RemoteAddr = remoteAddr
			req.Header.Set("Origin", "https://evil.example")
			req.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: activeTok})
			rr := httptest.NewRecorder()
			h.HandleWSTicket(rr, req)
			if rr.Code != http.StatusForbidden {
				t.Fatalf("cross-origin guest cookie status = %d body=%s, want 403", rr.Code, rr.Body.String())
			}
		})
	}
}

func TestSidecarAndDevPreviewCookies_RejectGuestMintAndEnforceServerSideScope(t *testing.T) {
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(store.Close)

	pairedDev := PairedDevice{
		DeviceID:   "dev-wave6-scope",
		DeviceName: "iPhone",
		Platform:   "ios",
		TokenHash:  HashToken("tok-wave6-scope-123456"),
	}
	if err := store.AddDevice(pairedDev); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}

	sh, _, _, _, err := store.GuestShares().Create(CreateGuestShareParams{
		CascadeID: "cid-wave6-preview",
		TTL:       30 * time.Minute,
	})
	if err != nil {
		t.Fatalf("Create guest share: %v", err)
	}

	mw := AuthMiddlewareWithPolicy(store, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), AuthPolicy{})

	// 1. Guest WS ticket on /gateway/sidecar-ui/ and /gateway/dev-preview/ MUST return 403
	// without minting any sidecar/dev-preview session cookie or populating SidecarSessionStore.
	for _, target := range []string{"/gateway/sidecar-ui/demo/", "/gateway/dev-preview/5173/"} {
		guestTicket, err := store.IssueWSTicket(sh.GuestDeviceID)
		if err != nil {
			t.Fatalf("IssueWSTicket(guest): %v", err)
		}
		req := httptest.NewRequest(http.MethodGet, target+"?ticket="+guestTicket, nil)
		req.RemoteAddr = "203.0.113.20:54321"
		rr := httptest.NewRecorder()
		mw.ServeHTTP(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Fatalf("%s with guest ticket: status = %d body=%s, want 403", target, rr.Code, rr.Body.String())
		}
		if cookies := rr.Result().Cookies(); len(cookies) != 0 {
			t.Fatalf("%s with guest ticket emitted Set-Cookie %+v on 403 response", target, cookies)
		}
	}
	store.sidecarSessions.mu.Lock()
	sessionCountAfterGuest := len(store.sidecarSessions.sessions)
	store.sidecarSessions.mu.Unlock()
	if sessionCountAfterGuest != 0 {
		t.Fatalf("SidecarSessionStore has %d sessions after rejected guest requests, want 0", sessionCountAfterGuest)
	}

	// 2. Paired device dev-preview token MUST NOT validate when replayed under agy_sidecar_st on /gateway/sidecar-ui/.
	tDev, err := store.IssueWSTicket(pairedDev.DeviceID)
	if err != nil {
		t.Fatalf("IssueWSTicket(dev-preview): %v", err)
	}
	reqDev := httptest.NewRequest(http.MethodGet, "/gateway/dev-preview/5173/?ticket="+tDev, nil)
	reqDev.RemoteAddr = "203.0.113.20:54321"
	rrDev := httptest.NewRecorder()
	mw.ServeHTTP(rrDev, reqDev)
	if rrDev.Code != http.StatusOK {
		t.Fatalf("dev-preview ticket status = %d, want 200", rrDev.Code)
	}
	var devPreviewTok string
	for _, c := range rrDev.Result().Cookies() {
		if c.Name == DevPreviewSessionCookieName {
			devPreviewTok = c.Value
		}
	}
	if devPreviewTok == "" {
		t.Fatalf("expected %s cookie from dev-preview ticket", DevPreviewSessionCookieName)
	}

	// Replay devPreviewTok under SidecarSessionCookieName on /gateway/sidecar-ui/ -> MUST fail closed (401).
	reqCrossSidecar := httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/demo/app.js", nil)
	reqCrossSidecar.RemoteAddr = "203.0.113.20:54321"
	reqCrossSidecar.AddCookie(&http.Cookie{Name: SidecarSessionCookieName, Value: devPreviewTok})
	rrCrossSidecar := httptest.NewRecorder()
	mw.ServeHTTP(rrCrossSidecar, reqCrossSidecar)
	if rrCrossSidecar.Code != http.StatusUnauthorized {
		t.Fatalf("dev-preview token replayed as %s on sidecar-ui: status = %d, want 401", SidecarSessionCookieName, rrCrossSidecar.Code)
	}

	// 3. Paired device sidecar-ui token MUST NOT validate when replayed under agy_devpreview_st on /gateway/dev-preview/.
	tSidecar, err := store.IssueWSTicket(pairedDev.DeviceID)
	if err != nil {
		t.Fatalf("IssueWSTicket(sidecar): %v", err)
	}
	reqSide := httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/demo/?ticket="+tSidecar, nil)
	reqSide.RemoteAddr = "203.0.113.20:54321"
	rrSide := httptest.NewRecorder()
	mw.ServeHTTP(rrSide, reqSide)
	if rrSide.Code != http.StatusOK {
		t.Fatalf("sidecar-ui ticket status = %d, want 200", rrSide.Code)
	}
	var sidecarTok string
	for _, c := range rrSide.Result().Cookies() {
		if c.Name == SidecarSessionCookieName {
			sidecarTok = c.Value
		}
	}
	if sidecarTok == "" {
		t.Fatalf("expected %s cookie from sidecar-ui ticket", SidecarSessionCookieName)
	}

	reqCrossDev := httptest.NewRequest(http.MethodGet, "/gateway/dev-preview/5173/index.html", nil)
	reqCrossDev.RemoteAddr = "203.0.113.20:54321"
	reqCrossDev.AddCookie(&http.Cookie{Name: DevPreviewSessionCookieName, Value: sidecarTok})
	rrCrossDev := httptest.NewRecorder()
	mw.ServeHTTP(rrCrossDev, reqCrossDev)
	if rrCrossDev.Code != http.StatusUnauthorized {
		t.Fatalf("sidecar token replayed as %s on dev-preview: status = %d, want 401", DevPreviewSessionCookieName, rrCrossDev.Code)
	}
}
