package proxy

import (
	"bytes"
	"encoding/binary"
	"os"
	"strings"
	"testing"
	"time"
)

func TestTranslateLiteralContexts(t *testing.T) {
	// Exercise translateStringLiteralsWithMaps context sensitivity against the active Arabic fallback maps.
	cases := []struct {
		name, in, want string
	}{
		{"positional child", `z.createElement(Btn,{onClick:f},"Cancel")`, `"إلغاء"`},
		{"child after newline", "z.createElement(Btn,{onClick:f},\n    \"Cancel\")", `"إلغاء"`},
		{"child after call", `z.createElement(Icon,{name:"check"}),"Confirm")`, `"تأكيد"`},
		{"ternary then", `f(c?"Generating...":x)`, `"جارٍ الإنشاء..."`},
		{"ternary else", `f(c?"Foo":"Generating...")`, `"جارٍ الإنشاء..."`},
		{"fallback", `{content:a.tooltipContent??"Refresh"}`, `"تحديث"`},
		{"arrow return", `getTabTitle:()=>"Overview"`, `"نظرة عامة"`},
		{"default param", `({cancelLabel:l="Cancel"})`, `"إلغاء"`},
		{"sentence as call arg", `toast("Your plan has been updated.")`, `"تم تحديث باقتك."`},
		{"compare untouched", `if(a==="Cancel"||b==="Generating...")`, `"Cancel"`},
		{"includes untouched", `e.message.includes("Terms of Service")`, `"Terms of Service"`},
		{"enum reverse map untouched", `X[X.Running=1]="Running"`, `"Running"`},
		{"non-ui property key untouched", `{kind:"Cancel"}`, `"Cancel"`},
		{"call arg word untouched", `track("Cancel")`, `"Cancel"`},
		{"object property key untouched (T2-014)", `const t={"Default Dark":"#111","Add Folder":"foo"};`, `"Add Folder":"foo"`},
		{"theme preset untouched everywhere (T2-014)", `switch(x){case"Default Dark":return"Default Light"}`, `"Default Dark"`},
		{"ternary branch still translated (T2-014)", `const x=cond?"Add Folder":"Cancel";`, `"إضافة مجلد"`},
		{"switch case legacy anywhere still translated", `switch(x){case"Add Folder":break}`, `"إضافة مجلد"`},
		{"System Prompt identifier untouched in array (T2-014)", `hideBreakdownForGroups:f=["System Prompt"]`, `["System Prompt"]`},
		{"System Prompt UI label translated (T2-014)", `{label:"System Prompt"}`, `{label:"موجّه النظام"}`},
	}
	for _, c := range cases {
		out := string(translateStringLiteralsWithMaps([]byte(c.in), l10nAnywhereAr, l10nUIPropAr, l10nHeaderPropAr, l10nSafeAr))
		if !strings.Contains(out, c.want) {
			t.Errorf("%s: want %s in %q", c.name, c.want, out)
		}
	}
}

func TestTranslateLiteralKeepsNonDictionaryText(t *testing.T) {
	in := []byte(`a="x \" y",b='"Cancel"',c="Unknown Phrase Here"`)
	out := translateStringLiteralsWithMaps(in, l10nAnywhereAr, l10nUIPropAr, l10nHeaderPropAr, l10nSafeAr)
	if string(out) == string(in) {
		return
	}
	if !strings.Contains(string(out), `c="Unknown Phrase Here"`) {
		t.Fatalf("unrelated literal must be preserved: %q", out)
	}
}

