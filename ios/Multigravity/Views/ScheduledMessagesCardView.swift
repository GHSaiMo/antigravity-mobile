import SwiftUI

@MainActor
private enum ScheduledQueueExpandMemory {
    static var byCascade: [String: Bool] = [:]

    static func remember(_ expanded: Bool, for cascadeId: String) {
        guard !cascadeId.isEmpty else { return }
        if byCascade.count >= 128 && byCascade[cascadeId] == nil {
            byCascade.removeAll(keepingCapacity: true)
        }
        byCascade[cascadeId] = expanded
    }
}

/// Upward-expanding scheduled-prompts card mirroring `QueuedMessagesCardView`:
/// - Stationary bottom header bar (`定时发送`, count, error pill, next fire time, expand/collapse)
/// - Auto-expands whenever any entry is `missed` or `failed`
/// - Auto-collapses to a single compact bar when coexisting with an active `QueuedMessagesCardView` (unless errors exist)
public struct ScheduledMessagesCardView: View {
    public let cascadeId: String
    public let items: [ScheduledPromptItem]
    public let coexistsWithRunningQueue: Bool
    public let maxAvailableHeight: CGFloat
    public let isInputFocused: Bool
    public let onSendNow: @MainActor @Sendable (ScheduledPromptItem) -> Void
    public let onEdit: @MainActor @Sendable (ScheduledPromptItem) -> Void
    public let onDelete: @MainActor @Sendable (ScheduledPromptItem) -> Void
    public let onToggleExpand: (@MainActor @Sendable (Bool) -> Void)?

    @Environment(\.colorScheme) private var colorScheme
    @State private var isExpanded: Bool
    @State private var measuredListContentHeight: CGFloat = 0
    @State private var tappedActionItemIds: Set<String> = []
    @State private var previewImage: IdentifiableImage? = nil
    @State private var previewItemId: String? = nil

    private var indigoAccent: Color {
        colorScheme == .dark
            ? Color(red: 129/255.0, green: 140/255.0, blue: 248/255.0)
            : Color(red: 94/255.0, green: 92/255.0, blue: 230/255.0)
    }

    private var tealAccent: Color {
        colorScheme == .dark
            ? Color(red: 20/255.0, green: 184/255.0, blue: 166/255.0)
            : Color(red: 13/255.0, green: 148/255.0, blue: 136/255.0)
    }

    private var amberAccent: Color {
        colorScheme == .dark
            ? Color(red: 245/255.0, green: 158/255.0, blue: 11/255.0)
            : Color(red: 217/255.0, green: 119/255.0, blue: 6/255.0)
    }

    public init(
        cascadeId: String = "",
        items: [ScheduledPromptItem],
        coexistsWithRunningQueue: Bool = false,
        maxAvailableHeight: CGFloat = 420,
        isInputFocused: Bool = false,
        onSendNow: @escaping @MainActor @Sendable (ScheduledPromptItem) -> Void,
        onEdit: @escaping @MainActor @Sendable (ScheduledPromptItem) -> Void,
        onDelete: @escaping @MainActor @Sendable (ScheduledPromptItem) -> Void,
        onToggleExpand: (@MainActor @Sendable (Bool) -> Void)? = nil
    ) {
        self.cascadeId = cascadeId
        self.items = items
        self.coexistsWithRunningQueue = coexistsWithRunningQueue
        self.maxAvailableHeight = maxAvailableHeight
        self.isInputFocused = isInputFocused
        self.onSendNow = onSendNow
        self.onEdit = onEdit
        self.onDelete = onDelete
        self.onToggleExpand = onToggleExpand

        let hasErr = items.contains(where: \.isError)
        if hasErr {
            _isExpanded = State(initialValue: true)
        } else if !cascadeId.isEmpty, let remembered = ScheduledQueueExpandMemory.byCascade[cascadeId] {
            _isExpanded = State(initialValue: remembered)
        } else {
            _isExpanded = State(initialValue: !coexistsWithRunningQueue)
        }
    }

    private var errorItems: [ScheduledPromptItem] {
        items.filter(\.isError)
    }

