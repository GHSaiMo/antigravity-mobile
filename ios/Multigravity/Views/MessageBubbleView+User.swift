import SwiftUI
import Photos

extension MessageBubbleView {
    var userAttachmentItems: [IdentifiableImage] {
        message.attachmentImages
    }
    
    var userBubble: some View {
        let parsed = AttachmentRules.parseBlock(message.content)
        let isVoiceMessage = message.voiceChat != nil || VoiceTranscriptCleaner.isVoiceMessage(body: parsed.body, files: parsed.files)
        let isScheduledTaskMessage = !isVoiceMessage && (isScheduledTaskPrompt || message.isScheduledTask == true) && !parsed.body.isEmpty
        let longPromptMeta = (!isVoiceMessage && !isScheduledTaskMessage && !parsed.body.isEmpty)
            ? LongUserPromptPolicy.analyze(parsed.body)
            : nil
        let isCollapsibleLongPrompt = !isShareExport && (longPromptMeta?.shouldCollapse == true)
        let attachmentItems = userAttachmentItems

        return HStack(alignment: .bottom, spacing: 6) {
            if let status = deliveryStatus, !isShareExport {
                userDeliveryStatusBadge(status)
                    .padding(.bottom, 3)
                    .transition(.opacity)
            }
            VStack(alignment: .trailing, spacing: 6) {
            if !isVoiceMessage {
                if attachmentItems.count == 1, let singleItem = attachmentItems.first {
                    if let url = singleItem.url {
                        userAsyncImageBubble(
                            for: url,
                            placeholder: singleItem.image,
                            placeholderData: singleItem.imageData,
                            gallery: attachmentItems,
                            index: 0
                        )
                    } else if let uiImg = singleItem.image {
                        userImageBubble(for: uiImg, gallery: attachmentItems, index: 0)
                    } else if let data = singleItem.imageData {
                        userDataImageBubble(for: data, gallery: attachmentItems, index: 0)
                    }
                } else if attachmentItems.count > 1 {
                    userMultiImageRow(items: attachmentItems)
                }
                
                // Files the user attached: partition video attachments into unified media cards (tap to preview)
                let userVideoFiles = parsed.files.filter { AttachmentRules.isVideoName($0.name) }
                let userDocFiles = parsed.files.filter { !AttachmentRules.isVideoName($0.name) }

                if !userVideoFiles.isEmpty {
                    HStack(spacing: 6) {
                        ForEach(userVideoFiles) { videoFile in
                            MessageVideoThumbnailCard(
                                file: videoFile,
                                size: userVideoFiles.count == 1 ? 136 : 96,
                                onPreview: { item in
                                    onPreviewVideo?(item)
                                }
                            )
                        }
                    }
                }

                if !userDocFiles.isEmpty {
                    VStack(alignment: .trailing, spacing: 6) {
                        ForEach(userDocFiles) { file in
                            MessageFileCardView(file: file) {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                openURL(URL(fileURLWithPath: file.path))
                            }
                        }
                    }
                }
            }
            
            if isVoiceMessage {
                VoiceInteractionUserBubble(
                    bodyText: parsed.body,
                    voiceChat: message.voiceChat,
                    onCopy: { copyWholeText(parsed.body) }
                )
            } else if isScheduledTaskMessage {
                ScheduledTaskUserBubble(
                    bodyText: parsed.body,
                    slashCommands: message.slashCommands ?? [],
                    isExpanded: $isScheduledPromptExpanded
                )
            } else if !parsed.body.isEmpty || !(message.quotes?.isEmpty ?? true) {
                let scale = bodyScale
                let messageQuotes = message.quotes ?? []
                let bp = AppSettings.shared.userBubbleStyle.palette(for: colorScheme)
                if isCollapsibleLongPrompt, let meta = longPromptMeta {
                    LongUserPromptBubble(
                        messageId: message.id,
                        bodyText: parsed.body,
                        meta: meta,
                        quotes: messageQuotes,
                        slashCommands: message.slashCommands ?? [],
                        scale: scale,
                        palette: bp,
                        isExpanded: $isLongPromptExpanded
                    )
                } else {
                    VStack(alignment: .leading, spacing: 8) {
                        if !messageQuotes.isEmpty {
                            VStack(alignment: .leading, spacing: 6) {
                                ForEach(messageQuotes) { q in
                                    UserBubbleQuotedTextCard(quote: q, scale: scale, palette: bp)
                                }
                            }
                        }
                        if !parsed.body.isEmpty {
                            SlashCommandTextRenderer.render(
                                text: parsed.body,
                                mentions: message.slashCommands ?? [],
                                iconColor: bp.iconUIColor,
                                iconSize: 15 * scale,
                                enableSkillLinks: true
                            )
                            .font(.system(size: 15.5 * scale))
                            .foregroundColor(bp.foreground)
                            .tint(bp.foreground)
                            .fixedSize(horizontal: false, vertical: true)
                        }
                    }
                    .padding(.horizontal, CGFloat(effectiveRailLayout.userBubbleInnerHorizontalPadding))
                    .padding(.vertical, 10)
                    .background(bp.background)
                    .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: 18, style: .continuous)
                            .strokeBorder(bp.borderColor ?? .clear, lineWidth: 0.6)
                    )
                }
            }
        }
        .contentShape(.contextMenuPreview, RoundedRectangle(cornerRadius: 18, style: .continuous))
        .contextMenu {
            Section {
                if isScheduledTaskMessage {
                    Button {
                        withAnimation(.easeInOut(duration: 0.2)) {
                            isScheduledPromptExpanded.toggle()
                        }
                    } label: {
                        Label(
                            isScheduledPromptExpanded ? String(localized: "折叠提示词") : String(localized: "展开提示词"),
                            systemImage: isScheduledPromptExpanded ? "arrow.down.right.and.arrow.up.left" : "arrow.up.left.and.arrow.down.right"
                        )
                    }
                } else if isCollapsibleLongPrompt {
                    Button {
                        if isLongPromptExpanded,
                           let fastCollapse = stickyCollapseTracker?.onRequestFastCollapse {
                            fastCollapse("user-long-prompt-\(message.id)", message.id, false) {
                                isLongPromptExpanded = false
                            }
                        } else {
                            withAnimation(.easeInOut(duration: 0.2)) {
                                isLongPromptExpanded.toggle()
                            }
                        }
                    } label: {
                        Label(
                            isLongPromptExpanded ? String(localized: "折叠提示词") : String(localized: "展开提示词"),
                            systemImage: isLongPromptExpanded ? "arrow.down.right.and.arrow.up.left" : "arrow.up.left.and.arrow.down.right"
                        )
                    }
                }
                let userExportText: String = {
                    if isVoiceMessage {
                        if let vc = message.voiceChat, let lines = vc.lines, !lines.isEmpty {
                            let body = lines.map { ln -> String in
                                if ln.role == "work" { return "[\(ln.text)]" }
                                let role = (ln.role == "user") ? String(localized: "用户: ") : String(localized: "智能体: ")
                                return "\(role)\(VoiceTranscriptCleaner.normalizeCJKSpacing(ln.text))"
                            }.joined(separator: "\n\n")
                            if let summary = vc.summary?.trimmingCharacters(in: .whitespacesAndNewlines), !summary.isEmpty {
                                return "\(summary)\n\n\(body)"
                            }
                            return body
                        }
                        let cleaned = VoiceTranscriptCleaner.clean(parsed.body)
                        return cleaned.isEmpty ? parsed.body : cleaned
                    }
                    return parsed.body
                }()
                if !parsed.body.isEmpty {
                    Button {
                        onPresentTextSelection?(BubbleTextSelectionPresentation(
                            title: String(localized: "选择文本"),
                            content: parsed.body,
                            markdownContent: nil,
                            stepIndex: message.effectiveStepIndex,
                            canQuote: true,
                            canSideQuestion: onAskBtw != nil && message.effectiveStepIndex != nil
                        ))
                    } label: {
                        Label("选择文本", systemImage: "selection.pin.in.out")
                    }
                    Button {
                        copyWholeText(parsed.body)
                    } label: {
                        Label("复制全文", systemImage: "doc.on.doc")
                    }
                }
                if !userExportText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty, let onExportMarkdown {
                    Button {
                        onExportMarkdown(userExportText)
                    } label: {
                        Label("导出MD", systemImage: "square.and.arrow.down")
                    }
                }
                if !parsed.body.isEmpty || !attachmentItems.isEmpty {
                    shareLongImageButton
                }
                if let onShareFromHere, message.effectiveStepIndex != nil {
                    Button {
                        onShareFromHere(message)
                    } label: {
                        Label("从此处分享对话", systemImage: "link.badge.plus")
                    }
                }
            }
            if let onAskBtw, message.effectiveStepIndex != nil {
                Section {
                    Button {
                        onAskBtw(message.effectiveStepIndex, parsed.body)
                    } label: {
                        Label("旁路提问", systemImage: "questionmark.bubble")
                    }
                }
            }
            // 当前 Antigravity 不支持撤回接口时，调用方传 nil，菜单里就不显示这一项
                if let onUndo {
                    Section {
                        Button(role: .destructive) {
                            onUndo(message)
                        } label: {
                            Label("撤回", systemImage: "arrow.uturn.backward")
                        }
                    }
                }
            }
        }
        .animation(.easeOut(duration: 0.18), value: deliveryStatus)
    }

    @ViewBuilder
    private func userDeliveryStatusBadge(_ status: MessageDeliveryStatus) -> some View {
        Group {
            switch status {
            case .sending:
                ProgressView()
                    .scaleEffect(0.56)
                    .tint(.secondary)
                    .frame(width: 13, height: 13)
                    .accessibilityLabel(String(localized: "发送中"))
            case .delivered:
                Image(systemName: "checkmark.circle.fill")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(Color.green)
                    .frame(width: 13, height: 13)
                    .accessibilityLabel(String(localized: "已送达"))
            case .confirming:
                Image(systemName: "clock")
                    .font(.system(size: 11.5, weight: .medium))
                    .foregroundStyle(Color.secondary.opacity(0.68))
                    .frame(width: 13, height: 13)
                    .accessibilityLabel(String(localized: "等待服务端确认"))
            }
        }
        .accessibilityIdentifier("mgy.userDeliveryStatus")
    }
    
    func userMultiImageRow(items: [IdentifiableImage]) -> some View {
        ViewThatFits(in: .horizontal) {
            // Priority 1: Fits horizontally on screen -> Natural intrinsic width HStack, flush right-aligned with bubble
            HStack(spacing: 6) {
                ForEach(Array(items.enumerated()), id: \.element.id) { index, item in
                    Button(action: {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        onPreviewGallery?(ImageGalleryData(items: items, initialIndex: index))
                    }) {
                        thumbnailView(for: item)
                    }
                    .buttonStyle(.plain)
                    .imageContextMenu(item: item) {
                        onPreviewGallery?(ImageGalleryData(items: items, initialIndex: index))
                    }
                }
            }
            .padding(.horizontal, 2)
            .padding(.bottom, 2)
            
            // Priority 2: Overflows screen width -> Horizontal ScrollView anchored to trailing edge
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 6) {
                    ForEach(Array(items.enumerated()), id: \.element.id) { index, item in
                        Button(action: {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            onPreviewGallery?(ImageGalleryData(items: items, initialIndex: index))
                        }) {
                            thumbnailView(for: item)
                        }
                        .buttonStyle(.plain)
                        .imageContextMenu(item: item) {
                            onPreviewGallery?(ImageGalleryData(items: items, initialIndex: index))
                        }
                    }
                }
                .padding(.horizontal, 2)
                .padding(.bottom, 2)
            }
            .defaultScrollAnchor(.trailing)
        }
    }
    
    func thumbnailView(for item: IdentifiableImage) -> some View {
        Group {
            if let url = item.url {
                GatewayAsyncThumbnailView(
                    url: url,
                    fallbackImage: item.image,
                    fallbackImageData: item.imageData,
                    size: 72,
                    iconFontSize: 24
                )
            } else if let uiImg = item.image {
                Image(uiImage: uiImg)
                    .resizable()
                    .scaledToFill()
                    .frame(width: 72, height: 72)
                    .clipped()
            } else if let data = item.imageData {
                UserDataThumbnailView(data: data, size: 72)
            }
        }
        .background(Color(uiColor: .secondarySystemBackground))
        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .stroke(Color.primary.opacity(0.12), lineWidth: 0.8)
        )
        .shadow(color: Color.black.opacity(0.06), radius: 2, x: 0, y: 1)
    }
    
    func userImageBubble(for uiImg: UIImage, gallery: [IdentifiableImage] = [], index: Int = 0) -> some View {
        let maxDisplayWidth: CGFloat = 240
        let maxDisplayHeight: CGFloat = 220
        
        let imgWidth = uiImg.size.width
        let imgHeight = uiImg.size.height
        
        let fittedSize: CGSize = {
            guard imgWidth > 0, imgHeight > 0 else {
                return CGSize(width: maxDisplayWidth, height: maxDisplayHeight)
            }
            let widthRatio = maxDisplayWidth / imgWidth
            let heightRatio = maxDisplayHeight / imgHeight
            let scale = min(widthRatio, heightRatio)
            return CGSize(
                width: max(40, imgWidth * scale),
                height: max(30, imgHeight * scale)
            )
        }()
        
        return Button(action: {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            let effectiveItems = gallery.isEmpty ? [IdentifiableImage(image: uiImg)] : gallery
            onPreviewGallery?(ImageGalleryData(items: effectiveItems, initialIndex: index))
        }) {
            Image(uiImage: uiImg)
                .resizable()
                .scaledToFit()
                .frame(width: fittedSize.width, height: fittedSize.height)
                .background(Color(uiColor: .secondarySystemBackground))
                .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 14, style: .continuous)
                        .stroke(Color.primary.opacity(0.12), lineWidth: 0.8)
                )
                .shadow(color: Color.black.opacity(0.06), radius: 3, x: 0, y: 1.5)
        }
        .buttonStyle(.plain)
        .imageContextMenu(item: IdentifiableImage(image: uiImg)) {
            let effectiveItems = gallery.isEmpty ? [IdentifiableImage(image: uiImg)] : gallery
            onPreviewGallery?(ImageGalleryData(items: effectiveItems, initialIndex: index))
        }
    }
    
    func userAsyncImageBubble(
        for url: URL,
        placeholder: UIImage? = nil,
        placeholderData: Data? = nil,
        gallery: [IdentifiableImage] = [],
        index: Int = 0
    ) -> some View {
        UserAsyncImageBubbleView(
            url: url,
            placeholder: placeholder,
            placeholderData: placeholderData,
            gallery: gallery,
            index: index
        ) { effectiveItems, effectiveIndex in
            onPreviewGallery?(ImageGalleryData(items: effectiveItems, initialIndex: effectiveIndex))
        }
    }

    func userDataImageBubble(for data: Data, gallery: [IdentifiableImage] = [], index: Int = 0) -> some View {
        UserDataImageBubbleView(
            data: data,
            gallery: gallery,
            index: index
        ) { effectiveItems, effectiveIndex in
            onPreviewGallery?(ImageGalleryData(items: effectiveItems, initialIndex: effectiveIndex))
        }
    }
}

