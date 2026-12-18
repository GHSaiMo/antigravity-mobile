// From the repo root:
// swiftc ios/Multigravity/Models/ConversationSearchMatcher.swift ios/Tests/ConversationSearchTests.swift -o /tmp/conversation-search-tests && /tmp/conversation-search-tests

import Foundation

@main
enum ConversationSearchTests {
    static func main() {
        testParseTerms()
        testSingleAndMultiTermSearch()
        testCrossFieldMultiTermMatch()
        testUnloadedOutlineTurnAndHasUnloadedFlag()
        testLongTextAndHugeOutputSnippetBounds()
        testUnicodeEmojiAndOverlappingHighlights()
        testHitCountSingleMultiAndCap()
        print("ConversationSearchTests passed")
    }

    private static func testParseTerms() {
        precondition(ConversationSearchMatcher.parseTerms(from: "   \n\t ").isEmpty)
        precondition(ConversationSearchMatcher.parseTerms(from: "HTTP 429 http").count == 2)
        precondition(ConversationSearchMatcher.parseTerms(from: "  foo   bar\nFOO ") == ["foo", "bar"])
    }

    private static func testSingleAndMultiTermSearch() {
        let docs = [
            ConversationSearchDocument(
                id: "t1-m1",
                turnIndex: 1,
                turnId: "turn-1",
                messageId: "m1",
                fields: [
                    ConversationSearchField(source: .user, text: "Please fix the HTTP 429 rate limit error in Save & Test")
                ]
            ),
            ConversationSearchDocument(
                id: "t1-m2",
                turnIndex: 1,
                turnId: "turn-1",
                messageId: "m2",
                fields: [
                    ConversationSearchField(source: .agent, text: "Investigated the upstream response body."),
                    ConversationSearchField(source: .tool, text: "rg HTTP_429 internal/proxy/ls_model_response.go")
                ]
            ),
            ConversationSearchDocument(
                id: "t2-m3",
                turnIndex: 2,
                turnId: "turn-2",
                messageId: "m3",
                fields: [
                    ConversationSearchField(source: .thinking, text: "Need to format HTTP 429 JSON cleanly for mobile users")
                ]
            )
        ]

        let single = ConversationSearchMatcher.search(query: "429", documents: docs)
        precondition(single.hits.count == 3)
        precondition(single.matchedTurnCount == 2)
        precondition(single.hits[0].source == .user && single.hits[0].messageId == "m1")
        precondition(single.hits[1].source == .tool && single.hits[1].messageId == "m2")
        precondition(single.hits[2].source == .thinking && single.hits[2].messageId == "m3")

        let multi = ConversationSearchMatcher.search(query: "http 429 json", documents: docs)
        precondition(multi.hits.count == 1)
        precondition(multi.hits[0].messageId == "m3")
        precondition(multi.hits[0].highlights.count == 3)
    }

    private static func testCrossFieldMultiTermMatch() {
        let docs = [
            ConversationSearchDocument(
                id: "t3-m4",
                turnIndex: 3,
                turnId: "turn-3",
                messageId: "m4",
                fields: [
                    ConversationSearchField(source: .agent, text: "Updated the permission fallback logic."),
                    ConversationSearchField(source: .artifact, text: "walkthrough.md /tmp/report.md")
                ]
            )
        ]

        let cross = ConversationSearchMatcher.search(query: "fallback walkthrough.md", documents: docs)
        precondition(cross.hits.count == 1)
        precondition(cross.hits[0].messageId == "m4")
        precondition(cross.hits[0].source == .agent)

        let miss = ConversationSearchMatcher.search(query: "fallback nonexistent", documents: docs)
        precondition(miss.hits.isEmpty)
    }

    private static func testUnloadedOutlineTurnAndHasUnloadedFlag() {
        let docs = [
            ConversationSearchDocument(
                id: "turn-1-outline",
                turnIndex: 1,
                turnId: "turn-1",
                messageId: nil,
                fields: [
                    ConversationSearchField(source: .outline, text: "排查 Android KaTeX 公式渲染问题")
                ]
            )
        ]

        let result = ConversationSearchMatcher.search(query: "katex", documents: docs, hasUnloadedTurns: true)
        precondition(result.hasUnloadedTurns)
        precondition(result.hits.count == 1)
        precondition(result.hits[0].messageId == nil)
        precondition(result.hits[0].source == .outline)
        precondition(result.hits[0].highlights.count == 1)
    }

    private static func testLongTextAndHugeOutputSnippetBounds() {
        let hugePrefix = String(repeating: "log line normal output\n", count: 4000)
        let hugeSuffix = String(repeating: " trailing output line\n", count: 4000)
        let raw = hugePrefix + "CRITICAL_NEEDLE_TOKEN_98765 happened here" + hugeSuffix

        let snippet = ConversationSearchMatcher.buildSnippet(in: raw, terms: ["critical_needle_token_98765"], maxLength: 120)
        precondition(snippet != nil)
        let s = snippet!
        precondition(s.text.hasPrefix("…"))
        precondition(s.text.hasSuffix("…"))
        precondition(s.text.count <= 122)
        precondition(s.text.contains("CRITICAL_NEEDLE_TOKEN_98765"))
        precondition(s.highlights.count == 1)
        let r = s.highlights[0]
        let lower = s.text.index(s.text.startIndex, offsetBy: r.start)
        let upper = s.text.index(s.text.startIndex, offsetBy: r.end)
        precondition(String(s.text[lower..<upper]) == "CRITICAL_NEEDLE_TOKEN_98765")
    }

    private static func testUnicodeEmojiAndOverlappingHighlights() {
        let text = "🚀 测试报错 error_code 与 error 在同一行里的非重叠高亮 ✅"
        let ranges = ConversationSearchMatcher.findHighlightRanges(in: text, terms: ["error", "error_code"])
        precondition(ranges.count == 2)
        // Longest match ("error_code") must win at the first start offset without overlapping "error".
        let r0 = ranges[0]
        let r1 = ranges[1]
        precondition(r0.end <= r1.start)
        let s0 = String(text[text.index(text.startIndex, offsetBy: r0.start)..<text.index(text.startIndex, offsetBy: r0.end)])
        let s1 = String(text[text.index(text.startIndex, offsetBy: r1.start)..<text.index(text.startIndex, offsetBy: r1.end)])
        precondition(s0 == "error_code")
        precondition(s1 == "error")
    }

    private static func testHitCountSingleMultiAndCap() {
        let repeated = Array(repeating: "alpha beta", count: 4).joined(separator: " ") + " alpha"
        let single = ConversationSearchMatcher.buildSnippet(in: repeated, terms: ["alpha"])
        precondition(single?.hitCount == 5)

        let multi = ConversationSearchMatcher.buildSnippet(in: repeated, terms: ["alpha", "beta"])
        precondition(multi?.hitCount == 4)

        let giant = String(repeating: "a ", count: 500)
        let capped = ConversationSearchMatcher.buildSnippet(in: giant, terms: ["a"])
        precondition(capped?.hitCount == 99)
    }
}
