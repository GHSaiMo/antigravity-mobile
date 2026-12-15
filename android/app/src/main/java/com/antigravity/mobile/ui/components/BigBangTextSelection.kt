package com.antigravity.mobile.ui.components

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
     * Protects URLs, file paths (+line refs), CLI flags, semver tags, slash/@ mentions,
     * hex colors, and snake_case / camelCase / dot.member technical identifiers from shattering.
     */
    private val ATOMIC_TECH_REGEX = Regex(
        """https?://[^\s<>)\]"'”’]+|(?:[.~]?/[\w.\-/]+(?::\d+(?:-\d+)?)?|\b[\w\-]+(?:/[\w.\-]+)+(?::\d+)?)|--?[A-Za-z][A-Za-z0-9\-_]*(?:=[^\s,，。；;)]+)?|\bv?\d+\.\d+(?:\.\d+)*(?:-[A-Za-z0-9.\-]+)?\b|(?<!\w)[/@][A-Za-z0-9_\-.]+|#[0-9A-Fa-f]{3,8}\b|\b[A-Za-z_][A-Za-z0-9_]*(?:_[A-Za-z0-9_]+)+\b|\b[a-z]+[A-Z][A-Za-z0-9]*\b|\b[A-Za-z_]\w*(?:\.[A-Za-z_]\w+)+\b"""
    )

    private val CLAUSE_SPLIT_REGEX = Regex("""[^，。！？；、,.!?;:\n]+[，。！？；、,.!?;:]?""")

    private const val DENSE_TEXT_THRESHOLD_CHARS = 5_000

    private data class RawBlock(
        val text: String,
        val isCode: Boolean,
        val isHeading: Boolean
    )

    private data class ProseSpan(
        val text: String,
        val start: Int,
        val end: Int,
        val isPunctuation: Boolean
    )

    fun build(plainText: String, markdownContent: String? = null): BigBangDocument {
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
                    is MarkdownBlock.PluginCard -> Unit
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
                val spans = tokenizeProse(block.text, useClauseFallback)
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

    private fun tokenizeProse(text: String, useClauseFallback: Boolean): List<ProseSpan> {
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
                        isPunctuation = false
                    )
                )
            }
            if (spans.isNotEmpty()) return spans
        }

        val protectedRanges = ArrayList<IntRange>()
        for (m in ATOMIC_TECH_REGEX.findAll(text)) {
            val prev = protectedRanges.lastOrNull()
            if (prev != null && m.range.first <= prev.last) continue
            protectedRanges.add(m.range)
        }

        val result = ArrayList<ProseSpan>()
        val breaker = BreakIterator.getWordInstance(Locale.getDefault())

        fun emitNaturalSlice(sliceStart: Int, sliceEnd: Int) {
            if (sliceEnd <= sliceStart) return
            val slice = text.substring(sliceStart, sliceEnd)
            breaker.setText(slice)
            var start = breaker.first()
            var end = breaker.next()
            while (end != BreakIterator.DONE) {
                val raw = slice.substring(start, end)
                if (raw.isNotBlank()) {
                    var s = start
                    var e = end
                    while (s < e && slice[s].isWhitespace()) s++
                    while (e > s && slice[e - 1].isWhitespace()) e--
                    if (e > s) {
                        val word = slice.substring(s, e)
                        val isPunct = word.all { ch ->
                            val type = Character.getType(ch)
                            type == Character.CONNECTOR_PUNCTUATION.toInt() ||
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
                        if (isPunct && word.length > 1) {
                            // Split multi-punctuation runs (e.g. "），") into crisp individual tokens
                            for (offset in 0 until word.length) {
                                result.add(
                                    ProseSpan(
                                        text = word[offset].toString(),
                                        start = sliceStart + s + offset,
                                        end = sliceStart + s + offset + 1,
                                        isPunctuation = true
                                    )
                                )
                            }
                        } else {
                            result.add(
                                ProseSpan(
                                    text = word,
                                    start = sliceStart + s,
                                    end = sliceStart + e,
                                    isPunctuation = isPunct
                                )
                            )
                        }
                    }
                }
                start = end
                end = breaker.next()
            }
        }

        var cursor = 0
        for (prot in protectedRanges) {
            if (prot.first > cursor) {
                emitNaturalSlice(cursor, prot.first)
            }
            val protEndExclusive = prot.last + 1
            result.add(
                ProseSpan(
                    text = text.substring(prot.first, protEndExclusive),
                    start = prot.first,
                    end = protEndExclusive,
                    isPunctuation = false
                )
            )
            cursor = protEndExclusive
        }
        if (cursor < text.length) {
            emitNaturalSlice(cursor, text.length)
        }
        return result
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
