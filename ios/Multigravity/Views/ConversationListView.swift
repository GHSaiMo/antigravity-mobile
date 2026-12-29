import AVFoundation
import Observation
import QuartzCore
import SwiftUI


public struct ConversationListView: View {
    @Environment(\.scenePhase) var scenePhase
    @Environment(\.horizontalSizeClass) var horizontalSizeClass
    @Environment(\.colorScheme) var colorScheme
    /// Wide screens (iPad / unfolded iPhone Duo landscape): whether the conversation list column is shown next to the chat.
    @State var showSidebar = true
    @FocusState var isSplitSearchFocused: Bool
    @State var isCompactSearchPresented: Bool = false
    @State var pendingSplitSearchFocus: Bool = false
    @State var splitSearchFocusTask: Task<Void, Never>? = nil
    @State var branchSwipeCoordinator = BranchChildSwipeCoordinator()
    @State var layoutGeometry = AdaptiveLayoutGeometry()
    @State var chatSessionStore = ChatSessionStore.shared
    @State var settings = AppSettings.shared
    @State var viewModel = ConversationListViewModel()
    @State var showSettings = false
    @State var settingsInitialDestination: SettingsInitialDestination? = nil
    @State var desktopWorkbenchTargetCascadeID: String? = nil
    @State var gatewaySwitchRefreshTask: Task<Void, Never>? = nil
    @State var pendingControlDeepLinkTask: Task<Void, Never>? = nil
    @State var versionGuard = GatewayVersionGuard.shared
    @State var conversationDragState = ConversationOrderDragState()
    enum AddHostSheetDismissAction {
        case scan
        case manual
    }

    @State var showQRScanner = false
    @State var showManualInput = false
    @State var showAddHostOnboardingSheet = false
    @State var pendingAddHostSheetAction: AddHostSheetDismissAction? = nil
    @State var showDemoDesktopSetupSheet = false
    @State var showExitDemoAlert = false
    @State var showNewConversation = false
    @State var pendingCreatedConversation: ConversationItem? = nil
    @State var pendingChatLaunchActions: [String: HomeScreenQuickAction.ChatLaunchAction] = [:]
    @State var showQuickActionUnpairedAlert = false
    @State var showAccountQuota = false
    @State var accountQuotaInitialTab = 0
    @State var showBackgroundTasksSheet = false
    @State var showArchivedModalSheet = false
    @State var showDuoNotificationCenter = false
    @State var duoNotificationInitialFilter: DuoNotificationFilter = .all
    @State var duoNotificationInitialHostGatewayId: String? = nil
    @State var duoNotificationInitialHostLabel: String? = nil
    @State var duoNotificationPresentationToken: UUID = UUID()
    @State var showSyncWarningTroubleshootSheet = false
    @State var syncWarningTroubleshootError: String? = nil
    @State var pendingOpenSettingsAfterSyncTroubleshoot = false
    @State var navigationPath: [ConversationItem] = []
    @State var shareInbox = ShareInbox.shared
    @State var pendingShareItem: ConversationItem? = nil
    
    @State var pendingRowConfirmation: ConversationRowConfirmation? = nil
    @State var pendingRowConfirmationTask: Task<Void, Never>? = nil
    @State var conversationToRename: ConversationItem?
    @State var renameText = ""
    @State var showRenameAlert = false
    @State var conversationToMoveProject: ConversationItem?
    @State var pendingArchiveProjectId: String?
    @State var pendingArchiveProjectName: String = ""
    @State var showArchiveProjectAlert = false
    @State var draftsVersion: Int = 0
    let audioRecorder = AudioRecorderManager.shared
    @State var pendingPairing: PairingInfo?
    @State var showPairingConfirm = false
    @State var pairingErrorMessage: String?
    @State var isPairingInProgress = false
    @State var pendingPairingPromptTask: Task<Void, Never>? = nil
    
    @State var easterEggTapCount: Int = 0
    @State var lastEasterEggTapTime: Date = .distantPast
    @State var showEasterEgg = false
    @State var firstCardPeekState = FirstCardPeekState()
    @State var firstCardWorkspaceIconRect: CGRect = .zero
    @State var homeOverlayGlobalOrigin: CGPoint = .zero
    @State var hasMeasuredHomeOverlayOrigin: Bool = false
    @State var showWorkspaceFilterTip: Bool = false
    @State var homeTipTask: Task<Void, Never>? = nil

    @State var gatewayPickerState = GatewaySlidePickerState()
    @State var quickNewChatPickerState = QuickNewChatSlidePickerState()
    @State var gatewayStore = GatewayProfileStore.shared
    @State var gatewaySwitcher = GatewaySwitcher.shared
    @State var navTitleState = NavTitleCollapseState()
    @State var scrollToTopToken: Int = 0
    @State var scrollToTopAnimatedToken: Int = 0
    @State var scrollToBottomToken: Int = 0
    @State var listEdgeJumpState = ListEdgeJumpState()
    @State var workbenchChromePinState = WorkbenchChromePinState()
    @State var gatewayToRename: GatewayProfile? = nil
    @State var gatewayRenameText = ""
    @State var showGatewayRenameAlert = false
    @State var gatewayToRemove: GatewayProfile? = nil
    @State var showGatewayRemoveAlert = false
    @State var pendingAddGatewayAfterSettings = false
    @State var copyToastMessage: String? = nil
    @State var copyToastIsWarning: Bool = false
    @State var copyToastTask: Task<Void, Never>? = nil
    @State var isExportingDiagnosticLogs: Bool = false
    @State var workspaceDrawer = WorkspaceDrawerController()
    @State var pendingFolderScrollTargetID: String? = nil
    @State var pendingFolderScrollAnchor: UnitPoint = .top
    @State var highlightedFolderID: String? = nil
    @State var overflowCollapseBarState = OverflowCollapseBarState()
    @State var reorderVisualSyncToken: Int = 0
    @State var lastReturnedConversationID: String? = nil
    @State var suppressNextReturnedHighlight: Bool = false
    @State var rootGeometryCoalescer = RootGeometryCoalescer()
    @State var lifecycleCoalescer = NextFrameCoalescer(minInterval: 0.05)
    @State var searchChangeCoalescer = NextFrameCoalescer()
    @State var navPathCoalescer = NextFrameCoalescer()
    @State var chatDisappearCoalescer = NextFrameCoalescer()
    @State var tooltipAnchorCoalescer = NextFrameCoalescer()
    
