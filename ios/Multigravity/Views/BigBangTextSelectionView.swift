import Foundation
import SwiftUI
import UIKit

// MARK: - Big Bang Tokenizer & Lossless Document Model

nonisolated struct BigBangToken: Hashable, Sendable {
    let globalIndex: Int
    let sectionIndex: Int
    let displayText: String
    let lowerBoundOffset: Int // UTF-16 offset into document.fullText
    let upperBoundOffset: Int // UTF-16 offset into document.fullText
    let isCodeLine: Bool
    let isHeading: Bool
    let isPunctuation: Bool
}

nonisolated struct BigBangSection: Hashable, Sendable {
    let sectionIndex: Int
    let isCodeBlock: Bool
    let isHeading: Bool
    let tokens: [BigBangToken]
}

nonisolated struct BigBangDocument: Hashable, Sendable {
    let fullText: String
    let sections: [BigBangSection]
    let allTokens: [BigBangToken]

    func extractText(for range: ClosedRange<Int>) -> String {
        guard !allTokens.isEmpty else { return "" }
        let lo = max(0, min(range.lowerBound, allTokens.count - 1))
        let hi = max(lo, min(range.upperBound, allTokens.count - 1))
        let startUTF16 = allTokens[lo].lowerBoundOffset
        let endUTF16 = allTokens[hi].upperBoundOffset
        let ns = fullText as NSString
        guard startUTF16 >= 0, endUTF16 >= startUTF16, endUTF16 <= ns.length else { return "" }
        return ns.substring(with: NSRange(location: startUTF16, length: endUTF16 - startUTF16))
    }
}

