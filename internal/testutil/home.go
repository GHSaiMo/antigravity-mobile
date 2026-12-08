package testutil

import (
	"path/filepath"
	"testing"
)

// SetHome isolates user home and platform config/cache environment variables to dir
// for the duration of the test, preventing tests from reading or writing the host's
// real ~/.gemini, %USERPROFILE%, %APPDATA%, %LOCALAPPDATA%, or XDG directories.
func SetHome(t testing.TB, dir string) {
	t.Helper()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("APPDATA", filepath.Join(dir, "AppData", "Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(dir, "AppData", "Local"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, ".cache"))
}

// TempHome creates a fresh t.TempDir() and isolates user home and platform
// config/cache directories to it via SetHome.
func TempHome(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	SetHome(t, dir)
	return dir
}
