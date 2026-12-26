package auth

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestDevPreviewTicketAndScopedCookieAuth(t *testing.T) {
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(store.Close)
	rawToken := "tok-secret-1"
	dev := PairedDevice{
		DeviceID:   "dev-1",
		DeviceName: "iPhone",
		Platform:   "ios",
		TokenHash:  HashToken(rawToken),
	}
	if err := store.AddDevice(dev); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mw := AuthMiddlewareWithPolicy(store, next, AuthPolicy{})

	// 1. One-time ?ticket= works for GET /gateway/dev-preview/5173/ and mints scoped agy_devpreview_st cookie.
	t1, err := store.IssueWSTicket(dev.DeviceID)
	if err != nil {
		t.Fatalf("IssueWSTicket: %v", err)
	}
	req1 := httptest.NewRequest(http.MethodGet, "/gateway/dev-preview/5173/?ticket="+t1, nil)
	req1.RemoteAddr = "203.0.113.10:12345"
	rec1 := httptest.NewRecorder()
	mw.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("dev-preview ticket auth status=%d body=%s", rec1.Code, rec1.Body.String())
	}
	var devCookie *http.Cookie
	for _, c := range rec1.Result().Cookies() {
		if c.Name == DevPreviewSessionCookieName {
			devCookie = c
		}
	}
	if devCookie == nil || devCookie.Path != "/gateway/dev-preview/" || !devCookie.HttpOnly {
		t.Fatalf("expected HttpOnly %s cookie scoped to /gateway/dev-preview/, got %+v", DevPreviewSessionCookieName, devCookie)
	}

	// 2. Subsequent sub-resource request authenticates with agy_devpreview_st cookie.
	req2 := httptest.NewRequest(http.MethodGet, "/gateway/dev-preview/5173/src/main.tsx", nil)
	req2.RemoteAddr = "203.0.113.10:12345"
	req2.AddCookie(devCookie)
	rec2 := httptest.NewRecorder()
	mw.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("dev-preview cookie auth status=%d body=%s", rec2.Code, rec2.Body.String())
	}

	// 3. Control API /gateway/dev-preview/ports MUST reject both ?ticket= and agy_devpreview_st cookie!
	t2, err := store.IssueWSTicket(dev.DeviceID)
	if err != nil {
		t.Fatalf("IssueWSTicket: %v", err)
	}
	req3 := httptest.NewRequest(http.MethodGet, "/gateway/dev-preview/ports?ticket="+t2, nil)
	req3.RemoteAddr = "203.0.113.10:12345"
	rec3 := httptest.NewRecorder()
	mw.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusUnauthorized {
		t.Fatalf("/gateway/dev-preview/ports with ?ticket= status=%d, want 401", rec3.Code)
	}

	req4 := httptest.NewRequest(http.MethodGet, "/gateway/dev-preview/ports", nil)
	req4.RemoteAddr = "203.0.113.10:12345"
	req4.AddCookie(devCookie)
	rec4 := httptest.NewRecorder()
	mw.ServeHTTP(rec4, req4)
	if rec4.Code != http.StatusUnauthorized {
		t.Fatalf("/gateway/dev-preview/ports with agy_devpreview_st status=%d, want 401", rec4.Code)
	}

	// 4. agy_devpreview_st cookie MUST NOT grant access to /gateway/sidecar-ui/
	req5 := httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/demo/", nil)
	req5.RemoteAddr = "203.0.113.10:12345"
	req5.AddCookie(devCookie)
	rec5 := httptest.NewRecorder()
	mw.ServeHTTP(rec5, req5)
	if rec5.Code != http.StatusUnauthorized {
		t.Fatalf("/gateway/sidecar-ui/ with agy_devpreview_st status=%d, want 401", rec5.Code)
	}

	// 5. Bearer token works cleanly on /gateway/dev-preview/ports
	req6 := httptest.NewRequest(http.MethodGet, "/gateway/dev-preview/ports", nil)
	req6.RemoteAddr = "203.0.113.10:12345"
	req6.Header.Set("Authorization", "Bearer "+rawToken)
	rec6 := httptest.NewRecorder()
	mw.ServeHTTP(rec6, req6)
	if rec6.Code != http.StatusOK {
		t.Fatalf("/gateway/dev-preview/ports with Bearer status=%d body=%s", rec6.Code, strings.TrimSpace(rec6.Body.String()))
	}

	// 6. TokenSourceFromContext distinguishes Bearer auth vs query-token auth for safe ?token= handling.
	var gotSource TokenSource
	sourceMW := AuthMiddlewareWithPolicy(store, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSource = TokenSourceFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}), AuthPolicy{})

	reqBearer := httptest.NewRequest(http.MethodGet, "/gateway/dev-preview/5173/?token=viteWsTok123", nil)
	reqBearer.RemoteAddr = "203.0.113.10:12345"
	reqBearer.Header.Set("Authorization", "Bearer "+rawToken)
	reqBearer.Header.Set("Upgrade", "websocket")
	reqBearer.Header.Set("Connection", "Upgrade")
	recBearer := httptest.NewRecorder()
	sourceMW.ServeHTTP(recBearer, reqBearer)
	if recBearer.Code != http.StatusOK || gotSource != TokenSourceBearer {
		t.Fatalf("bearer WS auth status=%d source=%v, want 200 TokenSourceBearer", recBearer.Code, gotSource)
	}

	reqQuery := httptest.NewRequest(http.MethodGet, "/gateway/events?token="+rawToken, nil)
	reqQuery.RemoteAddr = "203.0.113.10:12345"
	reqQuery.Header.Set("Upgrade", "websocket")
	reqQuery.Header.Set("Connection", "Upgrade")
	recQuery := httptest.NewRecorder()
	sourceMW.ServeHTTP(recQuery, reqQuery)
	if recQuery.Code != http.StatusOK || gotSource != TokenSourceQuery {
		t.Fatalf("query WS auth status=%d source=%v, want 200 TokenSourceQuery", recQuery.Code, gotSource)
	}
}

