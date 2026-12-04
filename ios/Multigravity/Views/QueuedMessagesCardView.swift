import SwiftUI

@MainActor
private enum QueueExpandMemory {
    static var byCascade: [String: Bool] = [:]
}

public struct QueuedMessagesCardView: View {
    public let cascadeId: String
    public let items: [QueuedMessageItem]
    public let hasActiveBackgroundWork: Bool
    public let blockingWorkNames: [String]
    public let inFlightClientIds: Set<String>
    public let deliveredClientIds: Set<String>
    public let confirmingClientIds: Set<String>
    public let queueMode: String
    public let onToggleQueueMode: (@MainActor @Sendable () -> Void)?
    public let onSendNow: @MainActor @Sendable (QueuedMessageItem) -> Void
    public let onEdit: @MainActor @Sendable (QueuedMessageItem) -> Void
    public let onDelete: @MainActor @Sendable (QueuedMessageItem) -> Void
    public let onToggleExpand: (@MainActor @Sendable (Bool) -> Void)?
    
    @State private var isExpanded: Bool = true
    @State private var tappedActionItemIds: Set<String> = []
    @State private var previewImage: IdentifiableImage? = nil
    @State private var previewVideo: DraftVideoPreviewItem? = nil
    @State private var previewQueuedItem: QueuedMessageItem? = nil
    
    public init(
        cascadeId: String = "",
        items: [QueuedMessageItem],
        hasActiveBackgroundWork: Bool = false,
        blockingWorkNames: [String] = [],
        inFlightClientIds: Set<String> = [],
        deliveredClientIds: Set<String> = [],
        confirmingClientIds: Set<String> = [],
        queueMode: String = "merge",
        onToggleQueueMode: (@MainActor @Sendable () -> Void)? = nil,
        onSendNow: @escaping @MainActor @Sendable (QueuedMessageItem) -> Void,
        onEdit: @escaping @MainActor @Sendable (QueuedMessageItem) -> Void,
        onDelete: @escaping @MainActor @Sendable (QueuedMessageItem) -> Void,
        onToggleExpand: (@MainActor @Sendable (Bool) -> Void)? = nil
    ) {
        self.cascadeId = cascadeId
        self.items = items
        self.hasActiveBackgroundWork = hasActiveBackgroundWork
        self.blockingWorkNames = blockingWorkNames
        self.inFlightClientIds = inFlightClientIds
        self.deliveredClientIds = deliveredClientIds
        self.confirmingClientIds = confirmingClientIds
        self.queueMode = queueMode
        self.onToggleQueueMode = onToggleQueueMode
        self.onSendNow = onSendNow
        self.onEdit = onEdit
        self.onDelete = onDelete
        self.onToggleExpand = onToggleExpand
        if !cascadeId.isEmpty, let remembered = QueueExpandMemory.byCascade[cascadeId] {
            _isExpanded = State(initialValue: remembered)
        }
    }

    private var aggregateDeliveryStatus: MessageDeliveryStatus? {
        var sawConfirming = false
        var sawDelivered = false
        for item in items {
            guard let cid = item.clientMessageId, !cid.isEmpty else { continue }
            if inFlightClientIds.contains(cid) { return .sending }
            if confirmingClientIds.contains(cid) { sawConfirming = true }
            if deliveredClientIds.contains(cid) { sawDelivered = true }
        }
        if sawConfirming { return .confirming }
        if sawDelivered { return .delivered }
        return nil
    }

    private func deliveryStatus(for item: QueuedMessageItem) -> MessageDeliveryStatus? {
        guard let cid = item.clientMessageId, !cid.isEmpty else { return nil }
        if inFlightClientIds.contains(cid) { return .sending }
        if confirmingClientIds.contains(cid) { return .confirming }
        if deliveredClientIds.contains(cid) { return .delivered }
        return nil
    }

    private func toggleExpandState() {
        onToggleExpand?(!isExpanded)
        withAnimation(.spring(response: 0.30, dampingFraction: 0.86)) {
            isExpanded.toggle()
        }
        if !cascadeId.isEmpty {
            QueueExpandMemory.byCascade[cascadeId] = isExpanded
        }
    }

