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

// isFatalVerifyExecError reports errors from executing a SHA-256-verified staged binary
// that stem from the local host environment (e.g. noexec mount, permission denied, wrong arch)
// rather than a corrupt download, so updater.Run fails fast instead of re-downloading all mirrors.
func isFatalVerifyExecError(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, syscall.EACCES) ||
		errors.Is(err, syscall.EPERM) ||
		errors.Is(err, syscall.ENOEXEC) ||
		errors.Is(err, os.ErrPermission) ||
		os.IsPermission(err)
}
