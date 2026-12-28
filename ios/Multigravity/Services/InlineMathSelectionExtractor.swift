import Foundation

public extension NSAttributedString.Key {
    static let mgyInlineMathMeta = NSAttributedString.Key("com.multigravity.inlineMathMeta")
}

/// Immutable metadata attached to inline/embedded math runs (both KaTeX `NSTextAttachment` images
/// and Unicode fallback text) so text selection Copy / Quote / Side Question restores exact LaTeX.
public final class InlineMathCopyMeta: NSObject, @unchecked Sendable {
    public let formulaOrdinal: Int
    public let chunkIndex: Int
    public let chunkCount: Int
    public let rawSlice: String
    public let fullLatex: String
    public let isDisplay: Bool

    public init(
        formulaOrdinal: Int,
        chunkIndex: Int,
        chunkCount: Int,
        rawSlice: String,
        fullLatex: String,
        isDisplay: Bool
    ) {
        self.formulaOrdinal = formulaOrdinal
        self.chunkIndex = chunkIndex
        self.chunkCount = chunkCount
        self.rawSlice = rawSlice
        self.fullLatex = fullLatex
        self.isDisplay = isDisplay
        super.init()
    }

    public override func isEqual(_ object: Any?) -> Bool {
        guard let other = object as? InlineMathCopyMeta else { return false }
        return formulaOrdinal == other.formulaOrdinal
            && chunkIndex == other.chunkIndex
            && chunkCount == other.chunkCount
            && rawSlice == other.rawSlice
            && fullLatex == other.fullLatex
            && isDisplay == other.isDisplay
    }

    public override var hash: Int {
        var hasher = Hasher()
        hasher.combine(formulaOrdinal)
        hasher.combine(chunkIndex)
        hasher.combine(chunkCount)
        hasher.combine(rawSlice)
        hasher.combine(fullLatex)
        hasher.combine(isDisplay)
        return hasher.finalize()
    }
}

public enum MgyInlineMathAttributedKey: AttributedStringKey {
    public typealias Value = InlineMathCopyMeta
    public static let name = "com.multigravity.inlineMathMeta"
}

public enum InlineMathSelectionExtractor {
    private static let listMarkerTabRegex = try? NSRegularExpression(
        pattern: #"(^|\n)([•◦▪☐☑◐]|\d+\.)\t"#,
        options: []
    )

