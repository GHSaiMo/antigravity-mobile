package main

import (
	"fmt"
	"strconv"
	"strings"

	"antigravity-mobile/internal/service"
)

const (
	winWMIResultPrefix   = "MGY_WMI_RESULT:"
	winOneShotOKMarker   = "MGY_ONESHOT_OK"
	winRestartOnceSuffix = "RestartOnce"
)

func escapePowerShellSingleQuoted(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func windowsRestartOnceTaskName(taskName string) string {
	name := strings.TrimSpace(taskName)
	if name == "" {
		name = service.DefaultWindowsTaskName
	}
	return name + winRestartOnceSuffix
}

// buildWindowsSpawnStartProcessLines emits PowerShell statements that launch target with
// Win32-quoted arguments via a single string -ArgumentList (PowerShell 5.1 joins string[]
// -ArgumentList elements with plain spaces without quoting args that contain spaces).
func buildWindowsSpawnStartProcessLines(target string, args []string, workDir string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "$mgyExe = %s\n", escapePowerShellSingleQuoted(target))
	sb.WriteString("$mgyParams = @{ FilePath = $mgyExe; WindowStyle = 'Hidden' }\n")
	if len(args) > 0 {
		fmt.Fprintf(&sb, "$mgyParams.ArgumentList = %s\n", escapePowerShellSingleQuoted(service.FormatWindowsArgs(args)))
	}
	if wd := strings.TrimSpace(workDir); wd != "" {
		fmt.Fprintf(&sb, "$mgyWd = %s\n", escapePowerShellSingleQuoted(wd))
		sb.WriteString("if (Test-Path -LiteralPath $mgyWd) { $mgyParams.WorkingDirectory = $mgyWd }\n")
	}
	sb.WriteString("Start-Process @mgyParams\n")
	return sb.String()
}

