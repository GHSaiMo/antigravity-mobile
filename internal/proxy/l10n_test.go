package proxy

import (
	"bytes"
	"strings"
	"testing"
)

func TestLocalizeMainJS(t *testing.T) {
	input := []byte(`const a = "New Conversation"; const b = { text: "Settings", tooltip:"Projects" }; const c = "Ask anything, @ to mention" + ", / for actions"; const d = "No Model Selected"; const e = "@import url('https://fonts.googleapis.com/css2');";`)
	output := LocalizeMainJS(input)

	if !bytes.Contains(output, []byte(`"新建会话"`)) {
		t.Errorf("expected output to contain '新建会话', got: %s", string(output))
	}
	if !bytes.Contains(output, []byte(`text: "系统设置"`)) {
		t.Errorf("expected output to contain 'text: \"系统设置\"', got: %s", string(output))
	}
	if !bytes.Contains(output, []byte(`tooltip:"工程项目"`)) {
		t.Errorf("expected output to contain 'tooltip:\"工程项目\"', got: %s", string(output))
	}
	if !bytes.Contains(output, []byte(`"输入任意内容，@ 提及"`)) {
		t.Errorf("expected output to contain '输入任意内容，@ 提及', got: %s", string(output))
	}
	if !bytes.Contains(output, []byte(`"，/ 触发指令"`)) {
		t.Errorf("expected output to contain '，/ 触发指令', got: %s", string(output))
	}
	if !bytes.Contains(output, []byte(`"未选择模型"`)) {
		t.Errorf("expected output to contain '未选择模型', got: %s", string(output))
	}
	if bytes.Contains(output, []byte(`@import url('https://fonts.googleapis.com/`)) {
		t.Errorf("expected fonts.googleapis.com to be stripped from output, got: %s", string(output))
	}
}

func TestLocalizeMainJS_DisposeGC(t *testing.T) {
	input := []byte(`_scheduleGc(a,b){b.gcTimer!==void 0&&clearTimeout(b.gcTimer);b.gcTimer=setTimeout(()=>{this.JSC$7815__states.get(a)===b&&b.holds<=0&&this._disposeEntry(a)},3E4)}`)
	output := LocalizeMainJS(input)
	if !bytes.Contains(output, []byte(`this._disposeEntry(a)},0)`)) {
		t.Fatalf("expected output to contain this._disposeEntry(a)},0), got: %s", string(output))
	}
	if bytes.Contains(output, []byte(`3E4`)) {
		t.Fatalf("expected 3E4 to be replaced with 0, got: %s", string(output))
	}
}

func TestLocalizeMainJS_DisposeGC_DifferentVar(t *testing.T) {
	input := []byte(`_scheduleGc(x,y){y.gcTimer!==void 0&&clearTimeout(y.gcTimer);y.gcTimer=setTimeout(()=>{this._states.get(x)===y&&y.holds<=0&&this._disposeEntry(x)},30000)}`)
	output := LocalizeMainJS(input)
	if !bytes.Contains(output, []byte(`this._disposeEntry(x)},0)`)) {
		t.Fatalf("expected output to contain this._disposeEntry(x)},0), got: %s", string(output))
	}
	if bytes.Contains(output, []byte(`30000`)) {
		t.Fatalf("expected 30000 to be replaced with 0, got: %s", string(output))
	}
}

