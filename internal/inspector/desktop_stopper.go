package inspector

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/config"
)

const defaultDesktopStopWaitTimeout = 8 * time.Second

// Machine-readable reason codes returned when remote upstream stopping is unavailable or rejected.
const (
	StopReasonUnsupportedOS   = "unsupported_os"
	StopReasonProfileIsolated = "profile_remote_stop_disabled"
)

// Sentinel errors returned by StopDesktopApp / StopExternalCLI so HTTP handlers can map them cleanly.
var (
	ErrDesktopStopNotRunning       = errors.New("antigravity process is not running")
	ErrDesktopStopTimedOut         = errors.New("antigravity did not exit gracefully before timeout")
	ErrDesktopStopKeepInMenuBar    = fmt.Errorf("%w: keep in menu bar is enabled", ErrDesktopStopTimedOut)
	ErrDesktopStopWindowsTimedOut  = fmt.Errorf("%w: windows graceful close timed out", ErrDesktopStopTimedOut)
	ErrDesktopStopProfileIsolated  = errors.New("remote desktop stop is disabled in isolated profile mode without a scoped launcher")
	ErrDesktopStopUnsupportedOS    = errors.New("remote desktop stop is not supported on this OS")
	ErrDesktopStopPermissionDenied = errors.New("permission denied stopping antigravity process")
)

// DesktopStopCapability reports whether this host supports graceful stopping of Antigravity.
type DesktopStopCapability struct {
	CanStop bool
	// Reason is a sanitized machine-readable code when CanStop is false.
	Reason string
}

// DesktopStopOptions configures a pure-graceful remote stop request (strictly host-sourced, never client paths).
type DesktopStopOptions struct {
	ConnectedPID   int
	ConnectedIsCLI bool
	WaitTimeout    time.Duration
}

// ProbeDesktopStopCapability probes whether this host can safely stop the connected Antigravity
// upstream under the current OS and profile-isolation policy.
func ProbeDesktopStopCapability(fresh bool) DesktopStopCapability {
	if config.StrictAntigravityDataDirEnabled() {
		var res ProfileLauncherResolution
		if fresh {
			res = ResolveStrictDesktopLaunchTarget()
		} else {
			res = CachedStrictDesktopLaunchTarget()
		}
		if res.Path == "" {
			return DesktopStopCapability{
				CanStop: false,
				Reason:  StopReasonProfileIsolated,
			}
		}
	}
	return probeDesktopStopCapabilityOS()
}

// StopDesktopApp sends a pure-graceful quit signal to the local Antigravity Desktop application
// (never force-killing with SIGKILL or taskkill /F) and waits up to opts.WaitTimeout for exit.
func StopDesktopApp(ctx context.Context, opts DesktopStopOptions) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if opts.WaitTimeout <= 0 {
		opts.WaitTimeout = defaultDesktopStopWaitTimeout
	}
	strictTarget := ""
	if config.StrictAntigravityDataDirEnabled() {
		res := ResolveStrictDesktopLaunchTarget()
		if res.Path == "" {
			slog.Warn("[Stop] strict profile mode refused desktop stop without scoped launcher",
				"profile", config.ActiveProfile(), "problem", res.Problem)
			return ErrDesktopStopProfileIsolated
		}
		strictTarget = res.Path
	}
	return stopDesktopAppOS(ctx, opts, strictTarget)
}

// StopExternalCLI gracefully stops an externally started Antigravity CLI daemon identified by PID
// (never sending SIGKILL or taskkill /F).
func StopExternalCLI(ctx context.Context, pid int, waitTimeout time.Duration) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if pid <= 0 {
		return ErrDesktopStopNotRunning
	}
	if waitTimeout <= 0 {
		waitTimeout = defaultDesktopStopWaitTimeout
	}
	return stopExternalCLIOS(ctx, pid, waitTimeout)
}

