//go:build linux

package inspector

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"time"
)

var (
	linuxStopPSFn = func() (string, error) {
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
	linuxStopSystemctlFn = func(ctx context.Context, args ...string) error {
		qCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		fullArgs := append([]string{"--user"}, args...)
		return exec.CommandContext(qCtx, "systemctl", fullArgs...).Run()
	}
	linuxStopSignalFn = func(pid int, sig syscall.Signal) error {
		return syscall.Kill(pid, sig)
	}
	linuxStopPollInterval = 250 * time.Millisecond
)

func probeDesktopStopCapabilityOS() DesktopStopCapability {
	return DesktopStopCapability{CanStop: true}
}

func activeLinuxStopServices(ctx context.Context) []string {
	var active []string
	for _, svc := range linuxAntigravityUserServices {
		if linuxStopSystemctlFn(ctx, "is-active", "--quiet", svc) == nil {
			active = append(active, svc)
		}
	}
	return active
}

func sendGracefulTermPIDsLinux(pids []int) error {
	seen := make(map[int]bool, len(pids))
	var permErr error
	sentAny := false
	for _, pid := range pids {
		if pid <= 0 || seen[pid] {
			continue
		}
		seen[pid] = true
		if err := linuxStopSignalFn(pid, syscall.SIGTERM); err != nil {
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
	queryTargets := func() (linuxStopTargets, error) {
		raw, err := linuxStopPSFn()
		if err != nil {
			return linuxStopTargets{}, err
		}
		return parseLinuxStopTargets(raw, selfPID, customApp, strictTarget, opts.ConnectedPID), nil
	}

	var activeSvcs []string
	if strictTarget == "" {
		activeSvcs = activeLinuxStopServices(ctx)
	}
	targets, qErr := queryTargets()
	if qErr != nil && len(activeSvcs) == 0 {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrDesktopStopNotRunning
	}
	if len(activeSvcs) == 0 && len(targets.AllTrackedPIDs) == 0 {
		return ErrDesktopStopNotRunning
	}

	if len(activeSvcs) > 0 && len(targets.DesktopPIDs) == 0 {
		for _, svc := range activeSvcs {
			_ = linuxStopSystemctlFn(ctx, "stop", svc)
		}
	} else {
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
		if err := sendGracefulTermPIDsLinux(signalTargets); err != nil {
			return err
		}
	}

	// Pure graceful wait — NEVER escalate to SIGKILL.
	exited := waitUntilStopCondition(ctx, opts.WaitTimeout, linuxStopPollInterval, func() bool {
		if strictTarget == "" && len(activeLinuxStopServices(ctx)) > 0 {
			return false
		}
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
	// If running via systemd user service, stop the unit cleanly so systemd does not restart it.
	for _, svc := range activeLinuxStopServices(ctx) {
		_ = linuxStopSystemctlFn(ctx, "stop", svc)
	}
	if pidAlive(pid) {
		if err := linuxStopSignalFn(pid, syscall.SIGTERM); err != nil {
			if errors.Is(err, syscall.ESRCH) {
				return ErrDesktopStopNotRunning
			}
			if errors.Is(err, syscall.EPERM) {
				return ErrDesktopStopPermissionDenied
			}
			return err
		}
	}
	if waitUntilStopCondition(ctx, waitTimeout, linuxStopPollInterval, func() bool { return !pidAlive(pid) }) {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return ErrDesktopStopTimedOut
}
