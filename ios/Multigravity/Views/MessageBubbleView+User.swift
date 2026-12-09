import SwiftUI
import Photos

extension MessageBubbleView {
    var userAttachmentItems: [IdentifiableImage] {
        message.attachmentImages
    }
    
    var userBubble: some View {
        let parsed = AttachmentRules.parseBlock(message.content)
        let isVoiceMessage = VoiceTranscriptCleaner.isVoiceMessage(body: parsed.body, files: parsed.files)
        let isScheduledTaskMessage = !isVoiceMessage && (isScheduledTaskPrompt || message.isScheduledTask == true) && !parsed.body.isEmpty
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
                VoiceInteractionUserBubble(bodyText: parsed.body, onCopy: { copyWholeText(parsed.body) })
            } else if isScheduledTaskMessage {
                ScheduledTaskUserBubble(
                    bodyText: parsed.body,
                    slashCommands: message.slashCommands ?? [],
                    isExpanded: $isScheduledPromptExpanded
                )
            } else if !parsed.body.isEmpty {
                let scale = bodyScale
                SlashCommandTextRenderer.render(
                    text: parsed.body,
                    mentions: message.slashCommands ?? [],
                    iconColor: .white.withAlphaComponent(0.85),
                    iconSize: 15 * scale,
                    enableSkillLinks: true
                )
                .font(.system(size: 15.5 * scale))
                .foregroundColor(.white)
                .tint(.white)
                .padding(.horizontal, 14)
                .padding(.vertical, 10)
                .background(Color.indigo)
                .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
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
                }
                let userExportText: String = {
                    if isVoiceMessage {
                        let cleaned = VoiceTranscriptCleaner.clean(parsed.body)
                        return cleaned.isEmpty ? parsed.body : cleaned
                    }
                    return parsed.body
                }()
                if !parsed.body.isEmpty {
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
        pattern: #"<(?:voice_instructions|instructions)>[\s\S]*?(?:</(?:voice_instructions|instructions)>|(?=<talker_agent_context>)|$)"#,
        options: .caseInsensitive
    )
    static let contextBlockRegex = try? NSRegularExpression(
        pattern: #"<talker_agent_context>([\s\S]*?)(?:</talker_agent_context>|$)"#,
        options: .caseInsensitive
    )
    static let tagRegex = try? NSRegularExpression(
        pattern: #"</?(?:voice_instructions|instructions|talker_agent_context)>"#,
        options: .caseInsensitive
    )
    static let timestampRegex = try? NSRegularExpression(
        pattern: #"^\[\d{4}[-/]\d{2}[-/]\d{2}[ T][^\]]+\]\s*|^\[\d{2}:\d{2}(?::\d{2})?\]\s*"#
    )
    static let roleRegex = try? NSRegularExpression(
        pattern: #"^(user|human|me|用户|我|talker|agent|assistant|ai|智能体|助手|语音)\s*[:：]\s*"#,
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
        if trimmed.contains("<voice_instructions>") || trimmed.contains("</voice_instructions>") {
            return true
        }
        if trimmed.contains("talker:") && (trimmed.contains("user:") || trimmed.contains("[202")) {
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

/// 语音交互用户气泡：默认显示 Antigravity 专属 Voice 图标，点击可展开查看清洗后的对话详情
struct VoiceInteractionUserBubble: View {
    let bodyText: String
    let onCopy: () -> Void
    @Environment(\.isShareExport) private var isShareExport
    @State private var isExpanded: Bool = false

    private var bodyScale: CGFloat {
        isShareExport ? 1.0 : AppSettings.shared.fontSizeScale.bodyScale
    }

    private var cleanedText: String {
        VoiceTranscriptCleaner.clean(bodyText)
    }

    var body: some View {
        let scale = bodyScale
        Button {
            if !cleanedText.isEmpty {
                withAnimation(.easeInOut(duration: 0.2)) {
                    isExpanded.toggle()
                }
            }
        } label: {
            Group {
                if !isExpanded {
                    HStack(spacing: 6) {
                        AntigravityVoiceShape()
                            .fill(Color.white)
                            .frame(width: 18 * scale, height: 18 * scale)
                        Text("语音交互")
                            .font(.system(size: 14 * scale, weight: .medium))
                            .foregroundColor(.white)
                    }
                } else {
                    VStack(alignment: .leading, spacing: 8) {
                        HStack(spacing: 6) {
                            AntigravityVoiceShape()
                                .fill(Color.white.opacity(0.85))
                                .frame(width: 16 * scale, height: 16 * scale)
                            Text("语音交互")
                                .font(.system(size: 12 * scale, weight: .semibold))
                                .foregroundColor(.white.opacity(0.85))
                        }
                        Text(cleanedText)
                            .font(.system(size: 14.5 * scale))
                            .foregroundColor(.white)
                            .lineSpacing(3 * scale)
                            .multilineTextAlignment(.leading)
                    }
                    .frame(maxWidth: 320, alignment: .leading)
                }
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 10)
            .background(Color.indigo)
            .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
        }
        .buttonStyle(.plain)
        .contextMenu {
            if !cleanedText.isEmpty {
                Button {
                    withAnimation {
                        isExpanded.toggle()
                    }
                } label: {
                    Label(isExpanded ? String(localized: "折叠语音") : String(localized: "展开详情"), systemImage: isExpanded ? "arrow.down.right.and.arrow.up.left" : "arrow.up.left.and.arrow.down.right")
                }
                Button {
                    UIPasteboard.general.string = cleanedText
                } label: {
                    Label("复制语音内容", systemImage: "doc.on.doc")
                }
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

    private var bodyScale: CGFloat {
        isShareExport ? 1.0 : AppSettings.shared.fontSizeScale.bodyScale
    }

    var body: some View {
        let scale = bodyScale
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
                            .foregroundColor(.white)
                        Text("定时任务")
                            .font(.system(size: 14 * scale, weight: .medium))
                            .foregroundColor(.white)
                    }
                } else {
                    VStack(alignment: .leading, spacing: 8) {
                        HStack(spacing: 6) {
                            Image(systemName: "alarm")
                                .font(.system(size: 14 * scale, weight: .semibold))
                                .foregroundColor(.white.opacity(0.85))
                            Text("定时任务")
                                .font(.system(size: 12 * scale, weight: .semibold))
                                .foregroundColor(.white.opacity(0.85))
                        }
                        SlashCommandTextRenderer.render(
                            text: bodyText,
                            mentions: slashCommands,
                            iconColor: .white.withAlphaComponent(0.85),
                            iconSize: 15 * scale,
                            enableSkillLinks: true
                        )
                        .font(.system(size: 14.5 * scale))
                        .foregroundColor(.white)
                        .tint(.white)
                        .lineSpacing(3 * scale)
                        .multilineTextAlignment(.leading)
                    }
                }
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 10)
            .background(Color.indigo)
            .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
        }
        .buttonStyle(.plain)
        .accessibilityLabel(String(localized: "定时任务"))
        .accessibilityHint(isExpanded ? String(localized: "点击折叠提示词") : String(localized: "点击展开完整提示词"))
    }
}

