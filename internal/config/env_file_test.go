package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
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

func TestUpdateEnvVariables_ReadErrorFailsClosedAndPreservesLongLines(t *testing.T) {
	t.Run("non_notexist_read_error_fails_closed", func(t *testing.T) {
		dirAsEnvPath := filepath.Join(t.TempDir(), "not-a-file")
		if err := os.MkdirAll(dirAsEnvPath, 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("MULTIGRAVITY_ENV", dirAsEnvPath)
		t.Setenv("MGY_AUDIT_SHOULD_NOT_SET", "")

		if _, err := UpdateEnvVariables(map[string]string{"MGY_AUDIT_SHOULD_NOT_SET": "1"}); err == nil {
			t.Fatalf("expected error when existing .env path cannot be read (directory), got nil")
		}
		if os.Getenv("MGY_AUDIT_SHOULD_NOT_SET") != "" {
			t.Fatalf("runtime env must not be updated when reading existing .env fails")
		}
	})

	t.Run("long_line_over_64kb_is_not_truncated", func(t *testing.T) {
		tmpDir := t.TempDir()
		t.Setenv("MULTIGRAVITY_DATA_DIR", tmpDir)
		t.Setenv("MULTIGRAVITY_ENV", "")

		longVal := strings.Repeat("X", 96*1024)
		initial := "LONG_BLOB=" + longVal + "\nAFTER_LONG=keep_me\nTARGET_KEY=old\n"
		envFile := filepath.Join(tmpDir, ".env")
		if err := os.WriteFile(envFile, []byte(initial), 0o600); err != nil {
			t.Fatal(err)
		}

		if _, err := UpdateEnvVariables(map[string]string{"TARGET_KEY": "new"}); err != nil {
			t.Fatalf("UpdateEnvVariables failed: %v", err)
		}
		gotBytes, err := os.ReadFile(envFile)
		if err != nil {
			t.Fatal(err)
		}
		got := string(gotBytes)
		if !strings.Contains(got, "LONG_BLOB="+longVal+"\n") {
			t.Fatalf("96KB LONG_BLOB line was truncated or lost (total len=%d)", len(got))
		}
		if !strings.Contains(got, "AFTER_LONG=keep_me\n") {
			t.Fatalf("lines after >64KB line were dropped")
		}
		if !strings.Contains(got, "TARGET_KEY=new\n") {
			t.Fatalf("TARGET_KEY was not updated")
		}
	})
}

func TestReadAndRemoveEnvVariables(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmpDir)
	t.Setenv("MULTIGRAVITY_ENV", "")
	t.Setenv("COCKPIT_REPORT_TOKEN", "tok-123")
	t.Setenv("COCKPIT_REPORT_PORT", "18081")
	t.Setenv("KEEP_KEY", "stay")

	envFile := filepath.Join(tmpDir, ".env")

	// Missing .env returns empty map and does not create file.
	gotPath, vals, err := ReadActiveEnvValues()
	if err != nil {
		t.Fatalf("ReadActiveEnvValues on missing file failed: %v", err)
	}
	if gotPath != envFile || len(vals) != 0 {
		t.Fatalf("unexpected missing file result: path=%q vals=%+v", gotPath, vals)
	}
	if _, removed, err := RemoveEnvVariables([]string{"COCKPIT_REPORT_TOKEN"}); err != nil || len(removed) != 0 {
		t.Fatalf("RemoveEnvVariables on missing file: removed=%v err=%v", removed, err)
	}
	if _, statErr := os.Stat(envFile); !os.IsNotExist(statErr) {
		t.Fatalf("RemoveEnvVariables must not create missing .env file")
	}

	initial := "# header comment\nKEEP_KEY=stay\nCOCKPIT_REPORT_TOKEN=\"tok-123\"\n# COCKPIT_REPORT_PORT=9999\nCOCKPIT_REPORT_PORT=18081\n"
	if err := os.WriteFile(envFile, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}

	_, vals, err = ReadActiveEnvValues()
	if err != nil {
		t.Fatalf("ReadActiveEnvValues failed: %v", err)
	}
	if vals["COCKPIT_REPORT_TOKEN"] != "tok-123" || vals["COCKPIT_REPORT_PORT"] != "18081" || vals["KEEP_KEY"] != "stay" {
		t.Fatalf("unexpected parsed .env values: %+v", vals)
	}

	_, removed, err := RemoveEnvVariables([]string{"COCKPIT_REPORT_TOKEN", "COCKPIT_REPORT_PORT", "NON_EXISTENT"})
	if err != nil {
		t.Fatalf("RemoveEnvVariables failed: %v", err)
	}
	if len(removed) != 2 {
		t.Fatalf("expected 2 removed keys, got %v", removed)
	}

	afterBytes, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatal(err)
	}
	after := string(afterBytes)
	if !strings.Contains(after, "# header comment\n") || !strings.Contains(after, "KEEP_KEY=stay\n") || !strings.Contains(after, "# COCKPIT_REPORT_PORT=9999\n") {
		t.Fatalf("comments or unrelated keys were corrupted:\n%s", after)
	}
	if strings.Contains(after, "COCKPIT_REPORT_TOKEN=") || strings.Contains(after, "\nCOCKPIT_REPORT_PORT=18081") {
		t.Fatalf("removed keys still present in .env:\n%s", after)
	}
	if os.Getenv("COCKPIT_REPORT_TOKEN") != "" || os.Getenv("COCKPIT_REPORT_PORT") != "" {
		t.Fatalf("removed keys were not unset from process env")
	}
	if os.Getenv("KEEP_KEY") != "stay" {
		t.Fatalf("unrelated env key was modified")
	}

	// Rejects malformed key
	if _, _, err := RemoveEnvVariables([]string{"BAD=KEY"}); err == nil {
		t.Fatalf("expected malformed key to be rejected")
	}
}

