package cockpit

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/securefile"
	"antigravity-mobile/internal/testutil"
)

// --- #6 (P0): SQLite stdin piping, sqliteQuote CR/LF stripping, retained sqlite3 error ---

func TestSQLiteQuote_StripsNewlinesAndCarriageReturns(t *testing.T) {
	got := sqliteQuote("val\n.shell id\r\n'ok'\x00")
	want := "'val.shell id''ok'''"
	if got != want {
		t.Fatalf("sqliteQuote = %q, want %q", got, want)
	}
	if strings.ContainsAny(got, "\r\n\x00") {
		t.Fatalf("sqliteQuote output still contains control characters: %q", got)
	}
}

func TestExecSQLite_PipesViaStdinNotArgvAndRetainsSQLiteError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell stub test")
	}

	t.Run("sql_and_secret_piped_via_stdin_not_argv", func(t *testing.T) {
		catBin, err := exec.LookPath("cat")
		if err != nil {
			t.Skip("cat not available")
		}
		tmp := t.TempDir()
		binDir := filepath.Join(tmp, "bin")
		if err := os.MkdirAll(binDir, 0o755); err != nil {
			t.Fatal(err)
		}
		argvFile := filepath.Join(tmp, "argv.txt")
		stdinFile := filepath.Join(tmp, "stdin.txt")
		fakeSQLite := filepath.Join(binDir, "sqlite3")
		script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + argvFile + "\n" + catBin + " > " + stdinFile + "\nexit 0\n"
		if err := os.WriteFile(fakeSQLite, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", binDir)

		dbPath := filepath.Join(tmp, "state.vscdb")
		bigSecret := "ya29.SECRET_TOKEN_" + strings.Repeat("A", 40_000)
		sqlStmt := "INSERT OR REPLACE INTO ItemTable (key, value) VALUES ('k', " + sqliteQuote(bigSecret) + ");"
		if err := execSQLite(dbPath, sqlStmt); err != nil {
			t.Fatalf("execSQLite failed: %v", err)
		}

		argvBytes, err := os.ReadFile(argvFile)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(argvBytes), "SECRET_TOKEN_") || strings.Contains(string(argvBytes), "INSERT OR REPLACE") {
			t.Fatalf("execSQLite leaked SQL/token into process argv:\n%s", string(argvBytes))
		}
		stdinBytes, err := os.ReadFile(stdinFile)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(stdinBytes), bigSecret) {
			t.Fatalf("expected large token SQL on stdin, got len=%d", len(stdinBytes))
		}
	})

	t.Run("retains_sqlite3_error_when_python_absent", func(t *testing.T) {
		tmp := t.TempDir()
		binDir := filepath.Join(tmp, "bin")
		if err := os.MkdirAll(binDir, 0o755); err != nil {
			t.Fatal(err)
		}
		fakeSQLite := filepath.Join(binDir, "sqlite3")
		script := "#!/bin/sh\necho 'Error: simulated sqlite3 lock error' >&2\nexit 1\n"
		if err := os.WriteFile(fakeSQLite, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		// Only our failing sqlite3 is in PATH; no python3/python available.
		t.Setenv("PATH", binDir)

		dbPath := filepath.Join(tmp, "state.vscdb")
		if err := execSQLite(dbPath, "SELECT 1;"); err == nil || !strings.Contains(err.Error(), "simulated sqlite3 lock error") {
			t.Fatalf("execSQLite error = %v, want retained sqlite3 error", err)
		}
		if _, err := querySQLite(dbPath, "SELECT 1;"); err == nil || !strings.Contains(err.Error(), "simulated sqlite3 lock error") {
			t.Fatalf("querySQLite error = %v, want retained sqlite3 error", err)
		}
	})

	t.Run("real_sqlite3_executes_large_stdin_payload", func(t *testing.T) {
		if _, err := exec.LookPath("sqlite3"); err != nil {
			t.Skip("sqlite3 not available")
		}
		tmp := t.TempDir()
		dbPath := filepath.Join(tmp, "state.vscdb")
		largeVal := strings.Repeat("Z", 40_000)
		sqlStmt := "CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT);\n" +
			"BEGIN TRANSACTION;\n" +
			"INSERT OR REPLACE INTO ItemTable (key, value) VALUES ('big', " + sqliteQuote(largeVal) + ");\n" +
			"COMMIT;\n"
		if err := execSQLite(dbPath, sqlStmt); err != nil {
			t.Fatalf("execSQLite large payload failed: %v", err)
		}
		got, err := querySQLite(dbPath, "SELECT length(value) FROM ItemTable WHERE key = 'big';")
		if err != nil {
			t.Fatalf("querySQLite failed: %v", err)
		}
		if got != "40000" {
			t.Fatalf("stored length = %q, want 40000", got)
		}
	})
}

