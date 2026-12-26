package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/securefile"
	"antigravity-mobile/internal/service"
)

const (
	winWMIResultPrefix          = "MGY_WMI_RESULT:"
	winOneShotOKMarker          = "MGY_ONESHOT_OK"
	winHelperReadyMarker        = "MGY_HELPER_READY"
	winRestartOnceSuffix        = "RestartOnce"
	winRestartScriptFilePrefix  = "mgy-restart-"
	winRestartScriptFileSuffix  = ".ps1"
	winRestartReadyFilePrefix   = "mgy-restart-ready-"
	winRestartReadyFileSuffix   = ".ok"
	winRestartScriptStaleMaxAge = 10 * time.Minute

	winHelperReadyTimeout      = 4 * time.Second
	winHelperReadyPollInterval = 50 * time.Millisecond

	winCreateNewProcessGroup  = 0x00000200
	winCreateNoWindow         = 0x08000000
	winCreateBreakawayFromJob = 0x01000000
)

// windowsStagedHelper represents a prepared PowerShell restart helper invocation.
// Normally CommandArg carries a compact single-line -Command stager reading a staged UTF-8 .ps1
// file (avoiding -WindowStyle Hidden and -EncodedCommand, which trigger AV/HIPS system-hardening
// rules such as Huorong when spawned by WmiPrvSE.exe). EncodedFallback is only populated if
// writing the temporary .ps1 file to disk fails.
type windowsStagedHelper struct {
	CommandArg      string
	EncodedFallback string
}

// buildWindowsHelperPowerShellArgs formats the powershell.exe argument string for WMI
// Win32_Process.Create and Task Scheduler Exec actions without -WindowStyle Hidden (redundant
// with WMI ShowWindow=0, conhost --headless, and S4U Session 0) or -EncodedCommand.
func buildWindowsHelperPowerShellArgs(helper windowsStagedHelper) string {
	if cmd := strings.TrimSpace(helper.CommandArg); cmd != "" {
		return fmt.Sprintf("-NoProfile -NonInteractive -Command %s", service.QuoteWindowsArg(cmd))
	}
	return fmt.Sprintf("-NoProfile -NonInteractive -EncodedCommand %s", strings.TrimSpace(helper.EncodedFallback))
}

// buildWindowsHelperExecArgs returns the exec.Command argv slice for launching powershell.exe
// directly with CREATE_NO_WINDOW (omitting -WindowStyle Hidden and, when staged, -EncodedCommand).
func buildWindowsHelperExecArgs(helper windowsStagedHelper) []string {
	if cmd := strings.TrimSpace(helper.CommandArg); cmd != "" {
		return []string{"-NoProfile", "-NonInteractive", "-Command", cmd}
	}
	return []string{"-NoProfile", "-NonInteractive", "-EncodedCommand", strings.TrimSpace(helper.EncodedFallback)}
}

// windowsDirectHelperCreationFlags returns the Win32 CreateProcessW creation flags for launching
// the detached powershell.exe self-restart helper.
// IMPORTANT: Never include DETACHED_PROCESS (0x00000008) here — Windows PowerShell 5.1 ConsoleHost
// silently exits with code 0 during initialization when DETACHED_PROCESS is set (even with
// CREATE_NO_WINDOW), skipping the -EncodedCommand script completely and leaving mgy stopped.
func windowsDirectHelperCreationFlags(breakaway bool) uint32 {
	flags := uint32(winCreateNewProcessGroup | winCreateNoWindow)
	if breakaway {
		flags |= winCreateBreakawayFromJob
	}
	return flags
}

// powerShellSingleQuoteReplacer escapes ASCII apostrophe plus all 4 Unicode single-quote
// characters that PowerShell 5.1/7 lex identically as single-quoted string delimiters.
var powerShellSingleQuoteReplacer = strings.NewReplacer(
	"'", "''",
	"\u2018", "\u2018\u2018",
	"\u2019", "\u2019\u2019",
	"\u201a", "\u201a\u201a",
	"\u201b", "\u201b\u201b",
)

func escapePowerShellSingleQuoted(s string) string {
	return "'" + powerShellSingleQuoteReplacer.Replace(s) + "'"
}

func windowsRestartOnceTaskName(taskName string) string {
	name := strings.TrimSpace(taskName)
	if name == "" {
		name = service.DefaultWindowsTaskName
	}
	return name + winRestartOnceSuffix
}

// windowsRestartUniqueOnceTaskName appends a per-attempt suffix so a stale Admin-owned
// `<task>RestartOnce` left from an earlier elevated run can never block a non-elevated
// LeastPrivilege user from registering a fresh one-shot restart task with E_ACCESSDENIED.
func windowsRestartUniqueOnceTaskName(taskName string, pid int, now time.Time) string {
	base := windowsRestartOnceTaskName(taskName)
	if pid < 0 {
		pid = 0
	}
	ts := now.UTC().Unix()
	if ts < 0 {
		ts = 0
	}
	return fmt.Sprintf("%s-%d-%d", base, pid, ts)
}

