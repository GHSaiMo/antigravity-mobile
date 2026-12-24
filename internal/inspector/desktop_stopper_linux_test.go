//go:build linux

package inspector

import (
	"context"
	"errors"
	"syscall"
	"testing"
	"time"
)

func TestStopDesktopAppLinux_GracefulTermAndNeverSigkill(t *testing.T) {
	origPS := linuxStopPSFn
	origSys := linuxStopSystemctlFn
	origSig := linuxStopSignalFn
	origPoll := linuxStopPollInterval
	t.Cleanup(func() {
		linuxStopPSFn = origPS
		linuxStopSystemctlFn = origSys
		linuxStopSignalFn = origSig
		linuxStopPollInterval = origPoll
	})
	linuxStopPollInterval = 10 * time.Millisecond
	linuxStopSystemctlFn = func(_ context.Context, _ ...string) error { return errors.New("inactive") }

	running := true
	linuxStopPSFn = func() (string, error) {
		if !running {
			return "  999 /home/alice/antigravity-mobile/mgy\n", nil
		}
		return "  601 /opt/Antigravity/antigravity\n  602 /opt/Antigravity/antigravity --type=renderer\n  603 /opt/Antigravity/resources/language_server_linux_x64 --csrf_token=tok --extension_server_port=2222\n", nil
	}

	var signaledPIDs []int
	var signals []syscall.Signal
	linuxStopSignalFn = func(pid int, sig syscall.Signal) error {
		signaledPIDs = append(signaledPIDs, pid)
		signals = append(signals, sig)
		running = false
		return nil
	}

	if err := stopDesktopAppOS(context.Background(), DesktopStopOptions{ConnectedPID: 603, WaitTimeout: 200 * time.Millisecond}, ""); err != nil {
		t.Fatalf("stopDesktopAppOS expected nil, got %v", err)
	}
	if len(signaledPIDs) != 1 || signaledPIDs[0] != 601 {
		t.Fatalf("expected SIGTERM only on main desktop PID 601, got %v", signaledPIDs)
	}
	if len(signals) != 1 || signals[0] != syscall.SIGTERM {
		t.Fatalf("expected single SIGTERM, got %v", signals)
	}

	// Timeout case: stays alive -> must return ErrDesktopStopTimedOut and NEVER send SIGKILL.
	running = true
	signals = nil
	linuxStopSignalFn = func(_ int, sig syscall.Signal) error {
		signals = append(signals, sig)
		return nil
	}
	err := stopDesktopAppOS(context.Background(), DesktopStopOptions{ConnectedPID: 603, WaitTimeout: 60 * time.Millisecond}, "")
	if !errors.Is(err, ErrDesktopStopTimedOut) {
		t.Fatalf("expected ErrDesktopStopTimedOut, got %v", err)
	}
	for _, sig := range signals {
		if sig == syscall.SIGKILL {
			t.Fatalf("pure graceful stop MUST NEVER send SIGKILL")
		}
	}
}

func TestStopDesktopAppLinux_PSFailureDuringWaitDoesNotReportStopped(t *testing.T) {
	origPS := linuxStopPSFn
	origSys := linuxStopSystemctlFn
	origSig := linuxStopSignalFn
	origPoll := linuxStopPollInterval
	t.Cleanup(func() {
		linuxStopPSFn = origPS
		linuxStopSystemctlFn = origSys
		linuxStopSignalFn = origSig
		linuxStopPollInterval = origPoll
	})
	linuxStopPollInterval = 10 * time.Millisecond
	linuxStopSystemctlFn = func(_ context.Context, _ ...string) error { return errors.New("inactive") }

	calls := 0
	linuxStopPSFn = func() (string, error) {
		calls++
		if calls == 1 {
			return "  601 /opt/Antigravity/antigravity\n", nil
		}
		return "", errors.New("ps timed out")
	}
	linuxStopSignalFn = func(_ int, _ syscall.Signal) error { return nil }

	err := stopDesktopAppOS(context.Background(), DesktopStopOptions{WaitTimeout: 50 * time.Millisecond}, "")
	if !errors.Is(err, ErrDesktopStopTimedOut) {
		t.Fatalf("expected ErrDesktopStopTimedOut when ps fails during wait, got %v", err)
	}
}
