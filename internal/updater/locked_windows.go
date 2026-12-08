//go:build windows

package updater

import (
	"errors"
	"os"
	"syscall"
)

const (
	winErrAccessDenied      syscall.Errno = 5
	winErrSharingViolation  syscall.Errno = 32
	winErrLockViolation     syscall.Errno = 33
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