    public init() {
        _ = SwipeActionAdjuster.activateOnce
    }

    func showCopyToast(_ message: String, isWarning: Bool = false, durationNs: UInt64 = 1_800_000_000) {
        copyToastTask?.cancel()
        withAnimation(.spring(response: 0.28, dampingFraction: 0.85)) {
            copyToastIsWarning = isWarning
            copyToastMessage = message
        }
        copyToastTask = Task {
            try? await Task.sleep(nanoseconds: durationNs)
            guard !Task.isCancelled else { return }
            await MainActor.run {
                withAnimation(.spring(response: 0.28, dampingFraction: 0.85)) {
                    copyToastMessage = nil
                    copyToastIsWarning = false
                }
            }
        }
    }

    func copyConversationId(_ id: String) {
        let trimmed = id.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return }
        UIPasteboard.general.string = trimmed
        UINotificationFeedbackGenerator().notificationOccurred(.success)
        showCopyToast(String(localized: "已复制会话 ID"), durationNs: 1_600_000_000)
    }

    func handleCopyFieldDiagnosticLogs() {
        guard !isExportingDiagnosticLogs else { return }
        dismissHomeDiscoveryTooltips()
        isExportingDiagnosticLogs = true
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        showCopyToast(String(localized: "正在生成诊断报告..."), durationNs: 8_000_000_000)
        Task { @MainActor in
            defer { isExportingDiagnosticLogs = false }
            let res = await DiagnosticLogStore.shared.exportFieldDiagnosticMarkdownFile()
            copyToastTask?.cancel()
            withAnimation(.spring(response: 0.28, dampingFraction: 0.85)) {
                copyToastMessage = nil
            }
            UINotificationFeedbackGenerator().notificationOccurred(.success)
            NativeSharePresenter.shareURL(
                res.fileURL,
                title: res.fileURL.lastPathComponent,
                subject: "Multigravity Diagnostic Report"
            )
        }
    }
    
    func handleEasterEggTap() {
        guard !showEasterEgg else { return }
        let now = Date()
        if now.timeIntervalSince(lastEasterEggTapTime) > 2.0 {
            easterEggTapCount = 1
        } else {
            easterEggTapCount += 1
        }
        lastEasterEggTapTime = now
        
        let impact = UIImpactFeedbackGenerator(style: .light)
        impact.impactOccurred()
        
        if easterEggTapCount >= 10 {
            easterEggTapCount = 0
            let notification = UINotificationFeedbackGenerator()
            notification.notificationOccurred(.success)
            withAnimation(.spring(response: 0.4, dampingFraction: 0.8)) {
                showEasterEgg = true
            }
        }
    }

    func resetEasterEggTapStreak() {
        easterEggTapCount = 0
        lastEasterEggTapTime = .distantPast
    }

    /// Multi-host title tap coexistence:
    /// - Tap 1 opens the host dropdown immediately (zero delay).
    /// - Tap 2 on the title area within 0.55s dismisses the dropdown and counts toward the streak.
    /// - Rapid taps 3..9 suppress re-opening (no flicker) and emit light haptics; tap 10 opens the easter egg.
    func handleMultiHostTitleTap(
        anchorRect: CGRect,
        containerSize: CGSize,
        columnRect: CGRect?
    ) {
        if gatewayPickerState.isPresented {
            gatewayPickerState.dismiss()
            handleGatewayPickerScrimDismiss(hitAnchor: true)
            return
        }

        if !showEasterEgg {
            let now = Date()
            let elapsed = now.timeIntervalSince(lastEasterEggTapTime)
            let inRapidStreak = (easterEggTapCount == 2 && elapsed <= 0.55)
                || (easterEggTapCount >= 3 && elapsed <= 1.5)
            if inRapidStreak {
                easterEggTapCount += 1
                lastEasterEggTapTime = now
                if easterEggTapCount >= 10 {
                    resetEasterEggTapStreak()
                    let notification = UINotificationFeedbackGenerator()
                    notification.notificationOccurred(.success)
                    withAnimation(.spring(response: 0.4, dampingFraction: 0.8)) {
                        showEasterEgg = true
                    }
                } else {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                }
                return
            }
            easterEggTapCount = 1
            lastEasterEggTapTime = now
        }

        GatewayProfileStore.shared.updateActiveSummary(from: viewModel.conversations)
        gatewayPickerState.openInteractive(
            anchorRect: anchorRect,
            containerSize: containerSize,
            centered: true,
            columnRect: columnRect
        )
    }

    func handleGatewayPickerScrimDismiss(hitAnchor: Bool) {
        guard hitAnchor, !showEasterEgg else {
            resetEasterEggTapStreak()
            return
        }
        let now = Date()
        if easterEggTapCount >= 1 && now.timeIntervalSince(lastEasterEggTapTime) <= 0.55 {
            easterEggTapCount += 1
            lastEasterEggTapTime = now
            if easterEggTapCount >= 10 {
                resetEasterEggTapStreak()
                let notification = UINotificationFeedbackGenerator()
                notification.notificationOccurred(.success)
                withAnimation(.spring(response: 0.4, dampingFraction: 0.8)) {
                    showEasterEgg = true
                }
            } else {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
            }
        } else {
            resetEasterEggTapStreak()
        }
    }
    
    public var body: some View {
        applyLifecycleAndRoutingModifiers(
            applySheetAndAlertModifiers(rootLayoutContent)
        )
        .onReceive(NotificationCenter.default.publisher(for: .openAccountQuotaSheet)) { notif in
            let tab = (notif.userInfo?["tab"] as? Int) ?? 0
            openAccountQuotaSheet(initialTab: tab)
        }
        .onReceive(NotificationCenter.default.publisher(for: .projectArchiveStateChanged)) { _ in
            guard AppSettings.shared.isPaired else { return }
            Task {
                await viewModel.loadArchivedProjects()
                _ = await ProjectCacheManager.shared.fetchAndCacheProjects()
                await viewModel.fetchConversations(isBackgroundPoll: false)
            }
        }
    }

    var rootLayoutContent: some View {
        ZStack {
            if !settings.isPaired && !isPairingInProgress {
                OnboardingGuideView(
                    onScanTapped: { showQRScanner = true },
                    onManualInputTapped: { showManualInput = true },
                    onDemoTapped: {
                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                        settings.enterDemoMode()
                        viewModel.loadWorkspaceFolderPreferences()
                        // onAppear already ran for the onboarding page; load the demo data now.
                        viewModel.startAutoRefresh()
                        Task {
                            await viewModel.fetchConversations()
                            await ProjectCacheManager.shared.fetchAndCacheProjects()
                            await WorkflowTemplateStore.shared.refresh()
                        }
                    },
                    onEasterEggTap: handleEasterEggTap
                )
                // OnboardingGuideView constrains its own inner column width so the ambient glow spans full screen.
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if usesDesktopWorkbench {
                DesktopWorkbenchView(
                    targetCascadeID: desktopWorkbenchTargetCascadeID,
                    onConsumeTargetCascadeID: { desktopWorkbenchTargetCascadeID = nil },
                    onExitToNative: { settings.tabletDesktopWorkbenchEnabled = false },
                    onOpenSettings: { showSettings = true }
                )
            } else if usesSplitLayout {
                splitLayout
            } else {
                NavigationStack(path: $navigationPath) {
                    listWithChrome
                        .navigationDestination(for: ConversationItem.self) { item in
                            chatDestination(for: item)
                        }
                }
            }
            
            GatewaySlidePickerOverlay(
                state: gatewayPickerState,
                onSelectProfile: { profile in
                    resetEasterEggTapStreak()
                    _ = GatewaySwitcher.shared.switchTo(
                        profileId: profile.id,
                        currentConversations: viewModel.conversations,
                        showToast: true
                    )
                },
                onAddGateway: {
                    resetEasterEggTapStreak()
                    openAddGatewayFlow()
                },
                onRenameProfile: { profile in
                    resetEasterEggTapStreak()
                    gatewayToRename = profile
                    gatewayRenameText = profile.resolvedDisplayName
                    showGatewayRenameAlert = true
                },
                onRemoveProfile: { profile in
                    resetEasterEggTapStreak()
                    gatewayToRemove = profile
                    showGatewayRemoveAlert = true
                },
                onScrimDismiss: { hitAnchor in
                    handleGatewayPickerScrimDismiss(hitAnchor: hitAnchor)
                }
            )

            QuickNewChatSlidePickerOverlay(
                state: quickNewChatPickerState,
                onSelect: handleQuickNewChatPickerSelect
            )

            if let bannerText = gatewaySwitcher.switchBannerText {
                VStack {
                    HStack(spacing: 6) {
                        Image(systemName: "arrow.triangle.2.circlepath")
                            .font(.system(size: 11.5, weight: .semibold))
                            .foregroundColor(.indigo)
                        Text(bannerText)
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundColor(.primary)
                            .lineLimit(1)
                    }
                    .padding(.horizontal, 14)
                    .padding(.vertical, 8)
                    .background(.ultraThinMaterial, in: Capsule())
                    .overlay(
                        Capsule()
                            .stroke(Color.primary.opacity(0.12), lineWidth: 0.8)
                    )
                    .shadow(color: Color.black.opacity(0.12), radius: 10, x: 0, y: 4)
                    .padding(.top, 10)
                    Spacer()
                }
                .allowsHitTesting(false)
                .transition(.move(edge: .top).combined(with: .opacity))
                .zIndex(600)
            }

            if let toastText = copyToastMessage, gatewaySwitcher.switchBannerText == nil {
                VStack {
                    HStack(spacing: 6) {
                        Image(systemName: copyToastIsWarning ? "exclamationmark.triangle.fill" : "checkmark.circle.fill")
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundColor(copyToastIsWarning ? .orange : .green)
                        Text(toastText)
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundColor(.primary)
                            .lineLimit(copyToastIsWarning ? 2 : 1)
                            .multilineTextAlignment(.leading)
                    }
                    .padding(.horizontal, 14)
                    .padding(.vertical, 8)
                    .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: 18, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: 18, style: .continuous)
                            .stroke(copyToastIsWarning ? Color.orange.opacity(0.28) : Color.primary.opacity(0.12), lineWidth: 0.8)
                    )
                    .shadow(color: Color.black.opacity(0.12), radius: 10, x: 0, y: 4)
                    .padding(.horizontal, 16)
                    .padding(.top, 10)
                    Spacer()
                }
                .allowsHitTesting(false)
                .transition(.move(edge: .top).combined(with: .opacity))
                .zIndex(601)
            }

            Color.clear
                .allowsHitTesting(false)
                .ignoresSafeArea(.keyboard)
                .onGeometryChange(for: CGPoint.self) { proxy in
                    let o = proxy.frame(in: .global).origin
                    return CGPoint(x: o.x.rounded(), y: o.y.rounded())
                } action: { newOrigin in
                    if !hasMeasuredHomeOverlayOrigin || abs(homeOverlayGlobalOrigin.y - newOrigin.y) > 0.5 || abs(homeOverlayGlobalOrigin.x - newOrigin.x) > 0.5 {
                        rootGeometryCoalescer.enqueueOrigin(newOrigin) { pendingGeo, pendingOrigin in
                            if let pendingGeo, layoutGeometry != pendingGeo {
                                layoutGeometry = pendingGeo
                            }
                            if let pendingOrigin,
                               !hasMeasuredHomeOverlayOrigin || abs(homeOverlayGlobalOrigin.y - pendingOrigin.y) > 0.5 || abs(homeOverlayGlobalOrigin.x - pendingOrigin.x) > 0.5 {
                                homeOverlayGlobalOrigin = pendingOrigin
                                hasMeasuredHomeOverlayOrigin = true
                            }
                        }
                    }
                }

            if settings.cardIconWorkspaceFilterEnabled && showWorkspaceFilterTip && navigationPath.isEmpty && hasMeasuredHomeOverlayOrigin && firstCardWorkspaceIconRect.width > 0 {
                let containerW = layoutGeometry.width > 0 ? layoutGeometry.width : 390
                let maxBubbleW = min(280, max(180, containerW - 24))
                let localIconMinX = firstCardWorkspaceIconRect.minX - homeOverlayGlobalOrigin.x
                let localIconMidX = firstCardWorkspaceIconRect.midX - homeOverlayGlobalOrigin.x
                let localIconMinY = firstCardWorkspaceIconRect.minY - homeOverlayGlobalOrigin.y
                let anchorX = max(12, min(localIconMinX - 6, max(12, containerW - maxBubbleW - 12)))
                let arrowInset = max(10, min(localIconMidX - anchorX - 3.5, maxBubbleW - 24))
                let bubbleY = max(12, localIconMinY - 36)
                DiscoveryTooltipBubbleView(
                    icon: "folder.fill",
                    text: String(localized: "轻点图标按项目筛选"),
                    arrowEdge: .bottom,
                    arrowHorizontalAlignment: .leading,
                    arrowHorizontalInset: arrowInset,
                    maxWidth: maxBubbleW,
                    onDismiss: dismissHomeDiscoveryTooltips
                )
                .environment(\.layoutDirection, settings.isRTLLanguage ? .rightToLeft : .leftToRight)
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
                .offset(x: anchorX, y: bubbleY)
                .environment(\.layoutDirection, .leftToRight)
                .transition(.asymmetric(
                    insertion: .scale(scale: 0.88, anchor: .bottomLeading).combined(with: .opacity),
                    removal: .opacity
                ))
                .zIndex(550)
            }

            if showEasterEgg {
                EasterEggModalView(isPresented: $showEasterEgg)
                    .zIndex(999)
            }
        }
        .coordinateSpace(name: "homeListRoot")
        .animation(.spring(response: 0.28, dampingFraction: 0.85), value: gatewaySwitcher.switchBannerText)
        .animation(.spring(response: 0.28, dampingFraction: 0.85), value: copyToastMessage)
        .background {
            if settings.isPaired {
                hardwareKeyboardShortcuts
            }
        }
        .background {
            // Measure adaptive container geometry ignoring keyboard safe-area changes so keyboard
            // open/resize/close inside ChatView or `.searchable` never mutates root `layoutGeometry`
            // and never forces `NavigationStack` / Liquid Glass `glassEffect()` to re-evaluate mid-transition.
            Color.clear
                .allowsHitTesting(false)
                .ignoresSafeArea(.keyboard)
                .onGeometryChange(for: AdaptiveLayoutGeometry.self) { proxy in
                    AdaptiveLayoutGeometry.measure(from: proxy)
                } action: { newGeometry in
                    guard layoutGeometry != newGeometry else { return }
                    rootGeometryCoalescer.enqueueGeometry(newGeometry) { pendingGeo, pendingOrigin in
                        if let pendingGeo, layoutGeometry != pendingGeo {
                            layoutGeometry = pendingGeo
                            quickNewChatPickerState.containerSize = CGSize(
                                width: pendingGeo.width,
                                height: pendingGeo.height + pendingGeo.topSafeArea + pendingGeo.bottomSafeArea
                            )
                            quickNewChatPickerState.topSafeArea = pendingGeo.topSafeArea
                            quickNewChatPickerState.bottomSafeArea = pendingGeo.bottomSafeArea
                            if quickNewChatPickerState.isPresented {
                                quickNewChatPickerState.dismiss()
                            }
                        }
                        if let pendingOrigin,
                           !hasMeasuredHomeOverlayOrigin || abs(homeOverlayGlobalOrigin.y - pendingOrigin.y) > 0.5 || abs(homeOverlayGlobalOrigin.x - pendingOrigin.x) > 0.5 {
                            homeOverlayGlobalOrigin = pendingOrigin
                            hasMeasuredHomeOverlayOrigin = true
                        }
                    }
                }
        }
    }

    // MARK: - Layout (compact stack / wide split)
    
    /// Two-column split requires both a regular horizontal size class and enough width (>= 700 pt)
    /// so sidebar + chat never crush on narrower regular canvases (such as iPhone Duo inner portrait 669 pt
    /// or narrow multitasking windows).
    var usesSplitLayout: Bool {
        horizontalSizeClass == .regular && (layoutGeometry.width == 0 || layoutGeometry.width >= 700)
    }

    var usesDesktopWorkbench: Bool {
        settings.isPaired && !settings.isDemoMode && usesSplitLayout && settings.tabletDesktopWorkbenchEnabled
    }

    struct SplitColumnMetrics {
        let sidebarWidth: CGFloat
        let hingeGapWidth: CGFloat
    }

    var splitColumnMetrics: SplitColumnMetrics {
        let width = layoutGeometry.width
        // iPhone Duo Book posture: align the split boundary to the active vertical fold division
        // so the conversation list stays on the leading pane and the chat stays on the trailing pane.
        if let division = layoutGeometry.verticalDivision,
           division.minX >= 280,
           (width - division.maxX) >= 340 {
            return SplitColumnMetrics(
                sidebarWidth: floor(division.minX),
                hingeGapWidth: ceil(division.width)
            )
        }
        guard width > 0 else {
            return SplitColumnMetrics(sidebarWidth: 360, hingeGapWidth: 0)
        }
        // Keep exact 390 pt sidebar on wide iPads (>= 1020 pt); scale gracefully on iPhone Duo
        // unfolded landscape (~951 pt -> 342 pt) and narrower iPad portraits (744–834 pt -> 320 pt).
        let sidebar: CGFloat = width >= 1020
            ? 390
            : min(390, max(320, floor(width * 0.36)))
        return SplitColumnMetrics(sidebarWidth: sidebar, hingeGapWidth: 0)
    }
    
    var selectedConversationID: String? { navigationPath.last?.id }

    var hardwareKeyboardShortcuts: some View {
        ZStack {
            Button(String(localized: "设置")) {
                handleOpenSettingsShortcut()
            }
            .keyboardShortcut(",", modifiers: .command)

            Button(String(localized: "新建会话")) {
                handleNewConversationShortcut()
            }
            .keyboardShortcut("n", modifiers: .command)

            if usesSplitLayout {
                Button(showSidebar ? String(localized: "收起侧栏") : String(localized: "展开侧栏")) {
                    guard !isShortcutBlockedByModal else { return }
                    toggleSidebar()
                }
                .keyboardShortcut("b", modifiers: .command)
            }

            if usesSplitLayout || navigationPath.isEmpty {
                Button(String(localized: "搜索")) {
                    handleFocusSearchShortcut()
                }
                .keyboardShortcut("f", modifiers: .command)
            }
        }
        .frame(width: 0, height: 0)
        .clipped()
        .opacity(0)
        .allowsHitTesting(false)
        .accessibilityHidden(true)
    }

    /// The conversation list with its navigation chrome (title, search, toolbar).
    var listWithChrome: some View {
        pairedContentView
            .safeAreaInset(edge: .top, spacing: 0) {
                // 升级自检：独立子视图隔离 GatewayCompatStore 观察，避免 /gateway/status 仅把
                // checked 从 false 改为 true（横幅仍隐藏）时触发整个 ConversationListView / NavigationStack 重建。
                GatewayCompatBannerInset()
            }
            .navigationTitle(resolvedHomeLargeTitle)
            .modifier(ConversationSearch(
                text: $viewModel.searchQuery,
                usesBottomCapsule: usesSplitLayout,
                bottomSafeArea: usesSplitLayout ? layoutGeometry.bottomSafeArea : 0,
                filterName: viewModel.selectedWorkspaceFilter?.displayName,
                isSearchFocused: $isSplitSearchFocused,
                isSearchPresented: $isCompactSearchPresented,
                onBottomCapsuleAppear: handleSplitSearchFieldAppeared
            ) {
                homeQuickViewMenuSplitCircleButton
            })
            .onChange(of: viewModel.searchQuery) { _, newQuery in
                // Defer side effects onto the next VSync so `.searchable` Liquid Glass `glassEffect()`
                // never updates twice within a single SwiftUI frame during rapid typing or clear.
                searchChangeCoalescer.schedule {
                    if !newQuery.isEmpty {
                        dismissHomeDiscoveryTooltips()
                    }
                    viewModel.scheduleContentSearch()
                }
            }
            .onChange(of: viewModel.selectedWorkspaceFilter) { _, newFilter in
                if newFilter != nil {
                    dismissHomeDiscoveryTooltips()
                }
                if !viewModel.searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    viewModel.scheduleContentSearch()
                }
            }
            .onChange(of: shouldUseCollapsedHostHeader) { _, isMulti in
                if !isMulti && navTitleState.isPressed {
                    navTitleState.isPressed = false
                }
            }
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    ToolbarSettingsControl(
                        accessibilityLabel: String(localized: "设置"),
                        onTap: {
                            dismissHomeDiscoveryTooltips()
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            showSettings = true
                        },
                        onLongPress: handleCopyFieldDiagnosticLogs
                    )
                    .frame(width: 36, height: 36)
                    .help(String(localized: "设置（长按一键导出诊断报告 .md）"))
                }
                // Always keep `.principal` mounted so switching between multi-host and single-host
                // never sets `navigationItem.titleView = nil` on an expanded large-title navigation bar
                // (which causes UIKit to reinstate its inline "Multigravity" label at alpha 1.0).
                ToolbarItem(placement: .principal) {
                    collapsedNavigationTitleView
                }
                if #available(iOS 26.0, *) {
                    if !usesSplitLayout {
                        #if compiler(>=6.4.1)
                        if #available(iOS 27.1, *) {
                            VerticalBarNotificationCenterToolbarContent(
                                isPaired: settings.isPaired,
                                onOpenNotificationCenter: { filter in
                                    openDuoNotificationCenter(filter: filter)
                                },
                                onMarkAllRead: {
                                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                                    DuoNotificationStore.shared.markAllRead(syncWith: viewModel)
                                },
                                onOpenNotificationSettings: {
                                    dismissHomeDiscoveryTooltips()
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    settingsInitialDestination = .notificationAlerts
                                    showSettings = true
                                }
                            )
                            VerticalBarHostNetworkToolbarContent(
                                isPaired: settings.isPaired,
                                isDemoMode: settings.isDemoMode,
                                linkMonitor: viewModel.linkMonitor,
                                onOpenSettingsRoot: {
                                    dismissHomeDiscoveryTooltips()
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    settingsInitialDestination = nil
                                    showSettings = true
                                },
                                onOpenPairedHosts: {
                                    dismissHomeDiscoveryTooltips()
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    settingsInitialDestination = .pairedHosts
                                    showSettings = true
                                },
                                onOpenNetworkDiagnostics: {
                                    dismissHomeDiscoveryTooltips()
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    settingsInitialDestination = .networkDiagnostics
                                    showSettings = true
                                },
                                onSelectGatewayProfile: { profile in
                                    dismissHomeDiscoveryTooltips()
                                    resetEasterEggTapStreak()
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    _ = GatewaySwitcher.shared.switchTo(
                                        profileId: profile.id,
                                        currentConversations: viewModel.conversations,
                                        showToast: true
                                    )
                                }
                            )
                        }
                        #endif
                        ToolbarItem(placement: .bottomBar) {
                            homeQuickViewMenuToolbarButton
                        }
                        ToolbarSpacer(.fixed, placement: .bottomBar)
                        DefaultToolbarItem(kind: .search, placement: .bottomBar)
                    }
                } else if !usesSplitLayout {
                    ToolbarItem(placement: .topBarTrailing) {
                        homeQuickViewMenuToolbarButton
                    }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    ToolbarNewChatControl(
                        accessibilityLabel: viewModel.selectedWorkspaceFilter.map { String(localized: "在 \($0.displayName) 新建会话") } ?? String(localized: "新建会话"),
                        onTap: handleNewConversationTapped,
                        onLongPress: handleDirectPureChatLongPress
                    )
                    .frame(width: 36, height: 36)
                    .help(viewModel.selectedWorkspaceFilter.map { String(localized: "在 \($0.displayName) 新建会话（长按直接发起纯对话）") } ?? String(localized: "新建会话（长按直接发起纯对话）"))
                }
            }
            .background(
                NavigationBarTapHelper(
                    expectedLargeTitle: resolvedHomeLargeTitle,
                    scrollToTopToken: scrollToTopToken,
                    scrollToTopAnimatedToken: scrollToTopAnimatedToken,
                    scrollToBottomToken: scrollToBottomToken,
                    onTap: handleEasterEggTap,
                    canOpenTitleDropdown: {
                        AppSettings.shared.isPaired
                            && !AppSettings.shared.isDemoMode
                            && GatewayProfileStore.shared.hasMultipleGateways
                    },
                    onTitleTap: { anchorRectInWindow, windowSize, navBarFrameInWindow in
                        handleMultiHostTitleTap(
                            anchorRect: anchorRectInWindow,
                            containerSize: windowSize,
                            columnRect: navBarFrameInWindow
                        )
                    },
                    canBeginLongPress: {
                        AppSettings.shared.isPaired && !AppSettings.shared.isDemoMode
                    },
                    onLongPressBegan: { anchorRectInWindow, windowSize, navBarFrameInWindow, _ in
                        resetEasterEggTapStreak()
                        gatewayPickerState.containerSize = windowSize
                        GatewayProfileStore.shared.updateActiveSummary(from: viewModel.conversations)
                        gatewayPickerState.open(
                            anchorRect: anchorRectInWindow,
                            centered: true,
                            columnRect: navBarFrameInWindow
                        )
                    },
                    onLongPressChanged: { pointInWindow in
                        gatewayPickerState.updateDrag(
                            at: pointInWindow,
                            profileCount: GatewayProfileStore.shared.profiles.count
                        )
                    },
                    onLongPressEnded: {
                        gatewayPickerState.endDrag(
                            profiles: GatewayProfileStore.shared.profiles,
                            onSelectProfile: { profile in
                                _ = GatewaySwitcher.shared.switchTo(
                                    profileId: profile.id,
                                    currentConversations: viewModel.conversations,
                                    showToast: true
                                )
                            },
                            onAddGateway: {
                                openAddGatewayFlow()
                            }
                        )
                    },
                    onLongPressCancelled: {
                        gatewayPickerState.dismiss()
                    },
                    canHorizontalSwipe: {
                        AppSettings.shared.isPaired
                            && !AppSettings.shared.isDemoMode
                            && GatewayProfileStore.shared.hasMultipleGateways
                            && !gatewayPickerState.isPresented
                    },
                    onHorizontalSwipe: { step in
                        resetEasterEggTapStreak()
                        UIImpactFeedbackGenerator(style: .rigid).impactOccurred()
                        _ = GatewaySwitcher.shared.cycle(
                            step: step,
                            currentConversations: viewModel.conversations,
                            showToast: true
                        )
                    },
                    onTitleCollapsedChanged: { collapsed in
                        if navTitleState.isCollapsed != collapsed {
                            navTitleState.isCollapsed = collapsed
                        }
                    },
                    showLargeTitleMarkAllRead: viewModel.selectedStatusFilter == .needsAction
                        && viewModel.searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                        && !viewModel.unreadMarkableItems(in: viewModel.workspaceFilteredConversations).isEmpty,
                    isMarkingAllRead: viewModel.isMarkingAllRead,
                    onMarkAllReadTap: {
                        let targets = viewModel.unreadMarkableItems(in: viewModel.workspaceFilteredConversations)
                        guard !targets.isEmpty else { return }
                        Task {
                            await viewModel.markAllUnreadAsRead(in: targets)
                        }
                    }
                )
            )
            .overlay {
                floatingQuickNewChatOverlay
            }
    }

    private var showsFloatingQuickNewChatButton: Bool {
        settings.isPaired
            && !isPairingInProgress
            && settings.showFloatingQuickNewChatButton
            && (usesSplitLayout || navigationPath.isEmpty)
            && (!viewModel.isLoading || !viewModel.conversations.isEmpty)
            && !isCompactSearchPresented
            && !isSplitSearchFocused
            && !workspaceDrawer.isPresented
            && !gatewayPickerState.isPresented
            && conversationDragState.activeSubject == nil
            && !showWorkspaceFilterTip
    }

    @ViewBuilder
    private var floatingQuickNewChatOverlay: some View {
        if showsFloatingQuickNewChatButton {
            FloatingQuickNewChatButton(
                pickerState: quickNewChatPickerState,
                usesSplitLayout: usesSplitLayout,
                verticalRatio: $settings.floatingQuickNewChatVerticalRatio,
                onLeadingEdge: $settings.floatingQuickNewChatOnLeadingEdge,
                accessibilityTargetName: settings.quickNewChatTargetSummary(from: ProjectCacheManager.shared.loadProjects()),
                buildOptions: {
                    if layoutGeometry.width > 0 && layoutGeometry.height > 0 {
                        quickNewChatPickerState.containerSize = CGSize(
                            width: layoutGeometry.width,
                            height: layoutGeometry.height + layoutGeometry.topSafeArea + layoutGeometry.bottomSafeArea
                        )
                        quickNewChatPickerState.topSafeArea = layoutGeometry.topSafeArea
                        quickNewChatPickerState.bottomSafeArea = layoutGeometry.bottomSafeArea
                    }
                    return buildQuickNewChatPickerOptions()
                },
                onTap: handleFloatingQuickNewChatTapped,
                onSelectOption: handleQuickNewChatPickerSelect
            )
            .transition(.scale(scale: 0.85).combined(with: .opacity))
        }
    }
    
    /// Wide screens (iPad / unfolded iPhone Duo landscape): the conversation list column is the
    /// same navigation page as compact mode (large title, native toolbar, search); the chat sits
    /// beside it. On iOS 27.1+ (iPhone Duo), vertical bar mode is disabled in split layout so the
    /// two side-by-side NavigationStacks keep unified horizontal top chrome and `sidebar.left` stays
    /// anchored beside the sidebar rather than migrating to the far trailing edge.
    var splitLayout: some View {
        let metrics = splitColumnMetrics
        return HStack(spacing: 0) {
            if showSidebar {
                NavigationStack { listWithChrome }
                    .frame(width: metrics.sidebarWidth)
                    .transition(.move(edge: .leading))
                if metrics.hingeGapWidth > 2 {
                    ZStack {
                        Color.clear
                        Divider().ignoresSafeArea()
                    }
                    .frame(width: metrics.hingeGapWidth)
                } else {
                    Divider().ignoresSafeArea()
                }
            }
            SplitDetailNavigationColumn(
                selectedItem: navigationPath.last,
                isSidebarShown: showSidebar,
                onToggleSidebar: {
                    toggleSidebar()
                },
                onRequestNewConversation: {
                    showNewConversation = true
                },
                detailContent: { item in
                    chatDestination(for: item)
                },
                pushedContent: { pushedItem in
                    chatDestination(for: pushedItem, forceNonSplitDetail: true)
                }
            )
        }
        .modifier(DisableVerticalToolbarIfAvailable())
    }
    
    @ViewBuilder
    func chatDestination(for item: ConversationItem, forceNonSplitDetail: Bool = false) -> some View {
        let shouldPopSharedPath = !forceNonSplitDetail && !usesSplitLayout
        ChatView(
            conversation: item,
            isNewConversation: item.isDraft || item.stepCount == 0,
            sessionStore: chatSessionStore,
            linkMonitor: viewModel.linkMonitor,
            initialLaunchAction: pendingChatLaunchActions[item.id],
            onConsumeLaunchAction: {
                pendingChatLaunchActions.removeValue(forKey: item.id)
            },
            onRequestBack: shouldPopSharedPath ? {
                popTopConversationSafely()
            } : nil,
            onStartNewConversationInCurrentWorkspace: { activeProject in
                startNewConversationInSameWorkspace(as: item, activeProject: activeProject)
            }
        )
            .id(item.id)
            .environment(\.isSplitDetail, forceNonSplitDetail ? false : usesSplitLayout)
            .onAppear {
                guard !item.isDraft else { return }
                if let url = AppSettings.shared.gatewayURL {
                    APIClient.shared.notifySessionFocus(cascadeId: item.id, baseURL: url)
                }
                guard !item.isSideQuestion else { return }
                Task {
                    if let url = AppSettings.shared.gatewayURL {
                        await APIClient.shared.markConversationAsRead(
                            cascadeId: item.id,
                            lastModified: item.lastModified,
                            baseURL: url
                        )
                    } else {
                        CacheManager.shared.markConversationAsRead(cascadeId: item.id)
                    }
                }
            }
            .onDisappear {
                let disappearAt = CACurrentMediaTime()
                let settleDelay: CFTimeInterval = usesSplitLayout ? 0 : 0.42
                chatDisappearCoalescer.schedule(debounce: settleDelay) {
                    draftsVersion += 1
                    viewModel.reloadFromCache(onlyIfNoNewerFetchSince: disappearAt)
                }
            }
    }
    
    @ViewBuilder
    var pairedContentView: some View {
        ZStack(alignment: .leading) {
            if isPairingInProgress || (viewModel.isLoading && viewModel.conversations.isEmpty) {
                refreshingSkeletonView
            } else if let err = viewModel.errorMessage, viewModel.conversations.isEmpty {
                errorView(err)
            } else if viewModel.selectedWorkspaceFilter == nil && viewModel.selectedStatusFilter == .all && viewModel.filteredConversations.isEmpty && unmatchedContentHits.isEmpty && !viewModel.isSearchingContent {
                emptyView
            } else {
                listView
            }

            WorkspaceQuickDrawerHostView(
                controller: workspaceDrawer,
                drawerWidth: workspaceDrawerWidth,
                isGroupedByWorkspace: viewModel.isGroupedByWorkspace,
                loadSections: {
                    viewModel.makeWorkspaceSections(from: viewModel.visibleConversations)
                },
                areAllCollapsed: { sections in
                    viewModel.areAllFoldersCollapsed(in: sections)
                },
                aggregateStatus: { groups in
                    let agg = aggregateFolderStatus(for: groups)
                    return (agg.status, agg.unreadCount, agg.workingCount)
                },
                onToggleAllCollapse: { sections in
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    withAnimation(.snappy(duration: 0.24, extraBounce: 0)) {
                        viewModel.toggleAllFoldersCollapse(in: sections)
                    }
                },
                onJumpToFolder: { section in
                    jumpToWorkspaceFolder(section)
                },
                onStartNewConversation: { section in
                    workspaceDrawer.close(animated: true)
                    startNewConversation(in: section)
                }
            )
            .zIndex(450)
        }
        .background(
            LeftEdgeWorkspaceDrawerGestureInstaller(
                canOpenDrawer: { canOpenWorkspaceDrawer },
                onSwipeChanged: { distance in
                    let width = workspaceDrawerWidth
                    workspaceDrawer.updateDrag(progress: distance / max(width, 1))
                },
                onSwipeEnded: { distance, rightwardVelocity in
                    let width = workspaceDrawerWidth
                    let shouldOpen = distance > width * 0.22 || rightwardVelocity > 380
                    if shouldOpen {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    }
                    workspaceDrawer.endDrag(shouldOpen: shouldOpen)
                }
            )
        )
    }
    
    var refreshingSkeletonView: some View {
        List {
            // Status bar showing refreshing indicator
            HStack(spacing: 10) {
                ProgressView()
                    .scaleEffect(0.9)
                Text(isPairingInProgress ? String(localized: "正在连接网关并同步会话列表...") : String(localized: "正在同步会话列表..."))
                    .font(.system(size: 13.5, weight: .medium))
                    .foregroundColor(.secondary)
            }
            .frame(maxWidth: .infinity, alignment: .center)
            .padding(.vertical, 8)
            .listRowInsets(EdgeInsets(top: 6, leading: 16, bottom: 4, trailing: 16))
            .listRowSeparator(.hidden)
            .listRowBackground(Color.clear)
            
            // Skeleton placeholder cards
            ForEach(0..<4, id: \.self) { idx in
                skeletonConversationCard(opacity: 1.0 - Double(idx) * 0.18)
                    .listRowInsets(EdgeInsets(top: 6, leading: 16, bottom: 6, trailing: 16))
                    .listRowSeparator(.hidden)
                    .listRowBackground(Color.clear)
            }
        }
        .listStyle(.plain)
    }
    
    func skeletonConversationCard(opacity: Double) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                RoundedRectangle(cornerRadius: 6)
                    .fill(Color.primary.opacity(0.08 * opacity))
                    .frame(width: 140, height: 16)
                Spacer()
                RoundedRectangle(cornerRadius: 6)
                    .fill(Color.primary.opacity(0.06 * opacity))
                    .frame(width: 48, height: 16)
            }
            HStack {
                RoundedRectangle(cornerRadius: 4)
                    .fill(Color.primary.opacity(0.06 * opacity))
                    .frame(width: 80, height: 12)
                Spacer()
                RoundedRectangle(cornerRadius: 4)
                    .fill(Color.primary.opacity(0.05 * opacity))
                    .frame(width: 100, height: 12)
            }
        }
        .padding(14)
        .background(Color(uiColor: .secondarySystemBackground).opacity(opacity))
        .cornerRadius(14)
    }
    
    func errorView(_ err: String) -> some View {
        let hasMultiple = !settings.isDemoMode && gatewayStore.hasMultipleGateways
        let activeHostName = gatewayStore.activeProfile?.resolvedDisplayName ?? ""
        let headerText: String? = (hasMultiple && !activeHostName.isEmpty)
            ? String(localized: "无法连接「\(activeHostName)」")
            : nil
        return ErrorDiagnosticStateView(
            rawError: err,
            headerOverride: headerText,
            actionContext: "fetchConversations",
            onRetry: {
                Task { await viewModel.retrySync() }
            },
            onSmartProbe: {
                Task { await viewModel.retrySync() }
            },
            onOpenSettings: {
                showSettings = true
            },
            onSwitchGateway: hasMultiple ? {
                let containerW = layoutGeometry.width > 0 ? layoutGeometry.width : 390
                let containerH = layoutGeometry.height > 0 ? layoutGeometry.height : 844
                let columnRect: CGRect? = usesSplitLayout
                    ? CGRect(x: 0, y: 0, width: splitColumnMetrics.sidebarWidth, height: containerH)
                    : nil
                let anchorCenterX = usesSplitLayout ? (splitColumnMetrics.sidebarWidth / 2) : (containerW / 2)
                let anchor = CGRect(x: anchorCenterX - 80, y: 104, width: 160, height: 32)
                gatewayPickerState.openInteractive(
                    anchorRect: anchor,
                    containerSize: CGSize(width: containerW, height: containerH),
                    centered: true,
                    columnRect: columnRect
                )
            } : nil
        )
    }
    
    var emptyView: some View {
        ContentUnavailableView {
            Label(
                viewModel.searchQuery.isEmpty ? String(localized: "暂无会话") : String(localized: "未找到匹配会话"),
                systemImage: viewModel.searchQuery.isEmpty ? "bubble.left.and.bubble.right" : "magnifyingglass"
            )
        } description: {
            Text(viewModel.searchQuery.isEmpty
                 ? String(localized: "可点击右上角 + 开启新会话，或下拉刷新同步")
                 : String(localized: "请尝试其他关键词搜索"))
        } actions: {
            if viewModel.searchQuery.isEmpty {
                Button("刷新列表") {
                    Task {
                        await viewModel.fetchConversations()
                    }
                }
                .buttonStyle(.bordered)
            }
        }
    }
    
    var workspaceDrawerWidth: CGFloat {
        let base = usesSplitLayout ? splitColumnMetrics.sidebarWidth : (layoutGeometry.width > 0 ? layoutGeometry.width : 390)
        return min(304, max(248, floor(base * 0.78)))
    }

    var canOpenWorkspaceDrawer: Bool {
        settings.groupConversationsByWorkspace
            && !workspaceDrawer.isPresented
            && (usesSplitLayout || navigationPath.isEmpty)
            && !hasBlockingModalPresented
            && viewModel.searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            && !viewModel.conversations.isEmpty
    }

    var shouldKeepListAutoRefreshActive: Bool {
        usesSplitLayout || navigationPath.isEmpty
    }

    func jumpToWorkspaceFolder(_ section: ConversationListViewModel.WorkspaceSection) {
        UIImpactFeedbackGenerator(style: .medium).impactOccurred(intensity: 0.7)
        if viewModel.selectedWorkspaceFilter != nil && viewModel.selectedWorkspaceFilter != .archived {
            clearWorkspaceFilter()
        }
        if !settings.groupConversationsByWorkspace {
            settings.groupConversationsByWorkspace = true
        }
        viewModel.expandFolderIfCollapsed(section.id)
        workspaceDrawer.close(animated: true)
        pendingFolderScrollAnchor = .top
        pendingFolderScrollTargetID = section.id
        pulseHighlightedFolder(section.id)
    }

    func pulseHighlightedFolder(_ folderID: String) {
        withAnimation(.easeInOut(duration: 0.2)) {
            highlightedFolderID = folderID
        }
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.15) {
            if highlightedFolderID == folderID {
                withAnimation(.easeOut(duration: 0.35)) {
                    highlightedFolderID = nil
                }
            }
        }
    }

}

