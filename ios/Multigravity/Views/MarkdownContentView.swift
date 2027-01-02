import SwiftUI

private struct CurrentCascadeIdKey: EnvironmentKey {
    static let defaultValue: String? = nil
}

private struct RootBrowserCascadeIdKey: EnvironmentKey {
    static let defaultValue: String? = nil
}

private struct MarkdownAvailableWidthKey: EnvironmentKey {
    static let defaultValue: CGFloat? = nil
}

private struct MarkdownFontScaleMultiplierKey: EnvironmentKey {
    static let defaultValue: CGFloat = 1.0
}

private struct MarkdownBlockSpacingKey: EnvironmentKey {
    static let defaultValue: CGFloat = 10
}

/// Controls whether `MarkdownContentView` may wrap its top-level blocks in a `LazyVStack`.
/// Defaults to `false` so Markdown bubbles embedded inside multi-message chat `ScrollView`s
/// (both `VStack` and outer `LazyVStack`) never create unanchored nested `LazyVStack`s whose
/// offscreen height estimation jumps ±400–600pt upward during inertial scrolling.
/// Standalone top-down document sheets (`MarkdownViewerSheet`, `QuickLookPreviewSheet`) opt in explicitly.
private struct MarkdownAllowLazyBlockStackKey: EnvironmentKey {
    static let defaultValue: Bool = false
}

private struct MarkdownDetailsOwnerIDKey: EnvironmentKey {
    static let defaultValue: String? = nil
}

private struct MarkdownDetailsScopePathKey: EnvironmentKey {
    static let defaultValue: String = ""
}

private struct MarkdownDetailsNestingDepthKey: EnvironmentKey {
    static let defaultValue: Int = 0
}

extension EnvironmentValues {
    public var currentCascadeId: String? {
        get { self[CurrentCascadeIdKey.self] }
        set { self[CurrentCascadeIdKey.self] = newValue }
    }

    public var rootBrowserCascadeId: String? {
        get { self[RootBrowserCascadeIdKey.self] }
        set { self[RootBrowserCascadeIdKey.self] = newValue }
    }

    public var markdownAvailableWidth: CGFloat? {
        get { self[MarkdownAvailableWidthKey.self] }
        set { self[MarkdownAvailableWidthKey.self] = newValue }
    }

    public var markdownFontScaleMultiplier: CGFloat {
        get { self[MarkdownFontScaleMultiplierKey.self] }
        set { self[MarkdownFontScaleMultiplierKey.self] = newValue }
    }

    public var markdownBlockSpacing: CGFloat {
        get { self[MarkdownBlockSpacingKey.self] }
        set { self[MarkdownBlockSpacingKey.self] = newValue }
    }

    public var markdownAllowLazyBlockStack: Bool {
        get { self[MarkdownAllowLazyBlockStackKey.self] }
        set { self[MarkdownAllowLazyBlockStackKey.self] = newValue }
    }

    var markdownDetailsOwnerID: String? {
        get { self[MarkdownDetailsOwnerIDKey.self] }
        set { self[MarkdownDetailsOwnerIDKey.self] = newValue }
    }

    var markdownDetailsScopePath: String {
        get { self[MarkdownDetailsScopePathKey.self] }
        set { self[MarkdownDetailsScopePathKey.self] = newValue }
    }

    var markdownDetailsNestingDepth: Int {
        get { self[MarkdownDetailsNestingDepthKey.self] }
        set { self[MarkdownDetailsNestingDepthKey.self] = newValue }
    }
}

public struct MarkdownContentView: View {
    public let content: String
    public let isStreaming: Bool
    public let onImageTap: ((URL) -> Void)?
    let blocks: [MarkdownBlock]
    
    @State var internalPreviewImage: IdentifiableImage? = nil
    @State var fallbackDetailsOwnerID: String = UUID().uuidString
    @Environment(\.colorScheme) var colorScheme
    @Environment(\.isShareExport) var isShareExport
    @Environment(\.shareCardUseNord) var shareCardUseNord
    @Environment(\.shareCardThemeID) var shareCardThemeID
    @Environment(\.currentCascadeId) var currentCascadeId
    @Environment(\.rootBrowserCascadeId) var rootBrowserCascadeId
    @Environment(\.chatReadingRow) var chatReadingRow
    @Environment(\.markdownAvailableWidth) var markdownAvailableWidth
    @Environment(\.markdownFontScaleMultiplier) var markdownFontScaleMultiplier
    @Environment(\.markdownBlockSpacing) var markdownBlockSpacing
    @Environment(\.markdownAllowLazyBlockStack) var markdownAllowLazyBlockStack
    @Environment(\.markdownDetailsOwnerID) var markdownDetailsOwnerID
    @Environment(\.markdownDetailsScopePath) var markdownDetailsScopePath
    @Environment(\.markdownDetailsNestingDepth) var markdownDetailsNestingDepth
    @Environment(\.inlineSelectionEnabled) var inlineSelectionEnabled
    @Environment(\.openURL) private var parentOpenURL

    var effectiveDetailsOwnerID: String {
        if let inherited = markdownDetailsOwnerID, !inherited.isEmpty {
            return inherited
        }
        if let rowMsgId = chatReadingRow?.messageId, !rowMsgId.isEmpty {
            let cascade = currentCascadeId ?? ""
            return "\(cascade)|\(rowMsgId)"
        }
        return fallbackDetailsOwnerID
    }

    private var fontScale: AppSettings.FontSizeScale {
        isShareExport ? .standard : AppSettings.shared.fontSizeScale
    }
    
    public init(content: String, isStreaming: Bool = false, onImageTap: ((URL) -> Void)? = nil) {
        self.content = content
        self.isStreaming = isStreaming
        self.onImageTap = onImageTap
        self.blocks = isStreaming
            ? MarkdownBlockCache.shared.streamingBlocks(for: content)
            : MarkdownBlockCache.shared.blocks(for: content, cacheExactResult: true)
    }
    
