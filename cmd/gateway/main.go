package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"text/tabwriter"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/hub"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/localtls"
	"antigravity-mobile/internal/logx"
	"antigravity-mobile/internal/netutil"
	"antigravity-mobile/internal/notifier"
	"antigravity-mobile/internal/power"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/internal/relay"
	"antigravity-mobile/internal/tunnel"
	"antigravity-mobile/internal/updater"
	"antigravity-mobile/web"
)

// Version represents the Multigravity Gateway release version.
var Version = "1.3.1"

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

	// 0. Initialize console output synchronization so concurrent logs don't tear terminal output
	auth.InitConsoleSync()
	logx.Init(log.Writer())

	// 0.1. Load .env configuration
	config.LoadDotEnv()

	args := os.Args[1:]
	langOverride := extractLangFlag(&args)
	i18n.Init(langOverride)

	if len(args) > 0 {
		switch normalizeTopLevelCommand(args[0]) {
		case "pair":
			runPairCmd(args[1:])
			return
		case "cockpit":
			cockpit.RunCockpitCmd(args[1:])
			return
		case "cloudflare", "cf":
			tunnel.RunCloudflareCmd(args[1:])
			return
		case "lan":
			runLanCmd(args[1:])
			return
		case "list":
			runListCmd(args[1:])
			return
		case "clear":
			runClearCmd(args[1:])
			return
		case "update", "upgrade":
			runUpdateCmd(args[1:])
			return
		case "service", "daemon":
			runServiceCmd(args[1:])
			return
		case "version":
			runVersionCmd()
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
			fmt.Fprintf(os.Stderr, i18n.T4("❌ 未知子命令: %s\n\n", "❌ 未知子指令: %s\n\n", "❌ Unknown subcommand: %s\n\n", "❌ 不明なサブコマンド: %s\n\n"), args[0])
			runHelpCmd()
			os.Exit(1)
		}
	} else {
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

func defaultPort() int {
	defaultPort := 58900
	envPort := os.Getenv("MULTIGRAVITY_PORT")
	if envPort != "" {
		if p, err := strconv.Atoi(envPort); err == nil && p > 0 {
			defaultPort = p
		}
	}
	return defaultPort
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

func runGatewayServer(args []string) {
	runGatewayServerWithMode(modeStandalone, args)
}

func runGatewayServerWithMode(mode gatewayMode, args []string) {
	if restartBinaryPath := runGatewayServerOnce(mode, args); restartBinaryPath != "" {
		performSelfRestart(restartBinaryPath)
	}
}

func runGatewayServerOnce(mode gatewayMode, args []string) string {
	// ==============================================================================
	// 启动项配置参数定义与中文说明
	// 1. host: 监听主机/IP 地址。默认 "" 监听本机所有 IPv4 接口；设为 127.0.0.1 则仅限本机访问
	defaultHost := defaultHost()

	// 2. port: 网关服务 HTTP/WebSocket 监听端口，默认 58900 (可通过 MULTIGRAVITY_PORT 环境变量覆盖)
	defaultPort := defaultPort()

	fsName := "mgy"
	if mode == modeHub {
		fsName = "mgy hub"
	} else if mode == modeNode {
		fsName = "mgy node"
	}
	fs := flag.NewFlagSet(fsName, flag.ExitOnError)
	host := fs.String("host", defaultHost, i18n.T("网关监听的主机/IP 地址（默认 \"\" 绑定所有 IPv4 网卡，配合 -ipv6 启用 IPv4/IPv6 双栈；设为 127.0.0.1 仅限本机访问）", "Gateway listening host/IP (default \"\" binds all IPv4 interfaces, or IPv4/IPv6 dual-stack with -ipv6; 127.0.0.1 for local only)"))
	port := fs.Int("port", defaultPort, i18n.T("网关 HTTP/WebSocket 监听端口（默认 58900）", "Gateway HTTP/WebSocket listening port (default 58900)"))
	enableIPv6 := fs.Bool("ipv6", config.GetEnableIPv6(), i18n.T("启用 IPv4/IPv6 双栈监听，支持 IPv6 局域网/Tailscale/反代/DDNS 直连（默认关闭仅监听 IPv4，环境变量: MULTIGRAVITY_ENABLE_IPV6=1）", "Enable IPv4/IPv6 dual-stack listening for IPv6 LAN/Tailscale/reverse-proxy/DDNS direct access (default: false/IPv4-only, env: MULTIGRAVITY_ENABLE_IPV6=1)"))
	tlsCfg := config.GetTLSConfig()
	tlsCertFlag := fs.String("tls-cert", tlsCfg.CertFile, i18n.T("可选原生 HTTPS 证书文件路径 (PEM，与 -tls-key 配合在独立端口启用原生 TLS，免反代，环境变量: MGY_TLS_CERT)", "Optional native HTTPS certificate file path (PEM, pair with -tls-key for reverse-proxy-free TLS, env: MGY_TLS_CERT)"))
	tlsKeyFlag := fs.String("tls-key", tlsCfg.KeyFile, i18n.T("可选原生 HTTPS 私钥文件路径 (PEM，与 -tls-cert 配合，环境变量: MGY_TLS_KEY)", "Optional native HTTPS private key file path (PEM, pair with -tls-cert, env: MGY_TLS_KEY)"))
	tlsPortFlag := fs.Int("tls-port", tlsCfg.Port, i18n.T("可选原生 HTTPS 独立监听端口（默认 58943，仅在配置 -tls-cert 与 -tls-key 时启用，环境变量: MGY_TLS_PORT）", "Optional dedicated native HTTPS listening port (default 58943, active only when -tls-cert and -tls-key are set, env: MGY_TLS_PORT)"))
	printQR := fs.Bool("qr", false, i18n.T("启动时是否输出配对二维码（默认: 未配对时自动输出，已配对时默认隐藏）", "Print pairing QR code on startup (default: auto for unpaired, hidden when paired)"))
	pollSec := fs.Int("poll", 5, i18n.T("探测本地 Antigravity 实例与健康检查的轮询间隔秒数（默认 5 秒）", "Polling interval in seconds for Antigravity health checks (default 5s)"))
	ddnsHost := fs.String("ddns", os.Getenv("DDNS_HOST"), i18n.T("公网 DDNS 域名，用于生成扫码配对链接及外部直连", "Public DDNS hostname for pairing link and direct external access"))
	trustLAN := fs.Bool("trust-lan", config.GetTrustLAN(), i18n.T("是否信任局域网访问（允许免配对直接使用，默认: 需配对码）", "Trust LAN access without pairing code (default: false, pairing code required)"))
	preventSleepDefault := !envDisabled("MGY_PREVENT_SLEEP") && !envDisabled("MULTIGRAVITY_PREVENT_SLEEP")
	preventSleep := fs.Bool("prevent-sleep", preventSleepDefault, i18n.T("仅在有活跃 Antigravity 任务时自动阻止宿主机空闲休眠（默认开启，MGY_PREVENT_SLEEP=0 可关闭）", "Prevent host idle sleep only while Antigravity sessions are running (default: true, env: MGY_PREVENT_SLEEP=0 to disable)"))
	langFlag := fs.String("lang", "", i18n.T4(
		"界面与终端语言 (zh/zh-Hant/en/ja，默认自适应系统)",
		"介面與終端機語言 (zh/zh-Hant/en/ja，預設自動偵測系統)",
		"Interface and terminal language (zh/zh-Hant/en/ja, defaults to system locale)",
		"表示およびターミナル言語 (zh/zh-Hant/en/ja、既定はシステムロケール自動検出)",
	))
	logFileFlag := fs.String("log-file", firstNonEmptyEnv("MULTIGRAVITY_LOG_FILE", "MGY_LOG_FILE"), i18n.T("将运行日志追加写入指定文件（自动按 10MB 轮转，适合后台服务模式）", "Append runtime logs to the specified file with automatic 10MB rotation (ideal for background service mode)"))
	cliFlag := fs.Bool("cli", config.GetAutoStartCLI(), i18n.T("自动托管启动 Antigravity CLI (agy --csrf_token=<随机UUID> remote-control serve)，环境变量: MGY_AUTO_START_CLI=1", "Automatically launch and supervise Antigravity CLI (agy --csrf_token=<random-uuid> remote-control serve), env: MGY_AUTO_START_CLI=1"))

	// Hub / Node cluster flags
	defaultHeadless := os.Getenv("MGY_HUB_HEADLESS") == "1" || strings.EqualFold(os.Getenv("MGY_HUB_HEADLESS"), "true")
	defaultDiscPort := hub.DefaultDiscoveryPort
	if v := strings.TrimSpace(os.Getenv("MGY_HUB_DISCOVERY_PORT")); v != "" {
		if dp, err := strconv.Atoi(v); err == nil && dp > 0 {
			defaultDiscPort = dp
		}
	}
	hubHeadless := fs.Bool("headless", defaultHeadless, i18n.T("无头 Hub 模式（不依赖本机 Antigravity 实例，适合 NAS/服务器）", "Headless Hub mode (no local Antigravity LS required, ideal for NAS/server)"))
	hubNameFlag := fs.String("name", firstNonEmptyEnv("MGY_NODE_NAME", "MGY_HUB_NAME"), i18n.T("Hub 或节点显示名称（用于会话/项目 [名称] 前缀）", "Hub or Node display name (used as [name] prefix in sessions/projects)"))
	hubSecretFlag := fs.String("secret", os.Getenv("MGY_HUB_SECRET"), i18n.T("Hub 集群共享密钥（局域网同密钥节点自动免密加入）", "Shared Hub cluster secret for zero-touch LAN auto-join"))
	hubNodesFlag := fs.String("nodes", os.Getenv("MGY_HUB_NODES"), i18n.T("逗号分隔静态节点列表，如 M1=http://192.168.50.12:58900", "Comma-separated static LAN nodes, e.g. M1=http://192.168.50.12:58900"))
	hubURLFlag := fs.String("hub", os.Getenv("MGY_HUB_URL"), i18n.T("目标 Hub 局域网地址，如 http://192.168.50.10:58900", "Target Hub LAN URL, e.g. http://192.168.50.10:58900"))
	hubCodeFlag := fs.String("code", os.Getenv("MGY_HUB_CODE"), i18n.T("加入 Hub 的 6 位加入码", "6-char Hub join code"))
	discPortFlag := fs.Int("discovery-port", defaultDiscPort, i18n.T("局域网 UDP 发现端口（默认 58901）", "LAN UDP discovery port (default 58901)"))
	noDiscFlag := fs.Bool("no-discovery", false, i18n.T("关闭局域网 UDP 自动发现", "Disable LAN UDP auto-discovery"))
	_ = fs.Parse(args)

	hubCfg := hubLaunchConfig{
		Mode:             mode,
		Headless:         mode == modeHub && *hubHeadless,
		HubName:          strings.TrimSpace(*hubNameFlag),
		NodeName:         strings.TrimSpace(*hubNameFlag),
		Secret:           strings.TrimSpace(*hubSecretFlag),
		JoinCode:         strings.TrimSpace(*hubCodeFlag),
		HubURL:           strings.TrimSpace(*hubURLFlag),
		DiscoveryPort:    *discPortFlag,
		DisableDiscovery: *noDiscFlag,
	}
	if strings.TrimSpace(*hubNodesFlag) != "" {
		hubCfg.StaticNodes = append(hubCfg.StaticNodes, strings.TrimSpace(*hubNodesFlag))
	}
	// If standalone mgy is explicitly launched with -hub / -code, enable node agent cleanly.
	if hubCfg.Mode == modeStandalone && (hubCfg.HubURL != "" || hubCfg.JoinCode != "") {
		hubCfg.Mode = modeNode
	}

	if *langFlag != "" {
		i18n.SetLang(*langFlag)
	}

	if logFilePath := strings.TrimSpace(*logFileFlag); logFilePath != "" {
		rotLog, logErr := logx.NewRotatingFileWriter(logFilePath, logx.DefaultLogMaxBytes)
		if logErr != nil {
			fmt.Fprintf(os.Stderr, "⚠️  Failed to open log file %s: %v\n", logFilePath, logErr)
		} else {
			defer rotLog.Close()
			logx.Init(io.MultiWriter(os.Stderr, rotLog))
		}
	}

	qrExplicitlySet := false
	cliExplicitlySet := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "qr":
			qrExplicitlySet = true
		case "cli":
			cliExplicitlySet = true
		}
	})
	if cliExplicitlySet && *cliFlag && firstNonEmptyEnv("MGY_PREFER_TARGET", "MULTIGRAVITY_PREFER_TARGET") == "" {
		_ = os.Setenv("MGY_PREFER_TARGET", "cli")
	}
	if envQR := os.Getenv("MULTIGRAVITY_QR"); envQR != "" && !qrExplicitlySet {
		if envQR == "1" || strings.ToLower(envQR) == "true" || strings.ToLower(envQR) == "yes" {
			*printQR = true
			qrExplicitlySet = true
		} else if envQR == "0" || strings.ToLower(envQR) == "false" || strings.ToLower(envQR) == "no" {
			*printQR = false
			qrExplicitlySet = true
		}
	}

	// Bind the TCP listener BEFORE touching ~/.multigravity/admin_token or starting background workers,
	// so a duplicate `mgy` launch fails fast without mutating or rotating credentials owned by the running instance.
	// Defaults to IPv4-only ("tcp4"); opt-in `-ipv6` / MULTIGRAVITY_ENABLE_IPV6=1 (or explicit IPv6 -host) binds dual-stack ("tcp").
	listenNet, listenAddr, ipv6Active := resolveListenSpec(*host, *port, *enableIPv6)
	rawListener, err := net.Listen(listenNet, listenAddr)
	if err != nil {
		log.Fatalf("❌ Failed to bind server address %s (%s): %v", listenAddr, listenNet, err)
	}
	defer rawListener.Close()

	// Optional dedicated native HTTPS listener (when both -tls-cert and -tls-key are configured).
	// Kept on its own port (default 58943) so local CLI (`mgy pair/list/clear`), LAN HTTP, and tunnels remain untouched.
	tlsCertPath := strings.TrimSpace(*tlsCertFlag)
	tlsKeyPath := strings.TrimSpace(*tlsKeyFlag)
	var (
		rawTLSListener net.Listener
		nativeTLSConf  *tls.Config
		tlsListenAddr  string
	)
	if (tlsCertPath != "") != (tlsKeyPath != "") {
		log.Fatalf("❌ Both -tls-cert (MGY_TLS_CERT) and -tls-key (MGY_TLS_KEY) must be configured together")
	}
	if tlsCertPath != "" && tlsKeyPath != "" {
		if *tlsPortFlag <= 0 || *tlsPortFlag > 65535 {
			log.Fatalf("❌ Invalid -tls-port %d (must be 1..65535)", *tlsPortFlag)
		}
		if *tlsPortFlag == *port {
			log.Fatalf("❌ -tls-port (%d) must differ from HTTP -port (%d) so local CLI and LAN HTTP remain reachable", *tlsPortFlag, *port)
		}
		var tlsErr error
		nativeTLSConf, tlsErr = newReloadingTLSConfig(tlsCertPath, tlsKeyPath, tlsCertStatInterval)
		if tlsErr != nil {
			log.Fatalf("❌ Failed to initialize native TLS: %v", tlsErr)
		}
		var tlsNet string
		tlsNet, tlsListenAddr, _ = resolveListenSpec(*host, *tlsPortFlag, *enableIPv6)
		rawTLSListener, tlsErr = net.Listen(tlsNet, tlsListenAddr)
		if tlsErr != nil {
			log.Fatalf("❌ Failed to bind native TLS address %s (%s): %v", tlsListenAddr, tlsNet, tlsErr)
		}
		defer rawTLSListener.Close()
	}

	if _, _, err := auth.EnsureAdminToken(true); err != nil {
		log.Fatalf("❌ Failed to initialize MULTIGRAVITY_ADMIN_TOKEN: %v", err)
	}

	// 1. Initialize Inspector (skipped polling in headless Hub mode where no local LS runs)
	insp := inspector.NewInspector(time.Duration(*pollSec) * time.Second)
	var cliSup *inspector.CLISupervisor
	if !hubCfg.Headless {
		insp.Start()
		defer insp.Stop()
		if *cliFlag {
			preferCLI := strings.EqualFold(firstNonEmptyEnv("MGY_PREFER_TARGET", "MULTIGRAVITY_PREFER_TARGET"), "cli")
			cliSup = inspector.NewCLISupervisor(inspector.CLISupervisorConfig{
				BinaryPath: config.GetCLIBinaryPath(),
				PreferCLI:  preferCLI,
				Inspector:  insp,
			})
			insp.SetManagedCandidateProvider(cliSup.ManagedCandidate)
			cliSup.Start(context.Background())
			defer cliSup.Stop()
		}
	}

	// 2. Initialize Reverse Proxy & WebSocket handler
	p := proxy.NewProxy(insp)
	p.SetGatewayVersion(Version)
	p.SetUpstreamLaunchConfig(proxy.UpstreamLaunchConfig{
		Headless:           hubCfg.Headless,
		CLISupervisor:      cliSup,
		DesktopProxyLoader: cockpit.LoadDesktopLaunchOptions,
	})
	restartCh := make(chan string, 1)
	p.SetSelfRestartFunc(func(binaryPath string) {
		select {
		case restartCh <- binaryPath:
		default:
		}
	}, detectSelfRestartMode(context.Background()))

	// 3. Initialize Auth Store & Pairing Manager
	authStorePath := os.Getenv("AUTH_STORE_PATH")
	authStore, err := auth.NewAuthStore(authStorePath)
	if err != nil {
		log.Fatalf("❌ Failed to initialize auth store: %v", err)
	}
	defer authStore.Close()

	netAddrs := auth.DetectNetworkAddresses()
	qrHost := netAddrs.LANIPv4
	if qrHost == "" {
		qrHost = "127.0.0.1"
	}
	if *host != "" && *host != "0.0.0.0" && *host != "::" && *host != "[::]" {
		qrHost = *host
	}
	var extraHosts []string
	if netAddrs.LANIPv4 != "" && netAddrs.LANIPv4 != qrHost {
		extraHosts = append(extraHosts, netAddrs.LANIPv4)
	}

	pairingMgr := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pairingMgr, qrHost, *port, false)
	defer authHandler.Close()
	authHandler.SetEndpoints(netAddrs.LANIPv4, *ddnsHost)
	authHandler.SetOnDevicePaired(func(_ auth.PairedDevice, _ int) {
		maybePrintFirstPairCommunityHint(
			os.Stdout,
			updater.RepoFromEnv(),
			isStdoutInteractiveTTY(),
			time.Now(),
			filepath.Join(config.GetDataDir(), cliHintsStateFilename),
			os.Getenv,
		)
	})

	gatewayName := config.DefaultGatewayName()
	if hubCfg.Mode == modeHub && hubCfg.HubName != "" {
		gatewayName = hubCfg.HubName
	} else if hubCfg.Mode == modeNode && hubCfg.NodeName != "" {
		gatewayName = hubCfg.NodeName
	}
	var gatewayID string
	if e2eeID, eErr := e2ee.LoadOrCreateIdentity(config.GetDataDir()); eErr != nil {
		slog.Warn(i18n.T("⚠️  初始化 E2EE 密钥失败，中继加密将不可用", "⚠️  Failed to initialize E2EE identity"), "err", eErr)
		gatewayID = e2ee.LoadOrCreateFallbackGatewayID(config.GetDataDir())
	} else {
		auth.SetDefaultE2EEPubKey(e2eeID.PublicKeyB64())
		authHandler.SetE2EEIdentity(e2eeID)
		gatewayID = e2eeID.GatewayID()
	}
	authHandler.SetGatewayIdentity(gatewayID, gatewayName)
	p.SetGatewayIdentity(gatewayID, gatewayName)

	qrPort := *port

	// 3.5. Prepare public tunnel configuration (fast disk cache read now; dispatch & transport init run async after port bind)
	tunnel.SetClientVersion(Version)
	cfCfg := config.GetCloudflareConfig()
	customRelayCfg := config.GetCustomRelayConfig()
	relayDisableWeb := config.GetRelayDisableWeb()
	forceE2EE := config.GetForceE2EE()
	strictReplay := config.GetStrictE2EEReplay()
	authHandler.SetForceE2EE(forceE2EE)

	if hubCfg.Mode == modeNode && os.Getenv("MGY_NODE_ENABLE_TUNNEL") != "1" {
		// In LAN node mode, the unified Hub owns public E2EE tunneling and mobile pairing.
		cfCfg.Enabled = false
		customRelayCfg = config.CustomRelayConfig{}
	}
	relayListener := relay.NewStreamListener()
	var (
		cfMu            sync.Mutex
		activeTunnel    tunnel.Provider
		secondaryTunnel tunnel.Provider
		cfDomain        string
		cfDomainMode    string
	)
	stopCFTunnel := func() {
		cfMu.Lock()
		tun1 := activeTunnel
		tun2 := secondaryTunnel
		activeTunnel = nil
		secondaryTunnel = nil
		cfMu.Unlock()
		if tun1 != nil {
			tun1.Stop()
		}
		if tun2 != nil {
			tun2.Stop()
		}
		_ = relayListener.Close()
	}
	defer stopCFTunnel()

	var (
		cachedCFRes    *tunnel.CFTunnelResult
		customRelayRes *tunnel.CFTunnelResult
	)
	if customRelayCfg.Enabled() {
		var cErr error
		customRelayRes, cErr = resolveCustomRelayResult(customRelayCfg)
		if cErr != nil {
			log.Fatalf("❌ Invalid MGY_CUSTOM_RELAY_* configuration: %v", cErr)
		}
		auth.RegisterRelayHost(customRelayRes.Subdomain)
		authHandler.SetCloudEndpoint(customRelayRes.URL, tunnel.ModeRelayV1)
		authHandler.SetPrimary(customRelayRes.Subdomain, 443, true)
		cfDomain = customRelayRes.URL
		cfDomainMode = tunnel.ModeRelayV1
		qrHost = customRelayRes.Subdomain
		qrPort = 443
		extraHosts = nil
		if netAddrs.LANIPv4 != "" {
			extraHosts = append(extraHosts, netAddrs.LANIPv4)
		}
	} else if cfCfg.Enabled {
		if cfCfg.Token != "" {
			cachedCFRes = &tunnel.CFTunnelResult{
				Success:   true,
				Mode:      tunnel.ModeCloudflare,
				Token:     cfCfg.Token,
				Subdomain: "custom.mgy",
				URL:       "https://custom.mgy",
			}
		} else {
			cachedCFRes = tunnel.LoadCachedTunnelResult()
		}
		if cachedCFRes != nil {
			// If legacy non-E2EE devices exist, ignore a relay_v1 cache entry for the primary slot
			// so legacy clients keep their Cloudflare URL during dual-track migration.
			if cachedCFRes.EffectiveMode() == tunnel.ModeRelayV1 && authStore.HasLegacyNonE2EEDevices() {
				cachedCFRes = nil
			}
		}
		if cachedCFRes != nil {
			authHandler.SetCloudEndpoint(cachedCFRes.URL, cachedCFRes.EffectiveMode())
			authHandler.SetPrimary(cachedCFRes.Subdomain, 443, true)
			cfDomain = cachedCFRes.URL
			cfDomainMode = cachedCFRes.EffectiveMode()
			qrHost = cachedCFRes.Subdomain
			qrPort = 443
			extraHosts = nil
			if netAddrs.LANIPv4 != "" {
				extraHosts = append(extraHosts, netAddrs.LANIPv4)
			}
		}
	}



	// 4. Initialize Push Notification & Background Watcher
	notifCfg := config.GetNotificationConfig()
	watcherCtx, cancelWatcher := context.WithCancel(context.Background())
	proxy.StartInboxJanitor(watcherCtx.Done())
	defer cancelWatcher()

	// Start desktop focus watcher (annotations filesystem poller)
	if !hubCfg.Headless {
		go p.StartDesktopFocusWatcher(watcherCtx)
	}

	// Periodically cleanup expired pairing sessions
	go func() {
		ticker := time.NewTicker(2 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				pairingMgr.CleanupExpired()
			case <-watcherCtx.Done():
				return
			}
		}
	}()

	notif := notifier.NewNotifier(notifCfg)
	notif.SetGatewayIdentity(gatewayID, gatewayName)
	alertPrefsStore := notifier.NewAlertPreferencesStore(filepath.Join(config.GetDataDir(), "notification_prefs.json"))
	notif.SetAlertPreferencesStore(alertPrefsStore)
	if cacheMode := notifier.CacheMissAlertMode(); cacheMode != notifier.CacheMissModeOff {
		cacheAuditStatePath := notifier.ResolveCacheMissAuditStatePath(config.GetDataDir())
		cacheAuditReportPath := notifier.ResolveCacheMissAuditReportPath(config.GetDataDir())
		cacheAuditor := notifier.NewCacheMissShadowAuditor(cacheAuditStatePath, cacheAuditReportPath)
		notif.SetCacheMissAuditor(cacheAuditor)
		if err := cacheAuditor.EnsureReport(); err != nil {
			slog.Warn("[CacheMissShadow] Failed to initialize observation report", "path", cacheAuditReportPath, "err", err)
		} else if cacheMode == notifier.CacheMissModeShadow {
			slog.Info("[CacheMissShadow] 🕵️ 缓存连续未命中提醒已切入影子审计模式（仅后台审计并输出报告，不向用户推送）",
				"mode", cacheMode,
				"report", cacheAuditReportPath,
			)
		} else {
			slog.Info("[CacheMissShadow] 缓存连续未命中提醒已启用实推模式并同步审计",
				"mode", cacheMode,
				"report", cacheAuditReportPath,
			)
		}
	}
	p.SetDeviceIDResolver(func(r *http.Request) string {
		return resolvePairedStreamDeviceID(r, authStore)
	})
	if pushStore, storeErr := notifier.NewPushDeviceStore(notifCfg.PushStorePath); storeErr != nil {
		slog.Warn(i18n.T("⚠️  初始化设备推送存储失败", "⚠️  Failed to initialize device push storage"), "err", storeErr)
	} else {
		notif.AttachPushStore(pushStore)
		if notifCfg.APNSEnabled {
			apnsClient := notifier.NewAPNsRelayClient(notifCfg.APNSRelayURL, pushStore)
			notif.AttachAPNsClient(apnsClient, notifCfg.LiveActivityPushEnabled)
			if la := notif.LiveActivity(); la != nil {
				la.SetDetailsPreprocessor(func(ctx context.Context, details *proxy.TrajectoryDetails, fallbackLang string) {
					p.EnsureLiveTextTranslatedForLiveActivity(ctx, details, fallbackLang)
				})
				la.SetActiveStreamChecker(p.HasActiveDeviceStream)
			}
		}
		authStore.SetOnDeviceRemoved(func(deviceID string) {
			pushStore.RemoveDevice(deviceID)
		})
		authStore.SetOnClearAll(func() {
			pushStore.ClearAll()
		})
	}

	var powerGuard *power.Guard
	if *preventSleep {
		g := power.NewGuard(nil, power.DefaultReleaseGrace)
		if g.Available() {
			powerGuard = g
			powerGuard.WatchContext(watcherCtx)
			defer powerGuard.Close()
			slog.Info("[Power] 🔋 任务期自动防休眠已就绪（空闲 2m 自动释放，MGY_PREVENT_SLEEP=0 可关闭）", "backend", powerGuard.BackendName())
		}
	}

	// 4.5. Initialize Hub Manager (mgy hub) or Node Agent (mgy node / passive standalone mgy) before Watcher & Router setup
	var watcherMu sync.Mutex
	var watcher *notifier.Watcher
	ensureWatcherStarted := func() {
		if hubCfg.Headless {
			return
		}
		watcherMu.Lock()
		defer watcherMu.Unlock()
		if watcher != nil {
			return
		}
		p.SetNotificationSink(notif)
		w := notifier.NewWatcher(p, notif)
		if powerGuard != nil {
			w.SetOnActivityChange(powerGuard.SetActive)
		}
		w.Start(watcherCtx)
		watcher = w
	}

	lanAdvertiseURL := ""
	if netAddrs.LANIPv4 != "" {
		lanAdvertiseURL = fmt.Sprintf("http://%s", net.JoinHostPort(netAddrs.LANIPv4, strconv.Itoa(*port)))
	} else if h := strings.Trim(strings.TrimSpace(*host), "[]"); h != "" && h != "0.0.0.0" && h != "::" {
		lanAdvertiseURL = fmt.Sprintf("http://%s", net.JoinHostPort(h, strconv.Itoa(*port)))
	}

	listenLoopback := auth.IsListenAddrLoopback(*host)
	disableDiscovery := hubCfg.DisableDiscovery || envDisabled("MGY_DISCOVERY") || os.Getenv("MGY_DISABLE_DISCOVERY") == "1" || strings.EqualFold(os.Getenv("MGY_DISABLE_DISCOVERY"), "true")

	var hubMgr *hub.Hub
	var nodeAgent *hub.NodeAgent
	if hubCfg.Mode == modeHub {
		hm, hErr := hub.NewHub(hub.Options{
			HubID:            gatewayID,
			HubName:          gatewayName,
			Headless:         hubCfg.Headless,
			LocalPort:        *port,
			DataDir:          config.GetDataDir(),
			Secret:           hubCfg.Secret,
			StaticNodes:      hubCfg.StaticNodes,
			DiscoveryPort:    hubCfg.DiscoveryPort,
			DisableDiscovery: disableDiscovery,
			AdvertiseURL:     lanAdvertiseURL,
			Proxy:            p,
			Inspector:        insp,
			Notifier:         notif,
		})
		if hErr != nil {
			log.Fatalf("❌ Failed to initialize Hub manager: %v", hErr)
		}
		hubMgr = hm
		defer hubMgr.Stop()
	} else {
		passiveStandalone := hubCfg.Mode == modeStandalone
		na, nErr := hub.NewNodeAgent(hub.NodeAgentOptions{
			DataDir:           config.GetDataDir(),
			NodeName:          gatewayName,
			HTTPPort:          *port,
			AdvertiseBaseURL:  lanAdvertiseURL,
			Version:           Version,
			HubURL:            hubCfg.HubURL,
			HubSecret:         hubCfg.Secret,
			JoinCode:          hubCfg.JoinCode,
			DiscoveryPort:     hubCfg.DiscoveryPort,
			DisableDiscovery:  disableDiscovery,
			ListenLoopback:    listenLoopback,
			PassiveStandalone: passiveStandalone,
			IsLSHealthy: func() bool {
				cur := insp.Current()
				return cur != nil && cur.IsHealthy && cur.Port > 0
			},
			Notifier:         notif,
			OnRelayActivated: ensureWatcherStarted,
		})
		if nErr != nil {
			log.Fatalf("❌ Failed to initialize Node agent: %v", nErr)
		}
		nodeAgent = na
	}

	var pushSummary string
	if !hubCfg.Headless {
		notif.SetWebAlertSink(func(kind, cascadeID, title, body string) {
			enriched := p.EnrichAlert(kind, cascadeID, title, body)
			p.BroadcastAlertEventWithMeta(enriched)
			if hubMgr != nil {
				hubMgr.BroadcastAlertEventWithMeta(
					enriched.Kind,
					enriched.CascadeID,
					enriched.Title,
					enriched.Body,
					enriched.ConversationTitle,
					enriched.WorkspaceName,
					enriched.Summary,
					enriched.StepCount,
				)
			}
		})
	}
	if !hubCfg.Headless && (notif.IsEnabled() || notif.CanActivateDynamically()) {
		ensureWatcherStarted()

		var pushes []string
		if apns := notif.APNsClient(); apns != nil {
			if cnt := apns.Store().ActiveDeviceCount(); cnt > 0 {
				pushes = append(pushes, i18n.Sprintf("APNs 原生 (%d 台 iOS)", "APNs Native (%d iOS device(s))", cnt))
			} else {
				pushes = append(pushes, i18n.T("APNs 原生 (等待 iOS 设备注册)", "APNs Native (Waiting for iOS device registration)"))
			}
		}
		if notifCfg.FCMEnabled {
			pushes = append(pushes, "FCM (Android)")
		}
		if len(pushes) > 0 {
			pushSummary = strings.Join(pushes, " + ")
		}
	} else if !hubCfg.Headless && (powerGuard != nil || notif.IsCacheMissMonitoringActive()) {
		// Notifications disabled, still run lightweight watcher to drive sleep guard and/or shadow cache-miss audit.
		ensureWatcherStarted()
	}
	if hubCfg.Headless {
		// Headless Hub still uses notif to dispatch pushes relayed from LAN nodes.
		p.SetNotificationSink(notif)
	}
	if pushSummary == "" {
		if hubCfg.Mode == modeNode {
			pushSummary = i18n.T4("转发至统一 Hub 推送", "轉發至統一 Hub 推播", "Relayed via Multigravity Hub", "統合 Hub 経由でプッシュ通知")
		} else {
			pushSummary = i18n.T4("未配置 (支持 APNs / FCM)", "未設定 (支援 APNs / FCM)", "Not configured (Supports APNs / FCM)", "未設定 (APNs / FCM 対応)")
		}
	}
	if notifCfg.PushRedact {
		pushSummary += i18n.T4(" [隐私脱敏]", " [隱私去識別化]", " [Redacted]", " [プライバシー保護]")
	}

	// 5. Web frontend handler
	webHandler := web.Handler()

	// Align Cockpit configuration to prevent switch failures (APP_PATH_NOT_FOUND).
	// Backup account quotas are intentionally NOT polled in the background by mgy:
	// - Active account always reads directly from the local Antigravity Language Server.
	// - Backup accounts refresh only on-demand via Cockpit Tools (lazy on quota-sheet open
	//   with 10-minute cooldown, or explicit manual refresh), while Cockpit Tools' own
	//   auto_refresh_minutes remains completely under user control (recommended: -1).
	if !hubCfg.Headless {
		if err := cockpit.EnsureCockpitAntigravityConfig(); err != nil {
			slog.Info("[Cockpit] Note: EnsureCockpitAntigravityConfig", "err", err)
		}
	}

	var quotaAlerter *cockpit.QuotaAlerterHandle
	// Multi-bucket quota guardian: 5 buckets low-quota, Gemini Weekly official early bonus-reset, and rapid-drop anomaly alerts.
	// Uses the exact same live quota-panel pipeline (FetchLiveQuota + BuildQuotaResponse) every 30s,
	// skipping non-live Cockpit fallback snapshots so stale disk cache never overwrites live baselines.
	if !hubCfg.Headless && notif != nil && !envDisabled("QUOTA_ALERT_ENABLED") {
		alertCfg := cockpit.QuotaAlertConfigFromEnv()
		alertCfg.StatePath = filepath.Join(config.GetDataDir(), "quota_alert_state.json")
		alertCfg.LiveEmail = func() string {
			email, _, _ := p.GetActiveUserStatus()
			return email
		}
		alertCfg.FetchQuota = func() (*cockpit.CockpitQuotaResponse, string, error) {
			resp, liveEmail, hasLive, err := fetchQuotaPanelSnapshot(p, false)
			if err != nil || !hasLive {
				return nil, "", err
			}
			return resp, liveEmail, nil
		}
		alertCfg.Notify = func(a cockpit.QuotaAlert) {
			if err := notif.NotifyQuotaAlertLocalized(a.Level, a.StateKey, a.Title, a.Body, a.Localize); err != nil {
				slog.Warn("[QuotaAlert] push failed", "err", err)
			}
		}
		alertCfg.OnSnapshot = func(q *cockpit.CockpitQuotaResponse, liveEmail string) {
			cockpit.EvaluateAutoSwitch(q, liveEmail, cockpit.AutoSwitchRuntime{
				IsBusy: func() bool {
					if watcher == nil {
						return false
					}
					_, idle := watcher.IdleSince()
					return !idle
				},
				SwitchAccount: func(accountID string) error {
					if err := cockpit.SwitchAccount(accountID); err != nil {
						return err
					}
					if insp != nil {
						insp.ResetBackoff()
						insp.ForceScan()
					}
					p.RefreshLiveModelsAfterSwitch(watcherCtx)
					return nil
				},
				Notify: alertCfg.Notify,
			})
		}
		quotaAlerter = cockpit.StartQuotaAlerter(watcherCtx, alertCfg)
	}

	// P1-5 Guardrail: Always preset TunnelEnabled from cfCfg.Enabled / customRelayCfg.Enabled (never from async cfTunnel != nil)
	// so loopback admin/AUTH_DISABLED protections remain strictly enforced while the tunnel initializes.
	authPolicy := auth.AuthPolicy{
		TunnelEnabled:  cfCfg.Enabled || customRelayCfg.Enabled(),
		ListenLoopback: listenLoopback,
		TrustLAN:       *trustLAN,
	}
	if hubMgr != nil {
		authPolicy.HubTokenValidator = hubMgr.ValidateHubAuthToken
	} else if nodeAgent != nil {
		authPolicy.HubTokenValidator = nodeAgent.ValidateHubRequestToken
	}
	authHandler.SetAuthPolicy(authPolicy)

	if auth.AuthDisabledRequested() && (authPolicy.TunnelEnabled || !authPolicy.ListenLoopback) {
		log.Fatalf("AUTH_DISABLED is not allowed when a tunnel is enabled or the gateway is not loopback-only")
	}

	// 6 & 7. Build combined Root Router with Middleware
	wsDialHost := "127.0.0.1"
	if h := strings.Trim(strings.TrimSpace(*host), "[]"); h != "" && h != "0.0.0.0" && h != "::" {
		wsDialHost = h
	}
	localWSAddr := net.JoinHostPort(wsDialHost, strconv.Itoa(*port))

	// When MGY_FORCE_E2EE=1 wraps the main HTTP server, bind an isolated loopback-only listener for
	// e2ee.HandleWS internal decrypted WS dialing so HandleWS's injected X-Forwarded-Proto header is
	// never rejected with 426 by ForceE2EE middleware.
	var (
		innerWSListener net.Listener
		innerWSServer   *http.Server
	)
	if forceE2EE {
		var lErr error
		innerWSListener, lErr = net.Listen("tcp4", "127.0.0.1:0")
		if lErr != nil {
			log.Fatalf("❌ Failed to bind internal E2EE WS loopback listener: %v", lErr)
		}
		defer innerWSListener.Close()
		localWSAddr = innerWSListener.Addr().String()
	}

	router := buildRouterWithOptions(authStore, authHandler, p, insp, time.Now(), webHandler, authPolicy, routerOptions{
		LocalWSAddr:     func() string { return localWSAddr },
		HubMgr:          hubMgr,
		NodeAgent:       nodeAgent,
		RelayDisableWeb: relayDisableWeb,
		StrictReplay:    strictReplay,
		QuotaAlerter:    quotaAlerter,
	})

	mainHandler := router
	if forceE2EE {
		mainHandler = wrapForceE2EEHandler(router, relayDisableWeb)
	}

	server := &http.Server{
		Addr:    listenAddr,
		Handler: mainHandler,
		// SEC-6: ReadHeaderTimeout and MaxHeaderBytes prevent Slowloris & header memory amplification.
		ReadHeaderTimeout: 10 * time.Second,
		MaxHeaderBytes:    64 << 10,
		// ReadTimeout and WriteTimeout are intentionally 0 (disabled) to avoid cutting off
		// WebSocket and SSE long-lived connections. Non-streaming JSON handlers apply per-request
		// read deadlines via http.ResponseController.
		ReadTimeout:  0,
		WriteTimeout: 0,
		IdleTimeout:  120 * time.Second,
	}

	var (
		tlsServer   *http.Server
		tlsListener net.Listener
	)
	if rawTLSListener != nil && nativeTLSConf != nil {
		tlsServer = &http.Server{
			Addr:              tlsListenAddr,
			Handler:           mainHandler,
			ReadHeaderTimeout: 10 * time.Second,
			MaxHeaderBytes:    64 << 10,
			ReadTimeout:       0,
			WriteTimeout:      0,
			IdleTimeout:       120 * time.Second,
		}
		tlsListener = tls.NewListener(netutil.NewAdaptiveListener(rawTLSListener), nativeTLSConf)
		defer tlsListener.Close()
	}

	if innerWSListener != nil {
		innerWSServer = &http.Server{
			Handler:           router,
			ReadHeaderTimeout: 10 * time.Second,
			MaxHeaderBytes:    64 << 10,
			ReadTimeout:       0,
			WriteTimeout:      0,
			IdleTimeout:       120 * time.Second,
		}
	}

	// Dedicated in-process HTTP server for relay_v1 yamux streams: strictly enforces zero-knowledge E2EE
	// via RelayGuardMiddleware + unspoofable ConnContext tagging (never bypassable via HTTP headers).
	relayServer := &http.Server{
		Handler:           e2ee.RelayGuardMiddlewareWithOptions(router, e2ee.RelayGuardOptions{DisableWeb: relayDisableWeb}),
		ReadHeaderTimeout: 10 * time.Second,
		MaxHeaderBytes:    64 << 10,
		ReadTimeout:       0,
		WriteTimeout:      0,
		IdleTimeout:       120 * time.Second,
		ConnContext: func(ctx context.Context, _ net.Conn) context.Context {
			return e2ee.WithRelayTransport(ctx)
		},
	}

	// Wrap the early-bound TCP listener with AdaptiveListener to support transparent PROXY protocol v1/v2 extraction
	// while maintaining complete compatibility with local curl and direct LAN connections.
	listener := netutil.NewAdaptiveListener(rawListener)
	defer listener.Close()

	// Graceful shutdown channel
	stopCh := make(chan os.Signal, 1)
	signal.Notify(stopCh, os.Interrupt, syscall.SIGTERM)

	go func() {
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server error: %v", err)
		}
	}()
	if tlsServer != nil && tlsListener != nil {
		go func() {
			if err := tlsServer.Serve(tlsListener); err != nil && err != http.ErrServerClosed && err != net.ErrClosed {
				log.Fatalf("Native TLS server error: %v", err)
			}
		}()
	}
	if innerWSServer != nil {
		go func() {
			if err := innerWSServer.Serve(innerWSListener); err != nil && err != http.ErrServerClosed && err != net.ErrClosed {
				slog.Warn("[E2EE] Internal WS loopback server exited", "err", err)
			}
		}()
	}
	go func() {
		if err := relayServer.Serve(relayListener); err != nil && err != http.ErrServerClosed && err != net.ErrClosed {
			slog.Warn("[Relay] HTTP server exited", "err", err)
		}
	}()

	// Brief pause to allow initial upstream detection (give newly launched managed CLI a short warmup window)
	if cliSup != nil && !hubCfg.Headless {
		deadline := time.Now().Add(1500 * time.Millisecond)
		for time.Now().Before(deadline) {
			if cur := insp.Current(); cur != nil && cur.IsHealthy {
				break
			}
			st := cliSup.Status().State
			if st == inspector.CLISupervisorBinaryMissing || st == inspector.CLISupervisorStandby {
				break
			}
			time.Sleep(150 * time.Millisecond)
		}
	} else {
		time.Sleep(100 * time.Millisecond)
	}

	// Start Hub discovery/probing or Node LAN responder & registration after listener is live
	var startupDiscovered []hub.DiscoveredNode
	if hubMgr != nil {
		hubMgr.Start(watcherCtx)
		if !disableDiscovery {
			scanCtx, scanCancel := context.WithTimeout(watcherCtx, 1500*time.Millisecond)
			startupDiscovered = hubMgr.ScanLAN(scanCtx, 1200*time.Millisecond)
			scanCancel()
		}
	}
	if nodeAgent != nil {
		nodeAgent.Start(watcherCtx)
	}

	var cliStatus *inspector.CLISupervisorStatus
	if cliSup != nil {
		st := cliSup.Status()
		cliStatus = &st
	}
	upstreamDesc := formatUpstreamBannerDesc(hubCfg.Headless, insp.Current(), insp.LastFailureReason(), cliStatus)

	lanDisplay := netAddrs.LANIPv4
	if lanDisplay == "" && qrHost != "127.0.0.1" && !strings.Contains(qrHost, ":") {
		lanDisplay = qrHost
	}
	lanURL := "-"
	if lanDisplay != "" {
		lanURL = fmt.Sprintf("http://%s:%d", lanDisplay, *port)
	}

	deviceCount := len(authStore.ListDevices())
	deviceDesc := i18n.T("0 台", "0 devices")
	if deviceCount > 0 {
		deviceDesc = i18n.Sprintf("%d 台已配对", "%d device(s) paired", deviceCount)
	}

	// 打印清爽紧凑的启动看板
	fmt.Println()
	fmt.Printf("  Multigravity (mgy) v%s\n", Version)
	fmt.Println("  --------------------------------------------------")
	fmt.Print(i18n.Sprintf("  ➜  本地访问:   http://127.0.0.1:%d (免配对)\n",
		"  ➜  Local:        http://127.0.0.1:%d (No pairing needed)\n", *port))
	if lanURL != "-" {
		if authPolicy.TrustLAN {
			fmt.Print(i18n.Sprintf("  ➜  局域网络:   %s (已信任免配对)\n",
				"  ➜  LAN:          %s (Trusted, no pairing needed)\n", lanURL))
		} else {
			fmt.Print(i18n.Sprintf("  ➜  局域网络:   %s (需配对码)\n",
				"  ➜  LAN:          %s (Pairing required)\n", lanURL))
		}
	}
	if ipv6Active {
		fmt.Print(i18n.Sprintf("  ➜  双栈监听:   IPv4 / IPv6 双栈已开启 (%s | 支持 Tailscale/反代/DDNS 直连)\n",
			"  ➜  Listen Stack: IPv4 / IPv6 dual-stack enabled (%s | Tailscale/proxy/DDNS direct ready)\n", listenAddr))
	}
	if tlsServer != nil {
		tlsDisplayHost := strings.TrimSpace(*ddnsHost)
		if tlsDisplayHost == "" {
			tlsDisplayHost = "<your-ddns-domain>"
		}
		cleanDisplayHost := strings.Trim(tlsDisplayHost, "[]")
		tlsDisplayURL := fmt.Sprintf("https://%s", net.JoinHostPort(cleanDisplayHost, strconv.Itoa(*tlsPortFlag)))
		if *tlsPortFlag == 443 {
			if strings.Contains(cleanDisplayHost, ":") {
				tlsDisplayURL = fmt.Sprintf("https://[%s]", cleanDisplayHost)
			} else {
				tlsDisplayURL = "https://" + cleanDisplayHost
			}
		}
		fmt.Print(i18n.Sprintf("  ➜  原生 HTTPS: %s (TLS 1.2+，证书自动热重载，监听 %s)\n",
			"  ➜  Native HTTPS: %s (TLS 1.2+, auto-reload cert, listening on %s)\n", tlsDisplayURL, tlsListenAddr))
	}
	bannerShownPortalURL := ""
	if customRelayRes != nil {
		fmt.Print(i18n.Sprintf("  ➜  云端穿透:   自建 E2EE 中继已就绪 (%s | 跳过公共调度器)\n",
			"  ➜  Cloud Tunnel: Self-hosted E2EE relay active (%s | BYO-Relay)\n", customRelayRes.URL))
	} else if cfDomain != "" {
		if cfDomainMode == tunnel.ModeRelayV1 {
			fmt.Print(i18n.T("  ➜  云端穿透:   E2EE 端到端加密专属多池已就绪 (强制配对)\n",
				"  ➜  Cloud Tunnel: E2EE exclusive multi-node relay active (Pairing required)\n"))
			if portalURL := tunnel.OfficialRelayPortalURL(cfCfg.WorkerURL, cfDomain); portalURL != "" {
				bannerShownPortalURL = portalURL
				fmt.Print(i18n.Sprintf("  ➜  专属公网:   %s (PC/手机浏览器直达，切节点免重配)\n",
					"  ➜  Public Web:   %s (PC/Mobile browser, survives node switches)\n", portalURL))
			}
		} else {
			fmt.Print(i18n.T("  ➜  云端穿透:   Cloudflare 专属域名已生成 (强制配对)\n",
				"  ➜  Cloud Tunnel: Cloudflare exclusive HTTPS domain active (Pairing required)\n"))
		}
	} else if cfCfg.Enabled {
		fmt.Print(i18n.T("  ➜  云端穿透:   云端专属隧道后台连接中... (强制配对)\n",
			"  ➜  Cloud Tunnel: Cloud exclusive HTTPS tunnel connecting in background... (Pairing required)\n"))
	} else if *ddnsHost != "" {
		fmt.Print(i18n.T("  ➜  云端穿透:   DDNS 专属域名已配置 (强制配对)\n",
			"  ➜  Cloud Tunnel: DDNS domain configured (Pairing required)\n"))
	}
	var secFlags []string
	if forceE2EE {
		secFlags = append(secFlags, "FORCE_E2EE")
	}
	if relayDisableWeb {
		secFlags = append(secFlags, "RELAY_DISABLE_WEB")
	}
	if strictReplay {
		secFlags = append(secFlags, "STRICT_REPLAY")
	}
	secSuffix := ""
	if len(secFlags) > 0 {
		secSuffix = " [" + strings.Join(secFlags, ", ") + "]"
	}
	if authPolicy.TrustLAN {
		fmt.Print(i18n.Sprintf("  ➜  安全策略:   局域网已信任免密放行 (可通过 mgy lan 切换策略)%s\n",
			"  ➜  Security:     LAN trusted without pairing (Switch policy via mgy lan)%s\n", secSuffix))
	} else {
		fmt.Print(i18n.Sprintf("  ➜  安全策略:   局域网标准安全配对 (可通过 mgy lan 切换策略)%s\n",
			"  ➜  Security:     LAN standard pairing (Switch policy via mgy lan)%s\n", secSuffix))
	}
	fmt.Print(i18n.Sprintf("  ➜  目标实例:   %s\n",
		"  ➜  Core Engine:  %s\n", upstreamDesc))
	fmt.Print(i18n.Sprintf("  ➜  远程推送:   %s\n",
		"  ➜  Remote Push:  %s\n", pushSummary))
	fmt.Print(i18n.Sprintf("  ➜  已配设备:   %s\n",
		"  ➜  Paired:       %s\n", deviceDesc))
	if hubMgr != nil {
		hubModeLabel := i18n.T("本机 + 局域网多机聚合", "Local + LAN Multi-Node")
		if hubMgr.Headless() {
			hubModeLabel = i18n.T("无头聚合 (Headless)", "Headless Aggregator")
		}
		fmt.Print(i18n.Sprintf("  ➜  Hub 模式:   %s (已存节点: %d | 加入码: %s)\n",
			"  ➜  Hub Mode:     %s (Nodes: %d | Join Code: %s)\n",
			hubModeLabel, len(hubMgr.Store().ListNodes()), hubMgr.JoinCode()))
		joinTarget := lanURL
		if joinTarget == "-" {
			joinTarget = fmt.Sprintf("http://127.0.0.1:%d", *port)
		}
		fmt.Print(i18n.Sprintf("  ➜  节点接入:   mgy node -hub %s -code %s\n",
			"  ➜  Join Node:    mgy node -hub %s -code %s\n", joinTarget, hubMgr.JoinCode()))
		if len(startupDiscovered) > 0 {
			fmt.Print(i18n.Sprintf("  ➜  局域网发现: 扫到 %d 台待配对 mgy 设备（需 6 位确认码）:\n",
				"  ➜  LAN Scan:     Found %d mgy host(s) awaiting pairing code:\n", len(startupDiscovered)))
			for _, d := range startupDiscovered {
				fmt.Printf("       • %s (%s)  [mgy hub pair %s]\n", d.Name, d.BaseURL, d.Name)
			}
		} else if !disableDiscovery {
			fmt.Print(i18n.T("  ➜  局域网发现: 暂未发现新的局域网 mgy（其他电脑运行 mgy 后可执行 mgy hub scan 或 mgy hub pair <名称/IP>）\n",
				"  ➜  LAN Scan:     No new LAN mgy hosts yet (run `mgy hub scan` or `mgy hub pair <name|IP>` anytime)\n"))
		}
	} else if hubCfg.Mode == modeNode && nodeAgent != nil {
		hubTarget := nodeAgent.HubURL()
		if hubTarget == "" {
			hubTarget = i18n.T("局域网自动发现中...", "LAN Auto-Discovering...")
		}
		fmt.Print(i18n.Sprintf("  ➜  节点模式:   %s (%s) -> Hub: %s\n",
			"  ➜  Node Mode:    %s (%s) -> Hub: %s\n", nodeAgent.NodeName(), nodeAgent.NodeID(), hubTarget))
	} else if nodeAgent != nil && len(nodeAgent.ListHubLinks()) > 0 {
		links := nodeAgent.ListHubLinks()
		names := make([]string, 0, len(links))
		for _, lk := range links {
			names = append(names, lk.HubName)
		}
		fmt.Print(i18n.Sprintf("  ➜  已连 Hub:   %d 个 (%s | 可用 mgy hub links 管理)\n",
			"  ➜  Linked Hubs:  %d (%s | manage via mgy hub links)\n", len(links), strings.Join(names, ", ")))
	}
	fmt.Println("  --------------------------------------------------")

	shouldPrintQR := false
	if qrExplicitlySet {
		shouldPrintQR = *printQR
	} else if hubCfg.Mode == modeNode {
		// LAN nodes rely on the unified Hub for mobile QR pairing.
		shouldPrintQR = false
	} else {
		// 未显式指定 -qr 时：未配对设备自动打印二维码；已有配对设备则保持界面清爽
		shouldPrintQR = deviceCount == 0
	}

	initialQRHost := qrHost
	printedInitialQR := false
	if shouldPrintQR {
		if initialSession, err := pairingMgr.GenerateSession(5 * time.Minute); err == nil {
			auth.PrintPairingQRCode(qrHost, qrPort, initialSession.Code, cfDomain != "", extraHosts...)
			printedInitialQR = true
		} else {
			slog.Warn(i18n.T("⚠️  无法生成初始配对二维码", "⚠️  Failed to generate initial pairing QR code"), "err", err)
		}
	} else if deviceCount > 0 {
		fmt.Println(i18n.T("  💡 提示: 执行 `mgy pair` 可随时申请新设备配对二维码。",
			"  💡 Tip: Run `mgy pair` anytime to request a new device pairing QR code."))
		fmt.Println()
	}

	// Start public tunnel asynchronously after local HTTP server is already bound and serving (P1-5).
	// Supports:
	//   - Case 0 (BYO-Relay via MGY_CUSTOM_RELAY_*): connects directly to the user's self-hosted mgy-relay
	//     without contacting dispatcher.jiuge.space, touching cf_tunnel.json, or downloading cloudflared.
	//   - Case A (brand-new install or all paired devices E2EE-ready): directly uses dispatcher choice
	//     (relay_v1 E2EE pool without downloading cloudflared, with automatic Cloudflare fallback if all VPS nodes fail).
	//   - Case B (legacy non-E2EE paired devices exist): Dual-Track migration — keeps legacy Cloudflare Tunnel alive
	//     for un-upgraded Apps while spinning up parallel E2EE relay_v1 for upgraded Apps; once all devices upgrade
	//     to E2EE, automatically retires legacy Cloudflare Tunnel after a 30s drain grace window.
	if customRelayRes != nil {
		go func(res *tunnel.CFTunnelResult) {
			prov, err := tunnel.NewProviderWithOptions(watcherCtx, res, &cfCfg, tunnel.ProviderOptions{
				RelayListener: relayListener,
				LocalAddr:     localWSAddr,
			})
			if err != nil {
				if watcherCtx.Err() == nil {
					slog.Warn(i18n.T("⚠️  自建 E2EE 中继引擎准备失败", "⚠️  Failed to prepare self-hosted E2EE relay"), "err", err)
				}
				return
			}
			if err := prov.Start(watcherCtx); err != nil {
				slog.Warn(i18n.T("⚠️  启动自建 E2EE 中继连接失败", "⚠️  Failed to start self-hosted E2EE relay"), "endpoint", res.RelayEndpoint, "err", err)
				return
			}
			cfMu.Lock()
			if watcherCtx.Err() != nil {
				cfMu.Unlock()
				prov.Stop()
				return
			}
			activeTunnel = prov
			cfMu.Unlock()
			slog.Info("✅ [BYO-Relay] 自建 E2EE 中继隧道已连接", "endpoint", res.RelayEndpoint, "url", res.URL)
		}(customRelayRes)
	} else if cfCfg.Enabled {
		hadCachedDomain := cfDomain != ""
		lanExtra := netAddrs.LANIPv4
		go func(cfgCopy config.CloudflareConfig, preloaded *tunnel.CFTunnelResult) {
			var fallbackOnce sync.Once
			var retireCFOnce sync.Once
			var liveTunnelQROnce sync.Once
			var portalAnnounceMu sync.Mutex
			announcedPortalURL := bannerShownPortalURL

			announcePortalURLIfNew := func(subdomain string) {
				if watcherCtx.Err() != nil {
					return
				}
				portalURL := tunnel.OfficialRelayPortalURL(cfgCopy.WorkerURL, subdomain)
				if portalURL == "" {
					return
				}
				portalAnnounceMu.Lock()
				if announcedPortalURL == portalURL {
					portalAnnounceMu.Unlock()
					return
				}
				announcedPortalURL = portalURL
				portalAnnounceMu.Unlock()

				unlock := auth.ConsoleLock()
				fmt.Print(i18n.Sprintf(
					"\n  🌐 已分配专属公网子域名: %s\n     PC/手机浏览器可直接访问工作台（切节点自动跟踪，免重新配对）\n\n",
					"\n  🌐 Dedicated public subdomain ready: %s\n     Open directly in PC/Mobile browser (auto-follows node switches, no re-pairing)\n\n",
					portalURL,
				))
				unlock()
			}

			printLiveTunnelQRIfNeeded := func(subdomain string) {
				sub := strings.TrimSpace(subdomain)
				if sub == "" || !shouldPrintQR || watcherCtx.Err() != nil {
					return
				}
				if !qrExplicitlySet && len(authStore.ListDevices()) > 0 {
					return
				}
				// If startup already printed a cloud QR pointing to this exact same live node, avoid duplicating it.
				if printedInitialQR && hadCachedDomain && strings.EqualFold(sub, strings.TrimSpace(initialQRHost)) {
					return
				}
				liveTunnelQROnce.Do(func() {
					if sess, sErr := pairingMgr.GenerateSession(5 * time.Minute); sErr == nil {
						var extras []string
						if lanExtra != "" {
							extras = append(extras, lanExtra)
						}
						auth.PrintPairingQRCode(sub, 443, sess.Code, true, extras...)
					}
				})
			}

			makeRelayOpts := func(isDualTrack bool) tunnel.ProviderOptions {
				return tunnel.ProviderOptions{
					RelayListener: relayListener,
					LocalAddr:     localWSAddr,
					RefreshFunc: func(ctx context.Context) ([]relay.NodeConfig, error) {
						if cfgCopy.WorkerURL == "" {
							return nil, fmt.Errorf("worker url empty")
						}
						fresh, err := tunnel.RegisterOrFetchTunnelWithOptions(ctx, cfgCopy.WorkerURL, cfgCopy.InviteCode, tunnel.RegisterOptions{
							ClientVersion: Version,
							Capabilities:  []string{tunnel.ModeRelayV1},
							SkipCache:     true,
						})
						if err != nil {
							return nil, err
						}
						if len(fresh.RelayNodes) > 0 {
							if !isDualTrack && cfgCopy.Token == "" {
								_ = tunnel.UpdateCachedRelayPool(nil, fresh.RelayNodes, nil)
							}
							return fresh.RelayNodes, nil
						}
						if fresh.RelayEndpoint != "" && fresh.Token != "" && fresh.URL != "" {
							healthURL := strings.Replace(fresh.RelayEndpoint, "wss://", "https://", 1)
							healthURL = strings.Replace(healthURL, "ws://", "http://", 1)
							healthURL = strings.Replace(healthURL, "/_mgy_tunnel", "/healthz", 1)
							single := []relay.NodeConfig{{
								ID: "default", Region: fresh.Region, Priority: 10,
								Endpoint: fresh.RelayEndpoint, HealthURL: healthURL,
								Subdomain: fresh.Subdomain, URL: fresh.URL, Token: fresh.Token,
							}}
							if !isDualTrack && cfgCopy.Token == "" {
								_ = tunnel.UpdateCachedRelayPool(nil, single, nil)
							}
							return single, nil
						}
						return nil, fmt.Errorf("no relay nodes returned")
					},
					OnEndpointChanged: func(node relay.NodeConfig) {
						if isDualTrack && authHandler.DualTrackRelayURL() != "" {
							authHandler.SetDualTrackRelayURL(node.URL)
						} else {
							authHandler.SetCloudEndpoint(node.URL, tunnel.ModeRelayV1)
							authHandler.SetPrimary(node.Subdomain, 443, true)
							if !isDualTrack && cfgCopy.Token == "" {
								_ = tunnel.UpdateCachedRelayPool(&node, nil, nil)
							}
						}
					},
					OnConnected: func(node relay.NodeConfig) {
						if isDualTrack && authHandler.DualTrackRelayURL() != "" {
							authHandler.SetDualTrackRelayURL(node.URL)
						} else {
							authHandler.SetCloudEndpoint(node.URL, tunnel.ModeRelayV1)
							authHandler.SetPrimary(node.Subdomain, 443, true)
							if !isDualTrack && cfgCopy.Token == "" {
								_ = tunnel.UpdateCachedRelayPool(&node, nil, nil)
							}
							if portalURL := tunnel.OfficialRelayPortalURL(cfgCopy.WorkerURL, node.Subdomain); portalURL != "" {
								slog.Info("🌐 [RelayPool] E2EE 专属多池已连接", "node", node.ID, "portal_url", portalURL)
							}
							announcePortalURLIfNew(node.Subdomain)
							printLiveTunnelQRIfNeeded(node.Subdomain)
						}
					},
					OnAllFailed: func() {
						// Once running on the multi-VPS E2EE relay pool (which includes Cloudflare-proxied
						// E2EE fallback nodes), stay in relay_v1 and never re-provision Cloudflare Tunnels
						// unless explicitly opted-in via MGY_ALLOW_CF_FALLBACK=1.
						allowCFFallback := strings.EqualFold(strings.TrimSpace(os.Getenv("MGY_ALLOW_CF_FALLBACK")), "1") ||
							strings.EqualFold(strings.TrimSpace(os.Getenv("MGY_ALLOW_CF_FALLBACK")), "true")
						if !allowCFFallback || isDualTrack || cfgCopy.Token != "" || cfgCopy.WorkerURL == "" {
							slog.Warn("⚠️  [RelayPool] 当前所有中继节点暂时不可达，将持续自动退避重连 E2EE 节点池（不再回退 Cloudflare Tunnel）")
							return
						}
						fallbackOnce.Do(func() {
							slog.Warn("⚠️  [RelayPool] 所有中继节点持续不可用，正在自动回退至 Cloudflare 兜底隧道...")
							fbRes, fbErr := tunnel.RegisterOrFetchTunnelWithOptions(watcherCtx, cfgCopy.WorkerURL, cfgCopy.InviteCode, tunnel.RegisterOptions{
								ClientVersion: Version,
								Capabilities:  []string{tunnel.ModeCloudflare},
								SkipCache:     true,
							})
							if fbErr != nil || fbRes == nil || watcherCtx.Err() != nil {
								slog.Warn("⚠️  [Fallback] Cloudflare 兜底隧道注册失败", "err", fbErr)
								return
							}
							fbProv, pErr := tunnel.NewProvider(watcherCtx, fbRes, &cfgCopy)
							if pErr != nil {
								slog.Warn("⚠️  [Fallback] Cloudflare 兜底隧道初始化失败", "err", pErr)
								return
							}
							if sErr := fbProv.Start(watcherCtx); sErr != nil {
								slog.Warn("⚠️  [Fallback] Cloudflare 兜底隧道启动失败", "err", sErr)
								return
							}
							cfMu.Lock()
							if watcherCtx.Err() != nil {
								cfMu.Unlock()
								fbProv.Stop()
								return
							}
							if secondaryTunnel != nil {
								secondaryTunnel.Stop()
							}
							secondaryTunnel = fbProv
							cfMu.Unlock()
							authHandler.SetCloudEndpoint(fbProv.PublicURL(), tunnel.ModeCloudflare)
							authHandler.SetPrimary(fbProv.Subdomain(), 443, true)
							slog.Info("✅ [Fallback] Cloudflare 兜底隧道已自动激活", "url", fbProv.PublicURL())
							printLiveTunnelQRIfNeeded(fbProv.Subdomain())
						})
					},
				}
			}

			hasLegacy := authStore.HasLegacyNonE2EEDevices()
			cfRes := preloaded
			if hasLegacy {
				// Case B: Dual-Track migration — keep existing legacy Cloudflare Tunnel running for un-upgraded
				// native mobile apps. If the dispatcher has sunset new CF tunnel provisioning (e.g. HTTP 410),
				// gracefully fall through to pure E2EE relay_v1 instead of leaving the gateway offline.
				if cfRes == nil {
					var err error
					cfRes, err = tunnel.RegisterOrFetchTunnelWithOptions(watcherCtx, cfgCopy.WorkerURL, cfgCopy.InviteCode, tunnel.RegisterOptions{
						ClientVersion: Version,
						Capabilities:  []string{tunnel.ModeCloudflare},
					})
					if err != nil {
						if watcherCtx.Err() == nil {
							slog.Warn("⚠️  [DualTrack] 旧版 Cloudflare 隧道不可用（可能已停发新隧道），自动切换至纯 E2EE 中继节点池", "err", err)
						}
						hasLegacy = false
						cfRes = nil
					}
				}
			}
			if !hasLegacy {
				// Case A: Pure modern startup (brand-new install, all mobile devices E2EE-ready, or CF sunset fallback).
				if cfRes == nil {
					var err error
					cfRes, err = tunnel.RegisterOrFetchTunnel(watcherCtx, cfgCopy.WorkerURL, cfgCopy.InviteCode)
					if err != nil {
						if watcherCtx.Err() == nil {
							slog.Warn(i18n.T("⚠️  云端隧道注册失败", "⚠️  Cloud tunnel registration failed"), "err", err)
						}
						return
					}
				} else if cfRes.EffectiveMode() == tunnel.ModeRelayV1 && cfgCopy.Token == "" && cfgCopy.WorkerURL != "" {
					// Refresh RELAY_POOL dynamically on boot so newly added VPS nodes take effect immediately.
					refreshCtx, cancelRefresh := context.WithTimeout(watcherCtx, 6*time.Second)
					freshRes, rErr := tunnel.RegisterOrFetchTunnelWithOptions(refreshCtx, cfgCopy.WorkerURL, cfgCopy.InviteCode, tunnel.RegisterOptions{
						ClientVersion: Version,
						Capabilities:  tunnel.SupportedCapabilities(),
						SkipCache:     true,
					})
					cancelRefresh()
					if rErr == nil && freshRes != nil && freshRes.EffectiveMode() == tunnel.ModeRelayV1 {
						cfRes = freshRes
					}
				} else if cfRes.EffectiveMode() == tunnel.ModeCloudflare && cfgCopy.Token == "" && cfgCopy.WorkerURL != "" {
					// All active mobile devices are already E2EE-ready, but local cf_tunnel.json still caches a legacy CF tunnel:
					// proactively upgrade to the E2EE relay pool (2 quick attempts before falling back to cached CF).
					for attempt := 0; attempt < 2 && watcherCtx.Err() == nil; attempt++ {
						refreshCtx, cancelRefresh := context.WithTimeout(watcherCtx, 8*time.Second)
						freshRes, rErr := tunnel.RegisterOrFetchTunnelWithOptions(refreshCtx, cfgCopy.WorkerURL, cfgCopy.InviteCode, tunnel.RegisterOptions{
							ClientVersion: Version,
							Capabilities:  tunnel.SupportedCapabilities(),
							SkipCache:     true,
						})
						cancelRefresh()
						if rErr == nil && freshRes != nil && freshRes.EffectiveMode() == tunnel.ModeRelayV1 {
							_ = tunnel.InvalidateTunnelCache()
							cfRes = freshRes
							break
						}
						if attempt == 0 {
							select {
							case <-watcherCtx.Done():
							case <-time.After(3 * time.Second):
							}
						}
					}
				}
			}

			if cfRes == nil || watcherCtx.Err() != nil {
				return
			}

			prov, err := tunnel.NewProviderWithOptions(watcherCtx, cfRes, &cfgCopy, makeRelayOpts(false))
			if err != nil {
				if watcherCtx.Err() == nil {
					slog.Warn(i18n.T("⚠️  穿透引擎准备失败", "⚠️  Failed to prepare tunnel engine"), "mode", cfRes.EffectiveMode(), "err", err)
				}
				return
			}
			if err := prov.Start(watcherCtx); err != nil {
				slog.Warn(i18n.T("⚠️  启动公网穿透隧道失败", "⚠️  Failed to start public tunnel"), "mode", prov.Mode(), "err", err)
				return
			}
			cfMu.Lock()
			if watcherCtx.Err() != nil {
				cfMu.Unlock()
				prov.Stop()
				return
			}
			activeTunnel = prov
			cfMu.Unlock()

			authHandler.SetCloudEndpoint(prov.PublicURL(), prov.Mode())
			authHandler.SetPrimary(prov.Subdomain(), 443, true)
			if poolProv, ok := prov.(*relay.PoolProvider); ok && cfgCopy.Token == "" {
				activeNode := poolProv.ActiveNode()
				_ = tunnel.UpdateCachedRelayPool(&activeNode, cfRes.RelayNodes, cfRes)
			}
			// For relay_v1, defer QR re-print until OnConnected fires so the scanned node actually has a live tunnel.
			if prov.Mode() != tunnel.ModeRelayV1 {
				printLiveTunnelQRIfNeeded(prov.Subdomain())
			}

			// If a transient boot-time network failure forced an E2EE-ready gateway to start with cached CF,
			// retry migrating to the E2EE relay pool in the background so legacy cloudflared retires without restart.
			if !hasLegacy && prov.Mode() == tunnel.ModeCloudflare && cfgCopy.Token == "" && cfgCopy.WorkerURL != "" {
				go func(oldCF tunnel.Provider) {
					backoffs := []time.Duration{30 * time.Second, 2 * time.Minute, 5 * time.Minute, 10 * time.Minute}
					for attempt := 0; watcherCtx.Err() == nil; attempt++ {
						wait := backoffs[len(backoffs)-1]
						if attempt < len(backoffs) {
							wait = backoffs[attempt]
						}
						timer := time.NewTimer(wait)
						select {
						case <-watcherCtx.Done():
							timer.Stop()
							return
						case <-timer.C:
						}
						if authStore.HasLegacyNonE2EEDevices() || watcherCtx.Err() != nil {
							continue
						}
						refreshCtx, cancelRefresh := context.WithTimeout(watcherCtx, 10*time.Second)
						freshRes, rErr := tunnel.RegisterOrFetchTunnelWithOptions(refreshCtx, cfgCopy.WorkerURL, cfgCopy.InviteCode, tunnel.RegisterOptions{
							ClientVersion: Version,
							Capabilities:  tunnel.SupportedCapabilities(),
							SkipCache:     true,
						})
						cancelRefresh()
						if rErr != nil || freshRes == nil || freshRes.EffectiveMode() != tunnel.ModeRelayV1 {
							continue
						}
						relayProv, pErr := tunnel.NewProviderWithOptions(watcherCtx, freshRes, &cfgCopy, makeRelayOpts(false))
						if pErr != nil {
							continue
						}
						if sErr := relayProv.Start(watcherCtx); sErr != nil {
							continue
						}
						cfMu.Lock()
						if watcherCtx.Err() != nil || activeTunnel != oldCF {
							cfMu.Unlock()
							relayProv.Stop()
							return
						}
						activeTunnel = relayProv
						cfMu.Unlock()

						authHandler.SetCloudEndpoint(relayProv.PublicURL(), tunnel.ModeRelayV1)
						authHandler.SetPrimary(relayProv.Subdomain(), 443, true)
						_ = tunnel.InvalidateTunnelCache()
						if poolProv, ok := relayProv.(*relay.PoolProvider); ok {
							activeNode := poolProv.ActiveNode()
							_ = tunnel.UpdateCachedRelayPool(&activeNode, freshRes.RelayNodes, freshRes)
						}
						announcePortalURLIfNew(relayProv.Subdomain())
						slog.Info("✅ [RelayPool] 后台重试成功：已从缓存 Cloudflare Tunnel 自动迁移至 E2EE 中继节点池", "url", relayProv.PublicURL())

						drain := time.NewTimer(15 * time.Second)
						select {
						case <-watcherCtx.Done():
							drain.Stop()
						case <-drain.C:
						}
						oldCF.Stop()
						return
					}
				}(prov)
			}

			// Dual-Track Step 2: While legacy Cloudflare Tunnel serves older Apps, attempt to launch parallel
			// E2EE relay_v1 pool so upgraded Apps silently switch over without re-scanning QR codes.
			if hasLegacy && prov.Mode() == tunnel.ModeCloudflare && cfgCopy.Token == "" && cfgCopy.WorkerURL != "" && authHandler.E2EEIdentity() != nil {
				var relayRes *tunnel.CFTunnelResult
				var rErr error
				for attempt := 0; attempt < 3 && watcherCtx.Err() == nil; attempt++ {
					relayRes, rErr = tunnel.RegisterOrFetchTunnelWithOptions(watcherCtx, cfgCopy.WorkerURL, cfgCopy.InviteCode, tunnel.RegisterOptions{
						ClientVersion: Version,
						Capabilities:  []string{tunnel.ModeRelayV1},
						SkipCache:     true,
					})
					if rErr == nil && relayRes != nil && relayRes.EffectiveMode() == tunnel.ModeRelayV1 {
						break
					}
					if attempt < 2 {
						select {
						case <-watcherCtx.Done():
						case <-time.After(2 * time.Second):
						}
					}
				}
				if rErr != nil {
					slog.Warn("⚠️  [DualTrack] 获取并行 E2EE 中继节点池失败，暂保持 Cloudflare 隧道", "err", rErr)
				} else if relayRes != nil && relayRes.EffectiveMode() == tunnel.ModeRelayV1 && watcherCtx.Err() == nil {
					relayProv, pErr := tunnel.NewProviderWithOptions(watcherCtx, relayRes, &cfgCopy, makeRelayOpts(true))
					if pErr != nil {
						slog.Warn("⚠️  [DualTrack] 初始化并行 E2EE 中继引擎失败", "err", pErr)
					} else if sErr := relayProv.Start(watcherCtx); sErr != nil {
						slog.Warn("⚠️  [DualTrack] 启动并行 E2EE 中继隧道失败", "err", sErr)
					} else {
							cfMu.Lock()
							if watcherCtx.Err() != nil {
								cfMu.Unlock()
								relayProv.Stop()
								return
							}
							secondaryTunnel = relayProv
							cfMu.Unlock()

							authHandler.SetDualTrackRelayURL(relayProv.PublicURL())
							slog.Info("🚀 [DualTrack] 并行 E2EE 中继通道已就绪，旧版 App 继续走 Cloudflare，新版 App 自动无感切换",
								"relay_url", relayProv.PublicURL())
							announcePortalURLIfNew(relayProv.Subdomain())

							triggerRetireCF := func(reason string) {
								retireCFOnce.Do(func() {
									go func() {
										timer := time.NewTimer(30 * time.Second)
										defer timer.Stop()
										select {
										case <-watcherCtx.Done():
											return
										case <-timer.C:
										}
										if authStore.HasLegacyNonE2EEDevices() || watcherCtx.Err() != nil {
											return
										}
										cfMu.Lock()
										oldCF := activeTunnel
										newPrimary := secondaryTunnel
										if newPrimary != nil && newPrimary.Mode() == tunnel.ModeRelayV1 {
											activeTunnel = newPrimary
											secondaryTunnel = nil
										} else {
											oldCF = nil
										}
										cfMu.Unlock()
										if newPrimary != nil && oldCF != nil {
											authHandler.SetCloudEndpoint(newPrimary.PublicURL(), tunnel.ModeRelayV1)
											authHandler.SetPrimary(newPrimary.Subdomain(), 443, true)
											authHandler.SetDualTrackRelayURL("")
											oldCF.Stop()
											_ = tunnel.InvalidateTunnelCache()
											if poolProv, ok := newPrimary.(*relay.PoolProvider); ok && cfgCopy.Token == "" {
												activeNode := poolProv.ActiveNode()
												_ = tunnel.UpdateCachedRelayPool(&activeNode, relayRes.RelayNodes, relayRes)
											}
											slog.Info("✅ [DualTrack] 已平滑退役旧版 Cloudflare Tunnel，全面切换至 E2EE 中继节点池", "reason", reason)
										}
									}()
								})
							}

							authHandler.SetOnDeviceE2EEUpgraded(func(allUpgraded bool) {
								if !allUpgraded {
									return
								}
								triggerRetireCF("all_devices_e2ee_upgraded")
							})

							// Periodically check whether remaining legacy devices aged past LegacyNonE2EEActiveWindow
							// so long-running gateways also retire legacy Cloudflare Tunnels automatically without restart.
							go func() {
								ticker := time.NewTicker(6 * time.Hour)
								defer ticker.Stop()
								for {
									select {
									case <-watcherCtx.Done():
										return
									case <-ticker.C:
										if !authStore.HasLegacyNonE2EEDevices() {
											triggerRetireCF("legacy_devices_inactive_expired")
											return
										}
									}
								}
							}()
					}
				}
			}
		}(cfCfg, cachedCFRes)
	}

	// Non-blocking background check for newer gateway releases (rate-limited to once per 12h)
	updater.StartBackgroundUpdateCheck(watcherCtx, Version)

	var restartBinaryPath string
	select {
	case <-stopCh:
		slog.Info(i18n.T("🛑 网关正在安全停止...", "🛑 Gateway is gracefully shutting down..."))
	case restartBinaryPath = <-restartCh:
		slog.Info(i18n.T("🔄 mgy 网关更新完成，正在优雅重启以加载新版本...", "🔄 mgy gateway updated, gracefully restarting to load the new version..."), "binary", restartBinaryPath)
	}

	// 1. Stop background watchers, inspector polling, and managed CLI subprocess first
	cancelWatcher()
	if hubMgr != nil {
		hubMgr.Stop()
	}
	insp.Stop()
	if cliSup != nil {
		cliSup.Stop()
	}
	stopCFTunnel()

	// 2. Gracefully close all tracked WebSocket connections so server.Shutdown can drain
	p.Shutdown()

	// 3. Shutdown HTTP servers with 10s timeout (hijacked WS conns already closed)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = relayServer.Shutdown(ctx)
	if innerWSServer != nil {
		_ = innerWSServer.Shutdown(ctx)
	}
	if tlsServer != nil {
		if err := tlsServer.Shutdown(ctx); err != nil {
			slog.Warn("Native TLS server shutdown error", "err", err)
		}
	}
	if err := server.Shutdown(ctx); err != nil {
		slog.Warn("Server shutdown error", "err", err)
	}
	slog.Info(i18n.T("✅ 网关已完全退出。", "✅ Gateway stopped cleanly."))
	return restartBinaryPath
}

