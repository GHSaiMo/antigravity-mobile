//go:build windows

package main

import (
	"bytes"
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
	winNativeProbeTimeout   = 8 * time.Second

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
			// Sentinel 0xFFFFFFFF indicates the process was already reaped before first poll
			// (e.g. killed immediately by AV/HIPS) rather than a confirmed exit_code=0.
			return true, ^uint32(0)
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
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		errTxt := strings.TrimSpace(stderr.String())
		if errTxt != "" {
			return stdout.String(), fmt.Errorf("%w (stderr=%q)", err, errTxt)
		}
		return stdout.String(), err
	}
	return stdout.String(), nil
}

// probeNativeSelfRestartHelper verifies (~15ms) that target supports the built-in
// `mgy __self-restart-helper` subcommand. Upgrades (>= v1.4.0-beta.4) return true and avoid
// PowerShell helper stagers entirely; downgrades to older versions return false and fall back
// cleanly to the PowerShell helper.
func probeNativeSelfRestartHelper(ctx context.Context, binaryPath string) bool {
	target := strings.TrimSpace(binaryPath)
	if target == "" {
		return false
	}
	cctx, cancel := context.WithTimeout(ctx, winNativeProbeTimeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, target, buildSelfRestartHelperArgs(selfRestartHelperConfig{Probe: true})...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: winCreateNoWindow,
	}
	out, err := cmd.Output()
	if err == nil && strings.Contains(string(out), selfRestartHelperProbeMark) {
		return true
	}
	slog.Warn("⚠️ [SelfRestart] 探测新版本原生重启助手未通过，回退 PowerShell 助手",
		"binary", target, "err", err)
	return false
}

func launchWindowsNativeHelperViaExplorer(target string, helperArgs []string, workDir, readyPath string) error {
	exe, argStr, _ := buildWindowsNativeHelperLaunch(target, helperArgs, findWindowsConhostPath(), true)
	if err := launchViaWindowsExplorerCOM(exe, argStr, workDir); err != nil {
		return err
	}
	if err := waitForWindowsHelperReady(readyPath, winHelperReadyTimeout, winHelperReadyPollInterval, nil); err != nil {
		return fmt.Errorf("explorer native helper readiness handshake failed: %w", err)
	}
	return nil
}

func launchWindowsHelperViaExplorer(helper windowsStagedHelper, workDir, readyPath string) error {
	psArgs := buildWindowsHelperPowerShellArgs(helper)
	exe := "powershell.exe"
	argStr := psArgs
	if ch := findWindowsConhostPath(); ch != "" {
		exe = ch
		argStr = "--headless powershell.exe " + psArgs
	}
	if err := launchViaWindowsExplorerCOM(exe, argStr, workDir); err != nil {
		return err
	}
	if err := waitForWindowsHelperReady(readyPath, winHelperReadyTimeout, winHelperReadyPollInterval, nil); err != nil {
		return fmt.Errorf("explorer ps helper readiness handshake failed: %w", err)
	}
	return nil
}

func launchWindowsNativeHelperViaWMI(ctx context.Context, target string, helperArgs []string, workDir, readyPath string) (int, error) {
	_, _, cmdLine := buildWindowsNativeHelperLaunch(target, helperArgs, "", false)
	pid, err := launchViaWindowsWMICOM(cmdLine, workDir)
	if err != nil {
		// Fall back to PowerShell WMI wrapper if SWbemLocator COM failed, still launching
		// the native mgy.exe binary (NOT powershell.exe) under WmiPrvSE.exe.
		launcherScript := buildWindowsWMILaunchCommandScript(cmdLine, workDir)
		stdout, psErr := runHiddenPowerShellEncodedStdout(ctx, winHelperLaunchTimeout, launcherScript)
		if psErr != nil {
			return 0, fmt.Errorf("wmi com failed (%v); ps wmi launcher failed: %w (stdout=%q)", err, psErr, strings.TrimSpace(stdout))
		}
		rv, psPID, ok := parseWindowsWMILaunchOutput(stdout)
		if !ok {
			return 0, fmt.Errorf("wmi com failed (%v); unexpected ps wmi output: %q", err, strings.TrimSpace(stdout))
		}
		if rv != 0 || psPID <= 0 {
			return 0, fmt.Errorf("Win32_Process.Create returned code %d (pid=%d)", rv, psPID)
		}
		pid = psPID
	}
	if err := waitForWindowsHelperReady(readyPath, winHelperReadyTimeout, winHelperReadyPollInterval, func() (bool, uint32) {
		return checkWindowsProcessExited(pid)
	}); err != nil {
		terminateWindowsProcessBestEffort(pid)
		return pid, fmt.Errorf("wmi native helper readiness handshake failed (pid=%d): %w", pid, err)
	}
	return pid, nil
}

