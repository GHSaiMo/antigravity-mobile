//go:build darwin

package notifier

import (
	"context"
	"os"
	"os/exec"
	"sync"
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

type darwinForegroundApp struct {
	supported     bool
	name          string
	isAntigravity bool
	bundlePath    string
	pid           int
}

func probeDarwinForegroundApp(ctx context.Context) darwinForegroundApp {
	lsappinfoBin := resolveDarwinLSAppInfoPath()
	frontOut, err := exec.CommandContext(ctx, lsappinfoBin, "front").Output()
	if err != nil {
		return darwinForegroundApp{}
	}
	asn := parseDarwinLSAppInfoFrontASN(string(frontOut))
	if asn == "" {
		return darwinForegroundApp{}
	}
	infoOut, err := exec.CommandContext(
		ctx,
		lsappinfoBin,
		"info",
		"-only", "bundleid",
		"-only", "name",
		"-only", "bundlepath",
		"-only", "executablepath",
		"-only", "pid",
		asn,
	).Output()
	if err != nil {
		return darwinForegroundApp{}
	}
	bundleID, name, bundlePath, execPath := parseDarwinLSAppInfoDetails(string(infoOut))
	if bundleID == "" && name == "" && bundlePath == "" && execPath == "" {
		return darwinForegroundApp{}
	}
	display := name
	if display == "" {
		display = bundleID
	}
	return darwinForegroundApp{
		supported:     true,
		name:          display,
		isAntigravity: isDarwinAntigravityForeground(bundleID, name, bundlePath, execPath, configuredCustomDesktopAppPath()),
		bundlePath:    bundlePath,
		pid:           parseDarwinLSAppInfoPID(string(infoOut)),
	}
}

func probeDesktopPresenceOS() DesktopPresenceSnapshot {
	ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
	defer cancel()

	ioregBin := resolveDarwinIORegPath()

	var (
		wg           sync.WaitGroup
		screenLocked bool

		idle   time.Duration
		idleOK bool

		fg darwinForegroundApp
	)

	wg.Add(3)

	// 1. Check screen lock status via IORegistry Root (zero privacy prompts, works on Apple Silicon & Intel).
	// Querying Root directly ensures both IOConsoleLocked and IOConsoleUsers/CGSSessionScreenIsLocked are inspected.
	go func() {
		defer wg.Done()
		if lockOut, err := exec.CommandContext(ctx, ioregBin, "-n", "Root", "-d", "1").Output(); err == nil {
			if parseDarwinScreenLocked(string(lockOut)) {
				screenLocked = true
				cancel()
			}
		}
	}()

	// 2. Query IOHIDSystem HIDIdleTime (nanoseconds since last keyboard/mouse/trackpad event).
	go func() {
		defer wg.Done()
		out, err := exec.CommandContext(ctx, ioregBin, "-c", "IOHIDSystem", "-d", "4").Output()
		if err != nil {
			return
		}
		idle, idleOK = parseDarwinHIDIdleTime(string(out))
	}()

	// 3. Query frontmost application via LaunchServices CLI (lsappinfo — zero TCC permission prompts, ~5ms, CGO_ENABLED=0).
	go func() {
		defer wg.Done()
		fgCtx, fgCancel := context.WithTimeout(ctx, 800*time.Millisecond)
		defer fgCancel()
		fg = probeDarwinForegroundApp(fgCtx)
	}()

	wg.Wait()

	now := time.Now()
	if screenLocked {
		return DesktopPresenceSnapshot{
			Supported:           true,
			ScreenLocked:        true,
			ForegroundSupported: true,
			CheckedAt:           now,
		}
	}
	if !idleOK {
		return DesktopPresenceSnapshot{Supported: false, CheckedAt: now}
	}

	return DesktopPresenceSnapshot{
		Supported:               true,
		ScreenLocked:            false,
		IdleDuration:            idle,
		ForegroundSupported:     fg.supported,
		ForegroundApp:           fg.name,
		ForegroundIsAntigravity: fg.isAntigravity,
		ForegroundBundlePath:    fg.bundlePath,
		ForegroundPID:           fg.pid,
		CheckedAt:               now,
	}
}