func TestPatchMainJS_RuntimeAndClockSyncAcrossAllLocales(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"elapsed timer serverNow", `const $_c=({startedAtMs:a})=>{var [b,c]=(0,F.useState)(()=>Date.now());qX(()=>c(Date.now()),1E3);return F.createElement("span",{"data-testid":"tool-group-elapsed"},Z_c(b-a))};`, `window.__mgyServerNow?window.__mgyServerNow():Date.now()`},
		{"thinking timer clock sync", `var [d,f]=(0,F.useState)(-1),g=a?.viewableAt;qX(()=>{if(g){let h=Number(g.seconds)*1E3+(g.nanos??0)/1E6;f(Math.floor((Date.now()-h)/1E3))}else f(-1)},b===void 0?1E3:null);`, `f(Math.floor(((window.__mgyServerNow?window.__mgyServerNow():Date.now())-h)/1E3))`},
		{"initial steps slice & pagination batch", `var Fmb={startIndex:-50},Gmb={startIndex:-1},Hmb={startIndex:0,endIndexExclusive:0},Imb={expansion:{minBatchSize:15,multiplier:.5,maxBatchSize:50}};`, `var Fmb={startIndex:-250},Gmb={startIndex:-1},Hmb={startIndex:0,endIndexExclusive:0},Imb={expansion:{minBatchSize:50,multiplier:1,maxBatchSize:250}};`},
		{"toolGroupCollapsible stable key", `n=TP(r[0]?.metadata);a.push({type:"toolGroupCollapsible",key:` + "`tools-${n>=0?n:`pos${q}`}`" + `,steps:r,debugMode:c,isActive:p,isRunning:m,focus:l.focus})`, `n=TP(r[r.length-1]?.metadata);a.push({type:"toolGroupCollapsible",key:m?"tools-active":` + "`tools-end-${n>=0?n:`pos${q}`}`" + `,steps:r,debugMode:c,isActive:p,isRunning:m,focus:l.focus})`},
		{"j4 initial expanded & opacity", `var [v,w]=(0,F.useState)(d);a=typeof a==="function"?a(v):a;var x=b??(typeof a==="string"?a:void 0);b=(0,F.useRef)(d);v&&(b.current=!0);var [y,z]=(0,F.useState)(!1);f!==void 0&&f!==y&&(z(f),w(f));var [L,M]=(0,F.useState)(d);(0,F.useEffect)(()=>{v?requestAnimationFrame(()=>M(!0)):M(!1)},[v]);`, `var [L,M]=(0,F.useState)(v);`},
	}
	for _, lang := range []string{"en", "zh", "ja", "ar", "he"} {
		for _, c := range cases {
			out := string(LocalizeMainJSForLang([]byte(c.in), lang))
			if !strings.Contains(out, c.want) {
				t.Errorf("[%s] %s: want %q in %q", lang, c.name, c.want, out)
			}
		}
	}
}

// Translations are spliced into JS string literals (and template literals), so a stray quote,
// backslash, backtick or line break would corrupt the whole bundle.
func TestL10nDictionariesAreSpliceSafe(t *testing.T) {
	bad := func(v string) bool { return strings.ContainsAny(v, "\"\\`\n\r") || strings.Contains(v, "${") }
	for name, m := range map[string]map[string]string{
		"l10nAnywhereAr": l10nAnywhereAr, "l10nUIPropAr": l10nUIPropAr, "l10nHeaderPropAr": l10nHeaderPropAr, "l10nSafeAr": l10nSafeAr,
		"l10nAnywhereHe": l10nAnywhereHe, "l10nUIPropHe": l10nUIPropHe, "l10nHeaderPropHe": l10nHeaderPropHe, "l10nSafeHe": l10nSafeHe,
	} {
		for k, v := range m {
			if k == "" || v == "" {
				t.Errorf("%s: empty key or value for %q", name, k)
			}
			if bad(v) {
				t.Errorf("%s[%q] = %q contains a character unsafe inside a JS literal", name, k, v)
			}
		}
	}
	for lang, m := range nativeDesktopI18nSupplements {
		for k, v := range m {
			if k == "" || v == "" {
				t.Errorf("nativeDesktopI18nSupplements[%s]: empty key or value for %q", lang, k)
			}
		}
	}
	for name, exactList := range map[string][]staticReplacement{
		"l10nExactPatchesAr": l10nExactPatchesAr,
		"l10nExactPatchesHe": l10nExactPatchesHe,
	} {
		for _, r := range exactList {
			if bytes.Count(r.old, []byte("{")) != bytes.Count(r.new, []byte("{")) ||
				bytes.Count(r.old, []byte("}")) != bytes.Count(r.new, []byte("}")) ||
				bytes.Count(r.old, []byte("[")) != bytes.Count(r.new, []byte("[")) ||
				bytes.Count(r.old, []byte("]")) != bytes.Count(r.new, []byte("]")) {
				t.Errorf("%s unbalanced delimiter in replacement %q -> %q", name, string(r.old), string(r.new))
			}
		}
	}
	for name, patches := range map[string][]l10nPatch{
		"l10nPatchesAr": l10nPatchesAr,
		"l10nPatchesHe": l10nPatchesHe,
	} {
		for _, p := range patches {
			if strings.ContainsAny(p.repl, "\n\r") {
				t.Errorf("%s patch %q replacement contains a line break", name, p.anchor)
			}
		}
	}
}