// --- Cross-platform pure parsers (compiled on all OSes for full cross-platform unit testing) ---

type darwinStopTargets struct {
	MainDesktopPIDs  []int
	DesktopPIDs      []int
	AllTrackedPIDs   []int
	StandardAppNames []string
	ConnectedMatched bool
}

func isDarwinBundleCmdForStop(cmd, customAppPath, strictTarget string) (matched bool, bundleBase string, isMainBinary bool) {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return false, "", false
	}
	lowerCmd := strings.ToLower(cmd)
	strictClean := ""
	if strings.TrimSpace(strictTarget) != "" {
		strictClean = filepath.Clean(strings.TrimSpace(strictTarget))
	}
	customClean := ""
	if strictClean == "" && strings.TrimSpace(customAppPath) != "" {
		customClean = filepath.Clean(strings.TrimSpace(customAppPath))
	}

	// Non-.app direct binary override (strict or custom).
	checkDirectBinary := func(target string) bool {
		if target == "" || strings.HasSuffix(strings.ToLower(target), ".app") {
			return false
		}
		lowerTarget := strings.ToLower(target)
		return lowerCmd == lowerTarget || strings.HasPrefix(lowerCmd, lowerTarget+" ") || strings.HasPrefix(lowerCmd, lowerTarget+"\t")
	}
	if strictClean != "" && !strings.HasSuffix(strings.ToLower(strictClean), ".app") {
		if checkDirectBinary(strictClean) {
			return true, "", !strings.Contains(lowerCmd, "--type=")
		}
		return false, "", false
	}
	if customClean != "" && checkDirectBinary(customClean) {
		return true, "", !strings.Contains(lowerCmd, "--type=")
	}

	idx := strings.Index(lowerCmd, ".app/contents/")
	if idx <= 0 {
		return false, "", false
	}
	bundlePath := cmd[:idx+4]
	// Reject commands passing an .app path as an argument (e.g. `tail -f /Applications/Antigravity.app/...`).
	if !strings.HasPrefix(bundlePath, "/") ||
		strings.Contains(bundlePath, " /") ||
		strings.Contains(bundlePath, "\t/") ||
		strings.Contains(bundlePath, " -") ||
		strings.Contains(bundlePath, "\t-") ||
		strings.ContainsAny(bundlePath, `"'`) {
		return false, "", false
	}

	restLower := lowerCmd[idx+len(".app/contents/"):]
	isMain := strings.HasPrefix(restLower, "macos/") && !strings.Contains(lowerCmd, "--type=")

	if strictClean != "" {
		if strings.EqualFold(filepath.Clean(bundlePath), strictClean) {
			return true, "", isMain
		}
		return false, "", false
	}

	bBase := strings.ToLower(filepath.Base(bundlePath))
	if bBase == "antigravity.app" {
		return true, "Antigravity", isMain
	}
	if bBase == "antigravity ide.app" {
		return true, "Antigravity IDE", isMain
	}
	if customClean != "" && strings.HasSuffix(strings.ToLower(customClean), ".app") &&
		strings.EqualFold(filepath.Clean(bundlePath), customClean) {
		return true, "", isMain
	}
	return false, "", false
}

