package proxy

import (
	"bufio"
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/testutil"
)

func resetHierarchyStoreForTest(t testing.TB) {
	t.Helper()
	hierarchyMu.Lock()
	origCache := hierarchyCache
	origSnap := hierarchyReadOnlySnap
	origStamp := hierarchyDBStamp
	origStampVal := hierarchyDBStampVal
	origStampByPath := hierarchyDBStampByPath
	origRefreshByPath := hierarchyDBRefreshByPath
	hierarchyCache = make(map[string]hierarchyMeta)
	hierarchyReadOnlySnap = nil
	hierarchyDBStamp = ""
	hierarchyDBStampVal = sqliteDBStampKey{}
	hierarchyDBStampByPath = make(map[string]sqliteDBStampKey)
	hierarchyDBRefreshByPath = make(map[string]hierarchyDBRefreshState)
	hierarchyMu.Unlock()

	origRecheckCD := hierarchyRunningRecheckCooldown
	origVisCD := visibilityMetaRefreshCooldown
	origFailCD := hierarchyFailureCooldown
	origNowFn := hierarchyNowFn

	t.Cleanup(func() {
		hierarchyMu.Lock()
		hierarchyCache = origCache
		hierarchyReadOnlySnap = origSnap
		hierarchyDBStamp = origStamp
		hierarchyDBStampVal = origStampVal
		hierarchyDBStampByPath = origStampByPath
		hierarchyDBRefreshByPath = origRefreshByPath
		hierarchyMu.Unlock()
		hierarchyRunningRecheckCooldown = origRecheckCD
		visibilityMetaRefreshCooldown = origVisCD
		hierarchyFailureCooldown = origFailCD
		hierarchyNowFn = origNowFn
	})
}

