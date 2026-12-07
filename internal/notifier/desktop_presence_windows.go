//go:build windows

package notifier

import (
	"syscall"
	"time"
	"unsafe"
)

const (
	winDesktopReadObjects = 0x0001
	winUOIName            = 2
	winErrAccessDenied    = syscall.Errno(5)
)

var (
	user32DLL              = syscall.NewLazyDLL("user32.dll")
	kernel32DLL            = syscall.NewLazyDLL("kernel32.dll")
	procGetLastInput       = user32DLL.NewProc("GetLastInputInfo")
	procOpenInputDesktop   = user32DLL.NewProc("OpenInputDesktop")
	procCloseDesktop       = user32DLL.NewProc("CloseDesktop")
	procGetUserObjectInfoW = user32DLL.NewProc("GetUserObjectInformationW")
	procGetTickCount64     = kernel32DLL.NewProc("GetTickCount64")
)

type lastInputInfo struct {
	cbSize uint32
	dwTime uint32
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
					Supported:    true,
					ScreenLocked: true,
					CheckedAt:    time.Now(),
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
					Supported:    true,
					ScreenLocked: true,
					CheckedAt:    time.Now(),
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
	idleMs := nowTick32 - info.dwTime
	return DesktopPresenceSnapshot{
		Supported:    true,
		ScreenLocked: false,
		IdleDuration: time.Duration(idleMs) * time.Millisecond,
		CheckedAt:    time.Now(),
	}
}
