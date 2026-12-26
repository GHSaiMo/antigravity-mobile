package cockpit

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/i18n"
)

// RunCockpitCmd handles the "mgy cockpit" CLI command and subcommands.
func RunCockpitCmd(args []string) {
	if len(args) == 0 {
		runCockpitInteractiveWizard()
		return
	}

	switch args[0] {
	case "status", "info":
		runCockpitStatusCmd()
	case "token", "set-token":
		runCockpitTokenCmd(args[1:])
	case "auto-refresh", "autorefresh":
		runCockpitAutoRefreshCmd(args[1:])
	case "enable":
		runCockpitEnableCmd()
	case "restart":
		runCockpitRestartCmd()
	case "test":
		runCockpitTestCmd()
	case "remove", "disconnect", "disable", "uninstall":
		runCockpitRemoveCmd(args[1:])
	case "wizard", "config":
		runCockpitInteractiveWizard()
	case "help", "-h", "--help":
		runCockpitHelpCmd()
	default:
		i18n.CLIPrint(os.Stderr, i18n.CatKV("cli.cockpit.cli.unknown_subcommand_mgy_cockpit_p1", "p1", args[0]))
		runCockpitHelpCmd()
		os.Exit(1)
	}
}

func runCockpitHelpCmd() {
	writeCockpitHelp(os.Stdout)
}

func writeCockpitHelp(w io.Writer) {
	i18n.CLIPrint(w, i18n.Cat("cli.cockpit.cli.multigravity_mgy_cockpit_tools_integra"))
}

func runCockpitStatusCmd() {
	runCockpitStatusIO(os.Stdout, os.Stderr)
}

