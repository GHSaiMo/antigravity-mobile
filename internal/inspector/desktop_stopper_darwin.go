//go:build darwin

package inspector

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"time"
)

var allowedDarwinGracefulQuitNames = map[string]bool{
	"Antigravity":     true,
	"Antigravity IDE": true,
}

var (
	darwinStopPSFn = func() (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if uid := os.Getuid(); uid >= 0 {
			if out, err := exec.CommandContext(ctx, "ps", "-ww", "-u", strconv.Itoa(uid), "-o", "pid=,command=").Output(); err == nil && len(out) > 0 {
				return string(out), nil
			}
		}
		out, err := exec.CommandContext(ctx, "ps", "-ww", "-eo", "pid=,command=").Output()
		return string(out), err
	}
	darwinStopOsascriptFn = func(ctx context.Context, appName string) error {
		if !allowedDarwinGracefulQuitNames[appName] {
			return fmt.Errorf("application %q is not in allowlist", appName)
		}
		qCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		script := fmt.Sprintf("if application %q is running then tell application %q to quit", appName, appName)
		return exec.CommandContext(qCtx, "osascript", "-e", script).Run()
	}
	darwinStopSignalFn = func(pid int, sig syscall.Signal) error {
		return syscall.Kill(pid, sig)
	}
	darwinStopPollInterval = 250 * time.Millisecond
)

func probeDesktopStopCapabilityOS() DesktopStopCapability {
	return DesktopStopCapability{CanStop: true}
}

func sendGracefulTermPIDsDarwin(pids []int) error {
	seen := make(map[int]bool, len(pids))
	var permErr error
	sentAny := false
	for _, pid := range pids {
		if pid <= 0 || seen[pid] {
			continue
		}
		seen[pid] = true
		if err := darwinStopSignalFn(pid, syscall.SIGTERM); err != nil {
			if errors.Is(err, syscall.EPERM) {
				permErr = ErrDesktopStopPermissionDenied
			}
			continue
		}
		sentAny = true
	}
	if !sentAny && permErr != nil {
		return permErr
	}
	return nil
}

func stopDesktopAppOS(ctx context.Context, opts DesktopStopOptions, strictTarget string) error {
	customApp := configuredDesktopAppPath()
	selfPID := os.Getpid()
	queryTargets := func() (darwinStopTargets, error) {
		raw, err := darwinStopPSFn()
		if err != nil {
			return darwinStopTargets{}, err
		}
		return parseDarwinStopTargets(raw, selfPID, customApp, strictTarget, opts.ConnectedPID), nil
	}

	targets, qErr := queryTargets()
	if qErr != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrDesktopStopNotRunning
	}
	if len(targets.AllTrackedPIDs) == 0 {
		return ErrDesktopStopNotRunning
	}

	// Step 1: Prefer AppleEvent graceful quit for standard non-strict app bundles.
	// If osascript fails (e.g. macOS Automation TCC -1743 under launchd/locked screen),
	// fall back to graceful SIGTERM on the verified main Electron process. NEVER SIGKILL.
	usedOsascriptOK := false
	if strictTarget == "" && len(targets.StandardAppNames) > 0 {
		allOK := true
		for _, appName := range targets.StandardAppNames {
			if err := darwinStopOsascriptFn(ctx, appName); err != nil {
				allOK = false
			}
		}
		usedOsascriptOK = allOK
	}

	if !usedOsascriptOK {
		signalTargets := targets.MainDesktopPIDs
		if len(signalTargets) == 0 {
			signalTargets = targets.DesktopPIDs
		}
		if len(signalTargets) == 0 && opts.ConnectedPID > 0 && targets.ConnectedMatched {
			signalTargets = []int{opts.ConnectedPID}
		}
		if len(signalTargets) == 0 {
			signalTargets = targets.AllTrackedPIDs
		}
		if err := sendGracefulTermPIDsDarwin(signalTargets); err != nil {
			return err
		}
	}

	exited := waitUntilStopCondition(ctx, opts.WaitTimeout, darwinStopPollInterval, func() bool {
		cur, err := queryTargets()
		return err == nil && len(cur.AllTrackedPIDs) == 0
	})
	if exited {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return ErrDesktopStopTimedOut
}

func stopExternalCLIOS(ctx context.Context, pid int, waitTimeout time.Duration) error {
	if !pidAlive(pid) {
		return ErrDesktopStopNotRunning
	}
	if err := darwinStopSignalFn(pid, syscall.SIGTERM); err != nil {
		if errors.Is(err, syscall.ESRCH) {
			return ErrDesktopStopNotRunning
		}
		if errors.Is(err, syscall.EPERM) {
			return ErrDesktopStopPermissionDenied
		}
		return err
	}
	if waitUntilStopCondition(ctx, waitTimeout, darwinStopPollInterval, func() bool { return !pidAlive(pid) }) {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return ErrDesktopStopTimedOut
}
