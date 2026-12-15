package auth

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/i18n"
)

func TestPairingManager_GenerateAndConsume(t *testing.T) {
	pm := NewPairingManager()

	session, err := pm.GenerateSession(5 * time.Minute)
	if err != nil {
		t.Fatalf("failed to generate session: %v", err)
	}

	if len(session.Code) != 64 {
		t.Errorf("expected 64 hex characters, got %d", len(session.Code))
	}

	// Validate and consume
	if !pm.ValidateAndConsume(session.Code) {
		t.Fatalf("expected pairing code to be valid and consumed")
	}

	// Double consume should fail (anti-replay)
	if pm.ValidateAndConsume(session.Code) {
		t.Fatalf("expected pairing code to be consumed already")
	}
}

func TestPairingManager_Expiration(t *testing.T) {
	pm := NewPairingManager()

	// Create already expired session
	session, err := pm.GenerateSession(-1 * time.Second)
	if err != nil {
		t.Fatalf("failed to generate session: %v", err)
	}

	if !session.IsExpired() {
		t.Errorf("expected session to be expired")
	}

	if pm.ValidateAndConsume(session.Code) {
		t.Errorf("expected expired session code validation to fail")
	}
}

func TestGenerateDeviceCredentials(t *testing.T) {
	devID, devToken, err := GenerateDeviceCredentials()
	if err != nil {
		t.Fatalf("failed to generate credentials: %v", err)
	}

	if !strings.HasPrefix(devID, "dev_") {
		t.Errorf("expected device ID to start with dev_, got %s", devID)
	}
	if !strings.HasPrefix(devToken, "tok_") {
		t.Errorf("expected device token to start with tok_, got %s", devToken)
	}
}

func TestGeneratePairingURI(t *testing.T) {
	uri := GeneratePairingURI("mac.example.com", 58900, "abc123code", true)
	if !strings.HasPrefix(uri, "agy://pair?") {
		t.Errorf("expected agy://pair? prefix, got %s", uri)
	}
	if !strings.Contains(uri, "host=mac.example.com") {
		t.Errorf("expected host in uri, got %s", uri)
	}
	if !strings.Contains(uri, "port=58900") {
		t.Errorf("expected port in uri, got %s", uri)
	}
	if !strings.Contains(uri, "ssl=1") {
		t.Errorf("expected ssl=1 in uri, got %s", uri)
	}
	if !strings.Contains(uri, "code=abc123code") {
		t.Errorf("expected code in uri, got %s", uri)
	}
	if strings.Contains(uri, "os=") {
		t.Errorf("expected redundant os parameter to be removed, got %s", uri)
	}
	if !strings.Contains(uri, "platform="+runtime.GOOS) {
		t.Errorf("expected platform=%s in uri, got %s", runtime.GOOS, uri)
	}

	expected := fmt.Sprintf("agy://pair?code=abc123code&host=mac.example.com&port=58900&ssl=1&platform=%s", runtime.GOOS)
	if uri != expected {
		t.Errorf("expected ordered URI %s, got %s", expected, uri)
	}
}

func TestGeneratePairingURI_JiugeSubdomainCompression(t *testing.T) {
	uri := GeneratePairingURI("825a5a50.jiuge.space", 443, "abc123code", true)
	if strings.Contains(uri, "jiuge.space") {
		t.Errorf("expected base domain jiuge.space to be hidden, got %s", uri)
	}
	if !strings.Contains(uri, "host=825a5a50") {
		t.Errorf("expected compressed host=825a5a50, got %s", uri)
	}

	expanded := ExpandHost("825a5a50")
	if expanded != "825a5a50.jiuge.space" {
		t.Errorf("expected 825a5a50.jiuge.space, got %s", expanded)
	}

	// Legacy mgy.jiuge.space compression
	if comp := CompressHost("825a5a50.mgy.jiuge.space"); comp != "825a5a50" {
		t.Errorf("expected 825a5a50, got %s", comp)
	}

	// Multi-level subdomains (e.g. foo.bar.jiuge.space) must NOT be compressed
	if full := CompressHost("foo.bar.jiuge.space"); full != "foo.bar.jiuge.space" {
		t.Errorf("expected foo.bar.jiuge.space, got %s", full)
	}
}

func TestGenerateMultiHostPairingURI_Ordering(t *testing.T) {
	uri := GenerateMultiHostPairingURI(MultiHostPairingParams{
		PrimaryHost: "825a5a50.jiuge.space",
		Port:        443,
		Code:        "testcode123",
		SSL:         true,
		LANHost:     "192.168.50.9",
	})
	expected := fmt.Sprintf("agy://pair?code=testcode123&host=825a5a50&lan=192.168.50.9&platform=%s", runtime.GOOS)
	if uri != expected {
		t.Errorf("expected %s, got %s", expected, uri)
	}
}

func TestGenerateQRCodePNG(t *testing.T) {
	pngData, err := GenerateQRCodePNG("mac.example.com", 58900, "abc123code", true, 128)
	if err != nil {
		t.Fatalf("failed to generate qr png: %v", err)
	}
	if len(pngData) == 0 {
		t.Errorf("expected non-empty png bytes")
	}

	// Test with extra hosts (LAN & DDNS)
	multiPngData, err := GenerateQRCodePNG("192.168.1.100", 58900, "abc123code", false, 128, "mac.example.com")
	if err != nil {
		t.Fatalf("failed to generate multi-host qr png: %v", err)
	}
	if len(multiPngData) == 0 {
		t.Errorf("expected non-empty multi-host png bytes")
	}

	// Test GenerateMultiHostQRCodePNG directly
	directPng, err := GenerateMultiHostQRCodePNG(MultiHostPairingParams{
		PrimaryHost: "192.168.1.100",
		Port:        58900,
		Code:        "abc123code",
		LANHost:     "192.168.1.100",
	}, 128)
	if err != nil {
		t.Fatalf("failed to generate direct multi-host qr png: %v", err)
	}
	if len(directPng) == 0 {
		t.Errorf("expected non-empty direct multi-host png bytes")
	}
}

