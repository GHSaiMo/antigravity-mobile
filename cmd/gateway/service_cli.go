package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/service"
)

func runServiceCmd(args []string, opts globalCLIOptions) {
	if len(args) > 0 {
		subPeek := strings.ToLower(strings.TrimSpace(args[0]))
		if subPeek == "help" || subPeek == "-h" || subPeek == "--help" {
			runServiceHelp()
			return
		}
	}
	if profile := config.ActiveProfile(); profile != "" {
		msg := fmt.Sprintf("OS background service management does not support --profile (%q) yet; run profile gateways directly or manage the default service without --profile", profile)
		if opts.JSON {
			_ = writeCLIJSONError(os.Stdout, inferCommandName(append([]string{"service"}, args...)), cliErrInvalidArgs, msg, nil, nil)
		} else {
			fmt.Fprintf(os.Stderr, "❌ %s\n", msg)
		}
		os.Exit(1)
	}
	if len(args) == 0 {
		runServiceStatus(nil)
		return
	}

	sub := strings.ToLower(strings.TrimSpace(args[0]))
	rest := args[1:]
	switch sub {
	case "install", "enable":
		runServiceInstall(rest)
	case "uninstall", "remove", "disable":
		runServiceUninstall(rest, opts)
	case "start":
		runServiceAction(sub, rest)
	case "stop":
		runServiceAction(sub, rest)
	case "restart":
		runServiceAction(sub, rest)
	case "status", "info":
		runServiceStatus(rest)
	case "logs", "log":
		runServiceLogs(rest)
	case "help", "-h", "--help":
		runServiceHelp()
	default:
		fmt.Fprint(os.Stderr, i18n.CatKV("gateway.service_cli.unknown_service_subcommand_p1", "p1", args[0]))
		runServiceHelp()
		os.Exit(1)
	}
}

func newServiceManagerOrExit() service.Manager {
	mgr, err := service.NewManager()
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.CatKV("gateway.service_cli.native_background_service_management", "p1", err))
		os.Exit(1)
	}
	return mgr
}

func printServiceError(action string, err error) {
	if errors.Is(err, service.ErrNotInstalled) {
		fmt.Fprintln(os.Stderr, i18n.Cat("gateway.service_cli.multigravity_background_service_is_n"))
		os.Exit(1)
	}
	if errors.Is(err, service.ErrElevationRequired) {
		fmt.Fprintln(os.Stderr, i18n.Cat("gateway.service_cli.administrator_privileges_required_to"))
		fmt.Fprintln(os.Stderr, i18n.Cat("gateway.service_cli.open_powershell_as_administrator_or"))
		fmt.Fprintf(os.Stderr, "   Start-Process powershell -Verb RunAs -ArgumentList \"-NoExit\",\"-Command\",\"mgy service %s\"\n", action)
		os.Exit(1)
	}
	fmt.Fprint(os.Stderr, i18n.CatKV("gateway.service_cli.failed_to_run_mgy_service_p1_p2", "p1", action, "p2", err))
	os.Exit(1)
}

