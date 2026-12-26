package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf16"
)

func TestBuildServiceArgsModesAndFlags(t *testing.T) {
	cfg := InstallConfig{
		BinaryPath:  "/usr/local/bin/mgy",
		DataDir:     "/tmp/mgy-data",
		LogPath:     "/tmp/mgy-data/logs/service.log",
		Mode:        "hub",
		Port:        58910,
		Host:        "127.0.0.1",
		EnableIPv6:  true,
		Headless:    true,
		Name:        "HomeHub",
		NoDiscovery: true,
	}

	args, err := BuildServiceArgs(cfg, true)
	if err != nil {
		t.Fatalf("BuildServiceArgs: %v", err)
	}
	got := strings.Join(args, " ")
	want := "hub -qr=false -port 58910 -host 127.0.0.1 -ipv6 -headless -name HomeHub -no-discovery -log-file /tmp/mgy-data/logs/service.log"
	if got != want {
		t.Fatalf("args = %q, want %q", got, want)
	}

	// Default mode omits optional flags so ~/.multigravity/.env stays dynamic.
	minCfg := InstallConfig{
		BinaryPath: "/usr/local/bin/mgy",
		DataDir:    "/tmp/mgy-data",
	}
	minArgs, err := BuildServiceArgs(minCfg, false)
	if err != nil {
		t.Fatalf("BuildServiceArgs minimal: %v", err)
	}
	if strings.Join(minArgs, " ") != "run -qr=false" {
		t.Fatalf("minArgs = %q, want %q", strings.Join(minArgs, " "), "run -qr=false")
	}

	// Reject invalid mode and control characters.
	bad := minCfg
	bad.Mode = "bogus"
	if _, err := BuildServiceArgs(bad, false); err == nil {
		t.Fatalf("expected error for invalid mode")
	}
	bad2 := minCfg
	bad2.Host = "127.0.0.1\nrm -rf /"
	if _, err := BuildServiceArgs(bad2, false); err == nil {
		t.Fatalf("expected error for newline in host")
	}
}

func TestRenderDarwinPlistValidXML(t *testing.T) {
	cfg := InstallConfig{
		BinaryPath: "/Users/alice/.local/bin/mgy",
		DataDir:    "/Users/alice/.multigravity",
		LogPath:    "/Users/alice/.multigravity/logs/service.log",
		Mode:       "run",
	}
	plist, err := RenderDarwinPlist(cfg, "/Users/alice")
	if err != nil {
		t.Fatalf("RenderDarwinPlist: %v", err)
	}

	// Must parse cleanly as XML.
	var v any
	if err := xml.Unmarshal([]byte(plist), &v); err != nil {
		t.Fatalf("invalid darwin plist XML: %v\n%s", err, plist)
	}
	for _, want := range []string{
		"<string>com.multigravity.gateway</string>",
		"<string>/Users/alice/.local/bin/mgy</string>",
		"<string>run</string>",
		"<string>-qr=false</string>",
		"<key>RunAtLoad</key>",
		"<key>KeepAlive</key>",
		"<key>ProcessType</key>",
		"<string>Interactive</string>",
		"<string>/Users/alice/.multigravity/logs/service.log</string>",
	} {
		if !strings.Contains(plist, want) {
			t.Fatalf("plist missing %q:\n%s", want, plist)
		}
	}
	if strings.Contains(plist, "<string>Background</string>") {
		t.Fatalf("darwin plist should use Interactive rather than Background ProcessType:\n%s", plist)
	}
	// macOS LaunchAgent uses StandardOutPath/StandardErrorPath, so -log-file should NOT be duplicated.
	if strings.Contains(plist, "-log-file") {
		t.Fatalf("darwin plist should not include -log-file to avoid duplicate logging")
	}
}

