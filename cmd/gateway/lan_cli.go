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
		fmt.Fprint(os.Stderr, i18n.Sprintf5(
			"❌ 未知参数: %s\n\n",
			"❌ 未知參數: %s\n\n",
			"❌ Unknown argument: %s\n\n",
			"❌ 不明な引数です: %s\n\n",
			"❌ Bilinmeyen argüman: %s\n\n",
			args[0],
		))
		runLanHelp()
		os.Exit(1)
	}
}

func runLanInteractiveWizard() {
	currentTrust := config.GetTrustLAN()
	netAddrs := auth.DetectNetworkAddresses()
	lanIP := netAddrs.LANIPv4
	if lanIP == "" {
		lanIP = i18n.T5(
			"未探测到 (请检查局域网连接)",
			"未偵測到 (請檢查區域網路連線)",
			"Not detected (check LAN connection)",
			"未検出（LAN 接続を確認してください）",
			"Algılanamadı (yerel ağ bağlantısını kontrol edin)",
		)
	}

	fmt.Println()
	fmt.Println(i18n.T5(
		"🌐 Multigravity 局域网配对安全策略配置",
		"🌐 Multigravity 區域網路配對安全策略設定",
		"🌐 Multigravity LAN Pairing Security Policy Configuration",
		"🌐 Multigravity LAN ペアリングセキュリティポリシー設定",
		"🌐 Multigravity Yerel Ağ Eşleştirme Güvenlik Politikası",
	))
	fmt.Println("--------------------------------------------------")
	fmt.Print(i18n.Sprintf5(
		"➜  当前局域网 IP:   %s\n",
		"➜  目前區域網路 IP: %s\n",
		"➜  Current LAN IP:   %s\n",
		"➜  現在の LAN IP:   %s\n",
		"➜  Mevcut LAN IP:    %s\n",
		lanIP,
	))
	if currentTrust {
		fmt.Println(i18n.T5(
			"➜  当前安全策略:   局域网已信任免密放行 (Trust LAN: 免配对码)",
			"➜  目前安全策略:   區域網路已信任免密放行 (Trust LAN: 免配對碼)",
			"➜  Current Policy:   LAN Trusted without pairing (Trust LAN: No pairing code)",
			"➜  現在のポリシー:  LAN 信頼・ペアリング不要 (Trust LAN: コード不要)",
			"➜  Mevcut Politika:  Yerel Ağ Güvenilir (Trust LAN: Eşleştirme kodu gerekmez)",
		))
	} else {
		fmt.Println(i18n.T5(
			"➜  当前安全策略:   局域网标准安全配对 (Standard Pair: 需扫码/配对码)",
			"➜  目前安全策略:   區域網路標準安全配對 (Standard Pair: 需掃碼/配對碼)",
			"➜  Current Policy:   LAN Standard Pairing (Standard Pair: QR code or pairing code required)",
			"➜  現在のポリシー:  LAN 標準セキュアペアリング (Standard Pair: QR/コード必須)",
			"➜  Mevcut Politika:  Standart Güvenli Eşleştirme (Standard Pair: QR veya kod gerekli)",
		))
	}
	fmt.Println("--------------------------------------------------")
	fmt.Println(i18n.T5(
		"请选择要设定的局域网访问策略:",
		"請選擇要設定的區域網路存取策略:",
		"Select LAN access security policy:",
		"設定する LAN アクセスポリシーを選択してください:",
		"Ayarlamak istediğiniz yerel ağ erişim politikasını seçin:",
	))
	fmt.Println(i18n.T5(
		"  [1] 局域网已信任免密放行 (Trust LAN) - 同一 Wi-Fi/以太网设备免配对直接访问",
		"  [1] 區域網路已信任免密放行 (Trust LAN) - 同一 Wi-Fi/乙太網路裝置免配對直接存取",
		"  [1] Trust LAN without pairing (Trust LAN) - Direct access for devices on the same Wi-Fi/Ethernet",
		"  [1] LAN を信頼してペアリング不要 (Trust LAN) - 同一 Wi-Fi/有線 LAN の端末から直接アクセス",
		"  [1] Yerel Ağa Güven (Trust LAN) - Aynı Wi-Fi/Ethernet üzerindeki cihazlar eşleştirmeden doğrudan erişir",
	))
	fmt.Println(i18n.T5(
		"  [2] 局域网标准安全配对 (Standard Pair) - 首次连接必须通过二维码或配对码授权 (推荐)",
		"  [2] 區域網路標準安全配對 (Standard Pair) - 首次連線必須透過 QR Code 或配對碼授權 (推薦)",
		"  [2] LAN Standard Pairing (Standard Pair) - Authorization via QR or pairing code required (Recommended)",
		"  [2] LAN 標準セキュアペアリング (Standard Pair) - 初回接続時に QR またはコード認証が必須（推奨）",
		"  [2] Standart Güvenli Eşleştirme (Standard Pair) - İlk bağlantıda QR veya eşleştirme kodu gerekir (Önerilen)",
	))
	fmt.Println(i18n.T5(
		"  [q] 退出 (保持当前配置不变)",
		"  [q] 離開 (維持目前設定不變)",
		"  [q] Quit (Keep current configuration)",
		"  [q] 終了（現在の設定を維持）",
		"  [q] Çık (Mevcut yapılandırmayı koru)",
	))
	fmt.Print(i18n.T5(
		"\n请输入选项 [1/2/q]: ",
		"\n請輸入選項 [1/2/q]: ",
		"\nEnter choice [1/2/q]: ",
		"\n選択してください [1/2/q]: ",
		"\nSeçiminizi girin [1/2/q]: ",
	))

	reader := bufio.NewReader(os.Stdin)
	input, _ := reader.ReadString('\n')
	input = strings.TrimSpace(input)

	switch input {
	case "1":
		applyLanPolicy(true)
	case "2":
		applyLanPolicy(false)
	case "q", "Q", "exit", "":
		fmt.Println(i18n.T5(
			"已取消操作，配置保持不变。",
			"已取消操作，設定維持不變。",
			"Operation cancelled, configuration unchanged.",
			"操作をキャンセルしました。設定は変更されていません。",
			"İşlem iptal edildi, yapılandırma değiştirilmedi.",
		))
	default:
		fmt.Println(i18n.T5(
			"❌ 无效选项，已退出。",
			"❌ 無效選項，已離開。",
			"❌ Invalid choice, exited.",
			"❌ 無効な選択のため終了しました。",
			"❌ Geçersiz seçim, çıkıldı.",
		))
	}
}

