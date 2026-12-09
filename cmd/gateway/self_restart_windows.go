//go:build windows

package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/logx"
	"antigravity-mobile/internal/service"
	"antigravity-mobile/internal/updater"
)

const (
	winCreateNewProcessGroup  = 0x00000200
	winDetachedProcess        = 0x00000008
	winCreateNoWindow         = 0x08000000
	winCreateBreakawayFromJob = 0x01000000

	winServiceDetectTimeout = 10 * time.Second
	winHelperLaunchTimeout  = 15 * time.Second
)

func detectSelfRestartMode(ctx context.Context) string {
	if isRunningUnderWindowsService(ctx) {
		return "service"
	}
	return "spawn"
}

func isRunningUnderWindowsService(ctx context.Context) bool {
	return isRunningUnderWindowsTask(ctx, service.DefaultWindowsTaskName)
}

func isRunningUnderWindowsTask(ctx context.Context, taskName string) bool {
	cctx, cancel := context.WithTimeout(ctx, winServiceDetectTimeout)
	defer cancel()
	if !service.IsWindowsScheduledTaskRunning(cctx, taskName) {
		return false
	}
	curDataDir := config.GetDataDir()
	if taskDir, ok := queryWindowsTaskDataDir(cctx, taskName); ok {
		return sameFilePath(taskDir, curDataDir)
	}
	// If schtasks /query /xml is restricted (e.g. non-elevated S4U ACL), only match the default
	// gateway instance so --profile / custom --data-dir gateways never restart the wrong service.
	return config.ActiveProfile() == "" && isDefaultGatewayDataDir(curDataDir)
}

func findWindowsConhostPath() string {
	sysRoot := strings.TrimSpace(os.Getenv("SystemRoot"))
	if sysRoot == "" {
		sysRoot = `C:\Windows`
	}
	candidate := filepath.Join(sysRoot, "System32", "conhost.exe")
	if fi, err := os.Stat(candidate); err == nil && !fi.IsDir() {
		return candidate
	}
	return ""
}

func runHiddenPowerShellEncodedStdout(ctx context.Context, timeout time.Duration, script string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	encoded := service.EncodePowerShellCommand(script)
	cmd := exec.CommandContext(cctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-EncodedCommand", encoded)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: winCreateNoWindow,
	}
	out, err := cmd.Output()
	return string(out), err
}

// launchWindowsHelperViaWMI asks WmiPrvSE.exe (via WMI Win32_Process.Create) to spawn the
// hidden restart helper completely outside the current Task Scheduler Job Object.
func launchWindowsHelperViaWMI(ctx context.Context, helperEncodedCmd, workDir string) (int, error) {
	launcherScript := buildWindowsWMILaunchScript(helperEncodedCmd, workDir)
	stdout, err := runHiddenPowerShellEncodedStdout(ctx, winHelperLaunchTimeout, launcherScript)
	if err != nil {
		return 0, fmt.Errorf("wmi launcher failed: %w (stdout=%q)", err, strings.TrimSpace(stdout))
	}
	rv, pid, ok := parseWindowsWMILaunchOutput(stdout)
	if !ok {
		return 0, fmt.Errorf("unexpected wmi launcher output: %q", strings.TrimSpace(stdout))
	}
	if rv != 0 || pid <= 0 {
		return 0, fmt.Errorf("Win32_Process.Create returned code %d (pid=%d)", rv, pid)
	}
	return pid, nil
}

// launchWindowsTaskRestartViaOneShotTask registers a short-lived one-shot scheduled task
// mirroring the main task's Principal (UserId, LogonType, RunLevel) as a fallback when WMI
// is disabled or blocked. Task Scheduler executes it in a fresh Job Object after ~2 seconds.
func launchWindowsTaskRestartViaOneShotTask(ctx context.Context, taskName, onceTaskName, helperEncodedCmd string) error {
	script := buildWindowsOneShotTaskScript(taskName, onceTaskName, helperEncodedCmd, findWindowsConhostPath())
	stdout, err := runHiddenPowerShellEncodedStdout(ctx, winHelperLaunchTimeout, script)
	if err != nil {
		return fmt.Errorf("register one-shot restart task failed: %w (stdout=%q)", err, strings.TrimSpace(stdout))
	}
	if !parseWindowsOneShotOutput(stdout) {
		return fmt.Errorf("unexpected one-shot task registration output: %q", strings.TrimSpace(stdout))
	}
	return nil
}

func launchWindowsHelperDirect(helperEncodedCmd string, breakaway bool) (int, error) {
	flags := uint32(winCreateNewProcessGroup | winDetachedProcess | winCreateNoWindow)
	if breakaway {
		flags |= winCreateBreakawayFromJob
	}
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-EncodedCommand", helperEncodedCmd)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: flags,
	}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := 0
	if cmd.Process != nil {
		pid = cmd.Process.Pid
		_ = cmd.Process.Release()
	}
	return pid, nil
}

