package auth

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/e2ee"
)

func TestIsProxiedRequest_EmptyLeadingHeaderDoesNotBypassAuth(t *testing.T) {
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(store.Close)

	mw := AuthMiddlewareWithPolicy(store, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), AuthPolicy{ListenLoopback: true, TrustLAN: true})

	for _, hdr := range []string{"X-Forwarded-For", "X-Real-IP", "X-Forwarded-Proto", "CF-Connecting-IP", "CF-Ray"} {
		t.Run("empty_leading_"+hdr, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:58900/gateway/status", nil)
			req.RemoteAddr = "127.0.0.1:54321"
			req.Header.Add(hdr, "")
			req.Header.Add(hdr, "203.0.113.9")

			if !IsProxiedRequest(req) {
				t.Fatalf("IsProxiedRequest = false for %s=[%q, %q], want true", hdr, "", "203.0.113.9")
			}

			rr := httptest.NewRecorder()
			mw.ServeHTTP(rr, req)
			if rr.Code != http.StatusUnauthorized {
				t.Fatalf("loopback implicit trust bypassed with duplicate %s: status = %d, want 401", hdr, rr.Code)
			}
		})
	}
}

func TestExtractClientIP_MultiHeaderXFFAndDuplicateCFRejected(t *testing.T) {
	// 1. Multiple X-Forwarded-For header lines: attacker-forged first header must not mask
	// the proxy-appended second header line.
	reqXFF := httptest.NewRequest(http.MethodPost, "/api/v1/auth/pair", nil)
	reqXFF.RemoteAddr = "127.0.0.1:45000"
	reqXFF.Header.Add("X-Forwarded-For", "198.51.100.1")
	reqXFF.Header.Add("X-Forwarded-For", "203.0.113.50")
	if got := ExtractClientIP(reqXFF); got != "203.0.113.50" {
		t.Fatalf("ExtractClientIP(multi XFF) = %q, want 203.0.113.50", got)
	}

	// 2. Duplicate conflicting CF-Connecting-IP with CF-Ray on loopback must fail closed to peer IP
	// instead of trusting the attacker-controlled first header.
	reqDupCF := httptest.NewRequest(http.MethodPost, "/api/v1/auth/pair", nil)
	reqDupCF.RemoteAddr = "127.0.0.1:45001"
	reqDupCF.Header.Add("CF-Ray", "8abc1234-SJC")
	reqDupCF.Header.Add("CF-Connecting-IP", "198.51.100.1")
	reqDupCF.Header.Add("CF-Connecting-IP", "203.0.113.50")
	if got := ExtractClientIP(reqDupCF); got != "127.0.0.1" {
		t.Fatalf("ExtractClientIP(dup CF-Connecting-IP) = %q, want 127.0.0.1", got)
	}

	// 3. Duplicate CF-Connecting-IP over relay_v1 falls through to rightmost X-Forwarded-For.
	reqRelayDupCF := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/pair", nil)
	reqRelayDupCF = reqRelayDupCF.WithContext(e2ee.WithRelayTransport(reqRelayDupCF.Context()))
	reqRelayDupCF.RemoteAddr = "198.51.100.20:443"
	reqRelayDupCF.Header.Add("CF-Ray", "8abc1234-SJC")
	reqRelayDupCF.Header.Add("CF-Connecting-IP", "198.51.100.1")
	reqRelayDupCF.Header.Add("CF-Connecting-IP", "203.0.113.50")
	reqRelayDupCF.Header.Add("X-Forwarded-For", "198.51.100.2")
	reqRelayDupCF.Header.Add("X-Forwarded-For", "203.0.113.77")
	if got := ExtractClientIP(reqRelayDupCF); got != "203.0.113.77" {
		t.Fatalf("ExtractClientIP(relay dup CF + multi XFF) = %q, want 203.0.113.77", got)
	}

	// 4. Duplicate X-Real-IP without XFF must fail closed to peer IP.
	reqDupReal := httptest.NewRequest(http.MethodPost, "/api/v1/auth/pair", nil)
	reqDupReal.RemoteAddr = "127.0.0.1:45002"
	reqDupReal.Header.Add("X-Real-IP", "198.51.100.1")
	reqDupReal.Header.Add("X-Real-IP", "203.0.113.50")
	if got := ExtractClientIP(reqDupReal); got != "127.0.0.1" {
		t.Fatalf("ExtractClientIP(dup X-Real-IP) = %q, want 127.0.0.1", got)
	}
}

