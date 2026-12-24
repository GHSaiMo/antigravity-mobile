//go:build windows

package inspector

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestStopDesktopAppWindows_GracefulKeepInMenuBarAndTrayFastFail(t *testing.T) {
	origCIM := windowsStopQueryCIMFn
	origTasklist := windowsStopTasklistFn
	origGraceful := windowsStopGracefulPIDFn
	origKeepCheck := windowsStopCheckKeepInMenuBarFn
	origPoll := windowsStopPollInterval
	t.Cleanup(func() {
		windowsStopQueryCIMFn = origCIM
		windowsStopTasklistFn = origTasklist
		windowsStopGracefulPIDFn = origGraceful
		windowsStopCheckKeepInMenuBarFn = origKeepCheck
		windowsStopPollInterval = origPoll
	})
	windowsStopPollInterval = 10 * time.Millisecond

	sampleCIM := `[
		{"ProcessId":6900,"Name":"Antigravity.exe","ExecutablePath":"C:\\Users\\jostr\\AppData\\Local\\Programs\\antigravity\\Antigravity.exe","CommandLine":"\"C:\\Users\\jostr\\AppData\\Local\\Programs\\antigravity\\Antigravity.exe\""},
		{"ProcessId":11600,"Name":"Antigravity.exe","ExecutablePath":"C:\\Users\\jostr\\AppData\\Local\\Programs\\antigravity\\Antigravity.exe","CommandLine":"\"C:\\Users\\jostr\\AppData\\Local\\Programs\\antigravity\\Antigravity.exe\" --type=renderer"}
	]`

	// 1. Normal graceful exit when Keep in menu bar is OFF.
	running := true
	windowsStopQueryCIMFn = func(_ context.Context, _ string) (string, error) {
		if !running {
			return "[]", nil
		}
		return sampleCIM, nil
	}
	windowsStopGracefulPIDFn = func(_ context.Context, pid int) (string, error) {
		if pid != 6900 {
			t.Errorf("unexpected PID signaled: %d, want 6900", pid)
		}
		running = false
		return "SUCCESS: Sent termination signal to the process with PID 6900.", nil
	}
	windowsStopCheckKeepInMenuBarFn = func(_ windowsStopTargets, _ string) bool { return false }

	if err := stopDesktopAppOS(context.Background(), DesktopStopOptions{WaitTimeout: 200 * time.Millisecond}, ""); err != nil {
		t.Fatalf("case 1 expected nil, got %v", err)
	}

	// 2. Window open + Keep in menu bar ON: WM_CLOSE succeeds (window closes), stays in tray -> ErrDesktopStopKeepInMenuBar.
	running = true
	windowsStopGracefulPIDFn = func(_ context.Context, _ int) (string, error) {
		return "SUCCESS: Sent termination signal to the process with PID 6900.", nil
	}
	windowsStopCheckKeepInMenuBarFn = func(_ windowsStopTargets, _ string) bool { return true }

	err := stopDesktopAppOS(context.Background(), DesktopStopOptions{WaitTimeout: 50 * time.Millisecond}, "")
	if !errors.Is(err, ErrDesktopStopKeepInMenuBar) || !errors.Is(err, ErrDesktopStopTimedOut) {
		t.Fatalf("case 2 expected ErrDesktopStopKeepInMenuBar wrapping ErrDesktopStopTimedOut, got %v", err)
	}

	// 3. Already minimized to tray (no visible top-level window): taskkill fails without /F -> fails fast without waiting full timeout.
	running = true
	windowsStopGracefulPIDFn = func(_ context.Context, _ int) (string, error) {
		return "ERROR: The process with PID 6900 could not be terminated.\r\nReason: This process can only be terminated forcefully (with /F option).", errors.New("exit status 1")
	}
	windowsStopCheckKeepInMenuBarFn = func(_ windowsStopTargets, _ string) bool { return true }

	start := time.Now()
	err = stopDesktopAppOS(context.Background(), DesktopStopOptions{WaitTimeout: 2 * time.Second}, "")
	elapsed := time.Since(start)
	if !errors.Is(err, ErrDesktopStopKeepInMenuBar) {
		t.Fatalf("case 3 expected ErrDesktopStopKeepInMenuBar, got %v", err)
	}
	if elapsed >= 500*time.Millisecond {
		t.Fatalf("case 3 expected fast-fail when !sentAny, took %v", elapsed)
	}

	// 4. Process exited concurrently right before taskkill ran: !sentAny but re-query sees 0 PIDs -> nil.
	queries := 0
	windowsStopQueryCIMFn = func(_ context.Context, _ string) (string, error) {
		queries++
		if queries == 1 {
			return sampleCIM, nil
		}
		return "[]", nil
	}
	windowsStopGracefulPIDFn = func(_ context.Context, _ int) (string, error) {
		return "ERROR: The process \"6900\" not found.", errors.New("exit status 128")
	}
	if err := stopDesktopAppOS(context.Background(), DesktopStopOptions{WaitTimeout: 200 * time.Millisecond}, ""); err != nil {
		t.Fatalf("case 4 expected nil when process already exited, got %v", err)
	}

	// 5. Window open + Keep in menu bar OFF + unsaved dialog timeout -> ErrDesktopStopWindowsTimedOut (not KeepInMenuBar).
	windowsStopQueryCIMFn = func(_ context.Context, _ string) (string, error) { return sampleCIM, nil }
	windowsStopGracefulPIDFn = func(_ context.Context, _ int) (string, error) {
		return "SUCCESS: Sent termination signal.", nil
	}
	windowsStopCheckKeepInMenuBarFn = func(_ windowsStopTargets, _ string) bool { return false }

	err = stopDesktopAppOS(context.Background(), DesktopStopOptions{WaitTimeout: 50 * time.Millisecond}, "")
	if !errors.Is(err, ErrDesktopStopWindowsTimedOut) || !errors.Is(err, ErrDesktopStopTimedOut) || errors.Is(err, ErrDesktopStopKeepInMenuBar) {
		t.Fatalf("case 5 expected ErrDesktopStopWindowsTimedOut only, got %v", err)
	}

	// 6. Access denied propagates ErrDesktopStopPermissionDenied.
	windowsStopGracefulPIDFn = func(_ context.Context, _ int) (string, error) {
		return "ERROR: Access is denied.", errors.New("exit status 1")
	}
	err = stopDesktopAppOS(context.Background(), DesktopStopOptions{WaitTimeout: 50 * time.Millisecond}, "")
	if !errors.Is(err, ErrDesktopStopPermissionDenied) {
		t.Fatalf("case 6 expected ErrDesktopStopPermissionDenied, got %v", err)
	}
}

