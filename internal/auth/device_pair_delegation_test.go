package auth

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/e2ee"
)

func setupDelegationTestHandler(t *testing.T) (*AuthHandler, *AuthStore, *PairingManager) {
	t.Helper()
	t.Setenv("MGY_ALLOW_MOBILE_PAIR_DELEGATION", "")
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "test-admin-secret-token")

	store, err := NewAuthStore(filepath.Join(t.TempDir(), "devices.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	pm := NewPairingManager()
	h := NewAuthHandler(store, pm, "192.168.50.10", 58900, false)
	t.Cleanup(func() { h.Close() })

	id, err := e2ee.GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity: %v", err)
	}
	h.SetE2EEIdentity(id)
	h.SetRelayURL("https://r-test1234.hk1.multigravity.app")
	h.SetGatewayIdentity("gw_test", "MacBook Pro")
	return h, store, pm
}

func addTestPairedDevice(t *testing.T, store *AuthStore, id, name, platform, issuedBy string) string {
	t.Helper()
	token := "tok_" + id + "_secret_0123456789abcdef0123456789abcdef"
	err := store.AddDevice(PairedDevice{
		DeviceID:         id,
		DeviceName:       name,
		Platform:         platform,
		TokenHash:        HashToken(token),
		CreatedAt:        time.Now(),
		LastSeenAt:       time.Now(),
		LastSeenIP:       "192.168.50.22",
		IssuedByDeviceID: issuedBy,
	})
	if err != nil {
		t.Fatalf("AddDevice(%s): %v", id, err)
	}
	return token
}