    static func shouldUseLazyBlockStack(
        blockCount: Int,
        utf16Count: Int,
        isShareExport: Bool,
        isStreaming: Bool,
        allowLazyBlockStack: Bool
    ) -> Bool {
        // A chat row must have the same height at both ends of a long reply.
        // Only standalone document viewers own their scroll view and can opt in.
        return allowLazyBlockStack && !isShareExport && !isStreaming
            && (blockCount > 12 || utf16Count > 16_000)
    }

    private var shouldUseLazyBlockStack: Bool {
        Self.shouldUseLazyBlockStack(
            blockCount: blocks.count,
            utf16Count: content.utf16.count,
            isShareExport: isShareExport,
            isStreaming: isStreaming,
            allowLazyBlockStack: markdownAllowLazyBlockStack
        )
    }

    private var mayContainMath: Bool {
        if content.contains("$") || content.contains("\\[") || content.contains("\\(") || content.contains("\\begin{") {
            return true
        }
        return blocks.contains { block in
            if case .mathBlock = block { return true }
            return false
        }
    }

    private enum CoalescedRenderUnit: Identifiable {
        case single(MarkdownBlock)
        case coalescedText(id: String, segments: [CoalescedMarkdownSegment])

        var id: String {
            switch self {
            case .single(let block): return block.id
            case .coalescedText(let id, _): return id
            }
        }
    }

    private static func coalesceTextBlocks(_ blocks: [MarkdownBlock], bodyScale: CGFloat) -> [CoalescedRenderUnit] {
        var units: [CoalescedRenderUnit] = []
        var segmentBuffer: [CoalescedMarkdownSegment] = []
        var firstBufferedBlockID: String? = nil
        var bufferedChars = 0

        func flushBuffer() {
            if !segmentBuffer.isEmpty {
                let runID = "coalesced|\(firstBufferedBlockID ?? "run")|\(units.count)"
                units.append(.coalescedText(id: runID, segments: segmentBuffer))
                segmentBuffer.removeAll(keepingCapacity: true)
                firstBufferedBlockID = nil
                bufferedChars = 0
            }
        }

        func appendSegment(_ segment: CoalescedMarkdownSegment, blockID: String, charCount: Int) {
            if !segmentBuffer.isEmpty && bufferedChars + charCount > MarkdownMemoryPolicy.coalescedRunMaxChars {
                flushBuffer()
            }
            if firstBufferedBlockID == nil { firstBufferedBlockID = blockID }
            segmentBuffer.append(segment)
            bufferedChars += charCount
        }

        func appendMergedList(_ merged: [InlineSelectableListItem], blockID: String) {
            if merged.count > MarkdownMemoryPolicy.coalescedListChunkSize {
                flushBuffer()
                for (chunkIdx, range) in MarkdownMemoryPolicy.chunkRanges(totalItems: merged.count).enumerated() {
                    let slice = Array(merged[range])
                    units.append(.coalescedText(
                        id: "coalesced|\(blockID)|chunk-\(chunkIdx)|\(units.count)",
                        segments: [.list(items: slice)]
                    ))
                }
            } else {
                let chars = merged.reduce(0) { $0 + $1.bodyText.utf16.count + 8 }
                appendSegment(.list(items: merged), blockID: blockID, charCount: chars)
            }
        }

        for block in blocks {
            switch block {
            case .heading(let id, let level, let text):
                appendSegment(.heading(level: level, text: text), blockID: id, charCount: text.utf16.count + 4)

            case .paragraph(let id, let text):
                let cleanText = MarkdownContentView.replaceHtmlBreaks(in: text)
                    .trimmingCharacters(in: .whitespacesAndNewlines)
                let planSegs = MarkdownContentView.parsePlanSegments(cleanText)
                if planSegs.count <= 1 && planSegs.first?.isPlanButton != true {
                    appendSegment(.paragraph(text: cleanText), blockID: id, charCount: cleanText.utf16.count + 4)
                } else {
                    flushBuffer()
                    units.append(.single(block))
                }

            case .list(let id, let items, let indents):
                if let merged = Self.tryBuildAllPlainBulletListItems(items: items, indents: indents, bodyScale: bodyScale) {
                    appendMergedList(merged, blockID: id)
                } else {
                    flushBuffer()
                    units.append(.single(block))
                }

            case .orderedList(let id, let startIndex, let items):
                if let merged = Self.tryBuildAllPlainOrderedListItems(startIndex: startIndex, items: items, bodyScale: bodyScale) {
                    appendMergedList(merged, blockID: id)
                } else {
                    flushBuffer()
                    units.append(.single(block))
                }

            default:
                flushBuffer()
                units.append(.single(block))
            }
        }
        flushBuffer()
        return units
    }

    @ViewBuilder
    private func renderAllBlocks(bodyScale: CGFloat, codeScale: CGFloat, lastBlockID: String?) -> some View {
        if inlineSelectionEnabled && !isStreaming && !isShareExport && !shouldUseLazyBlockStack {
            let units = Self.coalesceTextBlocks(blocks, bodyScale: bodyScale)
            ForEach(units) { unit in
                switch unit {
                case .coalescedText(_, let segments):
                    MathAwareCoalescedTextView(
                        segments: segments,
                        bodyScale: bodyScale,
                        blockSpacing: markdownBlockSpacing,
                        colorScheme: colorScheme
                    )
                case .single(let block):
                    EquatableMarkdownBlock(
                        block: block,
                        isStreamingTail: false,
                        bodyScale: bodyScale,
                        codeScale: codeScale,
                        colorScheme: colorScheme,
                        isShareExport: isShareExport,
                        shareCardUseNord: shareCardUseNord,
                        shareCardThemeID: shareCardThemeID,
                        currentCascadeId: currentCascadeId,
                        rootBrowserCascadeId: rootBrowserCascadeId,
                        markdownAvailableWidth: markdownAvailableWidth,
                        inlineSelectionEnabled: inlineSelectionEnabled
                    ) {
                        renderBlock(block, isStreamingTail: false, bodyScale: bodyScale, codeScale: codeScale)
                    }
                    .equatable()
                }
            }
        } else {
            ForEach(blocks) { block in
                let isTailStreaming = (lastBlockID != nil && block.id == lastBlockID)
                EquatableMarkdownBlock(
                    block: block,
                    isStreamingTail: isTailStreaming,
                    bodyScale: bodyScale,
                    codeScale: codeScale,
                    colorScheme: colorScheme,
                    isShareExport: isShareExport,
                    shareCardUseNord: shareCardUseNord,
                    shareCardThemeID: shareCardThemeID,
                    currentCascadeId: currentCascadeId,
                    rootBrowserCascadeId: rootBrowserCascadeId,
                    markdownAvailableWidth: markdownAvailableWidth,
                    inlineSelectionEnabled: inlineSelectionEnabled
                ) {
                    renderBlock(block, isStreamingTail: isTailStreaming, bodyScale: bodyScale, codeScale: codeScale)
                }
                .equatable()
            }
        }
    }

