package auth

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const adminTokenFileName = "admin_token"

// GetAdminToken returns the currently configured admin token from the environment.
func GetAdminToken() string {
	return strings.TrimSpace(os.Getenv("MULTIGRAVITY_ADMIN_TOKEN"))
}

// DefaultAdminTokenPath is where a generated admin token is stored.
func DefaultAdminTokenPath() string {
	dir := DefaultDataDir()
	return filepath.Join(dir, adminTokenFileName)
}

// writeSecretFileAtomic persists sensitive data to path atomically with 0600 permissions
// (CreateTemp + Chmod(0600) + Write + Sync + Close + Rename) and propagates any I/O error.
func writeSecretFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := f.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// EnsureAdminToken loads MULTIGRAVITY_ADMIN_TOKEN from the environment or a 0600 file.
// When a tunnel is enabled and no token file exists, a random token is generated and persisted atomically.
// Fails closed if an existing admin_token file is unreadable or empty/corrupt instead of overwriting it.
func EnsureAdminToken(tunnelEnabled bool) (path string, generated bool, err error) {
	if GetAdminToken() != "" {
		return "", false, nil
	}

	path = DefaultAdminTokenPath()
	b, readErr := os.ReadFile(path)
	if readErr == nil {
		tok := strings.TrimSpace(string(b))
		if tok == "" {
			return path, false, fmt.Errorf("admin_token file %s is empty or corrupt", path)
		}
		_ = os.Chmod(path, 0o600)
		if setErr := os.Setenv("MULTIGRAVITY_ADMIN_TOKEN", tok); setErr != nil {
			return path, false, setErr
		}
		return path, false, nil
	}
	if !os.IsNotExist(readErr) {
		return path, false, fmt.Errorf("read admin_token %s: %w", path, readErr)
	}

	if !tunnelEnabled {
		return "", false, nil
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", false, fmt.Errorf("generate admin token: %w", err)
	}
	tok := hex.EncodeToString(raw)
	if err := writeSecretFileAtomic(path, []byte(tok+"\n")); err != nil {
		return "", false, fmt.Errorf("persist admin_token %s: %w", path, err)
	}
	if err := os.Setenv("MULTIGRAVITY_ADMIN_TOKEN", tok); err != nil {
		return path, true, err
	}
	return path, true, nil
}
