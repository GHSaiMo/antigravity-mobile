package proxy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
)

// injectDesktopAppConfigLocale sets "locale" inside the upstream `window.__APP_CONFIG__ = {...}`
// JSON payload so that once Antigravity enables its native enable-i18n flag, Desktop Web aligns
// with Multigravity's selected language automatically (without ever touching devMode).
func injectDesktopAppConfigLocale(htmlStr, locale string) string {
	if locale == "" {
		return htmlStr
	}
	const marker = "window.__APP_CONFIG__"
	searchFrom := 0
	for searchFrom < len(htmlStr) {
		rel := strings.Index(htmlStr[searchFrom:], marker)
		if rel < 0 {
			return htmlStr
		}
		pos := searchFrom + rel + len(marker)
		searchFrom = pos

		for pos < len(htmlStr) && (htmlStr[pos] == ' ' || htmlStr[pos] == '\t' || htmlStr[pos] == '\r' || htmlStr[pos] == '\n') {
			pos++
		}
		if pos >= len(htmlStr) || htmlStr[pos] != '=' {
			continue
		}
		pos++
		for pos < len(htmlStr) && (htmlStr[pos] == ' ' || htmlStr[pos] == '\t' || htmlStr[pos] == '\r' || htmlStr[pos] == '\n') {
			pos++
		}
		if pos >= len(htmlStr) || htmlStr[pos] != '{' {
			continue
		}

		dec := json.NewDecoder(strings.NewReader(htmlStr[pos:]))
		var cfg map[string]json.RawMessage
		if err := dec.Decode(&cfg); err != nil || cfg == nil {
			continue
		}
		objLen := int(dec.InputOffset())
		if objLen <= 0 || pos+objLen > len(htmlStr) {
			continue
		}
		cfg["locale"] = json.RawMessage(marshalSafeInlineJSString(locale))
		encoded, err := json.Marshal(cfg)
		if err != nil {
			return htmlStr
		}
		return htmlStr[:pos] + string(encoded) + htmlStr[pos+objLen:]
	}
	return htmlStr
}

// DesktopWaitingCopy holds localized UI copy for the desktop workbench waiting screen
// (shared by Direct LAN HandleDesktopIndex and E2EE Relay Shell in cmd/gateway).
type DesktopWaitingCopy struct {
	HTMLLang           string
	Title              string
	Badge              string
	BadgeOffline       string
	Heading            string
	Desc               string
	StartDesktop       string
	StartCLI           string
	Starting           string
	StartingCLI        string
	WaitingReady       string
	LaunchFailed       string
	GatewayLost        string
	Retry              string
	AccessDeniedHint   string
	CLIMissingCSRFHint string
}