// MARK: - User Data Image Views (Off-Main Downsampled Decoding for Inline Data Attachments)

private struct UserDataThumbnailView: View {
    let data: Data
    let size: CGFloat

    @State private var uiImage: UIImage?

    private var maxPx: CGFloat {
        ceil(size * MarkdownImageCache.defaultDisplayScale)
    }

    init(data: Data, size: CGFloat) {
        self.data = data
        self.size = size
        let px = ceil(size * MarkdownImageCache.defaultDisplayScale)
        _uiImage = State(initialValue: MarkdownImageCache.shared.cachedInlineImage(for: data, maxPixelSize: px))
    }

    var body: some View {
        Group {
            if let uiImage {
                Image(uiImage: uiImage)
                    .resizable()
                    .scaledToFill()
                    .frame(width: size, height: size)
                    .clipped()
            } else {
                ProgressView()
                    .frame(width: size, height: size)
            }
        }
        .task(id: IdentifiableImage.fingerprint(for: data)) {
            guard uiImage == nil else { return }
            let px = maxPx
            if let cached = MarkdownImageCache.shared.cachedInlineImage(for: data, maxPixelSize: px) {
                uiImage = cached
                return
            }
            if let decoded = await MarkdownImageCache.decodeOffMainThread(data: data, maxPixelSize: px) {
                guard !Task.isCancelled else { return }
                MarkdownImageCache.shared.insertInlineImage(decoded, for: data, maxPixelSize: px)
                uiImage = decoded
            }
        }
    }
}

