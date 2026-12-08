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
	cases := []struct {
		name, in, want string
	}{
		{"positional child", `z.createElement(Btn,{onClick:f},"Cancel")`, `"取消"`},
		{"child after newline", "z.createElement(Btn,{onClick:f},\n    \"Cancel\")", `"取消"`},
		{"child after call", `z.createElement(Icon,{name:"add"}),"Add")`, `"添加"`},
		{"ui property", `{title:"Hooks",count:1}`, `"Hooks"`}, // identical in zh
		{"ternary then", `f(c?"Saving...":x)`, `"保存中..."`},
		{"ternary else", `f(c?"Foo":"Saving...")`, `"保存中..."`},
		{"fallback", `{content:a.tooltipContent??"Stop"}`, `"停止"`},
		{"arrow return", `getTabTitle:()=>"Preview"`, `"预览"`},
		{"default param", `({cancelLabel:l="Cancel"})`, `"取消"`},
		{"sentence as call arg", `toast("Copied to clipboard")`, `"已复制到剪贴板"`},
		{"compare untouched", `if(a==="Cancel"||b==="Saving...")`, `"Cancel"`},
		{"includes untouched", `e.message.includes("Terms of Service")`, `"Terms of Service"`},
		{"enum reverse map untouched", `X[X.Running=1]="Running"`, `"Running"`},
		{"non-ui property key untouched", `{kind:"Cancel"}`, `"Cancel"`},
		{"call arg word untouched", `track("Cancel")`, `"Cancel"`},
		{"object property key untouched (T2-014)", `const t={"Default Dark":"#111","Add Folder":"foo"};`, `"Add Folder":"foo"`},
		{"theme preset untouched everywhere (T2-014)", `switch(x){case"Default Dark":return"Default Light"}`, `"Default Dark"`},
		{"ternary branch still translated (T2-014)", `const x=cond?"Add Folder":"Cancel";`, `"添加目录"`},
		{"switch case legacy anywhere still translated", `switch(x){case"Add Folder":break}`, `"添加目录"`},
		{"System Prompt identifier untouched in array (T2-014)", `hideBreakdownForGroups:f=["System Prompt"]`, `["System Prompt"]`},
		{"System Prompt UI label translated (T2-014)", `{label:"System Prompt"}`, `{label:"系统提示词"}`},
	}
	for _, c := range cases {
		out := string(translateStringLiterals([]byte(c.in)))
		if !strings.Contains(out, c.want) {
			t.Errorf("%s: want %s in %q", c.name, c.want, out)
		}
	}
}

func TestTranslateLiteralKeepsNonDictionaryText(t *testing.T) {
	in := []byte(`a="x \" y",b='"Cancel"',c="Unknown Phrase Here"`)
	out := translateStringLiterals(in)
	if string(out) == string(in) {
		return
	}
	// the single-quoted '"Cancel"' is the only possible hit; it is a call-free literal context
	if !strings.Contains(string(out), `c="Unknown Phrase Here"`) {
		t.Fatalf("unrelated literal must be preserved: %q", out)
	}
}

