package main

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/hub"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/tunnel"
)

type gatewayStartupBannerResult struct {
	bannerShownPortalURL string
	initialQRHost        string
	printedInitialQR     bool
	shouldPrintQR        bool
}

type gatewayStartupBannerParams struct {
	authPolicy        auth.AuthPolicy
	authStore         *auth.AuthStore
	cfCfg             config.CloudflareConfig
	cfDomain          string
	cfDomainMode      string
	cliConflictNotice string
	customRelayRes    *tunnel.CFTunnelResult
	ddnsHost          *string
	disableDiscovery  bool
	extraHosts        []string
	forceE2EE         bool
	host              *string
	hubCfg            hubLaunchConfig
	hubMgr            *hub.Hub
	ipv6Active        bool
	lanDisplay        string
	listenAddr        string
	nativeTLSPort     int
	nodeAgent         *hub.NodeAgent
	pairingMgr        *auth.PairingManager
	port              *int
	printQR           *bool
	pushSummary       string
	qrDDNSParam       string
	qrExplicitlySet   bool
	qrHost            string
	qrLANHost         string
	qrPort            int
	qrSSL             bool
	relayDisableWeb   bool
	startupDiscovered []hub.DiscoveredNode
	strictReplay      bool
	tlsListenAddr     string
	tlsPortFlag       *int
	tlsServer         *http.Server
	upstreamDesc      string
}

