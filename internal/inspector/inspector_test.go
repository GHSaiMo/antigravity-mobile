package inspector

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestRegexParsing(t *testing.T) {
	samplePs := `89479 /Applications/Antigravity.app/Contents/Resources/bin/language_server --standalone --override_ide_name antigravity --csrf_token 5aacbcc0-cf40-4b94-8f17-986485a8d0d5 --app_data_dir antigravity`
	
	matches := csrfRegex.FindStringSubmatch(samplePs)
	if len(matches) < 2 {
		t.Fatalf("expected csrf token match, got none")
	}
	expected := "5aacbcc0-cf40-4b94-8f17-986485a8d0d5"
	if matches[1] != expected {
		t.Errorf("expected %s, got %s", expected, matches[1])
	}

	sampleLsof := `COMMAND     PID    USER   FD   TYPE             DEVICE SIZE/OFF NODE NAME
language_ 89479 user        7u  IPv4 0xe146a107dbd3a758      0t0  TCP 127.0.0.1:62226 (LISTEN)
language_ 89479 user        8u  IPv4 0x43b49ab6df4a4122      0t0  TCP 127.0.0.1:62227 (LISTEN)
`
	portMatches := lsofRegex.FindAllStringSubmatch(sampleLsof, -1)
	if len(portMatches) != 2 {
		t.Fatalf("expected 2 port matches, got %d", len(portMatches))
	}
	if portMatches[0][1] != "62226" {
		t.Errorf("expected port 62226, got %s", portMatches[0][1])
	}
	if portMatches[1][1] != "62227" {
		t.Errorf("expected port 62227, got %s", portMatches[1][1])
	}
}

func TestLiveScan(t *testing.T) {
	insp := NewInspector(10 * time.Second)
	info := insp.Scan()
	if info == nil {
		t.Skip("Antigravity language_server not running, skipping live scan test")
	}
	if info.Port == 0 {
		t.Fatalf("invalid scanned info: %+v", info)
	}
	t.Logf("Live discovery succeeded: Port=%d, CSRF=%s, PID=%d", info.Port, info.CSRFToken, info.PID)
}

func TestDaemonDiscovery(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/exa.language_server_pb.LanguageServerService/GetStatus" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("{}"))
			return
		}
		http.NotFound(w, r)
	}))
	defer ts.Close()

	u, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatalf("failed to parse url: %v", err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("failed to parse port: %v", err)
	}

	tmpDir := t.TempDir()
	daemonDirOverride = tmpDir
	t.Cleanup(func() {
		daemonDirOverride = ""
	})

	jsonContent := fmt.Sprintf(`{
  "pid": 99999,
  "httpsPort": %d,
  "httpPort": 50005,
  "lspPort": 41067,
  "lsVersion": "1.11.0",
  "csrfToken": ""
}`, port)

	jsonPath := filepath.Join(tmpDir, "ls_e3b0c44298fc1c14.json")
	if err := os.WriteFile(jsonPath, []byte(jsonContent), 0600); err != nil {
		t.Fatalf("failed to write mock discovery json: %v", err)
	}

	insp := NewInspector(10 * time.Second)
	insp.pidAliveFn = func(int) bool { return true }
	info := insp.Scan()
	if info == nil {
		t.Fatalf("expected discovery info, got nil")
	}
	if info.PID != 99999 {
		t.Errorf("expected PID 99999, got %d", info.PID)
	}
	if info.Port != port {
		t.Errorf("expected port %d, got %d", port, info.Port)
	}
	if !info.IsHealthy {
		t.Errorf("expected healthy instance")
	}
}

func TestClassifyLanguageServerCmdline(t *testing.T) {
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")
	t.Setenv("MULTIGRAVITY_EXCLUDE_HEADLESS", "")
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")
	t.Setenv("MULTIGRAVITY_EXCLUDE_PROCESS_PATTERNS", "")

	desktopCmd := `/Applications/Antigravity.app/Contents/Resources/bin/language_server --standalone --override_ide_name antigravity --subclient_type hub --override_ide_version 2.31.0 --https_server_port 0 --csrf_token e98a623c-afc0-4805-a10f-dc563a14b882 --host_bridge_url=http://127.0.0.1:58221`
	ok, prio := ClassifyLanguageServerCmdline(desktopCmd)
	if !ok {
		t.Fatalf("expected desktop language_server command line to be accepted")
	}
	if prio < 7 {
		t.Errorf("expected high priority for desktop GUI instance, got %d", prio)
	}

	// Headless language_server is accepted by default at lower priority than Desktop GUI,
	// and can be excluded via MGY_EXCLUDE_HEADLESS or MGY_EXCLUDE_PROCESS_PATTERNS.
	headlessCmd := `/usr/local/bin/language_server --standalone --headless --http_server_port=50005`
	okHeadless, prioHeadless := ClassifyLanguageServerCmdline(headlessCmd)
	if !okHeadless {
		t.Errorf("expected standalone --headless language_server to be accepted by default")
	}
	if prioHeadless >= prio {
		t.Errorf("expected headless priority (%d) < desktop priority (%d)", prioHeadless, prio)
	}

	// Antigravity CLI (agy / antigravity-cli) with --csrf_token or remote-control serve.
	agyRemoteCmd := `4210 /usr/local/bin/agy --csrf_token=5aacbcc0-cf40-4b94-8f17-986485a8d0d5 remote-control serve`
	okAgy, prioAgy := ClassifyLanguageServerCmdline(agyRemoteCmd)
	if !okAgy {
		t.Fatalf("expected agy remote-control serve command line to be accepted")
	}
	if prioAgy >= prio {
		t.Errorf("expected agy CLI priority (%d) < desktop priority (%d)", prioAgy, prio)
	}

	agyServeOnly := `/home/user/.local/bin/agy remote-control serve`
	if ok, _ := ClassifyLanguageServerCmdline(agyServeOnly); !ok {
		t.Errorf("expected agy remote-control serve without explicit csrf flag to be accepted")
	}

	antigravityCLICmd := `"/opt/my dir/antigravity-cli" --csrf_token 5aacbcc0-cf40-4b94-8f17-986485a8d0d5`
	if ok, _ := ClassifyLanguageServerCmdline(antigravityCLICmd); !ok {
		t.Errorf("expected quoted antigravity-cli with --csrf_token to be accepted")
	}

	winAgyCmd := `"C:\Program Files\Antigravity\agy.exe" --csrf_token=5aacbcc0-cf40-4b94-8f17-986485a8d0d5 remote-control serve`
	if ok, _ := ClassifyLanguageServerCmdline(winAgyCmd); !ok {
		t.Errorf("expected Windows agy.exe with --csrf_token to be accepted")
	}

	// Bare interactive agy or wrapper scripts must be rejected.
	if ok, _ := ClassifyLanguageServerCmdline(`/usr/local/bin/agy --version`); ok {
		t.Errorf("expected bare agy command without --csrf_token or remote-control serve to be rejected")
	}
	if ok, _ := ClassifyLanguageServerCmdline(`/usr/bin/python3 helper.py agy --csrf_token=5aacbcc0-cf40-4b94-8f17-986485a8d0d5`); ok {
		t.Errorf("expected python wrapper containing agy to be rejected")
	}

	multicallCmd := `/Applications/Antigravity.app/Contents/Resources/bin/language_server multicall schedule 0 23 * * * agentapi new-conversation`
	if ok, _ := ClassifyLanguageServerCmdline(multicallCmd); ok {
		t.Errorf("expected multicall schedule helper to be rejected")
	}

	// Opt-in exclusion via MGY_EXCLUDE_HEADLESS.
	t.Run("exclude_headless_env", func(t *testing.T) {
		t.Setenv("MGY_EXCLUDE_HEADLESS", "1")
		if ok, _ := ClassifyLanguageServerCmdline(headlessCmd); ok {
			t.Errorf("expected --headless language_server to be rejected when MGY_EXCLUDE_HEADLESS=1")
		}
		if ok, _ := ClassifyLanguageServerCmdline(desktopCmd); !ok {
			t.Errorf("expected desktop language_server to remain accepted when MGY_EXCLUDE_HEADLESS=1")
		}
	})

	// Opt-in exclusion via MGY_EXCLUDE_PROCESS_PATTERNS (case-insensitive, comma-separated).
	t.Run("exclude_patterns_env", func(t *testing.T) {
		t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", " custom-bot , isolated-worker ")
		botCmd := `/srv/custom-bot/data/antigravity-ls/bin/language_server --standalone --persistent_mode --http_server_port=50232`
		if ok, _ := ClassifyLanguageServerCmdline(botCmd); ok {
			t.Errorf("expected process matching MGY_EXCLUDE_PROCESS_PATTERNS to be rejected")
		}
		if ok, _ := ClassifyLanguageServerCmdline(agyRemoteCmd); !ok {
			t.Errorf("expected unrelated agy process to remain accepted")
		}
	})
}