// TestHighFreqWALChurn_CoalescesAndThrottlesVisibilityAndHierarchyScans simulates continuous
// conversation_summaries.db-wal mutations (matching Windows 11 multi-session high CPU / 112GB read)
// and verifies:
//  1. Concurrent callers arriving while -wal changes coalesce behind dbPath singleflight (no parallel overlap).
//  2. snapshotLocalVisibilityMeta and EnrichSummariesHierarchyForDB enforce minimum cooldowns under churn.
//  3. Brand-new unknown cascade IDs bypass the running-recheck cooldown immediately.
//  4. After cooldown expires, visibility/hidden changes in SQLite are picked up accurately.
func TestHighFreqWALChurn_CoalescesAndThrottlesVisibilityAndHierarchyScans(t *testing.T) {
	testutil.TempHome(t)
	resetHierarchyStoreForTest(t)

	dir := t.TempDir()
	dbPath := filepath.Join(dir, "conversation_summaries.db")
	walPath := dbPath + "-wal"
	if err := os.WriteFile(dbPath, []byte("sqlite-base"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(walPath, []byte("wal-0"), 0o600); err != nil {
		t.Fatal(err)
	}

	hierarchyRunningRecheckCooldown = 120 * time.Millisecond
	visibilityMetaRefreshCooldown = 120 * time.Millisecond

	// Use a deterministic virtual clock so cooldown boundary assertions never flake
	// under shared CI runner CPU starvation or slow os.WriteFile syscalls.
	var clockMu sync.Mutex
	curTime := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	hierarchyNowFn = func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return curTime
	}
	advanceClock := func(d time.Duration) {
		clockMu.Lock()
		curTime = curTime.Add(d)
		clockMu.Unlock()
	}

	var (
		scanCalls     atomic.Int32
		activeScans   atomic.Int32
		maxConcurrent atomic.Int32
		phase         atomic.Int32
	)
	origReader := readConversationSummariesPureGo
	readConversationSummariesPureGo = func(path string) ([]cockpit.PureConversationSummaryRow, error) {
		cur := activeScans.Add(1)
		for {
			prev := maxConcurrent.Load()
			if cur <= prev || maxConcurrent.CompareAndSwap(prev, cur) {
				break
			}
		}
		defer activeScans.Add(-1)
		scanCalls.Add(1)
		time.Sleep(15 * time.Millisecond)

		rows := []cockpit.PureConversationSummaryRow{
			{ConversationID: "main-run", ParentConversationID: "", NestingDepth: 0},
			{ConversationID: "cli-hidden", Source: "CORTEX_TRAJECTORY_SOURCE_CLI", ProjectID: defaultCLIProjectID},
		}
		if phase.Load() >= 1 {
			rows = append(rows, cockpit.PureConversationSummaryRow{
				ConversationID:       "brand-new-sub",
				ParentConversationID: "main-run",
				NestingDepth:         1,
			})
		}
		if phase.Load() >= 2 {
			// Simulate cli-hidden moving to a real project (visible again).
			rows[1].ProjectID = "proj-real"
		}
		return rows, nil
	}
	t.Cleanup(func() { readConversationSummariesPureGo = origReader })

	// 1. Concurrent storm while -wal mutates continuously: singleflight keyed by dbPath must keep maxConcurrent == 1.
	var wg sync.WaitGroup
	stopMutate := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 1; ; i++ {
			select {
			case <-stopMutate:
				return
			default:
				_ = os.WriteFile(walPath, []byte(fmt.Sprintf("wal-churn-%d-%s", i, strings.Repeat("x", i%64))), 0o600)
				time.Sleep(2 * time.Millisecond)
			}
		}
	}()

	var callers sync.WaitGroup
	for g := 0; g < 12; g++ {
		callers.Add(1)
		go func(idx int) {
			defer callers.Done()
			for j := 0; j < 20; j++ {
				if (idx+j)%2 == 0 {
					meta := snapshotLocalVisibilityMeta(dbPath)
					if _, ok := meta["cli-hidden"]; !ok {
						t.Errorf("missing cli-hidden in visibility snapshot")
					}
				} else {
					sums := map[string]map[string]interface{}{
						"main-run": {"status": "CASCADE_RUN_STATUS_RUNNING"},
					}
					EnrichSummariesHierarchyForDB(context.Background(), dbPath, sums)
				}
				time.Sleep(1 * time.Millisecond)
			}
		}(g)
	}
	callers.Wait()
	close(stopMutate)
	wg.Wait()

	if mc := maxConcurrent.Load(); mc != 1 {
		t.Fatalf("expected dbPath singleflight to serialize scans (maxConcurrent=1), got %d", mc)
	}
	// Across 240 calls during continuous WAL churn (<80ms total), cooldown must cap scans to at most 2-3
	// (cold scan + first running recheck), never 240.
	if got := scanCalls.Load(); got > 4 {
		t.Fatalf("expected cooldown to cap scans during 240-call WAL churn to <=4, got %d", got)
	}

	// 2. Brand-new unknown cascade ID must bypass running-recheck cooldown immediately.
	phase.Store(1)
	_ = os.WriteFile(walPath, []byte("wal-new-subagent-frame-123456"), 0o600)
	newSums := map[string]map[string]interface{}{
		"main-run":      {"status": "CASCADE_RUN_STATUS_RUNNING"},
		"brand-new-sub": {"status": "CASCADE_RUN_STATUS_RUNNING"},
	}
	EnrichSummariesHierarchyForDB(context.Background(), dbPath, newSums)
	if got := newSums["brand-new-sub"]["parentConversationId"]; got != "main-run" {
		t.Fatalf("brand-new unknown cascade did not discover parent immediately: got %v", got)
	}

	// 3. After cooldown elapses and WAL changes, visibility refresh picks up updated flags accurately.
	phase.Store(2)
	advanceClock(60 * time.Millisecond)
	_ = os.WriteFile(walPath, []byte("wal-visibility-still-in-cooldown-123"), 0o600)
	if isHierarchyVisibilityRefreshDue(dbPath) {
		t.Fatalf("expected isHierarchyVisibilityRefreshDue=false before cooldown elapses")
	}
	advanceClock(80 * time.Millisecond)
	_ = os.WriteFile(walPath, []byte("wal-visibility-change-frame-abcdef"), 0o600)
	if !isHierarchyVisibilityRefreshDue(dbPath) {
		t.Fatalf("expected isHierarchyVisibilityRefreshDue=true after cooldown + WAL change")
	}
	refreshed := snapshotLocalVisibilityMeta(dbPath)
	if refreshed["cli-hidden"].defaultCLIProject {
		t.Fatalf("expected cli-hidden defaultCLIProject=false after cooldown refresh, got %+v", refreshed["cli-hidden"])
	}
	// Immediately after refresh (and still within cooldown), isHierarchyVisibilityRefreshDue must suppress further churn.
	_ = os.WriteFile(walPath, []byte("wal-immediate-churn-frame-zyxwvu"), 0o600)
	if isHierarchyVisibilityRefreshDue(dbPath) {
		t.Fatalf("expected isHierarchyVisibilityRefreshDue=false immediately within cooldown")
	}
	advanceClock(100 * time.Millisecond)
	if isHierarchyVisibilityRefreshDue(dbPath) {
		t.Fatalf("expected isHierarchyVisibilityRefreshDue=false while still inside cooldown")
	}
	advanceClock(30 * time.Millisecond)
	if !isHierarchyVisibilityRefreshDue(dbPath) {
		t.Fatalf("expected isHierarchyVisibilityRefreshDue=true once cooldown expires again")
	}
}

