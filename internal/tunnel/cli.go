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
	"text/tabwriter"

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
		fmt.Fprintf(os.Stderr, i18n.T(
			"❌ 未知子命令: mgy cloudflare %s\n\n",
			"❌ Unknown subcommand: mgy cloudflare %s\n\n",
		), args[0])
		runCloudflareHelpCmd()
		os.Exit(1)
	}
}

func runCloudflareHelpCmd() {
	writeCloudflareHelp(os.Stdout)
}

func writeCloudflareHelp(w io.Writer) {
	fmt.Fprint(w, i18n.T(
		`☁️ Multigravity (mgy) - Cloudflare 专属公网穿透配置工具

用于管理全自动 Cloudflare 隧道 (自动分配永久专属 HTTPS 域名，扫码即用)。

用法:
  mgy cloudflare [子命令] [参数]
  mgy cf         [子命令] [参数]   (快捷别名)

常用命令:
  mgy cloudflare             进入交互式向导，配置公网穿透开关、Worker 调度器与暗号
  mgy cloudflare status      查看穿透状态、专属域名、缓存凭据与 cloudflared 引擎
  mgy cloudflare enable      一键开启 Cloudflare 专属穿透隧道
  mgy cloudflare disable     关闭穿透隧道 (仅限局域网内网直连)
  mgy cloudflare reset       清除本地隧道凭据缓存，下次启动时重新申请全新域名
  mgy cloudflare set-worker  设置自定义 Cloudflare Worker 调度器地址
  mgy cloudflare set-code    设置 Worker 调度器专属暗号/邀请码
  mgy cloudflare set-token   手动指定已有专属 Tunnel Token
  mgy cloudflare pull        预载/校验/更新 Cloudflare 官方穿透引擎
  mgy cloudflare help        显示此帮助信息

语言切换:
  支持通过 --lang <en|zh> 参数或环境变量 MGY_LANG=en 覆盖终端输出语言（默认随系统语言自动识别）。
`,
		`☁️ Multigravity (mgy) - Cloudflare Dedicated Public Tunnel CLI

Manage automatic Cloudflare tunneling (provisions a permanent dedicated HTTPS domain ready for QR pairing).

Usage:
  mgy cloudflare [subcommand] [flags]
  mgy cf         [subcommand] [flags]   (short alias)

Commands:
  mgy cloudflare             Launch the interactive wizard to configure tunnel toggle, Worker dispatcher, and invite code
  mgy cloudflare status      Inspect tunnel status, assigned domain, cached credentials, and cloudflared engine
  mgy cloudflare enable      Enable the dedicated Cloudflare public tunnel
  mgy cloudflare disable     Disable the public tunnel (LAN / local network access only)
  mgy cloudflare reset       Clear local tunnel credential cache to request a new domain on next launch
  mgy cloudflare set-worker  Set a custom Cloudflare Worker dispatcher URL
  mgy cloudflare set-code    Set a custom Worker dispatcher invite code / passphrase
  mgy cloudflare set-token   Manually specify an existing dedicated Tunnel Token
  mgy cloudflare pull        Pre-download / verify / update the official cloudflared binary
  mgy cloudflare help        Show this help message

Language:
  Override CLI language with --lang <en|zh> or MGY_LANG=en (auto-detected from system locale by default).
`,
	))
}

func runCloudflarePullCmd() {
	fmt.Println(i18n.T(
		"⏬ 正在获取/验证 Cloudflare 官方穿透引擎...",
		"⏬ Fetching / verifying official cloudflared binary...",
	))
	bin, err := EnsureCloudflaredBinary(context.Background())
	if err != nil {
		fmt.Fprintf(os.Stderr, i18n.T(
			"❌ 获取穿透引擎失败: %v\n",
			"❌ Failed to fetch cloudflared binary: %v\n",
		), err)
		os.Exit(1)
	}
	fmt.Printf(i18n.T(
		"✅ Cloudflare 穿透引擎已就绪: %s\n",
		"✅ cloudflared binary is ready: %s\n",
	), bin)
}

