package inspector

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/testutil"
)

func setupDaemonCacheTestEnv(t *testing.T) string {
	t.Helper()
	clearDaemonDiscoveryFileCache()

	daemonFileCacheMu.Lock()
	origNow := daemonFileCacheNow
	origHook := daemonFileReadHook
	daemonFileCacheMu.Unlock()

	t.Cleanup(func() {
		daemonFileCacheMu.Lock()
		daemonFileCacheNow = origNow
		daemonFileReadHook = origHook
		daemonFileCacheMu.Unlock()
		clearDaemonDiscoveryFileCache()
	})

	tmpHome := testutil.TempHome(t)
	for _, envKey := range []string{
		"ANTIGRAVITY_APP_DATA_DIR",
		"MGY_ANTIGRAVITY_DATA_DIR",
		"MULTIGRAVITY_ANTIGRAVITY_DATA_DIR",
		"MGY_STRICT_DATA_DIR",
		"MULTIGRAVITY_STRICT_DATA_DIR",
		"MGY_PROFILE",
		"MULTIGRAVITY_PROFILE",
		"MGY_PREFER_TARGET",
		"MULTIGRAVITY_PREFER_TARGET",
		"MGY_EXCLUDE_PROCESS_PATTERNS",
		"MULTIGRAVITY_EXCLUDE_PROCESS_PATTERNS",
		"MGY_EXCLUDE_HEADLESS",
		"MULTIGRAVITY_EXCLUDE_HEADLESS",
	} {
		t.Setenv(envKey, "")
	}

	daemonDir := filepath.Join(tmpHome, ".gemini", "antigravity", "daemon")
	if err := os.MkdirAll(daemonDir, 0o700); err != nil {
		t.Fatalf("mkdir daemon dir: %v", err)
	}
	return daemonDir
}

