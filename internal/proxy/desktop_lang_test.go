package proxy

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"unicode"

	"antigravity-mobile/internal/i18n"
)

func containsHan(b []byte) bool {
	for _, r := range string(b) {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func TestResolveDesktopLangPrecedence(t *testing.T) {
	prev := i18n.GetLang()
	i18n.SetLang(i18n.LangZh)
	defer i18n.SetLang(prev)

	// 1. Accept-Language weighted negotiation
	reqJa := httptest.NewRequest(http.MethodGet, "/", nil)
	reqJa.Header.Set("Accept-Language", "en-US;q=0.7, ja-JP;q=0.9, zh-CN;q=0.5")
	if got := ResolveDesktopLang(reqJa); got != i18n.LangJa {
		t.Fatalf("Accept-Language ja highest weight: got %q, want ja", got)
	}

	reqZhTW := httptest.NewRequest(http.MethodGet, "/", nil)
	reqZhTW.Header.Set("Accept-Language", "zh-TW,zh-Hant;q=0.9,en-US;q=0.7")
	if got := ResolveDesktopLang(reqZhTW); got != i18n.LangZhHant {
		t.Fatalf("Accept-Language zh-TW highest weight: got %q, want zh-Hant", got)
	}

	reqZhHK := httptest.NewRequest(http.MethodGet, "/?lang=zh-HK", nil)
	if got := ResolveDesktopLang(reqZhHK); got != i18n.LangZhHant {
		t.Fatalf("?lang=zh-HK: got %q, want zh-Hant", got)
	}

	reqTr := httptest.NewRequest(http.MethodGet, "/", nil)
	reqTr.Header.Set("Accept-Language", "en-US;q=0.7, tr-TR;q=0.95, zh-CN;q=0.5")
	if got := ResolveDesktopLang(reqTr); got != i18n.LangTr {
		t.Fatalf("Accept-Language tr-TR highest weight: got %q, want tr", got)
	}

	reqTrQuery := httptest.NewRequest(http.MethodGet, "/?lang=tr-TR", nil)
	if got := ResolveDesktopLang(reqTrQuery); got != i18n.LangTr {
		t.Fatalf("?lang=tr-TR: got %q, want tr", got)
	}
	if got := ResolveDesktopLangPref(reqTrQuery); got != i18n.LangTr {
		t.Fatalf("ResolveDesktopLangPref(?lang=tr-TR): got %q, want tr", got)
	}

	reqTrCookie := httptest.NewRequest(http.MethodGet, "/", nil)
	reqTrCookie.Header.Set("Accept-Language", "en-US,en;q=0.9")
	reqTrCookie.AddCookie(&http.Cookie{Name: DesktopLangCookieName, Value: "tr"})
	if got := ResolveDesktopLang(reqTrCookie); got != i18n.LangTr {
		t.Fatalf("cookie tr should override Accept-Language en, got %q", got)
	}

	reqFr := httptest.NewRequest(http.MethodGet, "/", nil)
	reqFr.Header.Set("Accept-Language", "fr-FR,fr;q=0.9")
	if got := ResolveDesktopLang(reqFr); got != i18n.LangFr {
		t.Fatalf("Accept-Language fr-FR should map to fr, got %q", got)
	}

	reqId := httptest.NewRequest(http.MethodGet, "/", nil)
	reqId.Header.Set("Accept-Language", "in-ID,id;q=0.9,en-US;q=0.5")
	if got := ResolveDesktopLang(reqId); got != i18n.LangId {
		t.Fatalf("Accept-Language in-ID should map to id, got %q", got)
	}

	reqTh := httptest.NewRequest(http.MethodGet, "/", nil)
	reqTh.Header.Set("Accept-Language", "en-US;q=0.7, th-TH;q=0.95")
	if got := ResolveDesktopLang(reqTh); got != i18n.LangTh {
		t.Fatalf("Accept-Language th-TH highest weight should map to th, got %q", got)
	}

	reqIt := httptest.NewRequest(http.MethodGet, "/", nil)
	reqIt.Header.Set("Accept-Language", "it-IT,it;q=0.9")
	if got := ResolveDesktopLang(reqIt); got != i18n.LangIt {
		t.Fatalf("Accept-Language it-IT should map to it, got %q", got)
	}

	reqPl := httptest.NewRequest(http.MethodGet, "/", nil)
	reqPl.Header.Set("Accept-Language", "pl-PL,pl;q=0.9")
	if got := ResolveDesktopLang(reqPl); got != i18n.LangPl {
		t.Fatalf("Accept-Language pl-PL should map to pl, got %q", got)
	}

	reqAr := httptest.NewRequest(http.MethodGet, "/", nil)
	reqAr.Header.Set("Accept-Language", "ar-SA,ar;q=0.9")
	if got := ResolveDesktopLang(reqAr); got != i18n.LangAr {
		t.Fatalf("Accept-Language ar-SA should map to ar, got %q", got)
	}

	reqUk := httptest.NewRequest(http.MethodGet, "/", nil)
	reqUk.Header.Set("Accept-Language", "uk-UA,uk;q=0.9,en-US;q=0.5")
	if got := ResolveDesktopLang(reqUk); got != i18n.LangUk {
		t.Fatalf("Accept-Language uk-UA should map to uk, got %q", got)
	}

	reqHe := httptest.NewRequest(http.MethodGet, "/", nil)
	reqHe.Header.Set("Accept-Language", "he-IL,he;q=0.9,en-US;q=0.5")
	if got := ResolveDesktopLang(reqHe); got != i18n.LangHe {
		t.Fatalf("Accept-Language he-IL should map to he, got %q", got)
	}

	reqIw := httptest.NewRequest(http.MethodGet, "/", nil)
	reqIw.Header.Set("Accept-Language", "iw-IL,iw;q=0.9,en-US;q=0.5")
	if got := ResolveDesktopLang(reqIw); got != i18n.LangHe {
		t.Fatalf("Accept-Language iw-IL should map to he, got %q", got)
	}

	reqMs := httptest.NewRequest(http.MethodGet, "/", nil)
	reqMs.Header.Set("Accept-Language", "ms-MY,ms;q=0.9,en-US;q=0.5")
	if got := ResolveDesktopLang(reqMs); got != i18n.LangMs {
		t.Fatalf("Accept-Language ms-MY should map to ms, got %q", got)
	}

	reqNl := httptest.NewRequest(http.MethodGet, "/", nil)
	reqNl.Header.Set("Accept-Language", "nl-NL,nl;q=0.9")
	if got := ResolveDesktopLang(reqNl); got != i18n.LangEn {
		t.Fatalf("unsupported Accept-Language nl-NL should map to en, got %q", got)
	}

	// 2. Cookie overrides Accept-Language
	reqCookie := httptest.NewRequest(http.MethodGet, "/", nil)
	reqCookie.Header.Set("Accept-Language", "ja-JP,ja;q=0.9")
	reqCookie.AddCookie(&http.Cookie{Name: DesktopLangCookieName, Value: "en"})
	if got := ResolveDesktopLang(reqCookie); got != i18n.LangEn {
		t.Fatalf("cookie en should override Accept-Language ja, got %q", got)
	}

	// 3. Explicit ?lang= overrides cookie
	reqQuery := httptest.NewRequest(http.MethodGet, "/?lang=zh", nil)
	reqQuery.AddCookie(&http.Cookie{Name: DesktopLangCookieName, Value: "en"})
	if got := ResolveDesktopLang(reqQuery); got != i18n.LangZh {
		t.Fatalf("?lang=zh should override cookie en, got %q", got)
	}

	// 3b. Explicit unsupported ?lang= or cookie maps to en (never falls through to zh)
	reqUnknownQuery := httptest.NewRequest(http.MethodGet, "/?lang=nl-NL", nil)
	if got := ResolveDesktopLang(reqUnknownQuery); got != i18n.LangEn {
		t.Fatalf("?lang=nl-NL should fall back to en, got %q", got)
	}
	for _, tc := range []struct {
		q    string
		want string
	}{
		{"vi-VN", i18n.LangVi},
		{"ko-KR", i18n.LangKo},
		{"pt-BR", i18n.LangPtBR},
		{"ru-RU", i18n.LangRu},
		{"es-ES", i18n.LangEs},
		{"es-MX", i18n.LangEs},
		{"de-DE", i18n.LangDe},
		{"fr-FR", i18n.LangFr},
		{"fr-CA", i18n.LangFr},
		{"id-ID", i18n.LangId},
		{"in-ID", i18n.LangId},
		{"in", i18n.LangId},
		{"th-TH", i18n.LangTh},
		{"it-IT", i18n.LangIt},
		{"it-CH", i18n.LangIt},
		{"pl-PL", i18n.LangPl},
		{"ar-SA", i18n.LangAr},
		{"ar-EG", i18n.LangAr},
		{"uk-UA", i18n.LangUk},
		{"he-IL", i18n.LangHe},
		{"iw-IL", i18n.LangHe},
		{"iw", i18n.LangHe},
		{"ms-MY", i18n.LangMs},
		{"ms-SG", i18n.LangMs},
	} {
		req := httptest.NewRequest(http.MethodGet, "/?lang="+tc.q, nil)
		if got := ResolveDesktopLang(req); got != tc.want {
			t.Fatalf("?lang=%s = %q, want %q", tc.q, got, tc.want)
		}
		if got := ResolveDesktopLangPref(req); got != tc.want {
			t.Fatalf("ResolveDesktopLangPref(?lang=%s) = %q, want %q", tc.q, got, tc.want)
		}
	}
	reqLegacyInCookie := httptest.NewRequest(http.MethodGet, "/", nil)
	reqLegacyInCookie.AddCookie(&http.Cookie{Name: DesktopLangCookieName, Value: "in-ID"})
	if got := ResolveDesktopLang(reqLegacyInCookie); got != i18n.LangId {
		t.Fatalf("cookie in-ID should normalize to id, got %q", got)
	}
	reqLegacyIwCookie := httptest.NewRequest(http.MethodGet, "/", nil)
	reqLegacyIwCookie.AddCookie(&http.Cookie{Name: DesktopLangCookieName, Value: "iw-IL"})
	if got := ResolveDesktopLang(reqLegacyIwCookie); got != i18n.LangHe {
		t.Fatalf("cookie iw-IL should normalize to he, got %q", got)
	}
	reqUnknownCookie := httptest.NewRequest(http.MethodGet, "/", nil)
	reqUnknownCookie.AddCookie(&http.Cookie{Name: DesktopLangCookieName, Value: "nl-NL"})
	if got := ResolveDesktopLang(reqUnknownCookie); got != i18n.LangEn {
		t.Fatalf("cookie nl-NL should fall back to en, got %q", got)
	}

	// 4. Empty Accept-Language falls back to gateway active lang
	reqEmpty := httptest.NewRequest(http.MethodGet, "/", nil)
	if got := ResolveDesktopLang(reqEmpty); got != i18n.LangZh {
		t.Fatalf("empty Accept-Language should fall back to gateway lang zh, got %q", got)
	}
}

func TestLocalizeMainJSForLang_Trilingual(t *testing.T) {
	sample := []byte(`const a = "New Conversation"; const b = { text: "Settings", label: "Automations" }; const c = "This Computer"; const d = "@import url('https://fonts.googleapis.com/css2');"; this._disposeEntry(a)},3E4);`)

	// English: patches applied, zero Chinese characters, native English preserved
	enOut := LocalizeMainJSForLang(sample, i18n.LangEn)
	if containsHan(enOut) {
		t.Fatalf("EN bundle must contain zero Han chars, got: %s", string(enOut))
	}
	if !bytes.Contains(enOut, []byte(`"New Conversation"`)) || !bytes.Contains(enOut, []byte(`text: "Settings"`)) {
		t.Fatalf("EN bundle should preserve native English strings, got: %s", string(enOut))
	}
	if bytes.Contains(enOut, []byte(`fonts.googleapis.com`)) || !bytes.Contains(enOut, []byte(`this._disposeEntry(a)},0)`)) {
		t.Fatalf("EN bundle must still apply runtime patches, got: %s", string(enOut))
	}

	// Japanese: Japanese strings applied, patches applied
	jaOut := LocalizeMainJSForLang(sample, i18n.LangJa)
	if !bytes.Contains(jaOut, []byte(`"新しい会話"`)) || !bytes.Contains(jaOut, []byte(`text: "設定"`)) || !bytes.Contains(jaOut, []byte(`"このPC"`)) {
		t.Fatalf("JA bundle missing expected Japanese translations: %s", string(jaOut))
	}
	if bytes.Contains(jaOut, []byte(`新建会话`)) || bytes.Contains(jaOut, []byte(`系统设置`)) {
		t.Fatalf("JA bundle leaked Chinese strings: %s", string(jaOut))
	}

	// Traditional Chinese: authentic Taiwan/HK strings applied, zero Simplified Chinese leakage
	zhHantOut := LocalizeMainJSForLang(sample, i18n.LangZhHant)
	if !bytes.Contains(zhHantOut, []byte(`"新增對話"`)) || !bytes.Contains(zhHantOut, []byte(`text: "系統設定"`)) || !bytes.Contains(zhHantOut, []byte(`"這部電腦"`)) {
		t.Fatalf("ZH-HANT bundle missing expected Traditional Chinese translations: %s", string(zhHantOut))
	}
	if bytes.Contains(zhHantOut, []byte(`新建会话`)) || bytes.Contains(zhHantOut, []byte(`系统设置`)) {
		t.Fatalf("ZH-HANT bundle leaked Simplified Chinese strings: %s", string(zhHantOut))
	}

	// Turkish: Turkish strings applied, patches applied, zero Chinese/Japanese leakage
	trOut := LocalizeMainJSForLang(sample, i18n.LangTr)
	if containsHan(trOut) {
		t.Fatalf("TR bundle must contain zero Han chars, got: %s", string(trOut))
	}
	if !bytes.Contains(trOut, []byte(`"Yeni Sohbet"`)) || !bytes.Contains(trOut, []byte(`text: "Ayarlar"`)) || !bytes.Contains(trOut, []byte(`"Bu Bilgisayar"`)) {
		t.Fatalf("TR bundle missing expected Turkish translations: %s", string(trOut))
	}
	if bytes.Contains(trOut, []byte(`fonts.googleapis.com`)) || !bytes.Contains(trOut, []byte(`this._disposeEntry(a)},0)`)) {
		t.Fatalf("TR bundle must still apply runtime patches, got: %s", string(trOut))
	}

	// Vietnamese, Korean, Brazilian Portuguese, Russian, Spanish, German, French, Indonesian (incl. legacy in-ID), Thai: localized strings + runtime patches, zero Han leakage
	for _, tc := range []struct {
		lang string
		conv string
		set  string
		comp string
	}{
		{i18n.LangVi, `"Cuộc trò chuyện mới"`, `text: "Cài đặt"`, `"Máy tính này"`},
		{i18n.LangKo, `"새 대화"`, `text: "설정"`, `"이 컴퓨터"`},
		{i18n.LangPtBR, `"Nova Conversa"`, `text: "Configurações"`, `"Este Computador"`},
		{i18n.LangRu, `"Новый чат"`, `text: "Настройки"`, `"Этот компьютер"`},
		{i18n.LangEs, `"Nuevo chat"`, `text: "Ajustes"`, `"Este equipo"`},
		{i18n.LangDe, `"Neuer Chat"`, `text: "Einstellungen"`, `"Dieser Computer"`},
		{i18n.LangFr, `"Nouvelle conversation"`, `text: "Paramètres"`, `"Cet ordinateur"`},
		{i18n.LangId, `"Percakapan baru"`, `text: "Pengaturan"`, `"Komputer ini"`},
		{"in-ID", `"Percakapan baru"`, `text: "Pengaturan"`, `"Komputer ini"`},
		{i18n.LangTh, `"การสนทนาใหม่"`, `text: "การตั้งค่า"`, `"คอมพิวเตอร์เครื่องนี้"`},
		{i18n.LangIt, `"Nuova conversazione"`, `text: "Impostazioni"`, `"Questo computer"`},
		{i18n.LangPl, `"Nowa rozmowa"`, `text: "Ustawienia"`, `"Ten komputer"`},
		{i18n.LangAr, `"محادثة جديدة"`, `text: "الإعدادات"`, `"هذا الحاسوب"`},
	} {
		out := LocalizeMainJSForLang(sample, tc.lang)
		if containsHan(out) {
			t.Fatalf("%s bundle must contain zero Han chars, got: %s", tc.lang, string(out))
		}
		if !bytes.Contains(out, []byte(tc.conv)) || !bytes.Contains(out, []byte(tc.set)) || !bytes.Contains(out, []byte(tc.comp)) {
			t.Fatalf("%s bundle missing expected translations: %s", tc.lang, string(out))
		}
		if bytes.Contains(out, []byte(`fonts.googleapis.com`)) || !bytes.Contains(out, []byte(`this._disposeEntry(a)},0)`)) {
			t.Fatalf("%s bundle must still apply runtime patches, got: %s", tc.lang, string(out))
		}
	}

	// Chinese: existing behavior preserved
	zhOut := LocalizeMainJSForLang(sample, i18n.LangZh)
	if !bytes.Contains(zhOut, []byte(`"新建会话"`)) || !bytes.Contains(zhOut, []byte(`text: "系统设置"`)) {
		t.Fatalf("ZH bundle missing expected Chinese translations: %s", string(zhOut))
	}
}

func TestLocalizeRPCResponseForLang(t *testing.T) {
	body := []byte(`{"groups":[{"displayName":"Gemini Models","description":"You have used some of your weekly limit, it will fully refresh in 2 days, 4 hours."}]}`)
	path := "/exa.language_server_pb.LanguageServerService/RetrieveUserQuotaSummary"

	enOut := LocalizeRPCResponseForLang(path, body, i18n.LangEn)
	if string(enOut) != string(body) {
		t.Fatalf("EN RPC response should remain verbatim English, got: %s", string(enOut))
	}

	// Empty or unsupported locale must also stay verbatim English (never fall back to Chinese)
	for _, fallbackLang := range []string{"", "sv-SE", "nl-NL"} {
		out := LocalizeRPCResponseForLang(path, body, fallbackLang)
		if string(out) != string(body) || containsHan(out) {
			t.Fatalf("RPC response for %q should remain verbatim English, got: %s", fallbackLang, string(out))
		}
	}

	viOut := LocalizeRPCResponseForLang(path, body, i18n.LangVi)
	if !strings.Contains(string(viOut), "Mô hình Gemini") || containsHan(viOut) {
		t.Fatalf("VI RPC response mismatch: %s", string(viOut))
	}
	koOut := LocalizeRPCResponseForLang(path, body, i18n.LangKo)
	if !strings.Contains(string(koOut), "Gemini 모델") || containsHan(koOut) {
		t.Fatalf("KO RPC response mismatch: %s", string(koOut))
	}
	ptOut := LocalizeRPCResponseForLang(path, body, i18n.LangPtBR)
	if !strings.Contains(string(ptOut), "Modelos Gemini") || containsHan(ptOut) {
		t.Fatalf("PT-BR RPC response mismatch: %s", string(ptOut))
	}
	ruOut := LocalizeRPCResponseForLang(path, body, i18n.LangRu)
	if !strings.Contains(string(ruOut), "Модели Gemini") || containsHan(ruOut) {
		t.Fatalf("RU RPC response mismatch: %s", string(ruOut))
	}
	esOut := LocalizeRPCResponseForLang(path, body, i18n.LangEs)
	if !strings.Contains(string(esOut), "Modelos Gemini") || containsHan(esOut) {
		t.Fatalf("ES RPC response mismatch: %s", string(esOut))
	}
	deOut := LocalizeRPCResponseForLang(path, body, i18n.LangDe)
	if !strings.Contains(string(deOut), "Gemini-Modelle") || containsHan(deOut) {
		t.Fatalf("DE RPC response mismatch: %s", string(deOut))
	}
	frOut := LocalizeRPCResponseForLang(path, body, i18n.LangFr)
	if !strings.Contains(string(frOut), "Modèles Gemini") || !strings.Contains(string(frOut), "2 jours 4 h.") || containsHan(frOut) {
		t.Fatalf("FR RPC response mismatch: %s", string(frOut))
	}
	for _, idTag := range []string{i18n.LangId, "in-ID"} {
		idOut := LocalizeRPCResponseForLang(path, body, idTag)
		if !strings.Contains(string(idOut), "Model Gemini") || !strings.Contains(string(idOut), "2 hari 4 jam.") || containsHan(idOut) {
			t.Fatalf("ID (%s) RPC response mismatch: %s", idTag, string(idOut))
		}
	}
	thOut := LocalizeRPCResponseForLang(path, body, i18n.LangTh)
	if !strings.Contains(string(thOut), "โมเดล Gemini") || !strings.Contains(string(thOut), "2 วัน 4 ชั่วโมง") || containsHan(thOut) {
		t.Fatalf("TH RPC response mismatch: %s", string(thOut))
	}
	itOut := LocalizeRPCResponseForLang(path, body, i18n.LangIt)
	if !strings.Contains(string(itOut), "Modelli Gemini") || !strings.Contains(string(itOut), "2 giorni 4 ore.") || containsHan(itOut) {
		t.Fatalf("IT RPC response mismatch: %s", string(itOut))
	}
	plOut := LocalizeRPCResponseForLang(path, body, i18n.LangPl)
	if !strings.Contains(string(plOut), "Modele Gemini") || !strings.Contains(string(plOut), "2 dni 4 godziny.") || containsHan(plOut) {
		t.Fatalf("PL RPC response mismatch: %s", string(plOut))
	}
	arOut := LocalizeRPCResponseForLang(path, body, i18n.LangAr)
	if !strings.Contains(string(arOut), "نماذج Gemini") || !strings.Contains(string(arOut), "يومين و4 ساعات.") || containsHan(arOut) {
		t.Fatalf("AR RPC response mismatch: %s", string(arOut))
	}

	jaOut := LocalizeRPCResponseForLang(path, body, i18n.LangJa)
	if !strings.Contains(string(jaOut), "Gemini モデル") || !strings.Contains(string(jaOut), "2日 4時間後に完全リセットされます。") {
		t.Fatalf("JA RPC response mismatch: %s", string(jaOut))
	}

	zhHantOut := LocalizeRPCResponseForLang(path, body, i18n.LangZhHant)
	if !strings.Contains(string(zhHantOut), "Gemini 模型群") || !strings.Contains(string(zhHantOut), "部分每週額度") || !strings.Contains(string(zhHantOut), "2 天 4 小時 後完全重設。") {
		t.Fatalf("ZH-HANT RPC response mismatch: %s", string(zhHantOut))
	}
	if strings.Contains(string(zhHantOut), "每周额度") || strings.Contains(string(zhHantOut), "完全刷新") {
		t.Fatalf("ZH-HANT RPC response leaked Simplified Chinese: %s", string(zhHantOut))
	}

	trOut := LocalizeRPCResponseForLang(path, body, i18n.LangTr)
	if !strings.Contains(string(trOut), "Gemini Modelleri") || !strings.Contains(string(trOut), "2 gün 4 saat içinde tamamen yenilenecek.") {
		t.Fatalf("TR RPC response mismatch: %s", string(trOut))
	}
	if containsHan(trOut) {
		t.Fatalf("TR RPC response leaked Han chars: %s", string(trOut))
	}

	zhOut := LocalizeRPCResponseForLang(path, body, i18n.LangZh)
	if !strings.Contains(string(zhOut), "Gemini 模型群") {
		t.Fatalf("ZH RPC response mismatch: %s", string(zhOut))
	}
}

func TestDesktopStaticTurkishHelpers(t *testing.T) {
	splash := string(desktopConnectingSplashHTML(i18n.LangTr))
	if !strings.Contains(splash, `<html lang="tr">`) || !strings.Contains(splash, "Multigravity Başlatılıyor...") {
		t.Fatalf("TR splash mismatch: %s", splash)
	}
	inter := desktopTextInterceptorJS(i18n.LangTr)
	if !strings.Contains(inter, `"Yeni Sohbet"`) || !strings.Contains(inter, `"Düşünüyor..."`) {
		t.Fatalf("TR text interceptor mismatch: %s", inter)
	}
	switcher := desktopLangSwitcherJS(i18n.LangTr, i18n.LangTr)
	for _, want := range []string{`["tr", "Türkçe"]`, `["ru", "Русский"]`, `["es", "Español"]`, `["de", "Deutsch"]`, `["fr", "Français"]`, `["id", "Bahasa Indonesia"]`, `["th", "ภาษาไทย"]`, `["it", "Italiano"]`, `["pl", "Polski"]`, `["ar", "العربية"]`, `["uk", "Українська"]`, `["he", "עברית"]`, `["ms", "Bahasa Melayu"]`, `"Otomatik"`, `"Dil"`, `Ayarlar`, `Настройки`, `Configuración`, `Einstellungen`, `Paramètres`, `Pengaturan`, `การตั้งค่า`, `Impostazioni`, `Ustawienia`, `الإعدادات`, `Налаштування`, `הגדרות`, `Tetapan`} {
		if !strings.Contains(switcher, want) {
			t.Fatalf("TR desktop switcher missing %q: %s", want, switcher)
		}
	}

	for _, tc := range []struct {
		lang          string
		splashLangTag string
		splashText    string
		interPhrase   string
		swAuto        string
		swAria        string
	}{
		{i18n.LangRu, `<html lang="ru">`, "Запуск Multigravity...", `"Модели Gemini"`, `"Авто"`, `"Язык"`},
		{i18n.LangEs, `<html lang="es">`, "Iniciando Multigravity...", `"Modelos Gemini"`, `"Automático"`, `"Idioma"`},
		{i18n.LangDe, `<html lang="de">`, "Multigravity wird gestartet...", `"Gemini-Modelle"`, `"Automatisch"`, `"Sprache"`},
		{i18n.LangFr, `<html lang="fr">`, "Démarrage de Multigravity...", `"Modèles Gemini"`, `"Auto"`, `"Langue"`},
		{i18n.LangId, `<html lang="id">`, "Memulai Multigravity...", `"Model Gemini"`, `"Otomatis"`, `"Bahasa"`},
		{i18n.LangTh, `<html lang="th">`, "กำลังเริ่ม Multigravity...", `"โมเดล Gemini"`, `"อัตโนมัติ"`, `"ภาษา"`},
		{i18n.LangIt, `<html lang="it">`, "Avvio di Multigravity...", `"Modelli Gemini"`, `"Auto"`, `"Lingua"`},
		{i18n.LangPl, `<html lang="pl">`, "Uruchamianie Multigravity...", `"Modele Gemini"`, `"Auto"`, `"Język"`},
		{i18n.LangAr, `<html lang="ar" dir="rtl">`, "جارٍ تشغيل Multigravity...", `"نماذج Gemini"`, `"تلقائي"`, `"اللغة"`},
		{i18n.LangUk, `<html lang="uk">`, "Запуск Multigravity...", `"Моделі Gemini"`, `"Авто"`, `"Мова"`},
		{i18n.LangHe, `<html lang="he" dir="rtl">`, "מפעיל את Multigravity...", `"מודלי Gemini"`, `"אוטומטי"`, `"שפה"`},
		{"iw-IL", `<html lang="he" dir="rtl">`, "מפעיל את Multigravity...", `"מודלי Gemini"`, `"אוטומטי"`, `"שפה"`},
		{i18n.LangMs, `<html lang="ms">`, "Memulakan Multigravity...", `"Model Gemini"`, `"Auto"`, `"Bahasa"`},
	} {
		sp := string(desktopConnectingSplashHTML(tc.lang))
		if !strings.Contains(sp, tc.splashLangTag) || !strings.Contains(sp, tc.splashText) {
			t.Fatalf("%s splash mismatch: %s", tc.lang, sp)
		}
		isRTL := i18n.IsRTL(tc.lang)
		if !isRTL && strings.Contains(sp, `dir="rtl"`) {
			t.Fatalf("%s LTR splash must not contain dir=\"rtl\"", tc.lang)
		}
		if isRTL && !strings.Contains(sp, `dir="rtl"`) {
			t.Fatalf("%s RTL splash must contain dir=\"rtl\"", tc.lang)
		}
		in := desktopTextInterceptorJS(tc.lang)
		if !strings.Contains(in, tc.interPhrase) {
			t.Fatalf("%s text interceptor missing %s", tc.lang, tc.interPhrase)
		}
		sw := desktopLangSwitcherJS(tc.lang, tc.lang)
		if !strings.Contains(sw, tc.swAuto) || !strings.Contains(sw, tc.swAria) {
			t.Fatalf("%s switcher missing %s or %s", tc.lang, tc.swAuto, tc.swAria)
		}
	}
}

func TestDesktopTextInterceptorSafetyAndThemePresetFix(t *testing.T) {
	// T2-001: No createTextNode hijack, full ancestor closest() guard, no bare programming keywords in DOM interceptor dict
	for _, lang := range []string{i18n.LangZh, i18n.LangZhHant, i18n.LangJa, i18n.LangTr, i18n.LangVi, i18n.LangKo, i18n.LangPtBR, i18n.LangRu, i18n.LangEs, i18n.LangDe, i18n.LangFr, i18n.LangId, i18n.LangTh, i18n.LangIt, i18n.LangPl, i18n.LangAr, i18n.LangUk, i18n.LangHe, i18n.LangMs} {
		js := desktopTextInterceptorJS(lang)
		if strings.Contains(js, "Document.prototype.createTextNode") {
			t.Fatalf("desktopTextInterceptorJS(%q) must NOT hijack Document.prototype.createTextNode (T2-001)", lang)
		}
		if !strings.Contains(js, "el.closest(") || !strings.Contains(js, "[contenteditable='true']") || !strings.Contains(js, ".monaco-editor") {
			t.Fatalf("desktopTextInterceptorJS(%q) missing full ancestor closest() safety guard (T2-001)", lang)
		}
		for _, forbiddenKey := range []string{`"None":`, `"Delete":`, `"Status":`, `"Read":`, `"Pin":`, `"Running":`, `"Created":`, `"Updated":`, `"Repo":`, `"Environment":`, `"Folders":`, `"Skills":`, `"Rules":`} {
			if strings.Contains(js, forbiddenKey) {
				t.Fatalf("desktopTextInterceptorJS(%q) must NOT include bare programming keyword %s in global DOM interceptor dict (T2-001)", lang, forbiddenKey)
			}
		}
	}
	if enJS := desktopTextInterceptorJS(i18n.LangEn); enJS != "" {
		t.Fatalf("desktopTextInterceptorJS(en) must be empty, got %d bytes", len(enJS))
	}

	// T2-003: desktopThemePresetFixJS only maps known legacy zh names and NEVER resets unknown/plugin presets to null
	if strings.Contains(desktopThemePresetFixJS, "return null") {
		t.Fatal("desktopThemePresetFixJS must NOT overwrite unknown/plugin theme presets to null (T2-003)")
	}
	if !strings.Contains(desktopThemePresetFixJS, `"深邃炭黑": "Default Dark"`) || !strings.Contains(desktopThemePresetFixJS, `return v;`) {
		t.Fatal("desktopThemePresetFixJS must reverse-map legacy zh names and pass unknown presets through")
	}

	// T2-011: desktopLangSwitcherJS syncs language selection to /gateway/ui-preferences
	sw := desktopLangSwitcherJS(i18n.LangZh, "zh")
	if !strings.Contains(sw, "/gateway/ui-preferences") || !strings.Contains(sw, "appLanguage") {
		t.Fatal("desktopLangSwitcherJS must sync selected language to /gateway/ui-preferences (T2-011)")
	}
}

func TestHandleDesktopBundleAndIndexContracts(t *testing.T) {
	p := &Proxy{}

	// 1. T4-003 / OPT-02: HandleDesktopBundle serves gzipped JS with immutable cache headers & 304 support
	reqGz := httptest.NewRequest(http.MethodGet, "/gateway/desktop-bundle.js", nil)
	reqGz.Header.Set("Accept-Encoding", "gzip")
	recGz := httptest.NewRecorder()
	p.HandleDesktopBundle(recGz, reqGz)
	if recGz.Code != http.StatusOK {
		t.Fatalf("HandleDesktopBundle status = %d", recGz.Code)
	}
	if ct := recGz.Header().Get("Content-Type"); !strings.Contains(ct, "application/javascript") {
		t.Fatalf("unexpected Content-Type: %q", ct)
	}
	if cc := recGz.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") || !strings.Contains(cc, "max-age=31536000") {
		t.Fatalf("unexpected Cache-Control: %q", cc)
	}
	if recGz.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected Content-Encoding: gzip, got %q", recGz.Header().Get("Content-Encoding"))
	}
	etag := recGz.Header().Get("ETag")
	if etag == "" {
		t.Fatal("expected non-empty ETag")
	}
	gr, err := gzip.NewReader(bytes.NewReader(recGz.Body.Bytes()))
	if err != nil {
		t.Fatalf("invalid gzip body: %v", err)
	}
	unzipped, err := io.ReadAll(gr)
	_ = gr.Close()
	if err != nil {
		t.Fatalf("read gzip body: %v", err)
	}
	bundleStr := string(unzipped)
	for _, marker := range []string{"__MGY_DESKTOP_AI_ASSIST_INIT__", "__MGY_DESKTOP_POWER_TOOLS_LOADED__", "__MGY_DESKTOP_DRAFTS_SYNC_LOADED__"} {
		if !strings.Contains(bundleStr, marker) {
			t.Fatalf("HandleDesktopBundle missing combined script marker %q", marker)
		}
	}

	// Conditional 304 Not Modified
	req304 := httptest.NewRequest(http.MethodGet, "/gateway/desktop-bundle.js", nil)
	req304.Header.Set("If-None-Match", etag)
	rec304 := httptest.NewRecorder()
	p.HandleDesktopBundle(rec304, req304)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified on matching ETag, got %d", rec304.Code)
	}

	// 2. Verify HandleDesktopIndex externalizes the 3 big scripts, injects Google Fonts blocker (T4-010),
	// and restricts desktopThemePresetFixJS to zh ONLY (T2-003).
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Inter"><script src="/main.js"></script></head><body><div id="root"></div></body></html>`))
	}))
	defer upstream.Close()
	p.shortClient = upstream.Client()
	p.mu.Lock()
	p.activePort = upstream.Listener.Addr().(*net.TCPAddr).Port
	p.activeToken = "tok"
	p.mu.Unlock()

	for _, tc := range []struct {
		lang         string
		wantThemeFix bool
	}{
		{i18n.LangZh, true},
		{i18n.LangEn, false},
		{i18n.LangZhHant, false},
		{i18n.LangJa, false},
		{i18n.LangTr, false},
		{i18n.LangRu, false},
		{i18n.LangEs, false},
		{i18n.LangDe, false},
		{i18n.LangFr, false},
		{i18n.LangId, false},
		{i18n.LangTh, false},
		{i18n.LangIt, false},
		{i18n.LangPl, false},
		{i18n.LangAr, false},
		{i18n.LangUk, false},
		{i18n.LangHe, false},
		{i18n.LangMs, false},
	} {
		req := httptest.NewRequest(http.MethodGet, "/?lang="+tc.lang, nil)
		rec := httptest.NewRecorder()
		p.HandleDesktopIndex(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("HandleDesktopIndex(%s) status = %d", tc.lang, rec.Code)
		}
		html := rec.Body.String()
		if !strings.Contains(html, `<script defer src="/gateway/desktop-bundle.js?v=`) {
			t.Fatalf("HandleDesktopIndex(%s) must reference external /gateway/desktop-bundle.js?v=", tc.lang)
		}
		if strings.Contains(html, "__MGY_DESKTOP_AI_ASSIST_INIT__") || strings.Contains(html, "__MGY_DESKTOP_POWER_TOOLS_LOADED__") {
			t.Fatalf("HandleDesktopIndex(%s) must NOT inline raw 576KB scripts into HTML (T4-003)", tc.lang)
		}
		if !strings.Contains(html, "mgy-system-fonts-css") || !strings.Contains(html, "isBlockedFontLink") {
			t.Fatalf("HandleDesktopIndex(%s) missing T4-010 system fonts CSS or runtime Google Fonts DOM blocker", tc.lang)
		}
		if strings.Contains(html, `href="https://fonts.googleapis.com/css2?family=Inter"`) {
			t.Fatalf("HandleDesktopIndex(%s) failed to strip static Google Fonts stylesheet", tc.lang)
		}
		hasThemeFix := strings.Contains(html, "LEGACY_ZH_TO_EN")
		if hasThemeFix != tc.wantThemeFix {
			t.Fatalf("HandleDesktopIndex(%s) hasThemeFix=%v, want %v (T2-003)", tc.lang, hasThemeFix, tc.wantThemeFix)
		}
	}
}

