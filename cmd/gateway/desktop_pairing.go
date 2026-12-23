package main

import (
	"fmt"
	"html"
	"net/http"
	"strconv"

	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/proxy"
)

type desktopPairingCopy struct {
	htmlLang      string
	pageTitle     string
	heading       string
	desc          string
	placeholder   string
	submit        string
	hint          string
	errEmpty      string
	errHttpPrefix string
	errExpired    string
}

func desktopPairingCopyFor(lang string) desktopPairingCopy {
	switch i18n.NormalizeLang(lang) {
	case i18n.LangZh:
		return desktopPairingCopy{
			htmlLang:      "zh-CN",
			pageTitle:     "Multigravity - 设备配对",
			heading:       "需要配对此设备",
			desc:          `网关已开启局域网 / 公网访问验证。请输入配对码或配对链接（<code>agy://pair?...&amp;code=...</code>）后继续使用桌面工作台。`,
			placeholder:   "配对码 / 配对链接",
			submit:        "配对并进入",
			hint:          "配对码可在运行网关的电脑终端查看（二维码下方），或在已配对的手机客户端中生成。",
			errEmpty:      "请输入有效的配对码或配对链接",
			errHttpPrefix: "配对失败 (HTTP ",
			errExpired:    "配对失败，请检查配对码是否过期",
		}
	case i18n.LangZhHant:
		return desktopPairingCopy{
			htmlLang:      "zh-Hant",
			pageTitle:     "Multigravity - 裝置配對",
			heading:       "需要配對此裝置",
			desc:          `閘道已開啟區域網路 / 公網存取驗證。請輸入配對碼或配對連結（<code>agy://pair?...&amp;code=...</code>）後繼續使用桌面工作台。`,
			placeholder:   "配對碼 / 配對連結",
			submit:        "配對並進入",
			hint:          "配對碼可在執行閘道的電腦終端機檢視（QR Code 下方），或在已配對的手機用戶端中產生。",
			errEmpty:      "請輸入有效的配對碼或配對連結",
			errHttpPrefix: "配對失敗 (HTTP ",
			errExpired:    "配對失敗，請檢查配對碼是否過期",
		}
	case i18n.LangJa:
		return desktopPairingCopy{
			htmlLang:      "ja",
			pageTitle:     "Multigravity - デバイスのペアリング",
			heading:       "このデバイスをペアリング",
			desc:          `ゲートウェイで LAN / リモート認証が有効です。ペアリングコードまたはリンク（<code>agy://pair?...&amp;code=...</code>）を入力して続行してください。`,
			placeholder:   "ペアリングコード / リンク",
			submit:        "ペアリングして開始",
			hint:          "ペアリングコードはゲートウェイを起動した PC のターミナル（QR コード下）、またはペアリング済みスマホアプリから確認できます。",
			errEmpty:      "有効なペアリングコードまたはリンクを入力してください",
			errHttpPrefix: "ペアリングに失敗しました (HTTP ",
			errExpired:    "ペアリングに失敗しました。コードの有効期限を確認してください。",
		}
	case i18n.LangTr:
		return desktopPairingCopy{
			htmlLang:      "tr",
			pageTitle:     "Multigravity - Cihaz Eşleştirme",
			heading:       "Bu Cihazı Eşleştir",
			desc:          `Gateway yerel ağ / uzak erişim doğrulaması etkin. Masaüstü çalışma alanına devam etmek için eşleştirme kodunu veya bağlantısını (<code>agy://pair?...&amp;code=...</code>) girin.`,
			placeholder:   "Eşleştirme kodu / bağlantısı",
			submit:        "Eşleştir ve Devam Et",
			hint:          "Eşleştirme kodunu mgy'nin çalıştığı terminalde (QR kodun altında) görebilir veya eşleştirilmiş mobil uygulamadan oluşturabilirsiniz.",
			errEmpty:      "Lütfen geçerli bir eşleştirme kodu veya bağlantısı girin",
			errHttpPrefix: "Eşleştirme başarısız (HTTP ",
			errExpired:    "Eşleştirme başarısız. Kodun süresinin dolup dolmadığını kontrol edin.",
		}
	case i18n.LangVi:
		return desktopPairingCopy{
			htmlLang:      "vi",
			pageTitle:     "Multigravity - Ghép nối thiết bị",
			heading:       "Ghép nối thiết bị này",
			desc:          `Xác thực mạng LAN / truy cập từ xa của Gateway đang bật. Nhập mã ghép nối hoặc liên kết (<code>agy://pair?...&amp;code=...</code>) để tiếp tục vào Workbench máy tính.`,
			placeholder:   "Mã ghép nối / liên kết",
			submit:        "Ghép nối & Tiếp tục",
			hint:          "Xem mã ghép nối trong terminal đang chạy mgy (bên dưới mã QR) hoặc tạo mã từ ứng dụng di động đã ghép nối.",
			errEmpty:      "Vui lòng nhập mã ghép nối hoặc liên kết hợp lệ",
			errHttpPrefix: "Ghép nối thất bại (HTTP ",
			errExpired:    "Ghép nối thất bại. Hãy kiểm tra xem mã đã hết hạn chưa.",
		}
	case i18n.LangKo:
		return desktopPairingCopy{
			htmlLang:      "ko",
			pageTitle:     "Multigravity - 기기 페어링",
			heading:       "이 기기 페어링",
			desc:          `게이트웨이 LAN / 원격 접근 인증이 활성화되어 있어요. 데스크톱 워크벤치를 계속 사용하려면 페어링 코드 또는 링크(<code>agy://pair?...&amp;code=...</code>)를 입력해 주세요.`,
			placeholder:   "페어링 코드 / 링크",
			submit:        "페어링 후 계속",
			hint:          "mgy가 실행 중인 터미널(QR 코드 아래)에서 페어링 코드를 확인하거나, 페어링된 모바일 앱에서 생성할 수 있어요.",
			errEmpty:      "유효한 페어링 코드 또는 링크를 입력해 주세요",
			errHttpPrefix: "페어링 실패 (HTTP ",
			errExpired:    "페어링에 실패했어요. 코드가 만료되었는지 확인해 주세요.",
		}
	case i18n.LangPtBR:
		return desktopPairingCopy{
			htmlLang:      "pt-BR",
			pageTitle:     "Multigravity - Pareamento de dispositivo",
			heading:       "Parear este dispositivo",
			desc:          `A autenticação LAN / remota do Gateway está ativada. Digite um código ou link de pareamento (<code>agy://pair?...&amp;code=...</code>) para continuar no workbench desktop.`,
			placeholder:   "Código / link de pareamento",
			submit:        "Parear e continuar",
			hint:          "Encontre o código no terminal executando o mgy (abaixo do QR code) ou gere um pelo aplicativo móvel já pareado.",
			errEmpty:      "Digite um código ou link de pareamento válido",
			errHttpPrefix: "Falha no pareamento (HTTP ",
			errExpired:    "Falha no pareamento. Verifique se o código expirou.",
		}
	case i18n.LangRu:
		return desktopPairingCopy{
			htmlLang:      "ru",
			pageTitle:     "Multigravity - Сопряжение устройства",
			heading:       "Сопрячь это устройство",
			desc:          `В шлюзе включена аутентификация для LAN / удалённого доступа. Введите код или ссылку сопряжения (<code>agy://pair?...&amp;code=...</code>), чтобы перейти к рабочему пространству.`,
			placeholder:   "Код / ссылка сопряжения",
			submit:        "Сопрячь и продолжить",
			hint:          "Код сопряжения показан в терминале с запущенным mgy (под QR-кодом), либо его можно создать в уже сопряжённом мобильном приложении.",
			errEmpty:      "Введите действительный код или ссылку сопряжения",
			errHttpPrefix: "Ошибка сопряжения (HTTP ",
			errExpired:    "Ошибка сопряжения. Проверьте, не истёк ли срок действия кода.",
		}
	case i18n.LangEs:
		return desktopPairingCopy{
			htmlLang:      "es",
			pageTitle:     "Multigravity - Vinculación de dispositivo",
			heading:       "Vincular este dispositivo",
			desc:          `La autenticación LAN / remota del gateway está activada. Introduce un código o enlace de vinculación (<code>agy://pair?...&amp;code=...</code>) para continuar al workbench de escritorio.`,
			placeholder:   "Código / enlace de vinculación",
			submit:        "Vincular y continuar",
			hint:          "Encuentra el código en el terminal que ejecuta mgy (debajo del código QR) o genera uno desde una app móvil ya vinculada.",
			errEmpty:      "Introduce un código o enlace de vinculación válido",
			errHttpPrefix: "Error de vinculación (HTTP ",
			errExpired:    "Error de vinculación. Comprueba si el código ha caducado.",
		}
	case i18n.LangDe:
		return desktopPairingCopy{
			htmlLang:      "de",
			pageTitle:     "Multigravity - Gerätekopplung",
			heading:       "Dieses Gerät koppeln",
			desc:          `Die LAN-/Fernzugriffs-Authentifizierung des Gateways ist aktiv. Gib einen Kopplungscode oder -link (<code>agy://pair?...&amp;code=...</code>) ein, um zur Desktop-Workbench fortzufahren.`,
			placeholder:   "Kopplungscode / -link",
			submit:        "Koppeln & fortfahren",
			hint:          "Den Kopplungscode findest du im Terminal von mgy (unter dem QR-Code) oder kannst ihn in einer gekoppelten Mobil-App erzeugen.",
			errEmpty:      "Bitte einen gültigen Kopplungscode oder -link eingeben",
			errHttpPrefix: "Kopplung fehlgeschlagen (HTTP ",
			errExpired:    "Kopplung fehlgeschlagen. Prüfe, ob der Code abgelaufen ist.",
		}
	case i18n.LangFr:
		return desktopPairingCopy{
			htmlLang:      "fr",
			pageTitle:     "Multigravity - Appairage d'appareil",
			heading:       "Appairer cet appareil",
			desc:          `L'authentification LAN / distante de la passerelle est activée. Saisissez un code ou un lien d'appairage (<code>agy://pair?...&amp;code=...</code>) pour accéder au Workbench bureau.`,
			placeholder:   "Code / lien d'appairage",
			submit:        "Appairer et continuer",
			hint:          "Le code d'appairage s'affiche dans le terminal exécutant mgy (sous le QR code), ou peut être généré depuis une application mobile déjà appairée.",
			errEmpty:      "Veuillez saisir un code ou un lien d'appairage valide",
			errHttpPrefix: "Échec de l'appairage (HTTP ",
			errExpired:    "Échec de l'appairage. Vérifiez si le code a expiré.",
		}
	case i18n.LangId:
		return desktopPairingCopy{
			htmlLang:      "id",
			pageTitle:     "Multigravity - Pemasangan Perangkat",
			heading:       "Pasangkan Perangkat Ini",
			desc:          `Autentikasi LAN / akses jarak jauh gateway aktif. Masukkan kode atau tautan pemasangan (<code>agy://pair?...&amp;code=...</code>) untuk melanjutkan ke Workbench desktop.`,
			placeholder:   "Kode / tautan pemasangan",
			submit:        "Pasangkan & Lanjutkan",
			hint:          "Temukan kode pemasangan di terminal yang menjalankan mgy (di bawah kode QR) atau buat kode dari aplikasi seluler yang sudah terpasang.",
			errEmpty:      "Masukkan kode atau tautan pemasangan yang valid",
			errHttpPrefix: "Pemasangan gagal (HTTP ",
			errExpired:    "Pemasangan gagal. Periksa apakah kode sudah kedaluwarsa.",
		}
	case i18n.LangTh:
		return desktopPairingCopy{
			htmlLang:      "th",
			pageTitle:     "Multigravity - การจับคู่อุปกรณ์",
			heading:       "จับคู่อุปกรณ์นี้",
			desc:          `เกตเวย์เปิดการยืนยันตัวตนผ่าน LAN / ระยะไกลไว้ กรุณากรอกรหัสหรือลิงก์จับคู่ (<code>agy://pair?...&amp;code=...</code>) เพื่อเข้าใช้งาน Workbench บนเดสก์ท็อป`,
			placeholder:   "รหัส / ลิงก์จับคู่",
			submit:        "จับคู่และดำเนินการต่อ",
			hint:          "ดูรหัสจับคู่ได้ในเทอร์มินัลที่รัน mgy (ใต้คิวอาร์โค้ด) หรือสร้างรหัสใหม่จากแอปมือถือที่จับคู่แล้ว",
			errEmpty:      "กรุณากรอกรหัสหรือลิงก์จับคู่ที่ถูกต้อง",
			errHttpPrefix: "จับคู่ไม่สำเร็จ (HTTP ",
			errExpired:    "จับคู่ไม่สำเร็จ กรุณาตรวจสอบว่ารหัสหมดอายุหรือไม่",
		}
	case i18n.LangIt:
		return desktopPairingCopy{
			htmlLang:      "it",
			pageTitle:     "Multigravity - Associazione dispositivo",
			heading:       "Associa questo dispositivo",
			desc:          `L'autenticazione LAN / remota del gateway è attiva. Inserisci un codice o un link di associazione (<code>agy://pair?...&amp;code=...</code>) per accedere al Workbench desktop.`,
			placeholder:   "Codice / link di associazione",
			submit:        "Associa e continua",
			hint:          "Trova il codice di associazione nel terminale che esegue mgy (sotto il codice QR) oppure generalo da un'app mobile già associata.",
			errEmpty:      "Inserisci un codice o un link di associazione valido",
			errHttpPrefix: "Associazione non riuscita (HTTP ",
			errExpired:    "Associazione non riuscita. Verifica se il codice è scaduto.",
		}
	case i18n.LangPl:
		return desktopPairingCopy{
			htmlLang:      "pl",
			pageTitle:     "Multigravity - Parowanie urządzenia",
			heading:       "Sparuj to urządzenie",
			desc:          `Uwierzytelnianie LAN / zdalne bramy jest włączone. Wprowadź kod lub link parowania (<code>agy://pair?...&amp;code=...</code>), aby przejść do Workbench na komputerze.`,
			placeholder:   "Kod / link parowania",
			submit:        "Sparuj i kontynuuj",
			hint:          "Znajdź kod parowania w terminalu uruchomionego mgy (pod kodem QR) lub wygeneruj go w sparowanej aplikacji mobilnej.",
			errEmpty:      "Wprowadź prawidłowy kod lub link parowania",
			errHttpPrefix: "Parowanie nie powiodło się (HTTP ",
			errExpired:    "Parowanie nie powiodło się. Sprawdź, czy kod nie wygasł.",
		}
	case i18n.LangAr:
		return desktopPairingCopy{
			htmlLang:      "ar",
			pageTitle:     "Multigravity - إقران الجهاز",
			heading:       "إقران هذا الجهاز",
			desc:          `مصادقة البوابة عبر LAN أو الاتصال البعيد مفعّلة. أدخل رمز أو رابط الإقران (<code>agy://pair?...&amp;code=...</code>) للمتابعة إلى واجهة سطح المكتب.`,
			placeholder:   "رمز / رابط الإقران",
			submit:        "إقران ومتابعة",
			hint:          "ابحث عن رمز الإقران في نافذة الطرفية التي تشغّل mgy (أسفل رمز QR) أو أنشئ رمزاً جديداً من تطبيق جوال مقترن.",
			errEmpty:      "يرجى إدخال رمز أو رابط إقران صالح",
			errHttpPrefix: "فشل الإقران (HTTP ",
			errExpired:    "فشل الإقران. تحقق مما إذا كانت صلاحية الرمز قد انتهت.",
		}
	case i18n.LangUk:
		return desktopPairingCopy{
			htmlLang:      "uk",
			pageTitle:     "Multigravity - Сполучення пристрою",
			heading:       "Сполучити цей пристрій",
			desc:          `У шлюзі ввімкнено автентифікацію для LAN / віддаленого доступу. Введіть код або посилання сполучення (<code>agy://pair?...&amp;code=...</code>), щоб перейти до настільного робочого простору.`,
			placeholder:   "Код / посилання сполучення",
			submit:        "Сполучити й продовжити",
			hint:          "Код сполучення можна знайти в терміналі, де запущено mgy (під QR-кодом), або згенерувати у вже сполученому мобільному застосунку.",
			errEmpty:      "Введіть дійсний код або посилання сполучення",
			errHttpPrefix: "Помилка сполучення (HTTP ",
			errExpired:    "Помилка сполучення. Перевірте, чи не минув термін дії коду.",
		}
	case i18n.LangHe:
		return desktopPairingCopy{
			htmlLang:      "he",
			pageTitle:     "Multigravity - צימוד מכשיר",
			heading:       "צמד מכשיר זה",
			desc:          `אימות הגישה המקומית (LAN) / מרחוק בשער מופעל. הזן קוד או קישור צימוד (<code>agy://pair?...&amp;code=...</code>) כדי להמשיך אל סביבת העבודה בשולחן העבודה.`,
			placeholder:   "קוד / קישור צימוד",
			submit:        "צמד והמשך",
			hint:          "ניתן למצוא את קוד הצימוד במסוף שבו פועל mgy (מתחת לקוד ה-QR), או ליצור קוד מאפליקציה ניידת שכבר מצומדת.",
			errEmpty:      "אנא הזן קוד או קישור צימוד תקף",
			errHttpPrefix: "הצימוד נכשל (HTTP ",
			errExpired:    "הצימוד נכשל. בדוק אם פג תוקף הקוד.",
		}
	case i18n.LangMs:
		return desktopPairingCopy{
			htmlLang:      "ms",
			pageTitle:     "Multigravity - Pemadanan Peranti",
			heading:       "Padankan Peranti Ini",
			desc:          `Pengesahan akses LAN / jarak jauh get laluan didayakan. Masukkan kod atau pautan pemadanan (<code>agy://pair?...&amp;code=...</code>) untuk meneruskan ke Workbench desktop.`,
			placeholder:   "Kod / pautan pemadanan",
			submit:        "Padankan & Teruskan",
			hint:          "Cari kod pemadanan dalam terminal yang menjalankan mgy (di bawah kod QR) atau jana kod daripada apl mudah alih yang telah dipadankan.",
			errEmpty:      "Sila masukkan kod atau pautan pemadanan yang sah",
			errHttpPrefix: "Pemadanan gagal (HTTP ",
			errExpired:    "Pemadanan gagal. Semak sama ada kod telah tamat tempoh.",
		}
	default:
		return desktopPairingCopy{
			htmlLang:      "en",
			pageTitle:     "Multigravity - Device Pairing",
			heading:       "Pair This Device",
			desc:          `Gateway LAN / remote authentication is enabled. Enter a pairing code or link (<code>agy://pair?...&amp;code=...</code>) to continue to the desktop workbench.`,
			placeholder:   "Pairing code / link",
			submit:        "Pair & Continue",
			hint:          "Find the pairing code in the terminal running mgy (below the QR code) or generate one from a paired mobile app.",
			errEmpty:      "Please enter a valid pairing code or link",
			errHttpPrefix: "Pairing failed (HTTP ",
			errExpired:    "Pairing failed. Check whether the code has expired.",
		}
	}
}