    public static func formatLatex(_ rawLatex: String, isDisplay: Bool) -> String {
        let trimmed = rawLatex
            .replacingOccurrences(of: "\r\n", with: "\n")
            .replacingOccurrences(of: "\r", with: "\n")
            .trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return "" }
        return isDisplay ? "$$\n\(trimmed)\n$$" : "$\(trimmed)$"
    }

    public static func cleanPlainText(_ raw: String) -> String {
        var cleaned = raw
            .replacingOccurrences(of: "\u{FFFC}\u{2060}\u{2009}\u{2060}", with: "")
            .replacingOccurrences(of: "\u{FFFC}\u{2009}", with: "")
            .replacingOccurrences(of: "\u{FFFC}", with: "")
            .replacingOccurrences(of: "\u{2060}", with: "")
            .replacingOccurrences(of: " \u{2009}", with: "")
            .replacingOccurrences(of: "\u{2009}", with: "")
            .replacingOccurrences(of: "\u{200B}", with: "")
            .replacingOccurrences(of: "\u{2028}", with: "\n")
        if cleaned.contains("\t"), let regex = listMarkerTabRegex {
            let nsRange = NSRange(location: 0, length: (cleaned as NSString).length)
            cleaned = regex.stringByReplacingMatches(in: cleaned, options: [], range: nsRange, withTemplate: "$1$2 ")
        }
        return cleaned.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    /// Extracts selected text from an `NSAttributedString`, restoring inline math runs
    /// (both `NSTextAttachment` KaTeX snapshots and Unicode fallback runs) back to LaTeX source.
    /// Multi-chunk split formulas are coalesced only across strictly contiguous runs separated by
    /// at most zero-width break characters (`\u{200B}`) with increasing `chunkIndex`, preventing
    /// accidental deduplication of identical formulas in adjacent paragraphs or tokens.
    public static func extract(from attributed: NSAttributedString, range: NSRange) -> String {
        let totalLen = attributed.length
        guard totalLen > 0, range.location != NSNotFound, range.length > 0 else { return "" }
        let start = max(0, min(range.location, totalLen))
        let end = max(start, min(range.location + range.length, totalLen))
        guard end > start else { return "" }

        let sub = attributed.attributedSubstring(from: NSRange(location: start, length: end - start))
        let subString = sub.string as NSString

        struct PendingFormulaGroup {
            let formulaOrdinal: Int
            let chunkCount: Int
            let isDisplay: Bool
            let fullLatex: String
            var lastChunkIndex: Int
            var chunks: [(index: Int, rawSlice: String)]
        }

        var output = ""
        output.reserveCapacity(sub.length + 32)
        var pending: PendingFormulaGroup? = nil
        var pendingSpacer = ""

        func flushPending() {
            guard let group = pending else { return }
            pending = nil
            let body: String
            if group.chunks.count >= group.chunkCount && group.chunkCount > 0 {
                body = group.fullLatex
            } else {
                body = group.chunks
                    .map(\.rawSlice)
                    .filter { !$0.isEmpty }
                    .joined(separator: " ")
            }
            output.append(formatLatex(body, isDisplay: group.isDisplay))
        }

        func appendCleanedPlain(_ raw: String) {
            guard !raw.isEmpty else { return }
            let stripped = raw
                .replacingOccurrences(of: "\u{FFFC}\u{2060}\u{2009}\u{2060}", with: "")
                .replacingOccurrences(of: "\u{FFFC}\u{2009}", with: "")
                .replacingOccurrences(of: "\u{FFFC}", with: "")
                .replacingOccurrences(of: "\u{2060}", with: "")
                .replacingOccurrences(of: " \u{2009}", with: "")
                .replacingOccurrences(of: "\u{2009}", with: "")
                .replacingOccurrences(of: "\u{200B}", with: "")
                .replacingOccurrences(of: "\u{2028}", with: "\n")
            output.append(stripped)
        }

        sub.enumerateAttributes(in: NSRange(location: 0, length: sub.length), options: []) { attrs, runRange, _ in
            let runText = subString.substring(with: runRange)
            if let meta = attrs[.mgyInlineMathMeta] as? InlineMathCopyMeta {
                if var active = pending,
                   active.formulaOrdinal == meta.formulaOrdinal,
                   active.chunkCount == meta.chunkCount,
                   active.fullLatex == meta.fullLatex,
                   active.isDisplay == meta.isDisplay,
                   (meta.chunkIndex == active.lastChunkIndex || meta.chunkIndex == active.lastChunkIndex + 1) {
                    if meta.chunkIndex == active.lastChunkIndex + 1 {
                        active.chunks.append((index: meta.chunkIndex, rawSlice: meta.rawSlice))
                        active.lastChunkIndex = meta.chunkIndex
                    }
                    pending = active
                    pendingSpacer = ""
                    return
                }
                flushPending()
                if !pendingSpacer.isEmpty {
                    appendCleanedPlain(pendingSpacer)
                    pendingSpacer = ""
                }
                pending = PendingFormulaGroup(
                    formulaOrdinal: meta.formulaOrdinal,
                    chunkCount: meta.chunkCount,
                    isDisplay: meta.isDisplay,
                    fullLatex: meta.fullLatex,
                    lastChunkIndex: meta.chunkIndex,
                    chunks: [(index: meta.chunkIndex, rawSlice: meta.rawSlice)]
                )
            } else {
                // Keep zero-width splitters buffered while inside a multi-chunk formula group
                // so contiguous chunks of the same split formula still merge cleanly.
                if pending != nil && runText.allSatisfy({ $0 == "\u{200B}" || $0 == "\u{2060}" }) {
                    pendingSpacer.append(runText)
                    return
                }
                flushPending()
                if !pendingSpacer.isEmpty {
                    appendCleanedPlain(pendingSpacer)
                    pendingSpacer = ""
                }
                appendCleanedPlain(runText)
            }
        }

        flushPending()
        if !pendingSpacer.isEmpty {
            appendCleanedPlain(pendingSpacer)
        }

        var result = output
        if result.contains("\t"), let regex = listMarkerTabRegex {
            let nsRange = NSRange(location: 0, length: (result as NSString).length)
            result = regex.stringByReplacingMatches(in: result, options: [], range: nsRange, withTemplate: "$1$2 ")
        }
        return result.trimmingCharacters(in: .whitespacesAndNewlines)
    }
}
