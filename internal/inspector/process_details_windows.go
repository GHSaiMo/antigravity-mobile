//go:build windows

package inspector

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"antigravity-mobile/internal/procutil"
)

const (
	winProcessQueryLimitedInfo = 0x1000
	winStillActive             = 259
	winErrAccessDenied         = syscall.Errno(5)

	winCmdlineVerifiedTTL    = 5 * time.Minute
	winNoCmdlineVerifiedTTL  = 5 * time.Minute
	winNoCmdlineOpaqueTTL    = 2 * time.Minute
	winMissingPIDTTL         = 15 * time.Second
	winPIDCmdCacheCap        = 256
)

type winPIDProbe struct {
	alive         bool
	accessDenied  bool
	hasCreateTime bool
	createTime    uint64
}

func (p winPIDProbe) sameIdentity(other winPIDProbe) bool {
	if p.alive != other.alive || p.accessDenied != other.accessDenied || p.hasCreateTime != other.hasCreateTime {
		return false
	}
	if p.hasCreateTime {
		return p.createTime == other.createTime
	}
	return true
}

type winPIDCmdCacheKind uint8

const (
	winPIDCmdResolved winPIDCmdCacheKind = iota + 1
	winPIDCmdEmpty
	winPIDCmdAbsent
)

type winPIDCmdCacheEntry struct {
	kind          winPIDCmdCacheKind
	cmdline       string
	accessDenied  bool
	hasCreateTime bool
	createTime    uint64
	writtenSeq    uint64
	expiresAt     time.Time
}

func (e winPIDCmdCacheEntry) matchesProbe(p winPIDProbe) bool {
	if !p.alive || e.accessDenied != p.accessDenied || e.hasCreateTime != p.hasCreateTime {
		return false
	}
	if e.hasCreateTime {
		return e.createTime == p.createTime
	}
	return true
}

type winProcDetail struct {
	ProcessID      int    `json:"ProcessId"`
	ExecutablePath string `json:"ExecutablePath"`
	CommandLine    string `json:"CommandLine"`
}

var (
	modKernel32Proc        = syscall.NewLazyDLL("kernel32.dll")
	procOpenProcess        = modKernel32Proc.NewProc("OpenProcess")
	procGetExitCodeProcess = modKernel32Proc.NewProc("GetExitCodeProcess")
	procGetProcessTimes    = modKernel32Proc.NewProc("GetProcessTimes")
	procCloseHandle        = modKernel32Proc.NewProc("CloseHandle")

	winPIDCmdCacheMu sync.RWMutex
	winPIDCmdCache   = make(map[int]winPIDCmdCacheEntry)
	winPIDQuerySeq   atomic.Uint64

	// Optional race-safe test hooks for deterministic unit tests.
	winProbePIDHook   atomic.Pointer[func(int) winPIDProbe]
	winQueryBatchHook atomic.Pointer[func([]int) ([]winProcDetail, bool)]
)

func probeWindowsPID(pid int) winPIDProbe {
	if fn := winProbePIDHook.Load(); fn != nil && *fn != nil {
		return (*fn)(pid)
	}
	if pid <= 0 {
		return winPIDProbe{}
	}
	if procOpenProcess.Find() != nil || procGetExitCodeProcess.Find() != nil || procCloseHandle.Find() != nil {
		return winPIDProbe{alive: true}
	}
	h, _, err := procOpenProcess.Call(winProcessQueryLimitedInfo, 0, uintptr(uint32(pid)))
	if h == 0 {
		if err == winErrAccessDenied {
			return winPIDProbe{alive: true, accessDenied: true}
		}
		return winPIDProbe{}
	}
	defer procCloseHandle.Call(h)

	var exitCode uint32
	r1, _, _ := procGetExitCodeProcess.Call(h, uintptr(unsafe.Pointer(&exitCode)))
	if r1 != 0 && exitCode != winStillActive {
		return winPIDProbe{}
	}

	probe := winPIDProbe{alive: true}
	if procGetProcessTimes.Find() == nil {
		var creation, exit, kernel, user syscall.Filetime
		t1, _, _ := procGetProcessTimes.Call(
			h,
			uintptr(unsafe.Pointer(&creation)),
			uintptr(unsafe.Pointer(&exit)),
			uintptr(unsafe.Pointer(&kernel)),
			uintptr(unsafe.Pointer(&user)),
		)
		if t1 != 0 {
			probe.hasCreateTime = true
			probe.createTime = uint64(creation.HighDateTime)<<32 | uint64(creation.LowDateTime)
		}
	}
	return probe
}