// DesktopWaitingCopyFor returns 20-language localized strings for the calm waiting state
// displayed when the gateway is online but Antigravity (language_server) is not running yet.
func DesktopWaitingCopyFor(lang string) DesktopWaitingCopy {
	norm := i18n.NormalizeLang(lang)
	if norm == "" {
		norm = i18n.LangEn
	}
	var c DesktopWaitingCopy
	switch norm {
	case i18n.LangZh:
		c = DesktopWaitingCopy{
			HTMLLang:     "zh-CN",
			Title:        "Multigravity 启动中...",
			Badge:        "网关已在线",
			BadgeOffline: "网关暂未在线",
			Heading:      "等待 Antigravity 启动",
			Desc:         "网关已在线，但电脑端 Antigravity（language_server）尚未启动。启动后将自动载入工作台。",
			StartDesktop: "启动电脑端 Antigravity",
			StartCLI:     "启动电脑端 Antigravity CLI",
			Starting:     "正在启动电脑端 Antigravity...",
			StartingCLI:  "正在唤醒电脑端 Antigravity CLI...",
			WaitingReady: "已启动，等待服务就绪...",
			LaunchFailed: "启动电脑端 Antigravity 失败，请检查电脑状态后重试",
			GatewayLost:  "暂时无法连接到网关，请确认电脑端 mgy 正在运行后重试。",
			Retry:        "重试",
		}
	case i18n.LangZhHant:
		c = DesktopWaitingCopy{
			HTMLLang:     "zh-Hant",
			Title:        "Multigravity 啟動中...",
			Badge:        "閘道已在線",
			BadgeOffline: "閘道暫未上線",
			Heading:      "等待 Antigravity 啟動",
			Desc:         "閘道已在線，但電腦端 Antigravity（language_server）尚未啟動。啟動後將自動載入工作台。",
			StartDesktop: "啟動電腦端 Antigravity",
			StartCLI:     "啟動電腦端 Antigravity CLI",
			Starting:     "正在啟動電腦端 Antigravity...",
			StartingCLI:  "正在喚醒電腦端 Antigravity CLI...",
			WaitingReady: "已啟動，等待服務就緒...",
			LaunchFailed: "啟動電腦端 Antigravity 失敗，請檢查電腦狀態後重試",
			GatewayLost:  "暫時無法連線至閘道，請確認電腦端 mgy 正在執行後重試。",
			Retry:        "重試",
		}
	case i18n.LangJa:
		c = DesktopWaitingCopy{
			HTMLLang:     "ja",
			Title:        "Multigravity を起動中...",
			Badge:        "ゲートウェイ接続済み",
			BadgeOffline: "ゲートウェイオフライン",
			Heading:      "Antigravity の起動を待機中",
			Desc:         "ゲートウェイはオンラインですが、Antigravity（language_server）はまだ起動していません。起動後にワークベンチを自動で読み込みます。",
			StartDesktop: "PC側 Antigravity を起動",
			StartCLI:     "PC側 Antigravity CLI を起動",
			Starting:     "PC側 Antigravity を起動中...",
			StartingCLI:  "PC側 Antigravity CLI を起動中...",
			WaitingReady: "起動済み・サービスの準備を待機中...",
			LaunchFailed: "PC側の Antigravity 起動に失敗しました。状態を確認して再試行してください。",
			GatewayLost:  "ゲートウェイに接続できません。mgy が起動しているか確認して再試行してください。",
			Retry:        "再試行",
		}
	case i18n.LangTr:
		c = DesktopWaitingCopy{
			HTMLLang:     "tr",
			Title:        "Multigravity Başlatılıyor...",
			Badge:        "Gateway Çevrimiçi",
			BadgeOffline: "Gateway Çevrimdışı",
			Heading:      "Antigravity Bekleniyor",
			Desc:         "Gateway çevrimiçi ancak Antigravity (language_server) henüz çalışmıyor. Başlatıldığında çalışma alanı otomatik olarak yüklenecek.",
			StartDesktop: "Bilgisayarda Antigravity'yi Başlat",
			StartCLI:     "Antigravity CLI'yi Başlat",
			Starting:     "Bilgisayarda Antigravity başlatılıyor...",
			StartingCLI:  "Antigravity CLI başlatılıyor...",
			WaitingReady: "Başlatıldı, hizmetin hazır olması bekleniyor...",
			LaunchFailed: "Bilgisayarınızda Antigravity başlatılamadı. Durumunu kontrol edip tekrar deneyin.",
			GatewayLost:  "Gateway'e ulaşılamıyor. mgy'nin çalıştığını doğrulayıp tekrar deneyin.",
			Retry:        "Tekrar Dene",
		}
	case i18n.LangVi:
		c = DesktopWaitingCopy{
			HTMLLang:     "vi",
			Title:        "Đang khởi động Multigravity...",
			Badge:        "Gateway đang trực tuyến",
			BadgeOffline: "Gateway ngoại tuyến",
			Heading:      "Đang chờ Antigravity",
			Desc:         "Gateway đang trực tuyến, nhưng Antigravity (language_server) chưa chạy. Workbench sẽ tự động tải sau khi khởi động.",
			StartDesktop: "Khởi chạy Antigravity trên PC",
			StartCLI:     "Khởi động Antigravity CLI",
			Starting:     "Đang khởi chạy Antigravity trên PC...",
			StartingCLI:  "Đang khởi động Antigravity CLI...",
			WaitingReady: "Đã khởi chạy, đang chờ dịch vụ...",
			LaunchFailed: "Không thể khởi chạy Antigravity trên máy tính. Hãy kiểm tra trạng thái và thử lại.",
			GatewayLost:  "Không thể kết nối tới Gateway. Hãy kiểm tra mgy đang chạy rồi thử lại.",
			Retry:        "Thử lại",
		}
	case i18n.LangKo:
		c = DesktopWaitingCopy{
			HTMLLang:     "ko",
			Title:        "Multigravity 시작 중...",
			Badge:        "게이트웨이 온라인",
			BadgeOffline: "게이트웨이 오프라인",
			Heading:      "Antigravity 시작 대기 중",
			Desc:         "게이트웨이는 온라인이지만 Antigravity(language_server)가 아직 실행되지 않았습니다. 시작되면 워크벤치가 자동으로 로드됩니다.",
			StartDesktop: "PC에서 Antigravity 실행",
			StartCLI:     "Antigravity CLI 시작",
			Starting:     "PC에서 Antigravity 실행 중...",
			StartingCLI:  "Antigravity CLI 시작 중...",
			WaitingReady: "실행됨, 서비스 대기 중...",
			LaunchFailed: "컴퓨터에서 Antigravity를 실행하지 못했습니다. 상태를 확인한 뒤 다시 시도해 주세요.",
			GatewayLost:  "게이트웨이에 연결할 수 없습니다. mgy가 실행 중인지 확인한 뒤 다시 시도해 주세요.",
			Retry:        "다시 시도",
		}
	case i18n.LangPtBR:
		c = DesktopWaitingCopy{
			HTMLLang:     "pt-BR",
			Title:        "Iniciando o Multigravity...",
			Badge:        "Gateway Online",
			BadgeOffline: "Gateway offline",
			Heading:      "Aguardando o Antigravity",
			Desc:         "O gateway está online, mas o Antigravity (language_server) ainda não está em execução. O workbench será carregado automaticamente assim que iniciar.",
			StartDesktop: "Abrir Antigravity no PC",
			StartCLI:     "Iniciar Antigravity CLI",
			Starting:     "Abrindo Antigravity no PC...",
			StartingCLI:  "Iniciando Antigravity CLI...",
			WaitingReady: "Iniciado, aguardando serviço...",
			LaunchFailed: "Falha ao abrir o Antigravity no seu computador. Verifique o status e tente novamente.",
			GatewayLost:  "Não foi possível alcançar o gateway. Verifique se o mgy está em execução e tente novamente.",
			Retry:        "Tentar novamente",
		}
	case i18n.LangRu:
		c = DesktopWaitingCopy{
			HTMLLang:     "ru",
			Title:        "Запуск Multigravity...",
			Badge:        "Шлюз в сети",
			BadgeOffline: "Шлюз не в сети",
			Heading:      "Ожидание Antigravity",
			Desc:         "Шлюз в сети, но Antigravity (language_server) ещё не запущен. Рабочая среда загрузится автоматически после запуска.",
			StartDesktop: "Запустить Antigravity на ПК",
			StartCLI:     "Запустить Antigravity CLI",
			Starting:     "Запуск Antigravity на ПК...",
			StartingCLI:  "Запуск Antigravity CLI...",
			WaitingReady: "Запущено, ожидание готовности сервиса...",
			LaunchFailed: "Не удалось запустить Antigravity на ПК. Проверьте состояние компьютера и повторите.",
			GatewayLost:  "Не удаётся связаться со шлюзом. Убедитесь, что mgy запущен, и повторите попытку.",
			Retry:        "Повторить",
		}
	case i18n.LangEs:
		c = DesktopWaitingCopy{
			HTMLLang:     "es",
			Title:        "Iniciando Multigravity...",
			Badge:        "Gateway en línea",
			BadgeOffline: "Gateway sin conexión",
			Heading:      "Esperando a Antigravity",
			Desc:         "El gateway está en línea, pero Antigravity (language_server) aún no está en ejecución. El entorno de trabajo se cargará automáticamente cuando inicie.",
			StartDesktop: "Iniciar Antigravity en PC",
			StartCLI:     "Iniciar Antigravity CLI",
			Starting:     "Iniciando Antigravity en PC...",
			StartingCLI:  "Iniciando Antigravity CLI...",
			WaitingReady: "Iniciado, esperando al servicio...",
			LaunchFailed: "Error al iniciar Antigravity en tu equipo. Comprueba su estado y reintenta.",
			GatewayLost:  "No se puede contactar con el gateway. Comprueba que mgy esté en ejecución e inténtalo de nuevo.",
			Retry:        "Reintentar",
		}
	case i18n.LangDe:
		c = DesktopWaitingCopy{
			HTMLLang:     "de",
			Title:        "Multigravity wird gestartet...",
			Badge:        "Gateway online",
			BadgeOffline: "Gateway offline",
			Heading:      "Warte auf Antigravity",
			Desc:         "Das Gateway ist online, aber Antigravity (language_server) läuft noch nicht. Die Workbench wird automatisch geladen, sobald es startet.",
			StartDesktop: "Antigravity am PC starten",
			StartCLI:     "Antigravity CLI starten",
			Starting:     "Starte Antigravity am PC...",
			StartingCLI:  "Starte Antigravity CLI...",
			WaitingReady: "Gestartet, warte auf Dienst...",
			LaunchFailed: "Start von Antigravity am Computer fehlgeschlagen. Status prüfen und erneut versuchen.",
			GatewayLost:  "Gateway nicht erreichbar. Prüfe, ob mgy läuft, und versuche es erneut.",
			Retry:        "Erneut versuchen",
		}
	case i18n.LangFr:
		c = DesktopWaitingCopy{
			HTMLLang:     "fr",
			Title:        "Démarrage de Multigravity...",
			Badge:        "Passerelle en ligne",
			BadgeOffline: "Passerelle hors ligne",
			Heading:      "En attente d'Antigravity",
			Desc:         "La passerelle est en ligne, mais Antigravity (language_server) n'est pas encore démarré. L'espace de travail se chargera automatiquement dès son lancement.",
			StartDesktop: "Lancer Antigravity sur PC",
			StartCLI:     "Démarrer Antigravity CLI",
			Starting:     "Lancement d'Antigravity sur PC...",
			StartingCLI:  "Démarrage d'Antigravity CLI...",
			WaitingReady: "Lancé, en attente du service...",
			LaunchFailed: "Impossible de lancer Antigravity sur votre ordinateur. Vérifiez son état puis réessayez.",
			GatewayLost:  "Impossible de joindre la passerelle. Vérifiez que mgy est en cours d'exécution puis réessayez.",
			Retry:        "Réessayer",
		}
	case i18n.LangId:
		c = DesktopWaitingCopy{
			HTMLLang:     "id",
			Title:        "Memulai Multigravity...",
			Badge:        "Gateway Online",
			BadgeOffline: "Gateway Offline",
			Heading:      "Menunggu Antigravity",
			Desc:         "Gateway sedang online, tetapi Antigravity (language_server) belum berjalan. Workbench akan dimuat otomatis setelah dimulai.",
			StartDesktop: "Jalankan Antigravity di PC",
			StartCLI:     "Jalankan Antigravity CLI",
			Starting:     "Menjalankan Antigravity di PC...",
			StartingCLI:  "Menyalakan Antigravity CLI...",
			WaitingReady: "Sudah berjalan, menunggu layanan siap...",
			LaunchFailed: "Gagal menjalankan Antigravity di komputer Anda. Periksa statusnya lalu coba lagi.",
			GatewayLost:  "Tidak dapat menghubungi gateway. Pastikan mgy sedang berjalan lalu coba lagi.",
			Retry:        "Coba lagi",
		}
	case i18n.LangTh:
		c = DesktopWaitingCopy{
			HTMLLang:     "th",
			Title:        "กำลังเริ่ม Multigravity...",
			Badge:        "เกตเวย์ออนไลน์",
			BadgeOffline: "เกตเวย์ออฟไลน์",
			Heading:      "กำลังรอ Antigravity",
			Desc:         "เกตเวย์ออนไลน์อยู่ แต่ Antigravity (language_server) ยังไม่ได้เริ่มทำงาน พื้นที่ทำงานจะโหลดโดยอัตโนมัติเมื่อเริ่มทำงาน",
			StartDesktop: "เปิด Antigravity บนคอมพิวเตอร์",
			StartCLI:     "เริ่ม Antigravity CLI",
			Starting:     "กำลังเปิด Antigravity บนคอมพิวเตอร์...",
			StartingCLI:  "กำลังเริ่ม Antigravity CLI...",
			WaitingReady: "เปิดแล้ว กำลังรอบริการพร้อมใช้งาน...",
			LaunchFailed: "เปิด Antigravity บนคอมพิวเตอร์ไม่สำเร็จ โปรดตรวจสอบสถานะเครื่องแล้วลองใหม่",
			GatewayLost:  "ไม่สามารถเชื่อมต่อเกตเวย์ได้ โปรดตรวจสอบว่า mgy กำลังทำงานแล้วลองอีกครั้ง",
			Retry:        "ลองอีกครั้ง",
		}
	case i18n.LangIt:
		c = DesktopWaitingCopy{
			HTMLLang:     "it",
			Title:        "Avvio di Multigravity...",
			Badge:        "Gateway online",
			BadgeOffline: "Gateway offline",
			Heading:      "In attesa di Antigravity",
			Desc:         "Il gateway è online, ma Antigravity (language_server) non è ancora in esecuzione. Il workbench verrà caricato automaticamente all'avvio.",
			StartDesktop: "Avvia Antigravity su PC",
			StartCLI:     "Avvia Antigravity CLI",
			Starting:     "Avvio Antigravity su PC...",
			StartingCLI:  "Avvio Antigravity CLI...",
			WaitingReady: "Avviato, in attesa del servizio...",
			LaunchFailed: "Impossibile avviare Antigravity sul computer. Verifica lo stato e riprova.",
			GatewayLost:  "Impossibile raggiungere il gateway. Verifica che mgy sia in esecuzione e riprova.",
			Retry:        "Riprova",
		}
	case i18n.LangPl:
		c = DesktopWaitingCopy{
			HTMLLang:     "pl",
			Title:        "Uruchamianie Multigravity...",
			Badge:        "Gateway online",
			BadgeOffline: "Gateway offline",
			Heading:      "Oczekiwanie na Antigravity",
			Desc:         "Gateway jest online, ale Antigravity (language_server) jeszcze nie działa. Środowisko robocze załaduje się automatycznie po uruchomieniu.",
			StartDesktop: "Uruchom Antigravity na komputerze",
			StartCLI:     "Uruchom Antigravity CLI",
			Starting:     "Uruchamianie Antigravity na komputerze...",
			StartingCLI:  "Uruchamianie Antigravity CLI...",
			WaitingReady: "Uruchomiono, oczekiwanie na gotowość usługi...",
			LaunchFailed: "Nie udało się uruchomić Antigravity na komputerze. Sprawdź jego stan i spróbuj ponownie.",
			GatewayLost:  "Nie można połączyć się z gateway. Upewnij się, że mgy działa, i spróbuj ponownie.",
			Retry:        "Spróbuj ponownie",
		}
	case i18n.LangAr:
		c = DesktopWaitingCopy{
			HTMLLang:     "ar",
			Title:        "جارٍ تشغيل Multigravity...",
			Badge:        "البوابة متصلة",
			BadgeOffline: "البوابة غير متصلة",
			Heading:      "بانتظار تشغيل Antigravity",
			Desc:         "البوابة متصلة، لكن Antigravity (language_server) لا يعمل بعد. سيتم تحميل مساحة العمل تلقائياً عند بدء تشغيله.",
			StartDesktop: "تشغيل Antigravity على الكمبيوتر",
			StartCLI:     "تشغيل Antigravity CLI",
			Starting:     "جارٍ تشغيل Antigravity على الكمبيوتر...",
			StartingCLI:  "جارٍ تشغيل Antigravity CLI...",
			WaitingReady: "تم التشغيل، بانتظار جاهزية الخدمة...",
			LaunchFailed: "فشل تشغيل Antigravity على الكمبيوتر. تحقق من حالته وأعد المحاولة.",
			GatewayLost:  "تعذر الوصول إلى البوابة. تأكد من تشغيل mgy ثم أعد المحاولة.",
			Retry:        "إعادة المحاولة",
		}
	case i18n.LangUk:
		c = DesktopWaitingCopy{
			HTMLLang:     "uk",
			Title:        "Запуск Multigravity...",
			Badge:        "Шлюз онлайн",
			BadgeOffline: "Шлюз офлайн",
			Heading:      "Очікування Antigravity",
			Desc:         "Шлюз онлайн, але Antigravity (language_server) ще не запущено. Робоче середовище завантажиться автоматично після запуску.",
			StartDesktop: "Запустити Antigravity на ПК",
			StartCLI:     "Запустити Antigravity CLI",
			Starting:     "Запуск Antigravity на ПК...",
			StartingCLI:  "Запуск Antigravity CLI...",
			WaitingReady: "Запущено, очікування готовності сервісу...",
			LaunchFailed: "Не вдалося запустити Antigravity на комп'ютері. Перевірте його стан і повторіть спробу.",
			GatewayLost:  "Не вдається зв'язатися зі шлюзом. Переконайтеся, що mgy запущено, і повторіть спробу.",
			Retry:        "Повторити",
		}
	case i18n.LangHe:
		c = DesktopWaitingCopy{
			HTMLLang:     "he",
			Title:        "מפעיל את Multigravity...",
			Badge:        "השער מקוון",
			BadgeOffline: "השער לא מקוון",
			Heading:      "ממתין ל-Antigravity",
			Desc:         "השער מקוון, אך Antigravity (language_server) עדיין אינו פועל. סביבת העבודה תיטען אוטומטית ברגע שיופעל.",
			StartDesktop: "הפעלת Antigravity במחשב",
			StartCLI:     "הפעלת Antigravity CLI",
			Starting:     "מפעיל את Antigravity במחשב...",
			StartingCLI:  "מפעיל את Antigravity CLI...",
			WaitingReady: "הופעל, ממתין שהשירות יהיה זמין...",
			LaunchFailed: "הפעלת Antigravity במחשב נכשלה. בדוק את מצבו ונסה שוב.",
			GatewayLost:  "לא ניתן להגיע לשער. ודא ש-mgy פועל ונסה שוב.",
			Retry:        "נסה שוב",
		}
	case i18n.LangMs:
		c = DesktopWaitingCopy{
			HTMLLang:     "ms",
			Title:        "Memulakan Multigravity...",
			Badge:        "Gateway Dalam Talian",
			BadgeOffline: "Gateway Luar Talian",
			Heading:      "Menunggu Antigravity",
			Desc:         "Gateway berada dalam talian, tetapi Antigravity (language_server) belum berjalan. Ruang kerja akan dimuatkan secara automatik setelah bermula.",
			StartDesktop: "Lancarkan Antigravity pada PC",
			StartCLI:     "Mulakan Antigravity CLI",
			Starting:     "Melancarkan Antigravity pada PC...",
			StartingCLI:  "Memulakan Antigravity CLI...",
			WaitingReady: "Dilancarkan, menunggu perkhidmatan...",
			LaunchFailed: "Gagal melancarkan Antigravity pada komputer anda. Semak statusnya dan cuba lagi.",
			GatewayLost:  "Tidak dapat menghubungi gateway. Pastikan mgy sedang berjalan dan cuba lagi.",
			Retry:        "Cuba lagi",
		}
	default:
		c = DesktopWaitingCopy{
			HTMLLang:     "en",
			Title:        "Starting Multigravity...",
			Badge:        "Gateway Online",
			BadgeOffline: "Gateway Offline",
			Heading:      "Waiting for Antigravity",
			Desc:         "The gateway is online, but Antigravity (language_server) is not running yet. The workbench will load automatically once it starts.",
			StartDesktop: "Start Antigravity",
			StartCLI:     "Start Antigravity CLI",
			Starting:     "Starting Antigravity...",
			StartingCLI:  "Starting Antigravity CLI...",
			WaitingReady: "Antigravity is starting; waiting for service...",
			LaunchFailed: "Failed to launch Antigravity on your computer. Check its status and retry.",
			GatewayLost:  "Unable to reach the gateway. Check that mgy is running and retry.",
			Retry:        "Retry",
		}
	}
	c.AccessDeniedHint = formatUpstreamLaunchErrorMessage(norm, inspector.ReasonLSAccessDenied)
	c.CLIMissingCSRFHint = formatUpstreamLaunchErrorMessage(norm, inspector.ReasonCLIMissingCSRF)
	return c
}