func TestL10nPatches(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"thought for", "`Thought for ${Math.max(1,Number(b.seconds))}s`", "`已思考 ${Math.max(1,Number(b.seconds))} 秒`"},
		{"worked for", "`Worked for ${HK(a)}`", "`已工作 ${HK(a)}`"},
		{"see all", "`See all (${c})`", "`查看全部 (${c})`"},
		{"relative time suffix", `c.comparison>0?"in "+b:b+" ago"`, `c.comparison>0?b+"后":b+"前"`},
		{"date-fns minutes", `xMinutes:{one:"1 minute",other:"{{count}} minutes"}`, `{one:"1 分钟",other:"{{count}} 分钟"}`},
		{"thinking for", `z.createElement(z.Fragment,null,"Thinking for ",Math.max(1,b),"s")`, `"思考 ",Math.max(1,b),"秒"`},
		{"running/ran", `f=c?g?"Running":"running":g?"Ran":"ran"`, `f=c?g?"正在运行":"正在运行":g?"已运行":"已运行"`},
		{"files changed", "`${u} ${u===1?\"file\":\"files\"} changed`", "`${u} 个文件已更改`"},
		{"k8a relative time ago", `K8a=a=>{a=oF(a);return a==="now"?"just now":` + "`${a} ago`" + `}`, `K8a=a=>{a=oF(a);return a==="now"?"刚刚":` + "`${a}前`" + `}`},
		{"project sort & custom order", `const Zyd={last_updated:"Last Updated",custom:"Custom Order"},$yd={...Zyd,custom:"Manual Order"};B=B?"Sort Workspaces":"Sort Projects";`, `custom:"自定义排序"`},
		{"project menu dynamic labels", `c={pinLabel:h?` + "`${g?\"Unpin\":\"Pin\"} ${A.capitalized}`" + `:void 0,copyLabel:` + "`Copy ${A.capitalized} Name`" + `,settingsLabel:` + "`${A.capitalized} Settings`" + `,archiveLabel:` + "`Archive ${A.capitalized}`" + `,deleteLabel:` + "`Delete ${A.capitalized}`" + `}`, "copyLabel:`复制${A.capitalized}名称`,settingsLabel:`${A.capitalized}设置`,archiveLabel:`归档${A.capitalized}`,deleteLabel:`删除${A.capitalized}`"},
		{"wY project noun helper", `a?{lowercase:"workspace",lowercasePlural:"workspaces",capitalized:"Workspace"}:{lowercase:"project",lowercasePlural:"projects",capitalized:"Project"}`, `{lowercase:"工作区",lowercasePlural:"工作区",capitalized:"工作区"}:{lowercase:"项目",lowercasePlural:"项目",capitalized:"项目"}`},
		{"folder picker confirm", `w({path:S,mode:"confirm",message:` + "`The folder \\u201c${P}\\u201d does not exist. Would you like to create it?`" + `})`, "`文件夹“${P}”不存在，是否创建？`"},
		{"elapsed timer clock sync", `function Z_c(a){var b=Math.max(0,Math.floor(a/1E3));a=Math.floor(b/3600);var c=Math.floor(b%3600/60);b%=60;return a>0?` + "`${a}h ${c}m ${b}s`" + `:c>0?` + "`${c}m ${b}s`" + `:` + "`${b}s`" + `}const $_c=({startedAtMs:a})=>{var [b,c]=(0,F.useState)(()=>Date.now());qX(()=>c(Date.now()),1E3);return F.createElement("span",{"data-testid":"tool-group-elapsed"},Z_c(b-a))};`, "`${a}时${c}分${b}秒`:c>0?`${c}分${b}秒`:`${b}秒`"},
		{"elapsed timer serverNow", `const $_c=({startedAtMs:a})=>{var [b,c]=(0,F.useState)(()=>Date.now());qX(()=>c(Date.now()),1E3);return F.createElement("span",{"data-testid":"tool-group-elapsed"},Z_c(b-a))};`, `window.__mgyServerNow?window.__mgyServerNow():Date.now()`},
		{"thinking timer clock sync", `var [d,f]=(0,F.useState)(-1),g=a?.viewableAt;qX(()=>{if(g){let h=Number(g.seconds)*1E3+(g.nanos??0)/1E6;f(Math.floor((Date.now()-h)/1E3))}else f(-1)},b===void 0?1E3:null);`, `f(Math.floor(((window.__mgyServerNow?window.__mgyServerNow():Date.now())-h)/1E3))`},
		{"initial steps slice & pagination batch", `var Fmb={startIndex:-50},Gmb={startIndex:-1},Hmb={startIndex:0,endIndexExclusive:0},Imb={expansion:{minBatchSize:15,multiplier:.5,maxBatchSize:50}};`, `var Fmb={startIndex:-250},Gmb={startIndex:-1},Hmb={startIndex:0,endIndexExclusive:0},Imb={expansion:{minBatchSize:50,multiplier:1,maxBatchSize:250}};`},
		{"toolGroupCollapsible stable key", `n=TP(r[0]?.metadata);a.push({type:"toolGroupCollapsible",key:` + "`tools-${n>=0?n:`pos${q}`}`" + `,steps:r,debugMode:c,isActive:p,isRunning:m,focus:l.focus})`, `n=TP(r[r.length-1]?.metadata);a.push({type:"toolGroupCollapsible",key:m?"tools-active":` + "`tools-end-${n>=0?n:`pos${q}`}`" + `,steps:r,debugMode:c,isActive:p,isRunning:m,focus:l.focus})`},
		{"j4 initial expanded & opacity", `var [v,w]=(0,F.useState)(d);a=typeof a==="function"?a(v):a;var x=b??(typeof a==="string"?a:void 0);b=(0,F.useRef)(d);v&&(b.current=!0);var [y,z]=(0,F.useState)(!1);f!==void 0&&f!==y&&(z(f),w(f));var [L,M]=(0,F.useState)(d);(0,F.useEffect)(()=>{v?requestAnimationFrame(()=>M(!0)):M(!1)},[v]);`, `var [L,M]=(0,F.useState)(v);`},
		{"started subagents l10n", "d=`${c?\"Starting\":\"Started\"} ${b.length} subagents`", "d=`${c?\"正在启动\":\"已启动\"} ${b.length} 个子智能体`"},
		{"pin conversation & workspace menu labels", `ca={id:"pin",label:` + "`${D?\"Unpin\":\"Pin\"}${L?\" This Conversation\":\"\"}`" + `},ea={id:"pin-workspace",label:M?` + "`Unpin ${I.capitalized}`" + `:` + "`Pin Entire ${I.capitalized}`" + `}`, `label:` + "`${D?\"取消置顶\":\"置顶\"}${L?\"此会话\":\"\"}`" + `},ea={id:"pin-workspace",label:M?` + "`取消置顶${I.capitalized}`" + `:` + "`置顶整个${I.capitalized}`" + `}`},
		{"toggle sidebar tooltip", `F.createElement(XK,{id:w,place:"bottom-end"},"Toggle sidebar"),F.createElement(DY,{"aria-label":"Toggle sidebar"})`, `"切换侧边栏"`},
	}
	for _, c := range cases {
		out := string(LocalizeMainJS([]byte(c.in)))
		if !strings.Contains(out, c.want) {
			t.Errorf("%s: want %q in %q", c.name, c.want, out)
		}
	}
}

