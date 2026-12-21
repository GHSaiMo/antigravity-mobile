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

        let normalized = trimmed
            .replacingOccurrences(of: "\r\n", with: "\n")
            .replacingOccurrences(of: "\r", with: "\n")
        let lines = normalized.components(separatedBy: "\n")
        let lineCount = max(1, lines.count)
        let charCount = normalized.count

        var estimatedVisualLines = 0
        for line in lines {
            var units = 0
            for scalar in line.unicodeScalars {
                units += isWideScalar(scalar.value) ? 2 : 1
            }
            if units <= 0 {
                estimatedVisualLines += 1
            } else {
                estimatedVisualLines += max(1, (units + narrowUnitsPerLine - 1) / narrowUnitsPerLine)
            }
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

        let stickyTitle = extractStickyTitle(from: lines)

        return LongUserPromptMeta(
            shouldCollapse: shouldCollapse,
            lineCount: lineCount,
            estimatedVisualLines: estimatedVisualLines,
            charCount: charCount,
            formattedCharCount: formattedCharCount,
            stickyTitle: stickyTitle
        )
    }

    private static func isWideScalar(_ value: UInt32) -> Bool {
        // CJK Unified Ideographs, punctuation, Kana, Hangul, Fullwidth forms, and Emoji planes.
        return value >= 0x2E80
    }

    private static func extractStickyTitle(from lines: [String]) -> String {
        for raw in lines {
            var cleaned = raw.trimmingCharacters(in: .whitespacesAndNewlines)
            if cleaned.isEmpty { continue }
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
        return ""
    }
}
