//go:build windows

package inspector

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const winCreateNewProcessGroup = 0x00000200

var (
	modKernel32Launch            = syscall.NewLazyDLL("kernel32.dll")
	procGetCurrentProcessID      = modKernel32Launch.NewProc("GetCurrentProcessId")
	procProcessIDToSessionID     = modKernel32Launch.NewProc("ProcessIdToSessionId")
	windowsIsSessionZeroFn       = defaultWindowsIsSessionZero
	windowsStartDesktopProcessFn = defaultWindowsStartDesktopProcess
)

func defaultWindowsIsSessionZero() bool {
	if procGetCurrentProcessID.Find() != nil || procProcessIDToSessionID.Find() != nil {
		return false
	}
	pid, _, _ := procGetCurrentProcessID.Call()
	if pid == 0 {
		return false
	}
	var sessionID uint32
	r, _, _ := procProcessIDToSessionID.Call(pid, uintptr(unsafe.Pointer(&sessionID)))
	if r == 0 {
		return false
	}
	return sessionID == 0
}

func defaultWindowsStartDesktopProcess(exePath string, opts DesktopLaunchOptions) error {
	safeArgs := SanitizeDesktopExtraArgs(opts.ExtraArgs)
	cmd := exec.Command(exePath, safeArgs...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: winCreateNewProcessGroup,
	}
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	if IsSafeDesktopProxyURL(opts.ProxyURL) {
		cmd.Env = appendDesktopProxyEnv(os.Environ(), opts)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start Antigravity.exe: %w", err)
	}
	if cmd.Process != nil {
		_ = cmd.Process.Release()
	}
	return nil
}

func resolveStrictWindowsDesktopBinary(strictTarget string) string {
	p := strings.TrimSpace(strictTarget)
	if p == "" || strings.ContainsAny(p, "\r\n\x00") {
		return ""
	}
	p = expandStrictDesktopPathTilde(p)
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	info, err := os.Stat(p)
	if err != nil || info.IsDir() {
		return ""
	}
	return p
}

func probeDesktopLaunchCapabilityOS(strictTarget string) DesktopLaunchCapability {
	if windowsIsSessionZeroFn() {
		return DesktopLaunchCapability{
			CanLaunch: false,
			Reason:    LaunchReasonNonInteractiveSession,
		}
	}
	var appPath string
	if strings.TrimSpace(strictTarget) != "" {
		// Strict profile mode: honor ONLY the explicitly configured target; never fall back to primary app.
		appPath = resolveStrictWindowsDesktopBinary(strictTarget)
	} else {
		appPath = DetectDesktopAppPath()
	}
	if appPath == "" {
		return DesktopLaunchCapability{
			CanLaunch: false,
			Reason:    LaunchReasonAppNotFound,
		}
	}
	return DesktopLaunchCapability{
		CanLaunch: true,
		AppPath:   appPath,
	}
}

func launchDesktopAppOS(opts DesktopLaunchOptions, strictTarget string) error {
	if windowsIsSessionZeroFn() {
		return ErrDesktopNonInteractiveSession
	}
	var appPath string
	if strings.TrimSpace(strictTarget) != "" {
		appPath = resolveStrictWindowsDesktopBinary(strictTarget)
		opts.ExtraArgs = nil
	} else if custom := configuredDesktopAppPath(); custom != "" {
		appPath = custom
	} else if pref := validatedPreferredDesktopAppPath(opts.PreferredAppPath); pref != "" {
		appPath = pref
	} else {
		appPath = DetectDesktopAppPath()
	}
	if appPath == "" {
		return ErrDesktopAppNotFound
	}
	return windowsStartDesktopProcessFn(appPath, opts)
}
