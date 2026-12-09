package auth

import (
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"

	"antigravity-mobile/internal/e2ee"
)

func TestHostcheck_SchemeMismatchAndAllowedOriginsWS(t *testing.T) {
	// HTTPS target must reject http:// origin on same host (default ports 80 vs 443).
	reqHTTPS := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	reqHTTPS.Host = "gw.example.com"
	reqHTTPS.TLS = &tls.ConnectionState{}
	reqHTTPS.Header.Set("Origin", "http://gw.example.com")
	if CookieWriteCSRFOK(reqHTTPS) {
		t.Fatalf("expected http:// Origin targeting HTTPS Host to be rejected")
	}

	// Non-HTTP(S) scheme must be rejected.
	reqFTP := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	reqFTP.Host = "gw.example.com"
	reqFTP.Header.Set("Origin", "ftp://gw.example.com")
	if CookieWriteCSRFOK(reqFTP) {
		t.Fatalf("expected ftp:// Origin to be rejected")
	}

	// Configured MULTIGRAVITY_ALLOWED_ORIGINS must allow WS even with Sec-Fetch-Site: cross-site.
	t.Setenv("MULTIGRAVITY_ALLOWED_ORIGINS", "https://trusted-app.example.org")
	reqWS := httptest.NewRequest(http.MethodGet, "/gateway/events", nil)
	reqWS.Host = "gw.example.com"
	reqWS.TLS = &tls.ConnectionState{}
	reqWS.Header.Set("Origin", "https://trusted-app.example.org")
	reqWS.Header.Set("Sec-Fetch-Site", "cross-site")
	if !CookieWSOriginOK(reqWS) {
		t.Fatalf("expected configured MULTIGRAVITY_ALLOWED_ORIGINS to pass CookieWSOriginOK")
	}
}

func TestHandleEndpoints_RedactsLANForDirectPublicAndRelayCallers(t *testing.T) {
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth_store.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	h := NewAuthHandler(store, NewPairingManager(), "0.0.0.0", 58900, false)
	defer h.Close()
	h.SetEndpoints("192.168.50.9", "gw.example.com")

	checkNoLAN := func(name string, r *http.Request) {
		t.Helper()
		rr := httptest.NewRecorder()
		h.HandleEndpoints(rr, r)
		if rr.Code != http.StatusOK {
			t.Fatalf("%s: status=%d", name, rr.Code)
		}
		var body struct {
			Endpoints []EndpointInfo `json:"endpoints"`
		}
		if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s: unmarshal: %v", name, err)
		}
		for _, ep := range body.Endpoints {
			if ep.Type == "lan" {
				t.Fatalf("%s: leaked LAN endpoint %q to unauthenticated external caller", name, ep.URL)
			}
		}
	}

	reqPub := httptest.NewRequest(http.MethodGet, "/api/v1/auth/endpoints", nil)
	reqPub.RemoteAddr = "203.0.113.10:55555"
	checkNoLAN("direct_public_ip", reqPub)

	reqRelay := httptest.NewRequest(http.MethodGet, "/api/v1/auth/endpoints", nil)
	reqRelay.RemoteAddr = "127.0.0.1:55555"
	reqRelay = reqRelay.WithContext(e2ee.WithRelayTransport(reqRelay.Context()))
	checkNoLAN("unproxied_relay", reqRelay)
}

func TestAuthMiddleware_EmitsInvalidAuthHeaderOnRevokedToken(t *testing.T) {
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth_store.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	mw := AuthMiddlewareWithPolicy(store, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), AuthPolicy{})

	req := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
	req.RemoteAddr = "203.0.113.9:4321"
	req.Header.Set("Authorization", "Bearer tok_revoked_invalid")
	rr := httptest.NewRecorder()
	mw.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
	if got := rr.Header().Get("X-Mgy-Error"); got != "invalid_auth" {
		t.Fatalf("expected X-Mgy-Error=invalid_auth, got %q", got)
	}
}

func TestAuthStore_LegacyMigrationCloseNoRace(t *testing.T) {
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth_store.json"))
	if err != nil {
		t.Fatal(err)
	}
	rawTok := "tok_legacy_migration_race_test"
	if err := store.AddDevice(PairedDevice{
		DeviceID:   "dev-legacy",
		DeviceName: "Legacy",
		Platform:   "ios",
		TokenHash:  LegacyHashToken(rawTok),
	}); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 20; i++ {
			_, _ = store.ValidateToken(rawTok)
		}
	}()
	go func() {
		defer wg.Done()
		store.Close()
	}()
	wg.Wait()
}