private struct UserDataImageBubbleView: View {
    let data: Data
    let gallery: [IdentifiableImage]
    let index: Int
    let onTap: ([IdentifiableImage], Int) -> Void

    @State private var uiImage: UIImage?

    private var maxPx: CGFloat {
        ceil(240.0 * MarkdownImageCache.defaultDisplayScale)
    }

    init(
        data: Data,
        gallery: [IdentifiableImage] = [],
        index: Int = 0,
        onTap: @escaping ([IdentifiableImage], Int) -> Void
    ) {
        self.data = data
        self.gallery = gallery
        self.index = index
        self.onTap = onTap
        let px = ceil(240.0 * MarkdownImageCache.defaultDisplayScale)
        _uiImage = State(initialValue: MarkdownImageCache.shared.cachedInlineImage(for: data, maxPixelSize: px))
    }

    var body: some View {
        Group {
            if let displayImg = uiImage {
                let maxDisplayWidth: CGFloat = 240
                let maxDisplayHeight: CGFloat = 220
                let imgWidth = displayImg.size.width
                let imgHeight = displayImg.size.height
                let fittedSize: CGSize = {
                    guard imgWidth > 0, imgHeight > 0 else {
                        return CGSize(width: maxDisplayWidth, height: maxDisplayHeight)
                    }
                    let scale = min(maxDisplayWidth / imgWidth, maxDisplayHeight / imgHeight)
                    return CGSize(
                        width: max(40, imgWidth * scale),
                        height: max(30, imgHeight * scale)
                    )
                }()
                let effectiveItems = gallery.isEmpty ? [IdentifiableImage(imageData: data)] : gallery

                Button(action: {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    onTap(effectiveItems, index)
                }) {
                    Image(uiImage: displayImg)
                        .resizable()
                        .scaledToFit()
                        .frame(width: fittedSize.width, height: fittedSize.height)
                        .background(Color(uiColor: .secondarySystemBackground))
                        .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
                        .overlay(
                            RoundedRectangle(cornerRadius: 14, style: .continuous)
                                .stroke(Color.primary.opacity(0.12), lineWidth: 0.8)
                        )
                        .shadow(color: Color.black.opacity(0.06), radius: 3, x: 0, y: 1.5)
                }
                .buttonStyle(.plain)
                .imageContextMenu(item: IdentifiableImage(image: displayImg, url: nil, imageData: data)) {
                    onTap(effectiveItems, index)
                }
            } else {
                ProgressView()
                    .frame(width: 80, height: 80)
                    .background(Color(uiColor: .secondarySystemBackground))
                    .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: 14, style: .continuous)
                            .stroke(Color.primary.opacity(0.12), lineWidth: 0.8)
                    )
            }
        }
        .task(id: IdentifiableImage.fingerprint(for: data)) {
            guard uiImage == nil else { return }
            let px = maxPx
            if let cached = MarkdownImageCache.shared.cachedInlineImage(for: data, maxPixelSize: px) {
                uiImage = cached
                return
            }
            if let decoded = await MarkdownImageCache.decodeOffMainThread(data: data, maxPixelSize: px) {
                guard !Task.isCancelled else { return }
                MarkdownImageCache.shared.insertInlineImage(decoded, for: data, maxPixelSize: px)
                uiImage = decoded
            }
        }
    }
}

// MARK: - User Async Image Bubble View

private struct UserAsyncImageBubbleView: View {
    let url: URL
    let placeholder: UIImage?
    let placeholderData: Data?
    let gallery: [IdentifiableImage]
    let index: Int
    let onTap: ([IdentifiableImage], Int) -> Void
    
    @State private var uiImage: UIImage?
    @State private var hasLoadedRemote: Bool = false
    @State private var isLoading: Bool = false
    @State private var hasFailed: Bool = false
    
    private var bubbleURL: URL {
        APIClient.shared.previewMediaURL(url, mode: .thumb)
    }
    
    private var fullURL: URL {
        APIClient.shared.previewMediaURL(url, mode: .full)
    }

    private var bubbleMaxPixelSize: CGFloat {
        ceil(240.0 * MarkdownImageCache.defaultDisplayScale)
    }
    
    init(
        url: URL,
        placeholder: UIImage? = nil,
        placeholderData: Data? = nil,
        gallery: [IdentifiableImage] = [],
        index: Int = 0,
        onTap: @escaping ([IdentifiableImage], Int) -> Void
    ) {
        self.url = url
        self.placeholder = placeholder
        self.placeholderData = placeholderData
        self.gallery = gallery
        self.index = index
        self.onTap = onTap
        let maxPx = ceil(240.0 * MarkdownImageCache.defaultDisplayScale)
        let full = APIClient.shared.previewMediaURL(url, mode: .full)
        let bubble = APIClient.shared.previewMediaURL(url, mode: .thumb)
        if let cached = MarkdownImageCache.shared.image(for: full)
            ?? MarkdownImageCache.shared.image(for: bubble, maxPixelSize: maxPx) {
            _uiImage = State(initialValue: cached)
            _hasLoadedRemote = State(initialValue: true)
        } else {
            let localCached = placeholder ?? placeholderData.flatMap {
                MarkdownImageCache.shared.cachedInlineImage(for: $0, maxPixelSize: maxPx)
            }
            _uiImage = State(initialValue: localCached)
            _hasLoadedRemote = State(initialValue: false)
        }
    }
    
