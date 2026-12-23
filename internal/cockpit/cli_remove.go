package cockpit

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
)

var (
	quitCockpitAppFn       = QuitCockpitApp
	cockpitPortListeningFn = IsCockpitListening
	cockpitRemoveGOOS      = func() string { return runtime.GOOS }
)

var cockpitRemoveEnvKeys = []string{
	"MULTIGRAVITY_ACCOUNT_BACKEND",
	"COCKPIT_REPORT_TOKEN",
	"COCKPIT_REPORT_PORT",
	"COCKPIT_DATA_DIR",
	"COCKPIT_TOOLS_DATA_DIR",
	"COCKPIT_LAZY_REFRESH_COOLDOWN_SEC",
}

func runCockpitRemoveCmd(args []string) {
	if err := runCockpitRemoveIO(args, os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		os.Exit(1)
	}
}

func readRawCockpitServerInfoFromDir(dataDir string) (*CockpitServerInfo, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, os.ErrNotExist
	}
	bytes, err := os.ReadFile(filepath.Join(dataDir, "server.json"))
	if err != nil {
		return nil, err
	}
	var info CockpitServerInfo
	if err := json.Unmarshal(bytes, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

type cockpitPortCheck struct {
	Port  int
	Label string
}

func buildCockpitVerifyPorts(wsPort, reportPort int) []cockpitPortCheck {
	var checks []cockpitPortCheck
	seen := make(map[int]bool)
	add := func(port int, label string) {
		if port <= 0 || seen[port] {
			return
		}
		seen[port] = true
		checks = append(checks, cockpitPortCheck{Port: port, Label: label})
	}
	if wsPort > 0 {
		add(wsPort, "WebSocket")
	}
	add(19528, "WebSocket")
	if reportPort > 0 {
		add(reportPort, i18n.Cat("cli.cockpit.port_label_http_report"))
	}
	add(18081, i18n.Cat("cli.cockpit.port_label_http_report"))
	return checks
}

func findExternalCockpitShellEnvVars(envFileValues map[string]string) []string {
	keysToCheck := append([]string{"MGY_ACCOUNT_BACKEND"}, cockpitRemoveEnvKeys...)
	var external []string
	for _, k := range keysToCheck {
		procVal := strings.TrimSpace(os.Getenv(k))
		if procVal == "" {
			continue
		}
		fileVal, inFile := envFileValues[k]
		if !inFile || strings.TrimSpace(fileVal) != procVal {
			external = append(external, k)
		}
	}
	return external
}

func runCockpitRemoveIO(args []string, in io.Reader, out, errOut io.Writer) error {
	fs := flag.NewFlagSet("remove", flag.ContinueOnError)
	fs.SetOutput(errOut)
	dryRunFlag := fs.Bool("dry-run", false, i18n.Cat("cli.cockpit.cli_remove.preview_actions_without_modifying_any"))
	yesFlag := fs.Bool("yes", false, i18n.Cat("cli.cockpit.cli_remove.skip_interactive_confirmation_prompts"))
	yesShortFlag := fs.Bool("y", false, i18n.Cat("cli.cockpit.cli_remove.skip_interactive_confirmation_prompts_7a8013"))
	keepRunningFlag := fs.Bool("keep-running", false, i18n.Cat("cli.cockpit.cli_remove.disconnect_integration_without_stoppin"))
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}

	dryRun := *dryRunFlag
	autoYes := *yesFlag || *yesShortFlag
	keepRunning := *keepRunningFlag
	reader := bufio.NewReader(in)

	// Step 0: Strictly read-only inspection (never creates directories or symlinks)
	envPath, envValues, envReadErr := config.ReadActiveEnvValues()
	if envReadErr != nil {
		return fmt.Errorf(i18n.Cat("cli.cockpit.cli_remove.failed_to_read_env_file_s_w"), envPath, envReadErr)
	}
	var envKeysPresent []string
	for _, k := range cockpitRemoveEnvKeys {
		if _, ok := envValues[k]; ok {
			envKeysPresent = append(envKeysPresent, k)
		}
	}
	externalShellVars := findExternalCockpitShellEnvVars(envValues)

	dataDir, dataDirExists, _ := peekCockpitDataDir()
	existingDirs := detectExistingCockpitDirs()
	var serverInfo *CockpitServerInfo
	if dataDirExists {
		if sInfo, sErr := readRawCockpitServerInfoFromDir(dataDir); sErr == nil {
			serverInfo = sInfo
		}
	}

	previewReset, previewErr := ResetCockpitIntegrationSettings(true)
	wsPort := 0
	if serverInfo != nil && serverInfo.WsPort > 0 {
		wsPort = serverInfo.WsPort
	}
	reportPort := 0
	if previewReset != nil && previewReset.ReportPort > 0 {
		reportPort = previewReset.ReportPort
	}
	verifyPorts := buildCockpitVerifyPorts(wsPort, reportPort)

	isRunning := cockpitProcessChecker()
	ptInstalled := isPowerToolsInstalled()

	fmt.Fprintln(out, "================================================================================")
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.multigravity_mgy_disconnect_cockpit_to"))
	fmt.Fprintln(out, "================================================================================")
	if dryRun {
		i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.dry_run_dry_run_previewing_planned_act"))
		fmt.Fprintln(out)
	}

	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.planned_safe_disconnect_actions"))
	i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli_remove.1_write_mgy_account_backend_none_to_p1", "p1", envPath))
	if len(envKeysPresent) > 0 {
		i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli_remove.and_remove_legacy_cockpit_overrides_p1", "p1", strings.Join(envKeysPresent, ", ")))
	}
	fmt.Fprintln(out)

	if previewErr != nil {
		i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli_remove.2_could_not_parse_cockpit_config_json", "p1", previewErr))
	} else if previewReset != nil && previewReset.ConfigFound && previewReset.Changed {
		i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli_remove.2_revert_only_mgy_managed_fields_in_p1", "p1", previewReset.ConfigPath, "p2", strings.Join(previewReset.ChangedFields, ", ")))
	} else if previewReset != nil && previewReset.ConfigFound {
		i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli_remove.2_p1_already_clean_no_mgy_managed_fiel", "p1", previewReset.ConfigPath))
	} else {
		i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.2_no_cockpit_tools_config_json_found_s"))
	}

	if isRunning {
		if keepRunning {
			i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.3_cockpit_tools_is_running_will_keep_r"))
		} else {
			i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.3_cockpit_tools_is_running_will_offer"))
		}
	} else {
		i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.3_cockpit_tools_is_not_currently_runni"))
	}

	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.4_safety_boundary_encrypted_account_da"))
	fmt.Fprintln(out, "--------------------------------------------------------------------------------")

	if dryRun {
		i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.current_port_status"))
		writeCockpitPortVerification(out, verifyPorts)
		writeCockpitManualUninstallGuidance(out, existingDirs)
		i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.dry_run_complete_no_files_were_modifie"))
		fmt.Fprintln(out, "================================================================================")
		return nil
	}

	targetBackendMode := string(AccountBackendModeNone)
	if !autoYes {
		if ptInstalled {
			i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.power_tools_multi_account_data_was_als"))
			i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.1_disable_multi_account_backend_comple"))
			i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.2_switch_backend_to_power_tools_mgy_ac"))
			i18n.CLIPrint(out, i18n.Cat("cli.cockpit.cli_remove.choose_1_2"))
			choice, _ := reader.ReadString('\n')
			choice = strings.TrimSpace(strings.ToLower(choice))
			if choice == "2" || choice == "powertools" {
				targetBackendMode = string(AccountBackendModePowerTools)
			}
		}

		i18n.CLIPrint(out, i18n.Cat("cli.cockpit.cli_remove.proceed_with_disconnecting_cockpit_too"))
		confirm, _ := reader.ReadString('\n')
		confirm = strings.TrimSpace(strings.ToLower(confirm))
		if confirm == "n" || confirm == "no" {
			i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.cancelled_no_changes_were_made"))
			return nil
		}
	}

	// Step 1: Remove legacy Cockpit overrides from .env and persist MGY_ACCOUNT_BACKEND
	_, removedEnvKeys, err := config.RemoveEnvVariables(cockpitRemoveEnvKeys)
	if err != nil {
		return fmt.Errorf(i18n.Cat("cli.cockpit.cli_remove.failed_to_clean_s_w"), envPath, err)
	}
	updatedEnvPath, err := config.UpdateEnvVariables(map[string]string{
		"MGY_ACCOUNT_BACKEND": targetBackendMode,
	})
	if err != nil {
		return fmt.Errorf(i18n.Cat("cli.cockpit.cli_remove.failed_to_update_s_w"), envPath, err)
	}
	i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli_remove.saved_mgy_account_backend_p1_to_p2", "p1", targetBackendMode, "p2", updatedEnvPath))
	if len(removedEnvKeys) > 0 {
		i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli_remove.removed_cockpit_overrides_from_env_p1", "p1", strings.Join(removedEnvKeys, ", ")))
	}

	// Step 2: Revert only mgy-managed fields in Cockpit Tools' config.json (if present)
	if previewErr != nil {
		i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli_remove.skipped_cockpit_config_json_revert_par", "p1", previewErr))
	} else {
		resetRes, rErr := ResetCockpitIntegrationSettings(false)
		if rErr != nil {
			i18n.CLIPrint(errOut, i18n.CatKV("cli.cockpit.cli_remove.failed_to_revert_cockpit_config_json_p", "p1", rErr))
		} else if resetRes != nil && resetRes.ConfigFound {
			if resetRes.Changed {
				i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli_remove.safely_reverted_mgy_managed_fields_in", "p1", resetRes.ConfigPath, "p2", strings.Join(resetRes.ChangedFields, ", ")))
				if resetRes.BackupPath != "" {
					i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli_remove.previous_config_backed_up_to_p1", "p1", resetRes.BackupPath))
				}
			} else {
				i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli_remove.no_changes_needed_in_p1_mgy_managed_fi", "p1", resetRes.ConfigPath))
			}
			if resetRes.HasAutoRefresh {
				i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli_remove.kept_auto_refresh_minutes_p1_unchanged", "p1", resetRes.AutoRefreshMinutes))
			}
		}
	}

	// Step 3: Optionally stop the running Cockpit Tools desktop process
	stoppedProcess := false
	keptProcessRunning := false
	if isRunning {
		if keepRunning {
			keptProcessRunning = true
		} else {
			shouldStop := true
			if !autoYes {
				i18n.CLIPrint(out, i18n.Cat("cli.cockpit.cli_remove.cockpit_tools_is_currently_running_sto"))
				stopInput, _ := reader.ReadString('\n')
				stopInput = strings.TrimSpace(strings.ToLower(stopInput))
				if stopInput == "n" || stopInput == "no" {
					shouldStop = false
				}
			}
			if shouldStop {
				i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.stopping_cockpit_tools_desktop_process"))
				if qErr := quitCockpitAppFn(); qErr != nil {
					i18n.CLIPrint(errOut, i18n.CatKV("cli.cockpit.cli_remove.could_not_fully_stop_cockpit_tools_p1", "p1", qErr))
				} else {
					stoppedProcess = true
					i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.cockpit_tools_process_stopped"))
				}
			} else {
				keptProcessRunning = true
			}
		}
	}

	// Step 4: Cache invalidation & live verification
	InvalidatePortCache()
	invalidateCockpitConfigCache()

	fmt.Fprintln(out, "--------------------------------------------------------------------------------")
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.post_disconnect_verification"))
	stillRunning := cockpitProcessChecker()
	if stillRunning {
		if keptProcessRunning {
			i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.cockpit_tools_process_kept_running_as"))
		} else {
			i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.cockpit_tools_process_still_detected_a"))
		}
	} else if stoppedProcess {
		i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.cockpit_tools_process_stopped_80e0de"))
	} else {
		i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.cockpit_tools_process_not_running"))
	}
	writeCockpitPortVerification(out, verifyPorts)

	if len(externalShellVars) > 0 {
		i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli_remove.detected_externally_exported_shell_var", "p1", strings.Join(externalShellVars, ", ")))
	}

	// Step 5: Gateway restart reminder, reconnect hint, and OS-specific manual uninstall guidance
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.next_steps"))
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.if_the_mgy_gateway_is_currently_runnin"))
	if targetBackendMode == string(AccountBackendModeNone) {
		i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.mgy_will_now_read_active_account_quota"))
		if ptInstalled && autoYes {
			i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.power_tools_was_also_detected_set_mgy"))
		}
	}
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.to_reconnect_cockpit_tools_later_simpl"))

	writeCockpitManualUninstallGuidance(out, existingDirs)
	fmt.Fprintln(out, "================================================================================")
	return nil
}

