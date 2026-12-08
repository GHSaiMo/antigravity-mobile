package testutil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTempHomeIsolatesHomeAndConfigDirs(t *testing.T) {
	dir := TempHome(t)

	if got := os.Getenv("HOME"); got != dir {
		t.Fatalf("HOME = %q, want %q", got, dir)
	}
	if got := os.Getenv("USERPROFILE"); got != dir {
		t.Fatalf("USERPROFILE = %q, want %q", got, dir)
	}
	if got := os.Getenv("APPDATA"); got != filepath.Join(dir, "AppData", "Roaming") {
		t.Fatalf("APPDATA = %q, want %q", got, filepath.Join(dir, "AppData", "Roaming"))
	}
	if got := os.Getenv("LOCALAPPDATA"); got != filepath.Join(dir, "AppData", "Local") {
		t.Fatalf("LOCALAPPDATA = %q, want %q", got, filepath.Join(dir, "AppData", "Local"))
	}
	if got := os.Getenv("XDG_CONFIG_HOME"); got != filepath.Join(dir, ".config") {
		t.Fatalf("XDG_CONFIG_HOME = %q, want %q", got, filepath.Join(dir, ".config"))
	}
	if got := os.Getenv("XDG_CACHE_HOME"); got != filepath.Join(dir, ".cache") {
		t.Fatalf("XDG_CACHE_HOME = %q, want %q", got, filepath.Join(dir, ".cache"))
	}

	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("os.UserHomeDir() error: %v", err)
	}
	if home != dir {
		t.Fatalf("os.UserHomeDir() = %q, want %q", home, dir)
	}
}
