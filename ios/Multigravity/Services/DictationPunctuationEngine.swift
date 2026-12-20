import Foundation

/// Pure speech dictation punctuation policy & stateful multi-turn transcript assembler.
///
/// Design:
/// 1. When `keepTrailingPunctuation` is `false` (default), sentence-ending punctuation at the very
///    end of the dictated output is stripped, while preserving all internal punctuation and
///    remembering the stripped mark so a follow-up continuation can restore the exact original mark
///    (e.g. `?` / `！` / `。`).
/// 2. Whenever new speech is appended onto existing non-empty text whose tail has no punctuation
///    (whether from a previous stripped turn, a mid-session VAD pause, or manually typed draft),
///    appropriate separator punctuation is automatically inserted before joining.
public enum DictationPunctuation {
    /// Punctuation marks eligible to be stripped from the end of a dictated utterance.
    private static let strippableTrailingChars: Set<Character> = [
        "。", "，", "、", "；", "：", "？", "！",
        ".", ",", ";", ":", "?", "!",
    ]

    /// Characters indicating the existing text already ends with punctuation or an opening/prefix token
    /// where inserting a period/sentence mark would be wrong.
    private static let existingBoundaryOrPrefixChars: Set<Character> = [
        "。", "，", "、", "；", "：", "？", "！",
        ".", ",", ";", ":", "?", "!",
        "…", "—", "–", "-", "~", "～",
        "(", "（", "[", "【", "{", "“", "‘", "「", "『", "《", "<",
        "/", "\\", "@", "#", ">", "|",
    ]

    /// Punctuation characters at the start of an incoming segment that already separate it from base.
    private static let leadingSeparatorChars: Set<Character> = [
        "。", "，", "、", "；", "：", "？", "！",
        ".", ",", ";", ":", "?", "!", "…",
    ]

    /// ASCII punctuation marks that should be followed by a space before Latin text.
    private static let asciiPunctuationChars: Set<Character> = [
        ".", ",", ";", ":", "?", "!",
    ]

    public struct StripResult: Equatable, Sendable {
        public let body: String
        public let stripped: String

        public init(body: String, stripped: String) {
            self.body = body
            self.stripped = stripped
        }
    }

    /// Strips sentence-ending punctuation from the tail of `text`, preserving ellipses (`...` / `……`).
    public static func stripTrailingPunctuation(_ text: String) -> StripResult {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else {
            return StripResult(body: "", stripped: "")
        }

        // Preserve ASCII ellipsis (".." / "...") at the tail.
        if trimmed.hasSuffix("..") {
            return StripResult(body: trimmed, stripped: "")
        }

        var idx = trimmed.endIndex
        while idx > trimmed.startIndex {
            let prev = trimmed.index(before: idx)
            let ch = trimmed[prev]
            guard strippableTrailingChars.contains(ch) else { break }
            // Stop before consuming the dot of an ASCII ellipsis just ahead of other punctuation, e.g. "...!"
            if ch == ".", prev > trimmed.startIndex, trimmed[trimmed.index(before: prev)] == "." {
                break
            }
            idx = prev
        }

        if idx == trimmed.endIndex {
            return StripResult(body: trimmed, stripped: "")
        }

        let rawBody = String(trimmed[..<idx]).trimmingCharacters(in: .whitespacesAndNewlines)
        let stripped = String(trimmed[idx...])
        return StripResult(body: rawBody, stripped: stripped)
    }

    /// Joins `append` onto `base`, automatically inserting punctuation at the end of `base`
    /// when `base` has no trailing punctuation (preferring `restoredBasePunctuation` if provided).
    public static func joinSegments(
        base: String,
        append: String,
        restoredBasePunctuation: String = ""
    ) -> String {
        let trimmedAppend = append.trimmingCharacters(in: .whitespacesAndNewlines)
        let trimmedBase = base.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmedBase.isEmpty { return trimmedAppend }
        if trimmedAppend.isEmpty { return trimmedBase }

        // Respect explicit user-entered whitespace/newline boundary.
        if base.hasSuffix(" ") || base.hasSuffix("\t") || base.hasSuffix("\n") || append.hasPrefix(" ") || append.hasPrefix("\n") {
            return base + append
        }

        // Keep bare slash commands like `/plan` intact with a space instead of `/plan。`.
        if isBareSlashCommand(trimmedBase) {
            return "\(trimmedBase) \(trimmedAppend)"
        }

        guard let lastB = trimmedBase.last, let firstA = trimmedAppend.first else {
            return "\(trimmedBase) \(trimmedAppend)"
        }

        // If incoming text starts with punctuation (e.g. "，还有"), join directly without double punctuation.
        if leadingSeparatorChars.contains(firstA) {
            return "\(trimmedBase)\(trimmedAppend)"
        }

        // If base already ends with punctuation or an opening/prefix token, preserve it and join cleanly.
        if existingBoundaryOrPrefixChars.contains(lastB) {
            if asciiPunctuationChars.contains(lastB) && !isCJK(firstA) {
                return "\(trimmedBase) \(trimmedAppend)"
            }
            if isCJK(lastB) || isCJK(firstA) || isOpeningOrPrefixToken(lastB) {
                return "\(trimmedBase)\(trimmedAppend)"
            }
            return "\(trimmedBase) \(trimmedAppend)"
        }

        // Base ends without punctuation -> restore previously stripped punctuation or infer by script.
        let restored = restoredBasePunctuation.trimmingCharacters(in: .whitespacesAndNewlines)
        if !restored.isEmpty {
            let needsSpaceAfterRestored = restored.last.map { asciiPunctuationChars.contains($0) } == true && !isCJK(firstA)
            return needsSpaceAfterRestored
                ? "\(trimmedBase)\(restored) \(trimmedAppend)"
                : "\(trimmedBase)\(restored)\(trimmedAppend)"
        }

        if containsCJK(trimmedBase) || containsCJK(trimmedAppend) {
            return "\(trimmedBase)。\(trimmedAppend)"
        }
        return "\(trimmedBase). \(trimmedAppend)"
    }