func TestPrintPairingQRCode(t *testing.T) {
	// Ensure print does not panic with single or multiple hosts
	PrintPairingQRCode("192.168.50.9", 58900, "abc123code", false, "2001:db8::1")
}

func TestFormatPairingQRCode(t *testing.T) {
	prevLang := i18n.GetLang()
	defer i18n.SetLang(prevLang)

	// Default English output
	i18n.SetLang(i18n.LangEn)
	enOut := FormatPairingQRCode("825a5a50.jiuge.space", 443, "abc123code", true, "192.168.50.9")
	if !strings.Contains(enOut, "Multigravity Mobile One-Tap Pairing") {
		t.Errorf("expected English header banner in output, got: %s", enOut)
	}
	if !strings.Contains(enOut, "Cloudflare") || !strings.Contains(enOut, "🔗 Pairing URI:") {
		t.Errorf("expected English Cloudflare & Pairing URI in output, got: %s", enOut)
	}
	if strings.Contains(enOut, "jiuge.space") {
		t.Errorf("domain should be hidden from output")
	}

	// Explicit Chinese output
	i18n.SetLang(i18n.LangZh)
	out := FormatPairingQRCode("825a5a50.jiuge.space", 443, "abc123code", true, "192.168.50.9")
	if !strings.Contains(out, "Multigravity 客户端扫码一键配对") && !strings.Contains(out, "Antigravity Mobile 客户端扫码一键配对") {
		t.Errorf("expected header banner in output")
	}
	if !strings.Contains(out, "Cloudflare 专属域名已就绪") {
		t.Errorf("expected Cloudflare prompt in output")
	}
	if strings.Contains(out, "jiuge.space") {
		t.Errorf("domain should be hidden from output")
	}
	if !strings.Contains(out, "🔗 配对 URI:") {
		t.Errorf("expected unified pairing URI in output")
	}
	if strings.Contains(out, "局域网 Wi-Fi 直连 URI:") {
		t.Errorf("separate LAN URI should no longer be printed")
	}
	if !strings.Contains(out, "请使用 Multigravity 手机客户端扫描上方二维码") && !strings.Contains(out, "请使用 Antigravity 手机客户端扫描上方二维码") {
		t.Errorf("expected footer instructions in output")
	}

	// Explicit Turkish output
	i18n.SetLang(i18n.LangTr)
	trOut := FormatPairingQRCode("825a5a50.jiuge.space", 443, "abc123code", true, "192.168.50.9")
	if !strings.Contains(trOut, "Multigravity Mobil Tek Dokunuşla Eşleştirme") {
		t.Errorf("expected Turkish header banner in output, got: %s", trOut)
	}
	if !strings.Contains(trOut, "Cloudflare özel HTTPS alan adı hazır") || !strings.Contains(trOut, "🔗 Eşleştirme URI:") {
		t.Errorf("expected Turkish Cloudflare & Pairing URI in output, got: %s", trOut)
	}
	if !IsWhitelistedPath("/manifest-tr.json") {
		t.Errorf("expected /manifest-tr.json to be whitelisted")
	}
	if !IsWhitelistedPath("/mgy-i18n/tr.json") {
		t.Errorf("expected /mgy-i18n/tr.json to be whitelisted")
	}
	if !IsWhitelistedPath("/i18n/tr.json") {
		t.Errorf("expected /i18n/tr.json to be whitelisted")
	}
}

func TestInitConsoleSyncAndConcurrentLogging(t *testing.T) {
	InitConsoleSync()

	unlock := ConsoleLock()
	unlock()

	var wg sync.WaitGroup
	// Run concurrent log writers
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				log.Printf("[Test] Concurrent log from worker %d-%d", idx, j)
			}
		}(i)
	}

	// Run concurrent QR code printers
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			PrintPairingQRCode("127.0.0.1", 58900, "testcode", false)
		}()
	}

	wg.Wait()
}

func TestPairingManager_CleanupAndLatest(t *testing.T) {
	pm := NewPairingManager()
	s1, err := pm.GenerateSession(10 * time.Minute)
	if err != nil {
		t.Fatalf("failed to generate session: %v", err)
	}

	latest := pm.LatestSession()
	if latest == nil || latest.Code != s1.Code {
		t.Errorf("expected latest session to match s1")
	}

	pm.CleanupExpired()
	if pm.LatestSession() == nil {
		t.Errorf("expected s1 still present after cleanup")
	}
}

func TestDetectNetworkAddresses(t *testing.T) {
	addrs := DetectNetworkAddresses()
	t.Logf("Detected LAN IPv4: %s", addrs.LANIPv4)
}

func TestGenerateMultiHostPairingURI(t *testing.T) {
	uri := GenerateMultiHostPairingURI(MultiHostPairingParams{
		PrimaryHost: "192.168.1.100",
		Port:        58900,
		Code:        "testcode123",
		SSL:         false,
		LANHost:     "192.168.1.100",
		DDNSHost:    "mac.example.com",
	})

	if !strings.HasPrefix(uri, "agy://pair?") {
		t.Fatalf("expected agy://pair scheme, got %s", uri)
	}
	if !strings.Contains(uri, "host=192.168.1.100") {
		t.Errorf("missing primary host in %s", uri)
	}
	if !strings.Contains(uri, "ddns=mac.example.com") {
		t.Errorf("missing ddns in %s", uri)
	}
}

