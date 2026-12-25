package inspector

import (
	"fmt"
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
	probeDaemonCmdlines = func(pids []int) map[int]string {
		return map[int]string{444: "/Applications/Antigravity.app/Contents/Resources/app/extensions/antigravity/bin/language_server_macos_arm --csrf_token=x"}
	}

	if st := ProbeDaemonDir(agDir); !st.Running || st.PID != 444 {
		t.Fatalf("unexpected status under strict pinning env: %+v", st)
	}
}

func TestProbeDaemonDirRejectsUnrelatedReusedPIDInvalidPortAndSymlinks(t *testing.T) {
	agDir := t.TempDir()
	daemonDir := filepath.Join(agDir, "daemon")
	if err := os.MkdirAll(daemonDir, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	write := func(name, body string, mod time.Time) {
		p := filepath.Join(daemonDir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, mod, mod); err != nil {
			t.Fatal(err)
		}
	}
	// Newer stale file whose PID was recycled by an unrelated OS process must not match.
	write("ls_reused.json", `{"pid":501,"httpsPort":50501,"lsVersion":"2.38.0"}`, now)
	// Invalid port above 65535 must be ignored.
	write("ls_badport.json", `{"pid":502,"httpsPort":70000,"lsVersion":"2.39.0"}`, now)
	// Symlinked discovery file must be ignored.
	extTarget := filepath.Join(agDir, "outside.json")
	if err := os.WriteFile(extTarget, []byte(`{"pid":503,"httpsPort":50503,"lsVersion":"2.39.0"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Symlink(extTarget, filepath.Join(daemonDir, "ls_link.json"))

	orig := probeDaemonCmdlines
	t.Cleanup(func() { probeDaemonCmdlines = orig })
	probeDaemonCmdlines = func(pids []int) map[int]string {
		return map[int]string{
			501: "/usr/bin/ssh example.com",
			502: "/Applications/Antigravity.app/.../language_server_macos_arm --csrf_token=x",
			503: "/Applications/Antigravity.app/.../language_server_macos_arm --csrf_token=y",
		}
	}

	if st := ProbeDaemonDir(agDir); st.Running {
		t.Fatalf("expected stopped when only reused unrelated PID / bad port / symlink exist, got %+v", st)
	}

	// Real Antigravity CLI (`agy`) owner should be detected even when an unrelated recycled PID has newer mtime.
	write("hub_cli.json", `{"pid":504,"httpsPort":50504,"lsVersion":"2.40.0"}`, now.Add(-time.Minute))
	probeDaemonCmdlines = func(pids []int) map[int]string {
		return map[int]string{
			501: "/bin/ls -la",
			504: "/usr/local/bin/agy --csrf_token=abc remote-control serve",
		}
	}
	st := ProbeDaemonDir(agDir)
	if !st.Running || st.PID != 504 || st.HTTPSPort != 50504 || st.LSVersion != "2.40.0" {
		t.Fatalf("expected agy daemon owner to match, got %+v", st)
	}
}

func TestProbeDaemonDirRecognizesLiveAgyHub(t *testing.T) {
	cases := []struct {
		name    string
		pid     int
		port    int
		cmdline string
	}{
		{
			name:    "posix agy --hub",
			pid:     601,
			port:    50601,
			cmdline: `/Users/alice/.gemini/bin/agy --hub --hub-port=50601 --app_data_dir=antigravity`,
		},
		{
			name:    "windows agy.exe --hub",
			pid:     602,
			port:    50602,
			cmdline: `"C:\Users\alice\.gemini\bin\agy.exe" --hub --hub-port=50602 --app_data_dir=antigravity`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			agDir := t.TempDir()
			daemonDir := filepath.Join(agDir, "daemon")
			if err := os.MkdirAll(daemonDir, 0o700); err != nil {
				t.Fatal(err)
			}
			body := fmt.Sprintf(`{"pid":%d,"httpsPort":%d,"lsVersion":"2.41.0"}`, tc.pid, tc.port)
			if err := os.WriteFile(filepath.Join(daemonDir, "hub_ide.json"), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}

			orig := probeDaemonCmdlines
			t.Cleanup(func() { probeDaemonCmdlines = orig })
			probeDaemonCmdlines = func(pids []int) map[int]string {
				return map[int]string{tc.pid: tc.cmdline}
			}

			st := ProbeDaemonDir(agDir)
			if !st.Running || st.PID != tc.pid || st.HTTPSPort != tc.port || st.LSVersion != "2.41.0" {
				t.Fatalf("ProbeDaemonDir() = %+v, want Running=true PID=%d Port=%d", st, tc.pid, tc.port)
			}
		})
	}
}
