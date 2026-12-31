import AVFoundation
import Observation
import QuartzCore
import SwiftUI


/// Disables the iOS 27.1+ side vertical toolbar in two-column split layout so both side-by-side
/// NavigationStacks share consistent horizontal top bars.
struct DisableVerticalToolbarIfAvailable: ViewModifier {
    func body(content: Content) -> some View {
        #if compiler(>=6.4.1)
        if #available(iOS 27.1, *) {
            content.toolbarVerticalBehavior(.disabled)
        } else {
            content
        }
        #else
        content
        #endif
    }
}

/// Floating pill shown when files await delivery from the Share Extension.
/// Adjusts bottom clearance when iPhone Duo moves search into the trailing vertical bar,
/// or on iOS 18 iPhone where `.searchable` renders under the top navigation bar.
struct SharePendingDeliveryPill: View {
    let fileCount: Int
    let hasSharedText: Bool
    let usesSplitLayout: Bool
    let action: () -> Void

    private var labelText: String {
        if fileCount > 0 && hasSharedText {
            return String(localized: "文本与 \(fileCount) 个文件待投递 · 选择去向", locale: AppUILanguage.westernDigitLocale)
        }
        if hasSharedText {
            return String(localized: "分享文本待投递 · 选择去向")
        }
        return String(localized: "\(fileCount) 个文件待投递 · 选择去向", locale: AppUILanguage.westernDigitLocale)
    }

    private var defaultBottomPadding: CGFloat {
        if #available(iOS 26.0, *) {
            return 76
        }
        return usesSplitLayout ? 76 : 16
    }

    var body: some View {
        #if compiler(>=6.4.1)
        if #available(iOS 27.1, *) {
            SharePendingDeliveryPillV27(labelText: labelText, action: action)
        } else {
            pillButton
                .padding(.bottom, defaultBottomPadding)
        }
        #else
        pillButton
            .padding(.bottom, defaultBottomPadding)
        #endif
    }

    private var pillButton: some View {
        Button(action: action) {
            Text(labelText)
                .font(.system(size: 14, weight: .medium))
                .foregroundStyle(.primary)
                .padding(.horizontal, 18)
                .padding(.vertical, 11)
                .mgyGlassCapsule()
        }
        .buttonStyle(.plain)
    }
}

#if compiler(>=6.4.1)
@available(iOS 27.1, *)
struct SharePendingDeliveryPillV27: View {
    @Environment(\.toolbarVerticalEdge) private var toolbarVerticalEdge
    let labelText: String
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Text(labelText)
                .font(.system(size: 14, weight: .medium))
                .foregroundStyle(.primary)
                .padding(.horizontal, 18)
                .padding(.vertical, 11)
                .glassEffect(.regular.interactive(), in: .capsule)
        }
        .buttonStyle(.plain)
        .padding(.bottom, toolbarVerticalEdge != nil ? 16 : 76)
    }
}

/// iPhone Duo (iOS 27.1+ vertical side-bar mode) quick access button positioned directly above
/// Filter and Search in `.bottomBar`. Completely omitted on standard iPhones, iPads, and Duo
/// unfolded split layout where `toolbarVerticalEdge == nil`.
/// - Tap: opens Settings directly at Paired Hosts & Network (Sections 1–2).
/// - Long-press: quick menu for multi-host switching and direct jumps to Paired Hosts / Network Diagnostics.
@available(iOS 27.1, *)
struct VerticalBarHostNetworkToolbarContent: ToolbarContent {
    @Environment(\.toolbarVerticalEdge) private var toolbarVerticalEdge

    let isPaired: Bool
    let isDemoMode: Bool
    let linkMonitor: ConversationEventsClient
    let onOpenSettingsRoot: () -> Void
    let onOpenPairedHosts: () -> Void
    let onOpenNetworkDiagnostics: () -> Void
    let onSelectGatewayProfile: (GatewayProfile) -> Void

    @ToolbarContentBuilder
    var body: some ToolbarContent {
        if toolbarVerticalEdge != nil && isPaired {
            ToolbarItem(placement: .bottomBar) {
                VerticalBarHostNetworkQuickButton(
                    isDemoMode: isDemoMode,
                    linkMonitor: linkMonitor,
                    onOpenSettingsRoot: onOpenSettingsRoot,
                    onOpenPairedHosts: onOpenPairedHosts,
                    onOpenNetworkDiagnostics: onOpenNetworkDiagnostics,
                    onSelectGatewayProfile: onSelectGatewayProfile
                )
            }
            ToolbarSpacer(.fixed, placement: .bottomBar)
        }
    }
}

@available(iOS 27.1, *)
struct VerticalBarHostNetworkQuickButton: View {
    let isDemoMode: Bool
    let linkMonitor: ConversationEventsClient
    let onOpenSettingsRoot: () -> Void
    let onOpenPairedHosts: () -> Void
    let onOpenNetworkDiagnostics: () -> Void
    let onSelectGatewayProfile: (GatewayProfile) -> Void

    private var gatewayStore: GatewayProfileStore { GatewayProfileStore.shared }

    var body: some View {
        Menu {
            if !isDemoMode && gatewayStore.hasMultipleGateways {
                Section(String(localized: "已配对主机")) {
                    ForEach(gatewayStore.profiles) { profile in
                        let isActive = gatewayStore.activeProfileId == profile.id
                        Button {
                            guard !isActive else { return }
                            onSelectGatewayProfile(profile)
                        } label: {
                            if isActive {
                                Label(profile.resolvedDisplayName, systemImage: "checkmark")
                            } else {
                                Label(profile.resolvedDisplayName, systemImage: profile.platformIconName)
                            }
                        }
                    }
                }
                Divider()
            }

            if !isDemoMode {
                Button {
                    onOpenPairedHosts()
                } label: {
                    Label(String(localized: "已配对主机"), systemImage: "desktopcomputer")
                }
            }

            Button {
                onOpenNetworkDiagnostics()
            } label: {
                Label(String(localized: "网络连接与诊断"), systemImage: "wifi")
            }

            Button {
                onOpenSettingsRoot()
            } label: {
                Label(String(localized: "设置"), systemImage: "gearshape")
            }
        } label: {
            VerticalBarHostNetworkIconView(
                isDemoMode: isDemoMode,
                linkMonitor: linkMonitor
            )
        } primaryAction: {
            onOpenSettingsRoot()
        }
        .tint(AppSettings.shared.homeIconTheme.swiftUIColor)
        .menuOrder(.fixed)
        .accessibilityIdentifier("mgy.duoHostNetworkQuickButton")
    }
}

/// Isolated status icon view so heartbeat transitions never re-evaluate the parent list body.
/// Schedules only discrete link-health transition dates (no 1Hz/60Hz ProMotion wakeups).
@available(iOS 27.1, *)
private struct VerticalBarHostNetworkIconView: View {
    let isDemoMode: Bool
    let linkMonitor: ConversationEventsClient

    private func nextTransitionDates() -> [Date] {
        guard !isDemoMode, linkMonitor.isStarted else { return [] }
        let now = Date()
        var dates: [Date] = [now]
        if !linkMonitor.isConnected {
            if let started = linkMonitor.startedAt {
                let deadline = started.addingTimeInterval(LinkHealthState.connectingGrace + 0.1)
                if deadline > now { dates.append(deadline) }
            }
        } else if linkMonitor.supportsBeat, let last = linkMonitor.lastBeatAt {
            let warn = last.addingTimeInterval(LinkHealthState.attentionAfter + 0.1)
            let drop = last.addingTimeInterval(LinkHealthState.disconnectedAfter + 0.1)
            if warn > now { dates.append(warn) }
            if drop > now { dates.append(drop) }
        }
        return dates
    }

    private func resolvedStatus(at now: Date) -> (dotColor: Color, statusLabel: String) {
        if isDemoMode {
            return (.green, String(localized: "演示模式"))
        }
        let state = linkMonitor.linkState(at: now)
        return (state.dotColor, state.title)
    }

    var body: some View {
        let dates = nextTransitionDates()
        TimelineView(.explicit(dates)) { context in
            let status = resolvedStatus(at: context.date)
            ZStack(alignment: .topTrailing) {
                Image(systemName: "network")
                    .font(.system(size: 17, weight: .semibold))
                Circle()
                    .fill(status.dotColor)
                    .frame(width: 8, height: 8)
                    .overlay(
                        Circle()
                            .stroke(Color(uiColor: .systemBackground), lineWidth: 1.5)
                    )
                    .offset(x: 4, y: -3)
            }
            .frame(width: 32, height: 32)
            .accessibilityElement(children: .ignore)
            .accessibilityLabel("\(String(localized: "已配对主机")) · \(String(localized: "网络"))")
            .accessibilityValue(status.statusLabel)
        }
    }
}
#endif

/// Row interactions: long-press native context menu with Pin, Mute, Rename, Archive, Copy Session ID, and Delete.
struct RowActions: ViewModifier {
    let isSplit: Bool
    let item: ConversationItem
    var onTogglePin: (() -> Void)? = nil
    var onToggleMute: (() -> Void)? = nil
    var onMoveToTop: (() -> Void)? = nil
    var onMoveUp: (() -> Void)? = nil
    var onMoveDown: (() -> Void)? = nil
    var onRename: (() -> Void)? = nil
    var onMoveToProject: (() -> Void)? = nil
    var onArchive: (() -> Void)? = nil
    var onToggleUnread: (() -> Void)? = nil
    var onToggleIgnoreAttention: (() -> Void)? = nil
    let onCopyId: () -> Void
    let onDelete: () -> Void
    
    func body(content: Content) -> some View {
        content.contextMenu {
            if !item.isSideQuestion, let onTogglePin {
                Button {
                    onTogglePin()
                } label: {
                    Label(
                        item.isPinned ? String(localized: "取消置顶") : String(localized: "置顶"),
                        systemImage: item.isPinned ? "pin.slash" : "pin"
                    )
                }
            }
            if !item.isDraft && !item.isSideQuestion, let onToggleMute {
                Button {
                    onToggleMute()
                } label: {
                    Label(
                        item.isMuted ? String(localized: "取消静音") : String(localized: "静音通知"),
                        systemImage: item.isMuted ? "bell" : "bell.slash"
                    )
                }
            }
            if onMoveToTop != nil || onMoveUp != nil || onMoveDown != nil {
                Section {
                    if let onMoveToTop {
                        Button(action: onMoveToTop) {
                            Label(String(localized: "移至文件夹顶部"), systemImage: "arrow.up.to.line")
                        }
                    }
                    if let onMoveUp {
                        Button(action: onMoveUp) {
                            Label(String(localized: "上移"), systemImage: "arrow.up")
                        }
                    }
                    if let onMoveDown {
                        Button(action: onMoveDown) {
                            Label(String(localized: "下移"), systemImage: "arrow.down")
                        }
                    }
                }
            }
            if !item.isDraft {
                if !item.isSideQuestion, let onRename {
                    Button {
                        onRename()
                    } label: {
                        Label("重命名", systemImage: "pencil")
                    }
                }
                if !item.isSideQuestion, let onMoveToProject {
                    Button {
                        onMoveToProject()
                    } label: {
                        Label(String(localized: "移至项目"), systemImage: "folder.badge.gearshape")
                    }
                }
                if !item.isSideQuestion, let onArchive {
                    Button {
                        onArchive()
                    } label: {
                        Label(
                            item.isArchived ? String(localized: "取消归档") : String(localized: "归档"),
                            systemImage: item.isArchived ? "tray.and.arrow.up" : "archivebox"
                        )
                    }
                }
                if !item.isSideQuestion, let onToggleUnread {
                    Button {
                        onToggleUnread()
                    } label: {
                        Label(
                            item.isUnread ? String(localized: "标为已读") : String(localized: "标为未读"),
                            systemImage: item.isUnread ? "envelope.open" : "envelope.badge"
                        )
                    }
                }
                if let onToggleIgnoreAttention {
                    let isRestoring = item.attentionDismissed && !item.status.isError && !item.status.needsAction
                    Button {
                        onToggleIgnoreAttention()
                    } label: {
                        Label(
                            isRestoring ? String(localized: "恢复提醒") : String(localized: "忽略"),
                            systemImage: isRestoring ? "bell.badge" : "bell.slash"
                        )
                    }
                }
                if !item.id.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    Button {
                        onCopyId()
                    } label: {
                        Label("复制会话 ID", systemImage: "doc.on.doc")
                    }
                }
            }
            Button(role: .destructive) {
                onDelete()
            } label: {
                Label("删除", systemImage: "trash")
            }
        }
    }
}


/// iOS 26+ Home bottom-bar center New Chat capsule + surrounding spacers.
/// - Standard horizontal bottom bar: `[Leading Menu] <-flexible-> [Two-line New Chat Capsule] <-flexible-> [Minimized Search]`
/// - iPhone Duo vertical side bar (iOS 27.1+, `toolbarVerticalEdge != nil`): degrades cleanly to compact icon-only button with `.fixed` spacers.
@available(iOS 26.0, *)
struct HomeBottomNewChatToolbarContent<MenuContent: View>: ToolbarContent {
    let targetSubtitle: String?
    let accessibilityTargetName: String
    let onPrimaryTap: () -> Void
    @ViewBuilder let menuContent: () -> MenuContent

