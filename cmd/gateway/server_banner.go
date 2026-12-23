package main

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/hub"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/tunnel"
)

type gatewayStartupBannerResult struct {
	bannerShownPortalURL string
	initialQRHost        string
	printedInitialQR     bool
	shouldPrintQR        bool
}

type gatewayStartupBannerParams struct {
	authPolicy        auth.AuthPolicy
	authStore         *auth.AuthStore
	cfCfg             config.CloudflareConfig
	cfDomain          string
	cfDomainMode      string
	cliConflictNotice string
	customRelayRes    *tunnel.CFTunnelResult
	ddnsHost          *string
	disableDiscovery  bool
	extraHosts        []string
	forceE2EE         bool
	host              *string
	hubCfg            hubLaunchConfig
	hubMgr            *hub.Hub
	ipv6Active        bool
	lanDisplay        string
	listenAddr        string
	nativeTLSPort     int
	nodeAgent         *hub.NodeAgent
	pairingMgr        *auth.PairingManager
	port              *int
	printQR           *bool
	pushSummary       string
	qrDDNSParam       string
	qrExplicitlySet   bool
	qrHost            string
	qrLANHost         string
	qrPort            int
	qrSSL             bool
	relayDisableWeb   bool
	startupDiscovered []hub.DiscoveredNode
	strictReplay      bool
	tlsListenAddr     string
	tlsPortFlag       *int
	tlsServer         *http.Server
	upstreamDesc      string
}