// shouldAttachWindowsTaskInJobFallback reports whether a process running inside an enclosing
// Job Object where isRunningUnderWindowsTask returned false (e.g. non-elevated ACL blocked
// GetTask) may safely ask the one-shot fallback helper to restart the default scheduled task.
// Isolated --profile or custom --data-dir gateways must return false so they direct-spawn
// themselves instead of stopping/restarting an unrelated default MultigravityGateway service.
func shouldAttachWindowsTaskInJobFallback(activeProfile string, isDefaultDataDir bool) bool {
	return strings.TrimSpace(activeProfile) == "" && isDefaultDataDir
}

// buildWindowsDeleteOnceTaskLines emits best-effort cleanup statements to remove a temporary
// one-shot restart task once a spawn-only helper completes.
func buildWindowsDeleteOnceTaskLines(onceTaskName string) string {
	name := strings.TrimSpace(onceTaskName)
	if name == "" {
		return ""
	}
	escOnce := escapePowerShellSingleQuoted(name)
	return fmt.Sprintf(
		"try { $svc = New-Object -ComObject Schedule.Service; $svc.Connect(); $svc.GetFolder('\\').DeleteTask(%s, 0) } catch { & schtasks.exe /delete /tn %s /f 2>&1 | Out-Null }\n",
		escOnce,
		escOnce,
	)
}

// buildWindowsNativeHelperLaunch formats the executable and argument string for launching
// `mgy.exe __self-restart-helper ...` directly (zero PowerShell). When wrapConhost is true
// and conhostPath is available, it wraps with `conhost.exe --headless` so interactive
// Session-1 launchers (Explorer ShellExecute / InteractiveToken Task Scheduler) never flash
// a console window.
func buildWindowsNativeHelperLaunch(target string, helperArgs []string, conhostPath string, wrapConhost bool) (exe string, argStr string, cmdLine string) {
	t := strings.TrimSpace(target)
	ch := strings.TrimSpace(conhostPath)
	if wrapConhost && ch != "" {
		wrapped := make([]string, 0, 2+len(helperArgs))
		wrapped = append(wrapped, "--headless", t)
		wrapped = append(wrapped, helperArgs...)
		argStr = service.FormatWindowsArgs(wrapped)
		return ch, argStr, service.QuoteWindowsArg(ch) + " " + argStr
	}
	argStr = service.FormatWindowsArgs(helperArgs)
	if argStr == "" {
		return t, "", service.QuoteWindowsArg(t)
	}
	return t, argStr, service.QuoteWindowsArg(t) + " " + argStr
}

// buildWindowsScriptStager emits a compact single-line (~230-char) PowerShell stager suitable
// for plain -Command execution (no -EncodedCommand, no -WindowStyle Hidden, no double quotes)
// that reads scriptPath as UTF-8, executes it in-memory (immune to ExecutionPolicy GPO
// restrictions and PowerShell 5.1 ANSI-vs-UTF-8 BOM parsing bugs), and unconditionally deletes
// scriptPath in a finally block.
// Keeping the ReadAllText call inline inside [scriptblock]::Create(...) also avoids triggering
// AV/HIPS heuristics under conhost.exe --headless, and keeps every WMI and one-shot Task
// Scheduler command line far below the Windows CreateProcessW 32,767-character hard limit.
func buildWindowsScriptStager(scriptPath string) string {
	return fmt.Sprintf(
		"$ErrorActionPreference='SilentlyContinue';$mgySp=%s;try{&([scriptblock]::Create([System.IO.File]::ReadAllText($mgySp,[System.Text.Encoding]::UTF8)))}finally{Remove-Item -LiteralPath $mgySp -Force -ErrorAction SilentlyContinue}",
		escapePowerShellSingleQuoted(strings.TrimSpace(scriptPath)),
	)
}

// writeWindowsRestartHelperScriptFile persists a self-restart helper PowerShell script as UTF-8
// inside preferredDir with owner-only permissions (including Windows owner-only DACL via securefile)
// and cleans up any stale leftover restart scripts older than winRestartScriptStaleMaxAge.
// Refuses to fall back to shared os.TempDir() so callers fall back to inline EncodedFallback instead.
func writeWindowsRestartHelperScriptFile(preferredDir, script string) (string, error) {
	dir := strings.TrimSpace(preferredDir)
	if dir == "" {
		return "", fmt.Errorf("restart helper script directory is required")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("create restart helper script dir: %w", err)
	}
	cleanupStaleWindowsRestartScripts(dir, time.Now())

	f, err := os.CreateTemp(dir, winRestartScriptFilePrefix+"*"+winRestartScriptFileSuffix)
	if err != nil {
		return "", fmt.Errorf("create restart helper script: %w", err)
	}
	path := f.Name()
	if _, err := f.WriteString(script); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return "", fmt.Errorf("write restart helper script: %w", err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return "", fmt.Errorf("sync restart helper script: %w", err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("close restart helper script: %w", err)
	}
	if err := securefile.Restrict(path); err != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("restrict restart helper script permissions: %w", err)
	}
	if abs, absErr := filepath.Abs(path); absErr == nil && abs != "" {
		path = abs
	}
	return path, nil
}

