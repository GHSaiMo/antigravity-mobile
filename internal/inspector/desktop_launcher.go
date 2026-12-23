package inspector

import (
	"errors"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"antigravity-mobile/internal/config"
)

// Machine-readable reason codes returned when desktop upstream launching is unavailable or rejected.
const (
	LaunchReasonAppNotFound           = "app_not_found"
	LaunchReasonNonInteractiveSession = "non_interactive_session"
	LaunchReasonGUISessionUnavailable = "gui_session_unavailable"
	LaunchReasonUnsupportedOS         = "unsupported_os"
	LaunchReasonProfileIsolated       = "profile_remote_launch_disabled"
)

// Sentinel errors returned by LaunchDesktopApp so HTTP handlers can map them to structured codes.
var (
	ErrDesktopAppNotFound           = errors.New("antigravity desktop app not found")
	ErrDesktopNonInteractiveSession = errors.New("gateway is running in a non-interactive session (Windows Session 0)")
	ErrDesktopGUISessionUnavailable = errors.New("no active graphical desktop session available")
	ErrDesktopUnsupportedOS         = errors.New("desktop launch is not supported on this OS")
	ErrDesktopProfileIsolated       = errors.New("remote desktop launch is disabled in isolated profile mode")
)

// DesktopLaunchCapability reports whether this host can launch the local Antigravity Desktop app
// (or a managed Linux systemd user service) from the current gateway process context.
type DesktopLaunchCapability struct {
	CanLaunch bool
	// AppPath is the resolved local bundle/binary path (or "systemd:<unit>" on Linux).
	// Never return this raw host path directly to remote HTTP clients.
	AppPath string
	// Reason is a sanitized machine-readable code when CanLaunch is false.
	Reason string
}

// DesktopLaunchOptions holds optional launch-time parameters (strictly host-sourced, never client-controlled).
type DesktopLaunchOptions struct {
	// ProxyURL optionally passes validated proxy environment variables (e.g. from Cockpit global proxy config).
	ProxyURL string
	NoProxy  string
	// Background prefers launching without stealing foreground focus on macOS (`open -g`).
	Background bool
	// PreferredAppPath optionally hints which whitelisted Antigravity desktop/IDE binary was
	// running prior to an account-switch restart (ignored in strict profile mode or when
	// MGY_DESKTOP_APP_PATH is explicitly set).
	PreferredAppPath string
	// ExtraArgs optionally passes strictly whitelisted host-sourced launch flags
	// (currently loopback CDP flags such as --remote-debugging-port=<0..65535> and
	// --remote-debugging-address=127.0.0.1) captured from the Antigravity main process
	// prior to an account-switch restart so Cockpit Tools' Composer overlay can re-attach.
	// Never populated from remote client input; ignored in strict profile mode.
	ExtraArgs []string
}

