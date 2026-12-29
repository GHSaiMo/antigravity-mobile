//go:build windows

package inspector

import (
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func resetWinPIDCmdCachesForTest(t *testing.T) {
	t.Helper()
	clearCaches := func() {
		winPIDCmdCacheMu.Lock()
		clear(winPIDCmdCache)
		procCmdlineCacheMu.Lock()
		clear(procCmdlineCache)
		procCmdlineCacheMu.Unlock()
		procDetailsCacheMu.Lock()
		clear(procDetailsCache)
		procDetailsCacheMu.Unlock()
		winPIDCmdCacheMu.Unlock()

		winBackoffMu.Lock()
		clear(winDetailFailBackoff)
		clear(winBatchFailBackoff)
		winBackoffMu.Unlock()
	}
	clearCaches()
	t.Cleanup(clearCaches)
}

func hookWinPIDProbesForTest(t *testing.T, probeFn func(int) winPIDProbe, queryFn func([]int) ([]winProcDetail, bool)) {
	t.Helper()
	prevProbe := winProbePIDHook.Swap(&probeFn)
	prevQuery := winQueryBatchHook.Swap(&queryFn)
	t.Cleanup(func() {
		winProbePIDHook.Store(prevProbe)
		winQueryBatchHook.Store(prevQuery)
	})
}

func hookWinExecBatchCmdForTest(t *testing.T, probeFn func(int) winPIDProbe, execFn func([]int) winQueryResult) {
	t.Helper()
	prevProbe := winProbePIDHook.Swap(&probeFn)
	prevQuery := winQueryBatchHook.Swap(nil)
	prevExec := winExecBatchCmdHook.Swap(&execFn)
	t.Cleanup(func() {
		winProbePIDHook.Store(prevProbe)
		winQueryBatchHook.Store(prevQuery)
		winExecBatchCmdHook.Store(prevExec)
	})
}

func syntheticTestPIDs(base, count int) []int {
	self := os.Getpid()
	out := make([]int, 0, count)
	for cur := base; len(out) < count; cur += 4 {
		if cur == self || cur <= 0 {
			continue
		}
		out = append(out, cur)
	}
	return out
}

func TestParseWindowsProcessBatchJSON(t *testing.T) {
	// Empty stdout = 0 matching rows (valid, cacheable as absent).
	if rows, ok := parseWindowsProcessBatchJSON([]byte("  \r\n ")); !ok || len(rows) != 0 {
		t.Fatalf("empty output = (%+v, %v), want (nil, true)", rows, ok)
	}
	// Single JSON object (PowerShell ConvertTo-Json omits array brackets for 1 element).
	rows, ok := parseWindowsProcessBatchJSON([]byte(`{"ProcessId":1234,"ExecutablePath":"C:\\a.exe","CommandLine":"a.exe --flag"}`))
	if !ok || len(rows) != 1 || rows[0].ProcessID != 1234 || rows[0].CommandLine != "a.exe --flag" {
		t.Fatalf("single object = (%+v, %v)", rows, ok)
	}
	// JSON array (multiple rows, including null CommandLine for elevated process).
	rows, ok = parseWindowsProcessBatchJSON([]byte(`[{"ProcessId":100,"ExecutablePath":null,"CommandLine":null},{"ProcessId":200,"ExecutablePath":"C:\\b.exe","CommandLine":"b.exe"}]`))
	if !ok || len(rows) != 2 || rows[0].CommandLine != "" || rows[1].CommandLine != "b.exe" {
		t.Fatalf("array = (%+v, %v)", rows, ok)
	}
	// Malformed / non-JSON PowerShell warning output must return ok=false so callers do not poison cache.
	for _, bad := range []string{
		`WARNING: WMI service restarting`,
		`[{"ProcessId":100`,
		`{"ProcessId":`,
	} {
		if rows, ok := parseWindowsProcessBatchJSON([]byte(bad)); ok || len(rows) != 0 {
			t.Fatalf("malformed input %q = (%+v, %v), want (nil, false)", bad, rows, ok)
		}
	}
}

func TestWindowsCmdlineBatchCachesEmptyCmdlineAndDetectsPIDReuse(t *testing.T) {
	resetWinPIDCmdCachesForTest(t)

	pids := syntheticTestPIDs(900000, 4)
	pidSvchost, pidLS, pidDead, pidAbsent := pids[0], pids[1], pids[2], pids[3]

	var mu sync.Mutex
	probes := map[int]winPIDProbe{
		pidSvchost: {alive: true, accessDenied: true, hasCreateTime: false},
		pidLS:      {alive: true, accessDenied: false, hasCreateTime: true, createTime: 1001},
		pidDead:    {alive: false},
		pidAbsent:  {alive: true, accessDenied: false, hasCreateTime: true, createTime: 4004},
	}
	rowsByPID := map[int]winProcDetail{
		pidSvchost: {ProcessID: pidSvchost, ExecutablePath: "", CommandLine: ""},
		pidLS:      {ProcessID: pidLS, ExecutablePath: `C:\Antigravity\language_server.exe`, CommandLine: `language_server.exe --override_ide_version 2.40.0`},
	}
	var queryCalls atomic.Int64

	hookWinPIDProbesForTest(t,
		func(pid int) winPIDProbe {
			mu.Lock()
			defer mu.Unlock()
			return probes[pid]
		},
		func(chunk []int) ([]winProcDetail, bool) {
			queryCalls.Add(1)
			mu.Lock()
			defer mu.Unlock()
			var out []winProcDetail
			for _, pid := range chunk {
				if r, ok := rowsByPID[pid]; ok {
					out = append(out, r)
				}
			}
			return out, true
		},
	)

	// Pass 1 (cold): queries svchost + language_server + absent (dead PID skipped before PowerShell).
	got := lookupProcessCmdlinesBatch([]int{pidSvchost, pidLS, pidDead, pidAbsent})
	if queryCalls.Load() != 1 {
		t.Fatalf("pass 1 queryCalls = %d, want 1", queryCalls.Load())
	}
	if got[pidLS] != `language_server.exe --override_ide_version 2.40.0` {
		t.Fatalf("pass 1 got[pidLS] = %q", got[pidLS])
	}
	if _, ok := got[pidSvchost]; ok {
		t.Fatalf("pass 1 unexpected cmdline for svchost: %q", got[pidSvchost])
	}

	// Verify exact cache kinds and TTL bands.
	winPIDCmdCacheMu.RLock()
	eSvc := winPIDCmdCache[pidSvchost]
	eLS := winPIDCmdCache[pidLS]
	eAbs := winPIDCmdCache[pidAbsent]
	winPIDCmdCacheMu.RUnlock()
	if eSvc.kind != winPIDCmdEmpty || time.Until(eSvc.expiresAt) < winNoCmdlineOpaqueTTL-5*time.Second {
		t.Fatalf("unexpected svchost cache entry: %+v", eSvc)
	}
	if eLS.kind != winPIDCmdResolved || time.Until(eLS.expiresAt) < winCmdlineVerifiedTTL-5*time.Second {
		t.Fatalf("unexpected LS cache entry: %+v", eLS)
	}
	if eAbs.kind != winPIDCmdAbsent || time.Until(eAbs.expiresAt) > winMissingPIDTTL+time.Second {
		t.Fatalf("unexpected absent cache entry: %+v", eAbs)
	}

	// Pass 2..6 (warm): svchost, language_server, and absent PID all hit cache -> 0 PowerShell calls.
	for i := 0; i < 5; i++ {
		got = lookupProcessCmdlinesBatch([]int{pidSvchost, pidLS, pidDead, pidAbsent})
		if got[pidLS] != `language_server.exe --override_ide_version 2.40.0` {
			t.Fatalf("warm pass %d got[pidLS] = %q", i, got[pidLS])
		}
		if _, ok := got[pidSvchost]; ok {
			t.Fatalf("warm pass %d unexpected cmdline for svchost", i)
		}
	}
	if queryCalls.Load() != 1 {
		t.Fatalf("expected 0 extra PowerShell queries on warm hits, got total=%d", queryCalls.Load())
	}

	// Expire absent-row TTL -> next lookup re-queries pidAbsent and resolves it once visible.
	winPIDCmdCacheMu.Lock()
	eAbs.expiresAt = time.Now().Add(-time.Second)
	winPIDCmdCache[pidAbsent] = eAbs
	winPIDCmdCacheMu.Unlock()
	mu.Lock()
	rowsByPID[pidAbsent] = winProcDetail{ProcessID: pidAbsent, CommandLine: `late_visible.exe`}
	mu.Unlock()

	got = lookupProcessCmdlinesBatch([]int{pidAbsent})
	if queryCalls.Load() != 2 || got[pidAbsent] != `late_visible.exe` {
		t.Fatalf("absent-row expiry re-query failed: calls=%d got=%+v", queryCalls.Load(), got)
	}

	// Pass 7: pidLS is recycled (CreationTime changes from 1001 -> 2002) -> immediate cache miss.
	mu.Lock()
	probes[pidLS] = winPIDProbe{alive: true, accessDenied: false, hasCreateTime: true, createTime: 2002}
	rowsByPID[pidLS] = winProcDetail{ProcessID: pidLS, CommandLine: `notepad.exe`}
	mu.Unlock()

	got = lookupProcessCmdlinesBatch([]int{pidSvchost, pidLS})
	if queryCalls.Load() != 3 || got[pidLS] != "notepad.exe" {
		t.Fatalf("PID createTime change did not re-query immediately: calls=%d got=%+v", queryCalls.Load(), got)
	}

	// Pass 8: previously accessDenied svchost PID is recycled into a same-user Antigravity process ->
	// identity flips (accessDenied: true -> false, hasCreateTime: false -> true) -> immediate cache miss.
	mu.Lock()
	probes[pidSvchost] = winPIDProbe{alive: true, accessDenied: false, hasCreateTime: true, createTime: 3003}
	rowsByPID[pidSvchost] = winProcDetail{ProcessID: pidSvchost, CommandLine: `language_server.exe --csrf_token=new`}
	mu.Unlock()

	got = lookupProcessCmdlinesBatch([]int{pidSvchost, pidLS})
	if queryCalls.Load() != 4 || got[pidSvchost] != `language_server.exe --csrf_token=new` {
		t.Fatalf("accessDenied->same-user reuse did not re-query: calls=%d got=%+v", queryCalls.Load(), got)
	}

	// Pass 9: pidLS exits -> dead PID evicts cache and does not invoke PowerShell.
	mu.Lock()
	probes[pidLS] = winPIDProbe{alive: false}
	mu.Unlock()
	got = lookupProcessCmdlinesBatch([]int{pidLS})
	if queryCalls.Load() != 4 || len(got) != 0 {
		t.Fatalf("dead PID should not invoke PowerShell or return cached cmdline: calls=%d got=%+v", queryCalls.Load(), got)
	}
	winPIDCmdCacheMu.RLock()
	_, stillInCache := winPIDCmdCache[pidLS]
	winPIDCmdCacheMu.RUnlock()
	if stillInCache {
		t.Fatalf("expected dead PID %d to be evicted from winPIDCmdCache", pidLS)
	}
}

func TestWindowsLookupProcessDetailsRepairsNegativeBatchCache(t *testing.T) {
	resetWinPIDCmdCachesForTest(t)

	pidTarget := syntheticTestPIDs(910000, 1)[0]
	var mu sync.Mutex
	exeVal := ""
	cmdVal := ""
	var queryCalls atomic.Int64

	hookWinPIDProbesForTest(t,
		func(pid int) winPIDProbe {
			if pid == pidTarget {
				return winPIDProbe{alive: true, hasCreateTime: true, createTime: 5555}
			}
			return winPIDProbe{}
		},
		func(chunk []int) ([]winProcDetail, bool) {
			queryCalls.Add(1)
			mu.Lock()
			curExe, curCmd := exeVal, cmdVal
			mu.Unlock()
			return []winProcDetail{{ProcessID: pidTarget, ExecutablePath: curExe, CommandLine: curCmd}}, true
		},
	)

	// Batch lookup observes transient empty WMI row (no exe/cmdline) -> cached as winPIDCmdEmpty (5m).
	if got := lookupProcessCmdlinesBatch([]int{pidTarget}); len(got) != 0 {
		t.Fatalf("expected empty batch result initially, got %+v", got)
	}

	// Subsequent LookupProcessDetails succeeds with real cmdline -> must promote into winPIDCmdCache.
	mu.Lock()
	exeVal = `C:\Antigravity\language_server.exe`
	cmdVal = `language_server.exe --override_ide_version 2.41.0`
	mu.Unlock()
	d := LookupProcessDetails(pidTarget)
	if d.CommandLine != cmdVal || d.Version != "2.41.0" {
		t.Fatalf("LookupProcessDetails = %+v, want cmd=%q", d, cmdVal)
	}

	// Next batch lookup must return the promoted cmdline WITHOUT spawning PowerShell again.
	callsBefore := queryCalls.Load()
	got := lookupProcessCmdlinesBatch([]int{pidTarget})
	if got[pidTarget] != cmdVal {
		t.Fatalf("batch lookup did not see promoted cmdline: got %+v", got)
	}
	if queryCalls.Load() != callsBefore {
		t.Fatalf("expected promoted cmdline to hit cache with 0 extra queries, delta=%d", queryCalls.Load()-callsBefore)
	}
}

func TestWindowsCmdlineBatchReversedCompletionPreservesNewerBothCaches(t *testing.T) {
	resetWinPIDCmdCachesForTest(t)

	pidRecycle := syntheticTestPIDs(920000, 1)[0]
	var mu sync.Mutex
	curProbe := winPIDProbe{alive: true, hasCreateTime: true, createTime: 100}
	curRow := winProcDetail{ProcessID: pidRecycle, ExecutablePath: `C:\old.exe`, CommandLine: `old.exe --override_ide_version 1.0.0`}

	enteredA := make(chan struct{})
	releaseA := make(chan struct{})
	var calls atomic.Int64

	hookWinPIDProbesForTest(t,
		func(pid int) winPIDProbe {
			if pid != pidRecycle {
				return winPIDProbe{}
			}
			mu.Lock()
			defer mu.Unlock()
			return curProbe
		},
		func(chunk []int) ([]winProcDetail, bool) {
			n := calls.Add(1)
			if n == 1 {
				// Query A captures old row then pauses while PID recycles and Query B finishes.
				mu.Lock()
				rowA := curRow
				mu.Unlock()
				close(enteredA)
				<-releaseA
				return []winProcDetail{rowA}, true
			}
			mu.Lock()
			rowB := curRow
			mu.Unlock()
			return []winProcDetail{rowB}, true
		},
	)

	doneA := make(chan map[int]string, 1)
	go func() {
		doneA <- lookupProcessCmdlinesBatch([]int{pidRecycle})
	}()
	<-enteredA

	// PID recycles to a new process (createTime=200) and Query B finishes first.
	mu.Lock()
	curProbe = winPIDProbe{alive: true, hasCreateTime: true, createTime: 200}
	curRow = winProcDetail{ProcessID: pidRecycle, ExecutablePath: `C:\new.exe`, CommandLine: `new.exe --override_ide_version 2.0.0`}
	mu.Unlock()

	gotB := lookupProcessCmdlinesBatch([]int{pidRecycle})
	if gotB[pidRecycle] != `new.exe --override_ide_version 2.0.0` {
		t.Fatalf("Query B got %+v", gotB)
	}

	// Release stale Query A: must NOT evict or overwrite Query B in EITHER winPIDCmdCache OR procDetailsCache.
	close(releaseA)
	<-doneA

	winPIDCmdCacheMu.RLock()
	cachedCmd := winPIDCmdCache[pidRecycle]
	winPIDCmdCacheMu.RUnlock()
	if cachedCmd.kind != winPIDCmdResolved || cachedCmd.cmdline != `new.exe --override_ide_version 2.0.0` || cachedCmd.createTime != 200 {
		t.Fatalf("stale Query A corrupted/evicted winPIDCmdCache: %+v", cachedCmd)
	}

	procDetailsCacheMu.RLock()
	cachedDet, hasDet := procDetailsCache[pidRecycle]
	procDetailsCacheMu.RUnlock()
	if !hasDet || cachedDet.details.ExecutablePath != `C:\new.exe` || cachedDet.details.Version != "2.0.0" {
		t.Fatalf("stale Query A corrupted/evicted procDetailsCache: has=%v entry=%+v", hasDet, cachedDet)
	}

	// Next lookup must hit cache with 0 additional PowerShell calls.
	callsBefore := calls.Load()
	gotAfter := lookupProcessCmdlinesBatch([]int{pidRecycle})
	if gotAfter[pidRecycle] != `new.exe --override_ide_version 2.0.0` {
		t.Fatalf("post-race lookup got %+v", gotAfter)
	}
	if calls.Load() != callsBefore {
		t.Fatalf("expected 0 extra PowerShell calls after reversed completion, delta=%d", calls.Load()-callsBefore)
	}
}

func TestWindowsCmdlineBatchTransientErrorDoesNotPoisonCache(t *testing.T) {
	resetWinPIDCmdCachesForTest(t)

	pidTarget := syntheticTestPIDs(930000, 1)[0]
	var shouldFail atomic.Bool
	shouldFail.Store(true)
	var queryCalls atomic.Int64

	hookWinPIDProbesForTest(t,
		func(pid int) winPIDProbe {
			if pid == pidTarget {
				return winPIDProbe{alive: true, hasCreateTime: true, createTime: 7777}
			}
			return winPIDProbe{}
		},
		func(chunk []int) ([]winProcDetail, bool) {
			queryCalls.Add(1)
			if shouldFail.Load() {
				return nil, false
			}
			return []winProcDetail{{ProcessID: pidTarget, CommandLine: "language_server.exe --ok"}}, true
		},
	)

	if got := lookupProcessCmdlinesBatch([]int{pidTarget}); len(got) != 0 {
		t.Fatalf("expected empty result on query failure, got %+v", got)
	}
	winPIDCmdCacheMu.RLock()
	_, poisoned := winPIDCmdCache[pidTarget]
	winPIDCmdCacheMu.RUnlock()
	if poisoned {
		t.Fatalf("transient query failure must not poison winPIDCmdCache")
	}

	shouldFail.Store(false)
	got := lookupProcessCmdlinesBatch([]int{pidTarget})
	if got[pidTarget] != "language_server.exe --ok" {
		t.Fatalf("recovery after transient error failed: got %+v", got)
	}
	if queryCalls.Load() != 2 {
		t.Fatalf("queryCalls = %d, want 2", queryCalls.Load())
	}
}

func TestWindowsCmdlineBatchExpiredFirstEvictionAndCap(t *testing.T) {
	resetWinPIDCmdCachesForTest(t)

	pids := syntheticTestPIDs(940000, winPIDCmdCacheCap+2)
	hookWinPIDProbesForTest(t,
		func(pid int) winPIDProbe {
			return winPIDProbe{alive: true, hasCreateTime: true, createTime: uint64(pid) * 10}
		},
		func(chunk []int) ([]winProcDetail, bool) {
			out := make([]winProcDetail, 0, len(chunk))
			for _, pid := range chunk {
				out = append(out, winProcDetail{ProcessID: pid, CommandLine: "worker.exe"})
			}
			return out, true
		},
	)

	// Fill exactly to cap (256).
	_ = lookupProcessCmdlinesBatch(pids[:winPIDCmdCacheCap])

	// Mark pids[0] as expired; inserting pids[256] must evict the expired pids[0] and keep pids[1..255].
	winPIDCmdCacheMu.Lock()
	e0 := winPIDCmdCache[pids[0]]
	e0.expiresAt = time.Now().Add(-time.Minute)
	winPIDCmdCache[pids[0]] = e0
	winPIDCmdCacheMu.Unlock()

	_ = lookupProcessCmdlinesBatch([]int{pids[winPIDCmdCacheCap]})

	winPIDCmdCacheMu.RLock()
	n := len(winPIDCmdCache)
	_, hasExpired := winPIDCmdCache[pids[0]]
	_, hasSurviving := winPIDCmdCache[pids[1]]
	_, hasNew := winPIDCmdCache[pids[winPIDCmdCacheCap]]
	winPIDCmdCacheMu.RUnlock()

	if n != winPIDCmdCacheCap || hasExpired || !hasSurviving || !hasNew {
		t.Fatalf("expired-first eviction failed: len=%d hasExpired=%v hasSurviving=%v hasNew=%v", n, hasExpired, hasSurviving, hasNew)
	}

	// Inserting one more when none expired still holds cap strictly at 256.
	_ = lookupProcessCmdlinesBatch([]int{pids[winPIDCmdCacheCap+1]})
	winPIDCmdCacheMu.RLock()
	n2 := len(winPIDCmdCache)
	winPIDCmdCacheMu.RUnlock()
	if n2 != winPIDCmdCacheCap {
		t.Fatalf("expected winPIDCmdCache len=%d after overflow insert, got %d", winPIDCmdCacheCap, n2)
	}
}

func TestWindowsPIDCacheEntryMatchesProbeRequiresAlive(t *testing.T) {
	entry := winPIDCmdCacheEntry{
		kind:          winPIDCmdResolved,
		cmdline:       "language_server.exe",
		accessDenied:  false,
		hasCreateTime: true,
		createTime:    12345,
	}
	if entry.matchesProbe(winPIDProbe{alive: false, hasCreateTime: true, createTime: 12345}) {
		t.Fatalf("matchesProbe must return false when probe is not alive")
	}
	if !entry.matchesProbe(winPIDProbe{alive: true, hasCreateTime: true, createTime: 12345}) {
		t.Fatalf("matchesProbe should return true for matching live probe")
	}
}

func TestWindowsLookupProcessDetailsSamePIDConcurrentOutOfOrderReturnsDetails(t *testing.T) {
	resetWinPIDCmdCachesForTest(t)

	pidTarget := syntheticTestPIDs(950000, 1)[0]
	liveProbe := winPIDProbe{alive: true, hasCreateTime: true, createTime: 8888}
	liveRow := winProcDetail{
		ProcessID:      pidTarget,
		ExecutablePath: `C:\Antigravity\language_server.exe`,
		CommandLine:    `language_server.exe --override_ide_version 2.42.0`,
	}

	enteredA := make(chan struct{})
	releaseA := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseA) }) }
	t.Cleanup(release)

	var calls atomic.Int64
	hookWinPIDProbesForTest(t,
		func(pid int) winPIDProbe {
			if pid == pidTarget {
				return liveProbe
			}
			return winPIDProbe{}
		},
		func(chunk []int) ([]winProcDetail, bool) {
			if calls.Add(1) == 1 {
				close(enteredA)
				<-releaseA
			}
			return []winProcDetail{liveRow}, true
		},
	)

	// Start LookupProcessDetails (Query A, lower querySeq) and pause mid-query.
	doneA := make(chan ProcessDetails, 1)
	go func() {
		doneA <- LookupProcessDetails(pidTarget)
	}()
	<-enteredA

	// Concurrent batch lookup (Query B, higher querySeq) for the SAME live process finishes first.
	gotB := lookupProcessCmdlinesBatch([]int{pidTarget})
	if gotB[pidTarget] != liveRow.CommandLine {
		t.Fatalf("Query B got %+v, want %q", gotB, liveRow.CommandLine)
	}
	winPIDCmdCacheMu.RLock()
	seqB := winPIDCmdCache[pidTarget].writtenSeq
	winPIDCmdCacheMu.RUnlock()

	// Release Query A: must NOT overwrite Query B's newer writtenSeq, AND must still return valid details.
	release()
	gotA := <-doneA
	if gotA.ExecutablePath != liveRow.ExecutablePath || gotA.Version != "2.42.0" || gotA.CommandLine != liveRow.CommandLine {
		t.Fatalf("same-PID out-of-order LookupProcessDetails returned %+v, want valid details %+v", gotA, liveRow)
	}

	winPIDCmdCacheMu.RLock()
	entryAfter := winPIDCmdCache[pidTarget]
	winPIDCmdCacheMu.RUnlock()
	if entryAfter.writtenSeq != seqB || entryAfter.cmdline != liveRow.CommandLine {
		t.Fatalf("winPIDCmdCache overwritten by older seq: got %+v (want writtenSeq=%d)", entryAfter, seqB)
	}
}