func isStaleWindowsRestartTempName(name string) bool {
	if strings.HasPrefix(name, winRestartScriptFilePrefix) && strings.HasSuffix(name, winRestartScriptFileSuffix) {
		return true
	}
	if strings.HasPrefix(name, winRestartReadyFilePrefix) && strings.HasSuffix(name, winRestartReadyFileSuffix) {
		return true
	}
	return false
}

func cleanupStaleWindowsRestartScripts(dir string, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !isStaleWindowsRestartTempName(name) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if now.Sub(info.ModTime()) > winRestartScriptStaleMaxAge {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
}

// createWindowsRestartReadyFile allocates a private empty readiness marker file inside
// preferredDir (falling back to os.TempDir()) so the launched restart helper can prove it
// survived AV/HIPS startup checks and began executing the staged script before the old
// gateway process exits.
func createWindowsRestartReadyFile(preferredDir string) (string, error) {
	dir := strings.TrimSpace(preferredDir)
	if dir == "" {
		return "", fmt.Errorf("restart ready marker directory is required")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("create restart ready marker dir: %w", err)
	}
	cleanupStaleWindowsRestartScripts(dir, time.Now())

	f, err := os.CreateTemp(dir, winRestartReadyFilePrefix+"*"+winRestartReadyFileSuffix)
	if err != nil {
		return "", fmt.Errorf("create restart ready marker: %w", err)
	}
	path := f.Name()
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("close restart ready marker: %w", err)
	}
	if err := securefile.Restrict(path); err != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("restrict restart ready marker permissions: %w", err)
	}
	if abs, absErr := filepath.Abs(path); absErr == nil && abs != "" {
		path = abs
	}
	return path, nil
}

// isWindowsRestartReadyMarkerSet reports whether the restart helper has written
// winHelperReadyMarker to readyPath.
func isWindowsRestartReadyMarkerSet(readyPath string) bool {
	p := strings.TrimSpace(readyPath)
	if p == "" {
		return false
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return false
	}
	return strings.Contains(string(raw), winHelperReadyMarker)
}

// waitForWindowsHelperReady polls until the launched restart helper writes winHelperReadyMarker
// to readyPath, exits prematurely (e.g., terminated by AV/HIPS before PowerShell engine
// initialization), or exceeds timeout. When readyPath is empty, readiness cannot be checked via
// file marker and it returns nil immediately.
func waitForWindowsHelperReady(
	readyPath string,
	timeout, pollInterval time.Duration,
	checkProcessExited func() (exited bool, exitCode uint32),
) error {
	p := strings.TrimSpace(readyPath)
	if p == "" {
		return nil
	}
	if isWindowsRestartReadyMarkerSet(p) {
		return nil
	}
	if timeout <= 0 {
		timeout = winHelperReadyTimeout
	}
	if pollInterval <= 0 {
		pollInterval = winHelperReadyPollInterval
	}
	deadline := time.Now().Add(timeout)
	for {
		if isWindowsRestartReadyMarkerSet(p) {
			return nil
		}
		if checkProcessExited != nil {
			if exited, exitCode := checkProcessExited(); exited {
				// Re-check readyPath once after observing exit to avoid racing with a
				// helper that wrote the marker and completed very quickly.
				if isWindowsRestartReadyMarkerSet(p) {
					return nil
				}
				if exitCode == ^uint32(0) {
					return fmt.Errorf("restart helper exited/terminated before signaling ready (pid already reaped)")
				}
				return fmt.Errorf("restart helper exited before signaling ready (exit_code=%d)", exitCode)
			}
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return fmt.Errorf("timed out after %s waiting for restart helper ready signal", timeout)
		}
		sleep := pollInterval
		if remaining < sleep {
			sleep = remaining
		}
		time.Sleep(sleep)
	}
}

// buildWindowsHelperReadyLines emits a best-effort statement that writes winHelperReadyMarker
// to readyPath immediately after the restart helper initializes, proving to the exiting gateway
// process that the helper survived AV/HIPS startup checks and entered the staged script.
func buildWindowsHelperReadyLines(readyPath string) string {
	p := strings.TrimSpace(readyPath)
	if p == "" {
		return ""
	}
	esc := escapePowerShellSingleQuoted(p)
	return fmt.Sprintf(
		"if (-not (Test-Path -LiteralPath %s)) { Write-MgyLog 'Ready marker already removed by parent; aborting stale helper'; exit 0 }\n"+
			"try { [System.IO.File]::WriteAllText(%s, %s, [System.Text.Encoding]::UTF8) } catch {}\n",
		esc,
		esc,
		escapePowerShellSingleQuoted(winHelperReadyMarker),
	)
}

