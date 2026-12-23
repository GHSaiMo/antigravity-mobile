import SwiftUI
import UIKit

public nonisolated enum TableColumnAlignment: Sendable, Equatable {
    case leading
    case center
    case trailing
    
    public var swiftUIAlignment: Alignment {
        switch self {
        case .leading: return .leading
        case .center: return .center
        case .trailing: return .trailing
        }
    }
    
    public var textAlignment: TextAlignment {
        switch self {
        case .leading: return .leading
        case .center: return .center
        case .trailing: return .trailing
        }
    }
}

public nonisolated enum MarkdownAlertType: String, Sendable, CaseIterable {
    case note
    case tip
    case important
    case warning
    case caution
    
    public var title: String {
        switch self {
        case .note: return "Note"
        case .tip: return "Tip"
        case .important: return "Important"
        case .warning: return "Warning"
        case .caution: return "Caution"
        }
    }
    
    public var systemImage: String {
        switch self {
        case .note: return "info.circle.fill"
        case .tip: return "lightbulb.fill"
        case .important: return "exclamationmark.circle.fill"
        case .warning: return "exclamationmark.triangle.fill"
        case .caution: return "octagon.fill"
        }
    }
    
    public var accentColor: Color {
        switch self {
        case .note: return Color(red: 10/255, green: 132/255, blue: 255/255)       // #0A84FF
        case .tip: return Color(red: 48/255, green: 209/255, blue: 88/255)         // #30D158
        case .important: return Color(red: 94/255, green: 92/255, blue: 230/255)  // #5E5CE6 (Indigo)
        case .warning: return Color(red: 255/255, green: 159/255, blue: 10/255)    // #FF9F0A
        case .caution: return Color(red: 255/255, green: 69/255, blue: 58/255)     // #FF453A
        }
    }
}

public nonisolated enum MarkdownBlock: Identifiable, Equatable, Sendable {
    case frontmatter(id: String, rawContent: String, lineCount: Int)
    case heading(id: String, level: Int, text: String)
    case divider(id: String)
    case codeBlock(id: String, lang: String, code: String)
    case mathBlock(id: String, latex: String)
    case table(id: String, headers: [String], rows: [[String]], alignments: [TableColumnAlignment] = [])
    case list(id: String, items: [String], indents: [Int] = [])
    case orderedList(id: String, startIndex: Int, items: [String])
    case alert(id: String, type: MarkdownAlertType, content: String)
    case blockquote(id: String, content: String)
    case details(id: String, summary: String, content: String, isOpen: Bool, isClosed: Bool = true)
    case paragraph(id: String, text: String)
    case image(id: String, alt: String, url: String)
    case agentEmbed(id: String, src: String)
    case pluginCard(id: String, catalogId: String)
    case automationCard(id: String, sidecarId: String)
    case carousel(id: String, slides: [MarkdownCarouselSlide])
    
    public var id: String {
        switch self {
        case .frontmatter(let id, _, _): return id
        case .heading(let id, _, _): return id
        case .divider(let id): return id
        case .codeBlock(let id, _, _): return id
        case .mathBlock(let id, _): return id
        case .table(let id, _, _, _): return id
        case .list(let id, _, _): return id
        case .orderedList(let id, _, _): return id
        case .alert(let id, _, _): return id
        case .blockquote(let id, _): return id
        case .details(let id, _, _, _, _): return id
        case .paragraph(let id, _): return id
        case .image(let id, _, _): return id
        case .agentEmbed(let id, _): return id
        case .pluginCard(let id, _): return id
        case .automationCard(let id, _): return id
        case .carousel(let id, _): return id
        }
    }
}

public nonisolated struct MarkdownCarouselSlide: Identifiable, Sendable, Equatable {
    public let id: String
    public let title: String?
    public let content: String
    
    public init(id: String, title: String? = nil, content: String) {
        self.id = id
        self.title = title
        self.content = content
    }
}

