package inspector

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
)

func TestInspector_CLIServerJSON_DiscoveryScopeAndProbeDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")
	t.Setenv("MGY_PREFER_TARGET", "")
	clearDaemonDiscoveryFileCache()

	const csrf = "84c73dab-6523-415a-ad17-cc10ecc46fa4"
	httpPort, _ := startFakeHTTPUpstream(t, csrf)

	cliDir := filepath.Join(home, ".gemini", "antigravity-cli")
	daemonDir := filepath.Join(cliDir, "daemon")
	if err := os.MkdirAll(daemonDir, 0o700); err != nil {
		t.Fatalf("mkdir daemon: %v", err)
	}

	// Exact schema written by Antigravity CLI v1.6.0 `agy server start/run` & `agy remote-control start/serve`.
	payload, _ := json.Marshal(map[string]any{
		"schemaVersion":   1,
		"protocolVersion": 1,
		"pid":             616161,
		"port":            httpPort,
		"csrfToken":       csrf,
		"startedAt":       1797572779,
		"version":         "1.6.0",
		"binaryId":        "8f69770c96973464",
		"exePath":         "/home/dev/.local/bin/agy",
		"logFile":         filepath.Join(cliDir, "log", "cli-20261218.log"),
		"mode":            "local",
	})
	if err := os.WriteFile(filepath.Join(daemonDir, "cli-server.json"), payload, 0o600); err != nil {
		t.Fatalf("write cli-server.json: %v", err)
	}

	origProbe := probeDaemonCmdlines
	probeDaemonCmdlines = func(pids []int) map[int]string {
		out := make(map[int]string, len(pids))
		for _, pid := range pids {
			if pid == 616161 {
				out[pid] = "/home/dev/.local/bin/agy --log-file=/tmp/cli.log server run"
			}
		}
		return out
	}
	t.Cleanup(func() { probeDaemonCmdlines = origProbe })

	// 1. ProbeDaemonDir must detect cli-server.json and populate HTTPPort + LSVersion ("1.6.0").
	st := ProbeDaemonDir(cliDir)
	if !st.Running || st.PID != 616161 || st.HTTPSPort != 0 || st.HTTPPort != httpPort || st.LSVersion != "1.6.0" {
		t.Fatalf("unexpected ProbeDaemonDir status for cli-server.json: %+v", st)
	}

	// 2. ScopeDesktopOnly must ignore cli-server.json.
	desktopInsp := NewScopedInspector(time.Hour, ScopeDesktopOnly)
	desktopInsp.lookupCmdlinesFn = probeDaemonCmdlines
	desktopInsp.findCandidatesFn = func(context.Context) processScanResult { return processScanResult{} }
	if info := desktopInsp.Scan(); info != nil {
		t.Fatalf("ScopeDesktopOnly should ignore cli-server.json, got %+v", info)
	}

	// 3. ScopeAny & ScopeCLIOnly must connect over plain HTTP and populate Version/FromCLIServer/CLIServerMode.
	for _, scope := range []TargetScope{ScopeAny, ScopeCLIOnly} {
		insp := NewScopedInspector(time.Hour, scope)
		insp.lookupCmdlinesFn = probeDaemonCmdlines
		info := insp.Scan()
		if info == nil {
			t.Fatalf("scope=%q expected cli-server.json to connect, got nil (reason=%s)", scope, insp.LastFailureReason())
		}
		if !info.IsHealthy || info.PID != 616161 || info.Port != httpPort || info.UpstreamScheme() != "http" {
			t.Fatalf("scope=%q unexpected endpoint: %+v", scope, info)
		}
		if info.Version != "1.6.0" || !info.IsCLI || !info.FromCLIServer || info.CLIServerMode != "local" {
			t.Fatalf("scope=%q unexpected CLI v1.6.0 metadata: %+v", scope, info)
		}
		if info.AppDataDir != cliDir {
			t.Fatalf("scope=%q AppDataDir=%q, want %q", scope, info.AppDataDir, cliDir)
		}
	}

	// 4. Invalid cli-server.json (pid=0 or out-of-range port) must be rejected.
	for name, bad := range map[string]string{
		"zero_pid": `{"pid":0,"port":` + strconv.Itoa(httpPort) + `,"csrfToken":"` + csrf + `","version":"1.6.0"}`,
		"bad_port": `{"pid":616161,"port":70000,"csrfToken":"` + csrf + `","version":"1.6.0"}`,
		"no_port":  `{"pid":616161,"port":0,"csrfToken":"` + csrf + `","version":"1.6.0"}`,
	} {
		clearDaemonDiscoveryFileCache()
		if err := os.WriteFile(filepath.Join(daemonDir, "cli-server.json"), []byte(bad), 0o600); err != nil {
			t.Fatalf("write bad %s: %v", name, err)
		}
		if got := ProbeDaemonDir(cliDir); got.Running {
			t.Fatalf("case %s: ProbeDaemonDir should reject invalid cli-server.json, got %+v", name, got)
		}
		insp := NewScopedInspector(time.Hour, ScopeCLIOnly)
		insp.lookupCmdlinesFn = probeDaemonCmdlines
		insp.findCandidatesFn = func(context.Context) processScanResult { return processScanResult{} }
		if info := insp.ForceScan(); info != nil {
			t.Fatalf("case %s: Inspector should reject invalid cli-server.json, got %+v", name, info)
		}
	}
}