func runCockpitStatusIO(out, errOut io.Writer) {
	fmt.Fprintln(out, "================================================================================")
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.multi_account_backend_cockpit_tools_st"))
	fmt.Fprintln(out, "================================================================================")

	backendStatus := GetAccountBackendStatus()
	activeLabel := i18n.Cat("cli.cockpit.cli.not_active")
	if backendStatus.ActiveDisplayName != "" {
		activeLabel = backendStatus.ActiveDisplayName
	}
	i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli.account_switching_backend_mgy_account", "p1", backendStatus.Mode, "p2", activeLabel))
	cockpitInstLabel := i18n.Cat("cli.common.not_installed")
	if backendStatus.CockpitInstalled {
		cockpitInstLabel = i18n.Cat("cli.common.installed")
	}
	ptInstLabel := i18n.Cat("cli.common.not_installed")
	if backendStatus.PowerToolsInstalled {
		ptInstLabel = i18n.Cat("cli.common.installed")
	}
	i18n.CLIPrintln(out, i18n.CatKV("cli.cockpit.backend_install_row", "cockpit", cockpitInstLabel, "powertools", ptInstLabel))
	if backendStatus.Mode == AccountBackendModeAuto && backendStatus.CockpitInstalled && backendStatus.PowerToolsInstalled {
		i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.both_tools_detected_cockpit_tools_is_p"))
	}

	if backendStatus.Mode == AccountBackendModeNone {
		i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.multi_account_backend_integration_is_d"))
		i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.active_account_quota_is_read_directly"))
		if cockpitProcessChecker() {
			i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.cockpit_tools_desktop_process_running"))
		} else {
			i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.cockpit_tools_desktop_process_not_runn"))
		}
		i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.to_reconnect_later_run_mgy_cockpit_or"))
		fmt.Fprintln(out, "================================================================================")
		return
	}

	if backendStatus.Mode == AccountBackendModePowerTools || backendStatus.ActiveKind == BackendPowerTools {
		ptDir, ptErr := GetPowerToolsDataDir()
		if ptErr != nil {
			i18n.CLIPrint(errOut, i18n.CatKV("cli.cockpit.cli.failed_to_resolve_power_tools_data_dir", "p1", ptErr))
			return
		}
		i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli.power_tools_data_directory_p1", "p1", ptDir))
		state, sErr := loadPowerToolsAccountsState(ptDir)
		if sErr != nil || state == nil || len(state.Accounts) == 0 {
			i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli.no_valid_power_tools_account_list_foun", "p1", ptDir, "p2", sErr))
			i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.please_sign_in_and_save_multiple_accou"))
			return
		}
		switchableBackups := 0
		for _, acc := range state.Accounts {
			if acc.ID != state.ActiveID && acc.isSwitchableBackup() {
				switchableBackups++
			}
		}
		vaultOK := powerToolsVaultFactory().Supported()
		vaultLabel := i18n.Cat("cli.common.unavailable")
		if vaultOK {
			vaultLabel = i18n.Cat("cli.common.ready")
		}
		i18n.CLIPrintln(out, i18n.CatKV("cli.cockpit.powertools_loaded", "total", len(state.Accounts), "backups", switchableBackups, "vault", vaultLabel))
		if !vaultOK {
			i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.system_credential_store_is_unavailable"))
		} else {
			i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.power_tools_multi_account_backend_is_r"))
		}
		fmt.Fprintln(out, "================================================================================")
		return
	}

	dataDir, err := GetCockpitDataDir()
	if err != nil {
		i18n.CLIPrint(errOut, i18n.CatKV("cli.cockpit.cli.failed_to_resolve_cockpit_data_directo", "p1", err))
		return
	}
	i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli.data_directory_p1", "p1", dataDir))

	// 1. Process status
	isRunning := cockpitProcessChecker()
	var serverInfo *CockpitServerInfo
	if sInfo, sErr := ReadRawCockpitServerInfo(); sErr == nil {
		serverInfo = sInfo
	}

	cfg, _ := getCockpitConfig()
	reportPort := 18081
	reportEnabled := false
	reportToken := ""
	if cfg != nil {
		if cfg.ReportPort > 0 {
			reportPort = cfg.ReportPort
		}
		reportEnabled = cfg.ReportEnabled
		reportToken = cfg.ReportToken
	}

	headers := []string{
		i18n.Cat("cli.cockpit.tbl_hdr_component"),
		i18n.Cat("cli.cockpit.tbl_hdr_config"),
		i18n.Cat("cli.cockpit.tbl_hdr_health"),
	}
	var rows [][]string

	// Process row
	if isRunning {
		pidDesc := i18n.Cat("cli.cockpit.cli.running")
		if serverInfo != nil && serverInfo.PID > 0 {
			pidDesc = i18n.CatKV("cli.cockpit.cli.running_pid_p1", "p1", serverInfo.PID)
		}
		rows = append(rows, []string{
			i18n.Cat("cli.cockpit.tbl_row_process"),
			i18n.Cat("cli.cockpit.tbl_val_installed"),
			pidDesc,
		})
	} else {
		rows = append(rows, []string{
			i18n.Cat("cli.cockpit.tbl_row_process"),
			i18n.Cat("cli.cockpit.tbl_val_not_running"),
			i18n.Cat("cli.cockpit.tbl_val_not_running_hint"),
		})
	}

	// WebSocket row
	wsPort := 19528
	if serverInfo != nil && serverInfo.WsPort > 0 {
		wsPort = serverInfo.WsPort
	}
	wsListening := IsCockpitListening(wsPort, 400*time.Millisecond)
	wsAutoReady := wsListening && serverInfo != nil && serverInfo.AutomationVersion >= 1
	if wsAutoReady {
		rows = append(rows, []string{
			i18n.Cat("cli.cockpit.tbl_row_ws"),
			i18n.CatKV("cli.cockpit.tbl_val_ws_port_v", "port", wsPort, "ver", serverInfo.AutomationVersion),
			i18n.CatKV("cli.cockpit.tbl_val_ws_auto_ok", "port", wsPort),
		})
	} else if wsListening {
		rows = append(rows, []string{
			i18n.Cat("cli.cockpit.tbl_row_ws"),
			i18n.CatKV("cli.cockpit.tbl_val_ws_port", "port", wsPort),
			i18n.CatKV("cli.cockpit.tbl_val_ws_ok", "port", wsPort),
		})
	} else {
		rows = append(rows, []string{
			i18n.Cat("cli.cockpit.tbl_row_ws"),
			i18n.CatKV("cli.cockpit.tbl_val_ws_port", "port", wsPort),
			i18n.Cat("cli.cockpit.tbl_val_ws_down"),
		})
	}

	// Auto-refresh policy row
	autoRefreshVal, hasAutoRefresh := GetCockpitAutoRefreshMinutes()
	if hasAutoRefresh && autoRefreshVal <= 0 {
		rows = append(rows, []string{
			i18n.Cat("cli.cockpit.tbl_row_autorefresh"),
			i18n.CatKV("cli.cockpit.tbl_val_ar_off", "val", autoRefreshVal),
			i18n.Cat("cli.cockpit.tbl_val_ar_off_hint"),
		})
	} else if hasAutoRefresh {
		rows = append(rows, []string{
			i18n.Cat("cli.cockpit.tbl_row_autorefresh"),
			i18n.CatKV("cli.cockpit.tbl_val_ar_min", "val", autoRefreshVal),
			i18n.Cat("cli.cockpit.tbl_val_ar_min_hint"),
		})
	} else {
		rows = append(rows, []string{
			i18n.Cat("cli.cockpit.tbl_row_autorefresh"),
			i18n.Cat("cli.cockpit.tbl_val_ar_unset"),
			i18n.Cat("cli.cockpit.tbl_val_ar_unset_hint"),
		})
	}

	// HTTP Report service row
	reportListening := IsCockpitListening(reportPort, 400*time.Millisecond)
	var reportStatusStr string
	if reportEnabled {
		if reportListening {
			reportStatusStr = i18n.CatKV("cli.cockpit.cli.listening_on_port_p1", "p1", reportPort)
		} else {
			reportStatusStr = i18n.CatKV("cli.cockpit.cli.port_p1_not_listening_restart_cockpit", "p1", reportPort)
		}
	} else if wsAutoReady {
		reportStatusStr = i18n.Cat("cli.cockpit.cli.disabled_on_demand_refresh_already_wor")
	} else {
		reportStatusStr = i18n.CatKV("cli.cockpit.cli.disabled_report_enabled_false_port_p1", "p1", reportPort)
	}
	enabledDesc := i18n.Cat("cli.cockpit.cli.enabled")
	if !reportEnabled {
		enabledDesc = i18n.Cat("cli.cockpit.cli.disabled")
	}
	rows = append(rows, []string{
		i18n.Cat("cli.cockpit.tbl_row_report"),
		i18n.CatKV("cli.cockpit.tbl_val_report_cfg", "status", enabledDesc, "port", reportPort),
		reportStatusStr,
	})

	// Token row
	var tokenDesc string
	if reportToken == "" {
		tokenDesc = i18n.Cat("cli.cockpit.cli.not_configured_token_is_empty_endpoint")
	} else if reportToken == "change-this-token" {
		tokenDesc = i18n.Cat("cli.cockpit.cli.default_placeholder_change_this_token")
	} else {
		tokenDesc = i18n.CatKV("cli.cockpit.cli.dedicated_token_configured_p1", "p1", redactTokenDisplay(reportToken))
	}
	rows = append(rows, []string{
		i18n.Cat("cli.cockpit.tbl_row_token"),
		redactTokenDisplay(reportToken),
		tokenDesc,
	})

	i18n.FormatCLITable(out, headers, rows)
	fmt.Fprintln(out, "================================================================================")

	// Summary and actionable advice
	if hasAutoRefresh && autoRefreshVal > 0 {
		i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli.risk_reduction_tip_cockpit_tools_is_cu", "p1", autoRefreshVal))
		i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.run_mgy_cockpit_auto_refresh_off_or_mg"))
	}
	if wsAutoReady {
		i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.websocket_automation_is_ready_primary"))
	} else if !reportEnabled || reportToken == "" || reportToken == "change-this-token" || !reportListening {
		i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.diagnostics_next_steps"))
		if !reportEnabled {
			i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.http_report_service_is_currently_disab"))
			i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.run_mgy_cockpit_enable_to_enable_it_qu"))
		}
		if reportToken == "" || reportToken == "change-this-token" {
			i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.access_token_is_not_configured_or_stil"))
			i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.run_mgy_cockpit_token_g_to_generate_an"))
		}
		if reportEnabled && !reportListening {
			i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.http_report_service_is_enabled_but_the"))
			i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.run_mgy_cockpit_restart_to_restart_the"))
		}
		i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.or_simply_run_mgy_cockpit_to_launch_th"))
	} else {
		// Try verifying endpoint (verify Cockpit Tools owns the port before sending report_token)
		if err := verifyAndQueryReport(reportPort, reportToken); err == nil {
			i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.everything_looks_great_http_report_ser"))
		} else {
			i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli.http_report_service_returned_an_error", "p1", err))
			i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.please_verify_that_the_token_matches_t"))
		}
	}
	fmt.Fprintln(out, "================================================================================")
}