// buildWindowsHelperLogLines emits a best-effort Write-MgyLog function that appends UTF-8
// diagnostic lines to logPath using FileShare.ReadWrite so it never contends with mgy.exe.
func buildWindowsHelperLogLines(logPath string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "$mgyLog = %s\n", escapePowerShellSingleQuoted(strings.TrimSpace(logPath)))
	sb.WriteString("function Write-MgyLog([string]$msg) {\n")
	sb.WriteString("  if ([string]::IsNullOrWhiteSpace($mgyLog)) { return }\n")
	sb.WriteString("  try {\n")
	sb.WriteString("    $line = (Get-Date).ToString('HH:mm:ss') + ' [SelfRestartHelper] ' + $msg + \"`r`n\"\n")
	sb.WriteString("    $bytes = [System.Text.Encoding]::UTF8.GetBytes($line)\n")
	sb.WriteString("    $fs = New-Object System.IO.FileStream($mgyLog, [System.IO.FileMode]::Append, [System.IO.FileAccess]::Write, [System.IO.FileShare]::ReadWrite)\n")
	sb.WriteString("    try { $fs.Write($bytes, 0, $bytes.Length) } finally { $fs.Dispose() }\n")
	sb.WriteString("  } catch {}\n")
	sb.WriteString("}\n")
	return sb.String()
}

// buildWindowsSpawnStartProcessLines emits PowerShell statements that launch target via
// .NET ProcessStartInfo (UseShellExecute=$false, CreateNoWindow=$true), invoking CreateProcessW
// directly without Explorer/ShellExecuteEx dependencies so it works reliably in both Session 0
// (WMI/S4U) and interactive Session 1 contexts.
func buildWindowsSpawnStartProcessLines(target string, args []string, workDir string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "$mgyExe = %s\n", escapePowerShellSingleQuoted(target))
	sb.WriteString("$mgyPsi = New-Object System.Diagnostics.ProcessStartInfo\n")
	sb.WriteString("$mgyPsi.FileName = $mgyExe\n")
	sb.WriteString("$mgyPsi.UseShellExecute = $false\n")
	sb.WriteString("$mgyPsi.CreateNoWindow = $true\n")
	if len(args) > 0 {
		fmt.Fprintf(&sb, "$mgyPsi.Arguments = %s\n", escapePowerShellSingleQuoted(service.FormatWindowsArgs(args)))
	}
	if wd := strings.TrimSpace(workDir); wd != "" {
		fmt.Fprintf(&sb, "$mgyWd = %s\n", escapePowerShellSingleQuoted(wd))
		sb.WriteString("if (Test-Path -LiteralPath $mgyWd) { $mgyPsi.WorkingDirectory = $mgyWd }\n")
	}
	sb.WriteString("try {\n")
	sb.WriteString("  $mgyProc = [System.Diagnostics.Process]::Start($mgyPsi)\n")
	sb.WriteString("  if ($null -ne $mgyProc) { Write-MgyLog ('Direct spawn started pid=' + $mgyProc.Id + ' exe=' + $mgyExe) } else { Write-MgyLog ('Direct spawn returned null for ' + $mgyExe) }\n")
	sb.WriteString("} catch {\n")
	sb.WriteString("  Write-MgyLog ('Direct spawn failed: ' + $_.Exception.Message)\n")
	sb.WriteString("}\n")
	return sb.String()
}