func TestIsRequestHTTPSAndOriginScheme_RightmostForwardedProto(t *testing.T) {
	// Client-prepended X-Forwarded-Proto: http before proxy-appended https must not downgrade HTTPS.
	rMulti := httptest.NewRequest(http.MethodPost, "/api/v1/cockpit/switch", nil)
	rMulti.Host = "gw.example.com"
	rMulti.Header.Add("X-Forwarded-Proto", "http")
	rMulti.Header.Add("X-Forwarded-Proto", "https")
	rMulti.Header.Set("Origin", "http://gw.example.com")
	if !IsRequestHTTPS(rMulti) {
		t.Fatalf("IsRequestHTTPS(multi X-Forwarded-Proto [http, https]) = false, want true")
	}
	if CookieWriteCSRFOK(rMulti) {
		t.Fatalf("CookieWriteCSRFOK allowed http:// Origin when rightmost X-Forwarded-Proto is https")
	}

	rComma := httptest.NewRequest(http.MethodGet, "/gateway/events", nil)
	rComma.Host = "gw.example.com"
	rComma.Header.Set("X-Forwarded-Proto", "http, https")
	rComma.Header.Set("Origin", "http://gw.example.com")
	if !IsRequestHTTPS(rComma) {
		t.Fatalf("IsRequestHTTPS(\"http, https\") = false, want true")
	}
	if CookieWSOriginOK(rComma) {
		t.Fatalf("CookieWSOriginOK allowed http:// Origin when rightmost X-Forwarded-Proto is https")
	}

	// Client-prepended CF-Visitor {"scheme":"https"} must NOT override proxy-appended {"scheme":"http"}.
	rCFDowngrade := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
	rCFDowngrade.Header.Add("CF-Visitor", `{"scheme":"https"}`)
	rCFDowngrade.Header.Add("CF-Visitor", `{"scheme":"http"}`)
	if IsRequestHTTPS(rCFDowngrade) {
		t.Fatalf("IsRequestHTTPS(CF-Visitor [https, http]) = true, want false (rightmost wins)")
	}

	rCFUpgrade := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
	rCFUpgrade.Header.Add("CF-Visitor", `{"scheme":"http"}`)
	rCFUpgrade.Header.Add("CF-Visitor", `{"scheme":"https"}`)
	if !IsRequestHTTPS(rCFUpgrade) {
		t.Fatalf("IsRequestHTTPS(CF-Visitor [http, https]) = false, want true (rightmost wins)")
	}
}

func TestHostcheck_RejectsDuplicateOriginSecFetchAndUserinfo(t *testing.T) {
	t.Setenv("MULTIGRAVITY_ALLOWED_ORIGINS", "https://trusted.example.com")

	// Duplicate Origin headers must fail closed across all three guards.
	rDupOrigin := httptest.NewRequest(http.MethodPost, "/api/v1/cockpit/switch", nil)
	rDupOrigin.Host = "127.0.0.1:58900"
	rDupOrigin.Header.Add("Origin", "http://127.0.0.1:58900")
	rDupOrigin.Header.Add("Origin", "https://evil.example.com")
	if ImplicitTrustRequestOK(rDupOrigin) {
		t.Fatal("ImplicitTrustRequestOK must reject duplicate Origin headers")
	}
	if CookieWriteCSRFOK(rDupOrigin) {
		t.Fatal("CookieWriteCSRFOK must reject duplicate Origin headers")
	}
	if CookieWSOriginOK(rDupOrigin) {
		t.Fatal("CookieWSOriginOK must reject duplicate Origin headers")
	}

	// Duplicate Sec-Fetch-Site must fail closed.
	rDupSFS := httptest.NewRequest(http.MethodPost, "/api/v1/cockpit/switch", nil)
	rDupSFS.Host = "127.0.0.1:58900"
	rDupSFS.Header.Set("Origin", "http://127.0.0.1:58900")
	rDupSFS.Header.Add("Sec-Fetch-Site", "same-origin")
	rDupSFS.Header.Add("Sec-Fetch-Site", "cross-site")
	if ImplicitTrustRequestOK(rDupSFS) {
		t.Fatal("ImplicitTrustRequestOK must reject duplicate Sec-Fetch-Site headers")
	}
	if CookieWriteCSRFOK(rDupSFS) {
		t.Fatal("CookieWriteCSRFOK must reject duplicate Sec-Fetch-Site headers")
	}
	if CookieWSOriginOK(rDupSFS) {
		t.Fatal("CookieWSOriginOK must reject duplicate Sec-Fetch-Site headers")
	}

	// Userinfo in Origin must be rejected even if host matches r.Host or MULTIGRAVITY_ALLOWED_ORIGINS.
	rUserinfo := httptest.NewRequest(http.MethodPost, "/api/v1/cockpit/switch", nil)
	rUserinfo.Host = "gw.example.com"
	rUserinfo.Header.Set("Origin", "https://evil.example@trusted.example.com")
	if CookieWriteCSRFOK(rUserinfo) {
		t.Fatal("CookieWriteCSRFOK must reject Origin containing userinfo")
	}
	if CookieWSOriginOK(rUserinfo) {
		t.Fatal("CookieWSOriginOK must reject Origin containing userinfo")
	}
}