// pidAlive reports whether pid currently refers to a running Windows process.
// Processes running under a higher UAC privilege token (ERROR_ACCESS_DENIED) are treated as alive
// so elevated Antigravity instances are never dropped.
func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	if pid == os.Getpid() {
		return true
	}
	return probeWindowsPID(pid).alive
}

func evictWindowsPIDCacheIfMatching(pid int, shouldEvict func(winPIDCmdCacheEntry, bool) bool) {
	winPIDCmdCacheMu.Lock()
	prev, exists := winPIDCmdCache[pid]
	if !shouldEvict(prev, exists) {
		winPIDCmdCacheMu.Unlock()
		return
	}
	if exists {
		delete(winPIDCmdCache, pid)
	}
	procCmdlineCacheMu.Lock()
	delete(procCmdlineCache, pid)
	procCmdlineCacheMu.Unlock()

	procDetailsCacheMu.Lock()
	delete(procDetailsCache, pid)
	procDetailsCacheMu.Unlock()
	winPIDCmdCacheMu.Unlock()
}

func storeWinPIDCmdCacheLocked(now time.Time, pid int, entry winPIDCmdCacheEntry) bool {
	if prev, exists := winPIDCmdCache[pid]; exists {
		if entry.writtenSeq < prev.writtenSeq {
			return false
		}
		if prev.hasCreateTime && entry.hasCreateTime && entry.createTime < prev.createTime {
			return false
		}
		winPIDCmdCache[pid] = entry
		return true
	}
	if len(winPIDCmdCache) >= winPIDCmdCacheCap {
		for k, v := range winPIDCmdCache {
			if !now.Before(v.expiresAt) {
				delete(winPIDCmdCache, k)
			}
		}
		if len(winPIDCmdCache) >= winPIDCmdCacheCap {
			var victim int
			var victimExp time.Time
			first := true
			for k, v := range winPIDCmdCache {
				if first || v.expiresAt.Before(victimExp) {
					victim = k
					victimExp = v.expiresAt
					first = false
				}
			}
			if !first {
				delete(winPIDCmdCache, victim)
			}
		}
	}
	winPIDCmdCache[pid] = entry
	return true
}

func parseWindowsProcessBatchJSON(out []byte) ([]winProcDetail, bool) {
	trimmed := strings.TrimSpace(string(out))
	if trimmed == "" {
		return nil, true
	}
	if strings.HasPrefix(trimmed, "[") {
		var rows []winProcDetail
		if err := json.Unmarshal([]byte(trimmed), &rows); err != nil {
			return nil, false
		}
		return rows, true
	}
	if strings.HasPrefix(trimmed, "{") {
		var single winProcDetail
		if err := json.Unmarshal([]byte(trimmed), &single); err != nil {
			return nil, false
		}
		return []winProcDetail{single}, true
	}
	return nil, false
}

func queryWindowsProcessBatch(chunk []int) ([]winProcDetail, bool) {
	if fn := winQueryBatchHook.Load(); fn != nil && *fn != nil {
		return (*fn)(chunk)
	}
	clauses := make([]string, len(chunk))
	for idx, pid := range chunk {
		clauses[idx] = fmt.Sprintf("ProcessId=%d", pid)
	}
	script := fmt.Sprintf(`$ProgressPreference='SilentlyContinue'; [Console]::OutputEncoding=[System.Text.Encoding]::UTF8; Get-CimInstance Win32_Process -Filter "%s" | Select-Object ProcessId,ExecutablePath,CommandLine | ConvertTo-Json -Compress`, strings.Join(clauses, " OR "))

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	out, err := procutil.HideWindow(exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)).Output()
	cancel()
	if err != nil {
		return nil, false
	}
	return parseWindowsProcessBatchJSON(out)
}

