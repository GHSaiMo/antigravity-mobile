package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"antigravity-mobile/internal/testutil"
)

func TestValidateProfileName(t *testing.T) {
	validCases := []string{"work", "acct2", "dev-01", "team_alpha", "v1.2"}
	for _, tc := range validCases {
		got, err := ValidateProfileName(" " + tc + " ")
		if err != nil {
			t.Fatalf("ValidateProfileName(%q) unexpected error: %v", tc, err)
		}
		if got != tc {
			t.Fatalf("ValidateProfileName(%q) = %q, want %q", tc, got, tc)
		}
	}

	invalidCases := []string{
		"",
		"   ",
		".",
		"..",
		"../escape",
		"a/b",
		`a\b`,
		"-leading-dash",
		".hidden",
		"trailing.",
		"CON",
		"nul",
		"com1",
		"LPT9.dev",
		"has space",
		strings.Repeat("a", 33),
	}
	for _, tc := range invalidCases {
		if _, err := ValidateProfileName(tc); err == nil {
			t.Fatalf("ValidateProfileName(%q) expected error, got nil", tc)
		}
	}
}

func TestGetDataDirWithActiveProfile(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_PROFILE", "work")
	t.Setenv("MULTIGRAVITY_PROFILE", "")

	got := GetDataDir()
	want := filepath.Join(tmpHome, ".multigravity", "profiles", "work")
	if got != want {
		t.Fatalf("GetDataDir() = %q, want %q", got, want)
	}

	// Explicit MULTIGRAVITY_DATA_DIR must still win over MGY_PROFILE.
	custom := filepath.Join(tmpHome, "custom-mgy")
	t.Setenv("MULTIGRAVITY_DATA_DIR", custom)
	if got := GetDataDir(); got != custom {
		t.Fatalf("GetDataDir() with explicit override = %q, want %q", got, custom)
	}
}

func TestResolveParaGravityAntigravityDataDir(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	t.Setenv("PARAGRAVITY_PROFILES_DIR", "")

	// Absent profile directory returns "".
	if got := ResolveParaGravityAntigravityDataDir("work"); got != "" {
		t.Fatalf("expected empty string when profile dir does not exist, got %q", got)
	}

	// Default ~/.antigravity-profiles/<profile> layout.
	profileRoot := filepath.Join(tmpHome, ".antigravity-profiles", "work")
	if err := os.MkdirAll(profileRoot, 0o700); err != nil {
		t.Fatalf("mkdir profileRoot: %v", err)
	}
	want := filepath.Join(profileRoot, "home", ".gemini", "antigravity")
	if got := ResolveParaGravityAntigravityDataDir("work"); got != want {
		t.Fatalf("ResolveParaGravityAntigravityDataDir(work) = %q, want %q", got, want)
	}

	// PARAGRAVITY_PROFILES_DIR override takes precedence.
	altBase := filepath.Join(tmpHome, "alt-profiles")
	altProfile := filepath.Join(altBase, "lab")
	if err := os.MkdirAll(altProfile, 0o700); err != nil {
		t.Fatalf("mkdir altProfile: %v", err)
	}
	t.Setenv("PARAGRAVITY_PROFILES_DIR", altBase)
	wantAlt := filepath.Join(altProfile, "home", ".gemini", "antigravity")
	if got := ResolveParaGravityAntigravityDataDir("lab"); got != wantAlt {
		t.Fatalf("ResolveParaGravityAntigravityDataDir(lab) = %q, want %q", got, wantAlt)
	}

	// Leading "~/" in PARAGRAVITY_PROFILES_DIR must expand against HOME.
	t.Setenv("PARAGRAVITY_PROFILES_DIR", "~/alt-profiles")
	if got := ResolveParaGravityAntigravityDataDir("lab"); got != wantAlt {
		t.Fatalf("ResolveParaGravityAntigravityDataDir(lab with ~/) = %q, want %q", got, wantAlt)
	}
}

