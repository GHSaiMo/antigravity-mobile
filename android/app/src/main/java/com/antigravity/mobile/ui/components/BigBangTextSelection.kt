package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.loc
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectDragGesturesAfterLongPress
import androidx.compose.foundation.gestures.scrollBy
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.service.MathSymbolProcessor
import com.antigravity.mobile.ui.theme.AntigravityTheme
import kotlinx.coroutines.delay
import java.text.BreakIterator
import java.util.Locale

internal object BigBangPalette {
    val LightCanvas = Color(0xFFF2F3F7)
    val LightHintStrip = Color(0xFFF9FAFC)
    val LightAccent = Color(0xFF4F46E5)
    val LightWordBg = Color(0xFFFFFFFF)
    val LightWordBorder = Color(0x180F172A)
    val LightWordText = Color(0xFF18181B)
    val LightPunctBg = Color(0x9EFFFFFF)
    val LightPunctBorder = Color(0x0F0F172A)
    val LightPunctText = Color(0xFF71717A)
    val LightCodeBg = Color(0xFFF9FBFE)
    val LightCodeBorder = Color(0xFFD5DCE6)
    val LightCodeText = Color(0xFF1E293B)
    val LightNeutralBtnBg = Color(0xFFF2F2F7)
    val LightDisabledQuoteBg = Color(0x1C4F46E5)
    val LightDisabledQuoteFg = Color(0x944F46E5)
    val LightActiveSideBtnBg = Color(0x214F46E5)
}

@Immutable
data class BigBangToken(
    val globalIndex: Int,
    val sectionIndex: Int,
    val displayText: String,
    val startOffset: Int, // UTF-16 offset into document.fullText
    val endOffset: Int,   // UTF-16 offset (exclusive) into document.fullText
    val isCodeLine: Boolean,
    val isHeading: Boolean,
    val isPunctuation: Boolean
)

@Immutable
data class BigBangSection(
    val sectionIndex: Int,
    val isCodeBlock: Boolean,
    val isHeading: Boolean,
    val tokens: List<BigBangToken>
)

@Immutable
data class BigBangDocument(
    val fullText: String,
    val sections: List<BigBangSection>,
    val allTokens: List<BigBangToken>
) {
    fun extractText(range: IntRange): String {
        if (allTokens.isEmpty()) return ""
        val lo = range.first.coerceIn(0, allTokens.lastIndex)
        val hi = range.last.coerceIn(lo, allTokens.lastIndex)
        val start = allTokens[lo].startOffset
        val end = allTokens[hi].endOffset
        if (start < 0 || end < start || end > fullText.length) return ""
        return fullText.substring(start, end)
    }
}

object BigBangTokenizer {
    /**
     * Protects structured technical and numeric atoms from shattering before natural-language
     * tokenization: URLs, emails, ASCII file paths (+line refs), CLI flags, hex colors,
     * slash/@ mentions, IPv4(:port), ISO dates/times, snake_case / kebab-case / dot.member /
     * camelCase identifiers, semver tags, mixed alphanumeric specs (e.g. 2C2G, tw2, 20G),
     * and numeric quantities with currency/sign/range/unit/per-period suffixes.
     */
    private val ATOMIC_TECH_REGEX = Regex(
        listOf(
            """https?://[^\s<>)\]"'”’，。！？；、）】》」』]+""",
            """\b[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}\b""",
            """(?:[.~]?/[A-Za-z0-9_.\-][A-Za-z0-9_.\-/]*(?::\d+(?:-\d+)?)?|(?<![A-Za-z0-9_./\-])[A-Za-z0-9_\-]+(?:/[A-Za-z0-9_.\-]+)+(?::\d+(?:-\d+)?)?)""",
            """(?<![A-Za-z0-9_])--?[A-Za-z][A-Za-z0-9\-_]*(?:=[^\s,，。；;）)]+)?""",
            """#[0-9A-Fa-f]{3,8}\b""",
            """(?<![A-Za-z0-9_])[/@][A-Za-z0-9_\-.]+""",
            """\b(?:\d{1,3}\.){3}\d{1,3}(?::\d{1,5})?\b""",
            """\b\d{4}[-/.]\d{1,2}[-/.]\d{1,2}(?:[T ]\d{2}:\d{2}(?::\d{2})?(?:Z|[+\-]\d{2}:?\d{2})?)?\b|\b\d{1,2}:\d{2}(?::\d{2})?\b""",
            """\b[A-Za-z_][A-Za-z0-9_]*(?:_[A-Za-z0-9_]+)+\b""",
            """(?<![A-Za-z0-9_])[A-Za-z][A-Za-z0-9_]*(?:\.[A-Za-z0-9_]+)*(?:-[A-Za-z0-9]+(?:\.[A-Za-z0-9]+)*)+(?![A-Za-z0-9_])""",
            """\b[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]+)+\b""",
            """\bv\d+\.\d+(?:\.\d+)*(?:-[A-Za-z0-9.\-]+)?\b|\b\d+\.\d+\.\d+(?:-[A-Za-z0-9.\-]+)?\b""",
            """(?<![A-Za-z0-9_])[A-Za-z]+\d+[A-Za-z0-9]*(?![A-Za-z0-9_])""",
            """(?<![A-Za-z0-9_])(?:[¥￥$€£]\s?|[~≈±]|[+\-](?=\d))?(?:\d{1,3}(?:,\d{3})+|\d+)(?:\.\d+)?(?:[-–—~～]\d+(?:\.\d+)?)?\+?(?:[%‰℃°]|(?:\s?(?:(?i:KiB|MiB|GiB|TiB|KB|MB|GB|TB|PB|Kbps|Mbps|Gbps|bps|KHz|MHz|GHz|Hz|ms|μs|us|ns|fps|px|dp|sp|pt|USD|CNY|RMB|HKD|JPY|EUR|GBP|mAh|Wh|kW|MW|km|cm|mm|kg|mg|ml)))(?![A-Za-z0-9])|[A-Za-z][A-Za-z0-9]*|倍)?(?:/(?:年|月|周|日|天|小时|小時|时|時|分|秒|次|人|台|个|個|GB|TB|MB|s|h|d|mo|yr|req|tokens?|M|K))?""",
            """\b[a-z]+[A-Z][A-Za-z0-9]*\b"""
        ).joinToString("|")
    )