func isASCIIUnsignedInt(s string) bool {
	if s == "" || len(s) > 5 {
		return false
	}
	if len(s) > 1 && s[0] == '0' {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isLoopbackDebugAddress(host string) bool {
	switch strings.ToLower(strings.TrimSpace(host)) {
	case "127.0.0.1", "localhost", "::1":
		return true
	default:
		return false
	}
}

// SanitizeDesktopExtraArgs enforces a strict host-side allowlist for desktop launch flags,
// accepting only loopback Chrome DevTools Protocol flags needed for Cockpit Tools' Composer
// overlay (--remote-debugging-port=<0..65535> and --remote-debugging-address=<loopback>).
// All other flags, non-loopback bind addresses, and control/quote characters are dropped.
func SanitizeDesktopExtraArgs(args []string) []string {
	if len(args) == 0 {
		return nil
	}
	var out []string
	hasPort := false
	hasAddr := false
	for _, raw := range args {
		arg := strings.TrimSpace(raw)
		if arg == "" || strings.ContainsAny(arg, " \t\r\n\x00\"'") {
			continue
		}
		if val, ok := strings.CutPrefix(arg, "--remote-debugging-port="); ok {
			if hasPort || !isASCIIUnsignedInt(val) {
				continue
			}
			port, err := strconv.Atoi(val)
			if err != nil || port < 0 || port > 65535 {
				continue
			}
			hasPort = true
			out = append(out, "--remote-debugging-port="+strconv.Itoa(port))
			continue
		}
		if val, ok := strings.CutPrefix(arg, "--remote-debugging-address="); ok {
			if hasAddr || !isLoopbackDebugAddress(val) {
				continue
			}
			hasAddr = true
			out = append(out, "--remote-debugging-address="+strings.ToLower(val))
			continue
		}
	}
	return out
}

func tokenizeDesktopCmdline(cmdline string) []string {
	var tokens []string
	var cur strings.Builder
	var quote byte
	flush := func() {
		if cur.Len() > 0 {
			tokens = append(tokens, cur.String())
			cur.Reset()
		}
	}
	for i := 0; i < len(cmdline); i++ {
		c := cmdline[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			} else {
				cur.WriteByte(c)
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
		case ' ', '\t', '\r', '\n':
			flush()
		default:
			cur.WriteByte(c)
		}
	}
	flush()
	return tokens
}

// IsElectronSubprocessCmdline reports whether cmdline belongs to a Chromium/Electron
// helper subprocess (--type=renderer, --type=gpu-process, --type=utility, etc.).
func IsElectronSubprocessCmdline(cmdline string) bool {
	tokens := tokenizeDesktopCmdline(cmdline)
	for i, tok := range tokens {
		if strings.HasPrefix(tok, "--type=") {
			return true
		}
		if tok == "--type" && i+1 < len(tokens) {
			return true
		}
	}
	return false
}

// ExtractWhitelistedDesktopExtraArgs parses an Antigravity main-process command line
// and returns strictly whitelisted loopback CDP launch flags (or nil for Electron
// subprocesses or when no allowlisted flags are present).
func ExtractWhitelistedDesktopExtraArgs(cmdline string) []string {
	cmdline = strings.TrimSpace(cmdline)
	if cmdline == "" || IsElectronSubprocessCmdline(cmdline) {
		return nil
	}
	tokens := tokenizeDesktopCmdline(cmdline)
	var raw []string
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		switch {
		case strings.HasPrefix(tok, "--remote-debugging-port="):
			raw = append(raw, tok)
		case tok == "--remote-debugging-port" && i+1 < len(tokens):
			raw = append(raw, "--remote-debugging-port="+tokens[i+1])
			i++
		case strings.HasPrefix(tok, "--remote-debugging-address="):
			raw = append(raw, tok)
		case tok == "--remote-debugging-address" && i+1 < len(tokens):
			raw = append(raw, "--remote-debugging-address="+tokens[i+1])
			i++
		}
	}
	return SanitizeDesktopExtraArgs(raw)
}

// IsSafeDesktopProxyURL validates a proxy URL before passing it via environment variables.
func IsSafeDesktopProxyURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "\r\n\x00") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return scheme == "http" || scheme == "https" || scheme == "socks5" || scheme == "socks5h"
}

func configuredDesktopAppPath() string {
	for _, key := range []string{"MGY_DESKTOP_APP_PATH", "MULTIGRAVITY_DESKTOP_APP_PATH"} {
		raw := strings.Trim(strings.TrimSpace(os.Getenv(key)), `"'`)
		if raw == "" || strings.ContainsAny(raw, "\r\n\x00") {
			continue
		}
		if fi, err := os.Stat(raw); err == nil {
			if runtime.GOOS == "darwin" {
				if fi.IsDir() && strings.HasSuffix(strings.ToLower(raw), ".app") {
					return filepath.Clean(raw)
				}
				if !fi.IsDir() {
					return filepath.Clean(raw)
				}
			} else if !fi.IsDir() {
				return filepath.Clean(raw)
			}
		}
	}
	return ""
}

