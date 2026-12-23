import SwiftUI

// MARK: - Markdown Parser

public nonisolated enum MarkdownParser {
    private static let alertHeaderRegex = try? NSRegularExpression(
        pattern: #"^\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\](?:\s*(.*))?$"#,
        options: [.caseInsensitive]
    )

    public static func parse(_ text: String) -> [MarkdownBlock] {
        parse(text, startBlockIdx: 0, isStreaming: false)
    }

    public static func parse(_ text: String, startBlockIdx: Int, isStreaming: Bool = false) -> [MarkdownBlock] {
        if text.isEmpty { return [] }
        let normalized = text.contains("\r")
            ? text.replacingOccurrences(of: "\r\n", with: "\n").replacingOccurrences(of: "\r", with: "\n")
            : text
        var blocks: [MarkdownBlock] = []
        var lines = normalized.components(separatedBy: "\n")
        var i = 0
        var blockIdx = startBlockIdx
        
        while i < lines.count {
            let line = lines[i]
            let trimmed = line.trimmingCharacters(in: .whitespaces)
            
            if trimmed.isEmpty {
                i += 1
                continue
            }
            
            // 0. YAML Frontmatter / Marp configuration at beginning of document
            if blockIdx == 0 {
                if trimmed == "---" {
                    var endIdx = i + 1
                    var foundEnd = false
                    while endIdx < lines.count {
                        let t = lines[endIdx].trimmingCharacters(in: .whitespaces)
                        if t == "---" || t == "..." {
                            foundEnd = true
                            break
                        }
                        endIdx += 1
                    }
                    if foundEnd && endIdx > i + 1 {
                        let fmLines = lines[(i + 1)..<endIdx]
                        let raw = fmLines.joined(separator: "\n")
                        blocks.append(.frontmatter(id: "block-\(blockIdx)", rawContent: raw, lineCount: endIdx - i + 1))
                        blockIdx += 1
                        i = endIdx + 1
                        continue
                    }
                } else if trimmed.hasPrefix("marp:") || (trimmed.contains(":") && (trimmed.hasPrefix("theme:") || trimmed.hasPrefix("style:"))) {
                    var endIdx = i + 1
                    var foundEnd = false
                    while endIdx < min(lines.count, i + 100) {
                        let t = lines[endIdx].trimmingCharacters(in: .whitespaces)
                        if t == "---" {
                            foundEnd = true
                            break
                        }
                        if t.hasPrefix("# ") || t.hasPrefix("## ") {
                            break
                        }
                        endIdx += 1
                    }
                    if foundEnd {
                        let fmLines = lines[i..<endIdx]
                        let raw = fmLines.joined(separator: "\n")
                        blocks.append(.frontmatter(id: "block-\(blockIdx)", rawContent: raw, lineCount: endIdx - i + 1))
                        blockIdx += 1
                        i = endIdx + 1
                        continue
                    }
                }
            }
            
            // HTML <style>...</style> Block
            if Self.isStyleTagStart(trimmed) {
                let startIndex = i
                var styleLines: [String] = []
                var endFound = false
                while i < lines.count {
                    let sLine = lines[i]
                    styleLines.append(sLine)
                    if sLine.lowercased().contains("</style>") {
                        endFound = true
                        i += 1
                        break
                    }
                    i += 1
                }
                if endFound {
                    let raw = styleLines.joined(separator: "\n")
                    blocks.append(.frontmatter(id: "block-\(blockIdx)", rawContent: raw, lineCount: styleLines.count))
                    blockIdx += 1
                    continue
                }
                i = startIndex
            }
            
            // Fenced code block or Carousel
            if trimmed.hasPrefix("```") || trimmed.hasPrefix("~~~") {
                let fenceChar = trimmed.first!
                var fenceCount = 0
                for ch in trimmed {
                    if ch == fenceChar { fenceCount += 1 } else { break }
                }
                if fenceCount >= 3 {
                    let fence = String(repeating: fenceChar, count: fenceCount)
                    let info = String(trimmed.dropFirst(fenceCount)).trimmingCharacters(in: .whitespaces)
                    var codeLines: [String] = []
                    i += 1
                    while i < lines.count {
                        let curTrimmed = lines[i].trimmingCharacters(in: .whitespaces)
                        if curTrimmed.hasPrefix(fence) {
                            i += 1
                            break
                        }
                        codeLines.append(lines[i])
                        i += 1
                    }
                    
                    let cleanLang = info.lowercased()
                    if cleanLang == "carousel" {
                        let slides = parseCarouselSlides(codeLines, blockIdx: blockIdx)
                        if !slides.isEmpty {
                            blocks.append(.carousel(id: "block-\(blockIdx)", slides: slides))
                            blockIdx += 1
                            continue
                        }
                    }
                    
                    blocks.append(.codeBlock(id: "block-\(blockIdx)", lang: info, code: codeLines.joined(separator: "\n")))
                    blockIdx += 1
                    continue
                }
            }
            
            // Single-line display math block: $$ ... $$ or \[ ... \]
            if (trimmed.hasPrefix("$$") && trimmed.hasSuffix("$$") && trimmed.count > 4 && !trimmed.dropFirst(2).dropLast(2).contains("$$")) ||
               (trimmed.hasPrefix(#"\["#) && trimmed.hasSuffix(#"\]"#) && trimmed.count > 4 && !trimmed.dropFirst(2).dropLast(2).contains(#"\]"#)) {
                let inner = String(trimmed.dropFirst(2).dropLast(2)).trimmingCharacters(in: .whitespacesAndNewlines)
                if !inner.isEmpty {
                    blocks.append(.mathBlock(id: "block-\(blockIdx)", latex: inner))
                    blockIdx += 1
                    i += 1
                    continue
                }
            }
            
            // Multi-line display math block: $$ ... $$ or \[ ... \]
            if (trimmed.hasPrefix("$$") && (trimmed == "$$" || !trimmed.dropFirst(2).contains("$$"))) ||
               (trimmed.hasPrefix(#"\["#) && !trimmed.dropFirst(2).contains(#"\]"#)) {
                let openToken = trimmed.hasPrefix("$$") ? "$$" : #"\["#
                let closeToken = trimmed.hasPrefix("$$") ? "$$" : #"\]"#
                var mathLines: [String] = [line]
                var trailingAfterClose = ""
                i += 1
                while i < lines.count {
                    let curLine = lines[i]
                    i += 1
                    if let closeRange = findUnescapedToken(closeToken, in: curLine) {
                        let beforeClose = String(curLine[..<closeRange.lowerBound])
                        let afterClose = String(curLine[closeRange.upperBound...]).trimmingCharacters(in: .whitespaces)
                        mathLines.append(beforeClose + closeToken)
                        trailingAfterClose = afterClose
                        break
                    }
                    mathLines.append(curLine)
                }
                var inner = mathLines.joined(separator: "\n").trimmingCharacters(in: .whitespacesAndNewlines)
                if inner.hasPrefix(openToken) {
                    inner = String(inner.dropFirst(openToken.count))
                }
                if inner.hasSuffix(closeToken) {
                    inner = String(inner.dropLast(closeToken.count))
                }
                inner = inner.trimmingCharacters(in: .whitespacesAndNewlines)
                if !inner.isEmpty {
                    blocks.append(.mathBlock(id: "block-\(blockIdx)", latex: inner))
                    blockIdx += 1
                }
                if !trailingAfterClose.isEmpty {
                    let trailingBlocks = splitParagraphIntoBlocks(text: trailingAfterClose, blockIdx: &blockIdx)
                    blocks.append(contentsOf: trailingBlocks)
                }
                continue
            }

            // Bare top-level LaTeX math environment (\begin{equation}, \begin{align}, etc.)
            if let bareMathEnv = LaTeXDocumentConverter.matchTopLevelMathEnvOpen(trimmed) {
                var depth = LaTeXDocumentConverter.countMathEnvDelta(in: line, envName: bareMathEnv)
                var envLines: [String] = [line]
                i += 1
                while i < lines.count && depth > 0 {
                    let curLine = lines[i]
                    envLines.append(curLine)
                    depth += LaTeXDocumentConverter.countMathEnvDelta(in: curLine, envName: bareMathEnv)
                    i += 1
                }
                let rawEnv = envLines.joined(separator: "\n").trimmingCharacters(in: .whitespacesAndNewlines)
                if !rawEnv.isEmpty {
                    blocks.append(.mathBlock(id: "block-\(blockIdx)", latex: rawEnv))
                    blockIdx += 1
                }
                continue
            }
            
            // Divider
            if trimmed == "---" || trimmed == "***" || trimmed == "___" {
                blocks.append(.divider(id: "block-\(blockIdx)"))
                blockIdx += 1
                i += 1
                continue
            }
            
            // Headings
            if trimmed.hasPrefix("#") {
                var level = 0
                for ch in trimmed {
                    if ch == "#" { level += 1 } else { break }
                }
                if level <= 6 && trimmed.count > level && trimmed[trimmed.index(trimmed.startIndex, offsetBy: level)] == " " {
                    let hText = String(trimmed.dropFirst(level + 1)).trimmingCharacters(in: .whitespaces)
                    blocks.append(.heading(id: "block-\(blockIdx)", level: level, text: hText))
                    blockIdx += 1
                    i += 1
                    continue
                }
            }

            // HTML <details>...</details> Collapsible Block
            if MarkdownDetailsScanner.isDetailsTagStart(trimmed),
               let parsedDetails = MarkdownDetailsScanner.parseBlock(lines: lines, startIndex: i, allowUnclosed: isStreaming) {
                blocks.append(.details(
                    id: "block-\(blockIdx)",
                    summary: parsedDetails.summary,
                    content: parsedDetails.content,
                    isOpen: parsedDetails.isOpen,
                    isClosed: parsedDetails.isClosed
                ))
                blockIdx += 1
                if !parsedDetails.trailingTextAfterClose.isEmpty {
                    lines[parsedDetails.endLineIndex] = parsedDetails.trailingTextAfterClose
                    i = parsedDetails.endLineIndex
                } else {
                    i = parsedDetails.endLineIndex + 1
                }
                continue
            }
            
            // Table (with or without outer pipes when followed by separator row)
            let isOuterPipeTable = trimmed.hasPrefix("|") && trimmed.hasSuffix("|") && trimmed.contains("|")
            let isPipeLessTable = !isOuterPipeTable && trimmed.contains("|") && (i + 1 < lines.count) && isTableSeparatorLine(lines[i + 1])
            if isOuterPipeTable || isPipeLessTable {
                let startIndex = i
                var tableLines: [String] = []
                while i < lines.count {
                    let tLine = lines[i].trimmingCharacters(in: .whitespaces)
                    if (tLine.hasPrefix("|") && tLine.hasSuffix("|")) || (isPipeLessTable && !tLine.isEmpty && tLine.contains("|")) {
                        tableLines.append(tLine)
                        i += 1
                    } else {
                        break
                    }
                }
                if tableLines.count >= 2 {
                    let parseRow = { (rowStr: String) -> [String] in
                        let placeholder = "\u{E000}"
                        var sanitized = rowStr.replacingOccurrences(of: "\\|", with: placeholder).trimmingCharacters(in: .whitespaces)
                        if sanitized.hasPrefix("|") { sanitized.removeFirst() }
                        if sanitized.hasSuffix("|") { sanitized.removeLast() }
                        let parts = sanitized.split(separator: "|", omittingEmptySubsequences: false)
                        return parts.map {
                            String($0)
                                .replacingOccurrences(of: placeholder, with: "|")
                                .trimmingCharacters(in: .whitespaces)
                        }
                    }
                    let isSeparatorRow = { (cells: [String]) -> Bool in
                        guard !cells.isEmpty else { return false }
                        return cells.allSatisfy { cell in
                            let t = cell.trimmingCharacters(in: .whitespaces)
                            guard !t.isEmpty else { return false }
                            return t.allSatisfy { $0 == "-" || $0 == ":" }
                        }
                    }
                    let parseAlignments = { (cells: [String]) -> [TableColumnAlignment] in
                        return cells.map { cell in
                            let t = cell.trimmingCharacters(in: .whitespaces)
                            let hasLeft = t.hasPrefix(":")
                            let hasRight = t.hasSuffix(":")
                            if hasLeft && hasRight {
                                return .center
                            } else if hasRight {
                                return .trailing
                            } else {
                                return .leading
                            }
                        }
                    }
                    
                    let headers = parseRow(tableLines[0])
                    var alignments: [TableColumnAlignment] = []
                    var rows: [[String]] = []
                    for rowIdx in 1..<tableLines.count {
                        let r = parseRow(tableLines[rowIdx])
                        if isSeparatorRow(r) {
                            if alignments.isEmpty {
                                alignments = parseAlignments(r)
                            }
                            continue
                        }
                        rows.append(r)
                    }
                    blocks.append(.table(id: "block-\(blockIdx)", headers: headers, rows: rows, alignments: alignments))
                    blockIdx += 1
                    continue
                }
                i = startIndex
            }
            
            // Bullet or list (- , * , + , • )
            if isBulletListItem(trimmed) {
                var listItems: [(text: String, indent: Int)] = []
                while i < lines.count {
                    let rawLine = lines[i]
                    let lLine = rawLine.trimmingCharacters(in: .whitespaces)
                    if isBulletListItem(lLine) {
                        listItems.append((
                            text: String(lLine.dropFirst(2)).trimmingCharacters(in: .whitespaces),
                            indent: bulletIndentLevel(of: rawLine)
                        ))
                        i += 1
                    } else {
                        break
                    }
                }
                appendListOrSplitImages(listItems, into: &blocks, blockIdx: &blockIdx)
                continue
            }
            
            // Ordered list: 1. or 1)
            if let match = parseOrderedListItem(trimmed) {
                var listItems: [String] = [match.content]
                let startNumber = match.number
                i += 1
                while i < lines.count {
                    let lLine = lines[i].trimmingCharacters(in: .whitespaces)
                    if let nextMatch = parseOrderedListItem(lLine) {
                        listItems.append(nextMatch.content)
                        i += 1
                    } else {
                        break
                    }
                }
                appendOrderedListOrSplitImages(startIndex: startNumber, listItems: listItems, into: &blocks, blockIdx: &blockIdx)
                continue
            }
            
            // Standalone image line: ![alt](url), [![alt](thumb)](url), MEDIA:url
            if let img = parseStandaloneImage(trimmed) {
                blocks.append(.image(id: "block-\(blockIdx)", alt: img.alt, url: img.url))
                blockIdx += 1
                i += 1
                continue
            }
            
            // Standalone agent embed line: <agent-embed src="..."></agent-embed>
            if let embedSrc = parseStandaloneAgentEmbed(trimmed) {
                blocks.append(.agentEmbed(id: "block-\(blockIdx)", src: embedSrc))
                blockIdx += 1
                i += 1
                continue
            }

            // Standalone plugin card line: <plugin-card catalog-id="..."></plugin-card>
            if let catalogId = parseStandalonePluginCard(trimmed) {
                blocks.append(.pluginCard(id: "block-\(blockIdx)", catalogId: catalogId))
                blockIdx += 1
                i += 1
                continue
            }

            // Standalone automation card line: <automation-card sidecar-id="..."></automation-card>
            if let sidecarId = parseStandaloneAutomationCard(trimmed) {
                blocks.append(.automationCard(id: "block-\(blockIdx)", sidecarId: sidecarId))
                blockIdx += 1
                i += 1
                continue
            }
            
            // Blockquote & GitHub Alert (> [!NOTE], > [!TIP], > ...)
            if trimmed.hasPrefix(">") {
                var quoteLines: [String] = []
                while i < lines.count {
                    let curLine = lines[i]
                    let curTrimmed = curLine.trimmingCharacters(in: .whitespaces)
                    if curTrimmed.hasPrefix(">") {
                        var lineWithoutQuote = curTrimmed
                        lineWithoutQuote.removeFirst()
                        if lineWithoutQuote.hasPrefix(" ") {
                            lineWithoutQuote.removeFirst()
                        }
                        quoteLines.append(lineWithoutQuote)
                        i += 1
                    } else {
                        break
                    }
                }
                
                if !quoteLines.isEmpty {
                    let firstLine = quoteLines[0].trimmingCharacters(in: .whitespaces)
                    if let regex = Self.alertHeaderRegex,
                       let match = regex.firstMatch(in: firstLine, options: [], range: NSRange(location: 0, length: (firstLine as NSString).length)) {
                        let nsFirstLine = firstLine as NSString
                        let tag = nsFirstLine.substring(with: match.range(at: 1)).lowercased()
                        let alertType: MarkdownAlertType = {
                            switch tag {
                            case "tip": return .tip
                            case "important": return .important
                            case "warning": return .warning
                            case "caution": return .caution
                            default: return .note
                            }
                        }()
                        
                        var remainder = ""
                        if match.numberOfRanges > 2 && match.range(at: 2).location != NSNotFound {
                            remainder = nsFirstLine.substring(with: match.range(at: 2)).trimmingCharacters(in: .whitespaces)
                        }
                        
                        var contentLines: [String] = []
                        if !remainder.isEmpty {
                            contentLines.append(remainder)
                        }
                        if quoteLines.count > 1 {
                            contentLines.append(contentsOf: quoteLines.dropFirst())
                        }
                        let innerContent = contentLines.joined(separator: "\n").trimmingCharacters(in: .newlines)
                        blocks.append(.alert(id: "block-\(blockIdx)", type: alertType, content: innerContent))
                        blockIdx += 1
                        continue
                    } else {
                        let innerContent = quoteLines.joined(separator: "\n").trimmingCharacters(in: .newlines)
                        blocks.append(.blockquote(id: "block-\(blockIdx)", content: innerContent))
                        blockIdx += 1
                        continue
                    }
                }
            }
            
            // Paragraph
            var paraLines: [String] = [line]
            var openMathClose = Self.updateOpenDisplayMathToken(in: line, currentCloseToken: nil)
            if let closeTok = openMathClose, !Self.hasClosingMathTokenAhead(lines: lines, from: i + 1, closeToken: closeTok) {
                openMathClose = nil
            }
            i += 1
            while i < lines.count {
                let nextLine = lines[i]
                let nTrimmed = nextLine.trimmingCharacters(in: .whitespaces)
                if let closeTok = openMathClose {
                    if nTrimmed.hasPrefix("```") || nTrimmed.hasPrefix("~~~") {
                        break
                    }
                    paraLines.append(nextLine)
                    openMathClose = Self.updateOpenDisplayMathToken(in: nextLine, currentCloseToken: closeTok)
                    if let stillOpen = openMathClose, !Self.hasClosingMathTokenAhead(lines: lines, from: i + 1, closeToken: stillOpen) {
                        openMathClose = nil
                    }
                    i += 1
                    continue
                }
                if nTrimmed.isEmpty || nTrimmed.hasPrefix(">") || nTrimmed.hasPrefix("```") || nTrimmed.hasPrefix("~~~") || nTrimmed.hasPrefix("$$") || nTrimmed.hasPrefix(#"\["#) || LaTeXDocumentConverter.matchTopLevelMathEnvOpen(nTrimmed) != nil || nTrimmed.hasPrefix("#") || nTrimmed == "---" || nTrimmed == "***" || nTrimmed == "___" || MarkdownDetailsScanner.isDetailsTagStart(nTrimmed) || (nTrimmed.hasPrefix("|") && nTrimmed.hasSuffix("|")) || (nTrimmed.contains("|") && (i + 1 < lines.count) && isTableSeparatorLine(lines[i + 1])) || isBulletListItem(nTrimmed) || parseOrderedListItem(nTrimmed) != nil || parseStandaloneImage(nTrimmed) != nil || parseStandaloneAgentEmbed(nTrimmed) != nil || parseStandalonePluginCard(nTrimmed) != nil || parseStandaloneAutomationCard(nTrimmed) != nil {
                    break
                }
                paraLines.append(nextLine)
                openMathClose = Self.updateOpenDisplayMathToken(in: nextLine, currentCloseToken: nil)
                if let closeTok = openMathClose, !Self.hasClosingMathTokenAhead(lines: lines, from: i + 1, closeToken: closeTok) {
                    openMathClose = nil
                }
                i += 1
            }
            let paraText = paraLines.joined(separator: "\n")
            let split = splitParagraphIntoBlocks(text: paraText, blockIdx: &blockIdx)
            blocks.append(contentsOf: split)
        }
        
        return blocks
    }
    
    // MARK: - Image syntax

    private static let wrappingURLChars = CharacterSet(charactersIn: "`\"'()[]<>")

    private static func cleanImageURL(_ raw: String) -> String {
        raw.trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: wrappingURLChars)
    }

    private static func codeSpanIndexSet(in text: String) -> IndexSet {
        MarkdownContentView.codeSpanIndexSet(in: text)
    }

    static func findImages(in text: String) -> [(alt: String, url: String, range: NSRange)] {
        guard !text.isEmpty,
              text.contains("![") || text.range(of: "MEDIA:", options: .caseInsensitive) != nil else {
            return []
        }
        let codeSpans = text.contains("`") ? codeSpanIndexSet(in: text) : IndexSet()
        return MarkdownImageScanner.findImages(in: text, excluding: codeSpans).map {
            (alt: $0.alt, url: $0.url, range: $0.range)
        }
    }
    
    static func parseStandaloneImage(_ trimmed: String) -> (alt: String, url: String)? {
        let images = findImages(in: trimmed)
        guard images.count == 1 else { return nil }
        let img = images[0]
        let ns = trimmed as NSString
        let before = ns.substring(to: img.range.location)
        let afterStart = img.range.location + img.range.length
        let after = afterStart < ns.length ? ns.substring(from: afterStart) : ""
        guard before.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
              after.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            return nil
        }
        return (img.alt, img.url)
    }
    
    // MARK: - Agent Embed syntax (<agent-embed src="..."></agent-embed>)
    
    private static let agentEmbedRegex = try? NSRegularExpression(
        pattern: #"<agent-embed\b[^>]*?\bsrc=["']([^"']+)["'][^>]*>(?:\s*<\/agent-embed>)?"#,
        options: [.caseInsensitive]
    )
    
    private static func decodeHtmlAttributeEntities(_ raw: String) -> String {
        guard raw.contains("&") else { return raw }
        return raw
            .replacingOccurrences(of: "&quot;", with: "\"")
            .replacingOccurrences(of: "&#039;", with: "'")
            .replacingOccurrences(of: "&#39;", with: "'")
            .replacingOccurrences(of: "&apos;", with: "'")
            .replacingOccurrences(of: "&lt;", with: "<")
            .replacingOccurrences(of: "&gt;", with: ">")
            .replacingOccurrences(of: "&amp;", with: "&")
    }

    static func findAgentEmbeds(in text: String) -> [(src: String, range: NSRange)] {
        guard text.range(of: "agent-embed", options: .caseInsensitive) != nil,
              let regex = agentEmbedRegex else { return [] }
        let ns = text as NSString
        let full = NSRange(location: 0, length: ns.length)
        let codeSpans = text.contains("`") ? codeSpanIndexSet(in: text) : IndexSet()
        var results: [(src: String, range: NSRange)] = []
        
        for match in regex.matches(in: text, range: full) {
            let range = match.range
            guard range.location != NSNotFound, range.length > 0 else { continue }
            if !codeSpans.intersection(IndexSet(integersIn: range.location ..< (range.location + range.length))).isEmpty {
                continue
            }
            if match.numberOfRanges > 1 {
                let srcRange = match.range(at: 1)
                if srcRange.location != NSNotFound {
                    let rawSrc = decodeHtmlAttributeEntities(
                        ns.substring(with: srcRange).trimmingCharacters(in: .whitespacesAndNewlines)
                    )
                    let cleanSrc = cleanImageURL(rawSrc)
                    if !cleanSrc.isEmpty {
                        results.append((src: cleanSrc, range: range))
                    }
                }
            }
        }
        return results
    }
    
    static func parseStandaloneAgentEmbed(_ trimmed: String) -> String? {
        let embeds = findAgentEmbeds(in: trimmed)
        guard embeds.count == 1 else { return nil }
        let embed = embeds[0]
        let ns = trimmed as NSString
        let before = ns.substring(to: embed.range.location)
        let afterStart = embed.range.location + embed.range.length
        let after = afterStart < ns.length ? ns.substring(from: afterStart) : ""
        guard before.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
              after.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            return nil
        }
        return embed.src
    }
    
    // MARK: - Plugin Card syntax (<plugin-card catalog-id="..."></plugin-card>)

    private static let pluginCardRegex = try? NSRegularExpression(
        pattern: #"<plugin-card\b[^>]*?\bcatalog-id=["']([^"']+)["'][^>]*>(?:\s*<\/plugin-card>)?"#,
        options: [.caseInsensitive]
    )

    static func findPluginCards(in text: String) -> [(catalogId: String, range: NSRange)] {
        guard text.range(of: "plugin-card", options: .caseInsensitive) != nil, let regex = pluginCardRegex else { return [] }
        let ns = text as NSString
        let full = NSRange(location: 0, length: ns.length)
        let codeSpans = text.contains("`") ? codeSpanIndexSet(in: text) : IndexSet()
        var results: [(catalogId: String, range: NSRange)] = []

        for match in regex.matches(in: text, range: full) {
            let range = match.range
            guard range.location != NSNotFound, range.length > 0 else { continue }
            if !codeSpans.intersection(IndexSet(integersIn: range.location ..< (range.location + range.length))).isEmpty {
                continue
            }
            if match.numberOfRanges > 1 {
                let idRange = match.range(at: 1)
                if idRange.location != NSNotFound {
                    let catalogId = ns.substring(with: idRange).trimmingCharacters(in: .whitespacesAndNewlines)
                    if !catalogId.isEmpty {
                        results.append((catalogId: catalogId, range: range))
                    }
                }
            }
        }
        return results
    }

    static func parseStandalonePluginCard(_ trimmed: String) -> String? {
        let cards = findPluginCards(in: trimmed)
        guard cards.count == 1 else { return nil }
        let card = cards[0]
        let ns = trimmed as NSString
        let before = ns.substring(to: card.range.location)
        let afterStart = card.range.location + card.range.length
        let after = afterStart < ns.length ? ns.substring(from: afterStart) : ""
        guard before.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
              after.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            return nil
        }
        return card.catalogId
    }

    // MARK: - Automation Card syntax (<automation-card sidecar-id="..."></automation-card>)

    private static let automationCardRegex = try? NSRegularExpression(
        pattern: #"<automation-card\b[^>]*?\bsidecar-id=["']([^"']+)["'][^>]*>(?:\s*<\/automation-card>)?"#,
        options: [.caseInsensitive]
    )

    static func findAutomationCards(in text: String) -> [(sidecarId: String, range: NSRange)] {
        guard text.range(of: "automation-card", options: .caseInsensitive) != nil, let regex = automationCardRegex else { return [] }
        let ns = text as NSString
        let full = NSRange(location: 0, length: ns.length)
        let codeSpans = text.contains("`") ? codeSpanIndexSet(in: text) : IndexSet()
        var results: [(sidecarId: String, range: NSRange)] = []

        for match in regex.matches(in: text, range: full) {
            let range = match.range
            guard range.location != NSNotFound, range.length > 0 else { continue }
            if !codeSpans.intersection(IndexSet(integersIn: range.location ..< (range.location + range.length))).isEmpty {
                continue
            }
            if match.numberOfRanges > 1 {
                let idRange = match.range(at: 1)
                if idRange.location != NSNotFound {
                    let sidecarId = ns.substring(with: idRange).trimmingCharacters(in: .whitespacesAndNewlines)
                    if !sidecarId.isEmpty {
                        results.append((sidecarId: sidecarId, range: range))
                    }
                }
            }
        }
        return results
    }

    static func parseStandaloneAutomationCard(_ trimmed: String) -> String? {
        let cards = findAutomationCards(in: trimmed)
        guard cards.count == 1 else { return nil }
        let card = cards[0]
        let ns = trimmed as NSString
        let before = ns.substring(to: card.range.location)
        let afterStart = card.range.location + card.range.length
        let after = afterStart < ns.length ? ns.substring(from: afterStart) : ""
        guard before.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
              after.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            return nil
        }
        return card.sidecarId
    }

    // MARK: - Display Math Boundary Helpers

    private static func isEscapedCharacter(at index: Int, in chars: [Character]) -> Bool {
        var count = 0
        var k = index - 1
        while k >= 0 && chars[k] == "\\" {
            count += 1
            k -= 1
        }
        return (count % 2) == 1
    }

    private static func findUnescapedToken(_ token: String, in line: String) -> Range<String.Index>? {
        guard line.contains(token) else { return nil }
        var searchStart = line.startIndex
        while searchStart < line.endIndex,
              let range = line.range(of: token, range: searchStart..<line.endIndex) {
            var backslashCount = 0
            var cursor = range.lowerBound
            while cursor > line.startIndex {
                let prev = line.index(before: cursor)
                if line[prev] == "\\" {
                    backslashCount += 1
                    cursor = prev
                } else {
                    break
                }
            }
            if (backslashCount % 2) == 0 {
                return range
            }
            searchStart = range.upperBound
        }
        return nil
    }

    static func updateOpenDisplayMathToken(in line: String, currentCloseToken: String?) -> String? {
        if currentCloseToken == nil && !line.contains("$$") && !line.contains(#"\["#) {
            return nil
        }
        let chars = Array(line)
        let n = chars.count
        var openClose = currentCloseToken
        var i = 0
        while i < n {
            if openClose == nil && chars[i] == "`" {
                var ticks = 0
                while i + ticks < n && chars[i + ticks] == "`" { ticks += 1 }
                var j = i + ticks
                var closeIdx = -1
                while j < n {
                    if chars[j] == "`" {
                        var run = 0
                        while j + run < n && chars[j + run] == "`" { run += 1 }
                        if run == ticks {
                            closeIdx = j + run
                            break
                        }
                        j += run
                    } else {
                        j += 1
                    }
                }
                i = (closeIdx != -1) ? closeIdx : (i + ticks)
                continue
            }

            if let target = openClose {
                if target == "$$" && i + 1 < n && chars[i] == "$" && chars[i + 1] == "$" && !isEscapedCharacter(at: i, in: chars) {
                    openClose = nil
                    i += 2
                    continue
                }
                if target == #"\]"# && i + 1 < n && chars[i] == "\\" && chars[i + 1] == "]" && !isEscapedCharacter(at: i, in: chars) {
                    openClose = nil
                    i += 2
                    continue
                }
            } else {
                if i + 1 < n && chars[i] == "$" && chars[i + 1] == "$" && !isEscapedCharacter(at: i, in: chars) {
                    openClose = "$$"
                    i += 2
                    continue
                }
                if i + 1 < n && chars[i] == "\\" && chars[i + 1] == "[" && !isEscapedCharacter(at: i, in: chars) {
                    openClose = #"\]"#
                    i += 2
                    continue
                }
            }
            i += 1
        }
        return openClose
    }

    private static func hasClosingMathTokenAhead(lines: [String], from startIndex: Int, closeToken: String) -> Bool {
        guard startIndex < lines.count else { return false }
        for idx in startIndex..<lines.count {
            let trimmed = lines[idx].trimmingCharacters(in: .whitespaces)
            if trimmed.hasPrefix("```") || trimmed.hasPrefix("~~~") {
                return false
            }
            if findUnescapedToken(closeToken, in: lines[idx]) != nil {
                return true
            }
        }
        return false
    }

    private static func findMultilineDisplayMath(in text: String) -> [(latex: String, range: NSRange)] {
        guard text.contains("\n"), text.contains("$$") || text.contains(#"\["#) else { return [] }
        let codeSpans = text.contains("`") ? codeSpanIndexSet(in: text) : IndexSet()
        let utf16 = text.utf16
        var results: [(latex: String, range: NSRange)] = []
        var idx = text.startIndex

        func utf16Offset(_ index: String.Index) -> Int {
            utf16.distance(from: text.startIndex, to: index)
        }

        func isEscaped(_ index: String.Index) -> Bool {
            var count = 0
            var cursor = index
            while cursor > text.startIndex {
                let prev = text.index(before: cursor)
                if text[prev] == "\\" {
                    count += 1
                    cursor = prev
                } else {
                    break
                }
            }
            return (count % 2) == 1
        }

        while idx < text.endIndex {
            let nextIdx = text.index(after: idx)
            guard nextIdx < text.endIndex else { break }
            let ch = text[idx]
            let nextCh = text[nextIdx]
            let closeToken: String?
            if ch == "$" && nextCh == "$" && !isEscaped(idx) {
                closeToken = "$$"
            } else if ch == "\\" && nextCh == "[" && !isEscaped(idx) {
                closeToken = #"\]"#
            } else {
                closeToken = nil
            }
            guard let closeTok = closeToken else {
                idx = nextIdx
                continue
            }
            let openStartOffset = utf16Offset(idx)
            if codeSpans.contains(openStartOffset) {
                idx = text.index(after: nextIdx)
                continue
            }
            let innerStart = text.index(after: nextIdx)
            var searchStart = innerStart
            var matchedCloseRange: Range<String.Index>? = nil
            while searchStart < text.endIndex,
                  let found = text.range(of: closeTok, range: searchStart..<text.endIndex) {
                if !isEscaped(found.lowerBound) {
                    matchedCloseRange = found
                    break
                }
                searchStart = found.upperBound
            }
            guard let closeRange = matchedCloseRange else {
                idx = innerStart
                continue
            }
            let rawInner = String(text[innerStart..<closeRange.lowerBound])
            let trimmedInner = rawInner.trimmingCharacters(in: .whitespacesAndNewlines)
            if rawInner.contains("\n") && !trimmedInner.isEmpty {
                let endOffset = utf16Offset(closeRange.upperBound)
                let range = NSRange(location: openStartOffset, length: endOffset - openStartOffset)
                if codeSpans.intersection(IndexSet(integersIn: range.location..<(range.location + range.length))).isEmpty {
                    results.append((latex: trimmedInner, range: range))
                }
            }
            idx = closeRange.upperBound
        }
        return results
    }

    private enum ParagraphInlineItem {
        case image(alt: String, url: String, range: NSRange)
        case agentEmbed(src: String, range: NSRange)
        case pluginCard(catalogId: String, range: NSRange)
        case automationCard(sidecarId: String, range: NSRange)
        case mathBlock(latex: String, range: NSRange)
        
        var range: NSRange {
            switch self {
            case .image(_, _, let range): return range
            case .agentEmbed(_, let range): return range
            case .pluginCard(_, let range): return range
            case .automationCard(_, let range): return range
            case .mathBlock(_, let range): return range
            }
        }
    }
    
    static func splitParagraphIntoBlocks(text: String, blockIdx: inout Int) -> [MarkdownBlock] {
        let images = findImages(in: text)
        let embeds = findAgentEmbeds(in: text)
        let pluginCards = findPluginCards(in: text)
        let automationCards = findAutomationCards(in: text)
        let multilineMath = findMultilineDisplayMath(in: text)
        
        if images.isEmpty && embeds.isEmpty && pluginCards.isEmpty && automationCards.isEmpty && multilineMath.isEmpty {
            let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !trimmed.isEmpty else { return [] }
            let block = MarkdownBlock.paragraph(id: "block-\(blockIdx)", text: text)
            blockIdx += 1
            return [block]
        }
        
        var allItems: [ParagraphInlineItem] = []
        for img in images {
            allItems.append(.image(alt: img.alt, url: img.url, range: img.range))
        }
        for emb in embeds {
            allItems.append(.agentEmbed(src: emb.src, range: emb.range))
        }
        for card in pluginCards {
            allItems.append(.pluginCard(catalogId: card.catalogId, range: card.range))
        }
        for card in automationCards {
            allItems.append(.automationCard(sidecarId: card.sidecarId, range: card.range))
        }
        for math in multilineMath {
            allItems.append(.mathBlock(latex: math.latex, range: math.range))
        }
        allItems.sort { $0.range.location < $1.range.location }
        
        // Exclude overlapping ranges
        var nonOverlapping: [ParagraphInlineItem] = []
        var occupied = IndexSet()
        for item in allItems {
            let r = item.range
            guard r.location != NSNotFound, r.length > 0 else { continue }
            let indices = IndexSet(integersIn: r.location ..< (r.location + r.length))
            if occupied.intersection(indices).isEmpty {
                occupied.formUnion(indices)
                nonOverlapping.append(item)
            }
        }
        
        var blocks: [MarkdownBlock] = []
        let ns = text as NSString
        var cursor = 0
        
        for item in nonOverlapping {
            if item.range.location > cursor {
                let prefix = ns.substring(with: NSRange(location: cursor, length: item.range.location - cursor))
                let trimmedPrefix = prefix.trimmingCharacters(in: .whitespacesAndNewlines)
                if !trimmedPrefix.isEmpty {
                    blocks.append(.paragraph(id: "block-\(blockIdx)", text: trimmedPrefix))
                    blockIdx += 1
                }
            }
            switch item {
            case .image(let alt, let url, _):
                blocks.append(.image(id: "block-\(blockIdx)", alt: alt, url: url))
            case .agentEmbed(let src, _):
                blocks.append(.agentEmbed(id: "block-\(blockIdx)", src: src))
            case .pluginCard(let catalogId, _):
                blocks.append(.pluginCard(id: "block-\(blockIdx)", catalogId: catalogId))
            case .automationCard(let sidecarId, _):
                blocks.append(.automationCard(id: "block-\(blockIdx)", sidecarId: sidecarId))
            case .mathBlock(let latex, _):
                blocks.append(.mathBlock(id: "block-\(blockIdx)", latex: latex))
            }
            blockIdx += 1
            cursor = item.range.location + item.range.length
        }
        
        if cursor < ns.length {
            let suffix = ns.substring(from: cursor)
            let trimmedSuffix = suffix.trimmingCharacters(in: .whitespacesAndNewlines)
            if !trimmedSuffix.isEmpty {
                blocks.append(.paragraph(id: "block-\(blockIdx)", text: trimmedSuffix))
                blockIdx += 1
            }
        }
        
        return blocks
    }
    
    private static func appendListOrSplitImages(_ listItems: [(text: String, indent: Int)], into blocks: inout [MarkdownBlock], blockIdx: inout Int) {
        var currentPlain: [String] = []
        var currentIndents: [Int] = []
        
        func flushPlainList() {
            guard !currentPlain.isEmpty else { return }
            blocks.append(.list(id: "block-\(blockIdx)", items: currentPlain, indents: currentIndents))
            blockIdx += 1
            currentPlain.removeAll(keepingCapacity: true)
            currentIndents.removeAll(keepingCapacity: true)
        }
        
        for item in listItems {
            if findImages(in: item.text).isEmpty {
                currentPlain.append(item.text)
                currentIndents.append(item.indent)
            } else {
                flushPlainList()
                let split = splitParagraphIntoBlocks(text: item.text, blockIdx: &blockIdx)
                blocks.append(contentsOf: split)
            }
        }
        flushPlainList()
    }
    
    private static func bulletIndentLevel(of rawLine: String) -> Int {
        var spaces = 0
        for ch in rawLine {
            if ch == " " {
                spaces += 1
            } else if ch == "\t" {
                spaces += 2
            } else {
                break
            }
        }
        return min(4, spaces / 2)
    }
    
    private static func isBulletListItem(_ trimmed: String) -> Bool {
        trimmed.hasPrefix("- ") || trimmed.hasPrefix("* ") || trimmed.hasPrefix("+ ") || trimmed.hasPrefix("• ")
    }

    /// Returns `true` only when `trimmed` opens an HTML `<style>` block (`<style>`, `<style ...>`,
    /// or bare `<style` at EOL), excluding prefix lookalikes such as `<styled-components>`,
    /// `<stylesheet>`, or self-closing `<style/>`.
    static func isStyleTagStart(_ trimmed: String) -> Bool {
        let lower = trimmed.lowercased()
        guard lower.hasPrefix("<style") else { return false }
        guard let next = lower.dropFirst(6).first else { return true }
        return next == ">" || next.isWhitespace
    }
    
    private static func isTableSeparatorLine(_ rawLine: String) -> Bool {
        var t = rawLine.trimmingCharacters(in: .whitespaces)
        guard t.contains("|") && t.contains("-") else { return false }
        if t.hasPrefix("|") { t.removeFirst() }
        if t.hasSuffix("|") { t.removeLast() }
        let parts = t.split(separator: "|", omittingEmptySubsequences: false)
        guard parts.count >= 2 else { return false }
        return parts.allSatisfy { cell in
            let c = cell.trimmingCharacters(in: .whitespaces)
            guard !c.isEmpty else { return false }
            let dashCount = c.filter { $0 == "-" }.count
            return dashCount >= 2 && c.allSatisfy { $0 == "-" || $0 == ":" }
        }
    }
    
    static func parseOrderedListItem(_ line: String) -> (number: Int, content: String)? {
        guard let firstByte = line.utf8.first, firstByte >= 0x30 && firstByte <= 0x39 else {
            return nil
        }
        var idx = line.startIndex
        var digitCount = 0
        var number = 0
        while idx < line.endIndex {
            let ch = line[idx]
            guard ch.isASCII, let ascii = ch.asciiValue, ascii >= 0x30, ascii <= 0x39 else { break }
            digitCount += 1
            if digitCount > 9 { return nil }
            number = number * 10 + Int(ascii - 0x30)
            idx = line.index(after: idx)
        }
        guard digitCount >= 1, idx < line.endIndex else { return nil }
        let delim = line[idx]
        guard delim == "." || delim == ")" else { return nil }
        idx = line.index(after: idx)
        guard idx < line.endIndex else { return nil }
        var wsCount = 0
        while idx < line.endIndex, line[idx].isWhitespace, !line[idx].isNewline {
            wsCount += 1
            idx = line.index(after: idx)
        }
        guard wsCount >= 1 else { return nil }
        let content = String(line[idx...])
        if content.contains("\n") || content.contains("\r") { return nil }
        return (number: number, content: content)
    }
    
    private static func appendOrderedListOrSplitImages(startIndex: Int, listItems: [String], into blocks: inout [MarkdownBlock], blockIdx: inout Int) {
        var currentPlain: [(offset: Int, text: String)] = []
        
        func flushPlainOrderedList() {
            guard !currentPlain.isEmpty else { return }
            let firstOffset = currentPlain.first!.offset
            let items = currentPlain.map(\.text)
            blocks.append(.orderedList(id: "block-\(blockIdx)", startIndex: startIndex + firstOffset, items: items))
            blockIdx += 1
            currentPlain.removeAll(keepingCapacity: true)
        }
        
        for (idx, item) in listItems.enumerated() {
            if findImages(in: item).isEmpty {
                currentPlain.append((offset: idx, text: item))
            } else {
                flushPlainOrderedList()
                let split = splitParagraphIntoBlocks(text: item, blockIdx: &blockIdx)
                blocks.append(contentsOf: split)
            }
        }
        flushPlainOrderedList()
    }
    
    // MARK: - Carousel Slides Parsing
    
    private static func isSlideSeparatorLine(_ line: String) -> (isSeparator: Bool, title: String?) {
        let t = line.trimmingCharacters(in: .whitespaces)
        guard t.hasPrefix("<!--") && t.hasSuffix("-->") else { return (false, nil) }
        let inner = String(t.dropFirst(4).dropLast(3)).trimmingCharacters(in: .whitespaces)
        if inner.lowercased().hasPrefix("slide") {
            let remainder = String(inner.dropFirst(5)).trimmingCharacters(in: .whitespaces)
            if remainder.isEmpty {
                return (true, nil)
            }
            if remainder.hasPrefix(":") || remainder.hasPrefix("-") {
                let customTitle = String(remainder.dropFirst()).trimmingCharacters(in: .whitespaces)
                return (true, customTitle.isEmpty ? nil : customTitle)
            }
            return (true, nil)
        }
        return (false, nil)
    }
    
    public static func parseCarouselSlides(_ lines: [String], blockIdx: Int) -> [MarkdownCarouselSlide] {
        var rawSlides: [(title: String?, lines: [String])] = []
        var curSlideLines: [String] = []
        var curSlideTitle: String? = nil
        
        for line in lines {
            let sep = isSlideSeparatorLine(line)
            if sep.isSeparator {
                let joined = curSlideLines.joined(separator: "\n").trimmingCharacters(in: .whitespacesAndNewlines)
                if !joined.isEmpty {
                    rawSlides.append((title: curSlideTitle, lines: curSlideLines))
                }
                curSlideLines = []
                curSlideTitle = sep.title
            } else {
                curSlideLines.append(line)
            }
        }
        
        let lastJoined = curSlideLines.joined(separator: "\n").trimmingCharacters(in: .whitespacesAndNewlines)
        if !lastJoined.isEmpty {
            rawSlides.append((title: curSlideTitle, lines: curSlideLines))
        }
        
        if rawSlides.isEmpty {
            return []
        }
        
        return rawSlides.enumerated().map { (slideIdx, raw) in
            var slideTitle = raw.title
            if slideTitle == nil || slideTitle?.isEmpty == true {
                for l in raw.lines {
                    let st = l.trimmingCharacters(in: .whitespaces)
                    if st.hasPrefix("#") {
                        let stripped = st.drop(while: { $0 == "#" }).trimmingCharacters(in: .whitespaces)
                        if !stripped.isEmpty {
                            slideTitle = stripped
                            break
                        }
                    } else if !st.isEmpty {
                        break
                    }
                }
            }
            let content = raw.lines.joined(separator: "\n").trimmingCharacters(in: .whitespacesAndNewlines)
            return MarkdownCarouselSlide(
                id: "block-\(blockIdx)-slide-\(slideIdx)",
                title: slideTitle,
                content: content
            )
        }
    }
}
