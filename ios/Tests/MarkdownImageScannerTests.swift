// Run with:
// swiftc ios/Multigravity/Services/MarkdownImageScanner.swift ios/Tests/MarkdownImageScannerTests.swift -o /tmp/markdown-image-scanner-tests && /tmp/markdown-image-scanner-tests && rm -f /tmp/markdown-image-scanner-tests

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

@main
enum MarkdownImageScannerTests {
    static func main() {
        testWindowsSpacedPaths()
        testCommonMarkAngleBracketsAndTitles()
        testBalancedParenthesesAndApostrophes()
        testMultipleImagesOnSameLine()
        testLinkedImagesWithSpaces()
        testMediaPrefixModes()
        testInlineCodeAndMultilineRejection()
        testExtractImageURLsWindowsAndLinks()
        print("MarkdownImageScannerTests passed")
    }

    static func testWindowsSpacedPaths() {
        let winLeadingSlash = "![示例截图](/C:/Users/alice/AppData/Roaming/AGY Lab/gemini/agy-lab/brain/id-1/demo.png)"
        let m1 = MarkdownImageScanner.findImages(in: winLeadingSlash)
        assertEqual(m1.count, 1, "should match Windows path with leading slash and spaces")
        assertEqual(m1[0].alt, "示例截图", "alt should match CJK text")
        assertEqual(m1[0].url, "/C:/Users/alice/AppData/Roaming/AGY Lab/gemini/agy-lab/brain/id-1/demo.png", "url should preserve spaces")
        assertEqual(m1[0].range, NSRange(location: 0, length: (winLeadingSlash as NSString).length), "range should cover full token")

        let winBareDrive = "![bare](C:/Users/alice/AppData/Roaming/AGY Lab/demo.png)"
        let m2 = MarkdownImageScanner.findImages(in: winBareDrive)
        assertEqual(m2.count, 1, "should match Windows drive path without leading slash")
        assertEqual(m2[0].url, "C:/Users/alice/AppData/Roaming/AGY Lab/demo.png", "bare drive path preserved")

        let winBackslash = #"![win](C:\Users\alice\AGY Lab\demo.png)"#
        let m3 = MarkdownImageScanner.findImages(in: winBackslash)
        assertEqual(m3.count, 1, "should match Windows backslash path with spaces")
        assertEqual(m3[0].url, #"C:\Users\alice\AGY Lab\demo.png"#, "backslash path preserved")

        let fileURI = "![uri](file:///C:/Users/alice/AGY Lab/demo.png)"
        let m4 = MarkdownImageScanner.findImages(in: fileURI)
        assertEqual(m4.count, 1, "should match file:// URI with spaces")
        assertEqual(m4[0].url, "file:///C:/Users/alice/AGY Lab/demo.png", "file:// URI preserved")
    }

    static func testCommonMarkAngleBracketsAndTitles() {
        let angleOnly = "![angle](</C:/Users/alice/AGY Lab/pic (unclosed.png>)"
        let m1 = MarkdownImageScanner.findImages(in: angleOnly)
        assertEqual(m1.count, 1, "should match CommonMark angle-bracketed destination")
        assertEqual(m1[0].url, "/C:/Users/alice/AGY Lab/pic (unclosed.png", "angle brackets stripped cleanly")

        let angleWithTitle = #"![angle](</C:/Users/alice/AGY Lab/pic (1).png> "My Caption (v1)")"#
        let m2 = MarkdownImageScanner.findImages(in: angleWithTitle)
        assertEqual(m2.count, 1, "should match angle-bracketed destination with title")
        assertEqual(m2[0].url, "/C:/Users/alice/AGY Lab/pic (1).png", "title stripped after angle bracket")

        let stdWithDoubleTitle = #"![cap](/C:/Users/alice/AGY Lab/demo.png "Caption (v2)")"#
        let m3 = MarkdownImageScanner.findImages(in: stdWithDoubleTitle)
        assertEqual(m3.count, 1, "should match spaced path with double-quoted title")
        assertEqual(m3[0].url, "/C:/Users/alice/AGY Lab/demo.png", "double-quoted title stripped")

        let stdWithSingleTitle = "![cap](/C:/Users/alice/AGY Lab/demo.png 'Single Title')"
        let m4 = MarkdownImageScanner.findImages(in: stdWithSingleTitle)
        assertEqual(m4.count, 1, "should match spaced path with single-quoted title")
        assertEqual(m4[0].url, "/C:/Users/alice/AGY Lab/demo.png", "single-quoted title stripped")
    }

    static func testBalancedParenthesesAndApostrophes() {
        let balanced = "![shot](/C:/Users/John's Mac/AGY Lab/demo (1).png) (trailing note)"
        let m1 = MarkdownImageScanner.findImages(in: balanced)
        assertEqual(m1.count, 1, "should handle apostrophe and balanced parens without eating trailing note")
        assertEqual(m1[0].url, "/C:/Users/John's Mac/AGY Lab/demo (1).png", "path with apostrophe and (1) preserved")

        let winParenDir = #"![shot](C:\(dir)\AGY Lab\a.png)"#
        let m2 = MarkdownImageScanner.findImages(in: winParenDir)
        assertEqual(m2.count, 1, "Windows backslash before '(' must not break paren balancing")
        assertEqual(m2[0].url, #"C:\(dir)\AGY Lab\a.png"#, "Windows paren dir preserved")

        let nestedAlt = "![Chart [v2]](/C:/Users/alice/AGY Lab/chart.png)"
        let m3 = MarkdownImageScanner.findImages(in: nestedAlt)
        assertEqual(m3.count, 1, "nested brackets in alt should match")
        assertEqual(m3[0].alt, "Chart [v2]", "nested alt preserved")
        assertEqual(m3[0].url, "/C:/Users/alice/AGY Lab/chart.png", "url preserved")
    }

    static func testMultipleImagesOnSameLine() {
        let line = #"![图1](/C:/AGY Lab/1.png "first") 间隔文字 ![图2](/C:/AGY Lab/2 (new).png "second")"#
        let m = MarkdownImageScanner.findImages(in: line)
        assertEqual(m.count, 2, "should match both images on same line")
        assertEqual(m[0].alt, "图1", "first alt")
        assertEqual(m[0].url, "/C:/AGY Lab/1.png", "first url")
        assertEqual(m[1].alt, "图2", "second alt")
        assertEqual(m[1].url, "/C:/AGY Lab/2 (new).png", "second url")

        let brokenThenValid = "![broken](/C:/AGY Lab/a (unclosed and ![valid](/C:/AGY Lab/ok.png)"
        let m2 = MarkdownImageScanner.findImages(in: brokenThenValid)
        assertEqual(m2.count, 1, "broken unclosed image must not swallow subsequent valid image")
        assertEqual(m2[0].alt, "valid", "second image alt")
        assertEqual(m2[0].url, "/C:/AGY Lab/ok.png", "second image url")
    }

    static func testLinkedImagesWithSpaces() {
        let linked = #"[![预览](/C:/Users/alice/AGY Lab/thumb.png "t")](/C:/Users/alice/AGY Lab/full (1).png "full")"#
        let m = MarkdownImageScanner.findImages(in: linked)
        assertEqual(m.count, 1, "linked image with spaces should yield single match")
        assertEqual(m[0].alt, "预览", "linked alt")
        assertEqual(m[0].url, "/C:/Users/alice/AGY Lab/full (1).png", "linked orig url")
    }

    static func testMediaPrefixModes() {
        let standalone = "MEDIA:/C:/Users/alice/AGY Lab/demo.png"
        let m1 = MarkdownImageScanner.findImages(in: standalone)
        assertEqual(m1.count, 1, "standalone MEDIA line with spaces should match")
        assertEqual(m1[0].url, "/C:/Users/alice/AGY Lab/demo.png", "standalone MEDIA url")

        let angle = "See MEDIA:</C:/Users/alice/AGY Lab/demo.png> right here"
        let m2 = MarkdownImageScanner.findImages(in: angle)
        assertEqual(m2.count, 1, "angle-bracketed inline MEDIA should match")
        assertEqual(m2[0].url, "/C:/Users/alice/AGY Lab/demo.png", "angle-bracketed MEDIA url")

        let inlineBare = "see MEDIA: /tmp/pic.png and ![i](https://e.com/i.jpg)"
        let m3 = MarkdownImageScanner.findImages(in: inlineBare)
        assertEqual(m3.count, 2, "inline MEDIA plus image should both match")
        assertEqual(m3[0].url, "/tmp/pic.png", "inline MEDIA stops at whitespace")
        assertEqual(m3[1].url, "https://e.com/i.jpg", "following image matches")
    }

    static func testInlineCodeAndMultilineRejection() {
        let codeText = "Use `![demo](/C:/AGY Lab/demo.png)` as syntax"
        let openTick = (codeText as NSString).range(of: "`").location
        let closeTick = (codeText as NSString).range(of: "`", options: .backwards).location
        let codeSpans = IndexSet(integersIn: openTick ... closeTick)
        let m1 = MarkdownImageScanner.findImages(in: codeText, excluding: codeSpans)
        assertTrue(m1.isEmpty, "image inside inline code span must be skipped")

        let multiline = "![bad](/C:/AGY Lab/a.png\nnext line)"
        let m2 = MarkdownImageScanner.findImages(in: multiline)
        assertTrue(m2.isEmpty, "multiline unclosed image must not match across lines")
    }

    static func testExtractImageURLsWindowsAndLinks() {
        let text = """
        [![缩略](/C:/Users/alice/AGY Lab/thumb.png)](/C:/Users/alice/AGY Lab/orig (1).png "full")
        ![bare](C:/Users/alice/AGY Lab/chart.png)
        [查看原图](file:///C:/Users/alice/AGY Lab/detail.webp "detail")
        [忽略普通文档](/C:/Users/alice/AGY Lab/notes.md)
        MEDIA:/C:/Users/alice/AGY Lab/standalone.png
        """
        let urls = MarkdownImageScanner.extractImageURLs(from: text)
        assertEqual(
            urls,
            [
                "/C:/Users/alice/AGY Lab/orig (1).png",
                "C:/Users/alice/AGY Lab/chart.png",
                "file:///C:/Users/alice/AGY Lab/detail.webp",
                "/C:/Users/alice/AGY Lab/standalone.png",
            ],
            "extractImageURLs should extract linked, bare drive, image link, and standalone MEDIA paths with spaces while skipping non-image links and thumbs"
        )
    }
}