nonisolated enum BigBangTokenizer {
    /// Protects structured technical and numeric atoms from shattering before natural-language
    /// tokenization: URLs, emails, ASCII file paths (+line refs), CLI flags, hex colors,
    /// slash/@ mentions, IPv4(:port), ISO dates/times, snake_case / kebab-case / dot.member /
    /// camelCase identifiers, semver tags, mixed alphanumeric specs (e.g. 2C2G, tw2, 20G),
    /// and numeric quantities with currency/sign/range/unit/per-period suffixes.
    private static let atomicTechRegex: NSRegularExpression? = try? NSRegularExpression(
        pattern: [
            #"https?://[^\s<>)\]"'”’，。！？；、）】》」』]+"#,
            #"\b[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}\b"#,
            #"(?:[.~]?/[A-Za-z0-9_.\-][A-Za-z0-9_.\-/]*(?::\d+(?:-\d+)?)?|(?<![A-Za-z0-9_./\-])[A-Za-z0-9_\-]+(?:/[A-Za-z0-9_.\-]+)+(?::\d+(?:-\d+)?)?)"#,
            #"(?<![A-Za-z0-9_])--?[A-Za-z][A-Za-z0-9\-_]*(?:=[^\s,，。；;）)]+)?"#,
            #"#[0-9A-Fa-f]{3,8}\b"#,
            #"(?<![A-Za-z0-9_])[/@][A-Za-z0-9_\-.]+"#,
            #"\b(?:\d{1,3}\.){3}\d{1,3}(?::\d{1,5})?\b"#,
            #"\b\d{4}[-/.]\d{1,2}[-/.]\d{1,2}(?:[T ]\d{2}:\d{2}(?::\d{2})?(?:Z|[+\-]\d{2}:?\d{2})?)?\b|\b\d{1,2}:\d{2}(?::\d{2})?\b"#,
            #"\b[A-Za-z_][A-Za-z0-9_]*(?:_[A-Za-z0-9_]+)+\b"#,
            #"(?<![A-Za-z0-9_])[A-Za-z][A-Za-z0-9_]*(?:\.[A-Za-z0-9_]+)*(?:-[A-Za-z0-9]+(?:\.[A-Za-z0-9]+)*)+(?![A-Za-z0-9_])"#,
            #"\b[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]+)+\b"#,
            #"\bv\d+\.\d+(?:\.\d+)*(?:-[A-Za-z0-9.\-]+)?\b|\b\d+\.\d+\.\d+(?:-[A-Za-z0-9.\-]+)?\b"#,
            #"(?<![A-Za-z0-9_])[A-Za-z]+\d+[A-Za-z0-9]*(?![A-Za-z0-9_])"#,
            #"(?<![A-Za-z0-9_])(?:[¥￥$€£]\s?|[~≈±]|[+\-](?=\d))?(?:\d{1,3}(?:,\d{3})+|\d+)(?:\.\d+)?(?:[-–—~～]\d+(?:\.\d+)?)?\+?(?:[%‰℃°]|(?:\s?(?:(?i:KiB|MiB|GiB|TiB|KB|MB|GB|TB|PB|Kbps|Mbps|Gbps|bps|KHz|MHz|GHz|Hz|ms|μs|us|ns|fps|px|dp|sp|pt|USD|CNY|RMB|HKD|JPY|EUR|GBP|mAh|Wh|kW|MW|km|cm|mm|kg|mg|ml)))(?![A-Za-z0-9])|[A-Za-z][A-Za-z0-9]*|倍)?(?:/(?:年|月|周|日|天|小时|小時|时|時|分|秒|次|人|台|个|個|GB|TB|MB|s|h|d|mo|yr|req|tokens?|M|K))?"#,
            #"\b[a-z]+[A-Z][A-Za-z0-9]*\b"#
        ].joined(separator: "|"),
        options: []
    )

    private static let clauseSplitRegex: NSRegularExpression? = try? NSRegularExpression(
        pattern: #"[^，。！？；、,.!?;:\n]+[，。！？；、,.!?;:]?"#,
        options: []
    )

    // Linguistic sets for O(N) CJK fragment coalescing (Simplified + Traditional Chinese).
    private static let boundPrefixes: Set<String> = [
        "单", "單", "双", "雙", "多", "全", "总", "總", "整", "每", "各", "本", "该", "該",
        "超", "微", "纯", "純", "零", "非", "无", "無", "反", "跨", "亚", "亞", "准", "準",
        "伪", "偽", "泛", "子", "副", "主", "冷", "热", "熱", "硬", "软", "軟", "新", "旧", "舊", "原", "现", "現"
    ]
    private static let runStartPrefixes: Set<String> = [
        "年", "月", "周", "日", "美", "中", "欧", "歐", "英", "港", "台", "韩", "韓"
    ]
    private static let tightCliticSuffix: Set<String> = [
        "了", "着", "著", "过", "過", "的", "地", "得", "们", "們", "吗", "嗎", "呢", "吧", "啊", "呀", "嘛", "呗"
    ]
    private static let nonCliticHostLeft: Set<String> = [
        "把", "被", "从", "從", "将", "將", "和", "与", "與", "及", "或", "但", "而", "且", "向", "对", "對", "于", "於", "以", "自"
    ]
    private static let verbComplementSuffix: Set<String> = [
        "到", "完", "满", "滿", "掉", "住", "成"
    ]
    private static let leftSplitBoundary: Set<String> = [
        "把", "被", "让", "讓", "叫", "使", "令", "向", "朝", "往", "对", "對", "于", "於",
        "为", "為", "给", "給", "跟", "同", "和", "与", "與", "及", "或", "但", "而", "且",
        "因", "若", "如", "按", "据", "據", "经", "經", "由", "比", "从", "從", "自", "至",
        "以", "用", "靠", "凭", "憑", "拿", "替", "帮", "幫"
    ]
    private static let rightSplitBoundary: Set<String> = [
        "后", "後", "前", "中", "内", "外", "里", "裡", "上", "下", "时", "時", "间", "間"
    ]
    private static let leadAdverbForward: Set<String> = [
        "就", "才", "也", "都", "还", "還", "又", "再", "只", "仅", "僅", "更", "最", "很",
        "太", "挺", "不", "没", "沒", "未", "已", "正", "在", "被", "可", "能", "会", "會", "要"
    ]
    private static let tailAttachBackward: Set<String> = [
        "档", "檔", "版", "级", "級", "型", "端", "侧", "側", "数", "數", "量", "率", "值",
        "倍", "次", "个", "個", "项", "項", "条", "條", "家", "店", "员", "員", "者"
    ]
    private static let cjkPostNumberMeasure: Set<String> = [
        "年", "月", "日", "天", "周", "点", "點", "元", "块", "塊", "万", "萬", "亿", "億",
        "倍", "次", "个", "個", "档", "檔", "级", "級", "款", "人", "台", "条", "條", "项", "項",
        "年期", "个月", "個月", "小时", "小時", "分钟", "分鐘"
    ]
    private static let fourCharLeadPeel: Set<String> = ["仅", "僅", "只"]

    /// Above this character count, switch prose tokenization to clause/phrase chunks so
    /// ultra-long responses stay fast (<15ms) and uncluttered.
    private static let denseTextThresholdChars = 5_000

    static func build(plainText: String, markdownContent: String? = nil) -> BigBangDocument {
        struct RawBlock {
            let text: String
            let isCode: Bool
            let isHeading: Bool
        }

        var rawBlocks: [RawBlock] = []
        if let md = markdownContent?.trimmingCharacters(in: .whitespacesAndNewlines), !md.isEmpty {
            let parsed = MarkdownBlockCache.shared.blocks(for: md)
            for block in parsed {
                switch block {
                case .heading(_, _, let text):
                    let clean = MarkdownPlainText.inline(text)
                    if !clean.isEmpty { rawBlocks.append(RawBlock(text: clean, isCode: false, isHeading: true)) }
                case .codeBlock(_, _, let code):
                    let trimmed = code.trimmingCharacters(in: .newlines)
                    if !trimmed.isEmpty { rawBlocks.append(RawBlock(text: trimmed, isCode: true, isHeading: false)) }
                case .list(_, let items, let indents):
                    for (idx, item) in items.enumerated() {
                        let level = idx < indents.count ? max(0, min(indents[idx], 4)) : 0
                        let prefix = level > 0 ? String(repeating: "  ", count: level) : ""
                        let line = prefix + "• " + MarkdownPlainText.inline(item)
                        if !line.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                            rawBlocks.append(RawBlock(text: line, isCode: false, isHeading: false))
                        }
                    }
                case .orderedList(_, let start, let items):
                    for (offset, item) in items.enumerated() {
                        let line = "\(start + offset). " + MarkdownPlainText.inline(item)
                        if !line.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                            rawBlocks.append(RawBlock(text: line, isCode: false, isHeading: false))
                        }
                    }
                case .paragraph(_, let text):
                    let clean = MarkdownPlainText.inline(text)
                    if !clean.isEmpty { rawBlocks.append(RawBlock(text: clean, isCode: false, isHeading: false)) }
                case .blockquote(_, let content):
                    let clean = MarkdownPlainText.convert(content)
                    if !clean.isEmpty { rawBlocks.append(RawBlock(text: clean, isCode: false, isHeading: false)) }
                case .details(_, let summary, let content, _, _):
                    let inlineSummary = summary.isEmpty ? "" : MarkdownPlainText.inline(summary)
                    let title = inlineSummary.isEmpty ? String(localized: "详情") : inlineSummary
                    let inner = MarkdownPlainText.convert(content)
                    let text = inner.isEmpty ? title : "\(title)\n\(inner)"
                    if !text.isEmpty { rawBlocks.append(RawBlock(text: text, isCode: false, isHeading: false)) }
                case .alert(_, let type, let content):
                    let inner = MarkdownPlainText.convert(content)
                    let text = inner.isEmpty ? "[\(type.title)]" : "[\(type.title)]\n\(inner)"
                    rawBlocks.append(RawBlock(text: text, isCode: false, isHeading: false))
                case .table(_, let headers, let rows, _):
                    var lines = [headers.map(MarkdownPlainText.inline).joined(separator: "  |  ")]
                    lines += rows.map { $0.map(MarkdownPlainText.inline).joined(separator: "  |  ") }
                    let text = lines.joined(separator: "\n")
                    if !text.isEmpty { rawBlocks.append(RawBlock(text: text, isCode: true, isHeading: false)) }
                case .mathBlock(_, let latex):
                    let clean = MathSymbolProcessor.cleanMathExpression(latex.replacingOccurrences(of: #"\\\\"#, with: "\n"))
                    if !clean.isEmpty { rawBlocks.append(RawBlock(text: clean, isCode: true, isHeading: false)) }
                case .frontmatter(_, let raw, _):
                    let clean = raw.trimmingCharacters(in: .whitespacesAndNewlines)
                    if !clean.isEmpty { rawBlocks.append(RawBlock(text: clean, isCode: true, isHeading: false)) }
                case .divider, .image, .agentEmbed, .pluginCard, .automationCard:
                    break
                case .carousel(_, let slides):
                    for slide in slides {
                        let clean = MarkdownPlainText.convert(slide.content)
                        if !clean.isEmpty { rawBlocks.append(RawBlock(text: clean, isCode: false, isHeading: false)) }
                    }
                }
            }
        }

        if rawBlocks.isEmpty {
            let normalized = plainText
                .replacingOccurrences(of: "\r\n", with: "\n")
                .replacingOccurrences(of: "\r", with: "\n")
                .trimmingCharacters(in: .whitespacesAndNewlines)
            let paragraphs = normalized.components(separatedBy: "\n\n")
            for p in paragraphs {
                let t = p.trimmingCharacters(in: .newlines)
                if !t.isEmpty {
                    rawBlocks.append(RawBlock(text: t, isCode: false, isHeading: false))
                }
            }
        }

        let totalChars = rawBlocks.reduce(0) { $0 + $1.text.count }
        let useClauseFallback = totalChars > denseTextThresholdChars

        var fullText = ""
        var sections: [BigBangSection] = []
        var allTokens: [BigBangToken] = []
        var cursorUTF16 = 0

        for (secIdx, block) in rawBlocks.enumerated() {
            if secIdx > 0 {
                fullText += "\n\n"
                cursorUTF16 += 2
            }
            let blockStartUTF16 = cursorUTF16
            fullText += block.text
            cursorUTF16 += (block.text as NSString).length

            var sectionTokens: [BigBangToken] = []
            if block.isCode {
                let ns = block.text as NSString
                var lineStart = 0
                while lineStart < ns.length {
                    var contentEnd = 0
                    var nextStart = 0
                    ns.getLineStart(nil, end: &nextStart, contentsEnd: &contentEnd, for: NSRange(location: lineStart, length: 0))
                    let lineRange = NSRange(location: lineStart, length: max(0, contentEnd - lineStart))
                    let lineStr = ns.substring(with: lineRange)
                    if !lineStr.trimmingCharacters(in: .whitespaces).isEmpty {
                        let tok = BigBangToken(
                            globalIndex: allTokens.count,
                            sectionIndex: secIdx,
                            displayText: lineStr,
                            lowerBoundOffset: blockStartUTF16 + lineRange.location,
                            upperBoundOffset: blockStartUTF16 + lineRange.location + lineRange.length,
                            isCodeLine: true,
                            isHeading: false,
                            isPunctuation: false
                        )
                        sectionTokens.append(tok)
                        allTokens.append(tok)
                    }
                    if nextStart <= lineStart { break }
                    lineStart = nextStart
                }
            } else {
                let spans = tokenizeProse(block.text, useClauseFallback: useClauseFallback)
                for span in spans {
                    let tok = BigBangToken(
                        globalIndex: allTokens.count,
                        sectionIndex: secIdx,
                        displayText: span.text,
                        lowerBoundOffset: blockStartUTF16 + span.utf16Range.location,
                        upperBoundOffset: blockStartUTF16 + span.utf16Range.location + span.utf16Range.length,
                        isCodeLine: false,
                        isHeading: block.isHeading,
                        isPunctuation: span.isPunctuation
                    )
                    sectionTokens.append(tok)
                    allTokens.append(tok)
                }
            }

            if !sectionTokens.isEmpty {
                sections.append(BigBangSection(
                    sectionIndex: secIdx,
                    isCodeBlock: block.isCode,
                    isHeading: block.isHeading,
                    tokens: sectionTokens
                ))
            }
        }

        return BigBangDocument(fullText: fullText, sections: sections, allTokens: allTokens)
    }

    private struct ProseSpan {
        let text: String
        let utf16Range: NSRange
        let isPunctuation: Bool
        let isProtected: Bool
        let isQuantityLike: Bool
    }

    private static func isCJKChar(_ ch: Character) -> Bool {
        guard let scalar = ch.unicodeScalars.first, ch.unicodeScalars.count == 1 else { return false }
        let v = scalar.value
        return (0x4E00...0x9FFF).contains(v) || (0x3400...0x4DBF).contains(v) || (0xF900...0xFAFF).contains(v)
    }

    private static func isPureCJK(_ text: String) -> Bool {
        !text.isEmpty && text.allSatisfy(isCJKChar)
    }

    private static func isPunctuationOrSymbolOnly(_ text: String) -> Bool {
        !text.isEmpty && text.unicodeScalars.allSatisfy {
            CharacterSet.punctuationCharacters.contains($0) || CharacterSet.symbols.contains($0)
        }
    }

    private static func isQuantityLike(_ text: String) -> Bool {
        guard let first = text.first else { return false }
        let startsQuantity = first.isNumber || "¥￥$€£~≈±+-".contains(first)
        guard startsQuantity else { return false }
        if text.contains("/") || text.contains(":") || text.contains("%") || text.contains("‰") || text.contains("℃") || text.contains("°") {
            return false
        }
        var dotCount = 0
        var dashCount = 0
        var hasDigit = false
        for sc in text.unicodeScalars {
            if sc == "." { dotCount += 1 }
            else if sc == "-" { dashCount += 1 }
            else if CharacterSet.decimalDigits.contains(sc) { hasDigit = true }
        }
        return hasDigit && dotCount < 2 && dashCount < 2
    }

    private static func detectScript(_ text: String) -> (isChineseLike: Bool, isJapaneseDominant: Bool) {
        var cjkCount = 0
        var kanaCount = 0
        for sc in text.unicodeScalars {
            let v = sc.value
            if (0x4E00...0x9FFF).contains(v) || (0x3400...0x4DBF).contains(v) || (0xF900...0xFAFF).contains(v) {
                cjkCount += 1
            } else if (0x3040...0x30FF).contains(v) || (0xFF66...0xFF9F).contains(v) {
                kanaCount += 1
            }
        }
        let isJapanese = kanaCount >= 2 || (kanaCount > 0 && kanaCount * 4 >= cjkCount)
        return (cjkCount > 0 && !isJapanese, isJapanese)
    }

    private static func tokenizeProse(_ text: String, useClauseFallback: Bool) -> [ProseSpan] {
        let ns = text as NSString
        let fullLen = ns.length
        let fullRange = NSRange(location: 0, length: fullLen)
        if useClauseFallback, let re = clauseSplitRegex {
            var spans: [ProseSpan] = []
            for m in re.matches(in: text, range: fullRange) {
                let sub = ns.substring(with: m.range)
                let trimmed = sub.trimmingCharacters(in: .whitespacesAndNewlines)
                if trimmed.isEmpty { continue }
                let leadWS = sub.prefix(while: { $0.isWhitespace }).utf16.count
                let trailWS = sub.reversed().prefix(while: { $0.isWhitespace }).reduce(0) { $0 + $1.utf16.count }
                let loc = m.range.location + leadWS
                let len = max(1, m.range.length - leadWS - trailWS)
                spans.append(ProseSpan(
                    text: trimmed,
                    utf16Range: NSRange(location: loc, length: len),
                    isPunctuation: false,
                    isProtected: false,
                    isQuantityLike: false
                ))
            }
            if !spans.isEmpty { return spans }
        }

        let script = detectScript(text)

        // Stage 1: Protect structured technical & numeric atoms before natural-language splitting.
        var protectedRanges: [NSRange] = []
        if let re = atomicTechRegex {
            for m in re.matches(in: text, range: fullRange) {
                if let last = protectedRanges.last, m.range.location < last.location + last.length {
                    continue
                }
                protectedRanges.append(m.range)
            }
        }

        // Stage 2: Tokenize the ENTIRE paragraph once via CFStringTokenizer so sentence context
        // and CJK word boundaries are preserved (and avoid NLTokenizer's mixed-slice drop quirk),
        // then overlay protected ranges by UTF-16 offset.
        let cfLocale: CFLocale? = {
            if script.isJapaneseDominant {
                return CFLocaleCreate(nil, CFLocaleIdentifier("ja" as CFString))
            }
            if script.isChineseLike {
                return CFLocaleCreate(nil, CFLocaleIdentifier("zh_Hans" as CFString))
            }
            return CFLocaleCopyCurrent()
        }()
        let cfTokenizer = CFStringTokenizerCreate(
            kCFAllocatorDefault,
            text as CFString,
            CFRangeMake(0, fullLen),
            kCFStringTokenizerUnitWord,
            cfLocale
        )
        var naturalRanges: [NSRange] = []
        while CFStringTokenizerAdvanceToNextToken(cfTokenizer) != [] {
            let r = CFStringTokenizerGetCurrentTokenRange(cfTokenizer)
            if r.length > 0 && r.location >= 0 && r.location + r.length <= fullLen {
                naturalRanges.append(NSRange(location: r.location, length: r.length))
            }
        }

        var raw: [ProseSpan] = []
        raw.reserveCapacity(naturalRanges.count + protectedRanges.count + 8)
        var cursor = 0
        var pIdx = 0
        var nIdx = 0

        func emitInterstitialGap(_ start: Int, _ end: Int) {
            guard end > start else { return }
            let gapStr = ns.substring(with: NSRange(location: start, length: end - start))
            var offset = 0
            for ch in gapStr {
                let chLen = ch.utf16.count
                if !ch.isWhitespace && !ch.isNewline {
                    let s = String(ch)
                    raw.append(ProseSpan(
                        text: s,
                        utf16Range: NSRange(location: start + offset, length: chLen),
                        isPunctuation: isPunctuationOrSymbolOnly(s),
                        isProtected: false,
                        isQuantityLike: false
                    ))
                }
                offset += chLen
            }
        }

        while cursor < fullLen {
            while pIdx < protectedRanges.count && protectedRanges[pIdx].location + protectedRanges[pIdx].length <= cursor {
                pIdx += 1
            }
            while nIdx < naturalRanges.count && naturalRanges[nIdx].location + naturalRanges[nIdx].length <= cursor {
                nIdx += 1
            }

            let nextP: NSRange? = pIdx < protectedRanges.count ? protectedRanges[pIdx] : nil
            let nextN: NSRange? = nIdx < naturalRanges.count ? naturalRanges[nIdx] : nil

            if let p = nextP, (nextN == nil || p.location <= nextN!.location) {
                if p.location > cursor { emitInterstitialGap(cursor, p.location) }
                let protText = ns.substring(with: p)
                raw.append(ProseSpan(
                    text: protText,
                    utf16Range: p,
                    isPunctuation: false,
                    isProtected: true,
                    isQuantityLike: isQuantityLike(protText)
                ))
                cursor = p.location + p.length
                pIdx += 1
            } else if let n = nextN {
                let nEnd = n.location + n.length
                let clippedEnd = (nextP != nil && nextP!.location < nEnd) ? nextP!.location : nEnd
                if n.location > cursor { emitInterstitialGap(cursor, n.location) }
                let startLoc = max(cursor, n.location)
                if clippedEnd > startLoc {
                    let r = NSRange(location: startLoc, length: clippedEnd - startLoc)
                    let word = ns.substring(with: r)
                    if !word.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                        raw.append(ProseSpan(
                            text: word,
                            utf16Range: r,
                            isPunctuation: isPunctuationOrSymbolOnly(word),
                            isProtected: false,
                            isQuantityLike: false
                        ))
                    }
                    cursor = clippedEnd
                } else {
                    nIdx += 1
                }
            } else {
                emitInterstitialGap(cursor, fullLen)
                cursor = fullLen
            }
        }

        guard script.isChineseLike else { return raw }

        // Stage 2.5: Attach a Chinese measure/tier word right after a numeric quantity
        // (e.g. "6 月", "10 年期", "1 TB 档", "3 个月").
        var afterNum: [ProseSpan] = []
        afterNum.reserveCapacity(raw.count)
        var k = 0
        while k < raw.count {
            if k + 1 < raw.count,
               raw[k].isQuantityLike,
               isPureCJK(raw[k + 1].text),
               cjkPostNumberMeasure.contains(raw[k + 1].text) {
                let gap = raw[k + 1].utf16Range.location - (raw[k].utf16Range.location + raw[k].utf16Range.length)
                if gap >= 0 && gap <= 1 {
                    var endSpan = raw[k + 1]
                    var step = 2
                    if (raw[k + 1].text == "个" || raw[k + 1].text == "個"),
                       k + 2 < raw.count,
                       raw[k + 1].utf16Range.location + raw[k + 1].utf16Range.length == raw[k + 2].utf16Range.location,
                       (raw[k + 2].text == "月" || raw[k + 2].text == "小时" || raw[k + 2].text == "小時") {
                        endSpan = raw[k + 2]
                        step = 3
                    }
                    let mergedRange = NSRange(
                        location: raw[k].utf16Range.location,
                        length: (endSpan.utf16Range.location + endSpan.utf16Range.length) - raw[k].utf16Range.location
                    )
                    afterNum.append(ProseSpan(
                        text: ns.substring(with: mergedRange),
                        utf16Range: mergedRange,
                        isPunctuation: false,
                        isProtected: true,
                        isQuantityLike: true
                    ))
                    k += step
                    continue
                }
            }
            afterNum.append(raw[k])
            k += 1
        }

        // Stage 3: O(N) CJK fragment coalescing on strictly contiguous pure-CJK runs.
        var result: [ProseSpan] = []
        result.reserveCapacity(afterNum.count)
        var i = 0
        while i < afterNum.count {
            if !isPureCJK(afterNum[i].text) || afterNum[i].isPunctuation || afterNum[i].isProtected {
                result.append(afterNum[i])
                i += 1
                continue
            }
            let precededByQuantity = (i > 0 && afterNum[i - 1].isQuantityLike)
            var run: [ProseSpan] = [afterNum[i]]
            var j = i + 1
            while j < afterNum.count
                && isPureCJK(afterNum[j].text)
                && !afterNum[j].isPunctuation
                && !afterNum[j].isProtected
                && run.last!.utf16Range.location + run.last!.utf16Range.length == afterNum[j].utf16Range.location {
                run.append(afterNum[j])
                j += 1
            }
            result.append(contentsOf: coalesceCJKRun(run, in: ns, precededByQuantity: precededByQuantity))
            i = j
        }
        return result
    }

    private static func coalesceCJKRun(_ input: [ProseSpan], in ns: NSString, precededByQuantity: Bool) -> [ProseSpan] {
        guard input.count >= 2 else { return input }

        func merge(_ a: ProseSpan, _ b: ProseSpan) -> ProseSpan {
            let loc = a.utf16Range.location
            let end = b.utf16Range.location + b.utf16Range.length
            let r = NSRange(location: loc, length: end - loc)
            return ProseSpan(
                text: ns.substring(with: r),
                utf16Range: r,
                isPunctuation: false,
                isProtected: false,
                isQuantityLike: false
            )
        }

        var tokens = input

        // Pass 1: Resultative verb complements bind left (压+到 -> 压到, 开+满 -> 开满, 降+到 -> 降到, 排查+完 -> 排查完).
        do {
            var next: [ProseSpan] = []
            next.reserveCapacity(tokens.count)
            for tok in tokens {
                if let last = next.last, tok.text.count == 1, verbComplementSuffix.contains(tok.text) {
                    let canBind = (last.text.count == 1 && !leftSplitBoundary.contains(last.text))
                        || (tok.text == "完" && last.text.count == 2)
                    if canBind {
                        next[next.count - 1] = merge(last, tok)
                        continue
                    }
                }
                next.append(tok)
            }
            tokens = next
        }

        // Pass 2: Grammatical clitics bind left onto 1-2 char words (降到+了 -> 降到了, 跑+了 -> 跑了, 是+的 -> 是的).
        do {
            var next: [ProseSpan] = []
            next.reserveCapacity(tokens.count)
            for tok in tokens {
                if let last = next.last,
                   tok.text.count == 1,
                   tightCliticSuffix.contains(tok.text),
                   last.text.count <= 2,
                   !(last.text.count == 1 && nonCliticHostLeft.contains(last.text)) {
                    next[next.count - 1] = merge(last, tok)
                } else {
                    next.append(tok)
                }
            }
            tokens = next
        }

        // Pass 3: Bound prefixes attach right onto 2-char words (单+隧道 -> 单隧道, 月+流量 -> 月流量, 美+联储 -> 美联储).
        do {
            var next: [ProseSpan] = []
            next.reserveCapacity(tokens.count)
            var idx = 0
            while idx < tokens.count {
                if idx + 1 < tokens.count,
                   tokens[idx].text.count == 1,
                   tokens[idx + 1].text.count == 2,
                   (boundPrefixes.contains(tokens[idx].text) || (idx == 0 && !precededByQuantity && runStartPrefixes.contains(tokens[idx].text))) {
                    next.append(merge(tokens[idx], tokens[idx + 1]))
                    idx += 2
                } else {
                    next.append(tokens[idx])
                    idx += 1
                }
            }
            tokens = next
        }

        // Pass 4: Coalesce consecutive 1-char CJK tokens into natural 2-4 char chunks while respecting soft boundaries.
        do {
            var next: [ProseSpan] = []
            next.reserveCapacity(tokens.count)
            var idx = 0
            while idx < tokens.count {
                if tokens[idx].text.count > 1 {
                    next.append(tokens[idx])
                    idx += 1
                    continue
                }
                var runEnd = idx
                while runEnd < tokens.count && tokens[runEnd].text.count == 1 {
                    runEnd += 1
                }
                let runCount = runEnd - idx
                if runCount == 1 {
                    next.append(tokens[idx])
                } else {
                    var start = idx
                    var end = runEnd
                    if idx == 0 && end - start >= 3 && rightSplitBoundary.contains(tokens[start].text) {
                        next.append(tokens[start])
                        start += 1
                    }
                    var trailingPeel: ProseSpan? = nil
                    if end - start >= 3 {
                        let tailText = tokens[end - 1].text
                        let canPeelTrailingAdverb = runEnd < tokens.count
                            && tokens[runEnd].text.count <= 2
                            && leadAdverbForward.contains(tailText)
                        if leftSplitBoundary.contains(tailText) || canPeelTrailingAdverb {
                            trailingPeel = tokens[end - 1]
                            end -= 1
                        }
                    }
                    let rem = end - start
                    if rem == 1 {
                        next.append(tokens[start])
                    } else if rem <= 4 {
                        if rem == 4 && (leftSplitBoundary.contains(tokens[start].text) || fourCharLeadPeel.contains(tokens[start].text)) {
                            next.append(tokens[start])
                            var acc = tokens[start + 1]
                            for t in (start + 2)..<end { acc = merge(acc, tokens[t]) }
                            next.append(acc)
                        } else {
                            var acc = tokens[start]
                            for t in (start + 1)..<end { acc = merge(acc, tokens[t]) }
                            next.append(acc)
                        }
                    } else {
                        var t = start
                        while t < end {
                            let left = end - t
                            let take = (left == 4) ? 2 : min(3, left)
                            var acc = tokens[t]
                            for u in (t + 1)..<(t + take) { acc = merge(acc, tokens[u]) }
                            next.append(acc)
                            t += take
                        }
                    }
                    if let tp = trailingPeel { next.append(tp) }
                }
                idx = runEnd
            }
            tokens = next
        }

        // Pass 5: Absorb remaining lone 1-char adverbs/suffixes into adjacent <=2-char words (就+跑了 -> 就跑了, 更+好的 -> 更好的).
        do {
            var next: [ProseSpan] = []
            next.reserveCapacity(tokens.count)
            var idx = 0
            while idx < tokens.count {
                let cur = tokens[idx]
                if cur.text.count == 1 {
                    if leadAdverbForward.contains(cur.text), idx + 1 < tokens.count, tokens[idx + 1].text.count <= 2 {
                        next.append(merge(cur, tokens[idx + 1]))
                        idx += 2
                        continue
                    }
                    if tailAttachBackward.contains(cur.text), let last = next.last, last.text.count <= 2 {
                        next[next.count - 1] = merge(last, cur)
                        idx += 1
                        continue
                    }
                }
                next.append(cur)
                idx += 1
            }
            tokens = next
        }

        return tokens
    }
}