    @ToolbarContentBuilder
    var body: some ToolbarContent {
        #if compiler(>=6.4.1)
        if #available(iOS 27.1, *) {
            HomeBottomNewChatToolbarContentV27(
                targetSubtitle: targetSubtitle,
                accessibilityTargetName: accessibilityTargetName,
                onPrimaryTap: onPrimaryTap,
                menuContent: menuContent
            )
        } else {
            ToolbarSpacer(.flexible, placement: .bottomBar)
            ToolbarItem(placement: .bottomBar) {
                HomeBottomNewChatButton(
                    targetSubtitle: targetSubtitle,
                    accessibilityTargetName: accessibilityTargetName,
                    isVerticalBar: false,
                    onPrimaryTap: onPrimaryTap,
                    menuContent: menuContent
                )
            }
            ToolbarSpacer(.flexible, placement: .bottomBar)
        }
        #else
        ToolbarSpacer(.flexible, placement: .bottomBar)
        ToolbarItem(placement: .bottomBar) {
            HomeBottomNewChatButton(
                targetSubtitle: targetSubtitle,
                accessibilityTargetName: accessibilityTargetName,
                isVerticalBar: false,
                onPrimaryTap: onPrimaryTap,
                menuContent: menuContent
            )
        }
        ToolbarSpacer(.flexible, placement: .bottomBar)
        #endif
    }
}

#if compiler(>=6.4.1)
@available(iOS 27.1, *)
private struct HomeBottomNewChatToolbarContentV27<MenuContent: View>: ToolbarContent {
    @Environment(\.toolbarVerticalEdge) private var toolbarVerticalEdge
    let targetSubtitle: String?
    let accessibilityTargetName: String
    let onPrimaryTap: () -> Void
    @ViewBuilder let menuContent: () -> MenuContent

    @ToolbarContentBuilder
    var body: some ToolbarContent {
        if toolbarVerticalEdge != nil {
            ToolbarSpacer(.fixed, placement: .bottomBar)
            ToolbarItem(placement: .bottomBar) {
                HomeBottomNewChatButton(
                    targetSubtitle: targetSubtitle,
                    accessibilityTargetName: accessibilityTargetName,
                    isVerticalBar: true,
                    onPrimaryTap: onPrimaryTap,
                    menuContent: menuContent
                )
            }
            ToolbarSpacer(.fixed, placement: .bottomBar)
        } else {
            ToolbarSpacer(.flexible, placement: .bottomBar)
            ToolbarItem(placement: .bottomBar) {
                HomeBottomNewChatButton(
                    targetSubtitle: targetSubtitle,
                    accessibilityTargetName: accessibilityTargetName,
                    isVerticalBar: false,
                    onPrimaryTap: onPrimaryTap,
                    menuContent: menuContent
                )
            }
            ToolbarSpacer(.flexible, placement: .bottomBar)
        }
    }
}
#endif

@available(iOS 26.0, *)
struct HomeBottomNewChatButton<MenuContent: View>: View {
    let targetSubtitle: String?
    let accessibilityTargetName: String
    let isVerticalBar: Bool
    let onPrimaryTap: () -> Void
    @ViewBuilder let menuContent: () -> MenuContent

    var body: some View {
        Menu {
            menuContent()
        } label: {
            if isVerticalBar {
                Label(String(localized: "新对话"), systemImage: "square.and.pencil")
                    .labelStyle(.iconOnly)
            } else {
                HStack(spacing: 7) {
                    Image(systemName: "square.and.pencil")
                        .font(.system(size: 16, weight: .semibold))
                        .foregroundStyle(AppSettings.shared.homeIconTheme.swiftUIColor)
                        .fixedSize()
                    if let subtitle = targetSubtitle, !subtitle.isEmpty {
                        VStack(alignment: .leading, spacing: 1) {
                            Text(String(localized: "新对话"))
                                .font(.system(size: 12.5, weight: .semibold))
                                .foregroundStyle(.primary)
                                .lineLimit(1)
                            Text(subtitle)
                                .font(.system(size: 10.5, weight: .medium))
                                .foregroundStyle(.primary.opacity(0.78))
                                .lineLimit(1)
                                .truncationMode(.tail)
                        }
                        .frame(maxWidth: 160, alignment: .leading)
                    } else {
                        Text(String(localized: "新对话"))
                            .font(.system(size: 14, weight: .semibold))
                            .foregroundStyle(.primary)
                            .lineLimit(1)
                    }
                }
                .padding(.horizontal, 6)
                .fixedSize(horizontal: true, vertical: false)
            }
        } primaryAction: {
            onPrimaryTap()
        }
        .tint(AppSettings.shared.homeIconTheme.swiftUIColor)
        .menuOrder(.fixed)
        .accessibilityLabel(String(localized: "快捷新建会话（默认：\(accessibilityTargetName)）"))
        .accessibilityIdentifier("mgy.homeBottomNewChatButton")
    }
}

/// Show/hide button for the conversation list column, placed in the chat column's toolbar.
struct SidebarToggleToolbarItem: ToolbarContent {
    let isShown: Bool
    let action: () -> Void
    
    var body: some ToolbarContent {
        ToolbarItem(placement: .topBarLeading) {
            Button(action: action) {
                Image(systemName: "sidebar.leading")
                    .font(.system(size: 16, weight: .semibold))
            }
            .accessibilityLabel(isShown ? String(localized: "收起侧栏") : String(localized: "展开侧栏"))
        }
    }
}


/// iPhone: the system search field (a Liquid Glass capsule at the bottom). On iPad the system moves it into
/// the top toolbar, so the same bottom bar (search capsule or custom 3-slot New Chat bar) is drawn in-place
/// with the native glass effect so switching modes never recreates the sidebar List.
struct ConversationSearch<LeadingAccessory: View, TrailingAccessory: View, CustomBottomBar: View>: ViewModifier {
    @Binding var text: String
    let usesBottomCapsule: Bool
    var showCustomBottomBar: Bool = false
    var minimizeSystemSearch: Bool = true
    var attachSystemSearch: Bool = true
    let bottomSafeArea: CGFloat
    var filterName: String? = nil
    var iconColor: Color = .primary
    var isSearchFocused: FocusState<Bool>.Binding
    @Binding var isSearchPresented: Bool
    var onBottomCapsuleAppear: (() -> Void)? = nil
    var onDismissBottomCapsuleSearch: (() -> Void)? = nil
    @ViewBuilder var leadingAccessory: () -> LeadingAccessory
    @ViewBuilder var trailingAccessory: () -> TrailingAccessory
    @ViewBuilder var customBottomBar: () -> CustomBottomBar
    @State private var isDockedKeyboardVisible: Bool = false
    @State private var keyboardStateCoalescer = NextFrameCoalescer()

    private var prompt: String {
        if let filterName, !filterName.isEmpty {
            return String(localized: "在「\(filterName)」中搜索...")
        }
        return String(localized: "搜索会话或工作区...")
    }

    private var capsuleBottomPadding: CGFloat {
        ChatBottomBarLayout.bottomPadding(
            outerBottomSafeArea: bottomSafeArea,
            isDockedKeyboardVisible: isDockedKeyboardVisible
        )
    }
    
    func body(content: Content) -> some View {
        if usesBottomCapsule {
            content
                .safeAreaInset(edge: .bottom, spacing: 0) {
                    Group {
                        if showCustomBottomBar {
                            customBottomBar()
                        } else {
                            // Intentionally avoid `GlassEffectContainerCompat` here: on iOS 26/27,
                            // sharing a glass container between a `Menu` accessory and the sibling
                            // search capsule causes the capsule to swallow taps on the menu's
                            // overlapping bottom row.
                            HStack(spacing: 10) {
                                if onDismissBottomCapsuleSearch == nil {
                                    leadingAccessory()
                                }

                                HStack(spacing: 8) {
                                    Image(systemName: "magnifyingglass")
                                        .foregroundStyle(.secondary)
                                    TextField(prompt, text: $text)
                                        .textFieldStyle(.plain)
                                        .focused(isSearchFocused)
                                        .submitLabel(.search)
                                        .autocorrectionDisabled()
                                        .onAppear {
                                            onBottomCapsuleAppear?()
                                        }
                                    if !text.isEmpty {
                                        Button { text = "" } label: {
                                            Image(systemName: "xmark.circle.fill").foregroundStyle(.secondary)
                                        }
                                        .buttonStyle(.plain)
                                    }
                                }
                                .padding(.horizontal, 16)
                                .frame(height: 48)
                                .frame(maxWidth: .infinity)
                                .mgyGlassCapsule()

                                if let onDismiss = onDismissBottomCapsuleSearch {
                                    Button {
                                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                        onDismiss()
                                    } label: {
                                        Image(systemName: "xmark")
                                            .font(.system(size: 16, weight: .semibold))
                                            .foregroundStyle(iconColor)
                                            .frame(width: 48, height: 48)
                                            .contentShape(Circle())
                                    }
                                    .buttonStyle(.plain)
                                    .mgyGlassCircle()
                                    .accessibilityLabel(String(localized: "关闭搜索"))
                                } else {
                                    trailingAccessory()
                                }
                            }
                        }
                    }
                    .padding(.horizontal, 16)
                    .padding(.bottom, capsuleBottomPadding)
                }
                .ignoresSafeArea(.container, edges: .bottom)
                .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardWillChangeFrameNotification)) { notif in
                    let docked = ChatBottomBarLayout.isKeyboardDocked(from: notif)
                    if isDockedKeyboardVisible != docked {
                        keyboardStateCoalescer.schedule {
                            if isDockedKeyboardVisible != docked {
                                isDockedKeyboardVisible = docked
                            }
                        }
                    }
                }
                .onReceive(NotificationCenter.default.publisher(for: UIResponder.keyboardWillHideNotification)) { _ in
                    if isDockedKeyboardVisible {
                        keyboardStateCoalescer.schedule {
                            if isDockedKeyboardVisible {
                                isDockedKeyboardVisible = false
                            }
                        }
                    }
                }
        } else if !attachSystemSearch {
            #if compiler(>=6.4.1)
            if #available(iOS 27.1, *) {
                content.modifier(
                    VerticalRailSearchFallbackModifier(
                        text: $text,
                        isSearchPresented: $isSearchPresented,
                        prompt: prompt
                    )
                )
            } else if isSearchPresented || !text.isEmpty {
                content.searchable(text: $text, isPresented: $isSearchPresented, prompt: prompt)
            } else {
                content
            }
            #else
            if isSearchPresented || !text.isEmpty {
                content.searchable(text: $text, isPresented: $isSearchPresented, prompt: prompt)
            } else {
                content
            }
            #endif
        } else {
            if #available(iOS 26.0, *) {
                content
                    .searchable(text: $text, isPresented: $isSearchPresented, prompt: prompt)
                    .searchToolbarBehavior(minimizeSystemSearch ? .minimize : .automatic)
            } else {
                content.searchable(text: $text, isPresented: $isSearchPresented, prompt: prompt)
            }
        }
    }
}

#if compiler(>=6.4.1)
@available(iOS 27.1, *)
private struct VerticalRailSearchFallbackModifier: ViewModifier {
    @Environment(\.toolbarVerticalEdge) private var toolbarVerticalEdge
    @Binding var text: String
    @Binding var isSearchPresented: Bool
    let prompt: String

    func body(content: Content) -> some View {
        if toolbarVerticalEdge != nil {
            content
                .searchable(text: $text, isPresented: $isSearchPresented, prompt: prompt)
                .searchToolbarBehavior(.minimize)
        } else if isSearchPresented || !text.isEmpty {
            content.searchable(text: $text, isPresented: $isSearchPresented, prompt: prompt)
        } else {
            content
        }
    }
}
#endif

/// 原样复刻电脑端 (status-task-running) 终端指令动效指示器
/// - 视口: 16x16
/// - 提示符 >: M3.7 5.2L6.7 8L3.7 10.8 (strokeWidth 1.4, round cap/join)
/// - 光标下划线 _: M8.3 10.8H12.3
/// - 动画: 1.05s 周期, 0~55% 显示, 56~100% 隐藏
struct TerminalRunningIndicator: View {
    var size: CGFloat = 12
    var color: Color = .green
    
