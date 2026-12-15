package securefile

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// WriteFileAtomic atomically writes data to path with owner-only permissions
// (0600 on Unix; protected current-user-only DACL on Windows).
//
// Parent directories are created with 0700 on Unix without modifying inherited
// Windows ACLs on shared parent directories. Symlink and directory targets are
// rejected fail-closed.
func WriteFileAtomic(path string, data []byte) error {
	cleanPath := filepath.Clean(strings.TrimSpace(path))
	if cleanPath == "" || cleanPath == "." {
		return fmt.Errorf("securefile: empty target path")
	}

	if fi, err := os.Lstat(cleanPath); err == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("securefile: refusing to overwrite symlink: %s", cleanPath)
		}
		if fi.IsDir() {
			return fmt.Errorf("securefile: target path is a directory: %s", cleanPath)
		}
	} else if !os.IsNotExist(err) {
		return err
	}

	dir := filepath.Dir(cleanPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	f, err := os.CreateTemp(dir, "."+filepath.Base(cleanPath)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := f.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	// Lock down permissions on the empty temp file before writing secret bytes.
	if err := restrictOpenTempFile(f, tmpPath); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, cleanPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// Restrict tightens permissions on an existing regular file to owner-only
// (0600 on Unix; protected current-user-only DACL on Windows).
// Symlinks and directories are refused fail-closed.
func Restrict(path string) error {
	cleanPath := filepath.Clean(strings.TrimSpace(path))
	if cleanPath == "" || cleanPath == "." {
		return fmt.Errorf("securefile: empty path")
	}
	fi, err := os.Lstat(cleanPath)
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("securefile: refusing to restrict symlink: %s", cleanPath)
	}
	if fi.IsDir() {
		return fmt.Errorf("securefile: refusing to restrict directory: %s", cleanPath)
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("securefile: refusing to restrict non-regular file: %s", cleanPath)
	}
	return restrictExistingFile(cleanPath)
}

// VerifyPrivateFile checks that path is a regular non-symlink file restricted to
// the current owner: exact mode 0600 on Unix, or a protected non-inherited DACL
// granting access solely to the current user SID on Windows.
func VerifyPrivateFile(path string) error {
	cleanPath := filepath.Clean(strings.TrimSpace(path))
	if cleanPath == "" || cleanPath == "." {
		return fmt.Errorf("securefile: empty path")
	}
	fi, err := os.Lstat(cleanPath)
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("securefile: %s is a symlink", cleanPath)
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("securefile: %s is not a regular file", cleanPath)
	}
	return verifyPrivateFilePlatform(cleanPath, fi)
}

// AssertPrivateFile fails the test if path does not satisfy VerifyPrivateFile.
func AssertPrivateFile(t testing.TB, path string) {
	t.Helper()
	if err := VerifyPrivateFile(path); err != nil {
		t.Fatalf("private file check failed for %s: %v", path, err)
	}
}
