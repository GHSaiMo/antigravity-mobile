package i18n

import (
	"fmt"
	"os"
	"strings"
	"sync"
)

const (
	LangZh     = "zh"
	LangZhHant = "zh-Hant"
	LangEn     = "en"
	LangJa     = "ja"
	LangTr     = "tr"
	LangVi     = "vi"
	LangKo     = "ko"
	LangPtBR   = "pt-BR"
	LangRu     = "ru"
	LangEs     = "es"
	LangDe     = "de"
	LangFr     = "fr"
	LangId     = "id"
	LangTh     = "th"
	LangIt     = "it"
	LangPl     = "pl"
	LangAr     = "ar"
	LangUk     = "uk"
	LangHe     = "he"
	LangMs     = "ms"
)

// AllLocales returns the canonical 20 supported UI locale codes in deterministic order.
func AllLocales() []string {
	return []string{
		LangZh, LangZhHant, LangEn, LangJa, LangTr,
		LangVi, LangKo, LangPtBR, LangRu, LangEs,
		LangDe, LangFr, LangId, LangTh, LangIt,
		LangPl, LangAr, LangUk, LangHe, LangMs,
	}
}

var (
	mu                 sync.RWMutex
	activeLang         = LangEn
	activeNativeLocale = LangEn
)

// Init initializes the language setting according to the following precedence:
// 1. Explicit argument `override` (e.g. from --lang flag)
// 2. Environment variables: `MGY_LANG` or `MULTIGRAVITY_LANG`
// 3. System locale auto-detection (macOS / Linux / Windows)
// UI language defaults to LangEn unless explicitly configured or detected as Simplified Chinese (zh),
// Traditional Chinese (zh-Hant), Japanese (ja), Turkish (tr), Vietnamese (vi), Korean (ko),
// Brazilian Portuguese (pt-BR), Russian (ru), Spanish (es), German (de), French (fr),
// Indonesian (id), Thai (th), Italian (it), Polish (pl), Arabic (ar), Ukrainian (uk), Hebrew (he),
// or Malay (ms), while GetNativeLocale preserves the host's real BCP-47 locale
// (e.g. "nl-NL", "uk-UA", "he-IL", "ms-MY", "ar-SA", "it-IT", "pl-PL", "fr-FR", "id-ID", "th-TH", "ko-KR", "zh-TW") for AI Assist.
func Init(override string) {
	mu.Lock()
	defer mu.Unlock()

	if raw := strings.TrimSpace(override); raw != "" && !strings.EqualFold(raw, "auto") && !strings.EqualFold(raw, "system") {
		if norm := normalizeLang(raw); norm != "" {
			activeLang = norm
		} else {
			activeLang = LangEn
		}
		if native := cleanNativeLocaleTag(raw); native != "" {
			activeNativeLocale = native
		} else {
			activeNativeLocale = activeLang
		}
		return
	}

	for _, envKey := range []string{"MGY_LANG", "MULTIGRAVITY_LANG"} {
		if raw := strings.TrimSpace(os.Getenv(envKey)); raw != "" && !strings.EqualFold(raw, "auto") && !strings.EqualFold(raw, "system") {
			if norm := normalizeLang(raw); norm != "" {
				activeLang = norm
			} else {
				activeLang = LangEn
			}
			if native := cleanNativeLocaleTag(raw); native != "" {
				activeNativeLocale = native
			} else {
				activeNativeLocale = activeLang
			}
			return
		}
	}

	native := DetectSystemNativeLocale()
	if native != "" {
		activeNativeLocale = native
	} else {
		activeNativeLocale = LangEn
	}

	detected := DetectSystemLanguage()
	if detected != "" {
		activeLang = detected
		return
	}

	activeLang = LangEn
}

// SetLang explicitly sets the active UI language ("zh", "zh-Hant", "en", "ja", "tr", "vi", "ko", "pt-BR", "ru", "es", "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", or "ms") and aligns native locale.
func SetLang(lang string) {
	mu.Lock()
	defer mu.Unlock()
	normalized := normalizeLang(lang)
	if normalized != "" {
		activeLang = normalized
		if native := cleanNativeLocaleTag(lang); native != "" {
			activeNativeLocale = native
		} else {
			activeNativeLocale = normalized
		}
	}
}

// SetNativeLocale explicitly sets the host native BCP-47 locale (e.g. "nl-NL", "uk-UA", "he-IL", "ms-MY", "ar-SA", "it-IT", "pl-PL", "fr-FR", "id-ID", "th-TH", "ko-KR", "zh-TW", "tr-TR", "ru-RU", "es-ES", "de-DE")
// and derives activeLang ("zh", "zh-Hant", "ja", "tr", "vi", "ko", "pt-BR", "ru", "es", "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms", or "en" fallback) from it.
func SetNativeLocale(locale string) {
	mu.Lock()
	defer mu.Unlock()
	if norm := normalizeLang(locale); norm != "" {
		activeLang = norm
	} else {
		activeLang = LangEn
	}
	if native := cleanNativeLocaleTag(locale); native != "" {
		activeNativeLocale = native
	} else {
		activeNativeLocale = activeLang
	}
}

// GetLang returns the current active UI language code ("zh", "zh-Hant", "en", "ja", "tr", "vi", "ko", "pt-BR", "ru", "es", "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", or "ms").
func GetLang() string {
	mu.RLock()
	defer mu.RUnlock()
	return activeLang
}

// GetNativeLocale returns the preserved host BCP-47 locale (e.g. "fr-FR", "ko-KR", "zh-CN", "zh-TW", "ja-JP", "tr-TR", "en").
func GetNativeLocale() string {
	mu.RLock()
	defer mu.RUnlock()
	if activeNativeLocale != "" {
		return activeNativeLocale
	}
	if activeLang != "" {
		return activeLang
	}
	return LangEn
}

// IsZh reports whether Simplified Chinese is the active language.
func IsZh() bool {
	return GetLang() == LangZh
}

// IsZhHant reports whether Traditional Chinese is the active language.
func IsZhHant() bool {
	return GetLang() == LangZhHant
}

// IsEn reports whether English is the active language.
func IsEn() bool {
	return GetLang() == LangEn
}

