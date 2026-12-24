package tunnel

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
)

// RunCloudflareCmd handles the "mgy cloudflare" and "mgy cf" CLI commands and subcommands.
func RunCloudflareCmd(args []string) {
	if len(args) == 0 {
		runCloudflareInteractiveWizard()
		return
	}

	switch args[0] {
	case "status", "info":
		runCloudflareStatusCmd()
	case "enable":
		runCloudflareEnableCmd()
	case "disable":
		runCloudflareDisableCmd()
	case "reset":
		runCloudflareResetCmd()
	case "set-worker":
		runCloudflareSetWorkerCmd(args[1:])
	case "set-code":
		runCloudflareSetCodeCmd(args[1:])
	case "set-token":
		runCloudflareSetTokenCmd(args[1:])
	case "pull", "download", "install":
		runCloudflarePullCmd()
	case "wizard", "config":
		runCloudflareInteractiveWizard()
	case "help", "-h", "--help":
		runCloudflareHelpCmd()
	default:
		i18n.CLIPrint(os.Stderr, i18n.CatKV("cli.tunnel.cli.unknown_subcommand_mgy_cloudflare_p1", "p1", args[0]))
		runCloudflareHelpCmd()
		os.Exit(1)
	}
}

func runCloudflareHelpCmd() {
	writeCloudflareHelp(os.Stdout)
}

func writeCloudflareHelp(w io.Writer) {
	i18n.CLIPrint(w, i18n.Cat("cli.tunnel.cli.multigravity_mgy_cloudflare_dedicated"))
}

func runCloudflarePullCmd() {
	fmt.Println(i18n.SanitizeCLI(i18n.Cat("cli.tunnel.cli.fetching_verifying_official_cloudflare")))
	bin, err := EnsureCloudflaredBinary(context.Background())
	if err != nil {
		i18n.CLIPrint(os.Stderr, i18n.CatKV("cli.tunnel.cli.failed_to_fetch_cloudflared_binary_p1", "p1", err))
		os.Exit(1)
	}
	fmt.Print(i18n.SanitizeCLI(i18n.CatKV("cli.tunnel.cli.cloudflared_binary_is_ready_p1", "p1", bin)))
}

func runCloudflareStatusCmd() {
	runCloudflareStatusIO(os.Stdout)
}

