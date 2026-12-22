package com.antigravity.mobile.data.model

/**
 * Source classification for an in-conversation keyword search hit.
 */
enum class ConversationSearchSource {
    USER,
    AGENT,
    THINKING,
    TOOL,
    ERROR,
    ARTIFACT,
    SUBAGENT,
    WORKFLOW,
    STEP_PLAN,
    ANSWERED_QUESTION,
    VOICE,
    OUTLINE
}

/**
 * Half-open UTF-16 index range `[start, end)` inside a normalized search snippet.
 */
data class ConversationSearchRange(
    val start: Int,
    val end: Int
)

data class ConversationSearchSnippet(
    val text: String,
    val highlights: List<ConversationSearchRange>,
    val hitCount: Int
)

data class ConversationSearchField(
    val source: ConversationSearchSource,
    val text: String
)

data class ConversationSearchDocument(
    val id: String,
    val turnIndex: Int,
    val turnId: String,
    val messageId: String?,
    val fields: List<ConversationSearchField>,
    val timestamp: String? = null,
    val modelName: String? = null
)

data class ConversationSearchHit(
    val id: String,
    val turnIndex: Int,
    val turnId: String,
    val messageId: String?,
    val source: ConversationSearchSource,
    val snippet: String,
    val highlights: List<ConversationSearchRange>,
    val hitCount: Int,
    val timestamp: String? = null,
    val modelName: String? = null
)

data class ConversationSearchSummary(
    val query: String,
    val terms: List<String>,
    val hits: List<ConversationSearchHit>,
    val matchedTurnCount: Int,
    val hasUnloadedTurns: Boolean
)

data class IndexedConversationSearch(
    val documents: List<ConversationSearchDocument>,
    val hasUnloadedTurns: Boolean
)

/**
 * Pure in-conversation keyword search engine with multi-term AND matching,
 * bounded raw-window slicing for large tool outputs, and surrogate-safe highlight ranges.
 */
object ConversationSearchEngine {
    private const val MAX_COUNTED_HITS_PER_TERM = 99
    private const val RAW_WINDOW_BEFORE_MATCH = 140
    private const val RAW_WINDOW_AFTER_MATCH = 320
    private const val SNIPPET_LEADING_CONTEXT = 32
    private val WHITESPACE_REGEX = Regex("\\s+")

    fun parseTerms(query: String): List<String> {
        val trimmed = query.trim()
        if (trimmed.isEmpty()) return emptyList()
        val seen = HashSet<String>()
        val result = ArrayList<String>()
        for (token in trimmed.split(WHITESPACE_REGEX)) {
            if (token.isEmpty()) continue
            val key = token.lowercase()
            if (seen.add(key)) {
                result.add(token)
            }
        }
        return result
    }

    fun index(turns: List<ConversationTurn>): IndexedConversationSearch {
        val documents = ArrayList<ConversationSearchDocument>(turns.sumOf { maxOf(1, it.messages.size) })
        var hasUnloaded = false

        for (turn in turns) {
            if (!turn.isLoaded) {
                hasUnloaded = true
            }
            if (turn.messages.isEmpty()) {
                val outlineFields = extractOutlineFields(turn)
                if (outlineFields.isNotEmpty()) {
                    documents.add(
                        ConversationSearchDocument(
                            id = "${turn.id}-outline",
                            turnIndex = turn.turnIndex,
                            turnId = turn.id,
                            messageId = null,
                            fields = outlineFields,
                            timestamp = turn.timestamp,
                            modelName = turn.modelName
                        )
                    )
                }
                continue
            }

            turn.messages.forEachIndexed { msgOffset, message ->
                val fields = extractFields(message)
                if (fields.isNotEmpty()) {
                    documents.add(
                        ConversationSearchDocument(
                            id = "${turn.id}-${message.id}-$msgOffset",
                            turnIndex = turn.turnIndex,
                            turnId = turn.id,
                            messageId = message.id,
                            fields = fields,
                            timestamp = message.timestamp ?: turn.timestamp,
                            modelName = message.modelName ?: turn.modelName
                        )
                    )
                }
            }
        }

        return IndexedConversationSearch(documents = documents, hasUnloadedTurns = hasUnloaded)
    }