func TestDevicePairDelegation_FullLifecycleAndTargetedRevoke(t *testing.T) {
	h, store, _ := setupDelegationTestHandler(t)
	iosTok := addTestPairedDevice(t, store, "dev_root_ios", "My iPhone", "ios", "")

	// 1. Root iOS phone creates delegated pairing session
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/device-pair-session", nil)
	req.Header.Set("Authorization", "Bearer "+iosTok)
	rec := httptest.NewRecorder()
	h.HandleDevicePairSession(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST create status = %d body=%s, want 200", rec.Code, rec.Body.String())
	}

	var created struct {
		SessionID  string `json:"session_id"`
		Code       string `json:"code"`
		URI        string `json:"uri"`
		WebURL     string `json:"web_url"`
		HostName   string `json:"host_name"`
		TTLSeconds int    `json:"ttl_seconds"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal create resp: %v", err)
	}
	if created.SessionID == "" || len(created.Code) != 64 {
		t.Fatalf("unexpected session payload: %+v", created)
	}
	if !strings.HasPrefix(created.URI, "agy://pair?") || !strings.Contains(created.URI, "pk=") {
		t.Fatalf("expected agy://pair URI with pk=, got %q", created.URI)
	}
	if created.WebURL != "https://r-test1234.hk1.multigravity.app" || strings.Contains(created.WebURL, created.Code) {
		t.Fatalf("expected clean relay web_url without code, got %q", created.WebURL)
	}
	if created.TTLSeconds != int(DelegatedPairingTTL.Seconds()) {
		t.Fatalf("ttl_seconds = %d, want %d", created.TTLSeconds, int(DelegatedPairingTTL.Seconds()))
	}
	if created.HostName != "MacBook Pro" {
		t.Fatalf("host_name = %q, want MacBook Pro", created.HostName)
	}

	// 2. Pending poll returns status=pending
	pollReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/device-pair-session/"+created.SessionID, nil)
	pollReq.Header.Set("Authorization", "Bearer "+iosTok)
	pollRec := httptest.NewRecorder()
	h.HandleDevicePairSession(pollRec, pollReq)
	if pollRec.Code != http.StatusOK {
		t.Fatalf("GET poll status = %d body=%s", pollRec.Code, pollRec.Body.String())
	}
	var pendingOut PairingSessionOutcome
	if err := json.Unmarshal(pollRec.Body.Bytes(), &pendingOut); err != nil || pendingOut.Status != PairingStatusPending {
		t.Fatalf("unexpected pending poll: %+v err=%v", pendingOut, err)
	}

	// 3. New desktop browser pairs using the delegated code
	pairBody, _ := json.Marshal(PairRequest{
		PairingCode: created.Code,
		DeviceName:  "Chrome on macOS",
		Platform:    "pwa",
	})
	pairReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/pair", bytes.NewReader(pairBody))
	pairRec := httptest.NewRecorder()
	h.HandlePair(pairRec, pairReq)
	if pairRec.Code != http.StatusOK {
		t.Fatalf("HandlePair with delegated code status = %d body=%s", pairRec.Code, pairRec.Body.String())
	}
	var pairResp PairResponse
	if err := json.Unmarshal(pairRec.Body.Bytes(), &pairResp); err != nil {
		t.Fatalf("unmarshal PairResponse: %v", err)
	}

	// Verify IssuedByDeviceID persisted on new device
	newDev, ok := store.ValidateToken(pairResp.DeviceToken)
	if !ok || newDev == nil {
		t.Fatalf("new device token did not validate")
	}
	if newDev.IssuedByDeviceID != "dev_root_ios" || newDev.IssuedByDeviceName != "My iPhone" {
		t.Fatalf("expected issuer attribution dev_root_ios/My iPhone, got %q/%q", newDev.IssuedByDeviceID, newDev.IssuedByDeviceName)
	}
	if pairResp.CanDelegatePair {
		t.Fatalf("delegated pair response must advertise can_delegate_pair=false")
	}

	// Verify direct desktop pairing advertises can_delegate_pair=true for mobile and false for PWA
	directSess, err := h.pairingMgr.GenerateSession(DefaultPairingTTL)
	if err != nil {
		t.Fatalf("GenerateSession: %v", err)
	}
	directBody, _ := json.Marshal(PairRequest{
		PairingCode: directSess.Code,
		DeviceName:  "Primary Android",
		Platform:    "android",
	})
	directRec := httptest.NewRecorder()
	h.HandlePair(directRec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/pair", bytes.NewReader(directBody)))
	if directRec.Code != http.StatusOK {
		t.Fatalf("direct android pair = %d body=%s", directRec.Code, directRec.Body.String())
	}
	var directResp PairResponse
	if err := json.Unmarshal(directRec.Body.Bytes(), &directResp); err != nil {
		t.Fatalf("unmarshal direct PairResponse: %v", err)
	}
	if !directResp.CanDelegatePair {
		t.Fatalf("direct mobile pair response must advertise can_delegate_pair=true")
	}

	// Verify CanRequestDelegatePairing matches issuer eligibility
	rootReq := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
	rootReq.Header.Set("Authorization", "Bearer "+iosTok)
	if !h.CanRequestDelegatePairing(rootReq) {
		t.Fatalf("root ios device should report CanRequestDelegatePairing=true")
	}
	secReq := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
	secReq.Header.Set("Authorization", "Bearer "+pairResp.DeviceToken)
	if h.CanRequestDelegatePairing(secReq) {
		t.Fatalf("delegated device should report CanRequestDelegatePairing=false")
	}

	// 4. Issuing phone polls and observes paired outcome + device metadata
	pollReq2 := httptest.NewRequest(http.MethodGet, "/api/v1/auth/device-pair-session/"+created.SessionID, nil)
	pollReq2.Header.Set("Authorization", "Bearer "+iosTok)
	pollRec2 := httptest.NewRecorder()
	h.HandleDevicePairSession(pollRec2, pollReq2)
	if pollRec2.Code != http.StatusOK {
		t.Fatalf("GET poll after pair status = %d body=%s", pollRec2.Code, pollRec2.Body.String())
	}
	var pairedOut PairingSessionOutcome
	if err := json.Unmarshal(pollRec2.Body.Bytes(), &pairedOut); err != nil {
		t.Fatalf("unmarshal paired outcome: %v", err)
	}
	if pairedOut.Status != PairingStatusPaired || pairedOut.Device == nil || pairedOut.Device.DeviceID != pairResp.DeviceID {
		t.Fatalf("unexpected paired outcome: %+v", pairedOut)
	}

	// 5. Targeted revoke removes ONLY the newly paired device
	revReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/device-pair-session/"+created.SessionID+"/revoke-device", nil)
	revReq.Header.Set("Authorization", "Bearer "+iosTok)
	revRec := httptest.NewRecorder()
	h.HandleDevicePairSession(revRec, revReq)
	if revRec.Code != http.StatusOK {
		t.Fatalf("POST revoke-device status = %d body=%s", revRec.Code, revRec.Body.String())
	}
	if _, stillValid := store.ValidateToken(pairResp.DeviceToken); stillValid {
		t.Fatalf("revoked device token must no longer validate")
	}
	if _, rootStillValid := store.ValidateToken(iosTok); !rootStillValid {
		t.Fatalf("root issuing phone token must remain valid")
	}
}

func TestDevicePairDelegation_SingleActiveCodeAndCancel(t *testing.T) {
	h, store, _ := setupDelegationTestHandler(t)
	androidTok := addTestPairedDevice(t, store, "dev_root_android", "Pixel 9", "android", "")

	create := func() (string, string) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/device-pair-session", nil)
		req.Header.Set("Authorization", "Bearer "+androidTok)
		rec := httptest.NewRecorder()
		h.HandleDevicePairSession(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("create failed: %d %s", rec.Code, rec.Body.String())
		}
		var out struct {
			SessionID string `json:"session_id"`
			Code      string `json:"code"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out.SessionID, out.Code
	}

	sess1, code1 := create()
	sess2, code2 := create()

	// Creating sess2 must automatically invalidate sess1's unconsumed code
	b1, _ := json.Marshal(PairRequest{PairingCode: code1, DeviceName: "Browser", Platform: "pwa"})
	r1 := httptest.NewRecorder()
	h.HandlePair(r1, httptest.NewRequest(http.MethodPost, "/api/v1/auth/pair", bytes.NewReader(b1)))
	if r1.Code != http.StatusUnauthorized {
		t.Fatalf("superseded code1 should fail with 401, got %d", r1.Code)
	}

	// Explicitly canceling sess2 must invalidate code2
	delReq := httptest.NewRequest(http.MethodDelete, "/api/v1/auth/device-pair-session/"+sess2, nil)
	delReq.Header.Set("Authorization", "Bearer "+androidTok)
	delRec := httptest.NewRecorder()
	h.HandleDevicePairSession(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("DELETE cancel status = %d body=%s", delRec.Code, delRec.Body.String())
	}

	b2, _ := json.Marshal(PairRequest{PairingCode: code2, DeviceName: "Browser", Platform: "pwa"})
	r2 := httptest.NewRecorder()
	h.HandlePair(r2, httptest.NewRequest(http.MethodPost, "/api/v1/auth/pair", bytes.NewReader(b2)))
	if r2.Code != http.StatusUnauthorized {
		t.Fatalf("canceled code2 should fail with 401, got %d", r2.Code)
	}
	_ = sess1
}