func runCloudflareStatusCmd() {
	runCloudflareStatusIO(os.Stdout)
}

func runCloudflareStatusIO(out io.Writer) {
	fmt.Fprintln(out, "================================================================================")
	fmt.Fprintln(out, i18n.T(
		"☁️ Cloudflare 专属公网穿透配置与状态检查",
		"☁️ Cloudflare Dedicated Public Tunnel Status",
	))
	fmt.Fprintln(out, "================================================================================")

	cfCfg := config.GetCloudflareConfig()
	envPath := config.GetActiveEnvPath()
	fmt.Fprintf(out, i18n.T("📄 配置文件路径: %s\n", "📄 Config file path: %s\n"), envPath)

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

	w := tabwriter.NewWriter(out, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, i18n.T(
		"配置组件\t当前状态\t说明",
		"Component\tCurrent Status\tDetails",
	))
	fmt.Fprintln(w, i18n.T(
		"--------\t--------\t----",
		"---------\t--------------\t-------",
	))

	// Enabled status
	enabledStr := i18n.T("✅ 已开启", "✅ Enabled")
	if !cfCfg.Enabled {
		enabledStr = i18n.T("❌ 已关闭", "❌ Disabled")
	}
	fmt.Fprintf(w, i18n.T(
		"穿透开关\t%s\t启动时是否拉起 cloudflared 穿透\n",
		"Tunnel Toggle\t%s\tWhether to start public tunneling on launch\n",
	), enabledStr)

	// Assigned Domain
	domainStr := i18n.T(
		"(尚未分配，启动网关时自动申请)",
		"(Not assigned yet; auto-provisioned on gateway start)",
	)
	if hasCache {
		domainStr = fmt.Sprintf("✅ %s", cached.URL)
	} else if cfCfg.Token != "" {
		domainStr = i18n.T(
			"✅ 手动 Token 模式 (未通过 Worker 申请)",
			"✅ Manual Token mode (not provisioned via Worker)",
		)
	}
	fmt.Fprintf(w, i18n.T(
		"专属 HTTPS 域名\t%s\t当前连接的专属外网地址\n",
		"Dedicated HTTPS Domain\t%s\tDedicated external address for this gateway\n",
	), domainStr)
	if hasCache && cached.EffectiveMode() == ModeRelayV1 {
		if portalURL := OfficialRelayPortalURL(cfCfg.WorkerURL, cached.Subdomain); portalURL != "" {
			fmt.Fprintf(w, i18n.T(
				"固定网页入口\t✅ %s\tPC/手机浏览器固定专属域名（自动跟踪节点切换，免重配）\n",
				"Fixed Web Portal\t✅ %s\tFixed browser URL for PC/mobile (follows relay node switches automatically)\n",
			), portalURL)
		}
	}

	// Worker URL
	workerStr := cfCfg.WorkerURL
	if workerStr == config.DefaultCloudflareWorkerURL {
		workerStr = i18n.Sprintf(
			"%s (官方公共调度器)",
			"%s (Official Public Dispatcher)",
			workerStr,
		)
	}
	fmt.Fprintf(w, i18n.T(
		"Worker 调度器\t%s\t负责自动注册与绑定域名的调度节点\n",
		"Worker Dispatcher\t%s\tDispatcher node for automatic domain registration and binding\n",
	), workerStr)

	// Invite Code
	codeStr := i18n.T("(留空，公开申请)", "(Empty; public provisioning)")
	if cfCfg.InviteCode != "" {
		codeStr = i18n.T("******** (已配置专属暗号)", "******** (Custom code configured)")
	}
	fmt.Fprintf(w, i18n.T(
		"调度器暗号\t%s\t私有 Worker 准入鉴权\n",
		"Dispatcher Invite Code\t%s\tAccess authentication for private Worker dispatchers\n",
	), codeStr)

	// Tunnel Mode & Token
	isRelayMode := hasCache && cached.EffectiveMode() == ModeRelayV1
	if isRelayMode {
		fmt.Fprintln(w, i18n.T(
			"传输模式\t🔐 E2EE 端到端加密中继池 (relay_v1)\t零知识加密透传，自动优选最快 VPS 节点",
			"Transport Mode\t🔐 E2EE Relay Pool (relay_v1)\tZero-knowledge encrypted pass-through; auto-selects fastest VPS node",
		))
	}

	tokenDesc := i18n.T("(由 Worker 自动管理)", "(Managed automatically by Worker)")
	if cfCfg.Token != "" {
		tokenDesc = i18n.T("已手动指定自定义 Token", "Manual custom token configured")
	} else if hasCache && cached.TunnelName != "" {
		tokenDesc = i18n.Sprintf("已分配隧道: %s", "Assigned tunnel: %s", cached.TunnelName)
	}
	if isRelayMode {
		fmt.Fprintf(w, i18n.T(
			"隧道凭据\t%s\tE2EE 中继节点池鉴权信息\n",
			"Tunnel Credentials\t%s\tE2EE relay pool authentication info\n",
		), tokenDesc)
	} else {
		fmt.Fprintf(w, i18n.T(
			"隧道凭据\t%s\tCloudflare Tunnel 鉴权信息\n",
			"Tunnel Credentials\t%s\tCloudflare Tunnel authentication info\n",
		), tokenDesc)
	}

	// Binary
	if isRelayMode {
		fmt.Fprintln(w, i18n.T(
			"穿透引擎\t✅ 内置 E2EE 中继引擎 (无需下载 cloudflared)\t零外部二进制依赖",
			"Tunnel Engine\t✅ Built-in E2EE Relay Engine (no cloudflared required)\tZero external binary dependencies",
		))
	} else {
		binDesc := i18n.T(
			"❌ 未就绪 (启动网关或执行 mgy cf pull 自动下载)",
			"❌ Not ready (auto-downloaded on start or via mgy cf pull)",
		)
		if hasBin {
			binDesc = i18n.Sprintf("✅ 已就绪 (%s)", "✅ Ready (%s)", binPath)
		}
		fmt.Fprintf(w, i18n.T(
			"穿透引擎 (cloudflared)\t%s\t官方穿透核心程序\n",
			"Tunnel Engine (cloudflared)\t%s\tOfficial Cloudflare tunnel binary\n",
		), binDesc)
	}

	w.Flush()
	fmt.Fprintln(out, "================================================================================")

	if !cfCfg.Enabled {
		fmt.Fprintln(out, i18n.T(
			"💡 提示: 穿透功能当前处于关闭状态，外部设备无法通过专属 HTTPS 域名直连。",
			"💡 Tip: Public tunneling is currently disabled; external devices cannot connect via a dedicated HTTPS domain.",
		))
		fmt.Fprintln(out, i18n.T(
			"   -> 执行 `mgy cloudflare enable` 可快速开启。",
			"   -> Run `mgy cloudflare enable` to enable it quickly.",
		))
	} else if hasCache {
		fmt.Fprintln(out, i18n.T(
			"🎉 专属域名已就绪！启动网关 (执行 `mgy`) 后即可通过此域名在外网随时连回家中。",
			"🎉 Dedicated domain is ready! Start the gateway (`mgy`) to connect remotely anytime.",
		))
	} else {
		fmt.Fprintln(out, i18n.T(
			"💡 提示: 首次执行 `mgy` 启动网关时，将全自动完成域名分配与引擎预载，开箱即用。",
			"💡 Tip: On first launch of `mgy`, domain provisioning and engine setup run automatically out of the box.",
		))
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
		fmt.Fprintf(errOut, i18n.T("❌ 更新配置失败: %v\n", "❌ Failed to update configuration: %v\n"), err)
		return
	}
	fmt.Fprintf(out, i18n.T(
		"✅ 已开启 Cloudflare 专属公网穿透。配置文件已更新: %s\n",
		"✅ Enabled Cloudflare dedicated public tunnel. Updated config: %s\n",
	), path)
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
		fmt.Fprintf(errOut, i18n.T("❌ 更新配置失败: %v\n", "❌ Failed to update configuration: %v\n"), err)
		return
	}
	fmt.Fprintf(out, i18n.T(
		"⏸️  已关闭 Cloudflare 专属穿透 (仅允许局域网或内网直连)。配置文件已更新: %s\n",
		"⏸️  Disabled Cloudflare public tunnel (LAN / local access only). Updated config: %s\n",
	), path)
}

