package main

import (
	"bufio"
	"bytes"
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
	"antigravity-mobile/internal/localtls"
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
	if i18n.IsZh() {
		fmt.Printf(`Multigravity Hub 多机聚合模式 (mgy hub / mgy node)

用法:
  mgy hub [参数]                            启动统一 Hub 网关（启动时自动扫描局域网 mgy 设备）
  mgy hub scan [-port N]                    主动扫描局域网中运行中的普通 mgy 与节点设备
  mgy hub pair <名称|IP|URL> [-code 6位码]  向局域网普通 mgy 发起二次配对码接入（首次需输入 6 位确认码）
  mgy hub status [-port N]                  查看 Hub 集群状态、加入码与所有已接入/待配对设备
  mgy hub nodes [-port N]                   同 status，列出已接入节点与局域网发现的待配对设备
  mgy hub add <url> [-name 名称]            手动添加静态局域网节点
  mgy hub remove <id|名称>                  从 Hub 移除指定节点
  mgy hub filter <all|local|节点>           切换移动端看到的节点视图（立即同步刷新）
  mgy hub secret                            查看集群共享密钥与免交互加入命令

  被接入主机管理 (在普通 mgy 机器上执行):
  mgy pair -hub [-port N]                   签发 6 位局域网 Hub 确认码（适合后台/tmux 运行场景）
  mgy hub links [-port N]                   查看已授权接入本机的 Hub 列表
  mgy hub unlink <hub_id|名称> [-port N]    吊销指定 Hub 对本机的接入授权

  mgy node [参数]                           以纯子节点模式启动 mgy 并接入 Hub（默认关闭自身公网隧道与二维码）

Hub 启动参数 (mgy hub):
  -headless                 无头模式（不要求本机运行 Antigravity，适合 NAS / 常驻主机）
  -name <名称>              Hub 显示名称（默认取本机主机名）
  -secret <密钥>            集群共享密钥（局域网同密钥 mgy node 自动免密加入，环境变量: MGY_HUB_SECRET）
  -nodes <列表>             逗号分隔静态节点列表，如 M1=http://192.168.50.12:58900,M2=http://192.168.50.13:58900
  -discovery-port <端口>    局域网 UDP 发现端口（默认: 58901）
  -no-discovery             关闭局域网 UDP 广播发现（环境变量: MGY_DISABLE_DISCOVERY=1）

Node 启动参数 (mgy node):
  -hub <URL>                Hub 局域网地址，如 http://192.168.50.10:58900（同密钥时可省略自动发现）
  -code <加入码>            Hub 启动看板打印的 6 位加入码
  -secret <密钥>            与 Hub 一致的集群共享密钥（环境变量: MGY_HUB_SECRET）
  -name <名称>              节点显示名称，会话与项目将自动标注为 [名称]（默认取主机名）
`)
		return
	}
	if i18n.IsZhHant() {
		fmt.Printf(`Multigravity Hub 多機聚合模式 (mgy hub / mgy node)

用法:
  mgy hub [參數]                            啟動統一 Hub 閘道（啟動時自動掃描區域網路 mgy 裝置）
  mgy hub scan [-port N]                    主動掃描區域網路中執行中的普通 mgy 與節點裝置
  mgy hub pair <名稱|IP|URL> [-code 6位碼]  向區域網路普通 mgy 發起二次配對碼連線（首次需輸入 6 位確認碼）
  mgy hub status [-port N]                  檢視 Hub 叢集狀態、加入碼與所有已連線/待配對裝置
  mgy hub nodes [-port N]                   同 status，列出已連線節點與區域網路發現的待配對裝置
  mgy hub add <url> [-name 名稱]            手動新增靜態區域網路節點
  mgy hub remove <id|名稱>                  從 Hub 移除指定節點
  mgy hub filter <all|local|節點>           切換行動端顯示的節點檢視（立即同步重新整理）
  mgy hub secret                            檢視叢集共享金鑰與免互動加入指令

  被連線主機管理 (在普通 mgy 機器上執行):
  mgy pair -hub [-port N]                   簽發 6 位區域網路 Hub 確認碼（適合背景/tmux 執行情境）
  mgy hub links [-port N]                   檢視已授權連線至本機的 Hub 清單
  mgy hub unlink <hub_id|名稱> [-port N]    撤銷指定 Hub 對本機的連線授權

  mgy node [參數]                           以純子節點模式啟動 mgy 並連線至 Hub（預設關閉自身公網通道與 QR Code）

Hub 啟動參數 (mgy hub):
  -headless                 無頭模式（不要求本機執行 Antigravity，適合 NAS / 常駐主機）
  -name <名稱>              Hub 顯示名稱（預設取本機主機名稱）
  -secret <金鑰>            叢集共享金鑰（區域網路同金鑰 mgy node 自動免密加入，環境變數: MGY_HUB_SECRET）
  -nodes <清單>             逗號分隔靜態節點清單，如 M1=http://192.168.50.12:58900,M2=http://192.168.50.13:58900
  -discovery-port <連接埠>  區域網路 UDP 探索連接埠（預設: 58901）
  -no-discovery             關閉區域網路 UDP 廣播探索（環境變數: MGY_DISABLE_DISCOVERY=1）

Node 啟動參數 (mgy node):
  -hub <URL>                Hub 區域網路位址，如 http://192.168.50.10:58900（同金鑰時可省略自動探索）
  -code <加入碼>            Hub 啟動看板列印的 6 位加入碼
  -secret <金鑰>            與 Hub 一致的叢集共享金鑰（環境變數: MGY_HUB_SECRET）
  -name <名稱>              節點顯示名稱，對話與專案將自動標註為 [名稱]（預設取主機名稱）
`)
		return
	}
	if i18n.IsTr() {
		fmt.Printf(`Multigravity Hub Çoklu Ana Bilgisayar Toplama Modu (mgy hub / mgy node)

Kullanım:
  mgy hub [bayraklar]                       Birleşik Hub Gateway başlat (açılışta yerel ağ mgy cihazlarını tarar)
  mgy hub scan [-port N]                    Yerel ağda çalışan mgy ana bilgisayarlarını ve düğümleri tara
  mgy hub pair <ad|IP|URL> [-code KOD]      Keşfedilen yerel ağ mgy cihazını 6 haneli onay koduyla eşleştir
  mgy hub status [-port N]                  Hub durumunu, katılım kodunu, düğümleri ve keşfedilen cihazları göster
  mgy hub nodes [-port N]                   status takma adı
  mgy hub add <url> [-name AD]              Hub'a statik yerel ağ düğümü ekle
  mgy hub remove <id|ad>                    Hub'dan belirtilen düğümü kaldır
  mgy hub filter <all|local|düğüm>          Aktif düğüm filtresini değiştir (istemcileri anında yeniler)
  mgy hub secret                            Küme gizli anahtarını ve tek satırlık düğüm katılım komutunu yazdır

  Ana Bilgisayar Tarafı Hub Yetkilendirmesi (normal mgy makinesinde çalıştırın):
  mgy pair -hub [-port N]                   6 haneli Hub onay kodu üret (arka plan/tmux oturumları için ideal)
  mgy hub links [-port N]                   Bu makineye bağlanma yetkisi olan Hub'ları listele
  mgy hub unlink <hub_id|ad> [-port N]      Bir Hub'ın bu makineye erişim yetkisini iptal et

  mgy node [bayraklar]                      mgy'yi özel yerel ağ düğümü olarak başlat ve bir Hub'a katıl

Hub Bayrakları (mgy hub):
  -headless                 Yerel Antigravity LS olmadan çalıştır (NAS / sürekli açık sunucu için ideal)
  -name <ad>                Hub görünen adı (varsayılan: ana bilgisayar adı)
  -secret <anahtar>         Otomatik yerel ağ katılımı için küme anahtarı (env: MGY_HUB_SECRET)
  -nodes <liste>            Virgülle ayrılmış statik düğümler, örn. M1=http://192.168.50.12:58900
  -discovery-port <port>    Yerel ağ UDP keşif portu (varsayılan: 58901)
  -no-discovery             UDP yerel ağ keşfini kapat (env: MGY_DISABLE_DISCOVERY=1)

Node Bayrakları (mgy node):
  -hub <url>                Hub yerel ağ URL'si, örn. http://192.168.50.10:58900 (anahtar eşleşirse otomatik bulunur)
  -code <katılım-kodu>      Hub açılış panosunda gösterilen 6 haneli katılım kodu
  -secret <anahtar>         Hub ile eşleşen paylaşılan küme anahtarı (env: MGY_HUB_SECRET)
  -name <ad>                Listelerde [ad] ön ekiyle gösterilen düğüm adı (varsayılan: ana bilgisayar adı)
`)
		return
	}
	fmt.Printf(`Multigravity Hub Multi-Host Aggregation (mgy hub / mgy node)

Usage:
  mgy hub [flags]                           Start unified Hub gateway (auto-scans LAN mgy hosts on startup)
  mgy hub scan [-port N]                    Actively scan LAN for running mgy hosts and nodes
  mgy hub pair <name|IP|URL> [-code CODE]   Pair a discovered LAN mgy host using a 6-char confirmation code
  mgy hub status [-port N]                  Show Hub status, join code, registered nodes, and LAN discoveries
  mgy hub nodes [-port N]                   Alias for status
  mgy hub add <url> [-name NAME]            Add a static LAN node to the Hub
  mgy hub remove <id|name>                  Remove a node from the Hub
  mgy hub filter <all|local|node>           Switch active node filter (instantly pushes refresh)
  mgy hub secret                            Print cluster secret and one-line node join command

  Host-Side Hub Authorization (run on an ordinary mgy machine):
  mgy pair -hub [-port N]                   Issue a 6-char Hub confirmation code (ideal for background/tmux hosts)
  mgy hub links [-port N]                   List Hubs authorized to connect to this host
  mgy hub unlink <hub_id|name> [-port N]    Revoke a Hub's authorization on this host

  mgy node [flags]                          Start mgy as a dedicated LAN node and join a Hub

Hub Flags (mgy hub):
  -headless                 Run without local Antigravity LS (ideal for NAS / always-on host)
  -name <name>              Hub display name (default: hostname)
  -secret <secret>          Cluster secret for zero-touch LAN mgy node auto-join (env: MGY_HUB_SECRET)
  -nodes <list>             Comma-separated static nodes, e.g. M1=http://192.168.50.12:58900
  -discovery-port <port>    LAN UDP discovery port (default: 58901)
  -no-discovery             Disable UDP LAN discovery (env: MGY_DISABLE_DISCOVERY=1)

Node Flags (mgy node):
  -hub <url>                Hub LAN URL, e.g. http://192.168.50.10:58900 (auto-discovered if secret matches)
  -code <join-code>         6-char join code shown on Hub startup banner
  -secret <secret>          Shared cluster secret matching Hub (env: MGY_HUB_SECRET)
  -name <name>              Node display name prefixed as [name] in lists (default: hostname)
`)
}