func redactTokenDisplay(t string) string {
	if t == "" {
		return i18n.Cat("cli.cockpit.cli.empty")
	}
	if t == "change-this-token" {
		return "change-this-token"
	}
	if len(t) <= 8 {
		return "********"
	}
	return t[:3] + "..." + t[len(t)-3:]
}

func runCockpitTokenCmd(args []string) {
	fs := flag.NewFlagSet("token", flag.ExitOnError)
	genFlag := fs.Bool("g", false, i18n.Cat("cli.cockpit.cli.auto_generate_a_32_character_secure_ra"))
	genLongFlag := fs.Bool("generate", false, i18n.Cat("cli.cockpit.cli.auto_generate_a_32_character_secure_ra"))
	restartFlag := fs.Bool("restart", true, i18n.Cat("cli.cockpit.cli.automatically_restart_cockpit_tools_af"))
	_ = fs.Parse(args)

	var token string
	if *genFlag || *genLongFlag {
		token = GenerateSecureToken()
		fmt.Print(i18n.SanitizeCLI(i18n.CatKV("cli.cockpit.cli.generated_secure_random_token_p1", "p1", token)))
	} else if len(fs.Args()) > 0 {
		token = strings.TrimSpace(fs.Args()[0])
	} else {
		// Prompt user interactively
		fmt.Print(i18n.SanitizeCLI(i18n.Cat("cli.cockpit.cli.enter_a_new_cockpit_access_token_type")))
		reader := bufio.NewReader(os.Stdin)
		input, _ := reader.ReadString('\n')
		input = strings.TrimSpace(input)
		if input == "g" || input == "gen" || input == "" {
			token = GenerateSecureToken()
			fmt.Print(i18n.SanitizeCLI(i18n.CatKV("cli.cockpit.cli.auto_generated_random_token_p1", "p1", token)))
		} else {
			token = input
		}
	}

	if token == "" {
		i18n.CLIPrintln(os.Stderr, i18n.Cat("cli.cockpit.cli.token_cannot_be_empty"))
		os.Exit(1)
	}

	cfg, _ := getCockpitConfig()
	port := 18081
	if cfg != nil && cfg.ReportPort > 0 {
		port = cfg.ReportPort
	}

	if err := SaveCockpitReportSettings(true, port, token); err != nil {
		i18n.CLIPrint(os.Stderr, i18n.CatKV("cli.cockpit.cli.failed_to_save_configuration_p1", "p1", err))
		os.Exit(1)
	}

	fmt.Println(i18n.SanitizeCLI(i18n.Cat("cli.cockpit.cli.saved_token_to_antigravity_cockpit_con")))
	ensureCockpitBackendReenabledIO(os.Stdout, os.Stderr)
	fmt.Print(i18n.SanitizeCLI(i18n.CatKV("cli.cockpit.cli.report_port_p1", "p1", port)))
	fmt.Print(i18n.SanitizeCLI(i18n.CatKV("cli.cockpit.cli.access_token_p1", "p1", redactTokenDisplay(token))))

	if *restartFlag && cockpitProcessChecker() {
		fmt.Println(i18n.SanitizeCLI(i18n.Cat("cli.cockpit.cli.restarting_cockpit_tools_automatically")))
		if err := RestartCockpitApp(); err != nil {
			i18n.CLIPrint(os.Stderr, i18n.CatKV("cli.cockpit.cli.failed_to_restart_app_p1_please_quit_a", "p1", err))
		} else {
			fmt.Println(i18n.SanitizeCLI(i18n.Cat("cli.cockpit.cli.waiting_for_service_port_to_become_rea")))
			if waitForPortListening(port, 6*time.Second) {
				fmt.Print(i18n.SanitizeCLI(i18n.CatKV("cli.cockpit.cli.cockpit_tools_restarted_port_p1_is_now", "p1", port)))
				if qErr := verifyAndQueryReport(port, token); qErr == nil {
					fmt.Println(i18n.SanitizeCLI(i18n.Cat("cli.cockpit.cli.http_report_connectivity_verified_http")))
				}
			} else {
				fmt.Println(i18n.SanitizeCLI(i18n.Cat("cli.cockpit.cli.app_restarted_if_the_port_is_not_liste")))
			}
		}
	} else {
		fmt.Println(i18n.SanitizeCLI(i18n.Cat("cli.cockpit.cli.tip_cockpit_tools_must_be_restarted_fo")))
	}
}