// buildWindowsTaskRestartHelperScript builds the detached PowerShell helper script that waits
// for the old gateway PID to exit, waits until Windows Task Scheduler transitions the task out
// of TASK_STATE_RUNNING (4) (calling Stop(0) if a lingering wrapper/child keeps it stuck) so
// MultipleInstancesPolicy=IgnoreNew will not drop the restart, triggers the scheduled task via
// COM (with schtasks fallback), falls back to Session-0-safe direct spawn if Task Scheduler
// restart fails (e.g. LeastPrivilege process cannot trigger an Admin-created task), logs key
// milestones and failures to logPath, and cleans up any temporary one-shot task.
func buildWindowsTaskRestartHelperScript(pid int, taskName, onceTaskName, fallbackTarget string, fallbackArgs []string, fallbackWorkDir, logPath, readyPath string) string {
	escTask := escapePowerShellSingleQuoted(taskName)
	var sb strings.Builder
	sb.WriteString("$ProgressPreference = 'SilentlyContinue'\n")
	sb.WriteString("$ErrorActionPreference = 'SilentlyContinue'\n")
	sb.WriteString(buildWindowsHelperLogLines(logPath))
	fmt.Fprintf(&sb, "Write-MgyLog ('Started helper pid=' + $PID + ' wait_pid=%d task=' + %s)\n", pid, escTask)
	sb.WriteString(buildWindowsHelperReadyLines(readyPath))
	if pid > 0 {
		fmt.Fprintf(&sb, "try { Wait-Process -Id %d -Timeout 20 -ErrorAction SilentlyContinue } catch {}\n", pid)
		fmt.Fprintf(&sb, "if (Get-Process -Id %d -ErrorAction SilentlyContinue) { Write-MgyLog 'Old process %d still alive after 20s wait' }\n", pid, pid)
	}
	sb.WriteString("$svc = $null\n")
	sb.WriteString("$folder = $null\n")
	sb.WriteString("$task = $null\n")
	sb.WriteString("try {\n")
	sb.WriteString("  $svc = New-Object -ComObject Schedule.Service\n")
	sb.WriteString("  $svc.Connect()\n")
	sb.WriteString("  $folder = $svc.GetFolder('\\')\n")
	fmt.Fprintf(&sb, "  $task = $folder.GetTask(%s)\n", escTask)
	sb.WriteString("} catch {\n")
	sb.WriteString("  Write-MgyLog ('Schedule.Service GetTask failed: ' + $_.Exception.Message)\n")
	sb.WriteString("}\n")
	sb.WriteString("if ($null -ne $task) {\n")
	sb.WriteString("  for ($i = 0; $i -lt 40; $i++) {\n")
	sb.WriteString("    if ([int]$task.State -ne 4) { break }\n")
	sb.WriteString("    Start-Sleep -Milliseconds 250\n")
	sb.WriteString("  }\n")
	sb.WriteString("  if ([int]$task.State -eq 4) {\n")
	sb.WriteString("    Write-MgyLog 'Task still Running after old PID exit; calling Stop(0)'\n")
	fmt.Fprintf(&sb, "    try { $task.Stop(0) } catch { & schtasks.exe /end /tn %s 2>&1 | Out-Null }\n", escTask)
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
	fmt.Fprintf(&sb, "      try { $task.Stop(0) } catch { & schtasks.exe /end /tn %s 2>&1 | Out-Null }\n", escTask)
	sb.WriteString("      Start-Sleep -Milliseconds 500\n")
	sb.WriteString("    }\n")
	sb.WriteString("    $rt = $null\n")
	sb.WriteString("    try { $rt = $task.Run($null) } catch { Write-MgyLog ('COM task.Run failed (try=' + $try + '): ' + $_.Exception.Message); $rt = $null }\n")
	sb.WriteString("    if ($null -ne $rt) {\n")
	sb.WriteString("      for ($w = 0; $w -lt 5; $w++) {\n")
	sb.WriteString("        Start-Sleep -Milliseconds 300\n")
	sb.WriteString("        if ([int]$task.State -eq 4) { $restarted = $true; break }\n")
	sb.WriteString("      }\n")
	sb.WriteString("      if ($restarted) { Write-MgyLog ('Task restarted via COM (try=' + $try + ')'); break }\n")
	sb.WriteString("      Write-MgyLog ('COM task.Run returned handle but task.State=' + [int]$task.State)\n")
	sb.WriteString("    }\n")
	fmt.Fprintf(&sb, "    $schOut = (& schtasks.exe /run /tn %s 2>&1 | Out-String).Trim()\n", escTask)
	sb.WriteString("    if ($LASTEXITCODE -eq 0) {\n")
	sb.WriteString("      for ($w = 0; $w -lt 5; $w++) {\n")
	sb.WriteString("        Start-Sleep -Milliseconds 300\n")
	sb.WriteString("        if ([int]$task.State -eq 4) { $restarted = $true; break }\n")
	sb.WriteString("      }\n")
	sb.WriteString("      if ($restarted) { Write-MgyLog ('Task restarted via schtasks (try=' + $try + ')'); break }\n")
	sb.WriteString("      Write-MgyLog ('schtasks /run exited 0 but task.State=' + [int]$task.State)\n")
	sb.WriteString("    } else {\n")
	sb.WriteString("      Write-MgyLog ('schtasks /run failed (try=' + $try + ' code=' + $LASTEXITCODE + '): ' + $schOut)\n")
	sb.WriteString("    }\n")
	sb.WriteString("    Start-Sleep -Milliseconds 600\n")
	sb.WriteString("  } else {\n")
	fmt.Fprintf(&sb, "    $schOut = (& schtasks.exe /run /tn %s 2>&1 | Out-String).Trim()\n", escTask)
	sb.WriteString("    if ($LASTEXITCODE -eq 0) { Write-MgyLog ('Task restarted via schtasks without COM (try=' + $try + ')'); $restarted = $true; break }\n")
	sb.WriteString("    Write-MgyLog ('schtasks /run failed without COM (try=' + $try + ' code=' + $LASTEXITCODE + '): ' + $schOut)\n")
	sb.WriteString("    Start-Sleep -Milliseconds 600\n")
	sb.WriteString("  }\n")
	sb.WriteString("}\n")
	if strings.TrimSpace(fallbackTarget) != "" {
		sb.WriteString("if (-not $restarted) {\n")
		sb.WriteString("  Write-MgyLog 'Scheduled task restart unsuccessful; falling back to direct spawn'\n")
		for _, line := range strings.Split(strings.TrimRight(buildWindowsSpawnStartProcessLines(strings.TrimSpace(fallbackTarget), fallbackArgs, fallbackWorkDir), "\n"), "\n") {
			sb.WriteString("  " + line + "\n")
		}
		sb.WriteString("}\n")
	} else {
		sb.WriteString("if (-not $restarted) { Write-MgyLog 'Scheduled task restart unsuccessful and no direct fallback configured' }\n")
	}
	if strings.TrimSpace(onceTaskName) != "" {
		escOnce := escapePowerShellSingleQuoted(strings.TrimSpace(onceTaskName))
		fmt.Fprintf(&sb, "if ($null -ne $folder) { try { $folder.DeleteTask(%s, 0) } catch { & schtasks.exe /delete /tn %s /f 2>&1 | Out-Null } } else { & schtasks.exe /delete /tn %s /f 2>&1 | Out-Null }\n", escOnce, escOnce, escOnce)
	}
	return sb.String()
}

