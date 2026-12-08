package cockpit

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestLookupLanguageServerAntigravityCLIDaemon(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")

	lsLookupMu.Lock()
	cachedLSPort = 0
	cachedLSCSRF = ""
	cachedLSUntil = cachedLSUntil.AddDate(-1, 0, 0)
	lastLSFailScan = lastLSFailScan.AddDate(-1, 0, 0)
	lsLookupMu.Unlock()

	cliDaemonDir := filepath.Join(tmpHome, ".gemini", "antigravity-cli", "daemon")
	if err := os.MkdirAll(cliDaemonDir, 0700); err != nil {
		t.Fatalf("mkdir cli daemon dir: %v", err)
	}
	payload := fmt.Sprintf(`{"httpsPort": %d, "csrfToken": "cli-csrf-123"}`, port)
	if err := os.WriteFile(filepath.Join(cliDaemonDir, "ls_cli.json"), []byte(payload), 0600); err != nil {
		t.Fatalf("write cli discovery json: %v", err)
	}

	gotPort, gotCSRF, err := lookupLanguageServer()
	if err != nil {
		t.Fatalf("lookupLanguageServer() error = %v", err)
	}
	if gotPort != port || gotCSRF != "cli-csrf-123" {
		t.Fatalf("lookupLanguageServer() = (%d, %q), want (%d, %q)", gotPort, gotCSRF, port, "cli-csrf-123")
	}
}

func TestLookupLanguageServerDaemonExcludesPattern(t *testing.T) {
	lnExcluded, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen excluded: %v", err)
	}
	defer lnExcluded.Close()
	excludedPort := lnExcluded.Addr().(*net.TCPAddr).Port

	lnAllowed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen allowed: %v", err)
	}
	defer lnAllowed.Close()
	allowedPort := lnAllowed.Addr().(*net.TCPAddr).Port

	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_PREFER_TARGET", "")

	lsLookupMu.Lock()
	cachedLSPort = 0
	cachedLSCSRF = ""
	cachedLSUntil = cachedLSUntil.AddDate(-1, 0, 0)
	lastLSFailScan = lastLSFailScan.AddDate(-1, 0, 0)
	lsLookupMu.Unlock()

	daemonDir := filepath.Join(tmpHome, ".gemini", "antigravity", "daemon")
	if err := os.MkdirAll(daemonDir, 0700); err != nil {
		t.Fatalf("mkdir daemon dir: %v", err)
	}

	// File 1 (older) has no PID (unknown cmdline, not excluded).
	allowedPayload := fmt.Sprintf(`{"httpsPort": %d, "csrfToken": "allowed-tok"}`, allowedPort)
	allowedPath := filepath.Join(daemonDir, "hub_allowed.json")
	if err := os.WriteFile(allowedPath, []byte(allowedPayload), 0600); err != nil {
		t.Fatalf("write allowed json: %v", err)
	}

	// File 2 (newer) points to our own running test binary PID ("cockpit.test"), excluded via env.
	excludedPayload := fmt.Sprintf(`{"pid": %d, "httpsPort": %d, "csrfToken": "excluded-tok"}`, os.Getpid(), excludedPort)
	excludedPath := filepath.Join(daemonDir, "hub_excluded.json")
	if err := os.WriteFile(excludedPath, []byte(excludedPayload), 0600); err != nil {
		t.Fatalf("write excluded json: %v", err)
	}

	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "cockpit.test")

	gotPort, gotCSRF, err := lookupLanguageServer()
	if err != nil {
		t.Fatalf("lookupLanguageServer() error = %v", err)
	}
	if gotPort != allowedPort || gotCSRF != "allowed-tok" {
		t.Fatalf("lookupLanguageServer() = (%d, %q), want allowed (%d, %q)", gotPort, gotCSRF, allowedPort, "allowed-tok")
	}
}

func TestArchiveConversationTokensCLIFallback(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)

	// Reset cached token ledger so it writes under tmpHome.
	historyMu.Lock()
	cachedLedger = nil
	cachedLedgerPath = ""
	historyMu.Unlock()
	t.Cleanup(func() {
		historyMu.Lock()
		cachedLedger = nil
		cachedLedgerPath = ""
		historyMu.Unlock()
	})

	cid := "cli-archive-session-001"
	logsDir := filepath.Join(tmpHome, ".gemini", "antigravity-cli", "brain", cid, ".system_generated", "logs")
	if err := os.MkdirAll(logsDir, 0700); err != nil {
		t.Fatalf("mkdir logs dir: %v", err)
	}
	line := `{"type":"PLANNER_RESPONSE","step_index":1,"created_at":"2026-11-26T06:00:00Z","model":"gemini-4-neon-high","input_tokens":100,"output_tokens":50}` + "\n"
	if err := os.WriteFile(filepath.Join(logsDir, "transcript.jsonl"), []byte(line), 0600); err != nil {
		t.Fatalf("write transcript: %v", err)
	}

	ArchiveConversationTokens(cid)

	historyMu.RLock()
	defer historyMu.RUnlock()
	if cachedLedger == nil {
		t.Fatalf("expected token ledger to be populated for CLI conversation")
	}
	sess, ok := cachedLedger.Sessions["cli:"+cid]
	if !ok {
		t.Fatalf("expected archived session key %q in ledger, got keys: %v", "cli:"+cid, cachedLedger.Sessions)
	}
	if sess.Source != "cli" {
		t.Errorf("archived session source = %q, want %q", sess.Source, "cli")
	}
}
