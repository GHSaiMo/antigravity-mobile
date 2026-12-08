//go:build !windows

package securefile

import (
	"fmt"
	"os"
)

func restrictOpenTempFile(f *os.File, _ string) error {
	return f.Chmod(0o600)
}

func restrictExistingFile(path string) error {
	return os.Chmod(path, 0o600)
}

func verifyPrivateFilePlatform(_ string, fi os.FileInfo) error {
	if perm := fi.Mode().Perm(); perm != 0o600 {
		return fmt.Errorf("mode = %04o, want 0600", perm)
	}
	return nil
}
