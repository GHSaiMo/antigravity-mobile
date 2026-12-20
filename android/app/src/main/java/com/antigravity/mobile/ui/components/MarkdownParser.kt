package com.antigravity.mobile.ui.components

import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.text.*

internal val ORDERED_LIST_REGEX = Regex("""^(\d{1,9})[.)]\s+(.*)$""")
internal val ALERT_REGEX = Regex("""^\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\](?:\s*(.*))?$""", RegexOption.IGNORE_CASE)

/**
 * 1:1 Markdown parser replicating iOS MarkdownContentView.swift AST generation.
 */
object MarkdownParser {
    private const val MAX_BLOCK_CACHE_CHARS = 600_000
    private const val MAX_PREFIX_CACHE_CHARS = 400_000
    private const val MAX_SINGLE_CACHED_CHARS = 180_000

    private val blockCache = object : android.util.LruCache<String, List<MarkdownBlock>>(MAX_BLOCK_CACHE_CHARS) {
        override fun sizeOf(key: String, value: List<MarkdownBlock>): Int = key.length.coerceAtLeast(64)
    }
    private val prefixCache = object : android.util.LruCache<String, List<MarkdownBlock>>(MAX_PREFIX_CACHE_CHARS) {
        override fun sizeOf(key: String, value: List<MarkdownBlock>): Int = key.length.coerceAtLeast(64)
    }

    fun cachedParse(rawText: String): List<MarkdownBlock>? {
        if (rawText.isEmpty()) return emptyList()
        val normalized = if (rawText.indexOf('\r') >= 0) {
            rawText.replace("\r\n", "\n").replace('\r', '\n')
        } else {
            rawText
        }
        return blockCache.get(normalized)
    }

    fun parse(rawText: String, cacheResult: Boolean = true, isStreaming: Boolean = false): List<MarkdownBlock> {
        if (rawText.isEmpty()) return emptyList()
        val normalized = if (rawText.indexOf('\r') >= 0) {
            rawText.replace("\r\n", "\n").replace('\r', '\n')
        } else {
            rawText
        }
        if (!isStreaming) {
            blockCache.get(normalized)?.let { return it }
        }

        if (normalized.length >= 400) {
            val splitOffset = findLastSafeBlankSplit(normalized)
            if (splitOffset in 1 until normalized.length) {
                val prefix = normalized.substring(0, splitOffset)
                val prefixBlocks = prefixCache.get(prefix) ?: parseNormalized(prefix, startBlockIdx = 0, isStreaming = false).also {
                    if (prefix.length <= MAX_SINGLE_CACHED_CHARS) {
                        prefixCache.put(prefix, it)
                    }
                }
                val rawTail = normalized.substring(splitOffset)
                val effectiveTail = if (isStreaming) stripTrailingIncompleteDetailsStub(rawTail) else rawTail
                val tailBlocks = parseNormalized(effectiveTail, startBlockIdx = prefixBlocks.size, isStreaming = isStreaming)
                val combined = ArrayList<MarkdownBlock>(prefixBlocks.size + tailBlocks.size).apply {
                    addAll(prefixBlocks)
                    addAll(tailBlocks)
                }
                if (cacheResult && !isStreaming && normalized.length <= MAX_SINGLE_CACHED_CHARS) {
                    blockCache.put(normalized, combined)
                }
                return combined
            }
        }

        val effectiveText = if (isStreaming) stripTrailingIncompleteDetailsStub(normalized) else normalized
        val parsed = parseNormalized(effectiveText, startBlockIdx = 0, isStreaming = isStreaming)
        if (cacheResult && !isStreaming && normalized.length <= MAX_SINGLE_CACHED_CHARS) {
            blockCache.put(normalized, parsed)
        }
        return parsed
    }

    fun trimMemory() {
        blockCache.evictAll()
        prefixCache.evictAll()
    }

    /**
     * Finds the character offset immediately after the last top-level blank line (`\n`)
     * that is NOT inside YAML frontmatter, an open code fence, an open display math block,
     * or an open HTML `<details>` block.
     */
    internal fun findLastSafeBlankSplit(normalized: String): Int {
        var lastSafeSplit = -1
        var openFence: String? = null
        var openMathClose: String? = null
        var openMathEnvName: String? = null
        var openMathEnvDepth = 0
        var detailsDepth = 0
        var detailsInOpenTag = false
        var detailsOpenTagQuote: Char? = null
        var inFrontmatter = false
        var seenFirstNonBlank = false

        // Pre-verify whether a leading `---` actually has a closing frontmatter delimiter;
        // if unclosed during streaming, fall back to full parse so semantics never diverge.
        var idx = 0
        val len = normalized.length
        while (idx < len) {
            val nl = normalized.indexOf('\n', idx)
            val lineEnd = if (nl == -1) len else nl
            val lineStr = normalized.substring(idx, lineEnd)
            val trimmed = lineStr.trim()
            val afterLine = if (nl == -1) len else nl + 1

            if (!seenFirstNonBlank) {
                if (trimmed.isEmpty()) {
                    idx = afterLine
                    continue
                }
                seenFirstNonBlank = true
                if (trimmed == "---") {
                    inFrontmatter = true
                    idx = afterLine
                    continue
                }
            }

            if (inFrontmatter) {
                if (trimmed == "---" || trimmed == "...") {
                    inFrontmatter = false
                }
                idx = afterLine
                continue
            }

            if (openFence != null) {
                if (trimmed.startsWith(openFence)) {
                    openFence = null
                }
                idx = afterLine
                continue
            }

            if (openMathClose != null) {
                openMathClose = updateOpenDisplayMathToken(lineStr, openMathClose)
                idx = afterLine
                continue
            }

            if (openMathEnvName != null) {
                openMathEnvDepth += com.antigravity.mobile.data.service.LaTeXDocumentConverter.countMathEnvDelta(trimmed, openMathEnvName)
                if (openMathEnvDepth <= 0) {
                    openMathEnvName = null
                    openMathEnvDepth = 0
                }
                idx = afterLine
                continue
            }

            if (trimmed.isEmpty()) {
                if (detailsDepth == 0 && !detailsInOpenTag && afterLine < len) {
                    lastSafeSplit = afterLine
                }
                idx = afterLine
                continue
            }

            if (trimmed.startsWith("```") || trimmed.startsWith("~~~")) {
                val fc = trimmed[0]
                var count = 0
                while (count < trimmed.length && trimmed[count] == fc) count++
                if (count >= 3) {
                    openFence = fc.toString().repeat(count)
                    idx = afterLine
                    continue
                }
            }

            openMathClose = updateOpenDisplayMathToken(lineStr, null)
            if (openMathClose != null) {
                idx = afterLine
                continue
            }
            val openedEnv = com.antigravity.mobile.data.service.LaTeXDocumentConverter.matchTopLevelMathEnvOpen(trimmed)
            if (openedEnv != null) {
                val delta = com.antigravity.mobile.data.service.LaTeXDocumentConverter.countMathEnvDelta(trimmed, openedEnv)
                if (delta > 0) {
                    openMathEnvName = openedEnv
                    openMathEnvDepth = delta
                }
                idx = afterLine
                continue
            }

            if (detailsInOpenTag || detailsDepth > 0 || isDetailsTagStart(trimmed)) {
                val scan = scanDetailsLineStateful(lineStr, 0, detailsInOpenTag, detailsOpenTagQuote)
                detailsInOpenTag = scan.inOpenTag
                detailsOpenTagQuote = scan.openTagQuote
                for (ev in scan.events) {
                    when (ev) {
                        is DetailsTagEvent.Open -> detailsDepth += 1
                        is DetailsTagEvent.Close -> detailsDepth = (detailsDepth - 1).coerceAtLeast(0)
                    }
                }
            }

            idx = afterLine
        }

        if (inFrontmatter) return -1
        return lastSafeSplit
    }

