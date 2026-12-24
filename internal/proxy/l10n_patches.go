package proxy

import (
	"bytes"
	"regexp"
	"strings"
)

// Patches for text the bundle assembles at runtime (template literals, pluralisation
// tables, date-fns locale data). Each patch has a cheap literal anchor so the regexp only
// runs when its anchor occurs. They match raw (untranslated) upstream source and run
// before the literal pass.

type staticReplacement struct {
	old []byte
	new []byte
}

type tplReplSeg struct {
	lit  []byte
	slot int // 0 表示字面量 lit；1..9 表示第 slot 个 ${...} 捕获槽
}

type l10nPatch struct {
	anchor string
	re     *regexp.Regexp
	repl   string
	// window > 0: the pattern has no literal prefix, so run it only on the bytes around each
	// occurrence of anchor ([pos-window, pos+window]) instead of scanning the whole bundle.
	window int

	// 预计算字段：避免热路径反复 string->[]byte 分配，并支持模板规则的零正则字节扫描与空前缀锚定窗口匹配。
	anchorBytes []byte
	replBytes   []byte
	tplParts    [][]byte
	tplSegs     []tplReplSeg
}

// parseTplReplSegments 解析 tpl 替换串中的 {1}..{9} 占位槽。
// 若替换串含 '$'（可能涉及 regexp.Expand 特殊语义）或引用越界槽位，返回 ok=false 回退正则路径。
func parseTplReplSegments(zh string, maxSlot int) ([]tplReplSeg, bool) {
	if strings.ContainsRune(zh, '$') {
		return nil, false
	}
	var segs []tplReplSeg
	litStart := 0
	for i := 0; i < len(zh); i++ {
		if zh[i] == '{' && i+2 < len(zh) && zh[i+1] >= '1' && zh[i+1] <= '9' && zh[i+2] == '}' {
			slot := int(zh[i+1] - '0')
			if slot > maxSlot {
				return nil, false
			}
			if i > litStart {
				segs = append(segs, tplReplSeg{lit: []byte(zh[litStart:i])})
			}
			segs = append(segs, tplReplSeg{slot: slot})
			i += 2
			litStart = i + 1
		}
	}
	if litStart < len(zh) {
		segs = append(segs, tplReplSeg{lit: []byte(zh[litStart:])})
	}
	return segs, true
}

// tpl builds a patch from a template-literal text: every "{}" in en matches a JS
// "${...}" placeholder, and "{n}" in zh re-inserts the n-th captured placeholder.
func tpl(en, zh string) l10nPatch {
	parts := strings.Split(en, "{}")
	var sb strings.Builder
	for i, p := range parts {
		if i > 0 {
			sb.WriteString(`(\$\{[^}]*\})`)
		}
		sb.WriteString(regexp.QuoteMeta(p))
	}
	repl := zh
	for n := 9; n >= 1; n-- {
		repl = strings.ReplaceAll(repl, "{"+string(rune('0'+n))+"}", "${"+string(rune('0'+n))+"}")
	}
	patch := l10nPatch{
		anchor:    parts[0],
		re:        regexp.MustCompile(sb.String()),
		repl:      repl,
		replBytes: []byte(repl),
	}

	// 前缀非空且槽位 <= 9：启用零正则直接字节扫描（与 QuoteMeta(parts[0])(\$\{[^}]*\})... 完全等价）。
	if len(parts[0]) > 0 && len(parts)-1 <= 9 {
		if segs, ok := parseTplReplSegments(zh, len(parts)-1); ok {
			byteParts := make([][]byte, len(parts))
			for i, s := range parts {
				byteParts[i] = []byte(s)
			}
			patch.anchorBytes = byteParts[0]
			patch.tplParts = byteParts
			patch.tplSegs = segs
			return patch
		}
		patch.anchorBytes = []byte(parts[0])
		return patch
	}

	// 前缀为空或超过 9 个占位槽（如 "{} of {} steps done"）：选取最长的非空字面量片段作为预过滤锚点，
	// 保持 window == 0 走全量正则 + 乒乓缓冲，既避免无命中时的无效扫描与拷贝，又完整保留任意长度表达式的字节级等价语义。
	best := ""
	for _, s := range parts {
		if len(s) > len(best) {
			best = s
		}
	}
	if best != "" {
		patch.anchorBytes = []byte(best)
	}
	return patch
}

func rx(anchor, pattern, repl string) l10nPatch {
	return l10nPatch{
		anchor:      anchor,
		re:          regexp.MustCompile(pattern),
		repl:        repl,
		window:      160,
		anchorBytes: []byte(anchor),
		replBytes:   []byte(repl),
	}
}

func ensureL10nScratch(dst []byte, srcLen int) []byte {
	if dst == nil {
		want := srcLen + srcLen/8
		if want < 64 {
			want = 64
		}
		return make([]byte, 0, want)
	}
	if cap(dst) < srcLen {
		want := srcLen + srcLen/8
		if want < 64 {
			want = 64
		}
		return make([]byte, 0, want)
	}
	return dst[:0]
}

// l10nPingPong 在整条桌面包补丁链路（PatchMainJS -> exact/tpl/rx 规则 -> 字符串字面量翻译）
// 之间复用最多两块乒乓缓冲，避免数百条规则每命中一次就整份拷贝 13+ MB 的 main.js。
// 调用方传入的原始切片始终保持只读，绝不就地覆写。
type l10nPingPong struct {
	cur      []byte
	scratch  []byte
	curOwned bool
}

func (b *l10nPingPong) init(src []byte) {
	b.cur = src
	b.scratch = nil
	b.curOwned = false
}

func (b *l10nPingPong) commit(out []byte) {
	if b.curOwned {
		b.scratch = b.cur[:0]
	} else {
		b.scratch = nil
		b.curOwned = true
	}
	b.cur = out
}

func (b *l10nPingPong) replaceExact(old, repl []byte) bool {
	out, changed := replaceExactInto(b.cur, b.scratch, old, repl)
	if changed {
		b.commit(out)
	}
	return changed
}

func (b *l10nPingPong) replaceRegexp(re *regexp.Regexp, anchor, repl []byte) bool {
	out, changed := replaceRegexpFullInto(b.cur, b.scratch, re, anchor, repl)
	if changed {
		b.commit(out)
	}
	return changed
}

func (b *l10nPingPong) replaceRegexpWindowed(re *regexp.Regexp, anchor, repl []byte, window int) bool {
	out, changed := replaceRegexpWindowedInto(b.cur, b.scratch, re, anchor, repl, window)
	if changed {
		b.commit(out)
	}
	return changed
}

func (b *l10nPingPong) applyPatchSet(exacts []staticReplacement, patches []l10nPatch) {
	for _, p := range exacts {
		b.replaceExact(p.old, p.new)
	}
	for i := range patches {
		out, changed := patches[i].applyInto(b.cur, b.scratch)
		if changed {
			b.commit(out)
		}
	}
}

// jsByteRarityRank scores byte rarity in minified JS bundles (lower = rarer) so exact search
// can anchor SIMD bytes.IndexByte on a rare byte instead of letting Go's bytes.Index fall back
// to scalar Rabin-Karp on >63B patterns or common 2-byte prefixes like `one:`, `case`, `return`.
func jsByteRarityRank(c byte) uint8 {
	if c >= 0x80 || c == '\\' || c == '`' || c == '~' || c == '@' || c == '#' || c == '%' || c == '^' || c == '$' {
		return 0
	}
	if c == '?' || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
		return 1
	}
	if c == '"' || c == '\'' || c == ':' || c == '[' || c == ']' || c == '!' {
		return 2
	}
	return 3
}

func pickRareNeedleOffset(sep []byte) int {
	bestIdx := 0
	bestRank := uint8(255)
	for i, c := range sep {
		r := jsByteRarityRank(c)
		if r < bestRank {
			bestRank = r
			bestIdx = i
			if r == 0 {
				break
			}
		}
	}
	return bestIdx
}

