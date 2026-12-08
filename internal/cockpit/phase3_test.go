package cockpit

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestTokenHistory_RLockCacheSingleflightForceRefreshAndWALStat(t *testing.T) {
	tempHome := t.TempDir()
	t.Setenv("HOME", tempHome)
	t.Setenv("USERPROFILE", tempHome)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", filepath.Join(tempHome, ".cockpit_tools"))
	t.Setenv("COCKPIT_DATA_DIR", "")

	historyMu.Lock()
	cachedLedger = nil
	cachedLedgerPath = ""
	cachedHistoryResp = nil
	cachedHistoryAt = time.Time{}
	cachedHistoryDayKey = ""
	cachedHistoryPlanTier = ""
	historyMu.Unlock()

	// Seed 6 transcript.jsonl files to exercise bounded parallel cold parsing.
	const fileCount = 6
	for i := 0; i < fileCount; i++ {
		convID := fmt.Sprintf("conv-p3-par-%02d", i)
		logDir := filepath.Join(tempHome, ".gemini", "antigravity", "brain", convID, ".system_generated", "logs")
		if err := os.MkdirAll(logDir, 0o755); err != nil {
			t.Fatal(err)
		}
		line := fmt.Sprintf(
			`{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-12-01T10:00:0%dZ","input_tokens":500,"cache_read_tokens":200,"output_tokens":300,"callId":"p3-%d","chatModel":{"model":"MODEL_PLACEHOLDER_M427"}}`+"\n",
			i, i,
		)
		if err := os.WriteFile(filepath.Join(logDir, "transcript.jsonl"), []byte(line), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Cold parallel load + concurrent singleflight callers under -race.
	var wg sync.WaitGroup
	resps := make([]*TokenHistoryResponse, 8)
	errs := make([]error, 8)
	for i := range resps {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			resps[idx], errs[idx] = GetTokenHistory(false)
		}(i)
	}
	wg.Wait()

	for i := range resps {
		if errs[i] != nil {
			t.Fatalf("caller %d GetTokenHistory error: %v", i, errs[i])
		}
		if resps[i].Summary.TotalTokens != fileCount*1000 {
			t.Fatalf("caller %d TotalTokens = %d, want %d", i, resps[i].Summary.TotalTokens, fileCount*1000)
		}
	}
	firstUpdatedAt := resps[0].UpdatedAt

	// 2. Concurrent RLock 15s cache hits return identical snapshot pointer without write lock.
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := GetTokenHistory(false)
			if err != nil {
				t.Errorf("cached GetTokenHistory error: %v", err)
				return
			}
			if got.UpdatedAt != firstUpdatedAt {
				t.Errorf("expected cached UpdatedAt=%d, got %d", firstUpdatedAt, got.UpdatedAt)
			}
		}()
	}
	wg.Wait()

	// 3. forceRefresh bypasses 15s TTL but preserves mtime+size skip & returns cached aggregation when !dirty.
	time.Sleep(5 * time.Millisecond)
	forcedResp, err := GetTokenHistory(true)
	if err != nil {
		t.Fatalf("GetTokenHistory(true) error: %v", err)
	}
	if forcedResp.Summary.TotalTokens != fileCount*1000 {
		t.Fatalf("forced TotalTokens = %d, want %d", forcedResp.Summary.TotalTokens, fileCount*1000)
	}
	if forcedResp.UpdatedAt != firstUpdatedAt {
		t.Fatalf("expected !dirty forceRefresh to reuse cached aggregation (UpdatedAt=%d), got %d", firstUpdatedAt, forcedResp.UpdatedAt)
	}

	// 4. Verify collectTranscriptJobs carries FileInfo stat and uses statSQLiteWithWAL for dbOnly jobs.
	sqliteBin, lookErr := exec.LookPath("sqlite3")
	if lookErr == nil {
		dbConvID := "conv-p3-wal-dbonly"
		convDir := filepath.Join(tempHome, ".gemini", "antigravity", "conversations")
		if err := os.MkdirAll(convDir, 0o755); err != nil {
			t.Fatal(err)
		}
		dbPath := filepath.Join(convDir, dbConvID+".db")
		blobHex := hex.EncodeToString(buildTestGenMetadataBlob("Gemini 4 Carbon (High)", 1200, 300, 100))
		initSQL := "PRAGMA journal_mode=WAL; " +
			"CREATE TABLE gen_metadata (idx integer PRIMARY KEY, data blob, size integer NOT NULL DEFAULT 0); " +
			"INSERT INTO gen_metadata (idx, data, size) VALUES (0, X'" + blobHex + "', 10);"
		if out, err := exec.Command(sqliteBin, dbPath, initSQL).CombinedOutput(); err != nil {
			t.Fatalf("sqlite3 init WAL db: %v (%s)", err, string(out))
		}

		jobs := collectTranscriptJobs()
		foundDBJob := false
		for _, j := range jobs {
			if !j.hasStat {
				t.Fatalf("expected collectTranscriptJobs to carry pre-statted metadata for %s", j.path)
			}
			if j.convID == dbConvID && j.dbOnly {
				foundDBJob = true
			}
		}
		if !foundDBJob {
			t.Fatalf("expected dbOnly job for %s in collectTranscriptJobs", dbConvID)
		}

		respWithDB, err := GetTokenHistory(true)
		if err != nil {
			t.Fatalf("GetTokenHistory(true) with WAL dbOnly: %v", err)
		}
		if want := int64(fileCount*1000 + 1600); respWithDB.Summary.TotalTokens != want {
			t.Fatalf("TotalTokens with WAL dbOnly = %d, want %d", respWithDB.Summary.TotalTokens, want)
		}
	}
}

