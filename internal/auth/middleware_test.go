package auth

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAuthMiddleware_And_Handler(t *testing.T) {
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "")
	tempDir := t.TempDir()
	storePath := filepath.Join(tempDir, "auth_store.json")
	store, err := NewAuthStore(storePath)
	if err != nil {
		t.Fatalf("failed to create auth store: %v", err)
	}

	pm := NewPairingManager()
	authHandler := NewAuthHandler(store, pm, "mac.local", 58900, false)

	// Setup a dummy protected handler wrapped in AuthMiddleware
	protectedHit := false
	protectedHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		protectedHit = true
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/auth/pair", authHandler.HandlePair)
	mux.HandleFunc("/api/v1/devices", authHandler.HandleDevices)
	mux.HandleFunc("/api/v1/devices/", authHandler.HandleDevices)
	mux.Handle("/codeium.cascade.test", protectedHandler)

	wrappedRouter := AuthMiddleware(store, mux)

	// 1. Access protected route without token -> 401
	req1 := httptest.NewRequest(http.MethodGet, "/codeium.cascade.test", nil)
	rr1 := httptest.NewRecorder()
	wrappedRouter.ServeHTTP(rr1, req1)
	if rr1.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr1.Code)
	}

	// 2. Generate pairing code and pair
	session, err := pm.GenerateSession(5 * time.Minute)
	if err != nil {
		t.Fatalf("failed to generate session: %v", err)
	}

	pairBody, _ := json.Marshal(PairRequest{
		PairingCode: session.Code,
		DeviceName:  "Test Phone",
		Platform:    "ios",
	})
	pairReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/pair", bytes.NewReader(pairBody))
	pairReq.Header.Set("Content-Type", "application/json")
	pairRR := httptest.NewRecorder()
	wrappedRouter.ServeHTTP(pairRR, pairReq)

	if pairRR.Code != http.StatusOK {
		t.Fatalf("expected 200 from pair, got %d (body: %s)", pairRR.Code, pairRR.Body.String())
	}

	var pairResp PairResponse
	if err := json.NewDecoder(pairRR.Body).Decode(&pairResp); err != nil {
		t.Fatalf("failed to parse pair response: %v", err)
	}
	if pairResp.DeviceToken == "" || pairResp.DeviceID == "" {
		t.Fatalf("empty token or device id in response: %+v", pairResp)
	}

	// 3. Re-using pairing code should fail
	pairReq2 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/pair", bytes.NewReader(pairBody))
	pairReq2.Header.Set("Content-Type", "application/json")
	pairRR2 := httptest.NewRecorder()
	wrappedRouter.ServeHTTP(pairRR2, pairReq2)
	if pairRR2.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on re-used code, got %d", pairRR2.Code)
	}

	// 4. Access protected route with Bearer Header -> 200
	req2 := httptest.NewRequest(http.MethodGet, "/codeium.cascade.test", nil)
	req2.Header.Set("Authorization", "Bearer "+pairResp.DeviceToken)
	rr2 := httptest.NewRecorder()
	wrappedRouter.ServeHTTP(rr2, req2)
	if rr2.Code != http.StatusOK {
		t.Fatalf("expected 200 with Bearer token, got %d", rr2.Code)
	}
	if !protectedHit {
		t.Errorf("expected protected handler to be hit")
	}

	// 5. Access with Query Param on standard API endpoint -> 401 Unauthorized (CWE-598 mitigation)
	req3 := httptest.NewRequest(http.MethodGet, "/codeium.cascade.test?auth_token="+pairResp.DeviceToken, nil)
	rr3 := httptest.NewRecorder()
	wrappedRouter.ServeHTTP(rr3, req3)
	if rr3.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for query token on standard HTTP endpoint, got %d", rr3.Code)
	}

	// 5b. Spoofed Upgrade: websocket header on non-WS endpoint must be rejected (401),
	// while genuine WebSocket routes (/gateway/events, /gateway/sidecar-ui/* with Upgrade) succeed.
	reqSpoofWS := httptest.NewRequest(http.MethodGet, "/codeium.cascade.test?auth_token="+pairResp.DeviceToken, nil)
	reqSpoofWS.Header.Set("Upgrade", "websocket")
	rrSpoofWS := httptest.NewRecorder()
	wrappedRouter.ServeHTTP(rrSpoofWS, reqSpoofWS)
	if rrSpoofWS.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for query token with spoofed Upgrade header on non-WS route, got %d", rrSpoofWS.Code)
	}

	mux.HandleFunc("/gateway/events", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	reqWS := httptest.NewRequest(http.MethodGet, "/gateway/events?auth_token="+pairResp.DeviceToken, nil)
	reqWS.Header.Set("Upgrade", "websocket")
	rrWS := httptest.NewRecorder()
	wrappedRouter.ServeHTTP(rrWS, reqWS)
	if rrWS.Code != http.StatusOK {
		t.Fatalf("expected 200 for query token on genuine WebSocket route, got %d", rrWS.Code)
	}

	// 5c. Access with Query Param on /connect-websocket -> 200 OK
	mux.HandleFunc("/connect-websocket", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	reqWSConnect := httptest.NewRequest(http.MethodGet, "/connect-websocket?token="+pairResp.DeviceToken, nil)
	rrWSConnect := httptest.NewRecorder()
	wrappedRouter.ServeHTTP(rrWSConnect, reqWSConnect)
	if rrWSConnect.Code != http.StatusOK {
		t.Fatalf("expected 200 for query token on /connect-websocket, got %d", rrWSConnect.Code)
	}

	// 6. Public health probe (/healthz) without token -> 200
	healthHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok"}`))
	})
	mux.Handle("/healthz", healthHandler)
	reqHealth := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rrHealth := httptest.NewRecorder()
	wrappedRouter.ServeHTTP(rrHealth, reqHealth)
	if rrHealth.Code != http.StatusOK {
		t.Fatalf("expected 200 for whitelisted /healthz, got %d", rrHealth.Code)
	}

	// 6b. /gateway/status is no longer public
	mux.Handle("/gateway/status", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok"}`))
	}))
	reqStatus := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
	reqStatus.RemoteAddr = "192.168.1.50:12345"
	reqStatus.Host = "127.0.0.1:58900"
	rrStatus := httptest.NewRecorder()
	wrappedRouter.ServeHTTP(rrStatus, reqStatus)
	if rrStatus.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated /gateway/status, got %d", rrStatus.Code)
	}

	// 7. Device list via Loopback
	reqList := httptest.NewRequest(http.MethodGet, "/api/v1/devices", nil)
	reqList.RemoteAddr = "127.0.0.1:12345"
	reqList.Host = "127.0.0.1:58900"
	rrList := httptest.NewRecorder()
	wrappedRouter.ServeHTTP(rrList, reqList)
	if rrList.Code != http.StatusOK {
		t.Fatalf("expected 200 from devices list, got %d", rrList.Code)
	}

	var devices []PairedDevice
	if err := json.NewDecoder(rrList.Body).Decode(&devices); err != nil {
		t.Fatalf("failed to decode devices: %v", err)
	}
	if len(devices) != 1 || devices[0].DeviceID != pairResp.DeviceID {
		t.Fatalf("expected 1 device with id %s, got %+v", pairResp.DeviceID, devices)
	}

	// 8. Delete device
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/v1/devices/"+pairResp.DeviceID, nil)
	reqDel.RemoteAddr = "127.0.0.1:12345"
	reqDel.Host = "127.0.0.1:58900"
	rrDel := httptest.NewRecorder()
	wrappedRouter.ServeHTTP(rrDel, reqDel)
	if rrDel.Code != http.StatusOK {
		t.Fatalf("expected 200 on delete, got %d", rrDel.Code)
	}

	// 9. Token revoked after delete -> 401
	reqRevoked := httptest.NewRequest(http.MethodGet, "/codeium.cascade.test", nil)
	reqRevoked.Header.Set("Authorization", "Bearer "+pairResp.DeviceToken)
	rrRevoked := httptest.NewRecorder()
	wrappedRouter.ServeHTTP(rrRevoked, reqRevoked)
	if rrRevoked.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after revocation, got %d", rrRevoked.Code)
	}
}