func TestDesktopAIAssistScriptContracts(t *testing.T) {
	js := desktopAIAssistScriptRaw
	for _, want := range []string{
		// T5-014: no flash before prefs resolve + opt-in false defaults
		"if (!state.loaded)",
		"stepPlanTranslateEnabled: false",
		"focusTranslateEnabled: false",
		"chapterTitleTranslateEnabled: false",
		"voiceSummaryTranslateEnabled: false",
		"nextPromptEnabled: false",
		// T2-007: live 2.37.0+ completed-turn + overview + side-question selectors
		`[data-testid="agent-response"]`,
		`[data-testid="system-message-row"]`,
		`[data-testid="artifact-row"]`,
		`[data-testid="side-question-row"]`,
		`[data-testid="side-question-tab-header-name"]`,
		`[data-testid="side-question-tab-conversation"]`,
		`[data-testid="side-question-panel"]`,
		`[data-testid="side-question-answer"]`,
		`[data-testid="side-question-question"]`,
		`[data-testid="side-question-followup-thinking"]`,
		`[data-testid="thinking-collapsible-content"]`,
		`"side_question_title"`,
		// T2-008: inline placeholder serialization & rehydration
		"function queueProseBlock(",
		"function applyTranslatedProseBlock(",
		`"[[MGY_"`,
		// T2-012: instant toggle-OFF restore
		"function restoreDisabledTranslations(",
		"translatedTextNodes: new Set()",
		"translatedBlocks: new Set()",
		"thoughtPanels: new Set()",
		// T1-004: scoped high-contrast dark/light dock tokens
		"body.dark #mgy-desktop-sidebar-extras",
		"--mgy-dock-ink: #f4f4f5;",
		"--mgy-dock-hover-ink: #ffffff;",
		// OPT-07: conditional root MutationObserver
		"syncTranslationObserver",
		"translationObs.disconnect()",
		"bootMountObs.disconnect()",
		// 14-language support & Antigravity Built-in GetModelResponse quota notice
		`const IS_TR = UI_LANG_NORM === "tr"`,
		`const IS_RU = UI_LANG_NORM === "ru"`,
		`const IS_ES = UI_LANG_NORM === "es"`,
		`const IS_DE = UI_LANG_NORM === "de"`,
		`const IS_FR = UI_LANG_NORM === "fr"`,
		`const IS_ID = UI_LANG_NORM === "id"`,
		`const IS_TH = UI_LANG_NORM === "th"`,
		`const IS_IT = UI_LANG_NORM === "it"`,
		`const IS_PL = UI_LANG_NORM === "pl"`,
		`const IS_AR = UI_LANG_NORM === "ar"`,
		`const IS_UK = UI_LANG_NORM === "uk"`,
		`const IS_HE = UI_LANG_NORM === "he"`,
		`const IS_MS = UI_LANG_NORM === "ms"`,
		`const IS_RTL = IS_AR || IS_HE;`,
		`["uk", "Українська (uk)"]`,
		`["he", "עברית (he)"]`,
		`["ms", "Bahasa Melayu (ms)"]`,
		"mgy-ai-builtin-notice",
		`"X-MGY-AI-Assist-Capabilities": "translation-providers-v1,translation-providers-v2,translation-providers-v3"`,
		`testTarget: "translate"`,
		`spec.translationOnly !== true`,
		`spec.usesBaseUrl`,
		`spec.acceptsApiKey`,
		`spec.usesModel`,
		"GetModelResponse",
		// Cost & storm-prevention contracts (local zero-token templates, 10m backoff, true tail debounce)
		"RE_LOCAL_DURATION_LABEL",
		"RE_LOCAL_COUNT_LABEL",
		"FAIL_BACKOFF_MS",
		"st.lastTailText",
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("desktop_ai_assist.js missing expected contract %q", want)
		}
	}
	if strings.Contains(js, "opacity: 0.72;") {
		t.Fatal("desktop_ai_assist.js must NOT keep low-contrast opacity: 0.72 on .mgy-dock-qcd (T1-004)")
	}
	if strings.Contains(js, "desktop.agent_reply") {
		t.Fatal("desktop_ai_assist.js must NOT auto-translate final agent reply bubbles (desktop.agent_reply)")
	}
	if strings.Contains(js, "if (IS_AR)") {
		t.Fatal("desktop_ai_assist.js must use IS_RTL (covering both ar and he) instead of raw if (IS_AR)")
	}
}