func TestDaemonDiscoveryAntigravityCLIFallbackAndDedup(t *testing.T) {
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/exa.language_server_pb.LanguageServerService/GetStatus" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("{}"))
			return
		}
		http.NotFound(w, r)
	})

	cliSrv := httptest.NewTLSServer(okHandler)
	defer cliSrv.Close()
	cliURL, _ := url.Parse(cliSrv.URL)
	cliPort, _ := strconv.Atoi(cliURL.Port())

	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")

	cliDaemonDir := filepath.Join(tmpHome, ".gemini", "antigravity-cli", "daemon")
	if err := os.MkdirAll(cliDaemonDir, 0700); err != nil {
		t.Fatalf("mkdir cli daemon dir: %v", err)
	}
	cliJSON := fmt.Sprintf(`{"pid": 51001, "httpsPort": %d, "lsVersion": "2.40.0", "csrfToken": "cli-token"}`, cliPort)
	if err := os.WriteFile(filepath.Join(cliDaemonDir, "ls_cli.json"), []byte(cliJSON), 0600); err != nil {
		t.Fatalf("write cli discovery json: %v", err)
	}

	insp := NewInspector(10 * time.Second)
	insp.pidAliveFn = func(int) bool { return true }
	info := insp.Scan()
	if info == nil {
		t.Fatalf("expected discovery from ~/.gemini/antigravity-cli/daemon, got nil")
	}
	if info.PID != 51001 || info.Port != cliPort || info.CSRFToken != "cli-token" {
		t.Fatalf("unexpected CLI discovery info: %+v", info)
	}
	wantAppDir := filepath.Join(tmpHome, ".gemini", "antigravity-cli")
	if info.AppDataDir != wantAppDir {
		t.Errorf("AppDataDir = %q, want %q", info.AppDataDir, wantAppDir)
	}
	if !info.IsCLI {
		t.Errorf("expected IsCLI=true for ~/.gemini/antigravity-cli discovery")
	}

	// Symlink ~/.gemini/antigravity -> ~/.gemini/antigravity-cli must deduplicate dirs cleanly.
	desktopDir := filepath.Join(tmpHome, ".gemini", "antigravity")
	if err := os.Symlink(wantAppDir, desktopDir); err == nil {
		dirs := DaemonDiscoveryDirs()
		if len(dirs) != 1 {
			t.Errorf("expected symlinked daemon dirs to deduplicate to 1 entry, got %v", dirs)
		}
		_ = os.Remove(desktopDir)
	}

	// When both Desktop and CLI daemon files are live, Desktop must take precedence.
	desktopSrv := httptest.NewTLSServer(okHandler)
	defer desktopSrv.Close()
	desktopURL, _ := url.Parse(desktopSrv.URL)
	desktopPort, _ := strconv.Atoi(desktopURL.Port())

	desktopDaemonDir := filepath.Join(tmpHome, ".gemini", "antigravity", "daemon")
	if err := os.MkdirAll(desktopDaemonDir, 0700); err != nil {
		t.Fatalf("mkdir desktop daemon dir: %v", err)
	}
	desktopJSON := fmt.Sprintf(`{"pid": 52002, "httpsPort": %d, "lsVersion": "2.40.1", "csrfToken": "desktop-token"}`, desktopPort)
	if err := os.WriteFile(filepath.Join(desktopDaemonDir, "hub_desktop.json"), []byte(desktopJSON), 0600); err != nil {
		t.Fatalf("write desktop discovery json: %v", err)
	}

	info2 := insp.Scan()
	if info2 == nil || info2.PID != 52002 || info2.Port != desktopPort {
		t.Fatalf("expected Desktop daemon (PID 52002, port %d) to take precedence over CLI, got %+v", desktopPort, info2)
	}
	if info2.AppDataDir != filepath.Join(tmpHome, ".gemini", "antigravity") {
		t.Errorf("AppDataDir = %q, want desktop dir", info2.AppDataDir)
	}
	if info2.IsCLI {
		t.Errorf("expected IsCLI=false for Desktop discovery")
	}
}

func TestDaemonPreemptsFallbackInstance(t *testing.T) {
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/exa.language_server_pb.LanguageServerService/GetStatus" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("{}"))
			return
		}
		http.NotFound(w, r)
	})

	fallbackSrv := httptest.NewTLSServer(okHandler)
	defer fallbackSrv.Close()
	fallbackURL, _ := url.Parse(fallbackSrv.URL)
	fallbackPort, _ := strconv.Atoi(fallbackURL.Port())

	desktopSrv := httptest.NewTLSServer(okHandler)
	defer desktopSrv.Close()
	desktopURL, _ := url.Parse(desktopSrv.URL)
	desktopPort, _ := strconv.Atoi(desktopURL.Port())

	tmpDir := t.TempDir()
	daemonDirOverride = tmpDir
	t.Cleanup(func() {
		daemonDirOverride = ""
	})

	insp := NewInspector(10 * time.Second)
	insp.pidAliveFn = func(int) bool { return true }
	// Simulate inspector having previously latched onto a still-healthy fallback instance (e.g. PID 76967)
	insp.current = &InstanceInfo{
		PID:          76967,
		Port:         fallbackPort,
		CSRFToken:    "",
		DiscoveredAt: time.Now().Add(-time.Minute),
		IsHealthy:    true,
	}

	// Now the desktop client finishes starting up and writes hub_*.json
	hubJSON := fmt.Sprintf(`{
  "pid": 47822,
  "httpsPort": %d,
  "httpPort": 58223,
  "lsVersion": "2.31.0",
  "csrfToken": "e98a623c-afc0-4805-a10f-dc563a14b882"
}`, desktopPort)
	if err := os.WriteFile(filepath.Join(tmpDir, "hub_58223.json"), []byte(hubJSON), 0600); err != nil {
		t.Fatalf("failed to write hub discovery json: %v", err)
	}

	info := insp.Scan()
	if info == nil {
		t.Fatalf("expected Scan to return instance info")
	}
	if info.PID != 47822 || info.Port != desktopPort {
		t.Fatalf("expected daemon hub instance (PID 47822, port %d) to preempt fallback (PID 76967, port %d), got PID=%d port=%d",
			desktopPort, fallbackPort, info.PID, info.Port)
	}
}

