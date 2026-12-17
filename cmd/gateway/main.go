package main

import (
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"log"
	"log/slog"
	"net"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/logx"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/internal/tunnel"
)

// Version represents the Multigravity Gateway release version.
// Keep in sync with android/app/build.gradle.kts (versionName); Makefile and
// .github/workflows/release.yml override this at build time via -ldflags -X main.Version.
var Version = "1.3.7-beta.1"

// envDisabled reports whether an opt-out switch is explicitly turned off ("0", "false", "off", "no").
func envDisabled(name string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "0", "false", "off", "no":
		return true
	}
	return false
}

// extractLangFlag extracts --lang or -lang flag from the arguments slice and returns the value.
func extractLangFlag(args *[]string) string {
	var lang string
	filtered := make([]string, 0, len(*args))
	for i := 0; i < len(*args); i++ {
		arg := (*args)[i]
		if arg == "--lang" || arg == "-lang" {
			if i+1 < len(*args) {
				lang = (*args)[i+1]
				i++
				continue
			}
		} else if strings.HasPrefix(arg, "--lang=") {
			lang = strings.TrimPrefix(arg, "--lang=")
			continue
		} else if strings.HasPrefix(arg, "-lang=") {
			lang = strings.TrimPrefix(arg, "-lang=")
			continue
		}
		filtered = append(filtered, arg)
	}
	*args = filtered
	return lang
}

func normalizeTopLevelCommand(arg string) string {
	switch arg {
	case "version", "-v", "-version", "--version":
		return "version"
	case "help", "-h", "-help", "--help":
		return "help"
	default:
		return arg
	}
}

