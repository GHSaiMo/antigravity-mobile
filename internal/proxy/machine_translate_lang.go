package proxy

import (
	"errors"
	"fmt"
	"strings"

	"antigravity-mobile/internal/i18n"
)

const (
	engineBing   = "bing_translate"
	engineGoogle = "google_translate"
	engineDeepL  = "deepl"
	engineDeepLX = "deeplx"
	engineLibre  = "libretranslate"
)

var machineNames = map[string]string{
	engineBing:   "Bing Translate",
	engineGoogle: "Google Translate",
	engineDeepL:  "DeepL",
	engineDeepLX: "DeepLX",
	engineLibre:  "LibreTranslate",
}

var errMachineLLM = errors.New("machine translation cannot run language model requests")

func isMachineMode(mode string) bool { return machineNames[mode] != "" }
func isFreeMachine(mode string) bool { return mode == engineBing || mode == engineGoogle }
func hasTranslateProfile(mode string) bool {
	return isCustomAIAssistMode(mode) || (isMachineMode(mode) && !isFreeMachine(mode))
}

func machineProvider(mode, lang string) AIAssistProviderSpec {
	spec := AIAssistProviderSpec{
		ID:              mode,
		Name:            machineNames[mode],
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
			"ملاحظة: الترجمة الآلية المجانية لا تحتاج إلى مفتاح API. يُرسل النص القابل للترجمة إلى خدمة خارجية عامة خاضعة لحدود المعدل، بينما تُحفظ مقاطع الشيفرة والروابط والمسارات محلياً.",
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
	}
	return ""
}

type translationSnapshot struct {
	mode, base, key, model, lang, langName string
	titleEnabled                           bool
	version                                uint64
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
	return translationSnapshot{
		mode: mode, base: base, key: key, model: model,
		lang: store.prefs.TitleTranslateLang, langName: store.prefs.TitleTranslateLangName,
		titleEnabled: store.prefs.TitleTranslateEnabled, version: store.translateVersion.Load(),
	}
}

func (snap translationSnapshot) current(p *Proxy) bool {
	return snap.version == p.aiAssistPrefs.translateVersion.Load()
}
func (snap translationSnapshot) IsMachine() bool { return isMachineMode(snap.mode) }

func machineLanguage(mode, lang string) (string, error) {
	if isMachineMode(mode) {
		switch lang {
		case "zh-Hans", "zh-Hant", "en", "ja", "tr", "vi", "ko", "pt-BR", "ru", "es", "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms":
			switch mode {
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
			}
			return lang, nil
		}
	}
	return "", fmt.Errorf("unsupported translation target %q for %s", lang, mode)
}
