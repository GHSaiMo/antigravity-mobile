package proxy

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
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

	reqFr := httptest.NewRequest(http.MethodGet, "/", nil)
	reqFr.Header.Set("Accept-Language", "fr-FR,fr;q=0.9")
	if got := ResolveDesktopLang(reqFr); got != i18n.LangEn {
		t.Fatalf("non-zh/ja Accept-Language should map to en, got %q", got)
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

	// 3b. Explicit non-zh/ja ?lang= or cookie maps to en (never falls through to zh)
	reqUnknownQuery := httptest.NewRequest(http.MethodGet, "/?lang=ko-KR", nil)
	if got := ResolveDesktopLang(reqUnknownQuery); got != i18n.LangEn {
		t.Fatalf("?lang=ko-KR should fall back to en, got %q", got)
	}
	reqUnknownCookie := httptest.NewRequest(http.MethodGet, "/", nil)
	reqUnknownCookie.AddCookie(&http.Cookie{Name: DesktopLangCookieName, Value: "de-DE"})
	if got := ResolveDesktopLang(reqUnknownCookie); got != i18n.LangEn {
		t.Fatalf("cookie de-DE should fall back to en, got %q", got)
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
	for _, fallbackLang := range []string{"", "ko-KR", "fr-FR"} {
		out := LocalizeRPCResponseForLang(path, body, fallbackLang)
		if string(out) != string(body) || containsHan(out) {
			t.Fatalf("RPC response for %q should remain verbatim English, got: %s", fallbackLang, string(out))
		}
	}

	jaOut := LocalizeRPCResponseForLang(path, body, i18n.LangJa)
	if !strings.Contains(string(jaOut), "Gemini モデル") || !strings.Contains(string(jaOut), "2日 4時間後に完全リセットされます。") {
		t.Fatalf("JA RPC response mismatch: %s", string(jaOut))
	}

	zhHantOut := LocalizeRPCResponseForLang(path, body, i18n.LangZhHant)
	if !strings.Contains(string(zhHantOut), "Gemini 模型群") || !strings.Contains(string(zhHantOut), "每週額度") || !strings.Contains(string(zhHantOut), "2 天 4 小時 後完全重新整理。") {
		t.Fatalf("ZH-HANT RPC response mismatch: %s", string(zhHantOut))
	}
	if strings.Contains(string(zhHantOut), "每周额度") || strings.Contains(string(zhHantOut), "完全刷新") {
		t.Fatalf("ZH-HANT RPC response leaked Simplified Chinese: %s", string(zhHantOut))
	}

	zhOut := LocalizeRPCResponseForLang(path, body, i18n.LangZh)
	if !strings.Contains(string(zhOut), "Gemini 模型群") {
		t.Fatalf("ZH RPC response mismatch: %s", string(zhOut))
	}
}
