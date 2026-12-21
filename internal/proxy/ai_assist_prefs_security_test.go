package proxy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"antigravity-mobile/internal/securefile"
)

func TestAIAssistPrefsStore_SaveEnforcesPrivateFile(t *testing.T) {
	dir := t.TempDir()
	prefsPath := filepath.Join(dir, "nested", "ai_assist_prefs.json")
	t.Setenv("MGY_AI_ASSIST_PREFS_PATH", prefsPath)
	t.Setenv("MGY_AI_ASSIST_ENGINE", "")
	t.Setenv("MGY_AI_ASSIST_API_KEY", "")

	store := &aiAssistPrefsStore{}
	if err := store.SetKeyForSlot(AIAssistEngineOpenAI, "https://api.openai.com/v1", "sk-test-secret-key-12345"); err != nil {
		t.Fatalf("SetKeyForSlot failed: %v", err)
	}

	securefile.AssertPrivateFile(t, prefsPath)

	// Re-open in a fresh store and confirm persisted secret loads intact.
	reloaded := &aiAssistPrefsStore{}
	if got := reloaded.GetKeyForSlot(AIAssistEngineOpenAI, "https://api.openai.com/v1"); got != "sk-test-secret-key-12345" {
		t.Fatalf("reloaded key = %q, want %q", got, "sk-test-secret-key-12345")
	}
}

func TestAIAssistPrefsStore_LoadTightensExistingLaxFile(t *testing.T) {
	dir := t.TempDir()
	prefsPath := filepath.Join(dir, "ai_assist_prefs.json")
	t.Setenv("MGY_AI_ASSIST_PREFS_PATH", prefsPath)
	t.Setenv("MGY_AI_ASSIST_ENGINE", "")
	t.Setenv("MGY_AI_ASSIST_API_KEY", "")

	rawJSON := `{
  "engineSchemaVersion": 2,
  "engineMode": "openai",
  "customBaseUrl": "https://api.openai.com/v1",
  "customModel": "gpt-4o-mini",
  "customApiKeys": {
    "openai|https://api.openai.com": "sk-existing-lax-secret"
  }
}
`
	if err := os.WriteFile(prefsPath, []byte(rawJSON), 0o644); err != nil {
		t.Fatalf("write lax prefs file: %v", err)
	}
	if err := securefile.VerifyPrivateFile(prefsPath); err == nil {
		t.Fatalf("expected 0644 prefs file to fail VerifyPrivateFile before load")
	}

	store := &aiAssistPrefsStore{}
	got := store.GetKeyForSlot(AIAssistEngineOpenAI, "https://api.openai.com/v1")
	if got != "sk-existing-lax-secret" {
		t.Fatalf("loaded key = %q, want %q", got, "sk-existing-lax-secret")
	}
	securefile.AssertPrivateFile(t, prefsPath)
}

func TestAIAssistPrefsStore_SaveRefusesSymlinkOverwrite(t *testing.T) {
	dir := t.TempDir()
	victimPath := filepath.Join(dir, "victim.json")
	victimContent := `{"engineSchemaVersion":2,"keep":"intact"}`
	if err := os.WriteFile(victimPath, []byte(victimContent), 0o644); err != nil {
		t.Fatalf("write victim file: %v", err)
	}

	linkPath := filepath.Join(dir, "ai_assist_prefs.json")
	if err := os.Symlink(victimPath, linkPath); err != nil {
		t.Skipf("symlink creation unavailable in test environment: %v", err)
	}

	t.Setenv("MGY_AI_ASSIST_PREFS_PATH", linkPath)
	t.Setenv("MGY_AI_ASSIST_ENGINE", "")
	t.Setenv("MGY_AI_ASSIST_API_KEY", "")

	store := &aiAssistPrefsStore{}
	err := store.SetKeyForSlot(AIAssistEngineOpenAI, "https://api.openai.com/v1", "sk-should-not-write")
	if err == nil {
		t.Fatalf("expected SetKeyForSlot to refuse overwriting symlink target")
	}
	if !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("expected symlink error, got: %v", err)
	}

	// Verify victim file content and permissions were neither overwritten nor chmod'd through the symlink.
	raw, readErr := os.ReadFile(victimPath)
	if readErr != nil {
		t.Fatalf("read victim file: %v", readErr)
	}
	if string(raw) != victimContent {
		t.Fatalf("victim file was modified through symlink: got %q", string(raw))
	}
	if verifyErr := securefile.VerifyPrivateFile(victimPath); verifyErr == nil {
		t.Fatalf("victim file permissions were unexpectedly modified through symlink")
	}
	if got := store.GetKeyForSlot(AIAssistEngineOpenAI, "https://api.openai.com/v1"); got != "" {
		t.Fatalf("expected failed SetKeyForSlot to roll back in-memory key, got %q", got)
	}
}
