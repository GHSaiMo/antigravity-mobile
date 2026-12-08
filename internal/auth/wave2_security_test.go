package auth

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuthHandler_EndpointsRateLimitIsolatedFromPairAndSession(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "auth_store.json")
	store, err := NewAuthStore(storePath)
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	defer store.Close()

	pm := NewPairingManager()
	h := NewAuthHandler(store, pm, "127.0.0.1", 58900, false)
	defer h.Close()

	// Shrink endpointsLimiter capacity so we can verify high-cardinality IP rotation
	// stays bounded via oldest-10% eviction (no global lockout) and saturating /endpoints
	// cannot affect /pair or /session.
	h.endpointsLimiter.maxEntries = 3
	for _, ip := range []string{"203.0.113.1:1001", "203.0.113.2:1002", "203.0.113.3:1003"} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/endpoints", nil)
		req.RemoteAddr = ip
		rec := httptest.NewRecorder()
		h.HandleEndpoints(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("initial /endpoints for %s = %d, want 200", ip, rec.Code)
		}
	}

	// 4th distinct IP evicts the oldest entry (no global lockout) while keeping map size <= maxEntries.
	overflowReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/endpoints", nil)
	overflowReq.RemoteAddr = "203.0.113.4:1004"
	overflowRec := httptest.NewRecorder()
	h.HandleEndpoints(overflowRec, overflowReq)
	if overflowRec.Code != http.StatusOK {
		t.Fatalf("expected /endpoints 4th IP to proceed via oldest eviction, got %d", overflowRec.Code)
	}
	h.endpointsLimiter.mu.Lock()
	epBucketCount := len(h.endpointsLimiter.buckets)
	h.endpointsLimiter.mu.Unlock()
	if epBucketCount > h.endpointsLimiter.maxEntries {
		t.Fatalf("endpointsLimiter exceeded maxEntries: %d > %d", epBucketCount, h.endpointsLimiter.maxEntries)
	}

	// Exhaust 203.0.113.4's per-IP /endpoints quota (60/min) -> 61st request MUST return 429.
	for i := 1; i < 60; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/endpoints", nil)
		req.RemoteAddr = "203.0.113.4:1004"
		rec := httptest.NewRecorder()
		h.HandleEndpoints(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d/60 on /endpoints = %d, want 200", i+1, rec.Code)
		}
	}
	rateLimitedReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/endpoints", nil)
	rateLimitedReq.RemoteAddr = "203.0.113.4:1004"
	rateLimitedRec := httptest.NewRecorder()
	h.HandleEndpoints(rateLimitedRec, rateLimitedReq)
	if rateLimitedRec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 61st /endpoints request from same IP to return 429, got %d", rateLimitedRec.Code)
	}

	// /session and /pair MUST still succeed despite /endpoints being completely exhausted!
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "test-admin-secret-token")
	sessReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/session", nil)
	sessReq.RemoteAddr = "203.0.113.4:1004"
	sessReq.Header.Set("Authorization", "Bearer test-admin-secret-token")
	sessRec := httptest.NewRecorder()
	h.HandleNewPairingSession(sessRec, sessReq)
	if sessRec.Code != http.StatusOK {
		t.Fatalf("expected /session to remain unaffected by /endpoints saturation, got %d body=%s", sessRec.Code, sessRec.Body.String())
	}

	var sessResp struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(sessRec.Body.Bytes(), &sessResp); err != nil || sessResp.Code == "" {
		t.Fatalf("failed to parse session code: err=%v body=%s", err, sessRec.Body.String())
	}

	pairBody, _ := json.Marshal(PairRequest{
		PairingCode: sessResp.Code,
		DeviceName:  "iPhone Test",
		Platform:    "ios",
	})
	pairReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/pair", bytes.NewReader(pairBody))
	pairReq.RemoteAddr = "203.0.113.4:1004"
	pairRec := httptest.NewRecorder()
	h.HandlePair(pairRec, pairReq)
	if pairRec.Code != http.StatusOK {
		t.Fatalf("expected /pair to remain unaffected by /endpoints saturation, got %d body=%s", pairRec.Code, pairRec.Body.String())
	}
}