func parseDarwinStopTargets(psOutput string, selfPID int, customAppPath, strictTarget string, connectedPID int) darwinStopTargets {
	var out darwinStopTargets
	seenAll := make(map[int]bool)
	seenDesktop := make(map[int]bool)
	seenMain := make(map[int]bool)
	seenAppName := make(map[string]bool)

	for _, rawLine := range strings.Split(psOutput, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || ShouldExcludeProcessCmdline(line) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil || pid <= 0 || pid == selfPID || seenAll[pid] {
			continue
		}
		cmd := strings.TrimSpace(line[len(fields[0]):])
		base := strings.ToLower(ExtractCmdExecutableBase(line))

		if matched, stdName, isMain := isDarwinBundleCmdForStop(cmd, customAppPath, strictTarget); matched {
			seenAll[pid] = true
			out.AllTrackedPIDs = append(out.AllTrackedPIDs, pid)
			if pid == connectedPID {
				out.ConnectedMatched = true
			}
			if !strings.HasPrefix(base, "language_server") {
				if !seenDesktop[pid] {
					seenDesktop[pid] = true
					out.DesktopPIDs = append(out.DesktopPIDs, pid)
				}
				if isMain && !seenMain[pid] {
					seenMain[pid] = true
					out.MainDesktopPIDs = append(out.MainDesktopPIDs, pid)
				}
				if stdName != "" && !seenAppName[stdName] {
					seenAppName[stdName] = true
					out.StandardAppNames = append(out.StandardAppNames, stdName)
				}
			}
			continue
		}

		// In strict mode, only also track the exact connected LS/CLI PID for this profile.
		if strictTarget != "" {
			if connectedPID > 0 && pid == connectedPID && (strings.HasPrefix(base, "language_server") || IsAntigravityCLIBase(base)) {
				if ok, _ := ClassifyLanguageServerCmdline(line); ok {
					seenAll[pid] = true
					out.AllTrackedPIDs = append(out.AllTrackedPIDs, pid)
					out.ConnectedMatched = true
				}
			}
			continue
		}

		if strings.HasPrefix(base, "language_server") || (connectedPID > 0 && pid == connectedPID && IsAntigravityCLIBase(base)) {
			if ok, _ := ClassifyLanguageServerCmdline(line); ok {
				seenAll[pid] = true
				out.AllTrackedPIDs = append(out.AllTrackedPIDs, pid)
				if pid == connectedPID {
					out.ConnectedMatched = true
				}
			}
		}
	}
	return out
}

type linuxStopTargets struct {
	MainDesktopPIDs  []int
	DesktopPIDs      []int
	AllTrackedPIDs   []int
	ConnectedMatched bool
}

func isLinuxStrictTargetMatch(line, strictTarget string) bool {
	strictClean := filepath.Clean(strings.TrimSpace(strictTarget))
	if strictClean == "" {
		return false
	}
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return false
	}
	cmd := strings.TrimSpace(line[len(fields[0]):])
	lowerCmd := strings.ToLower(cmd)
	lowerStrict := strings.ToLower(strictClean)
	if lowerCmd == lowerStrict || strings.HasPrefix(lowerCmd, lowerStrict+" ") || strings.HasPrefix(lowerCmd, lowerStrict+"\t") {
		return true
	}
	strictDir := strings.ToLower(filepath.Clean(filepath.Dir(strictClean)))
	if strictDir != "" && strictDir != "/" && strictDir != "." &&
		strings.HasPrefix(lowerCmd, strictDir+"/") {
		base := strings.ToLower(ExtractCmdExecutableBase(line))
		if IsPOSIXAntigravityDesktopBase(base) || base == strings.ToLower(filepath.Base(strictClean)) {
			return true
		}
	}
	return false
}