// buildWindowsSpawnRestartHelperScript builds the detached PowerShell helper script used when
// mgy.exe is running standalone (or under zero-admin HKCU Run) rather than Windows Task Scheduler.
func buildWindowsSpawnRestartHelperScript(pid int, target string, args []string, workDir, logPath, readyPath string) string {
	var sb strings.Builder
	sb.WriteString("$ProgressPreference = 'SilentlyContinue'\n")
	sb.WriteString("$ErrorActionPreference = 'SilentlyContinue'\n")
	sb.WriteString(buildWindowsHelperLogLines(logPath))
	fmt.Fprintf(&sb, "Write-MgyLog ('Started spawn helper pid=' + $PID + ' wait_pid=%d')\n", pid)
	sb.WriteString(buildWindowsHelperReadyLines(readyPath))
	if pid > 0 {
		fmt.Fprintf(&sb, "try { Wait-Process -Id %d -Timeout 20 -ErrorAction SilentlyContinue } catch {}\n", pid)
	}
	sb.WriteString("Start-Sleep -Milliseconds 450\n")
	sb.WriteString(buildWindowsSpawnStartProcessLines(target, args, workDir))
	return sb.String()
}

// buildWindowsWMILaunchCommandScript builds a compact PowerShell script that invokes
// WMI Win32_Process.Create with ShowWindow=0 for an arbitrary command line.
// Note: Win32_ProcessStartup.CreateFlags intentionally omits CREATE_NO_WINDOW (0x08000000)
// because WMI rejects it with ReturnValue=21 (Invalid Parameter); ShowWindow=0 keeps it hidden.
func buildWindowsWMILaunchCommandScript(targetCmdLine, workDir string) string {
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
		escapePowerShellSingleQuoted(strings.TrimSpace(targetCmdLine)),
		cwdExpr,
		escapePowerShellSingleQuoted(winWMIResultPrefix),
	)
}