// IsJa reports whether Japanese is the active language.
func IsJa() bool {
	return GetLang() == LangJa
}

// IsTr reports whether Turkish is the active language.
func IsTr() bool {
	return GetLang() == LangTr
}

// IsVi reports whether Vietnamese is the active language.
func IsVi() bool {
	return GetLang() == LangVi
}

// IsKo reports whether Korean is the active language.
func IsKo() bool {
	return GetLang() == LangKo
}

// IsPtBR reports whether Brazilian Portuguese is the active language.
func IsPtBR() bool {
	return GetLang() == LangPtBR
}

// IsRu reports whether Russian is the active language.
func IsRu() bool {
	return GetLang() == LangRu
}

// IsEs reports whether Spanish is the active language.
func IsEs() bool {
	return GetLang() == LangEs
}

// IsDe reports whether German is the active language.
func IsDe() bool {
	return GetLang() == LangDe
}

// IsFr reports whether French is the active language.
func IsFr() bool {
	return GetLang() == LangFr
}

// IsId reports whether Indonesian is the active language.
func IsId() bool {
	return GetLang() == LangId
}

// IsTh reports whether Thai is the active language.
func IsTh() bool {
	return GetLang() == LangTh
}

// IsIt reports whether Italian is the active language.
func IsIt() bool {
	return GetLang() == LangIt
}

// IsPl reports whether Polish is the active language.
func IsPl() bool {
	return GetLang() == LangPl
}

// IsAr reports whether Arabic is the active language.
func IsAr() bool {
	return GetLang() == LangAr
}

// IsUk reports whether Ukrainian is the active language.
func IsUk() bool {
	return GetLang() == LangUk
}

// IsHe reports whether Hebrew is the active language.
func IsHe() bool {
	return GetLang() == LangHe
}

// IsMs reports whether Malay is the active language.
func IsMs() bool {
	return GetLang() == LangMs
}

// IsRTL reports whether lang (or the active language when empty) is a right-to-left locale (ar or he).
func IsRTL(lang string) bool {
	norm := normalizeLang(lang)
	if strings.TrimSpace(lang) == "" {
		norm = GetLang()
	}
	return norm == LangAr || norm == LangHe
}

// PluralUk returns the Ukrainian CLDR 3-form integer plural string for integer count n:
//   - one:  n%10 == 1 && n%100 != 11
//   - few:  n%10 in 2..4 && n%100 not in 12..14
//   - many: 0, 5..20, 25..30, ...
func PluralUk(n int, one, few, many string) string {
	if n < 0 {
		n = -n
	}
	mod10 := n % 10
	mod100 := n % 100
	if mod10 == 1 && mod100 != 11 {
		return one
	}
	if mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14) {
		return few
	}
	return many
}

// PluralHe returns the Hebrew CLDR plural form for integer count n:
//   - one:   n == 1
//   - two:   n == 2 (falls back to other if two is empty)
//   - other: 0, 3, 4, ...
func PluralHe(n int, one, two, other string) string {
	if n < 0 {
		n = -n
	}
	switch n {
	case 1:
		return one
	case 2:
		if two != "" {
			return two
		}
		return other
	default:
		return other
	}
}

// PluralAr returns the Arabic CLDR 6-form plural string for integer count n:
//   - zero:  n == 0
//   - one:   n == 1
//   - two:   n == 2
//   - few:   n%100 in 3..10
//   - many:  n%100 in 11..99
//   - other: 100, 101, 102, 200, 201, 202, ...
func PluralAr(n int, zero, one, two, few, many, other string) string {
	if n < 0 {
		n = -n
	}
	switch n {
	case 0:
		return zero
	case 1:
		return one
	case 2:
		return two
	}
	mod100 := n % 100
	if mod100 >= 3 && mod100 <= 10 {
		return few
	}
	if mod100 >= 11 && mod100 <= 99 {
		return many
	}
	return other
}

// PluralPl returns the Polish CLDR plural form for integer count n:
//   - one:  n == 1
//   - few:  n%10 in 2..4 and n%100 not in 12..14
//   - many: 0, 5..21, 25..31, ...
func PluralPl(n int, one, few, many string) string {
	if n < 0 {
		n = -n
	}
	if n == 1 {
		return one
	}
	mod10 := n % 10
	mod100 := n % 100
	if mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14) {
		return few
	}
	return many
}

// T returns zh if Simplified Chinese is active, or en otherwise.
func T(zh, en string) string {
	if IsZh() {
		return zh
	}
	return en
}

// T3 returns zh, en, or ja according to the active language.
// If ja is active and the Japanese string is empty, it falls back to English.
func T3(zh, en, ja string) string {
	switch GetLang() {
	case LangZh:
		return zh
	case LangJa:
		if ja != "" {
			return ja
		}
		return en
	default:
		return en
	}
}

// T3For returns zh, en, or ja according to an explicit language code.
// Non-zh/ja codes and missing Japanese strings fall back to English.
func T3For(lang, zh, en, ja string) string {
	switch normalizeLang(lang) {
	case LangZh:
		return zh
	case LangJa:
		if ja != "" {
			return ja
		}
		return en
	default:
		return en
	}
}

// T4 returns zhHans, zhHant, en, or ja according to the active language.
// If zhHant or ja is active and its string is empty, it falls back to English.
func T4(zhHans, zhHant, en, ja string) string {
	return T4For(GetLang(), zhHans, zhHant, en, ja)
}

// T4For returns zhHans, zhHant, en, or ja according to an explicit language code.
// Unsupported codes and missing zhHant/ja strings fall back to English.
func T4For(lang, zhHans, zhHant, en, ja string) string {
	switch normalizeLang(lang) {
	case LangZh:
		return zhHans
	case LangZhHant:
		if zhHant != "" {
			return zhHant
		}
		return en
	case LangJa:
		if ja != "" {
			return ja
		}
		return en
	default:
		return en
	}
}

// T5 returns zhHans, zhHant, en, ja, or tr according to the active language.
// If zhHant, ja, or tr is active and its string is empty, it falls back to English.
func T5(zhHans, zhHant, en, ja, tr string) string {
	return T5For(GetLang(), zhHans, zhHant, en, ja, tr)
}

