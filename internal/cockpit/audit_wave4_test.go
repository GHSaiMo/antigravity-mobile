package cockpit

import (
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/gorilla/websocket"
)

func TestAuditWave4_GetCockpitServerInfoRejectsUnownedPortAndCacheHit(t *testing.T) {
	InvalidatePortCache()
	t.Cleanup(InvalidatePortCache)

	tmpDir := t.TempDir()
	cockpitDir := filepath.Join(tmpDir, ".antigravity_cockpit")
	if err := os.MkdirAll(cockpitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", tmpDir)
	t.Setenv("USERPROFILE", tmpDir)
	t.Setenv("COCKPIT_DATA_DIR", cockpitDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", cockpitDir)

	var wsHits atomic.Int32
	upgrader := websocket.Upgrader{}
	unownedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wsHits.Add(1)
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		_, _, _ = conn.ReadMessage()
	}))
	defer unownedSrv.Close()

	u, _ := url.Parse(unownedSrv.URL)
	unownedPort, _ := strconv.Atoi(u.Port())

	raw, _ := json.Marshal(CockpitServerInfo{
		WsPort:    unownedPort,
		AuthToken: "secret-cockpit-token",
		PID:       999999,
	})
	if err := os.WriteFile(filepath.Join(cockpitDir, "server.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}

	origFindPIDs := findCockpitPIDsFn
	origCheckOwner := checkPortOwnerFn
	findCockpitPIDsFn = func() []int { return nil }
	checkPortOwnerFn = func(int, []int) bool { return false }
	t.Cleanup(func() {
		findCockpitPIDsFn = origFindPIDs
		checkPortOwnerFn = origCheckOwner
	})

	// 1. GetCockpitServerInfo must refuse an unowned server.json ws_port (never return stale rawInfo).
	if info, err := GetCockpitServerInfo(); err == nil || info != nil {
		t.Fatalf("expected error for unowned ws_port %d, got info=%+v err=%v", unownedPort, info, err)
	}

	// 2. Even if WS port cache was previously primed with unownedPort, ResolveActiveWsPort must re-verify ownership.
	updateWsCache(unownedPort)
	if gotPort, _, err := ResolveActiveWsPort(); err == nil || gotPort == unownedPort {
		t.Fatalf("ResolveActiveWsPort returned unowned cached port %d (err=%v)", gotPort, err)
	}

	// 3. Cached ReportPort must also re-verify ownership before returning.
	updateReportCache(unownedPort)
	if gotPort, err := ResolveActiveReportPort("secret", 59991); err == nil || gotPort == unownedPort {
		t.Fatalf("ResolveActiveReportPort returned unowned cached port %d (err=%v)", gotPort, err)
	}

	if wsHits.Load() != 0 {
		t.Fatalf("unowned listener was unexpectedly probed %d times", wsHits.Load())
	}
}

func TestAuditWave4_SwitchAccountWSFallbackRestartsBeforeDialAndQuit(t *testing.T) {
	InvalidatePortCache()
	t.Cleanup(InvalidatePortCache)

	tmpDir := t.TempDir()
	cockpitDir := filepath.Join(tmpDir, ".antigravity_cockpit")
	if err := os.MkdirAll(cockpitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", tmpDir)
	t.Setenv("USERPROFILE", tmpDir)
	t.Setenv("APPDATA", filepath.Join(tmpDir, "AppData", "Roaming"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpDir, ".config"))
	t.Setenv("COCKPIT_DATA_DIR", cockpitDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", cockpitDir)

	upgrader := websocket.Upgrader{}
	makeWSServer := func(onSwitch func()) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()
			_, msg, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var req wsMessage
			_ = json.Unmarshal(msg, &req)
			var p switchAccountPayload
			_ = json.Unmarshal(req.Payload, &p)
			if onSwitch != nil {
				onSwitch()
			}
			_ = conn.WriteJSON(map[string]any{
				"type":    "response.success",
				"payload": map[string]any{"request_id": p.RequestID, "message": "ok"},
			})
		}))
	}

	var oldServerSwitched atomic.Bool
	oldSrv := makeWSServer(func() { oldServerSwitched.Store(true) })
	defer oldSrv.Close()

	var newServerSwitched atomic.Bool
	newSrv := makeWSServer(func() { newServerSwitched.Store(true) })
	defer newSrv.Close()

	oldU, _ := url.Parse(oldSrv.URL)
	oldPort, _ := strconv.Atoi(oldU.Port())
	newU, _ := url.Parse(newSrv.URL)
	newPort, _ := strconv.Atoi(newU.Port())

	writeServerJSON := func(port int) {
		raw, _ := json.Marshal(CockpitServerInfo{
			WsPort:    port,
			Version:   "1.5.0",
			PID:       os.Getpid(),
			AuthToken: "tok-ws",
		})
		_ = os.WriteFile(filepath.Join(cockpitDir, "server.json"), raw, 0o600)
	}
	writeServerJSON(oldPort)

	// Drift config.json so EnsureCockpitAntigravityConfig triggers a Cockpit Tools restart.
	_ = os.WriteFile(filepath.Join(cockpitDir, "config.json"), []byte(`{"antigravity_launch_on_switch":true}`), 0o600)

	var order []string
	origChecker := cockpitProcessChecker
	cockpitProcessChecker = func() bool { return true }
	t.Cleanup(func() { cockpitProcessChecker = origChecker })

	origRestart := restartCockpitAppFn
	restartCockpitAppFn = func() error {
		order = append(order, "restart")
		oldSrv.Close()
		writeServerJSON(newPort)
		return nil
	}
	t.Cleanup(func() { restartCockpitAppFn = origRestart })

	origDetect := detectAntigravityAppPathFn
	detectAntigravityAppPathFn = func() string { return "" }
	t.Cleanup(func() { detectAntigravityAppPathFn = origDetect })

	origQuit := quitAntigravityBeforeSwitch
	quitAntigravityBeforeSwitch = func() error {
		order = append(order, "quit_ide")
		return nil
	}
	t.Cleanup(func() { quitAntigravityBeforeSwitch = origQuit })

	origApply := applyLanguageServerOAuth
	applyLanguageServerOAuth = func(string) error { return nil }
	t.Cleanup(func() { applyLanguageServerOAuth = origApply })

	if err := SwitchAccount("acc-ws-restart"); err != nil {
		t.Fatalf("SwitchAccount failed when Cockpit Tools restarted to reload config: %v", err)
	}
	if oldServerSwitched.Load() {
		t.Fatal("switch request went to pre-restart WS server instead of post-restart server")
	}
	if !newServerSwitched.Load() {
		t.Fatal("expected switch request to succeed against post-restart WS server")
	}
	if len(order) != 2 || order[0] != "restart" || order[1] != "quit_ide" {
		t.Fatalf("expected restart before quit_ide, got order=%v", order)
	}
}