    var body: some View {
        Group {
            if let displayImg = uiImage {
                let maxDisplayWidth: CGFloat = 240
                let maxDisplayHeight: CGFloat = 220
                let imgWidth = displayImg.size.width
                let imgHeight = displayImg.size.height
                
                let fittedSize: CGSize = {
                    guard imgWidth > 0, imgHeight > 0 else {
                        return CGSize(width: maxDisplayWidth, height: maxDisplayHeight)
                    }
                    let scale = min(maxDisplayWidth / imgWidth, maxDisplayHeight / imgHeight)
                    return CGSize(
                        width: max(40, imgWidth * scale),
                        height: max(30, imgHeight * scale)
                    )
                }()
                
                let effectiveGallery: [IdentifiableImage] = {
                    if gallery.isEmpty {
                        return [IdentifiableImage(image: displayImg, url: url)]
                    }
                    return gallery.enumerated().map { i, item in
                        if i == index {
                            return IdentifiableImage(image: displayImg, url: item.url ?? url)
                        }
                        return item
                    }
                }()
                
                Button(action: {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    onTap(effectiveGallery, index)
                }) {
                    Image(uiImage: displayImg)
                        .resizable()
                        .scaledToFit()
                        .frame(width: fittedSize.width, height: fittedSize.height)
                        .background(Color(uiColor: .secondarySystemBackground))
                        .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
                        .overlay(
                            RoundedRectangle(cornerRadius: 14, style: .continuous)
                                .stroke(Color.primary.opacity(0.12), lineWidth: 0.8)
                        )
                }
                .buttonStyle(.plain)
                .imageContextMenu(item: IdentifiableImage(image: displayImg, url: url)) {
                    onTap(effectiveGallery, index)
                }
            } else if hasFailed {
                Button(action: {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    Task { await loadImage() }
                }) {
                    HStack(spacing: 6) {
                        Image(systemName: "photo")
                        Text("图片加载失败，点击重试")
                    }
                    .font(.footnote)
                    .foregroundColor(.secondary)
                    .padding(.horizontal, 12)
                    .padding(.vertical, 8)
                    .background(Color(uiColor: .secondarySystemBackground))
                    .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                }
                .buttonStyle(.plain)
            } else {
                ProgressView()
                    .frame(width: 80, height: 80)
                    .background(Color(uiColor: .secondarySystemBackground))
                    .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: 14, style: .continuous)
                            .stroke(Color.primary.opacity(0.12), lineWidth: 0.8)
                    )
            }
        }
        .task(id: bubbleURL) {
            if !hasLoadedRemote {
                await loadImage()
            }
        }
        .onAppear {
            let maxPx = bubbleMaxPixelSize
            if !hasLoadedRemote,
               let cached = MarkdownImageCache.shared.image(for: fullURL) ?? MarkdownImageCache.shared.image(for: bubbleURL, maxPixelSize: maxPx) {
                uiImage = cached
                hasLoadedRemote = true
                hasFailed = false
            }
        }
    }
    
    private func loadImage() async {
        let targetURL = bubbleURL
        let maxPx = bubbleMaxPixelSize
        if let cached = MarkdownImageCache.shared.image(for: fullURL) ?? MarkdownImageCache.shared.image(for: targetURL, maxPixelSize: maxPx) {
            uiImage = cached
            hasLoadedRemote = true
            hasFailed = false
            return
        }
        if uiImage == nil, let data = placeholderData,
           let localThumb = await MarkdownImageCache.decodeOffMainThread(data: data, maxPixelSize: maxPx) {
            guard !Task.isCancelled else { return }
            MarkdownImageCache.shared.insertInlineImage(localThumb, for: data, maxPixelSize: maxPx)
            uiImage = localThumb
        }
        let fullKey = fullURL.absoluteString
        let targetKey = targetURL.absoluteString
        if let localData = await Task.detached(priority: .utility, operation: { () -> Data? in
            guard let localMediaURL = CacheManager.shared.cachedMediaFileURL(forKey: fullKey, preferredExtension: "jpg")
                ?? CacheManager.shared.cachedMediaFileURL(forKey: targetKey, preferredExtension: "jpg") else {
                return nil
            }
            return try? Data(contentsOf: localMediaURL)
        }).value,
           let decoded = await MarkdownImageCache.decodeOffMainThread(data: localData, maxPixelSize: maxPx) {
            guard !Task.isCancelled else { return }
            MarkdownImageCache.shared.insert(decoded, for: targetURL, maxPixelSize: maxPx)
            uiImage = decoded
            hasLoadedRemote = true
            hasFailed = false
            return
        }
        if let diskDecoded = await MarkdownImageCache.loadFromURLCacheOffMainThread(url: targetURL, maxPixelSize: maxPx) {
            guard !Task.isCancelled else { return }
            MarkdownImageCache.shared.insert(diskDecoded, for: targetURL, maxPixelSize: maxPx)
            uiImage = diskDecoded
            hasLoadedRemote = true
            hasFailed = false
            return
        }
        if isLoading { return }
        isLoading = true
        defer { isLoading = false }
        
        do {
            var req = URLRequest(url: targetURL)
            req.cachePolicy = .returnCacheDataElseLoad
            req.timeoutInterval = 15
            let (data, response) = try await NetworkTransport.shared.fetchCachedData(for: req)
            if let http = response as? HTTPURLResponse, http.statusCode >= 400 {
                if uiImage == nil { hasFailed = true }
                return
            }
            if let decoded = await MarkdownImageCache.decodeOffMainThread(data: data, maxPixelSize: maxPx) {
                guard !Task.isCancelled else { return }
                let ext = targetURL.pathExtension.isEmpty ? "jpg" : targetURL.pathExtension
                Task.detached(priority: .utility) {
                    CacheManager.shared.storeMediaData(data, forKeys: [targetKey, fullKey], preferredExtension: ext)
                }
                MarkdownImageCache.shared.insert(decoded, for: targetURL, maxPixelSize: maxPx)
                uiImage = decoded
                hasLoadedRemote = true
                hasFailed = false
            } else {
                if uiImage == nil { hasFailed = true }
            }
        } catch {
            if !Task.isCancelled && uiImage == nil {
                hasFailed = true
            }
        }
    }
}

/// 清洗语音交互中的协议标签（<talker_agent_context>）、时间戳与格式化符号，提取干净自然的多轮语音文本。
/// 清洗语音交互中的协议标签（<talker_agent_context>、<voice_instructions> 等）、时间戳与说明性文本，提取干净自然的用户与智能体语音对话。
enum VoiceTranscriptCleaner {
    static let instructionsBlockRegex = try? NSRegularExpression(
        pattern: #"<(?:voice_instructions|instructions)>[\s\S]*?(?:</(?:voice_instructions|instructions)>|(?=<(?:talker_agent_context|voice_call_context|voice_barge_in_context)>)|$)"#,
        options: .caseInsensitive
    )
    static let contextBlockRegex = try? NSRegularExpression(
        pattern: #"<(?:talker_agent_context|voice_call_context|voice_barge_in_context)>([\s\S]*?)(?:</(?:talker_agent_context|voice_call_context|voice_barge_in_context)>|$)"#,
        options: .caseInsensitive
    )
    static let tagRegex = try? NSRegularExpression(
        pattern: #"</?(?:voice_instructions|instructions|talker_agent_context|voice_call_context|voice_barge_in_context)>"#,
        options: .caseInsensitive
    )
    static let timestampRegex = try? NSRegularExpression(
        pattern: #"^\[\d{4}[-/]\d{2}[-/]\d{2}[ T][^\]]+\]\s*|^\[\d{2}:\d{2}(?::\d{2})?\]\s*"#
    )
    static let roleRegex = try? NSRegularExpression(
        pattern: #"^(user|human|me|用户|我|talker|voice|agent|assistant|ai|智能体|助手|语音)\s*[:：]\s*"#,
        options: .caseInsensitive
    )

    static func isCJK(_ cp: UInt32) -> Bool {
        return (0x4E00...0x9FFF).contains(cp) ||
               (0x3400...0x4DBF).contains(cp) ||
               (0x3040...0x309F).contains(cp) ||
               (0x30A0...0x30FF).contains(cp) ||
               (0xAC00...0xD7AF).contains(cp) ||
               (0x3000...0x303F).contains(cp) ||
               (0xFF01...0xFF60).contains(cp)
    }