    private val CLAUSE_SPLIT_REGEX = Regex("""[^，。！？；、,.!?;:\n]+[，。！？；、,.!?;:]?""")

    private const val DENSE_TEXT_THRESHOLD_CHARS = 5_000

    // Linguistic sets for O(N) CJK fragment coalescing (Simplified + Traditional Chinese).
    private val BOUND_PREFIXES = setOf(
        "单", "單", "双", "雙", "多", "全", "总", "總", "整", "每", "各", "本", "该", "該",
        "超", "微", "纯", "純", "零", "非", "无", "無", "反", "跨", "亚", "亞", "准", "準",
        "伪", "偽", "泛", "子", "副", "主", "冷", "热", "熱", "硬", "软", "軟", "新", "旧", "舊", "原", "现", "現"
    )
    private val RUN_START_PREFIXES = setOf(
        "年", "月", "周", "日", "美", "中", "欧", "歐", "英", "港", "台", "韩", "韓"
    )
    private val TIGHT_CLITIC_SUFFIX = setOf(
        "了", "着", "著", "过", "過", "的", "地", "得", "们", "們", "吗", "嗎", "呢", "吧", "啊", "呀", "嘛", "呗"
    )
    private val NON_CLITIC_HOST_LEFT = setOf(
        "把", "被", "从", "從", "将", "將", "和", "与", "與", "及", "或", "但", "而", "且", "向", "对", "對", "于", "於", "以", "自"
    )
    private val VERB_COMPLEMENT_SUFFIX = setOf(
        "到", "完", "满", "滿", "掉", "住", "成"
    )
    private val LEFT_SPLIT_BOUNDARY = setOf(
        "把", "被", "让", "讓", "叫", "使", "令", "向", "朝", "往", "对", "對", "于", "於",
        "为", "為", "给", "給", "跟", "同", "和", "与", "與", "及", "或", "但", "而", "且",
        "因", "若", "如", "按", "据", "據", "经", "經", "由", "比", "从", "從", "自", "至",
        "以", "用", "靠", "凭", "憑", "拿", "替", "帮", "幫"
    )
    private val RIGHT_SPLIT_BOUNDARY = setOf(
        "后", "後", "前", "中", "内", "外", "里", "裡", "上", "下", "时", "時", "间", "間"
    )
    private val LEAD_ADVERB_FORWARD = setOf(
        "就", "才", "也", "都", "还", "還", "又", "再", "只", "仅", "僅", "更", "最", "很",
        "太", "挺", "不", "没", "沒", "未", "已", "正", "在", "被", "可", "能", "会", "會", "要"
    )
    private val TAIL_ATTACH_BACKWARD = setOf(
        "档", "檔", "版", "级", "級", "型", "端", "侧", "側", "数", "數", "量", "率", "值",
        "倍", "次", "个", "個", "项", "項", "条", "條", "家", "店", "员", "員", "者"
    )
    private val CJK_POST_NUMBER_MEASURE = setOf(
        "年", "月", "日", "天", "周", "点", "點", "元", "块", "塊", "万", "萬", "亿", "億",
        "倍", "次", "个", "個", "档", "檔", "级", "級", "款", "人", "台", "条", "條", "项", "項",
        "年期", "个月", "個月", "小时", "小時", "分钟", "分鐘"
    )
    private val FOUR_CHAR_LEAD_PEEL = setOf("仅", "僅", "只")

    private data class RawBlock(
        val text: String,
        val isCode: Boolean,
        val isHeading: Boolean
    )

    private data class ProseSpan(
        val text: String,
        val start: Int,
        val end: Int,
        val isPunctuation: Boolean,
        val isProtected: Boolean,
        val isQuantityLike: Boolean
    )

    private data class ScriptProfile(
        val isChineseLike: Boolean,
        val isJapaneseDominant: Boolean
    )

    fun build(plainText: String, markdownContent: String? = null): BigBangDocument {
        return buildInternal(plainText, markdownContent, wordSegmenter = null)
    }

    internal fun buildWithWordSegmenter(
        plainText: String,
        markdownContent: String? = null,
        wordSegmenter: (String, Locale) -> List<IntRange>
    ): BigBangDocument {
        return buildInternal(plainText, markdownContent, wordSegmenter = wordSegmenter)
    }

