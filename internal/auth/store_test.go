package auth

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	_ = os.Setenv("AUTH_SALT", "unit-test-auth-salt")
	os.Exit(m.Run())
}

func TestAuthStore_AddAndValidate(t *testing.T) {
	tempDir := t.TempDir()
	storePath := filepath.Join(tempDir, "auth_store.json")

	store, err := NewAuthStore(storePath)
	if err != nil {
		t.Fatalf("failed to create auth store: %v", err)
	}

	token := "tok_secret1234567890abcdef"
	dev := PairedDevice{
		DeviceID:   "dev_test01",
		DeviceName: "iPhone 15",
		Platform:   "ios",
		TokenHash:  HashToken(token),
		CreatedAt:  time.Now(),
		LastSeenAt: time.Now(),
		LastSeenIP: "192.168.1.100",
	}

	if err := store.AddDevice(dev); err != nil {
		t.Fatalf("failed to add device: %v", err)
	}

	// Validate valid token
	foundDev, ok := store.ValidateToken(token)
	if !ok {
		t.Fatalf("expected token to be valid")
	}
	if foundDev.DeviceID != dev.DeviceID {
		t.Errorf("expected device ID %s, got %s", dev.DeviceID, foundDev.DeviceID)
	}

	// Validate invalid token
	_, ok = store.ValidateToken("tok_invalid")
	if ok {
		t.Errorf("expected invalid token to fail")
	}

	// Reload from disk and verify persistence
	store2, err := NewAuthStore(storePath)
	if err != nil {
		t.Fatalf("failed to reload auth store: %v", err)
	}
	foundDev2, ok := store2.ValidateToken(token)
	if !ok || foundDev2.DeviceID != dev.DeviceID {
		t.Errorf("expected device to persist across reloads")
	}

	// Test RemoveDevice
	if err := store2.RemoveDevice(dev.DeviceID); err != nil {
		t.Fatalf("failed to remove device: %v", err)
	}
	_, ok = store2.ValidateToken(token)
	if ok {
		t.Errorf("expected removed device token to be invalid")
	}
}

func TestResolvePath(t *testing.T) {
	home, _ := os.UserHomeDir()
	res := ResolvePath("~/test/path")
	expected := filepath.Join(home, "test/path")
	if res != expected {
		t.Errorf("expected %s, got %s", expected, res)
	}

	normal := "/tmp/file.json"
	if ResolvePath(normal) != normal {
		t.Errorf("expected %s, got %s", normal, ResolvePath(normal))
	}
}

func TestAuthStore_LegacyTokenCompatibility(t *testing.T) {
	tempDir := t.TempDir()
	storePath := filepath.Join(tempDir, "auth_store_legacy.json")

	store, err := NewAuthStore(storePath)
	if err != nil {
		t.Fatalf("failed to create auth store: %v", err)
	}

	rawToken := "tok_legacy_token_12345"
	// Manually insert device with legacy unsalted hash
	legacyDev := PairedDevice{
		DeviceID:   "dev_legacy_01",
		DeviceName: "Legacy iPad",
		Platform:   "ios",
		TokenHash:  LegacyHashToken(rawToken),
		CreatedAt:  time.Now(),
		LastSeenAt: time.Now(),
	}

	if err := store.AddDevice(legacyDev); err != nil {
		t.Fatalf("failed to add legacy device: %v", err)
	}

	// ValidateToken MUST succeed using legacy fallback
	dev, ok := store.ValidateToken(rawToken)
	if !ok {
		t.Fatalf("expected legacy unsalted token to validate successfully")
	}
	if dev.DeviceID != "dev_legacy_01" {
		t.Errorf("expected device ID dev_legacy_01, got %s", dev.DeviceID)
	}

	// Wait for background in-place migration goroutine to finish writing
	time.Sleep(150 * time.Millisecond)
}

