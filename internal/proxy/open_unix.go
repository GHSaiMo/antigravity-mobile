//go:build !windows

package proxy

import (
	"os"
	"path/filepath"
	"syscall"
)

func openRegularNoFollow(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
}

func openRegularNoFollowWithValidator(path string, validateFinalPath func(string) bool) (*os.File, error) {
	f, err := openRegularNoFollow(path)
	if err != nil {
		return nil, err
	}
	if validateFinalPath != nil {
		fdInfo, sErr := f.Stat()
		if sErr != nil {
			_ = f.Close()
			return nil, sErr
		}
		resolved, rErr := filepath.EvalSymlinks(path)
		if rErr != nil || resolved == "" {
			_ = f.Close()
			return nil, os.ErrPermission
		}
		pathInfo, lErr := os.Lstat(resolved)
		if lErr != nil || !os.SameFile(fdInfo, pathInfo) {
			_ = f.Close()
			return nil, os.ErrPermission
		}
		if !validateFinalPath(resolved) {
			_ = f.Close()
			return nil, os.ErrPermission
		}
	}
	return f, nil
}