func TestWindowsLookupProcessDetailsRecycledPIDBeforeCacheStoreDropsStaleDetails(t *testing.T) {
	resetWinPIDCmdCachesForTest(t)

	pidRecycle := syntheticTestPIDs(960000, 1)[0]
	var mu sync.Mutex
	curProbe := winPIDProbe{alive: true, hasCreateTime: true, createTime: 100}
	curRow := winProcDetail{
		ProcessID:      pidRecycle,
		ExecutablePath: `C:\old.exe`,
		CommandLine:    `old.exe --override_ide_version 1.0.0`,
	}
	var probeCalls atomic.Int64

	hookWinPIDProbesForTest(t,
		func(pid int) winPIDProbe {
			if pid != pidRecycle {
				return winPIDProbe{}
			}
			// Simulate the narrow race where Query A's afterProbe reads the old process
			// identity (createTime=100), and before Query A acquires winPIDCmdCacheMu,
			// the PID recycles (createTime=200) and Query B commits the new process.
			if probeCalls.Add(1) == 2 {
				mu.Lock()
				snapshot := curProbe
				curProbe = winPIDProbe{alive: true, hasCreateTime: true, createTime: 200}
				curRow = winProcDetail{
					ProcessID:      pidRecycle,
					ExecutablePath: `C:\new.exe`,
					CommandLine:    `new.exe --override_ide_version 2.0.0`,
				}
				mu.Unlock()

				gotB := lookupProcessCmdlinesBatch([]int{pidRecycle})
				if gotB[pidRecycle] != `new.exe --override_ide_version 2.0.0` {
					t.Errorf("Query B got %+v", gotB)
				}
				return snapshot
			}
			mu.Lock()
			defer mu.Unlock()
			return curProbe
		},
		func(chunk []int) ([]winProcDetail, bool) {
			mu.Lock()
			row := curRow
			mu.Unlock()
			return []winProcDetail{row}, true
		},
	)

	gotA := LookupProcessDetails(pidRecycle)
	if gotA != (ProcessDetails{}) {
		t.Fatalf("stale recycled-PID LookupProcessDetails returned %+v, want empty ProcessDetails", gotA)
	}

	winPIDCmdCacheMu.RLock()
	cachedCmd := winPIDCmdCache[pidRecycle]
	winPIDCmdCacheMu.RUnlock()
	if cachedCmd.kind != winPIDCmdResolved || cachedCmd.createTime != 200 || cachedCmd.cmdline != `new.exe --override_ide_version 2.0.0` {
		t.Fatalf("stale LookupProcessDetails corrupted winPIDCmdCache: %+v", cachedCmd)
	}

	procDetailsCacheMu.RLock()
	cachedDet, hasDet := procDetailsCache[pidRecycle]
	procDetailsCacheMu.RUnlock()
	if !hasDet || cachedDet.details.ExecutablePath != `C:\new.exe` || cachedDet.details.Version != "2.0.0" {
		t.Fatalf("stale LookupProcessDetails corrupted procDetailsCache: has=%v entry=%+v", hasDet, cachedDet)
	}
}