func TestUpdateEnvVariables_NoDuplicateActiveFromCommentsAndSortedAppend(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmpDir)
	t.Setenv("MULTIGRAVITY_ENV", "")

	initial := strings.Join([]string{
		"# COCKPIT_REPORT_PORT=9999",
		"COCKPIT_REPORT_PORT=18081",
		"# APNS_RELAY_URL=",
		"# APNS_RELAY_URL=https://legacy.example.com",
		"",
	}, "\n")
	envFile := filepath.Join(tmpDir, ".env")
	if err := os.WriteFile(envFile, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := UpdateEnvVariables(map[string]string{
		"COCKPIT_REPORT_PORT": "19090",
		"APNS_RELAY_URL":      "https://push.example.com",
		"Z_APPEND_KEY":        "z",
		"A_APPEND_KEY":        "a",
		"M_APPEND_KEY":        "m",
	}); err != nil {
		t.Fatalf("UpdateEnvVariables failed: %v", err)
	}

	raw, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatal(err)
	}
	content := string(raw)
	want := strings.Join([]string{
		"# COCKPIT_REPORT_PORT=9999",
		"COCKPIT_REPORT_PORT=19090",
		"APNS_RELAY_URL=https://push.example.com",
		"# APNS_RELAY_URL=https://legacy.example.com",
		"A_APPEND_KEY=a",
		"M_APPEND_KEY=m",
		"Z_APPEND_KEY=z",
		"",
	}, "\n")
	if content != want {
		t.Fatalf("unexpected .env content:\ngot:\n%s\nwant:\n%s", content, want)
	}
}

func TestUpdateEnvVariables_ConcurrentNoLostUpdates(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmpDir)
	t.Setenv("MULTIGRAVITY_ENV", "")

	const workers = 12
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			key := fmt.Sprintf("CONCURRENT_ENV_KEY_%02d", idx)
			val := fmt.Sprintf("val-%02d", idx)
			if _, err := UpdateEnvVariables(map[string]string{key: val}); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent UpdateEnvVariables failed: %v", err)
	}

	_, vals, err := ReadActiveEnvValues()
	if err != nil {
		t.Fatalf("ReadActiveEnvValues failed: %v", err)
	}
	for i := 0; i < workers; i++ {
		key := fmt.Sprintf("CONCURRENT_ENV_KEY_%02d", i)
		want := fmt.Sprintf("val-%02d", i)
		if vals[key] != want {
			t.Fatalf("lost concurrent update for %s: got %q, want %q", key, vals[key], want)
		}
	}
}