func TestIsWhitelistedPath(t *testing.T) {
	tests := []struct {
		path     string
		expected bool
	}{
		{"/", true},
		{"/index.html", true},
		{"/desktop", true},
		{"/pwa", true},
		{"/web/index.html", true},
		{"/icons/icon.png", true},
		{"/main.js", true},
		{"/jetbox.css", true},
		{"/compiled_tailwind.css", true},
		{"/prism_bundle.js", true},
		{"/diff_worker.js", true},
		{"/audio_processor.js", true},
		{"/icon.png", true},
		{"/symbols-icons/file.svg", true},
		{"/gateway/status", false},
		{"/healthz", true},
		{"/readyz", true},
		{"/gateway/cascade/touch", false},
		{"/gateway/cascade/invalidate", false},
		{"/api/v1/auth/pair", true},
		{"/api/v1/auth/session", true},
		{"/api/v1/auth/logout", true},
		{"/api/v1/auth/ws-ticket", true},
		{"/api/v1/devices", true},
		{"/api/v1/devices/", true},
		{"/api/v1/devices/dev-123", true},
		// Paths that should NOT match (M-5 fix)
		{"/api/v1/auth/fake", false},
		{"/api/v1/auth/bypass", false},
		{"/api/v1/devices_bypass", false},
		{"/api/v1/devices_unauthorized", false},
		{"/codeium.cascade.test", false},
		{"/unknown", false},
	}

	for _, tt := range tests {
		got := IsWhitelistedPath(tt.path)
		if got != tt.expected {
			t.Errorf("IsWhitelistedPath(%q) = %v, expected %v", tt.path, got, tt.expected)
		}
	}
}

func TestAdminAuthorization(t *testing.T) {
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "")
	tempDir := t.TempDir()
	storePath := filepath.Join(tempDir, "auth_store.json")
	store, err := NewAuthStore(storePath)
	if err != nil {
		t.Fatalf("failed to create auth store: %v", err)
	}
	deviceToken := "tok_secret1234567890abcdef"
	dev := PairedDevice{
		DeviceID:   "dev-1",
		DeviceName: "Test Device",
		Platform:   "ios",
		TokenHash:  HashToken(deviceToken),
		CreatedAt:  time.Now(),
		LastSeenAt: time.Now(),
	}
	if err := store.AddDevice(dev); err != nil {
		t.Fatalf("failed to add device: %v", err)
	}

	pm := NewPairingManager()
	authHandler := NewAuthHandler(store, pm, "mac.local", 58900, false)

	// Case 1: Device token does NOT grant admin access
	reqDevToken := httptest.NewRequest(http.MethodGet, "/api/v1/devices", nil)
	reqDevToken.RemoteAddr = "192.168.1.100:12345"
	reqDevToken.Host = "127.0.0.1:58900"
	reqDevToken.Header.Set("Authorization", "Bearer "+deviceToken)
	if authHandler.isAuthorizedAdmin(reqDevToken) {
		t.Errorf("expected device token not to grant admin access")
	}

	// Case 2: Direct loopback without proxy headers grants admin
	reqLoopback := httptest.NewRequest(http.MethodGet, "/api/v1/devices", nil)
	reqLoopback.RemoteAddr = "127.0.0.1:12345"
	reqLoopback.Host = "127.0.0.1:58900"
	if !authHandler.isAuthorizedAdmin(reqLoopback) {
		t.Errorf("expected loopback to grant admin when no proxy headers present")
	}

	// Case 3: Loopback with X-Forwarded-For should be rejected
	reqProxyXFF := httptest.NewRequest(http.MethodGet, "/api/v1/devices", nil)
	reqProxyXFF.RemoteAddr = "127.0.0.1:12345"
	reqProxyXFF.Host = "127.0.0.1:58900"
	reqProxyXFF.Header.Set("X-Forwarded-For", "203.0.113.195")
	if authHandler.isAuthorizedAdmin(reqProxyXFF) {
		t.Errorf("expected loopback with X-Forwarded-For to be rejected")
	}

	// Case 4: Loopback with X-Real-IP should be rejected
	reqProxyRealIP := httptest.NewRequest(http.MethodGet, "/api/v1/devices", nil)
	reqProxyRealIP.RemoteAddr = "127.0.0.1:12345"
	reqProxyRealIP.Host = "127.0.0.1:58900"
	reqProxyRealIP.Header.Set("X-Real-IP", "203.0.113.195")
	if authHandler.isAuthorizedAdmin(reqProxyRealIP) {
		t.Errorf("expected loopback with X-Real-IP to be rejected")
	}

	// Case 5: MULTIGRAVITY_ADMIN_TOKEN via Bearer header
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "secret-admin-123")
	reqAdminBearer := httptest.NewRequest(http.MethodGet, "/api/v1/devices", nil)
	reqAdminBearer.RemoteAddr = "192.168.1.100:12345"
	reqAdminBearer.Host = "127.0.0.1:58900"
	reqAdminBearer.Header.Set("Authorization", "Bearer secret-admin-123")
	if !authHandler.isAuthorizedAdmin(reqAdminBearer) {
		t.Errorf("expected MULTIGRAVITY_ADMIN_TOKEN via Bearer header to be authorized")
	}

	// Case 6: MULTIGRAVITY_ADMIN_TOKEN via query param is rejected (leaks in logs/Referer)
	reqAdminQuery := httptest.NewRequest(http.MethodGet, "/api/v1/devices?admin_token=secret-admin-123", nil)
	reqAdminQuery.RemoteAddr = "192.168.1.100:12345"
	reqAdminQuery.Host = "127.0.0.1:58900"
	if authHandler.isAuthorizedAdmin(reqAdminQuery) {
		t.Errorf("expected MULTIGRAVITY_ADMIN_TOKEN via query parameter to be rejected")
	}

	// Case 7: Invalid MULTIGRAVITY_ADMIN_TOKEN
	reqAdminBad := httptest.NewRequest(http.MethodGet, "/api/v1/devices", nil)
	reqAdminBad.RemoteAddr = "192.168.1.100:12345"
	reqAdminBad.Host = "127.0.0.1:58900"
	reqAdminBad.Header.Set("Authorization", "Bearer wrong-token")
	if authHandler.isAuthorizedAdmin(reqAdminBad) {
		t.Errorf("expected invalid admin token to be rejected")
	}

	// Case 8: MULTIGRAVITY_ADMIN_TOKEN configured — loopback fallback is disabled
	reqLoopbackWithAdminEnv := httptest.NewRequest(http.MethodGet, "/api/v1/devices", nil)
	reqLoopbackWithAdminEnv.RemoteAddr = "127.0.0.1:12345"
	reqLoopbackWithAdminEnv.Host = "127.0.0.1:58900"
	if authHandler.isAuthorizedAdmin(reqLoopbackWithAdminEnv) {
		t.Errorf("expected loopback fallback to be disabled when MULTIGRAVITY_ADMIN_TOKEN is set")
	}
}

