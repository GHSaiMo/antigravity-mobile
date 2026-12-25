package inspector

import (
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

// ProcessDetails describes the running language_server process as far as the OS lets us see it.
type ProcessDetails struct {
	// ExecutablePath is the absolute path of the language_server binary ("" when it cannot be determined).
	ExecutablePath string
	// Version is the Antigravity version the process was started with (--override_ide_version), "" when unknown.
	Version string
	// CommandLine is the OS process command line when readable ("" when unknown).
	CommandLine string
}

var (
	versionArgRegex         = regexp.MustCompile(`--override_ide_version[=\s]+([0-9][0-9A-Za-z._-]*)`)
	headlessArgRegex        = regexp.MustCompile(`(?:^|\s)--headless(?:$|\s|=)`)
	hubArgRegex             = regexp.MustCompile(`(?:^|\s)--hub(?:$|\s|=)`)
	remoteControlServeRegex = regexp.MustCompile(`(?i)(?:^|\s)remote-control\s+serve(?:$|\s)`)
)

// VersionFromCommandLine extracts the Antigravity version from a language_server command line.
func VersionFromCommandLine(cmdline string) string {
	if m := versionArgRegex.FindStringSubmatch(cmdline); len(m) > 1 {
		return m[1]
	}
	return ""
}

func excludeHeadlessProcesses() bool {
	raw := strings.TrimSpace(os.Getenv("MGY_EXCLUDE_HEADLESS"))
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("MULTIGRAVITY_EXCLUDE_HEADLESS"))
	}
	switch strings.ToLower(raw) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

func excludeProcessPatterns() []string {
	raw := strings.TrimSpace(os.Getenv("MGY_EXCLUDE_PROCESS_PATTERNS"))
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("MULTIGRAVITY_EXCLUDE_PROCESS_PATTERNS"))
	}
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	patterns := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.ToLower(strings.TrimSpace(p))
		if p != "" {
			patterns = append(patterns, p)
		}
	}
	return patterns
}

// ShouldExcludeProcessCmdline reports whether a process command line should be excluded from
// Antigravity discovery and lifecycle management. Generic OS/helper noise (grep, <defunct>,
// multicall) is always skipped; optional user-specific exclusions are controlled via
// MGY_EXCLUDE_HEADLESS (or MULTIGRAVITY_EXCLUDE_HEADLESS) and MGY_EXCLUDE_PROCESS_PATTERNS
// (or MULTIGRAVITY_EXCLUDE_PROCESS_PATTERNS, comma-separated case-insensitive substrings).
func ShouldExcludeProcessCmdline(cmdline string) bool {
	if cmdline == "" ||
		strings.Contains(cmdline, "grep") ||
		strings.Contains(cmdline, "<defunct>") ||
		strings.Contains(cmdline, "multicall") {
		return true
	}
	if excludeHeadlessProcesses() && headlessArgRegex.MatchString(cmdline) {
		return true
	}
	if patterns := excludeProcessPatterns(); len(patterns) > 0 {
		lower := strings.ToLower(cmdline)
		for _, pat := range patterns {
			if strings.Contains(lower, pat) {
				return true
			}
		}
	}
	return false
}

func baseFromAnyOSPath(p string) string {
	p = strings.Trim(strings.TrimSpace(p), `"'`)
	if p == "" {
		return ""
	}
	if idx := strings.LastIndexAny(p, `/\`); idx != -1 {
		return p[idx+1:]
	}
	return p
}

// IsAntigravityCLIBase reports whether an executable basename belongs to the Antigravity CLI
// (`agy` / `antigravity-cli`) binary.
func IsAntigravityCLIBase(base string) bool {
	switch strings.ToLower(strings.Trim(strings.TrimSpace(base), `"'`)) {
	case "agy", "agy.exe", "antigravity-cli", "antigravity-cli.exe":
		return true
	default:
		return false
	}
}

func isAntigravityCLIBase(base string) bool {
	return IsAntigravityCLIBase(base)
}