// buildWindowsTaskRestartHelperScript builds the detached PowerShell helper script that waits
// for the old gateway PID to exit, waits until Windows Task Scheduler transitions the task out
// of TASK_STATE_RUNNING (4) (calling Stop(0) if a lingering wrapper/child keeps it stuck) so
// MultipleInstancesPolicy=IgnoreNew will not drop the restart, triggers the scheduled task via
// COM (with schtasks fallback), falls back to directly spawning fallbackTarget if Task Scheduler
// restart fails (e.g. LeastPrivilege process cannot trigger an Admin-created S4U task), and
// cleans up any temporary one-shot task.
func buildWindowsTaskRestartHelperScript(pid int, taskName, onceTaskName, fallbackTarget string, fallbackArgs []string, fallbackWorkDir string) string {
	escTask := escapePowerShellSingleQuoted(taskName)
	var sb strings.Builder
	sb.WriteString("$ProgressPreference = 'SilentlyContinue'\n")
	sb.WriteString("$ErrorActionPreference = 'SilentlyContinue'\n")
	if pid > 0 {
		fmt.Fprintf(&sb, "try { Wait-Process -Id %d -Timeout 20 -ErrorAction SilentlyContinue } catch {}\n", pid)
	}
	sb.WriteString("$svc = $null\n")
	sb.WriteString("$folder = $null\n")
	sb.WriteString("$task = $null\n")
	sb.WriteString("try {\n")
	sb.WriteString("  $svc = New-Object -ComObject Schedule.Service\n")
	sb.WriteString("  $svc.Connect()\n")
	sb.WriteString("  $folder = $svc.GetFolder('\\')\n")
	fmt.Fprintf(&sb, "  $task = $folder.GetTask(%s)\n", escTask)
	sb.WriteString("} catch {}\n")
	sb.WriteString("if ($null -ne $task) {\n")
	sb.WriteString("  for ($i = 0; $i -lt 40; $i++) {\n")
	sb.WriteString("    if ([int]$task.State -ne 4) { break }\n")
	sb.WriteString("    Start-Sleep -Milliseconds 250\n")
	sb.WriteString("  }\n")
	sb.WriteString("  if ([int]$task.State -eq 4) {\n")
	fmt.Fprintf(&sb, "    try { $task.Stop(0) } catch { & schtasks.exe /end /tn %s | Out-Null }\n", escTask)
	sb.WriteString("    for ($j = 0; $j -lt 20; $j++) {\n")
	sb.WriteString("      if ([int]$task.State -ne 4) { break }\n")
	sb.WriteString("      Start-Sleep -Milliseconds 250\n")
	sb.WriteString("    }\n")
	sb.WriteString("  }\n")
	sb.WriteString("}\n")
	sb.WriteString("Start-Sleep -Milliseconds 300\n")
	sb.WriteString("$restarted = $false\n")
	sb.WriteString("for ($try = 0; $try -lt 4; $try++) {\n")
	sb.WriteString("  if ($null -ne $task) {\n")
	sb.WriteString("    if ([int]$task.State -eq 4) {\n")
	fmt.Fprintf(&sb, "      try { $task.Stop(0) } catch { & schtasks.exe /end /tn %s | Out-Null }\n", escTask)
	sb.WriteString("      Start-Sleep -Milliseconds 500\n")
	sb.WriteString("    }\n")
	sb.WriteString("    $rt = $null\n")
	sb.WriteString("    try { $rt = $task.Run($null) } catch { $rt = $null }\n")
	sb.WriteString("    if ($null -ne $rt) {\n")
	sb.WriteString("      Start-Sleep -Milliseconds 600\n")
	sb.WriteString("      if ([int]$task.State -eq 4) { $restarted = $true; break }\n")
	sb.WriteString("    }\n")
	fmt.Fprintf(&sb, "    & schtasks.exe /run /tn %s | Out-Null\n", escTask)
	sb.WriteString("    if ($LASTEXITCODE -eq 0) {\n")
	sb.WriteString("      Start-Sleep -Milliseconds 600\n")
	sb.WriteString("      if ([int]$task.State -eq 4) { $restarted = $true; break }\n")
	sb.WriteString("    }\n")
	sb.WriteString("    Start-Sleep -Milliseconds 600\n")
	sb.WriteString("  } else {\n")
	fmt.Fprintf(&sb, "    & schtasks.exe /run /tn %s | Out-Null\n", escTask)
	sb.WriteString("    if ($LASTEXITCODE -eq 0) { $restarted = $true; break }\n")
	sb.WriteString("    Start-Sleep -Milliseconds 600\n")
	sb.WriteString("  }\n")
	sb.WriteString("}\n")
	if strings.TrimSpace(fallbackTarget) != "" {
		sb.WriteString("if (-not $restarted) {\n")
		for _, line := range strings.Split(strings.TrimRight(buildWindowsSpawnStartProcessLines(strings.TrimSpace(fallbackTarget), fallbackArgs, fallbackWorkDir), "\n"), "\n") {
			sb.WriteString("  " + line + "\n")
		}
		sb.WriteString("}\n")
	}
	if strings.TrimSpace(onceTaskName) != "" {
		fmt.Fprintf(&sb, "if ($null -ne $folder) { try { $folder.DeleteTask(%s, 0) } catch {} }\n", escapePowerShellSingleQuoted(strings.TrimSpace(onceTaskName)))
	}
	return sb.String()
}

// buildWindowsSpawnRestartHelperScript builds the detached PowerShell helper script used when
// mgy.exe is running standalone (or under zero-admin HKCU Run) rather than Windows Task Scheduler.
func buildWindowsSpawnRestartHelperScript(pid int, target string, args []string, workDir string) string {
	var sb strings.Builder
	sb.WriteString("$ProgressPreference = 'SilentlyContinue'\n")
	sb.WriteString("$ErrorActionPreference = 'SilentlyContinue'\n")
	if pid > 0 {
		fmt.Fprintf(&sb, "try { Wait-Process -Id %d -Timeout 20 -ErrorAction SilentlyContinue } catch {}\n", pid)
	}
	sb.WriteString("Start-Sleep -Milliseconds 450\n")
	sb.WriteString(buildWindowsSpawnStartProcessLines(target, args, workDir))
	return sb.String()
}