    private static func isBareSlashCommand(_ text: String) -> Bool {
        guard text.hasPrefix("/"), text.count > 1 else { return false }
        for ch in text.dropFirst() {
            if ch.isWhitespace { return false }
            let ok = ch.isASCII && (ch.isLetter || ch.isNumber || ch == "." || ch == "_" || ch == "-" || ch == ":")
            if !ok { return false }
        }
        return true
    }

    private static func isOpeningOrPrefixToken(_ ch: Character) -> Bool {
        switch ch {
        case "(", "（", "[", "【", "{", "“", "‘", "「", "『", "《", "<", "/", "\\", "@", "#", ">", "|":
            return true
        default:
            return false
        }
    }

    public static func containsCJK(_ text: String) -> Bool {
        text.contains(where: isCJK)
    }

    public static func isCJK(_ c: Character) -> Bool {
        guard let scalar = c.unicodeScalars.first else { return false }
        let v = scalar.value
        return (v >= 0x4E00 && v <= 0x9FFF) ||
               (v >= 0x3400 && v <= 0x4DBF) ||
               (v >= 0x3000 && v <= 0x303F) ||
               (v >= 0x3040 && v <= 0x309F) || // Hiragana
               (v >= 0x30A0 && v <= 0x30FF) || // Katakana
               (v >= 0xFF00 && v <= 0xFFEF)
    }
}

/// Multi-segment & cross-session dictation transcript assembler.
/// Tracks raw committed segments, pending interim previews, and the last stripped trailing
/// punctuation across consecutive dictation turns.
public struct DictationTranscriptAssembler: Sendable {
    public private(set) var initialRawText: String = ""
    public private(set) var recognizedNewSpeech: Bool = false

    private var committedRawText: String = ""
    private var pendingRestoredBasePunctuation: String = ""
    private var initialRestoredBasePunctuation: String = ""
    private var currentInterimRaw: String = ""

    // Cross-session memory of the exact trailing punctuation stripped on the previous dictation turn.
    private var lastStrippedDisplayText: String = ""
    private var lastStrippedPunctuation: String = ""

    public init() {}

    public mutating func beginSession(initialText: String) {
        self.initialRawText = initialText
        self.recognizedNewSpeech = false
        self.currentInterimRaw = ""

        let trimmed = initialText.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.isEmpty {
            self.committedRawText = ""
            self.pendingRestoredBasePunctuation = ""
            self.initialRestoredBasePunctuation = ""
        } else if initialText == lastStrippedDisplayText && !lastStrippedPunctuation.isEmpty {
            self.committedRawText = initialText
            self.pendingRestoredBasePunctuation = lastStrippedPunctuation
            self.initialRestoredBasePunctuation = lastStrippedPunctuation
        } else {
            self.committedRawText = initialText
            self.pendingRestoredBasePunctuation = ""
            self.initialRestoredBasePunctuation = ""
        }
    }

    public mutating func applyInterim(_ text: String, keepTrailingPunctuation: Bool) -> String? {
        let clean = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty else { return nil }
        if !keepTrailingPunctuation &&
            committedRawText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            DictationPunctuation.stripTrailingPunctuation(clean).body.isEmpty {
            return nil
        }

        recognizedNewSpeech = true
        currentInterimRaw = clean
        let mergedRaw = DictationPunctuation.joinSegments(
            base: committedRawText,
            append: currentInterimRaw,
            restoredBasePunctuation: pendingRestoredBasePunctuation
        )
        return formatOutput(raw: mergedRaw, keepTrailingPunctuation: keepTrailingPunctuation, updateCrossSessionCache: false)
    }