func TestDesktopScripts20LocaleAndRTLContracts(t *testing.T) {
	// 1. desktop_power_tools.js: 20 locales, exact MGY_TIME_I18N parity, Western digits, and RTL isolation for ar + he
	pt := desktopPowerToolsScriptRaw
	for _, want := range []string{
		`const IS_UK = UI_LANG === "uk"`,
		`const IS_HE = UI_LANG === "he" || UI_LANG.startsWith("he-") || UI_LANG === "iw" || UI_LANG.startsWith("iw-")`,
		`const IS_MS = UI_LANG === "ms"`,
		`const IS_RTL = IS_AR || IS_HE;`,
		`const ukPlural =`,
		`const hePlural =`,
		`const pick20 =`,
		`toLocaleString(IS_RTL ? "en-US" : undefined)`,
		`"зайняло %s"`,
		`"Час скопійовано"`,
		`"ארך %s"`,
		`"הזמן הועתק"`,
		`"tempoh %s"`,
		`"Masa disalin"`,
		`<option value="uk"`,
		`>Українська</option>`,
		`<option value="he"`,
		`>עברית</option>`,
		`<option value="ms"`,
		`>Bahasa Melayu</option>`,
	} {
		if !strings.Contains(pt, want) {
			t.Fatalf("desktop_power_tools.js missing expected 20-locale/RTL contract %q", want)
		}
	}
	if strings.Contains(pt, "pick17(") || strings.Contains(pt, "const pick = pick17") {
		t.Fatal("desktop_power_tools.js must not retain legacy pick17 references")
	}
	for _, line := range strings.Split(pt, "\n") {
		if strings.Contains(line, `if (IS_AR)`) && strings.Contains(line, `"rtl"`) {
			t.Fatalf("desktop_power_tools.js must use IS_RTL for RTL dir assignment, found: %s", strings.TrimSpace(line))
		}
	}

	// 2. desktop_conversation_order.js: uk, he (incl. iw), ms + RTL for ar & he only
	co := desktopConversationOrderJS
	for _, want := range []string{
		`uk: {`,
		`he: {`,
		`ms: {`,
		`lowerLang === "iw" || lowerLang.startsWith("iw-")`,
		`if (normLang === "ar" || normLang === "he") rowProps.dir = "rtl";`,
	} {
		if !strings.Contains(co, want) {
			t.Fatalf("desktop_conversation_order.js missing expected contract %q", want)
		}
	}

	// 3. HandleDesktopIndex emits correct html lang & manifest href for uk, he (incl. iw-IL), ms
	p := &Proxy{}
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html lang="en"><head><script src="/main.js"></script></head><body><div id="root"></div></body></html>`))
	}))
	defer upstream.Close()
	p.shortClient = upstream.Client()
	p.mu.Lock()
	p.activePort = upstream.Listener.Addr().(*net.TCPAddr).Port
	p.activeToken = "tok"
	p.mu.Unlock()

	for _, tc := range []struct {
		query        string
		wantHTMLLang string
		wantManifest string
	}{
		{"uk-UA", `<html lang="uk">`, `href="/manifest-uk.json"`},
		{"he-IL", `<html lang="he">`, `href="/manifest-he.json"`},
		{"iw-IL", `<html lang="he">`, `href="/manifest-he.json"`},
		{"ms-MY", `<html lang="ms">`, `href="/manifest-ms.json"`},
	} {
		req := httptest.NewRequest(http.MethodGet, "/?lang="+tc.query, nil)
		rec := httptest.NewRecorder()
		p.HandleDesktopIndex(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("HandleDesktopIndex(%s) status = %d", tc.query, rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, tc.wantHTMLLang) || !strings.Contains(body, tc.wantManifest) {
			t.Fatalf("HandleDesktopIndex(%s) missing %s or %s", tc.query, tc.wantHTMLLang, tc.wantManifest)
		}
	}
}

func TestHandleDesktopIndexAppEmbedContracts(t *testing.T) {
	// 1. Upstream offline -> emits X-Mgy-Desktop-Status: upstream_starting
	pOffline := &Proxy{}
	reqOff := httptest.NewRequest(http.MethodGet, "/desktop?embed=app", nil)
	recOff := httptest.NewRecorder()
	pOffline.HandleDesktopIndex(recOff, reqOff)
	if recOff.Code != http.StatusOK {
		t.Fatalf("offline status = %d, want 200", recOff.Code)
	}
	if got := recOff.Header().Get("X-Mgy-Desktop-Status"); got != "upstream_starting" {
		t.Fatalf("offline X-Mgy-Desktop-Status = %q, want upstream_starting", got)
	}

	// 2. Upstream CLI-only 404 -> normal browser redirects to /?view=pwa; embed=app returns 409 + header
	upstream404 := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer upstream404.Close()
	pCLI := &Proxy{shortClient: upstream404.Client()}
	pCLI.activePort = upstream404.Listener.Addr().(*net.TCPAddr).Port
	pCLI.activeToken = "tok-cli"

	recNormal404 := httptest.NewRecorder()
	pCLI.HandleDesktopIndex(recNormal404, httptest.NewRequest(http.MethodGet, "/desktop", nil))
	if recNormal404.Code != http.StatusFound || recNormal404.Header().Get("Location") != "/?view=pwa" {
		t.Fatalf("normal 404 = %d (%q), want 302 /?view=pwa", recNormal404.Code, recNormal404.Header().Get("Location"))
	}

	recEmbed404 := httptest.NewRecorder()
	pCLI.HandleDesktopIndex(recEmbed404, httptest.NewRequest(http.MethodGet, "/desktop?embed=app", nil))
	if recEmbed404.Code != http.StatusConflict {
		t.Fatalf("embed 404 status = %d, want 409", recEmbed404.Code)
	}
	if got := recEmbed404.Header().Get("X-Mgy-Desktop-Status"); got != "unsupported_upstream" {
		t.Fatalf("embed 404 X-Mgy-Desktop-Status = %q, want unsupported_upstream", got)
	}

	// 3. Normal desktop vs embed=app cache isolation, iPadOS redirect guard, and bridge injection
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html lang="en"><head><script src="/main.js"></script></head><body><div id="root"></div></body></html>`))
	}))
	defer upstream.Close()
	p := &Proxy{shortClient: upstream.Client()}
	p.activePort = upstream.Listener.Addr().(*net.TCPAddr).Port
	p.activeToken = "tok-embed"

	recPlain := httptest.NewRecorder()
	p.HandleDesktopIndex(recPlain, httptest.NewRequest(http.MethodGet, "/desktop?lang=zh", nil))
	if recPlain.Code != http.StatusOK {
		t.Fatalf("plain status = %d", recPlain.Code)
	}
	plainBody := recPlain.Body.String()
	if strings.Contains(plainBody, "__MGY_APP_EMBED_MOUNTED__") {
		t.Fatal("non-embed response must not include app embed bridge")
	}
	if !strings.Contains(plainBody, "agy_view_mode=desktop") {
		t.Fatal("iPadOS redirect guard must honor agy_view_mode=desktop cookie")
	}
	if !strings.Contains(plainBody, "mgy:app-resume") {
		t.Fatal("desktopRPCMuxJS must register mgy:app-resume listener")
	}

	recEmbed := httptest.NewRecorder()
	p.HandleDesktopIndex(recEmbed, httptest.NewRequest(http.MethodGet, "/desktop?lang=zh&embed=app", nil))
	if recEmbed.Code != http.StatusOK {
		t.Fatalf("embed status = %d", recEmbed.Code)
	}
	embedBody := recEmbed.Body.String()
	idxFlag := strings.Index(embedBody, "window.__MGY_APP_EMBED__ = true;")
	idxGuard := strings.Index(embedBody, "!window.__MGY_APP_EMBED__")
	if idxFlag < 0 || idxGuard < 0 || idxFlag > idxGuard {
		t.Fatalf("window.__MGY_APP_EMBED__ must be defined before iPadOS redirect guard (flag=%d guard=%d)", idxFlag, idxGuard)
	}
	if !strings.Contains(embedBody, "mgy-app-embed-bar") || !strings.Contains(embedBody, "原生视图") || !strings.Contains(embedBody, "App 设置") {
		t.Fatal("embed=app response missing localized app embed bridge controls")
	}
	var gotEmbedCookie bool
	for _, c := range recEmbed.Result().Cookies() {
		if c.Name == "mgy_app_embed" && c.Value == "1" {
			gotEmbedCookie = true
		}
	}
	if !gotEmbedCookie {
		t.Fatal("expected mgy_app_embed=1 cookie to be set for ?embed=app")
	}
	for _, want := range []string{
		`z-index:8040`,
		`flex-wrap:wrap`,
		`html.dark #mgy-app-embed-pill`,
		`html.light #mgy-app-embed-pill`,
		`color-scheme: dark`,
		`color-scheme: light`,
		`mgy-embed-sep`,
		`#mgy-app-embed-pill[dir=\"rtl\"]`,
	} {
		if !strings.Contains(embedBody, want) {
			t.Errorf("embed=app response missing expected bridge contract %q", want)
		}
	}
	if strings.Contains(embedBody, "z-index:2147483000") {
		t.Fatal("embed pill must stay below modals/popovers instead of z-index:2147483000")
	}

	// 4. Explicit ?embed=0 overrides stale mgy_app_embed=1 cookie and clears it
	reqExit := httptest.NewRequest(http.MethodGet, "/desktop?lang=zh&embed=0", nil)
	reqExit.AddCookie(&http.Cookie{Name: "mgy_app_embed", Value: "1"})
	recExit := httptest.NewRecorder()
	p.HandleDesktopIndex(recExit, reqExit)
	if recExit.Code != http.StatusOK {
		t.Fatalf("embed=0 status = %d", recExit.Code)
	}
	if strings.Contains(recExit.Body.String(), "__MGY_APP_EMBED_MOUNTED__") {
		t.Fatal("?embed=0 must disable app embed bridge even when mgy_app_embed=1 cookie is present")
	}
	var clearedEmbedCookie bool
	for _, c := range recExit.Result().Cookies() {
		if c.Name == "mgy_app_embed" && c.MaxAge < 0 {
			clearedEmbedCookie = true
		}
	}
	if !clearedEmbedCookie {
		t.Fatal("expected ?embed=0 to expire stale mgy_app_embed cookie")
	}

	// 5. RTL locales (ar, he) enable RTL direction for embed controls and lang footer row
	for _, rtlLang := range []string{"ar", "he"} {
		recRTL := httptest.NewRecorder()
		p.HandleDesktopIndex(recRTL, httptest.NewRequest(http.MethodGet, "/desktop?embed=app&lang="+rtlLang, nil))
		if recRTL.Code != http.StatusOK {
			t.Fatalf("rtl(%s) status = %d", rtlLang, recRTL.Code)
		}
		if strings.Count(recRTL.Body.String(), "const isRTL = true;") < 2 {
			t.Errorf("rtl(%s) expected isRTL=true in both lang switcher and embed bridge", rtlLang)
		}
	}

	// 6. Offline splash includes responsive viewport meta and centered padding; bundle & interceptor contracts
	if offBody := recOff.Body.String(); !strings.Contains(offBody, `name="viewport"`) || !strings.Contains(offBody, `text-align: center`) {
		t.Fatal("offline desktop splash missing viewport meta or centered responsive padding")
	}
	if !strings.Contains(desktopAIAssistScriptRaw, `html[style*="color-scheme: dark"] #mgy-desktop-sidebar-extras`) {
		t.Fatal("desktop_ai_assist sidebar dock missing color-scheme: dark selector")
	}
	if !strings.Contains(desktopAIAssistScriptRaw, `if (IS_RTL) extras.setAttribute("dir", "rtl");`) {
		t.Fatal("desktop_ai_assist sidebar dock missing IS_RTL dir assignment")
	}
	if !strings.Contains(desktopPowerToolsScriptRaw, `window.__MGY_APP_EMBED__ ? ""`) {
		t.Fatal("desktop_power_tools Control Center must hide /pwa escape link when __MGY_APP_EMBED__ is active")
	}
	if !strings.Contains(desktopTextInterceptorJS(i18n.LangZh), `"Search settings": "搜索设置"`) {
		t.Fatal("desktopTextInterceptorJS(zh) missing Search settings translation")
	}
}