// buildWindowsWMILaunchScript builds a PowerShell script that invokes WMI Win32_Process.Create
// with ShowWindow=0 so the child helper is created by WmiPrvSE.exe outside any enclosing
// Windows Task Scheduler Job Object.
// Note: Win32_ProcessStartup.CreateFlags intentionally omits CREATE_NO_WINDOW (0x08000000)
// because WMI rejects it with ReturnValue=21 (Invalid Parameter); ShowWindow=0 keeps it hidden.
func buildWindowsWMILaunchScript(helperEncodedCmd, workDir string) string {
	targetCmdLine := fmt.Sprintf("powershell.exe -NoProfile -NonInteractive -WindowStyle Hidden -EncodedCommand %s", strings.TrimSpace(helperEncodedCmd))
	cwdExpr := "$null"
	if wd := strings.TrimSpace(workDir); wd != "" {
		cwdExpr = escapePowerShellSingleQuoted(wd)
	}
	return fmt.Sprintf(
		"$ProgressPreference = 'SilentlyContinue'\n"+
			"$ErrorActionPreference = 'Stop'\n"+
			"$startup = ([wmiclass]'Win32_ProcessStartup').CreateInstance()\n"+
			"$startup.ShowWindow = 0\n"+
			"$res = ([wmiclass]'Win32_Process').Create(%s, %s, $startup)\n"+
			"Write-Output (%s + $res.ReturnValue + ':' + $res.ProcessId)\n",
		escapePowerShellSingleQuoted(targetCmdLine),
		cwdExpr,
		escapePowerShellSingleQuoted(winWMIResultPrefix),
	)
}