    private var missedCount: Int {
        items.filter(\.isMissed).count
    }

    private var failedCount: Int {
        items.filter(\.isFailed).count
    }

    private var nextUpcoming: ScheduledPromptItem? {
        items.first(where: { !$0.isError })
    }

    private var hasAnyError: Bool {
        !errorItems.isEmpty
    }

    private var bannerTint: Color {
        if failedCount > 0 { return .red }
        if missedCount > 0 { return amberAccent }
        return tealAccent
    }

    private var bannerText: String {
        let nextTime = nextUpcoming?.shortClockLabel
        if missedCount > 0 && failedCount > 0 {
            return String(localized: "\(missedCount) 条已错过、\(failedCount) 条发送失败，请人工确认", locale: AppUILanguage.westernDigitLocale)
        }
        if failedCount > 0 {
            if let firstErr = items.first(where: \.isFailed)?.lastError, !firstErr.isEmpty {
                return firstErr
            }
            return String(localized: "\(failedCount) 条定时发送失败，请检查后重试", locale: AppUILanguage.westernDigitLocale)
        }
        if missedCount > 0 {
            if let nextTime {
                return String(localized: "\(missedCount) 条因宿主机休眠已错过 · 下次 \(nextTime)", locale: AppUILanguage.westernDigitLocale)
            }
            return String(localized: "\(missedCount) 条因宿主机休眠已错过预定时间，等待确认", locale: AppUILanguage.westernDigitLocale)
        }
        if let next = nextUpcoming {
            return String(localized: "网关已托管，最近一条将于 \(next.displayTimeLabel()) 自动触发")
        }
        return String(localized: "网关已托管定时发送")
    }

    private func toggleExpandState() {
        onToggleExpand?(!isExpanded)
        withAnimation(.spring(response: 0.30, dampingFraction: 0.86)) {
            isExpanded.toggle()
        }
        if !cascadeId.isEmpty {
            ScheduledQueueExpandMemory.remember(isExpanded, for: cascadeId)
        }
    }

    private func upcomingOrdinal(for index: Int) -> Int {
        var ord = 0
        for i in 0...index where !items[i].isError {
            ord += 1
        }
        return ord
    }

    private var previewSheetBinding: Binding<Bool> {
        Binding(
            get: { previewItemId != nil && items.contains(where: { $0.id == previewItemId }) },
            set: { if !$0 { previewItemId = nil } }
        )
    }

