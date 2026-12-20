package cockpit

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/testutil"
)

func TestAuditWave5_ResolveActiveReportPortRejectsUnownedSpoofedSignature(t *testing.T) {
	testutil.TempHome(t)
	InvalidatePortCache()
	t.Cleanup(InvalidatePortCache)

	var hits atomic.Int32
	rogue := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("service: Antigravity\nmetric: Gemini\n"))
	}))
	defer rogue.Close()

	u, err := url.Parse(rogue.URL)
	if err != nil {
		t.Fatal(err)
	}
	roguePort, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}

	origFindPIDs := findCockpitPIDsFn
	origOwner := checkPortOwnerFn
	findCockpitPIDsFn = func() []int { return nil }
	checkPortOwnerFn = func(int, []int) bool { return false }
	t.Cleanup(func() {
		findCockpitPIDsFn = origFindPIDs
		checkPortOwnerFn = origOwner
	})

	if gotPort, err := ResolveActiveReportPort("secret-report-token", roguePort); err == nil || gotPort == roguePort {
		t.Fatalf("ResolveActiveReportPort accepted unowned spoofed signature listener on port %d (err=%v)", gotPort, err)
	}
	if hits.Load() != 0 {
		t.Fatalf("expected unowned configured report port not to be probed, got %d hits", hits.Load())
	}

	// Non-200 HTTP response containing Cockpit keywords must also fail verifyReportPortDetailed.
	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("internal error in service: Cockpit metric:"))
	}))
	defer errSrv.Close()
	eu, _ := url.Parse(errSrv.URL)
	errPort, _ := strconv.Atoi(eu.Port())
	if ok, hasSig := verifyReportPortDetailed(errPort, 500*time.Millisecond); ok || hasSig {
		t.Fatalf("verifyReportPortDetailed accepted HTTP 500 signature: ok=%v hasSig=%v", ok, hasSig)
	}
}

func TestAuditWave5_MacKeychainSingleQuoteRejectsBackslash(t *testing.T) {
	if isMacKeychainSingleQuoteSafe(`abc\def`) {
		t.Fatal("expected isMacKeychainSingleQuoteSafe to reject backslash")
	}
	if isMacKeychainSingleQuoteSafe(`{"token":"foo\"bar"}`) {
		t.Fatal("expected isMacKeychainSingleQuoteSafe to reject JSON-escaped quote with backslash")
	}
	if !isMacKeychainSingleQuoteSafe(`{"token":"plain_value_123"}`) {
		t.Fatal("expected clean printable ASCII without quote/backslash to remain single-quote safe")
	}

	// Secret >= 1900 bytes bypasses security-hex (>3800 byte interactive limit).
	// When it contains a backslash, buildMacKeychainSecurityWriteCommand must fall back to JXA
	// instead of security-raw (because `/usr/bin/security -i` strips `\` inside single quotes).
	longWithBackslash := `{"payload":"` + strings.Repeat("a", 2000) + `\"escaped\""}`
	cmd, mode, ok := buildMacKeychainSecurityWriteCommand("com.test.svc", "acct", longWithBackslash)
	if ok || mode != "jxa" || cmd != "" {
		t.Fatalf("expected JXA fallback for long secret with backslash, got ok=%v mode=%q cmdLen=%d", ok, mode, len(cmd))
	}

	longClean := `{"payload":"` + strings.Repeat("b", 2000) + `"}`
	cmd2, mode2, ok2 := buildMacKeychainSecurityWriteCommand("com.test.svc", "acct", longClean)
	if !ok2 || mode2 != "security-raw" || cmd2 == "" {
		t.Fatalf("expected security-raw for long clean secret, got ok=%v mode=%q", ok2, mode2)
	}
}

