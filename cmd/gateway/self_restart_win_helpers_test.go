package main

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/service"
)

func TestBuildWindowsTaskRestartHelperScript(t *testing.T) {
	script := buildWindowsTaskRestartHelperScript(
		10444,
		"MultigravityGateway",
		"",
		`C:\Users\Alice Smith\.local\bin\mgy.exe`,
		[]string{"run", "-log-file", `C:\Users\Alice's PC\service.log`},
		`C:\Users\Alice Smith\.multigravity`,
		`C:\Users\Alice's PC\.multigravity\logs\service.log`,
	)
	for _, want := range []string{
		"Wait-Process -Id 10444 -Timeout 20",
		"function Write-MgyLog",
		`$mgyLog = 'C:\Users\Alice''s PC\.multigravity\logs\service.log'`,
		"FileShare]::ReadWrite",
		"New-Object -ComObject Schedule.Service",
		"$folder.GetTask('MultigravityGateway')",
		"if ([int]$task.State -ne 4) { break }",
		"$task.Stop(0)",
		"schtasks.exe /end /tn 'MultigravityGateway'",
		"$rt = $task.Run($null)",
		"if ($null -ne $rt)",
		"schtasks.exe /run /tn 'MultigravityGateway'",
		"$restarted = $true",
		"if (-not $restarted)",
		`$mgyExe = 'C:\Users\Alice Smith\.local\bin\mgy.exe'`,
		"$mgyPsi = New-Object System.Diagnostics.ProcessStartInfo",
		"$mgyPsi.UseShellExecute = $false",
		"$mgyPsi.CreateNoWindow = $true",
		`$mgyPsi.Arguments = 'run -log-file "C:\Users\Alice''s PC\service.log"'`,
		"[System.Diagnostics.Process]::Start($mgyPsi)",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("task restart helper script missing %q:\n%s", want, script)
		}
	}
	// Session 0 safety regression guard: must not use Start-Process (UseShellExecute=true).
	if strings.Contains(script, "Start-Process") {
		t.Fatalf("task restart helper script must not use Start-Process (unreliable in Session 0):\n%s", script)
	}
	if strings.Contains(script, "DeleteTask") {
		t.Fatalf("did not expect DeleteTask when onceTaskName is empty:\n%s", script)
	}

	onceScript := buildWindowsTaskRestartHelperScript(42, "O'BrienTask", "O'BrienTaskRestartOnce", "", nil, "", "")
	if !strings.Contains(onceScript, "$folder.GetTask('O''BrienTask')") {
		t.Fatalf("expected single quotes to be escaped in task name:\n%s", onceScript)
	}
	if !strings.Contains(onceScript, "$folder.DeleteTask('O''BrienTaskRestartOnce', 0)") {
		t.Fatalf("expected self-deleting one-shot cleanup in script:\n%s", onceScript)
	}
	if strings.Contains(onceScript, "New-Object System.Diagnostics.ProcessStartInfo") {
		t.Fatalf("did not expect direct-spawn fallback when fallbackTarget is empty:\n%s", onceScript)
	}
}

