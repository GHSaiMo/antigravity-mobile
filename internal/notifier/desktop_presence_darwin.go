//go:build darwin

package notifier

import (
	"context"
	"os"
	"os/exec"
	"time"
)

func resolveDarwinIORegPath() string {
	const defaultPath = "/usr/sbin/ioreg"
	if info, err := os.Stat(defaultPath); err == nil && !info.IsDir() {
		return defaultPath
	}
	return "ioreg"
}

func probeDesktopPresenceOS() DesktopPresenceSnapshot {
	ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
	defer cancel()

	ioregBin := resolveDarwinIORegPath()

	// 1. Check screen lock status via IORegistry Root (zero privacy prompts, works on Apple Silicon & Intel).
	// Querying Root directly ensures both IOConsoleLocked and IOConsoleUsers/CGSSessionScreenIsLocked are inspected.
	if lockOut, err := exec.CommandContext(ctx, ioregBin, "-n", "Root", "-d", "1").Output(); err == nil {
		if parseDarwinScreenLocked(string(lockOut)) {
			return DesktopPresenceSnapshot{
				Supported:    true,
				ScreenLocked: true,
				CheckedAt:    time.Now(),
			}
		}
	}

	// 2. Query IOHIDSystem HIDIdleTime (nanoseconds since last keyboard/mouse/trackpad event).
	out, err := exec.CommandContext(ctx, ioregBin, "-c", "IOHIDSystem", "-d", "4").Output()
	if err != nil {
		return DesktopPresenceSnapshot{Supported: false, CheckedAt: time.Now()}
	}
	idle, ok := parseDarwinHIDIdleTime(string(out))
	if !ok {
		return DesktopPresenceSnapshot{Supported: false, CheckedAt: time.Now()}
	}
	return DesktopPresenceSnapshot{
		Supported:    true,
		ScreenLocked: false,
		IdleDuration: idle,
		CheckedAt:    time.Now(),
	}
}
