package proxy

import (
	"testing"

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
