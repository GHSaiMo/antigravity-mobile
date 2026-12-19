package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"antigravity-mobile/internal/i18n"
)

const (
	swarmTextMaxInputRunes      = 600
	swarmTextMaxOutputRunes     = 600
	swarmTranslateMaxBatchItems = 32
	swarmTranslateChunkSize     = 12
	swarmTranslateBatchTimeout  = 18 * time.Second
	swarmTranslateInitialWait   = 2500 * time.Millisecond
	swarmTranslatePollWait      = 1000 * time.Millisecond
)

// translateSwarmToolActivityFast deterministically translates synthetic tool-activity labels
// produced by describeSwarmToolCall / readMemberTranscriptSummary in 0ms with zero LLM tokens.
// When preserveGenericWait is true (active working member), "Waiting for posts" is kept compatible
// with client isGenericWaitLabel checks so generic idle wait text stays suppressed.
func translateSwarmToolActivityFast(raw, targetLang string, preserveGenericWait bool) (string, bool) {
	t := strings.TrimSpace(raw)
	if t == "" {
		return "", false
	}

	lowerLang := strings.ToLower(strings.TrimSpace(targetLang))
	baseLang := lowerLang
	if idx := strings.IndexByte(lowerLang, '-'); idx > 0 {
		baseLang = lowerLang[:idx]
	}
	isHant := strings.HasPrefix(lowerLang, "zh-hant") ||
		strings.HasPrefix(lowerLang, "zh-tw") ||
		strings.HasPrefix(lowerLang, "zh-hk") ||
		strings.HasPrefix(lowerLang, "zh-mo")

	if t == "Waiting for posts" {
		if preserveGenericWait {
			if baseLang == "zh" && !isHant {
				return "等待新消息", true
			}
			// Keep verbatim so client isGenericWaitLabel suppresses it without billing the LLM.
			return t, true
		}
		switch baseLang {
		case "zh":
			if isHant {
				return "等待新訊息", true
			}
			return "等待新消息", true
		case "ja":
			return "投稿を待機中", true
		case "tr":
			return "Yeni mesaj bekleniyor", true
		case "vi":
			return "Đang chờ bài đăng mới", true
		case "ko":
			return "새 게시물 대기 중", true
		case "pt":
			return "Aguardando novas mensagens", true
		case "ru":
			return "Ожидание новых сообщений", true
		case "es":
			return "Esperando nuevos mensajes", true
		case "de":
			return "Warten auf neue Beiträge", true
		case "fr":
			return "En attente de nouveaux messages", true
		case "id", "in":
			return "Menunggu pesan baru", true
		case "th":
			return "รอข้อความใหม่", true
		case "it":
			return "In attesa di nuovi messaggi", true
		case "pl":
			return "Oczekiwanie na nowe wpisy", true
		case "ar":
			return "بانتظار رسائل جديدة", true
		case "uk":
			return "Очікування нових повідомлень", true
		case "he", "iw":
			return "ממתין להודעות חדשות", true
		case "ms":
			return "Menunggu hantaran baharu", true
		}
		return "", false
	}

	switch t {
	case "Reading the board":
		switch baseLang {
		case "zh":
			if isHant {
				return "查看協作板", true
			}
			return "查看协作板", true
		case "ja":
			return "ボードを確認中", true
		case "tr":
			return "Pano okunuyor", true
		case "vi":
			return "Đang đọc bảng cộng tác", true
		case "ko":
			return "협업 보드 읽는 중", true
		case "pt":
			return "Lendo o painel", true
		case "ru":
			return "Чтение доски", true
		case "es":
			return "Leyendo el tablero", true
		case "de":
			return "Board wird gelesen", true
		case "fr":
			return "Lecture du tableau", true
		case "id", "in":
			return "Membaca papan", true
		case "th":
			return "กำลังอ่านบอร์ด", true
		case "it":
			return "Lettura della bacheca", true
		case "pl":
			return "Czytanie tablicy", true
		case "ar":
			return "جارٍ قراءة اللوحة", true
		case "uk":
			return "Читання дошки", true
		case "he", "iw":
			return "קורא את הלוח", true
		case "ms":
			return "Membaca papan", true
		}
		return "", false
	case "Posting to the board":
		switch baseLang {
		case "zh":
			if isHant {
				return "發送協作板訊息", true
			}
			return "发送协作板消息", true
		case "ja":
			return "ボードに投稿中", true
		case "tr":
			return "Panoya yazılıyor", true
		case "vi":
			return "Đang đăng lên bảng cộng tác", true
		case "ko":
			return "협업 보드에 게시 중", true
		case "pt":
			return "Postando no painel", true
		case "ru":
			return "Публикация на доске", true
		case "es":
			return "Publicando en el tablero", true
		case "de":
			return "Beitrag wird veröffentlicht", true
		case "fr":
			return "Publication sur le tableau", true
		case "id", "in":
			return "Memposting ke papan", true
		case "th":
			return "กำลังโพสต์ลงบอร์ด", true
		case "it":
			return "Pubblicazione in bacheca", true
		case "pl":
			return "Publikowanie na tablicy", true
		case "ar":
			return "جارٍ النشر على اللوحة", true
		case "uk":
			return "Публікація на дошці", true
		case "he", "iw":
			return "מפרסם בלוח", true
		case "ms":
			return "Menghantar ke papan", true
		}
		return "", false
	case "Replying…", "Replying...":
		switch baseLang {
		case "zh":
			if isHant {
				return "正在回覆…", true
			}
			return "正在回复…", true
		case "ja":
			return "返信中…", true
		case "tr":
			return "Yanıtlanıyor…", true
		case "vi":
			return "Đang trả lời…", true
		case "ko":
			return "답변 중…", true
		case "pt":
			return "Respondendo…", true
		case "ru":
			return "Отвечает…", true
		case "es":
			return "Respondiendo…", true
		case "de":
			return "Antwortet…", true
		case "fr":
			return "Réponse en cours…", true
		case "id", "in":
			return "Membalas…", true
		case "th":
			return "กำลังตอบกลับ…", true
		case "it":
			return "Risposta in corso…", true
		case "pl":
			return "Odpowiada…", true
		case "ar":
			return "جارٍ الرد…", true
		case "uk":
			return "Відповідає…", true
		case "he", "iw":
			return "משיב…", true
		case "ms":
			return "Membalas…", true
		}
		return "", false
	case "Working", "Working…", "Working...":
		switch baseLang {
		case "zh":
			if isHant {
				return "工作中…", true
			}
			return "工作中…", true
		case "ja":
			return "作業中…", true
		case "tr":
			return "Çalışıyor…", true
		case "vi":
			return "Đang xử lý…", true
		case "ko":
			return "작업 중…", true
		case "pt":
			return "Trabalhando…", true
		case "ru":
			return "Работает…", true
		case "es":
			return "Trabajando…", true
		case "de":
			return "Arbeitet…", true
		case "fr":
			return "En cours…", true
		case "id", "in":
			return "Bekerja…", true
		case "th":
			return "กำลังทำงาน…", true
		case "it":
			return "In corso…", true
		case "pl":
			return "Pracuje…", true
		case "ar":
			return "يعمل…", true
		case "uk":
			return "Працює…", true
		case "he", "iw":
			return "עובד…", true
		case "ms":
			return "Sedang bekerja…", true
		}
		return "", false
	case "Thinking", "Thinking…", "Thinking...":
		switch baseLang {
		case "zh":
			return "思考中…", true
		case "ja":
			return "思考中…", true
		case "tr":
			return "Düşünüyor…", true
		case "vi":
			return "Đang suy nghĩ…", true
		case "ko":
			return "생각 중…", true
		case "pt":
			return "Pensando…", true
		case "ru":
			return "Думает…", true
		case "es":
			return "Pensando…", true
		case "de":
			return "Denkt nach…", true
		case "fr":
			return "Réflexion…", true
		case "id", "in":
			return "Berpikir…", true
		case "th":
			return "กำลังคิด…", true
		case "it":
			return "Riflessione…", true
		case "pl":
			return "Myśli…", true
		case "ar":
			return "يفكر…", true
		case "uk":
			return "Міркує…", true
		case "he", "iw":
			return "חושב…", true
		case "ms":
			return "Sedang berfikir…", true
		}
		return "", false
	}

	type prefixMap struct {
		prefix string
		zhHans string
		zhHant string
		ja     string
		tr     string
		vi     string
		ko     string
		ptBR   string
		ru     string
		es     string
		de     string
		fr     string
		id     string
		th     string
		it     string
		pl     string
		ar     string
		uk     string
		he     string
		ms     string
	}
	for _, pm := range []prefixMap{
		{prefix: "Read ", zhHans: "读取 ", zhHant: "讀取 ", ja: "読み込み: ", tr: "Okunuyor: ", vi: "Đọc ", ko: "읽는 중: ", ptBR: "Lendo ", ru: "Чтение ", es: "Leyendo ", de: "Lesen: ", fr: "Lecture : ", id: "Membaca ", th: "กำลังอ่าน ", it: "Lettura: ", pl: "Odczyt: ", ar: "قراءة ", uk: "Читання ", he: "קריאת ", ms: "Membaca "},
		{prefix: "Reading ", zhHans: "正在读取 ", zhHant: "正在讀取 ", ja: "読み込み中: ", tr: "Okunuyor: ", vi: "Đang đọc ", ko: "읽는 중: ", ptBR: "Lendo ", ru: "Чтение ", es: "Leyendo ", de: "Liest: ", fr: "Lecture : ", id: "Membaca ", th: "กำลังอ่าน ", it: "Lettura: ", pl: "Odczytywanie: ", ar: "جارٍ قراءة ", uk: "Читання ", he: "קורא את ", ms: "Sedang membaca "},
		{prefix: "Edit ", zhHans: "编辑 ", zhHant: "編輯 ", ja: "編集: ", tr: "Düzenleniyor: ", vi: "Chỉnh sửa ", ko: "편집 중: ", ptBR: "Editando ", ru: "Редактирование ", es: "Editando ", de: "Bearbeiten: ", fr: "Modification : ", id: "Mengedit ", th: "กำลังแก้ไข ", it: "Modifica: ", pl: "Edycja: ", ar: "تعديل ", uk: "Редагування ", he: "עריכת ", ms: "Menyunting "},
		{prefix: "Editing ", zhHans: "正在编辑 ", zhHant: "正在編輯 ", ja: "編集中: ", tr: "Düzenleniyor: ", vi: "Đang sửa ", ko: "편집 중: ", ptBR: "Editando ", ru: "Редактирование ", es: "Editando ", de: "Bearbeitet: ", fr: "Modification : ", id: "Mengedit ", th: "กำลังแก้ไข ", it: "Modifica: ", pl: "Edytowanie: ", ar: "جارٍ تعديل ", uk: "Редагування ", he: "עורך את ", ms: "Sedang menyunting "},
		{prefix: "Write ", zhHans: "写入 ", zhHant: "寫入 ", ja: "書き込み: ", tr: "Yazılıyor: ", vi: "Ghi ", ko: "작성 중: ", ptBR: "Gravando ", ru: "Запись ", es: "Escribiendo ", de: "Schreiben: ", fr: "Écriture : ", id: "Menulis ", th: "กำลังเขียน ", it: "Scrittura: ", pl: "Zapis: ", ar: "كتابة ", uk: "Запис ", he: "כתיבת ", ms: "Menulis "},
		{prefix: "Writing ", zhHans: "正在写入 ", zhHant: "正在寫入 ", ja: "書き込み中: ", tr: "Yazılıyor: ", vi: "Đang ghi ", ko: "작성 중: ", ptBR: "Escrevendo ", ru: "Запись ", es: "Escribiendo ", de: "Schreibt: ", fr: "Écriture : ", id: "Menulis ", th: "กำลังเขียน ", it: "Scrittura: ", pl: "Zapisywanie: ", ar: "جارٍ كتابة ", uk: "Запис ", he: "כותב את ", ms: "Sedang menulis "},
		{prefix: "Search ", zhHans: "搜索 ", zhHant: "搜尋 ", ja: "検索: ", tr: "Aranıyor: ", vi: "Tìm kiếm ", ko: "검색 중: ", ptBR: "Pesquisando ", ru: "Поиск ", es: "Buscando ", de: "Suchen: ", fr: "Recherche : ", id: "Mencari ", th: "กำลังค้นหา ", it: "Ricerca: ", pl: "Szukanie: ", ar: "بحث ", uk: "Пошук ", he: "חיפוש ", ms: "Mencari "},
		{prefix: "Searching ", zhHans: "正在搜索 ", zhHant: "正在搜尋 ", ja: "検索中: ", tr: "Aranıyor: ", vi: "Đang tìm ", ko: "검색 중: ", ptBR: "Pesquisando ", ru: "Поиск ", es: "Buscando ", de: "Sucht: ", fr: "Recherche : ", id: "Mencari ", th: "กำลังค้นหา ", it: "Ricerca: ", pl: "Wyszukiwanie: ", ar: "جارٍ البحث ", uk: "Пошук ", he: "מחפש ", ms: "Sedang mencari "},
		{prefix: "Run ", zhHans: "运行 ", zhHant: "執行 ", ja: "実行: ", tr: "Çalıştırılıyor: ", vi: "Chạy ", ko: "실행 중: ", ptBR: "Executando ", ru: "Запуск ", es: "Ejecutando ", de: "Ausführen: ", fr: "Exécution : ", id: "Menjalankan ", th: "กำลังรัน ", it: "Esecuzione: ", pl: "Uruchomienie: ", ar: "تشغيل ", uk: "Запуск ", he: "הרצת ", ms: "Menjalankan "},
		{prefix: "Running ", zhHans: "正在运行 ", zhHant: "正在執行 ", ja: "実行中: ", tr: "Çalıştırılıyor: ", vi: "Đang chạy ", ko: "실행 중: ", ptBR: "Executando ", ru: "Выполнение ", es: "Ejecutando ", de: "Führt aus: ", fr: "Exécution : ", id: "Menjalankan ", th: "กำลังรัน ", it: "Esecuzione: ", pl: "Wykonywanie: ", ar: "جارٍ تشغيل ", uk: "Виконання ", he: "מריץ ", ms: "Sedang menjalankan "},
		{prefix: "List ", zhHans: "列出 ", zhHant: "列出 ", ja: "一覧: ", tr: "Listeleniyor: ", vi: "Liệt kê ", ko: "목록 조회: ", ptBR: "Listando ", ru: "Список ", es: "Listando ", de: "Auflisten: ", fr: "Listage : ", id: "Mendaftar ", th: "แสดงรายการ ", it: "Elenco: ", pl: "Lista: ", ar: "سرد ", uk: "Список ", he: "רשימת ", ms: "Menyenaraikan "},
		{prefix: "Listing ", zhHans: "正在列出 ", zhHant: "正在列出 ", ja: "一覧表示中: ", tr: "Listeleniyor: ", vi: "Đang liệt kê ", ko: "목록 조회 중: ", ptBR: "Listando ", ru: "Список ", es: "Listando ", de: "Listet auf: ", fr: "Listage : ", id: "Memuat daftar ", th: "กำลังแสดงรายการ ", it: "Elenco: ", pl: "Wyświetlanie: ", ar: "جارٍ سرد ", uk: "Перегляд списку ", he: "מציג רשימת ", ms: "Sedang menyenaraikan "},
	} {
		if strings.HasPrefix(t, pm.prefix) {
			rest := strings.TrimSpace(strings.TrimPrefix(t, pm.prefix))
			if rest == "" {
				return "", false
			}
			// For generic verbs ("Running ", "Listing ", etc.), only fast-translate when the target
			// is a single file/path/symbol token or a shell command so natural phrases like
			// "Running unit tests" still translate cleanly via LLM.
			if pm.prefix == "Running " || pm.prefix == "Run " || pm.prefix == "Listing " || pm.prefix == "List " ||
				pm.prefix == "Reading " || pm.prefix == "Editing " || pm.prefix == "Writing " || pm.prefix == "Searching " {
				if strings.Contains(rest, " ") && !looksLikeShellCommand(rest) && !strings.ContainsAny(rest, `/\._:`) {
					continue
				}
			}
			switch baseLang {
			case "zh":
				if isHant {
					return pm.zhHant + rest, true
				}
				return pm.zhHans + rest, true
			case "ja":
				return pm.ja + rest, true
			case "tr":
				return pm.tr + rest, true
			case "vi":
				return pm.vi + rest, true
			case "ko":
				return pm.ko + rest, true
			case "pt":
				return pm.ptBR + rest, true
			case "ru":
				return pm.ru + rest, true
			case "es":
				return pm.es + rest, true
			case "de":
				return pm.de + rest, true
			case "fr":
				return pm.fr + rest, true
			case "id", "in":
				return pm.id + rest, true
			case "th":
				return pm.th + rest, true
			case "it":
				return pm.it + rest, true
			case "pl":
				return pm.pl + rest, true
			case "ar":
				return pm.ar + rest, true
			case "uk":
				return pm.uk + rest, true
			case "he", "iw":
				return pm.he + rest, true
			case "ms":
				return pm.ms + rest, true
			}
			return "", false
		}
	}

	return "", false
}

