package main

import (
	"flag"
	"log/slog"
	"os"
	"strconv"
	"strings"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/hub"
	"antigravity-mobile/internal/i18n"
)

type gatewayServerFlags struct {
	host              *string
	port              *int
	enableIPv6        *bool
	tlsCertFlag       *string
	tlsKeyFlag        *string
	tlsPortFlag       *int
	printQR           *bool
	pollSec           *int
	ddnsHost          *string
	trustLAN          *bool
	preventSleep      *bool
	langFlag          *string
	logFileFlag       *string
	cliFlag           *bool
	dualFlag          *bool
	hubCfg            hubLaunchConfig
	qrExplicitlySet   bool
	cliExplicitlySet  bool
	portExplicitlySet bool
	nameExplicitlySet bool
	dualActive        bool
}

func parseGatewayServerFlags(mode gatewayMode, args []string) gatewayServerFlags {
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
	host := fs.String("host", defaultHost, i18n.Cat("gateway.server_flags.gateway_listening_host_ip_default_bi"))
	port := fs.Int("port", defaultPort, i18n.Cat("gateway.server_flags.gateway_http_websocket_listening_por"))
	enableIPv6 := fs.Bool("ipv6", config.GetEnableIPv6(), i18n.Cat("gateway.server_flags.enable_ipv4_ipv6_dual_stack_listenin"))
	tlsCfg := config.GetTLSConfig()
	tlsCertFlag := fs.String("tls-cert", tlsCfg.CertFile, i18n.Cat("gateway.server_flags.optional_native_https_certificate_fi"))
	tlsKeyFlag := fs.String("tls-key", tlsCfg.KeyFile, i18n.Cat("gateway.server_flags.optional_native_https_private_key_fi"))
	tlsPortFlag := fs.Int("tls-port", tlsCfg.Port, i18n.Cat("gateway.server_flags.optional_dedicated_native_https_list"))
	printQR := fs.Bool("qr", false, i18n.Cat("gateway.server_flags.print_pairing_qr_code_on_startup_def"))
	pollSec := fs.Int("poll", 5, i18n.Cat("gateway.server_flags.polling_interval_in_seconds_for_anti"))
	ddnsHost := fs.String("ddns", os.Getenv("DDNS_HOST"), i18n.Cat("gateway.server_flags.public_ddns_hostname_for_pairing_lin"))
	trustLAN := fs.Bool("trust-lan", config.GetTrustLAN(), i18n.Cat("gateway.server_flags.trust_lan_access_without_pairing_cod"))
	preventSleepDefault := !envDisabled("MGY_PREVENT_SLEEP") && !envDisabled("MULTIGRAVITY_PREVENT_SLEEP")
	preventSleep := fs.Bool("prevent-sleep", preventSleepDefault, i18n.Cat("gateway.server_flags.prevent_host_idle_sleep_only_while_a"))
	langFlag := fs.String("lang", "", i18n.Cat("gateway.server_flags.interface_and_terminal_language_zh_z"))
	logFileFlag := fs.String("log-file", firstNonEmptyEnv("MULTIGRAVITY_LOG_FILE", "MGY_LOG_FILE"), i18n.Cat("gateway.server_flags.append_runtime_logs_to_the_specified"))
	cliFlag := fs.Bool("cli", config.GetAutoStartCLI(), i18n.Cat("gateway.server_flags.automatically_launch_and_supervise_a"))
	dualFlag := fs.Bool("dual", config.GetDualUpstream(), i18n.Cat("gateway.server_flags.connect_to_both_antigravity_desktop"))

	// Hub / Node cluster flags
	defaultHeadless := os.Getenv("MGY_HUB_HEADLESS") == "1" || strings.EqualFold(os.Getenv("MGY_HUB_HEADLESS"), "true")
	defaultDiscPort := hub.DefaultDiscoveryPort
	if v := strings.TrimSpace(os.Getenv("MGY_HUB_DISCOVERY_PORT")); v != "" {
		if dp, err := strconv.Atoi(v); err == nil && dp > 0 {
			defaultDiscPort = dp
		}
	}
	hubHeadless := fs.Bool("headless", defaultHeadless, i18n.Cat("gateway.server_flags.headless_hub_mode_no_local_antigravi"))
	hubNameFlag := fs.String("name", firstNonEmptyEnv("MGY_NODE_NAME", "MGY_HUB_NAME"), i18n.Cat("gateway.server_flags.hub_or_node_display_name_used_as_nam"))
	hubSecretFlag := fs.String("secret", os.Getenv("MGY_HUB_SECRET"), i18n.Cat("gateway.server_flags.shared_hub_cluster_secret_for_zero_t"))
	hubNodesFlag := fs.String("nodes", os.Getenv("MGY_HUB_NODES"), i18n.Cat("gateway.server_flags.comma_separated_static_lan_nodes_e_g"))
	hubURLFlag := fs.String("hub", os.Getenv("MGY_HUB_URL"), i18n.Cat("gateway.server_flags.target_hub_lan_url_e_g_http_192_168"))
	hubCodeFlag := fs.String("code", os.Getenv("MGY_HUB_CODE"), i18n.Cat("gateway.server_flags.6_char_hub_join_code"))
	discPortFlag := fs.Int("discovery-port", defaultDiscPort, i18n.Cat("gateway.server_flags.lan_udp_discovery_port_default_58901"))
	noDiscFlag := fs.Bool("no-discovery", false, i18n.Cat("gateway.server_flags.disable_lan_udp_auto_discovery"))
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

	qrExplicitlySet := false
	cliExplicitlySet := false
	portExplicitlySet := false
	nameExplicitlySet := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "qr":
			qrExplicitlySet = true
		case "cli":
			cliExplicitlySet = true
		case "port":
			portExplicitlySet = true
		case "name":
			nameExplicitlySet = true
		}
	})
	dualActive := *dualFlag && !hubCfg.Headless
	if *dualFlag && hubCfg.Headless {
		slog.Warn("[DualUpstream] -dual is ignored in -headless Hub mode (no local Antigravity Desktop or CLI)")
	}
	if config.StrictAntigravityDataDirEnabled() {
		if *cliFlag {
			slog.Warn("[Profile] ⚠️  Ignoring -cli / MGY_AUTO_START_CLI under strict --profile / --antigravity-data-dir isolation so unscoped ~/.gemini/antigravity-cli is not spawned")
			*cliFlag = false
			cliExplicitlySet = false
		}
		if dualActive {
			slog.Warn("[Profile] ⚠️  Ignoring -dual under strict --profile / --antigravity-data-dir isolation")
			dualActive = false
		}
	}
	if cliExplicitlySet && *cliFlag && !dualActive && firstNonEmptyEnv("MGY_PREFER_TARGET", "MULTIGRAVITY_PREFER_TARGET") == "" {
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

	return gatewayServerFlags{
		host:              host,
		port:              port,
		enableIPv6:        enableIPv6,
		tlsCertFlag:       tlsCertFlag,
		tlsKeyFlag:        tlsKeyFlag,
		tlsPortFlag:       tlsPortFlag,
		printQR:           printQR,
		pollSec:           pollSec,
		ddnsHost:          ddnsHost,
		trustLAN:          trustLAN,
		preventSleep:      preventSleep,
		langFlag:          langFlag,
		logFileFlag:       logFileFlag,
		cliFlag:           cliFlag,
		dualFlag:          dualFlag,
		hubCfg:            hubCfg,
		qrExplicitlySet:   qrExplicitlySet,
		cliExplicitlySet:  cliExplicitlySet,
		portExplicitlySet: portExplicitlySet,
		nameExplicitlySet: nameExplicitlySet,
		dualActive:        dualActive,
	}
}