func runCockpitEnableCmd() {
	cfg, err := getCockpitConfig()
	if err != nil {
		i18n.CLIPrint(os.Stderr, i18n.CatKV("cli.cockpit.cli.failed_to_read_cockpit_configuration_p", "p1", err))
		os.Exit(1)
	}

	port := 18081
	if cfg.ReportPort > 0 {
		port = cfg.ReportPort
	}
	token := strings.TrimSpace(cfg.ReportToken)
	if token == "" || token == "change-this-token" {
		token = GenerateSecureToken()
		fmt.Print(i18n.SanitizeCLI(i18n.CatKV("cli.cockpit.cli.default_token_detected_auto_generated", "p1", token)))
	}

	if err := SaveCockpitReportSettings(true, port, token); err != nil {
		i18n.CLIPrint(os.Stderr, i18n.CatKV("cli.cockpit.cli.failed_to_enable_http_report_service_p", "p1", err))
		os.Exit(1)
	}

	fmt.Println(i18n.SanitizeCLI(i18n.Cat("cli.cockpit.cli.enabled_http_report_service_configurat")))
	ensureCockpitBackendReenabledIO(os.Stdout, os.Stderr)
	if cockpitProcessChecker() {
		fmt.Println(i18n.SanitizeCLI(i18n.Cat("cli.cockpit.cli.restarting_cockpit_tools_to_apply_the")))
		if err := RestartCockpitApp(); err == nil && waitForPortListening(port, 6*time.Second) {
			fmt.Print(i18n.SanitizeCLI(i18n.CatKV("cli.cockpit.cli.cockpit_tools_restarted_http_report_po", "p1", port)))
		} else {
			fmt.Println(i18n.SanitizeCLI(i18n.Cat("cli.cockpit.cli.tip_please_run_mgy_cockpit_restart_or")))
		}
	}
}

