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
    public let managedQueueEnabled: Bool
    public let maxAvailableHeight: CGFloat
    public let isInputFocused: Bool
    public let onSelectQueueMode: (@MainActor @Sendable (String) -> Void)?
    public let onToggleQueueMode: (@MainActor @Sendable () -> Void)?
    public let onSendAllMergedNow: (@MainActor @Sendable () -> Void)?
    public let onSendNow: @MainActor @Sendable (QueuedMessageItem) -> Void
    public let onEdit: @MainActor @Sendable (QueuedMessageItem) -> Void
    public let onDelete: @MainActor @Sendable (QueuedMessageItem) -> Void
    public let onToggleExpand: (@MainActor @Sendable (Bool) -> Void)?
    
    @State private var isExpanded: Bool = true
    @State private var measuredListContentHeight: CGFloat = 0
    @State private var tappedActionItemIds: Set<String> = []
    @State private var previewImage: IdentifiableImage? = nil
    @State private var previewVideo: DraftVideoPreviewItem? = nil
    @State private var previewQueuedItemId: String? = nil
    
    public init(
        cascadeId: String = "",
        items: [QueuedMessageItem],
        hasActiveBackgroundWork: Bool = false,
        blockingWorkNames: [String] = [],
        inFlightClientIds: Set<String> = [],
        deliveredClientIds: Set<String> = [],
        confirmingClientIds: Set<String> = [],
        queueMode: String = "merge",
        managedQueueEnabled: Bool = false,
        maxAvailableHeight: CGFloat = 460,
        isInputFocused: Bool = false,
        onSelectQueueMode: (@MainActor @Sendable (String) -> Void)? = nil,
        onToggleQueueMode: (@MainActor @Sendable () -> Void)? = nil,
        onSendAllMergedNow: (@MainActor @Sendable () -> Void)? = nil,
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
        self.managedQueueEnabled = managedQueueEnabled
        self.maxAvailableHeight = maxAvailableHeight
        self.isInputFocused = isInputFocused
        self.onSelectQueueMode = onSelectQueueMode
        self.onToggleQueueMode = onToggleQueueMode
        self.onSendAllMergedNow = onSendAllMergedNow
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
            return String(localized: "等待 \(head) 等\(cleaned.count)项完成后出列", locale: AppUILanguage.westernDigitLocale)
        }
        return String(localized: "等待 \(head) 完成后出列")
    }
    
    private var isMergeMode: Bool {
        managedQueueEnabled && queueMode != "sequential"
    }

    private var modeExplanationText: String {
        if isMergeMode {
            if items.count > 1 {
                return String(localized: "当前为合并模式：待当前任务结束后，将这 \(items.count) 条消息合并为 1 条发送（附图自动按条对应）", locale: AppUILanguage.westernDigitLocale)
            }
            return String(localized: "当前为合并模式：待当前任务结束后发送；继续排队将自动合并为 1 条")
        }
        return String(localized: "当前为逐个模式：按排队顺序逐条发送，等待上一条回复完成后再发下一条")
    }

    private func selectMode(_ mode: String) {
        guard (mode == "sequential") != !isMergeMode else { return }
        if let onSelectQueueMode {
            onSelectQueueMode(mode)
        } else {
            onToggleQueueMode?()
        }
    }

    private var previewSheetBinding: Binding<Bool> {
        Binding(
            get: { previewQueuedItemId != nil && items.contains(where: { $0.id == previewQueuedItemId }) },
            set: { if !$0 { previewQueuedItemId = nil } }
        )
    }

    public var body: some View {
        let availH = maxAvailableHeight > 0 ? maxAvailableHeight : 460
        let isCompactForKeyboard = isInputFocused || availH < 340
        let maxListHeight: CGFloat = isCompactForKeyboard
            ? min(168, max(84, availH * 0.46))
            : min(230, max(108, availH * 0.36))
        let estimatedRowFallback: CGFloat = min(maxListHeight, CGFloat(max(1, items.count)) * (isCompactForKeyboard ? 46 : 56) + (isMergeMode ? 12 : 4))
        let resolvedListHeight: CGFloat = min(
            maxListHeight,
            max(isCompactForKeyboard ? 44 : 48, measuredListContentHeight > 1 ? measuredListContentHeight : estimatedRowFallback)
        )
        let triggerSendAllMerged: () -> Void = {
            if let onSendAllMergedNow {
                onSendAllMergedNow()
            } else if let first = items.first {
                onSendNow(first)
            }
        }
        VStack(alignment: .leading, spacing: isCompactForKeyboard ? 5 : 8) {
            // Expandable Content ABOVE the stationary Bottom Header Row so expanding grows upward
            // and collapsing shrinks downward — keeping the expand/collapse bar in the exact same position!
            if isExpanded {
                VStack(alignment: .leading, spacing: isCompactForKeyboard ? 5 : 8) {
                    // 1. Top Waiting Status Banner (hidden in compact keyboard mode unless blocking work is active,
                    // and compressed to 1 line when compact so queued message text stays prominently visible!)
                    if !isCompactForKeyboard || hasActiveBackgroundWork {
                        HStack(alignment: .center, spacing: 6) {
                            if hasActiveBackgroundWork {
                                Circle()
                                    .fill(Color.orange)
                                    .frame(width: 6, height: 6)
                            } else {
                                Image(systemName: "clock")
                                    .font(.system(size: 11, weight: .semibold))
                                    .foregroundColor(.secondary)
                            }
                            Text(statusSubtitleText)
                                .font(.system(size: isCompactForKeyboard ? 11 : 12, weight: .medium))
                                .foregroundColor(hasActiveBackgroundWork ? .orange : .secondary)
                                .lineLimit(isCompactForKeyboard ? 1 : 2)
                                .truncationMode(.tail)
                                .fixedSize(horizontal: false, vertical: !isCompactForKeyboard)
                            Spacer(minLength: 0)
                        }
                        .padding(.horizontal, isCompactForKeyboard ? 8 : 10)
                        .padding(.vertical, isCompactForKeyboard ? 4 : 6.5)
                        .background(
                            RoundedRectangle(cornerRadius: isCompactForKeyboard ? 8 : 10, style: .continuous)
                                .fill(hasActiveBackgroundWork ? Color.orange.opacity(0.10) : Color(uiColor: .tertiarySystemFill).opacity(0.7))
                        )
                    }

                    // 2. Compact 2-Segment Mode Switcher (only when managed merge queue is enabled;
                    // omits verbose 2-line prose block to preserve vertical chat reading space)
                    if managedQueueEnabled && !isCompactForKeyboard, (onSelectQueueMode != nil || onToggleQueueMode != nil) {
                        HStack(spacing: 4) {
                            modeSegmentButton(
                                title: String(localized: "合并发送"),
                                icon: "arrow.triangle.merge",
                                isSelected: isMergeMode,
                                accessibilityId: "mgy.queueModeMerge"
                            ) {
                                selectMode("merge")
                            }
                            modeSegmentButton(
                                title: String(localized: "逐个发送"),
                                icon: "list.number",
                                isSelected: !isMergeMode,
                                accessibilityId: "mgy.queueModeSequential"
                            ) {
                                selectMode("sequential")
                            }
                        }
                        .padding(3)
                        .background(Color(uiColor: .tertiarySystemFill))
                        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                    }

                    // 3. Concrete-height Bounded Scrollable Queue Items List
                    // Using measured content height clamped to maxListHeight guarantees SwiftUI never crushes
                    // the queue text ScrollView to 0pt when the keyboard pushes up the composer!
                    ScrollView(.vertical, showsIndicators: items.count > (isCompactForKeyboard ? 2 : 3)) {
                        VStack(spacing: isCompactForKeyboard ? 2 : 4) {
                            ForEach(Array(items.enumerated()), id: \.element.id) { index, item in
                                let isItemActionDisabled = tappedActionItemIds.contains(item.id)
                                let itemDeliveryStatus = deliveryStatus(for: item)
                                QueuedMessageRowView(
                                    indexNumber: index + 1,
                                    isNextInSequential: !isMergeMode && index == 0,
                                    showPerItemSendButton: !isMergeMode,
                                    isCompact: isCompactForKeyboard,
                                    item: item,
                                    deliveryStatus: itemDeliveryStatus,
                                    isActionDisabled: isItemActionDisabled,
                                    onPreviewItem: {
                                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                        previewQueuedItemId = item.id
                                    },
                                    onSendNow: {
                                        guard !tappedActionItemIds.contains(item.id) else { return }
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
                                    Divider().opacity(0.45)
                                }
                            }
                        }
                        .padding(.horizontal, isMergeMode ? (isCompactForKeyboard ? 8 : 10) : 0)
                        .padding(.vertical, isMergeMode ? (isCompactForKeyboard ? 4 : 6) : 0)
                        .onGeometryChange(for: CGFloat.self) { proxy in
                            proxy.size.height.rounded(.up)
                        } action: { h in
                            guard h > 1, abs(measuredListContentHeight - h) > 1 else { return }
                            DispatchQueue.main.async {
                                if abs(measuredListContentHeight - h) > 1 {
                                    measuredListContentHeight = h
                                }
                            }
                        }
                    }
                    .frame(height: resolvedListHeight)
                    .layoutPriority(1)
                    .background(
                        Group {
                            if isMergeMode {
                                RoundedRectangle(cornerRadius: isCompactForKeyboard ? 10 : 12, style: .continuous)
                                    .fill(Color(uiColor: .tertiarySystemGroupedBackground).opacity(0.65))
                                    .overlay(
                                        HStack(spacing: 0) {
                                            RoundedRectangle(cornerRadius: 2, style: .continuous)
                                                .fill(Color.accentColor.opacity(0.55))
                                                .frame(width: 3)
                                                .padding(.vertical, isCompactForKeyboard ? 5 : 8)
                                                .padding(.leading, 3)
                                            Spacer(minLength: 0)
                                        }
                                    )
                                    .overlay(
                                        RoundedRectangle(cornerRadius: isCompactForKeyboard ? 10 : 12, style: .continuous)
                                            .stroke(Color.accentColor.opacity(0.18), lineWidth: 0.8)
                                    )
                            }
                        }
                    )

                    // 4. Merge Mode Single Unified Send Button (in compact keyboard mode, moves inline onto footer bar!)
                    if isMergeMode && !isCompactForKeyboard {
                        Button(action: triggerSendAllMerged) {
                            HStack(spacing: 6) {
                                Image(systemName: items.count > 1 ? "arrow.triangle.merge" : "arrow.up.circle.fill")
                                    .font(.system(size: 13, weight: .semibold))
                                Text(items.count > 1
                                     ? String(localized: "合并并立即发送 (\(items.count))", locale: AppUILanguage.westernDigitLocale)
                                     : String(localized: "立即发送"))
                                    .font(.system(size: 13, weight: .semibold))
                            }
                            .foregroundColor(.white)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 9)
                            .background(Color.accentColor, in: RoundedRectangle(cornerRadius: 11, style: .continuous))
                        }
                        .buttonStyle(.plain)
                        .accessibilityIdentifier("mgy.queueMergeSendAllButton")
                    }

                    if !isCompactForKeyboard {
                        Divider().opacity(0.55)
                            .padding(.top, 1)
                    }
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

            // Stationary Bottom Header Row — in compact keyboard mode, exposes 1-tap mode switch & inline send pill
            // so users get full control while dedicating maximum screen height to queued message text!
            HStack(spacing: isCompactForKeyboard ? 5 : 6) {
                Button(action: toggleExpandState) {
                    HStack(spacing: isCompactForKeyboard ? 5 : 6) {
                        Text("队列")
                            .font(.system(size: isCompactForKeyboard ? 13 : 14, weight: .semibold))
                            .foregroundColor(.primary)
                            .lineLimit(1)
                            .minimumScaleFactor(0.78)
                            .allowsTightening(true)
                        
                        // Count Badge
                        Text("\(items.count)")
                            .font(.system(size: 11, weight: .bold))
                            .monospacedDigit()
                            .foregroundColor(.secondary)
                            .padding(.horizontal, 6.5)
                            .padding(.vertical, 2)
                            .background(Color(uiColor: .tertiarySystemFill))
                            .clipShape(Capsule())
                            .fixedSize()

                        if managedQueueEnabled && !(isExpanded && isCompactForKeyboard && (onSelectQueueMode != nil || onToggleQueueMode != nil)) {
                            HStack(spacing: 3) {
                                Image(systemName: isMergeMode ? "arrow.triangle.merge" : "list.number")
                                    .font(.system(size: 9.5, weight: .semibold))
                                Text(isMergeMode ? String(localized: "合并模式") : String(localized: "逐个模式"))
                                    .font(.system(size: 11, weight: .medium))
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.82)
                                    .allowsTightening(true)
                            }
                            .foregroundColor(isMergeMode ? Color.accentColor : .secondary)
                            .padding(.horizontal, 7)
                            .padding(.vertical, 2.5)
                            .background(isMergeMode ? Color.accentColor.opacity(0.12) : Color(uiColor: .tertiarySystemFill))
                            .clipShape(Capsule())
                        }
                        
                        if !isExpanded, let aggStatus = aggregateDeliveryStatus {
                            QueuedDeliveryStatusGlyph(status: aggStatus)
                                .accessibilityIdentifier("mgy.queuedHeaderDeliveryStatus")
                        }
                        
                        if !isExpanded && hasActiveBackgroundWork {
                            Circle()
                                .fill(Color.orange)
                                .frame(width: 6, height: 6)
                        }
                    }
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)

                if managedQueueEnabled && isExpanded && isCompactForKeyboard && (onSelectQueueMode != nil || onToggleQueueMode != nil) {
                    Button(action: {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        selectMode(isMergeMode ? "sequential" : "merge")
                    }) {
                        HStack(spacing: 3) {
                            Image(systemName: isMergeMode ? "arrow.triangle.merge" : "list.number")
                                .font(.system(size: 9.5, weight: .semibold))
                            Text(isMergeMode ? String(localized: "合并") : String(localized: "逐个"))
                                .font(.system(size: 11, weight: .semibold))
                                .lineLimit(1)
                                .minimumScaleFactor(0.82)
                                .allowsTightening(true)
                        }
                        .foregroundColor(isMergeMode ? Color.accentColor : .secondary)
                        .padding(.horizontal, 6.5)
                        .padding(.vertical, 3.5)
                        .background(isMergeMode ? Color.accentColor.opacity(0.14) : Color(uiColor: .tertiarySystemFill))
                        .clipShape(Capsule())
                        .fixedSize(horizontal: true, vertical: false)
                    }
                    .buttonStyle(.plain)
                    .accessibilityIdentifier("mgy.queueCompactModeToggle")
                }

                Spacer(minLength: 2)
                    .contentShape(Rectangle())
                    .onTapGesture { toggleExpandState() }

                if isExpanded && isCompactForKeyboard && isMergeMode {
                    Button(action: triggerSendAllMerged) {
                        HStack(spacing: 3.5) {
                            Image(systemName: items.count > 1 ? "arrow.triangle.merge" : "arrow.up.circle.fill")
                                .font(.system(size: 10, weight: .semibold))
                            Text(String(localized: "立即发送"))
                                .font(.system(size: 11, weight: .semibold))
                                .lineLimit(1)
                                .minimumScaleFactor(0.82)
                        }
                        .foregroundColor(.white)
                        .padding(.horizontal, 7.5)
                        .padding(.vertical, 4)
                        .background(Color.accentColor, in: Capsule())
                        .fixedSize(horizontal: true, vertical: false)
                    }
                    .buttonStyle(.plain)
                    .accessibilityIdentifier("mgy.queueMergeSendAllButton")
                }

                Button(action: toggleExpandState) {
                    HStack(spacing: 3.5) {
                        if !isCompactForKeyboard {
                            Text(isExpanded ? String(localized: "收起") : String(localized: "展开"))
                                .font(.system(size: 11.5, weight: .semibold))
                                .lineLimit(1)
                                .minimumScaleFactor(0.85)
                        }
                        Image(systemName: "chevron.down")
                            .font(.system(size: 10.5, weight: .bold))
                            .rotationEffect(.degrees(isExpanded ? 0 : 180))
                    }
                    .foregroundColor(.secondary)
                    .padding(.horizontal, isCompactForKeyboard ? 7.5 : 8.5)
                    .padding(.vertical, isCompactForKeyboard ? 4.5 : 4.5)
                    .background(Color(uiColor: .tertiarySystemFill))
                    .clipShape(Capsule())
                    .fixedSize()
                }
                .buttonStyle(.plain)
                .accessibilityIdentifier("mgy.queuedHeaderToggle")
                .accessibilityLabel(isExpanded ? String(localized: "收起") : String(localized: "展开"))
                .accessibilityHint(isExpanded ? String(localized: "折叠队列") : String(localized: "展开队列"))
            }
            .zIndex(10)
        }
        .frame(maxWidth: .infinity, alignment: .bottomLeading)
        .clipped()
        .padding(.horizontal, isCompactForKeyboard ? 11 : 14)
        .padding(.vertical, isCompactForKeyboard ? 7.5 : 11)
        .background(Color(uiColor: .secondarySystemGroupedBackground))
        .clipShape(RoundedRectangle(cornerRadius: isCompactForKeyboard ? 15 : 18, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: isCompactForKeyboard ? 15 : 18, style: .continuous)
                .stroke(Color.primary.opacity(0.08), lineWidth: 0.8)
        )
        .shadow(color: Color.black.opacity(0.12), radius: 10, x: 0, y: 4)
        .padding(.horizontal, 12)
        .padding(.bottom, isCompactForKeyboard ? 4 : 6)
        .animation(.spring(response: 0.24, dampingFraction: 0.9), value: isCompactForKeyboard)
        .onChange(of: cascadeId) { _, newId in
            if !newId.isEmpty {
                isExpanded = QueueExpandMemory.byCascade[newId] ?? true
            }
        }
        .onChange(of: items) { _, newItems in
            let validIds = Set(newItems.map(\.id))
            tappedActionItemIds = tappedActionItemIds.intersection(validIds)
            if let openId = previewQueuedItemId, !validIds.contains(openId) {
                previewQueuedItemId = newItems.first?.id
            }
        }
        .sheet(isPresented: previewSheetBinding) {
            QueuedMessagePreviewSheet(
                items: items,
                selectedItemId: $previewQueuedItemId,
                isMergeMode: isMergeMode,
                deliveryStatusProvider: { deliveryStatus(for: $0) },
                onPreviewImage: { img in
                    previewQueuedItemId = nil
                    DispatchQueue.main.asyncAfter(deadline: .now() + 0.25) {
                        previewImage = img
                    }
                },
                onPreviewVideo: { vid in
                    previewQueuedItemId = nil
                    DispatchQueue.main.asyncAfter(deadline: .now() + 0.25) {
                        previewVideo = vid
                    }
                },
                onSendNow: { item in
                    previewQueuedItemId = nil
                    if !hasActiveBackgroundWork {
                        lockItemActionBriefly(item.id)
                    }
                    onSendNow(item)
                },
                onSendAllMergedNow: {
                    previewQueuedItemId = nil
                    if let onSendAllMergedNow {
                        onSendAllMergedNow()
                    } else if let first = items.first {
                        onSendNow(first)
                    }
                },
                onEdit: { item in
                    previewQueuedItemId = nil
                    lockItemActionBriefly(item.id)
                    onEdit(item)
                },
                onDelete: { item in
                    if let idx = items.firstIndex(where: { $0.id == item.id }) {
                        if items.count <= 1 {
                            previewQueuedItemId = nil
                        } else if idx + 1 < items.count {
                            previewQueuedItemId = items[idx + 1].id
                        } else {
                            previewQueuedItemId = items[idx - 1].id
                        }
                    } else {
                        previewQueuedItemId = nil
                    }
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

    @ViewBuilder
    private func modeSegmentButton(
        title: String,
        icon: String,
        isSelected: Bool,
        accessibilityId: String,
        action: @escaping () -> Void
    ) -> some View {
        Button(action: action) {
            HStack(spacing: 4) {
                Image(systemName: icon)
                    .font(.system(size: 10.5, weight: .semibold))
                Text(title)
                    .font(.system(size: 12, weight: isSelected ? .semibold : .medium))
            }
            .foregroundColor(isSelected ? .primary : .secondary)
            .frame(maxWidth: .infinity)
            .padding(.vertical, 6)
            .background(
                Group {
                    if isSelected {
                        RoundedRectangle(cornerRadius: 7.5, style: .continuous)
                            .fill(Color(uiColor: .secondarySystemGroupedBackground))
                            .shadow(color: Color.black.opacity(0.08), radius: 2, y: 1)
                    }
                }
            )
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityIdentifier(accessibilityId)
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
                    .foregroundStyle(Color.green)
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
    let indexNumber: Int
    let isNextInSequential: Bool
    let showPerItemSendButton: Bool
    let isCompact: Bool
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

        HStack(alignment: .center, spacing: 9) {
            Text("\(indexNumber)")
                .font(.system(size: 10.5, weight: .bold).monospacedDigit())
                .foregroundColor(isNextInSequential ? .accentColor : .secondary)
                .frame(width: 18, height: 18)
                .background(
                    Circle().fill(isNextInSequential ? Color.accentColor.opacity(0.14) : Color(uiColor: .tertiarySystemFill))
                )

            // Attached thumbnail(s) if present (image-only — video files use play badge below)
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
                        .font(.system(size: 13.5 * bodyScale))
                        .lineSpacing(2 * bodyScale)
                        .foregroundColor(.primary)
                        .lineLimit(2)
                        .multilineTextAlignment(.leading)
                    HStack(spacing: 6) {
                        if isNextInSequential {
                            Text(String(localized: "下一条"))
                                .font(.system(size: 10, weight: .semibold))
                                .foregroundColor(.accentColor)
                                .padding(.horizontal, 5)
                                .padding(.vertical, 1)
                                .background(Color.accentColor.opacity(0.12), in: Capsule())
                        }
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
            
            // Action Decorators (Sequential shows Send Now + Edit + Delete; Merge hides per-row Send Now!)
            HStack(spacing: 6) {
                if showPerItemSendButton {
                    Button(action: onSendNow) {
                        Image(systemName: "arrow.right.circle.fill").flipsForRightToLeftLayoutDirection(true)
                            .font(.system(size: 20))
                            .foregroundColor(.accentColor.opacity(isActionDisabled ? 0.4 : 1.0))
                    }
                    .buttonStyle(.plain)
                    .disabled(isActionDisabled)
                    .help("立即发送")
                }
                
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
        .padding(.vertical, isCompact ? 3 : 5)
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
                ForEach(Array(decodedImages.prefix(2).enumerated()), id: \.offset) { idx, uiImg in
                    Button(action: {
                        let rawMedia = item.media
                        guard let rawMedia, idx < rawMedia.count else {
                            onPreviewImage(IdentifiableImage(image: uiImg))
                            return
                        }
                        let raw = rawMedia[idx]
                        Task {
                            let full = await Task.detached(priority: .userInitiated) {
                                QueuedMessageItem.decodeBase64Image(raw)
                            }.value
                            onPreviewImage(IdentifiableImage(image: full ?? uiImg))
                        }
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
            } else if !item.filteredImageUrls.isEmpty {
                ForEach(Array(item.filteredImageUrls.prefix(2).enumerated()), id: \.offset) { _, urlStr in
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
            guard let media = item.media, !media.isEmpty else {
                decodedImages = []
                return
            }
            let prefixMedia = Array(media.prefix(2))
            let thumbs = await Task.detached(priority: .userInitiated) {
                prefixMedia.compactMap { QueuedMessageItem.decodeBase64Image($0, maxPixelSize: 120) }
            }.value
            guard !Task.isCancelled else { return }
            decodedImages = thumbs
        }
    }
}

// MARK: - Queued Message Full Preview Sheet

private struct QueuedMessagePreviewSheet: View {
    let items: [QueuedMessageItem]
    @Binding var selectedItemId: String?
    let isMergeMode: Bool
    let deliveryStatusProvider: (QueuedMessageItem) -> MessageDeliveryStatus?
    let onPreviewImage: (IdentifiableImage) -> Void
    let onPreviewVideo: (DraftVideoPreviewItem) -> Void
    let onSendNow: (QueuedMessageItem) -> Void
    let onSendAllMergedNow: () -> Void
    let onEdit: (QueuedMessageItem) -> Void
    let onDelete: (QueuedMessageItem) -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var decodedImages: [UIImage] = []

    private var currentIndex: Int {
        guard let id = selectedItemId,
              let idx = items.firstIndex(where: { $0.id == id }) else {
            return 0
        }
        return idx
    }

    private var currentItem: QueuedMessageItem? {
        guard !items.isEmpty else { return nil }
        return items[min(currentIndex, items.count - 1)]
    }

    var body: some View {
        NavigationStack {
            if let item = currentItem {
                let parsed = AttachmentRules.parseBlock(item.text)
                let videoFiles = parsed.files.filter { AttachmentRules.isVideoName($0.name) }
                let nonVideoFiles = parsed.files.filter { !AttachmentRules.isVideoName($0.name) }
                let cleanImageUrls = item.filteredImageUrls
                let deliveryStatus = deliveryStatusProvider(item)
                let canGoPrev = currentIndex > 0
                let canGoNext = currentIndex + 1 < items.count

                ScrollView {
                    VStack(alignment: .leading, spacing: 14) {
                        if !decodedImages.isEmpty || !cleanImageUrls.isEmpty || !videoFiles.isEmpty {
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
                                    if decodedImages.isEmpty && !cleanImageUrls.isEmpty {
                                        ForEach(Array(cleanImageUrls.enumerated()), id: \.offset) { _, urlStr in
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
                .navigationTitle(items.count > 1
                                 ? "\(String(localized: "队列消息预览")) (\(currentIndex + 1)/\(items.count))"
                                 : String(localized: "队列消息预览"))
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .topBarLeading) {
                        HStack(spacing: 6) {
                            if items.count > 1 {
                                Button {
                                    guard canGoPrev else { return }
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    selectedItemId = items[currentIndex - 1].id
                                } label: {
                                    Image(systemName: "chevron.up")
                                        .font(.system(size: 13, weight: .semibold))
                                }
                                .disabled(!canGoPrev)
                                .accessibilityLabel(String(localized: "上一条"))

                                Button {
                                    guard canGoNext else { return }
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    selectedItemId = items[currentIndex + 1].id
                                } label: {
                                    Image(systemName: "chevron.down")
                                        .font(.system(size: 13, weight: .semibold))
                                }
                                .disabled(!canGoNext)
                                .accessibilityLabel(String(localized: "下一条"))
                            }
                            if let deliveryStatus {
                                QueuedDeliveryStatusGlyph(status: deliveryStatus)
                            }
                        }
                    }
                    ToolbarItem(placement: .topBarTrailing) {
                        Button(String(localized: "关闭")) {
                            dismiss()
                        }
                    }
                }
                .safeAreaInset(edge: .bottom) {
                    VStack(spacing: 0) {
                        if items.count > 1 {
                            HStack {
                                Button {
                                    guard canGoPrev else { return }
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    selectedItemId = items[currentIndex - 1].id
                                } label: {
                                    Label(String(localized: "上一条"), systemImage: "chevron.backward")
                                        .font(.system(size: 12.5, weight: .medium))
                                }
                                .disabled(!canGoPrev)

                                Spacer()

                                Text("\(currentIndex + 1) / \(items.count)")
                                    .font(.system(size: 12, weight: .semibold).monospacedDigit())
                                    .foregroundColor(.secondary)
                                    .environment(\.layoutDirection, .leftToRight)

                                Spacer()

                                Button {
                                    guard canGoNext else { return }
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    selectedItemId = items[currentIndex + 1].id
                                } label: {
                                    HStack(spacing: 3) {
                                        Text(String(localized: "下一条"))
                                        Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                                    }
                                    .font(.system(size: 12.5, weight: .medium))
                                }
                                .disabled(!canGoNext)
                            }
                            .padding(.horizontal, 18)
                            .padding(.top, 8)
                            .padding(.bottom, 4)
                            Divider().opacity(0.45)
                        }

                        HStack(spacing: 10) {
                            if isMergeMode && items.count > 1 {
                                Button(action: onSendAllMergedNow) {
                                    Label(String(localized: "合并并立即发送 (\(items.count))", locale: AppUILanguage.westernDigitLocale), systemImage: "arrow.triangle.merge")
                                        .font(.system(size: 13.5, weight: .semibold))
                                        .frame(maxWidth: .infinity)
                                        .padding(.vertical, 10)
                                }
                                .buttonStyle(.borderedProminent)
                                .controlSize(.small)
                            } else {
                                Button(action: { onSendNow(item) }) {
                                    Label(String(localized: "立即发送"), systemImage: "arrow.right.circle.fill")
                                        .font(.system(size: 13.5, weight: .semibold))
                                        .frame(maxWidth: .infinity)
                                        .padding(.vertical, 10)
                                }
                                .buttonStyle(.borderedProminent)
                                .controlSize(.small)
                            }

                            Button(action: { onEdit(item) }) {
                                Label(String(localized: "编辑"), systemImage: "pencil")
                                    .font(.system(size: 13.5, weight: .medium))
                                    .padding(.vertical, 10)
                                    .padding(.horizontal, 12)
                            }
                            .buttonStyle(.bordered)
                            .controlSize(.small)

                            Button(role: .destructive, action: { onDelete(item) }) {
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
                    }
                    .background(.ultraThinMaterial)
                }
                .task(id: item.id) {
                    guard let media = item.media, !media.isEmpty else {
                        decodedImages = []
                        return
                    }
                    let decoded = await Task.detached(priority: .userInitiated) {
                        media.compactMap { QueuedMessageItem.decodeBase64Image($0) }
                    }.value
                    guard !Task.isCancelled else { return }
                    decodedImages = decoded
                }
            } else {
                Color.clear.onAppear { dismiss() }
            }
        }
    }
}