nonisolated final class MarkdownBlockCache: @unchecked Sendable {
    static let shared = MarkdownBlockCache()

    private struct CacheEntry {
        let blocks: [MarkdownBlock]
        let charCount: Int
        var generation: UInt64
    }

    private struct PrefixEntry {
        let prefix: String
        let prefixUTF8Count: Int
        let blocks: [MarkdownBlock]
    }

    private struct TailScanResult {
        let lastSafeIndex: String.Index?
        let endsInsideOpenFenceOrMath: Bool
        let inFrontmatter: Bool
    }

    private let lock = NSLock()
    private let maxEntries = 140
    private let maxTotalChars = 500_000
    private let maxSingleCacheChars = 140_000
    private let maxPrefixCacheChars = 400_000
    private let maxPrefixEntries = 16
    private var totalCachedChars: Int = 0
    private var generationCounter: UInt64 = 0
    private var storage: [String: CacheEntry] = [:]
    private var prefixEntries: [PrefixEntry] = []
    /// 1-slot exact-match cache for active streaming frames so redundant SwiftUI body
    /// re-evaluations with unchanged text return in O(1) without re-scanning/re-parsing the tail.
    private var lastStreamingEntry: (rawText: String, blocks: [MarkdownBlock])? = nil
    private var memoryWarningObserver: NSObjectProtocol?

    private init() {
        DispatchQueue.main.async { [weak self] in
            guard let self else { return }
            let obs = NotificationCenter.default.addObserver(
                forName: UIApplication.didReceiveMemoryWarningNotification,
                object: nil,
                queue: nil
            ) { [weak self] _ in
                self?.clearAll()
            }
            self.lock.lock()
            self.memoryWarningObserver = obs
            self.lock.unlock()
        }
    }

    func clearAll() {
        lock.lock()
        storage.removeAll(keepingCapacity: false)
        prefixEntries.removeAll(keepingCapacity: false)
        lastStreamingEntry = nil
        totalCachedChars = 0
        lock.unlock()
    }

    /// Unified O(tail) streaming entry point: matches the longest stable block prefix in O(1) UTF-8
    /// offset arithmetic, scans ONLY the growing tail once for both safe blank splits and open
    /// fence/math state, stabilizes only the tail, and parses only the tail blocks without polluting
    /// the completed-message exact cache.
    func streamingBlocks(for rawText: String) -> [MarkdownBlock] {
        if rawText.isEmpty { return [] }
        lock.lock()
        if let slot = lastStreamingEntry, slot.rawText == rawText {
            lock.unlock()
            return slot.blocks
        }
        lock.unlock()
        let text = rawText.contains("\r")
            ? rawText.replacingOccurrences(of: "\r\n", with: "\n").replacingOccurrences(of: "\r", with: "\n")
            : rawText
        let textUTF8Count = text.utf8.count

        var matchedPrefix: PrefixEntry? = nil
        if textUTF8Count >= 120 {
            lock.lock()
            for idx in prefixEntries.indices {
                let candidate = prefixEntries[idx]
                if textUTF8Count > candidate.prefixUTF8Count && text.hasPrefix(candidate.prefix) {
                    matchedPrefix = candidate
                    if idx > 0 {
                        prefixEntries.remove(at: idx)
                        prefixEntries.insert(candidate, at: 0)
                    }
                    break
                }
            }
            lock.unlock()
        }

        let scanStart: String.Index
        if let base = matchedPrefix,
           let offsetIdx = text.utf8.index(text.startIndex, offsetBy: base.prefixUTF8Count, limitedBy: text.endIndex) {
            scanStart = offsetIdx
        } else {
            matchedPrefix = nil
            scanStart = text.startIndex
        }

        let scan = Self.scanTailStructure(
            in: text,
            from: scanStart,
            hasCompletedPrefix: matchedPrefix != nil
        )

        var prefixBlocks: [MarkdownBlock] = matchedPrefix?.blocks ?? []
        var tailStart = scanStart
        var updatedPrefixEntry: PrefixEntry? = nil

        if !scan.inFrontmatter, let splitIdx = scan.lastSafeIndex, splitIdx > scanStart {
            let midDelta = String(text[scanStart..<splitIdx])
            let midBlocks = MarkdownParser.parse(midDelta, startBlockIdx: prefixBlocks.count)
            let combinedPrefixBlocks = prefixBlocks + midBlocks
            if !combinedPrefixBlocks.isEmpty {
                let safePrefix = String(text[..<splitIdx])
                updatedPrefixEntry = PrefixEntry(
                    prefix: safePrefix,
                    prefixUTF8Count: safePrefix.utf8.count,
                    blocks: combinedPrefixBlocks
                )
                prefixBlocks = combinedPrefixBlocks
                tailStart = splitIdx
            }
        }

        if let pEntry = updatedPrefixEntry, pEntry.prefixUTF8Count <= maxPrefixCacheChars {
            lock.lock()
            prefixEntries.removeAll { $0.prefix == pEntry.prefix }
            prefixEntries.insert(pEntry, at: 0)
            if prefixEntries.count > maxPrefixEntries {
                prefixEntries.removeLast(prefixEntries.count - maxPrefixEntries)
            }
            lock.unlock()
        }

        let rawTail = String(text[tailStart...])
        let stabilizedTail = StreamingMarkdownStabilizer.stabilizeTail(
            rawTail,
            isInsideOpenFenceOrMath: scan.endsInsideOpenFenceOrMath
        )
        let tailBlocks = MarkdownParser.parse(stabilizedTail, startBlockIdx: prefixBlocks.count, isStreaming: true)
        let result = prefixBlocks + tailBlocks
        lock.lock()
        lastStreamingEntry = (rawText: rawText, blocks: result)
        lock.unlock()
        return result
    }

    func prewarmCompletedMessages(_ texts: [String], maxTotalChars budget: Int = 120_000) {
        guard !texts.isEmpty, budget > 0 else { return }
        var consumed = 0
        for raw in texts {
            let trimmedCount = raw.trimmingCharacters(in: .whitespacesAndNewlines).utf16.count
            guard trimmedCount >= 80, trimmedCount <= 48_000 else { continue }
            guard consumed + trimmedCount <= budget else { break }
            let normalized = raw.contains("\r")
                ? raw.replacingOccurrences(of: "\r\n", with: "\n").replacingOccurrences(of: "\r", with: "\n")
                : raw
            lock.lock()
            let alreadyCached = storage[normalized] != nil
            lock.unlock()
            if alreadyCached { continue }
            _ = blocks(for: normalized, cacheExactResult: true, updatePrefixCache: false)
            consumed += trimmedCount
        }
    }

    func blocks(for rawText: String, cacheExactResult: Bool = true, updatePrefixCache: Bool = true) -> [MarkdownBlock] {
        if rawText.isEmpty { return [] }
        let text = rawText.contains("\r")
            ? rawText.replacingOccurrences(of: "\r\n", with: "\n").replacingOccurrences(of: "\r", with: "\n")
            : rawText
        let textUTF8Count = text.utf8.count

        var matchedPrefix: PrefixEntry? = nil
        lock.lock()
        if var hit = storage[text] {
            generationCounter &+= 1
            hit.generation = generationCounter
            storage[text] = hit
            lock.unlock()
            return hit.blocks
        }
        if textUTF8Count >= 120 {
            for idx in prefixEntries.indices {
                let candidate = prefixEntries[idx]
                if textUTF8Count > candidate.prefixUTF8Count && text.hasPrefix(candidate.prefix) {
                    matchedPrefix = candidate
                    if idx > 0 {
                        prefixEntries.remove(at: idx)
                        prefixEntries.insert(candidate, at: 0)
                    }
                    break
                }
            }
        }
        lock.unlock()

        let scanStart: String.Index
        if let base = matchedPrefix,
           let offsetIdx = text.utf8.index(text.startIndex, offsetBy: base.prefixUTF8Count, limitedBy: text.endIndex) {
            scanStart = offsetIdx
        } else {
            matchedPrefix = nil
            scanStart = text.startIndex
        }

        let scan = Self.scanTailStructure(
            in: text,
            from: scanStart,
            hasCompletedPrefix: matchedPrefix != nil
        )
        let safeSplitIndex = scan.inFrontmatter ? nil : scan.lastSafeIndex
        let parsed: [MarkdownBlock]
        var updatedPrefixEntry: PrefixEntry? = nil

        if let base = matchedPrefix {
            if let splitIdx = safeSplitIndex, splitIdx > scanStart {
                let safePrefix = String(text[..<splitIdx])
                let midDelta = String(text[scanStart..<splitIdx])
                let midBlocks = MarkdownParser.parse(midDelta, startBlockIdx: base.blocks.count)
                let combinedPrefixBlocks = base.blocks + midBlocks
                if !combinedPrefixBlocks.isEmpty {
                    updatedPrefixEntry = PrefixEntry(
                        prefix: safePrefix,
                        prefixUTF8Count: safePrefix.utf8.count,
                        blocks: combinedPrefixBlocks
                    )
                }
                let tail = String(text[splitIdx...])
                let tailBlocks = MarkdownParser.parse(tail, startBlockIdx: combinedPrefixBlocks.count)
                parsed = combinedPrefixBlocks + tailBlocks
            } else {
                let tail = String(text[scanStart...])
                let tailBlocks = MarkdownParser.parse(tail, startBlockIdx: base.blocks.count)
                parsed = base.blocks + tailBlocks
            }
        } else if let splitIdx = safeSplitIndex {
            let safePrefix = String(text[..<splitIdx])
            let prefixBlocks = MarkdownParser.parse(safePrefix, startBlockIdx: 0)
            if !prefixBlocks.isEmpty {
                updatedPrefixEntry = PrefixEntry(
                    prefix: safePrefix,
                    prefixUTF8Count: safePrefix.utf8.count,
                    blocks: prefixBlocks
                )
            }
            let tail = String(text[splitIdx...])
            let tailBlocks = MarkdownParser.parse(tail, startBlockIdx: prefixBlocks.count)
            parsed = prefixBlocks + tailBlocks
        } else {
            parsed = MarkdownParser.parse(text, startBlockIdx: 0)
        }

        if cacheExactResult || updatedPrefixEntry != nil {
            let textChars = text.utf16.count
            lock.lock()
            if cacheExactResult && textChars <= maxSingleCacheChars {
                if let existing = storage[text] {
                    totalCachedChars = max(0, totalCachedChars - existing.charCount)
                }
                while (storage.count >= maxEntries || totalCachedChars + textChars > maxTotalChars),
                      let oldestKey = storage.min(by: { $0.value.generation < $1.value.generation })?.key {
                    if let removed = storage.removeValue(forKey: oldestKey) {
                        totalCachedChars = max(0, totalCachedChars - removed.charCount)
                    }
                }
                generationCounter &+= 1
                storage[text] = CacheEntry(blocks: parsed, charCount: textChars, generation: generationCounter)
                totalCachedChars += textChars
            }

            if updatePrefixCache, let pEntry = updatedPrefixEntry, pEntry.prefixUTF8Count <= maxPrefixCacheChars {
                prefixEntries.removeAll { $0.prefix == pEntry.prefix }
                prefixEntries.insert(pEntry, at: 0)
                if prefixEntries.count > maxPrefixEntries {
                    prefixEntries.removeLast(prefixEntries.count - maxPrefixEntries)
                }
            }
            lock.unlock()
        }
        return parsed
    }

    /// Single-pass O(tail) scanner starting at `startIndex` (either `text.startIndex` or the end of a
    /// verified top-level safe prefix). Computes BOTH the latest top-level safe blank split AND whether
    /// the document currently ends inside an unclosed fenced code block or display math environment.
    private static func scanTailStructure(
        in text: String,
        from startIndex: String.Index,
        hasCompletedPrefix: Bool
    ) -> TailScanResult {
        let canComputeSafeSplit = hasCompletedPrefix || text.utf8.count >= 120

        var firstNonEmptySeen = hasCompletedPrefix
        var inFrontmatter = false
        var frontmatterDashOnly = false
        var frontmatterBodyLines = 0
        var inStyle = false
        var inFence = false
        var fenceChar: Character = "`"
        var fenceLen = 0
        var inMath = false
        var mathCloseToken = "$$"
        var openMathEnvName: String? = nil
        var openMathEnvDepth = 0
        var detailsDepth = 0
        var hasCompletedContent = hasCompletedPrefix
        var lastSafeIndex: String.Index? = nil
        var allowSafeSplits = canComputeSafeSplit

        var lineStart = startIndex
        while lineStart < text.endIndex {
            let newlineIdx = text[lineStart...].firstIndex(of: "\n")
            let lineEnd = newlineIdx ?? text.endIndex
            let afterLine = newlineIdx.map { text.index(after: $0) } ?? text.endIndex
            let lineSub = text[lineStart..<lineEnd]
            let trimmed = lineSub.trimmingCharacters(in: .whitespaces)

            if !firstNonEmptySeen {
                if !trimmed.isEmpty {
                    firstNonEmptySeen = true
                    if trimmed == "---" {
                        inFrontmatter = true
                        frontmatterDashOnly = false
                        frontmatterBodyLines = 0
                        lineStart = afterLine
                        continue
                    } else if trimmed.hasPrefix("marp:") || (trimmed.contains(":") && (trimmed.hasPrefix("theme:") || trimmed.hasPrefix("style:"))) {
                        inFrontmatter = true
                        frontmatterDashOnly = true
                        frontmatterBodyLines = 1
                        lineStart = afterLine
                        continue
                    }
                }
            } else if inFrontmatter {
                if frontmatterDashOnly {
                    if trimmed == "---" {
                        inFrontmatter = false
                        hasCompletedContent = true
                    } else if trimmed.hasPrefix("# ") || trimmed.hasPrefix("## ") {
                        // Unclosed Marp header fallback — disable incremental split for safety, continue tracking fence/math
                        inFrontmatter = false
                        allowSafeSplits = false
                        lastSafeIndex = nil
                    } else {
                        frontmatterBodyLines += 1
                    }
                } else {
                    if trimmed == "---" || trimmed == "..." {
                        if frontmatterBodyLines > 0 {
                            inFrontmatter = false
                            hasCompletedContent = true
                        } else {
                            // Leading `---` followed immediately by `---` is not frontmatter; skip incremental split
                            inFrontmatter = false
                            allowSafeSplits = false
                            lastSafeIndex = nil
                        }
                    } else {
                        frontmatterBodyLines += 1
                    }
                }
                lineStart = afterLine
                continue
            }

            if inStyle {
                if trimmed.lowercased().contains("</style>") {
                    inStyle = false
                    hasCompletedContent = true
                }
                lineStart = afterLine
                continue
            }

            if inFence {
                if trimmed.hasPrefix(String(repeating: fenceChar, count: fenceLen)) {
                    inFence = false
                    hasCompletedContent = true
                }
                lineStart = afterLine
                continue
            }

            if inMath {
                if let nextClose = MarkdownParser.updateOpenDisplayMathToken(in: String(lineSub), currentCloseToken: mathCloseToken) {
                    mathCloseToken = nextClose
                } else {
                    inMath = false
                    hasCompletedContent = true
                }
                lineStart = afterLine
                continue
            }

            if let envName = openMathEnvName {
                openMathEnvDepth += LaTeXDocumentConverter.countMathEnvDelta(in: trimmed, envName: envName)
                if openMathEnvDepth <= 0 {
                    openMathEnvName = nil
                    openMathEnvDepth = 0
                    hasCompletedContent = true
                }
                lineStart = afterLine
                continue
            }

            if trimmed.isEmpty {
                if allowSafeSplits && hasCompletedContent && detailsDepth == 0 && newlineIdx != nil && afterLine < text.endIndex {
                    lastSafeIndex = afterLine
                }
                lineStart = afterLine
                continue
            }

            if detailsDepth == 0 && MarkdownParser.isStyleTagStart(trimmed) {
                if !trimmed.lowercased().contains("</style>") {
                    inStyle = true
                } else {
                    hasCompletedContent = true
                }
                lineStart = afterLine
                continue
            }

            if trimmed.hasPrefix("```") || trimmed.hasPrefix("~~~") {
                let ch = trimmed.first!
                var count = 0
                for c in trimmed {
                    if c == ch { count += 1 } else { break }
                }
                if count >= 3 {
                    inFence = true
                    fenceChar = ch
                    fenceLen = count
                    lineStart = afterLine
                    continue
                }
            }

            if let openClose = MarkdownParser.updateOpenDisplayMathToken(in: String(lineSub), currentCloseToken: nil) {
                inMath = true
                mathCloseToken = openClose
                lineStart = afterLine
                continue
            }

            if let openedEnv = LaTeXDocumentConverter.matchTopLevelMathEnvOpen(trimmed) {
                let delta = LaTeXDocumentConverter.countMathEnvDelta(in: trimmed, envName: openedEnv)
                if delta > 0 {
                    openMathEnvName = openedEnv
                    openMathEnvDepth = delta
                } else {
                    hasCompletedContent = true
                }
                lineStart = afterLine
                continue
            }

            if detailsDepth > 0 || MarkdownDetailsScanner.isDetailsTagStart(trimmed) {
                let lineString = String(lineSub)
                if detailsDepth == 0 && MarkdownDetailsScanner.isDetailsTagStart(trimmed) && !lineString.contains(">") {
                    // Multi-line `<details\n open>` opener or streaming stub — prevent splits inside it while keeping prior splits intact.
                    detailsDepth += 1
                } else {
                    detailsDepth = max(0, detailsDepth + MarkdownDetailsScanner.detailsDepthDelta(in: lineString))
                }
            }

            hasCompletedContent = true
            lineStart = afterLine
        }

        return TailScanResult(
            lastSafeIndex: allowSafeSplits ? lastSafeIndex : nil,
            endsInsideOpenFenceOrMath: inFence || inMath || openMathEnvName != nil,
            inFrontmatter: inFrontmatter
        )
    }
}