func TestStopDesktopAppWindows_QueryFailureOrCancelDoesNotReportStopped(t *testing.T) {
	origCIM := windowsStopQueryCIMFn
	origTasklist := windowsStopTasklistFn
	origGraceful := windowsStopGracefulPIDFn
	origKeepCheck := windowsStopCheckKeepInMenuBarFn
	origPoll := windowsStopPollInterval
	t.Cleanup(func() {
		windowsStopQueryCIMFn = origCIM
		windowsStopTasklistFn = origTasklist
		windowsStopGracefulPIDFn = origGraceful
		windowsStopCheckKeepInMenuBarFn = origKeepCheck
		windowsStopPollInterval = origPoll
	})
	windowsStopPollInterval = 10 * time.Millisecond
	windowsStopCheckKeepInMenuBarFn = func(_ windowsStopTargets, _ string) bool { return false }

	sampleCIM := `[{"ProcessId":6900,"Name":"Antigravity.exe","ExecutablePath":"C:\\Profiles\\work\\Antigravity.exe","CommandLine":"\"C:\\Profiles\\work\\Antigravity.exe\""}]`

	// Case A: Context cancellation during wait fails CIM+tasklist -> must return context.Canceled, never nil.
	ctx, cancel := context.WithCancel(context.Background())
	queries := 0
	windowsStopQueryCIMFn = func(c context.Context, _ string) (string, error) {
		queries++
		if queries == 1 {
			return sampleCIM, nil
		}
		if c.Err() != nil {
			return "", c.Err()
		}
		return sampleCIM, nil
	}
	windowsStopTasklistFn = func(c context.Context) (string, error) {
		if c.Err() != nil {
			return "", c.Err()
		}
		return "", errors.New("tasklist unavailable")
	}
	windowsStopGracefulPIDFn = func(_ context.Context, _ int) (string, error) {
		cancel()
		return "SUCCESS: Sent termination signal.", nil
	}
	if err := stopDesktopAppOS(ctx, DesktopStopOptions{WaitTimeout: 500 * time.Millisecond}, ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("case A expected context.Canceled, got %v", err)
	}

	// Case B: Strict profile mode where CIM fails during polling -> must NOT fall back to empty tasklist CSV and report nil.
	queries = 0
	windowsStopQueryCIMFn = func(_ context.Context, _ string) (string, error) {
		queries++
		if queries == 1 {
			return sampleCIM, nil
		}
		return "", errors.New("WMI timeout")
	}
	windowsStopTasklistFn = func(_ context.Context) (string, error) {
		return `"Antigravity.exe","6900","Console","1","120,000 K"`, nil
	}
	windowsStopGracefulPIDFn = func(_ context.Context, _ int) (string, error) {
		return "SUCCESS: Sent termination signal.", nil
	}
	err := stopDesktopAppOS(context.Background(), DesktopStopOptions{WaitTimeout: 50 * time.Millisecond}, `C:\Profiles\work\Antigravity.exe`)
	if !errors.Is(err, ErrDesktopStopTimedOut) {
		t.Fatalf("case B expected ErrDesktopStopTimedOut when CIM fails in strict mode, got %v", err)
	}
}
