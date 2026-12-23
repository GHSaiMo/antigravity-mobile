package cockpit

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/procutil"
)

// ErrAntigravityStillRunning indicates Antigravity desktop or language_server processes
// did not exit after graceful quit and force termination attempts.
var ErrAntigravityStillRunning = errors.New("antigravity desktop process did not exit")

func runCmdTimeout(d time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	return procutil.HideWindow(exec.CommandContext(ctx, name, args...)).Output()
}

func runCmdCombinedTimeout(d time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	return procutil.HideWindow(exec.CommandContext(ctx, name, args...)).CombinedOutput()
}

func runCmdRunTimeout(d time.Duration, name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	return procutil.HideWindow(exec.CommandContext(ctx, name, args...)).Run()
}

func runCmdStdinTimeout(d time.Duration, stdin string, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	cmd := procutil.HideWindow(exec.CommandContext(ctx, name, args...))
	cmd.Stdin = strings.NewReader(stdin)
	return cmd.Output()
}

func runCmdCombinedStdinTimeout(d time.Duration, stdin string, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	cmd := procutil.HideWindow(exec.CommandContext(ctx, name, args...))
	cmd.Stdin = strings.NewReader(stdin)
	return cmd.CombinedOutput()
}

// linuxAntigravitySystemdServices lists the supported systemd user services managing
// Antigravity backends on Linux (Antigravity CLI daemon and standalone language_server).
var linuxAntigravitySystemdServices = []string{
	"antigravity-cli-daemon.service",
	"antigravity-ls.service",
}

// Test seams for Linux systemd/process management; nil-safe defaults point at real commands.
var (
	linuxSystemctlRunner = func(d time.Duration, args ...string) error {
		fullArgs := append([]string{"--user"}, args...)
		return runCmdRunTimeout(d, "systemctl", fullArgs...)
	}
	linuxLookPath          = exec.LookPath
	linuxStartStandaloneLS = func(lsPath string) error {
		cmd := exec.Command(lsPath, "--standalone", "--headless", "--persistent_mode", "--http_server_port=50005")
		if err := cmd.Start(); err != nil {
			return err
		}
		go func() { _ = cmd.Wait() }()
		return nil
	}
	linuxFindPIDsFn   = findLinuxAntigravityPIDs
	linuxWaitExitedFn = waitUntilAntigravityExited
	linuxSignalFn     = signalAntigravity

	stoppedLinuxServicesMu sync.Mutex
	stoppedLinuxServices   []string
)

func recordStoppedLinuxServices(svcs []string) {
	if len(svcs) == 0 {
		return
	}
	stoppedLinuxServicesMu.Lock()
	defer stoppedLinuxServicesMu.Unlock()
	seen := make(map[string]struct{}, len(stoppedLinuxServices)+len(svcs))
	for _, s := range stoppedLinuxServices {
		seen[s] = struct{}{}
	}
	for _, s := range svcs {
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			stoppedLinuxServices = append(stoppedLinuxServices, s)
		}
	}
}

func takeStoppedLinuxServices() []string {
	stoppedLinuxServicesMu.Lock()
	defer stoppedLinuxServicesMu.Unlock()
	if len(stoppedLinuxServices) == 0 {
		return nil
	}
	out := append([]string(nil), stoppedLinuxServices...)
	stoppedLinuxServices = nil
	return out
}

func clearStoppedLinuxServices() {
	stoppedLinuxServicesMu.Lock()
	stoppedLinuxServices = nil
	stoppedLinuxServicesMu.Unlock()
}

func activeLinuxAntigravityServices() []string {
	var active []string
	for _, svc := range linuxAntigravitySystemdServices {
		if linuxSystemctlRunner(3*time.Second, "is-active", "--quiet", svc) == nil {
			active = append(active, svc)
		}
	}
	return active
}

func quitLinuxAntigravity() error {
	activeServices := activeLinuxAntigravityServices()
	if len(activeServices) > 0 {
		recordStoppedLinuxServices(activeServices)
		for _, svc := range activeServices {
			slog.Info(fmt.Sprintf("[Cockpit] stopping systemd service %s", svc))
			_ = linuxSystemctlRunner(8*time.Second, "stop", svc)
		}
	} else {
		linuxSignalFn(syscall.SIGTERM)
	}
	if linuxWaitExitedFn(5 * time.Second) {
		slog.Info("[Cockpit] Antigravity stopped cleanly on Linux")
		return nil
	}
	if len(linuxFindPIDsFn()) > 0 {
		if len(activeServices) > 0 {
			linuxSignalFn(syscall.SIGTERM)
			if linuxWaitExitedFn(2 * time.Second) {
				slog.Info("[Cockpit] Antigravity stopped cleanly on Linux")
				return nil
			}
		}
		linuxSignalFn(syscall.SIGKILL)
		if !linuxWaitExitedFn(3 * time.Second) {
			return fmt.Errorf("%w (Linux)", ErrAntigravityStillRunning)
		}
	}
	return nil
}

