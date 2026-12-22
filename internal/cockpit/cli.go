package cockpit

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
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
		fmt.Fprintf(os.Stderr, i18n.T(
			"❌ 未知子命令: mgy cockpit %s\n\n",
			"❌ Unknown subcommand: mgy cockpit %s\n\n",
		), args[0])
		runCockpitHelpCmd()
		os.Exit(1)
	}
}

func runCockpitHelpCmd() {
	writeCockpitHelp(os.Stdout)
}

func writeCockpitHelp(w io.Writer) {
	fmt.Fprint(w, i18n.T(
		`🛸 Multigravity (mgy) - Cockpit Tools 联动配置工具

用法:
  mgy cockpit [子命令] [参数]

常用命令:
  mgy cockpit                      进入交互式向导（默认引导关闭 Cockpit 后台自动刷新 = -1，并配置联动）
  mgy cockpit status               检查 Cockpit Tools 运行状态、自动刷新策略、WS 与报表端口健康度
  mgy cockpit auto-refresh <值>    设置 Cockpit 的 auto_refresh_minutes（如 off / -1 关闭，或 30 表示 30 分钟）
  mgy cockpit token <新Token>      快速设置访问 Token 并自动开启 HTTP 报表服务（旧版 Cockpit 兼容）
  mgy cockpit token -g             自动生成 32 位高强度安全 Token 并配置生效
  mgy cockpit enable               一键开启 HTTP 报表服务 (report_enabled: true)
  mgy cockpit restart              重启 Cockpit Tools 桌面进程以加载最新配置
  mgy cockpit test                 测试本地 Cockpit 联动连通性
  mgy cockpit remove               安全解绑 Cockpit Tools 联动（设 MGY_ACCOUNT_BACKEND=none、回滚联动字段、可选停进程，不删第三方账号库；支持 --dry-run/-y/--keep-running）
  mgy cockpit help                 显示此帮助信息

语言切换:
  支持通过 --lang <en|zh> 参数或环境变量 MGY_LANG=en 覆盖终端输出语言（默认随系统语言自动识别）。
`,
		`🛸 Multigravity (mgy) - Cockpit Tools Integration CLI

Usage:
  mgy cockpit [subcommand] [flags]

Commands:
  mgy cockpit                      Launch the interactive setup wizard (guides disabling background auto-refresh = -1 and linking Cockpit Tools)
  mgy cockpit status               Inspect Cockpit Tools status, auto-refresh policy, WebSocket, and report port health
  mgy cockpit auto-refresh <val>   Set Cockpit auto_refresh_minutes (e.g. off / -1 to disable, or 30 for 30 minutes)
  mgy cockpit token <new-token>    Set the access token and enable the HTTP report service (legacy Cockpit compatibility)
  mgy cockpit token -g             Auto-generate and apply a 32-character secure random token
  mgy cockpit enable               Enable the HTTP report service (report_enabled: true)
  mgy cockpit restart              Restart the Cockpit Tools desktop app to load updated settings
  mgy cockpit test                 Test local Cockpit report endpoint connectivity
  mgy cockpit remove               Safely disconnect Cockpit Tools integration (sets MGY_ACCOUNT_BACKEND=none, reverts mgy fields, optional stop; preserves third-party vaults; supports --dry-run/-y/--keep-running)
  mgy cockpit help                 Show this help message

Language:
  Override CLI language with --lang <en|zh> or MGY_LANG=en (auto-detected from system locale by default).
`,
	))
}

func runCockpitStatusCmd() {
	runCockpitStatusIO(os.Stdout, os.Stderr)
}