// MARK: - Virtualized Left-Aligned Flow Layout (120Hz for 1,600+ tokens)

private final class BigBangFlowLayout: UICollectionViewLayout {
    var document: BigBangDocument = BigBangDocument(fullText: "", sections: [], allTokens: [])
    var fontSize: CGFloat = 15.5

    private var cachedAttributes: [IndexPath: UICollectionViewLayoutAttributes] = [:]
    private var orderedAttributes: [UICollectionViewLayoutAttributes] = []
    private var totalContentHeight: CGFloat = 0
    private var lastPreparedWidth: CGFloat = 0
    private var lastPreparedFontSize: CGFloat = 0
    private var lastDocumentHash: Int = 0

    private let contentInsetH: CGFloat = 16
    private let contentInsetTop: CGFloat = 14
    private let contentInsetBottom: CGFloat = 28
    private let itemSpacingX: CGFloat = 5
    private let lineSpacingY: CGFloat = 6
    private let sectionSpacingY: CGFloat = 12

    func invalidateCache() {
        lastPreparedWidth = 0
        invalidateLayout()
    }

    override func prepare() {
        super.prepare()
        guard let cv = collectionView else { return }
        let width = cv.bounds.width
        guard width > 40 else { return }
        let docHash = document.hashValue
        if abs(width - lastPreparedWidth) < 0.5 && abs(fontSize - lastPreparedFontSize) < 0.01 && docHash == lastDocumentHash {
            return
        }
        lastPreparedWidth = width
        lastPreparedFontSize = fontSize
        lastDocumentHash = docHash

        cachedAttributes.removeAll(keepingCapacity: true)
        orderedAttributes.removeAll(keepingCapacity: true)

        let maxLineWidth = max(120, width - contentInsetH * 2)
        let isRTL = cv.effectiveUserInterfaceLayoutDirection == .rightToLeft
        let bodyFont = UIFont.systemFont(ofSize: fontSize, weight: .regular)
        let headingFont = UIFont.systemFont(ofSize: fontSize + 1, weight: .semibold)
        let codeFont = UIFont.monospacedSystemFont(ofSize: max(12.5, fontSize - 2), weight: .regular)

        var y = contentInsetTop

        for (secIdx, section) in document.sections.enumerated() {
            if secIdx > 0 {
                y += sectionSpacingY
            }
            var x: CGFloat = 0
            var rowHeight: CGFloat = 0
            var rowItems: [UICollectionViewLayoutAttributes] = []

            func flushRow() {
                guard !rowItems.isEmpty else { return }
                if isRTL {
                    for attr in rowItems {
                        let mirroredX = contentInsetH + (maxLineWidth - (attr.frame.minX - contentInsetH) - attr.frame.width)
                        attr.frame.origin.x = mirroredX
                    }
                }
                y += rowHeight + lineSpacingY
                rowItems.removeAll(keepingCapacity: true)
                x = 0
                rowHeight = 0
            }

            for (itemIdx, token) in section.tokens.enumerated() {
                let ip = IndexPath(item: itemIdx, section: secIdx)
                let attr = UICollectionViewLayoutAttributes(forCellWith: ip)

                if token.isCodeLine {
                    flushRow()
                    let padH: CGFloat = 10
                    let padV: CGFloat = 6
                    let textW = max(60, maxLineWidth - padH * 2)
                    let rect = (token.displayText as NSString).boundingRect(
                        with: CGSize(width: textW, height: .greatestFiniteMagnitude),
                        options: [.usesLineFragmentOrigin, .usesFontLeading],
                        attributes: [.font: codeFont],
                        context: nil
                    )
                    let cellH = max(28, ceil(rect.height) + padV * 2)
                    attr.frame = CGRect(x: contentInsetH, y: y, width: maxLineWidth, height: cellH)
                    cachedAttributes[ip] = attr
                    orderedAttributes.append(attr)
                    y += cellH + 4
                } else {
                    let font = token.isHeading ? headingFont : bodyFont
                    let padH: CGFloat = token.isPunctuation ? 5 : 8
                    let padV: CGFloat = 5
                    let maxTextW = max(60, maxLineWidth - padH * 2)
                    let singleLineW = ceil((token.displayText as NSString).size(withAttributes: [.font: font]).width)
                    let cellW: CGFloat
                    let cellH: CGFloat
                    if singleLineW <= maxTextW {
                        cellW = min(maxLineWidth, singleLineW + padH * 2)
                        cellH = ceil(font.lineHeight) + padV * 2
                    } else {
                        let rect = (token.displayText as NSString).boundingRect(
                            with: CGSize(width: maxTextW, height: .greatestFiniteMagnitude),
                            options: [.usesLineFragmentOrigin, .usesFontLeading],
                            attributes: [.font: font],
                            context: nil
                        )
                        cellW = maxLineWidth
                        cellH = ceil(rect.height) + padV * 2
                    }

                    if x > 0 && x + cellW > maxLineWidth + 0.5 {
                        flushRow()
                    }
                    attr.frame = CGRect(x: contentInsetH + x, y: y, width: cellW, height: cellH)
                    cachedAttributes[ip] = attr
                    orderedAttributes.append(attr)
                    rowItems.append(attr)
                    x += cellW + itemSpacingX
                    rowHeight = max(rowHeight, cellH)
                }
            }
            flushRow()
        }

        totalContentHeight = y + contentInsetBottom
    }