    fun search(
        query: String,
        turns: List<ConversationTurn>,
        maxSnippetLength: Int = 140
    ): ConversationSearchSummary {
        val indexed = index(turns)
        return searchIndexed(
            query = query,
            indexed = indexed,
            maxSnippetLength = maxSnippetLength
        )
    }

    fun searchIndexed(
        query: String,
        indexed: IndexedConversationSearch,
        maxSnippetLength: Int = 140
    ): ConversationSearchSummary {
        val terms = parseTerms(query)
        if (terms.isEmpty()) {
            return ConversationSearchSummary(
                query = query,
                terms = emptyList(),
                hits = emptyList(),
                matchedTurnCount = 0,
                hasUnloadedTurns = indexed.hasUnloadedTurns
            )
        }

        val hits = ArrayList<ConversationSearchHit>()
        val matchedTurns = HashSet<Int>()

        for (doc in indexed.documents) {
            if (doc.fields.isEmpty()) continue
            val matched = matchDocument(doc, terms, maxSnippetLength) ?: continue
            matchedTurns.add(doc.turnIndex)
            hits.add(matched)
        }

        return ConversationSearchSummary(
            query = query,
            terms = terms,
            hits = hits,
            matchedTurnCount = matchedTurns.size,
            hasUnloadedTurns = indexed.hasUnloadedTurns
        )
    }

    private fun matchDocument(
        doc: ConversationSearchDocument,
        terms: List<String>,
        maxSnippetLength: Int
    ): ConversationSearchHit? {
        // 1. Prefer a single field containing every term.
        for (field in doc.fields) {
            if (!allTermsPresent(terms, field.text)) continue
            val snippet = buildSnippet(field.text, terms, maxSnippetLength) ?: continue
            return ConversationSearchHit(
                id = doc.id,
                turnIndex = doc.turnIndex,
                turnId = doc.turnId,
                messageId = doc.messageId,
                source = field.source,
                snippet = snippet.text,
                highlights = snippet.highlights,
                hitCount = snippet.hitCount,
                timestamp = doc.timestamp,
                modelName = doc.modelName
            )
        }

        // 2. For multi-term queries, allow terms to span across fields of the same message.
        if (terms.size <= 1 || doc.fields.size <= 1) return null
        var primaryField: ConversationSearchField? = null
        for (term in terms) {
            var foundTerm = false
            for (field in doc.fields) {
                if (field.text.indexOf(term, ignoreCase = true) >= 0) {
                    foundTerm = true
                    if (primaryField == null) {
                        primaryField = field
                    }
                    break
                }
            }
            if (!foundTerm) return null
        }

        val primary = primaryField ?: return null
        val matchedInPrimary = terms.filter { primary.text.indexOf(it, ignoreCase = true) >= 0 }
        val snippet = buildSnippet(
            rawText = primary.text,
            terms = matchedInPrimary.ifEmpty { terms },
            maxLength = maxSnippetLength
        ) ?: return null

        return ConversationSearchHit(
            id = doc.id,
            turnIndex = doc.turnIndex,
            turnId = doc.turnId,
            messageId = doc.messageId,
            source = primary.source,
            snippet = snippet.text,
            highlights = snippet.highlights,
            hitCount = 1,
            timestamp = doc.timestamp,
            modelName = doc.modelName
        )
    }

    private fun allTermsPresent(terms: List<String>, text: String): Boolean {
        if (text.isEmpty()) return false
        for (term in terms) {
            if (text.indexOf(term, ignoreCase = true) < 0) return false
        }
        return true
    }