func loadAdminTokenForCLI() string {
	tok := auth.GetAdminToken()
	if tok == "" {
		if path, _, err := auth.EnsureAdminToken(false); err == nil && path != "" {
			if b, err := os.ReadFile(path); err == nil {
				tok = strings.TrimSpace(string(b))
			}
		}
	}
	return tok
}

func hubAdminHTTPClient() *http.Client {
	return &http.Client{
		Timeout:   8 * time.Second,
		Transport: localtls.NewLoopbackTransport(),
	}
}

func runHubStatusCmd(args []string, forceScan bool) {
	name := "hub status"
	if forceScan {
		name = "hub scan"
	}
	fs := flag.NewFlagSet(name, flag.ExitOnError)
	portFlag := fs.Int("port", defaultPort(), i18n.T5("Hub 监听端口", "Hub 監聽連接埠", "Hub port", "Hub ポート", "Hub portu"))
	probeFlag := fs.Bool("probe", true, i18n.T5("实时探测节点健康状态", "即時偵測節點健康狀態", "Probe node health before printing", "出力前にノードの健全性を確認", "Yazdırmadan önce düğüm sağlığını denetle"))
	scanFlag := fs.Bool("scan", forceScan, i18n.T5("主动发起局域网 UDP 发现扫描", "主動發起區域網路 UDP 探索掃描", "Actively broadcast LAN UDP discovery scan", "LAN UDP 自動検出スキャンを実行", "Yerel ağ UDP keşif taraması başlat"))
	_ = fs.Parse(args)

	params := url.Values{}
	if *probeFlag {
		params.Set("probe", "1")
	}
	if *scanFlag || forceScan {
		params.Set("scan", "1")
		fmt.Println(i18n.T5("🔍 正在扫描局域网内的 mgy 设备...", "🔍 正在掃描區域網路內的 mgy 裝置...", "🔍 Scanning LAN for running mgy hosts...", "🔍 LAN 内の mgy ホストをスキャン中...", "🔍 Yerel ağda çalışan mgy cihazları taranıyor..."))
	}
	q := ""
	if enc := params.Encode(); enc != "" {
		q = "?" + enc
	}
	u := fmt.Sprintf("http://127.0.0.1:%d/gateway/hub/status%s", *portFlag, q)
	req, _ := http.NewRequest(http.MethodGet, u, nil)
	if tok := loadAdminTokenForCLI(); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := hubAdminHTTPClient().Do(req)
	if err != nil {
		// Offline fallback: read persisted ~/.multigravity/hub_nodes.json
		store, sErr := hub.NewStore(config.GetDataDir(), "")
		if sErr != nil {
			fmt.Fprintf(os.Stderr, i18n.T5("❌ 无法连接到运行中的 Hub (端口 %d): %v\n", "❌ 無法連線至執行中的 Hub (連接埠 %d): %v\n", "❌ Unable to connect to running Hub (port %d): %v\n", "❌ 稼働中の Hub に接続できません (ポート %d): %v\n", "❌ Çalışan Hub'a bağlanılamadı (port %d): %v\n"), *portFlag, err)
			os.Exit(1)
		}
		nodes := store.ListNodes()
		fmt.Printf(i18n.T5("ℹ️  Hub 当前未在端口 %d 运行（离线配置，共 %d 个已保存节点）\n", "ℹ️  Hub 目前未在連接埠 %d 執行（離線設定，共 %d 個已儲存節點）\n", "ℹ️  Hub is not running on port %d (offline config, %d saved node(s))\n", "ℹ️  Hub はポート %d で稼働していません（オフライン設定: 保存済みノード %d 件）\n", "ℹ️  Hub şu anda %d portunda çalışmıyor (çevrimdışı yapılandırma, %d kayıtlı düğüm)\n"), *portFlag, len(nodes))
		for _, n := range nodes {
			fmt.Printf("  - %s (%s) -> %s\n", n.Name, n.ID, n.BaseURL)
		}
		return
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, i18n.T5("❌ Hub 状态查询失败 (HTTP %d): %s\n", "❌ Hub 狀態查詢失敗 (HTTP %d): %s\n", "❌ Hub status query failed (HTTP %d): %s\n", "❌ Hub 状態の取得に失敗しました (HTTP %d): %s\n", "❌ Hub durum sorgusu başarısız (HTTP %d): %s\n"), resp.StatusCode, strings.TrimSpace(string(body)))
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
		fmt.Println(i18n.T5("\n  局域网发现 (待二次确认码配对):", "\n  區域網路發現 (待二次確認碼配對):", "\n  LAN Discovered (awaiting confirmation code pairing):", "\n  LAN 検出済み（確認コードによるペアリング待ち）:", "\n  Yerel Ağda Bulunanlar (onay kodu eşleştirmesi bekleniyor):"))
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
		fmt.Println(i18n.T5(
			"\n  未发现新的局域网 mgy 设备（请确认其他电脑已运行 mgy 且在同一局域网未开启 AP 隔离）。",
			"\n  未發現新的區域網路 mgy 裝置（請確認其他電腦已執行 mgy 且在同一區域網路未開啟 AP 隔離）。",
			"\n  No new LAN mgy hosts discovered (ensure other hosts run mgy on the same LAN without AP isolation).",
			"\n  新しい LAN mgy ホストは見つかりませんでした（同じ LAN 上で mgy が稼働し、AP アイソレーションが無効か確認してください）。",
			"\n  Yeni yerel ağ mgy cihazı bulunamadı (diğer bilgisayarların AP yalıtımı olmadan aynı yerel ağda mgy çalıştırdığından emin olun).",
		))
	}
	fmt.Println("==========================================================================================")
}