// T5For returns zhHans, zhHant, en, ja, or tr according to an explicit language code.
// Unsupported codes and missing zhHant/ja/tr strings fall back to English.
func T5For(lang, zhHans, zhHant, en, ja, tr string) string {
	switch normalizeLang(lang) {
	case LangZh:
		return zhHans
	case LangZhHant:
		if zhHant != "" {
			return zhHant
		}
		return en
	case LangJa:
		if ja != "" {
			return ja
		}
		return en
	case LangTr:
		if tr != "" {
			return tr
		}
		return en
	default:
		return en
	}
}

// T8 returns a localized string across all 8 supported UI languages (zh, zh-Hant, en, ja, tr, vi, ko, pt-BR).
// Missing target strings fall back to English.
func T8(zhHans, zhHant, en, ja, tr, vi, ko, ptBR string) string {
	return T8For(GetLang(), zhHans, zhHant, en, ja, tr, vi, ko, ptBR)
}

// T8For returns a localized string for an explicit language code across all 8 supported UI languages.
// Unsupported codes and missing target strings fall back to English.
func T8For(lang, zhHans, zhHant, en, ja, tr, vi, ko, ptBR string) string {
	switch normalizeLang(lang) {
	case LangZh:
		return zhHans
	case LangZhHant:
		if zhHant != "" {
			return zhHant
		}
		return en
	case LangJa:
		if ja != "" {
			return ja
		}
		return en
	case LangTr:
		if tr != "" {
			return tr
		}
		return en
	case LangVi:
		if vi != "" {
			return vi
		}
		return en
	case LangKo:
		if ko != "" {
			return ko
		}
		return en
	case LangPtBR:
		if ptBR != "" {
			return ptBR
		}
		return en
	default:
		return en
	}
}

// T11 returns a localized string across all 11 supported UI languages
// (zh, zh-Hant, en, ja, tr, vi, ko, pt-BR, ru, es, de).
// Missing target strings fall back to English.
func T11(zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de string) string {
	return T11For(GetLang(), zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de)
}

// T11For returns a localized string for an explicit language code across all 11 supported UI languages.
// Unsupported codes and missing target strings fall back to English.
func T11For(lang, zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de string) string {
	switch normalizeLang(lang) {
	case LangZh:
		return zhHans
	case LangZhHant:
		if zhHant != "" {
			return zhHant
		}
		return en
	case LangJa:
		if ja != "" {
			return ja
		}
		return en
	case LangTr:
		if tr != "" {
			return tr
		}
		return en
	case LangVi:
		if vi != "" {
			return vi
		}
		return en
	case LangKo:
		if ko != "" {
			return ko
		}
		return en
	case LangPtBR:
		if ptBR != "" {
			return ptBR
		}
		return en
	case LangRu:
		if ru != "" {
			return ru
		}
		return en
	case LangEs:
		if es != "" {
			return es
		}
		return en
	case LangDe:
		if de != "" {
			return de
		}
		return en
	default:
		return en
	}
}

// T14 returns a localized string across all 14 supported UI languages
// (zh, zh-Hant, en, ja, tr, vi, ko, pt-BR, ru, es, de, fr, id, th).
// Missing target strings fall back to English.
func T14(zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th string) string {
	return T14For(GetLang(), zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th)
}

// T14For returns a localized string for an explicit language code across all 14 supported UI languages.
// Unsupported codes and missing target strings fall back to English.
func T14For(lang, zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th string) string {
	switch normalizeLang(lang) {
	case LangZh:
		return zhHans
	case LangZhHant:
		if zhHant != "" {
			return zhHant
		}
		return en
	case LangJa:
		if ja != "" {
			return ja
		}
		return en
	case LangTr:
		if tr != "" {
			return tr
		}
		return en
	case LangVi:
		if vi != "" {
			return vi
		}
		return en
	case LangKo:
		if ko != "" {
			return ko
		}
		return en
	case LangPtBR:
		if ptBR != "" {
			return ptBR
		}
		return en
	case LangRu:
		if ru != "" {
			return ru
		}
		return en
	case LangEs:
		if es != "" {
			return es
		}
		return en
	case LangDe:
		if de != "" {
			return de
		}
		return en
	case LangFr:
		if fr != "" {
			return fr
		}
		return en
	case LangId:
		if id != "" {
			return id
		}
		return en
	case LangTh:
		if th != "" {
			return th
		}
		return en
	default:
		return en
	}
}

// T16 returns a localized string across all 16 supported UI languages
// (zh, zh-Hant, en, ja, tr, vi, ko, pt-BR, ru, es, de, fr, id, th, it, pl).
// Missing target strings fall back to English.
func T16(zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl string) string {
	return T16For(GetLang(), zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl)
}

// T16For returns a localized string for an explicit language code across all 16 supported UI languages.
// Unsupported codes and missing target strings fall back to English.
func T16For(lang, zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl string) string {
	switch normalizeLang(lang) {
	case LangZh:
		return zhHans
	case LangZhHant:
		if zhHant != "" {
			return zhHant
		}
		return en
	case LangJa:
		if ja != "" {
			return ja
		}
		return en
	case LangTr:
		if tr != "" {
			return tr
		}
		return en
	case LangVi:
		if vi != "" {
			return vi
		}
		return en
	case LangKo:
		if ko != "" {
			return ko
		}
		return en
	case LangPtBR:
		if ptBR != "" {
			return ptBR
		}
		return en
	case LangRu:
		if ru != "" {
			return ru
		}
		return en
	case LangEs:
		if es != "" {
			return es
		}
		return en
	case LangDe:
		if de != "" {
			return de
		}
		return en
	case LangFr:
		if fr != "" {
			return fr
		}
		return en
	case LangId:
		if id != "" {
			return id
		}
		return en
	case LangTh:
		if th != "" {
			return th
		}
		return en
	case LangIt:
		if it != "" {
			return it
		}
		return en
	case LangPl:
		if pl != "" {
			return pl
		}
		return en
	default:
		return en
	}
}

