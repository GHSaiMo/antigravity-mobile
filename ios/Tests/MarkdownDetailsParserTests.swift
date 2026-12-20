// Run with:
// swiftc ios/Multigravity/Services/MarkdownDetailsScanner.swift ios/Tests/MarkdownDetailsParserTests.swift -o /tmp/markdown-details-parser-tests && /tmp/markdown-details-parser-tests && rm -f /tmp/markdown-details-parser-tests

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

private func assertNil<T>(_ value: T?, _ message: String, line: UInt = #line) {
    if value != nil {
        fputs("FAIL (line \(line)): \(message)\n  actual: \(String(describing: value))\n", stderr)
        exit(1)
    }
}

@main
enum MarkdownDetailsParserTests {
    static func main() {
        testDefaultCollapsedBlock()
        testOpenAttributeVariants()
        testNestedDetailsAndSummaryIsolation()
        testMissingAndEmptySummary()
        testCodeBlockAndInlineCodeProtection()
        testLookalikeAndSelfClosingRejection()
        testSingleLineAndTrailingText()
        testStreamingUnclosedAndRewind()
        testDepthDeltaAndStubHelpers()
        print("MarkdownDetailsParserTests passed")
    }

    static func testDefaultCollapsedBlock() {
        let lines = [
            "<details>",
            "<summary>点击查看排查日志</summary>",
            "",
            "- 第一步：检查日志",
            "- 第二步：验证结果",
            "</details>",
            "",
            "外部正文"
        ]
        guard let parsed = MarkdownDetailsScanner.parseBlock(lines: lines, startIndex: 0, allowUnclosed: false) else {
            assertTrue(false, "should parse basic <details> block")
            return
        }
        assertEqual(parsed.summary, "点击查看排查日志", "summary extracted")
        assertEqual(parsed.content, "- 第一步：检查日志\n- 第二步：验证结果", "body extracted cleanly")
        assertFalse(parsed.isOpen, "default <details> must be collapsed")
        assertTrue(parsed.isClosed, "matched </details> must be closed")
        assertEqual(parsed.endLineIndex, 5, "endLineIndex points to </details> line")
        assertEqual(parsed.trailingTextAfterClose, "", "no trailing text")
    }

