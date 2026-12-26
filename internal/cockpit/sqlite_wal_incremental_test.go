package cockpit

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// liveSQLiteWriter keeps a real sqlite3 CLI session open against a WAL-mode DB so the
// companion -wal file stays live across commits (matching Antigravity's language_server).
type liveSQLiteWriter struct {
	t      testing.TB
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Scanner
	seq    int
}

func newLiveSQLiteWriter(t testing.TB, dbPath string) *liveSQLiteWriter {
	t.Helper()
	sqliteBin, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Skip("sqlite3 CLI not installed")
	}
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
	w := &liveSQLiteWriter{
		t:      t,
		cmd:    cmd,
		stdin:  stdin,
		stdout: bufio.NewScanner(stdoutPipe),
	}
	t.Cleanup(func() {
		_, _ = io.WriteString(w.stdin, ".quit\n")
		_ = w.stdin.Close()
		_ = w.cmd.Wait()
	})
	return w
}

func (w *liveSQLiteWriter) exec(sqlText string) {
	w.t.Helper()
	w.seq++
	marker := fmt.Sprintf("__SQLITE_SYNC_%d__", w.seq)
	if _, err := io.WriteString(w.stdin, sqlText+"\nSELECT '"+marker+"';\n"); err != nil {
		w.t.Fatalf("write sqlite3 stdin: %v", err)
	}
	for w.stdout.Scan() {
		if strings.TrimSpace(w.stdout.Text()) == marker {
			return
		}
	}
	w.t.Fatalf("sqlite3 exited before marker %s (err=%v)", marker, w.stdout.Err())
}

