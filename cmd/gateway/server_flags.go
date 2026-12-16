package main

import (
	"flag"
	"log/slog"
	"os"
	"strconv"
	"strings"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/hub"
	"antigravity-mobile/internal/i18n"
)

type gatewayServerFlags struct {
	host              *string
	port              *int
	enableIPv6        *bool
	tlsCertFlag       *string
	tlsKeyFlag        *string
	tlsPortFlag       *int
	printQR           *bool
	pollSec           *int
	ddnsHost          *string
	trustLAN          *bool
	preventSleep      *bool
	langFlag          *string
	logFileFlag       *string
	cliFlag           *bool
	dualFlag          *bool
	hubCfg            hubLaunchConfig
	qrExplicitlySet   bool
	cliExplicitlySet  bool
	portExplicitlySet bool
	nameExplicitlySet bool
	dualActive        bool
}

func parseGatewayServerFlags(mode gatewayMode, args []string) gatewayServerFlags {
	// ==============================================================================
	// 启动项配置参数定义与中文说明
	// 1. host: 监听主机/IP 地址。默认 "" 监听本机所有 IPv4 接口；设为 127.0.0.1 则仅限本机访问
	defaultHost := defaultHost()

	// 2. port: 网关服务 HTTP/WebSocket 监听端口，默认 58900 (可通过 MULTIGRAVITY_PORT 环境变量覆盖)
	defaultPort := defaultPort()

	fsName := "mgy"
	if mode == modeHub {
		fsName = "mgy hub"
	} else if mode == modeNode {
		fsName = "mgy node"
	}
	fs := flag.NewFlagSet(fsName, flag.ExitOnError)
	host := fs.String("host", defaultHost, i18n.T20(
		"网关监听的主机/IP 地址（默认 \"\" 绑定所有 IPv4 网卡，配合 -ipv6 启用 IPv4/IPv6 双栈；设为 127.0.0.1 仅限本机访问）",
		"閘道監聽的主機/IP 位址（預設 \"\" 綁定所有 IPv4 網卡，配合 -ipv6 啟用 IPv4/IPv6 雙堆疊；設為 127.0.0.1 僅限本機存取）",
		"Gateway listening host/IP (default \"\" binds all IPv4 interfaces, or IPv4/IPv6 dual-stack with -ipv6; 127.0.0.1 for local only)",
		"ゲートウェイの待受ホスト/IP（既定 \"\" は全 IPv4 インターフェース、-ipv6 でデュアルスタック、127.0.0.1 でローカル限定）",
		"Gateway dinleme ana bilgisayarı/IP'si (varsayılan \"\" tüm IPv4 arayüzlerine bağlanır, -ipv6 ile çift yığın; yalnızca yerel için 127.0.0.1)",
		"Địa chỉ host/IP lắng nghe của Gateway (mặc định \"\" gắn tất cả giao diện IPv4, dùng -ipv6 cho dual-stack; 127.0.0.1 chỉ nội bộ)",
		"게이트웨이 수신 호스트/IP (기본값 \"\"은 모든 IPv4 인터페이스 바인딩, -ipv6로 듀얼 스택, 127.0.0.1은 로컬 전용)",
		"Host/IP de escuta do Gateway (padrão \"\" vincula todas as interfaces IPv4, ou dual-stack com -ipv6; 127.0.0.1 apenas local)",
		"Хост/IP прослушивания шлюза (по умолчанию \"\" — все IPv4-интерфейсы, с -ipv6 — dual-stack IPv4/IPv6; 127.0.0.1 — только локально)",
		"Host/IP de escucha del Gateway (por defecto \"\" enlaza todas las interfaces IPv4, o dual-stack con -ipv6; 127.0.0.1 solo local)",
		"Listen-Host/IP des Gateways (Standard \"\" bindet alle IPv4-Schnittstellen, mit -ipv6 IPv4/IPv6-Dual-Stack; 127.0.0.1 nur lokal)",
		"Hôte/IP d'écoute de la passerelle (par défaut \"\" : toutes les interfaces IPv4, ou double pile avec -ipv6 ; 127.0.0.1 en local uniquement)",
		"Host/IP dengar Gateway (bawaan \"\" mengikat semua antarmuka IPv4, atau dual-stack dengan -ipv6; 127.0.0.1 khusus lokal)",
		"โฮสต์/IP ที่เกตเวย์รับฟัง (ค่าเริ่มต้น \"\" รับฟังทุกอินเทอร์เฟซ IPv4 หรือสองสแต็กด้วย -ipv6; 127.0.0.1 เฉพาะในเครื่อง)",
		"Host/IP di ascolto del gateway (predefinito \"\" su tutte le interfacce IPv4, o dual-stack con -ipv6; 127.0.0.1 solo locale)",
		"Host/IP nasłuchu bramy (domyślnie \"\" dla wszystkich interfejsów IPv4 lub dual-stack z -ipv6; 127.0.0.1 tylko lokalnie)",
		"مضيف/IP استماع البوابة (القيمة الافتراضية \"\" تربط جميع واجهات IPv4، أو المكدس المزدوج IPv4/IPv6 مع -ipv6؛ استخدم 127.0.0.1 للوصول المحلي فقط)",
		"Хост/IP прослуховування шлюзу (за замовчуванням \"\" — усі інтерфейси IPv4 або подвійний стек із -ipv6; 127.0.0.1 лише локально)",
		"מארח/IP להאזנת השער (ברירת מחדל \"\" מאזינה לכל ממשקי IPv4, או דו-ערוצי עם -ipv6; 127.0.0.1 למקומי בלבד)",
		"Hos/IP pendengaran get laluan (lalai \"\" mengikat semua antara muka IPv4, atau dwi-tindanan dengan -ipv6; 127.0.0.1 untuk tempatan sahaja)",
	))
	port := fs.Int("port", defaultPort, i18n.T20(
		"网关 HTTP/WebSocket 监听端口（默认 58900）",
		"閘道 HTTP/WebSocket 監聽連接埠（預設 58900）",
		"Gateway HTTP/WebSocket listening port (default 58900)",
		"ゲートウェイの HTTP/WebSocket 待受ポート（既定 58900）",
		"Gateway HTTP/WebSocket dinleme portu (varsayılan 58900)",
		"Cổng lắng nghe HTTP/WebSocket của Gateway (mặc định 58900)",
		"게이트웨이 HTTP/WebSocket 수신 포트 (기본값 58900)",
		"Porta de escuta HTTP/WebSocket do Gateway (padrão 58900)",
		"Порт HTTP/WebSocket шлюза (по умолчанию 58900)",
		"Puerto de escucha HTTP/WebSocket del Gateway (por defecto 58900)",
		"HTTP/WebSocket-Port des Gateways (Standard 58900)",
		"Port d'écoute HTTP/WebSocket de la passerelle (par défaut : 58900)",
		"Port dengar HTTP/WebSocket Gateway (bawaan 58900)",
		"พอร์ตฟัง HTTP/WebSocket ของเกตเวย์ (ค่าเริ่มต้น 58900)",
		"Porta di ascolto HTTP/WebSocket del gateway (predefinita: 58900)",
		"Port nasłuchu HTTP/WebSocket bramy (domyślnie: 58900)",
		"منفذ استماع HTTP/WebSocket للبوابة (الافتراضي 58900)",
		"Порт прослуховування HTTP/WebSocket шлюзу (за замовчуванням 58900)",
		"פורט האזנת HTTP/WebSocket של השער (ברירת מחדל 58900)",
		"Port pendengaran HTTP/WebSocket get laluan (lalai 58900)",
	))
	enableIPv6 := fs.Bool("ipv6", config.GetEnableIPv6(), i18n.T20(
		"启用 IPv4/IPv6 双栈监听，支持 IPv6 局域网/Tailscale/DDNS 直连（默认关闭仅监听 IPv4，环境变量: MULTIGRAVITY_ENABLE_IPV6=1）",
		"啟用 IPv4/IPv6 雙堆疊監聽，支援 IPv6 區域網路/Tailscale/DDNS 直連（預設關閉僅監聽 IPv4，環境變數: MULTIGRAVITY_ENABLE_IPV6=1）",
		"Enable IPv4/IPv6 dual-stack listening for IPv6 LAN/Tailscale/DDNS direct access (default: false/IPv4-only, env: MULTIGRAVITY_ENABLE_IPV6=1)",
		"IPv4/IPv6 デュアルスタック待受を有効化（既定: false/IPv4 のみ、環境変数: MULTIGRAVITY_ENABLE_IPV6=1）",
		"IPv6 LAN/Tailscale/DDNS doğrudan erişimi için IPv4/IPv6 çift yığın dinlemeyi etkinleştir (varsayılan: false/yalnızca IPv4, ortam değişkeni: MULTIGRAVITY_ENABLE_IPV6=1)",
		"Bật lắng nghe dual-stack IPv4/IPv6 cho kết nối trực tiếp LAN/Tailscale/DDNS IPv6 (mặc định: false/chỉ IPv4, biến môi trường: MULTIGRAVITY_ENABLE_IPV6=1)",
		"IPv6 LAN/Tailscale/DDNS 직접 접속을 위한 IPv4/IPv6 듀얼 스택 수신 활성화 (기본값: false/IPv4 전용, 환경 변수: MULTIGRAVITY_ENABLE_IPV6=1)",
		"Ativa escuta dual-stack IPv4/IPv6 para acesso direto via LAN/Tailscale/DDNS IPv6 (padrão: false/apenas IPv4, env: MULTIGRAVITY_ENABLE_IPV6=1)",
		"Включить dual-stack IPv4/IPv6 для прямого доступа по IPv6 (LAN/Tailscale/DDNS; по умолчанию false — только IPv4, env: MULTIGRAVITY_ENABLE_IPV6=1)",
		"Activar escucha dual-stack IPv4/IPv6 para acceso directo IPv6 por LAN/Tailscale/DDNS (por defecto: false/solo IPv4, env: MULTIGRAVITY_ENABLE_IPV6=1)",
		"IPv4/IPv6-Dual-Stack-Listen für direkten IPv6-Zugriff via LAN/Tailscale/DDNS aktivieren (Standard: false/nur IPv4, Env: MULTIGRAVITY_ENABLE_IPV6=1)",
		"Activer l'écoute double pile IPv4/IPv6 pour l'accès direct IPv6 via LAN/Tailscale/DDNS (par défaut : false/IPv4 uniquement, env : MULTIGRAVITY_ENABLE_IPV6=1)",
		"Aktifkan dual-stack IPv4/IPv6 untuk akses langsung IPv6 via LAN/Tailscale/DDNS (bawaan: false/hanya IPv4, env: MULTIGRAVITY_ENABLE_IPV6=1)",
		"เปิดการรับฟังสองสแต็ก IPv4/IPv6 สำหรับการเชื่อมต่อ IPv6 โดยตรงผ่าน LAN/Tailscale/DDNS (ค่าเริ่มต้น: false/เฉพาะ IPv4, env: MULTIGRAVITY_ENABLE_IPV6=1)",
		"Attiva l'ascolto dual-stack IPv4/IPv6 per l'accesso diretto IPv6 tramite LAN/Tailscale/DDNS (predefinito: false/solo IPv4, env: MULTIGRAVITY_ENABLE_IPV6=1)",
		"Włącz nasłuch dual-stack IPv4/IPv6 dla bezpośredniego dostępu IPv6 przez LAN/Tailscale/DDNS (domyślnie: false/tylko IPv4, env: MULTIGRAVITY_ENABLE_IPV6=1)",
		"تفعيل الاستماع بالمكدس المزدوج IPv4/IPv6 للوصول المباشر عبر IPv6 LAN/Tailscale/DDNS (الافتراضي: false/IPv4 فقط، المتغير: MULTIGRAVITY_ENABLE_IPV6=1)",
		"Увімкнути подвійний стек IPv4/IPv6 для прямого доступу через IPv6 LAN/Tailscale/DDNS (за замовчуванням: false/лише IPv4, env: MULTIGRAVITY_ENABLE_IPV6=1)",
		"הפעלת האזנה דו-ערוצית IPv4/IPv6 לגישה ישירה ב-IPv6 דרך LAN/Tailscale/DDNS (ברירת מחדל: false/IPv4 בלבד, env: MULTIGRAVITY_ENABLE_IPV6=1)",
		"Dayakan pendengaran dwi-tindanan IPv4/IPv6 untuk akses terus IPv6 LAN/Tailscale/DDNS (lalai: false/IPv4 sahaja, env: MULTIGRAVITY_ENABLE_IPV6=1)",
	))
	tlsCfg := config.GetTLSConfig()
	tlsCertFlag := fs.String("tls-cert", tlsCfg.CertFile, i18n.T20(
		"可选原生 HTTPS 证书文件路径 (PEM，与 -tls-key 配合在独立端口启用原生 TLS，环境变量: MGY_TLS_CERT)",
		"可選原生 HTTPS 憑證檔案路徑 (PEM，與 -tls-key 配合在獨立連接埠啟用原生 TLS，環境變數: MGY_TLS_CERT)",
		"Optional native HTTPS certificate file path (PEM, pair with -tls-key for native TLS, env: MGY_TLS_CERT)",
		"ネイティブ HTTPS 証明書ファイルパス (PEM、-tls-key と併用して専用ポートでネイティブ TLS を有効化、環境変数: MGY_TLS_CERT)",
		"İsteğe bağlı yerel HTTPS sertifika dosyası yolu (PEM, yerel TLS için -tls-key ile birlikte kullanılır, ortam değişkeni: MGY_TLS_CERT)",
		"Đường dẫn tệp chứng chỉ HTTPS gốc tùy chọn (PEM, kết hợp -tls-key để bật TLS trực tiếp, env: MGY_TLS_CERT)",
		"선택적 기본 HTTPS 인증서 파일 경로 (PEM, -tls-key와 함께 사용하여 자체 TLS 활성화, env: MGY_TLS_CERT)",
		"Caminho opcional do certificado HTTPS nativo (PEM, combine com -tls-key para TLS nativo, env: MGY_TLS_CERT)",
		"Путь к сертификату нативного HTTPS (PEM, вместе с -tls-key для нативного TLS, env: MGY_TLS_CERT)",
		"Ruta opcional del archivo de certificado HTTPS nativo (PEM, combinar con -tls-key para TLS nativo, env: MGY_TLS_CERT)",
		"Optionaler Pfad zur nativen HTTPS-Zertifikatsdatei (PEM, mit -tls-key für natives TLS, Env: MGY_TLS_CERT)",
		"Chemin facultatif du certificat HTTPS natif (PEM, à associer à -tls-key pour activer TLS natif, env : MGY_TLS_CERT)",
		"Jalur file sertifikat HTTPS asli opsional (PEM, padukan dengan -tls-key untuk TLS asli, env: MGY_TLS_CERT)",
		"เส้นทางไฟล์ใบรับรอง HTTPS เนทีฟ (PEM ใช้คู่กับ -tls-key เพื่อเปิด TLS เนทีฟ, env: MGY_TLS_CERT)",
		"Percorso facoltativo del file certificato HTTPS nativo (PEM, da usare con -tls-key per TLS nativo, env: MGY_TLS_CERT)",
		"Opcjonalna ścieżka pliku certyfikatu natywnego HTTPS (PEM, w parze z -tls-key dla natywnego TLS, env: MGY_TLS_CERT)",
		"مسار ملف شهادة HTTPS الأصلي الاختياري (PEM، يُقرن مع -tls-key لـ TLS الأصلي، المتغير: MGY_TLS_CERT)",
		"Необов'язковий шлях до файлу сертифіката нативного HTTPS (PEM, разом із -tls-key для нативного TLS, env: MGY_TLS_CERT)",
		"נתיב אופציונלי לקובץ אישור HTTPS מובנה (PEM, בשילוב -tls-key עבור TLS מובנה, env: MGY_TLS_CERT)",
		"Laluan fail sijil HTTPS natif pilihan (PEM, gandingkan dengan -tls-key untuk TLS natif, env: MGY_TLS_CERT)",
	))
	tlsKeyFlag := fs.String("tls-key", tlsCfg.KeyFile, i18n.T20(
		"可选原生 HTTPS 私钥文件路径 (PEM，与 -tls-cert 配合，环境变量: MGY_TLS_KEY)",
		"可選原生 HTTPS 私鑰檔案路徑 (PEM，與 -tls-cert 配合，環境變數: MGY_TLS_KEY)",
		"Optional native HTTPS private key file path (PEM, pair with -tls-cert, env: MGY_TLS_KEY)",
		"ネイティブ HTTPS 秘密鍵ファイルパス (PEM、-tls-cert と併用、環境変数: MGY_TLS_KEY)",
		"İsteğe bağlı yerel HTTPS özel anahtar dosyası yolu (PEM, -tls-cert ile birlikte kullanılır, ortam değişkeni: MGY_TLS_KEY)",
		"Đường dẫn tệp khóa riêng HTTPS gốc tùy chọn (PEM, kết hợp -tls-cert, env: MGY_TLS_KEY)",
		"선택적 기본 HTTPS 개인 키 파일 경로 (PEM, -tls-cert와 함께 사용, env: MGY_TLS_KEY)",
		"Caminho opcional da chave privada HTTPS nativa (PEM, combine com -tls-cert, env: MGY_TLS_KEY)",
		"Путь к закрытому ключу нативного HTTPS (PEM, вместе с -tls-cert, env: MGY_TLS_KEY)",
		"Ruta opcional del archivo de clave privada HTTPS nativa (PEM, combinar con -tls-cert, env: MGY_TLS_KEY)",
		"Optionaler Pfad zur nativen HTTPS-Privatschlüsseldatei (PEM, mit -tls-cert, Env: MGY_TLS_KEY)",
		"Chemin facultatif de la clé privée HTTPS native (PEM, à associer à -tls-cert, env : MGY_TLS_KEY)",
		"Jalur file kunci privat HTTPS asli opsional (PEM, padukan dengan -tls-cert, env: MGY_TLS_KEY)",
		"เส้นทางไฟล์คีย์ส่วนตัว HTTPS เนทีฟ (PEM ใช้คู่กับ -tls-cert, env: MGY_TLS_KEY)",
		"Percorso facoltativo della chiave privata HTTPS nativa (PEM, da usare con -tls-cert, env: MGY_TLS_KEY)",
		"Opcjonalna ścieżka pliku klucza prywatnego natywnego HTTPS (PEM, w parze z -tls-cert, env: MGY_TLS_KEY)",
		"مسار ملف المفتاح الخاص لـ HTTPS الأصلي الاختياري (PEM، يُقرن مع -tls-cert، المتغير: MGY_TLS_KEY)",
		"Необов'язковий шлях до файлу закритого ключа нативного HTTPS (PEM, разом із -tls-cert, env: MGY_TLS_KEY)",
		"נתיב אופציונלי לקובץ מפתח פרטי ל-HTTPS מובנה (PEM, בשילוב -tls-cert, env: MGY_TLS_KEY)",
		"Laluan fail kunci peribadi HTTPS natif pilihan (PEM, gandingkan dengan -tls-cert, env: MGY_TLS_KEY)",
	))
	tlsPortFlag := fs.Int("tls-port", tlsCfg.Port, i18n.T20(
		"可选原生 HTTPS 独立监听端口（默认 58943，仅在配置 -tls-cert 与 -tls-key 时启用，环境变量: MGY_TLS_PORT）",
		"可選原生 HTTPS 獨立監聽連接埠（預設 58943，僅在設定 -tls-cert 與 -tls-key 時啟用，環境變數: MGY_TLS_PORT）",
		"Optional dedicated native HTTPS listening port (default 58943, active only when -tls-cert and -tls-key are set, env: MGY_TLS_PORT)",
		"ネイティブ HTTPS 専用待受ポート（既定 58943、-tls-cert と -tls-key の設定時のみ有効、環境変数: MGY_TLS_PORT）",
		"İsteğe bağlı yerel HTTPS dinleme portu (varsayılan 58943, yalnızca -tls-cert ve -tls-key ayarlandığında etkin, ortam değişkeni: MGY_TLS_PORT)",
		"Cổng lắng nghe HTTPS gốc riêng tùy chọn (mặc định 58943, chỉ bật khi có -tls-cert và -tls-key, env: MGY_TLS_PORT)",
		"선택적 기본 HTTPS 전용 수신 포트 (기본값 58943, -tls-cert와 -tls-key 설정 시 활성화, env: MGY_TLS_PORT)",
		"Porta dedicada opcional para HTTPS nativo (padrão 58943, ativa apenas com -tls-cert e -tls-key, env: MGY_TLS_PORT)",
		"Отдельный порт для нативного HTTPS (по умолчанию 58943, активен при заданных -tls-cert и -tls-key, env: MGY_TLS_PORT)",
		"Puerto dedicado opcional para HTTPS nativo (por defecto 58943, activo solo con -tls-cert y -tls-key, env: MGY_TLS_PORT)",
		"Optionaler dedizierter Port für natives HTTPS (Standard 58943, nur aktiv mit -tls-cert und -tls-key, Env: MGY_TLS_PORT)",
		"Port dédié facultatif pour HTTPS natif (par défaut : 58943, actif uniquement avec -tls-cert et -tls-key, env : MGY_TLS_PORT)",
		"Port dengar khusus HTTPS asli opsional (bawaan 58943, aktif hanya bila -tls-cert dan -tls-key diatur, env: MGY_TLS_PORT)",
		"พอร์ตแยกเฉพาะสำหรับ HTTPS เนทีฟ (ค่าเริ่มต้น 58943 ใช้งานเมื่อกำหนด -tls-cert และ -tls-key, env: MGY_TLS_PORT)",
		"Porta dedicata facoltativa per HTTPS nativo (predefinita: 58943, attiva solo con -tls-cert e -tls-key, env: MGY_TLS_PORT)",
		"Opcjonalny dedykowany port natywnego HTTPS (domyślnie: 58943, aktywny tylko z -tls-cert i -tls-key, env: MGY_TLS_PORT)",
		"منفذ استماع مخصص اختياري لـ HTTPS الأصلي (الافتراضي 58943، يعمل فقط عند ضبط -tls-cert و-tls-key، المتغير: MGY_TLS_PORT)",
		"Необов'язковий окремий порт для нативного HTTPS (за замовчуванням 58943, активний лише з -tls-cert і -tls-key, env: MGY_TLS_PORT)",
		"פורט האזנה ייעודי אופציונלי ל-HTTPS מובנה (ברירת מחדל 58943, פעיל רק כש--tls-cert ו--tls-key מוגדרים, env: MGY_TLS_PORT)",
		"Port pendengaran HTTPS natif khusus pilihan (lalai 58943, aktif hanya apabila -tls-cert dan -tls-key ditetapkan, env: MGY_TLS_PORT)",
	))
	printQR := fs.Bool("qr", false, i18n.T20(
		"启动时是否输出配对二维码（默认: 未配对时自动输出，已配对时默认隐藏）",
		"啟動時是否輸出配對 QR Code（預設: 未配對時自動輸出，已配對時預設隱藏）",
		"Print pairing QR code on startup (default: auto for unpaired, hidden when paired)",
		"起動時にペアリング QR コードを出力（既定: 未ペアリング時は自動出力、ペアリング済み時は非表示）",
		"Başlangıçta eşleştirme QR kodunu yazdır (varsayılan: eşleşmemişken otomatik, eşleşmişken gizli)",
		"In mã QR ghép nối khi khởi động (mặc định: tự động khi chưa ghép nối, ẩn khi đã ghép nối)",
		"시작 시 페어링 QR 코드 출력 (기본값: 미페어링 시 자동 출력, 페어링 완료 시 숨김)",
		"Exibir QR code de pareamento ao iniciar (padrão: automático se não pareado, oculto se pareado)",
		"Выводить QR-код сопряжения при запуске (по умолчанию: авто без устройств, скрыт при наличии сопряжённых)",
		"Mostrar código QR de vinculación al iniciar (por defecto: automático sin dispositivos, oculto si ya hay vinculados)",
		"Kopplungs-QR-Code beim Start anzeigen (Standard: automatisch wenn ungekoppelt, sonst ausgeblendet)",
		"Afficher le QR code d'appairage au démarrage (par défaut : auto si non appairé, masqué sinon)",
		"Tampilkan kode QR pemasangan saat mulai (bawaan: otomatis jika belum terpasang, tersembunyi jika sudah)",
		"แสดงคิวอาร์โค้ดจับคู่เมื่อเริ่มทำงาน (ค่าเริ่มต้น: แสดงอัตโนมัติเมื่อยังไม่จับคู่ ซ่อนเมื่อจับคู่แล้ว)",
		"Stampa il codice QR di associazione all'avvio (predefinito: automatico se non associato, nascosto se già associato)",
		"Wyświetlaj kod QR parowania przy starcie (domyślnie: automatycznie bez sparowanych urządzeń, ukryty po sparowaniu)",
		"طباعة رمز QR للإقران عند التشغيل (الافتراضي: تلقائي عند عدم وجود إقران، ومخفي عند وجود إقران)",
		"Виводити QR-код сполучення під час запуску (за замовчуванням: автоматично без сполучених пристроїв, приховано після сполучення)",
		"הדפסת קוד QR לצימוד בהפעלה (ברירת מחדל: אוטומטי ללא צימוד, מוסתר לאחר צימוד)",
		"Papar kod QR pemadanan semasa bermula (lalai: automatik jika belum dipadankan, disembunyikan jika sudah dipadankan)",
	))
	pollSec := fs.Int("poll", 5, i18n.T20(
		"探测本地 Antigravity 实例与健康检查的轮询间隔秒数（默认 5 秒）",
		"偵測本機 Antigravity 實例與健康檢查的輪詢間隔秒數（預設 5 秒）",
		"Polling interval in seconds for Antigravity health checks (default 5s)",
		"ローカル Antigravity インスタンス検知とヘルスチェックのポーリング間隔（秒、既定 5 秒）",
		"Antigravity durum kontrolleri için yoklama aralığı (saniye, varsayılan 5 sn)",
		"Chu kỳ kiểm tra trạng thái Antigravity tính bằng giây (mặc định 5 giây)",
		"로컬 Antigravity 인스턴스 감지 및 상태 확인 폴링 간격(초, 기본값 5초)",
		"Intervalo em segundos de verificação de saúde do Antigravity (padrão 5s)",
		"Интервал опроса локального Antigravity и проверки состояния в секундах (по умолчанию 5 с)",
		"Intervalo de sondeo en segundos para comprobar el estado de Antigravity (por defecto 5 s)",
		"Abfrageintervall in Sekunden für Antigravity-Statusprüfungen (Standard 5 s)",
		"Intervalle de sondage en secondes pour les contrôles d'état d'Antigravity (par défaut : 5 s)",
		"Interval pemeriksaan kesehatan Antigravity dalam detik (bawaan 5 dtk)",
		"ช่วงเวลาตรวจเช็กสถานะ Antigravity เป็นวินาที (ค่าเริ่มต้น 5 วินาที)",
		"Intervallo di controllo stato di Antigravity in secondi (predefinito: 5 s)",
		"Interwał sprawdzania stanu Antigravity w sekundach (domyślnie: 5 s)",
		"الفاصل الزمني بالثواني لفحص سلامة Antigravity (الافتراضي 5s)",
		"Інтервал опитування в секундах для перевірки стану Antigravity (за замовчуванням 5 с)",
		"מרווח בדיקה בשניות לבדיקות תקינות של Antigravity (ברירת מחדל 5 שניות)",
		"Selang tinjauan dalam saat untuk semakan kesihatan Antigravity (lalai 5 saat)",
	))
	ddnsHost := fs.String("ddns", os.Getenv("DDNS_HOST"), i18n.T20(
		"公网 DDNS 域名，用于生成扫码配对链接及外部直连",
		"公網 DDNS 網域，用於產生掃碼配對連結及外部直連",
		"Public DDNS hostname for pairing link and direct external access",
		"ペアリングリンクと外部直接アクセス用の公開 DDNS ホスト名",
		"Eşleştirme bağlantısı ve doğrudan dış erişim için genel DDNS alan adı",
		"Tên miền DDNS công khai cho liên kết ghép nối và truy cập trực tiếp bên ngoài",
		"페어링 링크 및 외부 직접 접속용 공개 DDNS 호스트명",
		"Domínio DDNS público para link de pareamento e acesso externo direto",
		"Публичный DDNS-домен для ссылки сопряжения и прямого внешнего доступа",
		"Nombre de host DDNS público para el enlace de vinculación y acceso externo directo",
		"Öffentlicher DDNS-Hostname für den Kopplungslink und direkten externen Zugriff",
		"Nom d'hôte DDNS public pour le lien d'appairage et l'accès externe direct",
		"Nama host DDNS publik untuk tautan pemasangan dan akses eksternal langsung",
		"ชื่อโฮสต์ DDNS สาธารณะสำหรับลิงก์จับคู่และการเชื่อมต่อตรงจากภายนอก",
		"Nome host DDNS pubblico per il link di associazione e l'accesso esterno diretto",
		"Publiczna nazwa hosta DDNS do linku parowania i bezpośredniego dostępu z zewnątrz",
		"اسم مضيف DDNS العام لرابط الإقران والوصول الخارجي المباشر",
		"Публічне доменне ім'я DDNS для посилання сполучення та прямого зовнішнього доступу",
		"שם מארח DDNS ציבורי לקישור צימוד וגישה חיצונית ישירה",
		"Nama hos DDNS awam untuk pautan pemadanan dan akses luaran terus",
	))
	trustLAN := fs.Bool("trust-lan", config.GetTrustLAN(), i18n.T20(
		"是否信任局域网访问（允许免配对直接使用，默认: 需配对码）",
		"是否信任區域網路存取（允許免配對直接使用，預設: 需配對碼）",
		"Trust LAN access without pairing code (default: false, pairing code required)",
		"ペアリングコードなしで LAN アクセスを信頼（既定: false、ペアリングコード必須）",
		"Eşleştirme kodu olmadan yerel ağ erişimine güven (varsayılan: false, eşleştirme kodu gerekir)",
		"Tin cậy truy cập LAN không cần mã ghép nối (mặc định: false, yêu cầu mã ghép nối)",
		"페어링 코드 없이 LAN 접속 신뢰 (기본값: false, 페어링 코드 필요)",
		"Confiar no acesso LAN sem código de pareamento (padrão: false, exige código)",
		"Доверять подключениям из локальной сети без кода сопряжения (по умолчанию: false, требуется код)",
		"Confiar en el acceso LAN sin código de vinculación (por defecto: false, requiere código)",
		"LAN-Zugriff ohne Kopplungscode vertrauen (Standard: false, Kopplungscode erforderlich)",
		"Faire confiance à l'accès LAN sans code d'appairage (par défaut : false, code requis)",
		"Percayai akses LAN tanpa kode pemasangan (bawaan: false, kode pemasangan diperlukan)",
		"เชื่อถือการเข้าถึงผ่าน LAN โดยไม่ต้องใช้รหัสจับคู่ (ค่าเริ่มต้น: false ต้องใช้รหัสจับคู่)",
		"Considera affidabile l'accesso LAN senza codice di associazione (predefinito: false, codice richiesto)",
		"Ufaj połączeniom w sieci LAN bez kodu parowania (domyślnie: false, wymagany kod parowania)",
		"الوثوق بالوصول عبر LAN بدون رمز إقران (الافتراضي: false، يتطلب رمز إقران)",
		"Довіряти доступу в LAN без коду сполучення (за замовчуванням: false, потрібен код сполучення)",
		"אמון בגישת LAN ללא קוד צימוד (ברירת מחדל: false, נדרש קוד צימוד)",
		"Percayai akses LAN tanpa kod pemadanan (lalai: false, kod pemadanan diperlukan)",
	))
	preventSleepDefault := !envDisabled("MGY_PREVENT_SLEEP") && !envDisabled("MULTIGRAVITY_PREVENT_SLEEP")
	preventSleep := fs.Bool("prevent-sleep", preventSleepDefault, i18n.T20(
		"仅在有活跃 Antigravity 任务时自动阻止宿主机空闲休眠（默认开启，MGY_PREVENT_SLEEP=0 可关闭）",
		"僅在有活躍 Antigravity 任務時自動阻止主機閒置休眠（預設開啟，MGY_PREVENT_SLEEP=0 可關閉）",
		"Prevent host idle sleep only while Antigravity sessions are running (default: true, env: MGY_PREVENT_SLEEP=0 to disable)",
		"アクティブな Antigravity セッション実行中のみホストのスリープを防止（既定: true、MGY_PREVENT_SLEEP=0 で無効化）",
		"Yalnızca aktif Antigravity oturumları çalışırken bilgisayarın uyku moduna geçmesini engelle (varsayılan: true, kapatmak için MGY_PREVENT_SLEEP=0)",
		"Chỉ ngăn máy chủ ngủ khi có tác vụ Antigravity đang chạy (mặc định: true, đặt MGY_PREVENT_SLEEP=0 để tắt)",
		"활성 Antigravity 세션 실행 중에만 호스트 절전 방지 (기본값: true, MGY_PREVENT_SLEEP=0으로 비활성화)",
		"Evitar suspensão do host apenas enquanto houver sessões Antigravity ativas (padrão: true, MGY_PREVENT_SLEEP=0 para desativar)",
		"Запрещать сон хоста только при активных задачах Antigravity (по умолчанию: true, MGY_PREVENT_SLEEP=0 — отключить)",
		"Evitar la suspensión del equipo solo mientras haya sesiones activas de Antigravity (por defecto: true, MGY_PREVENT_SLEEP=0 para desactivar)",
		"Ruhezustand des Hosts nur während aktiver Antigravity-Sitzungen verhindern (Standard: true, MGY_PREVENT_SLEEP=0 zum Deaktivieren)",
		"Empêcher la mise en veille de l'hôte uniquement pendant les sessions Antigravity actives (par défaut : true, MGY_PREVENT_SLEEP=0 pour désactiver)",
		"Cegah mode tidur host hanya saat sesi Antigravity aktif berjalan (bawaan: true, MGY_PREVENT_SLEEP=0 untuk menonaktifkan)",
		"ป้องกันเครื่องโฮสต์เข้าสู่โหมดพักเครื่องเฉพาะขณะมีเซสชัน Antigravity ทำงานอยู่ (ค่าเริ่มต้น: true ตั้ง MGY_PREVENT_SLEEP=0 เพื่อปิด)",
		"Impedisci la sospensione dell'host solo durante sessioni Antigravity attive (predefinito: true, MGY_PREVENT_SLEEP=0 per disattivare)",
		"Blokuj uśpienie hosta tylko podczas aktywnych sesji Antigravity (domyślnie: true, MGY_PREVENT_SLEEP=0 aby wyłączyć)",
		"منع سكون الجهاز المضيف فقط أثناء تشغيل جلسات Antigravity (الافتراضي: true، المتغير: MGY_PREVENT_SLEEP=0 للتعطيل)",
		"Запобігати переходу хоста в режим сну лише під час активних сесій Antigravity (за замовчуванням: true, env: MGY_PREVENT_SLEEP=0 щоб вимкнути)",
		"מניעת שינה של המארח רק בזמן שסשנים של Antigravity פעילים (ברירת מחדל: true, env: MGY_PREVENT_SLEEP=0 להשבתה)",
		"Halang mod tidur hos hanya semasa sesi Antigravity sedang berjalan (lalai: true, env: MGY_PREVENT_SLEEP=0 untuk melumpuhkan)",
	))
	langFlag := fs.String("lang", "", i18n.T20(
		"界面与终端语言 (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th/it/pl/ar/uk/he/ms，默认自适应系统)",
		"介面與終端機語言 (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th/it/pl/ar/uk/he/ms，預設自動偵測系統)",
		"Interface and terminal language (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th/it/pl/ar/uk/he/ms, defaults to system locale)",
		"表示およびターミナル言語 (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th/it/pl/ar/uk/he/ms、既定はシステムロケール自動検出)",
		"Arayüz ve terminal dili (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th/it/pl/ar/uk/he/ms, varsayılan olarak sistem dilini kullanır)",
		"Ngôn ngữ giao diện và terminal (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th/it/pl/ar/uk/he/ms, mặc định theo hệ thống)",
		"인터페이스 및 터미널 언어 (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th/it/pl/ar/uk/he/ms, 기본값: 시스템 로케일)",
		"Idioma da interface e do terminal (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th/it/pl/ar/uk/he/ms, padrão: idioma do sistema)",
		"Язык интерфейса и терминала (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th/it/pl/ar/uk/he/ms, по умолчанию язык системы)",
		"Idioma de la interfaz y el terminal (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th/it/pl/ar/uk/he/ms, por defecto el del sistema)",
		"Sprache für Oberfläche und Terminal (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th/it/pl/ar/uk/he/ms, Standard: Systemsprache)",
		"Langue de l'interface et du terminal (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th/it/pl/ar/uk/he/ms, par défaut : langue du système)",
		"Bahasa antarmuka dan terminal (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th/it/pl/ar/uk/he/ms, bawaan: bahasa sistem)",
		"ภาษาอินเทอร์เฟซและเทอร์มินัล (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th/it/pl/ar/uk/he/ms ค่าเริ่มต้นตามภาษาของระบบ)",
		"Lingua di interfaccia e terminale (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th/it/pl/ar/uk/he/ms, predefinita: lingua di sistema)",
		"Język interfejsu i terminala (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th/it/pl/ar/uk/he/ms, domyślnie: język systemu)",
		"لغة الواجهة والطرفية (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th/it/pl/ar/uk/he/ms، الافتراضي حسب لغة النظام)",
		"Мова інтерфейсу та термінала (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th/it/pl/ar/uk/he/ms, за замовчуванням системна)",
		"שפת הממשק והמסוף (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th/it/pl/ar/uk/he/ms, ברירת מחדל לפי שפת המערכת)",
		"Bahasa antara muka dan terminal (zh/zh-Hant/en/ja/tr/vi/ko/pt-BR/ru/es/de/fr/id/th/it/pl/ar/uk/he/ms, lalai mengikut bahasa sistem)",
	))
	logFileFlag := fs.String("log-file", firstNonEmptyEnv("MULTIGRAVITY_LOG_FILE", "MGY_LOG_FILE"), i18n.T20(
		"将运行日志追加写入指定文件（自动按 10MB 轮转，适合后台服务模式）",
		"將執行日誌附加寫入指定檔案（自動按 10MB 輪替，適合背景服務模式）",
		"Append runtime logs to the specified file with automatic 10MB rotation (ideal for background service mode)",
		"実行ログを指定ファイルに追記し 10MB ごとに自動ローテーション（バックグラウンドサービス向け）",
		"Çalışma günlüklerini otomatik 10MB döndürme ile belirtilen dosyaya ekle (arka plan servis modu için idealdir)",
		"Ghi thêm nhật ký chạy vào tệp chỉ định với tự động xoay vòng 10MB (phù hợp chế độ dịch vụ nền)",
		"실행 로그를 지정 파일에 추가 기록하고 10MB마다 자동 로테이션 (백그라운드 서비스 모드에 적합)",
		"Acrescenta logs de execução ao arquivo especificado com rotação automática de 10MB (ideal para serviço em segundo plano)",
		"Дописывать логи работы в указанный файл с авторотацией по 10 МБ (удобно для фонового сервиса)",
		"Agregar los registros de ejecución al archivo indicado con rotación automática cada 10 MB (ideal para modo servicio)",
		"Laufzeit-Logs mit automatischer 10-MB-Rotation an die angegebene Datei anhängen (ideal für Hintergrunddienste)",
		"Ajouter les journaux d'exécution au fichier indiqué avec rotation automatique à 10 Mo (idéal en mode service)",
		"Tambahkan log runtime ke file yang ditentukan dengan rotasi otomatis 10MB (cocok untuk mode layanan latar belakang)",
		"เขียนบันทึกการทำงานต่อท้ายไฟล์ที่ระบุพร้อมหมุนเวียนอัตโนมัติทุก 10MB (เหมาะสำหรับโหมดบริการพื้นหลัง)",
		"Accoda i log di esecuzione al file indicato con rotazione automatica a 10 MB (ideale per la modalità servizio)",
		"Dopisz logi działania do wskazanego pliku z automatyczną rotacją co 10 MB (idealne dla usługi w tle)",
		"إلحاق سجلات التشغيل بالملف المحدد مع تدوير تلقائي كل 10MB (مثالي لوضع الخدمة في الخلفية)",
		"Дописувати журнал роботи у вказаний файл з авторотацією по 10 МБ (ідеально для фонової служби)",
		"הוספת יומני ריצה לקובץ שצוין עם רוטציה אוטומטית כל 10MB (אידיאלי למצב שירות רקע)",
		"Tambah log masa jalan ke fail yang ditentukan dengan putaran automatik 10MB (sesuai untuk mod perkhidmatan latar belakang)",
	))
	cliFlag := fs.Bool("cli", config.GetAutoStartCLI(), i18n.T20(
		"自动托管启动 Antigravity CLI (agy --csrf_token=<随机UUID> remote-control serve)，环境变量: MGY_AUTO_START_CLI=1",
		"自動託管啟動 Antigravity CLI (agy --csrf_token=<隨機UUID> remote-control serve)，環境變數: MGY_AUTO_START_CLI=1",
		"Automatically launch and supervise Antigravity CLI (agy --csrf_token=<random-uuid> remote-control serve), env: MGY_AUTO_START_CLI=1",
		"Antigravity CLI (agy --csrf_token=<ランダムUUID> remote-control serve) を自動起動・管理、環境変数: MGY_AUTO_START_CLI=1",
		"Antigravity CLI'yi otomatik başlat ve yönet (agy --csrf_token=<rastgele-uuid> remote-control serve, ortam değişkeni: MGY_AUTO_START_CLI=1)",
		"Tự động khởi chạy và giám sát Antigravity CLI (agy --csrf_token=<random-uuid> remote-control serve), env: MGY_AUTO_START_CLI=1",
		"Antigravity CLI 자동 실행 및 관리 (agy --csrf_token=<랜덤UUID> remote-control serve), env: MGY_AUTO_START_CLI=1",
		"Iniciar e supervisionar automaticamente o Antigravity CLI (agy --csrf_token=<uuid-aleatorio> remote-control serve), env: MGY_AUTO_START_CLI=1",
		"Автоматически запускать и контролировать Antigravity CLI (agy --csrf_token=<случайный-UUID> remote-control serve), env: MGY_AUTO_START_CLI=1",
		"Iniciar y supervisar automáticamente Antigravity CLI (agy --csrf_token=<UUID-aleatorio> remote-control serve), env: MGY_AUTO_START_CLI=1",
		"Antigravity CLI automatisch starten und überwachen (agy --csrf_token=<zufällige-UUID> remote-control serve), Env: MGY_AUTO_START_CLI=1",
		"Lancer et superviser automatiquement Antigravity CLI (agy --csrf_token=<uuid-aléatoire> remote-control serve), env : MGY_AUTO_START_CLI=1",
		"Luncurkan dan awasi Antigravity CLI secara otomatis (agy --csrf_token=<uuid-acak> remote-control serve), env: MGY_AUTO_START_CLI=1",
		"เปิดและดูแล Antigravity CLI อัตโนมัติ (agy --csrf_token=<random-uuid> remote-control serve), env: MGY_AUTO_START_CLI=1",
		"Avvia e supervisiona automaticamente Antigravity CLI (agy --csrf_token=<uuid-casuale> remote-control serve), env: MGY_AUTO_START_CLI=1",
		"Automatycznie uruchamiaj i nadzoruj Antigravity CLI (agy --csrf_token=<losowe-uuid> remote-control serve), env: MGY_AUTO_START_CLI=1",
		"تشغيل ومراقبة Antigravity CLI تلقائياً (agy --csrf_token=<random-uuid> remote-control serve)، المتغير: MGY_AUTO_START_CLI=1",
		"Автоматично запускати й контролювати Antigravity CLI (agy --csrf_token=<випадковий-UUID> remote-control serve), env: MGY_AUTO_START_CLI=1",
		"הפעלה ופיקוח אוטומטיים על Antigravity CLI (agy --csrf_token=<random-uuid> remote-control serve), env: MGY_AUTO_START_CLI=1",
		"Lancar dan pantau Antigravity CLI secara automatik (agy --csrf_token=<uuid-rawak> remote-control serve), env: MGY_AUTO_START_CLI=1",
	))
	dualFlag := fs.Bool("dual", config.GetDualUpstream(), i18n.T20(
		"单机同时连接 Antigravity 桌面客户端与 CLI (agy)，会话自动聚合且 CLI 带 [CLI] 前缀，环境变量: MGY_DUAL_UPSTREAM=1",
		"單機同時連線 Antigravity 桌面用戶端與 CLI (agy)，對話自動聚合且 CLI 帶 [CLI] 前綴，環境變數: MGY_DUAL_UPSTREAM=1",
		"Connect to both Antigravity Desktop and CLI (agy) simultaneously on one machine (CLI sessions prefixed with [CLI]), env: MGY_DUAL_UPSTREAM=1",
		"1台で Antigravity デスクトップと CLI (agy) に同時接続（CLI 側は [CLI] 接頭辞付き）、環境変数: MGY_DUAL_UPSTREAM=1",
		"Aynı makinede hem Antigravity Masaüstü hem CLI (agy) bağlan ([CLI] öneki ile), ortam: MGY_DUAL_UPSTREAM=1",
		"Kết nối đồng thời Antigravity Desktop và CLI (agy) trên cùng một máy (phiên CLI có tiền tố [CLI]), env: MGY_DUAL_UPSTREAM=1",
		"한 기기에서 Antigravity 데스크톱과 CLI (agy)에 동시 연결 (CLI 세션에 [CLI] 접두사 표시), env: MGY_DUAL_UPSTREAM=1",
		"Conectar simultaneamente ao Antigravity Desktop e CLI (agy) na mesma máquina (sessões CLI com prefixo [CLI]), env: MGY_DUAL_UPSTREAM=1",
		"Одновременное подключение к Antigravity Desktop и CLI (agy) на одном ПК (сессии CLI с префиксом [CLI]), env: MGY_DUAL_UPSTREAM=1",
		"Conectar simultáneamente a Antigravity Desktop y CLI (agy) en un mismo equipo (sesiones CLI con prefijo [CLI]), env: MGY_DUAL_UPSTREAM=1",
		"Gleichzeitig mit Antigravity Desktop und CLI (agy) auf einem Rechner verbinden (CLI mit Präfix [CLI]), Env: MGY_DUAL_UPSTREAM=1",
		"Connecter simultanément Antigravity Desktop et CLI (agy) sur la même machine (sessions CLI préfixées [CLI]), env : MGY_DUAL_UPSTREAM=1",
		"Hubungkan Antigravity Desktop dan CLI (agy) secara bersamaan di satu mesin (sesi CLI berawalan [CLI]), env: MGY_DUAL_UPSTREAM=1",
		"เชื่อมต่อทั้ง Antigravity Desktop และ CLI (agy) พร้อมกันในเครื่องเดียว (เซสชัน CLI มีคำนำหน้า [CLI]), env: MGY_DUAL_UPSTREAM=1",
		"Connetti contemporaneamente Antigravity Desktop e CLI (agy) sulla stessa macchina (sessioni CLI con prefisso [CLI]), env: MGY_DUAL_UPSTREAM=1",
		"Połącz jednocześnie z Antigravity Desktop i CLI (agy) na jednej maszynie (sesje CLI z prefiksem [CLI]), env: MGY_DUAL_UPSTREAM=1",
		"الاتصال بكل من Antigravity Desktop وCLI (agy) في آن واحد على نفس الجهاز (تُسبق جلسات CLI بـ [CLI])، المتغير: MGY_DUAL_UPSTREAM=1",
		"Одночасно підключатися до Antigravity Desktop і CLI (agy) на одному пристрої (сесії CLI з префіксом [CLI]), env: MGY_DUAL_UPSTREAM=1",
		"התחברות במקביל ל-Antigravity Desktop ול-CLI (agy) באותו מחשב (סשנים של CLI עם קידומת [CLI]), env: MGY_DUAL_UPSTREAM=1",
		"Sambung ke Antigravity Desktop dan CLI (agy) serentak pada satu komputer (sesi CLI berawalan [CLI]), env: MGY_DUAL_UPSTREAM=1",
	))

	// Hub / Node cluster flags
	defaultHeadless := os.Getenv("MGY_HUB_HEADLESS") == "1" || strings.EqualFold(os.Getenv("MGY_HUB_HEADLESS"), "true")
	defaultDiscPort := hub.DefaultDiscoveryPort
	if v := strings.TrimSpace(os.Getenv("MGY_HUB_DISCOVERY_PORT")); v != "" {
		if dp, err := strconv.Atoi(v); err == nil && dp > 0 {
			defaultDiscPort = dp
		}
	}
	hubHeadless := fs.Bool("headless", defaultHeadless, i18n.T20(
		"无头 Hub 模式（不依赖本机 Antigravity 实例，适合 NAS/服务器）",
		"無頭 Hub 模式（不依賴本機 Antigravity 實例，適合 NAS/伺服器）",
		"Headless Hub mode (no local Antigravity LS required, ideal for NAS/server)",
		"ヘッドレス Hub モード（ローカル Antigravity 不要、NAS/サーバー向け）",
		"Headless Hub modu (yerel Antigravity örneği gerektirmez, NAS/sunucu için idealdir)",
		"Chế độ Hub không giao diện (không cần Antigravity cục bộ, phù hợp NAS/máy chủ)",
		"헤드리스 Hub 모드 (로컬 Antigravity 불필요, NAS/서버에 적합)",
		"Modo Hub headless (não requer Antigravity local, ideal para NAS/servidor)",
		"Режим Headless Hub (не требует локального Antigravity, подходит для NAS и серверов)",
		"Modo Hub headless (no requiere Antigravity local, ideal para NAS/servidor)",
		"Headless-Hub-Modus (kein lokales Antigravity erforderlich, ideal für NAS/Server)",
		"Mode Hub sans interface (sans Antigravity local requis, idéal pour NAS/serveur)",
		"Mode Hub headless (tanpa Antigravity lokal, cocok untuk NAS/server)",
		"โหมด Hub ไร้หน้าจอ (ไม่ต้องมี Antigravity บนเครื่อง เหมาะสำหรับ NAS/เซิร์ฟเวอร์)",
		"Modalità Hub headless (non richiede un'istanza locale di Antigravity, ideale per NAS/server)",
		"Tryb Hub headless (nie wymaga lokalnej instancji Antigravity, idealny dla NAS/serwera)",
		"وضع Hub بدون واجهة (لا يتطلب Antigravity LS محلياً، مثالي لـ NAS أو الخادم)",
		"Режим Headless Hub (не потребує локального Antigravity LS, ідеально для NAS/сервера)",
		"מצב Hub ללא ממשק (ללא צורך ב-Antigravity LS מקומי, אידיאלי ל-NAS/שרת)",
		"Mod Hub headless (tidak memerlukan Antigravity LS tempatan, sesuai untuk NAS/pelayan)",
	))
	hubNameFlag := fs.String("name", firstNonEmptyEnv("MGY_NODE_NAME", "MGY_HUB_NAME"), i18n.T20(
		"Hub 或节点显示名称（用于会话/项目 [名称] 前缀）",
		"Hub 或節點顯示名稱（用於對話/專案 [名稱] 前綴）",
		"Hub or Node display name (used as [name] prefix in sessions/projects)",
		"Hub またはノードの表示名（セッション/プロジェクトの [名前] プレフィックスに使用）",
		"Hub veya düğüm görünen adı (oturum/proje [ad] öneki olarak kullanılır)",
		"Tên hiển thị của Hub hoặc node (dùng làm tiền tố [tên] cho phiên/dự án)",
		"Hub 또는 노드 표시 이름 (세션/프로젝트의 [이름] 접두사로 사용)",
		"Nome de exibição do Hub ou nó (usado como prefixo [nome] em sessões/projetos)",
		"Отображаемое имя Hub или узла (префикс [имя] для чатов и проектов)",
		"Nombre visible del Hub o nodo (usado como prefijo [nombre] en chats/proyectos)",
		"Anzeigename für Hub oder Node (wird als [Name]-Präfix in Chats/Projekten genutzt)",
		"Nom d'affichage du Hub ou du nœud (utilisé comme préfixe [nom] dans les sessions/projets)",
		"Nama tampilan Hub atau Node (digunakan sebagai awalan [nama] pada sesi/proyek)",
		"ชื่อที่แสดงของ Hub หรือโหนด (ใช้เป็นคำนำหน้า [ชื่อ] ในเซสชันและโปรเจกต์)",
		"Nome visualizzato dell'Hub o del nodo (usato come prefisso [nome] in sessioni/progetti)",
		"Wyświetlana nazwa Huba lub węzła (używana jako prefiks [nazwa] w sesjach/projektach)",
		"اسم العرض لـ Hub أو Node (يُستخدم كبادئة [name] في الجلسات/المشاريع)",
		"Відображувана назва Hub або вузла (використовується як префікс [назва] у сесіях/проєктах)",
		"שם תצוגה של Hub או צומת (משמש כקידומת [שם] בסשנים/פרויקטים)",
		"Nama paparan Hub atau Nod (digunakan sebagai awalan [nama] dalam sesi/projek)",
	))
	hubSecretFlag := fs.String("secret", os.Getenv("MGY_HUB_SECRET"), i18n.T20(
		"Hub 集群共享密钥（局域网同密钥节点自动免密加入）",
		"Hub 叢集共享金鑰（區域網路同金鑰節點自動免密加入）",
		"Shared Hub cluster secret for zero-touch LAN auto-join",
		"LAN 自動参加用の Hub クラスター共有シークレット",
		"Yerel ağda otomatik katılım için paylaşılan Hub küme gizli anahtarı",
		"Khóa bí mật chung cụm Hub để các node LAN tự động tham gia",
		"LAN 자동 참여용 Hub 클러스터 공유 시크릿",
		"Segredo compartilhado do cluster Hub para entrada automática na LAN",
		"Общий секрет кластера Hub для автоподключения узлов в локальной сети",
		"Clave compartida del clúster Hub para unión automática en la LAN",
		"Gemeinsames Hub-Cluster-Secret für automatisches LAN-Beitreten",
		"Secret partagé du cluster Hub pour l'adhésion automatique sur le LAN",
		"Kunci rahasia klaster Hub bersama untuk bergabung otomatis di LAN",
		"รหัสลับคลัสเตอร์ Hub ร่วมกันเพื่อให้โหนดใน LAN เข้าร่วมอัตโนมัติ",
		"Segreto condiviso del cluster Hub per l'adesione automatica sulla LAN",
		"Wspólny sekret klastra Hub do automatycznego dołączania w sieci LAN",
		"سر مجموعة Hub المشترك للانضمام التلقائي عبر LAN بدون إعداد يدوي",
		"Спільний секрет кластера Hub для автоматичного приєднання вузлів у LAN",
		"סוד אשכול Hub משותף להצטרפות אוטומטית ב-LAN ללא הגדרה ידנית",
		"Rahsia kluster Hub kongsi untuk penyertaan automatik LAN tanpa sentuhan",
	))
	hubNodesFlag := fs.String("nodes", os.Getenv("MGY_HUB_NODES"), i18n.T20(
		"逗号分隔静态节点列表，如 M1=http://192.168.50.12:58900",
		"逗號分隔靜態節點清單，如 M1=http://192.168.50.12:58900",
		"Comma-separated static LAN nodes, e.g. M1=http://192.168.50.12:58900",
		"カンマ区切りの静的 LAN ノード一覧（例: M1=http://192.168.50.12:58900）",
		"Virgülle ayrılmış statik yerel ağ düğümleri, örn. M1=http://192.168.50.12:58900",
		"Danh sách node LAN tĩnh cách nhau bằng dấu phẩy, vd. M1=http://192.168.50.12:58900",
		"쉼표로 구분된 정적 LAN 노드 목록 (예: M1=http://192.168.50.12:58900)",
		"Lista de nós LAN estáticos separados por vírgula, ex.: M1=http://192.168.50.12:58900",
		"Список статических LAN-узлов через запятую, например M1=http://192.168.50.12:58900",
		"Lista de nodos LAN estáticos separados por comas, ej. M1=http://192.168.50.12:58900",
		"Kommagetrennte statische LAN-Nodes, z. B. M1=http://192.168.50.12:58900",
		"Liste de nœuds LAN statiques séparés par des virgules, ex. M1=http://192.168.50.12:58900",
		"Daftar node LAN statis dipisahkan koma, mis. M1=http://192.168.50.12:58900",
		"รายการโหนด LAN แบบคงที่คั่นด้วยจุลภาค เช่น M1=http://192.168.50.12:58900",
		"Elenco di nodi LAN statici separati da virgola, es. M1=http://192.168.50.12:58900",
		"Lista statycznych węzłów LAN rozdzielona przecinkami, np. M1=http://192.168.50.12:58900",
		"عقد LAN ثابتة مفصولة بفواصل، مثل M1=http://192.168.50.12:58900",
		"Статичні вузли LAN через кому, напр. M1=http://192.168.50.12:58900",
		"צמתי LAN סטטיים מופרדים בפסיק, למשל M1=http://192.168.50.12:58900",
		"Nod LAN statik dipisahkan koma, cth. M1=http://192.168.50.12:58900",
	))
	hubURLFlag := fs.String("hub", os.Getenv("MGY_HUB_URL"), i18n.T20(
		"目标 Hub 局域网地址，如 http://192.168.50.10:58900",
		"目標 Hub 區域網路位址，如 http://192.168.50.10:58900",
		"Target Hub LAN URL, e.g. http://192.168.50.10:58900",
		"接続先 Hub の LAN URL（例: http://192.168.50.10:58900）",
		"Hedef Hub yerel ağ adresi, örn. http://192.168.50.10:58900",
		"URL LAN của Hub đích, vd. http://192.168.50.10:58900",
		"대상 Hub LAN URL (예: http://192.168.50.10:58900)",
		"URL LAN do Hub de destino, ex.: http://192.168.50.10:58900",
		"Локальный URL целевого Hub, например http://192.168.50.10:58900",
		"URL LAN del Hub de destino, ej. http://192.168.50.10:58900",
		"LAN-URL des Ziel-Hubs, z. B. http://192.168.50.10:58900",
		"URL LAN du Hub cible, ex. http://192.168.50.10:58900",
		"URL LAN Hub tujuan, mis. http://192.168.50.10:58900",
		"URL LAN ของ Hub ปลายทาง เช่น http://192.168.50.10:58900",
		"URL LAN dell'Hub di destinazione, es. http://192.168.50.10:58900",
		"Adres URL LAN docelowego Huba, np. http://192.168.50.10:58900",
		"رابط LAN الخاص بـ Hub المستهدف، مثل http://192.168.50.10:58900",
		"LAN-адреса цільового Hub, напр. http://192.168.50.10:58900",
		"כתובת LAN של Hub היעד, למשל http://192.168.50.10:58900",
		"URL LAN Hub sasaran, cth. http://192.168.50.10:58900",
	))
	hubCodeFlag := fs.String("code", os.Getenv("MGY_HUB_CODE"), i18n.T20(
		"加入 Hub 的 6 位加入码",
		"加入 Hub 的 6 位加入碼",
		"6-char Hub join code",
		"Hub 参加用の 6 文字参加コード",
		"Hub'a katılmak için 6 karakterli katılım kodu",
		"Mã tham gia Hub gồm 6 ký tự",
		"Hub 참여용 6자리 참여 코드",
		"Código de 6 caracteres para entrar no Hub",
		"6-значный код подключения к Hub",
		"Código de 6 caracteres para unirse al Hub",
		"6-stelliger Hub-Beitrittscode",
		"Code d'adhésion Hub à 6 caractères",
		"Kode gabung Hub 6 karakter",
		"รหัสเข้าร่วม Hub 6 หลัก",
		"Codice di adesione Hub di 6 caratteri",
		"6-znakowy kod dołączenia do Huba",
		"رمز انضمام Hub المكون من 6 أحرف",
		"6-символьний код приєднання до Hub",
		"קוד הצטרפות בן 6 תווים ל-Hub",
		"Kod penyertaan Hub 6 aksara",
	))
	discPortFlag := fs.Int("discovery-port", defaultDiscPort, i18n.T20(
		"局域网 UDP 发现端口（默认 58901）",
		"區域網路 UDP 探索連接埠（預設 58901）",
		"LAN UDP discovery port (default 58901)",
		"LAN UDP 自動検出ポート（既定 58901）",
		"Yerel ağ UDP keşif portu (varsayılan 58901)",
		"Cổng phát hiện UDP LAN (mặc định 58901)",
		"LAN UDP 검색 포트 (기본값 58901)",
		"Porta UDP de descoberta na LAN (padrão 58901)",
		"UDP-порт обнаружения в локальной сети (по умолчанию 58901)",
		"Puerto UDP de descubrimiento en LAN (por defecto 58901)",
		"LAN-UDP-Erkennungsport (Standard 58901)",
		"Port de découverte UDP sur le LAN (par défaut : 58901)",
		"Port penemuan UDP LAN (bawaan 58901)",
		"พอร์ตค้นหาผ่าน UDP ใน LAN (ค่าเริ่มต้น 58901)",
		"Porta di rilevamento UDP sulla LAN (predefinita: 58901)",
		"Port wykrywania UDP w sieci LAN (domyślnie: 58901)",
		"منفذ اكتشاف UDP عبر LAN (الافتراضي 58901)",
		"Порт виявлення UDP у LAN (за замовчуванням 58901)",
		"פורט גילוי UDP ב-LAN (ברירת מחדל 58901)",
		"Port penemuan UDP LAN (lalai 58901)",
	))
	noDiscFlag := fs.Bool("no-discovery", false, i18n.T20(
		"关闭局域网 UDP 自动发现",
		"關閉區域網路 UDP 自動探索",
		"Disable LAN UDP auto-discovery",
		"LAN UDP 自動検出を無効化",
		"Yerel ağ UDP otomatik keşfini kapat",
		"Tắt tự động phát hiện UDP trên LAN",
		"LAN UDP 자동 검색 비활성화",
		"Desativar descoberta automática UDP na LAN",
		"Отключить автообнаружение по UDP в локальной сети",
		"Desactivar el autodescubrimiento UDP en LAN",
		"Automatische LAN-UDP-Erkennung deaktivieren",
		"Désactiver la découverte automatique UDP sur le LAN",
		"Nonaktifkan penemuan otomatis UDP LAN",
		"ปิดการค้นหาอัตโนมัติผ่าน UDP ใน LAN",
		"Disattiva il rilevamento automatico UDP sulla LAN",
		"Wyłącz automatyczne wykrywanie UDP w sieci LAN",
		"تعطيل الاكتشاف التلقائي لـ UDP عبر LAN",
		"Вимкнути автовиявлення UDP у LAN",
		"השבתת גילוי אוטומטי של UDP ב-LAN",
		"Lumpuhkan penemuan automatik UDP LAN",
	))
	_ = fs.Parse(args)

	hubCfg := hubLaunchConfig{
		Mode:             mode,
		Headless:         mode == modeHub && *hubHeadless,
		HubName:          strings.TrimSpace(*hubNameFlag),
		NodeName:         strings.TrimSpace(*hubNameFlag),
		Secret:           strings.TrimSpace(*hubSecretFlag),
		JoinCode:         strings.TrimSpace(*hubCodeFlag),
		HubURL:           strings.TrimSpace(*hubURLFlag),
		DiscoveryPort:    *discPortFlag,
		DisableDiscovery: *noDiscFlag,
	}
	if strings.TrimSpace(*hubNodesFlag) != "" {
		hubCfg.StaticNodes = append(hubCfg.StaticNodes, strings.TrimSpace(*hubNodesFlag))
	}
	// If standalone mgy is explicitly launched with -hub / -code, enable node agent cleanly.
	if hubCfg.Mode == modeStandalone && (hubCfg.HubURL != "" || hubCfg.JoinCode != "") {
		hubCfg.Mode = modeNode
	}

	if *langFlag != "" {
		i18n.SetLang(*langFlag)
	}

	qrExplicitlySet := false
	cliExplicitlySet := false
	portExplicitlySet := false
	nameExplicitlySet := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "qr":
			qrExplicitlySet = true
		case "cli":
			cliExplicitlySet = true
		case "port":
			portExplicitlySet = true
		case "name":
			nameExplicitlySet = true
		}
	})
	dualActive := *dualFlag && !hubCfg.Headless
	if *dualFlag && hubCfg.Headless {
		slog.Warn("[DualUpstream] -dual is ignored in -headless Hub mode (no local Antigravity Desktop or CLI)")
	}
	if config.StrictAntigravityDataDirEnabled() {
		if *cliFlag {
			slog.Warn("[Profile] ⚠️  Ignoring -cli / MGY_AUTO_START_CLI under strict --profile / --antigravity-data-dir isolation so unscoped ~/.gemini/antigravity-cli is not spawned")
			*cliFlag = false
			cliExplicitlySet = false
		}
		if dualActive {
			slog.Warn("[Profile] ⚠️  Ignoring -dual under strict --profile / --antigravity-data-dir isolation")
			dualActive = false
		}
	}
	if cliExplicitlySet && *cliFlag && !dualActive && firstNonEmptyEnv("MGY_PREFER_TARGET", "MULTIGRAVITY_PREFER_TARGET") == "" {
		_ = os.Setenv("MGY_PREFER_TARGET", "cli")
	}
	if envQR := os.Getenv("MULTIGRAVITY_QR"); envQR != "" && !qrExplicitlySet {
		if envQR == "1" || strings.ToLower(envQR) == "true" || strings.ToLower(envQR) == "yes" {
			*printQR = true
			qrExplicitlySet = true
		} else if envQR == "0" || strings.ToLower(envQR) == "false" || strings.ToLower(envQR) == "no" {
			*printQR = false
			qrExplicitlySet = true
		}
	}

	return gatewayServerFlags{
		host:              host,
		port:              port,
		enableIPv6:        enableIPv6,
		tlsCertFlag:       tlsCertFlag,
		tlsKeyFlag:        tlsKeyFlag,
		tlsPortFlag:       tlsPortFlag,
		printQR:           printQR,
		pollSec:           pollSec,
		ddnsHost:          ddnsHost,
		trustLAN:          trustLAN,
		preventSleep:      preventSleep,
		langFlag:          langFlag,
		logFileFlag:       logFileFlag,
		cliFlag:           cliFlag,
		dualFlag:          dualFlag,
		hubCfg:            hubCfg,
		qrExplicitlySet:   qrExplicitlySet,
		cliExplicitlySet:  cliExplicitlySet,
		portExplicitlySet: portExplicitlySet,
		nameExplicitlySet: nameExplicitlySet,
		dualActive:        dualActive,
	}
}
