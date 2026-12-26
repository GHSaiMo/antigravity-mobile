package main

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/service"
)

func TestBuildWindowsTaskRestartHelperScript(t *testing.T) {
	readyPath := `C:\Users\Alice's PC\.multigravity\logs\mgy-restart-ready-1.ok`
	script := buildWindowsTaskRestartHelperScript(
		10444,
		"MultigravityGateway",
		"",
		`C:\Users\Alice Smith\.local\bin\mgy.exe`,
		[]string{"run", "-log-file", `C:\Users\Alice's PC\service.log`},
		`C:\Users\Alice Smith\.multigravity`,
		`C:\Users\Alice's PC\.multigravity\logs\service.log`,
		readyPath,
	)
	for _, want := range []string{
		"Wait-Process -Id 10444 -Timeout 20",
		"function Write-MgyLog",
		`$mgyLog = 'C:\Users\Alice''s PC\.multigravity\logs\service.log'`,
		`[System.IO.File]::WriteAllText('C:\Users\Alice''s PC\.multigravity\logs\mgy-restart-ready-1.ok', 'MGY_HELPER_READY', [System.Text.Encoding]::UTF8)`,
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
	// Ready marker must be written BEFORE waiting for the old gateway PID to exit,
	// otherwise the exiting gateway would time out waiting for the handshake.
	readyIdx := strings.Index(script, winHelperReadyMarker)
	waitIdx := strings.Index(script, "Wait-Process -Id 10444")
	if readyIdx < 0 || waitIdx < 0 || readyIdx >= waitIdx {
		t.Fatalf("expected ready marker (idx=%d) before Wait-Process (idx=%d):\n%s", readyIdx, waitIdx, script)
	}
	// Session 0 safety regression guard: must not use Start-Process (UseShellExecute=true).
	if strings.Contains(script, "Start-Process") {
		t.Fatalf("task restart helper script must not use Start-Process (unreliable in Session 0):\n%s", script)
	}
	if strings.Contains(script, "DeleteTask") {
		t.Fatalf("did not expect DeleteTask when onceTaskName is empty:\n%s", script)
	}

	onceScript := buildWindowsTaskRestartHelperScript(42, "O'BrienTask", "O'BrienTaskRestartOnce", "", nil, "", "", "")
	if !strings.Contains(onceScript, "$folder.GetTask('O''BrienTask')") {
		t.Fatalf("expected single quotes to be escaped in task name:\n%s", onceScript)
	}
	if !strings.Contains(onceScript, "$folder.DeleteTask('O''BrienTaskRestartOnce', 0)") {
		t.Fatalf("expected self-deleting one-shot cleanup in script:\n%s", onceScript)
	}
	if strings.Contains(onceScript, "New-Object System.Diagnostics.ProcessStartInfo") {
		t.Fatalf("did not expect direct-spawn fallback when fallbackTarget is empty:\n%s", onceScript)
	}
	if strings.Contains(onceScript, winHelperReadyMarker) {
		t.Fatalf("did not expect ready marker emission when readyPath is empty:\n%s", onceScript)
	}
}

func TestWindowsScriptStagerAndCreateProcessLengthGuard(t *testing.T) {
	dir := t.TempDir()
	// Plant stale and fresh script + ready marker files to verify cleanupStaleWindowsRestartScripts.
	stalePath := filepath.Join(dir, "mgy-restart-stale.ps1")
	freshPath := filepath.Join(dir, "mgy-restart-fresh.ps1")
	staleReady := filepath.Join(dir, "mgy-restart-ready-stale.ok")
	freshReady := filepath.Join(dir, "mgy-restart-ready-fresh.ok")
	for _, p := range []string{stalePath, freshPath, staleReady, freshReady} {
		if err := os.WriteFile(p, []byte("tmp"), 0600); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
	}
	oldTime := time.Now().Add(-30 * time.Minute)
	_ = os.Chtimes(stalePath, oldTime, oldTime)
	_ = os.Chtimes(staleReady, oldTime, oldTime)

	longUser := `C:\Users\Alice O'Brien 中文 & Very Long User Name\.multigravity\logs\service.log`
	helperScript := buildWindowsTaskRestartHelperScript(
		12344,
		"MultigravityGateway",
		"MultigravityGatewayRestartOnce",
		`C:\Users\Alice O'Brien 中文 & Very Long User Name\.local\bin\mgy.exe`,
		[]string{"run", "-qr=false", "-log-file", longUser},
		`C:\Users\Alice O'Brien 中文 & Very Long User Name\.multigravity`,
		longUser,
		`C:\Users\Alice O'Brien 中文 & Very Long User Name\.multigravity\logs\mgy-restart-ready-1.ok`,
	)

	scriptPath, err := writeWindowsRestartHelperScriptFile(dir, helperScript)
	if err != nil {
		t.Fatalf("writeWindowsRestartHelperScriptFile: %v", err)
	}
	defer os.Remove(scriptPath)

	if _, err := os.Stat(stalePath); !os.IsNotExist(err) {
		t.Fatalf("expected stale restart script %s to be cleaned up", stalePath)
	}
	if _, err := os.Stat(staleReady); !os.IsNotExist(err) {
		t.Fatalf("expected stale ready marker %s to be cleaned up", staleReady)
	}
	if _, err := os.Stat(freshPath); err != nil {
		t.Fatalf("expected fresh restart script %s to be preserved: %v", freshPath, err)
	}
	if _, err := os.Stat(freshReady); err != nil {
		t.Fatalf("expected fresh ready marker %s to be preserved: %v", freshReady, err)
	}
	raw, err := os.ReadFile(scriptPath)
	if err != nil || string(raw) != helperScript {
		t.Fatalf("read written script mismatch: err=%v len=%d want=%d", err, len(raw), len(helperScript))
	}

	stager := buildWindowsScriptStager(scriptPath)
	if strings.ContainsAny(stager, "\r\n\"") {
		t.Fatalf("stager must be a single line with no double quotes for CreateProcessW -Command safety:\n%s", stager)
	}
	for _, want := range []string{
		"&([scriptblock]::Create([System.IO.File]::ReadAllText($mgySp,[System.Text.Encoding]::UTF8)))",
		"Remove-Item -LiteralPath $mgySp -Force",
	} {
		if !strings.Contains(stager, want) {
			t.Fatalf("stager missing %q:\n%s", want, stager)
		}
	}

	stagedHelper := windowsStagedHelper{CommandArg: stager}
	const psPrefix = "powershell.exe -NoProfile -NonInteractive -EncodedCommand "

	wmiOuter := buildWindowsWMILaunchScript(stagedHelper, "")
	wmiCmdLen := len(psPrefix) + len(service.EncodePowerShellCommand(wmiOuter))
	if wmiCmdLen >= 16000 {
		t.Fatalf("WMI outer PowerShell command line too long (%d chars, limit 32767)", wmiCmdLen)
	}

	oneShotOuter := buildWindowsOneShotTaskScript(
		"MultigravityGateway",
		"MultigravityGatewayRestartOnce",
		stagedHelper,
		`C:\Windows\System32\conhost.exe`,
	)
	oneShotCmdLen := len(psPrefix) + len(service.EncodePowerShellCommand(oneShotOuter))
	if oneShotCmdLen >= 16000 {
		t.Fatalf("OneShot outer PowerShell command line too long (%d chars, limit 32767)", oneShotCmdLen)
	}
}

func TestBuildWindowsWMILaunchScriptAndParseOutput(t *testing.T) {
	stager := buildWindowsScriptStager(`C:\Users\Alice's PC\中文\.multigravity\logs\mgy-restart-1.ps1`)
	staged := windowsStagedHelper{CommandArg: stager}
	script := buildWindowsWMILaunchScript(staged, "")
	for _, want := range []string{
		"$startup = ([wmiclass]'Win32_ProcessStartup').CreateInstance()",
		"$startup.ShowWindow = 0",
		"([wmiclass]'Win32_Process').Create(",
		"powershell.exe -NoProfile -NonInteractive -Command \"",
		`C:\Users\Alice''''s PC\中文\.multigravity\logs\mgy-restart-1.ps1`,
		", $null, $startup)",
		winWMIResultPrefix,
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("WMI launch script missing %q:\n%s", want, script)
		}
	}
	// Regression guard (Issue #151): WmiPrvSE.exe spawning powershell.exe with -WindowStyle Hidden
	// or -EncodedCommand triggers Huorong System Hardening and similar AV/HIPS rules.
	for _, forbidden := range []string{
		"-WindowStyle",
		"Hidden",
		"-EncodedCommand",
		"CreateFlags",
		"0x08000000",
	} {
		if strings.Contains(script, forbidden) {
			t.Fatalf("WMI launch script must not contain %q:\n%s", forbidden, script)
		}
	}

	// Fallback-only path when disk staging fails: still omits -WindowStyle Hidden.
	encoded := service.EncodePowerShellCommand("Write-Output 'ok'")
	fallbackScript := buildWindowsWMILaunchScript(windowsStagedHelper{EncodedFallback: encoded}, "")
	if !strings.Contains(fallbackScript, "-NoProfile -NonInteractive -EncodedCommand "+encoded) {
		t.Fatalf("fallback WMI launch script missing encoded payload:\n%s", fallbackScript)
	}
	if strings.Contains(fallbackScript, "-WindowStyle") {
		t.Fatalf("fallback WMI launch script must not set -WindowStyle Hidden:\n%s", fallbackScript)
	}

	scriptWithCWD := buildWindowsWMILaunchScript(staged, `C:\Users\O'Connor\.multigravity`)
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
	stager := buildWindowsScriptStager(`C:\Users\Alice's PC\logs\mgy-restart-once.ps1`)
	staged := windowsStagedHelper{CommandArg: stager}
	onceName := windowsRestartOnceTaskName("MultigravityGateway")
	if onceName != "MultigravityGatewayRestartOnce" {
		t.Fatalf("windowsRestartOnceTaskName = %q, want MultigravityGatewayRestartOnce", onceName)
	}

	script := buildWindowsOneShotTaskScript("MultigravityGateway", onceName, staged, `C:\Windows\System32\conhost.exe`)
	for _, want := range []string{
		`$psArgs = '-NoProfile -NonInteractive -Command "`,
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
	// Regression guard: staged one-shot task must not emit -WindowStyle Hidden or -EncodedCommand.
	if strings.Contains(script, "-WindowStyle") || strings.Contains(script, "-EncodedCommand") {
		t.Fatalf("one-shot task script must not emit -WindowStyle Hidden or -EncodedCommand:\n%s", script)
	}
	// Regression guard: stager path must appear exactly once (via $psArgs) so outer command stays compact.
	if got := strings.Count(script, "mgy-restart-once.ps1"); got != 1 {
		t.Fatalf("expected staged helper path to appear once in one-shot script, got %d:\n%s", got, script)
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
		`C:\Users\Alice Smith\.multigravity\logs\mgy-restart-ready-2.ok`,
	)
	for _, want := range []string{
		"Wait-Process -Id 7788 -Timeout 20",
		"function Write-MgyLog",
		`[System.IO.File]::WriteAllText('C:\Users\Alice Smith\.multigravity\logs\mgy-restart-ready-2.ok', 'MGY_HELPER_READY', [System.Text.Encoding]::UTF8)`,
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
	if strings.Index(script, winHelperReadyMarker) >= strings.Index(script, "Wait-Process -Id 7788") {
		t.Fatalf("expected ready marker before Wait-Process:\n%s", script)
	}
	if strings.Contains(script, "Start-Process") {
		t.Fatalf("spawn restart helper must not use Start-Process (UseShellExecute=true breaks in Session 0):\n%s", script)
	}
}

func TestBuildWindowsHelperExecArgs(t *testing.T) {
	staged := buildWindowsHelperExecArgs(windowsStagedHelper{CommandArg: "$x=1"})
	wantStaged := []string{"-NoProfile", "-NonInteractive", "-Command", "$x=1"}
	if strings.Join(staged, "|") != strings.Join(wantStaged, "|") {
		t.Fatalf("staged exec args = %v, want %v", staged, wantStaged)
	}

	fallback := buildWindowsHelperExecArgs(windowsStagedHelper{EncodedFallback: "QUJD"})
	wantFallback := []string{"-NoProfile", "-NonInteractive", "-EncodedCommand", "QUJD"}
	if strings.Join(fallback, "|") != strings.Join(wantFallback, "|") {
		t.Fatalf("fallback exec args = %v, want %v", fallback, wantFallback)
	}
}

func TestWaitForWindowsHelperReady(t *testing.T) {
	t.Run("signals ready asynchronously including UTF-8 BOM", func(t *testing.T) {
		dir := t.TempDir()
		readyPath, err := createWindowsRestartReadyFile(dir)
		if err != nil {
			t.Fatalf("createWindowsRestartReadyFile: %v", err)
		}
		defer os.Remove(readyPath)

		go func() {
			time.Sleep(60 * time.Millisecond)
			// Match PowerShell 5.1 [System.Text.Encoding]::UTF8 which prepends a UTF-8 BOM.
			payload := append([]byte{0xEF, 0xBB, 0xBF}, []byte(winHelperReadyMarker)...)
			_ = os.WriteFile(readyPath, payload, 0600)
		}()

		err = waitForWindowsHelperReady(readyPath, 2*time.Second, 15*time.Millisecond, func() (bool, uint32) {
			return false, 0
		})
		if err != nil {
			t.Fatalf("waitForWindowsHelperReady failed: %v", err)
		}
	})

	t.Run("fails fast when helper is killed before signaling ready", func(t *testing.T) {
		dir := t.TempDir()
		readyPath, err := createWindowsRestartReadyFile(dir)
		if err != nil {
			t.Fatalf("createWindowsRestartReadyFile: %v", err)
		}
		defer os.Remove(readyPath)

		start := time.Now()
		err = waitForWindowsHelperReady(readyPath, 3*time.Second, 15*time.Millisecond, func() (bool, uint32) {
			return true, 0xC000013A
		})
		elapsed := time.Since(start)
		if err == nil {
			t.Fatalf("expected error when helper exited before writing ready marker")
		}
		if !strings.Contains(err.Error(), "exited before signaling ready") {
			t.Fatalf("unexpected error: %v", err)
		}
		if elapsed >= 500*time.Millisecond {
			t.Fatalf("expected fast early-exit detection (<500ms), took %s", elapsed)
		}
	})

	t.Run("succeeds when fast helper writes marker and exits before next poll", func(t *testing.T) {
		dir := t.TempDir()
		readyPath, err := createWindowsRestartReadyFile(dir)
		if err != nil {
			t.Fatalf("createWindowsRestartReadyFile: %v", err)
		}
		defer os.Remove(readyPath)

		err = waitForWindowsHelperReady(readyPath, 2*time.Second, 15*time.Millisecond, func() (bool, uint32) {
			_ = os.WriteFile(readyPath, []byte(winHelperReadyMarker), 0600)
			return true, 0
		})
		if err != nil {
			t.Fatalf("expected success when marker was written right before exit, got %v", err)
		}
	})

	t.Run("times out when helper hangs without signaling ready", func(t *testing.T) {
		dir := t.TempDir()
		readyPath, err := createWindowsRestartReadyFile(dir)
		if err != nil {
			t.Fatalf("createWindowsRestartReadyFile: %v", err)
		}
		defer os.Remove(readyPath)

		err = waitForWindowsHelperReady(readyPath, 80*time.Millisecond, 15*time.Millisecond, func() (bool, uint32) {
			return false, 0
		})
		if err == nil || !strings.Contains(err.Error(), "timed out") {
			t.Fatalf("expected timeout error, got %v", err)
		}
	})

	t.Run("skips wait when readyPath is empty", func(t *testing.T) {
		if err := waitForWindowsHelperReady("", 50*time.Millisecond, 10*time.Millisecond, func() (bool, uint32) {
			return true, 1
		}); err != nil {
			t.Fatalf("expected nil when readyPath is empty, got %v", err)
		}
	})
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

func TestSelfRestartHelperArgsRoundTripAndValidation(t *testing.T) {
	probeArgs := buildSelfRestartHelperArgs(selfRestartHelperConfig{Probe: true})
	if strings.Join(probeArgs, "|") != "__self-restart-helper|--probe" {
		t.Fatalf("probeArgs = %v", probeArgs)
	}
	parsedProbe, err := parseSelfRestartHelperArgs(probeArgs[1:])
	if err != nil || !parsedProbe.Probe {
		t.Fatalf("parseSelfRestartHelperArgs(probe) = (%+v, %v)", parsedProbe, err)
	}

	orig := selfRestartHelperConfig{
		WaitPID:      42190,
		TaskName:     "MultigravityGateway",
		OnceTaskName: "MultigravityGatewayRestartOnce-42190-1798300000",
		ReadyPath:    `C:\Users\Alice's PC\中文\.multigravity\logs\mgy-restart-ready-1.ok`,
		LogPath:      `C:\Users\Alice's PC\中文\.multigravity\logs\service.log`,
		WorkDir:      `C:\Users\Alice's PC\中文\.multigravity`,
		GatewayArgs:  []string{"run", "-qr=false", "-log-file", `C:\Users\Alice's PC\logs\service.log`},
	}
	argv := buildSelfRestartHelperArgs(orig)
	if len(argv) == 0 || argv[0] != selfRestartHelperSubcommand {
		t.Fatalf("argv[0] = %v, want %q", argv, selfRestartHelperSubcommand)
	}
	parsed, err := parseSelfRestartHelperArgs(argv[1:])
	if err != nil {
		t.Fatalf("parseSelfRestartHelperArgs failed: %v", err)
	}
	if parsed.WaitPID != orig.WaitPID ||
		parsed.TaskName != orig.TaskName ||
		parsed.OnceTaskName != orig.OnceTaskName ||
		parsed.ReadyPath != orig.ReadyPath ||
		parsed.LogPath != orig.LogPath ||
		parsed.WorkDir != orig.WorkDir ||
		strings.Join(parsed.GatewayArgs, "|") != strings.Join(orig.GatewayArgs, "|") {
		t.Fatalf("round-trip mismatch:\n got=%+v\nwant=%+v", parsed, orig)
	}

	// Security guard: reject unknown flags (no arbitrary --target / --exe LOLBin flag) and control chars.
	for _, bad := range [][]string{
		{"--target", `C:\Windows\System32\calc.exe`},
		{"--wait-pid", "-5"},
		{"--wait-pid", "abc"},
		{"--task", "Bad\nTask"},
		{"--ready", "bad\rpath"},
	} {
		if _, err := parseSelfRestartHelperArgs(bad); err == nil {
			t.Fatalf("expected error for invalid args %v", bad)
		}
	}
}

func TestWindowsRestartUniqueOnceTaskNameAndNativeLaunch(t *testing.T) {
	ts := time.Unix(1798300123, 0).UTC()
	got := windowsRestartUniqueOnceTaskName("MultigravityGateway", 9876, ts)
	if got != "MultigravityGatewayRestartOnce-9876-1798300123" {
		t.Fatalf("windowsRestartUniqueOnceTaskName = %q", got)
	}
	if got2 := windowsRestartUniqueOnceTaskName("", -1, ts); got2 != "MultigravityGatewayRestartOnce-0-1798300123" {
		t.Fatalf("windowsRestartUniqueOnceTaskName default = %q", got2)
	}

	target := `C:\Users\Alice Smith\.local\bin\mgy.exe`
	hArgs := buildSelfRestartHelperArgs(selfRestartHelperConfig{
		WaitPID:  1234,
		TaskName: "MultigravityGateway",
	})
	exe, argStr, cmdLine := buildWindowsNativeHelperLaunch(target, hArgs, `C:\Windows\System32\conhost.exe`, true)
	if exe != `C:\Windows\System32\conhost.exe` {
		t.Fatalf("wrapped exe = %q", exe)
	}
	if !strings.HasPrefix(argStr, `--headless "C:\Users\Alice Smith\.local\bin\mgy.exe" __self-restart-helper`) {
		t.Fatalf("wrapped argStr = %q", argStr)
	}
	if !strings.HasPrefix(cmdLine, `C:\Windows\System32\conhost.exe --headless`) {
		t.Fatalf("wrapped cmdLine = %q", cmdLine)
	}

	exeDirect, argDirect, cmdDirect := buildWindowsNativeHelperLaunch(target, hArgs, `C:\Windows\System32\conhost.exe`, false)
	if exeDirect != target || !strings.HasPrefix(argDirect, "__self-restart-helper") || !strings.HasPrefix(cmdDirect, `"C:\Users\Alice Smith\.local\bin\mgy.exe" __self-restart-helper`) {
		t.Fatalf("direct launch mismatch: exe=%q arg=%q cmd=%q", exeDirect, argDirect, cmdDirect)
	}
}

func TestBuildWindowsOneShotNativeTaskScriptAndFallbackGuards(t *testing.T) {
	hArgs := buildSelfRestartHelperArgs(selfRestartHelperConfig{
		WaitPID:      5555,
		TaskName:     "MultigravityGateway",
		OnceTaskName: "MultigravityGatewayRestartOnce-5555-1798300123",
		LogPath:      `C:\Users\O'Brien\.multigravity\logs\service.log`,
		GatewayArgs:  []string{"run", "-qr=false"},
	})
	script := buildWindowsOneShotNativeTaskScript(
		"MultigravityGateway",
		"MultigravityGatewayRestartOnce-5555-1798300123",
		`C:\Users\O'Brien\.local\bin\mgy.exe`,
		hArgs,
		`C:\Windows\System32\conhost.exe`,
	)
	for _, want := range []string{
		`$mgyExe = 'C:\Users\O''Brien\.local\bin\mgy.exe'`,
		`__self-restart-helper --wait-pid 5555 --task MultigravityGateway`,
		`--once-task MultigravityGatewayRestartOnce-5555-1798300123`,
		`$td.Settings.ExecutionTimeLimit = 'PT0S'`,
		`$curUser = [System.Security.Principal.WindowsIdentity]::GetCurrent().Name`,
		`if ([int]$td.Principal.LogonType -ne 3 -or [int]$td.Principal.RunLevel -ne 0 -or $td.Principal.UserId -ne $curUser)`,
		`$td.Principal.UserId = $curUser`,
		`$td.Principal.LogonType = 3`,
		`$td.Principal.RunLevel = 0`,
		`$folder.RegisterTaskDefinition('MultigravityGatewayRestartOnce-5555-1798300123', $td, 6, $null, $null, 3)`,
		winOneShotOKMarker,
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("native one-shot task script missing %q:\n%s", want, script)
		}
	}
	// Regression guard: native one-shot task must NOT invoke powershell.exe as the scheduled action.
	if strings.Contains(script, "powershell.exe") {
		t.Fatalf("native one-shot task script must not invoke powershell.exe as the task action:\n%s", script)
	}
	// Regression guard: PowerShell one-shot fallback must also reset RunLevel/UserId even when LogonType==3.
	psScript := buildWindowsOneShotTaskScript("MultigravityGateway", "MultigravityGatewayRestartOnce", windowsStagedHelper{CommandArg: "$x=1"}, `C:\Windows\System32\conhost.exe`)
	if !strings.Contains(psScript, "if ([int]$td.Principal.LogonType -ne 3 -or [int]$td.Principal.RunLevel -ne 0 -or $td.Principal.UserId -ne $curUser)") {
		t.Fatalf("PowerShell one-shot task script missing RunLevel/UserId fallback condition:\n%s", psScript)
	}
}

func TestWaitForWindowsHelperReadyDistinguishesReapedPID(t *testing.T) {
	dir := t.TempDir()
	readyPath, err := createWindowsRestartReadyFile(dir)
	if err != nil {
		t.Fatalf("createWindowsRestartReadyFile: %v", err)
	}
	defer os.Remove(readyPath)

	err = waitForWindowsHelperReady(readyPath, 2*time.Second, 15*time.Millisecond, func() (bool, uint32) {
		return true, ^uint32(0)
	})
	if err == nil || !strings.Contains(err.Error(), "pid already reaped") {
		t.Fatalf("expected pid already reaped error, got %v", err)
	}
}

func TestSignalWindowsHelperReadyMarkerAbortsWhenRemoved(t *testing.T) {
	dir := t.TempDir()
	readyPath, err := createWindowsRestartReadyFile(dir)
	if err != nil {
		t.Fatalf("createWindowsRestartReadyFile: %v", err)
	}
	// Normal path: pre-created marker file exists -> write succeeds.
	if err := signalWindowsHelperReadyMarker(readyPath); err != nil {
		t.Fatalf("signalWindowsHelperReadyMarker(existing) = %v", err)
	}
	if !isWindowsRestartReadyMarkerSet(readyPath) {
		t.Fatalf("expected ready marker to be written")
	}

	// Timeout/abort path: parent removed readyPath before switching fallback -> helper aborts
	// without recreating the deleted file.
	if err := os.Remove(readyPath); err != nil {
		t.Fatalf("remove readyPath: %v", err)
	}
	err = signalWindowsHelperReadyMarker(readyPath)
	if !errors.Is(err, errSelfRestartReadyMarkerAborted) {
		t.Fatalf("signalWindowsHelperReadyMarker(removed) = %v, want %v", err, errSelfRestartReadyMarkerAborted)
	}
	if _, statErr := os.Stat(readyPath); !os.IsNotExist(statErr) {
		t.Fatalf("aborted helper must not recreate removed readyPath, statErr=%v", statErr)
	}

	// Legacy PowerShell helper must also guard against recreating a parent-removed ready marker.
	psReady := buildWindowsHelperReadyLines(`C:\Users\O'Brien\ready.ok`)
	if !strings.Contains(psReady, `if (-not (Test-Path -LiteralPath 'C:\Users\O''Brien\ready.ok'))`) || !strings.Contains(psReady, "exit 0") {
		t.Fatalf("PowerShell ready lines missing parent-removal abort guard:\n%s", psReady)
	}
}

func TestShouldAttachWindowsTaskInJobFallback(t *testing.T) {
	if !shouldAttachWindowsTaskInJobFallback("", true) {
		t.Fatalf("expected default instance in-job fallback to attach task name")
	}
	if shouldAttachWindowsTaskInJobFallback("work", true) {
		t.Fatalf("isolated --profile instance must not attach default task name")
	}
	if shouldAttachWindowsTaskInJobFallback("", false) {
		t.Fatalf("custom --data-dir instance must not attach default task name")
	}

	delLines := buildWindowsDeleteOnceTaskLines("O'BrienTaskOnce-1-2")
	if !strings.Contains(delLines, `DeleteTask('O''BrienTaskOnce-1-2', 0)`) || !strings.Contains(delLines, `/tn 'O''BrienTaskOnce-1-2' /f`) {
		t.Fatalf("unexpected delete once-task cleanup script:\n%s", delLines)
	}
}
