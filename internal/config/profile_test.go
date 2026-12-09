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
