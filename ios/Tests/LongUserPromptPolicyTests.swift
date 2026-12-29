// Run with:
// swiftc ios/Multigravity/Models/LongUserPromptPolicy.swift ios/Tests/LongUserPromptPolicyTests.swift -o /tmp/long-user-prompt-policy-tests && /tmp/long-user-prompt-policy-tests && rm -f /tmp/long-user-prompt-policy-tests

import Foundation

private func assertEqual<T: Equatable>(_ actual: T, _ expected: T, _ message: String, line: UInt = #line) {
    if actual != expected {
        fputs("FAIL (line \(line)): \(message)\n  actual:   \(actual)\n  expected: \(expected)\n", stderr)
        exit(1)
    }
}

private func assertTrue(_ cond: Bool, _ message: String, line: UInt = #line) {
    if !cond {
        fputs("FAIL (line \(line)): \(message)\n", stderr)
        exit(1)
    }
}

private func assertFalse(_ cond: Bool, _ message: String, line: UInt = #line) {
    if cond {
        fputs("FAIL (line \(line)): \(message)\n", stderr)
        exit(1)
    }
}

@main
enum LongUserPromptPolicyTests {
    static func main() {
        testEmptyAndShortPromptsDoNotCollapse()
        testEightShortLinesDoNotCollapse()
        testNineExplicitLinesCollapse()
        testWrappedSingleParagraphCollapses()
        testLongAsciiPromptCollapsesAndFormatsCompactCount()
        testStickyTitleStripsMarkdownChrome()
        testCRLFNormalization()
        testCollapsedPreviewBoundsLinesAndChars()
        print("LongUserPromptPolicyTests passed")
    }

    static func testEmptyAndShortPromptsDoNotCollapse() {
        let empty = LongUserPromptPolicy.analyze("   \n\n  ")
        assertFalse(empty.shouldCollapse, "empty prompt must not collapse")
        assertEqual(empty.lineCount, 0, "empty lineCount")
        assertEqual(empty.charCount, 0, "empty charCount")

        let short = LongUserPromptPolicy.analyze("帮我看一下这个 PR 怎么改更稳妥？")
        assertFalse(short.shouldCollapse, "short prompt must not collapse")
        assertEqual(short.lineCount, 1, "short lineCount")
        assertEqual(short.formattedCharCount, "\(short.charCount)", "under 1000 uses exact count")
    }

    static func testEightShortLinesDoNotCollapse() {
        let text = (1...8).map { "item \($0)" }.joined(separator: "\n")
        let meta = LongUserPromptPolicy.analyze(text)
        assertFalse(meta.shouldCollapse, "8 short lines should stay expanded to avoid awkward 1-2 line fold")
        assertEqual(meta.lineCount, 8, "explicit line count")
        assertEqual(meta.estimatedVisualLines, 8, "visual line count")
    }

    static func testNineExplicitLinesCollapse() {
        let text = (1...9).map { "step \($0)" }.joined(separator: "\n")
        let meta = LongUserPromptPolicy.analyze(text)
        assertTrue(meta.shouldCollapse, "9 explicit lines must collapse")
        assertEqual(meta.lineCount, 9, "line count 9")
    }

    static func testWrappedSingleParagraphCollapses() {
        // 165 CJK chars -> 330 narrow units -> ceil(330/36) = 10 visual lines >= 9
        let cjk = String(repeating: "这是一段很长的中文需求描述文本", count: 11)
        let meta = LongUserPromptPolicy.analyze(cjk)
        assertTrue(meta.shouldCollapse, "long wrapped CJK paragraph must collapse even without newlines")
        assertEqual(meta.lineCount, 1, "single line explicit count")
        assertTrue(meta.estimatedVisualLines >= 9, "visual line estimate should be >= 9")
    }

    static func testLongAsciiPromptCollapsesAndFormatsCompactCount() {
        let text = String(repeating: "fix(ios): prevent mid-batch KaTeX WebView resize clipping.\n", count: 30)
        let meta = LongUserPromptPolicy.analyze(text)
        assertTrue(meta.shouldCollapse, "30-line ASCII prompt must collapse")
        assertEqual(meta.lineCount, 30, "30 lines")
        assertTrue(meta.charCount >= 1700, "char count over 1700")
        assertEqual(meta.formattedCharCount, "1.8k", "compact k formatting uses ASCII dot")
    }

    static func testStickyTitleStripsMarkdownChrome() {
        let text = """
        # 🔍 **GitHub PR** `自动只读审阅指令`

        ## 基本信息
        - item 1
        - item 2
        - item 3
        - item 4
        - item 5
        - item 6
        - item 7
        """
        let meta = LongUserPromptPolicy.analyze(text)
        assertTrue(meta.shouldCollapse, "structured prompt should collapse")
        assertEqual(meta.stickyTitle, "🔍 GitHub PR 自动只读审阅指令", "should strip leading # and inline **/` markers")
    }

    static func testCRLFNormalization() {
        let text = (1...10).map { "line \($0)" }.joined(separator: "\r\n")
        let meta = LongUserPromptPolicy.analyze(text)
        assertTrue(meta.shouldCollapse, "CRLF lines should be counted accurately")
        assertEqual(meta.lineCount, 10, "CRLF normalized to 10 lines")
    }

    static func testCollapsedPreviewBoundsLinesAndChars() {
        let shortText = "line 1\nline 2\nline 3"
        assertEqual(LongUserPromptPolicy.collapsedPreviewText(for: shortText), shortText, "short text returned unchanged")

        let manyLines = (1...200).map { "Line \($0): review instruction" }.joined(separator: "\n")
        let linePreview = LongUserPromptPolicy.collapsedPreviewText(for: manyLines)
        let previewLines = linePreview.components(separatedBy: "\n")
        assertEqual(previewLines.count, LongUserPromptPolicy.maxPreviewLines, "preview stops at maxPreviewLines")
        assertEqual(previewLines.first, "Line 1: review instruction", "preview preserves opening line")
        assertEqual(previewLines.last, "Line 10: review instruction", "preview preserves 10th line intact")

        let giantParagraph = String(repeating: "word1234 ", count: 500)
        let charPreview = LongUserPromptPolicy.collapsedPreviewText(for: giantParagraph)
        assertTrue(charPreview.count >= LongUserPromptPolicy.maxPreviewChars, "char preview fills wide bubble")
        assertTrue(charPreview.count <= LongUserPromptPolicy.maxPreviewChars + 32, "char preview stays O(1) bounded")
        assertTrue(charPreview.count < giantParagraph.count, "giant paragraph is truncated for collapsed layout")
    }
}