func TestInstanceInfoOmitsCSRFTokenFromJSON(t *testing.T) {
	inst := InstanceInfo{
		PID:       1234,
		Port:      50000,
		CSRFToken: "super-secret-csrf-token",
		IsHealthy: true,
	}
	raw, err := json.Marshal(inst)
	if err != nil {
		t.Fatalf("marshal InstanceInfo: %v", err)
	}
	if strings.Contains(string(raw), "super-secret-csrf-token") || strings.Contains(string(raw), "csrf_token") {
		t.Fatalf("CSRFToken must not be serialized in JSON: %s", string(raw))
	}
}

func TestExtractCmdExecutableBase_ProxyWrappers(t *testing.T) {
	cases := []struct {
		name     string
		cmdline  string
		wantBase string
		wantOK   bool
	}{
		{
			name:     "proxychains4_desktop_ls",
			cmdline:  `4210 /opt/homebrew/bin/proxychains4 -q -f /tmp/pc.conf /Applications/Antigravity.app/Contents/Resources/bin/language_server --csrf_token=5aacbcc0-cf40-4b94-8f17-986485a8d0d5`,
			wantBase: "language_server",
			wantOK:   true,
		},
		{
			name:     "graftcp_space_path_ls",
			cmdline:  `4211 graftcp -a 127.0.0.1 -p 2233 /Applications/Antigravity IDE.app/Contents/Resources/bin/language_server --csrf_token 5aacbcc0-cf40-4b94-8f17-986485a8d0d5`,
			wantBase: "language_server",
			wantOK:   true,
		},
		{
			name:     "env_proxy_vars_agy",
			cmdline:  `4212 /usr/bin/env HTTP_PROXY=http://127.0.0.1:7890 NO_PROXY=127.0.0.1 /usr/local/bin/agy --csrf_token=5aacbcc0-cf40-4b94-8f17-986485a8d0d5 remote-control serve`,
			wantBase: "agy",
			wantOK:   true,
		},
		{
			name:     "python_wrapper_still_rejected",
			cmdline:  `4213 /usr/bin/python3 helper.py /Applications/Antigravity.app/Contents/Resources/bin/language_server --csrf_token=5aacbcc0-cf40-4b94-8f17-986485a8d0d5`,
			wantBase: "python3",
			wantOK:   false,
		},
		{
			name:     "shell_wrapper_still_rejected",
			cmdline:  `4214 /bin/sh -c "/Applications/Antigravity.app/Contents/Resources/bin/language_server --csrf_token=5aacbcc0-cf40-4b94-8f17-986485a8d0d5"`,
			wantBase: "sh",
			wantOK:   false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotBase := ExtractCmdExecutableBase(tc.cmdline)
			if gotBase != tc.wantBase {
				t.Errorf("ExtractCmdExecutableBase() = %q, want %q", gotBase, tc.wantBase)
			}
			if gotOK := IsAntigravityProcessBase(gotBase); gotOK != tc.wantOK {
				t.Errorf("IsAntigravityProcessBase(%q) = %v, want %v", gotBase, gotOK, tc.wantOK)
			}
		})
	}
}

func TestScanMultiPIDFallbackAndForceScanBypassBackoff(t *testing.T) {
	tmpDir := t.TempDir()
	daemonDirOverride = tmpDir
	t.Cleanup(func() { daemonDirOverride = "" })

	insp := NewInspector(10 * time.Second)
	insp.forceScanCooldown = 20 * time.Millisecond

	// 1. First Scan fails while Antigravity is closed -> enters backoff + records antigravity_not_running.
	insp.findCandidatesFn = func(context.Context) processScanResult {
		return processScanResult{Err: fmt.Errorf("not found")}
	}
	if got := insp.Scan(); got != nil {
		t.Fatalf("expected nil on initial empty scan, got %+v", got)
	}
	if reason := insp.LastFailureReason(); reason != ReasonAntigravityNotRunning {
		t.Fatalf("LastFailureReason = %q, want %q", reason, ReasonAntigravityNotRunning)
	}

	// Simulate maxed-out 40s backoff (as if mgy waited while Antigravity was closed).
	insp.failedScanMu.Lock()
	insp.failedBackoff = 40 * time.Second
	insp.failedScanAt = time.Now()
	insp.failedScanMu.Unlock()

	// 2. Now user launches Antigravity with TWO candidate language_server PIDs:
	//    PID 9002 (higher priority/PID) has no healthy port; PID 9001 has a healthy port 55123.
	insp.findCandidatesFn = func(context.Context) processScanResult {
		return processScanResult{
			AppRunning: true,
			Candidates: []processCandidate{
				{PID: 9002, CSRFToken: "bad-tok", Priority: 11},
				{PID: 9001, CSRFToken: "good-tok", Priority: 9},
			},
		}
	}
	insp.findPortsFn = func(_ context.Context, pid int) ([]int, error) {
		if pid == 9002 {
			return []int{55120}, nil
		}
		return []int{55122, 55123}, nil
	}
	insp.verifyPortFn = func(port int, csrf string) bool {
		return port == 55123 && csrf == "good-tok"
	}

	// Periodic Scan() is still held back by the 40s backoff...
	if got := insp.Scan(); got != nil {
		t.Fatalf("expected periodic Scan() to respect 40s backoff, got %+v", got)
	}
	// ...whereas ForceScan() immediately bypasses the 40s backoff and falls back from PID 9002 to PID 9001!
	got := insp.ForceScan()
	if got == nil || got.PID != 9001 || got.Port != 55123 || got.CSRFToken != "good-tok" {
		t.Fatalf("ForceScan() = %+v, want PID=9001 Port=55123", got)
	}
	if reason := insp.LastFailureReason(); reason != ReasonNone {
		t.Fatalf("expected LastFailureReason to clear on connect, got %q", reason)
	}

	// 3. When Antigravity closes, unhealthy transition notifies listeners and updates reason.
	var updates []InstanceInfo
	insp.OnUpdate(func(info InstanceInfo) {
		updates = append(updates, info)
	})
	insp.verifyPortFn = func(int, string) bool { return false }
	insp.findCandidatesFn = func(context.Context) processScanResult {
		return processScanResult{AccessDenied: true}
	}
	time.Sleep(25 * time.Millisecond)
	if got := insp.ForceScan(); got != nil {
		t.Fatalf("expected nil after disconnect, got %+v", got)
	}
	if reason := insp.LastFailureReason(); reason != ReasonLSAccessDenied {
		t.Fatalf("LastFailureReason = %q, want %q", reason, ReasonLSAccessDenied)
	}
	if len(updates) != 1 || updates[0].IsHealthy {
		t.Fatalf("expected single unhealthy listener notification, got %+v", updates)
	}
}

