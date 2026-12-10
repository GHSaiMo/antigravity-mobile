package inspector

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestInspectorSkipsDeadDaemonPIDsDuringRestart(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	t.Setenv("MGY_PROFILE", "")

	daemonDir := filepath.Join(tmpHome, ".gemini", "antigravity", "daemon")
	if err := os.MkdirAll(daemonDir, 0o700); err != nil {
		t.Fatalf("mkdir daemon dir: %v", err)
	}

	// Simulate 15 stale hub_*.json files left behind after repeated Antigravity restarts/switches.
	// Use high synthetic PIDs that do not exist on the host OS.
	for idx := 0; idx < 15; idx++ {
		stalePID := 900000 + idx
		stalePort := 41000 + idx
		payload := fmt.Sprintf(`{"pid": %d, "httpsPort": %d, "csrfToken": "stale-tok-%d"}`, stalePID, stalePort, idx)
		p := filepath.Join(daemonDir, fmt.Sprintf("hub_%d.json", stalePort))
		if err := os.WriteFile(p, []byte(payload), 0o600); err != nil {
			t.Fatalf("write stale daemon file: %v", err)
		}
	}

	ins := NewInspector(5 * time.Second)
	ins.findCandidatesFn = func(context.Context) processScanResult {
		return processScanResult{}
	}
	var verifyCalls atomic.Int32
	ins.verifyPortFn = func(port int, csrf string) bool {
		verifyCalls.Add(1)
		return false
	}

	_ = ins.Scan()

	if got := verifyCalls.Load(); got != 0 {
		t.Fatalf("expected 0 verifyPort calls for confirmed-dead daemon PIDs, got %d (blocks Windows reconnect up to %ds!)", got, got*2)
	}
}

func TestDiscoverDaemonCandidatesKeepsLiveAndPIDLessSkipsDead(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	t.Setenv("MGY_PROFILE", "")
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")

	daemonDir := filepath.Join(tmpHome, ".gemini", "antigravity", "daemon")
	if err := os.MkdirAll(daemonDir, 0o700); err != nil {
		t.Fatalf("mkdir daemon dir: %v", err)
	}

	// 1. Stale dead PID file -> must be skipped.
	if err := os.WriteFile(filepath.Join(daemonDir, "hub_dead.json"), []byte(`{"pid": 999991, "httpsPort": 42001, "csrfToken": "dead-tok"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	// 2. Legacy file with pid == 0 -> must be preserved.
	if err := os.WriteFile(filepath.Join(daemonDir, "ls_legacy.json"), []byte(`{"httpsPort": 42002, "csrfToken": "legacy-tok"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	// 3. Live PID (self) -> must be preserved.
	livePayload := fmt.Sprintf(`{"pid": %d, "httpsPort": 42003, "csrfToken": "live-tok"}`, os.Getpid())
	if err := os.WriteFile(filepath.Join(daemonDir, "hub_live.json"), []byte(livePayload), 0o600); err != nil {
		t.Fatal(err)
	}

	cands := DiscoverDaemonCandidates()
	if len(cands) != 2 {
		t.Fatalf("expected 2 candidates (live + legacy pid=0), got %d: %+v", len(cands), cands)
	}
	seenPorts := map[int]bool{}
	for _, c := range cands {
		seenPorts[c.HTTPSPort] = true
	}
	if seenPorts[42001] {
		t.Fatalf("dead-PID candidate 42001 should have been filtered out")
	}
	if !seenPorts[42002] || !seenPorts[42003] {
		t.Fatalf("expected ports 42002 and 42003 to be preserved, got %v", seenPorts)
	}
}

