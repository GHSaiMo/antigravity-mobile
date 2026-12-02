package inspector

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDetectDesktopAppPath_ExplicitEnvOverride(t *testing.T) {
	tmp := t.TempDir()
	var custom string
	if runtime.GOOS == "darwin" {
		custom = filepath.Join(tmp, "CustomAntigravity.app")
		if err := os.MkdirAll(custom, 0o755); err != nil {
			t.Fatal(err)
		}
	} else {
		custom = filepath.Join(tmp, "antigravity-custom")
		if err := os.WriteFile(custom, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("MGY_DESKTOP_APP_PATH", custom)
	if got := DetectDesktopAppPath(); got != custom {
		t.Fatalf("DetectDesktopAppPath() = %q, want %q", got, custom)
	}
}

func TestIsSafeDesktopProxyURL(t *testing.T) {
	valid := []string{
		"http://127.0.0.1:7890",
		"https://proxy.example.com:8443",
		"socks5://127.0.0.1:1080",
		"socks5h://127.0.0.1:1080",
	}
	for _, u := range valid {
		if !IsSafeDesktopProxyURL(u) {
			t.Errorf("IsSafeDesktopProxyURL(%q) = false, want true", u)
		}
	}
	invalid := []string{
		"",
		"file:///etc/passwd",
		"http://127.0.0.1:7890\nfoo=bar",
		"javascript:alert(1)",
		"not-a-url",
	}
	for _, u := range invalid {
		if IsSafeDesktopProxyURL(u) {
			t.Errorf("IsSafeDesktopProxyURL(%q) = true, want false", u)
		}
	}
}

func TestAppendDesktopProxyEnv(t *testing.T) {
	base := []string{"PATH=/usr/bin"}
	out := appendDesktopProxyEnv(base, DesktopLaunchOptions{
		ProxyURL: "http://127.0.0.1:7890",
		NoProxy:  "localhost,127.0.0.1",
	})
	joined := strings.Join(out, "\n")
	if !strings.Contains(joined, "https_proxy=http://127.0.0.1:7890") ||
		!strings.Contains(joined, "NO_PROXY=localhost,127.0.0.1") {
		t.Fatalf("missing proxy env vars in %v", out)
	}
	// Unsafe proxy URL must be ignored
	outUnsafe := appendDesktopProxyEnv(base, DesktopLaunchOptions{
		ProxyURL: "file:///bad",
	})
	if len(outUnsafe) != len(base) {
		t.Fatalf("unsafe proxy should not append env vars, got %v", outUnsafe)
	}
}