func printGatewayStartupBanner(bp gatewayStartupBannerParams) gatewayStartupBannerResult {
	authPolicy := bp.authPolicy
	authStore := bp.authStore
	cfCfg := bp.cfCfg
	cfDomain := bp.cfDomain
	cfDomainMode := bp.cfDomainMode
	cliConflictNotice := bp.cliConflictNotice
	customRelayRes := bp.customRelayRes
	ddnsHost := bp.ddnsHost
	disableDiscovery := bp.disableDiscovery
	extraHosts := bp.extraHosts
	forceE2EE := bp.forceE2EE
	host := bp.host
	hubCfg := bp.hubCfg
	hubMgr := bp.hubMgr
	ipv6Active := bp.ipv6Active
	lanDisplay := bp.lanDisplay
	listenAddr := bp.listenAddr
	nativeTLSPort := bp.nativeTLSPort
	nodeAgent := bp.nodeAgent
	pairingMgr := bp.pairingMgr
	port := bp.port
	printQR := bp.printQR
	pushSummary := bp.pushSummary
	qrDDNSParam := bp.qrDDNSParam
	qrExplicitlySet := bp.qrExplicitlySet
	qrHost := bp.qrHost
	qrLANHost := bp.qrLANHost
	qrPort := bp.qrPort
	qrSSL := bp.qrSSL
	relayDisableWeb := bp.relayDisableWeb
	startupDiscovered := bp.startupDiscovered
	strictReplay := bp.strictReplay
	tlsListenAddr := bp.tlsListenAddr
	tlsPortFlag := bp.tlsPortFlag
	tlsServer := bp.tlsServer
	upstreamDesc := bp.upstreamDesc
	_ = host
	_ = listenAddr
	_ = nativeTLSPort
	_ = tlsPortFlag

	lanURL := "-"
	if lanDisplay != "" {
		lanURL = fmt.Sprintf("http://%s:%d", lanDisplay, *port)
	}

	deviceCount := len(authStore.ListDevices())
	deviceDesc := i18n.Cat("gateway.server_banner.0_devices")
	if deviceCount > 0 {
		if i18n.IsPl() {
			deviceDesc = fmt.Sprintf("%d %s", deviceCount, i18n.PluralPl(deviceCount, "sparowane urządzenie", "sparowane urządzenia", "sparowanych urządzeń"))
		} else if i18n.IsAr() {
			deviceDesc = i18n.PluralAr(deviceCount, "0 أجهزة مقترنة", "جهاز مقترن واحد", "جهازان مقترنان", fmt.Sprintf("%d أجهزة مقترنة", deviceCount), fmt.Sprintf("%d جهازاً مقترناً", deviceCount), fmt.Sprintf("%d جهاز مقترن", deviceCount))
		} else if i18n.IsUk() {
			deviceDesc = fmt.Sprintf("%d %s", deviceCount, i18n.PluralUk(deviceCount, "сполучений пристрій", "сполучені пристрої", "сполучених пристроїв"))
		} else if i18n.IsHe() {
			deviceDesc = i18n.PluralHe(deviceCount, "מכשיר אחד מצומד", "2 מכשירים מצומדים", fmt.Sprintf("%d מכשירים מצומדים", deviceCount))
		} else {
			deviceDesc = i18n.CatKV("gateway.server_banner.p1_device_s_paired", "p1", deviceCount)
		}
	}

	// 打印清爽紧凑的启动看板
	fmt.Println()
	fmt.Printf("  Multigravity (mgy) v%s\n", Version)
	fmt.Println("  --------------------------------------------------")
	fmt.Print(i18n.CatKV("gateway.server_banner.local_http_127_0_0_1_p1_no_pairing_n", "p1", *port))
	if lanURL != "-" {
		if authPolicy.TrustLAN {
			fmt.Print(i18n.CatKV("gateway.server_banner.lan_p1_trusted_no_pairing_needed", "p1", lanURL))
		} else {
			fmt.Print(i18n.CatKV("gateway.server_banner.lan_p1_pairing_required", "p1", lanURL))
		}
	}
	if ipv6Active {
		fmt.Print(i18n.CatKV("gateway.server_banner.listen_stack_ipv4_ipv6_dual_stack_en", "p1", listenAddr))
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
		fmt.Print(i18n.CatKV("gateway.server_banner.native_https_p1_tls_1_2_auto_reload", "p1", tlsDisplayURL, "p2", tlsListenAddr))
	}
	bannerShownPortalURL := ""
	if customRelayRes != nil {
		fmt.Print(i18n.CatKV("gateway.server_banner.cloud_tunnel_self_hosted_e2ee_relay", "p1", customRelayRes.URL))
	} else if cfDomain != "" {
		if cfDomainMode == tunnel.ModeRelayV1 {
			fmt.Print(i18n.Cat("gateway.server_banner.cloud_tunnel_e2ee_exclusive_multi_no"))
			if portalURL := tunnel.OfficialRelayPortalURL(cfCfg.WorkerURL, cfDomain); portalURL != "" {
				bannerShownPortalURL = portalURL
				fmt.Print(i18n.CatKV("gateway.server_banner.public_web_p1_pc_mobile_browser_surv", "p1", portalURL))
			}
		} else {
			fmt.Print(i18n.Cat("gateway.server_banner.cloud_tunnel_cloudflare_exclusive_ht"))
		}
	} else if cfCfg.Enabled && cfCfg.Token != "" {
		fmt.Print(i18n.Cat("gateway.server_banner.cloud_tunnel_custom_cloudflare_tunne"))
	} else if cfCfg.Enabled {
		fmt.Print(i18n.Cat("gateway.server_banner.cloud_tunnel_cloud_exclusive_https_t"))
	} else if *ddnsHost != "" {
		_, _, _, resolvedDDNSURL, ok := auth.ResolveCustomDomainEndpoint(*ddnsHost, *port, false, nativeTLSPort)
		if ok && resolvedDDNSURL != "" {
			fmt.Print(i18n.CatKV("gateway.server_banner.custom_url_p1_included_in_pairing_qr", "p1", resolvedDDNSURL))
		} else {
			fmt.Print(i18n.Cat("gateway.server_banner.cloud_tunnel_ddns_domain_configured"))
		}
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
		fmt.Print(i18n.CatKV("gateway.server_banner.security_lan_trusted_without_pairing", "p1", secSuffix))
	} else {
		fmt.Print(i18n.CatKV("gateway.server_banner.security_lan_standard_pairing_switch", "p1", secSuffix))
	}
	fmt.Print(i18n.CatKV("gateway.server_banner.core_engine_p1", "p1", upstreamDesc))
	fmt.Print(i18n.CatKV("gateway.server_banner.remote_push_p1", "p1", pushSummary))
	fmt.Print(i18n.CatKV("gateway.server_banner.paired_p1", "p1", deviceDesc))
	if hubMgr != nil && !hubMgr.IsLocalDualMode() {
		hubModeLabel := i18n.Cat("gateway.server_banner.local_lan_multi_node")
		if hubMgr.Headless() {
			hubModeLabel = i18n.Cat("gateway.server_banner.headless_aggregator")
		}
		fmt.Print(i18n.CatKV("gateway.server_banner.hub_mode_p1_nodes_p2_join_code_p3", "p1", hubModeLabel, "p2", len(hubMgr.Store().ListNodes()), "p3", hubMgr.JoinCode()))
		joinTarget := lanURL
		if joinTarget == "-" {
			joinTarget = fmt.Sprintf("http://127.0.0.1:%d", *port)
		}
		fmt.Print(i18n.CatKV("gateway.server_banner.join_node_mgy_node_hub_p1_code_p2", "p1", joinTarget, "p2", hubMgr.JoinCode()))
		if len(startupDiscovered) > 0 {
			if i18n.IsPl() {
				fmt.Printf("  ➜  Skan LAN:     Znaleziono %d %s:\n", len(startupDiscovered), i18n.PluralPl(len(startupDiscovered), "host mgy oczekujący na kod parowania", "hosty mgy oczekujące na kod parowania", "hostów mgy oczekujących na kod parowania"))
			} else if i18n.IsAr() {
				fmt.Printf("  ➜  مسح LAN:      تم العثور على %s:\n", i18n.PluralAr(len(startupDiscovered), "0 مضيفي mgy بانتظار رمز الإقران", "مضيف mgy واحد بانتظار رمز الإقران", "مضيفَي mgy بانتظار رمز الإقران", fmt.Sprintf("%d مضيفي mgy بانتظار رمز الإقران", len(startupDiscovered)), fmt.Sprintf("%d مضيف mgy بانتظار رمز الإقران", len(startupDiscovered)), fmt.Sprintf("%d مضيف mgy بانتظار رمز الإقران", len(startupDiscovered))))
			} else if i18n.IsUk() {
				fmt.Printf("  ➜  Скан LAN:     Знайдено %d %s:\n", len(startupDiscovered), i18n.PluralUk(len(startupDiscovered), "хост mgy, що очікує код сполучення", "хости mgy, що очікують код сполучення", "хостів mgy, що очікують код сполучення"))
			} else if i18n.IsHe() {
				fmt.Printf("  ➜  סריקת LAN:    %s:\n", i18n.PluralHe(len(startupDiscovered), "נמצא מארח mgy אחד הממתין לקוד צימוד", "נמצאו 2 מארחי mgy הממתינים לקוד צימוד", fmt.Sprintf("נמצאו %d מארחי mgy הממתינים לקוד צימוד", len(startupDiscovered))))
			} else {
				fmt.Print(i18n.CatKV("gateway.server_banner.lan_scan_found_p1_mgy_host_s_awaitin", "p1", len(startupDiscovered)))
			}
			for _, d := range startupDiscovered {
				fmt.Printf("       • %s (%s)  [mgy hub pair %s]\n", d.Name, d.BaseURL, d.Name)
			}
		} else if !disableDiscovery {
			fmt.Print(i18n.Cat("gateway.server_banner.lan_scan_no_new_lan_mgy_hosts_yet_ru"))
		}
	} else if hubCfg.Mode == modeNode && nodeAgent != nil {
		hubTarget := nodeAgent.HubURL()
		if hubTarget == "" {
			hubTarget = i18n.Cat("gateway.server_banner.lan_auto_discovering")
		}
		fmt.Print(i18n.CatKV("gateway.server_banner.node_mode_p1_p2_hub_p3", "p1", nodeAgent.NodeName(), "p2", nodeAgent.NodeID(), "p3", hubTarget))
	} else if nodeAgent != nil && len(nodeAgent.ListHubLinks()) > 0 {
		links := nodeAgent.ListHubLinks()
		names := make([]string, 0, len(links))
		for _, lk := range links {
			names = append(names, lk.HubName)
		}
		fmt.Print(i18n.CatKV("gateway.server_banner.linked_hubs_p1_p2_manage_via_mgy_hub", "p1", len(links), "p2", strings.Join(names, ", ")))
	}
	fmt.Println("  --------------------------------------------------")
	if cliConflictNotice != "" {
		fmt.Print(cliConflictNotice)
	}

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
			if qrSSL && (*port != 58900 || qrDDNSParam != "") {
				uri := auth.GenerateMultiHostPairingURI(auth.MultiHostPairingParams{
					PrimaryHost: qrHost,
					Port:        qrPort,
					Code:        initialSession.Code,
					SSL:         qrSSL,
					LANHost:     qrLANHost,
					LANPort:     *port,
					DDNSHost:    qrDDNSParam,
				})
				auth.PrintRawPairingQRCode(initialSession.Code, uri)
			} else {
				auth.PrintPairingQRCode(qrHost, qrPort, initialSession.Code, qrSSL, extraHosts...)
			}
			printedInitialQR = true
		} else {
			slog.Warn(i18n.Cat("gateway.server_banner.failed_to_generate_initial_pairing_q"), "err", err)
		}
	} else if deviceCount > 0 {
		fmt.Println(i18n.Cat("gateway.server_banner.tip_run_mgy_pair_anytime_to_request"))
		fmt.Println()
	}
	return gatewayStartupBannerResult{
		bannerShownPortalURL: bannerShownPortalURL,
		initialQRHost:        initialQRHost,
		printedInitialQR:     printedInitialQR,
		shouldPrintQR:        shouldPrintQR,
	}
}