func TestAdminAuthorization_TunnelDisablesLoopback(t *testing.T) {
	tempDir := t.TempDir()
	store, err := NewAuthStore(filepath.Join(tempDir, "auth_store.json"))
	if err != nil {
		t.Fatalf("failed to create auth store: %v", err)
	}
	pm := NewPairingManager()
	authHandler := NewAuthHandler(store, pm, "127.0.0.1", 58900, false)
	authHandler.SetAuthPolicy(AuthPolicy{TunnelEnabled: true, ListenLoopback: true})

	reqLoopback := httptest.NewRequest(http.MethodPost, "/api/v1/auth/session", nil)
	reqLoopback.RemoteAddr = "127.0.0.1:12345"
	reqLoopback.Host = "127.0.0.1:58900"
	if authHandler.isAuthorizedAdmin(reqLoopback) {
		t.Errorf("expected loopback admin to be denied when tunnel is enabled")
	}

	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "frp-admin-token")
	reqWithToken := httptest.NewRequest(http.MethodPost, "/api/v1/auth/session", nil)
	reqWithToken.RemoteAddr = "127.0.0.1:12345"
	reqWithToken.Host = "127.0.0.1:58900"
	reqWithToken.Header.Set("Authorization", "Bearer frp-admin-token")
	if !authHandler.isAuthorizedAdmin(reqWithToken) {
		t.Errorf("expected MULTIGRAVITY_ADMIN_TOKEN bearer to work even when tunnel is enabled")
	}
}

func TestNewPairingSessionMethodNotAllowed(t *testing.T) {
	tempDir := t.TempDir()
	store, err := NewAuthStore(filepath.Join(tempDir, "auth_store.json"))
	if err != nil {
		t.Fatalf("failed to create auth store: %v", err)
	}
	pm := NewPairingManager()
	authHandler := NewAuthHandler(store, pm, "127.0.0.1", 58900, false)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/session", nil)
	req.RemoteAddr = "127.0.0.1:1"
	req.Host = "127.0.0.1:58900"
	rr := httptest.NewRecorder()
	authHandler.HandleNewPairingSession(rr, req)
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for GET /api/v1/auth/session, got %d", rr.Code)
	}
}

func TestAuthDisabledIgnoredWhenTunnelEnabled(t *testing.T) {
	t.Setenv("AUTH_DISABLED", "1")
	tempDir := t.TempDir()
	store, err := NewAuthStore(filepath.Join(tempDir, "auth_store.json"))
	if err != nil {
		t.Fatalf("failed to create auth store: %v", err)
	}

	hit := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit = true
		w.WriteHeader(http.StatusOK)
	})
	wrapped := AuthMiddlewareWithPolicy(store, next, AuthPolicy{TunnelEnabled: true, ListenLoopback: true})

	// Cloudflare tunnel request (forwarded to loopback with CF headers) must be rejected
	req := httptest.NewRequest(http.MethodGet, "/api/secret", nil)
	req.RemoteAddr = "127.0.0.1:9"
	req.Host = "127.0.0.1:58900"
	req.Header.Set("CF-Connecting-IP", "203.0.113.195")
	rr := httptest.NewRecorder()
	wrapped.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when AUTH_DISABLED is ignored due to tunnel, got %d", rr.Code)
	}
	if hit {
		t.Fatalf("protected handler must not run")
	}

	// Genuine localhost (no Cloudflare headers) is auto-authorized
	hit = false
	reqLocal := httptest.NewRequest(http.MethodGet, "/api/secret", nil)
	reqLocal.RemoteAddr = "127.0.0.1:9"
	reqLocal.Host = "127.0.0.1:58900"
	rrLocal := httptest.NewRecorder()
	wrapped.ServeHTTP(rrLocal, reqLocal)
	if rrLocal.Code != http.StatusOK {
		t.Fatalf("expected 200 for genuine loopback request, got %d", rrLocal.Code)
	}
	if !hit {
		t.Fatalf("genuine loopback handler must run")
	}
}

func TestAuthMiddleware_TrustLANPolicy(t *testing.T) {
	tempDir := t.TempDir()
	store, err := NewAuthStore(filepath.Join(tempDir, "auth_store.json"))
	if err != nil {
		t.Fatalf("failed to create auth store: %v", err)
	}

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	// 1. TrustLAN = false (default): LAN request must be 401
	wrappedStrict := AuthMiddlewareWithPolicy(store, next, AuthPolicy{TrustLAN: false})
	reqLAN := httptest.NewRequest(http.MethodGet, "/api/secret", nil)
	reqLAN.RemoteAddr = "192.168.1.100:12345"
	reqLAN.Host = "127.0.0.1:58900"
	rr1 := httptest.NewRecorder()
	wrappedStrict.ServeHTTP(rr1, reqLAN)
	if rr1.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for LAN request when TrustLAN=false, got %d", rr1.Code)
	}

	// 2. TrustLAN = true: genuine LAN request must be 200
	wrappedTrust := AuthMiddlewareWithPolicy(store, next, AuthPolicy{TrustLAN: true})
	rr2 := httptest.NewRecorder()
	wrappedTrust.ServeHTTP(rr2, reqLAN)
	if rr2.Code != http.StatusOK {
		t.Fatalf("expected 200 for LAN request when TrustLAN=true, got %d", rr2.Code)
	}

	// 3. TrustLAN = true, but request arrives via Cloudflare tunnel (CF-Connecting-IP): must be 401
	reqLANCF := httptest.NewRequest(http.MethodGet, "/api/secret", nil)
	reqLANCF.RemoteAddr = "192.168.1.100:12345"
	reqLANCF.Host = "127.0.0.1:58900"
	reqLANCF.Header.Set("CF-Connecting-IP", "203.0.113.50")
	rr3 := httptest.NewRecorder()
	wrappedTrust.ServeHTTP(rr3, reqLANCF)
	if rr3.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for Cloudflare request even when TrustLAN=true, got %d", rr3.Code)
	}
}

func TestIsListenAddrLoopback(t *testing.T) {
	if IsListenAddrLoopback("") || IsListenAddrLoopback("0.0.0.0") || IsListenAddrLoopback("::") {
		t.Errorf("wildcard/empty listen addrs must not be treated as loopback")
	}
	if !IsListenAddrLoopback("127.0.0.1") || !IsListenAddrLoopback("localhost") || !IsListenAddrLoopback("[::1]") {
		t.Errorf("loopback listen addrs must be detected")
	}
}

func TestSecurityHeadersMiddlewarePermissionsPolicy(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := SecurityHeadersMiddleware(next)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	policy := rr.Header().Get("Permissions-Policy")
	if policy == "" {
		t.Errorf("expected Permissions-Policy header to be present")
	}
	if policy != "camera=(self), microphone=(self), geolocation=()" {
		t.Errorf("unexpected Permissions-Policy: %q", policy)
	}
}

func TestIsQueryTokenDisabled(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DISABLE_QUERY_TOKEN", "")
	if IsQueryTokenDisabled() {
		t.Errorf("expected false when unset")
	}
	t.Setenv("MULTIGRAVITY_DISABLE_QUERY_TOKEN", "1")
	if !IsQueryTokenDisabled() {
		t.Errorf("expected true when set to 1")
	}

	// When disabled, ExtractToken on WS path with query param should return empty
	req := httptest.NewRequest(http.MethodGet, "/connect-websocket?token=some_token", nil)
	if tok := ExtractToken(req); tok != "" {
		t.Errorf("expected empty token when query tokens are disabled, got %q", tok)
	}
}