func TestLocalizeMainJSIsFast(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping 2MB JS localization perf test in short mode")
	}
	filler := strings.Repeat(`var a=z.createElement("div",{className:"x"},b,"hello world"),c=f("some text");`, 25000)
	in := []byte(filler + `z.createElement(Btn,{},"Cancel")`)
	out := LocalizeMainJSForLang(in, "ar")
	if !strings.HasSuffix(string(out), `"إلغاء")`) {
		t.Fatalf("tail literal not translated")
	}
}

// TestLocalizeRealBundle is a developer aid: point L10N_MAIN_JS at a main.js fetched from the
// language server to verify runtime patches and ar/he fallback bundles against a live bundle.
func TestLocalizeRealBundle(t *testing.T) {
	path := os.Getenv("L10N_MAIN_JS")
	if path == "" {
		t.Skip("set L10N_MAIN_JS to a real main.js to run")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if !reOnboardingNeedCheck.Match(data) {
		t.Errorf("reOnboardingNeedCheck did not match real bundle")
	}
	if !reHasOnboardingScreens.Match(data) {
		t.Errorf("reHasOnboardingScreens did not match real bundle")
	}

	for _, lang := range []string{"zh", "en", "ar", "he"} {
		start := time.Now()
		out := LocalizeMainJSForLang(data, lang)
		t.Logf("[%s] l10n pipeline %d -> %d bytes in %v", lang, len(data), len(out), time.Since(start))
		if o := os.Getenv("L10N_OUT"); o != "" {
			outPath := o + "." + lang + ".js"
			if err := os.WriteFile(outPath, out, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestLocalizeRPCResponse(t *testing.T) {
	in := []byte(`{"response":{"groups":[{"displayName":"Gemini Models", "description":"Models within this group: Gemini Flash, Gemini Pro", "buckets":[{"displayName":"Weekly Limit Remaining", "description":"You have used some of your weekly limit, it will fully refresh in 3 days, 17 hours.", "window":"weekly"},{"displayName":"Five Hour Limit Remaining","description":"You have used some of your 5-hour limit, it will fully refresh in 4 hours."}]}]},"label":"Gemini 3.1 Pro (High)","tagTitle":"Notice","tagDescription":"Sonnet 5.5 is now available on paid Pro and Ultra plans. Third-party model access will no longer be available on your current plan starting on November 2, 2026.","upgradeSubscriptionText":"You can upgrade to a Google AI Ultra plan to receive higher rate limits.","name":"Recommended"}`)
	out := string(LocalizeRPCResponse("/exa.language_server_pb.LanguageServerService/RetrieveUserQuotaSummary", in))
	for _, want := range []string{
		`"displayName":"Gemini 模型群"`, `"每周剩余额度"`, `"5小时剩余额度"`, `将在 3 天 17 小时 后完全刷新`, `将在 4 小时 后完全刷新`,
		`该分组包含的模型：Gemini Flash, Gemini Pro`,
		`"label":"Gemini 3.1 Pro (High)"`, // model labels are identifiers: untouched
	} {
		if !strings.Contains(out, want) {
			t.Errorf("want %s in %s", want, out)
		}
	}
	for _, keep := range []string{`"name":"Recommended"`, `"upgradeSubscriptionText":"You can upgrade`} {
		if !strings.Contains(out, keep) {
			t.Errorf("%s is read by the workbench and must stay untranslated: %s", keep, out)
		}
	}
	for _, p := range []string{"/x/GetCascadeTrajectory", "/x/GetUserStatus", "/x/GetCascadeModelConfigData"} {
		if got := LocalizeRPCResponse(p, in); string(got) != string(in) {
			t.Errorf("%s must not be rewritten", p)
		}
	}
	if got := LocalizeRPCResponse("/x/GetCascadeTrajectory", in); string(got) != string(in) {
		t.Error("non-allowlisted RPC must not be rewritten")
	}
}

func TestSettingsNavAndToolPatchesAr(t *testing.T) {
	in := `const r6a=new Map(i6a.filter(a=>a.label!==void 0).map(a=>[a.screen,a.label]));function s6a(a){return r6a.get(a)??a};x=` + "`Resets in ${e}d`"
	out := string(LocalizeMainJSForLang([]byte(in), "ar"))
	for _, want := range []string{`{Account:"الحساب"`, `[a]??r6a.get(a)??a}`} {
		if !strings.Contains(out, want) {
			t.Errorf("want %q in %q", want, out)
		}
	}
}

func TestLocalizeConnectEnvelopes(t *testing.T) {
	payload := []byte(`{"response":{"groups":[{"displayName":"Gemini Models"}]}}`)
	frame := func(flags byte, p []byte) []byte {
		h := []byte{flags, 0, 0, 0, 0}
		binary.BigEndian.PutUint32(h[1:], uint32(len(p)))
		return append(h, p...)
	}
	body := append(frame(0, payload), frame(2, []byte(`{}`))...)
	out := localizeConnectEnvelopes("/x/RetrieveUserQuotaSummary", body)
	n := int(binary.BigEndian.Uint32(out[1:5]))
	if got := string(out[5 : 5+n]); !strings.Contains(got, "Gemini 模型群") {
		t.Fatalf("payload not translated: %s", got)
	}
	// the length prefix must match the rewritten payload, and the trailer frame must survive
	rest := out[5+n:]
	if len(rest) != 5+2 || rest[0] != 2 || string(rest[5:]) != "{}" {
		t.Fatalf("trailer frame mangled: %v", rest)
	}
	if got := localizeConnectEnvelopes("/x/RetrieveUserQuotaSummary", payload); string(got) != string(payload) {
		t.Fatal("malformed envelope must be returned untouched")
	}
}

func TestL10nRPCTr(t *testing.T) {
	rpcIn := []byte(`{"response":{"groups":[{"displayName":"Gemini Models", "description":"Models within this group: Gemini Flash, Gemini Pro", "buckets":[{"displayName":"Weekly Limit Remaining", "description":"You have used some of your weekly limit, it will fully refresh in 3 days, 17 hours.", "window":"weekly"},{"displayName":"Five Hour Limit Remaining","description":"You have used all of your 5-hour limit, it will fully refresh in 4 hours."}]}]},"label":"Gemini 3.1 Pro (High)","tagTitle":"Notice","tagDescription":"Sonnet 5.5 is now available on paid Pro and Ultra plans. Third-party model access will no longer be available on your current plan starting on November 2, 2026.","name":"Recommended"}`)
	rpcOut := string(LocalizeRPCResponseForLang("/exa.language_server_pb.LanguageServerService/RetrieveUserQuotaSummary", rpcIn, "tr"))
	for _, want := range []string{
		`"displayName":"Gemini Modelleri"`,
		`"Kalan Haftalık Limit"`,
		`"Kalan 5 Saatlik Limit"`,
		`Haftalık limitinizin bir kısmını kullandınız, 3 gün 17 saat içinde tamamen yenilenecek.`,
		`5 saatlik limitinizin tamamını kullandınız, 4 saat içinde tamamen yenilenecek.`,
		`Bu gruptaki modeller: Gemini Flash, Gemini Pro`,
		`2 Kasım 2026 tarihinden itibaren mevcut planınızda üçüncü taraf model erişimi sona erecektir.`,
		`"label":"Gemini 3.1 Pro (High)"`,
		`"name":"Recommended"`,
	} {
		if !strings.Contains(rpcOut, want) {
			t.Errorf("tr rpc: want %q in %s", want, rpcOut)
		}
	}
}