    var body: some View {
        TimelineView(.periodic(from: .now, by: 0.6)) { timeline in
            let elapsed = timeline.date.timeIntervalSinceReferenceDate.truncatingRemainder(dividingBy: 1.05)
            let isCaretVisible = elapsed <= 0.5775 // 55% of 1.05s
            
            Canvas { context, canvasSize in
                let scale = canvasSize.width / 16.0
                let stroke = StrokeStyle(lineWidth: 1.4 * scale, lineCap: .round, lineJoin: .round)
                
                // 1. 终端提示符 >
                var prompt = Path()
                prompt.move(to: CGPoint(x: 3.7 * scale, y: 5.2 * scale))
                prompt.addLine(to: CGPoint(x: 6.7 * scale, y: 8.0 * scale))
                prompt.addLine(to: CGPoint(x: 3.7 * scale, y: 10.8 * scale))
                context.stroke(prompt, with: .color(color), style: stroke)
                
                // 2. 下划线光标 _
                if isCaretVisible {
                    var caret = Path()
                    caret.move(to: CGPoint(x: 8.3 * scale, y: 10.8 * scale))
                    caret.addLine(to: CGPoint(x: 12.3 * scale, y: 10.8 * scale))
                    context.stroke(caret, with: .color(color), style: stroke)
                }
            }
            .frame(width: size, height: size)
        }
    }
}


enum ConversationStatusBadgeStrings {
    static var actionRequired: String {
        switch AppUILanguage.current {
        case .zhHans: return "待确认"
        case .zhHant: return "待確認"
        case .ja: return "確認待ち"
        case .tr: return "Onay gerekli"
        case .vi: return "Cần xác nhận"
        case .ko: return "확인 필요"
        case .ptBR: return "Ação necessária"
        case .ru: return "Нужно действие"
        case .es: return "Acción requerida"
        case .de: return "Aktion nötig"
        case .fr: return "Action requise"
        case .id: return "Perlu tindakan"
        case .th: return "ต้องดำเนินการ"
        case .it: return "Azione richiesta"
        case .pl: return "Wymagana akcja"
        case .ar: return "إجراء مطلوب"
        case .uk: return "Потрібна дія"
        case .he: return "נדרשת פעולה"
        case .ms: return "Perlu tindakan"
        case .en: return "Action required"
        }
    }

    static var actionShort: String {
        switch AppUILanguage.current {
        case .zhHans: return "待确认"
        case .zhHant: return "待確認"
        case .ja: return "確認待ち"
        case .tr: return "İşlem"
        case .vi: return "Duyệt"
        case .ko: return "확인"
        case .ptBR: return "Ação"
        case .ru: return "Действие"
        case .es: return "Acción"
        case .de: return "Aktion"
        case .fr: return "Action"
        case .id: return "Tindakan"
        case .th: return "รอยืนยัน"
        case .it: return "Azione"
        case .pl: return "Akcja"
        case .ar: return "إجراء"
        case .uk: return "Дія"
        case .he: return "פעולה"
        case .ms: return "Tindakan"
        case .en: return "Action"
        }
    }

    static var error: String {
        switch AppUILanguage.current {
        case .zhHans: return "异常"
        case .zhHant: return "異常"
        case .ja: return "エラー"
        case .tr: return "Hata"
        case .vi: return "Lỗi"
        case .ko: return "오류"
        case .ptBR: return "Erro"
        case .ru: return "Ошибка"
        case .es: return "Error"
        case .de: return "Fehler"
        case .fr: return "Erreur"
        case .id: return "Error"
        case .th: return "ผิดพลาด"
        case .it: return "Errore"
        case .pl: return "Błąd"
        case .ar: return "خطأ"
        case .uk: return "Помилка"
        case .he: return "שגיאה"
        case .ms: return "Ralat"
        case .en: return "Error"
        }
    }

    static var working: String {
        switch AppUILanguage.current {
        case .zhHans: return "运行中"
        case .zhHant: return "執行中"
        case .ja: return "実行中"
        case .tr: return "Çalışıyor"
        case .vi: return "Đang chạy"
        case .ko: return "실행 중"
        case .ptBR: return "Em execução"
        case .ru: return "В работе"
        case .es: return "En curso"
        case .de: return "Aktiv"
        case .fr: return "En cours"
        case .id: return "Berjalan"
        case .th: return "กำลังทำงาน"
        case .it: return "In corso"
        case .pl: return "W toku"
        case .ar: return "قيد العمل"
        case .uk: return "Працює"
        case .he: return "בעבודה"
        case .ms: return "Bekerja"
        case .en: return "Working"
        }
    }

    static var runningCommand: String {
        switch AppUILanguage.current {
        case .zhHans: return "执行命令"
        case .zhHant: return "執行命令"
        case .ja: return "コマンド実行中"
        case .tr: return "Komut çalışıyor"
        case .vi: return "Đang chạy lệnh"
        case .ko: return "명령 실행 중"
        case .ptBR: return "Executando comando"
        case .ru: return "Выполняет команду"
        case .es: return "Ejecutando comando"
        case .de: return "Befehl läuft"
        case .fr: return "Commande en cours"
        case .id: return "Menjalankan perintah"
        case .th: return "กำลังรันคำสั่ง"
        case .it: return "Comando"
        case .pl: return "Polecenie"
        case .ar: return "تنفيذ أمر"
        case .uk: return "Команда"
        case .he: return "מריץ פקודה"
        case .ms: return "Arahan"
        case .en: return "Running command"
        }
    }

    static var draft: String {
        switch AppUILanguage.current {
        case .zhHans, .zhHant: return "草稿"
        case .ja: return "下書き"
        case .tr: return "TASLAK"
        case .vi: return "NHÁP"
        case .ko: return "초안"
        case .ptBR: return "RASCUNHO"
        case .ru: return "ЧЕРНОВИК"
        case .es: return "BORRADOR"
        case .de: return "ENTWURF"
        case .fr: return "BROUILLON"
        case .id: return "DRAF"
        case .th: return "ฉบับร่าง"
        case .it: return "BOZZA"
        case .pl: return "SZKIC"
        case .ar: return "مسودة"
        case .uk: return "ЧЕРНЕТКА"
        case .he: return "טיוטה"
        case .ms: return "DRAF"
        case .en: return "DRAFT"
        }
    }

    static var ignored: String {
        switch AppUILanguage.current {
        case .zhHans, .zhHant: return "已忽略"
        case .ja: return "無視済み"
        case .tr: return "Yoksayıldı"
        case .vi: return "Đã bỏ qua"
        case .ko: return "무시됨"
        case .ptBR: return "Ignorado"
        case .ru: return "Пропущено"
        case .es: return "Ignorado"
        case .de: return "Ignoriert"
        case .fr: return "Ignoré"
        case .id: return "Diabaikan"
        case .th: return "ละเว้นแล้ว"
        case .it: return "Ignorato"
        case .pl: return "Zignorowano"
        case .ar: return "مُتجاهَل"
        case .uk: return "Ігноровано"
        case .he: return "התעלמת"
        case .ms: return "Diabaikan"
        case .en: return "Ignored"
        }
    }

    static var cancelled: String {
        switch AppUILanguage.current {
        case .zhHans, .zhHant: return "已中止"
        case .ja: return "中断"
        case .tr: return "Durduruldu"
        case .vi: return "Đã dừng"
        case .ko: return "중단됨"
        case .ptBR: return "Parado"
        case .ru: return "Остановлено"
        case .es: return "Detenido"
        case .de: return "Gestoppt"
        case .fr: return "Arrêté"
        case .id: return "Dihentikan"
        case .th: return "หยุดแล้ว"
        case .it: return "Fermato"
        case .pl: return "Zatrzymano"
        case .ar: return "متوقف"
        case .uk: return "Зупинено"
        case .he: return "נעצר"
        case .ms: return "Dihentikan"
        case .en: return "Stopped"
        }
    }

    static func queued(_ count: Int) -> String {
        switch AppUILanguage.current {
        case .zhHans: return "队列 \(count)"
        case .zhHant: return "佇列 \(count)"
        case .ja: return "キュー \(count)"
        case .tr: return "Sıra \(count)"
        case .vi: return "Hàng đợi \(count)"
        case .ko: return "대기열 \(count)"
        case .ptBR: return "Fila \(count)"
        case .ru: return "Очередь \(count)"
        case .es: return "Cola \(count)"
        case .de: return "Wartend \(count)"
        case .fr: return "File \(count)"
        case .id: return "Antrean \(count)"
        case .th: return "คิว \(count)"
        case .it: return "Coda \(count)"
        case .pl: return "Kolejka \(count)"
        case .ar: return "انتظار \(count)"
        case .uk: return "Черга \(count)"
        case .he: return "תור \(count)"
        case .ms: return "Barisan \(count)"
        case .en: return "Queue \(count)"
        }
    }

    static func actionLabel(for kind: String?, short: Bool) -> String {
        switch kind?.lowercased() {
        case "approval":
            switch AppUILanguage.current {
            case .zhHans: return "待审批"
            case .zhHant: return "待審批"
            case .ja: return "承認待ち"
            case .tr: return "Onay"
            case .vi: return "Phê duyệt"
            case .ko: return "승인"
            case .ptBR: return "Aprovar"
            case .ru: return "Одобрить"
            case .es: return "Aprobar"
            case .de: return "Freigeben"
            case .fr: return "Approuver"
            case .id: return "Setujui"
            case .th: return "อนุมัติ"
            case .it: return "Approva"
            case .pl: return "Zatwierdź"
            case .ar: return "موافقة"
            case .uk: return "Схвалити"
            case .he: return "אישור"
            case .ms: return "Luluskan"
            case .en: return "Approve"
            }
        case "question":
            switch AppUILanguage.current {
            case .zhHans, .zhHant: return "待回答"
            case .ja: return "回答待ち"
            case .tr: return "Soru"
            case .vi: return "Câu hỏi"
            case .ko: return "질문"
            case .ptBR: return "Pergunta"
            case .ru: return "Вопрос"
            case .es: return "Pregunta"
            case .de: return "Frage"
            case .fr: return "Question"
            case .id: return "Pertanyaan"
            case .th: return "คำถาม"
            case .it: return "Domanda"
            case .pl: return "Pytanie"
            case .ar: return "سؤال"
            case .uk: return "Питання"
            case .he: return "שאלה"
            case .ms: return "Soalan"
            case .en: return "Question"
            }
        case "proceed":
            switch AppUILanguage.current {
            case .zhHans: return short ? "待确认" : "待确认计划"
            case .zhHant: return short ? "待確認" : "待確認計劃"
            case .ja: return "計画確認"
            case .tr: return "Plan"
            case .vi: return "Xem kế hoạch"
            case .ko: return "계획 확인"
            case .ptBR: return "Revisar plano"
            case .ru: return short ? "План" : "Проверить план"
            case .es: return short ? "Plan" : "Revisar plan"
            case .de: return short ? "Plan" : "Plan prüfen"
            case .fr: return short ? "Plan" : "Voir le plan"
            case .id: return short ? "Rencana" : "Tinjau rencana"
            case .th: return short ? "แผน" : "ตรวจแผน"
            case .it: return short ? "Piano" : "Rivedi piano"
            case .pl: return short ? "Plan" : "Przejrzyj plan"
            case .ar: return short ? "الخطة" : "مراجعة الخطة"
            case .uk: return short ? "План" : "Огляд плану"
            case .he: return short ? "תוכנית" : "בדיקת תוכנית"
            case .ms: return short ? "Pelan" : "Semak Pelan"
            case .en: return "Review Plan"
            }
        default:
            return short ? actionShort : actionRequired
        }
    }
}

/// 独立弹窗呈现已归档会话：避免在主列表页原地切换上下文造成体验割裂。
struct ArchivedConversationsModalSheet: View {
    @Environment(\.dismiss) private var dismiss
    let viewModel: ConversationListViewModel
    let onOpenConversation: (ConversationItem) -> Void
    @State private var searchText = ""
    @State private var pendingDeleteItem: ConversationItem? = nil
    @State private var selectedTab: ArchivedTab = .conversations
    @State private var swipeCoordinator = BranchChildSwipeCoordinator()

    private enum ArchivedTab: Hashable {
        case conversations
        case projects
    }

    private var filteredProjects: [ProjectItem] {
        let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let all = viewModel.archivedProjects
        guard !q.isEmpty else { return all }
        return all.filter { p in
            p.displayName.lowercased().contains(q)
                || p.path.lowercased().contains(q)
                || p.uri.lowercased().contains(q)
        }
    }

    private var filteredItems: [ConversationItem] {
        let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let all = viewModel.archivedConversations
        guard !q.isEmpty else { return all }
        // Avoid hiding valid server-matched items (e.g. matched on summary/projectId/workspaceUri/disk title)
        // once the paginated endpoint has returned results for this query.
        if viewModel.isArchivedSearchServerMatched(for: q) {
            return all
        }
        return all.filter { item in
            item.title.lowercased().contains(q)
                || item.workspaceName.lowercased().contains(q)
                || item.id.lowercased().contains(q)
        }
    }

    var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                Picker("", selection: $selectedTab) {
                    Text(String(localized: "会话")).tag(ArchivedTab.conversations)
                    Text(String(localized: "项目")).tag(ArchivedTab.projects)
                }
                .pickerStyle(.segmented)
                .padding(.horizontal, 16)
                .padding(.top, 8)
                .padding(.bottom, 6)