func runCloudflareStatusIO(out io.Writer) {
	fmt.Fprintln(out, "================================================================================")
	i18n.CLIPrintln(out, i18n.Cat("cli.tunnel.cli.cloudflare_dedicated_public_tunnel_sta"))
	fmt.Fprintln(out, "================================================================================")

	cfCfg := config.GetCloudflareConfig()
	envPath := config.GetActiveEnvPath()
	i18n.CLIPrint(out, i18n.CatKV("cli.tunnel.cli.config_file_path_p1", "p1", envPath))

	cachePath := filepath.Join(config.GetDataDir(), "cf_tunnel.json")
	var cached CFTunnelResult
	hasCache := false
	if data, err := os.ReadFile(cachePath); err == nil {
		if json.Unmarshal(data, &cached) == nil && cached.URL != "" {
			hasCache = true
		}
	}

	binPath := FindCloudflaredBinary()
	hasBin := binPath != ""

	headers := []string{
		i18n.Cat("cli.tunnel.tbl_hdr_component"),
		i18n.Cat("cli.tunnel.tbl_hdr_status"),
		i18n.Cat("cli.tunnel.tbl_hdr_details"),
	}
	var rows [][]string

	// Enabled status
	enabledStr := i18n.Cat("cli.cockpit.cli.enabled_b30d5d")
	if !cfCfg.Enabled {
		enabledStr = i18n.Cat("cli.tunnel.cli.disabled")
	}
	rows = append(rows, []string{
		i18n.Cat("cli.tunnel.tbl_row_toggle"),
		enabledStr,
		i18n.Cat("cli.tunnel.tbl_det_toggle"),
	})

	// Assigned Domain
	domainStr := i18n.Cat("cli.tunnel.cli.not_assigned_yet_auto_provisioned_on_g")
	if hasCache {
		domainStr = fmt.Sprintf("✅ %s", i18n.LRI(sanitizeURLForLog(cached.URL)))
	} else if cfCfg.Token != "" {
		domainStr = i18n.Cat("cli.tunnel.cli.manual_token_mode_not_provisioned_via")
	}
	rows = append(rows, []string{
		i18n.Cat("cli.tunnel.tbl_row_domain"),
		domainStr,
		i18n.Cat("cli.tunnel.tbl_det_domain"),
	})
	if hasCache && cached.EffectiveMode() == ModeRelayV1 {
		if portalURL := OfficialRelayPortalURL(cfCfg.WorkerURL, cached.Subdomain); portalURL != "" {
			rows = append(rows, []string{
				i18n.Cat("cli.tunnel.tbl_row_portal"),
				fmt.Sprintf("🌐 %s", i18n.LRI(portalURL)),
				i18n.Cat("cli.tunnel.tbl_det_portal"),
			})
		}
	}

	// Worker URL
	displayWorkerURL := sanitizeURLForLog(cfCfg.WorkerURL)
	workerStr := i18n.LRI(displayWorkerURL)
	if cfCfg.WorkerURL == config.DefaultCloudflareWorkerURL {
		workerStr = i18n.CatKV("cli.tunnel.cli.p1_official_public_dispatcher", "p1", i18n.LRI(displayWorkerURL))
	}
	rows = append(rows, []string{
		i18n.Cat("cli.tunnel.tbl_row_worker"),
		workerStr,
		i18n.Cat("cli.tunnel.tbl_det_worker"),
	})

	// Invite Code
	codeStr := i18n.Cat("cli.tunnel.cli.empty_public_provisioning")
	if cfCfg.InviteCode != "" {
		codeStr = i18n.Cat("cli.tunnel.cli.custom_code_configured")
	}
	rows = append(rows, []string{
		i18n.Cat("cli.tunnel.tbl_row_code"),
		codeStr,
		i18n.Cat("cli.tunnel.tbl_det_code"),
	})

	// Tunnel Mode & Token
	isRelayMode := hasCache && cached.EffectiveMode() == ModeRelayV1
	if isRelayMode {
		rows = append(rows, []string{
			i18n.Cat("cli.tunnel.tbl_row_transport"),
			i18n.Cat("cli.tunnel.tbl_val_relay"),
			i18n.Cat("cli.tunnel.tbl_det_relay"),
		})
	}

	tokenDesc := i18n.Cat("cli.tunnel.cli.managed_automatically_by_worker")
	if cfCfg.Token != "" {
		tokenDesc = i18n.Cat("cli.tunnel.cli.manual_custom_token_configured")
	} else if hasCache && cached.TunnelName != "" {
		tokenDesc = i18n.CatKV("cli.tunnel.cli.assigned_tunnel_p1", "p1", i18n.LRI(cached.TunnelName))
	}
	if isRelayMode {
		rows = append(rows, []string{
			i18n.Cat("cli.tunnel.tbl_row_creds"),
			tokenDesc,
			i18n.Cat("cli.tunnel.tbl_det_creds_relay"),
		})
	} else {
		rows = append(rows, []string{
			i18n.Cat("cli.tunnel.tbl_row_creds"),
			tokenDesc,
			i18n.Cat("cli.tunnel.tbl_det_creds_cf"),
		})
	}

	// Binary
	if isRelayMode {
		rows = append(rows, []string{
			i18n.Cat("cli.tunnel.tbl_row_engine"),
			i18n.Cat("cli.tunnel.tbl_val_engine_relay"),
			i18n.Cat("cli.tunnel.tbl_det_engine_relay"),
		})
	} else {
		binDesc := i18n.Cat("cli.tunnel.cli.not_ready_auto_downloaded_on_start_or")
		if hasBin {
			binDesc = i18n.CatKV("cli.tunnel.cli.ready_p1", "p1", i18n.LRI(binPath))
		}
		rows = append(rows, []string{
			i18n.Cat("cli.tunnel.tbl_row_engine_cf"),
			binDesc,
			i18n.Cat("cli.tunnel.tbl_det_engine_cf"),
		})
	}

	i18n.FormatCLITable(out, headers, rows)
	fmt.Fprintln(out, "================================================================================")

	if !cfCfg.Enabled {
		i18n.CLIPrintln(out, i18n.Cat("cli.tunnel.cli.tip_public_tunneling_is_currently_disa"))
		i18n.CLIPrintln(out, i18n.Cat("cli.tunnel.cli.run_mgy_cloudflare_enable_to_enable_it"))
	} else if hasCache {
		i18n.CLIPrintln(out, i18n.Cat("cli.tunnel.cli.dedicated_domain_is_ready_start_the_ga"))
	} else {
		i18n.CLIPrintln(out, i18n.Cat("cli.tunnel.cli.tip_on_first_launch_of_mgy_domain_prov"))
	}
	fmt.Fprintln(out, "================================================================================")
}

