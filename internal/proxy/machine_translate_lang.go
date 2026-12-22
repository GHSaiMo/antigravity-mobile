package proxy

import (
	"errors"
	"fmt"
	"strings"

	"antigravity-mobile/internal/i18n"
)

const (
	engineBing     = "bing_translate"
	engineGoogle   = "google_translate"
	engineDeepL    = "deepl"
	engineDeepLX   = "deeplx"
	engineLibre    = "libretranslate"
	engineYoudao   = "youdao"
	engineOpenAIMT = "openai_mt"

	credentialFormatAppKeySecret = "app_key_secret"

	translationProtocolAuto          = ""
	translationProtocolMinimalPrompt = "minimal_prompt"
	translationProtocolDirectMT      = "direct_mt"
	translationProtocolChatJSON      = "chat_json"

	providerCategoryMachineFree = "machine_free"
	providerCategoryMachineAPI  = "machine_api"
	providerCategoryDedicatedMT = "dedicated_mt"
	providerCategoryLLM         = "llm"
)

var machineNames = map[string]string{
	engineBing:     "Bing Translate",
	engineGoogle:   "Google Translate",
	engineDeepL:    "DeepL",
	engineDeepLX:   "DeepLX",
	engineLibre:    "LibreTranslate",
	engineYoudao:   "Youdao Translate",
	engineOpenAIMT: "OpenAI-Compatible MT",
}

var errMachineLLM = errors.New("machine translation cannot run language model requests")

func isMachineMode(mode string) bool    { return machineNames[mode] != "" }
func isFreeMachine(mode string) bool    { return mode == engineBing || mode == engineGoogle }
func isYoudaoMode(mode string) bool     { return mode == engineYoudao }
func isOpenAIMTMode(mode string) bool   { return mode == engineOpenAIMT }
func machineUsesModel(mode string) bool { return mode == engineOpenAIMT }

// parseYoudaoCredentials parses the packed "<appKey>:<appSecret>" credential stored in the
// per-origin secret slot. Both parts must be non-empty and free of whitespace or control chars.
func parseYoudaoCredentials(raw string) (appKey, appSecret string, ok bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", "", false
	}
	left, right, found := strings.Cut(trimmed, ":")
	if !found {
		left, right, found = strings.Cut(trimmed, "：")
	}
	if !found {
		return "", "", false
	}
	appKey = strings.TrimSpace(left)
	appSecret = strings.TrimSpace(right)
	if appKey == "" || appSecret == "" {
		return "", "", false
	}
	if strings.ContainsAny(appKey, " \t\r\n:：") || strings.ContainsAny(appSecret, " \t\r\n") {
		return "", "", false
	}
	return appKey, appSecret, true
}

// maskYoudaoCredential returns a masked preview of AppKey only, never exposing any character of AppSecret.
func maskYoudaoCredential(raw string) string {
	appKey, _, ok := parseYoudaoCredentials(raw)
	if !ok {
		return maskSecretAPIKey(raw)
	}
	runes := []rune(appKey)
	n := len(runes)
	if n <= 4 {
		return "••••••••"
	}
	if n <= 8 {
		return string(runes[:2]) + "••••" + string(runes[n-2:])
	}
	return string(runes[:4]) + "••••" + string(runes[n-4:])
}

func youdaoLocalizedName(lang string) string {
	return i18n.T20For(lang,
		"有道智云",
		"有道智雲",
		"Youdao Translate",
		"Youdao 翻訳",
		"Youdao Çeviri",
		"Youdao Dịch",
		"Youdao 번역",
		"Youdao Tradutor",
		"Youdao Переводчик",
		"Traductor Youdao",
		"Youdao Übersetzer",
		"Youdao Traduction",
		"Youdao Terjemahan",
		"Youdao แปลภาษา",
		"Youdao Traduttore",
		"Tłumacz Youdao",
		"ترجمة Youdao",
		"Перекладач Youdao",
		"תרגום Youdao",
		"Terjemahan Youdao",
	)
}
func hasTranslateProfile(mode string) bool {
	return isCustomAIAssistMode(mode) || (isMachineMode(mode) && !isFreeMachine(mode))
}

func normalizeTranslationProtocol(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "auto":
		return translationProtocolAuto, true
	case translationProtocolMinimalPrompt:
		return translationProtocolMinimalPrompt, true
	case translationProtocolDirectMT:
		return translationProtocolDirectMT, true
	case translationProtocolChatJSON:
		return translationProtocolChatJSON, true
	default:
		return "", false
	}
}

func isBuiltInDirectMTModelID(modelID string) bool {
	m := strings.ToLower(strings.TrimSpace(modelID))
	if idx := strings.LastIndexByte(m, '/'); idx >= 0 && idx+1 < len(m) {
		m = m[idx+1:]
	}
	return m == "hy-mt2-dev" || m == "hy-mt2-general"
}

func isZhOrEnTargetLang(targetLang string) bool {
	base := strings.ToLower(strings.TrimSpace(targetLang))
	if idx := strings.IndexByte(base, '-'); idx > 0 {
		base = base[:idx]
	}
	return base == "zh" || base == "en"
}

