package service

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf16"

	"antigravity-mobile/internal/securefile"
)

const (
	// WindowsBackendTaskScheduler identifies the Windows Task Scheduler service backend.
	WindowsBackendTaskScheduler = "Windows Task Scheduler"
	// WindowsBackendHKCURun identifies the zero-admin HKCU Run fallback service backend.
	WindowsBackendHKCURun = "Windows Startup Registry (HKCU Run)"

	// DefaultWindowsRunRegSubKey is the per-user startup registry subkey under HKEY_CURRENT_USER.
	DefaultWindowsRunRegSubKey = `Software\Microsoft\Windows\CurrentVersion\Run`
	// DefaultWindowsRunRegKey is the human-readable HKCU Run registry key path.
	DefaultWindowsRunRegKey = `HKCU\` + DefaultWindowsRunRegSubKey
	// WindowsUserServiceSpecFile persists normalized launch metadata for HKCU Run fallback mode.
	WindowsUserServiceSpecFile = "windows-user-service.json"
)

// WindowsUserServiceSpec stores normalized launch metadata for zero-admin HKCU Run fallback mode.
type WindowsUserServiceSpec struct {
	Backend     string   `json:"backend"`
	Name        string   `json:"name"`
	BinaryPath  string   `json:"binary_path"`
	Args        []string `json:"args"`
	DataDir     string   `json:"data_dir"`
	LogPath     string   `json:"log_path"`
	ConhostPath string   `json:"conhost_path,omitempty"`
	CommandLine string   `json:"command_line"`
}

// BuildWindowsRunCommandLine formats the HKCU Run command line (optionally wrapped with conhost --headless).
func BuildWindowsRunCommandLine(cfg InstallConfig, conhostPath string) (string, []string, error) {
	norm, err := NormalizeInstallConfig(cfg)
	if err != nil {
		return "", nil, err
	}
	svcArgs, err := BuildServiceArgs(norm, true)
	if err != nil {
		return "", nil, err
	}

	conhost := strings.TrimSpace(conhostPath)
	if conhost != "" {
		if containsUnsafeControl(conhost) {
			return "", nil, fmt.Errorf("conhost path contains invalid control characters")
		}
		wrapped := make([]string, 0, 2+len(svcArgs))
		wrapped = append(wrapped, conhost, "--headless", norm.BinaryPath)
		wrapped = append(wrapped, svcArgs...)
		return FormatWindowsArgs(wrapped), svcArgs, nil
	}

	direct := make([]string, 0, 1+len(svcArgs))
	direct = append(direct, norm.BinaryPath)
	direct = append(direct, svcArgs...)
	return FormatWindowsArgs(direct), svcArgs, nil
}

// WindowsUserServiceSpecPath returns the sidecar metadata path for zero-admin HKCU Run mode.
func WindowsUserServiceSpecPath(dataDir string) string {
	return filepath.Join(dataDir, WindowsUserServiceSpecFile)
}

// SaveWindowsUserServiceSpec persists zero-admin HKCU Run launch metadata under dataDir.
func SaveWindowsUserServiceSpec(dataDir string, spec WindowsUserServiceSpec) error {
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	raw, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal windows user service spec: %w", err)
	}
	raw = append(raw, '\n')
	if err := securefile.WriteFileAtomic(WindowsUserServiceSpecPath(dataDir), raw); err != nil {
		return fmt.Errorf("write windows user service spec: %w", err)
	}
	return nil
}

// LoadWindowsUserServiceSpec loads persisted zero-admin HKCU Run launch metadata.
func LoadWindowsUserServiceSpec(dataDir string) (WindowsUserServiceSpec, error) {
	raw, err := os.ReadFile(WindowsUserServiceSpecPath(dataDir))
	if err != nil {
		return WindowsUserServiceSpec{}, err
	}
	var spec WindowsUserServiceSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return WindowsUserServiceSpec{}, fmt.Errorf("parse windows user service spec: %w", err)
	}
	return spec, nil
}

// RemoveWindowsUserServiceSpec deletes the HKCU Run sidecar metadata if present.
func RemoveWindowsUserServiceSpec(dataDir string) error {
	err := os.Remove(WindowsUserServiceSpecPath(dataDir))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// ParseWindowsRunQueryOutput extracts a named REG_SZ/REG_EXPAND_SZ value from `reg query` output.
func ParseWindowsRunQueryOutput(output, valueName string) (string, bool) {
	target := strings.TrimSpace(valueName)
	if target == "" {
		return "", false
	}
	for _, rawLine := range strings.Split(output, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(rawLine, "\r"))
		if line == "" {
			continue
		}
		if len(line) <= len(target) || !strings.EqualFold(line[:len(target)], target) {
			continue
		}
		rest := line[len(target):]
		if rest == "" || (rest[0] != ' ' && rest[0] != '\t') {
			continue
		}
		rest = strings.TrimLeft(rest, " \t")
		for _, regType := range []string{"REG_SZ", "REG_EXPAND_SZ"} {
			if len(rest) >= len(regType) && strings.EqualFold(rest[:len(regType)], regType) {
				val := rest[len(regType):]
				if val == "" || val[0] == ' ' || val[0] == '\t' {
					val = strings.TrimSpace(val)
					if val != "" {
						return val, true
					}
				}
			}
		}
	}
	return "", false
}

// WindowsTaskSpec controls Windows Task Scheduler principal and launch parameters.
type WindowsTaskSpec struct {
	UserID         string // e.g. "DESKTOP\\Alice"
	LogonOnly      bool   // true => InteractiveToken + LogonTrigger (+ conhost --headless); false => S4U + BootTrigger + LogonTrigger
	ConhostPath    string // optional C:\Windows\System32\conhost.exe for headless InteractiveToken launch
	LeastPrivilege bool   // enforced to LeastPrivilege in RenderWindowsTaskXML to prevent UAC elevation of user-writable binaries
}

// ResolveWindowsTaskLogonOnly determines whether a Windows Task Scheduler task should
// use InteractiveToken + AtLogOn (true, Session 1) instead of S4U + BootTrigger (false, Session 0).
//
// Desktop gateway modes (run, node, and non-headless hub) default to InteractiveToken
// even when installed with Administrator privileges, because S4U runs in Windows Session 0
// where Windows Session 0 Isolation blocks Antigravity desktop relaunch (account switch / remote wake).
// Pre-logon S4U is used only for headless hub mode (-mode hub -headless) or explicit opt-in (-s4u).
func ResolveWindowsTaskLogonOnly(cfg InstallConfig, elevated bool) bool {
	if !elevated {
		return true
	}
	if cfg.WindowsLogonOnly {
		return true
	}
	if cfg.WindowsBootS4U {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(cfg.Mode), "hub") && cfg.Headless {
		return false
	}
	return true
}

// IsWindowsNonHeadlessS4UTask reports whether a registered Windows Task Scheduler task runs
// a non-headless gateway with LogonType=S4U (Windows Session 0), which blocks desktop GUI
// relaunch during account switching and remote wake.
func IsWindowsNonHeadlessS4UTask(meta WindowsTaskMetadata) bool {
	if !strings.EqualFold(strings.TrimSpace(meta.LogonType), "S4U") {
		return false
	}
	for _, tok := range strings.Fields(meta.Arguments) {
		lower := strings.ToLower(strings.TrimSpace(tok))
		if lower == "-headless" || lower == "--headless" || lower == "-headless=true" || lower == "--headless=true" || lower == "-headless=1" || lower == "--headless=1" {
			return false
		}
	}
	return true
}

// QuoteWindowsArg quotes an argument following Windows CommandLineToArgvW rules.
func QuoteWindowsArg(arg string) string {
	if arg == "" {
		return `""`
	}
	if !strings.ContainsAny(arg, " \t\"") {
		return arg
	}
	var sb strings.Builder
	sb.WriteByte('"')
	backslashes := 0
	for i := 0; i < len(arg); i++ {
		c := arg[i]
		if c == '\\' {
			backslashes++
			continue
		}
		if c == '"' {
			for j := 0; j < backslashes*2+1; j++ {
				sb.WriteByte('\\')
			}
			sb.WriteByte('"')
			backslashes = 0
			continue
		}
		for j := 0; j < backslashes; j++ {
			sb.WriteByte('\\')
		}
		backslashes = 0
		sb.WriteByte(c)
	}
	for j := 0; j < backslashes*2; j++ {
		sb.WriteByte('\\')
	}
	sb.WriteByte('"')
	return sb.String()
}

// FormatWindowsArgs joins argv tokens into a single CommandLineToArgvW-safe argument string.
func FormatWindowsArgs(args []string) string {
	if len(args) == 0 {
		return ""
	}
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = QuoteWindowsArg(a)
	}
	return strings.Join(quoted, " ")
}

// RenderWindowsTaskXML builds a Task Scheduler 1.2 XML definition for schtasks /Create /XML.
func RenderWindowsTaskXML(cfg InstallConfig, spec WindowsTaskSpec) (string, error) {
	norm, err := NormalizeInstallConfig(cfg)
	if err != nil {
		return "", err
	}
	userID := strings.TrimSpace(spec.UserID)
	if userID == "" {
		return "", fmt.Errorf("windows user ID is required")
	}
	if containsUnsafeControl(userID) {
		return "", fmt.Errorf("windows user ID contains invalid control characters")
	}

	// Pass -log-file directly to mgy.exe so Task Scheduler can run mgy.exe with no shell wrapper
	// while still persisting rotating UTF-8 logs to ~/.multigravity/logs/service.log.
	svcArgs, err := BuildServiceArgs(norm, true)
	if err != nil {
		return "", err
	}

	execCmd := norm.BinaryPath
	execArgs := FormatWindowsArgs(svcArgs)
	if spec.LogonOnly && strings.TrimSpace(spec.ConhostPath) != "" {
		execCmd = strings.TrimSpace(spec.ConhostPath)
		wrapped := make([]string, 0, 2+len(svcArgs))
		wrapped = append(wrapped, "--headless", norm.BinaryPath)
		wrapped = append(wrapped, svcArgs...)
		execArgs = FormatWindowsArgs(wrapped)
	}

	logonType := "S4U"
	if spec.LogonOnly {
		logonType = "InteractiveToken"
	}
	// SEC: Always run scheduled tasks as LeastPrivilege so a user-writable binary
	// (e.g. %USERPROFILE%\.local\bin\mgy.exe) can never execute with HighestAvailable elevation.
	runLevel := "LeastPrivilege"

	escUser, err := xmlEscape(userID)
	if err != nil {
		return "", err
	}
	escCmd, err := xmlEscape(execCmd)
	if err != nil {
		return "", err
	}
	escArgs, err := xmlEscape(execArgs)
	if err != nil {
		return "", err
	}
	escWorkDir, err := xmlEscape(norm.DataDir)
	if err != nil {
		return "", err
	}

	var triggers strings.Builder
	if !spec.LogonOnly {
		triggers.WriteString("    <BootTrigger>\n      <Enabled>true</Enabled>\n    </BootTrigger>\n")
	}
	triggers.WriteString("    <LogonTrigger>\n      <Enabled>true</Enabled>\n      <UserId>")
	triggers.WriteString(escUser)
	triggers.WriteString("</UserId>\n    </LogonTrigger>\n")

	xmlDoc := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo>
    <Description>Multigravity (mgy) Gateway Auto-Start Background Service</Description>
  </RegistrationInfo>
  <Triggers>
%s  </Triggers>
  <Principals>
    <Principal id="Author">
      <UserId>%s</UserId>
      <LogonType>%s</LogonType>
      <RunLevel>%s</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <AllowHardTerminate>true</AllowHardTerminate>
    <StartWhenAvailable>true</StartWhenAvailable>
    <RunOnlyIfNetworkAvailable>false</RunOnlyIfNetworkAvailable>
    <IdleSettings>
      <StopOnIdleEnd>false</StopOnIdleEnd>
      <RestartOnIdle>false</RestartOnIdle>
    </IdleSettings>
    <AllowStartOnDemand>true</AllowStartOnDemand>
    <Enabled>true</Enabled>
    <Hidden>true</Hidden>
    <RunOnlyIfIdle>false</RunOnlyIfIdle>
    <WakeToRun>false</WakeToRun>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <Priority>7</Priority>
    <RestartOnFailure>
      <Interval>PT1M</Interval>
      <Count>999</Count>
    </RestartOnFailure>
  </Settings>
  <Actions Context="Author">
    <Exec>
      <Command>%s</Command>
      <Arguments>%s</Arguments>
      <WorkingDirectory>%s</WorkingDirectory>
    </Exec>
  </Actions>
</Task>
`, triggers.String(), escUser, logonType, runLevel, escCmd, escArgs, escWorkDir)

	return xmlDoc, nil
}