func printGatewayStartupBanner(bp gatewayStartupBannerParams) gatewayStartupBannerResult {
	authPolicy := bp.authPolicy
	authStore := bp.authStore
	cfCfg := bp.cfCfg
	cfDomain := bp.cfDomain
	cfDomainMode := bp.cfDomainMode
	cliConflictNotice := bp.cliConflictNotice
	customRelayRes := bp.customRelayRes
	ddnsHost := bp.ddnsHost
	disableDiscovery := bp.disableDiscovery
	extraHosts := bp.extraHosts
	forceE2EE := bp.forceE2EE
	host := bp.host
	hubCfg := bp.hubCfg
	hubMgr := bp.hubMgr
	ipv6Active := bp.ipv6Active
	lanDisplay := bp.lanDisplay
	listenAddr := bp.listenAddr
	nativeTLSPort := bp.nativeTLSPort
	nodeAgent := bp.nodeAgent
	pairingMgr := bp.pairingMgr
	port := bp.port
	printQR := bp.printQR
	pushSummary := bp.pushSummary
	qrDDNSParam := bp.qrDDNSParam
	qrExplicitlySet := bp.qrExplicitlySet
	qrHost := bp.qrHost
	qrLANHost := bp.qrLANHost
	qrPort := bp.qrPort
	qrSSL := bp.qrSSL
	relayDisableWeb := bp.relayDisableWeb
	startupDiscovered := bp.startupDiscovered
	strictReplay := bp.strictReplay
	tlsListenAddr := bp.tlsListenAddr
	tlsPortFlag := bp.tlsPortFlag
	tlsServer := bp.tlsServer
	upstreamDesc := bp.upstreamDesc
	_ = host
	_ = listenAddr
	_ = nativeTLSPort
	_ = tlsPortFlag

	lanURL := "-"
	if lanDisplay != "" {
		lanURL = fmt.Sprintf("http://%s:%d", lanDisplay, *port)
	}

	deviceCount := len(authStore.ListDevices())
	deviceDesc := i18n.T20("0 台", "0 台", "0 devices", "0 台", "0 cihaz", "0 thiết bị", "0대", "0 dispositivos", "0 устройств", "0 dispositivos", "0 Geräte", "0 appareil", "0 perangkat", "0 อุปกรณ์", "0 dispositivi", "0 urządzeń", "0 أجهزة", "0 пристроїв", "0 מכשירים", "0 peranti")
	if deviceCount > 0 {
		if i18n.IsPl() {
			deviceDesc = fmt.Sprintf("%d %s", deviceCount, i18n.PluralPl(deviceCount, "sparowane urządzenie", "sparowane urządzenia", "sparowanych urządzeń"))
		} else if i18n.IsAr() {
			deviceDesc = i18n.PluralAr(deviceCount, "0 أجهزة مقترنة", "جهاز مقترن واحد", "جهازان مقترنان", fmt.Sprintf("%d أجهزة مقترنة", deviceCount), fmt.Sprintf("%d جهازاً مقترناً", deviceCount), fmt.Sprintf("%d جهاز مقترن", deviceCount))
		} else if i18n.IsUk() {
			deviceDesc = fmt.Sprintf("%d %s", deviceCount, i18n.PluralUk(deviceCount, "сполучений пристрій", "сполучені пристрої", "сполучених пристроїв"))
		} else if i18n.IsHe() {
			deviceDesc = i18n.PluralHe(deviceCount, "מכשיר אחד מצומד", "2 מכשירים מצומדים", fmt.Sprintf("%d מכשירים מצומדים", deviceCount))
		} else {
			deviceDesc = i18n.Sprintf20("%d 台已配对", "%d 台已配對", "%d device(s) paired", "%d 台ペアリング済み", "%d cihaz eşleştirildi", "%d thiết bị đã ghép nối", "%d대 페어링됨", "%d dispositivo(s) pareado(s)", "сопряжено: %d", "%d dispositivo(s) vinculado(s)", "%d gekoppelt", "%d appareil(s) appairé(s)", "%d perangkat terpasang", "จับคู่แล้ว %d อุปกรณ์", "%d dispositivo/i associato/i", "%d sparowanych urządzeń", "%d أجهزة مقترنة", "сполучено: %d", "%d מכשירים מצומדים", "%d peranti dipadankan", deviceCount)
		}
	}

	// 打印清爽紧凑的启动看板
	fmt.Println()
	fmt.Printf("  Multigravity (mgy) v%s\n", Version)
	fmt.Println("  --------------------------------------------------")
	fmt.Print(i18n.Sprintf20(
		"  ➜  本地访问:   http://127.0.0.1:%d (免配对)\n",
		"  ➜  本機存取:   http://127.0.0.1:%d (免配對)\n",
		"  ➜  Local:        http://127.0.0.1:%d (No pairing needed)\n",
		"  ➜  ローカル:     http://127.0.0.1:%d (ペアリング不要)\n",
		"  ➜  Yerel:        http://127.0.0.1:%d (Eşleştirme gerekmez)\n",
		"  ➜  Cục bộ:       http://127.0.0.1:%d (Không cần ghép nối)\n",
		"  ➜  로컬:         http://127.0.0.1:%d (페어링 불필요)\n",
		"  ➜  Local:        http://127.0.0.1:%d (Sem pareamento)\n",
		"  ➜  Локально:     http://127.0.0.1:%d (без сопряжения)\n",
		"  ➜  Local:        http://127.0.0.1:%d (Sin vinculación)\n",
		"  ➜  Lokal:        http://127.0.0.1:%d (Ohne Kopplung)\n",
		"  ➜  Local :       http://127.0.0.1:%d (Sans appairage)\n",
		"  ➜  Lokal:        http://127.0.0.1:%d (Tanpa pemasangan)\n",
		"  ➜  ในเครื่อง:     http://127.0.0.1:%d (ไม่ต้องจับคู่)\n",
		"  ➜  Locale:       http://127.0.0.1:%d (Nessuna associazione richiesta)\n",
		"  ➜  Lokalnie:     http://127.0.0.1:%d (Bez parowania)\n",
		"  ➜  محلي:         http://127.0.0.1:%d (لا يتطلب إقراناً)\n",
		"  ➜  Локально:     http://127.0.0.1:%d (без сполучення)\n",
		"  ➜  מקומי:        http://127.0.0.1:%d (ללא צורך בצימוד)\n",
		"  ➜  Tempatan:     http://127.0.0.1:%d (Tidak perlu pemadanan)\n",
		*port,
	))
	if lanURL != "-" {
		if authPolicy.TrustLAN {
			fmt.Print(i18n.Sprintf20(
				"  ➜  局域网络:   %s (已信任免配对)\n",
				"  ➜  區域網路:   %s (已信任免配對)\n",
				"  ➜  LAN:          %s (Trusted, no pairing needed)\n",
				"  ➜  LAN:          %s (信頼済み・ペアリング不要)\n",
				"  ➜  Yerel Ağ:     %s (Güvenilir, eşleştirme gerekmez)\n",
				"  ➜  Mạng LAN:     %s (Đáng tin cậy, không cần ghép nối)\n",
				"  ➜  LAN:          %s (신뢰됨, 페어링 불필요)\n",
				"  ➜  LAN:          %s (Confiável, sem pareamento)\n",
				"  ➜  LAN:          %s (доверенная сеть, без сопряжения)\n",
				"  ➜  LAN:          %s (De confianza, sin vinculación)\n",
				"  ➜  LAN:          %s (Vertrauenswürdig, ohne Kopplung)\n",
				"  ➜  LAN :         %s (De confiance, sans appairage)\n",
				"  ➜  LAN:          %s (Tepercaya, tanpa pemasangan)\n",
				"  ➜  LAN:          %s (เชื่อถือแล้ว ไม่ต้องจับคู่)\n",
				"  ➜  LAN:          %s (Affidabile, nessuna associazione richiesta)\n",
				"  ➜  LAN:          %s (Zaufana, bez parowania)\n",
				"  ➜  LAN:          %s (موثوق، لا يتطلب إقراناً)\n",
				"  ➜  LAN:          %s (довірена мережа, без сполучення)\n",
				"  ➜  LAN:          %s (רשת מהימנה, ללא צורך בצימוד)\n",
				"  ➜  LAN:          %s (Dipercayai, tidak perlu pemadanan)\n",
				lanURL,
			))
		} else {
			fmt.Print(i18n.Sprintf20(
				"  ➜  局域网络:   %s (需配对码)\n",
				"  ➜  區域網路:   %s (需配對碼)\n",
				"  ➜  LAN:          %s (Pairing required)\n",
				"  ➜  LAN:          %s (ペアリング必須)\n",
				"  ➜  Yerel Ağ:     %s (Eşleştirme gerekir)\n",
				"  ➜  Mạng LAN:     %s (Cần ghép nối)\n",
				"  ➜  LAN:          %s (페어링 필요)\n",
				"  ➜  LAN:          %s (Pareamento obrigatório)\n",
				"  ➜  LAN:          %s (требуется сопряжение)\n",
				"  ➜  LAN:          %s (Requiere vinculación)\n",
				"  ➜  LAN:          %s (Kopplung erforderlich)\n",
				"  ➜  LAN :         %s (Appairage requis)\n",
				"  ➜  LAN:          %s (Perlu pemasangan)\n",
				"  ➜  LAN:          %s (ต้องจับคู่)\n",
				"  ➜  LAN:          %s (Associazione richiesta)\n",
				"  ➜  LAN:          %s (Wymagane parowanie)\n",
				"  ➜  LAN:          %s (يتطلب الإقران)\n",
				"  ➜  LAN:          %s (потрібне сполучення)\n",
				"  ➜  LAN:          %s (נדרש צימוד)\n",
				"  ➜  LAN:          %s (Pemadanan diperlukan)\n",
				lanURL,
			))
		}
	}
	if ipv6Active {
		fmt.Print(i18n.Sprintf20(
			"  ➜  双栈监听:   IPv4 / IPv6 双栈已开启 (%s | 支持 Tailscale/DDNS 直连)\n",
			"  ➜  雙堆疊監聽: IPv4 / IPv6 雙堆疊已開啟 (%s | 支援 Tailscale/DDNS 直連)\n",
			"  ➜  Listen Stack: IPv4 / IPv6 dual-stack enabled (%s | Tailscale/proxy/DDNS direct ready)\n",
			"  ➜  待受スタック: IPv4 / IPv6 デュアルスタック有効 (%s | Tailscale/DDNS 直接接続対応)\n",
			"  ➜  Dinleme:      IPv4 / IPv6 çift yığın etkin (%s | Tailscale/DDNS doğrudan hazır)\n",
			"  ➜  Nghe kép:     Đã bật IPv4 / IPv6 dual-stack (%s | Sẵn sàng Tailscale/proxy/DDNS trực tiếp)\n",
			"  ➜  듀얼 스택:    IPv4 / IPv6 듀얼 스택 활성화 (%s | Tailscale/프록시/DDNS 직접 연결 지원)\n",
			"  ➜  Pilha dupla:  IPv4 / IPv6 ativado (%s | Pronto para Tailscale/proxy/DDNS direto)\n",
			"  ➜  Двойной стек: IPv4 / IPv6 включён (%s | готов для прямого доступа Tailscale/DDNS)\n",
			"  ➜  Doble pila:   IPv4 / IPv6 activado (%s | listo para acceso directo Tailscale/DDNS)\n",
			"  ➜  Dual-Stack:   IPv4 / IPv6 aktiv (%s | bereit für Tailscale/DDNS-Direktzugriff)\n",
			"  ➜  Double pile : IPv4 / IPv6 activé (%s | prêt pour accès direct Tailscale/DDNS)\n",
			"  ➜  Dual-Stack:   IPv4 / IPv6 aktif (%s | siap untuk akses langsung Tailscale/DDNS)\n",
			"  ➜  สองสแต็ก:     เปิดใช้งาน IPv4 / IPv6 แล้ว (%s | พร้อมเชื่อมต่อตรงผ่าน Tailscale/DDNS)\n",
			"  ➜  Dual-Stack:   IPv4 / IPv6 attivo (%s | pronto per accesso diretto Tailscale/DDNS)\n",
			"  ➜  Dual-Stack:   IPv4 / IPv6 aktywny (%s | gotowy na bezpośredni dostęp Tailscale/DDNS)\n",
			"  ➜  مكدس الاستماع: تم تفعيل المكدس المزدوج IPv4 / IPv6 (%s | جاهز للوصول المباشر عبر Tailscale/proxy/DDNS)\n",
			"  ➜  Подвійний стек: IPv4 / IPv6 увімкнено (%s | готово для прямого доступу Tailscale/DDNS)\n",
			"  ➜  האזנה דו-ערוצית: IPv4 / IPv6 פעיל (%s | מוכן לגישה ישירה דרך Tailscale/DDNS)\n",
			"  ➜  Dwi-tindanan: IPv4 / IPv6 didayakan (%s | sedia untuk akses terus Tailscale/DDNS)\n",
			listenAddr,
		))
	}
	if tlsServer != nil {
		tlsDisplayHost := strings.TrimSpace(*ddnsHost)
		if tlsDisplayHost == "" {
			tlsDisplayHost = "<your-ddns-domain>"
		}
		cleanDisplayHost := strings.Trim(tlsDisplayHost, "[]")
		tlsDisplayURL := fmt.Sprintf("https://%s", net.JoinHostPort(cleanDisplayHost, strconv.Itoa(*tlsPortFlag)))
		if *tlsPortFlag == 443 {
			if strings.Contains(cleanDisplayHost, ":") {
				tlsDisplayURL = fmt.Sprintf("https://[%s]", cleanDisplayHost)
			} else {
				tlsDisplayURL = "https://" + cleanDisplayHost
			}
		}
		fmt.Print(i18n.Sprintf20(
			"  ➜  原生 HTTPS: %s (TLS 1.2+，证书自动热重载，监听 %s)\n",
			"  ➜  原生 HTTPS: %s (TLS 1.2+，憑證自動熱重新載入，監聽 %s)\n",
			"  ➜  Native HTTPS: %s (TLS 1.2+, auto-reload cert, listening on %s)\n",
			"  ➜  ネイティブ HTTPS: %s (TLS 1.2+、証明書自動リロード、待受 %s)\n",
			"  ➜  Yerel HTTPS:  %s (TLS 1.2+, sertifika otomatik yenilenir, dinlenen: %s)\n",
			"  ➜  HTTPS gốc:    %s (TLS 1.2+, tự nạp lại chứng chỉ, đang nghe %s)\n",
			"  ➜  기본 HTTPS:   %s (TLS 1.2+, 인증서 자동 리로드, 수신 %s)\n",
			"  ➜  HTTPS nativo: %s (TLS 1.2+, recarga automática de cert, ouvindo %s)\n",
			"  ➜  Нативный HTTPS: %s (TLS 1.2+, автоперезагрузка сертификата, порт %s)\n",
			"  ➜  HTTPS nativo: %s (TLS 1.2+, recarga automática de cert., escuchando en %s)\n",
			"  ➜  Natives HTTPS: %s (TLS 1.2+, automatisches Zertifikat-Reload, Port %s)\n",
			"  ➜  HTTPS natif : %s (TLS 1.2+, rechargement auto du certificat, écoute sur %s)\n",
			"  ➜  HTTPS Asli:   %s (TLS 1.2+, muat ulang sertifikat otomatis, mendengarkan %s)\n",
			"  ➜  HTTPS เนทีฟ:  %s (TLS 1.2+, รีโหลดใบรับรองอัตโนมัติ, รับฟังที่ %s)\n",
			"  ➜  HTTPS nativo: %s (TLS 1.2+, ricarica auto cert., in ascolto su %s)\n",
			"  ➜  Natywny HTTPS: %s (TLS 1.2+, auto-przeładowanie cert., nasłuch na %s)\n",
			"  ➜  HTTPS الأصلي: %s (TLS 1.2+، إعادة تحميل تلقائية للشهادة، يستمع على %s)\n",
			"  ➜  Нативний HTTPS: %s (TLS 1.2+, автоперезавантаження сертифіката, прослуховування %s)\n",
			"  ➜  HTTPS מובנה:  %s (TLS 1.2+, טעינה מחדש אוטומטית של האישור, מאזין ב-%s)\n",
			"  ➜  HTTPS Natif:  %s (TLS 1.2+, muat semula sijil automatik, mendengar pada %s)\n",
			tlsDisplayURL, tlsListenAddr,
		))
	}
	bannerShownPortalURL := ""
	if customRelayRes != nil {
		fmt.Print(i18n.Sprintf20(
			"  ➜  云端穿透:   自建 E2EE 中继已就绪 (%s | 跳过公共调度器)\n",
			"  ➜  雲端穿透:   自建 E2EE 中繼已就緒 (%s | 略過公共排程器)\n",
			"  ➜  Cloud Tunnel: Self-hosted E2EE relay active (%s | BYO-Relay)\n",
			"  ➜  クラウドトンネル: 自前 E2EE リレー稼働中 (%s | BYO-Relay)\n",
			"  ➜  Bulut Tüneli: Kendi E2EE Relay sunucunuz etkin (%s | BYO-Relay)\n",
			"  ➜  Cloud Tunnel: Relay E2EE tự lưu trữ đang hoạt động (%s | BYO-Relay)\n",
			"  ➜  클라우드 터널: 자체 호스팅 E2EE 릴레이 활성화 (%s | BYO-Relay)\n",
			"  ➜  Túnel na nuvem: Relay E2EE próprio ativo (%s | BYO-Relay)\n",
			"  ➜  Облачный туннель: собственный E2EE-релей активен (%s | BYO-Relay)\n",
			"  ➜  Túnel en la nube: relay E2EE propio activo (%s | BYO-Relay)\n",
			"  ➜  Cloud-Tunnel: Eigenes E2EE-Relay aktiv (%s | BYO-Relay)\n",
			"  ➜  Tunnel cloud : Relais E2EE auto-hébergé actif (%s | BYO-Relay)\n",
			"  ➜  Terowongan Cloud: Relay E2EE mandiri aktif (%s | BYO-Relay)\n",
			"  ➜  อุโมงค์คลาวด์: Relay E2EE แบบโฮสต์เองพร้อมใช้งาน (%s | BYO-Relay)\n",
			"  ➜  Tunnel cloud: Relay E2EE self-hosted attivo (%s | BYO-Relay)\n",
			"  ➜  Tunel w chmurze: Własny Relay E2EE aktywny (%s | BYO-Relay)\n",
			"  ➜  النفق السحابي: Relay مشفّر E2EE مستضاف ذاتياً نشط (%s | BYO-Relay)\n",
			"  ➜  Хмарний тунель: власний E2EE Relay активний (%s | BYO-Relay)\n",
			"  ➜  מנהרת ענן:    Relay E2EE באירוח עצמי פעיל (%s | BYO-Relay)\n",
			"  ➜  Terowong Awan: Relay E2EE dihos sendiri aktif (%s | BYO-Relay)\n",
			customRelayRes.URL,
		))
	} else if cfDomain != "" {
		if cfDomainMode == tunnel.ModeRelayV1 {
			fmt.Print(i18n.T20(
				"  ➜  云端穿透:   E2EE 端到端加密专属多池已就绪 (强制配对)\n",
				"  ➜  雲端穿透:   E2EE 端對端加密專屬多池已就緒 (強制配對)\n",
				"  ➜  Cloud Tunnel: E2EE exclusive multi-node relay active (Pairing required)\n",
				"  ➜  クラウドトンネル: E2EE 専用マルチノードリレー稼働中 (ペアリング必須)\n",
				"  ➜  Bulut Tüneli: E2EE çok düğümlü özel Relay etkin (Eşleştirme zorunlu)\n",
				"  ➜  Cloud Tunnel: Relay E2EE đa node riêng đang hoạt động (Cần ghép nối)\n",
				"  ➜  클라우드 터널: E2EE 전용 멀티노드 릴레이 활성화 (페어링 필수)\n",
				"  ➜  Túnel na nuvem: Relay E2EE multinó exclusivo ativo (Pareamento obrigatório)\n",
				"  ➜  Облачный туннель: выделенный E2EE-релей активен (требуется сопряжение)\n",
				"  ➜  Túnel en la nube: relay E2EE multinodo exclusivo activo (requiere vinculación)\n",
				"  ➜  Cloud-Tunnel: Dediziertes E2EE-Multinode-Relay aktiv (Kopplung erforderlich)\n",
				"  ➜  Tunnel cloud : Relais multi-nœuds E2EE dédié actif (Appairage requis)\n",
				"  ➜  Terowongan Cloud: Relay multinode E2EE khusus aktif (Perlu pemasangan)\n",
				"  ➜  อุโมงค์คลาวด์: Relay หลายโหนด E2EE เฉพาะพร้อมใช้งาน (ต้องจับคู่)\n",
				"  ➜  Tunnel cloud: Relay multi-nodo E2EE dedicato attivo (Associazione richiesta)\n",
				"  ➜  Tunel w chmurze: Dedykowany wielowęzłowy Relay E2EE aktywny (Wymagane parowanie)\n",
				"  ➜  النفق السحابي: Relay مشفّر E2EE متعدد العقد نشط (يتطلب الإقران)\n",
				"  ➜  Хмарний тунель: виділений багатовузловий E2EE Relay активний (потрібне сполучення)\n",
				"  ➜  מנהרת ענן:    Relay E2EE ייעודי רב-צמתים פעיל (נדרש צימוד)\n",
				"  ➜  Terowong Awan: Relay berbilang nod E2EE khusus aktif (Pemadanan diperlukan)\n",
			))
			if portalURL := tunnel.OfficialRelayPortalURL(cfCfg.WorkerURL, cfDomain); portalURL != "" {
				bannerShownPortalURL = portalURL
				fmt.Print(i18n.Sprintf20(
					"  ➜  专属公网:   %s (PC/手机浏览器直达，切节点免重配)\n",
					"  ➜  專屬公網:   %s (PC/手機瀏覽器直達，切節點免重配)\n",
					"  ➜  Public Web:   %s (PC/Mobile browser, survives node switches)\n",
					"  ➜  公開 Web:     %s (PC/スマホブラウザ直結、ノード切替時も再ペアリング不要)\n",
					"  ➜  Genel Web:    %s (PC/Mobil tarayıcı, düğüm değişiminde yeniden eşleştirme gerekmez)\n",
					"  ➜  Web công khai: %s (Trình duyệt PC/di động, giữ kết nối khi đổi node)\n",
					"  ➜  전용 웹:      %s (PC/모바일 브라우저 접속, 노드 전환 시 재페어링 불필요)\n",
					"  ➜  Web pública:  %s (Navegador PC/móvel, mantém ao trocar de nó)\n",
					"  ➜  Веб-доступ:   %s (браузер ПК/телефона, сохраняется при смене узла)\n",
					"  ➜  Web pública:  %s (navegador PC/móvil, persiste al cambiar de nodo)\n",
					"  ➜  Web-URL:      %s (PC-/Mobilbrowser, bleibt bei Knotenwechsel erhalten)\n",
					"  ➜  Web public :  %s (navigateur PC/mobile, persiste lors des changements de nœud)\n",
					"  ➜  Web Publik:   %s (browser PC/seluler, tetap aktif saat pindah node)\n",
					"  ➜  เว็บสาธารณะ:  %s (เบราว์เซอร์ PC/มือถือ ไม่ต้องจับคู่ใหม่เมื่อสลับโหนด)\n",
					"  ➜  Web pubblico: %s (browser PC/mobile, persiste al cambio nodo)\n",
					"  ➜  Web publiczny: %s (przeglądarka PC/mobilna, przetrwa zmianę węzła)\n",
					"  ➜  الويب العام:  %s (متصفح الحاسوب/الجوال، يستمر عبر تبديل العقد)\n",
					"  ➜  Публічний веб: %s (браузер ПК/смартфона, зберігається при зміні вузлів)\n",
					"  ➜  אינטרנט ציבורי: %s (דפדפן מחשב/נייד, נשמר בהחלפת צמתים)\n",
					"  ➜  Web Awam:     %s (Pelayar PC/mudah alih, kekal apabila menukar nod)\n",
					portalURL,
				))
			}
		} else {
			fmt.Print(i18n.T20(
				"  ➜  云端穿透:   Cloudflare 专属域名已生成 (强制配对)\n",
				"  ➜  雲端穿透:   Cloudflare 專屬網域已產生 (強制配對)\n",
				"  ➜  Cloud Tunnel: Cloudflare exclusive HTTPS domain active (Pairing required)\n",
				"  ➜  クラウドトンネル: Cloudflare 専用 HTTPS ドメイン稼働中 (ペアリング必須)\n",
				"  ➜  Bulut Tüneli: Cloudflare özel HTTPS alan adı etkin (Eşleştirme zorunlu)\n",
				"  ➜  Cloud Tunnel: Tên miền HTTPS riêng của Cloudflare đang hoạt động (Cần ghép nối)\n",
				"  ➜  클라우드 터널: Cloudflare 전용 HTTPS 도메인 활성화 (페어링 필수)\n",
				"  ➜  Túnel na nuvem: Domínio HTTPS exclusivo da Cloudflare ativo (Pareamento obrigatório)\n",
				"  ➜  Облачный туннель: выделенный HTTPS-домен Cloudflare активен (требуется сопряжение)\n",
				"  ➜  Túnel en la nube: dominio HTTPS exclusivo de Cloudflare activo (requiere vinculación)\n",
				"  ➜  Cloud-Tunnel: Dedizierte Cloudflare-HTTPS-Domain aktiv (Kopplung erforderlich)\n",
				"  ➜  Tunnel cloud : Domaine HTTPS dédié Cloudflare actif (Appairage requis)\n",
				"  ➜  Terowongan Cloud: Domain HTTPS khusus Cloudflare aktif (Perlu pemasangan)\n",
				"  ➜  อุโมงค์คลาวด์: โดเมน HTTPS เฉพาะของ Cloudflare พร้อมใช้งาน (ต้องจับคู่)\n",
				"  ➜  Tunnel cloud: Dominio HTTPS dedicato Cloudflare attivo (Associazione richiesta)\n",
				"  ➜  Tunel w chmurze: Dedykowana domena HTTPS Cloudflare aktywna (Wymagane parowanie)\n",
				"  ➜  النفق السحابي: نطاق Cloudflare HTTPS المخصص نشط (يتطلب الإقران)\n",
				"  ➜  Хмарний тунель: виділений HTTPS-домен Cloudflare активний (потрібне сполучення)\n",
				"  ➜  מנהרת ענן:    דומיין HTTPS ייעודי של Cloudflare פעיל (נדרש צימוד)\n",
				"  ➜  Terowong Awan: Domain HTTPS khusus Cloudflare aktif (Pemadanan diperlukan)\n",
			))
		}
	} else if cfCfg.Enabled && cfCfg.Token != "" {
		fmt.Print(i18n.T20(
			"  ➜  云端穿透:   自定义 Cloudflare Tunnel Token 已启用（建议同时配置 DDNS_HOST=<你的域名> 或 CF_TUNNEL_DOMAIN 以自动写入配对二维码）\n",
			"  ➜  雲端穿透:   自訂 Cloudflare Tunnel Token 已啟用（建議同時設定 DDNS_HOST=<你的網域> 或 CF_TUNNEL_DOMAIN 以自動寫入配對 QR Code）\n",
			"  ➜  Cloud Tunnel: Custom Cloudflare Tunnel token active (set DDNS_HOST or CF_TUNNEL_DOMAIN so pairing QR includes your public domain)\n",
			"  ➜  クラウドトンネル: カスタム Cloudflare Tunnel Token 稼働中（ペアリング QR に公開ドメインを含めるには DDNS_HOST または CF_TUNNEL_DOMAIN を設定してください）\n",
			"  ➜  Bulut Tüneli: Özel Cloudflare Tunnel Token etkin (eşleştirme QR koduna genel alan adınızı eklemek için DDNS_HOST veya CF_TUNNEL_DOMAIN ayarlayın)\n",
			"  ➜  Cloud Tunnel: Token Cloudflare Tunnel tùy chỉnh đang hoạt động (hãy đặt DDNS_HOST hoặc CF_TUNNEL_DOMAIN để mã QR ghép nối có tên miền công khai)\n",
			"  ➜  클라우드 터널: 사용자 지정 Cloudflare Tunnel 토큰 활성화 (페어링 QR에 공개 도메인을 포함하려면 DDNS_HOST 또는 CF_TUNNEL_DOMAIN을 설정하세요)\n",
			"  ➜  Túnel na nuvem: Token personalizado do Cloudflare Tunnel ativo (defina DDNS_HOST ou CF_TUNNEL_DOMAIN para incluir seu domínio público no QR de pareamento)\n",
			"  ➜  Облачный туннель: активен токен Cloudflare Tunnel (задайте DDNS_HOST или CF_TUNNEL_DOMAIN для включения домена в QR-код)\n",
			"  ➜  Túnel en la nube: token personalizado de Cloudflare Tunnel activo (define DDNS_HOST o CF_TUNNEL_DOMAIN para incluir tu dominio en el QR)\n",
			"  ➜  Cloud-Tunnel: Eigener Cloudflare-Tunnel-Token aktiv (DDNS_HOST oder CF_TUNNEL_DOMAIN setzen, um die Domain im QR-Code einzubetten)\n",
			"  ➜  Tunnel cloud : Jeton Cloudflare Tunnel personnalisé actif (définissez DDNS_HOST ou CF_TUNNEL_DOMAIN pour l'inclure dans le QR code)\n",
			"  ➜  Terowongan Cloud: Token Cloudflare Tunnel kustom aktif (atur DDNS_HOST atau CF_TUNNEL_DOMAIN agar QR menyertakan domain publik Anda)\n",
			"  ➜  อุโมงค์คลาวด์: โทเค็น Cloudflare Tunnel แบบกำหนดเองทำงานอยู่ (ตั้งค่า DDNS_HOST หรือ CF_TUNNEL_DOMAIN เพื่อรวมโดเมนไว้ในคิวอาร์โค้ด)\n",
			"  ➜  Tunnel cloud: Token Cloudflare Tunnel personalizzato attivo (imposta DDNS_HOST o CF_TUNNEL_DOMAIN per includere il dominio nel QR di associazione)\n",
			"  ➜  Tunel w chmurze: Własny Token Cloudflare Tunnel aktywny (ustaw DDNS_HOST lub CF_TUNNEL_DOMAIN, aby dodać domenę do kodu QR parowania)\n",
			"  ➜  النفق السحابي: Token نفق Cloudflare المخصص نشط (اضبط DDNS_HOST أو CF_TUNNEL_DOMAIN لتضمين نطاقك العام في رمز QR للإقران)\n",
			"  ➜  Хмарний тунель: власний токен Cloudflare Tunnel активний (задайте DDNS_HOST або CF_TUNNEL_DOMAIN, щоб додати публічний домен до QR-коду сполучення)\n",
			"  ➜  מנהרת ענן:    אסימון Cloudflare Tunnel מותאם אישית פעיל (הגדירו DDNS_HOST או CF_TUNNEL_DOMAIN כדי לכלול את הדומיין הציבורי בקוד ה-QR)\n",
			"  ➜  Terowong Awan: Token Cloudflare Tunnel tersuai aktif (tetapkan DDNS_HOST atau CF_TUNNEL_DOMAIN supaya kod QR pemadanan menyertakan domain awam anda)\n",
		))
	} else if cfCfg.Enabled {
		fmt.Print(i18n.T20(
			"  ➜  云端穿透:   云端专属隧道后台连接中... (强制配对)\n",
			"  ➜  雲端穿透:   雲端專屬通道背景連線中... (強制配對)\n",
			"  ➜  Cloud Tunnel: Cloud exclusive HTTPS tunnel connecting in background... (Pairing required)\n",
			"  ➜  クラウドトンネル: クラウド専用 HTTPS トンネルをバックグラウンド接続中... (ペアリング必須)\n",
			"  ➜  Bulut Tüneli: Özel HTTPS bulut tüneli arka planda bağlanıyor... (Eşleştirme zorunlu)\n",
			"  ➜  Cloud Tunnel: Đang kết nối đường hầm HTTPS riêng ở nền... (Cần ghép nối)\n",
			"  ➜  클라우드 터널: 클라우드 전용 HTTPS 터널을 백그라운드에서 연결 중... (페어링 필수)\n",
			"  ➜  Túnel na nuvem: Conectando túnel HTTPS exclusivo em segundo plano... (Pareamento obrigatório)\n",
			"  ➜  Облачный туннель: фоновое подключение HTTPS-туннеля... (требуется сопряжение)\n",
			"  ➜  Túnel en la nube: conectando túnel HTTPS exclusivo en segundo plano... (requiere vinculación)\n",
			"  ➜  Cloud-Tunnel: Exklusiver HTTPS-Tunnel verbindet im Hintergrund... (Kopplung erforderlich)\n",
			"  ➜  Tunnel cloud : Connexion du tunnel HTTPS dédié en arrière-plan... (Appairage requis)\n",
			"  ➜  Terowongan Cloud: Menghubungkan terowongan HTTPS khusus di latar belakang... (Perlu pemasangan)\n",
			"  ➜  อุโมงค์คลาวด์: กำลังเชื่อมต่ออุโมงค์ HTTPS เฉพาะอยู่เบื้องหลัง... (ต้องจับคู่)\n",
			"  ➜  Tunnel cloud: Connessione al tunnel HTTPS dedicato in background... (Associazione richiesta)\n",
			"  ➜  Tunel w chmurze: Łączenie z dedykowanym tunelem HTTPS w tle... (Wymagane parowanie)\n",
			"  ➜  النفق السحابي: جارٍ توصيل نفق HTTPS السحابي المخصص في الخلفية... (يتطلب الإقران)\n",
			"  ➜  Хмарний тунель: фонове підключення виділеного HTTPS-тунелю... (потрібне сполучення)\n",
			"  ➜  מנהרת ענן:    מתחבר למנהרת HTTPS ייעודית ברקע... (נדרש צימוד)\n",
			"  ➜  Terowong Awan: Menyambung terowong HTTPS khusus di latar belakang... (Pemadanan diperlukan)\n",
		))
	} else if *ddnsHost != "" {
		_, _, _, resolvedDDNSURL, ok := auth.ResolveCustomDomainEndpoint(*ddnsHost, *port, false, nativeTLSPort)
		if ok && resolvedDDNSURL != "" {
			fmt.Print(i18n.Sprintf20(
				"  ➜  自定义域名: %s (已写入配对二维码，强制配对)\n",
				"  ➜  自訂網域:   %s (已寫入配對 QR Code，強制配對)\n",
				"  ➜  Custom URL:   %s (Included in pairing QR, pairing required)\n",
				"  ➜  カスタムURL:  %s (ペアリング QR に反映済み・ペアリング必須)\n",
				"  ➜  Özel URL:     %s (Eşleştirme QR koduna eklendi, eşleştirme zorunlu)\n",
				"  ➜  URL tùy chỉnh: %s (Đã ghi vào mã QR ghép nối, cần ghép nối)\n",
				"  ➜  사용자 URL:   %s (페어링 QR에 포함됨, 페어링 필수)\n",
				"  ➜  URL personalizada: %s (Incluída no QR de pareamento, pareamento obrigatório)\n",
				"  ➜  Свой URL:     %s (добавлен в QR-код, требуется сопряжение)\n",
				"  ➜  URL propia:   %s (incluida en el QR, requiere vinculación)\n",
				"  ➜  Eigene URL:   %s (im Kopplungs-QR enthalten, Kopplung erforderlich)\n",
				"  ➜  URL perso :   %s (Incluse dans le QR code, appairage requis)\n",
				"  ➜  URL Kustom:   %s (Disertakan dalam QR pemasangan, perlu pemasangan)\n",
				"  ➜  URL กำหนดเอง: %s (รวมอยู่ในคิวอาร์โค้ดจับคู่แล้ว ต้องจับคู่)\n",
				"  ➜  URL pers.:    %s (Incluso nel QR di associazione, associazione richiesta)\n",
				"  ➜  Własny URL:   %s (Zawarty w kodzie QR parowania, wymagane parowanie)\n",
				"  ➜  رابط مخصص:    %s (مضمّن في رمز QR للإقران، يتطلب الإقران)\n",
				"  ➜  Власний URL:  %s (додано до QR-коду сполучення, потрібне сполучення)\n",
				"  ➜  כתובת מותאמת: %s (כלולה בקוד ה-QR לצימוד, נדרש צימוד)\n",
				"  ➜  URL Tersuai:  %s (Disertakan dalam kod QR pemadanan, pemadanan diperlukan)\n",
				resolvedDDNSURL,
			))
		} else {
			fmt.Print(i18n.T20(
				"  ➜  云端穿透:   DDNS 专属域名已配置 (强制配对)\n",
				"  ➜  雲端穿透:   DDNS 專屬網域已設定 (強制配對)\n",
				"  ➜  Cloud Tunnel: DDNS domain configured (Pairing required)\n",
				"  ➜  クラウドトンネル: DDNS ドメイン設定済み (ペアリング必須)\n",
				"  ➜  Bulut Tüneli: DDNS alan adı yapılandırıldı (Eşleştirme zorunlu)\n",
				"  ➜  Cloud Tunnel: Đã cấu hình tên miền DDNS (Cần ghép nối)\n",
				"  ➜  클라우드 터널: DDNS 도메인 설정됨 (페어링 필수)\n",
				"  ➜  Túnel na nuvem: Domínio DDNS configurado (Pareamento obrigatório)\n",
				"  ➜  Облачный туннель: домен DDNS настроен (требуется сопряжение)\n",
				"  ➜  Túnel en la nube: dominio DDNS configurado (requiere vinculación)\n",
				"  ➜  Cloud-Tunnel: DDNS-Domain konfiguriert (Kopplung erforderlich)\n",
				"  ➜  Tunnel cloud : Domaine DDNS configuré (Appairage requis)\n",
				"  ➜  Terowongan Cloud: Domain DDNS dikonfigurasi (Perlu pemasangan)\n",
				"  ➜  อุโมงค์คลาวด์: ตั้งค่าโดเมน DDNS แล้ว (ต้องจับคู่)\n",
				"  ➜  Tunnel cloud: Dominio DDNS configurato (Associazione richiesta)\n",
				"  ➜  Tunel w chmurze: Domena DDNS skonfigurowana (Wymagane parowanie)\n",
				"  ➜  النفق السحابي: تم إعداد نطاق DDNS (يتطلب الإقران)\n",
				"  ➜  Хмарний тунель: домен DDNS налаштовано (потрібне сполучення)\n",
				"  ➜  מנהרת ענן:    דומיין DDNS מוגדר (נדרש צימוד)\n",
				"  ➜  Terowong Awan: Domain DDNS dikonfigurasi (Pemadanan diperlukan)\n",
			))
		}
	}
	var secFlags []string
	if forceE2EE {
		secFlags = append(secFlags, "FORCE_E2EE")
	}
	if relayDisableWeb {
		secFlags = append(secFlags, "RELAY_DISABLE_WEB")
	}
	if strictReplay {
		secFlags = append(secFlags, "STRICT_REPLAY")
	}
	secSuffix := ""
	if len(secFlags) > 0 {
		secSuffix = " [" + strings.Join(secFlags, ", ") + "]"
	}
	if authPolicy.TrustLAN {
		fmt.Print(i18n.Sprintf20(
			"  ➜  安全策略:   局域网已信任免密放行 (可通过 mgy lan 切换策略)%s\n",
			"  ➜  安全原則:   區域網路已信任免密放行 (可透過 mgy lan 切換原則)%s\n",
			"  ➜  Security:     LAN trusted without pairing (Switch policy via mgy lan)%s\n",
			"  ➜  セキュリティ: LAN ペアリング不要で信頼中 (mgy lan で切替可能)%s\n",
			"  ➜  Güvenlik:     Yerel ağ eşleştirmesiz güvenilir (mgy lan ile değiştirin)%s\n",
			"  ➜  Bảo mật:      Tin cậy LAN không cần ghép nối (Đổi chính sách qua mgy lan)%s\n",
			"  ➜  보안 정책:    LAN 페어링 없이 신뢰됨 (mgy lan으로 변경 가능)%s\n",
			"  ➜  Segurança:    LAN confiável sem pareamento (Altere via mgy lan)%s\n",
			"  ➜  Безопасность: доверенная LAN без сопряжения (изменить: mgy lan)%s\n",
			"  ➜  Seguridad:    LAN de confianza sin vinculación (cambiar con mgy lan)%s\n",
			"  ➜  Sicherheit:   LAN vertrauenswürdig ohne Kopplung (ändern via mgy lan)%s\n",
			"  ➜  Sécurité :    LAN de confiance sans appairage (modifier via mgy lan)%s\n",
			"  ➜  Keamanan:     LAN tepercaya tanpa pemasangan (ubah lewat mgy lan)%s\n",
			"  ➜  ความปลอดภัย:  เชื่อถือ LAN โดยไม่ต้องจับคู่ (เปลี่ยนด้วย mgy lan)%s\n",
			"  ➜  Sicurezza:    LAN affidabile senza associazione (modifica con mgy lan)%s\n",
			"  ➜  Bezpieczeństwo: Zaufana LAN bez parowania (zmień przez mgy lan)%s\n",
			"  ➜  الأمان:       LAN موثوقة بدون إقران (بدّل السياسة عبر mgy lan)%s\n",
			"  ➜  Безпека:      довірена LAN без сполучення (змінити: mgy lan)%s\n",
			"  ➜  אבטחה:        LAN מהימנה ללא צימוד (החלפת מדיניות דרך mgy lan)%s\n",
			"  ➜  Keselamatan:  LAN dipercayai tanpa pemadanan (Tukar dasar melalui mgy lan)%s\n",
			secSuffix,
		))
	} else {
		fmt.Print(i18n.Sprintf20(
			"  ➜  安全策略:   局域网标准安全配对 (可通过 mgy lan 切换策略)%s\n",
			"  ➜  安全原則:   區域網路標準安全配對 (可透過 mgy lan 切換原則)%s\n",
			"  ➜  Security:     LAN standard pairing (Switch policy via mgy lan)%s\n",
			"  ➜  セキュリティ: LAN 標準ペアリング認証 (mgy lan で切替可能)%s\n",
			"  ➜  Güvenlik:     Yerel ağ standart eşleştirme (mgy lan ile değiştirin)%s\n",
			"  ➜  Bảo mật:      Ghép nối chuẩn LAN (Đổi chính sách qua mgy lan)%s\n",
			"  ➜  보안 정책:    LAN 표준 페어링 인증 (mgy lan으로 변경 가능)%s\n",
			"  ➜  Segurança:    Pareamento padrão na LAN (Altere via mgy lan)%s\n",
			"  ➜  Безопасность: стандартное сопряжение в LAN (изменить: mgy lan)%s\n",
			"  ➜  Seguridad:    Vinculación estándar en LAN (cambiar con mgy lan)%s\n",
			"  ➜  Sicherheit:   Standard-Kopplung im LAN (ändern via mgy lan)%s\n",
			"  ➜  Sécurité :    Appairage standard LAN (modifier via mgy lan)%s\n",
			"  ➜  Keamanan:     Pemasangan standar LAN (ubah lewat mgy lan)%s\n",
			"  ➜  ความปลอดภัย:  การจับคู่มาตรฐาน LAN (เปลี่ยนด้วย mgy lan)%s\n",
			"  ➜  Sicurezza:    Associazione standard LAN (modifica con mgy lan)%s\n",
			"  ➜  Bezpieczeństwo: Standardowe parowanie LAN (zmień przez mgy lan)%s\n",
			"  ➜  الأمان:       إقران LAN قياسي (بدّل السياسة عبر mgy lan)%s\n",
			"  ➜  Безпека:      стандартне сполучення в LAN (змінити: mgy lan)%s\n",
			"  ➜  אבטחה:        צימוד LAN סטנדרטי (החלפת מדיניות דרך mgy lan)%s\n",
			"  ➜  Keselamatan:  Pemadanan standard LAN (Tukar dasar melalui mgy lan)%s\n",
			secSuffix,
		))
	}
	fmt.Print(i18n.Sprintf20(
		"  ➜  目标实例:   %s\n",
		"  ➜  目標實例:   %s\n",
		"  ➜  Core Engine:  %s\n",
		"  ➜  接続先:       %s\n",
		"  ➜  Ana Motor:    %s\n",
		"  ➜  Core Engine:  %s\n",
		"  ➜  코어 엔진:    %s\n",
		"  ➜  Motor Core:   %s\n",
		"  ➜  Ядро:         %s\n",
		"  ➜  Motor core:   %s\n",
		"  ➜  Core Engine:  %s\n",
		"  ➜  Moteur :      %s\n",
		"  ➜  Core Engine:  %s\n",
		"  ➜  เอ็นจินหลัก:   %s\n",
		"  ➜  Motore core:  %s\n",
		"  ➜  Silnik Core:  %s\n",
		"  ➜  المحرك الأساسي: %s\n",
		"  ➜  Ядро:         %s\n",
		"  ➜  מנוע ליבה:    %s\n",
		"  ➜  Enjin Teras:  %s\n",
		upstreamDesc,
	))
	fmt.Print(i18n.Sprintf20(
		"  ➜  远程推送:   %s\n",
		"  ➜  遠端推播:   %s\n",
		"  ➜  Remote Push:  %s\n",
		"  ➜  リモート通知: %s\n",
		"  ➜  Bildirimler:  %s\n",
		"  ➜  Đẩy từ xa:    %s\n",
		"  ➜  원격 푸시:    %s\n",
		"  ➜  Push remoto:  %s\n",
		"  ➜  Push-канал:   %s\n",
		"  ➜  Push remoto:  %s\n",
		"  ➜  Remote-Push:  %s\n",
		"  ➜  Push distant : %s\n",
		"  ➜  Push Jarak Jauh: %s\n",
		"  ➜  พุชระยะไกล:   %s\n",
		"  ➜  Push remoto:  %s\n",
		"  ➜  Zdalny push:  %s\n",
		"  ➜  الإشعار عن بُعد: %s\n",
		"  ➜  Push-сповіщення: %s\n",
		"  ➜  התראות Push:  %s\n",
		"  ➜  Push Jauh:    %s\n",
		pushSummary,
	))
	fmt.Print(i18n.Sprintf20(
		"  ➜  已配设备:   %s\n",
		"  ➜  已配裝置:   %s\n",
		"  ➜  Paired:       %s\n",
		"  ➜  ペア済端末:   %s\n",
		"  ➜  Eşleştirilen: %s\n",
		"  ➜  Đã ghép nối:  %s\n",
		"  ➜  페어링 기기:  %s\n",
		"  ➜  Pareados:     %s\n",
		"  ➜  Устройства:   %s\n",
		"  ➜  Vinculados:   %s\n",
		"  ➜  Gekoppelt:    %s\n",
		"  ➜  Appairés :    %s\n",
		"  ➜  Terpasang:    %s\n",
		"  ➜  จับคู่แล้ว:    %s\n",
		"  ➜  Associati:    %s\n",
		"  ➜  Sparowane:    %s\n",
		"  ➜  الأجهزة المقترنة: %s\n",
		"  ➜  Сполучено:    %s\n",
		"  ➜  מצומדים:      %s\n",
		"  ➜  Dipadankan:   %s\n",
		deviceDesc,
	))
	if hubMgr != nil && !hubMgr.IsLocalDualMode() {
		hubModeLabel := i18n.T20("本机 + 局域网多机聚合", "本機 + 區域網路多機聚合", "Local + LAN Multi-Node", "ローカル + LAN マルチノード集約", "Yerel + Yerel Ağ Çoklu Düğüm", "Cục bộ + Đa máy chủ LAN", "로컬 + LAN 멀티노드", "Local + Multinó na LAN", "Локально + мультиузловой LAN", "Local + multinodo en LAN", "Lokal + LAN-Multinode", "Local + multi-nœuds LAN", "Lokal + Multinode LAN", "ในเครื่อง + หลายโหนดใน LAN", "Locale + multi-nodo LAN", "Lokalnie + wielowęzłowa LAN", "محلي + LAN متعدد العقد", "Локально + багатовузлова LAN", "מקומי + LAN רב-צמתים", "Tempatan + Berbilang Nod LAN")
		if hubMgr.Headless() {
			hubModeLabel = i18n.T20("无头聚合 (Headless)", "無頭聚合 (Headless)", "Headless Aggregator", "ヘッドレス集約 (Headless)", "Headless Toplayıcı", "Tổng hợp Headless", "헤드리스 집계 (Headless)", "Agregador Headless", "Агрегатор без GUI (Headless)", "Agregador headless", "Headless-Aggregator", "Agrégateur sans interface (Headless)", "Agregator Headless", "ตัวรวมแบบไร้หน้าจอ (Headless)", "Aggregatore headless", "Agregator headless", "مجمّع بدون واجهة (Headless)", "Агрегатор без GUI (Headless)", "מאחד ללא ממשק (Headless)", "Pengagregat Headless")
		}
		fmt.Print(i18n.Sprintf20(
			"  ➜  Hub 模式:   %s (已存节点: %d | 加入码: %s)\n",
			"  ➜  Hub 模式:   %s (已存節點: %d | 加入碼: %s)\n",
			"  ➜  Hub Mode:     %s (Nodes: %d | Join Code: %s)\n",
			"  ➜  Hub モード:   %s (登録ノード: %d | 参加コード: %s)\n",
			"  ➜  Hub Modu:     %s (Düğümler: %d | Katılım Kodu: %s)\n",
			"  ➜  Chế độ Hub:   %s (Node: %d | Mã tham gia: %s)\n",
			"  ➜  Hub 모드:     %s (노드: %d | 참여 코드: %s)\n",
			"  ➜  Modo Hub:     %s (Nós: %d | Código: %s)\n",
			"  ➜  Режим Hub:    %s (Узлы: %d | Код входа: %s)\n",
			"  ➜  Modo Hub:     %s (Nodos: %d | Código: %s)\n",
			"  ➜  Hub-Modus:    %s (Knoten: %d | Beitrittscode: %s)\n",
			"  ➜  Mode Hub :    %s (Nœuds : %d | Code : %s)\n",
			"  ➜  Mode Hub:     %s (Node: %d | Kode Gabung: %s)\n",
			"  ➜  โหมด Hub:     %s (โหนด: %d | รหัสเข้าร่วม: %s)\n",
			"  ➜  Modalità Hub: %s (Nodi: %d | Codice: %s)\n",
			"  ➜  Tryb Hub:     %s (Węzły: %d | Kod dołączenia: %s)\n",
			"  ➜  وضع Hub:      %s (العقد: %d | رمز الانضمام: %s)\n",
			"  ➜  Режим Hub:    %s (Вузли: %d | Код приєднання: %s)\n",
			"  ➜  מצב Hub:      %s (צמתים: %d | קוד הצטרפות: %s)\n",
			"  ➜  Mod Hub:      %s (Nod: %d | Kod Penyertaan: %s)\n",
			hubModeLabel, len(hubMgr.Store().ListNodes()), hubMgr.JoinCode(),
		))
		joinTarget := lanURL
		if joinTarget == "-" {
			joinTarget = fmt.Sprintf("http://127.0.0.1:%d", *port)
		}
		fmt.Print(i18n.Sprintf20(
			"  ➜  节点接入:   mgy node -hub %s -code %s\n",
			"  ➜  節點接入:   mgy node -hub %s -code %s\n",
			"  ➜  Join Node:    mgy node -hub %s -code %s\n",
			"  ➜  ノード参加:   mgy node -hub %s -code %s\n",
			"  ➜  Düğüm Katıl:  mgy node -hub %s -code %s\n",
			"  ➜  Thêm Node:    mgy node -hub %s -code %s\n",
			"  ➜  노드 연결:    mgy node -hub %s -code %s\n",
			"  ➜  Conectar nó:  mgy node -hub %s -code %s\n",
			"  ➜  Добавить узел: mgy node -hub %s -code %s\n",
			"  ➜  Unir nodo:    mgy node -hub %s -code %s\n",
			"  ➜  Knoten verbinden: mgy node -hub %s -code %s\n",
			"  ➜  Joindre nœud : mgy node -hub %s -code %s\n",
			"  ➜  Gabung Node:  mgy node -hub %s -code %s\n",
			"  ➜  เข้าร่วมโหนด:  mgy node -hub %s -code %s\n",
			"  ➜  Unisci nodo:  mgy node -hub %s -code %s\n",
			"  ➜  Dołącz węzeł: mgy node -hub %s -code %s\n",
			"  ➜  انضمام عقدة:  mgy node -hub %s -code %s\n",
			"  ➜  Додати вузол: mgy node -hub %s -code %s\n",
			"  ➜  צירוף צומת:   mgy node -hub %s -code %s\n",
			"  ➜  Sertai Nod:   mgy node -hub %s -code %s\n",
			joinTarget, hubMgr.JoinCode(),
		))
		if len(startupDiscovered) > 0 {
			if i18n.IsPl() {
				fmt.Printf("  ➜  Skan LAN:     Znaleziono %d %s:\n", len(startupDiscovered), i18n.PluralPl(len(startupDiscovered), "host mgy oczekujący na kod parowania", "hosty mgy oczekujące na kod parowania", "hostów mgy oczekujących na kod parowania"))
			} else if i18n.IsAr() {
				fmt.Printf("  ➜  مسح LAN:      تم العثور على %s:\n", i18n.PluralAr(len(startupDiscovered), "0 مضيفي mgy بانتظار رمز الإقران", "مضيف mgy واحد بانتظار رمز الإقران", "مضيفَي mgy بانتظار رمز الإقران", fmt.Sprintf("%d مضيفي mgy بانتظار رمز الإقران", len(startupDiscovered)), fmt.Sprintf("%d مضيف mgy بانتظار رمز الإقران", len(startupDiscovered)), fmt.Sprintf("%d مضيف mgy بانتظار رمز الإقران", len(startupDiscovered))))
			} else if i18n.IsUk() {
				fmt.Printf("  ➜  Скан LAN:     Знайдено %d %s:\n", len(startupDiscovered), i18n.PluralUk(len(startupDiscovered), "хост mgy, що очікує код сполучення", "хости mgy, що очікують код сполучення", "хостів mgy, що очікують код сполучення"))
			} else if i18n.IsHe() {
				fmt.Printf("  ➜  סריקת LAN:    %s:\n", i18n.PluralHe(len(startupDiscovered), "נמצא מארח mgy אחד הממתין לקוד צימוד", "נמצאו 2 מארחי mgy הממתינים לקוד צימוד", fmt.Sprintf("נמצאו %d מארחי mgy הממתינים לקוד צימוד", len(startupDiscovered))))
			} else {
				fmt.Print(i18n.Sprintf20(
					"  ➜  局域网发现: 扫到 %d 台待配对 mgy 设备（需 6 位确认码）:\n",
					"  ➜  區域網路探索: 找到 %d 台待配對 mgy 裝置（需 6 位確認碼）:\n",
					"  ➜  LAN Scan:     Found %d mgy host(s) awaiting pairing code:\n",
					"  ➜  LAN 検出:     ペアリング待ちの mgy ホスト %d 台を検出:\n",
					"  ➜  Yerel Ağ Tarama: Eşleştirme kodu bekleyen %d mgy ana bilgisayarı bulundu:\n",
					"  ➜  Quét LAN:     Tìm thấy %d máy chủ mgy đang chờ mã ghép nối:\n",
					"  ➜  LAN 탐색:     페어링 코드를 기다리는 mgy 호스트 %d대 발견:\n",
					"  ➜  Busca LAN:    Encontrado(s) %d host(s) mgy aguardando código de pareamento:\n",
					"  ➜  Поиск в LAN:  Найдено хостов mgy, ожидающих код сопряжения: %d:\n",
					"  ➜  Escaneo LAN:  Se encontraron %d host(s) mgy esperando código de vinculación:\n",
					"  ➜  LAN-Scan:     %d mgy-Host(s) warten auf Kopplungscode:\n",
					"  ➜  Scan LAN :    %d hôte(s) mgy en attente de code d'appairage :\n",
					"  ➜  Pindai LAN:   Ditemukan %d host mgy menunggu kode pemasangan:\n",
					"  ➜  สแกน LAN:     พบเครื่อง mgy ที่รอการจับคู่ %d เครื่อง:\n",
					"  ➜  Scansione LAN: %d host mgy in attesa del codice di associazione:\n",
					"  ➜  Skan LAN:     Znaleziono %d hostów mgy oczekujących na kod parowania:\n",
					"  ➜  مسح LAN:      تم العثور على %d مضيفي mgy بانتظار رمز الإقران:\n",
					"  ➜  Скан LAN:     Знайдено хостів mgy, що очікують код сполучення: %d:\n",
					"  ➜  סריקת LAN:    נמצאו %d מארחי mgy הממתינים לקוד צימוד:\n",
					"  ➜  Imbasan LAN:  Ditemui %d hos mgy menunggu kod pemadanan:\n",
					len(startupDiscovered),
				))
			}
			for _, d := range startupDiscovered {
				fmt.Printf("       • %s (%s)  [mgy hub pair %s]\n", d.Name, d.BaseURL, d.Name)
			}
		} else if !disableDiscovery {
			fmt.Print(i18n.T20(
				"  ➜  局域网发现: 暂未发现新的局域网 mgy（其他电脑运行 mgy 后可执行 mgy hub scan 或 mgy hub pair <名称/IP>）\n",
				"  ➜  區域網路探索: 暫未發現新的區域網路 mgy（其他電腦執行 mgy 後可執行 mgy hub scan 或 mgy hub pair <名稱/IP>）\n",
				"  ➜  LAN Scan:     No new LAN mgy hosts yet (run `mgy hub scan` or `mgy hub pair <name|IP>` anytime)\n",
				"  ➜  LAN 検出:     新しい LAN mgy ホストは未検出（いつでも `mgy hub scan` / `mgy hub pair <名前|IP>` を実行可能）\n",
				"  ➜  Yerel Ağ Tarama: Henüz yeni LAN mgy ana bilgisayarı bulunamadı (istediğiniz zaman `mgy hub scan` veya `mgy hub pair <ad|IP>` çalıştırın)\n",
				"  ➜  Quét LAN:     Chưa tìm thấy máy chủ mgy mới nào trên LAN (chạy `mgy hub scan` hoặc `mgy hub pair <tên|IP>` bất kỳ lúc nào)\n",
				"  ➜  LAN 탐색:     새 LAN mgy 호스트가 아직 없어요 (언제든 `mgy hub scan` 또는 `mgy hub pair <이름|IP>` 실행 가능)\n",
				"  ➜  Busca LAN:    Nenhum novo host mgy na LAN ainda (execute `mgy hub scan` ou `mgy hub pair <nome|IP>` quando quiser)\n",
				"  ➜  Поиск в LAN:  Новые хосты mgy в LAN пока не найдены (`mgy hub scan` или `mgy hub pair <имя|IP>`)\n",
				"  ➜  Escaneo LAN:  Aún no hay nuevos hosts mgy en LAN (ejecuta `mgy hub scan` o `mgy hub pair <nombre|IP>`)\n",
				"  ➜  LAN-Scan:     Noch keine neuen mgy-Hosts im LAN (`mgy hub scan` oder `mgy hub pair <Name|IP>`)\n",
				"  ➜  Scan LAN :    Aucun nouvel hôte mgy détecté (`mgy hub scan` ou `mgy hub pair <nom|IP>` à tout moment)\n",
				"  ➜  Pindai LAN:   Belum ada host mgy LAN baru (jalankan `mgy hub scan` atau `mgy hub pair <nama|IP>` kapan saja)\n",
				"  ➜  สแกน LAN:     ยังไม่พบเครื่อง mgy ใหม่ใน LAN (รัน `mgy hub scan` หรือ `mgy hub pair <ชื่อ|IP>` ได้ตลอดเวลา)\n",
				"  ➜  Scansione LAN: Nessun nuovo host mgy nella LAN (esegui `mgy hub scan` o `mgy hub pair <nome|IP>` in qualsiasi momento)\n",
				"  ➜  Skan LAN:     Brak nowych hostów mgy w sieci LAN (uruchom `mgy hub scan` lub `mgy hub pair <nazwa|IP>` w dowolnej chwili)\n",
				"  ➜  مسح LAN:      لا توجد مضيفات mgy جديدة على LAN بعد (نفّذ `mgy hub scan` أو `mgy hub pair <name|IP>` في أي وقت)\n",
				"  ➜  Скан LAN:     Нових хостів mgy у LAN поки не знайдено (виконайте `mgy hub scan` або `mgy hub pair <назва|IP>` у будь-який час)\n",
				"  ➜  סריקת LAN:    טרם נמצאו מארחי mgy חדשים ב-LAN (הריצו `mgy hub scan` או `mgy hub pair <שם|IP>` בכל עת)\n",
				"  ➜  Imbasan LAN:  Belum ada hos mgy LAN baharu (jalankan `mgy hub scan` atau `mgy hub pair <nama|IP>` pada bila-bila masa)\n",
			))
		}
	} else if hubCfg.Mode == modeNode && nodeAgent != nil {
		hubTarget := nodeAgent.HubURL()
		if hubTarget == "" {
			hubTarget = i18n.T20("局域网自动发现中...", "區域網路自動探索中...", "LAN Auto-Discovering...", "LAN 自動検出中...", "Yerel ağda otomatik keşfediliyor...", "Đang tự động tìm trên LAN...", "LAN 자동 탐색 중...", "Descobrindo automaticamente na LAN...", "Автопоиск в LAN...", "Autodescubrimiento en LAN...", "Automatische LAN-Erkennung...", "Découverte LAN automatique...", "Menemukan otomatis di LAN...", "กำลังค้นหาอัตโนมัติใน LAN...", "Rilevamento automatico sulla LAN...", "Automatyczne wykrywanie w sieci LAN...", "جارٍ الاكتشاف التلقائي عبر LAN...", "Автовиявлення в LAN...", "גילוי אוטומטי ב-LAN...", "Menemui secara automatik di LAN...")
		}
		fmt.Print(i18n.Sprintf20(
			"  ➜  节点模式:   %s (%s) -> Hub: %s\n",
			"  ➜  節點模式:   %s (%s) -> Hub: %s\n",
			"  ➜  Node Mode:    %s (%s) -> Hub: %s\n",
			"  ➜  ノードモード: %s (%s) -> Hub: %s\n",
			"  ➜  Düğüm Modu:   %s (%s) -> Hub: %s\n",
			"  ➜  Chế độ Node:  %s (%s) -> Hub: %s\n",
			"  ➜  노드 모드:    %s (%s) -> Hub: %s\n",
			"  ➜  Modo Nó:      %s (%s) -> Hub: %s\n",
			"  ➜  Режим узла:   %s (%s) -> Hub: %s\n",
			"  ➜  Modo nodo:    %s (%s) -> Hub: %s\n",
			"  ➜  Knotenmodus:  %s (%s) -> Hub: %s\n",
			"  ➜  Mode Nœud :   %s (%s) -> Hub : %s\n",
			"  ➜  Mode Node:    %s (%s) -> Hub: %s\n",
			"  ➜  โหมดโหนด:     %s (%s) -> Hub: %s\n",
			"  ➜  Modalità nodo: %s (%s) -> Hub: %s\n",
			"  ➜  Tryb węzła:   %s (%s) -> Hub: %s\n",
			"  ➜  وضع العقدة:   %s (%s) -> Hub: %s\n",
			"  ➜  Режим вузла:  %s (%s) -> Hub: %s\n",
			"  ➜  מצב צומת:     %s (%s) -> Hub: %s\n",
			"  ➜  Mod Nod:      %s (%s) -> Hub: %s\n",
			nodeAgent.NodeName(), nodeAgent.NodeID(), hubTarget,
		))
	} else if nodeAgent != nil && len(nodeAgent.ListHubLinks()) > 0 {
		links := nodeAgent.ListHubLinks()
		names := make([]string, 0, len(links))
		for _, lk := range links {
			names = append(names, lk.HubName)
		}
		fmt.Print(i18n.Sprintf20(
			"  ➜  已连 Hub:   %d 个 (%s | 可用 mgy hub links 管理)\n",
			"  ➜  已連 Hub:   %d 個 (%s | 可用 mgy hub links 管理)\n",
			"  ➜  Linked Hubs:  %d (%s | manage via mgy hub links)\n",
			"  ➜  接続済 Hub:   %d 件 (%s | mgy hub links で管理)\n",
			"  ➜  Bağlı Hub:    %d (%s | mgy hub links ile yönetin)\n",
			"  ➜  Hub đã nối:   %d (%s | quản lý qua mgy hub links)\n",
			"  ➜  연결된 Hub:   %d개 (%s | mgy hub links로 관리)\n",
			"  ➜  Hubs ligados: %d (%s | gerencie com mgy hub links)\n",
			"  ➜  Подкл. Hub:   %d (%s | управление: mgy hub links)\n",
			"  ➜  Hubs unidos:  %d (%s | gestionar con mgy hub links)\n",
			"  ➜  Verbundene Hubs: %d (%s | verwalten via mgy hub links)\n",
			"  ➜  Hubs liés :   %d (%s | gérer via mgy hub links)\n",
			"  ➜  Hub Terhubung: %d (%s | kelola lewat mgy hub links)\n",
			"  ➜  Hub ที่เชื่อม: %d (%s | จัดการด้วย mgy hub links)\n",
			"  ➜  Hub collegati: %d (%s | gestisci con mgy hub links)\n",
			"  ➜  Połączone Huby: %d (%s | zarządzaj przez mgy hub links)\n",
			"  ➜  مراكز Hub المرتبطة: %d (%s | أدرها عبر mgy hub links)\n",
			"  ➜  Підключені Hub: %d (%s | керування: mgy hub links)\n",
			"  ➜  מרכזי Hub מקושרים: %d (%s | ניהול דרך mgy hub links)\n",
			"  ➜  Hub Dipautkan: %d (%s | urus melalui mgy hub links)\n",
			len(links), strings.Join(names, ", "),
		))
	}
	fmt.Println("  --------------------------------------------------")
	if cliConflictNotice != "" {
		fmt.Print(cliConflictNotice)
	}

	shouldPrintQR := false
	if qrExplicitlySet {
		shouldPrintQR = *printQR
	} else if hubCfg.Mode == modeNode {
		// LAN nodes rely on the unified Hub for mobile QR pairing.
		shouldPrintQR = false
	} else {
		// 未显式指定 -qr 时：未配对设备自动打印二维码；已有配对设备则保持界面清爽
		shouldPrintQR = deviceCount == 0
	}

	initialQRHost := qrHost
	printedInitialQR := false
	if shouldPrintQR {
		if initialSession, err := pairingMgr.GenerateSession(5 * time.Minute); err == nil {
			if qrSSL && (*port != 58900 || qrDDNSParam != "") {
				uri := auth.GenerateMultiHostPairingURI(auth.MultiHostPairingParams{
					PrimaryHost: qrHost,
					Port:        qrPort,
					Code:        initialSession.Code,
					SSL:         qrSSL,
					LANHost:     qrLANHost,
					LANPort:     *port,
					DDNSHost:    qrDDNSParam,
				})
				auth.PrintRawPairingQRCode(initialSession.Code, uri)
			} else {
				auth.PrintPairingQRCode(qrHost, qrPort, initialSession.Code, qrSSL, extraHosts...)
			}
			printedInitialQR = true
		} else {
			slog.Warn(i18n.T20(
				"⚠️  无法生成初始配对二维码",
				"⚠️  無法產生初始配對 QR Code",
				"⚠️  Failed to generate initial pairing QR code",
				"⚠️  初期ペアリング QR コードの生成に失敗しました",
				"⚠️  Başlangıç eşleştirme QR kodu oluşturulamadı",
				"⚠️  Không thể tạo mã QR ghép nối ban đầu",
				"⚠️  초기 페어링 QR 코드를 생성하지 못했습니다",
				"⚠️  Falha ao gerar o QR code inicial de pareamento",
				"⚠️  Не удалось создать начальный QR-код сопряжения",
				"⚠️  No se pudo generar el código QR inicial de vinculación",
				"⚠️  Initialer Kopplungs-QR-Code konnte nicht erstellt werden",
				"⚠️  Échec de la génération du QR code d'appairage initial",
				"⚠️  Gagal membuat kode QR pemasangan awal",
				"⚠️  สร้างคิวอาร์โค้ดจับคู่เริ่มต้นไม่สำเร็จ",
				"⚠️  Impossibile generare il codice QR di associazione iniziale",
				"⚠️  Nie udało się wygenerować początkowego kodu QR parowania",
				"⚠️  فشل إنشاء رمز QR الأولي للإقران",
				"⚠️  Не вдалося згенерувати початковий QR-код сполучення",
				"⚠️  יצירת קוד ה-QR הראשוני לצימוד נכשלה",
				"⚠️  Gagal menjana kod QR pemadanan awal",
			), "err", err)
		}
	} else if deviceCount > 0 {
		fmt.Println(i18n.T20(
			"  💡 提示: 执行 `mgy pair` 可随时申请新设备配对二维码。",
			"  💡 提示: 執行 `mgy pair` 可隨時申請新裝置配對 QR Code。",
			"  💡 Tip: Run `mgy pair` anytime to request a new device pairing QR code.",
			"  💡 ヒント: いつでも `mgy pair` で新しいデバイスのペアリング QR コードを発行できます。",
			"  💡 İpucu: Yeni bir cihaz eşleştirme QR kodu oluşturmak için istediğiniz zaman `mgy pair` çalıştırabilirsiniz.",
			"  💡 Mẹo: Chạy `mgy pair` bất cứ lúc nào để tạo mã QR ghép nối thiết bị mới.",
			"  💡 팁: 언제든지 `mgy pair`를 실행해 새 기기 페어링 QR 코드를 발급할 수 있습니다.",
			"  💡 Dica: Execute `mgy pair` a qualquer momento para gerar um novo QR code de pareamento.",
			"  💡 Совет: выполните `mgy pair` в любой момент, чтобы получить QR-код сопряжения для нового устройства.",
			"  💡 Consejo: ejecuta `mgy pair` en cualquier momento para generar un nuevo código QR de vinculación.",
			"  💡 Tipp: Führe jederzeit `mgy pair` aus, um einen neuen Kopplungs-QR-Code zu erzeugen.",
			"  💡 Astuce : exécutez `mgy pair` à tout moment pour générer un nouveau QR code d'appairage.",
			"  💡 Tip: Jalankan `mgy pair` kapan saja untuk meminta kode QR pemasangan perangkat baru.",
			"  💡 เคล็ดลับ: รัน `mgy pair` ได้ทุกเมื่อเพื่อขอคิวอาร์โค้ดจับคู่อุปกรณ์ใหม่",
			"  💡 Suggerimento: esegui `mgy pair` in qualsiasi momento per generare un nuovo codice QR di associazione.",
			"  💡 Wskazówka: uruchom `mgy pair` w dowolnej chwili, aby wygenerować nowy kod QR parowania.",
			"  💡 تلميح: نفّذ `mgy pair` في أي وقت لطلب رمز QR جديد لإقران جهاز.",
			"  💡 Підказка: виконайте `mgy pair` у будь-який час, щоб отримати QR-код сполучення для нового пристрою.",
			"  💡 טיפ: הריצו `mgy pair` בכל עת כדי להנפיק קוד QR חדש לצימוד מכשיר.",
			"  💡 Petua: Jalankan `mgy pair` pada bila-bila masa untuk mendapatkan kod QR pemadanan peranti baharu.",
		))
		fmt.Println()
	}
	return gatewayStartupBannerResult{
		bannerShownPortalURL: bannerShownPortalURL,
		initialQRHost:        initialQRHost,
		printedInitialQR:     printedInitialQR,
		shouldPrintQR:        shouldPrintQR,
	}
}

