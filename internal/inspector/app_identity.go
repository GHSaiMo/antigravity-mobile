package inspector

import (
	"context"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// AppBundleFromExecutable returns the outermost macOS .app bundle that contains exe, for example
// "/Applications/Antigravity.app" for ".../Antigravity.app/Contents/Resources/bin/language_server".
// It returns "" when exe is not inside an .app bundle.
func AppBundleFromExecutable(exe string) string {
	exe = strings.TrimSpace(exe)
	if exe == "" {
		return ""
	}
	cleaned := filepath.ToSlash(filepath.Clean(exe))
	parts := strings.Split(cleaned, "/")
	// Exclude the final path segment: exe itself must live inside the .app directory.
	for i := 0; i < len(parts)-1; i++ {
		seg := parts[i]
		if len(seg) > len(".app") && strings.EqualFold(seg[len(seg)-len(".app"):], ".app") {
			return filepath.FromSlash(strings.Join(parts[:i+1], "/"))
		}
	}
	return ""
}

const (
	maxProcessAncestorDepth = 6
	processAncestorsTTL     = 30 * time.Second
)

type cachedAncestors struct {
	pids      []int
	expiresAt time.Time
}

var (
	processAncestorsMu    sync.Mutex
	processAncestorsCache = map[int]cachedAncestors{}

	// parentPIDFn returns the parent PID of pid, or 0 when unknown. Test seam.
	parentPIDFn = defaultParentPID
)

// LookupProcessAncestors returns the ancestor PIDs of pid, nearest first, stopping before PID 1
// (launchd / init) and after depth levels (at most 6). It returns nil when nothing can be determined,
// including on Windows, where callers fall back to other signals. A process's ancestry does not
// change while it lives, so the walk is cached briefly per PID.
func LookupProcessAncestors(pid, depth int) []int {
	if pid <= 1 || depth <= 0 {
		return nil
	}
	if depth > maxProcessAncestorDepth {
		depth = maxProcessAncestorDepth
	}
	now := time.Now()
	processAncestorsMu.Lock()
	entry, ok := processAncestorsCache[pid]
	processAncestorsMu.Unlock()
	if !ok || !now.Before(entry.expiresAt) {
		entry = cachedAncestors{pids: walkProcessAncestors(pid), expiresAt: now.Add(processAncestorsTTL)}
		processAncestorsMu.Lock()
		if len(processAncestorsCache) >= 64 {
			processAncestorsCache = map[int]cachedAncestors{}
		}
		processAncestorsCache[pid] = entry
		processAncestorsMu.Unlock()
	}
	if len(entry.pids) > depth {
		return append([]int(nil), entry.pids[:depth]...)
	}
	return append([]int(nil), entry.pids...)
}

func walkProcessAncestors(pid int) []int {
	var chain []int
	seen := map[int]bool{pid: true}
	cur := pid
	for len(chain) < maxProcessAncestorDepth {
		parent := parentPIDFn(cur)
		if parent <= 1 || seen[parent] {
			break
		}
		seen[parent] = true
		chain = append(chain, parent)
		cur = parent
	}
	return chain
}

func defaultParentPID(pid int) int {
	if pid <= 1 || runtime.GOOS == "windows" {
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ps", "-o", "ppid=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return 0
	}
	ppid, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil || ppid < 0 {
		return 0
	}
	return ppid
}