func TestSecurityHeadersMiddlewareHSTS_SSL(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := SecurityHeadersMiddleware(next)

	// 1. Plain HTTP -> No HSTS
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Header().Get("Strict-Transport-Security") != "" {
		t.Errorf("expected no HSTS on plain HTTP")
	}

	// 2. With X-Forwarded-Proto: https -> HSTS present
	req2 := httptest.NewRequest(http.MethodGet, "/", nil)
	req2.Header.Set("X-Forwarded-Proto", "https")
	rr2 := httptest.NewRecorder()
	handler.ServeHTTP(rr2, req2)
	if rr2.Header().Get("Strict-Transport-Security") == "" {
		t.Errorf("expected HSTS header when X-Forwarded-Proto is https")
	}

	// 3. With TLS connection -> HSTS present
	req3 := httptest.NewRequest(http.MethodGet, "/", nil)
	req3.TLS = &tls.ConnectionState{}
	rr3 := httptest.NewRecorder()
	handler.ServeHTTP(rr3, req3)
	if rr3.Header().Get("Strict-Transport-Security") == "" {
		t.Errorf("expected HSTS header when TLS is active")
	}
}

func TestMaxBytesMiddleware(t *testing.T) {
	// Handler that reads the body
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
			return
		}
		w.WriteHeader(http.StatusOK)
	})

	// Wrap with 100-byte limit
	handler := MaxBytesMiddleware(100, next)

	// Small payload (< 100 bytes) -> 200 OK
	smallReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("small payload"))
	smallRR := httptest.NewRecorder()
	handler.ServeHTTP(smallRR, smallReq)
	if smallRR.Code != http.StatusOK {
		t.Errorf("expected 200 OK for small payload, got %d", smallRR.Code)
	}

	// Large payload (> 100 bytes) -> 413 Request Entity Too Large
	largeReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(strings.Repeat("A", 200)))
	largeRR := httptest.NewRecorder()
	handler.ServeHTTP(largeRR, largeReq)
	if largeRR.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("expected 413 RequestEntityTooLarge for oversized payload, got %d", largeRR.Code)
	}
}

func TestMaxBytesMiddlewareFunc(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
			return
		}
		w.WriteHeader(http.StatusOK)
	})

	handler := MaxBytesMiddlewareFunc(func(r *http.Request) int64 {
		if r.URL.Path == "/api/v1/attachments" {
			return 250
		}
		return 100
	}, next)

	// 200 bytes rejected on regular route (>100)
	req1 := httptest.NewRequest(http.MethodPost, "/api/other", strings.NewReader(strings.Repeat("A", 200)))
	rr1 := httptest.NewRecorder()
	handler.ServeHTTP(rr1, req1)
	if rr1.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("regular route status = %d, want 413", rr1.Code)
	}

	// 200 bytes allowed on attachment route (<=250)
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", strings.NewReader(strings.Repeat("A", 200)))
	rr2 := httptest.NewRecorder()
	handler.ServeHTTP(rr2, req2)
	if rr2.Code != http.StatusOK {
		t.Errorf("attachment route status = %d, want 200", rr2.Code)
	}

	// 300 bytes rejected on attachment route (>250)
	req3 := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", strings.NewReader(strings.Repeat("A", 300)))
	rr3 := httptest.NewRecorder()
	handler.ServeHTTP(rr3, req3)
	if rr3.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized attachment route status = %d, want 413", rr3.Code)
	}
}





func TestRequestAuthorized(t *testing.T) {
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "")
	t.Setenv("MULTIGRAVITY_AUTH_DISABLED", "")
	t.Setenv("AUTH_DISABLED", "")
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth_store.json"))
	if err != nil {
		t.Fatalf("failed to create auth store: %v", err)
	}
	tok := "tok_requestauthorized_0123456789"
	if err := store.AddDevice(PairedDevice{DeviceID: "dev-1", DeviceName: "t", Platform: "pwa", TokenHash: HashToken(tok), CreatedAt: time.Now(), LastSeenAt: time.Now()}); err != nil {
		t.Fatalf("failed to add device: %v", err)
	}
	h := NewAuthHandler(store, NewPairingManager(), "mac.local", 58900, false)

	mk := func(remote string, mutate func(*http.Request)) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = remote
		r.Host = "127.0.0.1:58900"
		if mutate != nil {
			mutate(r)
		}
		return r
	}
	cf := func(r *http.Request) { r.Header.Set("CF-Ray", "abc") }

	if !h.RequestAuthorized(mk("127.0.0.1:1000", nil)) {
		t.Error("loopback must be authorized")
	}
	if h.RequestAuthorized(mk("127.0.0.1:1000", cf)) {
		t.Error("tunnelled request without a token must not be authorized")
	}
	if h.RequestAuthorized(mk("192.168.1.20:1000", nil)) {
		t.Error("LAN without TrustLAN and without token must not be authorized")
	}
	if h.RequestAuthorized(mk("8.8.8.8:1000", nil)) {
		t.Error("public address without token must not be authorized")
	}
	withCookie := func(r *http.Request) { r.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: tok}) }
	if !h.RequestAuthorized(mk("8.8.8.8:1000", withCookie)) {
		t.Error("paired device cookie must be authorized")
	}
	badCookie := func(r *http.Request) { r.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: "nope"}) }
	if h.RequestAuthorized(mk("8.8.8.8:1000", badCookie)) {
		t.Error("unknown cookie must not be authorized")
	}

	h.SetAuthPolicy(AuthPolicy{TrustLAN: true})
	if !h.RequestAuthorized(mk("192.168.1.20:1000", nil)) {
		t.Error("LAN must be authorized when TrustLAN is on")
	}
	if h.RequestAuthorized(mk("192.168.1.20:1000", cf)) {
		t.Error("TrustLAN must not apply to tunnelled requests")
	}
}

func TestHandlePair_DeviceKeyDedupeAndCookieSecure(t *testing.T) {
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "")
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth_store.json"))
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	pm := NewPairingManager()
	// ssl=true mimics a gateway whose primary endpoint is the HTTPS tunnel.
	h := NewAuthHandler(store, pm, "mac.local", 58900, true)

	pair := func(key string, mutate func(*http.Request)) (PairResponse, *http.Response) {
		code, err := pm.GenerateSession(5 * time.Minute)
		if err != nil {
			t.Fatalf("session: %v", err)
		}
		body, _ := json.Marshal(PairRequest{PairingCode: code.Code, DeviceName: "Web Browser (Desktop)", Platform: "web", DeviceKey: key})
		r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/pair", bytes.NewReader(body))
		r.RemoteAddr = "192.168.50.9:5555"
		r.Host = "127.0.0.1:58900"
		if mutate != nil {
			mutate(r)
		}
		rr := httptest.NewRecorder()
		h.HandlePair(rr, r)
		res := rr.Result()
		var pr PairResponse
		_ = json.NewDecoder(res.Body).Decode(&pr)
		return pr, res
	}

	key := "0123456789abcdef-test-key"
	first, res := pair(key, nil)
	for _, c := range res.Cookies() {
		if c.Name == DeviceCookieName && c.Secure {
			t.Error("cookie must not be Secure for plain-HTTP LAN requests")
		}
	}
	second, _ := pair(key, nil)
	if first.DeviceID == "" || first.DeviceID != second.DeviceID {
		t.Errorf("re-pair with same key must keep device id: %q vs %q", first.DeviceID, second.DeviceID)
	}
	if n := len(store.ListDevices()); n != 1 {
		t.Errorf("expected 1 device, got %d", n)
	}
	if _, ok := store.ValidateToken(first.DeviceToken); ok {
		t.Error("old token must be revoked after re-pair")
	}
	if _, ok := store.ValidateToken(second.DeviceToken); !ok {
		t.Error("new token must be valid")
	}

	_, res = pair("", func(r *http.Request) { r.Header.Set("X-Forwarded-Proto", "https") })
	secure := false
	for _, c := range res.Cookies() {
		if c.Name == DeviceCookieName {
			secure = c.Secure
		}
	}
	if !secure {
		t.Error("cookie must be Secure when the request came over HTTPS")
	}
}