func indexBytesExactFast(s, sep []byte) int {
	n := len(sep)
	if n == 0 {
		return 0
	}
	if n > len(s) {
		return -1
	}
	if n == 1 {
		return bytes.IndexByte(s, sep[0])
	}
	// Short patterns with uncommon leading bytes already stay on stdlib SIMD fast path;
	// use rare-byte SIMD scan for longer patterns or common JS prefixes.
	if n <= 16 && jsByteRarityRank(sep[0]) <= 1 {
		return bytes.Index(s, sep)
	}
	off := pickRareNeedleOffset(sep)
	c := sep[off]
	endLimit := len(s) - n + off + 1
	pos := off
	fails := 0
	for pos < endLimit {
		j := bytes.IndexByte(s[pos:endLimit], c)
		if j < 0 {
			return -1
		}
		matchPos := pos + j
		cand := matchPos - off
		if bytes.Equal(s[cand:cand+n], sep) {
			return cand
		}
		pos = matchPos + 1
		fails++
		// Guard against adversarial inputs saturated with `c`: fall back to stdlib linear search.
		if fails >= 64 && fails*16 > matchPos {
			if idx := bytes.Index(s[cand+1:], sep); idx >= 0 {
				return cand + 1 + idx
			}
			return -1
		}
	}
	return -1
}

func replaceExactInto(src, dst, old, repl []byte) ([]byte, bool) {
	if len(old) == 0 {
		return bytes.ReplaceAll(src, old, repl), true
	}
	j := indexBytesExactFast(src, old)
	if j < 0 {
		return src, false
	}
	out := ensureL10nScratch(dst, len(src))
	last := 0
	pos := j
	for {
		out = append(out, src[last:pos]...)
		out = append(out, repl...)
		last = pos + len(old)
		next := indexBytesExactFast(src[last:], old)
		if next < 0 {
			break
		}
		pos = last + next
	}
	return append(out, src[last:]...), true
}

func replaceRegexpFullInto(src, dst []byte, re *regexp.Regexp, anchor, repl []byte) ([]byte, bool) {
	if len(anchor) > 0 && indexBytesExactFast(src, anchor) < 0 {
		return src, false
	}
	matches := re.FindAllSubmatchIndex(src, -1)
	if len(matches) == 0 {
		return src, false
	}
	out := ensureL10nScratch(dst, len(src))
	last := 0
	for _, loc := range matches {
		out = append(out, src[last:loc[0]]...)
		out = re.Expand(out, repl, src, loc)
		last = loc[1]
	}
	return append(out, src[last:]...), true
}

func replaceRegexpWindowedInto(src, dst []byte, re *regexp.Regexp, anchor, repl []byte, window int) ([]byte, bool) {
	if window <= 0 || len(anchor) == 0 {
		return replaceRegexpFullInto(src, dst, re, anchor, repl)
	}

	var out []byte
	last, i := 0, 0
	for {
		j := indexBytesExactFast(src[i:], anchor)
		if j < 0 {
			break
		}
		pos := i + j
		lo, hi := pos-window, pos+len(anchor)+window
		if lo < last {
			lo = last
		}
		if hi > len(src) {
			hi = len(src)
		}
		loc := re.FindSubmatchIndex(src[lo:hi])
		if loc == nil || lo+loc[1] <= pos {
			i = pos + len(anchor)
			continue
		}
		if out == nil {
			out = ensureL10nScratch(dst, len(src))
		}
		out = append(out, src[last:lo+loc[0]]...)
		out = re.Expand(out, repl, src[lo:hi], loc)
		last = lo + loc[1]
		if last <= i {
			i++
		} else {
			i = last
		}
	}
	if out == nil {
		return src, false
	}
	return append(out, src[last:]...), true
}

// applyInto 将单条规则应用到 src；无命中时直接返回 (src, false) 零拷贝，
// 有命中时写入可复用缓冲 dst 并返回 (out, true)。
func (p *l10nPatch) applyInto(src, dst []byte) ([]byte, bool) {
	if len(p.tplParts) > 0 {
		return p.applyTplInto(src, dst)
	}

	anchor := p.anchorBytes
	if len(anchor) == 0 && p.anchor != "" {
		anchor = []byte(p.anchor)
	}
	repl := p.replBytes
	if repl == nil && p.repl != "" {
		repl = []byte(p.repl)
	}

	return replaceRegexpWindowedInto(src, dst, p.re, anchor, repl, p.window)
}

// applyTplInto 使用 SIMD bytes.Index 直接匹配带非空前缀的 tpl 模板规则，全程无正则开销与堆分配。
// 内部缓存下一个 '}' 位置并设线性扫描预算，防止重复未闭合前缀触发 O(N^2) 退化。
func (p *l10nPatch) applyTplInto(src, dst []byte) ([]byte, bool) {
	prefix := p.tplParts[0]
	j := indexBytesExactFast(src, prefix)
	if j < 0 {
		return src, false
	}

	var out []byte
	var capStart, capEnd [10]int
	last := 0
	i := j
	cachedScanStart := -1
	cachedCloseIdx := -1
	scannedBudget := 4*len(src) + 4096
	scanned := 0

	for {
		pos := i
		cur := pos + len(prefix)
		matched := true
		for slot := 1; slot < len(p.tplParts); slot++ {
			if cur+2 >= len(src) || src[cur] != '$' || src[cur+1] != '{' {
				matched = false
				break
			}
			from := cur + 2
			var closeIdx int
			if cachedCloseIdx >= from && from >= cachedScanStart {
				closeIdx = cachedCloseIdx
			} else {
				relClose := bytes.IndexByte(src[from:], '}')
				if relClose < 0 {
					if out == nil {
						return src, false
					}
					return append(out, src[last:]...), true
				}
				scanned += relClose + 1
				if scanned > scannedBudget {
					// 极端对抗输入超过线性扫描预算时，回退至线性时间 RE2 正则引擎（复用同一乒乓缓冲）。
					return replaceRegexpFullInto(src, dst, p.re, p.anchorBytes, p.replBytes)
				}
				closeIdx = from + relClose
				if closeIdx > cachedCloseIdx {
					cachedScanStart = from
					cachedCloseIdx = closeIdx
				}
			}
			endExpr := closeIdx + 1
			capStart[slot] = cur
			capEnd[slot] = endExpr
			lit := p.tplParts[slot]
			if len(lit) > 0 {
				if !bytes.HasPrefix(src[endExpr:], lit) {
					matched = false
					break
				}
				cur = endExpr + len(lit)
			} else {
				cur = endExpr
			}
		}

		if matched {
			if out == nil {
				out = ensureL10nScratch(dst, len(src))
			}
			out = append(out, src[last:pos]...)
			for _, seg := range p.tplSegs {
				if seg.slot == 0 {
					out = append(out, seg.lit...)
				} else {
					out = append(out, src[capStart[seg.slot]:capEnd[seg.slot]]...)
				}
			}
			last = cur
			if cur <= pos {
				i = pos + 1
			} else {
				i = cur
			}
		} else {
			i = pos + 1
		}

		if i >= len(src) {
			break
		}
		next := indexBytesExactFast(src[i:], prefix)
		if next < 0 {
			break
		}
		i += next
	}
	if out == nil {
		return src, false
	}
	return append(out, src[last:]...), true
}

// apply replaces matches of the patch in data.
func (p l10nPatch) apply(data []byte) []byte {
	out, _ := p.applyInto(data, nil)
	return out
}