func TestMiddleware_DuplicateUpgradeHeaderEnforcesCSWSHOriginCheck(t *testing.T) {
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(store.Close)

	dev := PairedDevice{
		DeviceID:   "dev-wave7-ws",
		DeviceName: "Browser",
		Platform:   "web",
		TokenHash:  HashToken("tok-wave7-ws-secret"),
	}
	if err := store.AddDevice(dev); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}
	sidecarTok, err := store.IssueSidecarSessionScoped(dev.DeviceID, sidecarSessionScopeSidecar)
	if err != nil {
		t.Fatalf("IssueSidecarSessionScoped: %v", err)
	}
	devPreviewTok, err := store.IssueSidecarSessionScoped(dev.DeviceID, sidecarSessionScopeDevPreview)
	if err != nil {
		t.Fatalf("IssueSidecarSessionScoped(dev-preview): %v", err)
	}

	mw := AuthMiddlewareWithPolicy(store, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), AuthPolicy{})

	for _, tc := range []struct {
		name       string
		path       string
		cookieName string
		cookieVal  string
	}{
		{"sidecar_ui", "/gateway/sidecar-ui/demo/ws", SidecarSessionCookieName, sidecarTok},
		{"dev_preview", "/gateway/dev-preview/5173/hmr", DevPreviewSessionCookieName, devPreviewTok},
		{"device_cookie_sidecar", "/gateway/sidecar-ui/demo/ws", DeviceCookieName, "tok-wave7-ws-secret"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "https://gw.example.com"+tc.path, nil)
			req.RemoteAddr = "203.0.113.55:54321"
			req.Header.Set("X-Forwarded-Proto", "https")
			req.Header.Add("Upgrade", "h2c")
			req.Header.Add("Upgrade", "websocket")
			req.Header.Set("Origin", "https://evil.example.com")
			req.AddCookie(&http.Cookie{Name: tc.cookieName, Value: tc.cookieVal})

			rr := httptest.NewRecorder()
			mw.ServeHTTP(rr, req)
			if rr.Code != http.StatusForbidden {
				t.Fatalf("%s with duplicate Upgrade=[h2c, websocket] and cross-origin cookie: got %d (%s), want 403", tc.name, rr.Code, rr.Body.String())
			}
		})
	}
}