    /// 规范化中日韩（CJK）语音识别转文字的字间空格。
    /// 消除流式 ASR 中汉字与假名之间的突兀空格，完整保留英文单词及数字间的正常空格。
    static func normalizeCJKSpacing(_ text: String) -> String {
        guard !text.isEmpty else { return text }
        var result = ""
        result.reserveCapacity(text.count)
        let chars = Array(text)
        var i = 0
        let n = chars.count
        while i < n {
            let c = chars[i]
            if c.isWhitespace {
                let prevCp = result.last.flatMap { $0.unicodeScalars.first?.value } ?? 0
                var j = i + 1
                while j < n && chars[j].isWhitespace {
                    j += 1
                }
                let nextCp = j < n ? (chars[j].unicodeScalars.first?.value ?? 0) : 0
                if prevCp != 0 && isCJK(prevCp) && nextCp != 0 && isCJK(nextCp) {
                    i = j
                    continue
                } else {
                    result.append(" ")
                    i = j
                    continue
                }
            } else {
                result.append(c)
                i += 1
            }
        }
        return result.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    static func isVoiceMessage(body: String, files: [AttachmentRules.ParsedFile] = []) -> Bool {
        let trimmed = body.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.contains("<talker_agent_context>") || trimmed.contains("</talker_agent_context>") {
            return true
        }
        if trimmed.contains("<voice_call_context>") || trimmed.contains("</voice_call_context>") {
            return true
        }
        if trimmed.contains("<voice_barge_in_context>") || trimmed.contains("</voice_barge_in_context>") {
            return true
        }
        if trimmed.contains("<voice_instructions>") || trimmed.contains("</voice_instructions>") {
            return true
        }
        if (trimmed.contains("talker:") || trimmed.contains("voice:")) && (trimmed.contains("user:") || trimmed.contains("[202")) {
            return true
        }
        if !files.isEmpty && files.allSatisfy({ ["wav", "m4a", "aac", "mp3", "caf", "opus"].contains($0.ext.lowercased()) }) && trimmed.isEmpty {
            return true
        }
        return false
    }

    static func clean(_ raw: String) -> String {
        let trimmedRaw = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmedRaw.isEmpty else { return "" }

        var textToProcess = trimmedRaw
        var hasContext = false
        if let contextRegex = contextBlockRegex,
           let match = contextRegex.firstMatch(in: trimmedRaw, range: NSRange(trimmedRaw.startIndex..., in: trimmedRaw)),
           match.numberOfRanges > 1,
           let cRange = Range(match.range(at: 1), in: trimmedRaw) {
            let extracted = String(trimmedRaw[cRange]).trimmingCharacters(in: .whitespacesAndNewlines)
            if !extracted.isEmpty {
                textToProcess = extracted
                hasContext = true
            }
        }
        
        if !hasContext {
            if let instRegex = instructionsBlockRegex {
                textToProcess = instRegex.stringByReplacingMatches(in: textToProcess, range: NSRange(textToProcess.startIndex..., in: textToProcess), withTemplate: "")
            }
            if let tagRegex = tagRegex {
                textToProcess = tagRegex.stringByReplacingMatches(in: textToProcess, range: NSRange(textToProcess.startIndex..., in: textToProcess), withTemplate: "")
            }
        }

        let lines = textToProcess.components(separatedBy: .newlines)
        var cleaned: [String] = []
        var currentRole: String? = nil
        var currentLines: [String] = []
        var quoteOpen = false

        func finishCurrent() {
            if let role = currentRole, !currentLines.isEmpty {
                var text = currentLines.joined(separator: "\n").trimmingCharacters(in: .whitespacesAndNewlines)
                if text.hasPrefix("\"") && text.hasSuffix("\"") && text.count >= 2 {
                    text = String(text.dropFirst().dropLast()).trimmingCharacters(in: .whitespacesAndNewlines)
                } else if text.hasPrefix("\"") {
                    text = String(text.dropFirst()).trimmingCharacters(in: .whitespacesAndNewlines)
                } else if text.hasSuffix("\"") {
                    text = String(text.dropLast()).trimmingCharacters(in: .whitespacesAndNewlines)
                }
                if !text.isEmpty {
                    let normalizedText = normalizeCJKSpacing(text)
                    let formatted = "\(role)\(normalizedText)"
                    if cleaned.last != formatted {
                        cleaned.append(formatted)
                    }
                }
            }
            currentRole = nil
            currentLines.removeAll()
            quoteOpen = false
        }

        for rawLine in lines {
            let line = rawLine.trimmingCharacters(in: .whitespaces)
            if line.isEmpty { continue }

            var content = line
            if let timestampRegex = timestampRegex {
                let range = NSRange(content.startIndex..., in: content)
                content = timestampRegex.stringByReplacingMatches(in: content, range: range, withTemplate: "").trimmingCharacters(in: .whitespaces)
            }

            if let roleRegex = roleRegex,
               let match = roleRegex.firstMatch(in: content, range: NSRange(content.startIndex..., in: content)),
               let rRange = Range(match.range, in: content),
               match.numberOfRanges > 1,
               let groupRange = Range(match.range(at: 1), in: content) {
                finishCurrent()
                let matchedRole = String(content[groupRange]).lowercased()
                if ["user", "human", "me", "用户", "我"].contains(matchedRole) {
                    currentRole = String(localized: "用户: ")
                } else {
                    currentRole = String(localized: "智能体: ")
                }
                let rem = String(content[rRange.upperBound...]).trimmingCharacters(in: .whitespaces)
                let quoteCount = rem.filter { $0 == "\"" }.count
                quoteOpen = (quoteCount % 2 == 1)
                currentLines.append(rem)
            } else if quoteOpen && currentRole != nil {
                let quoteCount = content.filter { $0 == "\"" }.count
                if quoteCount % 2 == 1 {
                    quoteOpen = false
                }
                currentLines.append(content)
            } else if hasContext && currentRole != nil && !quoteOpen {
                currentLines.append(content)
            }
        }

        finishCurrent()
        return cleaned.joined(separator: "\n\n")
    }
}

/// 方案 A 语音通话用户气泡：默认紧凑展示图标、通话时长与单行摘要预览，点击原地展开完整摘要与多轮语音转录。
struct VoiceInteractionUserBubble: View {
    let bodyText: String
    let voiceChat: VoiceChatItem?
    let isLive: Bool
    let onCopy: () -> Void
    @Environment(\.isShareExport) private var isShareExport
    @Environment(\.currentCascadeId) private var currentCascadeId
    @Environment(\.colorScheme) private var colorScheme
    @State private var aiAssist = AIAssistManager.shared
    @State private var isExpanded: Bool = false
    @State private var voiceTranslationRevision: Int = 0

    init(
        bodyText: String,
        voiceChat: VoiceChatItem? = nil,
        isLive: Bool = false,
        onCopy: @escaping () -> Void
    ) {
        self.bodyText = bodyText
        self.voiceChat = voiceChat
        self.isLive = isLive
        self.onCopy = onCopy
    }

    private var bodyScale: CGFloat {
        isShareExport ? 1.0 : AppSettings.shared.fontSizeScale.bodyScale
    }

    private var structuredLines: [VoiceChatLineItem] {
        guard let lines = voiceChat?.lines, !lines.isEmpty else { return [] }
        return lines.compactMap { ln in
            let text = VoiceTranscriptCleaner.normalizeCJKSpacing(ln.text)
            guard !text.isEmpty else { return nil }
            return VoiceChatLineItem(role: ln.role, text: text, time: ln.time, spokenChars: ln.spokenChars)
        }
    }

    private var summaryLead: String? {
        guard let s = voiceChat?.summary?.trimmingCharacters(in: .whitespacesAndNewlines), !s.isEmpty else {
            return nil
        }
        return s
    }

    private var summaryPoints: [String] {
        (voiceChat?.summaryPoints ?? [])
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }
    }

    private var isSummaryPending: Bool {
        voiceChat?.summaryPending == true && summaryLead == nil && summaryPoints.isEmpty
    }

    private var displayedSummaryLead: String? {
        _ = voiceTranslationRevision
        guard let raw = summaryLead else { return nil }
        guard aiAssist.isVoiceSummaryTranslateActive else { return raw }
        return aiAssist.cachedVoiceSummaryTranslation(raw) ?? raw
    }

    private var displayedSummaryPoints: [String] {
        _ = voiceTranslationRevision
        guard aiAssist.isVoiceSummaryTranslateActive else { return summaryPoints }
        return summaryPoints.map { pt in
            aiAssist.cachedVoiceSummaryTranslation(pt) ?? pt
        }
    }

    private var voiceSummaryTaskKey: String {
        let active = aiAssist.isVoiceSummaryTranslateActive ? "1" : "0"
        let exp = isExpanded ? "1" : "0"
        let pend = isSummaryPending ? "1" : "0"
        let lang = aiAssist.deviceLanguage.bcp47Tag
        let lead = summaryLead ?? ""
        let pts = summaryPoints.joined(separator: "\u{1F}")
        return "\(exp)|\(active)|\(pend)|\(lang)|\(lead)|\(pts)"
    }

    private var cleanedText: String {
        if !structuredLines.isEmpty {
            return structuredLines.compactMap { ln -> String? in
                if ln.role == "work" { return "[\(ln.text)]" }
                let prefix = (ln.role == "user") ? String(localized: "用户: ") : String(localized: "智能体: ")
                return "\(prefix)\(ln.text)"
            }.joined(separator: "\n\n")
        }
        return VoiceTranscriptCleaner.clean(bodyText)
    }

    private var canExpand: Bool {
        !structuredLines.isEmpty || summaryLead != nil || !summaryPoints.isEmpty || !cleanedText.isEmpty
    }

    private var formattedDuration: String? {
        guard let sec = voiceChat?.durationSec, sec > 0 else { return nil }
        let mins = sec / 60
        let rem = sec % 60
        if mins > 0 {
            return String(localized: "\(mins)分\(String(format: "%02d", rem))秒", locale: AppUILanguage.westernDigitLocale)
        }
        return String(localized: "\(rem)秒", locale: AppUILanguage.westernDigitLocale)
    }

    private var formattedStartClock: String? {
        guard let raw = voiceChat?.startedAt, let date = Self.parseISO(raw) else { return nil }
        return Self.hhmmFormatter.string(from: date)
    }

    private var collapsedHeaderTitle: String {
        if isLive {
            if let dur = formattedDuration {
                return String(localized: "语音通话中 · \(dur)")
            }
            return String(localized: "语音通话中")
        }
        if let dur = formattedDuration {
            return String(localized: "语音通话 · \(dur)")
        }
        if voiceChat != nil {
            return String(localized: "语音通话")
        }
        return String(localized: "语音交互")
    }

