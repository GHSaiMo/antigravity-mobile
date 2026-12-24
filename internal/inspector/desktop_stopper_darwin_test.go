//go:build darwin

package inspector

import (
	"context"
	"errors"
	"syscall"
	"testing"
	"time"
)

func TestStopDesktopAppDarwin_OsascriptSuccessAndNoSigkillOnTimeout(t *testing.T) {
	origPS := darwinStopPSFn
	origOSA := darwinStopOsascriptFn
	origSig := darwinStopSignalFn
	origPoll := darwinStopPollInterval
	t.Cleanup(func() {
		darwinStopPSFn = origPS
		darwinStopOsascriptFn = origOSA
		darwinStopSignalFn = origSig
		darwinStopPollInterval = origPoll
	})
	darwinStopPollInterval = 10 * time.Millisecond

	running := true
	darwinStopPSFn = func() (string, error) {
		if !running {
			return "  999 /usr/bin/mgy\n", nil
		}
		return "  501 /Applications/Antigravity.app/Contents/MacOS/Electron\n  502 /Applications/Antigravity.app/Contents/Resources/bin/language_server_macos_arm --csrf_token=abc --extension_server_port=1111\n", nil
	}

	var quitApps []string
	var signals []syscall.Signal
	darwinStopOsascriptFn = func(_ context.Context, name string) error {
		quitApps = append(quitApps, name)
		running = false
		return nil
	}
	darwinStopSignalFn = func(_ int, sig syscall.Signal) error {
		signals = append(signals, sig)
		return nil
	}

	if err := stopDesktopAppOS(context.Background(), DesktopStopOptions{ConnectedPID: 502, WaitTimeout: 200 * time.Millisecond}, ""); err != nil {
		t.Fatalf("stopDesktopAppOS expected nil, got %v", err)
	}
	if len(quitApps) != 1 || quitApps[0] != "Antigravity" {
		t.Fatalf("quitApps = %v, want [Antigravity]", quitApps)
	}
	if len(signals) != 0 {
		t.Fatalf("expected 0 signals when osascript succeeded, got %v", signals)
	}

	// Case 2: osascript returns TCC error -> falls back to graceful SIGTERM on main PID (never SIGKILL!).
	running = true
	signals = nil
	var signaledPIDs []int
	darwinStopOsascriptFn = func(_ context.Context, _ string) error {
		return errors.New("execution error: Not authorized to send Apple events (-1743)")
	}
	darwinStopSignalFn = func(pid int, sig syscall.Signal) error {
		signaledPIDs = append(signaledPIDs, pid)
		signals = append(signals, sig)
		// Simulate unsaved file dialog: process does NOT exit before timeout.
		return nil
	}
	err := stopDesktopAppOS(context.Background(), DesktopStopOptions{ConnectedPID: 502, WaitTimeout: 60 * time.Millisecond}, "")
	if !errors.Is(err, ErrDesktopStopTimedOut) {
		t.Fatalf("expected ErrDesktopStopTimedOut, got %v", err)
	}
	if len(signaledPIDs) != 1 || signaledPIDs[0] != 501 {
		t.Fatalf("expected SIGTERM only on main desktop PID 501, got %v", signaledPIDs)
	}
	for _, sig := range signals {
		if sig == syscall.SIGKILL {
			t.Fatalf("pure graceful stop MUST NEVER send SIGKILL")
		}
		if sig != syscall.SIGTERM {
			t.Fatalf("unexpected signal %v, want SIGTERM", sig)
		}
	}
}

func TestStopDesktopAppDarwin_PSFailureDuringWaitDoesNotReportStopped(t *testing.T) {
	origPS := darwinStopPSFn
	origOSA := darwinStopOsascriptFn
	origSig := darwinStopSignalFn
	origPoll := darwinStopPollInterval
	t.Cleanup(func() {
		darwinStopPSFn = origPS
		darwinStopOsascriptFn = origOSA
		darwinStopSignalFn = origSig
		darwinStopPollInterval = origPoll
	})
	darwinStopPollInterval = 10 * time.Millisecond

	calls := 0
	darwinStopPSFn = func() (string, error) {
		calls++
		if calls == 1 {
			return "  501 /Applications/Antigravity.app/Contents/MacOS/Electron\n", nil
		}
		return "", errors.New("ps timed out")
	}
	darwinStopOsascriptFn = func(_ context.Context, _ string) error { return nil }
	darwinStopSignalFn = func(_ int, _ syscall.Signal) error { return nil }

	err := stopDesktopAppOS(context.Background(), DesktopStopOptions{WaitTimeout: 50 * time.Millisecond}, "")
	if !errors.Is(err, ErrDesktopStopTimedOut) {
		t.Fatalf("expected ErrDesktopStopTimedOut when ps fails during wait, got %v", err)
	}
}