    private fun parseNormalized(normalized: String, startBlockIdx: Int, isStreaming: Boolean = false): List<MarkdownBlock> {
        val blocks = mutableListOf<MarkdownBlock>()
        val lines = normalized.lines().toMutableList()
        var i = 0
        var blockIdx = startBlockIdx

        while (i < lines.size) {
            val line = lines[i]
            val trimmed = line.trim()

            if (trimmed.isEmpty()) {
                i++
                continue
            }

            // 0. Frontmatter check at document start
            if (blockIdx == 0 && trimmed == "---") {
                var endIdx = i + 1
                var foundEnd = false
                while (endIdx < lines.size) {
                    val t = lines[endIdx].trim()
                    if (t == "---" || t == "...") {
                        foundEnd = true
                        break
                    }
                    endIdx++
                }
                if (foundEnd && endIdx > i + 1) {
                    val raw = lines.subList(i + 1, endIdx).joinToString("\n")
                    blocks.add(MarkdownBlock.Frontmatter("block-${blockIdx++}", raw, endIdx - i + 1))
                    i = endIdx + 1
                    continue
                }
            }

            // 1. Fenced Code Block or Carousel
            if (trimmed.startsWith("```") || trimmed.startsWith("~~~")) {
                val fenceChar = trimmed[0]
                var fenceCount = 0
                while (fenceCount < trimmed.length && trimmed[fenceCount] == fenceChar) {
                    fenceCount++
                }
                if (fenceCount >= 3) {
                    val fence = fenceChar.toString().repeat(fenceCount)
                    val info = trimmed.substring(fenceCount).trim()
                    val codeLines = mutableListOf<String>()
                    var closedFence = false
                    i++
                    while (i < lines.size) {
                        val curTrimmed = lines[i].trim()
                        if (curTrimmed.startsWith(fence)) {
                            closedFence = true
                            i++
                            break
                        }
                        codeLines.add(lines[i])
                        i++
                    }

                    if (info.equals("carousel", ignoreCase = true)) {
                        val slides = parseCarouselSlides(codeLines, blockIdx)
                        if (slides.isNotEmpty()) {
                            blocks.add(MarkdownBlock.Carousel("block-${blockIdx++}", slides))
                            continue
                        }
                    }

                    blocks.add(
                        MarkdownBlock.CodeBlock(
                            id = "block-${blockIdx++}",
                            lang = info,
                            code = codeLines.joinToString("\n"),
                            isClosed = closedFence
                        )
                    )
                    continue
                }
            }

            // 1a. Single-line display math block: $$ ... $$ or \[ ... \]
            if ((trimmed.startsWith("$$") && trimmed.endsWith("$$") && trimmed.length > 4 && !trimmed.substring(2, trimmed.length - 2).contains("$$")) ||
                (trimmed.startsWith("\\[") && trimmed.endsWith("\\]") && trimmed.length > 4 && !trimmed.substring(2, trimmed.length - 2).contains("\\]"))
            ) {
                val inner = trimmed.substring(2, trimmed.length - 2).trim()
                if (inner.isNotEmpty()) {
                    blocks.add(MarkdownBlock.MathBlock("block-${blockIdx++}", inner))
                    i++
                    continue
                }
            }

            // 1b. Multi-line display math block: $$ ... $$ or \[ ... \]
            if ((trimmed.startsWith("$$") && (trimmed == "$$" || !trimmed.drop(2).contains("$$"))) ||
                (trimmed.startsWith("\\[") && !trimmed.drop(2).contains("\\]"))
            ) {
                val openToken = if (trimmed.startsWith("$$")) "$$" else "\\["
                val closeToken = if (trimmed.startsWith("$$")) "$$" else "\\]"
                val mathLines = mutableListOf(line)
                var trailingAfterClose = ""
                i++
                while (i < lines.size) {
                    val curLine = lines[i]
                    i++
                    val closePos = findUnescapedTokenIndex(curLine, closeToken)
                    if (closePos >= 0) {
                        val beforeClose = curLine.substring(0, closePos)
                        trailingAfterClose = curLine.substring(closePos + closeToken.length).trim()
                        mathLines.add(beforeClose + closeToken)
                        break
                    }
                    mathLines.add(curLine)
                }
                var inner = mathLines.joinToString("\n").trim()
                if (inner.startsWith(openToken)) inner = inner.removePrefix(openToken)
                if (inner.endsWith(closeToken)) inner = inner.removeSuffix(closeToken)
                inner = inner.trim()
                if (inner.isNotEmpty()) {
                    blocks.add(MarkdownBlock.MathBlock("block-${blockIdx++}", inner))
                }
                if (trailingAfterClose.isNotEmpty()) {
                    blockIdx = appendParagraphOrInlineBlocks(trailingAfterClose, blocks, blockIdx)
                }
                continue
            }

            // 1c. Bare top-level LaTeX math environment (\begin{equation}, \begin{align}, etc.)
            val bareMathEnv = com.antigravity.mobile.data.service.LaTeXDocumentConverter.matchTopLevelMathEnvOpen(trimmed)
            if (bareMathEnv != null) {
                var depth = com.antigravity.mobile.data.service.LaTeXDocumentConverter.countMathEnvDelta(line, bareMathEnv)
                val envLines = mutableListOf(line)
                i++
                while (i < lines.size && depth > 0) {
                    val curLine = lines[i]
                    envLines.add(curLine)
                    depth += com.antigravity.mobile.data.service.LaTeXDocumentConverter.countMathEnvDelta(curLine, bareMathEnv)
                    i++
                }
                val rawEnv = envLines.joinToString("\n").trim()
                if (rawEnv.isNotEmpty()) {
                    blocks.add(MarkdownBlock.MathBlock("block-${blockIdx++}", rawEnv))
                }
                continue
            }

            // 2. Divider
            if (trimmed == "---" || trimmed == "***" || trimmed == "___") {
                blocks.add(MarkdownBlock.Divider("block-${blockIdx++}"))
                i++
                continue
            }

            // 3. Headings
            if (trimmed.startsWith("#")) {
                var level = 0
                while (level < trimmed.length && trimmed[level] == '#') {
                    level++
                }
                if (level in 1..6 && trimmed.length > level && trimmed[level] == ' ') {
                    val headingText = trimmed.substring(level + 1).trim()
                    blocks.add(MarkdownBlock.Heading("block-${blockIdx++}", level, headingText))
                    i++
                    continue
                }
            }

            // 3.5 HTML <details>...</details> Collapsible Block
            if (isDetailsTagStart(trimmed)) {
                val parsedDetails = parseDetailsBlock(lines, i, allowUnclosed = isStreaming)
                if (parsedDetails != null) {
                    blocks.add(
                        MarkdownBlock.Details(
                            id = "block-${blockIdx++}",
                            summary = parsedDetails.summary,
                            content = parsedDetails.content,
                            isOpen = parsedDetails.isOpen,
                            isClosed = parsedDetails.isClosed
                        )
                    )
                    if (parsedDetails.trailingTextAfterClose.isNotEmpty()) {
                        lines[parsedDetails.endLineIndex] = parsedDetails.trailingTextAfterClose
                        i = parsedDetails.endLineIndex
                    } else {
                        i = parsedDetails.endLineIndex + 1
                    }
                    continue
                }
            }

            // 4. Tables (with or without outer pipes when followed by separator row)
            val isOuterPipeTable = trimmed.startsWith("|") && trimmed.endsWith("|") && trimmed.contains("|")
            val isPipeLessTable = !isOuterPipeTable && trimmed.contains("|") && (i + 1 < lines.size) && isTableSeparatorLine(lines[i + 1])
            if (isOuterPipeTable || isPipeLessTable) {
                val startIndex = i
                val tableLines = mutableListOf<String>()
                while (i < lines.size) {
                    val tLine = lines[i].trim()
                    if ((tLine.startsWith("|") && tLine.endsWith("|")) || (isPipeLessTable && tLine.isNotEmpty() && tLine.contains("|"))) {
                        tableLines.add(tLine)
                        i++
                    } else {
                        break
                    }
                }

                if (tableLines.size >= 2) {
                    val parseRow: (String) -> List<String> = { rowStr ->
                        val placeholder = "\uE000"
                        var sanitized = rowStr.replace("\\|", placeholder).trim()
                        if (sanitized.startsWith("|")) sanitized = sanitized.removePrefix("|")
                        if (sanitized.endsWith("|")) sanitized = sanitized.removeSuffix("|")
                        sanitized.split("|").map {
                            it.replace(placeholder, "|").trim()
                        }
                    }

                    val isSeparatorRow: (List<String>) -> Boolean = { cells ->
                        cells.isNotEmpty() && cells.all { cell ->
                            val t = cell.trim()
                            t.isNotEmpty() && t.all { it == '-' || it == ':' }
                        }
                    }

                    val parseAlignments: (List<String>) -> List<TableColumnAlignment> = { cells ->
                        cells.map { cell ->
                            val t = cell.trim()
                            val left = t.startsWith(":")
                            val right = t.endsWith(":")
                            when {
                                left && right -> TableColumnAlignment.CENTER
                                right -> TableColumnAlignment.TRAILING
                                else -> TableColumnAlignment.LEADING
                            }
                        }
                    }

                    val headers = parseRow(tableLines[0])
                    var alignments = emptyList<TableColumnAlignment>()
                    val rows = mutableListOf<List<String>>()

                    for (rowIdx in 1 until tableLines.size) {
                        val r = parseRow(tableLines[rowIdx])
                        if (isSeparatorRow(r)) {
                            if (alignments.isEmpty()) {
                                alignments = parseAlignments(r)
                            }
                        } else {
                            rows.add(r)
                        }
                    }

                    blocks.add(MarkdownBlock.Table("block-${blockIdx++}", headers, rows, alignments))
                    continue
                }
                i = startIndex
            }

            // 5. Bullet List (- , * , + , • )
            if (isBulletListItem(trimmed)) {
                val items = mutableListOf<String>()
                val indents = mutableListOf<Int>()
                while (i < lines.size) {
                    val rawLine = lines[i]
                    val lLine = rawLine.trim()
                    if (isBulletListItem(lLine)) {
                        items.add(lLine.drop(2).trim())
                        indents.add(bulletIndentLevel(rawLine))
                        i++
                    } else {
                        break
                    }
                }
                blocks.add(MarkdownBlock.BulletList("block-${blockIdx++}", items, indents))
                continue
            }

            // 5b. Ordered List
            val orderedMatch = ORDERED_LIST_REGEX.find(trimmed)
            if (orderedMatch != null) {
                val startNum = orderedMatch.groups[1]?.value?.toIntOrNull() ?: 1
                val items = mutableListOf<String>()
                while (i < lines.size) {
                    val lLine = lines[i].trim()
                    val m = ORDERED_LIST_REGEX.find(lLine)
                    if (m != null) {
                        items.add(m.groups[2]?.value?.trim() ?: "")
                        i++
                    } else {
                        break
                    }
                }
                blocks.add(MarkdownBlock.OrderedList("block-${blockIdx++}", startNum, items))
                continue
            }

            // 6. Standalone image line: ![alt](url), [![alt](thumb)](url), MEDIA:url
            val standaloneImg = parseStandaloneImage(trimmed)
            if (standaloneImg != null) {
                blocks.add(MarkdownBlock.Image("block-${blockIdx++}", standaloneImg.first, standaloneImg.second))
                i++
                continue
            }

            // 6b. Standalone agent embed line: <agent-embed src="..."></agent-embed>
            val standaloneEmbed = parseStandaloneAgentEmbed(trimmed)
            if (standaloneEmbed != null) {
                blocks.add(MarkdownBlock.AgentEmbed("block-${blockIdx++}", standaloneEmbed))
                i++
                continue
            }

            // 6b2. Standalone plugin card: <plugin-card catalog-id="..."></plugin-card>
            val standalonePlugin = parseStandalonePluginCard(trimmed)
            if (standalonePlugin != null) {
                blocks.add(MarkdownBlock.PluginCard("block-${blockIdx++}", standalonePlugin))
                i++
                continue
            }

            // 6b3. Standalone automation card: <automation-card sidecar-id="..."></automation-card>
            val standaloneAutomation = parseStandaloneAutomationCard(trimmed)
            if (standaloneAutomation != null) {
                blocks.add(MarkdownBlock.AutomationCard("block-${blockIdx++}", standaloneAutomation))
                i++
                continue
            }

            // 6c. Blockquote & GitHub Alerts (> [!NOTE], > [!TIP], > ...)
            if (trimmed.startsWith(">")) {
                val quoteLines = mutableListOf<String>()
                while (i < lines.size) {
                    val curTrimmed = lines[i].trim()
                    if (curTrimmed.startsWith(">")) {
                        var lineWithoutQuote = curTrimmed.removePrefix(">")
                        if (lineWithoutQuote.startsWith(" ")) {
                            lineWithoutQuote = lineWithoutQuote.removePrefix(" ")
                        }
                        quoteLines.add(lineWithoutQuote)
                        i++
                    } else {
                        break
                    }
                }

                if (quoteLines.isNotEmpty()) {
                    val firstLine = quoteLines[0].trim()
                    val match = ALERT_REGEX.find(firstLine)
                    if (match != null) {
                        val tag = match.groups[1]?.value ?: "NOTE"
                        val alertType = MarkdownAlertType.fromTag(tag) ?: MarkdownAlertType.NOTE
                        val remainder = match.groups[2]?.value?.trim() ?: ""
                        val contentLines = mutableListOf<String>()
                        if (remainder.isNotEmpty()) {
                            contentLines.add(remainder)
                        }
                        if (quoteLines.size > 1) {
                            contentLines.addAll(quoteLines.subList(1, quoteLines.size))
                        }
                        val innerContent = contentLines.joinToString("\n").trim('\n')
                        blocks.add(MarkdownBlock.Alert("block-${blockIdx++}", alertType, innerContent))
                        continue
                    } else {
                        val innerContent = quoteLines.joinToString("\n").trim('\n')
                        blocks.add(MarkdownBlock.Blockquote("block-${blockIdx++}", innerContent))
                        continue
                    }
                }
            }

            // 7. Paragraph
            val paraLines = mutableListOf<String>()
            paraLines.add(line)
            var openMathClose = updateOpenDisplayMathToken(line, null)
            if (openMathClose != null && !hasClosingMathTokenAhead(lines, i + 1, openMathClose)) {
                openMathClose = null
            }
            i++
            while (i < lines.size) {
                val nextLine = lines[i]
                val nTrimmed = nextLine.trim()
                if (openMathClose != null) {
                    if (nTrimmed.startsWith("```") || nTrimmed.startsWith("~~~")) {
                        break
                    }
                    paraLines.add(nextLine)
                    openMathClose = updateOpenDisplayMathToken(nextLine, openMathClose)
                    if (openMathClose != null && !hasClosingMathTokenAhead(lines, i + 1, openMathClose)) {
                        openMathClose = null
                    }
                    i++
                    continue
                }
                if (nTrimmed.isEmpty() ||
                    nTrimmed.startsWith(">") ||
                    nTrimmed.startsWith("```") ||
                    nTrimmed.startsWith("~~~") ||
                    nTrimmed.startsWith("$$") ||
                    nTrimmed.startsWith("\\[") ||
                    com.antigravity.mobile.data.service.LaTeXDocumentConverter.matchTopLevelMathEnvOpen(nTrimmed) != null ||
                    nTrimmed.startsWith("#") ||
                    nTrimmed == "---" || nTrimmed == "***" || nTrimmed == "___" ||
                    isDetailsTagStart(nTrimmed) ||
                    (nTrimmed.startsWith("|") && nTrimmed.endsWith("|")) ||
                    (nTrimmed.contains("|") && (i + 1 < lines.size) && isTableSeparatorLine(lines[i + 1])) ||
                    isBulletListItem(nTrimmed) ||
                    ORDERED_LIST_REGEX.containsMatchIn(nTrimmed) ||
                    parseStandaloneImage(nTrimmed) != null ||
                    parseStandaloneAgentEmbed(nTrimmed) != null ||
                    parseStandalonePluginCard(nTrimmed) != null ||
                    parseStandaloneAutomationCard(nTrimmed) != null
                ) {
                    break
                }
                paraLines.add(nextLine)
                openMathClose = updateOpenDisplayMathToken(nextLine, null)
                if (openMathClose != null && !hasClosingMathTokenAhead(lines, i + 1, openMathClose)) {
                    openMathClose = null
                }
                i++
            }
            val paraText = paraLines.joinToString("\n")
            blockIdx = appendParagraphOrInlineBlocks(paraText, blocks, blockIdx)
        }

        return blocks
    }