func TestDesktopAIAssist_20LangAndRTLFixes(t *testing.T) {
	js := desktopAIAssistScriptRaw
	for _, want := range []string{
		`"API für maschinelle Übersetzung"`,
		`"API للترجمة الآلية"`,
		`"تهيئة المحرك الرئيسي لمساعد AI ←"`,
		`"הגדרת המנוע הראשי של עוזר AI ←"`,
		`"בדיקת מנוע ראשי"`,
		`필요가 없습니다.`,
		`미설정 상태입니다.`,
		`변환할 수 있습니다`,
		`نصًا خامًا`,
		`افتراضيًا`,
		`مزودًا مستقلًا`,
		`"API ที่เข้ากันได้กับ OpenAI"`,
		`inset-inline-start:2px;`,
		`[dir="rtl"] .mgy-ai-switch[aria-checked="true"] .mgy-ai-switch-thumb`,
		`margin-inline-start: auto;`,
		`[dir="rtl"] #mgy-desktop-quota-card.is-collapsed #mgy-desktop-quota-chevron`,
		`border-inline-start:1px solid`,
		`if (IS_RTL) containerEl.setAttribute("dir", "rtl");`,
		`${IS_RTL ? "←" : "→"}`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("desktop_ai_assist missing expected l10n/RTL fix %q", want)
		}
	}
	for _, forbidden := range []string{
		`"Maschinelle Übersetzungs-API"`,
		`"واجهة برمجة الترجمة الآلية"`,
		`"تهيئة المحرك الرئيسي لمساعد AI →"`,
		`"הגדרת המנוע הראשי של עוזר AI →"`,
		`필요가 없어요.`,
		`미설정 상태예요.`,
		`"API ที่รองรับ OpenAI"`,
		`اً`,
	} {
		if strings.Contains(js, forbidden) {
			t.Errorf("desktop_ai_assist still contains forbidden l10n/RTL string %q", forbidden)
		}
	}
}