    public var body: some View {
        let activeFontScale = fontScale
        let bodyScale = activeFontScale.bodyScale * markdownFontScaleMultiplier
        let codeScale = activeFontScale.codeScale * markdownFontScaleMultiplier
        let lastBlockID = isStreaming ? blocks.last?.id : nil
        Group {
            if shouldUseLazyBlockStack {
                LazyVStack(alignment: .leading, spacing: markdownBlockSpacing) {
                    renderAllBlocks(bodyScale: bodyScale, codeScale: codeScale, lastBlockID: lastBlockID)
                }
                .scrollTargetLayout()
            } else {
                VStack(alignment: .leading, spacing: markdownBlockSpacing) {
                    renderAllBlocks(bodyScale: bodyScale, codeScale: codeScale, lastBlockID: lastBlockID)
                }
            }
        }
        .onAppear {
            if !isShareExport && mayContainMath {
                KaTeXRenderEngine.shared.prewarmIfNeeded()
            }
        }
        .modifier(OptionalInternalImageCoverModifier(
            isEnabled: onImageTap == nil,
            previewImage: $internalPreviewImage
        ))
        .environment(\.openURL, OpenURLAction { url in
            if let copyEntry = InlineCopyActionRegistry.shared.resolve(url) {
                performInlineCopy(copyEntry)
                return .handled
            }
            if InlineCopyActionRegistry.isInternalCopyURL(url) {
                return .handled
            }
            parentOpenURL(url)
            return .handled
        })
    }

