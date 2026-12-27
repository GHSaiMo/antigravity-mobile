import Observation
import SwiftUI
import UIKit

// MARK: - Localized Presentation Helpers

extension DuoNotificationCategory {
    var iconName: String {
        switch self {
        case .approval: return "hand.raised.fill"
        case .completed: return "checkmark.circle.fill"
        case .failed: return "exclamationmark.triangle.fill"
        case .compact: return "arrow.down.right.and.arrow.up.left"
        case .quota: return "gauge.with.dots.needle.33percent"
        }
    }

    /// Strictly adheres to AGENTS.md §9: zero magenta/purple/pink; semantic Amber, Emerald, Red, Indigo/Teal only.
    var tintColor: Color {
        switch self {
        case .approval: return .orange
        case .completed: return Color(red: 0.13, green: 0.77, blue: 0.37) // Emerald #22C55E
        case .failed: return .red
        case .compact: return .indigo
        case .quota: return .teal
        }
    }

    var badgeLabel: String {
        switch self {
        case .approval: return String(localized: "审批与提问")
        case .completed: return String(localized: "任务完成")
        case .failed: return String(localized: "任务失败")
        case .compact: return String(localized: "压缩建议")
        case .quota: return String(localized: "额度预警")
        }
    }
}

extension DuoNotificationFilter {
    var localizedTitle: String {
        switch self {
        case .all: return String(localized: "全部")
        case .unread: return String(localized: "未读")
        case .approvals: return String(localized: "待审批")
        case .completed: return String(localized: "已完成")
        case .failed: return String(localized: "异常")
        }
    }
}

extension DuoNotificationTapBehavior {
    var localizedTitle: String {
        switch self {
        case .directToSession: return String(localized: "直达对应会话")
        case .notificationCenter: return String(localized: "打开通知中心")
        }
    }
}

// MARK: - iPhone Duo Vertical Toolbar Notification Center Button (iOS 27.1+ Only)

#if compiler(>=6.4.1)
/// iPhone Duo (iOS 27.1+ vertical side-bar mode) Notification Center button positioned directly
/// above Paired Hosts & Network, Filter, and Search in `.bottomBar`.
/// Completely omitted on standard iPhones, iPads, and Duo unfolded split layout where `toolbarVerticalEdge == nil`.
/// - Tap: opens Notification Center sheet directly.
/// - Long-press: quick menu for Read All, Unread / Approvals jump, and Notification Settings.
@available(iOS 27.1, *)
struct VerticalBarNotificationCenterToolbarContent: ToolbarContent {
    @Environment(\.toolbarVerticalEdge) private var toolbarVerticalEdge

    let isPaired: Bool
    let onOpenNotificationCenter: (DuoNotificationFilter) -> Void
    let onMarkAllRead: () -> Void
    let onOpenNotificationSettings: () -> Void

    @ToolbarContentBuilder
    var body: some ToolbarContent {
        if toolbarVerticalEdge != nil && isPaired {
            ToolbarItem(placement: .bottomBar) {
                VerticalBarNotificationQuickButton(
                    onOpenNotificationCenter: onOpenNotificationCenter,
                    onMarkAllRead: onMarkAllRead,
                    onOpenNotificationSettings: onOpenNotificationSettings
                )
            }
            ToolbarSpacer(.fixed, placement: .bottomBar)
        }
    }
}

/// Isolated observer for `DuoNotificationStore.shared` so badge/unread updates only re-render
/// the Duo vertical-bar button and never invalidate `ConversationListView` or its `NavigationStack`.
@available(iOS 27.1, *)
private struct VerticalBarNotificationQuickButton: View {
    private let store = DuoNotificationStore.shared
    let onOpenNotificationCenter: (DuoNotificationFilter) -> Void
    let onMarkAllRead: () -> Void
    let onOpenNotificationSettings: () -> Void

    private var unreadCount: Int { store.unreadCount }
    private var activeApprovalCount: Int { store.activeApprovalCount }

