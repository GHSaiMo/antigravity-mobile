package main

import (
	"net"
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
		"--host-name", "Studio Work",
		"--json",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if opts.Profile != "work" || opts.AntigravityDataDir != "/tmp/ag-work" || opts.HostName != "Studio Work" || !opts.JSON {
		t.Fatalf("unexpected opts: %+v", opts)
	}
	if len(args) != 1 || args[0] != "status" {
		t.Fatalf("unexpected remaining args: %v", args)
	}

	args2, opts2, err := extractGlobalCLIFlags([]string{
		"-profile=dev_2",
		"-antigravity-data-dir=/tmp/ag-dev",
		"-host-name=Dev Box",
		"pair",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if opts2.Profile != "dev_2" || opts2.AntigravityDataDir != "/tmp/ag-dev" || opts2.HostName != "Dev Box" || len(args2) != 1 || args2[0] != "pair" {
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
			t.Fatalf("expected error for %v", bad)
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
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	t.Setenv("MGY_GATEWAY_NAME", "")
	t.Setenv("PARAGRAVITY_PROFILES_DIR", "")

	// Reject path traversal profile names.
	if _, err := applyGlobalProfileOverride("../evil", "", ""); err == nil {
		t.Fatalf("expected error for path-traversal profile name")
	}

	// Create a fake ParaGravity profile root so auto-detection triggers.
	pgProfileRoot := filepath.Join(tmpHome, ".antigravity-profiles", "work")
	if err := os.MkdirAll(pgProfileRoot, 0o700); err != nil {
		t.Fatalf("mkdir pgProfileRoot: %v", err)
	}

	profile, err := applyGlobalProfileOverride("work", "", "")
	if err != nil {
		t.Fatalf("applyGlobalProfileOverride(work) failed: %v", err)
	}
	if profile != "work" {
		t.Fatalf("profile = %q, want %q", profile, "work")
	}
	if os.Getenv("MGY_STRICT_DATA_DIR") != "1" {
		t.Fatalf("expected MGY_STRICT_DATA_DIR=1 in profile mode")
	}

	wantDataDir := filepath.Join(tmpHome, ".multigravity", "profiles", "work")
	if got := config.GetDataDir(); got != wantDataDir {
		t.Fatalf("config.GetDataDir() = %q, want %q", got, wantDataDir)
	}

	wantAGDir := filepath.Join(pgProfileRoot, "home", ".gemini", "antigravity")
	if got := os.Getenv("MGY_ANTIGRAVITY_DATA_DIR"); got != wantAGDir {
		t.Fatalf("MGY_ANTIGRAVITY_DATA_DIR = %q, want %q", got, wantAGDir)
	}

	// --antigravity-data-dir pointing at a ParaGravity profile root normalizes to .../home/.gemini/antigravity.
	if err := os.MkdirAll(wantAGDir, 0o700); err != nil {
		t.Fatalf("mkdir wantAGDir: %v", err)
	}
	normDir, err := applyGlobalAntigravityDataDirOverride(pgProfileRoot)
	if err != nil || normDir != wantAGDir {
		t.Fatalf("applyGlobalAntigravityDataDirOverride(%q) = (%q, %v), want %q", pgProfileRoot, normDir, err, wantAGDir)
	}

	// --host-name sets MGY_GATEWAY_NAME cleanly.
	if err := applyGlobalHostNameOverride("MacBook · Custom"); err != nil {
		t.Fatalf("applyGlobalHostNameOverride failed: %v", err)
	}
	if got := config.DefaultGatewayName(); got != "MacBook · Custom" {
		t.Fatalf("DefaultGatewayName() = %q, want %q", got, "MacBook · Custom")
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

func TestBindGatewayListenerPersistedProfileAutoPort(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	profileDir := filepath.Join(tmpHome, ".multigravity", "profiles", "work")

	// Occupy the deterministic initial port for "work" to verify auto-port skips busy ports and persists the chosen one.
	busyPort := profileDefaultPort("work")
	blocker, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", "0"))
	if err != nil {
		t.Fatalf("listen helper: %v", err)
	}
	blocker.Close()

	// Try occupying busyPort; if already busy externally that's also fine for this test.
	occupier, occErr := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", "0"))
	if occErr == nil {
		occupier.Close()
	}
	occupiedListener, occErr := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", "0"))
	if occErr != nil {
		t.Fatalf("listen occupiedListener: %v", occErr)
	}
	defer occupiedListener.Close()
	occupiedPort := occupiedListener.Addr().(*net.TCPAddr).Port

	// Persist occupiedPort as the previously saved port to deterministically force fallback to a free port.
	if err := writePersistedProfilePort(profileDir, occupiedPort); err != nil {
		t.Fatalf("writePersistedProfilePort: %v", err)
	}
	ln1, _, _, _, bound1, err := bindGatewayListener("127.0.0.1", busyPort, false, true, profileDir, "work")
	if err != nil {
		t.Fatalf("bindGatewayListener first run failed: %v", err)
	}
	ln1.Close()

	if bound1 == occupiedPort {
		t.Fatalf("expected auto-port to pick a free port different from occupied port %d", occupiedPort)
	}
	if persisted := readPersistedProfilePort(profileDir); persisted != bound1 {
		t.Fatalf("readPersistedProfilePort() = %d, want %d", persisted, bound1)
	}

	// On restart (now that bound1 is free), bindGatewayListener must reuse the persisted port bound1.
	ln2, _, _, _, bound2, err := bindGatewayListener("127.0.0.1", busyPort, false, true, profileDir, "work")
	if err != nil {
		t.Fatalf("bindGatewayListener restart failed: %v", err)
	}
	ln2.Close()
	if bound2 != bound1 {
		t.Fatalf("expected restart to reuse persisted port %d, got %d", bound1, bound2)
	}
}

func TestDefaultPortWithProfile(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_PORT", "")
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_PROFILE", "")
	t.Setenv("MULTIGRAVITY_PROFILE", "")

	if got := defaultPort(); got != 58900 {
		t.Fatalf("defaultPort() without profile = %d, want 58900", got)
	}

	t.Setenv("MGY_PROFILE", "work")
	p1 := defaultPort()
	p2 := defaultPort()
	if p1 != p2 {
		t.Fatalf("defaultPort() should be deterministic for same profile: %d vs %d", p1, p2)
	}
	if p1 < 58901 || p1 > 58999 {
		t.Fatalf("profile defaultPort() = %d, want range 58901..58999", p1)
	}

	// Persisted profile_port is reused by defaultPort().
	profileDir := filepath.Join(tmpHome, ".multigravity", "profiles", "work")
	if err := writePersistedProfilePort(profileDir, 58977); err != nil {
		t.Fatalf("writePersistedProfilePort: %v", err)
	}
	if got := defaultPort(); got != 58977 {
		t.Fatalf("defaultPort() with persisted profile_port = %d, want 58977", got)
	}

	// Explicit MULTIGRAVITY_PORT overrides persisted profile port.
	t.Setenv("MULTIGRAVITY_PORT", "59123")
	if got := defaultPort(); got != 59123 {
		t.Fatalf("defaultPort() with MULTIGRAVITY_PORT = %d, want 59123", got)
	}
}