    private fun appendParagraphOrInlineBlocks(
        paraText: String,
        blocks: MutableList<MarkdownBlock>,
        startBlockIdx: Int
    ): Int {
        var blockIdx = startBlockIdx
        val imagesInPara = findImages(paraText)
        val embedsInPara = findAgentEmbeds(paraText)
        val pluginsInPara = findPluginCards(paraText)
        val automationsInPara = findAutomationCards(paraText)
        val multilineMathInPara = findMultilineDisplayMath(paraText)

        if (imagesInPara.isEmpty() && embedsInPara.isEmpty() && pluginsInPara.isEmpty() && automationsInPara.isEmpty() && multilineMathInPara.isEmpty()) {
            val trimmed = paraText.trim()
            if (trimmed.isNotEmpty()) {
                blocks.add(MarkdownBlock.Paragraph("block-${blockIdx++}", paraText))
            }
            return blockIdx
        }

        val allItems = mutableListOf<ParagraphInlineItem>()
        imagesInPara.forEach { allItems.add(ParagraphInlineItem.Img(it.alt, it.url, it.range)) }
        embedsInPara.forEach { allItems.add(ParagraphInlineItem.Embed(it.src, it.range)) }
        pluginsInPara.forEach { allItems.add(ParagraphInlineItem.PluginCardItem(it.pluginId, it.range)) }
        automationsInPara.forEach { allItems.add(ParagraphInlineItem.AutomationCardItem(it.sidecarId, it.range)) }
        multilineMathInPara.forEach { allItems.add(ParagraphInlineItem.MathBlockItem(it.latex, it.range)) }
        allItems.sortBy { it.range.first }

        // Exclude overlapping ranges
        val nonOverlapping = mutableListOf<ParagraphInlineItem>()
        val occupied = mutableListOf<IntRange>()
        for (item in allItems) {
            if (occupied.none { occ -> item.range.first <= occ.last && item.range.last >= occ.first }) {
                occupied.add(item.range)
                nonOverlapping.add(item)
            }
        }

        var curIdx = 0
        for (item in nonOverlapping) {
            if (item.range.first > curIdx) {
                val textBefore = paraText.substring(curIdx, item.range.first).trim()
                if (textBefore.isNotEmpty()) {
                    blocks.add(MarkdownBlock.Paragraph("block-${blockIdx++}", textBefore))
                }
            }
            when (item) {
                is ParagraphInlineItem.Img -> blocks.add(MarkdownBlock.Image("block-${blockIdx++}", item.alt, item.url))
                is ParagraphInlineItem.Embed -> blocks.add(MarkdownBlock.AgentEmbed("block-${blockIdx++}", item.src))
                is ParagraphInlineItem.PluginCardItem -> blocks.add(MarkdownBlock.PluginCard("block-${blockIdx++}", item.pluginId))
                is ParagraphInlineItem.AutomationCardItem -> blocks.add(MarkdownBlock.AutomationCard("block-${blockIdx++}", item.sidecarId))
                is ParagraphInlineItem.MathBlockItem -> blocks.add(MarkdownBlock.MathBlock("block-${blockIdx++}", item.latex))
            }
            curIdx = item.range.last + 1
        }
        if (curIdx < paraText.length) {
            val textAfter = paraText.substring(curIdx).trim()
            if (textAfter.isNotEmpty()) {
                blocks.add(MarkdownBlock.Paragraph("block-${blockIdx++}", textAfter))
            }
        }
        return blockIdx
    }