// T17 returns a localized string across all 17 supported UI languages
// (zh, zh-Hant, en, ja, tr, vi, ko, pt-BR, ru, es, de, fr, id, th, it, pl, ar).
// Missing target strings fall back to English.
func T17(zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar string) string {
	return T17For(GetLang(), zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar)
}

// T17For returns a localized string for an explicit language code across all 17 supported UI languages.
// Unsupported codes and missing target strings fall back to English.
func T17For(lang, zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar string) string {
	switch normalizeLang(lang) {
	case LangZh:
		return zhHans
	case LangZhHant:
		if zhHant != "" {
			return zhHant
		}
		return en
	case LangJa:
		if ja != "" {
			return ja
		}
		return en
	case LangTr:
		if tr != "" {
			return tr
		}
		return en
	case LangVi:
		if vi != "" {
			return vi
		}
		return en
	case LangKo:
		if ko != "" {
			return ko
		}
		return en
	case LangPtBR:
		if ptBR != "" {
			return ptBR
		}
		return en
	case LangRu:
		if ru != "" {
			return ru
		}
		return en
	case LangEs:
		if es != "" {
			return es
		}
		return en
	case LangDe:
		if de != "" {
			return de
		}
		return en
	case LangFr:
		if fr != "" {
			return fr
		}
		return en
	case LangId:
		if id != "" {
			return id
		}
		return en
	case LangTh:
		if th != "" {
			return th
		}
		return en
	case LangIt:
		if it != "" {
			return it
		}
		return en
	case LangPl:
		if pl != "" {
			return pl
		}
		return en
	case LangAr:
		if ar != "" {
			return ar
		}
		return en
	default:
		return en
	}
}

// T20 returns a localized string across all 20 supported UI languages
// (zh, zh-Hant, en, ja, tr, vi, ko, pt-BR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms).
// Missing target strings fall back to English.
func T20(zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms string) string {
	return T20For(GetLang(), zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms)
}

// T20For returns a localized string for an explicit language code across all 20 supported UI languages.
// Unsupported codes and missing target strings fall back to English.
func T20For(lang, zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms string) string {
	switch normalizeLang(lang) {
	case LangZh:
		return zhHans
	case LangZhHant:
		if zhHant != "" {
			return zhHant
		}
		return en
	case LangJa:
		if ja != "" {
			return ja
		}
		return en
	case LangTr:
		if tr != "" {
			return tr
		}
		return en
	case LangVi:
		if vi != "" {
			return vi
		}
		return en
	case LangKo:
		if ko != "" {
			return ko
		}
		return en
	case LangPtBR:
		if ptBR != "" {
			return ptBR
		}
		return en
	case LangRu:
		if ru != "" {
			return ru
		}
		return en
	case LangEs:
		if es != "" {
			return es
		}
		return en
	case LangDe:
		if de != "" {
			return de
		}
		return en
	case LangFr:
		if fr != "" {
			return fr
		}
		return en
	case LangId:
		if id != "" {
			return id
		}
		return en
	case LangTh:
		if th != "" {
			return th
		}
		return en
	case LangIt:
		if it != "" {
			return it
		}
		return en
	case LangPl:
		if pl != "" {
			return pl
		}
		return en
	case LangAr:
		if ar != "" {
			return ar
		}
		return en
	case LangUk:
		if uk != "" {
			return uk
		}
		return en
	case LangHe:
		if he != "" {
			return he
		}
		return en
	case LangMs:
		if ms != "" {
			return ms
		}
		return en
	default:
		return en
	}
}

// TMap selects a localized string from a language-keyed map for the active language, falling back to LangEn.
func TMap(m map[string]string) string {
	return TMapFor(GetLang(), m)
}

// TMapFor selects a localized string from a language-keyed map for an explicit language, falling back to LangEn.
func TMapFor(lang string, m map[string]string) string {
	if len(m) == 0 {
		return ""
	}
	if norm := normalizeLang(lang); norm != "" {
		if v := m[norm]; v != "" {
			return v
		}
	}
	return m[LangEn]
}

// ResolveLang resolves a caller/device language string into
// "zh", "zh-Hant", "en", "ja", "tr", "vi", "ko", "pt-BR", "ru", "es", "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", or "ms".
// Explicit non-empty unsupported locales (e.g. "nl-NL", "sv-SE") always fall back to English ("en")
// rather than the gateway host language.
// Only an empty string falls back to GetLang() (which itself defaults to "en").
func ResolveLang(lang string) string {
	trimmed := strings.TrimSpace(lang)
	if trimmed == "" {
		return GetLang()
	}
	if n := normalizeLang(trimmed); n != "" {
		return n
	}
	return LangEn
}

// Sprintf formats according to the active language's format string.
func Sprintf(zhFmt, enFmt string, a ...any) string {
	if IsZh() {
		return fmt.Sprintf(zhFmt, a...)
	}
	return fmt.Sprintf(enFmt, a...)
}

// Sprintf3 formats according to the active language's trilingual format string.
func Sprintf3(zhFmt, enFmt, jaFmt string, a ...any) string {
	return fmt.Sprintf(T3(zhFmt, enFmt, jaFmt), a...)
}

// Sprintf3For formats according to an explicit language code ("zh", "en", or "ja").
func Sprintf3For(lang, zhFmt, enFmt, jaFmt string, a ...any) string {
	return fmt.Sprintf(T3For(lang, zhFmt, enFmt, jaFmt), a...)
}

// Sprintf4 formats according to the active language's 4-language format string.
func Sprintf4(zhHansFmt, zhHantFmt, enFmt, jaFmt string, a ...any) string {
	return fmt.Sprintf(T4(zhHansFmt, zhHantFmt, enFmt, jaFmt), a...)
}

// Sprintf4For formats according to an explicit language code ("zh", "zh-Hant", "en", or "ja").
func Sprintf4For(lang, zhHansFmt, zhHantFmt, enFmt, jaFmt string, a ...any) string {
	return fmt.Sprintf(T4For(lang, zhHansFmt, zhHantFmt, enFmt, jaFmt), a...)
}