// IsAntigravityCLIDataDir reports whether dir points to an Antigravity CLI data directory
// (such as ~/.gemini/antigravity-cli or ~/.gemini/antigravity-cli/daemon).
func IsAntigravityCLIDataDir(dir string) bool {
	trimmed := strings.TrimRight(strings.TrimSpace(dir), `/\`)
	if trimmed == "" {
		return false
	}
	base := strings.ToLower(baseFromAnyOSPath(trimmed))
	if base == "antigravity-cli" {
		return true
	}
	if base == "daemon" {
		if idx := strings.LastIndexAny(trimmed, `/\`); idx > 0 {
			parent := strings.TrimRight(trimmed[:idx], `/\`)
			return strings.EqualFold(baseFromAnyOSPath(parent), "antigravity-cli")
		}
	}
	return false
}

// IsAntigravityIDEHubProcess reports whether an executable path and command line belong to
// Antigravity IDE's `agy --hub` process (as opposed to standalone Antigravity CLI modes such as
// `remote-control serve` or `server [run]`, or Desktop's `language_server` binary).
func IsAntigravityIDEHubProcess(exePath, cmdline string) bool {
	cmd := strings.TrimSpace(cmdline)
	if cmd == "" || !hubArgRegex.MatchString(cmd) || remoteControlServeRegex.MatchString(cmd) {
		return false
	}
	return IsAntigravityCLIBase(baseFromAnyOSPath(exePath)) || IsAntigravityCLIBase(ExtractCmdExecutableBase(cmd))
}

// IsAntigravityCLIProcess reports whether an executable path or command line belongs to the
// standalone Antigravity CLI binary (`agy` / `antigravity-cli`), excluding Antigravity IDE's
// `agy --hub` process and Antigravity Desktop's `language_server` binary.
func IsAntigravityCLIProcess(exePath, cmdline string) bool {
	cmd := strings.TrimSpace(cmdline)
	if cmd != "" {
		if remoteControlServeRegex.MatchString(cmd) {
			return true
		}
		if hubArgRegex.MatchString(cmd) {
			return false
		}
		if IsAntigravityCLIBase(ExtractCmdExecutableBase(cmd)) {
			return true
		}
	}
	return IsAntigravityCLIBase(baseFromAnyOSPath(exePath))
}

// IsAntigravityProcessBase reports whether an executable basename belongs to an Antigravity
// language_server binary or the Antigravity CLI (agy / antigravity-cli) binary.
func IsAntigravityProcessBase(base string) bool {
	lower := strings.ToLower(strings.Trim(strings.TrimSpace(base), `"'`))
	if lower == "" {
		return false
	}
	return strings.Contains(lower, "language_server") || isAntigravityCLIBase(lower)
}

// IsPOSIXAntigravityDesktopBase reports whether an executable basename belongs to the
// Antigravity Desktop binary on Linux/POSIX (`antigravity`, `antigravity-app`, `antigravity-ide`).
func IsPOSIXAntigravityDesktopBase(base string) bool {
	switch strings.ToLower(strings.Trim(strings.TrimSpace(base), `"'`)) {
	case "antigravity", "antigravity-app", "antigravity-ide":
		return true
	default:
		return false
	}
}

func isAllDigitsASCII(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func nextShellToken(s string) (string, string) {
	s = strings.TrimLeft(s, " \t")
	if s == "" {
		return "", ""
	}
	if s[0] == '"' || s[0] == '\'' {
		quote := s[0]
		if end := strings.IndexByte(s[1:], quote); end != -1 {
			tok := s[1 : 1+end]
			rest := strings.TrimLeft(s[1+end+1:], " \t")
			return tok, rest
		}
	}
	if sp := strings.IndexAny(s, " \t"); sp != -1 {
		return s[:sp], strings.TrimLeft(s[sp+1:], " \t")
	}
	return s, ""
}

func isEnvAssignmentToken(tok string) bool {
	eq := strings.IndexByte(tok, '=')
	if eq <= 0 {
		return false
	}
	name := tok[:eq]
	for i := 0; i < len(name); i++ {
		c := name[i]
		isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
		isDigit := c >= '0' && c <= '9'
		if (i == 0 && !isAlpha) || (i > 0 && !isAlpha && !isDigit) {
			return false
		}
	}
	return true
}

// stripAllowedWrapperPrefix strips an explicit, narrow allowlist of transparent proxy / env
// launcher prefixes (proxychains, proxychains4, proxychains-ng, graftcp, env) so that
// Antigravity language_server processes launched via proxy-injection scripts remain discoverable,
// while arbitrary script wrappers (python3, sh, node, etc.) continue to be rejected.
func stripAllowedWrapperPrefix(s string) string {
	cur := strings.TrimSpace(s)
	for depth := 0; depth < 4 && cur != ""; depth++ {
		tok, rest := nextShellToken(cur)
		if tok == "" {
			break
		}
		base := strings.ToLower(baseFromAnyOSPath(tok))
		switch base {
		case "proxychains", "proxychains4", "proxychains-ng":
			next := rest
			for next != "" {
				flagTok, after := nextShellToken(next)
				if !strings.HasPrefix(flagTok, "-") {
					break
				}
				next = after
				if flagTok == "--" {
					break
				}
				if flagTok == "-f" {
					_, next = nextShellToken(next)
				}
			}
			cur = next
		case "graftcp":
			next := rest
			for next != "" {
				flagTok, after := nextShellToken(next)
				if !strings.HasPrefix(flagTok, "-") {
					break
				}
				next = after
				if flagTok == "--" {
					break
				}
				if !strings.Contains(flagTok, "=") {
					switch flagTok {
					case "-a", "-p", "-c", "-f", "-l", "-s", "--config", "--listen", "--socks5", "--http_proxy":
						_, next = nextShellToken(next)
					}
				}
			}
			cur = next
		case "env":
			next := rest
			for next != "" {
				t, after := nextShellToken(next)
				if t == "" {
					break
				}
				if t == "--" {
					next = after
					break
				}
				if t == "-u" || t == "--unset" {
					_, next = nextShellToken(after)
					continue
				}
				if t == "-i" || t == "-0" || t == "--ignore-environment" || strings.HasPrefix(t, "--unset=") {
					next = after
					continue
				}
				if isEnvAssignmentToken(t) {
					next = after
					continue
				}
				break
			}
			cur = next
		default:
			return cur
		}
	}
	return cur
}

// ExtractCmdExecutableBase extracts the executable basename from either a raw command line
// or a `ps -eo pid,command` line (which starts with a numeric PID column).
func ExtractCmdExecutableBase(cmdline string) string {
	s := strings.TrimSpace(cmdline)
	if s == "" {
		return ""
	}
	// Strip leading numeric PID column when invoked on `ps -eo pid,command` output.
	if sp := strings.IndexAny(s, " \t"); sp > 0 && isAllDigitsASCII(s[:sp]) {
		s = strings.TrimSpace(s[sp+1:])
	}
	s = stripAllowedWrapperPrefix(s)
	if s == "" {
		return ""
	}
	// Handle quoted executable paths (e.g. Windows `"C:\Program Files\agy\agy.exe" --csrf_token=...`).
	if s[0] == '"' || s[0] == '\'' {
		quote := s[0]
		if end := strings.IndexByte(s[1:], quote); end != -1 {
			return baseFromAnyOSPath(s[1 : 1+end])
		}
	}
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return ""
	}
	firstBase := baseFromAnyOSPath(fields[0])
	if IsAntigravityProcessBase(firstBase) {
		return firstBase
	}
	// Fallback for unquoted paths containing spaces (e.g. `/Users/my user/bin/agy --csrf_token=...`):
	// inspect the prefix before the first CLI flag, `remote-control`, or `server` subcommand only
	// when the command starts with a path separator or drive letter AND the prefix does not contain
	// separate arguments (such as ` -c`, ` /other/path`, or embedded quotes from wrappers like
	// `python3` or `sh`).
	if strings.HasPrefix(s, "/") || strings.HasPrefix(s, `\`) || (len(s) >= 3 && s[1] == ':' && (s[2] == '\\' || s[2] == '/')) {
		cut := len(s)
		for _, marker := range []string{" --", "\t--", " remote-control", "\tremote-control", " server", "\tserver"} {
			if idx := strings.Index(strings.ToLower(s), marker); idx != -1 && idx < cut {
				cut = idx
			}
		}
		prefix := s[:cut]
		if !strings.Contains(prefix, " /") &&
			!strings.Contains(prefix, "\t/") &&
			!strings.Contains(prefix, ` \`) &&
			!strings.Contains(prefix, "\t\\") &&
			!strings.Contains(prefix, " -") &&
			!strings.Contains(prefix, "\t-") &&
			!strings.ContainsAny(prefix, `"'`) {
			if candidate := baseFromAnyOSPath(prefix); IsAntigravityProcessBase(candidate) {
				return candidate
			}
		}
	}
	return firstBase
}

