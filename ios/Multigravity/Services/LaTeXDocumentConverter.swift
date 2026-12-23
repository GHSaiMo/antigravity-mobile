import Foundation
import os

/// Pure offline LaTeX math/document classifier and lightweight `.tex`/`.latex` -> Markdown+KaTeX
/// converter, 1:1 aligned with Web (`web/js/media.js`) and Android (`LaTeXDocumentConverter.kt`).
public enum LaTeXDocumentConverter: Sendable {

    public enum LatexCodeBlockKind: Equatable, Sendable {
        case pureFormula(latex: String)
        case documentWithMath
        case plainCode
    }

    public nonisolated static let topLevelMathEnvNames: Set<String> = [
        "equation", "equation*",
        "align", "align*", "aligned",
        "alignat", "alignat*", "alignedat",
        "gather", "gather*", "gathered",
        "multline", "multline*",
        "flalign", "flalign*",
        "eqnarray", "eqnarray*",
        "subequations", "split",
        "cases", "dcases", "rcases",
        "matrix", "pmatrix", "bmatrix", "Bmatrix", "vmatrix", "Vmatrix", "smallmatrix"
    ]

    private static let latexDocumentSignalRegex = try? NSRegularExpression(
        pattern: #"\\(?:documentclass|usepackage|title|author|date|maketitle|tableofcontents|bibliography|bibliographystyle|addbibresource|input|include|chapter|section|subsection|subsubsection|paragraph|newcommand|renewcommand|DeclareMathOperator|newtheorem|includegraphics|caption|footnote|href|url)\b|\\begin\{(?:document|itemize|enumerate|description|figure|table|tabular\*?|tabularx|longtable|tikzpicture|pgfpicture|circuitikz|algorithm|algorithmic|algorithm2e|lstlisting|minted|verbatim|abstract|theorem|lemma|proposition|corollary|definition|remark|example|proof|frame|center|minipage|quote|quotation|thebibliography)\}"#
    )

    private static let renderableMathEnvRegex = try? NSRegularExpression(
        pattern: #"\\begin\{(?:equation|align|aligned|alignat|alignedat|gather|gathered|multline|flalign|eqnarray|subequations|split|cases|dcases|rcases|matrix|pmatrix|bmatrix|Bmatrix|vmatrix|Vmatrix|smallmatrix|displaymath)\*?\}"#
    )

