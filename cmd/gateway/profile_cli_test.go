package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/testutil"
)

func TestExtractGlobalCLIFlagsProfile(t *testing.T) {
	args, opts, err := extractGlobalCLIFlags([]string{
		"status",
		"--profile", "work",
		"--antigravity-data-dir", "/tmp/ag-work",
		"--host-name", "MacBook · work",
		"--json",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if opts.Profile != "work" || opts.AntigravityDataDir != "/tmp/ag-work" || opts.HostName != "MacBook · work" || !opts.JSON {
		t.Fatalf("unexpected opts: %+v", opts)
	}
	if len(args) != 1 || args[0] != "status" {
		t.Fatalf("unexpected remaining args: %v", args)
	}

	args2, opts2, err := extractGlobalCLIFlags([]string{
		"-profile=dev_2",
		"-antigravity-data-dir=/tmp/dev2",
		"-host-name=Studio-Dev",
		"pair",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if opts2.Profile != "dev_2" || opts2.AntigravityDataDir != "/tmp/dev2" || opts2.HostName != "Studio-Dev" || len(args2) != 1 || args2[0] != "pair" {
		t.Fatalf("unexpected opts2=%+v args2=%v", opts2, args2)
	}

	for _, bad := range [][]string{
		{"--profile"},
		{"--profile="},
		{"--antigravity-data-dir"},
		{"--antigravity-data-dir="},
		{"--host-name"},
		{"--host-name="},
	} {
		if _, _, err := extractGlobalCLIFlags(bad); err == nil {
			t.Fatalf("expected error for invalid global flag %v", bad)
		}
	}
}

func TestApplyGlobalProfileOverrideAndLockIsolation(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	t.Setenv("MGY_PROFILE", "")
	t.Setenv("MULTIGRAVITY_PROFILE", "")
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("PARAGRAVITY_PROFILES_DIR", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_STRICT_DATA_DIR", "")

	// Reject path traversal profile names.
	if _, err := applyGlobalProfileOverride("../evil", ""); err == nil {
		t.Fatalf("expected error for path-traversal profile name")
	}

	// Create a fake ParaGravity profile root so post-LoadDotEnv auto-detection triggers.
	pgProfileRoot := filepath.Join(tmpHome, ".antigravity-profiles", "work")
	if err := os.MkdirAll(pgProfileRoot, 0o700); err != nil {
		t.Fatalf("mkdir pgProfileRoot: %v", err)
	}

	profile, err := applyGlobalProfileOverride("work", "")
	if err != nil {
		t.Fatalf("applyGlobalProfileOverride(work) failed: %v", err)
	}
	if profile != "work" {
		t.Fatalf("profile = %q, want %q", profile, "work")
	}

	wantDataDir := filepath.Join(tmpHome, ".multigravity", "profiles", "work")
	if got := config.GetDataDir(); got != wantDataDir {
		t.Fatalf("config.GetDataDir() = %q, want %q", got, wantDataDir)
	}

	// Before finalizeGlobalProfileOverrides(), MGY_ANTIGRAVITY_DATA_DIR must NOT be pre-populated
	// so explicit entries in ~/.multigravity/profiles/<name>/.env win over ParaGravity auto-detect.
	if got := os.Getenv("MGY_ANTIGRAVITY_DATA_DIR"); got != "" {
		t.Fatalf("expected MGY_ANTIGRAVITY_DATA_DIR empty before LoadDotEnv, got %q", got)
	}
	config.LoadDotEnv()
	if err := finalizeGlobalProfileOverrides(); err != nil {
		t.Fatalf("finalizeGlobalProfileOverrides() failed: %v", err)
	}

	wantAGDir := filepath.Join(pgProfileRoot, "home", ".gemini", "antigravity")
	if got := os.Getenv("MGY_ANTIGRAVITY_DATA_DIR"); got != wantAGDir {
		t.Fatalf("MGY_ANTIGRAVITY_DATA_DIR = %q, want %q", got, wantAGDir)
	}

	// Verify default gateway lock and profile gateway lock can be held concurrently without colliding.
	defaultDataDir := filepath.Join(tmpHome, ".multigravity")
	defaultLock, err := acquireInstanceLock(defaultDataDir)
	if err != nil {
		t.Fatalf("acquireInstanceLock(default) failed: %v", err)
	}
	defer defaultLock.Release()

	profileLock, err := acquireInstanceLock(wantDataDir)
	if err != nil {
		t.Fatalf("acquireInstanceLock(profile) failed while default lock is held: %v", err)
	}
	defer profileLock.Release()
}

func TestProfileDotEnvPrecedenceOverParaGravityAutoDetect(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	t.Setenv("MGY_PROFILE", "")
	t.Setenv("MULTIGRAVITY_PROFILE", "")
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_GATEWAY_NAME", "")
	t.Setenv("MULTIGRAVITY_GATEWAY_NAME", "")
	t.Setenv("PARAGRAVITY_PROFILES_DIR", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_STRICT_DATA_DIR", "")

	// Both a ParaGravity profile root AND an explicit profile .env override exist.
	if err := os.MkdirAll(filepath.Join(tmpHome, ".antigravity-profiles", "work"), 0o700); err != nil {
		t.Fatalf("mkdir pg profile: %v", err)
	}
	profileDataDir := filepath.Join(tmpHome, ".multigravity", "profiles", "work")
	if err := os.MkdirAll(profileDataDir, 0o700); err != nil {
		t.Fatalf("mkdir profile data dir: %v", err)
	}
	customAG := filepath.Join(tmpHome, "custom-work-ag")
	envContent := "MGY_ANTIGRAVITY_DATA_DIR=" + customAG + "\nMGY_GATEWAY_NAME=FromDotEnv\n"
	if err := os.WriteFile(filepath.Join(profileDataDir, ".env"), []byte(envContent), 0o600); err != nil {
		t.Fatalf("write profile .env: %v", err)
	}

	if _, err := applyGlobalProfileOverride("work", ""); err != nil {
		t.Fatalf("applyGlobalProfileOverride: %v", err)
	}
	config.LoadDotEnv()
	if err := finalizeGlobalProfileOverrides(); err != nil {
		t.Fatalf("finalizeGlobalProfileOverrides: %v", err)
	}

	if got := config.ExplicitAntigravityDataDir(); got != customAG {
		t.Fatalf("ExplicitAntigravityDataDir() = %q, want .env override %q", got, customAG)
	}
	if got := config.DefaultGatewayName(); got != "FromDotEnv" {
		t.Fatalf("DefaultGatewayName() = %q, want FromDotEnv", got)
	}

	// CLI --antigravity-data-dir and --host-name must override .env and enable strict mode.
	t.Setenv("MGY_PROFILE", "")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_GATEWAY_NAME", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	cliAG := filepath.Join(tmpHome, "cli-ag")
	if _, err := applyGlobalAntigravityDataDirOverride(cliAG); err != nil {
		t.Fatalf("applyGlobalAntigravityDataDirOverride: %v", err)
	}
	if _, err := applyGlobalHostNameOverride("CLI-Host"); err != nil {
		t.Fatalf("applyGlobalHostNameOverride: %v", err)
	}
	config.LoadDotEnv()
	if got := config.ExplicitAntigravityDataDir(); got != cliAG {
		t.Fatalf("CLI --antigravity-data-dir = %q, want %q", got, cliAG)
	}
	if !config.StrictAntigravityDataDirEnabled() {
		t.Fatalf("expected --antigravity-data-dir to enable strict fail-closed pinning")
	}
	if got := config.DefaultGatewayName(); got != "CLI-Host" {
		t.Fatalf("CLI --host-name = %q, want CLI-Host", got)
	}
}

func TestDefaultPortWithProfileAndPersistence(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_PORT", "")
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_PROFILE", "")
	t.Setenv("MULTIGRAVITY_PROFILE", "")

	if got := defaultPort(); got != 58900 {
		t.Fatalf("defaultPort() without profile = %d, want 58900", got)
	}

	// Never collide with 58900 or DefaultTLSPort (58943) across many profile names.
	for i := 0; i < 500; i++ {
		p := profileDefaultPort(fmt.Sprintf("profile-%d", i))
		if p < profilePortRangeStart || p > profilePortRangeEnd {
			t.Fatalf("profileDefaultPort out of range: %d", p)
		}
		if p == 58900 || p == config.DefaultTLSPort {
			t.Fatalf("profileDefaultPort collided with reserved port: %d", p)
		}
	}

	t.Setenv("MGY_PROFILE", "work")
	p1 := defaultPort()
	p2 := defaultPort()
	if p1 != p2 {
		t.Fatalf("defaultPort() should be deterministic for same profile: %d vs %d", p1, p2)
	}
	if p1 < 58901 || p1 > 58999 || p1 == config.DefaultTLSPort {
		t.Fatalf("profile defaultPort() = %d, want range 58901..58999 excluding 58943", p1)
	}

	// Bind and persist port, then verify defaultPort() and subsequent restarts reuse it,
	// and verify occupied port automatically selects a different free port and updates persistence.
	profileDir := filepath.Join(tmpHome, ".multigravity", "profiles", "work")
	ln1, bound1, _, _, _, err := bindProfileGatewayListener("127.0.0.1", false, profileDir, "work", config.DefaultTLSPort)
	if err != nil {
		t.Fatalf("bindProfileGatewayListener(first) failed: %v", err)
	}
	if persisted := config.ReadPersistedProfilePort(profileDir); persisted != bound1 {
		ln1.Close()
		t.Fatalf("persisted port = %d, want %d", persisted, bound1)
	}
	if got := defaultPort(); got != bound1 {
		ln1.Close()
		t.Fatalf("defaultPort() after persist = %d, want %d", got, bound1)
	}

	// While ln1 holds bound1, a second bind on the same profile must pick another free port (never 58943).
	ln2, bound2, _, _, _, err := bindProfileGatewayListener("127.0.0.1", false, profileDir, "work", config.DefaultTLSPort)
	if err != nil {
		ln1.Close()
		t.Fatalf("bindProfileGatewayListener(occupied fallback) failed: %v", err)
	}
	ln1.Close()
	if bound2 == bound1 || bound2 == config.DefaultTLSPort {
		ln2.Close()
		t.Fatalf("expected different non-TLS fallback port, got bound2=%d (bound1=%d)", bound2, bound1)
	}
	ln2.Close()

	// After releasing ln2, a fresh bind reuses the persisted bound2 stably.
	ln3, bound3, _, _, _, err := bindProfileGatewayListener("127.0.0.1", false, profileDir, "work", config.DefaultTLSPort)
	if err != nil {
		t.Fatalf("bindProfileGatewayListener(reuse) failed: %v", err)
	}
	ln3.Close()
	if bound3 != bound2 {
		t.Fatalf("expected restart to reuse persisted port %d, got %d", bound2, bound3)
	}

	// Explicit MULTIGRAVITY_PORT still overrides profile/persisted port.
	t.Setenv("MULTIGRAVITY_PORT", "59123")
	if got := defaultPort(); got != 59123 {
		t.Fatalf("defaultPort() with MULTIGRAVITY_PORT = %d, want 59123", got)
	}
}
