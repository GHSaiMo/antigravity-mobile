//go:build darwin

package inspector

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLaunchDesktopAppDarwin_BackgroundAndSessionError(t *testing.T) {
	tmp := t.TempDir()
	fakeApp := filepath.Join(tmp, "Antigravity.app")
	if err := os.MkdirAll(fakeApp, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MGY_DESKTOP_APP_PATH", fakeApp)

	origRunner := darwinOpenRunner
	t.Cleanup(func() { darwinOpenRunner = origRunner })

	var capturedArgs []string
	darwinOpenRunner = func(_ context.Context, args ...string) ([]byte, error) {
		capturedArgs = append([]string(nil), args...)
		return nil, nil
	}

	if err := LaunchDesktopApp(DesktopLaunchOptions{
		Background: true,
		ProxyURL:   "http://127.0.0.1:7890",
		NoProxy:    "127.0.0.1,localhost",
	}); err != nil {
		t.Fatalf("LaunchDesktopApp() error = %v", err)
	}
	joined := strings.Join(capturedArgs, " ")
	if !strings.Contains(joined, "-g -a "+fakeApp) {
		t.Fatalf("expected -g -a %s, got %q", fakeApp, joined)
	}
	if !strings.Contains(joined, "--env https_proxy=http://127.0.0.1:7890") {
		t.Fatalf("expected proxy --env flag, got %q", joined)
	}

	// Simulate WindowServer / Aqua session unavailable error (-10810)
	darwinOpenRunner = func(_ context.Context, _ ...string) ([]byte, error) {
		return []byte("LSOpenURLsWithRole() failed with error -10810"), errors.New("exit status 1")
	}
	err := LaunchDesktopApp(DesktopLaunchOptions{Background: true})
	if !errors.Is(err, ErrDesktopGUISessionUnavailable) {
		t.Fatalf("expected ErrDesktopGUISessionUnavailable, got %v", err)
	}
}

// The capability answer may be cached, but the bundle handed to `open` is always re-validated.
func TestLaunchDesktopAppDarwin_StrictLaunchRevalidatesTarget(t *testing.T) {
	apps := realDir(t)
	t.Cleanup(SetProfileLauncherSearchDirsForTest([]string{apps}))
	enableStrictTargetCacheForTest(t)
	setStrictProfileEnv(t, "work", "")
	launcher := writeTestBundle(t, apps, "Antigravity work", launcherDict("local.work", "work"))

	origRunner := darwinOpenRunner
	t.Cleanup(func() { darwinOpenRunner = origRunner })
	var opened []string
	darwinOpenRunner = func(_ context.Context, args ...string) ([]byte, error) {
		opened = append([]string(nil), args...)
		return nil, nil
	}

	if c := ProbeDesktopLaunchCapability(); !c.CanLaunch || c.AppPath != launcher {
		t.Fatalf("ProbeDesktopLaunchCapability() = %+v, want launcher %s", c, launcher)
	}
	if err := LaunchDesktopApp(DesktopLaunchOptions{Background: true}); err != nil {
		t.Fatalf("LaunchDesktopApp() error = %v", err)
	}
	if got := strings.Join(opened, " "); got != "-g -a "+launcher {
		t.Fatalf("open args = %q, want the profile launcher", got)
	}

	// The launcher turns into a Google-ID bundle after the capability answer was cached.
	writeTestBundle(t, apps, "Antigravity work", launcherDict(GoogleAntigravityBundleID, "work"))
	opened = nil
	if err := LaunchDesktopApp(DesktopLaunchOptions{Background: true}); !errors.Is(err, ErrDesktopProfileIsolated) {
		t.Fatalf("LaunchDesktopApp() err = %v, want ErrDesktopProfileIsolated", err)
	}
	if opened != nil {
		t.Fatalf("open must not run for a re-validated primary bundle, got %v", opened)
	}
	// Fresh capability probe also bypasses the stale positive cache.
	if c := ProbeDesktopLaunchCapabilityFresh(); c.CanLaunch || c.Reason != LaunchReasonProfileIsolated {
		t.Fatalf("ProbeDesktopLaunchCapabilityFresh() = %+v, want profile_remote_launch_disabled", c)
	}
}

func TestLaunchDesktopAppDarwin_StrictModeScansOnceAndPassesAbsolutePath(t *testing.T) {
	apps := realDir(t)
	restore := SetProfileLauncherSearchDirsForTest([]string{apps})
	t.Cleanup(restore)

	scanCalls := 0
	prevSearch := profileLauncherSearchDirs
	profileLauncherSearchDirs = func() []string {
		scanCalls++
		return []string{apps}
	}
	t.Cleanup(func() { profileLauncherSearchDirs = prevSearch })

	launcher := writeTestBundle(t, apps, "Antigravity work", launcherDict("local.work", "work"))
	setStrictProfileEnv(t, "work", "")

	origRunner := darwinOpenRunner
	t.Cleanup(func() { darwinOpenRunner = origRunner })
	var opened []string
	darwinOpenRunner = func(_ context.Context, args ...string) ([]byte, error) {
		opened = append([]string(nil), args...)
		return nil, nil
	}

	if err := LaunchDesktopApp(DesktopLaunchOptions{Background: true}); err != nil {
		t.Fatalf("LaunchDesktopApp() error = %v", err)
	}
	if scanCalls != 1 {
		t.Fatalf("LaunchDesktopApp() scanned launcher dirs %d times, want 1", scanCalls)
	}
	if got := strings.Join(opened, " "); got != "-g -a "+launcher {
		t.Fatalf("open args = %q, want -g -a %s", got, launcher)
	}

	// Relative explicit path ./Antigravity.app must still pass an absolute path to `open -a`.
	workDir := realDir(t)
	relLauncher := writeTestBundle(t, workDir, "Antigravity", launcherDict("local.rel.work", "work"))
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(workDir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	setStrictProfileEnv(t, "work", "./Antigravity.app")
	opened = nil
	if err := LaunchDesktopApp(DesktopLaunchOptions{Background: true}); err != nil {
		t.Fatalf("LaunchDesktopApp(relative explicit) error = %v", err)
	}
	if got := strings.Join(opened, " "); got != "-g -a "+relLauncher {
		t.Fatalf("open args = %q, want absolute -g -a %s", got, relLauncher)
	}
}

func TestLaunchDesktopAppDarwin_PassesSanitizedExtraArgsAfterOpenOptions(t *testing.T) {
	tmp := t.TempDir()
	fakeApp := filepath.Join(tmp, "Antigravity.app")
	if err := os.MkdirAll(fakeApp, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MGY_DESKTOP_APP_PATH", fakeApp)

	origRunner := darwinOpenRunner
	t.Cleanup(func() { darwinOpenRunner = origRunner })

	var captured []string
	darwinOpenRunner = func(_ context.Context, args ...string) ([]byte, error) {
		captured = append([]string(nil), args...)
		return nil, nil
	}

	err := LaunchDesktopApp(DesktopLaunchOptions{
		ProxyURL: "http://127.0.0.1:7890",
		NoProxy:  "127.0.0.1,localhost",
		ExtraArgs: []string{
			"--remote-debugging-port=9333",
			"--remote-debugging-address=0.0.0.0",
			"--remote-debugging-address=127.0.0.1",
			"--no-sandbox",
		},
	})
	if err != nil {
		t.Fatalf("LaunchDesktopApp() error = %v", err)
	}
	joined := strings.Join(captured, " ")
	wantSuffix := "--args --remote-debugging-port=9333 --remote-debugging-address=127.0.0.1"
	if !strings.HasSuffix(joined, wantSuffix) {
		t.Fatalf("open args = %q, want suffix %q", joined, wantSuffix)
	}
	if strings.Contains(joined, "0.0.0.0") || strings.Contains(joined, "--no-sandbox") {
		t.Fatalf("unsafe extra args leaked into open args: %q", joined)
	}
}