func TestResetBackoffClearsBackoffAndForceScanCooldown(t *testing.T) {
	tmpDir := t.TempDir()
	daemonDirOverride = tmpDir
	t.Cleanup(func() { daemonDirOverride = "" })

	insp := NewInspector(10 * time.Second)
	insp.forceScanCooldown = 10 * time.Second

	// 1. Trigger a failed ForceScan during daemon restart window: sets both failedBackoff and lastForceScanAt.
	insp.findCandidatesFn = func(context.Context) processScanResult {
		return processScanResult{Err: fmt.Errorf("restarting")}
	}
	if got := insp.ForceScan(); got != nil {
		t.Fatalf("expected nil during restart window, got %+v", got)
	}

	// 2. Daemon finishes restarting on a new port; before ResetBackoff both Scan and ForceScan are blocked.
	insp.findCandidatesFn = func(context.Context) processScanResult {
		return processScanResult{
			Candidates: []processCandidate{{PID: 7777, CSRFToken: "new-csrf", Priority: 5}},
		}
	}
	insp.findPortsFn = func(_ context.Context, pid int) ([]int, error) {
		if pid == 7777 {
			return []int{44556}, nil
		}
		return nil, nil
	}
	insp.verifyPortFn = func(port int, csrf string) bool {
		return port == 44556 && csrf == "new-csrf"
	}

	if got := insp.Scan(); got != nil {
		t.Fatalf("expected Scan() to be held back by backoff before ResetBackoff, got %+v", got)
	}
	if got := insp.ForceScan(); got != nil {
		t.Fatalf("expected ForceScan() to be held back by cooldown before ResetBackoff, got %+v", got)
	}

	// 3. ResetBackoff clears both backoff and ForceScan cooldown so immediate ForceScan succeeds.
	insp.ResetBackoff()
	got := insp.ForceScan()
	if got == nil || got.PID != 7777 || got.Port != 44556 || got.CSRFToken != "new-csrf" {
		t.Fatalf("ForceScan() after ResetBackoff = %+v, want PID=7777 Port=44556", got)
	}

	// 4. Verify ResetBackoff also unblocks plain Scan() when backed off for 40s.
	insp.mu.Lock()
	insp.current = nil
	insp.mu.Unlock()
	insp.failedScanMu.Lock()
	insp.failedBackoff = 40 * time.Second
	insp.failedScanAt = time.Now()
	insp.failedScanMu.Unlock()

	if got := insp.Scan(); got != nil {
		t.Fatalf("expected Scan() to respect 40s backoff, got %+v", got)
	}
	insp.ResetBackoff()
	got2 := insp.Scan()
	if got2 == nil || got2.PID != 7777 || got2.Port != 44556 {
		t.Fatalf("Scan() after ResetBackoff = %+v, want PID=7777 Port=44556", got2)
	}
}

func writeDaemonFile(t *testing.T, dir, name string, pid, port int, csrf, version string, modTime time.Time) string {
	t.Helper()
	payload := fmt.Sprintf(`{"pid": %d, "httpsPort": %d, "lsVersion": %q, "csrfToken": %q}`, pid, port, version, csrf)
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(payload), 0600); err != nil {
		t.Fatalf("write daemon file %s: %v", name, err)
	}
	if !modTime.IsZero() {
		if err := os.Chtimes(p, modTime, modTime); err != nil {
			t.Fatalf("chtimes %s: %v", name, err)
		}
	}
	return p
}

func TestClassifyDaemonProcessCmdline(t *testing.T) {
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")
	t.Setenv("MULTIGRAVITY_EXCLUDE_HEADLESS", "")
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")
	t.Setenv("MULTIGRAVITY_EXCLUDE_PROCESS_PATTERNS", "")
	t.Setenv("MGY_PREFER_TARGET", "")
	t.Setenv("MULTIGRAVITY_PREFER_TARGET", "")

	appCmd := `/Applications/Antigravity.app/Contents/Resources/bin/language_server --standalone --subclient_type hub --override_ide_version 2.37.0 --app_data_dir antigravity --host_bridge_url=http://127.0.0.1:58221`
	ideAppCmd := `/Applications/Antigravity IDE.app/Contents/Resources/bin/language_server --standalone --subclient_type hub --override_ide_version 2.36.0 --host_bridge_url=http://127.0.0.1:58222`
	agyHubCmd := `/Users/alice/.gemini/bin/agy --hub --hub-port=58123 --app_data_dir=antigravity --add-dir=/Users/alice/project`
	winAgyHubCmd := `"C:\Users\alice\.gemini\bin\agy.exe" --hub --hub-port=58123 --app_data_dir=antigravity`
	headlessCmd := `/usr/local/bin/language_server --standalone --headless --http_server_port=50005`

	okApp, prioApp := ClassifyDaemonProcessCmdline(appCmd)
	okIDEApp, prioIDEApp := ClassifyDaemonProcessCmdline(ideAppCmd)
	okAgyHub, prioAgyHub := ClassifyDaemonProcessCmdline(agyHubCmd)
	okWinAgy, prioWinAgy := ClassifyDaemonProcessCmdline(winAgyHubCmd)
	okHeadless, prioHeadless := ClassifyDaemonProcessCmdline(headlessCmd)

	if !okApp || !okIDEApp || !okAgyHub || !okWinAgy || !okHeadless {
		t.Fatalf("expected all non-excluded daemon candidates accepted: app=%v ideApp=%v agyHub=%v winAgy=%v headless=%v",
			okApp, okIDEApp, okAgyHub, okWinAgy, okHeadless)
	}
	if prioApp <= prioAgyHub {
		t.Errorf("expected Antigravity App priority (%d) > agy --hub priority (%d)", prioApp, prioAgyHub)
	}
	if prioApp <= prioWinAgy {
		t.Errorf("expected Antigravity App priority (%d) > Windows agy.exe --hub priority (%d)", prioApp, prioWinAgy)
	}
	if prioApp <= prioIDEApp {
		t.Errorf("expected Antigravity.app priority (%d) > Antigravity IDE.app priority (%d)", prioApp, prioIDEApp)
	}
	if prioAgyHub <= prioHeadless {
		t.Errorf("expected agy --hub priority (%d) > headless priority (%d)", prioAgyHub, prioHeadless)
	}

	// Empty/unreadable or unrelated recycled-PID cmdline must not be excluded and ranks below live processes.
	if ok, prio := ClassifyDaemonProcessCmdline(""); !ok || prio != 0 {
		t.Errorf("empty cmdline => (%v, %d), want (true, 0)", ok, prio)
	}
	if ok, prio := ClassifyDaemonProcessCmdline("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"); !ok || prio != 0 {
		t.Errorf("unrelated cmdline => (%v, %d), want (true, 0)", ok, prio)
	}

	t.Run("exclude_agy_hub_via_patterns", func(t *testing.T) {
		t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "agy --hub")
		if ok, _ := ClassifyDaemonProcessCmdline(agyHubCmd); ok {
			t.Errorf("expected agy --hub to be excluded by MGY_EXCLUDE_PROCESS_PATTERNS")
		}
		if ok, _ := ClassifyDaemonProcessCmdline(appCmd); !ok {
			t.Errorf("expected Antigravity App language_server to remain accepted")
		}
	})

	t.Run("exclude_headless", func(t *testing.T) {
		t.Setenv("MGY_EXCLUDE_HEADLESS", "1")
		if ok, _ := ClassifyDaemonProcessCmdline(headlessCmd); ok {
			t.Errorf("expected headless language_server to be excluded")
		}
		if ok, _ := ClassifyDaemonProcessCmdline(agyHubCmd + " --headless"); ok {
			t.Errorf("expected headless agy --hub to be excluded")
		}
		if ok, _ := ClassifyDaemonProcessCmdline(agyHubCmd); !ok {
			t.Errorf("expected non-headless agy --hub to remain accepted")
		}
	})

	t.Run("prefer_target_ide", func(t *testing.T) {
		t.Setenv("MGY_PREFER_TARGET", "ide")
		cliRemoteCmd := `/usr/local/bin/agy --csrf_token=5aacbcc0-cf40-4b94-8f17-986485a8d0d5 remote-control serve`
		_, pApp := ClassifyDaemonProcessCmdline(appCmd)
		_, pAgyHub := ClassifyDaemonProcessCmdline(agyHubCmd)
		_, pCLI := ClassifyDaemonProcessCmdline(cliRemoteCmd)
		if pAgyHub <= pApp {
			t.Errorf("under MGY_PREFER_TARGET=ide, expected agy --hub (%d) > Desktop App (%d)", pAgyHub, pApp)
		}
		if pAgyHub <= pCLI {
			t.Errorf("under MGY_PREFER_TARGET=ide, expected agy --hub (%d) > agy remote-control serve (%d)", pAgyHub, pCLI)
		}
	})

	t.Run("prefer_target_cli", func(t *testing.T) {
		t.Setenv("MGY_PREFER_TARGET", "cli")
		cliRemoteCmd := `/usr/local/bin/agy --csrf_token=5aacbcc0-cf40-4b94-8f17-986485a8d0d5 remote-control serve`
		cliCSRFCmd := `/usr/local/bin/agy --csrf_token=5aacbcc0-cf40-4b94-8f17-986485a8d0d5`
		cliServerCmd := `/usr/local/bin/agy server run`
		_, pApp := ClassifyDaemonProcessCmdline(appCmd)
		_, pAgyHub := ClassifyDaemonProcessCmdline(agyHubCmd)
		_, pCLIRemote := ClassifyDaemonProcessCmdline(cliRemoteCmd)
		_, pCLICSRF := ClassifyDaemonProcessCmdline(cliCSRFCmd)
		_, pCLIServer := ClassifyDaemonProcessCmdline(cliServerCmd)
		if pCLIRemote <= pApp || pCLICSRF <= pApp || pCLIServer <= pApp {
			t.Errorf("under MGY_PREFER_TARGET=cli, expected CLI priorities (remote=%d csrf=%d server=%d) > Desktop App (%d)", pCLIRemote, pCLICSRF, pCLIServer, pApp)
		}
		if pAgyHub >= pApp {
			t.Errorf("under MGY_PREFER_TARGET=cli, expected IDE agy --hub (%d) NOT boosted above Desktop App (%d)", pAgyHub, pApp)
		}
		if pCLIRemote <= pAgyHub {
			t.Errorf("under MGY_PREFER_TARGET=cli, expected agy remote-control serve (%d) > IDE agy --hub (%d)", pCLIRemote, pAgyHub)
		}
	})
}