                Group {
                    if selectedTab == .projects {
                        if viewModel.isLoadingArchivedProjects && viewModel.archivedProjects.isEmpty {
                            VStack(spacing: 12) {
                                ProgressView()
                                Text(String(localized: "正在加载已归档项目…"))
                                    .font(.subheadline)
                                    .foregroundStyle(.secondary)
                            }
                            .frame(maxWidth: .infinity, maxHeight: .infinity)
                        } else if filteredProjects.isEmpty {
                            ContentUnavailableView(
                                searchText.isEmpty ? String(localized: "暂无已归档项目") : String(localized: "未找到匹配的已归档项目"),
                                systemImage: searchText.isEmpty ? "archivebox" : "magnifyingglass"
                            )
                        } else {
                            List {
                                ForEach(filteredProjects) { proj in
                                    HStack(alignment: .center, spacing: 10) {
                                        VStack(alignment: .leading, spacing: 3) {
                                            Text(proj.displayName)
                                                .font(.system(size: 15, weight: .semibold))
                                                .foregroundStyle(.primary)
                                                .lineLimit(1)
                                            let subtitle = !proj.path.isEmpty ? proj.path : (proj.isVirtual ? String(localized: "虚拟项目") : proj.uri)
                                            if !subtitle.isEmpty {
                                                Text(subtitle)
                                                    .font(.system(size: 12))
                                                    .foregroundStyle(.secondary)
                                                    .lineLimit(1)
                                            }
                                        }
                                        Spacer(minLength: 8)
                                        if let pid = proj.rawId, !pid.isEmpty {
                                            Button {
                                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                                Task { _ = await viewModel.setProjectArchived(projectId: pid, archived: false) }
                                            } label: {
                                                Text(String(localized: "取消归档"))
                                                    .font(.system(size: 12, weight: .semibold))
                                                    .foregroundStyle(.primary.opacity(0.82))
                                                    .lineLimit(1)
                                                    .fixedSize(horizontal: true, vertical: false)
                                                    .padding(.horizontal, 10)
                                                    .padding(.vertical, 5)
                                                    .background(Color(uiColor: .secondarySystemFill), in: Capsule())
                                            }
                                            .buttonStyle(.borderless)
                                            .layoutPriority(1)
                                        }
                                    }
                                    .padding(.vertical, 3)
                                }
                            }
                            .listStyle(.insetGrouped)
                        }
                    } else if viewModel.isLoadingArchivedPage && viewModel.archivedConversations.isEmpty {
                    VStack(spacing: 12) {
                        ProgressView()
                        Text(String(localized: "正在加载归档会话…"))
                            .font(.subheadline)
                            .foregroundStyle(.secondary)
                    }
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                } else if let err = viewModel.archivedErrorMessage, filteredItems.isEmpty {
                    ContentUnavailableView {
                        Label(String(localized: "加载归档会话失败"), systemImage: "exclamationmark.triangle")
                    } description: {
                        Text(err)
                    } actions: {
                        Button(String(localized: "重试")) {
                            Task { await viewModel.loadArchivedConversationsPage(reset: true, queryOverride: searchText) }
                        }
                        .buttonStyle(.borderedProminent)
                    }
                } else if filteredItems.isEmpty {
                    ContentUnavailableView(
                        searchText.isEmpty ? String(localized: "暂无归档会话") : String(localized: "未找到匹配的归档会话"),
                        systemImage: searchText.isEmpty ? "archivebox" : "magnifyingglass",
                        description: Text(searchText.isEmpty
                            ? String(localized: "归档后的会话会收纳在这里，随时可一键恢复到主列表。")
                            : String(localized: "尝试更换关键词，或向下加载更多已归档会话。"))
                    )
                } else {
                    ScrollView {
                        LazyVStack(spacing: 8) {
                            if let err = viewModel.archivedErrorMessage {
                                HStack(spacing: 8) {
                                    Image(systemName: "exclamationmark.triangle.fill")
                                        .foregroundStyle(.orange)
                                    Text(err)
                                        .font(.caption)
                                        .foregroundStyle(.secondary)
                                        .lineLimit(2)
                                    Spacer(minLength: 4)
                                    Button(String(localized: "重试")) {
                                        let shouldResetRetry = !viewModel.archivedHasMore || viewModel.archivedPageItems.isEmpty
                                        Task { await viewModel.loadArchivedConversationsPage(reset: shouldResetRetry, queryOverride: searchText) }
                                    }
                                    .font(.caption.weight(.semibold))
                                }
                                .padding(.horizontal, 14)
                                .padding(.vertical, 10)
                                .background(Color(uiColor: .secondarySystemGroupedBackground), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                            }
                            ForEach(filteredItems) { item in
                                ArchivedConversationSwipeRow(
                                    item: item,
                                    swipeCoordinator: swipeCoordinator,
                                    onOpen: {
                                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                        onOpenConversation(item)
                                    },
                                    onUnarchive: {
                                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                        swipeCoordinator.closeAll()
                                        viewModel.toggleArchive(item: item)
                                    },
                                    onRequestDelete: {
                                        pendingDeleteItem = item
                                    }
                                )
                            }

                            if viewModel.archivedHasMore || viewModel.isLoadingArchivedPage {
                                HStack {
                                    Spacer()
                                    if viewModel.isLoadingArchivedPage {
                                        ProgressView()
                                            .controlSize(.small)
                                    } else {
                                        Button {
                                            Task { await viewModel.loadArchivedConversationsPage(reset: false, queryOverride: searchText) }
                                        } label: {
                                            Text(String(localized: "加载更多已归档会话 (\(viewModel.archivedConversations.count)/\(viewModel.archivedTotalCount))", locale: AppUILanguage.westernDigitLocale))
                                                .font(.system(size: 12.5, weight: .medium))
                                                .foregroundStyle(.secondary)
                                        }
                                        .onAppear {
                                            Task { await viewModel.loadArchivedConversationsPage(reset: false, queryOverride: searchText) }
                                        }
                                    }
                                    Spacer()
                                }
                                .padding(.vertical, 10)
                            }
                        }
                        .padding(.horizontal, 16)
                        .padding(.top, 10)
                        .padding(.bottom, 20)
                    }
                    .scrollDismissesKeyboard(.interactively)
                }
            }
            }
            .background(Color(uiColor: .systemGroupedBackground))
            .navigationTitle(
                selectedTab == .projects
                    ? String(localized: "已归档项目 (\(viewModel.archivedProjects.count))", locale: AppUILanguage.westernDigitLocale)
                    : String(localized: "已归档会话 (\(max(viewModel.archivedCount, viewModel.archivedConversations.count)))", locale: AppUILanguage.westernDigitLocale)
            )
            .navigationBarTitleDisplayMode(.inline)
            .searchable(
                text: $searchText,
                placement: .navigationBarDrawer(displayMode: .always),
                prompt: selectedTab == .projects ? String(localized: "搜索已归档项目") : String(localized: "搜索归档会话")
            )
            .onChange(of: selectedTab) { _, newTab in
                swipeCoordinator.closeAll()
                if newTab == .projects {
                    Task { await viewModel.loadArchivedProjects() }
                }
            }
            .onChange(of: searchText) { _, _ in
                swipeCoordinator.closeAll()
            }
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button(String(localized: "完成")) {
                        dismiss()
                    }
                    .fontWeight(.semibold)
                }
            }
            .task(id: searchText) {
                let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines)
                guard viewModel.serverArchivedCount != nil else {
                    viewModel.clearArchivedError()
                    return
                }
                if !q.isEmpty {
                    try? await Task.sleep(nanoseconds: 220_000_000)
                    guard !Task.isCancelled else { return }
                }
                await viewModel.loadArchivedConversationsPage(reset: true, queryOverride: q)
            }
            .onDisappear {
                viewModel.clearArchivedError()
            }
            .confirmationDialog(
                archivedDeleteConfirmationTitle,
                isPresented: Binding(
                    get: { pendingDeleteItem != nil },
                    set: { if !$0 { pendingDeleteItem = nil } }
                ),
                titleVisibility: .visible,
                presenting: pendingDeleteItem
            ) { item in
                Button(String(localized: "删除"), role: .destructive) {
                    pendingDeleteItem = nil
                    Task { await viewModel.deleteConversation(item: item) }
                }
                Button(String(localized: "取消"), role: .cancel) {
                    pendingDeleteItem = nil
                }
            }
        }
    }

    private var archivedDeleteConfirmationTitle: String {
        let baseTitle = String(localized: "确定永久删除此归档会话吗？")
        guard let item = pendingDeleteItem else { return baseTitle }
        let impact = viewModel.deleteCascadeImpact(for: item)
        if let warning = sideBranchCascadeDeleteWarning(
            sideBranchCount: impact.totalCount,
            runningSideBranchCount: impact.runningCount
        ) {
            return "\(baseTitle)\n\(warning)"
        }
        return baseTitle
    }
}

@Observable
@MainActor
private final class ArchivedSwipeRowMotionState {
    var offsetX: CGFloat = 0
    @ObservationIgnored var dragStartOffset: CGFloat = 0
}

private struct ArchivedSwipeTrailingDeleteView: View {
    let motion: ArchivedSwipeRowMotionState
    let maxTrailingReveal: CGFloat
    let onDelete: () -> Void

    var body: some View {
        let revealed = max(0, -motion.offsetX)
        let progress = min(1, revealed / maxTrailingReveal)
        HStack(spacing: 0) {
            Spacer(minLength: 0)
            if revealed > 0.5 {
                Button {
                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                    onDelete()
                } label: {
                    Image(systemName: "trash.fill")
                        .font(.system(size: 16, weight: .semibold))
                        .foregroundStyle(.white)
                        .frame(width: 38, height: 38)
                        .background(Color(uiColor: .systemRed), in: Circle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel(String(localized: "删除"))
                .scaleEffect(0.76 + 0.24 * progress)
                .opacity(Double(min(1, progress * 1.4)))
                .allowsHitTesting(revealed > 12)
                .frame(width: maxTrailingReveal)
            } else {
                Color.clear
                    .frame(width: maxTrailingReveal, height: 1)
            }
        }
    }
}

private struct ArchivedSwipeForegroundOffsetView<Content: View>: View {
    let motion: ArchivedSwipeRowMotionState
    let dirSign: CGFloat
    let content: Content

    var body: some View {
        content
            .offset(x: motion.offsetX * dirSign)
    }
}

private struct ArchivedSwipeExternalCloseObserver: View {
    let rowId: String
    let coordinator: BranchChildSwipeCoordinator
    let motion: ArchivedSwipeRowMotionState

    var body: some View {
        let isOpen = coordinator.openRowId == rowId
        Color.clear
            .allowsHitTesting(false)
            .onChange(of: isOpen) { _, open in
                if !open && motion.offsetX != 0 {
                    withAnimation(.snappy(duration: 0.22, extraBounce: 0)) {
                        motion.offsetX = 0
                    }
                }
            }
    }
}

private struct ArchivedConversationSwipeRow: View {
    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.layoutDirection) private var layoutDirection

    let item: ConversationItem
    let swipeCoordinator: BranchChildSwipeCoordinator
    let onOpen: () -> Void
    let onUnarchive: () -> Void
    let onRequestDelete: () -> Void

    @State private var motion = ArchivedSwipeRowMotionState()
    private let maxTrailingReveal: CGFloat = 64

    private var swipeDirSign: CGFloat {
        layoutDirection == .rightToLeft ? -1 : 1
    }

    private func closeSwipe() {
        swipeCoordinator.closeIfMatching(item.id)
        if motion.offsetX != 0 {
            withAnimation(.snappy(duration: 0.22, extraBounce: 0)) {
                motion.offsetX = 0
            }
        }
    }

    var body: some View {
        let cardShape = RoundedRectangle(cornerRadius: 12, style: .continuous)
        let cardBg = Color(uiColor: .secondarySystemGroupedBackground)
        let cardBorder = colorScheme == .dark
            ? Color.white.opacity(0.08)
            : Color.black.opacity(0.06)

        let foreground = HStack(alignment: .center, spacing: 10) {
            VStack(alignment: .leading, spacing: 4) {
                Text(item.title)
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(.primary)
                    .lineLimit(1)
                HStack(spacing: 6) {
                    let wsArchived = item.isPureChat ? String(localized: "独立对话") : item.workspaceName
                    Text(wsArchived)
                        .font(.system(size: 12, design: workspaceDisplayFontDesign(for: wsArchived, preferDefault: item.isPureChat)))
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                    if !item.relativeTimeString.isEmpty {
                        Text("· \(item.relativeTimeString)")
                            .font(.system(size: 12))
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                    }
                }
            }
            Spacer(minLength: 8)
            Button {
                if abs(motion.offsetX) > 1 {
                    closeSwipe()
                } else {
                    onUnarchive()
                }
            } label: {
                Text(String(localized: "取消归档"))
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(.primary.opacity(0.82))
                    .padding(.horizontal, 10)
                    .padding(.vertical, 5)
                    .background(Color(uiColor: .secondarySystemFill), in: Capsule())
            }
            .buttonStyle(.borderless)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 11)
        .background(cardBg, in: cardShape)
        .overlay(
            cardShape.strokeBorder(cardBorder, lineWidth: 0.5)
        )
        .contentShape(cardShape)
        .onTapGesture {
            if abs(motion.offsetX) > 1 {
                closeSwipe()
            } else {
                onOpen()
            }
        }
        .modifier(
            BranchChildHorizontalSwipeModifier(
                canSwipeRight: { layoutDirection == .rightToLeft ? true : motion.offsetX < -0.5 },
                onBegan: {
                    swipeCoordinator.closeOtherThan(item.id)
                    motion.dragStartOffset = motion.offsetX
                },
                onChanged: { tx in
                    let signedTx = tx * swipeDirSign
                    let raw = motion.dragStartOffset + signedTx
                    if raw > 0 {
                        motion.offsetX = 0
                    } else if raw < -maxTrailingReveal {
                        motion.offsetX = -maxTrailingReveal + (raw + maxTrailingReveal) * 0.22
                    } else {
                        motion.offsetX = raw
                    }
                },
                onEnded: { _, vx in
                    let signedVx = vx * swipeDirSign
                    let target: CGFloat
                    if signedVx < -420 || motion.offsetX < -maxTrailingReveal * 0.45 {
                        target = -maxTrailingReveal
                    } else {
                        target = 0
                    }
                    if target != 0 && motion.dragStartOffset == 0 {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    }
                    withAnimation(.snappy(duration: 0.24, extraBounce: 0)) {
                        motion.offsetX = target
                    }
                    if target != 0 {
                        swipeCoordinator.setOpen(item.id)
                    } else {
                        swipeCoordinator.closeIfMatching(item.id)
                    }
                }
            )
        )

        ZStack {
            ArchivedSwipeTrailingDeleteView(
                motion: motion,
                maxTrailingReveal: maxTrailingReveal,
                onDelete: {
                    closeSwipe()
                    onRequestDelete()
                }
            )
            ArchivedSwipeForegroundOffsetView(
                motion: motion,
                dirSign: swipeDirSign,
                content: foreground
            )
        }
        .clipShape(cardShape)
        .background(
            ArchivedSwipeExternalCloseObserver(
                rowId: item.id,
                coordinator: swipeCoordinator,
                motion: motion
            )
        )
    }
}

func sideBranchCascadeDeleteWarning(sideBranchCount: Int, runningSideBranchCount: Int) -> String? {
    guard sideBranchCount > 0 else { return nil }
    let loc = AppUILanguage.westernDigitLocale
    if runningSideBranchCount > 0 {
        if sideBranchCount == 1 {
            return String(localized: "该会话下有 1 个正在运行的 /btw 旁路分支将被一并永久删除，且无法撤销。")
        }
        return String(localized: "该会话下有 \(sideBranchCount) 个 /btw 旁路分支（含 \(runningSideBranchCount) 个运行中）将被一并永久删除，且无法撤销。", locale: loc)
    }
    if sideBranchCount == 1 {
        return String(localized: "该会话下有 1 个 /btw 旁路分支将被一并永久删除，且无法撤销。")
    }
    return String(localized: "该会话下有 \(sideBranchCount) 个 /btw 旁路分支将被一并永久删除，且无法撤销。", locale: loc)
}

enum ConversationRowConfirmation: Equatable {
    case pin(ConversationItem)
    case archive(ConversationItem)
    case delete(ConversationItem, sideBranchCount: Int = 0, runningSideBranchCount: Int = 0)

