package main

import (
	"os"
	"path/filepath"
	"testing"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/testutil"
)

func TestExtractGlobalCLIFlagsProfile(t *testing.T) {
	args, opts, err := extractGlobalCLIFlags([]string{"status", "--profile", "work", "--json"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if opts.Profile != "work" || !opts.JSON {
		t.Fatalf("unexpected opts: %+v", opts)
	}
	if len(args) != 1 || args[0] != "status" {
		t.Fatalf("unexpected remaining args: %v", args)
	}

	args2, opts2, err := extractGlobalCLIFlags([]string{"-profile=dev_2", "pair"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if opts2.Profile != "dev_2" || len(args2) != 1 || args2[0] != "pair" {
		t.Fatalf("unexpected opts2=%+v args2=%v", opts2, args2)
	}

	if _, _, err := extractGlobalCLIFlags([]string{"--profile"}); err == nil {
		t.Fatalf("expected error for missing --profile value")
	}
	if _, _, err := extractGlobalCLIFlags([]string{"--profile="}); err == nil {
		t.Fatalf("expected error for empty --profile= value")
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

	// Reject path traversal profile names.
	if _, err := applyGlobalProfileOverride("../evil", ""); err == nil {
		t.Fatalf("expected error for path-traversal profile name")
	}

	// Create a fake ParaGravity profile root so auto-detection triggers.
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

func TestDefaultPortWithProfile(t *testing.T) {
	t.Setenv("MULTIGRAVITY_PORT", "")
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

	// Explicit MULTIGRAVITY_PORT overrides profile port.
	t.Setenv("MULTIGRAVITY_PORT", "59123")
	if got := defaultPort(); got != 59123 {
		t.Fatalf("defaultPort() with MULTIGRAVITY_PORT = %d, want 59123", got)
	}
}
