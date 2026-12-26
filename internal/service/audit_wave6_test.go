package service

import (
	"os"
	"runtime"
	"testing"
)

func TestWave6_SaveWindowsUserServiceSpecAtomicRoundTrip(t *testing.T) {
	dir := t.TempDir()
	want := WindowsUserServiceSpec{
		Backend:     WindowsBackendHKCURun,
		Name:        DefaultWindowsTaskName,
		BinaryPath:  `C:\Users\test\mgy.exe`,
		Args:        []string{"run", "--port", "9000"},
		DataDir:     dir,
		LogPath:     `C:\Users\test\gateway.log`,
		CommandLine: `"C:\Users\test\mgy.exe" run --port 9000`,
	}
	if err := SaveWindowsUserServiceSpec(dir, want); err != nil {
		t.Fatalf("SaveWindowsUserServiceSpec: %v", err)
	}
	got, err := LoadWindowsUserServiceSpec(dir)
	if err != nil {
		t.Fatalf("LoadWindowsUserServiceSpec: %v", err)
	}
	if got.CommandLine != want.CommandLine || got.Backend != want.Backend || len(got.Args) != len(want.Args) {
		t.Fatalf("round-trip mismatch: got=%+v want=%+v", got, want)
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(WindowsUserServiceSpecPath(dir))
		if err != nil {
			t.Fatalf("stat spec: %v", err)
		}
		if fi.Mode().Perm()&0o077 != 0 {
			t.Fatalf("expected private permissions (0600), got %o", fi.Mode().Perm())
		}
	}
}