    private var expandedHeaderTitle: String {
        var parts: [String] = [isLive ? String(localized: "语音通话中") : (voiceChat != nil ? String(localized: "语音通话") : String(localized: "语音交互"))]
        if let clk = formattedStartClock {
            parts.append(clk)
        }
        if let dur = formattedDuration {
            parts.append(dur)
        }
        return parts.joined(separator: " · ")
    }

    private var collapsedPreviewLine: String? {
        if let lead = displayedSummaryLead {
            return lead
        }
        if isLive, let lastSpoken = structuredLines.last(where: { $0.role == "user" || $0.role == "ai" }) {
            let speaker = (lastSpoken.role == "user") ? String(localized: "我") : "AI"
            return "\(speaker)：\(lastSpoken.text)"
        }
        if isSummaryPending {
            if let firstUser = structuredLines.first(where: { $0.role == "user" }) {
                return firstUser.text
            }
            return String(localized: "正在生成通话摘要…")
        }
        if let firstUser = structuredLines.first(where: { $0.role == "user" }) {
            return firstUser.text
        }
        if let firstAny = structuredLines.first(where: { $0.role == "ai" }) {
            return firstAny.text
        }
        return nil
    }

    private static let hhmmFormatter: DateFormatter = {
        let df = DateFormatter()
        df.locale = Locale(identifier: "en_US_POSIX")
        df.dateFormat = "HH:mm"
        return df
    }()

    private static let isoFractionalFormatter: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return f
    }()

    private static let isoStandardFormatter: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime]
        return f
    }()

    private static func parseISO(_ raw: String) -> Date? {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return nil }
        if let d = isoFractionalFormatter.date(from: trimmed) { return d }
        return isoStandardFormatter.date(from: trimmed)
    }

    private static func shortClock(_ raw: String?) -> String? {
        guard let raw, let d = parseISO(raw) else { return nil }
        return hhmmFormatter.string(from: d)
    }

    var body: some View {
        let scale = bodyScale
        let bp = AppSettings.shared.userBubbleStyle.palette(for: colorScheme)
        let copyableText = cleanedText.isEmpty ? (displayedSummaryLead ?? bodyText) : cleanedText
        Button {
            if canExpand {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                withAnimation(.easeInOut(duration: 0.2)) {
                    isExpanded.toggle()
                }
            }
        } label: {
            Group {
                if !isExpanded {
                    VStack(alignment: .leading, spacing: 5) {
                        HStack(spacing: 6) {
                            AntigravityVoiceShape()
                                .fill(bp.foreground)
                                .frame(width: 17 * scale, height: 17 * scale)
                            Text(collapsedHeaderTitle)
                                .font(.system(size: 14 * scale, weight: .semibold))
                                .foregroundColor(bp.foreground)
                                .monospacedDigit()
                            if canExpand {
                                Spacer(minLength: 4)
                                Image(systemName: "chevron.down")
                                    .font(.system(size: 11 * scale, weight: .semibold))
                                    .foregroundColor(bp.foreground.opacity(0.75))
                            }
                        }
                        if let preview = collapsedPreviewLine, !preview.isEmpty {
                            Text(preview)
                                .font(.system(size: 12.5 * scale))
                                .foregroundColor(bp.foreground.opacity(0.84))
                                .lineLimit(1)
                                .truncationMode(.tail)
                        }
                    }
                    .frame(maxWidth: collapsedPreviewLine != nil ? 276 : nil, alignment: .leading)
                } else {
                    VStack(alignment: .leading, spacing: 10) {
                        HStack(spacing: 6) {
                            AntigravityVoiceShape()
                                .fill(bp.foreground.opacity(0.92))
                                .frame(width: 16 * scale, height: 16 * scale)
                            Text(expandedHeaderTitle)
                                .font(.system(size: 12.5 * scale, weight: .semibold))
                                .foregroundColor(bp.foreground.opacity(0.92))
                                .monospacedDigit()
                            Spacer(minLength: 4)
                            Image(systemName: "chevron.up")
                                .font(.system(size: 11 * scale, weight: .semibold))
                                .foregroundColor(bp.foreground.opacity(0.75))
                        }

                        if summaryLead != nil || !summaryPoints.isEmpty || isSummaryPending {
                            VStack(alignment: .leading, spacing: 5) {
                                Text("通话摘要")
                                    .font(.system(size: 11 * scale, weight: .semibold))
                                    .foregroundColor(bp.foreground.opacity(0.75))
                                if let lead = displayedSummaryLead {
                                    Text(lead)
                                        .font(.system(size: 13 * scale, weight: .medium))
                                        .foregroundColor(bp.foreground)
                                        .lineSpacing(2.5 * scale)
                                        .multilineTextAlignment(.leading)
                                } else if isSummaryPending {
                                    Text("正在生成通话摘要…")
                                        .font(.system(size: 12.5 * scale))
                                        .foregroundColor(bp.foreground.opacity(0.82))
                                }
                                ForEach(Array(displayedSummaryPoints.enumerated()), id: \.offset) { _, point in
                                    HStack(alignment: .top, spacing: 6) {
                                        Circle()
                                            .fill(bp.foreground.opacity(0.72))
                                            .frame(width: 4, height: 4)
                                            .padding(.top, 6.5)
                                        Text(point)
                                            .font(.system(size: 12.5 * scale))
                                            .foregroundColor(bp.foreground.opacity(0.90))
                                            .lineSpacing(2 * scale)
                                            .multilineTextAlignment(.leading)
                                    }
                                }
                            }
                            .padding(.horizontal, 10)
                            .padding(.vertical, 8)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .background(bp.overlaySurface)
                            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                        }

                        if !structuredLines.isEmpty {
                            VStack(alignment: .leading, spacing: 9) {
                                ForEach(Array(structuredLines.enumerated()), id: \.offset) { _, line in
                                    if line.role == "work" {
                                        HStack(spacing: 6) {
                                            Rectangle()
                                                .fill(bp.foreground.opacity(0.25))
                                                .frame(height: 0.5)
                                            Text(line.text)
                                                .font(.system(size: 11 * scale, weight: .medium))
                                                .foregroundColor(bp.foreground.opacity(0.78))
                                                .fixedSize()
                                            Rectangle()
                                                .fill(bp.foreground.opacity(0.25))
                                                .frame(height: 0.5)
                                        }
                                        .padding(.vertical, 1)
                                    } else {
                                        VStack(alignment: .leading, spacing: 2.5) {
                                            HStack(spacing: 5) {
                                                Text(line.role == "user" ? String(localized: "我") : "AI")
                                                    .font(.system(size: 10.5 * scale, weight: .bold))
                                                    .foregroundColor(line.role == "user" ? bp.voiceUserPillFg : bp.voiceAIPillFg)
                                                    .padding(.horizontal, 5.5)
                                                    .padding(.vertical, 1.5)
                                                    .background(
                                                        Capsule().fill(
                                                            line.role == "user"
                                                                ? bp.voiceUserPillBg
                                                                : bp.voiceAIPillBg
                                                        )
                                                    )
                                                if let clk = Self.shortClock(line.time) {
                                                    Text(clk)
                                                        .font(.system(size: 10.5 * scale, design: .monospaced))
                                                        .foregroundColor(bp.foreground.opacity(0.65))
                                                }
                                            }
                                            Text(line.text)
                                                .font(.system(size: 13.5 * scale))
                                                .foregroundColor(bp.foreground)
                                                .lineSpacing(2.5 * scale)
                                                .multilineTextAlignment(.leading)
                                                .fixedSize(horizontal: false, vertical: true)
                                        }
                                    }
                                }
                            }
                        } else if !cleanedText.isEmpty {
                            Text(cleanedText)
                                .font(.system(size: 14 * scale))
                                .foregroundColor(bp.foreground)
                                .lineSpacing(3 * scale)
                                .multilineTextAlignment(.leading)
                        }
                    }
                    .frame(maxWidth: 336, alignment: .leading)
                }
            }
            .padding(.horizontal, 14)
            .padding(.vertical, isExpanded ? 12 : 10)
            .background(bp.background)
            .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 18, style: .continuous)
                    .strokeBorder(bp.borderColor ?? .clear, lineWidth: 0.6)
            )
        }
        .buttonStyle(.plain)
        .contextMenu {
            if canExpand {
                Button {
                    withAnimation {
                        isExpanded.toggle()
                    }
                } label: {
                    Label(isExpanded ? String(localized: "折叠语音") : String(localized: "展开详情"), systemImage: isExpanded ? "arrow.down.right.and.arrow.up.left" : "arrow.up.left.and.arrow.down.right")
                }
                if !copyableText.isEmpty {
                    Button {
                        UIPasteboard.general.string = copyableText
                    } label: {
                        Label("复制语音内容", systemImage: "doc.on.doc")
                    }
                }
            }
        }
        .task(id: voiceSummaryTaskKey) {
            guard !isShareExport else { return }
            guard isExpanded, !isSummaryPending, aiAssist.isVoiceSummaryTranslateActive else { return }
            let rawLead = summaryLead
            let rawPoints = summaryPoints
            guard rawLead != nil || !rawPoints.isEmpty else { return }

            let leadPending = rawLead.map {
                aiAssist.cachedVoiceSummaryTranslation($0) == nil && AIAssistManager.needsStepDetailTranslation($0)
            } ?? false
            let pointsPending = rawPoints.contains {
                aiAssist.cachedVoiceSummaryTranslation($0) == nil && AIAssistManager.needsStepDetailTranslation($0)
            }
            guard leadPending || pointsPending else { return }

            let res = await aiAssist.translateVoiceSummaryOnDemand(
                lead: rawLead,
                points: rawPoints,
                sourceModule: "ios.voice_summary_expand",
                cascadeId: currentCascadeId
            )
            guard !Task.isCancelled, aiAssist.isVoiceSummaryTranslateActive else { return }
            if (res.lead != nil && !(res.lead?.isEmpty ?? true)) || !res.points.isEmpty {
                voiceTranslationRevision &+= 1
            }
        }
    }
}