    @ViewBuilder
    private func renderBlock(_ block: MarkdownBlock, isStreamingTail: Bool, bodyScale: CGFloat, codeScale: CGFloat) -> some View {
        switch block {
        case .frontmatter(_, let rawContent, let lineCount):
            FrontmatterCollapseView(content: rawContent, lineCount: lineCount)
            
        case .heading(_, let level, let text):
            headingView(level: level, text: text, bodyScale: bodyScale, isStreaming: isStreamingTail)
            
        case .divider:
            Divider()
                .background(Color.secondary.opacity(0.3))
                .padding(.vertical, 4)
            
        case .codeBlock(_, let lang, let code):
            let primaryLang = lang
                .trimmingCharacters(in: .whitespaces)
                .split(whereSeparator: { $0.isWhitespace })
                .first
                .map { String($0).lowercased() } ?? ""
            if primaryLang == "mermaid" {
                if isShareExport {
                    shareExportPlaceholder(String(localized: "Mermaid 图表，请在 App 中查看"))
                } else {
                    MermaidDiagramView(code: code, isStreaming: isStreamingTail)
                        .background(ChatMediaMarker(id: block.id, source: code))
                }
            } else if primaryLang == "math" || primaryLang == "katex" {
                switch LaTeXDocumentConverter.classifyLatexCodeBlock(code) {
                case .pureFormula(let latex):
                    MathBlockView(latex: latex, bodyScale: bodyScale, isStreaming: isStreamingTail)
                        .background(ChatMediaMarker(id: block.id, source: latex))
                case .documentWithMath:
                    if isShareExport {
                        let lines = code.split(separator: "\n", omittingEmptySubsequences: false).count
                        shareExportPlaceholder(String(localized: "代码块（\(lines) 行），请在 App 中查看", locale: AppUILanguage.westernDigitLocale))
                    } else {
                        LatexCodeBlockView(
                            lang: primaryLang,
                            code: code,
                            kind: .documentWithMath,
                            bodyScale: bodyScale,
                            codeScale: codeScale,
                            isStreaming: isStreamingTail,
                            onImageTap: onImageTap
                        )
                    }
                case .plainCode:
                    if isShareExport {
                        let lines = code.split(separator: "\n", omittingEmptySubsequences: false).count
                        shareExportPlaceholder(String(localized: "代码块（\(lines) 行），请在 App 中查看", locale: AppUILanguage.westernDigitLocale))
                    } else {
                        codeBlockView(lang: lang, code: code, codeScale: codeScale, isStreaming: isStreamingTail)
                    }
                }
            } else if primaryLang == "latex" || primaryLang == "tex" {
                switch LaTeXDocumentConverter.classifyLatexCodeBlock(code) {
                case .pureFormula(let latex):
                    if isShareExport {
                        MathBlockView(latex: latex, bodyScale: bodyScale, isStreaming: false)
                    } else {
                        LatexCodeBlockView(
                            lang: primaryLang,
                            code: code,
                            kind: .pureFormula(latex: latex),
                            bodyScale: bodyScale,
                            codeScale: codeScale,
                            isStreaming: isStreamingTail,
                            onImageTap: onImageTap
                        )
                    }
                case .documentWithMath:
                    if isShareExport {
                        let lines = code.split(separator: "\n", omittingEmptySubsequences: false).count
                        shareExportPlaceholder(String(localized: "代码块（\(lines) 行），请在 App 中查看", locale: AppUILanguage.westernDigitLocale))
                    } else {
                        LatexCodeBlockView(
                            lang: primaryLang,
                            code: code,
                            kind: .documentWithMath,
                            bodyScale: bodyScale,
                            codeScale: codeScale,
                            isStreaming: isStreamingTail,
                            onImageTap: onImageTap
                        )
                    }
                case .plainCode:
                    if isShareExport {
                        let lines = code.split(separator: "\n", omittingEmptySubsequences: false).count
                        shareExportPlaceholder(String(localized: "代码块（\(lines) 行），请在 App 中查看", locale: AppUILanguage.westernDigitLocale))
                    } else {
                        codeBlockView(lang: lang, code: code, codeScale: codeScale, isStreaming: isStreamingTail)
                    }
                }
            } else if isShareExport {
                let lines = code.split(separator: "\n", omittingEmptySubsequences: false).count
                shareExportPlaceholder(String(localized: "代码块（\(lines) 行），请在 App 中查看", locale: AppUILanguage.westernDigitLocale))
            } else {
                codeBlockView(lang: lang, code: code, codeScale: codeScale, isStreaming: isStreamingTail)
            }
            
        case .mathBlock(_, let latex):
            MathBlockView(latex: latex, bodyScale: bodyScale, isStreaming: isStreamingTail)
                .background(ChatMediaMarker(id: block.id, source: latex))
            
        case .table(_, let headers, let rows, let alignments):
            let columns = max(headers.count, rows.map(\.count).max() ?? 0)
            if isShareExport && (columns >= 4 || rows.count > 12) {
                shareExportPlaceholder(String(localized: "表格（\(rows.count) 行 × \(columns) 列），请在 App 中查看", locale: AppUILanguage.westernDigitLocale))
            } else {
                tableView(headers: headers, rows: rows, alignments: alignments, bodyScale: bodyScale, isStreaming: isStreamingTail)
            }
            
        case .list(_, let items, let indents):
            listView(items: items, indents: indents, bodyScale: bodyScale, isStreaming: isStreamingTail)
            
        case .orderedList(_, let startIndex, let items):
            orderedListView(startIndex: startIndex, items: items, bodyScale: bodyScale, isStreaming: isStreamingTail)
            
        case .alert(let id, let type, let alertContent):
            alertView(type: type, content: alertContent, scopeId: id, isStreaming: isStreamingTail)
            
        case .blockquote(let id, let quoteContent):
            blockquoteView(content: quoteContent, scopeId: id, isStreaming: isStreamingTail)

        case .details(let id, let summary, let detailsContent, let isOpen, _):
            detailsView(
                blockId: id,
                summary: summary,
                content: detailsContent,
                defaultOpen: isOpen,
                bodyScale: bodyScale,
                isStreaming: isStreamingTail
            )
            
        case .paragraph(_, let text):
            paragraphView(text: text, size: 15 * bodyScale, isStreaming: isStreamingTail)
            
        case .image(_, let alt, let url):
            markdownImageView(alt: alt, urlString: url)
                .background(ChatMediaMarker(id: block.id, source: url))
            
        case .agentEmbed(_, let src):
            if isShareExport {
                shareExportPlaceholder(String(localized: "交互内容，请在 App 中查看"))
            } else {
                AgentEmbedView(src: src)
                    .background(ChatMediaMarker(id: block.id, source: src))
            }

        case .pluginCard(_, let catalogId):
            if isShareExport {
                shareExportPlaceholder(String(localized: "推荐插件：\(catalogId)，请在 App 中查看"))
            } else {
                PluginCardBlockView(
                    catalogId: catalogId,
                    conversationId: currentCascadeId,
                    browserCascadeId: rootBrowserCascadeId ?? currentCascadeId
                )
                    .background(ChatMediaMarker(id: block.id, source: catalogId))
            }

        case .automationCard(_, let sidecarId):
            if isShareExport {
                shareExportPlaceholder("\(String(localized: "定时自动化"))：\(sidecarId)")
            } else {
                AutomationCardBlockView(sidecarId: sidecarId)
                    .background(ChatMediaMarker(id: block.id, source: sidecarId))
            }
            
        case .carousel(_, let slides):
            if isShareExport {
                shareExportPlaceholder(String(localized: "图片轮播（\(slides.count) 张），请在 App 中查看", locale: AppUILanguage.westernDigitLocale))
            } else {
                MarkdownCarouselView(slides: slides, onImageTap: { url in
                    handleImageTap(url: url)
                })
                .background(ChatMediaMarker(id: block.id, source: "carousel"))
            }
        }
    }
}

private struct ChatMediaMarker: View {
    let id: String
    let source: String
    @Environment(\.chatReadingRow) private var row
    @Environment(\.isShareExport) private var isShareExport

    var body: some View {
        if let row, !isShareExport {
            // Block ordinals can repeat between inline thinking and the answer.
            // Bookmarks are process-local and need not retain URLs or large bodies.
            ChatMediaFrameProbe(row: row, blockID: "\(id):\(source.hashValue)")
        }
    }
}

/// 通过 `Equatable` 隔离单个 Markdown 块：流式吐字时，上方已完成的表格、引用块、代码块、标题与段落
/// 全部跳过 SwiftUI body 重求值与 AutoTableLayout 重测，仅重绘末尾正在增长的单个块。
private struct EquatableMarkdownBlock<Content: View>: View, Equatable {
    let block: MarkdownBlock
    let isStreamingTail: Bool
    let bodyScale: CGFloat
    let codeScale: CGFloat
    let colorScheme: ColorScheme
    let isShareExport: Bool
    let shareCardUseNord: Bool?
    let shareCardThemeID: String?
    let currentCascadeId: String?
    let rootBrowserCascadeId: String?
    let markdownAvailableWidth: CGFloat?
    let inlineSelectionEnabled: Bool
    @ViewBuilder let content: () -> Content