func applyLanPolicy(trust bool) {
	val := "0"
	desc := i18n.T5(
		"局域网标准安全配对 (需配对码)",
		"區域網路標準安全配對 (需配對碼)",
		"LAN Standard Pairing (Pairing code required)",
		"LAN 標準セキュアペアリング（コード必須）",
		"Standart Yerel Ağ Eşleştirmesi (Eşleştirme kodu gerekli)",
	)
	if trust {
		val = "1"
		desc = i18n.T5(
			"局域网已信任免密放行 (免配对)",
			"區域網路已信任免密放行 (免配對)",
			"Trust LAN without pairing (No pairing code)",
			"LAN 信頼・ペアリング不要（コード不要）",
			"Eşleştirmesiz Yerel Ağ Güveni (Eşleştirme kodu gerekmez)",
		)
	}

	path, err := config.UpdateEnvVariables(map[string]string{
		"MULTIGRAVITY_TRUST_LAN": val,
	})
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.Sprintf5(
			"❌ 保存配置失败: %v\n",
			"❌ 儲存設定失敗: %v\n",
			"❌ Failed to save configuration: %v\n",
			"❌ 設定の保存に失敗しました: %v\n",
			"❌ Yapılandırma kaydedilemedi: %v\n",
			err,
		))
		return
	}

	fmt.Print(i18n.Sprintf5(
		"\n✅ 已成功将局域网策略更新为: %s\n",
		"\n✅ 已成功將區域網路策略更新為: %s\n",
		"\n✅ Successfully updated LAN policy to: %s\n",
		"\n✅ LAN ポリシーを更新しました: %s\n",
		"\n✅ Yerel ağ politikası güncellendi: %s\n",
		desc,
	))
	fmt.Print(i18n.Sprintf5(
		"📁 配置文件: %s\n",
		"📁 設定檔: %s\n",
		"📁 Config file: %s\n",
		"📁 設定ファイル: %s\n",
		"📁 Yapılandırma dosyası: %s\n",
		path,
	))
	fmt.Println(i18n.T5(
		"💡 提示: 下次启动 `mgy` 将默认使用此策略；若网关已在运行，重启后立即生效。",
		"💡 提示: 下次啟動 `mgy` 將預設使用此策略；若閘道已在執行，重新啟動後立即生效。",
		"💡 Tip: Next launch of `mgy` will use this policy; if gateway is running, restart to apply.",
		"💡 ヒント: 次回の `mgy` 起動時から適用されます。稼働中の場合は再起動してください。",
		"💡 İpucu: Bir sonraki `mgy` başlatılışında bu politika kullanılır; Gateway çalışıyorsa uygulamak için yeniden başlatın.",
	))
}