    private fun buildInternal(
        plainText: String,
        markdownContent: String? = null,
        wordSegmenter: ((String, Locale) -> List<IntRange>)?
    ): BigBangDocument {
        val rawBlocks = ArrayList<RawBlock>()
        val md = markdownContent?.trim().orEmpty()
        if (md.isNotEmpty()) {
            for (block in MarkdownParser.parse(md)) {
                when (block) {
                    is MarkdownBlock.Heading -> {
                        val clean = MarkdownPlainText.inline(block.text)
                        if (clean.isNotEmpty()) rawBlocks.add(RawBlock(clean, isCode = false, isHeading = true))
                    }
                    is MarkdownBlock.CodeBlock -> {
                        val trimmed = block.code.trim('\n', '\r')
                        if (trimmed.isNotEmpty()) rawBlocks.add(RawBlock(trimmed, isCode = true, isHeading = false))
                    }
                    is MarkdownBlock.BulletList -> {
                        block.items.forEachIndexed { idx, item ->
                            val level = block.indents.getOrElse(idx) { 0 }.coerceIn(0, 4)
                            val prefix = if (level > 0) "  ".repeat(level) else ""
                            val line = "$prefix• ${MarkdownPlainText.inline(item)}"
                            if (line.isNotBlank()) rawBlocks.add(RawBlock(line, isCode = false, isHeading = false))
                        }
                    }
                    is MarkdownBlock.OrderedList -> {
                        block.items.forEachIndexed { offset, item ->
                            val line = "${block.startIndex + offset}. ${MarkdownPlainText.inline(item)}"
                            if (line.isNotBlank()) rawBlocks.add(RawBlock(line, isCode = false, isHeading = false))
                        }
                    }
                    is MarkdownBlock.Paragraph -> {
                        val clean = MarkdownPlainText.inline(block.text)
                        if (clean.isNotEmpty()) rawBlocks.add(RawBlock(clean, isCode = false, isHeading = false))
                    }
                    is MarkdownBlock.Blockquote -> {
                        val clean = MarkdownPlainText.convert(block.content)
                        if (clean.isNotEmpty()) rawBlocks.add(RawBlock(clean, isCode = false, isHeading = false))
                    }
                    is MarkdownBlock.Details -> {
                        val inlineSummary = if (block.summary.isEmpty()) "" else MarkdownPlainText.inline(block.summary)
                        val title = inlineSummary.ifEmpty { "详情".loc }
                        val inner = MarkdownPlainText.convert(block.content)
                        val text = if (inner.isEmpty()) title else "$title\n$inner"
                        if (text.isNotEmpty()) rawBlocks.add(RawBlock(text, isCode = false, isHeading = false))
                    }
                    is MarkdownBlock.Alert -> {
                        val inner = MarkdownPlainText.convert(block.content)
                        val text = if (inner.isEmpty()) "[${block.type.title}]" else "[${block.type.title}]\n$inner"
                        rawBlocks.add(RawBlock(text, isCode = false, isHeading = false))
                    }
                    is MarkdownBlock.Table -> {
                        val lines = ArrayList<String>(block.rows.size + 1)
                        lines.add(block.headers.joinToString("  |  ") { MarkdownPlainText.inline(it) })
                        block.rows.forEach { row ->
                            lines.add(row.joinToString("  |  ") { MarkdownPlainText.inline(it) })
                        }
                        val text = lines.joinToString("\n")
                        if (text.isNotEmpty()) rawBlocks.add(RawBlock(text, isCode = true, isHeading = false))
                    }
                    is MarkdownBlock.MathBlock -> {
                        val clean = MathSymbolProcessor.cleanMathExpression(block.latex.replace("\\\\", "\n"))
                        if (clean.isNotEmpty()) rawBlocks.add(RawBlock(clean, isCode = true, isHeading = false))
                    }
                    is MarkdownBlock.Frontmatter -> {
                        val clean = block.rawContent.trim()
                        if (clean.isNotEmpty()) rawBlocks.add(RawBlock(clean, isCode = true, isHeading = false))
                    }
                    is MarkdownBlock.Carousel -> {
                        block.slides.forEach { slide ->
                            val clean = MarkdownPlainText.convert(slide.content)
                            if (clean.isNotEmpty()) rawBlocks.add(RawBlock(clean, isCode = false, isHeading = false))
                        }
                    }
                    is MarkdownBlock.Divider,
                    is MarkdownBlock.Image,
                    is MarkdownBlock.AgentEmbed,
                    is MarkdownBlock.PluginCard,
                    is MarkdownBlock.AutomationCard -> Unit
                }
            }
        }

        if (rawBlocks.isEmpty()) {
            val normalized = plainText.replace("\r\n", "\n").replace("\r", "\n").trim()
            for (para in normalized.split("\n\n")) {
                val t = para.trim('\n')
                if (t.isNotEmpty()) {
                    rawBlocks.add(RawBlock(t, isCode = false, isHeading = false))
                }
            }
        }

        val totalChars = rawBlocks.sumOf { it.text.length }
        val useClauseFallback = totalChars > DENSE_TEXT_THRESHOLD_CHARS

        val fullBuilder = StringBuilder(totalChars + rawBlocks.size * 2)
        val sections = ArrayList<BigBangSection>(rawBlocks.size)
        val allTokens = ArrayList<BigBangToken>()

        rawBlocks.forEachIndexed { secIdx, block ->
            if (secIdx > 0) {
                fullBuilder.append("\n\n")
            }
            val blockStart = fullBuilder.length
            fullBuilder.append(block.text)

            val sectionTokens = ArrayList<BigBangToken>()
            if (block.isCode) {
                var lineStart = 0
                val text = block.text
                while (lineStart < text.length) {
                    val nlIdx = text.indexOf('\n', lineStart)
                    val lineEnd = if (nlIdx == -1) text.length else nlIdx
                    val lineStr = text.substring(lineStart, lineEnd)
                    if (lineStr.isNotBlank()) {
                        val tok = BigBangToken(
                            globalIndex = allTokens.size,
                            sectionIndex = secIdx,
                            displayText = lineStr,
                            startOffset = blockStart + lineStart,
                            endOffset = blockStart + lineEnd,
                            isCodeLine = true,
                            isHeading = false,
                            isPunctuation = false
                        )
                        sectionTokens.add(tok)
                        allTokens.add(tok)
                    }
                    if (nlIdx == -1) break
                    lineStart = nlIdx + 1
                }
            } else {
                val spans = tokenizeProse(block.text, useClauseFallback, wordSegmenter)
                for (span in spans) {
                    val tok = BigBangToken(
                        globalIndex = allTokens.size,
                        sectionIndex = secIdx,
                        displayText = span.text,
                        startOffset = blockStart + span.start,
                        endOffset = blockStart + span.end,
                        isCodeLine = false,
                        isHeading = block.isHeading,
                        isPunctuation = span.isPunctuation
                    )
                    sectionTokens.add(tok)
                    allTokens.add(tok)
                }
            }

            if (sectionTokens.isNotEmpty()) {
                sections.add(
                    BigBangSection(
                        sectionIndex = secIdx,
                        isCodeBlock = block.isCode,
                        isHeading = block.isHeading,
                        tokens = sectionTokens
                    )
                )
            }
        }

        return BigBangDocument(
            fullText = fullBuilder.toString(),
            sections = sections,
            allTokens = allTokens
        )
    }