func TestHighFreqWALChurn_EndToEndRealSQLiteReadReduction(t *testing.T) {
	sqliteBin, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Skip("sqlite3 CLI not installed")
	}
	testutil.TempHome(t)
	resetHierarchyStoreForTest(t)
	cockpit.ResetPureSQLiteCachesForTest()
	t.Cleanup(cockpit.ResetPureSQLiteCachesForTest)

	dir := t.TempDir()
	dbPath := filepath.Join(dir, "conversation_summaries.db")
	cmd := exec.Command(sqliteBin, "-bail", "-batch", "-noheader", dbPath)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("sqlite3 stdin pipe: %v", err)
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("sqlite3 stdout pipe: %v", err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start sqlite3: %v", err)
	}
	t.Cleanup(func() {
		_, _ = io.WriteString(stdin, ".quit\n")
		_ = stdin.Close()
		_ = cmd.Wait()
	})
	scanner := bufio.NewScanner(stdoutPipe)
	seq := 0
	runSQL := func(q string) {
		seq++
		marker := fmt.Sprintf("__PROXY_SQLITE_SYNC_%d__", seq)
		if _, werr := io.WriteString(stdin, q+"\nSELECT '"+marker+"';\n"); werr != nil {
			t.Fatalf("sqlite3 stdin write: %v", werr)
		}
		for scanner.Scan() {
			if strings.TrimSpace(scanner.Text()) == marker {
				return
			}
		}
		t.Fatalf("sqlite3 exited before marker %s (err=%v)", marker, scanner.Err())
	}

	rawHidden := hex.EncodeToString(testEncodeProtoBytesField(17, testEncodeProtoBytesField(12, testEncodeProtoVarintField(3, 1))))
	var sb strings.Builder
	sb.WriteString(`
PRAGMA journal_mode=WAL;
PRAGMA wal_autocheckpoint=0;
CREATE TABLE conversation_summaries (
	conversation_id TEXT PRIMARY KEY,
	title TEXT NOT NULL DEFAULT '',
	preview TEXT NOT NULL DEFAULT '',
	step_count INTEGER NOT NULL DEFAULT 0,
	last_modified_time TEXT NOT NULL DEFAULT '',
	workspace_uris TEXT NOT NULL DEFAULT '[]',
	status TEXT NOT NULL DEFAULT '',
	source TEXT NOT NULL DEFAULT '',
	project_id TEXT NOT NULL DEFAULT '',
	agent_name TEXT NOT NULL DEFAULT '',
	parent_conversation_id TEXT NOT NULL DEFAULT '',
	nesting_depth INTEGER NOT NULL DEFAULT 0,
	raw_summary BLOB
);
CREATE TABLE fts_noise (id INTEGER PRIMARY KEY AUTOINCREMENT, body BLOB);
BEGIN;
INSERT INTO conversation_summaries VALUES ('11111111-1111-1111-1111-111111111111', 'Active Main', 'hello', 10, '2026-12-25T14:00:00Z', '[]', 'running', '', 'proj-1', '', '', 0, NULL);
INSERT INTO conversation_summaries VALUES ('22222222-2222-2222-2222-222222222222', 'Hidden Task', 'secret', 3, '2026-12-25T14:00:01Z', '[]', 'IDLE', '', 'proj-1', '', '', 0, X'` + rawHidden + `');
COMMIT;
PRAGMA wal_checkpoint(TRUNCATE);
BEGIN;
`)
	for i := 0; i < 96; i++ {
		sb.WriteString("INSERT INTO fts_noise(body) VALUES (randomblob(32768));\n")
	}
	sb.WriteString("COMMIT;\n")
	runSQL(sb.String())

	// Warm initial snapshot under a deterministic virtual clock so slow sqlite3 subprocess
	// I/O on busy CI runners cannot accidentally push the 40-iteration loop past the 3s cooldown.
	var clockMu sync.Mutex
	curTime := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	hierarchyNowFn = func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return curTime
	}

	meta0 := snapshotLocalVisibilityMeta(dbPath)
	if !meta0["22222222-2222-2222-2222-222222222222"].hiddenAlways {
		t.Fatalf("expected hiddenAlways=true from raw_summary, got %+v", meta0["22222222-2222-2222-2222-222222222222"])
	}

	// Simulate 40 rapid WAL writes + 40 pairs of visibility/hierarchy polls within cooldown.
	beforeBytes := cockpit.PureSQLiteReadBytesTotal()
	for i := 0; i < 40; i++ {
		clockMu.Lock()
		curTime = curTime.Add(10 * time.Millisecond)
		clockMu.Unlock()
		if i%5 == 0 {
			runSQL("PRAGMA wal_autocheckpoint=0; INSERT INTO fts_noise(body) VALUES (randomblob(16384));")
		}
		meta := snapshotLocalVisibilityMeta(dbPath)
		if !meta["22222222-2222-2222-2222-222222222222"].hiddenAlways {
			t.Fatalf("iter %d lost hiddenAlways flag", i)
		}
		sums := map[string]map[string]interface{}{
			"11111111-1111-1111-1111-111111111111": {"status": "CASCADE_RUN_STATUS_RUNNING"},
		}
		EnrichSummariesHierarchyForDB(context.Background(), dbPath, sums)
	}
	readBytes := cockpit.PureSQLiteReadBytesTotal() - beforeBytes
	walInfo, _ := os.Stat(dbPath + "-wal")
	// Even across 80 calls during continuous WAL growth on a >3 MiB WAL, total read bytes must be
	// tiny (at most 1 incremental delta on the first running recheck, far less than a single full WAL read).
	if readBytes > walInfo.Size()/2 {
		t.Fatalf("end-to-end read bytes too high under WAL churn: read=%d bytes (walSize=%d)", readBytes, walInfo.Size())
	}
	t.Logf("End-to-end 80 visibility+hierarchy polls across >%.2f MiB churning WAL read only %.1f KiB",
		float64(walInfo.Size())/(1<<20), float64(readBytes)/1024.0)
}