func TestWindowsLookupProcessDetailsWithCacheDedupeAndBackoff(t *testing.T) {
	t.Run("winPIDCmdCache fast-path preserves ExecutablePath after procDetailsCache expires", func(t *testing.T) {
		resetWinPIDCmdCachesForTest(t)

		pid := syntheticTestPIDs(970000, 1)[0]
		var calls atomic.Int64
		hookWinPIDProbesForTest(t,
			func(p int) winPIDProbe {
				if p == pid {
					return winPIDProbe{alive: true, hasCreateTime: true, createTime: 1111}
				}
				return winPIDProbe{}
			},
			func(chunk []int) ([]winProcDetail, bool) {
				calls.Add(1)
				return []winProcDetail{{
					ProcessID:      pid,
					ExecutablePath: `C:\Antigravity\language_server.exe`,
					CommandLine:    `language_server.exe --override_ide_version 2.43.1`,
				}}, true
			},
		)

		gotBatch := lookupProcessCmdlinesBatch([]int{pid})
		if gotBatch[pid] != `language_server.exe --override_ide_version 2.43.1` || calls.Load() != 1 {
			t.Fatalf("batch lookup = %+v calls=%d", gotBatch, calls.Load())
		}

		// Simulate 30s procDetailsCache expiry while 5m winPIDCmdCache is still valid.
		procDetailsCacheMu.Lock()
		delete(procDetailsCache, pid)
		procDetailsCacheMu.Unlock()

		details := LookupProcessDetails(pid)
		if calls.Load() != 1 {
			t.Fatalf("expected LookupProcessDetails to hit winPIDCmdCache with 0 extra queries, got calls=%d", calls.Load())
		}
		if details.ExecutablePath != `C:\Antigravity\language_server.exe` ||
			details.Version != "2.43.1" ||
			details.CommandLine != `language_server.exe --override_ide_version 2.43.1` {
			t.Fatalf("LookupProcessDetails lost fields on winPIDCmdCache hit: %+v", details)
		}
	})

	t.Run("concurrent LookupProcessDetails for same PID coalesces into single query", func(t *testing.T) {
		resetWinPIDCmdCachesForTest(t)

		pid := syntheticTestPIDs(971000, 1)[0]
		entered := make(chan struct{})
		release := make(chan struct{})
		var enteredOnce sync.Once
		var calls atomic.Int64

		hookWinPIDProbesForTest(t,
			func(p int) winPIDProbe {
				if p == pid {
					return winPIDProbe{alive: true, hasCreateTime: true, createTime: 2222}
				}
				return winPIDProbe{}
			},
			func(chunk []int) ([]winProcDetail, bool) {
				calls.Add(1)
				enteredOnce.Do(func() { close(entered) })
				<-release
				return []winProcDetail{{
					ProcessID:      pid,
					ExecutablePath: `C:\Antigravity\language_server.exe`,
					CommandLine:    `language_server.exe --override_ide_version 2.43.1`,
				}}, true
			},
		)

		const workers = 8
		results := make([]ProcessDetails, workers)
		var wg sync.WaitGroup
		wg.Add(workers)
		for i := 0; i < workers; i++ {
			idx := i
			go func() {
				defer wg.Done()
				results[idx] = LookupProcessDetails(pid)
			}()
		}

		<-entered
		// Give sibling goroutines time to attach to winDetailInflight.
		time.Sleep(25 * time.Millisecond)
		close(release)
		wg.Wait()

		if calls.Load() != 1 {
			t.Fatalf("expected 8 concurrent LookupProcessDetails calls to coalesce into 1 query, got %d", calls.Load())
		}
		for i, got := range results {
			if got.ExecutablePath != `C:\Antigravity\language_server.exe` || got.Version != "2.43.1" {
				t.Fatalf("worker %d got unexpected details: %+v", i, got)
			}
		}
	})

	t.Run("negative backoff breaks failure, empty-row, and absent-row loops and resets on PID recycle", func(t *testing.T) {
		resetWinPIDCmdCachesForTest(t)

		pids := syntheticTestPIDs(972000, 3)
		pidFail, pidEmpty, pidAbsent := pids[0], pids[1], pids[2]

		var mu sync.Mutex
		probes := map[int]winPIDProbe{
			pidFail:   {alive: true, hasCreateTime: true, createTime: 3001},
			pidEmpty:  {alive: true, hasCreateTime: true, createTime: 3002},
			pidAbsent: {alive: true, hasCreateTime: true, createTime: 3003},
		}
		var failRecover atomic.Bool
		var failCalls, emptyCalls, absentCalls atomic.Int64

		hookWinPIDProbesForTest(t,
			func(p int) winPIDProbe {
				mu.Lock()
				defer mu.Unlock()
				return probes[p]
			},
			func(chunk []int) ([]winProcDetail, bool) {
				switch chunk[0] {
				case pidFail:
					failCalls.Add(1)
					if !failRecover.Load() {
						return nil, false
					}
					return []winProcDetail{{
						ProcessID:      pidFail,
						ExecutablePath: `C:\recovered.exe`,
						CommandLine:    `recovered.exe --override_ide_version 2.44.0`,
					}}, true
				case pidEmpty:
					emptyCalls.Add(1)
					return []winProcDetail{{ProcessID: pidEmpty, ExecutablePath: "", CommandLine: ""}}, true
				case pidAbsent:
					absentCalls.Add(1)
					return nil, true
				default:
					return nil, false
				}
			},
		)

		// 1. Query failure arms backoff so subsequent calls make 0 queries.
		for i := 0; i < 5; i++ {
			if d := LookupProcessDetails(pidFail); d != (ProcessDetails{}) {
				t.Fatalf("failed lookup %d returned %+v", i, d)
			}
		}
		if failCalls.Load() != 1 {
			t.Fatalf("expected failure backoff to cap queries at 1, got %d", failCalls.Load())
		}

		// Recycling pidFail (CreationTime changes) immediately invalidates backoff and recovers.
		failRecover.Store(true)
		mu.Lock()
		probes[pidFail] = winPIDProbe{alive: true, hasCreateTime: true, createTime: 9001}
		mu.Unlock()
		if d := LookupProcessDetails(pidFail); d.Version != "2.44.0" || failCalls.Load() != 2 {
			t.Fatalf("recycled PID failed to bypass stale backoff: d=%+v calls=%d", d, failCalls.Load())
		}

		// 2. Persistent empty row (both ExecutablePath and CommandLine empty) backs off after 1 attempt.
		for i := 0; i < 5; i++ {
			if d := LookupProcessDetails(pidEmpty); d != (ProcessDetails{}) {
				t.Fatalf("empty lookup %d returned %+v", i, d)
			}
		}
		if emptyCalls.Load() != 1 {
			t.Fatalf("expected persistent empty row to back off after 1 attempt, got %d", emptyCalls.Load())
		}

		// 3. Absent row (ok=true, 0 rows) caches winPIDCmdAbsent for both detail & batch lookups.
		for i := 0; i < 5; i++ {
			if d := LookupProcessDetails(pidAbsent); d != (ProcessDetails{}) {
				t.Fatalf("absent lookup %d returned %+v", i, d)
			}
		}
		if got := lookupProcessCmdlinesBatch([]int{pidAbsent}); len(got) != 0 {
			t.Fatalf("batch lookup for cached absent PID returned %+v", got)
		}
		if absentCalls.Load() != 1 {
			t.Fatalf("expected absent PID to cache across detail & batch with 1 call, got %d", absentCalls.Load())
		}
	})
}