func TestSecurityHeaders_DevPreviewVsControlAPI(t *testing.T) {
	handler := SecurityHeadersMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for _, p := range []string{"/gateway/dev-preview/3005/", "/gateway/dev-preview/3005", "/gateway/dev-preview/5173/src/main.tsx"} {
		t.Run("proxy_"+p, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, p, nil)
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)

			if got := rr.Header().Get("X-Frame-Options"); got != "SAMEORIGIN" {
				t.Errorf("path %s X-Frame-Options = %q, want SAMEORIGIN", p, got)
			}
			csp := rr.Header().Get("Content-Security-Policy")
			if csp != devPreviewSameOriginCSP {
				t.Fatalf("path %s CSP = %q, want devPreviewSameOriginCSP", p, csp)
			}
			for _, mustHave := range []string{
				"script-src 'self' 'unsafe-inline' 'unsafe-eval'",
				"style-src 'self' 'unsafe-inline' blob: https:",
				"font-src 'self' data: blob: https:",
				"frame-ancestors 'self'",
				"object-src 'none'",
			} {
				if !strings.Contains(csp, mustHave) {
					t.Errorf("path %s CSP missing %q: %q", p, mustHave, csp)
				}
			}
		})
	}

	// Control API and non-canonical traversal paths MUST remain on StrictPWACSP + DENY.
	for _, p := range []string{"/gateway/dev-preview/ports", "/gateway/dev-preview/3005/../ports"} {
		t.Run("strict_"+p, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, p, nil)
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)

			if got := rr.Header().Get("X-Frame-Options"); got != "DENY" {
				t.Errorf("path %s X-Frame-Options = %q, want DENY", p, got)
			}
			if csp := rr.Header().Get("Content-Security-Policy"); csp != StrictPWACSP {
				t.Errorf("path %s CSP = %q, want StrictPWACSP", p, csp)
			}
		})
	}
}