func runLanStatus() {
	currentTrust := config.GetTrustLAN()
	netAddrs := auth.DetectNetworkAddresses()
	lanIP := netAddrs.LANIPv4
	if lanIP == "" {
		lanIP = "-"
	}

	fmt.Println()
	fmt.Println(i18n.T5(
		"🌐 Multigravity 局域网安全策略状态",
		"🌐 Multigravity 區域網路安全策略狀態",
		"🌐 Multigravity LAN Security Policy Status",
		"🌐 Multigravity LAN セキュリティポリシー状態",
		"🌐 Multigravity Yerel Ağ Güvenlik Politikası Durumu",
	))
	fmt.Println("--------------------------------------------------")
	fmt.Print(i18n.Sprintf5(
		"  局域网 IP:      %s\n",
		"  區域網路 IP:    %s\n",
		"  LAN IP:         %s\n",
		"  LAN IP:         %s\n",
		"  LAN IP:         %s\n",
		lanIP,
	))
	if currentTrust {
		fmt.Println(i18n.T5(
			"  配对模式:       已信任免密放行 (MULTIGRAVITY_TRUST_LAN=1)",
			"  配對模式:       已信任免密放行 (MULTIGRAVITY_TRUST_LAN=1)",
			"  Pairing Mode:   Trusted without pairing (MULTIGRAVITY_TRUST_LAN=1)",
			"  ペアリング方式: 信頼済み LAN・コード不要 (MULTIGRAVITY_TRUST_LAN=1)",
			"  Eşleştirme Modu: Eşleştirmesiz güvenilir LAN (MULTIGRAVITY_TRUST_LAN=1)",
		))
		fmt.Println(i18n.T5(
			"  说明:           局域网内任意客户端均可直接接入控制台，无需扫码配对。",
			"  說明:           區域網路內任意用戶端皆可直接存取控制台，無需掃碼配對。",
			"  Description:    Any client in the LAN can access the console directly without pairing.",
			"  説明:           同一 LAN 内のクライアントはペアリング不要で直接アクセスできます。",
			"  Açıklama:       Yerel ağdaki istemciler eşleştirme gerekmeden konsola doğrudan erişebilir.",
		))
	} else {
		fmt.Println(i18n.T5(
			"  配对模式:       标准安全配对 (MULTIGRAVITY_TRUST_LAN=0)",
			"  配對模式:       標準安全配對 (MULTIGRAVITY_TRUST_LAN=0)",
			"  Pairing Mode:   Standard Pairing (MULTIGRAVITY_TRUST_LAN=0)",
			"  ペアリング方式: 標準セキュアペアリング (MULTIGRAVITY_TRUST_LAN=0)",
			"  Eşleştirme Modu: Standart Güvenli Eşleştirme (MULTIGRAVITY_TRUST_LAN=0)",
		))
		fmt.Println(i18n.T5(
			"  说明:           局域网设备首次访问必须在终端执行 `mgy pair` 扫码或输入配对码。",
			"  說明:           區域網路裝置首次存取必須在終端機執行 `mgy pair` 掃碼或輸入配對碼。",
			"  Description:    LAN devices must run `mgy pair` on the terminal to pair on first access.",
			"  説明:           LAN 端末の初回アクセス時は `mgy pair` でペアリングが必要です。",
			"  Açıklama:       Yerel ağ cihazları ilk erişimde terminalde `mgy pair` çalıştırıp eşleşmelidir.",
		))
	}
	fmt.Println("--------------------------------------------------")
	fmt.Println(i18n.T5(
		"  💡 切换策略: 执行 `mgy lan` 可进入交互式切换。",
		"  💡 切換策略: 執行 `mgy lan` 可進入互動式切換。",
		"  💡 Switch Policy: Run `mgy lan` to switch interactively.",
		"  💡 ポリシー切替: `mgy lan` で対話的に切り替えられます。",
		"  💡 Politika Değiştir: Etkileşimli olarak değiştirmek için `mgy lan` çalıştırın.",
	))
	fmt.Println()
}