    private fun isEscapedAt(text: String, idx: Int): Boolean {
        var count = 0
        var k = idx - 1
        while (k >= 0 && text[k] == '\\') {
            count++
            k--
        }
        return (count % 2) == 1
    }

    private fun findUnescapedTokenIndex(line: String, token: String, fromIndex: Int = 0): Int {
        var pos = line.indexOf(token, fromIndex)
        while (pos >= 0) {
            if (!isEscapedAt(line, pos)) return pos
            pos = line.indexOf(token, pos + token.length)
        }
        return -1
    }

    internal fun updateOpenDisplayMathToken(line: String, currentCloseToken: String?): String? {
        if (currentCloseToken == null && !line.contains("$$") && !line.contains("\\[")) {
            return null
        }
        val n = line.length
        var openClose = currentCloseToken
        var i = 0
        while (i < n) {
            if (openClose == null && line[i] == '`') {
                var ticks = 0
                while (i + ticks < n && line[i + ticks] == '`') ticks++
                var j = i + ticks
                var closeIdx = -1
                while (j < n) {
                    if (line[j] == '`') {
                        var run = 0
                        while (j + run < n && line[j + run] == '`') run++
                        if (run == ticks) {
                            closeIdx = j + run
                            break
                        }
                        j += run
                    } else {
                        j++
                    }
                }
                i = if (closeIdx != -1) closeIdx else i + ticks
                continue
            }

            if (openClose != null) {
                if (openClose == "$$" && i + 1 < n && line[i] == '$' && line[i + 1] == '$' && !isEscapedAt(line, i)) {
                    openClose = null
                    i += 2
                    continue
                }
                if (openClose == "\\]" && i + 1 < n && line[i] == '\\' && line[i + 1] == ']' && !isEscapedAt(line, i)) {
                    openClose = null
                    i += 2
                    continue
                }
            } else {
                if (i + 1 < n && line[i] == '$' && line[i + 1] == '$' && !isEscapedAt(line, i)) {
                    openClose = "$$"
                    i += 2
                    continue
                }
                if (i + 1 < n && line[i] == '\\' && line[i + 1] == '[' && !isEscapedAt(line, i)) {
                    openClose = "\\]"
                    i += 2
                    continue
                }
            }
            i++
        }
        return openClose
    }

    private fun hasClosingMathTokenAhead(lines: List<String>, fromIndex: Int, closeToken: String): Boolean {
        for (idx in fromIndex until lines.size) {
            val trimmed = lines[idx].trim()
            if (trimmed.startsWith("```") || trimmed.startsWith("~~~")) {
                return false
            }
            if (findUnescapedTokenIndex(lines[idx], closeToken) >= 0) {
                return true
            }
        }
        return false
    }

    private data class FoundDisplayMath(val latex: String, val range: IntRange)

    private fun findMultilineDisplayMath(text: String): List<FoundDisplayMath> {
        if (!text.contains('\n') || (!text.contains("$$") && !text.contains("\\["))) return emptyList()
        val codeSpans = inlineCodeSpanRanges(text)
        fun overlapsCode(start: Int, endInclusive: Int): Boolean =
            codeSpans.any { span -> start <= span.last && endInclusive >= span.first }

        val results = mutableListOf<FoundDisplayMath>()
        var i = 0
        val n = text.length
        while (i < n - 1) {
            val closeTok = when {
                text[i] == '$' && text[i + 1] == '$' && !isEscapedAt(text, i) -> "$$"
                text[i] == '\\' && text[i + 1] == '[' && !isEscapedAt(text, i) -> "\\]"
                else -> null
            }
            if (closeTok == null) {
                i++
                continue
            }
            if (overlapsCode(i, i + 1)) {
                i += 2
                continue
            }
            val closePos = findUnescapedTokenIndex(text, closeTok, i + 2)
            if (closePos < 0) {
                i += 2
                continue
            }
            val rawInner = text.substring(i + 2, closePos)
            val trimmedInner = rawInner.trim()
            val endInclusive = closePos + closeTok.length - 1
            if (rawInner.contains('\n') && trimmedInner.isNotEmpty() && !overlapsCode(i, endInclusive)) {
                results.add(FoundDisplayMath(trimmedInner, i..endInclusive))
            }
            i = endInclusive + 1
        }
        return results
    }

    private fun bulletIndentLevel(rawLine: String): Int {
        var spaces = 0
        for (ch in rawLine) {
            when (ch) {
                ' ' -> spaces++
                '\t' -> spaces += 2
                else -> break
            }
        }
        return (spaces / 2).coerceIn(0, 4)
    }

    private fun isBulletListItem(trimmed: String): Boolean {
        return trimmed.startsWith("- ") || trimmed.startsWith("* ") || trimmed.startsWith("+ ") || trimmed.startsWith("• ")
    }

    private fun isTableSeparatorLine(rawLine: String): Boolean {
        var t = rawLine.trim()
        if (!t.contains("|") || !t.contains("-")) return false
        if (t.startsWith("|")) t = t.removePrefix("|")
        if (t.endsWith("|")) t = t.removeSuffix("|")
        val parts = t.split("|")
        if (parts.size < 2) return false
        return parts.all { cell ->
            val c = cell.trim()
            c.isNotEmpty() && c.count { it == '-' } >= 2 && c.all { it == '-' || it == ':' }
        }
    }

    private val mediaExtensions = listOf(
        ".png", ".jpg", ".jpeg", ".webp", ".gif", ".svg", ".bmp", ".heic", ".heif", ".ico",
        ".mp4", ".mov", ".webm", ".m4v", ".avi", ".mkv"
    )

    private fun cleanImageURL(raw: String): String {
        return raw.trim().trim('`', '"', '\'', '(', ')', '[', ']', '<', '>')
    }

    private fun cleanMarkdownDestination(raw: String): String {
        var s = raw.trim()
        if (s.length >= 2 && s.startsWith('<') && s.endsWith('>')) {
            s = s.substring(1, s.length - 1).trim()
        }
        return s.trim('`', '"', '\'')
    }

    private fun hasMediaExtension(raw: String): Boolean {
        val base = raw.substringBefore('?').substringBefore('#').lowercase()
        return mediaExtensions.any { base.endsWith(it) }
    }

    private fun isHorizontalSpace(c: Char): Boolean = c == ' ' || c == '\t'
    private fun isNewline(c: Char): Boolean = c == '\n' || c == '\r'
    private fun isWhitespaceChar(c: Char): Boolean = c == ' ' || c == '\t' || c == '\n' || c == '\r'

    private fun scanBracketText(text: String, openIdx: Int): Pair<String, Int>? {
        val n = text.length
        if (openIdx >= n || text[openIdx] != '[') return null
        var depth = 1
        var j = openIdx + 1
        while (j < n) {
            val c = text[j]
            if (isNewline(c)) return null
            if (c == '\\' && j + 1 < n) {
                if (isNewline(text[j + 1])) return null
                j += 2
                continue
            }
            if (c == '[') {
                depth++
            } else if (c == ']') {
                depth--
                if (depth == 0) {
                    return Pair(text.substring(openIdx + 1, j), j)
                }
            }
            j++
        }
        return null
    }

    private fun tryScanQuotedTitleToCloseParen(text: String, quoteIdx: Int): Int? {
        val n = text.length
        if (quoteIdx >= n) return null
        val quote = text[quoteIdx]
        var k = quoteIdx + 1
        while (k < n) {
            val c = text[k]
            if (isNewline(c)) return null
            if (c == '\\' && k + 1 < n) {
                if (isNewline(text[k + 1])) return null
                k += 2
                continue
            }
            if (c == quote) {
                var after = k + 1
                while (after < n && isHorizontalSpace(text[after])) after++
                if (after < n && text[after] == ')') return after
                return null
            }
            k++
        }
        return null
    }