func TestLocalizeMainJS_DisableOnboarding(t *testing.T) {
	input := []byte(`const a = "features:{onboarding:{feature:{enabled:!0,screens:[7]}}}"; const b = "onboarding:{feature:{enabled:!0,screens:[2,\n7,1,8]}"; const c = "q=!p?.length||p.includes(2);"; const d = "hasOnboardingScreens:f,";`)
	output := LocalizeMainJS(input)

	if bytes.Contains(output, []byte(`q=!p?.length||p.includes(2)`)) {
		t.Errorf("expected q=!p?.length||p.includes(2) to be replaced, got: %s", string(output))
	}
	if !bytes.Contains(output, []byte(`q=!1;`)) {
		t.Errorf("expected q=!1;, got: %s", string(output))
	}
	if bytes.Contains(output, []byte(`hasOnboardingScreens:f`)) {
		t.Errorf("expected hasOnboardingScreens:f to be replaced, got: %s", string(output))
	}
	if !bytes.Contains(output, []byte(`hasOnboardingScreens:!1,`)) {
		t.Errorf("expected hasOnboardingScreens:!1,, got: %s", string(output))
	}
	if bytes.Contains(output, []byte(`onboarding:{feature:{enabled:!0,screens:[7]}`)) {
		t.Errorf("expected onboarding screens:[7] to be disabled, got: %s", string(output))
	}
	if bytes.Contains(output, []byte(`onboarding:{feature:{enabled:!0,screens:[2,\n7,1,8]}`)) {
		t.Errorf("expected onboarding screens:[2,7,1,8] to be disabled, got: %s", string(output))
	}
	if !bytes.Contains(output, []byte(`onboarding:{feature:{enabled:!1,screens:[]}`)) {
		t.Errorf("expected onboarding to have enabled:!1, got: %s", string(output))
	}

	// Antigravity 2.37.0 renamed minified onboarding identifiers (p/c/g instead of q/p/f)
	input237 := []byte(`var p=!c?.length||c.includes(2);return{hasOnboardingScreens:g,foo:1};`)
	out237 := LocalizeMainJS(input237)
	if !bytes.Contains(out237, []byte(`var p=!1;`)) || !bytes.Contains(out237, []byte(`hasOnboardingScreens:!1,`)) {
		t.Errorf("2.37.0 onboarding patch failed, got: %s", string(out237))
	}
}