// --- #7 (P0): No data race or in-place mutation on shared *AccountQuota ---

func TestBuildQuotaResponseAndApplyEstimates_NoSharedAccountQuotaRace(t *testing.T) {
	home := testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", filepath.Join(home, ".multigravity"))
	t.Setenv("COCKPIT_DATA_DIR", filepath.Join(home, ".antigravity_cockpit"))
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", "")
	ResetQuotaEstimateCaches()
	t.Cleanup(ResetQuotaEstimateCaches)

	now := time.Now().UTC().Truncate(time.Second)
	resetAt := now.Add(3 * time.Hour).Format(time.RFC3339)
	RecordPoolUsageEvent(now.Add(-15*time.Minute), "Gemini 4 Neon", 250_000, 0, 0, "race-ev-1")

	origMetric := &QuotaMetric{
		RemainingFraction: 0.75,
		RemainingPercent:  75.0,
		ResetTime:         resetAt,
	}
	sharedAcc := &AccountQuota{
		ID:               "acc-shared",
		Email:            "shared@example.com",
		IsCurrent:        true,
		SubscriptionTier: "PRO",
		Gemini5h:         origMetric,
	}

	// 1. Concurrent ApplyQuotaTokenEstimatesReadOnly sharing the same *AccountQuota pointer
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp := &CockpitQuotaResponse{
				CurrentAccount: sharedAcc,
				Accounts:       []AccountQuota{*sharedAcc},
			}
			ApplyQuotaTokenEstimatesReadOnly(resp, now)
			if resp.CurrentAccount == sharedAcc {
				t.Errorf("ApplyQuotaTokenEstimatesReadOnly did not clone CurrentAccount")
			}
			if resp.CurrentAccount.Gemini5h.EstCycleUsedTokens != 250_000 {
				t.Errorf("EstCycleUsedTokens = %d, want 250000", resp.CurrentAccount.Gemini5h.EstCycleUsedTokens)
			}
		}()
	}
	wg.Wait()

	// Original sharedAcc must not have been mutated in place.
	if sharedAcc.Gemini5h != origMetric || sharedAcc.Gemini5h.EstCycleUsedTokens != 0 {
		t.Fatalf("sharedAcc was mutated in place: %+v", sharedAcc.Gemini5h)
	}

	// 2. BuildQuotaResponse on !installed path must not mutate caller's live *AccountQuota.
	liveAcc := &AccountQuota{
		ID:               "live-1",
		Email:            "live@example.com",
		IsCurrent:        true,
		SubscriptionTier: "PRO",
		Gemini5h: &QuotaMetric{
			RemainingFraction: 0.80,
			RemainingPercent:  80.0,
			ResetTime:         resetAt,
		},
	}
	origLiveMetricPtr := liveAcc.Gemini5h
	res, err := BuildQuotaResponse(liveAcc, "live@example.com")
	if err != nil {
		t.Fatalf("BuildQuotaResponse failed: %v", err)
	}
	if res.CurrentAccount == liveAcc {
		t.Fatalf("BuildQuotaResponse (!installed) returned caller's live pointer directly")
	}
	if liveAcc.Gemini5h != origLiveMetricPtr || liveAcc.Gemini5h.EstCycleUsedTokens != 0 {
		t.Fatalf("BuildQuotaResponse (!installed) mutated caller's live AccountQuota in place: %+v", liveAcc.Gemini5h)
	}
	if res.CurrentAccount.Gemini5h.EstCycleUsedTokens != 250_000 {
		t.Fatalf("res.CurrentAccount.Gemini5h.EstCycleUsedTokens = %d, want 250000", res.CurrentAccount.Gemini5h.EstCycleUsedTokens)
	}
}