func TestGenerateMultiHostPairingURI_IncludesRelay(t *testing.T) {
	uri := GenerateMultiHostPairingURI(MultiHostPairingParams{
		PrimaryHost: "192.168.50.9",
		Port:        58900,
		Code:        "testcode123",
		SSL:         false,
		LANHost:     "192.168.50.9",
		RelayHost:   "198.51.100.1",
	})
	if !strings.Contains(uri, "relay=198.51.100.1") {
		t.Fatalf("expected relay host in pairing URI, got %s", uri)
	}
}

func TestAuthHandler_NewPairingSessionIncludesRelay(t *testing.T) {
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "pair-admin-token")
	store, err := NewAuthStore(t.TempDir() + "/auth.json")
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	pm := NewPairingManager()
	h := NewAuthHandler(store, pm, "192.168.50.9", 58900, false)
	h.SetEndpoints("192.168.50.9", "")
	h.SetRelayURL("http://198.51.100.1:58900")

	if got := h.relayHost(); got != "198.51.100.1" {
		t.Fatalf("relayHost() = %q", got)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/session", nil)
	req.Header.Set("Authorization", "Bearer pair-admin-token")
	rr := httptest.NewRecorder()
	h.HandleNewPairingSession(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("session status %d: %s", rr.Code, rr.Body.String())
	}
	var resp struct {
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !strings.Contains(resp.URI, "relay=198.51.100.1") {
		t.Fatalf("session URI missing relay: %s", resp.URI)
	}
}

func TestAuthHandler_GetEndpoints(t *testing.T) {
	store, _ := NewAuthStore(t.TempDir() + "/auth.json")
	pm := NewPairingManager()
	h := NewAuthHandler(store, pm, "192.168.1.50", 58900, false)
	h.SetEndpoints("192.168.1.50", "mac.example.com")
	h.SetRelayURL("http://relay.example.com:58900")

	endpoints := h.GetEndpoints()
	if len(endpoints) < 3 {
		t.Fatalf("expected at least 3 endpoints, got %d", len(endpoints))
	}

	foundLAN := false
	foundDDNS := false
	foundRelay := false

	for _, ep := range endpoints {
		if ep.Type == "lan" && strings.Contains(ep.URL, "192.168.1.50:58900") {
			foundLAN = true
		}
		if ep.Type == "ddns" && ep.URL == "https://mac.example.com" {
			foundDDNS = true
		}
		if ep.Type == "relay" && strings.Contains(ep.URL, "relay.example.com:58900") {
			foundRelay = true
		}
	}

	if !foundLAN {
		t.Errorf("LAN endpoint missing")
	}
	if !foundDDNS {
		t.Errorf("DDNS endpoint missing")
	}
	if !foundRelay {
		t.Errorf("Relay endpoint missing")
	}
}

func TestAuthHandler_NewPairingSession_SSLOmitsIPLiterals(t *testing.T) {
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "pair-admin-token")
	store, err := NewAuthStore(t.TempDir() + "/auth.json")
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	pm := NewPairingManager()
	h := NewAuthHandler(store, pm, "agy.example.com", 58900, true)
	h.SetEndpoints("192.168.50.9", "agy.example.com")
	h.SetRelayURL("https://agy.example.com:58900")

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/session", nil)
	req.Header.Set("Authorization", "Bearer pair-admin-token")
	rr := httptest.NewRecorder()
	h.HandleNewPairingSession(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("session status %d: %s", rr.Code, rr.Body.String())
	}
	var resp struct {
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !strings.Contains(resp.URI, "ssl=1") {
		t.Fatalf("expected ssl=1 in %s", resp.URI)
	}
	if !strings.Contains(resp.URI, "host=agy.example.com") {
		t.Fatalf("expected domain host in %s", resp.URI)
	}
	if strings.Contains(resp.URI, "lan=") {
		t.Fatalf("TLS pairing URI must not include IP literals: %s", resp.URI)
	}
}

func TestAuthHandler_GetEndpoints_SSLOmitsIPLiterals(t *testing.T) {
	store, _ := NewAuthStore(t.TempDir() + "/auth.json")
	pm := NewPairingManager()
	h := NewAuthHandler(store, pm, "agy.example.com", 58900, true)
	h.SetEndpoints("192.168.50.9", "agy.example.com")
	h.SetRelayURL("https://agy.example.com:58900")

	endpoints := h.GetEndpoints()
	if len(endpoints) != 1 {
		t.Fatalf("expected only the domain endpoint under TLS, got %+v", endpoints)
	}
	if endpoints[0].URL != "https://agy.example.com:58900" {
		t.Fatalf("unexpected endpoint %s", endpoints[0].URL)
	}
}

func TestAuthHandler_HandleDevices_ClearAll(t *testing.T) {
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "test-admin-secret")
	store, err := NewAuthStore(t.TempDir() + "/auth.json")
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	pm := NewPairingManager()
	h := NewAuthHandler(store, pm, "127.0.0.1", 58900, false)

	// Add 2 devices
	_ = store.AddDevice(PairedDevice{DeviceID: "dev_1", DeviceName: "Phone 1"})
	_ = store.AddDevice(PairedDevice{DeviceID: "dev_2", DeviceName: "Phone 2"})

	// 1. GET /api/v1/devices
	reqGet := httptest.NewRequest(http.MethodGet, "/api/v1/devices", nil)
	reqGet.Header.Set("Authorization", "Bearer test-admin-secret")
	rrGet := httptest.NewRecorder()
	h.HandleDevices(rrGet, reqGet)
	if rrGet.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rrGet.Code, rrGet.Body.String())
	}
	var devList []PairedDevice
	if err := json.Unmarshal(rrGet.Body.Bytes(), &devList); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(devList) != 2 {
		t.Fatalf("expected 2 devices, got %d", len(devList))
	}

	// 2. DELETE /api/v1/devices/all
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/v1/devices/all", nil)
	reqDel.Header.Set("Authorization", "Bearer test-admin-secret")
	rrDel := httptest.NewRecorder()
	h.HandleDevices(rrDel, reqDel)
	if rrDel.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rrDel.Code, rrDel.Body.String())
	}
	var delResp map[string]any
	if err := json.Unmarshal(rrDel.Body.Bytes(), &delResp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if delResp["status"] != "cleared" || delResp["cleared"].(float64) != 2 {
		t.Fatalf("unexpected delete resp: %+v", delResp)
	}

	// 3. GET /api/v1/devices should now be empty
	rrGet2 := httptest.NewRecorder()
	h.HandleDevices(rrGet2, reqGet)
	var devList2 []PairedDevice
	_ = json.Unmarshal(rrGet2.Body.Bytes(), &devList2)
	if len(devList2) != 0 {
		t.Fatalf("expected 0 devices after clear, got %d", len(devList2))
	}
}

