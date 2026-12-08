//go:build !windows

package updater

import (
	"errors"
	"os"
	"syscall"
)

func isOSBinaryLockErrno(err error) bool {
	return errors.Is(err, syscall.ETXTBSY)
}

func isOSPermissionDeniedErrno(err error) bool {
	return errors.Is(err, os.ErrPermission) || os.IsPermission(err)
}

func isWindowsFileLocked(string) bool {
	return false
}