// --- #30 (P1): Signed integer overflow rejection in SQLite reader & protobuf parser ---

func TestSQLiteReader_SignedOverflowRejected(t *testing.T) {
	// 9-byte SQLite varint encoding math.MaxUint64 (all 9 bytes 0xff).
	// Previously int((st-12)/2) produced math.MaxInt64-6, causing valPos+n to wrap negative.
	maxVarint := []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}

	// Record header: hdrSize = 1 (hdrSize byte) + 9 (st0) + 1 (st1=8) = 11 bytes, followed by 4 dummy payload bytes.
	payload := make([]byte, 0, 15)
	payload = append(payload, 11)
	payload = append(payload, maxVarint...)
	payload = append(payload, 8)
	payload = append(payload, 'a', 'b', 'c', 'd')

	// Skipped column path (needed[0]=false, needed[1]=true)
	if _, err := decodeSQLiteRecordProjected(payload, []bool{false, true}); err == nil {
		t.Fatalf("expected error for huge skipped serial type, got nil")
	}

	// Decoded blob/text path (needed=nil)
	if _, err := decodeSQLiteRecordProjected(payload, nil); err == nil {
		t.Fatalf("expected error for huge decoded serial type, got nil")
	}

	// Inline first-column matcher path
	if matched, decided := matchSQLiteInlineFirstCol(payload, "abc"); matched || decided {
		t.Fatalf("matchSQLiteInlineFirstCol with overflow serial type = (%v, %v), want (false, false)", matched, decided)
	}

	// On 32-bit platforms sqliteSerialTypeSize must reject sizes > math.MaxInt; on all platforms result >= 0.
	if n, ok := sqliteSerialTypeSize(math.MaxUint64); ok && n < 0 {
		t.Fatalf("sqliteSerialTypeSize(MaxUint64) returned negative size %d", n)
	}
}

func TestProtobuf_SignedOverflowRejected(t *testing.T) {
	// Field 1, wireType 2 (tag 0x0a), length = math.MaxUint64 (varint 9x 0xff, 0x01)
	hugeLenVarint := encodeVarint(math.MaxUint64)
	msg := append([]byte{0x0a}, hugeLenVarint...)
	msg = append(msg, []byte("trailing")...)

	if _, err := skipField(msg, 1, 2); err == nil {
		t.Fatalf("skipField expected error for MaxUint64 length, got nil")
	}
	if _, err := RemoveUnifiedTopicEntry(msg, "oauthTokenInfoSentinelKey"); err == nil {
		t.Fatalf("RemoveUnifiedTopicEntry expected error for MaxUint64 length, got nil")
	}
	if got := unifiedTopicEntryKey(msg); got != "" {
		t.Fatalf("unifiedTopicEntryKey = %q, want empty string for MaxUint64 length", got)
	}

	// Also test MaxInt64 length (which wraps valPos+int(length) negative when contentOffset >= 1).
	maxIntMsg := append([]byte{0x0a}, encodeVarint(uint64(math.MaxInt64))...)
	maxIntMsg = append(maxIntMsg, []byte("abc")...)
	if _, err := skipField(maxIntMsg, 1, 2); err == nil {
		t.Fatalf("skipField expected error for MaxInt64 length, got nil")
	}
	if got := unifiedTopicEntryKey(maxIntMsg); got != "" {
		t.Fatalf("unifiedTopicEntryKey = %q, want empty string for MaxInt64 length", got)
	}
}

// --- #31 (P1): Windows netstat exact PID matching ---

