import Foundation

public nonisolated struct ParsedMarkdownDetailsBlock: Equatable, Sendable {
    public let summary: String
    public let content: String
    public let isOpen: Bool
    public let isClosed: Bool
    public let endLineIndex: Int
    public let trailingTextAfterClose: String

    public init(
        summary: String,
        content: String,
        isOpen: Bool,
        isClosed: Bool,
        endLineIndex: Int,
        trailingTextAfterClose: String
    ) {
        self.summary = summary
        self.content = content
        self.isOpen = isOpen
        self.isClosed = isClosed
        self.endLineIndex = endLineIndex
        self.trailingTextAfterClose = trailingTextAfterClose
    }
}

/// Pure-Foundation block scanner for HTML `<details>...</details>` disclosures in Markdown.
/// Supports optional `open` attribute, arbitrary nesting depth, fenced code block protection,
/// inline backtick code-span protection, lookalike rejection (`<details-menu>`, `<details/>`),
/// single-line & trailing-text forms, and streaming unclosed tags.
public nonisolated enum MarkdownDetailsScanner {
    private enum TagEvent {
        case open(start: Int, end: Int, attributes: String)
        case close(start: Int, end: Int)
    }

    /// Returns `true` only when `trimmed` opens an HTML `<details>` block (`<details>`, `<details open>`,
    /// `<details ...>`, or bare `<details` at EOL), excluding lookalikes such as `<details-menu>` or
    /// self-closing `<details/>` / `<details open/>`.
    public static func isDetailsTagStart(_ trimmed: String) -> Bool {
        let chars = Array(trimmed)
        guard matchesASCIIPrefix(chars, at: 0, literal: "<details") else { return false }
        let afterName = 8
        if afterName == chars.count {
            return true
        }
        let next = chars[afterName]
        guard next == ">" || isASCIIWhitespace(next) else { return false }
        if let gtIdx = findClosingAngleBracket(in: chars, from: afterName) {
            return !isSelfClosingBefore(gtIdx, in: chars, tagStart: afterName)
        }
        return true
    }

    /// Returns net `<details>` nesting depth delta on a single non-fenced line,
    /// ignoring inline backtick code spans, lookalikes, and self-closing tags.
    public static func detailsDepthDelta(in line: String) -> Int {
        guard line.contains("<"), line.range(of: "details", options: .caseInsensitive) != nil else {
            return 0
        }
        let events = scanTagEvents(in: Array(line), from: 0)
        var delta = 0
        for event in events {
            switch event {
            case .open: delta += 1
            case .close: delta -= 1
            }
        }
        return delta
    }

    /// Returns `true` if `trimmed` is an incomplete streaming tag stub for `<details>` / `<summary>`
    /// (e.g. `<details`, `</detai`, `<summary`, `</sum`) that has not yet received its closing `>`.
    public static func isIncompleteDetailsOrSummaryTagStub(_ trimmed: String) -> Bool {
        guard trimmed.hasPrefix("<"), !trimmed.contains(">"), trimmed.count >= 3, trimmed.count <= 48 else {
            return false
        }
        let lower = trimmed.lowercased()
        let fullPrefixes = ["<details", "</details", "<summary", "</summary"]
        for prefix in fullPrefixes {
            if lower == prefix {
                return true
            }
            if lower.hasPrefix(prefix) {
                let nextIdx = lower.index(lower.startIndex, offsetBy: prefix.count)
                if isASCIIWhitespace(lower[nextIdx]) {
                    return true
                }
            }
            if prefix.hasPrefix(lower) && lower.count >= 4 {
                return true
            }
        }
        return false
    }

    /// Parses a `<details>` block starting at `lines[startIndex]`.
    /// When `allowUnclosed` is `false` (completed messages), unclosed `<details>` returns `nil`
    /// so the caller rewinds without swallowing subsequent content.
    /// When `allowUnclosed` is `true` (active streaming), an opened `<details ...>` whose closing
    /// `</details>` has not yet arrived is returned with `isClosed == false`.
    public static func parseBlock(
        lines: [String],
        startIndex: Int,
        allowUnclosed: Bool
    ) -> ParsedMarkdownDetailsBlock? {
        guard startIndex >= 0, startIndex < lines.count else { return nil }
        let firstTrimmed = lines[startIndex].trimmingCharacters(in: .whitespaces)
        guard isDetailsTagStart(firstTrimmed) else { return nil }

        // Locate the opening `<details ...>` tag (supporting multi-line opening tags).
        let firstChars = Array(lines[startIndex])
        var openTagStartCol = 0
        while openTagStartCol < firstChars.count && isASCIIWhitespace(firstChars[openTagStartCol]) {
            openTagStartCol += 1
        }
        guard matchesASCIIPrefix(firstChars, at: openTagStartCol, literal: "<details") else {
            return nil
        }

        var openEndLine = startIndex
        var openEndCol = -1
        var openAttrBuilder = ""

        if let gt = findClosingAngleBracket(in: firstChars, from: openTagStartCol + 8) {
            if isSelfClosingBefore(gt, in: firstChars, tagStart: openTagStartCol + 8) {
                return nil
            }
            openAttrBuilder = String(firstChars[(openTagStartCol + 8)..<gt])
            openEndCol = gt + 1
        } else {
            openAttrBuilder = String(firstChars[(openTagStartCol + 8)...])
            var scanLineIdx = startIndex + 1
            var quoteChar: Character? = trailingUnclosedQuote(in: firstChars, from: openTagStartCol + 8)
            var foundGt = false
            while scanLineIdx < lines.count {
                let cArr = Array(lines[scanLineIdx])
                if let gt = findClosingAngleBracket(in: cArr, from: 0, initialQuote: &quoteChar) {
                    if isSelfClosingBefore(gt, in: cArr, tagStart: 0) {
                        return nil
                    }
                    openAttrBuilder.append("\n")
                    openAttrBuilder.append(String(cArr[0..<gt]))
                    openEndLine = scanLineIdx
                    openEndCol = gt + 1
                    foundGt = true
                    break
                }
                openAttrBuilder.append("\n")
                openAttrBuilder.append(lines[scanLineIdx])
                scanLineIdx += 1
            }
            guard foundGt else { return nil }
        }

        let isOpen = hasOpenAttribute(in: openAttrBuilder)
        var depth = 1
        var innerSegments: [String] = []
        var closeLineIdx: Int? = nil
        var trailingAfterClose = ""

        // Process remainder of the opening tag's ending line first.
        let openLineChars = Array(lines[openEndLine])
        if openEndCol < openLineChars.count {
            let tailEvents = scanTagEvents(in: openLineChars, from: openEndCol)
            var matchedClose: (start: Int, end: Int)? = nil
            for event in tailEvents {
                switch event {
                case .open:
                    depth += 1
                case .close(let start, let end):
                    depth -= 1
                    if depth == 0 {
                        matchedClose = (start, end)
                        break
                    }
                }
                if matchedClose != nil { break }
            }
            if let closePos = matchedClose {
                innerSegments.append(trimTrailingHorizontalSpaces(String(openLineChars[openEndCol..<closePos.start])))
                if closePos.end < openLineChars.count {
                    trailingAfterClose = String(openLineChars[closePos.end...]).trimmingCharacters(in: .whitespaces)
                }
                closeLineIdx = openEndLine
            } else {
                innerSegments.append(String(openLineChars[openEndCol...]))
            }
        }

        // Scan subsequent lines while tracking fenced code blocks and nested `<details>`.
        var curIdx = openEndLine + 1
        var inFence = false
        var fenceChar: Character = "`"
        var fenceLen = 0

        while closeLineIdx == nil && curIdx < lines.count {
            let curLine = lines[curIdx]
            let curTrimmed = curLine.trimmingCharacters(in: .whitespaces)

            if inFence {
                innerSegments.append(curLine)
                if curTrimmed.hasPrefix(String(repeating: fenceChar, count: fenceLen)) {
                    inFence = false
                }
                curIdx += 1
                continue
            }

            if curTrimmed.hasPrefix("```") || curTrimmed.hasPrefix("~~~") {
                let fc = curTrimmed.first!
                var count = 0
                for ch in curTrimmed {
                    if ch == fc { count += 1 } else { break }
                }
                if count >= 3 {
                    inFence = true
                    fenceChar = fc
                    fenceLen = count
                    innerSegments.append(curLine)
                    curIdx += 1
                    continue
                }
            }

            let curChars = Array(curLine)
            let events = scanTagEvents(in: curChars, from: 0)
            var matchedClose: (start: Int, end: Int)? = nil
            for event in events {
                switch event {
                case .open:
                    depth += 1
                case .close(let start, let end):
                    depth -= 1
                    if depth == 0 {
                        matchedClose = (start, end)
                        break
                    }
                }
                if matchedClose != nil { break }
            }

            if let closePos = matchedClose {
                if closePos.start > 0 {
                    let beforeClose = trimTrailingHorizontalSpaces(String(curChars[0..<closePos.start]))
                    if !beforeClose.isEmpty {
                        innerSegments.append(beforeClose)
                    }
                }
                if closePos.end < curChars.count {
                    trailingAfterClose = String(curChars[closePos.end...]).trimmingCharacters(in: .whitespaces)
                }
                closeLineIdx = curIdx
                break
            } else {
                innerSegments.append(curLine)
            }
            curIdx += 1
        }

        let isClosed = (closeLineIdx != nil)
        if !isClosed && !allowUnclosed {
            return nil
        }

        let endLineIndex = closeLineIdx ?? (lines.count - 1)
        let innerRaw = innerSegments.joined(separator: "\n")
        let extracted = extractSummaryAndBody(from: innerRaw, isClosed: isClosed)

        return ParsedMarkdownDetailsBlock(
            summary: extracted.summary,
            content: extracted.body,
            isOpen: isOpen,
            isClosed: isClosed,
            endLineIndex: endLineIndex,
            trailingTextAfterClose: trailingAfterClose
        )
    }

    /// Parses HTML boolean `open` attribute from the substring between `<details` and `>`.
    /// Supports `open`, `OPEN`, `open=""`, `open="open"`, `open="true"`, `open='true'`,
    /// while rejecting `class="open"`, `data-open="true"`, and `open="false"` / `open="0"`.
    public static func hasOpenAttribute(in attributes: String) -> Bool {
        let chars = Array(attributes)
        let n = chars.count
        var i = 0
        while i < n {
            while i < n && (isASCIIWhitespace(chars[i]) || chars[i] == "\n" || chars[i] == "\r") {
                i += 1
            }
            if i >= n { break }
            let nameStart = i
            while i < n && !isASCIIWhitespace(chars[i]) && chars[i] != "\n" && chars[i] != "\r" && chars[i] != "=" && chars[i] != "/" {
                i += 1
            }
            let attrName = String(chars[nameStart..<i]).lowercased()
            if attrName.isEmpty {
                i += 1
                continue
            }
            while i < n && (isASCIIWhitespace(chars[i]) || chars[i] == "\n" || chars[i] == "\r") {
                i += 1
            }
            var attrValue: String? = nil
            if i < n && chars[i] == "=" {
                i += 1
                while i < n && (isASCIIWhitespace(chars[i]) || chars[i] == "\n" || chars[i] == "\r") {
                    i += 1
                }
                if i < n && (chars[i] == "\"" || chars[i] == "'") {
                    let quote = chars[i]
                    i += 1
                    let valStart = i
                    while i < n && chars[i] != quote {
                        i += 1
                    }
                    attrValue = String(chars[valStart..<i])
                    if i < n && chars[i] == quote {
                        i += 1
                    }
                } else {
                    let valStart = i
                    while i < n && !isASCIIWhitespace(chars[i]) && chars[i] != "\n" && chars[i] != "\r" {
                        i += 1
                    }
                    attrValue = String(chars[valStart..<i])
                }
            }

            if attrName == "open" {
                guard let rawVal = attrValue else {
                    return true
                }
                let normalized = rawVal.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
                if normalized == "false" || normalized == "0" {
                    return false
                }
                return true
            }
        }
        return false
    }

    /// Extracts a leading `<summary>...</summary>` (if present at the start of the outer `<details>`
    /// body) without stealing `<summary>` from nested `<details>` blocks.
    public static func extractSummaryAndBody(from innerRaw: String, isClosed: Bool) -> (summary: String, body: String) {
        let chars = Array(innerRaw)
        let n = chars.count
        var pos = 0
        while pos < n && (isASCIIWhitespace(chars[pos]) || chars[pos] == "\n" || chars[pos] == "\r") {
            pos += 1
        }
        guard pos < n else {
            return ("", "")
        }

        if matchesASCIIPrefix(chars, at: pos, literal: "<summary") {
            let afterName = pos + 8
            let validBoundary = (afterName == n) || chars[afterName] == ">" || isASCIIWhitespace(chars[afterName]) || chars[afterName] == "\n" || chars[afterName] == "\r"
            if validBoundary {
                guard let gtIdx = findClosingAngleBracket(in: chars, from: afterName) else {
                    // Streaming incomplete `<summary ...` without closing `>` yet
                    return ("", "")
                }
                if isSelfClosingBefore(gtIdx, in: chars, tagStart: afterName) {
                    let rest = gtIdx + 1 < n ? String(chars[(gtIdx + 1)...]) : ""
                    return ("", normalizeBody(rest))
                }
                let summaryStart = gtIdx + 1
                if let closeRange = findSummaryCloseTag(in: chars, from: summaryStart) {
                    let rawSummary = String(chars[summaryStart..<closeRange.start])
                    let cleanSummary = normalizeSummaryText(rawSummary)
                    let rest = closeRange.end < n ? String(chars[closeRange.end...]) : ""
                    return (cleanSummary, normalizeBody(rest))
                } else {
                    // Unclosed `<summary>` (streaming or malformed)
                    var contentStart = summaryStart
                    while contentStart < n && (chars[contentStart] == " " || chars[contentStart] == "\t" || chars[contentStart] == "\n" || chars[contentStart] == "\r") {
                        contentStart += 1
                    }
                    if contentStart >= n {
                        return ("", "")
                    }
                    var lineEnd = contentStart
                    while lineEnd < n && chars[lineEnd] != "\n" && chars[lineEnd] != "\r" {
                        lineEnd += 1
                    }
                    let partialSummary = normalizeSummaryText(String(chars[contentStart..<lineEnd]))
                    let rest = lineEnd < n ? String(chars[lineEnd...]) : ""
                    return (partialSummary, normalizeBody(rest))
                }
            }
        }

        return ("", normalizeBody(innerRaw))
    }

    // MARK: - Private Helpers

    private static func isASCIIWhitespace(_ ch: Character) -> Bool {
        ch == " " || ch == "\t"
    }

    private static func trimTrailingHorizontalSpaces(_ s: String) -> String {
        var end = s.endIndex
        while end > s.startIndex {
            let prev = s.index(before: end)
            if isASCIIWhitespace(s[prev]) {
                end = prev
            } else {
                break
            }
        }
        return String(s[..<end])
    }

    private static func matchesASCIIPrefix(_ chars: [Character], at index: Int, literal: String) -> Bool {
        let lit = Array(literal)
        guard index + lit.count <= chars.count else { return false }
        for offset in 0..<lit.count {
            let a = chars[index + offset]
            let b = lit[offset]
            if a == b { continue }
            guard let aVal = a.asciiValue, let bVal = b.asciiValue else { return false }
            let aLower = (aVal >= 65 && aVal <= 90) ? aVal + 32 : aVal
            let bLower = (bVal >= 65 && bVal <= 90) ? bVal + 32 : bVal
            if aLower != bLower { return false }
        }
        return true
    }

    private static func findClosingAngleBracket(in chars: [Character], from start: Int) -> Int? {
        var quote: Character? = nil
        return findClosingAngleBracket(in: chars, from: start, initialQuote: &quote)
    }

    private static func findClosingAngleBracket(
        in chars: [Character],
        from start: Int,
        initialQuote: inout Character?
    ) -> Int? {
        var i = start
        let n = chars.count
        while i < n {
            let ch = chars[i]
            if let q = initialQuote {
                if ch == q {
                    initialQuote = nil
                }
            } else {
                if ch == "\"" || ch == "'" {
                    initialQuote = ch
                } else if ch == ">" {
                    return i
                }
            }
            i += 1
        }
        return nil
    }

    private static func trailingUnclosedQuote(in chars: [Character], from start: Int) -> Character? {
        var quote: Character? = nil
        for i in start..<chars.count {
            let ch = chars[i]
            if let q = quote {
                if ch == q { quote = nil }
            } else if ch == "\"" || ch == "'" {
                quote = ch
            }
        }
        return quote
    }

    private static func isSelfClosingBefore(_ gtIdx: Int, in chars: [Character], tagStart: Int) -> Bool {
        var k = gtIdx - 1
        while k >= tagStart && (isASCIIWhitespace(chars[k]) || chars[k] == "\n" || chars[k] == "\r") {
            k -= 1
        }
        return k >= tagStart && chars[k] == "/"
    }

    private static func scanTagEvents(in chars: [Character], from start: Int) -> [TagEvent] {
        var events: [TagEvent] = []
        let n = chars.count
        var i = start
        while i < n {
            let ch = chars[i]
            if ch == "`" {
                let tickStart = i
                while i < n && chars[i] == "`" { i += 1 }
                let tickLen = i - tickStart
                var j = i
                var closedEnd = -1
                while j < n {
                    if chars[j] == "`" {
                        let cStart = j
                        while j < n && chars[j] == "`" { j += 1 }
                        if j - cStart == tickLen {
                            closedEnd = j
                            break
                        }
                    } else {
                        j += 1
                    }
                }
                if closedEnd != -1 {
                    i = closedEnd
                }
                continue
            }

            if ch == "<" {
                if matchesASCIIPrefix(chars, at: i, literal: "</details") {
                    var k = i + 9
                    while k < n && isASCIIWhitespace(chars[k]) { k += 1 }
                    if k < n && chars[k] == ">" {
                        events.append(.close(start: i, end: k + 1))
                        i = k + 1
                        continue
                    }
                } else if matchesASCIIPrefix(chars, at: i, literal: "<details") {
                    let afterName = i + 8
                    if afterName < n && (chars[afterName] == ">" || isASCIIWhitespace(chars[afterName])) {
                        if let gt = findClosingAngleBracket(in: chars, from: afterName) {
                            if !isSelfClosingBefore(gt, in: chars, tagStart: afterName) {
                                let attrs = String(chars[afterName..<gt])
                                events.append(.open(start: i, end: gt + 1, attributes: attrs))
                            }
                            i = gt + 1
                            continue
                        }
                    }
                }
            }
            i += 1
        }
        return events
    }

    private static func findSummaryCloseTag(in chars: [Character], from start: Int) -> (start: Int, end: Int)? {
        let n = chars.count
        var i = start
        while i < n {
            let ch = chars[i]
            if ch == "`" {
                let tickStart = i
                while i < n && chars[i] == "`" { i += 1 }
                let tickLen = i - tickStart
                var j = i
                var closedEnd = -1
                while j < n {
                    if chars[j] == "`" {
                        let cStart = j
                        while j < n && chars[j] == "`" { j += 1 }
                        if j - cStart == tickLen {
                            closedEnd = j
                            break
                        }
                    } else {
                        j += 1
                    }
                }
                if closedEnd != -1 {
                    i = closedEnd
                }
                continue
            }
            if ch == "<" && matchesASCIIPrefix(chars, at: i, literal: "</summary") {
                var k = i + 9
                while k < n && (isASCIIWhitespace(chars[k]) || chars[k] == "\n" || chars[k] == "\r") {
                    k += 1
                }
                if k < n && chars[k] == ">" {
                    return (i, k + 1)
                }
            }
            i += 1
        }
        return nil
    }

    private static func normalizeSummaryText(_ raw: String) -> String {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return "" }
        if !trimmed.contains("\n") && !trimmed.contains("\r") {
            return trimmed
        }
        let lines = trimmed
            .replacingOccurrences(of: "\r\n", with: "\n")
            .replacingOccurrences(of: "\r", with: "\n")
            .components(separatedBy: "\n")
            .map { $0.trimmingCharacters(in: .whitespaces) }
            .filter { !$0.isEmpty }
        return lines.joined(separator: " ")
    }

    private static func normalizeBody(_ raw: String) -> String {
        guard !raw.isEmpty else { return "" }
        if !raw.contains("\n") && !raw.contains("\r") {
            return raw.trimmingCharacters(in: .whitespacesAndNewlines)
        }
        let normalized = raw.contains("\r")
            ? raw.replacingOccurrences(of: "\r\n", with: "\n").replacingOccurrences(of: "\r", with: "\n")
            : raw
        var lines = normalized.components(separatedBy: "\n")

        // If content starts inline immediately after `</summary>` / `<details>` (no leading newline),
        // trim leading horizontal spaces of that first line before computing common indent.
        let startsWithBlankFirstLine = lines.first?.trimmingCharacters(in: .whitespaces).isEmpty ?? false
        if !startsWithBlankFirstLine && !lines.isEmpty {
            lines[0] = lines[0].trimmingCharacters(in: .whitespaces)
        }

        while let first = lines.first, first.trimmingCharacters(in: .whitespaces).isEmpty {
            lines.removeFirst()
        }
        while let last = lines.last, last.trimmingCharacters(in: .whitespaces).isEmpty {
            lines.removeLast()
        }
        guard !lines.isEmpty else { return "" }

        // Strip uniform leading spaces if all non-empty lines are indented (common in indented HTML).
        var minIndent = Int.max
        for line in lines {
            if line.trimmingCharacters(in: .whitespaces).isEmpty { continue }
            var spaces = 0
            for ch in line {
                if ch == " " {
                    spaces += 1
                } else {
                    break
                }
            }
            minIndent = min(minIndent, spaces)
            if minIndent == 0 { break }
        }
        if minIndent > 0 && minIndent != Int.max {
            lines = lines.map { line in
                if line.trimmingCharacters(in: .whitespaces).isEmpty { return "" }
                return String(line.dropFirst(min(minIndent, line.count)))
            }
        }
        return lines.joined(separator: "\n")
    }
}
