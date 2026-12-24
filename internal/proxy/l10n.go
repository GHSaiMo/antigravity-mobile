package proxy

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"antigravity-mobile/internal/i18n"
)

// Gateway-level localization of the desktop workbench bundle (main.js).
//
// The bundle is translated once on the server (and cached by HandleDesktopStatic), so the
// browser never walks or mutates the DOM. Translation is a single linear pass over the
// bundle: every double-quoted string literal is looked up in hash tables, so cost is
// O(bundle size) regardless of how many phrases the dictionaries hold. (The former
// implementation ran one bytes.ReplaceAll per phrase and took ~10s for ~3800 rules.)
//
// Dictionaries:
//   - l10nAnywhere / l10nUIProp / l10nHeaderProp   (l10n_dict_legacy.go) migrated rules
//   - l10nSafe / l10nTern / l10nStrict              (l10n_dict_extra.go)  broader UI coverage
//   - l10nPatches                                   (l10n_patches.go)     dynamic, concatenated text
//
// Keys are the raw JS source between the quotes of a literal, so literals containing
// escapes (\n, \", …) must be written with the same escapes.

var reDisposeGC = regexp.MustCompile(`(this\._disposeEntry\([a-zA-Z0-9_$]+\)\s*\}\s*,\s*)(?:3E4|30000)(\s*\))`)
var reDisposeGCV2 = regexp.MustCompile(`(\b[a-zA-Z0-9_$]+\.gcTimer=setTimeout\(\(\)=>\{[a-zA-Z0-9_$]+\.[a-zA-Z0-9_$]+\.get\([a-zA-Z0-9_$]+\)===[a-zA-Z0-9_$]+&&[a-zA-Z0-9_$]+\.holds<=0&&[a-zA-Z0-9_$]+\([a-zA-Z0-9_$]+,[a-zA-Z0-9_$]+\)\},)(?:3E4|30000)(\))`)
var reOnboardingFeature = regexp.MustCompile(`onboarding:\{feature:\{enabled:!0,screens:\[[^\]]*\]\}`)
var reOnboardingNeedCheck = regexp.MustCompile(`\b([a-zA-Z0-9_$]+)=![a-zA-Z0-9_$]+\?\.length\|\|[a-zA-Z0-9_$]+\.includes\(2\)`)
var reHasOnboardingScreens = regexp.MustCompile(`hasOnboardingScreens:[a-zA-Z0-9_$]+`)
var reGoogleFontsImport = regexp.MustCompile(`@import\s+url\(\s*(?:'https://fonts\.googleapis\.com/[^'\r\n]*'|"https://fonts\.googleapis\.com/[^"\r\n]*"|\\'https://fonts\.googleapis\.com/[^'\r\n]*\\'|\\"https://fonts\.googleapis\.com/[^"\r\n]*\\"|https://fonts\.googleapis\.com/[^)\s\r\n]*)\s*\)\s*;?`)

// Anti-flicker patches for Desktop Web conversation switching (language-independent):
//  1. Expand initial slice from 50 -> 250 steps (and pagination batch 50 -> 250) so switching to a
//     conversation loads the full visible history in one shot instead of 5-6 sequential waterfalls
//     that leave content centered/mid-screen before jumping down to the bottom.
var reInitialStepsSlice = regexp.MustCompile(`(\{startIndex:)-50(\},[a-zA-Z0-9_$]+=\{startIndex:-1\},[a-zA-Z0-9_$]+=\{startIndex:0,endIndexExclusive:0\},[a-zA-Z0-9_$]+=\{expansion:\{)minBatchSize:15,multiplier:\.5,maxBatchSize:50(\})`)

//  2. Stabilize toolGroupCollapsible React key when older steps prepend at r[0] (previously keyed
//     by r[0], causing React to unmount/remount j4 on every pagination chunk and flash opacity 0->1).
var reToolGroupKey = regexp.MustCompile(`(\w+)=(\w+)\((\w+)\[0\]\?\.metadata\);(\w+)\.push\(\{type:"toolGroupCollapsible",key:` + "`tools-\\$\\{\\w+>=0\\?\\w+:`pos\\$\\{(\\w+)\\}`\\}`" + `,steps:\w+,debugMode:(\w+),isActive:(\w+),isRunning:(\w+),focus:(\w+\.focus)\}\)`)

// 3. Stabilize subagentGroupCollapsible React key by last step index instead of first step index.
var reSubagentGroupKey = regexp.MustCompile(`(\w+)=(\w+)\((\w+)\[0\]\?\.metadata\);(\w+)\.push\(\{type:"subagentGroupCollapsible",key:\w+>=0\?` + "`subagent-group-\\$\\{\\w+\\}`" + `:` + "`subagent-group-pos-\\$\\{\\w+\\.length\\}`" + `,steps:\w+\}\)`)

