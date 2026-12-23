package cockpit

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAutoSwitchJSON_CandidatesNeverSerializedAsNull(t *testing.T) {
	t.Setenv("MGY_DATA_DIR", t.TempDir())
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	t.Setenv("MGY_ACCOUNT_BACKEND", "")
	ResetAutoSwitchForTest()
	t.Cleanup(ResetAutoSwitchForTest)

	// 1. Default GET response must serialize `"candidates":[]` rather than `"candidates":null`
	// so strict mobile JSON decoders (Swift Codable) never fail on empty candidate lists.
	getRaw, err := json.Marshal(GetAutoSwitchResponse())
	if err != nil {
		t.Fatalf("marshal GetAutoSwitchResponse: %v", err)
	}
	if strings.Contains(string(getRaw), `"candidates":null`) {
		t.Fatalf("GetAutoSwitchResponse emitted null candidates: %s", string(getRaw))
	}
	if !strings.Contains(string(getRaw), `"candidates":[]`) {
		t.Fatalf("GetAutoSwitchResponse missing empty array candidates: %s", string(getRaw))
	}

	// 2. POST update enabling auto-switch must also emit `"candidates":[]`.
	enabled := true
	updated, err := UpdateAutoSwitchConfig(AutoSwitchConfigPatch{Enabled: &enabled})
	if err != nil {
		t.Fatalf("UpdateAutoSwitchConfig: %v", err)
	}
	postRaw, err := json.Marshal(updated)
	if err != nil {
		t.Fatalf("marshal UpdateAutoSwitchConfig: %v", err)
	}
	if strings.Contains(string(postRaw), `"candidates":null`) {
		t.Fatalf("UpdateAutoSwitchConfig emitted null candidates: %s", string(postRaw))
	}
	if !strings.Contains(string(postRaw), `"candidates":[]`) || !strings.Contains(string(postRaw), `"enabled":true`) {
		t.Fatalf("UpdateAutoSwitchConfig unexpected JSON: %s", string(postRaw))
	}
}

func TestExtractDesktopRelaunchPathHelpers(t *testing.T) {
	winJSON := `[
		{"ProcessId": 100, "Name": "cockpit-tools.exe", "ExecutablePath": "C:\\Users\\u\\AppData\\Local\\Cockpit Tools\\cockpit-tools.exe", "CommandLine": "cockpit-tools.exe"},
		{"ProcessId": 200, "Name": "Antigravity IDE.exe", "ExecutablePath": "C:\\Users\\u\\AppData\\Local\\Programs\\Antigravity IDE\\Antigravity IDE.exe", "CommandLine": "\"Antigravity IDE.exe\""}
	]`
	if got := extractWindowsDesktopExePath(winJSON, 999, ""); got != `C:\Users\u\AppData\Local\Programs\Antigravity IDE\Antigravity IDE.exe` {
		t.Fatalf("extractWindowsDesktopExePath = %q", got)
	}

	psOut := "123 /Applications/Antigravity IDE.app/Contents/MacOS/Electron --flag\n456 /usr/bin/tail -f /Applications/Antigravity.app/Contents/foo\n"
	if got := extractDarwinDesktopBundlePath(psOut, 999, ""); got != "/Applications/Antigravity IDE.app" {
		t.Fatalf("extractDarwinDesktopBundlePath = %q", got)
	}

	clearSwitchRelaunchAppPath()
	defer clearSwitchRelaunchAppPath()
	recordSwitchRelaunchAppPath(`C:\Users\u\AppData\Local\Programs\Antigravity IDE\Antigravity IDE.exe`)
	recordSwitchRelaunchAppPath(`C:\Users\u\AppData\Local\Programs\antigravity\Antigravity.exe`)
	if got := getSwitchRelaunchAppPath(); got != `C:\Users\u\AppData\Local\Programs\Antigravity IDE\Antigravity IDE.exe` {
		t.Fatalf("expected first recorded relaunch path to stick, got %q", got)
	}
}