func launchWindowsNativeHelperViaOneShotTask(ctx context.Context, taskName, onceTaskName, target string, helperArgs []string) error {
	script := buildWindowsOneShotNativeTaskScript(taskName, onceTaskName, target, helperArgs, findWindowsConhostPath())
	stdout, err := runHiddenPowerShellEncodedStdout(ctx, winHelperLaunchTimeout, script)
	if err != nil {
		return fmt.Errorf("register native one-shot restart task failed: %w (stdout=%q)", err, strings.TrimSpace(stdout))
	}
	if !parseWindowsOneShotOutput(stdout) {
		return fmt.Errorf("unexpected native one-shot task registration output: %q", strings.TrimSpace(stdout))
	}
	return nil
}

func launchWindowsNativeHelperDirect(target string, helperArgs []string, breakaway bool, readyPath string) (int, error) {
	cmd := exec.Command(target, helperArgs...)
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
		return pid, fmt.Errorf("direct native helper readiness handshake failed (pid=%d): %w", pid, err)
	}
	if cmd.Process != nil {
		_ = cmd.Process.Release()
	}
	return pid, nil
}

// launchWindowsHelperViaWMI asks WmiPrvSE.exe (via WMI Win32_Process.Create) to spawn the
// hidden PowerShell restart helper completely outside the current Task Scheduler Job Object,
// then verifies that the helper survives AV/HIPS startup interception and signals readyPath.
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
	hasNativeHelper := probeNativeSelfRestartHelper(ctx, target)

	if useService {
		// Preferred path: native Go out-of-job helper (`mgy.exe __self-restart-helper`), zero PowerShell.
		if hasNativeHelper {
			// 1. Primary Session-1 path: Explorer Desktop COM (zero Admin, zero WMI, zero PowerShell,
			//    zero Task Scheduler write ACL). Fails fast (~2ms) in Session 0.
			expReadyPath, cleanupExpReady := newWindowsRestartReadyMarker(scriptDir)
			expArgs := buildSelfRestartHelperArgs(selfRestartHelperConfig{
				WaitPID:     pid,
				TaskName:    taskName,
				ReadyPath:   expReadyPath,
				LogPath:     logPath,
				WorkDir:     workDir,
				GatewayArgs: args,
			})
			err := launchWindowsNativeHelperViaExplorer(target, expArgs, workDir, expReadyPath)
			cleanupExpReady()
			if err == nil {
				slog.Info("🚀 [SelfRestart] 已交接给后台原生重启助手，当前旧进程即将退出...",
					"binary", target, "service", true, "strategy", "explorer_com_native")
				return 0
			}
			slog.Warn("⚠️ [SelfRestart] Explorer COM 拉起原生重启助手失败，切换 WMI 兜底",
				"task", taskName, "err", err)

			// 2. WMI Win32_Process.Create launching native mgy.exe directly (works in Session 0 & 1,
			//    eliminates WmiPrvSE.exe -> powershell.exe AV/HIPS triggers).
			wmiReadyPath, cleanupWMIReady := newWindowsRestartReadyMarker(scriptDir)
			wmiArgs := buildSelfRestartHelperArgs(selfRestartHelperConfig{
				WaitPID:     pid,
				TaskName:    taskName,
				ReadyPath:   wmiReadyPath,
				LogPath:     logPath,
				WorkDir:     workDir,
				GatewayArgs: args,
			})
			helperPID, err := launchWindowsNativeHelperViaWMI(ctx, target, wmiArgs, workDir, wmiReadyPath)
			cleanupWMIReady()
			if err == nil {
				slog.Info("🚀 [SelfRestart] 已交接给后台原生重启助手，当前旧进程即将退出...",
					"binary", target, "service", true, "strategy", "wmi_native", "helper_pid", helperPID)
				return 0
			}
			slog.Warn("⚠️ [SelfRestart] WMI 拉起原生重启助手失败，切换一次性计划任务兜底",
				"task", taskName, "err", err)

			// 3. Unique per-attempt one-shot scheduled task running native mgy.exe.
			onceTaskName := windowsRestartUniqueOnceTaskName(taskName, pid, time.Now())
			onceArgs := buildSelfRestartHelperArgs(selfRestartHelperConfig{
				WaitPID:      pid,
				TaskName:     taskName,
				OnceTaskName: onceTaskName,
				LogPath:      logPath,
				WorkDir:      workDir,
				GatewayArgs:  args,
			})
			if err := launchWindowsNativeHelperViaOneShotTask(ctx, taskName, onceTaskName, target, onceArgs); err == nil {
				slog.Info("🚀 [SelfRestart] 已交接给后台原生重启助手，当前旧进程即将退出...",
					"binary", target, "service", true, "strategy", "oneshot_task_native", "once_task", onceTaskName)
				return 0
			} else {
				slog.Warn("⚠️ [SelfRestart] 一次性计划任务注册失败，尝试 Breakaway 脱离 Job Object 兜底",
					"task", taskName, "err", err)
			}

			// 4. Last-resort out-of-job attempt: CREATE_BREAKAWAY_FROM_JOB only.
			breakawayReadyPath, cleanupBreakawayReady := newWindowsRestartReadyMarker(scriptDir)
			breakawayArgs := buildSelfRestartHelperArgs(selfRestartHelperConfig{
				WaitPID:     pid,
				TaskName:    taskName,
				ReadyPath:   breakawayReadyPath,
				LogPath:     logPath,
				WorkDir:     workDir,
				GatewayArgs: args,
			})
			helperPID, err = launchWindowsNativeHelperDirect(target, breakawayArgs, true, breakawayReadyPath)
			cleanupBreakawayReady()
			if err == nil {
				slog.Info("🚀 [SelfRestart] 已交接给后台原生重启助手，当前旧进程即将退出...",
					"binary", target, "service", true, "strategy", "direct_breakaway_native", "helper_pid", helperPID)
				return 0
			}
			slog.Error("❌ [SelfRestart] 无法在计划任务 Job Object 外拉起新版本重启助手，请手动执行 mgy service start",
				"task", taskName, "err", err)
			return 1
		}

		// Legacy/downgrade compatibility path (target binary predates __self-restart-helper):
		// 1. Explorer Desktop COM with staged PowerShell helper.
		expReadyPath, cleanupExpReady := newWindowsRestartReadyMarker(scriptDir)
		expScript := buildWindowsTaskRestartHelperScript(pid, taskName, "", target, args, workDir, logPath, expReadyPath)
		expHelper, cleanupExpHelper := stageWindowsHelperCommand(scriptDir, expScript)
		err := launchWindowsHelperViaExplorer(expHelper, workDir, expReadyPath)
		cleanupExpReady()
		if err == nil {
			slog.Info("🚀 [SelfRestart] 已交接给后台重启助手，当前旧进程即将退出...",
				"binary", target, "service", true, "strategy", "explorer_com")
			return 0
		}
		cleanupExpHelper()
		slog.Warn("⚠️ [SelfRestart] Explorer COM 拉起重启助手失败，切换 WMI 兜底",
			"task", taskName, "err", err)

		// 2. WMI Win32_Process.Create.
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

		// 3. Unique per-attempt one-shot scheduled task.
		onceTaskName := windowsRestartUniqueOnceTaskName(taskName, pid, time.Now())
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

		// 4. Last-resort out-of-job attempt: CREATE_BREAKAWAY_FROM_JOB only.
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

	// Standalone / HKCU Run / custom-named scheduled task path: preserve args & working directory.
	if hasNativeHelper {
		if inJob {
			// Inside an enclosing Job Object (e.g., custom-named scheduled task): try Explorer COM first.
			expReadyPath, cleanupExpReady := newWindowsRestartReadyMarker(scriptDir)
			expArgs := buildSelfRestartHelperArgs(selfRestartHelperConfig{
				WaitPID:     pid,
				ReadyPath:   expReadyPath,
				LogPath:     logPath,
				WorkDir:     workDir,
				GatewayArgs: args,
			})
			err := launchWindowsNativeHelperViaExplorer(target, expArgs, workDir, expReadyPath)
			cleanupExpReady()
			if err == nil {
				slog.Info("🚀 [SelfRestart] 已交接给后台原生重启助手，当前旧进程即将退出...",
					"binary", target, "service", false, "strategy", "explorer_com_in_job_native")
				return 0
			}
			slog.Warn("⚠️ [SelfRestart] Explorer COM 拉起原生重启助手失败，尝试 Breakaway/WMI 兜底", "err", err)
		}
		{
			readyPath, cleanupReady := newWindowsRestartReadyMarker(scriptDir)
			hArgs := buildSelfRestartHelperArgs(selfRestartHelperConfig{
				WaitPID:     pid,
				ReadyPath:   readyPath,
				LogPath:     logPath,
				WorkDir:     workDir,
				GatewayArgs: args,
			})
			helperPID, err := launchWindowsNativeHelperDirect(target, hArgs, true, readyPath)
			cleanupReady()
			if err == nil {
				slog.Info("🚀 [SelfRestart] 已交接给后台原生重启助手，当前旧进程即将退出...",
					"binary", target, "service", false, "strategy", "direct_breakaway_native", "helper_pid", helperPID)
				return 0
			}
			slog.Warn("⚠️ [SelfRestart] Breakaway 直启原生重启助手失败，尝试 WMI 兜底", "err", err)
		}
		{
			readyPath, cleanupReady := newWindowsRestartReadyMarker(scriptDir)
			hArgs := buildSelfRestartHelperArgs(selfRestartHelperConfig{
				WaitPID:     pid,
				ReadyPath:   readyPath,
				LogPath:     logPath,
				WorkDir:     workDir,
				GatewayArgs: args,
			})
			helperPID, err := launchWindowsNativeHelperViaWMI(ctx, target, hArgs, workDir, readyPath)
			cleanupReady()
			if err == nil {
				slog.Info("🚀 [SelfRestart] 已交接给后台原生重启助手，当前旧进程即将退出...",
					"binary", target, "service", false, "strategy", "wmi_native", "helper_pid", helperPID)
				return 0
			}
			slog.Warn("⚠️ [SelfRestart] WMI 拉起原生重启助手失败，继续尝试后续兜底策略", "err", err)
		}
		if inJob {
			onceTaskName := windowsRestartUniqueOnceTaskName(taskName, pid, time.Now())
			fallbackTaskName := ""
			if shouldAttachWindowsTaskInJobFallback(config.ActiveProfile(), isDefaultGatewayDataDir(config.GetDataDir())) {
				fallbackTaskName = taskName
			}
			onceArgs := buildSelfRestartHelperArgs(selfRestartHelperConfig{
				WaitPID:      pid,
				TaskName:     fallbackTaskName,
				OnceTaskName: onceTaskName,
				LogPath:      logPath,
				WorkDir:      workDir,
				GatewayArgs:  args,
			})
			if err := launchWindowsNativeHelperViaOneShotTask(ctx, taskName, onceTaskName, target, onceArgs); err == nil {
				slog.Info("🚀 [SelfRestart] 已交接给后台原生重启助手，当前旧进程即将退出...",
					"binary", target, "service", false, "strategy", "oneshot_task_in_job_native", "once_task", onceTaskName)
				return 0
			} else {
				slog.Error("❌ [SelfRestart] 当前进程位于受限 Job Object 内且所有脱离重启策略均失败，请手动重启 mgy.exe 或运行 mgy service start",
					"err", err)
				return 1
			}
		}
		{
			readyPath, cleanupReady := newWindowsRestartReadyMarker(scriptDir)
			hArgs := buildSelfRestartHelperArgs(selfRestartHelperConfig{
				WaitPID:     pid,
				ReadyPath:   readyPath,
				LogPath:     logPath,
				WorkDir:     workDir,
				GatewayArgs: args,
			})
			helperPID, err := launchWindowsNativeHelperDirect(target, hArgs, false, readyPath)
			cleanupReady()
			if err == nil {
				slog.Info("🚀 [SelfRestart] 已交接给后台原生重启助手，当前旧进程即将退出...",
					"binary", target, "service", false, "strategy", "direct_native", "helper_pid", helperPID)
				return 0
			}
			slog.Error("❌ [SelfRestart] 拉起新版本重启助手失败，请手动重启 mgy.exe", "err", err)
			return 1
		}
	}

	// Legacy/downgrade standalone path (PowerShell helper).
	prepareSpawnAttempt := func() (helper windowsStagedHelper, readyPath string, cleanupScript func(), cleanupReady func()) {
		readyPath, cleanupReady = newWindowsRestartReadyMarker(scriptDir)
		spawnScript := buildWindowsSpawnRestartHelperScript(pid, target, args, workDir, logPath, readyPath)
		helper, cleanupScript = stageWindowsHelperCommand(scriptDir, spawnScript)
		return helper, readyPath, cleanupScript, cleanupReady
	}

	if inJob {
		spawnHelper, readyPath, cleanupScript, cleanupReady := prepareSpawnAttempt()
		err := launchWindowsHelperViaExplorer(spawnHelper, workDir, readyPath)
		cleanupReady()
		if err == nil {
			slog.Info("🚀 [SelfRestart] 已交接给后台重启助手，当前旧进程即将退出...",
				"binary", target, "service", false, "strategy", "explorer_com_in_job")
			return 0
		}
		cleanupScript()
		slog.Warn("⚠️ [SelfRestart] Explorer COM 拉起重启助手失败，继续尝试后续兜底", "err", err)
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
		onceTaskName := windowsRestartUniqueOnceTaskName(taskName, pid, time.Now())
		var inJobScript string
		if shouldAttachWindowsTaskInJobFallback(config.ActiveProfile(), isDefaultGatewayDataDir(config.GetDataDir())) {
			inJobScript = buildWindowsTaskRestartHelperScript(pid, taskName, onceTaskName, target, args, workDir, logPath, "")
		} else {
			inJobScript = buildWindowsSpawnRestartHelperScript(pid, target, args, workDir, logPath, "") +
				buildWindowsDeleteOnceTaskLines(onceTaskName)
		}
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
