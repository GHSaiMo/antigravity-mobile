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
		finalPath := path
		if resolved, rErr := filepath.EvalSymlinks(path); rErr == nil && resolved != "" {
			finalPath = resolved
		}
		if !validateFinalPath(finalPath) {
			_ = f.Close()
			return nil, os.ErrPermission
		}
	}
	return f, nil
}
