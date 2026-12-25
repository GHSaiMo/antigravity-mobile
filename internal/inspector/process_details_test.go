package inspector

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestVersionFromCommandLine(t *testing.T) {
	cases := map[string]string{
		"/Applications/Antigravity.app/Contents/Resources/bin/language_server --standalone --override_ide_name antigravity --override_ide_version 2.22.0 --override_user_agent_name antigravity": "2.22.0",
		"language_server --override_ide_version=2.30.1-beta.2 --x": "2.30.1-beta.2",
		"language_server --override_ide_version 2.22.0":            "2.22.0",
		"language_server --standalone":                             "",
		"language_server --override_ide_version":                   "",
		"":                                                         "",
	}
	for in, want := range cases {
		if got := VersionFromCommandLine(in); got != want {
			t.Errorf("VersionFromCommandLine(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLookupProcessDetailsInvalidPID(t *testing.T) {
	for _, pid := range []int{0, -1} {
		if d := LookupProcessDetails(pid); d != (ProcessDetails{}) {
			t.Errorf("pid %d => %+v", pid, d)
		}
	}
	// 不存在的进程：不报错，只是什么都拿不到
	if d := LookupProcessDetails(2147483000); d.ExecutablePath != "" || d.Version != "" {
		t.Errorf("nonexistent pid => %+v", d)
	}
}

func TestLookupProcessDetailsSelf(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("covered by the windows implementation")
	}
	self, err := os.Executable()
	if err != nil {
		t.Skip(err)
	}
	selfReal, _ := filepath.EvalSymlinks(self)
	d := LookupProcessDetails(os.Getpid())
	if d.ExecutablePath == "" {
		t.Fatal("own executable path should be resolvable")
	}
	gotReal, _ := filepath.EvalSymlinks(d.ExecutablePath)
	if gotReal != selfReal {
		t.Errorf("path = %q, want %q", gotReal, selfReal)
	}
}

func TestLookupProcessDetailsReadsVersionFromCommandLine(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("posix-only fixture")
	}
	cmd := exec.Command("sh", "-c", "sleep 20; true", "--override_ide_version", "9.9.9")
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	defer func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() }()
	time.Sleep(200 * time.Millisecond)

	d := LookupProcessDetails(cmd.Process.Pid)
	if d.Version != "9.9.9" {
		t.Errorf("version = %q, want 9.9.9 (details %+v)", d.Version, d)
	}
	if !strings.Contains(d.CommandLine, "--override_ide_version") || !strings.Contains(d.CommandLine, "9.9.9") {
		t.Errorf("CommandLine = %q, expected --override_ide_version 9.9.9", d.CommandLine)
	}
}

func TestLookupProcessCmdlinesBatchDoesNotPoisonDetailsCache(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("posix-only fixture")
	}
	cmd := exec.Command("/bin/sh", "-c", "sleep 20; true", "--override_ide_version", "8.8.8")
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	defer func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() }()
	time.Sleep(200 * time.Millisecond)

	pid := cmd.Process.Pid
	// Clear caches for this pid so batch lookup runs cold first.
	procDetailsCacheMu.Lock()
	delete(procDetailsCache, pid)
	procDetailsCacheMu.Unlock()
	procCmdlineCacheMu.Lock()
	delete(procCmdlineCache, pid)
	procCmdlineCacheMu.Unlock()

	got := lookupProcessCmdlinesBatch([]int{pid, 2147483000, 0, -1})
	if !strings.Contains(got[pid], "8.8.8") {
		t.Fatalf("lookupProcessCmdlinesBatch(%d) = %q, want cmdline containing 8.8.8", pid, got[pid])
	}
	if _, exists := got[2147483000]; exists {
		t.Errorf("expected dead/invalid PID 2147483000 to be omitted, got %q", got[2147483000])
	}

	// Subsequent LookupProcessDetails must still resolve ExecutablePath (not poisoned with empty path).
	details := LookupProcessDetails(pid)
	if details.ExecutablePath == "" {
		t.Errorf("expected ExecutablePath to remain resolvable after batch cmdline lookup, got %+v", details)
	}
	if details.Version != "8.8.8" {
		t.Errorf("Version = %q, want 8.8.8", details.Version)
	}
}

