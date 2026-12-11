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
	}

	forbidden := []string{"reverse proxy", "proxy inverse", "proxy inverso", "odwrotne proxy", "بروكسي عكسي", "وكيل عكسي", "反代", "封号", "account ban", "blocco account", "blokada konta", "حظر الحساب", "تجميد الحساب", "حظر", "pilule", "gélule", "capsule"}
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
