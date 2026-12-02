package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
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

func runServiceCmd(args []string) {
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
		runServiceUninstall(rest)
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
		fmt.Fprint(os.Stderr, i18n.Sprintf5(
			"❌ 未知 service 子命令: %s\n\n",
			"❌ 未知 service 子指令: %s\n\n",
			"❌ Unknown service subcommand: %s\n\n",
			"❌ 不明な service サブコマンド: %s\n\n",
			"❌ Bilinmeyen service alt komutu: %s\n\n",
			args[0],
		))
		runServiceHelp()
		os.Exit(1)
	}
}

func newServiceManagerOrExit() service.Manager {
	mgr, err := service.NewManager()
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.Sprintf5(
			"❌ 当前系统不支持原生后台服务管理: %v\n",
			"❌ 目前系統不支援原生背景服務管理: %v\n",
			"❌ Native background service management is unavailable on this OS: %v\n",
			"❌ この OS ではネイティブバックグラウンドサービス管理を利用できません: %v\n",
			"❌ Bu işletim sisteminde yerel arka plan servis yönetimi kullanılamıyor: %v\n",
			err,
		))
		os.Exit(1)
	}
	return mgr
}

func printServiceError(action string, err error) {
	if errors.Is(err, service.ErrNotInstalled) {
		fmt.Fprintln(os.Stderr, i18n.T5(
			"⚠️  尚未安装 Multigravity 后台自启服务。请先执行: mgy service install",
			"⚠️  尚未安裝 Multigravity 背景自動啟動服務。請先執行: mgy service install",
			"⚠️  Multigravity background service is not installed yet. Run: mgy service install",
			"⚠️  Multigravity バックグラウンドサービスは未登録です。先に実行してください: mgy service install",
			"⚠️  Multigravity arka plan servisi henüz kurulmadı. Önce çalıştırın: mgy service install",
		))
		os.Exit(1)
	}
	if errors.Is(err, service.ErrElevationRequired) {
		fmt.Fprintln(os.Stderr, i18n.T5(
			"❌ 权限不足：当前操作涉及已提权的 Windows 任务计划，需要「管理员权限」。",
			"❌ 權限不足：目前操作涉及已提權的 Windows 工作排程，需要「管理員權限」。",
			"❌ Administrator privileges required to modify or remove the elevated Windows scheduled task.",
			"❌ 権限不足：管理者権限で登録された Windows 自動起動タスクを操作するには管理者権限が必要です。",
			"❌ Yükseltilmiş Windows zamanlanmış görevini değiştirmek veya kaldırmak için Yönetici ayrıcalıkları gerekir.",
		))
		fmt.Fprintln(os.Stderr, i18n.T5(
			"💡 请右键「Windows 终端 / PowerShell」选择「以管理员身份运行」，或直接执行以下提权命令：",
			"💡 請右鍵「Windows 終端機 / PowerShell」選擇「以系統管理員身分執行」，或直接執行以下提權指令：",
			"💡 Open PowerShell as Administrator, or run this one-liner to elevate:",
			"💡 管理者として PowerShell を開くか、以下のコマンドで昇格実行してください：",
			"💡 PowerShell'i Yönetici olarak açın veya yükseltmek için şu tek satırlık komutu çalıştırın:",
		))
		fmt.Fprintf(os.Stderr, "   Start-Process powershell -Verb RunAs -ArgumentList \"-NoExit\",\"-Command\",\"mgy service %s\"\n", action)
		os.Exit(1)
	}
	fmt.Fprint(os.Stderr, i18n.Sprintf5(
		"❌ 执行 `mgy service %s` 失败: %v\n",
		"❌ 執行 `mgy service %s` 失敗: %v\n",
		"❌ Failed to run `mgy service %s`: %v\n",
		"❌ `mgy service %s` の実行に失敗しました: %v\n",
		"❌ `mgy service %s` çalıştırılamadı: %v\n",
		action, err,
	))
	os.Exit(1)
}