func parseLinuxStopTargets(psOutput string, selfPID int, customAppPath, strictTarget string, connectedPID int) linuxStopTargets {
	var out linuxStopTargets
	seenAll := make(map[int]bool)
	seenDesktop := make(map[int]bool)
	seenMain := make(map[int]bool)

	customClean := ""
	if strings.TrimSpace(strictTarget) == "" && strings.TrimSpace(customAppPath) != "" {
		customClean = filepath.Clean(strings.TrimSpace(customAppPath))
	}

	for _, rawLine := range strings.Split(psOutput, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || ShouldExcludeProcessCmdline(line) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil || pid <= 0 || pid == selfPID || seenAll[pid] {
			continue
		}
		base := strings.ToLower(ExtractCmdExecutableBase(line))
		lowerLine := strings.ToLower(line)

		if strings.TrimSpace(strictTarget) != "" {
			if isLinuxStrictTargetMatch(line, strictTarget) {
				seenAll[pid] = true
				out.AllTrackedPIDs = append(out.AllTrackedPIDs, pid)
				if !seenDesktop[pid] {
					seenDesktop[pid] = true
					out.DesktopPIDs = append(out.DesktopPIDs, pid)
				}
				if !strings.Contains(lowerLine, "--type=") && !seenMain[pid] {
					seenMain[pid] = true
					out.MainDesktopPIDs = append(out.MainDesktopPIDs, pid)
				}
				continue
			}
			if connectedPID > 0 && pid == connectedPID && (strings.HasPrefix(base, "language_server") || IsAntigravityProcessBase(base)) {
				if ok, _ := ClassifyLanguageServerCmdline(line); ok {
					seenAll[pid] = true
					out.AllTrackedPIDs = append(out.AllTrackedPIDs, pid)
					out.ConnectedMatched = true
				}
			}
			continue
		}

		isDesktop := IsPOSIXAntigravityDesktopBase(base) || (customClean != "" && isLinuxStrictTargetMatch(line, customClean))
		if isDesktop {
			seenAll[pid] = true
			out.AllTrackedPIDs = append(out.AllTrackedPIDs, pid)
			if !seenDesktop[pid] {
				seenDesktop[pid] = true
				out.DesktopPIDs = append(out.DesktopPIDs, pid)
			}
			if !strings.Contains(lowerLine, "--type=") && !seenMain[pid] {
				seenMain[pid] = true
				out.MainDesktopPIDs = append(out.MainDesktopPIDs, pid)
			}
			continue
		}

		if strings.HasPrefix(base, "language_server") || (connectedPID > 0 && pid == connectedPID && IsAntigravityProcessBase(base)) {
			if ok, _ := ClassifyLanguageServerCmdline(line); ok {
				seenAll[pid] = true
				out.AllTrackedPIDs = append(out.AllTrackedPIDs, pid)
				if pid == connectedPID {
					out.ConnectedMatched = true
				}
			}
		}
	}
	return out
}

type winStopProcInfo struct {
	ProcessID      int    `json:"ProcessId"`
	Name           string `json:"Name"`
	ExecutablePath string `json:"ExecutablePath"`
	CommandLine    string `json:"CommandLine"`
}

type windowsStopTargets struct {
	MainDesktopPIDs  []int
	DesktopPIDs      []int
	AllTrackedPIDs   []int
	UserDataDirs     []string
	ConnectedMatched bool
}

const maxAppStorageReadBytes = 16 * 1024 * 1024

// splitWindowsCommandLineArgs splits a Windows command line into arguments following
// CommandLineToArgvW quote/backslash rules so paths containing spaces are preserved.
func splitWindowsCommandLineArgs(cmdline string) []string {
	var args []string
	var cur strings.Builder
	inToken := false
	inQuotes := false

	for i := 0; i < len(cmdline); {
		ch := cmdline[i]
		if !inQuotes && (ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n') {
			if inToken {
				args = append(args, cur.String())
				cur.Reset()
				inToken = false
			}
			i++
			continue
		}
		inToken = true
		if ch == '\\' {
			slashes := 0
			for i < len(cmdline) && cmdline[i] == '\\' {
				slashes++
				i++
			}
			if i < len(cmdline) && cmdline[i] == '"' {
				for j := 0; j < slashes/2; j++ {
					cur.WriteByte('\\')
				}
				if slashes%2 == 1 {
					cur.WriteByte('"')
				} else {
					inQuotes = !inQuotes
				}
				i++
			} else {
				for j := 0; j < slashes; j++ {
					cur.WriteByte('\\')
				}
			}
			continue
		}
		if ch == '"' {
			inQuotes = !inQuotes
			i++
			continue
		}
		cur.WriteByte(ch)
		i++
	}
	if inToken {
		args = append(args, cur.String())
	}
	return args
}

