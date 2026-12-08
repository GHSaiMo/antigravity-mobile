//go:build windows

package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

type osLockHandle syscall.Handle

const (
	winLockfileFailImmediately = 0x00000001
	winLockfileExclusiveLock   = 0x00000002
	winHandleFlagInherit       = 0x00000001
	winErrSharingViolation     = syscall.Errno(32) // ERROR_SHARING_VIOLATION
	winErrLockViolation        = syscall.Errno(33) // ERROR_LOCK_VIOLATION
)

var (
	modKernel32Lock          = syscall.NewLazyDLL("kernel32.dll")
	procLockFileEx           = modKernel32Lock.NewProc("LockFileEx")
	procUnlockFileEx         = modKernel32Lock.NewProc("UnlockFileEx")
	procSetHandleInformation = modKernel32Lock.NewProc("SetHandleInformation")
)

func openLockFileWindows(lockPath string, access uint32, creation uint32) (syscall.Handle, error) {
	pathPtr, err := syscall.UTF16PtrFromString(lockPath)
	if err != nil {
		return 0, fmt.Errorf("encode lock path: %w", err)
	}
	// nil SECURITY_ATTRIBUTES creates a non-inheritable handle; SetHandleInformation reinforces
	// HANDLE_FLAG_INHERIT=0 so child processes (cloudflared, agy, restart helpers) never inherit the lock.
	h, err := syscall.CreateFile(
		pathPtr,
		access,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nil,
		creation,
		syscall.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		return 0, fmt.Errorf("open lock file %s: %w", lockPath, err)
	}
	_, _, _ = procSetHandleInformation.Call(uintptr(h), uintptr(winHandleFlagInherit), 0)
	return h, nil
}

func lockFileWithFlagsWindows(lockPath string, access, creation, flags uint32) (osLockHandle, error) {
	h, err := openLockFileWindows(lockPath, access, creation)
	if err != nil {
		return 0, err
	}
	var ov syscall.Overlapped
	r1, _, callErr := procLockFileEx.Call(
		uintptr(h),
		uintptr(flags),
		0,
		1,
		0,
		uintptr(unsafe.Pointer(&ov)),
	)
	if r1 == 0 {
		_ = syscall.CloseHandle(h)
		if callErr == winErrLockViolation || callErr == winErrSharingViolation {
			return 0, ErrInstanceAlreadyRunning
		}
		return 0, fmt.Errorf("lock file %s: %w", lockPath, callErr)
	}
	return osLockHandle(h), nil
}

func lockFileNonInheritable(lockPath string) (osLockHandle, error) {
	return lockFileWithFlagsWindows(
		lockPath,
		syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		syscall.OPEN_ALWAYS,
		winLockfileExclusiveLock|winLockfileFailImmediately,
	)
}

func probeSharedLockNonInheritable(lockPath string) (osLockHandle, error) {
	return lockFileWithFlagsWindows(
		lockPath,
		syscall.GENERIC_READ,
		syscall.OPEN_EXISTING,
		winLockfileFailImmediately,
	)
}

func unlockFileHandle(h osLockHandle) error {
	handle := syscall.Handle(h)
	if handle == 0 || handle == syscall.InvalidHandle {
		return nil
	}
	var ov syscall.Overlapped
	_, _, _ = procUnlockFileEx.Call(
		uintptr(handle),
		0,
		1,
		0,
		uintptr(unsafe.Pointer(&ov)),
	)
	return syscall.CloseHandle(handle)
}
