package e2ee

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadOrCreateIdentity_AtomicAndFailClosed(t *testing.T) {
	t.Run("atomic_create_0600_and_reload", func(t *testing.T) {
		dir := t.TempDir()
		id1, err := LoadOrCreateIdentity(dir)
		if err != nil {
			t.Fatalf("LoadOrCreateIdentity: %v", err)
		}
		idPath := filepath.Join(dir, "e2ee_identity.json")
		fi, err := os.Stat(idPath)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Fatalf("identity file perm = %o, want 0600", fi.Mode().Perm())
		}
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if strings.Contains(e.Name(), ".tmp") {
				t.Fatalf("leftover temp file in dir: %s", e.Name())
			}
		}

		id2, err := LoadOrCreateIdentity(dir)
		if err != nil {
			t.Fatalf("reload LoadOrCreateIdentity: %v", err)
		}
		if id1.PublicKeyB64() != id2.PublicKeyB64() {
			t.Fatalf("reloaded public key mismatch")
		}
	})

	t.Run("corrupt_json_fails_closed_without_overwriting", func(t *testing.T) {
		dir := t.TempDir()
		idPath := filepath.Join(dir, "e2ee_identity.json")
		corrupt := []byte("{not-valid-json")
		if err := os.WriteFile(idPath, corrupt, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadOrCreateIdentity(dir); err == nil {
			t.Fatalf("expected error on corrupt e2ee_identity.json")
		}
		after, _ := os.ReadFile(idPath)
		if string(after) != string(corrupt) {
			t.Fatalf("corrupt e2ee_identity.json was overwritten: %q", string(after))
		}
	})

	t.Run("corrupt_key_bytes_fails_closed_without_overwriting", func(t *testing.T) {
		dir := t.TempDir()
		idPath := filepath.Join(dir, "e2ee_identity.json")
		badKey := []byte(`{"curve":"P-256","private_b64":"AAAA","public_b64":"BBBB"}`)
		if err := os.WriteFile(idPath, badKey, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadOrCreateIdentity(dir); err == nil {
			t.Fatalf("expected error on invalid P-256 key bytes")
		}
		after, _ := os.ReadFile(idPath)
		if string(after) != string(badKey) {
			t.Fatalf("invalid key e2ee_identity.json was overwritten")
		}
	})

	t.Run("unwritable_dir_propagates_error", func(t *testing.T) {
		base := t.TempDir()
		blocker := filepath.Join(base, "file-not-dir")
		if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadOrCreateIdentity(blocker); err == nil {
			t.Fatalf("expected error when dataDir is not a writable directory")
		}
	})
}