// l10nExactPatches are verbatim snippet replacements (date-fns English locale, ...).
var l10nExactPatches = []staticReplacement{
	{old: []byte(`one:"less than a second",other:"less than {{count}} seconds"`), new: []byte(`one:"不到 1 秒",other:"不到 {{count}} 秒"`)},
	{old: []byte(`one:"1 second",other:"{{count}} seconds"`), new: []byte(`one:"1 秒",other:"{{count}} 秒"`)},
	{old: []byte(`halfAMinute:"half a minute"`), new: []byte(`halfAMinute:"半分钟"`)},
	{old: []byte(`one:"less than a minute",other:"less than {{count}} minutes"`), new: []byte(`one:"不到 1 分钟",other:"不到 {{count}} 分钟"`)},
	{old: []byte(`one:"1 minute",other:"{{count}} minutes"`), new: []byte(`one:"1 分钟",other:"{{count}} 分钟"`)},
	{old: []byte(`one:"about 1 hour",other:"about {{count}} hours"`), new: []byte(`one:"约 1 小时",other:"约 {{count}} 小时"`)},
	{old: []byte(`one:"1 hour",other:"{{count}} hours"`), new: []byte(`one:"1 小时",other:"{{count}} 小时"`)},
	{old: []byte(`one:"1 day",other:"{{count}} days"`), new: []byte(`one:"1 天",other:"{{count}} 天"`)},
	{old: []byte(`one:"about 1 week",other:"about {{count}} weeks"`), new: []byte(`one:"约 1 周",other:"约 {{count}} 周"`)},
	{old: []byte(`one:"1 week",other:"{{count}} weeks"`), new: []byte(`one:"1 周",other:"{{count}} 周"`)},
	{old: []byte(`one:"about 1 month",other:"about {{count}} months"`), new: []byte(`one:"约 1 个月",other:"约 {{count}} 个月"`)},
	{old: []byte(`one:"1 month",other:"{{count}} months"`), new: []byte(`one:"1 个月",other:"{{count}} 个月"`)},
	{old: []byte(`one:"about 1 year",other:"about {{count}} years"`), new: []byte(`one:"约 1 年",other:"约 {{count}} 年"`)},
	{old: []byte(`one:"1 year",other:"{{count}} years"`), new: []byte(`one:"1 年",other:"{{count}} 年"`)},
	{old: []byte(`one:"over 1 year",other:"over {{count}} years"`), new: []byte(`one:"超过 1 年",other:"超过 {{count}} 年"`)},
	{old: []byte(`one:"almost 1 year",other:"almost {{count}} years"`), new: []byte(`one:"将近 1 年",other:"将近 {{count}} 年"`)},
	// pluralisation table behind "Explored 3 files, 2 searches" (singular == plural in Chinese)
	{old: []byte(`files:["file","files"],folders:["folder","folders"],edits:["file","files"],searches:["search","searches"],terminal:["command","commands"],tasks:["task","tasks"],web:["page","pages"],browser:["browser","browsers"],images:["image","images"],actions:["action","actions"],artifacts:["artifact","artifacts"]`),
		new: []byte(`files:["个文件","个文件"],folders:["个文件夹","个文件夹"],edits:["个文件","个文件"],searches:["次搜索","次搜索"],terminal:["条命令","条命令"],tasks:["个任务","个任务"],web:["个网页","个网页"],browser:["个浏览器","个浏览器"],images:["张图片","张图片"],actions:["个操作","个操作"],artifacts:["个产物","个产物"]`)},
	{old: []byte(`===1?"command":"commands"`), new: []byte(`===1?"条命令":"条命令"`)},
	// reasoning-effort suffix next to model names ("Gemini 4 Carbon High" / "Extra")
	{old: []byte(`{low:"Low",medium:"Medium",high:"High",xhigh:"Extra",max:"Max"}`), new: []byte(`{low:"低",medium:"中",high:"高",xhigh:"极高",max:"最高"}`)},
	{old: []byte(`{low:"Low",medium:"Medium",high:"High",max:"Max"}`), new: []byte(`{low:"低",medium:"中",high:"高",max:"最高"}`)},
	// conversation & artifact width toggle groups (legacy + v2.36 with "Fill")
	{old: []byte(`return"Narrow";case 3:return"Wide";case 4:return"Fill";default:return"Default"`), new: []byte(`return"窄";case 3:return"宽";case 4:return"铺满";default:return"默认"`)},
	{old: []byte(`return"Narrow";case 3:return"Wide";default:return"Default"`), new: []byte(`return"窄";case 3:return"宽";default:return"默认"`)},
	{old: []byte(`case 2:return"Wide";case 3:return"Fill";default:return"Default"`), new: []byte(`case 2:return"宽";case 3:return"铺满";default:return"默认"`)},
	// conversation steps verbosity & terminal/browser placement toggles (v2.36)
	{old: []byte(`resolveOptionToString:g=>g?"Verbose":"Default"`), new: []byte(`resolveOptionToString:g=>g?"详细":"默认"`)},
	{old: []byte(`case "bottomPanel":return"Bottom Panel";default:return"Side Panel"`), new: []byte(`case "bottomPanel":return"底部面板";default:return"侧边面板"`)},
	{old: []byte(`d=b?"Side Panel":"Built-in Browser",f=b?"New Tab":"External Browser"`), new: []byte(`d=b?"侧边面板":"内置浏览器",f=b?"新建标签页":"外部浏览器"`)},
	{old: []byte(`case G.CascadeCommandsAutoExecution.AUTO:return"Auto"`), new: []byte(`case G.CascadeCommandsAutoExecution.AUTO:return"自动"`)},
	{old: []byte(`pending:"Not started",in_progress:"In progress",done:"Done",skipped:"Skipped",failed:"Failed"`), new: []byte(`pending:"未开始",in_progress:"进行中",done:"已完成",skipped:"已跳过",failed:"失败"`)},
	// quota reset countdown: "Resets in 3d 17h"
	{old: []byte("`Resets in ${"), new: []byte("`距重置 ${")},
	// settings overrides counter: "Modified in 2 projects"
	{old: []byte(`a.length," projects"`), new: []byte(`a.length," 个项目"`)},
	// settings voice input device option: "System default (device name)"
	{old: []byte("`System default (${"), new: []byte("`系统默认 (${")},
	// account plan heading fallback when tier name is absent
	{old: []byte(`:"Your plan"`), new: []byte(`:"当前套餐"`)},
	// v2.36 tool group live/completed status verbs (W_c / X_c)
	{old: []byte(`:"Running command"`), new: []byte(`:"正在运行命令"`)},
	{old: []byte(`:"Exploring"`), new: []byte(`:"正在探索"`)},
	// Appearance contrast / theme toggle & Shortcuts category headings
	{old: []byte(`case 2:return"Strong";default:return"Default"`), new: []byte(`case 2:return"高对比度";default:return"默认"`)},
	{old: []byte(`case 2:return"Light";case 3:return"Dark";default:return"System"`), new: []byte(`case 2:return"浅色";case 3:return"深色";default:return"跟随系统"`)},
	{old: []byte(`close:"Close",add:"Add",toc:"Table of contents",arrow_back:"Back",refresh:"Refresh"`), new: []byte(`close:"关闭",add:"添加",toc:"目录",arrow_back:"返回",refresh:"刷新"`)},
	{old: []byte(`{navigation:"Navigation",conversation:"Conversation",layout:"Layout Controls"}`), new: []byte(`{navigation:"导航",conversation:"会话",layout:"布局控制"}`)},
	// Home rotating unnamed greetings (o6)
	{old: []byte(`"Hey there, what should we build today?"`), new: []byte(`"你好，今天想一起做点什么？"`)},
	{old: []byte(`"Welcome back. Where should we pick up?"`), new: []byte(`"欢迎回来。我们从哪里继续？"`)},
	{old: []byte(`"Good to see you. What's next?"`), new: []byte(`"很高兴见到你。下一步做什么？"`)},
	// Project settings / local permissions Auto & built-in tool step verbs
	{old: []byte(`auto:{label:"Auto",`), new: []byte(`auto:{label:"智能自动",`)},
	{old: []byte(`{needsAttention:"Needs attention",running:"Working",done:"Completed",killed:"Cancelled"}`), new: []byte(`{needsAttention:"需要关注",running:"运行中",done:"已完成",killed:"已终止"}`)},
	{old: []byte(`"Hide earlier steps"`), new: []byte(`"收起较早步骤"`)},
	{old: []byte(`"Show 1 earlier step"`), new: []byte(`"显示 1 个较早步骤"`)},
	{old: []byte(`"Browser steps"`), new: []byte(`"浏览器步骤"`)},
	{old: []byte(`:"Browser Use"`), new: []byte(`:"浏览器操作"`)},
	{old: []byte(`"Using browser \u00b7 Thinking\u2026"`), new: []byte(`"正在使用浏览器 · 思考中…"`)},
	{old: []byte(`:"Using browser"`), new: []byte(`:"正在使用浏览器"`)},
	{old: []byte(`thinkingLabel:"Thinking\u2026"`), new: []byte(`thinkingLabel:"思考中…"`)},
	{old: []byte(`prefix:"Analyzed"`), new: []byte(`prefix:"已分析"`)},
	{old: []byte(`prefix:k?"Analyzing":"Analyzed"`), new: []byte(`prefix:k?"正在分析":"已分析"`)},
	{old: []byte(`prefix:"Run"`), new: []byte(`prefix:"运行"`)},
	{old: []byte(`prefix:"Scrolled"`), new: []byte(`prefix:"已滚动"`)},
	{old: []byte(`d?"Reading page":n>1?"Created outline":"Read page"`), new: []byte(`d?"正在读取页面":n>1?"已生成大纲":"已读取页面"`)},
	{old: []byte(`c?"Failed to execute":b?"Executing":"Executed"`), new: []byte(`c?"执行失败":b?"正在执行":"已执行"`)},
	{old: []byte(`"Working directory: ",`), new: []byte(`"工作目录：",`)},
	// Sidebar filter/sort menu & project menu built-in labels
	{old: []byte(`custom:"Custom Order"`), new: []byte(`custom:"自定义排序"`)},
	{old: []byte(`custom:"Manual Order"`), new: []byte(`custom:"手动排序"`)},
	{old: []byte(`?"Sort Workspaces":"Sort Projects"`), new: []byte(`?"工作区排序":"项目排序"`)},
	{old: []byte(`repo:"Repo",location:"Environment",status:"Status",none:"None"`), new: []byte(`repo:"代码仓库",location:"运行环境",status:"状态",none:"不分组"`)},
	{old: []byte(`"view-option-auto-pin"},"Auto Pin"`), new: []byte(`"view-option-auto-pin"},"自动置顶"`)},
	{old: []byte(`,"Decorations")`), new: []byte(`,"附加标记")`)},
	// Folder picker built-in labels
	{old: []byte(`buttonText:"OK"`), new: []byte(`buttonText:"确定"`)},
	{old: []byte(`"Searching older messages\u2026":"Loading older messages\u2026"`), new: []byte(`"正在查找更早的消息…":"正在加载更早的消息…"`)},
	{old: []byte(`"Loading messages\u2026"`), new: []byte(`"正在加载消息…"`)},
	{old: []byte(`"Loading newer messages\u2026"`), new: []byte(`"正在加载更新的消息…"`)},
	{old: []byte(`"Controls whether terminal commands require your approval before running.\n\nNote: A change to this setting will only apply to new messages sent to the agent. In-progress responses will use the previous setting value."`), new: []byte(`"控制终端命令在执行前是否需要您的确认。\n\n注意：修改此设置仅对后续发送给智能体的新消息生效，进行中的回复仍沿用旧设置。"`)},
}