func buildTestGenMetadataBlob(displayName string, inTok, outTok, cacheTok uint64) []byte {
	// Usage message (field 4 inside ChatModelMeta): input(2), output(3), cacheRead(5)
	var usage []byte
	usage = append(usage, byte((2<<3)|0))
	usage = append(usage, encodeTestVarint(inTok)...)
	usage = append(usage, byte((3<<3)|0))
	usage = append(usage, encodeTestVarint(outTok)...)
	usage = append(usage, byte((5<<3)|0))
	usage = append(usage, encodeTestVarint(cacheTok)...)

	var inner []byte
	inner = append(inner, encodeTestPBBytes(4, usage)...)
	inner = append(inner, encodeTestPBString(21, displayName)...)
	return encodeTestPBBytes(1, inner)
}

func TestPureSQLiteReader_PageCacheContiguousWALAndItemTableProjection(t *testing.T) {
	sqliteBin, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Skip("sqlite3 CLI not available")
	}

	dir := t.TempDir()
	dbPath := filepath.Join(dir, "state.vscdb")

	// Build a WAL-mode state.vscdb with 30 unrelated large overflow rows + target oauthToken row.
	var sb strings.Builder
	sb.WriteString("PRAGMA page_size=4096; PRAGMA journal_mode=WAL; PRAGMA wal_autocheckpoint=0;\n")
	sb.WriteString("CREATE TABLE ItemTable (key TEXT UNIQUE ON CONFLICT REPLACE, value BLOB);\n")
	largeVal := strings.Repeat("Z", 9000) // triggers SQLite overflow pages (>4096B)
	for i := 0; i < 30; i++ {
		fmt.Fprintf(&sb, "INSERT INTO ItemTable (key, value) VALUES ('unrelated.key.%03d', '%s');\n", i, largeVal)
	}
	initCmd := exec.Command(sqliteBin, dbPath)
	initCmd.Stdin = strings.NewReader(sb.String())
	if out, err := initCmd.CombinedOutput(); err != nil {
		t.Fatalf("sqlite3 init ItemTable: %v (%s)", err, string(out))
	}

	// Keep a read lock open OR rely on wal_autocheckpoint=0 + insert target key into WAL.
	jwtPayload := base64.RawURLEncoding.EncodeToString([]byte(`{"email":"p3user@example.com","exp":1893456000}`))
	fakeOAuth := fmt.Sprintf(`{"access":"ya29.phase3_test_token_12345","refresh":"1//phase3_refresh_token_12345","id":"eyJhbGciOiJSUzI1NiJ9.%s.sig_abc123"}`, jwtPayload)
	insertSQL := fmt.Sprintf("PRAGMA wal_autocheckpoint=0; INSERT INTO ItemTable (key, value) VALUES ('antigravityUnifiedStateSync.oauthToken', '%s');", fakeOAuth)
	if out, err := exec.Command(sqliteBin, dbPath, insertSQL).CombinedOutput(); err != nil {
		t.Fatalf("sqlite3 insert oauthToken: %v (%s)", err, string(out))
	}

	// 1. Verify pageCache populates & caches repeated reads cleanly.
	db, err := openPureSQLiteDB(dbPath)
	if err != nil {
		t.Fatalf("openPureSQLiteDB: %v", err)
	}
	p1a, err := db.readPage(1)
	if err != nil || len(p1a) != db.pageSize {
		t.Fatalf("readPage(1) failed: len=%d err=%v", len(p1a), err)
	}
	p1b, err := db.readPage(1)
	if err != nil || &p1a[0] != &p1b[0] {
		t.Fatalf("expected readPage(1) to return cached page slice (zero second pread)")
	}
	db.Close()

	// 2. Verify inline key filter + column projection finds target key without touching unrelated overflow rows.
	val, found, err := readItemTableValuePureGo(dbPath, "antigravityUnifiedStateSync.oauthToken")
	if err != nil || !found {
		t.Fatalf("readItemTableValuePureGo failed: found=%v err=%v", found, err)
	}
	if string(val) != fakeOAuth {
		t.Fatalf("readItemTableValuePureGo value mismatch: got %q want %q", string(val), fakeOAuth)
	}

	// 3. Verify missing key returns found=false, err=nil.
	if _, foundMiss, err := readItemTableValuePureGo(dbPath, "does.not.exist"); err != nil || foundMiss {
		t.Fatalf("expected missing key found=false err=nil, got found=%v err=%v", foundMiss, err)
	}

	// 4. Verify parseJetskiOAuth parses the extracted pure-Go value cleanly.
	tok, err := parseJetskiOAuth(string(val))
	if err != nil || tok.Email != "p3user@example.com" || tok.AccessToken != "ya29.phase3_test_token_12345" {
		t.Fatalf("parseJetskiOAuth mismatch: tok=%+v err=%v", tok, err)
	}
}