func TestSecretPersistence_AtomicAndFailClosed_AdminTokenAndAuthSalt(t *testing.T) {
	// 1. Corrupt/empty admin_token MUST fail closed and NOT overwrite the file
	t.Run("corrupt_admin_token_fail_closed", func(t *testing.T) {
		dataDir := t.TempDir()
		t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "")
		t.Setenv("MULTIGRAVITY_DATA_DIR", dataDir)
		tokPath := filepath.Join(dataDir, "admin_token")
		if err := os.WriteFile(tokPath, []byte("   \n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, generated, err := EnsureAdminToken(true); err == nil || generated {
			t.Fatalf("expected fail-closed error on empty admin_token, got generated=%v err=%v", generated, err)
		}
		raw, _ := os.ReadFile(tokPath)
		if string(raw) != "   \n" {
			t.Fatalf("corrupt admin_token was overwritten: %q", string(raw))
		}
	})

	// 2. Unreadable admin_token (directory in place of file) MUST fail closed
	t.Run("unreadable_admin_token_fail_closed", func(t *testing.T) {
		dataDir := t.TempDir()
		t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "")
		t.Setenv("MULTIGRAVITY_DATA_DIR", dataDir)
		tokPath := filepath.Join(dataDir, "admin_token")
		if err := os.Mkdir(tokPath, 0o700); err != nil {
			t.Fatal(err)
		}
		if _, _, err := EnsureAdminToken(true); err == nil {
			t.Fatalf("expected error when admin_token path is unreadable directory")
		}
	})

	// 3. Atomic admin_token creation leaves 0600 file and zero leftover temp files
	t.Run("atomic_admin_token_create", func(t *testing.T) {
		dataDir := t.TempDir()
		t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "")
		t.Setenv("MULTIGRAVITY_DATA_DIR", dataDir)
		path, generated, err := EnsureAdminToken(true)
		if err != nil || !generated {
			t.Fatalf("EnsureAdminToken failed: generated=%v err=%v", generated, err)
		}
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Fatalf("admin_token mode = %o, want 0600", fi.Mode().Perm())
		}
		entries, _ := os.ReadDir(dataDir)
		for _, e := range entries {
			if strings.Contains(e.Name(), ".tmp-") {
				t.Fatalf("leftover temp file in dataDir: %s", e.Name())
			}
		}
	})

	// 4. Corrupt/empty auth_salt MUST fail closed and NOT overwrite the file
	t.Run("corrupt_auth_salt_fail_closed", func(t *testing.T) {
		dir := t.TempDir()
		saltPath := filepath.Join(dir, "auth_salt")
		if err := os.WriteFile(saltPath, []byte("\n\t "), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadOrCreateAuthSalt(filepath.Join(dir, "auth_store.json")); err == nil {
			t.Fatalf("expected error on corrupt/empty auth_salt")
		}
		raw, _ := os.ReadFile(saltPath)
		if string(raw) != "\n\t " {
			t.Fatalf("corrupt auth_salt was overwritten: %q", string(raw))
		}
	})

	// 5. Unwritable auth_salt dir MUST propagate persistence error
	t.Run("unwritable_auth_salt_propagates_error", func(t *testing.T) {
		base := t.TempDir()
		blocker := filepath.Join(base, "not-a-dir")
		if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadOrCreateAuthSalt(filepath.Join(blocker, "auth_store.json")); err == nil {
			t.Fatalf("expected persistence error when parent directory cannot be created")
		}
	})

	// 6. NewAuthStore propagates salt failure when AUTH_SALT is unset and auth_salt is corrupt
	t.Run("new_auth_store_fails_closed_on_corrupt_salt", func(t *testing.T) {
		t.Setenv("AUTH_SALT", "")
		resetAuthSaltCacheForTest()
		t.Cleanup(func() {
			resetAuthSaltCacheForTest()
		})
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "auth_salt"), []byte(""), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := NewAuthStore(filepath.Join(dir, "auth_store.json")); err == nil {
			t.Fatalf("expected NewAuthStore to fail closed on empty auth_salt")
		}
	})
}

