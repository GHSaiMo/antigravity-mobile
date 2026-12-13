package proxy

import (
	"bytes"
	"fmt"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/i18n"
)

// legacyApplyPatchSet 用于在单测中校验新乒乓引擎与旧版逐条 bytes.ReplaceAll + regexp.ReplaceAll 的字节级完全等价性。
func legacyApplyPatchSet(data []byte, exacts []staticReplacement, patches []l10nPatch) []byte {
	out := append([]byte(nil), data...)
	for _, p := range exacts {
		if bytes.Contains(out, p.old) {
			out = bytes.ReplaceAll(out, p.old, p.new)
		}
	}
	for _, p := range patches {
		if p.window == 0 || p.anchor == "" {
			if p.anchor != "" && !bytes.Contains(out, []byte(p.anchor)) {
				continue
			}
			out = p.re.ReplaceAll(out, []byte(p.repl))
			continue
		}
		anchor := []byte(p.anchor)
		var buf []byte
		last, i := 0, 0
		for {
			j := bytes.Index(out[i:], anchor)
			if j < 0 {
				break
			}
			pos := i + j
			lo, hi := pos-p.window, pos+len(anchor)+p.window
			if lo < last {
				lo = last
			}
			if hi > len(out) {
				hi = len(out)
			}
			loc := p.re.FindSubmatchIndex(out[lo:hi])
			if loc == nil || lo+loc[1] <= pos {
				i = pos + len(anchor)
				continue
			}
			buf = append(buf, out[last:lo+loc[0]]...)
			buf = p.re.Expand(buf, []byte(p.repl), out[lo:hi], loc)
			last = lo + loc[1]
			i = last
		}
		if buf != nil {
			out = append(buf, out[last:]...)
		}
	}
	return out
}

// buildSyntheticPatchSample 构造覆盖全部 exact 规则、前缀/空前缀 tpl 规则和常见 rx 规则的测试样本。
func buildSyntheticPatchSample() []byte {
	var sb strings.Builder
	sb.WriteString(`const boot = "New Conversation";`)
	for _, e := range l10nExactPatches {
		sb.WriteString(";\n")
		sb.Write(e.old)
	}
	for idx, p := range l10nPatches {
		if len(p.tplParts) > 0 {
			sb.WriteString(";\nconst t")
			sb.WriteString(fmt.Sprintf("%d", idx))
			sb.WriteString("=`")
			for pi, part := range p.tplParts {
				if pi > 0 {
					sb.WriteString(fmt.Sprintf("${v%d}", pi))
				}
				sb.Write(part)
			}
			sb.WriteString("`")
		}
	}
	// 显式加入所有空前缀 tpl 规则、嵌套/诱饵/常见 rx 规则样本
	sb.WriteString(";\n")
	sb.WriteString("const emptyPrefix = [`${a} of ${b} steps done`, `${n} waiting on you`, `${n} needing your input`, `${n} background tasks`, `${n} subagents`, `${n} active conversations`, `${n} archived conversations`, `${n} MCP servers failed to start`, `${name} (Archived)`, `${pct} download progress`, `${hex} color picker`, `foo steps done decoy ${x} of ${y} steps done`];\n")
	sb.WriteString("const rxSamples = [`Toggle ${feat}`, `Restart ${svc}`, `Enable ${plug}`, `Error: ${msg}`, `Keep: ${item}`, a.thinkingDisplayName||(Object.hasOwn(b,c)?b[c]:void 0)];\n")
	return []byte(sb.String())
}

func TestL10nPatchEngine_ByteForByteParityAcrossAll19Languages(t *testing.T) {
	sample := buildSyntheticPatchSample()
	origCopy := append([]byte(nil), sample...)

	// 1. 简体中文
	wantZh := legacyApplyPatchSet(sample, l10nExactPatches, l10nPatches)
	gotZh := applyL10nPatches(sample)
	if !bytes.Equal(wantZh, gotZh) {
		t.Fatalf("[zh] byte-for-byte mismatch vs legacy engine (want len=%d, got len=%d)", len(wantZh), len(gotZh))
	}

	// 2. 其余 18 种语言全量校验
	allLangs := []string{
		i18n.LangZhHant, i18n.LangJa, i18n.LangTr, i18n.LangVi, i18n.LangKo,
		i18n.LangPtBR, i18n.LangRu, i18n.LangEs, i18n.LangDe, i18n.LangFr,
		i18n.LangId, i18n.LangTh, i18n.LangIt, i18n.LangPl, i18n.LangAr,
		i18n.LangUk, i18n.LangHe, i18n.LangMs,
	}
	for _, lang := range allLangs {
		bundle, ok := l10nLangBundles[lang]
		if !ok {
			t.Fatalf("missing bundle entry for lang %q", lang)
		}
		want := legacyApplyPatchSet(sample, bundle.exacts, bundle.patches)
		got := applyL10nPatchSet(sample, bundle.exacts, bundle.patches)
		if !bytes.Equal(want, got) {
			t.Fatalf("[%s] byte-for-byte mismatch vs legacy engine (want len=%d, got len=%d)", lang, len(want), len(got))
		}
	}

	// 3. 验证调用方原始输入切片绝未被就地修改
	if !bytes.Equal(sample, origCopy) {
		t.Fatal("input slice was mutated in place by l10n patch engine")
	}
}