func writeCockpitPortVerification(out io.Writer, checks []cockpitPortCheck) {
	for _, c := range checks {
		if cockpitPortListeningFn(c.Port, 300*time.Millisecond) {
			i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli_remove.port_127_0_0_1_p1_p2_still_listening", "p1", c.Port, "p2", c.Label))
		} else {
			i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli_remove.port_127_0_0_1_p1_p2_not_listening", "p1", c.Port, "p2", c.Label))
		}
	}
}

func writeCockpitManualUninstallGuidance(out io.Writer, existingDirs []CockpitDirEntry) {
	i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.optional_manually_uninstall_third_part"))
	switch cockpitRemoveGOOS() {
	case "windows":
		i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.uninstall_app_open_windows_settings_ap"))
	case "darwin":
		i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.uninstall_app_move_applications_cockpi"))
	default:
		i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.uninstall_app_uninstall_cockpit_tools"))
	}
	if len(existingDirs) > 0 {
		i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.detected_local_cockpit_tools_data_path"))
		for _, entry := range existingDirs {
			if entry.IsSymlink && entry.Target != "" {
				i18n.CLIPrintln(out, fmt.Sprintf("     - %s %s", i18n.LRI(entry.Path), i18n.CatKV("cli.cockpit.symlink_target", "target", i18n.LRI(entry.Target))))
			} else if entry.IsSymlink {
				i18n.CLIPrintln(out, fmt.Sprintf("     - %s %s", i18n.LRI(entry.Path), i18n.Cat("cli.cockpit.symlink_only")))
			} else {
				fmt.Fprintf(out, "     - %s\n", i18n.LRI(entry.Path))
			}
		}
	}
}