func main() {
	// Fast-path: Antigravity PreInvocation hook (`mgy rehydrate-hook`) must emit pure JSON on stdout
	// with zero console initialization or banner noise.
	if len(os.Args) >= 2 && os.Args[1] == "rehydrate-hook" {
		if err := proxy.RunRehydrateHook(os.Stdin, os.Stdout); err != nil {
			_, _ = io.WriteString(os.Stdout, "{}\n")
		}
		return
	}

	// 0. Pre-extract global CLI flags (--json, --data-dir, --lang) BEFORE loading .env so
	// --data-dir overrides MULTIGRAVITY_DATA_DIR prior to reading .env / admin_token / auth_store.
	args, cliOpts, globalFlagErr := extractGlobalCLIFlags(os.Args[1:])
	if cliOpts.JSON {
		silenceLogsForJSON()
	} else {
		// Initialize console output synchronization so concurrent logs don't tear terminal output
		auth.InitConsoleSync()
		logx.Init(log.Writer())
	}

	if globalFlagErr != nil {
		if cliOpts.JSON {
			_ = writeCLIJSONError(os.Stdout, inferCommandName(args), cliErrInvalidArgs, globalFlagErr.Error(), nil, nil)
		} else {
			fmt.Fprintf(os.Stderr, "❌ %v\n", globalFlagErr)
		}
		os.Exit(1)
	}

	if _, err := applyGlobalProfileOverride(cliOpts.Profile, cliOpts.DataDir); err != nil {
		if cliOpts.JSON {
			_ = writeCLIJSONError(os.Stdout, inferCommandName(args), cliErrInvalidArgs, err.Error(), nil, nil)
		} else {
			fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		}
		os.Exit(1)
	}

	if cliOpts.DataDir != "" {
		if _, err := applyGlobalDataDirOverride(cliOpts.DataDir); err != nil {
			if cliOpts.JSON {
				_ = writeCLIJSONError(os.Stdout, inferCommandName(args), cliErrInvalidArgs, err.Error(), nil, nil)
			} else {
				fmt.Fprintf(os.Stderr, "❌ %v\n", err)
			}
			os.Exit(1)
		}
	}

	if cliOpts.AntigravityDataDir != "" {
		if _, err := applyGlobalAntigravityDataDirOverride(cliOpts.AntigravityDataDir); err != nil {
			if cliOpts.JSON {
				_ = writeCLIJSONError(os.Stdout, inferCommandName(args), cliErrInvalidArgs, err.Error(), nil, nil)
			} else {
				fmt.Fprintf(os.Stderr, "❌ %v\n", err)
			}
			os.Exit(1)
		}
	}

	if cliOpts.HostName != "" {
		if _, err := applyGlobalHostNameOverride(cliOpts.HostName); err != nil {
			if cliOpts.JSON {
				_ = writeCLIJSONError(os.Stdout, inferCommandName(args), cliErrInvalidArgs, err.Error(), nil, nil)
			} else {
				fmt.Fprintf(os.Stderr, "❌ %v\n", err)
			}
			os.Exit(1)
		}
	}

	// 0.1. Load .env configuration (respecting --profile / --data-dir / --antigravity-data-dir / --host-name applied above)
	config.LoadDotEnv()

	if err := finalizeGlobalProfileOverrides(); err != nil {
		if cliOpts.JSON {
			_ = writeCLIJSONError(os.Stdout, inferCommandName(args), cliErrInvalidArgs, err.Error(), nil, nil)
		} else {
			fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		}
		os.Exit(1)
	}

	i18n.Init(cliOpts.Lang)

	if len(args) > 0 {
		cmd := normalizeTopLevelCommand(args[0])
		if cliOpts.JSON && !supportsJSONCommand(args) {
			errCmd, errMsg := unsupportedJSONCommandError(args[0])
			_ = writeCLIJSONError(os.Stdout, errCmd, cliErrInvalidArgs, errMsg, nil, nil)
			os.Exit(1)
		}

		switch cmd {
		case "status":
			runStatusCmd(args[1:], cliOpts)
			return
		case "instances":
			runInstancesCmd(args[1:], cliOpts)
			return
		case "stop":
			runStopCmd(args[1:], cliOpts)
			return
		case "pair":
			runPairCmd(args[1:], cliOpts)
			return
		case "url", "web":
			runURLCmd(args[1:])
			return
		case "cockpit":
			runCockpitCmd(args[1:], cliOpts)
			return
		case "cloudflare", "cf":
			tunnel.RunCloudflareCmd(args[1:])
			return
		case "lan":
			runLanCmd(args[1:])
			return
		case "list":
			runListCmd(args[1:], cliOpts)
			return
		case "clear":
			runClearCmd(args[1:], cliOpts)
			return
		case "update", "upgrade":
			runUpdateCmd(args[1:], cliOpts)
			return
		case "service", "daemon":
			runServiceCmd(args[1:], cliOpts)
			return
		case "version":
			runVersionCmd(args[1:], cliOpts)
			return
		case "help":
			runHelpCmd()
			return
		case "run":
			runGatewayServer(args[1:])
			return
		case "hub":
			runHubCmd(args[1:])
			return
		case "node":
			runNodeCmd(args[1:])
			return
		default:
			if strings.HasPrefix(args[0], "-") {
				runGatewayServer(args)
				return
			}
			fmt.Fprintf(os.Stderr, i18n.T20(
				"❌ 未知子命令: %s\n\n",
				"❌ 未知子指令: %s\n\n",
				"❌ Unknown subcommand: %s\n\n",
				"❌ 不明なサブコマンド: %s\n\n",
				"❌ Bilinmeyen alt komut: %s\n\n",
				"❌ Lệnh con không hợp lệ: %s\n\n",
				"❌ 알 수 없는 하위 명령어: %s\n\n",
				"❌ Subcomando desconhecido: %s\n\n",
				"❌ Неизвестная подкоманда: %s\n\n",
				"❌ Subcomando desconocido: %s\n\n",
				"❌ Unbekannter Unterbefehl: %s\n\n",
				"❌ Sous-commande inconnue : %s\n\n",
				"❌ Subperintah tidak dikenal: %s\n\n",
				"❌ คำสั่งย่อยไม่รู้จัก: %s\n\n",
				"❌ Sottocomando sconosciuto: %s\n\n",
				"❌ Nieznane polecenie podrzędne: %s\n\n",
				"❌ أمر فرعي غير معروف: %s\n\n",
				"❌ Невідома підкоманда: %s\n\n",
				"❌ פקודת משנה לא מוכרת: %s\n\n",
				"❌ Subperintah tidak dikenali: %s\n\n",
			), args[0])
			runHelpCmd()
			os.Exit(1)
		}
	} else {
		if cliOpts.JSON {
			_ = writeCLIJSONError(os.Stdout, "run", cliErrInvalidArgs, `command "run" does not support --json (check capabilities via mgy version --json)`, nil, nil)
			os.Exit(1)
		}
		runGatewayServer(nil)
	}
}

func firstNonEmptyEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

func defaultHost() string {
	return os.Getenv("MULTIGRAVITY_HOST")
}

const (
	profilePortRangeStart = 58901
	profilePortRangeEnd   = 58999
)

// profileDefaultPort returns a deterministic default port in 58901..58999 (excluding DefaultTLSPort 58943)
// for an isolated profile so multiple local gateways can run concurrently without manual -port flags.
func profileDefaultPort(profile string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.TrimSpace(profile)))
	// Map uniformly across the 98 ports in 58901..58999 excluding config.DefaultTLSPort (58943).
	port := profilePortRangeStart + int(h.Sum32()%98)
	if port >= config.DefaultTLSPort {
		port++
	}
	return port
}

