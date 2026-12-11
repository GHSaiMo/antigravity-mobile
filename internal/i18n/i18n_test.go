package i18n

import (
	"testing"
)

func TestI18nBasic(t *testing.T) {
	SetLang("zh")
	if !IsZh() || IsEn() {
		t.Fatalf("expected zh, got %s", GetLang())
	}
	if got := T("你好", "Hello"); got != "你好" {
		t.Fatalf("expected '你好', got '%s'", got)
	}
	if got := Sprintf("端口: %d", "Port: %d", 58900); got != "端口: 58900" {
		t.Fatalf("unexpected formatted string: %s", got)
	}

	SetLang("en")
	if !IsEn() || IsZh() || IsJa() {
		t.Fatalf("expected en, got %s", GetLang())
	}
	if got := T("你好", "Hello"); got != "Hello" {
		t.Fatalf("expected 'Hello', got '%s'", got)
	}
	if got := Sprintf("端口: %d", "Port: %d", 58900); got != "Port: 58900" {
		t.Fatalf("unexpected formatted string: %s", got)
	}

	SetLang("ja")
	t.Cleanup(func() { SetLang("zh") })
	if !IsJa() || IsZh() || IsEn() {
		t.Fatalf("expected ja, got %s", GetLang())
	}
	if got := T3("你好", "Hello", "こんにちは"); got != "こんにちは" {
		t.Fatalf("expected 'こんにちは', got '%s'", got)
	}
	if got := Sprintf3("端口: %d", "Port: %d", "ポート: %d", 58900); got != "ポート: 58900" {
		t.Fatalf("unexpected ja formatted string: %s", got)
	}
	// T(zh, en) keeps English fallback when Japanese is active
	if got := T("你好", "Hello"); got != "Hello" {
		t.Fatalf("expected English fallback for T() under ja, got '%s'", got)
	}
}

func TestI18nInitOverride(t *testing.T) {
	t.Cleanup(func() { SetLang("zh") })
	Init("en")
	if !IsEn() {
		t.Fatalf("expected en from override, got %s", GetLang())
	}

	Init("ja-JP")
	if !IsJa() {
		t.Fatalf("expected ja from override, got %s", GetLang())
	}

	Init("zh-CN")
	if !IsZh() {
		t.Fatalf("expected zh from override, got %s", GetLang())
	}
}

func TestI18nEnvOverride(t *testing.T) {
	t.Cleanup(func() { SetLang("zh") })
	t.Setenv("MGY_LANG", "en")
	Init("")
	if !IsEn() {
		t.Fatalf("expected en from MGY_LANG, got %s", GetLang())
	}

	t.Setenv("MGY_LANG", "ja")
	Init("")
	if !IsJa() {
		t.Fatalf("expected ja from MGY_LANG, got %s", GetLang())
	}

	t.Setenv("MGY_LANG", "zh")
	Init("")
	if !IsZh() {
		t.Fatalf("expected zh from MGY_LANG, got %s", GetLang())
	}
}

func TestDetectSystemLanguagePosixLocales(t *testing.T) {
	t.Cleanup(func() { SetLang("zh") })
	t.Setenv("MGY_LANG", "")
	t.Setenv("MULTIGRAVITY_LANG", "")
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANGUAGE", "")

	t.Setenv("LANG", "ja_JP.UTF-8")
	Init("")
	if !IsJa() {
		t.Fatalf("expected ja from LANG=ja_JP.UTF-8, got %s", GetLang())
	}

	t.Setenv("LANG", "en_US.UTF-8")
	Init("")
	if !IsEn() {
		t.Fatalf("expected en from LANG=en_US.UTF-8, got %s", GetLang())
	}

	t.Setenv("LANG", "zh_CN.UTF-8")
	Init("")
	if !IsZh() {
		t.Fatalf("expected zh from LANG=zh_CN.UTF-8, got %s", GetLang())
	}
}

func TestEnglishFirstFallbackPolicy(t *testing.T) {
	t.Cleanup(func() { SetLang(LangEn) })

	// 1. Explicit unsupported locale override or env resolves to en even if system locale is Chinese.
	t.Setenv("LANG", "zh_CN.UTF-8")
	t.Setenv("MGY_LANG", "")
	t.Setenv("MULTIGRAVITY_LANG", "")
	Init("nl-NL")
	if !IsEn() {
		t.Fatalf("expected en for Init(nl-NL), got %s", GetLang())
	}

	t.Setenv("MGY_LANG", "sv-SE")
	Init("")
	if !IsEn() {
		t.Fatalf("expected en for MGY_LANG=sv-SE, got %s", GetLang())
	}

	// 2. ResolveLang maps any explicit unsupported locale to en even when gateway activeLang is zh.
	SetLang(LangZh)
	for _, raw := range []string{"sv-SE", "sv", "nl-NL", "en-GB"} {
		if got := ResolveLang(raw); got != LangEn {
			t.Fatalf("ResolveLang(%q) under zh host = %q, want en", raw, got)
		}
	}
	if got := ResolveLang(""); got != LangZh {
		t.Fatalf("ResolveLang(\"\") under zh host = %q, want zh", got)
	}
	SetLang(LangEn)
	if got := ResolveLang(""); got != LangEn {
		t.Fatalf("ResolveLang(\"\") under en host = %q, want en", got)
	}

	// 3. Missing Japanese copy in T3/T3For falls back to English, never Chinese.
	SetLang(LangJa)
	if got := T3("中文", "English", ""); got != "English" {
		t.Fatalf("T3 missing ja = %q, want English", got)
	}
	if got := T3For("ja", "中文", "English", ""); got != "English" {
		t.Fatalf("T3For(ja) missing ja = %q, want English", got)
	}
	if got := T3For("ko", "中文", "English", "日本語"); got != "English" {
		t.Fatalf("T3For(ko) = %q, want English", got)
	}
}

