import Foundation

/// Pure memory-governance and rendering-tier policy for iOS Markdown views.
/// Kept free of UIKit/SwiftUI imports so it can be unit-tested directly via `swiftc`.
enum MarkdownMemoryPolicy {
    /// Code blocks taller than this threshold use UIKit's tiled text layer (`UITextView` / `_UITextTiledLayer`)
    /// so offscreen code blocks inside long chat bubbles allocate zero CoreAnimation backing surfaces.
    static let tiledCodeBlockMinLines = 24

    /// Tables exceeding this data-row count switch to the lightweight non-TextRenderer fast path
    /// (still preserving full KaTeX support for cells containing math delimiters).
    static let largeTableRowThreshold = 24

    /// Maximum list items merged into a single contiguous `InlineSelectableUITextView`.
    /// Ordinary replies stay in one unified selectable view while 40+ item formula bursts chunk cleanly.
    static let coalescedListChunkSize = 16

    /// Approximate UTF-16 character budget per coalesced `InlineSelectableUITextView` run.
    static let coalescedRunMaxChars = 3_600

    /// Maximum UTF-16 length allowed into `InlineSelectableRenderCache`.
    static let selectableRenderCacheMaxLength = 10_000
    static let selectableRenderCacheMaxEntries = 160
    static let selectableRenderCacheTotalCostBytes = 8 * 1024 * 1024
    static let selectableHeightCacheMaxEntries = 400

    static func lineCount(in code: String) -> Int {
        guard !code.isEmpty else { return 0 }
        var lines = 1
        for byte in code.utf8 where byte == 0x0A {
            lines += 1
        }
        return lines
    }

    static func shouldUseTiledCodeView(code: String, isShareExport: Bool) -> Bool {
        guard !isShareExport else { return false }
        return lineCount(in: code) > tiledCodeBlockMinLines
    }

    static func shouldUseLargeTableFastPath(rowCount: Int, isShareExport: Bool) -> Bool {
        guard !isShareExport else { return false }
        return rowCount > largeTableRowThreshold
    }

    static func shouldUseTiledTableGridBackdrop(isShareExport: Bool) -> Bool {
        !isShareExport
    }

    static func mayContainComplexMath(_ text: String) -> Bool {
        text.contains("$")
            || text.contains("\\[")
            || text.contains("\\(")
            || text.contains("\\begin{")
    }

    static func shouldCacheSelectableEntry(utf16Length: Int) -> Bool {
        utf16Length > 0 && utf16Length <= selectableRenderCacheMaxLength
    }

    static func chunkRanges(totalItems: Int, maxChunkSize: Int = coalescedListChunkSize) -> [Range<Int>] {
        guard totalItems > 0 else { return [] }
        let step = max(1, maxChunkSize)
        if totalItems <= step {
            return [0..<totalItems]
        }
        var ranges: [Range<Int>] = []
        ranges.reserveCapacity((totalItems + step - 1) / step)
        var start = 0
        while start < totalItems {
            let end = min(start + step, totalItems)
            ranges.append(start..<end)
            start = end
        }
        return ranges
    }
}
