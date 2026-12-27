//go:build windows

package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/procutil"
)

const (
	windowsBackendTaskScheduler = WindowsBackendTaskScheduler
	windowsBackendHKCURun       = WindowsBackendHKCURun

	winCreateNoWindow        = 0x08000000
	winCreateNewProcessGroup = 0x00000200
	winDetachedProcess       = 0x00000008
	winErrorFileNotFound     = 2
)

var (
	modShell32Service   = syscall.NewLazyDLL("shell32.dll")
	procIsUserAnAdminFn = modShell32Service.NewProc("IsUserAnAdmin")

	modAdvapi32Service  = syscall.NewLazyDLL("advapi32.dll")
	procRegCreateKeyExW = modAdvapi32Service.NewProc("RegCreateKeyExW")
	procRegSetValueExW  = modAdvapi32Service.NewProc("RegSetValueExW")
	procRegDeleteValueW = modAdvapi32Service.NewProc("RegDeleteValueW")
)

type windowsManager struct {
	dataDir       string
	taskName      string
	logPath       string
	activeBackend string
}

// NewManager returns the Windows background service manager (Task Scheduler + zero-admin HKCU Run fallback).
func NewManager() (Manager, error) {
	dataDir := config.GetDataDir()
	return &windowsManager{
		dataDir:  dataDir,
		taskName: DefaultWindowsTaskName,
		logPath:  DefaultLogPath(dataDir),
	}, nil
}

