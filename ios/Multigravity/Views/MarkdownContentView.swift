import SwiftUI

private struct CurrentCascadeIdKey: EnvironmentKey {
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

extension EnvironmentValues {
    public var currentCascadeId: String? {
        get { self[CurrentCascadeIdKey.self] }
        set { self[CurrentCascadeIdKey.self] = newValue }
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
}

public struct MarkdownContentView: View {
    public let content: String
    public let isStreaming: Bool
    public let onImageTap: ((URL) -> Void)?
    let blocks: [MarkdownBlock]
    
    @State var internalPreviewImage: IdentifiableImage? = nil
    @Environment(\.colorScheme) var colorScheme
    @Environment(\.isShareExport) var isShareExport
    @Environment(\.shareCardUseNord) var shareCardUseNord
    @Environment(\.shareCardThemeID) var shareCardThemeID
    @Environment(\.currentCascadeId) var currentCascadeId
    @Environment(\.markdownAvailableWidth) var markdownAvailableWidth
    @Environment(\.markdownFontScaleMultiplier) var markdownFontScaleMultiplier
    @Environment(\.markdownBlockSpacing) var markdownBlockSpacing
    @Environment(\.markdownAllowLazyBlockStack) var markdownAllowLazyBlockStack
    @Environment(\.openURL) private var parentOpenURL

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
    
    private var isOversizedStaticMessage: Bool {
        !isShareExport && !isStreaming && (blocks.count >= 24 || content.utf16.count >= 28_000)
    }

    private var shouldUseLazyBlockStack: Bool {
        if isShareExport || isStreaming { return false }
        if markdownAllowLazyBlockStack && (blocks.count > 12 || content.utf16.count > 16_000) {
            return true
        }
        // Oversized static bubbles (e.g. 110KB torture payloads with dozens of code blocks / tables /
        // formulas) must virtualize offscreen blocks to avoid materializing hundreds of MB of Retina
        // backing stores at once; omit nested scrollTargetLayout so the outer chat anchor remains authoritative.
        return isOversizedStaticMessage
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

    @ViewBuilder
    private func renderAllBlocks(bodyScale: CGFloat, codeScale: CGFloat, lastBlockID: String?) -> some View {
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
                markdownAvailableWidth: markdownAvailableWidth
            ) {
                renderBlock(block, isStreamingTail: isTailStreaming, bodyScale: bodyScale, codeScale: codeScale)
            }
            .equatable()
        }
    }

    public var body: some View {
        let activeFontScale = fontScale
        let bodyScale = activeFontScale.bodyScale * markdownFontScaleMultiplier
        let codeScale = activeFontScale.codeScale * markdownFontScaleMultiplier
        let lastBlockID = isStreaming ? blocks.last?.id : nil
        Group {
            if shouldUseLazyBlockStack {
                if markdownAllowLazyBlockStack {
                    LazyVStack(alignment: .leading, spacing: markdownBlockSpacing) {
                        renderAllBlocks(bodyScale: bodyScale, codeScale: codeScale, lastBlockID: lastBlockID)
                    }
                    .scrollTargetLayout()
                } else {
                    LazyVStack(alignment: .leading, spacing: markdownBlockSpacing) {
                        renderAllBlocks(bodyScale: bodyScale, codeScale: codeScale, lastBlockID: lastBlockID)
                    }
                }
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
                }
            } else if primaryLang == "math" || primaryLang == "katex" {
                switch LaTeXDocumentConverter.classifyLatexCodeBlock(code) {
                case .pureFormula(let latex):
                    MathBlockView(latex: latex, bodyScale: bodyScale, isStreaming: isStreamingTail)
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
            
        case .alert(_, let type, let alertContent):
            alertView(type: type, content: alertContent, isStreaming: isStreamingTail)
            
        case .blockquote(_, let quoteContent):
            blockquoteView(content: quoteContent, isStreaming: isStreamingTail)
            
        case .paragraph(_, let text):
            paragraphView(text: text, size: 15 * bodyScale, isStreaming: isStreamingTail)
            
        case .image(_, let alt, let url):
            markdownImageView(alt: alt, urlString: url)
            
        case .agentEmbed(_, let src):
            if isShareExport {
                shareExportPlaceholder(String(localized: "交互内容，请在 App 中查看"))
            } else {
                AgentEmbedView(src: src)
            }

        case .pluginCard(_, let catalogId):
            if isShareExport {
                shareExportPlaceholder(String(localized: "推荐插件：\(catalogId)，请在 App 中查看"))
            } else {
                PluginCardBlockView(catalogId: catalogId, conversationId: currentCascadeId)
            }
            
        case .carousel(_, let slides):
            if isShareExport {
                shareExportPlaceholder(String(localized: "图片轮播（\(slides.count) 张），请在 App 中查看", locale: AppUILanguage.westernDigitLocale))
            } else {
                MarkdownCarouselView(slides: slides, onImageTap: { url in
                    handleImageTap(url: url)
                })
            }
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
    let markdownAvailableWidth: CGFloat?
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
            && lhs.markdownAvailableWidth == rhs.markdownAvailableWidth
    }

    var body: some View {
        content()
    }
}

private struct PluginCardBlockView: View {
    let catalogId: String
    let conversationId: String?

    @State private var isInstalling = false
    @State private var isInstalled = false
    @State private var statusText: String? = nil

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                Image(systemName: "puzzlepiece.extension.fill")
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundColor(.blue)

                Text(catalogId)
                    .font(.system(size: 13.5, weight: .bold, design: .monospaced))
                    .foregroundColor(.primary)
                    .lineLimit(1)

                Spacer()

                if isInstalled {
                    Label("已安装", systemImage: "checkmark.circle.fill")
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundColor(.green)
                } else {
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

            Text(statusText ?? String(localized: "来自插件市场，安装后自动续聊恢复任务。"))
                .font(.system(size: 12))
                .foregroundColor(.secondary)
        }
        .padding(12)
        .background(Color.blue.opacity(0.08))
        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .stroke(Color.blue.opacity(0.25), lineWidth: 0.8)
        )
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
                    isInstalled = true
                    statusText = resp.resumed == true ? String(localized: "插件已安装，已自动续接当前对话。") : String(localized: "插件安装成功。")
                    UINotificationFeedbackGenerator().notificationOccurred(.success)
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
