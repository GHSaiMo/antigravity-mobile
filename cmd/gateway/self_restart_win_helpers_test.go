package main

import (
	"strings"
	"testing"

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
	)
	for _, want := range []string{
		"Wait-Process -Id 10444 -Timeout 20",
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
		`$mgyParams.ArgumentList = 'run -log-file "C:\Users\Alice''s PC\service.log"'`,
		"Start-Process @mgyParams",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("task restart helper script missing %q:\n%s", want, script)
		}
	}
	if strings.Contains(script, "DeleteTask") {
		t.Fatalf("did not expect DeleteTask when onceTaskName is empty:\n%s", script)
	}

	onceScript := buildWindowsTaskRestartHelperScript(42, "O'BrienTask", "O'BrienTaskRestartOnce", "", nil, "")
	if !strings.Contains(onceScript, "$folder.GetTask('O''BrienTask')") {
		t.Fatalf("expected single quotes to be escaped in task name:\n%s", onceScript)
	}
	if !strings.Contains(onceScript, "$folder.DeleteTask('O''BrienTaskRestartOnce', 0)") {
		t.Fatalf("expected self-deleting one-shot cleanup in script:\n%s", onceScript)
	}
	if strings.Contains(onceScript, "if (-not $restarted)") {
		t.Fatalf("did not expect direct-spawn fallback when fallbackTarget is empty:\n%s", onceScript)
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
		"$orig = $folder.GetTask('MultigravityGateway')",
		"$td.Principal.UserId = $orig.Definition.Principal.UserId",
		"$td.Principal.LogonType = $orig.Definition.Principal.LogonType",
		"$td.Principal.RunLevel = $orig.Definition.Principal.RunLevel",
		"$td.Settings.DeleteExpiredTaskAfter = 'PT1M'",
		"$tr = $td.Triggers.Create(1)",
		"if ([int]$td.Principal.LogonType -eq 3 -and (Test-Path -LiteralPath $conhost))",
		"--headless powershell.exe -NoProfile -NonInteractive -WindowStyle Hidden -EncodedCommand QUJD",
		"$folder.RegisterTaskDefinition('MultigravityGatewayRestartOnce', $td, 6, $null, $null, $td.Principal.LogonType)",
		"$td.Principal.LogonType = 3",
		"$folder.RegisterTaskDefinition('MultigravityGatewayRestartOnce', $td, 6, $null, $null, 3)",
		winOneShotOKMarker,
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("one-shot task script missing %q:\n%s", want, script)
		}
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
	)
	for _, want := range []string{
		"Wait-Process -Id 7788 -Timeout 20",
		`$mgyExe = 'C:\Users\Alice Smith\.local\bin\mgy.exe'`,
		`$mgyParams = @{ FilePath = $mgyExe; WindowStyle = 'Hidden' }`,
		`$mgyParams.ArgumentList = 'run -log-file "C:\Users\Alice''s PC\service.log" -name "My \"Homelab\" Node"'`,
		`$mgyWd = 'C:\Users\Alice Smith\.multigravity'`,
		`if (Test-Path -LiteralPath $mgyWd) { $mgyParams.WorkingDirectory = $mgyWd }`,
		`Start-Process @mgyParams`,
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("spawn restart helper script missing %q:\n%s", want, script)
		}
	}
	if strings.Contains(script, "-ArgumentList @(") {
		t.Fatalf("spawn restart helper must not pass string[] -ArgumentList (breaks spaces in PS 5.1):\n%s", script)
	}
}
