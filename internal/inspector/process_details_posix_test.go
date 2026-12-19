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