// DetectDesktopAppPath locates the installed Antigravity Desktop application bundle or executable
// on the current system. Precedence:
//  1. Explicit host-only override MGY_DESKTOP_APP_PATH / MULTIGRAVITY_DESKTOP_APP_PATH (verified on disk)
//  2. OS standard application install locations
//  3. PATH lookup (Windows / Linux)
func DetectDesktopAppPath() string {
	if custom := configuredDesktopAppPath(); custom != "" {
		return custom
	}

	if runtime.GOOS == "darwin" {
		candidates := []string{
			"/Applications/Antigravity.app",
			"/Applications/Antigravity IDE.app",
		}
		if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
			candidates = append(candidates,
				filepath.Join(home, "Applications", "Antigravity.app"),
				filepath.Join(home, "Applications", "Antigravity IDE.app"),
			)
		}
		for _, p := range candidates {
			if fi, err := os.Stat(p); err == nil && fi.IsDir() {
				return p
			}
		}
		return ""
	}

	if runtime.GOOS == "windows" {
		var candidatePaths []string
		if localApp := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localApp != "" {
			candidatePaths = append(candidatePaths,
				filepath.Join(localApp, "Programs", "antigravity", "Antigravity.exe"),
				filepath.Join(localApp, "Programs", "Antigravity IDE", "Antigravity IDE.exe"),
				filepath.Join(localApp, "Programs", "antigravity-ide", "Antigravity IDE.exe"),
			)
		}
		if progFiles := strings.TrimSpace(os.Getenv("ProgramFiles")); progFiles != "" {
			candidatePaths = append(candidatePaths,
				filepath.Join(progFiles, "Antigravity", "Antigravity.exe"),
				filepath.Join(progFiles, "Antigravity IDE", "Antigravity IDE.exe"),
			)
		}
		if progFilesX86 := strings.TrimSpace(os.Getenv("ProgramFiles(x86)")); progFilesX86 != "" {
			candidatePaths = append(candidatePaths,
				filepath.Join(progFilesX86, "Antigravity", "Antigravity.exe"),
				filepath.Join(progFilesX86, "Antigravity IDE", "Antigravity IDE.exe"),
			)
		}
		if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
			candidatePaths = append(candidatePaths,
				filepath.Join(home, "AppData", "Local", "Programs", "antigravity", "Antigravity.exe"),
				filepath.Join(home, "AppData", "Local", "Programs", "Antigravity IDE", "Antigravity IDE.exe"),
				filepath.Join(home, "AppData", "Local", "Programs", "antigravity-ide", "Antigravity IDE.exe"),
			)
		}
		for _, p := range candidatePaths {
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
				return p
			}
		}
		for _, exe := range []string{"Antigravity.exe", "Antigravity IDE.exe"} {
			if looked, err := exec.LookPath(exe); err == nil {
				return looked
			}
		}
		return ""
	}

	// Linux / other POSIX
	for _, bin := range []string{"antigravity", "antigravity-app", "antigravity-ide"} {
		if looked, err := exec.LookPath(bin); err == nil {
			return looked
		}
	}
	var fallbacks []string
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		fallbacks = append(fallbacks,
			filepath.Join(home, ".local", "bin", "antigravity"),
			filepath.Join(home, ".local", "bin", "antigravity-app"),
			filepath.Join(home, ".local", "bin", "antigravity-ide"),
		)
	}
	fallbacks = append(fallbacks,
		"/usr/bin/antigravity",
		"/usr/local/bin/antigravity",
		"/opt/Antigravity/antigravity",
		"/usr/share/antigravity/antigravity",
		"/usr/bin/antigravity-app",
		"/usr/local/bin/antigravity-app",
		"/opt/Antigravity/antigravity-app",
		"/usr/share/antigravity/antigravity-app",
		"/usr/share/antigravity-app/antigravity-app",
		"/usr/bin/antigravity-ide",
		"/usr/local/bin/antigravity-ide",
	)
	for _, p := range fallbacks {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p
		}
	}
	return ""
}

// validatedPreferredDesktopAppPath validates an optional host-sourced PreferredAppPath
// against strict whitelisted Antigravity Desktop / IDE bundle or executable names.
func validatedPreferredDesktopAppPath(raw string) string {
	return validatedPreferredDesktopAppPathForOS(runtime.GOOS, raw)
}