func TestProxyRetrieveUserQuotaSummaryHonorsMgyLangAfterCookieSanitization(t *testing.T) {
	prev := i18n.GetLang()
	i18n.SetLang(i18n.LangZh)
	defer i18n.SetLang(prev)

	const quotaBody = `{"response":{"groups":[{"displayName":"Gemini Models","buckets":[{"displayName":"Weekly Limit Remaining","description":"You have used 20% of your weekly quota. It will fully refresh in 3 days."}]}]}}`

	var (
		mu             sync.Mutex
		upstreamCookie string
	)
	p := newContractMockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/RetrieveUserQuotaSummary") {
			mu.Lock()
			upstreamCookie = r.Header.Get("Cookie")
			mu.Unlock()
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(quotaBody))
	})

	// 1. Explicit mgy_lang=en cookie must override Accept-Language: zh-CN even though sanitizeUpstreamProxyHeaders strips mgy_lang upstream.
	reqEn := httptest.NewRequest(http.MethodPost, "/exa.language_server_pb.LanguageServerService/RetrieveUserQuotaSummary", strings.NewReader(`{}`))
	reqEn.Header.Set("Content-Type", "application/json")
	reqEn.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	reqEn.AddCookie(&http.Cookie{Name: "mgy_lang", Value: "en"})
	reqEn.AddCookie(&http.Cookie{Name: "csrfToken", Value: "native-ok"})
	recEn := httptest.NewRecorder()
	p.ServeHTTP(recEn, reqEn)
	if recEn.Code != http.StatusOK {
		t.Fatalf("en quota status=%d body=%s", recEn.Code, recEn.Body.String())
	}
	mu.Lock()
	gotCookie := upstreamCookie
	mu.Unlock()
	if strings.Contains(gotCookie, "mgy_lang") || !strings.Contains(gotCookie, "csrfToken=native-ok") {
		t.Fatalf("upstream Cookie must strip mgy_lang while keeping native csrfToken, got %q", gotCookie)
	}
	if body := recEn.Body.String(); !strings.Contains(body, "Gemini Models") || !strings.Contains(body, "Weekly Limit Remaining") || containsHan([]byte(body)) {
		t.Fatalf("mgy_lang=en quota response must stay English with zero Han characters, got: %s", body)
	}

	// 2. Explicit mgy_lang=ru cookie must localize to Russian (not Chinese from Accept-Language: zh-CN).
	reqRu := httptest.NewRequest(http.MethodPost, "/exa.language_server_pb.LanguageServerService/RetrieveUserQuotaSummary", strings.NewReader(`{}`))
	reqRu.Header.Set("Content-Type", "application/json")
	reqRu.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	reqRu.AddCookie(&http.Cookie{Name: "mgy_lang", Value: "ru"})
	recRu := httptest.NewRecorder()
	p.ServeHTTP(recRu, reqRu)
	if recRu.Code != http.StatusOK {
		t.Fatalf("ru quota status=%d body=%s", recRu.Code, recRu.Body.String())
	}
	if body := recRu.Body.String(); containsHan([]byte(body)) || !strings.Contains(body, "Модели Gemini") {
		t.Fatalf("mgy_lang=ru quota response must localize to Russian with zero Han characters, got: %s", body)
	}
}