func launchLinuxAntigravity() error {
	if stopped := takeStoppedLinuxServices(); len(stopped) > 0 {
		for _, svc := range stopped {
			slog.Info(fmt.Sprintf("[Cockpit] restarting systemd service %s", svc))
			if err := linuxSystemctlRunner(10*time.Second, "restart", svc); err != nil {
				return fmt.Errorf("restart %s: %w", svc, err)
			}
		}
		return nil
	}

	var existing []string
	for _, svc := range linuxAntigravitySystemdServices {
		if linuxSystemctlRunner(3*time.Second, "cat", svc) == nil {
			existing = append(existing, svc)
		}
	}
	if len(existing) > 0 {
		var toRestart []string
		for _, svc := range existing {
			if linuxSystemctlRunner(3*time.Second, "is-active", "--quiet", svc) == nil ||
				linuxSystemctlRunner(3*time.Second, "is-enabled", "--quiet", svc) == nil {
				toRestart = append(toRestart, svc)
			}
		}
		if len(toRestart) == 0 {
			toRestart = existing[:1]
		}
		for _, svc := range toRestart {
			slog.Info(fmt.Sprintf("[Cockpit] restarting systemd service %s", svc))
			if err := linuxSystemctlRunner(10*time.Second, "restart", svc); err != nil {
				return fmt.Errorf("restart %s: %w", svc, err)
			}
		}
		return nil
	}

	if lsPath, err := linuxLookPath("language_server"); err == nil {
		slog.Info("[Cockpit] launching standalone language_server")
		return linuxStartStandaloneLS(lsPath)
	}
	slog.Info("[Cockpit] no language_server, antigravity-ls, or antigravity-cli-daemon service found on Linux")
	return nil
}

// parseLinuxAntigravityPIDs parses `ps -o pid=,command=` output and returns verified
// Antigravity Desktop, language_server, and Antigravity CLI (agy / antigravity-cli) daemon PIDs,
// excluding selfPID, short-lived CLI helper commands, and excluded processes.
func parseLinuxAntigravityPIDs(psOutput string, selfPID int) []int {
	var pids []int
	seen := make(map[int]bool)
	for _, rawLine := range strings.Split(psOutput, "\n") {
		line := strings.TrimSpace(rawLine)
		if inspector.ShouldExcludeProcessCmdline(line) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		pid, convErr := strconv.Atoi(fields[0])
		if convErr != nil || pid <= 0 || pid == selfPID || seen[pid] {
			continue
		}
		base := strings.ToLower(inspector.ExtractCmdExecutableBase(line))
		isDesktopOrLS := strings.HasPrefix(base, "language_server") || inspector.IsPOSIXAntigravityDesktopBase(base)
		isCLIDaemon := false
		if !isDesktopOrLS && inspector.IsAntigravityProcessBase(base) {
			ok, _ := inspector.ClassifyLanguageServerCmdline(line)
			isCLIDaemon = ok
		}
		if isDesktopOrLS || isCLIDaemon {
			seen[pid] = true
			pids = append(pids, pid)
		}
	}
	return pids
}

// findLinuxAntigravityPIDs returns verified Antigravity / language_server / agy daemon PIDs
// owned by the current user on Linux, excluding the gateway's own PID and isolated bot runtimes.
func findLinuxAntigravityPIDs() []int {
	var out []byte
	var err error
	if uid := os.Getuid(); uid >= 0 {
		out, err = runCmdTimeout(3*time.Second, "ps", "-ww", "-u", strconv.Itoa(uid), "-o", "pid=,command=")
	}
	if err != nil || len(out) == 0 {
		out, err = runCmdTimeout(3*time.Second, "ps", "-ww", "-eo", "pid=,command=")
		if err != nil {
			return nil
		}
	}

	return parseLinuxAntigravityPIDs(string(out), os.Getpid())
}

const (
	antigravityAppName    = "Antigravity"
	antigravityIDEAppName = "Antigravity IDE"
)

// quitAntigravityBeforeSwitch is the pre-switch hook. Tests replace it with a no-op.
var quitAntigravityBeforeSwitch = quitRunningAntigravity