func TestWindowsScriptStagerAndCreateProcessLengthGuard(t *testing.T) {
	dir := t.TempDir()
	// Plant one stale and one fresh script to verify cleanupStaleWindowsRestartScripts.
	stalePath := filepath.Join(dir, "mgy-restart-stale.ps1")
	freshPath := filepath.Join(dir, "mgy-restart-fresh.ps1")
	if err := os.WriteFile(stalePath, []byte("old"), 0600); err != nil {
		t.Fatalf("write stale: %v", err)
	}
	if err := os.WriteFile(freshPath, []byte("new"), 0600); err != nil {
		t.Fatalf("write fresh: %v", err)
	}
	oldTime := time.Now().Add(-30 * time.Minute)
	_ = os.Chtimes(stalePath, oldTime, oldTime)

	longUser := `C:\Users\Alice O'Brien Very Long User Name\.multigravity\logs\service.log`
	helperScript := buildWindowsTaskRestartHelperScript(
		12344,
		"MultigravityGateway",
		"MultigravityGatewayRestartOnce",
		`C:\Users\Alice O'Brien Very Long User Name\.local\bin\mgy.exe`,
		[]string{"run", "-qr=false", "-log-file", longUser},
		`C:\Users\Alice O'Brien Very Long User Name\.multigravity`,
		longUser,
	)

	scriptPath, err := writeWindowsRestartHelperScriptFile(dir, helperScript)
	if err != nil {
		t.Fatalf("writeWindowsRestartHelperScriptFile: %v", err)
	}
	defer os.Remove(scriptPath)

	if _, err := os.Stat(stalePath); !os.IsNotExist(err) {
		t.Fatalf("expected stale restart script %s to be cleaned up", stalePath)
	}
	if _, err := os.Stat(freshPath); err != nil {
		t.Fatalf("expected fresh restart script %s to be preserved: %v", freshPath, err)
	}
	raw, err := os.ReadFile(scriptPath)
	if err != nil || string(raw) != helperScript {
		t.Fatalf("read written script mismatch: err=%v len=%d want=%d", err, len(raw), len(helperScript))
	}

	stager := buildWindowsScriptStager(scriptPath)
	for _, want := range []string{
		"[System.IO.File]::ReadAllText($mgySp,[System.Text.Encoding]::UTF8)",
		"&([scriptblock]::Create($mgyCode))",
		"Remove-Item -LiteralPath $mgySp -Force",
	} {
		if !strings.Contains(stager, want) {
			t.Fatalf("stager missing %q:\n%s", want, stager)
		}
	}

	encodedStager := service.EncodePowerShellCommand(stager)
	const psPrefix = "powershell.exe -NoProfile -NonInteractive -WindowStyle Hidden -EncodedCommand "

	wmiOuter := buildWindowsWMILaunchScript(encodedStager, "")
	wmiCmdLen := len(psPrefix) + len(service.EncodePowerShellCommand(wmiOuter))
	if wmiCmdLen >= 16000 {
		t.Fatalf("WMI outer PowerShell command line too long (%d chars, limit 32767)", wmiCmdLen)
	}

	oneShotOuter := buildWindowsOneShotTaskScript(
		"MultigravityGateway",
		"MultigravityGatewayRestartOnce",
		encodedStager,
		`C:\Windows\System32\conhost.exe`,
	)
	oneShotCmdLen := len(psPrefix) + len(service.EncodePowerShellCommand(oneShotOuter))
	if oneShotCmdLen >= 16000 {
		t.Fatalf("OneShot outer PowerShell command line too long (%d chars, limit 32767)", oneShotCmdLen)
	}
}