    override var collectionViewContentSize: CGSize {
        CGSize(width: collectionView?.bounds.width ?? 0, height: totalContentHeight)
    }

    override func layoutAttributesForElements(in rect: CGRect) -> [UICollectionViewLayoutAttributes]? {
        orderedAttributes.filter { $0.frame.intersects(rect) }
    }

    override func layoutAttributesForItem(at indexPath: IndexPath) -> UICollectionViewLayoutAttributes? {
        cachedAttributes[indexPath]
    }

    override func shouldInvalidateLayout(forBoundsChange newBounds: CGRect) -> Bool {
        abs(newBounds.width - lastPreparedWidth) > 0.5
    }
}

// MARK: - Big Bang Adaptive Palette (Light: Tactile White Keycap / Dark: Native Deep Fill)

enum BigBangPalette {
    static let lightCanvasUI = UIColor(red: 0.949, green: 0.953, blue: 0.969, alpha: 1.0) // #F2F3F7
    static let lightAccentUI = UIColor(red: 0.310, green: 0.275, blue: 0.898, alpha: 1.0) // #4F46E5
    static let lightWordBgUI = UIColor.white
    static let lightWordBorderUI = UIColor(red: 0.059, green: 0.090, blue: 0.165, alpha: 0.095)
    static let lightWordTextUI = UIColor(red: 0.094, green: 0.094, blue: 0.106, alpha: 1.0) // #18181B
    static let lightPunctBgUI = UIColor.white.withAlphaComponent(0.62)
    static let lightPunctBorderUI = UIColor(red: 0.059, green: 0.090, blue: 0.165, alpha: 0.06)
    static let lightPunctTextUI = UIColor(red: 0.443, green: 0.443, blue: 0.478, alpha: 1.0) // #71717A
    static let lightCodeBgUI = UIColor(red: 0.976, green: 0.984, blue: 0.996, alpha: 1.0) // #F9FBFE
    static let lightCodeBorderUI = UIColor(red: 0.835, green: 0.863, blue: 0.902, alpha: 1.0) // #D5DCE6
    static let lightCodeTextUI = UIColor(red: 0.118, green: 0.161, blue: 0.231, alpha: 1.0) // #1E293B