func formatUpstreamBannerDesc(headless bool, cur *inspector.InstanceInfo, reason string, cliStatus *inspector.CLISupervisorStatus) string {
	if headless {
		return i18n.T("无头 Hub 模式 (仅聚合局域网节点)", "Headless Hub mode (LAN nodes only)")
	}
	if cur != nil && cur.IsHealthy {
		if cliStatus != nil && cliStatus.PID > 0 && cur.PID == cliStatus.PID {
			return i18n.Sprintf("已连接 (PID %d, 端口 %d, 托管 CLI)", "Connected (PID %d, Port %d, Managed CLI)", cur.PID, cur.Port)
		}
		return i18n.Sprintf("已连接 (PID %d, 端口 %d)", "Connected (PID %d, Port %d)", cur.PID, cur.Port)
	}
	if cliStatus != nil {
		switch cliStatus.State {
		case inspector.CLISupervisorBinaryMissing:
			return i18n.T(
				"未找到 agy CLI（请先安装 agy 或在 .env 中设置 MGY_CLI_BINARY）",
				"agy CLI not found (install agy or set MGY_CLI_BINARY in .env)",
			)
		case inspector.CLISupervisorStarting, inspector.CLISupervisorRunning:
			return i18n.T(
				"托管 Antigravity CLI (agy) 启动连接中...",
				"Managed Antigravity CLI (agy) starting and connecting...",
			)
		}
	}
	switch reason {
	case inspector.ReasonCLIMissingCSRF:
		return i18n.T(
			"检测到 agy 未生成 daemon 文件且缺少 --csrf_token（建议运行 mgy -cli 或在 .env 配置 MGY_AUTO_START_CLI=1）",
			"agy running without daemon files or --csrf_token (use `mgy -cli` or set MGY_AUTO_START_CLI=1 in .env)",
		)
	case inspector.ReasonLSAccessDenied:
		return i18n.T(
			"权限隔离：Antigravity 与 mgy 权限不一致（请统一使用普通权限运行）",
			"Privilege mismatch: Antigravity and mgy are running at different elevation levels",
		)
	}
	return i18n.T("等待 Antigravity 启动...", "Waiting for Antigravity...")
}

