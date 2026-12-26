//go:build windows

package proxy

import (
	"errors"
	"os"
	"syscall"
)

const (
	winErrSharingViolation syscall.Errno = 32
	winErrLockViolation    syscall.Errno = 33
)

func isTransientWindowsRenameError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, os.ErrPermission) {
		return true
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		switch errno {
		case syscall.ERROR_ACCESS_DENIED, winErrSharingViolation, winErrLockViolation:
			return true
		}
	}
	return false
}

func renameFileAtomic(src, dst string) error {
	return renameWithTransientRetry(src, dst, osRenameFunc, isTransientWindowsRenameError, windowsRenameRetryDelays)
}
