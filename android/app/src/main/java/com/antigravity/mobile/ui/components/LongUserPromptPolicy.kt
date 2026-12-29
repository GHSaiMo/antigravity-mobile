package com.antigravity.mobile.ui.components

import com.antigravity.mobile.ui.util.L10n

data class LongUserPromptMeta(
    val shouldCollapse: Boolean,
    val lineCount: Int,
    val estimatedVisualLines: Int,
    val charCount: Int,
    val formattedCharCount: String,
    val stickyTitle: String
)

/**
 * Shared deterministic threshold and metadata extractor for long user prompts.
 * Mirrors iOS (`LongUserPromptPolicy.swift`) and Web (`analyzeLongUserPromptWeb`).
 */
object LongUserPromptPolicy {
    /** Minimum explicit or visually wrapped lines required before folding (6 lines shown when folded). */
    const val MIN_LINES_TO_COLLAPSE: Int = 9

    /** Minimum character length required before folding regardless of explicit line breaks. */
    const val MIN_CHARS_TO_COLLAPSE: Int = 360

    /** Approximate narrow-character units per mobile user-bubble line (~18 CJK or ~36 Latin chars). */
    const val NARROW_UNITS_PER_LINE: Int = 36

    /** Upper bounds for the collapsed 6-line preview text to keep tokenization & layout O(1). */
    const val MAX_PREVIEW_LINES: Int = 10
    const val MAX_PREVIEW_CHARS: Int = 720
    private const val MAX_PREVIEW_TOKEN_OVERFLOW: Int = 32

    fun analyze(text: String): LongUserPromptMeta {
        val trimmed = text.trim()
        if (trimmed.isEmpty()) {
            return LongUserPromptMeta(
                shouldCollapse = false,
                lineCount = 0,
                estimatedVisualLines = 0,
                charCount = 0,
                formattedCharCount = "0",
                stickyTitle = ""
            )
        }

        val normalized = if (trimmed.indexOf('\r') >= 0) {
            trimmed.replace("\r\n", "\n").replace("\r", "\n")
        } else {
            trimmed
        }
        var lineCount = 1
        for (i in 0 until normalized.length) {
            if (normalized[i] == '\n') lineCount++
        }
        val charCount = normalized.codePointCount(0, normalized.length)

        val estimatedVisualLines = if (lineCount >= MIN_LINES_TO_COLLAPSE || charCount >= MIN_CHARS_TO_COLLAPSE) {
            maxOf(lineCount, MIN_LINES_TO_COLLAPSE)
        } else {
            var visual = 0
            var units = 0
            var i = 0
            while (i < normalized.length) {
                val cp = normalized.codePointAt(i)
                if (cp == '\n'.code) {
                    visual += if (units <= 0) 1 else maxOf(1, (units + NARROW_UNITS_PER_LINE - 1) / NARROW_UNITS_PER_LINE)
                    units = 0
                } else {
                    units += if (isWideCodePoint(cp)) 2 else 1
                }
                i += Character.charCount(cp)
            }
            visual += if (units <= 0) 1 else maxOf(1, (units + NARROW_UNITS_PER_LINE - 1) / NARROW_UNITS_PER_LINE)
            visual
        }

        val shouldCollapse = lineCount >= MIN_LINES_TO_COLLAPSE ||
            estimatedVisualLines >= MIN_LINES_TO_COLLAPSE ||
            charCount >= MIN_CHARS_TO_COLLAPSE

        val formattedCharCount = if (charCount >= 1000) {
            "${L10n.formatDecimal(charCount / 1000.0, 1)}k"
        } else {
            charCount.toString()
        }

        val stickyTitle = extractStickyTitle(normalized)

        return LongUserPromptMeta(
            shouldCollapse = shouldCollapse,
            lineCount = lineCount,
            estimatedVisualLines = estimatedVisualLines,
            charCount = charCount,
            formattedCharCount = formattedCharCount,
            stickyTitle = stickyTitle
        )
    }

    /**
     * Returns a bounded leading prefix of [text] guaranteed to fill the 6-line folded preview
     * (plus gradient fade) across phone and tablet widths without parsing/laying out the whole prompt.
     */
    fun collapsedPreviewText(text: String): String {
        if (text.isEmpty()) return text
        var i = 0
        var charCount = 0
        var newlineCount = 0
        val len = text.length
        while (i < len) {
            val ch = text[i]
            if (ch == '\n' || ch == '\r') {
                newlineCount++
                if (newlineCount >= MAX_PREVIEW_LINES) {
                    return text.substring(0, i)
                }
                if (ch == '\r' && i + 1 < len && text[i + 1] == '\n') {
                    i += 2
                } else {
                    i += 1
                }
                charCount++
            } else {
                val cp = text.codePointAt(i)
                i += Character.charCount(cp)
                charCount++
            }
            if (charCount >= MAX_PREVIEW_CHARS) {
                var overflow = 0
                while (i < len && overflow < MAX_PREVIEW_TOKEN_OVERFLOW) {
                    val c = text[i]
                    if (c.isWhitespace()) break
                    val cp = text.codePointAt(i)
                    i += Character.charCount(cp)
                    overflow++
                }
                return if (i < len) text.substring(0, i) else text
            }
        }
        return text
    }

    private fun isWideCodePoint(cp: Int): Boolean {
        return cp >= 0x2E80
    }

    private fun extractStickyTitle(normalized: String): String {
        var lineStart = 0
        val len = normalized.length
        while (lineStart <= len) {
            val nextNl = normalized.indexOf('\n', lineStart)
            val lineEnd = if (nextNl >= 0) nextNl else len
            var cleaned = normalized.substring(lineStart, lineEnd).trim()
            if (cleaned.isNotEmpty()) {
                var start = 0
                while (start < cleaned.length) {
                    val c = cleaned[start]
                    if (c == '#' || c == '-' || c == '*' || c == '>' || c == ' ') {
                        start++
                    } else {
                        break
                    }
                }
                cleaned = cleaned.substring(start)
                    .replace("**", "")
                    .replace("__", "")
                    .replace("`", "")
                    .trim()
                if (cleaned.isNotEmpty()) {
                    return if (cleaned.length > 64) cleaned.take(64) + "…" else cleaned
                }
            }
            if (nextNl < 0) break
            lineStart = nextNl + 1
        }
        return ""
    }
}