    private fun scanParenDestination(text: String, openIdx: Int): Pair<String, Int>? {
        val n = text.length
        if (openIdx >= n || text[openIdx] != '(') return null
        var j = openIdx + 1
        while (j < n && isHorizontalSpace(text[j])) j++
        if (j >= n || isNewline(text[j])) return null

        // CommonMark angle-bracketed destination: (<...>)
        if (text[j] == '<') {
            val urlStart = j + 1
            j++
            while (j < n) {
                val c = text[j]
                if (isNewline(c) || c == '<') return null
                if (c == '\\' && j + 1 < n) {
                    if (isNewline(text[j + 1])) return null
                    j += 2
                    continue
                }
                if (c == '>') {
                    val rawUrl = text.substring(urlStart, j).trim()
                    if (rawUrl.isEmpty()) return null
                    var after = j + 1
                    while (after < n && isHorizontalSpace(text[after])) after++
                    if (after >= n) return null
                    if (text[after] == ')') return Pair(rawUrl, after)
                    if (text[after] == '"' || text[after] == '\'') {
                        val closeParen = tryScanQuotedTitleToCloseParen(text, after)
                        if (closeParen != null) return Pair(rawUrl, closeParen)
                    }
                    return null
                }
                j++
            }
            return null
        }

        // Standard single-line destination with balanced parentheses and optional trailing quoted title.
        val rawStart = j
        var parenDepth = 1
        while (j < n) {
            val c = text[j]
            if (isNewline(c)) return null
            if (parenDepth == 1 &&
                (c == '"' || c == '\'') &&
                j > rawStart &&
                isHorizontalSpace(text[j - 1])
            ) {
                val closeParen = tryScanQuotedTitleToCloseParen(text, j)
                if (closeParen != null) {
                    val rawUrl = text.substring(rawStart, j).trim()
                    if (rawUrl.isEmpty()) return null
                    return Pair(rawUrl, closeParen)
                }
            }
            if (c == '(') {
                parenDepth++
            } else if (c == ')') {
                parenDepth--
                if (parenDepth == 0) {
                    val rawUrl = text.substring(rawStart, j).trim()
                    if (rawUrl.isEmpty()) return null
                    return Pair(rawUrl, j)
                }
            }
            j++
        }
        return null
    }

    private fun scanMarkdownImage(text: String, start: Int): Triple<String, String, Int>? {
        val n = text.length
        if (start + 1 >= n || text[start] != '!' || text[start + 1] != '[') return null
        val (alt, altClose) = scanBracketText(text, start + 1) ?: return null
        val openParen = altClose + 1
        if (openParen >= n || text[openParen] != '(') return null
        val (url, closeParen) = scanParenDestination(text, openParen) ?: return null
        return Triple(alt, url, closeParen + 1)
    }

    private fun scanLinkedImage(text: String, start: Int): Triple<String, String, Int>? {
        val n = text.length
        if (start + 2 >= n || text[start] != '[' || text[start + 1] != '!' || text[start + 2] != '[') return null
        val (alt, _, innerEnd) = scanMarkdownImage(text, start + 1) ?: return null
        if (innerEnd + 1 >= n || text[innerEnd] != ']' || text[innerEnd + 1] != '(') return null
        val (orig, origClose) = scanParenDestination(text, innerEnd + 1) ?: return null
        return Triple(alt, orig, origClose + 1)
    }

    private fun hasValidMediaBoundary(text: String, start: Int): Boolean {
        if (start == 0) return true
        val prev = text[start - 1]
        if (isWhitespaceChar(prev)) return true
        if (prev == '>') {
            var k = start - 2
            var steps = 0
            while (k >= 0 && steps < 8) {
                if (text[k] == '<') {
                    val tag = text.substring(k + 1, start - 1).replace(" ", "").replace("\t", "").replace("/", "")
                    return tag.equals("br", ignoreCase = true)
                }
                k--
                steps++
            }
        }
        return false
    }

    private fun isStartOfLine(text: String, start: Int): Boolean {
        var k = start - 1
        while (k >= 0) {
            val c = text[k]
            if (isNewline(c)) return true
            if (!isHorizontalSpace(c)) return false
            k--
        }
        return true
    }

    private fun scanMediaPrefix(text: String, start: Int): Pair<String, Int>? {
        val n = text.length
        if (start + 6 > n || !text.regionMatches(start, "MEDIA:", 0, 6, ignoreCase = true)) return null
        if (!hasValidMediaBoundary(text, start)) return null
        var pos = start + 6
        while (pos < n && isHorizontalSpace(text[pos])) pos++
        if (pos >= n || isNewline(text[pos])) return null

        // 1. Angle-bracketed MEDIA:<path with spaces>
        if (text[pos] == '<') {
            val urlStart = pos + 1
            var j = urlStart
            while (j < n) {
                val c = text[j]
                if (isNewline(c) || c == '<') return null
                if (c == '>') {
                    val raw = cleanMarkdownDestination(text.substring(urlStart, j))
                    if (raw.isEmpty()) return null
                    return Pair(raw, j + 1)
                }
                j++
            }
            return null
        }

        // 2. Standalone line MEDIA:/C:/Users/.../AGY Lab/demo.png ending in a media extension
        if (isStartOfLine(text, start)) {
            var lineEnd = pos
            while (lineEnd < n && !isNewline(text[lineEnd])) lineEnd++
            var trimmedEnd = lineEnd
            while (trimmedEnd > pos && isHorizontalSpace(text[trimmedEnd - 1])) trimmedEnd--
            if (trimmedEnd > pos) {
                var hasSpace = false
                var hasForbidden = false
                for (idx in pos until trimmedEnd) {
                    val ch = text[idx]
                    if (isHorizontalSpace(ch)) hasSpace = true
                    if (ch == '<' || ch == '>' || ch == '"' || ch == '\'' || ch == '`') {
                        hasForbidden = true
                        break
                    }
                }
                if (hasSpace && !hasForbidden) {
                    val candidate = text.substring(pos, trimmedEnd)
                    if (hasMediaExtension(candidate)) {
                        return Pair(candidate, trimmedEnd)
                    }
                }
            }
        }

        // 3. Inline token: stop at whitespace or delimiter
        var end = pos
        while (end < n) {
            val ch = text[end]
            if (isWhitespaceChar(ch) || ch == ')' || ch == '<' || ch == '>' || ch == '"' || ch == '\'' || ch == '`') {
                break
            }
            end++
        }
        if (end <= pos) return null
        val cleaned = cleanImageURL(text.substring(pos, end))
        if (cleaned.isEmpty()) return null
        return Pair(cleaned, end)
    }

    private data class FoundImage(val alt: String, val url: String, val range: IntRange)

    private fun findImages(text: String): List<FoundImage> {
        if (text.isEmpty()) return emptyList()
        if (!text.contains("![") && !text.contains("MEDIA:", ignoreCase = true)) return emptyList()

        val codeSpans = inlineCodeSpanRanges(text)
        fun overlapsCode(range: IntRange): Boolean =
            codeSpans.any { span -> range.first <= span.last && range.last >= span.first }

        val n = text.length
        val results = mutableListOf<FoundImage>()
        var i = 0
        while (i < n) {
            val c = text[i]

            // 1. Linked image: [![alt](thumb)](orig)
            if (c == '[' && i + 2 < n && text[i + 1] == '!' && text[i + 2] == '[' && !isEscapedAt(text, i)) {
                val linked = scanLinkedImage(text, i)
                if (linked != null) {
                    val (alt, orig, endExclusive) = linked
                    val range = i until endExclusive
                    if (!overlapsCode(range)) {
                        val cleaned = cleanMarkdownDestination(orig)
                        if (cleaned.isNotBlank()) {
                            results.add(FoundImage(alt.trim(), cleaned, range))
                            i = endExclusive
                            continue
                        }
                    }
                }
            }

            // 2. Standard image: ![alt](url)
            if (c == '!' && i + 1 < n && text[i + 1] == '[' && !isEscapedAt(text, i)) {
                val img = scanMarkdownImage(text, i)
                if (img != null) {
                    val (alt, url, endExclusive) = img
                    val range = i until endExclusive
                    if (!overlapsCode(range)) {
                        val cleaned = cleanMarkdownDestination(url)
                        if (cleaned.isNotBlank()) {
                            results.add(FoundImage(alt.trim(), cleaned, range))
                            i = endExclusive
                            continue
                        }
                    }
                }
            }

            // 3. MEDIA: prefix
            if (c == 'M' || c == 'm') {
                val media = scanMediaPrefix(text, i)
                if (media != null) {
                    val (url, endExclusive) = media
                    val range = i until endExclusive
                    if (!overlapsCode(range)) {
                        val fileName = url.substringAfterLast('/').substringAfterLast('\\')
                        results.add(FoundImage(fileName, url, range))
                        i = endExclusive
                        continue
                    }
                }
            }

            i++
        }

        return results
    }

    private fun parseStandaloneImage(trimmed: String): Pair<String, String>? {
        val images = findImages(trimmed)
        if (images.size != 1) return null
        val img = images[0]
        val before = trimmed.substring(0, img.range.first).trim()
        val after = trimmed.substring(img.range.last + 1).trim()
        if (before.isEmpty() && after.isEmpty()) {
            return Pair(img.alt, img.url)
        }
        return null
    }

    private val agentEmbedRegex = Regex("""<agent-embed\b[^>]*?\bsrc=["']([^"']+)["'][^>]*>(?:\s*<\/agent-embed>)?""", RegexOption.IGNORE_CASE)

    private data class FoundEmbed(val src: String, val range: IntRange)