    fun buildSnippet(
        rawText: String,
        terms: List<String>,
        maxLength: Int = 140
    ): ConversationSearchSnippet? {
        if (rawText.isEmpty() || terms.isEmpty()) return null
        val effectiveMax = maxOf(24, maxLength)

        var earliestStart = -1
        var earliestEnd = -1
        for (term in terms) {
            val idx = rawText.indexOf(term, ignoreCase = true)
            if (idx >= 0 && (earliestStart < 0 || idx < earliestStart)) {
                earliestStart = idx
                earliestEnd = idx + term.length
            }
        }
        if (earliestStart < 0) return null

        var sliceStart = (earliestStart - RAW_WINDOW_BEFORE_MATCH).coerceAtLeast(0)
        var sliceEnd = (earliestEnd + RAW_WINDOW_AFTER_MATCH).coerceAtMost(rawText.length)
        if (sliceStart > 0 && Character.isLowSurrogate(rawText[sliceStart])) {
            sliceStart = (sliceStart - 1).coerceAtLeast(0)
        }
        if (sliceEnd < rawText.length && sliceEnd > 0 && Character.isHighSurrogate(rawText[sliceEnd - 1])) {
            sliceEnd = (sliceEnd + 1).coerceAtMost(rawText.length)
        }

        val hadLeadingRaw = sliceStart > 0
        val hadTrailingRaw = sliceEnd < rawText.length

        val normalized = collapseWhitespace(rawText, sliceStart, sliceEnd)
        if (normalized.isEmpty()) return null

        var normMatchStart = -1
        for (term in terms) {
            val idx = normalized.indexOf(term, ignoreCase = true)
            if (idx >= 0 && (normMatchStart < 0 || idx < normMatchStart)) {
                normMatchStart = idx
            }
        }

        var displayStart = 0
        var displayEnd = normalized.length
        var truncatedLeft = hadLeadingRaw
        var truncatedRight = hadTrailingRaw

        if (normalized.length > effectiveMax) {
            if (normMatchStart >= 0) {
                val startPos = (normMatchStart - SNIPPET_LEADING_CONTEXT).coerceAtLeast(0)
                val endPos = (startPos + effectiveMax).coerceAtMost(normalized.length)
                displayStart = (endPos - effectiveMax).coerceAtLeast(0)
                displayEnd = endPos
                if (displayStart > 0) truncatedLeft = true
                if (displayEnd < normalized.length) truncatedRight = true
            } else {
                displayEnd = effectiveMax
                truncatedRight = true
            }
        }

        if (displayStart > 0 && displayStart < normalized.length && Character.isLowSurrogate(normalized[displayStart])) {
            displayStart = (displayStart + 1).coerceAtMost(displayEnd)
        }
        if (displayEnd > displayStart && displayEnd < normalized.length && Character.isHighSurrogate(normalized[displayEnd - 1])) {
            displayEnd = (displayEnd - 1).coerceAtLeast(displayStart)
        }

        val core = normalized.substring(displayStart, displayEnd).trim()
        val snippetText = buildString(core.length + 2) {
            if (truncatedLeft) append('…')
            append(core)
            if (truncatedRight) append('…')
        }

        val highlights = findHighlightRanges(snippetText, terms)
        val hitCount = countOccurrences(terms, rawText)
        return ConversationSearchSnippet(
            text = snippetText,
            highlights = highlights,
            hitCount = maxOf(1, hitCount)
        )
    }

    fun findHighlightRanges(text: String, terms: List<String>): List<ConversationSearchRange> {
        if (text.isEmpty() || terms.isEmpty()) return emptyList()
        val raw = ArrayList<ConversationSearchRange>()
        for (term in terms) {
            if (term.isEmpty()) continue
            var from = 0
            while (from < text.length) {
                val idx = text.indexOf(term, startIndex = from, ignoreCase = true)
                if (idx < 0) break
                val end = (idx + term.length).coerceAtMost(text.length)
                if (end > idx) {
                    raw.add(ConversationSearchRange(idx, end))
                }
                from = maxOf(end, idx + 1)
            }
        }
        if (raw.isEmpty()) return emptyList()
        raw.sortWith(compareBy<ConversationSearchRange> { it.start }.thenByDescending { it.end - it.start })
        val merged = ArrayList<ConversationSearchRange>(raw.size)
        var cursorEnd = -1
        for (item in raw) {
            if (item.start >= cursorEnd) {
                merged.add(item)
                cursorEnd = item.end
            }
        }
        return merged
    }

    private fun countOccurrences(terms: List<String>, text: String): Int {
        var minCount = Int.MAX_VALUE
        for (term in terms) {
            if (term.isEmpty()) continue
            var count = 0
            var from = 0
            while (count < MAX_COUNTED_HITS_PER_TERM && from < text.length) {
                val idx = text.indexOf(term, startIndex = from, ignoreCase = true)
                if (idx < 0) break
                count++
                from = idx + maxOf(1, term.length)
            }
            minCount = minOf(minCount, count)
        }
        return if (minCount == Int.MAX_VALUE) 1 else maxOf(1, minCount)
    }

