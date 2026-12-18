package inspector

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// DaemonDirStatus is a redacted, read-only summary of the Antigravity language_server discovery
// files under one specific data directory. It never carries CSRF tokens.
type DaemonDirStatus struct {
	Running   bool
	PID       int
	HTTPSPort int
	HTTPPort  int
	LSVersion string
}

// probeDaemonCmdlines resolves live process command lines for PIDs (empty for dead PIDs).
// Overridable in tests.
var probeDaemonCmdlines = lookupProcessCmdlinesBatch

// isLiveAntigravityDaemonCmdline verifies that a live process command line belongs to an
// Antigravity language_server or CLI process so stale daemon discovery files whose PID was
// later recycled by an unrelated OS process never produce false-positive "running" states.
// Unlike ClassifyDaemonProcessCmdline, it intentionally ignores invocation-scoped MGY_EXCLUDE_*
// env vars so listing sibling profiles stays independent of the caller's own profile config.
func isLiveAntigravityDaemonCmdline(cmdline string) bool {
	cmd := strings.TrimSpace(cmdline)
	if cmd == "" ||
		strings.Contains(cmd, "grep") ||
		strings.Contains(cmd, "<defunct>") ||
		strings.Contains(cmd, "multicall") {
		return false
	}
	if IsAntigravityProcessBase(ExtractCmdExecutableBase(cmd)) {
		return true
	}
	return IsAntigravityCLIProcess("", cmd)
}

// ProbeDaemonDir inspects <agDataDir>/daemon/{hub,ls}_*.json and CLI v1.6.0+ cli-server.json for
// exactly the given Antigravity data directory and reports whether a live language_server owns one
// of them. Unlike DiscoverDaemonCandidates it ignores MGY_ANTIGRAVITY_DATA_DIR, strict pinning, and
// $HOME defaults, so callers can inventory several isolated profiles side by side without attaching
// to any of them.
func ProbeDaemonDir(agDataDir string) DaemonDirStatus {
	dir := strings.TrimSpace(agDataDir)
	if dir == "" {
		return DaemonDirStatus{}
	}
	daemonDir := filepath.Join(filepath.Clean(dir), "daemon")

	type entry struct {
		info    daemonDiscoveryInfo
		modTime time.Time
	}
	var entries []entry
	var pids []int
	seenPID := make(map[int]struct{})
	for _, pattern := range []string{"hub_*.json", "ls_*.json", cliServerDiscoveryFilename} {
		matches, err := filepath.Glob(filepath.Join(daemonDir, pattern))
		if err != nil {
			continue
		}
		for _, f := range matches {
			st, err := os.Lstat(f)
			if err != nil || !st.Mode().IsRegular() || st.Size() > maxDaemonDiscoveryFileBytes {
				continue
			}
			raw, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			var d daemonDiscoveryInfo
			if err := json.Unmarshal(raw, &d); err != nil || d.PID <= 0 {
				continue
			}
			if !normalizeDaemonDiscoveryInfo(&d, isCLIServerDiscoveryFilename(filepath.Base(f))) {
				continue
			}
			d.CSRFToken = ""
			entries = append(entries, entry{info: d, modTime: st.ModTime()})
			if _, dup := seenPID[d.PID]; !dup {
				seenPID[d.PID] = struct{}{}
				pids = append(pids, d.PID)
			}
		}
	}
	if len(entries) == 0 {
		return DaemonDirStatus{}
	}

	live := probeDaemonCmdlines(pids)
	sort.SliceStable(entries, func(a, b int) bool { return entries[a].modTime.After(entries[b].modTime) })
	for _, e := range entries {
		if !isLiveAntigravityDaemonCmdline(live[e.info.PID]) {
			continue
		}
		return DaemonDirStatus{
			Running:   true,
			PID:       e.info.PID,
			HTTPSPort: e.info.HTTPSPort,
			HTTPPort:  e.info.HTTPPort,
			LSVersion: strings.TrimSpace(e.info.LSVersion),
		}
	}
	return DaemonDirStatus{}
}
