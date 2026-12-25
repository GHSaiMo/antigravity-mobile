package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/hub"
	"antigravity-mobile/internal/i18n"
)

type gatewayMode string

const (
	modeStandalone gatewayMode = "standalone"
	modeHub        gatewayMode = "hub"
	modeNode       gatewayMode = "node"
)

type hubLaunchConfig struct {
	Mode             gatewayMode
	Headless         bool
	HubName          string
	NodeName         string
	Secret           string
	JoinCode         string
	HubURL           string
	StaticNodes      []string
	DiscoveryPort    int
	DisableDiscovery bool
}

func runHubCmd(args []string) {
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		switch strings.ToLower(args[0]) {
		case "status", "nodes", "ls", "list":
			runHubStatusCmd(args[1:], false)
			return
		case "scan", "discover":
			runHubStatusCmd(args[1:], true)
			return
		case "pair":
			runHubPairCmd(args[1:])
			return
		case "links":
			runHubLinksCmd(args[1:])
			return
		case "unlink":
			runHubUnlinkCmd(args[1:])
			return
		case "add":
			runHubAddCmd(args[1:])
			return
		case "remove", "rm", "del", "delete":
			runHubRemoveCmd(args[1:])
			return
		case "filter", "use", "switch":
			runHubFilterCmd(args[1:])
			return
		case "secret":
			runHubSecretCmd(args[1:])
			return
		case "help", "-h", "--help":
			printHubHelp()
			return
		case "run", "start":
			runGatewayServerWithMode(modeHub, args[1:])
			return
		}
	}
	runGatewayServerWithMode(modeHub, args)
}

func runNodeCmd(args []string) {
	if len(args) > 0 && (args[0] == "help" || args[0] == "-h" || args[0] == "--help") {
		printHubHelp()
		return
	}
	runGatewayServerWithMode(modeNode, args)
}

func printHubHelp() {
	i18n.CLIPrint(os.Stdout, i18n.Cat("cli.help.hub"))
}

func loadAdminTokenForCLI() string {
	// Strictly read-only so CLI commands never create or mutate admin_token on disk.
	return readLocalAdminTokenReadOnly()
}

func hubAdminHTTPClient() *http.Client {
	return newLocalStatusHTTPClient(8 * time.Second)
}

type verifiedHubTarget struct {
	client     *http.Client
	baseURL    string
	adminToken string
	offline    bool
}

func resolveVerifiedHubTarget(ctx context.Context, port int, portExplicit bool, deps localDiscoveryDeps, readAdminToken func() string) (verifiedHubTarget, error) {
	client := deps.httpClient
	if client == nil {
		client = hubAdminHTTPClient()
		deps.httpClient = client
	}
	if deps.controlHost == nil {
		deps.controlHost = localControlHost
	}
	if deps.getDataDir == nil {
		deps.getDataDir = config.GetDataDir
	}
	if deps.isDefaultDir == nil {
		deps.isDefaultDir = isDefaultGatewayDataDir
	}
	if deps.probeLockHeld == nil {
		deps.probeLockHeld = probeInstanceLockHeld
	}
	if deps.readRuntime == nil {
		deps.readRuntime = readRuntimeMetadata
	}
	if deps.readGatewayID == nil {
		deps.readGatewayID = readLocalGatewayIDReadOnly
	}
	if readAdminToken == nil {
		readAdminToken = readLocalAdminTokenReadOnly
	}

	disc := discoverLocalGateway(ctx, port, portExplicit, deps)
	if disc.Probe.ForeignProcess {
		return verifiedHubTarget{client: client}, fmt.Errorf("port %d is occupied by a non-Multigravity process; refusing to send admin credentials", disc.Probe.ForeignPort)
	}
	if disc.Probe.ProfileMismatch {
		return verifiedHubTarget{client: client}, fmt.Errorf("gateway on port %d belongs to a different data directory (gateway_id mismatch); refusing to send admin credentials", disc.Probe.MismatchPort)
	}
	if disc.Probe.Target == nil {
		return verifiedHubTarget{client: client, offline: true}, fmt.Errorf("no running Multigravity gateway detected on port %d", port)
	}

	expectedGWID := ""
	if disc.RuntimeMeta != nil && strings.TrimSpace(disc.RuntimeMeta.GatewayID) != "" {
		expectedGWID = strings.TrimSpace(disc.RuntimeMeta.GatewayID)
	} else if disc.DataDir != "" {
		expectedGWID = strings.TrimSpace(deps.readGatewayID(disc.DataDir))
	}
	adminTok := ""
	if expectedGWID == "" || strings.EqualFold(expectedGWID, strings.TrimSpace(disc.Probe.GatewayID)) {
		adminTok = strings.TrimSpace(readAdminToken())
	}

	return verifiedHubTarget{
		client:     client,
		baseURL:    strings.TrimRight(disc.Listen.ProbeURL, "/"),
		adminToken: adminTok,
	}, nil
}