func TestRenderLinuxUnit(t *testing.T) {
	cfg := InstallConfig{
		BinaryPath: "/home/alice/.local/bin/mgy",
		DataDir:    "/home/alice/.multigravity",
		LogPath:    "/home/alice/.multigravity/logs/service.log",
		Mode:       "node",
		Name:       "Build Box",
		HubURL:     "http://192.168.50.10:58900",
	}
	unit, err := RenderLinuxUnit(cfg, "/home/alice")
	if err != nil {
		t.Fatalf("RenderLinuxUnit: %v", err)
	}
	for _, want := range []string{
		"WorkingDirectory=/home/alice/.multigravity",
		`ExecStart=/home/alice/.local/bin/mgy node -qr=false -name "Build Box" -hub http://192.168.50.10:58900 -log-file /home/alice/.multigravity/logs/service.log`,
		"Restart=always",
		"StandardOutput=journal",
		"StandardError=journal",
		"WantedBy=default.target",
	} {
		if !strings.Contains(unit, want) {
			t.Fatalf("linux unit missing %q:\n%s", want, unit)
		}
	}
	// Linux systemd units rely on mgy's built-in rotating -log-file writer rather than
	// unbounded StandardOutput/StandardError=append: redirection.
	for _, forbidden := range []string{
		"StandardOutput=append:",
		"StandardError=append:",
	} {
		if strings.Contains(unit, forbidden) {
			t.Fatalf("linux unit should not contain %q:\n%s", forbidden, unit)
		}
	}
}

func TestRenderWindowsTaskXMLAndUTF16RoundTrip(t *testing.T) {
	cfg := InstallConfig{
		BinaryPath: `C:\Users\Alice Smith\.local\bin\mgy.exe`,
		DataDir:    `C:\Users\Alice Smith\.multigravity`,
		LogPath:    `C:\Users\Alice Smith\.multigravity\logs\service.log`,
		Mode:       "run",
	}

	// Default S4U boot + logon mode.
	xmlDoc, err := RenderWindowsTaskXML(cfg, WindowsTaskSpec{
		UserID:    `DESKTOP-1\Alice Smith`,
		LogonOnly: false,
	})
	if err != nil {
		t.Fatalf("RenderWindowsTaskXML (S4U): %v", err)
	}
	encoded := EncodeUTF16LEWithBOM(xmlDoc)
	if len(encoded) < 2 || encoded[0] != 0xFF || encoded[1] != 0xFE {
		t.Fatalf("expected UTF-16 LE BOM")
	}

	meta, err := ParseWindowsTaskXMLMetadata(encoded)
	if err != nil {
		t.Fatalf("ParseWindowsTaskXMLMetadata: %v", err)
	}
	if meta.LogonType != "S4U" {
		t.Fatalf("LogonType = %q, want S4U", meta.LogonType)
	}
	if meta.RunLevel != "LeastPrivilege" {
		t.Fatalf("RunLevel = %q, want LeastPrivilege", meta.RunLevel)
	}
	if strings.Contains(xmlDoc, "HighestAvailable") {
		t.Fatalf("windows XML must never emit HighestAvailable:\n%s", xmlDoc)
	}
	if !meta.HasBootTrigger || !meta.HasLogonTrigger {
		t.Fatalf("expected both BootTrigger and LogonTrigger, got boot=%v logon=%v", meta.HasBootTrigger, meta.HasLogonTrigger)
	}
	if meta.Command != cfg.BinaryPath {
		t.Fatalf("Command = %q, want %q", meta.Command, cfg.BinaryPath)
	}
	if !strings.Contains(meta.Arguments, `-log-file "C:\Users\Alice Smith\.multigravity\logs\service.log"`) {
		t.Fatalf("Arguments missing quoted -log-file: %q", meta.Arguments)
	}
	for _, want := range []string{
		"<ExecutionTimeLimit>PT0S</ExecutionTimeLimit>",
		"<DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>",
		"<StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>",
		"<MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>",
		"<Interval>PT1M</Interval>",
		"<Count>999</Count>",
		"<Hidden>true</Hidden>",
	} {
		if !strings.Contains(xmlDoc, want) {
			t.Fatalf("windows XML missing %q:\n%s", want, xmlDoc)
		}
	}

	// Interactive logon-only fallback with conhost --headless.
	xmlLogon, err := RenderWindowsTaskXML(cfg, WindowsTaskSpec{
		UserID:      `DESKTOP-1\Alice Smith`,
		LogonOnly:   true,
		ConhostPath: `C:\Windows\System32\conhost.exe`,
	})
	if err != nil {
		t.Fatalf("RenderWindowsTaskXML (LogonOnly): %v", err)
	}
	metaLogon, err := ParseWindowsTaskXMLMetadata([]byte(xmlLogon))
	if err != nil {
		t.Fatalf("ParseWindowsTaskXMLMetadata (LogonOnly): %v", err)
	}
	if metaLogon.LogonType != "InteractiveToken" || metaLogon.RunLevel != "LeastPrivilege" || metaLogon.HasBootTrigger || !metaLogon.HasLogonTrigger {
		t.Fatalf("unexpected LogonOnly metadata: %+v", metaLogon)
	}
	if strings.Contains(xmlLogon, "HighestAvailable") {
		t.Fatalf("LogonOnly XML must never emit HighestAvailable:\n%s", xmlLogon)
	}
	if metaLogon.Command != `C:\Windows\System32\conhost.exe` {
		t.Fatalf("Command = %q, want conhost.exe", metaLogon.Command)
	}
	if !strings.HasPrefix(metaLogon.Arguments, `--headless "C:\Users\Alice Smith\.local\bin\mgy.exe" run -qr=false`) {
		t.Fatalf("unexpected conhost Arguments: %q", metaLogon.Arguments)
	}

	// Standard-user LeastPrivilege Task Scheduler mode (zero-admin primary).
	xmlLeast, err := RenderWindowsTaskXML(cfg, WindowsTaskSpec{
		UserID:         `DESKTOP-1\Alice Smith`,
		LogonOnly:      true,
		ConhostPath:    `C:\Windows\System32\conhost.exe`,
		LeastPrivilege: true,
	})
	if err != nil {
		t.Fatalf("RenderWindowsTaskXML (LeastPrivilege): %v", err)
	}
	metaLeast, err := ParseWindowsTaskXMLMetadata([]byte(xmlLeast))
	if err != nil {
		t.Fatalf("ParseWindowsTaskXMLMetadata (LeastPrivilege): %v", err)
	}
	if metaLeast.LogonType != "InteractiveToken" || metaLeast.RunLevel != "LeastPrivilege" || metaLeast.HasBootTrigger || !metaLeast.HasLogonTrigger {
		t.Fatalf("unexpected LeastPrivilege metadata: %+v", metaLeast)
	}
}

