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

func resolveDarwinLSAppInfoPath() string {
	const defaultPath = "/usr/bin/lsappinfo"
	if info, err := os.Stat(defaultPath); err == nil && !info.IsDir() {
		return defaultPath
	}
	return "lsappinfo"
}

func probeDarwinForegroundApp(ctx context.Context) (supported bool, appName string, isAntigravity bool) {
	lsappinfoBin := resolveDarwinLSAppInfoPath()
	frontOut, err := exec.CommandContext(ctx, lsappinfoBin, "front").Output()
	if err != nil {
		return false, "", false
	}
	asn := parseDarwinLSAppInfoFrontASN(string(frontOut))
	if asn == "" {
		return false, "", false
	}
	infoOut, err := exec.CommandContext(
		ctx,
		lsappinfoBin,
		"info",
		"-only", "bundleid",
		"-only", "name",
		"-only", "bundlepath",
		"-only", "executablepath",
		asn,
	).Output()
	if err != nil {
		return false, "", false
	}
	bundleID, name, bundlePath, execPath := parseDarwinLSAppInfoDetails(string(infoOut))
	if bundleID == "" && name == "" && bundlePath == "" && execPath == "" {
		return false, "", false
	}
	display := name
	if display == "" {
		display = bundleID
	}
	return true, display, isDarwinAntigravityForeground(bundleID, name, bundlePath, execPath, configuredCustomDesktopAppPath())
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
				Supported:           true,
				ScreenLocked:        true,
				ForegroundSupported: true,
				CheckedAt:           time.Now(),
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

	// 3. Query frontmost application via LaunchServices CLI (lsappinfo — zero TCC permission prompts, ~5ms, CGO_ENABLED=0).
	fgCtx, fgCancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer fgCancel()
	fgSupported, fgApp, fgIsAgy := probeDarwinForegroundApp(fgCtx)

	return DesktopPresenceSnapshot{
		Supported:               true,
		ScreenLocked:            false,
		IdleDuration:            idle,
		ForegroundSupported:     fgSupported,
		ForegroundApp:           fgApp,
		ForegroundIsAntigravity: fgIsAgy,
		CheckedAt:               time.Now(),
	}
}