func defaultPort() int {
	port := 58900
	if profile := config.ActiveProfile(); profile != "" {
		if persisted := config.ReadPersistedProfilePort(config.GetDataDir()); persisted > 0 {
			port = persisted
		} else {
			port = profileDefaultPort(profile)
		}
	}
	envPort := os.Getenv("MULTIGRAVITY_PORT")
	if envPort != "" {
		if p, err := strconv.Atoi(envPort); err == nil && p > 0 {
			port = p
		}
	}
	return port
}

// buildProfilePortCandidates constructs the ordered list of auto-select listen ports for an isolated profile:
// 1. Any previously persisted port in <dataDir>/profile_port (for stable mobile LAN endpoints across restarts)
// 2. Deterministic preferred port profileDefaultPort(profile)
// 3. Remaining ports in 58901..58999 wrapping around, always skipping 58900, DefaultTLSPort (58943), and avoidPort.
func buildProfilePortCandidates(dataDir, profile string, avoidPort int) []int {
	total := (profilePortRangeEnd - profilePortRangeStart + 1)
	candidates := make([]int, 0, total+1)
	seen := make(map[int]struct{}, total+1)
	add := func(p int) {
		if p < 1 || p > 65535 || p == 58900 || p == config.DefaultTLSPort || p == avoidPort {
			return
		}
		if _, dup := seen[p]; dup {
			return
		}
		seen[p] = struct{}{}
		candidates = append(candidates, p)
	}
	if persisted := config.ReadPersistedProfilePort(dataDir); persisted > 0 {
		add(persisted)
	}
	pref := profileDefaultPort(profile)
	add(pref)
	for offset := 1; offset < total; offset++ {
		p := profilePortRangeStart + ((pref - profilePortRangeStart + offset) % total)
		add(p)
	}
	return candidates
}

// bindProfileGatewayListener binds the first free port for an isolated profile (reusing <dataDir>/profile_port
// when available, skipping occupied ports, and falling back to an OS ephemeral port if the range is exhausted),
// persisting the chosen port atomically so subsequent restarts keep stable mobile LAN endpoints.
func bindProfileGatewayListener(host string, enableIPv6 bool, dataDir, profile string, avoidPort int) (net.Listener, int, string, string, bool, error) {
	candidates := buildProfilePortCandidates(dataDir, profile, avoidPort)
	var lastErr error
	for _, candPort := range candidates {
		listenNet, listenAddr, ipv6Active := resolveListenSpec(host, candPort, enableIPv6)
		ln, err := net.Listen(listenNet, listenAddr)
		if err != nil {
			lastErr = err
			continue
		}
		boundPort := candPort
		if tcpAddr, ok := ln.Addr().(*net.TCPAddr); ok && tcpAddr.Port > 0 {
			boundPort = tcpAddr.Port
		}
		if boundPort != config.ReadPersistedProfilePort(dataDir) {
			_ = config.WritePersistedProfilePort(dataDir, boundPort)
		}
		return ln, boundPort, listenNet, listenAddr, ipv6Active, nil
	}

	// Range exhausted: fall back to an OS-assigned free port.
	listenNet, listenAddr, ipv6Active := resolveListenSpec(host, 0, enableIPv6)
	ln, err := net.Listen(listenNet, listenAddr)
	if err != nil {
		if lastErr != nil {
			return nil, 0, listenNet, listenAddr, ipv6Active, lastErr
		}
		return nil, 0, listenNet, listenAddr, ipv6Active, err
	}
	boundPort := 0
	if tcpAddr, ok := ln.Addr().(*net.TCPAddr); ok && tcpAddr.Port > 0 {
		boundPort = tcpAddr.Port
	}
	if boundPort > 0 {
		_ = config.WritePersistedProfilePort(dataDir, boundPort)
		_, listenAddr, _ = resolveListenSpec(host, boundPort, enableIPv6)
	}
	return ln, boundPort, listenNet, listenAddr, ipv6Active, nil
}

// resolveListenSpec determines the TCP network family and net.JoinHostPort address for the gateway listener.
// By default (enableIPv6 == false), non-IPv6 hosts strictly use "tcp4" to preserve the historical IPv4-only baseline.
// When enableIPv6 is true (or host is an explicit IPv6 literal such as "::", "::1", or an IPv6 address),
// it uses "tcp" (OS dual-stack for wildcard / IPv6 socket for explicit IPv6 literals) unless an explicit IPv4 literal was given.
func resolveListenSpec(host string, port int, enableIPv6 bool) (network, addr string, ipv6Active bool) {
	cleanHost := strings.Trim(strings.TrimSpace(host), "[]")
	addr = net.JoinHostPort(cleanHost, strconv.Itoa(port))

	if cleanHost != "" {
		if ip := net.ParseIP(cleanHost); ip != nil {
			if ip.To4() == nil {
				return "tcp", addr, true
			}
			return "tcp4", addr, false
		}
	}
	if enableIPv6 {
		return "tcp", addr, true
	}
	return "tcp4", addr, false
}