func lookupProcessDetails(pid int) ProcessDetails {
	querySeq := winPIDQuerySeq.Add(1)
	beforeProbe := probeWindowsPID(pid)
	if !beforeProbe.alive {
		evictWindowsPIDCacheIfMatching(pid, func(prev winPIDCmdCacheEntry, exists bool) bool {
			return exists && prev.writtenSeq <= querySeq && !probeWindowsPID(pid).alive
		})
		return ProcessDetails{}
	}
	rows, ok := queryWindowsProcessBatch([]int{pid})
	if !ok || len(rows) == 0 {
		return ProcessDetails{}
	}
	var info winProcDetail
	found := false
	for _, r := range rows {
		if r.ProcessID == pid || r.ProcessID == 0 {
			info = r
			found = true
			break
		}
	}
	if !found {
		return ProcessDetails{}
	}
	afterProbe := probeWindowsPID(pid)
	if !afterProbe.alive || !afterProbe.sameIdentity(beforeProbe) {
		evictWindowsPIDCacheIfMatching(pid, func(prev winPIDCmdCacheEntry, exists bool) bool {
			return exists && prev.writtenSeq <= querySeq && (!afterProbe.alive || !prev.matchesProbe(afterProbe))
		})
		return ProcessDetails{}
	}
	cmd := strings.TrimSpace(info.CommandLine)
	if cmd != "" {
		ttl := 30 * time.Second
		if afterProbe.hasCreateTime {
			ttl = winCmdlineVerifiedTTL
		}
		now := time.Now()
		winPIDCmdCacheMu.Lock()
		won := storeWinPIDCmdCacheLocked(now, pid, winPIDCmdCacheEntry{
			kind:          winPIDCmdResolved,
			cmdline:       cmd,
			accessDenied:  afterProbe.accessDenied,
			hasCreateTime: afterProbe.hasCreateTime,
			createTime:    afterProbe.createTime,
			writtenSeq:    querySeq,
			expiresAt:     now.Add(ttl),
		})
		sameIdentity := won
		if !won {
			// A newer concurrent lookup for the same live process committed first; keep its
			// cache entry, but still return the valid details we resolved for this process.
			if prev, exists := winPIDCmdCache[pid]; exists && prev.matchesProbe(afterProbe) {
				sameIdentity = true
			}
		}
		winPIDCmdCacheMu.Unlock()
		if !sameIdentity {
			return ProcessDetails{}
		}
	}
	return ProcessDetails{
		ExecutablePath: info.ExecutablePath,
		Version:        VersionFromCommandLine(cmd),
		CommandLine:    cmd,
	}
}