func openAIMTLocalizedName(lang string) string {
	return i18n.T20For(lang,
		"OpenAI 兼容翻译模型",
		"OpenAI 相容翻譯模型",
		"OpenAI-Compatible MT",
		"OpenAI 互換翻訳モデル",
		"OpenAI Uyumlu Çeviri Modeli",
		"Mô hình dịch tương thích OpenAI",
		"OpenAI 호환 번역 모델",
		"MT compatível com OpenAI",
		"OpenAI-совместимый переводчик",
		"MT compatible con OpenAI",
		"OpenAI-kompatibles Übersetzungsmodell",
		"MT compatible OpenAI",
		"MT Kompatibel OpenAI",
		"โมเดลแปลภาษาเข้ากันได้กับ OpenAI",
		"MT compatibile OpenAI",
		"MT zgodny z OpenAI",
		"نموذج ترجمة متوافق مع OpenAI",
		"OpenAI-сумісний перекладач",
		"מודל תרגום תואם OpenAI",
		"Model Terjemahan Serasi OpenAI",
	)
}

func machineProviderCategory(mode string) string {
	switch mode {
	case engineBing, engineGoogle:
		return providerCategoryMachineFree
	case engineOpenAIMT:
		return providerCategoryDedicatedMT
	case engineDeepL, engineDeepLX, engineLibre, engineYoudao:
		return providerCategoryMachineAPI
	default:
		return providerCategoryLLM
	}
}

