package com.antigravity.mobile.ui.util

/**
 * Pure speech dictation punctuation policy & stateful multi-turn transcript assembler.
 *
 * Parity with iOS (`DictationPunctuationEngine.swift`) and Web (`03-suggestions-dictation-fork.js`):
 * 1. When `keepTrailingPunctuation` is `false` (default), sentence-ending punctuation at the very
 *    end of the dictated output is stripped, while preserving all internal punctuation and
 *    remembering the stripped mark so a follow-up continuation can restore the exact original mark
 *    (e.g. `?` / `！` / `。`).
 * 2. Whenever new speech is appended onto existing non-empty text whose tail has no punctuation
 *    (whether from a previous stripped turn, a mid-session VAD pause, or a manually typed draft),
 *    appropriate separator punctuation is automatically inserted before joining.
 */
object DictationPunctuation {
    private val strippableTrailingChars: Set<Char> = setOf(
        '。', '，', '、', '；', '：', '？', '！',
        '.', ',', ';', ':', '?', '!'
    )

    private val openingOrPrefixChars: Set<Char> = setOf(
        '(', '（', '[', '【', '{', '“', '‘', '「', '『', '《', '<',
        '/', '\\', '@', '#', '>', '|'
    )

    private val existingBoundaryOrPrefixChars: Set<Char> = setOf(
        '。', '，', '、', '；', '：', '？', '！',
        '.', ',', ';', ':', '?', '!',
        '…', '—', '–', '-', '~', '～'
    ) + openingOrPrefixChars

    private val leadingSeparatorChars: Set<Char> = setOf(
        '。', '，', '、', '；', '：', '？', '！',
        '.', ',', ';', ':', '?', '!', '…'
    )

    private val asciiPunctuationChars: Set<Char> = setOf(
        '.', ',', ';', ':', '?', '!'
    )

    data class StripResult(
        val body: String,
        val stripped: String
    )

    /**
     * Strips sentence-ending punctuation from the tail of [text], preserving ellipses (`...` / `……`).
     */
    fun stripTrailingPunctuation(text: String): StripResult {
        val trimmed = text.trim()
        if (trimmed.isEmpty()) return StripResult(body = "", stripped = "")

        // Preserve ASCII ellipsis (".." / "...") at the tail.
        if (trimmed.endsWith("..")) {
            return StripResult(body = trimmed, stripped = "")
        }

        var end = trimmed.length
        while (end > 0) {
            val ch = trimmed[end - 1]
            if (ch !in strippableTrailingChars) break
            // Stop before consuming the dot of an ASCII ellipsis just ahead of other punctuation, e.g. "...!"
            if (ch == '.' && end >= 2 && trimmed[end - 2] == '.') break
            end--
        }

        if (end == trimmed.length) {
            return StripResult(body = trimmed, stripped = "")
        }

        return StripResult(
            body = trimmed.substring(0, end).trim(),
            stripped = trimmed.substring(end)
        )
    }

    /**
     * Joins [append] onto [base], automatically inserting punctuation at the end of [base]
     * when [base] has no trailing punctuation (preferring [restoredBasePunctuation] if provided).
     */
    fun joinSegments(
        base: String,
        append: String,
        restoredBasePunctuation: String = ""
    ): String {
        val trimmedAppend = append.trim()
        val trimmedBase = base.trim()
        if (trimmedBase.isEmpty()) return trimmedAppend
        if (trimmedAppend.isEmpty()) return trimmedBase

        // Respect explicit user-entered whitespace/newline boundary.
        if (base.endsWith(" ") || base.endsWith("\t") || base.endsWith("\n") ||
            append.startsWith(" ") || append.startsWith("\n")
        ) {
            return "$base$append"
        }

        // Keep bare slash commands like `/plan` intact with a space instead of `/plan。`.
        if (isBareSlashCommand(trimmedBase)) {
            return "$trimmedBase $trimmedAppend"
        }

        val lastB = trimmedBase.last()
        val firstA = trimmedAppend.first()

        // If incoming text starts with punctuation (e.g. "，还有"), join directly without double punctuation.
        if (firstA in leadingSeparatorChars) {
            return "$trimmedBase$trimmedAppend"
        }

        // If base already ends with punctuation or an opening/prefix token, preserve it and join cleanly.
        if (lastB in existingBoundaryOrPrefixChars) {
            if (lastB in asciiPunctuationChars && !isCJK(firstA)) {
                return "$trimmedBase $trimmedAppend"
            }
            if (isCJK(lastB) || isCJK(firstA) || lastB in openingOrPrefixChars) {
                return "$trimmedBase$trimmedAppend"
            }
            return "$trimmedBase $trimmedAppend"
        }

        // Base ends without punctuation -> restore previously stripped punctuation or infer by script.
        val restored = restoredBasePunctuation.trim()
        if (restored.isNotEmpty()) {
            val needsSpaceAfterRestored = restored.last() in asciiPunctuationChars && !isCJK(firstA)
            return if (needsSpaceAfterRestored) {
                "$trimmedBase$restored $trimmedAppend"
            } else {
                "$trimmedBase$restored$trimmedAppend"
            }
        }

        if (containsCJK(trimmedBase) || containsCJK(trimmedAppend)) {
            return "$trimmedBase。$trimmedAppend"
        }
        return "$trimmedBase. $trimmedAppend"
    }