func TestGetNativeLocale_PreservesNonZhJaEnWhileUIFallsBackToEn(t *testing.T) {
	t.Cleanup(func() { SetLang(LangEn) })
	t.Setenv("MGY_LANG", "")
	t.Setenv("MULTIGRAVITY_LANG", "")
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANGUAGE", "")

	Init("fr-FR")
	if gotUI, gotNative := GetLang(), GetNativeLocale(); gotUI != LangFr || gotNative != "fr-FR" {
		t.Fatalf("Init(fr-FR): ui=%q native=%q, want fr / fr-FR", gotUI, gotNative)
	}

	Init("nl-NL")
	if gotUI, gotNative := GetLang(), GetNativeLocale(); gotUI != LangEn || gotNative != "nl-NL" {
		t.Fatalf("Init(nl-NL): ui=%q native=%q, want en / nl-NL", gotUI, gotNative)
	}

	t.Setenv("MGY_LANG", "es_MX.UTF-8")
	Init("")
	if gotUI, gotNative := GetLang(), GetNativeLocale(); gotUI != LangEs || gotNative != "es-MX" {
		t.Fatalf("MGY_LANG=es_MX.UTF-8: ui=%q native=%q, want es / es-MX", gotUI, gotNative)
	}

	t.Setenv("MGY_LANG", "it_IT.UTF-8")
	Init("")
	if gotUI, gotNative := GetLang(), GetNativeLocale(); gotUI != LangIt || gotNative != "it-IT" {
		t.Fatalf("MGY_LANG=it_IT.UTF-8: ui=%q native=%q, want it / it-IT", gotUI, gotNative)
	}

	t.Setenv("MGY_LANG", "")
	t.Setenv("LANG", "zh_TW.UTF-8")
	Init("")
	if gotUI, gotNative := GetLang(), GetNativeLocale(); gotUI != LangZhHant || gotNative != "zh-TW" {
		t.Fatalf("LANG=zh_TW.UTF-8: ui=%q native=%q, want zh-Hant / zh-TW", gotUI, gotNative)
	}

	t.Setenv("LANG", "zh_HK.UTF-8")
	Init("")
	if gotUI, gotNative := GetLang(), GetNativeLocale(); gotUI != LangZhHant || gotNative != "zh-HK" {
		t.Fatalf("LANG=zh_HK.UTF-8: ui=%q native=%q, want zh-Hant / zh-HK", gotUI, gotNative)
	}

	t.Setenv("LANG", "ja_JP.UTF-8")
	Init("")
	if gotUI, gotNative := GetLang(), GetNativeLocale(); gotUI != LangJa || gotNative != "ja-JP" {
		t.Fatalf("LANG=ja_JP.UTF-8: ui=%q native=%q, want ja / ja-JP", gotUI, gotNative)
	}

	t.Setenv("LANG", "de_DE.UTF-8")
	Init("")
	if gotUI, gotNative := GetLang(), GetNativeLocale(); gotUI != LangDe || gotNative != "de-DE" {
		t.Fatalf("LANG=de_DE.UTF-8: ui=%q native=%q, want de / de-DE", gotUI, gotNative)
	}

	t.Setenv("LANG", "pl_PL.UTF-8")
	Init("")
	if gotUI, gotNative := GetLang(), GetNativeLocale(); gotUI != LangPl || gotNative != "pl-PL" {
		t.Fatalf("LANG=pl_PL.UTF-8: ui=%q native=%q, want pl / pl-PL", gotUI, gotNative)
	}

	t.Setenv("LANG", "ar_SA.UTF-8")
	Init("")
	if gotUI, gotNative := GetLang(), GetNativeLocale(); gotUI != LangAr || gotNative != "ar-SA" {
		t.Fatalf("LANG=ar_SA.UTF-8: ui=%q native=%q, want ar / ar-SA", gotUI, gotNative)
	}

	t.Setenv("LANG", "uk_UA.UTF-8")
	Init("")
	if gotUI, gotNative := GetLang(), GetNativeLocale(); gotUI != LangUk || gotNative != "uk-UA" {
		t.Fatalf("LANG=uk_UA.UTF-8: ui=%q native=%q, want uk / uk-UA", gotUI, gotNative)
	}

	t.Setenv("LANG", "he_IL.UTF-8")
	Init("")
	if gotUI, gotNative := GetLang(), GetNativeLocale(); gotUI != LangHe || gotNative != "he-IL" {
		t.Fatalf("LANG=he_IL.UTF-8: ui=%q native=%q, want he / he-IL", gotUI, gotNative)
	}

	t.Setenv("LANG", "iw_IL.UTF-8")
	Init("")
	if gotUI, gotNative := GetLang(), GetNativeLocale(); gotUI != LangHe || gotNative != "he-IL" {
		t.Fatalf("LANG=iw_IL.UTF-8: ui=%q native=%q, want he / he-IL", gotUI, gotNative)
	}

	t.Setenv("LANG", "ms_MY.UTF-8")
	Init("")
	if gotUI, gotNative := GetLang(), GetNativeLocale(); gotUI != LangMs || gotNative != "ms-MY" {
		t.Fatalf("LANG=ms_MY.UTF-8: ui=%q native=%q, want ms / ms-MY", gotUI, gotNative)
	}

	t.Setenv("LANG", "sv_SE.UTF-8")
	Init("")
	if gotUI, gotNative := GetLang(), GetNativeLocale(); gotUI != LangEn || gotNative != "sv-SE" {
		t.Fatalf("LANG=sv_SE.UTF-8: ui=%q native=%q, want en / sv-SE", gotUI, gotNative)
	}

	for _, tc := range []struct {
		in   string
		want string
	}{
		{"fr_fr.UTF-8", "fr-FR"},
		{"in_ID.UTF-8", "id-ID"},
		{"in", "id"},
		{"iw_IL.UTF-8", "he-IL"},
		{"iw", "he"},
		{"uk_UA.UTF-8", "uk-UA"},
		{"ms_MY.UTF-8", "ms-MY"},
		{"zh_hans_cn", "zh-Hans-CN"},
		{"zh_HANT_tw.UTF-8", "zh-Hant-TW"},
		{"C.UTF-8", ""},
		{"POSIX", ""},
		{"auto", ""},
		{"system", ""},
	} {
		if got := CleanLocaleTag(tc.in); got != tc.want {
			t.Errorf("CleanLocaleTag(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestTraditionalChineseWireContract(t *testing.T) {
	t.Cleanup(func() { SetLang(LangEn) })

	zhHantCases := []string{
		"zh-Hant", "zh-hant", "zh_Hant", "zh-Hant-TW", "zh_Hant_TW.UTF-8",
		"zh-Hant-HK", "zh-Hant-MO", "zh-TW", "zh-tw", "zh_tw", "zh_TW.UTF-8",
		"zh-HK", "zh-hk", "zh_hk", "zh_HK.UTF-8", "zh-MO", "zh-mo", "zh_mo",
		"hant", "Hant", "traditional", "Traditional", "zh-traditional", "cht", "zh-cht",
	}
	for _, raw := range zhHantCases {
		if got := NormalizeLang(raw); got != LangZhHant {
			t.Errorf("NormalizeLang(%q) = %q, want %q", raw, got, LangZhHant)
		}
		if got := ResolveLang(raw); got != LangZhHant {
			t.Errorf("ResolveLang(%q) = %q, want %q", raw, got, LangZhHant)
		}
	}

	zhHansCases := []string{
		"zh", "zh-Hans", "zh-hans", "zh-Hans-CN", "zh-Hans-HK", "zh-CN", "zh_CN.UTF-8",
		"zh-SG", "zh_SG", "hans", "cn", "chinese", "simplified", "chs",
	}
	for _, raw := range zhHansCases {
		if got := NormalizeLang(raw); got != LangZh {
			t.Errorf("NormalizeLang(%q) = %q, want %q", raw, got, LangZh)
		}
	}

	// Bare "tw" (ISO 639-1 Twi) must NOT match Traditional Chinese.
	if got := NormalizeLang("tw"); got != "" {
		t.Errorf("NormalizeLang(\"tw\") = %q, want empty", got)
	}
	if got := ResolveLang("tw"); got != LangEn {
		t.Errorf("ResolveLang(\"tw\") = %q, want %q", got, LangEn)
	}

	SetLang(LangZhHant)
	if !IsZhHant() || IsZh() || IsEn() || IsJa() {
		t.Fatalf("expected IsZhHant only, got lang=%q", GetLang())
	}
	if got := T4("设置", "設定", "Settings", "設定"); got != "設定" {
		t.Fatalf("T4(zh-Hant) = %q, want 設定", got)
	}
	if got := Sprintf4("端口 %d", "連接埠 %d", "Port %d", "ポート %d", 58900); got != "連接埠 58900" {
		t.Fatalf("Sprintf4(zh-Hant) = %q, want 連接埠 58900", got)
	}
	// Missing zh-Hant string falls back to English, never Simplified Chinese.
	if got := T4For("zh-TW", "简体", "", "English", "日本語"); got != "English" {
		t.Fatalf("T4For(zh-TW) empty zhHant = %q, want English", got)
	}

	// Windows LANGID mapping distinguishes zh-Hant (TW/HK/MO/Hant neutral) from zh-Hans (CN/SG).
	winCases := []struct {
		id   uint16
		want string
	}{
		{0x0404, LangZhHant}, // zh-TW
		{0x0C04, LangZhHant}, // zh-HK
		{0x1404, LangZhHant}, // zh-MO
		{0x7C04, LangZhHant}, // zh-Hant neutral
		{0x0804, LangZh},     // zh-CN
		{0x1004, LangZh},     // zh-SG
		{0x0004, LangZh},     // zh-Hans neutral
		{0x0407, LangDe},     // de-DE
		{0x0807, LangDe},     // de-CH -> de
		{0x0C07, LangDe},     // de-AT -> de
		{0x040A, LangEs},     // es-ES
		{0x080A, LangEs},     // es-MX -> es
		{0x0411, LangJa},     // ja-JP
		{0x0412, LangKo},     // ko-KR
		{0x0416, LangPtBR},   // pt-BR
		{0x0816, LangPtBR},   // pt-PT -> pt-BR
		{0x0419, LangRu},     // ru-RU
		{0x041F, LangTr},     // tr-TR
		{0x001F, LangTr},     // tr neutral
		{0x042A, LangVi},     // vi-VN
		{0x0409, LangEn},     // en-US
		{0x040C, LangFr},     // fr-FR
		{0x0C0C, LangFr},     // fr-CA -> fr
		{0x0421, LangId},     // id-ID
		{0x041E, LangTh},     // th-TH
		{0x0410, LangIt},     // it-IT
		{0x0810, LangIt},     // it-CH -> it
		{0x0415, LangPl},     // pl-PL
		{0x0401, LangAr},     // ar-SA
		{0x0C01, LangAr},     // ar-EG
		{0x3801, LangAr},     // ar-AE
		{0x0001, LangAr},     // ar neutral
		{0x0422, LangUk},     // uk-UA
		{0x0022, LangUk},     // uk neutral
		{0x040D, LangHe},     // he-IL
		{0x000D, LangHe},     // he neutral
		{0x043E, LangMs},     // ms-MY
		{0x083E, LangMs},     // ms-BN
		{0x003E, LangMs},     // ms neutral
		{0x0413, LangEn},     // nl-NL (unsupported -> en)
	}
	for _, tc := range winCases {
		if got := windowsLangIDToLang(tc.id); got != tc.want {
			t.Errorf("windowsLangIDToLang(0x%04X) = %q, want %q", tc.id, got, tc.want)
		}
	}
}

func TestTurkishWireContract(t *testing.T) {
	t.Cleanup(func() { SetLang(LangEn) })

	trCases := []string{
		"tr", "TR", "tr-TR", "tr-tr", "tr_TR", "tr_TR.UTF-8",
		"tr-CY", "tr-cy", "tr_CY.UTF-8", "tr-Latn-TR",
		"turkish", "Turkish", "TURKISH", "türkçe", "Türkçe", "TÜRKÇE", "turkce",
	}
	for _, raw := range trCases {
		if got := NormalizeLang(raw); got != LangTr {
			t.Errorf("NormalizeLang(%q) = %q, want %q", raw, got, LangTr)
		}
		if got := ResolveLang(raw); got != LangTr {
			t.Errorf("ResolveLang(%q) = %q, want %q", raw, got, LangTr)
		}
	}

	SetLang(LangTr)
	if !IsTr() || IsZh() || IsZhHant() || IsEn() || IsJa() {
		t.Fatalf("expected IsTr only, got lang=%q", GetLang())
	}

	// Backward compatibility: T, T3, T4, Sprintf, Sprintf3, Sprintf4 fall back to English under tr.
	if got := T("你好", "Hello"); got != "Hello" {
		t.Fatalf("T() under tr = %q, want Hello", got)
	}
	if got := T3("你好", "Hello", "こんにちは"); got != "Hello" {
		t.Fatalf("T3() under tr = %q, want Hello", got)
	}
	if got := T3For("tr", "你好", "Hello", "こんにちは"); got != "Hello" {
		t.Fatalf("T3For(tr) = %q, want Hello", got)
	}
	if got := T4("设置", "設定", "Settings", "設定"); got != "Settings" {
		t.Fatalf("T4() under tr = %q, want Settings", got)
	}
	if got := T4For("tr-TR", "设置", "設定", "Settings", "設定"); got != "Settings" {
		t.Fatalf("T4For(tr-TR) = %q, want Settings", got)
	}
	if got := Sprintf("端口 %d", "Port %d", 58900); got != "Port 58900" {
		t.Fatalf("Sprintf() under tr = %q, want Port 58900", got)
	}
	if got := Sprintf3("端口 %d", "Port %d", "ポート %d", 58900); got != "Port 58900" {
		t.Fatalf("Sprintf3() under tr = %q, want Port 58900", got)
	}
	if got := Sprintf4("端口 %d", "連接埠 %d", "Port %d", "ポート %d", 58900); got != "Port 58900" {
		t.Fatalf("Sprintf4() under tr = %q, want Port 58900", got)
	}

	// T5 / T5For / Sprintf5 / Sprintf5For across all 5 languages + empty/unsupported fallback.
	if got := T5("设置", "設定", "Settings", "設定", "Ayarlar"); got != "Ayarlar" {
		t.Fatalf("T5(tr) = %q, want Ayarlar", got)
	}
	if got := Sprintf5("端口 %d", "連接埠 %d", "Port %d", "ポート %d", "Port %d", 58900); got != "Port 58900" {
		t.Fatalf("Sprintf5(tr) = %q, want Port 58900", got)
	}
	if got := Sprintf5("共 %d 项", "共 %d 項", "%d items", "%d 件", "%d öğe", 7); got != "7 öğe" {
		t.Fatalf("Sprintf5(tr) = %q, want 7 öğe", got)
	}
	for _, tc := range []struct {
		lang string
		want string
	}{
		{"zh", "简体"},
		{"zh-CN", "简体"},
		{"zh-Hant", "繁體"},
		{"zh-TW", "繁體"},
		{"en", "English"},
		{"ja", "日本語"},
		{"ja-JP", "日本語"},
		{"tr", "Türkçe"},
		{"tr-TR", "Türkçe"},
		{"tr-CY", "Türkçe"},
		{"ko-KR", "English"},
		{"", "English"},
	} {
		if got := T5For(tc.lang, "简体", "繁體", "English", "日本語", "Türkçe"); got != tc.want {
			t.Errorf("T5For(%q) = %q, want %q", tc.lang, got, tc.want)
		}
		if got := Sprintf5For(tc.lang, "简体:%d", "繁體:%d", "English:%d", "日本語:%d", "Türkçe:%d", 3); got != tc.want+":3" {
			t.Errorf("Sprintf5For(%q) = %q, want %q", tc.lang, got, tc.want+":3")
		}
	}
	// Missing Turkish string falls back to English, never Chinese.
	if got := T5For("tr-TR", "简体", "繁體", "English", "日本語", ""); got != "English" {
		t.Fatalf("T5For(tr-TR) empty tr = %q, want English", got)
	}

	// Init / env / POSIX LANG detection with native locale preservation.
	t.Setenv("MGY_LANG", "")
	t.Setenv("MULTIGRAVITY_LANG", "")
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANGUAGE", "")

	Init("tr-TR")
	if gotUI, gotNative := GetLang(), GetNativeLocale(); gotUI != LangTr || gotNative != "tr-TR" {
		t.Fatalf("Init(tr-TR): ui=%q native=%q, want tr / tr-TR", gotUI, gotNative)
	}

	t.Setenv("MGY_LANG", "tr")
	Init("")
	if !IsTr() {
		t.Fatalf("expected tr from MGY_LANG=tr, got %s", GetLang())
	}

	t.Setenv("MGY_LANG", "")
	t.Setenv("LANG", "tr_TR.UTF-8")
	Init("")
	if gotUI, gotNative := GetLang(), GetNativeLocale(); gotUI != LangTr || gotNative != "tr-TR" {
		t.Fatalf("LANG=tr_TR.UTF-8: ui=%q native=%q, want tr / tr-TR", gotUI, gotNative)
	}
}

func TestViKoPtBRWireContract(t *testing.T) {
	t.Cleanup(func() { SetLang(LangEn) })

	for _, tc := range []struct {
		raw  string
		want string
	}{
		{"vi", LangVi},
		{"vi-VN", LangVi},
		{"vi_VN.UTF-8", LangVi},
		{"vn", LangVi},
		{"vietnamese", LangVi},
		{"Tiếng Việt", LangVi},
		{"ko", LangKo},
		{"ko-KR", LangKo},
		{"ko_KR.UTF-8", LangKo},
		{"kr", LangKo},
		{"korean", LangKo},
		{"한국어", LangKo},
		{"pt", LangPtBR},
		{"pt-BR", LangPtBR},
		{"pt_BR.UTF-8", LangPtBR},
		{"pt-PT", LangPtBR},
		{"portuguese", LangPtBR},
		{"Português", LangPtBR},
	} {
		if got := NormalizeLang(tc.raw); got != tc.want {
			t.Errorf("NormalizeLang(%q) = %q, want %q", tc.raw, got, tc.want)
		}
		if got := ResolveLang(tc.raw); got != tc.want {
			t.Errorf("ResolveLang(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}

	SetLang(LangVi)
	if !IsVi() || IsKo() || IsPtBR() || IsEn() {
		t.Fatalf("expected IsVi only, got %q", GetLang())
	}
	if got := T8("设置", "設定", "Settings", "設定", "Ayarlar", "Cài đặt", "설정", "Configurações"); got != "Cài đặt" {
		t.Fatalf("T8(vi) = %q", got)
	}
	SetLang(LangKo)
	if !IsKo() || IsVi() || IsPtBR() {
		t.Fatalf("expected IsKo only, got %q", GetLang())
	}
	if got := T8("设置", "設定", "Settings", "設定", "Ayarlar", "Cài đặt", "설정", "Configurações"); got != "설정" {
		t.Fatalf("T8(ko) = %q", got)
	}
	SetLang(LangPtBR)
	if !IsPtBR() || IsVi() || IsKo() {
		t.Fatalf("expected IsPtBR only, got %q", GetLang())
	}
	if got := T8("设置", "設定", "Settings", "設定", "Ayarlar", "Cài đặt", "설정", "Configurações"); got != "Configurações" {
		t.Fatalf("T8(pt-BR) = %q", got)
	}
	if got := Sprintf8For("pt-BR", "%d 步", "%d 步", "%d steps", "%d ステップ", "%d adım", "%d bước", "%d단계", "%d passos", 5); got != "5 passos" {
		t.Fatalf("Sprintf8For(pt-BR) = %q", got)
	}
	if got := T8For("vi", "设置", "設定", "Settings", "設定", "Ayarlar", "", "설정", "Configurações"); got != "Settings" {
		t.Fatalf("T8For missing vi should fallback to en, got %q", got)
	}
}

func TestRuEsDeWireContract(t *testing.T) {
	t.Cleanup(func() { SetLang(LangEn) })

	for _, tc := range []struct {
		raw  string
		want string
	}{
		{"ru", LangRu},
		{"RU", LangRu},
		{"ru-RU", LangRu},
		{"ru_RU.UTF-8", LangRu},
		{"ru-BY", LangRu},
		{"rus", LangRu},
		{"russian", LangRu},
		{"Русский", LangRu},
		{"es", LangEs},
		{"ES", LangEs},
		{"es-ES", LangEs},
		{"es-MX", LangEs},
		{"es-419", LangEs},
		{"es_AR.UTF-8", LangEs},
		{"spa", LangEs},
		{"spanish", LangEs},
		{"Español", LangEs},
		{"espanol", LangEs},
		{"de", LangDe},
		{"DE", LangDe},
		{"de-DE", LangDe},
		{"de-AT", LangDe},
		{"de-CH", LangDe},
		{"de_DE.UTF-8", LangDe},
		{"deu", LangDe},
		{"ger", LangDe},
		{"german", LangDe},
		{"Deutsch", LangDe},
	} {
		if got := NormalizeLang(tc.raw); got != tc.want {
			t.Errorf("NormalizeLang(%q) = %q, want %q", tc.raw, got, tc.want)
		}
		if got := ResolveLang(tc.raw); got != tc.want {
			t.Errorf("ResolveLang(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}

	SetLang(LangRu)
	if !IsRu() || IsEs() || IsDe() || IsEn() {
		t.Fatalf("expected IsRu only, got %q", GetLang())
	}
	if got := T11("设置", "設定", "Settings", "設定", "Ayarlar", "Cài đặt", "설정", "Configurações", "Настройки", "Configuración", "Einstellungen"); got != "Настройки" {
		t.Fatalf("T11(ru) = %q", got)
	}
	SetLang(LangEs)
	if !IsEs() || IsRu() || IsDe() {
		t.Fatalf("expected IsEs only, got %q", GetLang())
	}
	if got := T11("设置", "設定", "Settings", "設定", "Ayarlar", "Cài đặt", "설정", "Configurações", "Настройки", "Configuración", "Einstellungen"); got != "Configuración" {
		t.Fatalf("T11(es) = %q", got)
	}
	SetLang(LangDe)
	if !IsDe() || IsRu() || IsEs() {
		t.Fatalf("expected IsDe only, got %q", GetLang())
	}
	if got := T11("设置", "設定", "Settings", "設定", "Ayarlar", "Cài đặt", "설정", "Configurações", "Настройки", "Configuración", "Einstellungen"); got != "Einstellungen" {
		t.Fatalf("T11(de) = %q", got)
	}
	if got := Sprintf11For("ru-RU", "%d 步", "%d 步", "%d steps", "%d ステップ", "%d adım", "%d bước", "%d단계", "%d passos", "%d шагов", "%d pasos", "%d Schritte", 5); got != "5 шагов" {
		t.Fatalf("Sprintf11For(ru-RU) = %q", got)
	}
	if got := Sprintf11For("es-MX", "%d 步", "%d 步", "%d steps", "%d ステップ", "%d adım", "%d bước", "%d단계", "%d passos", "%d шагов", "%d pasos", "%d Schritte", 5); got != "5 pasos" {
		t.Fatalf("Sprintf11For(es-MX) = %q", got)
	}
	if got := Sprintf11For("de-CH", "%d 步", "%d 步", "%d steps", "%d ステップ", "%d adım", "%d bước", "%d단계", "%d passos", "%d шагов", "%d pasos", "%d Schritte", 5); got != "5 Schritte" {
		t.Fatalf("Sprintf11For(de-CH) = %q", got)
	}
	if got := T11For("de", "设置", "設定", "Settings", "設定", "Ayarlar", "Cài đặt", "설정", "Configurações", "Настройки", "Configuración", ""); got != "Settings" {
		t.Fatalf("T11For missing de should fallback to en, got %q", got)
	}
}

func TestFrIdThWireContract(t *testing.T) {
	t.Cleanup(func() { SetLang(LangEn) })

	for _, tc := range []struct {
		raw  string
		want string
	}{
		{"fr", LangFr},
		{"FR", LangFr},
		{"fr-FR", LangFr},
		{"fr-CA", LangFr},
		{"fr-CH", LangFr},
		{"fr-BE", LangFr},
		{"fr_FR.UTF-8", LangFr},
		{"fra", LangFr},
		{"fre", LangFr},
		{"french", LangFr},
		{"Français", LangFr},
		{"francais", LangFr},
		{"id", LangId},
		{"ID", LangId},
		{"id-ID", LangId},
		{"id_ID.UTF-8", LangId},
		{"in", LangId},
		{"IN", LangId},
		{"in-ID", LangId},
		{"in_ID.UTF-8", LangId},
		{"ind", LangId},
		{"indonesian", LangId},
		{"Bahasa Indonesia", LangId},
		{"bahasa-indonesia", LangId},
		{"th", LangTh},
		{"TH", LangTh},
		{"th-TH", LangTh},
		{"th_TH.UTF-8", LangTh},
		{"tha", LangTh},
		{"thai", LangTh},
		{"ไทย", LangTh},
		{"ภาษาไทย", LangTh},
	} {
		if got := NormalizeLang(tc.raw); got != tc.want {
			t.Errorf("NormalizeLang(%q) = %q, want %q", tc.raw, got, tc.want)
		}
		if got := ResolveLang(tc.raw); got != tc.want {
			t.Errorf("ResolveLang(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}

	// en-IN (English India) must NOT be misclassified as Indonesian ("in").
	if got := NormalizeLang("en-IN"); got != LangEn {
		t.Fatalf("NormalizeLang(en-IN) = %q, want en", got)
	}
	if got := NormalizeLang("hi-IN"); got != "" {
		t.Fatalf("NormalizeLang(hi-IN) = %q, want empty", got)
	}

	SetLang(LangFr)
	if !IsFr() || IsId() || IsTh() || IsEn() {
		t.Fatalf("expected IsFr only, got %q", GetLang())
	}
	if got := T14("设置", "設定", "Settings", "設定", "Ayarlar", "Cài đặt", "설정", "Configurações", "Настройки", "Configuración", "Einstellungen", "Paramètres", "Pengaturan", "การตั้งค่า"); got != "Paramètres" {
		t.Fatalf("T14(fr) = %q", got)
	}

	SetLang(LangId)
	if !IsId() || IsFr() || IsTh() {
		t.Fatalf("expected IsId only, got %q", GetLang())
	}
	if got := T14("设置", "設定", "Settings", "設定", "Ayarlar", "Cài đặt", "설정", "Configurações", "Настройки", "Configuración", "Einstellungen", "Paramètres", "Pengaturan", "การตั้งค่า"); got != "Pengaturan" {
		t.Fatalf("T14(id) = %q", got)
	}

	SetLang(LangTh)
	if !IsTh() || IsFr() || IsId() {
		t.Fatalf("expected IsTh only, got %q", GetLang())
	}
	if got := T14("设置", "設定", "Settings", "設定", "Ayarlar", "Cài đặt", "설정", "Configurações", "Настройки", "Configuración", "Einstellungen", "Paramètres", "Pengaturan", "การตั้งค่า"); got != "การตั้งค่า" {
		t.Fatalf("T14(th) = %q", got)
	}

	if got := Sprintf14For("fr-CA", "%d 步", "%d 步", "%d steps", "%d ステップ", "%d adım", "%d bước", "%d단계", "%d passos", "%d шагов", "%d pasos", "%d Schritte", "%d étapes", "%d langkah", "%d ขั้นตอน", 5); got != "5 étapes" {
		t.Fatalf("Sprintf14For(fr-CA) = %q", got)
	}
	if got := Sprintf14For("in-ID", "%d 步", "%d 步", "%d steps", "%d ステップ", "%d adım", "%d bước", "%d단계", "%d passos", "%d шагов", "%d pasos", "%d Schritte", "%d étapes", "%d langkah", "%d ขั้นตอน", 5); got != "5 langkah" {
		t.Fatalf("Sprintf14For(in-ID) = %q", got)
	}
	if got := Sprintf14For("th-TH", "%d 步", "%d 步", "%d steps", "%d ステップ", "%d adım", "%d bước", "%d단계", "%d passos", "%d шагов", "%d pasos", "%d Schritte", "%d étapes", "%d langkah", "%d ขั้นตอน", 5); got != "5 ขั้นตอน" {
		t.Fatalf("Sprintf14For(th-TH) = %q", got)
	}
	if got := T14For("th", "设置", "設定", "Settings", "設定", "Ayarlar", "Cài đặt", "설정", "Configurações", "Настройки", "Configuración", "Einstellungen", "Paramètres", "Pengaturan", ""); got != "Settings" {
		t.Fatalf("T14For missing th should fallback to en, got %q", got)
	}
}

func TestItPlWireContract(t *testing.T) {
	t.Cleanup(func() { SetLang(LangEn) })

	for _, tc := range []struct {
		raw  string
		want string
	}{
		{"it", LangIt},
		{"IT", LangIt},
		{"it-IT", LangIt},
		{"it-CH", LangIt},
		{"it_IT.UTF-8", LangIt},
		{"ita", LangIt},
		{"italian", LangIt},
		{"Italiano", LangIt},
		{"italiano", LangIt},
		{"pl", LangPl},
		{"PL", LangPl},
		{"pl-PL", LangPl},
		{"pl_PL.UTF-8", LangPl},
		{"pol", LangPl},
		{"polish", LangPl},
		{"Polski", LangPl},
		{"polski", LangPl},
	} {
		if got := NormalizeLang(tc.raw); got != tc.want {
			t.Errorf("NormalizeLang(%q) = %q, want %q", tc.raw, got, tc.want)
		}
		if got := ResolveLang(tc.raw); got != tc.want {
			t.Errorf("ResolveLang(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}

	SetLang(LangIt)
	if !IsIt() || IsPl() || IsEn() {
		t.Fatalf("expected IsIt only, got %q", GetLang())
	}
	if got := T16("设置", "設定", "Settings", "設定", "Ayarlar", "Cài đặt", "설정", "Configurações", "Настройки", "Configuración", "Einstellungen", "Paramètres", "Pengaturan", "การตั้งค่า", "Impostazioni", "Ustawienia"); got != "Impostazioni" {
		t.Fatalf("T16(it) = %q", got)
	}

	SetLang(LangPl)
	if !IsPl() || IsIt() || IsEn() {
		t.Fatalf("expected IsPl only, got %q", GetLang())
	}
	if got := T16("设置", "設定", "Settings", "設定", "Ayarlar", "Cài đặt", "설정", "Configurações", "Настройки", "Configuración", "Einstellungen", "Paramètres", "Pengaturan", "การตั้งค่า", "Impostazioni", "Ustawienia"); got != "Ustawienia" {
		t.Fatalf("T16(pl) = %q", got)
	}

	if got := Sprintf16For("it-CH", "%d 步", "%d 步", "%d steps", "%d ステップ", "%d adım", "%d bước", "%d단계", "%d passos", "%d шагов", "%d pasos", "%d Schritte", "%d étapes", "%d langkah", "%d ขั้นตอน", "%d passaggi", "%d kroków", 5); got != "5 passaggi" {
		t.Fatalf("Sprintf16For(it-CH) = %q", got)
	}
	if got := Sprintf16For("pl-PL", "%d 步", "%d 步", "%d steps", "%d ステップ", "%d adım", "%d bước", "%d단계", "%d passos", "%d шагов", "%d pasos", "%d Schritte", "%d étapes", "%d langkah", "%d ขั้นตอน", "%d passaggi", "%d kroków", 5); got != "5 kroków" {
		t.Fatalf("Sprintf16For(pl-PL) = %q", got)
	}
	if got := T16For("pl", "设置", "設定", "Settings", "設定", "Ayarlar", "Cài đặt", "설정", "Configurações", "Настройки", "Configuración", "Einstellungen", "Paramètres", "Pengaturan", "การตั้งค่า", "Impostazioni", ""); got != "Settings" {
		t.Fatalf("T16For missing pl should fallback to en, got %q", got)
	}

	for _, tc := range []struct {
		n    int
		want string
	}{
		{0, "kroków"},
		{1, "krok"},
		{2, "kroki"},
		{3, "kroki"},
		{4, "kroki"},
		{5, "kroków"},
		{11, "kroków"},
		{12, "kroków"},
		{13, "kroków"},
		{14, "kroków"},
		{21, "kroków"},
		{22, "kroki"},
		{24, "kroki"},
		{25, "kroków"},
		{112, "kroków"},
		{122, "kroki"},
	} {
		if got := PluralPl(tc.n, "krok", "kroki", "kroków"); got != tc.want {
			t.Errorf("PluralPl(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}
}

func TestArWireContract(t *testing.T) {
	t.Cleanup(func() { SetLang(LangEn) })

	for _, tc := range []struct {
		raw  string
		want string
	}{
		{"ar", LangAr},
		{"AR", LangAr},
		{"ar-SA", LangAr},
		{"ar-EG", LangAr},
		{"ar-AE", LangAr},
		{"ar-MA", LangAr},
		{"ar_SA.UTF-8", LangAr},
		{"ar-Arab-EG", LangAr},
		{"ara", LangAr},
		{"arabic", LangAr},
		{"Arabic", LangAr},
		{"العربية", LangAr},
		// es-AR (Spanish Argentina) must remain Spanish, never Arabic.
		{"es-AR", LangEs},
		{"es_AR.UTF-8", LangEs},
	} {
		if got := NormalizeLang(tc.raw); got != tc.want {
			t.Errorf("NormalizeLang(%q) = %q, want %q", tc.raw, got, tc.want)
		}
		if got := ResolveLang(tc.raw); got != tc.want {
			t.Errorf("ResolveLang(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}

	SetLang(LangAr)
	if !IsAr() || IsPl() || IsIt() || IsEn() {
		t.Fatalf("expected IsAr only, got %q", GetLang())
	}
	if got := T17("设置", "設定", "Settings", "設定", "Ayarlar", "Cài đặt", "설정", "Configurações", "Настройки", "Configuración", "Einstellungen", "Paramètres", "Pengaturan", "การตั้งค่า", "Impostazioni", "Ustawienia", "الإعدادات"); got != "الإعدادات" {
		t.Fatalf("T17(ar) = %q", got)
	}
	if got := Sprintf17("端口 %d", "連接埠 %d", "Port %d", "ポート %d", "Port %d", "Cổng %d", "포트 %d", "Porta %d", "Порт %d", "Puerto %d", "Port %d", "Port %d", "Port %d", "พอร์ต %d", "Porta %d", "Port %d", "المنفذ %d", 58900); got != "المنفذ 58900" {
		t.Fatalf("Sprintf17(ar) = %q", got)
	}
	if got := Sprintf17For("ar-EG", "%d 步", "%d 步", "%d steps", "%d ステップ", "%d adım", "%d bước", "%d단계", "%d passos", "%d шагов", "%d pasos", "%d Schritte", "%d étapes", "%d langkah", "%d ขั้นตอน", "%d passaggi", "%d kroków", "%d خطوات", 5); got != "5 خطوات" {
		t.Fatalf("Sprintf17For(ar-EG) = %q", got)
	}
	if got := T17For("ar-SA", "设置", "設定", "Settings", "設定", "Ayarlar", "Cài đặt", "설정", "Configurações", "Настройки", "Configuración", "Einstellungen", "Paramètres", "Pengaturan", "การตั้งค่า", "Impostazioni", "Ustawienia", ""); got != "Settings" {
		t.Fatalf("T17For missing ar should fallback to en, got %q", got)
	}

	for _, tc := range []struct {
		n    int
		want string
	}{
		{0, "zero"},
		{1, "one"},
		{2, "two"},
		{3, "few"},
		{5, "few"},
		{10, "few"},
		{11, "many"},
		{12, "many"},
		{20, "many"},
		{99, "many"},
		{100, "other"},
		{101, "other"},
		{102, "other"},
		{103, "few"},
		{110, "few"},
		{111, "many"},
		{199, "many"},
		{200, "other"},
		{1000, "other"},
		{-3, "few"},
	} {
		if got := PluralAr(tc.n, "zero", "one", "two", "few", "many", "other"); got != tc.want {
			t.Errorf("PluralAr(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}
}

func TestUkHeMsWireContract(t *testing.T) {
	t.Cleanup(func() { SetLang(LangEn) })

	for _, tc := range []struct {
		raw  string
		want string
	}{
		{"uk", LangUk},
		{"UK", LangUk},
		{"uk-UA", LangUk},
		{"uk_UA.UTF-8", LangUk},
		{"ukr", LangUk},
		{"ukrainian", LangUk},
		{"Ukrainian", LangUk},
		{"Українська", LangUk},
		{"he", LangHe},
		{"HE", LangHe},
		{"he-IL", LangHe},
		{"he_IL.UTF-8", LangHe},
		{"iw", LangHe},
		{"IW", LangHe},
		{"iw-IL", LangHe},
		{"iw_IL.UTF-8", LangHe},
		{"heb", LangHe},
		{"hebrew", LangHe},
		{"Hebrew", LangHe},
		{"עברית", LangHe},
		{"ms", LangMs},
		{"MS", LangMs},
		{"ms-MY", LangMs},
		{"ms-SG", LangMs},
		{"ms-BN", LangMs},
		{"ms_MY.UTF-8", LangMs},
		{"msa", LangMs},
		{"may", LangMs},
		{"zsm", LangMs},
		{"malay", LangMs},
		{"Malay", LangMs},
		{"Bahasa Melayu", LangMs},
		{"bahasa-melayu", LangMs},
		{"Bahasa Malaysia", LangMs},
		{"melayu", LangMs},
		// Region subtags must not override primary language.
		{"en-UK", LangEn},
		{"en-IL", LangEn},
		{"en-MY", LangEn},
		{"zh-MY", LangZh},
	} {
		if got := NormalizeLang(tc.raw); got != tc.want {
			t.Errorf("NormalizeLang(%q) = %q, want %q", tc.raw, got, tc.want)
		}
		if got := ResolveLang(tc.raw); got != tc.want {
			t.Errorf("ResolveLang(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}

	SetLang(LangUk)
	if !IsUk() || IsHe() || IsMs() || IsRu() || IsEn() {
		t.Fatalf("expected IsUk only, got %q", GetLang())
	}
	if IsRTL("") || IsRTL(LangUk) {
		t.Fatalf("Ukrainian must not be RTL")
	}
	if got := T20("设置", "設定", "Settings", "設定", "Ayarlar", "Cài đặt", "설정", "Configurações", "Настройки", "Configuración", "Einstellungen", "Paramètres", "Pengaturan", "การตั้งค่า", "Impostazioni", "Ustawienia", "الإعدادات", "Налаштування", "הגדרות", "Tetapan"); got != "Налаштування" {
		t.Fatalf("T20(uk) = %q", got)
	}

	SetLang(LangHe)
	if !IsHe() || IsUk() || IsMs() || IsAr() || IsEn() {
		t.Fatalf("expected IsHe only, got %q", GetLang())
	}
	if !IsRTL("") || !IsRTL(LangHe) || !IsRTL("iw-IL") || !IsRTL(LangAr) {
		t.Fatalf("expected IsRTL true for he/iw/ar")
	}
	if got := T20("设置", "設定", "Settings", "設定", "Ayarlar", "Cài đặt", "설정", "Configurações", "Настройки", "Configuración", "Einstellungen", "Paramètres", "Pengaturan", "การตั้งค่า", "Impostazioni", "Ustawienia", "الإعدادات", "Налаштування", "הגדרות", "Tetapan"); got != "הגדרות" {
		t.Fatalf("T20(he) = %q", got)
	}

	SetLang(LangMs)
	if !IsMs() || IsUk() || IsHe() || IsId() || IsEn() {
		t.Fatalf("expected IsMs only, got %q", GetLang())
	}
	if IsRTL("") || IsRTL(LangMs) {
		t.Fatalf("Malay must not be RTL")
	}
	if got := T20("设置", "設定", "Settings", "設定", "Ayarlar", "Cài đặt", "설정", "Configurações", "Настройки", "Configuración", "Einstellungen", "Paramètres", "Pengaturan", "การตั้งค่า", "Impostazioni", "Ustawienia", "الإعدادات", "Налаштування", "הגדרות", "Tetapan"); got != "Tetapan" {
		t.Fatalf("T20(ms) = %q", got)
	}

	if got := Sprintf20For("uk-UA", "%d 步", "%d 步", "%d steps", "%d ステップ", "%d adım", "%d bước", "%d단계", "%d passos", "%d шагов", "%d pasos", "%d Schritte", "%d étapes", "%d langkah", "%d ขั้นตอน", "%d passaggi", "%d kroków", "%d خطوات", "%d кроків", "%d שלבים", "%d langkah", 5); got != "5 кроків" {
		t.Fatalf("Sprintf20For(uk-UA) = %q", got)
	}
	if got := Sprintf20For("iw-IL", "%d 步", "%d 步", "%d steps", "%d ステップ", "%d adım", "%d bước", "%d단계", "%d passos", "%d шагов", "%d pasos", "%d Schritte", "%d étapes", "%d langkah", "%d ขั้นตอน", "%d passaggi", "%d kroków", "%d خطوات", "%d кроків", "%d שלבים", "%d langkah", 5); got != "5 שלבים" {
		t.Fatalf("Sprintf20For(iw-IL) = %q", got)
	}
	if got := Sprintf20For("ms-MY", "%d 步", "%d 步", "%d steps", "%d ステップ", "%d adım", "%d bước", "%d단계", "%d passos", "%d шагов", "%d pasos", "%d Schritte", "%d étapes", "%d langkah", "%d ขั้นตอน", "%d passaggi", "%d kroków", "%d خطوات", "%d кроків", "%d שלבים", "%d langkah", 5); got != "5 langkah" {
		t.Fatalf("Sprintf20For(ms-MY) = %q", got)
	}
	if got := T20For("uk", "设置", "設定", "Settings", "設定", "Ayarlar", "Cài đặt", "설정", "Configurações", "Настройки", "Configuración", "Einstellungen", "Paramètres", "Pengaturan", "การตั้งค่า", "Impostazioni", "Ustawienia", "الإعدادات", "", "הגדרות", "Tetapan"); got != "Settings" {
		t.Fatalf("T20For missing uk should fallback to en, got %q", got)
	}
	if got := T20For("he", "设置", "設定", "Settings", "設定", "Ayarlar", "Cài đặt", "설정", "Configurações", "Настройки", "Configuración", "Einstellungen", "Paramètres", "Pengaturan", "การตั้งค่า", "Impostazioni", "Ustawienia", "الإعدادات", "Налаштування", "", "Tetapan"); got != "Settings" {
		t.Fatalf("T20For missing he should fallback to en, got %q", got)
	}
	if got := T20For("ms", "设置", "設定", "Settings", "設定", "Ayarlar", "Cài đặt", "설정", "Configurações", "Настройки", "Configuración", "Einstellungen", "Paramètres", "Pengaturan", "การตั้งค่า", "Impostazioni", "Ustawienia", "الإعدادات", "Налаштування", "הגדרות", ""); got != "Settings" {
		t.Fatalf("T20For missing ms should fallback to en, got %q", got)
	}

	for _, tc := range []struct {
		n    int
		want string
	}{
		{0, "кроків"},
		{1, "крок"},
		{2, "кроки"},
		{3, "кроки"},
		{4, "кроки"},
		{5, "кроків"},
		{11, "кроків"},
		{12, "кроків"},
		{14, "кроків"},
		{21, "крок"},
		{22, "кроки"},
		{24, "кроки"},
		{25, "кроків"},
		{101, "крок"},
		{111, "кроків"},
		{-2, "кроки"},
	} {
		if got := PluralUk(tc.n, "крок", "кроки", "кроків"); got != tc.want {
			t.Errorf("PluralUk(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}

	for _, tc := range []struct {
		n    int
		want string
	}{
		{0, "ימים"},
		{1, "יום"},
		{2, "יומיים"},
		{3, "ימים"},
		{10, "ימים"},
		{-2, "יומיים"},
	} {
		if got := PluralHe(tc.n, "יום", "יומיים", "ימים"); got != tc.want {
			t.Errorf("PluralHe(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}
}
