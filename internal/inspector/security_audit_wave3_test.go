package inspector

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

type hungWaitManagedProc struct {
	pid     int
	stopped chan struct{}
	once    sync.Once
	release chan struct{}
}

func (p *hungWaitManagedProc) PID() int { return p.pid }
func (p *hungWaitManagedProc) Wait() error {
	<-p.release
	return nil
}
func (p *hungWaitManagedProc) Stop(time.Duration) error {
	p.once.Do(func() { close(p.stopped) })
	return nil
}
func (p *hungWaitManagedProc) RecentOutput() string { return "" }

func TestDiscoverDaemonCandidates_RejectsSymlinkOversizeAndInvalidPort(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	daemonDir := filepath.Join(home, ".gemini", "antigravity", "daemon")
	if err := os.MkdirAll(daemonDir, 0700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	pid := os.Getpid()
	validJSON, _ := json.Marshal(daemonDiscoveryInfo{
		PID:       pid,
		HTTPSPort: 41234,
		CSRFToken: "csrf-valid-token",
	})
	badPortJSON, _ := json.Marshal(daemonDiscoveryInfo{
		PID:       pid,
		HTTPSPort: 70000,
		CSRFToken: "csrf-bad-port",
	})

	// 1. Oversized file (>64 KiB) must be skipped.
	oversizePath := filepath.Join(daemonDir, "ls_oversize.json")
	oversizePad := strings.Repeat(" ", 70*1024)
	if err := os.WriteFile(oversizePath, append(validJSON, []byte(oversizePad)...), 0600); err != nil {
		t.Fatalf("write oversize: %v", err)
	}

	// 2. Invalid port (>65535) must be skipped.
	badPortPath := filepath.Join(daemonDir, "ls_badport.json")
	if err := os.WriteFile(badPortPath, badPortJSON, 0600); err != nil {
		t.Fatalf("write badport: %v", err)
	}

	// 3. Symlink to an external valid file must be skipped via os.Lstat + IsRegular.
	outsideTarget := filepath.Join(home, "outside.json")
	outsideJSON, _ := json.Marshal(daemonDiscoveryInfo{
		PID:       pid,
		HTTPSPort: 41235,
		CSRFToken: "csrf-symlink-token",
	})
	if err := os.WriteFile(outsideTarget, outsideJSON, 0600); err != nil {
		t.Fatalf("write outside target: %v", err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(outsideTarget, filepath.Join(daemonDir, "ls_symlink.json")); err != nil {
			t.Fatalf("Symlink: %v", err)
		}
	}

	// 4. Valid regular file must be accepted.
	validPath := filepath.Join(daemonDir, "ls_valid.json")
	if err := os.WriteFile(validPath, validJSON, 0600); err != nil {
		t.Fatalf("write valid: %v", err)
	}

	cands := discoverDaemonCandidatesForScope(
		ScopeAny,
		func(pids []int) map[int]string {
			return map[int]string{pid: fmt.Sprintf("language_server --csrf_token=csrf-valid-token")}
		},
		func(p int) bool { return p == pid },
	)

	if len(cands) != 1 {
		t.Fatalf("expected exactly 1 valid daemon candidate (symlink/oversize/badport rejected), got %d: %+v", len(cands), cands)
	}
	if cands[0].HTTPSPort != 41234 || cands[0].CSRFToken != "csrf-valid-token" {
		t.Fatalf("unexpected candidate: %+v", cands[0])
	}
}

func TestCLISupervisor_StopDoesNotHangWhenWaitNeverReturns(t *testing.T) {
	hung := &hungWaitManagedProc{
		pid:     99991,
		stopped: make(chan struct{}),
		release: make(chan struct{}),
	}
	t.Cleanup(func() { close(hung.release) })

	insp := NewInspector(5 * time.Second)
	insp.forceScanCooldown = 0
	insp.findCandidatesFn = func(context.Context) processScanResult { return processScanResult{} }
	insp.findPortsFn = func(_ context.Context, pid int) ([]int, error) {
		if pid == 99991 {
			return []int{45123}, nil
		}
		return nil, nil
	}
	insp.verifyPortFn = func(port int, token string) bool { return port == 45123 }

	started := make(chan struct{})
	sup := NewCLISupervisor(CLISupervisorConfig{
		PreferCLI: true,
		Inspector: insp,
	})
	sup.resolveBinaryFn = func(string) (string, error) { return "/bin/agy-fake", nil }
	sup.startProcessFn = func(binaryPath, csrfToken string) (cliManagedProcess, error) {
		select {
		case <-started:
		default:
			close(started)
		}
		return hung, nil
	}
	sup.probeDelays = []time.Duration{5 * time.Millisecond}
	sup.stopTimeout = 50 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	sup.Start(ctx)

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("supervisor did not start managed process")
	}

	cancel()
	stopDone := make(chan struct{})
	go func() {
		sup.Stop()
		close(stopDone)
	}()

	select {
	case <-stopDone:
		// Success: Stop returned promptly despite hung Wait().
	case <-time.After(2 * time.Second):
		t.Fatal("CLISupervisor.Stop() hung when child Wait() never returned")
	}
}

func TestResolveStrictDesktopLaunchTarget_NonDarwinRejectsControlsAndExpandsTilde(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	origGOOS := profileLauncherGOOS
	profileLauncherGOOS = "linux"
	t.Cleanup(func() { profileLauncherGOOS = origGOOS })

	// 1. Control characters (\r, \n) must be rejected.
	for _, bad := range []string{"/usr/bin/agy\n--evil", "/usr/bin/agy\rfoo"} {
		t.Setenv("MGY_DESKTOP_APP_PATH", bad)
		res := ResolveStrictDesktopLaunchTarget()
		if res.Path != "" || res.Problem != LauncherProblemNotFound {
			t.Fatalf("expected control-char desktop path %q to be rejected, got %+v", bad, res)
		}
	}

	// 2. Bare "~" must NOT panic with slice bounds out of range and expands to HOME.
	if got := expandStrictDesktopPathTilde("~"); got != home {
		t.Fatalf("expandStrictDesktopPathTilde(\"~\") = %q, want %q", got, home)
	}
	t.Setenv("MGY_DESKTOP_APP_PATH", "~")
	resTilde := ResolveStrictDesktopLaunchTarget()
	if resTilde.Path != home || !resTilde.Explicit {
		t.Fatalf("ResolveStrictDesktopLaunchTarget(~) = %+v, want Path=%q Explicit=true", resTilde, home)
	}

	// 3. Tilde prefix expands to HOME off-macOS.
	t.Setenv("MGY_DESKTOP_APP_PATH", "~/bin/antigravity")
	res := ResolveStrictDesktopLaunchTarget()
	want := filepath.Join(home, "bin", "antigravity")
	if res.Path != want || !res.Explicit {
		t.Fatalf("ResolveStrictDesktopLaunchTarget(~/bin/antigravity) = %+v, want Path=%q Explicit=true", res, want)
	}
}