func machineProvider(mode, lang string) AIAssistProviderSpec {
	if mode == engineOpenAIMT {
		return AIAssistProviderSpec{
			ID:                 mode,
			Name:               openAIMTLocalizedName(lang),
			Category:           providerCategoryDedicatedMT,
			KeyPlaceholder:     "sk-...",
			RecommendedModels:  []string{"hy-mt2-dev", "HY-MT1.5-7B", "qwen-mt-turbo", "translategemma:4b"},
			SupportsModelFetch: true,
			RequiresAPIKey:     false,
			TranslationOnly:    new(true),
			UsesModel:          new(true),
			UsesBaseURL:        new(true),
			AcceptsAPIKey:      new(true),
			Notice: i18n.T20For(lang,
				"说明：专用翻译模型通道面向套用 OpenAI 协议的纯翻译/NMT 端点（如 HY-MT、Qwen-MT、TranslateGemma 或自建翻译代理），不用于下轮建议等通用推理；代码块、行内代码、URL 与占位符会在本地保护后再发送。",
				"說明：專用翻譯模型通道面向套用 OpenAI 協定的純翻譯／NMT 端點（如 HY-MT、Qwen-MT、TranslateGemma 或自建翻譯代理），不用於下輪建議等通用推論；程式碼區塊、行內程式碼、URL 與佔位符會先在本機保護再傳送。",
				"Note: Dedicated MT routes to OpenAI-compatible machine-translation models (such as HY-MT, Qwen-MT, TranslateGemma, or custom NMT gateways) and is never used for Next-Prompt reasoning. Code blocks, inline code, URLs, and placeholders are protected locally before sending.",
				"注意：専用翻訳モデルチャネルは OpenAI 互換の機械翻訳エンドポイント（HY-MT、Qwen-MT、TranslateGemma、独自翻訳ゲートウェイなど）向けであり、次手提案などの汎用推論には使用されません。コードブロック・URL・プレースホルダーは送信前にローカルで保護されます。",
				"Not: Özel çeviri modeli kanalı OpenAI uyumlu makine çevirisi modellerine (HY-MT, Qwen-MT, TranslateGemma veya özel NMT ağ geçitleri) yönlendirilir ve sonraki komut önerileri için kullanılmaz. Kod blokları, URL'ler ve yer tutucular gönderilmeden önce yerelde korunur.",
				"Lưu ý: Kênh mô hình dịch chuyên dụng dùng cho các điểm cuối dịch máy tương thích OpenAI (như HY-MT, Qwen-MT, TranslateGemma hoặc cổng NMT tự dựng) và không dùng cho gợi ý lệnh tiếp theo. Khối mã, URL và trình giữ chỗ được bảo vệ cục bộ trước khi gửi.",
				"안내: 전용 번역 모델 채널은 OpenAI 호환 기계 번역 모델(HY-MT, Qwen-MT, TranslateGemma, 자체 번역 게이트웨이 등) 전용이며 다음 프롬프트 추론에는 사용되지 않습니다. 코드 블록, URL 및 자리표시자는 전송 전 로컬에서 보호됩니다.",
				"Nota: O canal de tradução dedicada usa modelos de tradução automática compatíveis com OpenAI (como HY-MT, Qwen-MT, TranslateGemma ou gateways NMT próprios) e não é usado para sugestões de próximo prompt. Blocos de código, URLs e marcadores são protegidos localmente antes do envio.",
				"Примечание: канал специализированного переводчика предназначен для OpenAI-совместимых моделей машинного перевода (HY-MT, Qwen-MT, TranslateGemma и др.) и не используется для подсказок следующего запроса. Блоки кода, URL и плейсхолдеры защищаются локально перед отправкой.",
				"Nota: El canal de traducción dedicada usa modelos de traducción automática compatibles con OpenAI (como HY-MT, Qwen-MT, TranslateGemma o pasarelas NMT propias) y no se usa para sugerencias del siguiente prompt. Bloques de código, URL y marcadores se protegen localmente antes del envío.",
				"Hinweis: Der dedizierte Übersetzungskanal richtet sich an OpenAI-kompatible Übersetzungsmodelle (wie HY-MT, Qwen-MT, TranslateGemma oder eigene NMT-Gateways) und wird nicht für Next-Prompt-Vorschläge genutzt. Codeblöcke, URLs und Platzhalter werden vor dem Senden lokal geschützt.",
				"Remarque : le canal de traduction dédiée cible les modèles de traduction compatibles OpenAI (HY-MT, Qwen-MT, TranslateGemma ou passerelles NMT personnalisées) et n'est pas utilisé pour les suggestions de prompt. Les blocs de code, URL et espaces réservés sont protégés localement avant l'envoi.",
				"Catatan: Saluran model terjemahan khusus ditujukan bagi endpoint terjemahan mesin yang kompatibel dengan OpenAI (seperti HY-MT, Qwen-MT, TranslateGemma, atau gateway NMT khusus) dan tidak digunakan untuk saran prompt berikutnya. Blok kode, URL, dan placeholder dilindungi secara lokal sebelum dikirim.",
				"หมายเหตุ: ช่องทางโมเดลแปลเฉพาะทางใช้สำหรับโมเดลแปลภาษาที่รองรับโปรโตคอล OpenAI (เช่น HY-MT, Qwen-MT, TranslateGemma หรือเกตเวย์ NMT แบบกำหนดเอง) และจะไม่ถูกใช้สำหรับการแนะนำพรอมต์ถัดไป โค้ด URL และตัวแทนข้อความจะถูกปกป้องในเครื่องก่อนส่ง",
				"Nota: Il canale di traduzione dedicata usa modelli di traduzione automatica compatibili con OpenAI (come HY-MT, Qwen-MT, TranslateGemma o gateway NMT dedicati) e non viene usato per i suggerimenti del prompt successivo. Blocchi di codice, URL e segnaposto vengono protetti localmente prima dell'invio.",
				"Uwaga: Dedykowany kanał tłumaczenia obsługuje modele tłumaczenia maszynowego zgodne z OpenAI (np. HY-MT, Qwen-MT, TranslateGemma lub własne bramki NMT) i nie służy do sugestii kolejnego promptu. Bloki kodu, adresy URL i znaczniki zastępcze są chronione lokalnie przed wysłaniem.",
				"ملاحظة: قناة نماذج الترجمة المخصصة موجّهة لنماذج الترجمة الآلية المتوافقة مع OpenAI (مثل HY-MT وQwen-MT وTranslateGemma أو بوابات NMT الخاصة) ولا تُستخدم لاقتراحات الموجه التالي. تُحمى مقاطع الشيفرة والروابط والعناصر النائبة محليًا قبل الإرسال.",
				"Примітка: канал спеціалізованого перекладача призначений для OpenAI-сумісних моделей машинного перекладу (HY-MT, Qwen-MT, TranslateGemma тощо) і не використовується для підказок наступного запиту. Блоки коду, URL і заповнювачі захищаються локально перед надсиланням.",
				"הערה: ערוץ מודל התרגום הייעודי מיועד למודלי תרגום מכונה תואמי OpenAI (כגון HY-MT, Qwen-MT, TranslateGemma או שערי NMT מותאמים) ואינו משמש להצעות המשך. קטעי קוד, כתובות URL וממלאי מקום מוגנים מקומית לפני השליחה.",
				"Nota: Saluran model terjemahan khusus menyasarkan model terjemahan mesin serasi OpenAI (seperti HY-MT, Qwen-MT, TranslateGemma atau get laluan NMT tersuai) dan tidak digunakan untuk cadangan prom seterusnya. Blok kod, URL dan pemegang tempat dilindungi secara setempat sebelum dihantar.",
			),
		}
	}
	if mode == engineYoudao {
		return AIAssistProviderSpec{
			ID:               mode,
			Name:             youdaoLocalizedName(lang),
			Category:         providerCategoryMachineAPI,
			DefaultBaseURL:   machineBaseURL(mode, "", ""),
			KeyPlaceholder:   "AppKey:AppSecret",
			CredentialFormat: credentialFormatAppKeySecret,
			RequiresAPIKey:   true,
			TranslationOnly:  new(true),
			UsesModel:        new(false),
			UsesBaseURL:      new(true),
			AcceptsAPIKey:    new(true),
			Notice: i18n.T20For(lang,
				"采用有道智云文本翻译 API v3（SHA256 签名），国内直连无需代理；需在有道智云控制台创建应用并绑定「文本翻译」服务。",
				"採用有道智雲文字翻譯 API v3（SHA256 簽章），中國大陸直連無需代理；需在有道智雲控制台建立應用並綁定「文字翻譯」服務。",
				"Uses Youdao Cloud Text Translation API v3 (SHA256 signature) with direct low-latency access in Mainland China. Create an app in the Youdao AI console and bind the Text Translation service first.",
				"Youdao Cloud テキスト翻訳 API v3（SHA256 署名）を使用し、中国本土からプロキシなしで低遅延接続できます。事前に Youdao コンソールでアプリを作成し「テキスト翻訳」サービスを紐付けてください。",
				"Youdao Cloud Metin Çevirisi API v3 (SHA256 imzalı) kullanır ve Çin anakarasında proxy olmadan doğrudan bağlanır. Önce Youdao konsolunda uygulama oluşturup Metin Çevirisi hizmetini bağlayın.",
				"Sử dụng API Dịch văn bản Youdao Cloud v3 (chữ ký SHA256), kết nối trực tiếp không cần proxy tại Trung Quốc. Hãy tạo ứng dụng trên bảng điều khiển Youdao và liên kết dịch vụ Dịch văn bản.",
				"Youdao Cloud 텍스트 번역 API v3(SHA256 서명)를 사용하며 중국 본토에서 프록시 없이 직접 연결됩니다. 먼저 Youdao 콘솔에서 앱을 만들고 텍스트 번역 서비스를 연결하세요.",
				"Usa a API v3 de Tradução de Texto Youdao Cloud (assinatura SHA256) com acesso direto na China continental. Crie um aplicativo no console Youdao e vincule o serviço de Tradução de Texto.",
				"Использует API текстового перевода Youdao Cloud v3 (подпись SHA256) с прямым подключением без прокси в Китае. Создайте приложение в консоли Youdao и подключите сервис текстового перевода.",
				"Usa la API v3 de traducción de texto de Youdao Cloud (firma SHA256) con conexión directa sin proxy en China continental. Crea una app en la consola de Youdao y vincula el servicio de traducción de texto.",
				"Nutzt die Youdao Cloud Textübersetzungs-API v3 (SHA256-Signatur) mit direkter Verbindung ohne Proxy in Festlandchina. Erstelle zuerst eine App in der Youdao-Konsole und verknüpfe den Textübersetzungsdienst.",
				"Utilise l'API v3 de traduction de texte Youdao Cloud (signature SHA256) avec accès direct sans proxy en Chine continentale. Créez une application dans la console Youdao et liez le service de traduction de texte.",
				"Menggunakan API Terjemahan Teks Youdao Cloud v3 (tanda tangan SHA256) dengan koneksi langsung tanpa proksi di Tiongkok daratan. Buat aplikasi di konsol Youdao dan tautkan layanan Terjemahan Teks.",
				"ใช้ Youdao Cloud Text Translation API v3 (ลายเซ็น SHA256) เชื่อมต่อตรงโดยไม่ต้องใช้พร็อกซีในจีนแผ่นดินใหญ่ โปรดสร้างแอปในคอนโซล Youdao และผูกบริการแปลข้อความก่อน",
				"Usa l'API v3 di traduzione testo Youdao Cloud (firma SHA256) con accesso diretto senza proxy in Cina continentale. Crea un'app nella console Youdao e associa il servizio di traduzione testo.",
				"Korzysta z API tłumaczenia tekstu Youdao Cloud v3 (podpis SHA256) z bezpośrednim połączeniem bez proxy w Chinach. Utwórz aplikację w konsoli Youdao i powiąż usługę tłumaczenia tekstu.",
				"يستخدم واجهة Youdao Cloud لترجمة النصوص v3 (بتوقيع SHA256) باتصال مباشر دون وكيل في الصين. أنشئ تطبيقًا في لوحة تحكم Youdao واربط خدمة ترجمة النصوص أولًا.",
				"Використовує API текстового перекладу Youdao Cloud v3 (підпис SHA256) із прямим підключенням без проксі в Китаї. Створіть застосунок у консолі Youdao та прив’яжіть сервіс текстового перекладу.",
				"משתמש ב-Youdao Cloud Text Translation API v3 (חתימת SHA256) עם גישה ישירה ללא פרוקסי בסין. צרו אפליקציה במסוף Youdao וקשרו אליה את שירות תרגום הטקסט.",
				"Menggunakan API Terjemahan Teks Youdao Cloud v3 (tandatangan SHA256) dengan sambungan terus tanpa proksi di Tanah Besar China. Cipta aplikasi di konsol Youdao dan pautkan perkhidmatan Terjemahan Teks.",
			),
		}
	}
	spec := AIAssistProviderSpec{
		ID:              mode,
		Name:            machineNames[mode],
		Category:        machineProviderCategory(mode),
		TranslationOnly: new(true),
		UsesModel:       new(false),
		UsesBaseURL:     new(!isFreeMachine(mode)),
		AcceptsAPIKey:   new(!isFreeMachine(mode)),
		RequiresAPIKey:  mode == engineDeepL,
		DefaultBaseURL:  machineBaseURL(mode, "", ""),
	}
	if isFreeMachine(mode) {
		spec.Notice = i18n.T20For(lang,
			"说明：免费机翻通道无需 API Key，文本会发送至第三方公共翻译接口并受限流约束；代码块、行内代码、URL 与文件路径已在本地占位保护。",
			"說明：免費機翻通道無需 API Key，文字會傳送至第三方公開翻譯介面並受限流限制；程式碼區塊、行內程式碼、URL 與檔案路徑已在本機佔位保護。",
			"Note: Free machine translation requires no API key. Translatable prose is sent to a third-party public translation endpoint subject to rate limits; code blocks, inline code, URLs, and file paths are kept local via placeholders.",
			"注意：無料機械翻訳は API Key 不要ですが、翻訳対象テキストは外部の公開翻訳エンドポイントへ送信されレート制限の対象となります（コードブロック・URL・ファイルパスはローカルで保護されます）。",
			"Not: Ücretsiz makine çevirisi API anahtarı gerektirmez. Çevrilecek metinler hız sınırına tabi üçüncü taraf genel çeviri uç noktasına gönderilir; kod blokları, URL'ler ve dosya yolları yerelde yer tutucularla korunur.",
			"Lưu ý: Dịch máy miễn phí không cần API Key. Văn bản dịch sẽ được gửi tới dịch vụ công khai bên thứ ba và chịu giới hạn tần suất; khối mã, URL và đường dẫn tệp được giữ cục bộ bằng trình giữ chỗ.",
			"안내: 무료 기계 번역은 API 키가 필요 없으나, 번역 대상 텍스트가 외부 공개 번역 엔드포인트로 전송되며 호출 제한이 적용됩니다. 코드 블록, URL, 파일 경로는 로컬에서 자리표시자로 보호됩니다.",
			"Nota: A tradução automática gratuita dispensa chave de API. O texto traduzível é enviado a um endpoint público de terceiros sujeito a limites de taxa; blocos de código, URLs e caminhos de arquivos permanecem locais.",
			"Примечание: бесплатный машинный перевод не требует API-ключа. Переводимый текст отправляется на публичный сторонний сервис с ограничениями частоты; блоки кода, URL и пути к файлам защищены локально.",
			"Nota: La traducción automática gratuita no requiere clave de API. El texto traducible se envía a un servicio público de terceros sujeto a límites de frecuencia; los bloques de código, URL y rutas se protegen localmente.",
			"Hinweis: Kostenlose maschinelle Übersetzung benötigt keinen API-Schlüssel. Zu übersetzender Text wird an einen öffentlichen Drittanbieter-Endpunkt mit Ratenlimits gesendet; Codeblöcke, URLs und Dateipfade bleiben lokal geschützt.",
			"Remarque : la traduction automatique gratuite ne nécessite aucune clé API. Le texte à traduire est envoyé à un service public tiers soumis à des limites de débit ; les blocs de code, URL et chemins de fichiers restent locaux.",
			"Catatan: Terjemahan mesin gratis tidak memerlukan API Key. Teks terjemahan dikirim ke endpoint publik pihak ketiga dengan batas laju; blok kode, URL, dan jalur berkas dilindungi secara lokal.",
			"หมายเหตุ: การแปลอัตโนมัติแบบฟรีไม่ต้องใช้ API Key ข้อความจะถูกส่งไปยังบริการแปลสาธารณะของบุคคลที่สามซึ่งมีข้อจำกัดอัตราคำขอ โดยโค้ด URL และเส้นทางไฟล์จะถูกเก็บไว้ในเครื่อง",
			"Nota: la traduzione automatica gratuita non richiede API Key. Il testo traducibile viene inviato a un servizio pubblico di terze parti soggetto a limiti di frequenza; blocchi di codice, URL e percorsi restano locali.",
			"Uwaga: darmowe tłumaczenie maszynowe nie wymaga klucza API. Tłumaczony tekst trafia do publicznej usługi zewnętrznej z limitami zapytań; bloki kodu, adresy URL i ścieżki plików pozostają lokalnie.",
			"ملاحظة: الترجمة الآلية المجانية لا تحتاج إلى مفتاح API. يُرسل النص القابل للترجمة إلى خدمة خارجية عامة خاضعة لحدود المعدل، بينما تُحفظ مقاطع الشيفرة والروابط والمسارات محليًا.",
			"Примітка: безкоштовний машинний переклад не потребує API-ключа. Текст для перекладу надсилається на публічний сторонній сервіс із лімітами запитів; блоки коду, URL та шляхи файлів залишаються локально.",
			"הערה: תרגום מכונה חינמי אינו דורש מפתח API. הטקסט לתרגום נשלח לשירות ציבורי חיצוני הכפוף למגבלות קצב; קטעי קוד, כתובות URL ונתיבי קבצים נשמרים מקומית.",
			"Nota: Terjemahan mesin percuma tidak memerlukan kunci API. Teks terjemahan dihantar ke titik akhir awam pihak ketiga tertakluk kepada had kadar; blok kod, URL dan laluan fail dilindungi secara setempat.",
		)
	}
	return spec
}

