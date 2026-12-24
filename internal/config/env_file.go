package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"antigravity-mobile/internal/securefile"
)

var envFileMu sync.Mutex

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

	envFileMu.Lock()
	defer envFileMu.Unlock()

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

	// Pre-scan active KEY=VALUE lines so commented examples (# KEY=...) are never
	// uncommented into duplicate definitions when an active definition already exists.
	activeKeys := make(map[string]bool)
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "#") && strings.Contains(trimmed, "=") {
			parts := strings.SplitN(trimmed, "=", 2)
			if k := strings.TrimSpace(parts[0]); k != "" {
				activeKeys[k] = true
			}
		}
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
				if !activeKeys[k] && !handled[k] {
					if newVal, ok := updates[k]; ok && newVal != "" {
						newLines = append(newLines, fmt.Sprintf("%s=%s", k, newVal))
						handled[k] = true
						continue
					}
				}
			}
		}

		newLines = append(newLines, line)
	}

	// Append any keys not yet handled in deterministic key order.
	var appendKeys []string
	for k, v := range updates {
		if !handled[k] && v != "" {
			appendKeys = append(appendKeys, k)
		}
	}
	sort.Strings(appendKeys)
	for _, k := range appendKeys {
		newLines = append(newLines, fmt.Sprintf("%s=%s", k, updates[k]))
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

// ReadActiveEnvValues reads active KEY=VALUE definitions from GetActiveEnvPath()
// without mutating disk or process environment. Returns an empty map when the file does not exist.
func ReadActiveEnvValues() (string, map[string]string, error) {
	envFileMu.Lock()
	defer envFileMu.Unlock()

	targetPath := GetActiveEnvPath()
	values := make(map[string]string)

	b, err := os.ReadFile(targetPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return targetPath, values, nil
		}
		return targetPath, nil, fmt.Errorf("failed to read existing env file: %w", err)
	}

	raw := strings.ReplaceAll(string(b), "\r\n", "\n")
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || !strings.Contains(trimmed, "=") {
			continue
		}
		parts := strings.SplitN(trimmed, "=", 2)
		k := strings.TrimSpace(parts[0])
		if k == "" {
			continue
		}
		v := strings.TrimSpace(parts[1])
		if len(v) >= 2 && ((strings.HasPrefix(v, "\"") && strings.HasSuffix(v, "\"")) || (strings.HasPrefix(v, "'") && strings.HasSuffix(v, "'"))) {
			v = v[1 : len(v)-1]
		}
		values[k] = v
	}
	return targetPath, values, nil
}

// RemoveEnvVariables removes active KEY=VALUE lines for the given keys from GetActiveEnvPath()
// while preserving comments and unrelated keys. Returns the path and the keys that were removed.
// If the file does not exist or none of the keys are present, disk is not modified.
func RemoveEnvVariables(keys []string) (string, []string, error) {
	envFileMu.Lock()
	defer envFileMu.Unlock()

	targetPath := GetActiveEnvPath()
	if len(keys) == 0 {
		return targetPath, nil, nil
	}

	toRemove := make(map[string]bool, len(keys))
	for _, rawKey := range keys {
		k := strings.TrimSpace(rawKey)
		if k == "" {
			return targetPath, nil, fmt.Errorf("invalid env variable key: must not be empty")
		}
		if strings.ContainsAny(k, "=\r\n\x00") {
			return targetPath, nil, fmt.Errorf("invalid env variable key %q: contains forbidden characters", k)
		}
		toRemove[k] = true
	}

	existingContent, err := os.ReadFile(targetPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return targetPath, nil, nil
		}
		return targetPath, nil, fmt.Errorf("failed to read existing env file: %w", err)
	}

	raw := strings.ReplaceAll(string(existingContent), "\r\n", "\n")
	raw = strings.TrimSuffix(raw, "\n")
	var lines []string
	if raw != "" {
		lines = strings.Split(raw, "\n")
	}

	removedSet := make(map[string]bool)
	var removed []string
	var newLines []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "#") && strings.Contains(trimmed, "=") {
			parts := strings.SplitN(trimmed, "=", 2)
			k := strings.TrimSpace(parts[0])
			if toRemove[k] {
				if !removedSet[k] {
					removedSet[k] = true
					removed = append(removed, k)
				}
				continue
			}
		}
		newLines = append(newLines, line)
	}

	if len(removed) == 0 {
		return targetPath, nil, nil
	}

	output := ""
	if len(newLines) > 0 {
		output = strings.Join(newLines, "\n") + "\n"
	}
	if err := securefile.WriteFileAtomic(targetPath, []byte(output)); err != nil {
		return targetPath, nil, fmt.Errorf("failed to write env file: %w", err)
	}

	for _, k := range removed {
		if !isLegacyUnprefixedPushEnvKey(k) {
			_ = os.Unsetenv(k)
		}
	}
	syncLoadedDotEnvRemovals(removed)

	return targetPath, removed, nil
}