// extractWindowsUserDataDir returns the --user-data-dir argument from an Electron command line if present.
func extractWindowsUserDataDir(cmdline string) string {
	args := splitWindowsCommandLineArgs(cmdline)
	const prefix = "--user-data-dir="
	for i := 0; i < len(args); i++ {
		arg := strings.TrimSpace(args[i])
		lower := strings.ToLower(arg)
		if strings.HasPrefix(lower, prefix) {
			val := strings.Trim(strings.TrimSpace(arg[len(prefix):]), `"'`)
			if val != "" {
				return val
			}
		} else if lower == "--user-data-dir" && i+1 < len(args) {
			next := strings.Trim(strings.TrimSpace(args[i+1]), `"'`)
			if next != "" && !strings.HasPrefix(next, "-") {
				return next
			}
		}
	}
	return ""
}

// parseAppStorageRunInBackground inspects Antigravity's app_storage.json content (read-only)
// and reports whether SettingKey.RUN_IN_BACKGROUND ("runInBackground" / "Keep in menu bar") is enabled.
func parseAppStorageRunInBackground(raw []byte) bool {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || !strings.HasPrefix(trimmed, "{") {
		return false
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(trimmed), &doc); err != nil {
		return false
	}
	val, ok := doc["runInBackground"]
	if !ok || val == nil {
		return false
	}
	switch v := val.(type) {
	case bool:
		return v
	case string:
		return strings.EqualFold(strings.TrimSpace(v), "true")
	default:
		return false
	}
}

// windowsAppStorageCandidatePaths resolves read-only candidate paths for Antigravity's app_storage.json
// on Windows. If explicit --user-data-dir flags were observed on the running desktop process, only those
// directories are inspected; in strict profile mode without an observed --user-data-dir it fails closed.
func windowsAppStorageCandidatePaths(explicitUserDataDirs []string, strictMode bool, appDataEnv, homeDir string) []string {
	var paths []string
	seen := make(map[string]bool)
	addDir := func(dir string) {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			return
		}
		p := filepath.Join(dir, "app_storage.json")
		key := normalizeWinPathLower(p)
		if key == "" || seen[key] {
			return
		}
		seen[key] = true
		paths = append(paths, p)
	}

	if len(explicitUserDataDirs) > 0 {
		for _, dir := range explicitUserDataDirs {
			addDir(dir)
		}
		return paths
	}
	if strictMode {
		return nil
	}
	if appData := strings.TrimSpace(appDataEnv); appData != "" {
		addDir(filepath.Join(appData, "Antigravity"))
		addDir(filepath.Join(appData, "Antigravity IDE"))
	}
	if home := strings.TrimSpace(homeDir); home != "" {
		addDir(filepath.Join(home, "AppData", "Roaming", "Antigravity"))
		addDir(filepath.Join(home, "AppData", "Roaming", "Antigravity IDE"))
	}
	return paths
}