func TestCookieMutationCSRFAndLogout(t *testing.T) {
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth_store.json"))
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	devToken := "web-cookie-session-token-12345"
	if err := store.AddDevice(PairedDevice{
		DeviceID:   "dev-web-csrf",
		DeviceName: "Safari",
		Platform:   "web",
		TokenHash:  HashToken(devToken),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	h := NewAuthHandler(store, NewPairingManager(), "127.0.0.1", 58900, false)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/auth/logout", h.HandleLogout)
	mux.HandleFunc("POST /gateway/cascade/touch", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	router := AuthMiddlewareWithPolicy(store, mux, AuthPolicy{})

	// 1. Cross-site cookie POST to mutation endpoint must be blocked with 403 (SEC-08)
	crossReq := httptest.NewRequest(http.MethodPost, "/gateway/cascade/touch", nil)
	crossReq.Host = "gw.example.com"
	crossReq.Header.Set("Origin", "https://evil.example.com")
	crossReq.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: devToken})
	crossRR := httptest.NewRecorder()
	router.ServeHTTP(crossRR, crossReq)
	if crossRR.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for cross-site cookie POST, got %d", crossRR.Code)
	}

	// 2. Same-origin cookie POST must succeed
	sameReq := httptest.NewRequest(http.MethodPost, "/gateway/cascade/touch", nil)
	sameReq.Host = "gw.example.com"
	sameReq.Header.Set("Origin", "https://gw.example.com")
	sameReq.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: devToken})
	sameRR := httptest.NewRecorder()
	router.ServeHTTP(sameRR, sameReq)
	if sameRR.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for same-origin cookie POST, got %d", sameRR.Code)
	}

	// 3. Cross-site logout attempt must be rejected without revoking device token
	crossLogout := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	crossLogout.Host = "gw.example.com"
	crossLogout.Header.Set("Sec-Fetch-Site", "cross-site")
	crossLogout.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: devToken})
	crossLogoutRR := httptest.NewRecorder()
	router.ServeHTTP(crossLogoutRR, crossLogout)
	if crossLogoutRR.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-site logout, got %d", crossLogoutRR.Code)
	}
	if _, ok := store.ValidateToken(devToken); !ok {
		t.Fatal("device token must remain valid after blocked cross-site logout")
	}

	// 4. Legitimate same-origin logout revokes token in AuthStore and clears agy_dt cookie
	logoutReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	logoutReq.Host = "gw.example.com"
	logoutReq.Header.Set("Origin", "https://gw.example.com")
	logoutReq.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: devToken})
	logoutRR := httptest.NewRecorder()
	router.ServeHTTP(logoutRR, logoutReq)
	if logoutRR.Code != http.StatusOK {
		t.Fatalf("expected 200 for legitimate logout, got %d", logoutRR.Code)
	}
	if _, ok := store.ValidateToken(devToken); ok {
		t.Error("expected device token to be revoked in AuthStore after logout")
	}
	cleared := false
	for _, c := range logoutRR.Result().Cookies() {
		if c.Name == DeviceCookieName && c.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Error("expected agy_dt cookie to be cleared (MaxAge < 0) on logout")
	}
}

func TestReverseProxyCannotBypassLoopbackOrLeakAdminCookie(t *testing.T) {
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "top-secret-admin-token-999")
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth_store.json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)

	router := AuthMiddlewareWithPolicy(store, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), AuthPolicy{ListenLoopback: true})

	// 1. Reverse-proxied requests from 127.0.0.1 MUST be rejected (CRIT-01)
	for _, hdr := range []struct{ k, v string }{
		{"X-Forwarded-For", "203.0.113.88"},
		{"X-Real-IP", "203.0.113.88"},
		{"X-Forwarded-Proto", "https"},
		{"Forwarded", "for=203.0.113.88;proto=https"},
		{"X-Forwarded-Host", "mgy.example.com"},
	} {
		req := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
		req.RemoteAddr = "127.0.0.1:50000"
		req.Host = "127.0.0.1:58900"
		req.Header.Set(hdr.k, hdr.v)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("header %s=%s bypassed auth on loopback: status=%d", hdr.k, hdr.v, rr.Code)
		}
		if strings.Contains(rr.Header().Get("Set-Cookie"), "top-secret-admin-token-999") {
			t.Fatalf("header %s=%s leaked admin token in Set-Cookie!", hdr.k, hdr.v)
		}
	}

	// 2. Genuine loopback succeeds without leaking MULTIGRAVITY_ADMIN_TOKEN into cookies (CRIT-01)
	localReq := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
	localReq.RemoteAddr = "127.0.0.1:50001"
	localReq.Host = "127.0.0.1:58900"
	localRR := httptest.NewRecorder()
	router.ServeHTTP(localRR, localReq)
	if localRR.Code != http.StatusOK {
		t.Fatalf("expected 200 for genuine loopback, got %d", localRR.Code)
	}
	for _, c := range localRR.Result().Cookies() {
		if c.Name == DeviceCookieName {
			t.Fatalf("genuine loopback must not write MULTIGRAVITY_ADMIN_TOKEN into %s cookie", DeviceCookieName)
		}
	}
}

func TestCookieWSOriginCheckBlocksSiblingSubdomainCSWSH(t *testing.T) {
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth_store.json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)

	devToken := "tok_paired_ws_cookie_client"
	if err := store.AddDevice(PairedDevice{
		DeviceID:   "dev-ws",
		DeviceName: "Web",
		Platform:   "web",
		TokenHash:  HashToken(devToken),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	router := AuthMiddlewareWithPolicy(store, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), AuthPolicy{TunnelEnabled: true})

	// 1. Sibling *.jiuge.space subdomain CSWSH with Cookie must get 403 Forbidden (HIGH-01)
	evilWS := httptest.NewRequest(http.MethodGet, "/gateway/terminal/stream?terminalId=1", nil)
	evilWS.RemoteAddr = "127.0.0.1:40000"
	evilWS.Host = "victim89.jiuge.space"
	evilWS.Header.Set("CF-Ray", "testray")
	evilWS.Header.Set("CF-Connecting-IP", "198.51.100.20")
	evilWS.Header.Set("Upgrade", "websocket")
	evilWS.Header.Set("Origin", "https://evil1234.jiuge.space")
	evilWS.Header.Set("Sec-Fetch-Site", "same-site")
	evilWS.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: devToken})
	evilRR := httptest.NewRecorder()
	router.ServeHTTP(evilRR, evilWS)
	if evilRR.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for sibling-subdomain cookie CSWSH, got %d", evilRR.Code)
	}

	// 2. Legitimate same-origin WS with Cookie succeeds
	okWS := httptest.NewRequest(http.MethodGet, "/gateway/terminal/stream?terminalId=1", nil)
	okWS.RemoteAddr = "127.0.0.1:40000"
	okWS.Host = "victim89.jiuge.space"
	okWS.Header.Set("CF-Ray", "testray")
	okWS.Header.Set("CF-Connecting-IP", "198.51.100.21")
	okWS.Header.Set("Upgrade", "websocket")
	okWS.Header.Set("Origin", "https://victim89.jiuge.space")
	okWS.Header.Set("Sec-Fetch-Site", "same-origin")
	okWS.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: devToken})
	okRR := httptest.NewRecorder()
	router.ServeHTTP(okRR, okWS)
	if okRR.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for same-origin cookie WS, got %d", okRR.Code)
	}
}