func runCloudflareEnableCmd() {
	runCloudflareEnableIO(os.Stdout, os.Stderr)
}

func runCloudflareEnableIO(out, errOut io.Writer) {
	updates := map[string]string{
		"CF_TUNNEL_ENABLED": "1",
	}
	path, err := config.UpdateEnvVariables(updates)
	if err != nil {
		i18n.CLIPrint(errOut, i18n.CatKV("cli.tunnel.cli.failed_to_update_configuration_p1", "p1", err))
		return
	}
	i18n.CLIPrint(out, i18n.CatKV("cli.tunnel.cli.enabled_cloudflare_dedicated_public_tu", "p1", path))
}

func runCloudflareDisableCmd() {
	runCloudflareDisableIO(os.Stdout, os.Stderr)
}

func runCloudflareDisableIO(out, errOut io.Writer) {
	updates := map[string]string{
		"CF_TUNNEL_ENABLED": "0",
	}
	path, err := config.UpdateEnvVariables(updates)
	if err != nil {
		i18n.CLIPrint(errOut, i18n.CatKV("cli.tunnel.cli.failed_to_update_configuration_p1", "p1", err))
		return
	}
	i18n.CLIPrint(out, i18n.CatKV("cli.tunnel.cli.disabled_cloudflare_public_tunnel_lan", "p1", path))
}

func runCloudflareResetCmd() {
	runCloudflareResetIO(os.Stdout)
}

func runCloudflareResetIO(out io.Writer) {
	cachePath := filepath.Join(config.GetDataDir(), "cf_tunnel.json")
	if _, err := os.Stat(cachePath); err == nil {
		_ = os.Remove(cachePath)
		i18n.CLIPrintln(out, i18n.Cat("cli.tunnel.cli.cleared_local_tunnel_credential_cache"))
		i18n.CLIPrintln(out, i18n.Cat("cli.tunnel.cli.next_time_you_start_the_gateway_mgy_a"))
	} else {
		i18n.CLIPrintln(out, i18n.Cat("cli.tunnel.cli.no_local_tunnel_credential_cache_found"))
	}
}

func runCloudflareSetWorkerCmd(args []string) {
	if len(args) == 0 {
		i18n.CLIPrint(os.Stderr, i18n.Cat("cli.tunnel.cli.please_provide_a_worker_dispatcher_url"))
		os.Exit(1)
	}
	urlStr := strings.TrimRight(strings.TrimSpace(args[0]), "/")
	if !strings.HasPrefix(urlStr, "http://") && !strings.HasPrefix(urlStr, "https://") {
		i18n.CLIPrintln(os.Stderr, i18n.Cat("cli.tunnel.cli.invalid_url_format_must_start_with_htt"))
		os.Exit(1)
	}

	updates := map[string]string{
		"CF_WORKER_URL": urlStr,
	}
	path, err := config.UpdateEnvVariables(updates)
	if err != nil {
		i18n.CLIPrint(os.Stderr, i18n.CatKV("cli.tunnel.cli.failed_to_update_configuration_p1", "p1", err))
		os.Exit(1)
	}
	fmt.Print(i18n.SanitizeCLI(i18n.CatKV("cli.tunnel.cli.set_worker_dispatcher_url_to_p1", "p1", sanitizeURLForLog(urlStr))))
	fmt.Print(i18n.SanitizeCLI(i18n.CatKV("cli.tunnel.cli.updated_config_p1", "p1", path)))
}