func runServiceInstall(args []string) {
	fs := flag.NewFlagSet("service install", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = runServiceHelp

	modeFlag := fs.String("mode", "run", i18n.T5("运行模式: run / hub / node", "執行模式: run / hub / node", "Gateway mode: run / hub / node", "動作モード: run / hub / node", "Gateway modu: run / hub / node"))
	portFlag := fs.Int("port", 0, i18n.T5("固定监听端口（默认 0，启动时动态读取 ~/.multigravity/.env）", "固定監聽連接埠（預設 0，啟動時動態讀取 ~/.multigravity/.env）", "Fixed listen port (default 0: read dynamically from ~/.multigravity/.env)", "固定待受ポート（既定 0: 起動時に ~/.multigravity/.env から動的読込）", "Sabit dinleme portu (varsayılan 0: ~/.multigravity/.env dosyasından dinamik okunur)"))
	hostFlag := fs.String("host", "", i18n.T5("固定监听地址（默认留空动态读取 .env）", "固定監聽位址（預設留空動態讀取 .env）", "Fixed bind host (default empty: read dynamically from .env)", "固定バインドアドレス（既定空欄: .env から動的読込）", "Sabit bağlanma adresi (boş bırakılırsa .env dosyasından dinamik okunur)"))
	ipv6Flag := fs.Bool("ipv6", false, i18n.T5("启用 IPv4/IPv6 双栈监听（默认留空由 .env MULTIGRAVITY_ENABLE_IPV6 决定）", "啟用 IPv4/IPv6 雙堆疊監聽（預設留空由 .env MULTIGRAVITY_ENABLE_IPV6 決定）", "Enable IPv4/IPv6 dual-stack listening (default omitted: read dynamically from .env MULTIGRAVITY_ENABLE_IPV6)", "IPv4/IPv6 デュアルスタック待受を有効化（既定は .env の MULTIGRAVITY_ENABLE_IPV6 に従う）", "IPv4/IPv6 çift yığın dinlemeyi etkinleştir (varsayılan: .env MULTIGRAVITY_ENABLE_IPV6)"))
	headlessFlag := fs.Bool("headless", false, i18n.T5("无头 Hub 模式（仅 -mode hub 时生效）", "無頭 Hub 模式（僅 -mode hub 時生效）", "Headless Hub mode (only for -mode hub)", "ヘッドレス Hub モード（-mode hub 時のみ有効）", "Headless Hub modu (yalnızca -mode hub ile)"))
	nameFlag := fs.String("name", "", i18n.T5("Hub 或 Node 显示名称", "Hub 或 Node 顯示名稱", "Hub or Node display name", "Hub または Node の表示名", "Hub veya Node görünen adı"))
	hubURLFlag := fs.String("hub", "", i18n.T5("Node 模式目标 Hub 地址", "Node 模式目標 Hub 位址", "Target Hub URL for node mode", "Node モード接続先 Hub URL", "Node modu için hedef Hub URL'si"))
	noDiscFlag := fs.Bool("no-discovery", false, i18n.T5("关闭局域网 UDP 自动发现", "關閉區域網路 UDP 自動探索", "Disable LAN UDP auto-discovery", "LAN UDP 自動検出を無効化", "Yerel ağ UDP otomatik keşfini kapat"))
	logonOnlyFlag := fs.Bool("logon-only", false, i18n.T5("仅 Windows：改为登录后静默启动（Interactive + conhost --headless），而非开机前 S4U", "僅 Windows：改為登入後靜默啟動（Interactive + conhost --headless），而非開機前 S4U", "Windows only: run silently on user logon (Interactive + conhost --headless) instead of S4U boot trigger", "Windows 専用: ログオン時ヘッドレス起動（Interactive + conhost --headless）に切替", "Yalnızca Windows: S4U önyükleme yerine oturum açılışında sessiz çalıştır (Interactive + conhost --headless)"))
	noStartFlag := fs.Bool("no-start", false, i18n.T5("仅注册开机自启，不立即启动服务", "僅註冊開機自動啟動，不立即啟動服務", "Register auto-start without starting immediately", "自動起動の登録のみ行い即時起動しない", "Hemen başlatmadan yalnızca otomatik başlatmayı kaydet"))
	binaryFlag := fs.String("binary", "", i18n.T5("自定义 mgy 可执行文件路径（默认自动识别当前二进制）", "自訂 mgy 執行檔路徑（預設自動識別目前執行檔）", "Custom path to mgy binary (defaults to current executable)", "カスタム mgy 実行ファイルパス（既定は現在のバイナリ）", "Özel mgy ikili dosya yolu (varsayılan: mevcut çalıştırılabilir dosya)"))

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return
		}
		os.Exit(1)
	}

	binPath, err := service.ResolveBinaryPath(*binaryFlag)
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.Sprintf5(
			"❌ 无法定位 mgy 可执行文件: %v\n",
			"❌ 無法定位 mgy 執行檔: %v\n",
			"❌ Failed to locate mgy binary: %v\n",
			"❌ mgy 実行ファイルを特定できませんでした: %v\n",
			"❌ mgy ikili dosyası bulunamadı: %v\n",
			err,
		))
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
		NoStart:          *noStartFlag,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	res, err := mgr.Install(ctx, cfg)
	if err != nil {
		printServiceError("install", err)
	}

	fmt.Println()
	fmt.Println(i18n.T5(
		"✅ Multigravity (mgy) 开机自动接管服务已安装就绪！",
		"✅ Multigravity (mgy) 開機自動接管服務已安裝就緒！",
		"✅ Multigravity (mgy) auto-start background service installed!",
		"✅ Multigravity (mgy) の自動起動バックグラウンドサービスを登録しました！",
		"✅ Multigravity (mgy) otomatik başlayan arka plan servisi kuruldu!",
	))
	fmt.Println("--------------------------------------------------")
	fmt.Printf("  %-14s %s\n", i18n.T5("托管引擎:", "託管引擎:", "Backend:", "バックエンド:", "Altyapı:"), res.Backend)
	fmt.Printf("  %-14s %s\n", i18n.T5("服务名称:", "服務名稱:", "Service:", "サービス名:", "Servis:"), res.Name)
	fmt.Printf("  %-14s %s\n", i18n.T5("配置位置:", "設定位置:", "Config:", "設定先:", "Yapılandırma:"), res.ConfigPath)
	fmt.Printf("  %-14s %s\n", i18n.T5("执行程序:", "執行程式:", "Binary:", "バイナリ:", "İkili dosya:"), res.BinaryPath)
	fmt.Printf("  %-14s %s\n", i18n.T5("启动参数:", "啟動參數:", "Args:", "引数:", "Argümanlar:"), strings.Join(res.Args, " "))
	fmt.Printf("  %-14s %s\n", i18n.T5("日志文件:", "日誌檔案:", "Log file:", "ログファイル:", "Günlük:"), res.LogPath)
	if res.Note != "" {
		fmt.Printf("  %-14s %s\n", i18n.T5("提示:", "提示:", "Note:", "補足:", "Not:"), res.Note)
	}
	fmt.Println("--------------------------------------------------")

	if res.Started {
		probePort := *portFlag
		if probePort <= 0 {
			probePort = defaultPort()
		}
		healthy := waitForGatewayHealth(probePort, 3*time.Second)
		if healthy {
			fmt.Print(i18n.Sprintf5(
				"🚀 后台网关已启动并响应健康检查 (http://127.0.0.1:%d)\n",
				"🚀 背景閘道已啟動並回應健康檢查 (http://127.0.0.1:%d)\n",
				"🚀 Background gateway is running and healthy (http://127.0.0.1:%d)\n",
				"🚀 バックグラウンドゲートウェイが起動し正常応答しています (http://127.0.0.1:%d)\n",
				"🚀 Arka plan Gateway çalışıyor ve sağlıklı (http://127.0.0.1:%d)\n",
				probePort,
			))
		} else {
			fmt.Println(i18n.T5(
				"⏳ 已触发后台启动，可稍后运行 `mgy service status` 或 `mgy service logs` 查看状态。",
				"⏳ 已觸發背景啟動，可稍後執行 `mgy service status` 或 `mgy service logs` 檢視狀態。",
				"⏳ Background start triggered; run `mgy service status` or `mgy service logs` to inspect.",
				"⏳ バックグラウンド起動を開始しました。`mgy service status` または `mgy service logs` で確認できます。",
				"⏳ Arka plan başlatması tetiklendi; incelemek için `mgy service status` veya `mgy service logs` çalıştırın.",
			))
		}
	}

	fmt.Println(i18n.T5(
		"💡 常用管理: `mgy pair` 随时获取扫码配对码 · `mgy service status` 查状态 · `mgy service logs -f` 看日志 · `mgy service uninstall` 取消接管",
		"💡 常用管理: `mgy pair` 隨時取得掃碼配對碼 · `mgy service status` 查狀態 · `mgy service logs -f` 看日誌 · `mgy service uninstall` 取消接管",
		"💡 Quick tips: `mgy pair` to pair devices · `mgy service status` · `mgy service logs -f` · `mgy service uninstall` to remove",
		"💡 操作ヒント: `mgy pair` でペアリング · `mgy service status` · `mgy service logs -f` · `mgy service uninstall` で解除",
		"💡 Hızlı ipuçları: cihaz eşleştirmek için `mgy pair` · `mgy service status` · `mgy service logs -f` · kaldırmak için `mgy service uninstall`",
	))
	fmt.Println()
}

