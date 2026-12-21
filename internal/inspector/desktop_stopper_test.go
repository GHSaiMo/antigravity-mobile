package inspector

import (
	"reflect"
	"testing"
)

func TestParseDarwinStopTargets_StandardAndStrictAndExclusions(t *testing.T) {
	ps := `
  101 /Applications/Antigravity.app/Contents/MacOS/Electron
  102 /Applications/Antigravity.app/Contents/Frameworks/Antigravity Helper (Renderer).app/Contents/MacOS/Antigravity Helper --type=renderer
  103 /Applications/Antigravity.app/Contents/Resources/app/extensions/antigravity/bin/language_server_macos_arm --csrf_token=abc --extension_server_port=1234
  104 /usr/bin/tail -f /Applications/Antigravity.app/Contents/MacOS/Electron
  105 /Users/alice/Projects/antigravity-mobile/mgy
  106 /Users/alice/Applications/WorkProfile.app/Contents/MacOS/Electron
  107 /Users/alice/Applications/WorkProfile.app/Contents/Resources/bin/language_server_macos_arm --csrf_token=def --extension_server_port=5678
`

	got := parseDarwinStopTargets(ps, 105, "", "", 103)
	if !reflect.DeepEqual(got.MainDesktopPIDs, []int{101}) {
		t.Fatalf("MainDesktopPIDs = %v, want [101]", got.MainDesktopPIDs)
	}
	if !reflect.DeepEqual(got.StandardAppNames, []string{"Antigravity"}) {
		t.Fatalf("StandardAppNames = %v, want [Antigravity]", got.StandardAppNames)
	}
	if !got.ConnectedMatched {
		t.Fatalf("expected ConnectedMatched=true for PID 103")
	}
	for _, pid := range got.AllTrackedPIDs {
		if pid == 104 || pid == 105 || pid == 106 {
			t.Fatalf("unexpected excluded/unrelated PID %d in AllTrackedPIDs: %v", pid, got.AllTrackedPIDs)
		}
	}

	// Strict profile isolation: ONLY touch WorkProfile.app + connected PID 107, NEVER primary Antigravity.app!
	strict := parseDarwinStopTargets(ps, 105, "", "/Users/alice/Applications/WorkProfile.app", 107)
	if !reflect.DeepEqual(strict.MainDesktopPIDs, []int{106}) {
		t.Fatalf("strict MainDesktopPIDs = %v, want [106]", strict.MainDesktopPIDs)
	}
	if len(strict.StandardAppNames) != 0 {
		t.Fatalf("strict StandardAppNames = %v, want empty (must never osascript generic Antigravity)", strict.StandardAppNames)
	}
	if !reflect.DeepEqual(strict.AllTrackedPIDs, []int{106, 107}) {
		t.Fatalf("strict AllTrackedPIDs = %v, want [106 107]", strict.AllTrackedPIDs)
	}
}

func TestParseLinuxStopTargets_SafeNoSelfOrMgyMatch(t *testing.T) {
	ps := `
  201 /opt/Antigravity/antigravity
  202 /opt/Antigravity/antigravity --type=renderer
  203 /opt/Antigravity/resources/app/extensions/antigravity/bin/language_server_linux_x64 --csrf_token=xyz --extension_server_port=4321
  204 /home/alice/antigravity-mobile/mgy -port 8080
  205 /bin/bash -c cd /home/alice/antigravity-mobile && tail -f log.txt
  206 /home/alice/.local/bin/agy --csrf_token=cli123 remote-control serve
`
	got := parseLinuxStopTargets(ps, 204, "", "", 203)
	if !reflect.DeepEqual(got.MainDesktopPIDs, []int{201}) {
		t.Fatalf("Linux MainDesktopPIDs = %v, want [201]", got.MainDesktopPIDs)
	}
	if !reflect.DeepEqual(got.DesktopPIDs, []int{201, 202}) {
		t.Fatalf("Linux DesktopPIDs = %v, want [201 202]", got.DesktopPIDs)
	}
	for _, pid := range got.AllTrackedPIDs {
		if pid == 204 || pid == 205 || pid == 206 {
			t.Fatalf("unexpected non-target PID %d in Linux AllTrackedPIDs: %v", pid, got.AllTrackedPIDs)
		}
	}

	// Strict target match must isolate to configured binary only.
	strict := parseLinuxStopTargets(ps, 204, "", "/opt/WorkAntigravity/antigravity", 203)
	if len(strict.MainDesktopPIDs) != 0 {
		t.Fatalf("strict MainDesktopPIDs = %v, want empty when only primary /opt/Antigravity is running", strict.MainDesktopPIDs)
	}
}