func machineBaseURL(mode, base, key string) string {
	if isFreeMachine(mode) {
		return ""
	}
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base != "" {
		switch mode {
		case engineDeepL:
			if trimmed, ok := strings.CutSuffix(base, "/v2/translate"); ok {
				return trimmed
			}
			return strings.TrimSuffix(base, "/v2")
		case engineLibre:
			return strings.TrimSuffix(base, "/translate")
		}
		return base
	}
	switch mode {
	case engineDeepL:
		if strings.HasSuffix(key, ":fx") {
			return "https://api-free.deepl.com"
		}
		return "https://api.deepl.com"
	case engineLibre:
		return "https://libretranslate.com"
	case engineYoudao:
		return "https://openapi.youdao.com"
	}
	return ""
}

type translationSnapshot struct {
	mode, base, key, model, protocol, lang, langName string
	titleEnabled                                     bool
	version                                          uint64
}

func (p *Proxy) translationSnapshot() translationSnapshot {
	if p == nil {
		return translationSnapshot{}
	}
	store := &p.aiAssistPrefs
	store.mu.Lock()
	defer store.mu.Unlock()
	store.ensureLoadedLocked()
	trMode := normalizeTranslateEngineMode(store.prefs.TranslateEngineMode)
	var mode, base, model, key string
	if trMode == "" {
		mode = normalizeAIAssistEngineMode(store.prefs.EngineMode)
		base = store.prefs.CustomBaseURL
		model = store.prefs.CustomModel
		key = store.activePrimaryKeyLocked()
	} else {
		mode = trMode
		base = store.prefs.TranslateCustomBaseURL
		model = store.prefs.TranslateCustomModel
		key = store.activeTranslateKeyLocked()
	}
	protocol, _ := normalizeTranslationProtocol(store.prefs.TranslationProtocol)
	return translationSnapshot{
		mode: mode, base: base, key: key, model: model, protocol: protocol,
		lang: store.prefs.TitleTranslateLang, langName: store.prefs.TitleTranslateLangName,
		titleEnabled: store.prefs.TitleTranslateEnabled, version: store.translateVersion.Load(),
	}
}