func TestDevicePairDelegation_SecurityGates(t *testing.T) {
	h, store, _ := setupDelegationTestHandler(t)
	rootIOSTok := addTestPairedDevice(t, store, "dev_root_ios", "Root iPhone", "ios", "")
	otherIOSTok := addTestPairedDevice(t, store, "dev_other_ios", "Other iPhone", "ios", "")
	delegatedIOSTok := addTestPairedDevice(t, store, "dev_child_ipad", "Child iPad", "ios", "dev_root_ios")
	pwaTok := addTestPairedDevice(t, store, "dev_web_pwa", "Chrome", "pwa", "")
	watchTok := addTestPairedDevice(t, store, "dev_watch", "Apple Watch", "watchos", "")

	// 1. Platform gate: PWA and Watch forbidden
	for _, tc := range []struct {
		name string
		tok  string
		want int
	}{
		{"pwa_forbidden", pwaTok, http.StatusForbidden},
		{"watch_forbidden", watchTok, http.StatusForbidden},
		{"depth_exceeded", delegatedIOSTok, http.StatusForbidden},
		{"admin_token_rejected", "test-admin-secret-token", http.StatusUnauthorized},
		{"guest_token_rejected", GuestTokenPrefix + "fake", http.StatusForbidden},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/device-pair-session", nil)
		req.Header.Set("Authorization", "Bearer "+tc.tok)
		rec := httptest.NewRecorder()
		h.HandleDevicePairSession(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("%s: got %d (%s), want %d", tc.name, rec.Code, rec.Body.String(), tc.want)
		}
	}

	// 2. Cookie-only auth (no Bearer) rejected even with valid device token in cookie
	cookieReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/device-pair-session", nil)
	cookieReq.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: rootIOSTok})
	cookieRec := httptest.NewRecorder()
	h.HandleDevicePairSession(cookieRec, cookieReq)
	if cookieRec.Code != http.StatusUnauthorized {
		t.Fatalf("cookie-only auth must be 401, got %d", cookieRec.Code)
	}

	// 3. E2EE cross-device mismatch rejected
	mismatchReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/device-pair-session", nil)
	mismatchReq.Header.Set("Authorization", "Bearer "+rootIOSTok)
	mismatchReq = mismatchReq.WithContext(e2ee.WithE2EEDecrypted(mismatchReq.Context(), "dev_other_ios"))
	mismatchRec := httptest.NewRecorder()
	h.HandleDevicePairSession(mismatchRec, mismatchReq)
	if mismatchRec.Code != http.StatusUnauthorized {
		t.Fatalf("E2EE cross-device mismatch must be 401, got %d", mismatchRec.Code)
	}

	// 4. Cross-device session isolation: otherIOSTok cannot poll, cancel, or revoke rootIOSTok's session
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/device-pair-session", nil)
	createReq.Header.Set("Authorization", "Bearer "+rootIOSTok)
	createRec := httptest.NewRecorder()
	h.HandleDevicePairSession(createRec, createReq)
	if createRec.Code != http.StatusOK {
		t.Fatalf("root create failed: %d", createRec.Code)
	}
	var created struct {
		SessionID string `json:"session_id"`
	}
	_ = json.Unmarshal(createRec.Body.Bytes(), &created)

	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/auth/device-pair-session/" + created.SessionID},
		{http.MethodDelete, "/api/v1/auth/device-pair-session/" + created.SessionID},
		{http.MethodPost, "/api/v1/auth/device-pair-session/" + created.SessionID + "/revoke-device"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Header.Set("Authorization", "Bearer "+otherIOSTok)
		rec := httptest.NewRecorder()
		h.HandleDevicePairSession(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("foreign device %s %s: got %d, want 404", tc.method, tc.path, rec.Code)
		}
	}

	// 5. Host kill switch MGY_ALLOW_MOBILE_PAIR_DELEGATION=false disables creation
	t.Setenv("MGY_ALLOW_MOBILE_PAIR_DELEGATION", "false")
	offReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/device-pair-session", nil)
	offReq.Header.Set("Authorization", "Bearer "+rootIOSTok)
	offRec := httptest.NewRecorder()
	h.HandleDevicePairSession(offRec, offReq)
	if offRec.Code != http.StatusForbidden {
		t.Fatalf("disabled delegation must return 403, got %d (%s)", offRec.Code, offRec.Body.String())
	}

	// 6. Rate limit: 3 creations per minute per device, 4th returns 429
	t.Setenv("MGY_ALLOW_MOBILE_PAIR_DELEGATION", "true")
	// rootIOSTok already used 1 slot above; 2 more succeed, 4th fails with 429
	for i := 0; i < 2; i++ {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/device-pair-session", nil)
		r.Header.Set("Authorization", "Bearer "+rootIOSTok)
		rr := httptest.NewRecorder()
		h.HandleDevicePairSession(rr, r)
		if rr.Code != http.StatusOK {
			t.Fatalf("attempt %d want 200, got %d (%s)", i+2, rr.Code, rr.Body.String())
		}
	}
	rlReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/device-pair-session", nil)
	rlReq.Header.Set("Authorization", "Bearer "+rootIOSTok)
	rlRec := httptest.NewRecorder()
	h.HandleDevicePairSession(rlRec, rlReq)
	if rlRec.Code != http.StatusTooManyRequests {
		t.Fatalf("4th create within 1m must be 429, got %d (%s)", rlRec.Code, rlRec.Body.String())
	}
}