    static func == (lhs: Self, rhs: Self) -> Bool {
        lhs.block == rhs.block
            && lhs.isStreamingTail == rhs.isStreamingTail
            && lhs.bodyScale == rhs.bodyScale
            && lhs.codeScale == rhs.codeScale
            && lhs.colorScheme == rhs.colorScheme
            && lhs.isShareExport == rhs.isShareExport
            && lhs.shareCardUseNord == rhs.shareCardUseNord
            && lhs.shareCardThemeID == rhs.shareCardThemeID
            && lhs.currentCascadeId == rhs.currentCascadeId
            && lhs.rootBrowserCascadeId == rhs.rootBrowserCascadeId
            && lhs.markdownAvailableWidth == rhs.markdownAvailableWidth
            && lhs.inlineSelectionEnabled == rhs.inlineSelectionEnabled
    }

    var body: some View {
        content()
    }
}

enum PluginCardAuthTarget: Equatable, Sendable {
    case pluginAuth(plugin: String, provider: String, label: String)
    case mcpOAuth(serverName: String, label: String)
}

enum PluginCardResolvedState: Equatable, Sendable {
    case notInstalled
    case installedReady(displayName: String?)
    case installedNeedsReview(displayName: String?)
    case installedDisabled(displayName: String?, blockedByOrg: Bool)
    case installedNeedsAuth(displayName: String?, action: PluginCardAuthTarget?, reason: String?)
}

@MainActor
final class PluginCardCatalogCache {
    static let shared = PluginCardCatalogCache()

    private struct CacheEntry {
        let baseURL: String
        let fetchedAt: Date
        let response: CascadePluginsResponse
    }

    private let ttl: TimeInterval = 20
    private var cache: CacheEntry?
    private var inFlightBaseURL: String?
    private var inFlightTask: Task<CascadePluginsResponse, Error>?

    func fetch(baseURL: URL, forceRefresh: Bool = false) async throws -> CascadePluginsResponse {
        let key = baseURL.absoluteString
        if !forceRefresh,
           let entry = cache,
           entry.baseURL == key,
           Date().timeIntervalSince(entry.fetchedAt) < ttl {
            return entry.response
        }
        if !forceRefresh,
           let existing = inFlightTask,
           inFlightBaseURL == key {
            return try await existing.value
        }
        let task = Task<CascadePluginsResponse, Error> {
            try await APIClient.shared.fetchPlugins(baseURL: baseURL)
        }
        inFlightBaseURL = key
        inFlightTask = task
        do {
            let resp = try await task.value
            if inFlightBaseURL == key {
                cache = CacheEntry(baseURL: key, fetchedAt: Date(), response: resp)
                inFlightTask = nil
                inFlightBaseURL = nil
            }
            return resp
        } catch {
            if inFlightBaseURL == key {
                inFlightTask = nil
                inFlightBaseURL = nil
            }
            throw error
        }
    }

    func invalidate() {
        cache = nil
        inFlightTask?.cancel()
        inFlightTask = nil
        inFlightBaseURL = nil
    }