func TestWindowsCmdlineBatchInflightCoalescingAndOverlappingBatches(t *testing.T) {
	resetWinPIDCmdCachesForTest(t)

	pids := syntheticTestPIDs(975000, 3)
	pidA, pidB, pidC := pids[0], pids[1], pids[2]

	enteredA := make(chan struct{})
	releaseA := make(chan struct{})
	var onceA sync.Once
	var totalCalls atomic.Int64
	var perPIDCalls sync.Map

	hookWinPIDProbesForTest(t,
		func(p int) winPIDProbe {
			return winPIDProbe{alive: true, hasCreateTime: true, createTime: uint64(p) * 7}
		},
		func(chunk []int) ([]winProcDetail, bool) {
			totalCalls.Add(1)
			var out []winProcDetail
			hasA := false
			for _, pid := range chunk {
				val, _ := perPIDCalls.LoadOrStore(pid, new(atomic.Int64))
				val.(*atomic.Int64).Add(1)
				if pid == pidA {
					hasA = true
				}
				out = append(out, winProcDetail{
					ProcessID:      pid,
					ExecutablePath: `C:\app.exe`,
					CommandLine:    "app.exe --pid",
				})
			}
			if hasA {
				onceA.Do(func() { close(enteredA) })
				<-releaseA
			}
			return out, true
		},
	)

	// 8 concurrent callers for pidA + overlapping batches [pidA, pidB] and [pidB, pidC].
	const sameWorkers = 6
	var wg sync.WaitGroup
	wg.Add(sameWorkers + 2)
	results := make([]map[int]string, sameWorkers+2)

	for i := 0; i < sameWorkers; i++ {
		idx := i
		go func() {
			defer wg.Done()
			results[idx] = lookupProcessCmdlinesBatch([]int{pidA})
		}()
	}
	<-enteredA
	time.Sleep(20 * time.Millisecond)

	go func() {
		defer wg.Done()
		results[sameWorkers] = lookupProcessCmdlinesBatch([]int{pidA, pidB})
	}()
	go func() {
		defer wg.Done()
		results[sameWorkers+1] = lookupProcessCmdlinesBatch([]int{pidB, pidC})
	}()
	time.Sleep(25 * time.Millisecond)
	close(releaseA)
	wg.Wait()

	for i, m := range results[:sameWorkers] {
		if m[pidA] != "app.exe --pid" {
			t.Fatalf("same-PID worker %d got %+v", i, m)
		}
	}
	if results[sameWorkers][pidA] != "app.exe --pid" || results[sameWorkers][pidB] != "app.exe --pid" {
		t.Fatalf("overlapping batch 1 got %+v", results[sameWorkers])
	}
	if results[sameWorkers+1][pidB] != "app.exe --pid" || results[sameWorkers+1][pidC] != "app.exe --pid" {
		t.Fatalf("overlapping batch 2 got %+v", results[sameWorkers+1])
	}

	for _, pid := range []int{pidA, pidB, pidC} {
		val, ok := perPIDCalls.Load(pid)
		if !ok || val.(*atomic.Int64).Load() != 1 {
			t.Fatalf("expected pid %d to be queried exactly once, got ok=%v count=%v (totalCalls=%d)", pid, ok, val, totalCalls.Load())
		}
	}
}