func formatPIDList(pids []int) string {
	if len(pids) == 0 {
		return ""
	}
	parts := make([]string, 0, len(pids))
	for _, pid := range pids {
		if pid > 0 {
			parts = append(parts, strconv.Itoa(pid))
		}
	}
	return strings.Join(parts, ", ")
}

func mergeExternalConflictPIDs(cur *inspector.InstanceInfo, cliStatus *inspector.CLISupervisorStatus, extra []int) []int {
	seen := make(map[int]struct{})
	excludePID := 0
	if cur != nil && cur.IsHealthy && cur.PID > 0 {
		excludePID = cur.PID
	}
	managedPID := 0
	if cliStatus != nil && cliStatus.PID > 0 {
		managedPID = cliStatus.PID
	}
	addAll := func(in []int) {
		for _, pid := range in {
			if pid <= 0 || pid == excludePID || pid == managedPID {
				continue
			}
			seen[pid] = struct{}{}
		}
	}
	if cliStatus != nil {
		addAll(cliStatus.ExternalConflictPIDs)
	}
	addAll(extra)
	if len(seen) == 0 {
		return nil
	}
	out := make([]int, 0, len(seen))
	for pid := range seen {
		out = append(out, pid)
	}
	sort.Ints(out)
	return out
}

func formatUpstreamBannerDesc(headless bool, cur *inspector.InstanceInfo, reason string, cliStatus *inspector.CLISupervisorStatus) string {
	if headless {
		return i18n.T20(
			"无头 Hub 模式 (仅聚合局域网节点)",
			"無頭 Hub 模式 (僅聚合區域網路節點)",
			"Headless Hub mode (LAN nodes only)",
			"ヘッドレス Hub モード (LAN ノードのみ集約)",
			"Headless Hub modu (yalnızca yerel ağ düğümleri)",
			"Chế độ Hub không giao diện (chỉ tổng hợp node LAN)",
			"헤드리스 Hub 모드 (LAN 노드만 집계)",
			"Modo Hub headless (apenas nós LAN)",
			"Режим Headless Hub (только локальные узлы)",
			"Modo Hub headless (solo nodos LAN)",
			"Headless-Hub-Modus (nur LAN-Nodes)",
			"Mode Hub sans interface (nœuds LAN uniquement)",
			"Mode Hub headless (khusus node LAN)",
			"โหมด Hub ไร้หน้าจอ (รวมเฉพาะโหนดใน LAN)",
			"Modalità Hub headless (solo nodi LAN)",
			"Tryb Hub headless (tylko węzły LAN)",
			"وضع Hub بدون واجهة (عقد LAN فقط)",
			"Режим Headless Hub (лише вузли LAN)",
			"מצב Hub ללא ממשק (צמתי LAN בלבד)",
			"Mod Hub headless (nod LAN sahaja)",
		)
	}
	if cur != nil && cur.IsHealthy {
		if cliStatus != nil && cliStatus.PID > 0 && cur.PID == cliStatus.PID {
			if conflictPIDs := mergeExternalConflictPIDs(cur, cliStatus, nil); len(conflictPIDs) > 0 {
				return i18n.Sprintf20(
					"已连接 (PID %d, 端口 %d, 托管 CLI | ⚠️ 外部存在无 Token agy PID %s，双进程可能分脑)",
					"已連線 (PID %d, 連接埠 %d, 託管 CLI | ⚠️ 外部存在無 Token agy PID %s，雙行程可能分腦)",
					"Connected (PID %d, Port %d, Managed CLI | ⚠️ external agy PID %s missing --csrf_token; split-brain risk)",
					"接続済み (PID %d, ポート %d, 管理 CLI | ⚠️ 外部に Token なし agy PID %s が存在・二重起動の競合リスク)",
					"Bağlandı (PID %d, Port %d, Yönetilen CLI | ⚠️ harici --csrf_token'siz agy PID %s var; çift süreç riski)",
					"Đã kết nối (PID %d, Cổng %d, CLI được quản lý | ⚠️ có agy ngoài PID %s thiếu --csrf_token; nguy cơ tách trạng thái)",
					"연결됨 (PID %d, 포트 %d, 관리 CLI | ⚠️ 외부 --csrf_token 없는 agy PID %s 감지; 이중 프로세스 충돌 위험)",
					"Conectado (PID %d, Porta %d, CLI gerenciado | ⚠️ agy externo PID %s sem --csrf_token; risco de dessincronização)",
					"Подключено (PID %d, порт %d, управляемый CLI | ⚠️ внешний agy PID %s без --csrf_token; риск рассинхронизации)",
					"Conectado (PID %d, puerto %d, CLI gestionado | ⚠️ agy externo PID %s sin --csrf_token; riesgo de desincronización)",
					"Verbunden (PID %d, Port %d, verwaltete CLI | ⚠️ externes agy PID %s ohne --csrf_token; Split-Brain-Risiko)",
					"Connecté (PID %d, port %d, CLI géré | ⚠️ agy externe PID %s sans --csrf_token ; risque de désynchronisation)",
					"Terhubung (PID %d, Port %d, CLI Terkelola | ⚠️ agy eksternal PID %s tanpa --csrf_token; risiko split-brain)",
					"เชื่อมต่อแล้ว (PID %d, พอร์ต %d, CLI ที่ดูแลอยู่ | ⚠️ พบ agy ภายนอก PID %s ไม่มี --csrf_token เสี่ยงสถานะขัดแย้ง)",
					"Connesso (PID %d, porta %d, CLI gestita | ⚠️ agy esterno PID %s senza --csrf_token; rischio di desincronizzazione)",
					"Połączono (PID %d, port %d, zarządzane CLI | ⚠️ zewnętrzny agy PID %s bez --csrf_token; ryzyko rozbieżności stanu)",
					"متصل (PID %d، المنفذ %d، CLI مُدار | ⚠️ عملية agy خارجية PID %s تفتقر إلى --csrf_token؛ خطر تضارب الحالة)",
					"Підключено (PID %d, порт %d, керований CLI | ⚠️ зовнішній agy PID %s без --csrf_token; ризик розсинхронізації)",
					"מחובר (PID %d, פורט %d, CLI מנוהל | ⚠️ תהליך agy חיצוני PID %s חסר --csrf_token; סיכון לפיצול מצב)",
					"Disambungkan (PID %d, Port %d, CLI Terurus | ⚠️ agy luaran PID %s tiada --csrf_token; risiko konflik keadaan)",
					cur.PID, cur.Port, formatPIDList(conflictPIDs),
				)
			}
			return i18n.Sprintf20(
				"已连接 (PID %d, 端口 %d, 托管 CLI)",
				"已連線 (PID %d, 連接埠 %d, 託管 CLI)",
				"Connected (PID %d, Port %d, Managed CLI)",
				"接続済み (PID %d, ポート %d, 管理 CLI)",
				"Bağlandı (PID %d, Port %d, Yönetilen CLI)",
				"Đã kết nối (PID %d, Cổng %d, CLI được quản lý)",
				"연결됨 (PID %d, 포트 %d, 관리 CLI)",
				"Conectado (PID %d, Porta %d, CLI gerenciado)",
				"Подключено (PID %d, порт %d, управляемый CLI)",
				"Conectado (PID %d, puerto %d, CLI gestionado)",
				"Verbunden (PID %d, Port %d, verwaltete CLI)",
				"Connecté (PID %d, port %d, CLI géré)",
				"Terhubung (PID %d, Port %d, CLI Terkelola)",
				"เชื่อมต่อแล้ว (PID %d, พอร์ต %d, CLI ที่ดูแลอยู่)",
				"Connesso (PID %d, porta %d, CLI gestita)",
				"Połączono (PID %d, port %d, zarządzane CLI)",
				"متصل (PID %d، المنفذ %d، CLI مُدار)",
				"Підключено (PID %d, порт %d, керований CLI)",
				"מחובר (PID %d, פורט %d, CLI מנוהל)",
				"Disambungkan (PID %d, Port %d, CLI Terurus)",
				cur.PID, cur.Port,
			)
		}
		return i18n.Sprintf20(
			"已连接 (PID %d, 端口 %d)",
			"已連線 (PID %d, 連接埠 %d)",
			"Connected (PID %d, Port %d)",
			"接続済み (PID %d, ポート %d)",
			"Bağlandı (PID %d, Port %d)",
			"Đã kết nối (PID %d, Cổng %d)",
			"연결됨 (PID %d, 포트 %d)",
			"Conectado (PID %d, Porta %d)",
			"Подключено (PID %d, порт %d)",
			"Conectado (PID %d, puerto %d)",
			"Verbunden (PID %d, Port %d)",
			"Connecté (PID %d, port %d)",
			"Terhubung (PID %d, Port %d)",
			"เชื่อมต่อแล้ว (PID %d, พอร์ต %d)",
			"Connesso (PID %d, porta %d)",
			"Połączono (PID %d, port %d)",
			"متصل (PID %d، المنفذ %d)",
			"Підключено (PID %d, порт %d)",
			"מחובר (PID %d, פורט %d)",
			"Disambungkan (PID %d, Port %d)",
			cur.PID, cur.Port,
		)
	}
	if cliStatus != nil {
		switch cliStatus.State {
		case inspector.CLISupervisorBinaryMissing:
			return i18n.T20(
				"未找到 agy CLI（请先安装 agy 或在 .env 中设置 MGY_CLI_BINARY）",
				"未找到 agy CLI（請先安裝 agy 或在 .env 中設定 MGY_CLI_BINARY）",
				"agy CLI not found (install agy or set MGY_CLI_BINARY in .env)",
				"agy CLI が見つかりません（agy をインストールするか .env に MGY_CLI_BINARY を設定してください）",
				"agy CLI bulunamadı (agy'yi kurun veya .env içinde MGY_CLI_BINARY ayarlayın)",
				"Không tìm thấy agy CLI (hãy cài đặt agy hoặc đặt MGY_CLI_BINARY trong .env)",
				"agy CLI를 찾을 수 없습니다 (agy를 설치하거나 .env에 MGY_CLI_BINARY를 설정하세요)",
				"agy CLI não encontrado (instale o agy ou defina MGY_CLI_BINARY no .env)",
				"agy CLI не найден (установите agy или задайте MGY_CLI_BINARY в .env)",
				"No se encontró agy CLI (instala agy o define MGY_CLI_BINARY en .env)",
				"agy CLI nicht gefunden (installiere agy oder setze MGY_CLI_BINARY in .env)",
				"agy CLI introuvable (installez agy ou définissez MGY_CLI_BINARY dans .env)",
				"agy CLI tidak ditemukan (pasang agy atau atur MGY_CLI_BINARY di .env)",
				"ไม่พบ agy CLI (กรุณาติดตั้ง agy หรือกำหนด MGY_CLI_BINARY ใน .env)",
				"agy CLI non trovato (installa agy o imposta MGY_CLI_BINARY in .env)",
				"Nie znaleziono agy CLI (zainstaluj agy lub ustaw MGY_CLI_BINARY w .env)",
				"لم يتم العثور على agy CLI (ثبّت agy أو اضبط MGY_CLI_BINARY في .env)",
				"agy CLI не знайдено (встановіть agy або задайте MGY_CLI_BINARY у .env)",
				"agy CLI לא נמצא (התקינו את agy או הגדירו MGY_CLI_BINARY בקובץ .env)",
				"agy CLI tidak ditemui (pasang agy atau tetapkan MGY_CLI_BINARY dalam .env)",
			)
		case inspector.CLISupervisorStarting, inspector.CLISupervisorRunning:
			if conflictPIDs := mergeExternalConflictPIDs(cur, cliStatus, nil); len(conflictPIDs) > 0 {
				return i18n.Sprintf20(
					"托管 Antigravity CLI (agy) 启动连接中... (⚠️ 检测到外部无 Token agy PID %s，双进程可能分脑)",
					"託管 Antigravity CLI (agy) 啟動連線中... (⚠️ 偵測到外部無 Token agy PID %s，雙行程可能分腦)",
					"Managed Antigravity CLI (agy) starting... (⚠️ external agy PID %s missing --csrf_token; split-brain risk)",
					"管理 Antigravity CLI (agy) を起動中... (⚠️ 外部に Token なし agy PID %s を検出・二重起動リスク)",
					"Yönetilen Antigravity CLI (agy) başlatılıyor... (⚠️ harici --csrf_token'siz agy PID %s algılandı; çift süreç riski)",
					"Đang khởi động Antigravity CLI (agy) được quản lý... (⚠️ phát hiện agy ngoài PID %s thiếu --csrf_token; nguy cơ tách trạng thái)",
					"관리 Antigravity CLI (agy) 시작 중... (⚠️ 외부 --csrf_token 없는 agy PID %s 감지; 이중 프로세스 충돌 위험)",
					"Iniciando Antigravity CLI (agy) gerenciado... (⚠️ agy externo PID %s sem --csrf_token; risco de dessincronização)",
					"Запуск управляемого Antigravity CLI (agy)... (⚠️ внешний agy PID %s без --csrf_token; риск рассинхронизации)",
					"Iniciando Antigravity CLI (agy) gestionado... (⚠️ agy externo PID %s sin --csrf_token; riesgo de desincronización)",
					"Verwaltete Antigravity CLI (agy) startet... (⚠️ externes agy PID %s ohne --csrf_token; Split-Brain-Risiko)",
					"Démarrage d'Antigravity CLI (agy) géré... (⚠️ agy externe PID %s sans --csrf_token ; risque de désynchronisation)",
					"Memulai Antigravity CLI (agy) terkelola... (⚠️ agy eksternal PID %s tanpa --csrf_token; risiko split-brain)",
					"กำลังเริ่ม Antigravity CLI (agy) ที่ดูแลอยู่... (⚠️ พบ agy ภายนอก PID %s ไม่มี --csrf_token เสี่ยงสถานะขัดแย้ง)",
					"Avvio di Antigravity CLI (agy) gestito... (⚠️ agy esterno PID %s senza --csrf_token; rischio di desincronizzazione)",
					"Uruchamianie zarządzanego Antigravity CLI (agy)... (⚠️ wykryto zewnętrzny agy PID %s bez --csrf_token; ryzyko rozbieżności stanu)",
					"جارٍ تشغيل Antigravity CLI (agy) المُدار... (⚠️ عملية agy خارجية PID %s تفتقر إلى --csrf_token؛ خطر تضارب الحالة)",
					"Запуск керованого Antigravity CLI (agy)... (⚠️ виявлено зовнішній agy PID %s без --csrf_token; ризик розсинхронізації)",
					"מפעיל את Antigravity CLI (agy) המנוהל... (⚠️ זוהה תהליך agy חיצוני PID %s ללא --csrf_token; סיכון לפיצול מצב)",
					"Memulakan Antigravity CLI (agy) terurus... (⚠️ agy luaran PID %s tiada --csrf_token; risiko konflik keadaan)",
					formatPIDList(conflictPIDs),
				)
			}
			return i18n.T20(
				"托管 Antigravity CLI (agy) 启动连接中...",
				"託管 Antigravity CLI (agy) 啟動連線中...",
				"Managed Antigravity CLI (agy) starting and connecting...",
				"管理 Antigravity CLI (agy) を起動・接続中...",
				"Yönetilen Antigravity CLI (agy) başlatılıyor ve bağlanıyor...",
				"Đang khởi động và kết nối Antigravity CLI (agy) được quản lý...",
				"관리 Antigravity CLI (agy) 시작 및 연결 중...",
				"Iniciando e conectando Antigravity CLI (agy) gerenciado...",
				"Запуск и подключение управляемого Antigravity CLI (agy)...",
				"Iniciando y conectando Antigravity CLI (agy) gestionado...",
				"Verwaltete Antigravity CLI (agy) wird gestartet und verbunden...",
				"Démarrage et connexion d'Antigravity CLI (agy) géré...",
				"Memulai dan menghubungkan Antigravity CLI (agy) terkelola...",
				"กำลังเริ่มและเชื่อมต่อ Antigravity CLI (agy) ที่ดูแลอยู่...",
				"Avvio e connessione di Antigravity CLI (agy) gestito...",
				"Uruchamianie i łączenie zarządzanego Antigravity CLI (agy)...",
				"جارٍ تشغيل والاتصال بـ Antigravity CLI (agy) المُدار...",
				"Запуск і підключення керованого Antigravity CLI (agy)...",
				"מפעיל ומתחבר אל Antigravity CLI (agy) המנוהל...",
				"Memulakan dan menyambung Antigravity CLI (agy) terurus...",
			)
		}
	}
	switch reason {
	case inspector.ReasonCLIMissingCSRF:
		return i18n.T20(
			"检测到外部 agy 未生成 daemon 文件且缺少 --csrf_token（请二选一避免双开：先停旧 agy 再用 mgy -cli / MGY_AUTO_START_CLI=1，或外部带随机 --csrf_token 启动）",
			"偵測到外部 agy 未產生 daemon 檔案且缺少 --csrf_token（請二選一避免雙開：先停舊 agy 再用 mgy -cli / MGY_AUTO_START_CLI=1，或外部帶隨機 --csrf_token 啟動）",
			"External agy running without daemon files or --csrf_token (pick one: stop old agy before `mgy -cli` / MGY_AUTO_START_CLI=1, or start external agy with a random --csrf_token)",
			"外部 agy が daemon ファイルや --csrf_token なしで実行中です（旧 agy を停止後に `mgy -cli` / MGY_AUTO_START_CLI=1、または外部 agy をランダム --csrf_token 付きで起動）",
			"Harici agy daemon dosyaları veya --csrf_token olmadan çalışıyor (eski agy'yi durdurup `mgy -cli` / MGY_AUTO_START_CLI=1 kullanın veya rastgele --csrf_token ile başlatın)",
			"Phát hiện agy ngoài chạy thiếu tệp daemon hoặc --csrf_token (hãy dừng agy cũ trước khi dùng `mgy -cli` / MGY_AUTO_START_CLI=1, hoặc chạy agy ngoài kèm --csrf_token ngẫu nhiên)",
			"외부 agy가 daemon 파일 및 --csrf_token 없이 실행 중입니다 (기존 agy 종료 후 `mgy -cli` / MGY_AUTO_START_CLI=1 사용 또는 임의 --csrf_token으로 실행)",
			"agy externo rodando sem arquivos daemon ou --csrf_token (pare o agy antigo antes de usar `mgy -cli` / MGY_AUTO_START_CLI=1, ou inicie-o com --csrf_token aleatório)",
			"Обнаружен внешний agy без файлов демона и --csrf_token (выберите одно: остановите старый agy перед `mgy -cli` / MGY_AUTO_START_CLI=1 или запустите внешний agy со случайным --csrf_token)",
			"agy externo ejecutándose sin archivos daemon ni --csrf_token (elige una opción: detén el agy anterior antes de usar `mgy -cli` / MGY_AUTO_START_CLI=1 o inicia agy con un --csrf_token aleatorio)",
			"Externes agy läuft ohne Daemon-Dateien oder --csrf_token (wähle eins: stoppe das alte agy vor `mgy -cli` / MGY_AUTO_START_CLI=1 oder starte es mit zufälligem --csrf_token)",
			"Un agy externe s'exécute sans fichiers daemon ni --csrf_token (arrêtez-le avant `mgy -cli` / MGY_AUTO_START_CLI=1, ou lancez-le avec un --csrf_token aléatoire)",
			"agy eksternal berjalan tanpa file daemon atau --csrf_token (hentikan agy lama sebelum `mgy -cli` / MGY_AUTO_START_CLI=1, atau jalankan dengan --csrf_token acak)",
			"พบ agy ภายนอกทำงานโดยไม่มีไฟล์ daemon หรือ --csrf_token (หยุด agy เดิมก่อนใช้ `mgy -cli` / MGY_AUTO_START_CLI=1 หรือเริ่มด้วย --csrf_token แบบสุ่ม)",
			"agy esterno in esecuzione senza file daemon o --csrf_token (scegli un'opzione: arresta il vecchio agy prima di `mgy -cli` / MGY_AUTO_START_CLI=1, oppure avvialo con un --csrf_token casuale)",
			"Zewnętrzny agy działa bez plików demona lub --csrf_token (wybierz jedno: zatrzymaj starego agy przed `mgy -cli` / MGY_AUTO_START_CLI=1 albo uruchom go z losowym --csrf_token)",
			"تعمل عملية agy خارجية بدون ملفات daemon أو --csrf_token (اختر أحد الخيارين: أوقف agy القديمة قبل `mgy -cli` / MGY_AUTO_START_CLI=1، أو شغّل agy الخارجية باستخدام --csrf_token عشوائي)",
			"Зовнішній agy працює без файлів демона або --csrf_token (оберіть один варіант: зупиніть старий agy перед `mgy -cli` / MGY_AUTO_START_CLI=1 або запустіть зовнішній agy із випадковим --csrf_token)",
			"תהליך agy חיצוני פועל ללא קובצי daemon או --csrf_token (בחרו באחת האפשרויות: עצרו את agy הישן לפני `mgy -cli` / MGY_AUTO_START_CLI=1, או הפעילו אותו עם --csrf_token אקראי)",
			"agy luaran sedang berjalan tanpa fail daemon atau --csrf_token (pilih satu: hentikan agy lama sebelum `mgy -cli` / MGY_AUTO_START_CLI=1, atau mulakan agy luaran dengan --csrf_token rawak)",
		)
	case inspector.ReasonLSAccessDenied:
		return i18n.T20(
			"权限隔离：Antigravity 与 mgy 权限不一致（请统一使用普通权限运行）",
			"權限隔離：Antigravity 與 mgy 權限不一致（請統一使用一般權限執行）",
			"Privilege mismatch: Antigravity and mgy are running at different elevation levels",
			"権限の不一致: Antigravity と mgy が異なる権限レベルで実行されています",
			"Yetki uyuşmazlığı: Antigravity ve mgy farklı yetki düzeylerinde çalışıyor",
			"Lệch quyền thực thi: Antigravity và mgy đang chạy ở mức quyền khác nhau",
			"권한 불일치: Antigravity와 mgy가 서로 다른 권한 수준으로 실행 중입니다",
			"Divergência de privilégios: Antigravity e mgy estão rodando em níveis de permissão diferentes",
			"Несовпадение прав: Antigravity и mgy запущены с разными уровнями привилегий",
			"Conflicto de permisos: Antigravity y mgy se ejecutan con distintos niveles de privilegios",
			"Berechtigungskonflikt: Antigravity und mgy laufen mit unterschiedlichen Rechten",
			"Incohérence de privilèges : Antigravity et mgy s'exécutent à des niveaux d'élévation différents",
			"Ketidakcocokan hak akses: Antigravity dan mgy berjalan pada tingkat hak istimewa yang berbeda",
			"สิทธิ์ไม่ตรงกัน: Antigravity และ mgy ทำงานในระดับสิทธิ์ที่แตกต่างกัน",
			"Discrepanza di privilegi: Antigravity e mgy sono in esecuzione con livelli di permessi diversi",
			"Niezgodność uprawnień: Antigravity i mgy działają z różnymi poziomami uprawnień",
			"عدم تطابق الصلاحيات: يعمل Antigravity وmgy بمستويي صلاحيات مختلفين",
			"Невідповідність прав: Antigravity та mgy запущено з різними рівнями привілеїв",
			"חוסר התאמת הרשאות: Antigravity ו-mgy פועלים ברמות הרשאה שונות",
			"Ketidakpadanan keistimewaan: Antigravity dan mgy berjalan pada tahap keistimewaan yang berbeza",
		)
	}
	return i18n.T20(
		"等待 Antigravity 启动...",
		"等待 Antigravity 啟動...",
		"Waiting for Antigravity...",
		"Antigravity の起動を待機中...",
		"Antigravity bekleniyor...",
		"Đang chờ Antigravity...",
		"Antigravity 시작 대기 중...",
		"Aguardando o Antigravity...",
		"Ожидание запуска Antigravity...",
		"Esperando a Antigravity...",
		"Warte auf Antigravity...",
		"En attente d'Antigravity...",
		"Menunggu Antigravity...",
		"กำลังรอ Antigravity...",
		"In attesa di Antigravity...",
		"Oczekiwanie na Antigravity...",
		"بانتظار Antigravity...",
		"Очікування Antigravity...",
		"ממתין ל-Antigravity...",
		"Menunggu Antigravity...",
	)
}