// Sprintf5 formats according to the active language's 5-language format string.
func Sprintf5(zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt string, a ...any) string {
	return fmt.Sprintf(T5(zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt), a...)
}

// Sprintf5For formats according to an explicit language code ("zh", "zh-Hant", "en", "ja", or "tr").
func Sprintf5For(lang, zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt string, a ...any) string {
	return fmt.Sprintf(T5For(lang, zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt), a...)
}

// Sprintf8 formats according to the active language's 8-language format string.
func Sprintf8(zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt, viFmt, koFmt, ptBRFmt string, a ...any) string {
	return fmt.Sprintf(T8(zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt, viFmt, koFmt, ptBRFmt), a...)
}

// Sprintf8For formats according to an explicit language code across all 8 supported UI languages.
func Sprintf8For(lang, zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt, viFmt, koFmt, ptBRFmt string, a ...any) string {
	return fmt.Sprintf(T8For(lang, zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt, viFmt, koFmt, ptBRFmt), a...)
}

// Sprintf11 formats according to the active language's 11-language format string.
func Sprintf11(zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt, viFmt, koFmt, ptBRFmt, ruFmt, esFmt, deFmt string, a ...any) string {
	return fmt.Sprintf(T11(zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt, viFmt, koFmt, ptBRFmt, ruFmt, esFmt, deFmt), a...)
}

// Sprintf11For formats according to an explicit language code across all 11 supported UI languages.
func Sprintf11For(lang, zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt, viFmt, koFmt, ptBRFmt, ruFmt, esFmt, deFmt string, a ...any) string {
	return fmt.Sprintf(T11For(lang, zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt, viFmt, koFmt, ptBRFmt, ruFmt, esFmt, deFmt), a...)
}

// Sprintf14 formats according to the active language's 14-language format string.
func Sprintf14(zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt, viFmt, koFmt, ptBRFmt, ruFmt, esFmt, deFmt, frFmt, idFmt, thFmt string, a ...any) string {
	return fmt.Sprintf(T14(zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt, viFmt, koFmt, ptBRFmt, ruFmt, esFmt, deFmt, frFmt, idFmt, thFmt), a...)
}

// Sprintf14For formats according to an explicit language code across all 14 supported UI languages.
func Sprintf14For(lang, zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt, viFmt, koFmt, ptBRFmt, ruFmt, esFmt, deFmt, frFmt, idFmt, thFmt string, a ...any) string {
	return fmt.Sprintf(T14For(lang, zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt, viFmt, koFmt, ptBRFmt, ruFmt, esFmt, deFmt, frFmt, idFmt, thFmt), a...)
}

// Sprintf16 formats according to the active language's 16-language format string.
func Sprintf16(zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt, viFmt, koFmt, ptBRFmt, ruFmt, esFmt, deFmt, frFmt, idFmt, thFmt, itFmt, plFmt string, a ...any) string {
	return fmt.Sprintf(T16(zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt, viFmt, koFmt, ptBRFmt, ruFmt, esFmt, deFmt, frFmt, idFmt, thFmt, itFmt, plFmt), a...)
}

// Sprintf16For formats according to an explicit language code across all 16 supported UI languages.
func Sprintf16For(lang, zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt, viFmt, koFmt, ptBRFmt, ruFmt, esFmt, deFmt, frFmt, idFmt, thFmt, itFmt, plFmt string, a ...any) string {
	return fmt.Sprintf(T16For(lang, zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt, viFmt, koFmt, ptBRFmt, ruFmt, esFmt, deFmt, frFmt, idFmt, thFmt, itFmt, plFmt), a...)
}

// Sprintf17 formats according to the active language's 17-language format string.
func Sprintf17(zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt, viFmt, koFmt, ptBRFmt, ruFmt, esFmt, deFmt, frFmt, idFmt, thFmt, itFmt, plFmt, arFmt string, a ...any) string {
	return fmt.Sprintf(T17(zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt, viFmt, koFmt, ptBRFmt, ruFmt, esFmt, deFmt, frFmt, idFmt, thFmt, itFmt, plFmt, arFmt), a...)
}

// Sprintf17For formats according to an explicit language code across all 17 supported UI languages.
func Sprintf17For(lang, zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt, viFmt, koFmt, ptBRFmt, ruFmt, esFmt, deFmt, frFmt, idFmt, thFmt, itFmt, plFmt, arFmt string, a ...any) string {
	return fmt.Sprintf(T17For(lang, zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt, viFmt, koFmt, ptBRFmt, ruFmt, esFmt, deFmt, frFmt, idFmt, thFmt, itFmt, plFmt, arFmt), a...)
}

// Sprintf20 formats according to the active language's 20-language format string.
func Sprintf20(zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt, viFmt, koFmt, ptBRFmt, ruFmt, esFmt, deFmt, frFmt, idFmt, thFmt, itFmt, plFmt, arFmt, ukFmt, heFmt, msFmt string, a ...any) string {
	return fmt.Sprintf(T20(zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt, viFmt, koFmt, ptBRFmt, ruFmt, esFmt, deFmt, frFmt, idFmt, thFmt, itFmt, plFmt, arFmt, ukFmt, heFmt, msFmt), a...)
}

// Sprintf20For formats according to an explicit language code across all 20 supported UI languages.
func Sprintf20For(lang, zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt, viFmt, koFmt, ptBRFmt, ruFmt, esFmt, deFmt, frFmt, idFmt, thFmt, itFmt, plFmt, arFmt, ukFmt, heFmt, msFmt string, a ...any) string {
	return fmt.Sprintf(T20For(lang, zhHansFmt, zhHantFmt, enFmt, jaFmt, trFmt, viFmt, koFmt, ptBRFmt, ruFmt, esFmt, deFmt, frFmt, idFmt, thFmt, itFmt, plFmt, arFmt, ukFmt, heFmt, msFmt), a...)
}

// NormalizeLang normalizes a locale string (e.g. "ja_JP.UTF-8", "zh-CN", "zh-TW", "zh-Hant", "tr_TR.UTF-8", "ru_RU.UTF-8", "es-MX", "de-DE", "fr-FR", "id-ID", "in-ID", "th-TH", "it-IT", "pl-PL", "ar-SA", "uk-UA", "he-IL", "iw-IL", "ms-MY", "en_US")
// into "zh", "zh-Hant", "en", "ja", "tr", "vi", "ko", "pt-BR", "ru", "es", "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms", or "".
func NormalizeLang(s string) string {
	return normalizeLang(s)
}

