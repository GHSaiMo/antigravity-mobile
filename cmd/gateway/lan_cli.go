package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
)

// runLanCmd handles the interactive or direct CLI command to inspect and configure LAN trust policy.
func runLanCmd(args []string) {
	if len(args) == 0 {
		runLanInteractiveWizard()
		return
	}

	switch strings.ToLower(args[0]) {
	case "status", "info", "get":
		runLanStatus()
	case "trust", "enable", "on", "1":
		applyLanPolicy(true)
	case "pair", "disable", "off", "0":
		applyLanPolicy(false)
	case "help", "-h", "--help":
		runLanHelp()
	default:
		fmt.Fprint(os.Stderr, i18n.CatKV("gateway.lan_cli.unknown_argument_p1", "p1", args[0]))
		runLanHelp()
		os.Exit(1)
	}
}

func runLanInteractiveWizard() {
	currentTrust := config.GetTrustLAN()
	netAddrs := auth.DetectNetworkAddresses()
	lanIP := netAddrs.LANIPv4
	if lanIP == "" {
		lanIP = i18n.Cat("gateway.lan_cli.not_detected_check_lan_connection")
	}

	fmt.Println()
	fmt.Println(i18n.Cat("gateway.lan_cli.multigravity_lan_pairing_security_po"))
	fmt.Println("--------------------------------------------------")
	fmt.Print(i18n.CatKV("gateway.lan_cli.current_lan_ip_p1", "p1", lanIP))
	if currentTrust {
		fmt.Println(i18n.Cat("gateway.lan_cli.current_policy_lan_trusted_without_p"))
	} else {
		fmt.Println(i18n.Cat("gateway.lan_cli.current_policy_lan_standard_pairing"))
	}
	fmt.Println("--------------------------------------------------")
	fmt.Println(i18n.Cat("gateway.lan_cli.select_lan_access_security_policy"))
	fmt.Println(i18n.Cat("gateway.lan_cli.1_trust_lan_without_pairing_trust_la"))
	fmt.Println(i18n.Cat("gateway.lan_cli.2_lan_standard_pairing_standard_pair"))
	fmt.Println(i18n.Cat("gateway.lan_cli.q_quit_keep_current_configuration"))
	fmt.Print(i18n.Cat("gateway.lan_cli.enter_choice_1_2_q"))

	reader := bufio.NewReader(os.Stdin)
	input, _ := reader.ReadString('\n')
	input = strings.TrimSpace(input)

	switch input {
	case "1":
		applyLanPolicy(true)
	case "2":
		applyLanPolicy(false)
	case "q", "Q", "exit", "":
		fmt.Println(i18n.Cat("gateway.lan_cli.operation_cancelled_configuration_un"))
	default:
		fmt.Println(i18n.Cat("gateway.lan_cli.invalid_choice_exited"))
	}
}

func applyLanPolicy(trust bool) {
	val := "0"
	desc := i18n.Cat("gateway.lan_cli.lan_standard_pairing_pairing_code_re")
	if trust {
		val = "1"
		desc = i18n.Cat("gateway.lan_cli.trust_lan_without_pairing_no_pairing")
	}

	path, err := config.UpdateEnvVariables(map[string]string{
		"MULTIGRAVITY_TRUST_LAN": val,
	})
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.CatKV("gateway.lan_cli.failed_to_save_configuration_p1", "p1", err))
		return
	}

	fmt.Print(i18n.CatKV("gateway.lan_cli.successfully_updated_lan_policy_to_p", "p1", desc))
	fmt.Print(i18n.CatKV("gateway.lan_cli.config_file_p1", "p1", path))
	fmt.Println(i18n.Cat("gateway.lan_cli.tip_next_launch_of_mgy_will_use_this"))
}

func runLanStatus() {
	currentTrust := config.GetTrustLAN()
	netAddrs := auth.DetectNetworkAddresses()
	lanIP := netAddrs.LANIPv4
	if lanIP == "" {
		lanIP = "-"
	}

	fmt.Println()
	fmt.Println(i18n.Cat("gateway.lan_cli.multigravity_lan_security_policy_sta"))
	fmt.Println("--------------------------------------------------")
	fmt.Print(i18n.CatKV("gateway.lan_cli.lan_ip_p1", "p1", lanIP))
	if currentTrust {
		fmt.Println(i18n.Cat("gateway.lan_cli.pairing_mode_trusted_without_pairing"))
		fmt.Println(i18n.Cat("gateway.lan_cli.description_any_client_in_the_lan_ca"))
	} else {
		fmt.Println(i18n.Cat("gateway.lan_cli.pairing_mode_standard_pairing_multig"))
		fmt.Println(i18n.Cat("gateway.lan_cli.description_lan_devices_must_run_mgy"))
	}
	fmt.Println("--------------------------------------------------")
	fmt.Println(i18n.Cat("gateway.lan_cli.switch_policy_run_mgy_lan_to_switch"))
	fmt.Println()
}

func runLanHelp() {
	i18n.CLIPrint(os.Stdout, i18n.Cat("cli.help.lan"))
}
