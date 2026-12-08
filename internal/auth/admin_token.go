package auth

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"antigravity-mobile/internal/securefile"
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
		_ = securefile.Restrict(path)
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
	if err := securefile.WriteFileAtomic(path, []byte(tok+"\n")); err != nil {
		return "", false, fmt.Errorf("persist admin_token %s: %w", path, err)
	}
	if err := os.Setenv("MULTIGRAVITY_ADMIN_TOKEN", tok); err != nil {
		return path, true, err
	}
	return path, true, nil
}