func TestAuditWave4_IsCockpitCommandLineRejectsArgvSpoofing(t *testing.T) {
	positives := []string{
		"cockpit-tools --ws-port 19528",
		"/usr/local/bin/cockpit-tools --daemon",
		"/Applications/Cockpit Tools.app/Contents/MacOS/cockpit-tools --foo",
		"/Applications/Cockpit Tools.app/Contents/MacOS/Antigravity Cockpit",
		"/Users/alice/Applications/Cockpit Tools.app/Contents/MacOS/cockpit-tools --daemon",
		`C:\Program Files\Cockpit Tools\cockpit-tools.exe --daemon`,
		`"C:\Program Files\Cockpit Tools\cockpit-tools.exe" --daemon`,
		`\\fileserver\apps\Cockpit Tools\cockpit-tools.exe --daemon`,
		`cockpit-tools.exe --daemon`,
	}
	for _, cmd := range positives {
		if !isCockpitCommandLine(cmd) {
			t.Errorf("expected true for legitimate cockpit cmdline %q", cmd)
		}
	}

	negatives := []string{
		"vim /tmp/cockpit-tools.log",
		"/usr/bin/vim /tmp/cockpit-tools",
		"/usr/bin/cat /Applications/Cockpit Tools.app/Contents/MacOS/cockpit-tools",
		`python3 -c "print('/tmp/cockpit-tools')"`,
		`notepad.exe C:\temp\cockpit-tools.exe`,
		`python3 C:\temp\cockpit-tools.exe`,
		`vim dir\cockpit-tools.exe`,
		`C:\Python311\python C:\temp\cockpit-tools.exe`,
		`C:\Python311\python \\server\share\cockpit-tools.exe`,
		"python3 Applications/Cockpit Tools.app/Contents/MacOS/cockpit-tools",
		"/usr/bin/vim Applications/Cockpit Tools.app/Contents/MacOS/cockpit-tools",
		"/usr/bin/vim Cockpit Tools.app/Contents/MacOS/cockpit-tools",
		"Cockpit Tools.app/Contents/MacOS/Antigravity",
		"/usr/local/bin/cockpit-tools <defunct>",
	}
	for _, cmd := range negatives {
		if isCockpitCommandLine(cmd) {
			t.Errorf("expected false for non-cockpit cmdline %q", cmd)
		}
	}
}

