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
		fmt.Fprint(os.Stderr, i18n.Sprintf11(
			"❌ 未知参数: %s\n\n",
			"❌ 未知參數: %s\n\n",
			"❌ Unknown argument: %s\n\n",
			"❌ 不明な引数です: %s\n\n",
			"❌ Bilinmeyen argüman: %s\n\n",
			"❌ Tham số không xác định: %s\n\n",
			"❌ 알 수 없는 인수: %s\n\n",
			"❌ Argumento desconhecido: %s\n\n",
			"❌ Неизвестный аргумент: %s\n\n",
			"❌ Argumento desconocido: %s\n\n",
			"❌ Unbekanntes Argument: %s\n\n",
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
		lanIP = i18n.T11(
			"未探测到 (请检查局域网连接)",
			"未偵測到 (請檢查區域網路連線)",
			"Not detected (check LAN connection)",
			"未検出（LAN 接続を確認してください）",
			"Algılanamadı (yerel ağ bağlantısını kontrol edin)",
			"Không phát hiện được (kiểm tra kết nối LAN)",
			"감지되지 않음 (LAN 연결을 확인하세요)",
			"Não detectado (verifique a conexão LAN)",
			"Не обнаружен (проверьте подключение к LAN)",
			"No detectada (verifica la conexión LAN)",
			"Nicht erkannt (LAN-Verbindung prüfen)",
		)
	}

	fmt.Println()
	fmt.Println(i18n.T11(
		"🌐 Multigravity 局域网配对安全策略配置",
		"🌐 Multigravity 區域網路配對安全策略設定",
		"🌐 Multigravity LAN Pairing Security Policy Configuration",
		"🌐 Multigravity LAN ペアリングセキュリティポリシー設定",
		"🌐 Multigravity Yerel Ağ Eşleştirme Güvenlik Politikası",
		"🌐 Cấu hình chính sách bảo mật ghép nối LAN Multigravity",
		"🌐 Multigravity LAN 페어링 보안 정책 설정",
		"🌐 Configuração de política de pareamento LAN do Multigravity",
		"🌐 Настройка политики безопасности сопряжения по LAN в Multigravity",
		"🌐 Política de seguridad de vinculación LAN de Multigravity",
		"🌐 Multigravity LAN-Kopplungs-Sicherheitsrichtlinie",
	))
	fmt.Println("--------------------------------------------------")
	fmt.Print(i18n.Sprintf11(
		"➜  当前局域网 IP:   %s\n",
		"➜  目前區域網路 IP: %s\n",
		"➜  Current LAN IP:   %s\n",
		"➜  現在の LAN IP:   %s\n",
		"➜  Mevcut LAN IP:    %s\n",
		"➜  IP LAN hiện tại:  %s\n",
		"➜  현재 LAN IP:      %s\n",
		"➜  IP LAN atual:     %s\n",
		"➜  Текущий LAN IP:   %s\n",
		"➜  IP LAN actual:    %s\n",
		"➜  Aktuelle LAN-IP:  %s\n",
		lanIP,
	))
	if currentTrust {
		fmt.Println(i18n.T11(
			"➜  当前安全策略:   局域网已信任免密放行 (Trust LAN: 免配对码)",
			"➜  目前安全策略:   區域網路已信任免密放行 (Trust LAN: 免配對碼)",
			"➜  Current Policy:   LAN Trusted without pairing (Trust LAN: No pairing code)",
			"➜  現在のポリシー:  LAN 信頼・ペアリング不要 (Trust LAN: コード不要)",
			"➜  Mevcut Politika:  Yerel Ağ Güvenilir (Trust LAN: Eşleştirme kodu gerekmez)",
			"➜  Chính sách hiện tại: Tin cậy LAN không cần ghép nối (Trust LAN)",
			"➜  현재 정책:        LAN 신뢰 · 페어링 생략 (Trust LAN)",
			"➜  Política atual:   LAN confiável sem pareamento (Trust LAN)",
			"➜  Текущая политика: Доверие LAN без сопряжения (Trust LAN)",
			"➜  Política actual:  LAN de confianza sin vinculación (Trust LAN)",
			"➜  Aktuelle Richtlinie: LAN vertrauen ohne Kopplung (Trust LAN)",
		))
	} else {
		fmt.Println(i18n.T11(
			"➜  当前安全策略:   局域网标准安全配对 (Standard Pair: 需扫码/配对码)",
			"➜  目前安全策略:   區域網路標準安全配對 (Standard Pair: 需掃碼/配對碼)",
			"➜  Current Policy:   LAN Standard Pairing (Standard Pair: QR code or pairing code required)",
			"➜  現在のポリシー:  LAN 標準セキュアペアリング (Standard Pair: QR/コード必須)",
			"➜  Mevcut Politika:  Standart Güvenli Eşleştirme (Standard Pair: QR veya kod gerekli)",
			"➜  Chính sách hiện tại: Ghép nối chuẩn LAN (Standard Pair: cần mã QR hoặc mã ghép nối)",
			"➜  현재 정책:        LAN 표준 보안 페어링 (Standard Pair: QR/코드 필요)",
			"➜  Política atual:   Pareamento padrão LAN (Standard Pair: exige QR ou código)",
			"➜  Текущая политика: Стандартное сопряжение LAN (Standard Pair: требуется QR или код)",
			"➜  Política actual:  Vinculación estándar LAN (Standard Pair: requiere QR o código)",
			"➜  Aktuelle Richtlinie: Standard-LAN-Kopplung (Standard Pair: QR- oder Kopplungscode nötig)",
		))
	}
	fmt.Println("--------------------------------------------------")
	fmt.Println(i18n.T11(
		"请选择要设定的局域网访问策略:",
		"請選擇要設定的區域網路存取策略:",
		"Select LAN access security policy:",
		"設定する LAN アクセスポリシーを選択してください:",
		"Ayarlamak istediğiniz yerel ağ erişim politikasını seçin:",
		"Chọn chính sách bảo mật truy cập LAN:",
		"설정할 LAN 접근 보안 정책을 선택하세요:",
		"Selecione a política de segurança de acesso LAN:",
		"Выберите политику безопасности доступа по LAN:",
		"Selecciona la política de seguridad de acceso LAN:",
		"Wähle die Sicherheitsrichtlinie für LAN-Zugriff:",
	))
	fmt.Println(i18n.T11(
		"  [1] 局域网已信任免密放行 (Trust LAN) - 同一 Wi-Fi/以太网设备免配对直接访问",
		"  [1] 區域網路已信任免密放行 (Trust LAN) - 同一 Wi-Fi/乙太網路裝置免配對直接存取",
		"  [1] Trust LAN without pairing (Trust LAN) - Direct access for devices on the same Wi-Fi/Ethernet",
		"  [1] LAN を信頼してペアリング不要 (Trust LAN) - 同一 Wi-Fi/有線 LAN の端末から直接アクセス",
		"  [1] Yerel Ağa Güven (Trust LAN) - Aynı Wi-Fi/Ethernet üzerindeki cihazlar eşleştirmeden doğrudan erişir",
		"  [1] Tin cậy LAN không cần ghép nối (Trust LAN) - Thiết bị cùng Wi-Fi/Ethernet truy cập trực tiếp",
		"  [1] LAN 신뢰 · 페어링 생략 (Trust LAN) - 같은 Wi-Fi/이더넷 기기에서 바로 접속",
		"  [1] Confiar na LAN sem pareamento (Trust LAN) - Acesso direto no mesmo Wi-Fi/Ethernet",
		"  [1] Доверие LAN без сопряжения (Trust LAN) — прямой доступ для устройств в той же сети Wi-Fi/Ethernet",
		"  [1] Confiar en LAN sin vinculación (Trust LAN) — acceso directo para dispositivos en el mismo Wi-Fi/Ethernet",
		"  [1] LAN vertrauen ohne Kopplung (Trust LAN) — Direktzugriff für Geräte im selben WLAN/Ethernet",
	))
	fmt.Println(i18n.T11(
		"  [2] 局域网标准安全配对 (Standard Pair) - 首次连接必须通过二维码或配对码授权 (推荐)",
		"  [2] 區域網路標準安全配對 (Standard Pair) - 首次連線必須透過 QR Code 或配對碼授權 (推薦)",
		"  [2] LAN Standard Pairing (Standard Pair) - Authorization via QR or pairing code required (Recommended)",
		"  [2] LAN 標準セキュアペアリング (Standard Pair) - 初回接続時に QR またはコード認証が必須（推奨）",
		"  [2] Standart Güvenli Eşleştirme (Standard Pair) - İlk bağlantıda QR veya eşleştirme kodu gerekir (Önerilen)",
		"  [2] Ghép nối chuẩn LAN (Standard Pair) - Yêu cầu mã QR hoặc mã ghép nối lần đầu (Khuyên dùng)",
		"  [2] LAN 표준 보안 페어링 (Standard Pair) - 최초 연결 시 QR 또는 페어링 코드 필요 (권장)",
		"  [2] Pareamento padrão LAN (Standard Pair) - Exige QR ou código no primeiro acesso (Recomendado)",
		"  [2] Стандартное сопряжение LAN (Standard Pair) — требуется QR или код при первом входе (Рекомендуется)",
		"  [2] Vinculación estándar LAN (Standard Pair) — requiere QR o código en el primer acceso (Recomendado)",
		"  [2] Standard-LAN-Kopplung (Standard Pair) — QR- oder Kopplungscode beim ersten Zugriff erforderlich (Empfohlen)",
	))
	fmt.Println(i18n.T11(
		"  [q] 退出 (保持当前配置不变)",
		"  [q] 離開 (維持目前設定不變)",
		"  [q] Quit (Keep current configuration)",
		"  [q] 終了（現在の設定を維持）",
		"  [q] Çık (Mevcut yapılandırmayı koru)",
		"  [q] Thoát (Giữ cấu hình hiện tại)",
		"  [q] 종료 (현재 설정 유지)",
		"  [q] Sair (Manter configuração atual)",
		"  [q] Выход (оставить текущие настройки)",
		"  [q] Salir (mantener la configuración actual)",
		"  [q] Beenden (aktuelle Konfiguration behalten)",
	))
	fmt.Print(i18n.T11(
		"\n请输入选项 [1/2/q]: ",
		"\n請輸入選項 [1/2/q]: ",
		"\nEnter choice [1/2/q]: ",
		"\n選択してください [1/2/q]: ",
		"\nSeçiminizi girin [1/2/q]: ",
		"\nNhập lựa chọn [1/2/q]: ",
		"\n선택 입력 [1/2/q]: ",
		"\nDigite sua escolha [1/2/q]: ",
		"\nВведите вариант [1/2/q]: ",
		"\nIngresa tu opción [1/2/q]: ",
		"\nAuswahl eingeben [1/2/q]: ",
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
		fmt.Println(i18n.T11(
			"已取消操作，配置保持不变。",
			"已取消操作，設定維持不變。",
			"Operation cancelled, configuration unchanged.",
			"操作をキャンセルしました。設定は変更されていません。",
			"İşlem iptal edildi, yapılandırma değiştirilmedi.",
			"Đã hủy thao tác, cấu hình không đổi.",
			"작업을 취소했습니다. 설정은 변경되지 않았습니다.",
			"Operação cancelada, configuração inalterada.",
			"Операция отменена, настройки не изменены.",
			"Operación cancelada, configuración sin cambios.",
			"Abgebrochen, Konfiguration unverändert.",
		))
	default:
		fmt.Println(i18n.T11(
			"❌ 无效选项，已退出。",
			"❌ 無效選項，已離開。",
			"❌ Invalid choice, exited.",
			"❌ 無効な選択のため終了しました。",
			"❌ Geçersiz seçim, çıkıldı.",
			"❌ Lựa chọn không hợp lệ, đã thoát.",
			"❌ 잘못된 선택입니다. 종료합니다.",
			"❌ Opção inválida, encerrado.",
			"❌ Неверный выбор, выход.",
			"❌ Opción inválida, saliendo.",
			"❌ Ungültige Auswahl, beendet.",
		))
	}
}

func applyLanPolicy(trust bool) {
	val := "0"
	desc := i18n.T11(
		"局域网标准安全配对 (需配对码)",
		"區域網路標準安全配對 (需配對碼)",
		"LAN Standard Pairing (Pairing code required)",
		"LAN 標準セキュアペアリング（コード必須）",
		"Standart Yerel Ağ Eşleştirmesi (Eşleştirme kodu gerekli)",
		"Ghép nối chuẩn LAN (cần mã ghép nối)",
		"LAN 표준 보안 페어링 (페어링 코드 필요)",
		"Pareamento padrão LAN (código obrigatório)",
		"Стандартное сопряжение LAN (требуется код)",
		"Vinculación estándar LAN (requiere código)",
		"Standard-LAN-Kopplung (Kopplungscode erforderlich)",
	)
	if trust {
		val = "1"
		desc = i18n.T11(
			"局域网已信任免密放行 (免配对)",
			"區域網路已信任免密放行 (免配對)",
			"Trust LAN without pairing (No pairing code)",
			"LAN 信頼・ペアリング不要（コード不要）",
			"Eşleştirmesiz Yerel Ağ Güveni (Eşleştirme kodu gerekmez)",
			"Tin cậy LAN không cần ghép nối (không cần mã)",
			"LAN 신뢰 · 페어링 생략 (코드 불필요)",
			"Confiar na LAN sem pareamento (sem código)",
			"Доверие LAN без сопряжения (без кода)",
			"Confiar en LAN sin vinculación (sin código)",
			"LAN vertrauen ohne Kopplung (kein Code nötig)",
		)
	}

	path, err := config.UpdateEnvVariables(map[string]string{
		"MULTIGRAVITY_TRUST_LAN": val,
	})
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.Sprintf11(
			"❌ 保存配置失败: %v\n",
			"❌ 儲存設定失敗: %v\n",
			"❌ Failed to save configuration: %v\n",
			"❌ 設定の保存に失敗しました: %v\n",
			"❌ Yapılandırma kaydedilemedi: %v\n",
			"❌ Lưu cấu hình thất bại: %v\n",
			"❌ 설정 저장 실패: %v\n",
			"❌ Falha ao salvar configuração: %v\n",
			"❌ Не удалось сохранить конфигурацию: %v\n",
			"❌ No se pudo guardar la configuración: %v\n",
			"❌ Konfiguration konnte nicht gespeichert werden: %v\n",
			err,
		))
		return
	}

	fmt.Print(i18n.Sprintf11(
		"\n✅ 已成功将局域网策略更新为: %s\n",
		"\n✅ 已成功將區域網路策略更新為: %s\n",
		"\n✅ Successfully updated LAN policy to: %s\n",
		"\n✅ LAN ポリシーを更新しました: %s\n",
		"\n✅ Yerel ağ politikası güncellendi: %s\n",
		"\n✅ Đã cập nhật chính sách LAN thành: %s\n",
		"\n✅ LAN 정책이 업데이트되었습니다: %s\n",
		"\n✅ Política LAN atualizada para: %s\n",
		"\n✅ Политика LAN обновлена: %s\n",
		"\n✅ Política LAN actualizada a: %s\n",
		"\n✅ LAN-Richtlinie aktualisiert auf: %s\n",
		desc,
	))
	fmt.Print(i18n.Sprintf11(
		"📁 配置文件: %s\n",
		"📁 設定檔: %s\n",
		"📁 Config file: %s\n",
		"📁 設定ファイル: %s\n",
		"📁 Yapılandırma dosyası: %s\n",
		"📁 Tệp cấu hình: %s\n",
		"📁 설정 파일: %s\n",
		"📁 Arquivo de configuração: %s\n",
		"📁 Файл конфигурации: %s\n",
		"📁 Archivo de configuración: %s\n",
		"📁 Konfigurationsdatei: %s\n",
		path,
	))
	fmt.Println(i18n.T11(
		"💡 提示: 下次启动 `mgy` 将默认使用此策略；若网关已在运行，重启后立即生效。",
		"💡 提示: 下次啟動 `mgy` 將預設使用此策略；若閘道已在執行，重新啟動後立即生效。",
		"💡 Tip: Next launch of `mgy` will use this policy; if gateway is running, restart to apply.",
		"💡 ヒント: 次回の `mgy` 起動時から適用されます。稼働中の場合は再起動してください。",
		"💡 İpucu: Bir sonraki `mgy` başlatılışında bu politika kullanılır; Gateway çalışıyorsa uygulamak için yeniden başlatın.",
		"💡 Mẹo: Lần chạy `mgy` tới sẽ dùng chính sách này; nếu Gateway đang chạy, hãy khởi động lại để áp dụng.",
		"💡 팁: 다음 `mgy` 실행부터 이 정책이 적용됩니다. 게이트웨이가 실행 중이면 재시작하세요.",
		"💡 Dica: O próximo lançamento do `mgy` usará esta política; se o gateway já estiver rodando, reinicie para aplicar.",
		"💡 Совет: политика применится при следующем запуске `mgy`; если шлюз уже работает, перезапустите его.",
		"💡 Consejo: el próximo inicio de `mgy` usará esta política; si el Gateway ya está activo, reinícialo para aplicarla.",
		"💡 Tipp: Beim nächsten Start von `mgy` gilt diese Richtlinie; falls das Gateway bereits läuft, starte es neu.",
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
	fmt.Println(i18n.T11(
		"🌐 Multigravity 局域网安全策略状态",
		"🌐 Multigravity 區域網路安全策略狀態",
		"🌐 Multigravity LAN Security Policy Status",
		"🌐 Multigravity LAN セキュリティポリシー状態",
		"🌐 Multigravity Yerel Ağ Güvenlik Politikası Durumu",
		"🌐 Trạng thái chính sách bảo mật LAN Multigravity",
		"🌐 Multigravity LAN 보안 정책 상태",
		"🌐 Status da política de segurança LAN do Multigravity",
		"🌐 Статус политики безопасности LAN в Multigravity",
		"🌐 Estado de la política de seguridad LAN de Multigravity",
		"🌐 Multigravity LAN-Sicherheitsrichtlinien-Status",
	))
	fmt.Println("--------------------------------------------------")
	fmt.Print(i18n.Sprintf11(
		"  局域网 IP:      %s\n",
		"  區域網路 IP:    %s\n",
		"  LAN IP:         %s\n",
		"  LAN IP:         %s\n",
		"  LAN IP:         %s\n",
		"  IP LAN:         %s\n",
		"  LAN IP:         %s\n",
		"  IP LAN:         %s\n",
		"  LAN IP:         %s\n",
		"  IP LAN:         %s\n",
		"  LAN-IP:         %s\n",
		lanIP,
	))
	if currentTrust {
		fmt.Println(i18n.T11(
			"  配对模式:       已信任免密放行 (MULTIGRAVITY_TRUST_LAN=1)",
			"  配對模式:       已信任免密放行 (MULTIGRAVITY_TRUST_LAN=1)",
			"  Pairing Mode:   Trusted without pairing (MULTIGRAVITY_TRUST_LAN=1)",
			"  ペアリング方式: 信頼済み LAN・コード不要 (MULTIGRAVITY_TRUST_LAN=1)",
			"  Eşleştirme Modu: Eşleştirmesiz güvenilir LAN (MULTIGRAVITY_TRUST_LAN=1)",
			"  Chế độ ghép nối: Tin cậy LAN không cần ghép nối (MULTIGRAVITY_TRUST_LAN=1)",
			"  페어링 모드:    LAN 신뢰 · 페어링 생략 (MULTIGRAVITY_TRUST_LAN=1)",
			"  Modo pareamento: LAN confiável sem pareamento (MULTIGRAVITY_TRUST_LAN=1)",
			"  Сопряжение:     Доверие LAN без сопряжения (MULTIGRAVITY_TRUST_LAN=1)",
			"  Vinculación:    LAN de confianza sin código (MULTIGRAVITY_TRUST_LAN=1)",
			"  Kopplungsmodus: LAN vertrauen ohne Kopplung (MULTIGRAVITY_TRUST_LAN=1)",
		))
		fmt.Println(i18n.T11(
			"  说明:           局域网内任意客户端均可直接接入控制台，无需扫码配对。",
			"  說明:           區域網路內任意用戶端皆可直接存取控制台，無需掃碼配對。",
			"  Description:    Any client in the LAN can access the console directly without pairing.",
			"  説明:           同一 LAN 内のクライアントはペアリング不要で直接アクセスできます。",
			"  Açıklama:       Yerel ağdaki istemciler eşleştirme gerekmeden konsola doğrudan erişebilir.",
			"  Mô tả:          Mọi thiết bị trong mạng LAN đều có thể truy cập trực tiếp mà không cần ghép nối.",
			"  설명:           같은 LAN의 모든 클라이언트가 페어링 없이 바로 접속할 수 있습니다.",
			"  Descrição:      Qualquer cliente na LAN acessa o console diretamente sem pareamento.",
			"  Описание:       Любой клиент в LAN может подключаться напрямую без сопряжения.",
			"  Descripción:    Cualquier cliente en la LAN puede acceder directamente sin vincularse.",
			"  Beschreibung:   Jeder Client im LAN kann ohne Kopplung direkt auf die Konsole zugreifen.",
		))
	} else {
		fmt.Println(i18n.T11(
			"  配对模式:       标准安全配对 (MULTIGRAVITY_TRUST_LAN=0)",
			"  配對模式:       標準安全配對 (MULTIGRAVITY_TRUST_LAN=0)",
			"  Pairing Mode:   Standard Pairing (MULTIGRAVITY_TRUST_LAN=0)",
			"  ペアリング方式: 標準セキュアペアリング (MULTIGRAVITY_TRUST_LAN=0)",
			"  Eşleştirme Modu: Standart Güvenli Eşleştirme (MULTIGRAVITY_TRUST_LAN=0)",
			"  Chế độ ghép nối: Ghép nối chuẩn (MULTIGRAVITY_TRUST_LAN=0)",
			"  페어링 모드:    표준 보안 페어링 (MULTIGRAVITY_TRUST_LAN=0)",
			"  Modo pareamento: Pareamento padrão (MULTIGRAVITY_TRUST_LAN=0)",
			"  Сопряжение:     Стандартное сопряжение (MULTIGRAVITY_TRUST_LAN=0)",
			"  Vinculación:    Vinculación estándar (MULTIGRAVITY_TRUST_LAN=0)",
			"  Kopplungsmodus: Standard-Kopplung (MULTIGRAVITY_TRUST_LAN=0)",
		))
		fmt.Println(i18n.T11(
			"  说明:           局域网设备首次访问必须在终端执行 `mgy pair` 扫码或输入配对码。",
			"  說明:           區域網路裝置首次存取必須在終端機執行 `mgy pair` 掃碼或輸入配對碼。",
			"  Description:    LAN devices must run `mgy pair` on the terminal to pair on first access.",
			"  説明:           LAN 端末の初回アクセス時は `mgy pair` でペアリングが必要です。",
			"  Açıklama:       Yerel ağ cihazları ilk erişimde terminalde `mgy pair` çalıştırıp eşleşmelidir.",
			"  Mô tả:          Thiết bị LAN cần chạy `mgy pair` trên terminal để ghép nối trong lần đầu truy cập.",
			"  설명:           LAN 기기는 최초 접속 시 터미널에서 `mgy pair`로 페어링해야 합니다.",
			"  Descrição:      Dispositivos LAN devem executar `mgy pair` no terminal no primeiro acesso.",
			"  Описание:       Для первого входа устройствам в LAN требуется сопряжение через `mgy pair`.",
			"  Descripción:    Los dispositivos LAN deben ejecutar `mgy pair` en la terminal en el primer acceso.",
			"  Beschreibung:   LAN-Geräte müssen beim ersten Zugriff über `mgy pair` gekoppelt werden.",
		))
	}
	fmt.Println("--------------------------------------------------")
	fmt.Println(i18n.T11(
		"  💡 切换策略: 执行 `mgy lan` 可进入交互式切换。",
		"  💡 切換策略: 執行 `mgy lan` 可進入互動式切換。",
		"  💡 Switch Policy: Run `mgy lan` to switch interactively.",
		"  💡 ポリシー切替: `mgy lan` で対話的に切り替えられます。",
		"  💡 Politika Değiştir: Etkileşimli olarak değiştirmek için `mgy lan` çalıştırın.",
		"  💡 Đổi chính sách: Chạy `mgy lan` để chọn tương tác.",
		"  💡 정책 변경: `mgy lan`을 실행해 대화형으로 전환할 수 있습니다.",
		"  💡 Trocar política: Execute `mgy lan` para alternar interativamente.",
		"  💡 Смена политики: выполните `mgy lan` для интерактивного выбора.",
		"  💡 Cambiar política: ejecuta `mgy lan` para cambiar de forma interactiva.",
		"  💡 Richtlinie ändern: Führe `mgy lan` für die interaktive Auswahl aus.",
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
	} else if i18n.IsRu() {
		fmt.Print(`🌐 Multigravity (mgy) — Политика доступа и сопряжения в локальной сети (LAN)

Использование:
  mgy lan                Интерактивно выбрать политику безопасности LAN (Trust LAN / Standard Pair)
  mgy lan status         Показать текущий LAN IP и политику сопряжения
  mgy lan trust (или on) Включить доверие LAN без кода сопряжения
  mgy lan pair (или off) Включить стандартное сопряжение (требуется код)
  mgy lan help           Показать эту справку
`)
	} else if i18n.IsEs() {
		fmt.Print(`🌐 Multigravity (mgy) - Política de acceso y vinculación LAN

Uso:
  mgy lan               Elegir interactivamente la política LAN (Trust LAN / Standard Pair)
  mgy lan status        Ver la IP LAN actual y el estado de la política de vinculación
  mgy lan trust (o on)  Activar confianza LAN sin vinculación
  mgy lan pair (o off)  Activar vinculación segura estándar (requiere código)
  mgy lan help          Mostrar esta ayuda
`)
	} else if i18n.IsDe() {
		fmt.Print(`🌐 Multigravity (mgy) – LAN-Zugriffs- und Kopplungsrichtlinie

Verwendung:
  mgy lan                  LAN-Sicherheitsrichtlinie interaktiv wählen (Trust LAN / Standard Pair)
  mgy lan status           Aktuelle LAN-IP und Kopplungsrichtlinie anzeigen
  mgy lan trust (oder on)  LAN ohne Kopplung vertrauen
  mgy lan pair (oder off)  Standard-Kopplung aktivieren (Kopplungscode erforderlich)
  mgy lan help             Diese Hilfe anzeigen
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
