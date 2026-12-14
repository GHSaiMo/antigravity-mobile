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
    
    var hasTranslatedAgentContent: Bool {
        guard !isStreaming, AIAssistManager.shared.isManualTranslateAvailable else { return false }
        return translatedAgentContent != nil
            || AIAssistManager.shared.cachedManualAgentReplyTranslation(messageId: message.id, content: message.content) != nil
    }

    var canManuallyTranslateAgentContent: Bool {
        guard !isStreaming,
              AIAssistManager.shared.isManualTranslateAvailable,
              !hasTranslatedAgentContent else { return false }
        return AIAssistManager.needsStepDetailTranslation(message.content)
    }

    var displayedAgentContent: String {
        guard !isStreaming, !showOriginalAgentContent, AIAssistManager.shared.isManualTranslateAvailable else {
            return message.content
        }
        if let tr = translatedAgentContent, !tr.isEmpty {
            return tr
        }
        if let cached = AIAssistManager.shared.cachedManualAgentReplyTranslation(messageId: message.id, content: message.content) {
            return cached
        }
        return message.content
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

    var agentBubble: some View {
        VStack(alignment: .leading, spacing: 8) {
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

            if let onInsertToParent,
               !displayedAgentContent.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                HStack {
                    Button {
                        onInsertToParent(agentPlainText)
                    } label: {
                        HStack(spacing: 4) {
                            Image(systemName: "arrow.turn.down.left")
                                .flipsForRightToLeftLayoutDirection(true)
                                .font(.system(size: 10.5, weight: .semibold))
                            Text("插入主对话")
                                .font(.system(size: 11.5, weight: .semibold))
                        }
                        .foregroundColor(.indigo)
                        .padding(.horizontal, 10)
                        .padding(.vertical, 5)
                        .background(Color.indigo.opacity(0.10))
                        .clipShape(Capsule())
                    }
                    .buttonStyle(.plain)
                    Spacer(minLength: 0)
                }
                .padding(.top, 2)
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
        .background(Color(uiColor: .secondarySystemBackground))
        .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
        .contentShape(.contextMenuPreview, RoundedRectangle(cornerRadius: 18, style: .continuous))
        .contextMenu {
            // 仅做轻量非空判断；绝不在 body / contextMenu 构建期同步执行 MarkdownPlainText.convert 全量二次解析，
            // 延迟至用户实际点击菜单项时按需转换。
            let hasAgentText = !displayedAgentContent.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            if hasTranslatedAgentContent {
                Section {
                    Button {
                        showOriginalAgentContent.toggle()
                    } label: {
                        Label(
                            showOriginalAgentContent ? String(localized: "查看译文") : String(localized: "查看原文"),
                            systemImage: "character.bubble"
                        )
                    }
                }
            } else if hasAgentText && canManuallyTranslateAgentContent {
                Section {
                    Button {
                        guard !isTranslatingAgentContent else { return }
                        isTranslatingAgentContent = true
                        CopiedHUD.show(String(localized: "正在翻译…"))
                        let raw = message.content
                        let msgId = message.id
                        let cid = currentCascadeId
                        Task { @MainActor in
                            defer { isTranslatingAgentContent = false }
                            if let tr = await AIAssistManager.shared.translateAgentReplyManually(
                                raw,
                                messageId: msgId,
                                cascadeId: cid
                            ), !tr.isEmpty {
                                translatedAgentContent = tr
                                showOriginalAgentContent = false
                            } else {
                                CopiedHUD.show(String(localized: "翻译失败，请稍后重试"))
                            }
                        }
                    } label: {
                        Label(
                            isTranslatingAgentContent ? String(localized: "正在翻译…") : String(localized: "翻译此条"),
                            systemImage: "character.bubble"
                        )
                    }
                    .disabled(isTranslatingAgentContent)
                }
            }
            if hasAgentText, let onInsertToParent {
                Section {
                    Button {
                        onInsertToParent(agentPlainText)
                    } label: {
                        Label("插入主对话", systemImage: "arrow.turn.down.left")
                    }
                }
            }
            if hasAgentText, let onNarrate {
                Section {
                    Button {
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
                            onFork(message)
                        } label: {
                            Label("分叉会话", systemImage: "arrow.triangle.branch")
                        }
                    }
                    if hasAgentText, let onAskBtw {
                        Button {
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
                            copyWholeText(agentPlainText)
                        } label: {
                            Label("复制全文", systemImage: "doc.on.doc")
                        }
                        if let onExportMarkdown {
                            Button {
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
        }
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