func normalizeLang(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if idx := strings.IndexAny(s, ".@"); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	if s == "" {
		return ""
	}
	norm := strings.ReplaceAll(s, "_", "-")
	switch norm {
	case "hant", "traditional", "traditional-chinese", "traditional chinese", "zh-traditional", "cht", "zh-cht":
		return LangZhHant
	case "hans", "simplified", "simplified-chinese", "simplified chinese", "zh-simplified", "chs", "zh-chs", "cn", "chinese":
		return LangZh
	case "jp", "jpn", "japanese":
		return LangJa
	case "turkish", "türkçe", "turkce":
		return LangTr
	case "vn", "vie", "vietnamese", "tiếng việt", "tieng viet", "tieng-viet":
		return LangVi
	case "kr", "kor", "korean", "한국어":
		return LangKo
	case "portuguese", "português", "portugues", "pt-br", "ptbr", "brazilian-portuguese":
		return LangPtBR
	case "rus", "russian", "русский":
		return LangRu
	case "spa", "spanish", "español", "espanol", "castellano":
		return LangEs
	case "deu", "ger", "german", "deutsch":
		return LangDe
	case "fra", "fre", "french", "français", "francais":
		return LangFr
	case "ind", "indonesian", "bahasa-indonesia", "bahasa indonesia":
		return LangId
	case "tha", "thai", "ไทย", "ภาษาไทย":
		return LangTh
	case "ita", "italian", "italiano":
		return LangIt
	case "pol", "polish", "polski":
		return LangPl
	case "ara", "arabic", "العربية":
		return LangAr
	case "ukr", "ukrainian", "українська":
		return LangUk
	case "heb", "hebrew", "עברית":
		return LangHe
	case "msa", "may", "zsm", "malay", "melayu", "bahasa-melayu", "bahasa melayu", "bahasa-malaysia", "bahasa malaysia":
		return LangMs
	case "english":
		return LangEn
	}
	if norm == "zh" || strings.HasPrefix(norm, "zh-") {
		parts := strings.Split(norm, "-")
		hasHans := false
		hasHant := false
		hasTradRegion := false
		for _, p := range parts[1:] {
			switch p {
			case "hant", "cht", "traditional":
				hasHant = true
			case "hans", "chs", "simplified":
				hasHans = true
			case "tw", "hk", "mo":
				hasTradRegion = true
			}
		}
		if hasHant || (!hasHans && hasTradRegion) {
			return LangZhHant
		}
		return LangZh
	}
	switch {
	case norm == "ja" || strings.HasPrefix(norm, "ja-"):
		return LangJa
	case norm == "tr" || strings.HasPrefix(norm, "tr-"):
		return LangTr
	case norm == "vi" || strings.HasPrefix(norm, "vi-"):
		return LangVi
	case norm == "ko" || strings.HasPrefix(norm, "ko-"):
		return LangKo
	case norm == "pt" || strings.HasPrefix(norm, "pt-"):
		return LangPtBR
	case norm == "ru" || strings.HasPrefix(norm, "ru-"):
		return LangRu
	case norm == "es" || strings.HasPrefix(norm, "es-"):
		return LangEs
	case norm == "de" || strings.HasPrefix(norm, "de-"):
		return LangDe
	case norm == "fr" || strings.HasPrefix(norm, "fr-"):
		return LangFr
	case norm == "id" || strings.HasPrefix(norm, "id-") || norm == "in" || strings.HasPrefix(norm, "in-"):
		return LangId
	case norm == "th" || strings.HasPrefix(norm, "th-"):
		return LangTh
	case norm == "it" || strings.HasPrefix(norm, "it-"):
		return LangIt
	case norm == "pl" || strings.HasPrefix(norm, "pl-"):
		return LangPl
	case norm == "ar" || strings.HasPrefix(norm, "ar-"):
		return LangAr
	case norm == "uk" || strings.HasPrefix(norm, "uk-"):
		return LangUk
	case norm == "he" || strings.HasPrefix(norm, "he-") || norm == "iw" || strings.HasPrefix(norm, "iw-"):
		return LangHe
	case norm == "ms" || strings.HasPrefix(norm, "ms-"):
		return LangMs
	case norm == "en" || strings.HasPrefix(norm, "en-"):
		return LangEn
	default:
		return ""
	}
}

// windowsLangIDToLang maps a Windows LANGID (from GetUserDefaultUILanguage) to a supported UI language.
func windowsLangIDToLang(langID uint16) string {
	primaryLangID := langID & 0x03FF
	subLangID := langID >> 10
	// 0x01 = LANG_ARABIC, 0x04 = LANG_CHINESE, 0x07 = LANG_GERMAN, 0x0A = LANG_SPANISH, 0x0C = LANG_FRENCH,
	// 0x0D = LANG_HEBREW, 0x10 = LANG_ITALIAN, 0x11 = LANG_JAPANESE, 0x12 = LANG_KOREAN, 0x15 = LANG_POLISH,
	// 0x16 = LANG_PORTUGUESE, 0x19 = LANG_RUSSIAN, 0x1E = LANG_THAI, 0x1F = LANG_TURKISH,
	// 0x21 = LANG_INDONESIAN, 0x22 = LANG_UKRAINIAN, 0x2A = LANG_VIETNAMESE, 0x3E = LANG_MALAY in Windows WinNls.h
	switch primaryLangID {
	case 0x01:
		return LangAr
	case 0x04:
		// SUBLANG_CHINESE_TRADITIONAL (0x01 / 0x0404 TW),
		// SUBLANG_CHINESE_HONGKONG (0x03 / 0x0C04 HK),
		// SUBLANG_CHINESE_MACAU (0x05 / 0x1404 MO),
		// zh-Hant neutral (0x1F / 0x7C04)
		switch subLangID {
		case 0x01, 0x03, 0x05, 0x1F:
			return LangZhHant
		default:
			return LangZh
		}
	case 0x07:
		return LangDe
	case 0x0A:
		return LangEs
	case 0x0C:
		return LangFr
	case 0x0D:
		return LangHe
	case 0x10:
		return LangIt
	case 0x11:
		return LangJa
	case 0x12:
		return LangKo
	case 0x15:
		return LangPl
	case 0x16:
		return LangPtBR
	case 0x19:
		return LangRu
	case 0x1E:
		return LangTh
	case 0x1F:
		return LangTr
	case 0x21:
		return LangId
	case 0x22:
		return LangUk
	case 0x2A:
		return LangVi
	case 0x3E:
		return LangMs
	default:
		return LangEn
	}
}