// swarmTextNeedsTranslation decides whether a structured Swarm dashboard string needs translation
// into targetLang while skipping code tokens, shell commands, @mentions-only, and text already
// written in the target script.
func swarmTextNeedsTranslation(raw, targetLang string) bool {
	t := strings.TrimSpace(raw)
	if t == "" || utf8.RuneCountInString(t) > swarmTextMaxInputRunes {
		return false
	}
	if (strings.HasPrefix(t, "{") && strings.HasSuffix(t, "}")) ||
		(strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]")) {
		return false
	}
	if looksLikeBareCodeToken(t) || looksLikeShellCommand(t) {
		return false
	}

	proseOnly := stripNonProseTokensForScriptCheck(t)
	if proseOnly == "" {
		return false
	}

	c := countScripts(proseOnly)
	lower := strings.ToLower(strings.TrimSpace(targetLang))
	baseLang := lower
	if idx := strings.IndexByte(lower, '-'); idx > 0 {
		baseLang = lower[:idx]
	}

	switch baseLang {
	case "en":
		return false
	case "zh":
		if c.kana >= 1 || c.hangul >= 2 || c.cyrillic >= 3 || c.arabic >= 3 || c.thai >= 3 || c.hebrew >= 3 {
			return true
		}
		if c.han >= 2 {
			if c.latin == 0 || c.han*3 >= (c.han+c.latin) {
				return false
			}
			if !hasCommonEnglishGlueWord(proseOnly) && !looksLikeEnglishPhrase(proseOnly) {
				return false
			}
		}
		return c.latin >= 3
	case "ja":
		if c.hangul >= 2 || c.cyrillic >= 3 || c.arabic >= 3 || c.thai >= 3 || c.hebrew >= 3 {
			return true
		}
		if c.kana >= 1 && ((c.kana+c.han)*3 >= (c.kana+c.han+c.latin) || !hasCommonEnglishGlueWord(proseOnly)) {
			return false
		}
		return c.latin >= 3 || c.han >= 2
	case "ko":
		if c.kana >= 1 || c.cyrillic >= 3 || c.arabic >= 3 || c.thai >= 3 || c.hebrew >= 3 {
			return true
		}
		if c.hangul >= 2 && (c.hangul*3 >= (c.hangul+c.latin) || !hasCommonEnglishGlueWord(proseOnly)) {
			return false
		}
		return c.latin >= 3 || c.han >= 2
	case "ru", "uk", "bg", "sr":
		if c.kana >= 1 || c.hangul >= 2 || c.arabic >= 3 || c.thai >= 3 || c.hebrew >= 3 {
			return true
		}
		if c.cyrillic >= 2 && (c.cyrillic*3 >= (c.cyrillic+c.latin) || !hasCommonEnglishGlueWord(proseOnly)) {
			return false
		}
		return c.latin >= 3 || c.han >= 2
	case "ar", "fa":
		if c.kana >= 1 || c.hangul >= 2 || c.cyrillic >= 3 || c.thai >= 3 || c.hebrew >= 3 {
			return true
		}
		if c.arabic >= 2 && (c.arabic*3 >= (c.arabic+c.latin) || !hasCommonEnglishGlueWord(proseOnly)) {
			return false
		}
		return c.latin >= 3 || c.han >= 2
	case "th":
		if c.kana >= 1 || c.hangul >= 2 || c.cyrillic >= 3 || c.arabic >= 3 || c.hebrew >= 3 {
			return true
		}
		if c.thai >= 2 && (c.thai*3 >= (c.thai+c.latin) || !hasCommonEnglishGlueWord(proseOnly)) {
			return false
		}
		return c.latin >= 3 || c.han >= 2
	case "he", "iw":
		if c.kana >= 1 || c.hangul >= 2 || c.cyrillic >= 3 || c.arabic >= 3 || c.thai >= 3 {
			return true
		}
		if c.hebrew >= 2 && (c.hebrew*3 >= (c.hebrew+c.latin) || !hasCommonEnglishGlueWord(proseOnly)) {
			return false
		}
		return c.latin >= 3 || c.han >= 2
	default:
		return c.latin >= 3 || c.han >= 2 || c.kana >= 1 || c.hangul >= 2 || c.cyrillic >= 2 || c.arabic >= 2 || c.thai >= 2 || c.hebrew >= 2
	}
}