    var item: ConversationItem {
        switch self {
        case .pin(let item), .archive(let item), .delete(let item, _, _):
            return item
        }
    }

    var targetId: String { item.id }

    var title: String {
        switch self {
        case .pin(let item):
            return item.isPinned
                ? String(localized: "确定取消置顶此会话吗？")
                : String(localized: "确定置顶此会话吗？\n置顶后该会话将固定显示在会话列表顶部。")
        case .archive(let item):
            return item.isArchived
                ? String(localized: "确定取消归档此会话吗？")
                : String(localized: "确定归档此会话吗？\n归档后该会话将移入「已归档」，随时可查看或恢复。")
        case .delete(let item, let sideBranchCount, let runningSideBranchCount):
            if item.isDraft {
                return String(localized: "确定删除此草稿会话吗？\n此操作将删除本地临时会话且无法撤销。")
            }
            if let warning = sideBranchCascadeDeleteWarning(
                sideBranchCount: sideBranchCount,
                runningSideBranchCount: runningSideBranchCount
            ) {
                return "\(String(localized: "确定删除此会话吗？"))\n\(warning)"
            }
            return String(localized: "确定删除此会话吗？\n此操作将永久删除会话记录且无法撤销。")
        }
    }

    static func == (lhs: Self, rhs: Self) -> Bool {
        switch (lhs, rhs) {
        case (.pin(let a), .pin(let b)):
            return a.id == b.id && a.isPinned == b.isPinned
        case (.archive(let a), .archive(let b)):
            return a.id == b.id && a.isArchived == b.isArchived
        case (.delete(let a, let aSide, let aRun), .delete(let b, let bSide, let bRun)):
            return a.id == b.id && a.isDraft == b.isDraft && aSide == bSide && aRun == bRun
        default:
            return false
        }
    }
}

/// 行级统一确认弹窗修饰器：
/// - 挂载在具体会话卡片 / 旁路子行上，确保 iOS 26/27 Liquid Glass 与 iPad 气泡精准锚定在被操作行旁（避免挂在 List 容器级时飘到顶部）；
/// - 将置顶 / 归档 / 删除三类确认收敛为单一 `.confirmationDialog`，未激活行不触发本地化字符串查找，兼顾列表滚动性能。
struct ConversationRowConfirmationDialogModifier: ViewModifier {
    let confirmation: ConversationRowConfirmation?
    let onDismiss: () -> Void
    let onTogglePin: (ConversationItem) -> Void
    let onToggleArchive: (ConversationItem) -> Void
    let onDelete: (ConversationItem) -> Void

    func body(content: Content) -> some View {
        content
            .confirmationDialog(
                confirmation?.title ?? "",
                isPresented: Binding(
                    get: { confirmation != nil },
                    set: { isPresented in
                        if !isPresented {
                            onDismiss()
                        }
                    }
                ),
                titleVisibility: .visible,
                presenting: confirmation
            ) { active in
                switch active {
                case .pin(let target):
                    Button(target.isPinned ? String(localized: "取消置顶") : String(localized: "置顶会话")) {
                        onDismiss()
                        onTogglePin(target)
                    }
                case .archive(let target):
                    Button(target.isArchived ? String(localized: "取消归档") : String(localized: "归档会话")) {
                        onDismiss()
                        onToggleArchive(target)
                    }
                case .delete(let target, _, _):
                    Button("删除", role: .destructive) {
                        onDismiss()
                        onDelete(target)
                    }
                }
                Button("取消", role: .cancel) {
                    onDismiss()
                }
            }
    }
}

typealias BranchAggregateStatus = ConversationListViewModel.BranchAggregateStatus


/// 隔离观察 WorkspaceDrawerController 的轻量毛玻璃抽屉宿主（对齐全局 Liquid Glass 暗色分层设计语言）：
/// - 抽屉拉出、滑动、收起过程中仅重绘本视图的 `.offset` 与遮罩透明度，`ConversationListView` 列表本体 0 次重绘；
/// - 打开时快照工作区列表，避免拖动过程中 120Hz 重复分组计算；
/// - 收起动画全程保持挂载直至完全归位后再释放。
struct WorkspaceQuickDrawerHostView: View {
    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.layoutDirection) private var layoutDirection
    @Bindable var controller: WorkspaceDrawerController
    let drawerWidth: CGFloat
    let isGroupedByWorkspace: Bool
    let loadSections: () -> [ConversationListViewModel.WorkspaceSection]
    let areAllCollapsed: ([ConversationListViewModel.WorkspaceSection]) -> Bool
    let aggregateStatus: ([ConversationListViewModel.BranchGroup]) -> (status: BranchAggregateStatus, unreadCount: Int, workingCount: Int)
    let onToggleAllCollapse: ([ConversationListViewModel.WorkspaceSection]) -> Void
    let onJumpToFolder: (ConversationListViewModel.WorkspaceSection) -> Void
    let onStartNewConversation: (ConversationListViewModel.WorkspaceSection) -> Void

    @State private var cachedSections: [ConversationListViewModel.WorkspaceSection] = []
    @State private var closeDragStartProgress: CGFloat? = nil
    @State private var isHorizontalClosingDrag: Bool? = nil

    private var drawerShape: UnevenRoundedRectangle {
        UnevenRoundedRectangle(
            topLeadingRadius: 0,
            bottomLeadingRadius: 0,
            bottomTrailingRadius: 26,
            topTrailingRadius: 26,
            style: .continuous
        )
    }

    var body: some View {
        Group {
            if controller.isMounted {
                let p = max(0, min(1, controller.progress))
                let isRTL = layoutDirection == .rightToLeft
                let slideOffset = (isRTL ? drawerWidth : -drawerWidth) * (1.0 - p)

                ZStack(alignment: .leading) {
                    Color.black
                        .opacity((colorScheme == .dark ? 0.48 : 0.28) * Double(p))
                        .ignoresSafeArea()
                        .contentShape(Rectangle())
                        .onTapGesture {
                            controller.close(animated: true)
                        }

                    WorkspaceDrawerPanelContent(
                        sections: cachedSections,
                        isGroupedByWorkspace: isGroupedByWorkspace,
                        allCollapsed: areAllCollapsed(cachedSections),
                        aggregateStatus: aggregateStatus,
                        onToggleAllCollapse: {
                            onToggleAllCollapse(cachedSections)
                            cachedSections = loadSections()
                        },
                        onClose: {
                            controller.close(animated: true)
                        },
                        onJumpToFolder: onJumpToFolder,
                        onStartNewConversation: onStartNewConversation
                    )
                    .frame(width: drawerWidth)
                    .frame(maxHeight: .infinity)
                    .background {
                        ZStack {
                            drawerShape
                                .fill(.ultraThinMaterial)
                            drawerShape
                                .fill(
                                    colorScheme == .dark
                                        ? Color(red: 0.08, green: 0.085, blue: 0.105).opacity(0.82)
                                        : Color(uiColor: .systemGroupedBackground).opacity(0.86)
                                )
                        }
                    }
                    .clipShape(drawerShape)
                    .overlay {
                        drawerShape
                            .strokeBorder(
                                colorScheme == .dark ? Color.white.opacity(0.11) : Color.black.opacity(0.08),
                                lineWidth: 0.8
                            )
                            .allowsHitTesting(false)
                    }
                    .shadow(color: Color.black.opacity(0.28 * Double(p)), radius: 22, x: isRTL ? -8 : 8, y: 0)
                    .offset(x: slideOffset)
                }
                .allowsHitTesting(controller.isPresented || controller.isDragging)
                .simultaneousGesture(
                    DragGesture(minimumDistance: 6)
                        .onChanged { value in
                            let closingDx = isRTL ? value.translation.width : -value.translation.width
                            if isHorizontalClosingDrag == nil {
                                let dx = abs(value.translation.width)
                                let dy = abs(value.translation.height)
                                if dx < 4 && dy < 4 { return }
                                isHorizontalClosingDrag = (dx > dy * 1.15 && closingDx > 0)
                                if isHorizontalClosingDrag == true {
                                    closeDragStartProgress = controller.progress
                                }
                            }
                            guard isHorizontalClosingDrag == true, let startP = closeDragStartProgress else { return }
                            let deltaP = -closingDx / max(drawerWidth, 1)
                            controller.updateDrag(progress: startP + deltaP)
                        }
                        .onEnded { value in
                            let wasClosing = isHorizontalClosingDrag == true
                            isHorizontalClosingDrag = nil
                            closeDragStartProgress = nil
                            guard wasClosing else { return }
                            let closing = max(0, isRTL ? value.translation.width : -value.translation.width)
                            let predictedClosing = max(0, isRTL ? value.predictedEndTranslation.width : -value.predictedEndTranslation.width)
                            let shouldClose = closing > drawerWidth * 0.20 || predictedClosing > drawerWidth * 0.36
                            controller.endDrag(shouldOpen: !shouldClose)
                        }
                )
            }
        }
        .onChange(of: controller.isMounted) { _, mounted in
            if mounted {
                cachedSections = loadSections()
            } else {
                cachedSections = []
                isHorizontalClosingDrag = nil
                closeDragStartProgress = nil
            }
        }
    }
}