func TestAuthHandler_HandleUnpair(t *testing.T) {
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "test-admin-secret")
	dir := t.TempDir()
	store, err := NewAuthStore(filepath.Join(dir, "devices.json"))
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	pm := NewPairingManager()
	h := NewAuthHandler(store, pm, "127.0.0.1", 58900, false)

	// Add test device
	token := "tok_client_123456"
	dev := PairedDevice{
		DeviceID:   "dev_client_1",
		DeviceName: "Android Phone",
		TokenHash:  HashToken(token),
		CreatedAt:  time.Now(),
		LastSeenAt: time.Now(),
	}
	if err := store.AddDevice(dev); err != nil {
		t.Fatalf("failed to add device: %v", err)
	}

	// 1. Unpair without token -> 401
	reqNoToken := httptest.NewRequest(http.MethodPost, "/api/v1/auth/unpair", nil)
	rrNoToken := httptest.NewRecorder()
	h.HandleUnpair(rrNoToken, reqNoToken)
	if rrNoToken.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rrNoToken.Code)
	}

	// 2. Unpair with invalid token -> 401
	reqBadToken := httptest.NewRequest(http.MethodPost, "/api/v1/auth/unpair", nil)
	reqBadToken.Header.Set("Authorization", "Bearer invalid-tok")
	rrBadToken := httptest.NewRecorder()
	h.HandleUnpair(rrBadToken, reqBadToken)
	if rrBadToken.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rrBadToken.Code)
	}

	// 3. Unpair with valid token -> 200 and device removed
	reqValid := httptest.NewRequest(http.MethodPost, "/api/v1/auth/unpair", nil)
	reqValid.Header.Set("Authorization", "Bearer "+token)
	rrValid := httptest.NewRecorder()
	h.HandleUnpair(rrValid, reqValid)
	if rrValid.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rrValid.Code, rrValid.Body.String())
	}

	// Device should now be gone from store
	if _, ok := store.ValidateToken(token); ok {
		t.Fatalf("expected token to be invalid after unpair")
	}
	if len(store.ListDevices()) != 0 {
		t.Fatalf("expected 0 devices, got %d", len(store.ListDevices()))
	}
}

func TestAuthHandler_HandleEndpoints_Security(t *testing.T) {
	store, _ := NewAuthStore(t.TempDir() + "/auth.json")
	pm := NewPairingManager()
	h := NewAuthHandler(store, pm, "192.168.1.100", 58900, false)
	h.SetEndpoints("192.168.1.100", "")
	h.SetCloudflareURL("https://custom.mgy")

	// 1. External unauthenticated request: private LAN IP should be redacted
	reqExt := httptest.NewRequest(http.MethodGet, "/api/v1/auth/endpoints", nil)
	reqExt.Header.Set("CF-Connecting-IP", "203.0.113.195")
	rrExt := httptest.NewRecorder()
	h.HandleEndpoints(rrExt, reqExt)

	if rrExt.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rrExt.Code)
	}
	var respExt struct {
		Endpoints []EndpointInfo `json:"endpoints"`
	}
	_ = json.Unmarshal(rrExt.Body.Bytes(), &respExt)
	for _, ep := range respExt.Endpoints {
		if ep.Type == "lan" {
			t.Errorf("expected lan endpoints to be redacted for unauthenticated external requests, got: %+v", ep)
		}
	}

	// 2. Rate limiting check
	for i := 0; i < 70; i++ {
		rr := httptest.NewRecorder()
		h.HandleEndpoints(rr, reqExt)
		if i >= 60 && rr.Code != http.StatusTooManyRequests {
			t.Errorf("expected 429 Too Many Requests after 60 requests, got %d on attempt %d", rr.Code, i+1)
			break
		}
	}
}

