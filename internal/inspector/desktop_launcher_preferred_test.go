package inspector

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidatedPreferredDesktopAppPathForOS(t *testing.T) {
	tmp := t.TempDir()

	// Windows: accepts real Antigravity IDE.exe and Antigravity.exe, rejects arbitrary binaries or directories.
	winIDE := filepath.Join(tmp, "Antigravity IDE.exe")
	if err := os.WriteFile(winIDE, []byte("exe"), 0o600); err != nil {
		t.Fatal(err)
	}
	winBad := filepath.Join(tmp, "cmd.exe")
	if err := os.WriteFile(winBad, []byte("exe"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := validatedPreferredDesktopAppPathForOS("windows", winIDE); got != filepath.Clean(winIDE) {
		t.Fatalf("expected valid windows IDE exe, got %q", got)
	}
	if got := validatedPreferredDesktopAppPathForOS("windows", winBad); got != "" {
		t.Fatalf("expected cmd.exe to be rejected, got %q", got)
	}
	if got := validatedPreferredDesktopAppPathForOS("windows", winIDE+"\nmalicious"); got != "" {
		t.Fatalf("expected control char path to be rejected, got %q", got)
	}

	// macOS: accepts real Antigravity IDE.app bundle directory, rejects non-Antigravity bundles.
	macIDE := filepath.Join(tmp, "Antigravity IDE.app")
	if err := os.MkdirAll(macIDE, 0o755); err != nil {
		t.Fatal(err)
	}
	macBad := filepath.Join(tmp, "Safari.app")
	if err := os.MkdirAll(macBad, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := validatedPreferredDesktopAppPathForOS("darwin", macIDE); got != filepath.Clean(macIDE) {
		t.Fatalf("expected valid macOS IDE bundle, got %q", got)
	}
	if got := validatedPreferredDesktopAppPathForOS("darwin", macBad); got != "" {
		t.Fatalf("expected Safari.app to be rejected, got %q", got)
	}
	if got := validatedPreferredDesktopAppPathForOS("darwin", "Antigravity IDE.app"); got != "" {
		t.Fatalf("expected relative macOS bundle path to be rejected, got %q", got)
	}
}