    private fun isCjkCodePoint(cp: Int): Boolean {
        return cp in 0x4E00..0x9FFF || cp in 0x3400..0x4DBF || cp in 0xF900..0xFAFF
    }

    private fun isPureCjk(text: String): Boolean {
        if (text.isEmpty()) return false
        var i = 0
        while (i < text.length) {
            val cp = text.codePointAt(i)
            if (!isCjkCodePoint(cp)) return false
            i += Character.charCount(cp)
        }
        return true
    }

    private fun isPunctuationOrSymbolCodePoint(cp: Int): Boolean {
        val type = Character.getType(cp)
        return type == Character.CONNECTOR_PUNCTUATION.toInt() ||
            type == Character.DASH_PUNCTUATION.toInt() ||
            type == Character.START_PUNCTUATION.toInt() ||
            type == Character.END_PUNCTUATION.toInt() ||
            type == Character.INITIAL_QUOTE_PUNCTUATION.toInt() ||
            type == Character.FINAL_QUOTE_PUNCTUATION.toInt() ||
            type == Character.OTHER_PUNCTUATION.toInt() ||
            type == Character.MATH_SYMBOL.toInt() ||
            type == Character.CURRENCY_SYMBOL.toInt() ||
            type == Character.OTHER_SYMBOL.toInt()
    }

    private fun isPunctuationOrSymbolOnly(text: String): Boolean {
        if (text.isEmpty()) return false
        var i = 0
        while (i < text.length) {
            val cp = text.codePointAt(i)
            if (!isPunctuationOrSymbolCodePoint(cp)) return false
            i += Character.charCount(cp)
        }
        return true
    }

    private fun isQuantityLike(text: String): Boolean {
        if (text.isEmpty()) return false
        val first = text[0]
        val startsQuantity = first.isDigit() || first in "¥￥\$€£~≈±+-"
        if (!startsQuantity) return false
        if ('/' in text || ':' in text || '%' in text || '‰' in text || '℃' in text || '°' in text) {
            return false
        }
        var dotCount = 0
        var dashCount = 0
        var hasDigit = false
        for (ch in text) {
            when {
                ch == '.' -> dotCount++
                ch == '-' -> dashCount++
                ch.isDigit() -> hasDigit = true
            }
        }
        return hasDigit && dotCount < 2 && dashCount < 2
    }

    private fun detectScript(text: String): ScriptProfile {
        var cjkCount = 0
        var kanaCount = 0
        var i = 0
        while (i < text.length) {
            val cp = text.codePointAt(i)
            if (isCjkCodePoint(cp)) {
                cjkCount++
            } else if (cp in 0x3040..0x30FF || cp in 0xFF66..0xFF9F) {
                kanaCount++
            }
            i += Character.charCount(cp)
        }
        val isJapanese = kanaCount >= 2 || (kanaCount > 0 && kanaCount * 4 >= cjkCount)
        return ScriptProfile(isChineseLike = cjkCount > 0 && !isJapanese, isJapaneseDominant = isJapanese)
    }

    private fun defaultWordRanges(text: String, locale: Locale): List<IntRange> {
        val breaker = BreakIterator.getWordInstance(locale)
        breaker.setText(text)
        val ranges = ArrayList<IntRange>()
        var start = breaker.first()
        var end = breaker.next()
        while (end != BreakIterator.DONE) {
            var s = start
            var e = end
            while (s < e && text[s].isWhitespace()) s++
            while (e > s && text[e - 1].isWhitespace()) e--
            if (e > s) {
                val word = text.substring(s, e)
                if (!isPunctuationOrSymbolOnly(word)) {
                    ranges.add(s until e)
                }
            }
            start = end
            end = breaker.next()
        }
        return ranges
    }

