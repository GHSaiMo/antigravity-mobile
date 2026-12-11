package proxy

import (
	"bytes"
	"strings"
	"testing"
	"unicode"

	"antigravity-mobile/internal/i18n"
)

func TestLocalizeMainJSCheckedPassesThroughAndTranslates(t *testing.T) {
	in := []byte(`x="Thinking..."`)
	out := localizeMainJSChecked(in)
	if string(out) == string(in) {
		t.Fatalf("expected translation, got unchanged output")
	}
	outHant := localizeMainJSCheckedForLang(in, i18n.LangZhHant)
	if string(outHant) == string(in) {
		t.Fatalf("expected zh-Hant translation, got unchanged output")
	}
	outJa := localizeMainJSCheckedForLang(in, i18n.LangJa)
	if string(outJa) == string(in) {
		t.Fatalf("expected ja translation, got unchanged output")
	}
	outTr := localizeMainJSCheckedForLang(in, i18n.LangTr)
	if string(outTr) == string(in) {
		t.Fatalf("expected tr translation, got unchanged output")
	}
	if string(outTr) != `x="Düşünüyor..."` {
		t.Fatalf("expected Turkish translation for Thinking..., got %q", string(outTr))
	}
	for _, tc := range []struct {
		lang string
		want string
	}{
		{i18n.LangVi, `x="Đang suy nghĩ..."`},
		{i18n.LangKo, `x="생각 중..."`},
		{i18n.LangPtBR, `x="Pensando..."`},
		{i18n.LangRu, `x="Размышляю..."`},
		{i18n.LangEs, `x="Pensando..."`},
		{i18n.LangDe, `x="Denkt nach..."`},
		{i18n.LangFr, `x="Réflexion..."`},
		{i18n.LangId, `x="Sedang berpikir..."`},
		{"in-ID", `x="Sedang berpikir..."`},
		{i18n.LangTh, `x="กำลังคิด..."`},
		{i18n.LangIt, `x="Riflessione..."`},
		{"it-CH", `x="Riflessione..."`},
		{i18n.LangPl, `x="Myśli..."`},
		{"pl-PL", `x="Myśli..."`},
		{i18n.LangAr, `x="يفكر..."`},
		{"ar-SA", `x="يفكر..."`},
		{i18n.LangUk, `x="Міркує..."`},
		{"uk-UA", `x="Міркує..."`},
		{i18n.LangHe, `x="חושב..."`},
		{"iw-IL", `x="חושב..."`},
		{i18n.LangMs, `x="Sedang berfikir..."`},
		{"ms-MY", `x="Sedang berfikir..."`},
	} {
		got := localizeMainJSCheckedForLang(in, tc.lang)
		if string(got) != tc.want {
			t.Fatalf("expected %s translation %q, got %q", tc.lang, tc.want, string(got))
		}
	}
	unrelated := []byte(`var a=1;`)
	if got := localizeMainJSChecked(unrelated); string(got) != string(unrelated) {
		t.Fatalf("unrelated input must be unchanged")
	}
}