// ensureCockpitBackendReenabledIO clears MGY_ACCOUNT_BACKEND=none in ~/.multigravity/.env
// when a user explicitly runs a Cockpit setup/enable/token command after previously removing it.
func ensureCockpitBackendReenabledIO(out, errOut io.Writer) {
	if !IsAccountBackendDisabled() {
		return
	}
	envPath, envValues, err := config.ReadActiveEnvValues()
	if err != nil {
		i18n.CLIPrint(errOut, i18n.CatKV("cli.cockpit.cli_remove.mgy_account_backend_is_currently_disab", "p1", envPath, "p2", err))
		return
	}

	var keysToClear []string
	for _, k := range []string{"MGY_ACCOUNT_BACKEND", "MULTIGRAVITY_ACCOUNT_BACKEND"} {
		if v, ok := envValues[k]; ok {
			norm := strings.ToLower(strings.TrimSpace(v))
			if norm == "none" || norm == "off" || norm == "disabled" || norm == "disable" || norm == "false" {
				keysToClear = append(keysToClear, k)
			}
		}
	}

	if len(keysToClear) > 0 {
		if _, removed, rErr := config.RemoveEnvVariables(keysToClear); rErr != nil {
			i18n.CLIPrint(errOut, i18n.CatKV("cli.cockpit.cli_remove.failed_to_clear_mgy_account_backend_no", "p1", envPath, "p2", rErr))
			return
		} else if len(removed) > 0 {
			i18n.CLIPrint(out, i18n.CatKV("cli.cockpit.cli_remove.cleared_previous_disconnect_override_p", "p1", strings.Join(removed, ", "), "p2", envPath))
		}
	}

	if IsAccountBackendDisabled() {
		i18n.CLIPrintln(out, i18n.Cat("cli.cockpit.cli_remove.mgy_account_backend_none_is_still_set"))
	}
}