type desktopWaitingJSConfig struct {
	BadgeOnline    string `json:"badgeOnline"`
	BadgeOffline   string `json:"badgeOffline"`
	StartDesktop   string `json:"startDesktop"`
	StartCLI       string `json:"startCli"`
	Starting       string `json:"starting"`
	StartingCLI    string `json:"startingCli"`
	WaitingReady   string `json:"waitingReady"`
	LaunchFailed   string `json:"launchFailed"`
	GatewayLost    string `json:"gatewayLost"`
	AccessDenied   string `json:"accessDenied"`
	CLIMissingCSRF string `json:"cliMissingCsrf"`
}

// DesktopWaitingJSConfigJSON serializes the waiting-state client copy as a script-safe JSON object.
func DesktopWaitingJSConfigJSON(c DesktopWaitingCopy) string {
	b, err := json.Marshal(desktopWaitingJSConfig{
		BadgeOnline:    c.Badge,
		BadgeOffline:   c.BadgeOffline,
		StartDesktop:   c.StartDesktop,
		StartCLI:       c.StartCLI,
		Starting:       c.Starting,
		StartingCLI:    c.StartingCLI,
		WaitingReady:   c.WaitingReady,
		LaunchFailed:   c.LaunchFailed,
		GatewayLost:    c.GatewayLost,
		AccessDenied:   c.AccessDeniedHint,
		CLIMissingCSRF: c.CLIMissingCSRFHint,
	})
	if err != nil {
		return "{}"
	}
	return string(b)
}