func runCockpitRestartCmd() {
	fmt.Println(i18n.SanitizeCLI(i18n.Cat("cli.cockpit.cli.restarting_cockpit_tools_desktop_app")))
	if err := RestartCockpitApp(); err != nil {
		i18n.CLIPrint(os.Stderr, i18n.CatKV("cli.cockpit.cli.restart_failed_p1", "p1", err))
		os.Exit(1)
	}

	cfg, _ := getCockpitConfig()
	port := 18081
	if cfg != nil && cfg.ReportPort > 0 {
		port = cfg.ReportPort
	}

	fmt.Print(i18n.SanitizeCLI(i18n.CatKV("cli.cockpit.cli.waiting_for_cockpit_tools_to_initializ", "p1", port)))
	if waitForPortListening(port, 7*time.Second) {
		fmt.Print(i18n.SanitizeCLI(i18n.CatKV("cli.cockpit.cli.cockpit_tools_started_port_p1_is_liste", "p1", port)))
		if cfg != nil && cfg.ReportToken != "" && cfg.ReportToken != "change-this-token" {
			if qErr := verifyAndQueryReport(port, cfg.ReportToken); qErr == nil {
				fmt.Println(i18n.SanitizeCLI(i18n.Cat("cli.cockpit.cli.http_report_service_connectivity_verif")))
			}
		}
	} else {
		fmt.Println(i18n.SanitizeCLI(i18n.Cat("cli.cockpit.cli.cockpit_tools_has_started_if_the_port")))
	}
}

func runCockpitTestCmd() {
	cfg, err := getCockpitConfig()
	if err != nil {
		i18n.CLIPrint(os.Stderr, i18n.CatKV("cli.cockpit.cli.failed_to_read_cockpit_configuration_p", "p1", err))
		os.Exit(1)
	}

	port := 18081
	if cfg.ReportPort > 0 {
		port = cfg.ReportPort
	}
	token := cfg.ReportToken
	if token == "" {
		i18n.CLIPrintln(os.Stderr, i18n.Cat("cli.cockpit.cli.token_is_not_configured_run_mgy_cockpi"))
		os.Exit(1)
	}

	fmt.Print(i18n.SanitizeCLI(i18n.CatKV("cli.cockpit.cli.testing_connection_http_127_0_0_1_p1_r", "p1", port, "p2", redactTokenDisplay(token))))
	start := time.Now()
	err = verifyAndQueryReport(port, token)
	if err != nil {
		i18n.CLIPrint(os.Stderr, i18n.CatKV("cli.cockpit.cli.test_failed_p1", "p1", err))
		if strings.Contains(err.Error(), "connection refused") || !IsCockpitListening(port, time.Second) {
			fmt.Println(i18n.SanitizeCLI(i18n.Cat("cli.cockpit.cli.cause_port_is_not_listening_if_you_upd")))
		} else if strings.Contains(err.Error(), "401") {
			fmt.Println(i18n.SanitizeCLI(i18n.Cat("cli.cockpit.cli.cause_token_authentication_failed_veri")))
		}
		os.Exit(1)
	}

	fmt.Print(i18n.SanitizeCLI(i18n.CatKV("cli.cockpit.cli.connection_succeeded_response_time_p1", "p1", time.Since(start).Round(time.Millisecond))))
	fmt.Println(i18n.SanitizeCLI(i18n.Cat("cli.cockpit.cli.mobile_clients_and_the_gateway_can_now")))
}

