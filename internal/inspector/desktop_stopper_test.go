package inspector

import (
	"os"
	"path/filepath"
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

func TestWindowsKeepInMenuBarDetectionAndUserDataDirParsing(t *testing.T) {
	cases := []struct {
		cmdline string
		want    string
	}{
		{`"C:\Program Files\Antigravity\Antigravity.exe" --user-data-dir="C:\Users\alice\My Data"`, `C:\Users\alice\My Data`},
		{`"C:\Program Files\Antigravity\Antigravity.exe" --user-data-dir=D:\Work\AGY --flag`, `D:\Work\AGY`},
		{`"C:\Program Files\Antigravity\Antigravity.exe" --user-data-dir "C:\Users\alice\Space Dir" --type=renderer`, `C:\Users\alice\Space Dir`},
		{`"C:\Program Files\Antigravity\Antigravity.exe" --type=gpu-process`, ""},
	}
	for _, tc := range cases {
		if got := extractWindowsUserDataDir(tc.cmdline); got != tc.want {
			t.Errorf("extractWindowsUserDataDir(%q) = %q, want %q", tc.cmdline, got, tc.want)
		}
	}

	cimJSON := `[
		{"ProcessId":401,"Name":"Antigravity.exe","ExecutablePath":"C:\\Users\\alice\\AppData\\Local\\Programs\\antigravity\\Antigravity.exe","CommandLine":"\"C:\\Users\\alice\\AppData\\Local\\Programs\\antigravity\\Antigravity.exe\" --user-data-dir=\"D:\\Profiles\\Work Dir\""},
		{"ProcessId":402,"Name":"Antigravity.exe","ExecutablePath":"C:\\Users\\alice\\AppData\\Local\\Programs\\antigravity\\Antigravity.exe","CommandLine":"\"C:\\Users\\alice\\AppData\\Local\\Programs\\antigravity\\Antigravity.exe\" --type=renderer --user-data-dir=\"D:\\Profiles\\Work Dir\""}
	]`
	parsed := parseWindowsStopTargets(cimJSON, 999, "", "", 0)
	if !reflect.DeepEqual(parsed.UserDataDirs, []string{`D:\Profiles\Work Dir`}) {
		t.Fatalf("UserDataDirs = %v, want [`D:\\Profiles\\Work Dir`]", parsed.UserDataDirs)
	}

	// parseAppStorageRunInBackground supports both string "true" (Antigravity 2.x SettingsService) and boolean true.
	if !parseAppStorageRunInBackground([]byte(`{"runInBackground":"true","other":"x"}`)) {
		t.Fatalf("expected string true to parse as true")
	}
	if !parseAppStorageRunInBackground([]byte(`{"runInBackground": true}`)) {
		t.Fatalf("expected bool true to parse as true")
	}
	if parseAppStorageRunInBackground([]byte(`{"runInBackground":"false"}`)) {
		t.Fatalf("expected string false to parse as false")
	}
	if parseAppStorageRunInBackground([]byte(`{"other":"true"}`)) {
		t.Fatalf("expected missing key to default false on Windows")
	}
	if parseAppStorageRunInBackground([]byte(`not-json`)) {
		t.Fatalf("expected invalid JSON to return false")
	}

	// Candidate path resolution: explicit --user-data-dir takes priority over APPDATA; strict mode fails closed without explicit dir.
	tmp := t.TempDir()
	explicitDir := filepath.Join(tmp, "explicit")
	defaultAppData := filepath.Join(tmp, "Roaming")
	defaultAGYDir := filepath.Join(defaultAppData, "Antigravity")
	if err := os.MkdirAll(explicitDir, 0o755); err != nil {
		t.Fatalf("mkdir explicit: %v", err)
	}
	if err := os.MkdirAll(defaultAGYDir, 0o755); err != nil {
		t.Fatalf("mkdir default: %v", err)
	}
	// Default profile has runInBackground=true, explicit profile has runInBackground=false.
	if err := os.WriteFile(filepath.Join(defaultAGYDir, "app_storage.json"), []byte(`{"runInBackground":"true"}`), 0o600); err != nil {
		t.Fatalf("write default app_storage: %v", err)
	}
	if err := os.WriteFile(filepath.Join(explicitDir, "app_storage.json"), []byte(`{"runInBackground":"false"}`), 0o600); err != nil {
		t.Fatalf("write explicit app_storage: %v", err)
	}

	// Non-strict without explicit dir finds default profile's runInBackground=true.
	defaultPaths := windowsAppStorageCandidatePaths(nil, false, defaultAppData, "")
	if !detectWindowsKeepInMenuBar(defaultPaths) {
		t.Fatalf("expected detectWindowsKeepInMenuBar=true for default APPDATA path %v", defaultPaths)
	}

	// Explicit --user-data-dir must NOT fall back to default APPDATA (prevents cross-profile false positives).
	explicitPaths := windowsAppStorageCandidatePaths([]string{explicitDir}, false, defaultAppData, "")
	if detectWindowsKeepInMenuBar(explicitPaths) {
		t.Fatalf("expected detectWindowsKeepInMenuBar=false when explicit --user-data-dir has runInBackground=false")
	}

	// Strict mode without explicit --user-data-dir must fail closed and return nil paths.
	if strictPaths := windowsAppStorageCandidatePaths(nil, true, defaultAppData, ""); len(strictPaths) != 0 {
		t.Fatalf("expected nil paths in strict mode without explicit --user-data-dir, got %v", strictPaths)
	}
}
