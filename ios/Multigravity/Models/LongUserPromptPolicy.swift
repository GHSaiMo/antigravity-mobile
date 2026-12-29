import Foundation

/// Metadata describing whether a normal user prompt bubble should default to the
/// 6-line inline gradient fold and what compact summary metrics to display.
public struct LongUserPromptMeta: Equatable, Sendable {
    public let shouldCollapse: Bool
    public let lineCount: Int
    public let estimatedVisualLines: Int
    public let charCount: Int
    public let formattedCharCount: String
    public let stickyTitle: String
}

/// Shared deterministic threshold and metadata extractor for long user prompts.
/// Mirrors Android (`LongUserPromptPolicy.kt`) and Web (`analyzeLongUserPromptWeb`).
public enum LongUserPromptPolicy {
    /// Minimum explicit or visually wrapped lines required before folding.
    /// Set to 9 (with 6 lines shown when collapsed) so folding always saves meaningful height.
    public static let minLinesToCollapse: Int = 9
    /// Minimum character length required before folding regardless of line breaks.
    public static let minCharsToCollapse: Int = 360
    /// Approximate narrow-character units per rendered mobile bubble line (~18 CJK or ~36 Latin chars).
    public static let narrowUnitsPerLine: Int = 36
    /// Upper bounds for the collapsed 6-line gradient preview text.
    /// Always exceeds the visible ~6–7 lines even on wide iPad bubbles while keeping
    /// collapsed tokenization, URL detection, and CoreText layout O(1) for huge prompts.
    public static let maxPreviewLines: Int = 10
    public static let maxPreviewChars: Int = 720
    private static let maxPreviewTokenOverflow: Int = 32

    public static func analyze(_ text: String) -> LongUserPromptMeta {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else {
            return LongUserPromptMeta(
                shouldCollapse: false,
                lineCount: 0,
                estimatedVisualLines: 0,
                charCount: 0,
                formattedCharCount: "0",
                stickyTitle: ""
            )
        }

        let normalized: String
        if trimmed.contains("\r") {
            normalized = trimmed
                .replacingOccurrences(of: "\r\n", with: "\n")
                .replacingOccurrences(of: "\r", with: "\n")
        } else {
            normalized = trimmed
        }

        var lineCount = 1
        for byte in normalized.utf8 where byte == 0x0A {
            lineCount += 1
        }
        let charCount = normalized.count

        let estimatedVisualLines: Int
        if lineCount >= minLinesToCollapse || charCount >= minCharsToCollapse {
            estimatedVisualLines = max(lineCount, minLinesToCollapse)
        } else {
            var visual = 0
            var units = 0
            for scalar in normalized.unicodeScalars {
                if scalar.value == 0x0A {
                    visual += units <= 0 ? 1 : max(1, (units + narrowUnitsPerLine - 1) / narrowUnitsPerLine)
                    units = 0
                } else {
                    units += isWideScalar(scalar.value) ? 2 : 1
                }
            }
            visual += units <= 0 ? 1 : max(1, (units + narrowUnitsPerLine - 1) / narrowUnitsPerLine)
            estimatedVisualLines = visual
        }

        let shouldCollapse = lineCount >= minLinesToCollapse
            || estimatedVisualLines >= minLinesToCollapse
            || charCount >= minCharsToCollapse

        let formattedCharCount: String = {
            if charCount >= 1000 {
                let k = Double(charCount) / 1000.0
                return String(format: "%.1fk", locale: Locale(identifier: "en_US_POSIX"), k)
            }
            return "\(charCount)"
        }()

        let stickyTitle = extractStickyTitle(from: normalized)

        return LongUserPromptMeta(
            shouldCollapse: shouldCollapse,
            lineCount: lineCount,
            estimatedVisualLines: estimatedVisualLines,
            charCount: charCount,
            formattedCharCount: formattedCharCount,
            stickyTitle: stickyTitle
        )
    }

    /// Returns a bounded leading prefix of `text` sufficient to fill the 6-line collapsed preview
    /// (plus gradient fade) on both iPhone and iPad, avoiding O(N) tokenization/URL scanning/CoreText
    /// layout on multi-kilobyte prompts while collapsed or collapsing.
    public static func collapsedPreviewText(for text: String) -> String {
        guard !text.isEmpty else { return text }
        var idx = text.startIndex
        let end = text.endIndex
        var charCount = 0
        var newlineCount = 0

        while idx < end {
            let ch = text[idx]
            if ch == "\n" || ch == "\r\n" || ch == "\r" {
                newlineCount += 1
                if newlineCount >= maxPreviewLines {
                    return String(text[..<idx])
                }
            }
            idx = text.index(after: idx)
            charCount += 1
            if charCount >= maxPreviewChars {
                var overflow = 0
                while idx < end && overflow < maxPreviewTokenOverflow {
                    let nextCh = text[idx]
                    if nextCh.isWhitespace || nextCh.isNewline {
                        break
                    }
                    idx = text.index(after: idx)
                    overflow += 1
                }
                return idx < end ? String(text[..<idx]) : text
            }
        }
        return text
    }

    private static func isWideScalar(_ value: UInt32) -> Bool {
        // CJK Unified Ideographs, punctuation, Kana, Hangul, Fullwidth forms, and Emoji planes.
        return value >= 0x2E80
    }

    private static func extractStickyTitle(from normalized: String) -> String {
        var lineStart = normalized.startIndex
        let end = normalized.endIndex
        while lineStart <= end {
            let lineEnd = normalized[lineStart..<end].firstIndex(of: "\n") ?? end
            let raw = normalized[lineStart..<lineEnd]
            var cleaned = raw.trimmingCharacters(in: .whitespacesAndNewlines)
            if !cleaned.isEmpty {
                while let first = cleaned.first, first == "#" || first == "-" || first == "*" || first == ">" || first == " " {
                    cleaned.removeFirst()
                }
                cleaned = cleaned
                    .replacingOccurrences(of: "**", with: "")
                    .replacingOccurrences(of: "__", with: "")
                    .replacingOccurrences(of: "`", with: "")
                    .trimmingCharacters(in: .whitespacesAndNewlines)
                if !cleaned.isEmpty {
                    if cleaned.count > 64 {
                        return String(cleaned.prefix(64)) + "…"
                    }
                    return cleaned
                }
            }
            if lineEnd == end { break }
            lineStart = normalized.index(after: lineEnd)
        }
        return ""
    }
}