func runServiceUninstall(args []string) {
	if hasHelpArg(args) {
		runServiceHelp()
		return
	}
	mgr := newServiceManagerOrExit()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	removed, err := mgr.Uninstall(ctx)
	if err != nil {
		printServiceError("uninstall", err)
	}
	if !removed {
		fmt.Println(i18n.T5(
			"ℹ️  未检测到已安装的 Multigravity 后台自启服务，无需卸载。",
			"ℹ️  未偵測到已安裝的 Multigravity 背景自動啟動服務，無需解除安裝。",
			"ℹ️  Multigravity background service is not installed; nothing to remove.",
			"ℹ️  Multigravity バックグラウンドサービスは登録されていません。",
			"ℹ️  Multigravity arka plan servisi kurulu değil; kaldırılacak bir şey yok.",
		))
		return
	}
	fmt.Print(i18n.Sprintf5(
		"✅ 已停止并移除后台自启服务 (%s: %s)\n",
		"✅ 已停止並移除背景自動啟動服務 (%s: %s)\n",
		"✅ Stopped and removed background service (%s: %s)\n",
		"✅ バックグラウンドサービスを停止・削除しました (%s: %s)\n",
		"✅ Arka plan servisi durduruldu ve kaldırıldı (%s: %s)\n",
		mgr.BackendName(), mgr.ServiceName(),
	))
}