func desktopConnectingSplashHTML(lang string) []byte {
	c := DesktopWaitingCopyFor(lang)
	dirAttr := ""
	if c.HTMLLang == "ar" || c.HTMLLang == "he" {
		dirAttr = ` dir="rtl"`
	}
	waitCopyJSON := DesktopWaitingJSConfigJSON(c)
	return []byte(fmt.Sprintf(`<!DOCTYPE html>
<html lang="%s"%s>
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <meta name="color-scheme" content="light dark">
  <title>%s</title>
  <link rel="icon" type="image/x-icon" href="/favicon.ico?v=4" />
  <link rel="icon" type="image/png" sizes="32x32" href="/icons/favicon-32.png?v=4" />
  <link rel="icon" type="image/png" sizes="192x192" href="/icons/icon-192.png?v=4" />
  <link rel="apple-touch-icon" href="/icons/apple-touch-icon.png?v=4" />
  <style>
    :root { color-scheme: light dark; --bg:#f5f6f8; --card:#fff; --fg:#18181b; --sub:#64748b; --line:#e2e8f0; --accent:#4f46e5; --err:#dc2626; --ok:#16a34a; --pill-bg:rgba(22,163,74,0.10); --pill-fg:#15803d; }
    @media (prefers-color-scheme: dark) { :root { --bg:#0f1115; --card:#171a21; --fg:#f1f5f9; --sub:#94a3b8; --line:#272c38; --accent:#6366f1; --err:#f87171; --ok:#22c55e; --pill-bg:rgba(34,197,94,0.12); --pill-fg:#4ade80; } }
    * { box-sizing: border-box; }
    body { margin:0; min-height:100vh; display:flex; align-items:center; justify-content:center; padding:20px; background:var(--bg); color:var(--fg);
           font-family:-apple-system,BlinkMacSystemFont,"Segoe UI","PingFang TC","PingFang SC","Hiragino Sans","Microsoft JhengHei","Microsoft YaHei",sans-serif; }
    .card { width:min(440px,100%%); background:var(--card); border:1px solid var(--line); border-radius:16px; padding:28px; }
    .status-pill { display:inline-flex; align-items:center; gap:7px; padding:4px 10px; border-radius:999px; background:var(--pill-bg); color:var(--pill-fg); font-size:12px; font-weight:600; margin-bottom:14px; }
    .status-pill .dot { width:7px; height:7px; border-radius:50%%; background:var(--ok); flex:0 0 auto; }
    .status-pill.offline { background:rgba(220,38,38,0.10); color:var(--err); }
    .status-pill.offline .dot { background:var(--err); }
    h1 { font-size:20px; margin:0 0 8px; line-height:1.35; }
    p { margin:0; font-size:13.5px; line-height:1.58; color:var(--sub); }
    .note { margin-top:14px; font-size:13px; line-height:1.5; color:var(--sub); word-break:break-word; }
    .note.err { color:var(--err); }
    button.primary { width:100%%; margin-top:18px; padding:11px; font-size:14.5px; font-weight:600; text-align: center; border:0; border-radius:10px; background:var(--accent); color:#fff; cursor:pointer; }
    button.primary:disabled { opacity:.55; cursor:default; }
    button.secondary { width:100%%; margin-top:12px; padding:10px; font-size:14px; font-weight:600; text-align: center; border:1px solid var(--line); border-radius:10px; background:transparent; color:var(--fg); cursor:pointer; }
    .hidden { display:none !important; }
  </style>
</head>
<body>
  <div class="card">
    <div id="statusPill" class="status-pill"><span class="dot" aria-hidden="true"></span><span id="statusPillText">%s</span></div>
    <h1>%s</h1>
    <p>%s</p>
    <div id="waitNote" class="note hidden" role="status"></div>
    <button type="button" class="primary hidden" id="launchBtn">%s</button>
    <button type="button" class="secondary hidden" id="retryBtn">%s</button>
  </div>
  <script>
  (function () {
    var W = %s;
    var PERMANENT_BLOCK_CODES = {
      pairing_required: true,
      remote_launch_disabled: true,
      profile_remote_launch_disabled: true,
      unsupported_os: true,
      headless_hub: true,
      headless: true,
      desktop_app_not_found: true,
      cli_binary_missing: true,
      non_interactive_session: true,
      gui_session_unavailable: true
    };
    var statusPill = document.getElementById("statusPill");
    var statusPillText = document.getElementById("statusPillText");
    var waitNote = document.getElementById("waitNote");
    var launchBtn = document.getElementById("launchBtn");
    var retryBtn = document.getElementById("retryBtn");

    var pollTimer = 0;
    var pollInFlight = false;
    var launchInFlight = false;
    var launchBoostUntil = 0;
    var launchCooldownUntil = 0;
    var launchBlocked = false;
    var lastTarget = "desktop";
    var consecutiveErrs = 0;
    var explicitMsg = "";
    var explicitIsErr = false;
    var explicitIsCooldown = false;
    var reloading = false;

    function setGatewayOnlineUI(online) {
      if (online) {
        statusPill.classList.remove("offline");
        statusPillText.textContent = W.badgeOnline;
      } else {
        statusPill.classList.add("offline");
        statusPillText.textContent = W.badgeOffline;
      }
    }

    function setNote(text, isErr) {
      if (!text) {
        waitNote.textContent = "";
        waitNote.classList.add("hidden");
        waitNote.classList.remove("err");
        return;
      }
      waitNote.textContent = text;
      waitNote.classList.remove("hidden");
      if (isErr) waitNote.classList.add("err");
      else waitNote.classList.remove("err");
    }

    function scheduleNext(delayMs) {
      if (reloading || document.hidden) return;
      if (pollTimer) clearTimeout(pollTimer);
      pollTimer = setTimeout(pollStatus, delayMs);
    }

    function triggerReloadOnce() {
      if (reloading) return;
      reloading = true;
      if (pollTimer) { clearTimeout(pollTimer); pollTimer = 0; }
      location.reload();
    }

    async function pollStatus() {
      if (reloading || pollInFlight) return;
      if (pollTimer) { clearTimeout(pollTimer); pollTimer = 0; }
      pollInFlight = true;
      var nextDelay = 3000;
      try {
        var r = await fetch("/gateway/status", { credentials: "same-origin", cache: "no-store" });
        if (r.status === 401 || r.status === 403) {
          triggerReloadOnce();
          return;
        }
        if (!r.ok) {
          throw new Error("HTTP " + r.status);
        }
        var st = await r.json().catch(function () { return {}; });
        consecutiveErrs = 0;
        setGatewayOnlineUI(true);
        retryBtn.classList.add("hidden");

        if (st && (st.status === "connected" || (st.upstream && st.upstream.is_healthy))) {
          triggerReloadOnce();
          return;
        }

        var reason = String((st && st.upstream_reason) || "").trim().toLowerCase();
        var lState = String((st && st.launch_state) || "").trim().toLowerCase();
        var target = String((st && st.launch_target) || "").trim().toLowerCase();
        if (target) lastTarget = target;

        var now = Date.now();
        var isStarting = launchInFlight || lState === "launching" || reason === "ls_not_ready" || now < launchBoostUntil;
        var inCooldown = !isStarting && (lState === "cooldown" || now < launchCooldownUntil);
        if (!inCooldown && explicitIsCooldown) {
          explicitMsg = "";
          explicitIsErr = false;
          explicitIsCooldown = false;
        }
        var canLaunch = Boolean(st && st.can_launch_upstream) && !launchBlocked && (!reason || reason === "antigravity_not_running");

        if (canLaunch || (isStarting && !launchBlocked && !launchBtn.classList.contains("hidden"))) {
          launchBtn.classList.remove("hidden");
          if (isStarting) {
            launchBtn.disabled = true;
            launchBtn.textContent = lastTarget === "cli" ? W.startingCli : W.starting;
          } else if (inCooldown) {
            launchBtn.disabled = true;
            launchBtn.textContent = lastTarget === "cli" ? W.startCli : W.startDesktop;
          } else {
            launchBtn.disabled = false;
            launchBtn.textContent = lastTarget === "cli" ? W.startCli : W.startDesktop;
          }
        } else {
          launchBtn.classList.add("hidden");
        }

        if (reason === "ls_access_denied") {
          setNote(W.accessDenied, true);
        } else if (reason === "cli_missing_csrf" && lastTarget !== "cli") {
          setNote(W.cliMissingCsrf, true);
        } else if (isStarting) {
          if (explicitMsg && !explicitIsErr) setNote(explicitMsg, false);
          else setNote(W.waitingReady, false);
        } else if (inCooldown && explicitMsg && explicitIsCooldown) {
          setNote(explicitMsg, explicitIsErr);
        } else if (explicitMsg && explicitIsErr) {
          setNote(explicitMsg, true);
        } else {
          explicitMsg = "";
          explicitIsErr = false;
          setNote("", false);
        }
        nextDelay = isStarting ? 1500 : 3000;
      } catch (_) {
        consecutiveErrs++;
        if (consecutiveErrs >= 2) {
          setGatewayOnlineUI(false);
          launchBtn.classList.add("hidden");
          retryBtn.classList.remove("hidden");
          setNote(W.gatewayLost, true);
          nextDelay = 5000;
        }
      } finally {
        pollInFlight = false;
        if (!reloading) scheduleNext(nextDelay);
      }
    }

    launchBtn.addEventListener("click", async function () {
      if (launchInFlight || reloading) return;
      launchInFlight = true;
      launchBtn.disabled = true;
      launchBtn.textContent = lastTarget === "cli" ? W.startingCli : W.starting;
      explicitMsg = lastTarget === "cli" ? W.startingCli : W.starting;
      explicitIsErr = false;
      explicitIsCooldown = false;
      setNote(explicitMsg, false);
      try {
        var resp = await fetch("/gateway/upstream/launch", {
          method: "POST",
          credentials: "same-origin",
          headers: { "Content-Type": "application/json" },
          body: "{}"
        });
        if (resp.status === 401) {
          triggerReloadOnce();
          return;
        }
        var data = await resp.json().catch(function () { return {}; });
        var ok = typeof data.ok === "boolean" ? data.ok : resp.ok;
        var statusStr = String(data.status || "").trim().toLowerCase();
        var code = String(data.code || data.error || "").trim().toLowerCase();
        if (ok && statusStr === "already_running") {
          triggerReloadOnce();
          return;
        }
        if (statusStr === "cooldown" || code === "cooldown") {
          var cdSec = Number(data.cooldown_remaining_sec) || 5;
          if (cdSec < 2) cdSec = 2;
          if (cdSec > 30) cdSec = 30;
          launchBoostUntil = 0;
          launchCooldownUntil = Date.now() + cdSec * 1000;
          explicitMsg = data.message || W.waitingReady;
          explicitIsErr = !ok;
          explicitIsCooldown = true;
          setNote(explicitMsg, explicitIsErr);
          launchBtn.disabled = true;
          launchBtn.textContent = lastTarget === "cli" ? W.startCli : W.startDesktop;
        } else if (ok) {
          launchBoostUntil = Date.now() + 25000;
          explicitMsg = data.message || W.waitingReady;
          explicitIsErr = false;
          explicitIsCooldown = false;
          setNote(explicitMsg, false);
        } else {
          explicitMsg = data.message || W.launchFailed;
          explicitIsErr = true;
          explicitIsCooldown = false;
          setNote(explicitMsg, true);
          if (PERMANENT_BLOCK_CODES[code]) {
            launchBlocked = true;
            launchBtn.classList.add("hidden");
          } else {
            launchBtn.disabled = false;
            launchBtn.textContent = lastTarget === "cli" ? W.startCli : W.startDesktop;
          }
        }
      } catch (_) {
        explicitMsg = W.launchFailed;
        explicitIsErr = true;
        setNote(explicitMsg, true);
        launchBtn.disabled = false;
        launchBtn.textContent = lastTarget === "cli" ? W.startCli : W.startDesktop;
      } finally {
        launchInFlight = false;
        if (!reloading) scheduleNext(1500);
      }
    });

    retryBtn.addEventListener("click", function () {
      consecutiveErrs = 0;
      explicitMsg = "";
      explicitIsErr = false;
      retryBtn.classList.add("hidden");
      setNote("", false);
      pollStatus();
    });

    document.addEventListener("visibilitychange", function () {
      if (document.hidden) {
        if (pollTimer) { clearTimeout(pollTimer); pollTimer = 0; }
      } else if (!reloading) {
        pollStatus();
      }
    });

    pollStatus();
  })();
  </script>
</body>
</html>`,
		c.HTMLLang,
		dirAttr,
		html.EscapeString(c.Title),
		html.EscapeString(c.Badge),
		html.EscapeString(c.Heading),
		html.EscapeString(c.Desc),
		html.EscapeString(c.StartDesktop),
		html.EscapeString(c.Retry),
		waitCopyJSON,
	))
}

