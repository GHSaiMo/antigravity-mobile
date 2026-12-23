//go:build !windows

package i18n

import (
	"strings"
	"testing"
)

func TestDetectSystemLanguagePosixNeutralFallback(t *testing.T) {
	clearLocaleEnv := func(t *testing.T) {
		t.Helper()
		for _, k := range []string{"MGY_LANG", "MULTIGRAVITY_LANG", "LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
			t.Setenv(k, "")
		}
	}

	tests := []struct {
		name      string
		env       map[string]string
		isDarwin  bool
		macLocale string
		want      string
	}{
		{
			name:      "macOS LANG=C.UTF-8 defers to zh-Hans AppleLanguages",
			env:       map[string]string{"LANG": "C.UTF-8"},
			isDarwin:  true,
			macLocale: "zh-Hans",
			want:      LangZh,
		},
		{
			name:      "macOS LANG=C.UTF-8 defers to zh-Hant-TW AppleLanguages",
			env:       map[string]string{"LANG": "C.UTF-8"},
			isDarwin:  true,
			macLocale: "zh-Hant-TW",
			want:      LangZhHant,
		},
		{
			name:      "macOS LANG=C.UTF-8 defers to zh-Hant-HK AppleLanguages",
			env:       map[string]string{"LANG": "C.UTF-8"},
			isDarwin:  true,
			macLocale: "zh-Hant-HK",
			want:      LangZhHant,
		},
		{
			name:      "macOS LANG=C.UTF-8 defers to ja-JP AppleLanguages",
			env:       map[string]string{"LANG": "C.UTF-8"},
			isDarwin:  true,
			macLocale: "ja-JP",
			want:      LangJa,
		},
		{
			name:      "macOS LANG=C.UTF-8 defers to tr-TR AppleLanguages",
			env:       map[string]string{"LANG": "C.UTF-8"},
			isDarwin:  true,
			macLocale: "tr-TR",
			want:      LangTr,
		},
		{
			name:      "macOS LANG=C.UTF-8 defers to en-US AppleLanguages",
			env:       map[string]string{"LANG": "C.UTF-8"},
			isDarwin:  true,
			macLocale: "en-US",
			want:      LangEn,
		},
		{
			name:      "macOS LANG=C.UTF-8 defers to fr-FR AppleLanguages",
			env:       map[string]string{"LANG": "C.UTF-8"},
			isDarwin:  true,
			macLocale: "fr-FR",
			want:      LangFr,
		},
		{
			name:      "macOS LANG=C.UTF-8 defers to id-ID AppleLanguages",
			env:       map[string]string{"LANG": "C.UTF-8"},
			isDarwin:  true,
			macLocale: "id-ID",
			want:      LangId,
		},
		{
			name:      "macOS LANG=C.UTF-8 defers to th-TH AppleLanguages",
			env:       map[string]string{"LANG": "C.UTF-8"},
			isDarwin:  true,
			macLocale: "th-TH",
			want:      LangTh,
		},
		{
			name:      "macOS LANG=C.UTF-8 defers to it-IT AppleLanguages",
			env:       map[string]string{"LANG": "C.UTF-8"},
			isDarwin:  true,
			macLocale: "it-IT",
			want:      LangIt,
		},
		{
			name:      "macOS LANG=C.UTF-8 defers to pl-PL AppleLanguages",
			env:       map[string]string{"LANG": "C.UTF-8"},
			isDarwin:  true,
			macLocale: "pl-PL",
			want:      LangPl,
		},
		{
			name:      "macOS LANG=C.UTF-8 defers to ar-SA AppleLanguages",
			env:       map[string]string{"LANG": "C.UTF-8"},
			isDarwin:  true,
			macLocale: "ar-SA",
			want:      LangAr,
		},
		{
			name:      "macOS LANG=C.UTF-8 defers to uk-UA AppleLanguages",
			env:       map[string]string{"LANG": "C.UTF-8"},
			isDarwin:  true,
			macLocale: "uk-UA",
			want:      LangUk,
		},
		{
			name:      "macOS LANG=C.UTF-8 defers to he-IL AppleLanguages",
			env:       map[string]string{"LANG": "C.UTF-8"},
			isDarwin:  true,
			macLocale: "he-IL",
			want:      LangHe,
		},
		{
			name:      "macOS LANG=C.UTF-8 defers to ms-MY AppleLanguages",
			env:       map[string]string{"LANG": "C.UTF-8"},
			isDarwin:  true,
			macLocale: "ms-MY",
			want:      LangMs,
		},
		{
			name:      "macOS LANG=C.UTF-8 defers to unsupported AppleLanguages as en",
			env:       map[string]string{"LANG": "C.UTF-8"},
			isDarwin:  true,
			macLocale: "nl-NL",
			want:      LangEn,
		},
		{
			name:      "macOS LANG=POSIX defers to zh-Hans AppleLanguages",
			env:       map[string]string{"LANG": "POSIX"},
			isDarwin:  true,
			macLocale: "zh-Hans-CN",
			want:      LangZh,
		},
		{
			name:      "macOS LANG=C.UTF-8 falls back to en when AppleLanguages unavailable",
			env:       map[string]string{"LANG": "C.UTF-8"},
			isDarwin:  true,
			macLocale: "",
			want:      LangEn,
		},
		{
			name:      "macOS explicit LANG=en_US.UTF-8 overrides zh-Hans AppleLanguages",
			env:       map[string]string{"LANG": "en_US.UTF-8"},
			isDarwin:  true,
			macLocale: "zh-Hans",
			want:      LangEn,
		},
		{
			name:      "macOS empty env with it-IT AppleLanguages returns it",
			env:       map[string]string{},
			isDarwin:  true,
			macLocale: "it-IT",
			want:      LangIt,
		},
		{
			name:      "macOS empty env with pl-PL AppleLanguages returns pl",
			env:       map[string]string{},
			isDarwin:  true,
			macLocale: "pl-PL",
			want:      LangPl,
		},
		{
			name:      "macOS empty env with ar-EG AppleLanguages returns ar",
			env:       map[string]string{},
			isDarwin:  true,
			macLocale: "ar-EG",
			want:      LangAr,
		},
		{
			name:      "macOS empty env with uk-UA AppleLanguages returns uk",
			env:       map[string]string{},
			isDarwin:  true,
			macLocale: "uk-UA",
			want:      LangUk,
		},
		{
			name:      "macOS empty env with he-IL AppleLanguages returns he",
			env:       map[string]string{},
			isDarwin:  true,
			macLocale: "he-IL",
			want:      LangHe,
		},
		{
			name:      "macOS empty env with iw-IL AppleLanguages returns he",
			env:       map[string]string{},
			isDarwin:  true,
			macLocale: "iw-IL",
			want:      LangHe,
		},
		{
			name:      "macOS empty env with ms-MY AppleLanguages returns ms",
			env:       map[string]string{},
			isDarwin:  true,
			macLocale: "ms-MY",
			want:      LangMs,
		},
		{
			name:      "macOS empty env with nl-NL AppleLanguages returns en",
			env:       map[string]string{},
			isDarwin:  true,
			macLocale: "nl-NL",
			want:      LangEn,
		},
		{
			name:     "Linux LANG=C.UTF-8 falls back to en",
			env:      map[string]string{"LANG": "C.UTF-8"},
			isDarwin: false,
			want:     LangEn,
		},
		{
			name:     "Linux LANG=C falls back to en",
			env:      map[string]string{"LANG": "C"},
			isDarwin: false,
			want:     LangEn,
		},
		{
			name:     "Linux LANG=POSIX.UTF-8 falls back to en",
			env:      map[string]string{"LANG": "POSIX.UTF-8"},
			isDarwin: false,
			want:     LangEn,
		},
		{
			name:     "Linux LANG=C.UTF-8 defers to LANGUAGE=zh_CN:zh",
			env:      map[string]string{"LANG": "C.UTF-8", "LANGUAGE": "zh_CN:zh"},
			isDarwin: false,
			want:     LangZh,
		},
		{
			name:     "Linux LANG=C.UTF-8 defers to LANGUAGE=zh_TW:zh",
			env:      map[string]string{"LANG": "C.UTF-8", "LANGUAGE": "zh_TW:zh"},
			isDarwin: false,
			want:     LangZhHant,
		},
		{
			name:     "Linux LANGUAGE skips neutral C prefix",
			env:      map[string]string{"LANGUAGE": "C.UTF-8:ja_JP:en"},
			isDarwin: false,
			want:     LangJa,
		},
		{
			name:     "Linux LANG=C.UTF-8 defers to LANGUAGE=tr_TR:tr",
			env:      map[string]string{"LANG": "C.UTF-8", "LANGUAGE": "tr_TR:tr"},
			isDarwin: false,
			want:     LangTr,
		},
		{
			name:     "Linux empty locale env defaults to en",
			env:      map[string]string{},
			isDarwin: false,
			want:     LangEn,
		},
		{
			name:     "Linux LANG=UTF-8 only defaults to en",
			env:      map[string]string{"LANG": "UTF-8"},
			isDarwin: false,
			want:     LangEn,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			clearLocaleEnv(t)
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			got := detectSystemLanguagePosix(tc.isDarwin, func() string { return tc.macLocale })
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseMacOSDefaultsList(t *testing.T) {
	raw := "(\n    \"zh-Hans-CN\",\n    \"en-US\"\n)\n"
	if got := parseMacOSDefaultsList(raw); got != "zh-Hans-CN" {
		t.Fatalf("got %q, want zh-Hans-CN", got)
	}
	rawUnquoted := "(\n    ja,\n    en\n)\n"
	if got := parseMacOSDefaultsList(rawUnquoted); got != "ja" {
		t.Fatalf("got %q, want ja", got)
	}
	if got := parseMacOSDefaultsList("(\n)\n"); got != "" {
		t.Fatalf("got %q, want empty", got)
	}
}

func TestParseMacOSDefaultsListAllAndFallbackScan(t *testing.T) {
	// macOS AppleLanguages multi-entry scan picks first supported locale when entry #1 is unsupported (nl-NL)
	rawApple := "(\n    \"nl-NL\",\n    \"fr-FR\",\n    \"en-US\"\n)"
	all := parseMacOSDefaultsListAll(rawApple)
	if len(all) != 3 || all[0] != "nl-NL" || all[1] != "fr-FR" || all[2] != "en-US" {
		t.Fatalf("parseMacOSDefaultsListAll = %v, want [nl-NL fr-FR en-US]", all)
	}
	for _, k := range []string{"MGY_LANG", "MULTIGRAVITY_LANG", "LC_ALL", "LC_MESSAGES", "LANGUAGE", "LANG"} {
		t.Setenv(k, "")
	}
	if got := detectSystemLanguagePosix(true, func() string { return strings.Join(all, ":") }); got != LangFr {
		t.Fatalf("detectSystemLanguagePosix([nl-NL,fr-FR,en-US]) = %q, want fr", got)
	}
	if got := detectSystemNativeLocalePosix(true, func() string { return strings.Join(all, ":") }); got != "nl-NL" {
		t.Fatalf("detectSystemNativeLocalePosix([nl-NL,fr-FR,en-US]) = %q, want nl-NL", got)
	}
}