func TestWindowsUserRunFallbackHelpers(t *testing.T) {
	cfg := InstallConfig{
		BinaryPath: `C:\Users\Alice Smith\.local\bin\mgy.exe`,
		DataDir:    `C:\Users\Alice Smith\.multigravity`,
		LogPath:    `C:\Users\Alice Smith\.multigravity\logs\service.log`,
		Mode:       "run",
	}

	cmdLine, svcArgs, err := BuildWindowsRunCommandLine(cfg, `C:\Windows\System32\conhost.exe`)
	if err != nil {
		t.Fatalf("BuildWindowsRunCommandLine (conhost): %v", err)
	}
	if !strings.HasPrefix(cmdLine, `C:\Windows\System32\conhost.exe --headless "C:\Users\Alice Smith\.local\bin\mgy.exe" run -qr=false`) {
		t.Fatalf("unexpected conhost command line: %q", cmdLine)
	}
	if !strings.Contains(cmdLine, `-log-file "C:\Users\Alice Smith\.multigravity\logs\service.log"`) {
		t.Fatalf("command line missing quoted -log-file: %q", cmdLine)
	}
	if len(svcArgs) < 3 || svcArgs[0] != "run" {
		t.Fatalf("unexpected svcArgs: %v", svcArgs)
	}

	directCmd, _, err := BuildWindowsRunCommandLine(cfg, "")
	if err != nil {
		t.Fatalf("BuildWindowsRunCommandLine (direct): %v", err)
	}
	if !strings.HasPrefix(directCmd, `"C:\Users\Alice Smith\.local\bin\mgy.exe" run -qr=false`) {
		t.Fatalf("unexpected direct command line: %q", directCmd)
	}

	// ParseWindowsRunQueryOutput should extract REG_SZ and REG_EXPAND_SZ cleanly.
	regOut := "\r\nHKEY_CURRENT_USER\\Software\\Microsoft\\Windows\\CurrentVersion\\Run\r\n" +
		"    MultigravityGateway    REG_SZ    " + cmdLine + "\r\n\r\n"
	parsed, ok := ParseWindowsRunQueryOutput(regOut, DefaultWindowsTaskName)
	if !ok || parsed != cmdLine {
		t.Fatalf("ParseWindowsRunQueryOutput = (%q, %v), want (%q, true)", parsed, ok, cmdLine)
	}
	if _, ok := ParseWindowsRunQueryOutput(regOut, "OtherApp"); ok {
		t.Fatalf("expected non-matching value name to return false")
	}

	// Persistence round-trip for WindowsUserServiceSpec.
	tmpDir := t.TempDir()
	spec := WindowsUserServiceSpec{
		Backend:     "Windows Startup Registry (HKCU Run)",
		Name:        DefaultWindowsTaskName,
		BinaryPath:  cfg.BinaryPath,
		Args:        svcArgs,
		DataDir:     tmpDir,
		LogPath:     filepath.Join(tmpDir, "logs", "service.log"),
		ConhostPath: `C:\Windows\System32\conhost.exe`,
		CommandLine: cmdLine,
	}
	if err := SaveWindowsUserServiceSpec(tmpDir, spec); err != nil {
		t.Fatalf("SaveWindowsUserServiceSpec: %v", err)
	}
	loaded, err := LoadWindowsUserServiceSpec(tmpDir)
	if err != nil {
		t.Fatalf("LoadWindowsUserServiceSpec: %v", err)
	}
	if loaded.BinaryPath != spec.BinaryPath || loaded.CommandLine != spec.CommandLine || len(loaded.Args) != len(spec.Args) {
		t.Fatalf("loaded spec mismatch: got %+v, want %+v", loaded, spec)
	}
	if err := RemoveWindowsUserServiceSpec(tmpDir); err != nil {
		t.Fatalf("RemoveWindowsUserServiceSpec: %v", err)
	}
	if err := RemoveWindowsUserServiceSpec(tmpDir); err != nil {
		t.Fatalf("RemoveWindowsUserServiceSpec idempotent call failed: %v", err)
	}
	if _, err := LoadWindowsUserServiceSpec(tmpDir); err == nil {
		t.Fatalf("expected LoadWindowsUserServiceSpec to fail after removal")
	}
}