    private fun inlineCodeSpanRanges(text: String): List<IntRange> {
        if (!text.contains('`')) return emptyList()
        val spans = mutableListOf<IntRange>()
        var i = 0
        val n = text.length
        while (i < n) {
            if (text[i] == '`') {
                val start = i
                var ticks = 0
                while (i < n && text[i] == '`') {
                    ticks++
                    i++
                }
                var j = i
                var foundEnd = -1
                while (j < n) {
                    if (text[j] == '`') {
                        val closeStart = j
                        var closeTicks = 0
                        while (j < n && text[j] == '`') {
                            closeTicks++
                            j++
                        }
                        if (closeTicks == ticks) {
                            foundEnd = j - 1
                            break
                        }
                    } else {
                        j++
                    }
                }
                if (foundEnd >= 0) {
                    spans.add(start..foundEnd)
                    i = foundEnd + 1
                }
            } else {
                i++
            }
        }
        return spans
    }

    private fun isInsideCodeSpan(index: Int, spans: List<IntRange>): Boolean {
        return spans.any { index in it }
    }

    private fun decodeHtmlAttributeEntities(raw: String): String {
        if (!raw.contains('&')) return raw
        return raw
            .replace("&quot;", "\"")
            .replace("&#039;", "'")
            .replace("&#39;", "'")
            .replace("&apos;", "'")
            .replace("&lt;", "<")
            .replace("&gt;", ">")
            .replace("&amp;", "&")
    }

    private fun findAgentEmbeds(text: String): List<FoundEmbed> {
        if (text.isEmpty() || !text.contains("agent-embed", ignoreCase = true)) return emptyList()
        val codeSpans = inlineCodeSpanRanges(text)
        val results = mutableListOf<FoundEmbed>()
        agentEmbedRegex.findAll(text).forEach { match ->
            if (isInsideCodeSpan(match.range.first, codeSpans)) return@forEach
            val rawSrc = decodeHtmlAttributeEntities(match.groups[1]?.value.orEmpty())
            val cleaned = cleanImageURL(rawSrc)
            if (cleaned.isNotBlank()) {
                results.add(FoundEmbed(cleaned, match.range))
            }
        }
        return results.sortedBy { it.range.first }
    }

    private fun parseStandaloneAgentEmbed(trimmed: String): String? {
        val embeds = findAgentEmbeds(trimmed)
        if (embeds.size != 1) return null
        val embed = embeds[0]
        val before = trimmed.substring(0, embed.range.first).trim()
        val after = trimmed.substring(embed.range.last + 1).trim()
        if (before.isEmpty() && after.isEmpty()) {
            return embed.src
        }
        return null
    }

    private val pluginCardRegex = Regex("""<plugin-card\b[^>]*?\bcatalog-id=["']([^"']+)["'][^>]*>(?:\s*<\/plugin-card>)?""", RegexOption.IGNORE_CASE)

    private data class FoundPluginCard(val pluginId: String, val range: IntRange)

    private fun findPluginCards(text: String): List<FoundPluginCard> {
        if (!text.contains("plugin-card", ignoreCase = true)) return emptyList()
        val codeSpans = inlineCodeSpanRanges(text)
        val results = mutableListOf<FoundPluginCard>()
        pluginCardRegex.findAll(text).forEach { match ->
            if (isInsideCodeSpan(match.range.first, codeSpans)) return@forEach
            val pid = match.groups[1]?.value?.trim().orEmpty()
            if (pid.isNotEmpty()) {
                results.add(FoundPluginCard(pid, match.range))
            }
        }
        return results.sortedBy { it.range.first }
    }

    private fun parseStandalonePluginCard(trimmed: String): String? {
        val found = findPluginCards(trimmed)
        if (found.size != 1) return null
        val item = found[0]
        val before = trimmed.substring(0, item.range.first).trim()
        val after = trimmed.substring(item.range.last + 1).trim()
        return if (before.isEmpty() && after.isEmpty()) item.pluginId else null
    }

    private val automationCardRegex = Regex("""<automation-card\b[^>]*?\bsidecar-id=["']([^"']+)["'][^>]*>(?:\s*<\/automation-card>)?""", RegexOption.IGNORE_CASE)

    private data class FoundAutomationCard(val sidecarId: String, val range: IntRange)

    private fun findAutomationCards(text: String): List<FoundAutomationCard> {
        if (!text.contains("automation-card", ignoreCase = true)) return emptyList()
        val codeSpans = inlineCodeSpanRanges(text)
        val results = mutableListOf<FoundAutomationCard>()
        automationCardRegex.findAll(text).forEach { match ->
            if (isInsideCodeSpan(match.range.first, codeSpans)) return@forEach
            val sid = match.groups[1]?.value?.trim().orEmpty()
            if (sid.isNotEmpty()) {
                results.add(FoundAutomationCard(sid, match.range))
            }
        }
        return results.sortedBy { it.range.first }
    }

    private fun parseStandaloneAutomationCard(trimmed: String): String? {
        val found = findAutomationCards(trimmed)
        if (found.size != 1) return null
        val item = found[0]
        val before = trimmed.substring(0, item.range.first).trim()
        val after = trimmed.substring(item.range.last + 1).trim()
        return if (before.isEmpty() && after.isEmpty()) item.sidecarId else null
    }

    private sealed class ParagraphInlineItem(val range: IntRange) {
        class Img(val alt: String, val url: String, range: IntRange) : ParagraphInlineItem(range)
        class Embed(val src: String, range: IntRange) : ParagraphInlineItem(range)
        class PluginCardItem(val pluginId: String, range: IntRange) : ParagraphInlineItem(range)
        class AutomationCardItem(val sidecarId: String, range: IntRange) : ParagraphInlineItem(range)
        class MathBlockItem(val latex: String, range: IntRange) : ParagraphInlineItem(range)
    }

    // MARK: - HTML <details>...</details> Block Scanner (1:1 mirror of iOS MarkdownDetailsScanner)

    internal data class ParsedDetailsBlock(
        val summary: String,
        val content: String,
        val isOpen: Boolean,
        val isClosed: Boolean,
        val endLineIndex: Int,
        val trailingTextAfterClose: String
    )

    private sealed class DetailsTagEvent {
        data class Open(val start: Int, val end: Int, val attributes: String) : DetailsTagEvent()
        data class Close(val start: Int, val end: Int) : DetailsTagEvent()
    }

    internal fun isDetailsTagStart(trimmed: String): Boolean {
        if (!trimmed.regionMatches(0, "<details", 0, 8, ignoreCase = true)) return false
        val afterName = 8
        if (afterName == trimmed.length) return true
        val next = trimmed[afterName]
        if (next != '>' && next != ' ' && next != '\t') return false
        val gtIdx = findDetailsClosingAngleBracket(trimmed, afterName)
        if (gtIdx >= 0) {
            return !isDetailsSelfClosingBefore(trimmed, gtIdx, afterName)
        }
        return true
    }

    internal fun detailsDepthDelta(line: String): Int {
        if (!line.contains('<') || !line.contains("details", ignoreCase = true)) return 0
        var delta = 0
        for (ev in scanDetailsTagEvents(line, 0)) {
            when (ev) {
                is DetailsTagEvent.Open -> delta++
                is DetailsTagEvent.Close -> delta--
            }
        }
        return delta
    }

    internal fun isIncompleteDetailsOrSummaryTagStub(trimmed: String): Boolean {
        if (!trimmed.startsWith('<') || trimmed.contains('>') || trimmed.length !in 3..48) return false
        val lower = trimmed.lowercase()
        val prefixes = listOf("<details", "</details", "<summary", "</summary")
        for (prefix in prefixes) {
            if (lower == prefix) return true
            if (lower.startsWith(prefix)) {
                val ch = lower[prefix.length]
                if (ch == ' ' || ch == '\t') return true
            }
            if (prefix.startsWith(lower) && lower.length >= 4) return true
        }
        return false
    }

    private fun stripTrailingIncompleteDetailsStub(text: String): String {
        val lastNl = text.lastIndexOf('\n')
        val lastLine = if (lastNl >= 0) text.substring(lastNl + 1) else text
        val trimmedLast = lastLine.trim()
        if (!isIncompleteDetailsOrSummaryTagStub(trimmedLast)) return text
        // Only strip when not inside an open fenced code block
        var openFence: String? = null
        val prefix = if (lastNl >= 0) text.substring(0, lastNl) else ""
        if (prefix.isNotEmpty()) {
            for (line in prefix.lines()) {
                val t = line.trim()
                if (openFence != null) {
                    if (t.startsWith(openFence)) openFence = null
                } else if (t.startsWith("```") || t.startsWith("~~~")) {
                    val fc = t[0]
                    var count = 0
                    while (count < t.length && t[count] == fc) count++
                    if (count >= 3) openFence = fc.toString().repeat(count)
                }
            }
        }
        if (openFence != null) return text
        return if (lastNl >= 0) prefix else ""
    }