func TestWindowsCmdlineBatchRepeatedFailureAndTimeoutBackoff(t *testing.T) {
	t.Run("consecutive non-timeout failures arm backoff on second failure without poisoning winPIDCmdCache", func(t *testing.T) {
		resetWinPIDCmdCachesForTest(t)

		pid := syntheticTestPIDs(978000, 1)[0]
		var calls atomic.Int64
		hookWinPIDProbesForTest(t,
			func(p int) winPIDProbe {
				if p == pid {
					return winPIDProbe{alive: true, hasCreateTime: true, createTime: 5005}
				}
				return winPIDProbe{}
			},
			func(chunk []int) ([]winProcDetail, bool) {
				calls.Add(1)
				return nil, false
			},
		)

		// Failure 1 allows 1 immediate retry (transient recovery), Failure 2 arms backoff.
		_ = lookupProcessCmdlinesBatch([]int{pid})
		_ = lookupProcessCmdlinesBatch([]int{pid})
		for i := 0; i < 5; i++ {
			_ = lookupProcessCmdlinesBatch([]int{pid})
		}
		if calls.Load() != 2 {
			t.Fatalf("expected consecutive failures to back off after 2 calls, got %d", calls.Load())
		}
		winPIDCmdCacheMu.RLock()
		_, poisoned := winPIDCmdCache[pid]
		winPIDCmdCacheMu.RUnlock()
		if poisoned {
			t.Fatalf("batch failure backoff must not poison winPIDCmdCache")
		}
	})

	t.Run("real WMI timeout immediately backs off both batch and detail lookups", func(t *testing.T) {
		resetWinPIDCmdCachesForTest(t)

		pid := syntheticTestPIDs(979000, 1)[0]
		var calls atomic.Int64
		hookWinExecBatchCmdForTest(t,
			func(p int) winPIDProbe {
				if p == pid {
					return winPIDProbe{alive: true, hasCreateTime: true, createTime: 6006}
				}
				return winPIDProbe{}
			},
			func(chunk []int) winQueryResult {
				calls.Add(1)
				return winQueryResult{ok: false, timedOut: true}
			},
		)

		if got := lookupProcessCmdlinesBatch([]int{pid}); len(got) != 0 {
			t.Fatalf("timed-out batch returned %+v", got)
		}
		// Subsequent batch AND detail calls must immediately observe the timeout backoff.
		for i := 0; i < 4; i++ {
			_ = lookupProcessCmdlinesBatch([]int{pid})
			_ = LookupProcessDetails(pid)
		}
		if calls.Load() != 1 {
			t.Fatalf("expected WMI timeout to back off immediately after 1 call across batch & detail, got %d", calls.Load())
		}
	})
}

