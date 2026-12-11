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
	"unsafe"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/logx"
	"antigravity-mobile/internal/service"
	"antigravity-mobile/internal/updater"
)

const (
	winServiceDetectTimeout = 10 * time.Second
	winHelperLaunchTimeout  = 15 * time.Second

	winProcessTerminate               = 0x0001
	winProcessQueryLimitedInformation = 0x1000
	winStillActive                    = 259
	winErrInvalidParameter            = syscall.Errno(87)
)

var (
	modKernel32Restart    = syscall.NewLazyDLL("kernel32.dll")
	procIsProcessInJobWin = modKernel32Restart.NewProc("IsProcessInJob")
)

// isCurrentProcessInJob reports whether the current process is assigned to any Windows Job Object
// (such as a Windows Task Scheduler job that terminates all child processes on exit).
func isCurrentProcessInJob() bool {
	if procIsProcessInJobWin.Find() != nil {
		return false
	}
	hProc, err := syscall.GetCurrentProcess()
	if err != nil {
		return false
	}
	var inJob int32
	r1, _, _ := procIsProcessInJobWin.Call(uintptr(hProc), 0, uintptr(unsafe.Pointer(&inJob)))
	return r1 != 0 && inJob != 0
}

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

// checkWindowsProcessExited reports whether pid has already terminated.
// ERROR_INVALID_PARAMETER (87) from OpenProcess means Windows has already reaped the PID.
// Access-denied or other transient errors conservatively report exited=false so the caller
// continues polling the readiness marker until timeout.
func checkWindowsProcessExited(pid int) (exited bool, exitCode uint32) {
	if pid <= 0 {
		return false, 0
	}
	h, err := syscall.OpenProcess(winProcessQueryLimitedInformation, false, uint32(pid))
	if err != nil {
		if errno, ok := err.(syscall.Errno); ok && errno == winErrInvalidParameter {
			return true, 0
		}
		return false, 0
	}
	defer syscall.CloseHandle(h)

	var code uint32
	if err := syscall.GetExitCodeProcess(h, &code); err != nil {
		return false, 0
	}
	if code == winStillActive {
		return false, 0
	}
	return true, code
}

// terminateWindowsProcessBestEffort kills a helper process that failed its readiness handshake
// so a slow-starting helper cannot race with a subsequent fallback strategy.
func terminateWindowsProcessBestEffort(pid int) {
	if pid <= 0 {
		return
	}
	h, err := syscall.OpenProcess(winProcessTerminate, false, uint32(pid))
	if err != nil {
		return
	}
	defer syscall.CloseHandle(h)
	_ = syscall.TerminateProcess(h, 1)
}

func runHiddenPowerShellEncodedStdout(ctx context.Context, timeout time.Duration, script string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	encoded := service.EncodePowerShellCommand(script)
	cmd := exec.CommandContext(cctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-EncodedCommand", encoded)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: winCreateNoWindow,
	}
	out, err := cmd.Output()
	return string(out), err
}

// launchWindowsHelperViaWMI asks WmiPrvSE.exe (via WMI Win32_Process.Create) to spawn the
// hidden restart helper completely outside the current Task Scheduler Job Object, then verifies
// that the helper survives AV/HIPS startup interception and signals readyPath before returning.
func launchWindowsHelperViaWMI(ctx context.Context, helper windowsStagedHelper, workDir, readyPath string) (int, error) {
	launcherScript := buildWindowsWMILaunchScript(helper, workDir)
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
	if err := waitForWindowsHelperReady(readyPath, winHelperReadyTimeout, winHelperReadyPollInterval, func() (bool, uint32) {
		return checkWindowsProcessExited(pid)
	}); err != nil {
		terminateWindowsProcessBestEffort(pid)
		return pid, fmt.Errorf("wmi helper readiness handshake failed (pid=%d): %w", pid, err)
	}
	return pid, nil
}