    private var openMenuLabel: String {
        if unreadCount > 0 {
            return String(localized: "打开通知中心（\(unreadCount) 未读）", locale: AppUILanguage.westernDigitLocale)
        }
        return String(localized: "打开通知中心")
    }

    private var approvalsMenuLabel: String {
        String(localized: "待处理审批（\(activeApprovalCount)）", locale: AppUILanguage.westernDigitLocale)
    }

    var body: some View {
        Menu {
            Button {
                onOpenNotificationCenter(.all)
            } label: {
                Label(openMenuLabel, systemImage: "bell")
            }

            if unreadCount > 0 {
                Button {
                    onMarkAllRead()
                } label: {
                    Label(String(localized: "全部标为已读"), systemImage: "checkmark.circle")
                }

                Button {
                    onOpenNotificationCenter(.unread)
                } label: {
                    Label(String(localized: "仅看未读"), systemImage: "tray.full")
                }
            }

            if activeApprovalCount > 0 {
                Button {
                    onOpenNotificationCenter(.approvals)
                } label: {
                    Label(approvalsMenuLabel, systemImage: "hand.raised")
                }
            }

            Divider()

            Button {
                onOpenNotificationSettings()
            } label: {
                Label(String(localized: "通知与推送设置"), systemImage: "bell.badge")
            }
        } label: {
            VerticalBarNotificationIconView(
                unreadCount: unreadCount,
                hasActiveApproval: activeApprovalCount > 0
            )
        } primaryAction: {
            onOpenNotificationCenter(.all)
        }
        .tint(Color.primary)
        .menuOrder(.fixed)
        .accessibilityIdentifier("mgy.duoNotificationCenterButton")
    }
}

/// Renders the Notification Center bell icon for iPhone Duo's vertical `.bottomBar`.
/// When `unreadCount > 0`, composites the bell + numeric badge into a single `@3x` `UIImage` so the
/// `Menu` label contains strictly one `Image` (zero `Text` nodes). Otherwise iOS 27.2's
/// `toolbarVerticalEdge` engine classifies the item as a wide labeled button and relocates it out of
/// the right-hand vertical rail to the bottom-center overlay.
@available(iOS 27.1, *)
private struct VerticalBarNotificationIconView: View {
    @Environment(\.colorScheme) private var colorScheme

    let unreadCount: Int
    let hasActiveApproval: Bool

    private var badgeText: String? {
        DuoNotificationFeedEngine.badgeText(for: unreadCount)
    }

    private var badgeUIColor: UIColor {
        hasActiveApproval ? .systemRed : .systemIndigo
    }

    private var accessibilityText: String {
        let title = String(localized: "通知中心")
        let status = unreadCount > 0
            ? String(localized: "\(unreadCount) 条未读", locale: AppUILanguage.westernDigitLocale)
            : String(localized: "无未读通知")
        return "\(title), \(status)"
    }