    static func resolveState(catalogId: String, from response: CascadePluginsResponse) -> PluginCardResolvedState {
        let normalizedTarget = catalogId.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !normalizedTarget.isEmpty else { return .notInstalled }

        let targetSlug = lastSegment(normalizedTarget)
        let targetIsSkill = normalizedTarget.contains("/skill/")
        let targetIsPlugin = normalizedTarget.contains("/plugin/")

        // 1. Exact catalogId / id match first, then kind-aware slug match.
        var matched: CascadePluginItem?
        for item in response.plugins {
            let itemCatalog = (item.catalogId ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            let itemId = item.id.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            if (!itemCatalog.isEmpty && itemCatalog == normalizedTarget) || itemId == normalizedTarget {
                matched = item
                break
            }
        }
        if matched == nil && !targetSlug.isEmpty {
            for item in response.plugins {
                let kindLower = (item.kind ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
                if targetIsSkill && kindLower != "skill" { continue }
                if targetIsPlugin && kindLower == "skill" { continue }

                let itemCatalogSlug = lastSegment((item.catalogId ?? "").lowercased())
                let itemIdSlug = lastSegment(item.id.lowercased())
                let itemNameLower = item.name.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
                if itemCatalogSlug == targetSlug || itemIdSlug == targetSlug || itemNameLower == targetSlug {
                    matched = item
                    break
                }
            }
        }

        guard let plugin = matched, plugin.installed else {
            return .notInstalled
        }

        let displayName = plugin.name.trimmingCharacters(in: .whitespacesAndNewlines)
        let effectiveDisplayName = displayName.isEmpty ? nil : displayName

        if plugin.blockedByOrgPolicy {
            return .installedDisabled(displayName: effectiveDisplayName, blockedByOrg: true)
        }
        if plugin.needsReview {
            return .installedNeedsReview(displayName: effectiveDisplayName)
        }
        if !plugin.enabled {
            return .installedDisabled(displayName: effectiveDisplayName, blockedByOrg: false)
        }

        // 2. Check Gateway-enriched authStatus (covers both ListPluginAuthProviders and plugin MCP OAuth).
        let authStatus = (plugin.authStatus ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if authStatus == "needs_auth" {
            let label = effectiveDisplayName ?? (targetSlug.isEmpty ? catalogId : targetSlug)
            let actionKind = (plugin.authAction ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            let authTarget: PluginCardAuthTarget?
            if actionKind == "mcp_oauth",
               let srv = plugin.authMcpServer?.trimmingCharacters(in: .whitespacesAndNewlines),
               !srv.isEmpty {
                authTarget = .mcpOAuth(serverName: srv, label: label)
            } else if actionKind == "plugin_auth" {
                let pKey = (plugin.authPlugin?.trimmingCharacters(in: .whitespacesAndNewlines)).flatMap { $0.isEmpty ? nil : $0 } ?? plugin.id
                let provKey = (plugin.authProvider?.trimmingCharacters(in: .whitespacesAndNewlines)).flatMap { $0.isEmpty ? nil : $0 } ?? pKey
                authTarget = .pluginAuth(plugin: pKey, provider: provKey, label: label)
            } else {
                authTarget = nil
            }
            let reason = plugin.authReason?.trimmingCharacters(in: .whitespacesAndNewlines)
            return .installedNeedsAuth(
                displayName: effectiveDisplayName,
                action: authTarget,
                reason: (reason?.isEmpty == false) ? reason : nil
            )
        }

        // 3. Backward-compatible fallback for older gateways (<= v1.3.5) that omit plugin.authStatus.
        let pluginKeys: Set<String> = Set([
            plugin.id.lowercased(),
            lastSegment(plugin.id.lowercased()),
            (plugin.catalogId ?? "").lowercased(),
            lastSegment((plugin.catalogId ?? "").lowercased()),
            plugin.name.lowercased(),
            targetSlug,
        ].filter { !$0.isEmpty })

        for prov in response.providers {
            let pvPlugin = prov.plugin.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            let pvPrefix = prov.id.split(separator: ":").first.map(String.init)?.lowercased() ?? ""
            let matches = (!pvPlugin.isEmpty && pluginKeys.contains(pvPlugin)) || (!pvPrefix.isEmpty && pluginKeys.contains(pvPrefix))
            if matches && (prov.needsAuth || !prov.signedIn) {
                let pKey = prov.plugin.isEmpty ? plugin.id : prov.plugin
                let provKey = prov.provider.isEmpty ? prov.id : prov.provider
                let label = prov.name.isEmpty ? (effectiveDisplayName ?? pKey) : prov.name
                let reason = prov.needsAuthReason?.trimmingCharacters(in: .whitespacesAndNewlines)
                return .installedNeedsAuth(
                    displayName: effectiveDisplayName,
                    action: .pluginAuth(plugin: pKey, provider: provKey, label: label),
                    reason: (reason?.isEmpty == false) ? reason : nil
                )
            }
        }

        return .installedReady(displayName: effectiveDisplayName)
    }

    private static func lastSegment(_ raw: String) -> String {
        let trimmed = raw.trimmingCharacters(in: CharacterSet(charactersIn: "/\\ "))
        guard !trimmed.isEmpty else { return "" }
        if let idx = trimmed.lastIndex(where: { $0 == "/" || $0 == "\\" }) {
            return String(trimmed[trimmed.index(after: idx)...]).trimmingCharacters(in: .whitespacesAndNewlines)
        }
        return trimmed
    }
}

private struct PluginCardOAuthContext: Identifiable {
    let id = UUID()
    let title: String
    let authUrl: String
    let isLoopbackCallback: Bool
    let mcpServerName: String?
}

private struct PluginCardBlockView: View {
    let catalogId: String
    let conversationId: String?
    let browserCascadeId: String?

    @State private var isInstalling = false
    @State private var isStartingAuth = false
    @State private var resolvedState: PluginCardResolvedState = .notInstalled
    @State private var statusText: String? = nil
    @State private var oauthContext: PluginCardOAuthContext? = nil

    private var accentColor: Color {
        switch resolvedState {
        case .notInstalled: return .blue
        case .installedReady: return .green
        case .installedNeedsReview: return .orange
        case .installedNeedsAuth: return .orange
        case .installedDisabled(_, let blockedByOrg): return blockedByOrg ? .orange : .secondary
        }
    }

    private var defaultSubtitle: String {
        switch resolvedState {
        case .notInstalled:
            return String(localized: "来自插件市场，安装后自动续聊恢复任务。")
        case .installedReady:
            return String(localized: "插件已安装并就绪。")
        case .installedNeedsReview:
            return String(localized: "插件已暂停待审核，请在桌面端确认并启用。")
        case .installedDisabled(_, let blockedByOrg):
            return blockedByOrg
                ? String(localized: "该插件已被组织策略禁用。")
                : String(localized: "插件已安装但已禁用，请前往插件管理启用。")
        case .installedNeedsAuth(_, _, let reason):
            if let reason, !reason.isEmpty {
                return reason
            }
            return String(localized: "插件已安装，需完成账号授权后方可使用。")
        }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                Image(systemName: "puzzlepiece.extension.fill")
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundColor(accentColor)

                Text(catalogId)
                    .font(.system(size: 13.5, weight: .bold, design: .monospaced))
                    .foregroundColor(.primary)
                    .lineLimit(1)

                Spacer()

                actionView
            }

            Text(statusText ?? defaultSubtitle)
                .font(.system(size: 12))
                .foregroundColor(.secondary)
        }
        .padding(12)
        .background(accentColor.opacity(0.08))
        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .stroke(accentColor.opacity(0.28), lineWidth: 0.8)
        )
        .task(id: catalogId) {
            await refreshPluginStatus(forceRefresh: false)
        }
        .sheet(item: $oauthContext) { ctx in
            OAuthHybridSheet(
                title: ctx.title,
                authUrl: ctx.authUrl,
                isLoopbackCallback: ctx.isLoopbackCallback,
                mcpServerName: ctx.mcpServerName,
                cascadeId: browserCascadeId ?? conversationId,
                onCompleted: {
                    Task {
                        statusText = nil
                        PluginCardCatalogCache.shared.invalidate()
                        await refreshPluginStatus(forceRefresh: true)
                    }
                }
            )
        }
    }

    @ViewBuilder
    private var actionView: some View {
        switch resolvedState {
        case .installedReady:
            Label("已安装", systemImage: "checkmark.circle.fill")
                .font(.system(size: 12, weight: .semibold))
                .foregroundColor(.green)

        case .installedNeedsReview:
            Label(String(localized: "待审核"), systemImage: "exclamationmark.shield.fill")
                .font(.system(size: 12, weight: .semibold))
                .foregroundColor(.orange)

        case .installedDisabled(_, let blockedByOrg):
            Label(blockedByOrg ? String(localized: "组织禁用") : String(localized: "已禁用"), systemImage: blockedByOrg ? "lock.fill" : "pause.circle.fill")
                .font(.system(size: 12, weight: .semibold))
                .foregroundColor(blockedByOrg ? .orange : .secondary)

        case .installedNeedsAuth(_, let action, _):
            if let action {
                Button(action: { startAuth(action) }) {
                    if isStartingAuth {
                        ProgressView().controlSize(.small)
                    } else {
                        Text("去授权登录")
                            .font(.system(size: 12, weight: .semibold))
                    }
                }
                .buttonStyle(.borderedProminent)
                .tint(.orange)
                .controlSize(.small)
                .disabled(isStartingAuth)
            } else {
                Label("待登录", systemImage: "person.badge.key.fill")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundColor(.orange)
            }

        case .notInstalled:
            Button(action: install) {
                if isInstalling {
                    ProgressView().controlSize(.small)
                } else {
                    Text("一键安装")
                        .font(.system(size: 12, weight: .semibold))
                }
            }
            .buttonStyle(.borderedProminent)
            .controlSize(.small)
            .disabled(isInstalling)
        }
    }

    private func refreshPluginStatus(forceRefresh: Bool) async {
        guard let baseURL = AppSettings.shared.gatewayURL ?? AppSettings.shared.serverURL else { return }
        guard let resp = try? await PluginCardCatalogCache.shared.fetch(baseURL: baseURL, forceRefresh: forceRefresh) else {
            return
        }
        let nextState = PluginCardCatalogCache.resolveState(catalogId: catalogId, from: resp)
        resolvedState = nextState
        if case .installedNeedsAuth = nextState {
            statusText = nil
        }
    }

    private func startAuth(_ target: PluginCardAuthTarget) {
        guard let baseURL = AppSettings.shared.gatewayURL ?? AppSettings.shared.serverURL else {
            statusText = String(localized: "未连接网关")
            return
        }
        isStartingAuth = true
        statusText = nil
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        Task {
            defer { isStartingAuth = false }
            do {
                switch target {
                case .pluginAuth(let plugin, let provider, let label):
                    let resp = try await APIClient.shared.startPluginAuthSignIn(
                        plugin: plugin,
                        provider: provider,
                        baseURL: baseURL
                    )
                    if let authUrl = resp.authUrl?.trimmingCharacters(in: .whitespacesAndNewlines), !authUrl.isEmpty {
                        oauthContext = PluginCardOAuthContext(
                            title: label,
                            authUrl: authUrl,
                            isLoopbackCallback: resp.isLoopbackCallback ?? false,
                            mcpServerName: nil
                        )
                    } else {
                        statusText = String(localized: "未获取到授权链接，请前往插件管理或电脑端完成登录。")
                    }

                case .mcpOAuth(let serverName, let label):
                    let resp = try await APIClient.shared.startMcpOAuth(serverName: serverName, baseURL: baseURL)
                    if let authUrl = resp.authUrl?.trimmingCharacters(in: .whitespacesAndNewlines), !authUrl.isEmpty {
                        oauthContext = PluginCardOAuthContext(
                            title: label,
                            authUrl: authUrl,
                            isLoopbackCallback: resp.isLoopbackCallback ?? false,
                            mcpServerName: serverName
                        )
                    } else {
                        statusText = String(localized: "未获取到授权链接，请前往插件管理或电脑端完成登录。")
                    }
                }
            } catch {
                statusText = error.localizedDescription
            }
        }
    }

    private func install() {
        guard let baseURL = AppSettings.shared.gatewayURL ?? AppSettings.shared.serverURL else {
            statusText = String(localized: "未连接网关")
            return
        }
        isInstalling = true
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        Task {
            do {
                let resp = try await APIClient.shared.installPlugin(
                    id: catalogId,
                    conversationId: conversationId,
                    autoResume: true,
                    baseURL: baseURL
                )
                if resp.isSuccess {
                    PluginCardCatalogCache.shared.invalidate()
                    resolvedState = .installedReady(displayName: nil)
                    statusText = resp.resumed == true ? String(localized: "插件已安装，已自动续接当前对话。") : String(localized: "插件安装成功。")
                    UINotificationFeedbackGenerator().notificationOccurred(.success)
                    await refreshPluginStatus(forceRefresh: true)
                } else {
                    let msg = resp.message?.trimmingCharacters(in: .whitespacesAndNewlines)
                    statusText = String(localized: "安装失败: \((msg?.isEmpty == false ? msg! : String(localized: "安装插件失败")))")
                }
            } catch {
                statusText = String(localized: "安装失败: \(error.localizedDescription)")
            }
            isInstalling = false
        }
    }
}

@MainActor
final class AutomationCardCatalogCache {
    static let shared = AutomationCardCatalogCache()