func TestNormalizeAntigravityDataDirAndStrictFlag(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	t.Setenv("PARAGRAVITY_PROFILES_DIR", "")
	t.Setenv("MGY_PROFILE", "")
	t.Setenv("MULTIGRAVITY_PROFILE", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_STRICT_DATA_DIR", "")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")

	// Strict mode must stay active whenever MGY_PROFILE is set, even if MGY_ANTIGRAVITY_DATA_DIR is empty (fail-closed).
	if StrictAntigravityDataDirEnabled() {
		t.Fatalf("expected strict mode false when unset")
	}
	t.Setenv("MGY_PROFILE", "work")
	if !StrictAntigravityDataDirEnabled() {
		t.Fatalf("expected strict mode true when MGY_PROFILE is set even without MGY_ANTIGRAVITY_DATA_DIR")
	}
	t.Setenv("MGY_PROFILE", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "1")
	if !StrictAntigravityDataDirEnabled() {
		t.Fatalf("expected strict mode true when MGY_STRICT_DATA_DIR=1")
	}

	// ParaGravity profile root normalizes to .../home/.gemini/antigravity.
	pgRoot := filepath.Join(tmpHome, ".antigravity-profiles", "work")
	if err := os.MkdirAll(filepath.Join(pgRoot, "home"), 0o700); err != nil {
		t.Fatalf("mkdir pgRoot/home: %v", err)
	}
	wantPG := filepath.Join(pgRoot, "home", ".gemini", "antigravity")
	if got := NormalizeAntigravityDataDir(pgRoot); got != wantPG {
		t.Fatalf("NormalizeAntigravityDataDir(pgRoot) = %q, want %q", got, wantPG)
	}

	// Redirected HOME containing .gemini/antigravity normalizes to <home>/.gemini/antigravity.
	customHome := filepath.Join(tmpHome, "alt-home")
	wantHomeAG := filepath.Join(customHome, ".gemini", "antigravity")
	if err := os.MkdirAll(wantHomeAG, 0o700); err != nil {
		t.Fatalf("mkdir wantHomeAG: %v", err)
	}
	if got := NormalizeAntigravityDataDir(customHome); got != wantHomeAG {
		t.Fatalf("NormalizeAntigravityDataDir(customHome) = %q, want %q", got, wantHomeAG)
	}

	// Direct custom data dir stays untouched.
	directDir := filepath.Join(tmpHome, "custom-ag")
	if got := NormalizeAntigravityDataDir(directDir); got != directDir {
		t.Fatalf("NormalizeAntigravityDataDir(directDir) = %q, want %q", got, directDir)
	}
}

func TestPersistedProfilePortRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if got := ReadPersistedProfilePort(dir); got != 0 {
		t.Fatalf("expected 0 before write, got %d", got)
	}
	if err := WritePersistedProfilePort(dir, 58927); err != nil {
		t.Fatalf("WritePersistedProfilePort failed: %v", err)
	}
	if got := ReadPersistedProfilePort(dir); got != 58927 {
		t.Fatalf("ReadPersistedProfilePort() = %d, want 58927", got)
	}
	// Reserved ports (58900 and DefaultTLSPort 58943) must be ignored if tampered/legacy on disk.
	if err := os.WriteFile(filepath.Join(dir, profilePortFilename), []byte("58943\n"), 0o600); err != nil {
		t.Fatalf("write reserved port: %v", err)
	}
	if got := ReadPersistedProfilePort(dir); got != 0 {
		t.Fatalf("expected 0 for reserved TLS port 58943, got %d", got)
	}
}

func TestFormatProfileGatewayName(t *testing.T) {
	if got := formatProfileGatewayName("MacBook", "work", 24); got != "MacBook · work" {
		t.Fatalf("got %q, want %q", got, "MacBook · work")
	}

	// Long hostname must truncate the host prefix while preserving " · <profile>" within 24 runes.
	got := formatProfileGatewayName("VeryLongMacBookProMachineName", "work", 24)
	if len([]rune(got)) > 24 {
		t.Fatalf("exceeded 24 runes: %q (%d)", got, len([]rune(got)))
	}
	if !strings.HasSuffix(got, " · work") {
		t.Fatalf("expected suffix ' · work', got %q", got)
	}
}

func TestDefaultGatewayNameWithProfileAndExplicitOverride(t *testing.T) {
	t.Setenv("MGY_GATEWAY_NAME", "")
	t.Setenv("MULTIGRAVITY_GATEWAY_NAME", "")
	t.Setenv("MGY_PROFILE", "work")
	t.Setenv("MULTIGRAVITY_PROFILE", "")

	got := DefaultGatewayName()
	if !strings.HasSuffix(got, " · work") && got != "work" {
		t.Fatalf("DefaultGatewayName() with MGY_PROFILE=work = %q, expected profile suffix", got)
	}
	if len([]rune(got)) > 24 {
		t.Fatalf("DefaultGatewayName() exceeded 24 runes: %q", got)
	}

	// Explicit MGY_GATEWAY_NAME must override without appending profile again.
	t.Setenv("MGY_GATEWAY_NAME", "Studio-Work")
	if got := DefaultGatewayName(); got != "Studio-Work" {
		t.Fatalf("DefaultGatewayName() with explicit override = %q, want %q", got, "Studio-Work")
	}
}