func TestInspector_CLIServerJSON_EliminatesFalseSplitBrainAndDetectsOrphanServerRun(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	t.Setenv("MGY_UPSTREAM_CSRF_TOKEN", "")
	clearDaemonDiscoveryFileCache()

	const csrf = "22222222-3333-4444-8555-666666666666"
	httpPort, _ := startFakeHTTPUpstream(t, csrf)

	cliDir := filepath.Join(home, ".gemini", "antigravity-cli")
	daemonDir := filepath.Join(cliDir, "daemon")
	if err := os.MkdirAll(daemonDir, 0o700); err != nil {
		t.Fatalf("mkdir daemon: %v", err)
	}
	cliServerPath := filepath.Join(daemonDir, "cli-server.json")
	payload, _ := json.Marshal(map[string]any{
		"pid":       727272,
		"port":      httpPort,
		"csrfToken": csrf,
		"version":   "1.6.0",
		"mode":      "remote-control",
	})
	if err := os.WriteFile(cliServerPath, payload, 0o600); err != nil {
		t.Fatalf("write cli-server.json: %v", err)
	}

	insp := NewScopedInspector(time.Hour, ScopeCLIOnly)
	insp.lookupCmdlinesFn = func(pids []int) map[int]string {
		out := make(map[int]string, len(pids))
		for _, pid := range pids {
			switch pid {
			case 727272:
				out[pid] = "/home/dev/.local/bin/agy remote-control serve"
			case 727273:
				out[pid] = "/home/dev/.local/bin/agy server run"
			}
		}
		return out
	}
	insp.findCandidatesFn = func(context.Context) processScanResult {
		return processScanResult{
			Candidates: []processCandidate{
				{PID: 727272, CSRFToken: "", Priority: 3, IsCLI: true},
			},
		}
	}

	// With cli-server.json present, PID 727272 is discoverable via file and must NOT be flagged as missing CSRF.
	if conflicts := insp.RefreshExternalCLIMissingCSRFPIDs(0); len(conflicts) != 0 {
		t.Fatalf("expected no conflicts when cli-server.json provides csrfToken, got %v", conflicts)
	}

	// If an `agy server run` process exists WITHOUT cli-server.json, it must be flagged to avoid silent split-brain.
	_ = os.Remove(cliServerPath)
	clearDaemonDiscoveryFileCache()
	insp.findCandidatesFn = func(context.Context) processScanResult {
		return processScanResult{
			Candidates: []processCandidate{
				{PID: 727273, CSRFToken: "", Priority: 3, IsCLI: true},
			},
		}
	}
	conflicts := insp.RefreshExternalCLIMissingCSRFPIDs(0)
	if len(conflicts) != 1 || conflicts[0] != 727273 {
		t.Fatalf("expected conflict [727273] for agy server run without cli-server.json, got %v", conflicts)
	}
}

func TestClassifyLanguageServerCmdline_CLIServerRun(t *testing.T) {
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")
	t.Setenv("MGY_PREFER_TARGET", "")

	acceptCases := []string{
		`/home/jiuzai/.local/bin/agy server run`,
		`/home/jiuzai/.local/bin/agy --log-file=/tmp/cli-server.log --add-dir=/work server run`,
		`/home/jiuzai/.local/bin/agy --log-file /tmp/cli-server.log server run`,
		`/home/jiuzai/.local/bin/agy server`,
		`/home/jiuzai/.local/bin/agy --add-dir=/work server`,
		`"C:\Users\Alice Smith\.local\bin\agy.exe" --log-file="C:\tmp\cli.log" server run`,
		`/Users/my user/.local/bin/agy server run`,
		`/usr/bin/proxychains4 -q /usr/local/bin/agy server run`,
		`12345 /home/jiuzai/.local/bin/agy server run`,
	}
	for _, cmd := range acceptCases {
		ok, prio := ClassifyLanguageServerCmdline(cmd)
		if !ok || prio < 3 {
			t.Errorf("ClassifyLanguageServerCmdline(%q) = (%v, %d), want (true, >=3)", cmd, ok, prio)
		}
	}

	rejectCases := []string{
		`/home/jiuzai/.local/bin/agy server start`,
		`/home/jiuzai/.local/bin/agy server status`,
		`/home/jiuzai/.local/bin/agy server stop`,
		`/home/jiuzai/.local/bin/agy server restart`,
		`/home/jiuzai/.local/bin/agy server restart --wait`,
		`/home/jiuzai/.local/bin/agy server --help`,
		`/home/jiuzai/.local/bin/agy server run --help`,
		`/home/jiuzai/.local/bin/agy server run -h`,
		`/home/jiuzai/.local/bin/agy -p "fix server run"`,
		`/home/jiuzai/.local/bin/agy --prompt server run`,
		`/home/jiuzai/.local/bin/agy mcp add server run`,
		`/home/jiuzai/.local/bin/agy agentview`,
		`/home/jiuzai/.local/bin/agy`,
		`/usr/bin/python3 server run`,
	}
	for _, cmd := range rejectCases {
		if ok, prio := ClassifyLanguageServerCmdline(cmd); ok {
			t.Errorf("ClassifyLanguageServerCmdline(%q) = (true, %d), want false", cmd, prio)
		}
	}
}