func runHubPairCmd(args []string) {
	fs := flag.NewFlagSet("hub pair", flag.ExitOnError)
	portFlag := fs.Int("port", defaultPort(), i18n.T5("Hub 监听端口", "Hub 監聽連接埠", "Hub port", "Hub ポート", "Hub portu"))
	codeFlag := fs.String("code", "", i18n.T5("直接提交 6 位确认码（适合配合目标机 `mgy pair -hub` 非交互使用）", "直接提交 6 位確認碼（適合配合目標機 `mgy pair -hub` 非互動使用）", "Submit 6-char confirmation code directly (non-interactive)", "6桁の確認コードを直接送信（非対話）", "6 haneli onay kodunu doğrudan gönder (etkileşimsiz)"))
	nameFlag := fs.String("name", "", i18n.T5("自定义该节点在 Hub 中的显示名称（可选）", "自訂該節點在 Hub 中的顯示名稱（選填）", "Optional custom display name for this node", "Hub 上のノード表示名（任意）", "Bu düğüm için isteğe bağlı özel görünen ad"))
	_ = fs.Parse(args)

	target := strings.TrimSpace(fs.Arg(0))
	if target == "" {
		fmt.Fprintln(os.Stderr, i18n.T5(
			"用法: mgy hub pair <名称|节点ID|局域网IP|URL> [-code 6位确认码] [-name 显示名]",
			"用法: mgy hub pair <名稱|節點ID|區域網路IP|URL> [-code 6位確認碼] [-name 顯示名]",
			"Usage: mgy hub pair <name|node-id|lan-ip|url> [-code 6-char-code] [-name DISPLAY-NAME]",
			"使い方: mgy hub pair <名前|ノードID|LAN IP|URL> [-code 6桁コード] [-name 表示名]",
			"Kullanım: mgy hub pair <ad|düğüm-id|lan-ip|url> [-code 6-haneli-kod] [-name GÖRÜNEN-AD]",
		))
		os.Exit(1)
	}

	adminTok := loadAdminTokenForCLI()
	client := hubAdminHTTPClient()

	// Fast path: user already obtained a 6-char code via `mgy pair -hub` on the target host.
	if presetCode := hub.NormalizePairCode(*codeFlag); presetCode != "" {
		cfg, _, err := confirmHubPairViaAPI(client, *portFlag, adminTok, hub.HubPairConfirmInput{
			Target: target,
			Code:   presetCode,
			Name:   strings.TrimSpace(*nameFlag),
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, i18n.T5("❌ 配对失败: %v\n", "❌ 配對失敗: %v\n", "❌ Pairing failed: %v\n", "❌ ペアリングに失敗しました: %v\n", "❌ Eşleştirme başarısız: %v\n"), err)
			os.Exit(1)
		}
		fmt.Printf(i18n.T5("✅ 已成功配对并接入节点 %s (%s) -> %s\n", "✅ 已成功配對並連線節點 %s (%s) -> %s\n", "✅ Paired and connected node %s (%s) -> %s\n", "✅ ノード %s (%s) とペアリングし接続しました -> %s\n", "✅ Düğüm eşleştirildi ve bağlandı: %s (%s) -> %s\n"), cfg.Name, cfg.ID, cfg.BaseURL)
		return
	}

	// Default interactive AirPlay-style flow: trigger a 6-char confirmation prompt on the target host's terminal.
	startBody, _ := json.Marshal(map[string]string{"target": target})
	startURL := fmt.Sprintf("http://127.0.0.1:%d/gateway/hub/pair/start", *portFlag)
	startReq, _ := http.NewRequest(http.MethodPost, startURL, bytes.NewReader(startBody))
	startReq.Header.Set("Content-Type", "application/json")
	if adminTok != "" {
		startReq.Header.Set("Authorization", "Bearer "+adminTok)
	}
	startResp, err := client.Do(startReq)
	if err != nil {
		fmt.Fprintf(os.Stderr, i18n.T5("❌ 无法连接到运行中的 Hub (端口 %d): %v\n", "❌ 無法連線至執行中的 Hub (連接埠 %d): %v\n", "❌ Unable to connect to running Hub (port %d): %v\n", "❌ 稼働中の Hub に接続できません (ポート %d): %v\n", "❌ Çalışan Hub'a bağlanılamadı (port %d): %v\n"), *portFlag, err)
		os.Exit(1)
	}
	rawStart, _ := io.ReadAll(io.LimitReader(startResp.Body, 64*1024))
	startResp.Body.Close()
	if startResp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, i18n.T5("❌ 发起局域网配对请求失败 (HTTP %d): %s\n", "❌ 發起區域網路配對請求失敗 (HTTP %d): %s\n", "❌ Failed to start LAN pairing request (HTTP %d): %s\n", "❌ LAN ペアリング要求の開始に失敗しました (HTTP %d): %s\n", "❌ Yerel ağ eşleştirme isteği başlatılamadı (HTTP %d): %s\n"), startResp.StatusCode, extractJSONError(rawStart))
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
	fmt.Printf(i18n.T5(
		"🔐 已向 %s (%s) 发送接入请求（有效期 %d 秒）\n   请查看对方 mgy 终端显示的 6 位确认码（若对方在后台运行，可在对方执行 `mgy pair -hub` 获取）。\n",
		"🔐 已向 %s (%s) 傳送連線請求（有效期 %d 秒）\n   請檢視對方 mgy 終端機顯示的 6 位確認碼（若對方在背景執行，可在對方執行 `mgy pair -hub` 取得）。\n",
		"🔐 Pairing request sent to %s (%s) (valid %ds)\n   Check the 6-char confirmation code shown on the target mgy terminal (or run `mgy pair -hub` there if running in background).\n",
		"🔐 %s (%s) へペアリング要求を送信しました（有効 %d 秒）\n   接続先の mgy 端末に表示された 6 桁の確認コードを確認してください（バックグラウンド稼働時は `mgy pair -hub` で確認）。\n",
		"🔐 %s (%s) hedefine eşleştirme isteği gönderildi (%d sn geçerli)\n   Hedef mgy terminalinde gösterilen 6 haneli onay kodunu kontrol edin (arka planda çalışıyorsa hedefte `mgy pair -hub` çalıştırın).\n",
	), displayTarget, started.BaseURL, started.ExpiresIn)

	reader := bufio.NewReader(os.Stdin)
	for attempt := 1; attempt <= 3; attempt++ {
		fmt.Print(i18n.T5("请输入 6 位确认码: ", "請輸入 6 位確認碼: ", "Enter 6-char confirmation code: ", "6 桁の確認コードを入力: ", "6 haneli onay kodunu girin: "))
		line, readErr := reader.ReadString('\n')
		code := hub.NormalizePairCode(line)
		if code == "" {
			if readErr != nil {
				fmt.Fprintln(os.Stderr, i18n.T5("\n❌ 已取消配对。", "\n❌ 已取消配對。", "\n❌ Pairing cancelled.", "\n❌ ペアリングをキャンセルしました。", "\n❌ Eşleştirme iptal edildi."))
				os.Exit(1)
			}
			continue
		}

		cfg, remaining, cErr := confirmHubPairViaAPI(client, *portFlag, adminTok, hub.HubPairConfirmInput{
			BaseURL:     started.BaseURL,
			ChallengeID: started.ChallengeID,
			Code:        code,
			Name:        strings.TrimSpace(*nameFlag),
		})
		if cErr == nil {
			fmt.Printf(i18n.T5("✅ 已成功配对并接入节点 %s (%s) -> %s\n", "✅ 已成功配對並連線節點 %s (%s) -> %s\n", "✅ Paired and connected node %s (%s) -> %s\n", "✅ ノード %s (%s) とペアリングし接続しました -> %s\n", "✅ Düğüm eşleştirildi ve bağlandı: %s (%s) -> %s\n"), cfg.Name, cfg.ID, cfg.BaseURL)
			return
		}
		if remaining > 0 {
			fmt.Fprintf(os.Stderr, i18n.T5("⚠️  确认码不正确，还剩 %d 次机会。\n", "⚠️  確認碼不正確，還剩 %d 次機會。\n", "⚠️  Incorrect confirmation code (%d attempt(s) remaining).\n", "⚠️  確認コードが一致しません（残り %d 回）。\n", "⚠️  Onay kodu hatalı (%d deneme kaldı).\n"), remaining)
			continue
		}
		fmt.Fprintf(os.Stderr, i18n.T5("❌ 配对失败: %v\n", "❌ 配對失敗: %v\n", "❌ Pairing failed: %v\n", "❌ ペアリングに失敗しました: %v\n", "❌ Eşleştirme başarısız: %v\n"), cErr)
		os.Exit(1)
	}
	os.Exit(1)
}

