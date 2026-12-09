package inspector

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestProbeDaemonDirReportsOnlyLiveOwnerWithoutCSRF(t *testing.T) {
	agDir := t.TempDir()
	daemonDir := filepath.Join(agDir, "daemon")
	if err := os.MkdirAll(daemonDir, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string, mod time.Time) {
		p := filepath.Join(daemonDir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, mod, mod); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	write("ls_dead.json", `{"pid":111,"httpsPort":50001,"lsVersion":"2.38.0","csrfToken":"secret-a"}`, now)
	write("ls_live.json", `{"pid":222,"httpsPort":50002,"lsVersion":"2.39.0","csrfToken":"secret-b"}`, now.Add(-time.Minute))
	write("ls_garbage.json", `not json`, now)
	write("ls_noport.json", `{"pid":333}`, now)

	orig := probeDaemonCmdlines
	t.Cleanup(func() { probeDaemonCmdlines = orig })
	probeDaemonCmdlines = func(pids []int) map[int]string {
		return map[int]string{222: "/Applications/Antigravity.app/.../language_server"}
	}

	st := ProbeDaemonDir(agDir)
	if !st.Running || st.PID != 222 || st.HTTPSPort != 50002 || st.LSVersion != "2.39.0" {
		t.Fatalf("unexpected status: %+v", st)
	}

	probeDaemonCmdlines = func(pids []int) map[int]string { return map[int]string{} }
	if st := ProbeDaemonDir(agDir); st.Running {
		t.Fatalf("expected not running when no owner is alive, got %+v", st)
	}
	if st := ProbeDaemonDir(filepath.Join(agDir, "missing")); st.Running {
		t.Fatalf("missing dir must report not running")
	}
	if st := ProbeDaemonDir(""); st.Running {
		t.Fatalf("empty dir must report not running")
	}
}

func TestProbeDaemonDirIgnoresStrictPinningEnv(t *testing.T) {
	// Inventory probes must look at exactly the requested directory regardless of the
	// invocation's own pinning, so one profile's gateway can list its siblings safely.
	agDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(agDir, "daemon"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agDir, "daemon", "hub_x.json"), []byte(`{"pid":444,"httpsPort":50004}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MGY_PROFILE", "other")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", t.TempDir())

	orig := probeDaemonCmdlines
	t.Cleanup(func() { probeDaemonCmdlines = orig })
	probeDaemonCmdlines = func(pids []int) map[int]string { return map[int]string{444: "ls"} }

	if st := ProbeDaemonDir(agDir); !st.Running || st.PID != 444 {
		t.Fatalf("unexpected status under strict pinning env: %+v", st)
	}
}