    private struct CacheEntry {
        let baseURL: String
        let fetchedAt: Date
        let response: AutomationsResponse
    }

    private let ttl: TimeInterval = 15
    private var cache: CacheEntry?
    private var inFlightBaseURL: String?
    private var inFlightTask: Task<AutomationsResponse, Error>?

    func fetch(baseURL: URL, forceRefresh: Bool = false) async throws -> AutomationsResponse {
        let key = baseURL.absoluteString
        if !forceRefresh,
           let entry = cache,
           entry.baseURL == key,
           Date().timeIntervalSince(entry.fetchedAt) < ttl {
            return entry.response
        }
        if !forceRefresh,
           let existing = inFlightTask,
           inFlightBaseURL == key {
            return try await existing.value
        }
        let task = Task<AutomationsResponse, Error> {
            try await APIClient.shared.fetchAutomations(baseURL: baseURL)
        }
        inFlightBaseURL = key
        inFlightTask = task
        do {
            let resp = try await task.value
            if inFlightBaseURL == key {
                cache = CacheEntry(baseURL: key, fetchedAt: Date(), response: resp)
                inFlightTask = nil
                inFlightBaseURL = nil
            }
            return resp
        } catch {
            if inFlightBaseURL == key {
                inFlightTask = nil
                inFlightBaseURL = nil
            }
            throw error
        }
    }

    func invalidate() {
        cache = nil
        inFlightTask?.cancel()
        inFlightTask = nil
        inFlightBaseURL = nil
    }
}

private struct AutomationCardBlockView: View {
    let sidecarId: String