func TestBuildWindowsWMILaunchScriptAndParseOutput(t *testing.T) {
	encoded := service.EncodePowerShellCommand("Write-Output 'ok'")
	script := buildWindowsWMILaunchScript(encoded, "")
	for _, want := range []string{
		"$startup = ([wmiclass]'Win32_ProcessStartup').CreateInstance()",
		"$startup.ShowWindow = 0",
		"([wmiclass]'Win32_Process').Create(",
		"-EncodedCommand " + encoded,
		", $null, $startup)",
		winWMIResultPrefix,
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("WMI launch script missing %q:\n%s", want, script)
		}
	}
	// Regression guard: WMI Win32_ProcessStartup rejects CREATE_NO_WINDOW (0x08000000) with ReturnValue=21.
	if strings.Contains(script, "CreateFlags") || strings.Contains(script, "0x08000000") {
		t.Fatalf("WMI launch script must not set unsupported CreateFlags:\n%s", script)
	}

	scriptWithCWD := buildWindowsWMILaunchScript(encoded, `C:\Users\O'Connor\.multigravity`)
	if !strings.Contains(scriptWithCWD, `'C:\Users\O''Connor\.multigravity', $startup`) {
		t.Fatalf("WMI launch script missing escaped working directory:\n%s", scriptWithCWD)
	}

	cases := []struct {
		name   string
		stdout string
		wantRV int
		wantID int
		wantOK bool
	}{
		{name: "success", stdout: "MGY_WMI_RESULT:0:21964\r\n", wantRV: 0, wantID: 21964, wantOK: true},
		{name: "error code without pid", stdout: "MGY_WMI_RESULT:2:\r\n", wantRV: 2, wantID: 0, wantOK: true},
		{name: "clixml noise before marker", stdout: "#< CLIXML\r\n<Objs></Objs>\r\nMGY_WMI_RESULT:0:8842\r\n", wantRV: 0, wantID: 8842, wantOK: true},
		{name: "missing marker", stdout: "something else", wantRV: 0, wantID: 0, wantOK: false},
		{name: "malformed rv", stdout: "MGY_WMI_RESULT:abc:123", wantRV: 0, wantID: 0, wantOK: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rv, pid, ok := parseWindowsWMILaunchOutput(tc.stdout)
			if rv != tc.wantRV || pid != tc.wantID || ok != tc.wantOK {
				t.Fatalf("parseWindowsWMILaunchOutput(%q) = (%d, %d, %v), want (%d, %d, %v)",
					tc.stdout, rv, pid, ok, tc.wantRV, tc.wantID, tc.wantOK)
			}
		})
	}
}

func TestBuildWindowsOneShotTaskScript(t *testing.T) {
	encoded := "QUJD"
	onceName := windowsRestartOnceTaskName("MultigravityGateway")
	if onceName != "MultigravityGatewayRestartOnce" {
		t.Fatalf("windowsRestartOnceTaskName = %q, want MultigravityGatewayRestartOnce", onceName)
	}

	script := buildWindowsOneShotTaskScript("MultigravityGateway", onceName, encoded, `C:\Windows\System32\conhost.exe`)
	for _, want := range []string{
		"$psArgs = '-NoProfile -NonInteractive -WindowStyle Hidden -EncodedCommand QUJD'",
		"try { $orig = $folder.GetTask('MultigravityGateway') } catch { $orig = $null }",
		"$td.Principal.UserId = $orig.Definition.Principal.UserId",
		"$td.Principal.LogonType = $orig.Definition.Principal.LogonType",
		"$td.Principal.RunLevel = $orig.Definition.Principal.RunLevel",
		"[System.Security.Principal.WindowsIdentity]::GetCurrent().Name",
		"$td.Settings.DeleteExpiredTaskAfter = 'PT1M'",
		"$tr = $td.Triggers.Create(1)",
		"if ([int]$td.Principal.LogonType -eq 3 -and (Test-Path -LiteralPath $conhost))",
		"$act.Arguments = '--headless powershell.exe ' + $psArgs",
		"$folder.RegisterTaskDefinition('MultigravityGatewayRestartOnce', $td, 6, $null, $null, $td.Principal.LogonType)",
		"$td.Principal.LogonType = 3",
		"$folder.RegisterTaskDefinition('MultigravityGatewayRestartOnce', $td, 6, $null, $null, 3)",
		winOneShotOKMarker,
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("one-shot task script missing %q:\n%s", want, script)
		}
	}
	// Regression guard: EncodedCommand payload must appear exactly once (via $psArgs) so
	// double-encoding never overflows CreateProcessW's 32,767-char command line limit.
	if got := strings.Count(script, "QUJD"); got != 1 {
		t.Fatalf("expected encoded helper payload to appear once in one-shot script, got %d:\n%s", got, script)
	}

	if !parseWindowsOneShotOutput("noise\r\nMGY_ONESHOT_OK\r\n") {
		t.Fatalf("expected parseWindowsOneShotOutput to detect marker")
	}
	if parseWindowsOneShotOutput("FAILED") {
		t.Fatalf("expected parseWindowsOneShotOutput to reject missing marker")
	}
}