func runCockpitStatusIO(out, errOut io.Writer) {
	fmt.Fprintln(out, "================================================================================")
	fmt.Fprintln(out, i18n.T(
		"🛸 多账号切号后端与 Cockpit Tools 状态检查",
		"🛸 Multi-Account Backend & Cockpit Tools Status",
	))
	fmt.Fprintln(out, "================================================================================")

	backendStatus := GetAccountBackendStatus()
	activeLabel := i18n.T("未启用", "Not active")
	if backendStatus.ActiveDisplayName != "" {
		activeLabel = backendStatus.ActiveDisplayName
	}
	fmt.Fprintf(out, i18n.T(
		"🔀 账号切换后端模式: MGY_ACCOUNT_BACKEND=%s -> 当前生效: %s\n",
		"🔀 Account switching backend: MGY_ACCOUNT_BACKEND=%s -> active: %s\n",
	), backendStatus.Mode, activeLabel)
	fmt.Fprintf(out, "   • Cockpit Tools: %v | Power Tools: %v\n", backendStatus.CockpitInstalled, backendStatus.PowerToolsInstalled)
	if backendStatus.Mode == AccountBackendModeAuto && backendStatus.CockpitInstalled && backendStatus.PowerToolsInstalled {
		fmt.Fprintln(out, i18n.T(
			"   💡 检测到同时安装了两套工具（默认优先 Cockpit Tools）；如需切换为 Power Tools，请在 ~/.multigravity/.env 中添加 MGY_ACCOUNT_BACKEND=powertools 后重启 mgy。",
			"   💡 Both tools detected (Cockpit Tools is preferred by default). To switch to Power Tools, add MGY_ACCOUNT_BACKEND=powertools to ~/.multigravity/.env and restart mgy.",
		))
	}

	if backendStatus.Mode == AccountBackendModeNone {
		fmt.Fprintln(out, i18n.T(
			"⏸️  多账号切号联动已解绑停用 (MGY_ACCOUNT_BACKEND=none)。",
			"⏸️  Multi-account backend integration is disconnected (MGY_ACCOUNT_BACKEND=none).",
		))
		fmt.Fprintln(out, i18n.T(
			"   • 当前仅直读本地 Antigravity Language Server 监控主号额度，不会自动读写 ~/.cockpit_tools。",
			"   • Active-account quota is read directly from the local Antigravity Language Server; ~/.cockpit_tools is not touched.",
		))
		if cockpitProcessChecker() {
			fmt.Fprintln(out, i18n.T(
				"   • Cockpit Tools 桌面进程: 运行中（未与 mgy 联动）",
				"   • Cockpit Tools desktop process: Running (disconnected from mgy)",
			))
		} else {
			fmt.Fprintln(out, i18n.T(
				"   • Cockpit Tools 桌面进程: 未运行",
				"   • Cockpit Tools desktop process: Not running",
			))
		}
		fmt.Fprintln(out, i18n.T(
			"💡 如需重新绑定，请运行 `mgy cockpit`（或移除 ~/.multigravity/.env 中的 MGY_ACCOUNT_BACKEND=none）。",
			"💡 To reconnect later, run `mgy cockpit` (or remove MGY_ACCOUNT_BACKEND=none from ~/.multigravity/.env).",
		))
		fmt.Fprintln(out, "================================================================================")
		return
	}

	if backendStatus.Mode == AccountBackendModePowerTools || backendStatus.ActiveKind == BackendPowerTools {
		ptDir, ptErr := GetPowerToolsDataDir()
		if ptErr != nil {
			fmt.Fprintf(errOut, i18n.T(
				"❌ 无法获取 Power Tools 数据目录: %v\n",
				"❌ Failed to resolve Power Tools data directory: %v\n",
			), ptErr)
			return
		}
		fmt.Fprintf(out, i18n.T(
			"📁 Power Tools 数据目录: %s\n",
			"📁 Power Tools data directory: %s\n",
		), ptDir)
		state, sErr := loadPowerToolsAccountsState(ptDir)
		if sErr != nil || state == nil || len(state.Accounts) == 0 {
			fmt.Fprintf(out, i18n.T(
				"❌ 未检测到有效的 Power Tools 账号清单 (%s/accounts.json): %v\n",
				"❌ No valid Power Tools account list found (%s/accounts.json): %v\n",
			), ptDir, sErr)
			fmt.Fprintln(out, i18n.T(
				"💡 请先在 Antigravity 桌面端的 Power Tools 中登录并保存多账号。",
				"💡 Please sign in and save multiple accounts in Power Tools on Antigravity Desktop first.",
			))
			return
		}
		switchableBackups := 0
		for _, acc := range state.Accounts {
			if acc.ID != state.ActiveID && acc.isSwitchableBackup() {
				switchableBackups++
			}
		}
		vaultOK := powerToolsVaultFactory().Supported()
		fmt.Fprintf(out, i18n.T(
			"✅ 已加载 %d 个 Power Tools 账号（可切换备用号: %d，系统凭据库就绪: %v）\n",
			"✅ Loaded %d Power Tools account(s) (switchable backups: %d, system credential store ready: %v)\n",
		), len(state.Accounts), switchableBackups, vaultOK)
		if !vaultOK {
			fmt.Fprintln(out, i18n.T(
				"⚠️  当前环境系统凭据库不可用（macOS Keychain / Windows 凭据管理器 / Linux secret-tool），无法执行切号。",
				"⚠️  System credential store is unavailable in this environment (macOS Keychain / Windows Credential Manager / Linux secret-tool); account switching cannot run.",
			))
		} else {
			fmt.Fprintln(out, i18n.T(
				"🎉 Power Tools 多账号后端已就绪！客户端零改动即可在配额面板一键切号或开启阈值自动切号。",
				"🎉 Power Tools multi-account backend is ready! You can switch accounts or enable threshold auto-switching directly from the quota panel.",
			))
		}
		fmt.Fprintln(out, "================================================================================")
		return
	}

	dataDir, err := GetCockpitDataDir()
	if err != nil {
		fmt.Fprintf(errOut, i18n.T(
			"❌ 无法获取 Cockpit 数据目录: %v\n",
			"❌ Failed to resolve Cockpit data directory: %v\n",
		), err)
		return
	}
	fmt.Fprintf(out, i18n.T("📁 数据目录: %s\n", "📁 Data directory: %s\n"), dataDir)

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

	w := tabwriter.NewWriter(out, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, i18n.T(
		"服务组件\t配置状态\t网络探测与健康度",
		"Component\tConfiguration\tProbe & Health",
	))
	fmt.Fprintln(w, i18n.T(
		"--------\t--------\t----------------",
		"---------\t-------------\t--------------",
	))

	// Process row
	if isRunning {
		pidDesc := i18n.T("运行中", "Running")
		if serverInfo != nil && serverInfo.PID > 0 {
			pidDesc = i18n.Sprintf("运行中 (PID: %d)", "Running (PID: %d)", serverInfo.PID)
		}
		fmt.Fprintf(w, i18n.T(
			"Cockpit 进程\t已安装\t✅ %s\n",
			"Cockpit Process\tInstalled\t✅ %s\n",
		), pidDesc)
	} else {
		fmt.Fprintln(w, i18n.T(
			"Cockpit 进程\t未检测到运行\t⚠️ 进程未启动 (可通过 `mgy cockpit restart` 启动)",
			"Cockpit Process\tNot running\t⚠️ Process not running (run `mgy cockpit restart` to start it)",
		))
	}

	// WebSocket row
	wsPort := 19528
	if serverInfo != nil && serverInfo.WsPort > 0 {
		wsPort = serverInfo.WsPort
	}
	wsListening := IsCockpitListening(wsPort, 400*time.Millisecond)
	wsAutoReady := wsListening && serverInfo != nil && serverInfo.AutomationVersion >= 1
	if wsAutoReady {
		fmt.Fprintf(w, i18n.T(
			"WebSocket 服务\t端口: %d (v%d)\t✅ ws://127.0.0.1:%d 正常连接（支持按需刷新备用号）\n",
			"WebSocket Service\tPort: %d (v%d)\t✅ ws://127.0.0.1:%d connected (supports on-demand backup refresh)\n",
		), wsPort, serverInfo.AutomationVersion, wsPort)
	} else if wsListening {
		fmt.Fprintf(w, i18n.T(
			"WebSocket 服务\t端口: %d\t✅ ws://127.0.0.1:%d 正常连接\n",
			"WebSocket Service\tPort: %d\t✅ ws://127.0.0.1:%d connected\n",
		), wsPort, wsPort)
	} else {
		fmt.Fprintf(w, i18n.T(
			"WebSocket 服务\t端口: %d\t❌ 端口未响应\n",
			"WebSocket Service\tPort: %d\t❌ Port not responding\n",
		), wsPort)
	}

	// Auto-refresh policy row
	autoRefreshVal, hasAutoRefresh := GetCockpitAutoRefreshMinutes()
	if hasAutoRefresh && autoRefreshVal <= 0 {
		fmt.Fprintf(w, i18n.T(
			"Antigravity 自动刷新\t已关闭 (%d)\t✅ 推荐：主号走本地 LS，备用号由 mgy 按需懒加载/手动刷新\n",
			"Antigravity Auto-Refresh\tDisabled (%d)\t✅ Recommended: primary uses local LS; backups refresh lazily/manually via mgy\n",
		), autoRefreshVal)
	} else if hasAutoRefresh {
		fmt.Fprintf(w, i18n.T(
			"Antigravity 自动刷新\t每 %d 分钟\t⚠️ 后台定时轮询开启中（建议执行 `mgy cockpit` 设为 -1 关闭）\n",
			"Antigravity Auto-Refresh\tEvery %d min\t⚠️ Background polling enabled (run `mgy cockpit` to set -1 and disable)\n",
		), autoRefreshVal)
	} else {
		fmt.Fprintln(w, i18n.T(
			"Antigravity 自动刷新\t未显式配置\t💡 建议执行 `mgy cockpit` 设为 -1 关闭后台轮询",
			"Antigravity Auto-Refresh\tNot explicitly set\t💡 Recommended: run `mgy cockpit` to set -1 and disable background polling",
		))
	}

	// HTTP Report service row
	reportListening := IsCockpitListening(reportPort, 400*time.Millisecond)
	var reportStatusStr string
	if reportEnabled {
		if reportListening {
			reportStatusStr = i18n.Sprintf("✅ 端口 %d 监听正常", "✅ Listening on port %d", reportPort)
		} else {
			reportStatusStr = i18n.Sprintf(
				"⚠️ 端口 %d 未监听 (需重启 Cockpit Tools 生效)",
				"⚠️ Port %d not listening (restart Cockpit Tools to apply)",
				reportPort,
			)
		}
	} else if wsAutoReady {
		reportStatusStr = i18n.T(
			"ℹ️ 已关闭（当前已通过 WebSocket 自动化协议按需刷新，无需强制开启）",
			"ℹ️ Disabled (on-demand refresh already works via WebSocket automation; not required)",
		)
	} else {
		reportStatusStr = i18n.Sprintf(
			"❌ 未开启 (report_enabled: false，端口 %d 未监听)",
			"❌ Disabled (report_enabled: false, port %d not listening)",
			reportPort,
		)
	}
	enabledDesc := i18n.T("已开启", "Enabled")
	if !reportEnabled {
		enabledDesc = i18n.T("已关闭", "Disabled")
	}
	fmt.Fprintf(w, i18n.T(
		"HTTP 报表服务\t开关: %s (端口: %d)\t%s\n",
		"HTTP Report Service\tStatus: %s (Port: %d)\t%s\n",
	), enabledDesc, reportPort, reportStatusStr)

	// Token row
	var tokenDesc string
	if reportToken == "" {
		tokenDesc = i18n.T(
			"❌ 未配置 (Token 为空，接口无法访问)",
			"❌ Not configured (token is empty; endpoint inaccessible)",
		)
	} else if reportToken == "change-this-token" {
		tokenDesc = i18n.T(
			"⚠️ 默认占位符 (change-this-token，未激活)",
			"⚠️ Default placeholder (change-this-token, inactive)",
		)
	} else {
		tokenDesc = i18n.Sprintf(
			"✅ 已配置专属 Token (%s)",
			"✅ Dedicated token configured (%s)",
			redactTokenDisplay(reportToken),
		)
	}
	fmt.Fprintf(w, i18n.T(
		"访问 Token\t%s\t%s\n",
		"Access Token\t%s\t%s\n",
	), redactTokenDisplay(reportToken), tokenDesc)

	w.Flush()
	fmt.Fprintln(out, "================================================================================")

	// Summary and actionable advice
	if hasAutoRefresh && autoRefreshVal > 0 {
		fmt.Fprintf(out, i18n.T(
			"💡 降风控建议: Cockpit Tools 当前每 %d 分钟自动轮询 Antigravity 上游（含每分钟刷新当前号）。\n",
			"💡 Risk-reduction tip: Cockpit Tools is currently polling Antigravity upstream every %d min (including refreshing the active account every minute).\n",
		), autoRefreshVal)
		fmt.Fprintln(out, i18n.T(
			"   • 运行 `mgy cockpit auto-refresh off` 或 `mgy cockpit` 可一键设为 -1 关闭自动更新。",
			"   • Run `mgy cockpit auto-refresh off` or `mgy cockpit` to set it to -1 and disable background polling.",
		))
	}
	if wsAutoReady {
		fmt.Fprintln(out, i18n.T(
			"🎉 WebSocket 自动化联动已就绪！主号直读本地 LS，备用号将在打开配额页(10分钟冷却)或手动点刷新时按需更新。",
			"🎉 WebSocket automation is ready! Primary quota reads directly from local LS; backup accounts refresh on demand when opening the quota panel (10-minute cooldown) or clicking refresh.",
		))
	} else if !reportEnabled || reportToken == "" || reportToken == "change-this-token" || !reportListening {
		fmt.Fprintln(out, i18n.T("💡 诊断建议:", "💡 Diagnostics & Next Steps:"))
		if !reportEnabled {
			fmt.Fprintln(out, i18n.T(
				"   • HTTP 报表服务当前处于关闭状态（旧版 Cockpit Tools 需开启后方可按需刷新备用号）。",
				"   • HTTP report service is currently disabled (older Cockpit Tools versions require it for on-demand backup refresh).",
			))
			fmt.Fprintln(out, i18n.T(
				"     -> 运行 `mgy cockpit enable` 可快速开启。",
				"     -> Run `mgy cockpit enable` to enable it quickly.",
			))
		}
		if reportToken == "" || reportToken == "change-this-token" {
			fmt.Fprintln(out, i18n.T(
				"   • 访问 Token 尚未配置或仍为默认值 'change-this-token'。",
				"   • Access token is not configured or still uses the default 'change-this-token'.",
			))
			fmt.Fprintln(out, i18n.T(
				"     -> 运行 `mgy cockpit token -g` 可一键自动生成并配置安全 Token。",
				"     -> Run `mgy cockpit token -g` to generate and apply a secure token automatically.",
			))
		}
		if reportEnabled && !reportListening {
			fmt.Fprintln(out, i18n.T(
				"   • HTTP 报表服务已开启但端口未监听，这是因为 Cockpit Tools 需要重启后才能载入新配置。",
				"   • HTTP report service is enabled but the port is not listening because Cockpit Tools needs a restart to load the new config.",
			))
			fmt.Fprintln(out, i18n.T(
				"     -> 运行 `mgy cockpit restart` 可一键重启应用生效。",
				"     -> Run `mgy cockpit restart` to restart the app and apply changes.",
			))
		}
		fmt.Fprintln(out, i18n.T(
			"   • 或者直接运行 `mgy cockpit` 进入全流程交互式向导完成一键配置！",
			"   • Or simply run `mgy cockpit` to launch the interactive setup wizard!",
		))
	} else {
		// Try verifying endpoint
		if err := QueryReport(reportPort, reportToken); err == nil {
			fmt.Fprintln(out, i18n.T(
				"🎉 状态完美！HTTP 报表服务与 Token 校验全部通过，移动端已可全功能无缝同步。",
				"🎉 Everything looks great! HTTP report service and token verification passed; mobile quota sync is ready.",
			))
		} else {
			fmt.Fprintf(out, i18n.T(
				"⚠️  HTTP 报表服务响应异常: %v\n",
				"⚠️  HTTP report service returned an error: %v\n",
			), err)
			fmt.Fprintln(out, i18n.T(
				"   请确认 Token 是否与 Cockpit Tools 界面上显示的完全一致。",
				"   Please verify that the token matches the one shown in Cockpit Tools.",
			))
		}
	}
	fmt.Fprintln(out, "================================================================================")
}