    public var body: some View {
        let availH = maxAvailableHeight > 0 ? maxAvailableHeight : 420
        let isCompactForKeyboard = isInputFocused || availH < 320
        let maxListHeight: CGFloat = isCompactForKeyboard
            ? min(156, max(80, availH * 0.44))
            : min(230, max(108, availH * 0.36))
        let estimatedFallback: CGFloat = min(maxListHeight, CGFloat(max(1, items.count)) * (isCompactForKeyboard ? 52 : 60))
        let resolvedListHeight: CGFloat = min(
            maxListHeight,
            max(isCompactForKeyboard ? 48 : 54, measuredListContentHeight > 1 ? measuredListContentHeight : estimatedFallback)
        )

        VStack(alignment: .leading, spacing: isCompactForKeyboard ? 5 : 8) {
            if isExpanded {
                VStack(alignment: .leading, spacing: isCompactForKeyboard ? 5 : 8) {
                    // 1. Top Status Banner
                    if !isCompactForKeyboard || hasAnyError {
                        HStack(alignment: .center, spacing: 6) {
                            if hasAnyError {
                                Circle()
                                    .fill(bannerTint)
                                    .frame(width: 6, height: 6)
                            } else {
                                Image(systemName: "clock.badge.checkmark")
                                    .font(.system(size: 11, weight: .semibold))
                                    .foregroundStyle(tealAccent)
                            }
                            Text(bannerText)
                                .font(.system(size: isCompactForKeyboard ? 11 : 11.5, weight: .medium))
                                .foregroundColor(hasAnyError ? bannerTint : .secondary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.84)
                                .truncationMode(.tail)
                            Spacer(minLength: 0)
                        }
                        .padding(.horizontal, isCompactForKeyboard ? 8 : 10)
                        .padding(.vertical, isCompactForKeyboard ? 4.5 : 6.5)
                        .background(
                            RoundedRectangle(cornerRadius: isCompactForKeyboard ? 8 : 10, style: .continuous)
                                .fill(hasAnyError ? bannerTint.opacity(0.11) : Color(uiColor: .tertiarySystemFill).opacity(0.7))
                        )
                    }

                    // 2. Bounded Scrollable Scheduled Items List
                    ScrollView(.vertical, showsIndicators: items.count > (isCompactForKeyboard ? 2 : 3)) {
                        VStack(spacing: isCompactForKeyboard ? 2 : 4) {
                            ForEach(Array(items.enumerated()), id: \.element.id) { index, item in
                                let disabled = tappedActionItemIds.contains(item.id) || item.isDispatching
                                ScheduledPromptRowView(
                                    item: item,
                                    upcomingOrdinal: upcomingOrdinal(for: index),
                                    isCompact: isCompactForKeyboard,
                                    isActionDisabled: disabled,
                                    indigoAccent: indigoAccent,
                                    tealAccent: tealAccent,
                                    amberAccent: amberAccent,
                                    onPreviewItem: {
                                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                        previewItemId = item.id
                                    },
                                    onSendNow: {
                                        guard !disabled else { return }
                                        lockItemActionBriefly(item.id)
                                        onSendNow(item)
                                    },
                                    onEdit: {
                                        guard !disabled else { return }
                                        onEdit(item)
                                    },
                                    onDelete: {
                                        guard !disabled else { return }
                                        lockItemActionBriefly(item.id)
                                        onDelete(item)
                                    },
                                    onPreviewImage: { img in
                                        previewImage = img
                                    }
                                )
                                if item.id != items.last?.id {
                                    Divider().opacity(0.45)
                                }
                            }
                        }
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

                    if !isCompactForKeyboard {
                        Divider().opacity(0.55)
                            .padding(.top, 1)
                    }
                }
                .clipped()
                .transition(
                    .asymmetric(
                        insertion: .opacity.combined(with: .scale(scale: 0.98, anchor: .bottom)),
                        removal: .opacity
                    )
                )
            }

            // 3. Stationary Bottom Header Row
            HStack(spacing: isCompactForKeyboard ? 5 : 6) {
                Button(action: toggleExpandState) {
                    HStack(spacing: 5.5) {
                        Image(systemName: "clock.badge.checkmark")
                            .font(.system(size: isCompactForKeyboard ? 12 : 13, weight: .semibold))
                            .foregroundStyle(indigoAccent)

                        Text("定时发送")
                            .font(.system(size: isCompactForKeyboard ? 13 : 14, weight: .semibold))
                            .foregroundColor(.primary)
                            .lineLimit(1)
                            .fixedSize(horizontal: true, vertical: false)

                        Text("\(items.count)")
                            .font(.system(size: 11, weight: .bold).monospacedDigit())
                            .foregroundColor(.secondary)
                            .padding(.horizontal, 6.5)
                            .padding(.vertical, 2)
                            .background(Color(uiColor: .tertiarySystemFill), in: Capsule())
                            .fixedSize(horizontal: true, vertical: false)

                        if hasAnyError {
                            let errTint: Color = failedCount > 0 ? .red : amberAccent
                            let errLabel: String = failedCount > 0 && missedCount == 0
                                ? String(localized: "\(failedCount) 失败", locale: AppUILanguage.westernDigitLocale)
                                : String(localized: "\(errorItems.count) 已错过", locale: AppUILanguage.westernDigitLocale)
                            HStack(spacing: 3) {
                                Circle()
                                    .fill(errTint)
                                    .frame(width: 5.5, height: 5.5)
                                Text(errLabel)
                                    .font(.system(size: 11, weight: .semibold))
                                    .lineLimit(1)
                            }
                            .foregroundStyle(errTint)
                            .padding(.horizontal, 7)
                            .padding(.vertical, 2.5)
                            .background(errTint.opacity(0.14), in: Capsule())
                            .fixedSize(horizontal: true, vertical: false)
                        }

                        if let next = nextUpcoming {
                            let shortTime = next.shortClockLabel
                            HStack(spacing: 3) {
                                Image(systemName: "clock")
                                    .font(.system(size: 9.5, weight: .semibold))
                                Text(hasAnyError ? shortTime : String(localized: "下次 \(shortTime)", locale: AppUILanguage.westernDigitLocale))
                                    .font(.system(size: 11, weight: .medium).monospacedDigit())
                                    .lineLimit(1)
                            }
                            .foregroundStyle(indigoAccent)
                            .padding(.horizontal, 7)
                            .padding(.vertical, 2.5)
                            .background(Color.indigo.opacity(colorScheme == .dark ? 0.18 : 0.11), in: Capsule())
                            .fixedSize(horizontal: true, vertical: false)
                        }
                    }
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)

                Spacer(minLength: 4)
                    .contentShape(Rectangle())
                    .onTapGesture { toggleExpandState() }

                Button(action: toggleExpandState) {
                    HStack(spacing: 3.5) {
                        if !isCompactForKeyboard {
                            Text(isExpanded ? String(localized: "收起") : String(localized: "展开"))
                                .font(.system(size: 11.5, weight: .semibold))
                                .lineLimit(1)
                        }
                        Image(systemName: "chevron.down")
                            .font(.system(size: 10.5, weight: .bold))
                            .rotationEffect(.degrees(isExpanded ? 0 : 180))
                    }
                    .foregroundColor(.secondary)
                    .padding(.horizontal, isCompactForKeyboard ? 7.5 : 8.5)
                    .padding(.vertical, 4.5)
                    .background(Color(uiColor: .tertiarySystemFill), in: Capsule())
                    .fixedSize(horizontal: true, vertical: false)
                }
                .buttonStyle(.plain)
            }
        }
        .frame(maxWidth: .infinity, alignment: .bottomLeading)
        .clipped()
        .padding(.horizontal, isCompactForKeyboard ? 11 : 14)
        .padding(.vertical, isCompactForKeyboard ? 7.5 : 11)
        .background(Color(uiColor: .secondarySystemGroupedBackground))
        .clipShape(RoundedRectangle(cornerRadius: isCompactForKeyboard ? 15 : 18, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: isCompactForKeyboard ? 15 : 18, style: .continuous)
                .stroke(hasAnyError ? bannerTint.opacity(0.30) : Color.primary.opacity(0.08), lineWidth: 0.85)
        )
        .shadow(color: Color.black.opacity(0.12), radius: 10, x: 0, y: 4)
        .padding(.horizontal, 12)
        .padding(.bottom, isCompactForKeyboard ? 4 : 6)
        .animation(.spring(response: 0.24, dampingFraction: 0.9), value: isCompactForKeyboard)
        .onChange(of: hasAnyError) { _, nowHasError in
            if nowHasError && !isExpanded {
                withAnimation(.spring(response: 0.28, dampingFraction: 0.86)) {
                    isExpanded = true
                }
            }
        }
        .onChange(of: coexistsWithRunningQueue) { _, coexists in
            if coexists && !hasAnyError && ScheduledQueueExpandMemory.byCascade[cascadeId] == nil {
                withAnimation(.spring(response: 0.24, dampingFraction: 0.9)) {
                    isExpanded = false
                }
            }
        }
        .onChange(of: items) { _, newItems in
            let validIds = Set(newItems.map(\.id))
            tappedActionItemIds = tappedActionItemIds.intersection(validIds)
            if let openId = previewItemId, !validIds.contains(openId) {
                previewItemId = newItems.first?.id
            }
        }
        .sheet(isPresented: previewSheetBinding) {
            ScheduledPromptPreviewSheet(
                items: items,
                selectedItemId: $previewItemId,
                onPreviewImage: { img in
                    previewItemId = nil
                    DispatchQueue.main.asyncAfter(deadline: .now() + 0.25) {
                        previewImage = img
                    }
                },
                onSendNow: { item in
                    previewItemId = nil
                    lockItemActionBriefly(item.id)
                    onSendNow(item)
                },
                onEdit: { item in
                    previewItemId = nil
                    onEdit(item)
                },
                onDelete: { item in
                    previewItemId = nil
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
    }

    private func lockItemActionBriefly(_ itemId: String) {
        tappedActionItemIds.insert(itemId)
        Task { @MainActor in
            try? await Task.sleep(nanoseconds: 2_000_000_000)
            tappedActionItemIds.remove(itemId)
        }
    }
}

private struct ScheduledPromptRowView: View {
    let item: ScheduledPromptItem
    let upcomingOrdinal: Int
    let isCompact: Bool
    let isActionDisabled: Bool
    let indigoAccent: Color
    let tealAccent: Color
    let amberAccent: Color
    let onPreviewItem: () -> Void
    let onSendNow: () -> Void
    let onEdit: () -> Void
    let onDelete: () -> Void
    let onPreviewImage: (IdentifiableImage) -> Void

    @Environment(\.colorScheme) private var colorScheme
    @State private var decodedThumbnail: UIImage? = nil

    var body: some View {
        let parsed = AttachmentRules.parseBlock(item.text)
        let bodyScale = AppSettings.shared.fontSizeScale.bodyScale
        let cleanBody = parsed.body.trimmingCharacters(in: .whitespacesAndNewlines)
        let displayLabel = cleanBody.isEmpty ? (item.hasImageThumbnails ? String(localized: "图片") : String(localized: "附件")) : cleanBody
        let isNext = !item.isError && upcomingOrdinal == 1
        let errTint: Color = item.isFailed ? .red : amberAccent

        HStack(alignment: .center, spacing: 9) {
            // Left Status / Ordinal Circle
            if item.isError {
                Image(systemName: "exclamationmark")
                    .font(.system(size: 10, weight: .heavy))
                    .foregroundStyle(errTint)
                    .frame(width: 19, height: 19)
                    .background(Circle().fill(errTint.opacity(0.18)))
            } else if item.isDispatching {
                ProgressView()
                    .scaleEffect(0.6)
                    .frame(width: 19, height: 19)
            } else {
                Text("\(upcomingOrdinal)")
                    .font(.system(size: 10.5, weight: .bold).monospacedDigit())
                    .foregroundColor(isNext ? indigoAccent : .secondary)
                    .frame(width: 19, height: 19)
                    .background(
                        Circle().fill(isNext ? Color.indigo.opacity(colorScheme == .dark ? 0.22 : 0.13) : Color(uiColor: .tertiarySystemFill))
                    )
            }

            // Optional Thumbnail
            if let firstImg = decodedThumbnail {
                Button(action: {
                    guard let firstRaw = item.media?.first else {
                        onPreviewImage(IdentifiableImage(image: firstImg))
                        return
                    }
                    Task {
                        let full = await Task.detached(priority: .userInitiated) {
                            ScheduledPromptItem.decodeBase64Image(firstRaw)
                        }.value
                        onPreviewImage(IdentifiableImage(image: full ?? firstImg))
                    }
                }) {
                    Image(uiImage: firstImg)
                        .resizable()
                        .scaledToFill()
                        .frame(width: 30, height: 30)
                        .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
                }
                .buttonStyle(.plain)
            } else if let firstUrlStr = item.filteredImageUrls.first,
                      let baseURL = AppSettings.shared.gatewayURL,
                      let url = URL(string: firstUrlStr, relativeTo: baseURL) {
                Button(action: { onPreviewImage(IdentifiableImage(url: url)) }) {
                    GatewayAsyncThumbnailView(url: url, fallbackImage: nil, size: 30, iconFontSize: 12, progressScale: 0.55)
                        .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
                }
                .buttonStyle(.plain)
            }

            // Center Text + Time/Error Meta Row
            Button(action: onPreviewItem) {
                VStack(alignment: .leading, spacing: 4) {
                    Text(displayLabel)
                        .font(.system(size: 13.5 * bodyScale))
                        .lineSpacing(2 * bodyScale)
                        .foregroundColor(.primary)
                        .lineLimit(2)
                        .multilineTextAlignment(.leading)

                    HStack(spacing: 5) {
                        if item.isMissed {
                            HStack(spacing: 3) {
                                Image(systemName: "exclamationmark.triangle.fill")
                                    .font(.system(size: 9))
                                Text(String(localized: "已错过 · 原定 \(item.shortClockLabel)", locale: AppUILanguage.westernDigitLocale))
                                    .font(.system(size: 10.5, weight: .semibold).monospacedDigit())
                            }
                            .foregroundStyle(amberAccent)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 1.5)
                            .background(amberAccent.opacity(0.15), in: Capsule())
                        } else if item.isFailed {
                            HStack(spacing: 3) {
                                Image(systemName: "xmark.circle.fill")
                                    .font(.system(size: 9))
                                Text(String(localized: "发送失败"))
                                    .font(.system(size: 10.5, weight: .semibold))
                            }
                            .foregroundStyle(.red)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 1.5)
                            .background(Color.red.opacity(0.14), in: Capsule())
                        } else {
                            HStack(spacing: 3) {
                                Image(systemName: "clock")
                                    .font(.system(size: 9, weight: .semibold))
                                Text(item.displayTimeLabel())
                                    .font(.system(size: 10.5, weight: .semibold).monospacedDigit())
                            }
                            .foregroundStyle(isNext ? indigoAccent : .secondary)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 1.5)
                            .background(
                                isNext ? Color.indigo.opacity(colorScheme == .dark ? 0.18 : 0.11) : Color(uiColor: .tertiarySystemFill),
                                in: Capsule()
                            )
                        }

                        if let tag = item.triggerBadgeLabel, !item.isError {
                            Text(tag)
                                .font(.system(size: 10, weight: .semibold))
                                .foregroundStyle(tealAccent)
                                .padding(.horizontal, 5.5)
                                .padding(.vertical, 1.5)
                                .background(tealAccent.opacity(0.15), in: Capsule())
                        } else if let rel = item.relativeCountdownLabel(), !item.isError {
                            Text(rel)
                                .font(.system(size: 10.5, weight: .medium).monospacedDigit())
                                .foregroundStyle(.secondary)
                                .lineLimit(1)
                        }

                        if item.totalAttachmentCount > 0 {
                            HStack(spacing: 2) {
                                Image(systemName: "paperclip")
                                    .font(.system(size: 9.5, weight: .medium))
                                Text("\(item.totalAttachmentCount)")
                                    .font(.system(size: 10.5, weight: .medium).monospacedDigit())
                            }
                            .foregroundStyle(.secondary)
                        }
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            // Right Action Circles (exact parity with QueuedMessageRowView)
            HStack(spacing: 6) {
                Button(action: onSendNow) {
                    Image(systemName: "arrow.right.circle.fill").flipsForRightToLeftLayoutDirection(true)
                        .font(.system(size: 20))
                        .foregroundColor(indigoAccent.opacity(isActionDisabled ? 0.4 : 1.0))
                }
                .buttonStyle(.plain)
                .disabled(isActionDisabled)
                .accessibilityLabel(String(localized: "立即发送"))

                Button(action: onEdit) {
                    Image(systemName: "pencil.circle.fill")
                        .font(.system(size: 20))
                        .foregroundColor(.secondary.opacity(isActionDisabled ? 0.4 : 1.0))
                }
                .buttonStyle(.plain)
                .disabled(isActionDisabled)
                .accessibilityLabel(String(localized: "编辑定时发送"))

                Button(action: onDelete) {
                    Image(systemName: "trash.circle.fill")
                        .font(.system(size: 20))
                        .foregroundColor(.red.opacity(isActionDisabled ? 0.35 : 0.85))
                }
                .buttonStyle(.plain)
                .disabled(isActionDisabled)
                .accessibilityLabel(String(localized: "取消定时发送"))
            }
        }
        .padding(.vertical, isCompact ? 3 : 5)
        .task(id: item.media?.first) {
            guard let firstRaw = item.media?.first else {
                decodedThumbnail = nil
                return
            }
            let thumb = await Task.detached(priority: .userInitiated) {
                ScheduledPromptItem.decodeBase64Image(firstRaw, maxPixelSize: 120)
            }.value
            guard !Task.isCancelled else { return }
            decodedThumbnail = thumb
        }
    }
}

private struct ScheduledPromptPreviewSheet: View {
    let items: [ScheduledPromptItem]
    @Binding var selectedItemId: String?
    let onPreviewImage: (IdentifiableImage) -> Void
    let onSendNow: (ScheduledPromptItem) -> Void
    let onEdit: (ScheduledPromptItem) -> Void
    let onDelete: (ScheduledPromptItem) -> Void

    @Environment(\.dismiss) private var dismiss

    private var currentItem: ScheduledPromptItem? {
        if let id = selectedItemId, let found = items.first(where: { $0.id == id }) {
            return found
        }
        return items.first
    }

    var body: some View {
        NavigationStack {
            if let item = currentItem {
                ScrollView {
                    VStack(alignment: .leading, spacing: 14) {
                        HStack(spacing: 8) {
                            Label(item.displayTimeLabel(), systemImage: item.isError ? "exclamationmark.triangle.fill" : "clock.badge.checkmark")
                                .font(.system(size: 13, weight: .semibold).monospacedDigit())
                                .foregroundStyle(item.isFailed ? Color.red : (item.isMissed ? Color.orange : Color.indigo))
                                .padding(.horizontal, 10)
                                .padding(.vertical, 5)
                                .background((item.isFailed ? Color.red : (item.isMissed ? Color.orange : Color.indigo)).opacity(0.13), in: Capsule())

                            if let modelName = item.targetModelName, !modelName.isEmpty {
                                Text(modelName)
                                    .font(.system(size: 12, weight: .medium))
                                    .foregroundStyle(.secondary)
                                    .padding(.horizontal, 9)
                                    .padding(.vertical, 5)
                                    .background(Color(uiColor: .tertiarySystemFill), in: Capsule())
                            }
                            Spacer()
                        }

                        if item.isError, let lastErr = item.lastError, !lastErr.isEmpty {
                            Text(lastErr)
                                .font(.system(size: 13))
                                .foregroundStyle(item.isFailed ? Color.red : Color.orange)
                                .padding(10)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .background((item.isFailed ? Color.red : Color.orange).opacity(0.10), in: RoundedRectangle(cornerRadius: 10, style: .continuous))
                        }

                        Text(item.text)
                            .font(.system(size: 15.5))
                            .lineSpacing(4)
                            .textSelection(.enabled)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .padding(14)
                            .background(Color(uiColor: .secondarySystemGroupedBackground), in: RoundedRectangle(cornerRadius: 14, style: .continuous))

                        HStack(spacing: 10) {
                            Button {
                                onSendNow(item)
                            } label: {
                                Label(String(localized: "立即发送"), systemImage: "paperplane.fill")
                                    .font(.system(size: 13.5, weight: .semibold))
                                    .frame(maxWidth: .infinity)
                                    .padding(.vertical, 10)
                            }
                            .buttonStyle(.borderedProminent)
                            .tint(.indigo)

                            Button {
                                onEdit(item)
                            } label: {
                                Label(String(localized: "编辑与改期"), systemImage: "pencil")
                                    .font(.system(size: 13.5, weight: .semibold))
                                    .frame(maxWidth: .infinity)
                                    .padding(.vertical, 10)
                            }
                            .buttonStyle(.bordered)
                        }

                        Button(role: .destructive) {
                            onDelete(item)
                        } label: {
                            Label(String(localized: "取消定时发送"), systemImage: "trash")
                                .font(.system(size: 13.5, weight: .medium))
                                .frame(maxWidth: .infinity)
                                .padding(.vertical, 8)
                        }
                        .buttonStyle(.bordered)
                    }
                    .padding(16)
                }
                .navigationTitle(String(localized: "定时发送详情"))
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .confirmationAction) {
                        Button(String(localized: "完成")) { dismiss() }
                    }
                }
            }
        }
    }
}