/// 定时任务用户气泡：默认以闹钟图标 +「定时任务」紧凑占位，点击可展开查看完整提示词或再次折叠
struct ScheduledTaskUserBubble: View {
    let bodyText: String
    let slashCommands: [SlashCommandMention]
    @Binding var isExpanded: Bool
    @Environment(\.isShareExport) private var isShareExport
    @Environment(\.colorScheme) private var colorScheme

    private var bodyScale: CGFloat {
        isShareExport ? 1.0 : AppSettings.shared.fontSizeScale.bodyScale
    }

    var body: some View {
        let scale = bodyScale
        let bp = AppSettings.shared.userBubbleStyle.palette(for: colorScheme)
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            withAnimation(.easeInOut(duration: 0.2)) {
                isExpanded.toggle()
            }
        } label: {
            Group {
                if !isExpanded {
                    HStack(spacing: 6) {
                        Image(systemName: "alarm")
                            .font(.system(size: 16 * scale, weight: .medium))
                            .foregroundColor(bp.foreground)
                        Text("定时任务")
                            .font(.system(size: 14 * scale, weight: .medium))
                            .foregroundColor(bp.foreground)
                    }
                } else {
                    VStack(alignment: .leading, spacing: 8) {
                        HStack(spacing: 6) {
                            Image(systemName: "alarm")
                                .font(.system(size: 14 * scale, weight: .semibold))
                                .foregroundColor(bp.foreground.opacity(0.85))
                            Text("定时任务")
                                .font(.system(size: 12 * scale, weight: .semibold))
                                .foregroundColor(bp.foreground.opacity(0.85))
                        }
                        SlashCommandTextRenderer.render(
                            text: bodyText,
                            mentions: slashCommands,
                            iconColor: bp.iconUIColor,
                            iconSize: 15 * scale,
                            enableSkillLinks: true
                        )
                        .font(.system(size: 14.5 * scale))
                        .foregroundColor(bp.foreground)
                        .tint(bp.foreground)
                        .lineSpacing(3 * scale)
                        .multilineTextAlignment(.leading)
                        .fixedSize(horizontal: false, vertical: true)
                    }
                }
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 10)
            .background(bp.background)
            .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 18, style: .continuous)
                    .strokeBorder(bp.borderColor ?? .clear, lineWidth: 0.6)
            )
        }
        .buttonStyle(.plain)
        .accessibilityLabel(String(localized: "定时任务"))
        .accessibilityHint(isExpanded ? String(localized: "点击折叠提示词") : String(localized: "点击展开完整提示词"))
    }
}

@MainActor
private final class LongPromptRenderCache {
    private struct RenderKey: Equatable {
        let text: String
        let mentions: [SlashCommandMention]
        let iconColor: UIColor
        let iconSize: CGFloat
        let enableSkillLinks: Bool
    }

    private var collapsedPreviewSource: String?
    private var collapsedPreviewString: String = ""
    private var collapsedKey: RenderKey?
    private var collapsedRendered: Text?
    private var expandedKey: RenderKey?
    private var expandedRendered: Text?

    func previewString(for bodyText: String) -> String {
        if collapsedPreviewSource == bodyText {
            return collapsedPreviewString
        }
        let preview = LongUserPromptPolicy.collapsedPreviewText(for: bodyText)
        collapsedPreviewSource = bodyText
        collapsedPreviewString = preview
        return preview
    }

    func collapsedText(
        for bodyText: String,
        mentions: [SlashCommandMention],
        iconColor: UIColor,
        iconSize: CGFloat,
        enableSkillLinks: Bool
    ) -> Text {
        let preview = previewString(for: bodyText)
        let key = RenderKey(
            text: preview,
            mentions: mentions,
            iconColor: iconColor,
            iconSize: iconSize,
            enableSkillLinks: enableSkillLinks
        )
        if let cached = collapsedRendered, collapsedKey == key {
            return cached
        }
        let built = SlashCommandTextRenderer.render(
            text: preview,
            mentions: mentions,
            iconColor: iconColor,
            iconSize: iconSize,
            enableSkillLinks: enableSkillLinks
        )
        collapsedKey = key
        collapsedRendered = built
        return built
    }

    func expandedText(
        for bodyText: String,
        mentions: [SlashCommandMention],
        iconColor: UIColor,
        iconSize: CGFloat,
        enableSkillLinks: Bool
    ) -> Text {
        let key = RenderKey(
            text: bodyText,
            mentions: mentions,
            iconColor: iconColor,
            iconSize: iconSize,
            enableSkillLinks: enableSkillLinks
        )
        if let cached = expandedRendered, expandedKey == key {
            return cached
        }
        let built = SlashCommandTextRenderer.render(
            text: bodyText,
            mentions: mentions,
            iconColor: iconColor,
            iconSize: iconSize,
            enableSkillLinks: enableSkillLinks
        )
        expandedKey = key
        expandedRendered = built
        return built
    }
}

@MainActor
private final class LongPromptInteractionGuard {
    var lastInteractiveTapAt: CFTimeInterval = 0
}

/// 超长用户提示词气泡：
/// - 折叠态仅渲染截断后的 O(1) 轻量预览切片 + `.lineLimit(9)` + 缓存，消除收起/展开全量正则与 CoreText 排版延迟；
/// - 点击气泡正文、任意空白处、底栏或顶部悬浮条均可直接收起/展开，同时完整保留链接点击、长引用展开与长按菜单。
private struct LongUserPromptBubble: View {
    let messageId: String
    let bodyText: String
    let meta: LongUserPromptMeta
    let quotes: [QuotedTextItem]
    let slashCommands: [SlashCommandMention]
    let scale: CGFloat
    let palette: UserBubblePalette
    @Binding var isExpanded: Bool

    @Environment(\.openURL) private var parentOpenURL
    @Environment(\.chatStickyCollapseTracker) private var stickyTracker
    @State private var renderCache = LongPromptRenderCache()
    @State private var interactionGuard = LongPromptInteractionGuard()

    private var stickyID: String {
        "user-long-prompt-\(messageId)"
    }

    private var stickyTitle: String {
        meta.stickyTitle.isEmpty ? String(localized: "长提示词") : meta.stickyTitle
    }