func TestL10nDesktopBundleParityFrIdTh(t *testing.T) {
	langs := []struct {
		code       string
		exact      []staticReplacement
		patches    []l10nPatch
		anywhere   map[string]string
		uiProp     map[string]string
		safe       map[string]string
		headerProp map[string]string
	}{
		{"fr", l10nExactPatchesFr, l10nPatchesFr, l10nAnywhereFr, l10nUIPropFr, l10nSafeFr, l10nHeaderPropFr},
		{"id", l10nExactPatchesId, l10nPatchesId, l10nAnywhereId, l10nUIPropId, l10nSafeId, l10nHeaderPropId},
		{"th", l10nExactPatchesTh, l10nPatchesTh, l10nAnywhereTh, l10nUIPropTh, l10nSafeTh, l10nHeaderPropTh},
		{"it", l10nExactPatchesIt, l10nPatchesIt, l10nAnywhereIt, l10nUIPropIt, l10nSafeIt, l10nHeaderPropIt},
		{"pl", l10nExactPatchesPl, l10nPatchesPl, l10nAnywherePl, l10nUIPropPl, l10nSafePl, l10nHeaderPropPl},
		{"ar", l10nExactPatchesAr, l10nPatchesAr, l10nAnywhereAr, l10nUIPropAr, l10nSafeAr, l10nHeaderPropAr},
		{"uk", l10nExactPatchesUk, l10nPatchesUk, l10nAnywhereUk, l10nUIPropUk, l10nSafeUk, l10nHeaderPropUk},
		{"he", l10nExactPatchesHe, l10nPatchesHe, l10nAnywhereHe, l10nUIPropHe, l10nSafeHe, l10nHeaderPropHe},
		{"ms", l10nExactPatchesMs, l10nPatchesMs, l10nAnywhereMs, l10nUIPropMs, l10nSafeMs, l10nHeaderPropMs},
	}

	forbidden := []string{"reverse proxy", "proxy inverse", "proxy inverso", "odwrotne proxy", "بروكسي عكسي", "وكيل عكسي", "зворотний проксі", "פרוקסי הפוך", "proksi songsang", "反代", "封号", "account ban", "blocco account", "blokada konta", "حظر الحساب", "تجميد الحساب", "حظر", "блокування акаунта", "блокування облікового запису", "חסימת חשבון", "sekatan akaun", "pilule", "gélule", "capsule"}
	hasHan := func(s string) bool {
		for _, r := range s {
			if unicode.Is(unicode.Han, r) {
				return true
			}
		}
		return false
	}

	for _, l := range langs {
		if len(l.exact) != len(l10nExactPatchesDe) {
			t.Fatalf("[%s] exact patch count = %d, want %d", l.code, len(l.exact), len(l10nExactPatchesDe))
		}
		for i := range l10nExactPatchesDe {
			if !bytes.Equal(l.exact[i].old, l10nExactPatchesDe[i].old) {
				t.Errorf("[%s] exact patch[%d] old mismatch: got %q, want %q", l.code, i, string(l.exact[i].old), string(l10nExactPatchesDe[i].old))
			}
			if hasHan(string(l.exact[i].new)) {
				t.Errorf("[%s] exact patch[%d] leaked Han chars: %q", l.code, i, string(l.exact[i].new))
			}
		}
		if len(l.patches) != len(l10nPatchesDe) {
			t.Fatalf("[%s] regex/tpl patch count = %d, want %d", l.code, len(l.patches), len(l10nPatchesDe))
		}
		for i := range l10nPatchesDe {
			if l.patches[i].anchor != l10nPatchesDe[i].anchor {
				t.Errorf("[%s] patch[%d] anchor mismatch: got %q, want %q", l.code, i, l.patches[i].anchor, l10nPatchesDe[i].anchor)
			}
			if hasHan(l.patches[i].repl) {
				t.Errorf("[%s] patch[%d] leaked Han chars: %q", l.code, i, l.patches[i].repl)
			}
		}

		checkMap := func(name string, ref, got map[string]string) {
			for k := range ref {
				v, ok := got[k]
				if !ok || strings.TrimSpace(v) == "" {
					t.Errorf("[%s] %s: missing or empty key %q", l.code, name, k)
				}
			}
			for k, v := range got {
				if _, ok := ref[k]; !ok {
					t.Errorf("[%s] %s: unexpected extra key %q", l.code, name, k)
				}
				if strings.ContainsAny(v, "\"\r\n\\") {
					t.Errorf("[%s] %s: value for %q is not splice-safe: %q", l.code, name, k, v)
				}
				if hasHan(v) {
					t.Errorf("[%s] %s: value for %q leaked Han chars: %q", l.code, name, k, v)
				}
				lv := strings.ToLower(v)
				for _, bad := range forbidden {
					if strings.Contains(lv, bad) {
						t.Errorf("[%s] %s: value for %q contains forbidden term %q: %q", l.code, name, k, bad, v)
					}
				}
			}
		}
		checkMap("l10nAnywhere", l10nAnywhereDe, l.anywhere)
		checkMap("l10nUIProp", l10nUIPropDe, l.uiProp)
		checkMap("l10nSafe", l10nSafeDe, l.safe)
		checkMap("l10nHeaderProp", l10nHeaderPropDe, l.headerProp)
	}
}