    private static let mathSyntaxSignalRegex = try? NSRegularExpression(pattern: #"\\[a-zA-Z]+|[_^{}=<>+\-]"#)
    private static let anyBeginEnvRegex = try? NSRegularExpression(pattern: #"\\begin\{[a-zA-Z*]+\}"#)

    private static let rawNonMathEnvRegex = try? NSRegularExpression(
        pattern: #"\\begin\{(tikzpicture|pgfpicture|circuitikz|algorithm|algorithmic|algorithm2e|lstlisting|minted|verbatim|tabular\*?|tabularx|longtable|thebibliography)\}([\s\S]*?)\\end\{\1\}"#
    )

    private static let displayMathEnvRegex = try? NSRegularExpression(
        pattern: #"\\begin\{displaymath\}([\s\S]*?)\\end\{displaymath\}"#
    )

    private static let blockMathEnvRegex = try? NSRegularExpression(
        pattern: #"\\begin\{(subequations|equation\*?|align\*?|aligned|alignat\*?|alignedat|gather\*?|gathered|multline\*?|flalign\*?|eqnarray\*?|split)\}([\s\S]*?)\\end\{\1\}"#
    )

    private static let doubleDollarBlockRegex = try? NSRegularExpression(pattern: #"\$\$((?:(?!\$\$)[\s\S])+?)\$\$"#)
    private static let bracketBlockRegex = try? NSRegularExpression(pattern: #"\\\[((?:(?!\\\])[\s\S])+?)\\\]"#)

    private static let wrapperEnvRegex = try? NSRegularExpression(
        pattern: #"\\(?:begin|end)\{(?:figure\*?|table\*?|center|flushleft|flushright|minipage|document)\}(?:\[[^\]]*\])?(?:\{[^{}]*\})?"#
    )

    private static let calloutEnvRegex = try? NSRegularExpression(
        pattern: #"\\begin\{(abstract|theorem|lemma|proposition|corollary|definition|remark|example|assumption|claim|proof|quote|quotation)\}(?:\[([^\]]*)\])?([\s\S]*?)\\end\{\1\}"#,
        options: [.caseInsensitive]
    )

    private static let calloutTitles: [String: String] = [
        "abstract": "Abstract",
        "theorem": "Theorem",
        "lemma": "Lemma",
        "proposition": "Proposition",
        "corollary": "Corollary",
        "definition": "Definition",
        "remark": "Remark",
        "example": "Example",
        "assumption": "Assumption",
        "claim": "Claim",
        "proof": "Proof",
        "quote": "",
        "quotation": ""
    ]

    private static let noopCommandsRegex = try? NSRegularExpression(
        pattern: #"\\(?:maketitle|tableofcontents|listoffigures|listoftables|newpage|clearpage|cleardoublepage|pagebreak|noindent|smallskip|medskip|bigskip|hfill|vfill|centering|raggedright|raggedleft|appendix|frontmatter|mainmatter|backmatter)\b"#
    )

    private static let stripArgCommandsRegex = try? NSRegularExpression(
        pattern: #"\\(?:label|vspace\*?|hspace\*?|phantom|thispagestyle|pagestyle|bibliographystyle|bibliography|addbibresource|setcounter|addtocounter|setlength|newtheorem)\s*(?:\[[^\]]*\])?(?:\{[^{}]*\})+"#
    )

    private static let includeGraphicsRegex = try? NSRegularExpression(pattern: #"\\includegraphics(?:\[[^\]]*\])?\{([^{}]*)\}"#)
    private static let escapedPunctRegex = try? NSRegularExpression(pattern: #"\\([%&_#{}])"#)
    private static let textBackslashRegex = try? NSRegularExpression(pattern: #"\\textbackslash\b"#)
    private static let lineBreakRegex = try? NSRegularExpression(pattern: #"\\\\(?:\[[^\]]*\])?"#)
    private static let itemSplitRegex = try? NSRegularExpression(pattern: #"\\item(?:\[([^\]]*)\])?\s*"#)
    private static let multiNewlineRegex = try? NSRegularExpression(pattern: #"\n{3,}"#)
    private static let backtickRunRegex = try? NSRegularExpression(pattern: #"`+"#)
    private static let headerFormattingRegex = try? NSRegularExpression(pattern: #"\\(?:textbf|textit|emph|texttt|textsc|Large|large|huge|bf|it)\b"#)
    private static let whitespaceCollapseRegex = try? NSRegularExpression(pattern: #"\s+"#)
    private static let restoreInlineRegex = try? NSRegularExpression(pattern: #"\u{E032}TEXINL(\d+)\u{E033}"#)
    private static let restoreBlockRegex = try? NSRegularExpression(pattern: #"\u{E030}TEXBLK(\d+)\u{E031}"#)
    private static let hrefOpenRegex = try? NSRegularExpression(pattern: #"\\href\s*\{"#)

    public static func isLatexDocumentPath(_ pathOrName: String) -> Bool {
        let trimmed = pathOrName.trimmingCharacters(in: .whitespacesAndNewlines)
        let withoutHash = trimmed.split(separator: "#", maxSplits: 1).first.map(String.init) ?? trimmed
        let withoutQuery = withoutHash.split(separator: "?", maxSplits: 1).first.map(String.init) ?? withoutHash
        let lower = withoutQuery.lowercased()
        return lower.hasSuffix(".tex") || lower.hasSuffix(".latex")
    }

    public nonisolated static func matchTopLevelMathEnvOpen(_ trimmed: String) -> String? {
        guard trimmed.hasPrefix(#"\begin{"#) else { return nil }
        let afterOpen = trimmed.index(trimmed.startIndex, offsetBy: 7)
        guard let closeBrace = trimmed[afterOpen...].firstIndex(of: "}") else { return nil }
        let envName = trimmed[afterOpen..<closeBrace].trimmingCharacters(in: .whitespaces)
        return topLevelMathEnvNames.contains(envName) ? envName : nil
    }

    public nonisolated static func countMathEnvDelta(in line: String, envName: String) -> Int {
        guard !line.isEmpty, !envName.isEmpty, line.contains(envName) else { return 0 }
        let openToken = "\\begin{\(envName)}"
        let closeToken = "\\end{\(envName)}"
        var delta = 0
        var searchStart = line.startIndex
        while let r = line.range(of: openToken, range: searchStart..<line.endIndex) {
            delta += 1
            searchStart = r.upperBound
        }
        searchStart = line.startIndex
        while let r = line.range(of: closeToken, range: searchStart..<line.endIndex) {
            delta -= 1
            searchStart = r.upperBound
        }
        return delta
    }

    private static func isEscaped(_ chars: [Character], at idx: Int) -> Bool {
        var count = 0
        var k = idx - 1
        while k >= 0 && chars[k] == "\\" {
            count += 1
            k -= 1
        }
        return (count % 2) == 1
    }

    private static func containsUnescapedDollar(_ str: String) -> Bool {
        guard str.contains("$") else { return false }
        let chars = Array(str)
        for i in 0..<chars.count {
            if chars[i] == "$" && !isEscaped(chars, at: i) {
                return true
            }
        }
        return false
    }

    public static func stripSingleOuterMathDelimiter(_ raw: String, allowSingleDollar: Bool = false) -> String {
        let s = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !s.isEmpty else { return "" }
        if s.hasPrefix("$$") && s.hasSuffix("$$") && s.count > 4 {
            let inner = String(s.dropFirst(2).dropLast(2))
            if !inner.contains("$$") {
                return inner.trimmingCharacters(in: .whitespacesAndNewlines)
            }
        }
        if s.hasPrefix(#"\["#) && s.hasSuffix(#"\]"#) && s.count > 4 {
            let inner = String(s.dropFirst(2).dropLast(2))
            if !inner.contains(#"\]"#) {
                return inner.trimmingCharacters(in: .whitespacesAndNewlines)
            }
        }
        if s.hasPrefix(#"\("#) && s.hasSuffix(#"\)"#) && s.count > 4 {
            let inner = String(s.dropFirst(2).dropLast(2))
            if !inner.contains(#"\)"#) {
                return inner.trimmingCharacters(in: .whitespacesAndNewlines)
            }
        }
        if allowSingleDollar && s.hasPrefix("$") && s.hasSuffix("$") && !s.hasPrefix("$$") && s.count > 2 {
            let inner = String(s.dropFirst().dropLast())
            if !containsUnescapedDollar(inner) {
                return inner.trimmingCharacters(in: .whitespacesAndNewlines)
            }
        }
        return s
    }

    public static func hasRenderableLatexMath(_ code: String) -> Bool {
        guard !code.isEmpty else { return false }
        if code.contains("$$") || code.contains(#"\["#) || code.contains(#"\("#) {
            return true
        }
        if let regex = renderableMathEnvRegex {
            let ns = code as NSString
            if regex.firstMatch(in: code, range: NSRange(location: 0, length: ns.length)) != nil {
                return true
            }
        }
        return MathSymbolProcessor.splitInlineMathPreservingCodeSpans(in: code).contains { seg in
            if case .math = seg { return true }
            return false
        }
    }

    public static func classifyLatexCodeBlock(_ rawCode: String) -> LatexCodeBlockKind {
        let trimmed = rawCode.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return .plainCode }

        if let docRe = latexDocumentSignalRegex {
            let ns = trimmed as NSString
            if docRe.firstMatch(in: trimmed, range: NSRange(location: 0, length: ns.length)) != nil {
                return hasRenderableLatexMath(trimmed) ? .documentWithMath : .plainCode
            }
        }

        let body = trimmed
            .components(separatedBy: "\n")
            .filter { !$0.trimmingCharacters(in: .whitespaces).hasPrefix("%") }
            .joined(separator: "\n")
            .trimmingCharacters(in: .whitespacesAndNewlines)
        guard !body.isEmpty else { return .plainCode }

        let strippedOuter = stripSingleOuterMathDelimiter(body, allowSingleDollar: true)
        if strippedOuter != body {
            if !containsUnescapedDollar(strippedOuter) && !strippedOuter.isEmpty {
                return .pureFormula(latex: strippedOuter)
            }
            return hasRenderableLatexMath(trimmed) ? .documentWithMath : .plainCode
        }

        if containsUnescapedDollar(body) || body.contains(#"\("#) || body.contains(#"\["#) {
            return hasRenderableLatexMath(trimmed) ? .documentWithMath : .plainCode
        }

        let firstLine = body.split(separator: "\n", maxSplits: 1).first.map(String.init)?.trimmingCharacters(in: .whitespaces) ?? ""
        if matchTopLevelMathEnvOpen(firstLine) != nil {
            return .pureFormula(latex: body)
        }

        let nsBody = body as NSString
        let fullRange = NSRange(location: 0, length: nsBody.length)
        let hasMathSyntax = mathSyntaxSignalRegex?.firstMatch(in: body, range: fullRange) != nil
        let hasAnyEnv = anyBeginEnvRegex?.firstMatch(in: body, range: fullRange) != nil
        if hasMathSyntax && !hasAnyEnv {
            return .pureFormula(latex: body)
        }

        return hasRenderableLatexMath(trimmed) ? .documentWithMath : .plainCode
    }

    public static func safeBacktickFence(for content: String) -> String {
        var maxRun = 2
        if let re = backtickRunRegex {
            let ns = content as NSString
            for m in re.matches(in: content, range: NSRange(location: 0, length: ns.length)) {
                if m.range.length > maxRun { maxRun = m.range.length }
            }
        }
        return String(repeating: "`", count: maxRun + 1)
    }

    private static func stripLatexLineComments(_ str: String) -> String {
        guard str.contains("%") else { return str }
        return str.components(separatedBy: "\n").map { line in
            guard line.contains("%") else { return line }
            let chars = Array(line)
            for i in 0..<chars.count {
                if chars[i] == "%" && !isEscaped(chars, at: i) {
                    return String(chars[0..<i])
                }
            }
            return line
        }.joined(separator: "\n")
    }

    private static func readBalancedBraces(in ns: NSString, from openIdx: Int) -> (content: String, endIdx: Int)? {
        guard openIdx >= 0, openIdx < ns.length, ns.character(at: openIdx) == 0x7B /* { */ else { return nil }
        var depth = 0
        var i = openIdx
        while i < ns.length {
            let ch = ns.character(at: i)
            if ch == 0x5C /* \ */ && i + 1 < ns.length {
                i += 2
                continue
            }
            if ch == 0x7B {
                depth += 1
            } else if ch == 0x7D /* } */ {
                depth -= 1
                if depth == 0 {
                    let content = ns.substring(with: NSRange(location: openIdx + 1, length: i - openIdx - 1))
                    return (content, i + 1)
                }
            }
            i += 1
        }
        return nil
    }

    private static let dynamicRegexCache = OSAllocatedUnfairLock<[String: NSRegularExpression]>(initialState: [:])

    private static func cachedRegex(pattern: String) -> NSRegularExpression? {
        if let existing = dynamicRegexCache.withLock({ $0[pattern] }) {
            return existing
        }
        guard let compiled = try? NSRegularExpression(pattern: pattern) else { return nil }
        dynamicRegexCache.withLock { $0[pattern] = compiled }
        return compiled
    }

    private static func replaceLatexCommandOneArg(_ str: String, cmdPattern: String, formatter: (String) -> String) -> String {
        guard let re = cachedRegex(pattern: #"\\(?:"# + cmdPattern + #")\*?(?:\[[^\]]*\])?\s*\{"#) else {
            return str
        }
        let ns = str as NSString
        var out = ""
        var cursor = 0
        while cursor < ns.length {
            guard let m = re.firstMatch(in: str, range: NSRange(location: cursor, length: ns.length - cursor)) else {
                break
            }
            if m.range.location > cursor {
                out += ns.substring(with: NSRange(location: cursor, length: m.range.location - cursor))
            }
            let braceStart = m.range.location + m.range.length - 1
            if let parsed = readBalancedBraces(in: ns, from: braceStart) {
                out += formatter(parsed.content)
                cursor = parsed.endIdx
            } else {
                out += ns.substring(with: m.range)
                cursor = m.range.location + m.range.length
            }
        }
        if cursor < ns.length {
            out += ns.substring(from: cursor)
        }
        return out
    }

    private static func isSafeWebUrl(_ url: String) -> Bool {
        let lower = url.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return lower.hasPrefix("https://") || lower.hasPrefix("http://")
    }

    private static func replaceLatexHrefCommand(_ str: String) -> String {
        guard str.contains(#"\href"#), let re = hrefOpenRegex else { return str }
        let ns = str as NSString
        var out = ""
        var cursor = 0
        while cursor < ns.length {
            guard let m = re.firstMatch(in: str, range: NSRange(location: cursor, length: ns.length - cursor)) else {
                break
            }
            if m.range.location > cursor {
                out += ns.substring(with: NSRange(location: cursor, length: m.range.location - cursor))
            }
            let braceStart = m.range.location + m.range.length - 1
            guard let first = readBalancedBraces(in: ns, from: braceStart) else {
                out += ns.substring(with: m.range)
                cursor = m.range.location + m.range.length
                continue
            }
            var nextPos = first.endIdx
            while nextPos < ns.length {
                let c = ns.character(at: nextPos)
                if c == 0x20 || c == 0x09 || c == 0x0A || c == 0x0D {
                    nextPos += 1
                } else {
                    break
                }
            }
            guard let second = readBalancedBraces(in: ns, from: nextPos) else {
                out += ns.substring(with: NSRange(location: m.range.location, length: first.endIdx - m.range.location))
                cursor = first.endIdx
                continue
            }
            let url = first.content.trimmingCharacters(in: .whitespacesAndNewlines)
            let labelRaw = second.content.trimmingCharacters(in: .whitespacesAndNewlines)
            let label = labelRaw.isEmpty ? url : labelRaw
            out += isSafeWebUrl(url) ? "[\(label)](\(url))" : label
            cursor = second.endIdx
        }
        if cursor < ns.length {
            out += ns.substring(from: cursor)
        }
        return out
    }

    private static func extractLatexHeaderField(_ preamble: String, cmdName: String) -> String {
        guard let re = cachedRegex(pattern: #"\\"# + cmdName + #"(?:\[[^\]]*\])?\s*\{"#) else {
            return ""
        }
        let ns = preamble as NSString
        guard let m = re.firstMatch(in: preamble, range: NSRange(location: 0, length: ns.length)) else { return "" }
        let braceStart = m.range.location + m.range.length - 1
        guard let parsed = readBalancedBraces(in: ns, from: braceStart) else { return "" }
        var s = parsed.content.replacingOccurrences(of: #"\\"#, with: " ")
        if let fmtRe = headerFormattingRegex {
            s = fmtRe.stringByReplacingMatches(in: s, range: NSRange(location: 0, length: (s as NSString).length), withTemplate: "")
        }
        s = s.replacingOccurrences(of: "{", with: "").replacingOccurrences(of: "}", with: "")
        if let wsRe = whitespaceCollapseRegex {
            s = wsRe.stringByReplacingMatches(in: s, range: NSRange(location: 0, length: (s as NSString).length), withTemplate: " ")
        }
        return s.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private static func replaceMatches(in text: String, regex: NSRegularExpression?, transform: (NSTextCheckingResult, NSString) -> String) -> String {
        guard let regex else { return text }
        let ns = text as NSString
        let matches = regex.matches(in: text, range: NSRange(location: 0, length: ns.length))
        guard !matches.isEmpty else { return text }
        var result = text
        for m in matches.reversed() {
            let rep = transform(m, ns)
            result = (result as NSString).replacingCharacters(in: m.range, with: rep)
        }
        return result
    }

    private static func convertListEnv(_ src: String, envName: String) -> String {
        guard let re = cachedRegex(pattern: #"\\begin\{"# + envName + #"\}(?:\[[^\]]*\])?([\s\S]*?)\\end\{"# + envName + #"\}"#),
              let itemRe = itemSplitRegex else {
            return src
        }
        return replaceMatches(in: src, regex: re) { m, ns in
            let inner = ns.substring(with: m.range(at: 1))
            let nsInner = inner as NSString
            let items = itemRe.matches(in: inner, range: NSRange(location: 0, length: nsInner.length))
            guard !items.isEmpty else { return inner }
            var outLines: [String] = []
            var itemNum = 1
            for idx in 0..<items.count {
                let item = items[idx]
                let labelRange = item.range(at: 1)
                let label = labelRange.location != NSNotFound ? nsInner.substring(with: labelRange).trimmingCharacters(in: .whitespacesAndNewlines) : ""
                let bodyStart = item.range.location + item.range.length
                let bodyEnd = (idx + 1 < items.count) ? items[idx + 1].range.location : nsInner.length
                let rawBody = nsInner.substring(with: NSRange(location: bodyStart, length: max(0, bodyEnd - bodyStart)))
                let itemBody = rawBody
                    .trimmingCharacters(in: .whitespacesAndNewlines)
                    .components(separatedBy: .newlines)
                    .map { $0.trimmingCharacters(in: .whitespaces) }
                    .filter { !$0.isEmpty }
                    .joined(separator: " ")
                if itemBody.isEmpty && label.isEmpty { continue }
                let prefix = (envName == "enumerate") ? "\(itemNum). " : "- "
                if envName == "enumerate" { itemNum += 1 }
                let labelMd = label.isEmpty ? "" : "**\(label)** "
                outLines.append("\(prefix)\(labelMd)\(itemBody)")
            }
            return outLines.isEmpty ? "" : "\n\n\(outLines.joined(separator: "\n"))\n\n"
        }
    }

    /// Converts a `.tex`/`.latex` document or snippet into clean Markdown with preserved KaTeX math.
    public static func toMarkdown(_ rawTex: String) -> String {
        let normalized = rawTex
            .replacingOccurrences(of: "\r\n", with: "\n")
            .replacingOccurrences(of: "\r", with: "\n")
        guard !normalized.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else { return "" }

        var preamble = ""
        var body = normalized
        if let startRange = normalized.range(of: #"\begin{document}"#) {
            preamble = String(normalized[..<startRange.lowerBound]).trimmingCharacters(in: .whitespacesAndNewlines)
            let afterStart = String(normalized[startRange.upperBound...])
            if let endRange = afterStart.range(of: #"\end{document}"#) {
                body = String(afterStart[..<endRange.lowerBound])
            } else {
                body = afterStart
            }
        }

        var outParts: [String] = []
        if !preamble.isEmpty {
            let safePreamble = preamble.components(separatedBy: "\n").map { ln -> String in
                let t = ln.trimmingCharacters(in: .whitespaces)
                return (t == "---" || t == "...") ? "% \(t)" : ln
            }.joined(separator: "\n")
            outParts.append("---\n\(safePreamble)\n---")

            let title = extractLatexHeaderField(preamble, cmdName: "title")
            let author = extractLatexHeaderField(preamble, cmdName: "author")
            let date = extractLatexHeaderField(preamble, cmdName: "date")
            if !title.isEmpty { outParts.append("# \(title)") }
            var meta: [String] = []
            if !author.isEmpty { meta.append(author) }
            if !date.isEmpty && date != #"\today"# { meta.append(date) }
            if !meta.isEmpty { outParts.append("*\(meta.joined(separator: " · "))*") }
        }

        var stashedBlocks: [String] = []
        func stashBlock(_ mdBlock: String) -> String {
            let idx = stashedBlocks.count
            stashedBlocks.append(mdBlock)
            return "\n\n\u{E030}TEXBLK\(idx)\u{E031}\n\n"
        }

        // 1. Protect non-KaTeX raw environments
        body = replaceMatches(in: body, regex: rawNonMathEnvRegex) { m, ns in
            let envName = ns.substring(with: m.range(at: 1))
            let full = ns.substring(with: m.range).trimmingCharacters(in: .whitespacesAndNewlines)
            let fence = safeBacktickFence(for: full)
            let lang = (envName == "verbatim" || envName == "lstlisting" || envName == "minted") ? "text" : "tex-raw"
            return stashBlock("\(fence)\(lang)\n\(full)\n\(fence)")
        }

        // 2. Strip unescaped % comments
        body = stripLatexLineComments(body)

        // 3. Protect display math environments & $$...$$ / \[...\]
        body = replaceMatches(in: body, regex: displayMathEnvRegex) { m, ns in
            let inner = ns.substring(with: m.range(at: 1)).trimmingCharacters(in: .whitespacesAndNewlines)
            return inner.isEmpty ? "" : stashBlock("$$\n\(inner)\n$$")
        }
        body = replaceMatches(in: body, regex: blockMathEnvRegex) { m, ns in
            let full = ns.substring(with: m.range).trimmingCharacters(in: .whitespacesAndNewlines)
            return full.isEmpty ? "" : stashBlock("$$\n\(full)\n$$")
        }
        body = replaceMatches(in: body, regex: doubleDollarBlockRegex) { m, ns in
            let inner = ns.substring(with: m.range(at: 1)).trimmingCharacters(in: .whitespacesAndNewlines)
            return inner.isEmpty ? "" : stashBlock("$$\n\(inner)\n$$")
        }
        body = replaceMatches(in: body, regex: bracketBlockRegex) { m, ns in
            let inner = ns.substring(with: m.range(at: 1)).trimmingCharacters(in: .whitespacesAndNewlines)
            return inner.isEmpty ? "" : stashBlock("$$\n\(inner)\n$$")
        }

        // 4. Protect inline math before prose transforms
        var stashedInline: [String] = []
        func stashInline(_ raw: String) -> String {
            let idx = stashedInline.count
            stashedInline.append(raw)
            return "\u{E032}TEXINL\(idx)\u{E033}"
        }
        let segs = MathSymbolProcessor.splitInlineMathPreservingCodeSpans(in: body)
        if segs.contains(where: { if case .math = $0 { return true }; return false }) {
            var rebuilt = ""
            rebuilt.reserveCapacity(body.count)
            for seg in segs {
                switch seg {
                case .text(let s):
                    rebuilt.append(s)
                case .math(let latex, let isDisplay):
                    let t = latex.trimmingCharacters(in: .whitespacesAndNewlines)
                    if !t.isEmpty {
                        rebuilt.append(isDisplay ? stashBlock("$$\n\(t)\n$$") : stashInline("$\(t)$"))
                    }
                }
            }
            body = rebuilt
        }

        // 5. Prose structure conversion
        if let re = wrapperEnvRegex {
            body = re.stringByReplacingMatches(in: body, range: NSRange(location: 0, length: (body as NSString).length), withTemplate: "\n")
        }

        body = replaceMatches(in: body, regex: calloutEnvRegex) { m, ns in
            let envRaw = ns.substring(with: m.range(at: 1))
            let optRange = m.range(at: 2)
            let optTitle = optRange.location != NSNotFound ? ns.substring(with: optRange).trimmingCharacters(in: .whitespacesAndNewlines) : ""
            let inner = ns.substring(with: m.range(at: 3)).trimmingCharacters(in: .whitespacesAndNewlines)
            let baseTitle = calloutTitles[envRaw.lowercased()] ?? envRaw
            let heading: String = {
                if baseTitle.isEmpty { return "" }
                return optTitle.isEmpty ? "**\(baseTitle)**" : "**\(baseTitle) (\(optTitle))**"
            }()
            var quoted: [String] = []
            if !heading.isEmpty { quoted.append("> \(heading)") }
            for ln in inner.components(separatedBy: "\n") {
                let t = ln.trimmingCharacters(in: .whitespaces)
                if t.hasPrefix("\u{E030}TEXBLK") {
                    while let last = quoted.last, last == ">" || last.isEmpty {
                        quoted.removeLast()
                    }
                    if !quoted.isEmpty { quoted.append("") }
                    quoted.append(t)
                    quoted.append("")
                } else if !t.isEmpty {
                    quoted.append("> \(t)")
                } else if let last = quoted.last, last.hasPrefix("> ") {
                    quoted.append(">")
                }
            }
            while let last = quoted.last, last == ">" || last.isEmpty {
                quoted.removeLast()
            }
            return "\n\n\(quoted.joined(separator: "\n"))\n\n"
        }

        for _ in 0..<3 {
            let prev = body
            body = convertListEnv(body, envName: "itemize")
            body = convertListEnv(body, envName: "enumerate")
            body = convertListEnv(body, envName: "description")
            if body == prev { break }
        }

        if let re = noopCommandsRegex {
            body = re.stringByReplacingMatches(in: body, range: NSRange(location: 0, length: (body as NSString).length), withTemplate: "")
        }
        if let re = stripArgCommandsRegex {
            body = re.stringByReplacingMatches(in: body, range: NSRange(location: 0, length: (body as NSString).length), withTemplate: "")
        }
        body = replaceMatches(in: body, regex: includeGraphicsRegex) { m, ns in
            let p = ns.substring(with: m.range(at: 1)).trimmingCharacters(in: .whitespacesAndNewlines)
            return "`[Image: \(p)]`"
        }

        body = replaceLatexCommandOneArg(body, cmdPattern: "part|chapter") { "\n\n# \($0.trimmingCharacters(in: .whitespacesAndNewlines))\n\n" }
        body = replaceLatexCommandOneArg(body, cmdPattern: "section") { "\n\n## \($0.trimmingCharacters(in: .whitespacesAndNewlines))\n\n" }
        body = replaceLatexCommandOneArg(body, cmdPattern: "subsection") { "\n\n### \($0.trimmingCharacters(in: .whitespacesAndNewlines))\n\n" }
        body = replaceLatexCommandOneArg(body, cmdPattern: "subsubsection") { "\n\n#### \($0.trimmingCharacters(in: .whitespacesAndNewlines))\n\n" }
        body = replaceLatexCommandOneArg(body, cmdPattern: "paragraph|subparagraph") { "\n\n**\($0.trimmingCharacters(in: .whitespacesAndNewlines))**\n\n" }

        body = replaceLatexHrefCommand(body)
        for _ in 0..<2 {
            body = replaceLatexCommandOneArg(body, cmdPattern: "textbf|bf") { "**\($0)**" }
            body = replaceLatexCommandOneArg(body, cmdPattern: "textit|emph|it") { "*\($0)*" }
            body = replaceLatexCommandOneArg(body, cmdPattern: "texttt") { "`\($0)`" }
            body = replaceLatexCommandOneArg(body, cmdPattern: "underline") { "<u>\($0)</u>" }
            body = replaceLatexCommandOneArg(body, cmdPattern: "caption") { "\n\n*\($0.trimmingCharacters(in: .whitespacesAndNewlines))*\n\n" }
            body = replaceLatexCommandOneArg(body, cmdPattern: "url") {
                let u = $0.trimmingCharacters(in: .whitespacesAndNewlines)
                return isSafeWebUrl(u) ? "[\(u)](\(u))" : "`\(u)`"
            }
            body = replaceLatexCommandOneArg(body, cmdPattern: "cite[pt]?|textcite|parencite|autocite") { "[\($0.trimmingCharacters(in: .whitespacesAndNewlines))]" }
            body = replaceLatexCommandOneArg(body, cmdPattern: "eqref") { "(\($0.trimmingCharacters(in: .whitespacesAndNewlines)))" }
            body = replaceLatexCommandOneArg(body, cmdPattern: "ref|pageref|autoref|cref|Cref") { "[\($0.trimmingCharacters(in: .whitespacesAndNewlines))]" }
            body = replaceLatexCommandOneArg(body, cmdPattern: "footnote") { " (\($0.trimmingCharacters(in: .whitespacesAndNewlines)))" }
        }

        if let re = escapedPunctRegex {
            body = re.stringByReplacingMatches(in: body, range: NSRange(location: 0, length: (body as NSString).length), withTemplate: "$1")
        }
        if let re = textBackslashRegex {
            body = re.stringByReplacingMatches(in: body, range: NSRange(location: 0, length: (body as NSString).length), withTemplate: #"\\"#)
        }
        body = body
            .replacingOccurrences(of: #"\~"#, with: "~")
            .replacingOccurrences(of: "~", with: " ")
            .replacingOccurrences(of: "---", with: "—")
            .replacingOccurrences(of: "--", with: "–")
            .replacingOccurrences(of: "``", with: "“")
            .replacingOccurrences(of: "''", with: "”")
        if let re = lineBreakRegex {
            body = re.stringByReplacingMatches(in: body, range: NSRange(location: 0, length: (body as NSString).length), withTemplate: "\n")
        }

        // Restore inline math and block placeholders
        if !stashedInline.isEmpty {
            body = replaceMatches(in: body, regex: restoreInlineRegex) { m, ns in
                let idx = Int(ns.substring(with: m.range(at: 1))) ?? -1
                return stashedInline.indices.contains(idx) ? stashedInline[idx] : ""
            }
        }
        if !stashedBlocks.isEmpty {
            body = replaceMatches(in: body, regex: restoreBlockRegex) { m, ns in
                let idx = Int(ns.substring(with: m.range(at: 1))) ?? -1
                return stashedBlocks.indices.contains(idx) ? stashedBlocks[idx] : ""
            }
        }

        if let re = multiNewlineRegex {
            body = re.stringByReplacingMatches(in: body, range: NSRange(location: 0, length: (body as NSString).length), withTemplate: "\n\n")
        }
        let finalBody = body.trimmingCharacters(in: .whitespacesAndNewlines)
        if !finalBody.isEmpty { outParts.append(finalBody) }
        return outParts.joined(separator: "\n\n").trimmingCharacters(in: .whitespacesAndNewlines)
    }
}