func redactTokenDisplay(t string) string {
	if t == "" {
		return i18n.T("(空)", "(empty)")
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
	genFlag := fs.Bool("g", false, i18n.T(
		"自动生成 32 位高强度安全随机 Token",
		"Auto-generate a 32-character secure random token",
	))
	genLongFlag := fs.Bool("generate", false, i18n.T(
		"自动生成 32 位高强度安全随机 Token",
		"Auto-generate a 32-character secure random token",
	))
	restartFlag := fs.Bool("restart", true, i18n.T(
		"修改后是否自动重启 Cockpit Tools 应用以生效",
		"Automatically restart Cockpit Tools after updating config",
	))
	_ = fs.Parse(args)

	var token string
	if *genFlag || *genLongFlag {
		token = GenerateSecureToken()
		fmt.Printf(i18n.T(
			"🔑 已生成加密随机 Token: %s\n",
			"🔑 Generated secure random token: %s\n",
		), token)
	} else if len(fs.Args()) > 0 {
		token = strings.TrimSpace(fs.Args()[0])
	} else {
		// Prompt user interactively
		fmt.Print(i18n.T(
			"请输入新的 Cockpit 访问 Token (输入 'g' 自动生成随机密钥): ",
			"Enter a new Cockpit access token (type 'g' to auto-generate a random key): ",
		))
		reader := bufio.NewReader(os.Stdin)
		input, _ := reader.ReadString('\n')
		input = strings.TrimSpace(input)
		if input == "g" || input == "gen" || input == "" {
			token = GenerateSecureToken()
			fmt.Printf(i18n.T(
				"🔑 已自动生成随机 Token: %s\n",
				"🔑 Auto-generated random token: %s\n",
			), token)
		} else {
			token = input
		}
	}

	if token == "" {
		fmt.Fprintln(os.Stderr, i18n.T("❌ Token 不能为空", "❌ Token cannot be empty"))
		os.Exit(1)
	}

	cfg, _ := getCockpitConfig()
	port := 18081
	if cfg != nil && cfg.ReportPort > 0 {
		port = cfg.ReportPort
	}

	if err := SaveCockpitReportSettings(true, port, token); err != nil {
		fmt.Fprintf(os.Stderr, i18n.T("❌ 保存配置失败: %v\n", "❌ Failed to save configuration: %v\n"), err)
		os.Exit(1)
	}

	fmt.Println(i18n.T(
		"✅ 已成功将 Token 保存至 ~/.antigravity_cockpit/config.json 并开启 HTTP 报表服务。",
		"✅ Saved token to ~/.antigravity_cockpit/config.json and enabled the HTTP report service.",
	))
	ensureCockpitBackendReenabledIO(os.Stdout, os.Stderr)
	fmt.Printf(i18n.T("   • 报表端口: %d\n", "   • Report port: %d\n"), port)
	fmt.Printf(i18n.T("   • 访问 Token: %s\n", "   • Access token: %s\n"), redactTokenDisplay(token))

	if *restartFlag && cockpitProcessChecker() {
		fmt.Println(i18n.T(
			"🔄 正在自动重启 Cockpit Tools 应用以载入新配置...",
			"🔄 Restarting Cockpit Tools automatically to load the new configuration...",
		))
		if err := RestartCockpitApp(); err != nil {
			fmt.Fprintf(os.Stderr, i18n.T(
				"⚠️  重启应用失败: %v。请手动关闭并重新打开 Cockpit Tools 应用。\n",
				"⚠️  Failed to restart app: %v. Please quit and reopen Cockpit Tools manually.\n",
			), err)
		} else {
			fmt.Println(i18n.T("⏳ 等待服务端口就绪...", "⏳ Waiting for service port to become ready..."))
			if waitForPortListening(port, 6*time.Second) {
				fmt.Printf(i18n.T(
					"✅ Cockpit Tools 已成功重启，端口 %d 开始监听！\n",
					"✅ Cockpit Tools restarted; port %d is now listening!\n",
				), port)
				if qErr := QueryReport(port, token); qErr == nil {
					fmt.Println(i18n.T(
						"🎉 HTTP 报表连通性测试通过 (HTTP 200 OK)！",
						"🎉 HTTP report connectivity verified (HTTP 200 OK)!",
					))
				}
			} else {
				fmt.Println(i18n.T(
					"ℹ️  应用已重启，若端口未立即监听，请在 Cockpit Tools 界面确认设置。",
					"ℹ️  App restarted. If the port is not listening immediately, please confirm the settings inside Cockpit Tools.",
				))
			}
		}
	} else {
		fmt.Println(i18n.T(
			"💡 提示: Cockpit Tools 修改配置后需重启应用方可生效。可执行 `mgy cockpit restart` 完成重启。",
			"💡 Tip: Cockpit Tools must be restarted for configuration changes to take effect. Run `mgy cockpit restart` to restart it.",
		))
	}
}

func runCockpitEnableCmd() {
	cfg, err := getCockpitConfig()
	if err != nil {
		fmt.Fprintf(os.Stderr, i18n.T(
			"❌ 无法读取 Cockpit 配置: %v\n",
			"❌ Failed to read Cockpit configuration: %v\n",
		), err)
		os.Exit(1)
	}

	port := 18081
	if cfg.ReportPort > 0 {
		port = cfg.ReportPort
	}
	token := strings.TrimSpace(cfg.ReportToken)
	if token == "" || token == "change-this-token" {
		token = GenerateSecureToken()
		fmt.Printf(i18n.T(
			"🔑 检测到 Token 处于默认值，已自动为您生成专属安全 Token: %s\n",
			"🔑 Default token detected; auto-generated a dedicated secure token: %s\n",
		), token)
	}

	if err := SaveCockpitReportSettings(true, port, token); err != nil {
		fmt.Fprintf(os.Stderr, i18n.T(
			"❌ 开启 HTTP 服务配置失败: %v\n",
			"❌ Failed to enable HTTP report service: %v\n",
		), err)
		os.Exit(1)
	}

	fmt.Println(i18n.T(
		"✅ 已开启 HTTP 报表服务配置 (report_enabled: true)。",
		"✅ Enabled HTTP report service configuration (report_enabled: true).",
	))
	ensureCockpitBackendReenabledIO(os.Stdout, os.Stderr)
	if cockpitProcessChecker() {
		fmt.Println(i18n.T(
			"🔄 正在重启 Cockpit Tools 应用以生效配置...",
			"🔄 Restarting Cockpit Tools to apply the new configuration...",
		))
		if err := RestartCockpitApp(); err == nil && waitForPortListening(port, 6*time.Second) {
			fmt.Printf(i18n.T(
				"✅ Cockpit Tools 重启成功，HTTP 报表端口 %d 已上线！\n",
				"✅ Cockpit Tools restarted; HTTP report port %d is online!\n",
			), port)
		} else {
			fmt.Println(i18n.T(
				"💡 提示: 请执行 `mgy cockpit restart` 或手动重启 Cockpit Tools 桌面应用。",
				"💡 Tip: Please run `mgy cockpit restart` or restart the Cockpit Tools desktop app manually.",
			))
		}
	}
}

func runCockpitRestartCmd() {
	fmt.Println(i18n.T(
		"🔄 正在重启 Cockpit Tools 桌面应用...",
		"🔄 Restarting Cockpit Tools desktop app...",
	))
	if err := RestartCockpitApp(); err != nil {
		fmt.Fprintf(os.Stderr, i18n.T("❌ 重启失败: %v\n", "❌ Restart failed: %v\n"), err)
		os.Exit(1)
	}

	cfg, _ := getCockpitConfig()
	port := 18081
	if cfg != nil && cfg.ReportPort > 0 {
		port = cfg.ReportPort
	}

	fmt.Printf(i18n.T(
		"⏳ 正在等待 Cockpit Tools 初始化并监听端口 %d...\n",
		"⏳ Waiting for Cockpit Tools to initialize and listen on port %d...\n",
	), port)
	if waitForPortListening(port, 7*time.Second) {
		fmt.Printf(i18n.T(
			"✅ Cockpit Tools 启动成功，端口 %d 监听正常！\n",
			"✅ Cockpit Tools started; port %d is listening!\n",
		), port)
		if cfg != nil && cfg.ReportToken != "" && cfg.ReportToken != "change-this-token" {
			if qErr := QueryReport(port, cfg.ReportToken); qErr == nil {
				fmt.Println(i18n.T(
					"🎉 HTTP 报表服务连通性验证通过！",
					"🎉 HTTP report service connectivity verified!",
				))
			}
		}
	} else {
		fmt.Println(i18n.T(
			"ℹ️  Cockpit Tools 进程已启动。如端口未监听，请在 Cockpit Tools 应用设置中确认 HTTP 报表服务已开启。",
			"ℹ️  Cockpit Tools has started. If the port is not listening, please confirm the HTTP report service is enabled in Cockpit Tools settings.",
		))
	}
}

func runCockpitTestCmd() {
	cfg, err := getCockpitConfig()
	if err != nil {
		fmt.Fprintf(os.Stderr, i18n.T(
			"❌ 无法读取 Cockpit 配置: %v\n",
			"❌ Failed to read Cockpit configuration: %v\n",
		), err)
		os.Exit(1)
	}

	port := 18081
	if cfg.ReportPort > 0 {
		port = cfg.ReportPort
	}
	token := cfg.ReportToken
	if token == "" {
		fmt.Fprintln(os.Stderr, i18n.T(
			"❌ Token 未配置，请先运行 `mgy cockpit token <token>` 或 `mgy cockpit` 进行配置。",
			"❌ Token is not configured. Run `mgy cockpit token <token>` or `mgy cockpit` first.",
		))
		os.Exit(1)
	}

	fmt.Printf(i18n.T(
		"🧪 正在测试连接: http://127.0.0.1:%d/report?token=%s ...\n",
		"🧪 Testing connection: http://127.0.0.1:%d/report?token=%s ...\n",
	), port, redactTokenDisplay(token))
	start := time.Now()
	err = QueryReport(port, token)
	if err != nil {
		fmt.Fprintf(os.Stderr, i18n.T("❌ 测试失败: %v\n", "❌ Test failed: %v\n"), err)
		if strings.Contains(err.Error(), "connection refused") || !IsCockpitListening(port, time.Second) {
			fmt.Println(i18n.T(
				"   • 原因: 端口未在监听。若已修改设置，请执行 `mgy cockpit restart` 重启应用。",
				"   • Cause: port is not listening. If you updated settings, run `mgy cockpit restart` to restart the app.",
			))
		} else if strings.Contains(err.Error(), "401") {
			fmt.Println(i18n.T(
				"   • 原因: Token 鉴权失败。请检查 Token 是否与 Cockpit Tools 界面上的设置一致。",
				"   • Cause: token authentication failed. Verify that the token matches the value in Cockpit Tools.",
			))
		}
		os.Exit(1)
	}

	fmt.Printf(i18n.T(
		"✅ 测试成功！响应耗时: %v\n",
		"✅ Connection succeeded! Response time: %v\n",
	), time.Since(start).Round(time.Millisecond))
	fmt.Println(i18n.T(
		"📱 移动端与网关现可顺畅拉取最新配额数据。",
		"📱 Mobile clients and the gateway can now fetch the latest quota data.",
	))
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
			return 0, false, fmt.Errorf(i18n.T(
				"无效输入 %q（请输入 Y/-1 关闭、N 保留原值，或正整数分钟数）",
				"invalid input %q (enter Y/-1 to disable, N to keep current value, or a positive integer in minutes)",
			), input)
		}
		if v <= 0 {
			return -1, true, nil
		}
		return v, true, nil
	}
}