// Translations are spliced into JS string literals (and template literals), so a stray quote,
// backslash, backtick or line break would corrupt the whole 9MB bundle.
func TestL10nDictionariesAreSpliceSafe(t *testing.T) {
	bad := func(v string) bool { return strings.ContainsAny(v, "\"\\`\n\r") || strings.Contains(v, "${") }
	for name, m := range map[string]map[string]string{
		"l10nAnywhere": l10nAnywhere, "l10nUIProp": l10nUIProp, "l10nHeaderProp": l10nHeaderProp,
		"l10nSafe": l10nSafe, "l10nTern": l10nTern, "l10nStrict": l10nStrict,
		"l10nAnywhereTr": l10nAnywhereTr, "l10nUIPropTr": l10nUIPropTr, "l10nHeaderPropTr": l10nHeaderPropTr,
		"l10nAnywhereZhHant": l10nAnywhereZhHant, "l10nUIPropZhHant": l10nUIPropZhHant, "l10nSafeZhHant": l10nSafeZhHant,
		"l10nAnywhereJa": l10nAnywhereJa, "l10nUIPropJa": l10nUIPropJa, "l10nSafeJa": l10nSafeJa,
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
	for name, exactList := range map[string][]staticReplacement{
		"l10nExactPatches":       l10nExactPatches,
		"l10nExactPatchesZhHant": l10nExactPatchesZhHant,
		"l10nExactPatchesJa":     l10nExactPatchesJa,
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
		"l10nPatches":       l10nPatches,
		"l10nPatchesZhHant": l10nPatchesZhHant,
		"l10nPatchesJa":     l10nPatchesJa,
	} {
		for _, p := range patches {
			if strings.ContainsAny(p.repl, "\n\r") {
				t.Errorf("%s patch %q replacement contains a line break", name, p.anchor)
			}
		}
	}
	for _, p := range l10nPatchesTr {
		if strings.ContainsAny(p.repl, "\n\r") {
			t.Errorf("tr patch %q replacement contains a line break", p.anchor)
		}
	}
}

func TestLocalizeMainJSIsFast(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping 2MB JS localization perf test in short mode")
	}
	// ~2MB of filler plus a few literals: a linear pass must stay far below the former
	// per-rule ReplaceAll implementation (~10s for a 9.6MB bundle).
	filler := strings.Repeat(`var a=z.createElement("div",{className:"x"},b,"hello world"),c=f("some text");`, 25000)
	in := []byte(filler + `z.createElement(Btn,{},"Cancel")`)
	out := LocalizeMainJS(in)
	if !strings.HasSuffix(string(out), `"取消")`) {
		t.Fatalf("tail literal not translated")
	}
}