    private var statusSubtitleText: String {
        guard hasActiveBackgroundWork else {
            return String(localized: "当前任务完成后自动发送")
        }
        let cleaned = blockingWorkNames
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }
        if cleaned.isEmpty {
            return String(localized: "后台任务运行中，完成后出列")
        }
        let sep = AppUILanguage.current.usesIdeographicComma ? "、" : ", "
        let head = cleaned.prefix(2).joined(separator: sep)
        if cleaned.count > 2 {
            return String(localized: "等待 \(head) 等\(cleaned.count)项完成后出列")
        }
        return String(localized: "等待 \(head) 完成后出列")
    }
    
    public var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            // Expandable Content ABOVE the stationary Header Row so expanding grows upward and
            // collapsing shrinks downward — keeping the expand/collapse tap target in the exact same position!
            if isExpanded {
                VStack(spacing: 6) {
                    ForEach(items) { item in
                        let isItemActionDisabled = tappedActionItemIds.contains(item.id)
                        let itemDeliveryStatus = deliveryStatus(for: item)
                        QueuedMessageRowView(
                            item: item,
                            deliveryStatus: itemDeliveryStatus,
                            isActionDisabled: isItemActionDisabled,
                            onPreviewItem: {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                previewQueuedItem = item
                            },
                            onSendNow: {
                                guard !tappedActionItemIds.contains(item.id) else { return }
                                // When background work is active, onSendNow only opens a confirmation alert;
                                // do not lock the row disabled in case the user cancels the alert.
                                if !hasActiveBackgroundWork {
                                    lockItemActionBriefly(item.id)
                                }
                                onSendNow(item)
                            },
                            onEdit: {
                                guard !tappedActionItemIds.contains(item.id) else { return }
                                lockItemActionBriefly(item.id)
                                onEdit(item)
                            },
                            onDelete: {
                                guard !tappedActionItemIds.contains(item.id) else { return }
                                lockItemActionBriefly(item.id)
                                onDelete(item)
                            },
                            onPreviewImage: { image in
                                previewImage = image
                            }
                        )
                        
                        if item.id != items.last?.id {
                            Divider().opacity(0.5)
                        }
                    }
                    Divider().opacity(0.55)
                        .padding(.top, 2)
                }
                .clipped()
                .zIndex(1)
                .transition(
                    .asymmetric(
                        insertion: .opacity.combined(with: .scale(scale: 0.98, anchor: .bottom)),
                        removal: .opacity
                    )
                )
            }

            // Stationary Bottom Header Row (anchored right above the composer — full row tappable!)
            HStack(spacing: 8) {
                Button(action: toggleExpandState) {
                    HStack(spacing: 7) {
                        Text("队列")
                            .font(.system(size: 14, weight: .semibold))
                            .foregroundColor(.primary)
                        
                        // Count Badge
                        Text("\(items.count)")
                            .font(.system(size: 11, weight: .bold))
                            .foregroundColor(.secondary)
                            .padding(.horizontal, 7)
                            .padding(.vertical, 2.5)
                            .background(Color(uiColor: .tertiarySystemFill))
                            .clipShape(Capsule())
                        
                        // Show aggregate delivery status on the collapsed header too!
                        if !isExpanded, let aggStatus = aggregateDeliveryStatus {
                            QueuedDeliveryStatusGlyph(status: aggStatus)
                                .accessibilityIdentifier("mgy.queuedHeaderDeliveryStatus")
                        }
                        
                        if hasActiveBackgroundWork {
                            Circle()
                                .fill(Color.orange)
                                .frame(width: 6, height: 6)
                        }

                        Text(statusSubtitleText)
                            .font(.system(size: 12))
                            .foregroundColor(hasActiveBackgroundWork ? .orange : .secondary)
                            .lineLimit(1)
                            .truncationMode(.tail)
                        
                        Spacer(minLength: 4)
                    }
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityIdentifier("mgy.queuedHeaderToggle")
                .accessibilityHint(isExpanded ? String(localized: "折叠队列") : String(localized: "展开队列"))

                // Queue Dispatch Mode Toggle (合并发送 / 逐个发送, default: merge)
                if let onToggleQueueMode {
                    let isMerge = (queueMode != "sequential")
                    Button(action: onToggleQueueMode) {
                        HStack(spacing: 3) {
                            Image(systemName: isMerge ? "arrow.triangle.merge" : "list.number")
                                .font(.system(size: 9.5, weight: .semibold))
                            Text(isMerge ? String(localized: "合并") : String(localized: "逐个"))
                                .font(.system(size: 11, weight: .medium))
                        }
                        .foregroundColor(.secondary)
                        .padding(.horizontal, 7)
                        .padding(.vertical, 3.5)
                        .background(Color(uiColor: .tertiarySystemFill))
                        .clipShape(Capsule())
                    }
                    .buttonStyle(.plain)
                    .accessibilityIdentifier("mgy.queueModeToggle")
                    .accessibilityLabel(isMerge ? String(localized: "合并发送") : String(localized: "逐个发送"))
                    .help(isMerge ? String(localized: "当前合并发送，点按切换为逐个发送") : String(localized: "当前逐个发送，点按切换为合并发送"))
                }

                // Chevron visual indicator (also taps toggleExpandState)
                Button(action: toggleExpandState) {
                    Image(systemName: "chevron.down")
                        .font(.system(size: 13, weight: .bold))
                        .foregroundColor(.secondary)
                        .rotationEffect(.degrees(isExpanded ? 0 : 180))
                        .frame(width: 26, height: 26)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .help(isExpanded ? String(localized: "折叠队列") : String(localized: "展开队列"))
            }
            .zIndex(10)
        }
        .frame(maxWidth: .infinity, alignment: .bottomLeading)
        .clipped()
        .padding(.horizontal, 16)
        .padding(.vertical, 12)
        .background(Color(uiColor: .secondarySystemGroupedBackground))
        .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 18, style: .continuous)
                .stroke(Color.primary.opacity(0.08), lineWidth: 0.8)
        )
        .shadow(color: Color.black.opacity(0.12), radius: 10, x: 0, y: 4)
        .padding(.horizontal, 12)
        .padding(.bottom, 6)
        .onChange(of: cascadeId) { _, newId in
            if !newId.isEmpty {
                isExpanded = QueueExpandMemory.byCascade[newId] ?? true
            }
        }
        .onChange(of: items) { _, newItems in
            let validIds = Set(newItems.map(\.id))
            tappedActionItemIds = tappedActionItemIds.intersection(validIds)
            if let openId = previewQueuedItem?.id, !validIds.contains(openId) {
                previewQueuedItem = nil
            }
        }
        .sheet(item: $previewQueuedItem) { item in
            QueuedMessagePreviewSheet(
                item: item,
                deliveryStatus: deliveryStatus(for: item),
                onPreviewImage: { img in
                    previewQueuedItem = nil
                    DispatchQueue.main.asyncAfter(deadline: .now() + 0.25) {
                        previewImage = img
                    }
                },
                onPreviewVideo: { vid in
                    previewQueuedItem = nil
                    DispatchQueue.main.asyncAfter(deadline: .now() + 0.25) {
                        previewVideo = vid
                    }
                },
                onSendNow: {
                    previewQueuedItem = nil
                    if !hasActiveBackgroundWork {
                        lockItemActionBriefly(item.id)
                    }
                    onSendNow(item)
                },
                onEdit: {
                    previewQueuedItem = nil
                    lockItemActionBriefly(item.id)
                    onEdit(item)
                },
                onDelete: {
                    previewQueuedItem = nil
                    lockItemActionBriefly(item.id)
                    onDelete(item)
                }
            )
            .presentationDetents([.medium, .large])
            .presentationDragIndicator(.visible)
        }
        .fullScreenCover(item: $previewImage) { item in
            ImageViewerSheet(item: item)
                .presentationBackground(.clear)
                .ignoresSafeArea()
        }
        .fullScreenCover(item: $previewVideo) { item in
            DraftVideoPreviewSheet(item: item)
        }
    }

    private func lockItemActionBriefly(_ itemId: String) {
        tappedActionItemIds.insert(itemId)
        Task { @MainActor in
            try? await Task.sleep(nanoseconds: 2_000_000_000)
            tappedActionItemIds.remove(itemId)
        }
    }
}