func runCockpitAutoRefreshCmd(args []string) {
	fs := flag.NewFlagSet("auto-refresh", flag.ExitOnError)
	restartFlag := fs.Bool("restart", true, i18n.T(
		"修改后是否自动重启 Cockpit Tools 应用以生效",
		"Automatically restart Cockpit Tools after updating config",
	))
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
		fmt.Printf(i18n.T(
			"ℹ️  已保留当前配置 (auto_refresh_minutes: %d)。\n",
			"ℹ️  Kept current setting (auto_refresh_minutes: %d).\n",
		), cur)
		return
	}
	if err := SaveCockpitAutoRefreshMinutes(target); err != nil {
		fmt.Fprintf(os.Stderr, i18n.T(
			"❌ 保存自动刷新配置失败: %v\n",
			"❌ Failed to save auto-refresh setting: %v\n",
		), err)
		os.Exit(1)
	}
	if target <= 0 {
		fmt.Println(i18n.T(
			"✅ 已关闭 Cockpit Tools 后台自动刷新 (auto_refresh_minutes: -1)。",
			"✅ Disabled Cockpit Tools background auto-refresh (auto_refresh_minutes: -1).",
		))
		fmt.Println(i18n.T(
			"   • 主号配额由 mgy 直读本地 Antigravity LS（零上游请求）；",
			"   • Primary account quota is read directly from local Antigravity LS (zero upstream requests);",
		))
		fmt.Println(i18n.T(
			"   • 备用号仅在打开配额界面懒加载（10 分钟冷却）或手动点击刷新时按需更新。",
			"   • Backup accounts refresh on demand when opening the quota panel (10-minute cooldown) or clicking Refresh.",
		))
	} else {
		fmt.Printf(i18n.T(
			"✅ 已设置 Cockpit Tools 自动刷新间隔为每 %d 分钟 (auto_refresh_minutes: %d)。\n",
			"✅ Set Cockpit Tools auto-refresh interval to every %d min (auto_refresh_minutes: %d).\n",
		), target, target)
	}

	if *restartFlag && cockpitProcessChecker() {
		fmt.Println(i18n.T(
			"🔄 正在重启 Cockpit Tools 以立即生效...",
			"🔄 Restarting Cockpit Tools to apply changes immediately...",
		))
		if err := RestartCockpitApp(); err != nil {
			fmt.Fprintf(os.Stderr, i18n.T(
				"⚠️  自动重启失败: %v。请手动重启 Cockpit Tools 应用。\n",
				"⚠️  Automatic restart failed: %v. Please restart Cockpit Tools manually.\n",
			), err)
		} else {
			fmt.Println(i18n.T(
				"✅ Cockpit Tools 已重启，新配置已生效。",
				"✅ Cockpit Tools restarted; new settings are now active.",
			))
		}
	}
}