    private func renderCompositeBellWithBadgeImage(badge: String) -> UIImage {
        let canvasSize = CGSize(width: 32, height: 32)
        let format = UIGraphicsImageRendererFormat()
        format.scale = 3.0
        format.opaque = false
        let renderer = UIGraphicsImageRenderer(size: canvasSize, format: format)
        return renderer.image { _ in
            let symbolCfg = UIImage.SymbolConfiguration(pointSize: 17, weight: .semibold)
            let bellTint: UIColor = (colorScheme == .dark) ? .white : .black
            if let bell = UIImage(systemName: "bell.fill", withConfiguration: symbolCfg)?
                .withTintColor(bellTint, renderingMode: .alwaysOriginal) {
                let bellOrigin = CGPoint(
                    x: (canvasSize.width - bell.size.width) / 2,
                    y: (canvasSize.height - bell.size.height) / 2
                )
                bell.draw(at: bellOrigin)
            }

            let text = badge as NSString
            let fontSize: CGFloat = unreadCount > 9 ? 8.0 : 9.0
            let baseFont = UIFont.systemFont(ofSize: fontSize, weight: .bold)
            let roundedFont: UIFont
            if let desc = baseFont.fontDescriptor.withDesign(.rounded) {
                roundedFont = UIFont(descriptor: desc, size: fontSize)
            } else {
                roundedFont = baseFont
            }
            let attrs: [NSAttributedString.Key: Any] = [
                .font: roundedFont,
                .foregroundColor: UIColor.white
            ]
            let textSize = text.size(withAttributes: attrs)
            let pillHeight: CGFloat = 14
            let pillWidth: CGFloat = max(pillHeight, ceil(textSize.width) + (unreadCount > 9 ? 6 : 3))
            let pillRect = CGRect(
                x: canvasSize.width - pillWidth - 1.5,
                y: 1.5,
                width: pillWidth,
                height: pillHeight
            )
            let path = UIBezierPath(roundedRect: pillRect, cornerRadius: pillHeight / 2)
            let borderColor: UIColor = (colorScheme == .dark) ? .black : .white
            borderColor.setStroke()
            path.lineWidth = 2.6
            path.stroke()
            badgeUIColor.setFill()
            path.fill()

            let drawPoint = CGPoint(
                x: pillRect.midX - textSize.width / 2,
                y: pillRect.midY - textSize.height / 2
            )
            text.draw(at: drawPoint, withAttributes: attrs)
        }
    }

    var body: some View {
        Group {
            if let badge = badgeText {
                Image(uiImage: renderCompositeBellWithBadgeImage(badge: badge))
                    .renderingMode(.original)
            } else {
                Image(systemName: "bell")
                    .font(.system(size: 17, weight: .semibold))
                    .foregroundStyle(Color.primary)
            }
        }
        .frame(width: 32, height: 32)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(accessibilityText)
    }
}
#endif

// MARK: - iPhone Duo Notification Center Modal Sheet