func TestRepairRotatesCredentials_PurgesSessionsAndFiresDisconnectHook(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "auth_store.json")
	store, err := NewAuthStore(storePath)
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	defer store.Close()

	var rotatedIDs []string
	var removedIDs []string
	store.SetOnDeviceRotated(func(deviceID string) {
		rotatedIDs = append(rotatedIDs, deviceID)
	})
	store.SetOnDeviceRemoved(func(deviceID string) {
		removedIDs = append(removedIDs, deviceID)
	})

	pm := NewPairingManager()
	h := NewAuthHandler(store, pm, "127.0.0.1", 58900, false)
	defer h.Close()

	pairDevice := func(deviceKey, name string) PairResponse {
		sess, err := pm.GenerateSession(DefaultPairingTTL)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := json.Marshal(PairRequest{
			PairingCode: sess.Code,
			DeviceName:  name,
			Platform:    "ios",
			DeviceKey:   deviceKey,
		})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/pair", bytes.NewReader(body))
		req.RemoteAddr = "127.0.0.1:40000"
		rec := httptest.NewRecorder()
		h.HandlePair(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("pair %s failed: %d %s", name, rec.Code, rec.Body.String())
		}
		var resp PairResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		return resp
	}

	// Pair Device A and Device B
	devA := pairDevice("device-key-alpha-1234567890", "Phone A")
	devB := pairDevice("device-key-bravo-1234567890", "Phone B")
	if len(rotatedIDs) != 0 {
		t.Fatalf("initial pairs must not trigger onDeviceRotated, got %v", rotatedIDs)
	}

	// Issue WS tickets and sidecar sessions for both devices
	ticketA, err := store.IssueWSTicket(devA.DeviceID)
	if err != nil {
		t.Fatal(err)
	}
	sidecarA, err := store.IssueSidecarSession(devA.DeviceID)
	if err != nil {
		t.Fatal(err)
	}
	ticketB, err := store.IssueWSTicket(devB.DeviceID)
	if err != nil {
		t.Fatal(err)
	}
	sidecarB, err := store.IssueSidecarSession(devB.DeviceID)
	if err != nil {
		t.Fatal(err)
	}

	// Re-pair Device A using the same DeviceKey -> keeps DeviceID, rotates token!
	devARepaired := pairDevice("device-key-alpha-1234567890", "Phone A Re-paired")
	if devARepaired.DeviceID != devA.DeviceID {
		t.Fatalf("expected re-pair to keep deviceID %q, got %q", devA.DeviceID, devARepaired.DeviceID)
	}
	if devARepaired.DeviceToken == devA.DeviceToken {
		t.Fatalf("expected new device token on re-pair")
	}

	// Hook fired for devA
	if len(rotatedIDs) != 1 || rotatedIDs[0] != devA.DeviceID {
		t.Fatalf("expected onDeviceRotated([%s]), got %v", devA.DeviceID, rotatedIDs)
	}

	// Stale WS ticket & sidecar session for devA MUST be invalidated immediately
	if _, ok := store.ValidateWSTicket(ticketA); ok {
		t.Fatalf("expected stale wsTicket for re-paired device A to be invalidated")
	}
	if _, ok := store.ValidateSidecarSession(sidecarA); ok {
		t.Fatalf("expected stale sidecarSession for re-paired device A to be invalidated")
	}

	// Device B's sessions MUST remain valid
	if d, ok := store.ValidateSidecarSession(sidecarB); !ok || d.DeviceID != devB.DeviceID {
		t.Fatalf("expected device B sidecarSession to remain valid")
	}
	if d, ok := store.ValidateWSTicket(ticketB); !ok || d.DeviceID != devB.DeviceID {
		t.Fatalf("expected device B wsTicket to remain valid")
	}

	// Revoking device B purges its remaining sidecar session and fires onDeviceRemoved
	if err := store.RemoveDevice(devB.DeviceID); err != nil {
		t.Fatal(err)
	}
	if len(removedIDs) != 1 || removedIDs[0] != devB.DeviceID {
		t.Fatalf("expected onDeviceRemoved([%s]), got %v", devB.DeviceID, removedIDs)
	}
	if _, ok := store.sidecarSessions.Validate(sidecarB); ok {
		t.Fatalf("expected sidecarSession for revoked device B to be purged from store")
	}
}