func TestWindowsQuerySemSerializesAndBoundedWaitDoesNotPoisonOtherPIDs(t *testing.T) {
	resetWinPIDCmdCachesForTest(t)

	prevWait := winQuerySemWaitTimeout
	winQuerySemWaitTimeout = 40 * time.Millisecond
	t.Cleanup(func() { winQuerySemWaitTimeout = prevWait })

	pids := syntheticTestPIDs(981000, 3)
	pidSlow, pidBusy, pidOther := pids[0], pids[1], pids[2]

	enteredSlow := make(chan struct{})
	releaseSlow := make(chan struct{})
	var onceSlow sync.Once
	var active atomic.Int64
	var maxActive atomic.Int64

	hookWinExecBatchCmdForTest(t,
		func(p int) winPIDProbe {
			return winPIDProbe{alive: true, hasCreateTime: true, createTime: uint64(p) * 11}
		},
		func(chunk []int) winQueryResult {
			cur := active.Add(1)
			for {
				prev := maxActive.Load()
				if cur <= prev || maxActive.CompareAndSwap(prev, cur) {
					break
				}
			}
			defer active.Add(-1)

			if chunk[0] == pidSlow {
				onceSlow.Do(func() { close(enteredSlow) })
				<-releaseSlow
			}
			return winQueryResult{
				rows: []winProcDetail{{
					ProcessID:      chunk[0],
					ExecutablePath: `C:\Antigravity\language_server.exe`,
					CommandLine:    `language_server.exe --override_ide_version 2.43.1`,
				}},
				ok: true,
			}
		},
	)

	// 1. Start slow query holding winQuerySem.
	slowDone := make(chan ProcessDetails, 1)
	go func() {
		slowDone <- LookupProcessDetails(pidSlow)
	}()
	<-enteredSlow

	// 2. Innocent PID fails fast after ~40ms sem timeout WITHOUT waiting for pidSlow and WITHOUT backoff poison.
	start := time.Now()
	busyDetails := LookupProcessDetails(pidBusy)
	elapsed := time.Since(start)
	if busyDetails != (ProcessDetails{}) {
		t.Fatalf("expected empty details on semBusy, got %+v", busyDetails)
	}
	if elapsed < 25*time.Millisecond || elapsed > 500*time.Millisecond {
		t.Fatalf("semBusy wait duration out of expected bounded range: %v", elapsed)
	}

	// Release slow query; both pidBusy and pidOther must resolve immediately (not backed off by semBusy).
	close(releaseSlow)
	if d := <-slowDone; d.Version != "2.43.1" {
		t.Fatalf("slow query returned %+v", d)
	}

	// Verify concurrent distinct PIDs still strictly serialize to concurrency <= 1.
	var wg sync.WaitGroup
	wg.Add(2)
	var dBusy ProcessDetails
	var mOther map[int]string
	go func() {
		defer wg.Done()
		dBusy = LookupProcessDetails(pidBusy)
	}()
	go func() {
		defer wg.Done()
		mOther = lookupProcessCmdlinesBatch([]int{pidOther})
	}()
	wg.Wait()

	if dBusy.Version != "2.43.1" || dBusy.ExecutablePath != `C:\Antigravity\language_server.exe` {
		t.Fatalf("innocent PID was poisoned or failed after semBusy cleared: %+v", dBusy)
	}
	if mOther[pidOther] != `language_server.exe --override_ide_version 2.43.1` {
		t.Fatalf("pidOther failed: %+v", mOther)
	}
	if maxActive.Load() > 1 {
		t.Fatalf("winQuerySem failed to serialize queries: peak concurrency = %d, want <= 1", maxActive.Load())
	}
}