func desktopLangSwitcherJS(lang, pref string) string {
	autoLabel := "Auto"
	ariaLabel := "Language"
	switch i18n.NormalizeLang(lang) {
	case i18n.LangZh:
		autoLabel = "自动"
		ariaLabel = "界面语言"
	case i18n.LangZhHant:
		autoLabel = "自動"
		ariaLabel = "介面語言"
	case i18n.LangJa:
		autoLabel = "自動"
		ariaLabel = "表示言語"
	case i18n.LangTr:
		autoLabel = "Otomatik"
		ariaLabel = "Dil"
	case i18n.LangVi:
		autoLabel = "Tự động"
		ariaLabel = "Ngôn ngữ"
	case i18n.LangKo:
		autoLabel = "자동"
		ariaLabel = "언어"
	case i18n.LangPtBR:
		autoLabel = "Automático"
		ariaLabel = "Idioma"
	case i18n.LangRu:
		autoLabel = "Авто"
		ariaLabel = "Язык"
	case i18n.LangEs:
		autoLabel = "Automático"
		ariaLabel = "Idioma"
	case i18n.LangDe:
		autoLabel = "Automatisch"
		ariaLabel = "Sprache"
	case i18n.LangFr:
		autoLabel = "Auto"
		ariaLabel = "Langue"
	case i18n.LangId:
		autoLabel = "Otomatis"
		ariaLabel = "Bahasa"
	case i18n.LangTh:
		autoLabel = "อัตโนมัติ"
		ariaLabel = "ภาษา"
	case i18n.LangIt:
		autoLabel = "Auto"
		ariaLabel = "Lingua"
	case i18n.LangPl:
		autoLabel = "Auto"
		ariaLabel = "Język"
	case i18n.LangAr:
		autoLabel = "تلقائي"
		ariaLabel = "اللغة"
	case i18n.LangUk:
		autoLabel = "Авто"
		ariaLabel = "Мова"
	case i18n.LangHe:
		autoLabel = "אוטומטי"
		ariaLabel = "שפה"
	case i18n.LangMs:
		autoLabel = "Auto"
		ariaLabel = "Bahasa"
	}
	isRTL := i18n.IsRTL(lang)
	return fmt.Sprintf(`      // Subtle native-matching Desktop Workbench language selector (sidebar footer next to Settings)
      (() => {
        const currentPref = %q;
        const autoLabel = %q;
        const ariaLabel = %q;
        const isRTL = %t;
        const settingsRe = /^(Settings|系统设置|系統設定|設定|Ayarlar|Cài đặt|설정|Configurações|Настройки|Configuración|Ajustes|Einstellungen|Paramètres|Pengaturan|การตั้งค่า|Impostazioni|Ustawienia|الإعدادات|Налаштування|הגדרות|Tetapan)$/;
        function mountLangControl() {
          if (document.getElementById("mgy-desktop-lang-select")) return true;
          const btns = document.querySelectorAll(".bg-sidebar button");
          let settingsBtn = null;
          for (let i = btns.length - 1; i >= 0; i--) {
            const txt = (btns[i].textContent || "").trim();
            if (settingsRe.test(txt)) {
              settingsBtn = btns[i];
              break;
            }
          }
          if (!settingsBtn || !settingsBtn.parentElement) return false;
          if (!document.getElementById("mgy-lang-select-css")) {
            const st = document.createElement("style");
            st.id = "mgy-lang-select-css";
            st.textContent = "#mgy-desktop-lang-select:hover{opacity:1!important;color:var(--mgy-ink,var(--foreground,inherit))!important;background:var(--mgy-surface-hover,rgba(255,255,255,0.055))!important;}#mgy-desktop-lang-select option{background:var(--mgy-surface,var(--card,#151619));color:var(--mgy-ink,var(--foreground,inherit));}";
            document.head.appendChild(st);
          }
          const parent = settingsBtn.parentElement;
          const row = document.createElement("div");
          row.id = "mgy-desktop-footer-row";
          if (isRTL) row.setAttribute("dir", "rtl");
          row.style.cssText = "display:flex;align-items:center;gap:4px;width:100%%;";
          parent.insertBefore(row, settingsBtn);
          row.appendChild(settingsBtn);
          settingsBtn.style.flex = "1 1 auto";
          settingsBtn.style.minWidth = "0";
          settingsBtn.style.width = "auto";

          const sel = document.createElement("select");
          sel.id = "mgy-desktop-lang-select";
          sel.setAttribute("aria-label", ariaLabel);
          sel.title = ariaLabel;
          sel.style.cssText = "flex:0 0 auto;background:transparent;color:var(--mgy-ink-2,var(--secondary-foreground,inherit));opacity:0.95;border:none;border-radius:7px;padding:4px 6px;font-size:11.5px;font-weight:500;cursor:pointer;outline:none;max-width:118px;min-width:0;text-overflow:ellipsis;transition:opacity 160ms cubic-bezier(0.22,1,0.36,1),color 160ms cubic-bezier(0.22,1,0.36,1),background-color 160ms cubic-bezier(0.22,1,0.36,1);";
          const opts = [
            ["auto", autoLabel],
            ["en", "English"],
            ["ja", "日本語"],
            ["ko", "한국어"],
            ["vi", "Tiếng Việt"],
            ["pt-BR", "Português (BR)"],
            ["ru", "Русский"],
            ["es", "Español"],
            ["de", "Deutsch"],
            ["fr", "Français"],
            ["id", "Bahasa Indonesia"],
            ["th", "ภาษาไทย"],
            ["it", "Italiano"],
            ["pl", "Polski"],
            ["ar", "العربية"],
            ["uk", "Українська"],
            ["he", "עברית"],
            ["ms", "Bahasa Melayu"],
            ["tr", "Türkçe"],
            ["zh", "简体中文"],
            ["zh-Hant", "繁體中文"]
          ];
          opts.forEach(([v, l]) => {
            const o = document.createElement("option");
            o.value = v;
            o.textContent = l;
            sel.appendChild(o);
          });
          sel.value = currentPref;
          sel.addEventListener("change", () => {
            const v = sel.value || "auto";
            const appLang = v === "auto" ? "system" : (v === "zh" ? "zh-CN" : v);
            const secureAttr = location.protocol === "https:" ? "; Secure" : "";
            if (v === "auto") {
              document.cookie = "mgy_lang=; Path=/; Max-Age=0; SameSite=Lax" + secureAttr;
              try { localStorage.removeItem("antigravity_language"); } catch (_) {}
            } else {
              document.cookie = "mgy_lang=" + v + "; Path=/; Max-Age=31536000; SameSite=Lax" + secureAttr;
              try { localStorage.setItem("antigravity_language", appLang); } catch (_) {}
            }
            const u = new URL(location.href);
            u.searchParams.delete("lang");
            const syncReq = fetch("/gateway/ui-preferences", {
              method: "POST",
              credentials: "same-origin",
              keepalive: true,
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify({ appLanguage: appLang })
            }).catch(() => {});
            Promise.race([syncReq, new Promise((r) => setTimeout(r, 180))]).finally(() => {
              location.replace(u.toString());
            });
          });
          row.appendChild(sel);
          return true;
        }
        window.__mgyMountLangControl = mountLangControl;
        function start() {
          if (mountLangControl()) return;
          let pending = false;
          let disconnected = false;
          const stop = () => {
            if (disconnected) return;
            disconnected = true;
            obs.disconnect();
            clearTimeout(idleTimer);
          };
          const obs = new MutationObserver(() => {
            if (disconnected || pending) return;
            pending = true;
            const run = () => {
              pending = false;
              if (!disconnected && mountLangControl()) stop();
            };
            if (typeof requestAnimationFrame === "function") requestAnimationFrame(run);
            else setTimeout(run, 16);
          });
          const idleTimer = setTimeout(stop, 20000);
          obs.observe(document.documentElement, { childList: true, subtree: true });
        }
        if (document.readyState === "loading") {
          document.addEventListener("DOMContentLoaded", start);
        } else {
          start();
        }
      })();`, pref, autoLabel, ariaLabel, isRTL)
}

func isDesktopAppEmbedRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("embed"))); q != "" {
		return q == "app" || q == "1" || q == "true"
	}
	if c, err := r.Cookie("mgy_app_embed"); err == nil {
		v := strings.ToLower(strings.TrimSpace(c.Value))
		if v == "1" || v == "app" || v == "true" {
			return true
		}
	}
	return false
}