func renderDesktopPairingHTML(lang string) string {
	c := desktopPairingCopyFor(lang)
	curLang := i18n.NormalizeLang(lang)
	if curLang == "" {
		curLang = i18n.LangEn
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
<title>%s</title>
<link rel="icon" type="image/x-icon" href="/favicon.ico?v=4" />
<style>
  :root { color-scheme: light dark; --bg:#f5f5f7; --card:#fff; --fg:#1d1d1f; --sub:#6e6e73; --line:#d2d2d7; --accent:#0a84ff; --err:#d70015; }
  @media (prefers-color-scheme: dark) { :root { --bg:#131313; --card:#1e1e20; --fg:#f5f5f7; --sub:#98989f; --line:#38383a; --err:#ff6961; } }
  * { box-sizing: border-box; }
  body { margin:0; min-height:100vh; display:flex; align-items:center; justify-content:center; background:var(--bg); color:var(--fg);
         font-family:-apple-system,BlinkMacSystemFont,"Segoe UI","PingFang TC","PingFang SC","Hiragino Sans","Microsoft JhengHei","Microsoft YaHei",sans-serif; }
  .card { width:min(440px,92vw); background:var(--card); border:1px solid var(--line); border-radius:16px; padding:28px; position:relative; }
  .lang-bar { display:flex; flex-wrap:wrap; justify-content:flex-end; gap:8px; margin:-8px 0 12px; font-size:12px; }
  .lang-bar button { width:auto; margin:0; padding:3px 8px; font-size:12px; font-weight:500; border-radius:6px; background:transparent; color:var(--sub); border:1px solid transparent; cursor:pointer; }
  .lang-bar button.active { color:var(--fg); border-color:var(--line); }
  h1 { font-size:20px; margin:0 0 6px; }
  p { margin:0 0 18px; font-size:13.5px; line-height:1.55; color:var(--sub); }
  input { width:100%%; padding:11px 12px; font-size:15px; border:1px solid var(--line); border-radius:10px; background:transparent; color:var(--fg); font-family:ui-monospace,Menlo,monospace; }
  input:focus { outline:2px solid var(--accent); outline-offset:-1px; }
  button.primary { width:100%%; margin-top:14px; padding:11px; font-size:15px; font-weight:600; border:0; border-radius:10px; background:var(--accent); color:#fff; cursor:pointer; }
  button.primary:disabled { opacity:.55; cursor:default; }
  #err { margin-top:12px; font-size:13px; color:var(--err); min-height:1em; }
  .hint { margin-top:16px; font-size:12px; color:var(--sub); }
  code { font-family:ui-monospace,Menlo,monospace; }
</style>
</head>
<body>
<form class="card" id="f" autocomplete="off">
  <div class="lang-bar" aria-label="%s">
    <button type="button" data-lang="en">English</button>
    <button type="button" data-lang="ja">日本語</button>
    <button type="button" data-lang="ko">한국어</button>
    <button type="button" data-lang="vi">Tiếng Việt</button>
    <button type="button" data-lang="pt-BR">Português (BR)</button>
    <button type="button" data-lang="es">Español</button>
    <button type="button" data-lang="de">Deutsch</button>
    <button type="button" data-lang="fr">Français</button>
    <button type="button" data-lang="it">Italiano</button>
    <button type="button" data-lang="pl">Polski</button>
    <button type="button" data-lang="ar">العربية</button>
    <button type="button" data-lang="uk">Українська</button>
    <button type="button" data-lang="he">עברית</button>
    <button type="button" data-lang="ms">Bahasa Melayu</button>
    <button type="button" data-lang="ru">Русский</button>
    <button type="button" data-lang="id">Bahasa Indonesia</button>
    <button type="button" data-lang="th">ภาษาไทย</button>
    <button type="button" data-lang="tr">Türkçe</button>
    <button type="button" data-lang="zh">简体中文</button>
    <button type="button" data-lang="zh-Hant">繁體中文</button>
  </div>
  <h1>%s</h1>
  <p>%s</p>
  <input id="code" placeholder="%s" autofocus spellcheck="false">
  <button class="primary" id="btn" type="submit">%s</button>
  <div id="err" role="alert"></div>
  <div class="hint">%s</div>
</form>
<script>
(function () {
  var curLang = %q;
  document.querySelectorAll(".lang-bar button[data-lang]").forEach(function (b) {
    if (b.getAttribute("data-lang") === curLang) b.classList.add("active");
    b.addEventListener("click", function () {
      var l = b.getAttribute("data-lang");
      document.cookie = "mgy_lang=" + l + "; Path=/; Max-Age=31536000; SameSite=Lax" + (location.protocol === "https:" ? "; Secure" : "");
      try { localStorage.setItem("antigravity_language", l === "zh" ? "zh-CN" : l); } catch (_) {}
      location.reload();
    });
  });
  var input = document.getElementById("code"), err = document.getElementById("err"), btn = document.getElementById("btn");
  var qs = new URLSearchParams(location.search);
  var pre = qs.get("pair_code") || qs.get("code");
  var prePk = (qs.get("pk") || "").trim();
  if (pre) { input.value = pre; history.replaceState({}, "", location.pathname + location.hash); }
  function deviceKey() {
    try {
      var k = localStorage.getItem("agy_device_key");
      if (!k) {
        k = (window.crypto && crypto.randomUUID) ? crypto.randomUUID() : (Date.now().toString(36) + Math.random().toString(36).slice(2) + Math.random().toString(36).slice(2));
        if (k.length < 16) k += "0000000000000000";
        localStorage.setItem("agy_device_key", k);
      }
      return k;
    } catch (_) { return ""; }
  }
  function parse(raw) {
    raw = (raw || "").trim();
    if (raw.indexOf("agy://") === 0) {
      var code = "", pk = "";
      try {
        var u = new URL(raw.replace(/^agy:\/\//i, "https://"));
        code = (u.searchParams.get("code") || "").trim();
        pk = (u.searchParams.get("pk") || "").trim();
      } catch (_) {
        var m = raw.match(/[?&]code=([A-Za-z0-9_-]+)/);
        if (m) code = m[1];
        var mPk = raw.match(/[?&]pk=([A-Za-z0-9+/=_-]+)/);
        if (mPk) pk = mPk[1];
      }
      return { code: code, pk: pk };
    }
    return { code: raw, pk: "" };
  }
  document.getElementById("f").addEventListener("submit", function (e) {
    e.preventDefault();
    var parsed = parse(input.value);
    var code = parsed.code;
    var pk = parsed.pk || (pre && code === pre ? prePk : "");
    if (!code) { err.textContent = %q; return; }
    btn.disabled = true; err.textContent = "";
    var payload = { pairing_code: code, device_name: "Web Browser (Desktop)", platform: "web", device_key: deviceKey() };
    if (pk) payload.expected_e2ee_pub = pk;
    fetch("/api/v1/auth/pair", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload)
    }).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (d) {
        if (!r.ok) throw new Error(d.error || (%q + r.status + ")"));
        try { localStorage.setItem("agy_device_id", d.device_id || ""); } catch (_) {}
        location.replace("/");
      });
    }).catch(function (ex) {
      err.textContent = ex.message || %q;
      btn.disabled = false;
    });
  });
})();
</script>
</body>
</html>`, c.htmlLang, htmlDirAttr, c.pageTitle, html.EscapeString(i18n.CatFor(curLang, "desktop.pairing.aria_lang")), c.heading, c.desc, c.placeholder, c.submit, c.hint, curLang, c.errEmpty, c.errHttpPrefix, c.errExpired)
}

func serveDesktopPairingPage(w http.ResponseWriter, r *http.Request) {
	lang := proxy.ResolveDesktopLang(r)
	body := []byte(renderDesktopPairingHTML(lang))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.Header().Set("Vary", "Cookie, Accept-Language")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func renderDesktopRelayShellHTML(lang string) string {
	c := desktopPairingCopyFor(lang)
	curLang := i18n.NormalizeLang(lang)
	if curLang == "" {
		curLang = i18n.LangEn
	}
	loadingTitle := "Connecting to Workbench..."
	loadingDesc := "Loading the desktop workbench over your end-to-end encrypted relay channel."
	retryLabel := "Retry"
	repairLabel := "Re-pair Browser"
	switch curLang {
	case i18n.LangZh:
		loadingTitle = "正在通过端到端加密通道加载工作台…"
		loadingDesc = "所有会话内容与指令均在浏览器本地加解密，中继节点无法读取明文。"
		retryLabel = "重试"
		repairLabel = "重新配对"
	case i18n.LangZhHant:
		loadingTitle = "正在透過端到端加密通道載入工作台…"
		loadingDesc = "所有對話內容與指令皆在瀏覽器本地加解密，中繼節點無法讀取明文。"
		retryLabel = "重試"
		repairLabel = "重新配對"
	case i18n.LangJa:
		loadingTitle = "E2EE 暗号化チャネルでワークベンチを読み込み中…"
		loadingDesc = "会話や操作はすべてブラウザ内でエンドツーエンド暗号化されます。"
		retryLabel = "再試行"
		repairLabel = "再ペアリング"
	case i18n.LangTr:
		loadingTitle = "Çalışma Alanına Bağlanılıyor…"
		loadingDesc = "Masaüstü çalışma alanı uçtan uca şifreli (E2EE) Relay kanalı üzerinden yükleniyor."
		retryLabel = "Tekrar Dene"
		repairLabel = "Tarayıcıyı Yeniden Eşleştir"
	case i18n.LangVi:
		loadingTitle = "Đang kết nối tới Workbench…"
		loadingDesc = "Đang tải Workbench máy tính qua kênh Relay mã hóa đầu cuối (E2EE)."
		retryLabel = "Thử lại"
		repairLabel = "Ghép nối lại trình duyệt"
	case i18n.LangKo:
		loadingTitle = "워크벤치에 연결 중…"
		loadingDesc = "종단간 암호화(E2EE) 릴레이 채널을 통해 데스크톱 워크벤치를 불러오는 중이에요."
		retryLabel = "다시 시도"
		repairLabel = "브라우저 다시 페어링"
	case i18n.LangPtBR:
		loadingTitle = "Conectando ao Workbench…"
		loadingDesc = "Carregando o workbench desktop pelo canal Relay com criptografia de ponta a ponta (E2EE)."
		retryLabel = "Tentar novamente"
		repairLabel = "Parear navegador novamente"
	case i18n.LangRu:
		loadingTitle = "Подключение к Workbench…"
		loadingDesc = "Загрузка настольного рабочего пространства по сквозному зашифрованному (E2EE) каналу релея."
		retryLabel = "Повторить"
		repairLabel = "Повторно сопрячь браузер"
	case i18n.LangEs:
		loadingTitle = "Conectando con Workbench…"
		loadingDesc = "Cargando el workbench de escritorio mediante tu canal relay cifrado de extremo a extremo (E2EE)."
		retryLabel = "Reintentar"
		repairLabel = "Volver a vincular navegador"
	case i18n.LangDe:
		loadingTitle = "Verbindung zur Workbench…"
		loadingDesc = "Desktop-Workbench wird über den Ende-zu-Ende-verschlüsselten (E2EE) Relay-Kanal geladen."
		retryLabel = "Erneut versuchen"
		repairLabel = "Browser neu koppeln"
	case i18n.LangFr:
		loadingTitle = "Connexion au Workbench…"
		loadingDesc = "Chargement du Workbench bureau via votre canal Relay chiffré de bout en bout (E2EE)."
		retryLabel = "Réessayer"
		repairLabel = "Réappairer le navigateur"
	case i18n.LangId:
		loadingTitle = "Menghubungkan ke Workbench…"
		loadingDesc = "Memuat Workbench desktop melalui saluran Relay terenkripsi ujung-ke-ujung (E2EE) Anda."
		retryLabel = "Coba lagi"
		repairLabel = "Pasangkan ulang browser"
	case i18n.LangTh:
		loadingTitle = "กำลังเชื่อมต่อ Workbench…"
		loadingDesc = "กำลังโหลด Workbench บนเดสก์ท็อปผ่านช่องทาง Relay ที่เข้ารหัสแบบต้นทางถึงปลายทาง (E2EE)"
		retryLabel = "ลองอีกครั้ง"
		repairLabel = "จับคู่เบราว์เซอร์ใหม่"
	case i18n.LangIt:
		loadingTitle = "Connessione a Workbench…"
		loadingDesc = "Caricamento del Workbench desktop tramite il canale Relay crittografato end-to-end (E2EE)."
		retryLabel = "Riprova"
		repairLabel = "Riassocia browser"
	case i18n.LangPl:
		loadingTitle = "Łączenie z Workbench…"
		loadingDesc = "Ładowanie Workbench na komputerze przez szyfrowany kanał Relay typu end-to-end (E2EE)."
		retryLabel = "Spróbuj ponownie"
		repairLabel = "Sparuj przeglądarkę ponownie"
	case i18n.LangAr:
		loadingTitle = "جارٍ الاتصال بواجهة العمل…"
		loadingDesc = "جارٍ تحميل واجهة سطح المكتب عبر قناة Relay المشفّرة من طرف إلى طرف (E2EE)."
		retryLabel = "إعادة المحاولة"
		repairLabel = "إعادة إقران المتصفح"
	case i18n.LangUk:
		loadingTitle = "Підключення до Workbench…"
		loadingDesc = "Завантаження настільного Workbench через наскрізно зашифрований (E2EE) канал ретрансляції."
		retryLabel = "Повторити"
		repairLabel = "Повторно сполучити браузер"
	case i18n.LangHe:
		loadingTitle = "מתחבר אל Workbench…"
		loadingDesc = "טוען את סביבת העבודה בשולחן העבודה דרך ערוץ Relay מוצפן מקצה לקצה (E2EE)."
		retryLabel = "נסה שוב"
		repairLabel = "צמד את הדפדפן מחדש"
	case i18n.LangMs:
		loadingTitle = "Menyambung ke Workbench…"
		loadingDesc = "Memuatkan Workbench desktop melalui saluran Relay disulitkan hujung ke hujung (E2EE) anda."
		retryLabel = "Cuba lagi"
		repairLabel = "Padankan semula pelayar"
	}

	wCopy := proxy.DesktopWaitingCopyFor(curLang)
	waitCopyJSON := proxy.DesktopWaitingJSConfigJSON(wCopy)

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
<link rel="icon" type="image/x-icon" href="/favicon.ico?v=4" />
<script>window.__MGY_FORCE_E2EE__ = true;</script>
<script src="/js/e2ee.js?v=17"></script>
<style>
  :root { color-scheme: light dark; --bg:#f5f6f8; --card:#fff; --fg:#18181b; --sub:#64748b; --line:#e2e8f0; --accent:#4f46e5; --err:#dc2626; --ok:#16a34a; --pill-bg:rgba(22,163,74,0.10); --pill-fg:#15803d; }
  @media (prefers-color-scheme: dark) { :root { --bg:#0f1115; --card:#171a21; --fg:#f1f5f9; --sub:#94a3b8; --line:#272c38; --accent:#6366f1; --err:#f87171; --ok:#22c55e; --pill-bg:rgba(34,197,94,0.12); --pill-fg:#4ade80; } }
  * { box-sizing: border-box; }
  body { margin:0; min-height:100vh; display:flex; align-items:center; justify-content:center; padding:20px; background:var(--bg); color:var(--fg);
         font-family:-apple-system,BlinkMacSystemFont,"Segoe UI","PingFang TC","PingFang SC","Hiragino Sans","Microsoft JhengHei","Microsoft YaHei",sans-serif; }
  .card { width:min(440px,100%%); background:var(--card); border:1px solid var(--line); border-radius:16px; padding:28px; position:relative; }
  .lang-bar { display:flex; flex-wrap:wrap; justify-content:flex-end; gap:8px; margin:-8px 0 12px; font-size:12px; }
  .lang-bar button { width:auto; margin:0; padding:3px 8px; font-size:12px; font-weight:500; border-radius:6px; background:transparent; color:var(--sub); border:1px solid transparent; cursor:pointer; }
  .lang-bar button.active { color:var(--fg); border-color:var(--line); }
  .status-pill { display:inline-flex; align-items:center; gap:7px; padding:4px 10px; border-radius:999px; background:var(--pill-bg); color:var(--pill-fg); font-size:12px; font-weight:600; margin-bottom:14px; }
  .status-pill .dot { width:7px; height:7px; border-radius:50%%; background:var(--ok); flex:0 0 auto; }
  .status-pill.offline { background:rgba(220,38,38,0.10); color:var(--err); }
  .status-pill.offline .dot { background:var(--err); }
  h1 { font-size:20px; margin:0 0 8px; }
  p { margin:0 0 18px; font-size:13.5px; line-height:1.55; color:var(--sub); }
  #waitView p { margin:0; }
  .note { margin-top:14px; font-size:13px; line-height:1.5; color:var(--sub); word-break:break-word; }
  .note.err { color:var(--err); }
  .spinner { width:26px; height:26px; border:2.5px solid var(--line); border-top-color:var(--accent); border-radius:50%%; animation:spin .8s linear infinite; margin-bottom:14px; }
  @keyframes spin { to { transform:rotate(360deg); } }
  .hidden { display:none !important; }
  input { width:100%%; padding:11px 12px; font-size:15px; border:1px solid var(--line); border-radius:10px; background:transparent; color:var(--fg); font-family:ui-monospace,Menlo,monospace; }
  input:focus { outline:2px solid var(--accent); outline-offset:-1px; }
  button.primary { width:100%%; margin-top:14px; padding:11px; font-size:15px; font-weight:600; border:0; border-radius:10px; background:var(--accent); color:#fff; cursor:pointer; }
  #waitView button.primary { margin-top:18px; font-size:14.5px; }
  button.primary:disabled { opacity:.55; cursor:default; }
  .row { display:flex; gap:10px; margin-top:14px; }
  .row button { flex:1 1 auto; margin-top:0; }
  #waitView .row button.primary { margin-top:0; }
  button.secondary { padding:11px; font-size:14px; font-weight:600; border:1px solid var(--line); border-radius:10px; background:transparent; color:var(--fg); cursor:pointer; }
  #err, #bootErr { margin-top:12px; font-size:13px; color:var(--err); min-height:1em; word-break:break-word; }
  .hint { margin-top:16px; font-size:12px; color:var(--sub); }
  code { font-family:ui-monospace,Menlo,monospace; }
</style>
</head>
<body>
<div class="card">
  <div class="lang-bar" aria-label="%s">
    <button type="button" data-lang="en">English</button>
    <button type="button" data-lang="ja">日本語</button>
    <button type="button" data-lang="ko">한국어</button>
    <button type="button" data-lang="vi">Tiếng Việt</button>
    <button type="button" data-lang="pt-BR">Português (BR)</button>
    <button type="button" data-lang="es">Español</button>
    <button type="button" data-lang="de">Deutsch</button>
    <button type="button" data-lang="fr">Français</button>
    <button type="button" data-lang="it">Italiano</button>
    <button type="button" data-lang="pl">Polski</button>
    <button type="button" data-lang="ar">العربية</button>
    <button type="button" data-lang="uk">Українська</button>
    <button type="button" data-lang="he">עברית</button>
    <button type="button" data-lang="ms">Bahasa Melayu</button>
    <button type="button" data-lang="ru">Русский</button>
    <button type="button" data-lang="id">Bahasa Indonesia</button>
    <button type="button" data-lang="th">ภาษาไทย</button>
    <button type="button" data-lang="tr">Türkçe</button>
    <button type="button" data-lang="zh">简体中文</button>
    <button type="button" data-lang="zh-Hant">繁體中文</button>
  </div>

  <div id="bootView" class="hidden">
    <div id="bootSpin" class="spinner"></div>
    <h1>%s</h1>
    <p>%s</p>
    <div id="bootErr" role="alert"></div>
    <div id="bootActions" class="row hidden">
      <button type="button" class="primary" id="retryBootBtn">%s</button>
      <button type="button" class="secondary" id="repairBtn">%s</button>
    </div>
  </div>

  <div id="waitView" class="hidden">
    <div id="waitStatusPill" class="status-pill"><span class="dot" aria-hidden="true"></span><span id="waitStatusPillText">%s</span></div>
    <h1>%s</h1>
    <p>%s</p>
    <div id="waitNote" class="note hidden" role="status"></div>
    <button type="button" class="primary hidden" id="launchBtn">%s</button>
    <div id="waitActions" class="row hidden">
      <button type="button" class="primary" id="waitRetryBtn">%s</button>
      <button type="button" class="secondary" id="waitRepairBtn">%s</button>
    </div>
  </div>

  <form id="pairForm" class="hidden" autocomplete="off">
    <h1>%s</h1>
    <p>%s</p>
    <input id="code" placeholder="%s" autofocus spellcheck="false">
    <button class="primary" id="btn" type="submit">%s</button>
    <div id="err" role="alert"></div>
    <div class="hint">%s</div>
  </form>
</div>
<script>
(function () {
  var curLang = %q;
  var W = %s;
  var PAIR_TITLE = %q;
  var BOOT_TITLE = %q;
  var WAIT_TITLE = %q;
  var BOOT_ERR_OFFLINE = %q;
  var BOOT_ERR_EMPTY = %q;
  var BOOT_ERR_FAILED = %q;
  var PERMANENT_BLOCK_CODES = {
    pairing_required: true,
    remote_launch_disabled: true,
    profile_remote_launch_disabled: true,
    unsupported_os: true,
    headless: true,
    headless_hub: true,
    desktop_app_not_found: true,
    cli_binary_missing: true,
    non_interactive_session: true,
    gui_session_unavailable: true
  };
  document.querySelectorAll(".lang-bar button[data-lang]").forEach(function (b) {
    if (b.getAttribute("data-lang") === curLang) b.classList.add("active");
    b.addEventListener("click", function () {
      var l = b.getAttribute("data-lang");
      document.cookie = "mgy_lang=" + l + "; Path=/; Max-Age=31536000; SameSite=Lax" + (location.protocol === "https:" ? "; Secure" : "");
      try { localStorage.setItem("antigravity_language", l === "zh" ? "zh-CN" : l); } catch (_) {}
      location.reload();
    });
  });

  var bootView = document.getElementById("bootView");
  var bootSpin = document.getElementById("bootSpin");
  var bootErr = document.getElementById("bootErr");
  var bootActions = document.getElementById("bootActions");
  var waitView = document.getElementById("waitView");
  var waitStatusPill = document.getElementById("waitStatusPill");
  var waitStatusPillText = document.getElementById("waitStatusPillText");
  var waitNote = document.getElementById("waitNote");
  var launchBtn = document.getElementById("launchBtn");
  var waitActions = document.getElementById("waitActions");
  var pairForm = document.getElementById("pairForm");
  var input = document.getElementById("code"), err = document.getElementById("err"), btn = document.getElementById("btn");

  var waitActive = false;
  var waitTimer = 0;
  var waitPollInFlight = false;
  var waitLaunchInFlight = false;
  var waitLaunchBoostUntil = 0;
  var waitLaunchCooldownUntil = 0;
  var waitLaunchBlocked = false;
  var waitLastTarget = "desktop";
  var waitConsecutiveErrs = 0;
  var waitAutoHealAttempted = false;
  var waitExplicitMsg = "";
  var waitExplicitIsErr = false;
  var waitExplicitIsCooldown = false;
  var documentReplaced = false;

  function setWaitGatewayOnlineUI(online) {
    if (online) {
      waitStatusPill.classList.remove("offline");
      waitStatusPillText.textContent = W.badgeOnline;
    } else {
      waitStatusPill.classList.add("offline");
      waitStatusPillText.textContent = W.badgeOffline;
    }
  }

  var qs = new URLSearchParams(location.search);
  var pre = qs.get("pair_code") || qs.get("code");
  var prePk = (qs.get("pk") || "").trim();
  if (pre) { input.value = pre; history.replaceState({}, "", location.pathname + location.hash); }

  function stopWaitPoll() {
    waitActive = false;
    if (waitTimer) { clearTimeout(waitTimer); waitTimer = 0; }
  }

  function setWaitNote(text, isErr) {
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

  function showPair(msg) {
    stopWaitPoll();
    document.title = PAIR_TITLE;
    bootView.classList.add("hidden");
    waitView.classList.add("hidden");
    pairForm.classList.remove("hidden");
    err.textContent = msg || "";
    btn.disabled = false;
    try { input.focus(); } catch (_) {}
  }

  function showBoot() {
    stopWaitPoll();
    document.title = BOOT_TITLE;
    pairForm.classList.add("hidden");
    waitView.classList.add("hidden");
    bootView.classList.remove("hidden");
    bootSpin.classList.remove("hidden");
    bootErr.textContent = "";
    bootActions.classList.add("hidden");
  }

  function enterWaitView() {
    document.title = WAIT_TITLE;
    pairForm.classList.add("hidden");
    bootView.classList.add("hidden");
    waitView.classList.remove("hidden");
    setWaitGatewayOnlineUI(true);
    waitActions.classList.add("hidden");
    waitActive = true;
    waitConsecutiveErrs = 0;
    waitAutoHealAttempted = false;
    pollWaitStatus();
  }

  function deviceKey() {
    try {
      var k = localStorage.getItem("agy_device_key");
      if (!k || k.length < 16) {
        k = (window.crypto && crypto.randomUUID) ? crypto.randomUUID() : (Date.now().toString(36) + Math.random().toString(36).slice(2) + "0000000000000000");
        localStorage.setItem("agy_device_key", k);
      }
      return k;
    } catch (_) { return ""; }
  }

  function parse(raw) {
    raw = (raw || "").trim();
    if (raw.indexOf("agy://") === 0) {
      var code = "", pk = "";
      try {
        var u = new URL(raw.replace(/^agy:\/\//i, "https://"));
        code = (u.searchParams.get("code") || "").trim();
        pk = (u.searchParams.get("pk") || "").trim();
      } catch (_) {
        var m = raw.match(/[?&]code=([A-Za-z0-9_-]+)/);
        if (m) code = m[1];
        var mPk = raw.match(/[?&]pk=([A-Za-z0-9+/=_-]+)/);
        if (mPk) pk = mPk[1];
      }
      return { code: code, pk: pk };
    }
    return { code: raw, pk: "" };
  }

  async function ensureSWReady() {
    if (!("serviceWorker" in navigator)) return;
    try {
      await navigator.serviceWorker.register("/sw.js");
      if (window.__MGY_E2EE__ && window.__MGY_E2EE__.syncSW) {
        await window.__MGY_E2EE__.syncSW();
      }
    } catch (_) {}
  }

  function readSavedLangCookie() {
    try {
      var parts = (document.cookie || "").split(";");
      for (var i = 0; i < parts.length; i++) {
        var part = parts[i].trim();
        if (part.indexOf("mgy_lang=") !== 0) continue;
        var val = decodeURIComponent(part.slice(9).trim());
        if (/^[A-Za-z0-9_-]{1,24}$/.test(val)) return val;
      }
    } catch (_) {}
    return "";
  }

  function buildDesktopTargetURL() {
    var reqQs = new URLSearchParams(location.search || "");
    if (!reqQs.has("lang")) {
      var savedLang = readSavedLangCookie();
      if (savedLang && savedLang.toLowerCase() !== "auto" && savedLang.toLowerCase() !== "system") {
        reqQs.set("lang", savedLang);
      }
    }
    return "/desktop" + (reqQs.toString() ? ("?" + reqQs.toString()) : "");
  }

  function readSafeRedirect(resp) {
    if (!resp || resp.status < 300 || resp.status >= 400) return "";
    var loc = (resp.headers && resp.headers.get) ? String(resp.headers.get("Location") || "").trim() : "";
    if (loc && loc.indexOf("/") === 0 && loc.indexOf("//") !== 0 && loc.indexOf("/\\") !== 0) return loc;
    return "";
  }

  function scheduleWaitPoll(delayMs) {
    if (!waitActive || documentReplaced || document.hidden) return;
    if (waitTimer) clearTimeout(waitTimer);
    waitTimer = setTimeout(pollWaitStatus, delayMs);
  }

  async function tryEnterWorkbenchFromWait() {
    if (documentReplaced) return true;
    var r = await window.fetch(buildDesktopTargetURL(), { headers: { "Accept": "text/html" }, cache: "no-store" });
    if (r.status === 401 || r.status === 403) {
      if (window.__MGY_E2EE__ && window.__MGY_E2EE__.clearCreds) window.__MGY_E2EE__.clearCreds();
      showPair("");
      return true;
    }
    var redir = readSafeRedirect(r);
    if (redir) {
      stopWaitPoll();
      documentReplaced = true;
      location.replace(redir);
      return true;
    }
    var desktopStatus = (r.headers && r.headers.get) ? String(r.headers.get("X-Mgy-Desktop-Status") || "").trim().toLowerCase() : "";
    if (desktopStatus === "upstream_starting") {
      return false;
    }
    if (!r.ok) {
      return false;
    }
    var htmlDoc = await r.text();
    if (!htmlDoc || htmlDoc.indexOf("<") === -1) {
      return false;
    }
    stopWaitPoll();
    documentReplaced = true;
    document.open();
    document.write(htmlDoc);
    document.close();
    return true;
  }

  async function pollWaitStatus() {
    if (!waitActive || documentReplaced || waitPollInFlight) return;
    if (waitTimer) { clearTimeout(waitTimer); waitTimer = 0; }
    waitPollInFlight = true;
    var nextDelay = 3000;
    try {
      var r = await window.fetch("/gateway/status", { cache: "no-store" });
      if (r.status === 401 || r.status === 403) {
        if (window.__MGY_E2EE__ && window.__MGY_E2EE__.clearCreds) window.__MGY_E2EE__.clearCreds();
        showPair("");
        return;
      }
      if (r.status === 503) {
        if (!waitAutoHealAttempted && window.__MGY_E2EE__ && window.__MGY_E2EE__.autoHealOnOffline) {
          waitAutoHealAttempted = true;
          var healed = await window.__MGY_E2EE__.autoHealOnOffline();
          if (healed) return;
        }
        throw new Error(BOOT_ERR_OFFLINE);
      }
      if (!r.ok) {
        throw new Error("HTTP " + r.status);
      }
      var st = await r.json().catch(function () { return {}; });
      waitConsecutiveErrs = 0;
      waitAutoHealAttempted = false;
      setWaitGatewayOnlineUI(true);
      waitActions.classList.add("hidden");

      if (st && (st.status === "connected" || (st.upstream && st.upstream.is_healthy))) {
        var entered = await tryEnterWorkbenchFromWait();
        if (entered) return;
        nextDelay = 1500;
        return;
      }

      var reason = String((st && st.upstream_reason) || "").trim().toLowerCase();
      var lState = String((st && st.launch_state) || "").trim().toLowerCase();
      var target = String((st && st.launch_target) || "").trim().toLowerCase();
      if (target) waitLastTarget = target;

      var now = Date.now();
      var isStarting = waitLaunchInFlight || lState === "launching" || reason === "ls_not_ready" || now < waitLaunchBoostUntil;
      var inCooldown = !isStarting && (lState === "cooldown" || now < waitLaunchCooldownUntil);
      if (!inCooldown && waitExplicitIsCooldown) {
        waitExplicitMsg = "";
        waitExplicitIsErr = false;
        waitExplicitIsCooldown = false;
      }
      var canLaunch = Boolean(st && st.can_launch_upstream) && !waitLaunchBlocked && (!reason || reason === "antigravity_not_running");

      if (canLaunch || (isStarting && !waitLaunchBlocked && !launchBtn.classList.contains("hidden"))) {
        launchBtn.classList.remove("hidden");
        if (isStarting) {
          launchBtn.disabled = true;
          launchBtn.textContent = waitLastTarget === "cli" ? W.startingCli : W.starting;
        } else if (inCooldown) {
          launchBtn.disabled = true;
          launchBtn.textContent = waitLastTarget === "cli" ? W.startCli : W.startDesktop;
        } else {
          launchBtn.disabled = false;
          launchBtn.textContent = waitLastTarget === "cli" ? W.startCli : W.startDesktop;
        }
      } else {
        launchBtn.classList.add("hidden");
      }

      if (reason === "ls_access_denied") {
        setWaitNote(W.accessDenied, true);
      } else if (reason === "cli_missing_csrf" && waitLastTarget !== "cli") {
        setWaitNote(W.cliMissingCsrf, true);
      } else if (isStarting) {
        if (waitExplicitMsg && !waitExplicitIsErr) setWaitNote(waitExplicitMsg, false);
        else setWaitNote(W.waitingReady, false);
      } else if (waitExplicitMsg && waitExplicitIsErr) {
        setWaitNote(waitExplicitMsg, true);
      } else {
        waitExplicitMsg = "";
        waitExplicitIsErr = false;
        setWaitNote("", false);
      }
      nextDelay = isStarting ? 1500 : 3000;
    } catch (_) {
      waitConsecutiveErrs++;
      if (waitConsecutiveErrs >= 2) {
        setWaitGatewayOnlineUI(false);
        launchBtn.classList.add("hidden");
        waitActions.classList.remove("hidden");
        setWaitNote(W.gatewayLost, true);
        nextDelay = 5000;
      }
    } finally {
      waitPollInFlight = false;
      if (waitActive && !documentReplaced) scheduleWaitPoll(nextDelay);
    }
  }

  async function loadDesktopWorkbench() {
    showBoot();
    await ensureSWReady();
    try {
      var r = await window.fetch(buildDesktopTargetURL(), { headers: { "Accept": "text/html" }, cache: "no-store" });
      if (r.status === 401 || r.status === 403) {
        if (window.__MGY_E2EE__ && window.__MGY_E2EE__.clearCreds) window.__MGY_E2EE__.clearCreds();
        showPair("");
        return;
      }
      if (r.status === 503) {
        if (window.__MGY_E2EE__ && window.__MGY_E2EE__.autoHealOnOffline) {
          var healed = await window.__MGY_E2EE__.autoHealOnOffline();
          if (healed) return;
        }
        throw new Error(BOOT_ERR_OFFLINE);
      }
      var redir = readSafeRedirect(r);
      if (redir) {
        documentReplaced = true;
        location.replace(redir);
        return;
      }
      if (!r.ok) {
        throw new Error("HTTP " + r.status);
      }
      var desktopStatus = (r.headers && r.headers.get) ? String(r.headers.get("X-Mgy-Desktop-Status") || "").trim().toLowerCase() : "";
      if (desktopStatus === "upstream_starting") {
        enterWaitView();
        return;
      }
      var htmlDoc = await r.text();
      if (!htmlDoc || htmlDoc.indexOf("<") === -1) {
        throw new Error(BOOT_ERR_EMPTY);
      }
      documentReplaced = true;
      document.open();
      document.write(htmlDoc);
      document.close();
    } catch (ex) {
      bootSpin.classList.add("hidden");
      bootErr.textContent = (ex && ex.message) ? ex.message : BOOT_ERR_FAILED;
      bootActions.classList.remove("hidden");
    }
  }

  launchBtn.addEventListener("click", async function () {
    if (waitLaunchInFlight || documentReplaced || !waitActive) return;
    waitLaunchInFlight = true;
    launchBtn.disabled = true;
    launchBtn.textContent = waitLastTarget === "cli" ? W.startingCli : W.starting;
    waitExplicitMsg = waitLastTarget === "cli" ? W.startingCli : W.starting;
    waitExplicitIsErr = false;
    waitExplicitIsCooldown = false;
    setWaitNote(waitExplicitMsg, false);
    try {
      var resp = await window.fetch("/gateway/upstream/launch", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: "{}"
      });
      if (resp.status === 401) {
        if (window.__MGY_E2EE__ && window.__MGY_E2EE__.clearCreds) window.__MGY_E2EE__.clearCreds();
        showPair("");
        return;
      }
      var data = await resp.json().catch(function () { return {}; });
      var ok = typeof data.ok === "boolean" ? data.ok : resp.ok;
      var status = String(data.status || "").trim().toLowerCase();
      var code = String(data.code || data.error || "").trim().toLowerCase();
      if (ok && status === "already_running") {
        var entered = await tryEnterWorkbenchFromWait();
        if (entered) return;
      }
      if (status === "cooldown" || code === "cooldown") {
        var cdSec = Number(data.cooldown_remaining_sec) || 5;
        if (cdSec < 2) cdSec = 2;
        if (cdSec > 30) cdSec = 30;
        waitLaunchCooldownUntil = Date.now() + cdSec * 1000;
        waitExplicitMsg = data.message || W.waitingReady;
        waitExplicitIsErr = false;
        waitExplicitIsCooldown = true;
        setWaitNote(waitExplicitMsg, false);
        launchBtn.disabled = true;
        launchBtn.textContent = waitLastTarget === "cli" ? W.startCli : W.startDesktop;
      } else if (ok) {
        waitLaunchBoostUntil = Date.now() + 25000;
        waitExplicitMsg = data.message || W.waitingReady;
        waitExplicitIsErr = false;
        setWaitNote(waitExplicitMsg, false);
      } else {
        waitExplicitMsg = data.message || W.launchFailed;
        waitExplicitIsErr = true;
        setWaitNote(waitExplicitMsg, true);
        if (PERMANENT_BLOCK_CODES[code]) {
          waitLaunchBlocked = true;
          launchBtn.classList.add("hidden");
        } else {
          launchBtn.disabled = false;
          launchBtn.textContent = waitLastTarget === "cli" ? W.startCli : W.startDesktop;
        }
      }
    } catch (_) {
      waitExplicitMsg = W.launchFailed;
      waitExplicitIsErr = true;
      setWaitNote(waitExplicitMsg, true);
      launchBtn.disabled = false;
      launchBtn.textContent = waitLastTarget === "cli" ? W.startCli : W.startDesktop;
    } finally {
      waitLaunchInFlight = false;
      if (waitActive && !documentReplaced) scheduleWaitPoll(1500);
    }
  });

  document.getElementById("retryBootBtn").addEventListener("click", loadDesktopWorkbench);
  document.getElementById("repairBtn").addEventListener("click", function () {
    if (window.__MGY_E2EE__ && window.__MGY_E2EE__.clearCreds) window.__MGY_E2EE__.clearCreds();
    showPair("");
  });
  document.getElementById("waitRetryBtn").addEventListener("click", function () {
    waitConsecutiveErrs = 0;
    waitAutoHealAttempted = false;
    waitExplicitMsg = "";
    waitExplicitIsErr = false;
    waitActions.classList.add("hidden");
    setWaitNote("", false);
    pollWaitStatus();
  });
  document.getElementById("waitRepairBtn").addEventListener("click", function () {
    if (window.__MGY_E2EE__ && window.__MGY_E2EE__.clearCreds) window.__MGY_E2EE__.clearCreds();
    showPair("");
  });

  document.addEventListener("visibilitychange", function () {
    if (!waitActive || documentReplaced) return;
    if (document.hidden) {
      if (waitTimer) { clearTimeout(waitTimer); waitTimer = 0; }
    } else {
      pollWaitStatus();
    }
  });

  pairForm.addEventListener("submit", function (e) {
    e.preventDefault();
    var parsed = parse(input.value);
    var code = parsed.code;
    var pk = parsed.pk || (pre && code === pre ? prePk : "");
    if (!code) { err.textContent = %q; return; }
    btn.disabled = true; err.textContent = "";
    var payload = { pairing_code: code, device_name: "Web Browser (Desktop)", platform: "web", device_key: deviceKey() };
    if (pk) payload.expected_e2ee_pub = pk;
    var pairReq = (window.__MGY_E2EE__ && window.__MGY_E2EE__.e2eePair)
      ? window.__MGY_E2EE__.e2eePair(payload, pk)
      : window.fetch("/api/v1/auth/pair", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(payload)
        });
    pairReq.then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (d) {
        if (!r.ok) throw new Error(d.error || (%q + r.status + ")"));
        try { localStorage.setItem("agy_device_id", d.device_id || ""); } catch (_) {}
        if (window.__MGY_E2EE__ && window.__MGY_E2EE__.syncCredsToPortal && window.__MGY_E2EE__.syncCredsToPortal(true)) {
          showBoot();
          return;
        }
        loadDesktopWorkbench();
      });
    }).catch(function (ex) {
      err.textContent = (ex && ex.message) || %q;
      btn.disabled = false;
    });
  });

  if (window.__MGY_E2EE__ && window.__MGY_E2EE__.isPortalRedirecting && window.__MGY_E2EE__.isPortalRedirecting()) {
    showBoot();
  } else if (window.__MGY_E2EE__ && window.__MGY_E2EE__.getCreds && window.__MGY_E2EE__.getCreds()) {
    loadDesktopWorkbench();
  } else {
    showPair("");
  }
})();
</script>
</body>
</html>`,
		c.htmlLang,
		htmlDirAttr,
		c.pageTitle,
		html.EscapeString(i18n.CatFor(curLang, "desktop.pairing.aria_lang")),
		loadingTitle,
		loadingDesc,
		retryLabel,
		repairLabel,
		html.EscapeString(wCopy.Badge),
		html.EscapeString(wCopy.Heading),
		html.EscapeString(wCopy.Desc),
		html.EscapeString(wCopy.StartDesktop),
		html.EscapeString(retryLabel),
		html.EscapeString(repairLabel),
		c.heading,
		c.desc,
		c.placeholder,
		c.submit,
		c.hint,
		curLang,
		waitCopyJSON,
		c.pageTitle,
		loadingTitle,
		wCopy.Heading+" — Multigravity",
		i18n.CatFor(curLang, "desktop.pairing.err_offline_503"),
		i18n.CatFor(curLang, "desktop.pairing.err_empty_doc"),
		i18n.CatFor(curLang, "desktop.pairing.err_load_failed"),
		c.errEmpty,
		c.errHttpPrefix,
		c.errExpired,
	)
}

func serveDesktopRelayShellPage(w http.ResponseWriter, r *http.Request) {
	lang := proxy.ResolveDesktopLang(r)
	body := []byte(renderDesktopRelayShellHTML(lang))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.Header().Set("Vary", "Cookie, Accept-Language")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}