//  4. Initialize j4 collapsible expanded & opacity state from isActive on mount to eliminate
//     the 1-frame opacity:0 + translateY(-6px) flash when opening an active conversation.
var reJ4InitState = regexp.MustCompile(`var \[(\w+),(\w+)\]=\(0,(\w+)\.useState\)\((\w+)\);(\w+)=typeof \w+==="function"\?\w+\(\w+\):\w+;var (\w+)=(\w+)\?\?\(typeof \w+==="string"\?\w+:void 0\);\w+=\(0,\w+\.useRef\)\(\w+\);\w+&&\(\w+\.current=!0\);var \[(\w+),(\w+)\]=\(0,\w+\.useState\)\(!1\);(\w+)!==void 0&&\w+!==\w+&&\(\w+\(\w+\),\w+\(\w+\)\);`)
var reJ4OpacityInit = regexp.MustCompile(`var \[(\w+),(\w+)\]=\(0,(\w+)\.useState\)\((\w+)\);\(0,\w+\.useEffect\)\(\(\)=>\{(\w+)\?requestAnimationFrame\(\(\)=>\w+\(!0\)\):\w+\(!1\)\},\[\w+\]\);`)

// l10nMaxLiteral bounds how far we look for a literal's closing quote.
const l10nMaxLiteral = 600

// uiPropKeys are the legacy property names whose string values l10nUIProp may translate.
var uiPropKeys = map[string]bool{
	"text": true, "label": true, "tooltip": true, "tooltipText": true,
	"placeholder": true, "title": true, `"aria-label"`: true,
}

// uiKeyExact / uiKeySuffixes decide whether `key:"literal"` carries user-visible text.
// The dictionaries are curated, so a generous key list is safe: a literal is only ever
// replaced when its exact text is in a dictionary.
var uiKeyExact = map[string]bool{
	"text": true, "label": true, "title": true, "tooltip": true, "tooltipText": true,
	"placeholder": true, "description": true, "subtitle": true, "detail": true,
	"alt": true, "header": true, "heading": true, "caption": true, "hint": true,
	"message": true, "emptyMessage": true, `"aria-label"`: true, "ariaLabel": true,
	"linkLabel": true, "deleteTitle": true, "buttonText": true, "mainContent": true,
	"content": true, "error": true, "reason": true, "prefix": true, "displayName": true,
}

var uiKeySuffixes = []string{"Label", "Title", "Placeholder", "Tooltip", "Description", "Text", "Subtitle", "Message", "Caption", "Hint"}

func isUIKey(key string) bool {
	if uiKeyExact[key] {
		return true
	}
	for _, s := range uiKeySuffixes {
		if len(key) > len(s) && key[len(key)-len(s):] == s {
			return true
		}
	}
	return false
}

type literalCtx struct {
	call    bool   // literal is the argument of includes( / indexOf( / startsWith( (matches server text)
	compare bool   // literal is the operand of ===, !==, ==, !=, case
	key     string // object-literal property key for `key:"literal"` ("" when not a property value)
	tern    bool   // literal is a ternary branch (`c?"literal":x` or `c?x:"literal"`)
	child   bool   // positional createElement child: `...},"literal")` / `null,"literal",`
}

func tailHas(w []byte, suffix string) bool { return bytes.HasSuffix(w, []byte(suffix)) }

// endsWithWord reports whether w ends with the keyword word (not as part of a longer identifier).
func endsWithWord(w []byte, word string) bool {
	if !tailHas(w, word) {
		return false
	}
	n := len(w) - len(word)
	return n == 0 || !isIdentByte(w[n-1])
}