// parseWindowsWMILaunchOutput extracts (returnValue, pid, ok) from buildWindowsWMILaunchScript stdout.
func parseWindowsWMILaunchOutput(stdout string) (returnValue int, pid int, ok bool) {
	lines := strings.Split(strings.ReplaceAll(stdout, "\r\n", "\n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		idx := strings.Index(line, winWMIResultPrefix)
		if idx < 0 {
			continue
		}
		payload := strings.TrimSpace(line[idx+len(winWMIResultPrefix):])
		parts := strings.Split(payload, ":")
		if len(parts) < 2 {
			continue
		}
		rv, err := strconv.Atoi(strings.TrimSpace(parts[0]))
		if err != nil {
			continue
		}
		p := 0
		if pidStr := strings.TrimSpace(parts[1]); pidStr != "" {
			if parsed, pErr := strconv.Atoi(pidStr); pErr == nil {
				p = parsed
			}
		}
		return rv, p, true
	}
	return 0, 0, false
}

// buildWindowsOneShotTaskScript builds a fallback PowerShell script that registers a short-lived
// one-shot scheduled task mirroring the main task's Principal (UserId, LogonType, RunLevel).
// Because Task Scheduler launches the one-shot task in its own Job Object after a 2-second delay,
// it survives the termination of the main task's Job Object even when WMI is unavailable.
func buildWindowsOneShotTaskScript(taskName, onceTaskName, helperEncodedCmd, conhostPath string) string {
	psArgs := fmt.Sprintf("-NoProfile -NonInteractive -WindowStyle Hidden -EncodedCommand %s", strings.TrimSpace(helperEncodedCmd))
	var sb strings.Builder
	sb.WriteString("$ProgressPreference = 'SilentlyContinue'\n")
	sb.WriteString("$ErrorActionPreference = 'Stop'\n")
	sb.WriteString("$svc = New-Object -ComObject Schedule.Service\n")
	sb.WriteString("$svc.Connect()\n")
	sb.WriteString("$folder = $svc.GetFolder('\\')\n")
	fmt.Fprintf(&sb, "$orig = $folder.GetTask(%s)\n", escapePowerShellSingleQuoted(taskName))
	sb.WriteString("$td = $svc.NewTask(0)\n")
	sb.WriteString("$td.Settings.Enabled = $true\n")
	sb.WriteString("$td.Settings.Hidden = $true\n")
	sb.WriteString("$td.Settings.DeleteExpiredTaskAfter = 'PT1M'\n")
	sb.WriteString("$td.Settings.DisallowStartIfOnBatteries = $false\n")
	sb.WriteString("$td.Settings.StopIfGoingOnBatteries = $false\n")
	sb.WriteString("$td.Settings.StartWhenAvailable = $true\n")
	sb.WriteString("$td.Principal.UserId = $orig.Definition.Principal.UserId\n")
	sb.WriteString("$td.Principal.LogonType = $orig.Definition.Principal.LogonType\n")
	sb.WriteString("$td.Principal.RunLevel = $orig.Definition.Principal.RunLevel\n")
	sb.WriteString("$tr = $td.Triggers.Create(1)\n")
	sb.WriteString("$start = (Get-Date).AddSeconds(2)\n")
	sb.WriteString("$tr.StartBoundary = $start.ToString('yyyy-MM-ddTHH:mm:ss')\n")
	sb.WriteString("$tr.EndBoundary = $start.AddSeconds(90).ToString('yyyy-MM-ddTHH:mm:ss')\n")
	sb.WriteString("$act = $td.Actions.Create(0)\n")
	if ch := strings.TrimSpace(conhostPath); ch != "" {
		fmt.Fprintf(&sb, "$conhost = %s\n", escapePowerShellSingleQuoted(ch))
		sb.WriteString("if ([int]$td.Principal.LogonType -eq 3 -and (Test-Path -LiteralPath $conhost)) {\n")
		sb.WriteString("  $act.Path = $conhost\n")
		fmt.Fprintf(&sb, "  $act.Arguments = %s\n", escapePowerShellSingleQuoted("--headless powershell.exe "+psArgs))
		sb.WriteString("} else {\n")
		sb.WriteString("  $act.Path = 'powershell.exe'\n")
		fmt.Fprintf(&sb, "  $act.Arguments = %s\n", escapePowerShellSingleQuoted(psArgs))
		sb.WriteString("}\n")
	} else {
		sb.WriteString("$act.Path = 'powershell.exe'\n")
		fmt.Fprintf(&sb, "$act.Arguments = %s\n", escapePowerShellSingleQuoted(psArgs))
	}
	sb.WriteString("try {\n")
	fmt.Fprintf(&sb, "  $folder.RegisterTaskDefinition(%s, $td, 6, $null, $null, $td.Principal.LogonType) | Out-Null\n", escapePowerShellSingleQuoted(onceTaskName))
	sb.WriteString("} catch {\n")
	// Non-elevated LeastPrivilege processes running inside an Admin-registered S4U task cannot
	// register a new S4U (LogonType=2) one-shot task; fall back to InteractiveToken (LogonType=3).
	sb.WriteString("  if ([int]$td.Principal.LogonType -ne 3) {\n")
	sb.WriteString("    $td.Principal.LogonType = 3\n")
	sb.WriteString("    $td.Principal.RunLevel = 0\n")
	if ch := strings.TrimSpace(conhostPath); ch != "" {
		sb.WriteString("    if (Test-Path -LiteralPath $conhost) {\n")
		sb.WriteString("      $act.Path = $conhost\n")
		fmt.Fprintf(&sb, "      $act.Arguments = %s\n", escapePowerShellSingleQuoted("--headless powershell.exe "+psArgs))
		sb.WriteString("    }\n")
	}
	fmt.Fprintf(&sb, "    $folder.RegisterTaskDefinition(%s, $td, 6, $null, $null, 3) | Out-Null\n", escapePowerShellSingleQuoted(onceTaskName))
	sb.WriteString("  } else {\n")
	sb.WriteString("    throw\n")
	sb.WriteString("  }\n")
	sb.WriteString("}\n")
	fmt.Fprintf(&sb, "Write-Output %s\n", escapePowerShellSingleQuoted(winOneShotOKMarker))
	return sb.String()
}

func parseWindowsOneShotOutput(stdout string) bool {
	return strings.Contains(stdout, winOneShotOKMarker)
}