func TestAuthHandler_SetCloudEndpoint_RelayMode(t *testing.T) {
	store, _ := NewAuthStore(t.TempDir() + "/auth.json")
	pm := NewPairingManager()
	h := NewAuthHandler(store, pm, "192.168.1.100", 58900, false)
	h.SetEndpoints("192.168.1.100", "")
	h.SetCloudEndpoint("https://abcd1234.ap.jiuge.space", "relay_v1")

	if got := h.CloudURL(); got != "https://abcd1234.ap.jiuge.space" {
		t.Fatalf("expected CloudURL https://abcd1234.ap.jiuge.space, got %q", got)
	}

	eps := h.GetEndpoints()
	if len(eps) < 1 || eps[0].Type != "relay" || eps[0].URL != "https://abcd1234.ap.jiuge.space" {
		t.Fatalf("expected primary relay endpoint, got %+v", eps)
	}

	token := "test-relay-device-token-0123456789abcdef"
	_ = store.AddDevice(PairedDevice{
		DeviceID:  "dev-relay-1",
		TokenHash: HashToken(token),
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/endpoints", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()
	h.HandleEndpoints(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	if got := rr.Header().Get("X-Antigravity-Cloud-URL"); got != "https://abcd1234.ap.jiuge.space" {
		t.Errorf("expected X-Antigravity-Cloud-URL header for relay mode, got %q", got)
	}
}

func TestAuthHandler_E2EEUpgradeAndDualTrackMigration(t *testing.T) {
	store, err := NewAuthStore(t.TempDir() + "/auth.json")
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	defer store.Close()

	gwID, err := e2ee.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity: %v", err)
	}
	clientID, err := e2ee.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity client: %v", err)
	}

	pm := NewPairingManager()
	h := NewAuthHandler(store, pm, "192.168.1.100", 58900, false)
	defer h.Close()
	h.SetE2EEIdentity(gwID)
	h.SetCloudEndpoint("https://legacy123.jiuge.space", "cloudflare")
	h.SetDualTrackRelayURL("https://r-a1b2c3d4.jiuge.space")

	legacyTok := "legacy-device-token-0123456789abcdef"
	_ = store.AddDevice(PairedDevice{
		DeviceID:  "dev-legacy-1",
		TokenHash: HashToken(legacyTok),
	})

	// Before upgrade: legacy device receives legacy CF URL, NOT relay URL (protects old Apps from HTTP 426)
	reqBefore := httptest.NewRequest(http.MethodGet, "/api/v1/auth/endpoints", nil)
	reqBefore.Header.Set("Authorization", "Bearer "+legacyTok)
	if got := h.CloudURLForRequest(reqBefore); got != "https://legacy123.jiuge.space" {
		t.Fatalf("expected legacy CF URL before upgrade, got %q", got)
	}
	if !store.HasLegacyNonE2EEDevices() {
		t.Fatalf("expected HasLegacyNonE2EEDevices() == true before upgrade")
	}

	// Listen for all-upgraded callback
	allUpgradedCh := make(chan bool, 1)
	h.SetOnDeviceE2EEUpgraded(func(all bool) {
		allUpgradedCh <- all
	})

	// Perform silent E2EE upgrade via POST /api/v1/auth/e2ee/upgrade
	upBody, _ := json.Marshal(map[string]string{"client_pub": clientID.PublicKeyB64()})
	upReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/e2ee/upgrade", bytes.NewReader(upBody))
	upReq.Header.Set("Authorization", "Bearer "+legacyTok)
	upRR := httptest.NewRecorder()
	AuthMiddleware(store, http.HandlerFunc(h.HandleE2EEUpgrade)).ServeHTTP(upRR, upReq)
	if upRR.Code != http.StatusOK {
		t.Fatalf("HandleE2EEUpgrade status = %d, body = %s", upRR.Code, upRR.Body.String())
	}

	var upResp struct {
		DeviceID   string `json:"device_id"`
		GatewayPub string `json:"gateway_pub"`
		E2EESalt   string `json:"e2ee_salt"`
		CloudURL   string `json:"cloud_url"`
	}
	if err := json.Unmarshal(upRR.Body.Bytes(), &upResp); err != nil {
		t.Fatalf("decode upgrade response: %v", err)
	}
	if upResp.DeviceID != "dev-legacy-1" || upResp.CloudURL != "https://r-a1b2c3d4.jiuge.space" {
		t.Fatalf("unexpected upgrade response: %+v", upResp)
	}

	// Verify client derives the exact same 32-byte key persisted on the gateway
	shared, err := clientID.ECDH(upResp.GatewayPub)
	if err != nil {
		t.Fatalf("client ECDH: %v", err)
	}
	salt, err := base64.RawURLEncoding.DecodeString(upResp.E2EESalt)
	if err != nil {
		t.Fatalf("decode salt: %v", err)
	}
	clientKey := e2ee.DeriveDeviceKey(shared, salt, upResp.DeviceID)
	gwKey, ok := store.GetDeviceE2EEKey(upResp.DeviceID)
	if !ok || !bytes.Equal(clientKey, gwKey) {
		t.Fatalf("derived client E2EE key does not match stored gateway key")
	}

	// Verify E2EEKeyB64 is redacted in ListDevices()
	for _, d := range store.ListDevices() {
		if d.E2EEKeyB64 != "" {
			t.Fatalf("expected E2EEKeyB64 to be redacted in ListDevices()")
		}
	}

	// Verify callback fired with allUpgraded == true
	select {
	case all := <-allUpgradedCh:
		if !all {
			t.Fatalf("expected allUpgraded == true")
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for onDeviceE2EEUpgraded callback")
	}

	// After upgrade: same device now receives relay URL
	reqAfter := httptest.NewRequest(http.MethodGet, "/api/v1/auth/endpoints", nil)
	reqAfter.Header.Set("Authorization", "Bearer "+legacyTok)
	if got := h.CloudURLForRequest(reqAfter); got != "https://r-a1b2c3d4.jiuge.space" {
		t.Fatalf("expected dual-track relay URL after upgrade, got %q", got)
	}
}

func TestAuthHandler_PairFromEncryptedPayload(t *testing.T) {
	store, err := NewAuthStore(t.TempDir() + "/auth.json")
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	defer store.Close()

	gwID, _ := e2ee.GenerateIdentity()
	clientID, _ := e2ee.GenerateIdentity()

	pm := NewPairingManager()
	sess, _ := pm.GenerateSession(5 * time.Minute)
	h := NewAuthHandler(store, pm, "192.168.1.100", 58900, false)
	defer h.Close()
	h.SetE2EEIdentity(gwID)
	h.SetCloudEndpoint("https://r-11223344.jiuge.space", "relay_v1")

	rawPair, _ := json.Marshal(PairRequest{
		PairingCode: sess.Code,
		DeviceName:  "iPhone 18 Pro",
		Platform:    "ios",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/pair", nil)
	respJSON, devID, status, err := h.PairFromEncryptedPayload(rawPair, clientID.PublicKeyB64(), req)
	if err != nil || status != http.StatusOK || devID == "" {
		t.Fatalf("PairFromEncryptedPayload failed: status=%d devID=%q err=%v body=%s", status, devID, err, string(respJSON))
	}

	var pr PairResponse
	if err := json.Unmarshal(respJSON, &pr); err != nil {
		t.Fatalf("unmarshal PairResponse: %v", err)
	}
	if pr.E2EEGatewayPub != gwID.PublicKeyB64() || pr.E2EESalt == "" {
		t.Fatalf("expected E2EE fields in PairResponse, got %+v", pr)
	}
	shared, _ := clientID.ECDH(pr.E2EEGatewayPub)
	salt, _ := base64.RawURLEncoding.DecodeString(pr.E2EESalt)
	clientKey := e2ee.DeriveDeviceKey(shared, salt, pr.DeviceID)
	gwKey, ok := store.GetDeviceE2EEKey(pr.DeviceID)
	if !ok || !bytes.Equal(clientKey, gwKey) {
		t.Fatalf("paired E2EE key mismatch between client and gateway")
	}
}

func TestFormatPairingQRCode_RelayDomainLabel(t *testing.T) {
	out := FormatPairingQRCode("r-541ba9e5.jiuge.space", 443, "testcode123", true, "192.168.50.99")
	if strings.Contains(out, "Cloudflare") {
		t.Fatalf("expected relay QR output not to claim Cloudflare tunnel, got:\n%s", out)
	}
	if !strings.Contains(out, "E2EE") {
		t.Fatalf("expected relay QR output to show E2EE label, got:\n%s", out)
	}
	if !strings.Contains(out, "https://541ba9e5.multigravity.app") {
		t.Fatalf("expected relay QR output to show dedicated portal URL, got:\n%s", out)
	}
	byoOut := FormatPairingQRCode("r-541ba9e5.relay.example.com", 443, "testcode123", true, "192.168.50.99")
	if strings.Contains(byoOut, "multigravity.app") {
		t.Fatalf("expected self-hosted relay QR output not to show official portal URL, got:\n%s", byoOut)
	}
	for _, host := range []string{"r-541ba9e5", "r-541ba9e5.jiuge.space", "r-541ba9e5.tokyo.jiuge.space", "sid.relay.example.com"} {
		if !isRelayDomainLabel(host) {
			t.Errorf("expected isRelayDomainLabel(%q) == true", host)
		}
	}
	for _, host := range []string{"825a5a50", "825a5a50.jiuge.space", "192.168.50.99"} {
		if isRelayDomainLabel(host) {
			t.Errorf("expected isRelayDomainLabel(%q) == false", host)
		}
	}
}

func TestHasLegacyNonE2EEDevices_IgnoresWebAndLocalBrowsers(t *testing.T) {
	store, err := NewAuthStore(t.TempDir() + "/auth.json")
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	defer store.Close()

	// All native devices E2EE-ready + a LAN desktop web browser without E2EE: must NOT trigger legacy CF Dual-Track
	_ = store.AddDevice(PairedDevice{DeviceID: "ios-1", Platform: "ios", E2EEReady: true})
	_ = store.AddDevice(PairedDevice{DeviceID: "web-1", Platform: "web", E2EEReady: false})
	_ = store.AddDevice(PairedDevice{DeviceID: "pwa-1", Platform: "pwa", E2EEReady: false})
	if store.HasLegacyNonE2EEDevices() {
		t.Fatalf("expected web/pwa non-E2EE sessions not to trigger legacy CF Dual-Track")
	}

	// Adding a genuine legacy native mobile app MUST still return true
	_ = store.AddDevice(PairedDevice{DeviceID: "android-old", Platform: "android", E2EEReady: false})
	if !store.HasLegacyNonE2EEDevices() {
		t.Fatalf("expected legacy non-E2EE android app to trigger HasLegacyNonE2EEDevices() == true")
	}
}

func TestHasLegacyNonE2EEDevices_IgnoresStaleZombieDevices(t *testing.T) {
	store, err := NewAuthStore(t.TempDir() + "/auth.json")
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	defer store.Close()

	now := time.Now()
	// E2EE-ready active device + zombie legacy phones inactive > 14 days must NOT keep CF alive
	_ = store.AddDevice(PairedDevice{
		DeviceID:   "ios-modern",
		Platform:   "ios",
		E2EEReady:  true,
		CreatedAt:  now.Add(-30 * 24 * time.Hour),
		LastSeenAt: now.Add(-1 * time.Hour),
	})
	_ = store.AddDevice(PairedDevice{
		DeviceID:   "ios-zombie-seen",
		Platform:   "ios",
		E2EEReady:  false,
		CreatedAt:  now.Add(-40 * 24 * time.Hour),
		LastSeenAt: now.Add(-15 * 24 * time.Hour),
	})
	_ = store.AddDevice(PairedDevice{
		DeviceID:  "android-zombie-created",
		Platform:  "android",
		E2EEReady: false,
		CreatedAt: now.Add(-20 * 24 * time.Hour),
	})
	if store.hasLegacyNonE2EEDevicesAt(now) {
		t.Fatalf("expected stale legacy devices (>14d inactive) not to trigger Dual-Track CF")
	}

	// A recently created legacy device (within 14d, LastSeenAt zero) MUST still return true
	_ = store.AddDevice(PairedDevice{
		DeviceID:  "android-recent-created",
		Platform:  "android",
		E2EEReady: false,
		CreatedAt: now.Add(-2 * 24 * time.Hour),
	})
	if !store.hasLegacyNonE2EEDevicesAt(now) {
		t.Fatalf("expected legacy device created within 14d to trigger HasLegacyNonE2EEDevices() == true")
	}

	// Removing that device and adding one seen 3 days ago MUST still return true, then expire after 14d
	_ = store.RemoveDevice("android-recent-created")
	_ = store.AddDevice(PairedDevice{
		DeviceID:   "ios-recent-seen",
		Platform:   "ios",
		E2EEReady:  false,
		CreatedAt:  now.Add(-30 * 24 * time.Hour),
		LastSeenAt: now.Add(-3 * 24 * time.Hour),
	})
	if !store.hasLegacyNonE2EEDevicesAt(now) {
		t.Fatalf("expected legacy device seen 3d ago to trigger HasLegacyNonE2EEDevices() == true")
	}
	if store.hasLegacyNonE2EEDevicesAt(now.Add(12 * 24 * time.Hour)) {
		t.Fatalf("expected legacy device to stop triggering Dual-Track CF once inactive > 14d")
	}
}

func TestResolveCustomDomainEndpoint(t *testing.T) {
	tests := []struct {
		name          string
		raw           string
		localPort     int
		localSSL      bool
		nativeTLSPort int
		wantHost      string
		wantPort      int
		wantSSL       bool
		wantURL       string
		wantOK        bool
	}{
		{
			name:      "bare public domain behind 443 reverse proxy",
			raw:       "mgy.example.com",
			localPort: 58900,
			wantHost:  "mgy.example.com",
			wantPort:  443,
			wantSSL:   true,
			wantURL:   "https://mgy.example.com",
			wantOK:    true,
		},
		{
			name:      "https url with path",
			raw:       "https://mgy.example.com/chat/",
			localPort: 58900,
			wantHost:  "mgy.example.com",
			wantPort:  443,
			wantSSL:   true,
			wantURL:   "https://mgy.example.com",
			wantOK:    true,
		},
		{
			name:          "bare public domain with native TLS listener",
			raw:           "home.example.com",
			localPort:     58900,
			nativeTLSPort: 58943,
			wantHost:      "home.example.com",
			wantPort:      58943,
			wantSSL:       true,
			wantURL:       "https://home.example.com:58943",
			wantOK:        true,
		},
		{
			name:          "explicit custom port overrides native TLS port",
			raw:           "home.example.com:8443",
			localPort:     58900,
			nativeTLSPort: 58943,
			wantHost:      "home.example.com",
			wantPort:      8443,
			wantSSL:       true,
			wantURL:       "https://home.example.com:8443",
			wantOK:        true,
		},
		{
			name:      "bracketed IPv6 public address with port",
			raw:       "[2408:8207:1::1]:58943",
			localPort: 58900,
			wantHost:  "2408:8207:1::1",
			wantPort:  58943,
			wantSSL:   true,
			wantURL:   "https://[2408:8207:1::1]:58943",
			wantOK:    true,
		},
		{
			name:      "explicit http tailscale address",
			raw:       "http://100.64.10.2:58900",
			localPort: 58900,
			wantHost:  "100.64.10.2",
			wantPort:  58900,
			wantSSL:   false,
			wantURL:   "http://100.64.10.2:58900",
			wantOK:    true,
		},
		{
			name:      "empty input",
			raw:       "   ",
			localPort: 58900,
			wantOK:    false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h, p, s, u, ok := ResolveCustomDomainEndpoint(tc.raw, tc.localPort, tc.localSSL, tc.nativeTLSPort)
			if ok != tc.wantOK {
				t.Fatalf("ok=%v want %v", ok, tc.wantOK)
			}
			if !ok {
				return
			}
			if h != tc.wantHost || p != tc.wantPort || s != tc.wantSSL || u != tc.wantURL {
				t.Fatalf("got (%q, %d, %v, %q), want (%q, %d, %v, %q)", h, p, s, u, tc.wantHost, tc.wantPort, tc.wantSSL, tc.wantURL)
			}
		})
	}
}

func TestAuthHandler_NewPairingSession_CustomDomainPromotedToPrimary443(t *testing.T) {
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "pair-admin-token")
	store, err := NewAuthStore(t.TempDir() + "/auth.json")
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	defer store.Close()
	pm := NewPairingManager()
	h := NewAuthHandler(store, pm, "192.168.0.71", 58900, false)
	h.SetEndpoints("192.168.0.71", "mgy.example.com")

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/session", nil)
	req.Header.Set("Authorization", "Bearer pair-admin-token")
	rr := httptest.NewRecorder()
	h.HandleNewPairingSession(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("session status %d: %s", rr.Code, rr.Body.String())
	}
	var resp struct {
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !strings.Contains(resp.URI, "host=mgy.example.com") {
		t.Fatalf("expected custom domain as primary host, got %s", resp.URI)
	}
	if !strings.Contains(resp.URI, "lan=192.168.0.71") {
		t.Fatalf("expected LAN host retained alongside custom domain, got %s", resp.URI)
	}
	if strings.Contains(resp.URI, "port=58900") {
		t.Fatalf("custom domain behind 443 reverse proxy must not advertise port=58900: %s", resp.URI)
	}
}

func TestAuthHandler_NewPairingSession_CustomDomainWithNativeTLS(t *testing.T) {
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "pair-admin-token")
	store, err := NewAuthStore(t.TempDir() + "/auth.json")
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	defer store.Close()
	pm := NewPairingManager()
	h := NewAuthHandler(store, pm, "192.168.0.71", 58900, false)
	h.SetEndpoints("192.168.0.71", "home.example.com")
	h.SetNativeTLSPort(58943)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/session", nil)
	req.Header.Set("Authorization", "Bearer pair-admin-token")
	rr := httptest.NewRecorder()
	h.HandleNewPairingSession(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("session status %d: %s", rr.Code, rr.Body.String())
	}
	var resp struct {
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !strings.Contains(resp.URI, "host=home.example.com") || !strings.Contains(resp.URI, "port=58943") || !strings.Contains(resp.URI, "ssl=1") {
		t.Fatalf("expected native TLS custom domain URI, got %s", resp.URI)
	}
	if !strings.Contains(resp.URI, "lan=192.168.0.71") {
		t.Fatalf("expected LAN host retained, got %s", resp.URI)
	}
}

func TestAuthHandler_IgnoresPlaceholderCustomMgyURL(t *testing.T) {
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "pair-admin-token")
	store, err := NewAuthStore(t.TempDir() + "/auth.json")
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	defer store.Close()
	pm := NewPairingManager()
	h := NewAuthHandler(store, pm, "192.168.0.71", 58900, false)
	h.SetEndpoints("192.168.0.71", "cf.example.com")
	h.SetCloudflareURL("https://custom.mgy")

	for _, ep := range h.GetEndpoints() {
		if strings.Contains(ep.URL, "custom.mgy") {
			t.Fatalf("placeholder custom.mgy must not be advertised: %+v", ep)
		}
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/session", nil)
	req.Header.Set("Authorization", "Bearer pair-admin-token")
	rr := httptest.NewRecorder()
	h.HandleNewPairingSession(rr, req)
	var resp struct {
		URI string `json:"uri"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &resp)
	if strings.Contains(resp.URI, "custom.mgy") {
		t.Fatalf("placeholder custom.mgy must not appear in pairing URI: %s", resp.URI)
	}
	if !strings.Contains(resp.URI, "host=cf.example.com") {
		t.Fatalf("expected real custom domain promoted in pairing URI: %s", resp.URI)
	}
}

func TestAuthHandler_DynamicLANURLRefreshAndHeader(t *testing.T) {
	store, err := NewAuthStore(t.TempDir() + "/auth.json")
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	defer store.Close()

	devToken := "lan-refresh-test-token"
	if err := store.AddDevice(PairedDevice{
		DeviceID:   "dev_lan_test",
		DeviceName: "iPhone",
		Platform:   "ios",
		TokenHash:  HashToken(devToken),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	pm := NewPairingManager()
	h := NewAuthHandler(store, pm, "192.168.50.9", 58900, false)
	defer h.Close()
	h.SetEndpoints("192.168.50.9", "")
	h.SetCloudEndpoint("https://r-825a5a50.hk2.multigravity.app", "relay_v1")

	currentIP := "192.168.50.9"
	h.SetLANIPResolver(func() string { return currentIP })

	if got := h.LANURL(); got != "http://192.168.50.9:58900" {
		t.Fatalf("initial LANURL = %q, want http://192.168.50.9:58900", got)
	}

	// Simulate DHCP / interface switch and expired TTL
	currentIP = "192.168.50.227"
	h.mu.Lock()
	h.lanHostRefreshedAt = time.Now().Add(-lanHostRefreshTTL - time.Second)
	h.mu.Unlock()

	if got := h.LANURL(); got != "http://192.168.50.227:58900" {
		t.Fatalf("refreshed LANURL = %q, want http://192.168.50.227:58900", got)
	}

	// Authenticated /api/v1/auth/endpoints includes X-Antigravity-Lan-URL header & updated lan endpoint
	reqAuthed := httptest.NewRequest(http.MethodGet, "/api/v1/auth/endpoints", nil)
	reqAuthed.Header.Set("Authorization", "Bearer "+devToken)
	reqAuthed.Header.Set("CF-Connecting-IP", "203.0.113.10")
	rrAuthed := httptest.NewRecorder()
	h.HandleEndpoints(rrAuthed, reqAuthed)
	if got := rrAuthed.Header().Get("X-Antigravity-Lan-URL"); got != "http://192.168.50.227:58900" {
		t.Fatalf("authed HandleEndpoints X-Antigravity-Lan-URL = %q, want http://192.168.50.227:58900", got)
	}
	if !strings.Contains(rrAuthed.Body.String(), `"http://192.168.50.227:58900"`) {
		t.Fatalf("authed HandleEndpoints body missing refreshed LAN URL: %s", rrAuthed.Body.String())
	}

	// Unauthenticated external request must NOT receive X-Antigravity-Lan-URL
	reqUnauth := httptest.NewRequest(http.MethodGet, "/api/v1/auth/endpoints", nil)
	reqUnauth.Header.Set("CF-Connecting-IP", "203.0.113.10")
	rrUnauth := httptest.NewRecorder()
	h.HandleEndpoints(rrUnauth, reqUnauth)
	if got := rrUnauth.Header().Get("X-Antigravity-Lan-URL"); got != "" {
		t.Fatalf("unauthenticated HandleEndpoints leaked X-Antigravity-Lan-URL = %q", got)
	}
}