func validatedPreferredDesktopAppPathForOS(goos, raw string) string {
	p := strings.Trim(strings.TrimSpace(raw), `"'`)
	if p == "" || strings.ContainsAny(p, "\r\n\x00") {
		return ""
	}
	clean := filepath.Clean(p)
	switch goos {
	case "darwin":
		if !filepath.IsAbs(clean) {
			return ""
		}
		base := strings.ToLower(filepath.Base(clean))
		if base != "antigravity.app" && base != "antigravity ide.app" {
			return ""
		}
		fi, err := os.Stat(clean)
		if err != nil || !fi.IsDir() {
			return ""
		}
		return clean
	case "windows":
		base := strings.ToLower(clean)
		if idx := strings.LastIndexAny(base, `/\`); idx != -1 {
			base = base[idx+1:]
		}
		if base != "antigravity.exe" && base != "antigravity ide.exe" && base != "antigravity-ide.exe" {
			return ""
		}
		fi, err := os.Stat(clean)
		if err != nil || fi.IsDir() {
			return ""
		}
		return clean
	default:
		return ""
	}
}

func appendDesktopProxyEnv(env []string, opts DesktopLaunchOptions) []string {
	proxy := strings.TrimSpace(opts.ProxyURL)
	if !IsSafeDesktopProxyURL(proxy) {
		return env
	}
	noProxy := strings.TrimSpace(opts.NoProxy)
	if noProxy == "" || strings.ContainsAny(noProxy, "\r\n\x00") {
		noProxy = "127.0.0.1,localhost,::1"
	}
	for _, key := range []string{"http_proxy", "https_proxy", "HTTP_PROXY", "HTTPS_PROXY", "all_proxy", "ALL_PROXY"} {
		env = append(env, key+"="+proxy)
	}
	env = append(env, "no_proxy="+noProxy, "NO_PROXY="+noProxy)
	return env
}

// ProbeDesktopLaunchCapability probes whether the current host and session can launch Antigravity Desktop
// (using the short-lived strict launcher cache when applicable).
func ProbeDesktopLaunchCapability() DesktopLaunchCapability {
	return probeDesktopLaunchCapability(false)
}

// ProbeDesktopLaunchCapabilityFresh probes whether the current host and session can launch
// Antigravity Desktop without reading the strict launcher cache.
func ProbeDesktopLaunchCapabilityFresh() DesktopLaunchCapability {
	return probeDesktopLaunchCapability(true)
}

func probeDesktopLaunchCapability(fresh bool) DesktopLaunchCapability {
	if config.StrictAntigravityDataDirEnabled() {
		var res ProfileLauncherResolution
		if fresh {
			res = ResolveStrictDesktopLaunchTarget()
		} else {
			res = CachedStrictDesktopLaunchTarget()
		}
		if res.Path == "" {
			return DesktopLaunchCapability{
				CanLaunch: false,
				Reason:    LaunchReasonProfileIsolated,
			}
		}
		return probeDesktopLaunchCapabilityOS(res.Path)
	}
	return probeDesktopLaunchCapabilityOS("")
}

// LaunchDesktopApp launches the local Antigravity Desktop application (or Linux systemd service)
// using strictly host-resolved whitelisted paths.
func LaunchDesktopApp(opts DesktopLaunchOptions) error {
	if config.StrictAntigravityDataDirEnabled() {
		res := ResolveStrictDesktopLaunchTarget()
		if res.Path == "" {
			logStrictLaunchRefusal(res)
			return ErrDesktopProfileIsolated
		}
		return launchDesktopAppOS(opts, res.Path)
	}
	return launchDesktopAppOS(opts, "")
}

func logStrictLaunchRefusal(res ProfileLauncherResolution) {
	source := "auto-discovery"
	if res.Explicit {
		source = "MGY_DESKTOP_APP_PATH"
	}
	attrs := []any{"profile", config.ActiveProfile(), "source", source, "problem", res.Problem}
	if len(res.Candidates) > 0 {
		attrs = append(attrs, "candidates", strings.Join(res.Candidates, ", "))
	}
	slog.Warn("[Launch] strict profile mode refused desktop launch target", attrs...)
}