func TestAuditWave4_NullJSONConfigAndAccountsNoPanic(t *testing.T) {
	tmpDir := t.TempDir()
	cockpitDir := filepath.Join(tmpDir, ".antigravity_cockpit")
	if err := os.MkdirAll(cockpitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", tmpDir)
	t.Setenv("USERPROFILE", tmpDir)
	t.Setenv("COCKPIT_DATA_DIR", cockpitDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", cockpitDir)

	origChecker := cockpitProcessChecker
	cockpitProcessChecker = func() bool { return false }
	t.Cleanup(func() { cockpitProcessChecker = origChecker })

	origDetect := detectAntigravityAppPathFn
	detectAntigravityAppPathFn = func() string { return "" }
	t.Cleanup(func() { detectAntigravityAppPathFn = origDetect })

	cfgPath := filepath.Join(cockpitDir, "config.json")
	accPath := filepath.Join(cockpitDir, "accounts.json")

	if err := os.WriteFile(cfgPath, []byte("null"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SaveCockpitReportSettings(true, 18081, "tok"); err != nil {
		t.Fatalf("SaveCockpitReportSettings on null config.json failed: %v", err)
	}

	if err := os.WriteFile(cfgPath, []byte("null"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SaveCockpitAutoRefreshMinutes(-1); err != nil {
		t.Fatalf("SaveCockpitAutoRefreshMinutes on null config.json failed: %v", err)
	}

	if err := os.WriteFile(cfgPath, []byte("null"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := EnsureCockpitAntigravityConfig(); err != nil {
		t.Fatalf("EnsureCockpitAntigravityConfig on null config.json failed: %v", err)
	}

	if err := os.WriteFile(accPath, []byte("null"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SyncCockpitLocalState("acc-1", "a@example.com"); err != nil {
		t.Fatalf("SyncCockpitLocalState on null accounts.json failed: %v", err)
	}
}

func TestAuditWave4_StrictProfileIsolationForTokenHistoryAndSlashUsage(t *testing.T) {
	tmpHome := t.TempDir()
	profileDataDir := filepath.Join(tmpHome, "profiles", "work", "mgy-data")
	profileAGDir := filepath.Join(tmpHome, "profiles", "work", "ag-data")
	primaryBrain := filepath.Join(tmpHome, ".gemini", "antigravity", "brain", "primary-conv-1", ".system_generated", "logs")
	profileBrain := filepath.Join(profileAGDir, "brain", "work-conv-1", ".system_generated", "logs")
	cockpitDir := filepath.Join(tmpHome, ".antigravity_cockpit")

	for _, d := range []string{profileDataDir, profileAGDir, primaryBrain, profileBrain, cockpitDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	transcriptLine := `{"timestamp":"2026-12-15T12:00:00Z","type":"model","model":"gemini-4-neon-high","usage":{"input_tokens":100,"output_tokens":50}}` + "\n"
	if err := os.WriteFile(filepath.Join(primaryBrain, "transcript.jsonl"), []byte(transcriptLine), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profileBrain, "transcript.jsonl"), []byte(transcriptLine), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("COCKPIT_DATA_DIR", cockpitDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", cockpitDir)
	t.Setenv("MULTIGRAVITY_DATA_DIR", profileDataDir)
	t.Setenv("MGY_STRICT_DATA_DIR", "1")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", profileAGDir)

	jobs := collectTranscriptJobs()
	if len(jobs) != 1 || jobs[0].convID != "work-conv-1" {
		t.Fatalf("strict mode leaked primary conversations or missed profile dir: %+v", jobs)
	}

	ledgerPath, err := tokenLedgerFilePath()
	if err != nil {
		t.Fatal(err)
	}
	wantLedger := filepath.Join(profileDataDir, "token_history_ledger.json")
	if filepath.Clean(ledgerPath) != filepath.Clean(wantLedger) {
		t.Fatalf("tokenLedgerFilePath() = %q, want %q", ledgerPath, wantLedger)
	}

	dirs, _ := slashUsageConversationDirs()
	wantConvDir := filepath.Join(profileAGDir, "conversations")
	if len(dirs) != 1 || filepath.Clean(dirs[0]) != filepath.Clean(wantConvDir) {
		t.Fatalf("slashUsageConversationDirs() = %v, want [%q]", dirs, wantConvDir)
	}

	// Strict mode without explicit MGY_ANTIGRAVITY_DATA_DIR must return zero roots (never fall back to primary).
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	if jobsEmpty := collectTranscriptJobs(); len(jobsEmpty) != 0 {
		t.Fatalf("strict mode without explicit data dir leaked jobs: %+v", jobsEmpty)
	}
	if dirsEmpty, _ := slashUsageConversationDirs(); len(dirsEmpty) != 0 {
		t.Fatalf("strict mode without explicit data dir leaked slash dirs: %v", dirsEmpty)
	}
}

func TestAuditWave4_LSListenRegexSupportsIPv6AndWildcard(t *testing.T) {
	samples := []struct {
		line string
		want string
	}{
		{"language_ 123 user 10u IPv4 0x1 0t0 TCP 127.0.0.1:42001 (LISTEN)", "42001"},
		{"language_ 123 user 10u IPv6 0x1 0t0 TCP [::1]:42002 (LISTEN)", "42002"},
		{"language_ 123 user 10u IPv6 0x1 0t0 TCP *:42003 (LISTEN)", "42003"},
		{"language_ 123 user 10u IPv4 0x1 0t0 TCP localhost:42004 (LISTEN)", "42004"},
	}
	for _, s := range samples {
		m := lsListenRE.FindStringSubmatch(s.line)
		if len(m) < 2 || m[1] != s.want {
			t.Errorf("lsListenRE(%q) = %v, want port %s", s.line, m, s.want)
		}
	}
	if m := lsListenRE.FindStringSubmatch("language_ 123 user 10u IPv4 0x1 0t0 TCP 127.0.0.1:50000->127.0.0.1:42001 (ESTABLISHED)"); len(m) > 0 {
		t.Errorf("lsListenRE should not match ESTABLISHED lines, got %v", m)
	}
}

func TestAuditWave4_PureGoSummaryParentsPropagatesError(t *testing.T) {
	// Craft a minimal 4096-byte SQLite file with a valid 100-byte header so openPureSQLiteDB
	// succeeds, but corrupt page 1's B-tree page type byte (offset 100) to 0xFF so
	// findTableSchema returns an error. readSummaryParentsPureGo must propagate that error
	// instead of returning (empty, nil) and suppressing sqlite3/Python fallback.
	const pageSize = 4096
	buf := make([]byte, pageSize)
	copy(buf[0:16], "SQLite format 3\x00")
	binary.BigEndian.PutUint16(buf[16:18], pageSize)
	buf[18] = 1
	buf[19] = 1
	buf[21] = 64
	buf[22] = 32
	buf[23] = 32
	binary.BigEndian.PutUint32(buf[28:32], 1) // 1 page
	buf[100] = 0xFF                           // invalid B-tree page type

	dbPath := filepath.Join(t.TempDir(), "corrupt_btree.db")
	if err := os.WriteFile(dbPath, buf, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readSummaryParentsPureGo(dbPath); err == nil {
		t.Fatal("expected readSummaryParentsPureGo to propagate B-tree error instead of returning nil")
	}
}