struct WorkspaceDrawerPanelContent: View {
    @Environment(\.colorScheme) private var colorScheme
    let sections: [ConversationListViewModel.WorkspaceSection]
    let isGroupedByWorkspace: Bool
    let allCollapsed: Bool
    let aggregateStatus: ([ConversationListViewModel.BranchGroup]) -> (status: BranchAggregateStatus, unreadCount: Int, workingCount: Int)
    let onToggleAllCollapse: () -> Void
    let onClose: () -> Void
    let onJumpToFolder: (ConversationListViewModel.WorkspaceSection) -> Void
    let onStartNewConversation: (ConversationListViewModel.WorkspaceSection) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 6) {
                Text(sections.first?.groupBy.displayName ?? String(localized: "工作区"))
                    .font(.system(size: 18, weight: .bold))
                    .foregroundStyle(.primary)
                    .lineLimit(1)
                    .minimumScaleFactor(0.76)
                    .allowsTightening(true)

                let headerBadgeCount: Int = {
                    if sections.first?.groupBy == .project {
                        let projectsOnly = sections.filter { !$0.isPinnedSection }.count
                        return projectsOnly > 0 ? projectsOnly : sections.count
                    }
                    return sections.count
                }()
                Text("\(headerBadgeCount)")
                    .font(.system(size: 11.5, weight: .semibold).monospacedDigit())
                    .foregroundStyle(.secondary)
                    .padding(.horizontal, 7)
                    .padding(.vertical, 2)
                    .background(Color.primary.opacity(0.08), in: Capsule())
                    .fixedSize()

                Spacer(minLength: 4)

                if sections.count > 1 && isGroupedByWorkspace {
                    Button(action: onToggleAllCollapse) {
                        HStack(spacing: 4) {
                            Image(systemName: allCollapsed ? MgySymbol.expandAll : MgySymbol.collapseAll)
                                .font(.system(size: 9.5, weight: .bold))
                            Text(allCollapsed ? String(localized: "展开") : String(localized: "收起"))
                                .font(.system(size: 11.5, weight: .medium))
                                .lineLimit(1)
                                .minimumScaleFactor(0.80)
                                .allowsTightening(true)
                        }
                        .foregroundStyle(.secondary)
                        .padding(.horizontal, 8.5)
                        .padding(.vertical, 5)
                        .background(Color.primary.opacity(0.07), in: Capsule())
                    }
                    .buttonStyle(.plain)
                }

                Button(action: onClose) {
                    Image(systemName: "xmark")
                        .font(.system(size: 11.5, weight: .bold))
                        .foregroundStyle(.secondary)
                        .frame(width: 28, height: 28)
                        .background(Color.primary.opacity(0.08), in: Circle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel(String(localized: "关闭工作区抽屉"))
            }
            .padding(.horizontal, 16)
            .padding(.top, 16)
            .padding(.bottom, 12)

            ScrollView(.vertical, showsIndicators: false) {
                LazyVStack(spacing: 7) {
                    ForEach(sections) { section in
                        let agg = aggregateStatus(section.groups)
                        HStack(spacing: 8) {
                            Button {
                                onJumpToFolder(section)
                            } label: {
                                HStack(spacing: 10) {
                                    ZStack {
                                        RoundedRectangle(cornerRadius: 9, style: .continuous)
                                            .fill(
                                                (section.isPinned || section.isPinnedSection)
                                                    ? Color.orange.opacity(0.15)
                                                    : Color.primary.opacity(colorScheme == .dark ? 0.08 : 0.06)
                                            )
                                            .frame(width: 30, height: 30)
                                        Image(systemName: section.isPinnedSection ? "pin.fill" : (section.groupBy == .project ? (section.isPureChat ? "bubble.left.and.bubble.right.fill" : "folder.fill") : section.iconName))
                                            .font(.system(size: 12.5, weight: .semibold))
                                            .foregroundStyle((section.isPinned || section.isPinnedSection) ? Color.orange : Color.indigo)
                                    }

                                    VStack(alignment: .leading, spacing: 2) {
                                        HStack(spacing: 4) {
                                            if section.isPinned {
                                                Image(systemName: "pin.fill")
                                                    .font(.system(size: 9, weight: .bold))
                                                    .foregroundStyle(.orange)
                                            }
                                            Text(section.title)
                                                .font(.system(size: 14, weight: .semibold, design: workspaceDisplayFontDesign(for: section.title, preferDefault: section.isPinnedSection || section.isPureChat)))
                                                .foregroundStyle(.primary)
                                                .lineLimit(1)
                                            if section.isScheduledTask {
                                                Image(systemName: "alarm")
                                                    .font(.system(size: 10, weight: .semibold))
                                                    .foregroundStyle(.secondary)
                                            }
                                        }
                                        if let subtitle = section.subtitle, !subtitle.isEmpty {
                                            Text(subtitle)
                                                .font(.system(size: 10.5, design: .monospaced))
                                                .foregroundStyle(.secondary)
                                                .lineLimit(1)
                                                .truncationMode(.head)
                                        }
                                    }

                                    Spacer(minLength: 4)

                                    drawerStatusBadge(
                                        status: agg.status,
                                        unreadCount: agg.unreadCount,
                                        workingCount: agg.workingCount
                                    )

                                    Text("\(section.totalConversationCount)")
                                        .font(.system(size: 11, weight: .semibold).monospacedDigit())
                                        .foregroundStyle(.secondary)
                                        .padding(.horizontal, 6.5)
                                        .padding(.vertical, 2)
                                        .background(Color.primary.opacity(0.07), in: Capsule())
                                }
                                .padding(.vertical, 9)
                                .padding(.leading, 10)
                                .contentShape(Rectangle())
                            }
                            .buttonStyle(.plain)

                            if section.supportsProjectActions {
                                Button {
                                    onStartNewConversation(section)
                                } label: {
                                    Image(systemName: "plus")
                                        .font(.system(size: 11.5, weight: .bold))
                                        .foregroundStyle(.secondary)
                                        .frame(width: 27, height: 27)
                                        .background(Color.primary.opacity(0.07), in: Circle())
                                }
                                .buttonStyle(.plain)
                                .padding(.trailing, 9)
                                .accessibilityLabel(String(localized: "在 \(section.title) 新建会话"))
                            }
                        }
                        .background(
                            RoundedRectangle(cornerRadius: 14, style: .continuous)
                                .fill(
                                    Color.primary.opacity(
                                        section.isCollapsed
                                            ? (colorScheme == .dark ? 0.035 : 0.03)
                                            : (colorScheme == .dark ? 0.07 : 0.05)
                                    )
                                )
                        )
                        .overlay(
                            RoundedRectangle(cornerRadius: 14, style: .continuous)
                                .stroke(
                                    Color.primary.opacity(section.isCollapsed ? 0.04 : 0.08),
                                    lineWidth: 0.7
                                )
                        )
                    }
                }
                .padding(.horizontal, 12)
                .padding(.bottom, 16)
            }
        }
    }

    @ViewBuilder
    private func drawerStatusBadge(status: BranchAggregateStatus, unreadCount: Int, workingCount: Int) -> some View {
        switch status {
        case .action:
            Text(ConversationStatusBadgeStrings.actionShort)
                .font(.system(size: 10, weight: .bold))
                .foregroundColor(.blue)
                .padding(.horizontal, 6)
                .padding(.vertical, 2)
                .background(Color.blue.opacity(0.15), in: Capsule())
        case .error:
            Text(ConversationStatusBadgeStrings.error)
                .font(.system(size: 10, weight: .bold))
                .foregroundColor(.red)
                .padding(.horizontal, 6)
                .padding(.vertical, 2)
                .background(Color.red.opacity(0.15), in: Capsule())
        case .working:
            HStack(spacing: 3.5) {
                Circle()
                    .fill(Color.green)
                    .frame(width: 5.5, height: 5.5)
                if workingCount > 1 {
                    Text("\(workingCount)")
                        .font(.system(size: 10, weight: .semibold).monospacedDigit())
                        .foregroundColor(.green)
                }
            }
            .padding(.horizontal, workingCount > 1 ? 5.5 : 3)
            .padding(.vertical, 2)
            .background(Color.green.opacity(workingCount > 1 ? 0.14 : 0), in: Capsule())
        case .draft:
            Text(ConversationStatusBadgeStrings.draft)
                .font(.system(size: 9.5, weight: .bold))
                .foregroundColor(colorScheme == .dark ? .yellow : Color(red: 0.70, green: 0.43, blue: 0.0))
                .padding(.horizontal, 5.5)
                .padding(.vertical, 2)
                .background(colorScheme == .dark ? Color.yellow.opacity(0.15) : Color.orange.opacity(0.14), in: Capsule())
        case .unread:
            HStack(spacing: 4) {
                Circle()
                    .fill(Color.blue)
                    .frame(width: 6, height: 6)
                if unreadCount > 1 {
                    Text("\(unreadCount)")
                        .font(.system(size: 10.5, weight: .semibold).monospacedDigit())
                        .foregroundStyle(.blue)
                }
            }
            .padding(.horizontal, unreadCount > 1 ? 5.5 : 3)
            .padding(.vertical, 2)
            .background(Color.blue.opacity(unreadCount > 1 ? 0.12 : 0), in: Capsule())
        case .none:
            EmptyView()
        }
    }
}

/// 首页左上角「⚙」原生导航栏按钮：
/// - 轻点：打开设置页
/// - 长按（0.35s）：震动反馈，一键复制脱敏的现场诊断日志（含闪退堆栈、客户端与网关日志）。
struct ToolbarSettingsControl: View {
    let accessibilityLabel: String
    var tintColor: UIColor = .systemIndigo
    let onTap: () -> Void
    let onLongPress: () -> Void

    var body: some View {
        ToolbarIconActionControl(
            systemImage: "gearshape",
            symbolWeight: .medium,
            tintColor: tintColor,
            accessibilityLabel: accessibilityLabel,
            accessibilityHint: String(localized: "轻点打开设置，长按一键导出诊断报告 (.md)"),
            onTap: onTap,
            onLongPress: onLongPress
        )
    }
}

/// 首页右上角「+」原生导航栏按钮：
/// - 轻点：走原有新建会话逻辑（选工作区或跟随当前筛选）
/// - 长按（0.35s）：轻震反馈，直接跳过工作区选择弹窗，进入纯对话并默认唤起键盘。
struct ToolbarNewChatControl: View {
    let accessibilityLabel: String
    var tintColor: UIColor = .systemIndigo
    let onTap: () -> Void
    let onLongPress: () -> Void

    var body: some View {
        ToolbarIconActionControl(
            systemImage: "plus",
            symbolWeight: .semibold,
            tintColor: tintColor,
            accessibilityLabel: accessibilityLabel,
            accessibilityHint: String(localized: "轻点新建会话，长按直接发起独立对话"),
            onTap: onTap,
            onLongPress: onLongPress
        )
    }
}

/// 隔离大标题折叠与按压态：仅由工具栏中间 `CollapsedNavigationTitleView` 观察，
/// 避免列表上下滑过大标题折叠阈值时触发整个 `ConversationListView` / `List` 重绘。
@Observable
@MainActor
final class NavTitleCollapseState {
    var isCollapsed: Bool = false
    var isPressed: Bool = false
}

struct CollapsedNavigationTitleView: View {
    let navTitleState: NavTitleCollapseState
    let isMultiHost: Bool
    let titleText: String
    let hasPendingAction: Bool
    let gatewayPickerState: GatewaySlidePickerState
    let onTap: (CGRect, CGSize) -> Void
    let canBeginLongPress: () -> Bool
    let onLongPressBegan: (CGRect, CGSize) -> Void
    let onLongPressChanged: (CGPoint) -> Void
    let onLongPressEnded: () -> Void
    let onLongPressCancelled: () -> Void
    let canHorizontalSwipe: () -> Bool
    let onHorizontalSwipe: (Int) -> Void

    var body: some View {
        let isCollapsed = navTitleState.isCollapsed
        let isPressed = navTitleState.isPressed
        HStack(spacing: 4) {
            Text(titleText)
                .font(.system(size: isMultiHost ? 16.5 : 17, weight: .semibold))
                .foregroundColor(.primary)
                .lineLimit(1)
                .truncationMode(.tail)
            if isMultiHost {
                Image(systemName: "chevron.down")
                    .font(.system(size: 10.5, weight: .bold))
                    .foregroundColor(.secondary)
                    .rotationEffect(.degrees(gatewayPickerState.isPresented ? 180 : 0))
                    .animation(.spring(response: 0.25, dampingFraction: 0.82), value: gatewayPickerState.isPresented)
                    .fixedSize()
                if hasPendingAction {
                    Circle()
                        .fill(Color.orange)
                        .frame(width: 5.5, height: 5.5)
                        .fixedSize()
                }
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 8)
        .frame(minWidth: 108, minHeight: 36)
        .contentShape(Rectangle())
        .opacity(isCollapsed ? ((isMultiHost && isPressed) ? 0.55 : 1) : 0)
        .offset(y: isCollapsed ? 0 : 4)
        .animation(.easeOut(duration: 0.16), value: isCollapsed)
        .animation(.easeOut(duration: 0.10), value: isPressed)
        .overlay {
            CollapsedHostTitleGestureOverlay(
                isEnabled: isCollapsed,
                onPressChanged: { pressed in
                    let effective = pressed && isMultiHost
                    if navTitleState.isPressed != effective {
                        navTitleState.isPressed = effective
                    }
                },
                onTap: onTap,
                canBeginLongPress: canBeginLongPress,
                onLongPressBegan: onLongPressBegan,
                onLongPressChanged: onLongPressChanged,
                onLongPressEnded: onLongPressEnded,
                onLongPressCancelled: onLongPressCancelled,
                canHorizontalSwipe: canHorizontalSwipe,
                onHorizontalSwipe: onHorizontalSwipe
            )
        }
        .allowsHitTesting(isCollapsed)
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(isMultiHost ? .isButton : .isHeader)
        .accessibilityHidden(!isCollapsed)
        .accessibilityLabel(
            isMultiHost
                ? (hasPendingAction
                    ? String(localized: "当前主机 \(titleText)，其他主机有待审批")
                    : String(localized: "当前主机 \(titleText)"))
                : "Multigravity"
        )
        .accessibilityHint(
            isMultiHost
                ? String(localized: "轻点展开主机切换面板，左右轻扫快速切换主机")
                : ""
        )
    }
}

struct OptionalGlobalRectReporter: ViewModifier {
    let isEnabled: Bool
    let onChange: (CGRect) -> Void