func isEncodingOnlyLocale(lower string) bool {
	return lower == "" || lower == "utf-8" || lower == "utf8"
}

func isNeutralPosixLocale(lower string) bool {
	return lower == "c" || lower == "posix" ||
		strings.HasPrefix(lower, "c.") || strings.HasPrefix(lower, "posix.")
}

// CleanLocaleTag normalizes a raw OS or HTTP locale tag (e.g. "fr_FR.UTF-8", "zh_Hant_TW", "ko-kr")
// into a clean BCP-47 tag (e.g. "fr-FR", "zh-Hant-TW", "ko-KR"), returning "" for neutral/placeholder values.
func CleanLocaleTag(raw string) string {
	return cleanNativeLocaleTag(raw)
}

func isASCIIAlpha(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
			return false
		}
	}
	return true
}

func isASCIIAlphaNum(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
			return false
		}
	}
	return true
}

func cleanNativeLocaleTag(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if idx := strings.IndexAny(s, ".@"); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	if s == "" {
		return ""
	}
	lower := strings.ToLower(s)
	if lower == "auto" || lower == "system" || lower == "*" || isEncodingOnlyLocale(lower) || isNeutralPosixLocale(lower) {
		return ""
	}
	s = strings.ReplaceAll(s, "_", "-")
	parts := strings.Split(s, "-")
	var cleaned []string
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return ""
		}
		if len(cleaned) == 0 {
			// Primary BCP-47 language subtag: strictly 2..8 ASCII letters.
			if len(part) < 2 || len(part) > 8 || !isASCIIAlpha(part) {
				return ""
			}
			primary := strings.ToLower(part)
			// Canonicalize deprecated ISO 639-1 subtags ("in" -> "id", "iw" -> "he", e.g. Android/Java "in-ID", "iw-IL").
			if primary == "in" {
				primary = LangId
			} else if primary == "iw" {
				primary = LangHe
			}
			cleaned = append(cleaned, primary)
			continue
		}
		// Subsequent BCP-47 subtags: strictly 1..8 ASCII alphanumerics.
		if len(part) < 1 || len(part) > 8 || !isASCIIAlphaNum(part) {
			return ""
		}
		switch {
		case len(part) == 4 && isASCIIAlpha(part):
			// BCP-47 script subtag (e.g. Hans, Hant, Latn)
			cleaned = append(cleaned, strings.ToUpper(part[:1])+strings.ToLower(part[1:]))
		case len(part) == 2 && isASCIIAlpha(part):
			// ISO 3166-1 alpha-2 region subtag (e.g. FR, KR, CN, TW, US, JP, BR)
			cleaned = append(cleaned, strings.ToUpper(part))
		default:
			cleaned = append(cleaned, strings.ToLower(part))
		}
	}
	if len(cleaned) == 0 {
		return ""
	}
	out := strings.Join(cleaned, "-")
	if len(out) > 32 {
		return ""
	}
	return out
}

// ResolveHTTPLang resolves the effective UI language for an HTTP/SSE/WS request according to:
// 1. Explicit X-Mgy-Lang header
// 2. Explicit ?lang= query parameter
// 3. Explicit mgy_lang cookie
// 4. Accept-Language header (quality-weighted, first supported locale)
// 5. Gateway active default language (GetLang())
func ResolveHTTPLang(headerX, queryLang, cookieLang, acceptLang string) string {
	for _, raw := range []string{headerX, queryLang} {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		if strings.EqualFold(v, "auto") || strings.EqualFold(v, "system") {
			if best := ParseAcceptLanguage(acceptLang); best != "" {
				return best
			}
			return GetLang()
		}
		if norm := normalizeLang(v); norm != "" {
			return norm
		}
		return LangEn
	}
	if v := strings.TrimSpace(cookieLang); v != "" && !strings.EqualFold(v, "auto") && !strings.EqualFold(v, "system") {
		if norm := normalizeLang(v); norm != "" {
			return norm
		}
		return LangEn
	}
	if best := ParseAcceptLanguage(acceptLang); best != "" {
		return best
	}
	return GetLang()
}

// ParseAcceptLanguage parses an HTTP Accept-Language header (respecting q-values) and returns
// the highest-priority supported UI locale, or "" when none match.
func ParseAcceptLanguage(header string) string {
	header = strings.TrimSpace(header)
	if header == "" {
		return ""
	}
	bestLang := ""
	bestQ := -1.0
	for _, item := range strings.Split(header, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		tag := item
		q := 1.0
		if semi := strings.IndexByte(item, ';'); semi >= 0 {
			tag = strings.TrimSpace(item[:semi])
			params := item[semi+1:]
			for _, p := range strings.Split(params, ";") {
				p = strings.TrimSpace(p)
				if strings.HasPrefix(strings.ToLower(p), "q=") {
					valStr := strings.TrimSpace(p[2:])
					if parsed, ok := parseQualityValue(valStr); ok {
						q = parsed
					} else {
						q = 0
					}
				}
			}
		}
		if q <= 0 || tag == "*" {
			continue
		}
		norm := normalizeLang(tag)
		if norm == "" {
			continue
		}
		if q > bestQ {
			bestQ = q
			bestLang = norm
		}
	}
	return bestLang
}

