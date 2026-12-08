//go:build windows

package updater

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsWindowsFileLocked_RunningExeVsUnlockedFile(t *testing.T) {
	exePath, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	if !isWindowsFileLocked(exePath) {
		t.Fatalf("expected currently running executable %s to be reported as locked", exePath)
	}

	unlockedPath := filepath.Join(t.TempDir(), "unlocked.bin")
	if err := os.WriteFile(unlockedPath, []byte("ok"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if isWindowsFileLocked(unlockedPath) {
		t.Fatalf("expected regular writable file %s not to be reported as locked", unlockedPath)
	}
}
