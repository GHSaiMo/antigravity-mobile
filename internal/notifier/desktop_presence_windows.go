//go:build windows

package notifier

import (
	"syscall"
	"time"
	"unsafe"
)

const (
	winDesktopReadObjects             = 0x0001
	winUOIName                        = 2
	winErrAccessDenied                = syscall.Errno(5)
	winProcessQueryLimitedInformation = 0x1000
)

var (
	user32DLL                    = syscall.NewLazyDLL("user32.dll")
	kernel32DLL                  = syscall.NewLazyDLL("kernel32.dll")
	procGetLastInput             = user32DLL.NewProc("GetLastInputInfo")
	procOpenInputDesktop         = user32DLL.NewProc("OpenInputDesktop")
	procCloseDesktop             = user32DLL.NewProc("CloseDesktop")
	procGetUserObjectInfoW       = user32DLL.NewProc("GetUserObjectInformationW")
	procGetForegroundWindow      = user32DLL.NewProc("GetForegroundWindow")
	procGetWindowThreadProcessId = user32DLL.NewProc("GetWindowThreadProcessId")
	procGetTickCount64           = kernel32DLL.NewProc("GetTickCount64")
	procOpenProcess              = kernel32DLL.NewProc("OpenProcess")
	procCloseHandle              = kernel32DLL.NewProc("CloseHandle")
	procQueryFullProcessImageW   = kernel32DLL.NewProc("QueryFullProcessImageNameW")
)

type lastInputInfo struct {
	cbSize uint32
	dwTime uint32
}

func probeWindowsForegroundApp() (supported bool, appName string, isAntigravity bool) {
	if procGetForegroundWindow.Find() != nil ||
		procGetWindowThreadProcessId.Find() != nil ||
		procOpenProcess.Find() != nil ||
		procCloseHandle.Find() != nil ||
		procQueryFullProcessImageW.Find() != nil {
		return false, "", false
	}

	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		// Interactive desktop is unlocked, but no window currently owns foreground focus.
		return true, "", false
	}
	var pid uint32
	_, _, _ = procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		// Foreground window belongs to a transient/system shell surface; foreground detection
		// itself is supported and Antigravity is not focused.
		return true, "", false
	}

	// PROCESS_QUERY_LIMITED_INFORMATION (0x1000) allows non-elevated mgy.exe to query
	// executable paths even for UAC-elevated Antigravity windows with zero prompts.
	hProc, _, _ := procOpenProcess.Call(winProcessQueryLimitedInformation, 0, uintptr(pid))
	if hProc == 0 {
		// Protected/PPL/SYSTEM foreground window (ERROR_ACCESS_DENIED): Antigravity is not focused.
		return true, "", false
	}
	defer procCloseHandle.Call(hProc)

	var pathBuf [512]uint16
	size := uint32(len(pathBuf))
	ok, _, _ := procQueryFullProcessImageW.Call(
		hProc,
		0,
		uintptr(unsafe.Pointer(&pathBuf[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	n, validSize := validWindowsPathBufSize(size, len(pathBuf))
	if ok == 0 || !validSize {
		return true, "", false
	}
	imagePath := syscall.UTF16ToString(pathBuf[:n])
	return true, baseFromPathAnyOS(imagePath), isWindowsAntigravityForeground(imagePath, configuredCustomDesktopAppPath())
}

func probeDesktopPresenceOS() DesktopPresenceSnapshot {
	if procGetLastInput.Find() != nil || procGetTickCount64.Find() != nil {
		return DesktopPresenceSnapshot{Supported: false, CheckedAt: time.Now()}
	}

	// 1. Check whether the interactive desktop is locked (Winlogon / Screen-saver) or non-interactive (Session 0).
	if procOpenInputDesktop.Find() == nil {
		hDesk, _, callErr := procOpenInputDesktop.Call(0, 0, winDesktopReadObjects)
		if hDesk == 0 {
			if callErr == winErrAccessDenied {
				return DesktopPresenceSnapshot{
					Supported:           true,
					ScreenLocked:        true,
					ForegroundSupported: procGetForegroundWindow.Find() == nil,
					CheckedAt:           time.Now(),
				}
			}
			// Non-interactive session (e.g. Session 0 Windows Service / disconnected RDP) -> fail-open.
			return DesktopPresenceSnapshot{Supported: false, CheckedAt: time.Now()}
		}
		if procCloseDesktop.Find() == nil {
			defer procCloseDesktop.Call(hDesk)
		}
		if procGetUserObjectInfoW.Find() == nil {
			var nameBuf [128]uint16
			var needed uint32
			ok, _, _ := procGetUserObjectInfoW.Call(
				hDesk,
				winUOIName,
				uintptr(unsafe.Pointer(&nameBuf[0])),
				uintptr(len(nameBuf)*2),
				uintptr(unsafe.Pointer(&needed)),
			)
			if ok != 0 && parseWindowsDesktopNameLocked(syscall.UTF16ToString(nameBuf[:])) {
				return DesktopPresenceSnapshot{
					Supported:           true,
					ScreenLocked:        true,
					ForegroundSupported: procGetForegroundWindow.Find() == nil,
					CheckedAt:           time.Now(),
				}
			}
		}
	}

	// 2. Query elapsed time since last keyboard/mouse input on the unlocked interactive desktop.
	info := lastInputInfo{cbSize: uint32(unsafe.Sizeof(lastInputInfo{}))}
	ret, _, _ := procGetLastInput.Call(uintptr(unsafe.Pointer(&info)))
	if ret == 0 {
		return DesktopPresenceSnapshot{Supported: false, CheckedAt: time.Now()}
	}
	tick64, _, _ := procGetTickCount64.Call()
	nowTick32 := uint32(tick64)
	idleMs := computeWindowsIdleMs(nowTick32, info.dwTime)

	// 3. Query foreground window executable via zero-prompt Win32 syscalls.
	fgSupported, fgApp, fgIsAgy := probeWindowsForegroundApp()

	return DesktopPresenceSnapshot{
		Supported:               true,
		ScreenLocked:            false,
		IdleDuration:            time.Duration(idleMs) * time.Millisecond,
		ForegroundSupported:     fgSupported,
		ForegroundApp:           fgApp,
		ForegroundIsAntigravity: fgIsAgy,
		CheckedAt:               time.Now(),
	}
}
