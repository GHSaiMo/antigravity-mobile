//go:build windows

package notifier

import (
	"syscall"
	"time"
	"unsafe"
)

var (
	user32DLL           = syscall.NewLazyDLL("user32.dll")
	kernel32DLL         = syscall.NewLazyDLL("kernel32.dll")
	procGetLastInput    = user32DLL.NewProc("GetLastInputInfo")
	procGetTickCount64  = kernel32DLL.NewProc("GetTickCount64")
)

type lastInputInfo struct {
	cbSize uint32
	dwTime uint32
}

func probeDesktopPresenceOS() DesktopPresenceSnapshot {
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