func TestLocalizeMainJS_V237FixesAndFourLangParity(t *testing.T) {
	// Covers T2-005 (l$b thinkingDisplayName, Plan ordering), T2-009 (zh-Hant & ja settings/home parity),
	// T2-010 (o6 greetings + ARIA labels), and T2-014 (theme preset keys & System Prompt).
	snippet := []byte(
		`const l$b={low:"Low",medium:"Medium",high:"High",xhigh:"Extra",max:"Max"};` +
			`q.set(k,r.thinkingDisplayName||(Object.hasOwn(l$b,k)?l$b[k]:void 0)||k);` +
			`const a1={"aria-label":` + "`Plan, ${b} of ${c} steps done`" + `};` +
			`const a2={"aria-label":` + "`${S.done} of ${S.total} steps done`" + `};` +
			`const o6=[{named:a=>` + "`Hey ${a}, what should we build today?`" + `,unnamed:"Hey there, what should we build today?"},{named:a=>` + "`Welcome back, ${a}. Where should we pick up?`" + `,unnamed:"Welcome back. Where should we pick up?"},{named:a=>` + "`Good to see you, ${a}. What's next?`" + `,unnamed:"Good to see you. What's next?"}];` +
			`const aria={"aria-label":` + "`Select project, current: ${od}`" + `,b:` + "`Branch, current: ${br}`" + `};` +
			`const hjc={close:"Close",add:"Add",toc:"Table of contents",arrow_back:"Back",refresh:"Refresh"};` +
			`function o3d(a){switch(a){case 2:return"Light";case 3:return"Dark";default:return"System"}}` +
			`const themes={"Default Dark":"#111","Default Light":"#fff","Tokyo Night":"#1a1b26"};` +
			`const hide={hideBreakdownForGroups:f=["System Prompt"],ui:{label:"System Prompt",description:"Customize the look and feel of the app."}};`,
	)

	// zh
	zhOut := string(LocalizeMainJSForLang(snippet, "zh"))
	for _, want := range []string{
		`xhigh:"极高"`,
		`(Object.hasOwn(l$b,k)?l$b[k]:void 0)||r.thinkingDisplayName`,
		"`步骤计划，已完成 ${b} / ${c} 步`",
		"`已完成 ${S.done} / ${S.total} 步`",
		"`你好 ${a}，今天想一起做点什么？`",
		`"你好，今天想一起做点什么？"`,
		"`选择项目，当前：${od}`",
		"`分支，当前：${br}`",
		`close:"关闭"`,
		`default:return"跟随系统"`,
		`"Default Dark":"#111"`,
		`"Default Light":"#fff"`,
		`"Tokyo Night":"#1a1b26"`,
		`["System Prompt"]`,
		`label:"系统提示词"`,
	} {
		if !strings.Contains(zhOut, want) {
			t.Errorf("[zh] missing %q in:\n%s", want, zhOut)
		}
	}
	if strings.Contains(zhOut, "Plan, 已完成") {
		t.Errorf("[zh] mixed-language Plan regression found: %s", zhOut)
	}

	// zh-Hant
	hantOut := string(LocalizeMainJSForLang(snippet, "zh-Hant"))
	for _, want := range []string{
		`xhigh:"極高"`,
		`(Object.hasOwn(l$b,k)?l$b[k]:void 0)||r.thinkingDisplayName`,
		"`步驟計畫，已完成 ${b} / ${c} 步`",
		"`你好 ${a}，今天想一起打造什麼？`",
		"`選擇專案，目前：${od}`",
		"`分支，目前：${br}`",
		`close:"關閉"`,
		`default:return"跟隨系統"`,
		`label:"系統提示詞"`,
	} {
		if !strings.Contains(hantOut, want) {
			t.Errorf("[zh-Hant] missing %q in:\n%s", want, hantOut)
		}
	}

	// ja
	jaOut := string(LocalizeMainJSForLang(snippet, "ja"))
	for _, want := range []string{
		`xhigh:"極高"`,
		`(Object.hasOwn(l$b,k)?l$b[k]:void 0)||r.thinkingDisplayName`,
		"`プラン、${b} / ${c} ステップ完了`",
		"`${a} さん、今日は何を作りましょうか？`",
		"`プロジェクトを選択、現在：${od}`",
		"`ブランチ、現在：${br}`",
		`close:"閉じる"`,
		`default:return"システム"`,
		`label:"システムプロンプト"`,
	} {
		if !strings.Contains(jaOut, want) {
			t.Errorf("[ja] missing %q in:\n%s", want, jaOut)
		}
	}

	// tr
	trOut := string(LocalizeMainJSForLang(snippet, "tr"))
	for _, want := range []string{
		`xhigh:"Ekstra"`,
		`(Object.hasOwn(l$b,k)?l$b[k]:void 0)||r.thinkingDisplayName`,
		"`Plan, ${b} / ${c} adım tamamlandı`",
		"`Merhaba ${a}, bugün ne inşa edelim?`",
		"`Proje seçin, mevcut: ${od}`",
		"`Dal, mevcut: ${br}`",
		`close:"Kapat"`,
		`default:return"Sistem"`,
		`["System Prompt"]`,
		`label:"Sistem İstemi"`,
	} {
		if !strings.Contains(trOut, want) {
			t.Errorf("[tr] missing %q in:\n%s", want, trOut)
		}
	}
}

