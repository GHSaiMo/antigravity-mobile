//go:build windows

package inspector

import (
	"context"
	"encoding/json"
	"errors"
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

	winCmdlineVerifiedTTL   = 5 * time.Minute
	winNoCmdlineVerifiedTTL = 5 * time.Minute
	winNoCmdlineOpaqueTTL   = 2 * time.Minute
	winMissingPIDTTL        = 15 * time.Second
	winBatchFailWindow      = 30 * time.Second
	winPIDCmdCacheCap       = 256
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

type winPIDFlightKey struct {
	pid           int
	accessDenied  bool
	hasCreateTime bool
	createTime    uint64
}

func flightKeyForProbe(pid int, p winPIDProbe) winPIDFlightKey {
	return winPIDFlightKey{
		pid:           pid,
		accessDenied:  p.accessDenied,
		hasCreateTime: p.hasCreateTime,
		createTime:    p.createTime,
	}
}

type winPIDCmdCacheKind uint8

const (
	winPIDCmdResolved winPIDCmdCacheKind = iota + 1
	winPIDCmdEmpty
	winPIDCmdAbsent
)

type winPIDCmdCacheEntry struct {
	kind           winPIDCmdCacheKind
	cmdline        string
	executablePath string
	accessDenied   bool
	hasCreateTime  bool
	createTime     uint64
	writtenSeq     uint64
	expiresAt      time.Time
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

type winPIDBackoffEntry struct {
	accessDenied     bool
	hasCreateTime    bool
	createTime       uint64
	consecutiveFails int
	lastFailAt       time.Time
	backoffUntil     time.Time
}

func (e winPIDBackoffEntry) matchesProbe(p winPIDProbe) bool {
	if !p.alive || e.accessDenied != p.accessDenied || e.hasCreateTime != p.hasCreateTime {
		return false
	}
	if e.hasCreateTime {
		return e.createTime == p.createTime
	}
	return true
}

type winDetailFlight struct {
	done    chan struct{}
	details ProcessDetails
}

type winBatchFlight struct {
	done    chan struct{}
	cmdline string
}

type winQueryResult struct {
	rows     []winProcDetail
	ok       bool
	timedOut bool
	semBusy  bool
}

type winProcDetail struct {
	ProcessID      int    `json:"ProcessId"`
	ExecutablePath string `json:"ExecutablePath"`
	CommandLine    string `json:"CommandLine"`
}

var (
	modKernel32Proc        = syscall.NewLazyDLL("kernel32.dll")
	procOpenProcess        = modKernel32Proc.NewProc("OpenProcess")
	procGetProcessId       = modKernel32Proc.NewProc("GetProcessId")
	procGetExitCodeProcess = modKernel32Proc.NewProc("GetExitCodeProcess")
	procGetProcessTimes    = modKernel32Proc.NewProc("GetProcessTimes")
	procCloseHandle        = modKernel32Proc.NewProc("CloseHandle")

	winPIDCmdCacheMu sync.RWMutex
	winPIDCmdCache   = make(map[int]winPIDCmdCacheEntry)
	winPIDQuerySeq   atomic.Uint64

	// Separate failure/timeout backoff maps break WMI retry storms without poisoning winPIDCmdCache.
	winBackoffMu         sync.Mutex
	winDetailFailBackoff = make(map[int]winPIDBackoffEntry)
	winBatchFailBackoff  = make(map[int]winPIDBackoffEntry)

	// Per-(PID, process-identity) in-flight deduplication prevents concurrent PowerShell fan-out.
	winDetailInflightMu sync.Mutex
	winDetailInflight   = make(map[winPIDFlightKey]*winDetailFlight)

	winBatchInflightMu sync.Mutex
	winBatchInflight   = make(map[winPIDFlightKey]*winBatchFlight)

	// Global semaphore serializing real PowerShell WMI invocations (concurrency = 1) with bounded
	// wait so WMI timeouts cannot fan out into a process storm or stack callers indefinitely.
	winQuerySem            = make(chan struct{}, 1)
	winQueryExecTimeout    = 6 * time.Second
	winQuerySemWaitTimeout = 3 * time.Second

	// Optional race-safe test hooks for deterministic unit tests.
	winProbePIDHook     atomic.Pointer[func(int) winPIDProbe]
	winQueryBatchHook   atomic.Pointer[func([]int) ([]winProcDetail, bool)]
	winExecBatchCmdHook atomic.Pointer[func([]int) winQueryResult]
)

func probeWindowsPID(pid int) winPIDProbe {
	if fn := winProbePIDHook.Load(); fn != nil && *fn != nil {
		return (*fn)(pid)
	}
	// Windows NT PspCidTable process IDs are 4-byte aligned handles; OpenProcess masks off
	// the low 2 tag bits (pid & ^3), so non-multiple-of-4 PIDs can alias an unrelated real
	// (or elevated SYSTEM) process and falsely trigger slow WMI/PowerShell queries.
	if pid <= 0 || pid&3 != 0 {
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

	if procGetProcessId.Find() == nil {
		if actualPID, _, _ := procGetProcessId.Call(h); actualPID != 0 && uint32(actualPID) != uint32(pid) {
			return winPIDProbe{}
		}
	}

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

func pruneWinBackoffMapLocked(m map[int]winPIDBackoffEntry, now time.Time) {
	if len(m) < winPIDCmdCacheCap {
		return
	}
	for k, v := range m {
		if (!v.backoffUntil.IsZero() && !now.Before(v.backoffUntil)) ||
			(v.backoffUntil.IsZero() && now.Sub(v.lastFailAt) >= winBatchFailWindow) {
			delete(m, k)
		}
	}
	if len(m) < winPIDCmdCacheCap {
		return
	}
	var victim int
	var victimTime time.Time
	first := true
	for k, v := range m {
		ts := v.backoffUntil
		if ts.IsZero() {
			ts = v.lastFailAt
		}
		if first || ts.Before(victimTime) {
			victim = k
			victimTime = ts
			first = false
		}
	}
	if !first {
		delete(m, victim)
	}
}

func isWinDetailBackedOff(pid int, probe winPIDProbe, now time.Time) bool {
	winBackoffMu.Lock()
	defer winBackoffMu.Unlock()
	entry, ok := winDetailFailBackoff[pid]
	if !ok {
		return false
	}
	if !entry.matchesProbe(probe) || !now.Before(entry.backoffUntil) {
		delete(winDetailFailBackoff, pid)
		return false
	}
	return true
}

func recordWinDetailBackoff(now time.Time, pid int, probe winPIDProbe, ttl time.Duration) {
	if !probe.alive || ttl <= 0 {
		return
	}
	winBackoffMu.Lock()
	if _, exists := winDetailFailBackoff[pid]; !exists {
		pruneWinBackoffMapLocked(winDetailFailBackoff, now)
	}
	winDetailFailBackoff[pid] = winPIDBackoffEntry{
		accessDenied:     probe.accessDenied,
		hasCreateTime:    probe.hasCreateTime,
		createTime:       probe.createTime,
		consecutiveFails: 1,
		lastFailAt:       now,
		backoffUntil:     now.Add(ttl),
	}
	winBackoffMu.Unlock()
}

func isWinBatchBackedOff(pid int, probe winPIDProbe, now time.Time) bool {
	winBackoffMu.Lock()
	defer winBackoffMu.Unlock()
	entry, ok := winBatchFailBackoff[pid]
	if !ok {
		return false
	}
	if !entry.matchesProbe(probe) {
		delete(winBatchFailBackoff, pid)
		return false
	}
	if entry.backoffUntil.IsZero() {
		if now.Sub(entry.lastFailAt) >= winBatchFailWindow {
			delete(winBatchFailBackoff, pid)
		}
		return false
	}
	if !now.Before(entry.backoffUntil) {
		delete(winBatchFailBackoff, pid)
		return false
	}
	return true
}

func recordWinBatchFailure(now time.Time, pid int, probe winPIDProbe, timedOut bool) {
	if !probe.alive {
		return
	}
	winBackoffMu.Lock()
	prev, exists := winBatchFailBackoff[pid]
	if !exists {
		pruneWinBackoffMapLocked(winBatchFailBackoff, now)
	}
	fails := 1
	if exists && prev.matchesProbe(probe) && now.Sub(prev.lastFailAt) < winBatchFailWindow {
		fails = prev.consecutiveFails + 1
	}
	entry := winPIDBackoffEntry{
		accessDenied:     probe.accessDenied,
		hasCreateTime:    probe.hasCreateTime,
		createTime:       probe.createTime,
		consecutiveFails: fails,
		lastFailAt:       now,
	}
	// Real 6s WMI timeouts immediately arm negative backoff; non-timeout errors allow one
	// immediate transient retry (preserving TestWindowsCmdlineBatchTransientErrorDoesNotPoisonCache)
	// before arming backoff on consecutive failures.
	if timedOut || fails >= 2 {
		entry.backoffUntil = now.Add(winMissingPIDTTL)
	}
	winBatchFailBackoff[pid] = entry
	if timedOut {
		if _, dExists := winDetailFailBackoff[pid]; !dExists {
			pruneWinBackoffMapLocked(winDetailFailBackoff, now)
		}
		winDetailFailBackoff[pid] = winPIDBackoffEntry{
			accessDenied:     probe.accessDenied,
			hasCreateTime:    probe.hasCreateTime,
			createTime:       probe.createTime,
			consecutiveFails: 1,
			lastFailAt:       now,
			backoffUntil:     now.Add(winMissingPIDTTL),
		}
	}
	winBackoffMu.Unlock()
}

func clearWinPIDBackoffs(pid int) {
	winBackoffMu.Lock()
	delete(winDetailFailBackoff, pid)
	delete(winBatchFailBackoff, pid)
	winBackoffMu.Unlock()
}

func clearWinDetailBackoff(pid int, probe winPIDProbe) {
	winBackoffMu.Lock()
	if cur, ok := winDetailFailBackoff[pid]; ok && (!probe.alive || cur.matchesProbe(probe)) {
		delete(winDetailFailBackoff, pid)
	}
	winBackoffMu.Unlock()
}

func clearWinBatchBackoff(pid int, probe winPIDProbe) {
	winBackoffMu.Lock()
	if cur, ok := winBatchFailBackoff[pid]; ok && (!probe.alive || cur.matchesProbe(probe)) {
		delete(winBatchFailBackoff, pid)
	}
	winBackoffMu.Unlock()
}

func acquireWinQuerySem(timeout time.Duration) bool {
	select {
	case winQuerySem <- struct{}{}:
		return true
	default:
	}
	if timeout <= 0 {
		return false
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case winQuerySem <- struct{}{}:
		return true
	case <-timer.C:
		return false
	}
}

func releaseWinQuerySem() {
	<-winQuerySem
}

func execWindowsProcessBatchPowerShell(chunk []int) winQueryResult {
	clauses := make([]string, len(chunk))
	for idx, pid := range chunk {
		clauses[idx] = fmt.Sprintf("ProcessId=%d", pid)
	}
	script := fmt.Sprintf(`$ProgressPreference='SilentlyContinue'; [Console]::OutputEncoding=[System.Text.Encoding]::UTF8; Get-CimInstance Win32_Process -Filter "%s" | Select-Object ProcessId,ExecutablePath,CommandLine | ConvertTo-Json -Compress`, strings.Join(clauses, " OR "))

	ctx, cancel := context.WithTimeout(context.Background(), winQueryExecTimeout)
	out, err := procutil.HideWindow(exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)).Output()
	timedOut := errors.Is(ctx.Err(), context.DeadlineExceeded)
	cancel()
	if err != nil {
		return winQueryResult{ok: false, timedOut: timedOut}
	}
	rows, ok := parseWindowsProcessBatchJSON(out)
	return winQueryResult{rows: rows, ok: ok}
}

func queryWindowsProcessBatchWithOutcome(chunk []int) winQueryResult {
	if fn := winQueryBatchHook.Load(); fn != nil && *fn != nil {
		rows, ok := (*fn)(chunk)
		return winQueryResult{rows: rows, ok: ok}
	}

	if !acquireWinQuerySem(winQuerySemWaitTimeout) {
		return winQueryResult{ok: false, semBusy: true}
	}
	defer releaseWinQuerySem()

	if fn := winExecBatchCmdHook.Load(); fn != nil && *fn != nil {
		return (*fn)(chunk)
	}
	return execWindowsProcessBatchPowerShell(chunk)
}

func queryWindowsProcessBatch(chunk []int) ([]winProcDetail, bool) {
	res := queryWindowsProcessBatchWithOutcome(chunk)
	return res.rows, res.ok
}

func cachedDetailsFromWinPIDCache(pid int, probe winPIDProbe, now time.Time) (ProcessDetails, bool, bool) {
	winPIDCmdCacheMu.RLock()
	entry, hasEntry := winPIDCmdCache[pid]
	winPIDCmdCacheMu.RUnlock()
	if !hasEntry {
		return ProcessDetails{}, false, false
	}
	if !entry.matchesProbe(probe) {
		return ProcessDetails{}, false, true
	}
	if !now.Before(entry.expiresAt) {
		return ProcessDetails{}, false, false
	}
	switch entry.kind {
	case winPIDCmdResolved:
		if entry.cmdline != "" || entry.executablePath != "" {
			return ProcessDetails{
				ExecutablePath: entry.executablePath,
				Version:        VersionFromCommandLine(entry.cmdline),
				CommandLine:    entry.cmdline,
			}, true, false
		}
	case winPIDCmdAbsent:
		return ProcessDetails{}, true, false
	case winPIDCmdEmpty:
		// If batch lookup already resolved ExecutablePath with an empty CommandLine, reuse it.
		// When both are empty, allow one LookupProcessDetails attempt so transient empty WMI rows
		// can be repaired; repeated empty results arm winDetailFailBackoff.
		if entry.executablePath != "" {
			return ProcessDetails{ExecutablePath: entry.executablePath}, true, false
		}
	}
	return ProcessDetails{}, false, false
}

func lookupProcessDetails(pid int) ProcessDetails {
	if pid == os.Getpid() && winProbePIDHook.Load() == nil && winQueryBatchHook.Load() == nil && winExecBatchCmdHook.Load() == nil {
		cmd := selfProcessCmdline()
		exe, _ := os.Executable()
		exe = strings.TrimSpace(exe)
		if exe != "" || cmd != "" {
			return ProcessDetails{
				ExecutablePath: exe,
				Version:        VersionFromCommandLine(cmd),
				CommandLine:    cmd,
			}
		}
	}

	querySeq := winPIDQuerySeq.Add(1)
	beforeProbe := probeWindowsPID(pid)
	if !beforeProbe.alive {
		evictWindowsPIDCacheIfMatching(pid, func(prev winPIDCmdCacheEntry, exists bool) bool {
			return exists && prev.writtenSeq <= querySeq && !probeWindowsPID(pid).alive
		})
		clearWinPIDBackoffs(pid)
		return ProcessDetails{}
	}

	now := time.Now()
	if cached, hit, staleIdentity := cachedDetailsFromWinPIDCache(pid, beforeProbe, now); hit {
		return cached
	} else if staleIdentity {
		evictWindowsPIDCacheIfMatching(pid, func(prev winPIDCmdCacheEntry, exists bool) bool {
			return exists && prev.writtenSeq <= querySeq && !prev.matchesProbe(beforeProbe)
		})
	}
	if isWinDetailBackedOff(pid, beforeProbe, now) {
		return ProcessDetails{}
	}

	flightKey := flightKeyForProbe(pid, beforeProbe)
	winDetailInflightMu.Lock()
	if existing, ok := winDetailInflight[flightKey]; ok {
		winDetailInflightMu.Unlock()
		<-existing.done
		return existing.details
	}
	flight := &winDetailFlight{done: make(chan struct{})}
	winDetailInflight[flightKey] = flight
	winDetailInflightMu.Unlock()

	var result ProcessDetails
	defer func() {
		flight.details = result
		winDetailInflightMu.Lock()
		delete(winDetailInflight, flightKey)
		winDetailInflightMu.Unlock()
		close(flight.done)
	}()

	// Re-check caches after acquiring leadership in case a previous flight just populated them.
	recheckNow := time.Now()
	if cached, hit, _ := cachedDetailsFromWinPIDCache(pid, beforeProbe, recheckNow); hit {
		result = cached
		return result
	}
	if isWinDetailBackedOff(pid, beforeProbe, recheckNow) {
		return ProcessDetails{}
	}

	qRes := queryWindowsProcessBatchWithOutcome([]int{pid})
	if !qRes.ok {
		if !qRes.semBusy {
			afterProbe := probeWindowsPID(pid)
			if !afterProbe.alive {
				evictWindowsPIDCacheIfMatching(pid, func(prev winPIDCmdCacheEntry, exists bool) bool {
					return exists && prev.writtenSeq <= querySeq && !probeWindowsPID(pid).alive
				})
				clearWinPIDBackoffs(pid)
			} else if afterProbe.sameIdentity(beforeProbe) {
				failNow := time.Now()
				recordWinDetailBackoff(failNow, pid, afterProbe, winMissingPIDTTL)
				if qRes.timedOut {
					recordWinBatchFailure(failNow, pid, afterProbe, true)
				}
			}
		}
		return ProcessDetails{}
	}

	var info winProcDetail
	found := false
	for _, r := range qRes.rows {
		if r.ProcessID == pid || r.ProcessID == 0 {
			info = r
			found = true
			break
		}
	}

	afterProbe := probeWindowsPID(pid)
	if !afterProbe.alive || !afterProbe.sameIdentity(beforeProbe) {
		evictWindowsPIDCacheIfMatching(pid, func(prev winPIDCmdCacheEntry, exists bool) bool {
			return exists && prev.writtenSeq <= querySeq && (!afterProbe.alive || !prev.matchesProbe(afterProbe))
		})
		if !afterProbe.alive {
			clearWinPIDBackoffs(pid)
		}
		return ProcessDetails{}
	}

	if !found {
		cacheNow := time.Now()
		winPIDCmdCacheMu.Lock()
		storeWinPIDCmdCacheLocked(cacheNow, pid, winPIDCmdCacheEntry{
			kind:          winPIDCmdAbsent,
			accessDenied:  afterProbe.accessDenied,
			hasCreateTime: afterProbe.hasCreateTime,
			createTime:    afterProbe.createTime,
			writtenSeq:    querySeq,
			expiresAt:     cacheNow.Add(winMissingPIDTTL),
		})
		winPIDCmdCacheMu.Unlock()
		return ProcessDetails{}
	}

	cmd := strings.TrimSpace(info.CommandLine)
	exe := strings.TrimSpace(info.ExecutablePath)
	if cmd == "" && exe == "" {
		recordWinDetailBackoff(time.Now(), pid, afterProbe, winMissingPIDTTL)
		return ProcessDetails{}
	}

	clearWinDetailBackoff(pid, afterProbe)
	cacheNow := time.Now()
	var entry winPIDCmdCacheEntry
	if cmd != "" {
		ttl := 30 * time.Second
		if afterProbe.hasCreateTime {
			ttl = winCmdlineVerifiedTTL
		}
		entry = winPIDCmdCacheEntry{
			kind:           winPIDCmdResolved,
			cmdline:        cmd,
			executablePath: exe,
			accessDenied:   afterProbe.accessDenied,
			hasCreateTime:  afterProbe.hasCreateTime,
			createTime:     afterProbe.createTime,
			writtenSeq:     querySeq,
			expiresAt:      cacheNow.Add(ttl),
		}
	} else {
		ttl := winNoCmdlineOpaqueTTL
		if afterProbe.hasCreateTime {
			ttl = winNoCmdlineVerifiedTTL
		}
		entry = winPIDCmdCacheEntry{
			kind:           winPIDCmdEmpty,
			executablePath: exe,
			accessDenied:   afterProbe.accessDenied,
			hasCreateTime:  afterProbe.hasCreateTime,
			createTime:     afterProbe.createTime,
			writtenSeq:     querySeq,
			expiresAt:      cacheNow.Add(ttl),
		}
	}

	winPIDCmdCacheMu.Lock()
	won := storeWinPIDCmdCacheLocked(cacheNow, pid, entry)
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

	result = ProcessDetails{
		ExecutablePath: exe,
		Version:        VersionFromCommandLine(cmd),
		CommandLine:    cmd,
	}
	return result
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
			clearWinPIDBackoffs(pid)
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

		if isWinBatchBackedOff(pid, probe, now) {
			continue
		}

		probes[pid] = probe
		needQuery = append(needQuery, pid)
	}

	if len(needQuery) == 0 {
		return res
	}

	type batchWaiter struct {
		pid    int
		flight *winBatchFlight
	}
	type batchLeader struct {
		key    winPIDFlightKey
		flight *winBatchFlight
	}

	var (
		waitFlights []batchWaiter
		leadPIDs    []int
		leadFlights = make(map[int]batchLeader, len(needQuery))
	)

	winBatchInflightMu.Lock()
	for _, pid := range needQuery {
		key := flightKeyForProbe(pid, probes[pid])
		if existing, ok := winBatchInflight[key]; ok {
			waitFlights = append(waitFlights, batchWaiter{pid: pid, flight: existing})
			continue
		}
		fl := &winBatchFlight{done: make(chan struct{})}
		winBatchInflight[key] = fl
		leadPIDs = append(leadPIDs, pid)
		leadFlights[pid] = batchLeader{key: key, flight: fl}
	}
	winBatchInflightMu.Unlock()

	finishLead := func(pid int, cmd string) {
		lead, ok := leadFlights[pid]
		if !ok {
			return
		}
		delete(leadFlights, pid)
		lead.flight.cmdline = cmd
		winBatchInflightMu.Lock()
		delete(winBatchInflight, lead.key)
		winBatchInflightMu.Unlock()
		close(lead.flight.done)
	}
	defer func() {
		// Panic safety net: always unblock any followers waiting on unfinished lead PIDs.
		if len(leadFlights) == 0 {
			return
		}
		winBatchInflightMu.Lock()
		for pid, lead := range leadFlights {
			delete(winBatchInflight, lead.key)
			delete(leadFlights, pid)
			close(lead.flight.done)
		}
		winBatchInflightMu.Unlock()
	}()

	// Re-check caches/backoff for lead PIDs after acquiring leadership in case a previous flight
	// just populated them, then execute all lead chunks before waiting on any followers (preventing
	// cross-batch wait cycles).
	recheckNow := time.Now()
	var toQuery []int
	for _, pid := range leadPIDs {
		probe := probes[pid]
		winPIDCmdCacheMu.RLock()
		entry, hasEntry := winPIDCmdCache[pid]
		winPIDCmdCacheMu.RUnlock()
		if hasEntry && recheckNow.Before(entry.expiresAt) && entry.matchesProbe(probe) {
			cmd := ""
			if entry.kind == winPIDCmdResolved && entry.cmdline != "" {
				cmd = entry.cmdline
				res[pid] = cmd
			}
			finishLead(pid, cmd)
			continue
		}
		if isWinBatchBackedOff(pid, probe, recheckNow) {
			finishLead(pid, "")
			continue
		}
		toQuery = append(toQuery, pid)
	}

	const chunkSize = 32
	for start := 0; start < len(toQuery); start += chunkSize {
		end := start + chunkSize
		if end > len(toQuery) {
			end = len(toQuery)
		}
		chunk := toQuery[start:end]

		qRes := queryWindowsProcessBatchWithOutcome(chunk)
		if !qRes.ok {
			if !qRes.semBusy {
				failNow := time.Now()
				for _, pid := range chunk {
					afterProbe := probeWindowsPID(pid)
					if !afterProbe.alive {
						evictWindowsPIDCacheIfMatching(pid, func(prev winPIDCmdCacheEntry, exists bool) bool {
							return exists && prev.writtenSeq <= querySeq && !probeWindowsPID(pid).alive
						})
						clearWinPIDBackoffs(pid)
					} else if afterProbe.sameIdentity(probes[pid]) {
						recordWinBatchFailure(failNow, pid, afterProbe, qRes.timedOut)
					}
				}
			}
			for _, pid := range chunk {
				finishLead(pid, "")
			}
			continue
		}

		byPID := make(map[int]winProcDetail, len(qRes.rows))
		for _, r := range qRes.rows {
			if r.ProcessID > 0 {
				byPID[r.ProcessID] = r
			}
		}

		cacheNow := time.Now()
		toStore := make(map[int]winPIDCmdCacheEntry, len(chunk))
		detailsToStore := make(map[int]ProcessDetails)
		resolvedForChunk := make(map[int]string, len(chunk))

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
				if !afterProbe.alive {
					clearWinPIDBackoffs(pid)
				}
				continue
			}

			clearWinBatchBackoff(pid, afterProbe)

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
			exe := strings.TrimSpace(r.ExecutablePath)
			if cmd != "" {
				res[pid] = cmd
				resolvedForChunk[pid] = cmd
				ttl := 30 * time.Second
				if afterProbe.hasCreateTime {
					ttl = winCmdlineVerifiedTTL
				}
				toStore[pid] = winPIDCmdCacheEntry{
					kind:           winPIDCmdResolved,
					cmdline:        cmd,
					executablePath: exe,
					accessDenied:   afterProbe.accessDenied,
					hasCreateTime:  afterProbe.hasCreateTime,
					createTime:     afterProbe.createTime,
					writtenSeq:     querySeq,
					expiresAt:      cacheNow.Add(ttl),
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
					kind:           winPIDCmdEmpty,
					executablePath: exe,
					accessDenied:   afterProbe.accessDenied,
					hasCreateTime:  afterProbe.hasCreateTime,
					createTime:     afterProbe.createTime,
					writtenSeq:     querySeq,
					expiresAt:      cacheNow.Add(ttl),
				}
			}

			if exe != "" || cmd != "" {
				detailsToStore[pid] = ProcessDetails{
					ExecutablePath: exe,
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

		for _, pid := range chunk {
			finishLead(pid, resolvedForChunk[pid])
		}
	}

	for _, w := range waitFlights {
		<-w.flight.done
		if w.flight.cmdline != "" {
			res[w.pid] = w.flight.cmdline
		}
	}

	return res
}