func TestIsWhitelistedPath_DesktopBundleStaticAsset(t *testing.T) {
	if !IsWhitelistedPath("/gateway/desktop-bundle.js") {
		t.Fatal("expected /gateway/desktop-bundle.js to be whitelisted for E2EE relay Desktop Web loading")
	}
	if IsWhitelistedPath("/gateway/status") {
		t.Fatal("expected /gateway/status to remain authenticated")
	}
	if IsWhitelistedPath("/api/v1/devices/a/b/c") {
		t.Fatal("expected multi-segment /api/v1/devices/a/b/c NOT to be whitelisted")
	}
}

func TestIsWhitelistedRequest_MethodAndPathEnforcement(t *testing.T) {
	cases := []struct {
		method string
		path   string
		want   bool
	}{
		// Static web assets & public probes: GET/HEAD only
		{http.MethodGet, "/", true},
		{http.MethodHead, "/", true},
		{http.MethodPost, "/", false},
		{http.MethodGet, "/c/abc-123", true},
		{http.MethodHead, "/c/abc-123", true},
		{http.MethodGet, "/settings", true},
		{http.MethodHead, "/settings", true},
		{http.MethodPost, "/settings", false},
		{http.MethodGet, "/customizations/plugins/my-plugin", true},
		{http.MethodPost, "/customizations/plugins/my-plugin", false},
		{http.MethodGet, "/sidecars/sc-1", true},
		{http.MethodPost, "/sidecars/sc-1", false},
		{http.MethodPost, "/c/GetAllCascadeTrajectories", false},
		{http.MethodPost, "/c/StartCascade", false},
		{http.MethodPost, "/js/ReadProjects", false},
		{http.MethodPost, "/web/SearchConversations", false},
		{http.MethodPost, "/i18n/GetAllCascadeTrajectories", false},
		{http.MethodPost, "/mgy-i18n/GetAllCascadeTrajectories", false},
		{http.MethodGet, "/mgy-i18n/en.json", true},
		{http.MethodGet, "/i18n/en.json", true},
		{http.MethodGet, "/gateway/desktop-bundle.js", true},
		{http.MethodHead, "/gateway/desktop-bundle.js", true},
		{http.MethodPost, "/gateway/desktop-bundle.js", false},
		{http.MethodGet, "/healthz", true},
		{http.MethodHead, "/healthz", true},
		{http.MethodPost, "/healthz", false},
		{http.MethodGet, "/readyz", true},
		{http.MethodPost, "/readyz", false},
		{http.MethodGet, "/api/v1/version", true},
		{http.MethodPost, "/api/v1/version", false},

		// E2EE transport routes
		{http.MethodPost, "/api/v1/e2ee/rpc", true},
		{http.MethodOptions, "/api/v1/e2ee/rpc", true},
		{http.MethodGet, "/api/v1/e2ee/rpc", false},
		{http.MethodPost, "/api/v1/e2ee/pair", true},
		{http.MethodOptions, "/api/v1/e2ee/pair", true},
		{http.MethodGet, "/api/v1/e2ee/pair", false},
		{http.MethodGet, "/api/v1/e2ee/ws", true},
		{http.MethodPost, "/api/v1/e2ee/ws", false},

		// Auth routes
		{http.MethodPost, "/api/v1/auth/pair", true},
		{http.MethodGet, "/api/v1/auth/pair", false},
		{http.MethodPost, "/api/v1/auth/unpair", true},
		{http.MethodGet, "/api/v1/auth/unpair", false},
		{http.MethodPost, "/api/v1/auth/logout", true},
		{http.MethodGet, "/api/v1/auth/logout", false},
		{http.MethodPost, "/api/v1/auth/session", true},
		{http.MethodGet, "/api/v1/auth/session", false},
		{http.MethodPost, "/api/v1/auth/ws-ticket", true},
		{http.MethodGet, "/api/v1/auth/ws-ticket", false},
		{http.MethodGet, "/api/v1/auth/endpoints", true},
		{http.MethodHead, "/api/v1/auth/endpoints", true},
		{http.MethodPost, "/api/v1/auth/endpoints", false},

		// Device management routes (single-segment tightening + GET/DELETE only)
		{http.MethodGet, "/api/v1/devices", true},
		{http.MethodDelete, "/api/v1/devices", true},
		{http.MethodPost, "/api/v1/devices", false},
		{http.MethodGet, "/api/v1/devices/", true},
		{http.MethodDelete, "/api/v1/devices/", true},
		{http.MethodPost, "/api/v1/devices/", false},
		{http.MethodDelete, "/api/v1/devices/dev-123", true},
		{http.MethodDelete, "/api/v1/devices/all", true},
		{http.MethodGet, "/api/v1/devices/dev-123", false},
		{http.MethodPost, "/api/v1/devices/GetAllCascadeTrajectories", false},
		{http.MethodDelete, "/api/v1/devices/a/b", false},
		{http.MethodPost, "/api/v1/devices/a/b/c", false},

		// Hub registration & pairing routes: POST only
		{http.MethodPost, "/api/v1/hub/register", true},
		{http.MethodGet, "/api/v1/hub/register", false},
		{http.MethodPost, "/api/v1/hub/pair-request", true},
		{http.MethodGet, "/api/v1/hub/pair-request", false},
		{http.MethodPost, "/api/v1/hub/pair-confirm", true},
		{http.MethodGet, "/api/v1/hub/pair-confirm", false},
		{http.MethodPost, "/api/v1/hub/verify", true},
		{http.MethodGet, "/api/v1/hub/verify", false},
	}

	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		if got := IsWhitelistedRequest(req); got != tc.want {
			t.Errorf("IsWhitelistedRequest(%s %s) = %v, want %v", tc.method, tc.path, got, tc.want)
		}
	}
	if IsWhitelistedRequest(nil) {
		t.Error("IsWhitelistedRequest(nil) must return false")
	}
}

func TestAuthMiddleware_EffectiveDisabledAttachesAdminLocalContext(t *testing.T) {
	t.Setenv("AUTH_DISABLED", "1")
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth_store.json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)

	var gotDev *PairedDevice
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		dev, ok := DeviceFromContext(r.Context())
		if !ok || dev == nil {
			http.Error(w, "missing device context", http.StatusInternalServerError)
			return
		}
		gotDev = dev
		w.WriteHeader(http.StatusOK)
	})
	router := AuthMiddlewareWithPolicy(store, next, AuthPolicy{ListenLoopback: true, TunnelEnabled: false})

	// Genuine loopback request gets synthetic admin-local device in context
	req := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
	req.RemoteAddr = "127.0.0.1:54321"
	req.Host = "127.0.0.1:58900"
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 under effective AUTH_DISABLED loopback, got %d (%s)", rr.Code, rr.Body.String())
	}
	if gotDev == nil || gotDev.DeviceID != "admin-local" {
		t.Fatalf("expected synthetic admin-local device in context, got %+v", gotDev)
	}

	// Proxied request from loopback still requires auth
	proxReq := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
	proxReq.RemoteAddr = "127.0.0.1:54321"
	proxReq.Host = "127.0.0.1:58900"
	proxReq.Header.Set("X-Forwarded-For", "203.0.113.10")
	proxRR := httptest.NewRecorder()
	router.ServeHTTP(proxRR, proxReq)
	if proxRR.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for proxied request under AUTH_DISABLED, got %d", proxRR.Code)
	}
}