func runCloudflareResetCmd() {
	runCloudflareResetIO(os.Stdout)
}

func runCloudflareResetIO(out io.Writer) {
	cachePath := filepath.Join(config.GetDataDir(), "cf_tunnel.json")
	if _, err := os.Stat(cachePath); err == nil {
		_ = os.Remove(cachePath)
		fmt.Fprintln(out, i18n.T(
			"✅ 已清除本地专属隧道凭据缓存 (cf_tunnel.json)。",
			"✅ Cleared local tunnel credential cache (cf_tunnel.json).",
		))
		fmt.Fprintln(out, i18n.T(
			"   下次启动网关 (`mgy`) 时，系统将自动向 Worker 申请一个全新的专属域名！",
			"   Next time you start the gateway (`mgy`), a fresh dedicated domain will be provisioned automatically!",
		))
	} else {
		fmt.Fprintln(out, i18n.T(
			"ℹ️  本地当前暂无隧道凭据缓存，无需清除。",
			"ℹ️  No local tunnel credential cache found; nothing to clear.",
		))
	}
}

func runCloudflareSetWorkerCmd(args []string) {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, i18n.T(
			"❌ 请提供 Worker 调度器 URL\n用法: mgy cloudflare set-worker <https://your-worker.dev>\n",
			"❌ Please provide a Worker dispatcher URL\nUsage: mgy cloudflare set-worker <https://your-worker.dev>\n",
		))
		os.Exit(1)
	}
	urlStr := strings.TrimRight(strings.TrimSpace(args[0]), "/")
	if !strings.HasPrefix(urlStr, "http://") && !strings.HasPrefix(urlStr, "https://") {
		fmt.Fprintln(os.Stderr, i18n.T(
			"❌ URL 格式无效，必须以 http:// 或 https:// 开头",
			"❌ Invalid URL format; must start with http:// or https://",
		))
		os.Exit(1)
	}

	updates := map[string]string{
		"CF_WORKER_URL": urlStr,
	}
	path, err := config.UpdateEnvVariables(updates)
	if err != nil {
		fmt.Fprintf(os.Stderr, i18n.T("❌ 更新配置失败: %v\n", "❌ Failed to update configuration: %v\n"), err)
		os.Exit(1)
	}
	fmt.Printf(i18n.T(
		"✅ 已设置 Worker 调度器地址为: %s\n",
		"✅ Set Worker dispatcher URL to: %s\n",
	), urlStr)
	fmt.Printf(i18n.T("   配置文件已更新: %s\n", "   Updated config: %s\n"), path)
}