func TestBuildWindowsSpawnRestartHelperScript(t *testing.T) {
	script := buildWindowsSpawnRestartHelperScript(
		7788,
		`C:\Users\Alice Smith\.local\bin\mgy.exe`,
		[]string{"run", "-log-file", `C:\Users\Alice's PC\service.log`, "-name", `My "Homelab" Node`},
		`C:\Users\Alice Smith\.multigravity`,
		`C:\Users\Alice Smith\.multigravity\logs\service.log`,
	)
	for _, want := range []string{
		"Wait-Process -Id 7788 -Timeout 20",
		"function Write-MgyLog",
		`$mgyExe = 'C:\Users\Alice Smith\.local\bin\mgy.exe'`,
		"$mgyPsi = New-Object System.Diagnostics.ProcessStartInfo",
		"$mgyPsi.UseShellExecute = $false",
		"$mgyPsi.CreateNoWindow = $true",
		`$mgyPsi.Arguments = 'run -log-file "C:\Users\Alice''s PC\service.log" -name "My \"Homelab\" Node"'`,
		`$mgyWd = 'C:\Users\Alice Smith\.multigravity'`,
		`if (Test-Path -LiteralPath $mgyWd) { $mgyPsi.WorkingDirectory = $mgyWd }`,
		`[System.Diagnostics.Process]::Start($mgyPsi)`,
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("spawn restart helper script missing %q:\n%s", want, script)
		}
	}
	if strings.Contains(script, "Start-Process") {
		t.Fatalf("spawn restart helper must not use Start-Process (UseShellExecute=true breaks in Session 0):\n%s", script)
	}
}

func TestStartupTransientRetryForLockAndListener(t *testing.T) {
	dir := t.TempDir()
	firstLock, err := acquireInstanceLock(dir)
	if err != nil {
		t.Fatalf("first acquireInstanceLock: %v", err)
	}
	go func() {
		time.Sleep(120 * time.Millisecond)
		_ = firstLock.Release()
	}()

	secondLock, err := acquireInstanceLockWithRetry(dir, 1500*time.Millisecond, 40*time.Millisecond)
	if err != nil {
		t.Fatalf("acquireInstanceLockWithRetry failed to recover after brief lock release: %v", err)
	}
	_ = secondLock.Release()

	ln1, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("initial net.Listen: %v", err)
	}
	addr := ln1.Addr().String()
	go func() {
		time.Sleep(120 * time.Millisecond)
		_ = ln1.Close()
	}()

	ln2, err := listenWithTransientRetry("tcp4", addr, 1500*time.Millisecond, 40*time.Millisecond)
	if err != nil {
		t.Fatalf("listenWithTransientRetry failed to bind %s after brief port release: %v", addr, err)
	}
	_ = ln2.Close()
}

func TestWindowsDirectHelperCreationFlagsOmitsDetachedProcess(t *testing.T) {
	const winDetachedProcess uint32 = 0x00000008

	noBreak := windowsDirectHelperCreationFlags(false)
	if noBreak&winDetachedProcess != 0 {
		t.Fatalf("flags(false)=0x%x must not set DETACHED_PROCESS (0x8): PowerShell 5.1 exits 0 without executing script", noBreak)
	}
	if noBreak != (winCreateNewProcessGroup | winCreateNoWindow) {
		t.Fatalf("flags(false)=0x%x, want 0x%x", noBreak, winCreateNewProcessGroup|winCreateNoWindow)
	}

	withBreak := windowsDirectHelperCreationFlags(true)
	if withBreak&winDetachedProcess != 0 {
		t.Fatalf("flags(true)=0x%x must not set DETACHED_PROCESS (0x8)", withBreak)
	}
	wantBreak := uint32(winCreateNewProcessGroup | winCreateNoWindow | winCreateBreakawayFromJob)
	if withBreak != wantBreak {
		t.Fatalf("flags(true)=0x%x, want 0x%x", withBreak, wantBreak)
	}
}