func TestAuditWave5_PureSQLiteStaleFileSizeAndWithoutRowIDGuards(t *testing.T) {
	sqliteBin, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Skip("sqlite3 binary not available")
	}

	tmpDir := t.TempDir()

	// 1. Simulate stale db.fileSize after a concurrent WAL checkpoint grows dbPath.
	growDB := filepath.Join(tmpDir, "grow.db")
	initSQL := `
PRAGMA page_size=4096;
CREATE TABLE conversation_summaries (
	conversation_id TEXT PRIMARY KEY,
	title TEXT,
	preview TEXT,
	step_count INTEGER,
	last_modified_time TEXT,
	workspace_uris TEXT,
	status TEXT,
	parent_conversation_id TEXT,
	nesting_depth INTEGER,
	extra_blob BLOB
);
CREATE TABLE conversation_parents (
	conversation_id TEXT PRIMARY KEY,
	parent_id TEXT
);
INSERT INTO conversation_summaries VALUES ('conv-a', 'Alpha', 'hello', 5, '2026-12-20T00:00:00Z', '[]', 'IDLE', '', 0, zeroblob(8192));
INSERT INTO conversation_summaries VALUES ('conv-b', 'Beta', 'world', 9, '2026-12-20T01:00:00Z', '[]', 'IDLE', 'old-parent', 1, zeroblob(8192));
INSERT INTO conversation_parents VALUES ('conv-b', 'conv-a');
`
	cmd := exec.Command(sqliteBin, growDB)
	cmd.Stdin = strings.NewReader(initSQL)
	if out, runErr := cmd.CombinedOutput(); runErr != nil {
		t.Fatalf("sqlite3 init failed: %v (%s)", runErr, string(out))
	}

	db, err := openPureSQLiteDB(growDB)
	if err != nil {
		t.Fatalf("openPureSQLiteDB: %v", err)
	}
	defer db.Close()

	// Artificially shrink cached fileSize to 1 page so reading higher pages triggers the
	// concurrent WAL-checkpoint re-stat recovery path in readPage.
	db.fileSize = int64(db.pageSize)
	if _, err := db.readPage(3); err != nil {
		t.Fatalf("readPage failed to recover from stale fileSize after main DB growth: %v", err)
	}

	// Verify ReadConversationSummariesPureGo projection + parent override.
	rows, err := ReadConversationSummariesPureGo(growDB)
	if err != nil {
		t.Fatalf("ReadConversationSummariesPureGo: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d summary rows, want 2", len(rows))
	}
	byID := make(map[string]PureConversationSummaryRow, len(rows))
	for _, r := range rows {
		byID[r.ConversationID] = r
	}
	if byID["conv-b"].Title != "Beta" || byID["conv-b"].StepCount != 9 || byID["conv-b"].ParentConversationID != "conv-a" || byID["conv-b"].NestingDepth != 1 {
		t.Fatalf("unexpected projected summary row for conv-b: %+v", byID["conv-b"])
	}

	// 2. WITHOUT ROWID tables must return explicit unsupported error instead of mis-parsing B-trees.
	woDB := filepath.Join(tmpDir, "without_rowid.db")
	woSQL := `
CREATE TABLE gen_metadata (idx INTEGER PRIMARY KEY, data BLOB, size INTEGER) WITHOUT ROWID;
INSERT INTO gen_metadata VALUES (1, X'0102', 2);
CREATE TABLE conversation_parents (conversation_id TEXT PRIMARY KEY, parent_id TEXT) WITHOUT ROWID;
INSERT INTO conversation_parents VALUES ('child-1', 'parent-1');
CREATE TABLE conversation_summaries (conversation_id TEXT PRIMARY KEY, title TEXT, parent_conversation_id TEXT) WITHOUT ROWID;
INSERT INTO conversation_summaries VALUES ('child-1', 'Child', 'parent-1');
CREATE TABLE steps (idx INTEGER PRIMARY KEY, step_type INTEGER, step_payload BLOB) WITHOUT ROWID;
INSERT INTO steps VALUES (1, 14, X'2f706c616e');
`
	cmd2 := exec.Command(sqliteBin, woDB)
	cmd2.Stdin = strings.NewReader(woSQL)
	if out, runErr := cmd2.CombinedOutput(); runErr != nil {
		t.Fatalf("sqlite3 without_rowid init failed: %v (%s)", runErr, string(out))
	}

	if _, err := readGenMetadataBlobsPureGo(woDB); err == nil || !strings.Contains(err.Error(), "WITHOUT ROWID") {
		t.Fatalf("readGenMetadataBlobsPureGo expected WITHOUT ROWID error, got: %v", err)
	}
	if _, err := readSummaryParentsPureGo(woDB); err == nil || !strings.Contains(err.Error(), "WITHOUT ROWID") {
		t.Fatalf("readSummaryParentsPureGo expected WITHOUT ROWID error, got: %v", err)
	}
	if _, err := ReadConversationSummariesPureGo(woDB); err == nil || !strings.Contains(err.Error(), "WITHOUT ROWID") {
		t.Fatalf("ReadConversationSummariesPureGo expected WITHOUT ROWID error, got: %v", err)
	}
	if _, err := readUserStepSlashUsagePureGo(woDB); err == nil || !strings.Contains(err.Error(), "WITHOUT ROWID") {
		t.Fatalf("readUserStepSlashUsagePureGo expected WITHOUT ROWID error, got: %v", err)
	}

	// 3. Verify isWithoutRowIDSQL handles no-space DDL and avoids false positives inside column defs.
	for _, ddl := range []string{
		"CREATE TABLE t(k TEXT PRIMARY KEY)WITHOUT ROWID",
		"CREATE TABLE t(k TEXT PRIMARY KEY)STRICT,WITHOUT ROWID;",
		"CREATE TABLE t (k TEXT PRIMARY KEY) WITHOUT\tROWID, STRICT",
	} {
		if !isWithoutRowIDSQL(ddl) {
			t.Fatalf("isWithoutRowIDSQL(%q) = false, want true", ddl)
		}
	}
	for _, ddl := range []string{
		"CREATE TABLE t(k TEXT PRIMARY KEY, note TEXT DEFAULT 'WITHOUT ROWID')",
		"CREATE TABLE t(k TEXT PRIMARY KEY) STRICT;",
	} {
		if isWithoutRowIDSQL(ddl) {
			t.Fatalf("isWithoutRowIDSQL(%q) = true, want false", ddl)
		}
	}
}

