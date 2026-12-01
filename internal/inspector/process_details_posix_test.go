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