func flagSetHasFlag(fs *flag.FlagSet, name string) bool {
	found := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name {
			found = true
		}
	})
	return found
}

func runHubStatusCmd(args []string, forceScan bool) {
	name := "hub status"
	if forceScan {
		name = "hub scan"
	}
	fs := flag.NewFlagSet(name, flag.ExitOnError)
	portFlag := fs.Int("port", defaultPort(), i18n.Cat("gateway.hub_cli.hub_port"))
	probeFlag := fs.Bool("probe", true, i18n.Cat("gateway.hub_cli.probe_node_health_before_printing"))
	scanFlag := fs.Bool("scan", forceScan, i18n.Cat("gateway.hub_cli.actively_broadcast_lan_udp_discovery"))
	_ = fs.Parse(args)
	portExplicit := flagSetHasFlag(fs, "port")

	params := url.Values{}
	if *probeFlag {
		params.Set("probe", "1")
	}
	if *scanFlag || forceScan {
		params.Set("scan", "1")
		fmt.Println(i18n.Cat("gateway.hub_cli.scanning_lan_for_running_mgy_hosts"))
	}
	q := ""
	if enc := params.Encode(); enc != "" {
		q = "?" + enc
	}
	var resp *http.Response
	target, err := resolveVerifiedHubTarget(context.Background(), *portFlag, portExplicit, localDiscoveryDeps{}, nil)
	if err != nil && !target.offline {
		fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		os.Exit(1)
	}
	if err == nil {
		req, _ := http.NewRequest(http.MethodGet, target.baseURL+"/gateway/hub/status"+q, nil)
		if target.adminToken != "" {
			req.Header.Set("Authorization", "Bearer "+target.adminToken)
		}
		resp, err = target.client.Do(req)
	}
	if err != nil {
		// Offline fallback: read persisted ~/.multigravity/hub_nodes.json
		store, sErr := hub.NewStore(config.GetDataDir(), "")
		if sErr != nil {
			i18n.CLIPrint(os.Stderr, i18n.CatKV("gateway.hub_cli.unable_to_connect_to_running_hub_por", "p1", *portFlag, "p2", err))
			os.Exit(1)
		}
		nodes := store.ListNodes()
		if i18n.IsPl() {
			fmt.Printf("ℹ️  Hub nie działa na porcie %d (konfiguracja offline, %d %s)\n", *portFlag, len(nodes), i18n.PluralPl(len(nodes), "zapisany węzeł", "zapisane węzły", "zapisanych węzłów"))
		} else if i18n.IsAr() {
			fmt.Printf("ℹ️  لا يعمل Hub على المنفذ %d (إعداد غير متصل، %s)\n", *portFlag, i18n.PluralAr(len(nodes), "0 عقد محفوظة", "عقدة واحدة محفوظة", "عقدتان محفوظتان", fmt.Sprintf("%d عقد محفوظة", len(nodes)), fmt.Sprintf("%d عقدة محفوظة", len(nodes)), fmt.Sprintf("%d عقدة محفوظة", len(nodes))))
		} else if i18n.IsUk() {
			fmt.Printf("ℹ️  Hub не запущено на порту %d (офлайн-конфігурація, %d %s)\n", *portFlag, len(nodes), i18n.PluralUk(len(nodes), "збережений вузол", "збережені вузли", "збережених вузлів"))
		} else if i18n.IsHe() {
			fmt.Printf("ℹ️  Hub אינו פועל בפורט %d (תצורה לא מקוונת, %s)\n", *portFlag, i18n.PluralHe(len(nodes), "צומת שמור אחד", "2 צמתים שמורים", fmt.Sprintf("%d צמתים שמורים", len(nodes))))
		} else {
			fmt.Print(i18n.SanitizeCLI(i18n.CatKV("gateway.hub_cli.hub_is_not_running_on_port_p1_offlin", "p1", *portFlag, "p2", len(nodes))))
		}
		for _, n := range nodes {
			fmt.Printf("  - %s (%s) -> %s\n", n.Name, n.ID, n.BaseURL)
		}
		return
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode != http.StatusOK {
		i18n.CLIPrint(os.Stderr, i18n.CatKV("gateway.hub_cli.hub_status_query_failed_http_p1_p2", "p1", resp.StatusCode, "p2", strings.TrimSpace(string(body))))
		os.Exit(1)
	}

	var st hub.HubStatusResponse
	if err := json.Unmarshal(body, &st); err != nil {
		fmt.Fprintf(os.Stderr, "❌ Invalid response: %v\n", err)
		os.Exit(1)
	}

	modeStr := "Local + LAN"
	if st.Headless {
		modeStr = "Headless"
	}
	fmt.Println("==========================================================================================")
	fmt.Printf("  Multigravity Hub | %s (%s) | Filter: %s | Join Code: %s\n", st.HubName, modeStr, st.ActiveFilter, st.JoinCode)
	fmt.Println("==========================================================================================")
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "NODE ID\tNAME\tSTATUS\tLS\tLATENCY\tURL")
	fmt.Fprintln(w, "-------\t----\t------\t--\t-------\t---")
	for _, n := range st.Nodes {
		status := "offline"
		if n.Online {
			status = "online"
		}
		ls := "down"
		if n.LSHealthy {
			ls = "healthy"
		}
		lat := "-"
		if n.Local {
			lat = "local"
		} else if n.Online {
			lat = fmt.Sprintf("%dms", n.LatencyMs)
		}
		uStr := n.BaseURL
		if n.Local {
			uStr = "(local)"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", n.ID, n.Name, status, ls, lat, uStr)
	}
	_ = w.Flush()

	if len(st.Discovered) > 0 {
		fmt.Println(i18n.Cat("gateway.hub_cli.lan_discovered_awaiting_confirmation"))
		for _, d := range st.Discovered {
			modeTag := d.Mode
			if modeTag == "" {
				modeTag = "mgy"
			}
			if d.RequiresPairCode || !d.HasSecretMatch {
				fmt.Printf("    • %s [%s | id=%s] -> %s  [pair: mgy hub pair %s]\n", d.Name, modeTag, d.NodeID, d.BaseURL, d.Name)
			} else {
				fmt.Printf("    • %s [%s | id=%s] -> %s  [approve: mgy hub add %s -name %s]\n", d.Name, modeTag, d.NodeID, d.BaseURL, d.BaseURL, d.Name)
			}
		}
	} else if *scanFlag || forceScan {
		fmt.Println(i18n.Cat("gateway.hub_cli.no_new_lan_mgy_hosts_discovered_ensu"))
	}
	fmt.Println("==========================================================================================")
}

func runHubPairCmd(args []string) {
	fs := flag.NewFlagSet("hub pair", flag.ExitOnError)
	portFlag := fs.Int("port", defaultPort(), i18n.Cat("gateway.hub_cli.hub_port"))
	codeFlag := fs.String("code", "", i18n.Cat("gateway.hub_cli.submit_6_char_confirmation_code_dire"))
	nameFlag := fs.String("name", "", i18n.Cat("gateway.hub_cli.optional_custom_display_name_for_thi"))
	_ = fs.Parse(args)
	portExplicit := flagSetHasFlag(fs, "port")

	target := strings.TrimSpace(fs.Arg(0))
	if target == "" {
		fmt.Fprintln(os.Stderr, i18n.Cat("gateway.hub_cli.usage_mgy_hub_pair_name_node_id_lan"))
		os.Exit(1)
	}

	resolved, rErr := resolveVerifiedHubTarget(context.Background(), *portFlag, portExplicit, localDiscoveryDeps{}, nil)
	if rErr != nil {
		if !resolved.offline {
			fmt.Fprintf(os.Stderr, "❌ %v\n", rErr)
		} else {
			i18n.CLIPrint(os.Stderr, i18n.CatKV("gateway.hub_cli.unable_to_connect_to_running_hub_por", "p1", *portFlag, "p2", rErr))
		}
		os.Exit(1)
	}
	adminTok := resolved.adminToken
	client := resolved.client
	baseURL := resolved.baseURL

	// Fast path: user already obtained a 6-char code via `mgy pair -hub` on the target host.
	if presetCode := hub.NormalizePairCode(*codeFlag); presetCode != "" {
		cfg, _, err := confirmHubPairViaAPI(client, baseURL, adminTok, hub.HubPairConfirmInput{
			Target: target,
			Code:   presetCode,
			Name:   strings.TrimSpace(*nameFlag),
		})
		if err != nil {
			i18n.CLIPrint(os.Stderr, i18n.CatKV("gateway.hub_cli.pairing_failed_p1", "p1", err))
			os.Exit(1)
		}
		fmt.Print(i18n.SanitizeCLI(i18n.CatKV("gateway.hub_cli.paired_and_connected_node_p1_p2_p3", "p1", cfg.Name, "p2", cfg.ID, "p3", cfg.BaseURL)))
		return
	}

	// Default interactive AirPlay-style flow: trigger a 6-char confirmation prompt on the target host's terminal.
	startBody, _ := json.Marshal(map[string]string{"target": target})
	startURL := baseURL + "/gateway/hub/pair/start"
	startReq, _ := http.NewRequest(http.MethodPost, startURL, bytes.NewReader(startBody))
	startReq.Header.Set("Content-Type", "application/json")
	if adminTok != "" {
		startReq.Header.Set("Authorization", "Bearer "+adminTok)
	}
	startResp, err := client.Do(startReq)
	if err != nil {
		i18n.CLIPrint(os.Stderr, i18n.CatKV("gateway.hub_cli.unable_to_connect_to_running_hub_por", "p1", *portFlag, "p2", err))
		os.Exit(1)
	}
	rawStart, _ := io.ReadAll(io.LimitReader(startResp.Body, 64*1024))
	startResp.Body.Close()
	if startResp.StatusCode != http.StatusOK {
		i18n.CLIPrint(os.Stderr, i18n.CatKV("gateway.hub_cli.failed_to_start_lan_pairing_request", "p1", startResp.StatusCode, "p2", extractJSONError(rawStart)))
		os.Exit(1)
	}

	var started hub.HubPairStartResult
	if err := json.Unmarshal(rawStart, &started); err != nil {
		fmt.Fprintf(os.Stderr, "❌ Invalid response: %v\n", err)
		os.Exit(1)
	}

	displayTarget := started.NodeName
	if displayTarget == "" {
		displayTarget = target
	}
	fmt.Print(i18n.SanitizeCLI(i18n.CatKV("gateway.hub_cli.pairing_request_sent_to_p1_p2_valid", "p1", displayTarget, "p2", started.BaseURL, "p3", started.ExpiresIn)))

	reader := bufio.NewReader(os.Stdin)
	for attempt := 1; attempt <= 3; attempt++ {
		fmt.Print(i18n.Cat("gateway.hub_cli.enter_6_char_confirmation_code"))
		line, readErr := reader.ReadString('\n')
		code := hub.NormalizePairCode(line)
		if code == "" {
			if readErr != nil {
				fmt.Fprintln(os.Stderr, i18n.Cat("gateway.hub_cli.pairing_cancelled"))
				os.Exit(1)
			}
			continue
		}

		cfg, remaining, cErr := confirmHubPairViaAPI(client, baseURL, adminTok, hub.HubPairConfirmInput{
			BaseURL:     started.BaseURL,
			ChallengeID: started.ChallengeID,
			Code:        code,
			Name:        strings.TrimSpace(*nameFlag),
		})
		if cErr == nil {
			fmt.Print(i18n.SanitizeCLI(i18n.CatKV("gateway.hub_cli.paired_and_connected_node_p1_p2_p3", "p1", cfg.Name, "p2", cfg.ID, "p3", cfg.BaseURL)))
			return
		}
		if remaining > 0 {
			if i18n.IsPl() {
				fmt.Fprintf(os.Stderr, "⚠️  Nieprawidłowy kod potwierdzenia (%s).\n", i18n.PluralPl(remaining, "pozostała 1 próba", fmt.Sprintf("pozostały %d próby", remaining), fmt.Sprintf("pozostało %d prób", remaining)))
			} else if i18n.IsAr() {
				fmt.Fprintf(os.Stderr, "⚠️  رمز التأكيد غير صحيح (%s).\n", i18n.PluralAr(remaining, "لا توجد محاولات متبقية", "بقيت محاولة واحدة", "بقيت محاولتان", fmt.Sprintf("بقيت %d محاولات", remaining), fmt.Sprintf("بقيت %d محاولة", remaining), fmt.Sprintf("بقيت %d محاولة", remaining)))
			} else if i18n.IsUk() {
				fmt.Fprintf(os.Stderr, "⚠️  Неправильний код підтвердження (%s).\n", i18n.PluralUk(remaining, fmt.Sprintf("залишилася %d спроба", remaining), fmt.Sprintf("залишилися %d спроби", remaining), fmt.Sprintf("залишилося %d спроб", remaining)))
			} else if i18n.IsHe() {
				fmt.Fprintf(os.Stderr, "⚠️  קוד האישור שגוי (%s).\n", i18n.PluralHe(remaining, "נותר ניסיון אחד", "נותרו 2 ניסיונות", fmt.Sprintf("נותרו %d ניסיונות", remaining)))
			} else {
				i18n.CLIPrint(os.Stderr, i18n.CatKV("gateway.hub_cli.incorrect_confirmation_code_p1_attem", "p1", remaining))
			}
			continue
		}
		i18n.CLIPrint(os.Stderr, i18n.CatKV("gateway.hub_cli.pairing_failed_p1", "p1", cErr))
		os.Exit(1)
	}
	os.Exit(1)
}

func confirmHubPairViaAPI(client *http.Client, baseURL, adminTok string, in hub.HubPairConfirmInput) (hub.NodeConfig, int, error) {
	payload, _ := json.Marshal(in)
	u := strings.TrimRight(baseURL, "/") + "/gateway/hub/pair/confirm"
	req, _ := http.NewRequest(http.MethodPost, u, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	if adminTok != "" {
		req.Header.Set("Authorization", "Bearer "+adminTok)
	}
	resp, err := client.Do(req)
	if err != nil {
		return hub.NodeConfig{}, 0, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode != http.StatusOK {
		var errDoc struct {
			Error             string `json:"error"`
			AttemptsRemaining int    `json:"attempts_remaining"`
		}
		_ = json.Unmarshal(body, &errDoc)
		msg := errDoc.Error
		if msg == "" {
			msg = strings.TrimSpace(string(body))
		}
		return hub.NodeConfig{}, errDoc.AttemptsRemaining, fmt.Errorf("%s", msg)
	}
	var okDoc struct {
		Node hub.NodeConfig `json:"node"`
	}
	if err := json.Unmarshal(body, &okDoc); err != nil {
		return hub.NodeConfig{}, 0, err
	}
	return okDoc.Node, 0, nil
}

func extractJSONError(body []byte) string {
	var parsed struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &parsed) == nil && parsed.Error != "" {
		return parsed.Error
	}
	return strings.TrimSpace(string(body))
}

func runHubLinksCmd(args []string) {
	fs := flag.NewFlagSet("hub links", flag.ExitOnError)
	portFlag := fs.Int("port", defaultPort(), i18n.Cat("gateway.hub_cli.local_gateway_port"))
	_ = fs.Parse(args)
	portExplicit := flagSetHasFlag(fs, "port")

	var resp *http.Response
	target, err := resolveVerifiedHubTarget(context.Background(), *portFlag, portExplicit, localDiscoveryDeps{}, nil)
	if err != nil && !target.offline {
		fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		os.Exit(1)
	}
	if err == nil {
		req, _ := http.NewRequest(http.MethodGet, target.baseURL+"/api/v1/hub/links", nil)
		if target.adminToken != "" {
			req.Header.Set("Authorization", "Bearer "+target.adminToken)
		}
		resp, err = target.client.Do(req)
	}
	if err != nil {
		// Offline fallback: read ~/.multigravity/hub_links.json
		links, lErr := hub.LoadHubLinks(config.GetDataDir())
		if lErr != nil {
			fmt.Fprintf(os.Stderr, "❌ %v\n", err)
			os.Exit(1)
		}
		if len(links) == 0 {
			fmt.Println(i18n.Cat("gateway.hub_cli.offline_no_hubs_are_currently_author"))
			return
		}
		if i18n.IsPl() {
			fmt.Printf("ℹ️  [Offline] %d %s na tym hoście:\n", len(links), i18n.PluralPl(len(links), "autoryzowany Hub", "autoryzowane Huby", "autoryzowanych Hubów"))
		} else if i18n.IsAr() {
			fmt.Printf("ℹ️  [غير متصل] %s على هذا المضيف:\n", i18n.PluralAr(len(links), "0 مراكز Hub مفوّضة", "مركز Hub واحد مفوّض", "مركزا Hub مفوّضان", fmt.Sprintf("%d مراكز Hub مفوّضة", len(links)), fmt.Sprintf("%d مركز Hub مفوّضاً", len(links)), fmt.Sprintf("%d مركز Hub مفوّض", len(links))))
		} else if i18n.IsUk() {
			fmt.Printf("ℹ️  [Офлайн] %d %s на цьому хості:\n", len(links), i18n.PluralUk(len(links), "авторизований Hub", "авторизовані Hub", "авторизованих Hub"))
		} else if i18n.IsHe() {
			fmt.Printf("ℹ️  [לא מקוון] %s במארח זה:\n", i18n.PluralHe(len(links), "מרכז Hub מורשה אחד", "2 מרכזי Hub מורשים", fmt.Sprintf("%d מרכזי Hub מורשים", len(links))))
		} else {
			fmt.Print(i18n.SanitizeCLI(i18n.CatKV("gateway.hub_cli.offline_p1_authorized_hub_s_on_this", "p1", len(links))))
		}
		printHubLinksTable(links)
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "❌ HTTP %d: %s\n", resp.StatusCode, extractJSONError(body))
		os.Exit(1)
	}
	var out struct {
		NodeID   string            `json:"node_id"`
		NodeName string            `json:"node_name"`
		Links    []hub.HubLinkView `json:"links"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		fmt.Fprintf(os.Stderr, "❌ Invalid response: %v\n", err)
		os.Exit(1)
	}
	if len(out.Links) == 0 {
		fmt.Print(i18n.SanitizeCLI(i18n.CatKV("gateway.hub_cli.host_p1_has_no_authorized_lan_hubs", "p1", out.NodeName)))
		return
	}
	links := make([]hub.HubLink, 0, len(out.Links))
	for _, v := range out.Links {
		links = append(links, hub.HubLink{
			HubID:      v.HubID,
			HubName:    v.HubName,
			HubURL:     v.HubURL,
			PairedAt:   v.PairedAt,
			LastSeenAt: v.LastSeenAt,
		})
	}
	fmt.Print(i18n.SanitizeCLI(i18n.CatKV("gateway.hub_cli.authorized_hubs_for_p1_p2", "p1", out.NodeName, "p2", out.NodeID)))
	printHubLinksTable(links)
}

func printHubLinksTable(links []hub.HubLink) {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "HUB ID\tNAME\tHUB URL\tPAIRED AT")
	fmt.Fprintln(w, "------\t----\t-------\t---------")
	for _, lk := range links {
		hubURL := lk.HubURL
		if hubURL == "" {
			hubURL = "-"
		}
		paired := "-"
		if !lk.PairedAt.IsZero() {
			paired = lk.PairedAt.Local().Format("2006-01-02 15:04:05")
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", lk.HubID, lk.HubName, hubURL, paired)
	}
	_ = w.Flush()
}

func runHubUnlinkCmd(args []string) {
	fs := flag.NewFlagSet("hub unlink", flag.ExitOnError)
	portFlag := fs.Int("port", defaultPort(), i18n.Cat("gateway.hub_cli.local_gateway_port"))
	_ = fs.Parse(args)
	portExplicit := flagSetHasFlag(fs, "port")

	target := strings.TrimSpace(fs.Arg(0))
	if target == "" {
		fmt.Fprintln(os.Stderr, i18n.Cat("gateway.hub_cli.usage_mgy_hub_unlink_hub_id_or_name"))
		os.Exit(1)
	}

	var resp *http.Response
	resolved, err := resolveVerifiedHubTarget(context.Background(), *portFlag, portExplicit, localDiscoveryDeps{}, nil)
	if err != nil && !resolved.offline {
		fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		os.Exit(1)
	}
	if err == nil {
		u := fmt.Sprintf("%s/api/v1/hub/links/%s", resolved.baseURL, url.PathEscape(target))
		req, _ := http.NewRequest(http.MethodDelete, u, nil)
		if resolved.adminToken != "" {
			req.Header.Set("Authorization", "Bearer "+resolved.adminToken)
		}
		resp, err = resolved.client.Do(req)
	}
	if err != nil {
		removed, ok, rErr := hub.RemoveHubLinkOffline(config.GetDataDir(), target)
		if rErr == nil && ok {
			fmt.Printf(i18n.Cat("gateway.hub_cli.offline_revoked_authorization_for_hu"), removed.HubName, removed.HubID)
			return
		}
		fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "❌ HTTP %d: %s\n", resp.StatusCode, extractJSONError(body))
		os.Exit(1)
	}
	fmt.Print(i18n.SanitizeCLI(i18n.CatKV("gateway.hub_cli.revoked_authorization_for_hub_p1_imm", "p1", target)))
}

func runHubAddCmd(args []string) {
	fs := flag.NewFlagSet("hub add", flag.ExitOnError)
	portFlag := fs.Int("port", defaultPort(), "Hub port")
	nameFlag := fs.String("name", "", "Node display name")
	idFlag := fs.String("id", "", "Node ID")
	tokenFlag := fs.String("token", "", "Node auth token (optional if sharing Hub secret)")
	_ = fs.Parse(args)
	portExplicit := flagSetHasFlag(fs, "port")

	targetURL := strings.TrimSpace(fs.Arg(0))
	if targetURL == "" && *idFlag == "" {
		fmt.Fprintln(os.Stderr, i18n.Cat("gateway.hub_cli.usage_mgy_hub_add_node_url_name_name"))
		os.Exit(1)
	}

	payload, _ := json.Marshal(map[string]any{
		"id":    *idFlag,
		"name":  *nameFlag,
		"url":   targetURL,
		"token": *tokenFlag,
	})
	var resp *http.Response
	resolved, err := resolveVerifiedHubTarget(context.Background(), *portFlag, portExplicit, localDiscoveryDeps{}, nil)
	if err != nil && !resolved.offline {
		fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		os.Exit(1)
	}
	if err == nil {
		req, _ := http.NewRequest(http.MethodPost, resolved.baseURL+"/gateway/hub/nodes", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		if resolved.adminToken != "" {
			req.Header.Set("Authorization", "Bearer "+resolved.adminToken)
		}
		resp, err = resolved.client.Do(req)
	}
	if err != nil {
		// Offline fallback: write directly to hub_nodes.json
		store, sErr := hub.NewStore(config.GetDataDir(), "")
		if sErr != nil {
			fmt.Fprintf(os.Stderr, "❌ %v\n", err)
			os.Exit(1)
		}
		cfg, uErr := store.UpsertNode(hub.NodeConfig{
			ID:      *idFlag,
			Name:    *nameFlag,
			BaseURL: targetURL,
			Token:   *tokenFlag,
			Static:  true,
			Enabled: true,
		})
		if uErr != nil {
			fmt.Fprintf(os.Stderr, "❌ %v\n", uErr)
			os.Exit(1)
		}
		fmt.Print(i18n.SanitizeCLI(i18n.CatKV("gateway.hub_cli.offline_saved_node_p1_p2_p3", "p1", cfg.Name, "p2", cfg.ID, "p3", cfg.BaseURL)))
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "❌ HTTP %d: %s\n", resp.StatusCode, strings.TrimSpace(string(body)))
		os.Exit(1)
	}
	fmt.Println(i18n.Cat("gateway.hub_cli.node_added_to_hub_and_probed"))
}

func runHubRemoveCmd(args []string) {
	fs := flag.NewFlagSet("hub remove", flag.ExitOnError)
	portFlag := fs.Int("port", defaultPort(), "Hub port")
	_ = fs.Parse(args)
	portExplicit := flagSetHasFlag(fs, "port")

	target := strings.TrimSpace(fs.Arg(0))
	if target == "" {
		fmt.Fprintln(os.Stderr, i18n.Cat("gateway.hub_cli.usage_mgy_hub_remove_node_id_or_name"))
		os.Exit(1)
	}

	var resp *http.Response
	resolved, err := resolveVerifiedHubTarget(context.Background(), *portFlag, portExplicit, localDiscoveryDeps{}, nil)
	if err != nil && !resolved.offline {
		fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		os.Exit(1)
	}
	if err == nil {
		u := fmt.Sprintf("%s/gateway/hub/nodes/%s", resolved.baseURL, url.PathEscape(target))
		req, _ := http.NewRequest(http.MethodDelete, u, nil)
		if resolved.adminToken != "" {
			req.Header.Set("Authorization", "Bearer "+resolved.adminToken)
		}
		resp, err = resolved.client.Do(req)
	}
	if err != nil {
		store, sErr := hub.NewStore(config.GetDataDir(), "")
		if sErr == nil && store.RemoveNode(target) {
			fmt.Print(i18n.SanitizeCLI(i18n.CatKV("gateway.hub_cli.offline_removed_node_p1", "p1", target)))
			return
		}
		fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "❌ HTTP %d: %s\n", resp.StatusCode, strings.TrimSpace(string(body)))
		os.Exit(1)
	}
	fmt.Print(i18n.SanitizeCLI(i18n.CatKV("gateway.hub_cli.removed_node_from_hub_p1", "p1", target)))
}

func fetchHubActiveFilter(client *http.Client, baseURL, adminToken string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, strings.TrimRight(baseURL, "/")+"/gateway/hub/filter", nil)
	if err != nil {
		return "", err
	}
	if adminToken != "" {
		req.Header.Set("Authorization", "Bearer "+adminToken)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out map[string]string
	if err := json.Unmarshal(body, &out); err != nil {
		return "", fmt.Errorf("invalid filter response: %w", err)
	}
	return out["active_filter"], nil
}

func runHubFilterCmd(args []string) {
	fs := flag.NewFlagSet("hub filter", flag.ExitOnError)
	portFlag := fs.Int("port", defaultPort(), "Hub port")
	_ = fs.Parse(args)
	portExplicit := flagSetHasFlag(fs, "port")

	resolved, rErr := resolveVerifiedHubTarget(context.Background(), *portFlag, portExplicit, localDiscoveryDeps{}, nil)
	if rErr != nil {
		fmt.Fprintf(os.Stderr, "❌ %v\n", rErr)
		os.Exit(1)
	}

	target := strings.TrimSpace(fs.Arg(0))
	if target == "" {
		// Show current filter
		activeFilter, err := fetchHubActiveFilter(
			resolved.client,
			resolved.baseURL,
			resolved.adminToken,
		)
		if err != nil {
			fmt.Fprintf(os.Stderr, "❌ %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Active Hub Filter: %s\n", activeFilter)
		return
	}

	payload, _ := json.Marshal(map[string]string{"node_id": target})
	req, _ := http.NewRequest(http.MethodPost, resolved.baseURL+"/gateway/hub/filter", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	if resolved.adminToken != "" {
		req.Header.Set("Authorization", "Bearer "+resolved.adminToken)
	}
	resp, err := resolved.client.Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "❌ HTTP %d: %s\n", resp.StatusCode, strings.TrimSpace(string(body)))
		os.Exit(1)
	}
	var out map[string]string
	_ = json.Unmarshal(body, &out)
	fmt.Print(i18n.SanitizeCLI(i18n.CatKV("gateway.hub_cli.hub_filter_set_to_p1_clients_notifie", "p1", out["active_filter"])))
}

func runHubSecretCmd(args []string) {
	store, err := hub.NewStore(config.GetDataDir(), "")
	if err != nil {
		fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		os.Exit(1)
	}
	secret := store.Secret()
	netAddrs := auth.DetectNetworkAddresses()
	lanIP := netAddrs.LANIPv4
	if lanIP == "" {
		lanIP = "<HUB_LAN_IP>"
	}
	fmt.Printf("Hub Cluster Secret: %s\n", secret)
	fmt.Printf("Node Auto-Join Cmd: mgy node -hub http://%s:%d -secret %s\n", lanIP, defaultPort(), secret)
}