func TestDesktopWaitingSplash_NoReloadFlickerAnd20LangCopy(t *testing.T) {
	allLangs := []string{
		i18n.LangZh, i18n.LangZhHant, i18n.LangEn, i18n.LangJa, i18n.LangTr,
		i18n.LangVi, i18n.LangKo, i18n.LangPtBR, i18n.LangRu, i18n.LangEs,
		i18n.LangDe, i18n.LangFr, i18n.LangId, i18n.LangTh, i18n.LangIt,
		i18n.LangPl, i18n.LangAr, i18n.LangUk, i18n.LangHe, i18n.LangMs,
	}
	for _, lang := range allLangs {
		c := DesktopWaitingCopyFor(lang)
		for name, val := range map[string]string{
			"HTMLLang":           c.HTMLLang,
			"Title":              c.Title,
			"Badge":              c.Badge,
			"BadgeOffline":       c.BadgeOffline,
			"Heading":            c.Heading,
			"Desc":               c.Desc,
			"StartDesktop":       c.StartDesktop,
			"StartCLI":           c.StartCLI,
			"Starting":           c.Starting,
			"StartingCLI":        c.StartingCLI,
			"WaitingReady":       c.WaitingReady,
			"LaunchFailed":       c.LaunchFailed,
			"GatewayLost":        c.GatewayLost,
			"Retry":              c.Retry,
			"AccessDeniedHint":   c.AccessDeniedHint,
			"CLIMissingCSRFHint": c.CLIMissingCSRFHint,
		} {
			if strings.TrimSpace(val) == "" {
				t.Errorf("DesktopWaitingCopyFor(%q).%s is empty", lang, name)
			}
		}

		cfgJSON := DesktopWaitingJSConfigJSON(c)
		var decoded map[string]string
		if err := json.Unmarshal([]byte(cfgJSON), &decoded); err != nil {
			t.Fatalf("DesktopWaitingJSConfigJSON(%q) invalid JSON: %v", lang, err)
		}
		if strings.Contains(strings.ToLower(cfgJSON), "</script") {
			t.Fatalf("DesktopWaitingJSConfigJSON(%q) must never contain </script", lang)
		}

		splash := string(desktopConnectingSplashHTML(lang))
		if strings.Contains(splash, "setTimeout(() => location.reload()") {
			t.Fatalf("desktopConnectingSplashHTML(%q) still contains 2s full-page reload flicker loop", lang)
		}
		for _, want := range []string{
			`/gateway/status`,
			`/gateway/upstream/launch`,
			`visibilitychange`,
			`id="statusPill"`,
			`id="statusPillText"`,
			`id="launchBtn"`,
			`id="waitNote"`,
		} {
			if !strings.Contains(splash, want) {
				t.Errorf("desktopConnectingSplashHTML(%q) missing %q", lang, want)
			}
		}
	}

	// Verify HandleDesktopIndex offline branch sets Cache-Control: no-store alongside X-Mgy-Desktop-Status.
	pOffline := &Proxy{}
	req := httptest.NewRequest(http.MethodGet, "/desktop?lang=en", nil)
	rec := httptest.NewRecorder()
	pOffline.HandleDesktopIndex(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("offline HandleDesktopIndex status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("X-Mgy-Desktop-Status"); got != "upstream_starting" {
		t.Fatalf("offline X-Mgy-Desktop-Status = %q, want upstream_starting", got)
	}
	if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "no-store") {
		t.Fatalf("offline Cache-Control = %q, want no-store", got)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Waiting for Antigravity") || !strings.Contains(body, "Gateway Online") || !strings.Contains(body, "Start Antigravity") {
		t.Fatalf("offline HandleDesktopIndex body missing calm static waiting screen copy: %s", body)
	}
}