func TestParseWindowsStopTargets_StandardStrictAndIgnored(t *testing.T) {
	cimJSON := `[
		{"ProcessId":301,"Name":"Antigravity.exe","ExecutablePath":"C:\\Users\\alice\\AppData\\Local\\Programs\\antigravity\\Antigravity.exe","CommandLine":"\"C:\\Users\\alice\\AppData\\Local\\Programs\\antigravity\\Antigravity.exe\""},
		{"ProcessId":302,"Name":"Antigravity.exe","ExecutablePath":"C:\\Users\\alice\\AppData\\Local\\Programs\\antigravity\\Antigravity.exe","CommandLine":"\"C:\\Users\\alice\\AppData\\Local\\Programs\\antigravity\\Antigravity.exe\" --type=renderer"},
		{"ProcessId":303,"Name":"language_server_windows_x64.exe","ExecutablePath":"C:\\Users\\alice\\AppData\\Local\\Programs\\antigravity\\resources\\language_server_windows_x64.exe","CommandLine":"language_server_windows_x64.exe --csrf_token=tok --extension_server_port=9999"},
		{"ProcessId":304,"Name":"mgy.exe","ExecutablePath":"C:\\Tools\\mgy.exe","CommandLine":"mgy.exe"},
		{"ProcessId":305,"Name":"Multigravity.exe","ExecutablePath":"C:\\Tools\\Multigravity.exe","CommandLine":"Multigravity.exe"},
		{"ProcessId":306,"Name":"Antigravity.exe","ExecutablePath":"D:\\WorkProfile\\Antigravity.exe","CommandLine":"\"D:\\WorkProfile\\Antigravity.exe\""}
	]`

	got := parseWindowsStopTargets(cimJSON, 304, "", "", 303)
	if !reflect.DeepEqual(got.MainDesktopPIDs, []int{301, 306}) {
		t.Fatalf("Windows MainDesktopPIDs = %v, want [301 306]", got.MainDesktopPIDs)
	}
	for _, pid := range got.AllTrackedPIDs {
		if pid == 304 || pid == 305 {
			t.Fatalf("Windows ignored PID %d leaked into AllTrackedPIDs: %v", pid, got.AllTrackedPIDs)
		}
	}

	// Strict mode isolates strictly to D:\WorkProfile\Antigravity.exe.
	strict := parseWindowsStopTargets(cimJSON, 304, "", `D:\WorkProfile\Antigravity.exe`, 0)
	if !reflect.DeepEqual(strict.MainDesktopPIDs, []int{306}) {
		t.Fatalf("Windows strict MainDesktopPIDs = %v, want [306]", strict.MainDesktopPIDs)
	}
	if !reflect.DeepEqual(strict.AllTrackedPIDs, []int{306}) {
		t.Fatalf("Windows strict AllTrackedPIDs = %v, want [306]", strict.AllTrackedPIDs)
	}

	// CSV fallback must fail closed in strict mode.
	csvStrict := parseWindowsStopTasklistCSV("\"Antigravity.exe\",\"301\",\"Console\",\"1\",\"100,000 K\"\n", 304, "", `D:\WorkProfile\Antigravity.exe`)
	if len(csvStrict.AllTrackedPIDs) != 0 {
		t.Fatalf("expected CSV fallback in strict mode to fail closed, got %v", csvStrict.AllTrackedPIDs)
	}
}
