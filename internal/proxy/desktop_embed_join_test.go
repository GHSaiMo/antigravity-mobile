package proxy

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestDesktopEmbeddedScriptsSyntacticallyValid(t *testing.T) {
	scripts := map[string]string{
		"desktop_power_tools.js":       desktopPowerToolsScriptRaw,
		"desktop_ai_assist.js":         desktopAIAssistScriptRaw,
		"desktop_drafts_sync.js":       desktopDraftsSyncScriptRaw,
		"desktop_scheduled_prompts.js": desktopScheduledPromptsScriptRaw,
	}
	for name, src := range scripts {
		if len(src) < 1000 {
			t.Fatalf("%s concatenated script unexpectedly short (%d bytes)", name, len(src))
		}
	}
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found in PATH")
	}
	tmpDir := t.TempDir()
	for name, src := range scripts {
		p := filepath.Join(tmpDir, name)
		if err := os.WriteFile(p, []byte(src), 0o600); err != nil {
			t.Fatalf("write temp %s: %v", name, err)
		}
		out, err := exec.Command(nodeBin, "--check", p).CombinedOutput()
		if err != nil {
			t.Fatalf("node --check failed for %s: %v\n%s", name, err, string(out))
		}
	}
}