    private fun isBareSlashCommand(text: String): Boolean {
        if (!text.startsWith("/") || text.length <= 1) return false
        for (i in 1 until text.length) {
            val ch = text[i]
            if (ch.isWhitespace()) return false
            val isAscii = ch.code < 128
            val ok = isAscii && (ch.isLetterOrDigit() || ch == '.' || ch == '_' || ch == '-' || ch == ':')
            if (!ok) return false
        }
        return true
    }

    fun containsCJK(text: String): Boolean = text.any { isCJK(it) }

    fun isCJK(c: Char): Boolean {
        val v = c.code
        return (v in 0x4E00..0x9FFF) ||
            (v in 0x3400..0x4DBF) ||
            (v in 0x3000..0x303F) ||
            (v in 0x3040..0x309F) || // Hiragana
            (v in 0x30A0..0x30FF) || // Katakana
            (v in 0xFF00..0xFFEF)
    }
}

/**
 * Multi-segment & cross-session dictation transcript assembler.
 * Tracks raw committed segments, pending interim previews, and the last stripped trailing
 * punctuation across consecutive dictation turns.
 */
class DictationTranscriptAssembler {
    var initialRawText: String = ""
        private set
    var recognizedNewSpeech: Boolean = false
        private set

    private var committedRawText: String = ""
    private var pendingRestoredBasePunctuation: String = ""
    private var initialRestoredBasePunctuation: String = ""
    private var currentInterimRaw: String = ""

    // Cross-session memory of the exact trailing punctuation stripped on the previous dictation turn.
    private var lastStrippedDisplayText: String = ""
    private var lastStrippedPunctuation: String = ""

    data class LivePreviewSplit(
        val committed: String,
        val interim: String
    ) {
        val isEmpty: Boolean
            get() = committed.isEmpty() && interim.isEmpty()

        val fullText: String
            get() = committed + interim
    }

    fun beginSession(initialText: String) {
        initialRawText = initialText
        recognizedNewSpeech = false
        currentInterimRaw = ""

        val trimmed = initialText.trim()
        if (trimmed.isEmpty()) {
            committedRawText = ""
            pendingRestoredBasePunctuation = ""
            initialRestoredBasePunctuation = ""
        } else if (initialText == lastStrippedDisplayText && lastStrippedPunctuation.isNotEmpty()) {
            committedRawText = initialText
            pendingRestoredBasePunctuation = lastStrippedPunctuation
            initialRestoredBasePunctuation = lastStrippedPunctuation
        } else {
            committedRawText = initialText
            pendingRestoredBasePunctuation = ""
            initialRestoredBasePunctuation = ""
        }
    }

    fun applyInterim(text: String, keepTrailingPunctuation: Boolean): String? {
        val clean = text.trim()
        if (clean.isEmpty()) return null
        if (!keepTrailingPunctuation &&
            committedRawText.trim().isEmpty() &&
            DictationPunctuation.stripTrailingPunctuation(clean).body.isEmpty()
        ) {
            return null
        }

        recognizedNewSpeech = true
        currentInterimRaw = clean
        val mergedRaw = DictationPunctuation.joinSegments(
            base = committedRawText,
            append = currentInterimRaw,
            restoredBasePunctuation = pendingRestoredBasePunctuation
        )
        return formatOutput(
            raw = mergedRaw,
            keepTrailingPunctuation = keepTrailingPunctuation,
            updateCrossSessionCache = false
        )
    }