    internal fun parseDetailsBlock(
        lines: List<String>,
        startIndex: Int,
        allowUnclosed: Boolean
    ): ParsedDetailsBlock? {
        if (startIndex < 0 || startIndex >= lines.size) return null
        val firstLine = lines[startIndex]
        val firstTrimmed = firstLine.trim()
        if (!isDetailsTagStart(firstTrimmed)) return null

        var openTagStartCol = 0
        while (openTagStartCol < firstLine.length && (firstLine[openTagStartCol] == ' ' || firstLine[openTagStartCol] == '\t')) {
            openTagStartCol++
        }
        if (!firstLine.regionMatches(openTagStartCol, "<details", 0, 8, ignoreCase = true)) return null

        var openEndLine = startIndex
        var openEndCol: Int
        val openAttrBuilder = StringBuilder()

        val sameLineGt = findDetailsClosingAngleBracket(firstLine, openTagStartCol + 8)
        if (sameLineGt >= 0) {
            if (isDetailsSelfClosingBefore(firstLine, sameLineGt, openTagStartCol + 8)) return null
            openAttrBuilder.append(firstLine, openTagStartCol + 8, sameLineGt)
            openEndCol = sameLineGt + 1
        } else {
            openAttrBuilder.append(firstLine, openTagStartCol + 8, firstLine.length)
            var scanLineIdx = startIndex + 1
            var quoteState = trailingUnclosedQuote(firstLine, openTagStartCol + 8)
            var foundGt = false
            openEndCol = -1
            while (scanLineIdx < lines.size) {
                val cur = lines[scanLineIdx]
                val (gt, nextQuote) = findDetailsClosingAngleBracketWithQuote(cur, 0, quoteState)
                quoteState = nextQuote
                if (gt >= 0) {
                    if (isDetailsSelfClosingBefore(cur, gt, 0)) return null
                    openAttrBuilder.append('\n').append(cur, 0, gt)
                    openEndLine = scanLineIdx
                    openEndCol = gt + 1
                    foundGt = true
                    break
                }
                openAttrBuilder.append('\n').append(cur)
                scanLineIdx++
            }
            if (!foundGt) return null
        }

        val isOpen = hasOpenAttribute(openAttrBuilder.toString())
        var depth = 1
        val innerSegments = mutableListOf<String>()
        var closeLineIdx: Int? = null
        var trailingAfterClose = ""

        val openLine = lines[openEndLine]
        var inNestedOpenTag = false
        var nestedOpenTagQuote: Char? = null
        if (openEndCol < openLine.length) {
            val tailScan = scanDetailsLineStateful(openLine, openEndCol, false, null)
            var matchedClose: Pair<Int, Int>? = null
            for (ev in tailScan.events) {
                when (ev) {
                    is DetailsTagEvent.Open -> depth++
                    is DetailsTagEvent.Close -> {
                        depth--
                        if (depth == 0) {
                            matchedClose = ev.start to ev.end
                            break
                        }
                    }
                }
            }
            if (matchedClose != null) {
                innerSegments.add(openLine.substring(openEndCol, matchedClose.first).trimEnd(' ', '\t'))
                if (matchedClose.second < openLine.length) {
                    trailingAfterClose = openLine.substring(matchedClose.second).trim()
                }
                closeLineIdx = openEndLine
            } else {
                inNestedOpenTag = tailScan.inOpenTag
                nestedOpenTagQuote = tailScan.openTagQuote
                innerSegments.add(openLine.substring(openEndCol))
            }
        }

        var curIdx = openEndLine + 1
        var openFence: String? = null
        while (closeLineIdx == null && curIdx < lines.size) {
            val curLine = lines[curIdx]
            val curTrimmed = curLine.trim()
            if (openFence != null) {
                innerSegments.add(curLine)
                if (curTrimmed.startsWith(openFence)) {
                    openFence = null
                }
                curIdx++
                continue
            }
            if (!inNestedOpenTag && (curTrimmed.startsWith("```") || curTrimmed.startsWith("~~~"))) {
                val fc = curTrimmed[0]
                var count = 0
                while (count < curTrimmed.length && curTrimmed[count] == fc) count++
                if (count >= 3) {
                    openFence = fc.toString().repeat(count)
                    innerSegments.add(curLine)
                    curIdx++
                    continue
                }
            }

            val lineScan = scanDetailsLineStateful(curLine, 0, inNestedOpenTag, nestedOpenTagQuote)
            var matchedClose: Pair<Int, Int>? = null
            for (ev in lineScan.events) {
                when (ev) {
                    is DetailsTagEvent.Open -> depth++
                    is DetailsTagEvent.Close -> {
                        depth--
                        if (depth == 0) {
                            matchedClose = ev.start to ev.end
                            break
                        }
                    }
                }
            }

            if (matchedClose != null) {
                if (matchedClose.first > 0) {
                    val beforeClose = curLine.substring(0, matchedClose.first).trimEnd(' ', '\t')
                    if (beforeClose.isNotEmpty()) {
                        innerSegments.add(beforeClose)
                    }
                }
                if (matchedClose.second < curLine.length) {
                    trailingAfterClose = curLine.substring(matchedClose.second).trim()
                }
                closeLineIdx = curIdx
                break
            } else {
                inNestedOpenTag = lineScan.inOpenTag
                nestedOpenTagQuote = lineScan.openTagQuote
                innerSegments.add(curLine)
            }
            curIdx++
        }

        val isClosed = closeLineIdx != null
        if (!isClosed && !allowUnclosed) return null

        val endLineIndex = closeLineIdx ?: (lines.size - 1)
        val innerRaw = innerSegments.joinToString("\n")
        val (summary, body) = extractDetailsSummaryAndBody(innerRaw)

        return ParsedDetailsBlock(
            summary = summary,
            content = body,
            isOpen = isOpen,
            isClosed = isClosed,
            endLineIndex = endLineIndex,
            trailingTextAfterClose = trailingAfterClose
        )
    }

    internal fun hasOpenAttribute(attributes: String): Boolean {
        val n = attributes.length
        var i = 0
        while (i < n) {
            while (i < n && attributes[i].isWhitespace()) i++
            if (i >= n) break
            val nameStart = i
            while (i < n && !attributes[i].isWhitespace() && attributes[i] != '=' && attributes[i] != '/') {
                i++
            }
            val attrName = attributes.substring(nameStart, i).lowercase()
            if (attrName.isEmpty()) {
                i++
                continue
            }
            while (i < n && attributes[i].isWhitespace()) i++
            var attrValue: String? = null
            if (i < n && attributes[i] == '=') {
                i++
                while (i < n && attributes[i].isWhitespace()) i++
                if (i < n && (attributes[i] == '"' || attributes[i] == '\'')) {
                    val quote = attributes[i]
                    i++
                    val valStart = i
                    while (i < n && attributes[i] != quote) i++
                    attrValue = attributes.substring(valStart, i)
                    if (i < n && attributes[i] == quote) i++
                } else {
                    val valStart = i
                    while (i < n && !attributes[i].isWhitespace()) i++
                    attrValue = attributes.substring(valStart, i)
                }
            }
            if (attrName == "open") {
                val rawVal = attrValue ?: return true
                val normalized = rawVal.trim().lowercase()
                return normalized != "false" && normalized != "0"
            }
        }
        return false
    }

    private fun extractDetailsSummaryAndBody(innerRaw: String): Pair<String, String> {
        val n = innerRaw.length
        var pos = 0
        while (pos < n && innerRaw[pos].isWhitespace()) pos++
        if (pos >= n) return "" to ""

        if (innerRaw.regionMatches(pos, "<summary", 0, 8, ignoreCase = true)) {
            val afterName = pos + 8
            val validBoundary = (afterName == n) || innerRaw[afterName] == '>' || innerRaw[afterName].isWhitespace()
            if (validBoundary) {
                val gtIdx = findDetailsClosingAngleBracket(innerRaw, afterName)
                if (gtIdx < 0) return "" to ""
                if (isDetailsSelfClosingBefore(innerRaw, gtIdx, afterName)) {
                    val rest = if (gtIdx + 1 < n) innerRaw.substring(gtIdx + 1) else ""
                    return "" to normalizeDetailsBody(rest)
                }
                val summaryStart = gtIdx + 1
                val closeRange = findSummaryCloseTag(innerRaw, summaryStart)
                if (closeRange != null) {
                    val cleanSummary = normalizeDetailsSummaryText(innerRaw.substring(summaryStart, closeRange.first))
                    val rest = if (closeRange.second < n) innerRaw.substring(closeRange.second) else ""
                    return cleanSummary to normalizeDetailsBody(rest)
                } else {
                    var contentStart = summaryStart
                    while (contentStart < n && innerRaw[contentStart].isWhitespace()) contentStart++
                    if (contentStart >= n) return "" to ""
                    var lineEnd = contentStart
                    while (lineEnd < n && innerRaw[lineEnd] != '\n' && innerRaw[lineEnd] != '\r') lineEnd++
                    val partialSummary = normalizeDetailsSummaryText(innerRaw.substring(contentStart, lineEnd))
                    val rest = if (lineEnd < n) innerRaw.substring(lineEnd) else ""
                    return partialSummary to normalizeDetailsBody(rest)
                }
            }
        }

        return "" to normalizeDetailsBody(innerRaw)
    }

    private fun findDetailsClosingAngleBracket(text: String, start: Int): Int {
        return findDetailsClosingAngleBracketWithQuote(text, start, null).first
    }