func (snap translationSnapshot) current(p *Proxy) bool {
	return snap.version == p.aiAssistPrefs.translateVersion.Load()
}
func (snap translationSnapshot) IsMachine() bool { return isMachineMode(snap.mode) }

// effectiveOpenAIMTProtocol returns the wire protocol ("direct_mt" or "minimal_prompt")
// when this snapshot should execute via the dedicated OpenAI-compatible MT pipeline,
// or "" when it should remain on the standard chat/JSON LLM pipeline.
func (snap translationSnapshot) effectiveOpenAIMTProtocol(targetLang string) string {
	switch snap.mode {
	case engineOpenAIMT:
		switch snap.protocol {
		case translationProtocolDirectMT:
			return translationProtocolDirectMT
		case translationProtocolMinimalPrompt:
			return translationProtocolMinimalPrompt
		default:
			if isBuiltInDirectMTModelID(snap.model) && isZhOrEnTargetLang(targetLang) {
				return translationProtocolDirectMT
			}
			return translationProtocolMinimalPrompt
		}
	case AIAssistEngineOpenAI:
		switch snap.protocol {
		case translationProtocolChatJSON:
			return ""
		case translationProtocolDirectMT:
			return translationProtocolDirectMT
		case translationProtocolMinimalPrompt:
			return translationProtocolMinimalPrompt
		default:
			if isBuiltInDirectMTModelID(snap.model) && isZhOrEnTargetLang(targetLang) {
				return translationProtocolDirectMT
			}
			return ""
		}
	default:
		return ""
	}
}