func (m *windowsManager) BackendName() string {
	if m.activeBackend != "" {
		return m.activeBackend
	}
	return windowsBackendTaskScheduler
}
func (m *windowsManager) ServiceName() string { return m.taskName }
func (m *windowsManager) ConfigPath() string  { return `\` + m.taskName }
func (m *windowsManager) LogPath() string     { return m.logPath }

func isWindowsElevated() bool {
	if procIsUserAnAdminFn.Find() != nil {
		return false
	}
	r, _, _ := procIsUserAnAdminFn.Call()
	return r != 0
}

func resolveWindowsUserID(ctx context.Context) (string, error) {
	if u, err := user.Current(); err == nil && strings.TrimSpace(u.Username) != "" {
		return strings.TrimSpace(u.Username), nil
	}
	out, err := runHiddenCmd(ctx, 5*time.Second, "whoami.exe")
	if err == nil {
		if trimmed := strings.TrimSpace(out); trimmed != "" {
			return trimmed, nil
		}
	}
	if domain, name := strings.TrimSpace(os.Getenv("USERDOMAIN")), strings.TrimSpace(os.Getenv("USERNAME")); name != "" {
		if domain != "" {
			return domain + `\` + name, nil
		}
		return name, nil
	}
	return "", fmt.Errorf("unable to determine current Windows user identity")
}

func findConhostPath() string {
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

func (m *windowsManager) Install(ctx context.Context, cfg InstallConfig) (InstallResult, error) {
	if strings.TrimSpace(cfg.DataDir) == "" {
		cfg.DataDir = m.dataDir
	}
	if strings.TrimSpace(cfg.LogPath) == "" {
		cfg.LogPath = m.logPath
	}
	norm, err := NormalizeInstallConfig(cfg)
	if err != nil {
		return InstallResult{}, err
	}
	args, err := BuildServiceArgs(norm, true)
	if err != nil {
		return InstallResult{}, err
	}

	if err := os.MkdirAll(norm.DataDir, 0700); err != nil {
		return InstallResult{}, fmt.Errorf("create data directory: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(norm.LogPath), 0700); err != nil {
		return InstallResult{}, fmt.Errorf("create log directory: %w", err)
	}

	conhostPath := findConhostPath()
	elevated := isWindowsElevated()
	if norm.WindowsBootS4U && !elevated {
		return InstallResult{}, fmt.Errorf("%w: -s4u pre-logon service mode requires Administrator rights", ErrElevationRequired)
	}
	hadHKCU, _ := m.hasHKCURunFallback()

	note := ""
	usedHKCURun := false

	if elevated {
		userID, uErr := resolveWindowsUserID(ctx)
		if uErr != nil {
			return InstallResult{}, uErr
		}
		logonOnly := ResolveWindowsTaskLogonOnly(norm, true)
		spec := WindowsTaskSpec{
			UserID:         userID,
			LogonOnly:      logonOnly,
			ConhostPath:    conhostPath,
			LeastPrivilege: true,
		}
		if err := m.registerTaskXML(ctx, norm, spec); err != nil {
			if !logonOnly {
				// Some Microsoft Account / local-policy environments reject S4U; fall back cleanly to
				// InteractiveToken + LeastPrivilege + AtLogOn (wrapped with conhost --headless to keep it invisible).
				fallbackSpec := WindowsTaskSpec{
					UserID:         userID,
					LogonOnly:      true,
					ConhostPath:    conhostPath,
					LeastPrivilege: true,
				}
				if fbErr := m.registerTaskXML(ctx, norm, fallbackSpec); fbErr != nil {
					return InstallResult{}, fmt.Errorf("register scheduled task failed (S4U: %v; Interactive fallback: %v)", err, fbErr)
				}
				note = "S4U registration was rejected by Windows account policy; automatically fell back to Interactive AtLogOn (headless)."
			} else {
				return InstallResult{}, err
			}
		} else if logonOnly && !norm.WindowsLogonOnly {
			note = "Interactive desktop mode: installed via Task Scheduler (InteractiveToken + LeastPrivilege + AtLogOn headless) so desktop relaunch and remote wake work cleanly. Pass -s4u for pre-logon Session 0 startup."
		}
		// Clean up any stale zero-admin HKCU Run fallback so logon never spawns duplicates.
		_, _ = deleteHKCURunValue(m.taskName)
		_ = RemoveWindowsUserServiceSpec(norm.DataDir)
	} else {
		// Zero-admin path:
		// 1) Try standard-user Task Scheduler (InteractiveToken + LeastPrivilege + LogonTrigger + conhost --headless)
		//    which keeps RestartOnFailure and MultipleInstancesPolicy without Administrator rights.
		// 2) If Task Scheduler denies non-admin creation (and no pre-existing elevated task blocks us),
		//    fall back cleanly to HKCU\Software\Microsoft\Windows\CurrentVersion\Run + detached headless launch.
		var taskErr error
		if userID, uErr := resolveWindowsUserID(ctx); uErr == nil {
			userTaskSpec := WindowsTaskSpec{
				UserID:         userID,
				LogonOnly:      true,
				ConhostPath:    conhostPath,
				LeastPrivilege: true,
			}
			taskErr = m.registerTaskXML(ctx, norm, userTaskSpec)
		} else {
			taskErr = uErr
		}

		if taskErr == nil {
			_, _ = deleteHKCURunValue(m.taskName)
			_ = RemoveWindowsUserServiceSpec(norm.DataDir)
			note = "Standard-user mode: installed via Task Scheduler (InteractiveToken + LeastPrivilege + AtLogOn headless, no Admin required)."
		} else {
			// Guard: if an elevated Scheduled Task already exists (readable or access-denied without Admin),
			// refuse to add a second HKCU Run entry that would race on login.
			if _, qErr := m.queryTaskXML(ctx); qErr == nil || errors.Is(qErr, ErrElevationRequired) {
				return InstallResult{}, fmt.Errorf("%w: existing elevated scheduled task cannot be updated without Administrator rights (%v)", ErrElevationRequired, taskErr)
			} else if isContextErr(ctx, qErr) {
				return InstallResult{}, fmt.Errorf("check existing scheduled task failed: %w", qErr)
			}

			cmdLine, _, cErr := BuildWindowsRunCommandLine(norm, conhostPath)
			if cErr != nil {
				return InstallResult{}, cErr
			}
			if rErr := setHKCURunValue(m.taskName, cmdLine); rErr != nil {
				return InstallResult{}, fmt.Errorf("zero-admin install failed (Task Scheduler: %v; HKCU Run fallback: %v)", taskErr, rErr)
			}
			userSpec := WindowsUserServiceSpec{
				Backend:     windowsBackendHKCURun,
				Name:        m.taskName,
				BinaryPath:  norm.BinaryPath,
				Args:        args,
				DataDir:     norm.DataDir,
				LogPath:     norm.LogPath,
				ConhostPath: conhostPath,
				CommandLine: cmdLine,
			}
			if sErr := SaveWindowsUserServiceSpec(norm.DataDir, userSpec); sErr != nil {
				_, _ = deleteHKCURunValue(m.taskName)
				return InstallResult{}, sErr
			}
			usedHKCURun = true
			note = "Standard-user mode: Task Scheduler creation was restricted; automatically registered via HKCU Run (headless AtLogOn, no Admin required)."
		}
	}

	if usedHKCURun {
		m.activeBackend = windowsBackendHKCURun
	} else {
		m.activeBackend = windowsBackendTaskScheduler
	}

	started := false
	if !norm.NoStart {
		if usedHKCURun {
			_ = m.stopDetachedUserService(ctx)
			time.Sleep(250 * time.Millisecond)
			if err := m.startDetachedUserService(ctx); err != nil {
				return InstallResult{}, err
			}
			started = true
		} else {
			if hadHKCU {
				_ = m.stopDetachedUserService(ctx)
			}
			// Stop any previous instance owned by the task (e.g. migrating from S4U Session 0
			// to InteractiveToken Session 1) and wait briefly for it to exit so the fresh
			// session does not collide with IgnoreNew or the listening port.
			_, _ = runHiddenCmd(ctx, 8*time.Second, "schtasks.exe", "/end", "/tn", m.taskName)
			if err := waitWindowsTaskNotRunning(ctx, windowsStopWaitTimeout, windowsStopPollInterval, m.queryTaskStateDetailed); err != nil {
				return InstallResult{}, err
			}
			if err := sleepWithContext(ctx, windowsRestartPauseDuration); err != nil {
				return InstallResult{}, err
			}
			if err := m.Start(ctx); err != nil {
				return InstallResult{}, err
			}
			started = true
		}
	}

	cfgPath := m.ConfigPath()
	backendName := windowsBackendTaskScheduler
	if usedHKCURun {
		cfgPath = DefaultWindowsRunRegKey + `\` + m.taskName
		backendName = windowsBackendHKCURun
	}

	return InstallResult{
		Backend:    backendName,
		Name:       m.ServiceName(),
		ConfigPath: cfgPath,
		LogPath:    norm.LogPath,
		BinaryPath: norm.BinaryPath,
		Args:       args,
		Started:    started,
		Note:       note,
	}, nil
}

func (m *windowsManager) registerTaskXML(ctx context.Context, cfg InstallConfig, spec WindowsTaskSpec) error {
	xmlText, err := RenderWindowsTaskXML(cfg, spec)
	if err != nil {
		return err
	}
	tmpFile, err := os.CreateTemp("", "mgy-task-*.xml")
	if err != nil {
		return fmt.Errorf("create temp task XML: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	payload := EncodeUTF16LEWithBOM(xmlText)
	if _, err := tmpFile.Write(payload); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("write temp task XML: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("close temp task XML: %w", err)
	}

	out, err := runHiddenCmd(ctx, 15*time.Second, "schtasks.exe", "/create", "/tn", m.taskName, "/xml", tmpPath, "/f")
	if err != nil {
		return fmt.Errorf("schtasks /create failed: %w (%s)", err, strings.TrimSpace(out))
	}
	if isWindowsElevated() && strings.TrimSpace(spec.UserID) != "" {
		// Best-effort: grant the task's own user Read+Execute (GRGX, no Write) on this task so
		// the non-elevated LeastPrivilege gateway process can query and restart itself cleanly.
		m.grantTaskUserExecuteACL(ctx, spec.UserID)
	}
	return nil
}

func (m *windowsManager) grantTaskUserExecuteACL(ctx context.Context, userID string) {
	encoded := EncodePowerShellCommand(BuildWindowsTaskGrantUserExecuteACLScript(m.taskName, userID))
	out, err := runHiddenCmd(ctx, 10*time.Second, "powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-EncodedCommand", encoded)
	if err != nil || !strings.Contains(out, "MGY_ACL_OK") {
		slog.Warn("⚠️ [Service] 授予计划任务执行权限失败，非提权远程自更新可能回退直启",
			"task", m.taskName, "user", userID, "err", err, "out", strings.TrimSpace(out))
	}
}

func (m *windowsManager) ops() *windowsServiceOps {
	return &windowsServiceOps{
		taskName:   m.taskName,
		configPath: m.ConfigPath(),
		logPath:    m.logPath,
		onBackend: func(b string) {
			m.activeBackend = b
		},
		queryTaskXML:        m.queryTaskXML,
		queryTaskState:      m.queryTaskStateDetailed,
		runScheduledTask:    m.runScheduledTask,
		endScheduledTask:    m.endScheduledTask,
		deleteScheduledTask: m.deleteScheduledTask,
		hasHKCURun:          m.hasHKCURunFallback,
		loadUserSpec: func() (WindowsUserServiceSpec, error) {
			return LoadWindowsUserServiceSpec(m.dataDir)
		},
		deleteHKCURun: func() (bool, error) {
			return deleteHKCURunValue(m.taskName)
		},
		removeUserSpec: func() error {
			return RemoveWindowsUserServiceSpec(m.dataDir)
		},
		startDetachedUser: m.startDetachedUserService,
		stopDetachedUser:  m.stopDetachedUserService,
		findOtherPID:      findOtherMgyPID,
	}
}

func (m *windowsManager) Uninstall(ctx context.Context) (bool, error) {
	return m.ops().Uninstall(ctx)
}

func (m *windowsManager) Start(ctx context.Context) error {
	return m.ops().Start(ctx)
}

func (m *windowsManager) Stop(ctx context.Context) error {
	return m.ops().Stop(ctx)
}

func (m *windowsManager) Restart(ctx context.Context) error {
	return m.ops().Restart(ctx)
}

func (m *windowsManager) Status(ctx context.Context) (Status, error) {
	return m.ops().Status(ctx)
}

func (m *windowsManager) runScheduledTask(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("start scheduled task %s: %w", m.taskName, err)
	}
	out, err := runHiddenCmd(ctx, 12*time.Second, "schtasks.exe", "/run", "/tn", m.taskName)
	if err == nil {
		return nil
	}
	if isContextErr(ctx, err) {
		return fmt.Errorf("schtasks /run failed: %w (%s)", err, strings.TrimSpace(out))
	}
	if IsWindowsTaskAccessDenied(out) {
		return fmt.Errorf("%w: schtasks /run failed: %v (%s)", ErrElevationRequired, err, strings.TrimSpace(out))
	}
	// Fallback to in-process Schedule.Service COM task.Run (zero PowerShell, locale-independent HRESULT).
	comCtx, comCancel := context.WithTimeout(ctx, 5*time.Second)
	defer comCancel()
	comErr := WindowsTaskCOMRunContext(comCtx, m.taskName)
	if comErr == nil {
		return nil
	}
	if isContextErr(comCtx, comErr) {
		return fmt.Errorf("start scheduled task %s via COM: %w", m.taskName, comErr)
	}
	if classifyWindowsTaskCOMError(comErr) == windowsTaskErrAccessDenied {
		return fmt.Errorf("%w: Task Scheduler COM Run denied (%v)", ErrElevationRequired, comErr)
	}
	return fmt.Errorf("schtasks /run failed: %w (%s); COM Run failed: %v", err, strings.TrimSpace(out), comErr)
}

func (m *windowsManager) endScheduledTask(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("stop scheduled task %s: %w", m.taskName, err)
	}
	out, err := runHiddenCmd(ctx, 12*time.Second, "schtasks.exe", "/end", "/tn", m.taskName)
	if err == nil {
		return nil
	}
	if isContextErr(ctx, err) {
		return fmt.Errorf("schtasks /end failed: %w (%s)", err, strings.TrimSpace(out))
	}
	// schtasks /end returns non-zero when task is already stopped; verify current state via COM first.
	if state, stErr := m.queryTaskStateDetailed(ctx); stErr == nil && state != "" && !strings.EqualFold(state, "Running") {
		return nil
	} else if stErr != nil && isContextErr(ctx, stErr) {
		return fmt.Errorf("verify scheduled task %s state after /end: %w", m.taskName, stErr)
	}
	if IsWindowsTaskAccessDenied(out) {
		return fmt.Errorf("%w: schtasks /end failed: %v (%s)", ErrElevationRequired, err, strings.TrimSpace(out))
	}
	comCtx, comCancel := context.WithTimeout(ctx, 5*time.Second)
	defer comCancel()
	comErr := WindowsTaskCOMStopContext(comCtx, m.taskName)
	if comErr == nil {
		return nil
	}
	if isContextErr(comCtx, comErr) {
		return fmt.Errorf("stop scheduled task %s via COM: %w", m.taskName, comErr)
	}
	if classifyWindowsTaskCOMError(comErr) == windowsTaskErrAccessDenied {
		return fmt.Errorf("%w: Task Scheduler COM Stop denied (%v)", ErrElevationRequired, comErr)
	}
	if state, stErr := m.queryTaskStateDetailed(ctx); stErr == nil && state != "" && !strings.EqualFold(state, "Running") {
		return nil
	}
	return fmt.Errorf("schtasks /end failed: %w (%s); COM Stop failed: %v", err, strings.TrimSpace(out), comErr)
}

func (m *windowsManager) deleteScheduledTask(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("delete scheduled task %s: %w", m.taskName, err)
	}
	out, err := runHiddenCmd(ctx, 12*time.Second, "schtasks.exe", "/delete", "/tn", m.taskName, "/f")
	if err == nil {
		return nil
	}
	if isContextErr(ctx, err) {
		return fmt.Errorf("schtasks /delete failed: %w (%s)", err, strings.TrimSpace(out))
	}
	if IsWindowsTaskAccessDenied(out) {
		return fmt.Errorf("%w: schtasks /delete failed: %v (%s)", ErrElevationRequired, err, strings.TrimSpace(out))
	}
	comCtx, comCancel := context.WithTimeout(ctx, 5*time.Second)
	defer comCancel()
	comErr := WindowsTaskCOMDeleteContext(comCtx, m.taskName)
	if comErr == nil {
		return nil
	}
	if isContextErr(comCtx, comErr) {
		return fmt.Errorf("delete scheduled task %s via COM: %w", m.taskName, comErr)
	}
	switch classifyWindowsTaskCOMError(comErr) {
	case windowsTaskErrAccessDenied:
		return fmt.Errorf("%w: Task Scheduler COM DeleteTask denied (%v)", ErrElevationRequired, comErr)
	case windowsTaskErrNotFound:
		return nil
	}
	return fmt.Errorf("schtasks /delete failed: %w (%s); COM DeleteTask failed: %v", err, strings.TrimSpace(out), comErr)
}

func (m *windowsManager) hasHKCURunFallback() (bool, string) {
	val, ok := queryHKCURunValue(m.taskName)
	return ok, val
}

func (m *windowsManager) startDetachedUserService(ctx context.Context) error {
	if findOtherMgyPID(ctx) > 0 {
		return nil
	}

	spec, err := LoadWindowsUserServiceSpec(m.dataDir)
	if err != nil || strings.TrimSpace(spec.BinaryPath) == "" {
		binPath, bErr := ResolveBinaryPath("")
		if bErr != nil {
			return fmt.Errorf("resolve binary for HKCU Run service: %w", bErr)
		}
		norm, nErr := NormalizeInstallConfig(InstallConfig{
			BinaryPath: binPath,
			DataDir:    m.dataDir,
			LogPath:    m.logPath,
		})
		if nErr != nil {
			return nErr
		}
		svcArgs, aErr := BuildServiceArgs(norm, true)
		if aErr != nil {
			return aErr
		}
		spec = WindowsUserServiceSpec{
			BinaryPath: norm.BinaryPath,
			Args:       svcArgs,
			DataDir:    norm.DataDir,
			LogPath:    norm.LogPath,
		}
	}

	if spec.DataDir != "" {
		_ = os.MkdirAll(spec.DataDir, 0700)
	}
	if spec.LogPath != "" {
		_ = os.MkdirAll(filepath.Dir(spec.LogPath), 0700)
	}

	cmd := exec.Command(spec.BinaryPath, spec.Args...)
	if spec.DataDir != "" {
		cmd.Dir = spec.DataDir
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: winCreateNoWindow | winCreateNewProcessGroup | winDetachedProcess,
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start detached background gateway: %w", err)
	}
	if cmd.Process != nil {
		_ = cmd.Process.Release()
	}
	return nil
}

func (m *windowsManager) stopDetachedUserService(ctx context.Context) error {
	pids := findOtherMgyPIDs(ctx)
	if len(pids) == 0 {
		return nil
	}
	for _, pid := range pids {
		_, _ = runHiddenCmd(ctx, 8*time.Second, "taskkill.exe", "/pid", strconv.Itoa(pid), "/t", "/f")
	}
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if len(findOtherMgyPIDs(ctx)) == 0 {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	return nil
}

func setHKCURunValue(valueName, cmdLine string) error {
	subKeyPtr, err := syscall.UTF16PtrFromString(DefaultWindowsRunRegSubKey)
	if err != nil {
		return err
	}
	namePtr, err := syscall.UTF16PtrFromString(valueName)
	if err != nil {
		return err
	}
	dataUTF16, err := syscall.UTF16FromString(cmdLine)
	if err != nil {
		return err
	}

	var hKey syscall.Handle
	var disp uint32
	ret, _, _ := procRegCreateKeyExW.Call(
		uintptr(syscall.HKEY_CURRENT_USER),
		uintptr(unsafe.Pointer(subKeyPtr)),
		0,
		0,
		0,
		uintptr(syscall.KEY_SET_VALUE),
		0,
		uintptr(unsafe.Pointer(&hKey)),
		uintptr(unsafe.Pointer(&disp)),
	)
	if ret != 0 {
		return fmt.Errorf("RegCreateKeyExW(%s): %w", DefaultWindowsRunRegKey, syscall.Errno(ret))
	}
	defer syscall.RegCloseKey(hKey)

	cbData := uint32(len(dataUTF16) * 2)
	ret, _, _ = procRegSetValueExW.Call(
		uintptr(hKey),
		uintptr(unsafe.Pointer(namePtr)),
		0,
		uintptr(syscall.REG_SZ),
		uintptr(unsafe.Pointer(&dataUTF16[0])),
		uintptr(cbData),
	)
	if ret != 0 {
		return fmt.Errorf("RegSetValueExW(%s\\%s): %w", DefaultWindowsRunRegKey, valueName, syscall.Errno(ret))
	}
	return nil
}

func queryHKCURunValue(valueName string) (string, bool) {
	subKeyPtr, err := syscall.UTF16PtrFromString(DefaultWindowsRunRegSubKey)
	if err != nil {
		return "", false
	}
	namePtr, err := syscall.UTF16PtrFromString(valueName)
	if err != nil {
		return "", false
	}

	var hKey syscall.Handle
	if err := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, subKeyPtr, 0, syscall.KEY_QUERY_VALUE, &hKey); err != nil {
		return "", false
	}
	defer syscall.RegCloseKey(hKey)

	const maxHKCURunValueBytes = 64 * 1024
	var valType, bufLen uint32
	if err := syscall.RegQueryValueEx(hKey, namePtr, nil, &valType, nil, &bufLen); err != nil || bufLen == 0 || bufLen > maxHKCURunValueBytes {
		return "", false
	}
	if valType != syscall.REG_SZ && valType != syscall.REG_EXPAND_SZ {
		return "", false
	}

	buf := make([]uint16, (bufLen+1)/2)
	if err := syscall.RegQueryValueEx(hKey, namePtr, nil, &valType, (*byte)(unsafe.Pointer(&buf[0])), &bufLen); err != nil {
		return "", false
	}
	if valType != syscall.REG_SZ && valType != syscall.REG_EXPAND_SZ {
		return "", false
	}
	n := int(bufLen / 2)
	if n > len(buf) {
		n = len(buf)
	}
	val := strings.TrimSpace(syscall.UTF16ToString(buf[:n]))
	return val, val != ""
}

func deleteHKCURunValue(valueName string) (bool, error) {
	subKeyPtr, err := syscall.UTF16PtrFromString(DefaultWindowsRunRegSubKey)
	if err != nil {
		return false, err
	}
	namePtr, err := syscall.UTF16PtrFromString(valueName)
	if err != nil {
		return false, err
	}

	var hKey syscall.Handle
	if err := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, subKeyPtr, 0, syscall.KEY_SET_VALUE, &hKey); err != nil {
		return false, nil
	}
	defer syscall.RegCloseKey(hKey)

	ret, _, _ := procRegDeleteValueW.Call(
		uintptr(hKey),
		uintptr(unsafe.Pointer(namePtr)),
	)
	if ret == winErrorFileNotFound {
		return false, nil
	}
	if ret != 0 {
		return false, fmt.Errorf("RegDeleteValueW(%s\\%s): %w", DefaultWindowsRunRegKey, valueName, syscall.Errno(ret))
	}
	return true, nil
}

func (m *windowsManager) queryTaskXML(ctx context.Context) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("query scheduled task %s: %w", m.taskName, err)
	}
	cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	cmd := procutil.HideWindow(exec.CommandContext(cctx, "schtasks.exe", "/query", "/tn", m.taskName, "/xml"))
	out, err := cmd.Output()
	if err == nil {
		return out, nil
	}
	if cctx.Err() != nil {
		return nil, fmt.Errorf("query scheduled task %s XML: %w", m.taskName, cctx.Err())
	}
	var stderr string
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		stderr = strings.TrimSpace(string(exitErr.Stderr))
		if IsWindowsTaskAccessDenied(stderr) {
			return nil, fmt.Errorf("%w: schtasks /query denied: %s", ErrElevationRequired, stderr)
		}
	}

	// Fallback to in-process Schedule.Service COM (zero PowerShell, locale-independent HRESULTs):
	// unambiguously distinguishes missing task (0x80070002/0x80070003) from ACCESS_DENIED (0x80070005),
	// and can return the XML directly when schtasks.exe failed or was blocked.
	comCtx, comCancel := context.WithTimeout(ctx, 5*time.Second)
	defer comCancel()
	xmlBytes, comErr := WindowsTaskCOMGetXMLContext(comCtx, m.taskName)
	if comErr == nil {
		if len(xmlBytes) > 0 {
			return xmlBytes, nil
		}
		return nil, fmt.Errorf("scheduled task %s exists in COM but returned empty XML (schtasks: %w)", m.taskName, err)
	}
	if isContextErr(comCtx, comErr) {
		return nil, fmt.Errorf("query scheduled task %s via COM: %w", m.taskName, comErr)
	}
	switch classifyWindowsTaskCOMError(comErr) {
	case windowsTaskErrNotFound:
		return nil, errWindowsTaskNotFound
	case windowsTaskErrAccessDenied:
		return nil, fmt.Errorf("%w: Task Scheduler COM reported ACCESS_DENIED (%v)", ErrElevationRequired, comErr)
	}

	if stderr != "" && IsWindowsTaskNotFound(stderr) {
		return nil, errWindowsTaskNotFound
	}
	if stderr != "" {
		return nil, fmt.Errorf("schtasks /query failed: %w (%s)", err, stderr)
	}
	return nil, fmt.Errorf("schtasks /query failed: %w", err)
}

// IsWindowsScheduledTaskRunning reports whether the named Windows Task Scheduler task
// exists and is currently in the Running (TASK_STATE_RUNNING = 4) state.
// Unlike Manager.Status, it performs a single lightweight in-process Schedule.Service COM
// lookup (~40ms, zero PowerShell) without invoking schtasks /xml or enumerating processes.
func IsWindowsScheduledTaskRunning(ctx context.Context, taskName string) bool {
	name := strings.TrimSpace(taskName)
	if name == "" {
		name = DefaultWindowsTaskName
	}
	return strings.EqualFold(queryTaskStateByName(ctx, name), "Running")
}

func (m *windowsManager) queryTaskStateDetailed(ctx context.Context) (string, error) {
	return queryTaskStateDetailed(ctx, m.taskName)
}

func queryTaskStateByName(ctx context.Context, taskName string) string {
	state, err := queryTaskStateDetailed(ctx, taskName)
	if err != nil {
		return ""
	}
	return state
}

func queryTaskStateDetailed(ctx context.Context, taskName string) (string, error) {
	name := strings.TrimSpace(taskName)
	if name == "" {
		return "", errWindowsTaskNotFound
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}

	comCtx, comCancel := context.WithTimeout(ctx, 5*time.Second)
	defer comCancel()
	code, comErr := WindowsTaskCOMGetStateContext(comCtx, name)
	if comErr == nil {
		if state, _, ok := FormatWindowsTaskStateCode(code); ok {
			return state, nil
		}
		return "", fmt.Errorf("unexpected Windows task state code %d", code)
	}
	if isContextErr(comCtx, comErr) {
		return "", comErr
	}
	switch classifyWindowsTaskCOMError(comErr) {
	case windowsTaskErrNotFound:
		return "", errWindowsTaskNotFound
	case windowsTaskErrAccessDenied:
		return "", fmt.Errorf("%w: Task Scheduler COM GetTask(%s) denied (%v)", ErrElevationRequired, name, comErr)
	}

	// Non-PowerShell fallback if COM activation itself failed in an unusual environment:
	// parse `schtasks.exe /query /tn <name> /fo csv /nh` (zero powershell.exe).
	out, err := runHiddenStdout(ctx, 5*time.Second, "schtasks.exe", "/query", "/tn", name, "/fo", "csv", "/nh")
	if err == nil {
		if state, _, ok := ParseWindowsSchtasksCSVState(out); ok {
			return state, nil
		}
	} else if isContextErr(ctx, err) {
		return "", err
	}
	return "", comErr
}

func findOtherMgyPID(ctx context.Context) int {
	pids := findOtherMgyPIDs(ctx)
	if len(pids) == 0 {
		return 0
	}
	return pids[0]
}

func findOtherMgyPIDs(ctx context.Context) []int {
	selfPID := os.Getpid()
	if pids, err := findOtherMgyPIDsNative(selfPID); err == nil {
		return pids
	}
	if ctx != nil && ctx.Err() != nil {
		return nil
	}

	// Non-PowerShell fallback if CreateToolhelp32Snapshot fails.
	out, err := runHiddenStdout(ctx, 5*time.Second, "tasklist.exe", "/fi", "IMAGENAME eq mgy.exe", "/fo", "csv", "/nh")
	if err != nil {
		return nil
	}
	return ParseWindowsTasklistPIDs(out, selfPID)
}

func findOtherMgyPIDsNative(selfPID int) ([]int, error) {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(snap)

	var entry syscall.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := syscall.Process32First(snap, &entry); err != nil {
		return nil, err
	}

	var pids []int
	for {
		exe := syscall.UTF16ToString(entry.ExeFile[:])
		pid := int(entry.ProcessID)
		if pid > 0 && pid != selfPID && strings.EqualFold(exe, "mgy.exe") {
			pids = append(pids, pid)
		}
		if err := syscall.Process32Next(snap, &entry); err != nil {
			break
		}
	}
	return pids, nil
}

func runHiddenCmd(ctx context.Context, timeout time.Duration, name string, args ...string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := procutil.HideWindow(exec.CommandContext(cctx, name, args...))
	out, err := cmd.CombinedOutput()
	if err != nil && cctx.Err() != nil {
		return string(out), fmt.Errorf("%s %w: %v", name, cctx.Err(), err)
	}
	return string(out), err
}

func runHiddenStdout(ctx context.Context, timeout time.Duration, name string, args ...string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := procutil.HideWindow(exec.CommandContext(cctx, name, args...))
	out, err := cmd.Output()
	if err != nil && cctx.Err() != nil {
		return string(out), fmt.Errorf("%s %w: %v", name, cctx.Err(), err)
	}
	return string(out), err
}
