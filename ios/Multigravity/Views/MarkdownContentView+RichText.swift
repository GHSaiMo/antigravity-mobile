import Foundation
import SwiftUI
import UIKit

/// Marks inline code runs inside SwiftUI `Text` so `InlineCodePillTextRenderer`
/// can paint continuous rounded neutral capsules per line without breaking wrapping.
@available(iOS 18.0, *)
struct InlineCodePillAttribute: TextAttribute {
    let spanID: Int
}

/// Renders soft neutral rounded pills behind inline code spans on iOS 18+.
/// Preserves native CoreText wrapping, multi-line continuation corners, and links.
@available(iOS 18.0, *)
struct InlineCodePillTextRenderer: TextRenderer {
    let isDark: Bool

    func draw(layout: Text.Layout, in ctx: inout GraphicsContext) {
        let fillColor = isDark
            ? Color.white.opacity(0.11)
            : Color.primary.opacity(0.068)
        let borderColor = isDark
            ? Color.white.opacity(0.09)
            : Color.primary.opacity(0.075)
        let hPad: CGFloat = 3.5
        let wrapContPad: CGFloat = 2.5
        let maxCornerRadius: CGFloat = 4.8

        var spanLineBounds: [Int: (firstLine: Int, lastLine: Int)] = [:]
        for (lineIdx, line) in layout.enumerated() {
            for run in line {
                if let attr = run[InlineCodePillAttribute.self] {
                    if let existing = spanLineBounds[attr.spanID] {
                        spanLineBounds[attr.spanID] = (
                            min(existing.firstLine, lineIdx),
                            max(existing.lastLine, lineIdx)
                        )
                    } else {
                        spanLineBounds[attr.spanID] = (lineIdx, lineIdx)
                    }
                }
            }
        }

        for (lineIdx, line) in layout.enumerated() {
            var activeSpanID: Int? = nil
            var groupMinX: CGFloat = 0
            var groupMaxX: CGFloat = 0
            var groupMinY: CGFloat = 0
            var groupMaxY: CGFloat = 0

            func flushPill() {
                guard let spanID = activeSpanID else { return }
                defer { activeSpanID = nil }
                guard groupMaxX > groupMinX, groupMaxY > groupMinY else { return }

                let bounds = spanLineBounds[spanID] ?? (lineIdx, lineIdx)
                let isFirstSeg = (lineIdx == bounds.firstLine)
                let isLastSeg = (lineIdx == bounds.lastLine)

                let left = groupMinX - (isFirstSeg ? hPad : wrapContPad)
                let right = groupMaxX + (isLastSeg ? hPad : wrapContPad)

                let lineRect = line.typographicBounds.rect
                let pillTop = max(lineRect.minY - 0.3, groupMinY - 1.2)
                let pillBottom = min(lineRect.maxY + 0.3, groupMaxY + 1.2)
                let pillHeight = pillBottom - pillTop
                guard pillHeight > 1 else { return }

                let r = min(maxCornerRadius, pillHeight * 0.28)
                let leftR = isFirstSeg ? r : r * 0.35
                let rightR = isLastSeg ? r : r * 0.35
                let rect = CGRect(x: left, y: pillTop, width: right - left, height: pillHeight)
                let radii = RectangleCornerRadii(
                    topLeading: leftR,
                    bottomLeading: leftR,
                    bottomTrailing: rightR,
                    topTrailing: rightR
                )
                let path = UnevenRoundedRectangle(cornerRadii: radii, style: .continuous).path(in: rect)
                ctx.fill(path, with: .color(fillColor))
                ctx.stroke(path, with: .color(borderColor), lineWidth: 0.5)
            }

            for run in line {
                if let attr = run[InlineCodePillAttribute.self] {
                    let r = run.typographicBounds.rect
                    if activeSpanID == attr.spanID {
                        groupMinX = min(groupMinX, r.minX)
                        groupMaxX = max(groupMaxX, r.maxX)
                        groupMinY = min(groupMinY, r.minY)
                        groupMaxY = max(groupMaxY, r.maxY)
                    } else {
                        flushPill()
                        activeSpanID = attr.spanID
                        groupMinX = r.minX
                        groupMaxX = r.maxX
                        groupMinY = r.minY
                        groupMaxY = r.maxY
                    }
                } else {
                    flushPill()
                }
            }
            flushPill()

            ctx.draw(line)
        }
    }
}

extension MarkdownContentView {
    // MARK: - Rich Text with File Icons and Inline Code Styler
    
    final class InlineMarkdownCache: @unchecked Sendable {
        struct Key: Hashable {
            let text: String
            let sizeCenti: Int
            let weight: Font.Weight
            let schemeTag: Int
            let enableInlineCopyLinks: Bool
        }

        static let shared = InlineMarkdownCache()
        private let lock = NSLock()
        private let maxEntries = 1200
        private let maxTotalChars = 240_000
        private let maxSingleChars = 8_000
        private var totalCachedChars = 0
        private var cache: [Key: AttributedString] = [:]
        private var insertionOrder: [Key] = []
        /// 1-slot buffer for active streaming frames so intermediate snapshots never evict completed history.
        private var streamingSlot: (key: Key, value: AttributedString)? = nil
        private nonisolated(unsafe) var memoryWarningObserver: NSObjectProtocol?

        private init() {
            memoryWarningObserver = NotificationCenter.default.addObserver(
                forName: UIApplication.didReceiveMemoryWarningNotification,
                object: nil,
                queue: nil
            ) { [weak self] _ in
                self?.clearAll()
            }
        }

        deinit {
            if let obs = memoryWarningObserver {
                NotificationCenter.default.removeObserver(obs)
            }
        }

        func clearAll() {
            lock.lock()
            cache.removeAll(keepingCapacity: false)
            insertionOrder.removeAll(keepingCapacity: false)
            totalCachedChars = 0
            streamingSlot = nil
            lock.unlock()
        }
        
        func get(_ key: Key, isStreaming: Bool = false) -> AttributedString? {
            lock.lock()
            defer { lock.unlock() }
            if let hit = cache[key] {
                return hit
            }
            if isStreaming, let slot = streamingSlot, slot.key == key {
                return slot.value
            }
            return nil
        }
        
        func set(_ key: Key, value: AttributedString, isStreaming: Bool = false) {
            lock.lock()
            defer { lock.unlock() }
            if isStreaming {
                streamingSlot = (key, value)
                return
            }
            let cost = key.text.utf16.count
            if cost > maxSingleChars {
                return
            }
            if cache[key] == nil {
                if cache.count >= maxEntries || totalCachedChars + cost > maxTotalChars {
                    let targetChars = (maxTotalChars * 4) / 5
                    var evicted = 0
                    while evicted < insertionOrder.count
                        && (cache.count >= maxEntries || totalCachedChars + cost > targetChars) {
                        let oldKey = insertionOrder[evicted]
                        if cache.removeValue(forKey: oldKey) != nil {
                            totalCachedChars = max(0, totalCachedChars - oldKey.text.utf16.count)
                        }
                        evicted += 1
                    }
                    if evicted > 0 {
                        insertionOrder.removeFirst(evicted)
                    }
                }
                insertionOrder.append(key)
                totalCachedChars += cost
            }
            cache[key] = value
        }
    }

    /// 缓存无内联公式图片的最终富文本预处理结果（AttributedString + 文件图标插入点），
    /// 避免 LazyVStack 滚回/重绘时重复执行 bare path 正则、HTML 拆解、AttributedString 转换与 runs 图标扫描。
    final class RichTextPreparedCache: @unchecked Sendable {
        struct Key: Hashable {
            let rawText: String
            let sizeCenti: Int
            let weight: Font.Weight
            let schemeTag: Int
            let enableInlineCopyLinks: Bool
        }

        struct Entry {
            let attr: AttributedString
            let icons: [(name: String, index: AttributedString.Index)]
        }

        static let shared = RichTextPreparedCache()
        private let lock = NSLock()
        private let maxEntries = 1000
        private let maxTotalChars = 240_000
        private let maxSingleChars = 8_000
        private var totalCachedChars = 0
        private var cache: [Key: Entry] = [:]
        private var insertionOrder: [Key] = []
        /// 1-slot buffer for active streaming frames so 60Hz snapshots never evict completed history.
        private var streamingSlot: (key: Key, entry: Entry)? = nil
        private nonisolated(unsafe) var memoryWarningObserver: NSObjectProtocol?

        private init() {
            memoryWarningObserver = NotificationCenter.default.addObserver(
                forName: UIApplication.didReceiveMemoryWarningNotification,
                object: nil,
                queue: nil
            ) { [weak self] _ in
                self?.clearAll()
            }
        }

        deinit {
            if let obs = memoryWarningObserver {
                NotificationCenter.default.removeObserver(obs)
            }
        }

        func clearAll() {
            lock.lock()
            cache.removeAll(keepingCapacity: false)
            insertionOrder.removeAll(keepingCapacity: false)
            totalCachedChars = 0
            streamingSlot = nil
            lock.unlock()
        }

        func get(_ key: Key, isStreaming: Bool = false) -> Entry? {
            lock.lock()
            defer { lock.unlock() }
            if let hit = cache[key] {
                return hit
            }
            if isStreaming, let slot = streamingSlot, slot.key == key {
                return slot.entry
            }
            return nil
        }

        func set(_ key: Key, value: Entry, isStreaming: Bool = false) {
            lock.lock()
            defer { lock.unlock() }
            if isStreaming {
                streamingSlot = (key, value)
                return
            }
            let cost = key.rawText.utf16.count
            if cost > maxSingleChars {
                return
            }
            if cache[key] == nil {
                if cache.count >= maxEntries || totalCachedChars + cost > maxTotalChars {
                    let targetChars = (maxTotalChars * 4) / 5
                    var evicted = 0
                    while evicted < insertionOrder.count
                        && (cache.count >= maxEntries || totalCachedChars + cost > targetChars) {
                        let oldKey = insertionOrder[evicted]
                        if cache.removeValue(forKey: oldKey) != nil {
                            totalCachedChars = max(0, totalCachedChars - oldKey.rawText.utf16.count)
                        }
                        evicted += 1
                    }
                    if evicted > 0 {
                        insertionOrder.removeFirst(evicted)
                    }
                }
                insertionOrder.append(key)
                totalCachedChars += cost
            }
            cache[key] = value
        }
    }

    private static let mediaLinkRegex = try? NSRegularExpression(
        pattern: #"(?:^|\s|<br\s*/?>)MEDIA:\s*([^\s\)\<\>\"\'\`]+)"#
    )

    private static func schemeCacheTag(_ colorScheme: ColorScheme?) -> Int {
        switch colorScheme {
        case .light: return 1
        case .dark: return 2
        case nil: return 0
        @unknown default: return 0
        }
    }

    private static let leadingOpeningBrackets: Set<Character> = Set("([{\"'（【「『《")
    private static let trailingClosingPunct: Set<Character> = Set(")]}\"',.;:!?）】。，；：！？、」』》")

    private static func isStyledInlineCodeRun(link: URL?, intent: InlinePresentationIntent?) -> Bool {
        guard intent?.contains(.code) == true else { return false }
        guard let link else { return true }
        return InlineCopyActionRegistry.isInternalCopyURL(link, kind: .code)
    }

    private static func makeInlineCodeSpacer(for neighbor: Character, isLeading: Bool, size: CGFloat) -> AttributedString {
        let str: String
        let scale: CGFloat
        if neighbor.isWhitespace {
            str = " "
            scale = 0.35
        } else if (isLeading && leadingOpeningBrackets.contains(neighbor))
                    || (!isLeading && trailingClosingPunct.contains(neighbor)) {
            str = "\u{00A0}"
            scale = 0.60
        } else {
            str = " "
            scale = 0.68
        }
        var spacer = AttributedString(str)
        spacer.font = .system(size: size * scale, design: .monospaced)
        return spacer
    }