func TestAuthStore_TokenRotation(t *testing.T) {
	tempDir := t.TempDir()
	storePath := filepath.Join(tempDir, "auth_store_rotation.json")

	store, err := NewAuthStore(storePath)
	if err != nil {
		t.Fatalf("failed to create auth store: %v", err)
	}

	oldToken := "tok_initial_token_111"
	newToken := "tok_rotated_token_222"

	dev := PairedDevice{
		DeviceID:   "dev_rotate_01",
		DeviceName: "My Phone",
		Platform:   "ios",
		TokenHash:  HashToken(oldToken),
		CreatedAt:  time.Now(),
	}
	_ = store.AddDevice(dev)

	// Old token valid
	if _, ok := store.ValidateToken(oldToken); !ok {
		t.Fatalf("expected old token to be valid initially")
	}

	// Rotate token for same device
	dev.TokenHash = HashToken(newToken)
	_ = store.AddDevice(dev)

	// Old token MUST be revoked (no orphan active tokens)
	if _, ok := store.ValidateToken(oldToken); ok {
		t.Errorf("expected old token to be revoked after rotation, but was still valid!")
	}

	// New token MUST be valid
	if _, ok := store.ValidateToken(newToken); !ok {
		t.Errorf("expected new token to be valid after rotation")
	}
}

func TestAuthStore_ClearAll(t *testing.T) {
	tempDir := t.TempDir()
	storePath := filepath.Join(tempDir, "auth_store_clear.json")

	store, err := NewAuthStore(storePath)
	if err != nil {
		t.Fatalf("failed to create auth store: %v", err)
	}

	for i := 1; i <= 3; i++ {
		token := "tok_device_" + string(rune('0'+i))
		dev := PairedDevice{
			DeviceID:   "dev_0" + string(rune('0'+i)),
			DeviceName: "Phone " + string(rune('0'+i)),
			Platform:   "ios",
			TokenHash:  HashToken(token),
			CreatedAt:  time.Now(),
		}
		if err := store.AddDevice(dev); err != nil {
			t.Fatalf("failed to add device: %v", err)
		}
	}

	if len(store.ListDevices()) != 3 {
		t.Fatalf("expected 3 devices, got %d", len(store.ListDevices()))
	}
	if !store.HasDevices() {
		t.Fatalf("expected HasDevices to be true")
	}

	// Test ClearAll
	cleared, err := store.ClearAll()
	if err != nil {
		t.Fatalf("ClearAll failed: %v", err)
	}
	if cleared != 3 {
		t.Errorf("expected cleared count 3, got %d", cleared)
	}
	if len(store.ListDevices()) != 0 {
		t.Errorf("expected 0 devices after ClearAll, got %d", len(store.ListDevices()))
	}
	if store.HasDevices() {
		t.Errorf("expected HasDevices to be false after ClearAll")
	}

	// Verify persistence
	store2, err := NewAuthStore(storePath)
	if err != nil {
		t.Fatalf("failed to reload auth store: %v", err)
	}
	t.Cleanup(store2.Close)
	if len(store2.ListDevices()) != 0 {
		t.Errorf("expected 0 devices in reloaded store, got %d", len(store2.ListDevices()))
	}
}