func TestQuoteWindowsArg(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"plain", "plain"},
		{"", `""`},
		{`C:\Users\My Name\mgy.exe`, `"C:\Users\My Name\mgy.exe"`},
		{`C:\dir with space\`, `"C:\dir with space\\"`},
		{`say "hi"`, `"say \"hi\""`},
	}
	for _, tc := range cases {
		if got := QuoteWindowsArg(tc.in); got != tc.want {
			t.Errorf("QuoteWindowsArg(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestTailAndFollowLogs(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "service.log")
	content := "line1\nline2\nline3\nline4\nline5\n"
	if err := os.WriteFile(logPath, []byte(content), 0600); err != nil {
		t.Fatalf("write log: %v", err)
	}

	got, err := TailLogs(logPath, 3)
	if err != nil {
		t.Fatalf("TailLogs: %v", err)
	}
	if strings.Join(got, ",") != "line3,line4,line5" {
		t.Fatalf("TailLogs = %v, want [line3 line4 line5]", got)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var buf strings.Builder
	if err := FollowLogs(ctx, logPath, 2, &buf); err != nil {
		t.Fatalf("FollowLogs: %v", err)
	}
	if buf.String() != "line4\nline5\n" {
		t.Fatalf("FollowLogs initial output = %q, want %q", buf.String(), "line4\nline5\n")
	}
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestFollowLogsDetectsRotationWithEqualOrLargerSize(t *testing.T) {
	origInterval := followLogsPollInterval
	followLogsPollInterval = 15 * time.Millisecond
	t.Cleanup(func() { followLogsPollInterval = origInterval })

	dir := t.TempDir()
	logPath := filepath.Join(dir, "service.log")
	if err := os.WriteFile(logPath, []byte("old-line-1\nold-line-2\n"), 0o600); err != nil {
		t.Fatalf("write initial log: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var out syncBuffer
	errCh := make(chan error, 1)
	go func() {
		errCh <- FollowLogs(ctx, logPath, 1, &out)
	}()

	waitFor := func(substr string) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if strings.Contains(out.String(), substr) {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %q in output:\n%s", substr, out.String())
	}

	waitFor("old-line-2\n")

	// Rotate the log file and immediately create a replacement that is larger than the
	// previous file's size so a size-only check (fi.Size() < offset) would miss the head.
	if err := os.Rename(logPath, logPath+".1"); err != nil {
		t.Fatalf("rename log: %v", err)
	}
	rotatedContent := "new-line-1\nnew-line-2\nnew-line-3\n"
	if err := os.WriteFile(logPath, []byte(rotatedContent), 0o600); err != nil {
		t.Fatalf("write rotated log: %v", err)
	}

	waitFor(rotatedContent)
	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("FollowLogs returned error: %v", err)
	}
}

type rotatingHookWriter struct {
	mu      sync.Mutex
	buf     bytes.Buffer
	once    sync.Once
	onWrite func()
}

func (w *rotatingHookWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	n, err := w.buf.Write(p)
	w.mu.Unlock()
	if w.onWrite != nil {
		w.once.Do(w.onWrite)
	}
	return n, err
}

func (w *rotatingHookWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

func TestFollowLogsCapturesRotationDuringInitialOutputWrite(t *testing.T) {
	origInterval := followLogsPollInterval
	followLogsPollInterval = 15 * time.Millisecond
	t.Cleanup(func() { followLogsPollInterval = origInterval })

	dir := t.TempDir()
	logPath := filepath.Join(dir, "service.log")
	if err := os.WriteFile(logPath, []byte("old-line-1\nold-line-2\n"), 0o600); err != nil {
		t.Fatalf("write initial log: %v", err)
	}

	rotatedContent := "new-line-1\nnew-line-2\nnew-line-3\n"
	rotateErrCh := make(chan error, 1)
	out := &rotatingHookWriter{
		onWrite: func() {
			if err := os.Rename(logPath, logPath+".1"); err != nil {
				rotateErrCh <- err
				return
			}
			rotateErrCh <- os.WriteFile(logPath, []byte(rotatedContent), 0o600)
		},
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- FollowLogs(ctx, logPath, 1, out)
	}()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(out.String(), rotatedContent) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := <-rotateErrCh; err != nil {
		t.Fatalf("rotate during initial write: %v", err)
	}
	if !strings.Contains(out.String(), rotatedContent) {
		cancel()
		<-errCh
		t.Fatalf("timed out waiting for %q after rotation during initial output write; got:\n%s", rotatedContent, out.String())
	}

	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("FollowLogs returned error: %v", err)
	}
}

func TestEncodePowerShellCommandAndTaskStateCOMScript(t *testing.T) {
	script := BuildWindowsTaskStateCOMScript("My'Task")
	for _, want := range []string{
		"$ProgressPreference = 'SilentlyContinue'",
		"New-Object -ComObject Schedule.Service",
		"$folder.GetTask('My''Task')",
		"Write-Output ([int]$task.State)",
		"Write-Output 'ACCESS_DENIED'",
		"Write-Output 'NOT_FOUND'",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("COM script missing %q:\n%s", want, script)
		}
	}

	encoded := EncodePowerShellCommand(script)
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("base64 decode failed: %v", err)
	}
	if len(raw)%2 != 0 {
		t.Fatalf("UTF-16LE byte length must be even, got %d", len(raw))
	}
	units := make([]uint16, len(raw)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(raw[i*2:])
	}
	decoded := string(utf16.Decode(units))
	if decoded != script {
		t.Fatalf("round-trip decoded script mismatch:\ngot:  %q\nwant: %q", decoded, script)
	}
}

func TestParseWindowsTaskStateOutput(t *testing.T) {
	cases := []struct {
		name        string
		raw         string
		wantState   string
		wantRunning bool
		wantOK      bool
	}{
		{name: "numeric running", raw: "4\r\n", wantState: "Running", wantRunning: true, wantOK: true},
		{name: "numeric ready", raw: "3\n", wantState: "Ready", wantRunning: false, wantOK: true},
		{name: "numeric disabled", raw: "1", wantState: "Disabled", wantRunning: false, wantOK: true},
		{name: "numeric queued", raw: "2", wantState: "Queued", wantRunning: false, wantOK: true},
		{name: "numeric unknown", raw: "0", wantState: "Unknown", wantRunning: false, wantOK: true},
		{name: "explicit not found", raw: "NOT_FOUND\r\n", wantState: "", wantRunning: false, wantOK: true},
		{name: "access denied triggers fallback", raw: "ACCESS_DENIED\r\n", wantState: "", wantRunning: false, wantOK: false},
		{name: "clixml noise around state", raw: "#< CLIXML\r\n<Objs></Objs>\r\n4\r\n", wantState: "Running", wantRunning: true, wantOK: true},
		{name: "text running", raw: "Running\r\n", wantState: "Running", wantRunning: true, wantOK: true},
		{name: "text ready lower", raw: "ready", wantState: "Ready", wantRunning: false, wantOK: true},
		{name: "empty", raw: "   \r\n", wantState: "", wantRunning: false, wantOK: false},
		{name: "invalid code", raw: "99", wantState: "", wantRunning: false, wantOK: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotState, gotRunning, gotOK := ParseWindowsTaskStateOutput(tc.raw)
			if gotState != tc.wantState || gotRunning != tc.wantRunning || gotOK != tc.wantOK {
				t.Fatalf("ParseWindowsTaskStateOutput(%q) = (%q, %v, %v), want (%q, %v, %v)",
					tc.raw, gotState, gotRunning, gotOK, tc.wantState, tc.wantRunning, tc.wantOK)
			}
		})
	}
}

func TestRenderLinuxUnit_EscapesDollarInExecStartOnly(t *testing.T) {
	cfg := InstallConfig{
		BinaryPath: "/home/dev$user/.local/bin/mgy",
		DataDir:    "/home/dev$user/.multigravity",
		LogPath:    "/home/dev$user/.multigravity/logs/service$1.log",
		Mode:       "node",
		Name:       "Node $HOME ${USER}",
		HubURL:     "http://192.168.50.10:58900",
	}
	unit, err := RenderLinuxUnit(cfg, "/home/dev$user")
	if err != nil {
		t.Fatalf("RenderLinuxUnit: %v", err)
	}

	var execLine, envLine string
	for _, line := range strings.Split(unit, "\n") {
		if strings.HasPrefix(line, "ExecStart=") {
			execLine = line
		}
		if strings.HasPrefix(line, "Environment=") {
			envLine = line
		}
	}
	if execLine == "" || envLine == "" {
		t.Fatalf("missing ExecStart or Environment line in unit:\n%s", unit)
	}

	for _, want := range []string{
		`"/home/dev$$user/.local/bin/mgy"`,
		`"Node $$HOME $${USER}"`,
		`"/home/dev$$user/.multigravity/logs/service$$1.log"`,
	} {
		if !strings.Contains(execLine, want) {
			t.Fatalf("ExecStart missing escaped dollar token %q:\n%s", want, execLine)
		}
	}
	// Environment= must NOT double '$' -> '$$'.
	wantEnv := `Environment="PATH=/home/dev$user/.local/bin:/usr/local/bin:/usr/bin:/bin"`
	if envLine != wantEnv {
		t.Fatalf("Environment line = %q, want %q", envLine, wantEnv)
	}
}

func TestBuildWindowsTaskGrantUserExecuteACLScript(t *testing.T) {
	script := BuildWindowsTaskGrantUserExecuteACLScript("O'BrienTask", `PC\O'Brien`)
	for _, want := range []string{
		"New-Object -ComObject Schedule.Service",
		".GetTask('O''BrienTask')",
		"NTAccount('PC\\O''Brien')",
		"GetSecurityDescriptor(0x4)",
		"CommonSecurityDescriptor($false, $false, $sddl)",
		"if (-not $sd.DiscretionaryAcl.IsCanonical)",
		"New-Object System.Security.AccessControl.RawAcl($sd.DiscretionaryAcl.Revision, $sd.DiscretionaryAcl.Count)",
		"if ($ace.IsInherited)",
		"$raw.InsertAce($raw.Count, $a)",
		"New-Object System.Security.AccessControl.DiscretionaryAcl($false, $false, $raw)",
		"AddAccess([System.Security.AccessControl.AccessControlType]::Allow, $sid, 0x1200A9,",
		"SetSecurityDescriptor($newSddl, 0)",
		"MGY_ACL_OK",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("ACL grant script missing %q:\n%s", want, script)
		}
	}
	// Security guard: must only grant Read+Execute (0x1200A9), never FullControl/Write.
	if strings.Contains(script, "0x1F01FF") || strings.Contains(script, "FullControl") {
		t.Fatalf("ACL grant script must not grant FullControl/Write:\n%s", script)
	}
}