    private fun tokenizeProse(
        text: String,
        useClauseFallback: Boolean,
        wordSegmenter: ((String, Locale) -> List<IntRange>)?
    ): List<ProseSpan> {
        if (useClauseFallback) {
            val spans = ArrayList<ProseSpan>()
            for (m in CLAUSE_SPLIT_REGEX.findAll(text)) {
                val raw = m.value
                val trimmed = raw.trim()
                if (trimmed.isEmpty()) continue
                var lead = 0
                while (lead < raw.length && raw[lead].isWhitespace()) lead++
                var trail = raw.length
                while (trail > lead && raw[trail - 1].isWhitespace()) trail--
                spans.add(
                    ProseSpan(
                        text = trimmed,
                        start = m.range.first + lead,
                        end = m.range.first + trail,
                        isPunctuation = false,
                        isProtected = false,
                        isQuantityLike = false
                    )
                )
            }
            if (spans.isNotEmpty()) return spans
        }

        val script = detectScript(text)
        val fullLen = text.length

        // Stage 1: Protect structured technical & numeric atoms before natural-language splitting.
        val protectedRanges = ArrayList<IntRange>()
        for (m in ATOMIC_TECH_REGEX.findAll(text)) {
            val prev = protectedRanges.lastOrNull()
            if (prev != null && m.range.first <= prev.last) continue
            protectedRanges.add(m.range)
        }

        // Stage 2: Tokenize the ENTIRE paragraph once to preserve sentence context & dictionary lookup,
        // then overlay protected ranges by UTF-16 offset.
        val locale = when {
            script.isJapaneseDominant -> Locale.JAPANESE
            script.isChineseLike -> Locale.SIMPLIFIED_CHINESE
            else -> Locale.getDefault()
        }
        val naturalRanges = wordSegmenter?.invoke(text, locale) ?: defaultWordRanges(text, locale)

        val raw = ArrayList<ProseSpan>(naturalRanges.size + protectedRanges.size + 8)
        var cursor = 0
        var pIdx = 0
        var nIdx = 0

        fun emitInterstitialGap(start: Int, end: Int) {
            if (end <= start) return
            var offset = start
            while (offset < end) {
                val cp = text.codePointAt(offset)
                val charCount = Character.charCount(cp)
                if (!Character.isWhitespace(cp)) {
                    val s = text.substring(offset, offset + charCount)
                    raw.add(
                        ProseSpan(
                            text = s,
                            start = offset,
                            end = offset + charCount,
                            isPunctuation = isPunctuationOrSymbolOnly(s),
                            isProtected = false,
                            isQuantityLike = false
                        )
                    )
                }
                offset += charCount
            }
        }

        while (cursor < fullLen) {
            while (pIdx < protectedRanges.size && protectedRanges[pIdx].last + 1 <= cursor) pIdx++
            while (nIdx < naturalRanges.size && naturalRanges[nIdx].last + 1 <= cursor) nIdx++

            val nextP = if (pIdx < protectedRanges.size) protectedRanges[pIdx] else null
            val nextN = if (nIdx < naturalRanges.size) naturalRanges[nIdx] else null

            if (nextP != null && (nextN == null || nextP.first <= nextN.first)) {
                if (nextP.first > cursor) emitInterstitialGap(cursor, nextP.first)
                val endExclusive = nextP.last + 1
                val protText = text.substring(nextP.first, endExclusive)
                raw.add(
                    ProseSpan(
                        text = protText,
                        start = nextP.first,
                        end = endExclusive,
                        isPunctuation = false,
                        isProtected = true,
                        isQuantityLike = isQuantityLike(protText)
                    )
                )
                cursor = endExclusive
                pIdx++
            } else if (nextN != null) {
                val nEndExclusive = nextN.last + 1
                val clippedEnd = if (nextP != null && nextP.first < nEndExclusive) nextP.first else nEndExclusive
                if (nextN.first > cursor) emitInterstitialGap(cursor, nextN.first)
                val startLoc = maxOf(cursor, nextN.first)
                if (clippedEnd > startLoc) {
                    val word = text.substring(startLoc, clippedEnd)
                    if (word.isNotBlank()) {
                        raw.add(
                            ProseSpan(
                                text = word,
                                start = startLoc,
                                end = clippedEnd,
                                isPunctuation = isPunctuationOrSymbolOnly(word),
                                isProtected = false,
                                isQuantityLike = false
                            )
                        )
                    }
                    cursor = clippedEnd
                } else {
                    nIdx++
                }
            } else {
                emitInterstitialGap(cursor, fullLen)
                cursor = fullLen
            }
        }

        if (!script.isChineseLike) return raw

        // Stage 2.5: Attach a Chinese measure/tier word right after a numeric quantity
        // (e.g. "6 月", "10 年期", "1 TB 档", "3 个月").
        val afterNum = ArrayList<ProseSpan>(raw.size)
        var k = 0
        while (k < raw.size) {
            if (k + 1 < raw.size &&
                raw[k].isQuantityLike &&
                isPureCjk(raw[k + 1].text) &&
                raw[k + 1].text in CJK_POST_NUMBER_MEASURE
            ) {
                val gap = raw[k + 1].start - raw[k].end
                if (gap in 0..1) {
                    var endSpan = raw[k + 1]
                    var step = 2
                    if ((raw[k + 1].text == "个" || raw[k + 1].text == "個") &&
                        k + 2 < raw.size &&
                        raw[k + 1].end == raw[k + 2].start &&
                        (raw[k + 2].text == "月" || raw[k + 2].text == "小时" || raw[k + 2].text == "小時")
                    ) {
                        endSpan = raw[k + 2]
                        step = 3
                    }
                    afterNum.add(
                        ProseSpan(
                            text = text.substring(raw[k].start, endSpan.end),
                            start = raw[k].start,
                            end = endSpan.end,
                            isPunctuation = false,
                            isProtected = true,
                            isQuantityLike = true
                        )
                    )
                    k += step
                    continue
                }
            }
            afterNum.add(raw[k])
            k++
        }

        // Stage 3: O(N) CJK fragment coalescing on strictly contiguous pure-CJK runs.
        val result = ArrayList<ProseSpan>(afterNum.size)
        var i = 0
        while (i < afterNum.size) {
            if (!isPureCjk(afterNum[i].text) || afterNum[i].isPunctuation || afterNum[i].isProtected) {
                result.add(afterNum[i])
                i++
                continue
            }
            val precededByQuantity = i > 0 && afterNum[i - 1].isQuantityLike
            val run = ArrayList<ProseSpan>()
            run.add(afterNum[i])
            var j = i + 1
            while (j < afterNum.size &&
                isPureCjk(afterNum[j].text) &&
                !afterNum[j].isPunctuation &&
                !afterNum[j].isProtected &&
                run.last().end == afterNum[j].start
            ) {
                run.add(afterNum[j])
                j++
            }
            result.addAll(coalesceCjkRun(run, text, precededByQuantity))
            i = j
        }
        return result
    }