    fun applyFinal(text: String, keepTrailingPunctuation: Boolean): String? {
        val clean = text.trim()
        if (clean.isEmpty()) return null
        if (!keepTrailingPunctuation &&
            committedRawText.trim().isEmpty() &&
            DictationPunctuation.stripTrailingPunctuation(clean).body.isEmpty()
        ) {
            return null
        }

        recognizedNewSpeech = true
        committedRawText = DictationPunctuation.joinSegments(
            base = committedRawText,
            append = clean,
            restoredBasePunctuation = pendingRestoredBasePunctuation
        )
        pendingRestoredBasePunctuation = ""
        currentInterimRaw = ""
        return formatOutput(
            raw = committedRawText,
            keepTrailingPunctuation = keepTrailingPunctuation,
            updateCrossSessionCache = true
        )
    }

    /**
     * Replaces the entire dictated portion of the current session (e.g. end-of-utterance LLM speech
     * polish with `replace: true`), while preserving any pre-session draft prefix and respecting
     * trailing punctuation policy.
     */
    fun applyReplace(text: String, keepTrailingPunctuation: Boolean): String? {
        val clean = text.trim()
        if (clean.isEmpty()) return null
        val basePrefix = if (initialRawText.trim().isEmpty()) "" else initialRawText
        if (!keepTrailingPunctuation &&
            basePrefix.isEmpty() &&
            DictationPunctuation.stripTrailingPunctuation(clean).body.isEmpty()
        ) {
            return null
        }

        recognizedNewSpeech = true
        committedRawText = DictationPunctuation.joinSegments(
            base = basePrefix,
            append = clean,
            restoredBasePunctuation = initialRestoredBasePunctuation
        )
        pendingRestoredBasePunctuation = ""
        currentInterimRaw = ""
        return formatOutput(
            raw = committedRawText,
            keepTrailingPunctuation = keepTrailingPunctuation,
            updateCrossSessionCache = true
        )
    }

    fun commitPendingInterim(keepTrailingPunctuation: Boolean): String? {
        if (currentInterimRaw.isEmpty()) return null
        val pending = currentInterimRaw
        currentInterimRaw = ""
        return applyFinal(pending, keepTrailingPunctuation)
    }

    fun currentDisplayText(keepTrailingPunctuation: Boolean): String {
        if (!recognizedNewSpeech) return initialRawText
        val fullRaw = if (currentInterimRaw.isEmpty()) {
            committedRawText
        } else {
            DictationPunctuation.joinSegments(
                base = committedRawText,
                append = currentInterimRaw,
                restoredBasePunctuation = pendingRestoredBasePunctuation
            )
        }
        if (keepTrailingPunctuation) return fullRaw
        return DictationPunctuation.stripTrailingPunctuation(fullRaw).body
    }

    /**
     * Splits current live transcript into finalized (`committed`) and active streaming (`interim`)
     * segments so UI overlays can visually differentiate settled text from the live tail while
     * guaranteeing `committed + interim == currentDisplayText(...)`.
     */
    fun livePreviewParts(keepTrailingPunctuation: Boolean): LivePreviewSplit {
        if (!recognizedNewSpeech) return LivePreviewSplit(committed = "", interim = "")
        val full = currentDisplayText(keepTrailingPunctuation)
        if (full.isEmpty()) return LivePreviewSplit(committed = "", interim = "")
        if (currentInterimRaw.isEmpty()) {
            return LivePreviewSplit(committed = full, interim = "")
        }
        if (committedRawText.trim().isEmpty()) {
            return LivePreviewSplit(committed = "", interim = full)
        }
        val interimDisplay = if (keepTrailingPunctuation) {
            currentInterimRaw
        } else {
            DictationPunctuation.stripTrailingPunctuation(currentInterimRaw).body
        }
        if (interimDisplay.isNotEmpty() && full.endsWith(interimDisplay)) {
            val prefix = full.dropLast(interimDisplay.length)
            return LivePreviewSplit(committed = prefix, interim = interimDisplay)
        }
        return LivePreviewSplit(committed = full, interim = "")
    }

    fun cancelSession(): String {
        recognizedNewSpeech = false
        currentInterimRaw = ""
        committedRawText = if (initialRawText.trim().isEmpty()) "" else initialRawText
        pendingRestoredBasePunctuation = ""
        return initialRawText
    }

    private fun formatOutput(
        raw: String,
        keepTrailingPunctuation: Boolean,
        updateCrossSessionCache: Boolean
    ): String {
        if (keepTrailingPunctuation) {
            if (updateCrossSessionCache) {
                lastStrippedDisplayText = ""
                lastStrippedPunctuation = ""
            }
            return raw
        }
        val stripped = DictationPunctuation.stripTrailingPunctuation(raw)
        if (updateCrossSessionCache) {
            lastStrippedDisplayText = stripped.body
            lastStrippedPunctuation = stripped.stripped
        }
        return stripped.body
    }
}