func formatDualUpstreamBannerDesc(
	desktopCur *inspector.InstanceInfo,
	desktopReason string,
	cliCur *inspector.InstanceInfo,
	cliReason string,
	cliStatus *inspector.CLISupervisorStatus,
) string {
	desktopDesc := formatUpstreamBannerDesc(false, desktopCur, desktopReason, nil)
	cliDesc := formatUpstreamBannerDesc(false, cliCur, cliReason, cliStatus)
	return i18n.Sprintf20(
		"双上游 [Desktop: %s | CLI: %s]",
		"雙上游 [Desktop: %s | CLI: %s]",
		"Dual Upstream [Desktop: %s | CLI: %s]",
		"デュアル上流 [Desktop: %s | CLI: %s]",
		"Çift Yukarı Akış [Desktop: %s | CLI: %s]",
		"Song song [Desktop: %s | CLI: %s]",
		"듀얼 업스트림 [Desktop: %s | CLI: %s]",
		"Dual Upstream [Desktop: %s | CLI: %s]",
		"Двойной апстрим [Desktop: %s | CLI: %s]",
		"Doble origen [Desktop: %s | CLI: %s]",
		"Dual-Upstream [Desktop: %s | CLI: %s]",
		"Double amont [Desktop : %s | CLI : %s]",
		"Dual Upstream [Desktop: %s | CLI: %s]",
		"ต้นทางคู่ [Desktop: %s | CLI: %s]",
		"Doppio upstream [Desktop: %s | CLI: %s]",
		"Podwójny upstream [Desktop: %s | CLI: %s]",
		"منبع مزدوج [سطح المكتب: %s | CLI: %s]",
		"Подвійний upstream [Desktop: %s | CLI: %s]",
		"מקור כפול [Desktop: %s | CLI: %s]",
		"Dwi-hulu [Desktop: %s | CLI: %s]",
		desktopDesc, cliDesc,
	)
}