func parseAutoRefreshWizardInput(input string, current int, hasCurrent bool) (int, bool, error) {
	trimmed := strings.TrimSpace(strings.ToLower(input))
	switch trimmed {
	case "", "y", "yes", "off", "disable", "disabled", "-1":
		return -1, true, nil
	case "n", "no", "keep":
		if hasCurrent {
			return current, false, nil
		}
		return 0, false, nil
	default:
		v, err := strconv.Atoi(trimmed)
		if err != nil {
			return 0, false, fmt.Errorf(i18n.Cat("cli.cockpit.cli.invalid_input_q_enter_y_1_to_disable_n"), input)
		}
		if v <= 0 {
			return -1, true, nil
		}
		return v, true, nil
	}
}

func runCockpitAutoRefreshCmd(args []string) {
	fs := flag.NewFlagSet("auto-refresh", flag.ExitOnError)
	restartFlag := fs.Bool("restart", true, i18n.Cat("cli.cockpit.cli.automatically_restart_cockpit_tools_af"))
	_ = fs.Parse(args)

	raw := "-1"
	if len(fs.Args()) > 0 {
		raw = fs.Args()[0]
	}

	cur, hasCur := GetCockpitAutoRefreshMinutes()
	target, changed, err := parseAutoRefreshWizardInput(raw, cur, hasCur)
	if err != nil {
		fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		os.Exit(1)
	}
	if !changed {
		fmt.Print(i18n.SanitizeCLI(i18n.CatKV("cli.cockpit.cli.kept_current_setting_auto_refresh_minu", "p1", cur)))
		return
	}
	if err := SaveCockpitAutoRefreshMinutes(target); err != nil {
		i18n.CLIPrint(os.Stderr, i18n.CatKV("cli.cockpit.cli.failed_to_save_auto_refresh_setting_p1", "p1", err))
		os.Exit(1)
	}
	if target <= 0 {
		fmt.Println(i18n.SanitizeCLI(i18n.Cat("cli.cockpit.cli.disabled_cockpit_tools_background_auto")))
		fmt.Println(i18n.SanitizeCLI(i18n.Cat("cli.cockpit.cli.primary_account_quota_is_read_directly")))
		fmt.Println(i18n.SanitizeCLI(i18n.Cat("cli.cockpit.cli.backup_accounts_refresh_on_demand_when")))
	} else {
		fmt.Print(i18n.SanitizeCLI(i18n.CatKV("cli.cockpit.cli.set_cockpit_tools_auto_refresh_interva", "p1", target, "p2", target)))
	}

	if *restartFlag && cockpitProcessChecker() {
		fmt.Println(i18n.SanitizeCLI(i18n.Cat("cli.cockpit.cli.restarting_cockpit_tools_to_apply_chan")))
		if err := RestartCockpitApp(); err != nil {
			i18n.CLIPrint(os.Stderr, i18n.CatKV("cli.cockpit.cli.automatic_restart_failed_p1_please_res", "p1", err))
		} else {
			fmt.Println(i18n.SanitizeCLI(i18n.Cat("cli.cockpit.cli.cockpit_tools_restarted_new_settings_a")))
		}
	}
}

func runCockpitInteractiveWizard() {
	runCockpitInteractiveWizardIO(os.Stdin, os.Stdout, os.Stderr)
}