// MARK: - Minimalist Delivery Status Glyph

private struct QueuedDeliveryStatusGlyph: View {
    let status: MessageDeliveryStatus

    var body: some View {
        Group {
            switch status {
            case .sending:
                ProgressView()
                    .scaleEffect(0.52)
                    .tint(.secondary)
                    .frame(width: 12, height: 12)
                    .accessibilityLabel(String(localized: "发送中"))
            case .delivered:
                Image(systemName: "checkmark.circle.fill")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(Color.secondary)
                    .frame(width: 12, height: 12)
                    .accessibilityLabel(String(localized: "已送达"))
            case .confirming:
                Image(systemName: "clock")
                    .font(.system(size: 10.5, weight: .medium))
                    .foregroundStyle(Color.secondary.opacity(0.68))
                    .frame(width: 12, height: 12)
                    .accessibilityLabel(String(localized: "等待服务端确认"))
            }
        }
    }
}

// MARK: - Row View

private struct QueuedMessageRowView: View {
    let item: QueuedMessageItem
    let deliveryStatus: MessageDeliveryStatus?
    let isActionDisabled: Bool
    let onPreviewItem: () -> Void
    let onSendNow: () -> Void
    let onEdit: () -> Void
    let onDelete: () -> Void
    let onPreviewImage: (IdentifiableImage) -> Void
    