    private static func appendAttributedRange(
        _ range: Range<AttributedString.Index>,
        in fullAttr: AttributedString,
        size: CGFloat,
        into segments: inout [Text],
        nextSpanID: inout Int
    ) {
        guard range.lowerBound < range.upperBound else { return }
        let slice = fullAttr[range]
        var hasInlineCode = false
        for run in slice.runs {
            if Self.isStyledInlineCodeRun(link: run.link, intent: run.inlinePresentationIntent) {
                hasInlineCode = true
                break
            }
        }
        guard hasInlineCode else {
            segments.append(Text(AttributedString(slice)))
            return
        }

        let chars = fullAttr.characters
        var plainStart = range.lowerBound
        var pendingPlain = AttributedString()

        func appendPlain(upTo end: AttributedString.Index) {
            if plainStart < end {
                pendingPlain.append(AttributedString(fullAttr[plainStart..<end]))
            }
        }

        func flushPendingPlain() {
            if !pendingPlain.characters.isEmpty {
                segments.append(Text(pendingPlain))
                pendingPlain = AttributedString()
            }
        }

        for run in slice.runs {
            let isInlineCode = Self.isStyledInlineCodeRun(link: run.link, intent: run.inlinePresentationIntent)
            guard isInlineCode else { continue }

            appendPlain(upTo: run.range.lowerBound)

            let prevChar: Character? = run.range.lowerBound > chars.startIndex
                ? chars[chars.index(before: run.range.lowerBound)]
                : nil
            let nextChar: Character? = run.range.upperBound < chars.endIndex
                ? chars[run.range.upperBound]
                : nil

            // Keep the inline code span itself 100% pure (zero NBSP/WJ inside code) so long wrapped
            // tokens never orphan an empty spacer line; reserve balanced breathing room outside the span
            // by coalescing spacers into adjacent plain AttributedString buffers.
            if let prev = prevChar {
                pendingPlain.append(makeInlineCodeSpacer(for: prev, isLeading: true, size: size))
            }

            let spanID = nextSpanID
            nextSpanID += 1
            if #available(iOS 18.0, *) {
                flushPendingPlain()
                segments.append(
                    Text(AttributedString(fullAttr[run.range]))
                        .customAttribute(InlineCodePillAttribute(spanID: spanID))
                )
            } else {
                pendingPlain.append(AttributedString(fullAttr[run.range]))
            }

            if let next = nextChar {
                pendingPlain.append(makeInlineCodeSpacer(for: next, isLeading: false, size: size))
            }

            plainStart = run.range.upperBound
        }