// performSelfRestart hands off restart to an out-of-job helper that waits for the current PID
// to exit (releasing listening ports) and then restarts either the Windows scheduled service
// or mgy.exe directly. When under Windows Task Scheduler, all relaunch helpers are spawned
// outside the Task Scheduler Job Object so they survive old process exit.
// rotLog (if non-nil) stays open throughout restart handoff so failure diagnostics are persisted
// to service.log, then is flushed and closed before process exit.
func performSelfRestart(binaryPath string, rotLog *logx.RotatingFileWriter) {
	exitCode := performSelfRestartWithTask(binaryPath, service.DefaultWindowsTaskName, os.Args[1:])
	if rotLog != nil {
		_ = rotLog.Close()
	}
	if exitCode != 0 {
		os.Exit(exitCode)
	}
}

func performSelfRestartWithTask(binaryPath, taskName string, args []string) int {
	target := strings.TrimSpace(binaryPath)
	if target == "" {
		if resolved, err := updater.ResolveExecutablePath(""); err == nil {
			target = resolved
		}
	}
	if target == "" {
		slog.Error("❌ [SelfRestart] 无法解析新版本可执行文件路径，请手动重启 mgy.exe")
		return 1
	}

	pid := os.Getpid()
	ctx := context.Background()
	workDir, _ := os.Getwd()
	useService := isRunningUnderWindowsTask(ctx, taskName)

	if useService {
		// 1. Primary path: WMI Win32_Process.Create spawns the helper under WmiPrvSE.exe,
		//    completely outside the Task Scheduler Job Object (~1-2s restart, no temp tasks).
		helperScript := buildWindowsTaskRestartHelperScript(pid, taskName, "", target, args, workDir)
		encodedHelper := service.EncodePowerShellCommand(helperScript)
		if helperPID, err := launchWindowsHelperViaWMI(ctx, encodedHelper, ""); err == nil {
			slog.Info("🚀 [SelfRestart] 已交接给后台重启助手，当前旧进程即将退出...",
				"binary", target, "service", true, "strategy", "wmi", "helper_pid", helperPID)
			return 0
		} else {
			slog.Warn("⚠️ [SelfRestart] WMI 脱离 Job Object 拉起重启助手失败，切换一次性计划任务兜底",
				"task", taskName, "err", err)
		}

		// 2. Fallback path: register a principal-matched (or InteractiveToken fallback) one-shot
		//    scheduled task that runs in its own Job Object ~2s later and deletes itself.
		onceTaskName := windowsRestartOnceTaskName(taskName)
		onceScript := buildWindowsTaskRestartHelperScript(pid, taskName, onceTaskName, target, args, workDir)
		encodedOnce := service.EncodePowerShellCommand(onceScript)
		if err := launchWindowsTaskRestartViaOneShotTask(ctx, taskName, onceTaskName, encodedOnce); err == nil {
			slog.Info("🚀 [SelfRestart] 已交接给后台重启助手，当前旧进程即将退出...",
				"binary", target, "service", true, "strategy", "oneshot_task", "once_task", onceTaskName)
			return 0
		} else {
			slog.Warn("⚠️ [SelfRestart] 一次性计划任务注册失败，降级尝试直接拉起新版本网关进程",
				"task", taskName, "err", err)
		}
	}

	// Standalone / HKCU Run / last-resort service fallback: preserve args & working directory.
	spawnScript := buildWindowsSpawnRestartHelperScript(pid, target, args, workDir)
	encodedSpawn := service.EncodePowerShellCommand(spawnScript)

	if helperPID, err := launchWindowsHelperDirect(encodedSpawn, true); err == nil {
		slog.Info("🚀 [SelfRestart] 已交接给后台重启助手，当前旧进程即将退出...",
			"binary", target, "service", false, "strategy", "direct_breakaway", "helper_pid", helperPID)
		return 0
	}
	if helperPID, err := launchWindowsHelperViaWMI(ctx, encodedSpawn, workDir); err == nil {
		slog.Info("🚀 [SelfRestart] 已交接给后台重启助手，当前旧进程即将退出...",
			"binary", target, "service", false, "strategy", "wmi", "helper_pid", helperPID)
		return 0
	}
	if helperPID, err := launchWindowsHelperDirect(encodedSpawn, false); err == nil {
		slog.Info("🚀 [SelfRestart] 已交接给后台重启助手，当前旧进程即将退出...",
			"binary", target, "service", false, "strategy", "direct", "helper_pid", helperPID)
		return 0
	} else {
		slog.Error("❌ [SelfRestart] 拉起新版本重启助手失败，请手动重启 mgy.exe", "err", err)
		return 1
	}
}
