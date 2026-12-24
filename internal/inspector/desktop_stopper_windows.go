//go:build windows

package inspector

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/procutil"
)

var (
	windowsStopQueryCIMFn = func(ctx context.Context, customPath string) (string, error) {
		filter := `$_.Name -like 'Antigravity*' -or $_.Name -like 'language_server*' -or $_.Name -eq 'agy.exe' -or $_.Name -eq 'antigravity-cli.exe'`
		if customPath != "" {
			base := filepath.Base(strings.ReplaceAll(strings.TrimSpace(customPath), `\`, "/"))
			if isSafeWinStopExeName(base) && !isWindowsStopIgnoredName(strings.ToLower(base)) {
				filter += fmt.Sprintf(" -or $_.Name -eq '%s'", base)
			}
		}
		psScript := fmt.Sprintf(
			`$ProgressPreference='SilentlyContinue'; [Console]::OutputEncoding=[System.Text.Encoding]::UTF8; Get-CimInstance Win32_Process | Where-Object { %s } | Select-Object ProcessId,Name,ExecutablePath,CommandLine | ConvertTo-Json -Compress`,
			filter,
		)
		qCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
		defer cancel()
		out, err := procutil.HideWindow(exec.CommandContext(qCtx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", psScript)).Output()
		return string(out), err
	}
	windowsStopTasklistFn = func(ctx context.Context) (string, error) {
		qCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		out, err := procutil.HideWindow(exec.CommandContext(qCtx, "tasklist", "/fo", "csv", "/nh")).Output()
		return string(out), err
	}
	// Graceful WM_CLOSE only — strictly NEVER pass /F.
	windowsStopGracefulPIDFn = func(ctx context.Context, pid int) (string, error) {
		qCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		out, err := procutil.HideWindow(exec.CommandContext(qCtx, "taskkill", "/PID", strconv.Itoa(pid))).CombinedOutput()
		return string(out), err
	}
	windowsStopCheckKeepInMenuBarFn = func(targets windowsStopTargets, strictTarget string) bool {
		appData := strings.TrimSpace(os.Getenv("APPDATA"))
		home, _ := os.UserHomeDir()
		paths := windowsAppStorageCandidatePaths(targets.UserDataDirs, strings.TrimSpace(strictTarget) != "", appData, home)
		return detectWindowsKeepInMenuBar(paths)
	}
	windowsStopPollInterval = 250 * time.Millisecond
)

func isSafeWinStopExeName(name string) bool {
	if name == "" || len(name) > 128 || !strings.HasSuffix(strings.ToLower(name), ".exe") {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == '.' || c == '_' || c == '-' || c == ' '
		if !ok {
			return false
		}
	}
	return true
}

func isWindowsAccessDeniedOutput(out string) bool {
	lower := strings.ToLower(out)
	return strings.Contains(lower, "access is denied") ||
		strings.Contains(lower, "拒绝访问") ||
		strings.Contains(lower, "アクセスが拒否")
}

func probeDesktopStopCapabilityOS() DesktopStopCapability {
	return DesktopStopCapability{CanStop: true}
}

func stopDesktopAppOS(ctx context.Context, opts DesktopStopOptions, strictTarget string) error {
	customApp := configuredDesktopAppPath()
	selfPID := os.Getpid()
	queryTargets := func() (windowsStopTargets, error) {
		raw, cimErr := windowsStopQueryCIMFn(ctx, customApp)
		if cimErr == nil {
			return parseWindowsStopTargets(raw, selfPID, customApp, strictTarget, opts.ConnectedPID), nil
		}
		// In strict profile mode, tasklist CSV cannot provide ExecutablePath so falling back
		// would always return an empty target list and falsely look like "exited".
		if strings.TrimSpace(strictTarget) != "" {
			return windowsStopTargets{}, cimErr
		}
		if raw, err := windowsStopTasklistFn(ctx); err == nil {
			return parseWindowsStopTasklistCSV(raw, selfPID, customApp, strictTarget), nil
		} else {
			return windowsStopTargets{}, err
		}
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

	closeTargets := targets.MainDesktopPIDs
	if len(closeTargets) == 0 {
		closeTargets = targets.DesktopPIDs
	}
	if len(closeTargets) == 0 {
		// No GUI desktop process found (e.g. external windowless language_server/agy):
		// without /F, Windows taskkill cannot gracefully terminate console processes.
		return ErrDesktopStopTimedOut
	}

	seen := make(map[int]bool, len(closeTargets))
	var permErr error
	sentAny := false
	for _, pid := range closeTargets {
		if pid <= 0 || seen[pid] {
			continue
		}
		seen[pid] = true
		out, err := windowsStopGracefulPIDFn(ctx, pid)
		if err != nil {
			if isWindowsAccessDeniedOutput(out) {
				permErr = ErrDesktopStopPermissionDenied
			}
			continue
		}
		sentAny = true
	}
	if !sentAny && permErr != nil {
		return permErr
	}

	classifyTimeoutErr := func(t windowsStopTargets) error {
		if windowsStopCheckKeepInMenuBarFn(t, strictTarget) {
			return ErrDesktopStopKeepInMenuBar
		}
		return ErrDesktopStopWindowsTimedOut
	}

	// If no process accepted WM_CLOSE (e.g. Antigravity is already hidden in the system tray
	// with zero top-level windows), re-check once and fail fast instead of polling for the full timeout.
	if !sentAny {
		cur, err := queryTargets()
		if err == nil && len(cur.AllTrackedPIDs) == 0 {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if len(cur.UserDataDirs) == 0 {
			cur.UserDataDirs = targets.UserDataDirs
		}
		return classifyTimeoutErr(cur)
	}

	// Pure graceful wait — NEVER escalate to taskkill /F.
	exited := waitUntilStopCondition(ctx, opts.WaitTimeout, windowsStopPollInterval, func() bool {
		cur, err := queryTargets()
		return err == nil && len(cur.AllTrackedPIDs) == 0
	})
	if exited {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return classifyTimeoutErr(targets)
}

func stopExternalCLIOS(ctx context.Context, pid int, waitTimeout time.Duration) error {
	if !pidAlive(pid) {
		return ErrDesktopStopNotRunning
	}
	// Try graceful taskkill without /F; if Windows refuses because it is a console process,
	// fail safely without /F (mgy-managed CLI uses CLISupervisor.PauseManaged instead).
	out, err := windowsStopGracefulPIDFn(ctx, pid)
	if err != nil {
		if isWindowsAccessDeniedOutput(out) {
			return ErrDesktopStopPermissionDenied
		}
		return ErrDesktopStopTimedOut
	}
	if waitUntilStopCondition(ctx, waitTimeout, windowsStopPollInterval, func() bool { return !pidAlive(pid) }) {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return ErrDesktopStopTimedOut
}