// localControlHost returns the loopback host used by CLI subcommands (`mgy pair`, `mgy list`, `mgy clear`)
// to contact the locally running gateway. Defaults to 127.0.0.1; switches to [::1] only when MULTIGRAVITY_HOST is IPv6 loopback.
func localControlHost() string {
	h := strings.Trim(strings.TrimSpace(defaultHost()), "[]")
	if ip := net.ParseIP(h); ip != nil && ip.IsLoopback() && ip.To4() == nil {
		return "[" + ip.String() + "]"
	}
	return "127.0.0.1"
}

const (
	startupAcquireRetryWindow   = 3 * time.Second
	startupAcquireRetryInterval = 150 * time.Millisecond
	winWSAEADDRINUSE            = syscall.Errno(10048)
)

func isAddrInUseError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, syscall.EADDRINUSE) {
		return true
	}
	var errno syscall.Errno
	if errors.As(err, &errno) && runtime.GOOS == "windows" && errno == winWSAEADDRINUSE {
		return true
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "address already in use") ||
		strings.Contains(lower, "only one usage of each socket address")
}

// acquireInstanceLockWithRetry absorbs brief OS handle-release races during gateway self-restart
// handover while preserving fast failure for non-contention errors.
func acquireInstanceLockWithRetry(dataDir string, window, interval time.Duration) (*instanceLock, error) {
	lock, err := acquireInstanceLock(dataDir)
	if err == nil || !errors.Is(err, ErrInstanceAlreadyRunning) || window <= 0 {
		return lock, err
	}
	if interval <= 0 {
		interval = 100 * time.Millisecond
	}
	deadline := time.Now().Add(window)
	attempts := 1
	for time.Now().Before(deadline) {
		time.Sleep(interval)
		attempts++
		lock, err = acquireInstanceLock(dataDir)
		if err == nil {
			slog.Info("🔓 [Startup] Acquired gateway instance lock after brief restart contention", "attempts", attempts)
			return lock, nil
		}
		if !errors.Is(err, ErrInstanceAlreadyRunning) {
			return nil, err
		}
	}
	return nil, err
}

// listenWithTransientRetry retries net.Listen briefly when the port is momentarily busy
// (EADDRINUSE / WSAEADDRINUSE) during process handover on self-restart.
func listenWithTransientRetry(network, address string, window, interval time.Duration) (net.Listener, error) {
	ln, err := net.Listen(network, address)
	if err == nil || !isAddrInUseError(err) || window <= 0 {
		return ln, err
	}
	if interval <= 0 {
		interval = 100 * time.Millisecond
	}
	deadline := time.Now().Add(window)
	attempts := 1
	for time.Now().Before(deadline) {
		time.Sleep(interval)
		attempts++
		ln, err = net.Listen(network, address)
		if err == nil {
			slog.Info("🔌 [Startup] Bound gateway listener after brief port release delay", "addr", address, "attempts", attempts)
			return ln, nil
		}
		if !isAddrInUseError(err) {
			return nil, err
		}
	}
	return nil, err
}

func runGatewayServer(args []string) {
	runGatewayServerWithMode(modeStandalone, args)
}

type gatewayRunResult struct {
	restartBinaryPath string
	rotLog            *logx.RotatingFileWriter
}

func runGatewayServerWithMode(mode gatewayMode, args []string) {
	res := runGatewayServerOnce(mode, args)
	if res.restartBinaryPath != "" {
		performSelfRestart(res.restartBinaryPath, res.rotLog)
		if res.rotLog != nil {
			_ = res.rotLog.Close()
		}
	}
}

const (
	defaultGatewayMemoryLimitBytes int64 = 256 << 20 // 256 MiB soft Go runtime memory limit
	defaultGatewayGCPercent        int   = 75
)

// configureGatewayMemoryPolicy applies conservative Go GC and soft memory limit defaults
// for the long-running gateway daemon unless explicitly overridden via GOMEMLIMIT / GOGC
// or MGY_MEMORY_LIMIT_MB (set to "0" or "off" to disable the soft limit).
func configureGatewayMemoryPolicy() {
	if strings.TrimSpace(os.Getenv("GOGC")) == "" {
		debug.SetGCPercent(defaultGatewayGCPercent)
	}
	if strings.TrimSpace(os.Getenv("GOMEMLIMIT")) != "" {
		return
	}
	limitBytes := defaultGatewayMemoryLimitBytes
	if raw := strings.TrimSpace(os.Getenv("MGY_MEMORY_LIMIT_MB")); raw != "" {
		low := strings.ToLower(raw)
		if low == "0" || low == "off" || low == "false" || low == "none" {
			return
		}
		if mb, err := strconv.ParseInt(raw, 10, 64); err == nil && mb >= 64 {
			limitBytes = mb << 20
		}
	}
	debug.SetMemoryLimit(limitBytes)
}