func TestExtractTokenWithSourceAndCookieWSQueryBypassBlocked(t *testing.T) {
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth_store.json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)

	devToken := "tok_real_device_cookie_ws_12345"
	if err := store.AddDevice(PairedDevice{
		DeviceID:   "dev-ws-cswsh",
		DeviceName: "Web",
		Platform:   "web",
		TokenHash:  HashToken(devToken),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	// 1. Verify ExtractTokenWithSource precedence
	reqAll := httptest.NewRequest(http.MethodGet, "/gateway/terminal/stream?token=qtok", nil)
	reqAll.Header.Set("Authorization", "Bearer btok")
	reqAll.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: "ctok"})
	if tok, src := ExtractTokenWithSource(reqAll); tok != "btok" || src != TokenSourceBearer {
		t.Fatalf("Bearer precedence: got (%q, %v), want (btok, TokenSourceBearer)", tok, src)
	}

	reqCookieAndQuery := httptest.NewRequest(http.MethodGet, "/gateway/terminal/stream?token=junk", nil)
	reqCookieAndQuery.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: devToken})
	if tok, src := ExtractTokenWithSource(reqCookieAndQuery); tok != devToken || src != TokenSourceCookie {
		t.Fatalf("Cookie precedence: got (%q, %v), want (%q, TokenSourceCookie)", tok, src, devToken)
	}

	reqQueryOnly := httptest.NewRequest(http.MethodGet, "/gateway/terminal/stream?token="+devToken, nil)
	if tok, src := ExtractTokenWithSource(reqQueryOnly); tok != devToken || src != TokenSourceQuery {
		t.Fatalf("Query fallback: got (%q, %v), want (%q, TokenSourceQuery)", tok, src, devToken)
	}

	reqQueryNonWS := httptest.NewRequest(http.MethodGet, "/gateway/status?token="+devToken, nil)
	if tok, src := ExtractTokenWithSource(reqQueryNonWS); tok != "" || src != TokenSourceNone {
		t.Fatalf("Query rejected on non-WS: got (%q, %v), want empty", tok, src)
	}

	router := AuthMiddlewareWithPolicy(store, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), AuthPolicy{TunnelEnabled: true})

	// 2. Attack vector (Finding #14): sibling subdomain sends victim's valid Cookie + dummy ?token=junk
	//    or ?auth_token=junk -> MUST still be rejected with 403 Forbidden!
	for _, q := range []string{"token=junk", "auth_token=junk", "token=" + devToken} {
		evilWS := httptest.NewRequest(http.MethodGet, "/gateway/terminal/stream?"+q, nil)
		evilWS.RemoteAddr = "127.0.0.1:40000"
		evilWS.Host = "victim89.jiuge.space"
		evilWS.Header.Set("CF-Ray", "testray")
		evilWS.Header.Set("CF-Connecting-IP", "198.51.100.20")
		evilWS.Header.Set("Upgrade", "websocket")
		evilWS.Header.Set("Origin", "https://evil1234.jiuge.space")
		evilWS.Header.Set("Sec-Fetch-Site", "same-site")
		evilWS.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: devToken})
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, evilWS)
		if rr.Code != http.StatusForbidden {
			t.Fatalf("CSWSH bypass with cookie + ?%s: expected 403 Forbidden, got %d", q, rr.Code)
		}
	}

	// 3. Cross-origin cookie WS with no Origin header + ?token=junk -> MUST be 403 Forbidden
	noOriginWS := httptest.NewRequest(http.MethodGet, "/gateway/terminal/stream?token=junk", nil)
	noOriginWS.RemoteAddr = "127.0.0.1:40000"
	noOriginWS.Host = "victim89.jiuge.space"
	noOriginWS.Header.Set("CF-Ray", "testray")
	noOriginWS.Header.Set("Upgrade", "websocket")
	noOriginWS.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: devToken})
	noOriginRR := httptest.NewRecorder()
	router.ServeHTTP(noOriginRR, noOriginWS)
	if noOriginRR.Code != http.StatusForbidden {
		t.Fatalf("cookie WS missing Origin + ?token=junk: expected 403, got %d", noOriginRR.Code)
	}

	// 4. Legitimate non-cookie query token WS (e.g. legacy native client without Cookie) still works
	nativeQueryWS := httptest.NewRequest(http.MethodGet, "/gateway/terminal/stream?token="+devToken, nil)
	nativeQueryWS.RemoteAddr = "127.0.0.1:40000"
	nativeQueryWS.Host = "victim89.jiuge.space"
	nativeQueryWS.Header.Set("CF-Ray", "testray")
	nativeQueryWS.Header.Set("Upgrade", "websocket")
	nativeQueryRR := httptest.NewRecorder()
	router.ServeHTTP(nativeQueryRR, nativeQueryWS)
	if nativeQueryRR.Code != http.StatusOK {
		t.Fatalf("expected 200 for non-cookie query token WS, got %d", nativeQueryRR.Code)
	}

	// 5. Explicit Authorization: Bearer takes precedence over Cookie and bypasses cookie CSRF/CSWSH check
	bearerWS := httptest.NewRequest(http.MethodGet, "/gateway/terminal/stream", nil)
	bearerWS.RemoteAddr = "127.0.0.1:40000"
	bearerWS.Host = "victim89.jiuge.space"
	bearerWS.Header.Set("CF-Ray", "testray")
	bearerWS.Header.Set("Upgrade", "websocket")
	bearerWS.Header.Set("Authorization", "Bearer "+devToken)
	bearerWS.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: "stale-cookie"})
	bearerRR := httptest.NewRecorder()
	router.ServeHTTP(bearerRR, bearerWS)
	if bearerRR.Code != http.StatusOK {
		t.Fatalf("expected 200 for Bearer-authenticated WS even when Cookie present, got %d", bearerRR.Code)
	}

	// 6. Same-origin cookie WS with extra query param still succeeds
	sameWS := httptest.NewRequest(http.MethodGet, "/gateway/terminal/stream?token=ignored", nil)
	sameWS.RemoteAddr = "127.0.0.1:40000"
	sameWS.Host = "victim89.jiuge.space"
	sameWS.Header.Set("CF-Ray", "testray")
	sameWS.Header.Set("Upgrade", "websocket")
	sameWS.Header.Set("Origin", "https://victim89.jiuge.space")
	sameWS.Header.Set("Sec-Fetch-Site", "same-origin")
	sameWS.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: devToken})
	sameRR := httptest.NewRecorder()
	router.ServeHTTP(sameRR, sameWS)
	if sameRR.Code != http.StatusOK {
		t.Fatalf("expected 200 for same-origin cookie WS, got %d", sameRR.Code)
	}
}

func extractCSPDirective(csp, directive string) string {
	for _, part := range strings.Split(csp, ";") {
		p := strings.TrimSpace(part)
		if p == directive || strings.HasPrefix(p, directive+" ") {
			return p
		}
	}
	return ""
}