// Test seams for macOS and Windows process termination; defaults point to real OS helpers.
var (
	darwinFindPIDsFn   = findDarwinAntigravityPIDs
	darwinWaitExitedFn = waitUntilAntigravityExited
	darwinSignalPIDsFn = signalPIDsPOSIX
	darwinQuitAppFn    = quitAppDarwin

	winFindPIDsFn      = findWindowsAntigravityPIDs
	winWaitExitedFn    = waitUntilAntigravityExited
	winGracefulCloseFn = gracefulCloseWindowsAntigravity
	winForceKillPIDsFn = forceKillWindowsPIDs
)

func configuredCustomDesktopAppPath() string {
	for _, key := range []string{"MGY_DESKTOP_APP_PATH", "MULTIGRAVITY_DESKTOP_APP_PATH"} {
		raw := strings.Trim(strings.TrimSpace(os.Getenv(key)), `"'`)
		if raw == "" || strings.ContainsAny(raw, "\r\n\x00") {
			continue
		}
		return filepath.Clean(raw)
	}
	return ""
}

func isSafeWindowsExeName(name string) bool {
	if name == "" || len(name) > 128 || !strings.HasSuffix(strings.ToLower(name), ".exe") {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == '.' || c == '_' || c == '-' || c == ' '
		if !ok {
			return false
		}
	}
	return true
}

func baseFromPathAnyOS(p string) string {
	p = strings.Trim(strings.TrimSpace(p), `"'`)
	if p == "" {
		return ""
	}
	if idx := strings.LastIndexAny(p, `/\`); idx != -1 {
		return p[idx+1:]
	}
	return p
}

func isDarwinAntigravityBundleCmd(cmd string, customAppPath string) bool {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return false
	}
	lowerCmd := strings.ToLower(cmd)
	customClean := ""
	if customAppPath != "" {
		customClean = path.Clean(strings.TrimSpace(customAppPath))
		if customClean != "" && !strings.HasSuffix(strings.ToLower(customClean), ".app") {
			lowerCustom := strings.ToLower(customClean)
			if lowerCmd == lowerCustom || strings.HasPrefix(lowerCmd, lowerCustom+" ") || strings.HasPrefix(lowerCmd, lowerCustom+"\t") {
				return true
			}
		}
	}

	idx := strings.Index(lowerCmd, ".app/contents/")
	if idx <= 0 {
		return false
	}
	bundlePath := cmd[:idx+4]
	// Reject commands that merely pass an .app path as an argument (e.g. `tail -f /Applications/Antigravity.app/...`
	// or `/bin/cat /Applications/Antigravity.app/...`). Real macOS bundle invocations start with `/`
	// and never have whitespace-delimited flags or separate absolute path tokens before `.app/Contents/`.
	if !strings.HasPrefix(bundlePath, "/") ||
		strings.Contains(bundlePath, " /") ||
		strings.Contains(bundlePath, "\t/") ||
		strings.Contains(bundlePath, " -") ||
		strings.Contains(bundlePath, "\t-") ||
		strings.ContainsAny(bundlePath, `"'`) {
		return false
	}
	bundleBase := strings.ToLower(path.Base(bundlePath))
	if bundleBase == "antigravity.app" || bundleBase == "antigravity ide.app" {
		return true
	}
	if customClean != "" && strings.HasSuffix(strings.ToLower(customClean), ".app") {
		return strings.EqualFold(path.Clean(bundlePath), customClean)
	}
	return false
}

// parseDarwinAntigravityPIDs parses `ps -o pid=,command=` output on macOS and returns
// (desktopPIDs, allPIDs) for running Antigravity.app / Antigravity IDE.app (at any install path
// including ~/Applications or MGY_DESKTOP_APP_PATH) plus non-excluded language_server and agy daemons.
func parseDarwinAntigravityPIDs(psOutput string, selfPID int, customAppPath string) (desktopPIDs []int, allPIDs []int) {
	seenAll := make(map[int]bool)
	seenDesktop := make(map[int]bool)

	for _, rawLine := range strings.Split(psOutput, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || inspector.ShouldExcludeProcessCmdline(line) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		pid, convErr := strconv.Atoi(fields[0])
		if convErr != nil || pid <= 0 || pid == selfPID || seenAll[pid] {
			continue
		}
		cmd := strings.TrimSpace(line[len(fields[0]):])
		base := strings.ToLower(inspector.ExtractCmdExecutableBase(line))

		if isDarwinAntigravityBundleCmd(cmd, customAppPath) {
			seenAll[pid] = true
			allPIDs = append(allPIDs, pid)
			if !strings.HasPrefix(base, "language_server") && !seenDesktop[pid] {
				seenDesktop[pid] = true
				desktopPIDs = append(desktopPIDs, pid)
			}
			continue
		}

		if strings.HasPrefix(base, "language_server") || inspector.IsAntigravityCLIBase(base) {
			if ok, _ := inspector.ClassifyLanguageServerCmdline(line); ok {
				seenAll[pid] = true
				allPIDs = append(allPIDs, pid)
			}
		}
	}
	return desktopPIDs, allPIDs
}