        appendPlain(upTo: range.upperBound)
        flushPendingPlain()
    }

    private static func buildText(
        from attr: AttributedString,
        icons: [(name: String, index: AttributedString.Index)],
        size: CGFloat
    ) -> Text {
        var segments: [Text] = []
        var nextSpanID = 1
        guard !icons.isEmpty else {
            appendAttributedRange(attr.startIndex..<attr.endIndex, in: attr, size: size, into: &segments, nextSpanID: &nextSpanID)
            return BalancedTextConcat.join(segments)
        }
        segments.reserveCapacity(icons.count * 3 + 1)
        var currentIndex = attr.startIndex
        let iconOffset: CGFloat = (size <= 13) ? -2.2 : -2.0
        for icon in icons {
            if icon.index > currentIndex {
                appendAttributedRange(currentIndex..<icon.index, in: attr, size: size, into: &segments, nextSpanID: &nextSpanID)
            }
            segments.append(Text(Image(icon.name)).baselineOffset(iconOffset))
            segments.append(Text("\u{2009}"))
            if icon.index > currentIndex { currentIndex = icon.index }
        }
        if currentIndex < attr.endIndex {
            appendAttributedRange(currentIndex..<attr.endIndex, in: attr, size: size, into: &segments, nextSpanID: &nextSpanID)
        }
        return BalancedTextConcat.join(segments)
    }
    
    enum RichInlineOverlayOp {
        case icon(name: String, at: AttributedString.Index)
        case mathImage(formula: RenderedMathFormula, meta: InlineMathCopyMeta, range: Range<AttributedString.Index>)

        var sortIndex: AttributedString.Index {
            switch self {
            case .icon(_, let idx): return idx
            case .mathImage(_, _, let range): return range.lowerBound
            }
        }
    }

    struct PreparedRichAttributedData {
        let attr: AttributedString
        let overlays: [RichInlineOverlayOp]
    }

    static func prepareRichAttributedData(
        _ rawText: String,
        size: CGFloat = 15,
        weight: Font.Weight = .regular,
        colorScheme: ColorScheme? = nil,
        inlineMathImages: [String: RenderedMathFormula] = [:],
        isStreaming: Bool = false,
        enableInlineCopyLinks: Bool = true,
        maxInlineWidth: CGFloat? = nil
    ) -> PreparedRichAttributedData {
        let hasInlineMathDelimiters = rawText.contains("$") || rawText.contains(#"\("#) || rawText.contains(#"\["#)
        let canUsePreparedCache = inlineMathImages.isEmpty && !hasInlineMathDelimiters
        let preparedKey: RichTextPreparedCache.Key? = canUsePreparedCache
            ? RichTextPreparedCache.Key(
                rawText: rawText,
                sizeCenti: Int(size * 100),
                weight: weight,
                schemeTag: schemeCacheTag(colorScheme),
                enableInlineCopyLinks: enableInlineCopyLinks
            )
            : nil
        if let key = preparedKey,
           let cached = RichTextPreparedCache.shared.get(key, isStreaming: isStreaming),
           (!enableInlineCopyLinks || InlineCopyActionRegistry.shared.allInternalCopyLinksAlive(in: cached.attr)) {
            let overlays = cached.icons.map { RichInlineOverlayOp.icon(name: $0.name, at: $0.index) }
            return PreparedRichAttributedData(attr: cached.attr, overlays: overlays)
        }

        struct ExtractedInlineMath {
            let token: String
            let latex: String
            let isDisplay: Bool
            let fallback: String
            let meta: InlineMathCopyMeta
        }
        
        let sanitizedRawText = InlineCopyActionRegistry.stripSpoofedInternalLinks(in: rawText)
        var extractedMath: [ExtractedInlineMath] = []
        var nextFormulaOrdinal = 0
        var text = sanitizedRawText
        if hasInlineMathDelimiters {
            let segments = MathSymbolProcessor.splitInlineMathPreservingCodeSpans(in: sanitizedRawText)
            var rebuilt = ""
            rebuilt.reserveCapacity(sanitizedRawText.count)
            for seg in segments {
                switch seg {
                case .text(let s):
                    if s.contains("\\") {
                        if s.contains("`") {
                            let codeSegs = splitCodeSpans(in: s)
                            rebuilt.append(codeSegs.map { $0.isCode ? $0.content : MathSymbolProcessor.processBareLatex($0.content) }.joined())
                        } else {
                            rebuilt.append(MathSymbolProcessor.processBareLatex(s))
                        }
                    } else {
                        rebuilt.append(s)
                    }
                case .math(let latex, let isDisplay):
                    let trimmedFull = latex.trimmingCharacters(in: .whitespacesAndNewlines)
                    let chunks = MathSymbolProcessor.inlineKaTeXChunks(latex, isDisplay: isDisplay)
                    let formulaOrdinal = nextFormulaOrdinal
                    if !chunks.isEmpty {
                        nextFormulaOrdinal += 1
                    }
                    for (chunkIdx, chunk) in chunks.enumerated() {
                        if chunkIdx > 0 {
                            rebuilt.append("\u{200B}")
                        }
                        let token = "\u{E020}M\(extractedMath.count)\u{E021}"
                        let meta = InlineMathCopyMeta(
                            formulaOrdinal: formulaOrdinal,
                            chunkIndex: chunkIdx,
                            chunkCount: chunks.count,
                            rawSlice: chunk.rawSlice,
                            fullLatex: trimmedFull,
                            isDisplay: chunk.isDisplay
                        )
                        extractedMath.append(
                            ExtractedInlineMath(
                                token: token,
                                latex: chunk.renderLatex,
                                isDisplay: chunk.isDisplay,
                                fallback: chunk.fallbackText,
                                meta: meta
                            )
                        )
                        rebuilt.append(token)
                    }
                }
            }
            text = rebuilt
        } else if sanitizedRawText.contains("\\") {
            if sanitizedRawText.contains("`") {
                let codeSegs = splitCodeSpans(in: sanitizedRawText)
                text = codeSegs.map { $0.isCode ? $0.content : MathSymbolProcessor.processBareLatex($0.content) }.joined()
            } else {
                text = MathSymbolProcessor.processBareLatex(sanitizedRawText)
            }
        }
        
        text = replaceHtmlBreaks(in: text)
        text = unwrapBacktickBold(in: text)
        
        // Auto-link bare implementation_plan.md, walkthrough.md, task.md outside code spans
        func autoLinkPlans(in s: String) -> String {
            var res = s
            if res.contains("implementation_plan.md") && !res.contains("[implementation_plan.md]") && !res.contains("](implementation_plan.md)") {
                res = res.replacingOccurrences(of: "implementation_plan.md", with: "[implementation_plan.md](implementation_plan.md)")
            }
            if res.contains("walkthrough.md") && !res.contains("[walkthrough.md]") && !res.contains("](walkthrough.md)") {
                res = res.replacingOccurrences(of: "walkthrough.md", with: "[walkthrough.md](walkthrough.md)")
            }
            if res.contains("task.md") && !res.contains("[task.md]") && !res.contains("](task.md)") {
                res = res.replacingOccurrences(of: "task.md", with: "[task.md](task.md)")
            }
            return res
        }
        
        if text.contains("implementation_plan.md") || text.contains("walkthrough.md") || text.contains("task.md") {
            if text.contains("`") {
                let segments = splitCodeSpans(in: text)
                text = segments.map { segment in
                    segment.isCode ? segment.content : autoLinkPlans(in: segment.content)
                }.joined()
            } else {
                text = autoLinkPlans(in: text)
            }
        }
        
        // Auto-link MEDIA: paths (e.g. MEDIA:/path/to/image.png) into clickable image links
        if text.contains("MEDIA:"), let regex = Self.mediaLinkRegex {
            let nsText = text as NSString
            let matches = regex.matches(in: text, range: NSRange(location: 0, length: nsText.length))
            if !matches.isEmpty {
                var replaced = ""
                var lastEnd = 0
                for match in matches {
                    if match.range.location > lastEnd {
                        replaced += nsText.substring(with: NSRange(location: lastEnd, length: match.range.location - lastEnd))
                    }
                    let rawPath = nsText.substring(with: match.range(at: 1))
                    let clean = rawPath.trimmingCharacters(in: CharacterSet(charactersIn: "`\"'()[]<>"))
                    let fn = (clean as NSString).lastPathComponent
                    let linkTarget = (clean.hasPrefix("file://") || clean.hasPrefix("http://") || clean.hasPrefix("https://")) ? clean : "file://\(clean)"
                    let actionText = isVideoURL(clean) ? String(localized: "点击预览并播放视频") : String(localized: "点击放大查看图片")
                    replaced += "\n[\(actionText) (\(fn))](\(linkTarget))"
                    lastEnd = match.range.location + match.range.length
                }
                if lastEnd < nsText.length {
                    replaced += nsText.substring(with: NSRange(location: lastEnd, length: nsText.length - lastEnd))
                }
                text = replaced
            }
        }

        // Auto-link bare http(s):// URLs (and standalone URL code spans) outside existing links
        if Self.containsWebURLScheme(text) {
            text = autoLinkBareWebURLs(in: text)
        }

        // Auto-link bare local previewable file paths (POSIX / ~/ / Windows) outside code spans & existing links
        if text.contains("/") || text.contains("\\") {
            text = autoLinkBareLocalPaths(in: text)
        }
        
        let inlineMathCopyFallbacks: [String: String] = extractedMath.isEmpty
            ? [:]
            : Dictionary(uniqueKeysWithValues: extractedMath.map { ($0.token, $0.fallback) })
        var attr = renderInlineMarkdownNormalized(
            text,
            size: size,
            weight: weight,
            colorScheme: colorScheme,
            isStreaming: isStreaming,
            enableInlineCopyLinks: enableInlineCopyLinks,
            inlineMathCopyFallbacks: inlineMathCopyFallbacks
        )
        
        var overlayOps: [RichInlineOverlayOp] = []
        
        if !extractedMath.isEmpty {
            let isDark = (colorScheme == .dark)
            let mathFontSize = size
            for item in extractedMath {
                guard let tokenRange = attr.range(of: item.token) else { continue }
                let shouldUseRich = item.isDisplay || MathSymbolProcessor.shouldRenderInlineKaTeX(item.latex)
                if shouldUseRich {
                    let key = KaTeXRenderEngine.cacheKey(
                        latex: item.latex,
                        displayMode: item.isDisplay,
                        fontSize: mathFontSize,
                        isDark: isDark
                    )
                    let formula = inlineMathImages[key] ?? KaTeXRenderEngine.shared.cached(
                        latex: item.latex,
                        displayMode: item.isDisplay,
                        fontSize: mathFontSize,
                        isDark: isDark
                    )
                    if let formula {
                        overlayOps.append(.mathImage(formula: formula.fitted(maxWidth: maxInlineWidth), meta: item.meta, range: tokenRange))
                        continue
                    }
                }
                // Simple formula or fallback while rendering: replace in-place keeping surrounding bold/link attributes
                // and attach InlineMathCopyMeta so selection copy still restores raw LaTeX.
                let existingAttrs = attr[tokenRange].runs.first?.attributes ?? AttributeContainer()
                var replacement = AttributedString(item.fallback, attributes: existingAttrs)
                replacement[MgyInlineMathAttributedKey.self] = item.meta
                attr.replaceSubrange(tokenRange, with: replacement)
            }
        }
        
        // Re-locate math image ranges after in-place text replacements shifted AttributedString indices
        if !overlayOps.isEmpty {
            overlayOps.removeAll(keepingCapacity: true)
            let isDark = (colorScheme == .dark)
            let mathFontSize = size
            for item in extractedMath {
                guard let tokenRange = attr.range(of: item.token) else { continue }
                let key = KaTeXRenderEngine.cacheKey(
                    latex: item.latex,
                    displayMode: item.isDisplay,
                    fontSize: mathFontSize,
                    isDark: isDark
                )
                if let formula = inlineMathImages[key] ?? KaTeXRenderEngine.shared.cached(
                    latex: item.latex,
                    displayMode: item.isDisplay,
                    fontSize: mathFontSize,
                    isDark: isDark
                ) {
                    overlayOps.append(.mathImage(formula: formula.fitted(maxWidth: maxInlineWidth), meta: item.meta, range: tokenRange))
                }
            }
        }
        
        // File link icon insertions
        if (text.contains("[") && text.contains("](")) || Self.containsWebURLScheme(text) || text.range(of: "file://", options: .caseInsensitive) != nil {
            var currentLinkUrl: URL? = nil
            var currentLinkRunsText = ""
            var currentLinkStartIndex: AttributedString.Index? = nil
            
            func finishCurrentLink() {
                guard let url = currentLinkUrl, let startIdx = currentLinkStartIndex else { return }
                let linkText = currentLinkRunsText.trimmingCharacters(in: .whitespacesAndNewlines)
                if !InlineCopyActionRegistry.isInternalCopyURL(url),
                   url.scheme?.lowercased() != "conversation",
                   !Self.isExternalWebURL(url),
                   let icon = FileIconResolver.resolveIcon(for: linkText) ?? FileIconResolver.resolveIcon(for: url.absoluteString) {
                    overlayOps.append(.icon(name: icon, at: startIdx))
                }
                currentLinkUrl = nil
                currentLinkRunsText = ""
                currentLinkStartIndex = nil
            }
            
            for run in attr.runs {
                if let link = run.link, !InlineCopyActionRegistry.isInternalCopyURL(link) {
                    if let activeUrl = currentLinkUrl, activeUrl == link {
                        currentLinkRunsText += String(attr[run.range].characters)
                    } else {
                        finishCurrentLink()
                        currentLinkUrl = link
                        currentLinkRunsText = String(attr[run.range].characters)
                        currentLinkStartIndex = run.range.lowerBound
                    }
                } else {
                    finishCurrentLink()
                }
            }
            finishCurrentLink()
        }
        
        if let key = preparedKey {
            let iconList: [(name: String, index: AttributedString.Index)] = overlayOps.compactMap { op in
                if case .icon(let name, let idx) = op {
                    return (name: name, index: idx)
                }
                return nil
            }.sorted { $0.index < $1.index }
            RichTextPreparedCache.shared.set(key, value: .init(attr: attr, icons: iconList), isStreaming: isStreaming)
            let sortedOps = iconList.map { RichInlineOverlayOp.icon(name: $0.name, at: $0.index) }
            return PreparedRichAttributedData(attr: attr, overlays: sortedOps)
        }

        overlayOps.sort { $0.sortIndex < $1.sortIndex }
        return PreparedRichAttributedData(attr: attr, overlays: overlayOps)
    }

    public static func renderRichText(
        _ rawText: String,
        size: CGFloat = 15,
        weight: Font.Weight = .regular,
        colorScheme: ColorScheme? = nil,
        inlineMathImages: [String: RenderedMathFormula] = [:],
        isStreaming: Bool = false,
        enableInlineCopyLinks: Bool = true,
        maxInlineWidth: CGFloat? = nil
    ) -> Text {
        let prepared = prepareRichAttributedData(
            rawText,
            size: size,
            weight: weight,
            colorScheme: colorScheme,
            inlineMathImages: inlineMathImages,
            isStreaming: isStreaming,
            enableInlineCopyLinks: enableInlineCopyLinks,
            maxInlineWidth: maxInlineWidth
        )
        let attr = prepared.attr
        let overlayOps = prepared.overlays
        if overlayOps.isEmpty {
            return buildText(from: attr, icons: [], size: size)
        }
        
        var segments: [Text] = []
        segments.reserveCapacity(overlayOps.count * 3 + 1)
        var nextSpanID = 1
        var currentIndex = attr.startIndex
        let iconOffset: CGFloat = (size <= 13) ? -2.2 : -2.0
        
        for op in overlayOps {
            switch op {
            case .icon(let iconName, let idx):
                if idx > currentIndex {
                    appendAttributedRange(currentIndex..<idx, in: attr, size: size, into: &segments, nextSpanID: &nextSpanID)
                }
                segments.append(Text(Image(iconName)).baselineOffset(iconOffset))
                segments.append(Text("\u{2009}"))
                if idx > currentIndex { currentIndex = idx }
            case .mathImage(let formula, _, let range):
                guard range.lowerBound >= currentIndex else { continue }
                if range.lowerBound > currentIndex {
                    appendAttributedRange(currentIndex..<range.lowerBound, in: attr, size: size, into: &segments, nextSpanID: &nextSpanID)
                }
                segments.append(Text(Image(uiImage: formula.image)).baselineOffset(-formula.baselineFromBottom))
                currentIndex = range.upperBound
            }
        }
        
        if currentIndex < attr.endIndex {
            appendAttributedRange(currentIndex..<attr.endIndex, in: attr, size: size, into: &segments, nextSpanID: &nextSpanID)
        }
        
        return BalancedTextConcat.join(segments)
    }
    
    // MARK: - Markdown Attributed String Styler
    
    static let cjkDelimiterMarker = "\u{FE50}" // Small comma (Unicode category Po - Punctuation, other)
    
    static let cjkDelimiterPatterns: [NSRegularExpression] = {
        let patternStrings = [
            (#"(?<!\*)\*\*\*(?!\*)"#, #"(?:[^\*]|\*(?!\*\*))+?"#, #"(?<!\*)\*\*\*(?!\*)"#),
            (#"(?<!\*)\*\*(?!\*)"#, #"(?:[^\*]|\*(?!\*))+?"#, #"(?<!\*)\*\*(?!\*)"#),
            (#"(?<!~)~~(?!~)"#, #"(?:[^~]|~(?!~))+?"#, #"(?<!~)~~(?!~)"#),
            (#"(?<![A-Za-z0-9_])__(?!_)"#, #"(?:[^_]|_(?!_))+?"#, #"(?<!_)__(?![A-Za-z0-9_])"#),
            (#"(?<!\*)\*(?!\*)"#, #"[^\*\n]+?"#, #"(?<!\*)\*(?!\*)"#),
            (#"(?<![A-Za-z0-9_\\\{\}])_(?![_\{])"#, #"[^_\n\{\}]+?"#, #"(?<![_\\\{\}])_(?![A-Za-z0-9_\{])"#)
        ]
        return patternStrings.compactMap { (openPat, innerPat, closePat) in
            try? NSRegularExpression(pattern: "(\(openPat))(\(innerPat))(\(closePat))")
        }
    }()
    
    // MARK: - HTML Line Break, Inline HTML Tags & Inline Code Processor
    
    static let htmlBreakRegex = try? NSRegularExpression(
        pattern: #"[ \t]*<(?:\/br|br\b[^>]*\/?)>[ \t]*\n?"#,
        options: [.caseInsensitive]
    )
    static let htmlBoldRegex = try? NSRegularExpression(
        pattern: #"<(b|strong)\b[^>]*>([\s\S]*?)<\/\1>"#,
        options: [.caseInsensitive]
    )
    static let htmlItalicRegex = try? NSRegularExpression(
        pattern: #"<(i|em)\b[^>]*>([\s\S]*?)<\/\1>"#,
        options: [.caseInsensitive]
    )
    static let htmlStrikeRegex = try? NSRegularExpression(
        pattern: #"<(s|del|strike)\b[^>]*>([\s\S]*?)<\/\1>"#,
        options: [.caseInsensitive]
    )
    static let htmlCodeRegex = try? NSRegularExpression(
        pattern: #"<(code|kbd)\b[^>]*>([\s\S]*?)<\/\1>"#,
        options: [.caseInsensitive]
    )
    static let htmlMarkRegex = try? NSRegularExpression(
        pattern: #"<mark\b[^>]*>([\s\S]*?)<\/mark>"#,
        options: [.caseInsensitive]
    )
    static let htmlUnderlineRegex = try? NSRegularExpression(
        pattern: #"<(u|ins)\b[^>]*>([\s\S]*?)<\/\1>"#,
        options: [.caseInsensitive]
    )
    static let htmlSupRegex = try? NSRegularExpression(
        pattern: #"<sup\b[^>]*>([\s\S]*?)<\/sup>"#,
        options: [.caseInsensitive]
    )
    static let htmlSubRegex = try? NSRegularExpression(
        pattern: #"<sub\b[^>]*>([\s\S]*?)<\/sub>"#,
        options: [.caseInsensitive]
    )
    // Orphaned residual <summary>/<details> tag fallback when not parsed as a block-level `.details` node.
    static let htmlSummaryRegex = try? NSRegularExpression(
        pattern: #"<summary\b[^>]*>([\s\S]*?)<\/summary>"#,
        options: [.caseInsensitive]
    )
    static let htmlOrphanSummaryTagRegex = try? NSRegularExpression(
        pattern: #"<\/?summary\b[^>]*>"#,
        options: [.caseInsensitive]
    )
    static let htmlDetailsTagRegex = try? NSRegularExpression(
        pattern: #"<\/?details\b[^>]*>"#,
        options: [.caseInsensitive]
    )
    static let markdownHighlightRegex = try? NSRegularExpression(
        pattern: #"(?<!=)==([^=\n]+)==(?!=)"#
    )
    /// Private-use sentinels delimiting `==highlight==` and `<mark>` spans across Markdown parsing.
    static let highlightStartMarker: Character = "\u{E016}"
    static let highlightEndMarker: Character = "\u{E017}"
    private static let highlightStartMarkerString = "\u{E016}"
    private static let highlightEndMarkerString = "\u{E017}"

    private static func wrapHighlightMatches(in input: String, using regex: NSRegularExpression) -> String {
        let ns = input as NSString
        let matches = regex.matches(in: input, range: NSRange(location: 0, length: ns.length))
        guard !matches.isEmpty else { return input }
        var out = input
        for m in matches.reversed() {
            let inner = ns.substring(with: m.range(at: 1))
            let replacement: String
            if inner.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                replacement = inner
            } else {
                replacement = "\(highlightStartMarkerString)\(inner)\(highlightEndMarkerString)"
            }
            out = (out as NSString).replacingCharacters(in: m.range, with: replacement)
        }
        return out
    }
    
    /// Splits text into inline code segments (wrapped in backticks) and regular markdown text segments.
    public nonisolated static func splitCodeSpans(in text: String) -> [(content: String, isCode: Bool)] {
        guard text.contains("`") else {
            return [(content: text, isCode: false)]
        }
        
        var segments: [(content: String, isCode: Bool)] = []
        let chars = Array(text)
        var i = 0
        var lastIdx = 0
        
        while i < chars.count {
            if chars[i] == "`" {
                let tickStart = i
                while i < chars.count && chars[i] == "`" {
                    i += 1
                }
                let tickLen = i - tickStart
                
                var closeFound = false
                var j = i
                while j < chars.count {
                    if chars[j] == "`" {
                        let cStart = j
                        while j < chars.count && chars[j] == "`" {
                            j += 1
                        }
                        if (j - cStart) == tickLen {
                            closeFound = true
                            if tickStart > lastIdx {
                                segments.append((String(chars[lastIdx..<tickStart]), false))
                            }
                            segments.append((String(chars[tickStart..<j]), true))
                            i = j
                            lastIdx = j
                            break
                        }
                    } else {
                        j += 1
                    }
                }
                if !closeFound {
                    i = tickStart + tickLen
                }
            } else {
                i += 1
            }
        }
        if lastIdx < chars.count {
            segments.append((String(chars[lastIdx..<chars.count]), false))
        }
        return segments
    }
    
    public nonisolated static func codeSpanIndexSet(in text: String) -> IndexSet {
        guard text.contains("`") else { return IndexSet() }
        var occupied = IndexSet()
        var loc = 0
        for seg in splitCodeSpans(in: text) {
            let len = (seg.content as NSString).length
            if seg.isCode && len > 0 {
                occupied.insert(integersIn: loc ..< (loc + len))
            }
            loc += len
        }
        return occupied
    }
    
    /// Replaces HTML line breaks, common inline HTML tags, ==highlight==, and HTML entities while protecting inline code spans.
    public static func replaceHtmlBreaks(in text: String) -> String {
        guard text.contains("<") || text.contains("&") || text.contains("==") else {
            return text
        }
        
        let replaceInString = { (s: String) -> String in
            var out = s
            if out.contains("<") {
                if let regex = htmlBreakRegex {
                    out = regex.stringByReplacingMatches(in: out, options: [], range: NSRange(location: 0, length: (out as NSString).length), withTemplate: "\n")
                }
                if let regex = htmlBoldRegex {
                    out = regex.stringByReplacingMatches(in: out, options: [], range: NSRange(location: 0, length: (out as NSString).length), withTemplate: "**$2**")
                }
                if let regex = htmlItalicRegex {
                    out = regex.stringByReplacingMatches(in: out, options: [], range: NSRange(location: 0, length: (out as NSString).length), withTemplate: "*$2*")
                }
                if let regex = htmlStrikeRegex {
                    out = regex.stringByReplacingMatches(in: out, options: [], range: NSRange(location: 0, length: (out as NSString).length), withTemplate: "~~$2~~")
                }
                if let regex = htmlCodeRegex {
                    out = regex.stringByReplacingMatches(in: out, options: [], range: NSRange(location: 0, length: (out as NSString).length), withTemplate: "`$2`")
                }
                if let regex = htmlMarkRegex {
                    out = wrapHighlightMatches(in: out, using: regex)
                }
                if let regex = htmlUnderlineRegex {
                    out = regex.stringByReplacingMatches(in: out, options: [], range: NSRange(location: 0, length: (out as NSString).length), withTemplate: "$2")
                }
                if let regex = htmlSupRegex {
                    let ns = out as NSString
                    let matches = regex.matches(in: out, range: NSRange(location: 0, length: ns.length))
                    for m in matches.reversed() {
                        let inner = ns.substring(with: m.range(at: 1))
                        let converted = MathSymbolProcessor.cleanMathExpression("^{\(inner)}")
                        out = (out as NSString).replacingCharacters(in: m.range, with: converted)
                    }
                }
                if let regex = htmlSubRegex {
                    let ns = out as NSString
                    let matches = regex.matches(in: out, range: NSRange(location: 0, length: ns.length))
                    for m in matches.reversed() {
                        let inner = ns.substring(with: m.range(at: 1))
                        let converted = MathSymbolProcessor.cleanMathExpression("_{\(inner)}")
                        out = (out as NSString).replacingCharacters(in: m.range, with: converted)
                    }
                }
                if let regex = htmlSummaryRegex {
                    out = regex.stringByReplacingMatches(in: out, options: [], range: NSRange(location: 0, length: (out as NSString).length), withTemplate: "**▸ $1**\n")
                }
                if let regex = htmlOrphanSummaryTagRegex {
                    out = regex.stringByReplacingMatches(in: out, options: [], range: NSRange(location: 0, length: (out as NSString).length), withTemplate: "")
                }
                if let regex = htmlDetailsTagRegex {
                    out = regex.stringByReplacingMatches(in: out, options: [], range: NSRange(location: 0, length: (out as NSString).length), withTemplate: "")
                }
            }
            if out.contains("=="), let regex = markdownHighlightRegex {
                out = wrapHighlightMatches(in: out, using: regex)
            }
            if out.contains("&") {
                out = out
                    .replacingOccurrences(of: "&nbsp;", with: "\u{00A0}", options: .caseInsensitive)
                    .replacingOccurrences(of: "&#160;", with: "\u{00A0}")
                    .replacingOccurrences(of: "&mdash;", with: "—")
                    .replacingOccurrences(of: "&ndash;", with: "–")
                    .replacingOccurrences(of: "&hellip;", with: "…")
                    .replacingOccurrences(of: "&rarr;", with: "→")
                    .replacingOccurrences(of: "&larr;", with: "←")
                    .replacingOccurrences(of: "&harr;", with: "↔")
                    .replacingOccurrences(of: "&rArr;", with: "⇒")
                    .replacingOccurrences(of: "&lArr;", with: "⇐")
                    .replacingOccurrences(of: "&hArr;", with: "⇔")
                    .replacingOccurrences(of: "&times;", with: "×")
                    .replacingOccurrences(of: "&divide;", with: "÷")
                    .replacingOccurrences(of: "&plusmn;", with: "±")
                    .replacingOccurrences(of: "&le;", with: "≤")
                    .replacingOccurrences(of: "&ge;", with: "≥")
                    .replacingOccurrences(of: "&ne;", with: "≠")
                    .replacingOccurrences(of: "&approx;", with: "≈")
                    .replacingOccurrences(of: "&equiv;", with: "≡")
                    .replacingOccurrences(of: "&infin;", with: "∞")
                    .replacingOccurrences(of: "&bull;", with: "•")
                    .replacingOccurrences(of: "&middot;", with: "·")
                    .replacingOccurrences(of: "&deg;", with: "°")
                    .replacingOccurrences(of: "&copy;", with: "©")
                    .replacingOccurrences(of: "&reg;", with: "®")
                    .replacingOccurrences(of: "&trade;", with: "™")
                    .replacingOccurrences(of: "&lt;", with: "<")
                    .replacingOccurrences(of: "&gt;", with: ">")
                    .replacingOccurrences(of: "&quot;", with: "\"")
                    .replacingOccurrences(of: "&#39;", with: "'")
                    .replacingOccurrences(of: "&#039;", with: "'")
                    .replacingOccurrences(of: "&apos;", with: "'")
                    .replacingOccurrences(of: "&amp;", with: "&")
            }
            return out
        }
        
        guard text.contains("`") else {
            return replaceInString(text)
        }
        
        let segments = splitCodeSpans(in: text)
        return segments.map { segment in
            segment.isCode ? segment.content : replaceInString(segment.content)
        }.joined()
    }
    
    // Unwraps bold text mistakenly wrapped in inline code backticks,
    // e.g. "`** BUILD SUCCEEDED **`" -> "**BUILD SUCCEEDED**"
    // so it parses and renders as true bold text rather than raw code with asterisks.
    // Uses splitCodeSpans to avoid matching across distinct code span boundaries (e.g. `code1`**、**`code2`).
    public static func unwrapBacktickBold(in text: String) -> String {
        guard text.contains("`") && text.contains("**") else { return text }
        let segments = splitCodeSpans(in: text)
        return segments.map { segment in
            guard segment.isCode else { return segment.content }
            var trimmed = segment.content
            while trimmed.hasPrefix("`") { trimmed.removeFirst() }
            while trimmed.hasSuffix("`") { trimmed.removeLast() }
            let innerTrimmed = trimmed.trimmingCharacters(in: .whitespaces)
            if innerTrimmed.hasPrefix("***") && innerTrimmed.hasSuffix("***") && innerTrimmed.count >= 6 {
                let boldContent = innerTrimmed.dropFirst(3).dropLast(3).trimmingCharacters(in: .whitespaces)
                return "***\(boldContent)***"
            } else if innerTrimmed.hasPrefix("**") && innerTrimmed.hasSuffix("**") && innerTrimmed.count >= 4 {
                let boldContent = innerTrimmed.dropFirst(2).dropLast(2).trimmingCharacters(in: .whitespaces)
                return "**\(boldContent)**"
            }
            return segment.content
        }.joined()
    }
    
    // Normalizes inner whitespace in bold markdown, e.g. "** text **" -> " **text** "
    static let boldPairRegex = try? NSRegularExpression(
        pattern: #"(?<!\*)(\*{2,3})((?:[^\*]|\*(?!\*))+?)\1(?!\*)"#
    )
    
    static func normalizeBoldSpaces(in text: String) -> String {
        guard text.contains("**"), let regex = boldPairRegex else { return text }
        let nsText = text as NSString
        let matches = regex.matches(in: text, range: NSRange(location: 0, length: nsText.length))
        guard !matches.isEmpty else { return text }
        
        var result = ""
        var lastEnd = 0
        
        for match in matches {
            let fullRange = match.range
            if fullRange.location > lastEnd {
                result += nsText.substring(with: NSRange(location: lastEnd, length: fullRange.location - lastEnd))
            }
            
            let stars = nsText.substring(with: match.range(at: 1))
            let inner = nsText.substring(with: match.range(at: 2))
            
            var leadingSpaces = ""
            var trailingSpaces = ""
            var trimmed = inner
            
            while let first = trimmed.first, first == " " || first == "\t" {
                leadingSpaces.append(first)
                trimmed.removeFirst()
            }
            while let last = trimmed.last, last == " " || last == "\t" {
                trailingSpaces.append(last)
                trimmed.removeLast()
            }
            
            if trimmed.isEmpty {
                result += nsText.substring(with: fullRange)
            } else {
                result += leadingSpaces + stars + trimmed + stars + trailingSpaces
            }
            
            lastEnd = fullRange.location + fullRange.length
        }
        
        if lastEnd < nsText.length {
            result += nsText.substring(with: NSRange(location: lastEnd, length: nsText.length - lastEnd))
        }
        
        return result
    }

    /// Fixes CommonMark delimiter bounding rules for CJK text.
    /// Under CommonMark 0.30 specification, delimiter runs adjacent to punctuation
    /// (e.g. **“bold”** or **(bold)**text) fail left-flanking or right-flanking checks
    /// because CJK characters preceding or following the delimiters are letters (not whitespace or punctuation).
    /// Inserting a temporary Unicode punctuation marker (U+FE50) on the non-punctuation side
    /// satisfies CommonMark flanking rules, and the marker is cleanly stripped from the AttributedString.
    static func fixCJKDelimiters(in text: String) -> (fixed: String, hasMarkers: Bool) {
        guard text.contains("*") || text.contains("_") || text.contains("~") else {
            return (text, false)
        }
        guard !text.contains(codeSpanPlaceholder) && !text.contains(protectedSpanPlaceholder) && !text.contains(bareURLPlaceholder) else {
            return (text, false)
        }
        
        let segments = splitCodeSpans(in: text)

        // Mask each code span with a single placeholder so emphasis that wraps inline code
        // (e.g. 设定为**`Code`（说明）**) is processed as one run instead of being cut apart.
        var codeSpans: [String] = []
        var masked = ""
        for segment in segments {
            if segment.isCode {
                codeSpans.append(segment.content)
                masked.append(codeSpanPlaceholder)
            } else {
                masked += segment.content
            }
        }

        let (processed, hasMarkers) = processProtectedAndDelimiters(in: masked)

        var result = ""
        var index = 0
        for ch in processed {
            if ch == codeSpanPlaceholder, index < codeSpans.count {
                result += codeSpans[index]
                index += 1
            } else {
                result.append(ch)
            }
        }
        return (result, hasMarkers)
    }

    /// Stand-in for an inline code span while delimiter fixing runs (private-use, treated as punctuation).
    static let codeSpanPlaceholder: Character = "\u{E000}"
    /// Stand-in for Markdown links and angle-bracket autolinks while delimiter fixing runs (private-use, treated as punctuation).
    static let protectedSpanPlaceholder: Character = "\u{E001}"
    /// Stand-in for bare URLs while delimiter fixing runs (private-use, treated as non-punctuation).
    static let bareURLPlaceholder: Character = "\u{E002}"

    /// Masks Markdown links `[label](destination)` and bare/autolink URLs (`http://`, `https://`, `file://`)
    /// so emphasis regexes never insert markers into URLs or pair delimiters across link boundaries,
    /// and escapes standalone single `~` as `\~` so `cmark-gfm` does not parse range tildes (`1.5~2`, `10~13`)
    /// as strikethrough spans that swallow surrounding `**bold**` delimiters.
    /// Link labels are still processed recursively so CJK bold/italic inside `[label]` continues to work.
    private static func processProtectedAndDelimiters(in text: String) -> (String, Bool) {
        let chars = Array(text)
        var protectedSpans: [String] = []
        var masked = ""
        var anyInnerMarkers = false
        var i = 0

        while i < chars.count {
            if chars[i] == "\\", i + 1 < chars.count {
                masked.append(chars[i])
                masked.append(chars[i + 1])
                i += 2
                continue
            }

            if chars[i] == "[", let linkMatch = scanMarkdownLink(in: chars, from: i) {
                let (fixedLabel, labelMarkers) = processProtectedAndDelimiters(in: linkMatch.label)
                if labelMarkers { anyInnerMarkers = true }
                protectedSpans.append("[\(fixedLabel)]\(linkMatch.destinationWithParens)")
                masked.append(protectedSpanPlaceholder)
                i = linkMatch.nextIndex
                continue
            }

            if chars[i] == "<", let autoEnd = scanAngleURL(in: chars, from: i) {
                protectedSpans.append(String(chars[i..<autoEnd]))
                masked.append(protectedSpanPlaceholder)
                i = autoEnd
                continue
            }

            if let bareEnd = scanBareURL(in: chars, from: i) {
                protectedSpans.append(String(chars[i..<bareEnd]))
                masked.append(bareURLPlaceholder)
                i = bareEnd
                continue
            }

            if chars[i] == "~" {
                var j = i
                while j < chars.count && chars[j] == "~" {
                    j += 1
                }
                if j - i == 1 {
                    masked.append("\\")
                    masked.append("~")
                } else {
                    masked.append(contentsOf: chars[i..<j])
                }
                i = j
                continue
            }

            masked.append(chars[i])
            i += 1
        }

        let normalized = normalizeBoldSpaces(in: masked)
        let (processed, outerMarkers) = processDelimitersInSegment(normalized)

        if protectedSpans.isEmpty {
            return (processed, outerMarkers || anyInnerMarkers)
        }

        var restored = ""
        var spanIdx = 0
        for ch in processed {
            if (ch == protectedSpanPlaceholder || ch == bareURLPlaceholder), spanIdx < protectedSpans.count {
                restored += protectedSpans[spanIdx]
                spanIdx += 1
            } else {
                restored.append(ch)
            }
        }
        return (restored, outerMarkers || anyInnerMarkers)
    }

    private static func scanMarkdownLink(
        in chars: [Character],
        from start: Int
    ) -> (label: String, destinationWithParens: String, nextIndex: Int)? {
        guard start < chars.count, chars[start] == "[" else { return nil }
        var i = start + 1
        var bracketDepth = 1
        while i < chars.count {
            let ch = chars[i]
            if ch == "\\", i + 1 < chars.count {
                i += 2
                continue
            }
            if ch == "[" {
                bracketDepth += 1
            } else if ch == "]" {
                bracketDepth -= 1
                if bracketDepth == 0 {
                    break
                }
            }
            i += 1
        }
        guard bracketDepth == 0, i + 1 < chars.count, chars[i + 1] == "(" else {
            return nil
        }

        let label = String(chars[(start + 1)..<i])
        let destOpenIdx = i + 1
        var j = destOpenIdx + 1
        var parenDepth = 1
        while j < chars.count {
            let ch = chars[j]
            if ch == "\\", j + 1 < chars.count {
                j += 2
                continue
            }
            if ch == "\n" || ch == "\r" {
                return nil
            }
            if ch == "(" {
                parenDepth += 1
            } else if ch == ")" {
                parenDepth -= 1
                if parenDepth == 0 {
                    let dest = String(chars[destOpenIdx...j])
                    return (label, dest, j + 1)
                }
            }
            j += 1
        }
        return nil
    }

    private static func scanAngleURL(in chars: [Character], from start: Int) -> Int? {
        guard start < chars.count, chars[start] == "<" else { return nil }
        let rest = String(chars[(start + 1)..<min(chars.count, start + 16)]).lowercased()
        guard rest.hasPrefix("conversation://")
            || rest.hasPrefix("sidecar://")
            || rest.hasPrefix("https://")
            || rest.hasPrefix("http://")
            || rest.hasPrefix("file://") else {
            return nil
        }
        var i = start + 1
        while i < chars.count {
            let ch = chars[i]
            if ch.isWhitespace || ch == "<" {
                return nil
            }
            if ch == ">" {
                return i + 1
            }
            i += 1
        }
        return nil
    }

    private static let bareLocalPathRoots: [String] = [
        "/Users/", "/home/", "/tmp/", "/var/", "/private/tmp/", "/private/var/",
        "/Volumes/", "/opt/", "/mnt/", "/root/", "/vol1/", "~/"
    ]

    private static let bareLocalPathSafeExtensions: Set<String> = {
        var set: Set<String> = [
            "md", "markdown",
            "pdf", "pptx", "ppt", "key", "docx", "doc", "xlsx", "xls",
            "numbers", "pages", "ipynb", "html", "htm", "txt", "csv", "json", "log",
            "rmd", "rmarkdown", "tex", "latex",
            "png", "jpg", "jpeg", "webp", "gif", "heic", "heif", "bmp", "svg", "ico", "tiff", "tif",
            "mp4", "mov", "m4v", "webm", "avi", "mkv", "3gp", "flv",
            "m4a", "mp3", "wav", "aac", "caf", "flac", "ogg", "oga", "opus", "amr", "wma",
            "zip"
        ]
        set.formUnion(LocalFileLinkRouter.bareLocalPathExtraExtensions)
        return set
    }()

    private static let bareLocalPathStopChars: Set<Character> = [
        "<", ">", "\"", "'", "`", "]", "}",
        "\u{E010}", "\u{E011}", "\u{E014}", "\u{E015}", "\u{E016}", "\u{E017}", "\u{E020}", "\u{E021}",
        "（", "）", "【", "】", "「", "」", "『", "』", "《", "》",
        "，", "。", "；", "：", "、", "！", "？", "“", "”", "‘", "’"
    ]

    private static let bareLocalPathTrailingPunct: Set<Character> = [
        ".", ",", ";", ":", "!", "?", ")", "]", "}", "'", "\"", "*", "~"
    ]

    private static let bareLocalPathAllowedBefore: Set<Character> = [
        "(", "[", "{", "（", "【", "「", "『", "《",
        ":", "：", ",", "，", "、", ";", "；",
        "—", "–", "=", ">", "\"", "'", "“", "‘", "*", "~",
        "\u{E016}"
    ]

    private static let bareLocalPathURLAllowed: CharacterSet = {
        var set = CharacterSet.alphanumerics
        set.insert(charactersIn: "/:~-._@+")
        return set
    }()

    private static let bareLocalPathLineSuffixRegex = try? NSRegularExpression(
        pattern: #"(?:#L?\d+(?:-L?\d+)?|:\d+(?::\d+)?)$"#,
        options: [.caseInsensitive]
    )

    static func autoLinkBareLocalPaths(in text: String) -> String {
        guard text.contains("/") || text.contains("\\") else { return text }

        func isValidPrefixBoundary(_ chars: [Character], at index: Int) -> Bool {
            guard index > 0 else { return true }
            let prev = chars[index - 1]
            return prev.isWhitespace || bareLocalPathAllowedBefore.contains(prev)
        }

        func matchedRootLength(in chars: [Character], at start: Int) -> Int? {
            guard isValidPrefixBoundary(chars, at: start) else { return nil }
            let ch = chars[start]
            if ch == "/" || ch == "~" {
                for root in bareLocalPathRoots {
                    let rootChars = Array(root)
                    if start + rootChars.count < chars.count {
                        var ok = true
                        for k in 0..<rootChars.count {
                            if chars[start + k] != rootChars[k] {
                                ok = false
                                break
                            }
                        }
                        if ok { return rootChars.count }
                    }
                }
                return nil
            }
            if ch.isASCII && ch.isLetter && start + 3 < chars.count && chars[start + 1] == ":" {
                let sep = chars[start + 2]
                if sep == "\\" || sep == "/" {
                    return 3
                }
            }
            return nil
        }

        func stripLineSuffix(_ path: String) -> String {
            guard let regex = bareLocalPathLineSuffixRegex else { return path }
            let ns = path as NSString
            let range = NSRange(location: 0, length: ns.length)
            return regex.stringByReplacingMatches(in: path, range: range, withTemplate: "")
        }

        func buildFileURI(for basePath: String) -> String? {
            if basePath.hasPrefix("~/") {
                let tail = String(basePath.dropFirst(2))
                guard let encoded = tail.addingPercentEncoding(withAllowedCharacters: bareLocalPathURLAllowed) else {
                    return nil
                }
                return "file://~/" + encoded
            }
            if basePath.hasPrefix("/") {
                guard let encoded = basePath.addingPercentEncoding(withAllowedCharacters: bareLocalPathURLAllowed) else {
                    return nil
                }
                return "file://" + encoded
            }
            // Windows drive path (e.g. C:\Users\Alice\report.pdf or C:/Users/Alice/report.pdf)
            let normalized = basePath.replacingOccurrences(of: "\\", with: "/")
            guard let encoded = normalized.addingPercentEncoding(withAllowedCharacters: bareLocalPathURLAllowed) else {
                return nil
            }
            return "file:///" + encoded
        }

        func escapeMarkdownLabel(_ raw: String) -> String {
            var out = ""
            out.reserveCapacity(raw.count + 4)
            for ch in raw {
                if ch == "\\" || ch == "[" || ch == "]" || ch == "*" || ch == "_" || ch == "~" || ch == "`" {
                    out.append("\\")
                }
                out.append(ch)
            }
            return out
        }

        func processNonCodeSegment(_ segment: String) -> String {
            guard segment.contains("/") || segment.contains("\\") else { return segment }
            let chars = Array(segment)
            var out = ""
            out.reserveCapacity(segment.count + 32)
            var i = 0

            while i < chars.count {
                if chars[i] == "\\", i + 1 < chars.count {
                    out.append(chars[i])
                    out.append(chars[i + 1])
                    i += 2
                    continue
                }
                if chars[i] == "!", i + 1 < chars.count, chars[i + 1] == "[",
                   let imgMatch = scanMarkdownLink(in: chars, from: i + 1) {
                    out += String(chars[i..<imgMatch.nextIndex])
                    i = imgMatch.nextIndex
                    continue
                }
                if chars[i] == "[", let linkMatch = scanMarkdownLink(in: chars, from: i) {
                    out += String(chars[i..<linkMatch.nextIndex])
                    i = linkMatch.nextIndex
                    continue
                }
                if chars[i] == "<", let autoEnd = scanAngleURL(in: chars, from: i) {
                    out += String(chars[i..<autoEnd])
                    i = autoEnd
                    continue
                }
                if let bareEnd = scanBareURL(in: chars, from: i) {
                    out += String(chars[i..<bareEnd])
                    i = bareEnd
                    continue
                }
                if let rootLen = matchedRootLength(in: chars, at: i) {
                    var j = i + rootLen
                    var parenDepth = 0
                    while j < chars.count {
                        let c = chars[j]
                        if c.isWhitespace || bareLocalPathStopChars.contains(c) {
                            break
                        }
                        if c == "(" {
                            parenDepth += 1
                        } else if c == ")" {
                            if parenDepth == 0 { break }
                            parenDepth -= 1
                        }
                        j += 1
                    }
                    var end = j
                    while end > i + rootLen && bareLocalPathTrailingPunct.contains(chars[end - 1]) {
                        end -= 1
                    }
                    if end > i + rootLen {
                        let candidate = String(chars[i..<end])
                        let basePath = stripLineSuffix(candidate)
                        if basePath.count > rootLen {
                            let fileName = basePath.split(whereSeparator: { $0 == "/" || $0 == "\\" }).last.map(String.init) ?? ""
                            if let dotIdx = fileName.lastIndex(of: "."), dotIdx > fileName.startIndex {
                                let ext = String(fileName[fileName.index(after: dotIdx)...]).lowercased()
                                if bareLocalPathSafeExtensions.contains(ext),
                                   !LocalFileLinkRouter.isSensitiveOrUnsafePath(rawURI: basePath, effectivePath: basePath, decodedFileName: fileName),
                                   let uri = buildFileURI(for: basePath) {
                                    out += "[\(escapeMarkdownLabel(candidate))](\(uri))"
                                    i = end
                                    continue
                                }
                            }
                        }
                    }
                }
                out.append(chars[i])
                i += 1
            }
            return out
        }

        guard text.contains("`") else {
            return processNonCodeSegment(text)
        }
        return splitCodeSpans(in: text).map { seg in
            seg.isCode ? seg.content : processNonCodeSegment(seg.content)
        }.joined()
    }

    static func containsWebURLScheme(_ text: String) -> Bool {
        text.range(of: "http://", options: .caseInsensitive) != nil
            || text.range(of: "https://", options: .caseInsensitive) != nil
    }

    static func conversationId(from url: URL) -> String? {
        guard url.scheme?.lowercased() == "conversation" else { return nil }

        let host = (url.host ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let targetId: String
        if !host.isEmpty {
            guard url.path.isEmpty || url.path == "/" else { return nil }
            targetId = host
        } else {
            targetId = url.path
                .trimmingCharacters(in: CharacterSet(charactersIn: "/"))
                .trimmingCharacters(in: .whitespacesAndNewlines)
        }
        guard !targetId.isEmpty, targetId.allSatisfy({
            $0.isASCII && ($0.isLetter || $0.isNumber || $0 == "-" || $0 == "_")
        }) else { return nil }
        return targetId
    }

    static func canonicalWebURL(_ url: URL) -> URL {
        guard let scheme = url.scheme,
              scheme != scheme.lowercased(),
              var comps = URLComponents(url: url, resolvingAgainstBaseURL: false) else {
            return url
        }
        comps.scheme = scheme.lowercased()
        return comps.url ?? url
    }

    static func canonicalWebURLString(_ raw: String) -> String {
        let lowerPrefix = raw.prefix(8).lowercased()
        if lowerPrefix.hasPrefix("https://") {
            return "https://" + raw.dropFirst(8)
        }
        if lowerPrefix.hasPrefix("http://") {
            return "http://" + raw.dropFirst(7)
        }
        return raw
    }

    static func isExternalWebURL(_ url: URL) -> Bool {
        guard let scheme = url.scheme?.lowercased(), scheme == "http" || scheme == "https" else {
            return false
        }
        let lower = url.absoluteString.lowercased()
        if lower.contains("/api/v1/files/raw") || lower.contains("/static/artifacts/") {
            return false
        }
        return true
    }

    /// Identifies local/LAN/private/loopback/Tailscale web URLs (e.g. `http://10.0.0.152`,
    /// `http://192.168.1.10:3000`, `http://localhost:8080`, `http://mybox.local`, `http://[::1]`).
    /// On iOS these open directly in the device's default browser rather than in-app SFSafariViewController,
    /// avoiding out-of-process local-network / cleartext-HTTP / self-signed-TLS friction.
    static func isLocalNetworkWebURL(_ url: URL) -> Bool {
        guard isExternalWebURL(url),
              let rawHost = url.host?.trimmingCharacters(in: .whitespacesAndNewlines),
              !rawHost.isEmpty else {
            return false
        }
        let lowerHost = rawHost.lowercased().trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
        if lowerHost.isEmpty { return false }
        if NetworkTransport.isLocalOrPrivateHost(lowerHost) {
            return true
        }
        if lowerHost == "0.0.0.0" || lowerHost == "::" {
            return true
        }
        if lowerHost.hasSuffix(".localhost")
            || lowerHost.hasSuffix(".local")
            || lowerHost.hasSuffix(".lan")
            || lowerHost.hasSuffix(".home.arpa")
            || lowerHost.hasSuffix(".internal")
            || lowerHost.hasSuffix(".localdomain") {
            return true
        }
        // Single-label intranet/mDNS hostname without dots (e.g. http://nas:8080, http://router)
        if !lowerHost.contains(".") && !lowerHost.contains(":") {
            return true
        }
        return false
    }

    private static let bareWebURLTrailingPunct: Set<Character> = [
        ".", ",", ";", ":", "!", "?", "'", "\"", "*", "~",
        "。", "，", "；", "：", "、", "！", "？", "”", "’",
        "）", "】", "」", "』", "》"
    ]

    static func trimBareWebURL(_ raw: String) -> (url: String, trailing: String) {
        let chars = Array(raw)
        var end = chars.count
        while end > 0 {
            let ch = chars[end - 1]
            if bareWebURLTrailingPunct.contains(ch) || bareWebURLStopChars.contains(ch) {
                end -= 1
                continue
            }
            if ch == ")" {
                let openCount = chars[0..<end].filter { $0 == "(" }.count
                let closeCount = chars[0..<end].filter { $0 == ")" }.count
                if closeCount > openCount {
                    end -= 1
                    continue
                }
            }
            if ch == "]" {
                let openCount = chars[0..<end].filter { $0 == "[" }.count
                let closeCount = chars[0..<end].filter { $0 == "]" }.count
                if closeCount > openCount {
                    end -= 1
                    continue
                }
            }
            if ch == "}" {
                let openCount = chars[0..<end].filter { $0 == "{" }.count
                let closeCount = chars[0..<end].filter { $0 == "}" }.count
                if closeCount > openCount {
                    end -= 1
                    continue
                }
            }
            break
        }
        let urlPart = String(chars[0..<end])
        let trailingPart = end < chars.count ? String(chars[end..<chars.count]) : ""
        return (urlPart, trailingPart)
    }

    private static let bareWebURLStopChars: Set<Character> = [
        "<", ">", "\"", "'", "`",
        "\u{E010}", "\u{E011}", "\u{E014}", "\u{E015}", "\u{E016}", "\u{E017}", "\u{E020}", "\u{E021}",
        "（", "）", "【", "】", "「", "」", "『", "』", "《", "》",
        "，", "。", "；", "：", "、", "！", "？", "“", "”", "‘", "’"
    ]

    private static let codeURLDisallowedChars: Set<Character> = [
        "{", "}", "<", ">", "\"", "'", "`", "$", "*", "\\", "|", ";", ","
    ]

    private static func webURLSchemeLength(in chars: [Character], at start: Int) -> Int? {
        guard start + 7 < chars.count else { return nil }
        let maxPrefix = min(chars.count, start + 8)
        let prefix = String(chars[start..<maxPrefix]).lowercased()
        if prefix.hasPrefix("https://") {
            return 8
        }
        if prefix.hasPrefix("http://") {
            return 7
        }
        return nil
    }

    private static func hasValidWebAuthority(_ urlString: String) -> Bool {
        let lowerPrefix = urlString.prefix(8).lowercased()
        let schemeLen: Int
        if lowerPrefix.hasPrefix("https://") {
            schemeLen = 8
        } else if lowerPrefix.hasPrefix("http://") {
            schemeLen = 7
        } else {
            return false
        }
        guard urlString.count > schemeLen else { return false }
        let rest = urlString.dropFirst(schemeLen)
        let authorityEnd = rest.firstIndex(where: { $0 == "/" || $0 == "?" || $0 == "#" }) ?? rest.endIndex
        let authority = rest[..<authorityEnd]
        guard !authority.isEmpty else { return false }
        let hostPort: Substring
        if let atIdx = authority.lastIndex(of: "@") {
            hostPort = authority[authority.index(after: atIdx)...]
        } else {
            hostPort = authority
        }
        guard !hostPort.isEmpty else { return false }
        if hostPort.hasPrefix("[") {
            guard let closeIdx = hostPort.firstIndex(of: "]") else { return false }
            let ipv6Host = hostPort[hostPort.index(after: hostPort.startIndex)..<closeIdx]
            guard !ipv6Host.isEmpty else { return false }
            let afterClose = hostPort[hostPort.index(after: closeIdx)...]
            if !afterClose.isEmpty {
                guard afterClose.hasPrefix(":") else { return false }
                let portStr = afterClose.dropFirst()
                guard !portStr.isEmpty,
                      portStr.allSatisfy({ $0.isASCII && $0.isNumber }),
                      let portNum = Int(portStr),
                      (1...65535).contains(portNum) else {
                    return false
                }
            }
            return true
        }
        if let colonIdx = hostPort.firstIndex(of: ":") {
            let host = hostPort[..<colonIdx]
            let portStr = hostPort[hostPort.index(after: colonIdx)...]
            guard !host.isEmpty, !host.hasPrefix("."), !host.hasSuffix("."), !host.contains("..") else {
                return false
            }
            guard !portStr.isEmpty,
                  portStr.allSatisfy({ $0.isASCII && $0.isNumber }),
                  let portNum = Int(portStr),
                  (1...65535).contains(portNum) else {
                return false
            }
            return true
        }
        guard !hostPort.hasPrefix("."), !hostPort.hasSuffix("."), !hostPort.contains("..") else {
            return false
        }
        return true
    }

    /// Promotes a standalone inline code span such as `` `http://10.0.0.152` `` or `` `http://10.0.0.152:3000/app` ``
    /// into a clickable URL while keeping commands (`curl http://...`), assignments (`URL=http://...`),
    /// and URL templates (`http://10.0.0.152/{id}`, `http://localhost:PORT`) literal.
    private static func standaloneClickableCodeURL(from rawCode: String) -> String? {
        let trimmed = rawCode.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, containsWebURLScheme(trimmed) else { return nil }
        let lowerPrefix = trimmed.prefix(8).lowercased()
        guard lowerPrefix.hasPrefix("http://") || lowerPrefix.hasPrefix("https://") else { return nil }
        var parenDepth = 0
        var bracketDepth = 0
        for ch in trimmed {
            if ch.isWhitespace || codeURLDisallowedChars.contains(ch) {
                return nil
            }
            if ch == "(" {
                parenDepth += 1
            } else if ch == ")" {
                if parenDepth == 0 { return nil }
                parenDepth -= 1
            } else if ch == "[" {
                bracketDepth += 1
            } else if ch == "]" {
                if bracketDepth == 0 { return nil }
                bracketDepth -= 1
            }
        }
        guard parenDepth == 0, bracketDepth == 0 else { return nil }
        guard hasValidWebAuthority(trimmed) else { return nil }
        let canonical = canonicalWebURLString(trimmed)
        guard let parsed = URL(string: canonical),
              let host = parsed.host,
              !host.isEmpty,
              isExternalWebURL(parsed) else {
            return nil
        }
        return trimmed
    }

    private static func scanBareWebURL(in chars: [Character], from start: Int) -> Int? {
        if start > 0 {
            let prev = chars[start - 1]
            if prev.isASCII && (prev.isLetter || prev.isNumber || prev == "_") {
                return nil
            }
        }
        guard let schemeLen = webURLSchemeLength(in: chars, at: start) else {
            return nil
        }
        var i = start + schemeLen
        var parenDepth = 0
        var bracketDepth = 0
        while i < chars.count {
            let ch = chars[i]
            if ch.isWhitespace || bareWebURLStopChars.contains(ch) {
                break
            }
            if ch == "(" {
                parenDepth += 1
            } else if ch == ")" {
                if parenDepth == 0 { break }
                parenDepth -= 1
            } else if ch == "[" {
                bracketDepth += 1
            } else if ch == "]" {
                if bracketDepth == 0 { break }
                bracketDepth -= 1
            }
            i += 1
        }
        return i > start + schemeLen ? i : nil
    }

    static func findBareWebURLRanges(in text: String) -> [(range: Range<String.Index>, url: URL)] {
        guard containsWebURLScheme(text) else { return [] }
        let chars = Array(text)
        let indices = Array(text.indices)
        var results: [(Range<String.Index>, URL)] = []
        var i = 0
        while i < chars.count {
            if let bareEnd = scanBareWebURL(in: chars, from: i) {
                let rawSpan = String(chars[i..<bareEnd])
                let (urlPart, _) = trimBareWebURL(rawSpan)
                let canonical = canonicalWebURLString(urlPart)
                if hasValidWebAuthority(urlPart),
                   let parsed = URL(string: canonical),
                   let host = parsed.host,
                   !host.isEmpty {
                    let trimmedCharCount = urlPart.count
                    let startIdx = indices[i]
                    let endPos = i + trimmedCharCount
                    let endIdx = endPos < indices.count ? indices[endPos] : text.endIndex
                    results.append((startIdx..<endIdx, parsed))
                }
                i = bareEnd
                continue
            }
            i += 1
        }
        return results
    }

    /// Linkifies bare http(s):// URLs inside plain-text surfaces such as terminal output and tool details.
    static func attributedPlainTextWithWebLinks(
        _ text: String,
        linkColor: Color = .blue,
        maxScanLength: Int = 32_768
    ) -> AttributedString {
        guard text.count <= maxScanLength, containsWebURLScheme(text) else {
            return AttributedString(text)
        }
        let matches = findBareWebURLRanges(in: text)
        guard !matches.isEmpty else {
            return AttributedString(text)
        }
        var attr = AttributedString()
        var cursor = text.startIndex
        for item in matches {
            if item.range.lowerBound > cursor {
                attr.append(AttributedString(text[cursor..<item.range.lowerBound]))
            }
            var linkAttr = AttributedString(text[item.range])
            linkAttr.link = item.url
            linkAttr.foregroundColor = linkColor
            linkAttr.underlineStyle = .single
            attr.append(linkAttr)
            cursor = item.range.upperBound
        }
        if cursor < text.endIndex {
            attr.append(AttributedString(text[cursor..<text.endIndex]))
        }
        return attr
    }

    static func autoLinkBareWebURLs(in text: String) -> String {
        guard containsWebURLScheme(text) else { return text }

        let chars = Array(text)
        var out = ""
        out.reserveCapacity(text.count + 16)
        var i = 0
        while i < chars.count {
            if chars[i] == "\\", i + 1 < chars.count {
                out.append(chars[i])
                out.append(chars[i + 1])
                i += 2
                continue
            }
            if chars[i] == "!", i + 1 < chars.count, chars[i + 1] == "[",
               let imgMatch = scanMarkdownLink(in: chars, from: i + 1) {
                out.append(contentsOf: chars[i..<imgMatch.nextIndex])
                i = imgMatch.nextIndex
                continue
            }
            if chars[i] == "[", let linkMatch = scanMarkdownLink(in: chars, from: i) {
                out.append(contentsOf: chars[i..<linkMatch.nextIndex])
                i = linkMatch.nextIndex
                continue
            }
            if chars[i] == "`" {
                let tickStart = i
                var tickEnd = i
                while tickEnd < chars.count && chars[tickEnd] == "`" {
                    tickEnd += 1
                }
                let tickLen = tickEnd - tickStart
                var j = tickEnd
                var closeEnd: Int? = nil
                while j < chars.count {
                    if chars[j] == "`" {
                        let cStart = j
                        while j < chars.count && chars[j] == "`" {
                            j += 1
                        }
                        if (j - cStart) == tickLen {
                            closeEnd = j
                            break
                        }
                    } else {
                        j += 1
                    }
                }
                if let end = closeEnd {
                    let inner = String(chars[tickEnd..<(end - tickLen)])
                    if let standalone = standaloneClickableCodeURL(from: inner) {
                        out.append("<")
                        out.append(standalone)
                        out.append(">")
                    } else {
                        out.append(contentsOf: chars[tickStart..<end])
                    }
                    i = end
                    continue
                } else {
                    out.append(contentsOf: chars[tickStart..<tickEnd])
                    i = tickEnd
                    continue
                }
            }
            if chars[i] == "<", let autoEnd = scanAngleURL(in: chars, from: i) {
                out.append(contentsOf: chars[i..<autoEnd])
                i = autoEnd
                continue
            }
            if let bareEnd = scanBareWebURL(in: chars, from: i) {
                let rawSpan = String(chars[i..<bareEnd])
                let (urlPart, trailing) = trimBareWebURL(rawSpan)
                let canonical = canonicalWebURLString(urlPart)
                if hasValidWebAuthority(urlPart),
                   let parsed = URL(string: canonical),
                   let host = parsed.host,
                   !host.isEmpty {
                    out.append("<")
                    out.append(urlPart)
                    out.append(">")
                    out.append(trailing)
                } else {
                    out.append(rawSpan)
                }
                i = bareEnd
                continue
            }
            out.append(chars[i])
            i += 1
        }
        return out
    }

    private static func scanBareURL(in chars: [Character], from start: Int) -> Int? {
        if start > 0 {
            let prev = chars[start - 1]
            if prev.isLetter || prev.isNumber || prev == "_" {
                return nil
            }
        }
        let maxPrefix = min(chars.count, start + 15)
        let prefix = String(chars[start..<maxPrefix]).lowercased()
        let schemeLen: Int
        if prefix.hasPrefix("conversation://") {
            schemeLen = 15
        } else if prefix.hasPrefix("sidecar://") {
            schemeLen = 10
        } else if prefix.hasPrefix("https://") {
            schemeLen = 8
        } else if prefix.hasPrefix("http://") || prefix.hasPrefix("file://") {
            schemeLen = 7
        } else {
            return nil
        }
        var i = start + schemeLen
        var parenDepth = 0
        var bracketDepth = 0
        while i < chars.count {
            let ch = chars[i]
            if ch.isWhitespace || ch == "<" || ch == ">" {
                break
            }
            if ch == "(" {
                parenDepth += 1
            } else if ch == ")" {
                if parenDepth == 0 { break }
                parenDepth -= 1
            } else if ch == "[" {
                bracketDepth += 1
            } else if ch == "]" {
                if bracketDepth == 0 { break }
                bracketDepth -= 1
            }
            i += 1
        }
        return i > start + schemeLen ? i : nil
    }
    
    static func processDelimitersInSegment(_ text: String) -> (String, Bool) {
        var hasMarkers = false
        var result = text
        
        // Matches cmark-gfm punctuation rules: Unicode General Category P or ASCII symbols (`$`, `+`, `~`, etc.),
        // excluding non-ASCII symbols (`≈`, `¥`, `→`, `℃`) which cmark-gfm treats as non-punctuation.
        func isPunctOrSymbol(_ c: Character) -> Bool {
            return c.isPunctuation || (c.isASCII && c.isSymbol) || c == codeSpanPlaceholder || c == protectedSpanPlaceholder
        }
        
        for regex in cjkDelimiterPatterns {
            let nsText = result as NSString
            let matches = regex.matches(in: result, range: NSRange(location: 0, length: nsText.length))
            guard !matches.isEmpty else { continue }
            
            var modified = ""
            var lastEnd = 0
            
            for match in matches {
                let fullRange = match.range
                if fullRange.location > lastEnd {
                    modified += nsText.substring(with: NSRange(location: lastEnd, length: fullRange.location - lastEnd))
                }
                
                let openDelim = nsText.substring(with: match.range(at: 1))
                let innerText = nsText.substring(with: match.range(at: 2))
                let closeDelim = nsText.substring(with: match.range(at: 3))
                
                let prevChar: Character? = fullRange.location > 0
                    ? nsText.substring(with: nsText.rangeOfComposedCharacterSequence(at: fullRange.location - 1)).first
                    : nil
                let nextCharIndex = fullRange.location + fullRange.length
                let nextChar: Character? = nextCharIndex < nsText.length
                    ? nsText.substring(with: nsText.rangeOfComposedCharacterSequence(at: nextCharIndex)).first
                    : nil
                
                let firstInner = innerText.first
                let lastInner = innerText.last
                
                var prefixMarker = ""
                var openMarker = ""
                var closeMarker = ""
                var suffixMarker = ""
                
                // 1. Opening delimiter flanking fixes:
                if let fi = firstInner {
                    if isPunctOrSymbol(fi) {
                        // If fi is punct, and prevChar is letter -> need punct before openDelim
                        if let p = prevChar, !p.isWhitespace && !isPunctOrSymbol(p) {
                            prefixMarker = cjkDelimiterMarker
                            hasMarkers = true
                        }
                    } else if !fi.isWhitespace {
                        // If fi is letter, and prevChar is punct -> need punct after openDelim
                        if let p = prevChar, isPunctOrSymbol(p) {
                            openMarker = cjkDelimiterMarker
                            hasMarkers = true
                        }
                    }
                }
                
                // 2. Closing delimiter flanking fixes:
                if let li = lastInner {
                    if isPunctOrSymbol(li) {
                        // If li is punct, and nextChar is letter -> need punct after closeDelim
                        if let n = nextChar, !n.isWhitespace && !isPunctOrSymbol(n) {
                            suffixMarker = cjkDelimiterMarker
                            hasMarkers = true
                        }
                    } else if !li.isWhitespace {
                        // If li is letter, and nextChar is punct -> need punct before closeDelim
                        if let n = nextChar, isPunctOrSymbol(n) {
                            closeMarker = cjkDelimiterMarker
                            hasMarkers = true
                        }
                    }
                }
                
                modified += prefixMarker + openDelim + openMarker + innerText + closeMarker + closeDelim + suffixMarker
                lastEnd = fullRange.location + fullRange.length
            }
            
            if lastEnd < nsText.length {
                modified += nsText.substring(with: NSRange(location: lastEnd, length: nsText.length - lastEnd))
            }
            
            result = modified
        }
        
        return (result, hasMarkers)
    }
    
    /// Dark mode inline code color: Antigravity Desktop Amber (#E5C07B)
    static let darkInlineCodeColor = Color(red: 229/255, green: 192/255, blue: 123/255)
    /// Light mode inline code color: Vibrant Amber Gold (#D97706)
    static let lightInlineCodeColor = Color(red: 217/255, green: 119/255, blue: 6/255)
    /// Fallback dynamic color when caller does not supply an explicit SwiftUI ColorScheme
    static let adaptiveInlineCodeColor = Color(uiColor: UIColor { traits in
        if traits.userInterfaceStyle == .dark {
            return UIColor(red: 229.0/255.0, green: 192.0/255.0, blue: 123.0/255.0, alpha: 1.0)
        }
        return UIColor(red: 217.0/255.0, green: 119.0/255.0, blue: 6.0/255.0, alpha: 1.0)
    })
    /// Soft amber highlight background for `==highlight==` and `<mark>` spans (zero magenta)
    static let darkHighlightBackgroundColor = Color(red: 1.0, green: 0.84, blue: 0.04).opacity(0.24)
    static let lightHighlightBackgroundColor = Color(red: 1.0, green: 0.84, blue: 0.04).opacity(0.32)
    static let adaptiveHighlightBackgroundColor = Color(uiColor: UIColor { traits in
        let alpha: CGFloat = traits.userInterfaceStyle == .dark ? 0.24 : 0.32
        return UIColor(red: 1.0, green: 0.84, blue: 0.04, alpha: alpha)
    })

    public static func renderInlineMarkdown(
        _ text: String,
        size: CGFloat = 15,
        weight: Font.Weight = .regular,
        colorScheme: ColorScheme? = nil,
        enableInlineCopyLinks: Bool = true
    ) -> AttributedString {
        let sanitized = InlineCopyActionRegistry.stripSpoofedInternalLinks(in: text)
        let textWithBreaks = replaceHtmlBreaks(in: sanitized)
        let unwrappedText = unwrapBacktickBold(in: textWithBreaks)
        return renderInlineMarkdownNormalized(
            unwrappedText,
            size: size,
            weight: weight,
            colorScheme: colorScheme,
            enableInlineCopyLinks: enableInlineCopyLinks
        )
    }

    /// Strips `<16-hex>-` prefixes from WeChat chat archive display references in link labels,
    /// inline code, and prose, while keeping link destination URLs and bare/angle URLs intact.
    static func stripWeChatDisplayPrefixes(in text: String) -> String {
        guard text.contains("聊天记录"), text.contains("-") else { return text }

        func stripInNonCodeSegment(_ segment: String) -> String {
            let chars = Array(segment)
            var out = ""
            var plainBuffer = ""
            var i = 0

            func flushPlain() {
                if !plainBuffer.isEmpty {
                    out += FileIconResolver.strippingWeChatDisplayPrefix(in: plainBuffer)
                    plainBuffer = ""
                }
            }

            while i < chars.count {
                if chars[i] == "\\", i + 1 < chars.count {
                    plainBuffer.append(chars[i])
                    plainBuffer.append(chars[i + 1])
                    i += 2
                    continue
                }
                if chars[i] == "[", let linkMatch = scanMarkdownLink(in: chars, from: i) {
                    flushPlain()
                    let cleanedLabel = stripWeChatDisplayPrefixes(in: linkMatch.label)
                    out += "[\(cleanedLabel)]\(linkMatch.destinationWithParens)"
                    i = linkMatch.nextIndex
                    continue
                }
                if chars[i] == "<", let autoEnd = scanAngleURL(in: chars, from: i) {
                    flushPlain()
                    out += String(chars[i..<autoEnd])
                    i = autoEnd
                    continue
                }
                if let bareEnd = scanBareURL(in: chars, from: i) {
                    flushPlain()
                    out += String(chars[i..<bareEnd])
                    i = bareEnd
                    continue
                }
                plainBuffer.append(chars[i])
                i += 1
            }
            flushPlain()
            return out
        }

        guard text.contains("`") else {
            return stripInNonCodeSegment(text)
        }

        return splitCodeSpans(in: text).map { segment in
            if segment.isCode {
                let tickCount = segment.content.prefix { $0 == "`" }.count
                guard tickCount > 0 && segment.content.count >= tickCount * 2 else {
                    return FileIconResolver.strippingWeChatDisplayPrefix(in: segment.content)
                }
                let ticks = String(repeating: "`", count: tickCount)
                let inner = String(segment.content.dropFirst(tickCount).dropLast(tickCount))
                return ticks + FileIconResolver.strippingWeChatDisplayPrefix(in: inner) + ticks
            }
            return stripInNonCodeSegment(segment.content)
        }.joined()
    }

    private static func renderInlineMarkdownNormalized(
        _ unwrappedText: String,
        size: CGFloat = 15,
        weight: Font.Weight = .regular,
        colorScheme: ColorScheme? = nil,
        isStreaming: Bool = false,
        enableInlineCopyLinks: Bool = true,
        inlineMathCopyFallbacks: [String: String] = [:]
    ) -> AttributedString {
        let sanitizedInput = InlineCopyActionRegistry.stripSpoofedInternalLinks(in: unwrappedText)
        let displayCleaned = stripWeChatDisplayPrefixes(in: sanitizedInput)
        func resolveMathPlaceholders(_ raw: String) -> String {
            guard !inlineMathCopyFallbacks.isEmpty, raw.contains("\u{E020}") else { return raw }
            var resolved = raw
            for (token, fallback) in inlineMathCopyFallbacks {
                if resolved.contains(token) {
                    resolved = resolved.replacingOccurrences(of: token, with: fallback)
                }
            }
            return resolved
        }
        let isolateInlineCodeLTR = AppUILanguage.current.isRTL
        let cacheText: String = {
            let base: String
            if !inlineMathCopyFallbacks.isEmpty, displayCleaned.contains("\u{E020}") {
                let suffix = inlineMathCopyFallbacks.keys.sorted()
                    .map { "\($0)=\(inlineMathCopyFallbacks[$0] ?? "")" }
                    .joined(separator: "\u{001E}")
                base = displayCleaned + "\u{001F}" + suffix
            } else {
                base = displayCleaned
            }
            return isolateInlineCodeLTR ? (base + "\u{001D}rtl") : base
        }()
        let schemeTag: Int = {
            switch colorScheme {
            case .light: return 1
            case .dark: return 2
            case nil: return 0
            @unknown default: return 0
            }
        }()
        let cacheKey = InlineMarkdownCache.Key(
            text: cacheText,
            sizeCenti: Int(size * 100),
            weight: weight,
            schemeTag: schemeTag,
            enableInlineCopyLinks: enableInlineCopyLinks
        )
        if let cached = InlineMarkdownCache.shared.get(cacheKey, isStreaming: isStreaming),
           (!enableInlineCopyLinks || InlineCopyActionRegistry.shared.allInternalCopyLinksAlive(in: cached)) {
            return cached
        }
        
        let (preprocessedText, hasMarkers) = fixCJKDelimiters(in: displayCleaned)
        
        var options = AttributedString.MarkdownParsingOptions()
        options.interpretedSyntax = .inlineOnlyPreservingWhitespace
        guard var attr = try? AttributedString(markdown: preprocessedText, options: options) else {
            let strippedFallback = displayCleaned
                .replacingOccurrences(of: Self.highlightStartMarkerString, with: "")
                .replacingOccurrences(of: Self.highlightEndMarkerString, with: "")
            let fallback = AttributedString(strippedFallback)
            InlineMarkdownCache.shared.set(cacheKey, value: fallback, isStreaming: isStreaming)
            return fallback
        }
        
        if hasMarkers {
            while let range = attr.range(of: cjkDelimiterMarker) {
                attr.removeSubrange(range)
            }
        }

        // Belt-and-suspenders defense: strip any externally crafted mgy-inline-copy:// link
        // that could survive Markdown parsing (e.g. via HTML numeric character references).
        let spoofedLinkRanges = attr.runs.compactMap { run -> Range<AttributedString.Index>? in
            guard let link = run.link, InlineCopyActionRegistry.isInternalCopyURL(link) else { return nil }
            return run.range
        }
        for range in spoofedLinkRanges {
            attr[range].link = nil
        }

        let codeFgColor: Color = {
            switch colorScheme {
            case .dark: return Self.darkInlineCodeColor
            case .light: return Self.lightInlineCodeColor
            case nil: return Self.adaptiveInlineCodeColor
            @unknown default: return Self.adaptiveInlineCodeColor
            }
        }()

        let highlightBgColor: Color = {
            switch colorScheme {
            case .dark: return Self.darkHighlightBackgroundColor
            case .light: return Self.lightHighlightBackgroundColor
            case nil: return Self.adaptiveHighlightBackgroundColor
            @unknown default: return Self.adaptiveHighlightBackgroundColor
            }
        }()

        // Upgrade `==highlight==` and `<mark>` sentinel ranges to soft amber highlights with tap-to-copy.
        if displayCleaned.contains(Self.highlightStartMarker) || displayCleaned.contains(Self.highlightEndMarker) {
            while let startRange = attr.range(of: Self.highlightStartMarkerString) {
                let tailSlice = attr[startRange.upperBound..<attr.endIndex]
                guard let endRange = tailSlice.range(of: Self.highlightEndMarkerString) else {
                    attr.removeSubrange(startRange)
                    continue
                }
                let innerRange = startRange.upperBound..<endRange.lowerBound
                if attr[innerRange].range(of: Self.highlightStartMarkerString) != nil {
                    attr.removeSubrange(startRange)
                    continue
                }
                let plainHighlightText = resolveMathPlaceholders(String(attr[innerRange].characters))
                if !plainHighlightText.isEmpty {
                    let copyURL = enableInlineCopyLinks
                        ? InlineCopyActionRegistry.shared.register(text: plainHighlightText, kind: .highlight, isStreaming: isStreaming)
                        : nil
                    let subRuns: [(range: Range<AttributedString.Index>, hasLink: Bool, isCode: Bool, isBold: Bool, isItalic: Bool)] = attr[innerRange].runs.map { run in
                        (
                            range: run.range,
                            hasLink: run.link != nil,
                            isCode: run.inlinePresentationIntent?.contains(.code) == true,
                            isBold: (run.inlinePresentationIntent?.contains(.stronglyEmphasized) == true) || weight == .bold,
                            isItalic: run.inlinePresentationIntent?.contains(.emphasized) == true
                        )
                    }
                    for sub in subRuns {
                        if !sub.isCode {
                            attr[sub.range].backgroundColor = highlightBgColor
                        }
                        if !sub.hasLink && !sub.isCode {
                            let highlightWeight: Font.Weight = sub.isBold ? .bold : (weight == .regular ? .medium : weight)
                            var highlightFont = Font.system(size: size, weight: highlightWeight)
                            if sub.isItalic {
                                highlightFont = highlightFont.italic()
                            }
                            attr[sub.range].font = highlightFont
                            attr[sub.range].foregroundColor = Color.primary
                            if let copyURL {
                                attr[sub.range].link = copyURL
                            }
                        }
                    }
                }
                if let freshStart = attr.range(of: Self.highlightStartMarkerString) {
                    if let freshEnd = attr[freshStart.upperBound..<attr.endIndex].range(of: Self.highlightEndMarkerString) {
                        attr.removeSubrange(freshEnd)
                    }
                    if let startToRemove = attr.range(of: Self.highlightStartMarkerString) {
                        attr.removeSubrange(startToRemove)
                    }
                }
            }
            while let strayEnd = attr.range(of: Self.highlightEndMarkerString) {
                attr.removeSubrange(strayEnd)
            }
        }
        
        let styledRuns: [(range: Range<AttributedString.Index>, link: URL?, intent: InlinePresentationIntent?)] = attr.runs.map { run in
            (range: run.range, link: run.link, intent: run.inlinePresentationIntent)
        }
        var activeExternalURL: URL? = nil
        var activeExternalLabel = ""
        func flushExternalLinkLabel() {
            if enableInlineCopyLinks, !isStreaming, let url = activeExternalURL {
                InlineCopyActionRegistry.shared.registerExternalLinkTitle(
                    resolveMathPlaceholders(activeExternalLabel),
                    for: Self.canonicalWebURL(url)
                )
            }
            activeExternalURL = nil
            activeExternalLabel = ""
        }
        var inlineLTRRanges: [Range<AttributedString.Index>] = []
        for run in styledRuns {
            let isBold = (run.intent?.contains(.stronglyEmphasized) == true) || weight == .bold
            let runWeight: Font.Weight = isBold ? .bold : .medium
            
            if let link = run.link, !InlineCopyActionRegistry.isInternalCopyURL(link) {
                attr[run.range].font = .system(size: size * 0.9, weight: runWeight, design: .monospaced)
                attr[run.range].foregroundColor = Color.blue
                let linkStr = link.absoluteString.lowercased()
                if linkStr.contains("implementation_plan") || linkStr.contains("walkthrough") {
                    attr[run.range].backgroundColor = Color.blue.opacity(0.12)
                }
                if isolateInlineCodeLTR {
                    let visible = String(attr[run.range].characters)
                    if visible.contains("://") || visible.hasPrefix("/") || visible.hasPrefix("~/") {
                        inlineLTRRanges.append(run.range)
                    }
                }
                if Self.isExternalWebURL(link) {
                    if let current = activeExternalURL, current == link {
                        activeExternalLabel += String(attr[run.range].characters)
                    } else {
                        flushExternalLinkLabel()
                        activeExternalURL = link
                        activeExternalLabel = String(attr[run.range].characters)
                    }
                } else {
                    flushExternalLinkLabel()
                }
            } else {
                flushExternalLinkLabel()
                if run.link == nil, let intent = run.intent, intent.contains(.code) {
                    attr[run.range].foregroundColor = codeFgColor
                    attr[run.range].font = .system(size: size * 0.88, weight: runWeight, design: .monospaced)
                    if #available(iOS 18.0, *) {
                        // Rounded pills are rendered by InlineCodePillTextRenderer on iOS 18+.
                    } else {
                        let fallbackCodeBg: Color = {
                            switch colorScheme {
                            case .dark: return Color.white.opacity(0.11)
                            case .light: return Color.primary.opacity(0.068)
                            case nil: return Color.secondary.opacity(0.12)
                            @unknown default: return Color.secondary.opacity(0.12)
                            }
                        }()
                        attr[run.range].backgroundColor = fallbackCodeBg
                    }
                    if enableInlineCopyLinks {
                        let rawCode = String(attr[run.range].characters)
                        if let copyURL = InlineCopyActionRegistry.shared.register(text: rawCode, kind: .code, isStreaming: isStreaming) {
                            attr[run.range].link = copyURL
                        }
                    }
                    if isolateInlineCodeLTR {
                        inlineLTRRanges.append(run.range)
                    }
                }
            }
        }
        flushExternalLinkLabel()
        if isolateInlineCodeLTR && !inlineLTRRanges.isEmpty {
            for range in inlineLTRRanges.reversed() {
                var wrapped = AttributedString("\u{2066}")
                wrapped.append(AttributedString(attr[range]))
                wrapped.append(AttributedString("\u{2069}"))
                attr.replaceSubrange(range, with: wrapped)
            }
        }
        InlineMarkdownCache.shared.set(cacheKey, value: attr, isStreaming: isStreaming)
        return attr
    }
    
}