    @State private var sidecar: AutomationSidecarItem? = nil
    @State private var allEvents: [AutomationEventItem] = []
    @State private var isEnabling = false
    @State private var statusText: String? = nil
    @State private var showDetailSheet = false

    private var accentColor: Color {
        guard let item = sidecar else { return .indigo }
        if item.status.lowercased() == "error" { return .orange }
        return item.isRunning ? .green : .indigo
    }

    private var titleText: String {
        if let name = sidecar?.name.trimmingCharacters(in: .whitespacesAndNewlines), !name.isEmpty {
            return name
        }
        return sidecarId
    }

    private var subtitleText: String {
        if let statusText, !statusText.isEmpty { return statusText }
        if let desc = sidecar?.description?.trimmingCharacters(in: .whitespacesAndNewlines), !desc.isEmpty {
            return desc
        }
        if let prompt = sidecar?.prompt?.trimmingCharacters(in: .whitespacesAndNewlines), !prompt.isEmpty {
            return prompt
        }
        return String(localized: "定时自动化任务，点击查看详情或直接启用。")
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                Image(systemName: "clock.badge.checkmark")
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundColor(accentColor)

                Text(titleText)
                    .font(.system(size: 13.5, weight: .bold))
                    .foregroundColor(.primary)
                    .lineLimit(1)

                Spacer(minLength: 6)

                HStack(spacing: 6) {
                    if let item = sidecar, !item.isRunning {
                        Button(action: enableAutomation) {
                            if isEnabling {
                                ProgressView().controlSize(.small)
                            } else {
                                Text(String(localized: "立即启用"))
                                    .font(.system(size: 12, weight: .semibold))
                            }
                        }
                        .buttonStyle(.borderedProminent)
                        .tint(.indigo)
                        .controlSize(.small)
                        .disabled(isEnabling)
                    } else if sidecar?.isRunning == true {
                        Label(String(localized: "已启用"), systemImage: "checkmark.circle.fill")
                            .font(.system(size: 11.5, weight: .semibold))
                            .foregroundColor(.green)
                    }

                    if sidecar != nil {
                        Button(action: { showDetailSheet = true }) {
                            Text(String(localized: "查看详情"))
                                .font(.system(size: 12, weight: .semibold))
                        }
                        .buttonStyle(.bordered)
                        .controlSize(.small)
                    }
                }
            }

            Text(subtitleText)
                .font(.system(size: 12))
                .foregroundColor(.secondary)
                .lineLimit(2)

            if let item = sidecar {
                let cron = (item.cronExpression ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                let tz = (item.timeZone ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                let model = (item.model ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                if !cron.isEmpty || !tz.isEmpty || !model.isEmpty {
                    HStack(spacing: 6) {
                        if !cron.isEmpty {
                            metaChip(cron, monospaced: true)
                        }
                        if !tz.isEmpty {
                            metaChip(tz, monospaced: false)
                        }
                        if !model.isEmpty {
                            metaChip(model, monospaced: false)
                        }
                    }
                }
            }
        }
        .padding(12)
        .background(accentColor.opacity(0.08))
        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .stroke(accentColor.opacity(0.28), lineWidth: 0.8)
        )
        .task(id: sidecarId) {
            await loadAutomation(forceRefresh: false)
        }
        .sheet(isPresented: $showDetailSheet) {
            if let item = sidecar {
                NavigationStack {
                    AutomationDetailView(
                        sidecar: item,
                        allEvents: allEvents,
                        initialEditPrompt: false,
                        onRefresh: {
                            AutomationCardCatalogCache.shared.invalidate()
                            await loadAutomation(forceRefresh: true)
                        },
                        onDeleted: {
                            AutomationCardCatalogCache.shared.invalidate()
                            sidecar = nil
                            showDetailSheet = false
                        },
                        onSelectConversation: nil
                    )
                }
            }
        }
    }

    private func metaChip(_ text: String, monospaced: Bool) -> some View {
        Text(text)
            .font(monospaced ? .system(size: 10.5, weight: .medium, design: .monospaced) : .system(size: 10.5, weight: .medium))
            .foregroundColor(.secondary)
            .lineLimit(1)
            .padding(.horizontal, 6)
            .padding(.vertical, 2)
            .background(Color(uiColor: .tertiarySystemFill))
            .clipShape(Capsule())
    }

    private func loadAutomation(forceRefresh: Bool) async {
        guard let baseURL = AppSettings.shared.gatewayURL ?? AppSettings.shared.serverURL else { return }
        guard let resp = try? await AutomationCardCatalogCache.shared.fetch(baseURL: baseURL, forceRefresh: forceRefresh) else {
            return
        }
        allEvents = resp.events
        let target = sidecarId.trimmingCharacters(in: .whitespacesAndNewlines)
        sidecar = resp.automations.first(where: { $0.id == target || $0.name == target })
    }

    private func enableAutomation() {
        guard let baseURL = AppSettings.shared.gatewayURL ?? AppSettings.shared.serverURL else {
            statusText = String(localized: "未连接网关")
            return
        }
        isEnabling = true
        statusText = nil
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        Task {
            defer { isEnabling = false }
            do {
                try await APIClient.shared.manageAutomation(action: "start", sidecarId: sidecarId, baseURL: baseURL)
                AutomationCardCatalogCache.shared.invalidate()
                await loadAutomation(forceRefresh: true)
                UINotificationFeedbackGenerator().notificationOccurred(.success)
            } catch {
                statusText = error.localizedDescription
            }
        }
    }
}

private struct OptionalInternalImageCoverModifier: ViewModifier {
    let isEnabled: Bool
    @Binding var previewImage: IdentifiableImage?

    @ViewBuilder
    func body(content: Content) -> some View {
        if isEnabled {
            content.fullScreenCover(item: $previewImage) { item in
                ImageViewerSheet(item: item)
                    .presentationBackground(.clear)
                    .ignoresSafeArea()
            }
        } else {
            content
        }
    }
}