func formatCLIConflictBanner(headless bool, cur *inspector.InstanceInfo, reason string, cliStatus *inspector.CLISupervisorStatus, externalConflictPIDs []int) string {
	if headless {
		return ""
	}
	conflictPIDs := mergeExternalConflictPIDs(cur, cliStatus, externalConflictPIDs)
	isManagedActive := cliStatus != nil && (cliStatus.State == inspector.CLISupervisorRunning || cliStatus.State == inspector.CLISupervisorStarting)

	if isManagedActive && len(conflictPIDs) > 0 {
		extStr := formatPIDList(conflictPIDs)
		managedPIDStr := strconv.Itoa(cliStatus.PID)
		if cliStatus.PID <= 0 {
			managedPIDStr = "starting"
		}
		return i18n.Sprintf20(
			"  ⚠️  [双进程分脑警告] 检测到外部无 --csrf_token 的 agy (PID %s) 与 mgy 托管 agy (PID %s) 同时运行！\n"+
				"      两个进程共用 ~/.gemini/antigravity-cli/ 但内存状态隔离，可能导致手机端与官方 Remote Control 网页端会话不同步，并额外占用内存。\n"+
				"      请按需二选一（详见 docs/agy_cli_guide.md）：\n"+
				"        • 方案 A（mgy 唯一托管，最省事）：停掉外部旧 agy 服务（如 systemctl --user disable --now <service> 或 agy remote-control stop），仅保留 mgy 托管进程\n"+
				"        • 方案 B（外部独立托管，升级/重启 mgy 不断连）：由 systemd 等外部服务传入随机 --csrf_token 运行唯一 agy，并在 ~/.multigravity/.env 设为 MGY_PREFER_TARGET=cli 与 MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [雙行程分腦警告] 偵測到外部無 --csrf_token 的 agy (PID %s) 與 mgy 託管 agy (PID %s) 同時執行！\n"+
				"      兩個行程共用 ~/.gemini/antigravity-cli/ 但記憶體狀態隔離，可能導致手機端與官方 Remote Control 網頁端對話不同步，並額外佔用記憶體。\n"+
				"      請按需二選一（詳見 docs/agy_cli_guide_zh_hant.md）：\n"+
				"        • 方案 A（mgy 唯一託管，最省事）：停掉外部舊 agy 服務（如 systemctl --user disable --now <service> 或 agy remote-control stop），僅保留 mgy 託管行程\n"+
				"        • 方案 B（外部獨立託管，升級/重啟 mgy 不斷線）：由 systemd 等外部服務傳入隨機 --csrf_token 執行唯一 agy，並在 ~/.multigravity/.env 設為 MGY_PREFER_TARGET=cli 與 MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Split-Brain Warning] External agy without --csrf_token (PID %s) and mgy-managed agy (PID %s) are both running!\n"+
				"      Both processes share ~/.gemini/antigravity-cli/ on disk with separate in-memory state, causing mobile vs. official Remote Control web desync and extra RAM usage.\n"+
				"      Choose one ownership model (see docs/agy_cli_guide_en.md):\n"+
				"        • Option A (mgy-managed, simplest): stop the old external agy service (e.g. systemctl --user disable --now <service> or agy remote-control stop) and keep only mgy's managed process\n"+
				"        • Option B (externally managed, survives mgy upgrades/restarts): run a single agy with a random --csrf_token via systemd/service, and set MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0 in ~/.multigravity/.env\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [二重起動・状態競合の警告] --csrf_token なしの外部 agy (PID %s) と mgy 管理の agy (PID %s) が同時に稼働しています！\n"+
				"      2 つのプロセスが ~/.gemini/antigravity-cli/ を共有しつつメモリ状態が分離するため、モバイルと公式 Remote Control Web 間で同期ズレや余分なメモリ消費が発生します。\n"+
				"      運用方式をどちらか 1 つに統一してください（詳細: docs/agy_cli_guide_ja.md）：\n"+
				"        • 方式 A（mgy 単独管理・最も手軽）: 外部の旧 agy サービスを停止（例: systemctl --user disable --now <service> / agy remote-control stop）し、mgy 管理プロセスのみを残す\n"+
				"        • 方式 B（外部サービス単独管理・mgy 更新/再起動でも切断されない）: systemd 等からランダムな --csrf_token 付きで単一の agy を起動し、~/.multigravity/.env に MGY_PREFER_TARGET=cli と MGY_AUTO_START_CLI=0 を設定\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Çift Süreç Ayrışma Uyarısı] --csrf_token içermeyen harici agy (PID %s) ile mgy yönetimli agy (PID %s) aynı anda çalışıyor!\n"+
				"      İki süreç diskte ~/.gemini/antigravity-cli/ dizinini paylaşıp bellekte ayrı durum tutar; mobil ve resmi Remote Control web arasında senkronizasyon bozulabilir ve ek RAM tüketilir.\n"+
				"      Lütfen tek bir yönetim stratejisi seçin (bkz. docs/agy_cli_guide_tr.md):\n"+
				"        • Seçenek A (yalnızca mgy yönetimi, en kolay): eski harici agy servisini durdurun (örn. systemctl --user disable --now <service> veya agy remote-control stop) ve sadece mgy yönetimli süreci bırakın\n"+
				"        • Seçenek B (harici servis yönetimi, mgy güncelleme/yeniden başlatmada oturum kesilmez): systemd vb. ile rastgele --csrf_token vererek tek bir agy çalıştırın ve ~/.multigravity/.env içine MGY_PREFER_TARGET=cli ile MGY_AUTO_START_CLI=0 yazın\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Cảnh báo tách trạng thái] agy ngoài không có --csrf_token (PID %s) và agy do mgy quản lý (PID %s) đang cùng chạy!\n"+
				"      Cả hai dùng chung ~/.gemini/antigravity-cli/ nhưng tách bộ nhớ, dễ gây lệch phiên giữa di động và web Remote Control chính thức.\n"+
				"      Hãy chọn một mô hình quản lý (xem docs/agy_cli_guide_en.md):\n"+
				"        • Cách A (mgy quản lý duy nhất): dừng dịch vụ agy ngoài cũ (vd. systemctl --user disable --now <service> hoặc agy remote-control stop)\n"+
				"        • Cách B (quản lý bên ngoài): chạy một agy kèm --csrf_token ngẫu nhiên qua systemd và đặt MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0 trong ~/.multigravity/.env\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [이중 프로세스 충돌 경고] --csrf_token 없는 외부 agy (PID %s)와 mgy 관리 agy (PID %s)가 동시에 실행 중입니다!\n"+
				"      두 프로세스가 ~/.gemini/antigravity-cli/를 공유하지만 메모리 상태가 분리되어 모바일과 공식 웹 간 동기화 오류 및 추가 RAM 사용이 발생합니다.\n"+
				"      하나의 관리 방식을 선택하세요 (docs/agy_cli_guide_en.md 참조):\n"+
				"        • 방식 A (mgy 단독 관리): 기존 외부 agy 서비스를 중지하고(예: systemctl --user disable --now <service> 또는 agy remote-control stop) mgy 관리 프로세스만 유지\n"+
				"        • 방식 B (외부 서비스 관리): systemd 등에서 임의 --csrf_token으로 단일 agy를 실행하고 ~/.multigravity/.env에 MGY_PREFER_TARGET=cli 및 MGY_AUTO_START_CLI=0 설정\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Aviso de Split-Brain] Um agy externo sem --csrf_token (PID %s) e o agy gerenciado pelo mgy (PID %s) estão rodando ao mesmo tempo!\n"+
				"      Ambos compartilham ~/.gemini/antigravity-cli/ com estado separado em memória, causando dessincronização entre o celular e a web oficial Remote Control.\n"+
				"      Escolha um modelo de gerenciamento (veja docs/agy_cli_guide_en.md):\n"+
				"        • Opção A (gerenciado pelo mgy, mais simples): pare o serviço agy externo antigo (ex.: systemctl --user disable --now <service> ou agy remote-control stop)\n"+
				"        • Opção B (gerenciado externamente): rode um único agy com --csrf_token aleatório via systemd e defina MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0 em ~/.multigravity/.env\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Предупреждение о split-brain] Одновременно работают внешний agy без --csrf_token (PID %s) и управляемый mgy процесс agy (PID %s)!\n"+
				"      Оба процесса используют ~/.gemini/antigravity-cli/ с разным состоянием в памяти — это вызывает рассинхронизацию чатов и лишний расход ОЗУ.\n"+
				"      Выберите один режим управления (см. docs/agy_cli_guide_en.md):\n"+
				"        • Вариант A (управление через mgy, проще): остановите старый внешний сервис agy (например, systemctl --user disable --now <service> или agy remote-control stop)\n"+
				"        • Вариант B (внешний сервис, без обрыва при обновлении mgy): запустите один agy со случайным --csrf_token через systemd и задайте MGY_PREFER_TARGET=cli и MGY_AUTO_START_CLI=0 в ~/.multigravity/.env\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Aviso de split-brain] Hay un agy externo sin --csrf_token (PID %s) y un agy gestionado por mgy (PID %s) ejecutándose a la vez.\n"+
				"      Ambos comparten ~/.gemini/antigravity-cli/ con estado separado en memoria, lo que puede desincronizar chats y consumir RAM extra.\n"+
				"      Elige un solo modo de gestión (ver docs/agy_cli_guide_en.md):\n"+
				"        • Opción A (gestionado por mgy, más simple): detén el servicio agy externo anterior (ej. systemctl --user disable --now <service> o agy remote-control stop)\n"+
				"        • Opción B (gestionado externamente, resiste reinicios de mgy): ejecuta un solo agy con --csrf_token aleatorio vía systemd y define MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0 en ~/.multigravity/.env\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Split-Brain-Warnung] Ein externes agy ohne --csrf_token (PID %s) und das von mgy verwaltete agy (PID %s) laufen gleichzeitig!\n"+
				"      Beide teilen ~/.gemini/antigravity-cli/ mit getrenntem Speicherzustand, was zu Desync zwischen Mobilgerät und Remote-Control-Web sowie Mehrverbrauch an RAM führt.\n"+
				"      Wähle genau ein Betriebsmodell (siehe docs/agy_cli_guide_en.md):\n"+
				"        • Option A (von mgy verwaltet, am einfachsten): stoppe den alten externen agy-Dienst (z. B. systemctl --user disable --now <service> oder agy remote-control stop)\n"+
				"        • Option B (extern verwaltet, überlebt mgy-Neustarts): starte ein einzelnes agy mit zufälligem --csrf_token per systemd und setze MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0 in ~/.multigravity/.env\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Avertissement de désynchronisation] Un agy externe sans --csrf_token (PID %s) et l'agy géré par mgy (PID %s) tournent simultanément !\n"+
				"      Ils partagent ~/.gemini/antigravity-cli/ avec un état mémoire séparé, ce qui peut désynchroniser les sessions et consommer davantage de RAM.\n"+
				"      Choisissez un seul modèle de gestion (voir docs/agy_cli_guide_en.md) :\n"+
				"        • Option A (géré par mgy, le plus simple) : arrêtez l'ancien service agy externe (ex. systemctl --user disable --now <service> ou agy remote-control stop)\n"+
				"        • Option B (géré en externe, survit aux redémarrages de mgy) : lancez un unique agy avec un --csrf_token aléatoire via systemd et définissez MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0 dans ~/.multigravity/.env\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Peringatan Split-Brain] agy eksternal tanpa --csrf_token (PID %s) dan agy yang dikelola mgy (PID %s) berjalan bersamaan!\n"+
				"      Keduanya berbagi ~/.gemini/antigravity-cli/ dengan status memori terpisah, yang dapat menyebabkan ketidakcocokan sesi dan pemakaian RAM berlebih.\n"+
				"      Pilih satu model pengelolaan (lihat docs/agy_cli_guide_en.md):\n"+
				"        • Opsi A (dikelola mgy, paling sederhana): hentikan layanan agy eksternal lama (mis. systemctl --user disable --now <service> atau agy remote-control stop)\n"+
				"        • Opsi B (dikelola eksternal, bertahan saat mgy dimulai ulang): jalankan satu agy dengan --csrf_token acak via systemd dan atur MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0 di ~/.multigravity/.env\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [คำเตือนโปรเซสซ้ำซ้อน] พบ agy ภายนอกที่ไม่มี --csrf_token (PID %s) และ agy ที่ mgy ดูแล (PID %s) ทำงานพร้อมกัน!\n"+
				"      ทั้งสองโปรเซสใช้ ~/.gemini/antigravity-cli/ ร่วมกันแต่แยกสถานะหน่วยความจำ อาจทำให้เซสชันไม่ตรงกันและเปลือง RAM เพิ่ม\n"+
				"      กรุณาเลือกรูปแบบการจัดการเพียงแบบเดียว (ดู docs/agy_cli_guide_en.md):\n"+
				"        • ตัวเลือก A (ให้ mgy ดูแลเพียงผู้เดียว ง่ายที่สุด): หยุดบริการ agy ภายนอกเดิม (เช่น systemctl --user disable --now <service> หรือ agy remote-control stop)\n"+
				"        • ตัวเลือก B (ดูแลภายนอก ไม่หลุดเมื่ออัปเดต/รีสตาร์ท mgy): รัน agy เพียงตัวเดียวพร้อม --csrf_token แบบสุ่มผ่าน systemd และตั้งค่า MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0 ใน ~/.multigravity/.env\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Avviso di desincronizzazione] Un agy esterno senza --csrf_token (PID %s) e l'agy gestito da mgy (PID %s) sono entrambi in esecuzione!\n"+
				"      Entrambi condividono ~/.gemini/antigravity-cli/ ma con stato in memoria separato, causando desincronizzazione tra mobile e Remote Control web e maggiore consumo di RAM.\n"+
				"      Scegli un solo modello di gestione (vedi docs/agy_cli_guide_en.md):\n"+
				"        • Opzione A (gestito da mgy, più semplice): arresta il vecchio servizio agy esterno (es. systemctl --user disable --now <service> o agy remote-control stop)\n"+
				"        • Opzione B (gestito esternamente, resiste ai riavvii di mgy): avvia un unico agy con --csrf_token casuale via systemd e imposta MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0 in ~/.multigravity/.env\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Ostrzeżenie split-brain] Zewnętrzny agy bez --csrf_token (PID %s) i zarządzany przez mgy proces agy (PID %s) działają jednocześnie!\n"+
				"      Oba procesy współdzielą ~/.gemini/antigravity-cli/ na dysku z osobnym stanem w pamięci, co może rozsynchronizować sesje i zwiększyć zużycie RAM.\n"+
				"      Wybierz jeden model zarządzania (zob. docs/agy_cli_guide_en.md):\n"+
				"        • Opcja A (zarządzany przez mgy, najprostsza): zatrzymaj starą zewnętrzną usługę agy (np. systemctl --user disable --now <service> lub agy remote-control stop)\n"+
				"        • Opcja B (zarządzany zewnętrznie, przetrwa restarty mgy): uruchom pojedynczy agy z losowym --csrf_token przez systemd i ustaw MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0 w ~/.multigravity/.env\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [تحذير تضارب العمليات] تعمل عملية agy خارجية بدون --csrf_token (PID %s) وعملية agy مُدارة بواسطة mgy (PID %s) معاً!\n      تشترك العمليتان في المجلد ~/.gemini/antigravity-cli/ على القرص بحالتين منفصلتين في الذاكرة، مما يسبب عدم تزامن بين الجوال وواجهة الويب الرسمية واستهلاكاً إضافياً للذاكرة.\n      اختر نموذج إدارة واحداً (راجع docs/agy_cli_guide_en.md):\n        • الخيار A (مُدار بواسطة mgy، الأبسط): أوقف خدمة agy الخارجية القديمة (مثلاً systemctl --user disable --now <service> أو agy remote-control stop) وأبقِ على العملية المُدارة بواسطة mgy فقط\n        • الخيار B (مُدار خارجياً، يستمر عبر ترقيات/إعادة تشغيل mgy): شغّل عملية agy واحدة باستخدام --csrf_token عشوائي عبر systemd/service، واضبط MGY_PREFER_TARGET=cli وMGY_AUTO_START_CLI=0 في ~/.multigravity/.env\n  --------------------------------------------------\n",
			"  ⚠️  [Попередження про розсинхронізацію] Зовнішній agy без --csrf_token (PID %s) і керований mgy процес agy (PID %s) працюють одночасно!\n"+
				"      Обидва процеси спільно використовують ~/.gemini/antigravity-cli/ на диску, але мають окремий стан у пам'яті, що може спричинити розсинхронізацію сесій і зайве споживання ОЗП.\n"+
				"      Оберіть одну модель керування (див. docs/agy_cli_guide_en.md):\n"+
				"        • Варіант A (під керуванням mgy, найпростіший): зупиніть стару зовнішню службу agy (напр., systemctl --user disable --now <service> або agy remote-control stop) і залиште лише керований mgy процес\n"+
				"        • Варіант B (зовнішнє керування, переживає оновлення/перезапуски mgy): запустіть один agy із випадковим --csrf_token через systemd і задайте MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0 у ~/.multigravity/.env\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [אזהרת פיצול מצב] תהליך agy חיצוני ללא --csrf_token (PID %s) ותהליך agy המנוהל על ידי mgy (PID %s) פועלים במקביל!\n"+
				"      שני התהליכים חולקים את ~/.gemini/antigravity-cli/ בדיסק אך מחזיקים מצב זיכרון נפרד, מה שעלול לגרום לחוסר סנכרון בין הנייד לאינטרנט ולצריכת RAM מיותרת.\n"+
				"      בחרו מודל ניהול אחד בלבד (ראו docs/agy_cli_guide_en.md):\n"+
				"        • אפשרות A (מנוהל על ידי mgy, הפשוטה ביותר): עצרו את שירות ה-agy החיצוני הישן (למשל systemctl --user disable --now <service> או agy remote-control stop) והשאירו רק את התהליך המנוהל של mgy\n"+
				"        • אפשרות B (מנוהל חיצונית, שורד עדכונים/הפעלות מחדש של mgy): הריצו תהליך agy יחיד עם --csrf_token אקראי דרך systemd והגדירו MGY_PREFER_TARGET=cli ו-MGY_AUTO_START_CLI=0 ב-~/.multigravity/.env\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Amaran Konflik Keadaan] agy luaran tanpa --csrf_token (PID %s) dan agy terurus mgy (PID %s) sedang berjalan serentak!\n"+
				"      Kedua-dua proses berkongsi ~/.gemini/antigravity-cli/ pada cakera dengan keadaan memori berasingan, yang boleh menyebabkan sesi mudah alih dan web Remote Control rasmi tidak selari serta penggunaan RAM tambahan.\n"+
				"      Pilih satu model pengurusan (lihat docs/agy_cli_guide_en.md):\n"+
				"        • Pilihan A (diurus mgy, paling mudah): hentikan perkhidmatan agy luaran lama (cth. systemctl --user disable --now <service> atau agy remote-control stop) dan kekalkan proses terurus mgy sahaja\n"+
				"        • Pilihan B (diurus secara luaran, kekal semasa kemas kini/mula semula mgy): jalankan satu agy dengan --csrf_token rawak melalui systemd dan tetapkan MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0 dalam ~/.multigravity/.env\n"+
				"  --------------------------------------------------\n",
			extStr, managedPIDStr,
		)
	}

	if reason == inspector.ReasonCLIMissingCSRF {
		pidTag := ""
		if len(conflictPIDs) > 0 {
			pidTag = " (PID " + formatPIDList(conflictPIDs) + ")"
		}
		return i18n.Sprintf20(
			"  ⚠️  [Antigravity CLI 防双进程分脑引导] 检测到外部 agy%s 未传入 --csrf_token，mgy 无法直接复用。\n"+
				"      注意：若未停掉旧进程就直接开启 MGY_AUTO_START_CLI=1，mgy 会再拉起第 2 个 agy，导致手机端与官方网页端会话不同步。\n"+
				"      请按需二选一（详见 docs/agy_cli_guide.md）：\n"+
				"        • 方案 A（mgy 唯一托管，最省事）：先停掉外部旧 agy 服务，再配置 MGY_AUTO_START_CLI=1（或运行 mgy -cli）\n"+
				"        • 方案 B（外部独立托管，重启/升级 mgy 不断连）：由 systemd 等传入随机 --csrf_token 启动唯一 agy，并配置 MGY_PREFER_TARGET=cli 与 MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Antigravity CLI 防雙行程分腦引導] 偵測到外部 agy%s 未傳入 --csrf_token，mgy 無法直接複用。\n"+
				"      注意：若未停掉舊行程就直接開啟 MGY_AUTO_START_CLI=1，mgy 會再拉起第 2 個 agy，導致手機端與官方網頁端對話不同步。\n"+
				"      請按需二選一（詳見 docs/agy_cli_guide_zh_hant.md）：\n"+
				"        • 方案 A（mgy 唯一託管，最省事）：先停掉外部舊 agy 服務，再設定 MGY_AUTO_START_CLI=1（或執行 mgy -cli）\n"+
				"        • 方案 B（外部獨立託管，重啟/升級 mgy 不斷線）：由 systemd 等傳入隨機 --csrf_token 啟動唯一 agy，並設定 MGY_PREFER_TARGET=cli 與 MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Antigravity CLI Split-Brain Prevention] External agy%s is running without --csrf_token, so mgy cannot reuse it.\n"+
				"      Note: enabling MGY_AUTO_START_CLI=1 without stopping the old process will launch a 2nd agy and desync mobile vs. official web sessions.\n"+
				"      Choose one ownership model (see docs/agy_cli_guide_en.md):\n"+
				"        • Option A (mgy-managed, simplest): stop the old external agy service first, then enable MGY_AUTO_START_CLI=1 (or run `mgy -cli`)\n"+
				"        • Option B (externally managed, survives mgy upgrades/restarts): start a single external agy with a random --csrf_token (e.g. systemd) and set MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Antigravity CLI 二重起動防止ガイド] 外部 agy%s が --csrf_token なしで稼働しており、mgy から直接再利用できません。\n"+
				"      注意: 旧プロセスを止めずに MGY_AUTO_START_CLI=1 を有効にすると 2 つ目の agy が起動し、モバイルと公式 Web 間で同期ズレが発生します。\n"+
				"      運用方式をどちらか 1 つ選択してください（詳細: docs/agy_cli_guide_ja.md）：\n"+
				"        • 方式 A（mgy 単独管理・最も手軽）: まず外部の旧 agy サービスを停止してから MGY_AUTO_START_CLI=1（または `mgy -cli`）を使用\n"+
				"        • 方式 B（外部サービス単独管理・mgy 更新/再起動でも切断されない）: systemd 等でランダムな --csrf_token 付き単一 agy を起動し、MGY_PREFER_TARGET=cli と MGY_AUTO_START_CLI=0 を設定\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Antigravity CLI Çift Süreç Önleme Rehberi] Harici agy%s --csrf_token olmadan çalışıyor; mgy bunu doğrudan yeniden kullanamaz.\n"+
				"      Dikkat: eski süreci durdurmadan MGY_AUTO_START_CLI=1 açarsanız 2. bir agy başlatılır ve mobil ile resmi web oturumları senkronize olmaz.\n"+
				"      Lütfen bir yönetim modeli seçin (bkz. docs/agy_cli_guide_tr.md):\n"+
				"        • Seçenek A (yalnızca mgy yönetimi, en kolay): önce eski harici agy servisini durdurun, ardından MGY_AUTO_START_CLI=1 ayarlayın (veya `mgy -cli` çalıştırın)\n"+
				"        • Seçenek B (harici servis yönetimi, mgy güncelleme/yeniden başlatmada kesinti olmaz): systemd vb. ile rastgele --csrf_token vererek tek bir agy çalıştırın ve MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0 ayarlayın\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Phòng tránh tách trạng thái Antigravity CLI] agy ngoài%s đang chạy không có --csrf_token nên mgy không thể dùng lại trực tiếp.\n"+
				"      Lưu ý: bật MGY_AUTO_START_CLI=1 khi chưa dừng tiến trình cũ sẽ mở thêm agy thứ 2 và gây lệch phiên.\n"+
				"      Hãy chọn một cách quản lý (xem docs/agy_cli_guide_en.md):\n"+
				"        • Cách A (mgy quản lý): dừng dịch vụ agy ngoài cũ trước, rồi đặt MGY_AUTO_START_CLI=1 (hoặc chạy `mgy -cli`)\n"+
				"        • Cách B (quản lý bên ngoài): chạy một agy kèm --csrf_token ngẫu nhiên qua systemd và đặt MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Antigravity CLI 이중 실행 방지 안내] 외부 agy%s가 --csrf_token 없이 실행 중이라 mgy가 재사용할 수 없습니다.\n"+
				"      주의: 기존 프로세스를 중지하지 않고 MGY_AUTO_START_CLI=1을 켜면 두 번째 agy가 실행되어 세션 동기화가 깨집니다.\n"+
				"      하나의 관리 방식을 선택하세요 (docs/agy_cli_guide_en.md 참조):\n"+
				"        • 방식 A (mgy 단독 관리): 기존 외부 agy 서비스를 중지한 뒤 MGY_AUTO_START_CLI=1 설정(또는 `mgy -cli` 실행)\n"+
				"        • 방식 B (외부 서비스 관리): systemd 등에서 임의 --csrf_token으로 단일 agy를 실행하고 MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0 설정\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Prevenção de Split-Brain do Antigravity CLI] O agy externo%s está rodando sem --csrf_token, então o mgy não pode reutilizá-lo.\n"+
				"      Atenção: ativar MGY_AUTO_START_CLI=1 sem parar o processo antigo iniciará um 2º agy e dessincronizará as sessões.\n"+
				"      Escolha um modelo de gerenciamento (veja docs/agy_cli_guide_en.md):\n"+
				"        • Opção A (gerenciado pelo mgy): pare o serviço agy externo antigo primeiro e depois ative MGY_AUTO_START_CLI=1 (ou execute `mgy -cli`)\n"+
				"        • Opção B (gerenciado externamente): inicie um único agy com --csrf_token aleatório via systemd e defina MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Защита от split-brain Antigravity CLI] Внешний agy%s запущен без --csrf_token, поэтому mgy не может подключиться к нему напрямую.\n"+
				"      Внимание: включение MGY_AUTO_START_CLI=1 без остановки старого процесса запустит второй agy и нарушит синхронизацию чатов.\n"+
				"      Выберите один вариант (см. docs/agy_cli_guide_en.md):\n"+
				"        • Вариант A (управление через mgy): сначала остановите старый внешний сервис agy, затем задайте MGY_AUTO_START_CLI=1 (или запустите `mgy -cli`)\n"+
				"        • Вариант B (внешний сервис): запустите один agy со случайным --csrf_token через systemd и задайте MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Prevención de split-brain de Antigravity CLI] El agy externo%s se ejecuta sin --csrf_token, así que mgy no puede reutilizarlo.\n"+
				"      Nota: activar MGY_AUTO_START_CLI=1 sin detener el proceso anterior iniciará un segundo agy y desincronizará las sesiones.\n"+
				"      Elige un modo de gestión (ver docs/agy_cli_guide_en.md):\n"+
				"        • Opción A (gestionado por mgy): detén primero el servicio agy externo anterior y luego activa MGY_AUTO_START_CLI=1 (o ejecuta `mgy -cli`)\n"+
				"        • Opción B (gestionado externamente): inicia un único agy con --csrf_token aleatorio (ej. systemd) y define MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Antigravity CLI Split-Brain-Schutz] Das externe agy%s läuft ohne --csrf_token, daher kann mgy es nicht direkt wiederverwenden.\n"+
				"      Hinweis: Wenn du MGY_AUTO_START_CLI=1 ohne Stoppen des alten Prozesses aktivierst, startet ein zweites agy und sorgt für Desync.\n"+
				"      Wähle genau ein Betriebsmodell (siehe docs/agy_cli_guide_en.md):\n"+
				"        • Option A (von mgy verwaltet): stoppe zuerst den alten externen agy-Dienst und aktiviere dann MGY_AUTO_START_CLI=1 (oder starte `mgy -cli`)\n"+
				"        • Option B (extern verwaltet): starte ein einzelnes agy mit zufälligem --csrf_token (z. B. systemd) und setze MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Prévention de désynchronisation Antigravity CLI] Un agy externe%s tourne sans --csrf_token ; mgy ne peut pas le réutiliser directement.\n"+
				"      Remarque : activer MGY_AUTO_START_CLI=1 sans arrêter l'ancien processus lancera un 2e agy et désynchronisera les sessions.\n"+
				"      Choisissez un seul modèle de gestion (voir docs/agy_cli_guide_en.md) :\n"+
				"        • Option A (géré par mgy) : arrêtez d'abord l'ancien service agy externe, puis activez MGY_AUTO_START_CLI=1 (ou exécutez `mgy -cli`)\n"+
				"        • Option B (géré en externe) : lancez un unique agy avec un --csrf_token aléatoire (ex. systemd) et définissez MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Pencegahan Split-Brain Antigravity CLI] agy eksternal%s berjalan tanpa --csrf_token sehingga mgy tidak dapat menggunakannya kembali.\n"+
				"      Catatan: mengaktifkan MGY_AUTO_START_CLI=1 tanpa menghentikan proses lama akan menjalankan agy kedua dan membuat sesi tidak sinkron.\n"+
				"      Pilih satu model pengelolaan (lihat docs/agy_cli_guide_en.md):\n"+
				"        • Opsi A (dikelola mgy): hentikan layanan agy eksternal lama dulu, lalu aktifkan MGY_AUTO_START_CLI=1 (atau jalankan `mgy -cli`)\n"+
				"        • Opsi B (dikelola eksternal): jalankan satu agy eksternal dengan --csrf_token acak (mis. systemd) dan atur MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [การป้องกันโปรเซสซ้ำซ้อนของ Antigravity CLI] agy ภายนอก%s ทำงานโดยไม่มี --csrf_token ทำให้ mgy ไม่สามารถใช้งานร่วมได้โดยตรง\n"+
				"      หมายเหตุ: การเปิด MGY_AUTO_START_CLI=1 โดยไม่หยุดโปรเซสเดิมจะเปิด agy ตัวที่ 2 และทำให้เซสชันมือถือกับเว็บไม่ตรงกัน\n"+
				"      กรุณาเลือกรูปแบบการจัดการเพียงแบบเดียว (ดู docs/agy_cli_guide_en.md):\n"+
				"        • ตัวเลือก A (ให้ mgy ดูแล): หยุดบริการ agy ภายนอกเดิมก่อน แล้วเปิด MGY_AUTO_START_CLI=1 (หรือรัน `mgy -cli`)\n"+
				"        • ตัวเลือก B (ดูแลภายนอก): เริ่ม agy ภายนอกเพียงตัวเดียวพร้อม --csrf_token แบบสุ่ม (เช่น systemd) แล้วตั้งค่า MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Prevenzione desincronizzazione Antigravity CLI] Un agy esterno%s è in esecuzione senza --csrf_token, quindi mgy non può riutilizzarlo direttamente.\n"+
				"      Nota: attivare MGY_AUTO_START_CLI=1 senza arrestare il vecchio processo avvierà un secondo agy e desincronizzerà le sessioni.\n"+
				"      Scegli un solo modello di gestione (vedi docs/agy_cli_guide_en.md):\n"+
				"        • Opzione A (gestito da mgy): arresta prima il vecchio servizio agy esterno, poi attiva MGY_AUTO_START_CLI=1 (o esegui `mgy -cli`)\n"+
				"        • Opzione B (gestito esternamente): avvia un unico agy esterno con --csrf_token casuale (es. systemd) e imposta MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Ochrona przed split-brain Antigravity CLI] Zewnętrzny agy%s działa bez --csrf_token, więc mgy nie może go bezpośrednio użyć.\n"+
				"      Uwaga: włączenie MGY_AUTO_START_CLI=1 bez zatrzymania starego procesu uruchomi drugiego agy i rozsynchronizuje sesje.\n"+
				"      Wybierz jeden model zarządzania (zob. docs/agy_cli_guide_en.md):\n"+
				"        • Opcja A (zarządzany przez mgy): najpierw zatrzymaj starą zewnętrzną usługę agy, potem ustaw MGY_AUTO_START_CLI=1 (lub uruchom `mgy -cli`)\n"+
				"        • Opcja B (zarządzany zewnętrznie): uruchom pojedynczy agy z losowym --csrf_token (np. przez systemd) i ustaw MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [الوقاية من تضارب Antigravity CLI] تعمل عملية agy%s خارجية بدون --csrf_token، لذا لا يمكن لـ mgy إعادة استخدامها.\n      ملاحظة: تفعيل MGY_AUTO_START_CLI=1 دون إيقاف العملية القديمة سيطلق نسخة agy ثانية ويسبب عدم تزامن بين الجوال وجلسات الويب الرسمية.\n      اختر نموذج إدارة واحداً (راجع docs/agy_cli_guide_en.md):\n        • الخيار A (مُدار بواسطة mgy، الأبسط): أوقف خدمة agy الخارجية القديمة أولاً، ثم فعّل MGY_AUTO_START_CLI=1 (أو نفّذ `mgy -cli`)\n        • الخيار B (مُدار خارجياً، يستمر عبر ترقيات/إعادة تشغيل mgy): شغّل عملية agy خارجية واحدة باستخدام --csrf_token عشوائي (مثل systemd) واضبط MGY_PREFER_TARGET=cli وMGY_AUTO_START_CLI=0\n  --------------------------------------------------\n",
			"  ⚠️  [Запобігання розсинхронізації Antigravity CLI] Зовнішній agy%s працює без --csrf_token, тому mgy не може повторно його використати.\n"+
				"      Примітка: увімкнення MGY_AUTO_START_CLI=1 без зупинки старого процесу запустить другий agy та спричинить розсинхронізацію сесій.\n"+
				"      Оберіть одну модель керування (див. docs/agy_cli_guide_en.md):\n"+
				"        • Варіант A (під керуванням mgy, найпростіший): спочатку зупиніть стару зовнішню службу agy, а потім увімкніть MGY_AUTO_START_CLI=1 (або виконайте `mgy -cli`)\n"+
				"        • Варіант B (зовнішнє керування, переживає оновлення/перезапуски mgy): запустіть один зовнішній agy із випадковим --csrf_token (напр. через systemd) і задайте MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [מניעת פיצול מצב של Antigravity CLI] תהליך agy חיצוני%s פועל ללא --csrf_token, ולכן mgy אינו יכול להשתמש בו מחדש.\n"+
				"      הערה: הפעלת MGY_AUTO_START_CLI=1 ללא עצירת התהליך הישן תפעיל agy שני ותגרום לחוסר סנכרון בין הסשנים.\n"+
				"      בחרו מודל ניהול אחד בלבד (ראו docs/agy_cli_guide_en.md):\n"+
				"        • אפשרות A (מנוהל על ידי mgy, הפשוטה ביותר): עצרו תחילה את שירות ה-agy החיצוני הישן, ולאחר מכן הפעילו MGY_AUTO_START_CLI=1 (או הריצו `mgy -cli`)\n"+
				"        • אפשרות B (מנוהל חיצונית, שורד עדכונים/הפעלות מחדש של mgy): הפעילו תהליך agy חיצוני יחיד עם --csrf_token אקראי (למשל דרך systemd) והגדירו MGY_PREFER_TARGET=cli ו-MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Pencegahan Konflik Keadaan Antigravity CLI] agy luaran%s sedang berjalan tanpa --csrf_token, jadi mgy tidak dapat menggunakannya semula.\n"+
				"      Nota: mendayakan MGY_AUTO_START_CLI=1 tanpa menghentikan proses lama akan melancarkan agy kedua dan menyebabkan sesi mudah alih dan web rasmi tidak selari.\n"+
				"      Pilih satu model pengurusan (lihat docs/agy_cli_guide_en.md):\n"+
				"        • Pilihan A (diurus mgy, paling mudah): hentikan perkhidmatan agy luaran lama dahulu, kemudian dayakan MGY_AUTO_START_CLI=1 (atau jalankan `mgy -cli`)\n"+
				"        • Pilihan B (diurus secara luaran, kekal semasa kemas kini/mula semula mgy): mulakan satu agy luaran dengan --csrf_token rawak (cth. systemd) dan tetapkan MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			pidTag,
		)
	}
	return ""
}