func BenchmarkSnapshotLocalVisibilityMeta_WarmAndChurn(b *testing.B) {
	testutil.TempHome(b)
	resetHierarchyStoreForTest(b)

	dir := b.TempDir()
	dbPath := filepath.Join(dir, "conversation_summaries.db")
	walPath := dbPath + "-wal"
	if err := os.WriteFile(dbPath, []byte("sqlite-base"), 0o600); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(walPath, []byte("wal-0"), 0o600); err != nil {
		b.Fatal(err)
	}

	origReader := readConversationSummariesPureGo
	rows := make([]cockpit.PureConversationSummaryRow, 500)
	for i := range rows {
		rows[i] = cockpit.PureConversationSummaryRow{
			ConversationID: fmt.Sprintf("conv-%04d", i),
			ProjectID:      "proj-1",
		}
	}
	readConversationSummariesPureGo = func(string) ([]cockpit.PureConversationSummaryRow, error) {
		return rows, nil
	}
	b.Cleanup(func() { readConversationSummariesPureGo = origReader })

	// Warm initial cache (500 entries).
	if got := snapshotLocalVisibilityMeta(dbPath); len(got) != 500 {
		b.Fatalf("expected 500 entries, got %d", len(got))
	}

	b.Run("WarmHit_ZeroCopy", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			m := snapshotLocalVisibilityMeta(dbPath)
			if len(m) != 500 {
				b.Fatalf("len=%d", len(m))
			}
		}
	})
}