func TestResolveWindowsTaskLogonOnly(t *testing.T) {
	cases := []struct {
		name     string
		cfg      InstallConfig
		elevated bool
		want     bool
	}{
		{
			name:     "desktop_run_admin_defaults_to_interactive",
			cfg:      InstallConfig{Mode: "run"},
			elevated: true,
			want:     true,
		},
		{
			name:     "node_admin_defaults_to_interactive",
			cfg:      InstallConfig{Mode: "node"},
			elevated: true,
			want:     true,
		},
		{
			name:     "non_headless_hub_admin_defaults_to_interactive",
			cfg:      InstallConfig{Mode: "hub", Headless: false},
			elevated: true,
			want:     true,
		},
		{
			name:     "headless_hub_admin_defaults_to_s4u",
			cfg:      InstallConfig{Mode: "hub", Headless: true},
			elevated: true,
			want:     false,
		},
		{
			name:     "headless_hub_admin_explicit_logon_only_overrides",
			cfg:      InstallConfig{Mode: "hub", Headless: true, WindowsLogonOnly: true},
			elevated: true,
			want:     true,
		},
		{
			name:     "desktop_run_admin_explicit_s4u_opt_in",
			cfg:      InstallConfig{Mode: "run", WindowsBootS4U: true},
			elevated: true,
			want:     false,
		},
		{
			name:     "standard_user_always_interactive",
			cfg:      InstallConfig{Mode: "hub", Headless: true, WindowsBootS4U: true},
			elevated: false,
			want:     true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ResolveWindowsTaskLogonOnly(tc.cfg, tc.elevated); got != tc.want {
				t.Fatalf("ResolveWindowsTaskLogonOnly(%+v, elevated=%v) = %v, want %v", tc.cfg, tc.elevated, got, tc.want)
			}
		})
	}
}