    static let canvasBackgroundUI = UIColor { traits in
        traits.userInterfaceStyle == .dark ? .systemBackground : lightCanvasUI
    }

    static let hintStripBackgroundUI = UIColor { traits in
        traits.userInterfaceStyle == .dark
            ? UIColor.tertiarySystemBackground.withAlphaComponent(0.65)
            : UIColor(red: 0.976, green: 0.980, blue: 0.988, alpha: 1.0) // #F9FAFC
    }

    static let accentIndigoUI = UIColor { traits in
        traits.userInterfaceStyle == .dark ? .systemIndigo : lightAccentUI
    }

    static let disabledQuoteBgUI = UIColor { traits in
        traits.userInterfaceStyle == .dark
            ? UIColor.systemIndigo.withAlphaComponent(0.22)
            : lightAccentUI.withAlphaComponent(0.11)
    }

    static let disabledQuoteFgUI = UIColor { traits in
        traits.userInterfaceStyle == .dark
            ? UIColor.systemIndigo.withAlphaComponent(0.55)
            : lightAccentUI.withAlphaComponent(0.58)
    }

    static let activeSideQuestionBgUI = UIColor { traits in
        traits.userInterfaceStyle == .dark
            ? UIColor.systemIndigo.withAlphaComponent(0.14)
            : lightAccentUI.withAlphaComponent(0.13)
    }

