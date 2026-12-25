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