    func body(content: Content) -> some View {
        content.background {
            if isEnabled {
                Color.clear
                    .allowsHitTesting(false)
                    .onGeometryChange(for: CGRect.self) { proxy in
                        let r = proxy.frame(in: .global)
                        return CGRect(
                            x: r.origin.x.rounded(),
                            y: r.origin.y.rounded(),
                            width: r.size.width.rounded(),
                            height: r.size.height.rounded()
                        )
                    } action: { newRect in
                        onChange(newRect)
                    }
            }
        }
    }
}

enum RecentlyReturnedCardStyle {
    static func surfaceOverlay(for colorScheme: ColorScheme) -> Color {
        colorScheme == .dark
            ? Color.white.opacity(0.075)
            : Color.black.opacity(0.06)
    }

    static func borderColor(for colorScheme: ColorScheme) -> Color {
        colorScheme == .dark
            ? Color.white.opacity(0.16)
            : Color.black.opacity(0.13)
    }
}

struct RecentlyReturnedCardBorder: ViewModifier {
    @Environment(\.colorScheme) private var colorScheme
    let isActive: Bool
    let cornerRadius: CGFloat

    func body(content: Content) -> some View {
        content.overlay {
            if isActive {
                RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
                    .strokeBorder(RecentlyReturnedCardStyle.borderColor(for: colorScheme), lineWidth: 0.75)
                    .allowsHitTesting(false)
            }
        }
    }
}

struct MoveConversationToProjectSheet: View {
    @Environment(\.dismiss) private var dismiss
    let conversation: ConversationItem
    let onSelectProjectId: (String) -> Void

    @State private var projects: [ProjectItem] = ProjectCacheManager.shared.loadProjects()
    @State private var isLoading: Bool = false

    private var currentProjectId: String {
        (conversation.projectID ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private var selectableProjects: [ProjectItem] {
        projects.filter { project in
            let rid = (project.rawId ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            return !rid.isEmpty && rid != "outside-of-project" && !project.archived
        }
    }

    var body: some View {
        NavigationStack {
            List {
                if !currentProjectId.isEmpty && currentProjectId != "outside-of-project" {
                    Section {
                        Button {
                            onSelectProjectId("outside-of-project")
                            dismiss()
                        } label: {
                            HStack(spacing: 12) {
                                Image(systemName: "bubble.left.and.bubble.right")
                                    .foregroundStyle(.secondary)
                                    .frame(width: 22)
                                VStack(alignment: .leading, spacing: 2) {
                                    Text(String(localized: "移出项目"))
                                        .font(.system(size: 15, weight: .medium))
                                        .foregroundStyle(.primary)
                                    Text(String(localized: "转为不关联项目的独立对话"))
                                        .font(.system(size: 12))
                                        .foregroundStyle(.secondary)
                                }
                                Spacer()
                            }
                        }
                        .buttonStyle(.plain)
                    }
                }

                Section {
                    if isLoading && selectableProjects.isEmpty {
                        HStack(spacing: 10) {
                            ProgressView()
                                .controlSize(.small)
                            Text(String(localized: "正在加载项目列表..."))
                                .font(.system(size: 14))
                                .foregroundStyle(.secondary)
                        }
                        .frame(maxWidth: .infinity, alignment: .center)
                        .padding(.vertical, 16)
                    } else if selectableProjects.isEmpty {
                        Text(String(localized: "暂无可移入的项目"))
                            .font(.system(size: 14))
                            .foregroundStyle(.secondary)
                            .frame(maxWidth: .infinity, alignment: .center)
                            .padding(.vertical, 16)
                    } else {
                        ForEach(selectableProjects) { project in
                            let pid = (project.rawId ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                            let isCurrent = !currentProjectId.isEmpty && currentProjectId == pid
                            Button {
                                guard !isCurrent else {
                                    dismiss()
                                    return
                                }
                                onSelectProjectId(pid)
                                dismiss()
                            } label: {
                                HStack(spacing: 12) {
                                    Image(systemName: project.isCloud ? "cloud" : "folder")
                                        .foregroundStyle(isCurrent ? Color.accentColor : Color.secondary)
                                        .frame(width: 22)
                                    VStack(alignment: .leading, spacing: 2) {
                                        Text(project.displayName)
                                            .font(.system(size: 15, weight: isCurrent ? .semibold : .medium))
                                            .foregroundStyle(.primary)
                                            .lineLimit(1)
                                        if !project.path.isEmpty {
                                            Text(project.path)
                                                .font(.system(size: 12))
                                                .foregroundStyle(.secondary)
                                                .lineLimit(1)
                                                .truncationMode(.middle)
                                        }
                                    }
                                    Spacer(minLength: 8)
                                    if isCurrent {
                                        Image(systemName: "checkmark")
                                            .font(.system(size: 13, weight: .semibold))
                                            .foregroundStyle(Color.accentColor)
                                    }
                                }
                            }
                            .buttonStyle(.plain)
                        }
                    }
                } header: {
                    Text(String(localized: "选择目标项目"))
                }
            }
            .listStyle(.insetGrouped)
            .navigationTitle(String(localized: "移至项目"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button(String(localized: "取消")) {
                        dismiss()
                    }
                }
            }
            .task {
                isLoading = true
                defer { isLoading = false }
                if let url = AppSettings.shared.gatewayURL,
                   let fetched = try? await APIClient.shared.fetchProjects(baseURL: url) {
                    projects = fetched
                    ProjectCacheManager.shared.saveProjects(fetched)
                }
            }
        }
    }
}

// MARK: - Floating Quick New Chat Button & Slide-Up Workspace Picker

enum QuickNewChatPickerAction: Equatable {
    case project(ProjectItem)
    case pureChat
    case openAllPicker
}

struct QuickNewChatPickerOption: Identifiable, Equatable {
    let id: String
    let title: String
    let subtitle: String?
    let iconName: String
    let accentColor: Color
    let isDefault: Bool
    let isGroupStart: Bool
    let action: QuickNewChatPickerAction
}

@MainActor
@Observable
final class QuickNewChatSlidePickerState {
    var isPresented: Bool = false
    var isInteractiveTapMode: Bool = false
    var preferCenteredAnchor: Bool = false
    var anchorRect: CGRect = .zero
    var columnRect: CGRect = .zero
    var containerSize: CGSize = .zero
    var topSafeArea: CGFloat = 0
    var bottomSafeArea: CGFloat = 0
    var options: [QuickNewChatPickerOption] = []
    var hoveredIndex: Int? = nil
    var hasEnteredMenu: Bool = false

    private let selectionHaptic = UISelectionFeedbackGenerator()

    enum Layout {
        static let rowHeight: CGFloat = 38
        static let rowSpacing: CGFloat = 3
        static let cardPadding: CGFloat = 6
        static let cardMinWidth: CGFloat = 228
        static let cardMaxWidth: CGFloat = 296
        static let gapBetweenButtonAndMenu: CGFloat = 10
        static let horizontalMargin: CGFloat = 14
        static let topSafeMargin: CGFloat = 16
        static let bottomSafeMargin: CGFloat = 24
    }

    func open(options: [QuickNewChatPickerOption]) {
        guard !options.isEmpty else { return }
        self.options = options
        self.hoveredIndex = nil
        self.hasEnteredMenu = false
        self.isInteractiveTapMode = false
        self.selectionHaptic.prepare()
        withAnimation(.spring(response: 0.22, dampingFraction: 0.85)) {
            self.isPresented = true
        }
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
    }

    func dismiss() {
        withAnimation(.easeOut(duration: 0.14)) {
            isPresented = false
        }
        isInteractiveTapMode = false
        hoveredIndex = nil
        hasEnteredMenu = false
    }

    private var effectiveHorizontalBounds: (minX: CGFloat, maxX: CGFloat, width: CGFloat) {
        if columnRect.width > 120 {
            return (columnRect.minX, columnRect.maxX, columnRect.width)
        }
        let width = containerSize.width > 0 ? containerSize.width : 390
        return (0, width, width)
    }

    private var effectiveVerticalBounds: (topLimit: CGFloat, bottomLimit: CGFloat) {
        let topLimit = max(Layout.topSafeMargin, topSafeArea + 12)
        let fullHeight = max(containerSize.height, columnRect.maxY)
        let bottomLimit = fullHeight > 0
            ? max(topLimit + 120, fullHeight - max(Layout.bottomSafeMargin, bottomSafeArea + 16))
            : 800
        return (topLimit, bottomLimit)
    }

    var cardSize: CGSize {
        let count = max(options.count, 1)
        let height = CGFloat(count) * Layout.rowHeight
            + CGFloat(max(0, count - 1)) * Layout.rowSpacing
            + Layout.cardPadding * 2
        let colWidth = effectiveHorizontalBounds.width
        let maxRoom = colWidth > 0
            ? max(190, colWidth - Layout.horizontalMargin * 2)
            : Layout.cardMaxWidth
        let upperWidth = min(Layout.cardMaxWidth, maxRoom)
        let preferredWidth = colWidth > 0 ? colWidth * 0.68 : Layout.cardMinWidth
        let width = min(upperWidth, max(min(Layout.cardMinWidth, upperWidth), preferredWidth))
        return CGSize(width: width, height: height)
    }

    var isAnchoredOnLeft: Bool {
        let h = effectiveHorizontalBounds
        return h.width > 0 && anchorRect.midX < (h.minX + h.width / 2)
    }

    var cardRect: CGRect {
        let size = cardSize
        let onLeft = isAnchoredOnLeft
        let h = effectiveHorizontalBounds
        let v = effectiveVerticalBounds
        let minAllowedX = h.minX + Layout.horizontalMargin
        let maxLeftX = max(minAllowedX, h.maxX - size.width - Layout.horizontalMargin)
        let alignedX: CGFloat = preferCenteredAnchor
            ? (anchorRect.midX - size.width / 2)
            : (onLeft ? anchorRect.minX : (anchorRect.maxX - size.width))
        let clampedAlignedX = min(max(minAllowedX, alignedX), maxLeftX)

        // 优先展开在按钮正上方（按住上滑直觉最强）
        let aboveMinY = anchorRect.minY - Layout.gapBetweenButtonAndMenu - size.height
        if aboveMinY >= v.topLimit {
            return CGRect(x: clampedAlignedX, y: aboveMinY, width: size.width, height: size.height)
        }

        // 若按钮偏靠顶部导致上方放不下，优先展开在按钮内侧垂直居中
        let sideX = onLeft
            ? (anchorRect.maxX + Layout.gapBetweenButtonAndMenu)
            : (anchorRect.minX - Layout.gapBetweenButtonAndMenu - size.width)
        let canPlaceBeside = onLeft
            ? (sideX + size.width <= h.maxX - Layout.horizontalMargin)
            : (sideX >= minAllowedX)

        if canPlaceBeside {
            let rawCenterY = anchorRect.midY - size.height / 2
            let maxMinY = max(v.topLimit, v.bottomLimit - size.height)
            let minY = min(max(v.topLimit, rawCenterY), maxMinY)
            return CGRect(x: sideX, y: minY, width: size.width, height: size.height)
        }

        // 兜底：若下方放得下则展开在按钮下方，否则 clamp 到顶部安全区
        let belowMinY = anchorRect.maxY + Layout.gapBetweenButtonAndMenu
        if belowMinY + size.height <= v.bottomLimit {
            return CGRect(x: clampedAlignedX, y: belowMinY, width: size.width, height: size.height)
        }
        let minY = max(v.topLimit, aboveMinY)
        return CGRect(x: clampedAlignedX, y: minY, width: size.width, height: size.height)
    }

    func updateDrag(at point: CGPoint) {
        guard isPresented, !options.isEmpty else { return }
        let rect = cardRect
        let hitRect = CGRect(
            x: rect.minX - 28,
            y: rect.minY - 24,
            width: rect.width + 56,
            height: rect.height + 34
        )
        if hitRect.contains(point) {
            hasEnteredMenu = true
            let localY = point.y - (rect.minY + Layout.cardPadding)
            let step = Layout.rowHeight + Layout.rowSpacing
            let idx = min(max(0, Int(floor(localY / step))), options.count - 1)
            if hoveredIndex != idx {
                hoveredIndex = idx
                selectionHaptic.selectionChanged()
                selectionHaptic.prepare()
            }
            return
        }
        if hoveredIndex != nil {
            hoveredIndex = nil
        }
    }

    func endDrag(onSelect: (QuickNewChatPickerOption) -> Void) {
        guard isPresented else { return }
        if let idx = hoveredIndex, options.indices.contains(idx) {
            let chosen = options[idx]
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            dismiss()
            onSelect(chosen)
            return
        }
        if !hasEnteredMenu {
            isInteractiveTapMode = true
        } else {
            dismiss()
        }
    }
}

struct QuickNewChatSlidePickerOverlay: View {
    @Environment(\.layoutDirection) private var layoutDirection
    @Environment(\.colorScheme) private var colorScheme
    @Bindable var state: QuickNewChatSlidePickerState
    let onSelect: (QuickNewChatPickerOption) -> Void

    var body: some View {
        if state.isPresented {
            ZStack(alignment: .topLeading) {
                Color.clear
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .background(
                        Color.black.opacity(state.isInteractiveTapMode ? 0.08 : 0.03)
                            .ignoresSafeArea()
                    )
                    .contentShape(Rectangle())
                    .onTapGesture {
                        state.dismiss()
                    }

                let rect = state.cardRect
                menuCard(size: rect.size)
                    .allowsHitTesting(state.isInteractiveTapMode)
                    .environment(\.layoutDirection, layoutDirection)
                    .position(x: rect.midX, y: rect.midY)
                    .transition(
                        .asymmetric(
                            insertion: .opacity.combined(
                                with: .scale(
                                    scale: 0.94,
                                    anchor: state.preferCenteredAnchor ? .bottom : (state.isAnchoredOnLeft ? .bottomLeading : .bottomTrailing)
                                )
                            ),
                            removal: .opacity
                        )
                    )
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
            .ignoresSafeArea()
            .environment(\.layoutDirection, .leftToRight)
            .zIndex(520)
        }
    }

    @ViewBuilder
    private func menuCard(size: CGSize) -> some View {
        VStack(alignment: .leading, spacing: QuickNewChatSlidePickerState.Layout.rowSpacing) {
            ForEach(Array(state.options.enumerated()), id: \.element.id) { index, option in
                let isHovered = state.hoveredIndex == index
                let rowColor = option.accentColor

                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    state.dismiss()
                    onSelect(option)
                } label: {
                    HStack(spacing: 9) {
                        ZStack {
                            RoundedRectangle(cornerRadius: 7, style: .continuous)
                                .fill(rowColor.opacity(colorScheme == .dark ? 0.22 : 0.14))
                                .frame(width: 24, height: 24)
                            Image(systemName: option.iconName)
                                .font(.system(size: 12.5, weight: .semibold))
                                .foregroundStyle(rowColor)
                        }

                        Text(option.title)
                            .font(.system(size: 13.5, weight: (isHovered || option.isDefault) ? .semibold : .medium))
                            .foregroundStyle(Color.primary)
                            .lineLimit(1)
                            .truncationMode(.tail)

                        Spacer(minLength: 4)

                        if let subtitle = option.subtitle, !subtitle.isEmpty {
                            Text(subtitle)
                                .font(.system(size: 10.5, weight: .semibold))
                                .foregroundStyle(option.isDefault ? rowColor : Color.secondary)
                                .padding(.horizontal, 6)
                                .padding(.vertical, 2)
                                .background(
                                    (option.isDefault ? rowColor.opacity(0.14) : Color.primary.opacity(0.06)),
                                    in: Capsule()
                                )
                                .fixedSize()
                        }
                    }
                    .padding(.horizontal, 10)
                    .frame(maxWidth: .infinity)
                    .frame(height: QuickNewChatSlidePickerState.Layout.rowHeight)
                    .background(rowBackground(color: rowColor, isHovered: isHovered, isDefault: option.isDefault))
                    .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: 9, style: .continuous)
                            .stroke(
                                rowBorderColor(color: rowColor, isHovered: isHovered, isDefault: option.isDefault),
                                lineWidth: isHovered ? 1.25 : 0.9
                            )
                    )
                    .contentShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
                }
                .contentShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
                .buttonStyle(.plain)
                .overlay(alignment: .top) {
                    if option.isGroupStart {
                        Rectangle()
                            .fill(Color.primary.opacity(0.09))
                            .frame(height: 0.75)
                            .padding(.horizontal, 6)
                            .offset(y: -(QuickNewChatSlidePickerState.Layout.rowSpacing / 2))
                    }
                }
            }
        }
        .padding(QuickNewChatSlidePickerState.Layout.cardPadding)
        .frame(width: size.width, height: size.height)
        .background(
            ZStack {
                if colorScheme == .dark {
                    Rectangle().fill(.ultraThinMaterial)
                    Color(uiColor: .systemBackground).opacity(0.76)
                } else {
                    Color(uiColor: .systemBackground)
                }
            }
        )
        .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .stroke(Color.primary.opacity(colorScheme == .dark ? 0.16 : 0.10), lineWidth: 1)
        )
        .shadow(color: Color.black.opacity(colorScheme == .dark ? 0.28 : 0.14), radius: 16, x: 0, y: 8)
    }

    private func rowBackground(color: Color, isHovered: Bool, isDefault: Bool) -> Color {
        if isHovered {
            return color.opacity(colorScheme == .dark ? 0.24 : 0.16)
        }
        if isDefault {
            return color.opacity(colorScheme == .dark ? 0.11 : 0.08)
        }
        return Color.clear
    }

    private func rowBorderColor(color: Color, isHovered: Bool, isDefault: Bool) -> Color {
        if isHovered {
            return color.opacity(0.55)
        }
        if isDefault {
            return color.opacity(0.24)
        }
        return Color.clear
    }
}

struct FloatingQuickNewChatButton: View {
    @Environment(\.colorScheme) private var colorScheme
    @Bindable var pickerState: QuickNewChatSlidePickerState
    let usesSplitLayout: Bool
    @Binding var verticalRatio: Double
    @Binding var onLeadingEdge: Bool
    let accessibilityTargetName: String
    let buildOptions: () -> [QuickNewChatPickerOption]
    let onTap: () -> Void
    let onSelectOption: (QuickNewChatPickerOption) -> Void