func runCloudflareSetCodeCmd(args []string) {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, i18n.T(
			"❌ 请提供调度器邀请码/暗号\n用法: mgy cloudflare set-code <暗号>\n",
			"❌ Please provide a dispatcher invite code\nUsage: mgy cloudflare set-code <code>\n",
		))
		os.Exit(1)
	}
	code := strings.TrimSpace(args[0])
	updates := map[string]string{
		"CF_INVITE_CODE": code,
	}
	path, err := config.UpdateEnvVariables(updates)
	if err != nil {
		fmt.Fprintf(os.Stderr, i18n.T("❌ 更新配置失败: %v\n", "❌ Failed to update configuration: %v\n"), err)
		os.Exit(1)
	}
	fmt.Printf(i18n.T(
		"✅ 已成功设置 Worker 调度器邀请码。配置文件已更新: %s\n",
		"✅ Saved Worker dispatcher invite code. Updated config: %s\n",
	), path)
}

func runCloudflareSetTokenCmd(args []string) {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, i18n.T(
			"❌ 请提供 Tunnel Token\n用法: mgy cloudflare set-token <Token>\n",
			"❌ Please provide a Tunnel Token\nUsage: mgy cloudflare set-token <token>\n",
		))
		os.Exit(1)
	}
	token := strings.TrimSpace(args[0])
	updates := map[string]string{
		"CF_TUNNEL_TOKEN": token,
	}
	path, err := config.UpdateEnvVariables(updates)
	if err != nil {
		fmt.Fprintf(os.Stderr, i18n.T("❌ 更新配置失败: %v\n", "❌ Failed to update configuration: %v\n"), err)
		os.Exit(1)
	}
	fmt.Printf(i18n.T(
		"✅ 已成功配置手动 Tunnel Token。配置文件已更新: %s\n",
		"✅ Saved manual Tunnel Token. Updated config: %s\n",
	), path)
}