struct DuoNotificationCenterSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Bindable var store: DuoNotificationStore
    let viewModel: ConversationListViewModel
    @State var selectedFilter: DuoNotificationFilter
    let onOpenItem: (DuoNotificationEntry) -> Void
    let onOpenNotificationSettings: () -> Void

    init(
        store: DuoNotificationStore,
        viewModel: ConversationListViewModel,
        initialFilter: DuoNotificationFilter = .all,
        onOpenItem: @escaping (DuoNotificationEntry) -> Void,
        onOpenNotificationSettings: @escaping () -> Void
    ) {
        self.store = store
        self.viewModel = viewModel
        _selectedFilter = State(initialValue: initialFilter)
        self.onOpenItem = onOpenItem
        self.onOpenNotificationSettings = onOpenNotificationSettings
    }

    private var filteredItems: [DuoNotificationEntry] {
        store.filteredItems(for: selectedFilter)
    }

    var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 8) {
                        ForEach(DuoNotificationFilter.allCases) { filter in
                            filterPillButton(for: filter)
                        }
                    }
                    .padding(.horizontal, 16)
                    .padding(.vertical, 10)
                }

                Divider()

                if filteredItems.isEmpty {
                    emptyStateView
                } else {
                    notificationListView
                }
            }
            .background(Color(uiColor: .systemGroupedBackground))
            .navigationTitle(String(localized: "通知中心"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button {
                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                        withAnimation(.snappy(duration: 0.22)) {
                            store.markAllRead(syncWith: viewModel)
                        }
                    } label: {
                        Text(String(localized: "全部已读"))
                            .font(.system(size: 14, weight: .semibold))
                    }
                    .tint(.indigo)
                    .disabled(store.unreadCount == 0)
                }

                ToolbarItemGroup(placement: .topBarTrailing) {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        dismiss()
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.16) {
                            onOpenNotificationSettings()
                        }
                    } label: {
                        Image(systemName: "slider.horizontal.3")
                            .font(.system(size: 14.5, weight: .medium))
                    }
                    .accessibilityLabel(String(localized: "通知与推送设置"))

                    Button {
                        dismiss()
                    } label: {
                        Image(systemName: "xmark")
                            .font(.system(size: 14, weight: .semibold))
                    }
                    .accessibilityLabel(String(localized: "关闭"))
                }
            }
        }
        .onAppear {
            store.reconcileConversations(viewModel.conversations)
            store.syncDeliveredSystemNotifications()
        }
    }

    private func filterPillButton(for filter: DuoNotificationFilter) -> some View {
        let count = store.filterCount(for: filter)
        let isSelected = selectedFilter == filter
        return Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            withAnimation(.snappy(duration: 0.2)) {
                selectedFilter = filter
            }
        } label: {
            HStack(spacing: 4) {
                Text(filter.localizedTitle)
                    .lineLimit(1)
                    .font(.system(size: 13, weight: isSelected ? .semibold : .medium))
                if count > 0 && (filter == .unread || filter == .approvals || filter == .all) {
                    Text("\(count)")
                        .lineLimit(1)
                        .font(.system(size: 11.5, weight: .semibold, design: .rounded))
                        .foregroundColor(isSelected ? Color.white.opacity(0.92) : .secondary)
                }
            }
            .foregroundStyle(isSelected ? Color.white : Color.primary)
            .padding(.horizontal, 12)
            .padding(.vertical, 6.5)
            .background(
                Capsule()
                    .fill(isSelected ? Color.indigo : Color(uiColor: .secondarySystemGroupedBackground))
            )
            .overlay(
                Capsule()
                    .stroke(isSelected ? Color.clear : Color.primary.opacity(0.08), lineWidth: 0.75)
            )
        }
        .buttonStyle(.plain)
    }

    private var emptyStateView: some View {
        let title = selectedFilter == .unread
            ? String(localized: "已全部读完")
            : String(localized: "暂无通知记录")
        let desc = selectedFilter == .unread
            ? String(localized: "所有近期任务与审批提醒均已阅读并同步。")
            : String(localized: "新的审批请求、任务完成或异常提醒会按时间倒序汇总在这里。")
        let icon = selectedFilter == .unread ? "checkmark.circle" : "bell.slash"
        return ContentUnavailableView(title, systemImage: icon, description: Text(desc))
            .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    private var notificationListView: some View {
        List {
            ForEach(filteredItems) { item in
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    store.markRead(id: item.id)
                    onOpenItem(item)
                } label: {
                    DuoNotificationRowView(item: item)
                }
                .buttonStyle(.plain)
                .listRowInsets(EdgeInsets(top: 10, leading: 16, bottom: 10, trailing: 16))
                .listRowBackground(
                    item.isRead
                        ? Color(uiColor: .systemBackground)
                        : Color.indigo.opacity(0.045)
                )
                .swipeActions(edge: .leading, allowsFullSwipe: true) {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        withAnimation(.snappy(duration: 0.2)) {
                            store.toggleRead(id: item.id, syncWith: viewModel)
                        }
                    } label: {
                        let label = item.isRead ? String(localized: "标为未读") : String(localized: "标为已读")
                        Label(label, systemImage: item.isRead ? "envelope.badge" : "checkmark.circle")
                    }
                    .tint(.indigo)
                }
                .swipeActions(edge: .trailing, allowsFullSwipe: true) {
                    Button(role: .destructive) {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        withAnimation(.snappy(duration: 0.2)) {
                            store.dismiss(id: item.id)
                        }
                    } label: {
                        Label(String(localized: "移除"), systemImage: "trash")
                    }
                }
            }

            Section {
                HStack(spacing: 6) {
                    Image(systemName: "arrow.triangle.2.circlepath")
                        .font(.system(size: 11.5, weight: .semibold))
                        .foregroundStyle(.secondary)
                    Text(String(localized: "在任意设备打开会话将自动标为已读 · 左滑移除 / 右滑切换已读"))
                        .fixedSize(horizontal: false, vertical: true)
                        .font(.system(size: 11.5))
                        .foregroundColor(.secondary)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .listRowInsets(EdgeInsets(top: 10, leading: 16, bottom: 18, trailing: 16))
                .listRowSeparator(.hidden)
                .listRowBackground(Color.clear)
            }
        }
        .listStyle(.plain)
    }
}