    private fun collapseWhitespace(text: String, start: Int, end: Int): String {
        val sb = StringBuilder(minOf(end - start, 512))
        var pendingSpace = false
        for (i in start until end) {
            val ch = text[i]
            if (ch.isWhitespace()) {
                if (sb.isNotEmpty()) {
                    pendingSpace = true
                }
            } else {
                if (pendingSpace) {
                    sb.append(' ')
                    pendingSpace = false
                }
                sb.append(ch)
            }
        }
        return sb.toString()
    }

    private fun extractOutlineFields(turn: ConversationTurn): List<ConversationSearchField> {
        val fields = ArrayList<ConversationSearchField>(3)
        val summary = turn.promptSummary.trim()
        if (summary.isNotEmpty()) {
            fields.add(ConversationSearchField(ConversationSearchSource.OUTLINE, summary))
        }
        if (turn.artifacts.isNotEmpty()) {
            val artText = turn.artifacts
                .flatMap { listOfNotNull(it.title.takeIf { s -> s.isNotBlank() }, it.summary?.takeIf { s -> s.isNotBlank() }, it.uri.takeIf { s -> s.isNotBlank() }) }
                .joinToString(" ")
            if (artText.isNotEmpty()) {
                fields.add(ConversationSearchField(ConversationSearchSource.ARTIFACT, artText))
            }
        }
        if (turn.toolNames.isNotEmpty()) {
            val tools = turn.toolNames.filter { it.isNotBlank() }.joinToString(" ")
            if (tools.isNotEmpty()) {
                fields.add(ConversationSearchField(ConversationSearchSource.TOOL, tools))
            }
        }
        return fields
    }

