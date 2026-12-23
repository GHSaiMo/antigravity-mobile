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

        val normalized = trimmed.replace("\r\n", "\n").replace("\r", "\n")
        val lines = normalized.split("\n")
        val lineCount = maxOf(1, lines.size)
        val charCount = normalized.codePointCount(0, normalized.length)

        var estimatedVisualLines = 0
        for (line in lines) {
            var units = 0
            var i = 0
            while (i < line.length) {
                val cp = line.codePointAt(i)
                units += if (isWideCodePoint(cp)) 2 else 1
                i += Character.charCount(cp)
            }
            estimatedVisualLines += if (units <= 0) {
                1
            } else {
                maxOf(1, (units + NARROW_UNITS_PER_LINE - 1) / NARROW_UNITS_PER_LINE)
            }
        }

        val shouldCollapse = lineCount >= MIN_LINES_TO_COLLAPSE ||
            estimatedVisualLines >= MIN_LINES_TO_COLLAPSE ||
            charCount >= MIN_CHARS_TO_COLLAPSE

        val formattedCharCount = if (charCount >= 1000) {
            "${L10n.formatDecimal(charCount / 1000.0, 1)}k"
        } else {
            charCount.toString()
        }

        val stickyTitle = extractStickyTitle(lines)

        return LongUserPromptMeta(
            shouldCollapse = shouldCollapse,
            lineCount = lineCount,
            estimatedVisualLines = estimatedVisualLines,
            charCount = charCount,
            formattedCharCount = formattedCharCount,
            stickyTitle = stickyTitle
        )
    }

    private fun isWideCodePoint(cp: Int): Boolean {
        return cp >= 0x2E80
    }

    private fun extractStickyTitle(lines: List<String>): String {
        for (raw in lines) {
            var cleaned = raw.trim()
            if (cleaned.isEmpty()) continue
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
        return ""
    }
}