func TestL10nUkHeMsQualityAndRPC(t *testing.T) {
	// Ensure Ukrainian dictionaries contain zero Russian-only Cyrillic letters (ы, э, ё, ъ).
	checkNoRussianChars := func(section, k, v string) {
		if strings.ContainsAny(v, "ыэёъЫЭЁЪ") {
			t.Errorf("[uk] %s (%q) contains Russian-only letter: %q", section, k, v)
		}
	}
	for i, p := range l10nExactPatchesUk {
		checkNoRussianChars("exact", string(p.old), string(p.new))
		_ = i
	}
	for _, p := range l10nPatchesUk {
		checkNoRussianChars("patch", p.anchor, p.repl)
	}
	for k, v := range l10nAnywhereUk {
		checkNoRussianChars("anywhere", k, v)
	}
	for k, v := range l10nUIPropUk {
		checkNoRussianChars("uiProp", k, v)
	}
	for k, v := range l10nSafeUk {
		checkNoRussianChars("safe", k, v)
	}
	for k, v := range l10nHeaderPropUk {
		checkNoRussianChars("headerProp", k, v)
	}
	for k, v := range l10nRPCExactUk {
		checkNoRussianChars("rpcExact", k, v)
	}

	// Ensure Malay dictionaries do not leak Indonesianisms.
	idBad := []string{"pengaturan", "peramban", "unduh", "unggah", "perbarui", "pembaruan", "hapus", "berkas", "proyek", "akun", "berpikir", "detik", "menit"}
	checkNoIndonesian := func(section, k, v string) {
		lv := strings.ToLower(v)
		for _, bad := range idBad {
			if strings.Contains(lv, bad) {
				t.Errorf("[ms] %s (%q) contains Indonesianism %q: %q", section, k, bad, v)
			}
		}
	}
	for _, p := range l10nExactPatchesMs {
		checkNoIndonesian("exact", string(p.old), string(p.new))
	}
	for _, p := range l10nPatchesMs {
		checkNoIndonesian("patch", p.anchor, p.repl)
	}
	for k, v := range l10nAnywhereMs {
		checkNoIndonesian("anywhere", k, v)
	}
	for k, v := range l10nUIPropMs {
		checkNoIndonesian("uiProp", k, v)
	}
	for k, v := range l10nSafeMs {
		checkNoIndonesian("safe", k, v)
	}
	for k, v := range l10nHeaderPropMs {
		checkNoIndonesian("headerProp", k, v)
	}
	for k, v := range l10nRPCExactMs {
		checkNoIndonesian("rpcExact", k, v)
	}

	// Exercise RPC localization for uk, he (+ iw-IL), and ms (+ ms-MY).
	path := "/exa.language_server_pb.LanguageServerService/RetrieveUserQuotaSummary"
	body := []byte(`{"groups":[{"displayName":"Gemini Models","description":"You have used some of your weekly limit, it will fully refresh in 2 days, 4 hours.","tagTitle":"Notice","tagDescription":"Claude Sonnet is now available on paid Pro and Ultra plans. Third-party model access will no longer be available on your current plan starting on March 15, 2026."}]}`)

	ukOut := string(LocalizeRPCResponseForLang(path, body, i18n.LangUk))
	for _, want := range []string{"Моделі Gemini", "2 дні 4 години", "Повідомлення", "15 березня 2026 р."} {
		if !strings.Contains(ukOut, want) {
			t.Errorf("uk RPC output missing %q: %s", want, ukOut)
		}
	}

	for _, heTag := range []string{i18n.LangHe, "iw-IL"} {
		heOut := string(LocalizeRPCResponseForLang(path, body, heTag))
		for _, want := range []string{"מודלי Gemini", "יומיים ו-4 שעות", "הודעה", "15 במרץ 2026"} {
			if !strings.Contains(heOut, want) {
				t.Errorf("he (%s) RPC output missing %q: %s", heTag, want, heOut)
			}
		}
	}

	for _, msTag := range []string{i18n.LangMs, "ms-MY"} {
		msOut := string(LocalizeRPCResponseForLang(path, body, msTag))
		for _, want := range []string{"Model Gemini", "2 hari 4 jam", "Notis", "15 Mac 2026"} {
			if !strings.Contains(msOut, want) {
				t.Errorf("ms (%s) RPC output missing %q: %s", msTag, want, msOut)
			}
		}
	}

	// Verify model-removal notice and all-quota-used + 1-unit plurals.
	body2 := []byte(`{"groups":[{"displayName":"Claude and GPT models","description":"You have used all of your 5-hour limit, it will fully refresh in 1 day, 1 hour.","tagDescription":"Legacy Model will be removed from Antigravity on August 2, 2026."}]}`)
	ukOut2 := string(LocalizeRPCResponseForLang(path, body2, i18n.LangUk))
	if !strings.Contains(ukOut2, "1 день 1 годину") || !strings.Contains(ukOut2, "2 серпня 2026 р.") {
		t.Errorf("uk RPC output2 mismatch: %s", ukOut2)
	}
	heOut2 := string(LocalizeRPCResponseForLang(path, body2, i18n.LangHe))
	if !strings.Contains(heOut2, "יום אחד ושעה אחת") || !strings.Contains(heOut2, "2 באוגוסט 2026") {
		t.Errorf("he RPC output2 mismatch: %s", heOut2)
	}
	msOut2 := string(LocalizeRPCResponseForLang(path, body2, i18n.LangMs))
	if !strings.Contains(msOut2, "1 hari 1 jam") || !strings.Contains(msOut2, "2 Ogos 2026") {
		t.Errorf("ms RPC output2 mismatch: %s", msOut2)
	}

	// Verify splice-safety (backticks, ${, line breaks) and delimiter balance across uk/he/ms exact & regex patches.
	badVal := func(v string) bool { return strings.ContainsAny(v, "\"\\`\n\r") || strings.Contains(v, "${") }
	for _, set := range []struct {
		code       string
		exact      []staticReplacement
		patches    []l10nPatch
		maps       []map[string]string
		settingsIn string
		wantSnips  []string
	}{
		{
			code:       i18n.LangUk,
			exact:      l10nExactPatchesUk,
			patches:    l10nPatchesUk,
			maps:       []map[string]string{l10nAnywhereUk, l10nUIPropUk, l10nSafeUk, l10nHeaderPropUk},
			settingsIn: `const m=new Map(x.map(a=>[a.screen,a.label]));function fn(k){return m.get(k)??k}`,
			wantSnips:  []string{`Account:"Акаунт"`, `"щойно"`, `toLocaleDateString("uk-UA"`, "`Виконано ", `"Міркує…"`},
		},
		{
			code:       i18n.LangHe,
			exact:      l10nExactPatchesHe,
			patches:    l10nPatchesHe,
			maps:       []map[string]string{l10nAnywhereHe, l10nUIPropHe, l10nSafeHe, l10nHeaderPropHe},
			settingsIn: `const m=new Map(x.map(a=>[a.screen,a.label]));function fn(k){return m.get(k)??k}`,
			wantSnips:  []string{`Account:"חשבון"`, `"ממש עכשיו"`, `toLocaleDateString("he-IL"`, `"הורצה פקודה אחת"`, `"חושב…"`},
		},
		{
			code:       i18n.LangMs,
			exact:      l10nExactPatchesMs,
			patches:    l10nPatchesMs,
			maps:       []map[string]string{l10nAnywhereMs, l10nUIPropMs, l10nSafeMs, l10nHeaderPropMs},
			settingsIn: `const m=new Map(x.map(a=>[a.screen,a.label]));function fn(k){return m.get(k)??k}`,
			wantSnips:  []string{`Account:"Akaun"`, `"baru sahaja"`, `toLocaleDateString("ms-MY"`, "`Menjalankan ", `"Sedang berfikir…"`},
		},
	} {
		for _, m := range set.maps {
			for k, v := range m {
				if badVal(v) {
					t.Errorf("[%s] unsafe map value for %q: %q", set.code, k, v)
				}
			}
		}
		for _, r := range set.exact {
			if bytes.Count(r.old, []byte("{")) != bytes.Count(r.new, []byte("{")) ||
				bytes.Count(r.old, []byte("}")) != bytes.Count(r.new, []byte("}")) ||
				bytes.Count(r.old, []byte("[")) != bytes.Count(r.new, []byte("[")) ||
				bytes.Count(r.old, []byte("]")) != bytes.Count(r.new, []byte("]")) {
				t.Errorf("[%s] unbalanced exact patch delimiter: %q -> %q", set.code, string(r.old), string(r.new))
			}
		}
		for _, p := range set.patches {
			if strings.ContainsAny(p.repl, "\n\r") {
				t.Errorf("[%s] patch %q replacement contains newline", set.code, p.anchor)
			}
		}
		bundleSample := []byte(set.settingsIn + "\n" +
			`function rel(a){return a==="now"?"just now":` + "`${a} ago`" + `}` + "\n" +
			`const u = f?` + "`Updated ${a}`:`Updated ${b.toLocaleDateString(void 0, {month:\"short\",day:\"numeric\"})}, ${c}`" + `;` + "\n" +
			`const r = ` + "`${x.length===0?\"Ran\":\"ran\"} ${y.length===1?\"command\":\"commands\"}`" + `;` + "\n" +
			`const ch = ` + "`${n} ${n===1?\"file\":\"files\"} changed`" + `;` + "\n" +
			`function art(a,b){return a>0?a+b===1?"file":"files":b>0?b===1?"artifact":"artifacts":""}` + "\n" +
			`const bd = open?"Hide breakdown":` + "`Show ${items.length} breakdown${items.length===1?\"\":\"s\"}`" + `;` + "\n" +
			`const th = {thinkingLabel:"Thinking\u2026"};` + "\n")
		out := string(LocalizeMainJSForLang(bundleSample, set.code))
		for _, want := range set.wantSnips {
			if !strings.Contains(out, want) {
				t.Errorf("[%s] bundle patch output missing %q:\n%s", set.code, want, out)
			}
		}
	}
}
