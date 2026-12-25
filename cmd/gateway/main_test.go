package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"html"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/internal/relay"
	"antigravity-mobile/internal/testutil"
	"antigravity-mobile/web"

	"github.com/gorilla/websocket"
)

func setupTestRouter(t *testing.T) http.Handler {
	tmpDir := t.TempDir()
	storePath := filepath.Join(tmpDir, "auth.json")
	authStore, err := auth.NewAuthStore(storePath)
	if err != nil {
		t.Fatalf("failed to create auth store: %v", err)
	}
	t.Cleanup(authStore.Close)

	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58900, false)
	t.Cleanup(authHandler.Close)
	insp := inspector.NewInspector(10 * time.Second)
	p := proxy.NewProxy(insp)
	startTime := time.Now()
	webHandler := web.Handler()

	return buildRouter(authStore, authHandler, p, insp, startTime, webHandler, auth.AuthPolicy{})
}

func TestHealthzEndpoint(t *testing.T) {
	router := setupTestRouter(t)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 from /healthz, got %d", rr.Code)
	}

	var resp map[string]string
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if resp["status"] != "ok" {
		t.Errorf("expected status 'ok', got %q", resp["status"])
	}
	if resp["os"] != runtime.GOOS {
		t.Errorf("expected os %q, got %q", runtime.GOOS, resp["os"])
	}
	if resp["platform"] != runtime.GOOS {
		t.Errorf("expected platform %q, got %q", runtime.GOOS, resp["platform"])
	}
}

func TestReadyzEndpoint(t *testing.T) {
	router := setupTestRouter(t)

	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	// Since inspector has no active language_server, status should be not_ready or 200 if active
	if rr.Code != http.StatusOK && rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 200 or 503 from /readyz, got %d", rr.Code)
	}

	var resp map[string]any
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if _, ok := resp["status"]; !ok {
		t.Errorf("missing 'status' in readyz response: %+v", resp)
	}
	if resp["os"] != runtime.GOOS {
		t.Errorf("expected os %q, got %v", runtime.GOOS, resp["os"])
	}
	if resp["platform"] != runtime.GOOS {
		t.Errorf("expected platform %q, got %v", runtime.GOOS, resp["platform"])
	}
}

func TestSecurityHeaders(t *testing.T) {
	router := setupTestRouter(t)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("expected X-Content-Type-Options: nosniff, got %q", rr.Header().Get("X-Content-Type-Options"))
	}
	if rr.Header().Get("X-Frame-Options") != "DENY" {
		t.Errorf("expected X-Frame-Options: DENY, got %q", rr.Header().Get("X-Frame-Options"))
	}
	if rr.Header().Get("Content-Security-Policy") == "" {
		t.Errorf("expected Content-Security-Policy header")
	}
	if rr.Header().Get("Referrer-Policy") != "strict-origin-when-cross-origin" {
		t.Errorf("expected Referrer-Policy: strict-origin-when-cross-origin, got %q", rr.Header().Get("Referrer-Policy"))
	}
	if rr.Header().Get("Strict-Transport-Security") != "" {
		t.Errorf("HSTS must not be set on plaintext HTTP, got %q", rr.Header().Get("Strict-Transport-Security"))
	}

	httpsReq := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	httpsReq.Header.Set("X-Forwarded-Proto", "https")
	httpsRR := httptest.NewRecorder()
	router.ServeHTTP(httpsRR, httpsReq)
	if httpsRR.Header().Get("Strict-Transport-Security") == "" {
		t.Errorf("expected HSTS when X-Forwarded-Proto is https")
	}
}

func TestGatewayStatusRequiresAuth(t *testing.T) {
	router := setupTestRouter(t)

	req := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
	req.RemoteAddr = "192.168.1.50:12345"
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 from unauthenticated /gateway/status, got %d body=%s", rr.Code, rr.Body.String())
	}
	if strings.Contains(rr.Body.String(), "csrf_token") {
		t.Errorf("unauthenticated status must not leak csrf_token: %s", rr.Body.String())
	}
}

func TestUnauthorizedAPIRejected(t *testing.T) {
	router := setupTestRouter(t)

	// A non-whitelisted path should return 401 without auth token
	req := httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri=test", nil)
	// Non-loopback remote address
	req.RemoteAddr = "192.168.1.100:12345"
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 Unauthorized for remote request without token, got %d", rr.Code)
	}
}

func TestStaticWebAssetsAccessible(t *testing.T) {
	router := setupTestRouter(t)

	for _, p := range []string{"/", "/js/core.js", "/js/cockpit.js", "/style.css", "/manifest.json", "/manifest-fr.json", "/manifest-id.json", "/manifest-th.json", "/favicon.ico"} {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("expected 200 for %s, got %d", p, rr.Code)
		}
	}
	for _, p := range []string{"/manifest-fr.json", "/manifest-id.json", "/manifest-th.json"} {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		req.RemoteAddr = "192.168.1.100:12345"
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("expected 200 for remote unauthenticated %s, got %d", p, rr.Code)
		}
	}

	t.Run("manifest-it, manifest-pl, manifest-ar, manifest-uk, manifest-he, and manifest-ms allowlisted without auth", func(t *testing.T) {
		tmpDir := t.TempDir()
		authStore, err := auth.NewAuthStore(filepath.Join(tmpDir, "auth.json"))
		if err != nil {
			t.Fatalf("failed to create auth store: %v", err)
		}
		t.Cleanup(authStore.Close)
		pm := auth.NewPairingManager()
		authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58900, false)
		t.Cleanup(authHandler.Close)
		insp := inspector.NewInspector(10 * time.Second)
		p := proxy.NewProxy(insp)
		t.Cleanup(p.Shutdown)

		var seen []string
		stubWeb := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			seen = append(seen, r.URL.Path)
			w.Header().Set("Content-Type", "application/manifest+json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"name":"Multigravity"}`))
		})
		stubRouter := buildRouter(authStore, authHandler, p, insp, time.Now(), stubWeb, auth.AuthPolicy{})

		wantPaths := []string{"/manifest-it.json", "/manifest-pl.json", "/manifest-ar.json", "/manifest-uk.json", "/manifest-he.json", "/manifest-ms.json"}
		for _, path := range wantPaths {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.RemoteAddr = "192.168.1.100:12345"
			rr := httptest.NewRecorder()
			stubRouter.ServeHTTP(rr, req)
			if rr.Code != http.StatusOK {
				t.Errorf("expected 200 for remote unauthenticated %s, got %d", path, rr.Code)
			}
		}
		if len(seen) != len(wantPaths) {
			t.Fatalf("expected stub webHandler to serve %v, got %v", wantPaths, seen)
		}
		for i, want := range wantPaths {
			if seen[i] != want {
				t.Fatalf("expected stub webHandler seen[%d]=%q, got %v", i, want, seen)
			}
		}
	})
}

func TestDetermineViewMode(t *testing.T) {
	tests := []struct {
		name       string
		url        string
		userAgent  string
		cookie     *http.Cookie
		expectMode string
	}{
		{
			name:       "PC Mac Chrome default",
			url:        "http://localhost:58900/",
			userAgent:  "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
			expectMode: "desktop",
		},
		{
			name:       "PC Windows Edge default",
			url:        "http://localhost:58900/",
			userAgent:  "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36 Edg/120.0.0.0",
			expectMode: "desktop",
		},
		{
			name:       "PC Linux Firefox default",
			url:        "http://localhost:58900/",
			userAgent:  "Mozilla/5.0 (X11; Linux x86_64; rv:109.0) Gecko/20100101 Firefox/119.0",
			expectMode: "desktop",
		},
		{
			name:       "iPhone Safari -> PWA",
			url:        "http://localhost:58900/",
			userAgent:  "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1",
			expectMode: "pwa",
		},
		{
			name:       "iPad Safari -> PWA",
			url:        "http://localhost:58900/",
			userAgent:  "Mozilla/5.0 (iPad; CPU OS 16_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/16.5 Mobile/15E148 Safari/604.1",
			expectMode: "pwa",
		},
		{
			name:       "Android Phone -> PWA",
			url:        "http://localhost:58900/",
			userAgent:  "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36",
			expectMode: "pwa",
		},
		{
			name:       "Android Tablet -> PWA",
			url:        "http://localhost:58900/",
			userAgent:  "Mozilla/5.0 (Linux; Android 13; SM-X900) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
			expectMode: "pwa",
		},
		{
			name:       "Query override view=desktop on mobile",
			url:        "http://localhost:58900/?view=desktop",
			userAgent:  "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X)",
			expectMode: "desktop",
		},
		{
			name:       "Query override view=pwa on desktop",
			url:        "http://localhost:58900/?view=pwa",
			userAgent:  "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
			expectMode: "pwa",
		},
		{
			name:       "Cookie override desktop",
			url:        "http://localhost:58900/",
			userAgent:  "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X)",
			cookie:     &http.Cookie{Name: "agy_view_mode", Value: "desktop"},
			expectMode: "desktop",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.url, nil)
			if tc.userAgent != "" {
				req.Header.Set("User-Agent", tc.userAgent)
			}
			if tc.cookie != nil {
				req.AddCookie(tc.cookie)
			}
			actual := determineViewMode(req)
			if actual != tc.expectMode {
				t.Errorf("expected view mode %q, got %q", tc.expectMode, actual)
			}
		})
	}
}

type stubMatrixDiscoverer struct {
	info      *inspector.InstanceInfo
	listeners []func(inspector.InstanceInfo)
}

func (s *stubMatrixDiscoverer) Current() *inspector.InstanceInfo {
	if s.info == nil {
		return nil
	}
	cp := *s.info
	return &cp
}
func (s *stubMatrixDiscoverer) Scan() *inspector.InstanceInfo { return s.Current() }
func (s *stubMatrixDiscoverer) Start()                        {}
func (s *stubMatrixDiscoverer) Stop()                         {}
func (s *stubMatrixDiscoverer) OnUpdate(fn func(inspector.InstanceInfo)) {
	s.listeners = append(s.listeners, fn)
}
func (s *stubMatrixDiscoverer) emit(info inspector.InstanceInfo) {
	cp := info
	s.info = &cp
	for _, fn := range s.listeners {
		fn(cp)
	}
}