func preferredTarget() string {
	raw := strings.TrimSpace(os.Getenv("MGY_PREFER_TARGET"))
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("MULTIGRAVITY_PREFER_TARGET"))
	}
	switch strings.ToLower(raw) {
	case "app", "ide", "cli":
		return strings.ToLower(raw)
	default:
		return ""
	}
}

func applyPreferredTargetBoost(cmdline string, basePriority int) int {
	prefer := preferredTarget()
	if prefer == "" || cmdline == "" {
		return basePriority
	}
	isHeadless := headlessArgRegex.MatchString(cmdline)
	isLS := strings.Contains(cmdline, "language_server")
	isIDEHub := IsAntigravityIDEHubProcess("", cmdline)
	isIDEApp := strings.Contains(cmdline, "Antigravity IDE.app/")
	isDesktopApp := isLS && !isHeadless && !isIDEApp && !isIDEHub
	isIDE := isIDEHub || (isLS && !isHeadless && isIDEApp)
	isCLI := !isIDE && IsAntigravityCLIProcess("", cmdline)

	switch prefer {
	case "app":
		if isDesktopApp {
			return basePriority + 20
		}
	case "ide":
		if isIDE {
			return basePriority + 20
		}
	case "cli":
		if isCLI {
			return basePriority + 20
		}
	}
	return basePriority
}

