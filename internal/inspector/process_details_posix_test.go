//go:build !windows

package inspector

import (
	"strings"
	"testing"
)

func TestParsePSPidCommandLines(t *testing.T) {
	sample := []byte("  14232 /Applications/Antigravity.app/Contents/Resources/bin/language_server --host_bridge_url=http://127.0.0.1:58001\n" +
		"  15000 /Users/alice/.gemini/bin/agy --hub --hub-port=51002\n" +
		"  badpid /bin/echo ignored\n" +
		"  \n")
	got := parsePSPidCommandLines(sample)
	if len(got) != 2 {
		t.Fatalf("parsePSPidCommandLines len = %d, want 2 (%+v)", len(got), got)
	}
	if !strings.Contains(got[14232], "language_server") {
		t.Errorf("got[14232] = %q", got[14232])
	}
	if !strings.Contains(got[15000], "agy --hub") {
		t.Errorf("got[15000] = %q", got[15000])
	}
}

func TestIsAntigravityDesktopProcessLine(t *testing.T) {
	cases := []struct {
		line string
		want bool
	}{
		{"1001 /usr/bin/antigravity --no-sandbox", true},
		{"1002 /usr/bin/antigravity-app --no-sandbox", true},
		{"1003 /opt/Antigravity/antigravity-app --ozone-platform=wayland", true},
		{"1004 /usr/local/bin/antigravity-ide", true},
		{"1005 /Applications/Antigravity.app/Contents/MacOS/Antigravity", true},
		{"1006 /usr/bin/python3 helper.py /usr/bin/antigravity-app", false},
		{"1007 grep antigravity-app", false},
		{"1008 /usr/local/bin/antigravity-cli remote-control serve", false},
		{"1009 /usr/local/bin/mgy", false},
	}
	for _, tc := range cases {
		if got := isAntigravityDesktopProcessLine(tc.line); got != tc.want {
			t.Errorf("isAntigravityDesktopProcessLine(%q) = %v, want %v", tc.line, got, tc.want)
		}
	}
}

func TestParsePOSIXProcessCandidates_AgyHubVsCLI(t *testing.T) {
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")
	t.Setenv("MGY_PREFER_TARGET", "")

	psOut := []byte(strings.Join([]string{
		"  PID COMMAND",
		" 2001 /Applications/Antigravity.app/Contents/MacOS/Antigravity",
		" 2002 /Users/alice/.gemini/bin/agy --hub --csrf_token=11111111-1111-4111-8111-111111111111 --app_data_dir=antigravity",
		" 2003 /opt/homebrew/bin/proxychains4 -q /Users/alice/.gemini/bin/agy --hub --csrf_token=22222222-2222-4222-8222-222222222222",
		" 2004 /usr/local/bin/agy --csrf_token=33333333-3333-4333-8333-333333333333 remote-control serve",
		" 2005 /usr/local/bin/agy --csrf_token=44444444-4444-4444-8444-444444444444",
		" 2006 /usr/local/bin/agy server run",
		" 2007 /Applications/Antigravity.app/Contents/Resources/bin/language_server --csrf_token=55555555-5555-4555-8555-555555555555",
	}, "\n"))

	res := parsePOSIXProcessCandidates(psOut)
	if res.Err != nil {
		t.Fatalf("parsePOSIXProcessCandidates err = %v", res.Err)
	}
	if !res.AppRunning {
		t.Fatalf("expected AppRunning=true")
	}

	byPID := make(map[int]processCandidate, len(res.Candidates))
	for _, c := range res.Candidates {
		byPID[c.PID] = c
	}

	wantIsCLI := map[int]bool{
		2002: false, // agy --hub -> IDE
		2003: false, // proxychains4 agy --hub -> IDE
		2004: true,  // agy remote-control serve -> CLI
		2005: true,  // agy --csrf_token -> CLI
		2006: true,  // agy server run -> CLI
		2007: false, // language_server -> Desktop
	}
	for pid, want := range wantIsCLI {
		cand, ok := byPID[pid]
		if !ok {
			t.Fatalf("missing candidate PID %d in %+v", pid, res.Candidates)
		}
		if cand.IsCLI != want {
			t.Errorf("PID %d IsCLI = %v, want %v", pid, cand.IsCLI, want)
		}
	}
}