// launchWindowsTaskRestartViaOneShotTask registers a short-lived one-shot scheduled task
// mirroring the main task's Principal (UserId, LogonType, RunLevel) as a fallback when WMI
// is disabled or blocked. Task Scheduler executes it in a fresh Job Object after ~2 seconds.
func launchWindowsTaskRestartViaOneShotTask(ctx context.Context, taskName, onceTaskName string, helper windowsStagedHelper) error {
	script := buildWindowsOneShotTaskScript(taskName, onceTaskName, helper, findWindowsConhostPath())
	stdout, err := runHiddenPowerShellEncodedStdout(ctx, winHelperLaunchTimeout, script)
	if err != nil {
		return fmt.Errorf("register one-shot restart task failed: %w (stdout=%q)", err, strings.TrimSpace(stdout))
	}
	if !parseWindowsOneShotOutput(stdout) {
		return fmt.Errorf("unexpected one-shot task registration output: %q", strings.TrimSpace(stdout))
	}
	return nil
}

func launchWindowsHelperDirect(helper windowsStagedHelper, breakaway bool, readyPath string) (int, error) {
	cmd := exec.Command("powershell.exe", buildWindowsHelperExecArgs(helper)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windowsDirectHelperCreationFlags(breakaway),
	}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := 0
	if cmd.Process != nil {
		pid = cmd.Process.Pid
	}
	if err := waitForWindowsHelperReady(readyPath, winHelperReadyTimeout, winHelperReadyPollInterval, func() (bool, uint32) {
		return checkWindowsProcessExited(pid)
	}); err != nil {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Process.Release()
		} else {
			terminateWindowsProcessBestEffort(pid)
		}
		return pid, fmt.Errorf("direct helper readiness handshake failed (pid=%d): %w", pid, err)
	}
	if cmd.Process != nil {
		_ = cmd.Process.Release()
	}
	return pid, nil
}

// stageWindowsHelperCommand writes script to a private self-deleting .ps1 file and returns
// a compact single-line -Command stager (avoiding -WindowStyle Hidden and -EncodedCommand and
// staying well below CreateProcessW's 32,767-char ceiling), along with a cleanup function to
// remove the temp script if launching the helper fails.
func stageWindowsHelperCommand(scriptDir, script string) (helper windowsStagedHelper, cleanup func()) {
	scriptPath, err := writeWindowsRestartHelperScriptFile(scriptDir, script)
	if err != nil {
		slog.Warn("⚠️ [SelfRestart] 写入临时重启脚本失败，回退内联编码", "err", err)
		return windowsStagedHelper{
			EncodedFallback: service.EncodePowerShellCommand(script),
		}, func() {}
	}
	return windowsStagedHelper{
			CommandArg: buildWindowsScriptStager(scriptPath),
		}, func() {
			_ = os.Remove(scriptPath)
		}
}

func newWindowsRestartReadyMarker(scriptDir string) (readyPath string, cleanup func()) {
	path, err := createWindowsRestartReadyFile(scriptDir)
	if err != nil {
		slog.Warn("⚠️ [SelfRestart] 创建重启助手就绪标记失败，跳过握手校验", "err", err)
		return "", func() {}
	}
	return path, func() {
		_ = os.Remove(path)
	}
}

// performSelfRestart hands off restart to an out-of-job helper that waits for the current PID
// to exit (releasing listening ports) and then restarts either the Windows scheduled service
// or mgy.exe directly. When under Windows Task Scheduler (or any enclosing Job Object),
// helpers are never spawned in-job so they cannot be terminated when the old process exits.
// rotLog (if non-nil) stays open throughout restart handoff so failure diagnostics are persisted
// to service.log, then is flushed and closed before process exit.
func performSelfRestart(binaryPath string, rotLog *logx.RotatingFileWriter) {
	logPath := ""
	if rotLog != nil {
		logPath = strings.TrimSpace(rotLog.Path())
	}
	if logPath == "" {
		logPath = service.DefaultLogPath(config.GetDataDir())
	}
	exitCode := performSelfRestartWithTask(binaryPath, service.DefaultWindowsTaskName, os.Args[1:], logPath)
	if rotLog != nil {
		_ = rotLog.Close()
	}
	if exitCode != 0 {
		os.Exit(exitCode)
	}
}

