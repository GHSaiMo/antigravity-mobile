package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/web"
)

func TestGatewayE2EERPC_BlocksSmuggledAdminTokenOnWhitelistedRoutes(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	const (
		adminTok = "admin_tok_gateway_wave4_0123456789abcdef"
		devATok  = "dev_a_tok_gateway_wave4_0123456789abcdef"
	)
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", adminTok)

	tmpDir := t.TempDir()
	authStore, err := auth.NewAuthStore(filepath.Join(tmpDir, "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(authStore.Close)

	keyA := make([]byte, e2ee.KeySize)
	for i := range keyA {
		keyA[i] = byte(i + 41)
	}
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:      "dev-a",
		DeviceName:    "iPhone A",
		Platform:      "ios",
		TokenHash:  auth.HashToken(devATok),
		E2EEKeyB64: base64.RawURLEncoding.EncodeToString(keyA),
		E2EEReady:  true,
		CreatedAt:     time.Now(),
	}); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}

	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58900, false)
	t.Cleanup(authHandler.Close)

	insp := inspector.NewInspector(10 * time.Second)
	p := proxy.NewProxy(insp)
	router := buildRouterWithOptions(authStore, authHandler, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{ListenLoopback: true}, routerOptions{})

	sendE2EERPC := func(inner e2ee.InnerHTTPRequest) *httptest.ResponseRecorder {
		plain, err := json.Marshal(inner)
		if err != nil {
			t.Fatalf("marshal inner: %v", err)
		}
		ct, err := e2ee.Encrypt(keyA, plain, e2ee.FrameAAD("dev-a", "c2s"))
		if err != nil {
			t.Fatalf("encrypt inner: %v", err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/rpc", bytes.NewReader(ct))
		req.RemoteAddr = "203.0.113.10:443"
		req.Header.Set(e2ee.HeaderDeviceID, "dev-a")
		req = req.WithContext(e2ee.WithRelayTransport(req.Context()))
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		return rr
	}

	// Smuggling MULTIGRAVITY_ADMIN_TOKEN inside dev-a's E2EE envelope must be rejected
	// at the outer E2EE boundary (401 invalid_auth) across whitelisted auth/admin/desktop routes.
	smuggledRoutes := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/v1/auth/ws-ticket"},
		{http.MethodGet, "/api/v1/devices"},
		{http.MethodPost, "/api/v1/auth/session"},
		{http.MethodGet, "/desktop"},
	}
	for _, rt := range smuggledRoutes {
		rr := sendE2EERPC(e2ee.InnerHTTPRequest{
			Method: rt.method,
			Path:   rt.path,
			Headers: map[string]string{
				"Authorization": "Bearer " + adminTok,
			},
		})
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("smuggled admin_token on %s %s: outer status = %d body=%s, want 401", rt.method, rt.path, rr.Code, rr.Body.String())
		}
		if got := rr.Header().Get("X-Mgy-Error"); got != "invalid_auth" {
			t.Fatalf("smuggled admin_token on %s %s: X-Mgy-Error = %q, want invalid_auth", rt.method, rt.path, got)
		}
	}

	// Legitimate dev-a own token on POST /api/v1/auth/ws-ticket succeeds and mints a dev-a ticket.
	rrOK := sendE2EERPC(e2ee.InnerHTTPRequest{
		Method: http.MethodPost,
		Path:   "/api/v1/auth/ws-ticket",
		Headers: map[string]string{
			"Authorization": "Bearer " + devATok,
		},
	})
	if rrOK.Code != http.StatusOK {
		t.Fatalf("legitimate dev-a ws-ticket RPC outer status = %d body=%s, want 200", rrOK.Code, rrOK.Body.String())
	}
	dec, err := e2ee.Decrypt(keyA, rrOK.Body.Bytes(), e2ee.FrameAAD("dev-a", "s2c"))
	if err != nil {
		t.Fatalf("decrypt RPC response: %v", err)
	}
	var innerResp e2ee.InnerHTTPResponse
	if err := json.Unmarshal(dec, &innerResp); err != nil {
		t.Fatalf("unmarshal innerResp: %v", err)
	}
	if innerResp.Status != http.StatusOK {
		t.Fatalf("inner ws-ticket status = %d, want 200", innerResp.Status)
	}
	rawBody, err := base64.StdEncoding.DecodeString(innerResp.BodyB64)
	if err != nil {
		t.Fatalf("decode inner body: %v", err)
	}
	var ticketPayload struct {
		Ticket string `json:"ticket"`
	}
	if err := json.Unmarshal(rawBody, &ticketPayload); err != nil || ticketPayload.Ticket == "" {
		t.Fatalf("unexpected inner ws-ticket body: %s", string(rawBody))
	}
	if owner, ok := authStore.PeekWSTicketDevice(ticketPayload.Ticket); !ok || owner != "dev-a" {
		t.Fatalf("minted ticket owner = %q (ok=%v), want dev-a", owner, ok)
	}
}