func TestDaemonDiscoveryPrefersDesktopAppOverNewerAgyHub(t *testing.T) {
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")
	t.Setenv("MGY_PREFER_TARGET", "")

	tmpDir := t.TempDir()
	daemonDirOverride = tmpDir
	t.Cleanup(func() { daemonDirOverride = "" })

	baseTime := time.Now().Add(-2 * time.Minute)
	// App started earlier; IDE (agy --hub) started later and wrote a newer hub_*.json in the same dir.
	writeDaemonFile(t, tmpDir, "hub_app.json", 1001, 51001, "tok-app", "2.37.0", baseTime)
	writeDaemonFile(t, tmpDir, "hub_ide.json", 1002, 51002, "tok-ide", "2.36.0", baseTime.Add(30*time.Second))

	alive := map[int]bool{51001: true, 51002: true}
	insp := NewInspector(10 * time.Second)
	insp.lookupCmdlinesFn = func([]int) map[int]string {
		return map[int]string{
			1001: `/Applications/Antigravity.app/Contents/Resources/bin/language_server --standalone --subclient_type hub --override_ide_version 2.37.0 --app_data_dir antigravity --host_bridge_url=http://127.0.0.1:58001`,
			1002: `/Users/alice/.gemini/bin/agy --hub --hub-port=51002 --app_data_dir=antigravity --add-dir=/Users/alice/work`,
		}
	}
	insp.verifyPortFn = func(port int, csrf string) bool {
		return alive[port] && ((port == 51001 && csrf == "tok-app") || (port == 51002 && csrf == "tok-ide"))
	}

	got := insp.Scan()
	if got == nil || got.PID != 1001 || got.Port != 51001 {
		t.Fatalf("expected Desktop App (PID 1001, port 51001) to win over newer agy --hub, got %+v", got)
	}

	// If Desktop App exits, inspector must seamlessly fail over to IDE agy --hub with IsCLI=false.
	alive[51001] = false
	got2 := insp.Scan()
	if got2 == nil || got2.PID != 1002 || got2.Port != 51002 || got2.IsCLI {
		t.Fatalf("expected failover to agy --hub (PID 1002, port 51002, IsCLI=false) after App exits, got %+v", got2)
	}
}

func TestDaemonDiscoveryRespectsExcludeProcessPatternsAndHeadless(t *testing.T) {
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")
	t.Setenv("MGY_PREFER_TARGET", "")

	tmpDir := t.TempDir()
	daemonDirOverride = tmpDir
	t.Cleanup(func() { daemonDirOverride = "" })

	baseTime := time.Now().Add(-time.Minute)
	writeDaemonFile(t, tmpDir, "hub_ide.json", 2002, 52002, "tok-ide", "2.36.0", baseTime.Add(20*time.Second))

	alive := map[int]bool{52001: true, 52002: true, 52003: true}
	insp := NewInspector(10 * time.Second)
	insp.findCandidatesFn = func(context.Context) processScanResult {
		return processScanResult{Err: fmt.Errorf("no fallback")}
	}
	insp.lookupCmdlinesFn = func([]int) map[int]string {
		return map[int]string{
			2001: `/Applications/Antigravity.app/Contents/Resources/bin/language_server --standalone --subclient_type hub --host_bridge_url=http://127.0.0.1:58001`,
			2002: `/Users/alice/.gemini/bin/agy --hub --hub-port=52002 --app_data_dir=antigravity`,
			2003: `/usr/local/bin/language_server --standalone --headless --http_server_port=52003`,
		}
	}
	insp.verifyPortFn = func(port int, csrf string) bool {
		return alive[port]
	}

	// 1. Excluding "agy --hub" rejects the only daemon candidate on the fast path.
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "agy --hub")
	if got := insp.Scan(); got != nil {
		t.Fatalf("expected excluded agy --hub daemon to be skipped, got %+v", got)
	}

	// 2. Adding an unexcluded Desktop App succeeds; if App later dies, excluded agy --hub must NOT be picked.
	writeDaemonFile(t, tmpDir, "hub_app.json", 2001, 52001, "tok-app", "2.37.0", baseTime)
	got := insp.Scan()
	if got == nil || got.PID != 2001 || got.Port != 52001 {
		t.Fatalf("expected unexcluded Desktop App (PID 2001), got %+v", got)
	}
	alive[52001] = false
	if got := insp.Scan(); got != nil {
		t.Fatalf("expected nil rather than failing over to excluded agy --hub, got %+v", got)
	}

	// 3. Clearing exclusion lets inspector connect to agy --hub; re-applying exclusion at runtime evicts it.
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")
	alive[52001] = true
	// Connect to agy --hub while App is temporarily down.
	alive[52001] = false
	gotIDE := insp.Scan()
	if gotIDE == nil || gotIDE.PID != 2002 {
		t.Fatalf("expected connection to agy --hub when unexcluded, got %+v", gotIDE)
	}
	// Now App is back AND user excludes agy --hub -> must leave excluded current and switch to App.
	alive[52001] = true
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "agy --hub")
	gotSwitched := insp.Scan()
	if gotSwitched == nil || gotSwitched.PID != 2001 {
		t.Fatalf("expected runtime exclusion to switch away from PID 2002 to PID 2001, got %+v", gotSwitched)
	}

	// 4. MGY_EXCLUDE_HEADLESS=1 excludes headless daemon files even if newer.
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")
	t.Setenv("MGY_EXCLUDE_HEADLESS", "1")
	alive[52001] = false
	writeDaemonFile(t, tmpDir, "hub_headless.json", 2003, 52003, "tok-headless", "2.37.0", baseTime.Add(40*time.Second))
	gotNonHeadless := insp.Scan()
	if gotNonHeadless == nil || gotNonHeadless.PID != 2002 {
		t.Fatalf("expected headless daemon (PID 2003) to be excluded and agy --hub (PID 2002) selected, got %+v", gotNonHeadless)
	}
}

