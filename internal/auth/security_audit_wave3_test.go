package auth

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/e2ee"
)

func TestAuthStore_ClearAllRevokesSessionsEvenWhenPersistFails(t *testing.T) {
	tmpDir := t.TempDir()
	storePath := filepath.Join(tmpDir, "auth.json")
	store, err := NewAuthStore(storePath)
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(store.Close)

	if err := store.AddDevice(PairedDevice{
		DeviceID:   "dev-clear-1",
		DeviceName: "Phone",
		Platform:   "ios",
		TokenHash:  HashToken("tok_clear_1"),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}
	ticket, err := store.IssueWSTicket("dev-clear-1")
	if err != nil {
		t.Fatalf("IssueWSTicket: %v", err)
	}
	sidecarSess, err := store.IssueSidecarSession("dev-clear-1")
	if err != nil {
		t.Fatalf("IssueSidecarSession: %v", err)
	}

	var onClearAllCalled atomic.Int32
	store.SetOnClearAll(func() {
		onClearAllCalled.Add(1)
	})

	// Replace storePath with a directory so persistSnapshot fails deterministically on all OSes.
	if err := os.Remove(storePath); err != nil {
		t.Fatalf("remove auth.json: %v", err)
	}
	if err := os.Mkdir(storePath, 0700); err != nil {
		t.Fatalf("mkdir auth.json conflict: %v", err)
	}

	if _, clearErr := store.ClearAll(); clearErr == nil {
		t.Fatal("expected ClearAll to return persist error when auth.json is a directory")
	}
	if onClearAllCalled.Load() != 1 {
		t.Fatalf("expected onClearAll callback to still run on persist error, called=%d", onClearAllCalled.Load())
	}
	if _, ok := store.PeekWSTicketDevice(ticket); ok {
		t.Fatal("expected WS tickets to be revoked even when ClearAll disk persist fails")
	}
	if _, ok := store.ValidateSidecarSession(sidecarSess); ok {
		t.Fatal("expected sidecar sessions to be revoked even when ClearAll disk persist fails")
	}
}

func TestAuthMiddleware_EnforcesE2EEDeviceIdentityAndRawFileCookieCSRF(t *testing.T) {
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(store.Close)

	tokA := "tok_e2ee_dev_a_1234567890"
	tokB := "tok_e2ee_dev_b_1234567890"
	for _, d := range []PairedDevice{
		{DeviceID: "dev-a", DeviceName: "A", Platform: "ios", TokenHash: HashToken(tokA), CreatedAt: time.Now()},
		{DeviceID: "dev-b", DeviceName: "B", Platform: "ios", TokenHash: HashToken(tokB), CreatedAt: time.Now()},
	} {
		if err := store.AddDevice(d); err != nil {
			t.Fatalf("AddDevice %s: %v", d.DeviceID, err)
		}
	}

	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "admin_secret_test_token_123456")

	ticketA, err := store.IssueWSTicket("dev-a")
	if err != nil {
		t.Fatalf("IssueWSTicket A: %v", err)
	}
	ticketB, err := store.IssueWSTicket("dev-b")
	if err != nil {
		t.Fatalf("IssueWSTicket B: %v", err)
	}
	sidecarB, err := store.IssueSidecarSession("dev-b")
	if err != nil {
		t.Fatalf("IssueSidecarSession B: %v", err)
	}

	mw := AuthMiddleware(store, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		dev, _ := DeviceFromContext(r.Context())
		if dev != nil {
			w.Header().Set("X-Authed-Device", dev.DeviceID)
		}
		w.WriteHeader(http.StatusOK)
	}))

	// 1. Cross-device ?ticket= inside E2EE RPC must be rejected (401) WITHOUT consuming dev-b's ticket.
	reqCrossTicket := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?path=a.txt&ticket="+ticketB, nil)
	reqCrossTicket.RemoteAddr = "203.0.113.10:443"
	reqCrossTicket.Header.Set("X-Forwarded-Proto", "https")
	reqCrossTicket = reqCrossTicket.WithContext(e2ee.WithE2EEDecrypted(reqCrossTicket.Context(), "dev-a"))
	rrCrossTicket := httptest.NewRecorder()
	mw.ServeHTTP(rrCrossTicket, reqCrossTicket)
	if rrCrossTicket.Code != http.StatusUnauthorized {
		t.Fatalf("cross-device E2EE ticket status = %d, want 401", rrCrossTicket.Code)
	}
	if owner, ok := store.PeekWSTicketDevice(ticketB); !ok || owner != "dev-b" {
		t.Fatalf("cross-device E2EE ticket check must NOT burn victim ticket (ok=%v owner=%q)", ok, owner)
	}

	// 2. Cross-device agy_sidecar_st cookie inside E2EE RPC must be rejected (401).
	reqCrossSidecar := httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/app.js", nil)
	reqCrossSidecar.RemoteAddr = "203.0.113.10:443"
	reqCrossSidecar.Header.Set("X-Forwarded-Proto", "https")
	reqCrossSidecar.AddCookie(&http.Cookie{Name: SidecarSessionCookieName, Value: sidecarB})
	reqCrossSidecar = reqCrossSidecar.WithContext(e2ee.WithE2EEDecrypted(reqCrossSidecar.Context(), "dev-a"))
	rrCrossSidecar := httptest.NewRecorder()
	mw.ServeHTTP(rrCrossSidecar, reqCrossSidecar)
	if rrCrossSidecar.Code != http.StatusUnauthorized {
		t.Fatalf("cross-device E2EE sidecar cookie status = %d, want 401", rrCrossSidecar.Code)
	}

	// 3. Admin bearer token smuggled inside dev-a's E2EE RPC must be rejected (401).
	reqAdminInE2EE := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
	reqAdminInE2EE.RemoteAddr = "203.0.113.10:443"
	reqAdminInE2EE.Header.Set("X-Forwarded-Proto", "https")
	reqAdminInE2EE.Header.Set("Authorization", "Bearer admin_secret_test_token_123456")
	reqAdminInE2EE = reqAdminInE2EE.WithContext(e2ee.WithE2EEDecrypted(reqAdminInE2EE.Context(), "dev-a"))
	rrAdminInE2EE := httptest.NewRecorder()
	mw.ServeHTTP(rrAdminInE2EE, reqAdminInE2EE)
	if rrAdminInE2EE.Code != http.StatusUnauthorized {
		t.Fatalf("admin token inside paired device E2EE RPC status = %d, want 401", rrAdminInE2EE.Code)
	}

	// 4. Matching device's own ticket inside E2EE RPC succeeds.
	reqOwnTicket := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?path=a.txt&ticket="+ticketA, nil)
	reqOwnTicket.RemoteAddr = "203.0.113.10:443"
	reqOwnTicket.Header.Set("X-Forwarded-Proto", "https")
	reqOwnTicket = reqOwnTicket.WithContext(e2ee.WithE2EEDecrypted(reqOwnTicket.Context(), "dev-a"))
	rrOwnTicket := httptest.NewRecorder()
	mw.ServeHTTP(rrOwnTicket, reqOwnTicket)
	if rrOwnTicket.Code != http.StatusOK || rrOwnTicket.Header().Get("X-Authed-Device") != "dev-a" {
		t.Fatalf("own E2EE ticket status=%d dev=%q, want 200/dev-a", rrOwnTicket.Code, rrOwnTicket.Header().Get("X-Authed-Device"))
	}

	// 5. Cross-origin cookie POST to /api/v1/files/raw must be blocked by CSRF check (403).
	reqRawCSRF := httptest.NewRequest(http.MethodPost, "/api/v1/files/raw", nil)
	reqRawCSRF.Host = "gw.example.com"
	reqRawCSRF.RemoteAddr = "203.0.113.10:443"
	reqRawCSRF.Header.Set("Origin", "https://evil.example")
	reqRawCSRF.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: tokA})
	rrRawCSRF := httptest.NewRecorder()
	mw.ServeHTTP(rrRawCSRF, reqRawCSRF)
	if rrRawCSRF.Code != http.StatusForbidden {
		t.Fatalf("cross-origin cookie POST /api/v1/files/raw status = %d, want 403", rrRawCSRF.Code)
	}
}
