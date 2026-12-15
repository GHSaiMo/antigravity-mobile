import Foundation
import NaturalLanguage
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
    /// Protects URLs, file paths (+line refs), CLI flags, semver tags, slash/@ mentions,
    /// hex colors, and snake_case / camelCase / dot.member technical identifiers from shattering.
    private static let atomicTechRegex: NSRegularExpression? = try? NSRegularExpression(
        pattern: #"https?://[^\s<>)\]"'”’]+|(?:[.~]?/[\w.\-/]+(?::\d+(?:-\d+)?)?|\b[\w\-]+(?:/[\w.\-]+)+(?::\d+)?)|--?[A-Za-z][A-Za-z0-9\-_]*(?:=[^\s,，。；;)]+)?|\bv?\d+\.\d+(?:\.\d+)*(?:-[A-Za-z0-9.\-]+)?\b|(?<!\w)[/@][A-Za-z0-9_\-.]+|#[0-9A-Fa-f]{3,8}\b|\b[A-Za-z_][A-Za-z0-9_]*(?:_[A-Za-z0-9_]+)+\b|\b[a-z]+[A-Z][A-Za-z0-9]*\b|\b[A-Za-z_]\w*(?:\.[A-Za-z_]\w+)+\b"#,
        options: []
    )

    private static let clauseSplitRegex: NSRegularExpression? = try? NSRegularExpression(
        pattern: #"[^，。！？；、,.!?;:\n]+[，。！？；、,.!?;:]?"#,
        options: []
    )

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
                case .divider, .image, .agentEmbed, .pluginCard:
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
    }

    private static func tokenizeProse(_ text: String, useClauseFallback: Bool) -> [ProseSpan] {
        let ns = text as NSString
        let fullRange = NSRange(location: 0, length: ns.length)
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
                spans.append(ProseSpan(text: trimmed, utf16Range: NSRange(location: loc, length: len), isPunctuation: false))
            }
            if !spans.isEmpty { return spans }
        }

        // 1. Protect atomic technical tokens first.
        var protectedRanges: [NSRange] = []
        if let re = atomicTechRegex {
            for m in re.matches(in: text, range: fullRange) {
                if let last = protectedRanges.last, m.range.location < last.location + last.length {
                    continue
                }
                protectedRanges.append(m.range)
            }
        }

        var result: [ProseSpan] = []
        var cursor = 0

        func emitNaturalSlice(_ sliceRange: NSRange) {
            guard sliceRange.length > 0 else { return }
            let sliceStr = ns.substring(with: sliceRange)
            let sliceNS = sliceStr as NSString
            let tokenizer = NLTokenizer(unit: .word)
            tokenizer.string = sliceStr

            var localCursor = 0
            func emitInterstitial(_ gap: NSRange) {
                guard gap.length > 0 else { return }
                let raw = sliceNS.substring(with: gap)
                var offset = 0
                for ch in raw {
                    let chLen = ch.utf16.count
                    if !ch.isWhitespace && !ch.isNewline {
                        let r = NSRange(location: sliceRange.location + gap.location + offset, length: chLen)
                        result.append(ProseSpan(text: String(ch), utf16Range: r, isPunctuation: true))
                    }
                    offset += chLen
                }
            }

            tokenizer.enumerateTokens(in: sliceStr.startIndex..<sliceStr.endIndex) { tokenRange, _ in
                let utf16Range = NSRange(tokenRange, in: sliceStr)
                if utf16Range.location > localCursor {
                    emitInterstitial(NSRange(location: localCursor, length: utf16Range.location - localCursor))
                }
                let word = sliceNS.substring(with: utf16Range)
                if !word.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    let absRange = NSRange(location: sliceRange.location + utf16Range.location, length: utf16Range.length)
                    let isPunct = word.unicodeScalars.allSatisfy { CharacterSet.punctuationCharacters.contains($0) || CharacterSet.symbols.contains($0) }
                    result.append(ProseSpan(text: word, utf16Range: absRange, isPunctuation: isPunct))
                }
                localCursor = utf16Range.location + utf16Range.length
                return true
            }
            if localCursor < sliceNS.length {
                emitInterstitial(NSRange(location: localCursor, length: sliceNS.length - localCursor))
            }
        }

        for prot in protectedRanges {
            if prot.location > cursor {
                emitNaturalSlice(NSRange(location: cursor, length: prot.location - cursor))
            }
            let protText = ns.substring(with: prot)
            result.append(ProseSpan(text: protText, utf16Range: prot, isPunctuation: false))
            cursor = prot.location + prot.length
        }
        if cursor < ns.length {
            emitNaturalSlice(NSRange(location: cursor, length: ns.length - cursor))
        }
        return result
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
        private var autoScrollLink: CADisplayLink?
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
            if let ip = cv.indexPathForItem(at: pointInContent) {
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

        private func startAutoScrollIfNeeded() {
            guard autoScrollLink == nil else { return }
            let link = CADisplayLink(target: self, selector: #selector(stepAutoScroll))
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
