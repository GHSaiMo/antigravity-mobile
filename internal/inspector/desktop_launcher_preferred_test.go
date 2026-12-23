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

func TestSanitizeAndExtractWhitelistedDesktopExtraArgs(t *testing.T) {
	t.Run("extracts_loopback_cdp_flags_from_main_process", func(t *testing.T) {
		cmdline := `"C:\Users\alice\AppData\Local\Programs\antigravity\Antigravity.exe" --remote-debugging-port=9333 --remote-debugging-address=127.0.0.1 --no-sandbox --proxy-server=http://evil`
		got := ExtractWhitelistedDesktopExtraArgs(cmdline)
		want := []string{"--remote-debugging-port=9333", "--remote-debugging-address=127.0.0.1"}
		if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
			t.Fatalf("ExtractWhitelistedDesktopExtraArgs() = %v, want %v", got, want)
		}
	})

	t.Run("supports_space_separated_flags_and_port_zero", func(t *testing.T) {
		cmdline := `/Applications/Antigravity.app/Contents/MacOS/Antigravity --remote-debugging-port 0 --remote-debugging-address localhost`
		got := ExtractWhitelistedDesktopExtraArgs(cmdline)
		want := []string{"--remote-debugging-port=0", "--remote-debugging-address=localhost"}
		if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
			t.Fatalf("ExtractWhitelistedDesktopExtraArgs() = %v, want %v", got, want)
		}
	})

	t.Run("ignores_electron_subprocesses", func(t *testing.T) {
		cmdline := `"C:\Apps\Antigravity.exe" --type=renderer --remote-debugging-port=9333`
		if got := ExtractWhitelistedDesktopExtraArgs(cmdline); len(got) != 0 {
			t.Fatalf("expected Electron subprocess to yield no extra args, got %v", got)
		}
		cmdline2 := `/Applications/Antigravity.app/Contents/MacOS/Antigravity --type gpu-process --remote-debugging-port=9333`
		if got := ExtractWhitelistedDesktopExtraArgs(cmdline2); len(got) != 0 {
			t.Fatalf("expected split --type subprocess to yield no extra args, got %v", got)
		}
	})

	t.Run("rejects_non_loopback_bad_ports_and_injection", func(t *testing.T) {
		got := SanitizeDesktopExtraArgs([]string{
			"--remote-debugging-address=0.0.0.0",
			"--remote-debugging-address=192.168.1.10",
			"--remote-debugging-port=70000",
			"--remote-debugging-port=-1",
			"--remote-debugging-port=09333",
			"--remote-debugging-port=9333\n--evil",
			"--no-sandbox",
			"--remote-debugging-port=9222",
			"--remote-debugging-port=9333", // duplicate ignored
			"--remote-debugging-address=::1",
		})
		want := []string{"--remote-debugging-port=9222", "--remote-debugging-address=::1"}
		if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
			t.Fatalf("SanitizeDesktopExtraArgs() = %v, want %v", got, want)
		}
	})
}