func runVersionCmd() {
	fmt.Printf("Multigravity (mgy) %s\n", Version)
}

func runHelpCmd() {
	if i18n.IsZh() {
		fmt.Printf(`Multigravity (mgy) %s - Antigravity 统一移动伴侣与远程网关

用法:
  mgy [子命令] [参数]

常用子命令:
  run (默认)        启动网关服务 (局域网直连 + Cloudflare 专属 HTTPS 隧道)
  hub               以统一 Hub 模式启动或管理多机集群 (支持 scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              以局域网节点模式启动 mgy 并接入 Hub (支持 -hub/-code/-secret/-name)
  pair              向正在运行的网关申请配对二维码/链接 (支持 -open / -png / -copy / -uri / -hub 6位Hub接入码)
  cockpit           交互式配置 Cockpit 报表服务与安全 Token (支持 status/token/restart)
  cloudflare (cf)   交互式配置 Cloudflare 专属穿透隧道与域名 (支持 status/reset/enable)
  lan               交互式配置局域网安全配对策略 (支持 status/trust/pair)
  list              查看所有已配对授权的移动设备 (支持在线与离线查看)
  clear [all|id]    清除已配对的设备授权 (支持: mgy clear all 或 mgy clear <device-id>)
  service           安装与管理开机自动接管后台服务 (install/uninstall/start/stop/restart/status/logs)
  update            检查并一键更新 mgy 网关到最新正式版 (支持 -check/-force/-version)
  version           查看当前版本信息
  help              显示帮助信息

网关运行参数 (用于 mgy 或 mgy run):
  -port <端口号>          HTTP/WebSocket 监听端口 (默认: 58900, 环境变量: MULTIGRAVITY_PORT)
  -host <主机/IP>         监听地址 (默认: "" 全网卡 IPv4 监听, 配合 -ipv6 启用双栈; 设为 127.0.0.1 仅限本机)
  -ipv6                   启用 IPv4/IPv6 双栈监听，供 IPv6 反代/DDNS/Tailscale 直连 (默认: false, 环境变量: MULTIGRAVITY_ENABLE_IPV6=1)
  -tls-cert <证书路径>    可选原生 HTTPS 证书文件 PEM (与 -tls-key 配合启用独立 HTTPS 端口, 环境变量: MGY_TLS_CERT)
  -tls-key <私钥路径>     可选原生 HTTPS 私钥文件 PEM (支持 ACME 证书自动热重载, 环境变量: MGY_TLS_KEY)
  -tls-port <端口号>      原生 HTTPS 独立监听端口 (默认: 58943, 环境变量: MGY_TLS_PORT)
  -qr=<true|false>        启动时是否打印配对二维码 (默认: true)
  -poll <秒数>            Antigravity 实例轮询间隔 (默认: 5秒)
  -ddns <域名/IP>         公网 DDNS 域名或固定 IP 地址
  -trust-lan=<true|false> 是否信任局域网免配对访问 (默认: false, 环境变量: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>   仅在活跃任务期阻止宿主机空闲休眠 (默认: true, 环境变量: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja> 界面与终端语言 (默认: 自适应系统语言, 环境变量: MGY_LANG)
  -log-file <文件路径>    追加写入运行日志并自动按 10MB 轮转 (环境变量: MULTIGRAVITY_LOG_FILE)
  -cli                    自动托管启动 Antigravity CLI (agy --csrf_token=<随机UUID> remote-control serve, 环境变量: MGY_AUTO_START_CLI=1)
`, Version)
	} else if i18n.IsZhHant() {
		fmt.Printf(`Multigravity (mgy) %s - Antigravity 統一行動伴侶與遠端閘道

用法:
  mgy [子指令] [參數]

常用子指令:
  run (預設)        啟動閘道服務 (區域網路直連 + Cloudflare 專屬 HTTPS 通道)
  hub               以統一 Hub 模式啟動或管理多機叢集 (支援 scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              以區域網路節點模式啟動 mgy 並接入 Hub (支援 -hub/-code/-secret/-name)
  pair              向執行中的閘道申請配對 QR Code / 連結 (支援 -open / -png / -copy / -uri / -hub 6 位 Hub 接入碼)
  cockpit           互動式設定 Cockpit 報表服務與安全 Token (支援 status/token/restart)
  cloudflare (cf)   互動式設定 Cloudflare 專屬穿透通道與網域 (支援 status/reset/enable)
  lan               互動式設定區域網路安全配對原則 (支援 status/trust/pair)
  list              檢視所有已配對授權的行動裝置 (支援線上與離線檢視)
  clear [all|id]    清除已配對的裝置授權 (支援: mgy clear all 或 mgy clear <device-id>)
  service           安裝與管理開機自動接管背景服務 (install/uninstall/start/stop/restart/status/logs)
  update            檢查並一鍵更新 mgy 閘道至最新正式版 (支援 -check/-force/-version)
  version           檢視目前版本資訊
  help              顯示說明資訊

閘道執行參數 (用於 mgy 或 mgy run):
  -port <連接埠>           HTTP/WebSocket 監聽連接埠 (預設: 58900, 環境變數: MULTIGRAVITY_PORT)
  -host <主機/IP>          監聽位址 (預設: "" 全網卡 IPv4 監聽，配合 -ipv6 啟用雙堆疊；設為 127.0.0.1 僅限本機)
  -ipv6                    啟用 IPv4/IPv6 雙堆疊監聽，供 IPv6 反代/DDNS/Tailscale 直連 (預設: false, 環境變數: MULTIGRAVITY_ENABLE_IPV6=1)
  -tls-cert <憑證路徑>     可選原生 HTTPS 憑證檔案 PEM (與 -tls-key 配合啟用獨立 HTTPS 連接埠, 環境變數: MGY_TLS_CERT)
  -tls-key <私鑰路徑>      可選原生 HTTPS 私鑰檔案 PEM (支援 ACME 憑證自動熱重新載入, 環境變數: MGY_TLS_KEY)
  -tls-port <連接埠>       原生 HTTPS 獨立監聽連接埠 (預設: 58943, 環境變數: MGY_TLS_PORT)
  -qr=<true|false>         啟動時是否列印配對 QR Code (預設: true)
  -poll <秒數>             Antigravity 實例輪詢間隔 (預設: 5 秒)
  -ddns <網域/IP>          公網 DDNS 網域或固定 IP 位址
  -trust-lan=<true|false>  是否信任區域網路免配對存取 (預設: false, 環境變數: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>    僅在活躍任務期間防止主機閒置休眠 (預設: true, 環境變數: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja> 介面與終端機語言 (預設: 自動偵測系統語言, 環境變數: MGY_LANG)
  -log-file <檔案路徑>     附加寫入執行日誌並自動按 10MB 輪替 (環境變數: MULTIGRAVITY_LOG_FILE)
  -cli                     自動託管啟動 Antigravity CLI (agy --csrf_token=<隨機UUID> remote-control serve, 環境變數: MGY_AUTO_START_CLI=1)
`, Version)
	} else if i18n.IsJa() {
		fmt.Printf(`Multigravity (mgy) %s - Antigravity 統合モバイルゲートウェイ

使い方:
  mgy [サブコマンド] [オプション]

主なサブコマンド:
  run (既定)        ゲートウェイを起動 (LAN 直結 + Cloudflare 専用 HTTPS トンネル)
  hub               統合 Hub モードでマルチホストを管理 (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              LAN ノードとして起動し Hub に接続 (-hub/-code/-secret/-name)
  pair              ペアリング QR コード/リンクまたは 6 桁 Hub 確認コードを発行 (-open / -png / -copy / -uri / -hub)
  cockpit           Cockpit レポートサービスとトークンを設定 (status/token/restart)
  cloudflare (cf)   Cloudflare トンネルとドメインを設定 (status/reset/enable)
  lan               LAN ペアリングセキュリティポリシーを設定 (status/trust/pair)
  list              ペアリング済みモバイル端末一覧を表示 (オンライン・オフライン対応)
  clear [all|id]    ペアリング済み端末の認可を取り消し (mgy clear all / mgy clear <device-id>)
  service           自動起動バックグラウンドサービスを管理 (install/uninstall/start/stop/restart/status/logs)
  update            mgy ゲートウェイを最新リリースへ更新 (-check/-force/-version)
  version           現在のバージョンを表示
  help              このヘルプを表示

起動オプション (mgy / mgy run):
  -port <番号>             HTTP/WebSocket 待受ポート (既定: 58900, 環境変数: MULTIGRAVITY_PORT)
  -host <ホスト/IP>        待受アドレス (既定: "" 全 IPv4 インターフェース、-ipv6 でデュアルスタック; 127.0.0.1 でローカル限定)
  -ipv6                    IPv4/IPv6 デュアルスタック待受を有効化 (既定: false, 環境変数: MULTIGRAVITY_ENABLE_IPV6=1)
  -tls-cert <証明書パス>   ネイティブ HTTPS PEM 証明書 (MGY_TLS_CERT)
  -tls-key <秘密鍵パス>    ネイティブ HTTPS PEM 秘密鍵 (ACME 自動リロード対応, MGY_TLS_KEY)
  -tls-port <番号>         ネイティブ HTTPS 専用ポート (既定: 58943, 環境変数: MGY_TLS_PORT)
  -qr=<true|false>         起動時にペアリング QR コードを表示 (既定: true)
  -poll <秒数>             Antigravity インスタンス監視間隔 (既定: 5秒)
  -ddns <ドメイン/IP>      公開 DDNS ドメインまたは固定 IP
  -trust-lan=<true|false>  LAN アクセスをペアリング不要で信頼 (既定: false, 環境変数: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>    タスク実行中のみホストのスリープを防止 (既定: true, 環境変数: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja> 表示およびターミナル言語 (既定: システムロケール自動検出, 環境変数: MGY_LANG)
  -log-file <ファイルパス> 実行ログを追記出力し 10MB ごとに自動ローテーション (環境変数: MULTIGRAVITY_LOG_FILE)
  -cli                     Antigravity CLI (agy --csrf_token=<ランダムUUID> remote-control serve) を自動起動・管理 (環境変数: MGY_AUTO_START_CLI=1)
`, Version)
	} else {
		fmt.Printf(`Multigravity (mgy) %s - Unified Mobile Gateway for Antigravity

Usage:
  mgy [subcommand] [flags]

Common Subcommands:
  run (default)     Start gateway service (Direct LAN + Cloudflare exclusive HTTPS tunnel)
  hub               Start or manage unified Hub multi-host cluster (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              Start mgy as a LAN node and join a Hub (-hub/-code/-secret/-name)
  pair              Request a new pairing QR/link or 6-char Hub confirmation code (-open / -png / -copy / -uri / -hub)
  cockpit           Interactively configure Cockpit report service & token (supports status/token/restart)
  cloudflare (cf)   Interactively configure Cloudflare tunnel & domain (supports status/reset/enable)
  lan               Interactively configure LAN pairing security policy (supports status/trust/pair)
  list              List all paired and authorized mobile devices (online & offline)
  clear [all|id]    Revoke paired device credentials (supports: mgy clear all or mgy clear <device-id>)
  service           Install & manage native auto-start background service (install/uninstall/start/stop/restart/status/logs)
  update            Check and update mgy gateway to the latest release (supports -check/-force/-version)
  version           Show current version information
  help              Show this help message

Gateway Startup Flags (for mgy or mgy run):
  -port <number>           HTTP/WebSocket listening port (default: 58900, env: MULTIGRAVITY_PORT)
  -host <host/IP>          Listening address (default: "" binds all IPv4 interfaces, or dual-stack with -ipv6; 127.0.0.1 for local only)
  -ipv6                    Enable IPv4/IPv6 dual-stack listening for IPv6 proxy/DDNS/Tailscale direct access (default: false, env: MULTIGRAVITY_ENABLE_IPV6=1)
  -tls-cert <cert-path>    Optional native HTTPS PEM cert file (pair with -tls-key for dedicated HTTPS port, env: MGY_TLS_CERT)
  -tls-key <key-path>      Optional native HTTPS PEM private key file (supports ACME auto-reload, env: MGY_TLS_KEY)
  -tls-port <number>       Dedicated native HTTPS listening port (default: 58943, env: MGY_TLS_PORT)
  -qr=<true|false>         Print pairing QR code on startup (default: true)
  -poll <seconds>          Antigravity instance health check polling interval (default: 5s)
  -ddns <domain/IP>        Public DDNS domain or fixed IP address
  -trust-lan=<true|false>  Trust LAN access without pairing code (default: false, env: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>    Prevent host idle sleep only while tasks run (default: true, env: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja> Interface and terminal language (default: auto-detect system locale, env: MGY_LANG)
  -log-file <file-path>    Append runtime logs with automatic 10MB rotation (env: MULTIGRAVITY_LOG_FILE)
  -cli                     Auto-launch & supervise Antigravity CLI (agy --csrf_token=<random-uuid> remote-control serve, env: MGY_AUTO_START_CLI=1)
`, Version)
	}
}