func performSelfRestartWithTask(binaryPath, taskName string, args []string, logPath string) int {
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
	scriptDir := filepath.Dir(strings.TrimSpace(logPath))
	if scriptDir == "" || scriptDir == "." {
		scriptDir = filepath.Join(config.GetDataDir(), "logs")
	}

	useService := isRunningUnderWindowsTask(ctx, taskName)
	inJob := isCurrentProcessInJob()

	if useService {
		// 1. Primary path: WMI Win32_Process.Create spawns the helper under WmiPrvSE.exe,
		//    completely outside the Task Scheduler Job Object (~1-2s restart, no temp tasks),
		//    verified with a readiness handshake so AV/HIPS silent kills fall back immediately.
		wmiReadyPath, cleanupWMIReady := newWindowsRestartReadyMarker(scriptDir)
		helperScript := buildWindowsTaskRestartHelperScript(pid, taskName, "", target, args, workDir, logPath, wmiReadyPath)
		wmiHelper, cleanupHelper := stageWindowsHelperCommand(scriptDir, helperScript)
		helperPID, err := launchWindowsHelperViaWMI(ctx, wmiHelper, "", wmiReadyPath)
		cleanupWMIReady()
		if err == nil {
			slog.Info("🚀 [SelfRestart] 已交接给后台重启助手，当前旧进程即将退出...",
				"binary", target, "service", true, "strategy", "wmi", "helper_pid", helperPID)
			return 0
		}
		cleanupHelper()
		slog.Warn("⚠️ [SelfRestart] WMI 脱离 Job Object 拉起重启助手失败，切换一次性计划任务兜底",
			"task", taskName, "err", err)

		// 2. Fallback path: register a principal-matched (or InteractiveToken fallback) one-shot
		//    scheduled task that runs in its own Job Object ~2s later and deletes itself.
		onceTaskName := windowsRestartOnceTaskName(taskName)
		onceScript := buildWindowsTaskRestartHelperScript(pid, taskName, onceTaskName, target, args, workDir, logPath, "")
		onceHelper, cleanupOnce := stageWindowsHelperCommand(scriptDir, onceScript)
		if err := launchWindowsTaskRestartViaOneShotTask(ctx, taskName, onceTaskName, onceHelper); err == nil {
			slog.Info("🚀 [SelfRestart] 已交接给后台重启助手，当前旧进程即将退出...",
				"binary", target, "service", true, "strategy", "oneshot_task", "once_task", onceTaskName)
			return 0
		} else {
			cleanupOnce()
			slog.Warn("⚠️ [SelfRestart] 一次性计划任务注册失败，尝试 Breakaway 脱离 Job Object 兜底",
				"task", taskName, "err", err)
		}

		// 3. Last-resort out-of-job attempt: CREATE_BREAKAWAY_FROM_JOB only.
		//    NEVER fall back to in-job direct spawn here — Task Scheduler kills in-job children
		//    when mgy.exe exits, leaving the gateway permanently stopped with exit code 0.
		breakawayReadyPath, cleanupBreakawayReady := newWindowsRestartReadyMarker(scriptDir)
		spawnScript := buildWindowsSpawnRestartHelperScript(pid, target, args, workDir, logPath, breakawayReadyPath)
		spawnHelper, cleanupSpawn := stageWindowsHelperCommand(scriptDir, spawnScript)
		helperPID, err = launchWindowsHelperDirect(spawnHelper, true, breakawayReadyPath)
		cleanupBreakawayReady()
		if err == nil {
			slog.Info("🚀 [SelfRestart] 已交接给后台重启助手，当前旧进程即将退出...",
				"binary", target, "service", true, "strategy", "direct_breakaway", "helper_pid", helperPID)
			return 0
		}
		cleanupSpawn()
		slog.Error("❌ [SelfRestart] 无法在计划任务 Job Object 外拉起新版本重启助手，请手动执行 mgy service start",
			"task", taskName, "err", err)
		return 1
	}

	// Standalone / HKCU Run path: preserve args & working directory.
	// Prepare a fresh temp script + ready marker per attempt so cleaning up a failed attempt
	// never invalidates the staged script of a subsequent fallback strategy.
	prepareSpawnAttempt := func() (helper windowsStagedHelper, readyPath string, cleanupScript func(), cleanupReady func()) {
		readyPath, cleanupReady = newWindowsRestartReadyMarker(scriptDir)
		spawnScript := buildWindowsSpawnRestartHelperScript(pid, target, args, workDir, logPath, readyPath)
		helper, cleanupScript = stageWindowsHelperCommand(scriptDir, spawnScript)
		return helper, readyPath, cleanupScript, cleanupReady
	}

	{
		spawnHelper, readyPath, cleanupScript, cleanupReady := prepareSpawnAttempt()
		helperPID, err := launchWindowsHelperDirect(spawnHelper, true, readyPath)
		cleanupReady()
		if err == nil {
			slog.Info("🚀 [SelfRestart] 已交接给后台重启助手，当前旧进程即将退出...",
				"binary", target, "service", false, "strategy", "direct_breakaway", "helper_pid", helperPID)
			return 0
		}
		cleanupScript()
		slog.Warn("⚠️ [SelfRestart] Breakaway 直启重启助手失败，尝试 WMI 兜底", "err", err)
	}
	{
		spawnHelper, readyPath, cleanupScript, cleanupReady := prepareSpawnAttempt()
		helperPID, err := launchWindowsHelperViaWMI(ctx, spawnHelper, workDir, readyPath)
		cleanupReady()
		if err == nil {
			slog.Info("🚀 [SelfRestart] 已交接给后台重启助手，当前旧进程即将退出...",
				"binary", target, "service", false, "strategy", "wmi", "helper_pid", helperPID)
			return 0
		}
		cleanupScript()
		slog.Warn("⚠️ [SelfRestart] WMI 拉起重启助手失败，继续尝试后续兜底策略", "err", err)
	}
	if inJob {
		// Current process is inside a Job Object even though task detection returned false
		// (e.g. non-elevated ACL blocked GetTask). Escape via a one-shot task that tries
		// restarting the scheduled task first, falls back to direct spawn, and deletes itself.
		onceTaskName := windowsRestartOnceTaskName(taskName)
		inJobScript := buildWindowsTaskRestartHelperScript(pid, taskName, onceTaskName, target, args, workDir, logPath, "")
		inJobHelper, cleanupInJob := stageWindowsHelperCommand(scriptDir, inJobScript)
		if err := launchWindowsTaskRestartViaOneShotTask(ctx, taskName, onceTaskName, inJobHelper); err == nil {
			slog.Info("🚀 [SelfRestart] 已交接给后台重启助手，当前旧进程即将退出...",
				"binary", target, "service", false, "strategy", "oneshot_task_in_job", "once_task", onceTaskName)
			return 0
		} else {
			cleanupInJob()
			slog.Error("❌ [SelfRestart] 当前进程位于受限 Job Object 内且所有脱离重启策略均失败，请手动重启 mgy.exe 或运行 mgy service start",
				"err", err)
			return 1
		}
	}
	{
		spawnHelper, readyPath, cleanupScript, cleanupReady := prepareSpawnAttempt()
		helperPID, err := launchWindowsHelperDirect(spawnHelper, false, readyPath)
		cleanupReady()
		if err == nil {
			slog.Info("🚀 [SelfRestart] 已交接给后台重启助手，当前旧进程即将退出...",
				"binary", target, "service", false, "strategy", "direct", "helper_pid", helperPID)
			return 0
		}
		cleanupScript()
		slog.Error("❌ [SelfRestart] 拉起新版本重启助手失败，请手动重启 mgy.exe", "err", err)
		return 1
	}
}