    static var canvasBackground: Color { Color(uiColor: canvasBackgroundUI) }
    static var hintStripBackground: Color { Color(uiColor: hintStripBackgroundUI) }
    static var accentIndigo: Color { Color(uiColor: accentIndigoUI) }
    static var disabledQuoteBg: Color { Color(uiColor: disabledQuoteBgUI) }
    static var disabledQuoteFg: Color { Color(uiColor: disabledQuoteFgUI) }
    static var activeSideQuestionBg: Color { Color(uiColor: activeSideQuestionBgUI) }
}

// MARK: - Token Cell

private final class BigBangTokenCell: UICollectionViewCell {
    static let reuseId = "BigBangTokenCell"

    private let label = UILabel()
    private var leadingConstraint: NSLayoutConstraint!
    private var trailingConstraint: NSLayoutConstraint!
    private var currentToken: BigBangToken?
    private var currentIsSelected = false

    override init(frame: CGRect) {
        super.init(frame: frame)
        clipsToBounds = false
        contentView.clipsToBounds = false
        contentView.layer.masksToBounds = false
        contentView.layer.cornerCurve = .continuous
        label.numberOfLines = 0
        label.lineBreakMode = .byCharWrapping
        label.translatesAutoresizingMaskIntoConstraints = false
        contentView.addSubview(label)

        leadingConstraint = label.leadingAnchor.constraint(equalTo: contentView.leadingAnchor, constant: 8)
        trailingConstraint = label.trailingAnchor.constraint(equalTo: contentView.trailingAnchor, constant: -8)
        NSLayoutConstraint.activate([
            leadingConstraint,
            trailingConstraint,
            label.topAnchor.constraint(equalTo: contentView.topAnchor, constant: 4),
            label.bottomAnchor.constraint(equalTo: contentView.bottomAnchor, constant: -4)
        ])

        registerForTraitChanges([UITraitUserInterfaceStyle.self]) { (self: BigBangTokenCell, _) in
            self.applyVisualStyle()
        }
    }

    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        if contentView.layer.shadowOpacity > 0 {
            contentView.layer.shadowPath = UIBezierPath(
                roundedRect: contentView.bounds,
                cornerRadius: contentView.layer.cornerRadius
            ).cgPath
        } else {
            contentView.layer.shadowPath = nil
        }
    }

    func configure(token: BigBangToken, fontSize: CGFloat, isSelected: Bool) {
        currentToken = token
        currentIsSelected = isSelected
        label.text = token.displayText
        if token.isCodeLine {
            label.font = .monospacedSystemFont(ofSize: max(12.5, fontSize - 2), weight: .regular)
            leadingConstraint.constant = 10
            trailingConstraint.constant = -10
            contentView.layer.cornerRadius = 6
        } else {
            label.font = token.isHeading
                ? .systemFont(ofSize: fontSize + 1, weight: .semibold)
                : .systemFont(ofSize: fontSize, weight: .regular)
            let padH: CGFloat = token.isPunctuation ? 5 : 8
            leadingConstraint.constant = padH
            trailingConstraint.constant = -padH
            contentView.layer.cornerRadius = 7
        }
        applyVisualStyle()
    }

    private func applyVisualStyle() {
        guard let token = currentToken else { return }
        let isSelected = currentIsSelected
        let isDark = traitCollection.userInterfaceStyle == .dark

        contentView.layer.shadowOpacity = 0
        contentView.layer.shadowRadius = 0
        contentView.layer.shadowOffset = .zero
        contentView.layer.shadowPath = nil

        if isDark {
            if isSelected {
                contentView.backgroundColor = UIColor.systemIndigo.withAlphaComponent(0.22)
                contentView.layer.borderColor = UIColor.systemIndigo.withAlphaComponent(0.75).resolvedColor(with: traitCollection).cgColor
                contentView.layer.borderWidth = 1.2
                label.textColor = .label
            } else if token.isCodeLine {
                contentView.backgroundColor = UIColor.tertiarySystemFill.withAlphaComponent(0.72)
                contentView.layer.borderColor = UIColor.separator.withAlphaComponent(0.28).resolvedColor(with: traitCollection).cgColor
                contentView.layer.borderWidth = 0.5
                label.textColor = .label
            } else {
                contentView.backgroundColor = token.isPunctuation
                    ? UIColor.secondarySystemFill.withAlphaComponent(0.28)
                    : UIColor.secondarySystemFill.withAlphaComponent(0.52)
                contentView.layer.borderWidth = 0
                contentView.layer.borderColor = nil
                label.textColor = .label
            }
            return
        }

        // Light Mode: Tactile White Keycap (Scheme B)
        if isSelected {
            let indigo = BigBangPalette.lightAccentUI
            contentView.backgroundColor = indigo
            contentView.layer.borderColor = indigo.cgColor
            contentView.layer.borderWidth = 0.5
            contentView.layer.shadowColor = indigo.cgColor
            contentView.layer.shadowOpacity = 0.24
            contentView.layer.shadowOffset = CGSize(width: 0, height: 1.5)
            contentView.layer.shadowRadius = 2.5
            label.textColor = .white
        } else if token.isCodeLine {
            contentView.backgroundColor = BigBangPalette.lightCodeBgUI
            contentView.layer.borderColor = BigBangPalette.lightCodeBorderUI.cgColor
            contentView.layer.borderWidth = 0.7
            contentView.layer.shadowColor = UIColor.black.cgColor
            contentView.layer.shadowOpacity = 0.04
            contentView.layer.shadowOffset = CGSize(width: 0, height: 1)
            contentView.layer.shadowRadius = 1.2
            label.textColor = BigBangPalette.lightCodeTextUI
        } else if token.isPunctuation {
            contentView.backgroundColor = BigBangPalette.lightPunctBgUI
            contentView.layer.borderColor = BigBangPalette.lightPunctBorderUI.cgColor
            contentView.layer.borderWidth = 0.5
            label.textColor = BigBangPalette.lightPunctTextUI
        } else {
            contentView.backgroundColor = BigBangPalette.lightWordBgUI
            contentView.layer.borderColor = BigBangPalette.lightWordBorderUI.cgColor
            contentView.layer.borderWidth = 0.6
            contentView.layer.shadowColor = UIColor.black.cgColor
            contentView.layer.shadowOpacity = 0.055
            contentView.layer.shadowOffset = CGSize(width: 0, height: 1)
            contentView.layer.shadowRadius = 1.4
            label.textColor = BigBangPalette.lightWordTextUI
        }

        if contentView.layer.shadowOpacity > 0 && !contentView.bounds.isEmpty {
            contentView.layer.shadowPath = UIBezierPath(
                roundedRect: contentView.bounds,
                cornerRadius: contentView.layer.cornerRadius
            ).cgPath
        }
    }
}