func TestHandlePair_SingleIPCannotExhaustGlobalPairingQuota(t *testing.T) {
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(store.Close)

	pm := NewPairingManager()
	h := NewAuthHandler(store, pm, "127.0.0.1", 58900, false)
	t.Cleanup(h.Close)

	// Attacker from a single IP sends 50 bad pairing attempts (> global limit 40).
	for i := 0; i < 50; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/pair", strings.NewReader(`{"pairing_code":"badcode"}`))
		req.RemoteAddr = "198.51.100.77:54321"
		rr := httptest.NewRecorder()
		h.HandlePair(rr, req)
		if i < 8 && rr.Code != http.StatusUnauthorized {
			t.Fatalf("attacker attempt %d: got %d, want 401", i+1, rr.Code)
		}
		if i >= 8 && rr.Code != http.StatusTooManyRequests {
			t.Fatalf("attacker attempt %d: got %d, want 429", i+1, rr.Code)
		}
	}

	// Legitimate user on another IP must STILL be able to pair (single attacker IP consumed only 8 of 40 global slots).
	sess, err := pm.GenerateSession(5 * time.Minute)
	if err != nil {
		t.Fatalf("GenerateSession: %v", err)
	}
	body, _ := json.Marshal(PairRequest{
		PairingCode: sess.Code,
		DeviceName:  "Legit iPhone",
		Platform:    "ios",
	})
	reqLegit := httptest.NewRequest(http.MethodPost, "/api/v1/auth/pair", bytes.NewReader(body))
	reqLegit.RemoteAddr = "203.0.113.10:54321"
	rrLegit := httptest.NewRecorder()
	h.HandlePair(rrLegit, reqLegit)
	if rrLegit.Code != http.StatusOK {
		t.Fatalf("legitimate IP was locked out by single attacker IP: got %d (%s), want 200", rrLegit.Code, rrLegit.Body.String())
	}

	// Verify the global limit of 40/min still enforces across multiple distinct IPs.
	// Already consumed: 8 (attacker) + 1 (legit) = 9 global tokens. Remaining = 31.
	for i := 0; i < 31; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/pair", strings.NewReader(`{"pairing_code":"badcode"}`))
		req.RemoteAddr = fmt.Sprintf("203.0.113.%d:54321", 20+i)
		rr := httptest.NewRecorder()
		h.HandlePair(rr, req)
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("distributed attempt %d (within global 40): got %d, want 401", i+1, rr.Code)
		}
	}
	// 41st global attempt from a fresh IP must hit the global 40/min cap.
	reqOver := httptest.NewRequest(http.MethodPost, "/api/v1/auth/pair", strings.NewReader(`{"pairing_code":"badcode"}`))
	reqOver.RemoteAddr = "203.0.113.250:54321"
	rrOver := httptest.NewRecorder()
	h.HandlePair(rrOver, reqOver)
	if rrOver.Code != http.StatusTooManyRequests {
		t.Fatalf("41st global pairing attempt: got %d, want 429", rrOver.Code)
	}
}

func TestAuthStore_SetDeviceE2EEKeyRotationRevokesSessionsAndFiresCallback(t *testing.T) {
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(store.Close)

	var rotatedCount atomic.Int32
	var rotatedDevID atomic.Value
	store.SetOnDeviceRotated(func(deviceID string) {
		rotatedCount.Add(1)
		rotatedDevID.Store(deviceID)
	})

	dev := PairedDevice{
		DeviceID:   "dev-wave7-rot",
		DeviceName: "iPhone",
		Platform:   "ios",
		TokenHash:  HashToken("tok-wave7-rot-123"),
	}
	if err := store.AddDevice(dev); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}

	key1 := bytes.Repeat([]byte{0x11}, 32)
	key2 := bytes.Repeat([]byte{0x22}, 32)

	// 1. Initial upgrade from non-E2EE -> E2EE should NOT disrupt active non-E2EE sessions.
	ticket1, err := store.IssueWSTicket(dev.DeviceID)
	if err != nil {
		t.Fatalf("IssueWSTicket: %v", err)
	}
	if err := store.SetDeviceE2EEKey(dev.DeviceID, key1); err != nil {
		t.Fatalf("initial SetDeviceE2EEKey: %v", err)
	}
	if got := rotatedCount.Load(); got != 0 {
		t.Fatalf("initial E2EE upgrade fired onDeviceRotated %d times, want 0", got)
	}
	if _, ok := store.PeekWSTicketDevice(ticket1); !ok {
		t.Fatalf("initial E2EE upgrade unexpectedly revoked existing WS ticket")
	}

	// 2. Rotating an existing E2EE key MUST revoke pending WS tickets, sidecar sessions, and fire onDeviceRotated.
	sidecarTok, err := store.IssueSidecarSession(dev.DeviceID)
	if err != nil {
		t.Fatalf("IssueSidecarSession: %v", err)
	}
	if err := store.SetDeviceE2EEKey(dev.DeviceID, key2); err != nil {
		t.Fatalf("rotate SetDeviceE2EEKey: %v", err)
	}
	if got := rotatedCount.Load(); got != 1 {
		t.Fatalf("E2EE key rotation fired onDeviceRotated %d times, want 1", got)
	}
	if gotID, _ := rotatedDevID.Load().(string); gotID != dev.DeviceID {
		t.Fatalf("onDeviceRotated deviceID = %q, want %q", gotID, dev.DeviceID)
	}
	if _, ok := store.PeekWSTicketDevice(ticket1); ok {
		t.Fatalf("E2EE key rotation failed to revoke pending WS ticket")
	}
	if _, ok := store.ValidateSidecarSession(sidecarTok); ok {
		t.Fatalf("E2EE key rotation failed to revoke active sidecar session")
	}
}