func desktopAppEmbedBridgeJS(lang string) string {
	nativeLabel := "Native View"
	settingsLabel := "App Settings"
	switch i18n.NormalizeLang(lang) {
	case i18n.LangZh:
		nativeLabel = "原生视图"
		settingsLabel = "App 设置"
	case i18n.LangZhHant:
		nativeLabel = "原生檢視"
		settingsLabel = "App 設定"
	case i18n.LangJa:
		nativeLabel = "ネイティブ表示"
		settingsLabel = "アプリ設定"
	case i18n.LangTr:
		nativeLabel = "Yerel Görünüm"
		settingsLabel = "Uygulama Ayarları"
	case i18n.LangVi:
		nativeLabel = "Giao diện gốc"
		settingsLabel = "Cài đặt ứng dụng"
	case i18n.LangKo:
		nativeLabel = "네이티브 보기"
		settingsLabel = "앱 설정"
	case i18n.LangPtBR:
		nativeLabel = "Modo nativo"
		settingsLabel = "Ajustes do app"
	case i18n.LangRu:
		nativeLabel = "Нативный вид"
		settingsLabel = "Настройки"
	case i18n.LangEs:
		nativeLabel = "Vista nativa"
		settingsLabel = "Ajustes de la app"
	case i18n.LangDe:
		nativeLabel = "Native Ansicht"
		settingsLabel = "App-Einstellungen"
	case i18n.LangFr:
		nativeLabel = "Vue native"
		settingsLabel = "Réglages"
	case i18n.LangId:
		nativeLabel = "Tampilan Asli"
		settingsLabel = "Pengaturan App"
	case i18n.LangTh:
		nativeLabel = "มุมมองแอป"
		settingsLabel = "ตั้งค่าแอป"
	case i18n.LangIt:
		nativeLabel = "Vista nativa"
		settingsLabel = "Impostazioni app"
	case i18n.LangPl:
		nativeLabel = "Widok natywny"
		settingsLabel = "Ustawienia"
	case i18n.LangAr:
		nativeLabel = "العرض الأصلي"
		settingsLabel = "إعدادات التطبيق"
	case i18n.LangUk:
		nativeLabel = "Нативний вигляд"
		settingsLabel = "Налаштування"
	case i18n.LangHe:
		nativeLabel = "תצוגה מקורית"
		settingsLabel = "הגדרות אפליקציה"
	case i18n.LangMs:
		nativeLabel = "Paparan Asli"
		settingsLabel = "Tetapan Apl"
	}
	isRTL := i18n.IsRTL(lang)
	return fmt.Sprintf(`      // Embedded tablet app bridge (minimal escape hatch in sidebar footer + collapsed fallback pill)
      (() => {
        window.__MGY_APP_EMBED__ = true;
        if (window.__MGY_APP_EMBED_MOUNTED__) return;
        window.__MGY_APP_EMBED_MOUNTED__ = true;
        const nativeLabel = %q;
        const settingsLabel = %q;
        const isRTL = %t;
        function postNative(action, extra) {
          const payload = Object.assign({ action }, extra || {});
          try {
            if (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.mgyAppBridge) {
              window.webkit.messageHandlers.mgyAppBridge.postMessage(payload);
              return true;
            }
          } catch (_) {}
          try {
            if (window.MgyAndroidBridge && typeof window.MgyAndroidBridge.postMessage === "function") {
              window.MgyAndroidBridge.postMessage(JSON.stringify(payload));
              return true;
            }
          } catch (_) {}
          return false;
        }
        window.__mgyPostNative = postNative;
        function ensureStyles() {
          if (document.getElementById("mgy-app-embed-css")) return;
          const st = document.createElement("style");
          st.id = "mgy-app-embed-css";
          st.textContent =
            "#mgy-app-embed-bar{display:flex;flex-wrap:wrap;align-items:center;gap:6px;width:100%%;margin-bottom:6px;}" +
            "#mgy-app-embed-bar button,#mgy-app-embed-pill button{appearance:none;border:1px solid var(--mgy-border,rgba(148,163,184,0.24));background:var(--mgy-surface-card,rgba(148,163,184,0.08));color:var(--mgy-ink,var(--foreground,inherit));border-radius:8px;font-size:12px;font-weight:500;line-height:1.25;padding:6px 8px;cursor:pointer;transition:background .15s ease,border-color .15s ease,opacity .15s ease;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;}" +
            "#mgy-app-embed-bar button{flex:1 1 auto;min-width:0;min-height:30px;max-width:100%%;}" +
            "#mgy-app-embed-bar button:hover{background:var(--mgy-surface-hover,rgba(99,102,241,0.16));border-color:rgba(99,102,241,0.45);}" +
            "#mgy-app-embed-pill{--mgy-embed-pill-bg:rgba(15,23,42,0.82);--mgy-embed-pill-fg:#f8fafc;--mgy-embed-pill-border:rgba(148,163,184,0.32);--mgy-embed-pill-sep:rgba(148,163,184,0.28);--mgy-embed-pill-hover:rgba(148,163,184,0.18);position:fixed;left:max(10px,env(safe-area-inset-left,0px));bottom:max(10px,env(safe-area-inset-bottom,0px));z-index:8040;display:none;align-items:center;gap:2px;max-width:calc(100vw - 20px);padding:4px;border-radius:999px;background:var(--mgy-embed-pill-bg);color:var(--mgy-embed-pill-fg);backdrop-filter:blur(10px);-webkit-backdrop-filter:blur(10px);border:1px solid var(--mgy-embed-pill-border);box-shadow:0 6px 20px rgba(0,0,0,0.18);opacity:0.90;transition:opacity .15s ease;}" +
            "@media (prefers-color-scheme: light){#mgy-app-embed-pill{--mgy-embed-pill-bg:rgba(255,255,255,0.92);--mgy-embed-pill-fg:#0f172a;--mgy-embed-pill-border:rgba(15,23,42,0.14);--mgy-embed-pill-sep:rgba(15,23,42,0.14);--mgy-embed-pill-hover:rgba(15,23,42,0.07);}}" +
            "html.light #mgy-app-embed-pill,html.light-theme #mgy-app-embed-pill,html.theme-light #mgy-app-embed-pill,body.light #mgy-app-embed-pill,body.light-theme #mgy-app-embed-pill,body.theme-light #mgy-app-embed-pill,[data-theme=\"light\"] #mgy-app-embed-pill,html[style*=\"color-scheme: light\"] #mgy-app-embed-pill,html[style*=\"color-scheme:light\"] #mgy-app-embed-pill{--mgy-embed-pill-bg:rgba(255,255,255,0.92);--mgy-embed-pill-fg:#0f172a;--mgy-embed-pill-border:rgba(15,23,42,0.14);--mgy-embed-pill-sep:rgba(15,23,42,0.14);--mgy-embed-pill-hover:rgba(15,23,42,0.07);}" +
            "html.dark #mgy-app-embed-pill,html.dark-theme #mgy-app-embed-pill,html.theme-dark #mgy-app-embed-pill,body.dark #mgy-app-embed-pill,body.dark-theme #mgy-app-embed-pill,body.theme-dark #mgy-app-embed-pill,[data-theme=\"dark\"] #mgy-app-embed-pill,html[style*=\"color-scheme: dark\"] #mgy-app-embed-pill,html[style*=\"color-scheme:dark\"] #mgy-app-embed-pill{--mgy-embed-pill-bg:rgba(15,23,42,0.82);--mgy-embed-pill-fg:#f8fafc;--mgy-embed-pill-border:rgba(148,163,184,0.32);--mgy-embed-pill-sep:rgba(148,163,184,0.28);--mgy-embed-pill-hover:rgba(148,163,184,0.18);}" +
            "#mgy-app-embed-pill[dir=\"rtl\"]{left:auto;right:max(10px,env(safe-area-inset-right,0px));}" +
            "#mgy-app-embed-pill:hover{opacity:1;}" +
            "#mgy-app-embed-pill .mgy-embed-sep{width:1px;height:14px;background:var(--mgy-embed-pill-sep);flex:0 0 auto;}" +
            "#mgy-app-embed-pill button{border:0;background:transparent;padding:6px 10px;border-radius:999px;color:inherit;min-width:0;}" +
            "#mgy-app-embed-pill button:hover{background:var(--mgy-embed-pill-hover);border-color:transparent;}";
          document.head.appendChild(st);
        }
        function makeBridgeButton(label, action) {
          const btn = document.createElement("button");
          btn.type = "button";
          btn.textContent = label;
          btn.title = label;
          btn.setAttribute("aria-label", label);
          btn.addEventListener("click", () => postNative(action));
          return btn;
        }
        function ensurePill() {
          let pill = document.getElementById("mgy-app-embed-pill");
          if (pill) return pill;
          pill = document.createElement("div");
          pill.id = "mgy-app-embed-pill";
          if (isRTL) pill.setAttribute("dir", "rtl");
          const sep = document.createElement("span");
          sep.className = "mgy-embed-sep";
          sep.setAttribute("aria-hidden", "true");
          pill.appendChild(makeBridgeButton(nativeLabel, "exit_native"));
          pill.appendChild(sep);
          pill.appendChild(makeBridgeButton(settingsLabel, "open_settings"));
          (document.body || document.documentElement).appendChild(pill);
          return pill;
        }
        function isSidebarVisible() {
          const bar = document.getElementById("mgy-app-embed-bar");
          if (!bar || !bar.isConnected) return false;
          const rect = bar.getBoundingClientRect();
          return rect.width >= 60 && rect.height >= 16 && rect.right > 0 && rect.left < window.innerWidth;
        }
        function syncControls() {
          ensureStyles();
          const pill = ensurePill();
          let bar = document.getElementById("mgy-app-embed-bar");
          if (!bar || !bar.isConnected) {
            const anchor = document.getElementById("mgy-desktop-footer-row") || (() => {
              const btns = document.querySelectorAll(".bg-sidebar button");
              return btns.length > 0 ? btns[btns.length - 1] : null;
            })();
            if (anchor && anchor.parentElement) {
              bar = document.createElement("div");
              bar.id = "mgy-app-embed-bar";
              if (isRTL) bar.setAttribute("dir", "rtl");
              bar.appendChild(makeBridgeButton(nativeLabel, "exit_native"));
              bar.appendChild(makeBridgeButton(settingsLabel, "open_settings"));
              anchor.parentElement.insertBefore(bar, anchor);
            }
          }
          pill.style.display = isSidebarVisible() ? "none" : "flex";
        }
        function boot() {
          let timer = 0;
          const schedule = () => {
            if (timer) return;
            timer = setTimeout(() => { timer = 0; syncControls(); }, 100);
          };
          syncControls();
          const obs = new MutationObserver(schedule);
          obs.observe(document.documentElement, { childList: true, subtree: true, attributes: true, attributeFilter: ["class", "style", "hidden"] });
          window.addEventListener("resize", () => { if (timer) { clearTimeout(timer); timer = 0; } syncControls(); }, { passive: true });
        }
        if (document.readyState === "loading") {
          document.addEventListener("DOMContentLoaded", boot);
        } else {
          boot();
        }
      })();`, nativeLabel, settingsLabel, isRTL)
}

// isDesktopHTTPSRequest reports whether the client reached us over HTTPS (directly or via a
// TLS-terminating proxy/Cloudflare tunnel), matching internal/auth/handler.go requestIsHTTPS.
func isDesktopHTTPSRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		return true
	}
	return strings.Contains(strings.ToLower(r.Header.Get("CF-Visitor")), `"scheme":"https"`)
}

