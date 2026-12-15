//go:build !windows

package securefile

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

func restrictOpenTempFile(f *os.File, _ string) error {
	return f.Chmod(0o600)
}

func restrictExistingFile(path string) error {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		if errors.Is(err, syscall.ELOOP) {
			return fmt.Errorf("securefile: refusing to restrict symlink: %s", path)
		}
		return err
	}
	f := os.NewFile(uintptr(fd), path)
	if f == nil {
		_ = syscall.Close(fd)
		return fmt.Errorf("securefile: failed to wrap descriptor for %s", path)
	}
	defer func() {
		_ = f.Close()
	}()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("securefile: refusing to restrict non-regular file: %s", path)
	}
	return f.Chmod(0o600)
}

func verifyPrivateFilePlatform(_ string, fi os.FileInfo) error {
	if perm := fi.Mode().Perm(); perm != 0o600 {
		return fmt.Errorf("mode = %04o, want 0600", perm)
	}
	return nil
}
