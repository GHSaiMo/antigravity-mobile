//go:build linux

package inspector

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLinuxDesktopLaunchCapability_HeadlessVsGUIAndSystemd(t *testing.T) {
	origSysctl := linuxSystemctlOutputFn
	origStart := linuxStartDesktopGUIFn
	t.Cleanup(func() {
		linuxSystemctlOutputFn = origSysctl
		linuxStartDesktopGUIFn = origStart
	})

	tmp := t.TempDir()
	fakeBin := filepath.Join(tmp, "antigravity")
	if err := os.WriteFile(fakeBin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MGY_DESKTOP_APP_PATH", fakeBin)
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")

	// 1. No systemd user service and no DISPLAY/WAYLAND_DISPLAY => gui_session_unavailable
	linuxSystemctlOutputFn = func(_ time.Duration, _ ...string) ([]byte, error) {
		return nil, errors.New("no unit")
	}
	cap1 := ProbeDesktopLaunchCapability()
	if cap1.CanLaunch || cap1.Reason != LaunchReasonGUISessionUnavailable {
		t.Fatalf("headless capability = %+v, want CanLaunch=false Reason=%s", cap1, LaunchReasonGUISessionUnavailable)
	}
	if err := LaunchDesktopApp(DesktopLaunchOptions{}); !errors.Is(err, ErrDesktopGUISessionUnavailable) {
		t.Fatalf("headless launch err = %v, want ErrDesktopGUISessionUnavailable", err)
	}

	// 2. Imported DISPLAY via `systemctl --user show-environment` => CanLaunch=true
	linuxSystemctlOutputFn = func(_ time.Duration, args ...string) ([]byte, error) {
		if len(args) > 0 && args[0] == "show-environment" {
			return []byte("DISPLAY=:0\nXAUTHORITY=/tmp/.Xauth\n"), nil
		}
		return nil, errors.New("no unit")
	}
	cap2 := ProbeDesktopLaunchCapability()
	if !cap2.CanLaunch || cap2.AppPath != fakeBin {
		t.Fatalf("systemd-imported GUI capability = %+v, want CanLaunch=true", cap2)
	}
	var launchedBin string
	var launchedDisplay string
	linuxStartDesktopGUIFn = func(bin string, guiEnv map[string]string, _ DesktopLaunchOptions) error {
		launchedBin = bin
		launchedDisplay = guiEnv["DISPLAY"]
		return nil
	}
	if err := LaunchDesktopApp(DesktopLaunchOptions{}); err != nil {
		t.Fatalf("GUI launch err = %v", err)
	}
	if launchedBin != fakeBin || launchedDisplay != ":0" {
		t.Fatalf("launched (%q, DISPLAY=%q), want (%q, :0)", launchedBin, launchedDisplay, fakeBin)
	}

	// 3. Systemd user service takes precedence even without DISPLAY
	var startedUnit string
	linuxSystemctlOutputFn = func(_ time.Duration, args ...string) ([]byte, error) {
		if len(args) >= 2 && args[0] == "cat" && args[1] == "antigravity-cli-daemon.service" {
			return []byte("[Unit]\n"), nil
		}
		if len(args) >= 2 && args[0] == "start" {
			startedUnit = args[1]
			return nil, nil
		}
		return nil, errors.New("not found")
	}
	cap3 := ProbeDesktopLaunchCapability()
	if !cap3.CanLaunch || cap3.AppPath != "systemd:antigravity-cli-daemon.service" {
		t.Fatalf("systemd capability = %+v, want systemd service", cap3)
	}
	if err := LaunchDesktopApp(DesktopLaunchOptions{}); err != nil {
		t.Fatalf("systemd launch err = %v", err)
	}
	if startedUnit != "antigravity-cli-daemon.service" {
		t.Fatalf("startedUnit = %q, want antigravity-cli-daemon.service", startedUnit)
	}
}

func TestDetectDesktopAppPath_LinuxAntigravityApp(t *testing.T) {
	t.Setenv("MGY_DESKTOP_APP_PATH", "")
	t.Setenv("MULTIGRAVITY_DESKTOP_APP_PATH", "")

	t.Run("finds_antigravity_app_on_PATH", func(t *testing.T) {
		tmp := t.TempDir()
		binPath := filepath.Join(tmp, "antigravity-app")
		if err := os.WriteFile(binPath, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", tmp)
		t.Setenv("HOME", t.TempDir())

		if got := DetectDesktopAppPath(); got != binPath {
			t.Fatalf("DetectDesktopAppPath() = %q, want %q", got, binPath)
		}
	})

	t.Run("finds_antigravity_app_in_local_bin_fallback", func(t *testing.T) {
		home := t.TempDir()
		localBin := filepath.Join(home, ".local", "bin")
		if err := os.MkdirAll(localBin, 0o755); err != nil {
			t.Fatal(err)
		}
		binPath := filepath.Join(localBin, "antigravity-app")
		if err := os.WriteFile(binPath, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", t.TempDir())
		t.Setenv("HOME", home)

		if got := DetectDesktopAppPath(); got != binPath {
			t.Fatalf("DetectDesktopAppPath() = %q, want %q", got, binPath)
		}
	})
}