/// 流式渲染尾行稳定器：仅在消息仍处于活跃流式输出时启用，用于消除以下导致气泡高度剧烈暴涨后瞬间坍缩的闪烁源：
/// 1. 尚未闭合的 Markdown 长链接 `[label](file:///...` 先撑高 3~4 行、闭合 `)` 瞬间回弹坍缩；
/// 2. 尚未闭合的 Markdown 图片 `![alt](https://...`；
/// 3. 表格逐行流式输出时，未闭合的 `| col1 | col2` 先被解析成独立段落出现在表格下方、闭合 `|` 后又消失并入表格；
/// 4. 行首半截块级标记（`#`、`##`、`-`、`*`、`1.`、`>`）短暂生成占位段落随后变形。
/// 处于未闭合代码块（``` / ~~~）或数学块内时完全不做干预；流式结束瞬间回落到 100% 原始文本。
nonisolated enum StreamingMarkdownStabilizer {
    static func stabilize(_ text: String) -> String {
        guard !text.isEmpty else { return text }
        return stabilizeTail(text, isInsideOpenFenceOrMath: isInsideOpenFenceOrMath(text))
    }

    /// Stabilizes only the active trailing slice using the already-computed open fence/math state from
    /// `MarkdownBlockCache.scanTailStructure`, avoiding a redundant full-document line scan.
    static func stabilizeTail(_ text: String, isInsideOpenFenceOrMath: Bool) -> String {
        guard !text.isEmpty else { return text }
        if isInsideOpenFenceOrMath {
            return text
        }

        let lastNewlineIdx = text.lastIndex(of: "\n")
        let lastLineStart = lastNewlineIdx.map { text.index(after: $0) } ?? text.startIndex
        let lastLine = String(text[lastLineStart...])
        let trimmedLast = lastLine.trimmingCharacters(in: .whitespaces)

        // 1. 行首仅有未写完的块级语法前缀（尚无正文）：暂隐该半截尾行，避免先出现一段原始 "##"/"-"/"1."/"``"/"--"/"<details" 再变形跳动
        if isBareBlockMarkerStub(trimmedLast) || MarkdownDetailsScanner.isIncompleteDetailsOrSummaryTagStub(trimmedLast) {
            if let nl = lastNewlineIdx {
                return String(text[..<nl])
            }
            return text
        }

        // 2. 未闭合管道表格行 `| ...`：包含紧跟已有表格行之后的后续行，以及刚吐到一半的第 1 行表头 / 分隔行，
        //    暂缓至收尾 `|` 到达后再整行并入，避免先当普通段落撑高再变形或并表坍缩
        if trimmedLast.hasPrefix("|") && !trimmedLast.hasSuffix("|") {
            let pipeCount = trimmedLast.filter { $0 == "|" }.count
            let isSeparatorStub = trimmedLast.allSatisfy { $0 == "|" || $0 == "-" || $0 == ":" || $0 == " " }
            let afterPipeTable = lastNewlineIdx.map { previousNonEmptyLineIsPipeTable(in: text[..<$0]) } ?? false
            if afterPipeTable || pipeCount >= 2 || isSeparatorStub {
                if let nl = lastNewlineIdx {
                    return String(text[..<nl])
                }
                return ""
            }
        }

        // 3. 尾行末尾存在尚未闭合的 `[label](partial_url` 或 `![alt](partial_url`
        var workingLastLine = lastLine
        if workingLastLine.contains("]("),
           let stabilizedTail = stabilizeUnclosedTrailingLink(in: workingLastLine) {
            let trimmedTail = stabilizedTail.trimmingCharacters(in: .whitespaces)
            if trimmedTail.isEmpty || isBareBlockMarkerStub(trimmedTail) {
                if let nl = lastNewlineIdx {
                    return String(text[..<nl])
                }
                return ""
            }
            workingLastLine = stabilizedTail
        }

        // 4. 尾行未闭合的行内样式（`` `code` ``、`**bold**`、`***bold-italic***`、`~~strike~~`）自动虚拟闭合：
        //    让文字从第 1 个字符起就以最终的粗体/等宽字宽排版，闭合定界符到达时零重折行、零高度跳变。
        let styleStabilized = stabilizeUnclosedInlineStyles(in: workingLastLine)
        if styleStabilized != lastLine {
            let trimmedResult = styleStabilized.trimmingCharacters(in: .whitespaces)
            if trimmedResult.isEmpty || isBareBlockMarkerStub(trimmedResult) {
                if let nl = lastNewlineIdx {
                    return String(text[..<nl])
                }
            }
            return String(text[..<lastLineStart]) + styleStabilized
        }

        return text
    }

    private static func isInsideOpenFenceOrMath(_ text: String) -> Bool {
        var inFence = false
        var fenceChar: Character = "`"
        var fenceLen = 0
        var inMath = false
        var mathClose = "$$"
        var openMathEnvName: String? = nil
        var openMathEnvDepth = 0

        var lineStart = text.startIndex
        while lineStart < text.endIndex {
            let nl = text[lineStart...].firstIndex(of: "\n")
            let lineEnd = nl ?? text.endIndex
            let trimmed = text[lineStart..<lineEnd].trimmingCharacters(in: .whitespaces)

            if inFence {
                if trimmed.hasPrefix(String(repeating: fenceChar, count: fenceLen)) {
                    inFence = false
                }
            } else if inMath {
                if trimmed.contains(mathClose) {
                    inMath = false
                }
            } else if let envName = openMathEnvName {
                openMathEnvDepth += LaTeXDocumentConverter.countMathEnvDelta(in: trimmed, envName: envName)
                if openMathEnvDepth <= 0 {
                    openMathEnvName = nil
                    openMathEnvDepth = 0
                }
            } else if trimmed.hasPrefix("```") || trimmed.hasPrefix("~~~") {
                let ch = trimmed.first!
                var count = 0
                for c in trimmed {
                    if c == ch { count += 1 } else { break }
                }
                if count >= 3 {
                    inFence = true
                    fenceChar = ch
                    fenceLen = count
                }
            } else if (trimmed.hasPrefix("$$") && (trimmed == "$$" || !trimmed.dropFirst(2).contains("$$"))) ||
                      (trimmed.hasPrefix(#"\["#) && !trimmed.dropFirst(2).contains(#"\]"#)) {
                inMath = true
                mathClose = trimmed.hasPrefix("$$") ? "$$" : #"\]"#
            } else if let openedEnv = LaTeXDocumentConverter.matchTopLevelMathEnvOpen(trimmed) {
                let delta = LaTeXDocumentConverter.countMathEnvDelta(in: trimmed, envName: openedEnv)
                if delta > 0 {
                    openMathEnvName = openedEnv
                    openMathEnvDepth = delta
                }
            }

            guard let newlineIdx = nl else { break }
            lineStart = text.index(after: newlineIdx)
        }
        return inFence || inMath || openMathEnvName != nil
    }

    private static func isBareBlockMarkerStub(_ trimmed: String) -> Bool {
        guard !trimmed.isEmpty, trimmed.count <= 10 else { return false }
        if trimmed == "-" || trimmed == "--" || trimmed == "*" || trimmed == "**" || trimmed == "***"
            || trimmed == "+" || trimmed == ">" || trimmed == "•" || trimmed == "|"
            || trimmed == "`" || trimmed == "``" || trimmed == "~" || trimmed == "~~"
            || trimmed == "_" || trimmed == "__" || trimmed == "$" {
            return true
        }
        if trimmed.allSatisfy({ $0 == "#" }) && trimmed.count <= 6 {
            return true
        }
        if (trimmed.hasSuffix(".") || trimmed.hasSuffix(")")) && trimmed.count >= 2 {
            let digits = trimmed.dropLast()
            if !digits.isEmpty && digits.allSatisfy({ $0.isASCII && $0.isNumber }) {
                return true
            }
        }
        return false
    }

    /// 扫描最后一行，为尚未闭合的行内代码（`` ` ``）以及 `***` / `**` / `~~` 自动补全虚拟闭合符
    /// （或裁剪行尾刚吐出的孤立开标记），消除流式吐字闭合瞬间的字体宽度跳变与段落重新折行。
    private static func stabilizeUnclosedInlineStyles(in line: String) -> String {
        guard line.contains("`") || line.contains("*") || line.contains("~") else {
            return line
        }
        let chars = Array(line)
        let n = chars.count
        var i = 0
        var openTokens: [(token: String, startIndex: Int)] = []

        while i < n {
            let ch = chars[i]
            if ch == "\\", i + 1 < n {
                i += 2
                continue
            }

            // 1. 行内代码反引号
            if ch == "`" {
                let tickStart = i
                while i < n && chars[i] == "`" { i += 1 }
                let tickLen = i - tickStart
                var j = i
                var closed = false
                while j < n {
                    if chars[j] == "`" {
                        let cStart = j
                        while j < n && chars[j] == "`" { j += 1 }
                        if j - cStart == tickLen {
                            i = j
                            closed = true
                            break
                        }
                    } else {
                        j += 1
                    }
                }
                if !closed {
                    let afterTicks = String(chars[i..<n])
                    let tickStr = String(repeating: "`", count: tickLen)
                    var out: String
                    if afterTicks.trimmingCharacters(in: .whitespaces).isEmpty {
                        out = String(chars[0..<tickStart])
                    } else {
                        out = line + tickStr
                    }
                    // 同时补全在反引号之前已经打开的粗体/删除线
                    for entry in openTokens.reversed() {
                        out += entry.token
                    }
                    return out
                }
                continue
            }

            // 2. 跳过已闭合链接目标 `](...)`，避免把 URL 里的 `*`/`~` 当作样式标记
            if ch == "]", i + 1 < n, chars[i + 1] == "(" {
                var k = i + 2
                var depth = 1
                while k < n && depth > 0 {
                    if chars[k] == "\\", k + 1 < n {
                        k += 2
                        continue
                    }
                    if chars[k] == "(" { depth += 1 }
                    else if chars[k] == ")" { depth -= 1 }
                    k += 1
                }
                if depth == 0 {
                    i = k
                    continue
                }
            }

            // 3. 成对星号 `***` / `**`
            if ch == "*" {
                let runStart = i
                while i < n && chars[i] == "*" { i += 1 }
                let runLen = i - runStart
                if runLen == 3 || runLen == 2 {
                    let tok = String(repeating: "*", count: runLen)
                    if let lastIdx = openTokens.lastIndex(where: { $0.token == tok }) {
                        openTokens.remove(at: lastIdx)
                    } else {
                        openTokens.append((token: tok, startIndex: runStart))
                    }
                } else if runLen == 1 && i == n {
                    // 行尾刚好停在单个 `*` 上：若前面存在未闭合 `**`（正在吐闭合的第二个 `*`），补 1 个 `*` 即可
                    if let lastIdx = openTokens.lastIndex(where: { $0.token == "**" }) {
                        openTokens.remove(at: lastIdx)
                        var out = line + "*"
                        for entry in openTokens.reversed() {
                            out += entry.token
                        }
                        return out
                    }
                }
                continue
            }

            // 4. 删除线 `~~`
            if ch == "~" {
                let runStart = i
                while i < n && chars[i] == "~" { i += 1 }
                let runLen = i - runStart
                if runLen == 2 {
                    if let lastIdx = openTokens.lastIndex(where: { $0.token == "~~" }) {
                        openTokens.remove(at: lastIdx)
                    } else {
                        openTokens.append((token: "~~", startIndex: runStart))
                    }
                } else if runLen == 1 && i == n {
                    if let lastIdx = openTokens.lastIndex(where: { $0.token == "~~" }) {
                        openTokens.remove(at: lastIdx)
                        var out = line + "~"
                        for entry in openTokens.reversed() {
                            out += entry.token
                        }
                        return out
                    }
                }
                continue
            }

            i += 1
        }

        guard !openTokens.isEmpty else { return line }

        // 若行尾刚好是刚吐出的孤立开标记（尚无后续内容），先去掉尾部孤立标记，避免闪出裸 `**` / `~~`
        var trimmedLine = line
        var remaining = openTokens
        while let last = remaining.last {
            let afterOpenStart = last.startIndex + last.token.count
            if afterOpenStart <= n {
                let tailSlice = String(chars[afterOpenStart..<n])
                if tailSlice.trimmingCharacters(in: .whitespaces).isEmpty && trimmedLine.hasSuffix(last.token + tailSlice) {
                    trimmedLine = String(trimmedLine.dropLast(last.token.count + tailSlice.count))
                    remaining.removeLast()
                    continue
                }
            }
            break
        }

        var result = trimmedLine
        for entry in remaining.reversed() {
            result += entry.token
        }
        return result
    }

    private static func previousNonEmptyLineIsPipeTable(in prefix: Substring) -> Bool {
        var end = prefix.endIndex
        while end > prefix.startIndex {
            let searchSlice = prefix[..<end]
            let prevNl = searchSlice.lastIndex(of: "\n")
            let lineStart = prevNl.map { prefix.index(after: $0) } ?? prefix.startIndex
            let trimmed = prefix[lineStart..<end].trimmingCharacters(in: .whitespaces)
            if !trimmed.isEmpty {
                return trimmed.hasPrefix("|") && trimmed.hasSuffix("|") && trimmed.count >= 3
            }
            if let nl = prevNl {
                end = nl
            } else {
                break
            }
        }
        return false
    }

    /// 扫描单行内容（跳过反引号行内代码与转义字符），仅替换末尾未闭合的 `[label](url...` / `![alt](url...`。
    private static func stabilizeUnclosedTrailingLink(in line: String) -> String? {
        let chars = Array(line)
        let n = chars.count
        var i = 0

        while i < n {
            let ch = chars[i]
            if ch == "\\", i + 1 < n {
                i += 2
                continue
            }
            if ch == "`" {
                let tickStart = i
                while i < n && chars[i] == "`" { i += 1 }
                let tickLen = i - tickStart
                var j = i
                var closed = false
                while j < n {
                    if chars[j] == "`" {
                        let cStart = j
                        while j < n && chars[j] == "`" { j += 1 }
                        if j - cStart == tickLen {
                            i = j
                            closed = true
                            break
                        }
                    } else {
                        j += 1
                    }
                }
                if !closed { return nil }
                continue
            }

            let isImage = (ch == "!" && i + 1 < n && chars[i + 1] == "[")
            let isLink = (ch == "[")
            if isImage || isLink {
                let bracketStart = isImage ? i + 1 : i
                var j = bracketStart + 1
                var bracketDepth = 1
                while j < n {
                    if chars[j] == "\\", j + 1 < n {
                        j += 2
                        continue
                    }
                    if chars[j] == "[" {
                        bracketDepth += 1
                    } else if chars[j] == "]" {
                        bracketDepth -= 1
                        if bracketDepth == 0 { break }
                    }
                    j += 1
                }
                if bracketDepth == 0, j + 1 < n, chars[j + 1] == "(" {
                    var k = j + 2
                    var parenDepth = 1
                    while k < n {
                        if chars[k] == "\\", k + 1 < n {
                            k += 2
                            continue
                        }
                        if chars[k] == "(" {
                            parenDepth += 1
                        } else if chars[k] == ")" {
                            parenDepth -= 1
                            if parenDepth == 0 { break }
                        }
                        k += 1
                    }
                    if parenDepth == 0 {
                        // 已闭合的完整链接，原样跳过
                        i = k + 1
                        continue
                    } else {
                        // 命中文末未闭合链接：链接保留可读 label，图片暂隐未完成的 URL
                        let prefix = String(chars[0..<i])
                        if isImage {
                            return prefix
                        } else {
                            let label = String(chars[(bracketStart + 1)..<j])
                            return prefix + label
                        }
                    }
                }
            }
            i += 1
        }
        return nil
    }
}