func TestParseWindowsNetstatListeningPortsForPID(t *testing.T) {
	sample := strings.Join([]string{
		"Active Connections",
		"",
		"  Proto  Local Address          Foreign Address        State           PID",
		"  TCP    127.0.0.1:18081        0.0.0.0:0              LISTENING       123",
		"  TCP    0.0.0.0:18081          0.0.0.0:0              LISTENING       123",
		"  TCP    [::1]:19528            [::]:0                 LISTENING       123",
		"  TCP    127.0.0.1:18082        0.0.0.0:0              LISTENING       1234",
		"  TCP    127.0.0.1:18083        0.0.0.0:0              LISTENING       9123",
		"  TCP    127.0.0.1:123          0.0.0.0:0              LISTENING       9999",
		"  TCP    127.0.0.1:50000        127.0.0.1:18081        ESTABLISHED     123",
		"  UDP    0.0.0.0:5353           *:*                                    123",
	}, "\r\n")

	got := parseWindowsNetstatListeningPortsForPID(sample, 123)
	want := []int{18081, 19528}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseWindowsNetstatListeningPortsForPID(123) = %v, want %v", got, want)
	}
	if got0 := parseWindowsNetstatListeningPortsForPID(sample, 0); got0 != nil {
		t.Fatalf("expected nil for pid 0, got %v", got0)
	}
}

// --- #32 (P1): Out-of-order ledger write gate preserves newer archived snapshot ---