    private fun findDetailsClosingAngleBracketWithQuote(
        text: String,
        start: Int,
        initialQuote: Char?
    ): Pair<Int, Char?> {
        var quote = initialQuote
        var i = start
        val n = text.length
        while (i < n) {
            val ch = text[i]
            if (quote != null) {
                if (ch == quote) quote = null
            } else {
                if (ch == '"' || ch == '\'') {
                    quote = ch
                } else if (ch == '>') {
                    return i to null
                }
            }
            i++
        }
        return -1 to quote
    }

    private fun trailingUnclosedQuote(text: String, start: Int): Char? {
        var quote: Char? = null
        for (i in start until text.length) {
            val ch = text[i]
            if (quote != null) {
                if (ch == quote) quote = null
            } else if (ch == '"' || ch == '\'') {
                quote = ch
            }
        }
        return quote
    }

    private fun isDetailsSelfClosingBefore(text: String, gtIdx: Int, tagStart: Int): Boolean {
        var k = gtIdx - 1
        while (k >= tagStart && text[k].isWhitespace()) k--
        return k >= tagStart && text[k] == '/'
    }

    private data class DetailsLineScanResult(
        val events: List<DetailsTagEvent>,
        val inOpenTag: Boolean,
        val openTagQuote: Char?
    )

    private fun scanDetailsLineStateful(
        line: String,
        start: Int,
        initialInOpenTag: Boolean,
        initialOpenTagQuote: Char?
    ): DetailsLineScanResult {
        val events = mutableListOf<DetailsTagEvent>()
        val n = line.length
        var i = start

        if (initialInOpenTag) {
            val (gt, nextQuote) = findDetailsClosingAngleBracketWithQuote(line, i, initialOpenTagQuote)
            if (gt < 0) {
                return DetailsLineScanResult(events, inOpenTag = true, openTagQuote = nextQuote)
            }
            if (!isDetailsSelfClosingBefore(line, gt, i)) {
                events.add(DetailsTagEvent.Open(i, gt + 1, line.substring(i, gt)))
            }
            i = gt + 1
        }

        while (i < n) {
            val ch = line[i]
            if (ch == '`') {
                val tickStart = i
                while (i < n && line[i] == '`') i++
                val tickLen = i - tickStart
                var j = i
                var closedEnd = -1
                while (j < n) {
                    if (line[j] == '`') {
                        val cStart = j
                        while (j < n && line[j] == '`') j++
                        if (j - cStart == tickLen) {
                            closedEnd = j
                            break
                        }
                    } else {
                        j++
                    }
                }
                if (closedEnd >= 0) {
                    i = closedEnd
                }
                continue
            }

            if (ch == '<') {
                if (line.regionMatches(i, "</details", 0, 9, ignoreCase = true)) {
                    var k = i + 9
                    while (k < n && (line[k] == ' ' || line[k] == '\t')) k++
                    if (k < n && line[k] == '>') {
                        events.add(DetailsTagEvent.Close(i, k + 1))
                        i = k + 1
                        continue
                    }
                } else if (line.regionMatches(i, "<details", 0, 8, ignoreCase = true)) {
                    val afterName = i + 8
                    if (afterName == n || line[afterName] == '>' || line[afterName] == ' ' || line[afterName] == '\t') {
                        val (gt, nextQuote) = findDetailsClosingAngleBracketWithQuote(line, afterName, null)
                        if (gt >= 0) {
                            if (!isDetailsSelfClosingBefore(line, gt, afterName)) {
                                events.add(DetailsTagEvent.Open(i, gt + 1, line.substring(afterName, gt)))
                            }
                            i = gt + 1
                            continue
                        } else {
                            // Multi-line `<details` opening tag continues on subsequent line(s).
                            return DetailsLineScanResult(events, inOpenTag = true, openTagQuote = nextQuote)
                        }
                    }
                }
            }
            i++
        }
        return DetailsLineScanResult(events, inOpenTag = false, openTagQuote = null)
    }

    private fun scanDetailsTagEvents(line: String, start: Int): List<DetailsTagEvent> {
        return scanDetailsLineStateful(line, start, initialInOpenTag = false, initialOpenTagQuote = null).events
    }

    private fun findSummaryCloseTag(text: String, start: Int): Pair<Int, Int>? {
        val n = text.length
        var i = start
        while (i < n) {
            val ch = text[i]
            if (ch == '`') {
                val tickStart = i
                while (i < n && text[i] == '`') i++
                val tickLen = i - tickStart
                var j = i
                var closedEnd = -1
                while (j < n) {
                    if (text[j] == '`') {
                        val cStart = j
                        while (j < n && text[j] == '`') j++
                        if (j - cStart == tickLen) {
                            closedEnd = j
                            break
                        }
                    } else {
                        j++
                    }
                }
                if (closedEnd >= 0) {
                    i = closedEnd
                }
                continue
            }
            if (ch == '<' && text.regionMatches(i, "</summary", 0, 9, ignoreCase = true)) {
                var k = i + 9
                while (k < n && text[k].isWhitespace()) k++
                if (k < n && text[k] == '>') {
                    return i to (k + 1)
                }
            }
            i++
        }
        return null
    }

    private fun normalizeDetailsSummaryText(raw: String): String {
        val trimmed = raw.trim()
        if (trimmed.isEmpty()) return ""
        if (!trimmed.contains('\n') && !trimmed.contains('\r')) return trimmed
        return trimmed
            .replace("\r\n", "\n")
            .replace('\r', '\n')
            .split('\n')
            .map { it.trim() }
            .filter { it.isNotEmpty() }
            .joinToString(" ")
    }

    private fun normalizeDetailsBody(raw: String): String {
        if (raw.isEmpty()) return ""
        if (!raw.contains('\n') && !raw.contains('\r')) return raw.trim()
        val normalized = if (raw.indexOf('\r') >= 0) raw.replace("\r\n", "\n").replace('\r', '\n') else raw
        val lines = normalized.split('\n').toMutableList()
        val startsWithBlankFirstLine = lines.firstOrNull()?.isBlank() == true
        if (!startsWithBlankFirstLine && lines.isNotEmpty()) {
            lines[0] = lines[0].trim()
        }
        while (lines.isNotEmpty() && lines.first().isBlank()) lines.removeAt(0)
        while (lines.isNotEmpty() && lines.last().isBlank()) lines.removeAt(lines.lastIndex)
        if (lines.isEmpty()) return ""

        var minIndent = Int.MAX_VALUE
        for (line in lines) {
            if (line.isBlank()) continue
            var spaces = 0
            for (ch in line) {
                if (ch == ' ') spaces++ else break
            }
            if (spaces < minIndent) minIndent = spaces
            if (minIndent == 0) break
        }
        if (minIndent > 0 && minIndent != Int.MAX_VALUE) {
            for (idx in lines.indices) {
                val line = lines[idx]
                lines[idx] = if (line.isBlank()) "" else line.drop(minOf(minIndent, line.length))
            }
        }
        return lines.joinToString("\n")
    }

    private fun isSlideSeparatorLine(line: String): Pair<Boolean, String?> {
        val t = line.trim()
        if (!t.startsWith("<!--") || !t.endsWith("-->")) return Pair(false, null)
        val inner = t.removePrefix("<!--").removeSuffix("-->").trim()
        if (inner.startsWith("slide", ignoreCase = true)) {
            val remainder = inner.substring(5).trim()
            if (remainder.isEmpty()) {
                return Pair(true, null)
            }
            if (remainder.startsWith(":") || remainder.startsWith("-")) {
                val customTitle = remainder.substring(1).trim()
                return Pair(true, customTitle.ifEmpty { null })
            }
            return Pair(true, null)
        }
        return Pair(false, null)
    }

    fun parseCarouselSlides(lines: List<String>, blockIdx: Int): List<MarkdownCarouselSlide> {
        val rawSlides = mutableListOf<Pair<String?, List<String>>>()
        var curSlideLines = mutableListOf<String>()
        var curSlideTitle: String? = null

        for (line in lines) {
            val sep = isSlideSeparatorLine(line)
            if (sep.first) {
                val joined = curSlideLines.joinToString("\n").trim()
                if (joined.isNotEmpty()) {
                    rawSlides.add(Pair(curSlideTitle, curSlideLines.toList()))
                }
                curSlideLines = mutableListOf()
                curSlideTitle = sep.second
            } else {
                curSlideLines.add(line)
            }
        }

        val lastJoined = curSlideLines.joinToString("\n").trim()
        if (lastJoined.isNotEmpty()) {
            rawSlides.add(Pair(curSlideTitle, curSlideLines.toList()))
        }

        if (rawSlides.isEmpty()) return emptyList()

        return rawSlides.mapIndexed { slideIdx, raw ->
            var slideTitle = raw.first
            if (slideTitle.isNullOrEmpty()) {
                for (l in raw.second) {
                    val st = l.trim()
                    if (st.startsWith("#")) {
                        val stripped = st.dropWhile { it == '#' }.trim()
                        if (stripped.isNotEmpty()) {
                            slideTitle = stripped
                            break
                        }
                    } else if (st.isNotEmpty()) {
                        break
                    }
                }
            }
            val content = raw.second.joinToString("\n").trim()
            MarkdownCarouselSlide(
                id = "block-$blockIdx-slide-$slideIdx",
                title = slideTitle,
                content = content
            )
        }
    }
}