func runPairCmd(args []string) {
	fs := flag.NewFlagSet("pair", flag.ExitOnError)
	port := defaultPort()
	portFlag := fs.Int("port", port, i18n.T("网关端口", "Gateway port"))
	copyFlag := fs.Bool("copy", false, i18n.T("将生成的配对链接复制到系统剪贴板", "Copy the generated pairing URI to the system clipboard"))
	copyShortFlag := fs.Bool("c", false, i18n.T("-copy 的简写", "Shorthand for -copy"))
	uriOnlyFlag := fs.Bool("uri", false, i18n.T("仅输出纯净单行配对 URI（不打印二维码）", "Print only the raw single-line pairing URI without the QR code"))
	openFlag := fs.Bool("open", false, i18n.T("在本地默认浏览器打开离线高清矢量配对二维码页（免疫终端字体与行高失真）", "Generate a local offline vector QR card and open it in the default browser"))
	pngFlag := fs.String("png", "", i18n.T("将高清配对二维码保存为本地 PNG 图片文件（如 ~/.multigravity/pair-qr.png）", "Save a crisp pairing QR code PNG image to the specified local path"))
	hubFlag := fs.Bool("hub", false, i18n.T("签发 6 位局域网 Hub 二次确认码（用于将本机接入 mgy hub）", "Issue a 6-char LAN Hub confirmation code to pair this host with mgy hub"))
	_ = fs.Parse(args)

	targetPort := *portFlag
	shouldCopy := *copyFlag || *copyShortFlag
	uriOnly := *uriOnlyFlag
	shouldOpen := *openFlag
	pngPath := strings.TrimSpace(*pngFlag)

	adminToken := auth.GetAdminToken()
	if adminToken == "" {
		if path, _, err := auth.EnsureAdminToken(false); err == nil && path != "" {
			if b, err := os.ReadFile(path); err == nil {
				adminToken = strings.TrimSpace(string(b))
			}
		}
	}

	client := &http.Client{
		Timeout:   3 * time.Second,
		Transport: localtls.NewLoopbackTransport(), // SEC-AUDIT M-2: gate InsecureSkipVerify to loopback only
	}

	if *hubFlag {
		u := fmt.Sprintf("http://%s:%d/api/v1/hub/pair-code", localControlHost(), targetPort)
		req, err := http.NewRequest(http.MethodPost, u, nil)
		if err != nil {
			fmt.Fprint(os.Stderr, i18n.Sprintf("❌ 创建请求失败: %v\n", "❌ Failed to create request: %v\n", err))
			os.Exit(1)
		}
		if adminToken != "" {
			req.Header.Set("Authorization", "Bearer "+adminToken)
		}
		resp, err := client.Do(req)
		if err != nil {
			fmt.Fprint(os.Stderr, i18n.Sprintf("❌ 无法连接到网关 (端口 %d): %v\n", "❌ Unable to connect to gateway (port %d): %v\n", targetPort, err))
			fmt.Fprint(os.Stderr, i18n.T("   请确认网关是否已在运行 (启动命令: mgy 或 mgy run)\n", "   Please make sure the gateway is running (start with: mgy or mgy run)\n"))
			os.Exit(1)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		if resp.StatusCode != http.StatusOK {
			fmt.Fprint(os.Stderr, i18n.Sprintf("❌ 签发 Hub 确认码失败 (HTTP %d): %s\n", "❌ Failed to issue Hub confirmation code (HTTP %d): %s\n", resp.StatusCode, strings.TrimSpace(string(body))))
			os.Exit(1)
		}
		var codeResp hub.HubPairCodeResponse
		if err := json.Unmarshal(body, &codeResp); err != nil {
			fmt.Fprint(os.Stderr, i18n.Sprintf("❌ 解析返回失败: %v\n", "❌ Failed to parse response: %v\n", err))
			os.Exit(1)
		}
		target := codeResp.LANURL
		if target == "" {
			target = codeResp.NodeName
		}
		if uriOnly {
			fmt.Println(codeResp.Code)
		} else {
			fmt.Println()
			fmt.Println("  ==================================================================")
			fmt.Print(i18n.Sprintf4(
				"    🔐 Hub 局域网接入确认码 (%s)\n    确认码:  %s   (%d 秒内有效，限试 3 次)\n    在 Hub 端运行:  mgy hub pair %s -code %s\n",
				"    🔐 Hub 區域網路連線確認碼 (%s)\n    確認碼:  %s   (%d 秒內有效，限試 3 次)\n    在 Hub 端執行:  mgy hub pair %s -code %s\n",
				"    🔐 LAN Hub Confirmation Code (%s)\n    Code:  %s   (Valid %ds, max 3 tries)\n    Run on Hub:  mgy hub pair %s -code %s\n",
				"    🔐 LAN Hub 確認コード (%s)\n    コード:  %s   (%d 秒間有効・最大 3 回)\n    Hub 側で実行:  mgy hub pair %s -code %s\n",
				codeResp.NodeName, codeResp.FormattedCode, codeResp.ExpiresIn, target, codeResp.Code,
			))
			fmt.Println("  ==================================================================")
			fmt.Println()
		}
		if shouldCopy {
			if err := copyTextToClipboard(codeResp.Code); err != nil {
				fmt.Fprintf(os.Stderr, i18n.T4(
					"  ⚠️  未能写入剪贴板: %v\n",
					"  ⚠️  無法寫入剪貼簿: %v\n",
					"  ⚠️  Could not copy to clipboard: %v\n",
					"  ⚠️  クリップボードにコピーできませんでした: %v\n",
				), err)
			} else {
				fmt.Fprint(os.Stdout, i18n.T4(
					"  ✅ Hub 确认码已复制到剪贴板。\n\n",
					"  ✅ Hub 確認碼已複製到剪貼簿。\n\n",
					"  ✅ Hub confirmation code copied to clipboard.\n\n",
					"  ✅ Hub 確認コードをクリップボードにコピーしました。\n\n",
				))
			}
		}
		return
	}

	u := fmt.Sprintf("http://%s:%d/api/v1/auth/session", localControlHost(), targetPort)
	req, err := http.NewRequest(http.MethodPost, u, nil)
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.Sprintf("❌ 创建请求失败: %v\n", "❌ Failed to create request: %v\n", err))
		os.Exit(1)
	}
	if adminToken != "" {
		req.Header.Set("Authorization", "Bearer "+adminToken)
	}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.Sprintf("❌ 无法连接到网关 (端口 %d): %v\n", "❌ Unable to connect to gateway (port %d): %v\n", targetPort, err))
		fmt.Fprint(os.Stderr, i18n.T("   请确认网关是否已在运行 (启动命令: mgy 或 mgy run)\n", "   Please make sure the gateway is running (start with: mgy or mgy run)\n"))
		os.Exit(1)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		fmt.Fprint(os.Stderr, i18n.Sprintf("❌ 网关拒绝签发配对码 (HTTP %d): %s\n", "❌ Gateway refused to issue pairing code (HTTP %d): %s\n", resp.StatusCode, strings.TrimSpace(string(body))))
		if resp.StatusCode == http.StatusUnauthorized {
			fmt.Fprint(os.Stderr, i18n.T("   提示: 请确认管理员令牌已配置在环境变量 MULTIGRAVITY_ADMIN_TOKEN 或 ~/.multigravity/admin_token。\n",
				"   Tip: Please ensure admin token is configured in MULTIGRAVITY_ADMIN_TOKEN or ~/.multigravity/admin_token.\n"))
		}
		os.Exit(1)
	}

	var sessionResp struct {
		Code      string    `json:"code"`
		URI       string    `json:"uri"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&sessionResp); err != nil {
		fmt.Fprint(os.Stderr, i18n.Sprintf("❌ 解析网关返回失败: %v\n", "❌ Failed to parse gateway response: %v\n", err))
		os.Exit(1)
	}

	outputPairingSessionWithOptions(os.Stdout, os.Stderr, pairingOutputOptions{
		Code:        sessionResp.Code,
		URI:         sessionResp.URI,
		ExpiresAt:   sessionResp.ExpiresAt,
		URIOnly:     uriOnly,
		CopyClip:    shouldCopy,
		OpenBrowser: shouldOpen,
		PNGPath:     pngPath,
		DataDir:     config.GetDataDir(),
		IsTTY:       isInteractiveFile(os.Stdout),
		CopyFn:      copyTextToClipboard,
		OpenFn:      openLocalFileInBrowser,
	})
}

func outputPairingSession(
	out io.Writer,
	errOut io.Writer,
	code string,
	uri string,
	uriOnly bool,
	copyClip bool,
	copyFn func(string) error,
) {
	outputPairingSessionWithOptions(out, errOut, pairingOutputOptions{
		Code:     code,
		URI:      uri,
		URIOnly:  uriOnly,
		CopyClip: copyClip,
		IsTTY:    out == os.Stdout && isInteractiveFile(os.Stdout),
		CopyFn:   copyFn,
	})
}

func runListCmd(args []string) {
	fs := flag.NewFlagSet("list", flag.ExitOnError)
	port := defaultPort()
	portFlag := fs.Int("port", port, i18n.T("网关端口", "Gateway port"))
	_ = fs.Parse(args)

	targetPort := *portFlag
	adminToken := auth.GetAdminToken()
	if adminToken == "" {
		if path, _, err := auth.EnsureAdminToken(false); err == nil && path != "" {
			if b, err := os.ReadFile(path); err == nil {
				adminToken = strings.TrimSpace(string(b))
			}
		}
	}

	urlStr := fmt.Sprintf("http://%s:%d/api/v1/devices", localControlHost(), targetPort)

	var devices []auth.PairedDevice
	mode := i18n.T("离线模式 (直接读取本地凭据)", "Offline mode (direct read from local credentials)")

	client := &http.Client{
		Timeout:   2 * time.Second,
		Transport: localtls.NewLoopbackTransport(), // SEC-AUDIT M-2: gate InsecureSkipVerify to loopback only
	}
	req, _ := http.NewRequest(http.MethodGet, urlStr, nil)
	if adminToken != "" {
		req.Header.Set("Authorization", "Bearer "+adminToken)
	}

	if resp, err := client.Do(req); err == nil {
		if resp.StatusCode == http.StatusOK {
			mode = i18n.T("在线模式 (网关实时探测)", "Online mode (connected to running gateway)")
			_ = json.NewDecoder(resp.Body).Decode(&devices)
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}
	if !strings.Contains(mode, i18n.T("在线", "Online")) {
		store, err := auth.NewAuthStore("")
		if err == nil {
			defer store.Close()
			devices = store.ListDevices()
		}
	}

	printDeviceTable(devices, mode)
}

func printDeviceTable(devices []auth.PairedDevice, mode string) {
	fmt.Println("========================================================================================================")
	if len(devices) == 0 {
		fmt.Print(i18n.Sprintf("ℹ️  当前暂无已配对设备 (%s)\n", "ℹ️  No paired devices found (%s)\n", mode))
		fmt.Println(i18n.T("💡 提示: 执行 mgy pair 可生成配对二维码与扫码链接。", "💡 Tip: Run 'mgy pair' to generate a pairing QR code and link."))
		fmt.Println("========================================================================================================")
		return
	}

	fmt.Print(i18n.Sprintf("📱 Multigravity 已配对设备列表 (共 %d 台 | %s)\n", "📱 Multigravity Paired Devices (%d total | %s)\n", len(devices), mode))
	fmt.Println("========================================================================================================")

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, i18n.T("设备 ID\t设备名称\t平台\t首次配对时间\t最后活跃时间\t最后 IP",
		"DEVICE ID\tDEVICE NAME\tPLATFORM\tFIRST PAIRED\tLAST ACTIVE\tLAST IP"))
	fmt.Fprintln(w, "-------\t-----------\t--------\t------------\t------------\t-------")
	for _, dev := range devices {
		created := "-"
		if !dev.CreatedAt.IsZero() {
			created = dev.CreatedAt.Format("2006-01-02 15:04:05")
		}
		lastSeen := "-"
		if !dev.LastSeenAt.IsZero() {
			lastSeen = dev.LastSeenAt.Format("2006-01-02 15:04:05")
		}
		lastIP := dev.LastSeenIP
		if lastIP == "" {
			lastIP = "-"
		}
		name := dev.DeviceName
		if name == "" {
			name = i18n.T("未知设备", "Unknown Device")
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", dev.DeviceID, name, dev.Platform, created, lastSeen, lastIP)
	}
	w.Flush()
	fmt.Println("========================================================================================================")
	fmt.Println(i18n.T("💡 提示: 执行 mgy clear all 可清空所有设备授权；执行 mgy pair 可生成新配对二维码。",
		"💡 Tip: Run 'mgy clear all' to revoke all device credentials; run 'mgy pair' to generate a new QR code."))
}

func runClearCmd(args []string) {
	target := "all"
	if len(args) > 0 && args[0] != "" {
		if args[0] == "all" && len(args) > 1 {
			target = args[1]
		} else {
			target = args[0]
		}
	}

	targetPort := defaultPort()
	adminToken := auth.GetAdminToken()
	if adminToken == "" {
		if path, _, err := auth.EnsureAdminToken(false); err == nil && path != "" {
			if b, err := os.ReadFile(path); err == nil {
				adminToken = strings.TrimSpace(string(b))
			}
		}
	}

	client := &http.Client{
		Timeout:   3 * time.Second,
		Transport: localtls.NewLoopbackTransport(), // SEC-AUDIT M-2: gate InsecureSkipVerify to loopback only
	}

	urlStr := fmt.Sprintf("http://%s:%d/api/v1/devices/%s", localControlHost(), targetPort, target)
	req, _ := http.NewRequest(http.MethodDelete, urlStr, nil)
	if adminToken != "" {
		req.Header.Set("Authorization", "Bearer "+adminToken)
	}

	if resp, err := client.Do(req); err == nil {
		status := resp.StatusCode
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		if status == http.StatusOK || status == http.StatusNoContent {
			if target == "all" {
				fmt.Println(i18n.T("✅ [在线网关] 已成功清除所有已配对设备授权。", "✅ [Online Gateway] Successfully revoked all paired device authorizations."))
			} else {
				fmt.Print(i18n.Sprintf("✅ [在线网关] 已成功清除设备 [%s] 的授权。\n", "✅ [Online Gateway] Successfully revoked authorization for device [%s].\n", target))
			}
			return
		}
	}

	// Offline fallback
	store, err := auth.NewAuthStore("")
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.Sprintf("❌ 无法打开设备凭据存储: %v\n", "❌ Failed to open device credentials store: %v\n", err))
		os.Exit(1)
	}
	defer store.Close()
	if target == "all" {
		count := len(store.ListDevices())
		store.ClearAll()
		fmt.Print(i18n.Sprintf("✅ [离线模式] 已清除全部 %d 台已配对设备授权。\n", "✅ [Offline Mode] Revoked authorizations for all %d paired device(s).\n", count))
	} else {
		if err := store.RemoveDevice(target); err == nil {
			fmt.Print(i18n.Sprintf("✅ [离线模式] 已成功清除设备 [%s] 的授权。\n", "✅ [Offline Mode] Successfully revoked authorization for device [%s].\n", target))
		} else {
			fmt.Print(i18n.Sprintf("⚠️  [离线模式] 清除设备失败: %v\n", "⚠️  [Offline Mode] Failed to revoke device: %v\n", err))
		}
	}
}

// buildRouter constructs and wraps the HTTP routing mux with middleware.
func buildRouter(
	authStore *auth.AuthStore,
	authHandler *auth.AuthHandler,
	p *proxy.Proxy,
	insp inspector.UpstreamDiscoverer,
	startTime time.Time,
	webHandler http.Handler,
	authPolicy auth.AuthPolicy,
) http.Handler {
	return buildRouterWithWSAddr(authStore, authHandler, p, insp, startTime, webHandler, authPolicy, nil)
}

func buildRouterWithWSAddr(
	authStore *auth.AuthStore,
	authHandler *auth.AuthHandler,
	p *proxy.Proxy,
	insp inspector.UpstreamDiscoverer,
	startTime time.Time,
	webHandler http.Handler,
	authPolicy auth.AuthPolicy,
	localWSAddr func() string,
) http.Handler {
	return buildRouterWithHub(authStore, authHandler, p, insp, startTime, webHandler, authPolicy, localWSAddr, nil)
}

type routerOptions struct {
	LocalWSAddr     func() string
	HubMgr          *hub.Hub
	NodeAgent       *hub.NodeAgent
	RelayDisableWeb bool
	StrictReplay    bool
	QuotaAlerter    *cockpit.QuotaAlerterHandle
}

// fetchLiveQuota reads the active account and its quota buckets directly from the local
// Antigravity language server. Shared by both the quota panel APIs and the background alerter.
func fetchLiveQuota(p *proxy.Proxy, logWarn bool) (*cockpit.AccountQuota, string, bool) {
	if p == nil {
		return nil, "", false
	}
	port, token := p.ActiveUpstream()
	if port == 0 {
		return nil, "", false
	}
	acc, err := cockpit.FetchLiveQuota(cockpit.LiveQuotaClient(), fmt.Sprintf("https://127.0.0.1:%d", port), token)
	if err != nil {
		if logWarn {
			slog.Warn("[Cockpit] live quota unavailable", "err", err)
		}
		return nil, "", true
	}
	return acc, acc.Email, true
}

// fetchQuotaPanelSnapshot builds the single-source-of-truth quota response used by
// /api/v1/cockpit/quotas, the quota guardian, and the threshold auto-switch engine.
func fetchQuotaPanelSnapshot(p *proxy.Proxy, logWarn bool) (*cockpit.CockpitQuotaResponse, string, bool, error) {
	live, liveEmail, upstreamProbed := fetchLiveQuota(p, logWarn)
	if liveEmail == "" && !upstreamProbed && p != nil {
		liveEmail, _, _ = p.GetActiveUserStatus()
	}
	resp, err := cockpit.BuildQuotaResponse(live, liveEmail)
	return resp, liveEmail, live != nil, err
}

func resolveCustomRelayResult(cfg config.CustomRelayConfig) (*tunnel.CFTunnelResult, error) {
	if !cfg.Enabled() {
		return nil, fmt.Errorf("both MGY_CUSTOM_RELAY_ENDPOINT and MGY_CUSTOM_RELAY_TOKEN are required")
	}
	publicURL := strings.TrimRight(strings.TrimSpace(cfg.PublicURL), "/")
	subdomain := ""
	if publicURL != "" {
		parsed, err := url.Parse(publicURL)
		if err != nil || parsed.Hostname() == "" {
			return nil, fmt.Errorf("invalid MGY_CUSTOM_RELAY_PUBLIC_URL %q", cfg.PublicURL)
		}
		subdomain = strings.ToLower(strings.TrimSpace(parsed.Hostname()))
		publicURL = strings.TrimRight(parsed.String(), "/")
	} else {
		claims, err := relay.PeekTokenClaims(cfg.Token)
		if err != nil {
			return nil, fmt.Errorf("could not parse MGY_CUSTOM_RELAY_TOKEN (%w); set MGY_CUSTOM_RELAY_PUBLIC_URL explicitly", err)
		}
		subdomain = strings.ToLower(strings.TrimSpace(claims.Domain))
		if subdomain == "" {
			return nil, fmt.Errorf("token missing domain claim; set MGY_CUSTOM_RELAY_PUBLIC_URL explicitly")
		}
		publicURL = "https://" + subdomain
	}
	return &tunnel.CFTunnelResult{
		Success:       true,
		Mode:          tunnel.ModeRelayV1,
		RelayEndpoint: cfg.Endpoint,
		Subdomain:     subdomain,
		URL:           publicURL,
		Token:         cfg.Token,
		Region:        "custom",
	}, nil
}

func isTailscaleCGNATAddr(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil {
		return false
	}
	ip4 := ip.To4()
	if ip4 == nil {
		return false
	}
	// RFC 6598 CGNAT 100.64.0.0/10 (used by Tailscale)
	return ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127
}

func wrapForceE2EEHandler(router http.Handler, disableWeb bool) http.Handler {
	guarded := e2ee.RelayGuardMiddlewareWithOptions(router, e2ee.RelayGuardOptions{DisableWeb: disableWeb})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requiresE2EE := auth.IsProxiedRequest(r) ||
			(!auth.IsLoopbackAddr(r.RemoteAddr) && !auth.IsPrivateLANAddr(r.RemoteAddr) && !isTailscaleCGNATAddr(r.RemoteAddr))
		if requiresE2EE {
			r = r.WithContext(e2ee.WithRelayTransport(r.Context()))
			guarded.ServeHTTP(w, r)
			return
		}
		router.ServeHTTP(w, r)
	})
}

func buildRouterWithHub(
	authStore *auth.AuthStore,
	authHandler *auth.AuthHandler,
	p *proxy.Proxy,
	insp inspector.UpstreamDiscoverer,
	startTime time.Time,
	webHandler http.Handler,
	authPolicy auth.AuthPolicy,
	localWSAddr func() string,
	hubMgr *hub.Hub,
) http.Handler {
	return buildRouterWithOptions(authStore, authHandler, p, insp, startTime, webHandler, authPolicy, routerOptions{
		LocalWSAddr:     localWSAddr,
		HubMgr:          hubMgr,
		RelayDisableWeb: config.GetRelayDisableWeb(),
		StrictReplay:    config.GetStrictE2EEReplay(),
	})
}

func buildRouterWithOptions(
	authStore *auth.AuthStore,
	authHandler *auth.AuthHandler,
	p *proxy.Proxy,
	insp inspector.UpstreamDiscoverer,
	startTime time.Time,
	webHandler http.Handler,
	authPolicy auth.AuthPolicy,
	opts routerOptions,
) http.Handler {
	localWSAddr := opts.LocalWSAddr
	hubMgr := opts.HubMgr
	relayDisableWeb := opts.RelayDisableWeb
	quotaAlerter := opts.QuotaAlerter

	rootMux := http.NewServeMux()

	// E2EE transport handler (zero-knowledge relay envelope termination)
	e2eeHandler := &e2ee.Handler{
		Identity: authHandler.E2EEIdentity(),
		LookupKey: func(deviceID string) ([]byte, bool) {
			return authStore.GetDeviceE2EEKey(deviceID)
		},
		ValidateToken: func(rawToken string) (string, bool) {
			dev, ok := authStore.ValidateToken(rawToken)
			if !ok || dev == nil {
				return "", false
			}
			return dev.DeviceID, true
		},
		LocalWSAddr:    localWSAddr,
		PairDispatcher: authHandler.PairFromEncryptedPayload,
		StrictReplay:   opts.StrictReplay,
	}

	// Auth & E2EE endpoints
	rootMux.HandleFunc("/api/v1/auth/pair", authHandler.HandlePair)
	rootMux.HandleFunc("/api/v1/auth/unpair", authHandler.HandleUnpair)
	rootMux.HandleFunc("/api/v1/auth/logout", authHandler.HandleLogout)
	rootMux.HandleFunc("/api/v1/auth/session", authHandler.HandleNewPairingSession)
	rootMux.HandleFunc("/api/v1/auth/endpoints", authHandler.HandleEndpoints)
	rootMux.HandleFunc("POST /api/v1/auth/e2ee/upgrade", authHandler.HandleE2EEUpgrade)
	rootMux.HandleFunc("POST /api/v1/auth/ws-ticket", authHandler.HandleWSTicket)
	rootMux.HandleFunc("/api/v1/e2ee/rpc", e2eeHandler.HandleRPC)
	rootMux.HandleFunc("/api/v1/e2ee/pair", e2eeHandler.HandleEncryptedPair)
	rootMux.HandleFunc("/api/v1/e2ee/ws", e2eeHandler.HandleWS)
	rootMux.HandleFunc("/api/v1/devices/", authHandler.HandleDevices)
	rootMux.HandleFunc("/api/v1/devices", authHandler.HandleDevices)

	// Mobile push token registration endpoint (supports iOS APNs Alert/LiveActivity & Android FCM)
	setJSONDeadline := func(w http.ResponseWriter) {
		_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(30 * time.Second))
	}

	rootMux.HandleFunc("POST /api/v1/device/push-token", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		var req struct {
			Platform              string `json:"platform"`
			TokenType             string `json:"token_type"` // "alert" | "live_activity_start" | "live_activity_update" | "preferences"
			Token                 string `json:"token"`
			FCMToken              string `json:"fcm_token"`
			DeviceToken           string `json:"device_token"`
			APNSEnv               string `json:"apns_env"` // "production" | "sandbox"
			CascadeID             string `json:"cascade_id"`
			DeviceID              string `json:"device_id"`
			NotificationsEnabled  *bool  `json:"notifications_enabled"`
			LiveActivitiesEnabled *bool  `json:"live_activities_enabled"`
			SoundComplete         string `json:"sound_complete"`
			SoundAction           string `json:"sound_action"`
			Lang                  string `json:"lang"`
			ShowGatewayLabel      *bool  `json:"show_gateway_label"`
			GatewayLabel          string `json:"gateway_label"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
			return
		}

		authedDev, _ := auth.DeviceFromContext(r.Context())
		if authedDev != nil && strings.HasPrefix(authedDev.DeviceID, "lan-") {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden: pairing required to register push tokens"})
			return
		}

		platform := strings.ToLower(strings.TrimSpace(req.Platform))
		tokenType := strings.ToLower(strings.TrimSpace(req.TokenType))
		pushToken := strings.TrimSpace(req.Token)
		if pushToken == "" {
			pushToken = strings.TrimSpace(req.FCMToken)
		}
		if pushToken == "" {
			pushToken = strings.TrimSpace(req.DeviceToken)
		}

		requestedID := strings.TrimSpace(req.DeviceID)
		deviceID := requestedID
		if authedDev != nil && authedDev.DeviceID != "" {
			if authedDev.DeviceID != "admin-local" {
				// LOW-01: Non-admin paired devices may only register/modify their own device_id.
				if requestedID != "" && requestedID != authedDev.DeviceID {
					writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden: cannot modify another device's push token"})
					return
				}
				deviceID = authedDev.DeviceID
			} else if deviceID == "" {
				deviceID = authedDev.DeviceID
			}
		}

		// iOS APNs native push & Live Activity registration path
		if platform == "ios" || (platform != "android" && (tokenType == "alert" || tokenType == "live_activity_start" || tokenType == "live_activity_update" || tokenType == "preferences")) {
			if deviceID == "" {
				deviceID = "ios-default"
			}

			sink, _ := p.NotificationSink().(*notifier.Notifier)
			if sink == nil || sink.APNsClient() == nil {
				writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "apns relay is disabled on gateway"})
				return
			}
			store := sink.APNsClient().Store()
			if tokenType == "" {
				tokenType = "alert"
			}

			var err error
			switch tokenType {
			case "alert":
				err = store.UpsertAlertToken(deviceID, "ios", pushToken, req.APNSEnv, req.NotificationsEnabled, req.LiveActivitiesEnabled)
				if err == nil && (req.SoundComplete != "" || req.SoundAction != "") {
					err = store.UpdateSoundPreferences(deviceID, req.SoundComplete, req.SoundAction)
				}
			case "live_activity_start":
				err = store.UpsertLiveActivityStartToken(deviceID, "ios", pushToken, req.APNSEnv, req.LiveActivitiesEnabled)
			case "live_activity_update":
				err = store.UpsertLiveActivityToken(deviceID, "ios", req.CascadeID, pushToken, req.APNSEnv)
			case "preferences":
				err = store.UpdatePreferences(deviceID, req.NotificationsEnabled, req.LiveActivitiesEnabled)
				if err == nil && (req.SoundComplete != "" || req.SoundAction != "") {
					err = store.UpdateSoundPreferences(deviceID, req.SoundComplete, req.SoundAction)
				}
			default:
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported token_type"})
				return
			}
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			if strings.TrimSpace(req.Lang) != "" {
				_ = store.UpdateLanguage(deviceID, req.Lang)
			}
			if req.ShowGatewayLabel != nil || strings.TrimSpace(req.GatewayLabel) != "" {
				_ = store.UpdateGatewayLabel(deviceID, req.ShowGatewayLabel, req.GatewayLabel)
			}

			slog.Info(fmt.Sprintf("[PushToken] 📱 Registered iOS %s token (%s)", tokenType, config.RedactFCMKey(pushToken)),
				"device_id", deviceID, "env", req.APNSEnv)
			writeJSON(w, http.StatusOK, map[string]any{
				"status":     "ok",
				"platform":   "ios",
				"token_type": tokenType,
				"device_id":  deviceID,
			})
			return
		}

		// Multi-device Android FCM registration & preferences path
		if tokenType != "preferences" && pushToken == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "token is required"})
			return
		}
		if deviceID == "" {
			deviceID = "android-default"
		}

		sink, ok := p.NotificationSink().(*notifier.Notifier)
		if !ok || sink == nil {
			cfg := config.GetNotificationConfig()
			cfg.FCMDeviceToken = pushToken
			cfg.FCMEnabled = true
			cfg.Enabled = true
			newNotif := notifier.NewNotifier(cfg)
			gwID, gwName := p.GatewayIdentity()
			newNotif.SetGatewayIdentity(gwID, gwName)
			p.SetNotificationSink(newNotif)
			sink = newNotif
		}
		if err := sink.UpsertFCMDevice(deviceID, pushToken, req.Lang, req.NotificationsEnabled, req.ShowGatewayLabel, req.GatewayLabel); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		slog.Info(fmt.Sprintf("[PushToken] 📱 Registered %s push token: %s", req.Platform, config.RedactFCMKey(pushToken)), "device_id", deviceID)
		writeJSON(w, http.StatusOK, map[string]string{
			"status":    "ok",
			"platform":  req.Platform,
			"device_id": deviceID,
			"message":   "push token registered successfully",
		})
	})

	// Smart notification alert preferences (task completion, stall, cache miss, quota alerts)
	rootMux.HandleFunc("GET /api/v1/push/preferences", func(w http.ResponseWriter, r *http.Request) {
		if sink, ok := p.NotificationSink().(*notifier.Notifier); ok && sink != nil {
			writeJSON(w, http.StatusOK, sink.AlertPreferences())
			return
		}
		writeJSON(w, http.StatusOK, notifier.DefaultAlertPreferences())
	})

	rootMux.HandleFunc("POST /api/v1/push/preferences", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		authedDev, _ := auth.DeviceFromContext(r.Context())
		if authedDev != nil && strings.HasPrefix(authedDev.DeviceID, "lan-") {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden: pairing required to modify notification preferences"})
			return
		}
		var patch notifier.AlertPreferencesPatch
		if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
			return
		}
		sink, ok := p.NotificationSink().(*notifier.Notifier)
		if !ok || sink == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "notifier unavailable"})
			return
		}
		updated, err := sink.UpdateAlertPreferences(patch)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		slog.Info("[PushPrefs] Updated notification alert preferences",
			"task_completion", updated.TaskCompletion,
			"task_stall", updated.TaskStall,
			"cache_miss", updated.CacheMiss,
			"cache_miss_mode", updated.CacheMissMode,
			"quota_low", updated.QuotaLow,
			"quota_bonus_reset", updated.QuotaBonusReset,
			"quota_anomaly", updated.QuotaAnomaly,
		)
		writeJSON(w, http.StatusOK, updated)
	})

	// Read-only background shadow audit summary for prompt cache miss monitoring
	rootMux.HandleFunc("GET /api/v1/audit/cache-miss", func(w http.ResponseWriter, r *http.Request) {
		if sink, ok := p.NotificationSink().(*notifier.Notifier); ok && sink != nil {
			if aud := sink.CacheMissAuditor(); aud != nil {
				writeJSON(w, http.StatusOK, aud.Summary())
				return
			}
		}
		writeJSON(w, http.StatusOK, notifier.CacheMissAuditSummary{Mode: notifier.CacheMissAlertMode()})
	})

	// Mobile push token removal endpoint (called when unpairing or disabling notifications/Live Activities)
	rootMux.HandleFunc("DELETE /api/v1/device/push-token", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		authedDev, _ := auth.DeviceFromContext(r.Context())
		if authedDev != nil && strings.HasPrefix(authedDev.DeviceID, "lan-") {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden: pairing required to remove push tokens"})
			return
		}
		requestedID := strings.TrimSpace(r.URL.Query().Get("device_id"))
		deviceID := requestedID
		if authedDev != nil && authedDev.DeviceID != "" {
			if authedDev.DeviceID != "admin-local" {
				if requestedID != "" && requestedID != authedDev.DeviceID {
					writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden: cannot remove another device's push token"})
					return
				}
				deviceID = authedDev.DeviceID
			} else if deviceID == "" {
				deviceID = authedDev.DeviceID
			}
		}
		if deviceID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "device_id is required"})
			return
		}
		tokenType := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("token_type")))
		cascadeID := strings.TrimSpace(r.URL.Query().Get("cascade_id"))

		if sink, ok := p.NotificationSink().(*notifier.Notifier); ok && sink != nil {
			if store := sink.PushStore(); store != nil {
				switch tokenType {
				case "live_activity_update":
					if cascadeID != "" {
						store.RemoveLiveActivityToken(deviceID, cascadeID)
					}
				case "alert":
					store.ClearAlertToken(deviceID, "")
				case "fcm":
					store.ClearFCMToken(deviceID, "")
				case "live_activity_start":
					store.ClearLiveActivityStartToken(deviceID, "")
				default:
					store.RemoveDevice(deviceID)
				}
			}
		}

		writeJSON(w, http.StatusOK, map[string]string{
			"status":    "ok",
			"device_id": deviceID,
		})
	})

	// Cockpit endpoints (using the same live quota snapshot helpers as the quota guardian)
	rootMux.Handle("GET /api/v1/cockpit/quotas", web.GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		quotas, liveEmail, hasLive, err := fetchQuotaPanelSnapshot(p, true)
		if err != nil {
			slog.Warn("[Cockpit] GetQuotas failed", "err", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load quotas"})
			return
		}
		writeJSON(w, http.StatusOK, quotas)
		if hasLive && quotaAlerter != nil {
			go quotaAlerter.ObserveSnapshot(quotas, liveEmail)
		}
	})))
	rootMux.Handle("GET /api/v1/cockpit/tokens/history", web.GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		force := r.URL.Query().Get("force") == "true"
		history, err := cockpit.GetTokenHistory(force)
		if err != nil {
			slog.Warn("[Cockpit] GetTokenHistory failed", "err", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load token history"})
			return
		}
		writeJSON(w, http.StatusOK, history)
	})))
	rootMux.Handle("POST /api/v1/cockpit/refresh", web.GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		mode := cockpit.ParseRefreshMode(r.URL.Query().Get("mode"))
		live, liveEmail, upstreamProbed := fetchLiveQuota(p, true)
		if liveEmail == "" && !upstreamProbed {
			liveEmail, _, _ = p.GetActiveUserStatus()
		}

		var outcome cockpit.RefreshOutcome
		if cockpit.IsCockpitInstalled() {
			slog.Info("[Cockpit] Triggering backup quota refresh...", "mode", mode)
			_, outcome = cockpit.RefreshBackupQuotas(mode, liveEmail)
			if outcome.Err != nil {
				slog.Warn("[Cockpit] Backup quota refresh warning", "mode", mode, "status", outcome.Status, "err", outcome.Err)
			}
		} else {
			outcome.Status = cockpit.RefreshStatusNoBackups
		}

		quotas, err := cockpit.BuildQuotaResponse(live, liveEmail)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load quotas"})
			return
		}
		quotas.RefreshStatus = outcome.Status
		quotas.CooldownRemainingSec = outcome.CooldownRemainingSec
		slog.Info("[Cockpit] Quota refresh handled", "mode", mode, "status", outcome.Status, "cooldown_remaining_sec", outcome.CooldownRemainingSec)
		writeJSON(w, http.StatusOK, quotas)
		if live != nil && quotaAlerter != nil {
			go quotaAlerter.ObserveSnapshot(quotas, liveEmail)
		}
	})))
	rootMux.HandleFunc("POST /api/v1/cockpit/switch", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		var req struct {
			AccountID string `json:"account_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.AccountID) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "account_id is required"})
			return
		}
		targetID := strings.TrimSpace(req.AccountID)
		if !cockpit.IsSafeAccountIdentifier(targetID) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid account_id"})
			return
		}
		if !cockpit.IsCockpitInstalled() {
			writeJSON(w, http.StatusConflict, map[string]string{"error": cockpit.CockpitInstallHint, "code": "COCKPIT_REQUIRED"})
			return
		}
		slog.Info(fmt.Sprintf("[Cockpit] Switching account to: %s (quit Antigravity first, then Cockpit inject+relaunch)", targetID))
		if err := cockpit.SwitchAccount(targetID); err != nil {
			slog.Warn("[Cockpit] SwitchAccount failed", "err", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to switch account"})
			return
		}
		if insp != nil {
			if br, ok := insp.(inspector.BackoffResetter); ok {
				br.ResetBackoff()
			}
			if fs, ok := insp.(inspector.ForceScanner); ok {
				fs.ForceScan()
			} else {
				insp.Scan()
			}
		}
		p.RefreshLiveModelsAfterSwitch(r.Context())
		slog.Info(fmt.Sprintf("[Cockpit] Account switched successfully to: %s", targetID))
		writeJSON(w, http.StatusOK, map[string]any{
			"status":     "ok",
			"message":    "account switched successfully",
			"account_id": targetID,
		})
	})
	rootMux.HandleFunc("GET /api/v1/cockpit/auto-switch", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		writeJSON(w, http.StatusOK, cockpit.GetAutoSwitchResponse())
	})
	rootMux.HandleFunc("POST /api/v1/cockpit/auto-switch", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		var patch cockpit.AutoSwitchConfigPatch
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&patch); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
			return
		}
		resp, err := cockpit.UpdateAutoSwitchConfig(patch)
		if err != nil {
			slog.Warn("[AutoSwitch] failed to update config", "err", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save auto-switch config"})
			return
		}
		writeJSON(w, http.StatusOK, resp)
	})

	// File / Artifact reading endpoint
	// Text previews (logs, source, JSON) compress well; images/PDF/video are skipped by GzipHandler.
	rootMux.Handle("GET /api/v1/files/content", web.GzipHandler(http.HandlerFunc(p.HandleFileContent)))
	rootMux.Handle("GET /api/v1/files/raw", web.GzipHandler(http.HandlerFunc(p.HandleFileRaw)))
	rootMux.Handle("GET /api/v1/files/wechat-chat", web.GzipHandler(http.HandlerFunc(p.HandleWeChatChatArchive)))
	rootMux.Handle("GET /api/v1/files/zip-entry", web.GzipHandler(http.HandlerFunc(p.HandleZipEntry)))
	// Chat file attachments (documents, archives, source files) uploaded from mobile clients
	rootMux.HandleFunc("POST /api/v1/attachments", p.HandleAttachmentUpload)

	// Proxy routes: APIs, WebSocket, Artifacts, Gateway status
	rootMux.Handle("/api/", web.GzipHandler(p))
	rootMux.Handle("GET /gateway/cascade/steps", web.GzipHandler(http.HandlerFunc(p.HandleCascadeSteps)))
	// Standalone fallback for /gateway/hub/status (Hub mode intercepts this in hubMgr.WrapHandler before rootMux).
	rootMux.HandleFunc("GET /gateway/hub/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled": false,
			"mode":    "standalone",
			"nodes":   []any{},
		})
	})
	rootMux.Handle("/gateway/", web.GzipHandler(p))
	rootMux.Handle("/static/artifacts/", web.GzipHandler(p))
	rootMux.Handle("/connect-websocket", p)       // WebSocket: must NOT wrap with GzipHandler
	rootMux.Handle("/voice/ws", p)                // Voice WebSocket: binary Protobuf PCM stream, must NOT wrap with GzipHandler
	rootMux.Handle("/voice/", web.GzipHandler(p)) // Voice REST routes (/voice/chats, /voice/health, etc.)
	rootMux.Handle("/exa.language_server_pb.", web.GzipHandler(p))
	rootMux.Handle("/exa.language_server_pb.LanguageServerService/", web.GzipHandler(p))

	// Version, health and readiness probes
	rootMux.HandleFunc("GET /api/v1/version", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{
			"version":  Version,
			"app_name": "Multigravity",
			"os":       runtime.GOOS,
		})
	})
	rootMux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		pk := authHandler.E2EEPubKey()
		if e2ee.IsRelayTransport(r.Context()) && relayDisableWeb {
			if pk != "" {
				w.Header().Set(e2ee.HeaderE2EECaps, e2ee.SupportedCaps)
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"status":        "ok",
				"e2ee":          pk != "",
				"e2ee_required": true,
				"e2ee_caps":     e2ee.SupportedCapsList(),
			})
			return
		}
		resp := map[string]any{
			"status":   "ok",
			"version":  Version,
			"os":       runtime.GOOS,
			"platform": runtime.GOOS,
		}
		if pk != "" {
			w.Header().Set(e2ee.HeaderE2EECaps, e2ee.SupportedCaps)
			resp["e2ee"] = true
			resp["e2ee_pub"] = pk
			resp["e2ee_caps"] = e2ee.SupportedCapsList()
		}
		if e2ee.IsRelayTransport(r.Context()) {
			resp["e2ee_required"] = true
		}
		writeJSON(w, http.StatusOK, resp)
	})
	rootMux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		cur := insp.Current()
		isReady := cur != nil && cur.IsHealthy && cur.Port > 0
		status := "ready"
		httpCode := http.StatusOK
		if !isReady {
			status = "not_ready"
			httpCode = http.StatusServiceUnavailable
		}
		writeJSON(w, httpCode, map[string]any{
			"status":         status,
			"version":        Version,
			"os":             runtime.GOOS,
			"platform":       runtime.GOOS,
			"uptime_seconds": int(time.Since(startTime).Seconds()),
		})
	})

	// Desktop static assets (direct endpoints)
	rootMux.HandleFunc("GET /main.js", p.HandleDesktopStatic)
	rootMux.HandleFunc("GET /jetbox.css", p.HandleDesktopStatic)
	rootMux.HandleFunc("GET /compiled_tailwind.css", p.HandleDesktopStatic)
	rootMux.HandleFunc("GET /prism_bundle.js", p.HandleDesktopStatic)
	rootMux.HandleFunc("GET /diff_worker.js", p.HandleDesktopStatic)
	rootMux.HandleFunc("GET /audio_processor.js", p.HandleDesktopStatic)
	rootMux.HandleFunc("GET /icon.png", p.HandleDesktopStatic)
	rootMux.Handle("/symbols-icons/", http.HandlerFunc(p.HandleDesktopStatic))

	// Dedicated direct endpoints for Desktop and PWA
	desktopIndexGzipHandler := web.GzipHandler(http.HandlerFunc(p.HandleDesktopIndex))
	rootMux.HandleFunc("GET /desktop", func(w http.ResponseWriter, r *http.Request) {
		if e2ee.IsRelayTransport(r.Context()) && !e2ee.IsE2EEDecrypted(r.Context()) {
			serveDesktopRelayShellPage(w, r)
			return
		}
		if !authHandler.RequestAuthorized(r) {
			if e2ee.IsE2EEDecrypted(r.Context()) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			serveDesktopPairingPage(w, r)
			return
		}
		desktopIndexGzipHandler.ServeHTTP(w, r)
	})
	rootMux.HandleFunc("GET /pwa", webHandler.ServeHTTP)

	// Proactively redirect /onboarding to root to prevent web clients getting trapped
	rootMux.HandleFunc("GET /onboarding", func(w http.ResponseWriter, r *http.Request) {
		redirectURL := sanitizeLocalRedirect(r.URL.Query().Get("redirect"))
		http.Redirect(w, r, redirectURL, http.StatusTemporaryRedirect)
	})

	// Adaptive Web frontend:
	// - PC / Computers (Mac, Windows, Linux) -> Desktop Workbench
	// - iPhone or Tablet (iPad, Android, Mobile) -> Mobile PWA
	// - Explicit ?view=desktop or ?view=pwa / cookie override
	adaptiveWebHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path

		// ConnectRPC direct proto calls
		if strings.HasPrefix(path, "/exa.language_server_pb.") {
			web.GzipHandler(p).ServeHTTP(w, r)
			return
		}

		// Embedded web files for mobile PWA
		if path == "/style.css" || strings.HasPrefix(path, "/js/") || path == "/mermaid.min.js" ||
			path == "/manifest.json" || path == "/manifest-en.json" || path == "/manifest-ja.json" || path == "/manifest-zh-hant.json" || path == "/sw.js" || path == "/favicon.ico" || strings.HasPrefix(path, "/icons/") {
			webHandler.ServeHTTP(w, r)
			return
		}

		// Desktop static asset fallback
		if proxy.IsDesktopStaticPath(path) {
			web.GzipHandler(http.HandlerFunc(p.HandleDesktopStatic)).ServeHTTP(w, r)
			return
		}

		// Determine view mode (desktop vs pwa)
		viewMode := determineViewMode(r)
		qv := r.URL.Query().Get("view")
		if qv == "" {
			qv = r.URL.Query().Get("mode")
		}

		// Explicit ?view query parameter overrides viewMode and sets cookie
		if qv != "" {
			http.SetCookie(w, &http.Cookie{
				Name:     "agy_view_mode",
				Value:    viewMode,
				Path:     "/",
				MaxAge:   86400 * 365,
				SameSite: http.SameSiteLaxMode,
			})
		}

		if viewMode == "desktop" {
			if e2ee.IsRelayTransport(r.Context()) && !e2ee.IsE2EEDecrypted(r.Context()) {
				serveDesktopRelayShellPage(w, r)
				return
			}
			if !authHandler.RequestAuthorized(r) {
				if e2ee.IsE2EEDecrypted(r.Context()) {
					http.Error(w, "unauthorized", http.StatusUnauthorized)
					return
				}
				serveDesktopPairingPage(w, r)
				return
			}
			desktopIndexGzipHandler.ServeHTTP(w, r)
			return
		}

		// Mobile / tablet view
		webHandler.ServeHTTP(w, r)
	})

	rootMux.Handle("/", adaptiveWebHandler)

	// Inject managed cloud tunnel domain in response headers for authenticated client auto-discovery and healing
	var innerHandler http.Handler = rootMux
	if hubMgr != nil {
		innerHandler = hubMgr.WrapHandler(rootMux)
	} else if opts.NodeAgent != nil {
		innerHandler = opts.NodeAgent.WrapHandler(rootMux)
	}
	endpointHeadersMiddleware := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cloudURL := authHandler.CloudURLForRequest(r); cloudURL != "" && authHandler.RequestAuthorized(r) {
			w.Header().Set("X-Antigravity-Cloud-URL", cloudURL)
		}
		innerHandler.ServeHTTP(w, r)
	})

	// Wrap with security headers, authentication policy, and route/transport-aware body ceiling:
	// - Direct (non-relay) authenticated POST /api/v1/attachments: up to 200 MB (streamed to disk)
	// - Outer POST /api/v1/e2ee/rpc: 64 MiB + 64 KiB envelope headroom
	// - All other routes (and relay inner requests): 64 MiB default safety ceiling
	routeBodyLimit := func(r *http.Request) int64 {
		if r.Method == http.MethodPost {
			switch r.URL.Path {
			case "/api/v1/attachments":
				if !e2ee.IsRelayTransport(r.Context()) && !e2ee.IsE2EEDecrypted(r.Context()) {
					return proxy.DirectAttachmentRouteMaxBytes()
				}
				return e2ee.MaxRelayPayloadBytes
			case "/api/v1/e2ee/rpc":
				return e2ee.MaxEncryptedRPCBytes
			}
		}
		return 64 * 1024 * 1024
	}
	bodyLimitedHandler := auth.MaxBytesMiddlewareFunc(routeBodyLimit, endpointHeadersMiddleware)
	finalRouter := auth.SecurityHeadersMiddleware(auth.AuthMiddlewareWithPolicy(authStore, bodyLimitedHandler, authPolicy))
	e2eeHandler.InnerHandler = finalRouter
	return finalRouter
}

// sanitizeLocalRedirect restricts ?redirect= targets to safe local paths (SEC-06),
// preventing open redirects to external hosts or protocol-relative URLs.
func sanitizeLocalRedirect(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" || !strings.HasPrefix(u, "/") || strings.HasPrefix(u, "//") || strings.ContainsAny(u, "\\\r\n\t") {
		return "/"
	}
	if u == "/onboarding" || strings.HasPrefix(u, "/onboarding?") || strings.HasPrefix(u, "/onboarding/") {
		return "/"
	}
	return u
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		slog.Warn("[HTTP] Failed to encode JSON response", "err", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(status)
	w.Write(data)
}

// determineViewMode detects whether the client should receive the desktop workbench or mobile PWA.
// - Computers/PC (Mac, Windows, Linux) -> "desktop"
// - iPhone or Tablets (iPad, Android, Mobile, Tablet) -> "pwa"
// - Explicit ?view=desktop or ?view=pwa (or cookie) overrides default.
func determineViewMode(r *http.Request) string {
	// 1. Explicit query parameter (?view=desktop / ?view=pwa / ?view=mobile)
	qView := strings.ToLower(r.URL.Query().Get("view"))
	if qView == "" {
		qView = strings.ToLower(r.URL.Query().Get("mode"))
	}
	if qView == "desktop" || qView == "pc" {
		return "desktop"
	}
	if qView == "pwa" || qView == "mobile" || qView == "phone" || qView == "tablet" || qView == "ipad" {
		return "pwa"
	}

	// 2. Explicit cookie (agy_view_mode)
	if c, err := r.Cookie("agy_view_mode"); err == nil {
		val := strings.ToLower(c.Value)
		if val == "desktop" {
			return "desktop"
		}
		if val == "pwa" || val == "mobile" {
			return "pwa"
		}
	}

	// 3. User-Agent detection:
	// iPhone or Tablet (iPad, Android, Mobile, Tablet) -> PWA
	ua := strings.ToLower(r.UserAgent())
	isPhoneOrTablet := strings.Contains(ua, "iphone") || strings.Contains(ua, "ipod") ||
		strings.Contains(ua, "ipad") || strings.Contains(ua, "tablet") ||
		strings.Contains(ua, "android") || strings.Contains(ua, "mobile")

	if isPhoneOrTablet {
		return "pwa"
	}

	// Default to desktop for PC / Computer (Mac, Windows, Linux)
	return "desktop"
}

// resolvePairedStreamDeviceID extracts the real paired device_id for active WebSocket
// stream tracking (used to suppress redundant foreground Live Activity APNs pushes).
// Under TrustLAN or loopback access, AuthMiddleware injects synthetic IDs ("lan-<ip>"
// or "admin-local") without inspecting Bearer/Cookie/ticket credentials; resolve the
// real paired device_id first so LAN/Wi-Fi foreground suppression matches PushDeviceStore.
func resolvePairedStreamDeviceID(r *http.Request, store *auth.AuthStore) string {
	if r == nil {
		return ""
	}
	var ctxID string
	if dev, ok := auth.DeviceFromContext(r.Context()); ok && dev != nil {
		ctxID = strings.TrimSpace(dev.DeviceID)
		if ctxID != "" && ctxID != "admin-local" && !strings.HasPrefix(ctxID, "lan-") {
			return ctxID
		}
	}
	if store != nil {
		if tok := auth.ExtractToken(r); tok != "" {
			if dev, ok := store.ValidateToken(tok); ok && dev != nil && strings.TrimSpace(dev.DeviceID) != "" {
				return strings.TrimSpace(dev.DeviceID)
			}
		}
		if r.URL != nil {
			if ticket := strings.TrimSpace(r.URL.Query().Get("ticket")); ticket != "" {
				if dev, ok := store.ValidateWSTicket(ticket); ok && dev != nil && strings.TrimSpace(dev.DeviceID) != "" {
					return strings.TrimSpace(dev.DeviceID)
				}
			}
		}
	}
	return ctxID
}