func TestPersistTokenLedgerBytes_RejectsOutOfOrderStaleWrite(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "token_history_ledger.json")

	staleData := []byte(`{"version":5,"sessions":{"desktop:old":{"source":"desktop"}}}`)
	newerData := []byte(`{"version":5,"sessions":{"desktop:old":{"source":"desktop"},"desktop:archived":{"source":"desktop"}}}`)

	// Reserve monotonic sequence numbers (seq1 < seq2).
	historyMu.Lock()
	ledgerSeq++
	seq1 := ledgerSeq
	ledgerSeq++
	seq2 := ledgerSeq
	historyMu.Unlock()

	// Newer archive write finishes first.
	if err := persistTokenLedgerBytes(path, newerData, seq2); err != nil {
		t.Fatalf("persist seq2 failed: %v", err)
	}
	// Stale GetTokenHistory write arrives late and must be ignored.
	if err := persistTokenLedgerBytes(path, staleData, seq1); err != nil {
		t.Fatalf("persist seq1 failed: %v", err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(newerData) {
		t.Fatalf("stale write clobbered newer archive:\ngot:  %s\nwant: %s", string(got), string(newerData))
	}
}

// --- #33 (P1): writeFileAtomic0600 & enforceSQLiteDBPermissions via securefile ---

func TestWriteFileAtomic0600_RefusesSymlinkAndEnforcesPrivateMode(t *testing.T) {
	tmp := t.TempDir()

	regular := filepath.Join(tmp, "nested", "secret.json")
	if err := writeFileAtomic0600(regular, []byte(`{"ok":true}`)); err != nil {
		t.Fatalf("writeFileAtomic0600 regular failed: %v", err)
	}
	securefile.AssertPrivateFile(t, regular)

	if runtime.GOOS != "windows" {
		victim := filepath.Join(tmp, "victim.txt")
		if err := os.WriteFile(victim, []byte("original"), 0o644); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(tmp, "link.json")
		if err := os.Symlink(victim, link); err != nil {
			t.Fatal(err)
		}
		if err := writeFileAtomic0600(link, []byte("clobber")); err == nil {
			t.Fatalf("expected writeFileAtomic0600 to refuse symlink target")
		}
		got, err := os.ReadFile(victim)
		if err != nil || string(got) != "original" {
			t.Fatalf("symlink victim was modified: got=%q err=%v", string(got), err)
		}
	}
}

func TestEnforceSQLiteDBPermissions_RestrictsAndRefusesSymlink(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "state.vscdb")
	walPath := dbPath + "-wal"
	if err := os.WriteFile(dbPath, []byte("db"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(walPath, []byte("wal"), 0o644); err != nil {
		t.Fatal(err)
	}

	var victim string
	if runtime.GOOS != "windows" {
		victim = filepath.Join(tmp, "shm-target")
		if err := os.WriteFile(victim, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(victim, dbPath+"-shm"); err != nil {
			t.Fatal(err)
		}
	}

	enforceSQLiteDBPermissions(dbPath)
	securefile.AssertPrivateFile(t, dbPath)
	securefile.AssertPrivateFile(t, walPath)

	if victim != "" {
		fi, err := os.Stat(victim)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o644 {
			t.Fatalf("symlink target permission was unexpectedly changed to %o", fi.Mode().Perm())
		}
	}
}

// --- #34 (P1): EvaluateAutoSwitch error cooldown, panic recovery, concurrent disable ---

func TestEvaluateAutoSwitch_ErrorCooldownPanicRecoveryAndConcurrentDisable(t *testing.T) {
	makeResp := func(curPct, backupPct float64) *CockpitQuotaResponse {
		cur := AccountQuota{
			ID: "a1", Email: "a@example.com", IsCurrent: true, SubscriptionTier: "PRO",
			Gemini5h: &QuotaMetric{RemainingPercent: curPct, RemainingFraction: curPct / 100.0},
		}
		b1 := AccountQuota{
			ID: "b1", Email: "b@example.com", SubscriptionTier: "PRO",
			Gemini5h: &QuotaMetric{RemainingPercent: backupPct, RemainingFraction: backupPct / 100.0},
		}
		return &CockpitQuotaResponse{
			CockpitInstalled: true,
			CurrentAccount:   &cur,
			Accounts:         []AccountQuota{cur, b1},
		}
	}

	setup := func(t *testing.T) {
		t.Helper()
		home := testutil.TempHome(t)
		t.Setenv("MULTIGRAVITY_DATA_DIR", filepath.Join(home, ".multigravity"))
		t.Setenv("COCKPIT_DATA_DIR", filepath.Join(home, ".antigravity_cockpit"))
		ResetAutoSwitchForTest()
		t.Cleanup(ResetAutoSwitchForTest)

		enabled := true
		bucket := AutoSwitchBucketGemini5h
		thresh := 15.0
		debounce := 0
		cooldown := 120
		if _, err := UpdateAutoSwitchConfig(AutoSwitchConfigPatch{
			Enabled:          &enabled,
			TargetBucket:     &bucket,
			ThresholdPercent: &thresh,
			DebounceSec:      &debounce,
			CooldownSec:      &cooldown,
		}); err != nil {
			t.Fatalf("UpdateAutoSwitchConfig: %v", err)
		}
	}

	t.Run("error_enforces_cooldown_before_retry", func(t *testing.T) {
		setup(t)
		now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
		var calls int32
		rt := AutoSwitchRuntime{
			Now: func() time.Time { return now },
			SwitchAccount: func(id string) error {
				atomic.AddInt32(&calls, 1)
				return errors.New("ide refused to quit")
			},
		}

		st := EvaluateAutoSwitch(makeResp(5, 90), "a@example.com", rt)
		if st.State != "error" || atomic.LoadInt32(&calls) != 1 {
			t.Fatalf("first attempt: state=%+v calls=%d", st, calls)
		}

		// Immediate retry within CooldownSec must not call SwitchAccount again.
		now = now.Add(30 * time.Second)
		st = EvaluateAutoSwitch(makeResp(5, 90), "a@example.com", rt)
		if st.State != "cooldown" || st.Reason != "error_cooldown_active" || atomic.LoadInt32(&calls) != 1 {
			t.Fatalf("during error cooldown: state=%+v calls=%d", st, calls)
		}

		// Past CooldownSec, retry is permitted.
		now = now.Add(100 * time.Second)
		st = EvaluateAutoSwitch(makeResp(5, 90), "a@example.com", rt)
		if st.State != "error" || atomic.LoadInt32(&calls) != 2 {
			t.Fatalf("after error cooldown: state=%+v calls=%d", st, calls)
		}
	})

	t.Run("panic_does_not_wedge_switching_flag", func(t *testing.T) {
		setup(t)
		now := time.Date(2026, 12, 9, 11, 0, 0, 0, time.UTC)
		panicked := false
		func() {
			defer func() {
				if recover() != nil {
					panicked = true
				}
			}()
			EvaluateAutoSwitch(makeResp(5, 90), "a@example.com", AutoSwitchRuntime{
				Now: func() time.Time { return now },
				SwitchAccount: func(id string) error {
					panic("boom")
				},
			})
		}()
		if !panicked {
			t.Fatalf("expected panic to propagate")
		}

		defaultAutoSwitch.mu.Lock()
		wedged := defaultAutoSwitch.switching
		defaultAutoSwitch.mu.Unlock()
		if wedged {
			t.Fatalf("defaultAutoSwitch.switching remained wedged true after panic")
		}

		// After cooldown expires, subsequent evaluation must succeed cleanly.
		now = now.Add(180 * time.Second)
		switched := ""
		st := EvaluateAutoSwitch(makeResp(5, 90), "a@example.com", AutoSwitchRuntime{
			Now: func() time.Time { return now },
			SwitchAccount: func(id string) error {
				switched = id
				return nil
			},
		})
		if st.State != "switched" || switched != "b1" {
			t.Fatalf("expected recovery after panic, got state=%+v switched=%q", st, switched)
		}
	})

	t.Run("concurrent_disable_preserved_after_switch", func(t *testing.T) {
		setup(t)
		now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
		st := EvaluateAutoSwitch(makeResp(5, 90), "a@example.com", AutoSwitchRuntime{
			Now: func() time.Time { return now },
			SwitchAccount: func(id string) error {
				disabled := false
				_, err := UpdateAutoSwitchConfig(AutoSwitchConfigPatch{Enabled: &disabled})
				return err
			},
		})
		if st.State != "disabled" {
			t.Fatalf("concurrent disable was clobbered: got state=%q, want disabled", st.State)
		}
		if cur := GetAutoSwitchResponse().Status.State; cur != "disabled" {
			t.Fatalf("stored auto-switch state = %q, want disabled", cur)
		}
	})
}

// --- #36 (P2): Calibration guard, pool flush channel race, UnixMilli, jetski fallback, ledger sanitize, slash regex, sysproxy, launcher ---

func TestApplyQuotaTokenEstimatesReadOnly_PreservesPendingWeeklyReset(t *testing.T) {
	home := testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", filepath.Join(home, ".multigravity"))
	t.Setenv("COCKPIT_DATA_DIR", filepath.Join(home, ".antigravity_cockpit"))
	ResetQuotaEstimateCaches()
	t.Cleanup(ResetQuotaEstimateCaches)

	baseNow := time.Date(2026, 12, 2, 3, 25, 0, 0, time.UTC)
	realReset := time.Date(2026, 12, 8, 6, 5, 12, 0, time.UTC)
	fakeReset := time.Date(2026, 12, 8, 19, 30, 0, 0, time.UTC)

	makeResp := func(frac float64, reset time.Time, fallback bool) *CockpitQuotaResponse {
		acc := AccountQuota{
			ID: "acc-1", Email: "u@example.com", SubscriptionTier: "ULTRA", IsCurrent: true,
			GeminiWeekly: &QuotaMetric{
				RemainingFraction: frac,
				RemainingPercent:  frac * 100,
				ResetTime:         reset.Format(time.RFC3339),
				IsCachedFallback:  fallback,
			},
		}
		return &CockpitQuotaResponse{CurrentAccount: &acc, Accounts: []AccountQuota{acc}}
	}

	ApplyQuotaTokenEstimates(makeResp(0.75, realReset, false), baseNow)
	// First observation of early forward shift registers a pending confirmation timer.
	ApplyQuotaTokenEstimates(makeResp(1.00, fakeReset, false), baseNow.Add(1*time.Minute))

	// A read-only poll or cached-fallback poll must NOT delete quotaCalPendingResets.
	ApplyQuotaTokenEstimatesReadOnly(makeResp(0.75, realReset, false), baseNow.Add(2*time.Minute))
	ApplyQuotaTokenEstimates(makeResp(0.75, realReset, true), baseNow.Add(3*time.Minute))

	quotaCalMu.Lock()
	_, stillPending := quotaCalPendingResets["u@example.com|gemini_weekly"]
	quotaCalMu.Unlock()
	if !stillPending {
		t.Fatalf("expected quotaCalPendingResets to be preserved across read-only / cached-fallback calls")
	}
}

func TestRecordPoolUsageEvent_ConcurrentFlushAndResetNoRace(t *testing.T) {
	home := testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", filepath.Join(home, ".multigravity"))
	ResetQuotaEstimateCaches()
	t.Cleanup(ResetQuotaEstimateCaches)

	now := time.Now()
	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 40; i++ {
				RecordPoolUsageEvent(now, "Gemini 4 Neon", 1000, 0, 0, "")
				if i%10 == 0 {
					FlushQuotaEstimateCaches()
				}
			}
		}(g)
	}
	for i := 0; i < 8; i++ {
		ResetQuotaEstimateCaches()
		time.Sleep(time.Millisecond)
	}
	wg.Wait()
	FlushQuotaEstimateCaches()
}

func TestGetQuotas_EmptyAccountsUpdatedAtMillis(t *testing.T) {
	home := testutil.TempHome(t)
	t.Setenv("COCKPIT_DATA_DIR", filepath.Join(home, ".antigravity_cockpit"))
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", "")
	InvalidateQuotaCache()
	t.Cleanup(InvalidateQuotaCache)

	resp, err := GetQuotas()
	if err != nil {
		t.Fatalf("GetQuotas empty: %v", err)
	}
	if resp.UpdatedAt < 1_000_000_000_000 {
		t.Fatalf("empty GetQuotas UpdatedAt = %d, want Unix milliseconds (>= 1e12)", resp.UpdatedAt)
	}
}

func TestLoadOAuthFromVscdb_SQLiteErrorFallsBackToPython(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell stub test")
	}
	home := testutil.TempHome(t)
	t.Setenv("APPDATA", "")
	invalidateVscdbOAuthCache()
	t.Cleanup(invalidateVscdbOAuthCache)

	paths := antigravityStateDBPaths()
	if len(paths) == 0 {
		t.Fatal("expected at least one state.vscdb path")
	}
	dbPath := paths[0]
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		t.Fatal(err)
	}
	// Non-SQLite bytes force pure-Go reader error so CLI fallback is exercised.
	if err := os.WriteFile(dbPath, []byte("not-a-valid-sqlite-header"), 0o600); err != nil {
		t.Fatal(err)
	}

	binDir := filepath.Join(home, "fakebin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Fake sqlite3 prints an error message on stderr AND exits 1 (non-empty combined output).
	if err := os.WriteFile(filepath.Join(binDir, "sqlite3"), []byte("#!/bin/sh\necho 'Error: database is locked' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Fake python3 returns a valid OAuth blob containing ya29 access token + JWT id_token.
	jwtPayload := base64.RawURLEncoding.EncodeToString([]byte(`{"email":"fallback@example.com","exp":2000000000}`))
	jwtTok := "eyJhbGciOiJSUzI1NiJ9." + jwtPayload + ".signature123"
	fakeBlob := "ya29.fallback_access_token_123 1//fallback_refresh " + jwtTok
	pyStub := "#!/bin/sh\nprintf '%s' '" + fakeBlob + "'\n"
	if err := os.WriteFile(filepath.Join(binDir, "python3"), []byte(pyStub), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir)

	tok, err := loadOAuthFromVscdb()
	if err != nil {
		t.Fatalf("loadOAuthFromVscdb failed to fall back to python after sqlite3 error: %v", err)
	}
	if tok.Email != "fallback@example.com" || tok.AccessToken != "ya29.fallback_access_token_123" {
		t.Fatalf("unexpected parsed fallback token: %+v", tok)
	}
}

func TestSanitizeLedgerDefaultEntries_MergesModelDetailsAndRecomputesCost(t *testing.T) {
	testutil.TempHome(t)
	dbConvID := "sanitize-merge-conv"
	resolved := "Gemini 4 Carbon (High)"
	ledger := &tokenHistoryLedger{
		Version: currentTokenHistoryLedgerVersion,
		Sessions: map[string]ledgerSession{
			"desktop:" + dbConvID: {
				Source: "desktop",
				Days: map[string]DailyTokenRecord{
					"2026-11-15": {
						Date:    "2026-11-15",
						Total:   1500,
						Input:   1000,
						Output:  500,
						Steps:   3,
						CostUSD: 0.0001,
						Models:  map[string]int64{"default": 1000, resolved: 500},
						ModelDetails: map[string]*ModelTokenBreakdown{
							"default": {
								Model:   "default",
								Total:   1000,
								Input:   700,
								Output:  300,
								Steps:   2,
								CostUSD: 0.00005,
							},
							resolved: {
								Model:   resolved,
								Total:   500,
								Input:   300,
								Output:  200,
								Steps:   1,
								CostUSD: 0.00005,
							},
						},
					},
				},
			},
		},
	}

	cache := newTokenHistoryScanCache(false)
	cache.genMetaBySession["desktop:"+dbConvID] = []genMetadataModelEntry{{modelName: resolved}}
	if !sanitizeLedgerDefaultEntries(ledger, cache) {
		t.Fatalf("expected sanitizeLedgerDefaultEntries to report changed=true")
	}

	day := ledger.Sessions["desktop:"+dbConvID].Days["2026-11-15"]
	if _, hasDefault := day.Models["default"]; hasDefault {
		t.Fatalf("expected default removed from day.Models: %+v", day.Models)
	}
	if _, hasDefault := day.ModelDetails["default"]; hasDefault {
		t.Fatalf("expected default removed from day.ModelDetails: %+v", day.ModelDetails)
	}
	md := day.ModelDetails[resolved]
	if md == nil {
		t.Fatalf("expected merged ModelDetails[%q], got nil", resolved)
	}
	if md.Total != 1500 || md.Input != 1000 || md.Output != 500 || md.Steps != 3 {
		t.Fatalf("merged ModelDetails mismatch: %+v", md)
	}
	wantCost := CalculateCostUSD(resolved, 1000, 0, 500)
	if math.Abs(md.CostUSD-wantCost) > 1e-9 || math.Abs(day.CostUSD-wantCost) > 1e-9 {
		t.Fatalf("recomputed cost mismatch: md.CostUSD=%f day.CostUSD=%f want=%f", md.CostUSD, day.CostUSD, wantCost)
	}
}

func TestSkillDefPathRe_MatchesPosixAndWindowsPaths(t *testing.T) {
	cases := []struct {
		path string
		want string
	}{
		{"/Users/alice/.gemini/config/skills/mgy-growth-ops/SKILL.md", "mgy-growth-ops"},
		{`C:\Users\alice\.gemini\config\skills\native_swarm\SKILL.md`, "native_swarm"},
	}
	for _, tc := range cases {
		m := skillDefPathRe.FindStringSubmatch(tc.path)
		if len(m) < 2 || m[1] != tc.want {
			t.Fatalf("skillDefPathRe(%q) = %v, want match %q", tc.path, m, tc.want)
		}
	}
}

func TestIsProxyPortListening_ActiveLoopbackListener(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if !IsProxyPortListening(port, 300*time.Millisecond) {
		_ = ln.Close()
		t.Fatalf("expected IsProxyPortListening(%d) = true while listener is open", port)
	}
	_ = ln.Close()
	if IsProxyPortListening(port, 100*time.Millisecond) {
		t.Fatalf("expected IsProxyPortListening(%d) = false after close", port)
	}
}

func TestCockpitExternalPIDs_ExcludesSelfPID(t *testing.T) {
	origFind := cockpitFindPIDsFn
	defer func() { cockpitFindPIDsFn = origFind }()

	cockpitFindPIDsFn = func() []int {
		return []int{0, -1, os.Getpid(), 42424}
	}
	got := cockpitExternalPIDs()
	want := []int{42424}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cockpitExternalPIDs() = %v, want %v", got, want)
	}
}

// Keep json import used if needed for future checks; verify pool usage file persists cleanly.
func TestFlushQuotaEstimateCaches_WritesValidJSON(t *testing.T) {
	home := testutil.TempHome(t)
	dataDir := filepath.Join(home, ".multigravity")
	t.Setenv("MULTIGRAVITY_DATA_DIR", dataDir)
	ResetQuotaEstimateCaches()
	t.Cleanup(ResetQuotaEstimateCaches)

	RecordPoolUsageEvent(time.Now(), "Gemini 4 Neon", 1234, 0, 0, "flush-json-1")
	FlushQuotaEstimateCaches()

	raw, err := os.ReadFile(filepath.Join(dataDir, poolUsageEventsFilename))
	if err != nil {
		t.Fatalf("expected flushed pool usage file: %v", err)
	}
	var st poolUsageDiskState
	if err := json.Unmarshal(raw, &st); err != nil || len(st.Events) != 1 {
		t.Fatalf("invalid flushed pool usage JSON: err=%v state=%+v", err, st)
	}
	_ = config.GetDataDir()
}