/// Isolated observer for `GatewayCompatStore.shared.compat` so non-incompatible status refreshes
/// (`checked: false -> true`, `coreOk: true`) never invalidate `ConversationListView` or its `NavigationStack`.
private struct GatewayCompatBannerInset: View {
    private let compatStore = GatewayCompatStore.shared

    var body: some View {
        if compatStore.compat.isIncompatible {
            HStack(alignment: .top, spacing: 10) {
                Image(systemName: "exclamationmark.triangle.fill")
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundColor(.red)
                    .padding(.top, 2)
                Text(compatStore.compat.bannerText)
                    .font(.system(size: 13.5))
                    .foregroundColor(.primary)
                    .fixedSize(horizontal: false, vertical: true)
                Spacer(minLength: 0)
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 12)
            .background(Color.red.opacity(0.12), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: 12, style: .continuous).stroke(Color.red.opacity(0.35), lineWidth: 1))
            .padding(.horizontal, 16)
            .padding(.vertical, 6)
        }
    }
}

/// Isolated right-column `NavigationStack(path:)` for iPad / wide split layout so parent
/// `ConversationListView` state churn (search, list sync, sheets, settings probes) never
/// re-polls `.navigationDestination(for: ConversationItem.self)` inside an unpathed stack.
private struct SplitDetailNavigationColumn<DetailContent: View, PushedContent: View>: View {
    let selectedItem: ConversationItem?
    let isSidebarShown: Bool
    let onToggleSidebar: () -> Void
    let onRequestNewConversation: () -> Void
    @ViewBuilder let detailContent: (ConversationItem) -> DetailContent
    @ViewBuilder let pushedContent: (ConversationItem) -> PushedContent

    @State private var detailPath: [ConversationItem] = []

    var body: some View {
        NavigationStack(path: $detailPath) {
            ZStack {
                if let item = selectedItem {
                    detailContent(item)
                } else {
                    ContentUnavailableView {
                        Label("选择一个会话", systemImage: "bubble.left.and.text.bubble.right")
                    } description: {
                        Text("从左侧选择会话查看，或新建一个会话")
                    } actions: {
                        Button("新建会话", action: onRequestNewConversation)
                            .buttonStyle(.borderedProminent)
                    }
                }
            }
            .navigationDestination(for: ConversationItem.self) { pushedItem in
                pushedContent(pushedItem)
            }
            .toolbar {
                SidebarToggleToolbarItem(isShown: isSidebarShown, action: onToggleSidebar)
            }
        }
        .onChange(of: selectedItem?.id) { oldID, newID in
            guard oldID != newID, !detailPath.isEmpty else { return }
            DispatchQueue.main.async {
                if !detailPath.isEmpty {
                    detailPath = []
                }
            }
        }
    }
}