var (
	switchRelaunchAppMu     sync.Mutex
	switchRelaunchAppPath   string
	switchRelaunchExtraArgs []string
)

func recordSwitchRelaunchAppPath(p string) {
	p = strings.TrimSpace(p)
	if p == "" {
		return
	}
	switchRelaunchAppMu.Lock()
	if switchRelaunchAppPath == "" {
		switchRelaunchAppPath = p
	}
	switchRelaunchAppMu.Unlock()
}

func getSwitchRelaunchAppPath() string {
	switchRelaunchAppMu.Lock()
	defer switchRelaunchAppMu.Unlock()
	return switchRelaunchAppPath
}

func recordSwitchRelaunchExtraArgs(args []string) {
	clean := inspector.SanitizeDesktopExtraArgs(args)
	if len(clean) == 0 {
		return
	}
	switchRelaunchAppMu.Lock()
	if len(switchRelaunchExtraArgs) == 0 {
		switchRelaunchExtraArgs = clean
	}
	switchRelaunchAppMu.Unlock()
}

func getSwitchRelaunchExtraArgs() []string {
	switchRelaunchAppMu.Lock()
	defer switchRelaunchAppMu.Unlock()
	if len(switchRelaunchExtraArgs) == 0 {
		return nil
	}
	return append([]string(nil), switchRelaunchExtraArgs...)
}

func clearSwitchRelaunchAppPath() {
	switchRelaunchAppMu.Lock()
	switchRelaunchAppPath = ""
	switchRelaunchExtraArgs = nil
	switchRelaunchAppMu.Unlock()
}

func extractDarwinDesktopBundlePath(psOutput string, selfPID int, customAppPath string) string {
	fallback := ""
	for _, rawLine := range strings.Split(psOutput, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || inspector.ShouldExcludeProcessCmdline(line) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		pid, convErr := strconv.Atoi(fields[0])
		if convErr != nil || pid <= 0 || pid == selfPID {
			continue
		}
		cmd := strings.TrimSpace(line[len(fields[0]):])
		if !isDarwinAntigravityBundleCmd(cmd, customAppPath) {
			continue
		}
		idx := strings.Index(strings.ToLower(cmd), ".app/contents/")
		if idx <= 0 {
			continue
		}
		bundle := path.Clean(cmd[:idx+4])
		if !inspector.IsElectronSubprocessCmdline(cmd) {
			return bundle
		}
		if fallback == "" {
			fallback = bundle
		}
	}
	return fallback
}

func extractDarwinDesktopExtraArgs(psOutput string, selfPID int, customAppPath string) []string {
	for _, rawLine := range strings.Split(psOutput, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || inspector.ShouldExcludeProcessCmdline(line) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		pid, convErr := strconv.Atoi(fields[0])
		if convErr != nil || pid <= 0 || pid == selfPID {
			continue
		}
		cmd := strings.TrimSpace(line[len(fields[0]):])
		if !isDarwinAntigravityBundleCmd(cmd, customAppPath) {
			continue
		}
		if args := inspector.ExtractWhitelistedDesktopExtraArgs(cmd); len(args) > 0 {
			return args
		}
	}
	return nil
}