func runCloudflareSetCodeCmd(args []string) {
	if len(args) == 0 {
		i18n.CLIPrint(os.Stderr, i18n.Cat("cli.tunnel.cli.please_provide_a_dispatcher_invite_cod"))
		os.Exit(1)
	}
	code := strings.TrimSpace(args[0])
	updates := map[string]string{
		"CF_INVITE_CODE": code,
	}
	path, err := config.UpdateEnvVariables(updates)
	if err != nil {
		i18n.CLIPrint(os.Stderr, i18n.CatKV("cli.tunnel.cli.failed_to_update_configuration_p1", "p1", err))
		os.Exit(1)
	}
	fmt.Print(i18n.SanitizeCLI(i18n.CatKV("cli.tunnel.cli.saved_worker_dispatcher_invite_code_up", "p1", path)))
}

func runCloudflareSetTokenCmd(args []string) {
	if len(args) == 0 {
		i18n.CLIPrint(os.Stderr, i18n.Cat("cli.tunnel.cli.please_provide_a_tunnel_token_usage_mg"))
		os.Exit(1)
	}
	token := strings.TrimSpace(args[0])
	updates := map[string]string{
		"CF_TUNNEL_TOKEN": token,
	}
	path, err := config.UpdateEnvVariables(updates)
	if err != nil {
		i18n.CLIPrint(os.Stderr, i18n.CatKV("cli.tunnel.cli.failed_to_update_configuration_p1", "p1", err))
		os.Exit(1)
	}
	fmt.Print(i18n.SanitizeCLI(i18n.CatKV("cli.tunnel.cli.saved_manual_tunnel_token_updated_conf", "p1", path)))
}

func runCloudflareInteractiveWizard() {
	runCloudflareInteractiveWizardIO(os.Stdin, os.Stdout, os.Stderr)
}