func TestNormalizeInstallConfig_RejectsLogonOnlyAndS4U(t *testing.T) {
	_, err := NormalizeInstallConfig(InstallConfig{
		BinaryPath:       "/usr/local/bin/mgy",
		Mode:             "run",
		WindowsLogonOnly: true,
		WindowsBootS4U:   true,
	})
	if err == nil || !strings.Contains(err.Error(), "-logon-only") || !strings.Contains(err.Error(), "-s4u") {
		t.Fatalf("expected mutually exclusive flag error, got %v", err)
	}
}

func TestIsWindowsNonHeadlessS4UTask(t *testing.T) {
	cases := []struct {
		name string
		meta WindowsTaskMetadata
		want bool
	}{
		{
			name: "s4u_desktop_run_warns",
			meta: WindowsTaskMetadata{LogonType: "S4U", Arguments: `run -qr=false -log-file "C:\Users\Admin\.multigravity\logs\service.log"`},
			want: true,
		},
		{
			name: "s4u_node_warns",
			meta: WindowsTaskMetadata{LogonType: "S4U", Arguments: `node -qr=false -hub http://192.168.1.2:58900`},
			want: true,
		},
		{
			name: "s4u_headless_hub_no_warn",
			meta: WindowsTaskMetadata{LogonType: "S4U", Arguments: `hub -qr=false -headless -log-file "C:\mgy\service.log"`},
			want: false,
		},
		{
			name: "s4u_headless_equals_true_no_warn",
			meta: WindowsTaskMetadata{LogonType: "S4U", Arguments: `hub -qr=false --headless=true`},
			want: false,
		},
		{
			name: "interactive_desktop_no_warn",
			meta: WindowsTaskMetadata{LogonType: "InteractiveToken", Arguments: `--headless "C:\Users\Admin\.local\bin\mgy.exe" run -qr=false`},
			want: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsWindowsNonHeadlessS4UTask(tc.meta); got != tc.want {
				t.Fatalf("IsWindowsNonHeadlessS4UTask(%+v) = %v, want %v", tc.meta, got, tc.want)
			}
		})
	}
}