func runCloudflareInteractiveWizard() {
	runCloudflareInteractiveWizardIO(os.Stdin, os.Stdout, os.Stderr)
}

func runCloudflareInteractiveWizardIO(in io.Reader, out, errOut io.Writer) {
	reader := bufio.NewReader(in)

	fmt.Fprintln(out, "================================================================================")
	fmt.Fprintln(out, i18n.T(
		"☁️ Multigravity - Cloudflare 专属公网穿透配置向导",
		"☁️ Multigravity - Cloudflare Public Tunnel Setup Wizard",
	))
	fmt.Fprintln(out, "================================================================================")
	fmt.Fprintln(out, i18n.T(
		"Multigravity 内置全自动 Cloudflare 隧道调度引擎，可为您的网关全自动签发",
		"Multigravity includes a built-in automatic Cloudflare tunnel dispatcher that provisions",
	))
	fmt.Fprintln(out, i18n.T(
		"专属永久 HTTPS 二级域名，无需公网 IP、无需路由器端口映射，开箱即用。",
		"a dedicated permanent HTTPS subdomain with no public IP or router port forwarding required.",
	))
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

	fmt.Fprintln(out, i18n.T("📋 当前检测状态:", "📋 Current Detected Status:"))
	switchDesc := i18n.T("❌ 已关闭", "❌ Disabled")
	if cfCfg.Enabled {
		switchDesc = i18n.T("✅ 已开启", "✅ Enabled")
	}
	fmt.Fprintf(out, i18n.T(
		"   • 穿透功能开关:   %s\n",
		"   • Tunnel toggle:          %s\n",
	), switchDesc)
	domainDesc := i18n.T(
		"尚未分配 (首次启动自动申请)",
		"Not assigned yet (auto-provisioned on first launch)",
	)
	if hasCache {
		domainDesc = fmt.Sprintf("✅ %s", cached.URL)
	}
	fmt.Fprintf(out, i18n.T(
		"   • 专属 HTTPS 域名: %s\n",
		"   • Dedicated HTTPS domain: %s\n",
	), domainDesc)
	fmt.Fprintf(out, i18n.T(
		"   • 当前调度器地址: %s\n",
		"   • Current dispatcher URL: %s\n",
	), cfCfg.WorkerURL)
	fmt.Fprintf(out, i18n.T(
		"   • 配置文件位置:   %s\n",
		"   • Config file path:       %s\n",
	), config.GetActiveEnvPath())
	fmt.Fprintln(out, "--------------------------------------------------------------------------------")

	// Step 1: Enable Tunnel
	fmt.Fprint(out, i18n.T(
		"[1/3] 是否启用 Cloudflare 专属公网穿透？(输入 Y 开启 / N 保持关闭) [Y]: ",
		"[1/3] Enable Cloudflare dedicated public tunnel? (Y to enable / N to keep disabled) [Y]: ",
	))
	enableInput, _ := reader.ReadString('\n')
	enableInput = strings.TrimSpace(strings.ToLower(enableInput))
	targetEnabled := "1"
	if enableInput == "n" || enableInput == "no" {
		targetEnabled = "0"
	}

	// Step 2: Worker URL
	fmt.Fprintf(out, i18n.T(
		"\n[2/3] Cloudflare Worker 调度器地址 [回车保持默认: %s]: ",
		"\n[2/3] Cloudflare Worker dispatcher URL [Enter to keep: %s]: ",
	), cfCfg.WorkerURL)
	workerInput, _ := reader.ReadString('\n')
	workerInput = strings.TrimSpace(workerInput)
	targetWorker := cfCfg.WorkerURL
	if workerInput != "" {
		targetWorker = strings.TrimRight(workerInput, "/")
	}

	// Step 3: Invite Code
	codeHint := i18n.T("(留空公开申请)", "(leave blank for public provisioning)")
	if cfCfg.InviteCode != "" {
		codeHint = i18n.Sprintf("(当前: %s，回车保持)", "(current: %s, Enter to keep)", cfCfg.InviteCode)
	}
	fmt.Fprintf(out, i18n.T(
		"\n[3/3] Worker 调度器暗号/邀请码 %s: ",
		"\n[3/3] Worker dispatcher invite code %s: ",
	), codeHint)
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

	fmt.Fprintln(out, i18n.T("\n💾 正在保存配置...", "\n💾 Saving configuration..."))
	path, err := config.UpdateEnvVariables(updates)
	if err != nil {
		fmt.Fprintf(errOut, i18n.T("❌ 保存配置失败: %v\n", "❌ Failed to save configuration: %v\n"), err)
		return
	}
	fmt.Fprintf(out, i18n.T("✅ 配置已成功保存至 %s！\n", "✅ Configuration saved to %s!\n"), path)
	fmt.Fprintln(out, "--------------------------------------------------------------------------------")

	// Optional Reset Domain
	if hasCache {
		fmt.Fprintf(out, i18n.T(
			"🔄 当前已绑定专属域名: %s\n",
			"🔄 Currently bound dedicated domain: %s\n",
		), cached.URL)
		fmt.Fprint(out, i18n.T(
			"是否需要重置并更换为一个全新的专属域名？[y/N]: ",
			"Reset and provision a brand-new dedicated domain instead? [y/N]: ",
		))
		resetInput, _ := reader.ReadString('\n')
		resetInput = strings.TrimSpace(strings.ToLower(resetInput))
		if resetInput == "y" || resetInput == "yes" {
			_ = os.Remove(cachePath)
			fmt.Fprintln(out, i18n.T(
				"✅ 历史凭据已重置，下次启动网关时将自动分配新域名。",
				"✅ Cleared cached credentials. A new domain will be assigned on next gateway launch.",
			))
		} else {
			fmt.Fprintln(out, i18n.T("保留现有专属域名。", "Keeping existing dedicated domain."))
		}
	} else if targetEnabled == "1" {
		fmt.Fprintln(out, i18n.T(
			"🚀 提示: 穿透已就绪！首次运行 `mgy` 时，调度引擎将自动为您分配专属域名并启动。",
			"🚀 Tip: Tunnel is ready! On first launch of `mgy`, a dedicated domain will be provisioned automatically.",
		))
	}

	fmt.Fprintln(out, "================================================================================")
	fmt.Fprintln(out, i18n.T("💡 配置完成！后续使用建议:", "💡 Setup complete! Next steps:"))
	fmt.Fprintln(out, i18n.T("   • 启动网关主服务:   mgy", "   • Start the gateway:        mgy"))
	fmt.Fprintln(out, i18n.T(
		"   • 查看穿透状态:     mgy cloudflare status (或 mgy cf status)",
		"   • Check tunnel status:      mgy cloudflare status (or mgy cf status)",
	))
	fmt.Fprintln(out, i18n.T("   • 移动端配对二维码: mgy pair", "   • Show mobile pairing QR:   mgy pair"))
	fmt.Fprintln(out, "================================================================================")
}
