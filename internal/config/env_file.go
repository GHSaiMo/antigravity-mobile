package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"antigravity-mobile/internal/securefile"
)

// GetActiveEnvPath returns the active .env file path to update.
// Priority:
// 1. Explicit MULTIGRAVITY_ENV environment variable (if non-empty)
// 2. Global user data directory (~/.multigravity/.env or MULTIGRAVITY_DATA_DIR/.env)
// Never falls back to CWD ./.env to avoid polluting or trusting arbitrary workspace files.
func GetActiveEnvPath() string {
	if custom := strings.TrimSpace(os.Getenv("MULTIGRAVITY_ENV")); custom != "" {
		if abs, err := filepath.Abs(custom); err == nil {
			return abs
		}
		return custom
	}

	// Global data dir
	dataDir := GetDataDir()
	return filepath.Join(dataDir, ".env")
}

// UpdateEnvVariables updates or adds key-value pairs in the active .env file.
// It preserves existing comments and formatting, uncomments matching keys,
// appends new keys, and updates os.Setenv in the active process.
func UpdateEnvVariables(updates map[string]string) (string, error) {
	if len(updates) == 0 {
		return "", nil
	}

	// SEC: Reject CR/LF/NUL injection in keys or values (and '=' or blank keys) before touching disk.
	for k, v := range updates {
		if strings.TrimSpace(k) == "" {
			return "", fmt.Errorf("invalid env variable key: must not be empty")
		}
		if strings.ContainsAny(k, "=\r\n\x00") {
			return "", fmt.Errorf("invalid env variable key %q: contains forbidden characters", k)
		}
		if strings.ContainsAny(v, "\r\n\x00") {
			return "", fmt.Errorf("invalid env variable value for %q: contains forbidden newline or NUL character", k)
		}
	}

	targetPath := GetActiveEnvPath()
	targetDir := filepath.Dir(targetPath)
	if err := os.MkdirAll(targetDir, 0700); err != nil {
		return targetPath, fmt.Errorf("failed to create config dir: %w", err)
	}

	var lines []string
	var existingContent []byte
	if b, err := os.ReadFile(targetPath); err == nil {
		existingContent = b
	} else if !errors.Is(err, os.ErrNotExist) {
		return targetPath, fmt.Errorf("failed to read existing env file: %w", err)
	}

	if len(existingContent) > 0 {
		raw := strings.ReplaceAll(string(existingContent), "\r\n", "\n")
		raw = strings.TrimSuffix(raw, "\n")
		lines = strings.Split(raw, "\n")
	}

	handled := make(map[string]bool)
	var newLines []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		// Check active definition: KEY=VALUE
		if !strings.HasPrefix(trimmed, "#") && strings.Contains(trimmed, "=") {
			parts := strings.SplitN(trimmed, "=", 2)
			k := strings.TrimSpace(parts[0])
			if newVal, ok := updates[k]; ok {
				newLines = append(newLines, fmt.Sprintf("%s=%s", k, newVal))
				handled[k] = true
				continue
			}
		}

		// Check commented definition: # KEY=VALUE or # KEY=
		if strings.HasPrefix(trimmed, "#") {
			commentContent := strings.TrimSpace(strings.TrimPrefix(trimmed, "#"))
			if strings.Contains(commentContent, "=") {
				parts := strings.SplitN(commentContent, "=", 2)
				k := strings.TrimSpace(parts[0])
				if newVal, ok := updates[k]; ok && newVal != "" {
					newLines = append(newLines, fmt.Sprintf("%s=%s", k, newVal))
					handled[k] = true
					continue
				}
			}
		}

		newLines = append(newLines, line)
	}

	// Append any keys not yet handled
	for k, v := range updates {
		if !handled[k] && v != "" {
			newLines = append(newLines, fmt.Sprintf("%s=%s", k, v))
		}
	}

	output := strings.Join(newLines, "\n")
	if !strings.HasSuffix(output, "\n") {
		output += "\n"
	}

	if err := securefile.WriteFileAtomic(targetPath, []byte(output)); err != nil {
		return targetPath, fmt.Errorf("failed to write env file: %w", err)
	}

	// Update current runtime environment
	for k, v := range updates {
		if !isLegacyUnprefixedPushEnvKey(k) {
			_ = os.Setenv(k, v)
		}
	}
	syncLoadedDotEnvUpdates(updates)

	return targetPath, nil
}