// buildWindowsWMILaunchScript builds a PowerShell script that invokes WMI Win32_Process.Create
// with ShowWindow=0 so the child helper is created by WmiPrvSE.exe outside any enclosing
// Windows Task Scheduler Job Object without passing -WindowStyle Hidden or -EncodedCommand.
func buildWindowsWMILaunchScript(helper windowsStagedHelper, workDir string) string {
	targetCmdLine := "powershell.exe " + buildWindowsHelperPowerShellArgs(helper)
	return buildWindowsWMILaunchCommandScript(targetCmdLine, workDir)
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
// one-shot scheduled task mirroring the main task's Principal (UserId, LogonType, RunLevel), or
// falling back to the current user's InteractiveToken if the main task is unreadable or S4U
// registration is denied. Stores $psArgs in a single variable so the outer encoded command stays
// compact and never approaches the Windows CreateProcessW 32,767-character limit.
func buildWindowsOneShotTaskScript(taskName, onceTaskName string, helper windowsStagedHelper, conhostPath string) string {
	psArgs := buildWindowsHelperPowerShellArgs(helper)
	var sb strings.Builder
	sb.WriteString("$ProgressPreference = 'SilentlyContinue'\n")
	sb.WriteString("$ErrorActionPreference = 'Stop'\n")
	fmt.Fprintf(&sb, "$psArgs = %s\n", escapePowerShellSingleQuoted(psArgs))
	sb.WriteString("$svc = New-Object -ComObject Schedule.Service\n")
	sb.WriteString("$svc.Connect()\n")
	sb.WriteString("$folder = $svc.GetFolder('\\')\n")
	sb.WriteString("$orig = $null\n")
	fmt.Fprintf(&sb, "try { $orig = $folder.GetTask(%s) } catch { $orig = $null }\n", escapePowerShellSingleQuoted(taskName))
	sb.WriteString("$td = $svc.NewTask(0)\n")
	sb.WriteString("$td.Settings.Enabled = $true\n")
	sb.WriteString("$td.Settings.Hidden = $true\n")
	sb.WriteString("$td.Settings.DeleteExpiredTaskAfter = 'PT1M'\n")
	sb.WriteString("$td.Settings.ExecutionTimeLimit = 'PT0S'\n")
	sb.WriteString("$td.Settings.DisallowStartIfOnBatteries = $false\n")
	sb.WriteString("$td.Settings.StopIfGoingOnBatteries = $false\n")
	sb.WriteString("$td.Settings.StartWhenAvailable = $true\n")
	sb.WriteString("if ($null -ne $orig) {\n")
	sb.WriteString("  $td.Principal.UserId = $orig.Definition.Principal.UserId\n")
	sb.WriteString("  $td.Principal.LogonType = $orig.Definition.Principal.LogonType\n")
	sb.WriteString("  $td.Principal.RunLevel = $orig.Definition.Principal.RunLevel\n")
	sb.WriteString("} else {\n")
	sb.WriteString("  $td.Principal.UserId = [System.Security.Principal.WindowsIdentity]::GetCurrent().Name\n")
	sb.WriteString("  $td.Principal.LogonType = 3\n")
	sb.WriteString("  $td.Principal.RunLevel = 0\n")
	sb.WriteString("}\n")
	sb.WriteString("$tr = $td.Triggers.Create(1)\n")
	sb.WriteString("$start = (Get-Date).AddSeconds(2)\n")
	sb.WriteString("$tr.StartBoundary = $start.ToString('yyyy-MM-ddTHH:mm:ss')\n")
	sb.WriteString("$tr.EndBoundary = $start.AddSeconds(90).ToString('yyyy-MM-ddTHH:mm:ss')\n")
	sb.WriteString("$act = $td.Actions.Create(0)\n")
	if ch := strings.TrimSpace(conhostPath); ch != "" {
		fmt.Fprintf(&sb, "$conhost = %s\n", escapePowerShellSingleQuoted(ch))
		sb.WriteString("if ([int]$td.Principal.LogonType -eq 3 -and (Test-Path -LiteralPath $conhost)) {\n")
		sb.WriteString("  $act.Path = $conhost\n")
		sb.WriteString("  $act.Arguments = '--headless powershell.exe ' + $psArgs\n")
		sb.WriteString("} else {\n")
		sb.WriteString("  $act.Path = 'powershell.exe'\n")
		sb.WriteString("  $act.Arguments = $psArgs\n")
		sb.WriteString("}\n")
	} else {
		sb.WriteString("$act.Path = 'powershell.exe'\n")
		sb.WriteString("$act.Arguments = $psArgs\n")
	}
	sb.WriteString("try {\n")
	fmt.Fprintf(&sb, "  $folder.RegisterTaskDefinition(%s, $td, 6, $null, $null, $td.Principal.LogonType) | Out-Null\n", escapePowerShellSingleQuoted(onceTaskName))
	sb.WriteString("} catch {\n")
	// Non-elevated LeastPrivilege processes cannot mirror S4U (LogonType=2), HighestAvailable
	// (RunLevel=1), or a foreign/mismatched UserId when registering a temporary one-shot task.
	// Always fall back to the current user's InteractiveToken (LogonType=3, RunLevel=0) unless
	// the initial attempt already used those exact settings.
	sb.WriteString("  $curUser = [System.Security.Principal.WindowsIdentity]::GetCurrent().Name\n")
	sb.WriteString("  if ([int]$td.Principal.LogonType -ne 3 -or [int]$td.Principal.RunLevel -ne 0 -or $td.Principal.UserId -ne $curUser) {\n")
	sb.WriteString("    $td.Principal.UserId = $curUser\n")
	sb.WriteString("    $td.Principal.LogonType = 3\n")
	sb.WriteString("    $td.Principal.RunLevel = 0\n")
	if ch := strings.TrimSpace(conhostPath); ch != "" {
		sb.WriteString("    if (Test-Path -LiteralPath $conhost) {\n")
		sb.WriteString("      $act.Path = $conhost\n")
		sb.WriteString("      $act.Arguments = '--headless powershell.exe ' + $psArgs\n")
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

// buildWindowsOneShotNativeTaskScript registers a short-lived one-shot scheduled task that
// executes the native Go binary (`mgy.exe __self-restart-helper ...`) directly with zero
// PowerShell helper payload, mirroring the main task's Principal with a safe fallback to
// current-user InteractiveToken + LeastPrivilege.
func buildWindowsOneShotNativeTaskScript(taskName, onceTaskName, target string, helperArgs []string, conhostPath string) string {
	directArgs := service.FormatWindowsArgs(helperArgs)
	wrappedTokens := make([]string, 0, 2+len(helperArgs))
	wrappedTokens = append(wrappedTokens, "--headless", strings.TrimSpace(target))
	wrappedTokens = append(wrappedTokens, helperArgs...)
	conhostArgs := service.FormatWindowsArgs(wrappedTokens)

	var sb strings.Builder
	sb.WriteString("$ProgressPreference = 'SilentlyContinue'\n")
	sb.WriteString("$ErrorActionPreference = 'Stop'\n")
	fmt.Fprintf(&sb, "$mgyExe = %s\n", escapePowerShellSingleQuoted(strings.TrimSpace(target)))
	fmt.Fprintf(&sb, "$directArgs = %s\n", escapePowerShellSingleQuoted(directArgs))
	fmt.Fprintf(&sb, "$conhostArgs = %s\n", escapePowerShellSingleQuoted(conhostArgs))
	sb.WriteString("$svc = New-Object -ComObject Schedule.Service\n")
	sb.WriteString("$svc.Connect()\n")
	sb.WriteString("$folder = $svc.GetFolder('\\')\n")
	sb.WriteString("$orig = $null\n")
	fmt.Fprintf(&sb, "try { $orig = $folder.GetTask(%s) } catch { $orig = $null }\n", escapePowerShellSingleQuoted(taskName))
	sb.WriteString("$td = $svc.NewTask(0)\n")
	sb.WriteString("$td.Settings.Enabled = $true\n")
	sb.WriteString("$td.Settings.Hidden = $true\n")
	sb.WriteString("$td.Settings.DeleteExpiredTaskAfter = 'PT1M'\n")
	sb.WriteString("$td.Settings.ExecutionTimeLimit = 'PT0S'\n")
	sb.WriteString("$td.Settings.DisallowStartIfOnBatteries = $false\n")
	sb.WriteString("$td.Settings.StopIfGoingOnBatteries = $false\n")
	sb.WriteString("$td.Settings.StartWhenAvailable = $true\n")
	sb.WriteString("$curUser = [System.Security.Principal.WindowsIdentity]::GetCurrent().Name\n")
	sb.WriteString("if ($null -ne $orig) {\n")
	sb.WriteString("  $td.Principal.UserId = $orig.Definition.Principal.UserId\n")
	sb.WriteString("  $td.Principal.LogonType = $orig.Definition.Principal.LogonType\n")
	sb.WriteString("  $td.Principal.RunLevel = $orig.Definition.Principal.RunLevel\n")
	sb.WriteString("} else {\n")
	sb.WriteString("  $td.Principal.UserId = $curUser\n")
	sb.WriteString("  $td.Principal.LogonType = 3\n")
	sb.WriteString("  $td.Principal.RunLevel = 0\n")
	sb.WriteString("}\n")
	sb.WriteString("$tr = $td.Triggers.Create(1)\n")
	sb.WriteString("$start = (Get-Date).AddSeconds(2)\n")
	sb.WriteString("$tr.StartBoundary = $start.ToString('yyyy-MM-ddTHH:mm:ss')\n")
	sb.WriteString("$tr.EndBoundary = $start.AddSeconds(90).ToString('yyyy-MM-ddTHH:mm:ss')\n")
	sb.WriteString("$act = $td.Actions.Create(0)\n")
	if ch := strings.TrimSpace(conhostPath); ch != "" {
		fmt.Fprintf(&sb, "$conhost = %s\n", escapePowerShellSingleQuoted(ch))
		sb.WriteString("if ([int]$td.Principal.LogonType -eq 3 -and (Test-Path -LiteralPath $conhost)) {\n")
		sb.WriteString("  $act.Path = $conhost\n")
		sb.WriteString("  $act.Arguments = $conhostArgs\n")
		sb.WriteString("} else {\n")
		sb.WriteString("  $act.Path = $mgyExe\n")
		sb.WriteString("  $act.Arguments = $directArgs\n")
		sb.WriteString("}\n")
	} else {
		sb.WriteString("$act.Path = $mgyExe\n")
		sb.WriteString("$act.Arguments = $directArgs\n")
	}
	sb.WriteString("try {\n")
	fmt.Fprintf(&sb, "  $folder.RegisterTaskDefinition(%s, $td, 6, $null, $null, $td.Principal.LogonType) | Out-Null\n", escapePowerShellSingleQuoted(onceTaskName))
	sb.WriteString("} catch {\n")
	sb.WriteString("  if ([int]$td.Principal.LogonType -ne 3 -or [int]$td.Principal.RunLevel -ne 0 -or $td.Principal.UserId -ne $curUser) {\n")
	sb.WriteString("    $td.Principal.UserId = $curUser\n")
	sb.WriteString("    $td.Principal.LogonType = 3\n")
	sb.WriteString("    $td.Principal.RunLevel = 0\n")
	if ch := strings.TrimSpace(conhostPath); ch != "" {
		sb.WriteString("    if (Test-Path -LiteralPath $conhost) {\n")
		sb.WriteString("      $act.Path = $conhost\n")
		sb.WriteString("      $act.Arguments = $conhostArgs\n")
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