func TestAuditWave5_PoolUsageOverflowSortsChronologicallyBeforeTrimming(t *testing.T) {
	testutil.TempHome(t)
	ResetQuotaEstimateCaches()
	t.Cleanup(ResetQuotaEstimateCaches)

	now := time.Now()
	recentTS := now.Add(-5 * time.Minute)
	olderBase := now.Add(-48 * time.Hour)

	// Record a recent live event FIRST, then backfill > poolUsageMaxEvents older events
	// (simulating parallel transcript parsing appending historical events after live events).
	RecordPoolUsageEvent(recentTS, "Gemini 4 Neon (High)", 1000, 0, 500, "recent-live-rid")
	for i := 0; i < poolUsageMaxEvents+50; i++ {
		RecordPoolUsageEvent(olderBase.Add(time.Duration(i)*time.Second), "Gemini 4 Neon (High)", 100, 0, 50, "hist-"+strconv.Itoa(i))
	}

	events, _ := snapshotPoolUsageEvents()
	foundRecent := false
	for _, ev := range events {
		if ev.ResponseID == "recent-live-rid" {
			foundRecent = true
			break
		}
	}
	if !foundRecent {
		t.Fatalf("recent live event was evicted by out-of-order historical backfill trim (retained=%d)", len(events))
	}

	// Verify its ResponseID is still deduplicated in poolUsageSeenRIDs.
	beforeLen := len(events)
	RecordPoolUsageEvent(recentTS, "Gemini 4 Neon (High)", 1000, 0, 500, "recent-live-rid")
	afterEvents, _ := snapshotPoolUsageEvents()
	if len(afterEvents) != beforeLen {
		t.Fatalf("recent-live-rid was double-counted after overflow trim: before=%d after=%d", beforeLen, len(afterEvents))
	}
}

func TestAuditWave5_LoadOAuthFromVscdbReturnsIsolatedClones(t *testing.T) {
	testutil.TempHome(t)
	invalidateVscdbOAuthCache()
	t.Cleanup(invalidateVscdbOAuthCache)

	paths := antigravityStateDBPaths()
	if len(paths) == 0 {
		t.Fatal("antigravityStateDBPaths returned empty")
	}
	dbPath := paths[0]
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dbPath, []byte("placeholder-state-vscdb"), 0o600); err != nil {
		t.Fatal(err)
	}
	fileSize, modNano, ok := statSQLiteWithWAL(dbPath)
	if !ok {
		t.Fatal("statSQLiteWithWAL failed on test fixture")
	}

	gcpFlag := true
	jwtPayload := base64.RawURLEncoding.EncodeToString([]byte(`{"email":"orig@example.com","exp":2000000000}`))
	cachedOAuthMu.Lock()
	cachedOAuthPath = dbPath
	cachedOAuthSize = fileSize
	cachedOAuthModNano = modNano
	cachedOAuthToken = &parsedOAuth{
		AccessToken:  "ya29.clone_test",
		RefreshToken: "1//clone_refresh",
		IDToken:      "eyJhbGciOiJSUzI1NiJ9." + jwtPayload + ".sig",
		Email:        "orig@example.com",
		IsGCPToS:     &gcpFlag,
	}
	cachedOAuthMu.Unlock()

	first, err := loadOAuthFromVscdb()
	if err != nil {
		t.Fatalf("first loadOAuthFromVscdb: %v", err)
	}
	first.Email = "mutated@example.com"
	*first.IsGCPToS = false

	second, err := loadOAuthFromVscdb()
	if err != nil {
		t.Fatalf("second loadOAuthFromVscdb: %v", err)
	}
	if second.Email != "orig@example.com" {
		t.Fatalf("cached parsedOAuth Email was mutated in place: got %q, want %q", second.Email, "orig@example.com")
	}
	if second.IsGCPToS == nil || !*second.IsGCPToS {
		t.Fatalf("cached parsedOAuth IsGCPToS pointer was mutated in place: got %v", second.IsGCPToS)
	}
}