    static func testOpenAttributeVariants() {
        assertTrue(MarkdownDetailsScanner.hasOpenAttribute(in: " open"), "bare open")
        assertTrue(MarkdownDetailsScanner.hasOpenAttribute(in: " OPEN"), "uppercase OPEN")
        assertTrue(MarkdownDetailsScanner.hasOpenAttribute(in: #" class="box" open"#), "open after class")
        assertTrue(MarkdownDetailsScanner.hasOpenAttribute(in: #" open="""#), "open empty string")
        assertTrue(MarkdownDetailsScanner.hasOpenAttribute(in: #" open="open""#), "open=open")
        assertTrue(MarkdownDetailsScanner.hasOpenAttribute(in: #" open='true'"#), "open='true'")
        assertFalse(MarkdownDetailsScanner.hasOpenAttribute(in: #" open="false""#), "open=false")
        assertFalse(MarkdownDetailsScanner.hasOpenAttribute(in: #" open="0""#), "open=0")
        assertFalse(MarkdownDetailsScanner.hasOpenAttribute(in: #" class="open""#), "class=open must not trigger open")
        assertFalse(MarkdownDetailsScanner.hasOpenAttribute(in: #" data-open="true""#), "data-open must not trigger open")
        assertFalse(MarkdownDetailsScanner.hasOpenAttribute(in: ""), "empty attributes")

        let multiLineOpen = [
            "<details",
            "  class=\"note\"",
            "  open>",
            "<summary>默认展开</summary>",
            "正文",
            "</details>"
        ]
        guard let parsed = MarkdownDetailsScanner.parseBlock(lines: multiLineOpen, startIndex: 0, allowUnclosed: false) else {
            assertTrue(false, "should parse multiline <details open> tag")
            return
        }
        assertTrue(parsed.isOpen, "multiline open tag must be open")
        assertEqual(parsed.summary, "默认展开", "multiline open summary")
        assertEqual(parsed.content, "正文", "multiline open body")
    }

    static func testNestedDetailsAndSummaryIsolation() {
        let nested = [
            "<details>",
            "<summary>外层标题</summary>",
            "",
            "外层前文",
            "",
            "<details open>",
            "<summary>内层标题</summary>",
            "内层正文",
            "</details>",
            "",
            "外层尾文",
            "</details>"
        ]
        guard let outer = MarkdownDetailsScanner.parseBlock(lines: nested, startIndex: 0, allowUnclosed: false) else {
            assertTrue(false, "should parse nested <details>")
            return
        }
        assertEqual(outer.summary, "外层标题", "outer summary")
        assertFalse(outer.isOpen, "outer collapsed")
        assertEqual(outer.endLineIndex, 11, "outer matches outermost </details>")
        assertTrue(outer.content.contains("<details open>"), "inner details preserved inside outer content")
        assertTrue(outer.content.contains("外层尾文"), "outer tail preserved")

        let innerLines = outer.content.components(separatedBy: "\n")
        guard let innerStart = innerLines.firstIndex(where: { MarkdownDetailsScanner.isDetailsTagStart($0.trimmingCharacters(in: .whitespaces)) }),
              let inner = MarkdownDetailsScanner.parseBlock(lines: innerLines, startIndex: innerStart, allowUnclosed: false) else {
            assertTrue(false, "inner details should parse recursively")
            return
        }
        assertTrue(inner.isOpen, "inner details has open attribute")
        assertEqual(inner.summary, "内层标题", "inner summary")
        assertEqual(inner.content, "内层正文", "inner content")

        // Outer without <summary> MUST NOT steal nested <details>'s <summary>
        let outerNoSummary = [
            "<details>",
            "外层无标题正文",
            "",
            "<details>",
            "<summary>内层自己的标题</summary>",
            "内层内容",
            "</details>",
            "</details>"
        ]
        guard let parsedNoSum = MarkdownDetailsScanner.parseBlock(lines: outerNoSummary, startIndex: 0, allowUnclosed: false) else {
            assertTrue(false, "should parse outer without summary")
            return
        }
        assertEqual(parsedNoSum.summary, "", "outer without summary must remain empty, not steal inner summary")
        assertTrue(parsedNoSum.content.contains("<summary>内层自己的标题</summary>"), "inner summary kept intact")
    }

    static func testMissingAndEmptySummary() {
        let noSummary = [
            "<details>",
            "直接写内容",
            "</details>"
        ]
        guard let p1 = MarkdownDetailsScanner.parseBlock(lines: noSummary, startIndex: 0, allowUnclosed: false) else {
            assertTrue(false, "should parse details without summary")
            return
        }
        assertEqual(p1.summary, "", "missing summary yields empty string for localized fallback")
        assertEqual(p1.content, "直接写内容", "body kept intact")

        let emptySummary = [
            "<details>",
            "<summary>   </summary>",
            "内容",
            "</details>"
        ]
        guard let p2 = MarkdownDetailsScanner.parseBlock(lines: emptySummary, startIndex: 0, allowUnclosed: false) else {
            assertTrue(false, "should parse details with whitespace summary")
            return
        }
        assertEqual(p2.summary, "", "blank summary normalizes to empty string")
        assertEqual(p2.content, "内容", "body kept intact")

        let multilineSummaryWithCode = [
            "<details>",
            "<summary>",
            "  关于 `</summary>` 的说明",
            "  第二行标题",
            "</summary>",
            "正文",
            "</details>"
        ]
        guard let p3 = MarkdownDetailsScanner.parseBlock(lines: multilineSummaryWithCode, startIndex: 0, allowUnclosed: false) else {
            assertTrue(false, "should parse multiline summary containing inline code </summary>")
            return
        }
        assertEqual(p3.summary, "关于 `</summary>` 的说明 第二行标题", "inline code </summary> must not prematurely terminate summary")
        assertEqual(p3.content, "正文", "body extracted after real </summary>")
    }

    static func testCodeBlockAndInlineCodeProtection() {
        let withUnbalancedFence = [
            "<details>",
            "<summary>HTML 示例</summary>",
            "",
            "```html",
            "</details>",
            "<details>",
            "```",
            "",
            "~~~html",
            "</details>",
            "~~~",
            "",
            "行内示例 `</details>` 与 `<details>` 也不影响配对。",
            "</details>"
        ]
        guard let parsed = MarkdownDetailsScanner.parseBlock(lines: withUnbalancedFence, startIndex: 0, allowUnclosed: false) else {
            assertTrue(false, "fenced code and inline code tags must not break matching")
            return
        }
        assertEqual(parsed.endLineIndex, withUnbalancedFence.count - 1, "must close only at the real outer </details>")
        assertTrue(parsed.content.contains("```html\n</details>\n<details>\n```"), "backtick fence preserved")
        assertTrue(parsed.content.contains("~~~html\n</details>\n~~~"), "tilde fence preserved")
        assertTrue(parsed.content.contains("行内示例 `</details>`"), "inline code preserved")
    }

    static func testLookalikeAndSelfClosingRejection() {
        assertFalse(MarkdownDetailsScanner.isDetailsTagStart("<details-menu>"), "lookalike tag rejected")
        assertFalse(MarkdownDetailsScanner.isDetailsTagStart("<detailsView>"), "camelCase lookalike rejected")
        assertFalse(MarkdownDetailsScanner.isDetailsTagStart("<details/>"), "self-closing rejected")
        assertFalse(MarkdownDetailsScanner.isDetailsTagStart("<details open />"), "self-closing with attr rejected")
        assertTrue(MarkdownDetailsScanner.isDetailsTagStart("<details>"), "plain <details> accepted")
        assertTrue(MarkdownDetailsScanner.isDetailsTagStart("<DETAILS open>"), "uppercase <DETAILS open> accepted")

        let lookalikeLines = ["<details-menu>", "item", "</details>"]
        assertNil(MarkdownDetailsScanner.parseBlock(lines: lookalikeLines, startIndex: 0, allowUnclosed: true), "lookalike must not parse")
    }

    static func testSingleLineAndTrailingText() {
        let singleLine = ["<details><summary>单行</summary> 内容 </details>"]
        guard let p1 = MarkdownDetailsScanner.parseBlock(lines: singleLine, startIndex: 0, allowUnclosed: false) else {
            assertTrue(false, "single-line details should parse")
            return
        }
        assertEqual(p1.summary, "单行", "single-line summary")
        assertEqual(p1.content, "内容", "single-line content trimmed")
        assertEqual(p1.endLineIndex, 0, "single-line ends on line 0")
        assertEqual(p1.trailingTextAfterClose, "", "no trailing text")

        let adjacent = ["<details><summary>A</summary>1</details><details open><summary>B</summary>2</details>"]
        guard let first = MarkdownDetailsScanner.parseBlock(lines: adjacent, startIndex: 0, allowUnclosed: false) else {
            assertTrue(false, "first adjacent details should parse")
            return
        }
        assertEqual(first.summary, "A", "first summary")
        assertEqual(first.content, "1", "first content")
        assertEqual(first.trailingTextAfterClose, "<details open><summary>B</summary>2</details>", "second details preserved as trailing")

        guard let second = MarkdownDetailsScanner.parseBlock(lines: [first.trailingTextAfterClose], startIndex: 0, allowUnclosed: false) else {
            assertTrue(false, "second adjacent details should parse")
            return
        }
        assertTrue(second.isOpen, "second is open")
        assertEqual(second.summary, "B", "second summary")
        assertEqual(second.content, "2", "second content")
    }

    static func testStreamingUnclosedAndRewind() {
        let unclosed = [
            "<details>",
            "<summary>日志</summary>",
            "",
            "正在流式输出..."
        ]
        // Non-streaming (finalized): MUST return nil so caller rewinds without swallowing subsequent content
        assertNil(
            MarkdownDetailsScanner.parseBlock(lines: unclosed, startIndex: 0, allowUnclosed: false),
            "finalized unclosed <details> must rewind"
        )

        // Streaming: emits live unclosed details block
        guard let live = MarkdownDetailsScanner.parseBlock(lines: unclosed, startIndex: 0, allowUnclosed: true) else {
            assertTrue(false, "streaming unclosed <details> should parse as live block")
            return
        }
        assertFalse(live.isClosed, "streaming unclosed has isClosed == false")
        assertFalse(live.isOpen, "default collapsed during streaming")
        assertEqual(live.summary, "日志", "summary extracted during streaming")
        assertEqual(live.content, "正在流式输出...", "content streamed cleanly")

        // Streaming mid-summary (unclosed <summary>)
        let midSummary = [
            "<details>",
            "<summary>正在生成标"
        ]
        guard let liveMid = MarkdownDetailsScanner.parseBlock(lines: midSummary, startIndex: 0, allowUnclosed: true) else {
            assertTrue(false, "streaming unclosed summary should parse")
            return
        }
        assertEqual(liveMid.summary, "正在生成标", "partial summary extracted cleanly without leaking <summary>")
        assertEqual(liveMid.content, "", "no body yet")

        // Streaming mid-tag (`<details` without `>` yet) must return nil
        assertNil(
            MarkdownDetailsScanner.parseBlock(lines: ["<details"], startIndex: 0, allowUnclosed: true),
            "incomplete <details without > must not produce a block yet"
        )
    }

    static func testDepthDeltaAndStubHelpers() {
        assertEqual(MarkdownDetailsScanner.detailsDepthDelta(in: "<details>"), 1, "open +1")
        assertEqual(MarkdownDetailsScanner.detailsDepthDelta(in: "</details>"), -1, "close -1")
        assertEqual(MarkdownDetailsScanner.detailsDepthDelta(in: "<details><summary>A</summary>B</details>"), 0, "balanced 0")
        assertEqual(MarkdownDetailsScanner.detailsDepthDelta(in: "mention `<details>` in code"), 0, "inline code ignored")
        assertEqual(MarkdownDetailsScanner.detailsDepthDelta(in: "<details-menu>"), 0, "lookalike ignored")
        assertEqual(MarkdownDetailsScanner.detailsDepthDelta(in: "<details />"), 0, "self-closing ignored")

        assertTrue(MarkdownDetailsScanner.isIncompleteDetailsOrSummaryTagStub("<details"), "stub <details")
        assertTrue(MarkdownDetailsScanner.isIncompleteDetailsOrSummaryTagStub("</detai"), "stub </detai")
        assertTrue(MarkdownDetailsScanner.isIncompleteDetailsOrSummaryTagStub("<summary"), "stub <summary")
        assertTrue(MarkdownDetailsScanner.isIncompleteDetailsOrSummaryTagStub("</sum"), "stub </sum")
        assertFalse(MarkdownDetailsScanner.isIncompleteDetailsOrSummaryTagStub("<details>"), "complete tag is not stub")
        assertFalse(MarkdownDetailsScanner.isIncompleteDetailsOrSummaryTagStub("</details>"), "complete close tag is not stub")
        assertFalse(MarkdownDetailsScanner.isIncompleteDetailsOrSummaryTagStub("<div"), "unrelated tag is not stub")
    }
}
