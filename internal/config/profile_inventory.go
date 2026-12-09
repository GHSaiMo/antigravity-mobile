package config

import (
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ParaGravityProfilesRoot returns ${PARAGRAVITY_PROFILES_DIR:-~/.antigravity-profiles} (with ~ expanded),
// or "" when no home directory can be resolved.
func ParaGravityProfilesRoot() string {
	if base := expandHomePrefix(os.Getenv("PARAGRAVITY_PROFILES_DIR")); base != "" {
		return filepath.Clean(base)
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, ".antigravity-profiles")
}

// GatewayProfilesRoot returns the directory holding isolated gateway profiles (~/.multigravity/profiles).
func GatewayProfilesRoot() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return filepath.Join(".multigravity", "profiles")
	}
	return filepath.Join(home, ".multigravity", "profiles")
}

// listValidProfileDirs returns the sorted names of sub-directories of root that are valid profile names.
// Symlinked entries are followed only when they resolve to directories; anything else is ignored.
func listValidProfileDirs(root string) []string {
	if strings.TrimSpace(root) == "" {
		return nil
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		valid, err := ValidateProfileName(e.Name())
		if err != nil || valid != e.Name() {
			continue
		}
		fi, err := os.Stat(filepath.Join(root, e.Name()))
		if err != nil || !fi.IsDir() {
			continue
		}
		names = append(names, valid)
	}
	sort.Strings(names)
	return names
}

// ListParaGravityProfiles lists ParaGravity profile names found under ParaGravityProfilesRoot().
func ListParaGravityProfiles() []string {
	return listValidProfileDirs(ParaGravityProfilesRoot())
}

// ListGatewayProfiles lists isolated gateway profile names found under GatewayProfilesRoot().
func ListGatewayProfiles() []string {
	return listValidProfileDirs(GatewayProfilesRoot())
}

// ReadEnvFileValue returns the first non-empty value among keys declared in a .env file, using the
// same KEY=VALUE / quote-stripping rules as LoadDotEnv. Unlike LoadDotEnv it is strictly read-only:
// it never mutates the process environment and never changes file permissions. Non-regular (e.g.
// symlinked, directory, FIFO) or oversized files are ignored.
func ReadEnvFileValue(path string, keys ...string) string {
	if strings.TrimSpace(path) == "" || len(keys) == 0 {
		return ""
	}
	lfi, err := os.Lstat(path)
	if err != nil || !lfi.Mode().IsRegular() || lfi.Size() > 1<<20 {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()

	found := make(map[string]string, len(keys))
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		if (strings.HasPrefix(val, "\"") && strings.HasSuffix(val, "\"")) ||
			(strings.HasPrefix(val, "'") && strings.HasSuffix(val, "'")) {
			if len(val) >= 2 {
				val = val[1 : len(val)-1]
			}
		}
		if trimmedVal := strings.TrimSpace(val); trimmedVal != "" {
			if _, seen := found[key]; !seen {
				found[key] = trimmedVal
			}
		}
	}
	for _, k := range keys {
		if v := strings.TrimSpace(found[k]); v != "" {
			return v
		}
	}
	return ""
}