func isIdentByte(c byte) bool {
	return c == '_' || c == '$' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// literalContext inspects the bytes around the literal opening at data[start] and data[end]
// (closing quote).
func literalContext(data []byte, start, end int) literalCtx {
	var c literalCtx
	lo := start - 64
	if lo < 0 {
		lo = 0
	}
	w := bytes.TrimRight(data[lo:start], " \n\t")
	if tailHas(w, ".includes(") || tailHas(w, "indexOf(") || tailHas(w, ".startsWith(") {
		c.call = true
		return c
	}
	if tailHas(w, "===") || tailHas(w, "!==") || tailHas(w, "==") || tailHas(w, "!=") || tailHas(w, "case") {
		c.compare = true
		return c
	}
	n := len(w)
	if n > 0 && w[n-1] == '?' || tailHas(w, "??") || tailHas(w, "||") || tailHas(w, "=>") || endsWithWord(w, "return") {
		c.tern = true
		return c
	}
	if n > 0 && w[n-1] == '=' && !tailHas(w, "==") {
		// destructuring default `{cancelLabel:l="Cancel"}`: report the outer property key
		k := n - 2
		for k >= 0 && isIdentByte(w[k]) {
			k--
		}
		if k >= 0 && w[k] == ':' {
			j := k - 1
			e := j
			for j >= 0 && isIdentByte(w[j]) {
				j--
			}
			if j < e {
				c.key = string(w[j+1 : e+1])
			}
		} else if !tailHas(w, "]=") {
			c.tern = true // `x="label"` assignment (but not a TS enum reverse mapping `E[E.A=1]="A"`)
		}
		return c
	}
	if n > 0 && w[n-1] == ':' {
		// `{key:"x"}` property value, or the else-branch of a ternary.
		j := n - 2
		k := j
		key := ""
		if j >= 0 && w[j] == '"' { // quoted key such as "aria-label"
			k = j - 1
			for k >= 0 && (isIdentByte(w[k]) || w[k] == '-') {
				k--
			}
			if k >= 0 && w[k] == '"' {
				key = string(w[k : j+1])
				k--
			}
		} else {
			for k >= 0 && isIdentByte(w[k]) {
				k--
			}
			if k < j {
				key = string(w[k+1 : j+1])
			}
		}
		p := k
		for p >= 0 && (w[p] == ' ' || w[p] == '\n' || w[p] == '\t') {
			p--
		}
		if key != "" && (p < 0 || w[p] == '{' || w[p] == ',') {
			c.key = key
		} else {
			c.tern = true
		}
		return c
	}
	if end+1 < len(data) && (data[end+1] == ',' || data[end+1] == ')') &&
		(tailHas(w, "},") || tailHas(w, "),") || tailHas(w, "null,")) {
		c.child = true
	}
	return c
}

// isObjectPropertyKey reports whether the double-quoted literal at data[start:end+1] is
// a JS object literal property key (`{"Key": value}` or `, "Key": value}`).
// Distinguishes object keys from ternary branches (`c?"Key":x`) and `case "Key":`.
func isObjectPropertyKey(data []byte, start, end int) bool {
	j := end + 1
	for j < len(data) && (data[j] == ' ' || data[j] == '\t' || data[j] == '\n' || data[j] == '\r') {
		j++
	}
	if j >= len(data) || data[j] != ':' {
		return false
	}
	i := start - 1
	for i >= 0 && (data[i] == ' ' || data[i] == '\t' || data[i] == '\n' || data[i] == '\r') {
		i--
	}
	return i >= 0 && (data[i] == '{' || data[i] == ',')
}

// translateLiteral returns the translation for the literal content at data[start:end+1].
func translateLiteral(data []byte, start, end int) (string, bool) {
	content := data[start+1 : end]
	if len(content) < 2 {
		return "", false
	}
	zhAny, inAny := l10nAnywhere[string(content)]
	zhProp, inProp := l10nUIProp[string(content)]
	zhHdr, inHdr := l10nHeaderProp[string(content)]
	zhSafe, inSafe := l10nSafe[string(content)]
	zhTern, inTern := l10nTern[string(content)]
	zhStrict, inStrict := l10nStrict[string(content)]
	if !inAny && !inProp && !inHdr && !inSafe && !inTern && !inStrict {
		return "", false
	}
	ctx := literalContext(data, start, end)
	if ctx.call {
		return "", false
	}
	// Legacy anywhere-rules also translate ===/case operands (settings navigation uses its
	// titles as ids), but NEVER rewrite object-literal property keys (`{"Key": ...}`).
	if inAny && !isObjectPropertyKey(data, start, end) {
		return zhAny, true
	}
	if ctx.compare {
		return "", false
	}
	if inProp && uiPropKeys[ctx.key] {
		return zhProp, true
	}
	if inHdr && ctx.key == "header" {
		return zhHdr, true
	}
	uiKey := ctx.key != "" && isUIKey(ctx.key)
	if inStrict && (uiKey || ctx.child) {
		return zhStrict, true
	}
	if inTern && (uiKey || ctx.child || ctx.tern) {
		return zhTern, true
	}
	if inSafe && (ctx.key == "" || uiKey) {
		return zhSafe, true
	}
	return "", false
}

// translateStringLiterals does the single-pass dictionary translation.
// Every `"` is tried as a literal opening so a stray quote inside a regex, template or
// single-quoted string can never desynchronise the scan.
func translateStringLiterals(data []byte) []byte {
	return translateStringLiteralsInto(data, nil)
}

func translateStringLiteralsInto(data, dst []byte) []byte {
	var out []byte
	last := 0
	i := 0
	for i < len(data) {
		q := bytes.IndexByte(data[i:], '"')
		if q < 0 {
			break
		}
		start := i + q
		end := -1
		limit := start + l10nMaxLiteral
		if limit > len(data) {
			limit = len(data)
		}
		for j := start + 1; j < limit; j++ {
			c := data[j]
			if c == '\\' {
				j++
				continue
			}
			if c == '\n' {
				break
			}
			if c == '"' {
				end = j
				break
			}
		}
		if end > 0 {
			if zh, ok := translateLiteral(data, start, end); ok {
				if out == nil {
					out = ensureL10nScratch(dst, len(data))
				}
				out = append(out, data[last:start+1]...)
				out = append(out, zh...)
				last = end
				i = end + 1
				continue
			}
		}
		i = start + 1
	}
	if out == nil {
		return data
	}
	return append(out, data[last:]...)
}

var (
	anchorGoogleFontsImport  = []byte("fonts.googleapis.com/")
	replGoogleFontsImport    = []byte("/* @import disabled */")
	oldDisposeGCFast         = []byte("this._disposeEntry(a)},3E4)")
	newDisposeGCFast         = []byte("this._disposeEntry(a)},0)")
	anchorDisposeGC          = []byte("this._disposeEntry(")
	anchorDisposeGCV2        = []byte(".gcTimer=setTimeout(")
	replDisposeGC            = []byte("${1}0${2}")
	anchorOnboardingNeed     = []byte(".includes(2)")
	replOnboardingNeed       = []byte("${1}=!1")
	anchorHasOnboarding      = []byte("hasOnboardingScreens:")
	replHasOnboarding        = []byte("hasOnboardingScreens:!1")
	anchorOnboardingFeature  = []byte("onboarding:{feature:{enabled:!0,screens:[")
	replOnboardingFeature    = []byte("onboarding:{feature:{enabled:!1,screens:[]}")
	anchorInitialStepsSlice  = []byte("minBatchSize:15,multiplier:.5,maxBatchSize:50")
	replInitialStepsSlice    = []byte("${1}-250${2}minBatchSize:50,multiplier:1,maxBatchSize:250${3}")
	anchorToolGroupKey       = []byte(`type:"toolGroupCollapsible"`)
	replToolGroupKey         = []byte(`${1}=${2}(${3}[${3}.length-1]?.metadata);${4}.push({type:"toolGroupCollapsible",key:${8}?"tools-active":` + "`tools-end-$${${1}>=0?${1}:`pos$${${5}}`}`" + `,steps:${3},debugMode:${6},isActive:${7},isRunning:${8},focus:${9}})`)
	anchorSubagentGroupKey   = []byte(`type:"subagentGroupCollapsible"`)
	replSubagentGroupKey     = []byte(`${1}=${2}(${3}[${3}.length-1]?.metadata);${4}.push({type:"subagentGroupCollapsible",key:${1}>=0?` + "`subagent-group-$${${1}}`" + `:` + "`subagent-group-pos-$${${4}.length}`" + `,steps:${3}})`)
	anchorJ4InitState        = []byte(`.current=!0);var [`)
	replJ4InitState          = []byte(`var _j4i=${10}!==void 0?${10}:${4};var [${1},${2}]=(0,${3}.useState)(_j4i);${5}=typeof ${5}==="function"?${5}(${1}):${5};var ${6}=${7}??(typeof ${5}==="string"?${5}:void 0);${7}=(0,${3}.useRef)(_j4i);${1}&&(${7}.current=!0);var [${8},${9}]=(0,${3}.useState)(${10}??!1);${10}!==void 0&&${10}!==${8}&&(${9}(${10}),${2}(${10}));`)
	anchorJ4OpacityInit      = []byte("?requestAnimationFrame((")
	replJ4OpacityInit        = []byte(`var [${1},${2}]=(0,${3}.useState)(${5});(0,${3}.useEffect)(()=>{${5}?requestAnimationFrame(()=>${2}(!0)):${2}(!1)},[${5}]);`)
)

func patchMainJSInto(buf *l10nPingPong) {
	// Strip blocking Google Fonts stylesheet imports to eliminate 15-30s browser render lock.
	// Replace the entire @import statement with a self-contained closed CSS comment so it never
	// leaves an unclosed `/*` that would swallow subsequent SVG <style> rules (e.g. Mermaid vars).
	buf.replaceRegexpWindowed(reGoogleFontsImport, anchorGoogleFontsImport, replGoogleFontsImport, 2048)

	// Immediately abort old conversation StreamAgentStateUpdates streams upon session switch.
	// Upstream TrajectoriesContextProvider sets a 30-second delay (3E4 ms) in _scheduleGc
	// before calling _disposeEntry(session) and aborting the stream's AbortController.
	// In HTTP/1.1 (plain HTTP to localhost/LAN), Chrome caps concurrent connections at 6 per origin.
	// When switching sessions, these lingering long-lived streams saturate Chrome's connection pool,
	// causing subsequent requests (and new session streams) to stall in browser queue for exactly 30 seconds.
	// Replacing 3E4 with 0 ensures the previous conversation's stream AbortController aborts on the next event loop tick.
	if !buf.replaceExact(oldDisposeGCFast, newDisposeGCFast) {
		buf.replaceRegexpWindowed(reDisposeGC, anchorDisposeGC, replDisposeGC, 256)
	}
	// Antigravity 2.38.0+: devirtualized TrajectoriesContextProvider _scheduleGc helper
	// (`c.gcTimer=setTimeout(()=>{a.JSC$...__states.get(b)===c&&c.holds<=0&&cub(a,b)},3E4)`).
	buf.replaceRegexpWindowed(reDisposeGCV2, anchorDisposeGCV2, replDisposeGC, 512)

	// Completely disable web onboarding / login redirect trap in main.js.
	// When accessed via browser, upstream main.js enables onboarding screens [2, 7, 1, 8] or [7]
	// and checks `q = !p?.length || p.includes(2)`. If transient auth validation latency occurs
	// or before JetboxSubscribeToState sets agentOnboardingCompleted=2, TanStack router or the
	// auth listener immediately redirects to `/onboarding?login=true` ("安全声明与数据使用"),
	// where it gets trapped because `c.login` prevents automatic redirection back to `/`.
	// Neutralizing `q = !1` / `p = !1`, `hasOnboardingScreens: !1`, and disabling onboarding
	// feature flags prevents any web redirection to /onboarding across minified variable renames.
	buf.replaceRegexpWindowed(reOnboardingNeedCheck, anchorOnboardingNeed, replOnboardingNeed, 256)
	buf.replaceRegexpWindowed(reHasOnboardingScreens, anchorHasOnboarding, replHasOnboarding, 128)
	buf.replaceRegexpWindowed(reOnboardingFeature, anchorOnboardingFeature, replOnboardingFeature, 512)

	// Eliminate multi-flash & mid-screen layout jump when switching to long/active conversations.
	buf.replaceRegexpWindowed(reInitialStepsSlice, anchorInitialStepsSlice, replInitialStepsSlice, 512)
	buf.replaceRegexpWindowed(reToolGroupKey, anchorToolGroupKey, replToolGroupKey, 512)
	buf.replaceRegexpWindowed(reSubagentGroupKey, anchorSubagentGroupKey, replSubagentGroupKey, 512)
	buf.replaceRegexpWindowed(reJ4InitState, anchorJ4InitState, replJ4InitState, 512)
	buf.replaceRegexpWindowed(reJ4OpacityInit, anchorJ4OpacityInit, replJ4OpacityInit, 512)
}

// PatchMainJS applies essential non-language runtime patches to upstream main.js
// (stripping blocking Google Fonts imports, eliminating the 30s session-switch stream GC stall,
// and neutralizing web onboarding redirect traps) while leaving UI copy in pristine native English.
func PatchMainJS(data []byte) []byte {
	var buf l10nPingPong
	buf.init(data)
	patchMainJSInto(&buf)
	return buf.cur
}

type l10nLangBundle struct {
	exacts     []staticReplacement
	patches    []l10nPatch
	anywhere   map[string]string
	uiProp     map[string]string
	headerProp map[string]string
	safe       map[string]string
}

var l10nLangBundles = map[string]l10nLangBundle{
	i18n.LangZhHant: {l10nExactPatchesZhHant, l10nPatchesZhHant, l10nAnywhereZhHant, l10nUIPropZhHant, l10nHeaderPropZhHant, l10nSafeZhHant},
	i18n.LangJa:     {l10nExactPatchesJa, l10nPatchesJa, l10nAnywhereJa, l10nUIPropJa, l10nHeaderPropJa, l10nSafeJa},
	i18n.LangTr:     {l10nExactPatchesTr, l10nPatchesTr, l10nAnywhereTr, l10nUIPropTr, l10nHeaderPropTr, l10nSafeTr},
	i18n.LangVi:     {l10nExactPatchesVi, l10nPatchesVi, l10nAnywhereVi, l10nUIPropVi, l10nHeaderPropVi, l10nSafeVi},
	i18n.LangKo:     {l10nExactPatchesKo, l10nPatchesKo, l10nAnywhereKo, l10nUIPropKo, l10nHeaderPropKo, l10nSafeKo},
	i18n.LangPtBR:   {l10nExactPatchesPtBR, l10nPatchesPtBR, l10nAnywherePtBR, l10nUIPropPtBR, l10nHeaderPropPtBR, l10nSafePtBR},
	i18n.LangRu:     {l10nExactPatchesRu, l10nPatchesRu, l10nAnywhereRu, l10nUIPropRu, l10nHeaderPropRu, l10nSafeRu},
	i18n.LangEs:     {l10nExactPatchesEs, l10nPatchesEs, l10nAnywhereEs, l10nUIPropEs, l10nHeaderPropEs, l10nSafeEs},
	i18n.LangDe:     {l10nExactPatchesDe, l10nPatchesDe, l10nAnywhereDe, l10nUIPropDe, l10nHeaderPropDe, l10nSafeDe},
	i18n.LangFr:     {l10nExactPatchesFr, l10nPatchesFr, l10nAnywhereFr, l10nUIPropFr, l10nHeaderPropFr, l10nSafeFr},
	i18n.LangId:     {l10nExactPatchesId, l10nPatchesId, l10nAnywhereId, l10nUIPropId, l10nHeaderPropId, l10nSafeId},
	i18n.LangTh:     {l10nExactPatchesTh, l10nPatchesTh, l10nAnywhereTh, l10nUIPropTh, l10nHeaderPropTh, l10nSafeTh},
	i18n.LangIt:     {l10nExactPatchesIt, l10nPatchesIt, l10nAnywhereIt, l10nUIPropIt, l10nHeaderPropIt, l10nSafeIt},
	i18n.LangPl:     {l10nExactPatchesPl, l10nPatchesPl, l10nAnywherePl, l10nUIPropPl, l10nHeaderPropPl, l10nSafePl},
	i18n.LangAr:     {l10nExactPatchesAr, l10nPatchesAr, l10nAnywhereAr, l10nUIPropAr, l10nHeaderPropAr, l10nSafeAr},
	i18n.LangUk:     {l10nExactPatchesUk, l10nPatchesUk, l10nAnywhereUk, l10nUIPropUk, l10nHeaderPropUk, l10nSafeUk},
	i18n.LangHe:     {l10nExactPatchesHe, l10nPatchesHe, l10nAnywhereHe, l10nUIPropHe, l10nHeaderPropHe, l10nSafeHe},
	i18n.LangMs:     {l10nExactPatchesMs, l10nPatchesMs, l10nAnywhereMs, l10nUIPropMs, l10nHeaderPropMs, l10nSafeMs},
}

// LocalizeMainJSForLang applies PatchMainJS and optional static UI localization for lang ("zh" | "zh-Hant" | "en" | "ja" | "tr" | "vi" | "ko" | "pt-BR" | "ru" | "es" | "de" | "fr" | "id" | "th" | "it" | "pl" | "ar" | "uk" | "he" | "ms").
// English ("en") returns patched native upstream English without text rewriting.
func LocalizeMainJSForLang(data []byte, lang string) []byte {
	var buf l10nPingPong
	buf.init(data)
	patchMainJSInto(&buf)
	if l10nDisabled("bundle") {
		return buf.cur
	}
	norm := i18n.NormalizeLang(lang)
	if norm == i18n.LangZh {
		// Patches match raw upstream text, so they run before the literal pass.
		buf.applyPatchSet(l10nExactPatches, l10nPatches)
		return translateStringLiteralsInto(buf.cur, buf.scratch)
	}
	if bundle, ok := l10nLangBundles[norm]; ok {
		buf.applyPatchSet(bundle.exacts, bundle.patches)
		return translateStringLiteralsWithMapsInto(buf.cur, buf.scratch, bundle.anywhere, bundle.uiProp, bundle.headerProp, bundle.safe)
	}
	return buf.cur
}

func translateLiteralWithMaps(data []byte, start, end int, anywhere, uiProp, headerProp, safe map[string]string) (string, bool) {
	content := data[start+1 : end]
	if len(content) < 2 {
		return "", false
	}
	trAny, inAny := anywhere[string(content)]
	trProp, inProp := uiProp[string(content)]
	trHdr, inHdr := headerProp[string(content)]
	trSafe, inSafe := safe[string(content)]
	if !inAny && !inProp && !inHdr && !inSafe {
		return "", false
	}
	ctx := literalContext(data, start, end)
	if ctx.call {
		return "", false
	}
	if inAny && !isObjectPropertyKey(data, start, end) {
		return trAny, true
	}
	if ctx.compare {
		return "", false
	}
	uiKey := ctx.key != "" && isUIKey(ctx.key)
	if inProp && (uiKey || ctx.child || ctx.tern) {
		return trProp, true
	}
	if inHdr && ctx.key == "header" {
		return trHdr, true
	}
	if inSafe && (ctx.key == "" || uiKey) && !isObjectPropertyKey(data, start, end) {
		return trSafe, true
	}
	return "", false
}

func translateStringLiteralsWithMaps(data []byte, anywhere, uiProp, headerProp, safe map[string]string) []byte {
	return translateStringLiteralsWithMapsInto(data, nil, anywhere, uiProp, headerProp, safe)
}

func translateStringLiteralsWithMapsInto(data, dst []byte, anywhere, uiProp, headerProp, safe map[string]string) []byte {
	var out []byte
	last := 0
	i := 0
	for i < len(data) {
		q := bytes.IndexByte(data[i:], '"')
		if q < 0 {
			break
		}
		start := i + q
		end := -1
		limit := start + l10nMaxLiteral
		if limit > len(data) {
			limit = len(data)
		}
		for j := start + 1; j < limit; j++ {
			c := data[j]
			if c == '\\' {
				j++
				continue
			}
			if c == '\n' {
				break
			}
			if c == '"' {
				end = j
				break
			}
		}
		if end > 0 {
			if tr, ok := translateLiteralWithMaps(data, start, end, anywhere, uiProp, headerProp, safe); ok {
				if out == nil {
					out = ensureL10nScratch(dst, len(data))
				}
				out = append(out, data[last:start+1]...)
				out = append(out, tr...)
				last = end
				i = end + 1
				continue
			}
		}
		i = start + 1
	}
	if out == nil {
		return data
	}
	return append(out, data[last:]...)
}

// LocalizeMainJS performs zero-runtime-overhead static Chinese localization on main.js.
func LocalizeMainJS(data []byte) []byte {
	return LocalizeMainJSForLang(data, i18n.LangZh)
}

var (
	desktopI18nDictMu    sync.RWMutex
	desktopI18nDictCache = make(map[string]map[string]string)

	reChromeI18nPlaceholder = regexp.MustCompile(`\$(?:[A-Za-z0-9_@]+\$|\d+)`)
)

func unescapeJSLiteral(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			b.WriteByte(s[i])
			continue
		}
		switch s[i+1] {
		case 'n':
			b.WriteByte('\n')
			i++
		case 'r':
			b.WriteByte('\r')
			i++
		case 't':
			b.WriteByte('\t')
			i++
		case '"':
			b.WriteByte('"')
			i++
		case '\'':
			b.WriteByte('\'')
			i++
		case '\\':
			b.WriteByte('\\')
			i++
		case '/':
			b.WriteByte('/')
			i++
		case 'u':
			if i+5 < len(s) {
				if v, err := strconv.ParseUint(s[i+2:i+6], 16, 32); err == nil {
					b.WriteRune(rune(v))
					i += 5
					continue
				}
			}
			b.WriteByte(s[i])
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func mergeL10nMapIntoCatalogDict(dst, src map[string]string) {
	for k, v := range src {
		uk := unescapeJSLiteral(k)
		uv := unescapeJSLiteral(v)
		if uk != "" && uv != "" {
			dst[uk] = uv
		}
	}
}

func desktopI18nDictForLang(norm string) map[string]string {
	if norm == "" || norm == i18n.LangEn {
		return nil
	}
	desktopI18nDictMu.RLock()
	cached, ok := desktopI18nDictCache[norm]
	desktopI18nDictMu.RUnlock()
	if ok {
		return cached
	}

	var dict map[string]string
	if norm == i18n.LangZh {
		dict = make(map[string]string, len(l10nSafe)+len(l10nTern)+len(l10nStrict)+len(l10nHeaderProp)+len(l10nUIProp)+len(l10nAnywhere))
		mergeL10nMapIntoCatalogDict(dict, l10nSafe)
		mergeL10nMapIntoCatalogDict(dict, l10nTern)
		mergeL10nMapIntoCatalogDict(dict, l10nStrict)
		mergeL10nMapIntoCatalogDict(dict, l10nHeaderProp)
		mergeL10nMapIntoCatalogDict(dict, l10nUIProp)
		mergeL10nMapIntoCatalogDict(dict, l10nAnywhere)
	} else if bundle, exists := l10nLangBundles[norm]; exists {
		dict = make(map[string]string, len(bundle.safe)+len(bundle.headerProp)+len(bundle.uiProp)+len(bundle.anywhere))
		mergeL10nMapIntoCatalogDict(dict, bundle.safe)
		mergeL10nMapIntoCatalogDict(dict, bundle.headerProp)
		mergeL10nMapIntoCatalogDict(dict, bundle.uiProp)
		mergeL10nMapIntoCatalogDict(dict, bundle.anywhere)
	}

	desktopI18nDictMu.Lock()
	if existing, exists := desktopI18nDictCache[norm]; exists {
		desktopI18nDictMu.Unlock()
		return existing
	}
	desktopI18nDictCache[norm] = dict
	desktopI18nDictMu.Unlock()
	return dict
}

func lookupDesktopCatalogMessage(dict map[string]string, msg string) (string, bool) {
	if tr, ok := dict[msg]; ok {
		return tr, true
	}
	if strings.HasSuffix(msg, "…") {
		if tr, ok := dict[strings.TrimSuffix(msg, "…")+"..."]; ok {
			return tr, true
		}
	} else if strings.HasSuffix(msg, "...") {
		if tr, ok := dict[strings.TrimSuffix(msg, "...")+"…"]; ok {
			return tr, true
		}
	}
	return "", false
}

func preservesChromeI18nPlaceholders(src, dst string) bool {
	srcTokens := reChromeI18nPlaceholder.FindAllString(src, -1)
	if len(srcTokens) == 0 {
		return true
	}
	dstTokens := reChromeI18nPlaceholder.FindAllString(dst, -1)
	if len(dstTokens) != len(srcTokens) {
		return false
	}
	counts := make(map[string]int, len(srcTokens))
	for _, tok := range srcTokens {
		counts[tok]++
	}
	for _, tok := range dstTokens {
		counts[tok]--
		if counts[tok] < 0 {
			return false
		}
	}
	return true
}

func marshalJSONNoHTMLEscape(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func hasNonASCIILetter(s string) bool {
	for _, r := range s {
		if r > 127 && unicode.IsLetter(r) {
			return true
		}
	}
	return false
}

// LocalizeDesktopI18nCatalogForLang translates the "message" values inside an upstream
// Antigravity 2.41.1+ chrome.i18n English JSON catalog (`{"<id>": {"message": "..."}, ...}`)
// using Multigravity's existing Desktop Workbench localization dictionaries.
// Unknown entries, non-object entries, extra metadata (e.g. "placeholders"), and English ("en")
// are preserved verbatim; malformed JSON fails open and returns data unchanged.
func LocalizeDesktopI18nCatalogForLang(data []byte, lang string) []byte {
	return localizeDesktopI18nCatalogForLang(data, lang, false)
}

// SupplementNativeDesktopI18nCatalogForLang lightly supplements an already-localized upstream
// Antigravity native catalog (e.g. /i18n/zh-CN.json, /i18n/ja.json, /i18n/de.json) by translating
// only genuinely untranslated multi-word English phrases (containing a space and no non-ASCII letters).
// Restricting to multi-word phrases preserves 100% of official single-word terminology choices
// (e.g. "Skill", German "Filter") with zero false-friend collisions while still filling remaining
// untranslated sentences such as "Your quota for this model is running low.".
func SupplementNativeDesktopI18nCatalogForLang(data []byte, lang string) []byte {
	return localizeDesktopI18nCatalogForLang(data, lang, true)
}

func localizeDesktopI18nCatalogForLang(data []byte, lang string, multiWordOnly bool) []byte {
	if len(data) == 0 || l10nDisabled("bundle") {
		return data
	}
	norm := i18n.NormalizeLang(lang)
	dict := desktopI18nDictForLang(norm)
	if len(dict) == 0 {
		return data
	}

	var catalog map[string]json.RawMessage
	if err := json.Unmarshal(data, &catalog); err != nil || len(catalog) == 0 {
		return data
	}

	changed := false
	for id, rawEntry := range catalog {
		trimmed := bytes.TrimSpace(rawEntry)
		if len(trimmed) == 0 || trimmed[0] != '{' {
			continue
		}
		var entry map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &entry); err != nil {
			continue
		}
		msgRaw, hasMsg := entry["message"]
		if !hasMsg {
			continue
		}
		var msg string
		if err := json.Unmarshal(msgRaw, &msg); err != nil || msg == "" {
			continue
		}
		if multiWordOnly && (!strings.ContainsRune(msg, ' ') || hasNonASCIILetter(msg)) {
			continue
		}
		tr, hit := lookupDesktopCatalogMessage(dict, msg)
		if !hit || tr == "" || tr == msg {
			continue
		}
		if _, hasPlaceholders := entry["placeholders"]; hasPlaceholders && strings.ContainsRune(msg, '$') {
			if !preservesChromeI18nPlaceholders(msg, tr) {
				continue
			}
		}
		encodedMsg, err := marshalJSONNoHTMLEscape(tr)
		if err != nil {
			continue
		}
		entry["message"] = json.RawMessage(encodedMsg)
		encodedEntry, err := marshalJSONNoHTMLEscape(entry)
		if err != nil {
			continue
		}
		catalog[id] = json.RawMessage(encodedEntry)
		changed = true
	}

	if !changed {
		return data
	}
	out, err := marshalJSONNoHTMLEscape(catalog)
	if err != nil {
		return data
	}
	return out
}