func TestL10nPatchEngine_EdgeCasesAndZeroMatchNoAlloc(t *testing.T) {
	// 1. 自重叠前缀、含 '$' 替换串、越界槽位、未闭合 "${"、超长空前缀表达式
	cases := []struct {
		name  string
		patch l10nPatch
		input string
	}{
		{
			name:  "self_overlapping_prefix",
			patch: tpl("aa{}", "BB{1}"),
			input: "aaa${x} and aaaa${y}",
		},
		{
			name:  "dollar_in_replacement_falls_back_to_regexp",
			patch: tpl("Cost: {}", "价格: $$1 {1}"),
			input: "Cost: ${price}",
		},
		{
			name:  "out_of_range_slot_falls_back_to_regexp",
			patch: tpl("Item {}", "条目 {1}/{2}"),
			input: "Item ${id}",
		},
		{
			name:  "unclosed_placeholder_no_match",
			patch: tpl("Loading {}...", "加载 {1}..."),
			input: "Loading ${unclosed without closing brace",
		},
		{
			name:  "nested_dollar_brace_without_close_matches_like_regexp",
			patch: tpl("A{}B", "X{1}Y"),
			input: "A${fooA${bar}B",
		},
		{
			name:  "empty_prefix_long_expression_over_1024_bytes",
			patch: tpl("{} waiting on you", "{1} 等待您处理"),
			input: "${" + strings.Repeat("a", 1022) + "} waiting on you; ${" + strings.Repeat("b", 2048) + "} waiting on you",
		},
		{
			name:  "empty_prefix_multi_placeholder_over_1024_bytes",
			patch: tpl("{} of {} steps done", "已完成 {1} / {2} 步"),
			input: "`${" + strings.Repeat("a", 700) + "} of ${" + strings.Repeat("b", 700) + "} steps done`",
		},
		{
			name:  "ten_slot_template_parity",
			patch: tpl("P {} {} {} {} {} {} {} {} {} {} Q", "结果 {1}-{2}-{3}-{4}-{5}-{6}-{7}-{8}-{9}"),
			input: "P ${a} ${b} ${c} ${d} ${e} ${f} ${g} ${h} ${i} ${j} Q",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := []byte(tc.input)
			want := tc.patch.re.ReplaceAll(in, []byte(tc.patch.repl))
			got := tc.patch.apply(in)
			if !bytes.Equal(want, got) {
				t.Fatalf("mismatch:\nwant: %q\ngot:  %q", string(want), string(got))
			}
		})
	}

	// 1b. 对抗性重复未闭合前缀输入：必须保持线性时间（不能退化为 O(N^2)）并与正则结果完全一致
	t.Run("adversarial_repeated_open_placeholder_linear_time", func(t *testing.T) {
		p := tpl("Open {} skill", "打开 {1} 技能")
		in := []byte(strings.Repeat("Open ${", 100000) + "}!")
		start := time.Now()
		got := p.apply(in)
		elapsed := time.Since(start)
		if elapsed > 2*time.Second {
			t.Fatalf("adversarial applyTplInto took too long (%v), possible quadratic regression", elapsed)
		}
		if !bytes.Equal(got, in) {
			t.Fatal("expected non-matching adversarial input to remain unchanged")
		}
	})

	// 1b-2. 多槽位对抗输入触发 scannedBudget 回退 RE2：需保留先前已匹配结果并保持与正则完全一致
	t.Run("multi_slot_budget_fallback_preserves_prior_match", func(t *testing.T) {
		p := tpl("A{}B{}C", "X{1}Y{2}Z")
		in := []byte("A${ok1}B${ok2}C;" + strings.Repeat("A${", 250) + "}B${" + strings.Repeat("x", 64) + "}!")
		want := p.re.ReplaceAll(in, []byte(p.repl))
		var buf l10nPingPong
		buf.init(in)
		buf.applyPatchSet(nil, []l10nPatch{p})
		if !bytes.Equal(buf.cur, want) {
			t.Fatalf("budget fallback mismatch:\nwant: %q\ngot:  %q", string(want), string(buf.cur))
		}
	})

	// 1b-3. 空锚点窗口补丁安全回退至全量正则（绝不死循环）
	t.Run("empty_anchor_windowed_patch_falls_back_cleanly", func(t *testing.T) {
		p := l10nPatch{
			anchor: "",
			re:     regexp.MustCompile(`foo([0-9]+)`),
			repl:   `bar${1}`,
			window: 160,
		}
		in := []byte("x foo1 y foo22 z")
		want := p.re.ReplaceAll(in, []byte(p.repl))
		got := p.apply(in)
		if !bytes.Equal(got, want) {
			t.Fatalf("empty anchor windowed patch mismatch: got=%q want=%q", string(got), string(want))
		}
	})

	// 1c. replaceExactInto 空键回退标准库 bytes.ReplaceAll 语义（绝不死循环）
	t.Run("empty_exact_key_matches_stdlib", func(t *testing.T) {
		in := []byte("ab")
		got, changed := replaceExactInto(in, nil, nil, []byte("X"))
		want := bytes.ReplaceAll(in, nil, []byte("X"))
		if !changed || !bytes.Equal(got, want) {
			t.Fatalf("empty exact key mismatch: changed=%v got=%q want=%q", changed, string(got), string(want))
		}
	})

	// 1d. 独立端到端多语言预期验证 + 并发共享同一只读输入切片的竞态验证
	t.Run("independent_multilang_and_concurrent_shared_input", func(t *testing.T) {
		shared := []byte(`const a = "New Conversation"; const b = {text:"Settings"}; const c = ` + "`${n} waiting on you`" + `;`)
		sharedCopy := append([]byte(nil), shared...)

		wantSubstr := map[string]string{
			i18n.LangZh:     `"新建会话"`,
			i18n.LangZhHant: `"新增對話"`,
			i18n.LangJa:     `"新しい会話"`,
			i18n.LangDe:     `"Neuer Chat"`,
			i18n.LangAr:     `"محادثة جديدة"`,
		}
		var wg sync.WaitGroup
		for lang, substr := range wantSubstr {
			wg.Add(1)
			go func(l, want string) {
				defer wg.Done()
				out := LocalizeMainJSForLang(shared, l)
				if !bytes.Contains(out, []byte(want)) {
					t.Errorf("[%s] expected output to contain %q, got: %s", l, want, string(out))
				}
			}(lang, substr)
		}
		wg.Wait()
		if !bytes.Equal(shared, sharedCopy) {
			t.Fatal("shared input slice was mutated during concurrent localization")
		}
	})

	// 2. 全程无命中输入：PatchMainJS 与 applyL10nPatches 均零拷贝、零分配返回原切片
	inert := bytes.Repeat([]byte("const x = 1234567890;\n"), 4096)
	inertCopy := append([]byte(nil), inert...)
	if out := PatchMainJS(inert); len(out) != len(inert) || &out[0] != &inert[0] {
		t.Fatalf("expected PatchMainJS no-match to return original backing slice unchanged (len=%d)", len(out))
	}
	if out := applyL10nPatches(inert); len(out) != len(inert) || &out[0] != &inert[0] {
		t.Fatalf("expected applyL10nPatches no-match to return original backing slice unchanged (len=%d)", len(out))
	}
	// testing.AllocsPerRun counts process-wide MemStats.Mallocs; in full-package `go test ./...`
	// runs, detached background goroutines from earlier proxy tests can briefly allocate during
	// a long scan. Use a compact inert slice and take the minimum across a few short attempts so
	// real unconditional allocations still fail 100% while background goroutine wakeups don't flake CI.
	compactInert := bytes.Repeat([]byte("const x = 1234567890;\n"), 64)
	assertZeroAllocs := func(name string, fn func([]byte) []byte) {
		t.Helper()
		minAllocs := -1.0
		for attempt := 0; attempt < 5; attempt++ {
			allocs := testing.AllocsPerRun(10, func() {
				out := fn(compactInert)
				if len(out) != len(compactInert) || &out[0] != &compactInert[0] {
					t.Fatalf("%s returned unexpected slice (len=%d)", name, len(out))
				}
			})
			if allocs == 0 {
				return
			}
			if minAllocs < 0 || allocs < minAllocs {
				minAllocs = allocs
			}
			runtime.Gosched()
		}
		t.Fatalf("expected 0 allocs on no-match %s, got min %.2f across 5 attempts", name, minAllocs)
	}
	assertZeroAllocs("PatchMainJS", PatchMainJS)
	assertZeroAllocs("applyL10nPatches", applyL10nPatches)
	if !bytes.Equal(inert, inertCopy) {
		t.Fatal("inert input slice was mutated")
	}
}

func BenchmarkLocalizeMainJS_13MiB(b *testing.B) {
	// 构造 ~13 MiB 模拟真实桌面端 main.js（嵌入全部 exact/tpl/rx 样本与常见 UI 字面量）
	sample := buildSyntheticPatchSample()
	patchSnippet := []byte(`@import url('https://fonts.googleapis.com/css2?family=Inter');` +
		`_scheduleGc(a,b){b.gcTimer=setTimeout(()=>{this._disposeEntry(a)},3E4)}` +
		`var p=!c?.length||c.includes(2);return{hasOnboardingScreens:g};` +
		`const u={text:"Settings",tooltip:"Projects",label:"System Prompt",title:"New Conversation"};`)
	filler := bytes.Repeat([]byte("function noop(a,b){return a+b;}\n"), 2048)

	var bundle bytes.Buffer
	bundle.Grow(13*1024*1024 + 64*1024)
	bundle.Write(patchSnippet)
	bundle.Write(sample)
	for bundle.Len() < 13*1024*1024 {
		bundle.Write(filler)
	}
	data := bundle.Bytes()

	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := LocalizeMainJSForLang(data, i18n.LangZh)
		if len(out) == 0 {
			b.Fatal("empty output")
		}
	}
}