func TestSecurityHeadersMiddleware_RouteScopedCSP(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Simulate inner handlers overriding CSP on raw files / artifacts
		if r.URL.Path == "/api/v1/files/raw" || r.URL.Path == "/api/v1/files/zip-entry" || strings.HasPrefix(r.URL.Path, "/static/artifacts/") {
			w.Header().Del("Content-Security-Policy")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
		}
		w.WriteHeader(http.StatusOK)
	})
	handler := SecurityHeadersMiddleware(next)

	macUA := "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	iphoneUA := "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1"
	androidUA := "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36"

	// 1. Strict PWA routes must have script-src 'self' with NO 'unsafe-inline' and NO 'unsafe-eval'
	strictCases := []struct {
		name   string
		target string
		ua     string
		cookie string
	}{
		{"root_default", "/", "", ""},
		{"index_html_default", "/index.html", "", ""},
		{"pair_route", "/pair", macUA, ""},
		{"pwa_route_desktop_ua", "/pwa", macUA, ""},
		{"root_iphone_ua", "/", iphoneUA, ""},
		{"root_android_ua", "/", androidUA, ""},
		{"root_desktop_ua_view_pwa", "/?view=pwa", macUA, ""},
		{"root_desktop_ua_pwa_cookie", "/", macUA, "pwa"},
		{"conversation_mobile_ua", "/c/abc-123", iphoneUA, ""},
		{"api_version", "/api/v1/version", macUA, ""},
		{"pwa_static_js", "/js/boot.js", macUA, ""},
	}

	for _, tc := range strictCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			if tc.ua != "" {
				req.Header.Set("User-Agent", tc.ua)
			}
			if tc.cookie != "" {
				req.AddCookie(&http.Cookie{Name: "agy_view_mode", Value: tc.cookie})
			}
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)

			csp := rr.Header().Get("Content-Security-Policy")
			if csp != StrictPWACSP {
				t.Fatalf("CSP = %q, want StrictPWACSP", csp)
			}
			scriptSrc := extractCSPDirective(csp, "script-src")
			if scriptSrc != "script-src 'self'" {
				t.Errorf("script-src = %q, want %q", scriptSrc, "script-src 'self'")
			}
			if strings.Contains(scriptSrc, "unsafe-inline") || strings.Contains(scriptSrc, "unsafe-eval") {
				t.Errorf("strict route script-src must not allow unsafe-inline or unsafe-eval: %q", scriptSrc)
			}
			if styleSrc := extractCSPDirective(csp, "style-src"); !strings.Contains(styleSrc, "'unsafe-inline'") {
				t.Errorf("style-src must keep 'unsafe-inline' for KaTeX/Mermaid/dynamic CSS vars: %q", styleSrc)
			}
			connectSrc := extractCSPDirective(csp, "connect-src")
			for _, scheme := range []string{"'self'", "https:", "wss:", "http:", "ws:"} {
				if !strings.Contains(connectSrc, scheme) {
					t.Errorf("connect-src missing %s for LAN/relay compatibility: %q", scheme, connectSrc)
				}
			}
			if mediaSrc := extractCSPDirective(csp, "media-src"); !strings.Contains(mediaSrc, "blob:") {
				t.Errorf("media-src missing blob: %q", mediaSrc)
			}
			if frameSrc := extractCSPDirective(csp, "frame-src"); !strings.Contains(frameSrc, "'self'") || !strings.Contains(frameSrc, "blob:") {
				t.Errorf("frame-src must allow 'self' and blob: %q", frameSrc)
			}
			if got := rr.Header().Get("X-Frame-Options"); got != "DENY" {
				t.Errorf("X-Frame-Options = %q, want DENY", got)
			}
		})
	}

	// 2. Desktop Workbench routes must retain Monaco-compatible CSP
	desktopCases := []struct {
		name   string
		target string
		ua     string
		cookie string
	}{
		{"desktop_explicit", "/desktop", "", ""},
		{"desktop_mobile_ua", "/desktop", iphoneUA, ""},
		{"root_view_desktop", "/?view=desktop", iphoneUA, ""},
		{"root_desktop_cookie", "/", iphoneUA, "desktop"},
		{"root_mac_ua", "/", macUA, ""},
		{"desktop_main_js", "/main.js", "", ""},
		{"desktop_diff_worker", "/diff_worker.js", "", ""},
		{"desktop_bundle_js", "/gateway/desktop-bundle.js", "", ""},
	}

	for _, tc := range desktopCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			if tc.ua != "" {
				req.Header.Set("User-Agent", tc.ua)
			}
			if tc.cookie != "" {
				req.AddCookie(&http.Cookie{Name: "agy_view_mode", Value: tc.cookie})
			}
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)

			csp := rr.Header().Get("Content-Security-Policy")
			if csp != DesktopWorkbenchCSP {
				t.Fatalf("CSP = %q, want DesktopWorkbenchCSP", csp)
			}
			scriptSrc := extractCSPDirective(csp, "script-src")
			if !strings.Contains(scriptSrc, "'unsafe-inline'") || !strings.Contains(scriptSrc, "'unsafe-eval'") {
				t.Errorf("Desktop Workbench route must preserve Monaco-compatible script-src: %q", scriptSrc)
			}
		})
	}

	// 3. Isolated embed sandbox host gets opaque sandbox CSP + SAMEORIGIN
	t.Run("embed_sandbox_host", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/js/embed_sandbox.html?v=1", nil)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if got := rr.Header().Get("X-Frame-Options"); got != "SAMEORIGIN" {
			t.Errorf("X-Frame-Options = %q, want SAMEORIGIN", got)
		}
		csp := rr.Header().Get("Content-Security-Policy")
		if csp != EmbedSandboxCSP {
			t.Fatalf("CSP = %q, want EmbedSandboxCSP", csp)
		}
		if !strings.Contains(csp, "sandbox allow-scripts;") || !strings.Contains(csp, "connect-src 'none'") || !strings.Contains(csp, "frame-ancestors 'self'") {
			t.Errorf("unexpected embed sandbox CSP: %q", csp)
		}
		scriptSrc := extractCSPDirective(csp, "script-src")
		if !strings.Contains(scriptSrc, "'wasm-unsafe-eval'") {
			t.Errorf("EmbedSandboxCSP script-src must allow 'wasm-unsafe-eval' for Wasm MCP Apps: %q", scriptSrc)
		}
		if strings.Contains(scriptSrc, "'unsafe-eval'") {
			t.Errorf("EmbedSandboxCSP script-src must NOT enable JS 'unsafe-eval': %q", scriptSrc)
		}
	})

	// 4. Sidecar UI retains SAMEORIGIN + sidecarSameOriginCSP
	t.Run("sidecar_ui_preserved", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/plugin-a/", nil)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if got := rr.Header().Get("X-Frame-Options"); got != "SAMEORIGIN" {
			t.Errorf("X-Frame-Options = %q, want SAMEORIGIN", got)
		}
		if csp := rr.Header().Get("Content-Security-Policy"); csp != sidecarSameOriginCSP {
			t.Errorf("sidecar CSP = %q, want sidecarSameOriginCSP", csp)
		}
	})

	// 5. Inner handler custom CSP overrides for raw files / zip-entry / artifacts remain intact
	for _, p := range []string{"/api/v1/files/raw", "/api/v1/files/zip-entry", "/static/artifacts/cid/report.html"} {
		t.Run("inner_override_"+p, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, p, nil)
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)

			if got := rr.Header().Get("Content-Security-Policy"); got != "default-src 'none'; sandbox" {
				t.Errorf("path %s CSP = %q, want inner override", p, got)
			}
		})
	}
}