func TestDaemonDiscoveryStickinessAndPriorityUpgrade(t *testing.T) {
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")
	t.Setenv("MGY_PREFER_TARGET", "")

	tmpDir := t.TempDir()
	daemonDirOverride = tmpDir
	t.Cleanup(func() { daemonDirOverride = "" })

	baseTime := time.Now().Add(-3 * time.Minute)
	writeDaemonFile(t, tmpDir, "hub_app1.json", 3001, 53001, "tok-app1", "2.37.0", baseTime)

	alive := map[int]bool{53001: true, 53002: true, 53003: true}
	verifyCalls := make(map[int]int)
	insp := NewInspector(10 * time.Second)
	insp.lookupCmdlinesFn = func([]int) map[int]string {
		return map[int]string{
			3001: `/Applications/Antigravity.app/Contents/Resources/bin/language_server --standalone --subclient_type hub --host_bridge_url=http://127.0.0.1:58001`,
			3002: `/Users/alice/.gemini/bin/agy --hub --hub-port=53002 --app_data_dir=antigravity`,
			3003: `/Applications/Antigravity.app/Contents/Resources/bin/language_server --standalone --subclient_type hub --host_bridge_url=http://127.0.0.1:58003`,
		}
	}
	insp.verifyPortFn = func(port int, csrf string) bool {
		verifyCalls[port]++
		return alive[port]
	}

	// 1. Connect initially to Desktop App #1.
	got := insp.Scan()
	if got == nil || got.PID != 3001 || got.Port != 53001 {
		t.Fatalf("initial scan = %+v, want PID 3001", got)
	}

	var updates []InstanceInfo
	insp.OnUpdate(func(info InstanceInfo) {
		updates = append(updates, info)
	})

	// 2. User opens Antigravity IDE (newer hub_*.json, lower priority): must stick to App #1 without even probing IDE.
	writeDaemonFile(t, tmpDir, "hub_ide.json", 3002, 53002, "tok-ide", "2.36.0", baseTime.Add(time.Minute))
	got2 := insp.Scan()
	if got2 == nil || got2.PID != 3001 {
		t.Fatalf("after IDE starts, expected stickiness on PID 3001, got %+v", got2)
	}
	if len(updates) != 0 {
		t.Fatalf("expected 0 OnUpdate notifications when sticking, got %+v", updates)
	}
	if verifyCalls[53002] != 0 {
		t.Errorf("expected lower-priority IDE port 53002 not to be probed while App is healthy, got %d calls", verifyCalls[53002])
	}

	// 3. Another equal-priority Desktop App writes a newer hub_*.json: must STILL stick to healthy App #1.
	writeDaemonFile(t, tmpDir, "hub_app2.json", 3003, 53003, "tok-app2", "2.37.0", baseTime.Add(2*time.Minute))
	got3 := insp.Scan()
	if got3 == nil || got3.PID != 3001 {
		t.Fatalf("expected stickiness on PID 3001 against equal-priority newer hub_app2.json, got %+v", got3)
	}
	if len(updates) != 0 {
		t.Fatalf("expected 0 OnUpdate notifications against equal-priority peer, got %+v", updates)
	}

	// 4. When App #1 becomes unhealthy, inspector immediately fails over to App #2 (still preferring App #2 over IDE).
	alive[53001] = false
	got4 := insp.Scan()
	if got4 == nil || got4.PID != 3003 || got4.Port != 53003 {
		t.Fatalf("expected failover to PID 3003 after PID 3001 dies, got %+v", got4)
	}
	if len(updates) != 1 || updates[0].PID != 3003 {
		t.Fatalf("expected 1 OnUpdate notification for PID 3003, got %+v", updates)
	}

	// 5. Conversely, if inspector started on lower-priority IDE (when no App was running) and Desktop App
	//    later starts, inspector MUST upgrade to the strictly higher-priority Desktop App.
	alive[53003] = false
	gotIDE := insp.Scan()
	if gotIDE == nil || gotIDE.PID != 3002 {
		t.Fatalf("expected failover to IDE PID 3002 when no App is alive, got %+v", gotIDE)
	}
	alive[53001] = true
	gotUpgraded := insp.Scan()
	if gotUpgraded == nil || gotUpgraded.PID != 3001 {
		t.Fatalf("expected upgrade from IDE PID 3002 to higher-priority Desktop App PID 3001, got %+v", gotUpgraded)
	}
}

func TestFallbackDesktopNotHijackedByLowerPriorityAgyHubDaemon(t *testing.T) {
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")
	t.Setenv("MGY_PREFER_TARGET", "")

	tmpDir := t.TempDir()
	daemonDirOverride = tmpDir
	t.Cleanup(func() { daemonDirOverride = "" })

	writeDaemonFile(t, tmpDir, "hub_ide.json", 4002, 54002, "tok-ide", "2.36.0", time.Now())

	insp := NewInspector(10 * time.Second)
	insp.current = &InstanceInfo{
		PID:          4001,
		Port:         54001,
		CSRFToken:    "tok-app",
		DiscoveredAt: time.Now().Add(-time.Minute),
		IsHealthy:    true,
	}
	insp.lookupCmdlinesFn = func([]int) map[int]string {
		return map[int]string{
			4001: `/Applications/Antigravity.app/Contents/Resources/bin/language_server --standalone --host_bridge_url=http://127.0.0.1:58001`,
			4002: `/Users/alice/.gemini/bin/agy --hub --hub-port=54002 --app_data_dir=antigravity`,
		}
	}
	insp.verifyPortFn = func(port int, csrf string) bool {
		return port == 54001 || port == 54002
	}

	got := insp.Scan()
	if got == nil || got.PID != 4001 || got.Port != 54001 {
		t.Fatalf("expected healthy fallback Desktop App (PID 4001) not to be hijacked by lower-priority agy --hub daemon, got %+v", got)
	}

	// Once Desktop App writes its own daemon file, metadata upgrades in place without losing the connection.
	writeDaemonFile(t, tmpDir, "hub_app.json", 4001, 54001, "tok-app", "2.37.0", time.Now().Add(time.Second))
	got2 := insp.Scan()
	if got2 == nil || got2.PID != 4001 || got2.Version != "2.37.0" {
		t.Fatalf("expected in-place daemon metadata upgrade for PID 4001, got %+v", got2)
	}
}