func TestEnrichSummariesHierarchy_RespectsContextCancelAndFailureCooldown(t *testing.T) {
	testutil.TempHome(t)
	resetHierarchyStoreForTest(t)

	dir := t.TempDir()
	dbPath := filepath.Join(dir, "locked_summaries.db")
	if err := os.WriteFile(dbPath, []byte("not-a-valid-sqlite-db"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. Verify caller ctx deadline stops waiting instead of blocking behind a slow DB scan.
	origReader := readConversationSummariesPureGo
	unblock := make(chan struct{})
	var calls atomic.Int32
	readConversationSummariesPureGo = func(string) ([]cockpit.PureConversationSummaryRow, error) {
		calls.Add(1)
		<-unblock
		return nil, nil
	}
	t.Cleanup(func() {
		readConversationSummariesPureGo = origReader
	})

	shortCtx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	start := time.Now()
	EnrichSummariesHierarchyForDB(shortCtx, dbPath, map[string]map[string]interface{}{
		"cid-slow-ctx": {"status": "CASCADE_RUN_STATUS_IDLE"},
	})
	elapsed := time.Since(start)
	close(unblock)
	if elapsed > 300*time.Millisecond {
		t.Fatalf("EnrichSummariesHierarchyForDB ignored ctx deadline: took %v", elapsed)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected 1 leader scan call, got %d", calls.Load())
	}

	// 2. Verify failure cooldown avoids repeating expensive fallbacks on consecutive calls.
	resetHierarchyStoreForTest(t)
	hierarchyFailureCooldown = 5 * time.Second
	var failScanCalls atomic.Int32
	readConversationSummariesPureGo = func(string) ([]cockpit.PureConversationSummaryRow, error) {
		failScanCalls.Add(1)
		return nil, fmt.Errorf("simulated locked db")
	}
	// Point PATH to an empty temp dir so sqlite3/python fallbacks fail immediately without spawning tools.
	t.Setenv("PATH", t.TempDir())

	EnrichSummariesHierarchyForDB(context.Background(), dbPath, map[string]map[string]interface{}{
		"cid-fail-1": {"status": "CASCADE_RUN_STATUS_IDLE"},
	})
	EnrichSummariesHierarchyForDB(context.Background(), dbPath, map[string]map[string]interface{}{
		"cid-fail-2": {"status": "CASCADE_RUN_STATUS_IDLE"},
	})
	if got := failScanCalls.Load(); got != 1 {
		t.Fatalf("expected failure cooldown to suppress repeated scans (got %d calls, want 1)", got)
	}
}