func runServiceInstall(args []string) {
	fs := flag.NewFlagSet("service install", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = runServiceHelp

	modeFlag := fs.String("mode", "run", i18n.Cat("gateway.service_cli.gateway_mode_run_hub_node"))
	portFlag := fs.Int("port", 0, i18n.Cat("gateway.service_cli.fixed_listen_port_default_0_read_dyn"))
	hostFlag := fs.String("host", "", i18n.Cat("gateway.service_cli.fixed_bind_host_default_empty_read_d"))
	ipv6Flag := fs.Bool("ipv6", false, i18n.Cat("gateway.service_cli.enable_ipv4_ipv6_dual_stack_listenin"))
	headlessFlag := fs.Bool("headless", false, i18n.Cat("gateway.service_cli.headless_hub_mode_only_for_mode_hub"))
	nameFlag := fs.String("name", "", i18n.Cat("gateway.service_cli.hub_or_node_display_name"))
	hubURLFlag := fs.String("hub", "", i18n.Cat("gateway.service_cli.target_hub_url_for_node_mode"))
	noDiscFlag := fs.Bool("no-discovery", false, i18n.Cat("gateway.service_cli.disable_lan_udp_auto_discovery"))
	logonOnlyFlag := fs.Bool("logon-only", false, i18n.Cat("gateway.service_cli.windows_only_run_silently_on_user_lo"))
	s4uFlag := fs.Bool("s4u", false, i18n.Cat("gateway.service_cli.windows_only_s4u_pre_logon"))
	noStartFlag := fs.Bool("no-start", false, i18n.Cat("gateway.service_cli.register_auto_start_without_starting"))
	binaryFlag := fs.String("binary", "", i18n.Cat("gateway.service_cli.custom_path_to_mgy_binary_defaults_t"))

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return
		}
		os.Exit(1)
	}

	binPath, err := service.ResolveBinaryPath(*binaryFlag)
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.CatKV("gateway.service_cli.failed_to_locate_mgy_binary_p1", "p1", err))
		os.Exit(1)
	}

	mgr := newServiceManagerOrExit()
	dataDir := config.GetDataDir()
	cfg := service.InstallConfig{
		BinaryPath:       binPath,
		DataDir:          dataDir,
		LogPath:          service.DefaultLogPath(dataDir),
		Mode:             *modeFlag,
		Port:             *portFlag,
		Host:             strings.TrimSpace(*hostFlag),
		EnableIPv6:       *ipv6Flag,
		Headless:         *headlessFlag,
		Name:             strings.TrimSpace(*nameFlag),
		HubURL:           strings.TrimSpace(*hubURLFlag),
		NoDiscovery:      *noDiscFlag,
		WindowsLogonOnly: *logonOnlyFlag,
		WindowsBootS4U:   *s4uFlag,
		NoStart:          *noStartFlag,
		ExplicitDataDir:  strings.TrimSpace(os.Getenv("MULTIGRAVITY_DATA_DIR")) != "",
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	res, err := mgr.Install(ctx, cfg)
	if err != nil {
		printServiceError("install", err)
	}

	fmt.Println()
	fmt.Println(i18n.Cat("gateway.service_cli.multigravity_mgy_auto_start_backgrou"))
	fmt.Println("--------------------------------------------------")
	fmt.Printf("  %-14s %s\n", i18n.Cat("gateway.service_cli.backend"), res.Backend)
	fmt.Printf("  %-14s %s\n", i18n.Cat("gateway.service_cli.service"), res.Name)
	fmt.Printf("  %-14s %s\n", i18n.Cat("gateway.service_cli.config"), res.ConfigPath)
	fmt.Printf("  %-14s %s\n", i18n.Cat("gateway.service_cli.binary"), res.BinaryPath)
	fmt.Printf("  %-14s %s\n", i18n.Cat("gateway.service_cli.args"), strings.Join(res.Args, " "))
	fmt.Printf("  %-14s %s\n", i18n.Cat("gateway.service_cli.log_file"), res.LogPath)
	if res.Note != "" {
		fmt.Printf("  %-14s %s\n", i18n.Cat("gateway.service_cli.note"), res.Note)
	}
	fmt.Println("--------------------------------------------------")

	if res.Started {
		probePort := *portFlag
		if probePort <= 0 {
			probePort = defaultPort()
		}
		healthy := waitForGatewayHealth(probePort, 3*time.Second)
		if healthy {
			fmt.Print(i18n.CatKV("gateway.service_cli.background_gateway_is_running_and_he", "p1", probePort))
			urlInfo := resolveCurrentGatewayAccessURLs(probePort)
			if pubURL, isPortal := urlInfo.PrimaryPublicURL(); pubURL != "" {
				if isPortal {
					fmt.Print(i18n.CatKV("gateway.service_cli.fixed_web_url_p1_pc_desktop_mobile_p", "p1", pubURL))
				} else {
					fmt.Print(i18n.CatKV("gateway.service_cli.web_access_url_p1", "p1", pubURL))
				}
			} else if urlInfo.LANURL != "" {
				fmt.Print(i18n.CatKV("gateway.service_cli.lan_web_url_p1", "p1", urlInfo.LANURL))
			}
		} else {
			fmt.Println(i18n.Cat("gateway.service_cli.background_start_triggered_run_mgy_s"))
		}
	}

	fmt.Println(i18n.Cat("gateway.service_cli.quick_tips_mgy_url_web_urls_mgy_pair"))
	fmt.Println()
}

type cliServiceUninstallData struct {
	Backend      string `json:"backend"`
	Name         string `json:"name"`
	Removed      bool   `json:"removed"`
	WasInstalled bool   `json:"was_installed"`
}

type serviceUninstallDeps struct {
	stdout     io.Writer
	stderr     io.Writer
	newManager func() (service.Manager, error)
}

func runServiceUninstall(args []string, opts globalCLIOptions) {
	code := executeServiceUninstall(args, opts, serviceUninstallDeps{
		stdout:     os.Stdout,
		stderr:     os.Stderr,
		newManager: service.NewManager,
	})
	if code != 0 {
		os.Exit(code)
	}
}