// TestRootRouteThreeModeMatrix verifies end-to-end `/` adaptive view routing across Desktop,
// IDE, and agy CLI upstreams (including fb:wechat:20261203-desktop-web-cli-history: PC browsers
// opening `/` on agy CLI default to PWA so CLI-originated history conversations stay visible).
func TestRootRouteThreeModeMatrix(t *testing.T) {
	proxy.ClearDesktopStaticCache()
	t.Cleanup(proxy.ClearDesktopStaticCache)

	var indexStatus int = http.StatusOK
	mockLS := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			if indexStatus != http.StatusOK {
				http.Error(w, "not found", indexStatus)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!doctype html><html lang="en"><head><title>Antigravity</title><link rel="icon" href="/icon.png" /><script>window.__APP_CONFIG__={"csrfToken":"old","productName":"antigravity"};</script></head><body><script src="/main.js"></script></body></html>`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer mockLS.Close()

	lsPort := mockLS.Listener.Addr().(*net.TCPAddr).Port
	tmpDir := t.TempDir()
	authStore, err := auth.NewAuthStore(filepath.Join(tmpDir, "auth.json"))
	if err != nil {
		t.Fatalf("new auth store: %v", err)
	}
	t.Cleanup(authStore.Close)
	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58900, false)
	t.Cleanup(authHandler.Close)

	disc := &stubMatrixDiscoverer{}
	p := proxy.NewProxy(disc)
	t.Cleanup(p.Shutdown)
	router := buildRouter(authStore, authHandler, p, disc, time.Now(), web.Handler(), auth.AuthPolicy{TrustLAN: true})

	const pcUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	const mobileUA = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148 Safari/604.1"

	modes := []struct {
		name           string
		info           inspector.InstanceInfo
		upstreamCode   int
		wantDefaultPWA bool
	}{
		{
			name: "Desktop",
			info: inspector.InstanceInfo{
				PID: 9101, Port: lsPort, CSRFToken: "tok-desktop", IsHealthy: true,
				Version: "2.36.0", AppDataDir: filepath.Join(tmpDir, ".gemini", "antigravity"), IsCLI: false,
			},
			upstreamCode:   http.StatusOK,
			wantDefaultPWA: false,
		},
		{
			name: "IDE",
			info: inspector.InstanceInfo{
				PID: 9102, Port: lsPort, CSRFToken: "tok-ide", IsHealthy: true,
				Version: "2.36.0", AppDataDir: filepath.Join(tmpDir, ".gemini", "antigravity"), IsCLI: false,
			},
			upstreamCode:   http.StatusOK,
			wantDefaultPWA: false,
		},
		{
			name: "agy CLI",
			info: inspector.InstanceInfo{
				PID: 9103, Port: lsPort, CSRFToken: "tok-cli", IsHealthy: true,
				Version: "1.5.22", AppDataDir: filepath.Join(tmpDir, ".gemini", "antigravity-cli"), IsCLI: true,
			},
			upstreamCode:   http.StatusOK,
			wantDefaultPWA: true,
		},
	}

	for _, tc := range modes {
		t.Run(tc.name, func(t *testing.T) {
			proxy.ClearDesktopStaticCache()
			indexStatus = tc.upstreamCode
			disc.emit(tc.info)

			// 1. PC browser hitting GET / without explicit view override
			reqPC := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:58900/", nil)
			reqPC.RemoteAddr = "127.0.0.1:50001"
			reqPC.Header.Set("User-Agent", pcUA)
			rrPC := httptest.NewRecorder()
			router.ServeHTTP(rrPC, reqPC)
			if rrPC.Code != http.StatusOK {
				t.Fatalf("PC GET / status = %d body=%s", rrPC.Code, rrPC.Body.String())
			}
			body := rrPC.Body.String()
			isDesktopWorkbench := strings.Contains(body, "/gateway/desktop-bundle.js")
			isPWA := strings.Contains(body, "/js/init.js")
			if tc.wantDefaultPWA {
				if !isPWA || isDesktopWorkbench {
					t.Fatalf("expected agy CLI default PC GET / to serve PWA, got desktop=%v pwa=%v", isDesktopWorkbench, isPWA)
				}
			} else {
				if !isDesktopWorkbench {
					t.Fatalf("expected %s default PC GET / to serve Desktop Workbench, got pwa=%v", tc.name, isPWA)
				}
			}

			// 2. Mobile browser hitting GET / always receives PWA
			reqMob := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:58900/", nil)
			reqMob.RemoteAddr = "127.0.0.1:50002"
			reqMob.Header.Set("User-Agent", mobileUA)
			rrMob := httptest.NewRecorder()
			router.ServeHTTP(rrMob, reqMob)
			if rrMob.Code != http.StatusOK || !strings.Contains(rrMob.Body.String(), "/js/init.js") {
				t.Fatalf("expected mobile GET / to serve PWA, status=%d", rrMob.Code)
			}

			// 3. Explicit ?view=desktop under agy CLI honors override when upstream serves 200,
			//    and cleanly redirects 302 -> /?view=pwa when upstream returns 404.
			if tc.info.IsCLI {
				reqForceDesk := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:58900/?view=desktop", nil)
				reqForceDesk.RemoteAddr = "127.0.0.1:50003"
				reqForceDesk.Header.Set("User-Agent", pcUA)
				rrForceDesk := httptest.NewRecorder()
				router.ServeHTTP(rrForceDesk, reqForceDesk)
				if rrForceDesk.Code != http.StatusOK || !strings.Contains(rrForceDesk.Body.String(), "/gateway/desktop-bundle.js") {
					t.Fatalf("explicit ?view=desktop on CLI with 200 upstream should serve Workbench, status=%d", rrForceDesk.Code)
				}

				proxy.ClearDesktopStaticCache()
				indexStatus = http.StatusNotFound
				reqMissingWB := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:58900/?view=desktop", nil)
				reqMissingWB.RemoteAddr = "127.0.0.1:50004"
				reqMissingWB.Header.Set("User-Agent", pcUA)
				rrMissingWB := httptest.NewRecorder()
				router.ServeHTTP(rrMissingWB, reqMissingWB)
				if rrMissingWB.Code != http.StatusFound || rrMissingWB.Header().Get("Location") != "/?view=pwa" {
					t.Fatalf("explicit ?view=desktop on CLI with 404 upstream should redirect to /?view=pwa, got %d loc=%q", rrMissingWB.Code, rrMissingWB.Header().Get("Location"))
				}
			}
		})
	}
}

func TestOnboardingRedirect(t *testing.T) {
	router := setupTestRouter(t)

	// Test 1: Direct /onboarding?login=true redirects to /
	req := httptest.NewRequest(http.MethodGet, "/onboarding?login=true", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307 redirect, got %d", rr.Code)
	}
	if loc := rr.Header().Get("Location"); loc != "/" {
		t.Errorf("expected Location '/', got %q", loc)
	}

	// Test 2: /onboarding with custom redirect parameter
	req2 := httptest.NewRequest(http.MethodGet, "/onboarding?login=true&redirect=/c/123", nil)
	rr2 := httptest.NewRecorder()
	router.ServeHTTP(rr2, req2)

	if rr2.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307 redirect, got %d", rr2.Code)
	}
	if loc := rr2.Header().Get("Location"); loc != "/c/123" {
		t.Errorf("expected Location '/c/123', got %q", loc)
	}

	// Test 3: Open redirect payloads must be sanitized to '/' (SEC-06)
	for _, evil := range []string{
		"https://evil.example.com",
		"//evil.example.com",
		`/\\evil.example.com`,
		`/\evil.example.com`,
		"/onboarding?login=true",
	} {
		reqEvil := httptest.NewRequest(http.MethodGet, "/onboarding?login=true&redirect="+evil, nil)
		rrEvil := httptest.NewRecorder()
		router.ServeHTTP(rrEvil, reqEvil)
		if rrEvil.Code != http.StatusTemporaryRedirect {
			t.Fatalf("expected 307 for redirect=%q, got %d", evil, rrEvil.Code)
		}
		if loc := rrEvil.Header().Get("Location"); loc != "/" {
			t.Errorf("open redirect payload %q escaped sanitizeLocalRedirect: Location=%q", evil, loc)
		}
	}
}

func TestCloudURLHeaderGatedOnAuth(t *testing.T) {
	tmpDir := t.TempDir()
	authStore, err := auth.NewAuthStore(filepath.Join(tmpDir, "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(authStore.Close)
	devToken := "paired-device-secret-token"
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   "dev-cf-test",
		DeviceName: "iPhone",
		Platform:   "ios",
		TokenHash:  auth.HashToken(devToken),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58900, false)
	t.Cleanup(authHandler.Close)
	authHandler.SetEndpoints("192.168.50.9", "")
	authHandler.SetCloudflareURL("https://secret-tunnel.example.com")
	insp := inspector.NewInspector(10 * time.Second)
	p := proxy.NewProxy(insp)
	router := buildRouter(authStore, authHandler, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{})

	// 1. Unauthenticated request to whitelisted /healthz must NOT leak X-Antigravity-Cloud-URL or X-Antigravity-Lan-URL (SEC-03)
	unauthReq := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	unauthReq.RemoteAddr = "203.0.113.10:54321"
	unauthRR := httptest.NewRecorder()
	router.ServeHTTP(unauthRR, unauthReq)
	if got := unauthRR.Header().Get("X-Antigravity-Cloud-URL"); got != "" {
		t.Errorf("unauthenticated response leaked X-Antigravity-Cloud-URL: %q", got)
	}
	if got := unauthRR.Header().Get("X-Antigravity-Lan-URL"); got != "" {
		t.Errorf("unauthenticated response leaked X-Antigravity-Lan-URL: %q", got)
	}

	// 2. Authenticated request MUST receive X-Antigravity-Cloud-URL and X-Antigravity-Lan-URL for self-healing
	authReq := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	authReq.RemoteAddr = "203.0.113.10:54321"
	authReq.Header.Set("Authorization", "Bearer "+devToken)
	authRR := httptest.NewRecorder()
	router.ServeHTTP(authRR, authReq)
	if got := authRR.Header().Get("X-Antigravity-Cloud-URL"); got != "https://secret-tunnel.example.com" {
		t.Errorf("authenticated response missing X-Antigravity-Cloud-URL, got %q", got)
	}
	if got := authRR.Header().Get("X-Antigravity-Lan-URL"); got != "http://192.168.50.9:58900" {
		t.Errorf("authenticated response missing X-Antigravity-Lan-URL, got %q", got)
	}

	// 3. Pairing endpoint must NOT emit cross-host endpoint self-healing headers even when request carries auth
	pairReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/pair", strings.NewReader(`{}`))
	pairReq.RemoteAddr = "192.168.50.20:54321"
	pairReq.Header.Set("Authorization", "Bearer "+devToken)
	pairRR := httptest.NewRecorder()
	router.ServeHTTP(pairRR, pairReq)
	if got := pairRR.Header().Get("X-Antigravity-Cloud-URL"); got != "" {
		t.Errorf("pairing response unexpectedly emitted X-Antigravity-Cloud-URL: %q", got)
	}
	if got := pairRR.Header().Get("X-Antigravity-Lan-URL"); got != "" {
		t.Errorf("pairing response unexpectedly emitted X-Antigravity-Lan-URL: %q", got)
	}
}

func TestExtractLangFlag(t *testing.T) {
	tests := []struct {
		name         string
		args         []string
		expectedLang string
		expectedArgs []string
	}{
		{
			name:         "no flag",
			args:         []string{"pair", "-port", "58900"},
			expectedLang: "",
			expectedArgs: []string{"pair", "-port", "58900"},
		},
		{
			name:         "separated flag",
			args:         []string{"--lang", "en", "pair"},
			expectedLang: "en",
			expectedArgs: []string{"pair"},
		},
		{
			name:         "equals flag",
			args:         []string{"run", "--lang=zh"},
			expectedLang: "zh",
			expectedArgs: []string{"run"},
		},
		{
			name:         "single dash equals flag",
			args:         []string{"-lang=en", "help"},
			expectedLang: "en",
			expectedArgs: []string{"help"},
		},
		{
			name:         "turkish separated flag",
			args:         []string{"--lang", "tr", "pair"},
			expectedLang: "tr",
			expectedArgs: []string{"pair"},
		},
		{
			name:         "french separated flag",
			args:         []string{"--lang", "fr", "pair"},
			expectedLang: "fr",
			expectedArgs: []string{"pair"},
		},
		{
			name:         "indonesian single dash equals flag",
			args:         []string{"-lang=id", "help"},
			expectedLang: "id",
			expectedArgs: []string{"help"},
		},
		{
			name:         "thai equals flag",
			args:         []string{"run", "--lang=th"},
			expectedLang: "th",
			expectedArgs: []string{"run"},
		},
		{
			name:         "italian separated flag",
			args:         []string{"--lang", "it", "pair"},
			expectedLang: "it",
			expectedArgs: []string{"pair"},
		},
		{
			name:         "polish equals flag",
			args:         []string{"run", "--lang=pl"},
			expectedLang: "pl",
			expectedArgs: []string{"run"},
		},
		{
			name:         "arabic equals flag",
			args:         []string{"run", "--lang=ar"},
			expectedLang: "ar",
			expectedArgs: []string{"run"},
		},
		{
			name:         "ukrainian separated flag",
			args:         []string{"--lang", "uk", "pair"},
			expectedLang: "uk",
			expectedArgs: []string{"pair"},
		},
		{
			name:         "hebrew single dash equals flag",
			args:         []string{"-lang=he", "help"},
			expectedLang: "he",
			expectedArgs: []string{"help"},
		},
		{
			name:         "malay equals flag",
			args:         []string{"run", "--lang=ms"},
			expectedLang: "ms",
			expectedArgs: []string{"run"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			args := make([]string, len(tc.args))
			copy(args, tc.args)
			lang := extractLangFlag(&args)
			if lang != tc.expectedLang {
				t.Fatalf("expected lang %q, got %q", tc.expectedLang, lang)
			}
			if len(args) != len(tc.expectedArgs) {
				t.Fatalf("expected args %+v, got %+v", tc.expectedArgs, args)
			}
			for i := range args {
				if args[i] != tc.expectedArgs[i] {
					t.Errorf("arg[%d] expected %q, got %q", i, tc.expectedArgs[i], args[i])
				}
			}
		})
	}
}

func TestPushTokenCrossDeviceProtection(t *testing.T) {
	tmpDir := t.TempDir()
	authStore, err := auth.NewAuthStore(filepath.Join(tmpDir, "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(authStore.Close)

	tokA := "tok_device_a_secret"
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   "dev_a",
		DeviceName: "Phone A",
		Platform:   "ios",
		TokenHash:  auth.HashToken(tokA),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58900, false)
	t.Cleanup(authHandler.Close)
	insp := inspector.NewInspector(10 * time.Second)
	p := proxy.NewProxy(insp)
	router := buildRouter(authStore, authHandler, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{TrustLAN: true})

	// 1. Paired device dev_a attempting to modify dev_b's push token -> 403 Forbidden (LOW-01)
	postCross := httptest.NewRequest(http.MethodPost, "/api/v1/device/push-token", strings.NewReader(`{"platform":"ios","token_type":"alert","device_id":"dev_b","token":"abcd"}`))
	postCross.RemoteAddr = "203.0.113.10:12345"
	postCross.Header.Set("Authorization", "Bearer "+tokA)
	rrCross := httptest.NewRecorder()
	router.ServeHTTP(rrCross, postCross)
	if rrCross.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-device push token update, got %d: %s", rrCross.Code, rrCross.Body.String())
	}

	// 2. Unpaired TrustLAN synthetic caller attempting to delete dev_a's push token -> 403 Forbidden
	delLAN := httptest.NewRequest(http.MethodDelete, "/api/v1/device/push-token?device_id=dev_a", nil)
	delLAN.RemoteAddr = "192.168.1.88:5555"
	delLAN.Host = "192.168.1.1:58900"
	rrLAN := httptest.NewRecorder()
	router.ServeHTTP(rrLAN, delLAN)
	if rrLAN.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for TrustLAN push token deletion, got %d: %s", rrLAN.Code, rrLAN.Body.String())
	}
}

func TestNormalizeTopLevelCommand(t *testing.T) {
	tests := []struct {
		arg  string
		want string
	}{
		{"help", "help"},
		{"-h", "help"},
		{"-help", "help"},
		{"--help", "help"},
		{"version", "version"},
		{"-v", "version"},
		{"-version", "version"},
		{"--version", "version"},
		{"pair", "pair"},
		{"-port", "-port"},
	}
	for _, tc := range tests {
		if got := normalizeTopLevelCommand(tc.arg); got != tc.want {
			t.Errorf("normalizeTopLevelCommand(%q) = %q, want %q", tc.arg, got, tc.want)
		}
	}
}

func TestHealthz_HidesPubKeyOnlyWhenRelayAndDisableWeb(t *testing.T) {
	tmpDir := t.TempDir()
	authStore, err := auth.NewAuthStore(filepath.Join(tmpDir, "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(authStore.Close)

	e2eeID, err := e2ee.LoadOrCreateIdentity(tmpDir)
	if err != nil {
		t.Fatal(err)
	}
	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58900, false)
	t.Cleanup(authHandler.Close)
	authHandler.SetE2EEIdentity(e2eeID)

	insp := inspector.NewInspector(10 * time.Second)
	p := proxy.NewProxy(insp)

	// 1. Default relay (web enabled): /healthz MUST keep e2ee_pub for Web/PWA pairing.
	routerWebOn := buildRouterWithOptions(authStore, authHandler, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{}, routerOptions{
		RelayDisableWeb: false,
	})
	reqRelayOn := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	reqRelayOn = reqRelayOn.WithContext(e2ee.WithRelayTransport(reqRelayOn.Context()))
	rrOn := httptest.NewRecorder()
	routerWebOn.ServeHTTP(rrOn, reqRelayOn)
	if rrOn.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rrOn.Code)
	}
	var bodyOn map[string]any
	if err := json.NewDecoder(rrOn.Body).Decode(&bodyOn); err != nil {
		t.Fatal(err)
	}
	if bodyOn["e2ee_pub"] != e2eeID.PublicKeyB64() {
		t.Fatalf("expected e2ee_pub to remain visible when web enabled on relay, got %+v", bodyOn)
	}
	if bodyOn["e2ee_required"] != true {
		t.Fatalf("expected e2ee_required=true on relay transport, got %+v", bodyOn)
	}

	// 2. MGY_RELAY_DISABLE_WEB=1 on relay transport: hide e2ee_pub, version, os, platform; keep caps & e2ee=true.
	routerWebOff := buildRouterWithOptions(authStore, authHandler, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{}, routerOptions{
		RelayDisableWeb: true,
	})
	reqRelayOff := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	reqRelayOff = reqRelayOff.WithContext(e2ee.WithRelayTransport(reqRelayOff.Context()))
	rrOff := httptest.NewRecorder()
	routerWebOff.ServeHTTP(rrOff, reqRelayOff)
	if rrOff.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rrOff.Code)
	}
	if hdr := rrOff.Header().Get(e2ee.HeaderE2EECaps); hdr != e2ee.SupportedCaps {
		t.Fatalf("expected %s=%q, got %q", e2ee.HeaderE2EECaps, e2ee.SupportedCaps, hdr)
	}
	var bodyOff map[string]any
	if err := json.NewDecoder(rrOff.Body).Decode(&bodyOff); err != nil {
		t.Fatal(err)
	}
	for _, hidden := range []string{"e2ee_pub", "version", "os", "platform"} {
		if _, exists := bodyOff[hidden]; exists {
			t.Fatalf("expected %q hidden on relay /healthz when MGY_RELAY_DISABLE_WEB=1, got %+v", hidden, bodyOff)
		}
	}
	if bodyOff["e2ee"] != true || bodyOff["e2ee_required"] != true {
		t.Fatalf("expected e2ee=true and e2ee_required=true, got %+v", bodyOff)
	}

	// 3. Direct LAN/loopback request with MGY_RELAY_DISABLE_WEB=1 still exposes normal /healthz fields.
	reqLocal := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rrLocal := httptest.NewRecorder()
	routerWebOff.ServeHTTP(rrLocal, reqLocal)
	var bodyLocal map[string]any
	if err := json.NewDecoder(rrLocal.Body).Decode(&bodyLocal); err != nil {
		t.Fatal(err)
	}
	if bodyLocal["e2ee_pub"] != e2eeID.PublicKeyB64() {
		t.Fatalf("local /healthz should keep e2ee_pub even when MGY_RELAY_DISABLE_WEB=1, got %+v", bodyLocal)
	}
}

func TestWrapForceE2EEHandler_AllowsLocalLanTailscale_BlocksProxiedAndSupportsWS(t *testing.T) {
	tmpDir := t.TempDir()
	authStore, err := auth.NewAuthStore(filepath.Join(tmpDir, "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(authStore.Close)

	e2eeID, err := e2ee.LoadOrCreateIdentity(tmpDir)
	if err != nil {
		t.Fatal(err)
	}
	devID := "dev-force-e2ee"
	devTok := "tok-force-e2ee-secret"
	devKey := bytes.Repeat([]byte{0x42}, 32)
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   devID,
		DeviceName: "iPhone",
		Platform:   "ios",
		TokenHash:  auth.HashToken(devTok),
		E2EEKeyB64: base64.RawURLEncoding.EncodeToString(devKey),
		E2EEReady:  true,
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58900, false)
	t.Cleanup(authHandler.Close)
	authHandler.SetE2EEIdentity(e2eeID)
	authHandler.SetForceE2EE(true)

	insp := inspector.NewInspector(10 * time.Second)
	p := proxy.NewProxy(insp)

	// Start isolated internal loopback WS listener just like runGatewayServerWithMode does when MGY_FORCE_E2EE=1.
	innerLn, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = innerLn.Close() })

	router := buildRouterWithOptions(authStore, authHandler, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{TrustLAN: true}, routerOptions{
		LocalWSAddr:     func() string { return innerLn.Addr().String() },
		RelayDisableWeb: true,
	})

	// Serve a simple WS echo endpoint on innerLn alongside raw router to prove e2ee.HandleWS dials without 426.
	innerMux := http.NewServeMux()
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	innerMux.HandleFunc("/gateway/events", func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		mt, msg, err := conn.ReadMessage()
		if err == nil {
			_ = conn.WriteMessage(mt, append([]byte("echo:"), msg...))
		}
	})
	innerMux.Handle("/", router)
	innerSrv := &http.Server{Handler: innerMux}
	go innerSrv.Serve(innerLn)
	t.Cleanup(func() { _ = innerSrv.Close() })

	forced := wrapForceE2EEHandler(router, true)

	// 1. Direct loopback CLI request passes without 426.
	reqLoop := httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
	reqLoop.RemoteAddr = "127.0.0.1:54321"
	rrLoop := httptest.NewRecorder()
	forced.ServeHTTP(rrLoop, reqLoop)
	if rrLoop.Code != http.StatusOK {
		t.Fatalf("expected 200 for loopback request, got %d", rrLoop.Code)
	}

	// 2. Direct LAN and Tailscale CGNAT requests pass without 426.
	for _, addr := range []string{"192.168.50.10:12345", "100.100.42.5:12345"} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
		req.RemoteAddr = addr
		rr := httptest.NewRecorder()
		forced.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("expected 200 for direct private/Tailscale addr %s, got %d", addr, rr.Code)
		}
	}

	// 3. Proxied plaintext API request gets 426 Upgrade Required.
	reqProxied := httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
	reqProxied.RemoteAddr = "127.0.0.1:54321"
	reqProxied.Header.Set("X-Forwarded-For", "198.51.100.9")
	reqProxied.Header.Set("X-Forwarded-Proto", "https")
	rrProxied := httptest.NewRecorder()
	forced.ServeHTTP(rrProxied, reqProxied)
	if rrProxied.Code != http.StatusUpgradeRequired {
		t.Fatalf("expected 426 for proxied plaintext API under ForceE2EE, got %d body=%s", rrProxied.Code, rrProxied.Body.String())
	}

	// 4. Proxied static web shell gets 403 when RelayDisableWeb=true.
	reqWeb := httptest.NewRequest(http.MethodGet, "/index.html", nil)
	reqWeb.RemoteAddr = "198.51.100.9:443"
	rrWeb := httptest.NewRecorder()
	forced.ServeHTTP(rrWeb, reqWeb)
	if rrWeb.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for public web shell when RelayDisableWeb=true, got %d", rrWeb.Code)
	}

	// 5. E2EE WS tunnel through the ForceE2EE outer server succeeds because HandleWS dials isolated innerWSServer.
	outerSrv := httptest.NewServer(forced)
	t.Cleanup(outerSrv.Close)
	wsURL := "ws" + strings.TrimPrefix(outerSrv.URL, "http") + "/api/v1/e2ee/ws?d=" + devID
	hdr := http.Header{
		"X-Forwarded-For":   []string{"198.51.100.9"},
		"X-Forwarded-Proto": []string{"https"},
	}
	conn, resp, err := websocket.DefaultDialer.Dial(wsURL, hdr)
	if err != nil {
		t.Fatalf("dial /api/v1/e2ee/ws under ForceE2EE failed: %v (resp=%v)", err, resp)
	}
	defer conn.Close()

	openPayload, _ := json.Marshal(e2ee.WSOpenFrame{
		Path:    "/gateway/events",
		Headers: map[string]string{"Authorization": "Bearer " + devTok},
		Seq:     "v1",
		TSMs:    time.Now().UnixMilli(),
		ReqID:   "ws-force-e2ee-test-01",
	})
	encOpen, err := e2ee.Encrypt(devKey, openPayload, e2ee.FrameAAD(devID, "ws-open"))
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.WriteMessage(websocket.BinaryMessage, encOpen); err != nil {
		t.Fatal(err)
	}
	c2sPlain := append([]byte{byte(websocket.TextMessage)}, []byte("ping")...)
	c2sEnc, err := e2ee.Encrypt(devKey, c2sPlain, e2ee.FrameSeqAAD(devID, "ws-c2s", 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.WriteMessage(websocket.BinaryMessage, c2sEnc); err != nil {
		t.Fatal(err)
	}
	_, encReply, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read encrypted ws reply failed: %v", err)
	}
	plainReply, err := e2ee.Decrypt(devKey, encReply, e2ee.FrameSeqAAD(devID, "ws-s2c", 0))
	if err != nil {
		t.Fatalf("decrypt ws reply with seq=0 failed: %v", err)
	}
	if got := string(plainReply[1:]); got != "echo:ping" {
		t.Fatalf("expected echo:ping, got %q", got)
	}
}

func TestResolveCustomRelayResult(t *testing.T) {
	tok, err := relay.SignToken("test-relay-secret-32-bytes-minimum", relay.TokenClaims{
		ShortID:   "a1b2c3d4",
		OwnerHash: "0123456789abcdef0123456789abcdef",
		Domain:    "dev.example.com",
		IssuedAt:  time.Now().Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Auto-derives PublicURL and Subdomain from signed token when PublicURL is omitted.
	res, err := resolveCustomRelayResult(config.CustomRelayConfig{
		Endpoint: "wss://relay.example.com/_mgy_tunnel",
		Token:    tok,
	})
	if err != nil {
		t.Fatalf("resolveCustomRelayResult auto-derive failed: %v", err)
	}
	if res.Subdomain != "dev.example.com" || res.URL != "https://dev.example.com" {
		t.Fatalf("unexpected auto-derived result: %+v", res)
	}

	// 2. Explicit PublicURL override takes precedence.
	res2, err := resolveCustomRelayResult(config.CustomRelayConfig{
		Endpoint:  "wss://relay.example.com/_mgy_tunnel",
		Token:     tok,
		PublicURL: "https://custom.example.org/",
	})
	if err != nil {
		t.Fatalf("resolveCustomRelayResult override failed: %v", err)
	}
	if res2.Subdomain != "custom.example.org" || res2.URL != "https://custom.example.org" {
		t.Fatalf("unexpected override result: %+v", res2)
	}
}

func TestRenderDesktopPairingHTML_FourLanguages(t *testing.T) {
	zhHantHTML := renderDesktopPairingHTML("zh-TW")
	for _, want := range []string{
		`<html lang="zh-Hant">`,
		`data-lang="zh-Hant">繁體中文</button>`,
		`需要配對此裝置`,
		`區域網路`,
		`電腦終端機`,
		`var curLang = "zh-Hant";`,
	} {
		if !strings.Contains(zhHantHTML, want) {
			t.Errorf("zh-TW pairing HTML missing %q", want)
		}
	}
	for _, forbidden := range []string{"局域网", "终端查看", "配对链接"} {
		if strings.Contains(zhHantHTML, forbidden) {
			t.Errorf("zh-TW pairing HTML leaked Simplified Chinese %q", forbidden)
		}
	}

	for lang, wantHTML := range map[string]string{
		i18n.LangZh:   `<html lang="zh-CN">`,
		i18n.LangEn:   `<html lang="en">`,
		i18n.LangJa:   `<html lang="ja">`,
		i18n.LangTr:   `<html lang="tr">`,
		i18n.LangVi:   `<html lang="vi">`,
		i18n.LangKo:   `<html lang="ko">`,
		i18n.LangPtBR: `<html lang="pt-BR">`,
		i18n.LangRu:   `<html lang="ru">`,
		i18n.LangEs:   `<html lang="es">`,
		i18n.LangDe:   `<html lang="de">`,
		i18n.LangFr:   `<html lang="fr">`,
		i18n.LangId:   `<html lang="id">`,
		i18n.LangTh:   `<html lang="th">`,
		i18n.LangIt:   `<html lang="it">`,
		i18n.LangPl:   `<html lang="pl">`,
		i18n.LangAr:   `<html lang="ar" dir="rtl">`,
		i18n.LangUk:   `<html lang="uk">`,
		i18n.LangHe:   `<html lang="he" dir="rtl">`,
		i18n.LangMs:   `<html lang="ms">`,
	} {
		got := renderDesktopPairingHTML(lang)
		if !strings.Contains(got, wantHTML) {
			t.Errorf("pairing HTML for %q missing %q", lang, wantHTML)
		}
		if !i18n.IsRTL(lang) && strings.Contains(got, `dir="rtl"`) {
			t.Errorf("LTR pairing HTML for %q must not contain dir=\"rtl\"", lang)
		}
		for _, btn := range []string{
			`data-lang="tr">Türkçe</button>`,
			`data-lang="vi">Tiếng Việt</button>`,
			`data-lang="ko">한국어</button>`,
			`data-lang="pt-BR">Português (BR)</button>`,
			`data-lang="ru">Русский</button>`,
			`data-lang="es">Español</button>`,
			`data-lang="de">Deutsch</button>`,
			`data-lang="fr">Français</button>`,
			`data-lang="id">Bahasa Indonesia</button>`,
			`data-lang="th">ภาษาไทย</button>`,
			`data-lang="it">Italiano</button>`,
			`data-lang="pl">Polski</button>`,
			`data-lang="ar">العربية</button>`,
			`data-lang="uk">Українська</button>`,
			`data-lang="he">עברית</button>`,
			`data-lang="ms">Bahasa Melayu</button>`,
		} {
			if !strings.Contains(got, btn) {
				t.Errorf("pairing HTML for %q missing switcher button %q", lang, btn)
			}
		}
	}

	trHTML := renderDesktopPairingHTML("tr-TR")
	for _, want := range []string{
		`<html lang="tr">`,
		`data-lang="tr">Türkçe</button>`,
		`Bu Cihazı Eşleştir`,
		`Eşleştir ve Devam Et`,
		`var curLang = "tr";`,
	} {
		if !strings.Contains(trHTML, want) {
			t.Errorf("tr-TR pairing HTML missing %q", want)
		}
	}

	trShell := renderDesktopRelayShellHTML("tr")
	for _, want := range []string{
		`<html lang="tr">`,
		`data-lang="tr">Türkçe</button>`,
		`Çalışma Alanına Bağlanılıyor…`,
		`Tarayıcıyı Yeniden Eşleştir`,
		`var curLang = "tr";`,
		`<script>window.__MGY_FORCE_E2EE__ = true;</script>`,
		`<script src="/js/e2ee.js?v=17"></script>`,
		`readSavedLangCookie`,
	} {
		if !strings.Contains(trShell, want) {
			t.Errorf("tr relay shell HTML missing %q", want)
		}
	}
	if strings.Index(trShell, `window.__MGY_FORCE_E2EE__ = true;`) > strings.Index(trShell, `/js/e2ee.js?v=17`) {
		t.Errorf("tr relay shell HTML must inject window.__MGY_FORCE_E2EE__ before e2ee.js?v=17")
	}

	// Verify Accept-Language: tr-TR resolves to Turkish desktop pairing page.
	req := httptest.NewRequest(http.MethodGet, "/desktop", nil)
	req.Header.Set("Accept-Language", "tr-TR,tr;q=0.9,en;q=0.8")
	rec := httptest.NewRecorder()
	serveDesktopPairingPage(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `<html lang="tr">`) || !strings.Contains(rec.Body.String(), `Bu Cihazı Eşleştir`) {
		t.Errorf("serveDesktopPairingPage with Accept-Language tr-TR returned status=%d without Turkish HTML", rec.Code)
	}

	for _, tc := range []struct {
		accept  string
		lang    string
		heading string
		shell   string
	}{
		{"vi-VN,vi;q=0.9", "vi", "Ghép nối thiết bị này", "Đang kết nối tới Workbench…"},
		{"ko-KR,ko;q=0.9", "ko", "이 기기 페어링", "워크벤치에 연결 중…"},
		{"pt-BR,pt;q=0.9", "pt-BR", "Parear este dispositivo", "Conectando ao Workbench…"},
		{"ru-RU,ru;q=0.9", "ru", "Сопрячь это устройство", "Подключение к Workbench…"},
		{"es-ES,es;q=0.9", "es", "Vincular este dispositivo", "Conectando con Workbench…"},
		{"de-DE,de;q=0.9", "de", "Dieses Gerät koppeln", "Verbindung zur Workbench…"},
		{"fr-FR,fr;q=0.9", "fr", "Appairer cet appareil", "Connexion au Workbench…"},
		{"id-ID,id;q=0.9", "id", "Pasangkan Perangkat Ini", "Menghubungkan ke Workbench…"},
		{"in-ID,in;q=0.9", "id", "Pasangkan Perangkat Ini", "Menghubungkan ke Workbench…"},
		{"th-TH,th;q=0.9", "th", "จับคู่อุปกรณ์นี้", "กำลังเชื่อมต่อ Workbench…"},
		{"it-IT,it;q=0.9", "it", "Associa questo dispositivo", "Connessione a Workbench…"},
		{"pl-PL,pl;q=0.9", "pl", "Sparuj to urządzenie", "Łączenie z Workbench…"},
		{"uk-UA,uk;q=0.9", "uk", "Сполучити цей пристрій", "Підключення до Workbench…"},
		{"he-IL,he;q=0.9", "he", "צמד מכשיר זה", "מתחבר אל Workbench…"},
		{"iw-IL,iw;q=0.9", "he", "צמד מכשיר זה", "מתחבר אל Workbench…"},
		{"ms-MY,ms;q=0.9", "ms", "Padankan Peranti Ini", "Menyambung ke Workbench…"},
	} {
		wantTag := `<html lang="` + tc.lang + `">`
		if i18n.IsRTL(tc.lang) {
			wantTag = `<html lang="` + tc.lang + `" dir="rtl">`
		}
		r := httptest.NewRequest(http.MethodGet, "/desktop", nil)
		r.Header.Set("Accept-Language", tc.accept)
		w := httptest.NewRecorder()
		serveDesktopPairingPage(w, r)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), wantTag) || !strings.Contains(w.Body.String(), tc.heading) {
			t.Errorf("serveDesktopPairingPage(%s) missing localized HTML: status=%d", tc.accept, w.Code)
		}
		if !i18n.IsRTL(tc.lang) && strings.Contains(w.Body.String(), `dir="rtl"`) {
			t.Errorf("serveDesktopPairingPage(%s) LTR HTML must not contain dir=\"rtl\"", tc.accept)
		}
		sh := renderDesktopRelayShellHTML(tc.lang)
		if !strings.Contains(sh, wantTag) || !strings.Contains(sh, tc.shell) {
			t.Errorf("renderDesktopRelayShellHTML(%s) missing localized shell copy", tc.lang)
		}
		if !i18n.IsRTL(tc.lang) && strings.Contains(sh, `dir="rtl"`) {
			t.Errorf("renderDesktopRelayShellHTML(%s) LTR HTML must not contain dir=\"rtl\"", tc.lang)
		}
		for _, btn := range []string{
			`data-lang="it">Italiano</button>`,
			`data-lang="pl">Polski</button>`,
			`data-lang="ar">العربية</button>`,
			`data-lang="uk">Українська</button>`,
			`data-lang="he">עברית</button>`,
			`data-lang="ms">Bahasa Melayu</button>`,
		} {
			if !strings.Contains(sh, btn) {
				t.Errorf("renderDesktopRelayShellHTML(%s) missing switcher button %q", tc.lang, btn)
			}
		}
	}
}

func TestResolvePairedStreamDeviceID_TrustLANAndLocalhost(t *testing.T) {
	tmpDir := t.TempDir()
	authStore, err := auth.NewAuthStore(filepath.Join(tmpDir, "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(authStore.Close)

	tokIOS := "tok_lan_ios_secret"
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   "dev_ios_real",
		DeviceName: "iPhone",
		Platform:   "ios",
		TokenHash:  auth.HashToken(tokIOS),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	// 1. TrustLAN synthetic context ("lan-...") with explicit Bearer token -> resolves real paired device ID.
	lanReq := httptest.NewRequest(http.MethodGet, "/gateway/cascade/stream?cascadeId=c1", nil)
	lanReq.Header.Set("Authorization", "Bearer "+tokIOS)
	lanReq = lanReq.WithContext(context.WithValue(lanReq.Context(), auth.DeviceContextKey, &auth.PairedDevice{DeviceID: "lan-192.168.1.42"}))
	if got := resolvePairedStreamDeviceID(lanReq, authStore); got != "dev_ios_real" {
		t.Fatalf("TrustLAN Bearer resolved %q, want dev_ios_real", got)
	}

	// 2. Localhost synthetic context ("admin-local") with WS ticket -> resolves real paired device ID.
	ticket, err := authStore.IssueWSTicket("dev_ios_real")
	if err != nil {
		t.Fatalf("IssueWSTicket: %v", err)
	}
	localTicketReq := httptest.NewRequest(http.MethodGet, "/gateway/cascade/stream?cascadeId=c1&ticket="+ticket, nil)
	localTicketReq = localTicketReq.WithContext(context.WithValue(localTicketReq.Context(), auth.DeviceContextKey, &auth.PairedDevice{DeviceID: "admin-local"}))
	if got := resolvePairedStreamDeviceID(localTicketReq, authStore); got != "dev_ios_real" {
		t.Fatalf("Localhost WS ticket resolved %q, want dev_ios_real", got)
	}

	// 3. Real paired device already in context (e.g. via E2EE relay) -> returned directly without touching store.
	relayReq := httptest.NewRequest(http.MethodGet, "/gateway/cascade/stream?cascadeId=c1", nil)
	relayReq = relayReq.WithContext(context.WithValue(relayReq.Context(), auth.DeviceContextKey, &auth.PairedDevice{DeviceID: "dev_ios_real"}))
	if got := resolvePairedStreamDeviceID(relayReq, authStore); got != "dev_ios_real" {
		t.Fatalf("Relay context resolved %q, want dev_ios_real", got)
	}

	// 4. Unpaired LAN browser without token -> falls back to synthetic LAN ID.
	anonLanReq := httptest.NewRequest(http.MethodGet, "/gateway/cascade/stream?cascadeId=c1", nil)
	anonLanReq = anonLanReq.WithContext(context.WithValue(anonLanReq.Context(), auth.DeviceContextKey, &auth.PairedDevice{DeviceID: "lan-192.168.1.99"}))
	if got := resolvePairedStreamDeviceID(anonLanReq, authStore); got != "lan-192.168.1.99" {
		t.Fatalf("Anonymous LAN fallback resolved %q, want lan-192.168.1.99", got)
	}
}

func TestFormatUpstreamBannerDesc(t *testing.T) {
	if got := formatUpstreamBannerDesc(true, nil, "", nil); !strings.Contains(got, "Hub") {
		t.Fatalf("headless banner = %q, want Hub mention", got)
	}
	managedCur := &inspector.InstanceInfo{PID: 4321, Port: 54321, IsHealthy: true}
	managedSt := &inspector.CLISupervisorStatus{State: inspector.CLISupervisorRunning, PID: 4321}
	if got := formatUpstreamBannerDesc(false, managedCur, "", managedSt); !strings.Contains(got, "4321") || !strings.Contains(got, "CLI") {
		t.Fatalf("managed CLI connected banner = %q, want PID and CLI tag", got)
	}
	conflictSt := &inspector.CLISupervisorStatus{
		State:                inspector.CLISupervisorRunning,
		PID:                  4321,
		ExternalConflictPIDs: []int{12345},
	}
	if got := formatUpstreamBannerDesc(false, managedCur, "", conflictSt); !strings.Contains(got, "4321") || !strings.Contains(got, "12345") {
		t.Fatalf("managed CLI conflict banner = %q, want both managed PID 4321 and external PID 12345", got)
	}
	startingConflictSt := &inspector.CLISupervisorStatus{
		State:                inspector.CLISupervisorStarting,
		ExternalConflictPIDs: []int{12345},
	}
	if got := formatUpstreamBannerDesc(false, nil, "", startingConflictSt); !strings.Contains(got, "12345") {
		t.Fatalf("starting managed CLI conflict banner = %q, want external PID 12345", got)
	}
	missSt := &inspector.CLISupervisorStatus{State: inspector.CLISupervisorBinaryMissing}
	if got := formatUpstreamBannerDesc(false, nil, "", missSt); !strings.Contains(got, "MGY_CLI_BINARY") {
		t.Fatalf("missing binary banner = %q, want MGY_CLI_BINARY hint", got)
	}
	if got := formatUpstreamBannerDesc(false, nil, inspector.ReasonCLIMissingCSRF, nil); !strings.Contains(got, "csrf_token") || !strings.Contains(got, "MGY_AUTO_START_CLI") {
		t.Fatalf("cli_missing_csrf banner = %q, want csrf_token and MGY_AUTO_START_CLI hint", got)
	}
}

func TestFormatCLIConflictBanner(t *testing.T) {
	managedCur := &inspector.InstanceInfo{PID: 4321, Port: 54321, IsHealthy: true}
	cleanSt := &inspector.CLISupervisorStatus{State: inspector.CLISupervisorRunning, PID: 4321}

	// 1. Clean single-process managed CLI or headless mode produces no warning noise.
	if got := formatCLIConflictBanner(false, managedCur, "", cleanSt, nil); got != "" {
		t.Fatalf("expected empty conflict banner for clean managed CLI, got %q", got)
	}
	if got := formatCLIConflictBanner(true, nil, inspector.ReasonCLIMissingCSRF, nil, []int{12345}); got != "" {
		t.Fatalf("expected empty conflict banner for headless mode, got %q", got)
	}

	// 2 & 3. Verify all 20 supported languages render dual-process & prevention notices cleanly.
	prevLang := i18n.GetLang()
	defer i18n.SetLang(prevLang)

	conflictSt := &inspector.CLISupervisorStatus{
		State:                inspector.CLISupervisorRunning,
		PID:                  4321,
		ExternalConflictPIDs: []int{12345},
	}
	for _, lang := range []string{"zh", "zh-Hant", "en", "ja", "tr", "vi", "ko", "pt-BR", "ru", "es", "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms"} {
		i18n.SetLang(lang)

		desc := formatUpstreamBannerDesc(false, managedCur, "", conflictSt)
		if !strings.Contains(desc, "4321") || !strings.Contains(desc, "12345") || strings.Contains(desc, "%!") {
			t.Fatalf("[%s] conflict upstream banner invalid: %q", lang, desc)
		}

		dualNotice := formatCLIConflictBanner(false, managedCur, "", conflictSt, []int{12345})
		for _, want := range []string{"12345", "4321", "MGY_PREFER_TARGET=cli", "MGY_AUTO_START_CLI=0", "agy_cli_guide"} {
			if !strings.Contains(dualNotice, want) {
				t.Fatalf("[%s] dual-process conflict banner missing %q:\n%s", lang, want, dualNotice)
			}
		}
		if strings.Contains(dualNotice, "%!") {
			t.Fatalf("[%s] dual-process conflict banner has fmt formatting artifact:\n%s", lang, dualNotice)
		}

		preventNotice := formatCLIConflictBanner(false, nil, inspector.ReasonCLIMissingCSRF, nil, []int{24680})
		for _, want := range []string{"24680", "MGY_AUTO_START_CLI=1", "MGY_AUTO_START_CLI=0", "MGY_PREFER_TARGET=cli", "agy_cli_guide"} {
			if !strings.Contains(preventNotice, want) {
				t.Fatalf("[%s] split-brain prevention banner missing %q:\n%s", lang, want, preventNotice)
			}
		}
		if strings.Contains(preventNotice, "%!") {
			t.Fatalf("[%s] split-brain prevention banner has fmt formatting artifact:\n%s", lang, preventNotice)
		}
	}
}

func TestStandaloneHubStatusAndVoiceAndStepsRouting(t *testing.T) {
	tmp := testutil.TempHome(t)

	authStore, err := auth.NewAuthStore(filepath.Join(tmp, "devices.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	defer authStore.Close()

	const testTok = "tok-standalone-route-test"
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   "dev-route-test",
		DeviceName: "TestMac",
		Platform:   "web",
		TokenHash:  auth.HashToken(testTok),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}

	insp := noopInspector{}
	p := proxy.NewProxy(insp)
	pairingMgr := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pairingMgr, "127.0.0.1", 58900, false)
	defer authHandler.Close()

	policy := auth.AuthPolicy{TrustLAN: true, ListenLoopback: true}
	router := buildRouterWithHub(authStore, authHandler, p, insp, time.Now(), web.Handler(), policy, nil, nil)

	// 1. Standalone /gateway/hub/status returns 200 JSON (not 404)
	hubReq := httptest.NewRequest(http.MethodGet, "/gateway/hub/status", nil)
	hubReq.RemoteAddr = "127.0.0.1:50000"
	hubReq.Header.Set("Authorization", "Bearer "+testTok)
	hubRec := httptest.NewRecorder()
	router.ServeHTTP(hubRec, hubReq)
	if hubRec.Code != http.StatusOK {
		t.Fatalf("standalone /gateway/hub/status code=%d body=%s", hubRec.Code, hubRec.Body.String())
	}
	if !strings.Contains(hubRec.Body.String(), `"mode":"standalone"`) || !strings.Contains(hubRec.Body.String(), `"enabled":false`) {
		t.Fatalf("unexpected standalone hub status body: %s", hubRec.Body.String())
	}

	// 2. /voice/chats routes to proxy (NOT SPA index.html)
	voiceReq := httptest.NewRequest(http.MethodGet, "/voice/chats", nil)
	voiceReq.RemoteAddr = "127.0.0.1:50000"
	voiceReq.Header.Set("Authorization", "Bearer "+testTok)
	voiceRec := httptest.NewRecorder()
	router.ServeHTTP(voiceRec, voiceReq)
	if strings.Contains(strings.ToLower(voiceRec.Header().Get("Content-Type")), "text/html") || strings.Contains(voiceRec.Body.String(), "<!DOCTYPE html") {
		t.Fatalf("/voice/chats must NOT fall through to SPA index.html; got status=%d ct=%q", voiceRec.Code, voiceRec.Header().Get("Content-Type"))
	}

	// 3. /gateway/cascade/steps routes to HandleCascadeSteps (400 missing cascadeId, NOT 404)
	stepsReq := httptest.NewRequest(http.MethodGet, "/gateway/cascade/steps", nil)
	stepsReq.RemoteAddr = "127.0.0.1:50000"
	stepsReq.Header.Set("Authorization", "Bearer "+testTok)
	stepsRec := httptest.NewRecorder()
	router.ServeHTTP(stepsRec, stepsReq)
	if stepsRec.Code != http.StatusBadRequest {
		t.Fatalf("/gateway/cascade/steps missing cascadeId expected 400, got %d: %s", stepsRec.Code, stepsRec.Body.String())
	}
}

func TestCLIHelp_16LangParityAndZeroForbiddenTerms(t *testing.T) {
	prev := i18n.GetNativeLocale()
	t.Cleanup(func() { i18n.SetNativeLocale(prev) })

	captureStdout := func(fn func()) string {
		old := os.Stdout
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatalf("os.Pipe: %v", err)
		}
		var (
			out     []byte
			readErr error
		)
		done := make(chan struct{})
		go func() {
			defer close(done)
			out, readErr = io.ReadAll(r)
		}()
		os.Stdout = w
		func() {
			defer func() {
				os.Stdout = old
				_ = w.Close()
			}()
			fn()
		}()
		<-done
		_ = r.Close()
		if readErr != nil {
			t.Fatalf("io.ReadAll: %v", readErr)
		}
		return string(out)
	}

	langs := []struct {
		code        string
		wantMain    string
		wantHub     string
		wantLan     string
		wantService string
	}{
		{i18n.LangZh, "常用子命令", "多机聚合模式", "局域网访问与配对安全策略配置", "开机自动接管与后台守护服务管理"},
		{i18n.LangZhHant, "常用子指令", "多機聚合模式", "區域網路存取與配對安全策略設定", "開機自動接管與背景守護服務管理"},
		{i18n.LangEn, "Common Subcommands", "Multi-Host Aggregation", "LAN Access & Pairing Security Policy", "Native Auto-Start Background Service Manager"},
		{i18n.LangJa, "主なサブコマンド", "マルチホスト集約モード", "LAN アクセス＆ペアリングセキュリティ設定", "自動起動バックグラウンドサービス管理"},
		{i18n.LangTr, "Temel Alt Komutlar", "Çoklu Ana Bilgisayar Toplama Modu", "Yerel Ağ Erişim ve Eşleştirme Güvenlik Politikası", "Yerel Otomatik Başlayan Arka Plan Servis Yöneticisi"},
		{i18n.LangVi, "Các lệnh con phổ biến", "Chế độ gộp đa máy chủ", "Chính sách bảo mật truy cập & ghép nối LAN", "Trình quản lý dịch vụ nền tự khởi động gốc"},
		{i18n.LangKo, "주요 하위 명령", "다중 호스트 통합 모드", "LAN 접속 및 페어링 보안 정책", "네이티브 자동 시작 백그라운드 서비스 관리"},
		{i18n.LangPtBR, "Subcomandos comuns", "Agregação Multi-Host", "Política de segurança de acesso e pareamento LAN", "Gerenciador de serviço nativo em segundo plano"},
		{i18n.LangRu, "Основные подкоманды", "Объединение нескольких хостов", "Политика доступа и сопряжения в локальной сети", "Управление фоновым демоном с автозапуском"},
		{i18n.LangEs, "Subcomandos principales", "Agregación multihost", "Política de acceso y vinculación LAN", "Gestión de daemon en segundo plano"},
		{i18n.LangDe, "Häufige Unterbefehle", "Multi-Host-Aggregation", "LAN-Zugriffs- und Kopplungsrichtlinie", "Nativer Autostart-Hintergrunddienst"},
		{i18n.LangFr, "Sous-commandes courantes", "Agrégation multi-hôtes", "Politique d'accès et d'appairage LAN", "Gestionnaire de service d'arrière-plan natif"},
		{i18n.LangId, "Subperintah Umum", "Agregasi Multi-Host", "Kebijakan Akses & Pemasangan LAN", "Pengelola Layanan Latar Belakang Otomatis Asli"},
		{i18n.LangTh, "คำสั่งย่อยทั่วไป", "การรวมหลายโฮสต์", "นโยบายการเข้าถึงและการจับคู่ผ่าน LAN", "ตัวจัดการบริการพื้นหลังเริ่มอัตโนมัติของระบบ"},
		{i18n.LangIt, "Sottocomandi principali", "Aggregazione multi-host", "Criterio di sicurezza accesso e associazione LAN", "Gestore nativo del servizio in background con avvio automatico"},
		{i18n.LangPl, "Podstawowe polecenia", "Agregacja wielu hostów", "Polityka bezpieczeństwa dostępu i parowania LAN", "Natywny menedżer usługi w tle z autostartem"},
		{i18n.LangAr, "الأوامر الفرعية الأساسية", "تجميع عدة مضيفين", "سياسة أمان الوصول والإقران عبر LAN", "مدير خدمة الخلفية الأصلية مع التشغيل التلقائي"},
		{i18n.LangUk, "Основні підкоманди", "Об'єднання кількох хостів", "Політика безпеки доступу та сполучення LAN", "Системний менеджер фонової служби з автозапуском"},
		{i18n.LangHe, "פקודות משנה נפוצות", "איחוד מספר מארחים", "מדיניות אבטחת גישה וצימוד LAN", "מנהל שירות רקע מובנה עם הפעלה אוטומטית"},
		{i18n.LangMs, "Subperintah Biasa", "Pengagregatan Berbilang Hos", "Dasar Keselamatan Akses & Pemadanan LAN", "Pengurus Perkhidmatan Latar Belakang Mula Automatik Natif"},
	}

	forbidden := []string{
		"反代", "封号", "封號", "reverse-proxy", "reverse proxy", "proxy inverso", "odwrotne proxy",
		"account ban", "blocco account", "blokada konta", "بروكسي عكسي", "وكيل عكسي", "حظر الحساب", "تجميد الحساب", "حظر",
		"зворотний проксі", "зворотній проксі", "блокування акаунт", "призупинення акаунт", "бан акаунт",
		"פרוקסי הפוך", "חסימת חשבון", "השעיית חשבון", "נעילת חשבון",
		"proksi terbalik", "sekatan akaun", "penggantungan akaun",
	}

	for _, tc := range langs {
		i18n.SetLang(tc.code)
		mainHelp := captureStdout(runHelpCmd)
		if !strings.Contains(mainHelp, "-lang <zh|zh-Hant|en|ja|tr|vi|ko|pt-BR|ru|es|de|fr|id|th|it|pl|ar|uk|he|ms>") {
			t.Errorf("[%s] runHelpCmd missing full 20-locale -lang list", tc.code)
		}
		outputs := []struct {
			name string
			text string
			want string
		}{
			{"runHelpCmd", mainHelp, tc.wantMain},
			{"printHubHelp", captureStdout(printHubHelp), tc.wantHub},
			{"runLanHelp", captureStdout(runLanHelp), tc.wantLan},
			{"runServiceHelp", captureStdout(runServiceHelp), tc.wantService},
		}
		for _, o := range outputs {
			if !strings.Contains(o.text, o.want) {
				t.Errorf("[%s] %s missing %q", tc.code, o.name, o.want)
			}
			lower := strings.ToLower(o.text)
			for _, bad := range forbidden {
				if strings.Contains(lower, strings.ToLower(bad)) {
					t.Errorf("[%s] %s contains forbidden term %q", tc.code, o.name, bad)
				}
			}
		}
	}
}

type staticHealthyInspector struct {
	info *inspector.InstanceInfo
}

func (s staticHealthyInspector) Current() *inspector.InstanceInfo      { return s.info }
func (s staticHealthyInspector) Scan() *inspector.InstanceInfo         { return s.info }
func (s staticHealthyInspector) Start()                                {}
func (s staticHealthyInspector) Stop()                                 {}
func (s staticHealthyInspector) OnUpdate(func(inspector.InstanceInfo)) {}

func TestRelayDesktopConnectWebSocketPrimingAndSPAReload(t *testing.T) {
	tmp := testutil.TempHome(t)

	authStore, err := auth.NewAuthStore(filepath.Join(tmp, "devices.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	defer authStore.Close()

	key := make([]byte, e2ee.KeySize)
	for i := range key {
		key[i] = byte(i + 17)
	}
	const (
		devID   = "dev-desktop-relay-priming"
		devTok  = "tok-desktop-relay-priming"
		desktop = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/134.0.0.0 Safari/537.36"
	)
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   devID,
		DeviceName: "Chrome Desktop",
		Platform:   "web",
		TokenHash:  auth.HashToken(devTok),
		E2EEReady:  true,
		E2EEKeyB64: base64.RawURLEncoding.EncodeToString(key),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}

	insp := staticHealthyInspector{
		info: &inspector.InstanceInfo{
			PID:          4242,
			Port:         54321,
			CSRFToken:    "csrf-test",
			DiscoveredAt: time.Now(),
			IsHealthy:    true,
		},
	}
	p := proxy.NewProxy(insp)
	pairingMgr := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pairingMgr, "127.0.0.1", 58900, false)
	defer authHandler.Close()

	router := buildRouterWithHub(authStore, authHandler, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{TunnelEnabled: true}, nil, nil)
	relayHandler := e2ee.RelayGuardMiddleware(router)

	// 1. Encrypted E2EE RPC priming fetch: GET /connect-websocket (sent by Antigravity Desktop Workbench
	//    before every wss:// dial/redial) MUST return inner HTTP 204 No Content instead of 500 hijack error.
	innerReqBytes, err := json.Marshal(e2ee.InnerHTTPRequest{
		Method: http.MethodGet,
		Path:   "/connect-websocket",
		Headers: map[string]string{
			"Authorization":  "Bearer " + devTok,
			"Sec-Fetch-Mode": "no-cors",
		},
		TSMs:  time.Now().UnixMilli(),
		ReqID: "priming-probe-1",
	})
	if err != nil {
		t.Fatalf("marshal inner req: %v", err)
	}
	encReq, err := e2ee.Encrypt(key, innerReqBytes, e2ee.FrameAAD(devID, "c2s"))
	if err != nil {
		t.Fatalf("encrypt inner req: %v", err)
	}
	rpcReq := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", bytes.NewReader(encReq))
	rpcReq = rpcReq.WithContext(e2ee.WithRelayTransport(rpcReq.Context()))
	rpcReq.Host = "r-0353c891.hk1.multigravity.app"
	rpcReq.Header.Set(e2ee.HeaderDeviceID, devID)
	rpcReq.Header.Set("Content-Type", "application/octet-stream")
	rpcRec := httptest.NewRecorder()
	relayHandler.ServeHTTP(rpcRec, rpcReq)
	if rpcRec.Code != http.StatusOK {
		t.Fatalf("outer /api/v1/e2ee/rpc status = %d body=%s", rpcRec.Code, rpcRec.Body.String())
	}
	plainResp, err := e2ee.Decrypt(key, rpcRec.Body.Bytes(), e2ee.FrameAAD(devID, "s2c"))
	if err != nil {
		t.Fatalf("decrypt outer response: %v", err)
	}
	var innerResp e2ee.InnerHTTPResponse
	if err := json.Unmarshal(plainResp, &innerResp); err != nil {
		t.Fatalf("unmarshal inner response: %v", err)
	}
	if innerResp.Status != http.StatusNoContent {
		t.Fatalf("inner GET /connect-websocket priming status = %d, want 204 (body=%q)", innerResp.Status, innerResp.BodyB64)
	}

	// 2. Plaintext browser reloads on Desktop SPA routes over relay MUST serve the E2EE shell (200), not 426.
	for _, spaPath := range []string{
		"/c/57cc0137-5843-411e-86c0-fbc4a47416cb",
		"/settings",
		"/customizations/plugins/my-plugin",
		"/sidecars/sc-1",
	} {
		req := httptest.NewRequest(http.MethodGet, spaPath, nil)
		req = req.WithContext(e2ee.WithRelayTransport(req.Context()))
		req.Host = "r-0353c891.hk1.multigravity.app"
		req.Header.Set("User-Agent", desktop)
		rr := httptest.NewRecorder()
		relayHandler.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("relay GET %s status = %d, want 200 (body=%s)", spaPath, rr.Code, rr.Body.String())
		}
		if !strings.Contains(rr.Body.String(), "window.__MGY_FORCE_E2EE__ = true;") {
			t.Fatalf("relay GET %s must serve E2EE desktop relay shell", spaPath)
		}
	}

	// 3. Plaintext GET /connect-websocket over relay (outside E2EE) MUST remain blocked with 426.
	plainWS := httptest.NewRequest(http.MethodGet, "/connect-websocket", nil)
	plainWS = plainWS.WithContext(e2ee.WithRelayTransport(plainWS.Context()))
	plainWSRec := httptest.NewRecorder()
	relayHandler.ServeHTTP(plainWSRec, plainWS)
	if plainWSRec.Code != http.StatusUpgradeRequired {
		t.Fatalf("plaintext relay GET /connect-websocket status = %d, want 426", plainWSRec.Code)
	}
}

func TestBuildRouterWithOptions_TypedNilCLIInspectorDoesNotPanic(t *testing.T) {
	tmpDir := t.TempDir()
	authStore, err := auth.NewAuthStore(filepath.Join(tmpDir, "auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(authStore.Close)

	e2eeID, err := e2ee.LoadOrCreateIdentity(tmpDir)
	if err != nil {
		t.Fatal(err)
	}
	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58900, false)
	t.Cleanup(authHandler.Close)
	authHandler.SetE2EEIdentity(e2eeID)

	insp := inspector.NewInspector(10 * time.Second)
	p := proxy.NewProxy(insp)
	t.Cleanup(p.Shutdown)

	// Explicitly pass a typed-nil *inspector.Inspector into routerOptions.CLIInsp,
	// matching main() when -dual mode is inactive.
	var nilCLIInsp *inspector.Inspector
	router := buildRouterWithOptions(authStore, authHandler, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{TrustLAN: true}, routerOptions{
		CLIInsp: nilCLIInsp,
	})

	desktopUA := "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/120.0.0.0 Safari/537.36"
	mobileUA := "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148 Safari/604.1"

	for _, tc := range []struct {
		name  string
		path  string
		ua    string
		relay bool
	}{
		{name: "relay desktop root", path: "/", ua: desktopUA, relay: true},
		{name: "relay pwa root", path: "/?view=pwa", ua: mobileUA, relay: true},
		{name: "direct loopback root", path: "/", ua: desktopUA, relay: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			req.Header.Set("User-Agent", tc.ua)
			if tc.relay {
				req = req.WithContext(e2ee.WithRelayTransport(req.Context()))
				req.Host = "r-0353c891.hk1.multigravity.app"
			} else {
				req.RemoteAddr = "127.0.0.1:54321"
				req.Host = "127.0.0.1:58900"
			}
			rr := httptest.NewRecorder()
			router.ServeHTTP(rr, req)
			if rr.Code != http.StatusOK {
				t.Fatalf("%s status = %d, want 200 (body=%s)", tc.name, rr.Code, rr.Body.String())
			}
		})
	}

	t.Run("typed-nil primary inspector readyz returns 503", func(t *testing.T) {
		var nilPrimaryInsp *inspector.Inspector
		nilInspRouter := buildRouterWithOptions(authStore, authHandler, p, nilPrimaryInsp, time.Now(), web.Handler(), auth.AuthPolicy{TrustLAN: true}, routerOptions{
			CLIInsp: nilCLIInsp,
		})
		req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
		req.RemoteAddr = "127.0.0.1:54321"
		rr := httptest.NewRecorder()
		nilInspRouter.ServeHTTP(rr, req)
		if rr.Code != http.StatusServiceUnavailable {
			t.Fatalf("GET /readyz status = %d, want 503 (body=%s)", rr.Code, rr.Body.String())
		}
	})
}

func TestI18nRouteSeparationDesktopAndPWA(t *testing.T) {
	proxy.ClearDesktopStaticCache()
	t.Cleanup(proxy.ClearDesktopStaticCache)

	mockLS := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/i18n/en.json" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"1006144710795670375":{"message":"Add MCP Servers"},"1081293549197705125":{"message":"Skill"}}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer mockLS.Close()

	lsPort := mockLS.Listener.Addr().(*net.TCPAddr).Port
	tmpDir := t.TempDir()
	authStore, err := auth.NewAuthStore(filepath.Join(tmpDir, "auth.json"))
	if err != nil {
		t.Fatalf("new auth store: %v", err)
	}
	t.Cleanup(authStore.Close)
	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58900, false)
	t.Cleanup(authHandler.Close)

	disc := &stubMatrixDiscoverer{}
	p := proxy.NewProxy(disc)
	t.Cleanup(p.Shutdown)
	disc.emit(inspector.InstanceInfo{
		PID: 9201, Port: lsPort, CSRFToken: "tok-241", IsHealthy: true,
		Version: "2.41.1", AppDataDir: filepath.Join(tmpDir, ".gemini", "antigravity"),
	})
	router := buildRouter(authStore, authHandler, p, disc, time.Now(), web.Handler(), auth.AuthPolicy{TrustLAN: true})

	// 1. Upstream Desktop Web `/i18n/en.json?v=hash` MUST reach upstream Antigravity catalog, never mgy PWA {"dict":...}.
	reqDesk := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:58900/i18n/en.json?v=a1b2c3&lang=en&_mgy_i18n=1", nil)
	reqDesk.RemoteAddr = "127.0.0.1:51001"
	rrDesk := httptest.NewRecorder()
	router.ServeHTTP(rrDesk, reqDesk)
	if rrDesk.Code != http.StatusOK {
		t.Fatalf("GET /i18n/en.json status=%d body=%s", rrDesk.Code, rrDesk.Body.String())
	}
	if !strings.Contains(rrDesk.Body.String(), `"1006144710795670375"`) || strings.Contains(rrDesk.Body.String(), `"dict"`) {
		t.Fatalf("GET /i18n/en.json served wrong payload (collided with PWA dict?): %s", rrDesk.Body.String())
	}

	// 2. Upstream `/i18n/en.json` over unauthenticated Relay transport (static asset bypass) MUST also reach upstream
	// and apply fallback catalog localization for languages absent upstream (e.g. Arabic).
	reqRelay := httptest.NewRequest(http.MethodGet, "https://r-0353c891.hk1.multigravity.app/i18n/en.json?v=a1b2c3&lang=ar&_mgy_i18n=1", nil)
	reqRelay = reqRelay.WithContext(e2ee.WithRelayTransport(reqRelay.Context()))
	rrRelay := httptest.NewRecorder()
	router.ServeHTTP(rrRelay, reqRelay)
	if rrRelay.Code != http.StatusOK {
		t.Fatalf("Relay GET /i18n/en.json status=%d body=%s", rrRelay.Code, rrRelay.Body.String())
	}
	if !strings.Contains(rrRelay.Body.String(), `"إضافة خوادم MCP"`) || strings.Contains(rrRelay.Body.String(), `"dict"`) {
		t.Fatalf("Relay GET /i18n/en.json unexpected payload: %s", rrRelay.Body.String())
	}

	// 3. Multigravity PWA `/mgy-i18n/en.json?v=22` MUST serve embedded PWA pack (`{"dict":...,"rules":...}`).
	reqPWA := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:58900/mgy-i18n/en.json?v=22", nil)
	reqPWA.RemoteAddr = "127.0.0.1:51002"
	rrPWA := httptest.NewRecorder()
	router.ServeHTTP(rrPWA, reqPWA)
	if rrPWA.Code != http.StatusOK {
		t.Fatalf("GET /mgy-i18n/en.json status=%d body=%s", rrPWA.Code, rrPWA.Body.String())
	}
	if !strings.Contains(rrPWA.Body.String(), `"dict"`) || !strings.Contains(rrPWA.Body.String(), `"rules"`) {
		t.Fatalf("GET /mgy-i18n/en.json missing PWA dict/rules: %s", rrPWA.Body.String()[:min(200, rrPWA.Body.Len())])
	}
	if cc := rrPWA.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Errorf("GET /mgy-i18n/en.json?v=22 Cache-Control=%q, want immutable", cc)
	}
}

func TestE2EE_BrowserWS_ConnectWebSocketAndEvents(t *testing.T) {
	tmp := testutil.TempHome(t)

	// Mock upstream Antigravity language_server (/connect-websocket over loopback WSS).
	mockUpstreamUpgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	mockLS := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/connect-websocket" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("x-codeium-csrf-token") != "csrf-e2ee-ws" {
			http.Error(w, "bad csrf", http.StatusForbidden)
			return
		}
		conn, err := mockUpstreamUpgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			mt, msg, rErr := conn.ReadMessage()
			if rErr != nil {
				return
			}
			if wErr := conn.WriteMessage(mt, append([]byte("upstream:"), msg...)); wErr != nil {
				return
			}
		}
	}))
	defer mockLS.Close()
	lsPort := mockLS.Listener.Addr().(*net.TCPAddr).Port

	authStore, err := auth.NewAuthStore(filepath.Join(tmp, "devices.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(authStore.Close)

	key := make([]byte, e2ee.KeySize)
	for i := range key {
		key[i] = byte(i + 37)
	}
	const (
		devID     = "dev-e2ee-browser-ws"
		devTok    = "tok-e2ee-browser-ws"
		browserUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.0.0 Safari/537.36"
	)
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   devID,
		DeviceName: "Chrome Browser",
		Platform:   "web",
		TokenHash:  auth.HashToken(devTok),
		E2EEReady:  true,
		E2EEKeyB64: base64.RawURLEncoding.EncodeToString(key),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}

	insp := staticHealthyInspector{
		info: &inspector.InstanceInfo{
			PID:          8842,
			Port:         lsPort,
			CSRFToken:    "csrf-e2ee-ws",
			DiscoveredAt: time.Now(),
			IsHealthy:    true,
		},
	}
	p := proxy.NewProxy(insp)
	t.Cleanup(p.Shutdown)
	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58900, false)
	t.Cleanup(authHandler.Close)

	var localWSAddr string
	router := buildRouterWithOptions(authStore, authHandler, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{TunnelEnabled: true}, routerOptions{
		LocalWSAddr: func() string { return localWSAddr },
	})

	// Local loopback gateway server (serves /connect-websocket, /gateway/events, etc. with real CheckWebSocketOrigin).
	localSrv := httptest.NewServer(router)
	defer localSrv.Close()
	localWSAddr = strings.TrimPrefix(localSrv.URL, "http://")

	// Public relay ingress server (enforces RelayGuardMiddleware + WithRelayTransport).
	relaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e2ee.RelayGuardMiddleware(router).ServeHTTP(w, r.WithContext(e2ee.WithRelayTransport(r.Context())))
	}))
	defer relaySrv.Close()

	dialE2EEBrowser := func(t *testing.T, openFrame e2ee.WSOpenFrame) *websocket.Conn {
		t.Helper()
		outerURL := "ws" + strings.TrimPrefix(relaySrv.URL, "http") + "/api/v1/e2ee/ws?d=" + devID
		outerHdr := http.Header{
			"User-Agent":     []string{browserUA},
			"Origin":         []string{"https://r-0353c891.hk1.multigravity.app"},
			"Sec-Fetch-Mode": []string{"websocket"},
			"Sec-Fetch-Site": []string{"same-origin"},
		}
		conn, _, err := websocket.DefaultDialer.Dial(outerURL, outerHdr)
		if err != nil {
			t.Fatalf("dial outer E2EE WS: %v", err)
		}
		openRaw, err := json.Marshal(openFrame)
		if err != nil {
			_ = conn.Close()
			t.Fatalf("marshal open frame: %v", err)
		}
		enc0, err := e2ee.Encrypt(key, openRaw, e2ee.FrameAAD(devID, "ws-open"))
		if err != nil {
			_ = conn.Close()
			t.Fatalf("encrypt open frame: %v", err)
		}
		if err := conn.WriteMessage(websocket.BinaryMessage, enc0); err != nil {
			_ = conn.Close()
			t.Fatalf("write open frame: %v", err)
		}
		return conn
	}

	// 1. Browser via E2EE relay -> /connect-websocket (Desktop Workbench) succeeds without 1008.
	t.Run("e2ee_browser_connect_websocket", func(t *testing.T) {
		conn := dialE2EEBrowser(t, e2ee.WSOpenFrame{
			Path: "/connect-websocket",
			Headers: map[string]string{
				"Authorization":  "Bearer " + devTok,
				"Origin":         "https://evil.example",
				"Sec-Fetch-Site": "cross-site",
			},
		})
		defer conn.Close()

		probe := append([]byte{byte(websocket.TextMessage)}, []byte("mendel-flags-probe")...)
		encProbe, err := e2ee.Encrypt(key, probe, e2ee.FrameAAD(devID, "ws-c2s"))
		if err != nil {
			t.Fatalf("encrypt probe: %v", err)
		}
		if err := conn.WriteMessage(websocket.BinaryMessage, encProbe); err != nil {
			t.Fatalf("write probe: %v", err)
		}
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		mt, encReply, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read /connect-websocket reply (regression if close 1008): %v", err)
		}
		if mt != websocket.BinaryMessage {
			t.Fatalf("reply msgType = %d, want binary", mt)
		}
		plainReply, err := e2ee.Decrypt(key, encReply, e2ee.FrameAAD(devID, "ws-s2c"))
		if err != nil {
			t.Fatalf("decrypt reply: %v", err)
		}
		if len(plainReply) < 1 || string(plainReply[1:]) != "upstream:mendel-flags-probe" {
			t.Fatalf("unexpected /connect-websocket reply: %q", string(plainReply))
		}
	})

	// 2. Browser via E2EE relay -> /gateway/events (PWA event stream) succeeds without 1008.
	t.Run("e2ee_browser_gateway_events", func(t *testing.T) {
		conn := dialE2EEBrowser(t, e2ee.WSOpenFrame{
			Path:    "/gateway/events",
			Headers: map[string]string{"Authorization": "Bearer " + devTok},
		})
		defer conn.Close()

		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		mt, encFrame, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read /gateway/events hello (regression if close 1008): %v", err)
		}
		if mt != websocket.BinaryMessage {
			t.Fatalf("events frame msgType = %d, want binary", mt)
		}
		plain, err := e2ee.Decrypt(key, encFrame, e2ee.FrameAAD(devID, "ws-s2c"))
		if err != nil {
			t.Fatalf("decrypt events hello: %v", err)
		}
		if len(plain) < 1 || !strings.Contains(string(plain[1:]), `"type":"hello"`) {
			t.Fatalf("expected hello frame from /gateway/events, got %q", string(plain))
		}
	})

	// 3. Browser via E2EE relay using same-device Cookie auth -> passes both CookieWSOriginOK and CheckWebSocketOrigin.
	t.Run("e2ee_browser_cookie_auth_events", func(t *testing.T) {
		conn := dialE2EEBrowser(t, e2ee.WSOpenFrame{
			Path: "/gateway/events",
			Headers: map[string]string{
				"Cookie":         "agy_dt=" + devTok,
				"Origin":         "https://evil.example",
				"Sec-Fetch-Site": "cross-site",
			},
		})
		defer conn.Close()

		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		_, encFrame, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read cookie-auth /gateway/events hello: %v", err)
		}
		plain, err := e2ee.Decrypt(key, encFrame, e2ee.FrameAAD(devID, "ws-s2c"))
		if err != nil {
			t.Fatalf("decrypt cookie-auth hello: %v", err)
		}
		if len(plain) < 1 || !strings.Contains(string(plain[1:]), `"type":"hello"`) {
			t.Fatalf("expected hello frame for cookie-auth E2EE WS, got %q", string(plain))
		}
	})

	// 4. Direct (non-E2EE) browser requests with Mozilla/ UA and missing Origin MUST STILL be rejected with 403.
	t.Run("direct_browser_missing_origin_still_rejected_403", func(t *testing.T) {
		for _, path := range []string{"/connect-websocket", "/gateway/events"} {
			directURL := "ws" + strings.TrimPrefix(localSrv.URL, "http") + path
			hdr := http.Header{
				"Authorization": []string{"Bearer " + devTok},
				"User-Agent":    []string{browserUA},
			}
			c, resp, err := websocket.DefaultDialer.Dial(directURL, hdr)
			if c != nil {
				_ = c.Close()
			}
			if resp != nil && resp.Body != nil {
				_ = resp.Body.Close()
			}
			if err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
				status := 0
				if resp != nil {
					status = resp.StatusCode
				}
				t.Fatalf("direct browser without Origin on %s: got status=%d err=%v, want 403", path, status, err)
			}
		}
	})

	// 5. Direct (non-E2EE) browser requests with untrusted Origin MUST STILL be rejected with 403.
	t.Run("direct_browser_untrusted_origin_still_rejected_403", func(t *testing.T) {
		for _, path := range []string{"/connect-websocket", "/gateway/events"} {
			directURL := "ws" + strings.TrimPrefix(localSrv.URL, "http") + path
			hdr := http.Header{
				"Authorization": []string{"Bearer " + devTok},
				"User-Agent":    []string{browserUA},
				"Origin":        []string{"https://evil.example"},
			}
			c, resp, err := websocket.DefaultDialer.Dial(directURL, hdr)
			if c != nil {
				_ = c.Close()
			}
			if resp != nil && resp.Body != nil {
				_ = resp.Body.Close()
			}
			if err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
				status := 0
				if resp != nil {
					status = resp.StatusCode
				}
				t.Fatalf("direct browser with untrusted Origin on %s: got status=%d err=%v, want 403", path, status, err)
			}
		}
	})

	// 6. IPv6 loopback [::1] LocalWSAddr E2EE browser WS succeeds when host supports IPv6 loopback.
	t.Run("e2ee_browser_ipv6_loopback", func(t *testing.T) {
		ln6, err := net.Listen("tcp6", "[::1]:0")
		if err != nil {
			t.Skipf("IPv6 loopback unavailable in this test environment: %v", err)
		}
		srv6 := &http.Server{Handler: router}
		go func() { _ = srv6.Serve(ln6) }()
		defer srv6.Close()

		prevAddr := localWSAddr
		localWSAddr = ln6.Addr().String()
		defer func() { localWSAddr = prevAddr }()

		conn := dialE2EEBrowser(t, e2ee.WSOpenFrame{
			Path:    "/gateway/events",
			Headers: map[string]string{"Authorization": "Bearer " + devTok},
		})
		defer conn.Close()

		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		_, encFrame, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("IPv6 loopback E2EE browser WS failed: %v", err)
		}
		plain, err := e2ee.Decrypt(key, encFrame, e2ee.FrameAAD(devID, "ws-s2c"))
		if err != nil {
			t.Fatalf("decrypt IPv6 hello: %v", err)
		}
		if len(plain) < 1 || !strings.Contains(string(plain[1:]), `"type":"hello"`) {
			t.Fatalf("expected hello frame over IPv6 loopback, got %q", string(plain))
		}
	})
}

func TestDesktopRelayShell_UpstreamStartingNoFlickerContract(t *testing.T) {
	allLangs := []string{
		i18n.LangZh, i18n.LangZhHant, i18n.LangEn, i18n.LangJa, i18n.LangTr,
		i18n.LangVi, i18n.LangKo, i18n.LangPtBR, i18n.LangRu, i18n.LangEs,
		i18n.LangDe, i18n.LangFr, i18n.LangId, i18n.LangTh, i18n.LangIt,
		i18n.LangPl, i18n.LangAr, i18n.LangUk, i18n.LangHe, i18n.LangMs,
	}
	for _, lang := range allLangs {
		sh := renderDesktopRelayShellHTML(lang)
		wCopy := proxy.DesktopWaitingCopyFor(lang)
		for _, want := range []string{
			`id="waitView"`,
			`id="waitStatusPill"`,
			`id="waitStatusPillText"`,
			`id="launchBtn"`,
			`id="waitNote"`,
			`X-Mgy-Desktop-Status`,
			`"upstream_starting"`,
			`enterWaitView()`,
			`pollWaitStatus`,
			`tryEnterWorkbenchFromWait`,
			`"/gateway/status"`,
			`"/gateway/upstream/launch"`,
			`visibilitychange`,
			`readSafeRedirect`,
			html.EscapeString(wCopy.Badge),
			html.EscapeString(wCopy.Heading),
			html.EscapeString(wCopy.StartDesktop),
		} {
			if !strings.Contains(sh, want) {
				t.Errorf("renderDesktopRelayShellHTML(%q) missing %q", lang, want)
			}
		}

		// Ensure upstream_starting check in loadDesktopWorkbench happens BEFORE document.write.
		loadFnIdx := strings.Index(sh, "async function loadDesktopWorkbench()")
		if loadFnIdx < 0 {
			t.Fatalf("renderDesktopRelayShellHTML(%q) missing loadDesktopWorkbench()", lang)
		}
		loadFnBody := sh[loadFnIdx:]
		chkIdx := strings.Index(loadFnBody, `desktopStatus === "upstream_starting"`)
		docWriteIdx := strings.Index(loadFnBody, "document.write(")
		if chkIdx < 0 || docWriteIdx < 0 || chkIdx > docWriteIdx {
			t.Fatalf("renderDesktopRelayShellHTML(%q) must intercept upstream_starting before document.write (chk=%d, write=%d)", lang, chkIdx, docWriteIdx)
		}
	}
}