private struct DuoNotificationRowView: View {
    let item: DuoNotificationEntry

    private static let relativeFormatter: RelativeDateTimeFormatter = {
        let f = RelativeDateTimeFormatter()
        f.unitsStyle = .abbreviated
        return f
    }()

    private var relativeTimeText: String {
        let now = Date()
        if abs(now.timeIntervalSince(item.timestamp)) < 45 {
            return String(localized: "刚刚")
        }
        Self.relativeFormatter.locale = AppUILanguage.westernDigitLocale
        return Self.relativeFormatter.localizedString(for: item.timestamp, relativeTo: now)
    }

    private var metaSourceText: String {
        let ws = item.workspaceName.trimmingCharacters(in: .whitespacesAndNewlines)
        let host = item.hostLabel.trimmingCharacters(in: .whitespacesAndNewlines)
        if !ws.isEmpty && !host.isEmpty {
            return "\(ws) · \(host)"
        }
        return !ws.isEmpty ? ws : host
    }

    var body: some View {
        HStack(alignment: .top, spacing: 12) {
            ZStack {
                RoundedRectangle(cornerRadius: 10, style: .continuous)
                    .fill(item.category.tintColor.opacity(item.isRead ? 0.09 : 0.16))
                    .frame(width: 36, height: 36)
                Image(systemName: item.category.iconName)
                    .font(.system(size: 16, weight: .semibold))
                    .foregroundStyle(item.category.tintColor.opacity(item.isRead ? 0.72 : 1.0))
            }
            .padding(.top, 2)

            VStack(alignment: .leading, spacing: 4) {
                HStack(spacing: 6) {
                    Text(item.category.badgeLabel)
                        .lineLimit(1)
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundColor(item.category.tintColor)

                    if !metaSourceText.isEmpty {
                        Text("·")
                            .lineLimit(1)
                            .font(.system(size: 11, weight: .bold))
                            .foregroundColor(.secondary)

                        Text(metaSourceText)
                            .lineLimit(1)
                            .font(.system(size: 11.5, weight: .medium))
                            .foregroundColor(.secondary)
                    }

                    Spacer(minLength: 4)

                    Text(relativeTimeText)
                        .lineLimit(1)
                        .font(.system(size: 11, weight: .medium))
                        .foregroundColor(.secondary)
                        .fixedSize(horizontal: true, vertical: false)

                    if !item.isRead {
                        Circle()
                            .fill(item.isActionStillActive ? Color.red : Color.indigo)
                            .frame(width: 7, height: 7)
                    }
                }

                HStack(alignment: .center, spacing: 6) {
                    Text(item.title.isEmpty ? String(localized: "会话详情") : item.title)
                        .lineLimit(1)
                        .font(.system(size: 14.5, weight: item.isRead ? .medium : .semibold))
                        .foregroundColor(item.isRead ? Color.primary.opacity(0.68) : Color.primary)

                    if item.isActionStillActive {
                        Text(String(localized: "待审批"))
                            .lineLimit(1)
                            .font(.system(size: 10, weight: .bold))
                            .foregroundColor(.orange)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 2)
                            .background(Color.orange.opacity(0.14), in: Capsule())
                            .fixedSize(horizontal: true, vertical: false)
                    }
                }

                if !item.contextSummary.isEmpty {
                    Text(item.contextSummary)
                        .lineLimit(2)
                        .font(.system(size: 12.5))
                        .foregroundColor(item.isRead ? Color.secondary.opacity(0.8) : Color.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
        .contentShape(Rectangle())
    }
}