func TestAntigravityCLIDetectionHelpers(t *testing.T) {
	baseCases := []struct {
		base string
		want bool
	}{
		{"agy", true},
		{"agy.exe", true},
		{"AGY.EXE", true},
		{"antigravity-cli", true},
		{"antigravity-cli.exe", true},
		{"language_server_linux_arm64", false},
		{"Antigravity", false},
		{"", false},
	}
	for _, tc := range baseCases {
		if got := IsAntigravityCLIBase(tc.base); got != tc.want {
			t.Errorf("IsAntigravityCLIBase(%q) = %v, want %v", tc.base, got, tc.want)
		}
	}

	dirCases := []struct {
		dir  string
		want bool
	}{
		{"/home/user/.gemini/antigravity-cli", true},
		{"/home/user/.gemini/antigravity-cli/", true},
		{"/home/user/.gemini/antigravity-cli/daemon", true},
		{`C:\Users\dev\.gemini\antigravity-cli\daemon\`, true},
		{"/home/user/.gemini/antigravity", false},
		{"/home/user/.gemini/antigravity/daemon", false},
		{"", false},
	}
	for _, tc := range dirCases {
		if got := IsAntigravityCLIDataDir(tc.dir); got != tc.want {
			t.Errorf("IsAntigravityCLIDataDir(%q) = %v, want %v", tc.dir, got, tc.want)
		}
	}

	procCases := []struct {
		exe, cmd   string
		wantCLI    bool
		wantIDEHub bool
	}{
		{"/usr/local/bin/agy", "", true, false},
		{`C:\Users\dev\.local\bin\agy.exe`, "", true, false},
		{"/opt/bin/antigravity-cli", "", true, false},
		{"", "/usr/bin/proxychains4 -q /usr/local/bin/agy --csrf_token=abc remote-control serve", true, false},
		{"/opt/custom/bin/my-wrapper", "/opt/custom/bin/my-wrapper --csrf_token=abc remote-control serve", true, false},
		{"/usr/local/bin/agy", "/usr/local/bin/agy --csrf_token=abc", true, false},
		{`C:\Users\dev\.local\bin\agy.exe`, `"C:\Users\dev\.local\bin\agy.exe" --csrf_token=abc`, true, false},
		{"/usr/local/bin/agy", "/usr/local/bin/agy --hub-port=58123 --csrf_token=abc", true, false},
		{"/usr/local/bin/agy", "/usr/local/bin/agy server run", true, false},
		{"/usr/local/bin/agy", "/usr/local/bin/agy --hub remote-control serve", true, false},
		{"/Users/alice/.gemini/bin/agy", "/Users/alice/.gemini/bin/agy --hub --hub-port=58123 --app_data_dir=antigravity", false, true},
		{"", "/Users/alice/.gemini/bin/agy --hub --hub-port=58123 --app_data_dir=antigravity", false, true},
		{"", "15000 /Users/alice/.gemini/bin/agy --hub --csrf_token=abc", false, true},
		{"", "/usr/bin/proxychains4 -q /Users/alice/.gemini/bin/agy --hub --csrf_token=abc", false, true},
		{`C:\Users\alice\.gemini\bin\agy.exe`, `"C:\Users\alice\.gemini\bin\agy.exe" --hub --hub-port=58123 --app_data_dir=antigravity`, false, true},
		{`C:\Users\alice\.gemini\bin\agy.exe`, `"C:\Users\alice\.gemini\bin\agy.exe" --hub=true --csrf_token=abc`, false, true},
		{"/Applications/Antigravity.app/Contents/Resources/bin/language_server_darwin_arm64", "/Applications/Antigravity.app/Contents/Resources/bin/language_server_darwin_arm64 --host_bridge_url=http://127.0.0.1:1", false, false},
		{"/opt/Antigravity/resources/bin/language_server_linux_arm64", "/opt/Antigravity/resources/bin/language_server_linux_arm64 --csrf_token=abc", false, false},
		{"/opt/Antigravity/resources/bin/language_server_linux_arm64", "/opt/Antigravity/resources/bin/language_server_linux_arm64 --hub", false, false},
		{"", "", false, false},
	}
	for _, tc := range procCases {
		if got := IsAntigravityCLIProcess(tc.exe, tc.cmd); got != tc.wantCLI {
			t.Errorf("IsAntigravityCLIProcess(%q, %q) = %v, want %v", tc.exe, tc.cmd, got, tc.wantCLI)
		}
		if got := IsAntigravityIDEHubProcess(tc.exe, tc.cmd); got != tc.wantIDEHub {
			t.Errorf("IsAntigravityIDEHubProcess(%q, %q) = %v, want %v", tc.exe, tc.cmd, got, tc.wantIDEHub)
		}
	}
}

func TestIsPOSIXAntigravityDesktopBase(t *testing.T) {
	cases := []struct {
		base string
		want bool
	}{
		{"antigravity", true},
		{"antigravity-app", true},
		{"antigravity-ide", true},
		{"Antigravity-App", true},
		{`"antigravity-app"`, true},
		{"antigravity-cli", false},
		{"agy", false},
		{"multigravity", false},
		{"mgy", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := IsPOSIXAntigravityDesktopBase(tc.base); got != tc.want {
			t.Errorf("IsPOSIXAntigravityDesktopBase(%q) = %v, want %v", tc.base, got, tc.want)
		}
	}
}
