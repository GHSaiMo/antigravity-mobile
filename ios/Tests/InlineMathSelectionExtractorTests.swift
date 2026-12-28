import Foundation

@main
struct InlineMathSelectionExtractorTests {
    static func assertTrue(_ cond: Bool, _ msg: String) {
        if !cond {
            fputs("FAIL: \(msg)\n", stderr)
            exit(1)
        }
    }

    static func assertEqual<T: Equatable>(_ actual: T, _ expected: T, _ msg: String) {
        if actual != expected {
            fputs("FAIL: \(msg)\n  expected: \(expected)\n  actual:   \(actual)\n", stderr)
            exit(1)
        }
    }

    static func main() {
        // 1. Single rendered attachment (U+FFFC) alone restores $...$ instead of empty string
        do {
            let meta = InlineMathCopyMeta(
                formulaOrdinal: 0,
                chunkIndex: 0,
                chunkCount: 1,
                rawSlice: #"\frac{a}{b}"#,
                fullLatex: #"\frac{a}{b}"#,
                isDisplay: false
            )
            let attr = NSAttributedString(string: "\u{FFFC}", attributes: [.mgyInlineMathMeta: meta])
            let extracted = InlineMathSelectionExtractor.extract(from: attr, range: NSRange(location: 0, length: attr.length))
            assertEqual(extracted, #"$\frac{a}{b}$"#, "Single KaTeX attachment must extract LaTeX source")
        }

        // 2. Display-mode embedded formula restores $$\n...\n$$
        do {
            let meta = InlineMathCopyMeta(
                formulaOrdinal: 0,
                chunkIndex: 0,
                chunkCount: 1,
                rawSlice: "E = mc^2",
                fullLatex: "E = mc^2",
                isDisplay: true
            )
            let attr = NSAttributedString(string: "\u{FFFC}", attributes: [.mgyInlineMathMeta: meta])
            let extracted = InlineMathSelectionExtractor.extract(from: attr, range: NSRange(location: 0, length: attr.length))
            assertEqual(extracted, "$$\nE = mc^2\n$$", "Display inline formula must wrap in $$...$$")
        }

        // 3. Multi-chunk split formula: full selection restores exact original without artificial ` {}`
        do {
            let full = #"f(x) = \sum_{i=1}^n \alpha_i x_i + \beta_0"#
            let chunks = MathSymbolProcessor.inlineKaTeXChunks(full, isDisplay: false)
            assertTrue(chunks.count >= 2, "Expected long inline formula to split into multiple chunks")
            for c in chunks {
                assertTrue(!c.rawSlice.hasSuffix(" {}"), "Chunk rawSlice must never include KaTeX spacing `{}`: \(c.rawSlice)")
            }

            let built = NSMutableAttributedString(string: "公式为 ")
            for (idx, chunk) in chunks.enumerated() {
                if idx > 0 {
                    built.append(NSAttributedString(string: "\u{200B}"))
                }
                let meta = InlineMathCopyMeta(
                    formulaOrdinal: 0,
                    chunkIndex: idx,
                    chunkCount: chunks.count,
                    rawSlice: chunk.rawSlice,
                    fullLatex: full,
                    isDisplay: false
                )
                built.append(NSAttributedString(string: "\u{FFFC}", attributes: [.mgyInlineMathMeta: meta]))
            }
            built.append(NSAttributedString(string: " 成立。"))

            let fullSelected = InlineMathSelectionExtractor.extract(from: built, range: NSRange(location: 0, length: built.length))
            assertEqual(fullSelected, "公式为 $\(full)$ 成立。", "Full selection across split chunks must restore exact full LaTeX once")

            // Partial selection covering only the first chunk restores that chunk's clean rawSlice
            let firstChunkStart = ("公式为 " as NSString).length
            let partial = InlineMathSelectionExtractor.extract(from: built, range: NSRange(location: firstChunkStart, length: 1))
            assertEqual(partial, "$\(chunks[0].rawSlice)$", "Partial selection on first chunk must restore rawSlice without `{}`")
        }

        // 4. Fallback Unicode formula split across multiple style runs still deduplicates cleanly
        do {
            let meta = InlineMathCopyMeta(
                formulaOrdinal: 0,
                chunkIndex: 0,
                chunkCount: 1,
                rawSlice: #"\alpha + \beta"#,
                fullLatex: #"\alpha + \beta"#,
                isDisplay: false
            )
            let built = NSMutableAttributedString()
            built.append(NSAttributedString(string: "α ", attributes: [.mgyInlineMathMeta: meta]))
            built.append(NSAttributedString(string: "+ β", attributes: [.mgyInlineMathMeta: meta]))
            let extracted = InlineMathSelectionExtractor.extract(from: built, range: NSRange(location: 0, length: built.length))
            assertEqual(extracted, #"$\alpha + \beta$"#, "Fallback formula split across style runs must not duplicate")
        }

        // 5. Identical formulas in adjacent paragraphs (both formulaOrdinal=0, chunkIndex=0) must NOT deduplicate
        do {
            let meta = InlineMathCopyMeta(
                formulaOrdinal: 0,
                chunkIndex: 0,
                chunkCount: 1,
                rawSlice: "E=mc^2",
                fullLatex: "E=mc^2",
                isDisplay: false
            )
            let built = NSMutableAttributedString()
            built.append(NSAttributedString(string: "\u{FFFC}", attributes: [.mgyInlineMathMeta: meta]))
            built.append(NSAttributedString(string: "\n"))
            built.append(NSAttributedString(string: "\u{FFFC}", attributes: [.mgyInlineMathMeta: meta]))
            let extracted = InlineMathSelectionExtractor.extract(from: built, range: NSRange(location: 0, length: built.length))
            assertEqual(extracted, "$E=mc^2$\n$E=mc^2$", "Adjacent paragraphs with identical formulaOrdinal=0 must remain distinct")
        }

        // 6. Non-math file icon attachments (U+FFFC without meta) and list marker tabs are still stripped cleanly
        do {
            let meta = InlineMathCopyMeta(
                formulaOrdinal: 0,
                chunkIndex: 0,
                chunkCount: 1,
                rawSlice: "x^2",
                fullLatex: "x^2",
                isDisplay: false
            )
            let built = NSMutableAttributedString()
            built.append(NSAttributedString(string: "•\t\u{2060}文件 "))
            built.append(NSAttributedString(string: "\u{FFFC}\u{2060}\u{2009}\u{2060}demo.md 含 "))
            built.append(NSAttributedString(string: "\u{FFFC}", attributes: [.mgyInlineMathMeta: meta]))
            let extracted = InlineMathSelectionExtractor.extract(from: built, range: NSRange(location: 0, length: built.length))
            assertEqual(extracted, "• 文件 demo.md 含 $x^2$", "File icon attachment must stay stripped while math attachment restores LaTeX")
        }

        print("✅ InlineMathSelectionExtractorTests passed all assertions.")
    }
}