// cliGlobalFlagTakesValue reports whether an Antigravity CLI global flag consumes the next
// argument token when not written in `--flag=value` form.
func cliGlobalFlagTakesValue(flagTok string) bool {
	switch strings.ToLower(strings.TrimSpace(flagTok)) {
	case "--add-dir", "--agent", "--conversation", "-r", "--resume", "--effort",
		"--hub-port", "--input-format", "--json-schema", "--log-file", "--mode",
		"--model", "--output-format", "--print-timeout", "--project", "--settings",
		"--csrf_token", "--app_data_dir", "--cli_dir_name":
		return true
	default:
		return false
	}
}

// isCLIServerRunCmdline reports whether an Antigravity CLI (`agy` / `antigravity-cli`) command
// line launches the long-lived shared local CLI server (`agy [flags] server` or
// `agy [flags] server run`), while strictly rejecting short-lived control subcommands
// (`server start|status|stop|restart|help`), help flags (`-h`/`--help`), and unrelated prompts
// or subcommands that happen to mention the word "server".
func isCLIServerRunCmdline(cmdline string) bool {
	s := strings.TrimSpace(cmdline)
	if s == "" {
		return false
	}
	if sp := strings.IndexAny(s, " \t"); sp > 0 && isAllDigitsASCII(s[:sp]) {
		s = strings.TrimSpace(s[sp+1:])
	}
	s = stripAllowedWrapperPrefix(s)
	if s == "" {
		return false
	}

	// Strip executable token (supporting quoted paths and unquoted paths containing spaces).
	var rest string
	if s[0] == '"' || s[0] == '\'' {
		_, rest = nextShellToken(s)
	} else {
		tok, after := nextShellToken(s)
		if isAntigravityCLIBase(baseFromAnyOSPath(tok)) {
			rest = after
		} else if strings.HasPrefix(s, "/") || strings.HasPrefix(s, `\`) || (len(s) >= 3 && s[1] == ':' && (s[2] == '\\' || s[2] == '/')) {
			lower := strings.ToLower(s)
			cut := len(s)
			for _, marker := range []string{" --", "\t--", " server", "\tserver"} {
				if idx := strings.Index(lower, marker); idx != -1 && idx < cut {
					cut = idx
				}
			}
			if cut < len(s) && isAntigravityCLIBase(baseFromAnyOSPath(s[:cut])) {
				rest = strings.TrimSpace(s[cut:])
			} else {
				return false
			}
		} else {
			return false
		}
	}

	inServerSubcmd := false
	seenServerAction := false
	for rest != "" {
		tok, after := nextShellToken(rest)
		rest = after
		if tok == "" {
			continue
		}
		lower := strings.ToLower(tok)
		if !inServerSubcmd {
			if tok == "--" {
				return false
			}
			if strings.HasPrefix(tok, "-") {
				if lower == "-h" || lower == "--help" || lower == "-p" || lower == "--print" || lower == "--prompt" || lower == "-i" || lower == "--prompt-interactive" {
					return false
				}
				if !strings.Contains(tok, "=") && cliGlobalFlagTakesValue(lower) {
					_, rest = nextShellToken(rest)
				}
				continue
			}
			if lower == "server" {
				inServerSubcmd = true
				continue
			}
			// First positional token is another subcommand (e.g. remote-control, agentview, mcp, login).
			return false
		}

		// Inside `server` subcommand: inspect flags and optional action (`run` or bare default).
		if strings.HasPrefix(tok, "-") {
			if lower == "-h" || lower == "--help" {
				return false
			}
			continue
		}
		if !seenServerAction {
			seenServerAction = true
			if lower == "run" {
				continue
			}
			// Reject `start`, `status`, `stop`, `restart`, `help`, or any unknown subcommand.
			return false
		}
		// Unexpected extra positional arguments after `server run`.
		return false
	}
	return inServerSubcmd
}

// ClassifyLanguageServerCmdline evaluates a process command line for fallback process-table discovery.
// It returns (ok, priority) where higher priority prefers the official Desktop GUI language_server
// (--host_bridge_url / --csrf_token / Antigravity.app bundle) over Antigravity CLI (agy /
// antigravity-cli) and headless instances. User-configured exclusions (MGY_EXCLUDE_HEADLESS /
// MGY_EXCLUDE_PROCESS_PATTERNS) are rejected immediately, and MGY_PREFER_TARGET (app|ide|cli)
// optionally boosts the preferred target family.
func ClassifyLanguageServerCmdline(cmdline string) (bool, int) {
	if ShouldExcludeProcessCmdline(cmdline) {
		return false, 0
	}

	isHeadless := headlessArgRegex.MatchString(cmdline)

	if strings.Contains(cmdline, "language_server") {
		if isHeadless {
			priority := 1
			if csrfRegex.MatchString(cmdline) {
				priority++
			}
			return true, applyPreferredTargetBoost(cmdline, priority)
		}
		priority := 3
		if strings.Contains(cmdline, "--host_bridge_url") {
			priority += 4
		}
		if csrfRegex.MatchString(cmdline) {
			priority += 2
		}
		if strings.Contains(cmdline, "Antigravity.app/") {
			priority += 3
		} else if strings.Contains(cmdline, "Antigravity IDE.app/") {
			priority += 2
		}
		return true, applyPreferredTargetBoost(cmdline, priority)
	}

	// Antigravity CLI (agy / antigravity-cli) embeds language_server inside a single binary.
	// Require --csrf_token, `remote-control serve`, or `server [run]` (v1.6.0+ shared CLI server)
	// so short-lived CLI helper commands are skipped.
	base := ExtractCmdExecutableBase(cmdline)
	if !isAntigravityCLIBase(base) {
		return false, 0
	}
	hasCSRF := csrfRegex.MatchString(cmdline)
	hasRemoteServe := remoteControlServeRegex.MatchString(cmdline)
	hasServerRun := isCLIServerRunCmdline(cmdline)
	if !hasCSRF && !hasRemoteServe && !hasServerRun {
		return false, 0
	}
	if isHeadless {
		return true, applyPreferredTargetBoost(cmdline, 1)
	}
	priority := 2
	if hasCSRF {
		priority++
	}
	if hasRemoteServe || hasServerRun {
		priority++
	}
	return true, applyPreferredTargetBoost(cmdline, priority)
}

// ClassifyDaemonProcessCmdline evaluates the owning process command line of a daemon discovery file
// ({hub,ls}_*.json). Unlike fallback process-table scanning:
//   - An empty/unreadable command line (e.g. elevated process on Windows or mock PIDs in tests) is
//     accepted with neutral priority 0 rather than excluded.
//   - Explicit exclusions (ShouldExcludeProcessCmdline: MGY_EXCLUDE_PROCESS_PATTERNS,
//     MGY_EXCLUDE_HEADLESS, multicall, etc.) are rejected immediately.
//   - Antigravity IDE's `agy --hub` (whose CSRF token lives in hub_*.json instead of CLI flags) is
//     accepted at lower priority than Desktop GUI language_server so IDE-only users still work while
//     dual App+IDE setups prefer Desktop App by default (overridable via MGY_PREFER_TARGET=ide|cli).
func ClassifyDaemonProcessCmdline(cmdline string) (bool, int) {
	cmdline = strings.TrimSpace(cmdline)
	if cmdline == "" {
		return true, 0
	}
	if ShouldExcludeProcessCmdline(cmdline) {
		return false, 0
	}
	if ok, prio := ClassifyLanguageServerCmdline(cmdline); ok {
		return true, prio
	}
	base := ExtractCmdExecutableBase(cmdline)
	if isAntigravityCLIBase(base) {
		if headlessArgRegex.MatchString(cmdline) {
			return true, applyPreferredTargetBoost(cmdline, 1)
		}
		prio := 2
		if csrfRegex.MatchString(cmdline) {
			prio++
		}
		return true, applyPreferredTargetBoost(cmdline, prio)
	}
	// Unknown/unrelated or renamed binary: accept at lowest neutral priority 0 so live recognized
	// Antigravity processes always sort ahead.
	return true, 0
}

type cachedProcessDetails struct {
	details   ProcessDetails
	expiresAt time.Time
}

type cachedCmdline struct {
	cmdline   string
	expiresAt time.Time
}

var (
	procDetailsCacheMu sync.RWMutex
	procDetailsCache   = make(map[int]cachedProcessDetails)

	procCmdlineCacheMu sync.RWMutex
	procCmdlineCache   = make(map[int]cachedCmdline)
)

func getCachedCmdline(pid int, now time.Time) (string, bool) {
	if pid <= 0 {
		return "", false
	}
	procCmdlineCacheMu.RLock()
	entry, ok := procCmdlineCache[pid]
	procCmdlineCacheMu.RUnlock()
	if ok && now.Before(entry.expiresAt) {
		return entry.cmdline, true
	}
	procDetailsCacheMu.RLock()
	dEntry, dok := procDetailsCache[pid]
	procDetailsCacheMu.RUnlock()
	if dok && now.Before(dEntry.expiresAt) && dEntry.details.CommandLine != "" {
		return dEntry.details.CommandLine, true
	}
	return "", false
}

func setCachedCmdline(pid int, cmdline string, ttl time.Duration) {
	if pid <= 0 || cmdline == "" {
		return
	}
	now := time.Now()
	procCmdlineCacheMu.Lock()
	if len(procCmdlineCache) >= 128 {
		procCmdlineCache = make(map[int]cachedCmdline)
	}
	procCmdlineCache[pid] = cachedCmdline{
		cmdline:   cmdline,
		expiresAt: now.Add(ttl),
	}
	procCmdlineCacheMu.Unlock()
}

// selfProcessCmdline returns the current process's command line directly from os.Args /
// os.Executable without spawning an external ps or PowerShell subprocess.
func selfProcessCmdline() string {
	cmd := strings.TrimSpace(strings.Join(os.Args, " "))
	if cmd != "" {
		return cmd
	}
	if exe, err := os.Executable(); err == nil {
		return strings.TrimSpace(exe)
	}
	return ""
}

// LookupProcessDetails returns the executable path, version, and command line of the process with
// the given PID. It never fails: whatever cannot be determined is left empty, and callers treat
// that as "unknown".
func LookupProcessDetails(pid int) ProcessDetails {
	if pid <= 0 {
		return ProcessDetails{}
	}
	now := time.Now()
	procDetailsCacheMu.RLock()
	entry, ok := procDetailsCache[pid]
	procDetailsCacheMu.RUnlock()
	if ok && now.Before(entry.expiresAt) {
		if pidAlive(pid) {
			return entry.details
		}
		procDetailsCacheMu.Lock()
		if cur, exists := procDetailsCache[pid]; exists && cur.expiresAt.Equal(entry.expiresAt) {
			delete(procDetailsCache, pid)
		}
		procDetailsCacheMu.Unlock()
		procCmdlineCacheMu.Lock()
		delete(procCmdlineCache, pid)
		procCmdlineCacheMu.Unlock()
		return ProcessDetails{}
	}

	d := lookupProcessDetails(pid)
	if d.ExecutablePath != "" || d.Version != "" || d.CommandLine != "" {
		procDetailsCacheMu.Lock()
		if len(procDetailsCache) >= 64 {
			procDetailsCache = make(map[int]cachedProcessDetails)
		}
		procDetailsCache[pid] = cachedProcessDetails{
			details:   d,
			expiresAt: now.Add(30 * time.Second),
		}
		procDetailsCacheMu.Unlock()
		if d.CommandLine != "" {
			setCachedCmdline(pid, d.CommandLine, 30*time.Second)
		}
	}
	return d
}