// TestLocalizeRealBundle is a developer aid: point L10N_MAIN_JS at a main.js fetched from the
// language server (curl -sk -H "x-codeium-csrf-token: ..." https://127.0.0.1:PORT/main.js) to
// check that the dictionaries still match the upstream bundle after an IDE upgrade.
// L10N_OUT, when set, receives the translated bundle (e.g. for `node --check`).
func TestLocalizeRealBundle(t *testing.T) {
	path := os.Getenv("L10N_MAIN_JS")
	if path == "" {
		t.Skip("set L10N_MAIN_JS to a real main.js to run")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Check onboarding regexes against real bundle
	if !reOnboardingNeedCheck.Match(data) {
		t.Errorf("reOnboardingNeedCheck did not match real bundle")
	}
	if !reHasOnboardingScreens.Match(data) {
		t.Errorf("reHasOnboardingScreens did not match real bundle")
	}

	// 2. Run L10n desktop pipeline across all 4 languages
	for _, lang := range []string{"zh", "zh-Hant", "ja", "en"} {
		start := time.Now()
		out := LocalizeMainJSForLang(data, lang)
		t.Logf("[%s] l10n pipeline %d -> %d bytes in %v", lang, len(data), len(out), time.Since(start))
		if lang == "zh" {
			for _, want := range []string{
				"已思考 ", `"后"`, "新建会话",
				`Object.hasOwn(l$b,k)?l$b[k]:void 0)||r.thinkingDisplayName`,
				`xhigh:"极高"`,
				"`步骤计划，已完成 ${",
				"今天想一起做点什么？",
				"选择项目，当前：",
				"分支，当前：",
			} {
				if !bytes.Contains(out, []byte(want)) {
					t.Errorf("[zh] expected translated bundle to contain %q", want)
				}
			}
			// T2-014: canonical theme keys & System Prompt must NOT be corrupted in maps/arrays
			for _, keep := range []string{
				`"Default Dark":`,
				`"Default Light":`,
				`["System Prompt"]`,
			} {
				if !bytes.Contains(out, []byte(keep)) {
					t.Errorf("[zh] T2-014 regression: expected %q preserved in bundle", keep)
				}
			}
		}
		if lang == "zh-Hant" {
			for _, want := range []string{
				"新增對話",
				"今天想一起打造什麼？",
				"選擇專案，目前：",
				"步驟計畫，已完成 ",
				`xhigh:"極高"`,
				`Object.hasOwn(l$b,k)?l$b[k]:void 0)||r.thinkingDisplayName`,
				"外觀",
				"一般",
			} {
				if !bytes.Contains(out, []byte(want)) {
					t.Errorf("[zh-Hant] expected translated bundle to contain %q", want)
				}
			}
		}
		if lang == "ja" {
			for _, want := range []string{
				"新しい会話",
				"今日は何を作りましょうか？",
				"プロジェクトを選択、現在：",
				"プラン、${",
				`xhigh:"極高"`,
				`Object.hasOwn(l$b,k)?l$b[k]:void 0)||r.thinkingDisplayName`,
				"外観",
				"一般",
			} {
				if !bytes.Contains(out, []byte(want)) {
					t.Errorf("[ja] expected translated bundle to contain %q", want)
				}
			}
		}
		if o := os.Getenv("L10N_OUT"); o != "" {
			outPath := o + "." + lang + ".js"
			if err := os.WriteFile(outPath, out, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}

	// Diagnostic count of l10nPatches matches on real bundle
	zhHits, zhMiss := 0, 0
	var missedAnchors []string
	for _, p := range l10nPatches {
		hit := false
		if p.re != nil {
			hit = p.re.Match(data)
		} else if p.anchor != "" {
			hit = bytes.Contains(data, []byte(p.anchor))
		}
		if hit {
			zhHits++
		} else {
			zhMiss++
			missedAnchors = append(missedAnchors, p.anchor)
		}
	}
	t.Logf("l10nPatches match rate on real bundle: %d/%d matched (%d missed)", zhHits, len(l10nPatches), zhMiss)
	if len(missedAnchors) > 0 {
		t.Logf("missed l10nPatches anchors: %q", missedAnchors)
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

func TestSettingsNavAndQuotaPatches(t *testing.T) {
	in := `const r6a=new Map(i6a.filter(a=>a.label!==void 0).map(a=>[a.screen,a.label]));function s6a(a){return r6a.get(a)??a};x=` + "`Resets in ${e}d`"
	out := string(LocalizeMainJS([]byte(in)))
	for _, want := range []string{`{Account:"账户与计划"`, `[a]??r6a.get(a)??a}`, "`距重置 ${e}d`"} {
		if !strings.Contains(out, want) {
			t.Errorf("want %q in %q", want, out)
		}
	}
	in229 := `const Xpb=new Map([...tpb.filter(a=>a.label!==void 0).map(a=>[a.screen,a.label]),["Provide Feedback","Give Feedback"]]);function VP(a){return Xpb.get(a)??a};`
	out229 := string(LocalizeMainJS([]byte(in229)))
	for _, want := range []string{`{Account:"账户与计划"`, `[a]??Xpb.get(a)??a}`} {
		if !strings.Contains(out229, want) {
			t.Errorf("want %q in %q", want, out229)
		}
	}
	in236 := `const P7b=new Map([...N7b.filter(a=>a.label!==void 0).map(a=>[a.screen,a.label]),["Provide Feedback","Provide Feedback"]]);function RW(a,{renameProjectsToWorkspaces:b=!1}={}){return b&&a==="Projects"?"Workspaces":P7b.get(a)??a};const s={title:"Orchestrator Settings",label:"Enable AI credit overages"};const p=J?` + "`Your plan: ${J}`" + `:"Your plan";const hb=U?"Workspaces":"Projects",kb=Z==="none"||Z==="status"||Z==="location"?"Conversations":hb;`
	out236 := string(LocalizeMainJS([]byte(in236)))
	for _, want := range []string{
		`{Account:"账户与计划"`,
		`[a]??P7b.get(a)??a}`,
		`title:"编排器设置 (Orchestrator)"`,
		`label:"启用 AI 点数超额抵扣"`,
		"`当前套餐：${J}`",
		`:"当前套餐"`,
		`?"工作区":"项目"`,
		`?"会话":hb`,
	} {
		if !strings.Contains(out236, want) {
			t.Errorf("v2.36 patch missing %q in %q", want, out236)
		}
	}
	inTools236 := "function Sjc(a,b){return c>0?c+d===1?\"file\":\"files\":d>0?d===1?\"artifact\":\"artifacts\":\"\"}\n" +
		"function W_c(a,b){if(x)return c?`Editing ${c}`:void 0;if(y)return c?`Reading ${c}`:void 0;if(z)return a?`Listing ${a}`:void 0;return a?`Searching ${a}`:void 0}\n" +
		"function X_c(){return c?c:d===\"edit\"?`Editing ${Sjc([a],b)}`:\"Exploring\";return\"Running command\"}\n" +
		"function Y_c(){b.length>0&&(b=Sjc(b,c),d.push(b?`Explored ${b}`:\"Explored\"));a.length>0&&d.push(`${d.length===0?\"Ran\":\"ran\"} ${a.length===1?\"command\":\"commands\"}`);f.length>0&&(c=Sjc(f,c),d.push(`${d.length===0?\"Edited\":\"edited\"} ${c}`));}"
	outTools236 := string(LocalizeMainJS([]byte(inTools236)))
	for _, want := range []string{
		"return c>0?`${c+d} 个文件`:d>0?`${d} 个产物`:\"\"",
		"`正在编辑 ${c}`",
		"`正在读取 ${c}`",
		"`正在列出 ${a}`",
		"`正在搜索 ${a}`",
		`:"正在探索"`,
		"b?`已探索 ${b}`:\"已探索\"",
		"`运行了 ${a.length} 条命令`",
		"`编辑了 ${c}`",
	} {
		if !strings.Contains(outTools236, want) {
			t.Errorf("v2.36 tool summary patch missing %q in %q", want, outTools236)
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

func TestL10nPatchesAndRPCTr(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"thought for", "`Thought for ${Math.max(1,Number(b.seconds))}s`", "`${Math.max(1,Number(b.seconds))} sn düşünüldü`"},
		{"worked for", "`Worked for ${HK(a)}`", "`${HK(a)} çalışıldı`"},
		{"see all", "`See all (${c})`", "`Tümünü gör (${c})`"},
		{"relative time suffix", `c.comparison>0?"in "+b:b+" ago"`, `c.comparison>0?b+" içinde":b+" önce"`},
		{"date-fns minutes", `xMinutes:{one:"1 minute",other:"{{count}} minutes"}`, `{one:"1 dakika",other:"{{count}} dakika"}`},
		{"thinking for", `z.createElement(z.Fragment,null,"Thinking for ",Math.max(1,b),"s")`, `"Düşünülüyor: ",Math.max(1,b)," sn"`},
		{"running/ran", `f=c?g?"Running":"running":g?"Ran":"ran"`, `f=c?g?"Çalışıyor":"çalışıyor":g?"Çalıştırıldı":"çalıştırıldı"`},
		{"files changed", "`${u} ${u===1?\"file\":\"files\"} changed`", "`${u} dosya değişti`"},
		{"settings nav", `const r6a=new Map(i6a.filter(a=>a.label!==void 0).map(a=>[a.screen,a.label]));function s6a(a){return r6a.get(a)??a};x=` + "`Resets in ${e}d`", `{Account:"Hesap"`},
		{"ui prop cancel", `z.createElement(Btn,{onClick:f},"Cancel")`, `"İptal"`},
		{"anywhere new conv", `const a="New Conversation";`, `"Yeni Sohbet"`},
		{"header prop workspaces", `{header:"Workspaces"}`, `"Çalışma Alanları"`},
	}
	for _, c := range cases {
		out := string(LocalizeMainJSForLang([]byte(c.in), "tr"))
		if !strings.Contains(out, c.want) {
			t.Errorf("%s: want %q in %q", c.name, c.want, out)
		}
	}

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
