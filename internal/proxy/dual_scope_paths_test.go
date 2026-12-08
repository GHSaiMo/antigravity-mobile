package proxy

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
)

func TestDualScopeProxy_DataDirIsolationInSameProcess(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	t.Setenv("MGY_PREFER_TARGET", "")

	desktopDir := filepath.Join(tmpHome, ".gemini", "antigravity")
	cliDir := filepath.Join(tmpHome, ".gemini", "antigravity-cli")
	for _, d := range []string{
		filepath.Join(desktopDir, "conversations"),
		filepath.Join(desktopDir, "annotations"),
		filepath.Join(cliDir, "conversations"),
		filepath.Join(cliDir, "annotations"),
	} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	desktopDB := filepath.Join(desktopDir, "conversation_summaries.db")
	cliDB := filepath.Join(cliDir, "conversation_summaries.db")
	if err := os.WriteFile(desktopDB, []byte("desktop-db"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cliDB, []byte("cli-db"), 0o600); err != nil {
		t.Fatal(err)
	}

	desktopState := filepath.Join(desktopDir, "antigravity_state.pbtxt")
	cliState := filepath.Join(cliDir, "antigravity_state.pbtxt")
	if err := os.WriteFile(desktopState, []byte(`last_selected_agent_model: "MODEL_PLACEHOLDER_M26"`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cliState, []byte(`last_selected_agent_model: "MODEL_PLACEHOLDER_M37"`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	desktopInsp := inspector.NewScopedInspector(time.Hour, inspector.ScopeDesktopOnly)
	cliInsp := inspector.NewScopedInspector(time.Hour, inspector.ScopeCLIOnly)

	desktopProxy := NewProxy(desktopInsp)
	defer desktopProxy.Shutdown()
	cliProxy := NewProxy(cliInsp)
	defer cliProxy.Shutdown()

	if desktopProxy.TargetScope() != inspector.ScopeDesktopOnly {
		t.Fatalf("desktopProxy scope = %q, want desktop", desktopProxy.TargetScope())
	}
	if cliProxy.TargetScope() != inspector.ScopeCLIOnly {
		t.Fatalf("cliProxy scope = %q, want cli", cliProxy.TargetScope())
	}

	// Simulate both proxies discovering their upstreams in alternating order.
	desktopProxy.updateUpstream(inspector.InstanceInfo{
		PID:        1001,
		Port:       51001,
		CSRFToken:  "desk-tok",
		IsHealthy:  true,
		AppDataDir: desktopDir,
		IsCLI:      false,
	})
	cliProxy.updateUpstream(inspector.InstanceInfo{
		PID:        1002,
		Port:       51002,
		CSRFToken:  "cli-tok",
		IsHealthy:  true,
		AppDataDir: cliDir,
		IsCLI:      true,
	})

	if got := desktopProxy.resolveAntigravityHomeDir(); got != desktopDir {
		t.Fatalf("desktopProxy home dir = %q, want %q", got, desktopDir)
	}
	if got := cliProxy.resolveAntigravityHomeDir(); got != cliDir {
		t.Fatalf("cliProxy home dir = %q, want %q", got, cliDir)
	}
	if got := desktopProxy.getAntigravityDBPath(); got != desktopDB {
		t.Fatalf("desktopProxy DB = %q, want %q", got, desktopDB)
	}
	if got := cliProxy.getAntigravityDBPath(); got != cliDB {
		t.Fatalf("cliProxy DB = %q, want %q", got, cliDB)
	}
	if got := desktopProxy.resolveAntigravitySubPath("conversations"); got != filepath.Join(desktopDir, "conversations") {
		t.Fatalf("desktopProxy conversations dir = %q", got)
	}
	if got := cliProxy.resolveAntigravitySubPath("conversations"); got != filepath.Join(cliDir, "conversations") {
		t.Fatalf("cliProxy conversations dir = %q", got)
	}

	// Verify per-path selected model cache does not thrash or mix Desktop vs CLI state.
	dm, _ := readDesktopSelectedModelCachedForPath(desktopProxy.resolveAntigravitySubPath("antigravity_state.pbtxt"), time.Second)
	cm, _ := readDesktopSelectedModelCachedForPath(cliProxy.resolveAntigravitySubPath("antigravity_state.pbtxt"), time.Second)
	if dm == "" || cm == "" || dm == cm {
		t.Fatalf("expected distinct cached models for desktop (%q) and cli (%q)", dm, cm)
	}

	// Verify annotations write into each proxy's own directory.
	const deskCID = "11111111-1111-4111-8111-111111111111"
	const cliCID = "22222222-2222-4222-8222-222222222222"
	writeAnnotationTitleInDir(desktopProxy.resolveAntigravityHomeDir(), deskCID, "Desktop Chat")
	writeAnnotationTitleInDir(cliProxy.resolveAntigravityHomeDir(), cliCID, "CLI Chat")

	if _, err := os.Stat(filepath.Join(desktopDir, "annotations", deskCID+".pbtxt")); err != nil {
		t.Fatalf("expected desktop annotation file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cliDir, "annotations", cliCID+".pbtxt")); err != nil {
		t.Fatalf("expected cli annotation file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(desktopDir, "annotations", cliCID+".pbtxt")); !os.IsNotExist(err) {
		t.Fatalf("cli annotation leaked into desktop dir")
	}
}
