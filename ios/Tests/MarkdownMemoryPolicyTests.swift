// From the repo root:
// swiftc -parse-as-library ios/Multigravity/Views/MarkdownMemoryPolicy.swift ios/Tests/MarkdownMemoryPolicyTests.swift -o /tmp/markdown-memory-policy-tests && /tmp/markdown-memory-policy-tests

import Foundation

@main
enum MarkdownMemoryPolicyTests {
    static func main() {
        // 1. Line counting
        precondition(MarkdownMemoryPolicy.lineCount(in: "") == 0)
        precondition(MarkdownMemoryPolicy.lineCount(in: "single line") == 1)
        precondition(MarkdownMemoryPolicy.lineCount(in: "a\nb\nc") == 3)
        precondition(MarkdownMemoryPolicy.lineCount(in: String(repeating: "line\n", count: 24)) == 25)

        // 2. Tiled code block routing: short blocks stay SwiftUI Text, tall blocks use tiled UITextView,
        //    and share export ALWAYS stays pure SwiftUI Text for ImageRenderer fidelity.
        let shortCode = (1...24).map { "let x\($0) = \($0)" }.joined(separator: "\n")
        let tallCode = (1...25).map { "let x\($0) = \($0)" }.joined(separator: "\n")
        precondition(!MarkdownMemoryPolicy.shouldUseTiledCodeView(code: shortCode, isShareExport: false))
        precondition(MarkdownMemoryPolicy.shouldUseTiledCodeView(code: tallCode, isShareExport: false))
        precondition(!MarkdownMemoryPolicy.shouldUseTiledCodeView(code: tallCode, isShareExport: true))

        // 3. Large table fast path & tiled grid backdrop
        precondition(!MarkdownMemoryPolicy.shouldUseLargeTableFastPath(rowCount: 24, isShareExport: false))
        precondition(MarkdownMemoryPolicy.shouldUseLargeTableFastPath(rowCount: 25, isShareExport: false))
        precondition(!MarkdownMemoryPolicy.shouldUseLargeTableFastPath(rowCount: 80, isShareExport: true))
        precondition(MarkdownMemoryPolicy.shouldUseTiledTableGridBackdrop(isShareExport: false))
        precondition(!MarkdownMemoryPolicy.shouldUseTiledTableGridBackdrop(isShareExport: true))

        // 4. Complex math detection for table cell fast path
        precondition(!MarkdownMemoryPolicy.mayContainComplexMath("plain `code_1` and **bold**"))
        precondition(MarkdownMemoryPolicy.mayContainComplexMath("Formula: $\\sum_{k=1}^{n} k$"))
        precondition(MarkdownMemoryPolicy.mayContainComplexMath(#"Display \[x^2\]"#))
        precondition(MarkdownMemoryPolicy.mayContainComplexMath(#"Inline \(a+b\)"#))
        precondition(MarkdownMemoryPolicy.mayContainComplexMath(#"\begin{matrix}1\end{matrix}"#))

        // 5. Selectable render cache size guard
        precondition(!MarkdownMemoryPolicy.shouldCacheSelectableEntry(utf16Length: 0))
        precondition(MarkdownMemoryPolicy.shouldCacheSelectableEntry(utf16Length: 10_000))
        precondition(!MarkdownMemoryPolicy.shouldCacheSelectableEntry(utf16Length: 10_001))

        // 6. Coalesced list chunking preserves exact element coverage and order
        precondition(MarkdownMemoryPolicy.chunkRanges(totalItems: 0).isEmpty)
        precondition(MarkdownMemoryPolicy.chunkRanges(totalItems: 16) == [0..<16])
        let fortyFive = MarkdownMemoryPolicy.chunkRanges(totalItems: 45)
        precondition(fortyFive == [0..<16, 16..<32, 32..<45])
        let reconstructed = fortyFive.flatMap { Array($0) }
        precondition(reconstructed == Array(0..<45))

        print("MarkdownMemoryPolicyTests passed")
    }
}