    @State private var isPressing: Bool = false
    @State private var isDragging: Bool = false
    @State private var dragTranslation: CGSize = .zero

    private let buttonDiameter: CGFloat = 50
    private let edgeMargin: CGFloat = 14

    private var bottomSafeAvoidance: CGFloat {
        if #available(iOS 26.0, *) {
            return 96
        }
        return usesSplitLayout ? 96 : 68
    }

    private func clampedCenter(in size: CGSize, baseX: CGFloat, baseY: CGFloat, delta: CGSize) -> CGPoint {
        let half = buttonDiameter / 2
        let minX = edgeMargin + half
        let maxX = max(minX, size.width - edgeMargin - half)
        let minY = max(72, half + 24)
        let maxY = max(minY, size.height - bottomSafeAvoidance - half)
        let x = min(max(baseX + delta.width, minX), maxX)
        let y = min(max(baseY + delta.height, minY), maxY)
        return CGPoint(x: x, y: y)
    }

    var body: some View {
        GeometryReader { proxy in
            let size = proxy.size
            let half = buttonDiameter / 2
            let restingX = onLeadingEdge
                ? (edgeMargin + half)
                : max(edgeMargin + half, size.width - edgeMargin - half)
            let rawRestingY = size.height * verticalRatio
            let restingPoint = clampedCenter(in: size, baseX: restingX, baseY: rawRestingY, delta: .zero)
            let livePoint = clampedCenter(in: size, baseX: restingPoint.x, baseY: restingPoint.y, delta: dragTranslation)

            buttonCore(containerSize: size, restingPoint: restingPoint)
                .position(x: livePoint.x, y: livePoint.y)
        }
        .onGeometryChange(for: CGRect.self) { proxy in
            let r = proxy.frame(in: .named("homeListRoot"))
            return CGRect(
                x: r.origin.x.rounded(),
                y: r.origin.y.rounded(),
                width: r.size.width.rounded(),
                height: r.size.height.rounded()
            )
        } action: { newColumnRect in
            guard pickerState.columnRect != newColumnRect else { return }
            DispatchQueue.main.async {
                if pickerState.columnRect != newColumnRect {
                    pickerState.columnRect = newColumnRect
                }
            }
        }
        .environment(\.layoutDirection, .leftToRight)
    }

    @ViewBuilder
    private func buttonCore(containerSize: CGSize, restingPoint: CGPoint) -> some View {
        ZStack {
            if #available(iOS 26.0, *) {
                Image(systemName: "plus")
                    .font(.system(size: 20, weight: .semibold))
                    .foregroundStyle(Color.indigo)
                    .frame(width: buttonDiameter, height: buttonDiameter)
                    .glassEffect(.regular.tint(.indigo.opacity(colorScheme == .dark ? 0.22 : 0.14)).interactive(), in: .circle)
            } else {
                Image(systemName: "plus")
                    .font(.system(size: 20, weight: .semibold))
                    .foregroundStyle(Color.indigo)
                    .frame(width: buttonDiameter, height: buttonDiameter)
                    .background {
                        if colorScheme == .dark {
                            ZStack {
                                Circle().fill(.regularMaterial)
                                Circle().fill(Color.indigo.opacity(0.18))
                            }
                        } else {
                            Circle().fill(Color(uiColor: .systemBackground))
                        }
                    }
                    .overlay {
                        Circle()
                            .strokeBorder(Color.indigo.opacity(colorScheme == .dark ? 0.36 : 0.24), lineWidth: 1)
                    }
                    .shadow(color: Color.black.opacity(colorScheme == .dark ? 0.30 : 0.14), radius: 12, x: 0, y: 5)
            }
        }
        .scaleEffect(isDragging ? 1.06 : (isPressing ? 0.92 : 1.0))
        .animation(.spring(response: 0.20, dampingFraction: 0.78), value: isPressing)
        .animation(.spring(response: 0.22, dampingFraction: 0.80), value: isDragging)
        .contentShape(Circle())
        .onGeometryChange(for: CGRect.self) { proxy in
            let r = proxy.frame(in: .named("homeListRoot"))
            return CGRect(
                x: r.origin.x.rounded(),
                y: r.origin.y.rounded(),
                width: r.size.width.rounded(),
                height: r.size.height.rounded()
            )
        } action: { newRect in
            guard pickerState.anchorRect != newRect else { return }
            DispatchQueue.main.async {
                if pickerState.anchorRect != newRect {
                    pickerState.anchorRect = newRect
                }
            }
        }
        .overlay {
            ChipLongPressSlideGestureOverlay(
                isLongPressEnabled: true,
                isPanEnabled: true,
                minimumPressDuration: 0.25,
                anchorRectProvider: { pickerState.anchorRect },
                onPressingChanged: { pressing in
                    isPressing = pressing
                },
                onTap: {
                    if pickerState.isPresented {
                        pickerState.dismiss()
                    } else {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        onTap()
                    }
                },
                onLongPressBegan: { point in
                    if !pickerState.isPresented {
                        pickerState.open(options: buildOptions())
                    }
                    pickerState.updateDrag(at: point)
                },
                onLongPressChanged: { point in
                    pickerState.updateDrag(at: point)
                },
                onLongPressEnded: {
                    pickerState.endDrag(onSelect: onSelectOption)
                },
                onLongPressCancelled: {
                    pickerState.dismiss()
                },
                onPanBegan: {
                    if pickerState.isPresented {
                        pickerState.dismiss()
                    }
                    isDragging = true
                },
                onPanChanged: { translation in
                    dragTranslation = translation
                },
                onPanEnded: { translation in
                    let finalPoint = clampedCenter(
                        in: containerSize,
                        baseX: restingPoint.x,
                        baseY: restingPoint.y,
                        delta: translation
                    )
                    let snapLeading = containerSize.width > 0 && finalPoint.x < containerSize.width / 2
                    let nextRatio = containerSize.height > 0
                        ? Double(finalPoint.y / containerSize.height)
                        : verticalRatio
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    withAnimation(.spring(response: 0.30, dampingFraction: 0.80)) {
                        onLeadingEdge = snapLeading
                        verticalRatio = nextRatio
                        dragTranslation = .zero
                        isDragging = false
                    }
                },
                onPanCancelled: {
                    withAnimation(.spring(response: 0.25, dampingFraction: 0.82)) {
                        dragTranslation = .zero
                        isDragging = false
                    }
                }
            )
        }
        .accessibilityAddTraits(.isButton)
        .accessibilityLabel(String(localized: "快捷新建会话（默认：\(accessibilityTargetName)）"))
        .accessibilityHint(String(localized: "轻点在默认工作区新建会话，按住不动滑选其他工作区，直接拖动可调整悬浮位置"))
        .accessibilityAction {
            onTap()
        }
    }
}