    private fun extractFields(message: GatewayMessageItem): List<ConversationSearchField> {
        val fields = ArrayList<ConversationSearchField>(4)

        fun appendField(source: ConversationSearchSource, raw: String?) {
            val trimmed = raw?.trim() ?: return
            if (trimmed.isNotEmpty()) {
                fields.add(ConversationSearchField(source, trimmed))
            }
        }

        // 1. Primary body content by role.
        when {
            message.isUser -> {
                appendField(ConversationSearchSource.USER, message.effectiveText)
                val quotes = message.quotes.orEmpty()
                if (quotes.isNotEmpty()) {
                    val quoteText = quotes
                        .flatMap { listOfNotNull(it.displayLabel ?: it.label, it.content) }
                        .filter { it.isNotBlank() }
                        .joinToString(" ")
                    appendField(ConversationSearchSource.USER, quoteText)
                }
                val cmds = message.slashCommands.orEmpty()
                if (cmds.isNotEmpty()) {
                    appendField(ConversationSearchSource.USER, cmds.joinToString(" ") { "/${it.name}" })
                }
            }
            message.isError -> {
                appendField(ConversationSearchSource.ERROR, message.effectiveText)
            }
            message.isTools -> {
                appendField(ConversationSearchSource.TOOL, message.effectiveText)
            }
            message.isSubagent -> {
                appendField(ConversationSearchSource.SUBAGENT, message.effectiveText)
                message.subagent?.let { sub ->
                    val parts = listOfNotNull(sub.title, sub.role, sub.prompt, sub.typeName)
                        .map { it.trim() }
                        .filter { it.isNotEmpty() }
                    appendField(ConversationSearchSource.SUBAGENT, parts.joinToString(" · "))
                }
            }
            message.isWorkflow -> {
                appendField(ConversationSearchSource.WORKFLOW, message.effectiveText)
                message.workflow?.let { wf ->
                    val parts = ArrayList<String>()
                    wf.description?.takeIf { it.isNotBlank() }?.let { parts.add(it) }
                    wf.scriptPath?.takeIf { it.isNotBlank() }?.let { parts.add(it) }
                    wf.output?.takeIf { it.isNotBlank() }?.let { parts.add(it) }
                    wf.error?.takeIf { it.isNotBlank() }?.let { parts.add(it) }
                    wf.logs.filterTo(parts) { it.isNotBlank() }
                    for (phase in wf.phases) {
                        if (phase.name.isNotBlank()) parts.add(phase.name)
                        phase.logs.filterTo(parts) { it.isNotBlank() }
                        for (sub in phase.subagents) {
                            sub.title?.takeIf { it.isNotBlank() }?.let { parts.add(it) }
                            sub.role?.takeIf { it.isNotBlank() }?.let { parts.add(it) }
                        }
                    }
                    appendField(ConversationSearchSource.WORKFLOW, parts.joinToString(" "))
                }
            }
            message.isStepPlan -> {
                appendField(ConversationSearchSource.STEP_PLAN, message.effectiveText)
                message.stepPlan?.let { plan ->
                    val titles = plan.items.map { it.title }.filter { it.isNotBlank() }.joinToString(" · ")
                    appendField(ConversationSearchSource.STEP_PLAN, titles)
                }
            }
            message.isAnsweredQuestion -> {
                appendField(ConversationSearchSource.ANSWERED_QUESTION, message.effectiveText)
                message.answeredQuestion?.let { qa ->
                    val parts = qa.items.flatMap { entry ->
                        buildList {
                            if (entry.question.isNotBlank()) add(entry.question)
                            addAll(entry.answers.filter { it.isNotBlank() })
                            if (entry.writeIn.isNotBlank()) add(entry.writeIn)
                        }
                    }
                    appendField(ConversationSearchSource.ANSWERED_QUESTION, parts.joinToString(" · "))
                }
            }
            else -> {
                appendField(ConversationSearchSource.AGENT, message.effectiveText)
            }
        }

        // 2. Voice chat summary & transcript lines.
        message.voiceChat?.let { vc ->
            val parts = ArrayList<String>()
            vc.summary?.takeIf { it.isNotBlank() }?.let { parts.add(it) }
            vc.summaryPoints?.filterTo(parts) { it.isNotBlank() }
            vc.lines?.mapNotNullTo(parts) { it.text.takeIf { t -> t.isNotBlank() } }
            appendField(ConversationSearchSource.VOICE, parts.joinToString(" "))
        }

        // 3. Artifacts attached to this message.
        val artifacts = message.artifacts.orEmpty()
        if (artifacts.isNotEmpty()) {
            val artText = artifacts
                .flatMap { listOfNotNull(it.title.takeIf { s -> s.isNotBlank() }, it.summary?.takeIf { s -> s.isNotBlank() }, it.uri.takeIf { s -> s.isNotBlank() }) }
                .joinToString(" ")
            appendField(ConversationSearchSource.ARTIFACT, artText)
        }

        // 4. Tool details, commands, file paths, outputs, and errors.
        appendField(ConversationSearchSource.TOOL, message.focusText)
        val details = message.toolDetails.orEmpty()
        if (details.isNotEmpty()) {
            val chunks = ArrayList<String>(details.size * 2)
            for (item in details) {
                val header = listOfNotNull(
                    item.title,
                    item.name,
                    item.fileName,
                    item.effectiveSummary,
                    item.command,
                    item.fileUri
                ).map { it.trim() }.filter { it.isNotEmpty() }.joinToString(" ")
                if (header.isNotEmpty()) chunks.add(header)
                item.errorText?.takeIf { it.isNotBlank() }?.let { chunks.add(it) }
                item.output?.takeIf { it.isNotBlank() }?.let { chunks.add(it) }
                item.markdown?.takeIf { it.isNotBlank() }?.let { chunks.add(it) }
            }
            appendField(ConversationSearchSource.TOOL, chunks.joinToString("\n"))
        } else {
            val toolNames = message.toolNames.orEmpty().filter { it.isNotBlank() }
            if (toolNames.isNotEmpty()) {
                appendField(ConversationSearchSource.TOOL, toolNames.joinToString(" "))
            }
        }

        // 5. Thinking / reasoning blocks.
        appendField(ConversationSearchSource.THINKING, message.thinking)
        appendField(ConversationSearchSource.THINKING, message.reasoningContent)
        val blocks = message.thinkingBlocks.orEmpty()
        if (blocks.isNotEmpty()) {
            val joined = blocks.map { it.text }.filter { it.isNotBlank() }.joinToString("\n")
            appendField(ConversationSearchSource.THINKING, joined)
        }

        return fields
    }
}