func runCloudflareInteractiveWizardIO(in io.Reader, out, errOut io.Writer) {
	reader := bufio.NewReader(in)

	fmt.Fprintln(out, "================================================================================")
	i18n.CLIPrintln(out, i18n.Cat("cli.tunnel.cli.multigravity_cloudflare_public_tunnel"))
	fmt.Fprintln(out, "================================================================================")
	i18n.CLIPrintln(out, i18n.Cat("cli.tunnel.cli.multigravity_includes_a_built_in_autom"))
	i18n.CLIPrintln(out, i18n.Cat("cli.tunnel.cli.a_dedicated_permanent_https_subdomain"))
	fmt.Fprintln(out, "================================================================================")

	cfCfg := config.GetCloudflareConfig()

	cachePath := filepath.Join(config.GetDataDir(), "cf_tunnel.json")
	var cached CFTunnelResult
	hasCache := false
	if data, err := os.ReadFile(cachePath); err == nil {
		if json.Unmarshal(data, &cached) == nil && cached.URL != "" {
			hasCache = true
		}
	}

	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.current_detected_status"))
	switchDesc := i18n.Cat("cli.tunnel.cli.disabled")
	if cfCfg.Enabled {
		switchDesc = i18n.Cat("cli.cockpit.cli.enabled_b30d5d")
	}
	i18n.CLIPrint(out, i18n.CatKV("cli.tunnel.cli.tunnel_toggle_p1", "p1", switchDesc))
	domainDesc := i18n.Cat("cli.tunnel.cli.not_assigned_yet_auto_provisioned_on_f")
	if hasCache {
		domainDesc = fmt.Sprintf("✅ %s", sanitizeURLForLog(cached.URL))
	}
	i18n.CLIPrint(out, i18n.CatKV("cli.tunnel.cli.dedicated_https_domain_p1", "p1", domainDesc))
	i18n.CLIPrint(out, i18n.CatKV("cli.tunnel.cli.current_dispatcher_url_p1", "p1", sanitizeURLForLog(cfCfg.WorkerURL)))
	i18n.CLIPrint(out, i18n.CatKV("cli.tunnel.cli.config_file_path_p1_00953b", "p1", config.GetActiveEnvPath()))
	fmt.Fprintln(out, "--------------------------------------------------------------------------------")

	// Step 1: Enable Tunnel
	i18n.CLIPrint(out, i18n.Cat("cli.tunnel.cli.1_3_enable_cloudflare_dedicated_public"))
	enableInput, _ := reader.ReadString('\n')
	enableInput = strings.TrimSpace(strings.ToLower(enableInput))
	targetEnabled := "1"
	if enableInput == "n" || enableInput == "no" {
		targetEnabled = "0"
	}

	// Step 2: Worker URL
	i18n.CLIPrint(out, i18n.CatKV("cli.tunnel.cli.2_3_cloudflare_worker_dispatcher_url_e", "p1", sanitizeURLForLog(cfCfg.WorkerURL)))
	workerInput, _ := reader.ReadString('\n')
	workerInput = strings.TrimSpace(workerInput)
	targetWorker := cfCfg.WorkerURL
	if workerInput != "" {
		targetWorker = strings.TrimRight(workerInput, "/")
	}

	// Step 3: Invite Code
	codeHint := i18n.Cat("cli.tunnel.cli.leave_blank_for_public_provisioning")
	if cfCfg.InviteCode != "" {
		codeHint = i18n.CatKV("cli.tunnel.cli.current_p1_enter_to_keep", "p1", "********")
	}
	i18n.CLIPrint(out, i18n.CatKV("cli.tunnel.cli.3_3_worker_dispatcher_invite_code_p1", "p1", codeHint))
	codeInput, _ := reader.ReadString('\n')
	codeInput = strings.TrimSpace(codeInput)
	targetCode := cfCfg.InviteCode
	if codeInput != "" {
		targetCode = codeInput
	}

	updates := map[string]string{
		"CF_TUNNEL_ENABLED": targetEnabled,
		"CF_WORKER_URL":     targetWorker,
		"CF_INVITE_CODE":    targetCode,
	}

	i18n.CLIPrintln(out, i18n.Cat("cli.tunnel.cli.saving_configuration"))
	path, err := config.UpdateEnvVariables(updates)
	if err != nil {
		i18n.CLIPrint(errOut, i18n.CatKV("cli.cockpit.cli.failed_to_save_configuration_p1", "p1", err))
		return
	}
	i18n.CLIPrint(out, i18n.CatKV("cli.tunnel.cli.configuration_saved_to_p1", "p1", path))
	fmt.Fprintln(out, "--------------------------------------------------------------------------------")

	// Optional Reset Domain
	if hasCache {
		i18n.CLIPrint(out, i18n.CatKV("cli.tunnel.cli.currently_bound_dedicated_domain_p1", "p1", sanitizeURLForLog(cached.URL)))
		i18n.CLIPrint(out, i18n.Cat("cli.tunnel.cli.reset_and_provision_a_brand_new_dedica"))
		resetInput, _ := reader.ReadString('\n')
		resetInput = strings.TrimSpace(strings.ToLower(resetInput))
		if resetInput == "y" || resetInput == "yes" {
			_ = os.Remove(cachePath)
			i18n.CLIPrintln(out, i18n.Cat("cli.tunnel.cli.cleared_cached_credentials_a_new_domai"))
		} else {
			i18n.CLIPrintln(out, i18n.Cat("cli.tunnel.cli.keeping_existing_dedicated_domain"))
		}
	} else if targetEnabled == "1" {
		i18n.CLIPrintln(out, i18n.Cat("cli.tunnel.cli.tip_tunnel_is_ready_on_first_launch_of"))
	}

	fmt.Fprintln(out, "================================================================================")
	i18n.CLIPrintln(out, i18n.Cat("cli.tunnel.cli.setup_complete_next_steps"))
	i18n.CLIPrintln(out, i18n.Cat("cli.tunnel.cli.start_the_gateway_mgy"))
	i18n.CLIPrintln(out, i18n.Cat("cli.tunnel.cli.check_tunnel_status_mgy_cloudflare_sta"))
	i18n.CLIPrintln(out, i18n.Cat("cli.tunnel.cli.show_mobile_pairing_qr_mgy_pair"))
	fmt.Fprintln(out, "================================================================================")
}