func seedHighChurnSummaryDB(t testing.TB, dir string, summaryCount, noiseChunks int) (string, *liveSQLiteWriter) {
	t.Helper()
	dbPath := filepath.Join(dir, "conversation_summaries.db")
	w := newLiveSQLiteWriter(t, dbPath)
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
CREATE TABLE conversations_fts_mock (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	conv_id TEXT NOT NULL,
	payload BLOB NOT NULL
);
BEGIN;
`)
	// Protobuf raw_summary with trajectory_metadata.project_id = "proj-real"
	rawNormal := hex.EncodeToString([]byte{0x8a, 0x01, 0x0b, 0x92, 0x01, 0x09, 'p', 'r', 'o', 'j', '-', 'r', 'e', 'a', 'l'})
	for i := 0; i < summaryCount; i++ {
		fmt.Fprintf(&sb,
			"INSERT INTO conversation_summaries VALUES ('conv-%04d', 'Session %d', 'preview %d', %d, '2026-12-25T14:00:00Z', '[]', 'IDLE', '', 'proj-real', '', '', 0, X'%s');\n",
			i, i, i, i+1, rawNormal,
		)
	}
	sb.WriteString("COMMIT;\nPRAGMA wal_checkpoint(TRUNCATE);\nBEGIN;\n")
	// Seed large unrelated table writes into -wal (simulating conversations_fts indexing) without checkpointing.
	for i := 0; i < noiseChunks; i++ {
		fmt.Fprintf(&sb, "INSERT INTO conversations_fts_mock(conv_id, payload) VALUES ('conv-0000', randomblob(32768));\n")
	}
	sb.WriteString("COMMIT;\n")
	w.exec(sb.String())
	return dbPath, w
}

func TestReadConversationSummariesPureGo_IncrementalWALAndDirtyPageSkip(t *testing.T) {
	ResetPureSQLiteCachesForTest()
	t.Cleanup(ResetPureSQLiteCachesForTest)

	dir := t.TempDir()
	// Create DB + ~4 MiB live WAL containing unrelated FTS-like noise pages.
	dbPath, writer := seedHighChurnSummaryDB(t, dir, 60, 128)
	walPath := dbPath + "-wal"
	walInfo, err := os.Stat(walPath)
	if err != nil || walInfo.Size() < 2<<20 {
		t.Fatalf("expected multi-MiB live WAL, stat err=%v info=%v", err, walInfo)
	}

	// 1. Cold read: builds incremental WAL offset index and summary rows snapshot.
	rows1, err := ReadConversationSummariesPureGo(dbPath)
	if err != nil {
		t.Fatalf("cold ReadConversationSummariesPureGo: %v", err)
	}
	if len(rows1) != 60 {
		t.Fatalf("cold rows=%d, want 60", len(rows1))
	}

	// 2. Unchanged DB+WAL repeated reads must read near-zero bytes (header + last frame check only).
	beforeUnchanged := PureSQLiteReadBytesTotal()
	for i := 0; i < 20; i++ {
		rows, rerr := ReadConversationSummariesPureGo(dbPath)
		if rerr != nil || len(rows) != 60 {
			t.Fatalf("unchanged read %d failed: len=%d err=%v", i, len(rows), rerr)
		}
	}
	unchangedBytes := PureSQLiteReadBytesTotal() - beforeUnchanged
	if unchangedBytes > 64<<10 {
		t.Fatalf("unchanged repeated reads read %d bytes (want <= 64 KiB)", unchangedBytes)
	}

	// 3. Simulate 25 high-frequency FTS5-only WAL appends (32 KiB each, ~800 KiB delta on top of 4+ MiB WAL).
	// Before incremental WAL indexing, 25 reads would re-read 25 * ~4.5 MiB = >110 MiB!
	// With incremental WAL offset indexing + visited-page dirty check, total read bytes must stay
	// proportional ONLY to the ~800 KiB delta (<< 4 MiB).
	beforeChurn := PureSQLiteReadBytesTotal()
	for i := 0; i < 25; i++ {
		writer.exec("INSERT INTO conversations_fts_mock(conv_id, payload) VALUES ('conv-0001', randomblob(32768));")
		rows, rerr := ReadConversationSummariesPureGo(dbPath)
		if rerr != nil || len(rows) != 60 {
			t.Fatalf("fts churn iter %d failed: len=%d err=%v", i, len(rows), rerr)
		}
	}
	churnBytes := PureSQLiteReadBytesTotal() - beforeChurn
	postWalInfo, _ := os.Stat(walPath)
	naiveBytes := int64(25) * postWalInfo.Size()
	if churnBytes >= naiveBytes/10 {
		t.Fatalf("incremental WAL read amplification too high: read=%d bytes across 25 appends (walSize=%d, naive=%d)", churnBytes, postWalInfo.Size(), naiveBytes)
	}
	t.Logf("25 FTS-only WAL appends on %.2f MiB WAL: actualRead=%.2f MiB vs naive=%.2f MiB (%.1fx reduction)",
		float64(postWalInfo.Size())/(1<<20), float64(churnBytes)/(1<<20), float64(naiveBytes)/(1<<20), float64(naiveBytes)/float64(max(churnBytes, 1)))

	// 4. Actual conversation_summaries row mutation in WAL MUST immediately invalidate cache and reflect new fields.
	writer.exec(`
UPDATE conversation_summaries SET parent_conversation_id = 'conv-0000', nesting_depth = 1, title = 'Subagent Updated' WHERE conversation_id = 'conv-0005';
INSERT INTO conversation_summaries VALUES ('conv-new-hidden', 'Hidden CLI', 'preview', 2, '2026-12-25T14:05:00Z', '[]', 'IDLE', 'CORTEX_TRAJECTORY_SOURCE_CLI', 'default-cli-project', '', '', 0, NULL);
`)
	rowsUpdated, err := ReadConversationSummariesPureGo(dbPath)
	if err != nil {
		t.Fatalf("post-update ReadConversationSummariesPureGo: %v", err)
	}
	if len(rowsUpdated) != 61 {
		t.Fatalf("post-update rows=%d, want 61", len(rowsUpdated))
	}
	byID := make(map[string]PureConversationSummaryRow, len(rowsUpdated))
	for _, r := range rowsUpdated {
		byID[r.ConversationID] = r
	}
	if byID["conv-0005"].ParentConversationID != "conv-0000" || byID["conv-0005"].NestingDepth != 1 || byID["conv-0005"].Title != "Subagent Updated" {
		t.Fatalf("updated row not reflected from WAL: %+v", byID["conv-0005"])
	}
	if byID["conv-new-hidden"].ProjectID != "default-cli-project" || byID["conv-new-hidden"].Source != "CORTEX_TRAJECTORY_SOURCE_CLI" {
		t.Fatalf("newly inserted row not reflected from WAL: %+v", byID["conv-new-hidden"])
	}

	// 5. WAL checkpoint + RESTART (reusing WAL file with new salt) + post-checkpoint update must stay accurate.
	writer.exec(`
PRAGMA wal_checkpoint(RESTART);
UPDATE conversation_summaries SET title = 'After Restart Checkpoint' WHERE conversation_id = 'conv-0001';
`)
	rowsRestart, err := ReadConversationSummariesPureGo(dbPath)
	if err != nil {
		t.Fatalf("post-restart ReadConversationSummariesPureGo: %v", err)
	}
	foundUpdated := false
	for _, r := range rowsRestart {
		if r.ConversationID == "conv-0001" && r.Title == "After Restart Checkpoint" {
			foundUpdated = true
			break
		}
	}
	if !foundUpdated {
		t.Fatalf("expected conv-0001 title update after WAL RESTART checkpoint")
	}

	// 6. WAL checkpoint + TRUNCATE (WAL shrinks to 0 bytes) must still read cleanly from main DB.
	writer.exec(`
PRAGMA wal_checkpoint(TRUNCATE);
UPDATE conversation_summaries SET title = 'After Truncate' WHERE conversation_id = 'conv-0002';
PRAGMA wal_checkpoint(TRUNCATE);
`)
	rowsTrunc, err := ReadConversationSummariesPureGo(dbPath)
	if err != nil {
		t.Fatalf("post-truncate ReadConversationSummariesPureGo: %v", err)
	}
	foundTrunc := false
	for _, r := range rowsTrunc {
		if r.ConversationID == "conv-0002" && r.Title == "After Truncate" {
			foundTrunc = true
			break
		}
	}
	if !foundTrunc {
		t.Fatalf("expected conv-0002 title update after WAL TRUNCATE checkpoint")
	}

	// 7. Concurrent readers while WAL is present must be race-free and consistent.
	writer.exec("INSERT INTO conversations_fts_mock(conv_id, payload) VALUES ('conv-0002', randomblob(32768));")
	var wg sync.WaitGroup
	errCh := make(chan error, 16)
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 10; i++ {
				rs, rerr := ReadConversationSummariesPureGo(dbPath)
				if rerr != nil {
					errCh <- rerr
					return
				}
				if len(rs) != 61 {
					errCh <- fmt.Errorf("unexpected row count %d", len(rs))
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for e := range errCh {
		t.Fatalf("concurrent reader error: %v", e)
	}
}

func BenchmarkReadConversationSummariesPureGo_LargeWALChurn(b *testing.B) {
	ResetPureSQLiteCachesForTest()
	b.Cleanup(ResetPureSQLiteCachesForTest)

	dir := b.TempDir()
	// ~6 MiB live WAL (>4 MiB streaming threshold) with 100 summaries + heavy FTS noise.
	dbPath, _ := seedHighChurnSummaryDB(b, dir, 100, 192)
	walPath := dbPath + "-wal"
	walInfo, err := os.Stat(walPath)
	if err != nil || walInfo.Size() < 4<<20 {
		b.Fatalf("expected >4 MiB live WAL, stat err=%v info=%v", err, walInfo)
	}

	// Warm caches once.
	if rows, err := ReadConversationSummariesPureGo(dbPath); err != nil || len(rows) != 100 {
		b.Fatalf("warmup failed: len=%d err=%v", len(rows), err)
	}

	b.Run("Incremental_UnchangedLargeWAL", func(b *testing.B) {
		beforeBytes := PureSQLiteReadBytesTotal()
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			rows, err := ReadConversationSummariesPureGo(dbPath)
			if err != nil || len(rows) != 100 {
				b.Fatalf("read failed: len=%d err=%v", len(rows), err)
			}
		}
		b.StopTimer()
		readPerOp := float64(PureSQLiteReadBytesTotal()-beforeBytes) / float64(max(b.N, 1))
		b.ReportMetric(readPerOp, "readB/op")
	})

	b.Run("Legacy_FullWALRescanBaseline", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			pages := loadSQLiteWALPages(walPath, 4096)
			if len(pages) == 0 {
				b.Fatalf("expected WAL pages")
			}
		}
		b.StopTimer()
		b.ReportMetric(float64(walInfo.Size()), "readB/op")
	})
}