func confirmHubPairViaAPI(client *http.Client, port int, adminTok string, in hub.HubPairConfirmInput) (hub.NodeConfig, int, error) {
	payload, _ := json.Marshal(in)
	u := fmt.Sprintf("http://127.0.0.1:%d/gateway/hub/pair/confirm", port)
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
	portFlag := fs.Int("port", defaultPort(), i18n.T5("本机网关端口", "本機閘道連接埠", "Local gateway port", "ローカルゲートウェイポート", "Yerel Gateway portu"))
	_ = fs.Parse(args)

	u := fmt.Sprintf("http://127.0.0.1:%d/api/v1/hub/links", *portFlag)
	req, _ := http.NewRequest(http.MethodGet, u, nil)
	if tok := loadAdminTokenForCLI(); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := hubAdminHTTPClient().Do(req)
	if err != nil {
		// Offline fallback: read ~/.multigravity/hub_links.json
		links, lErr := hub.LoadHubLinks(config.GetDataDir())
		if lErr != nil {
			fmt.Fprintf(os.Stderr, "❌ %v\n", err)
			os.Exit(1)
		}
		if len(links) == 0 {
			fmt.Println(i18n.T5("ℹ️  [离线配置] 本机尚未授权任何 Hub 接入。", "ℹ️  [離線設定] 本機尚未授權任何 Hub 連線。", "ℹ️  [Offline] No Hubs are currently authorized on this host.", "ℹ️  [オフライン] 接続を許可された Hub はありません。", "ℹ️  [Çevrimdışı] Bu makinede yetkilendirilmiş Hub yok."))
			return
		}
		fmt.Printf(i18n.T5("ℹ️  [离线配置] 本机已授权 %d 个 Hub 接入:\n", "ℹ️  [離線設定] 本機已授權 %d 個 Hub 連線:\n", "ℹ️  [Offline] %d authorized Hub(s) on this host:\n", "ℹ️  [オフライン] 許可済み Hub (%d 件):\n", "ℹ️  [Çevrimdışı] Bu makinede %d yetkili Hub var:\n"), len(links))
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
		fmt.Printf(i18n.T5("ℹ️  本机 (%s) 尚未授权任何局域网 Hub 接入。\n", "ℹ️  本機 (%s) 尚未授權任何區域網路 Hub 連線。\n", "ℹ️  Host (%s) has no authorized LAN Hubs.\n", "ℹ️  ホスト (%s) に許可された LAN Hub はありません。\n", "ℹ️  Ana bilgisayar (%s) için yetkili yerel ağ Hub'ı yok.\n"), out.NodeName)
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
	fmt.Printf(i18n.T5("本机 (%s / %s) 已授权接入的 Hub:\n", "本機 (%s / %s) 已授權連線的 Hub:\n", "Authorized Hubs for %s (%s):\n", "%s (%s) に許可された Hub:\n", "%s (%s) için yetkili Hub'lar:\n"), out.NodeName, out.NodeID)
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
	portFlag := fs.Int("port", defaultPort(), i18n.T5("本机网关端口", "本機閘道連接埠", "Local gateway port", "ローカルゲートウェイポート", "Yerel Gateway portu"))
	_ = fs.Parse(args)

	target := strings.TrimSpace(fs.Arg(0))
	if target == "" {
		fmt.Fprintln(os.Stderr, i18n.T5("用法: mgy hub unlink <hub_id|名称>", "用法: mgy hub unlink <hub_id|名稱>", "Usage: mgy hub unlink <hub-id-or-name>", "使い方: mgy hub unlink <hub_id|名前>", "Kullanım: mgy hub unlink <hub-id-veya-ad>"))
		os.Exit(1)
	}

	u := fmt.Sprintf("http://127.0.0.1:%d/api/v1/hub/links/%s", *portFlag, url.PathEscape(target))
	req, _ := http.NewRequest(http.MethodDelete, u, nil)
	if tok := loadAdminTokenForCLI(); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := hubAdminHTTPClient().Do(req)
	if err != nil {
		removed, ok, rErr := hub.RemoveHubLinkOffline(config.GetDataDir(), target)
		if rErr == nil && ok {
			fmt.Printf(i18n.T5("✅ [离线配置] 已吊销 Hub「%s」(%s) 的接入授权。\n", "✅ [離線設定] 已撤銷 Hub「%s」(%s) 的連線授權。\n", "✅ [Offline] Revoked authorization for Hub %q (%s).\n", "✅ [オフライン] Hub「%s」(%s) の接続許可を解除しました。\n", "✅ [Çevrimdışı] Hub %q (%s) yetkisi iptal edildi.\n"), removed.HubName, removed.HubID)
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
	fmt.Printf(i18n.T5("✅ 已吊销 Hub (%s) 对本机的接入授权（立即生效）。\n", "✅ 已撤銷 Hub (%s) 對本機的連線授權（立即生效）。\n", "✅ Revoked authorization for Hub (%s) immediately.\n", "✅ Hub (%s) の接続許可を直ちに解除しました。\n", "✅ Hub (%s) yetkisi hemen iptal edildi.\n"), target)
}

func runHubAddCmd(args []string) {
	fs := flag.NewFlagSet("hub add", flag.ExitOnError)
	portFlag := fs.Int("port", defaultPort(), "Hub port")
	nameFlag := fs.String("name", "", "Node display name")
	idFlag := fs.String("id", "", "Node ID")
	tokenFlag := fs.String("token", "", "Node auth token (optional if sharing Hub secret)")
	_ = fs.Parse(args)

	targetURL := strings.TrimSpace(fs.Arg(0))
	if targetURL == "" && *idFlag == "" {
		fmt.Fprintln(os.Stderr, i18n.T5("用法: mgy hub add <节点URL> [-name 名称] [-token 令牌]", "用法: mgy hub add <節點URL> [-name 名稱] [-token 權杖]", "Usage: mgy hub add <node-url> [-name NAME] [-token TOKEN]", "使い方: mgy hub add <ノードURL> [-name 名前] [-token トークン]", "Kullanım: mgy hub add <düğüm-url> [-name AD] [-token TOKEN]"))
		os.Exit(1)
	}

	payload, _ := json.Marshal(map[string]any{
		"id":    *idFlag,
		"name":  *nameFlag,
		"url":   targetURL,
		"token": *tokenFlag,
	})
	u := fmt.Sprintf("http://127.0.0.1:%d/gateway/hub/nodes", *portFlag)
	req, _ := http.NewRequest(http.MethodPost, u, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	if tok := loadAdminTokenForCLI(); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := hubAdminHTTPClient().Do(req)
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
		fmt.Printf(i18n.T5("✅ [离线配置] 已保存节点 %s (%s) -> %s\n", "✅ [離線設定] 已儲存節點 %s (%s) -> %s\n", "✅ [Offline] Saved node %s (%s) -> %s\n", "✅ [オフライン] ノード %s (%s) を保存しました -> %s\n", "✅ [Çevrimdışı] Düğüm kaydedildi: %s (%s) -> %s\n"), cfg.Name, cfg.ID, cfg.BaseURL)
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "❌ HTTP %d: %s\n", resp.StatusCode, strings.TrimSpace(string(body)))
		os.Exit(1)
	}
	fmt.Println(i18n.T5("✅ 已向 Hub 添加节点并触发探测。", "✅ 已向 Hub 新增節點並觸發偵測。", "✅ Node added to Hub and probed.", "✅ Hub にノードを追加し、ヘルスチェックを実行しました。", "✅ Düğüm Hub'a eklendi ve denetlendi."))
}

func runHubRemoveCmd(args []string) {
	fs := flag.NewFlagSet("hub remove", flag.ExitOnError)
	portFlag := fs.Int("port", defaultPort(), "Hub port")
	_ = fs.Parse(args)

	target := strings.TrimSpace(fs.Arg(0))
	if target == "" {
		fmt.Fprintln(os.Stderr, i18n.T5("用法: mgy hub remove <节点ID或名称>", "用法: mgy hub remove <節點ID或名稱>", "Usage: mgy hub remove <node-id-or-name>", "使い方: mgy hub remove <ノードIDまたは名前>", "Kullanım: mgy hub remove <düğüm-id-veya-ad>"))
		os.Exit(1)
	}

	u := fmt.Sprintf("http://127.0.0.1:%d/gateway/hub/nodes/%s", *portFlag, url.PathEscape(target))
	req, _ := http.NewRequest(http.MethodDelete, u, nil)
	if tok := loadAdminTokenForCLI(); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := hubAdminHTTPClient().Do(req)
	if err != nil {
		store, sErr := hub.NewStore(config.GetDataDir(), "")
		if sErr == nil && store.RemoveNode(target) {
			fmt.Printf(i18n.T5("✅ [离线配置] 已移除节点: %s\n", "✅ [離線設定] 已移除節點: %s\n", "✅ [Offline] Removed node: %s\n", "✅ [オフライン] ノードを削除しました: %s\n", "✅ [Çevrimdışı] Düğüm kaldırıldı: %s\n"), target)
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
	fmt.Printf(i18n.T5("✅ 已从 Hub 移除节点: %s\n", "✅ 已從 Hub 移除節點: %s\n", "✅ Removed node from Hub: %s\n", "✅ Hub からノードを削除しました: %s\n", "✅ Düğüm Hub'dan kaldırıldı: %s\n"), target)
}

func runHubFilterCmd(args []string) {
	fs := flag.NewFlagSet("hub filter", flag.ExitOnError)
	portFlag := fs.Int("port", defaultPort(), "Hub port")
	_ = fs.Parse(args)

	target := strings.TrimSpace(fs.Arg(0))
	if target == "" {
		// Show current filter
		u := fmt.Sprintf("http://127.0.0.1:%d/gateway/hub/filter", *portFlag)
		req, _ := http.NewRequest(http.MethodGet, u, nil)
		if tok := loadAdminTokenForCLI(); tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		resp, err := hubAdminHTTPClient().Do(req)
		if err != nil {
			fmt.Fprintf(os.Stderr, "❌ %v\n", err)
			os.Exit(1)
		}
		defer resp.Body.Close()
		var out map[string]string
		_ = json.NewDecoder(resp.Body).Decode(&out)
		fmt.Printf("Active Hub Filter: %s\n", out["active_filter"])
		return
	}

	payload, _ := json.Marshal(map[string]string{"node_id": target})
	u := fmt.Sprintf("http://127.0.0.1:%d/gateway/hub/filter", *portFlag)
	req, _ := http.NewRequest(http.MethodPost, u, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	if tok := loadAdminTokenForCLI(); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := hubAdminHTTPClient().Do(req)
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
	fmt.Printf(i18n.T5("✅ Hub 视图过滤已切换为: %s（已通知客户端刷新）\n", "✅ Hub 檢視篩選已切換為: %s（已通知用戶端重新整理）\n", "✅ Hub filter set to: %s (clients notified)\n", "✅ Hub フィルタを設定しました: %s（クライアントへ通知済み）\n", "✅ Hub filtresi ayarlandı: %s (istemcilere bildirildi)\n"), out["active_filter"])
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