// MARK: - SwiftUI Bridge with Tap-to-Range + Press-and-Sweep + Edge Auto-Scroll

struct BigBangCollectionViewRepresentable: UIViewRepresentable {
    let document: BigBangDocument
    let fontSize: CGFloat
    @Binding var selectedRange: ClosedRange<Int>?

    func makeCoordinator() -> Coordinator {
        Coordinator(parent: self)
    }

    func makeUIView(context: Context) -> UICollectionView {
        let layout = BigBangFlowLayout()
        layout.document = document
        layout.fontSize = fontSize

        let cv = UICollectionView(frame: .zero, collectionViewLayout: layout)
        cv.backgroundColor = BigBangPalette.canvasBackgroundUI
        cv.alwaysBounceVertical = true
        cv.showsVerticalScrollIndicator = true
        cv.register(BigBangTokenCell.self, forCellWithReuseIdentifier: BigBangTokenCell.reuseId)
        cv.dataSource = context.coordinator
        cv.delegate = context.coordinator

        let tap = UITapGestureRecognizer(target: context.coordinator, action: #selector(Coordinator.handleTap(_:)))
        tap.cancelsTouchesInView = false
        cv.addGestureRecognizer(tap)

        // Short press (0.14s) then drag anywhere to sweep-select across words, lines & paragraphs.
        // Normal quick vertical swipes scroll the collection view untouched at 120Hz.
        let sweep = UILongPressGestureRecognizer(target: context.coordinator, action: #selector(Coordinator.handleSweep(_:)))
        sweep.minimumPressDuration = 0.14
        sweep.allowableMovement = 14
        sweep.delegate = context.coordinator
        cv.addGestureRecognizer(sweep)

        context.coordinator.collectionView = cv
        context.coordinator.flowLayout = layout
        return cv
    }

    func updateUIView(_ cv: UICollectionView, context: Context) {
        let coord = context.coordinator
        coord.parent = self
        let docChanged = coord.documentHash != document.hashValue
        let fontChanged = abs(coord.lastFontSize - fontSize) > 0.01
        if docChanged || fontChanged {
            coord.documentHash = document.hashValue
            coord.lastFontSize = fontSize
            coord.flowLayout?.document = document
            coord.flowLayout?.fontSize = fontSize
            coord.flowLayout?.invalidateCache()
            cv.reloadData()
        }
        if coord.renderedSelection != selectedRange {
            coord.updateVisibleSelection(to: selectedRange)
        }
    }

    static func dismantleUIView(_ uiView: UICollectionView, coordinator: Coordinator) {
        coordinator.stopAutoScroll()
    }

    @MainActor
    final class Coordinator: NSObject, UICollectionViewDataSource, UICollectionViewDelegate, UIGestureRecognizerDelegate {
        var parent: BigBangCollectionViewRepresentable
        weak var collectionView: UICollectionView?
        fileprivate weak var flowLayout: BigBangFlowLayout?
        var documentHash: Int
        var lastFontSize: CGFloat
        var renderedSelection: ClosedRange<Int>?

        private var sweepAnchorIndex: Int?
        private var lastSweepEndIndex: Int?
        private var lastDragViewportPoint: CGPoint = .zero
        private nonisolated(unsafe) var autoScrollLink: CADisplayLink?
        private let selectionHaptic = UISelectionFeedbackGenerator()
        private let impactHaptic = UIImpactFeedbackGenerator(style: .light)

        init(parent: BigBangCollectionViewRepresentable) {
            self.parent = parent
            self.documentHash = parent.document.hashValue
            self.lastFontSize = parent.fontSize
            self.renderedSelection = parent.selectedRange
        }

        func numberOfSections(in collectionView: UICollectionView) -> Int {
            parent.document.sections.count
        }

        func collectionView(_ collectionView: UICollectionView, numberOfItemsInSection section: Int) -> Int {
            guard section < parent.document.sections.count else { return 0 }
            return parent.document.sections[section].tokens.count
        }

        func collectionView(_ collectionView: UICollectionView, cellForItemAt indexPath: IndexPath) -> UICollectionViewCell {
            let cell = collectionView.dequeueReusableCell(withReuseIdentifier: BigBangTokenCell.reuseId, for: indexPath) as! BigBangTokenCell
            let token = parent.document.sections[indexPath.section].tokens[indexPath.item]
            let selected = renderedSelection?.contains(token.globalIndex) == true
            cell.configure(token: token, fontSize: parent.fontSize, isSelected: selected)
            return cell
        }

        func updateVisibleSelection(to newRange: ClosedRange<Int>?) {
            renderedSelection = newRange
            guard let cv = collectionView else { return }
            for cell in cv.visibleCells {
                guard let ip = cv.indexPath(for: cell),
                      let tokenCell = cell as? BigBangTokenCell,
                      ip.section < parent.document.sections.count,
                      ip.item < parent.document.sections[ip.section].tokens.count else { continue }
                let token = parent.document.sections[ip.section].tokens[ip.item]
                tokenCell.configure(token: token, fontSize: parent.fontSize, isSelected: newRange?.contains(token.globalIndex) == true)
            }
        }

        private func tokenIndex(at pointInContent: CGPoint, in cv: UICollectionView) -> Int? {
            if let ip = cv.indexPathForItem(at: pointInContent),
               ip.section < parent.document.sections.count,
               ip.item < parent.document.sections[ip.section].tokens.count {
                return parent.document.sections[ip.section].tokens[ip.item].globalIndex
            }
            // Forgiving hit target when dragging across gaps between words or near line ends
            let probeRect = CGRect(x: pointInContent.x - 18, y: pointInContent.y - 12, width: 36, height: 24)
            guard let attrs = cv.collectionViewLayout.layoutAttributesForElements(in: probeRect), !attrs.isEmpty else {
                return nil
            }
            var bestAttr: UICollectionViewLayoutAttributes?
            var bestDist = CGFloat.greatestFiniteMagnitude
            for attr in attrs {
                let dx = max(attr.frame.minX - pointInContent.x, 0, pointInContent.x - attr.frame.maxX)
                let dy = max(attr.frame.minY - pointInContent.y, 0, pointInContent.y - attr.frame.maxY)
                let dist = dx * dx + dy * dy
                if dist < bestDist {
                    bestDist = dist
                    bestAttr = attr
                }
            }
            guard let ip = bestAttr?.indexPath,
                  ip.section < parent.document.sections.count,
                  ip.item < parent.document.sections[ip.section].tokens.count else { return nil }
            return parent.document.sections[ip.section].tokens[ip.item].globalIndex
        }

        private func setSelection(_ newRange: ClosedRange<Int>?, haptic: Bool = true) {
            if renderedSelection == newRange { return }
            updateVisibleSelection(to: newRange)
            if haptic {
                selectionHaptic.selectionChanged()
            }
            parent.selectedRange = newRange
        }

        @objc func handleTap(_ gr: UITapGestureRecognizer) {
            guard gr.state == .ended, let cv = collectionView else { return }
            let pt = gr.location(in: cv)
            guard let hitIdx = tokenIndex(at: pt, in: cv) else {
                if renderedSelection != nil {
                    setSelection(nil, haptic: false)
                }
                return
            }
            selectionHaptic.prepare()
            if let current = renderedSelection {
                if current.lowerBound == hitIdx && current.upperBound == hitIdx {
                    setSelection(nil, haptic: true)
                } else if current.contains(hitIdx) {
                    // Tapping inside an active range resets anchor to this token
                    setSelection(hitIdx...hitIdx, haptic: true)
                } else {
                    let lo = min(current.lowerBound, hitIdx)
                    let hi = max(current.upperBound, hitIdx)
                    setSelection(lo...hi, haptic: true)
                }
            } else {
                setSelection(hitIdx...hitIdx, haptic: true)
            }
        }

        @objc func handleSweep(_ gr: UILongPressGestureRecognizer) {
            guard let cv = collectionView else { return }
            switch gr.state {
            case .began:
                let pt = gr.location(in: cv)
                guard let hitIdx = tokenIndex(at: pt, in: cv) else { return }
                sweepAnchorIndex = hitIdx
                lastSweepEndIndex = hitIdx
                lastDragViewportPoint = gr.location(in: cv.superview ?? cv)
                impactHaptic.impactOccurred()
                selectionHaptic.prepare()
                setSelection(hitIdx...hitIdx, haptic: false)
                startAutoScrollIfNeeded()

            case .changed:
                guard let anchor = sweepAnchorIndex else { return }
                lastDragViewportPoint = gr.location(in: cv.superview ?? cv)
                let pt = gr.location(in: cv)
                if let hitIdx = tokenIndex(at: pt, in: cv), hitIdx != lastSweepEndIndex {
                    lastSweepEndIndex = hitIdx
                    setSelection(min(anchor, hitIdx)...max(anchor, hitIdx), haptic: true)
                }

            case .ended, .cancelled, .failed:
                sweepAnchorIndex = nil
                lastSweepEndIndex = nil
                stopAutoScroll()

            default:
                break
            }
        }

        private final class WeakDisplayLinkProxy: NSObject {
            weak var owner: Coordinator?
            init(_ owner: Coordinator) { self.owner = owner }
            @objc func step(_ link: CADisplayLink) {
                if let owner {
                    MainActor.assumeIsolated {
                        owner.stepAutoScroll()
                    }
                } else {
                    link.invalidate()
                }
            }
        }

        deinit {
            autoScrollLink?.invalidate()
        }

        private func startAutoScrollIfNeeded() {
            guard autoScrollLink == nil else { return }
            let proxy = WeakDisplayLinkProxy(self)
            let link = CADisplayLink(target: proxy, selector: #selector(WeakDisplayLinkProxy.step(_:)))
            link.add(to: .main, forMode: .common)
            autoScrollLink = link
        }

        func stopAutoScroll() {
            autoScrollLink?.invalidate()
            autoScrollLink = nil
        }

        @objc private func stepAutoScroll() {
            guard let cv = collectionView, let anchor = sweepAnchorIndex else {
                stopAutoScroll()
                return
            }
            let h = cv.bounds.height
            let edgeZone: CGFloat = 56
            let y = lastDragViewportPoint.y
            var delta: CGFloat = 0
            if y < edgeZone {
                let ratio = max(0, min(1, (edgeZone - y) / edgeZone))
                delta = -ratio * 9.0
            } else if y > h - edgeZone {
                let ratio = max(0, min(1, (y - (h - edgeZone)) / edgeZone))
                delta = ratio * 9.0
            }
            guard abs(delta) > 0.2 else { return }
            let minOffset = -cv.adjustedContentInset.top
            let maxOffset = max(minOffset, cv.contentSize.height - cv.bounds.height + cv.adjustedContentInset.bottom)
            let nextY = min(max(cv.contentOffset.y + delta, minOffset), maxOffset)
            if abs(nextY - cv.contentOffset.y) > 0.1 {
                cv.contentOffset.y = nextY
                let ptInContent = CGPoint(x: lastDragViewportPoint.x, y: lastDragViewportPoint.y + nextY)
                if let hitIdx = tokenIndex(at: ptInContent, in: cv), hitIdx != lastSweepEndIndex {
                    lastSweepEndIndex = hitIdx
                    setSelection(min(anchor, hitIdx)...max(anchor, hitIdx), haptic: true)
                }
            }
        }

        func gestureRecognizer(_ gestureRecognizer: UIGestureRecognizer, shouldRecognizeSimultaneouslyWith otherGestureRecognizer: UIGestureRecognizer) -> Bool {
            // Once press-sweep is active, pause vertical scroll so drag sweeps tokens cleanly.
            if gestureRecognizer.state == .began || gestureRecognizer.state == .changed {
                return false
            }
            return true
        }
    }
}