func executeServiceUninstall(args []string, opts globalCLIOptions, deps serviceUninstallDeps) int {
	if !opts.JSON && hasHelpArg(args) {
		runServiceHelp()
		return 0
	}
	if len(args) > 0 {
		msg := fmt.Sprintf("unexpected arguments for service uninstall: %s", strings.Join(args, " "))
		if opts.JSON {
			_ = writeCLIJSONError(deps.stdout, "service uninstall", cliErrInvalidArgs, msg, nil, nil)
		} else {
			_, _ = fmt.Fprintf(deps.stderr, "❌ %s\n", msg)
		}
		return 1
	}

	newMgr := deps.newManager
	if newMgr == nil {
		newMgr = service.NewManager
	}
	mgr, err := newMgr()
	if err != nil {
		if opts.JSON {
			_ = writeCLIJSONError(deps.stdout, "service uninstall", cliErrInternalError, err.Error(), nil, map[string]any{
				"backend": "unsupported",
			})
			return 1
		}
		fmt.Fprint(deps.stderr, i18n.CatKV("gateway.service_cli.native_background_service_management", "p1", err))
		return 1
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	removed, err := mgr.Uninstall(ctx)
	if err != nil {
		if opts.JSON {
			errCode := cliErrInternalError
			if errors.Is(err, service.ErrElevationRequired) {
				errCode = cliErrElevationRequired
			}
			_ = writeCLIJSONError(deps.stdout, "service uninstall", errCode, err.Error(), nil, map[string]any{
				"backend": normalizeServiceBackend(mgr.BackendName()),
				"name":    mgr.ServiceName(),
			})
			return 1
		}
		printServiceError("uninstall", err)
		return 1
	}

	if opts.JSON {
		if err := writeCLIJSONOK(deps.stdout, "service uninstall", cliServiceUninstallData{
			Backend:      normalizeServiceBackend(mgr.BackendName()),
			Name:         mgr.ServiceName(),
			Removed:      removed,
			WasInstalled: removed,
		}); err != nil {
			return 1
		}
		return 0
	}

	if !removed {
		_, _ = fmt.Fprintln(deps.stdout, i18n.Cat("gateway.service_cli.multigravity_background_service_is_n_1b3049"))
		return 0
	}
	_, _ = fmt.Fprint(deps.stdout, i18n.CatKV("gateway.service_cli.stopped_and_removed_background_servi", "p1", mgr.BackendName(), "p2", mgr.ServiceName()))
	return 0
}

func serviceActionTimeout(action string) time.Duration {
	if strings.EqualFold(strings.TrimSpace(action), "restart") {
		return 35 * time.Second
	}
	return 20 * time.Second
}

func runServiceAction(action string, args []string) {
	if hasHelpArg(args) {
		runServiceHelp()
		return
	}
	mgr := newServiceManagerOrExit()
	ctx, cancel := context.WithTimeout(context.Background(), serviceActionTimeout(action))
	defer cancel()

	var err error
	switch action {
	case "start":
		err = mgr.Start(ctx)
	case "stop":
		err = mgr.Stop(ctx)
	case "restart":
		err = mgr.Restart(ctx)
	}
	if err != nil {
		printServiceError(action, err)
	}

	switch action {
	case "start":
		fmt.Println(i18n.Cat("gateway.service_cli.started_multigravity_background_serv"))
	case "stop":
		fmt.Println(i18n.Cat("gateway.service_cli.stopped_multigravity_background_serv"))
	case "restart":
		fmt.Println(i18n.Cat("gateway.service_cli.restarted_multigravity_background_se"))
	}
}

func runServiceStatus(args []string) {
	if hasHelpArg(args) {
		runServiceHelp()
		return
	}
	fs := flag.NewFlagSet("service status", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = runServiceHelp
	portFlag := fs.Int("port", defaultPort(), i18n.Cat("gateway.service_cli.port_for_local_health_probe"))
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return
		}
		os.Exit(1)
	}

	mgr := newServiceManagerOrExit()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()

	st, err := mgr.Status(ctx)
	if err != nil {
		printServiceError("status", err)
	}

	healthy, liveVer := service.ProbeHealth(*portFlag)

	fmt.Println()
	fmt.Println(i18n.Cat("gateway.service_cli.multigravity_mgy_background_service"))
	fmt.Println("--------------------------------------------------")
	fmt.Printf("  %-14s %s\n", i18n.Cat("gateway.service_cli.backend"), st.Backend)
	fmt.Printf("  %-14s %s\n", i18n.Cat("gateway.service_cli.service"), st.Name)
	if st.Installed {
		fmt.Printf("  %-14s %s\n", i18n.Cat("gateway.service_cli.installed"), i18n.Cat("gateway.service_cli.installed_auto_start_enabled"))
	} else {
		fmt.Printf("  %-14s %s\n", i18n.Cat("gateway.service_cli.installed"), i18n.Cat("gateway.service_cli.not_installed"))
	}
	if st.Running {
		pidText := ""
		if st.PID > 0 {
			pidText = fmt.Sprintf(" (PID %d)", st.PID)
		}
		fmt.Printf("  %-14s %s%s\n", i18n.Cat("gateway.service_cli.running"), i18n.Cat("gateway.service_cli.running_425806"), pidText)
	} else {
		fmt.Printf("  %-14s %s (%s)\n", i18n.Cat("gateway.service_cli.running"), i18n.Cat("gateway.service_cli.stopped"), st.State)
	}
	if healthy {
		verText := ""
		if liveVer != "" {
			verText = " v" + strings.TrimPrefix(liveVer, "v")
		}
		fmt.Printf("  %-14s %s (127.0.0.1:%d%s)\n", i18n.Cat("gateway.service_cli.gateway"), i18n.Cat("gateway.service_cli.healthy"), *portFlag, verText)
	} else {
		fmt.Printf("  %-14s %s (127.0.0.1:%d)\n", i18n.Cat("gateway.service_cli.gateway"), i18n.Cat("gateway.service_cli.unreachable"), *portFlag)
	}
	urlInfo := resolveCurrentGatewayAccessURLs(*portFlag)
	if pubURL, isPortal := urlInfo.PrimaryPublicURL(); pubURL != "" {
		suffix := ""
		if isPortal {
			suffix = i18n.Cat("gateway.service_cli.pc_desktop_mobile_pwa")
		}
		fmt.Printf("  %-14s %s%s\n", i18n.Cat("gateway.service_cli.web_url"), pubURL, suffix)
	}
	if urlInfo.LANURL != "" {
		fmt.Printf("  %-14s %s\n", i18n.Cat("gateway.service_cli.lan_url"), urlInfo.LANURL)
	}
	if st.Detail != "" {
		fmt.Printf("  %-14s %s\n", i18n.Cat("gateway.service_cli.policy"), st.Detail)
	}
	if st.BinaryPath != "" {
		fmt.Printf("  %-14s %s\n", i18n.Cat("gateway.service_cli.binary"), st.BinaryPath)
	}
	fmt.Printf("  %-14s %s\n", i18n.Cat("gateway.service_cli.config"), st.ConfigPath)
	fmt.Printf("  %-14s %s\n", i18n.Cat("gateway.service_cli.log_file"), st.LogPath)
	fmt.Println("--------------------------------------------------")
	if !st.Installed {
		if runtime.GOOS == "windows" {
			fmt.Println(i18n.Cat("gateway.service_cli.tip_run_mgy_service_install_to_enabl"))
		} else {
			fmt.Println(i18n.Cat("gateway.service_cli.tip_run_mgy_service_install_to_regis"))
		}
	} else if st.Session0DesktopBlocked {
		fmt.Println(i18n.Cat("gateway.service_cli.warn_windows_s4u_session0"))
	}
	fmt.Println()
}

