import SwiftUI
import Photos

extension MessageBubbleView {
    var fallbackAgentGalleryItems: [IdentifiableImage] {
        fallbackAgentImageURLs.compactMap { URL(string: $0) }.map { IdentifiableImage(url: $0) }
    }
    
    var agentMultiImageRow: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 6) {
                ForEach(Array(fallbackAgentGalleryItems.enumerated()), id: \.element.id) { index, item in
                    Button(action: {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        onPreviewGallery?(ImageGalleryData(items: fallbackAgentGalleryItems, initialIndex: index))
                    }) {
                        thumbnailView(for: item)
                    }
                    .buttonStyle(.plain)
                    .imageContextMenu(item: item) {
                        onPreviewGallery?(ImageGalleryData(items: fallbackAgentGalleryItems, initialIndex: index))
                    }
                }
            }
            .padding(.horizontal, 2)
            .padding(.bottom, 2)
        }
    }
    
    var displayedAgentContent: String {
        message.content
    }

    func displayedInlineThinking(_ raw: String) -> String {
        guard !showOriginalInlineThinking, AIAssistManager.shared.isStepDetailTranslateActive else {
            return raw
        }
        if let tr = translatedInlineThinking, !tr.isEmpty {
            return tr
        }
        if let cached = AIAssistManager.shared.cachedMarkdownProseTranslation(raw, kind: "thought") {
            return cached
        }
        return raw
    }

    @ViewBuilder
    private var sideQuestionFooterActionBar: some View {
        ViewThatFits(in: .horizontal) {
            HStack(spacing: 6) {
                if let onInsertToParent {
                    insertToParentPillButton(onInsert: onInsertToParent)
                }
                if let onPromoteToStandalone {
                    promoteToStandalonePillButton(onPromote: onPromoteToStandalone)
                }
                Spacer(minLength: 0)
            }

            VStack(alignment: .leading, spacing: 6) {
                if let onInsertToParent {
                    insertToParentPillButton(onInsert: onInsertToParent)
                }
                if let onPromoteToStandalone {
                    promoteToStandalonePillButton(onPromote: onPromoteToStandalone)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
    }

    @ViewBuilder
    private func insertToParentPillButton(onInsert: @escaping (String) -> Void) -> some View {
        Button {
            onInsert(agentPlainText)
        } label: {
            HStack(spacing: 4) {
                Image(systemName: "arrow.turn.down.left")
                    .flipsForRightToLeftLayoutDirection(true)
                    .font(.system(size: 10.5, weight: .semibold))
                Text("插入主对话")
                    .font(.system(size: 11.5, weight: .semibold))
                    .lineLimit(1)
            }
            .fixedSize(horizontal: true, vertical: false)
            .foregroundColor(.indigo)
            .padding(.horizontal, 10)
            .padding(.vertical, 5)
            .background(Color.indigo.opacity(0.10))
            .clipShape(Capsule())
        }
        .buttonStyle(.plain)
        .layoutPriority(1)
    }

    @ViewBuilder
    private func promoteToStandalonePillButton(onPromote: @escaping () -> Void) -> some View {
        Button {
            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
            onPromote()
        } label: {
            HStack(spacing: 4) {
                if isPromotingToStandalone {
                    ProgressView()
                        .controlSize(.mini)
                        .tint(.white)
                } else {
                    Image(systemName: "arrow.up.right.square")
                        .flipsForRightToLeftLayoutDirection(true)
                        .font(.system(size: 10, weight: .bold))
                }
                Text(isPromotingToStandalone ? String(localized: "转换中…") : String(localized: "转为独立对话"))
                    .font(.system(size: 11.5, weight: .semibold))
                    .lineLimit(1)
            }
            .fixedSize(horizontal: true, vertical: false)
            .foregroundColor(.white)
            .padding(.horizontal, 10)
            .padding(.vertical, 5)
            .background(Color.indigo)
            .clipShape(Capsule())
            .opacity(isPromoteDisabled ? 0.45 : 1.0)
        }
        .buttonStyle(.plain)
        .disabled(isPromoteDisabled)
        .layoutPriority(2)
    }

    var agentBubble: some View {
        let useInlineSelection = !isStreaming && !isShareExport
        let bubbleSideQuestionCallback: ((String) -> Void)? = {
            guard let onSideQuestionSelection, let stepIdx = message.effectiveStepIndex else { return nil }
            return { snippet in
                onSideQuestionSelection(stepIdx, snippet)
            }
        }()

        let coreBubble = VStack(alignment: .leading, spacing: 8) {
            if let think = message.thinking?.trimmingCharacters(in: .whitespacesAndNewlines), !think.isEmpty {
                let localizedThinkDur = DesktopToolSummaryFormatter.shortThinkingDuration(message.thinkingDuration)
                let hasInlineThinkTr = AIAssistManager.shared.isStepDetailTranslateActive
                    && (translatedInlineThinking != nil || AIAssistManager.shared.cachedMarkdownProseTranslation(think, kind: "thought") != nil)
                VStack(alignment: .leading, spacing: 0) {
                    Button {
                        withAnimation(.spring(response: 0.28, dampingFraction: 1.0)) {
                            isThinkingExpanded.toggle()
                        }
                    } label: {
                        HStack(spacing: 6) {
                            Image(systemName: "brain.head.profile")
                                .font(.system(size: 11, weight: .semibold))
                                .foregroundColor(.indigo)
                            Text(
                                DesktopToolSummaryFormatter.shortThinkingDuration(message.thinkingDuration)
                                    .map { String(localized: "已深度思考 · \($0)") }
                                    ?? String(localized: "已深度思考")
                            )
                                .font(.system(size: 11.5, weight: .medium))
                                .foregroundColor(.secondary)
                            Image(systemName: "chevron.down")
                                .font(.system(size: 9.5, weight: .semibold))
                                .foregroundColor(.secondary)
                                .rotationEffect(.degrees(isThinkingExpanded ? 180 : 0))
                        }
                        .padding(.horizontal, 10)
                        .padding(.vertical, 5)
                        .background(Color.indigo.opacity(0.08))
                        .clipShape(Capsule())
                    }
                    .buttonStyle(.plain)
                    .zIndex(2)

                    AccordionRevealContainer(isExpanded: isThinkingExpanded, topSpacing: 6) {
                        MarkdownContentView(content: displayedInlineThinking(think), isStreaming: isStreaming)
                            .environment(\.markdownFontScaleMultiplier, 0.82)
                            .environment(\.markdownBlockSpacing, 6)
                            .foregroundStyle(.secondary)
                            .textSelection(.enabled)
                            .padding(10)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .background(Color(uiColor: .tertiarySystemBackground))
                            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                            .contextMenu {
                                if hasInlineThinkTr {
                                    Button {
                                        showOriginalInlineThinking.toggle()
                                    } label: {
                                        Label(
                                            showOriginalInlineThinking ? String(localized: "查看译文") : String(localized: "查看原文"),
                                            systemImage: "character.bubble"
                                        )
                                    }
                                }
                            }
                    }
                    .zIndex(1)
                }
                .frame(maxWidth: .infinity, alignment: .topLeading)
                .chatStickyCollapsible(
                    id: "inline-think-\(message.id)",
                    title: DesktopToolSummaryFormatter.shortThinkingDuration(message.thinkingDuration)
                        .map { String(localized: "已深度思考 · \($0)") }
                        ?? String(localized: "已深度思考"),
                    scrollAnchorID: message.id,
                    depth: 0,
                    isExpanded: isThinkingExpanded,
                    onCollapse: {
                        withAnimation(.spring(response: 0.26, dampingFraction: 1.0)) {
                            isThinkingExpanded = false
                        }
                    }
                )
                .task(id: "\(message.id)|think|\(isThinkingExpanded)|\(isStreaming)|\(think.count)|\(AIAssistManager.shared.isStepDetailTranslateActive)") {
                    guard isThinkingExpanded,
                          AIAssistManager.shared.isStepDetailTranslateActive,
                          AIAssistManager.needsStepDetailTranslation(think) else { return }
                    if let cached = AIAssistManager.shared.cachedMarkdownProseTranslation(think, kind: "thought") {
                        translatedInlineThinking = cached
                    }
                    // Debounce while actively streaming so token-by-token growth does not fire
                    // uncacheable intermediate LLM requests on every delta.
                    if isStreaming {
                        try? await Task.sleep(nanoseconds: 2_500_000_000)
                        guard !Task.isCancelled else { return }
                    }
                    if let tr = await AIAssistManager.shared.translateMarkdownProseOnDemand(
                        think,
                        kind: "thought",
                        sourceModule: "ios.agent_inline_thought",
                        cascadeId: currentCascadeId
                    ) {
                        translatedInlineThinking = tr
                    }
                }
            }

            if !message.content.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                let shouldStabilizeBubbleWidth = isStreaming && (message.content.count >= 20 || message.content.contains("\n"))
                MarkdownContentView(content: displayedAgentContent, isStreaming: isStreaming, onImageTap: { url in
                    onPreviewGallery?(ImageGalleryData(url: url))
                })
                .environment(\.inlineSelectionEnabled, useInlineSelection)
                .environment(\.inlineSelectionQuoteAction, useInlineSelection ? onQuoteSelection : nil)
                .environment(\.inlineSelectionSideQuestionAction, useInlineSelection ? bubbleSideQuestionCallback : nil)
                .frame(maxWidth: shouldStabilizeBubbleWidth ? .infinity : nil, alignment: .leading)
                InlineGitHubPRPillsSection(content: message.content)
            }
            
            if fallbackAgentImageURLs.count == 1, let url = URL(string: fallbackAgentImageURLs[0]) {
                agentAsyncImageBubble(for: url, gallery: fallbackAgentGalleryItems, index: 0)
            } else if fallbackAgentImageURLs.count > 1 {
                agentMultiImageRow
            }
            
            if !message.artifacts.isEmpty {
                VStack(spacing: 8) {
                    ForEach(message.artifacts, id: \.uri) { artifact in
                        ArtifactPreviewCardView(artifact: artifact)
                    }
                }
                .padding(.top, 2)
            }

            if (onInsertToParent != nil || onPromoteToStandalone != nil),
               !displayedAgentContent.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                sideQuestionFooterActionBar
                    .padding(.top, 2)
            }
        }
        let innerHorizontalPadding = CGFloat(effectiveRailLayout.agentBubbleInnerHorizontalPadding)
        let previewMaxWidth: CGFloat = {
            if let avail = markdownAvailableWidth, avail.isFinite, avail > 0 {
                return avail + innerHorizontalPadding * 2
            }
            return min(520, max(240, UIScreen.main.bounds.width - 72))
        }()

        return coreBubble
            .padding(.horizontal, innerHorizontalPadding)
            .padding(.vertical, 12)
            .background(
                Color(uiColor: .secondarySystemBackground)
                    .onTapGesture {
                        InlineSelectionCoordinator.shared.clearActiveSelection()
                    }
            )
            .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
            .contentShape(.contextMenuPreview, RoundedRectangle(cornerRadius: 18, style: .continuous))
            .contextMenu {
                // 仅做轻量非空判断；绝不在 body / contextMenu 构建期同步执行 MarkdownPlainText.convert 全量二次解析，
                // 延迟至用户实际点击菜单项时按需转换。
                let hasAgentText = !displayedAgentContent.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                if hasAgentText, (onInsertToParent != nil || onPromoteToStandalone != nil) {
                    Section {
                        if let onInsertToParent {
                            Button {
                                InlineSelectionCoordinator.shared.clearActiveSelection()
                                onInsertToParent(agentPlainText)
                            } label: {
                                Label("插入主对话", systemImage: "arrow.uturn.backward")
                            }
                        }
                        if let onPromoteToStandalone {
                            Button {
                                InlineSelectionCoordinator.shared.clearActiveSelection()
                                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                                onPromoteToStandalone()
                            } label: {
                                Label(
                                    isPromotingToStandalone ? String(localized: "转换中…") : String(localized: "转为独立对话"),
                                    systemImage: "arrow.up.forward.square"
                                )
                            }
                            .disabled(isPromoteDisabled)
                        }
                    }
                }
                if hasAgentText, let onNarrate {
                    Section {
                        Button {
                            InlineSelectionCoordinator.shared.clearActiveSelection()
                            onNarrate(agentPlainText)
                        } label: {
                            Label("语音播报", systemImage: "speaker.wave.2")
                        }
                    }
                }

                if (onFork != nil && message.effectiveStepIndex != nil) || (hasAgentText && onAskBtw != nil) {
                    Section {
                        if let onFork, message.effectiveStepIndex != nil {
                            Button {
                                InlineSelectionCoordinator.shared.clearActiveSelection()
                                onFork(message)
                            } label: {
                                Label("分叉会话", systemImage: "arrow.triangle.branch")
                            }
                        }
                        if hasAgentText, let onAskBtw {
                            Button {
                                InlineSelectionCoordinator.shared.clearActiveSelection()
                                onAskBtw(message.effectiveStepIndex, agentPlainText)
                            } label: {
                                Label("旁路提问", systemImage: "questionmark.bubble")
                            }
                        }
                    }
                }

                if hasAgentText || !message.imageUrls.isEmpty {
                    Section {
                        if hasAgentText {
                            Button {
                                InlineSelectionCoordinator.shared.clearActiveSelection()
                                onPresentTextSelection?(BubbleTextSelectionPresentation(
                                    title: String(localized: "选择文本"),
                                    content: agentPlainText,
                                    markdownContent: displayedAgentContent,
                                    stepIndex: message.effectiveStepIndex,
                                    canQuote: true,
                                    canSideQuestion: onAskBtw != nil
                                ))
                            } label: {
                                Label("选择文本", systemImage: "selection.pin.in.out")
                            }
                            Button {
                                InlineSelectionCoordinator.shared.clearActiveSelection()
                                copyWholeText(agentPlainText)
                            } label: {
                                Label("复制全文", systemImage: "doc.on.doc")
                            }
                            if let onExportMarkdown {
                                Button {
                                    InlineSelectionCoordinator.shared.clearActiveSelection()
                                    onExportMarkdown(displayedAgentContent)
                                } label: {
                                    Label("导出MD", systemImage: "square.and.arrow.down")
                                }
                            }
                        }
                        if hasAgentText || !message.imageUrls.isEmpty {
                            shareLongImageButton
                        }
                    }
                }
            } preview: {
                // Render a clean pure-SwiftUI-Text preview (`inlineSelectionEnabled = false`) on demand
                // so tall bubbles whose top scrolled offscreen never exhibit blank `_UITextTiledLayer` tiles.
                agentContextMenuPreview(maxWidth: previewMaxWidth)
                    .environment(\.colorScheme, colorScheme)
            }
    }

    @ViewBuilder
    private func agentContextMenuPreview(maxWidth: CGFloat) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            if let think = message.thinking?.trimmingCharacters(in: .whitespacesAndNewlines), !think.isEmpty {
                HStack(spacing: 6) {
                    Image(systemName: "brain.head.profile")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundColor(.indigo)
                    Text(
                        DesktopToolSummaryFormatter.shortThinkingDuration(message.thinkingDuration)
                            .map { String(localized: "已深度思考 · \($0)") }
                            ?? String(localized: "已深度思考")
                    )
                    .font(.system(size: 11.5, weight: .medium))
                    .foregroundColor(.secondary)
                }
                .padding(.horizontal, 10)
                .padding(.vertical, 5)
                .background(Color.indigo.opacity(0.08))
                .clipShape(Capsule())
            }

            if !message.content.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                MarkdownContentView(content: displayedAgentContent, isStreaming: false)
                    .environment(\.inlineSelectionEnabled, false)
                    .environment(\.markdownAvailableWidth, max(120, maxWidth - 28))
            }

            if fallbackAgentImageURLs.count == 1, let url = URL(string: fallbackAgentImageURLs[0]) {
                agentAsyncImageBubble(for: url, gallery: fallbackAgentGalleryItems, index: 0)
            } else if fallbackAgentImageURLs.count > 1 {
                agentMultiImageRow
            }

            if !message.artifacts.isEmpty {
                VStack(spacing: 8) {
                    ForEach(message.artifacts, id: \.uri) { artifact in
                        ArtifactPreviewCardView(artifact: artifact)
                    }
                }
                .padding(.top, 2)
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
        .frame(maxWidth: maxWidth, alignment: .leading)
        .fixedSize(horizontal: false, vertical: true)
        .frame(maxHeight: 420, alignment: .topLeading)
        .clipped()
        .background(Color(uiColor: .secondarySystemBackground))
        .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
    }
    
    /// Image URLs attached to the agent message that are not already rendered
    /// from Markdown image / MEDIA syntax in `message.content`.
    var fallbackAgentImageURLs: [String] {
        guard !message.imageUrls.isEmpty else { return [] }
        let content = message.content
        var seen = Set<String>()
        return message.imageUrls.filter { resolved in
            guard seen.insert(resolved).inserted else { return false }
            if content.contains(resolved) { return false }
            guard let comps = URLComponents(string: resolved),
                  let uri = comps.queryItems?.first(where: { $0.name == "uri" })?.value else {
                return true
            }
            if content.contains(uri) { return false }
            if let decoded = uri.removingPercentEncoding, content.contains(decoded) {
                return false
            }
            return true
        }
    }
    
    func agentAsyncImageBubble(for url: URL, gallery: [IdentifiableImage] = [], index: Int = 0) -> some View {
        // 与 Markdown 内嵌图片共用同一个带圆角边框的缓存图片视图，样式与用户发出的图片一致
        CachedMarkdownAsyncImageView(
            url: url,
            alt: "",
            onTap: { _ in
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                let effectiveItems = gallery.isEmpty ? [IdentifiableImage(url: url)] : gallery
                onPreviewGallery?(ImageGalleryData(items: effectiveItems, initialIndex: index))
            },
            onFailure: { _ in
                AnyView(
                    HStack(spacing: 6) {
                        Image(systemName: "photo")
                        Text("图片加载失败")
                    }
                    .font(.footnote)
                    .foregroundColor(.secondary)
                    .frame(maxWidth: .infinity, alignment: .leading)
                )
            }
        )
    }
}