func buildSwarmBatchTranslatePrompt(items []string, targetLang, targetLangName string) string {
	type promptItem struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	}
	arr := make([]promptItem, len(items))
	for i, text := range items {
		arr[i] = promptItem{
			ID:   strconv.Itoa(i + 1),
			Text: redactSensitiveForAI(text),
		}
	}
	rawJSON, _ := json.Marshal(arr)
	return fmt.Sprintf(`You are a precise UI translator for a multi-agent Swarm collaboration dashboard. Translate EVERY item in the Input JSON into concise, natural %s (%s).
Rules:
- You MUST translate all non-%s prose words into %s. Do NOT leave English titles, goals, workstreams, or status lines untranslated.
- Keep code identifiers, filenames, @agent-names, CLI flags, API/RPC names, model names, product/platform names, and acronyms verbatim (e.g. iOS, Android, Web, UX, ETag, FCM, API, RPC, Git, Xcode, Docker, Markdown, @coordinator).
- Only return an item unchanged if it is ALREADY written in %s.
- Keep each translation clean and natural for a mobile dashboard card (no numbering, no bullet prefix, no surrounding quotes).
- Return ONLY a valid JSON object mapping each id string to its translated text. No markdown code fences, no commentary.

Input JSON:
%s`, targetLangName, targetLang, targetLangName, targetLangName, targetLangName, string(rawJSON))
}