// detectWindowsKeepInMenuBar performs a bounded read-only inspection of candidate app_storage.json
// files and returns true if any confirms runInBackground is enabled.
func detectWindowsKeepInMenuBar(candidatePaths []string) bool {
	for _, p := range candidatePaths {
		fi, err := os.Stat(p)
		if err != nil || !fi.Mode().IsRegular() || fi.Size() <= 0 || fi.Size() > maxAppStorageReadBytes {
			continue
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if parseAppStorageRunInBackground(raw) {
			return true
		}
	}
	return false
}

func isWindowsStopDesktopName(nameLower string) bool {
	return nameLower == "antigravity.exe" || nameLower == "antigravity ide.exe" || nameLower == "antigravity-ide.exe"
}

func isWindowsStopIgnoredName(nameLower string) bool {
	return nameLower == "cockpit-tools.exe" || nameLower == "mgy.exe" || strings.HasPrefix(nameLower, "multigravity")
}

func normalizeWinPathLower(p string) string {
	p = strings.Trim(strings.TrimSpace(p), `"'`)
	if p == "" {
		return ""
	}
	return strings.ToLower(strings.ReplaceAll(p, "/", `\`))
}

func parseWindowsStopTargets(jsonOut string, selfPID int, customAppPath, strictTarget string, connectedPID int) windowsStopTargets {
	var out windowsStopTargets
	trimmed := strings.TrimSpace(jsonOut)
	if trimmed == "" || trimmed == "null" {
		return out
	}
	var procs []winStopProcInfo
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &procs); err != nil {
			return out
		}
	} else if strings.HasPrefix(trimmed, "{") {
		var single winStopProcInfo
		if err := json.Unmarshal([]byte(trimmed), &single); err != nil {
			return out
		}
		procs = append(procs, single)
	} else {
		return out
	}

	strictNorm := normalizeWinPathLower(strictTarget)
	customNorm := ""
	if strictNorm == "" {
		customNorm = normalizeWinPathLower(customAppPath)
	}

	seenAll := make(map[int]bool)
	seenDesktop := make(map[int]bool)
	seenMain := make(map[int]bool)
	seenUserData := make(map[string]bool)
	recordUserDataDir := func(cmdline string) {
		if dir := extractWindowsUserDataDir(cmdline); dir != "" {
			key := normalizeWinPathLower(dir)
			if key != "" && !seenUserData[key] {
				seenUserData[key] = true
				out.UserDataDirs = append(out.UserDataDirs, dir)
			}
		}
	}
	for _, p := range procs {
		if p.ProcessID <= 0 || p.ProcessID == selfPID || seenAll[p.ProcessID] {
			continue
		}
		nameLower := strings.ToLower(strings.TrimSpace(p.Name))
		if nameLower == "" || isWindowsStopIgnoredName(nameLower) {
			continue
		}
		cmdline := strings.TrimSpace(p.CommandLine)
		if cmdline != "" && ShouldExcludeProcessCmdline(cmdline) {
			continue
		}
		exeNorm := normalizeWinPathLower(p.ExecutablePath)

		if strictNorm != "" {
			if exeNorm != "" && exeNorm == strictNorm {
				seenAll[p.ProcessID] = true
				out.AllTrackedPIDs = append(out.AllTrackedPIDs, p.ProcessID)
				if !seenDesktop[p.ProcessID] {
					seenDesktop[p.ProcessID] = true
					out.DesktopPIDs = append(out.DesktopPIDs, p.ProcessID)
				}
				if !strings.Contains(strings.ToLower(cmdline), "--type=") && !seenMain[p.ProcessID] {
					seenMain[p.ProcessID] = true
					out.MainDesktopPIDs = append(out.MainDesktopPIDs, p.ProcessID)
				}
				recordUserDataDir(cmdline)
				continue
			}
			if connectedPID > 0 && p.ProcessID == connectedPID && (strings.HasPrefix(nameLower, "language_server") || nameLower == "agy.exe" || nameLower == "antigravity-cli.exe") {
				if cmdline == "" {
					seenAll[p.ProcessID] = true
					out.AllTrackedPIDs = append(out.AllTrackedPIDs, p.ProcessID)
					out.ConnectedMatched = true
				} else if ok, _ := ClassifyLanguageServerCmdline(cmdline); ok {
					seenAll[p.ProcessID] = true
					out.AllTrackedPIDs = append(out.AllTrackedPIDs, p.ProcessID)
					out.ConnectedMatched = true
				}
			}
			continue
		}

		isDesktop := isWindowsStopDesktopName(nameLower) || (customNorm != "" && exeNorm != "" && exeNorm == customNorm)
		if isDesktop {
			seenAll[p.ProcessID] = true
			out.AllTrackedPIDs = append(out.AllTrackedPIDs, p.ProcessID)
			if !seenDesktop[p.ProcessID] {
				seenDesktop[p.ProcessID] = true
				out.DesktopPIDs = append(out.DesktopPIDs, p.ProcessID)
			}
			if !strings.Contains(strings.ToLower(cmdline), "--type=") && !seenMain[p.ProcessID] {
				seenMain[p.ProcessID] = true
				out.MainDesktopPIDs = append(out.MainDesktopPIDs, p.ProcessID)
			}
			recordUserDataDir(cmdline)
			continue
		}

		if strings.HasPrefix(nameLower, "language_server") {
			if cmdline != "" {
				if ok, _ := ClassifyLanguageServerCmdline(cmdline); !ok {
					continue
				}
			}
			seenAll[p.ProcessID] = true
			out.AllTrackedPIDs = append(out.AllTrackedPIDs, p.ProcessID)
			if p.ProcessID == connectedPID {
				out.ConnectedMatched = true
			}
			continue
		}
		if connectedPID > 0 && p.ProcessID == connectedPID && (nameLower == "agy.exe" || nameLower == "antigravity-cli.exe") {
			if cmdline != "" {
				if ok, _ := ClassifyLanguageServerCmdline(cmdline); !ok {
					continue
				}
			}
			seenAll[p.ProcessID] = true
			out.AllTrackedPIDs = append(out.AllTrackedPIDs, p.ProcessID)
			out.ConnectedMatched = true
		}
	}
	return out
}

func parseWindowsStopTasklistCSV(csvOut string, selfPID int, customAppPath, strictTarget string) windowsStopTargets {
	var out windowsStopTargets
	if strings.TrimSpace(strictTarget) != "" {
		// tasklist CSV lacks full ExecutablePath, so strict profile mode fails closed on CSV fallback.
		return out
	}
	customBase := ""
	if customAppPath != "" {
		b := strings.ToLower(filepath.Base(strings.ReplaceAll(strings.TrimSpace(customAppPath), `\`, "/")))
		if strings.HasSuffix(b, ".exe") && !isWindowsStopIgnoredName(b) {
			customBase = b
		}
	}
	r := csv.NewReader(strings.NewReader(csvOut))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	seenAll := make(map[int]bool)
	for {
		rec, err := r.Read()
		if err != nil {
			break
		}
		if len(rec) < 2 {
			continue
		}
		nameLower := strings.ToLower(strings.TrimSpace(rec[0]))
		if nameLower == "" || isWindowsStopIgnoredName(nameLower) {
			continue
		}
		pid, convErr := strconv.Atoi(strings.TrimSpace(rec[1]))
		if convErr != nil || pid <= 0 || pid == selfPID || seenAll[pid] {
			continue
		}
		if isWindowsStopDesktopName(nameLower) || (customBase != "" && nameLower == customBase) {
			seenAll[pid] = true
			out.AllTrackedPIDs = append(out.AllTrackedPIDs, pid)
			out.DesktopPIDs = append(out.DesktopPIDs, pid)
			out.MainDesktopPIDs = append(out.MainDesktopPIDs, pid)
		} else if strings.HasPrefix(nameLower, "language_server") {
			seenAll[pid] = true
			out.AllTrackedPIDs = append(out.AllTrackedPIDs, pid)
		}
	}
	return out
}

func waitUntilStopCondition(ctx context.Context, timeout time.Duration, pollInterval time.Duration, isExited func() bool) bool {
	if isExited() {
		return true
	}
	if timeout <= 0 {
		timeout = defaultDesktopStopWaitTimeout
	}
	if pollInterval <= 0 {
		pollInterval = 250 * time.Millisecond
	}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return isExited()
		case <-deadline.C:
			return isExited()
		case <-ticker.C:
			if isExited() {
				return true
			}
		}
	}
}

func isCurrentOSStopSupported() bool {
	return runtime.GOOS == "darwin" || runtime.GOOS == "windows" || runtime.GOOS == "linux"
}