// UsesMachineRoute reports whether this translation snapshot should execute through the
// unified machine-translation pipeline (native MT providers, dedicated openai_mt channel,
// or backwards-compatible direct_mt/minimal_prompt protocol overrides on OpenAI endpoints).
func (snap translationSnapshot) UsesMachineRoute(targetLang string) bool {
	return snap.IsMachine() || snap.effectiveOpenAIMTProtocol(targetLang) != ""
}

// machineRouteSnapshot returns a snapshot ready for p.translateMachine, preserving the
// resolved base URL, model, key, and OpenAI MT wire protocol for legacy OpenAI compat overrides.
func (snap translationSnapshot) machineRouteSnapshot(targetLang string) translationSnapshot {
	if snap.IsMachine() {
		return snap
	}
	if proto := snap.effectiveOpenAIMTProtocol(targetLang); proto != "" {
		routed := snap
		routed.mode = engineOpenAIMT
		routed.protocol = proto
		if strings.TrimSpace(routed.base) == "" {
			routed.base = defaultBaseURLForAIAssistMode(AIAssistEngineOpenAI)
		}
		if strings.TrimSpace(routed.model) == "" {
			routed.model = "gpt-6-luna"
		}
		return routed
	}
	return snap
}

func machineLanguage(mode, lang string) (string, error) {
	if isMachineMode(mode) {
		switch lang {
		case "zh-Hans", "zh-Hant", "en", "ja", "tr", "vi", "ko", "pt-BR", "ru", "es", "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms":
			switch mode {
			case engineOpenAIMT:
				return lang, nil
			case engineBing:
				if lang == "pt-BR" {
					return "pt", nil
				}
			case engineGoogle:
				if lang == "zh-Hans" {
					return "zh-CN", nil
				}
				if lang == "zh-Hant" {
					return "zh-TW", nil
				}
			case engineDeepL, engineDeepLX:
				if mode == engineDeepLX && lang == "th" {
					return "", errors.New("DeepLX does not support th")
				}
				if lang == "en" {
					return "EN-US", nil
				}
				return strings.ToUpper(lang), nil
			case engineLibre:
				switch lang {
				case "zh-Hans":
					return "zh", nil
				case "zh-Hant":
					return "zt", nil
				case "pt-BR":
					return "pb", nil
				}
			case engineYoudao:
				switch lang {
				case "zh-Hans":
					return "zh-CHS", nil
				case "zh-Hant":
					return "zh-CHT", nil
				case "pt-BR":
					return "pt", nil
				}
			}
			return lang, nil
		}
	}
	return "", fmt.Errorf("unsupported translation target %q for %s", lang, mode)
}