func runServiceLogs(args []string) {
	if hasHelpArg(args) {
		runServiceHelp()
		return
	}
	fs := flag.NewFlagSet("service logs", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = runServiceHelp

	linesFlag := fs.Int("n", 80, i18n.Cat("gateway.service_cli.number_of_trailing_log_lines_to_show"))
	followFlag := fs.Bool("f", false, i18n.Cat("gateway.service_cli.follow_live_log_output_ctrl_c_to_exi"))
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return
		}
		os.Exit(1)
	}

	mgr := newServiceManagerOrExit()
	logPath := mgr.LogPath()
	if _, err := os.Stat(logPath); os.IsNotExist(err) {
		fmt.Fprint(os.Stderr, i18n.CatKV("gateway.service_cli.service_log_file_not_found_yet_p1_st", "p1", logPath))
		return
	}

	if *followFlag {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := service.FollowLogs(ctx, logPath, *linesFlag, os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "❌ %v\n", err)
			os.Exit(1)
		}
		return
	}

	lines, err := service.TailLogs(logPath, *linesFlag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		os.Exit(1)
	}
	for _, line := range lines {
		fmt.Println(line)
	}
}

func waitForGatewayHealth(port int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if ok, _ := service.ProbeHealth(port); ok {
			return true
		}
		time.Sleep(300 * time.Millisecond)
	}
	return false
}

func hasHelpArg(args []string) bool {
	for _, a := range args {
		switch strings.ToLower(strings.TrimSpace(a)) {
		case "-h", "--help", "help":
			return true
		}
	}
	return false
}

func runServiceHelp() {
	i18n.CLIPrint(os.Stdout, i18n.Cat("cli.help.service"))
}