    public mutating func applyFinal(_ text: String, keepTrailingPunctuation: Bool) -> String? {
        let clean = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty else { return nil }
        if !keepTrailingPunctuation &&
            committedRawText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            DictationPunctuation.stripTrailingPunctuation(clean).body.isEmpty {
            return nil
        }

        recognizedNewSpeech = true
        committedRawText = DictationPunctuation.joinSegments(
            base: committedRawText,
            append: clean,
            restoredBasePunctuation: pendingRestoredBasePunctuation
        )
        pendingRestoredBasePunctuation = ""
        currentInterimRaw = ""
        return formatOutput(raw: committedRawText, keepTrailingPunctuation: keepTrailingPunctuation, updateCrossSessionCache: true)
    }

    /// Replaces the entire dictated portion of the current session (e.g. end-of-utterance LLM speech polish
    /// with `replace: true`), while preserving any pre-session draft prefix and respecting trailing punctuation policy.
    public mutating func applyReplace(_ text: String, keepTrailingPunctuation: Bool) -> String? {
        let clean = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty else { return nil }
        let basePrefix = initialRawText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? "" : initialRawText
        if !keepTrailingPunctuation &&
            basePrefix.isEmpty &&
            DictationPunctuation.stripTrailingPunctuation(clean).body.isEmpty {
            return nil
        }
        recognizedNewSpeech = true
        committedRawText = DictationPunctuation.joinSegments(
            base: basePrefix,
            append: clean,
            restoredBasePunctuation: initialRestoredBasePunctuation
        )
        pendingRestoredBasePunctuation = ""
        currentInterimRaw = ""
        return formatOutput(raw: committedRawText, keepTrailingPunctuation: keepTrailingPunctuation, updateCrossSessionCache: true)
    }

    public mutating func commitPendingInterim(keepTrailingPunctuation: Bool) -> String? {
        guard !currentInterimRaw.isEmpty else { return nil }
        let pending = currentInterimRaw
        currentInterimRaw = ""
        return applyFinal(pending, keepTrailingPunctuation: keepTrailingPunctuation)
    }

    public struct LivePreviewSplit: Equatable, Sendable {
        public let committed: String
        public let interim: String

        public var isEmpty: Bool {
            committed.isEmpty && interim.isEmpty
        }

        public var fullText: String {
            committed + interim
        }

        public init(committed: String, interim: String) {
            self.committed = committed
            self.interim = interim
        }
    }

    public func currentDisplayText(keepTrailingPunctuation: Bool) -> String {
        guard recognizedNewSpeech else { return initialRawText }
        let fullRaw: String
        if currentInterimRaw.isEmpty {
            fullRaw = committedRawText
        } else {
            fullRaw = DictationPunctuation.joinSegments(
                base: committedRawText,
                append: currentInterimRaw,
                restoredBasePunctuation: pendingRestoredBasePunctuation
            )
        }
        if keepTrailingPunctuation {
            return fullRaw
        }
        return DictationPunctuation.stripTrailingPunctuation(fullRaw).body
    }

    /// Splits current live transcript into finalized (`committed`) and active streaming (`interim`)
    /// segments so UI overlays can visually differentiate settled text from the live tail while
    /// guaranteeing `committed + interim == currentDisplayText(...)`.
    public func livePreviewParts(keepTrailingPunctuation: Bool) -> LivePreviewSplit {
        guard recognizedNewSpeech else {
            return LivePreviewSplit(committed: "", interim: "")
        }
        let full = currentDisplayText(keepTrailingPunctuation: keepTrailingPunctuation)
        guard !full.isEmpty else {
            return LivePreviewSplit(committed: "", interim: "")
        }
        if currentInterimRaw.isEmpty {
            return LivePreviewSplit(committed: full, interim: "")
        }
        if committedRawText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            return LivePreviewSplit(committed: "", interim: full)
        }
        let interimDisplay = keepTrailingPunctuation
            ? currentInterimRaw
            : DictationPunctuation.stripTrailingPunctuation(currentInterimRaw).body
        if !interimDisplay.isEmpty && full.hasSuffix(interimDisplay) {
            let prefix = String(full.dropLast(interimDisplay.count))
            return LivePreviewSplit(committed: prefix, interim: interimDisplay)
        }
        return LivePreviewSplit(committed: full, interim: "")
    }

    public mutating func cancelSession() -> String {
        recognizedNewSpeech = false
        currentInterimRaw = ""
        committedRawText = initialRawText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? "" : initialRawText
        pendingRestoredBasePunctuation = ""
        return initialRawText
    }

    private mutating func formatOutput(
        raw: String,
        keepTrailingPunctuation: Bool,
        updateCrossSessionCache: Bool
    ) -> String {
        if keepTrailingPunctuation {
            if updateCrossSessionCache {
                lastStrippedDisplayText = ""
                lastStrippedPunctuation = ""
            }
            return raw
        }
        let stripped = DictationPunctuation.stripTrailingPunctuation(raw)
        if updateCrossSessionCache {
            lastStrippedDisplayText = stripped.body
            lastStrippedPunctuation = stripped.stripped
        }
        return stripped.body
    }
}