func openAIMTRequiresBaseURLError(lang string) string {
	return i18n.T20For(lang,
		"OpenAI 兼容翻译模型需要填写 Base URL。",
		"OpenAI 相容翻譯模型需要填寫 Base URL。",
		"OpenAI-Compatible MT requires a Base URL.",
		"OpenAI 互換翻訳モデルには Base URL の入力が必要です。",
		"OpenAI Uyumlu Çeviri Modeli için Base URL gereklidir.",
		"Mô hình dịch tương thích OpenAI cần có Base URL.",
		"OpenAI 호환 번역 모델에는 Base URL이 필요합니다.",
		"MT compatível com OpenAI requer uma Base URL.",
		"Для OpenAI-совместимого переводчика требуется Base URL.",
		"MT compatible con OpenAI requiere una Base URL.",
		"Für das OpenAI-kompatible Übersetzungsmodell ist eine Base URL erforderlich.",
		"MT compatible OpenAI nécessite une Base URL.",
		"MT Kompatibel OpenAI memerlukan Base URL.",
		"โมเดลแปลภาษาเข้ากันได้กับ OpenAI ต้องระบุ Base URL",
		"MT compatibile OpenAI richiede una Base URL.",
		"MT zgodny z OpenAI wymaga podania Base URL.",
		"يتطلب نموذج الترجمة المتوافق مع OpenAI إدخال Base URL.",
		"Для OpenAI-сумісного перекладача потрібен Base URL.",
		"מודל תרגום תואם OpenAI מחייב Base URL.",
		"Model Terjemahan Serasi OpenAI memerlukan Base URL.",
	)
}

func openAIMTRequiresModelIDError(lang string) string {
	return i18n.T20For(lang,
		"OpenAI 兼容翻译模型需要填写模型 ID。",
		"OpenAI 相容翻譯模型需要填寫模型 ID。",
		"OpenAI-Compatible MT requires a Model ID.",
		"OpenAI 互換翻訳モデルにはモデル ID の入力が必要です。",
		"OpenAI Uyumlu Çeviri Modeli için Model ID gereklidir.",
		"Mô hình dịch tương thích OpenAI cần có ID mô hình.",
		"OpenAI 호환 번역 모델에는 모델 ID가 필요합니다.",
		"MT compatível com OpenAI requer um ID do modelo.",
		"Для OpenAI-совместимого переводчика требуется ID модели.",
		"MT compatible con OpenAI requiere un ID del modelo.",
		"Für das OpenAI-kompatible Übersetzungsmodell ist eine Modell-ID erforderlich.",
		"MT compatible OpenAI nécessite un ID de modèle.",
		"MT Kompatibel OpenAI memerlukan ID model.",
		"โมเดลแปลภาษาเข้ากันได้กับ OpenAI ต้องระบุรหัสโมเดล",
		"MT compatibile OpenAI richiede un ID modello.",
		"MT zgodny z OpenAI wymaga podania ID modelu.",
		"يتطلب نموذج الترجمة المتوافق مع OpenAI إدخال معرّف النموذج.",
		"Для OpenAI-сумісного перекладача потрібен ID моделі.",
		"מודל תרגום תואם OpenAI מחייב מזהה מודל.",
		"Model Terjemahan Serasi OpenAI memerlukan ID model.",
	)
}

func deepLXRequiresBaseURLError(lang string) string {
	return i18n.T20For(lang,
		"DeepLX 需要填写 Base URL。",
		"DeepLX 需要填寫 Base URL。",
		"DeepLX requires a Base URL.",
		"DeepLX には Base URL の入力が必要です。",
		"DeepLX için Base URL gereklidir.",
		"DeepLX cần có Base URL.",
		"DeepLX에는 Base URL이 필요합니다.",
		"DeepLX requer uma Base URL.",
		"Для DeepLX требуется Base URL.",
		"DeepLX requiere una Base URL.",
		"Für DeepLX ist eine Base URL erforderlich.",
		"DeepLX nécessite une Base URL.",
		"DeepLX memerlukan Base URL.",
		"DeepLX ต้องระบุ Base URL",
		"DeepLX richiede una Base URL.",
		"DeepLX wymaga podania Base URL.",
		"يتطلب DeepLX إدخال Base URL.",
		"Для DeepLX потрібен Base URL.",
		"DeepLX מחייב Base URL.",
		"DeepLX memerlukan Base URL.",
	)
}

func deepLRequiresAPIKeyError(lang string) string {
	return i18n.T20For(lang,
		"DeepL 需要填写 API Key。",
		"DeepL 需要填寫 API Key。",
		"DeepL requires an API key.",
		"DeepL には API Key の入力が必要です。",
		"DeepL için API Key gereklidir.",
		"DeepL cần có API Key.",
		"DeepL에는 API 키가 필요합니다.",
		"DeepL requer uma chave de API.",
		"Для DeepL требуется API-ключ.",
		"DeepL requiere una clave de API.",
		"Für DeepL ist ein API-Schlüssel erforderlich.",
		"DeepL nécessite une clé API.",
		"DeepL memerlukan API Key.",
		"DeepL ต้องระบุ API Key",
		"DeepL richiede una chiave API.",
		"DeepL wymaga klucza API.",
		"يتطلب DeepL إدخال مفتاح API.",
		"Для DeepL потрібен API-ключ.",
		"DeepL מחייב מפתח API.",
		"DeepL memerlukan kunci API.",
	)
}