    private fun coalesceCjkRun(
        input: List<ProseSpan>,
        source: String,
        precededByQuantity: Boolean
    ): List<ProseSpan> {
        if (input.size < 2) return input

        fun merge(a: ProseSpan, b: ProseSpan): ProseSpan {
            return ProseSpan(
                text = source.substring(a.start, b.end),
                start = a.start,
                end = b.end,
                isPunctuation = false,
                isProtected = false,
                isQuantityLike = false
            )
        }

        var tokens = input

        // Pass 1: Resultative verb complements bind left (压+到 -> 压到, 开+满 -> 开满, 降+到 -> 降到, 排查+完 -> 排查完).
        run {
            val next = ArrayList<ProseSpan>(tokens.size)
            for (tok in tokens) {
                val last = next.lastOrNull()
                if (last != null && tok.text.length == 1 && tok.text in VERB_COMPLEMENT_SUFFIX) {
                    val canBind = (last.text.length == 1 && last.text !in LEFT_SPLIT_BOUNDARY) ||
                        (tok.text == "完" && last.text.length == 2)
                    if (canBind) {
                        next[next.lastIndex] = merge(last, tok)
                        continue
                    }
                }
                next.add(tok)
            }
            tokens = next
        }

        // Pass 2: Grammatical clitics bind left onto 1-2 char words (降到+了 -> 降到了, 跑+了 -> 跑了, 是+的 -> 是的).
        run {
            val next = ArrayList<ProseSpan>(tokens.size)
            for (tok in tokens) {
                val last = next.lastOrNull()
                if (last != null &&
                    tok.text.length == 1 &&
                    tok.text in TIGHT_CLITIC_SUFFIX &&
                    last.text.length <= 2 &&
                    !(last.text.length == 1 && last.text in NON_CLITIC_HOST_LEFT)
                ) {
                    next[next.lastIndex] = merge(last, tok)
                } else {
                    next.add(tok)
                }
            }
            tokens = next
        }

        // Pass 3: Bound prefixes attach right onto 2-char words (单+隧道 -> 单隧道, 月+流量 -> 月流量, 美+联储 -> 美联储).
        run {
            val next = ArrayList<ProseSpan>(tokens.size)
            var idx = 0
            while (idx < tokens.size) {
                if (idx + 1 < tokens.size &&
                    tokens[idx].text.length == 1 &&
                    tokens[idx + 1].text.length == 2 &&
                    (tokens[idx].text in BOUND_PREFIXES || (idx == 0 && !precededByQuantity && tokens[idx].text in RUN_START_PREFIXES))
                ) {
                    next.add(merge(tokens[idx], tokens[idx + 1]))
                    idx += 2
                } else {
                    next.add(tokens[idx])
                    idx++
                }
            }
            tokens = next
        }

        // Pass 4: Coalesce consecutive 1-char CJK tokens into natural 2-4 char chunks while respecting soft boundaries.
        run {
            val next = ArrayList<ProseSpan>(tokens.size)
            var idx = 0
            while (idx < tokens.size) {
                if (tokens[idx].text.length > 1) {
                    next.add(tokens[idx])
                    idx++
                    continue
                }
                var runEnd = idx
                while (runEnd < tokens.size && tokens[runEnd].text.length == 1) {
                    runEnd++
                }
                val runCount = runEnd - idx
                if (runCount == 1) {
                    next.add(tokens[idx])
                } else {
                    var start = idx
                    var end = runEnd
                    if (idx == 0 && end - start >= 3 && tokens[start].text in RIGHT_SPLIT_BOUNDARY) {
                        next.add(tokens[start])
                        start++
                    }
                    var trailingPeel: ProseSpan? = null
                    if (end - start >= 3) {
                        val tailText = tokens[end - 1].text
                        val canPeelTrailingAdverb = runEnd < tokens.size &&
                            tokens[runEnd].text.length <= 2 &&
                            tailText in LEAD_ADVERB_FORWARD
                        if (tailText in LEFT_SPLIT_BOUNDARY || canPeelTrailingAdverb) {
                            trailingPeel = tokens[end - 1]
                            end--
                        }
                    }
                    val rem = end - start
                    if (rem == 1) {
                        next.add(tokens[start])
                    } else if (rem <= 4) {
                        if (rem == 4 && (tokens[start].text in LEFT_SPLIT_BOUNDARY || tokens[start].text in FOUR_CHAR_LEAD_PEEL)) {
                            next.add(tokens[start])
                            var acc = tokens[start + 1]
                            for (t in (start + 2) until end) acc = merge(acc, tokens[t])
                            next.add(acc)
                        } else {
                            var acc = tokens[start]
                            for (t in (start + 1) until end) acc = merge(acc, tokens[t])
                            next.add(acc)
                        }
                    } else {
                        var t = start
                        while (t < end) {
                            val left = end - t
                            val take = if (left == 4) 2 else minOf(3, left)
                            var acc = tokens[t]
                            for (u in (t + 1) until (t + take)) acc = merge(acc, tokens[u])
                            next.add(acc)
                            t += take
                        }
                    }
                    if (trailingPeel != null) next.add(trailingPeel)
                }
                idx = runEnd
            }
            tokens = next
        }

        // Pass 5: Absorb remaining lone 1-char adverbs/suffixes into adjacent <=2-char words (就+跑了 -> 就跑了, 更+好的 -> 更好的).
        run {
            val next = ArrayList<ProseSpan>(tokens.size)
            var idx = 0
            while (idx < tokens.size) {
                val cur = tokens[idx]
                if (cur.text.length == 1) {
                    if (cur.text in LEAD_ADVERB_FORWARD && idx + 1 < tokens.size && tokens[idx + 1].text.length <= 2) {
                        next.add(merge(cur, tokens[idx + 1]))
                        idx += 2
                        continue
                    }
                    val last = next.lastOrNull()
                    if (cur.text in TAIL_ATTACH_BACKWARD && last != null && last.text.length <= 2) {
                        next[next.lastIndex] = merge(last, cur)
                        idx++
                        continue
                    }
                }
                next.add(cur)
                idx++
            }
            tokens = next
        }

        return tokens
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun BigBangTokenGrid(
    document: BigBangDocument,
    selectedRange: IntRange?,
    onSelectionChange: (IntRange?) -> Unit,
    bodyScale: Float,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val haptic = LocalHapticFeedback.current
    val density = LocalDensity.current
    val listState = rememberLazyListState()

    val latestSelectedRange by rememberUpdatedState(selectedRange)
    val latestOnSelectionChange by rememberUpdatedState(onSelectionChange)

    // Plain non-snapshot bounds cache so layout/scroll never triggers recompositions.
    val tokenBoundsInRoot = remember(document) { HashMap<Int, Rect>(128) }
    val containerBoundsRef = remember { arrayOf<Rect?>(null) }

    var isSweeping by remember { mutableStateOf(false) }
    val sweepAnchorRef = remember { IntArray(1) { -1 } }
    val lastSweepEndRef = remember { IntArray(1) { -1 } }
    val lastPointerRootRef = remember { arrayOf(Offset.Zero) }

    fun hitTokenAtRoot(rootPoint: Offset): Int? {
        // Exact hit first
        for ((idx, rect) in tokenBoundsInRoot) {
            if (rect.contains(rootPoint)) return idx
        }
        // Forgiving nearest-chip hit within ~22dp while sweeping across gaps
        val maxDistSq = with(density) { 26.dp.toPx().let { it * it } }
        var bestIdx: Int? = null
        var bestDistSq = Float.MAX_VALUE
        for ((idx, rect) in tokenBoundsInRoot) {
            val dx = when {
                rootPoint.x < rect.left -> rect.left - rootPoint.x
                rootPoint.x > rect.right -> rootPoint.x - rect.right
                else -> 0f
            }
            val dy = when {
                rootPoint.y < rect.top -> rect.top - rootPoint.y
                rootPoint.y > rect.bottom -> rootPoint.y - rect.bottom
                else -> 0f
            }
            val distSq = dx * dx + dy * dy
            if (distSq < bestDistSq && distSq <= maxDistSq) {
                bestDistSq = distSq
                bestIdx = idx
            }
        }
        return bestIdx
    }

    // Smooth vertical edge auto-scroll during press-and-sweep drag
    LaunchedEffect(isSweeping, document) {
        if (!isSweeping) return@LaunchedEffect
        val edgeZonePx = with(density) { 56.dp.toPx() }
        val maxSpeedPx = with(density) { 10.dp.toPx() }
        while (isSweeping) {
            val bounds = containerBoundsRef[0]
            val anchor = sweepAnchorRef[0]
            if (bounds != null && anchor >= 0) {
                val py = lastPointerRootRef[0].y
                val delta = when {
                    py < bounds.top + edgeZonePx -> {
                        val ratio = ((bounds.top + edgeZonePx - py) / edgeZonePx).coerceIn(0f, 1f)
                        -ratio * maxSpeedPx
                    }
                    py > bounds.bottom - edgeZonePx -> {
                        val ratio = ((py - (bounds.bottom - edgeZonePx)) / edgeZonePx).coerceIn(0f, 1f)
                        ratio * maxSpeedPx
                    }
                    else -> 0f
                }
                if (kotlin.math.abs(delta) > 0.5f) {
                    listState.scrollBy(delta)
                    val hit = hitTokenAtRoot(lastPointerRootRef[0])
                    if (hit != null && hit != lastSweepEndRef[0]) {
                        lastSweepEndRef[0] = hit
                        val range = minOf(anchor, hit)..maxOf(anchor, hit)
                        if (range != latestSelectedRange) {
                            haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                            latestOnSelectionChange(range)
                        }
                    }
                }
            }
            delay(16L)
        }
    }

    val proseFontSize = (15f * bodyScale).sp
    val headingFontSize = (16f * bodyScale).sp
    val codeFontSize = (13f * bodyScale).coerceAtLeast(12f).sp

    Box(
        modifier = modifier
            .fillMaxSize()
            .onGloballyPositioned { coords ->
                containerBoundsRef[0] = coords.boundsInRoot()
            }
            .pointerInput(document) {
                detectDragGesturesAfterLongPress(
                    onDragStart = { localOffset ->
                        val cBounds = containerBoundsRef[0] ?: return@detectDragGesturesAfterLongPress
                        val rootPt = Offset(cBounds.left + localOffset.x, cBounds.top + localOffset.y)
                        val hit = hitTokenAtRoot(rootPt) ?: return@detectDragGesturesAfterLongPress
                        sweepAnchorRef[0] = hit
                        lastSweepEndRef[0] = hit
                        lastPointerRootRef[0] = rootPt
                        isSweeping = true
                        haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                        latestOnSelectionChange(hit..hit)
                    },
                    onDrag = { change, _ ->
                        val anchor = sweepAnchorRef[0]
                        if (anchor < 0) return@detectDragGesturesAfterLongPress
                        change.consume()
                        val cBounds = containerBoundsRef[0] ?: return@detectDragGesturesAfterLongPress
                        val rootPt = Offset(cBounds.left + change.position.x, cBounds.top + change.position.y)
                        lastPointerRootRef[0] = rootPt
                        val hit = hitTokenAtRoot(rootPt)
                        if (hit != null && hit != lastSweepEndRef[0]) {
                            lastSweepEndRef[0] = hit
                            val nextRange = minOf(anchor, hit)..maxOf(anchor, hit)
                            if (nextRange != latestSelectedRange) {
                                haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                                latestOnSelectionChange(nextRange)
                            }
                        }
                    },
                    onDragEnd = {
                        isSweeping = false
                        sweepAnchorRef[0] = -1
                        lastSweepEndRef[0] = -1
                    },
                    onDragCancel = {
                        isSweeping = false
                        sweepAnchorRef[0] = -1
                        lastSweepEndRef[0] = -1
                    }
                )
            }
    ) {
        LazyColumn(
            state = listState,
            contentPadding = PaddingValues(horizontal = 16.dp, vertical = 14.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
            modifier = Modifier.fillMaxSize()
        ) {
            items(
                items = document.sections,
                key = { it.sectionIndex },
                contentType = { if (it.isCodeBlock) "code_section" else "prose_section" }
            ) { section ->
                if (section.isCodeBlock) {
                    Column(
                        modifier = Modifier.fillMaxWidth(),
                        verticalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        section.tokens.forEach { token ->
                            val isSelected = selectedRange != null && token.globalIndex in selectedRange
                            BigBangTokenChip(
                                token = token,
                                isSelected = isSelected,
                                isDark = colors.isDark,
                                fontSize = codeFontSize,
                                accentColor = colors.accentIndigo,
                                textPrimary = colors.textPrimary,
                                surfaceFill = colors.surfaceVariant,
                                borderColor = colors.border,
                                tokenBoundsInRoot = tokenBoundsInRoot,
                                onTap = {
                                    handleTokenTap(
                                        hitIndex = token.globalIndex,
                                        current = latestSelectedRange,
                                        onSelectionChange = latestOnSelectionChange,
                                        haptic = haptic
                                    )
                                },
                                modifier = Modifier.fillMaxWidth()
                            )
                        }
                    }
                } else {
                    FlowRow(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(5.dp),
                        verticalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        section.tokens.forEach { token ->
                            val isSelected = selectedRange != null && token.globalIndex in selectedRange
                            BigBangTokenChip(
                                token = token,
                                isSelected = isSelected,
                                isDark = colors.isDark,
                                fontSize = if (token.isHeading) headingFontSize else proseFontSize,
                                accentColor = colors.accentIndigo,
                                textPrimary = colors.textPrimary,
                                surfaceFill = colors.surfaceVariant,
                                borderColor = colors.border,
                                tokenBoundsInRoot = tokenBoundsInRoot,
                                onTap = {
                                    handleTokenTap(
                                        hitIndex = token.globalIndex,
                                        current = latestSelectedRange,
                                        onSelectionChange = latestOnSelectionChange,
                                        haptic = haptic
                                    )
                                }
                            )
                        }
                    }
                }
            }
        }
    }
}

private fun handleTokenTap(
    hitIndex: Int,
    current: IntRange?,
    onSelectionChange: (IntRange?) -> Unit,
    haptic: androidx.compose.ui.hapticfeedback.HapticFeedback
) {
    haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
    if (current == null) {
        onSelectionChange(hitIndex..hitIndex)
    } else if (current.first == hitIndex && current.last == hitIndex) {
        onSelectionChange(null)
    } else if (hitIndex in current) {
        onSelectionChange(hitIndex..hitIndex)
    } else {
        onSelectionChange(minOf(current.first, hitIndex)..maxOf(current.last, hitIndex))
    }
}

@Composable
private fun BigBangTokenChip(
    token: BigBangToken,
    isSelected: Boolean,
    isDark: Boolean,
    fontSize: androidx.compose.ui.unit.TextUnit,
    accentColor: Color,
    textPrimary: Color,
    surfaceFill: Color,
    borderColor: Color,
    tokenBoundsInRoot: MutableMap<Int, Rect>,
    onTap: () -> Unit,
    modifier: Modifier = Modifier
) {
    DisposableEffect(token.globalIndex) {
        onDispose { tokenBoundsInRoot.remove(token.globalIndex) }
    }

    val corner = if (token.isCodeLine) 6.dp else 7.dp
    val shape = RoundedCornerShape(corner)
    val bgColor: Color
    val textColor: Color
    val strokeModifier: Modifier
    val shadowModifier: Modifier

    if (isDark) {
        bgColor = when {
            isSelected -> accentColor.copy(alpha = 0.22f)
            token.isCodeLine -> surfaceFill.copy(alpha = 0.78f)
            token.isPunctuation -> surfaceFill.copy(alpha = 0.36f)
            else -> surfaceFill.copy(alpha = 0.62f)
        }
        textColor = textPrimary
        strokeModifier = when {
            isSelected -> Modifier.border(1.2.dp, accentColor.copy(alpha = 0.78f), shape)
            token.isCodeLine -> Modifier.border(0.5.dp, borderColor.copy(alpha = 0.4f), shape)
            else -> Modifier
        }
        shadowModifier = Modifier
    } else {
        // Light Mode: Tactile White Keycap (Scheme B, aligned 1:1 with iOS)
        when {
            isSelected -> {
                bgColor = BigBangPalette.LightAccent
                textColor = Color.White
                strokeModifier = Modifier.border(0.5.dp, BigBangPalette.LightAccent, shape)
                shadowModifier = Modifier.shadow(
                    elevation = 3.dp,
                    shape = shape,
                    ambientColor = BigBangPalette.LightAccent,
                    spotColor = BigBangPalette.LightAccent
                )
            }
            token.isCodeLine -> {
                bgColor = BigBangPalette.LightCodeBg
                textColor = BigBangPalette.LightCodeText
                strokeModifier = Modifier.border(0.7.dp, BigBangPalette.LightCodeBorder, shape)
                shadowModifier = Modifier.shadow(
                    elevation = 1.dp,
                    shape = shape,
                    ambientColor = Color(0x140F172A),
                    spotColor = Color(0x140F172A)
                )
            }
            token.isPunctuation -> {
                bgColor = BigBangPalette.LightPunctBg
                textColor = BigBangPalette.LightPunctText
                strokeModifier = Modifier.border(0.5.dp, BigBangPalette.LightPunctBorder, shape)
                shadowModifier = Modifier
            }
            else -> {
                bgColor = BigBangPalette.LightWordBg
                textColor = BigBangPalette.LightWordText
                strokeModifier = Modifier.border(0.6.dp, BigBangPalette.LightWordBorder, shape)
                shadowModifier = Modifier.shadow(
                    elevation = 1.5.dp,
                    shape = shape,
                    ambientColor = Color(0x1A0F172A),
                    spotColor = Color(0x1A0F172A)
                )
            }
        }
    }

    val padH = when {
        token.isCodeLine -> 10.dp
        token.isPunctuation -> 5.dp
        else -> 8.dp
    }
    val padV = if (token.isCodeLine) 6.dp else 5.dp

    Box(
        modifier = modifier
            .onGloballyPositioned { coords ->
                tokenBoundsInRoot[token.globalIndex] = coords.boundsInRoot()
            }
            .then(shadowModifier)
            .clip(shape)
            .background(bgColor)
            .then(strokeModifier)
            .clickable(onClick = onTap)
            .padding(horizontal = padH, vertical = padV)
    ) {
        Text(
            text = token.displayText,
            color = textColor,
            fontSize = fontSize,
            fontWeight = if (token.isHeading) FontWeight.SemiBold else FontWeight.Normal,
            fontFamily = if (token.isCodeLine) FontFamily.Monospace else FontFamily.Default,
            lineHeight = fontSize * 1.32f
        )
    }
}
