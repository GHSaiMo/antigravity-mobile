import Foundation

public nonisolated struct MarkdownImageMatch: Equatable, Sendable {
    public let alt: String
    public let url: String
    public let range: NSRange

    public init(alt: String, url: String, range: NSRange) {
        self.alt = alt
        self.url = url
        self.range = range
    }
}

/// Linear, single-line Markdown image and media-URI scanner supporting spaces in local/Windows paths,
/// CommonMark `<...>` destinations, balanced parentheses in filenames, and optional `"title"` / `'title'`.
public nonisolated enum MarkdownImageScanner {
    private static let uBang: UInt16 = 0x21       // !
    private static let uDoubleQuote: UInt16 = 0x22 // "
    private static let uSingleQuote: UInt16 = 0x27 // '
    private static let uLParen: UInt16 = 0x28     // (
    private static let uRParen: UInt16 = 0x29     // )
    private static let uLAngle: UInt16 = 0x3C     // <
    private static let uRAngle: UInt16 = 0x3E     // >
    private static let uLBracket: UInt16 = 0x5B   // [
    private static let uBackslash: UInt16 = 0x5C  // \
    private static let uRBracket: UInt16 = 0x5D   // ]
    private static let uBacktick: UInt16 = 0x60   // `
    private static let uTab: UInt16 = 0x09        // \t
    private static let uLF: UInt16 = 0x0A         // \n
    private static let uCR: UInt16 = 0x0D         // \r
    private static let uSpace: UInt16 = 0x20      // ' '

    private static let mediaToken = Array("MEDIA:".utf16)
    private static let mediaLowerToken = Array("media:".utf16)

    private static let imageExtensions: [String] = [
        ".png", ".jpg", ".jpeg", ".webp", ".gif", ".svg", ".bmp", ".heic", ".ico"
    ]
    private static let mediaExtensions: [String] = [
        ".png", ".jpg", ".jpeg", ".webp", ".gif", ".svg", ".bmp", ".heic", ".heif", ".ico",
        ".mp4", ".mov", ".webm", ".m4v", ".avi", ".mkv"
    ]
    private static let bareMediaWrappingChars = CharacterSet(charactersIn: "`\"'()[]<>")
    private static let markdownDestWrappingChars = CharacterSet(charactersIn: "`\"'")

    /// Finds embedded Markdown images (`[![alt](thumb)](orig)`, `![alt](url)`) and `MEDIA:` paths
    /// in UTF-16 `NSRange` coordinates, excluding any match overlapping `codeSpans`.
    public static func findImages(in text: String, excluding codeSpans: IndexSet = IndexSet()) -> [MarkdownImageMatch] {
        guard !text.isEmpty else { return [] }
        if !text.contains("![") && text.range(of: "MEDIA:", options: .caseInsensitive) == nil {
            return []
        }

        let ns = text as NSString
        let units = Array(text.utf16)
        let n = units.count
        var results: [MarkdownImageMatch] = []

        func overlapsCode(_ start: Int, _ length: Int) -> Bool {
            guard !codeSpans.isEmpty, length > 0 else { return false }
            return !codeSpans.intersection(IndexSet(integersIn: start ..< (start + length))).isEmpty
        }

        var i = 0
        while i < n {
            let c = units[i]

            // 1. Linked image: [![alt](thumb)](orig)
            if c == uLBracket, i + 2 < n, units[i + 1] == uBang, units[i + 2] == uLBracket,
               !isEscaped(units, at: i),
               let linked = scanLinkedImage(units: units, ns: ns, start: i) {
                let len = linked.endExclusive - i
                if !overlapsCode(i, len) {
                    let cleaned = cleanMarkdownDestination(linked.orig)
                    if !cleaned.isEmpty {
                        results.append(MarkdownImageMatch(
                            alt: linked.alt.trimmingCharacters(in: .whitespacesAndNewlines),
                            url: cleaned,
                            range: NSRange(location: i, length: len)
                        ))
                        i = linked.endExclusive
                        continue
                    }
                }
            }

            // 2. Standard image: ![alt](url)
            if c == uBang, i + 1 < n, units[i + 1] == uLBracket,
               !isEscaped(units, at: i),
               let img = scanMarkdownImage(units: units, ns: ns, start: i) {
                let len = img.endExclusive - i
                if !overlapsCode(i, len) {
                    let cleaned = cleanMarkdownDestination(img.url)
                    if !cleaned.isEmpty {
                        results.append(MarkdownImageMatch(
                            alt: img.alt.trimmingCharacters(in: .whitespacesAndNewlines),
                            url: cleaned,
                            range: NSRange(location: i, length: len)
                        ))
                        i = img.endExclusive
                        continue
                    }
                }
            }

            // 3. MEDIA: prefix
            if (c == 0x4D || c == 0x6D), // 'M' or 'm'
               let media = scanMediaPrefix(units: units, ns: ns, start: i) {
                let len = media.endExclusive - i
                if !overlapsCode(i, len) {
                    results.append(MarkdownImageMatch(
                        alt: filenameAlt(for: media.url),
                        url: media.url,
                        range: NSRange(location: i, length: len)
                    ))
                    i = media.endExclusive
                    continue
                }
            }

            i += 1
        }

        return results
    }

    /// Extracts unique image/media URLs in document order for message metadata & attachment previews.
    /// Supports `[![alt](thumb)](orig)`, `![alt](url)`, `MEDIA:...`, and image-extension `[label](url)`.
    public static func extractImageURLs(from text: String) -> [String] {
        guard !text.isEmpty else { return [] }
        if !text.contains("![") && !text.contains("](") && text.range(of: "MEDIA:", options: .caseInsensitive) == nil {
            return []
        }

        let ns = text as NSString
        let units = Array(text.utf16)
        let n = units.count
        var urls: [String] = []
        var seen: Set<String> = []

        func appendIfNew(_ raw: String) {
            guard !raw.isEmpty, seen.insert(raw).inserted else { return }
            urls.append(raw)
        }

        var i = 0
        while i < n {
            let c = units[i]

            // 1. Linked image: [![alt](thumb)](orig)
            if c == uLBracket, i + 2 < n, units[i + 1] == uBang, units[i + 2] == uLBracket,
               !isEscaped(units, at: i),
               let linked = scanLinkedImage(units: units, ns: ns, start: i) {
                let cleaned = cleanMarkdownDestination(linked.orig)
                if isExtractableImageTarget(cleaned) {
                    appendIfNew(cleaned)
                    i = linked.endExclusive
                    continue
                }
            }

            // 2. Standard image: ![alt](url)
            if c == uBang, i + 1 < n, units[i + 1] == uLBracket,
               !isEscaped(units, at: i),
               let img = scanMarkdownImage(units: units, ns: ns, start: i) {
                let cleaned = cleanMarkdownDestination(img.url)
                if isExtractableImageTarget(cleaned) {
                    appendIfNew(cleaned)
                    i = img.endExclusive
                    continue
                }
            }

            // 3. Markdown link pointing to an image file extension: [label](url.png)
            if c == uLBracket,
               !(i > 0 && units[i - 1] == uBang),
               !(i + 2 < n && units[i + 1] == uBang && units[i + 2] == uLBracket),
               !isEscaped(units, at: i),
               let link = scanMarkdownLink(units: units, ns: ns, start: i) {
                let cleaned = cleanMarkdownDestination(link.url)
                if isExtractableImageTarget(cleaned), hasExtension(cleaned, in: imageExtensions) {
                    appendIfNew(cleaned)
                    i = link.endExclusive
                    continue
                }
            }

            // 4. MEDIA: prefix
            if (c == 0x4D || c == 0x6D),
               let media = scanMediaPrefix(units: units, ns: ns, start: i) {
                appendIfNew(media.url)
                i = media.endExclusive
                continue
            }

            i += 1
        }

        return urls
    }

    // MARK: - Core Scanners

    private static func isHorizontalSpace(_ c: UInt16) -> Bool {
        c == uSpace || c == uTab
    }

    private static func isNewline(_ c: UInt16) -> Bool {
        c == uLF || c == uCR
    }

    private static func isWhitespace(_ c: UInt16) -> Bool {
        c == uSpace || c == uTab || c == uLF || c == uCR
    }

    private static func isEscaped(_ units: [UInt16], at index: Int) -> Bool {
        var count = 0
        var k = index - 1
        while k >= 0, units[k] == uBackslash {
            count += 1
            k -= 1
        }
        return (count & 1) == 1
    }

    private static func slice(_ ns: NSString, start: Int, end: Int) -> String {
        guard end > start else { return "" }
        return ns.substring(with: NSRange(location: start, length: end - start))
    }

    private static func scanBracketText(units: [UInt16], ns: NSString, openIdx: Int) -> (text: String, closeIdx: Int)? {
        let n = units.count
        guard openIdx < n, units[openIdx] == uLBracket else { return nil }
        var depth = 1
        var j = openIdx + 1
        while j < n {
            let c = units[j]
            if isNewline(c) { return nil }
            if c == uBackslash, j + 1 < n {
                if isNewline(units[j + 1]) { return nil }
                j += 2
                continue
            }
            if c == uLBracket {
                depth += 1
            } else if c == uRBracket {
                depth -= 1
                if depth == 0 {
                    return (slice(ns, start: openIdx + 1, end: j), j)
                }
            }
            j += 1
        }
        return nil
    }

    private static func tryScanQuotedTitleToCloseParen(units: [UInt16], quoteIdx: Int) -> Int? {
        let n = units.count
        guard quoteIdx < n else { return nil }
        let quote = units[quoteIdx]
        var k = quoteIdx + 1
        while k < n {
            let c = units[k]
            if isNewline(c) { return nil }
            if c == uBackslash, k + 1 < n {
                if isNewline(units[k + 1]) { return nil }
                k += 2
                continue
            }
            if c == quote {
                var after = k + 1
                while after < n, isHorizontalSpace(units[after]) {
                    after += 1
                }
                if after < n, units[after] == uRParen {
                    return after
                }
                return nil
            }
            k += 1
        }
        return nil
    }

    /// Scans `(<url> ["title"])` or `(url ["title"])` on a single line, supporting spaces and balanced `(...)`.
    private static func scanParenDestination(units: [UInt16], ns: NSString, openIdx: Int) -> (url: String, closeIdx: Int)? {
        let n = units.count
        guard openIdx < n, units[openIdx] == uLParen else { return nil }
        var j = openIdx + 1
        while j < n, isHorizontalSpace(units[j]) {
            j += 1
        }
        guard j < n, !isNewline(units[j]) else { return nil }

        // CommonMark angle-bracketed destination: (<...>)
        if units[j] == uLAngle {
            let urlStart = j + 1
            j += 1
            while j < n {
                let c = units[j]
                if isNewline(c) || c == uLAngle { return nil }
                if c == uBackslash, j + 1 < n {
                    if isNewline(units[j + 1]) { return nil }
                    j += 2
                    continue
                }
                if c == uRAngle {
                    let rawURL = slice(ns, start: urlStart, end: j).trimmingCharacters(in: .whitespaces)
                    guard !rawURL.isEmpty else { return nil }
                    var after = j + 1
                    while after < n, isHorizontalSpace(units[after]) {
                        after += 1
                    }
                    guard after < n else { return nil }
                    if units[after] == uRParen {
                        return (rawURL, after)
                    }
                    if (units[after] == uDoubleQuote || units[after] == uSingleQuote),
                       let closeParen = tryScanQuotedTitleToCloseParen(units: units, quoteIdx: after) {
                        return (rawURL, closeParen)
                    }
                    return nil
                }
                j += 1
            }
            return nil
        }

        // Standard single-line destination with balanced parentheses and optional trailing quoted title.
        let rawStart = j
        var parenDepth = 1
        while j < n {
            let c = units[j]
            if isNewline(c) { return nil }
            if parenDepth == 1,
               (c == uDoubleQuote || c == uSingleQuote),
               j > rawStart,
               isHorizontalSpace(units[j - 1]),
               let closeParen = tryScanQuotedTitleToCloseParen(units: units, quoteIdx: j) {
                let rawURL = slice(ns, start: rawStart, end: j).trimmingCharacters(in: .whitespaces)
                guard !rawURL.isEmpty else { return nil }
                return (rawURL, closeParen)
            }
            if c == uLParen {
                parenDepth += 1
            } else if c == uRParen {
                parenDepth -= 1
                if parenDepth == 0 {
                    let rawURL = slice(ns, start: rawStart, end: j).trimmingCharacters(in: .whitespaces)
                    guard !rawURL.isEmpty else { return nil }
                    return (rawURL, j)
                }
            }
            j += 1
        }
        return nil
    }

    private static func scanMarkdownImage(units: [UInt16], ns: NSString, start: Int) -> (alt: String, url: String, endExclusive: Int)? {
        let n = units.count
        guard start + 1 < n, units[start] == uBang, units[start + 1] == uLBracket else { return nil }
        guard let alt = scanBracketText(units: units, ns: ns, openIdx: start + 1) else { return nil }
        let openParen = alt.closeIdx + 1
        guard openParen < n, units[openParen] == uLParen else { return nil }
        guard let dest = scanParenDestination(units: units, ns: ns, openIdx: openParen) else { return nil }
        return (alt.text, dest.url, dest.closeIdx + 1)
    }

    private static func scanLinkedImage(units: [UInt16], ns: NSString, start: Int) -> (alt: String, thumb: String, orig: String, endExclusive: Int)? {
        let n = units.count
        guard start + 2 < n, units[start] == uLBracket, units[start + 1] == uBang, units[start + 2] == uLBracket else { return nil }
        guard let inner = scanMarkdownImage(units: units, ns: ns, start: start + 1) else { return nil }
        let outerRBracket = inner.endExclusive
        guard outerRBracket + 1 < n, units[outerRBracket] == uRBracket, units[outerRBracket + 1] == uLParen else { return nil }
        guard let orig = scanParenDestination(units: units, ns: ns, openIdx: outerRBracket + 1) else { return nil }
        return (inner.alt, inner.url, orig.url, orig.closeIdx + 1)
    }

    private static func scanMarkdownLink(units: [UInt16], ns: NSString, start: Int) -> (label: String, url: String, endExclusive: Int)? {
        let n = units.count
        guard start < n, units[start] == uLBracket else { return nil }
        guard let label = scanBracketText(units: units, ns: ns, openIdx: start) else { return nil }
        let openParen = label.closeIdx + 1
        guard openParen < n, units[openParen] == uLParen else { return nil }
        guard let dest = scanParenDestination(units: units, ns: ns, openIdx: openParen) else { return nil }
        return (label.text, dest.url, dest.closeIdx + 1)
    }

    private static func matchesMediaPrefix(_ units: [UInt16], at start: Int) -> Bool {
        let n = units.count
        guard start + 6 <= n else { return false }
        for offset in 0..<6 {
            let c = units[start + offset]
            if c != mediaToken[offset] && c != mediaLowerToken[offset] {
                return false
            }
        }
        return true
    }

    private static func hasValidMediaBoundary(_ units: [UInt16], at start: Int) -> Bool {
        if start == 0 { return true }
        let prev = units[start - 1]
        if isWhitespace(prev) { return true }
        // Allow `<br>`, `<br/>`, `<br />` immediately before MEDIA:
        if prev == uRAngle {
            var k = start - 2
            var steps = 0
            while k >= 0, steps < 8 {
                if units[k] == uLAngle {
                    var tagUnits: [UInt16] = []
                    for idx in (k + 1)..<(start - 1) {
                        let ch = units[idx]
                        if !isHorizontalSpace(ch) && ch != 0x2F { // '/'
                            tagUnits.append(ch)
                        }
                    }
                    if tagUnits.count == 2,
                       (tagUnits[0] == 0x62 || tagUnits[0] == 0x42), // b/B
                       (tagUnits[1] == 0x72 || tagUnits[1] == 0x52) { // r/R
                        return true
                    }
                    return false
                }
                k -= 1
                steps += 1
            }
        }
        return false
    }

    private static func isStartOfLine(_ units: [UInt16], at start: Int) -> Bool {
        var k = start - 1
        while k >= 0 {
            let c = units[k]
            if isNewline(c) { return true }
            if !isHorizontalSpace(c) { return false }
            k -= 1
        }
        return true
    }

    private static func scanMediaPrefix(units: [UInt16], ns: NSString, start: Int) -> (url: String, endExclusive: Int)? {
        guard matchesMediaPrefix(units, at: start), hasValidMediaBoundary(units, at: start) else {
            return nil
        }
        let n = units.count
        var pos = start + 6
        while pos < n, isHorizontalSpace(units[pos]) {
            pos += 1
        }
        guard pos < n, !isNewline(units[pos]) else { return nil }

        // 1. Angle-bracketed MEDIA:<path with spaces>
        if units[pos] == uLAngle {
            let urlStart = pos + 1
            var j = urlStart
            while j < n {
                let c = units[j]
                if isNewline(c) || c == uLAngle { return nil }
                if c == uRAngle {
                    let raw = slice(ns, start: urlStart, end: j).trimmingCharacters(in: .whitespaces)
                    guard !raw.isEmpty else { return nil }
                    return (cleanMarkdownDestination(raw), j + 1)
                }
                j += 1
            }
            return nil
        }

        // 2. Standalone line `MEDIA:/C:/Users/.../AGY Lab/demo.png` ending in a media extension
        if isStartOfLine(units, at: start) {
            var lineEnd = pos
            while lineEnd < n, !isNewline(units[lineEnd]) {
                lineEnd += 1
            }
            var trimmedEnd = lineEnd
            while trimmedEnd > pos, isHorizontalSpace(units[trimmedEnd - 1]) {
                trimmedEnd -= 1
            }
            if trimmedEnd > pos {
                var hasSpace = false
                var hasForbidden = false
                for idx in pos..<trimmedEnd {
                    let ch = units[idx]
                    if isHorizontalSpace(ch) { hasSpace = true }
                    if ch == uLAngle || ch == uRAngle || ch == uDoubleQuote || ch == uSingleQuote || ch == uBacktick {
                        hasForbidden = true
                        break
                    }
                }
                if hasSpace && !hasForbidden {
                    let candidate = slice(ns, start: pos, end: trimmedEnd)
                    if hasExtension(candidate, in: mediaExtensions) {
                        return (candidate, trimmedEnd)
                    }
                }
            }
        }

        // 3. Inline token: stop at whitespace or delimiter
        var end = pos
        while end < n {
            let ch = units[end]
            if isWhitespace(ch) || ch == uRParen || ch == uLAngle || ch == uRAngle || ch == uDoubleQuote || ch == uSingleQuote || ch == uBacktick {
                break
            }
            end += 1
        }
        guard end > pos else { return nil }
        let cleaned = slice(ns, start: pos, end: end)
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: bareMediaWrappingChars)
        guard !cleaned.isEmpty else { return nil }
        return (cleaned, end)
    }

    // MARK: - Helpers

    private static func cleanMarkdownDestination(_ raw: String) -> String {
        var s = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        if s.hasPrefix("<"), s.hasSuffix(">"), s.count >= 2 {
            s = String(s.dropFirst().dropLast()).trimmingCharacters(in: .whitespacesAndNewlines)
        }
        return s.trimmingCharacters(in: markdownDestWrappingChars)
    }

    private static func filenameAlt(for url: String) -> String {
        let trimmed = cleanMarkdownDestination(url)
        if let parsed = URL(string: trimmed), !parsed.lastPathComponent.isEmpty {
            return parsed.lastPathComponent
        }
        let normalized = trimmed.replacingOccurrences(of: "\\", with: "/")
        return (normalized as NSString).lastPathComponent
    }

    private static func isExtractableImageTarget(_ raw: String) -> Bool {
        guard !raw.isEmpty else { return false }
        let lower = raw.lowercased()
        if lower.hasPrefix("http://") || lower.hasPrefix("https://") ||
            lower.hasPrefix("/static/") || lower.hasPrefix("file://") ||
            raw.hasPrefix("/") {
            return true
        }
        // Windows drive path without leading slash, e.g. C:/Users/... or C:\Users\...
        let bytes = Array(raw.utf8)
        if bytes.count >= 3,
           ((bytes[0] >= 0x41 && bytes[0] <= 0x5A) || (bytes[0] >= 0x61 && bytes[0] <= 0x7A)),
           bytes[1] == 0x3A, // ':'
           (bytes[2] == 0x2F || bytes[2] == 0x5C) { // '/' or '\'
            return true
        }
        return false
    }

    private static func hasExtension(_ raw: String, in extensions: [String]) -> Bool {
        var base = raw.lowercased()
        if let qIdx = base.firstIndex(where: { $0 == "?" || $0 == "#" }) {
            base = String(base[..<qIdx])
        }
        return extensions.contains { base.hasSuffix($0) }
    }
}