// HandleDesktopIndex serves the official desktop web index.html with live CSRF injection,
// per-language localization (zh / zh-Hant / en / ja / tr / vi / ko / pt-BR / ru / es / de / fr / id / th / it / pl / ar / uk / he / ms), fast memory caching, and tablet detection redirect.
func (p *Proxy) HandleDesktopIndex(w http.ResponseWriter, r *http.Request) {
	lang := ResolveDesktopLang(r)
	pref := ResolveDesktopLangPref(r)
	isAppEmbed := isDesktopAppEmbedRequest(r)

	isSecureReq := isDesktopHTTPSRequest(r)
	if strings.TrimSpace(r.URL.Query().Get("embed")) != "" {
		if isAppEmbed {
			http.SetCookie(w, &http.Cookie{
				Name:     "mgy_app_embed",
				Value:    "1",
				Path:     "/",
				MaxAge:   86400 * 30,
				SameSite: http.SameSiteLaxMode,
				Secure:   isSecureReq,
			})
		} else {
			http.SetCookie(w, &http.Cookie{
				Name:     "mgy_app_embed",
				Value:    "",
				Path:     "/",
				MaxAge:   -1,
				SameSite: http.SameSiteLaxMode,
				Secure:   isSecureReq,
			})
		}
	}

	// Persist explicit ?lang= override in cookie so subsequent /main.js and RPC calls stay aligned.
	if q := strings.TrimSpace(r.URL.Query().Get("lang")); q != "" {
		isSecure := isSecureReq
		if pref == "auto" {
			http.SetCookie(w, &http.Cookie{
				Name:     DesktopLangCookieName,
				Value:    "",
				Path:     "/",
				MaxAge:   -1,
				SameSite: http.SameSiteLaxMode,
				Secure:   isSecure,
			})
		} else {
			http.SetCookie(w, &http.Cookie{
				Name:     DesktopLangCookieName,
				Value:    pref,
				Path:     "/",
				MaxAge:   86400 * 365,
				SameSite: http.SameSiteLaxMode,
				Secure:   isSecure,
			})
		}
	}

	p.mu.RLock()
	port := p.activePort
	token := p.activeToken
	p.mu.RUnlock()

	if port == 0 {
		p.maybeWakeStatusBackgroundRescan("disconnected")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		w.Header().Set("Vary", "Cookie, Accept-Language")
		w.Header().Set("X-Mgy-Desktop-Status", "upstream_starting")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(desktopConnectingSplashHTML(lang))
		return
	}

	effectiveToken := token
	if effectiveToken == "" {
		effectiveToken = "headless-csrf-token"
	}

	isRelay := e2ee.IsRelayTransport(r.Context())
	cacheKey := lang + "|" + pref
	if isRelay {
		cacheKey += "|relay"
	}
	if isAppEmbed {
		cacheKey += "|embed"
	}

	// Fast path: serve cached transformed HTML if upstream port, token, lang, and pref are unchanged
	desktopIndexCacheMu.RLock()
	if desktopIndexCachePort == port && desktopIndexCacheToken == token {
		if cachedBytes, ok := desktopIndexCacheHTML[cacheKey]; ok && len(cachedBytes) > 0 {
			desktopIndexCacheMu.RUnlock()

			outBytes := bytes.Replace(cachedBytes, []byte("__MGY_SRV_MS__"), []byte(strconv.FormatInt(time.Now().UnixMilli(), 10)), 1)
			http.SetCookie(w, &http.Cookie{
				Name:     "csrfToken",
				Value:    effectiveToken,
				Path:     "/",
				SameSite: http.SameSiteLaxMode,
				Secure:   isSecureReq,
			})
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
			w.Header().Set("Vary", "Cookie, Accept-Language")
			w.Header().Set("Content-Length", strconv.Itoa(len(outBytes)))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(outBytes)
			return
		}
	}
	desktopIndexCacheMu.RUnlock()

	targetURL := p.upstreamURL(port, "/")
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, targetURL, nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}

	resp, err := p.shortClient.Do(req)
	if err != nil {
		http.Error(w, "Upstream language_server error: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
			// Upstream (e.g. headless agy CLI or IDE build without embedded Workbench HTML)
			// does not serve Desktop Web at /; redirect cleanly to PWA instead of caching 404.
			w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
			w.Header().Set("X-Mgy-Desktop-Status", "unsupported_upstream")
			if isAppEmbed {
				http.Error(w, "desktop_workbench_unsupported_upstream", http.StatusConflict)
				return
			}
			http.Redirect(w, r, "/?view=pwa", http.StatusFound)
			return
		}
		http.Error(w, fmt.Sprintf("Upstream desktop index returned HTTP %d", resp.StatusCode), http.StatusBadGateway)
		return
	}

	const maxDesktopIndexBytes = 4 << 20
	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxDesktopIndexBytes+1))
	if err != nil {
		http.Error(w, "Failed to read upstream response: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if len(bodyBytes) > maxDesktopIndexBytes {
		http.Error(w, "Upstream desktop index exceeds size limit", http.StatusBadGateway)
		return
	}

	htmlStr := string(bodyBytes)

	// 1. Ensure fresh CSRF token is injected into window.__APP_CONFIG__
	safeTokenJSON := marshalSafeInlineJSString(effectiveToken)
	htmlStr = reDesktopCSRF.ReplaceAllLiteralString(htmlStr, `"csrfToken":`+safeTokenJSON)

	// Set cookie so ConnectRPC client and WebSocket can read it
	http.SetCookie(w, &http.Cookie{
		Name:     "csrfToken",
		Value:    effectiveToken,
		Path:     "/",
		SameSite: http.SameSiteLaxMode,
		Secure:   isSecureReq,
	})

	// 2. Align productName to Multigravity in window.__APP_CONFIG__ and sync BCP 47 locale
	//    (never setting devMode) so upstream native i18n aligns when enabled.
	htmlStr = reDesktopProduct.ReplaceAllString(htmlStr, `"productName":"multigravity"`)
	if !l10nDisabled("bundle") {
		htmlStr = injectDesktopAppConfigLocale(htmlStr, upstreamDesktopI18nLocale(lang))
	}

	// 3. Align page title
	htmlStr = reDesktopTitle.ReplaceAllString(htmlStr, "<title>Multigravity</title>")

	// 4. Set <html lang="..."> matching resolved Desktop Web Console language
	htmlLang := "en"
	manifestHref := "/manifest-en.json"
	switch lang {
	case i18n.LangZh:
		htmlLang = "zh-CN"
		manifestHref = "/manifest.json"
	case i18n.LangZhHant:
		htmlLang = "zh-Hant"
		manifestHref = "/manifest-zh-hant.json"
	case i18n.LangJa:
		htmlLang = "ja"
		manifestHref = "/manifest-ja.json"
	case i18n.LangTr:
		htmlLang = "tr"
		manifestHref = "/manifest-tr.json"
	case i18n.LangVi:
		htmlLang = "vi"
		manifestHref = "/manifest-vi.json"
	case i18n.LangKo:
		htmlLang = "ko"
		manifestHref = "/manifest-ko.json"
	case i18n.LangPtBR:
		htmlLang = "pt-BR"
		manifestHref = "/manifest-pt-br.json"
	case i18n.LangRu:
		htmlLang = "ru"
		manifestHref = "/manifest-ru.json"
	case i18n.LangEs:
		htmlLang = "es"
		manifestHref = "/manifest-es.json"
	case i18n.LangDe:
		htmlLang = "de"
		manifestHref = "/manifest-de.json"
	case i18n.LangFr:
		htmlLang = "fr"
		manifestHref = "/manifest-fr.json"
	case i18n.LangId:
		htmlLang = "id"
		manifestHref = "/manifest-id.json"
	case i18n.LangTh:
		htmlLang = "th"
		manifestHref = "/manifest-th.json"
	case i18n.LangIt:
		htmlLang = "it"
		manifestHref = "/manifest-it.json"
	case i18n.LangPl:
		htmlLang = "pl"
		manifestHref = "/manifest-pl.json"
	case i18n.LangAr:
		htmlLang = "ar"
		manifestHref = "/manifest-ar.json"
	case i18n.LangUk:
		htmlLang = "uk"
		manifestHref = "/manifest-uk.json"
	case i18n.LangHe:
		htmlLang = "he"
		manifestHref = "/manifest-he.json"
	case i18n.LangMs:
		htmlLang = "ms"
		manifestHref = "/manifest-ms.json"
	}
	htmlStr = strings.Replace(htmlStr, `<html lang="en">`, fmt.Sprintf(`<html lang="%s">`, htmlLang), 1)

	// 5. Remove blocking external preconnect & stylesheet links to Google font & gstatic CDNs
	htmlStr = reDesktopPreconnect.ReplaceAllString(htmlStr, "")
	htmlStr = reDesktopFontPreconnect.ReplaceAllString(htmlStr, "")
	htmlStr = reDesktopFontStylesheet.ReplaceAllString(htmlStr, "")

	// 6. Cache-busting + language-keyed query parameters on static assets
	//    (matches both bare paths in <=2.41 and hashed ?v=<hash> paths introduced in 2.42.0)
	htmlStr = reDesktopMainJSSrc.ReplaceAllLiteralString(htmlStr, fmt.Sprintf(`src="/main.js?v=%s&lang=%s"`, desktopAssetVersion, lang))
	htmlStr = reDesktopPrismJSSrc.ReplaceAllLiteralString(htmlStr, fmt.Sprintf(`src="/prism_bundle.js?v=%s"`, desktopAssetVersion))
	htmlStr = reDesktopJetboxCSSHref.ReplaceAllLiteralString(htmlStr, fmt.Sprintf(`href="/jetbox.css?v=%s"`, desktopAssetVersion))
	htmlStr = reDesktopTailwindCSSRef.ReplaceAllLiteralString(htmlStr, fmt.Sprintf(`href="/compiled_tailwind.css?v=%s"`, desktopAssetVersion))

	// 7. Icons, metadata, system font fallback, E2EE transport shim, bootstrap, telemetry/font blocker,
	//    ancestor-safe text interceptor, lang switcher, zh-only legacy theme migration, rpc-mux, and immutable external bundle
	themePresetFix := ""
	if lang == i18n.LangZh {
		themePresetFix = desktopThemePresetFixJS
	}
	bundleVer := getDesktopBundle().version
	forceE2EEScript := ""
	if isRelay {
		forceE2EEScript = "    <script>window.__MGY_FORCE_E2EE__ = true;</script>\n"
	}
	appEmbedFlagLine := ""
	if isAppEmbed {
		appEmbedFlagLine = "\n      window.__MGY_APP_EMBED__ = true;"
	}
	multigravityIconsMeta := `    <link rel="icon" type="image/x-icon" href="/favicon.ico?v=4" />
    <link rel="icon" type="image/png" sizes="32x32" href="/icons/favicon-32.png?v=4" />
    <link rel="icon" type="image/png" sizes="192x192" href="/icons/icon-192.png?v=4" />
    <link rel="apple-touch-icon" href="/icons/apple-touch-icon.png?v=4" />
    <link rel="manifest" href="` + manifestHref + `" />
    <meta name="apple-mobile-web-app-title" content="Multigravity" />
    <meta name="apple-mobile-web-app-capable" content="yes" />
    <meta name="apple-mobile-web-app-status-bar-style" content="black-translucent" />
    <meta name="theme-color" content="#f5f5f7" media="(prefers-color-scheme: light)" />
    <meta name="theme-color" content="#131313" media="(prefers-color-scheme: dark)" />
    <style id="mgy-system-fonts-css">:root,body{--font-sans:-apple-system,BlinkMacSystemFont,"SF Pro Text","PingFang SC","Hiragino Sans GB","Microsoft YaHei","Segoe UI",sans-serif;--font-family:-apple-system,BlinkMacSystemFont,"SF Pro Text","PingFang SC","Hiragino Sans GB","Microsoft YaHei","Segoe UI",sans-serif;}body{font-family:-apple-system,BlinkMacSystemFont,"SF Pro Text","PingFang SC","Hiragino Sans GB","Microsoft YaHei","Segoe UI",sans-serif;}</style>
` + forceE2EEScript + `    <script src="/js/e2ee.js?v=17"></script>
    <script>
      window.__MGY_DESKTOP_LANG__ = ` + marshalSafeInlineJSString(lang) + `;` + appEmbedFlagLine + `
      // Sync remote browser clock offset against this gateway host so live elapsed timers (0s / Thinking for Ns) never freeze when client/server clocks differ.
      (() => {
        const srvMs = __MGY_SRV_MS__;
        const diff = srvMs - Date.now();
        window.__MGY_CLOCK_OFFSET_MS__ = Math.abs(diff) > 1500 ? diff : 0;
        window.__mgyServerNow = function() { return Date.now() + (window.__MGY_CLOCK_OFFSET_MS__ || 0); };
      })();
      // Ensure csrfToken cookie is present even when HTML was decrypted inside E2EE RPC (where Set-Cookie is stripped)
      (() => {
        try {
          const tok = ` + safeTokenJSON + `;
          if (tok) {
            document.cookie = "csrfToken=" + encodeURIComponent(tok) + "; Path=/; SameSite=Lax" + (location.protocol === "https:" ? "; Secure" : "");
          }
          if ("serviceWorker" in navigator && location.protocol === "https:" && window.__MGY_E2EE__ && window.__MGY_E2EE__.isRelayOrigin && window.__MGY_E2EE__.isRelayOrigin()) {
            navigator.serviceWorker.register("/sw.js").then(() => {
              if (window.__MGY_E2EE__ && window.__MGY_E2EE__.syncSW) window.__MGY_E2EE__.syncSW();
            }).catch(() => {});
          }
        } catch (_) {}
      })();
      // Seamless iPadOS tablet detection: if masquerading as Mac desktop UA with touch points, redirect to PWA
      // unless explicit desktop view mode or embedded app workbench is active.
      if (navigator.maxTouchPoints > 1 && !/Windows|Linux/.test(navigator.userAgent) && !location.search.includes("view=") && !/(?:^|;\s*)agy_view_mode=desktop(?:;|$)/.test(document.cookie) && !window.__MGY_APP_EMBED__) {
        location.replace("/?view=pwa");
      }
      // Proactively prevent trapping on /onboarding?login=true
      (() => {
        function sanitizeRedirect(raw) {
          if (typeof raw !== "string" || !raw.startsWith("/") || raw.startsWith("//") || raw.startsWith("/\\") || raw.startsWith("/onboarding")) {
            return "/";
          }
          try {
            const parsed = new URL(raw, location.origin);
            if (parsed.origin !== location.origin || !parsed.pathname.startsWith("/") || parsed.pathname.startsWith("//") || parsed.pathname === "/onboarding" || parsed.pathname.startsWith("/onboarding/")) {
              return "/";
            }
            return parsed.pathname + parsed.search + parsed.hash;
          } catch (_) {
            return "/";
          }
        }
        if (location.pathname === "/onboarding") {
          const q = new URLSearchParams(location.search);
          location.replace(sanitizeRedirect(q.get("redirect")));
        }
        const origPush = history.pushState.bind(history);
        const origReplace = history.replaceState.bind(history);
        history.pushState = function(state, unused, url) {
          if (typeof url === "string" && url.includes("/onboarding")) {
            try {
              const u = new URL(url, location.origin);
              return origPush(state, unused, sanitizeRedirect(u.searchParams.get("redirect")));
            } catch (_) {
              return origPush(state, unused, "/");
            }
          }
          return origPush(state, unused, url);
        };
        history.replaceState = function(state, unused, url) {
          if (typeof url === "string" && url.includes("/onboarding")) {
            try {
              const u = new URL(url, location.origin);
              return origReplace(state, unused, sanitizeRedirect(u.searchParams.get("redirect")));
            } catch (_) {
              return origReplace(state, unused, "/");
            }
          }
          return origReplace(state, unused, url);
        };
      })();
      // Telemetry & external Google Fonts fast-stub (blocks runtime-inserted Google Fonts <link> + network calls so zero .woff2 requests leave the browser)
      (() => {
        const blocked = ['play.google.com', 'fonts.googleapis.com', 'fonts.gstatic.com'];
        const origFetch = window.fetch;
        window.fetch = function(input, init) {
          const url = typeof input === 'string' ? input : (input && input.url ? input.url : '');
          if (blocked.some(b => url.includes(b))) {
            return Promise.resolve(new Response('{}', { status: 200, headers: { 'Content-Type': 'application/json' } }));
          }
          // Append resolved Desktop language + cache-buster on upstream /i18n/*.json fetches so
          // browsers that previously cached legacy mgy /i18n/ packs as immutable self-heal immediately
          // and E2EE-bypassed relay requests stay aligned with window.__MGY_DESKTOP_LANG__.
          if (url) {
            try {
              const parsed = new URL(url, location.origin);
              if (parsed.origin === location.origin && parsed.pathname.startsWith('/i18n/') && parsed.pathname.endsWith('.json')) {
                parsed.searchParams.set('lang', window.__MGY_DESKTOP_LANG__ || 'en');
                parsed.searchParams.set('_mgy_i18n', '1');
                const busted = parsed.pathname + parsed.search;
                if (typeof input === 'string' || (typeof URL !== 'undefined' && input instanceof URL)) {
                  return origFetch.call(this, busted, init);
                }
                if (typeof Request !== 'undefined' && input instanceof Request) {
                  return origFetch.call(this, new Request(busted, input), init);
                }
              }
            } catch (_) {}
          }
          return origFetch.apply(this, arguments);
        };
        if (navigator.sendBeacon) {
          const origBeacon = navigator.sendBeacon.bind(navigator);
          navigator.sendBeacon = function(url, data) {
            if (typeof url === 'string' && blocked.some(b => url.includes(b))) return true;
            return origBeacon(url, data);
          };
        }
        function isBlockedFontLink(node) {
          if (!node || node.nodeType !== 1 || node.tagName !== 'LINK') return false;
          const href = String((typeof node.getAttribute === 'function' ? node.getAttribute('href') : '') || node.href || '');
          return node.id === 'agy-new-themes-fonts' || href.includes('fonts.googleapis.com') || href.includes('fonts.gstatic.com');
        }
        function stubFontLinkLoad(node) {
          const fire = () => {
            try { node.dispatchEvent(new Event('load')); } catch (_) {}
            try { if (typeof node.onload === 'function') node.onload(new Event('load')); } catch (_) {}
          };
          if (typeof queueMicrotask === 'function') queueMicrotask(fire);
          else setTimeout(fire, 0);
        }
        const origAppendChild = Node.prototype.appendChild;
        Node.prototype.appendChild = function(child) {
          if (isBlockedFontLink(child)) {
            stubFontLinkLoad(child);
            return child;
          }
          return origAppendChild.call(this, child);
        };
        const origInsertBefore = Node.prototype.insertBefore;
        Node.prototype.insertBefore = function(child, refNode) {
          if (isBlockedFontLink(child)) {
            stubFontLinkLoad(child);
            return child;
          }
          return origInsertBefore.call(this, child, refNode);
        };
        if (Element.prototype && typeof Element.prototype.append === 'function') {
          const origAppend = Element.prototype.append;
          Element.prototype.append = function() {
            const kept = [];
            for (let i = 0; i < arguments.length; i++) {
              const arg = arguments[i];
              if (isBlockedFontLink(arg)) {
                stubFontLinkLoad(arg);
              } else {
                kept.push(arg);
              }
            }
            if (kept.length === 0) return;
            return origAppend.apply(this, kept);
          };
        }
      })();
` + desktopTextInterceptorJS(lang) + "\n" + desktopLangSwitcherJS(lang, pref) + func() string {
		if !isAppEmbed {
			return ""
		}
		return "\n" + desktopAppEmbedBridgeJS(lang)
	}() + `
    </script>
    <script>` + themePresetFix + desktopRPCMuxJS + desktopSidecarIframeShimJS + `</script>
    <script defer src="/gateway/desktop-bundle.js?v=` + bundleVer + `"></script>`
	if loc := reDesktopFavicon.FindStringIndex(htmlStr); loc != nil {
		htmlStr = htmlStr[:loc[0]] + multigravityIconsMeta + reDesktopFavicon.ReplaceAllString(htmlStr[loc[1]:], "")
	} else {
		htmlStr = strings.Replace(htmlStr, "<head>", "<head>\n"+multigravityIconsMeta, 1)
	}

	htmlBytes := []byte(htmlStr)
	desktopIndexCacheMu.Lock()
	if desktopIndexCachePort != port || desktopIndexCacheToken != token {
		desktopIndexCacheHTML = make(map[string][]byte)
		desktopIndexCachePort = port
		desktopIndexCacheToken = token
	}
	desktopIndexCacheHTML[cacheKey] = htmlBytes
	desktopIndexCacheMu.Unlock()

	outBytes := bytes.Replace(htmlBytes, []byte("__MGY_SRV_MS__"), []byte(strconv.FormatInt(time.Now().UnixMilli(), 10)), 1)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.Header().Set("Vary", "Cookie, Accept-Language")
	w.Header().Set("Content-Length", strconv.Itoa(len(outBytes)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(outBytes)
}
