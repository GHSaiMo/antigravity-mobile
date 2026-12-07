package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdateEnvVariables(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmpDir)

	initialContent := `# Multigravity Config
MULTIGRAVITY_PORT=58900
# APNS_RELAY_URL=
# CF_INVITE_CODE=
`
	envFile := filepath.Join(tmpDir, ".env")
	if err := os.WriteFile(envFile, []byte(initialContent), 0600); err != nil {
		t.Fatalf("failed to write initial env: %v", err)
	}

	updates := map[string]string{
		"APNS_RELAY_URL":    "https://push.example.com",
		"MULTIGRAVITY_PORT": "59000",
		"CF_WORKER_URL":     "https://custom.worker.dev",
	}

	path, err := UpdateEnvVariables(updates)
	if err != nil {
		t.Fatalf("UpdateEnvVariables failed: %v", err)
	}
	if path != envFile {
		t.Fatalf("expected path %q, got %q", envFile, path)
	}

	updatedBytes, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatalf("failed to read updated env: %v", err)
	}
	content := string(updatedBytes)

	// Check APNS_RELAY_URL was uncommented and updated
	if !strings.Contains(content, "APNS_RELAY_URL=https://push.example.com") {
		t.Errorf("APNS_RELAY_URL was not updated correctly:\n%s", content)
	}

	// Check MULTIGRAVITY_PORT was updated
	if !strings.Contains(content, "MULTIGRAVITY_PORT=59000") {
		t.Errorf("MULTIGRAVITY_PORT was not updated correctly:\n%s", content)
	}

	// Check CF_WORKER_URL was appended
	if !strings.Contains(content, "CF_WORKER_URL=https://custom.worker.dev") {
		t.Errorf("CF_WORKER_URL was not appended correctly:\n%s", content)
	}

	// Check runtime env was set
	if os.Getenv("APNS_RELAY_URL") != "https://push.example.com" {
		t.Errorf("runtime env APNS_RELAY_URL not set")
	}
}

func TestGetActiveEnvPath_IgnoresCWDAndHonorsExplicitEnv(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	workDir := filepath.Join(root, "work")
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(workDir, 0755); err != nil {
		t.Fatal(err)
	}
	// Create a decoy ./.env in CWD
	if err := os.WriteFile(filepath.Join(workDir, ".env"), []byte("DECOY=1\n"), 0644); err != nil {
		t.Fatal(err)
	}

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(workDir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	t.Setenv("MULTIGRAVITY_DATA_DIR", dataDir)
	t.Setenv("MULTIGRAVITY_ENV", "")

	wantDefault := filepath.Join(dataDir, ".env")
	if got := GetActiveEnvPath(); got != wantDefault {
		t.Fatalf("GetActiveEnvPath() = %q, want %q (must ignore CWD ./.env)", got, wantDefault)
	}

	explicit := filepath.Join(root, "custom.env")
	t.Setenv("MULTIGRAVITY_ENV", explicit)
	if got := GetActiveEnvPath(); got != explicit {
		t.Fatalf("GetActiveEnvPath() with MULTIGRAVITY_ENV = %q, want %q", got, explicit)
	}
}

func TestUpdateEnvVariables_RejectsLineInjection(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmpDir)
	t.Setenv("MULTIGRAVITY_ENV", "")

	badCases := []struct {
		name    string
		updates map[string]string
	}{
		{name: "LF in value", updates: map[string]string{"FOO": "bar\nEVIL=1"}},
		{name: "CR in value", updates: map[string]string{"FOO": "bar\rEVIL=1"}},
		{name: "NUL in value", updates: map[string]string{"FOO": "bar\x00baz"}},
		{name: "LF in key", updates: map[string]string{"FOO\nBAR": "1"}},
		{name: "CR in key", updates: map[string]string{"FOO\rBAR": "1"}},
		{name: "NUL in key", updates: map[string]string{"FOO\x00BAR": "1"}},
		{name: "equals in key", updates: map[string]string{"FOO=BAR": "1"}},
		{name: "empty key", updates: map[string]string{"   ": "1"}},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := UpdateEnvVariables(tc.updates); err == nil {
				t.Fatalf("expected UpdateEnvVariables(%+v) to reject injection, got nil", tc.updates)
			}
		})
	}
}
