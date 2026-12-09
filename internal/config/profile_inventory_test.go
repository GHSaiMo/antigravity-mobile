package config

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"antigravity-mobile/internal/testutil"
)

func TestReadEnvFileValueIsReadOnlyAndOrdered(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	body := "# comment\n\nMGY_ANTIGRAVITY_DATA_DIR=\nMGY_ANTIGRAVITY_DATA_DIR=\"\"\nMULTIGRAVITY_ANTIGRAVITY_DATA_DIR=/legacy\nMGY_ANTIGRAVITY_DATA_DIR='~/ag'\nMGY_ANTIGRAVITY_DATA_DIR=/second-ignored\nBROKEN_LINE\n"
	if err := os.WriteFile(envPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")

	if got := ReadEnvFileValue(envPath, "MGY_ANTIGRAVITY_DATA_DIR", "MULTIGRAVITY_ANTIGRAVITY_DATA_DIR"); got != "~/ag" {
		t.Fatalf("got %q, want ~/ag (first occurrence, quotes stripped, key order respected)", got)
	}
	if got := ReadEnvFileValue(envPath, "MISSING", "MULTIGRAVITY_ANTIGRAVITY_DATA_DIR"); got != "/legacy" {
		t.Fatalf("fallback key: got %q", got)
	}
	if os.Getenv("MGY_ANTIGRAVITY_DATA_DIR") != "" {
		t.Fatalf("ReadEnvFileValue must not mutate the process environment")
	}
	if fi, _ := os.Stat(envPath); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o644 {
		t.Fatalf("ReadEnvFileValue must not chmod the file, got %v", fi.Mode().Perm())
	}

	link := filepath.Join(dir, "link.env")
	if err := os.Symlink(envPath, link); err == nil {
		if got := ReadEnvFileValue(link, "MGY_ANTIGRAVITY_DATA_DIR"); got != "" {
			t.Fatalf("symlinked .env must be ignored, got %q", got)
		}
	}
	if got := ReadEnvFileValue(filepath.Join(dir, "nope"), "X"); got != "" {
		t.Fatalf("missing file: got %q", got)
	}
}

func TestListProfilesFiltersInvalidNames(t *testing.T) {
	home := testutil.TempHome(t)
	t.Setenv("PARAGRAVITY_PROFILES_DIR", "")
	for _, p := range []string{
		filepath.Join(home, ".antigravity-profiles", "zwe"),
		filepath.Join(home, ".antigravity-profiles", "a.b"),
		filepath.Join(home, ".antigravity-profiles", ".cache"),
		filepath.Join(home, ".antigravity-profiles", "bad name"),
		filepath.Join(home, ".multigravity", "profiles", "work"),
	} {
		if err := os.MkdirAll(p, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, ".antigravity-profiles", "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if got, want := ListParaGravityProfiles(), []string{"a.b", "zwe"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ListParaGravityProfiles = %v, want %v", got, want)
	}
	if got, want := ListGatewayProfiles(), []string{"work"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ListGatewayProfiles = %v, want %v", got, want)
	}

	custom := t.TempDir()
	if err := os.MkdirAll(filepath.Join(custom, "lab"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PARAGRAVITY_PROFILES_DIR", custom)
	if got, want := ListParaGravityProfiles(), []string{"lab"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("custom root: got %v, want %v", got, want)
	}
	if got := ResolveParaGravityAntigravityDataDir("lab"); got != filepath.Join(custom, "lab", "home", ".gemini", "antigravity") {
		t.Fatalf("ResolveParaGravityAntigravityDataDir = %q", got)
	}
}
