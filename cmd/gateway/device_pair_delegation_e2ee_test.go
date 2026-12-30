package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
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

func TestDevicePairDelegation_E2EERouterEndToEndAndAntiSmuggling(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MGY_ALLOW_MOBILE_PAIR_DELEGATION", "true")
	const adminTok = "admin-tok-delegation-e2ee-test"
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", adminTok)

	authStore, err := auth.NewAuthStore(filepath.Join(t.TempDir(), "devices.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(authStore.Close)

	keyIOS := bytes.Repeat([]byte{0x41}, 32)
	iosTok := "tok_ios_root_0123456789abcdef0123456789abcdef"
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   "dev-ios-root",
		DeviceName: "iPhone 18 Pro",
		Platform:   "ios",
		TokenHash:  auth.HashToken(iosTok),
		CreatedAt:  time.Now(),
		LastSeenAt: time.Now(),
		E2EEKeyB64: base64.RawURLEncoding.EncodeToString(keyIOS),
		E2EEReady:  true,
	}); err != nil {
		t.Fatalf("AddDevice ios: %v", err)
	}

	keyPWA := bytes.Repeat([]byte{0x42}, 32)
	pwaTok := "tok_pwa_web_0123456789abcdef0123456789abcdef"
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   "dev-web-pwa",
		DeviceName: "Chrome",
		Platform:   "pwa",
		TokenHash:  auth.HashToken(pwaTok),
		CreatedAt:  time.Now(),
		LastSeenAt: time.Now(),
		E2EEKeyB64: base64.RawURLEncoding.EncodeToString(keyPWA),
		E2EEReady:  true,
	}); err != nil {
		t.Fatalf("AddDevice pwa: %v", err)
	}

	pm := auth.NewPairingManager()
	ah := auth.NewAuthHandler(authStore, pm, "192.168.50.10", 58900, false)
	t.Cleanup(ah.Close)
	id, err := e2ee.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity: %v", err)
	}
	ah.SetE2EEIdentity(id)
	ah.SetRelayURL("https://r-e2ee1234.hk1.multigravity.app")
	ah.SetGatewayIdentity("gw_e2ee", "Work MacBook")

	insp := inspector.NewInspector(10 * time.Second)
	p := proxy.NewProxy(insp)
	router := buildRouterWithOptions(authStore, ah, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{ListenLoopback: true}, routerOptions{})

	callE2EE := func(devID string, key []byte, method, path, bearer string) (outerCode int, inner e2ee.InnerHTTPResponse, rawBody []byte) {
		plain, _ := json.Marshal(e2ee.InnerHTTPRequest{
			Method: method,
			Path:   path,
			Headers: map[string]string{
				"Authorization": "Bearer " + bearer,
			},
		})
		ct, err := e2ee.Encrypt(key, plain, e2ee.FrameAAD(devID, "c2s"))
		if err != nil {
			t.Fatalf("Encrypt: %v", err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", bytes.NewReader(ct))
		req.RemoteAddr = "203.0.113.10:443"
		req.Header.Set(e2ee.HeaderDeviceID, devID)
		req = req.WithContext(e2ee.WithRelayTransport(req.Context()))
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			return rr.Code, inner, rr.Body.Bytes()
		}
		dec, err := e2ee.Decrypt(key, rr.Body.Bytes(), e2ee.FrameAAD(devID, "s2c"))
		if err != nil {
			t.Fatalf("Decrypt: %v", err)
		}
		if err := json.Unmarshal(dec, &inner); err != nil {
			t.Fatalf("unmarshal inner: %v", err)
		}
		rawBody, _ = base64.StdEncoding.DecodeString(inner.BodyB64)
		return rr.Code, inner, rawBody
	}

	// 1. Smuggling admin_token inside E2EE envelope to device-pair-session must be rejected (401)
	outerCode, innerResp, _ := callE2EE("dev-ios-root", keyIOS, http.MethodPost, "/api/v1/auth/device-pair-session", adminTok)
	if outerCode != http.StatusUnauthorized && innerResp.Status != http.StatusUnauthorized {
		t.Fatalf("smuggled admin_token: outer=%d inner=%d, want 401", outerCode, innerResp.Status)
	}

	// 2. PWA device over E2EE must be forbidden (403)
	outerCode, innerResp, body := callE2EE("dev-web-pwa", keyPWA, http.MethodPost, "/api/v1/auth/device-pair-session", pwaTok)
	if outerCode != http.StatusOK || innerResp.Status != http.StatusForbidden {
		t.Fatalf("pwa over E2EE: outer=%d inner=%d body=%s, want 200/403", outerCode, innerResp.Status, string(body))
	}

	// 3. Root iOS phone creates delegated session over E2EE relay successfully
	outerCode, innerResp, body = callE2EE("dev-ios-root", keyIOS, http.MethodPost, "/api/v1/auth/device-pair-session", iosTok)
	if outerCode != http.StatusOK || innerResp.Status != http.StatusOK {
		t.Fatalf("ios create over E2EE: outer=%d inner=%d body=%s, want 200/200", outerCode, innerResp.Status, string(body))
	}
	var created struct {
		SessionID string `json:"session_id"`
		Code      string `json:"code"`
		URI       string `json:"uri"`
		WebURL    string `json:"web_url"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatalf("unmarshal create: %v", err)
	}
	if created.SessionID == "" || !strings.HasPrefix(created.URI, "agy://pair?") || created.WebURL != "https://r-e2ee1234.hk1.multigravity.app" {
		t.Fatalf("unexpected E2EE created payload: %+v", created)
	}

	// 4. Cancel over E2EE works cleanly
	outerCode, innerResp, body = callE2EE("dev-ios-root", keyIOS, http.MethodDelete, "/api/v1/auth/device-pair-session/"+created.SessionID, iosTok)
	if outerCode != http.StatusOK || innerResp.Status != http.StatusOK {
		t.Fatalf("ios cancel over E2EE: outer=%d inner=%d body=%s", outerCode, innerResp.Status, string(body))
	}

	// 5. /gateway/status advertises can_delegate_pair accurately for root vs secondary vs PWA (over E2EE and TrustLAN)
	keySecondary := bytes.Repeat([]byte{0x43}, 32)
	secTok := "tok_android_sec_0123456789abcdef0123456789abcdef"
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:         "dev-android-sec",
		DeviceName:       "Secondary Pixel",
		Platform:         "android",
		TokenHash:        auth.HashToken(secTok),
		CreatedAt:        time.Now(),
		LastSeenAt:       time.Now(),
		E2EEKeyB64:       base64.RawURLEncoding.EncodeToString(keySecondary),
		E2EEReady:        true,
		IssuedByDeviceID: "dev-ios-root",
	}); err != nil {
		t.Fatalf("AddDevice secondary android: %v", err)
	}

	checkStatusCanDelegate := func(devID string, key []byte, tok string, want bool) {
		t.Helper()
		oc, ir, b := callE2EE(devID, key, http.MethodGet, "/gateway/status", tok)
		if oc != http.StatusOK || ir.Status != http.StatusOK {
			t.Fatalf("status(%s): outer=%d inner=%d body=%s", devID, oc, ir.Status, string(b))
		}
		var st struct {
			CanDelegatePair bool `json:"can_delegate_pair"`
		}
		if err := json.Unmarshal(b, &st); err != nil {
			t.Fatalf("unmarshal status(%s): %v", devID, err)
		}
		if st.CanDelegatePair != want {
			t.Fatalf("status(%s) can_delegate_pair = %v, want %v (body=%s)", devID, st.CanDelegatePair, want, string(b))
		}
	}
	checkStatusCanDelegate("dev-ios-root", keyIOS, iosTok, true)
	checkStatusCanDelegate("dev-android-sec", keySecondary, secTok, false)
	checkStatusCanDelegate("dev-web-pwa", keyPWA, pwaTok, false)

	// TrustLAN router: explicit Bearer token from root mobile still gets can_delegate_pair=true,
	// secondary mobile gets false, and unauthenticated LAN caller gets false.
	lanRouter := buildRouterWithOptions(authStore, ah, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{TrustLAN: true}, routerOptions{})
	checkLANStatus := func(tok string, want bool) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "http://192.168.50.10:58900/gateway/status", nil)
		req.RemoteAddr = "192.168.50.88:54321"
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		rr := httptest.NewRecorder()
		lanRouter.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("LAN status code = %d body=%s", rr.Code, rr.Body.String())
		}
		var st struct {
			CanDelegatePair bool `json:"can_delegate_pair"`
		}
		if err := json.Unmarshal(rr.Body.Bytes(), &st); err != nil {
			t.Fatalf("unmarshal LAN status: %v", err)
		}
		if st.CanDelegatePair != want {
			t.Fatalf("LAN status(tok=%v) can_delegate_pair = %v, want %v", tok != "", st.CanDelegatePair, want)
		}
	}
	checkLANStatus(iosTok, true)
	checkLANStatus(secTok, false)
	checkLANStatus("", false)
}