    var body: some View {
        let parsed = AttachmentRules.parseBlock(item.text)
        let bodyScale = AppSettings.shared.fontSizeScale.bodyScale
        let cleanBody = parsed.body.trimmingCharacters(in: .whitespacesAndNewlines)
        let hasParsedFiles = !parsed.files.isEmpty
        let hasVideoFile = parsed.files.contains { AttachmentRules.isVideoName($0.name) }
        let displayLabel: String = {
            if !cleanBody.isEmpty { return cleanBody }
            if hasVideoFile { return String(localized: "视频") }
            if hasParsedFiles { return parsed.files.first?.name ?? String(localized: "附件") }
            return item.hasAttachments ? String(localized: "图片") : ""
        }()

        HStack(alignment: .center, spacing: 10) {
            // Attached thumbnail(s) if present (matching desktop Antigravity)
            if item.hasAttachments {
                QueuedAttachmentThumbnailsView(item: item, onPreviewImage: onPreviewImage)
            } else if hasVideoFile {
                Button(action: onPreviewItem) {
                    RoundedRectangle(cornerRadius: 6, style: .continuous)
                        .fill(Color(uiColor: .tertiarySystemFill))
                        .frame(width: 30, height: 30)
                        .overlay(
                            Image(systemName: "play.fill")
                                .font(.system(size: 12, weight: .bold))
                                .foregroundColor(.secondary)
                        )
                }
                .buttonStyle(.plain)
            }
            
            Button(action: onPreviewItem) {
                VStack(alignment: .leading, spacing: 3) {
                    Text(displayLabel)
                        .font(.system(size: 14 * bodyScale))
                        .lineSpacing(2 * bodyScale)
                        .foregroundColor(.primary)
                        .lineLimit(3)
                        .multilineTextAlignment(.leading)
                    HStack(spacing: 6) {
                        if hasParsedFiles {
                            HStack(spacing: 3) {
                                Image(systemName: hasVideoFile ? "video.fill" : "paperclip")
                                    .font(.system(size: 10, weight: .medium))
                                Text("\(parsed.files.count)")
                                    .font(.system(size: 10.5, weight: .medium))
                                    .monospacedDigit()
                            }
                            .foregroundColor(.secondary)
                        }
                        if let deliveryStatus {
                            QueuedDeliveryStatusGlyph(status: deliveryStatus)
                                .accessibilityIdentifier("mgy.queuedDeliveryStatus")
                        }
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .animation(.easeInOut(duration: 0.2), value: deliveryStatus)
            .accessibilityHint(String(localized: "轻点预览队列消息全文与附件"))
            
            // Action Decorators (Send Now, Edit, Delete)
            HStack(spacing: 6) {
                // Send Now
                Button(action: onSendNow) {
                    Image(systemName: "arrow.right.circle.fill")
                        .font(.system(size: 20))
                        .foregroundColor(.accentColor.opacity(isActionDisabled ? 0.4 : 1.0))
                }
                .buttonStyle(.plain)
                .disabled(isActionDisabled)
                .help("立即发送")
                
                // Edit
                Button(action: onEdit) {
                    Image(systemName: "pencil.circle.fill")
                        .font(.system(size: 20))
                        .foregroundColor(.secondary.opacity(isActionDisabled ? 0.4 : 1.0))
                }
                .buttonStyle(.plain)
                .disabled(isActionDisabled)
                .help("编辑")
                
                // Delete
                Button(action: onDelete) {
                    Image(systemName: "trash.circle.fill")
                        .font(.system(size: 20))
                        .foregroundColor(.red.opacity(isActionDisabled ? 0.35 : 0.85))
                }
                .buttonStyle(.plain)
                .disabled(isActionDisabled)
                .help("删除")
            }
        }
        .padding(.vertical, 6)
    }
}

// MARK: - Attachment Thumbnails View

private struct QueuedAttachmentThumbnailsView: View {
    let item: QueuedMessageItem
    let onPreviewImage: (IdentifiableImage) -> Void
    
    @State private var decodedImages: [UIImage] = []
    
    var body: some View {
        HStack(spacing: 4) {
            if !decodedImages.isEmpty {
                ForEach(Array(decodedImages.prefix(2).enumerated()), id: \.offset) { _, uiImg in
                    Button(action: {
                        onPreviewImage(IdentifiableImage(image: uiImg))
                    }) {
                        Image(uiImage: uiImg)
                            .resizable()
                            .scaledToFill()
                            .frame(width: 30, height: 30)
                            .background(Color(uiColor: .tertiarySystemFill))
                            .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
                            .overlay(
                                RoundedRectangle(cornerRadius: 6, style: .continuous)
                                    .stroke(Color.primary.opacity(0.12), lineWidth: 0.8)
                            )
                    }
                    .buttonStyle(.plain)
                }
            } else if let urls = item.imageUrls, !urls.isEmpty {
                ForEach(Array(urls.prefix(2).enumerated()), id: \.offset) { _, urlStr in
                    if let url = URL(string: urlStr) {
                        Button(action: {
                            onPreviewImage(IdentifiableImage(url: url))
                        }) {
                            GatewayAsyncThumbnailView(
                                url: url,
                                fallbackImage: nil,
                                size: 30,
                                iconFontSize: 13,
                                progressScale: 0.6
                            )
                            .background(Color(uiColor: .tertiarySystemFill))
                            .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
                            .overlay(
                                RoundedRectangle(cornerRadius: 6, style: .continuous)
                                    .stroke(Color.primary.opacity(0.12), lineWidth: 0.8)
                            )
                        }
                        .buttonStyle(.plain)
                    }
                }
            } else {
                // Placeholder while decoding in background
                RoundedRectangle(cornerRadius: 6, style: .continuous)
                    .fill(Color(uiColor: .tertiarySystemFill))
                    .frame(width: 30, height: 30)
                    .overlay(
                        Image(systemName: "photo")
                            .font(.system(size: 13))
                            .foregroundColor(.secondary)
                    )
            }
        }
        .task(id: item.media) {
            decodedImages = item.decodedImages()
        }
    }
}

// MARK: - Queued Message Full Preview Sheet

private struct QueuedMessagePreviewSheet: View {
    let item: QueuedMessageItem
    let deliveryStatus: MessageDeliveryStatus?
    let onPreviewImage: (IdentifiableImage) -> Void
    let onPreviewVideo: (DraftVideoPreviewItem) -> Void
    let onSendNow: () -> Void
    let onEdit: () -> Void
    let onDelete: () -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var decodedImages: [UIImage] = []

    var body: some View {
        let parsed = AttachmentRules.parseBlock(item.text)
        let videoFiles = parsed.files.filter { AttachmentRules.isVideoName($0.name) }
        let nonVideoFiles = parsed.files.filter { !AttachmentRules.isVideoName($0.name) }

        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 14) {
                    if !decodedImages.isEmpty || (item.imageUrls?.isEmpty == false) || !videoFiles.isEmpty {
                        ScrollView(.horizontal, showsIndicators: false) {
                            HStack(spacing: 10) {
                                ForEach(Array(decodedImages.enumerated()), id: \.offset) { _, uiImg in
                                    Button(action: { onPreviewImage(IdentifiableImage(image: uiImg)) }) {
                                        Image(uiImage: uiImg)
                                            .resizable()
                                            .scaledToFill()
                                            .frame(width: 112, height: 112)
                                            .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
                                            .overlay(
                                                RoundedRectangle(cornerRadius: 14, style: .continuous)
                                                    .stroke(Color.primary.opacity(0.12), lineWidth: 0.8)
                                            )
                                    }
                                    .buttonStyle(.plain)
                                }
                                if decodedImages.isEmpty, let urls = item.imageUrls {
                                    ForEach(Array(urls.enumerated()), id: \.offset) { _, urlStr in
                                        if let url = URL(string: urlStr) {
                                            Button(action: { onPreviewImage(IdentifiableImage(url: url)) }) {
                                                GatewayAsyncThumbnailView(
                                                    url: url,
                                                    fallbackImage: nil,
                                                    size: 112,
                                                    iconFontSize: 22,
                                                    progressScale: 0.8
                                                )
                                                .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
                                                .overlay(
                                                    RoundedRectangle(cornerRadius: 14, style: .continuous)
                                                        .stroke(Color.primary.opacity(0.12), lineWidth: 0.8)
                                                )
                                            }
                                            .buttonStyle(.plain)
                                        }
                                    }
                                }
                                ForEach(videoFiles) { vf in
                                    MessageVideoThumbnailCard(file: vf, size: 112, onPreview: onPreviewVideo)
                                }
                            }
                            .padding(.vertical, 2)
                        }
                    }

                    if !nonVideoFiles.isEmpty {
                        VStack(alignment: .leading, spacing: 6) {
                            ForEach(nonVideoFiles) { f in
                                HStack(spacing: 8) {
                                    FileTypeBadge(fileName: f.name, size: 30)
                                    VStack(alignment: .leading, spacing: 1) {
                                        Text(f.name)
                                            .font(.system(size: 13, weight: .medium))
                                            .lineLimit(1)
                                            .truncationMode(.middle)
                                        Text(f.sizeLabel)
                                            .font(.system(size: 11))
                                            .foregroundColor(.secondary)
                                    }
                                    Spacer(minLength: 0)
                                }
                                .padding(8)
                                .background(Color(uiColor: .secondarySystemGroupedBackground))
                                .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                            }
                        }
                    }

                    let cleanBody = parsed.body.trimmingCharacters(in: .whitespacesAndNewlines)
                    if !cleanBody.isEmpty {
                        Text(cleanBody)
                            .font(.system(size: 15))
                            .lineSpacing(3)
                            .foregroundColor(.primary)
                            .textSelection(.enabled)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }
                }
                .padding(16)
            }
            .navigationTitle(String(localized: "队列消息预览"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    if let deliveryStatus {
                        QueuedDeliveryStatusGlyph(status: deliveryStatus)
                    }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button(String(localized: "关闭")) {
                        dismiss()
                    }
                }
            }
            .safeAreaInset(edge: .bottom) {
                HStack(spacing: 10) {
                    Button(action: onSendNow) {
                        Label(String(localized: "立即发送"), systemImage: "arrow.right.circle.fill")
                            .font(.system(size: 13.5, weight: .semibold))
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 10)
                    }
                    .buttonStyle(.borderedProminent)
                    .controlSize(.small)

                    Button(action: onEdit) {
                        Label(String(localized: "编辑"), systemImage: "pencil")
                            .font(.system(size: 13.5, weight: .medium))
                            .padding(.vertical, 10)
                            .padding(.horizontal, 12)
                    }
                    .buttonStyle(.bordered)
                    .controlSize(.small)

                    Button(role: .destructive, action: onDelete) {
                        Image(systemName: "trash")
                            .font(.system(size: 14, weight: .medium))
                            .padding(.vertical, 10)
                            .padding(.horizontal, 12)
                    }
                    .buttonStyle(.bordered)
                    .controlSize(.small)
                }
                .padding(.horizontal, 16)
                .padding(.vertical, 10)
                .background(.ultraThinMaterial)
            }
        }
        .task(id: item.media) {
            decodedImages = item.decodedImages()
        }
    }
}