func TestCLISupervisor_ReusesExternalCLIServerJSONAndWaitsForBootLock(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")
	t.Setenv("MGY_PREFER_TARGET", "cli")
	clearDaemonDiscoveryFileCache()

	const csrf = "33333333-4444-4555-8666-777777777777"
	httpPort, _ := startFakeHTTPUpstream(t, csrf)

	cliDir := filepath.Join(home, ".gemini", "antigravity-cli")
	daemonDir := filepath.Join(cliDir, "daemon")
	if err := os.MkdirAll(daemonDir, 0o700); err != nil {
		t.Fatalf("mkdir daemon: %v", err)
	}

	// Simulate an external agy 1.6.0 currently booting: cli-server.lock is held, cli-server.json
	// will be published shortly after CLISupervisor starts.
	insp := NewScopedInspector(time.Hour, ScopeCLIOnly)
	insp.forceScanCooldown = 0
	insp.lookupCmdlinesFn = func(pids []int) map[int]string {
		out := make(map[int]string, len(pids))
		for _, pid := range pids {
			if pid == 818181 {
				out[pid] = "/home/dev/.local/bin/agy server run"
			}
		}
		return out
	}
	insp.findCandidatesFn = func(context.Context) processScanResult { return processScanResult{} }

	var spawnCalls atomic.Int32
	sup := NewCLISupervisor(CLISupervisorConfig{
		BinaryPath: "/fake/agy",
		PreferCLI:  true,
		Inspector:  insp,
	})
	sup.resolveBinaryFn = func(string) (string, error) { return "/fake/agy", nil }
	sup.startProcessFn = func(string, string) (cliManagedProcess, error) {
		spawnCalls.Add(1)
		return newFakeManagedProc(818999, ""), nil
	}
	sup.cliLockPIDFn = func() int { return 818181 }
	sup.externalBootGrace = 80 * time.Millisecond
	sup.standbyTick = 200 * time.Millisecond

	// Publish cli-server.json mid-way through externalBootGrace.
	go func() {
		time.Sleep(25 * time.Millisecond)
		payload, _ := json.Marshal(map[string]any{
			"pid":       818181,
			"port":      httpPort,
			"csrfToken": csrf,
			"version":   "1.6.0",
			"mode":      "local",
		})
		_ = os.WriteFile(filepath.Join(daemonDir, "cli-server.json"), payload, 0o600)
	}()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sup.Start(ctx)
	defer sup.Stop()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if sup.Status().State == CLISupervisorStandby {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if st := sup.Status(); st.State != CLISupervisorStandby {
		t.Fatalf("expected CLISupervisor to enter standby after external cli-server.json appears, got %+v", st)
	}
	if n := spawnCalls.Load(); n != 0 {
		t.Fatalf("expected 0 duplicate spawns when external agy 1.6.0 boots, got %d", n)
	}
	cur := insp.Current()
	if cur == nil || !cur.IsHealthy || cur.PID != 818181 || !cur.FromCLIServer || cur.Version != "1.6.0" {
		t.Fatalf("expected Inspector connected to external agy 1.6.0, got %+v", cur)
	}
}

func TestCLIServerModeConfigAndSupervisorSelection(t *testing.T) {
	t.Setenv("MGY_CLI_SERVER_MODE", "")
	t.Setenv("MULTIGRAVITY_CLI_SERVER_MODE", "")
	if got := config.GetCLIServerMode(); got != "remote-control" {
		t.Fatalf("default GetCLIServerMode() = %q, want remote-control", got)
	}

	t.Setenv("MGY_CLI_SERVER_MODE", "local")
	if got := config.GetCLIServerMode(); got != "local" {
		t.Fatalf("GetCLIServerMode(local) = %q, want local", got)
	}

	sup := NewCLISupervisor(CLISupervisorConfig{})
	if got := sup.effectiveServerMode(); got != "local" {
		t.Fatalf("effectiveServerMode() from env = %q, want local", got)
	}

	supExplicit := NewCLISupervisor(CLISupervisorConfig{ServerMode: "remote-control"})
	if got := supExplicit.effectiveServerMode(); got != "remote-control" {
		t.Fatalf("effectiveServerMode() explicit = %q, want remote-control", got)
	}
}