func runLanHelp() {
	if i18n.IsZh() {
		fmt.Print(`🌐 Multigravity (mgy) - 局域网访问与配对安全策略配置

用法:
  mgy lan               交互式选择并切换局域网安全策略 (Trust LAN / Standard Pair)
  mgy lan status        查看当前局域网 IP 与配对策略状态
  mgy lan trust (或 on) 切换为局域网免配对信任放行
  mgy lan pair (或 off) 切换为局域网标准安全配对 (需配对码)
  mgy lan help          显示此帮助信息
`)
	} else if i18n.IsZhHant() {
		fmt.Print(`🌐 Multigravity (mgy) - 區域網路存取與配對安全策略設定

用法:
  mgy lan               互動式選擇並切換區域網路安全策略 (Trust LAN / Standard Pair)
  mgy lan status        檢視目前區域網路 IP 與配對策略狀態
  mgy lan trust (或 on) 切換為區域網路免配對信任放行
  mgy lan pair (或 off) 切換為區域網路標準安全配對 (需配對碼)
  mgy lan help          顯示此說明資訊
`)
	} else if i18n.IsJa() {
		fmt.Print(`🌐 Multigravity (mgy) - LAN アクセス＆ペアリングセキュリティ設定

使い方:
  mgy lan               対話形式で LAN セキュリティポリシーを切り替え (Trust LAN / Standard Pair)
  mgy lan status        現在の LAN IP とペアリングポリシー状態を表示
  mgy lan trust (or on) LAN 内のペアリング不要アクセスを許可
  mgy lan pair (or off) 標準の安全なペアリング必須モードに切り替え
  mgy lan help          このヘルプを表示
`)
	} else if i18n.IsTr() {
		fmt.Print(`🌐 Multigravity (mgy) - Yerel Ağ Erişim ve Eşleştirme Güvenlik Politikası

Kullanım:
  mgy lan               Yerel ağ güvenlik politikasını etkileşimli seçin (Trust LAN / Standard Pair)
  mgy lan status        Mevcut yerel ağ IP adresini ve eşleştirme politikasını görüntüleyin
  mgy lan trust (veya on)  Eşleştirmesiz yerel ağ güvenini etkinleştirin
  mgy lan pair (veya off)  Standart güvenli eşleştirmeyi etkinleştirin (eşleştirme kodu gerekir)
  mgy lan help          Bu yardım mesajını gösterin
`)
	} else {
		fmt.Print(`🌐 Multigravity (mgy) - LAN Access & Pairing Security Policy

Usage:
  mgy lan               Interactively choose and switch LAN security policy (Trust LAN / Standard Pair)
  mgy lan status        View current LAN IP and pairing policy status
  mgy lan trust (or on) Enable LAN trust without pairing
  mgy lan pair (or off) Enable standard secure pairing (pairing code required)
  mgy lan help          Show this help message
`)
	}
}