func extractWindowsDesktopExePath(jsonOut string, selfPID int, customAppPath string) string {
	trimmed := strings.TrimSpace(jsonOut)
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	var procs []winSwitchProcInfo
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &procs); err != nil {
			return ""
		}
	} else if strings.HasPrefix(trimmed, "{") {
		var single winSwitchProcInfo
		if err := json.Unmarshal([]byte(trimmed), &single); err != nil {
			return ""
		}
		procs = append(procs, single)
	} else {
		return ""
	}
	cleanCustom := ""
	if customAppPath != "" {
		cleanCustom = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(customAppPath), "/", `\`))
	}
	fallback := ""
	for _, p := range procs {
		if p.ProcessID <= 0 || p.ProcessID == selfPID {
			continue
		}
		nameLower := strings.ToLower(strings.TrimSpace(p.Name))
		if nameLower == "" || isWindowsIgnoredProcessName(nameLower) {
			continue
		}
		cmdline := strings.TrimSpace(p.CommandLine)
		if cmdline != "" && inspector.ShouldExcludeProcessCmdline(cmdline) {
			continue
		}
		exeRaw := strings.TrimSpace(p.ExecutablePath)
		if exeRaw == "" {
			continue
		}
		exeNorm := strings.ToLower(strings.ReplaceAll(exeRaw, "/", `\`))
		if isWindowsAntigravityDesktopName(nameLower) || (cleanCustom != "" && exeNorm == cleanCustom) {
			if !inspector.IsElectronSubprocessCmdline(cmdline) {
				return exeRaw
			}
			if fallback == "" {
				fallback = exeRaw
			}
		}
	}
	return fallback
}

func extractWindowsDesktopExtraArgs(jsonOut string, selfPID int, customAppPath string) []string {
	trimmed := strings.TrimSpace(jsonOut)
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	var procs []winSwitchProcInfo
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &procs); err != nil {
			return nil
		}
	} else if strings.HasPrefix(trimmed, "{") {
		var single winSwitchProcInfo
		if err := json.Unmarshal([]byte(trimmed), &single); err != nil {
			return nil
		}
		procs = append(procs, single)
	} else {
		return nil
	}
	cleanCustom := ""
	if customAppPath != "" {
		cleanCustom = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(customAppPath), "/", `\`))
	}
	for _, p := range procs {
		if p.ProcessID <= 0 || p.ProcessID == selfPID {
			continue
		}
		nameLower := strings.ToLower(strings.TrimSpace(p.Name))
		if nameLower == "" || isWindowsIgnoredProcessName(nameLower) {
			continue
		}
		cmdline := strings.TrimSpace(p.CommandLine)
		if cmdline == "" || inspector.ShouldExcludeProcessCmdline(cmdline) {
			continue
		}
		exeNorm := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(p.ExecutablePath), "/", `\`))
		if isWindowsAntigravityDesktopName(nameLower) || (cleanCustom != "" && exeNorm == cleanCustom) {
			if args := inspector.ExtractWhitelistedDesktopExtraArgs(cmdline); len(args) > 0 {
				return args
			}
		}
	}
	return nil
}

func findDarwinAntigravityPIDs() (desktopPIDs []int, allPIDs []int) {
	var out []byte
	var err error
	if uid := os.Getuid(); uid >= 0 {
		out, err = runCmdTimeout(3*time.Second, "ps", "-ww", "-u", strconv.Itoa(uid), "-o", "pid=,command=")
	}
	if err != nil || len(out) == 0 {
		out, err = runCmdTimeout(3*time.Second, "ps", "-ww", "-eo", "pid=,command=")
		if err != nil {
			return nil, nil
		}
	}
	customPath := configuredCustomDesktopAppPath()
	if bundlePath := extractDarwinDesktopBundlePath(string(out), os.Getpid(), customPath); bundlePath != "" {
		recordSwitchRelaunchAppPath(bundlePath)
	}
	if extraArgs := extractDarwinDesktopExtraArgs(string(out), os.Getpid(), customPath); len(extraArgs) > 0 {
		recordSwitchRelaunchExtraArgs(extraArgs)
	}
	return parseDarwinAntigravityPIDs(string(out), os.Getpid(), customPath)
}

type winSwitchProcInfo struct {
	ProcessID      int    `json:"ProcessId"`
	Name           string `json:"Name"`
	ExecutablePath string `json:"ExecutablePath"`
	CommandLine    string `json:"CommandLine"`
}

func isWindowsAntigravityDesktopName(nameLower string) bool {
	return nameLower == "antigravity.exe" || nameLower == "antigravity ide.exe" || nameLower == "antigravity-ide.exe"
}

func isWindowsIgnoredProcessName(nameLower string) bool {
	return nameLower == "cockpit-tools.exe" || nameLower == "mgy.exe" || strings.HasPrefix(nameLower, "multigravity")
}

// parseWindowsAntigravityPIDs parses JSON from PowerShell `Get-CimInstance Win32_Process`
// and returns (desktopPIDs, allPIDs) covering Antigravity desktop executables (including
// MGY_DESKTOP_APP_PATH), language_server*.exe (e.g. language_server_windows_x64.exe), and agy daemons.
func parseWindowsAntigravityPIDs(jsonOut string, selfPID int, customAppPath string) (desktopPIDs []int, allPIDs []int) {
	trimmed := strings.TrimSpace(jsonOut)
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	var procs []winSwitchProcInfo
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &procs); err != nil {
			return nil, nil
		}
	} else if strings.HasPrefix(trimmed, "{") {
		var single winSwitchProcInfo
		if err := json.Unmarshal([]byte(trimmed), &single); err != nil {
			return nil, nil
		}
		procs = append(procs, single)
	} else {
		return nil, nil
	}

	cleanCustom := ""
	if customAppPath != "" {
		cleanCustom = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(customAppPath), "/", `\`))
	}

	seenAll := make(map[int]bool)
	seenDesktop := make(map[int]bool)
	for _, p := range procs {
		if p.ProcessID <= 0 || p.ProcessID == selfPID || seenAll[p.ProcessID] {
			continue
		}
		nameLower := strings.ToLower(strings.TrimSpace(p.Name))
		if nameLower == "" || isWindowsIgnoredProcessName(nameLower) {
			continue
		}
		cmdline := strings.TrimSpace(p.CommandLine)
		if cmdline != "" && inspector.ShouldExcludeProcessCmdline(cmdline) {
			continue
		}
		exeNorm := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(p.ExecutablePath), "/", `\`))

		isDesktop := isWindowsAntigravityDesktopName(nameLower) ||
			(cleanCustom != "" && exeNorm != "" && exeNorm == cleanCustom)
		if isDesktop {
			seenAll[p.ProcessID] = true
			allPIDs = append(allPIDs, p.ProcessID)
			if !seenDesktop[p.ProcessID] {
				seenDesktop[p.ProcessID] = true
				desktopPIDs = append(desktopPIDs, p.ProcessID)
			}
			continue
		}

		if strings.HasPrefix(nameLower, "language_server") {
			if cmdline != "" {
				if ok, _ := inspector.ClassifyLanguageServerCmdline(cmdline); !ok {
					continue
				}
			}
			seenAll[p.ProcessID] = true
			allPIDs = append(allPIDs, p.ProcessID)
			continue
		}

		if nameLower == "agy.exe" || nameLower == "antigravity-cli.exe" {
			if cmdline != "" {
				if ok, _ := inspector.ClassifyLanguageServerCmdline(cmdline); !ok {
					continue
				}
				seenAll[p.ProcessID] = true
				allPIDs = append(allPIDs, p.ProcessID)
			}
		}
	}
	return desktopPIDs, allPIDs
}

// parseWindowsTasklistCSV parses `tasklist /FO CSV /NH` output as a fallback when PowerShell
// CIM queries are unavailable.
func parseWindowsTasklistCSV(csvOut string, selfPID int, customAppPath string) (desktopPIDs []int, allPIDs []int) {
	customBase := ""
	if customAppPath != "" {
		b := strings.ToLower(baseFromPathAnyOS(customAppPath))
		if isSafeWindowsExeName(b) && !isWindowsIgnoredProcessName(b) {
			customBase = b
		}
	}

	r := csv.NewReader(strings.NewReader(csvOut))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	seenAll := make(map[int]bool)
	seenDesktop := make(map[int]bool)
	for {
		rec, err := r.Read()
		if err != nil {
			break
		}
		if len(rec) < 2 {
			continue
		}
		nameLower := strings.ToLower(strings.TrimSpace(rec[0]))
		if nameLower == "" || isWindowsIgnoredProcessName(nameLower) {
			continue
		}
		pid, convErr := strconv.Atoi(strings.TrimSpace(rec[1]))
		if convErr != nil || pid <= 0 || pid == selfPID || seenAll[pid] {
			continue
		}
		if isWindowsAntigravityDesktopName(nameLower) || (customBase != "" && nameLower == customBase) {
			seenAll[pid] = true
			allPIDs = append(allPIDs, pid)
			if !seenDesktop[pid] {
				seenDesktop[pid] = true
				desktopPIDs = append(desktopPIDs, pid)
			}
			continue
		}
		if strings.HasPrefix(nameLower, "language_server") {
			seenAll[pid] = true
			allPIDs = append(allPIDs, pid)
		}
	}
	return desktopPIDs, allPIDs
}

func findWindowsAntigravityPIDs() (desktopPIDs []int, allPIDs []int) {
	customPath := configuredCustomDesktopAppPath()
	filter := `$_.Name -like 'Antigravity*' -or $_.Name -like 'language_server*' -or $_.Name -eq 'agy.exe' -or $_.Name -eq 'antigravity-cli.exe'`
	if customPath != "" {
		if base := baseFromPathAnyOS(customPath); isSafeWindowsExeName(base) && !isWindowsIgnoredProcessName(strings.ToLower(base)) {
			filter += fmt.Sprintf(" -or $_.Name -eq '%s'", base)
		}
	}
	psScript := fmt.Sprintf(
		`$ProgressPreference='SilentlyContinue'; [Console]::OutputEncoding=[System.Text.Encoding]::UTF8; Get-CimInstance Win32_Process | Where-Object { %s } | Select-Object ProcessId,Name,ExecutablePath,CommandLine | ConvertTo-Json -Compress`,
		filter,
	)
	if out, err := runCmdTimeout(6*time.Second, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", psScript); err == nil {
		if exePath := extractWindowsDesktopExePath(string(out), os.Getpid(), customPath); exePath != "" {
			recordSwitchRelaunchAppPath(exePath)
		}
		if extraArgs := extractWindowsDesktopExtraArgs(string(out), os.Getpid(), customPath); len(extraArgs) > 0 {
			recordSwitchRelaunchExtraArgs(extraArgs)
		}
		return parseWindowsAntigravityPIDs(string(out), os.Getpid(), customPath)
	}
	if out, err := runCmdTimeout(5*time.Second, "tasklist", "/fo", "csv", "/nh"); err == nil {
		return parseWindowsTasklistCSV(string(out), os.Getpid(), customPath)
	}
	return nil, nil
}

func gracefulCloseWindowsAntigravity(desktopPIDs []int) {
	seen := make(map[int]bool, len(desktopPIDs))
	for _, pid := range desktopPIDs {
		if pid <= 0 || seen[pid] {
			continue
		}
		seen[pid] = true
		_ = runCmdRunTimeout(3*time.Second, "taskkill", "/PID", strconv.Itoa(pid))
	}
}

func forceKillWindowsPIDs(_ []int, allPIDs []int) {
	seen := make(map[int]bool, len(allPIDs))
	for _, pid := range allPIDs {
		if pid <= 0 || seen[pid] {
			continue
		}
		seen[pid] = true
		_ = runCmdRunTimeout(4*time.Second, "taskkill", "/F", "/PID", strconv.Itoa(pid), "/T")
	}
}

func signalPIDsPOSIX(pids []int, sig syscall.Signal) {
	seen := make(map[int]bool, len(pids))
	for _, pid := range pids {
		if pid <= 0 || seen[pid] {
			continue
		}
		seen[pid] = true
		_ = runCmdRunTimeout(3*time.Second, "kill", fmt.Sprintf("-%d", sig), strconv.Itoa(pid))
	}
}

func antigravityStillRunning() bool {
	if runtime.GOOS == "windows" {
		_, allPIDs := winFindPIDsFn()
		return len(allPIDs) > 0
	}
	if runtime.GOOS == "linux" {
		if len(activeLinuxAntigravityServices()) > 0 {
			return true
		}
		return len(findLinuxAntigravityPIDs()) > 0
	}
	if runtime.GOOS == "darwin" {
		_, allPIDs := darwinFindPIDsFn()
		return len(allPIDs) > 0
	}
	return runCmdRunTimeout(3*time.Second, "pgrep", "-f", "Antigravity.app") == nil
}

func waitUntilAntigravityExited(d time.Duration) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if !antigravityStillRunning() {
			return true
		}
		time.Sleep(250 * time.Millisecond)
	}
	return !antigravityStillRunning()
}

func signalAntigravity(sig syscall.Signal) {
	if runtime.GOOS == "windows" {
		desktopPIDs, allPIDs := winFindPIDsFn()
		winForceKillPIDsFn(desktopPIDs, allPIDs)
		return
	}
	if runtime.GOOS == "linux" {
		signalPIDsPOSIX(findLinuxAntigravityPIDs(), sig)
		return
	}
	if runtime.GOOS == "darwin" {
		_, allPIDs := darwinFindPIDsFn()
		darwinSignalPIDsFn(allPIDs, sig)
		return
	}
	_ = runCmdRunTimeout(3*time.Second, "pkill", fmt.Sprintf("-%d", sig), "-f", "Antigravity.app")
}

var allowedQuitAppNames = map[string]bool{
	antigravityAppName:    true,
	antigravityIDEAppName: true,
}

// quitAppDarwin safely tells a whitelisted application to quit via osascript.
// It enforces an explicit allowlist to prevent arbitrary AppleScript injection
// and checks `is running` so AppleScript never spawns an app that isn't running.
func quitAppDarwin(name string) error {
	if !allowedQuitAppNames[name] {
		return fmt.Errorf("application %q is not in the allowed quit list", name)
	}
	script := fmt.Sprintf("if application %q is running then tell application %q to quit", name, name)
	return runCmdRunTimeout(3*time.Second, "osascript", "-e", script)
}

func quitWindowsAntigravity() error {
	desktopPIDs, allPIDs := winFindPIDsFn()
	if len(allPIDs) == 0 {
		slog.Info("[Cockpit] Antigravity is not running; skip pre-switch quit")
		return nil
	}

	slog.Info("[Cockpit] Quitting Antigravity before account switch", "desktop_pids", len(desktopPIDs), "total_pids", len(allPIDs))
	if len(desktopPIDs) > 0 {
		// 1. Graceful close on Windows (sends WM_CLOSE)
		winGracefulCloseFn(desktopPIDs)
		if winWaitExitedFn(6 * time.Second) {
			slog.Info("[Cockpit] Antigravity quit cleanly on Windows")
			return nil
		}
	}

	// 2. Force-kill surviving desktop & background language_server/agy processes
	desktopPIDs, allPIDs = winFindPIDsFn()
	if len(allPIDs) == 0 {
		return nil
	}
	slog.Info("[Cockpit] Antigravity or language_server still running; force killing tree on Windows", "remaining_pids", len(allPIDs))
	winForceKillPIDsFn(desktopPIDs, allPIDs)
	if winWaitExitedFn(4 * time.Second) {
		slog.Info("[Cockpit] Antigravity force-stopped cleanly on Windows")
		return nil
	}
	return fmt.Errorf("%w (Windows)", ErrAntigravityStillRunning)
}

func quitDarwinAntigravity() error {
	desktopPIDs, allPIDs := darwinFindPIDsFn()
	if len(allPIDs) == 0 {
		slog.Info("[Cockpit] Antigravity is not running; skip pre-switch quit")
		return nil
	}

	slog.Info("[Cockpit] Quitting Antigravity before account switch", "desktop_pids", len(desktopPIDs), "total_pids", len(allPIDs))
	if len(desktopPIDs) > 0 {
		for _, name := range []string{antigravityAppName, antigravityIDEAppName} {
			_ = darwinQuitAppFn(name)
		}
		if darwinWaitExitedFn(8 * time.Second) {
			slog.Info("[Cockpit] Antigravity quit cleanly on macOS")
			return nil
		}
	}

	_, allPIDs = darwinFindPIDsFn()
	if len(allPIDs) == 0 {
		return nil
	}
	slog.Info("[Cockpit] Antigravity still running; sending SIGTERM", "remaining_pids", len(allPIDs))
	darwinSignalPIDsFn(allPIDs, syscall.SIGTERM)
	if darwinWaitExitedFn(4 * time.Second) {
		return nil
	}

	_, allPIDs = darwinFindPIDsFn()
	if len(allPIDs) == 0 {
		return nil
	}
	slog.Info("[Cockpit] Antigravity still running; sending SIGKILL", "remaining_pids", len(allPIDs))
	darwinSignalPIDsFn(allPIDs, syscall.SIGKILL)
	if darwinWaitExitedFn(3 * time.Second) {
		return nil
	}
	return fmt.Errorf("%w (macOS)", ErrAntigravityStillRunning)
}

// quitRunningAntigravity stops the live Antigravity app and any associated background
// language_server / CLI daemon so credentials can be injected into a cold profile.
func quitRunningAntigravity() error {
	switch runtime.GOOS {
	case "windows":
		return quitWindowsAntigravity()
	case "linux":
		if !antigravityStillRunning() {
			slog.Info("[Cockpit] Antigravity is not running; skip pre-switch quit")
			return nil
		}
		slog.Info("[Cockpit] Quitting Antigravity before account switch")
		return quitLinuxAntigravity()
	case "darwin":
		return quitDarwinAntigravity()
	default:
		if !antigravityStillRunning() {
			slog.Info("[Cockpit] Antigravity is not running; skip pre-switch quit")
			return nil
		}
		slog.Info("[Cockpit] Quitting Antigravity before account switch")
		signalAntigravity(syscall.SIGTERM)
		if waitUntilAntigravityExited(4 * time.Second) {
			return nil
		}
		signalAntigravity(syscall.SIGKILL)
		if waitUntilAntigravityExited(3 * time.Second) {
			return nil
		}
		return fmt.Errorf("%w", ErrAntigravityStillRunning)
	}
}