func lookupProcessCmdlinesBatch(pids []int) map[int]string {
	res := make(map[int]string, len(pids))
	if len(pids) == 0 {
		return res
	}

	querySeq := winPIDQuerySeq.Add(1)
	now := time.Now()
	seen := make(map[int]struct{}, len(pids))
	var needQuery []int
	probes := make(map[int]winPIDProbe, len(pids))

	for _, pid := range pids {
		if pid <= 0 {
			continue
		}
		if _, dup := seen[pid]; dup {
			continue
		}
		seen[pid] = struct{}{}

		if pid == os.Getpid() {
			if cmd := selfProcessCmdline(); cmd != "" {
				res[pid] = cmd
				continue
			}
		}

		// Single lightweight OpenProcess + GetExitCodeProcess + GetProcessTimes check:
		// avoids spawning PowerShell for dead PIDs and detects PID reuse via CreationTime.
		probe := probeWindowsPID(pid)
		if !probe.alive {
			winPIDCmdCacheMu.RLock()
			_, cachedDead := winPIDCmdCache[pid]
			winPIDCmdCacheMu.RUnlock()
			if cachedDead {
				evictWindowsPIDCacheIfMatching(pid, func(prev winPIDCmdCacheEntry, exists bool) bool {
					return exists && prev.writtenSeq <= querySeq && !probeWindowsPID(pid).alive
				})
			}
			continue
		}

		winPIDCmdCacheMu.RLock()
		entry, hasEntry := winPIDCmdCache[pid]
		winPIDCmdCacheMu.RUnlock()
		if hasEntry {
			if now.Before(entry.expiresAt) && entry.matchesProbe(probe) {
				if entry.kind == winPIDCmdResolved && entry.cmdline != "" {
					res[pid] = entry.cmdline
				}
				continue
			}
			// Identity changed (PID recycled): conditionally evict only if cache still holds an older entry.
			if !entry.matchesProbe(probe) {
				evictWindowsPIDCacheIfMatching(pid, func(prev winPIDCmdCacheEntry, exists bool) bool {
					return exists && prev.writtenSeq <= querySeq && !prev.matchesProbe(probe)
				})
			}
		}

		probes[pid] = probe
		needQuery = append(needQuery, pid)
	}

	if len(needQuery) == 0 {
		return res
	}

	const chunkSize = 32
	for start := 0; start < len(needQuery); start += chunkSize {
		end := start + chunkSize
		if end > len(needQuery) {
			end = len(needQuery)
		}
		chunk := needQuery[start:end]

		rows, ok := queryWindowsProcessBatch(chunk)
		if !ok {
			continue
		}

		byPID := make(map[int]winProcDetail, len(rows))
		for _, r := range rows {
			if r.ProcessID > 0 {
				byPID[r.ProcessID] = r
			}
		}

		cacheNow := time.Now()
		toStore := make(map[int]winPIDCmdCacheEntry, len(chunk))
		detailsToStore := make(map[int]ProcessDetails)

		for _, pid := range chunk {
			beforeProbe := probes[pid]
			// Re-verify PID identity after PowerShell returns so a PID that exited or was
			// recycled mid-query never caches stale metadata under the new process, and never
			// evicts a newer query's cache entry.
			afterProbe := probeWindowsPID(pid)
			if !afterProbe.alive || !afterProbe.sameIdentity(beforeProbe) {
				evictWindowsPIDCacheIfMatching(pid, func(prev winPIDCmdCacheEntry, exists bool) bool {
					return exists && prev.writtenSeq <= querySeq && (!afterProbe.alive || !prev.matchesProbe(afterProbe))
				})
				continue
			}

			r, foundRow := byPID[pid]
			if !foundRow {
				toStore[pid] = winPIDCmdCacheEntry{
					kind:          winPIDCmdAbsent,
					accessDenied:  afterProbe.accessDenied,
					hasCreateTime: afterProbe.hasCreateTime,
					createTime:    afterProbe.createTime,
					writtenSeq:    querySeq,
					expiresAt:     cacheNow.Add(winMissingPIDTTL),
				}
				continue
			}

			cmd := strings.TrimSpace(r.CommandLine)
			if cmd != "" {
				res[pid] = cmd
				ttl := 30 * time.Second
				if afterProbe.hasCreateTime {
					ttl = winCmdlineVerifiedTTL
				}
				toStore[pid] = winPIDCmdCacheEntry{
					kind:          winPIDCmdResolved,
					cmdline:       cmd,
					accessDenied:  afterProbe.accessDenied,
					hasCreateTime: afterProbe.hasCreateTime,
					createTime:    afterProbe.createTime,
					writtenSeq:    querySeq,
					expiresAt:     cacheNow.Add(ttl),
				}
			} else {
				// Process exists in WMI but CommandLine is empty (typical for SYSTEM / elevated
				// processes such as svchost.exe queried by a standard user). Cache this outcome
				// so 2s inspector polls do not repeatedly spawn powershell.exe.
				ttl := winNoCmdlineOpaqueTTL
				if afterProbe.hasCreateTime {
					ttl = winNoCmdlineVerifiedTTL
				}
				toStore[pid] = winPIDCmdCacheEntry{
					kind:          winPIDCmdEmpty,
					accessDenied:  afterProbe.accessDenied,
					hasCreateTime: afterProbe.hasCreateTime,
					createTime:    afterProbe.createTime,
					writtenSeq:    querySeq,
					expiresAt:     cacheNow.Add(ttl),
				}
			}

			if r.ExecutablePath != "" || cmd != "" {
				detailsToStore[pid] = ProcessDetails{
					ExecutablePath: r.ExecutablePath,
					Version:        VersionFromCommandLine(cmd),
					CommandLine:    cmd,
				}
			}
		}

		if len(toStore) > 0 {
			winPIDCmdCacheMu.Lock()
			procDetailsCacheMu.Lock()
			for pid, entry := range toStore {
				if !storeWinPIDCmdCacheLocked(cacheNow, pid, entry) {
					continue
				}
				if d, hasDetails := detailsToStore[pid]; hasDetails {
					if len(procDetailsCache) >= 64 {
						if _, exists := procDetailsCache[pid]; !exists {
							procDetailsCache = make(map[int]cachedProcessDetails)
						}
					}
					procDetailsCache[pid] = cachedProcessDetails{
						details:   d,
						expiresAt: cacheNow.Add(30 * time.Second),
					}
				}
			}
			procDetailsCacheMu.Unlock()
			winPIDCmdCacheMu.Unlock()
		}
	}

	return res
}