func cleanSwarmTranslatedOutput(raw string, maxRunes int, orig string) string {
	s := stripOuterMarkdownFence(raw)
	if idx := strings.IndexByte(s, '\n'); idx >= 0 && !strings.Contains(orig, "\n") {
		s = strings.TrimSpace(s[:idx])
	}
	s = strings.Trim(s, "\"'`「」『』«»“”")
	origTrim := strings.TrimSpace(orig)
	if !strings.HasSuffix(origTrim, ".") && !strings.HasSuffix(origTrim, "。") && !strings.HasSuffix(origTrim, "…") {
		s = strings.TrimRight(s, "。.")
	}
	s = strings.TrimSpace(s)
	if s == "" || utf8.RuneCountInString(s) > maxRunes {
		return ""
	}
	return s
}

func (p *Proxy) swarmTranslateETagSuffix(coordID, fallbackLang string) string {
	if p == nil {
		return "-st0"
	}
	prefs := p.AIAssistPrefs()
	if !prefs.SwarmTranslateEnabled || !p.IsTranslationAvailable() {
		return "-st0"
	}
	targetLang, _, ok := resolveLiveTranslateTargetLang(prefs, fallbackLang)
	if !ok {
		return "-st0"
	}
	return fmt.Sprintf("-st1-%s-%s", targetLang, p.liveTextTranslateSignature(coordID))
}