func TestDaemonDiscoveryCacheReusesUnchangedFilesAndChecksLivePID(t *testing.T) {
	daemonDir := setupDaemonCacheTestEnv(t)

	for i := 0; i < 19; i++ {
		pid := 810000 + i
		port := 41000 + i
		payload := fmt.Sprintf(`{"pid":%d,"httpsPort":%d,"csrfToken":"dead-%d"}`, pid, port, i)
		if err := os.WriteFile(filepath.Join(daemonDir, fmt.Sprintf("hub_dead_%02d.json", i)), []byte(payload), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const livePID = 820001
	const recycledPID = 810005
	livePayload := fmt.Sprintf(`{"pid":%d,"httpsPort":42001,"csrfToken":"live-tok"}`, livePID)
	if err := os.WriteFile(filepath.Join(daemonDir, "hub_live.json"), []byte(livePayload), 0o600); err != nil {
		t.Fatal(err)
	}

	var diskReads atomic.Int32
	daemonFileCacheMu.Lock()
	daemonFileReadHook = func(string) { diskReads.Add(1) }
	daemonFileCacheMu.Unlock()

	alive := map[int]bool{livePID: true}
	cmdlines := map[int]string{
		livePID:     "language_server_windows_x64.exe --csrf_token=live-tok",
		recycledPID: "notepad.exe",
	}
	isAliveFn := func(pid int) bool { return alive[pid] }
	lookupFn := func(pids []int) map[int]string {
		out := make(map[int]string, len(pids))
		for _, p := range pids {
			if c, ok := cmdlines[p]; ok {
				out[p] = c
			}
		}
		return out
	}

	// Pass 1: cold scan reads all 20 files once.
	cands := discoverDaemonCandidatesForScope(ScopeAny, lookupFn, isAliveFn)
	if len(cands) != 1 || cands[0].PID != livePID || cands[0].HTTPSPort != 42001 {
		t.Fatalf("pass 1 got %+v, want livePID=%d port=42001", cands, livePID)
	}
	if got := diskReads.Load(); got != 20 {
		t.Fatalf("pass 1 disk reads = %d, want 20", got)
	}

	// Pass 2: unchanged directory triggers 0 file reads while returning the same live candidate.
	diskReads.Store(0)
	cands = discoverDaemonCandidatesForScope(ScopeAny, lookupFn, isAliveFn)
	if len(cands) != 1 || cands[0].PID != livePID {
		t.Fatalf("pass 2 got %+v, want livePID=%d", cands, livePID)
	}
	if got := diskReads.Load(); got != 0 {
		t.Fatalf("pass 2 disk reads = %d, want 0", got)
	}

	// Pass 3: live PID exits -> immediately dropped on cache hit via live isPIDAlive check.
	alive[livePID] = false
	diskReads.Store(0)
	cands = discoverDaemonCandidatesForScope(ScopeAny, lookupFn, isAliveFn)
	if len(cands) != 0 {
		t.Fatalf("pass 3 expected 0 candidates after PID exit, got %+v", cands)
	}
	if got := diskReads.Load(); got != 0 {
		t.Fatalf("pass 3 disk reads = %d, want 0", got)
	}

	// Pass 4: stale dead PID gets recycled -> live lookupCmdlines + ClassifyDaemonProcessCmdline
	// still run on cache hit (with 0 disk reads).
	alive[recycledPID] = true
	diskReads.Store(0)
	cands = discoverDaemonCandidatesForScope(ScopeAny, lookupFn, isAliveFn)
	if len(cands) != 1 || cands[0].PID != recycledPID || cands[0].CommandLine != "notepad.exe" || cands[0].Priority != 0 {
		t.Fatalf("pass 4 expected live cmdline lookup for recycled PID at priority 0, got %+v", cands)
	}
	if got := diskReads.Load(); got != 0 {
		t.Fatalf("pass 4 disk reads = %d, want 0", got)
	}

	// Pass 5: exclusion policy changes apply immediately on cached entries with 0 disk reads.
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "notepad")
	diskReads.Store(0)
	cands = discoverDaemonCandidatesForScope(ScopeAny, lookupFn, isAliveFn)
	if len(cands) != 0 {
		t.Fatalf("pass 5 expected excluded recycled PID to be filtered out, got %+v", cands)
	}
	if got := diskReads.Load(); got != 0 {
		t.Fatalf("pass 5 disk reads = %d, want 0", got)
	}
}

func TestDaemonDiscoveryCacheInvalidatesOnChangeDeleteTransientErrorAndTTL(t *testing.T) {
	daemonDir := setupDaemonCacheTestEnv(t)

	const pid = 830001
	filePath := filepath.Join(daemonDir, "hub_a.json")
	if err := os.WriteFile(filePath, []byte(fmt.Sprintf(`{"pid":%d,"httpsPort":43001,"csrfToken":"tok-1"}`, pid)), 0o600); err != nil {
		t.Fatal(err)
	}
	// Truncated file with the exact same byte size & mtime as the repaired payload later.
	partialPath := filepath.Join(daemonDir, "ls_partial.json")
	repairedPayload := `{"pid":830002,"httpsPort":43002,"csrfToken":"tok-2"}`
	corruptSameLen := `{"pid":830002,"httpsPort":INVALID_JSON_PADDING_HERE}`
	if len(corruptSameLen) != len(repairedPayload) {
		t.Fatalf("test invariant violated: len(corrupt)=%d != len(repaired)=%d", len(corruptSameLen), len(repairedPayload))
	}
	fixedTime := time.Date(2026, 12, 13, 12, 30, 0, 0, time.UTC)
	if err := os.WriteFile(partialPath, []byte(corruptSameLen), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(partialPath, fixedTime, fixedTime); err != nil {
		t.Fatal(err)
	}

	var diskReads atomic.Int32
	fakeNow := time.Date(2026, 12, 13, 18, 0, 0, 0, time.UTC)
	daemonFileCacheMu.Lock()
	daemonFileCacheNow = func() time.Time { return fakeNow }
	daemonFileReadHook = func(string) { diskReads.Add(1) }
	daemonFileCacheMu.Unlock()

	lookupFn := func(pids []int) map[int]string {
		return map[int]string{
			830001: "language_server --csrf_token=tok-1",
			830002: "language_server --csrf_token=tok-2",
		}
	}
	isAliveFn := func(int) bool { return true }

	// Pass 1: reads hub_a.json + ls_partial.json; only hub_a succeeds and enters cache.
	cands := discoverDaemonCandidatesForScope(ScopeAny, lookupFn, isAliveFn)
	if len(cands) != 1 || cands[0].HTTPSPort != 43001 {
		t.Fatalf("pass 1 got %+v, want port 43001", cands)
	}
	if got := diskReads.Load(); got != 2 {
		t.Fatalf("pass 1 disk reads = %d, want 2", got)
	}

	// Pass 2: ls_partial is repaired with identical byte size & identical mtime -> retried and picked up immediately.
	if err := os.WriteFile(partialPath, []byte(repairedPayload), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(partialPath, fixedTime, fixedTime); err != nil {
		t.Fatal(err)
	}
	diskReads.Store(0)
	cands = discoverDaemonCandidatesForScope(ScopeAny, lookupFn, isAliveFn)
	if len(cands) != 2 {
		t.Fatalf("pass 2 got %d candidates (%+v), want 2", len(cands), cands)
	}
	if got := diskReads.Load(); got != 1 {
		t.Fatalf("pass 2 disk reads = %d, want 1 (only ls_partial)", got)
	}

	// Pass 3: update hub_a.json with different size -> only hub_a is re-read.
	if err := os.WriteFile(filePath, []byte(fmt.Sprintf(`{"pid":%d,"httpsPort":43011,"csrfToken":"tok-1-updated"}`, pid)), 0o600); err != nil {
		t.Fatal(err)
	}
	diskReads.Store(0)
	cands = discoverDaemonCandidatesForScope(ScopeAny, lookupFn, isAliveFn)
	if len(cands) != 2 || cands[0].HTTPSPort != 43011 {
		t.Fatalf("pass 3 got %+v, want updated port 43011", cands)
	}
	if got := diskReads.Load(); got != 1 {
		t.Fatalf("pass 3 disk reads = %d, want 1 (only hub_a)", got)
	}

	// Pass 4: delete ls_partial.json -> pruned from daemonFileCache immediately.
	if err := os.Remove(partialPath); err != nil {
		t.Fatal(err)
	}
	diskReads.Store(0)
	cands = discoverDaemonCandidatesForScope(ScopeAny, lookupFn, isAliveFn)
	if len(cands) != 1 || cands[0].HTTPSPort != 43011 {
		t.Fatalf("pass 4 got %+v, want only hub_a", cands)
	}
	if got := diskReads.Load(); got != 0 {
		t.Fatalf("pass 4 disk reads = %d, want 0", got)
	}
	daemonFileCacheMu.RLock()
	_, stillCached := daemonFileCache[filepath.Clean(partialPath)]
	daemonFileCacheMu.RUnlock()
	if stillCached {
		t.Fatalf("expected deleted file %s to be pruned from daemonFileCache", partialPath)
	}

	// Pass 5: advance clock past daemonFileCacheMaxAge -> triggers periodic revalidation even if fingerprint unchanged.
	daemonFileCacheMu.Lock()
	fakeNow = fakeNow.Add(daemonFileCacheMaxAge + time.Second)
	daemonFileCacheMu.Unlock()
	diskReads.Store(0)
	cands = discoverDaemonCandidatesForScope(ScopeAny, lookupFn, isAliveFn)
	if len(cands) != 1 || cands[0].HTTPSPort != 43011 {
		t.Fatalf("pass 5 got %+v, want port 43011", cands)
	}
	if got := diskReads.Load(); got != 1 {
		t.Fatalf("pass 5 disk reads after TTL expiry = %d, want 1", got)
	}
}

func TestDaemonDiscoveryCacheForceScanAndResetBackoffBypassSameMtimeOverwrite(t *testing.T) {
	daemonDir := setupDaemonCacheTestEnv(t)

	const pid = 840001
	filePath := filepath.Join(daemonDir, "hub_same.json")
	fixedTime := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)

	writeSameStamp := func(port int) {
		t.Helper()
		payload := fmt.Sprintf(`{"pid":%d,"httpsPort":%d,"csrfToken":"same-tok"}`, pid, port)
		if err := os.WriteFile(filePath, []byte(payload), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(filePath, fixedTime, fixedTime); err != nil {
			t.Fatal(err)
		}
	}

	writeSameStamp(44001)

	insp := NewInspector(5 * time.Second)
	insp.forceScanCooldown = 0
	insp.pidAliveFn = func(p int) bool { return p == pid }
	insp.lookupCmdlinesFn = func(pids []int) map[int]string {
		return map[int]string{pid: "language_server --csrf_token=same-tok"}
	}
	activePort := 44001
	insp.verifyPortFn = func(port int, csrf string) bool {
		return port == activePort && csrf == "same-tok"
	}

	if got := insp.Scan(); got == nil || got.Port != 44001 {
		t.Fatalf("initial Scan() = %+v, want port 44001", got)
	}

	// Overwrite in place with identical length and identical mtime, then ForceScan().
	activePort = 44002
	writeSameStamp(44002)
	if got := insp.ForceScan(); got == nil || got.Port != 44002 {
		t.Fatalf("ForceScan() after same-size/same-mtime overwrite = %+v, want port 44002", got)
	}

	// Overwrite again with identical length and identical mtime, then ResetBackoff() + Scan().
	activePort = 44003
	writeSameStamp(44003)
	insp.ResetBackoff()
	if got := insp.Scan(); got == nil || got.Port != 44003 {
		t.Fatalf("Scan() after ResetBackoff() = %+v, want port 44003", got)
	}
}

func TestDaemonDiscoveryCacheConcurrentForceScanDoesNotRegressToStaleValue(t *testing.T) {
	daemonDir := setupDaemonCacheTestEnv(t)

	const pid = 845001
	filePath := filepath.Join(daemonDir, "hub_race.json")
	fixedTime := time.Date(2026, 12, 13, 13, 0, 0, 0, time.UTC)

	writeSameStamp := func(port int) {
		t.Helper()
		payload := fmt.Sprintf(`{"pid":%d,"httpsPort":%d,"csrfToken":"race-tok"}`, pid, port)
		if err := os.WriteFile(filePath, []byte(payload), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(filePath, fixedTime, fixedTime); err != nil {
			t.Fatal(err)
		}
	}

	writeSameStamp(44501)

	lookupFn := func(pids []int) map[int]string {
		return map[int]string{pid: "language_server --csrf_token=race-tok"}
	}

	// Scan A reads the old file (44501), then pauses inside isPIDAlive BEFORE committing to cache.
	scanAReadDone := make(chan struct{})
	releaseScanA := make(chan struct{})
	scanADone := make(chan []DaemonCandidate, 1)

	go func() {
		cands := discoverDaemonCandidatesWithOptions(ScopeAny, lookupFn, func(p int) bool {
			close(scanAReadDone)
			<-releaseScanA
			return p == pid
		}, false)
		scanADone <- cands
	}()

	<-scanAReadDone

	// While Scan A is paused with the stale value (44501), overwrite the file in place with
	// identical size & mtime and run Scan B with bypassCache=true (ForceScan).
	writeSameStamp(44502)
	candsB := discoverDaemonCandidatesWithOptions(ScopeAny, lookupFn, func(p int) bool { return p == pid }, true)
	if len(candsB) != 1 || candsB[0].HTTPSPort != 44502 {
		t.Fatalf("scan B got %+v, want port 44502", candsB)
	}

	// Release Scan A so it reaches its cache commit step AFTER Scan B already committed 44502.
	close(releaseScanA)
	<-scanADone

	// Subsequent normal scan hitting cache MUST observe 44502 (Scan A must NOT regress cache to 44501).
	var diskReads atomic.Int32
	daemonFileCacheMu.Lock()
	daemonFileReadHook = func(string) { diskReads.Add(1) }
	daemonFileCacheMu.Unlock()

	candsAfter := discoverDaemonCandidatesForScope(ScopeAny, lookupFn, func(p int) bool { return p == pid })
	if len(candsAfter) != 1 || candsAfter[0].HTTPSPort != 44502 {
		t.Fatalf("cache regressed after out-of-order concurrent commit: got %+v, want port 44502", candsAfter)
	}
	if got := diskReads.Load(); got != 0 {
		t.Fatalf("expected cache hit with 0 disk reads after ForceScan, got %d", got)
	}
}

func TestDaemonDiscoveryCacheOverrideBypassesSharedCache(t *testing.T) {
	_ = setupDaemonCacheTestEnv(t)

	overrideDir := t.TempDir()
	oldOverride := daemonDirOverride
	daemonDirOverride = overrideDir
	t.Cleanup(func() { daemonDirOverride = oldOverride })

	const pid = 846001
	filePath := filepath.Join(overrideDir, "hub_override.json")
	fixedTime := time.Date(2026, 12, 13, 14, 0, 0, 0, time.UTC)

	writeSameStamp := func(port int) {
		t.Helper()
		payload := fmt.Sprintf(`{"pid":%d,"httpsPort":%d,"csrfToken":"ov-tok"}`, pid, port)
		if err := os.WriteFile(filePath, []byte(payload), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(filePath, fixedTime, fixedTime); err != nil {
			t.Fatal(err)
		}
	}

	lookupFn := func(pids []int) map[int]string {
		return map[int]string{pid: "language_server --csrf_token=ov-tok"}
	}
	isAliveFn := func(p int) bool { return p == pid }

	writeSameStamp(44601)
	cands1 := discoverDaemonCandidatesForScope(ScopeAny, lookupFn, isAliveFn)
	if len(cands1) != 1 || cands1[0].HTTPSPort != 44601 {
		t.Fatalf("pass 1 got %+v, want port 44601", cands1)
	}

	// Overwrite with identical size & mtime: override mode must bypass cache even on non-Force scan.
	writeSameStamp(44602)
	cands2 := discoverDaemonCandidatesForScope(ScopeAny, lookupFn, isAliveFn)
	if len(cands2) != 1 || cands2[0].HTTPSPort != 44602 {
		t.Fatalf("pass 2 under daemonDirOverride got %+v, want port 44602", cands2)
	}

	daemonFileCacheMu.RLock()
	cacheLen := len(daemonFileCache)
	daemonFileCacheMu.RUnlock()
	if cacheLen != 0 {
		t.Fatalf("expected daemonDirOverride scans not to populate shared cache, got %d entries", cacheLen)
	}
}

func TestDaemonDiscoveryCacheCapacityEviction(t *testing.T) {
	daemonDir := setupDaemonCacheTestEnv(t)

	// Pre-seed cache with maxDaemonFileCacheEntries entries from an unrelated synthetic dir.
	baseTime := time.Date(2026, 12, 13, 15, 0, 0, 0, time.UTC)
	oldDir := t.TempDir()
	daemonFileCacheMu.Lock()
	for i := 0; i < maxDaemonFileCacheEntries; i++ {
		k := filepath.Join(oldDir, fmt.Sprintf("hub_old_%04d.json", i))
		daemonFileCache[k] = daemonFileCacheEntry{
			fp:         daemonFileFingerprint{size: 64, modTimeNano: int64(i + 1)},
			info:       daemonDiscoveryInfo{PID: 900000 + i, HTTPSPort: 50000 + (i % 1000)},
			cachedAt:   baseTime.Add(time.Duration(i) * time.Millisecond),
			writtenSeq: 1,
		}
	}
	daemonFileCacheNow = func() time.Time { return baseTime.Add(time.Second) }
	daemonFileCacheMu.Unlock()

	// Discover 5 new files to push total entries over maxDaemonFileCacheEntries.
	for i := 0; i < 5; i++ {
		payload := fmt.Sprintf(`{"pid":%d,"httpsPort":%d,"csrfToken":"cap-%d"}`, 847000+i, 44700+i, i)
		if err := os.WriteFile(filepath.Join(daemonDir, fmt.Sprintf("hub_new_%02d.json", i)), []byte(payload), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	_ = discoverDaemonCandidatesForScope(ScopeAny, func(pids []int) map[int]string {
		return map[int]string{}
	}, func(int) bool { return false })

	daemonFileCacheMu.RLock()
	afterLen := len(daemonFileCache)
	daemonFileCacheMu.RUnlock()
	if afterLen > maxDaemonFileCacheEntries {
		t.Fatalf("expected cache size <= %d after eviction, got %d", maxDaemonFileCacheEntries, afterLen)
	}
	if afterLen < 5 {
		t.Fatalf("expected newest discovered entries to survive eviction, got size %d", afterLen)
	}
}

func TestDaemonDiscoveryCacheConcurrentSafety(t *testing.T) {
	daemonDir := setupDaemonCacheTestEnv(t)

	for i := 0; i < 12; i++ {
		payload := fmt.Sprintf(`{"pid":%d,"httpsPort":%d,"csrfToken":"tok-%d"}`, 850000+i, 45000+i, i)
		if err := os.WriteFile(filepath.Join(daemonDir, fmt.Sprintf("hub_c_%02d.json", i)), []byte(payload), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	lookupFn := func(pids []int) map[int]string {
		out := make(map[int]string, len(pids))
		for _, p := range pids {
			out[p] = "language_server --csrf_token=tok"
		}
		return out
	}
	isAliveFn := func(int) bool { return true }

	var wg sync.WaitGroup
	errCh := make(chan error, 6)
	for g := 0; g < 6; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for iter := 0; iter < 30; iter++ {
				bypass := (id+iter)%5 == 0
				cands := discoverDaemonCandidatesWithOptions(ScopeAny, lookupFn, isAliveFn, bypass)
				if len(cands) != 12 {
					errCh <- fmt.Errorf("goroutine %d iter %d: got %d candidates, want 12", id, iter, len(cands))
					return
				}
				if iter%11 == 0 {
					clearDaemonDiscoveryFileCache()
				}
			}
		}(g)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}
}
