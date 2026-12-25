package inspector

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestScopedInspector_DaemonDiscoverySeparatesDesktopAndCLI(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	t.Setenv("MGY_PREFER_TARGET", "cli") // even with CLI preferred, desktop-scoped inspector must still choose desktop

	desktopDaemonDir := filepath.Join(tmpHome, ".gemini", "antigravity", "daemon")
	cliDaemonDir := filepath.Join(tmpHome, ".gemini", "antigravity-cli", "daemon")
	if err := os.MkdirAll(desktopDaemonDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cliDaemonDir, 0o700); err != nil {
		t.Fatal(err)
	}

	writeDaemon := func(dir, name string, info daemonDiscoveryInfo) {
		raw, err := json.Marshal(info)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	writeDaemon(desktopDaemonDir, "hub_desktop.json", daemonDiscoveryInfo{
		PID:       4101,
		HTTPSPort: 54101,
		CSRFToken: "desktop-csrf",
		LSVersion: "2.39.0",
	})
	writeDaemon(cliDaemonDir, "hub_cli.json", daemonDiscoveryInfo{
		PID:       4202,
		HTTPSPort: 54202,
		CSRFToken: "cli-csrf",
		LSVersion: "1.5.26",
	})

	cmdlines := map[int]string{
		4101: "/Applications/Antigravity.app/Contents/Resources/app/extensions/antigravity/bin/language_server_macos_arm --csrf_token=desktop-csrf",
		4202: "/usr/local/bin/agy --csrf_token=cli-csrf remote-control serve",
	}

	desktopInsp := NewScopedInspector(time.Hour, ScopeDesktopOnly)
	desktopInsp.lookupCmdlinesFn = func(_ []int) map[int]string { return cmdlines }
	desktopInsp.verifyPortFn = func(port int, token string) bool {
		return port == 54101 && token == "desktop-csrf"
	}
	desktopInsp.findCandidatesFn = func(context.Context) processScanResult { return processScanResult{} }

	cliInsp := NewScopedInspector(time.Hour, ScopeCLIOnly)
	cliInsp.lookupCmdlinesFn = func(_ []int) map[int]string { return cmdlines }
	cliInsp.verifyPortFn = func(port int, token string) bool {
		return port == 54202 && token == "cli-csrf"
	}
	cliInsp.findCandidatesFn = func(context.Context) processScanResult { return processScanResult{} }

	dInfo := desktopInsp.Scan()
	if dInfo == nil || !dInfo.IsHealthy || dInfo.PID != 4101 || dInfo.Port != 54101 || dInfo.IsCLI {
		t.Fatalf("desktop inspector got %+v, want PID 4101 desktop", dInfo)
	}
	if dInfo.AppDataDir != filepath.Join(tmpHome, ".gemini", "antigravity") {
		t.Fatalf("desktop AppDataDir = %q, want desktop dir", dInfo.AppDataDir)
	}

	cInfo := cliInsp.Scan()
	if cInfo == nil || !cInfo.IsHealthy || cInfo.PID != 4202 || cInfo.Port != 54202 || !cInfo.IsCLI {
		t.Fatalf("cli inspector got %+v, want PID 4202 cli", cInfo)
	}
	if cInfo.AppDataDir != filepath.Join(tmpHome, ".gemini", "antigravity-cli") {
		t.Fatalf("cli AppDataDir = %q, want cli dir", cInfo.AppDataDir)
	}
}

func TestScopedInspector_ProcessFallbackAndDiagnosticsIsolation(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	t.Setenv("MGY_UPSTREAM_CSRF_TOKEN", "")

	// Only CLI (missing CSRF) + Desktop app running (LS not ready yet)
	desktopInsp := NewScopedInspector(time.Hour, ScopeDesktopOnly)
	desktopInsp.findCandidatesFn = func(context.Context) processScanResult {
		return processScanResult{
			AppRunning: true,
			Candidates: []processCandidate{
				{PID: 5201, CSRFToken: "", Priority: 3, IsCLI: true},
			},
		}
	}
	desktopInsp.findPortsFn = func(_ context.Context, pid int) ([]int, error) {
		return []int{55201}, nil
	}
	desktopInsp.verifyPortFn = func(int, string) bool { return false }

	if got := desktopInsp.Scan(); got != nil {
		t.Fatalf("desktop inspector should not connect to CLI candidate, got %+v", got)
	}
	if got := desktopInsp.LastFailureReason(); got != ReasonLSNotReady {
		t.Fatalf("desktop failure reason = %q, want %q", got, ReasonLSNotReady)
	}
	if pids := desktopInsp.ExternalCLIMissingCSRFPIDs(); len(pids) != 0 {
		t.Fatalf("desktop inspector should not record CLI missing-CSRF PIDs, got %v", pids)
	}

	// CLI inspector sees missing CSRF on CLI and ignores desktop AppRunning
	cliInsp := NewScopedInspector(time.Hour, ScopeCLIOnly)
	cliInsp.findCandidatesFn = func(context.Context) processScanResult {
		return processScanResult{
			AppRunning: true,
			Candidates: []processCandidate{
				{PID: 5101, CSRFToken: "desk-tok", Priority: 6, IsCLI: false},
				{PID: 5201, CSRFToken: "", Priority: 3, IsCLI: true},
			},
		}
	}
	cliInsp.findPortsFn = func(_ context.Context, pid int) ([]int, error) {
		if pid == 5101 {
			return []int{55101}, nil
		}
		return []int{55201}, nil
	}
	cliInsp.verifyPortFn = func(port int, token string) bool {
		return port == 55101 && token == "desk-tok"
	}

	if got := cliInsp.Scan(); got != nil {
		t.Fatalf("cli inspector should not connect to Desktop candidate, got %+v", got)
	}
	if got := cliInsp.LastFailureReason(); got != ReasonCLIMissingCSRF {
		t.Fatalf("cli failure reason = %q, want %q", got, ReasonCLIMissingCSRF)
	}
	if pids := cliInsp.ExternalCLIMissingCSRFPIDs(); len(pids) != 1 || pids[0] != 5201 {
		t.Fatalf("cli missing-CSRF PIDs = %v, want [5201]", pids)
	}
}

func TestScopedInspector_ManagedCLICandidateIgnoredByDesktopScope(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")

	mc := &ManagedCandidate{
		PID:        6301,
		CSRFToken:  "managed-cli-tok",
		AppDataDir: filepath.Join(tmpHome, ".gemini", "antigravity-cli"),
		IsCLI:      true,
	}

	desktopInsp := NewScopedInspector(time.Hour, ScopeDesktopOnly)
	desktopInsp.SetManagedCandidateProvider(func() *ManagedCandidate { return mc })
	desktopInsp.findPortsFn = func(_ context.Context, pid int) ([]int, error) { return []int{56301}, nil }
	desktopInsp.verifyPortFn = func(port int, token string) bool { return port == 56301 && token == "managed-cli-tok" }
	desktopInsp.findCandidatesFn = func(context.Context) processScanResult { return processScanResult{} }

	if got := desktopInsp.Scan(); got != nil {
		t.Fatalf("desktop inspector must ignore managed CLI candidate, got %+v", got)
	}

	cliInsp := NewScopedInspector(time.Hour, ScopeCLIOnly)
	cliInsp.SetManagedCandidateProvider(func() *ManagedCandidate { return mc })
	cliInsp.findPortsFn = func(_ context.Context, pid int) ([]int, error) { return []int{56301}, nil }
	cliInsp.verifyPortFn = func(port int, token string) bool { return port == 56301 && token == "managed-cli-tok" }
	cliInsp.findCandidatesFn = func(context.Context) processScanResult { return processScanResult{} }

	got := cliInsp.Scan()
	if got == nil || !got.IsHealthy || got.PID != 6301 || !got.IsCLI {
		t.Fatalf("cli inspector should connect to managed CLI candidate, got %+v", got)
	}
}

func TestScopedInspector_DaemonDiscoverySeparatesIDEHubAndCLI(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	t.Setenv("MGY_PREFER_TARGET", "")
	clearDaemonDiscoveryFileCache()

	desktopDaemonDir := filepath.Join(tmpHome, ".gemini", "antigravity", "daemon")
	cliDaemonDir := filepath.Join(tmpHome, ".gemini", "antigravity-cli", "daemon")
	if err := os.MkdirAll(desktopDaemonDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cliDaemonDir, 0o700); err != nil {
		t.Fatal(err)
	}

	writeDaemon := func(dir, name string, info daemonDiscoveryInfo) {
		raw, err := json.Marshal(info)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	writeDaemon(desktopDaemonDir, "hub_ide.json", daemonDiscoveryInfo{
		PID:       4301,
		HTTPSPort: 54301,
		CSRFToken: "ide-hub-csrf",
		LSVersion: "2.41.0",
	})
	writeDaemon(cliDaemonDir, "ls_cli.json", daemonDiscoveryInfo{
		PID:       4302,
		HTTPSPort: 54302,
		CSRFToken: "cli-csrf",
		LSVersion: "1.6.0",
	})

	cmdlines := map[int]string{
		4301: `"/Users/alice/.gemini/bin/agy" --hub --hub-port=54301 --app_data_dir=antigravity`,
		4302: `/usr/local/bin/agy --csrf_token=cli-csrf remote-control serve`,
	}

	desktopInsp := NewScopedInspector(time.Hour, ScopeDesktopOnly)
	desktopInsp.lookupCmdlinesFn = func(_ []int) map[int]string { return cmdlines }
	desktopInsp.verifyPortFn = func(port int, token string) bool {
		return port == 54301 && token == "ide-hub-csrf"
	}
	desktopInsp.findCandidatesFn = func(context.Context) processScanResult { return processScanResult{} }

	dInfo := desktopInsp.Scan()
	if dInfo == nil || !dInfo.IsHealthy || dInfo.PID != 4301 || dInfo.Port != 54301 || dInfo.IsCLI {
		t.Fatalf("ScopeDesktopOnly must accept IDE agy --hub with IsCLI=false, got %+v", dInfo)
	}
	// Re-scan must retain the healthy agy --hub instance without evicting it on currCmdline scope check.
	dInfo2 := desktopInsp.Scan()
	if dInfo2 == nil || !dInfo2.IsHealthy || dInfo2.PID != 4301 || dInfo2.IsCLI {
		t.Fatalf("ScopeDesktopOnly re-scan evicted healthy IDE agy --hub: %+v", dInfo2)
	}

	// ScopeCLIOnly must ignore IDE agy --hub and connect only to real CLI.
	cliAlive := true
	cliInsp := NewScopedInspector(time.Hour, ScopeCLIOnly)
	cliInsp.lookupCmdlinesFn = func(_ []int) map[int]string { return cmdlines }
	cliInsp.verifyPortFn = func(port int, token string) bool {
		if port == 54301 && token == "ide-hub-csrf" {
			return true
		}
		return cliAlive && port == 54302 && token == "cli-csrf"
	}
	cliInsp.findCandidatesFn = func(context.Context) processScanResult { return processScanResult{} }

	cInfo := cliInsp.Scan()
	if cInfo == nil || !cInfo.IsHealthy || cInfo.PID != 4302 || !cInfo.IsCLI {
		t.Fatalf("ScopeCLIOnly got %+v, want PID 4302 IsCLI=true", cInfo)
	}

	// If real CLI stops, ScopeCLIOnly must NOT fall back to IDE agy --hub.
	cliAlive = false
	if cInfo2 := cliInsp.ForceScan(); cInfo2 != nil {
		t.Fatalf("ScopeCLIOnly must not connect to IDE agy --hub when CLI is down, got %+v", cInfo2)
	}
}