func TestDaemonDiscoveryPreferTargetEnv(t *testing.T) {
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")

	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)

	desktopDir := filepath.Join(tmpHome, ".gemini", "antigravity", "daemon")
	cliDir := filepath.Join(tmpHome, ".gemini", "antigravity-cli", "daemon")
	if err := os.MkdirAll(desktopDir, 0700); err != nil {
		t.Fatalf("mkdir desktopDir: %v", err)
	}
	if err := os.MkdirAll(cliDir, 0700); err != nil {
		t.Fatalf("mkdir cliDir: %v", err)
	}

	now := time.Now()
	writeDaemonFile(t, desktopDir, "hub_app.json", 5001, 55001, "tok-app", "2.37.0", now)
	writeDaemonFile(t, desktopDir, "hub_ide.json", 5002, 55002, "tok-ide", "2.36.0", now.Add(-time.Second))
	writeDaemonFile(t, cliDir, "ls_cli.json", 5003, 55003, "tok-cli", "2.36.0", now.Add(-2*time.Second))

	mkInsp := func() *Inspector {
		insp := NewInspector(10 * time.Second)
		insp.lookupCmdlinesFn = func([]int) map[int]string {
			return map[int]string{
				5001: `/Applications/Antigravity.app/Contents/Resources/bin/language_server --standalone --subclient_type hub --host_bridge_url=http://127.0.0.1:58001`,
				5002: `/Users/alice/.gemini/bin/agy --hub --hub-port=55002 --app_data_dir=antigravity`,
				5003: `/usr/local/bin/agy remote-control serve`,
			}
		}
		insp.verifyPortFn = func(port int, csrf string) bool { return true }
		return insp
	}

	t.Run("prefer_ide", func(t *testing.T) {
		t.Setenv("MGY_PREFER_TARGET", "ide")
		got := mkInsp().Scan()
		if got == nil || got.PID != 5002 || got.IsCLI {
			t.Fatalf("MGY_PREFER_TARGET=ide => %+v, want PID 5002 with IsCLI=false", got)
		}
	})

	t.Run("prefer_cli", func(t *testing.T) {
		t.Setenv("MGY_PREFER_TARGET", "cli")
		got := mkInsp().Scan()
		if got == nil || got.PID != 5003 || !got.IsCLI {
			t.Fatalf("MGY_PREFER_TARGET=cli => %+v, want PID 5003 with IsCLI=true", got)
		}
	})

	t.Run("prefer_app", func(t *testing.T) {
		t.Setenv("MGY_PREFER_TARGET", "app")
		got := mkInsp().Scan()
		if got == nil || got.PID != 5001 || got.IsCLI {
			t.Fatalf("MGY_PREFER_TARGET=app => %+v, want PID 5001 with IsCLI=false", got)
		}
	})
}

func TestParseWindowsProcessCandidates_AgyHubVsCLIAndElevatedFallback(t *testing.T) {
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")
	t.Setenv("MGY_PREFER_TARGET", "")

	payload, err := json.Marshal([]winProcessInfo{
		{
			ProcessID:   100,
			Name:        "Antigravity.exe",
			CommandLine: `"C:\Users\dev\AppData\Local\Programs\Antigravity\Antigravity.exe"`,
		},
		{
			ProcessID:   101,
			Name:        "agy.exe",
			CommandLine: `"C:\Users\dev\.gemini\bin\agy.exe" --hub --csrf_token=11111111-1111-4111-8111-111111111111 --app_data_dir=antigravity`,
		},
		{
			ProcessID:   102,
			Name:        "agy.exe",
			CommandLine: `"C:\Users\dev\.local\bin\agy.exe" --csrf_token=22222222-2222-4222-8222-222222222222 remote-control serve`,
		},
		{
			ProcessID:   103,
			Name:        "agy.exe",
			CommandLine: `"C:\Users\dev\.local\bin\agy.exe" --csrf_token=33333333-3333-4333-8333-333333333333`,
		},
		{
			ProcessID:   104,
			Name:        "agy.exe",
			CommandLine: `"C:\Users\dev\.local\bin\agy.exe" server run`,
		},
		{
			ProcessID:   105,
			Name:        "language_server_windows_x64.exe",
			CommandLine: `"C:\Users\dev\AppData\Local\Programs\Antigravity\resources\bin\language_server_windows_x64.exe" --csrf_token=44444444-4444-4444-8444-444444444444`,
		},
		{
			ProcessID:   106,
			Name:        "agy.exe",
			CommandLine: "", // UAC elevated: CommandLine hidden, falls back to basename safely
		},
		{
			ProcessID:   107,
			Name:        "language_server_windows_x64.exe",
			CommandLine: "", // UAC elevated LS
		},
	})
	if err != nil {
		t.Fatalf("marshal winProcessInfo: %v", err)
	}

	res := parseWindowsProcessCandidates(payload)
	if res.Err != nil {
		t.Fatalf("parseWindowsProcessCandidates err = %v", res.Err)
	}
	if !res.AppRunning || !res.AccessDenied {
		t.Fatalf("expected AppRunning=true and AccessDenied=true, got %+v", res)
	}

	byPID := make(map[int]processCandidate, len(res.Candidates))
	for _, c := range res.Candidates {
		byPID[c.PID] = c
	}

	want := map[int]struct {
		isCLI    bool
		minPrio  int
		maxPrio  int
		hasToken bool
	}{
		101: {isCLI: false, minPrio: 1, maxPrio: 10, hasToken: true},  // agy.exe --hub -> IDE, not CLI
		102: {isCLI: true, minPrio: 1, maxPrio: 10, hasToken: true},   // agy.exe remote-control serve -> CLI
		103: {isCLI: true, minPrio: 1, maxPrio: 10, hasToken: true},   // agy.exe --csrf_token -> CLI
		104: {isCLI: true, minPrio: 1, maxPrio: 10, hasToken: false},  // agy.exe server run -> CLI
		105: {isCLI: false, minPrio: 1, maxPrio: 15, hasToken: true},  // language_server -> Desktop
		106: {isCLI: true, minPrio: 0, maxPrio: 0, hasToken: false},   // elevated agy.exe fallback
		107: {isCLI: false, minPrio: 0, maxPrio: 0, hasToken: false},  // elevated language_server fallback
	}
	for pid, exp := range want {
		cand, ok := byPID[pid]
		if !ok {
			t.Fatalf("missing candidate PID %d in %+v", pid, res.Candidates)
		}
		if cand.IsCLI != exp.isCLI {
			t.Errorf("PID %d IsCLI = %v, want %v", pid, cand.IsCLI, exp.isCLI)
		}
		if cand.Priority < exp.minPrio || cand.Priority > exp.maxPrio {
			t.Errorf("PID %d Priority = %d, want [%d,%d]", pid, cand.Priority, exp.minPrio, exp.maxPrio)
		}
		if (cand.CSRFToken != "") != exp.hasToken {
			t.Errorf("PID %d CSRFToken=%q hasToken=%v, want %v", pid, cand.CSRFToken, cand.CSRFToken != "", exp.hasToken)
		}
	}
}