func TestAuthStore_PersistSnapshotSkipsStaleSeq(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "auth_store_seq.json")
	store, err := NewAuthStore(storePath)
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(store.Close)

	tok1 := "tok_seq_device_1"
	tok2 := "tok_seq_device_2"
	if err := store.AddDevice(PairedDevice{DeviceID: "dev_1", DeviceName: "One", TokenHash: HashToken(tok1), CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	// Take a stale snapshot (seq=2) before adding dev_2 (seq=3)
	store.mu.Lock()
	staleSnap, staleSeq := store.snapshotLocked()
	store.mu.Unlock()

	if err := store.AddDevice(PairedDevice{DeviceID: "dev_2", DeviceName: "Two", TokenHash: HashToken(tok2), CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}

	// Attempting to persist staleSnap out-of-order MUST be ignored so dev_2 is not lost (P1-5).
	if err := store.persistSnapshot(staleSnap, staleSeq); err != nil {
		t.Fatal(err)
	}

	reloaded, err := NewAuthStore(storePath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reloaded.Close)
	if _, ok := reloaded.ValidateToken(tok2); !ok {
		t.Fatalf("stale snapshot overwrote newly paired device dev_2!")
	}
}

func TestAuthStore_E2EEAEADCacheHitAndInvalidation(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "auth_store_aead.json")
	store, err := NewAuthStore(storePath)
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(store.Close)

	key1 := make([]byte, 32)
	key2 := make([]byte, 32)
	for i := range key1 {
		key1[i] = byte(i + 1)
		key2[i] = byte(i + 101)
	}

	dev := PairedDevice{
		DeviceID:   "dev_aead_1",
		DeviceName: "iPhone",
		Platform:   "ios",
		TokenHash:  HashToken("tok_aead_1"),
		CreatedAt:  time.Now(),
	}
	if err := store.AddDevice(dev); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.GetDeviceE2EEAEAD(dev.DeviceID); ok {
		t.Fatal("expected no cached AEAD before key is set")
	}

	if err := store.SetDeviceE2EEKey(dev.DeviceID, key1); err != nil {
		t.Fatalf("SetDeviceE2EEKey: %v", err)
	}
	aead1a, ok := store.GetDeviceE2EEAEAD(dev.DeviceID)
	if !ok || aead1a == nil {
		t.Fatal("expected AEAD after SetDeviceE2EEKey")
	}
	aead1b, ok := store.GetDeviceE2EEAEAD(dev.DeviceID)
	if !ok || aead1a != aead1b {
		t.Fatal("expected repeated GetDeviceE2EEAEAD to return cached AEAD instance")
	}

	nonce := make([]byte, aead1a.NonceSize())
	ct1 := aead1a.Seal(nil, nonce, []byte("hello-e2ee"), []byte("aad"))

	// Rotate key -> cached AEAD must be invalidated and replaced immediately.
	if err := store.SetDeviceE2EEKey(dev.DeviceID, key2); err != nil {
		t.Fatalf("SetDeviceE2EEKey rotate: %v", err)
	}
	aead2, ok := store.GetDeviceE2EEAEAD(dev.DeviceID)
	if !ok || aead2 == nil {
		t.Fatal("expected rotated AEAD")
	}
	if aead2 == aead1a {
		t.Fatal("expected rotated key to produce a new AEAD instance")
	}
	if _, err := aead2.Open(nil, nonce, ct1, []byte("aad")); err == nil {
		t.Fatal("expected rotated AEAD to reject ciphertext sealed with old key")
	}

	// Reload from disk -> lazy populate cache on first lookup.
	reloaded, err := NewAuthStore(storePath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reloaded.Close)
	aeadReloaded, ok := reloaded.GetDeviceE2EEAEAD(dev.DeviceID)
	if !ok || aeadReloaded == nil {
		t.Fatal("expected reloaded store to construct & cache AEAD")
	}
	ct2 := aead2.Seal(nil, nonce, []byte("after-rotate"), []byte("aad"))
	plain, err := aeadReloaded.Open(nil, nonce, ct2, []byte("aad"))
	if err != nil || string(plain) != "after-rotate" {
		t.Fatalf("reloaded AEAD failed to decrypt: plain=%q err=%v", string(plain), err)
	}

	// RemoveDevice invalidates cache.
	if err := store.RemoveDevice(dev.DeviceID); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.GetDeviceE2EEAEAD(dev.DeviceID); ok {
		t.Fatal("expected RemoveDevice to invalidate cached AEAD")
	}

	// ClearAll invalidates cache.
	if err := reloaded.SetDeviceE2EEKey(dev.DeviceID, key1); err != nil {
		t.Fatal(err)
	}
	if _, err := reloaded.ClearAll(); err != nil {
		t.Fatal(err)
	}
	if _, ok := reloaded.GetDeviceE2EEAEAD(dev.DeviceID); ok {
		t.Fatal("expected ClearAll to invalidate cached AEAD")
	}
}