func formatPIDList(pids []int) string {
	if len(pids) == 0 {
		return ""
	}
	parts := make([]string, 0, len(pids))
	for _, pid := range pids {
		if pid > 0 {
			parts = append(parts, strconv.Itoa(pid))
		}
	}
	return strings.Join(parts, ", ")
}

func mergeExternalConflictPIDs(cur *inspector.InstanceInfo, cliStatus *inspector.CLISupervisorStatus, extra []int) []int {
	seen := make(map[int]struct{})
	excludePID := 0
	if cur != nil && cur.IsHealthy && cur.PID > 0 {
		excludePID = cur.PID
	}
	managedPID := 0
	if cliStatus != nil && cliStatus.PID > 0 {
		managedPID = cliStatus.PID
	}
	addAll := func(in []int) {
		for _, pid := range in {
			if pid <= 0 || pid == excludePID || pid == managedPID {
				continue
			}
			seen[pid] = struct{}{}
		}
	}
	if cliStatus != nil {
		addAll(cliStatus.ExternalConflictPIDs)
	}
	addAll(extra)
	if len(seen) == 0 {
		return nil
	}
	out := make([]int, 0, len(seen))
	for pid := range seen {
		out = append(out, pid)
	}
	sort.Ints(out)
	return out
}

func formatUpstreamBannerDesc(headless bool, cur *inspector.InstanceInfo, reason string, cliStatus *inspector.CLISupervisorStatus) string {
	if headless {
		return i18n.Cat("gateway.server_banner.headless_hub_mode_lan_nodes_only")
	}
	if cur != nil && cur.IsHealthy {
		if cliStatus != nil && cliStatus.PID > 0 && cur.PID == cliStatus.PID {
			if conflictPIDs := mergeExternalConflictPIDs(cur, cliStatus, nil); len(conflictPIDs) > 0 {
				return i18n.CatKV("gateway.server_banner.connected_pid_p1_port_p2_managed_cli", "p1", cur.PID, "p2", cur.Port, "p3", formatPIDList(conflictPIDs))
			}
			return i18n.CatKV("gateway.server_banner.connected_pid_p1_port_p2_managed_cli_9d344b", "p1", cur.PID, "p2", cur.Port)
		}
		return i18n.CatKV("gateway.server_banner.connected_pid_p1_port_p2", "p1", cur.PID, "p2", cur.Port)
	}
	if cliStatus != nil {
		switch cliStatus.State {
		case inspector.CLISupervisorBinaryMissing:
			return i18n.Cat("gateway.server_banner.agy_cli_not_found_install_agy_or_set")
		case inspector.CLISupervisorStarting, inspector.CLISupervisorRunning:
			if conflictPIDs := mergeExternalConflictPIDs(cur, cliStatus, nil); len(conflictPIDs) > 0 {
				return i18n.CatKV("gateway.server_banner.managed_antigravity_cli_agy_starting", "p1", formatPIDList(conflictPIDs))
			}
			return i18n.Cat("gateway.server_banner.managed_antigravity_cli_agy_starting_13a317")
		}
	}
	switch reason {
	case inspector.ReasonCLIMissingCSRF:
		return i18n.Cat("gateway.server_banner.external_agy_running_without_daemon")
	case inspector.ReasonLSAccessDenied:
		return i18n.Cat("gateway.server_banner.privilege_mismatch_antigravity_and_m")
	}
	return i18n.Cat("gateway.server_banner.waiting_for_antigravity")
}