func parseQualityValue(s string) (float64, bool) {
	if s == "" || len(s) > 8 {
		return 0, false
	}
	var intPart, fracPart float64
	fracDiv := 1.0
	seenDot := false
	seenDigit := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '.' {
			if seenDot {
				return 0, false
			}
			seenDot = true
			continue
		}
		if c < '0' || c > '9' {
			return 0, false
		}
		seenDigit = true
		d := float64(c - '0')
		if !seenDot {
			intPart = intPart*10 + d
		} else {
			fracDiv *= 10
			fracPart += d / fracDiv
		}
	}
	if !seenDigit {
		return 0, false
	}
	val := intPart + fracPart
	if val < 0 || val > 1 {
		return 0, false
	}
	return val, true
}

// detectEnvNativeLocale inspects standard POSIX locale environment variables in GNU gettext
// priority order: LC_ALL -> LC_MESSAGES -> LANGUAGE -> LANG (ignoring LANGUAGE when LC_ALL
// or LC_MESSAGES is explicitly set to C/POSIX, per gettext spec) and preserves the raw BCP-47
// locale tag (e.g. "fr-FR", "ko-KR", "zh-TW", "ja-JP", "en-US").
func detectEnvNativeLocale() (nativeTag string, sawPosixFallback bool) {
	// 1. LC_ALL overrides everything (including LANGUAGE).
	if raw := strings.TrimSpace(os.Getenv("LC_ALL")); raw != "" {
		lower := strings.ToLower(raw)
		if !isEncodingOnlyLocale(lower) {
			if isNeutralPosixLocale(lower) {
				return "", true
			}
			if tag := cleanNativeLocaleTag(raw); tag != "" {
				return tag, false
			}
		}
	}

	// 2. LC_MESSAGES overrides LANGUAGE and LANG.
	if raw := strings.TrimSpace(os.Getenv("LC_MESSAGES")); raw != "" {
		lower := strings.ToLower(raw)
		if !isEncodingOnlyLocale(lower) {
			if isNeutralPosixLocale(lower) {
				return "", true
			}
			if tag := cleanNativeLocaleTag(raw); tag != "" {
				return tag, false
			}
		}
	}

	// 3. LANGUAGE (GNU gettext colon-separated preference list) outranks LANG.
	if raw := strings.TrimSpace(os.Getenv("LANGUAGE")); raw != "" {
		for _, part := range strings.Split(raw, ":") {
			lower := strings.ToLower(strings.TrimSpace(part))
			if isEncodingOnlyLocale(lower) {
				continue
			}
			if isNeutralPosixLocale(lower) {
				sawPosixFallback = true
				continue
			}
			if tag := cleanNativeLocaleTag(part); tag != "" {
				return tag, false
			}
		}
	}

	// 4. LANG fallback.
	if raw := strings.TrimSpace(os.Getenv("LANG")); raw != "" {
		for _, part := range strings.Split(raw, ":") {
			lower := strings.ToLower(strings.TrimSpace(part))
			if isEncodingOnlyLocale(lower) {
				continue
			}
			if isNeutralPosixLocale(lower) {
				sawPosixFallback = true
				continue
			}
			if tag := cleanNativeLocaleTag(part); tag != "" {
				return tag, false
			}
		}
	}

	return "", sawPosixFallback
}

// detectEnvLocale inspects standard POSIX locale environment variables in GNU gettext priority
// order: LC_ALL -> LC_MESSAGES -> LANGUAGE -> LANG.
// For colon-separated LANGUAGE preference lists (e.g. "nl:de:en"), it scans entries in order
// and selects the first supported UI locale before falling back to English.
// Neutral encoding/POSIX placeholders (UTF-8, C, POSIX, C.UTF-8) do not short-circuit before
// OS-native UI language APIs (e.g. macOS AppleLanguages, Windows GetUserPreferredUILanguages),
// except that an explicit LC_ALL=C/POSIX disables LANGUAGE per GNU gettext.
func detectEnvLocale() (lang string, sawPosixFallback bool) {
	// 1. LC_ALL
	if raw := strings.TrimSpace(os.Getenv("LC_ALL")); raw != "" {
		lower := strings.ToLower(raw)
		if !isEncodingOnlyLocale(lower) {
			if isNeutralPosixLocale(lower) {
				return "", true
			}
			if tag := cleanNativeLocaleTag(raw); tag != "" {
				if norm := normalizeLang(tag); norm != "" {
					return norm, false
				}
				return LangEn, false
			}
		}
	}

	// 2. LC_MESSAGES
	if raw := strings.TrimSpace(os.Getenv("LC_MESSAGES")); raw != "" {
		lower := strings.ToLower(raw)
		if !isEncodingOnlyLocale(lower) {
			if isNeutralPosixLocale(lower) {
				return "", true
			}
			if tag := cleanNativeLocaleTag(raw); tag != "" {
				if norm := normalizeLang(tag); norm != "" {
					return norm, false
				}
				return LangEn, false
			}
		}
	}

	// 3. LANGUAGE (GNU gettext preference list: scan for first supported UI locale)
	if raw := strings.TrimSpace(os.Getenv("LANGUAGE")); raw != "" {
		sawExplicitUnsupported := false
		for _, part := range strings.Split(raw, ":") {
			lower := strings.ToLower(strings.TrimSpace(part))
			if isEncodingOnlyLocale(lower) {
				continue
			}
			if isNeutralPosixLocale(lower) {
				sawPosixFallback = true
				continue
			}
			if tag := cleanNativeLocaleTag(part); tag != "" {
				if norm := normalizeLang(tag); norm != "" {
					return norm, false
				}
				sawExplicitUnsupported = true
			}
		}
		if sawExplicitUnsupported {
			return LangEn, false
		}
	}

	// 4. LANG
	if raw := strings.TrimSpace(os.Getenv("LANG")); raw != "" {
		for _, part := range strings.Split(raw, ":") {
			lower := strings.ToLower(strings.TrimSpace(part))
			if isEncodingOnlyLocale(lower) {
				continue
			}
			if isNeutralPosixLocale(lower) {
				sawPosixFallback = true
				continue
			}
			if tag := cleanNativeLocaleTag(part); tag != "" {
				if norm := normalizeLang(tag); norm != "" {
					return norm, false
				}
				return LangEn, false
			}
		}
	}

	return "", sawPosixFallback
}