func runCockpitInteractiveWizard() {
	runCockpitInteractiveWizardIO(os.Stdin, os.Stdout, os.Stderr)
}

func runCockpitInteractiveWizardIO(in io.Reader, out, errOut io.Writer) {
	reader := bufio.NewReader(in)

	fmt.Fprintln(out, "================================================================================")
	fmt.Fprintln(out, i18n.T(
		"🛸 Multigravity - Cockpit Tools 交互式配置向导",
		"🛸 Multigravity - Cockpit Tools Interactive Setup Wizard",
	))
	fmt.Fprintln(out, "================================================================================")
	fmt.Fprintln(out, i18n.T(
		"设计原则：主号额度由 mgy 直读本地 Antigravity LS，零额外上游请求；",
		"Design principle: mgy reads primary account quota directly from local Antigravity LS (zero extra upstream requests);",
	))
	fmt.Fprintln(out, i18n.T(
		"备用号由 mgy 在打开配额页懒加载（10 分钟冷却）或手动点击刷新时按需调用 Cockpit Tools。",
		"backup accounts are refreshed on demand via Cockpit Tools when opening the quota panel (10-min cooldown) or clicking Refresh.",
	))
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

	fmt.Fprintln(out, i18n.T("📋 当前检测状态:", "📋 Current Detected Status:"))
	procStatus := i18n.T("❌ 未运行", "❌ Not running")
	if isProcessRunning {
		procStatus = i18n.T("✅ 运行中", "✅ Running")
	}
	fmt.Fprintf(out, i18n.T(
		"   • Cockpit Tools 桌面进程: %s\n",
		"   • Cockpit Tools desktop process: %s\n",
	), procStatus)

	if serverInfo != nil && serverInfo.WsPort > 0 && IsCockpitListening(serverInfo.WsPort, 300*time.Millisecond) {
		if serverInfo.AutomationVersion >= 1 {
			fmt.Fprintf(out, i18n.T(
				"   • WebSocket 自动化协议:   ✅ 端口 %d (v%d，支持按需单独刷新备用号)\n",
				"   • WebSocket automation protocol: ✅ Port %d (v%d, supports on-demand backup refresh)\n",
			), serverInfo.WsPort, serverInfo.AutomationVersion)
		} else {
			fmt.Fprintf(out, i18n.T(
				"   • WebSocket 服务:         ✅ 端口 %d\n",
				"   • WebSocket service:             ✅ Port %d\n",
			), serverInfo.WsPort)
		}
	}

	if hasAutoRefresh && currentAutoRefresh <= 0 {
		fmt.Fprintf(out, i18n.T(
			"   • Antigravity 自动刷新:   ✅ 已关闭 (%d)\n",
			"   • Antigravity auto-refresh:      ✅ Disabled (%d)\n",
		), currentAutoRefresh)
	} else if hasAutoRefresh {
		fmt.Fprintf(out, i18n.T(
			"   • Antigravity 自动刷新:   ⚠️  每 %d 分钟自动轮询（推荐改为 -1 关闭）\n",
			"   • Antigravity auto-refresh:      ⚠️  Every %d min (recommended: set to -1 to disable)\n",
		), currentAutoRefresh)
	} else {
		fmt.Fprintln(out, i18n.T(
			"   • Antigravity 自动刷新:   ⚠️  未显式关闭（推荐设为 -1）",
			"   • Antigravity auto-refresh:      ⚠️  Not explicitly disabled (recommended: set to -1)",
		))
	}

	enabledStatus := i18n.T("⚠️  未开启 (report_enabled: false)", "⚠️  Disabled (report_enabled: false)")
	if currentEnabled {
		enabledStatus = i18n.T("✅ 已开启", "✅ Enabled")
	}
	fmt.Fprintf(out, i18n.T(
		"   • HTTP 报表服务配置状态:  %s\n",
		"   • HTTP report service config:    %s\n",
	), enabledStatus)

	listenStatus := i18n.T("❌ 未在监听", "❌ Not listening")
	if portListening {
		listenStatus = i18n.T("✅ 监听中", "✅ Listening")
	}
	fmt.Fprintf(out, i18n.T(
		"   • 报表端口 (127.0.0.1:%d): %s\n",
		"   • Report port (127.0.0.1:%d):    %s\n",
	), currentPort, listenStatus)

	tokenStatus := i18n.T("⚠️  默认占位符 (未激活)", "⚠️  Default placeholder (inactive)")
	if currentToken != "" && currentToken != "change-this-token" {
		tokenStatus = i18n.Sprintf("✅ 已配置 (%s)", "✅ Configured (%s)", redactTokenDisplay(currentToken))
	}
	fmt.Fprintf(out, i18n.T(
		"   • 当前访问 Token:         %s\n",
		"   • Current access token:          %s\n",
	), tokenStatus)
	fmt.Fprintln(out, "--------------------------------------------------------------------------------")

	// Step 1: Guide user to disable Cockpit Tools background auto-refresh (-1) by default
	fmt.Fprintln(out, i18n.T(
		"\n[1/4] 配置 Cockpit Tools 的 Antigravity 后台自动刷新 (auto_refresh_minutes):",
		"\n[1/4] Configure Cockpit Tools background auto-refresh for Antigravity (auto_refresh_minutes):",
	))
	fmt.Fprintln(out, i18n.T(
		"   💡 推荐关闭 (-1)：避免 Cockpit Tools 后台高频轮询 Google 上游；",
		"   💡 Recommended to disable (-1) to prevent Cockpit Tools from frequently polling Google upstream in the background;",
	))
	fmt.Fprintln(out, i18n.T(
		"      关闭后主号由 mgy 直读本地 LS，备用号在打开配额界面(10分钟冷却)或手动点刷新时按需更新。",
		"      once disabled, mgy reads primary quota from local LS and refreshes backups on demand (10-min cooldown) or manually.",
	))
	fmt.Fprintln(out, i18n.T(
		"   • 直接回车 / 输入 Y 或 -1: 关闭自动刷新 (auto_refresh_minutes = -1) [推荐]",
		"   • Press Enter / type Y or -1: Disable auto-refresh (auto_refresh_minutes = -1) [Recommended]",
	))
	fmt.Fprintln(out, i18n.T(
		"   • 输入 N: 保留当前设置不变",
		"   • Type N: Keep current setting unchanged",
	))
	fmt.Fprintln(out, i18n.T(
		"   • 输入正整数(如 30): 自定义 Cockpit Tools 自动刷新分钟数",
		"   • Type a positive integer (e.g. 30): Set a custom Cockpit Tools refresh interval in minutes",
	))
	fmt.Fprint(out, i18n.T("   请选择或输入 [Y]: ", "   Choose or enter [Y]: "))
	autoRefreshInput, _ := reader.ReadString('\n')
	targetAutoRefresh, shouldUpdateAutoRefresh, arErr := parseAutoRefreshWizardInput(autoRefreshInput, currentAutoRefresh, hasAutoRefresh)
	if arErr != nil {
		fmt.Fprintf(out, i18n.T(
			"   ⚠️  %v，默认设为 -1（关闭自动刷新）\n",
			"   ⚠️  %v; defaulting to -1 (auto-refresh disabled)\n",
		), arErr)
		targetAutoRefresh = -1
		shouldUpdateAutoRefresh = true
	}

	// Step 2: Enable HTTP Report Service (legacy compatibility)
	fmt.Fprint(out, i18n.T(
		"\n[2/4] 是否开启 HTTP 报表服务（兼容旧版 Cockpit Tools）？(Y 开启 / N 关闭) [Y]: ",
		"\n[2/4] Enable HTTP report service (for legacy Cockpit Tools compatibility)? (Y to enable / N to disable) [Y]: ",
	))
	enableInput, _ := reader.ReadString('\n')
	enableInput = strings.TrimSpace(strings.ToLower(enableInput))
	targetEnabled := true
	if enableInput == "n" || enableInput == "no" {
		targetEnabled = false
	}

	// Step 3: Configure Port
	fmt.Fprintf(out, i18n.T(
		"[3/4] 请确认 HTTP 报表端口 [回车保持: %d]: ",
		"[3/4] Confirm HTTP report port [Enter to keep: %d]: ",
	), currentPort)
	portInput, _ := reader.ReadString('\n')
	portInput = strings.TrimSpace(portInput)
	targetPort := currentPort
	if portInput != "" {
		if p, err := strconv.Atoi(portInput); err == nil && p > 0 && p < 65536 {
			targetPort = p
		} else {
			fmt.Fprintf(out, i18n.T(
				"⚠️  无效端口输入，将沿用默认端口 %d\n",
				"⚠️  Invalid port input; keeping current port %d\n",
			), currentPort)
		}
	}

	// Step 4: Configure Token
	fmt.Fprintln(out, i18n.T("\n[4/4] 配置访问 Token:", "\n[4/4] Configure access token:"))
	if currentToken == "change-this-token" {
		fmt.Fprintln(out, i18n.T(
			"   💡 提示: 检测到当前 Token 为默认占位符 'change-this-token'。",
			"   💡 Tip: Current token is still the default placeholder 'change-this-token'.",
		))
	}
	fmt.Fprintln(out, i18n.T("   • 直接回车: 保留当前值", "   • Press Enter: Keep current value"))
	fmt.Fprintln(out, i18n.T(
		"   • 输入 'g' 或 'gen': 自动生成 32 位高强度安全 Token (推荐)",
		"   • Type 'g' or 'gen': Auto-generate a 32-character secure random token (Recommended)",
	))
	fmt.Fprintln(out, i18n.T(
		"   • 输入自定义密码/字符串: 作为新 Token",
		"   • Type a custom password/string: Use as the new token",
	))
	fmt.Fprint(out, i18n.T("   请选择或输入: ", "   Choose or enter: "))
	tokenInput, _ := reader.ReadString('\n')
	tokenInput = strings.TrimSpace(tokenInput)

	targetToken := currentToken
	if tokenInput == "g" || tokenInput == "gen" {
		targetToken = GenerateSecureToken()
		fmt.Fprintf(out, i18n.T(
			"   🔑 已为您生成专属安全 Token: %s\n",
			"   🔑 Generated dedicated secure token: %s\n",
		), targetToken)
	} else if tokenInput != "" {
		targetToken = tokenInput
		fmt.Fprintf(out, i18n.T(
			"   🔑 已设定自定义 Token: %s\n",
			"   🔑 Custom token configured: %s\n",
		), redactTokenDisplay(targetToken))
	} else if targetToken == "change-this-token" {
		// If user pressed enter on default token, prompt whether to auto-generate
		fmt.Fprint(out, i18n.T(
			"   ⚠️  当前仍为默认占位符，是否自动生成安全 Token 替代？[Y/n]: ",
			"   ⚠️  Token is still the default placeholder. Auto-generate a secure token instead? [Y/n]: ",
		))
		gConfirm, _ := reader.ReadString('\n')
		gConfirm = strings.TrimSpace(strings.ToLower(gConfirm))
		if gConfirm != "n" && gConfirm != "no" {
			targetToken = GenerateSecureToken()
			fmt.Fprintf(out, i18n.T(
				"   🔑 已为您生成专属安全 Token: %s\n",
				"   🔑 Generated dedicated secure token: %s\n",
			), targetToken)
		}
	}

	// Save configuration
	fmt.Fprintln(out, i18n.T("\n💾 正在写入配置...", "\n💾 Saving configuration..."))
	if err := SaveCockpitReportSettings(targetEnabled, targetPort, targetToken); err != nil {
		fmt.Fprintf(errOut, i18n.T("❌ 保存报表配置失败: %v\n", "❌ Failed to save report settings: %v\n"), err)
		return
	}
	if shouldUpdateAutoRefresh {
		if err := SaveCockpitAutoRefreshMinutes(targetAutoRefresh); err != nil {
			fmt.Fprintf(errOut, i18n.T("❌ 保存自动刷新配置失败: %v\n", "❌ Failed to save auto-refresh setting: %v\n"), err)
			return
		}
		if targetAutoRefresh <= 0 {
			fmt.Fprintln(out, i18n.T(
				"✅ 已关闭 Cockpit Tools 后台自动刷新 (auto_refresh_minutes: -1)。",
				"✅ Disabled Cockpit Tools background auto-refresh (auto_refresh_minutes: -1).",
			))
		} else {
			fmt.Fprintf(out, i18n.T(
				"✅ 已设置 Cockpit Tools 自动刷新间隔为每 %d 分钟。\n",
				"✅ Set Cockpit Tools auto-refresh interval to every %d min.\n",
			), targetAutoRefresh)
		}
	}
	fmt.Fprintln(out, i18n.T(
		"✅ 配置已成功保存至 ~/.antigravity_cockpit/config.json！",
		"✅ Configuration saved to ~/.antigravity_cockpit/config.json!",
	))
	ensureCockpitBackendReenabledIO(out, errOut)
	fmt.Fprintln(out, "--------------------------------------------------------------------------------")

	// Restart application
	fmt.Fprintln(out, i18n.T(
		"⚠️  【关键提示】: Cockpit Tools 的自动刷新与报表配置修改后，需重启应用方可立即生效。",
		"⚠️  [Important]: Cockpit Tools must be restarted for auto-refresh and report settings to take effect.",
	))
	fmt.Fprint(out, i18n.T(
		"是否立即重启 Cockpit Tools 应用以载入新配置？[Y/n]: ",
		"Restart Cockpit Tools now to apply the new configuration? [Y/n]: ",
	))
	restartInput, _ := reader.ReadString('\n')
	restartInput = strings.TrimSpace(strings.ToLower(restartInput))

	if restartInput != "n" && restartInput != "no" {
		fmt.Fprintln(out, i18n.T(
			"\n🔄 正在优雅重启 Cockpit Tools 桌面应用...",
			"\n🔄 Gracefully restarting Cockpit Tools desktop app...",
		))
		if err := RestartCockpitApp(); err != nil {
			fmt.Fprintf(out, i18n.T("⚠️  自动重启触发受阻: %v\n", "⚠️  Automatic restart failed: %v\n"), err)
			fmt.Fprintln(out, i18n.T(
				"   请在系统托盘 / 菜单栏（macOS 可在右上角或 Dock）中完全退出 Cockpit Tools 并重新打开。",
				"   Please quit Cockpit Tools completely from the system tray / menu bar (or Dock on macOS) and reopen it.",
			))
		} else {
			checkPort := targetPort
			if !targetEnabled {
				checkPort = 19528
				if serverInfo != nil && serverInfo.WsPort > 0 {
					checkPort = serverInfo.WsPort
				}
			}
			fmt.Fprint(out, i18n.T(
				"⏳ 正在等待应用初始化与网络服务上线",
				"⏳ Waiting for app initialization and local port",
			))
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
				fmt.Fprintf(out, i18n.T(
					"✅ 端口 127.0.0.1:%d 已成功启动并接受连接！\n",
					"✅ Port 127.0.0.1:%d is up and accepting connections!\n",
				), checkPort)
				if targetEnabled {
					fmt.Fprintln(out, i18n.T(
						"🧪 正在测试 HTTP 报表连通性与数据校验...",
						"🧪 Verifying HTTP report connectivity...",
					))
					if err := QueryReport(targetPort, targetToken); err == nil {
						fmt.Fprintln(out, i18n.T(
							"🎉 HTTP 报表接口验证成功 (HTTP 200 OK)！联动配置已完成！",
							"🎉 HTTP report endpoint verified (HTTP 200 OK)! Setup complete!",
						))
					} else {
						fmt.Fprintf(out, i18n.T(
							"ℹ️  接口连接成功，查询反馈: %v\n",
							"ℹ️  Connected to endpoint; query response: %v\n",
						), err)
					}
				}
			} else {
				fmt.Fprintln(out, i18n.T(
					"ℹ️  应用已重新拉起。若端口未立刻响应，请在 Cockpit Tools 窗口中点击确认应用设置。",
					"ℹ️  App relaunched. If the port is not listening yet, please confirm the settings inside Cockpit Tools.",
				))
			}
		}
	} else {
		fmt.Fprintln(out, i18n.T(
			"\n💡 您选择暂不重启。修改已保存在配置文件中，下次启动或手动重启 Cockpit Tools 时即可生效。",
			"\n💡 Restart skipped. Changes are saved and will take effect next time Cockpit Tools starts or is restarted.",
		))
	}

	fmt.Fprintln(out, "================================================================================")
	fmt.Fprintln(out, i18n.T("🚀 配置完成！后续使用建议:", "🚀 Setup complete! Next steps:"))
	fmt.Fprintln(out, i18n.T("   • 启动网关主服务:   mgy (或 mgy run)", "   • Start the gateway:         mgy (or mgy run)"))
	fmt.Fprintln(out, i18n.T("   • 查看 Cockpit 状态: mgy cockpit status", "   • Check Cockpit status:      mgy cockpit status"))
	fmt.Fprintln(out, i18n.T("   • 移动端配对二维码: mgy pair", "   • Show mobile pairing QR:    mgy pair"))
	fmt.Fprintln(out, "================================================================================")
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