    private var hasInteractiveChildren: Bool {
        let activeText = isExpanded ? bodyText : renderCache.previewString(for: bodyText)
        if MarkdownContentView.containsWebURLScheme(activeText) {
            return true
        }
        if slashCommands.contains(where: { !($0.definitionPath?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ?? true) }) {
            return true
        }
        return quotes.contains(where: {
            let trimmed = $0.content.trimmingCharacters(in: .whitespacesAndNewlines)
            return trimmed.count > 120 || trimmed.contains("\n")
        })
    }

    private func toggleExpanded() {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        if isExpanded {
            if let fastCollapse = stickyTracker?.onRequestFastCollapse {
                fastCollapse(stickyID, messageId, false) {
                    isExpanded = false
                }
            } else {
                withAnimation(.easeInOut(duration: 0.2)) {
                    isExpanded = false
                }
            }
        } else {
            withAnimation(.easeInOut(duration: 0.2)) {
                isExpanded = true
            }
        }
    }

    private func handleBodyTap() {
        let tapTime = CACurrentMediaTime()
        guard tapTime - interactionGuard.lastInteractiveTapAt > 0.25 else { return }
        if hasInteractiveChildren {
            // 同一 touchesEnded 周期内若链接或长引用子按钮也触发，其回调会立即刷新 lastInteractiveTapAt，
            // 下一主循环微拍（< 1ms，同一 VSync 帧内）即可无延迟跳过折叠，不误伤链接点击。
            DispatchQueue.main.async {
                guard interactionGuard.lastInteractiveTapAt < tapTime - 0.01,
                      CACurrentMediaTime() - interactionGuard.lastInteractiveTapAt > 0.25 else {
                    return
                }
                toggleExpanded()
            }
        } else {
            toggleExpanded()
        }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            VStack(alignment: .leading, spacing: 8) {
                if !quotes.isEmpty {
                    VStack(alignment: .leading, spacing: 6) {
                        ForEach(quotes) { q in
                            UserBubbleQuotedTextCard(
                                quote: q,
                                scale: scale,
                                palette: palette,
                                onToggleLongQuote: {
                                    interactionGuard.lastInteractiveTapAt = CACurrentMediaTime()
                                }
                            )
                        }
                    }
                }
                if !bodyText.isEmpty {
                    if isExpanded {
                        renderCache.expandedText(
                            for: bodyText,
                            mentions: slashCommands,
                            iconColor: palette.iconUIColor,
                            iconSize: 15 * scale,
                            enableSkillLinks: true
                        )
                        .font(.system(size: 15.5 * scale))
                        .foregroundColor(palette.foreground)
                        .tint(palette.foreground)
                        .frame(maxWidth: .infinity, alignment: .topLeading)
                        .fixedSize(horizontal: false, vertical: true)
                        .transition(.identity)
                    } else {
                        ZStack(alignment: .bottom) {
                            renderCache.collapsedText(
                                for: bodyText,
                                mentions: slashCommands,
                                iconColor: palette.iconUIColor,
                                iconSize: 15 * scale,
                                enableSkillLinks: true
                            )
                            .font(.system(size: 15.5 * scale))
                            .foregroundColor(palette.foreground)
                            .tint(palette.foreground)
                            .lineLimit(9)
                            .frame(maxWidth: .infinity, alignment: .topLeading)
                            .frame(maxHeight: 136 * scale, alignment: .top)
                            .clipped()

                            LinearGradient(
                                stops: [
                                    .init(color: palette.background.opacity(0.0), location: 0.0),
                                    .init(color: palette.background.opacity(0.72), location: 0.58),
                                    .init(color: palette.background, location: 1.0)
                                ],
                                startPoint: .top,
                                endPoint: .bottom
                            )
                            .frame(height: 44 * scale)
                            .allowsHitTesting(false)
                        }
                        .transition(.identity)
                    }
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 14)
            .padding(.top, 10)
            .padding(.bottom, isExpanded ? 10 : 4)
            .contentShape(Rectangle())
            .environment(\.openURL, OpenURLAction { url in
                interactionGuard.lastInteractiveTapAt = CACurrentMediaTime()
                parentOpenURL(url)
                return .handled
            })
            .simultaneousGesture(
                TapGesture().onEnded {
                    handleBodyTap()
                }
            )

            Button {
                toggleExpanded()
            } label: {
                VStack(alignment: .leading, spacing: 0) {
                    Rectangle()
                        .fill(palette.dividerColor)
                        .frame(height: 0.5)
                        .padding(.horizontal, 14)

                    HStack(spacing: 6) {
                        Text(
                            meta.lineCount == 1
                                ? String(localized: "1 行 · \(meta.formattedCharCount) 字", locale: AppUILanguage.westernDigitLocale)
                                : String(localized: "\(meta.lineCount) 行 · \(meta.formattedCharCount) 字", locale: AppUILanguage.westernDigitLocale)
                        )
                            .font(.system(size: 11.5 * scale, weight: .medium).monospacedDigit())
                            .foregroundColor(palette.secondaryForeground)
                            .lineLimit(1)
                        Spacer(minLength: 8)
                        HStack(spacing: 3.5) {
                            Text(isExpanded ? String(localized: "收起") : String(localized: "展开全文"))
                                .font(.system(size: 12 * scale, weight: .semibold))
                            Image(systemName: isExpanded ? "chevron.up" : "chevron.down")
                                .font(.system(size: 10 * scale, weight: .bold))
                        }
                        .foregroundColor(palette.foreground)
                        .padding(.horizontal, 9)
                        .padding(.vertical, 3.5)
                        .background(palette.pillBackground, in: Capsule())
                    }
                    .padding(.horizontal, 14)
                    .padding(.vertical, 8.5)
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityIdentifier("mgy.longPromptToggleButton")
            .accessibilityLabel(isExpanded ? String(localized: "折叠提示词") : String(localized: "展开提示词"))
        }
        .background(palette.background)
        .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 18, style: .continuous)
                .strokeBorder(palette.borderColor ?? .clear, lineWidth: 0.6)
        )
        .chatStickyCollapsible(
            id: stickyID,
            title: stickyTitle,
            scrollAnchorID: messageId,
            depth: 0,
            isExpanded: isExpanded
        ) {
            isExpanded = false
        }
    }
}

private struct UserBubbleQuotedTextCard: View {
    let quote: QuotedTextItem
    let scale: CGFloat
    let palette: UserBubblePalette
    var onToggleLongQuote: (() -> Void)? = nil

    @State private var isExpanded = false

    private var previewText: String {
        let trimmed = quote.content.trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? quote.content : trimmed
    }

    private var isLongQuote: Bool {
        previewText.count > 120 || previewText.contains("\n")
    }

    var body: some View {
        Button {
            guard isLongQuote else { return }
            onToggleLongQuote?()
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            withAnimation(.easeInOut(duration: 0.18)) {
                isExpanded.toggle()
            }
        } label: {
            VStack(alignment: .leading, spacing: 3) {
                HStack(spacing: 4) {
                    Image(systemName: "quote.opening")
                        .font(.system(size: 10 * scale, weight: .semibold))
                        .foregroundColor(palette.foreground.opacity(0.82))
                    Text(quote.displayLabel?.isEmpty == false ? (quote.displayLabel ?? String(localized: "引用回复")) : String(localized: "引用回复"))
                        .font(.system(size: 11 * scale, weight: .semibold))
                        .foregroundColor(palette.foreground.opacity(0.82))
                    if isLongQuote {
                        Spacer(minLength: 4)
                        Image(systemName: isExpanded ? "chevron.up" : "chevron.down")
                            .font(.system(size: 9.5 * scale, weight: .semibold))
                            .foregroundColor(palette.foreground.opacity(0.68))
                    }
                }

                Text(previewText)
                    .font(.system(size: 13 * scale))
                    .foregroundColor(palette.foreground.opacity(0.94))
                    .lineLimit(isExpanded ? nil : 3)
                    .multilineTextAlignment(.leading)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .padding(.leading, 17)
            .padding(.trailing, 10)
            .padding(.vertical, 7)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(palette.overlaySurface)
            .overlay(alignment: .leading) {
                Capsule(style: .continuous)
                    .fill(palette.quoteBarColor)
                    .frame(width: 3)
                    .padding(.leading, 8)
                    .padding(.vertical, 6)
            }
            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
            .fixedSize(horizontal: false, vertical: true)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(String(localized: "引用内容"))
    }
}


