package inspector

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"antigravity-mobile/internal/testutil"
)

func TestDaemonDiscoveryDirsStrictProfilePinning(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	profileAGDir := filepath.Join(tmpHome, ".antigravity-profiles", "work", "home", ".gemini", "antigravity")

	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", profileAGDir)
	t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	t.Setenv("MGY_PROFILE", "work")
	t.Setenv("MULTIGRAVITY_PROFILE", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_STRICT_DATA_DIR", "")

	dirs := DaemonDiscoveryDirsForScope(ScopeAny)
	want := filepath.Join(profileAGDir, "daemon")
	if len(dirs) != 1 || dirs[0] != want {
		t.Fatalf("DaemonDiscoveryDirsForScope(ScopeAny) = %v, want [%q]", dirs, want)
	}

	// When ScopeCLIOnly is requested against a Desktop profile dir, strict pinning must return nil
	// rather than leaking into ~/.gemini/antigravity-cli/daemon.
	if cliDirs := DaemonDiscoveryDirsForScope(ScopeCLIOnly); len(cliDirs) != 0 {
		t.Fatalf("DaemonDiscoveryDirsForScope(ScopeCLIOnly) = %v, want empty", cliDirs)
	}
}

func TestInspectorStrictPinningDoesNotHijackOtherAccountProcess(t *testing.T) {
	tmpHome := testutil.TempHome(t)

	// Default account has a live daemon file under ~/.gemini/antigravity/daemon.
	defaultDaemonDir := filepath.Join(tmpHome, ".gemini", "antigravity", "daemon")
	if err := os.MkdirAll(defaultDaemonDir, 0o700); err != nil {
		t.Fatalf("mkdir default daemon dir: %v", err)
	}
	defaultPayload, _ := json.Marshal(daemonDiscoveryInfo{
		PID:       1111,
		HTTPSPort: 41111,
		CSRFToken: "default-token",
		LSVersion: "2.39.0",
	})
	if err := os.WriteFile(filepath.Join(defaultDaemonDir, "hub_default.json"), defaultPayload, 0o600); err != nil {
		t.Fatalf("write default daemon file: %v", err)
	}

	// Work profile is currently stopped (empty daemon dir).
	workAGDir := filepath.Join(tmpHome, ".antigravity-profiles", "work", "home", ".gemini", "antigravity")
	if err := os.MkdirAll(filepath.Join(workAGDir, "daemon"), 0o700); err != nil {
		t.Fatalf("mkdir work daemon dir: %v", err)
	}

	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", workAGDir)
	t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	t.Setenv("MGY_PROFILE", "work")
	t.Setenv("MULTIGRAVITY_PROFILE", "")

	procScanCalled := false
	ins := NewInspector(5 * time.Second)
	ins.lookupCmdlinesFn = func(pids []int) map[int]string {
		return map[int]string{
			1111: "/Applications/Antigravity.app/Contents/Resources/bin/language_server --standalone --subclient_type hub",
			2222: "/Users/test/Runtimes.noindex/Antigravity work.app/Contents/Resources/bin/language_server --standalone --subclient_type hub",
		}
	}
	ins.findCandidatesFn = func(context.Context) processScanResult {
		procScanCalled = true
		return processScanResult{
			AppRunning: true,
			Candidates: []processCandidate{
				{PID: 1111, CSRFToken: "default-token", Priority: 4},
			},
		}
	}
	ins.findPortsFn = func(context.Context, int) ([]int, error) {
		return []int{41111}, nil
	}
	ins.verifyPortFn = func(port int, token string) bool {
		return (port == 41111 && token == "default-token") || (port == 42222 && token == "work-token")
	}

	// While work profile has no daemon file, Scan must NOT hijack default account (PID 1111)
	// and must NOT invoke the unscoped OS process scan.
	if got := ins.Scan(); got != nil {
		t.Fatalf("expected nil when pinned profile is stopped, got PID=%d Port=%d", got.PID, got.Port)
	}
	if procScanCalled {
		t.Fatalf("expected unscoped process scan to be skipped under strict profile pinning")
	}
	if reason := ins.LastFailureReason(); reason != ReasonAntigravityNotRunning {
		t.Fatalf("LastFailureReason() = %q, want %q", reason, ReasonAntigravityNotRunning)
	}

	// Once work profile writes its own daemon file, ForceScan immediately attaches to work (PID 2222).
	workPayload, _ := json.Marshal(daemonDiscoveryInfo{
		PID:       2222,
		HTTPSPort: 42222,
		CSRFToken: "work-token",
		LSVersion: "2.39.0",
	})
	if err := os.WriteFile(filepath.Join(workAGDir, "daemon", "hub_work.json"), workPayload, 0o600); err != nil {
		t.Fatalf("write work daemon file: %v", err)
	}
	ins.ResetBackoff()
	got := ins.ForceScan()
	if got == nil {
		t.Fatalf("expected work profile instance to be discovered, got nil")
	}
	if got.PID != 2222 || got.Port != 42222 || got.AppDataDir != workAGDir {
		t.Fatalf("unexpected work instance: PID=%d Port=%d AppDataDir=%q", got.PID, got.Port, got.AppDataDir)
	}
}

func TestInspectorStrictProfileFailClosedWithoutExplicitDataDir(t *testing.T) {
	tmpHome := testutil.TempHome(t)

	// Primary account has a live daemon file under ~/.gemini/antigravity/daemon.
	defaultDaemonDir := filepath.Join(tmpHome, ".gemini", "antigravity", "daemon")
	if err := os.MkdirAll(defaultDaemonDir, 0o700); err != nil {
		t.Fatalf("mkdir default daemon dir: %v", err)
	}
	defaultPayload, _ := json.Marshal(daemonDiscoveryInfo{
		PID:       1111,
		HTTPSPort: 41111,
		CSRFToken: "default-token",
		LSVersion: "2.39.0",
	})
	if err := os.WriteFile(filepath.Join(defaultDaemonDir, "hub_default.json"), defaultPayload, 0o600); err != nil {
		t.Fatalf("write default daemon file: %v", err)
	}

	// Profile is active (e.g. typo or non-ParaGravity setup) with NO MGY_ANTIGRAVITY_DATA_DIR resolved.
	t.Setenv("MGY_PROFILE", "wrk")
	t.Setenv("MULTIGRAVITY_PROFILE", "")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_STRICT_DATA_DIR", "")

	if dirs := DaemonDiscoveryDirsForScope(ScopeAny); len(dirs) != 0 {
		t.Fatalf("DaemonDiscoveryDirsForScope(ScopeAny) without explicit dir = %v, want empty (fail-closed)", dirs)
	}

	procScanCalled := false
	ins := NewInspector(5 * time.Second)
	ins.SetManagedCandidateProvider(func() *ManagedCandidate {
		return &ManagedCandidate{
			PID:        3333,
			CSRFToken:  "cli-token",
			AppDataDir: filepath.Join(tmpHome, ".gemini", "antigravity-cli"),
			IsCLI:      true,
		}
	})
	ins.findCandidatesFn = func(context.Context) processScanResult {
		procScanCalled = true
		return processScanResult{
			AppRunning: true,
			Candidates: []processCandidate{
				{PID: 1111, CSRFToken: "default-token", Priority: 4},
			},
		}
	}
	ins.findPortsFn = func(context.Context, int) ([]int, error) {
		return []int{41111, 43333}, nil
	}
	ins.verifyPortFn = func(port int, token string) bool {
		return true
	}

	if got := ins.Scan(); got != nil {
		t.Fatalf("expected fail-closed nil when profile has no explicit data dir, got PID=%d Port=%d", got.PID, got.Port)
	}
	if procScanCalled {
		t.Fatalf("expected unscoped OS process scan to be skipped when profile has no explicit data dir")
	}
	if pids := ins.RefreshExternalCLIMissingCSRFPIDs(0); len(pids) != 0 || procScanCalled {
		t.Fatalf("expected RefreshExternalCLIMissingCSRFPIDs to skip unscoped scan under strict pinning, got %v (called=%v)", pids, procScanCalled)
	}
}

func TestDesktopLauncherBlockedInStrictProfileMode(t *testing.T) {
	t.Setenv("MGY_PROFILE", "work")
	t.Setenv("MULTIGRAVITY_PROFILE", "")
	t.Setenv("MGY_DESKTOP_APP_PATH", "")
	t.Setenv("MULTIGRAVITY_DESKTOP_APP_PATH", "")
	t.Cleanup(SetProfileLauncherSearchDirsForTest([]string{t.TempDir()}))

	capInfo := ProbeDesktopLaunchCapability()
	if capInfo.CanLaunch || capInfo.Reason != LaunchReasonProfileIsolated {
		t.Fatalf("ProbeDesktopLaunchCapability() = %+v, want CanLaunch=false Reason=%q", capInfo, LaunchReasonProfileIsolated)
	}
	if err := LaunchDesktopApp(DesktopLaunchOptions{}); !errors.Is(err, ErrDesktopProfileIsolated) {
		t.Fatalf("LaunchDesktopApp() err = %v, want ErrDesktopProfileIsolated", err)
	}
}