func (p *Proxy) scheduleSwarmTranslationBatch(coordID, cascadeID, module string, items []string, targetLang, targetLangName string) []chan struct{} {
	if p == nil || len(items) == 0 {
		return nil
	}
	now := time.Now()
	lt := &p.liveTextTranslator
	lt.mu.Lock()
	lt.ensureLoadedLocked()

	var toTranslate []string
	var toKeys []string
	var waitChs []chan struct{}
	batchDone := make(chan struct{})

	for _, orig := range items {
		key := makeLiveTextCacheKey(liveTextKindSwarm, targetLang, orig)
		if _, cached := lt.cache[key]; cached {
			continue
		}
		if retryAt, backedOff := lt.failBackoff[key]; backedOff && now.Before(retryAt) {
			continue
		}
		if ch, busy := lt.inFlight[key]; busy {
			waitChs = append(waitChs, ch)
			continue
		}
		lt.inFlight[key] = batchDone
		toTranslate = append(toTranslate, orig)
		toKeys = append(toKeys, key)
	}
	lt.mu.Unlock()

	if len(toTranslate) == 0 {
		return waitChs
	}
	waitChs = append(waitChs, batchDone)

	snap := p.translationSnapshot()
	safeGo("swarm.translateBatch", func() {
		defer func() {
			lt.mu.Lock()
			for _, k := range toKeys {
				if lt.inFlight[k] == batchDone {
					delete(lt.inFlight, k)
				}
			}
			lt.mu.Unlock()
			close(batchDone)
		}()

		startedAt := time.Now()
		accepted := make(map[int]string, len(toTranslate))
		extractBatch := func(resp string, indices []int) {
			if parsed, parseErr := parseBatchTitleJSON(resp); parseErr == nil {
				for pos, idx := range indices {
					val, ok := parsed[strconv.Itoa(pos+1)]
					if !ok {
						continue
					}
					if cleaned := cleanSwarmTranslatedOutput(val, swarmTextMaxOutputRunes, toTranslate[idx]); isTranslationAcceptable(toTranslate[idx], cleaned, targetLang) {
						accepted[idx] = cleaned
					}
				}
				return
			}
			if fallbackMap := parseStepDetailBatchResponse(resp, len(indices)); len(fallbackMap) > 0 {
				for pos, val := range fallbackMap {
					if pos >= 0 && pos < len(indices) {
						idx := indices[pos]
						if cleaned := cleanSwarmTranslatedOutput(val, swarmTextMaxOutputRunes, toTranslate[idx]); isTranslationAcceptable(toTranslate[idx], cleaned, targetLang) {
							accepted[idx] = cleaned
						}
					}
				}
			}
		}

		var usedModel AIAssistModelInfo
		var totalUsage AIAssistTokenUsage
		llmCalls := 0
		var lastCallErr error
		usedFallback := false
		rateLimited := false
		useDirectMT := !snap.IsMachine() && p.prefersDirectMTTranslation(targetLang)

		if useDirectMT {
			for i, item := range toTranslate {
				if !snap.current(p) {
					return
				}
				ctx, cancel := context.WithTimeout(context.Background(), liveTextSingleTimeout)
				rawResp, mdlSpec, err := p.CallTranslationModelResponse(ctx, redactSensitiveForAI(item), nil)
				cancel()
				llmCalls++
				totalUsage.Add(mdlSpec.Usage)
				if mdlSpec.ID != "" {
					usedModel = mdlSpec
				}
				if err != nil {
					lastCallErr = err
					if errors.Is(err, ErrAIAssistRateLimited) {
						rateLimited = true
						break
					}
					continue
				}
				if cleaned := cleanLiveTranslatedOutput(rawResp, swarmTextMaxOutputRunes); isTranslationAcceptable(item, cleaned, targetLang) {
					accepted[i] = cleaned
				}
			}
		} else {
			for start := 0; start < len(toTranslate); start += swarmTranslateChunkSize {
				if !snap.current(p) {
					return
				}
				end := start + swarmTranslateChunkSize
				if end > len(toTranslate) {
					end = len(toTranslate)
				}
				chunkItems := toTranslate[start:end]
				chunkIdx := make([]int, len(chunkItems))
				for j := range chunkItems {
					chunkIdx[j] = start + j
				}
				ctx, cancel := context.WithTimeout(context.Background(), swarmTranslateBatchTimeout)
				if snap.IsMachine() {
					rows, err := p.translateMachine(ctx, snap, targetLang, chunkItems)
					cancel()
					for idx, row := range rows {
						row = finalizeMachineOutput(row, swarmTextMaxOutputRunes, !strings.Contains(chunkItems[idx], "\n"))
						if isTranslationAcceptable(chunkItems[idx], row, targetLang) {
							accepted[start+idx] = row
						}
					}
					if err != nil {
						lastCallErr = err
						break
					}
					continue
				}
				prompt := buildSwarmBatchTranslatePrompt(chunkItems, targetLang, targetLangName)
				rawResp, mdlSpec, err := p.CallTranslationModelResponse(ctx, prompt, nil)
				cancel()
				llmCalls++
				totalUsage.Add(mdlSpec.Usage)
				if mdlSpec.ID != "" {
					usedModel = mdlSpec
				}
				if err != nil {
					lastCallErr = err
					if errors.Is(err, ErrAIAssistRateLimited) {
						rateLimited = true
						break
					}
					continue
				}
				extractBatch(rawResp, chunkIdx)
			}
		}

		var missingIdx []int
		for i := range toTranslate {
			if _, ok := accepted[i]; !ok {
				missingIdx = append(missingIdx, i)
			}
		}
		if !snap.IsMachine() && !useDirectMT && snap.current(p) && !rateLimited && len(missingIdx) > 0 && len(missingIdx) <= swarmTranslateChunkSize {
			fbCtx, fbCancel := context.WithTimeout(context.Background(), swarmTranslateBatchTimeout)
			if fbModel := p.ResolveTranslationFallbackModel(fbCtx, usedModel.Enum); fbModel != nil {
				subItems := make([]string, len(missingIdx))
				for j, idx := range missingIdx {
					subItems[j] = toTranslate[idx]
				}
				fbResp, fbUsed, fbErr := p.CallTranslationModelResponse(fbCtx, buildSwarmBatchTranslatePrompt(subItems, targetLang, targetLangName), fbModel)
				llmCalls++
				totalUsage.Add(fbUsed.Usage)
				if fbErr == nil {
					before := len(accepted)
					extractBatch(fbResp, missingIdx)
					if len(accepted) > before {
						usedFallback = true
						if fbUsed.ID != "" {
							usedModel = fbUsed
						}
						lastCallErr = nil
					}
				}
			}
			fbCancel()
		}

		updated := false
		translatedCount := 0
		var samples []TranslationLogSample
		lt.mu.Lock()
		if !snap.current(p) {
			lt.mu.Unlock()
			return
		}
		backoffDur := liveTextFailBackoff
		if rateLimited {
			backoffDur = time.Minute
		}
		backoffUntil := time.Now().Add(backoffDur)
		for i, k := range toKeys {
			if cleaned, ok := accepted[i]; ok && cleaned != "" {
				lt.putLocked(k, cleaned)
				updated = true
				translatedCount++
				if len(samples) < translationLogMaxSamples {
					samples = append(samples, TranslationLogSample{Source: toTranslate[i], Translated: cleaned})
				}
			} else {
				lt.setFailBackoffLocked(k, backoffUntil)
				if len(samples) < translationLogMaxSamples {
					samples = append(samples, TranslationLogSample{Source: toTranslate[i]})
				}
			}
		}
		if updated {
			if coordID != "" {
				lt.bumpCascadeVersionLocked(coordID)
			}
			if cascadeID != "" && cascadeID != coordID {
				lt.bumpCascadeVersionLocked(cascadeID)
			}
		}
		lt.mu.Unlock()

		engMode, prov, mdl := snap.logMeta(usedModel)
		st := "ok"
		errStr := ""
		if translatedCount == 0 {
			st = "error"
			if lastCallErr != nil {
				errStr = lastCallErr.Error()
			} else {
				errStr = "model returned 0 accepted swarm translations"
			}
			slog.Debug("[SwarmTranslate] batch failed", "coord_id", shortCascadeID(coordID), "count", len(toTranslate), "err", errStr)
		} else if usedFallback {
			st = "fallback_ok"
		}
		logCascade := cascadeID
		if logCascade == "" {
			logCascade = coordID
		}
		p.recordTranslationLog(TranslationLogEntry{
			Client:           "gateway",
			Module:           module,
			Category:         "swarm",
			Kind:             liveTextKindSwarm,
			CascadeID:        logCascade,
			TargetLang:       targetLang,
			EngineMode:       engMode,
			Provider:         prov,
			Model:            mdl,
			Status:           st,
			Requested:        len(toTranslate),
			Translated:       translatedCount,
			DurationMs:       time.Since(startedAt).Milliseconds(),
			LLMCalls:         llmCalls,
			PromptTokens:     totalUsage.PromptTokens,
			CompletionTokens: totalUsage.CompletionTokens,
			ReasoningTokens:  totalUsage.ReasoningTokens,
			CachedTokens:     totalUsage.CachedTokens,
			Error:            errStr,
			Samples:          samples,
		})

		if updated {
			if coordID != "" {
				p.notifyStreamTouch(coordID)
			}
			if cascadeID != "" && cascadeID != coordID {
				p.notifyStreamTouch(cascadeID)
			}
		}
	})

	return waitChs
}