func youdaoRequiresCredentialsError(lang string) string {
	return i18n.T20For(lang,
		"有道智云需要同时填写应用 ID (AppKey) 和应用密钥 (AppSecret)。",
		"有道智雲需要同時填寫應用 ID (AppKey) 與應用密鑰 (AppSecret)。",
		"Youdao Translate requires both App ID (AppKey) and App Secret (AppSecret).",
		"Youdao 翻訳にはアプリ ID（AppKey）とアプリシークレット（AppSecret）の両方が必要です。",
		"Youdao Çeviri için hem Uygulama Kimliği (AppKey) hem de Uygulama Gizli Anahtarı (AppSecret) gereklidir.",
		"Youdao Dịch cần điền cả ID ứng dụng (AppKey) và Khóa bí mật ứng dụng (AppSecret).",
		"Youdao 번역에는 앱 ID(AppKey)와 앱 시크릿(AppSecret)이 모두 필요합니다.",
		"Youdao Tradutor requer o ID do aplicativo (AppKey) e o segredo do aplicativo (AppSecret).",
		"Для Youdao Переводчика требуются и ID приложения (AppKey), и секретный ключ (AppSecret).",
		"Traductor Youdao requiere tanto el ID de aplicación (AppKey) como la clave secreta (AppSecret).",
		"Youdao Übersetzer erfordert sowohl die App-ID (AppKey) als auch den App-Secret (AppSecret).",
		"Youdao Traduction nécessite l'ID d'application (AppKey) et la clé secrète (AppSecret).",
		"Youdao Terjemahan memerlukan ID Aplikasi (AppKey) dan Kunci Rahasia (AppSecret).",
		"Youdao แปลภาษาต้องระบุทั้ง App ID (AppKey) และ App Secret (AppSecret)",
		"Youdao Traduttore richiede sia l'ID app (AppKey) che il segreto app (AppSecret).",
		"Tłumacz Youdao wymaga zarówno identyfikatora aplikacji (AppKey), jak i klucza tajnego (AppSecret).",
		"يتطلب Youdao إدخال معرّف التطبيق (AppKey) والمفتاح السري للتطبيق (AppSecret) معًا.",
		"Для Youdao потрібні й ID застосунку (AppKey), і секретний ключ (AppSecret).",
		"תרגום Youdao דורש גם מזהה אפליקציה (AppKey) וגם מפתח סודי (AppSecret).",
		"Terjemahan Youdao memerlukan kedua-dua ID Aplikasi (AppKey) dan Rahsia Aplikasi (AppSecret).",
	)
}

func machineTranslateOnlyError(lang string) string {
	return i18n.T20For(lang,
		"机器翻译引擎仅支持用于智能翻译。",
		"機器翻譯引擎僅支援用於智慧翻譯。",
		"Machine translation engines are only supported for Smart Translation.",
		"機械翻訳エンジンはスマート翻訳でのみ利用できます。",
		"Makine çevirisi motorları yalnızca Akıllı Çeviri için desteklenir.",
		"Động cơ dịch máy chỉ hỗ trợ cho Dịch thông minh.",
		"기계 번역 엔진은 스마트 번역에서만 지원됩니다.",
		"Motores de tradução automática são suportados apenas para Tradução Inteligente.",
		"Движки машинного перевода поддерживаются только для умного перевода.",
		"Los motores de traducción automática solo son compatibles con Traducción inteligente.",
		"Engines für maschinelle Übersetzung werden nur für intelligente Übersetzung unterstützt.",
		"Les moteurs de traduction automatique sont uniquement pris en charge pour la traduction intelligente.",
		"Mesin terjemahan mesin hanya didukung untuk Terjemahan Cerdas.",
		"เอนจินแปลภาษาด้วยเครื่องรองรับเฉพาะการแปลภาษาอัจฉริยะเท่านั้น",
		"I motori di traduzione automatica sono supportati solo per la traduzione intelligente.",
		"Silniki tłumaczenia maszynowego są obsługiwane tylko w inteligentnym tłumaczeniu.",
		"محركات الترجمة الآلية مدعومة للترجمة الذكية فقط.",
		"Рушії машинного перекладу підтримуються лише для розумного перекладу.",
		"מנועי תרגום מכונה נתמכים רק עבור תרגום חכם.",
		"Enjin terjemahan mesin hanya disokong untuk Terjemahan Pintar.",
	)
}

func noTranslationReturnedError(lang string) string {
	return i18n.T20For(lang,
		"未返回翻译结果",
		"未傳回翻譯結果",
		"No translation returned",
		"翻訳結果が返されませんでした",
		"Çeviri sonucu döndürülmedi",
		"Không có kết quả dịch trả về",
		"번역 결과가 반환되지 않았습니다",
		"Nenhuma tradução retornada",
		"Перевод не получен",
		"No se devolvió ninguna traducción",
		"Keine Übersetzung zurückgegeben",
		"Aucune traduction renvoyée",
		"Tidak ada terjemahan yang dikembalikan",
		"ไม่ได้รับผลลัพธ์การแปล",
		"Nessuna traduzione restituita",
		"Nie zwrócono tłumaczenia",
		"لم يتم إرجاع أي ترجمة",
		"Переклад не повернуто",
		"לא הוחזר תרגום",
		"Tiada terjemahan dikembalikan",
	)
}