func runServiceAction(action string, args []string) {
	if hasHelpArg(args) {
		runServiceHelp()
		return
	}
	mgr := newServiceManagerOrExit()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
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
		fmt.Println(i18n.T5("✅ 已启动 Multigravity 后台服务。", "✅ 已啟動 Multigravity 背景服務。", "✅ Started Multigravity background service.", "✅ Multigravity バックグラウンドサービスを起動しました。", "✅ Multigravity arka plan servisi başlatıldı."))
	case "stop":
		fmt.Println(i18n.T5("⏹️  已停止 Multigravity 后台服务。", "⏹️  已停止 Multigravity 背景服務。", "⏹️  Stopped Multigravity background service.", "⏹️  Multigravity バックグラウンドサービスを停止しました。", "⏹️  Multigravity arka plan servisi durduruldu."))
	case "restart":
		fmt.Println(i18n.T5("🔄 已重启 Multigravity 后台服务。", "🔄 已重新啟動 Multigravity 背景服務。", "🔄 Restarted Multigravity background service.", "🔄 Multigravity バックグラウンドサービスを再起動しました。", "🔄 Multigravity arka plan servisi yeniden başlatıldı."))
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
	portFlag := fs.Int("port", defaultPort(), i18n.T5("健康检查探测端口", "健康檢查偵測連接埠", "Port for local health probe", "ヘルスチェック用ポート", "Yerel sağlık kontrolü portu"))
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
	fmt.Println(i18n.T5(
		"🛡️  Multigravity (mgy) 后台自启服务状态",
		"🛡️  Multigravity (mgy) 背景自動啟動服務狀態",
		"🛡️  Multigravity (mgy) Background Service Status",
		"🛡️  Multigravity (mgy) バックグラウンドサービス状態",
		"🛡️  Multigravity (mgy) Arka Plan Servis Durumu",
	))
	fmt.Println("--------------------------------------------------")
	fmt.Printf("  %-14s %s\n", i18n.T5("托管引擎:", "託管引擎:", "Backend:", "バックエンド:", "Altyapı:"), st.Backend)
	fmt.Printf("  %-14s %s\n", i18n.T5("服务名称:", "服務名稱:", "Service:", "サービス名:", "Servis:"), st.Name)
	if st.Installed {
		fmt.Printf("  %-14s %s\n", i18n.T5("安装状态:", "安裝狀態:", "Installed:", "登録状態:", "Kurulum:"), i18n.T5("✅ 已注册开机自启", "✅ 已註冊開機自動啟動", "✅ Installed (auto-start enabled)", "✅ 登録済み（自動起動有効）", "✅ Kurulu (otomatik başlatma etkin)"))
	} else {
		fmt.Printf("  %-14s %s\n", i18n.T5("安装状态:", "安裝狀態:", "Installed:", "登録状態:", "Kurulum:"), i18n.T5("⚪ 未安装", "⚪ 未安裝", "⚪ Not installed", "⚪ 未登録", "⚪ Kurulu değil"))
	}
	if st.Running {
		pidText := ""
		if st.PID > 0 {
			pidText = fmt.Sprintf(" (PID %d)", st.PID)
		}
		fmt.Printf("  %-14s %s%s\n", i18n.T5("运行状态:", "執行狀態:", "Running:", "稼働状態:", "Çalışma:"), i18n.T5("🟢 运行中", "🟢 執行中", "🟢 Running", "🟢 実行中", "🟢 Çalışıyor"), pidText)
	} else {
		fmt.Printf("  %-14s %s (%s)\n", i18n.T5("运行状态:", "執行狀態:", "Running:", "稼働状態:", "Çalışma:"), i18n.T5("🔴 未运行", "🔴 未執行", "🔴 Stopped", "🔴 停止中", "🔴 Durduruldu"), st.State)
	}
	if healthy {
		verText := ""
		if liveVer != "" {
			verText = " v" + strings.TrimPrefix(liveVer, "v")
		}
		fmt.Printf("  %-14s %s (127.0.0.1:%d%s)\n", i18n.T5("网关探活:", "閘道探活:", "Gateway:", "ゲートウェイ:", "Gateway:"), i18n.T5("🟢 在线", "🟢 線上", "🟢 Healthy", "🟢 正常", "🟢 Sağlıklı"), *portFlag, verText)
	} else {
		fmt.Printf("  %-14s %s (127.0.0.1:%d)\n", i18n.T5("网关探活:", "閘道探活:", "Gateway:", "ゲートウェイ:", "Gateway:"), i18n.T5("⚪ 未响应", "⚪ 未回應", "⚪ Unreachable", "⚪ 未応答", "⚪ Ulaşılamıyor"), *portFlag)
	}
	if st.Detail != "" {
		fmt.Printf("  %-14s %s\n", i18n.T5("策略详情:", "原則詳情:", "Policy:", "設定詳細:", "Politika:"), st.Detail)
	}
	if st.BinaryPath != "" {
		fmt.Printf("  %-14s %s\n", i18n.T5("执行程序:", "執行程式:", "Binary:", "バイナリ:", "İkili dosya:"), st.BinaryPath)
	}
	fmt.Printf("  %-14s %s\n", i18n.T5("配置位置:", "設定位置:", "Config:", "設定先:", "Yapılandırma:"), st.ConfigPath)
	fmt.Printf("  %-14s %s\n", i18n.T5("日志文件:", "日誌檔案:", "Log file:", "ログファイル:", "Günlük:"), st.LogPath)
	fmt.Println("--------------------------------------------------")
	if !st.Installed {
		if runtime.GOOS == "windows" {
			fmt.Println(i18n.T5(
				"💡 提示: 执行 `mgy service install` 即可免管理员开启无黑框后台自启（如需开机登录前 S4U 提前接管，请以管理员身份运行）。",
				"💡 提示: 執行 `mgy service install` 即可免管理員開啟無黑框背景自動啟動（如需開機登入前 S4U 提前接管，請以管理員身分執行）。",
				"💡 Tip: Run `mgy service install` to enable headless auto-start without Admin rights (run as Administrator for pre-logon S4U startup).",
				"💡 ヒント: 管理者権限なしで `mgy service install` を実行できます（ログオン前 S4U 起動には管理者実行が必要です）。",
				"💡 İpucu: Yönetici izni olmadan sessiz otomatik başlatmayı açmak için `mgy service install` çalıştırın (oturum öncesi S4U için Yönetici olarak çalıştırın).",
			))
		} else {
			fmt.Println(i18n.T5(
				"💡 提示: 执行 `mgy service install` 即可注册开机自动接管后台守护服务。",
				"💡 提示: 執行 `mgy service install` 即可註冊開機自動接管背景守護服務。",
				"💡 Tip: Run `mgy service install` to register the native auto-start background daemon.",
				"💡 ヒント: `mgy service install` で自動起動バックグラウンドサービスを登録できます。",
				"💡 İpucu: Yerel otomatik başlayan arka plan servisini kaydetmek için `mgy service install` çalıştırın.",
			))
		}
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

	linesFlag := fs.Int("n", 80, i18n.T5("显示末尾日志行数", "顯示末尾日誌行數", "Number of trailing log lines to show", "表示する末尾ログ行数", "Gösterilecek son günlük satır sayısı"))
	followFlag := fs.Bool("f", false, i18n.T5("持续实时跟踪日志输出 (Ctrl+C 退出)", "持續即時追蹤日誌輸出 (Ctrl+C 結束)", "Follow live log output (Ctrl+C to exit)", "ログ出力をリアルタイム追従 (Ctrl+C で終了)", "Canlı günlük çıktısını takip et (çıkmak için Ctrl+C)"))
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return
		}
		os.Exit(1)
	}

	mgr := newServiceManagerOrExit()
	logPath := mgr.LogPath()
	if _, err := os.Stat(logPath); os.IsNotExist(err) {
		fmt.Fprint(os.Stderr, i18n.Sprintf5(
			"ℹ️  尚未找到服务日志文件: %s\n   请先启动后台服务（mgy service install / start）。\n",
			"ℹ️  尚未找到服務日誌檔案: %s\n   請先啟動背景服務（mgy service install / start）。\n",
			"ℹ️  Service log file not found yet: %s\n   Start the background service first (mgy service install / start).\n",
			"ℹ️  サービスログファイルがまだありません: %s\n   先にサービスを起動してください (mgy service install / start)。\n",
			"ℹ️  Servis günlük dosyası henüz bulunamadı: %s\n   Önce arka plan servisini başlatın (mgy service install / start).\n",
			logPath,
		))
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
	if i18n.IsZh() {
		fmt.Print(`🛡️  Multigravity (mgy) - 开机自动接管与后台守护服务管理

支持平台原生托管引擎:
  • Windows: 任务计划程序 / HKCU Run (普通用户免管理员自动降级无黑框登录自启；管理员默认 S4U 开机自启 + 崩溃自动拉起)
  • macOS:   launchd (~/Library/LaunchAgents/com.multigravity.gateway.plist，RunAtLoad + KeepAlive)
  • Linux:   systemd --user (~/.config/systemd/user/mgy.service，Restart=always)

用法:
  mgy service [子命令] [参数]

子命令:
  install [参数]    安装并立即启动开机自动接管后台服务 (别名: enable)
  uninstall         停止并彻底移除开机自启服务 (别名: remove / disable)
  start             启动已安装的后台服务
  stop              停止后台服务
  restart           重启后台服务 (更新 mgy 或修改 .env 后推荐使用)
  status            查看后台服务注册与实时探活状态 (默认子命令)
  logs [-n 80] [-f] 查看后台服务日志 (-f 实时跟踪)
  help              显示此帮助信息

install 可选参数:
  -mode <run|hub|node>  运行模式 (默认: run)
  -port <端口号>        固定监听端口 (默认留空动态读取 ~/.multigravity/.env)
  -host <主机/IP>       固定监听地址 (默认留空动态读取 .env)
  -ipv6                 启用 IPv4/IPv6 双栈监听 (默认动态读取 .env)
  -headless             无头 Hub 模式 (仅 -mode hub)
  -name <名称>          Hub / Node 显示名称
  -hub <URL>            Node 模式目标 Hub 地址
  -no-discovery         关闭局域网 UDP 自动发现
  -logon-only           仅 Windows：改为登录后静默启动 (Interactive + conhost --headless)
  -no-start             仅注册开机自启，不立即启动
  -binary <路径>        指定自定义 mgy 可执行文件路径

示例:
  mgy service install                      # 一键注册并启动常规后台网关
  mgy service install -mode hub -headless  # 在服务器/NAS 上注册无头 Hub 守护
  mgy service status                       # 查看守护与探活状态
  mgy service logs -f                      # 实时查看后台日志
  mgy service restart                      # 升级后重启后台服务
  mgy service uninstall                    # 取消开机自动接管
`)
	} else if i18n.IsZhHant() {
		fmt.Print(`🛡️  Multigravity (mgy) - 開機自動接管與背景守護服務管理

支援平台原生託管引擎:
  • Windows: 工作排程器 / HKCU Run (一般使用者免管理員自動降級無黑框登入自啟；管理員預設 S4U 開機自啟 + 異常自動重啟)
  • macOS:   launchd (~/Library/LaunchAgents/com.multigravity.gateway.plist，RunAtLoad + KeepAlive)
  • Linux:   systemd --user (~/.config/systemd/user/mgy.service，Restart=always)

用法:
  mgy service [子指令] [參數]

子指令:
  install [參數]    安裝並立即啟動開機自動接管背景服務 (別名: enable)
  uninstall         停止並徹底移除開機自動啟動服務 (別名: remove / disable)
  start             啟動已安裝的背景服務
  stop              停止背景服務
  restart           重新啟動背景服務 (更新 mgy 或修改 .env 後推薦使用)
  status            檢視背景服務註冊與即時探活狀態 (預設子指令)
  logs [-n 80] [-f] 檢視背景服務日誌 (-f 即時追蹤)
  help              顯示此說明資訊

install 可選參數:
  -mode <run|hub|node>  執行模式 (預設: run)
  -port <連接埠>        固定監聽連接埠 (預設留空動態讀取 ~/.multigravity/.env)
  -host <主機/IP>       固定監聽位址 (預設留空動態讀取 .env)
  -ipv6                 啟用 IPv4/IPv6 雙堆疊監聽 (預設動態讀取 .env)
  -headless             無頭 Hub 模式 (僅 -mode hub)
  -name <名稱>          Hub / Node 顯示名稱
  -hub <URL>            Node 模式目標 Hub 位址
  -no-discovery         關閉區域網路 UDP 自動探索
  -logon-only           僅 Windows：改為登入後靜默啟動 (Interactive + conhost --headless)
  -no-start             僅註冊開機自動啟動，不立即啟動
  -binary <路徑>        指定自訂 mgy 執行檔路徑

範例:
  mgy service install                      # 一鍵註冊並啟動常規背景閘道
  mgy service install -mode hub -headless  # 在伺服器/NAS 上註冊無頭 Hub 守護服務
  mgy service status                       # 檢視守護與探活狀態
  mgy service logs -f                      # 即時檢視背景日誌
  mgy service restart                      # 升級後重新啟動背景服務
  mgy service uninstall                    # 取消開機自動接管
`)
	} else if i18n.IsJa() {
		fmt.Print(`🛡️  Multigravity (mgy) - 自動起動バックグラウンドサービス管理

対応ネイティブバックエンド:
  • Windows: タスク スケジューラ / HKCU Run (一般ユーザーは管理者不要でヘッドレス自動起動；管理者は既定 S4U + 障害時自動再起動)
  • macOS:   launchd (~/Library/LaunchAgents/com.multigravity.gateway.plist, RunAtLoad + KeepAlive)
  • Linux:   systemd --user (~/.config/systemd/user/mgy.service, Restart=always)

使い方:
  mgy service [サブコマンド] [オプション]

サブコマンド:
  install [オプション]  自動起動サービスを登録して起動 (別名: enable)
  uninstall             自動起動サービスを停止・削除 (別名: remove / disable)
  start                 サービスを起動
  stop                  サービスを停止
  restart               サービスを再起動 (アップデートや .env 変更後に推奨)
  status                サービス状態とヘルスチェックを表示 (デフォルト)
  logs [-n 80] [-f]     サービスログを表示 (-f でリアルタイム追従)
  help                  このヘルプを表示

install オプション:
  -mode <run|hub|node>  動作モード (デフォルト: run)
  -port <番号>          待受ポートを固定 (既定では .env から動的読込)
  -host <ホスト/IP>     バインド先を固定 (既定では .env から動的読込)
  -ipv6                 IPv4/IPv6 デュアルスタック待受を有効化 (既定では .env から動的読込)
  -headless             ヘッドレス Hub モード (-mode hub 用)
  -name <名前>          Hub / Node 表示名
  -hub <URL>            Node モード接続先 Hub URL
  -no-discovery         LAN UDP 自動検出を無効化
  -logon-only           Windows 専用: ログオン時ヘッドレス起動 (Interactive) に切替
  -no-start             登録のみ行い即時起動しない
  -binary <パス>        任意の mgy バイナリを指定
`)
	} else if i18n.IsTr() {
		fmt.Print(`🛡️  Multigravity (mgy) - Yerel Otomatik Başlayan Arka Plan Servis Yöneticisi

Yerel işletim sistemi altyapıları:
  • Windows: Görev Zamanlayıcı / HKCU Run (standart kullanıcılar için yönetici izinsiz sessiz başlangıç; yönetici için S4U önyükleme + oturum açılışı)
  • macOS:   launchd (~/Library/LaunchAgents/com.multigravity.gateway.plist, RunAtLoad + KeepAlive)
  • Linux:   systemd --user (~/.config/systemd/user/mgy.service, Restart=always)

Kullanım:
  mgy service [alt-komut] [bayraklar]

Alt Komutlar:
  install [bayraklar]  Otomatik başlayan arka plan servisini kaydet ve başlat (takma ad: enable)
  uninstall            Arka plan servisini durdur ve kaldır (takma adlar: remove, disable)
  start                Kurulu arka plan servisini başlat
  stop                 Arka plan servisini durdur
  restart              Arka plan servisini yeniden başlat (güncelleme veya .env düzenlemesi sonrası önerilir)
  status               Servis kaydını ve canlı sağlık durumunu göster (varsayılan)
  logs [-n 80] [-f]    Servis günlüklerini göster (canlı takip için -f)
  help                 Bu yardım mesajını göster

Install Bayrakları:
  -mode <run|hub|node>  Gateway modu (varsayılan: run)
  -port <numara>        Sabit dinleme portu (varsayılan: ~/.multigravity/.env dosyasından dinamik yüklenir)
  -host <ana-bilgisayar/IP> Sabit bağlanma adresi (varsayılan: .env dosyasından dinamik yüklenir)
  -ipv6                 IPv4/IPv6 çift yığın dinlemeyi etkinleştir (varsayılan: .env dosyasından dinamik yüklenir)
  -headless             Headless Hub modu (-mode hub ile)
  -name <ad>            Hub veya Node görünen adı
  -hub <URL>            Hedef Hub URL'si (-mode node ile)
  -no-discovery         Yerel ağ UDP otomatik keşfini kapat
  -logon-only           Yalnızca Windows: oturum açılışında sessiz çalıştır (Interactive + conhost --headless)
  -no-start             Hemen başlatmadan yalnızca kaydet
  -binary <yol>         mgy çalıştırılabilir dosya yolunu geçersiz kıl

Örnekler:
  mgy service install
  mgy service install -mode hub -headless
  mgy service status
  mgy service logs -f
  mgy service restart
  mgy service uninstall
`)
	} else {
		fmt.Print(`🛡️  Multigravity (mgy) - Native Auto-Start Background Service Manager

Native OS backends:
  • Windows: Task Scheduler / HKCU Run (zero-admin headless logon fallback for standard users; S4U boot+logon when elevated)
  • macOS:   launchd (~/Library/LaunchAgents/com.multigravity.gateway.plist, RunAtLoad + KeepAlive)
  • Linux:   systemd --user (~/.config/systemd/user/mgy.service, Restart=always)

Usage:
  mgy service [subcommand] [flags]

Subcommands:
  install [flags]   Register and start the auto-start background service (alias: enable)
  uninstall         Stop and remove the background service (aliases: remove, disable)
  start             Start the installed background service
  stop              Stop the background service
  restart           Restart the background service (recommended after updates or .env edits)
  status            Show service registration and live health status (default)
  logs [-n 80] [-f] Show service logs (-f to follow live)
  help              Show this help message

Install Flags:
  -mode <run|hub|node>  Gateway mode (default: run)
  -port <number>        Fixed listen port (default: dynamically loaded from ~/.multigravity/.env)
  -host <host/IP>       Fixed bind host (default: dynamically loaded from .env)
  -ipv6                 Enable IPv4/IPv6 dual-stack listening (default: dynamically loaded from .env)
  -headless             Headless Hub mode (with -mode hub)
  -name <name>          Hub or Node display name
  -hub <URL>            Target Hub URL (with -mode node)
  -no-discovery         Disable LAN UDP auto-discovery
  -logon-only           Windows only: run silently on user logon (Interactive + conhost --headless)
  -no-start             Register without starting immediately
  -binary <path>        Override path to mgy executable

Examples:
  mgy service install
  mgy service install -mode hub -headless
  mgy service status
  mgy service logs -f
  mgy service restart
  mgy service uninstall
`)
	}
}