func TestL10nDesktopBundleParityZhHantJaTr(t *testing.T) {
	if len(l10nExactPatchesTr) != len(l10nExactPatchesJa) || len(l10nExactPatchesTr) != len(l10nExactPatchesZhHant) {
		t.Fatalf("exact patch count mismatch: tr=%d ja=%d zhHant=%d", len(l10nExactPatchesTr), len(l10nExactPatchesJa), len(l10nExactPatchesZhHant))
	}
	for i := range l10nExactPatchesJa {
		if !bytes.Equal(l10nExactPatchesTr[i].old, l10nExactPatchesJa[i].old) {
			t.Errorf("exact patch[%d] old mismatch: tr=%q vs ja=%q", i, string(l10nExactPatchesTr[i].old), string(l10nExactPatchesJa[i].old))
		}
	}
	if len(l10nPatchesTr) != len(l10nPatchesJa) || len(l10nPatchesTr) != len(l10nPatchesZhHant) {
		t.Fatalf("regex/tpl patch count mismatch: tr=%d ja=%d zhHant=%d", len(l10nPatchesTr), len(l10nPatchesJa), len(l10nPatchesZhHant))
	}
	for i := range l10nPatchesJa {
		if l10nPatchesTr[i].anchor != l10nPatchesJa[i].anchor {
			t.Errorf("l10nPatch[%d] anchor mismatch: tr=%q vs ja=%q", i, l10nPatchesTr[i].anchor, l10nPatchesJa[i].anchor)
		}
	}
	checkMapParity := func(name string, jaMap, trMap, hantMap map[string]string) {
		for k := range jaMap {
			if v, ok := trMap[k]; !ok || strings.TrimSpace(v) == "" {
				t.Errorf("%s: missing or empty TR key %q", name, k)
			}
			if v, ok := hantMap[k]; !ok || strings.TrimSpace(v) == "" {
				t.Errorf("%s: missing or empty zh-Hant key %q", name, k)
			}
		}
		for k, v := range trMap {
			if _, ok := jaMap[k]; !ok {
				t.Errorf("%s: unexpected extra TR key %q", name, k)
			}
			if strings.ContainsAny(v, "\"\r\n\\") {
				t.Errorf("%s: TR value for %q is not splice-safe: %q", name, k, v)
			}
		}
	}
	checkMapParity("l10nAnywhere", l10nAnywhereJa, l10nAnywhereTr, l10nAnywhereZhHant)
	checkMapParity("l10nUIProp", l10nUIPropJa, l10nUIPropTr, l10nUIPropZhHant)
	checkMapParity("l10nSafe", l10nSafeJa, l10nSafeTr, l10nSafeZhHant)
	checkMapParity("l10nHeaderProp", l10nHeaderPropJa, l10nHeaderPropTr, l10nHeaderPropZhHant)
}

func TestLocalizeMainJS_GoogleFontsImportPreservesMermaidCSS(t *testing.T) {
	input := []byte(
		"function A7(a,b){return[\"<style>\",`  ${[`@import url('https://fonts.googleapis.com/css2?family=${encodeURIComponent(a)}:wght@400;500;600;700&amp;display=swap');`,...(b?[\"@import url('https://fonts.googleapis.com/css2?family=JetBrains+Mono:wght@400;500&amp;display=swap');\"]:[])].join(\"\\n  \")}`,`  text { font-family: '${a}', system-ui, sans-serif; }`,\"  svg {\\n    /* Derived from --bg and --fg */\\n    --_node-fill: var(--surface);\\n  }\\n\\x3c/style>\"].join(\"\\n\")}" +
			` const dq = '@import url("https://fonts.googleapis.com/css2?family=Inter");';` +
			` const unq = "@import url(https://fonts.googleapis.com/css2?family=Roboto);";`,
	)
	output := LocalizeMainJS(input)

	if bytes.Contains(output, []byte(`fonts.googleapis.com`)) {
		t.Fatalf("expected all Google Fonts @import URLs to be stripped, got: %s", string(output))
	}
	if bytes.Contains(output, []byte(`/* @import disabled */ /*`)) {
		t.Fatalf("must not leave an unclosed CSS comment after disabling @import, got: %s", string(output))
	}
	if opens, closes := bytes.Count(output, []byte("/*")), bytes.Count(output, []byte("*/")); opens != closes {
		t.Fatalf("unbalanced CSS comments (/*=%d, */=%d) in output: %s", opens, closes, string(output))
	}
	for _, want := range []string{
		"`/* @import disabled */`",
		`"/* @import disabled */"`,
		`text { font-family: '${a}', system-ui, sans-serif; }`,
		`svg {\n    /* Derived from --bg and --fg */\n    --_node-fill: var(--surface);`,
	} {
		if !bytes.Contains(output, []byte(want)) {
			t.Errorf("expected output to preserve %q, got: %s", want, string(output))
		}
	}
}