func formatDualUpstreamBannerDesc(
	desktopCur *inspector.InstanceInfo,
	desktopReason string,
	cliCur *inspector.InstanceInfo,
	cliReason string,
	cliStatus *inspector.CLISupervisorStatus,
) string {
	desktopDesc := formatUpstreamBannerDesc(false, desktopCur, desktopReason, nil)
	cliDesc := formatUpstreamBannerDesc(false, cliCur, cliReason, cliStatus)
	return i18n.CatKV("gateway.server_banner.dual_upstream_desktop_p1_cli_p2", "p1", desktopDesc, "p2", cliDesc)
}

func formatCLIConflictBanner(headless bool, cur *inspector.InstanceInfo, reason string, cliStatus *inspector.CLISupervisorStatus, externalConflictPIDs []int) string {
	if headless {
		return ""
	}
	conflictPIDs := mergeExternalConflictPIDs(cur, cliStatus, externalConflictPIDs)
	isManagedActive := cliStatus != nil && (cliStatus.State == inspector.CLISupervisorRunning || cliStatus.State == inspector.CLISupervisorStarting)

	if isManagedActive && len(conflictPIDs) > 0 {
		extStr := formatPIDList(conflictPIDs)
		managedPIDStr := strconv.Itoa(cliStatus.PID)
		if cliStatus.PID <= 0 {
			managedPIDStr = "starting"
		}
		return i18n.CatKV("gateway.server_banner.split_brain_warning_external_agy_wit", "p1", extStr, "p2", managedPIDStr)
	}

	if reason == inspector.ReasonCLIMissingCSRF {
		pidTag := ""
		if len(conflictPIDs) > 0 {
			pidTag = " (PID " + formatPIDList(conflictPIDs) + ")"
		}
		return i18n.CatKV("gateway.server_banner.antigravity_cli_split_brain_preventi", "p1", pidTag)
	}
	return ""
}