type swarmTextSlot struct {
	get         func() string
	set         func(string)
	fastTool    bool
	workingWait bool
}

// ApplySwarmSnapshotTranslation translates human-readable structured fields in snap (Title, Brief,
// Goal, RunningSummary, Phase, Workstreams, Threads, Attention, Milestones, Risks, Plan.Goal/Tasks/Threads,
// View.Now values, and Member.LastActivity) when SwarmTranslateEnabled is on.
// Never mutates member names, IDs, map keys, or board Messages[].Text so client state synthesis
// (@mentions, [done], [stall], [channel], filters) remains 100% intact.
func (p *Proxy) ApplySwarmSnapshotTranslation(ctx context.Context, snap *SwarmSnapshot, fallbackLang string, waitCap time.Duration) bool {
	if p == nil || snap == nil {
		return false
	}
	prefs := p.AIAssistPrefs()
	if !prefs.SwarmTranslateEnabled || !p.IsTranslationAvailable() {
		return false
	}
	targetLang, targetLangName, ok := resolveLiveTranslateTargetLang(prefs, fallbackLang)
	if !ok {
		return false
	}

	var slots []swarmTextSlot
	addPtr := func(ptr *string, fastTool, workingWait bool) {
		if ptr == nil || strings.TrimSpace(*ptr) == "" {
			return
		}
		slots = append(slots, swarmTextSlot{
			get:         func() string { return *ptr },
			set:         func(v string) { *ptr = v },
			fastTool:    fastTool,
			workingWait: workingWait,
		})
	}
	addMapVal := func(m map[string]string, key string, fastTool bool) {
		if m == nil || strings.TrimSpace(m[key]) == "" {
			return
		}
		slots = append(slots, swarmTextSlot{
			get:      func() string { return m[key] },
			set:      func(v string) { m[key] = v },
			fastTool: fastTool,
		})
	}

	addPtr(&snap.Title, false, false)
	addPtr(&snap.Brief.Title, false, false)
	addPtr(&snap.Brief.Headline, false, false)
	addPtr(&snap.Brief.Phase, false, false)

	if snap.View != nil {
		v := snap.View
		addPtr(&v.Headline, false, false)
		if v.Goal != nil {
			addPtr(&v.Goal.Title, false, false)
			addPtr(&v.Goal.Line, false, false)
		}
		addPtr(&v.RunningSummary, false, false)
		if v.Phase != nil {
			addPtr(&v.Phase.Label, false, false)
		}
		for i := range v.Workstreams {
			addPtr(&v.Workstreams[i].Title, false, false)
			addPtr(&v.Workstreams[i].Note, true, false)
		}
		for i := range v.Threads {
			addPtr(&v.Threads[i].Title, false, false)
			addPtr(&v.Threads[i].Goal, false, false)
			addPtr(&v.Threads[i].Now, true, false)
		}
		for i := range v.Attention {
			addPtr(&v.Attention[i].Title, false, false)
			addPtr(&v.Attention[i].Why, false, false)
		}
		if len(v.Now) > 0 {
			keys := make([]string, 0, len(v.Now))
			for k := range v.Now {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				addMapVal(v.Now, k, true)
			}
		}
		for i := range v.Milestones {
			addPtr(&v.Milestones[i].Text, false, false)
		}
		for i := range v.Risks {
			addPtr(&v.Risks[i].Text, false, false)
		}
	}

	if snap.Plan != nil {
		pl := snap.Plan
		if pl.Goal != nil {
			addPtr(&pl.Goal.Title, false, false)
			addPtr(&pl.Goal.Line, false, false)
		}
		if len(pl.Tasks) > 0 {
			keys := make([]string, 0, len(pl.Tasks))
			for k := range pl.Tasks {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				addMapVal(pl.Tasks, k, false)
			}
		}
		for i := range pl.Threads {
			addPtr(&pl.Threads[i].Title, false, false)
			addPtr(&pl.Threads[i].Goal, false, false)
		}
	}

	for i := range snap.Members {
		isWorking := strings.EqualFold(strings.TrimSpace(snap.Members[i].Status), "working")
		addPtr(&snap.Members[i].LastActivity, true, isWorking)
	}

	changed := false
	var uncachedSlots []int
	var missing []string
	seen := make(map[string]bool)

	for idx, slot := range slots {
		orig := strings.TrimSpace(slot.get())
		if orig == "" {
			continue
		}
		if slot.fastTool {
			if fast, ok := translateSwarmToolActivityFast(orig, targetLang, slot.workingWait); ok {
				if fast != orig {
					slot.set(fast)
					changed = true
				}
				continue
			}
		}
		if !swarmTextNeedsTranslation(orig, targetLang) {
			continue
		}
		if tr, hit := p.lookupLiveTextTranslation(liveTextKindSwarm, targetLang, orig); hit && tr != "" {
			if tr != orig {
				slot.set(tr)
				changed = true
			}
			continue
		}
		uncachedSlots = append(uncachedSlots, idx)
		norm := normalizeLiveTextKey(orig)
		if !seen[norm] && len(missing) < swarmTranslateMaxBatchItems {
			seen[norm] = true
			missing = append(missing, orig)
		}
	}

	if len(missing) > 0 {
		waitChs := p.scheduleSwarmTranslationBatch(snap.CoordinatorID, snap.CascadeID, "gateway.swarm_snapshot", missing, targetLang, targetLangName)
		if waitCap > 0 && len(waitChs) > 0 {
			waitCtx, cancel := context.WithTimeout(ctx, waitCap)
		waitLoop:
			for _, ch := range waitChs {
				select {
				case <-ch:
				case <-waitCtx.Done():
					break waitLoop
				}
			}
			cancel()

			for _, idx := range uncachedSlots {
				orig := strings.TrimSpace(slots[idx].get())
				if tr, hit := p.lookupLiveTextTranslation(liveTextKindSwarm, targetLang, orig); hit && tr != "" && tr != orig {
					slots[idx].set(tr)
					changed = true
				}
			}
		}
	}

	return changed
}