func TestScanCooldownAndBackoff_MarkDeadCurrentInstanceUnhealthy(t *testing.T) {
	setupEnv := func(t *testing.T) (string, string) {
		t.Helper()
		tmpHome := t.TempDir()
		t.Setenv("HOME", tmpHome)
		t.Setenv("USERPROFILE", tmpHome)
		t.Setenv("MGY_STRICT_DATA_DIR", "")
		t.Setenv("MGY_PROFILE", "")
		t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
		t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
		t.Setenv("MGY_DISCOVERY_SCOPE", "desktop")
		daemonDir := filepath.Join(tmpHome, ".gemini", "antigravity", "daemon")
		if err := os.MkdirAll(daemonDir, 0o700); err != nil {
			t.Fatalf("mkdir daemonDir: %v", err)
		}
		return tmpHome, daemonDir
	}

	t.Run("ForceScan within cooldown clears zombie healthy state and notifies disconnect", func(t *testing.T) {
		_, daemonDir := setupEnv(t)

		insp := NewInspector(10 * time.Second)
		insp.forceScanCooldown = 5 * time.Second
		insp.lookupCmdlinesFn = func([]int) map[int]string {
			return map[int]string{
				7001: `/Applications/Antigravity.app/Contents/Resources/bin/language_server --standalone --subclient_type hub`,
			}
		}

		endpointHealthy := false
		insp.verifyPortFn = func(port int, csrf string) bool {
			return endpointHealthy && port == 57001 && csrf == "tok-cool"
		}
		procScanCalls := 0
		insp.findCandidatesFn = func(context.Context) processScanResult {
			procScanCalls++
			return processScanResult{}
		}

		var disconnects []InstanceInfo
		insp.OnUpdate(func(info InstanceInfo) {
			if !info.IsHealthy {
				disconnects = append(disconnects, info)
			}
		})

		// 1. Initial ForceScan runs full process scan and arms lastForceScanAt cooldown.
		if got := insp.ForceScan(); got != nil {
			t.Fatalf("initial ForceScan = %+v, want nil", got)
		}
		if procScanCalls != 1 {
			t.Fatalf("expected 1 initial process scan, got %d", procScanCalls)
		}

		// 2. Instance comes online via daemon fast path (does not clear lastForceScanAt).
		endpointHealthy = true
		writeDaemonFile(t, daemonDir, "hub_cool.json", 7001, 57001, "tok-cool", "2.42.0", time.Now())
		if got := insp.ForceScan(); got == nil || !got.IsHealthy || got.Port != 57001 {
			t.Fatalf("expected daemon fast-path discovery on port 57001, got %+v", got)
		}

		// 3. Instance dies immediately; ForceScan within cooldown skips OS process scan
		//    but MUST still mark the dead current instance unhealthy and emit disconnect.
		endpointHealthy = false
		if got := insp.ForceScan(); got != nil {
			t.Fatalf("ForceScan after disconnect = %+v, want nil", got)
		}
		if procScanCalls != 1 {
			t.Fatalf("expected cooldown to skip expensive process scan (calls=1), got %d", procScanCalls)
		}
		if cur := insp.Current(); cur == nil || cur.IsHealthy {
			t.Fatalf("dead instance remained healthy during ForceScan cooldown: %+v", cur)
		}
		if len(disconnects) != 1 || disconnects[0].Port != 57001 {
			t.Fatalf("expected 1 disconnect OnUpdate notification for port 57001, got %+v", disconnects)
		}
	})

	t.Run("Scan within backoff clears zombie healthy state without overriding failure reason when already unhealthy", func(t *testing.T) {
		setupEnv(t)

		insp := NewInspector(10 * time.Second)
		insp.lookupCmdlinesFn = func([]int) map[int]string { return nil }
		insp.verifyPortFn = func(int, string) bool { return false }
		procScanCalls := 0
		insp.findCandidatesFn = func(context.Context) processScanResult {
			procScanCalls++
			return processScanResult{}
		}

		var disconnects int
		insp.OnUpdate(func(info InstanceInfo) {
			if !info.IsHealthy {
				disconnects++
			}
		})

		insp.update(&InstanceInfo{PID: 7002, Port: 57002, CSRFToken: "tok-bk", IsHealthy: true})
		insp.failedScanMu.Lock()
		insp.failedBackoff = 30 * time.Second
		insp.failedScanAt = time.Now()
		insp.failedScanMu.Unlock()

		if got := insp.Scan(); got != nil {
			t.Fatalf("Scan after disconnect = %+v, want nil", got)
		}
		if procScanCalls != 0 {
			t.Fatalf("expected backoff to skip expensive process scan, got %d calls", procScanCalls)
		}
		if cur := insp.Current(); cur == nil || cur.IsHealthy {
			t.Fatalf("dead instance remained healthy during Scan backoff: %+v", cur)
		}
		if disconnects != 1 {
			t.Fatalf("expected 1 disconnect notification, got %d", disconnects)
		}

		// Subsequent scan while already unhealthy & in backoff must preserve custom failure reason.
		insp.mu.Lock()
		insp.lastFailureReason = ReasonLSNotReady
		insp.mu.Unlock()
		if got := insp.Scan(); got != nil {
			t.Fatalf("repeat Scan = %+v, want nil", got)
		}
		if gotReason := insp.LastFailureReason(); gotReason != ReasonLSNotReady {
			t.Fatalf("already-unhealthy backoff scan overwrote LastFailureReason=%q, want %q", gotReason, ReasonLSNotReady)
		}
	})
}

func TestInspectorSkipsCmdlineLookupOnUnreachablePreviousPID(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MGY_PREFER_TARGET", "cli")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")

	oldOverride := daemonDirOverride
	daemonDirOverride = filepath.Join(tmpHome, "empty-daemon")
	defer func() { daemonDirOverride = oldOverride }()

	var lookedUpPIDs []int
	insp := NewInspector(5 * time.Second)
	insp.forceScanCooldown = 0
	insp.lookupCmdlinesFn = func(pids []int) map[int]string {
		lookedUpPIDs = append(lookedUpPIDs, pids...)
		return nil
	}
	insp.findCandidatesFn = func(context.Context) processScanResult { return processScanResult{} }
	insp.findPortsFn = func(_ context.Context, pid int) ([]int, error) {
		if pid == 8202 {
			return []int{58202}, nil
		}
		return nil, nil
	}
	insp.verifyPortFn = func(port int, token string) bool {
		return port == 58202 && token == "tok-new"
	}

	// Simulate stale connection to stopped PID 8201 and replacement managed PID 8202.
	insp.update(&InstanceInfo{PID: 8201, Port: 58201, CSRFToken: "tok-old", IsHealthy: true, IsCLI: true})
	insp.SetManagedCandidateProvider(func() *ManagedCandidate {
		return &ManagedCandidate{PID: 8202, CSRFToken: "tok-new", IsCLI: true}
	})

	got := insp.ForceScan()
	if got == nil || !got.IsHealthy || got.PID != 8202 || got.Port != 58202 {
		t.Fatalf("ForceScan() = %+v, want healthy PID 8202 on port 58202", got)
	}
	if len(lookedUpPIDs) != 0 {
		t.Fatalf("expected ForceScan to skip expensive lookupCmdlines for unreachable PID 8201, got lookups %v", lookedUpPIDs)
	}
}




