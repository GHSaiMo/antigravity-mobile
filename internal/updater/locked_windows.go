//go:build windows

package updater

import (
	"errors"
	"os"
	"syscall"
)

const (
	winErrAccessDenied            syscall.Errno = 5
	winErrSharingViolation        syscall.Errno = 32
	winErrLockViolation           syscall.Errno = 33
	winErrBadExeFormat            syscall.Errno = 193
	winErrExeMachineTypeMismatch  syscall.Errno = 216
)

func isOSBinaryLockErrno(err error) bool {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return errno == winErrSharingViolation || errno == winErrLockViolation
	}
	return false
}

func isOSPermissionDeniedErrno(err error) bool {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return errno == winErrAccessDenied
	}
	return errors.Is(err, os.ErrPermission) || os.IsPermission(err)
}

// isWindowsFileLocked probes whether an existing Windows file (such as a leftover .old executable)
// is actively locked by another running process (ERROR_SHARING_VIOLATION / ERROR_LOCK_VIOLATION)
// rather than merely inaccessible due to file ACL permissions (ERROR_ACCESS_DENIED).
func isWindowsFileLocked(path string) bool {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err == nil {
		_ = f.Close()
		return false
	}
	return isOSBinaryLockErrno(err)
}

func isFatalVerifyExecError(err error) bool {
	if err == nil {
		return false
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		switch errno {
		case winErrAccessDenied, winErrBadExeFormat, winErrExeMachineTypeMismatch:
			return true
		}
	}
	return errors.Is(err, os.ErrPermission) || os.IsPermission(err)
}
