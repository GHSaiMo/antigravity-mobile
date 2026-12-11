package auth

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"strings"
	"time"

	"antigravity-mobile/internal/i18n"

	"github.com/skip2/go-qrcode"
)

const (
	// DefaultPairingQRPNGSize is the default pixel width/height for exported pairing QR PNG images.
	DefaultPairingQRPNGSize = 512
)

// EncodePairingQRCodePNG renders uri as a crisp high-contrast PNG QR code with a standard
// 4-module white quiet zone. It performs 100% local generation with zero network calls.
func EncodePairingQRCodePNG(uri string, size int) ([]byte, error) {
	cleanURI := strings.TrimSpace(uri)
	if cleanURI == "" {
		return nil, fmt.Errorf("pairing URI is empty")
	}
	if size <= 0 {
		size = DefaultPairingQRPNGSize
	}
	qr, err := qrcode.New(cleanURI, qrcode.Medium)
	if err != nil {
		return nil, err
	}
	qr.DisableBorder = false
	return qr.PNG(size)
}

// RenderPairingQRCodeSVG renders uri as a compact, resolution-independent vector SVG QR code
// with a guaranteed pure-white background and standard 4-module quiet zone.
func RenderPairingQRCodeSVG(uri string) (string, error) {
	cleanURI := strings.TrimSpace(uri)
	if cleanURI == "" {
		return "", fmt.Errorf("pairing URI is empty")
	}
	qr, err := qrcode.New(cleanURI, qrcode.Medium)
	if err != nil {
		return "", err
	}
	qr.DisableBorder = false
	bits := qr.Bitmap()
	n := len(bits)
	if n == 0 {
		return "", fmt.Errorf("empty QR bitmap")
	}

	var path strings.Builder
	for y, row := range bits {
		for x := 0; x < len(row); {
			if !row[x] {
				x++
				continue
			}
			runStart := x
			for x < len(row) && row[x] {
				x++
			}
			runLen := x - runStart
			fmt.Fprintf(&path, "M%d %dh%dv1h-%dz", runStart, y, runLen, runLen)
		}
	}

	var svg strings.Builder
	fmt.Fprintf(&svg,
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="100%%" height="100%%" role="img" aria-label="Multigravity Pairing QR Code" shape-rendering="crispEdges">`,
		n, n,
	)
	fmt.Fprintf(&svg, `<rect width="%d" height="%d" fill="#ffffff"/>`, n, n)
	fmt.Fprintf(&svg, `<path fill="#000000" d="%s"/>`, path.String())
	svg.WriteString(`</svg>`)
	return svg.String(), nil
}

// PortalURLFromPairingURI extracts the permanent dedicated portal URL
// ("https://<8hex>.multigravity.app") from a pairing URI when it uses an official E2EE relay.
func PortalURLFromPairingURI(uri string) string {
	u, err := url.Parse(strings.TrimSpace(uri))
	if err != nil {
		return ""
	}
	return officialRelayPortalURLFromHost(u.Query().Get("host"))
}

type pairingCardCopy struct {
	htmlLang      string
	pageTitle     string
	badge         string
	heading       string
	subtitle      string
	codeLabel     string
	copyBtn       string
	copiedBtn     string
	copyFail      string
	portalLabel   string
	expiresPrefix string
	expiredBadge  string
	expiredTitle  string
	expiredHint   string
	footer        string
}

func pairingCardCopyFor(lang string) pairingCardCopy {
	switch i18n.NormalizeLang(lang) {
	case i18n.LangZh:
		return pairingCardCopy{
			htmlLang:      "zh-CN",
			pageTitle:     "Multigravity · 扫码配对",
			badge:         "本地生成 · 零外发",
			heading:       "扫码连接 Multigravity",
			subtitle:      "打开手机端 Multigravity App 扫描下方高清二维码，或点击按钮复制配对链接后在 App 中选择「粘贴配对链接」。",
			codeLabel:     "配对码",
			copyBtn:       "复制配对链接",
			copiedBtn:     "已复制配对链接",
			copyFail:      "自动复制失败，请手动复制下方链接",
			portalLabel:   "专属公网域名（PC / 手机浏览器直达）",
			expiresPrefix: "剩余有效期 ",
			expiredBadge:  "已过期",
			expiredTitle:  "配对二维码已过期",
			expiredHint:   "请重新运行 mgy pair -open 获取新的二维码",
			footer:        "此页面由本机 mgy CLI 离线生成，配对码一次性使用，5 分钟后自动失效。",
		}
	case i18n.LangZhHant:
		return pairingCardCopy{
			htmlLang:      "zh-Hant",
			pageTitle:     "Multigravity · 掃碼配對",
			badge:         "本機產生 · 零外送",
			heading:       "掃碼連線 Multigravity",
			subtitle:      "開啟手機端 Multigravity App 掃描下方高解析度 QR Code，或點擊按鈕複製配對連結後在 App 中選擇「貼上配對連結」。",
			codeLabel:     "配對碼",
			copyBtn:       "複製配對連結",
			copiedBtn:     "已複製配對連結",
			copyFail:      "自動複製失敗，請手動複製下方連結",
			portalLabel:   "專屬公網網域（PC / 手機瀏覽器直達）",
			expiresPrefix: "剩餘有效期 ",
			expiredBadge:  "已過期",
			expiredTitle:  "配對 QR Code 已過期",
			expiredHint:   "請重新執行 mgy pair -open 取得新的 QR Code",
			footer:        "此頁面由本機 mgy CLI 離線產生，配對碼僅限單次使用，5 分鐘後自動失效。",
		}
	case i18n.LangJa:
		return pairingCardCopy{
			htmlLang:      "ja",
			pageTitle:     "Multigravity · QR ペアリング",
			badge:         "ローカル生成・外部送信なし",
			heading:       "Multigravity とペアリング",
			subtitle:      "スマホの Multigravity アプリで下の高精細 QR コードをスキャンするか、ペアリングリンクをコピーしてアプリに貼り付けてください。",
			codeLabel:     "ペアリングコード",
			copyBtn:       "ペアリングリンクをコピー",
			copiedBtn:     "リンクをコピーしました",
			copyFail:      "コピーに失敗しました。下のリンクを手動でコピーしてください",
			portalLabel:   "専用 Web URL（PC / スマホブラウザ直通）",
			expiresPrefix: "有効期限 残り ",
			expiredBadge:  "期限切れ",
			expiredTitle:  "QR コードの有効期限が切れました",
			expiredHint:   "mgy pair -open を再実行して新しい QR コードを発行してください",
			footer:        "このページはローカルの mgy CLI でオフライン生成されました。コードは 1 回限り・5 分間有効です。",
		}
	case i18n.LangTr:
		return pairingCardCopy{
			htmlLang:      "tr",
			pageTitle:     "Multigravity · Mobil Eşleştirme",
			badge:         "%100 Yerel · Çevrimdışı Üretildi",
			heading:       "Multigravity ile Eşleştir",
			subtitle:      "Multigravity mobil uygulamasıyla aşağıdaki yüksek çözünürlüklü QR kodu tarayın veya eşleştirme bağlantısını kopyalayıp uygulamada \"Eşleştirme bağlantısını yapıştır\" seçeneğine dokunun.",
			codeLabel:     "Eşleştirme Kodu",
			copyBtn:       "Eşleştirme Bağlantısını Kopyala",
			copiedBtn:     "Eşleştirme Bağlantısı Kopyalandı",
			copyFail:      "Kopyalama başarısız — lütfen aşağıdaki URI'yi elle kopyalayın",
			portalLabel:   "Özel Web URL (PC / Mobil Tarayıcı)",
			expiresPrefix: "Kalan süre: ",
			expiredBadge:  "Süresi Doldu",
			expiredTitle:  "Eşleştirme QR Kodunun Süresi Doldu",
			expiredHint:   "Yeni bir QR kod oluşturmak için mgy pair -open komutunu tekrar çalıştırın",
			footer:        "Yerel mgy CLI tarafından çevrimdışı oluşturuldu. Tek kullanımlık eşleştirme kodu 5 dakika geçerlidir.",
		}
	case i18n.LangVi:
		return pairingCardCopy{
			htmlLang:      "vi",
			pageTitle:     "Multigravity · Ghép nối di động",
			badge:         "100% Cục bộ · Tạo ngoại tuyến",
			heading:       "Quét để ghép nối Multigravity",
			subtitle:      "Quét mã QR sắc nét bên dưới bằng ứng dụng Multigravity hoặc sao chép liên kết ghép nối rồi nhấn \"Dán liên kết ghép nối\" trong ứng dụng.",
			codeLabel:     "Mã ghép nối",
			copyBtn:       "Sao chép liên kết ghép nối",
			copiedBtn:     "Đã sao chép liên kết",
			copyFail:      "Sao chép thất bại — vui lòng sao chép URI bên dưới thủ công",
			portalLabel:   "URL Web riêng (Trình duyệt PC / Di động)",
			expiresPrefix: "Hết hạn sau ",
			expiredBadge:  "Đã hết hạn",
			expiredTitle:  "Mã QR ghép nối đã hết hạn",
			expiredHint:   "Chạy lại mgy pair -open để tạo mã QR mới",
			footer:        "Được tạo ngoại tuyến bởi mgy CLI cục bộ. Mã ghép nối dùng một lần có hiệu lực trong 5 phút.",
		}
	case i18n.LangKo:
		return pairingCardCopy{
			htmlLang:      "ko",
			pageTitle:     "Multigravity · 모바일 페어링",
			badge:         "100% 로컬 · 오프라인 생성",
			heading:       "스캔하여 Multigravity 페어링",
			subtitle:      "Multigravity 모바일 앱으로 아래 고해상도 QR 코드를 스캔하거나 페어링 링크를 복사해 앱에서 \"페어링 링크 붙여넣기\"를 누르세요.",
			codeLabel:     "페어링 코드",
			copyBtn:       "페어링 링크 복사",
			copiedBtn:     "페어링 링크를 복사했어요",
			copyFail:      "복사 실패 — 아래 URI를 직접 복사해 주세요",
			portalLabel:   "전용 웹 URL (PC / 모바일 브라우저)",
			expiresPrefix: "만료까지 ",
			expiredBadge:  "만료됨",
			expiredTitle:  "페어링 QR 코드가 만료되었어요",
			expiredHint:   "새 QR 코드를 생성하려면 mgy pair -open을 다시 실행하세요",
			footer:        "로컬 mgy CLI에서 오프라인으로 생성되었어요. 일회용 페어링 코드는 5분간 유효해요.",
		}
	case i18n.LangPtBR:
		return pairingCardCopy{
			htmlLang:      "pt-BR",
			pageTitle:     "Multigravity · Pareamento Móvel",
			badge:         "100% Local · Gerado Offline",
			heading:       "Escaneie para parear o Multigravity",
			subtitle:      "Escaneie o QR code abaixo com o app Multigravity ou copie o link de pareamento e toque em \"Colar link de pareamento\" no app.",
			codeLabel:     "Código de pareamento",
			copyBtn:       "Copiar link de pareamento",
			copiedBtn:     "Link de pareamento copiado",
			copyFail:      "Falha ao copiar — copie o URI abaixo manualmente",
			portalLabel:   "URL Web dedicada (Navegador PC / Celular)",
			expiresPrefix: "Expira em ",
			expiredBadge:  "Expirado",
			expiredTitle:  "QR Code de pareamento expirado",
			expiredHint:   "Execute mgy pair -open novamente para gerar um novo QR code",
			footer:        "Gerado offline pelo mgy CLI local. Código de uso único válido por 5 minutos.",
		}
	case i18n.LangRu:
		return pairingCardCopy{
			htmlLang:      "ru",
			pageTitle:     "Multigravity · Мобильное сопряжение",
			badge:         "100% локально · Офлайн-генерация",
			heading:       "Сканируйте для сопряжения с Multigravity",
			subtitle:      "Отсканируйте QR-код ниже в мобильном приложении Multigravity или скопируйте ссылку и выберите «Вставить ссылку сопряжения» в приложении.",
			codeLabel:     "Код сопряжения",
			copyBtn:       "Скопировать ссылку сопряжения",
			copiedBtn:     "Ссылка сопряжения скопирована",
			copyFail:      "Не удалось скопировать — скопируйте URI ниже вручную",
			portalLabel:   "Выделенный веб-адрес (браузер ПК / телефона)",
			expiresPrefix: "Истекает через ",
			expiredBadge:  "Истёк",
			expiredTitle:  "Срок действия QR-кода истёк",
			expiredHint:   "Выполните mgy pair -open снова, чтобы получить новый QR-код",
			footer:        "Создано офлайн локальной утилитой mgy CLI. Одноразовый код действует 5 минут.",
		}
	case i18n.LangEs:
		return pairingCardCopy{
			htmlLang:      "es",
			pageTitle:     "Multigravity · Vinculación móvil",
			badge:         "100% local · Generado sin conexión",
			heading:       "Escanea para vincular Multigravity",
			subtitle:      "Escanea el código QR de abajo con la app móvil Multigravity o copia el enlace de vinculación y pulsa \"Pegar enlace de vinculación\" en la app.",
			codeLabel:     "Código de vinculación",
			copyBtn:       "Copiar enlace de vinculación",
			copiedBtn:     "Enlace de vinculación copiado",
			copyFail:      "Error al copiar — copia el URI de abajo manualmente",
			portalLabel:   "URL web dedicada (Navegador PC / Móvil)",
			expiresPrefix: "Caduca en ",
			expiredBadge:  "Caducado",
			expiredTitle:  "Código QR de vinculación caducado",
			expiredHint:   "Ejecuta mgy pair -open de nuevo para generar un nuevo código QR",
			footer:        "Generado sin conexión por mgy CLI local. Código de un solo uso válido por 5 minutos.",
		}
	case i18n.LangDe:
		return pairingCardCopy{
			htmlLang:      "de",
			pageTitle:     "Multigravity · Mobile Kopplung",
			badge:         "100% lokal · Offline generiert",
			heading:       "Zum Koppeln mit Multigravity scannen",
			subtitle:      "Scanne den scharfen QR-Code unten mit der Multigravity-App oder kopiere den Kopplungslink und tippe in der App auf „Kopplungslink einfügen“.",
			codeLabel:     "Kopplungscode",
			copyBtn:       "Kopplungslink kopieren",
			copiedBtn:     "Kopplungslink kopiert",
			copyFail:      "Kopieren fehlgeschlagen — bitte die URI unten manuell kopieren",
			portalLabel:   "Dedizierte Web-URL (PC-/Mobilbrowser)",
			expiresPrefix: "Läuft ab in ",
			expiredBadge:  "Abgelaufen",
			expiredTitle:  "Kopplungs-QR-Code abgelaufen",
			expiredHint:   "Führe mgy pair -open erneut aus, um einen neuen QR-Code zu erzeugen",
			footer:        "Offline von der lokalen mgy CLI generiert. Einmal-Kopplungscode, 5 Minuten gültig.",
		}
	case i18n.LangFr:
		return pairingCardCopy{
			htmlLang:      "fr",
			pageTitle:     "Multigravity · Appairage mobile",
			badge:         "100 % local · Généré hors ligne",
			heading:       "Scanner pour appairer Multigravity",
			subtitle:      "Scannez le QR code ci-dessous avec l'application mobile Multigravity, ou copiez le lien d'appairage puis appuyez sur « Coller le lien d'appairage » dans l'application.",
			codeLabel:     "Code d'appairage",
			copyBtn:       "Copier le lien d'appairage",
			copiedBtn:     "Lien d'appairage copié",
			copyFail:      "Échec de la copie — veuillez copier l'URI ci-dessous manuellement",
			portalLabel:   "URL Web dédiée (navigateur PC / mobile)",
			expiresPrefix: "Expire dans ",
			expiredBadge:  "Expiré",
			expiredTitle:  "QR code d'appairage expiré",
			expiredHint:   "Relancez mgy pair -open pour générer un nouveau QR code",
			footer:        "Généré hors ligne par la CLI locale mgy. Code à usage unique valable 5 minutes.",
		}
	case i18n.LangId:
		return pairingCardCopy{
			htmlLang:      "id",
			pageTitle:     "Multigravity · Pemasangan Mobile",
			badge:         "100% Lokal · Dibuat Offline",
			heading:       "Pindai untuk Memasang Multigravity",
			subtitle:      "Pindai kode QR di bawah dengan aplikasi mobile Multigravity, atau salin tautan pemasangan lalu ketuk \"Tempel tautan pemasangan\" di aplikasi.",
			codeLabel:     "Kode Pemasangan",
			copyBtn:       "Salin Tautan Pemasangan",
			copiedBtn:     "Tautan Pemasangan Disalin",
			copyFail:      "Gagal menyalin — salin URI di bawah secara manual",
			portalLabel:   "URL Web Khusus (Browser PC / Ponsel)",
			expiresPrefix: "Berakhir dalam ",
			expiredBadge:  "Kedaluwarsa",
			expiredTitle:  "Kode QR Pemasangan Kedaluwarsa",
			expiredHint:   "Jalankan lagi mgy pair -open untuk membuat kode QR baru",
			footer:        "Dibuat secara offline oleh mgy CLI lokal. Kode pemasangan sekali pakai berlaku 5 menit.",
		}
	case i18n.LangTh:
		return pairingCardCopy{
			htmlLang:      "th",
			pageTitle:     "Multigravity · จับคู่มือถือ",
			badge:         "สร้างในเครื่อง 100% · ออฟไลน์",
			heading:       "สแกนเพื่อจับคู่ Multigravity",
			subtitle:      "สแกนคิวอาร์โค้ดด้านล่างด้วยแอป Multigravity บนมือถือ หรือคัดลอกลิงก์จับคู่แล้วแตะ \"วางลิงก์จับคู่\" ในแอป",
			codeLabel:     "รหัสจับคู่",
			copyBtn:       "คัดลอกลิงก์จับคู่",
			copiedBtn:     "คัดลอกลิงก์จับคู่แล้ว",
			copyFail:      "คัดลอกไม่สำเร็จ — โปรดคัดลอก URI ด้านล่างด้วยตนเอง",
			portalLabel:   "URL เว็บเฉพาะ (เบราว์เซอร์ PC / มือถือ)",
			expiresPrefix: "หมดอายุใน ",
			expiredBadge:  "หมดอายุแล้ว",
			expiredTitle:  "คิวอาร์โค้ดจับคู่หมดอายุแล้ว",
			expiredHint:   "รัน mgy pair -open อีกครั้งเพื่อสร้างคิวอาร์โค้ดใหม่",
			footer:        "สร้างแบบออฟไลน์โดย mgy CLI ในเครื่อง รหัสจับคู่ใช้ได้ครั้งเดียวภายใน 5 นาที",
		}
	case i18n.LangIt:
		return pairingCardCopy{
			htmlLang:      "it",
			pageTitle:     "Multigravity · Associazione mobile",
			badge:         "100% locale · Generato offline",
			heading:       "Scansiona per associare Multigravity",
			subtitle:      "Scansiona il codice QR nitido qui sotto con l'app mobile Multigravity, oppure copia il link di associazione e tocca \"Incolla link di associazione\" nell'app.",
			codeLabel:     "Codice di associazione",
			copyBtn:       "Copia link di associazione",
			copiedBtn:     "Link di associazione copiato",
			copyFail:      "Copia non riuscita — copia manualmente l'URI qui sotto",
			portalLabel:   "URL Web dedicato (Browser PC / Mobile)",
			expiresPrefix: "Scade tra ",
			expiredBadge:  "Scaduto",
			expiredTitle:  "Codice QR di associazione scaduto",
			expiredHint:   "Esegui nuovamente mgy pair -open per generare un nuovo codice QR",
			footer:        "Generato offline dalla CLI locale mgy. Codice monouso valido per 5 minuti.",
		}
	case i18n.LangPl:
		return pairingCardCopy{
			htmlLang:      "pl",
			pageTitle:     "Multigravity · Parowanie mobilne",
			badge:         "100% lokalnie · Wygenerowano offline",
			heading:       "Zeskanuj, aby sparować Multigravity",
			subtitle:      "Zeskanuj poniższy wyraźny kod QR w aplikacji mobilnej Multigravity lub skopiuj link parowania i wybierz „Wklej link parowania” w aplikacji.",
			codeLabel:     "Kod parowania",
			copyBtn:       "Kopiuj link parowania",
			copiedBtn:     "Skopiowano link parowania",
			copyFail:      "Kopiowanie nie powiodło się — skopiuj poniższy URI ręcznie",
			portalLabel:   "Dedykowany adres Web (Przeglądarka PC / Mobilna)",
			expiresPrefix: "Wygasa za ",
			expiredBadge:  "Wygasł",
			expiredTitle:  "Kod QR parowania wygasł",
			expiredHint:   "Uruchom ponownie mgy pair -open, aby wygenerować nowy kod QR",
			footer:        "Wygenerowano offline przez lokalne CLI mgy. Jednorazowy kod parowania ważny przez 5 minut.",
		}
	case i18n.LangAr:
		return pairingCardCopy{
			htmlLang:      "ar",
			pageTitle:     "Multigravity · إقران الجوال",
			badge:         "100% محلي · مولّد دون اتصال",
			heading:       "امسح لإقران Multigravity",
			subtitle:      "امسح رمز QR الواضح أدناه عبر تطبيق Multigravity على الجوال، أو انسخ رابط الإقران واضغط «لصق رابط الإقران» داخل التطبيق.",
			codeLabel:     "رمز الإقران",
			copyBtn:       "نسخ رابط الإقران",
			copiedBtn:     "تم نسخ رابط الإقران",
			copyFail:      "فشل النسخ — يرجى نسخ الرابط أدناه يدوياً",
			portalLabel:   "رابط الويب المخصص (متصفح الحاسوب / الجوال)",
			expiresPrefix: "ينتهي خلال ",
			expiredBadge:  "منتهي الصلاحية",
			expiredTitle:  "انتهت صلاحية رمز QR للإقران",
			expiredHint:   "أعد تشغيل mgy pair -open لإنشاء رمز QR جديد",
			footer:        "مولّد محلياً دون اتصال عبر mgy CLI. رمز إقران لمرة واحدة صالح لمدة 5 دقائق.",
		}
	case i18n.LangUk:
		return pairingCardCopy{
			htmlLang:      "uk",
			pageTitle:     "Multigravity · Мобільне сполучення",
			badge:         "100% локально · Створено офлайн",
			heading:       "Відскануйте для сполучення з Multigravity",
			subtitle:      "Відскануйте чіткий QR-код нижче в мобільному застосунку Multigravity або скопіюйте URI сполучення й натисніть «Вставити посилання сполучення» в застосунку.",
			codeLabel:     "Код сполучення",
			copyBtn:       "Скопіювати посилання сполучення",
			copiedBtn:     "Посилання сполучення скопійовано",
			copyFail:      "Не вдалося скопіювати — скопіюйте URI нижче вручну",
			portalLabel:   "Виділений веб-URL (браузер ПК / мобільного)",
			expiresPrefix: "Діє ще ",
			expiredBadge:  "Прострочено",
			expiredTitle:  "Термін дії QR-коду сполучення минув",
			expiredHint:   "Запустіть mgy pair -open знову, щоб згенерувати новий QR-код",
			footer:        "Створено офлайн локальним CLI mgy. Одноразовий код сполучення дійсний протягом 5 хвилин.",
		}
	case i18n.LangHe:
		return pairingCardCopy{
			htmlLang:      "he",
			pageTitle:     "Multigravity · צימוד נייד",
			badge:         "100% מקומי · נוצר אופליין",
			heading:       "סרוק לצימוד Multigravity",
			subtitle:      "סרוק את קוד ה-QR החד למטה באפליקציית Multigravity לנייד, או העתק את כתובת הצימוד והקש על \"הדבק קישור צימוד\" באפליקציה.",
			codeLabel:     "קוד צימוד",
			copyBtn:       "העתק קישור צימוד",
			copiedBtn:     "קישור הצימוד הועתק",
			copyFail:      "ההעתקה נכשלה — נא להעתיק את ה-URI למטה ידנית",
			portalLabel:   "כתובת אינטרנט ייעודית (דפדפן מחשב / נייד)",
			expiresPrefix: "פג תוקף בעוד ",
			expiredBadge:  "פג תוקף",
			expiredTitle:  "תוקף קוד ה-QR לצימוד פג",
			expiredHint:   "הפעל שוב mgy pair -open כדי ליצור קוד QR חדש",
			footer:        "נוצר אופליין על ידי כלי ה-CLI המקומי mgy. קוד צימוד חד-פעמי בתוקף ל-5 דקות.",
		}
	case i18n.LangMs:
		return pairingCardCopy{
			htmlLang:      "ms",
			pageTitle:     "Multigravity · Padanan Mudah Alih",
			badge:         "100% Tempatan · Dijana Luar Talian",
			heading:       "Imbas untuk Padankan Multigravity",
			subtitle:      "Imbas kod QR jelas di bawah dengan apl mudah alih Multigravity, atau salin URI padanan dan ketik \"Tampal pautan padanan\" dalam apl.",
			codeLabel:     "Kod Padanan",
			copyBtn:       "Salin Pautan Padanan",
			copiedBtn:     "Pautan Padanan Disalin",
			copyFail:      "Gagal menyalin — sila salin URI di bawah secara manual",
			portalLabel:   "URL Web Khusus (Pelayar PC / Mudah Alih)",
			expiresPrefix: "Tamat tempoh dalam ",
			expiredBadge:  "Tamat tempoh",
			expiredTitle:  "Kod QR Padanan Tamat Tempoh",
			expiredHint:   "Jalankan mgy pair -open semula untuk menjana kod QR baharu",
			footer:        "Dijana secara luar talian oleh CLI mgy tempatan. Kod padanan sekali guna sah selama 5 minit.",
		}
	default:
		return pairingCardCopy{
			htmlLang:      "en",
			pageTitle:     "Multigravity · Mobile Pairing",
			badge:         "100% Local · Offline Generated",
			heading:       "Scan to Pair Multigravity",
			subtitle:      "Scan the crisp QR code below with the Multigravity mobile app, or copy the pairing URI and tap \"Paste pairing link\" in the app.",
			codeLabel:     "Pairing Code",
			copyBtn:       "Copy Pairing Link",
			copiedBtn:     "Pairing Link Copied",
			copyFail:      "Copy failed — please copy the URI below manually",
			portalLabel:   "Dedicated Web URL (PC / Mobile Browser)",
			expiresPrefix: "Expires in ",
			expiredBadge:  "Expired",
			expiredTitle:  "Pairing QR Code Expired",
			expiredHint:   "Run mgy pair -open again to generate a fresh QR code",
			footer:        "Generated offline by local mgy CLI. Single-use pairing code valid for 5 minutes.",
		}
	}
}

// RenderPairingCardHTML generates a self-contained offline HTML pairing card containing a
// resolution-independent vector SVG QR code, live expiration countdown, and one-click URI copy.
func RenderPairingCardHTML(code, uri string, expiresAt time.Time) (string, error) {
	svg, err := RenderPairingQRCodeSVG(uri)
	if err != nil {
		return "", err
	}
	if expiresAt.IsZero() {
		expiresAt = time.Now().Add(DefaultPairingTTL)
	}

	c := pairingCardCopyFor(i18n.GetLang())
	portalURL := PortalURLFromPairingURI(uri)

	uriJSON, err := json.Marshal(strings.TrimSpace(uri))
	if err != nil {
		return "", err
	}
	copiedJSON, _ := json.Marshal(c.copiedBtn)
	copyJSON, _ := json.Marshal(c.copyBtn)
	copyFailJSON, _ := json.Marshal(c.copyFail)
	expiresPrefixJSON, _ := json.Marshal(c.expiresPrefix)
	expiredBadgeJSON, _ := json.Marshal(c.expiredBadge)

	var codeBlock string
	if trimmedCode := strings.TrimSpace(code); trimmedCode != "" {
		codeBlock = fmt.Sprintf(
			`<div class="meta-row"><span class="meta-label">%s</span><code class="meta-code">%s</code></div>`,
			html.EscapeString(c.codeLabel),
			html.EscapeString(trimmedCode),
		)
	}

	var portalBlock string
	if portalURL != "" {
		escPortal := html.EscapeString(portalURL)
		portalBlock = fmt.Sprintf(
			`<div class="portal-box"><span class="meta-label">%s</span><a class="portal-link" href="%s" target="_blank" rel="noopener noreferrer">%s</a></div>`,
			html.EscapeString(c.portalLabel),
			escPortal,
			escPortal,
		)
	}

	htmlDirAttr := ""
	if i18n.IsRTL(c.htmlLang) {
		htmlDirAttr = ` dir="rtl"`
	}

	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="%s"%s>
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light dark">
<title>%s</title>
<style>
  :root {
    color-scheme: light dark;
    --bg: #f5f6f8;
    --card: #ffffff;
    --fg: #18181b;
    --sub: #64748b;
    --line: #e2e8f0;
    --surface: #f8fafc;
    --accent: #4f46e5;
    --accent-hover: #4338ca;
    --ok: #16a34a;
    --warn: #d97706;
    --err: #dc2626;
  }
  @media (prefers-color-scheme: dark) {
    :root {
      --bg: #0f1115;
      --card: #171a21;
      --fg: #f1f5f9;
      --sub: #94a3b8;
      --line: #272c38;
      --surface: #11141a;
      --accent: #6366f1;
      --accent-hover: #818cf8;
      --ok: #22c55e;
      --warn: #f59e0b;
      --err: #f87171;
    }
  }
  * { box-sizing: border-box; }
  body {
    margin: 0;
    min-height: 100vh;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 24px 16px;
    background: var(--bg);
    color: var(--fg);
    font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "PingFang TC", "Hiragino Sans", "Microsoft YaHei", sans-serif;
  }
  .card {
    width: min(440px, 100%%);
    background: var(--card);
    border: 1px solid var(--line);
    border-radius: 20px;
    padding: 28px 26px 24px;
    box-shadow: 0 12px 32px rgba(15, 23, 42, 0.08);
    text-align: center;
  }
  .top-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    margin-bottom: 14px;
    flex-wrap: wrap;
  }
  .pill {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: 12px;
    font-weight: 600;
    padding: 4px 10px;
    border-radius: 999px;
    background: color-mix(in srgb, var(--accent) 12%%, transparent);
    color: var(--accent);
  }
  .timer {
    font-variant-numeric: tabular-nums;
    font-size: 12px;
    font-weight: 600;
    padding: 4px 10px;
    border-radius: 999px;
    background: var(--surface);
    border: 1px solid var(--line);
    color: var(--fg);
  }
  .timer.warn { color: var(--warn); border-color: color-mix(in srgb, var(--warn) 40%%, var(--line)); }
  .timer.expired { color: var(--err); border-color: color-mix(in srgb, var(--err) 40%%, var(--line)); }
  h1 { margin: 0 0 8px; font-size: 21px; font-weight: 700; letter-spacing: -0.01em; }
  .subtitle { margin: 0 0 20px; font-size: 13.5px; line-height: 1.55; color: var(--sub); }
  .qr-stage {
    position: relative;
    width: min(304px, 100%%);
    aspect-ratio: 1 / 1;
    margin: 0 auto 18px;
    padding: 14px;
    background: #ffffff;
    border-radius: 16px;
    border: 1px solid #e2e8f0;
    box-shadow: 0 4px 16px rgba(15, 23, 42, 0.06);
  }
  .qr-stage svg { display: block; width: 100%%; height: 100%%; transition: filter 0.25s ease, opacity 0.25s ease; }
  .qr-stage.expired svg { filter: blur(6px); opacity: 0.22; }
  .expired-overlay {
    position: absolute;
    inset: 0;
    display: none;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 20px;
    border-radius: 16px;
    background: rgba(255, 255, 255, 0.88);
    color: #18181b;
  }
  .qr-stage.expired .expired-overlay { display: flex; }
  .expired-overlay strong { font-size: 15px; color: #dc2626; margin-bottom: 6px; }
  .expired-overlay span { font-size: 12.5px; color: #475569; line-height: 1.5; }
  .meta-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    padding: 10px 12px;
    margin-bottom: 12px;
    border-radius: 10px;
    background: var(--surface);
    border: 1px solid var(--line);
    text-align: left;
  }
  .meta-label { font-size: 12px; color: var(--sub); flex-shrink: 0; }
  .meta-code {
    font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
    font-size: 12.5px;
    color: var(--fg);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  button.copy-btn {
    width: 100%%;
    padding: 12px 16px;
    border: 0;
    border-radius: 12px;
    background: var(--accent);
    color: #ffffff;
    font-size: 14.5px;
    font-weight: 600;
    cursor: pointer;
    transition: background 0.15s ease, transform 0.1s ease;
  }
  button.copy-btn:hover { background: var(--accent-hover); }
  button.copy-btn:active { transform: scale(0.99); }
  button.copy-btn.copied { background: var(--ok); }
  .copy-status { min-height: 18px; margin: 8px 0 0; font-size: 12px; color: var(--sub); }
  .copy-status.err { color: var(--err); }
  .uri-details {
    margin-top: 10px;
    padding: 10px 12px;
    border-radius: 10px;
    background: var(--surface);
    border: 1px solid var(--line);
    text-align: left;
  }
  .uri-text {
    display: block;
    font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
    font-size: 11.5px;
    line-height: 1.45;
    color: var(--sub);
    word-break: break-all;
    user-select: all;
  }
  .portal-box {
    margin-top: 12px;
    padding: 10px 12px;
    border-radius: 10px;
    background: var(--surface);
    border: 1px solid var(--line);
    display: flex;
    flex-direction: column;
    gap: 4px;
    text-align: left;
  }
  .portal-link {
    font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
    font-size: 12.5px;
    color: var(--accent);
    text-decoration: none;
    word-break: break-all;
  }
  .portal-link:hover { text-decoration: underline; }
  .footer {
    margin: 16px 0 0;
    font-size: 11.5px;
    line-height: 1.5;
    color: var(--sub);
  }
</style>
</head>
<body>
<main class="card">
  <div class="top-row">
    <span class="pill">%s</span>
    <span id="timer" class="timer">--:--</span>
  </div>
  <h1>%s</h1>
  <p class="subtitle">%s</p>
  <div id="qrStage" class="qr-stage">
    %s
    <div class="expired-overlay">
      <strong>%s</strong>
      <span>%s</span>
    </div>
  </div>
  %s
  <button id="copyBtn" class="copy-btn" type="button">%s</button>
  <div id="copyStatus" class="copy-status" aria-live="polite"></div>
  <div class="uri-details"><code class="uri-text">%s</code></div>
  %s
  <p class="footer">%s</p>
</main>
<script>
(function () {
  var uri = %s;
  var expiresAtMs = %d;
  var labelCopy = %s;
  var labelCopied = %s;
  var labelCopyFail = %s;
  var expiresPrefix = %s;
  var expiredBadge = %s;

  var timerEl = document.getElementById("timer");
  var qrStage = document.getElementById("qrStage");
  var copyBtn = document.getElementById("copyBtn");
  var copyStatus = document.getElementById("copyStatus");

  function pad(n) { return n < 10 ? "0" + n : String(n); }

  function updateCountdown() {
    var leftSec = Math.floor((expiresAtMs - Date.now()) / 1000);
    if (leftSec <= 0) {
      timerEl.textContent = expiredBadge;
      timerEl.className = "timer expired";
      qrStage.classList.add("expired");
      return false;
    }
    var m = Math.floor(leftSec / 60);
    var s = leftSec %% 60;
    timerEl.textContent = expiresPrefix + pad(m) + ":" + pad(s);
    timerEl.className = leftSec <= 60 ? "timer warn" : "timer";
    return true;
  }

  if (updateCountdown()) {
    var iv = setInterval(function () {
      if (!updateCountdown()) clearInterval(iv);
    }, 1000);
  }

  function fallbackCopy(text) {
    var ta = document.createElement("textarea");
    ta.value = text;
    ta.setAttribute("readonly", "");
    ta.style.position = "fixed";
    ta.style.opacity = "0";
    document.body.appendChild(ta);
    ta.select();
    var ok = false;
    try { ok = document.execCommand("copy"); } catch (_) {}
    document.body.removeChild(ta);
    return ok;
  }

  var resetTimer = null;
  function markCopied() {
    copyBtn.textContent = labelCopied;
    copyBtn.classList.add("copied");
    copyStatus.textContent = "";
    copyStatus.className = "copy-status";
    if (resetTimer) clearTimeout(resetTimer);
    resetTimer = setTimeout(function () {
      copyBtn.textContent = labelCopy;
      copyBtn.classList.remove("copied");
    }, 2200);
  }

  copyBtn.addEventListener("click", function () {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(uri).then(markCopied).catch(function () {
        if (fallbackCopy(uri)) {
          markCopied();
        } else {
          copyStatus.textContent = labelCopyFail;
          copyStatus.className = "copy-status err";
        }
      });
      return;
    }
    if (fallbackCopy(uri)) {
      markCopied();
    } else {
      copyStatus.textContent = labelCopyFail;
      copyStatus.className = "copy-status err";
    }
  });
})();
</script>
</body>
</html>
`,
		html.EscapeString(c.htmlLang),
		htmlDirAttr,
		html.EscapeString(c.pageTitle),
		html.EscapeString(c.badge),
		html.EscapeString(c.heading),
		html.EscapeString(c.subtitle),
		svg,
		html.EscapeString(c.expiredTitle),
		html.EscapeString(c.expiredHint),
		codeBlock,
		html.EscapeString(c.copyBtn),
		html.EscapeString(strings.TrimSpace(uri)),
		portalBlock,
		html.EscapeString(c.footer),
		string(uriJSON),
		expiresAt.UnixMilli(),
		string(copyJSON),
		string(copiedJSON),
		string(copyFailJSON),
		string(expiresPrefixJSON),
		string(expiredBadgeJSON),
	), nil
}