// ApplySwarmBriefTranslation overlays cached Swarm brief translations onto brief (never mutating
// swarmBriefCache) and optionally schedules non-blocking background translation for uncached items.
func (p *Proxy) ApplySwarmBriefTranslation(cascadeID string, brief *SwarmBrief, fallbackLang string, allowSchedule bool) *SwarmBrief {
	if brief == nil || !brief.Active {
		return brief
	}
	if brief.Title == "蜂群协作" {
		uiLang := i18n.GetLang()
		if trimmed := strings.TrimSpace(fallbackLang); trimmed != "" {
			uiLang = i18n.ResolveLang(trimmed)
		}
		if locTitle := LocalizeAPITextForLang(uiLang, brief.Title); locTitle != brief.Title {
			cpTitle := *brief
			cpTitle.Title = locTitle
			brief = &cpTitle
		}
	}
	if p == nil {
		return brief
	}
	prefs := p.AIAssistPrefs()
	if !prefs.SwarmTranslateEnabled || !p.IsTranslationAvailable() {
		return brief
	}
	targetLang, targetLangName, ok := resolveLiveTranslateTargetLang(prefs, fallbackLang)
	if !ok {
		return brief
	}

	cp := *brief
	var missing []string
	seen := make(map[string]bool)
	applyField := func(ptr *string) {
		orig := strings.TrimSpace(*ptr)
		if orig == "" || !swarmTextNeedsTranslation(orig, targetLang) {
			return
		}
		if tr, hit := p.lookupLiveTextTranslation(liveTextKindSwarm, targetLang, orig); hit && tr != "" {
			*ptr = tr
			return
		}
		if allowSchedule {
			norm := normalizeLiveTextKey(orig)
			if !seen[norm] && len(missing) < swarmTranslateMaxBatchItems {
				seen[norm] = true
				missing = append(missing, orig)
			}
		}
	}

	applyField(&cp.Title)
	applyField(&cp.Headline)
	applyField(&cp.Phase)

	if len(missing) > 0 {
		coordID := cp.CoordinatorID
		if coordID == "" {
			coordID = cascadeID
		}
		p.scheduleSwarmTranslationBatch(coordID, cascadeID, "gateway.swarm_brief", missing, targetLang, targetLangName)
	}

	return &cp
}