// EncodeUTF16LEWithBOM converts a UTF-8 string to UTF-16 LE with BOM and CRLF line endings,
// matching the exact format expected by Windows schtasks.exe /Create /XML across all locales.
func EncodeUTF16LEWithBOM(s string) []byte {
	normalized := strings.ReplaceAll(s, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\n", "\r\n")
	units := utf16.Encode([]rune(normalized))
	out := make([]byte, 2+len(units)*2)
	out[0] = 0xFF
	out[1] = 0xFE
	for i, u := range units {
		binary.LittleEndian.PutUint16(out[2+i*2:], u)
	}
	return out
}

// WindowsTaskMetadata holds locale-independent fields parsed from schtasks /Query /XML output.
type WindowsTaskMetadata struct {
	Command          string
	Arguments        string
	WorkingDirectory string
	LogonType        string
	RunLevel         string
	HasBootTrigger   bool
	HasLogonTrigger  bool
}

// DecodeUTF16OrUTF8 decodes UTF-16 LE/BE (with BOM) or UTF-8 bytes into a Go string.
func DecodeUTF16OrUTF8(raw []byte) string {
	if len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xFE {
		body := raw[2:]
		units := make([]uint16, len(body)/2)
		for i := range units {
			units[i] = binary.LittleEndian.Uint16(body[i*2:])
		}
		return string(utf16.Decode(units))
	}
	if len(raw) >= 2 && raw[0] == 0xFE && raw[1] == 0xFF {
		body := raw[2:]
		units := make([]uint16, len(body)/2)
		for i := range units {
			units[i] = binary.BigEndian.Uint16(body[i*2:])
		}
		return string(utf16.Decode(units))
	}
	// Strip UTF-8 BOM if present.
	if len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF {
		raw = raw[3:]
	}
	return string(raw)
}

// ParseWindowsTaskXMLMetadata parses Task Scheduler XML returned by schtasks /Query /XML.
func ParseWindowsTaskXMLMetadata(raw []byte) (WindowsTaskMetadata, error) {
	text := DecodeUTF16OrUTF8(raw)
	// encoding/xml rejects encoding="UTF-16" when fed UTF-8 string bytes; normalize header before decoding.
	text = strings.Replace(text, `encoding="UTF-16"`, `encoding="UTF-8"`, 1)
	text = strings.Replace(text, `encoding="utf-16"`, `encoding="UTF-8"`, 1)

	var doc struct {
		Triggers struct {
			BootTrigger  []struct{} `xml:"BootTrigger"`
			LogonTrigger []struct{} `xml:"LogonTrigger"`
		} `xml:"Triggers"`
		Principals struct {
			Principal []struct {
				LogonType string `xml:"LogonType"`
				RunLevel  string `xml:"RunLevel"`
			} `xml:"Principal"`
		} `xml:"Principals"`
		Actions struct {
			Exec []struct {
				Command          string `xml:"Command"`
				Arguments        string `xml:"Arguments"`
				WorkingDirectory string `xml:"WorkingDirectory"`
			} `xml:"Exec"`
		} `xml:"Actions"`
	}
	if err := xml.Unmarshal([]byte(text), &doc); err != nil {
		return WindowsTaskMetadata{}, err
	}
	var meta WindowsTaskMetadata
	meta.HasBootTrigger = len(doc.Triggers.BootTrigger) > 0
	meta.HasLogonTrigger = len(doc.Triggers.LogonTrigger) > 0
	if len(doc.Principals.Principal) > 0 {
		meta.LogonType = strings.TrimSpace(doc.Principals.Principal[0].LogonType)
		meta.RunLevel = strings.TrimSpace(doc.Principals.Principal[0].RunLevel)
	}
	if len(doc.Actions.Exec) > 0 {
		meta.Command = strings.TrimSpace(doc.Actions.Exec[0].Command)
		meta.Arguments = strings.TrimSpace(doc.Actions.Exec[0].Arguments)
		meta.WorkingDirectory = strings.TrimSpace(doc.Actions.Exec[0].WorkingDirectory)
	}
	return meta, nil
}

// EncodePowerShellCommand encodes a PowerShell script as UTF-16LE Base64 for -EncodedCommand.
func EncodePowerShellCommand(script string) string {
	units := utf16.Encode([]rune(script))
	raw := make([]byte, len(units)*2)
	for i, u := range units {
		binary.LittleEndian.PutUint16(raw[i*2:], u)
	}
	return base64.StdEncoding.EncodeToString(raw)
}

// escapePowerShellSingleQuoteContent doubles both ASCII and Unicode single-quote delimiters
// (U+2018, U+2019, U+201A, U+201B) that Windows PowerShell 5.1 / 7 treat identically to `'`.
func escapePowerShellSingleQuoteContent(raw string) string {
	s := strings.TrimSpace(raw)
	for _, q := range []string{"'", "\u2018", "\u2019", "\u201a", "\u201b"} {
		s = strings.ReplaceAll(s, q, q+q)
	}
	return s
}

// BuildWindowsTaskGrantUserExecuteACLScript builds a PowerShell script that grants only
// Read & Execute (0x1200A9 = FILE_GENERIC_READ | FILE_GENERIC_EXECUTE, no Write/Modify) on
// the registered scheduled task to userID's exact Windows SID. This allows a non-elevated
// LeastPrivilege mgy.exe service process to query and restart its own Admin-registered task
// during remote self-update without relaxing RunLevel=LeastPrivilege.
//
// Windows Task Scheduler commonly stores task DACLs in non-canonical order (inherited ACEs
// preceding explicit ACEs), causing .NET DiscretionaryAcl.AddAccess to throw
// InvalidOperationException unless the DACL is canonicalized first.
func BuildWindowsTaskGrantUserExecuteACLScript(taskName, userID string) string {
	escTask := escapePowerShellSingleQuoteContent(taskName)
	escUser := escapePowerShellSingleQuoteContent(userID)
	return fmt.Sprintf(
		"$ProgressPreference = 'SilentlyContinue'\n"+
			"$ErrorActionPreference = 'Stop'\n"+
			"$svc = New-Object -ComObject Schedule.Service\n"+
			"$svc.Connect()\n"+
			"$task = $svc.GetFolder('\\').GetTask('%s')\n"+
			"$sid = (New-Object System.Security.Principal.NTAccount('%s')).Translate([System.Security.Principal.SecurityIdentifier])\n"+
			"$sddl = $task.GetSecurityDescriptor(0x4)\n"+
			"$sd = New-Object System.Security.AccessControl.CommonSecurityDescriptor($false, $false, $sddl)\n"+
			"if (-not $sd.DiscretionaryAcl.IsCanonical) {\n"+
			"  $raw = New-Object System.Security.AccessControl.RawAcl($sd.DiscretionaryAcl.Revision, $sd.DiscretionaryAcl.Count)\n"+
			"  $exp = @(); $inh = @()\n"+
			"  foreach ($ace in $sd.DiscretionaryAcl) {\n"+
			"    if ($ace.IsInherited) { $inh += $ace } else { $exp += $ace }\n"+
			"  }\n"+
			"  $denyTypes = @([System.Security.AccessControl.AceType]::AccessDenied, [System.Security.AccessControl.AceType]::AccessDeniedObject, [System.Security.AccessControl.AceType]::AccessDeniedCallback, [System.Security.AccessControl.AceType]::AccessDeniedCallbackObject)\n"+
			"  $allowTypes = @([System.Security.AccessControl.AceType]::AccessAllowed, [System.Security.AccessControl.AceType]::AccessAllowedObject, [System.Security.AccessControl.AceType]::AccessAllowedCallback, [System.Security.AccessControl.AceType]::AccessAllowedCallbackObject)\n"+
			"  foreach ($grp in @($exp, $inh)) {\n"+
			"    foreach ($a in $grp) { if ($denyTypes -contains $a.AceType) { $raw.InsertAce($raw.Count, $a) } }\n"+
			"    foreach ($a in $grp) { if ($allowTypes -contains $a.AceType) { $raw.InsertAce($raw.Count, $a) } }\n"+
			"    foreach ($a in $grp) { if (($denyTypes -notcontains $a.AceType) -and ($allowTypes -notcontains $a.AceType)) { $raw.InsertAce($raw.Count, $a) } }\n"+
			"  }\n"+
			"  $sd.DiscretionaryAcl = New-Object System.Security.AccessControl.DiscretionaryAcl($false, $false, $raw)\n"+
			"}\n"+
			"$sd.DiscretionaryAcl.AddAccess([System.Security.AccessControl.AccessControlType]::Allow, $sid, 0x1200A9, [System.Security.AccessControl.InheritanceFlags]::None, [System.Security.AccessControl.PropagationFlags]::None)\n"+
			"$newSddl = $sd.GetSddlForm([System.Security.AccessControl.AccessControlSections]::Access)\n"+
			"$task.SetSecurityDescriptor($newSddl, 0)\n"+
			"Write-Output 'MGY_ACL_OK'\n",
		escTask,
		escUser,
	)
}

// BuildWindowsTaskStateCOMScript builds a lightweight locale-independent PowerShell script
// that queries the Task Scheduler 2.0 COM object (Schedule.Service) directly without loading
// the heavy ScheduledTasks CIM module. It outputs either the numeric TASK_STATE (0..4),
// "ACCESS_DENIED" on E_ACCESSDENIED (0x80070005), or "NOT_FOUND" when the task is absent
// so callers can avoid slow fallback retries for genuinely missing tasks.
func BuildWindowsTaskStateCOMScript(taskName string) string {
	escaped := escapePowerShellSingleQuoteContent(taskName)
	return fmt.Sprintf(
		"$ProgressPreference = 'SilentlyContinue'\n"+
			"$svc = New-Object -ComObject Schedule.Service\n"+
			"$svc.Connect()\n"+
			"$folder = $svc.GetFolder('\\')\n"+
			"try {\n"+
			"  $task = $folder.GetTask('%s')\n"+
			"  Write-Output ([int]$task.State)\n"+
			"} catch {\n"+
			"  $hr = $_.Exception.HResult\n"+
			"  if ($hr -eq -2147024891 -or $_.Exception.Message -match '0x80070005') {\n"+
			"    Write-Output 'ACCESS_DENIED'\n"+
			"  } else {\n"+
			"    Write-Output 'NOT_FOUND'\n"+
			"  }\n"+
			"}\n",
		escaped,
	)
}

// IsWindowsTaskAccessDenied reports whether schtasks/Task Scheduler COM output indicates
// an existing elevated scheduled task denied read/query access to the current non-admin user.
func IsWindowsTaskAccessDenied(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if lower == "" {
		return false
	}
	for _, needle := range []string{
		"access_denied",
		"0x80070005",
		"access is denied",
		"拒绝访问",
		"存取被拒",
		"アクセスが拒否されました",
		"액세스가 거부",
		"zugriff verweigert",
		"accès refusé",
		"acceso denegado",
		"отказано в доступе",
	} {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
}

// ParseWindowsTaskStateOutput maps a Task Scheduler COM TASK_STATE integer (0..4),
// "NOT_FOUND", or Get-ScheduledTask enum name into a canonical English state string
// and running flag. When the task is explicitly missing ("NOT_FOUND"), state is ""
// and ok is true so callers know the query succeeded definitively.
func ParseWindowsTaskStateOutput(raw string) (state string, running bool, ok bool) {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		token := strings.TrimSpace(lines[i])
		if token == "" || strings.HasPrefix(token, "#<") || strings.HasPrefix(token, "<") {
			continue
		}
		if strings.EqualFold(token, "NOT_FOUND") {
			return "", false, true
		}
		if code, err := strconv.Atoi(token); err == nil {
			switch code {
			case 0:
				return "Unknown", false, true
			case 1:
				return "Disabled", false, true
			case 2:
				return "Queued", false, true
			case 3:
				return "Ready", false, true
			case 4:
				return "Running", true, true
			}
			continue
		}
		switch strings.ToLower(token) {
		case "unknown":
			return "Unknown", false, true
		case "disabled":
			return "Disabled", false, true
		case "queued":
			return "Queued", false, true
		case "ready":
			return "Ready", false, true
		case "running":
			return "Running", true, true
		}
	}
	return "", false, false
}