const l10nSettingsNav = `{Account:"账户与计划",General:"常规",Projects:"工程项目",Agents:"智能体群",Environments:"环境",Appearance:"外观",Skin:"外观风格",Editor:"编辑器设置",Tab:"Tab 补全",Notifications:"通知",Customizations:"扩展与技能",App:"客户端偏好",Shortcuts:"快捷键",Models:"模型",Credentials:"凭据",Developer:"开发者调试",Browser:"浏览器设置",Running:"运行中","Provide Feedback":"意见反馈","意见反馈":"意见反馈"}`

var l10nPatches = []l10nPatch{
	// relative times: date-fns formatDistance suffixes ("3 hours ago" / "in 3 hours") and K8a ("15 分钟 ago" / "just now")
	rx(`" ago"`, `"in "\+(\w+):(\w+)\+" ago"`, `${1}+"后":${2}+"前"`),
	rx(`"just now"`, `return (\w+)==="now"\?"just now":`+"`\\$\\{(\\w+)\\} ago`", `return ${1}==="now"?"刚刚":`+"`$${${2}}前`"),
	// Live elapsed timers ($_c tool-group-elapsed & AZc thinking seconds): compensate client/server clock skew & localize Z_c units
	rx(`{startedAtMs:`, `([a-zA-Z0-9_$]+)=\(\{startedAtMs:(\w+)\}\)=>\{var \[(\w+),(\w+)\]=\(0,(\w+)\.useState\)\(\(\)=>Date\.now\(\)\);(\w+)\(\(\)=>\w+\(Date\.now\(\)\),1E3\);`, `${1}=({startedAtMs:${2}})=>{var _sn=()=>window.__mgyServerNow?window.__mgyServerNow():Date.now(),_m0=(0,${5}.useRef)(_sn()),[${3},${4}]=(0,${5}.useState)(_sn);${6}(()=>${4}(_sn()),1E3);${2}=Math.min(${2},_m0.current);`),
	rx(`h ${`, `return (\w+)>0\?`+"`\\$\\{\\w+\\}h \\$\\{(\\w+)\\}m \\$\\{(\\w+)\\}s`:"+`\w+>0\?`+"`\\$\\{\\w+\\}m \\$\\{\\w+\\}s`:`\\$\\{\\w+\\}s`", `return ${1}>0?`+"`$${${1}}时$${${2}}分$${${3}}秒`:${2}>0?`$${${2}}分$${${3}}秒`:`$${${3}}秒`"),
	rx(`viewableAt;`, `(\w+)\(Math\.floor\(\(Date\.now\(\)-(\w+)\)/1E3\)\)`, `${1}(Math.floor(((window.__mgyServerNow?window.__mgyServerNow():Date.now())-${2})/1E3))`),
	// wY() project/workspace noun helper and dynamic project/workspace context menu labels
	rx(`lowercasePlural:"workspaces"`, `\{lowercase:"workspace",lowercasePlural:"workspaces",capitalized:"Workspace"\}:\{lowercase:"project",lowercasePlural:"projects",capitalized:"Project"\}`, `{lowercase:"工作区",lowercasePlural:"工作区",capitalized:"工作区"}:{lowercase:"项目",lowercasePlural:"项目",capitalized:"项目"}`),
	rx("`Copy ${", "`Copy \\$\\{(\\w+\\.capitalized)\\} Name`", "`复制$${${1}}名称`"),
	rx(" Settings`", "`\\$\\{(\\w+\\.capitalized)\\} Settings`", "`$${${1}}设置`"),
	rx("`Delete ${", "`Delete \\$\\{(\\w+\\.(?:capitalized|lowercase))\\}`", "`删除$${${1}}`"),
	rx("`Archive ${", "`Archive \\$\\{(\\w+\\.capitalized)\\}`", "`归档$${${1}}`"),
	rx("`New ${", "`New \\$\\{(\\w+\\.capitalized)\\}\\.\\.\\.`", "`新建$${${1}}...`"),
	rx("`Remove from ${", "`Remove from \\$\\{(\\w+\\.capitalized)\\}`", "`从$${${1}}中移除`"),
	rx(`:"Pin"}`, `\?"(?:Unpin|取消置顶)":"Pin"\} \$\{(\w+\.capitalized)\}`, `?"取消置顶":"置顶"}$${${1}}`),
	// Conversation context menu: "${D?"Unpin":"Pin"}${L?" This Conversation":""}" and "M?`Unpin ${I.capitalized}`:`Pin Entire ${I.capitalized}`"
	rx(`" This Conversation":""`, `\$\{(\w+)\?"(?:Unpin|取消置顶)":"Pin"\}\$\{(\w+)\?" This Conversation":""\}`, `$${${1}?"取消置顶":"置顶"}$${${2}?"此会话":""}`),
	rx(`Pin Entire `, `(\w+)\?`+"`Unpin \\$\\{(\\w+\\.capitalized)\\}`:`Pin Entire \\$\\{(\\w+\\.capitalized)\\}`", `${1}?`+"`取消置顶$${${2}}`:`置顶整个$${${3}}`"),
	rx("`Move to ${", "`Move to \\$\\{(\\w+\\.capitalized)\\}`", "`移动到$${${1}}`"),
	rx(" archived`", "`\\$\\{(\\w+\\.capitalized)\\} archived`", "`$${${1}}已归档`"),
	rx(" deleted`", "`\\$\\{(\\w+\\.capitalized)\\} deleted`", "`$${${1}}已删除`"),
	rx("`Failed to archive ${", "`Failed to archive \\$\\{(\\w+\\.lowercase)\\}`", "`归档$${${1}}失败`"),
	rx("`Failed to delete ${", "`Failed to delete \\$\\{(\\w+\\.lowercase)\\}`", "`删除$${${1}}失败`"),
	rx("Opens the New Conversation screen for this ", "`Opens the New Conversation screen for this \\$\\{(\\w+\\.lowercase)\\}`", "`打开此$${${1}}的新建会话页面`"),
	// Mixed-language dynamic template fixes audited from Antigravity 2.36 bundle
	rx(`?"Worktree":"Workspace"} Name`, `\$\{([^}]+)\?"(?:Worktree|工作树)":"(?:Workspace|工作区)"\} Name`, `$${${1}?"工作树":"工作区"}名称`),
	rx(` tool for `, "`\\$\\{(\\w+)\\?\"(?:Disable|禁用)\":\"Enable\"\\} \\$\\{([^}]+)\\} tool for \\$\\{([^}]+)\\}`", "`$${${1}?\"禁用\":\"启用\"} $${${3}} 的 $${${2}} 工具`"),
	rx(`:"Select model, current"}`, `\$\{([a-zA-Z0-9_$]+)\?"(?:Model|模型)":"Select model, current"\}:`, `$${${1}?"模型":"选择模型，当前"}：`),
	rx(`Select project, current: `, "`Select project, current: \\$\\{", "`选择项目，当前：$${"),
	rx(`Branch, current: `, "`Branch, current: \\$\\{", "`分支，当前：$${"),
	rx(`?"Hide":"Show"}`, "`\\$\\{([a-zA-Z0-9_$]+)\\?\"(?:Hide|隐藏)\":\"Show\"\\} \\$\\{([^}]+)\\}`", "`$${${1}?\"隐藏\":\"显示\"} $${${2}}`"),
	rx("`Unpin ${", `([a-zA-Z0-9_$]+)\?`+"`Unpin \\$\\{([a-zA-Z0-9_$]+)\\}`:`Close \\$\\{([a-zA-Z0-9_$]+)\\}`", `${1}?`+"`取消固定 $${${2}}`:`关闭 $${${3}}`"),
	rx(`Proceed with implementation plan and `, "`Proceed with implementation plan and \\$\\{([^}]+)\\} comment\\$\\{[^}]+\\}`", "`继续执行方案（附 $${${1}} 条批注）`"),
	rx(`?"Pause":"Resume"}`, "`\\$\\{([a-zA-Z0-9_$]+)\\?\"Pause\":\"Resume\"\\} \\$\\{([^}]+)\\}`", "`$${${1}?\"暂停\":\"继续\"} $${${2}}`"),
	rx(`?"Messaging":"Messaged"`, "`\\$\\{([^}]+)\\|\\|\\([^)]+\\?\"Messaging\":\"Messaged\"\\)\\} \\$\\{([^}]+)\\}`", "`正在联系 $${${2}}`"),
	rx(`subagents`, "`\\$\\{([a-zA-Z0-9_$]+)\\?\"Starting\":\"Started\"\\} \\$\\{([a-zA-Z0-9_$]+\\.length)\\} subagents`", "`$${${1}?\"正在启动\":\"已启动\"} $${${2}} 个子智能体`"),
	// Identifier-agnostic step/project status patches (resilient to 2.36/2.37 minified renames)
	rx(`?"Resources":"Folders"`, `title:([a-zA-Z0-9_$]+)\?"Resources":"Folders"`, `title:${1}?"资源":"文件夹"`),
	rx(`"No resources added yet."`, `([a-zA-Z0-9_$]+)\?"No resources added yet\.":"No folders added yet\."`, `${1}?"暂未添加资源。":"暂未添加文件夹。"`),
	rx(`="Thinking\u2026"`, `\(([a-zA-Z0-9_$]+)="Thinking\\u2026"\)`, `(${1}="思考中…")`),
	rx(`?"Searching":"Searched"`, `([a-zA-Z0-9_$]+)\(([a-zA-Z0-9_$]+)\)\?"Searching":"Searched"`, `${1}(${2})?"正在搜索":"已搜索"`),
	rx(`.CortexStepStatus.ERROR?"Failed to read"`, `([a-zA-Z0-9_$]+)===([a-zA-Z0-9_$]+)\.CortexStepStatus\.ERROR\?"Failed to read":([a-zA-Z0-9_$]+)\?"Reading":"Read"`, `${1}===${2}.CortexStepStatus.ERROR?"读取失败":${3}?"正在读取":"已读取"`),
	rx(`CortexStepStatus.CANCELED)return"Canceled"`, `if\(([a-zA-Z0-9_$]+)\)return"Rejected";if\(([a-zA-Z0-9_$]+)===([a-zA-Z0-9_$]+)\.CortexStepStatus\.CANCELED\)return"Canceled";if\(([a-zA-Z0-9_$]+)===[a-zA-Z0-9_$]+\.CortexStepStatus\.INTERRUPTED\)return"Interrupted";if\(([a-zA-Z0-9_$]+)===[a-zA-Z0-9_$]+\.CortexStepStatus\.ERROR\)return"Errored"`, `if(${1})return"已拒绝";if(${2}===${3}.CortexStepStatus.CANCELED)return"已取消";if(${4}===${3}.CortexStepStatus.INTERRUPTED)return"已中断";if(${5}===${3}.CortexStepStatus.ERROR)return"执行出错"`),
	// Folder picker create-folder confirmation dialog (escaped unicode smart quotes in main.js)
	rx(`does not exist. Would you like to create it?`, "`The folder \\\\u201c\\$\\{([a-zA-Z0-9_$]+)\\}\\\\u201d does not exist\\. Would you like to create it\\?`", "`文件夹“$${${1}}”不存在，是否创建？`"),
	rx(`is a file, not a folder.`, "`Can\\\\u2019t create this path \\\\u2014 \\\\u201c\\$\\{([^}]+)\\}\\\\u201d is a file, not a folder\\.`", "`无法创建此路径——“$${${1}}”是文件而非文件夹。`"),
	rx(`valid folder name.`, "`\\\\u201c\\$\\{([a-zA-Z0-9_$]+)\\}\\\\u201d isn\\\\u2019t a valid folder name\\.`", "`“$${${1}}”不是有效的文件夹名称。`"),
	rx(`:"OK"`, `\?"(?:Creating\\u2026|Creating…|创建中…)":"OK"`, `?"创建中…":"创建并选择"`),
	// Home rotating named greetings (o6)
	tpl("Hey {}, what should we build today?", "你好 {1}，今天想一起做点什么？"),
	tpl("Welcome back, {}. Where should we pick up?", "欢迎回来，{1}。我们从哪里继续？"),
	tpl("Good to see you, {}. What's next?", "很高兴见到你，{1}。下一步做什么？"),
	tpl("Marked {} conversations as read", "已将 {1} 个会话标记为已读"),
	// "Explored 3 files, ran 1 command" (legacy + v2.36 Sjc / Y_c / W_c / X_c)
	rx(`"Running":"running"`, `(\w+)=(\w+)\?(\w+)\?"Running":"running":(\w+)\?"Ran":"ran"`, `${1}=${2}?${3}?"正在运行":"正在运行":${4}?"已运行":"已运行"`),
	rx(`?"artifact":"artifacts":`, `return (\w+)>0\?\w+\+(\w+)===1\?"file":"files":\w+>0\?\w+===1\?"artifact":"artifacts":""`, "return ${1}>0?`$${${1}+${2}} 个文件`:${2}>0?`$${${2}} 个产物`:\"\""),
	rx(`:"Explored"`, `(\w+)\?`+"`Explored \\$\\{(\\w+)\\}`"+`:"Explored"`, `${1}?`+"`已探索 $${${2}}`"+`:"已探索"`),
	rx(`?"Ran":"ran"`, "`\\$\\{\\w+\\.length===0\\?\"Ran\":\"ran\"\\} \\$\\{(\\w+)\\.length===1\\?(?:\"command\":\"commands\"|\"条命令\":\"条命令\")\\}`", "`运行了 $${${1}.length} 条命令`"),
	rx(`?"Edited":"edited"`, "`\\$\\{\\w+\\.length===0\\?\"Edited\":\"edited\"\\} \\$\\{(\\w+)\\}`", "`编辑了 $${${1}}`"),
	tpl("Editing {}", "正在编辑 {1}"),
	tpl("Reading {}", "正在读取 {1}"),
	tpl("Listing {}", "正在列出 {1}"),
	tpl("Searching {}", "正在搜索 {1}"),
	rx(`"Hide breakdown"`, `(\w+)\?"Hide breakdown":`+"`Show \\$\\{(\\w+)\\.length\\} breakdown\\$\\{\\w+\\.length===1\\?\"\":\"s\"\\}`", `${1}?"收起明细":`+"`展开 $${${2}.length} 项明细`"),
	// settings navigation shows the screen id when it has no label (supports legacy and v2.36 renameProjectsToWorkspaces signature)
	{
		anchor: `.label]`,
		re:     regexp.MustCompile(`(\.map\(\w+=>\[\w+\.screen,\w+\.label\]\)(?:\);|,\["Provide Feedback"[^\]]*\]\]\);)function \w+\((\w+)(?:,\{[^}]*\}=?\{?\}?)?\)\{return (?:[^:]*:)?)(\w+)\.get\(\w+\)\?\?\w+\}`),
		repl:   `${1}` + l10nSettingsNav + `[${2}]??${3}.get(${2})??${2}}`,
		window: 260,
	},
	// sidebar main section header ("Projects" / "Conversations") without touching route or screen ids
	rx(`?"Workspaces":"Projects"`, `(\?"Workspaces":)"Projects"(,[a-zA-Z0-9_$]+=[a-zA-Z0-9_$]+==="none"\|\|[a-zA-Z0-9_$]+==="status"\|\|[a-zA-Z0-9_$]+==="location"\?)"Conversations"`, `${1}"项目"${2}"会话"`),
	// "${n} files changed" & v2.36 step/task/tool/subagent dynamic templates
	rx(`"file":"files"} changed`, `(\$\{\w+\}) \$\{\w+===1\?"file":"files"\} changed`, `${1} 个文件已更改`),
	rx(`steps`+"`", "`\\$\\{(\\w+)\\}/\\$\\{(\\w+)\\} steps`", "`$${${1}}/$${${2}} 步`"),
	rx(` failed`+"`", "`\\$\\{(\\w+)\\} failed`", "`$${${1}} 失败`"),
	rx(` skipped`+"`", "`\\$\\{(\\w+)\\} skipped`", "`$${${1}} 已跳过`"),
	rx(` running`+"`", "`\\$\\{(\\w+)\\} task\\$\\{\\w+===1\\?\"\":\"s\"\\} running`", "`$${${1}} 个任务运行中`"),
	rx("`Updated ${", "`Updated \\$\\{([a-zA-Z0-9_$]+)\\}`:`Updated \\$\\{([a-zA-Z0-9_$]+)\\.toLocaleDateString\\(void 0,\\s*\\{month:\"short\",day:\"numeric\"\\}\\)\\}, \\$\\{([a-zA-Z0-9_$]+)\\}`", "`更新于 $${${1}}`:`更新于 $${${2}.toLocaleDateString(\"zh-CN\",{month:\"short\",day:\"numeric\"})} $${${3}}`"),
	rx(`subagents/tasks`, "`\\$\\{(\\w+)\\} \\$\\{[^}]+\\} running`", "`$${${1}} 个子智能体/任务运行中`"),
	rx(`With Changes`, "`\\$\\{(\\w+)\\} File\\$\\{\\w+===1\\?\"\":\"s\"\\} With Changes`", "`$${${1}} 个文件有更改`"),
	rx(`more subagent`, "`Show \\$\\{([^}]+)\\} more subagent\\$\\{[^}]+\\}`", "`展开另外 $${${1}} 个子智能体`"),
	rx(`earlier steps`, "`Show \\$\\{(\\w+)\\} earlier steps`", "`显示较早的 $${${1}} 个步骤`"),
	rx(`browser steps`, "`\\$\\{(\\w+)\\} browser steps`", "`$${${1}} 个浏览器步骤`"),
	rx(` enabled`+"`", "`\\$\\{([^}]+)\\} tool\\$\\{[^}]+\\} enabled`", "`已启用 $${${1}} 个工具`"),
	rx(` disabled`+"`", "`\\$\\{([^}]+)\\} tool\\$\\{[^}]+\\} disabled`", "`已禁用 $${${1}} 个工具`"),
	rx(`Side Question`, "`\\$\\{(\\w+)\\} Side Question\\$\\{\\w+===1\\?\"\":\"s\"\\}`", "`$${${1}} 个旁路提问`"),
	rx(`Help \u00b7`, "`\\$\\{(\\w+)\\} Help \\\\u00b7 \\$\\{(\\w+)\\} Side Question\\$\\{\\w+===1\\?\"\":\"s\"\\}`", "`$${${1}} 项帮助 · $${${2}} 个旁路提问`"),
	// "Thinking for 5s" (JSX children) & v2.36 live status templates
	rx(`"Thinking for "`, `"Thinking for ",(Math\.max\(1,\w+\)),"s"`, `"思考 ",${1},"秒"`),
	tpl("Thinking ({}s)\\u2026", "思考中 ({1}秒)…"),
	tpl("Still thinking, {} seconds", "仍在思考，已用时 {1} 秒"),
	tpl("Working \\u00b7 {}s", "工作中 · {1}秒"),
	tpl("Using browser \\u00b7 {} ({}s)", "正在使用浏览器 · {1} ({2}秒)"),
	tpl("Using browser ({}s)", "正在使用浏览器 ({1}秒)"),
	tpl("Using browser \\u00b7 {}", "正在使用浏览器 · {1}"),
	tpl("Step {} of {}", "第 {1} / {2} 步"),
	// Longer enclosing pattern MUST precede "{} of {} steps done" so "Plan, ..." doesn't become mixed-language.
	tpl("Plan, {} of {} steps done", "步骤计划，已完成 {1} / {2} 步"),
	tpl("{} of {} steps done", "已完成 {1} / {2} 步"),
	tpl("Turn {} of {}", "第 {1} / {2} 轮"),
	tpl("Turn {}", "第 {1} 轮"),
	tpl("Open Subagent: {}", "打开子智能体：{1}"),
	tpl("Open {} skill", "打开 {1} 技能"),
	tpl("Run {} now", "立即运行 {1}"),
	tpl("Maximum {} attachments reached", "已达附件数量上限（最多 {1} 个）"),
	tpl("{} waiting on you", "{1} 等待您处理"),
	tpl("{} needing your input", "{1} 需要您输入"),
	tpl("{} background tasks", "{1} 个后台任务"),
	tpl("{} subagents", "{1} 个子智能体"),
	tpl("{} active conversations", "{1} 个活跃会话"),
	tpl("{} archived conversations", "{1} 个已归档会话"),
	tpl("{} MCP servers failed to start", "{1} 个 MCP 服务启动失败"),
	tpl("Uploading {}\\u2026", "正在上传 {1}…"),
	tpl("Upload failed for {}", "{1} 上传失败"),
	tpl("Connecting to {}\\u2026", "正在连接 {1}…"),
	tpl("Connected to {}", "已连接到 {1}"),
	tpl("Your quota for {} has been reached.", "您的 {1} 配额已用尽。"),
	tpl("Your quota for {} resets {}.", "您的 {1} 配额将于 {2} 重置。"),

	tpl("Your plan: {}", "当前套餐：{1}"),
	tpl("Available AI credits: {}", "可用 AI 点数：{1}"),
	tpl("Thinking for {}s", "思考 {1} 秒"),
	tpl("Show {} More", "展开另外 {1} 项"),
	tpl("{} (Archived)", "{1}（已归档）"),
	tpl("When toggled on, {} will use your AI credits to fulfill model requests once you're out of model quota. {} will always use your model quota first before using AI credits.", "开启后，当模型配额用尽时，{1} 将使用您的 AI 点数来满足模型请求；{2} 始终会优先使用模型配额，之后才使用 AI 点数。"),
	tpl("Thought for {}s", "已思考 {1} 秒"),
	tpl("Worked for {}", "已工作 {1}"),
	tpl("See {} more", "查看另外 {1} 项"),
	tpl("See all ({})", "查看全部 ({1})"),
	tpl("Show finished ({})", "显示已完成 ({1})"),
	tpl("Send all ({})", "全部发送 ({1})"),
	tpl("Send now: {}", "立即发送：{1}"),
	tpl(`Searched for "{}"`, `已搜索“{1}”`),
	tpl("Searched for files: {}", "已搜索文件：{1}"),
	tpl(`Code search: "{}"`, `代码搜索：“{1}”`),
	tpl(`Internal search: "{}"`, `内部搜索：“{1}”`),
	tpl("Listed directory {}", "已列出目录 {1}"),
	tpl(`Browser task: "{}"`, `浏览器任务：“{1}”`),
	tpl("Opened browser: {}", "已打开浏览器：{1}"),
	tpl(`Searched web: "{}"`, `已搜索网页：“{1}”`),
	tpl("Invoked subagent: {}", "已调用子智能体：{1}"),
	tpl(`Generated image: "{}"`, `已生成图片：“{1}”`),
	tpl("Used tool: {}", "已使用工具：{1}"),
	tpl("Exit code {}", "退出码 {1}"),
	tpl("Working directory: {}", "工作目录：{1}"),
	tpl("Typing '{}' in Browser", "在浏览器中输入“{1}”"),
	tpl("Typed '{}' in Browser", "已在浏览器中输入“{1}”"),
	tpl("Sending {} to command", "正在向命令发送 {1}"),
	tpl("Sent {} to command", "已向命令发送 {1}"),
	tpl("Rejected sending {} to command", "已拒绝向命令发送 {1}"),
	tpl("Suggested sending {} to command", "建议向命令发送 {1}"),
	tpl("Error sending {} to command", "向命令发送 {1} 出错"),
	tpl("Waiting for command completion (up to {} seconds)", "等待命令完成（最长 {1} 秒）"),
	tpl("Question {} of {}", "问题 {1} / {2}"),
	tpl("Forked from {}", "分叉自 {1}"),
	tpl("View Diff for {}", "查看 {1} 的差异"),
	tpl("Open conversation {}", "打开会话 {1}"),
	tpl("Move to Group: {}", "移动到分组：{1}"),
	tpl("Mark all {} conversations as read", "将全部 {1} 个会话标记为已读"),
	tpl("Are you sure you want to mark all {} conversations as read? This action cannot be undone.", "您确定要将全部 {1} 个会话标记为已读吗？此操作无法撤销。"),
	tpl(`Are you sure you want to delete the hook "{}"?`, `您确定要删除 Hook“{1}”吗？`),
	tpl("Load {} earlier steps", "加载更早的 {1} 个步骤"),
	tpl("Load {} later steps", "加载更晚的 {1} 个步骤"),
	tpl("Load older messages, showing {} of {}", "加载更早的消息，当前显示 {1} / {2}"),
	tpl("No more older messages, showing {} of {}", "没有更早的消息，当前显示 {1} / {2}"),
	tpl("Model unavailable, retrying in {}s{}", "模型不可用，{1} 秒后重试{2}"),
	tpl("Model unavailable, retrying{}", "模型不可用，正在重试{1}"),
	tpl("Shared with: {}", "共享给：{1}"),
	tpl("Deleted workspace {}", "已删除工作区 {1}"),
	tpl("Unmounted workspace {}", "已卸载工作区 {1}"),
	tpl("Unmount workspace {}", "卸载工作区 {1}"),
	tpl("Delete workspace {}", "删除工作区 {1}"),
	tpl("Set up {}", "设置 {1}"),
	tpl("Review permissions for {}", "查看 {1} 的权限"),
	tpl("Continue with {}", "使用 {1} 继续"),
	tpl("Sign in to use {}!", "登录以使用 {1}！"),
	tpl("Sorry, this account is ineligible to use {}", "抱歉，此账号无资格使用 {1}"),
	tpl("Further action is required to use {}", "需要进一步操作才能使用 {1}"),
	tpl("Valid until {}", "有效期至 {1}"),
	tpl("Pushed to {}.", "已推送到 {1}。"),
	tpl("Committed to {}.", "已提交到 {1}。"),
	tpl("Amended commit on {}.", "已修订 {1} 上的提交。"),
	tpl("Publish {} to origin", "将 {1} 发布到 origin"),
	tpl("Published {} to origin.", "已将 {1} 发布到 origin。"),
	tpl("Push {} commit{} to {}", "推送 {1} 个提交到 {3}"),
	tpl("Pushed {} commit{} to {}.", "已推送 {1} 个提交到 {3}。"),
	tpl("Agent needs permission to execute JavaScript on {}", "智能体需要权限才能在 {1} 上执行 JavaScript"),
	tpl("Agent needs permission to act on {}", "智能体需要权限才能操作 {1}"),
	tpl("Save rule to always allow {}?", "要保存规则以始终允许 {1} 吗？"),
	tpl("Yes, save rule for '{}' in this conversation", "是，将“{1}”的规则保存到此会话"),
	tpl("Yes, and always allow '{}' in this conversation", "是，并在此会话中始终允许“{1}”"),
	tpl("Yes, save rule for '{}' in this workspace", "是，将“{1}”的规则保存到此工作区"),
	tpl("Yes, and always allow '{}' in this workspace", "是，并在此工作区中始终允许“{1}”"),
	tpl("Yes, save rule for '{}' globally", "是，将“{1}”的规则保存为全局规则"),
	tpl("Requires manual confirmation: {}", "需要手动确认：{1}"),
	tpl("Conflicts with your configured Ask permission: {}", "与您配置的“询问”权限冲突：{1}"),
	tpl("Side question failed: {}", "附带提问失败：{1}"),
	tpl("Best of N ({})", "Best of N（{1}）"),
	tpl("Compare responses from {} models side-by-side to find the best result.", "并排对比 {1} 个模型的回复，找出最佳结果。"),
	tpl("Unused capacity: {} tokens", "未使用容量：{1} 个 Token"),
	tpl("Artifacts ({} Files for Conversation)", "产物（本会话共 {1} 个文件）"),
	tpl("Page {} failed to load", "第 {1} 页加载失败"),
	tpl("Go to page {}", "前往第 {1} 页"),
	tpl("Go to slide {}", "前往第 {1} 张幻灯片"),
	tpl("Comment on page {}", "第 {1} 页的评论"),
	tpl("Search match on page {}", "第 {1} 页的搜索匹配项"),
	tpl("Bounding box on page {}", "第 {1} 页的边界框"),
	tpl("Edit comment: {}", "编辑评论：{1}"),
	tpl("Enlarged media: {}", "放大的媒体：{1}"),
	tpl("Artifact image {}", "产物图片 {1}"),
	tpl("User uploaded media {}", "用户上传的媒体 {1}"),
	tpl("Open the {} plugin", "打开 {1} 插件"),
	tpl("Opens external link: {}", "打开外部链接：{1}"),
	tpl("More actions for {}", "{1} 的更多操作"),
	tpl("Auth code for {}", "{1} 的授权码"),
	tpl("Failed to enable plugin {}", "启用插件 {1} 失败"),
	tpl("Process exited with code {}.", "进程已退出，退出码 {1}。"),
	tpl("Exited with code {}.", "已退出，退出码 {1}。"),
	tpl("Unnamed skill {}", "未命名技能 {1}"),
	tpl("Filter skills and rules: {}", "筛选技能与规则：{1}"),
	tpl("Cost summary: {}", "费用汇总：{1}"),
	tpl("Executing task: {}", "正在执行任务：{1}"),
	tpl(`Creating workspace "{}"...`, `正在创建工作区“{1}”...`),
	tpl("A file already exists at {}.", "{1} 处已存在同名文件。"),
	tpl(`The folder “{}” does not exist. Would you like to create it?`, `文件夹“{1}”不存在，是否创建？`),
	tpl("You have {} conversations in progress. Updating will interrupt them, and they will automatically resume once the update completes.", "您有 {1} 个进行中的会话。更新将中断这些会话，并在更新完成后自动恢复。"),
	tpl("You have {} conversations in progress. Updating will cancel them and you'll need to manually restart them.", "您有 {1} 个进行中的会话。更新将取消这些会话，您需要手动重新启动。"),
	tpl("Minimum length is {}", "最小长度为 {1}"),
	tpl("Maximum length is {}", "最大长度为 {1}"),
	tpl("Input must match {}", "输入必须匹配 {1}"),
	tpl("Minimum value is {}", "最小值为 {1}"),
	tpl("Maximum value is {}", "最大值为 {1}"),
	tpl("Select at least {} items", "至少选择 {1} 项"),
	tpl("Select at most {} items", "最多选择 {1} 项"),
	tpl("Receive product updates, tips, and promotions from Google {} via email.", "通过电子邮件接收来自 {1} 的产品更新速递、使用技巧与官方资讯。"),
	tpl("When toggled on, {} collects usage data to help Google enhance performance and features.", "开启后，{1} 将收集匿名使用诊断数据，以帮助提升系统性能与体验。"),
	// Exhaustive 2.36 dynamic template UI strings
	tpl("Go to turn {} of {}", "跳转到第 {1} / {2} 轮"),
	tpl("View {} full screen", "全屏查看 {1}"),
	tpl("Delete side question: {}", "删除旁路提问：{1}"),
	tpl("Open URL in system browser: {}", "在系统浏览器中打开链接：{1}"),
	tpl(`Search Google for "{}"`, `使用 Google 搜索“{1}”`),
	tpl("Playback speed {}x", "播放倍速 {1}x"),
	tpl("Zoom {}%, reset to fit", "缩放 {1}%，点击重置自适应"),
	tpl("Preview {}", "预览 {1}"),
	tpl("Retry uploading {}", "重新上传 {1}"),
	tpl("Show {} in folder", "在文件夹中显示 {1}"),
	tpl("Remove {} from list", "从列表中移除 {1}"),
	tpl("More options for {}", "{1} 的更多选项"),
	tpl("Fix with Agent: {}", "使用智能体修复：{1}"),
	tpl("Review {} before installing", "安装前检查 {1}"),
	tpl("The {} MCP server requires configuration parameters before it can be started.", "{1} MCP 服务需要先配置参数才能启动。"),
	tpl("Account this MCP server uses: {}", "此 MCP 服务使用的账号：{1}"),
	tpl("Retry loading {} configuration", "重试加载 {1} 配置"),
	tpl("Configure {}", "配置 {1}"),
	tpl("Disconnect {}", "断开 {1}"),
	tpl("Connect {}", "连接 {1}"),
	tpl("Sign in to {}", "登录 {1}"),
	tpl("Install {}", "安装 {1}"),
	tpl(`Install folder "{}" is already in use`, `安装目录“{1}”已被占用`),
	tpl("Manage {} app settings.", "管理 {1} 应用设置。"),
	tpl("Delete cookies for {}", "清除 {1} 的 Cookie"),
	tpl("Revoke all: {}", "全部撤销：{1}"),
	tpl("Shortcut {} for {}", "{2} 的快捷键 {1}"),
	tpl("Details for {}", "{1} 的详情"),
	tpl("Plugins in {}", "{1} 中的插件"),
	tpl("Switch environment ({})", "切换环境 ({1})"),
	tpl("Permission: {}", "权限：{1}"),
	tpl("Project: {}", "项目：{1}"),
	tpl("Message from {}", "来自 {1} 的消息"),
	tpl("App view for {}", "{1} 的应用视图"),
	tpl("Toggle Word Wrap{}", "切换自动换行{1}"),
	rx("`+${", "`\\+\\$\\{([^}]+)\\} more`", "`还有 $${${1}} 项`"),
	rx("`+${", "`\\+\\$\\{([^}]+)\\} attachments`", "`另有 $${${1}} 个附件`"),
	rx(" days`", "`\\$\\{([^}]+)\\} days`", "`$${${1}} 天`"),
	rx(" seconds`", "`\\$\\{([^}]+)\\} seconds`", "`$${${1}} 秒`"),
	tpl("Dismiss: {}", "忽略：{1}"),
	tpl("Failed to create {}", "创建 {1} 失败"),
	tpl(`Started "{}".`, `已启动“{1}”。`),
	tpl(`Failed to start "{}"`, `启动“{1}”失败`),
	tpl(`Failed to update "{}"`, `更新“{1}”失败`),
	tpl(`Failed to save "{}"`, `保存“{1}”失败`),
	tpl(`Deleted "{}".`, `已删除“{1}”。`),
	tpl(`Failed to delete "{}"`, `删除“{1}”失败`),
	tpl(`Enabled "{}".`, `已启用“{1}”。`),
	tpl(`Restarted "{}".`, `已重启“{1}”。`),
	tpl(`Created automation "{}".`, `已创建自动化任务“{1}”。`),
	tpl("Failed to save project settings: {}", "保存项目设置失败：{1}"),
	tpl("Failed to save settings: {}", "保存设置失败：{1}"),
	tpl("Remove context from {}", "移除 {1} 的上下文"),
	tpl("Using default {} name", "使用默认 {1} 名称"),
	tpl("Detached at {}", "游离头指针于 {1}"),
	rx("`Toggle ${", "`Toggle \\$\\{([^}]+)\\}`", "`切换 $${${1}}`"),
	rx("`Restart ${", "`Restart \\$\\{([^}]+)\\}`", "`重启 $${${1}}`"),
	rx("`Enable ${", "`Enable \\$\\{([^}]+)\\}`", "`启用 $${${1}}`"),
	rx("`Open ${", "`Open \\$\\{([^}]+)\\}`", "`打开 $${${1}}`"),
	rx("`Close ${", "`Close \\$\\{([^}]+)\\}`", "`关闭 $${${1}}`"),
	rx("`Stop ${", "`Stop \\$\\{([^}]+)\\}`", "`停止 $${${1}}`"),
	rx("`Remove ${", "`Remove \\$\\{([^}]+)\\}`", "`移除 $${${1}}`"),
	rx("`Cancel ${", "`Cancel \\$\\{([^}]+)\\}`", "`取消 $${${1}}`"),
	rx("`View ${", "`View \\$\\{([^}]+)\\}`", "`查看 $${${1}}`"),
	rx("`Show ${", "`Show \\$\\{([^}]+)\\}`", "`显示 $${${1}}`"),
	tpl("{} download progress", "{1} 下载进度"),
	tpl("{} color picker", "{1} 颜色选择器"),
	rx("`Error: ${", "`Error: \\$\\{([^}]+)\\}`", "`错误：$${${1}}`"),
	rx("`Keep: ${", "`Keep: \\$\\{([^}]+)\\}`", "`保留：$${${1}}`"),
	tpl("Scroll to: {} on page {}", "滚动至第 {2} 页的 {1}"),
	// Prefer localized l$b/S8b effort labels ("低"/"中"/"高"/"极高"/"最高") over server-sent English thinkingDisplayName ("High"/"Extra High")
	rx(`.thinkingDisplayName||`, `([a-zA-Z0-9_$]+)\.thinkingDisplayName\|\|\(Object\.hasOwn\(([a-zA-Z0-9_$]+),([a-zA-Z0-9_$]+)\)\?([a-zA-Z0-9_$]+)\[([a-zA-Z0-9_$]+)\]:void 0\)`, `(Object.hasOwn(${2},${3})?${4}[${5}]:void 0)||${1}.thinkingDisplayName`),
}

func init() {
	precomputePatchSlices := func(patches []l10nPatch) {
		for i := range patches {
			if len(patches[i].anchorBytes) == 0 && patches[i].anchor != "" {
				patches[i].anchorBytes = []byte(patches[i].anchor)
			}
			if patches[i].replBytes == nil && patches[i].repl != "" {
				patches[i].replBytes = []byte(patches[i].repl)
			}
		}
	}
	precomputePatchSlices(l10nPatches)
	for _, b := range l10nLangBundles {
		precomputePatchSlices(b.patches)
	}
}

func applyL10nPatchSet(data []byte, exacts []staticReplacement, patches []l10nPatch) []byte {
	var buf l10nPingPong
	buf.init(data)
	buf.applyPatchSet(exacts, patches)
	return buf.cur
}

func applyL10nPatches(data []byte) []byte {
	return applyL10nPatchSet(data, l10nExactPatches, l10nPatches)
}
