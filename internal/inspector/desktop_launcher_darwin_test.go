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
}