func runCockpitInteractiveWizardIO(in io.Reader, out, errOut io.Writer) {
	reader := bufio.NewReader(in)

	fmt.Fprintln(out, "================================================================================")
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.multigravity_cockpit_tools_interactive"))
	fmt.Fprintln(out, "================================================================================")
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.design_principle_mgy_reads_primary_acc"))
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.backup_accounts_are_refreshed_on_deman"))
	fmt.Fprintln(out, "================================================================================")

	// Step 0: inspect current environment
	cfg, _ := getCockpitConfig()
	currentPort := 18081
	currentEnabled := false
	currentToken := "change-this-token"
	currentAutoRefresh, hasAutoRefresh := GetCockpitAutoRefreshMinutes()
	if cfg != nil {
		if cfg.ReportPort > 0 {
			currentPort = cfg.ReportPort
		}
		currentEnabled = cfg.ReportEnabled
		if cfg.ReportToken != "" {
			currentToken = cfg.ReportToken
		}
	}

	isProcessRunning := cockpitProcessChecker()
	portListening := IsCockpitListening(currentPort, 300*time.Millisecond)
	serverInfo, _ := ReadRawCockpitServerInfo()

	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.current_detected_status"))
	procStatus := i18n.Cat("cli.cockpit.cli.not_running")
	if isProcessRunning {
		procStatus = i18n.Cat("cli.cockpit.cli.running_efbf68")
	}
	i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli.cockpit_tools_desktop_process_p1", "p1", procStatus))

	if serverInfo != nil && serverInfo.WsPort > 0 && IsCockpitListening(serverInfo.WsPort, 300*time.Millisecond) {
		if serverInfo.AutomationVersion >= 1 {
			i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli.websocket_automation_protocol_port_p1", "p1", serverInfo.WsPort, "p2", serverInfo.AutomationVersion))
		} else {
			i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli.websocket_service_port_p1", "p1", serverInfo.WsPort))
		}
	}

	if hasAutoRefresh && currentAutoRefresh <= 0 {
		i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli.antigravity_auto_refresh_disabled_p1", "p1", currentAutoRefresh))
	} else if hasAutoRefresh {
		i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli.antigravity_auto_refresh_every_p1_min_08f224", "p1", currentAutoRefresh))
	} else {
		i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.antigravity_auto_refresh_not_explicitl_3af702"))
	}

	enabledStatus := i18n.Cat("cli.cockpit.cli.disabled_report_enabled_false")
	if currentEnabled {
		enabledStatus = i18n.Cat("cli.cockpit.cli.enabled_b30d5d")
	}
	i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli.http_report_service_config_p1", "p1", enabledStatus))

	listenStatus := i18n.Cat("cli.cockpit.cli.not_listening")
	if portListening {
		listenStatus = i18n.Cat("cli.cockpit.cli.listening")
	}
	i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli.report_port_127_0_0_1_p1_p2", "p1", currentPort, "p2", listenStatus))

	tokenStatus := i18n.Cat("cli.cockpit.cli.default_placeholder_inactive")
	if currentToken != "" && currentToken != "change-this-token" {
		tokenStatus = i18n.CatKV("cli.cockpit.cli.configured_p1", "p1", redactTokenDisplay(currentToken))
	}
	i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli.current_access_token_p1", "p1", tokenStatus))
	fmt.Fprintln(out, "--------------------------------------------------------------------------------")

	// Step 1: Guide user to disable Cockpit Tools background auto-refresh (-1) by default
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.1_4_configure_cockpit_tools_background"))
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.recommended_to_disable_1_to_prevent_co"))
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.once_disabled_mgy_reads_primary_quota"))
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.press_enter_type_y_or_1_disable_auto_r"))
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.type_n_keep_current_setting_unchanged"))
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.type_a_positive_integer_e_g_30_set_a_c"))
	i18n.CLIPrint(out, i18n.Cat("cli.cockpit.cli.choose_or_enter_y"))
	autoRefreshInput, _ := reader.ReadString('\n')
	targetAutoRefresh, shouldUpdateAutoRefresh, arErr := parseAutoRefreshWizardInput(autoRefreshInput, currentAutoRefresh, hasAutoRefresh)
	if arErr != nil {
		i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli.p1_defaulting_to_1_auto_refresh_disabl", "p1", arErr))
		targetAutoRefresh = -1
		shouldUpdateAutoRefresh = true
	}

	// Step 2: Enable HTTP Report Service (legacy compatibility)
	i18n.CLIPrint(out, i18n.Cat("cli.cockpit.cli.2_4_enable_http_report_service_for_leg"))
	enableInput, _ := reader.ReadString('\n')
	enableInput = strings.TrimSpace(strings.ToLower(enableInput))
	targetEnabled := true
	if enableInput == "n" || enableInput == "no" {
		targetEnabled = false
	}

	// Step 3: Configure Port
	i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli.3_4_confirm_http_report_port_enter_to", "p1", currentPort))
	portInput, _ := reader.ReadString('\n')
	portInput = strings.TrimSpace(portInput)
	targetPort := currentPort
	if portInput != "" {
		if p, err := strconv.Atoi(portInput); err == nil && p > 0 && p < 65536 {
			targetPort = p
		} else {
			i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli.invalid_port_input_keeping_current_por", "p1", currentPort))
		}
	}

	// Step 4: Configure Token
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.4_4_configure_access_token"))
	if currentToken == "change-this-token" {
		i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.tip_current_token_is_still_the_default"))
	}
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.press_enter_keep_current_value"))
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.type_g_or_gen_auto_generate_a_32_chara"))
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.type_a_custom_password_string_use_as_t"))
	i18n.CLIPrint(out, i18n.Cat("cli.cockpit.cli.choose_or_enter"))
	tokenInput, _ := reader.ReadString('\n')
	tokenInput = strings.TrimSpace(tokenInput)

	targetToken := currentToken
	if tokenInput == "g" || tokenInput == "gen" {
		targetToken = GenerateSecureToken()
		i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli.generated_dedicated_secure_token_p1", "p1", targetToken))
	} else if tokenInput != "" {
		targetToken = tokenInput
		i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli.custom_token_configured_p1", "p1", redactTokenDisplay(targetToken)))
	} else if targetToken == "change-this-token" {
		// If user pressed enter on default token, prompt whether to auto-generate
		i18n.CLIPrint(out, i18n.Cat("cli.cockpit.cli.token_is_still_the_default_placeholder"))
		gConfirm, _ := reader.ReadString('\n')
		gConfirm = strings.TrimSpace(strings.ToLower(gConfirm))
		if gConfirm != "n" && gConfirm != "no" {
			targetToken = GenerateSecureToken()
			i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli.generated_dedicated_secure_token_p1", "p1", targetToken))
		}
	}

	// Save configuration
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.saving_configuration"))
	if err := SaveCockpitReportSettings(targetEnabled, targetPort, targetToken); err != nil {
		i18n.CLIPrint(errOut, i18n.CatKV("cli.cockpit.cli.failed_to_save_report_settings_p1", "p1", err))
		return
	}
	if shouldUpdateAutoRefresh {
		if err := SaveCockpitAutoRefreshMinutes(targetAutoRefresh); err != nil {
			i18n.CLIPrint(errOut, i18n.CatKV("cli.cockpit.cli.failed_to_save_auto_refresh_setting_p1", "p1", err))
			return
		}
		if targetAutoRefresh <= 0 {
			i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.disabled_cockpit_tools_background_auto"))
		} else {
			i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli.set_cockpit_tools_auto_refresh_interva_453ac1", "p1", targetAutoRefresh))
		}
	}
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.configuration_saved_to_antigravity_coc"))
	ensureCockpitBackendReenabledIO(out, errOut)
	fmt.Fprintln(out, "--------------------------------------------------------------------------------")

	// Restart application
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.important_cockpit_tools_must_be_restar"))
	i18n.CLIPrint(out, i18n.Cat("cli.cockpit.cli.restart_cockpit_tools_now_to_apply_the"))
	restartInput, _ := reader.ReadString('\n')
	restartInput = strings.TrimSpace(strings.ToLower(restartInput))

	if restartInput != "n" && restartInput != "no" {
		i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.gracefully_restarting_cockpit_tools_de"))
		if err := RestartCockpitApp(); err != nil {
			i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli.automatic_restart_failed_p1", "p1", err))
			i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.please_quit_cockpit_tools_completely_f"))
		} else {
			checkPort := targetPort
			if !targetEnabled {
				checkPort = 19528
				if serverInfo != nil && serverInfo.WsPort > 0 {
					checkPort = serverInfo.WsPort
				}
			}
			i18n.CLIPrint(out, i18n.Cat("cli.cockpit.cli.waiting_for_app_initialization_and_loc"))
			online := false
			for i := 0; i < 8; i++ {
				time.Sleep(600 * time.Millisecond)
				fmt.Fprint(out, ".")
				if IsCockpitListening(checkPort, 300*time.Millisecond) {
					online = true
					break
				}
			}
			fmt.Fprintln(out)

			if online {
				i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli.port_127_0_0_1_p1_is_up_and_accepting", "p1", checkPort))
				if targetEnabled {
					i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.verifying_http_report_connectivity"))
					if err := verifyAndQueryReport(targetPort, targetToken); err == nil {
						i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.http_report_endpoint_verified_http_200"))
					} else {
						i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli.connected_to_endpoint_query_response_p", "p1", err))
					}
				}
			} else {
				i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.app_relaunched_if_the_port_is_not_list"))
			}
		}
	} else {
		i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.restart_skipped_changes_are_saved_and"))
	}

	fmt.Fprintln(out, "================================================================================")
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.setup_complete_next_steps"))
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.start_the_gateway_mgy_or_mgy_run"))
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.check_cockpit_status_mgy_cockpit_statu"))
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli.show_mobile_pairing_qr_mgy_pair"))
	fmt.Fprintln(out, "================================================================================")
}

func verifyAndQueryReport(port int, token string) error {
	if !checkPortOwnerFn(port, FindCockpitPIDs()) {
		return fmt.Errorf("port %d is not owned by an active Cockpit Tools process", port)
	}
	return QueryReport(port, token)
}

func waitForPortListening(port int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if IsCockpitListening(port, 300*time.Millisecond) {
			return true
		}
		time.Sleep(300 * time.Millisecond)
	}
	return IsCockpitListening(port, 300*time.Millisecond)
}
