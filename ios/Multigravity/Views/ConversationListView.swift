import AVFoundation
import Observation
import QuartzCore
import SwiftUI

public struct ConversationListView: View {
    @Environment(\.scenePhase) private var scenePhase
    @Environment(\.horizontalSizeClass) private var horizontalSizeClass
    @Environment(\.colorScheme) private var colorScheme
    /// Wide screens (iPad / unfolded iPhone Duo landscape): whether the conversation list column is shown next to the chat.
    @State private var showSidebar = true
    @FocusState private var isSplitSearchFocused: Bool
    @State private var isCompactSearchPresented: Bool = false
    @State private var pendingSplitSearchFocus: Bool = false
    @State private var splitSearchFocusTask: Task<Void, Never>? = nil
    @State private var swipedBranchChildId: String? = nil
    @State private var layoutGeometry = AdaptiveLayoutGeometry()
    @State private var chatSessionStore = ChatSessionStore.shared
    @State private var settings = AppSettings.shared
    @State private var viewModel = ConversationListViewModel()
    @State private var showSettings = false
    @State private var settingsInitialDestination: SettingsInitialDestination? = nil
    @State private var gatewaySwitchRefreshTask: Task<Void, Never>? = nil
    @State private var versionGuard = GatewayVersionGuard.shared
    @State private var conversationDragState = ConversationOrderDragState()
    @State private var showQRScanner = false
    @State private var showManualInput = false
    @State private var showNewConversation = false
    @State private var pendingCreatedConversation: ConversationItem? = nil
    @State private var pendingChatLaunchActions: [String: HomeScreenQuickAction.ChatLaunchAction] = [:]
    @State private var showQuickActionUnpairedAlert = false
    @State private var showAccountQuota = false
    @State private var accountQuotaInitialTab = 0
    @State private var showBackgroundTasksSheet = false
    @State private var showArchivedModalSheet = false
    @State private var navigationPath: [ConversationItem] = []
    @State private var shareInbox = ShareInbox.shared
    @State private var pendingShareItem: ConversationItem? = nil
    
    @State private var pendingRowConfirmation: ConversationRowConfirmation? = nil
    @State private var pendingRowConfirmationTask: Task<Void, Never>? = nil
    @State private var conversationToRename: ConversationItem?
    @State private var renameText = ""
    @State private var showRenameAlert = false
    @State private var conversationToMoveProject: ConversationItem?
    @State private var pendingArchiveProjectId: String?
    @State private var pendingArchiveProjectName: String = ""
    @State private var showArchiveProjectAlert = false
    @State private var draftsVersion: Int = 0
    private let audioRecorder = AudioRecorderManager.shared
    @State private var pendingPairing: PairingInfo?
    @State private var showPairingConfirm = false
    @State private var pairingErrorMessage: String?
    @State private var isPairingInProgress = false
    @State private var pendingPairingPromptTask: Task<Void, Never>? = nil
    
    @State private var easterEggTapCount: Int = 0
    @State private var lastEasterEggTapTime: Date = .distantPast
    @State private var showEasterEgg = false
    @State private var firstCardPeekState = FirstCardPeekState()
    @State private var firstCardWorkspaceIconRect: CGRect = .zero
    @State private var homeOverlayGlobalOrigin: CGPoint = .zero
    @State private var hasMeasuredHomeOverlayOrigin: Bool = false
    @State private var showWorkspaceFilterTip: Bool = false
    @State private var homeTipTask: Task<Void, Never>? = nil

    @State private var gatewayPickerState = GatewaySlidePickerState()
    @State private var gatewayStore = GatewayProfileStore.shared
    @State private var gatewaySwitcher = GatewaySwitcher.shared
    @State private var navTitleState = NavTitleCollapseState()
    @State private var scrollToTopToken: Int = 0
    @State private var scrollToTopAnimatedToken: Int = 0
    @State private var scrollToBottomToken: Int = 0
    @State private var listEdgeJumpState = ListEdgeJumpState()
    @State private var workbenchChromePinState = WorkbenchChromePinState()
    @State private var gatewayToRename: GatewayProfile? = nil
    @State private var gatewayRenameText = ""
    @State private var showGatewayRenameAlert = false
    @State private var gatewayToRemove: GatewayProfile? = nil
    @State private var showGatewayRemoveAlert = false
    @State private var pendingAddGatewayAfterSettings = false
    @State private var copyToastMessage: String? = nil
    @State private var copyToastTask: Task<Void, Never>? = nil
    @State private var isExportingDiagnosticLogs: Bool = false
    @State private var workspaceDrawer = WorkspaceDrawerController()
    @State private var pendingFolderScrollTargetID: String? = nil
    @State private var pendingFolderScrollAnchor: UnitPoint = .top
    @State private var highlightedFolderID: String? = nil
    @State private var overflowCollapseBarState = OverflowCollapseBarState()
    @State private var reorderVisualSyncToken: Int = 0
    @State private var lastReturnedConversationID: String? = nil
    @State private var suppressNextReturnedHighlight: Bool = false
    @State private var rootGeometryCoalescer = RootGeometryCoalescer()
    @State private var lifecycleCoalescer = NextFrameCoalescer(minInterval: 0.05)
    @State private var searchChangeCoalescer = NextFrameCoalescer()
    @State private var navPathCoalescer = NextFrameCoalescer()
    @State private var chatDisappearCoalescer = NextFrameCoalescer()
    @State private var tooltipAnchorCoalescer = NextFrameCoalescer()
    
    public init() {
        _ = SwipeActionAdjuster.activateOnce
    }

    private func showCopyToast(_ message: String, durationNs: UInt64 = 1_800_000_000) {
        copyToastTask?.cancel()
        withAnimation(.spring(response: 0.28, dampingFraction: 0.85)) {
            copyToastMessage = message
        }
        copyToastTask = Task {
            try? await Task.sleep(nanoseconds: durationNs)
            guard !Task.isCancelled else { return }
            await MainActor.run {
                withAnimation(.spring(response: 0.28, dampingFraction: 0.85)) {
                    copyToastMessage = nil
                }
            }
        }
    }

    private func copyConversationId(_ id: String) {
        let trimmed = id.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return }
        UIPasteboard.general.string = trimmed
        UINotificationFeedbackGenerator().notificationOccurred(.success)
        showCopyToast(String(localized: "已复制会话 ID"), durationNs: 1_600_000_000)
    }

    private func handleCopyFieldDiagnosticLogs() {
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
    
    private func handleEasterEggTap() {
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
    
    public var body: some View {
        applyLifecycleAndRoutingModifiers(
            applySheetAndAlertModifiers(rootLayoutContent)
        )
        .onReceive(NotificationCenter.default.publisher(for: .openAccountQuotaSheet)) { notif in
            let tab = (notif.userInfo?["tab"] as? Int) ?? 0
            openAccountQuotaSheet(initialTab: tab)
        }
    }

    private var rootLayoutContent: some View {
        ZStack {
            if !settings.isPaired && !isPairingInProgress {
                OnboardingGuideView(
                    onScanTapped: { showQRScanner = true },
                    onManualInputTapped: { showManualInput = true },
                    onDemoTapped: {
                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                        settings.enterDemoMode()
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
                // Keep the welcome page readable on wide screens.
                .frame(maxWidth: 640)
                .frame(maxWidth: .infinity)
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
                    _ = GatewaySwitcher.shared.switchTo(
                        profileId: profile.id,
                        currentConversations: viewModel.conversations,
                        showToast: true
                    )
                },
                onAddGateway: {
                    openAddGatewayFlow()
                },
                onRenameProfile: { profile in
                    gatewayToRename = profile
                    gatewayRenameText = profile.resolvedDisplayName
                    showGatewayRenameAlert = true
                },
                onRemoveProfile: { profile in
                    gatewayToRemove = profile
                    showGatewayRemoveAlert = true
                }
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
                        Image(systemName: "checkmark.circle.fill")
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundColor(.green)
                        Text(toastText)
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

            if showWorkspaceFilterTip && navigationPath.isEmpty && hasMeasuredHomeOverlayOrigin && firstCardWorkspaceIconRect.width > 0 {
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
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
                .offset(x: anchorX, y: bubbleY)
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

    @ViewBuilder
    private func applySheetAndAlertModifiers<Content: View>(_ content: Content) -> some View {
        content
        .sheet(isPresented: $showManualInput) {
            ManualPairingSheet { info in
                startPairing(info: info)
            }
        }
        .sheet(isPresented: $showQRScanner) {
            QRScannerView { info in
                startPairing(info: info)
            }
        }
        .sheet(isPresented: $showSettings, onDismiss: {
            settingsInitialDestination = nil
            if pendingAddGatewayAfterSettings {
                pendingAddGatewayAfterSettings = false
                openAddGatewayFlow()
            }
            if settings.isPaired && !settings.isDemoMode {
                versionGuard.checkIfNeeded(force: false, allowAlert: false)
            }
        }) {
            SettingsSheet(
                linkMonitor: viewModel.linkMonitor,
                initialDestination: settingsInitialDestination,
                onAddGateway: {
                    pendingAddGatewayAfterSettings = true
                },
                onUpstreamLaunched: {
                    Task { await viewModel.fetchConversations(isBackgroundPoll: false) }
                }
            )
            .presentationDragIndicator(.visible)
        }
        .sheet(isPresented: $showNewConversation, onDismiss: {
            if let item = pendingCreatedConversation {
                pendingCreatedConversation = nil
                navigationPath = [item]
            }
        }) {
            NewConversationSheet(onSelectProject: { project in
                let session = CacheManager.shared.createLocalDraftSession(project: project)
                pendingCreatedConversation = session.toConversationItem()
                showNewConversation = false
            })
            .presentationDragIndicator(.visible)
        }
        .sheet(isPresented: $showAccountQuota) {
            AccountQuotaSheet(
                quotaResponse: $viewModel.quotaResponse,
                tokenHistory: viewModel.tokenHistory,
                isLoadingTokenHistory: viewModel.isLoadingTokenHistory,
                onLoadTokenHistory: { force in
                    await viewModel.fetchTokenHistory(force: force)
                },
                onSwitch: { id in
                    try await viewModel.switchCockpitAccount(id: id)
                },
                onClaimBankedReset: { resetId, requestId in
                    try await viewModel.claimBankedQuotaReset(resetId: resetId, requestId: requestId)
                },
                onRefresh: {
                    try await viewModel.refreshCockpitQuotas(lazy: false)
                },
                onLazyRefresh: {
                    await viewModel.lazyRefreshCockpitQuotas()
                },
                onAppearFetch: {
                    await viewModel.fetchQuotas(force: true)
                },
                enableSwitchButton: true,
                initialTab: accountQuotaInitialTab
            )
            .presentationDragIndicator(.visible)
        }
        .sheet(isPresented: $showBackgroundTasksSheet) {
            McpSkillsSheet(
                initialTab: .tasks,
                currentConversationId: navigationPath.last?.id,
                onSelectConversation: { targetId in
                    openConversationById(targetId)
                },
                onTasksChanged: { updated in
                    viewModel.updateGlobalBackgroundTasks(updated)
                }
            )
            .presentationDetents([.large])
            .presentationDragIndicator(.visible)
        }
        .sheet(isPresented: $showArchivedModalSheet) {
            ArchivedConversationsModalSheet(
                viewModel: viewModel,
                onOpenConversation: { item in
                    showArchivedModalSheet = false
                    DispatchQueue.main.asyncAfter(deadline: .now() + 0.12) {
                        openConversation(item)
                    }
                }
            )
            .presentationDetents([.large])
            .presentationDragIndicator(.visible)
        }
        .alert("重命名会话", isPresented: $showRenameAlert) {
            TextField("输入新标题", text: $renameText)
            Button("取消", role: .cancel) {}
            Button("保存") {
                if let item = conversationToRename {
                    Task {
                        await viewModel.renameConversation(item: item, newTitle: renameText)
                    }
                }
            }
        }
        .alert(String(localized: "确定归档此项目吗？"), isPresented: $showArchiveProjectAlert) {
            Button(String(localized: "取消"), role: .cancel) {
                pendingArchiveProjectId = nil
            }
            Button(String(localized: "归档项目")) {
                if let pid = pendingArchiveProjectId {
                    pendingArchiveProjectId = nil
                    Task { _ = await viewModel.setProjectArchived(projectId: pid, archived: true) }
                }
            }
        } message: {
            Text(String(localized: "归档后该项目将移入「已归档项目」，随时可取消归档恢复。"))
        }
        .sheet(item: $conversationToMoveProject) { target in
            MoveConversationToProjectSheet(
                conversation: target,
                onSelectProjectId: { targetPid in
                    conversationToMoveProject = nil
                    Task { _ = await viewModel.moveConversationToProject(item: target, targetProjectId: targetPid) }
                }
            )
            .presentationDetents([.medium, .large])
            .presentationDragIndicator(.visible)
        }
        .alert("重命名主机", isPresented: $showGatewayRenameAlert) {
            TextField("输入主机名称", text: $gatewayRenameText)
            Button("取消", role: .cancel) {
                gatewayToRename = nil
            }
            Button("保存") {
                if let target = gatewayToRename {
                    GatewayProfileStore.shared.renameProfile(id: target.id, newName: gatewayRenameText)
                }
                gatewayToRename = nil
            }
        }
        .alert("移除主机", isPresented: $showGatewayRemoveAlert) {
            Button("取消", role: .cancel) {
                gatewayToRemove = nil
            }
            Button("移除", role: .destructive) {
                if let target = gatewayToRemove {
                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                    if target.id == GatewayProfileStore.shared.activeProfileId {
                        let hasRemaining = settings.unpairActiveProfile()
                        if !hasRemaining {
                            handleAllGatewaysCleared()
                        }
                    } else {
                        GatewayProfileStore.shared.removeProfile(id: target.id)
                    }
                }
                gatewayToRemove = nil
            }
        } message: {
            if let target = gatewayToRemove {
                Text(String(localized: "确定移除「\(target.resolvedDisplayName)」吗？将通知该网关解绑此设备并清除该主机的本地缓存。"))
            }
        }
        .alert("提示", isPresented: Binding(
            get: { viewModel.errorMessage != nil && !viewModel.conversations.isEmpty },
            set: { if !$0 { viewModel.errorMessage = nil } }
        )) {
            Button("确定") { viewModel.errorMessage = nil }
        } message: {
            if let msg = viewModel.errorMessage {
                Text(msg)
            }
        }
        .confirmationDialog(
            "确认配对网关",
            isPresented: $showPairingConfirm,
            titleVisibility: .visible
        ) {
            Button("配对") {
                Task { await confirmPendingPairing() }
            }
            Button("取消", role: .cancel) {
                pendingPairing = nil
            }
        } message: {
            Text(pendingPairingConfirmText)
        }
        .alert("配对失败", isPresented: Binding(
            get: { pairingErrorMessage != nil },
            set: { if !$0 { pairingErrorMessage = nil } }
        )) {
            Button("确定") { pairingErrorMessage = nil }
        } message: {
            if let msg = pairingErrorMessage {
                Text(msg)
            }
        }
        .alert("请先配对电脑网关", isPresented: $showQuickActionUnpairedAlert) {
            if showQuickActionUnpairedAlert && AVCaptureDevice.authorizationStatus(for: .video) != .restricted {
                Button("扫码配对") {
                    showQRScanner = true
                }
            }
            Button("粘贴或手动配对") {
                showManualInput = true
            }
            Button("取消", role: .cancel) {}
        } message: {
            Text("配对电脑网关（或进入演示模式）后，即可从桌面长按图标快速发起对话、拍照或扫描文稿。")
        }
        .alert(
            String(localized: "电脑端网关版本落后"),
            isPresented: Binding(
                get: { versionGuard.shouldPresentAlert && versionGuard.activeMismatch != nil },
                set: { shown in
                    if !shown {
                        versionGuard.shouldPresentAlert = false
                    }
                }
            )
        ) {
            Button(String(localized: "前往升级")) {
                let mismatch = versionGuard.activeMismatch
                let targetProfileId = mismatch?.profileId
                    ?? GatewayProfileStore.shared.profile(matchingGatewayId: mismatch?.gatewayId)?.id
                    ?? GatewayProfileStore.shared.activeProfileId
                versionGuard.dismissAlertForNavigation()
                if let targetProfileId,
                   targetProfileId != GatewayProfileStore.shared.activeProfileId {
                    _ = GatewaySwitcher.shared.switchTo(
                        profileId: targetProfileId,
                        currentConversations: viewModel.conversations,
                        showToast: true
                    )
                }
                settingsInitialDestination = .hostUpdates(profileId: targetProfileId)
                showSettings = true
            }
            Button(String(localized: "稍后再说（24小时后提醒）"), role: .cancel) {
                versionGuard.snooze24Hours()
            }
            Button(String(localized: "此版本不再提醒")) {
                versionGuard.muteCurrentMismatch()
            }
        } message: {
            if let m = versionGuard.activeMismatch {
                let hostPart = m.gatewayName.isEmpty ? "" : "\(m.gatewayName) · "
                let clientDisp = m.isClientBeta && !m.clientVersion.contains("-")
                    ? "v\(m.clientVersion) (Beta)"
                    : "v\(m.clientVersion)"
                Text(String(localized: "\(hostPart)当前网关 v\(m.gatewayVersion) 低于手机端 \(clientDisp)。版本不匹配可能导致部分新功能缺失或接口异常，建议升级电脑端 mgy 网关。"))
            }
        }
    }

    @ViewBuilder
    private func applyLifecycleAndRoutingModifiers<Content: View>(_ content: Content) -> some View {
        applyShareAndRoutingModifiers(applyLifecycleModifiers(content))
    }

    @ViewBuilder
    private func applyLifecycleModifiers<Content: View>(_ content: Content) -> some View {
        content
        .onAppear {
            DiagnosticLogStore.shared.setCurrentScreen("ConversationList")
            versionGuard.canPresentAlertProvider = {
                !hasBlockingModalPresented
                    && Self.activePresentedViewController() == nil
                    && !PushNotificationManager.shared.hasBlockingModalPresented
            }
            // Defer initial cache reload & service startup onto the next VSync so `.onAppear`
            // never mutates root `ConversationListView` / `NavigationStack` state inside the
            // same frame as SwiftUI's initial NavigationRequestObserver pass.
            lifecycleCoalescer.schedule {
                lifecycleCoalescer.markAppearHandled()
                handleListAppear()
                if settings.isPaired && !settings.isDemoMode {
                    versionGuard.checkIfNeeded(force: false, allowAlert: true)
                }
            }
        }
        .onChange(of: navigationPath) { oldPath, newPath in
            if newPath.count > oldPath.count {
                NavigationPopWorkaround.cancelActivePopTransition()
            }
            let viewingId = newPath.last?.id
            PushNotificationManager.shared.activeViewingCascadeId = viewingId
            if let viewingId, !viewingId.isEmpty {
                PushNotificationManager.shared.clearDeliveredNotifications(for: viewingId)
            }
            let isPopToRoot = (viewingId == nil || viewingId?.isEmpty == true) && !oldPath.isEmpty
            // Resolve promoted cascadeId synchronously before ChatSessionStore's 250ms unmount grace evicts it.
            let poppedCascadeId: String? = {
                guard isPopToRoot, !usesSplitLayout, let popped = oldPath.last else {
                    return nil
                }
                let promotedId = chatSessionStore.peek(sessionKey: popped.id)?.viewModel.cascadeId
                let candidate = (promotedId?.isEmpty == false ? promotedId : nil) ?? popped.id
                return candidate.isEmpty ? nil : candidate
            }()
            let returnedCandidate: String? = viewModel.isGroupedByWorkspace ? nil : poppedCascadeId
            if isPopToRoot && !hasBlockingModalPresented {
                DiagnosticLogStore.shared.setCurrentScreen("ConversationList")
            }
            // Defer ConversationListView @State / ViewModel mutations past `NavigationStack`
            // pop/push transitions (full ~0.42s settle window on compact pop-to-root, 1 VSync
            // otherwise) so `List` / `UpdateCoalescingCollectionView` updates never collide with
            // UIKit's `_UINavigationParallaxTransition` pre-layout pass or `glassEffect()`.
            let settleDelay: CFTimeInterval = (isPopToRoot && !usesSplitLayout) ? 0.42 : 0
            navPathCoalescer.schedule(debounce: settleDelay) {
                guard navigationPath.last?.id == viewingId else { return }
                if !usesSplitLayout {
                    if !newPath.isEmpty {
                        // Compact iPhone pushed into ChatView: pause the home list's /gateway/events WS & safety poll
                        // so only the active conversation's /gateway/cascade/stream WS keeps the radio awake.
                        viewModel.stopAutoRefresh()
                    } else if !oldPath.isEmpty && settings.isPaired {
                        viewModel.startAutoRefresh()
                        Task { await viewModel.refreshAfterReturningFromChat(cascadeId: poppedCascadeId) }
                    }
                }
                if let viewingId, !viewingId.isEmpty {
                    if suppressNextReturnedHighlight {
                        suppressNextReturnedHighlight = false
                    }
                    if lastReturnedConversationID != nil {
                        lastReturnedConversationID = nil
                    }
                    dismissHomeDiscoveryTooltips()
                } else if !oldPath.isEmpty {
                    if suppressNextReturnedHighlight {
                        suppressNextReturnedHighlight = false
                    } else if !usesSplitLayout, !viewModel.isGroupedByWorkspace, let candidate = returnedCandidate {
                        if lastReturnedConversationID != candidate {
                            lastReturnedConversationID = candidate
                        }
                    }
                    if !hasBlockingModalPresented {
                        // 用户看完刚跑完的会话后心满意足返回列表页：顺势承接未过期的爽点窗口
                        AppReviewManager.shared.flushPendingPromptIfReady(delay: 0.9)
                        scheduleHomeDiscoveryTooltipIfNeeded()
                    }
                }
            }
        }
        .onChange(of: viewModel.conversations.count) { _, newCount in
            if newCount > 0 {
                scheduleHomeDiscoveryTooltipIfNeeded()
            }
        }
        .onChange(of: hasBlockingModalPresented) { oldBlocked, isBlocked in
            PushNotificationManager.shared.hasBlockingModalPresented = isBlocked
            if isBlocked {
                NavigationPopWorkaround.cancelActiveTransition()
                dismissHomeDiscoveryTooltips()
            } else if oldBlocked && navigationPath.isEmpty {
                // 额度/分享等 Sheet 关闭回到安静列表页时，顺势承接挂起的高爽点弹窗（如 Token 报告导出）
                AppReviewManager.shared.flushPendingPromptIfReady(delay: 0.9) {
                    PushNotificationManager.shared.activeViewingCascadeId == nil
                        && !PushNotificationManager.shared.hasBlockingModalPresented
                }
            }
        }
        .onDisappear {
            viewModel.stopAutoRefresh()
        }
        .onChange(of: scenePhase) { _, newPhase in
            if newPhase == .active {
                lifecycleCoalescer.schedule {
                    // Skip immediate duplicate foreground churn right after cold-launch `handleListAppear`.
                    if lifecycleCoalescer.elapsedSinceAppearHandled < 0.6 {
                        return
                    }
                    handleAppDidBecomeActive()
                }
            } else if newPhase == .background {
                viewModel.stopAutoRefresh()
            }
        }
        .onReceive(NotificationCenter.default.publisher(for: .deviceTokenRevoked)) { notif in
            handleTokenRevoked(notif)
        }
        .onReceive(NotificationCenter.default.publisher(for: .didSwitchGatewayProfile)) { _ in
            handleDidSwitchGatewayProfile()
        }
        .onReceive(NotificationCenter.default.publisher(for: .conversationDraftChanged)) { _ in
            draftsVersion += 1
        }
        .onReceive(NotificationCenter.default.publisher(for: .conversationDraftDeleted)) { notif in
            draftsVersion += 1
            if let draftId = notif.object as? String {
                viewModel.conversations.removeAll(where: { $0.id == draftId })
            }
            viewModel.reloadFromCache()
        }
        .onReceive(NotificationCenter.default.publisher(for: .openNotificationRoute)) { notif in
            if let route = notif.object as? PushNotificationManager.NotificationRoute {
                handleNotificationRoute(route)
            }
        }
        .onReceive(NotificationCenter.default.publisher(for: .openConversationFromTaskCenter)) { notif in
            if let targetId = notif.object as? String {
                openConversationById(targetId)
            }
        }
        .onReceive(NotificationCenter.default.publisher(for: .openConversationById)) { notif in
            if let targetId = notif.object as? String, !targetId.isEmpty {
                openConversationById(targetId)
            }
        }
        .onReceive(NotificationCenter.default.publisher(for: .startNewSessionForWorkspace)) { notif in
            dismissAllModals()
            let wsName = (notif.object as? String) ?? ""
            let cachedProjects = ProjectCacheManager.shared.loadProjects()
            let project = cachedProjects.first(where: { !$0.isPureChat && ($0.name == wsName || $0.displayName == wsName) }) ?? ProjectItem.pureChat
            let session = CacheManager.shared.createLocalDraftSession(project: project)
            navigationPath = [session.toConversationItem()]
        }
    }

    @ViewBuilder
    private func applyShareAndRoutingModifiers<Content: View>(_ content: Content) -> some View {
        content
        .onReceive(NotificationCenter.default.publisher(for: .requestAddGatewayFromSettings)) { _ in
            guard settings.isPaired && !settings.isDemoMode else { return }
            openAddGatewayFlow()
        }
        .onReceive(NotificationCenter.default.publisher(for: .startAutomationPromptSession)) { _ in
            let hadModal = dismissAllModals()
            NotificationCenter.default.post(name: .dismissAllPresentedModals, object: nil)
            let automationCmd = SlashCommandOption(
                name: "automation",
                title: "automation",
                description: String(localized: "交互式创建定时自动化任务"),
                icon: "schedule",
                kind: "skill"
            )
            let session = CacheManager.shared.createLocalDraftSession(
                project: .pureChat,
                draftText: String(localized: "引导我创建一个定时自动化任务"),
                draftSlashCommands: [automationCmd]
            )
            let item = session.toConversationItem()
            if hadModal {
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.18) {
                    navigationPath = [item]
                }
            } else {
                navigationPath = [item]
            }
        }
        .onReceive(NotificationCenter.default.publisher(for: .gatewaySelfUpdateReconnected)) { _ in
            guard AppSettings.shared.isPaired, !AppSettings.shared.isDemoMode else { return }
            Task {
                await viewModel.retrySync()
            }
        }
        .onReceive(NotificationCenter.default.publisher(for: .startGatewayUpgradeAgentSession)) { notif in
            let promptText = (notif.object as? String)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            guard !promptText.isEmpty else { return }
            let hadModal = dismissAllModals()
            NotificationCenter.default.post(name: .dismissAllPresentedModals, object: nil)
            let session = CacheManager.shared.createLocalDraftSession(
                project: .pureChat,
                draftText: promptText
            )
            let item = session.toConversationItem()
            if hadModal {
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.22) {
                    navigationPath = [item]
                }
            } else {
                navigationPath = [item]
            }
        }
        .onOpenURL { url in
            if url.isFileURL {
                handleSharedFile(url)
            } else {
                handleDeepLink(url)
            }
        }
        .onChange(of: settings.conversationListOrder) { _, _ in
            conversationDragState.reset()
            viewModel.refreshConversationOrder()
            viewModel.handleLocalOrderModeChanged()
        }
        .onChange(of: settings.groupConversationsByWorkspace) { _, newValue in
            conversationDragState.reset()
            if newValue {
                lastReturnedConversationID = nil
            }
            if !newValue && workspaceDrawer.isPresented {
                workspaceDrawer.close(animated: false)
            }
        }
        .onChange(of: usesSplitLayout) { _, isSplit in
            NavigationPopWorkaround.cancelActiveTransition()
            splitSearchFocusTask?.cancel()
            splitSearchFocusTask = nil
            pendingSplitSearchFocus = false
            if isSplit {
                lastReturnedConversationID = nil
                isCompactSearchPresented = false
            } else {
                isSplitSearchFocused = false
            }
        }
        .onChange(of: settings.showHomeStatusFilterBar) { _, newValue in
            if !newValue && viewModel.selectedStatusFilter != .all {
                viewModel.selectedStatusFilter = .all
            }
        }
        .onChange(of: settings.selectedQuotaBucket) { _, _ in
            viewModel.publishQuotaToWidget()
        }
        .sheet(isPresented: $shareInbox.showSheet, onDismiss: {
            if let item = pendingShareItem {
                pendingShareItem = nil
                navigationPath = [item]
                shareInbox.notifyDeliveryReady()
            } else if shareInbox.hasPendingDeliveries {
                shareInbox.notifyDeliveryReady()
            }
        }) {
            ShareTargetSheet(
                inbox: shareInbox,
                conversations: viewModel.conversations,
                currentConversationId: navigationPath.last?.id,
                onSelectProject: { project in
                    let session = CacheManager.shared.createLocalDraftSession(project: project)
                    let item = session.toConversationItem()
                    pendingShareItem = item
                    shareInbox.deliver(to: item.id, notifyImmediately: false)
                },
                onSelectConversation: { item in
                    // Already open: the chat picks the files up itself; otherwise open it after the sheet closes.
                    let isAlreadyOpen = (navigationPath.last?.id == item.id)
                    if !isAlreadyOpen {
                        pendingShareItem = item
                    }
                    shareInbox.deliver(to: item.id, notifyImmediately: isAlreadyOpen)
                }
            )
        }
        .overlay(alignment: .bottom) {
            if shareInbox.hasStagedContent && !shareInbox.showSheet && navigationPath.isEmpty && settings.isPaired {
                // Sits above the bottom search capsule (centered), drawn with the native glass effect.
                // When iPhone Duo places the search button in the vertical side bar, or on iOS 18 iPhone
                // where system search sits at the top navigation bar, sit closer to the bottom edge.
                SharePendingDeliveryPill(
                    fileCount: shareInbox.files.count,
                    hasSharedText: !(shareInbox.sharedText?.isEmpty ?? true),
                    usesSplitLayout: usesSplitLayout
                ) {
                    shareInbox.showSheet = true
                }
            }
        }
    }
    
    // MARK: - Layout (compact stack / wide split)
    
    /// Two-column split requires both a regular horizontal size class and enough width (>= 700 pt)
    /// so sidebar + chat never crush on narrower regular canvases (such as iPhone Duo inner portrait 669 pt
    /// or narrow multitasking windows).
    private var usesSplitLayout: Bool {
        horizontalSizeClass == .regular && (layoutGeometry.width == 0 || layoutGeometry.width >= 700)
    }

    private struct SplitColumnMetrics {
        let sidebarWidth: CGFloat
        let hingeGapWidth: CGFloat
    }

    private var splitColumnMetrics: SplitColumnMetrics {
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
    
    private var selectedConversationID: String? { navigationPath.last?.id }
    
    /// Opens a conversation: replaces the detail on iPad, pushes on iPhone.
    private func compatBanner(_ text: String) -> some View {
        HStack(alignment: .top, spacing: 10) {
            Image(systemName: "exclamationmark.triangle.fill")
                .font(.system(size: 14, weight: .semibold))
                .foregroundColor(.red)
                .padding(.top, 2)
            Text(text)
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
    
    @ViewBuilder
    private func reorderableConversationCard(
        _ item: ConversationItem,
        isFirstPeekCard: Bool,
        isInWorkspaceFolder: Bool,
        hasDraft: Bool,
        peerIndex: Int,
        peerCount: Int
    ) -> some View {
        let canManualMove = !item.isSideQuestion && !item.isDraft && viewModel.canReorderConversations && peerCount >= 2
        let card = conversationCard(for: item, isInWorkspaceFolder: isInWorkspaceFolder, precomputedHasDraft: hasDraft)
            .modifier(FirstCardPeekOffsetModifier(state: firstCardPeekState, isEnabled: isFirstPeekCard))
            .contentShape(Rectangle())
            .contentShape(.contextMenuPreview, RoundedRectangle(cornerRadius: 14, style: .continuous))
            .onTapGesture {
                swipedBranchChildId = nil
                openConversation(item)
            }
            .modifier(RowActions(
                isSplit: usesSplitLayout,
                item: item,
                onTogglePin: item.isSideQuestion ? nil : {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    viewModel.togglePin(item: item)
                },
                onToggleMute: (item.isDraft || item.isSideQuestion) ? nil : {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    viewModel.toggleMute(item: item)
                },
                onMoveToTop: (canManualMove && peerIndex > 0) ? { viewModel.moveConversationToTop(item) } : nil,
                onMoveUp: (canManualMove && peerIndex > 0) ? { viewModel.moveConversation(item, down: false) } : nil,
                onMoveDown: (canManualMove && (peerIndex + 1) < peerCount) ? { viewModel.moveConversation(item, down: true) } : nil,
                onRename: item.isSideQuestion ? nil : {
                    conversationToRename = item
                    renameText = item.title
                    showRenameAlert = true
                },
                onMoveToProject: (!item.isDraft && !item.isSideQuestion) ? {
                    conversationToMoveProject = item
                } : nil,
                onArchive: item.isSideQuestion ? nil : {
                    presentRowConfirmation(.archive(item))
                },
                onToggleUnread: (!item.isDraft && !item.isArchived && !item.status.needsAction && !item.status.isError && !item.isWorking) ? {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    let targetUnread = !item.isUnread
                    Task { await viewModel.setConversationUnread(for: item, unread: targetUnread) }
                } : nil,
                onToggleIgnoreAttention: (settings.useFloatingComposer && (item.status.isError || item.status.needsAction || item.attentionDismissed)) ? {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    let shouldRestore = item.attentionDismissed && !item.status.isError && !item.status.needsAction
                    Task { await viewModel.dismissAttention(for: item, restore: shouldRestore) }
                } : nil,
                onCopyId: {
                    copyConversationId(item.id)
                },
                onDelete: {
                    presentRowConfirmation(.delete(item))
                }
            ))
        let canDrag = viewModel.canDragReorderConversations && !item.isDraft && peerCount >= 2
        ConversationOrderDrop(
            item: item,
            canReorder: canDrag,
            dragState: conversationDragState,
            card: card,
            onDropConversation: { source, after in
                viewModel.moveConversation(source.id, relativeTo: item, after: after, gatewayEpoch: source.epoch)
            },
            onMove: { down in
                viewModel.moveConversation(item, down: down)
            }
        )
    }

    private var hasBlockingModalPresented: Bool {
        showSettings
            || showAccountQuota
            || showBackgroundTasksSheet
            || showNewConversation
            || showQRScanner
            || showManualInput
            || shareInbox.showSheet
            || showEasterEgg
    }

    private static func activeRootViewController() -> UIViewController? {
        UIApplication.shared.connectedScenes
            .compactMap { $0 as? UIWindowScene }
            .first(where: { $0.activationState == .foregroundActive })?
            .windows.first(where: \.isKeyWindow)?.rootViewController
        ?? UIApplication.shared.connectedScenes
            .compactMap { $0 as? UIWindowScene }
            .flatMap(\.windows)
            .first(where: \.isKeyWindow)?.rootViewController
    }

    private static func activePresentedViewController() -> UIViewController? {
        guard let presented = activeRootViewController()?.presentedViewController,
              !presented.isBeingDismissed else { return nil }
        return presented
    }

    private static func dismissRemainingPresentedViewControllerIfNeeded(matching target: UIViewController) {
        let targetID = ObjectIdentifier(target)
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.08) {
            guard let root = activeRootViewController(),
                  let current = root.presentedViewController,
                  ObjectIdentifier(current) == targetID,
                  !current.isBeingDismissed else { return }
            root.dismiss(animated: true)
        }
    }

    @discardableResult
    private func dismissAllModals(excludingQuota: Bool = false, excludingNewConversation: Bool = false) -> Bool {
        var hadModal = false
        if showSettings { showSettings = false; hadModal = true }
        if !excludingQuota && showAccountQuota { showAccountQuota = false; hadModal = true }
        if showBackgroundTasksSheet { showBackgroundTasksSheet = false; hadModal = true }
        if !excludingNewConversation && showNewConversation {
            pendingCreatedConversation = nil
            showNewConversation = false
            hadModal = true
        }
        if showQRScanner { showQRScanner = false; hadModal = true }
        if showManualInput { showManualInput = false; hadModal = true }
        if shareInbox.showSheet {
            pendingShareItem = nil
            shareInbox.showSheet = false
            hadModal = true
        }
        if showEasterEgg { showEasterEgg = false; hadModal = true }
        if workspaceDrawer.isPresented {
            workspaceDrawer.close(animated: false)
            hadModal = true
        }
        if gatewayPickerState.isPresented { gatewayPickerState.dismiss() }
        showGatewayRenameAlert = false
        showGatewayRemoveAlert = false
        showRenameAlert = false
        if pendingRowConfirmation != nil {
            hadModal = true
        }
        clearRowConfirmation()
        pendingPairingPromptTask?.cancel()
        pendingPairingPromptTask = nil
        showPairingConfirm = false
        showQuickActionUnpairedAlert = false
        pendingPairing = nil

        NotificationCenter.default.post(name: .dismissAllPresentedModals, object: nil)
        let shouldSkipPresentedDismiss = (excludingQuota && showAccountQuota) || (excludingNewConversation && showNewConversation)
        if !shouldSkipPresentedDismiss {
            if let existingPresented = Self.activePresentedViewController() {
                hadModal = true
                Self.dismissRemainingPresentedViewControllerIfNeeded(matching: existingPresented)
            }
        }
        return hadModal
    }

    private func switchGatewayIfNeeded(gatewayId: String?, fallbackCascadeId: String? = nil) {
        let store = GatewayProfileStore.shared
        var targetProfileId: String? = nil
        if let gw = gatewayId?.trimmingCharacters(in: .whitespacesAndNewlines), !gw.isEmpty,
           let matched = store.profile(matchingGatewayId: gw) {
            targetProfileId = matched.id
        } else if let cid = fallbackCascadeId, !cid.isEmpty, store.hasMultipleGateways {
            targetProfileId = store.profileId(containingCachedCascade: cid)
        }
        if let targetId = targetProfileId, targetId != store.activeProfileId {
            _ = GatewaySwitcher.shared.switchTo(
                profileId: targetId,
                currentConversations: viewModel.conversations,
                showToast: true
            )
        }
    }

    private func handleNotificationRoute(_ route: PushNotificationManager.NotificationRoute) {
        PushNotificationManager.shared.clearPendingRouteIfMatching(route)
        switch route {
        case .cascade(let targetId, let gatewayId):
            switchGatewayIfNeeded(gatewayId: gatewayId, fallbackCascadeId: targetId)
            openConversationById(targetId)
        case .quota(let gatewayId):
            switchGatewayIfNeeded(gatewayId: gatewayId)
            openAccountQuotaSheet()
        case .deepLink(let url):
            handleDeepLink(url)
        }
    }

    private func openAccountQuotaSheet(initialTab: Int = 0) {
        guard settings.isPaired else { return }
        accountQuotaInitialTab = initialTab
        PushNotificationManager.shared.clearPendingRouteIfMatching(.quota())
        if showAccountQuota {
            Task {
                await viewModel.fetchQuotas(force: true)
                if initialTab == 1 {
                    await viewModel.fetchTokenHistory(force: false)
                }
            }
            return
        }
        let hadOtherModal = dismissAllModals(excludingQuota: true)
        if hadOtherModal {
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.38) {
                guard settings.isPaired else { return }
                showAccountQuota = true
            }
        } else {
            showAccountQuota = true
        }
        Task {
            await viewModel.fetchQuotas(force: true)
            if initialTab == 1 {
                await viewModel.fetchTokenHistory(force: false)
            }
        }
    }

    private func resolveParentConversationItem(for item: ConversationItem) -> ConversationItem? {
        guard item.isSideQuestion,
              let parentId = item.branchParentId?.trimmingCharacters(in: .whitespacesAndNewlines),
              !parentId.isEmpty,
              parentId != item.id else {
            return nil
        }
        if let found = viewModel.conversations.first(where: { $0.id == parentId }) {
            return found
        }
        if let cached = CacheManager.shared.loadConversations().first(where: { $0.id == parentId }) {
            return cached
        }
        return ConversationItem(
            id: parentId,
            title: (item.branchParentTitle?.isEmpty == false ? item.branchParentTitle! : String(localized: "会话详情")),
            status: .idle,
            stepCount: 0,
            workspaceName: item.workspaceName,
            lastModified: item.lastModified
        )
    }

    private func openConversation(_ item: ConversationItem, includeSideQuestionParent: Bool = false) {
        if lastReturnedConversationID != nil {
            lastReturnedConversationID = nil
        }
        if suppressNextReturnedHighlight {
            suppressNextReturnedHighlight = false
        }
        dismissHomeDiscoveryTooltips()
        if usesSplitLayout {
            if !(navigationPath.count == 1 && navigationPath.first?.id == item.id) {
                navigationPath = [item]
            }
        } else if includeSideQuestionParent,
                  let parentItem = resolveParentConversationItem(for: item),
                  navigationPath.last?.id != parentItem.id {
            navigationPath = [parentItem, item]
        } else {
            if navigationPath.last?.id == item.id {
                return
            }
            navigationPath.append(item)
        }
    }

    private func popTopConversationSafely() {
        guard !navigationPath.isEmpty else { return }
        NavigationPopWorkaround.performPop(usesSplitLayout: usesSplitLayout) {
            navigationPath.removeLast()
        }
    }

    private func clearNavigationPathSafely() {
        guard !navigationPath.isEmpty else { return }
        NavigationPopWorkaround.performPop(
            usesSplitLayout: usesSplitLayout,
            animateVisualFallback: false
        ) {
            navigationPath = []
        }
    }

    private func handleDidSwitchGatewayProfile() {
        dismissAllModals()
        conversationDragState.reset()
        if !navigationPath.isEmpty { suppressNextReturnedHighlight = true }
        lastReturnedConversationID = nil
        clearNavigationPathSafely()
        chatSessionStore.clearAll()
        AIAssistManager.shared.resetForGatewaySwitch()
        versionGuard.resetForGatewaySwitch()
        viewModel.resetForGatewaySwitch()
        workbenchChromePinState.reset()
        scrollToTopToken += 1
        gatewaySwitchRefreshTask?.cancel()
        let switchEpoch = GatewayRuntimeState.shared.epoch
        let switchProfileId = GatewayProfileStore.shared.activeProfileId
        gatewaySwitchRefreshTask = Task {
            async let projects = ProjectCacheManager.shared.fetchAndCacheProjects()
            async let workflows: Void = WorkflowTemplateStore.shared.refresh()
            async let launchpad: Void = LaunchpadShortcutsStore.shared.refresh()
            async let mcp: Void = CacheManager.shared.fetchAndCacheMcpAndSkills()
            async let aiAssist: Void = AIAssistManager.shared.fetchStatus()
            async let drafts: Void = RoamingDraftSyncManager.shared.pullIncrementalIfPaired(force: true)
            _ = await (projects, workflows, launchpad, mcp, aiAssist, drafts)
            guard !Task.isCancelled,
                  GatewayRuntimeState.shared.epoch == switchEpoch,
                  GatewayProfileStore.shared.activeProfileId == switchProfileId else {
                return
            }
            versionGuard.checkIfNeeded(force: true, allowAlert: true)
        }
    }

    private func openConversationById(_ targetId: String) {
        let trimmedId = targetId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmedId.isEmpty, settings.isPaired else { return }
        PushNotificationManager.shared.clearPendingRouteIfMatching(.cascade(cascadeId: trimmedId))
        dismissAllModals()

        if navigationPath.last?.id == trimmedId {
            return
        }

        let targetItem: ConversationItem
        if let found = viewModel.conversations.first(where: { $0.id == trimmedId }) {
            targetItem = found
        } else if let draft = CacheManager.shared.getLocalDraftSession(id: trimmedId)?.toConversationItem() {
            targetItem = draft
        } else if let cached = CacheManager.shared.loadConversations().first(where: { $0.id == trimmedId }) {
            targetItem = cached
        } else {
            let taskMeta = viewModel.globalBackgroundTasks.first(where: { $0.conversationId == trimmedId })
            targetItem = ConversationItem(
                id: trimmedId,
                title: taskMeta?.conversationTitle ?? String(localized: "会话详情"),
                status: .running,
                stepCount: 1,
                workspaceName: taskMeta?.workspaceName ?? "",
                lastModified: Date()
            )
        }
        if usesSplitLayout {
            navigationPath = [targetItem]
        } else if let existingIdx = navigationPath.firstIndex(where: { $0.id == trimmedId }) {
            let trimmed = Array(navigationPath.prefix(through: existingIdx))
            NavigationPopWorkaround.performPop(usesSplitLayout: usesSplitLayout) {
                navigationPath = trimmed
            }
        } else if targetItem.isSideQuestion,
                  let parentId = targetItem.branchParentId,
                  navigationPath.last?.id == parentId {
            navigationPath.append(targetItem)
        } else if let parentItem = resolveParentConversationItem(for: targetItem) {
            navigationPath = [parentItem, targetItem]
        } else {
            navigationPath = [targetItem]
        }
    }

    private var globalBackgroundTasksCapsule: some View {
        let count = viewModel.globalBackgroundTasks.count
        let daemonCount = viewModel.globalBackgroundTasks.filter(\.isDaemon).count
        return Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            showBackgroundTasksSheet = true
        } label: {
            HStack(spacing: 8) {
                Image(systemName: "terminal.fill")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundColor(.indigo)

                Text(daemonCount > 0
                     ? (daemonCount == 1
                        ? String(localized: "\(count) 个后台任务运行中（1 个常驻）", locale: AppUILanguage.westernDigitLocale)
                        : String(localized: "\(count) 个后台任务运行中（\(daemonCount) 个常驻）", locale: AppUILanguage.westernDigitLocale))
                     : (count == 1
                        ? String(localized: "1 个后台任务运行中")
                        : String(localized: "\(count) 个后台任务运行中", locale: AppUILanguage.westernDigitLocale)))
                    .font(.system(size: 12, weight: .medium))
                    .foregroundColor(.primary)
                    .lineLimit(1)
                    .minimumScaleFactor(0.85)
                    .contentTransition(.numericText())
                    .animation(.spring(response: 0.35, dampingFraction: 0.8), value: count)
                    .animation(.spring(response: 0.35, dampingFraction: 0.8), value: daemonCount)

                Spacer(minLength: 4)

                HStack(spacing: 3) {
                    Text("管理")
                        .font(.system(size: 11.5, weight: .semibold))
                        .lineLimit(1)
                    Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                        .font(.system(size: 9.5, weight: .bold))
                }
                .fixedSize(horizontal: true, vertical: false)
                .layoutPriority(1)
                .foregroundColor(.indigo)
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 8)
            .background(Color(uiColor: .secondarySystemBackground))
            .clipShape(Capsule())
            .overlay(
                Capsule()
                    .stroke(Color.indigo.opacity(0.28), lineWidth: 0.8)
            )
        }
        .buttonStyle(.plain)
    }

    private func hiddenPendingApprovalCapsule(count: Int) -> some View {
        Button {
            clearWorkspaceFilter()
        } label: {
            HStack(spacing: 8) {
                Image(systemName: "exclamationmark.circle.fill")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundColor(.orange)

                Text(count == 1
                     ? String(localized: "其他工作区有 1 个待审批")
                     : String(localized: "其他工作区有 \(count) 个待审批", locale: AppUILanguage.westernDigitLocale))
                    .font(.system(size: 12, weight: .medium))
                    .foregroundColor(.primary)
                    .lineLimit(1)
                    .minimumScaleFactor(0.85)
                    .contentTransition(.numericText())

                Spacer(minLength: 4)

                HStack(spacing: 2) {
                    Text("查看")
                        .font(.system(size: 11.5, weight: .semibold))
                        .foregroundColor(.orange)
                        .lineLimit(1)
                    Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                        .font(.system(size: 9.5, weight: .bold))
                        .foregroundColor(.orange.opacity(0.85))
                }
                .fixedSize(horizontal: true, vertical: false)
                .layoutPriority(1)
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 8)
            .background(Color.orange.opacity(0.10))
            .clipShape(Capsule())
            .overlay(
                Capsule()
                    .stroke(Color.orange.opacity(0.32), lineWidth: 0.8)
            )
        }
        .buttonStyle(.plain)
    }
    
    private func toggleWorkspaceFilter(for item: ConversationItem) {
        DiscoveryTooltipStore.shared.markWorkspaceFilterUsed()
        dismissHomeDiscoveryTooltips()
        let target: ConversationListViewModel.WorkspaceFilter = item.isPureChat ? .chat : .workspace(item.workspaceName)
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        withAnimation(.spring(response: 0.34, dampingFraction: 0.86)) {
            if viewModel.selectedWorkspaceFilter == target {
                viewModel.selectedWorkspaceFilter = nil
            } else {
                viewModel.selectedWorkspaceFilter = target
            }
        }
    }

    private func selectConversationSortOrder(_ order: AppSettings.ConversationSortOrder) {
        dismissHomeDiscoveryTooltips()
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        settings.conversationSortOrder = order
    }

    private func dismissHomeDiscoveryTooltips() {
        if let task = homeTipTask {
            task.cancel()
            homeTipTask = nil
        }
        guard showWorkspaceFilterTip else { return }
        withAnimation(.easeOut(duration: 0.18)) {
            showWorkspaceFilterTip = false
        }
    }

    private func scheduleHomeDiscoveryTooltipIfNeeded() {
        guard settings.isPaired,
              !settings.isDemoMode,
              navigationPath.isEmpty,
              viewModel.selectedWorkspaceFilter == nil,
              viewModel.searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
              !showWorkspaceFilterTip else {
            return
        }
        let store = DiscoveryTooltipStore.shared
        guard store.isEligibleAfterOneDay(), !store.hasShownHomeTipThisSession else {
            return
        }
        let visibleCount = viewModel.filteredConversations.count
        let distinctWorkspaces = Set(viewModel.filteredConversations.map { $0.isPureChat ? "__chat__" : $0.workspaceName }).count
        let canWorkspaceTip = store.canShowWorkspaceFilterTip(
            distinctWorkspaceCount: distinctWorkspaces,
            conversationCount: visibleCount
        ) && firstCardWorkspaceIconRect.width > 0 && firstCardWorkspaceIconRect.minY > 60

        guard canWorkspaceTip else { return }

        homeTipTask?.cancel()
        homeTipTask = Task { @MainActor in
            try? await Task.sleep(nanoseconds: 750_000_000)
            guard !Task.isCancelled,
                  navigationPath.isEmpty,
                  viewModel.selectedWorkspaceFilter == nil,
                  viewModel.searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
                  !store.hasShownHomeTipThisSession else {
                return
            }
            if firstCardWorkspaceIconRect.width > 0 && firstCardWorkspaceIconRect.minY > 60 {
                store.markHomeTipShownThisSession()
                store.markWorkspaceFilterUsed()
                withAnimation(.spring(response: 0.36, dampingFraction: 0.78)) {
                    showWorkspaceFilterTip = true
                }
                try? await Task.sleep(nanoseconds: 5_500_000_000)
                guard !Task.isCancelled else { return }
                withAnimation(.easeOut(duration: 0.18)) {
                    showWorkspaceFilterTip = false
                }
            }
        }
    }

    private func selectWorkspaceFilter(_ filter: ConversationListViewModel.WorkspaceFilter) {
        if filter.isArchived {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            showArchivedModalSheet = true
            return
        }
        guard viewModel.selectedWorkspaceFilter != filter else { return }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        withAnimation(.spring(response: 0.34, dampingFraction: 0.86)) {
            viewModel.selectedWorkspaceFilter = filter
        }
    }

    private func clearWorkspaceFilter() {
        guard viewModel.selectedWorkspaceFilter != nil else { return }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        withAnimation(.spring(response: 0.34, dampingFraction: 0.86)) {
            viewModel.selectedWorkspaceFilter = nil
        }
    }

    private func startNewConversation(in section: ConversationListViewModel.WorkspaceSection) {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        viewModel.expandFolderIfCollapsed(section.id)
        if section.isPureChat {
            let session = CacheManager.shared.createLocalDraftSession(project: .pureChat)
            openConversation(session.toConversationItem())
            return
        }
        let cachedProjects = ProjectCacheManager.shared.loadProjects()
        let sectionURI = section.workspaceURI?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let sectionPID = section.projectID?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let hasSectionURI = !sectionURI.isEmpty
        let hasSectionPID = !sectionPID.isEmpty && sectionPID != "outside-of-project"
        let matched = cachedProjects.first(where: { proj in
            guard !proj.isPureChat else { return false }
            if hasSectionPID, proj.rawId == sectionPID { return true }
            if hasSectionURI, proj.uri == sectionURI { return true }
            return proj.name == section.workspaceName || proj.displayName == section.workspaceName
        }) ?? section.groups.compactMap(\.root.draftProject).first(where: { !$0.isPureChat })
        ?? ((hasSectionURI || hasSectionPID) ? ProjectItem(
            rawId: hasSectionPID ? sectionPID : nil,
            name: section.workspaceName,
            uri: sectionURI,
            path: hasSectionURI ? (URL(string: sectionURI)?.path(percentEncoded: false) ?? "") : "",
            isWorkspace: hasSectionURI,
            isVirtual: !hasSectionURI && hasSectionPID
        ) : nil)

        if let project = matched {
            let session = CacheManager.shared.createLocalDraftSession(project: project)
            openConversation(session.toConversationItem())
        } else {
            showNewConversation = true
        }
    }

    private func handleDirectPureChatLongPress() {
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        let session = CacheManager.shared.createLocalDraftSession(project: .pureChat)
        openConversation(session.toConversationItem())
    }

    private func handleNewConversationTapped() {
        guard let filter = viewModel.selectedWorkspaceFilter else {
            showNewConversation = true
            return
        }
        switch filter {
        case .chat:
            let session = CacheManager.shared.createLocalDraftSession(project: .pureChat)
            openConversation(session.toConversationItem())
        case .workspace(let wsName):
            let cachedProjects = ProjectCacheManager.shared.loadProjects()
            if let matched = cachedProjects.first(where: { !$0.isPureChat && ($0.name == wsName || $0.displayName == wsName) }) {
                let session = CacheManager.shared.createLocalDraftSession(project: matched)
                openConversation(session.toConversationItem())
            } else if let draftProj = viewModel.workspaceFilteredConversations.compactMap(\.draftProject).first(where: { !$0.isPureChat }) {
                let session = CacheManager.shared.createLocalDraftSession(project: draftProj)
                openConversation(session.toConversationItem())
            } else if let sample = viewModel.workspaceFilteredConversations.first(where: { !$0.isPureChat && (($0.projectID?.isEmpty == false && $0.projectID != "outside-of-project") || ($0.workspaceURI?.isEmpty == false)) }) {
                let sampleURI = sample.workspaceURI?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
                let samplePID = sample.projectID?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
                let hasSampleURI = !sampleURI.isEmpty
                let hasSamplePID = !samplePID.isEmpty && samplePID != "outside-of-project"
                let synthProject = ProjectItem(
                    rawId: hasSamplePID ? samplePID : nil,
                    name: sample.workspaceName,
                    uri: sampleURI,
                    path: hasSampleURI ? (URL(string: sampleURI)?.path(percentEncoded: false) ?? "") : "",
                    isWorkspace: hasSampleURI,
                    isVirtual: !hasSampleURI && hasSamplePID
                )
                let session = CacheManager.shared.createLocalDraftSession(project: synthProject)
                openConversation(session.toConversationItem())
            } else {
                showNewConversation = true
            }
        case .archived, .starred:
            showNewConversation = true
        }
    }

    private func workspaceFilterCapsule(for filter: ConversationListViewModel.WorkspaceFilter) -> some View {
        let totalCount = viewModel.workspaceTotalCount
        let options = viewModel.availableWorkspaceFilters
        return HStack(spacing: 8) {
            Menu {
                Button {
                    clearWorkspaceFilter()
                } label: {
                    Label(String(localized: "全部会话 (\(viewModel.totalVisibleCount))", locale: AppUILanguage.westernDigitLocale), systemImage: "tray.full")
                }

                if !options.isEmpty {
                    Divider()
                    ForEach(options) { opt in
                        Button {
                            selectWorkspaceFilter(opt.filter)
                        } label: {
                            HStack {
                                Label(
                                    "\(opt.filter.displayName) (\(opt.count))",
                                    systemImage: opt.filter.isArchived ? "archivebox" : (opt.filter.isStarred ? "star" : (opt.filter.isPureChat ? "bubble.left" : (opt.isScheduledTask ? "alarm" : "folder")))
                                )
                                if opt.filter == filter {
                                    Image(systemName: "checkmark")
                                }
                            }
                        }
                    }
                }

                Divider()
                Section(String(localized: "会话排序")) {
                    Button {
                        selectConversationSortOrder(.recent)
                    } label: {
                        Label(
                            String(localized: "最近活跃"),
                            systemImage: settings.conversationSortOrder == .recent ? "checkmark" : "clock"
                        )
                    }
                    Button {
                        selectConversationSortOrder(.created)
                    } label: {
                        Label(
                            String(localized: "创建时间"),
                            systemImage: settings.conversationSortOrder == .created ? "checkmark" : "calendar"
                        )
                    }
                }
            } label: {
                HStack(spacing: 6) {
                    Image(systemName: filter.isArchived ? "archivebox.fill" : (filter.isStarred ? "star.fill" : (filter.isPureChat ? "bubble.left.fill" : "folder.fill")))
                        .font(.system(size: 11.5, weight: .semibold))
                        .foregroundColor(filter.isStarred ? .yellow : .indigo)
                    Text(filter.displayName)
                        .font(.system(size: 12.5, weight: .semibold, design: workspaceDisplayFontDesign(for: filter.displayName, preferDefault: filter.isPureChat || filter.isArchived || filter.isStarred)))
                        .foregroundColor(.primary)
                        .lineLimit(1)
                    if viewModel.isScheduledWorkspaceFilter(filter) {
                        Image(systemName: "alarm")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundColor(.secondary)
                            .fixedSize()
                            .accessibilityLabel(String(localized: "定时任务"))
                    }
                    Image(systemName: "chevron.down")
                        .font(.system(size: 9.5, weight: .bold))
                        .foregroundColor(.secondary)
                }
                .padding(.vertical, 2)
                .contentShape(Rectangle())
            }
            .buttonStyle(.borderless)

            Spacer(minLength: 4)

            Text(String(localized: "\(totalCount) 个会话", locale: AppUILanguage.westernDigitLocale))
                .font(.system(size: 11.5, weight: .medium))
                .foregroundColor(.secondary)
                .lineLimit(1)
                .fixedSize(horizontal: true, vertical: false)
                .contentTransition(.numericText())

            Button {
                clearWorkspaceFilter()
            } label: {
                Image(systemName: "xmark.circle.fill")
                    .font(.system(size: 15))
                    .foregroundColor(.secondary)
                    .padding(.leading, 2)
                    .contentShape(Circle())
            }
            .buttonStyle(.borderless)
            .accessibilityLabel(String(localized: "退出项目筛选"))
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .background(Color(uiColor: .secondarySystemBackground))
        .clipShape(Capsule())
        .overlay(
            Capsule()
                .stroke(Color.indigo.opacity(0.28), lineWidth: 0.8)
        )
    }

    private var shouldUseCollapsedHostHeader: Bool {
        settings.isPaired && !settings.isDemoMode && gatewayStore.hasMultipleGateways
    }

    private var resolvedHomeLargeTitle: String {
        guard settings.showActiveHostAsHomeTitle, shouldUseCollapsedHostHeader else {
            return "Multigravity"
        }
        let hostName = gatewayStore.activeProfile?.resolvedDisplayName
            .trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        return hostName.isEmpty ? "Multigravity" : hostName
    }

    private var collapsedNavigationTitleView: some View {
        let isMultiHost = shouldUseCollapsedHostHeader
        let titleText = isMultiHost
            ? (gatewayStore.activeProfile?.resolvedDisplayName ?? "Multigravity")
            : "Multigravity"
        let hasPendingAction = isMultiHost && gatewayStore.hasInactivePendingAction
        return CollapsedNavigationTitleView(
            navTitleState: navTitleState,
            isMultiHost: isMultiHost,
            titleText: titleText,
            hasPendingAction: hasPendingAction,
            gatewayPickerState: gatewayPickerState,
            onTap: { anchorRectInWindow, windowSize in
                if shouldUseCollapsedHostHeader {
                    if gatewayPickerState.isPresented {
                        gatewayPickerState.dismiss()
                        return
                    }
                    GatewayProfileStore.shared.updateActiveSummary(from: viewModel.conversations)
                    let columnRect: CGRect? = usesSplitLayout
                        ? CGRect(x: 0, y: 0, width: splitColumnMetrics.sidebarWidth, height: windowSize.height)
                        : nil
                    gatewayPickerState.openInteractive(
                        anchorRect: anchorRectInWindow,
                        containerSize: windowSize,
                        centered: true,
                        columnRect: columnRect
                    )
                } else {
                    handleEasterEggTap()
                }
            },
            canBeginLongPress: {
                AppSettings.shared.isPaired && !AppSettings.shared.isDemoMode
            },
            onLongPressBegan: { anchorRectInWindow, windowSize in
                gatewayPickerState.containerSize = windowSize
                GatewayProfileStore.shared.updateActiveSummary(from: viewModel.conversations)
                let columnRect: CGRect? = usesSplitLayout
                    ? CGRect(x: 0, y: 0, width: splitColumnMetrics.sidebarWidth, height: windowSize.height)
                    : nil
                gatewayPickerState.open(
                    anchorRect: anchorRectInWindow,
                    centered: true,
                    columnRect: columnRect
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
                UIImpactFeedbackGenerator(style: .rigid).impactOccurred()
                _ = GatewaySwitcher.shared.cycle(
                    step: step,
                    currentConversations: viewModel.conversations,
                    showToast: true
                )
            }
        )
    }

    private var isShortcutBlockedByModal: Bool {
        if hasBlockingModalPresented { return true }
        if let presented = Self.activePresentedViewController(), !(presented is UISearchController) {
            return true
        }
        return false
    }

    private func dismissHomeOverlaysForShortcut() {
        dismissHomeDiscoveryTooltips()
        if gatewayPickerState.isPresented {
            gatewayPickerState.dismiss()
        }
        if workspaceDrawer.isPresented {
            workspaceDrawer.close(animated: false)
        }
    }

    private func toggleSidebar() {
        guard usesSplitLayout else { return }
        dismissHomeOverlaysForShortcut()
        let willShow = !showSidebar
        if !willShow {
            pendingSplitSearchFocus = false
            splitSearchFocusTask?.cancel()
            splitSearchFocusTask = nil
            isSplitSearchFocused = false
        }
        withAnimation(.easeInOut(duration: 0.25)) {
            showSidebar = willShow
        }
    }

    private func handleOpenSettingsShortcut() {
        guard !isShortcutBlockedByModal else { return }
        dismissHomeOverlaysForShortcut()
        showSettings = true
    }

    private func handleNewConversationShortcut() {
        guard !isShortcutBlockedByModal else { return }
        dismissHomeOverlaysForShortcut()
        handleNewConversationTapped()
    }

    private func handleFocusSearchShortcut() {
        guard !isShortcutBlockedByModal else { return }
        dismissHomeOverlaysForShortcut()
        if usesSplitLayout {
            if showSidebar {
                pendingSplitSearchFocus = false
                splitSearchFocusTask?.cancel()
                splitSearchFocusTask = nil
                isSplitSearchFocused = true
            } else {
                pendingSplitSearchFocus = true
                withAnimation(.easeInOut(duration: 0.25)) {
                    showSidebar = true
                }
            }
        } else if navigationPath.isEmpty {
            isCompactSearchPresented = true
        }
    }

    private func handleSplitSearchFieldAppeared() {
        guard pendingSplitSearchFocus else { return }
        pendingSplitSearchFocus = false
        splitSearchFocusTask?.cancel()
        splitSearchFocusTask = Task { @MainActor in
            // Let the newly mounted sidebar search field attach to its UIWindow before focusing.
            try? await Task.sleep(nanoseconds: 50_000_000)
            guard !Task.isCancelled, usesSplitLayout, showSidebar, !isShortcutBlockedByModal else { return }
            isSplitSearchFocused = true
        }
    }

    /// Hardware keyboard shortcuts mounted at the paired root container so they stay active on iPad
    /// even when the sidebar (`listWithChrome`) is collapsed, while remaining outside `ToolbarItem`
    /// so SwiftUI never injects hidden button nodes into navigation bar hosts.
    private var hardwareKeyboardShortcuts: some View {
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
    private var listWithChrome: some View {
        pairedContentView
            .safeAreaInset(edge: .top, spacing: 0) {
                // 升级自检：基础能力缺失时在首页顶部提示（任何状态下可见，包括加载失败）
                if GatewayCompatStore.shared.compat.isIncompatible {
                    compatBanner(GatewayCompatStore.shared.compat.bannerText)
                }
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
            ))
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
                    canOpenCollapsedDropdown: {
                        AppSettings.shared.isPaired
                            && !AppSettings.shared.isDemoMode
                            && GatewayProfileStore.shared.hasMultipleGateways
                    },
                    onCollapsedTitleTap: { anchorRectInWindow, windowSize, navBarFrameInWindow in
                        if gatewayPickerState.isPresented {
                            gatewayPickerState.dismiss()
                            return
                        }
                        GatewayProfileStore.shared.updateActiveSummary(from: viewModel.conversations)
                        gatewayPickerState.openInteractive(
                            anchorRect: anchorRectInWindow,
                            containerSize: windowSize,
                            centered: true,
                            columnRect: navBarFrameInWindow
                        )
                    },
                    canBeginLongPress: {
                        AppSettings.shared.isPaired && !AppSettings.shared.isDemoMode
                    },
                    onLongPressBegan: { anchorRectInWindow, windowSize, navBarFrameInWindow, _ in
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
                    }
                )
            )
    }
    
    /// Wide screens (iPad / unfolded iPhone Duo landscape): the conversation list column is the
    /// same navigation page as compact mode (large title, native toolbar, search); the chat sits
    /// beside it. On iOS 27.1+ (iPhone Duo), vertical bar mode is disabled in split layout so the
    /// two side-by-side NavigationStacks keep unified horizontal top chrome and `sidebar.left` stays
    /// anchored beside the sidebar rather than migrating to the far trailing edge.
    private var splitLayout: some View {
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
            NavigationStack {
                ZStack {
                    if let item = navigationPath.last {
                        chatDestination(for: item)
                            .id(item.id)
                    } else {
                        ContentUnavailableView {
                            Label("选择一个会话", systemImage: "bubble.left.and.text.bubble.right")
                        } description: {
                            Text("从左侧选择会话查看，或新建一个会话")
                        } actions: {
                            Button("新建会话") { showNewConversation = true }
                                .buttonStyle(.borderedProminent)
                        }
                    }
                }
                .navigationDestination(for: ConversationItem.self) { pushedItem in
                    chatDestination(for: pushedItem, forceNonSplitDetail: true)
                }
                .toolbar {
                    SidebarToggleToolbarItem(isShown: showSidebar) {
                        toggleSidebar()
                    }
                }
            }
        }
        .modifier(DisableVerticalToolbarIfAvailable())
    }
    
    @ViewBuilder
    private func chatDestination(for item: ConversationItem, forceNonSplitDetail: Bool = false) -> some View {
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
            } : nil
        )
            .id(item.id)
            .environment(\.isSplitDetail, forceNonSplitDetail ? false : usesSplitLayout)
            .onAppear {
                guard !item.isDraft else { return }
                if let url = AppSettings.shared.gatewayURL {
                    APIClient.shared.notifySessionFocus(cascadeId: item.id, baseURL: url)
                }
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
    private var pairedContentView: some View {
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
    
    private var refreshingSkeletonView: some View {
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
    
    private func skeletonConversationCard(opacity: Double) -> some View {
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
    
    private func errorView(_ err: String) -> some View {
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
    
    private var emptyView: some View {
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
    
    private var workspaceDrawerWidth: CGFloat {
        let base = usesSplitLayout ? splitColumnMetrics.sidebarWidth : (layoutGeometry.width > 0 ? layoutGeometry.width : 390)
        return min(304, max(248, floor(base * 0.78)))
    }

    private var canOpenWorkspaceDrawer: Bool {
        settings.groupConversationsByWorkspace
            && !workspaceDrawer.isPresented
            && (usesSplitLayout || navigationPath.isEmpty)
            && !hasBlockingModalPresented
            && viewModel.searchQuery.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            && !viewModel.conversations.isEmpty
    }

    private var shouldKeepListAutoRefreshActive: Bool {
        usesSplitLayout || navigationPath.isEmpty
    }

    private func jumpToWorkspaceFolder(_ section: ConversationListViewModel.WorkspaceSection) {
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

    private func pulseHighlightedFolder(_ folderID: String) {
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

    private var listView: some View {
        let snapshot = viewModel.derivedListSnapshot(draftsVersion: draftsVersion)
        let activeDraftIDs = snapshot.activeDraftIDs
        let statusCounts = snapshot.statusCounts
        let isQueryEmpty = snapshot.isQueryEmpty
        let filtered = snapshot.filtered
        let workspaceSections = snapshot.workspaceSections
        let headerSections = snapshot.headerSections
        let displayRows = snapshot.displayRows
        let firstConversationId = snapshot.firstConversationId
        let overflowExpandedFolderIDs = snapshot.overflowExpandedFolderIDs
        let showWorkbenchToolbar = viewModel.isGroupedByWorkspace
        let showStatusFilter = settings.showHomeStatusFilterBar
        let showPinnedWorkbenchChrome = isQueryEmpty && (!viewModel.conversations.isEmpty || viewModel.selectedWorkspaceFilter == .archived) && (showWorkbenchToolbar || showStatusFilter)
        let embedsBackgroundTasksInToolbar = showPinnedWorkbenchChrome && showWorkbenchToolbar
        let hasQuotaBar = viewModel.quotaResponse?.currentAccount?.resolvedQuotaDisplay(preferred: settings.selectedQuotaBucket) != nil
        let hasSyncWarning = !(viewModel.syncWarningMessage ?? "").isEmpty
        let activeWorkspaceFilter = viewModel.selectedWorkspaceFilter
        let hasHiddenPendingApproval = activeWorkspaceFilter != nil && viewModel.hiddenPendingApprovalCount > 0
        // Exact 0-based row index of `InlineWorkbenchChromeRow` in Section 0 so sticky pinning
        // triggers at the exact edge where the workbench chrome reaches the collapsed nav bar
        // (after the Quota bar and any top notices above it have scrolled smoothly out of view).
        let workbenchChromeRowIndex: Int? = showPinnedWorkbenchChrome
            ? (hasQuotaBar ? 1 : 0)
                + (hasSyncWarning ? 1 : 0)
                + (activeWorkspaceFilter != nil ? 1 : 0)
                + (hasHiddenPendingApproval ? 1 : 0)
            : nil

        return ScrollViewReader { listScrollProxy in
        List {
            // Section 1: Quota bar sits at top and scrolls away naturally; sync warnings / active
            // workspace filter follow; then the inline workbench chrome (grouping toolbar + status
            // filter tabs) sits underneath and pins cleanly once it reaches the collapsed nav bar.
            // Keep the workbench chrome inside Section 1 instead of `List.safeAreaInset(edge: .top)`:
            // on iOS 26/27 `UIKit.NavigationBarLargeTitleView` is pulled downward inside the scroll view
            // during pull-to-refresh, so any top `safeAreaInset` / `safeAreaBar` stays fixed while the
            // large title slides behind/below it and slices the vertical scroll indicator in half.
            Section {
                if hasQuotaBar {
                    QuotaStatusBarView(account: viewModel.quotaResponse?.currentAccount, linkMonitor: viewModel.linkMonitor) {
                        showAccountQuota = true
                    }
                    .contentShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                    .contentShape(.contextMenuPreview, RoundedRectangle(cornerRadius: 12, style: .continuous))
                    .contextMenu {
                        quotaBarQuickFilterContextMenu()
                    }
                    .listRowInsets(EdgeInsets(top: 4, leading: 16, bottom: 4, trailing: 16))
                    .listRowSeparator(.hidden)
                    .listRowBackground(Color.clear)
                }

                if let syncWarn = viewModel.syncWarningMessage, !syncWarn.isEmpty {
                    let showSyncLaunch = viewModel.syncWarningCanLaunchUpstream || viewModel.isLaunchingUpstreamFromSyncWarning
                    let launchTitle: String = {
                        if viewModel.isLaunchingUpstreamFromSyncWarning {
                            return viewModel.syncWarningLaunchStatusText
                                ?? (viewModel.syncWarningLaunchTarget == "cli"
                                    ? String(localized: "正在唤醒电脑端 Antigravity CLI...")
                                    : String(localized: "正在启动电脑端 Antigravity..."))
                        }
                        return viewModel.syncWarningLaunchTarget == "cli"
                            ? String(localized: "启动电脑端 Antigravity CLI")
                            : String(localized: "启动电脑端 Antigravity")
                    }()
                    VStack(alignment: .leading, spacing: 8) {
                        HStack(spacing: 8) {
                            Image(systemName: "icloud.and.arrow.down")
                                .font(.system(size: 13, weight: .semibold))
                                .foregroundStyle(.secondary)
                            Text(syncWarn)
                                .font(.system(size: 12.5, weight: .medium))
                                .foregroundStyle(.primary)
                                .lineLimit(2)
                            Spacer(minLength: 4)
                            if !showSyncLaunch {
                                Button {
                                    guard !viewModel.isRetryingSync else { return }
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    Task { await viewModel.retrySync() }
                                } label: {
                                    HStack(spacing: 4) {
                                        if viewModel.isRetryingSync {
                                            ProgressView()
                                                .controlSize(.mini)
                                        }
                                        Text(viewModel.isRetryingSync ? String(localized: "更新中…") : String(localized: "刷新"))
                                    }
                                    .font(.system(size: 12, weight: .semibold))
                                }
                                .disabled(viewModel.isRetryingSync)
                                .buttonStyle(.borderless)
                            }
                            Button {
                                withAnimation(.snappy(duration: 0.2)) {
                                    viewModel.clearSyncWarning()
                                }
                            } label: {
                                Image(systemName: "xmark")
                                    .font(.system(size: 11, weight: .semibold))
                                    .foregroundStyle(.secondary)
                            }
                            .buttonStyle(.plain)
                        }

                        if showSyncLaunch {
                            HStack(spacing: 8) {
                                Button {
                                    guard !viewModel.isLaunchingUpstreamFromSyncWarning else { return }
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    viewModel.launchUpstreamFromSyncWarning()
                                } label: {
                                    HStack(spacing: 5) {
                                        if viewModel.isLaunchingUpstreamFromSyncWarning {
                                            ProgressView()
                                                .controlSize(.mini)
                                                .tint(.white)
                                        } else {
                                            Image(systemName: "play.fill")
                                                .font(.system(size: 10.5, weight: .semibold))
                                        }
                                        Text(launchTitle)
                                            .font(.system(size: 12, weight: .semibold))
                                            .lineLimit(1)
                                    }
                                    .foregroundColor(.white)
                                    .padding(.horizontal, 10)
                                    .padding(.vertical, 6)
                                    .background(
                                        RoundedRectangle(cornerRadius: 8, style: .continuous)
                                            .fill(Color.indigo.opacity(viewModel.isLaunchingUpstreamFromSyncWarning ? 0.72 : 1.0))
                                    )
                                }
                                .disabled(viewModel.isLaunchingUpstreamFromSyncWarning)
                                .buttonStyle(.plain)

                                Button {
                                    guard !viewModel.isRetryingSync, !viewModel.isLaunchingUpstreamFromSyncWarning else { return }
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    Task { await viewModel.retrySync() }
                                } label: {
                                    HStack(spacing: 4) {
                                        if viewModel.isRetryingSync {
                                            ProgressView()
                                                .controlSize(.mini)
                                        }
                                        Text(viewModel.isRetryingSync ? String(localized: "更新中…") : String(localized: "刷新"))
                                    }
                                    .font(.system(size: 12, weight: .semibold))
                                }
                                .disabled(viewModel.isRetryingSync || viewModel.isLaunchingUpstreamFromSyncWarning)
                                .buttonStyle(.borderless)
                            }

                            if let launchErr = viewModel.syncWarningLaunchError, !launchErr.isEmpty {
                                Text(launchErr)
                                    .font(.system(size: 11.5))
                                    .foregroundStyle(.orange)
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                        }
                    }
                    .padding(.horizontal, 12)
                    .padding(.vertical, 8)
                    .background(
                        RoundedRectangle(cornerRadius: 10, style: .continuous)
                            .fill(Color(uiColor: .secondarySystemBackground))
                            .overlay(
                                RoundedRectangle(cornerRadius: 10, style: .continuous)
                                    .strokeBorder(Color.primary.opacity(0.10), lineWidth: 0.8)
                            )
                    )
                    .listRowInsets(EdgeInsets(top: 4, leading: 16, bottom: 4, trailing: 16))
                    .listRowSeparator(.hidden)
                    .listRowBackground(Color.clear)
                }

                if let activeFilter = activeWorkspaceFilter {
                    workspaceFilterCapsule(for: activeFilter)
                        .listRowInsets(EdgeInsets(top: 2, leading: 16, bottom: 4, trailing: 16))
                        .listRowSeparator(.hidden)
                        .listRowBackground(Color.clear)
                        .transition(.opacity.combined(with: .scale(scale: 0.96, anchor: .top)).combined(with: .move(edge: .top)))

                    if hasHiddenPendingApproval {
                        hiddenPendingApprovalCapsule(count: viewModel.hiddenPendingApprovalCount)
                            .listRowInsets(EdgeInsets(top: 0, leading: 16, bottom: 4, trailing: 16))
                            .listRowSeparator(.hidden)
                            .listRowBackground(Color.clear)
                            .transition(.opacity.combined(with: .scale(scale: 0.96, anchor: .top)).combined(with: .move(edge: .top)))
                    }
                }

                if showPinnedWorkbenchChrome {
                    InlineWorkbenchChromeRow(pinState: workbenchChromePinState) {
                        workbenchChromeContent(
                            showWorkbenchToolbar: showWorkbenchToolbar,
                            showStatusFilter: showStatusFilter,
                            headerSections: headerSections,
                            statusCounts: statusCounts
                        )
                    }
                    .id("inline-workbench-chrome")
                    .listRowInsets(EdgeInsets())
                    .listRowSeparator(.hidden)
                    .listRowBackground(Color.clear)
                }

                if !viewModel.globalBackgroundTasks.isEmpty && !embedsBackgroundTasksInToolbar {
                    Group {
                        if settings.groupConversationsByWorkspace {
                            compactBackgroundTasksPill
                        } else {
                            globalBackgroundTasksCapsule
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .listRowInsets(EdgeInsets(top: 4, leading: 16, bottom: 4, trailing: 16))
                    .listRowSeparator(.hidden)
                    .listRowBackground(Color.clear)
                }
            }
            .listSectionSeparator(.hidden)

            // Section 2: Conversation rows (avoid `.listStyle(.plain)` sticky Section `header:` —
            // on iOS 27, hiding a pinned `ListCollectionViewHeaderFooter` while scrolled leaves its
            // `_UIScrollPocketContainerInteraction` active in the reuse pool and causes a persistent
            // top frosted-glass occlusion when scrolling back up).
            Section {
                if let activeFilter = viewModel.selectedWorkspaceFilter,
                   !viewModel.isAutoExitingArchive,
                   filtered.isEmpty && unmatchedContentHits.isEmpty && !viewModel.isSearchingContent {
                    if activeFilter.isArchived && viewModel.isLoadingArchivedPage {
                        HStack(spacing: 10) {
                            ProgressView()
                                .controlSize(.small)
                            Text(String(localized: "正在加载归档会话…"))
                                .font(.system(size: 13.5, weight: .medium))
                                .foregroundColor(.secondary)
                        }
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 44)
                        .listRowInsets(EdgeInsets(top: 6, leading: 16, bottom: 6, trailing: 16))
                        .listRowSeparator(.hidden)
                        .listRowBackground(Color.clear)
                    } else {
                        VStack(spacing: 10) {
                            Image(systemName: viewModel.searchQuery.isEmpty ? (activeFilter.isArchived ? "archivebox" : (activeFilter.isStarred ? "star" : (activeFilter.isPureChat ? "bubble.left" : "folder"))) : "magnifyingglass")
                                .font(.system(size: 28))
                                .foregroundColor(.secondary)
                            Text(viewModel.searchQuery.isEmpty
                                 ? (viewModel.selectedStatusFilter == .all
                                    ? String(localized: "「\(activeFilter.displayName)」暂无会话")
                                    : String(localized: "「\(activeFilter.displayName)」暂无\(viewModel.selectedStatusFilter.title)会话"))
                                 : String(localized: "在「\(activeFilter.displayName)」中未找到匹配会话"))
                                .font(.system(size: 14, weight: .medium))
                                .foregroundColor(.secondary)
                            Button(viewModel.selectedStatusFilter != .all ? String(localized: "清除状态筛选") : String(localized: "查看全部会话")) {
                                if viewModel.selectedStatusFilter != .all {
                                    withAnimation(.snappy(duration: 0.22, extraBounce: 0)) {
                                        viewModel.selectedStatusFilter = .all
                                    }
                                } else {
                                    clearWorkspaceFilter()
                                }
                            }
                            .font(.system(size: 13.5, weight: .semibold))
                            .buttonStyle(.bordered)
                            .padding(.top, 2)
                        }
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 44)
                        .listRowInsets(EdgeInsets(top: 6, leading: 16, bottom: 6, trailing: 16))
                        .listRowSeparator(.hidden)
                        .listRowBackground(Color.clear)
                    }
                } else if viewModel.selectedWorkspaceFilter == nil,
                          viewModel.selectedStatusFilter != .all,
                          filtered.isEmpty && unmatchedContentHits.isEmpty && !viewModel.isSearchingContent {
                    VStack(spacing: 10) {
                        Image(systemName: "line.3.horizontal.decrease.circle")
                            .font(.system(size: 28))
                            .foregroundColor(.secondary)
                        Text(String(localized: "暂无「\(viewModel.selectedStatusFilter.title)」状态的会话"))
                            .font(.system(size: 14, weight: .medium))
                            .foregroundColor(.secondary)
                        Button(String(localized: "查看全部会话")) {
                            withAnimation(.snappy(duration: 0.22, extraBounce: 0)) {
                                viewModel.selectedStatusFilter = .all
                            }
                        }
                        .font(.system(size: 13.5, weight: .semibold))
                        .buttonStyle(.bordered)
                        .padding(.top, 2)
                    }
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 44)
                    .listRowInsets(EdgeInsets(top: 6, leading: 16, bottom: 6, trailing: 16))
                    .listRowSeparator(.hidden)
                    .listRowBackground(Color.clear)
                }

                ForEach(displayRows) { row in
                    switch row {
                    case .workspaceHeader(let section, let isFirstSection):
                        let canMoveFolder = viewModel.canDragReorderFolders
                            && viewModel.reorderableFolderPeerCount(for: section.id, in: workspaceSections) >= 2
                        workspaceFolderHeaderRow(section: section, allSections: workspaceSections, activeDraftIDs: activeDraftIDs)
                            .moveDisabled(!canMoveFolder)
                            .listRowInsets(EdgeInsets(
                                top: isFirstSection ? 4 : 10,
                                leading: 16,
                                bottom: section.isCollapsed ? 2 : 2,
                                trailing: 16
                            ))
                            .listRowSeparator(.hidden)
                            .listRowBackground(Color.clear)

                    case .workspaceOverflow(let section):
                        workspaceOverflowRow(section: section, activeDraftIDs: activeDraftIDs)
                            .moveDisabled(true)
                            .modifier(OptionalOverflowVisibilityModifier(
                                overflowFolderID: section.isOverflowExpanded ? section.id : nil,
                                rowID: "ws-overflow-\(section.id)",
                                tracker: overflowCollapseBarState
                            ))
                            .listRowInsets(EdgeInsets(
                                top: section.isOverflowExpanded ? 4 : 0,
                                leading: section.isOverflowExpanded ? 16 : 24,
                                bottom: section.isOverflowExpanded ? 6 : 8,
                                trailing: section.isOverflowExpanded ? 16 : 24
                            ))
                            .listRowSeparator(.hidden)
                            .listRowBackground(Color.clear)

                    case .branchDrawer(let parentId, let branches, let isExpanded, let aggregateStatus):
                        branchGroupDrawer(
                            parentId: parentId,
                            branches: branches,
                            isExpanded: isExpanded,
                            aggregateStatus: aggregateStatus
                        )
                        .moveDisabled(true)
                        .listRowInsets(EdgeInsets(
                            top: 0,
                            leading: 28,
                            bottom: 6,
                            trailing: 28
                        ))
                        .listRowSeparator(.hidden)
                        .listRowBackground(Color.clear)

                    case .conversation(let item, let hasAttachedBranches, let isInWorkspaceFolder, let overflowFolderID, let peerIndex, let peerCount):
                        let canMoveConv = viewModel.canDragReorderConversations && !item.isDraft && peerCount >= 2
                        reorderableConversationCard(
                            item,
                            isFirstPeekCard: item.id == firstConversationId,
                            isInWorkspaceFolder: isInWorkspaceFolder,
                            hasDraft: activeDraftIDs.contains(item.id),
                            peerIndex: peerIndex,
                            peerCount: peerCount
                        )
                        .moveDisabled(!canMoveConv)
                        .modifier(rowConfirmationModifier(for: item.id))
                        .modifier(OptionalOverflowVisibilityModifier(
                            overflowFolderID: overflowFolderID,
                            rowID: item.id,
                            tracker: overflowCollapseBarState
                        ))
                        .listRowInsets(EdgeInsets(
                            top: isInWorkspaceFolder ? 4 : 6,
                            leading: 16,
                            bottom: hasAttachedBranches ? 0 : (isInWorkspaceFolder ? 4 : 6),
                            trailing: 16
                        ))
                        .listRowSeparator(.hidden)
                        .listRowBackground(Color.clear)
                        .swipeActions(edge: .leading, allowsFullSwipe: false) {
                            if !item.isSideQuestion {
                                Button {
                                    UserDefaults.standard.set(true, forKey: "has_seen_swipe_gesture_hint")
                                    presentRowConfirmation(.pin(item), delay: 0.12)
                                } label: {
                                    Image(uiImage: Self.pinActionImage(isPinned: item.isPinned))
                                }
                                .tint(.clear)
                            }
                        }
                        .swipeActions(edge: .trailing, allowsFullSwipe: false) {
                            Button {
                                UserDefaults.standard.set(true, forKey: "has_seen_swipe_gesture_hint")
                                presentRowConfirmation(.delete(item), delay: 0.12)
                            } label: {
                                Image(uiImage: Self.trashActionImage)
                            }
                            .tint(.clear)

                            if !item.isDraft && !item.isSideQuestion {
                                Button {
                                    UserDefaults.standard.set(true, forKey: "has_seen_swipe_gesture_hint")
                                    presentRowConfirmation(.archive(item), delay: 0.12)
                                } label: {
                                    Image(uiImage: Self.archiveActionImage(isArchived: item.isArchived))
                                }
                                .tint(.clear)
                            }

                            if settings.useFloatingComposer && (item.status.isError || item.status.needsAction || item.attentionDismissed) {
                                let shouldRestore = item.attentionDismissed && !item.status.isError && !item.status.needsAction
                                Button {
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    Task { await viewModel.dismissAttention(for: item, restore: shouldRestore) }
                                } label: {
                                    Image(uiImage: Self.ignoreActionImage(isRestoring: shouldRestore))
                                }
                                .tint(.clear)
                            }
                        }
                    }
                }
                .onMove { source, destination in
                    let snapshotRows = displayRows
                    let snapshotSections = workspaceSections
                    DispatchQueue.main.async {
                        handleDisplayRowMove(
                            from: source,
                            to: destination,
                            rows: snapshotRows,
                            sections: snapshotSections
                        )
                    }
                }
                .id(reorderVisualSyncToken)

                if viewModel.selectedWorkspaceFilter == .archived,
                   viewModel.serverArchivedCount != nil,
                   (viewModel.archivedHasMore || viewModel.isLoadingArchivedPage),
                   !filtered.isEmpty {
                    Group {
                        if viewModel.isLoadingArchivedPage {
                            HStack(spacing: 8) {
                                ProgressView()
                                    .controlSize(.small)
                                Text(String(localized: "正在加载归档会话…"))
                                    .font(.system(size: 12.5, weight: .medium))
                                    .foregroundColor(.secondary)
                            }
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 12)
                        } else {
                            Button {
                                Task { await viewModel.loadArchivedConversationsPage(reset: false) }
                            } label: {
                                HStack(spacing: 6) {
                                    Image(systemName: "arrow.down.circle")
                                        .font(.system(size: 12.5, weight: .medium))
                                    Text(String(localized: "加载更多已归档会话 (\(viewModel.archivedConversations.count)/\(viewModel.archivedTotalCount))", locale: AppUILanguage.westernDigitLocale))
                                        .font(.system(size: 12.5, weight: .medium))
                                }
                                .foregroundColor(.secondary)
                                .frame(maxWidth: .infinity)
                                .padding(.vertical, 12)
                            }
                            .buttonStyle(.plain)
                            .onAppear {
                                Task { await viewModel.loadArchivedConversationsPage(reset: false) }
                            }
                        }
                    }
                    .listRowInsets(EdgeInsets(top: 4, leading: 16, bottom: 12, trailing: 16))
                    .listRowSeparator(.hidden)
                    .listRowBackground(Color.clear)
                }

                if viewModel.selectedWorkspaceFilter == nil,
                   viewModel.searchQuery.trimmingCharacters(in: .whitespaces).isEmpty,
                   viewModel.archivedCount > 0 {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        showArchivedModalSheet = true
                    } label: {
                        HStack(spacing: 6) {
                            Image(systemName: "archivebox")
                                .font(.system(size: 12, weight: .medium))
                            Text(String(localized: "已归档会话 (\(viewModel.archivedCount))", locale: AppUILanguage.westernDigitLocale))
                                .font(.system(size: 12.5, weight: .medium))
                            Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true)
                                .font(.system(size: 10, weight: .semibold))
                        }
                        .foregroundColor(.secondary)
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 10)
                    }
                    .buttonStyle(.plain)
                    .listRowInsets(EdgeInsets(top: 4, leading: 16, bottom: 10, trailing: 16))
                    .listRowSeparator(.hidden)
                    .listRowBackground(Color.clear)
                }
            }
            .listSectionSeparator(.hidden)

            // 对话内容命中（language_server 全文搜索），与上面的标题/工作区匹配并列
            if !viewModel.searchQuery.trimmingCharacters(in: .whitespaces).isEmpty,
               !unmatchedContentHits.isEmpty || viewModel.isSearchingContent {
                Section {
                    HStack(spacing: 8) {
                        Text("对话内容匹配")
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundColor(.secondary)
                        if viewModel.isSearchingContent {
                            ProgressView().scaleEffect(0.6)
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .listRowInsets(EdgeInsets(top: 12, leading: 16, bottom: 4, trailing: 16))
                    .listRowSeparator(.hidden)
                    .listRowBackground(Color.clear)

                    ForEach(unmatchedContentHits) { hit in
                        contentHitRow(hit)
                            .contentShape(Rectangle())
                            .onTapGesture { openConversation(hit.item, includeSideQuestionParent: true) }
                            .listRowInsets(EdgeInsets(top: 6, leading: 16, bottom: 6, trailing: 16))
                            .listRowSeparator(.hidden)
                            .listRowBackground(Color.clear)
                    }
                }
                .listSectionSeparator(.hidden)
            }
        }
        .listStyle(.plain)
        .listRowSpacing(0)
        .listSectionSpacing(0)
        .environment(\.defaultMinListRowHeight, 0)
        .overlay(alignment: .top) {
            if showPinnedWorkbenchChrome {
                PinnedWorkbenchChromeOverlay(pinState: workbenchChromePinState) {
                    workbenchChromeContent(
                        showWorkbenchToolbar: showWorkbenchToolbar,
                        showStatusFilter: showStatusFilter,
                        headerSections: headerSections,
                        statusCounts: statusCounts
                    )
                }
            }
        }
        .animation(.spring(response: 0.34, dampingFraction: 0.86), value: viewModel.selectedWorkspaceFilter)
        .refreshable {
            await viewModel.pullToRefresh()
        }
        .background(
            ListScrollMetricsBridge(
                state: listEdgeJumpState,
                workbenchPinState: workbenchChromePinState,
                workbenchRowIndex: workbenchChromeRowIndex
            )
        )
        .safeAreaInset(edge: .bottom, spacing: 0) {
            ListBottomFloatingOverlayView(
                tracker: overflowCollapseBarState,
                viewModel: viewModel,
                validOverflowFolderIDs: overflowExpandedFolderIDs,
                onCollapseOverflow: { folderID in
                    conversationDragState.reset()
                    withAnimation(.snappy(duration: 0.25, extraBounce: 0)) {
                        viewModel.toggleFolderOverflow(folderID)
                    }
                    overflowCollapseBarState.clear(folderID: folderID)
                    pendingFolderScrollAnchor = .top
                    pendingFolderScrollTargetID = folderID
                }
            )
        }
        .overlay(alignment: .bottomTrailing) {
            ListEdgeJumpFloatingButtonView(
                state: listEdgeJumpState,
                isSuppressed: !viewModel.searchQuery.trimmingCharacters(in: .whitespaces).isEmpty
                    || viewModel.isFolderReorderCollapseActive,
                onJumpToTop: {
                    scrollToTopAnimatedToken += 1
                },
                onJumpToBottom: {
                    scrollToBottomToken += 1
                }
            )
        }
        .onChange(of: viewModel.selectedStatusFilter) { _, _ in
            overflowCollapseBarState.clearAll()
        }
        .onChange(of: showPinnedWorkbenchChrome) { _, isShown in
            if !isShown {
                workbenchChromePinState.reset()
            }
        }
        .onChange(of: pendingFolderScrollTargetID) { _, targetID in
            guard let targetID else { return }
            let anchor = pendingFolderScrollAnchor
            let shouldClearPinnedBar = (anchor == .top) && showPinnedWorkbenchChrome
            let isFirstSection = workspaceSections.first?.id == targetID
            let pinnedBarHeight: CGFloat = (showWorkbenchToolbar && showStatusFilter) ? 84 : 44
            let availableH = max(360, (layoutGeometry.height > 0 ? layoutGeometry.height : 700) - 200)
            let resolvedAnchor: UnitPoint = shouldClearPinnedBar
                ? UnitPoint(x: 0.5, y: min(0.24, max(0.06, pinnedBarHeight / availableH)))
                : anchor
            DispatchQueue.main.async {
                withAnimation(.snappy(duration: 0.32, extraBounce: 0)) {
                    if shouldClearPinnedBar && isFirstSection {
                        listScrollProxy.scrollTo("inline-workbench-chrome", anchor: .top)
                    } else {
                        listScrollProxy.scrollTo("ws-header-\(targetID)", anchor: resolvedAnchor)
                    }
                }
                pendingFolderScrollTargetID = nil
            }
        }
        }
    }

    @ViewBuilder
    private func quotaBarQuickFilterContextMenu() -> some View {
        let currentGroupBy = settings.conversationGroupBy
        let isGrouped = currentGroupBy != .none
        let preferredGroupBy = isGrouped ? currentGroupBy : settings.lastActiveConversationGroupBy

        Toggle(isOn: Binding(
            get: { settings.conversationGroupBy != .none },
            set: { newValue in
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                conversationDragState.reset()
                if newValue, let active = viewModel.selectedWorkspaceFilter, !active.isArchived {
                    clearWorkspaceFilter()
                }
                withAnimation(.snappy(duration: 0.26, extraBounce: 0)) {
                    settings.setConversationGroupingEnabled(newValue)
                }
            }
        )) {
            Label(
                String(localized: "列表分组"),
                systemImage: preferredGroupBy.iconName
            )
        }

        Toggle(isOn: Binding(
            get: { settings.showHomeStatusFilterBar },
            set: { newValue in
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                withAnimation(.snappy(duration: 0.24, extraBounce: 0)) {
                    settings.showHomeStatusFilterBar = newValue
                }
            }
        )) {
            Label(
                String(localized: "状态筛选"),
                systemImage: "line.3.horizontal.decrease.circle"
            )
        }

        Toggle(isOn: Binding(
            get: { settings.showConversationBranchBadge },
            set: { newValue in
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                withAnimation(.snappy(duration: 0.22, extraBounce: 0)) {
                    settings.showConversationBranchBadge = newValue
                }
            }
        )) {
            Label(
                String(localized: "分支标签"),
                systemImage: "arrow.triangle.branch"
            )
        }
    }

    @ViewBuilder
    private func workbenchChromeContent(
        showWorkbenchToolbar: Bool,
        showStatusFilter: Bool,
        headerSections: [ConversationListViewModel.WorkspaceSection],
        statusCounts: ConversationListViewModel.StatusFilterCounts
    ) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            if showWorkbenchToolbar {
                workspaceSectionsToolbar(sections: headerSections)
            }
            if showStatusFilter {
                statusQuickFilterBar(counts: statusCounts)
            }
        }
        .padding(.horizontal, 16)
        .padding(.top, 4)
        .padding(.bottom, 6)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func presentRowConfirmation(_ confirmation: ConversationRowConfirmation, delay: TimeInterval = 0) {
        pendingRowConfirmationTask?.cancel()
        pendingRowConfirmationTask = nil
        if delay <= 0 {
            pendingRowConfirmation = confirmation
            return
        }
        pendingRowConfirmationTask = Task { @MainActor in
            try? await Task.sleep(nanoseconds: UInt64(delay * 1_000_000_000))
            guard !Task.isCancelled else { return }
            pendingRowConfirmationTask = nil
            pendingRowConfirmation = confirmation
        }
    }

    private func clearRowConfirmation(matching targetId: String? = nil) {
        if let targetId {
            if pendingRowConfirmation?.targetId == targetId {
                pendingRowConfirmation = nil
            }
            return
        }
        pendingRowConfirmationTask?.cancel()
        pendingRowConfirmationTask = nil
        pendingRowConfirmation = nil
    }

    private func rowConfirmationModifier(for rowId: String) -> ConversationRowConfirmationDialogModifier {
        ConversationRowConfirmationDialogModifier(
            confirmation: pendingRowConfirmation?.targetId == rowId ? pendingRowConfirmation : nil,
            onDismiss: {
                clearRowConfirmation(matching: rowId)
            },
            onTogglePin: { target in
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                viewModel.togglePin(item: target)
            },
            onToggleArchive: { target in
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                if lastReturnedConversationID == target.id { lastReturnedConversationID = nil }
                viewModel.toggleArchive(item: target)
            },
            onDelete: { target in
                if lastReturnedConversationID == target.id { lastReturnedConversationID = nil }
                if navigationPath.last?.id == target.id {
                    suppressNextReturnedHighlight = true
                    clearNavigationPathSafely()
                }
                Task {
                    await viewModel.deleteConversation(item: target)
                }
            }
        )
    }

    /// 内容命中里去掉已经按标题/工作区出现在上面列表中的会话，同时遵守当前项目筛选。
    private var unmatchedContentHits: [ConversationListViewModel.ContentSearchHit] {
        let shown = Set(viewModel.filteredConversations.map(\.id))
        let activeFilter = viewModel.selectedWorkspaceFilter
        return viewModel.contentHits.filter { hit in
            !shown.contains(hit.item.id) && (activeFilter?.matches(hit.item) ?? true)
        }
    }

    private func contentHitRow(_ hit: ConversationListViewModel.ContentSearchHit) -> some View {
        var highlight = AttributeContainer()
        highlight.backgroundColor = Color.orange.opacity(0.28)
        let snippet = SearchSnippetHighlighter.attributed(
            snippet: hit.result.snippet,
            ranges: hit.result.snippetMatchRanges,
            highlight: highlight
        )
        return VStack(alignment: .leading, spacing: 6) {
            Text(hit.item.title.isEmpty ? String(localized: "未命名会话") : hit.item.title)
                .font(.system(size: 15, weight: .semibold))
                .foregroundColor(.primary)
                .lineLimit(1)
            if !hit.result.snippet.isEmpty {
                Text(snippet)
                    .font(.system(size: 13))
                    .foregroundColor(.secondary)
                    .lineLimit(3)
            }
            let isSide = hit.result.isSideQuestion == true || hit.item.isSideQuestion
            let displayWs = hit.item.isPureChat ? String(localized: "独立会话") : hit.item.workspaceName
            let metaText: String = {
                if isSide && !displayWs.isEmpty {
                    return "↳ /btw · \(displayWs)"
                } else if isSide {
                    return "↳ /btw"
                } else {
                    return displayWs
                }
            }()
            if !metaText.isEmpty {
                HStack(spacing: 4) {
                    Text(metaText)
                        .font(.system(size: 11.5))
                        .foregroundColor(.secondary.opacity(0.8))
                        .lineLimit(1)
                    if hit.item.isScheduledTask && !hit.item.isPureChat {
                        Image(systemName: "alarm")
                            .font(.system(size: 10, weight: .medium))
                            .foregroundColor(.secondary.opacity(0.8))
                            .fixedSize()
                            .accessibilityLabel(String(localized: "定时任务"))
                    }
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
        .background(Color(uiColor: .secondarySystemBackground))
        .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
    }

    private func handleListAppear() {
        viewModel.reloadFromCache()
        let openCount = UserDefaults.standard.integer(forKey: "conversation_list_open_count") + 1
        UserDefaults.standard.set(openCount, forKey: "conversation_list_open_count")
        let hasSeenSwipe = UserDefaults.standard.bool(forKey: "has_seen_swipe_gesture_hint")
        if openCount >= 2 && !hasSeenSwipe {
            DiscoveryTooltipStore.shared.markHomeTipShownThisSession()
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.7) {
                guard !viewModel.filteredConversations.isEmpty else { return }
                firstCardPeekState.offset = -24
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.38) {
                    firstCardPeekState.offset = 0
                    UserDefaults.standard.set(true, forKey: "has_seen_swipe_gesture_hint")
                }
            }
        } else {
            scheduleHomeDiscoveryTooltipIfNeeded()
        }
        if settings.isPaired {
            ActivityManager.shared.reconcileActiveActivities()
            ConnectionManager.shared.ensureStarted()
            if shouldKeepListAutoRefreshActive {
                viewModel.startAutoRefresh()
            }
            handleShareExtensionHandoff()
            Task {
                await viewModel.resumeActive()
                PushNotificationManager.shared.syncAllTokensIfPaired()
                async let projects = ProjectCacheManager.shared.fetchAndCacheProjects()
                async let mcp: Void = CacheManager.shared.fetchAndCacheMcpAndSkills()
                _ = await (projects, mcp)
            }
        }
        if let pendingRoute = PushNotificationManager.shared.consumePendingRoute() {
            handleNotificationRoute(pendingRoute)
        }
        PushNotificationManager.shared.hasBlockingModalPresented = hasBlockingModalPresented
    }

    private func handleAppDidBecomeActive() {
        ActivityManager.shared.reconcileActiveActivities()
        handleShareExtensionHandoff()
        if AppSettings.shared.isPaired {
            ConnectionManager.shared.ensureStarted()
            if shouldKeepListAutoRefreshActive {
                viewModel.startAutoRefresh()
            }
            GatewayProfileStore.shared.refreshInactiveSummaries(force: false, minInterval: 45.0)
            Task {
                if shouldKeepListAutoRefreshActive {
                    await viewModel.resumeActive()
                }
                PushNotificationManager.shared.syncAllTokensIfPaired()
                await ProjectCacheManager.shared.fetchAndCacheProjects()
                if !AppSettings.shared.isDemoMode {
                    versionGuard.checkIfNeeded(force: false, allowAlert: true)
                }
            }
        }
        if let pendingRoute = PushNotificationManager.shared.consumePendingRoute() {
            handleNotificationRoute(pendingRoute)
        } else if navigationPath.isEmpty && !hasBlockingModalPresented {
            AppReviewManager.shared.flushBackgroundDelightIfReady(delay: 1.2) {
                PushNotificationManager.shared.activeViewingCascadeId == nil
                    && !PushNotificationManager.shared.hasBlockingModalPresented
            }
        }
    }

    private func handleAllGatewaysCleared() {
        isPairingInProgress = false
        navTitleState.isCollapsed = false
        navTitleState.isPressed = false
        workbenchChromePinState.reset()
        viewModel.stopAutoRefresh()
        viewModel.conversations.removeAll()
        viewModel.resetBranchExpansionState()
        viewModel.selectedWorkspaceFilter = nil
        viewModel.errorMessage = nil
        viewModel.isLoading = false
        chatSessionStore.clearAll()
        if !navigationPath.isEmpty { suppressNextReturnedHighlight = true }
        lastReturnedConversationID = nil
        clearNavigationPathSafely()
        showSettings = false
        CacheManager.shared.clearCache()
        DocumentCacheManager.shared.clearCache()
        RoamingDraftSyncManager.shared.clearAllStorage()
    }

    private func handleTokenRevoked(_ notification: Notification) {
        if let notifEpoch = notification.userInfo?["epoch"] as? UInt64,
           notifEpoch != GatewayRuntimeState.shared.epoch {
            return
        }
        let hasRemaining = settings.unpairActiveProfile()
        if !hasRemaining {
            handleAllGatewaysCleared()
        }
    }
    
    private func openAddGatewayFlow() {
        if AVCaptureDevice.authorizationStatus(for: .video) == .restricted {
            showManualInput = true
        } else {
            showQRScanner = true
        }
    }

    private var pendingPairingConfirmText: String {
        guard let info = pendingPairing else {
            return String(localized: "请确认这是你自己的电脑网关，不要配对来历不明的链接。")
        }
        let scheme = info.ssl ? "HTTPS" : "HTTP"
        let gatewayName = info.gatewayDisplayName
        return String(localized: "目标 \(info.host):\(info.port)（\(scheme)）。请确认这是你自己的 \(gatewayName)，不要配对来历不明的链接。", locale: AppUILanguage.westernDigitLocale)
    }
    
    @MainActor
    private func startPairing(info: PairingInfo) {
        let wasDemoMode = settings.isDemoMode
        let hadExistingGateway = settings.isPaired && !wasDemoMode && GatewayProfileStore.shared.activeProfile != nil
        showQRScanner = false
        showManualInput = false
        pendingPairing = nil
        viewModel.errorMessage = nil
        isPairingInProgress = true
        
        Task {
            do {
                _ = try await PairingService.shared.pair(with: info)
                settings.refreshPairedState()
                if wasDemoMode {
                    dismissAllModals()
                    if !navigationPath.isEmpty { suppressNextReturnedHighlight = true }
                    lastReturnedConversationID = nil
                    clearNavigationPathSafely()
                    chatSessionStore.clearAll()
                }
                AppReviewManager.shared.recordActiveDayIfEligible()
                viewModel.startAutoRefresh()
                await viewModel.fetchConversations()
                await ProjectCacheManager.shared.fetchAndCacheProjects()
                isPairingInProgress = false
            } catch {
                isPairingInProgress = false
                if !hadExistingGateway {
                    settings.unpair()
                }
                pairingErrorMessage = error.localizedDescription
            }
        }
    }
    
    @MainActor
    private func confirmPendingPairing() async {
        guard let info = pendingPairing else { return }
        startPairing(info: info)
    }

    @MainActor
    private func presentPairingPromptAfterDismissingModals(_ action: @escaping @MainActor () -> Void) {
        let hadModal = dismissAllModals()
        let hasPresentedVC = Self.activePresentedViewController() != nil
        if !hadModal && !hasPresentedVC {
            action()
            return
        }
        pendingPairingPromptTask = Task { @MainActor in
            let deadline = Date().addingTimeInterval(0.9)
            try? await Task.sleep(nanoseconds: 380_000_000)
            while !Task.isCancelled,
                  Self.activePresentedViewController() != nil,
                  Date() < deadline {
                try? await Task.sleep(nanoseconds: 60_000_000)
            }
            guard !Task.isCancelled else { return }
            if Self.activePresentedViewController() == nil {
                try? await Task.sleep(nanoseconds: 80_000_000)
            }
            guard !Task.isCancelled else { return }
            pendingPairingPromptTask = nil
            action()
        }
    }
    
    /// A document handed over by another app ("用其他应用打开" / share sheet "open in").
    private func handleSharedFile(_ url: URL) {
        guard settings.isPaired else {
            // Only remove private app-container Documents/Inbox copies; never delete user in-place Files/iCloud documents.
            if ShareInbox.isInsideAppDocumentsInbox(url) {
                try? FileManager.default.removeItem(at: url)
            }
            pairingErrorMessage = String(localized: "请先完成配对，再分享内容到 Multigravity")
            return
        }
        shareInbox.receive([url])
    }

    /// Consumes completed batches staged by `ShareExtension` in the shared App Group container.
    private func handleShareExtensionHandoff(preferredBatchId: String? = nil) {
        guard settings.isPaired else {
            if shareInbox.hasPendingAppGroupBatch() {
                shareInbox.discardAppGroupInbox()
                pairingErrorMessage = String(localized: "请先完成配对，再分享内容到 Multigravity")
            } else if preferredBatchId != nil {
                pairingErrorMessage = String(localized: "请先完成配对，再分享内容到 Multigravity")
            }
            return
        }
        shareInbox.receiveFromAppGroup(preferredBatchId: preferredBatchId)
    }

    private func handleDeepLink(_ url: URL) {
        guard let scheme = url.scheme?.lowercased(),
              scheme == "antigravity" || scheme == "agy" || scheme == "multigravity" else { return }
        let normalizedHost = url.host?.lowercased()
        let urlComponents = URLComponents(url: url, resolvingAgainstBaseURL: false)
        let gwParam = urlComponents?.queryItems?.first(where: { $0.name == "gw" || $0.name == "gatewayId" })?.value

        // Handle multigravity://share?batch=... handoff from ShareExtension
        if normalizedHost == ShareExtensionHandoff.deepLinkHost.lowercased() {
            let batchId = urlComponents?.queryItems?.first(where: { $0.name == "batch" })?.value
            handleShareExtensionHandoff(preferredBatchId: batchId)
            return
        }
        
        // Handle agy://pair pairing deep link
        if normalizedHost == "pair" {
            let parseResult = PairingService.shared.parsePairingURI(url.absoluteString)
            presentPairingPromptAfterDismissingModals {
                switch parseResult {
                case .success(let info):
                    pendingPairing = info
                    showPairingConfirm = true
                case .failure(let err):
                    pairingErrorMessage = err.localizedDescription
                }
            }
            return
        }

        // Handle antigravity://quota deep link (from Lock Screen / Home Screen / CarPlay Quota Widget / Quota Alert)
        if normalizedHost == "quota" {
            switchGatewayIfNeeded(gatewayId: gwParam)
            openAccountQuotaSheet()
            return
        }

        // Handle Home Screen Quick Actions & Shortcuts URLs (new-chat / new-workspace / camera / scan)
        if let host = normalizedHost, let quickAction = HomeScreenQuickAction(urlHost: host) {
            handleQuickAction(quickAction)
            return
        }
        
        // Handle antigravity://conversations or antigravity://home deep link (from Agent Status Widget)
        if normalizedHost == "conversations" || normalizedHost == "home" {
            switchGatewayIfNeeded(gatewayId: gwParam)
            dismissAllModals()
            clearNavigationPathSafely()
            return
        }

        // Handle recording action deep link (e.g. from Dynamic Island / Lock Screen Live Activity)
        if normalizedHost == "recording" {
            let action = urlComponents?.queryItems?.first(where: { $0.name == "action" })?.value ?? "stop"
            let rawCid = urlComponents?.queryItems?.first(where: { $0.name == "cascadeId" })?.value ?? ""
            let cascadeId = CacheManager.isValidCascadeId(rawCid) ? rawCid : ""
            let actionToken = urlComponents?.queryItems?.first(where: { $0.name == "token" })?.value
            let sendImmediately = (action == "send")
            
            guard AudioRecorderManager.shared.finishRecordingFromLiveActivity(
                sendImmediately: sendImmediately,
                targetCascadeId: cascadeId,
                actionToken: actionToken
            ) != nil else {
                return
            }
            
            if !cascadeId.isEmpty {
                switchGatewayIfNeeded(gatewayId: gwParam, fallbackCascadeId: cascadeId)
                openConversationById(cascadeId)
            } else {
                dismissAllModals()
            }
            return
        }
        
        let cascadeId: String
        if normalizedHost == "cascade" {
            cascadeId = url.path.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        } else if let host = url.host, !host.isEmpty {
            cascadeId = host
        } else {
            cascadeId = url.lastPathComponent
        }
        
        guard CacheManager.isValidCascadeId(cascadeId) else { return }
        switchGatewayIfNeeded(gatewayId: gwParam, fallbackCascadeId: cascadeId)
        openConversationById(cascadeId)
    }

    private func handleQuickAction(_ action: HomeScreenQuickAction) {
        guard !isPairingInProgress else { return }
        guard settings.isPaired else {
            if showQRScanner { return }
            let hadOtherModal = dismissAllModals()
            if hadOtherModal {
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.38) {
                    guard !settings.isPaired, !isPairingInProgress else { return }
                    showQuickActionUnpairedAlert = true
                }
            } else {
                showQuickActionUnpairedAlert = true
            }
            return
        }

        switch action {
        case .newChat:
            dismissAllModals()
            let session = CacheManager.shared.createLocalDraftSession(project: .pureChat)
            navigationPath = [session.toConversationItem()]

        case .newWorkspace:
            let hadOtherModal = dismissAllModals(excludingNewConversation: true)
            if showNewConversation { return }
            if hadOtherModal {
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.38) {
                    guard settings.isPaired else { return }
                    showNewConversation = true
                }
            } else {
                showNewConversation = true
            }

        case .camera, .scan:
            let hadOtherModal = dismissAllModals()
            let launchAction: HomeScreenQuickAction.ChatLaunchAction = (action == .camera) ? .camera : .documentScanner
            let openCaptureChat = {
                guard settings.isPaired else { return }
                let session = CacheManager.shared.createLocalDraftSession(project: .pureChat)
                let item = session.toConversationItem()
                pendingChatLaunchActions[item.id] = launchAction
                navigationPath = [item]
            }
            if hadOtherModal {
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.38) {
                    openCaptureChat()
                }
            } else {
                openCaptureChat()
            }
        }
    }
    
    private typealias ConversationListRow = ConversationListViewModel.ListDisplayRow

    private func aggregateFolderStatus(
        for groups: [ConversationListViewModel.BranchGroup],
        activeDraftIDs: Set<String>? = nil
    ) -> (status: BranchAggregateStatus, unreadCount: Int, workingCount: Int) {
        let allItems = groups.flatMap { [$0.root] + $0.branches }
        let unreadCount = allItems.filter(\.isUnread).count
        let workingCount = allItems.filter(\.isWorking).count
        if allItems.contains(where: { $0.status.needsAction }) {
            return (.action, unreadCount, workingCount)
        }
        if allItems.contains(where: { $0.status.isError }) {
            return (.error, unreadCount, workingCount)
        }
        if workingCount > 0 {
            return (.working, unreadCount, workingCount)
        }
        if let activeDraftIDs {
            if allItems.contains(where: { $0.isDraft || activeDraftIDs.contains($0.id) }) {
                return (.draft, unreadCount, workingCount)
            }
        } else if allItems.contains(where: { $0.isDraft || CacheManager.shared.hasDraft(for: $0.id) }) {
            return (.draft, unreadCount, workingCount)
        }
        if unreadCount > 0 {
            return (.unread, unreadCount, workingCount)
        }
        return (.none, 0, 0)
    }

    private func handleDisplayRowMove(
        from source: IndexSet,
        to destination: Int,
        rows: [ConversationListRow],
        sections: [ConversationListViewModel.WorkspaceSection]
    ) {
        guard let fromIndex = source.first, rows.indices.contains(fromIndex) else { return }
        let epoch = GatewayRuntimeState.shared.epoch
        switch rows[fromIndex] {
        case .workspaceHeader(let draggedSection, _):
            guard viewModel.canDragReorderFolders else { return }
            let peerHeaders: [(rowIdx: Int, section: ConversationListViewModel.WorkspaceSection)] = rows.enumerated().compactMap { idx, row in
                if case .workspaceHeader(let sec, _) = row, sec.isPinned == draggedSection.isPinned {
                    return (idx, sec)
                }
                return nil
            }
            let otherPeers = peerHeaders.filter { $0.section.id != draggedSection.id }
            guard !otherPeers.isEmpty else { return }
            let moved: Bool
            if destination > fromIndex {
                if let passed = otherPeers.last(where: { $0.rowIdx < destination }) {
                    moved = viewModel.moveFolder(draggedSection.id, relativeTo: passed.section.id, after: true, in: sections, gatewayEpoch: epoch)
                } else {
                    moved = viewModel.moveFolder(draggedSection.id, relativeTo: otherPeers[0].section.id, after: false, in: sections, gatewayEpoch: epoch)
                }
            } else {
                if let nextPeer = otherPeers.first(where: { $0.rowIdx >= destination }) {
                    moved = viewModel.moveFolder(draggedSection.id, relativeTo: nextPeer.section.id, after: false, in: sections, gatewayEpoch: epoch)
                } else if let lastPeer = otherPeers.last {
                    moved = viewModel.moveFolder(draggedSection.id, relativeTo: lastPeer.section.id, after: true, in: sections, gatewayEpoch: epoch)
                } else {
                    moved = false
                }
            }
            if moved {
                UISelectionFeedbackGenerator().selectionChanged()
                reorderVisualSyncToken &+= 1
                let movedID = draggedSection.id
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.1) {
                    pendingFolderScrollAnchor = .center
                    pendingFolderScrollTargetID = movedID
                    pulseHighlightedFolder(movedID)
                }
            }

        case .conversation(let draggedItem, _, _, _, _, _):
            guard viewModel.canDragReorderConversations, !draggedItem.isDraft else { return }
            let peerConvs: [(rowIdx: Int, item: ConversationItem)] = rows.enumerated().compactMap { idx, row in
                if case .conversation(let item, _, _, _, _, _) = row,
                   !item.isDraft,
                   item.manualFolderID == draggedItem.manualFolderID,
                   item.isPinned == draggedItem.isPinned {
                    return (idx, item)
                }
                return nil
            }
            let otherPeers = peerConvs.filter { $0.item.id != draggedItem.id }
            guard !otherPeers.isEmpty else { return }
            let moved: Bool
            if destination > fromIndex {
                if let passed = otherPeers.last(where: { $0.rowIdx < destination }) {
                    moved = viewModel.moveConversation(draggedItem.id, relativeTo: passed.item, after: true, gatewayEpoch: epoch, animated: false)
                } else {
                    moved = viewModel.moveConversation(draggedItem.id, relativeTo: otherPeers[0].item, after: false, gatewayEpoch: epoch, animated: false)
                }
            } else {
                if let nextPeer = otherPeers.first(where: { $0.rowIdx >= destination }) {
                    moved = viewModel.moveConversation(draggedItem.id, relativeTo: nextPeer.item, after: false, gatewayEpoch: epoch, animated: false)
                } else if let lastPeer = otherPeers.last {
                    moved = viewModel.moveConversation(draggedItem.id, relativeTo: lastPeer.item, after: true, gatewayEpoch: epoch, animated: false)
                } else {
                    moved = false
                }
            }
            if moved {
                reorderVisualSyncToken &+= 1
                UISelectionFeedbackGenerator().selectionChanged()
            }

        case .workspaceOverflow, .branchDrawer:
            break
        }
    }

    private var compactBackgroundTasksPill: some View {
        compactBackgroundTasksPillView(iconOnlyCount: false)
    }

    private func compactBackgroundTasksPillView(iconOnlyCount: Bool) -> some View {
        let total = viewModel.globalBackgroundTasks.count
        return Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            showBackgroundTasksSheet = true
        } label: {
            HStack(spacing: iconOnlyCount ? 3.5 : 4.5) {
                TerminalRunningIndicator(size: 11, color: .indigo)
                Text(iconOnlyCount ? "\(total)" : String(localized: "\(total) 后台", locale: AppUILanguage.westernDigitLocale))
                    .font(.system(size: 11.5, weight: .semibold).monospacedDigit())
                    .foregroundStyle(.indigo)
                    .lineLimit(1)
            }
            .fixedSize(horizontal: true, vertical: false)
            .padding(.horizontal, iconOnlyCount ? 7 : 8.5)
            .padding(.vertical, 5)
            .background(Color.indigo.opacity(colorScheme == .dark ? 0.16 : 0.11), in: Capsule())
            .overlay(
                Capsule()
                    .stroke(Color.indigo.opacity(0.28), lineWidth: 0.7)
            )
            .contentShape(Capsule())
        }
        .buttonStyle(.borderless)
        .accessibilityLabel(String(localized: "\(total) 个后台任务运行中", locale: AppUILanguage.westernDigitLocale))
    }

    private func statusQuickFilterBar(counts: ConversationListViewModel.StatusFilterCounts) -> some View {
        let visibleFilters = ConversationListViewModel.StatusQuickFilter.allCases

        return ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 6) {
                ForEach(visibleFilters, id: \.rawValue) { filter in
                    let isSelected = viewModel.selectedStatusFilter == filter
                    let count = counts.count(for: filter)
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        conversationDragState.reset()
                        withAnimation(.snappy(duration: 0.22, extraBounce: 0)) {
                            viewModel.selectedStatusFilter = (isSelected && filter != .all) ? .all : filter
                        }
                    } label: {
                        HStack(spacing: 4.5) {
                            if filter == .running && count > 0 {
                                Circle()
                                    .fill(isSelected ? Color.white : Color.green)
                                    .frame(width: 5.5, height: 5.5)
                            } else if filter == .needsAction && count > 0 {
                                Circle()
                                    .fill(isSelected ? Color.white : Color.blue)
                                    .frame(width: 5.5, height: 5.5)
                            } else if filter == .error && count > 0 {
                                Circle()
                                    .fill(isSelected ? Color.white : Color.red)
                                    .frame(width: 5.5, height: 5.5)
                            }
                            Text(filter.title)
                                .font(.system(size: 12, weight: isSelected ? .semibold : .medium))
                                .lineLimit(1)
                            if count > 0 || filter == .all {
                                Text("\(count)")
                                    .font(.system(size: 11, weight: .semibold).monospacedDigit())
                                    .opacity(isSelected ? 0.92 : 0.58)
                            }
                        }
                        .foregroundStyle(isSelected ? Color.white : Color.primary.opacity(0.78))
                        .padding(.horizontal, 10)
                        .padding(.vertical, 5.5)
                        .background(
                            Capsule()
                                .fill(isSelected ? Color.indigo : Color(uiColor: .secondarySystemBackground))
                        )
                        .overlay(
                            Capsule()
                                .stroke(
                                    isSelected ? Color.white.opacity(0.16) : Color.primary.opacity(0.06),
                                    lineWidth: 0.7
                                )
                        )
                        .contentShape(Capsule())
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(.vertical, 1)
        }
    }

    @ViewBuilder
    private func groupingDisplayMenuContent() -> some View {
        let currentGroupBy = settings.conversationGroupBy
        let isCreation = settings.conversationListOrder == .creationTime
        let isArchivedOnly = viewModel.selectedWorkspaceFilter == .archived

        Menu {
            ForEach(AppSettings.ConversationGroupBy.allCases) { mode in
                Button {
                    guard settings.conversationGroupBy != mode else { return }
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    conversationDragState.reset()
                    if let active = viewModel.selectedWorkspaceFilter, !active.isArchived {
                        clearWorkspaceFilter()
                    }
                    withAnimation(.snappy(duration: 0.26, extraBounce: 0)) {
                        settings.conversationGroupBy = mode
                    }
                } label: {
                    Label(
                        mode.displayName,
                        systemImage: currentGroupBy == mode ? "checkmark" : mode.iconName
                    )
                }
            }
        } label: {
            Label(
                String(localized: "分组依据：\(currentGroupBy.displayName)"),
                systemImage: currentGroupBy.iconName
            )
        }

        Menu {
            Button {
                guard settings.conversationListOrder != .creationTime else { return }
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                withAnimation(.snappy(duration: 0.26, extraBounce: 0)) {
                    settings.conversationListOrder = .creationTime
                }
                viewModel.handleLocalOrderModeChanged()
            } label: {
                Label(
                    String(localized: "手动排序（创建时间）"),
                    systemImage: isCreation ? "checkmark" : "arrow.up.arrow.down"
                )
            }

            Button {
                guard settings.conversationListOrder != .recentActivity else { return }
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                withAnimation(.snappy(duration: 0.26, extraBounce: 0)) {
                    settings.conversationListOrder = .recentActivity
                }
                viewModel.handleLocalOrderModeChanged()
            } label: {
                Label(
                    String(localized: "最近活动"),
                    systemImage: !isCreation ? "checkmark" : "clock.arrow.circlepath"
                )
            }
        } label: {
            Label(
                isCreation
                    ? String(localized: "排序方式：手动排序")
                    : String(localized: "排序方式：最近活动"),
                systemImage: isCreation ? "arrow.up.arrow.down" : "clock.arrow.circlepath"
            )
        }

        if currentGroupBy == .project && !isCreation {
            let projectsFollowActivity = settings.sortProjectFoldersByRecentActivity
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                conversationDragState.reset()
                withAnimation(.snappy(duration: 0.26, extraBounce: 0)) {
                    settings.sortProjectFoldersByRecentActivity.toggle()
                }
            } label: {
                Label(
                    String(localized: "项目按最近活动排序"),
                    systemImage: projectsFollowActivity ? "checkmark.circle.fill" : "arrow.up.arrow.down"
                )
            }
        }

        Divider()

        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            if isArchivedOnly {
                clearWorkspaceFilter()
            } else {
                selectWorkspaceFilter(.archived)
            }
        } label: {
            Label(
                String(localized: "仅已归档"),
                systemImage: isArchivedOnly ? "checkmark.circle.fill" : "archivebox"
            )
        }
    }

    private func groupCountSummaryText(count: Int, groupBy: AppSettings.ConversationGroupBy) -> String {
        switch groupBy {
        case .project:
            return String(localized: "\(count) 个项目", locale: AppUILanguage.westernDigitLocale)
        case .repo:
            return String(localized: "\(count) 个代码库", locale: AppUILanguage.westernDigitLocale)
        case .environment:
            return String(localized: "\(count) 个环境", locale: AppUILanguage.westernDigitLocale)
        case .status:
            return String(localized: "\(count) 个状态", locale: AppUILanguage.westernDigitLocale)
        case .none:
            return String(localized: "全部会话")
        }
    }

    private func sectionHeaderIconName(for section: ConversationListViewModel.WorkspaceSection) -> String {
        if section.groupBy == .project {
            return section.isPureChat ? "bubble.left.and.bubble.right.fill" : "folder.fill"
        }
        return section.iconName
    }

    private func sectionHeaderIconColor(for section: ConversationListViewModel.WorkspaceSection) -> Color {
        switch section.groupBy {
        case .project:
            return section.isPinned ? .orange : .indigo
        case .repo:
            return section.isPureChat ? .secondary : .teal
        case .environment:
            if section.id == "env:cloud" { return .cyan }
            if section.id == "env:scheduled" { return .orange }
            if section.id.hasPrefix("env:remote:") { return .teal }
            return .indigo
        case .status:
            switch section.id {
            case "status:action": return .blue
            case "status:running": return .green
            case "status:error": return .red
            case "status:unread": return .blue
            default: return .secondary
            }
        case .none:
            return .indigo
        }
    }

    private func workspaceSectionsToolbar(sections: [ConversationListViewModel.WorkspaceSection]) -> some View {
        let isGrouped = viewModel.isGroupedByWorkspace
        let groupBy = settings.conversationGroupBy
        let allCollapsed = isGrouped && viewModel.areAllFoldersCollapsed(in: sections)
        let isCreation = settings.conversationListOrder == .creationTime
        let countSummary = groupCountSummaryText(count: sections.count, groupBy: groupBy)

        let leadingControl = Group {
            if isGrouped && sections.count > 1 {
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    workspaceDrawer.open(animated: true)
                } label: {
                    HStack(spacing: 5) {
                        Image(systemName: "sidebar.leading")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(.indigo)
                        Text(countSummary)
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundStyle(.primary.opacity(0.88))
                            .lineLimit(1)
                    }
                    .fixedSize(horizontal: true, vertical: false)
                    .padding(.horizontal, 9.5)
                    .padding(.vertical, 5)
                    .background(Color(uiColor: .secondarySystemBackground), in: Capsule())
                    .overlay(
                        Capsule()
                            .stroke(Color.primary.opacity(0.06), lineWidth: 0.7)
                    )
                    .contentShape(Capsule())
                }
                .buttonStyle(.borderless)
                .accessibilityHint(String(localized: "打开左侧分组快速定位抽屉，也可从屏幕左边缘右滑唤出"))
            } else {
                HStack(spacing: 5) {
                    Image(systemName: isGrouped ? groupBy.iconName : "tray.full.fill")
                        .font(.system(size: 10.5, weight: .semibold))
                        .foregroundStyle(.secondary)
                    Text(countSummary)
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                }
                .fixedSize(horizontal: true, vertical: false)
            }
        }

        @ViewBuilder
        func collapseControlView(iconOnly: Bool) -> some View {
            if isGrouped && sections.count > 1 && viewModel.selectedStatusFilter == .all {
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    conversationDragState.reset()
                    withAnimation(.snappy(duration: 0.26, extraBounce: 0)) {
                        viewModel.toggleAllFoldersCollapse(in: sections)
                    }
                } label: {
                    HStack(spacing: 3.5) {
                        Image(systemName: allCollapsed ? MgySymbol.expandAll : MgySymbol.collapseAll)
                            .font(.system(size: 9.5, weight: .bold))
                        if !iconOnly {
                            Text(allCollapsed ? String(localized: "展开") : String(localized: "收起"))
                                .font(.system(size: 11.5, weight: .medium))
                                .lineLimit(1)
                        }
                    }
                    .fixedSize(horizontal: true, vertical: false)
                    .foregroundStyle(.secondary)
                    .padding(.horizontal, iconOnly ? 7.5 : 8.5)
                    .padding(.vertical, 5)
                    .background(Color(uiColor: .secondarySystemBackground), in: Capsule())
                    .overlay(
                        Capsule()
                            .stroke(Color.primary.opacity(0.06), lineWidth: 0.7)
                    )
                    .contentShape(Capsule())
                }
                .buttonStyle(.borderless)
                .accessibilityLabel(allCollapsed ? String(localized: "全部展开") : String(localized: "全部收起"))
            }
        }

        func sortMenuView(compact: Bool) -> some View {
            Menu {
                groupingDisplayMenuContent()
            } label: {
                HStack(spacing: compact ? 3.5 : 4) {
                    Image(systemName: groupBy.iconName)
                        .font(.system(size: 10, weight: .semibold))
                    Text("\(groupBy.displayName) · \(isCreation ? String(localized: "手动") : String(localized: "最近"))")
                        .font(.system(size: compact ? 11 : 11.5, weight: .semibold))
                        .lineLimit(1)
                    Image(systemName: "chevron.down")
                        .font(.system(size: 8.5, weight: .bold))
                }
                .fixedSize(horizontal: true, vertical: false)
                .foregroundStyle(.secondary)
                .padding(.horizontal, compact ? 7.5 : 9)
                .padding(.vertical, 5)
                .background(Color(uiColor: .secondarySystemBackground), in: Capsule())
                .overlay(
                    Capsule()
                        .stroke(Color.primary.opacity(0.06), lineWidth: 0.7)
                )
                .contentShape(Capsule())
            }
            .buttonStyle(.borderless)
        }

        return ViewThatFits(in: .horizontal) {
            HStack(spacing: 6) {
                leadingControl
                if !viewModel.globalBackgroundTasks.isEmpty {
                    compactBackgroundTasksPillView(iconOnlyCount: false)
                }
                Spacer(minLength: 4)
                collapseControlView(iconOnly: false)
                sortMenuView(compact: false)
            }
            .padding(.vertical, 1)

            HStack(spacing: 5) {
                leadingControl
                if !viewModel.globalBackgroundTasks.isEmpty {
                    compactBackgroundTasksPillView(iconOnlyCount: false)
                }
                Spacer(minLength: 4)
                collapseControlView(iconOnly: true)
                sortMenuView(compact: false)
            }
            .padding(.vertical, 1)

            HStack(spacing: 5) {
                leadingControl
                if !viewModel.globalBackgroundTasks.isEmpty {
                    compactBackgroundTasksPillView(iconOnlyCount: true)
                }
                Spacer(minLength: 4)
                collapseControlView(iconOnly: true)
                sortMenuView(compact: true)
            }
            .padding(.vertical, 1)

            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 5) {
                    leadingControl
                    if !viewModel.globalBackgroundTasks.isEmpty {
                        compactBackgroundTasksPillView(iconOnlyCount: true)
                    }
                    collapseControlView(iconOnly: true)
                    sortMenuView(compact: true)
                }
                .padding(.vertical, 1)
            }
        }
    }

    @ViewBuilder
    private func folderAggregateBadge(
        status: BranchAggregateStatus,
        unreadCount: Int,
        workingCount: Int
    ) -> some View {
        switch status {
        case .action:
            Text(ConversationStatusBadgeStrings.actionShort)
                .font(.system(size: 10, weight: .bold))
                .foregroundStyle(.blue)
                .padding(.horizontal, 6)
                .padding(.vertical, 2)
                .background(Color.blue.opacity(0.15), in: Capsule())
        case .error:
            Text(ConversationStatusBadgeStrings.error)
                .font(.system(size: 10, weight: .bold))
                .foregroundStyle(.red)
                .padding(.horizontal, 6)
                .padding(.vertical, 2)
                .background(Color.red.opacity(0.15), in: Capsule())
        case .working:
            HStack(spacing: 3.5) {
                ProgressView()
                    .controlSize(.mini)
                    .tint(.green)
                Text(workingCount > 1 ? "\(workingCount)" : ConversationStatusBadgeStrings.working)
                    .lineLimit(1)
            }
            .font(.system(size: 10, weight: .bold))
            .foregroundStyle(.green)
            .padding(.horizontal, 6)
            .padding(.vertical, 2)
            .background(Color.green.opacity(0.15), in: Capsule())
        case .draft:
            Text(ConversationStatusBadgeStrings.draft)
                .font(.system(size: 9.5, weight: .bold))
                .foregroundStyle(colorScheme == .dark ? Color.yellow : Color(red: 0.70, green: 0.43, blue: 0.0))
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

    private func workspaceFolderHeaderRow(
        section: ConversationListViewModel.WorkspaceSection,
        allSections: [ConversationListViewModel.WorkspaceSection],
        activeDraftIDs: Set<String>
    ) -> some View {
        let agg = aggregateFolderStatus(for: section.groups, activeDraftIDs: activeDraftIDs)
        let allCollapsed = viewModel.areAllFoldersCollapsed(in: allSections)
        let canDragFolder = viewModel.canDragReorderFolders && viewModel.reorderableFolderPeerCount(for: section.id, in: allSections) >= 2
        let folderSource: FolderOrderDragSource? = canDragFolder
            ? FolderOrderDragSource(
                id: section.id,
                isPinned: section.isPinned,
                epoch: GatewayRuntimeState.shared.epoch
            )
            : nil

        let headerBody = HStack(spacing: 8) {
            HStack(spacing: 6) {
                AccordionChevronImage(isExpanded: !section.isCollapsed, size: 10.5, weight: .bold)
                    .foregroundStyle(.secondary)
                    .animation(.snappy(duration: 0.24, extraBounce: 0), value: section.isCollapsed)
                    .frame(width: 12, height: 12)

                Image(systemName: sectionHeaderIconName(for: section))
                    .font(.system(size: 12.5, weight: .semibold))
                    .foregroundStyle(sectionHeaderIconColor(for: section))

                if section.isPinned {
                    Image(systemName: "pin.fill")
                        .font(.system(size: 9.5, weight: .bold))
                        .foregroundStyle(.orange)
                }

                Text(section.title)
                    .font(.system(size: 13.5, weight: .semibold, design: workspaceDisplayFontDesign(for: section.title, preferDefault: section.isPureChat || section.groupBy == .status || section.groupBy == .environment)))
                    .foregroundStyle(.primary)
                    .lineLimit(1)
                    .truncationMode(.tail)

                if let subtitle = section.subtitle, !subtitle.isEmpty {
                    Text(subtitle)
                        .font(.system(size: 11, design: .monospaced))
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                        .truncationMode(.head)
                }

                if section.isScheduledTask {
                    Image(systemName: "alarm")
                        .font(.system(size: 10.5, weight: .semibold))
                        .foregroundStyle(.secondary)
                        .fixedSize()
                }

                Text("\(section.totalConversationCount)")
                    .font(.system(size: 11, weight: .semibold).monospacedDigit())
                    .foregroundStyle(.secondary)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 1.5)
                    .background(Color(uiColor: .tertiarySystemFill), in: Capsule())
                    .fixedSize()

                Spacer(minLength: 4)

                if section.isCollapsed {
                    folderAggregateBadge(
                        status: agg.status,
                        unreadCount: agg.unreadCount,
                        workingCount: agg.workingCount
                    )
                }
            }
            .padding(.vertical, 6)
            .contentShape(Rectangle())
            .onTapGesture {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                conversationDragState.reset()
                swipedBranchChildId = nil
                withAnimation(.snappy(duration: 0.25, extraBounce: 0)) {
                    viewModel.toggleFolderCollapse(section.id)
                }
            }

            if section.supportsProjectActions {
                Button {
                    startNewConversation(in: section)
                } label: {
                    Image(systemName: "plus")
                        .font(.system(size: 12, weight: .bold))
                        .foregroundStyle(.secondary)
                        .frame(width: 26, height: 26)
                        .background(Color(uiColor: .tertiarySystemFill).opacity(0.85), in: Circle())
                        .contentShape(Circle())
                }
                .buttonStyle(.borderless)
                .accessibilityLabel(String(localized: "在 \(section.title) 新建会话"))
            }
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 2)
        .background(
            RoundedRectangle(cornerRadius: 11, style: .continuous)
                .fill(section.isCollapsed
                      ? Color(uiColor: .secondarySystemBackground).opacity(0.88)
                      : Color.primary.opacity(colorScheme == .dark ? 0.04 : 0.03))
        )
        .contextMenu {
            if section.supportsProjectActions {
                Button {
                    startNewConversation(in: section)
                } label: {
                    Label(String(localized: "在此工作区新建会话"), systemImage: "plus.bubble")
                }

                Button {
                    let targetFilter: ConversationListViewModel.WorkspaceFilter = section.isPureChat
                        ? .chat
                        : .workspace(section.workspaceName)
                    selectWorkspaceFilter(targetFilter)
                } label: {
                    Label(String(localized: "仅看此工作区"), systemImage: "line.3.horizontal.decrease.circle")
                }

                Divider()

                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    withAnimation(.snappy(duration: 0.26, extraBounce: 0)) {
                        viewModel.togglePinFolder(section.id)
                    }
                } label: {
                    Label(
                        section.isPinned ? String(localized: "取消置顶工作区") : String(localized: "置顶工作区"),
                        systemImage: section.isPinned ? "pin.slash" : "pin"
                    )
                }

                if viewModel.canMoveFolder(section.id, down: false, in: allSections) {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        withAnimation(.snappy(duration: 0.26, extraBounce: 0)) {
                            viewModel.moveFolder(section.id, down: false, in: allSections)
                        }
                        let movedID = section.id
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.14) {
                            pendingFolderScrollAnchor = .center
                            pendingFolderScrollTargetID = movedID
                            pulseHighlightedFolder(movedID)
                        }
                    } label: {
                        Label(String(localized: "上移工作区"), systemImage: "arrow.up")
                    }
                }

                if viewModel.canMoveFolder(section.id, down: true, in: allSections) {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        withAnimation(.snappy(duration: 0.26, extraBounce: 0)) {
                            viewModel.moveFolder(section.id, down: true, in: allSections)
                        }
                        let movedID = section.id
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.14) {
                            pendingFolderScrollAnchor = .center
                            pendingFolderScrollTargetID = movedID
                            pulseHighlightedFolder(movedID)
                        }
                    } label: {
                        Label(String(localized: "下移工作区"), systemImage: "arrow.down")
                    }
                }

                if viewModel.hasCustomFolderOrder {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        withAnimation(.snappy(duration: 0.26, extraBounce: 0)) {
                            viewModel.resetCustomFolderOrder()
                        }
                    } label: {
                        Label(String(localized: "恢复默认工作区顺序"), systemImage: "arrow.counterclockwise.circle")
                    }
                }

                if settings.conversationListOrder == .creationTime && section.hasCustomOrder {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        viewModel.resetManualOrder(forFolderID: section.id)
                    } label: {
                        Label(String(localized: "恢复默认创建时间顺序"), systemImage: "arrow.counterclockwise")
                    }
                }

                if let pid = section.projectID, !pid.isEmpty, pid != "outside-of-project" {
                    Divider()
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        pendingArchiveProjectId = pid
                        pendingArchiveProjectName = section.title
                        showArchiveProjectAlert = true
                    } label: {
                        Label(String(localized: "归档项目"), systemImage: "archivebox")
                    }
                }
            }

            if allSections.count > 1 {
                if section.supportsProjectActions {
                    Divider()
                }
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    withAnimation(.snappy(duration: 0.26, extraBounce: 0)) {
                        viewModel.toggleAllFoldersCollapse(in: allSections)
                    }
                } label: {
                    Label(
                        allCollapsed ? String(localized: "展开全部分组") : String(localized: "折叠全部分组"),
                        systemImage: allCollapsed ? "rectangle.expand.vertical" : "rectangle.compress.vertical"
                    )
                }
            }
        }

        return WorkspaceFolderOrderDrop(
            source: folderSource,
            isHighlighted: highlightedFolderID == section.id,
            dragState: conversationDragState,
            header: headerBody,
            onDropFolder: { dragged, after in
                let currentSections = viewModel.makeWorkspaceSections(from: viewModel.filteredConversations)
                return withAnimation(.snappy(duration: 0.28, extraBounce: 0)) {
                    viewModel.moveFolder(
                        dragged.id,
                        relativeTo: section.id,
                        after: after,
                        in: currentSections,
                        gatewayEpoch: dragged.epoch
                    )
                }
            }
        )
    }

    private func workspaceOverflowRow(
        section: ConversationListViewModel.WorkspaceSection,
        activeDraftIDs: Set<String>
    ) -> some View {
        let hiddenAgg = aggregateFolderStatus(for: section.hiddenGroups, activeDraftIDs: activeDraftIDs)
        let isExpanded = section.isOverflowExpanded
        let topLayerShape = UnevenRoundedRectangle(
            topLeadingRadius: 0,
            bottomLeadingRadius: 11,
            bottomTrailingRadius: 11,
            topTrailingRadius: 0,
            style: .continuous
        )
        let secondLayerShape = UnevenRoundedRectangle(
            topLeadingRadius: 0,
            bottomLeadingRadius: 9,
            bottomTrailingRadius: 9,
            topTrailingRadius: 0,
            style: .continuous
        )
        let drawerBg = colorScheme == .dark
            ? Color(uiColor: .tertiarySystemBackground).opacity(0.92)
            : Color(uiColor: .secondarySystemBackground).opacity(0.92)
        let stackPeekBg = colorScheme == .dark
            ? Color(uiColor: .tertiarySystemBackground).opacity(0.50)
            : Color(uiColor: .secondarySystemBackground).opacity(0.55)
        let hairline = Color.primary.opacity(colorScheme == .dark ? 0.10 : 0.08)

        return Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            withAnimation(.snappy(duration: 0.25, extraBounce: 0)) {
                viewModel.toggleFolderOverflow(section.id)
            }
        } label: {
            if isExpanded {
                HStack(spacing: 6) {
                    Image(systemName: "chevron.up")
                        .font(.system(size: 10.5, weight: .semibold))
                        .foregroundStyle(.secondary)
                    Text(String(localized: "收起较早会话（默认显示前 5 条）"))
                        .font(.system(size: 12, weight: .medium))
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                    Spacer(minLength: 4)
                }
                .padding(.horizontal, 13)
                .padding(.vertical, 8.5)
                .background(
                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                        .fill(Color(uiColor: .secondarySystemBackground).opacity(0.68))
                        .overlay(
                            RoundedRectangle(cornerRadius: 10, style: .continuous)
                                .strokeBorder(hairline, lineWidth: 0.7)
                        )
                )
                .contentShape(Rectangle())
            } else {
                VStack(spacing: 0) {
                    HStack(spacing: 7) {
                        Image(systemName: "rectangle.stack")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(.secondary)
                        Text(String(localized: "展开其余 \(section.hiddenOverflowCount) 个会话", locale: AppUILanguage.westernDigitLocale))
                            .font(.system(size: 12, weight: .medium))
                            .foregroundStyle(.primary.opacity(0.76))
                            .lineLimit(1)

                        if hiddenAgg.status != .none {
                            folderAggregateBadge(
                                status: hiddenAgg.status,
                                unreadCount: hiddenAgg.unreadCount,
                                workingCount: hiddenAgg.workingCount
                            )
                        }

                        Spacer(minLength: 4)

                        Image(systemName: "chevron.down")
                            .font(.system(size: 10, weight: .semibold))
                            .foregroundStyle(.secondary.opacity(0.8))
                    }
                    .padding(.horizontal, 13)
                    .padding(.vertical, 8)
                    .background(drawerBg, in: topLayerShape)
                    .overlay(
                        topLayerShape.stroke(hairline, lineWidth: 0.75)
                    )
                    .overlay(alignment: .top) {
                        Rectangle()
                            .fill(Color.primary.opacity(colorScheme == .dark ? 0.14 : 0.08))
                            .frame(height: 0.5)
                    }

                    if section.hiddenOverflowCount >= 2 {
                        secondLayerShape
                            .fill(stackPeekBg)
                            .overlay(
                                secondLayerShape.stroke(hairline.opacity(0.8), lineWidth: 0.65)
                            )
                            .frame(height: 5)
                            .padding(.horizontal, 10)
                    }
                }
                .contentShape(Rectangle())
            }
        }
        .buttonStyle(.plain)
    }

    private func branchGroupDrawer(
        parentId: String,
        branches: [ConversationItem],
        isExpanded: Bool,
        aggregateStatus: BranchAggregateStatus
    ) -> some View {
        let _ = draftsVersion
        let countLabel = branches.count == 1
            ? String(localized: "1 个旁路")
            : String(localized: "\(branches.count) 个旁路", locale: AppUILanguage.westernDigitLocale)
        let previewTitle = branches.first?.title.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let drawerShape = UnevenRoundedRectangle(
            topLeadingRadius: 0,
            bottomLeadingRadius: 12,
            bottomTrailingRadius: 12,
            topTrailingRadius: 0,
            style: .continuous
        )
        let trayBackground = colorScheme == .dark
            ? Color(red: 0.095, green: 0.095, blue: 0.112)
            : Color(red: 0.922, green: 0.925, blue: 0.955)
        // Opaque pre-blended connector tone eliminates any alpha double-compositing at T-junctions
        let connectorColor = colorScheme == .dark
            ? Color(red: 0.23, green: 0.23, blue: 0.45)
            : Color(red: 0.72, green: 0.72, blue: 0.90)

        return VStack(spacing: 0) {
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                swipedBranchChildId = nil
                withAnimation(.snappy(duration: 0.28, extraBounce: 0)) {
                    viewModel.toggleBranchGroup(parentId: parentId, hasAction: aggregateStatus == .action)
                }
            } label: {
                HStack(alignment: .center, spacing: 5) {
                    Image(systemName: "questionmark.bubble")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundColor(.indigo)
                        .frame(width: 12, height: 12)

                    Text(countLabel)
                        .font(.system(size: 11.5, weight: .semibold))
                        .foregroundColor(.indigo)
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)

                    if !isExpanded && !previewTitle.isEmpty {
                        Text("·")
                            .font(.system(size: 11.5, weight: .medium))
                            .foregroundColor(.secondary.opacity(0.75))
                        Text(previewTitle)
                            .font(.system(size: 12))
                            .foregroundColor(.secondary)
                            .lineLimit(1)
                            .truncationMode(.tail)
                    }

                    Spacer(minLength: 4)

                    ZStack(alignment: .trailing) {
                        Group {
                            switch aggregateStatus {
                            case .action:
                                Text(ConversationStatusBadgeStrings.actionShort)
                                    .font(.system(size: 10, weight: .bold))
                                    .lineLimit(1)
                                    .fixedSize(horizontal: true, vertical: false)
                                    .foregroundColor(.blue)
                                    .padding(.horizontal, 5.5)
                                    .padding(.vertical, 1.5)
                                    .background(Color.blue.opacity(0.15))
                                    .cornerRadius(5)
                            case .error:
                                Text(ConversationStatusBadgeStrings.error)
                                    .font(.system(size: 10, weight: .bold))
                                    .lineLimit(1)
                                    .fixedSize(horizontal: true, vertical: false)
                                    .foregroundColor(.red)
                                    .padding(.horizontal, 5.5)
                                    .padding(.vertical, 1.5)
                                    .background(Color.red.opacity(0.15))
                                    .cornerRadius(5)
                            case .working:
                                HStack(spacing: 3.5) {
                                    ProgressView()
                                        .controlSize(.mini)
                                        .tint(.green)
                                    Text(ConversationStatusBadgeStrings.working)
                                        .lineLimit(1)
                                }
                                .fixedSize(horizontal: true, vertical: false)
                                .font(.system(size: 10, weight: .bold))
                                .foregroundColor(.green)
                                .padding(.horizontal, 5.5)
                                .padding(.vertical, 1.5)
                                .background(Color.green.opacity(0.15))
                                .cornerRadius(5)
                            case .draft:
                                Text(ConversationStatusBadgeStrings.draft)
                                    .font(.system(size: 9.5, weight: .bold))
                                    .lineLimit(1)
                                    .fixedSize(horizontal: true, vertical: false)
                                    .foregroundColor(.yellow)
                                    .padding(.horizontal, 5)
                                    .padding(.vertical, 1.5)
                                    .background(Color.yellow.opacity(0.15))
                                    .cornerRadius(5)
                            case .unread:
                                ZStack {
                                    Circle()
                                        .fill(Color.blue.opacity(0.16))
                                        .frame(width: 12, height: 12)
                                    Circle()
                                        .fill(Color.blue)
                                        .frame(width: 5.5, height: 5.5)
                                }
                                .frame(width: 14, height: 14)
                            case .none:
                                EmptyView()
                            }
                        }
                        .opacity(isExpanded ? 0 : 1)
                        .animation(.easeOut(duration: 0.12), value: isExpanded)

                        Text("收起")
                            .font(.system(size: 11, weight: .medium))
                            .foregroundColor(.secondary)
                            .lineLimit(1)
                            .fixedSize(horizontal: true, vertical: false)
                            .opacity(isExpanded ? 1 : 0)
                            .animation(.easeIn(duration: 0.14), value: isExpanded)
                    }

                    Image(systemName: "chevron.down")
                        .font(.system(size: 9.5, weight: .semibold))
                        .foregroundColor(.secondary.opacity(0.85))
                        .rotationEffect(.degrees(isExpanded ? 180 : 0))
                        .animation(.snappy(duration: 0.26, extraBounce: 0), value: isExpanded)
                }
                .padding(.horizontal, 10)
                .frame(maxWidth: .infinity)
                .frame(height: 34)
                .overlay(alignment: .bottomLeading) {
                    Rectangle()
                        .fill(connectorColor)
                        .frame(width: 1.5, height: 6.5)
                        .offset(x: 15.25, y: 0)
                        .opacity(isExpanded ? 1 : 0)
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            VerticalRevealLayout(progress: isExpanded ? 1 : 0) {
                VStack(spacing: 0) {
                    ForEach(Array(branches.enumerated()), id: \.element.id) { idx, child in
                        let isLast = idx == branches.count - 1
                        let bottomPad: CGFloat = isLast ? 8 : 6
                        let childHasDraft = child.isDraft || CacheManager.shared.hasDraft(for: child.id)

                        BranchChildSwipeRow(
                            item: child,
                            hasDraft: childHasDraft,
                            isSelected: usesSplitLayout && selectedConversationID == child.id,
                            isRecentlyReturned: isRecentlyReturnedCard(child.id),
                            isSwipedOpen: swipedBranchChildId == child.id,
                            onSwipeStateChanged: { isOpen in
                                if isOpen {
                                    swipedBranchChildId = child.id
                                } else if swipedBranchChildId == child.id {
                                    swipedBranchChildId = nil
                                }
                            },
                            onWillBeginSwipe: {
                                if swipedBranchChildId != nil && swipedBranchChildId != child.id {
                                    swipedBranchChildId = nil
                                }
                            },
                            onTap: {
                                if swipedBranchChildId != nil {
                                    swipedBranchChildId = nil
                                } else {
                                    openConversation(child)
                                }
                            },
                            onCopyId: {
                                swipedBranchChildId = nil
                                copyConversationId(child.id)
                            },
                            onDelete: {
                                swipedBranchChildId = nil
                                presentRowConfirmation(.delete(child), delay: 0.08)
                            },
                            isSplit: usesSplitLayout,
                            statusBadge: {
                                sideQuestionStatusBadge(item: child, hasDraft: childHasDraft)
                            }
                        )
                        .modifier(rowConfirmationModifier(for: child.id))
                        .padding(.leading, 28)
                        .padding(.trailing, 8)
                        .padding(.bottom, bottomPad)
                        .background(alignment: .leading) {
                            BranchInternalTreeConnector(
                                continuesBelow: !isLast,
                                bottomPadding: bottomPad,
                                spineX: 16,
                                endX: 27,
                                cornerRadius: 6
                            )
                            .stroke(
                                connectorColor,
                                style: StrokeStyle(lineWidth: 1.5, lineCap: .round, lineJoin: .round)
                            )
                            .frame(width: 28)
                        }
                    }
                }
                .opacity(isExpanded ? 1 : 0)
            }
            .allowsHitTesting(isExpanded)
            .accessibilityHidden(!isExpanded)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
        .background(trayBackground)
        .overlay(alignment: .top) {
            VStack(spacing: 0) {
                Rectangle()
                    .fill(colorScheme == .dark ? Color.white.opacity(0.08) : Color.black.opacity(0.07))
                    .frame(height: 0.5)
                LinearGradient(
                    colors: [
                        Color.black.opacity(colorScheme == .dark ? 0.28 : 0.055),
                        Color.clear
                    ],
                    startPoint: .top,
                    endPoint: .bottom
                )
                .frame(height: 3.5)
            }
            .allowsHitTesting(false)
        }
        .overlay {
            DrawerTraySideBottomBorder(bottomRadius: 12)
                .stroke(
                    Color.indigo.opacity(colorScheme == .dark ? 0.24 : 0.17),
                    lineWidth: 0.75
                )
                .allowsHitTesting(false)
        }
        .clipShape(drawerShape)
    }

    private func isRecentlyReturnedCard(_ id: String) -> Bool {
        !usesSplitLayout && !viewModel.isGroupedByWorkspace && lastReturnedConversationID == id
    }

    @ViewBuilder
    private func conversationCard(
        for item: ConversationItem,
        isInWorkspaceFolder: Bool = false,
        isTooltipAnchorCard: Bool = false,
        precomputedHasDraft: Bool? = nil
    ) -> some View {
        let _ = draftsVersion
        let hasDraft = precomputedHasDraft ?? (item.isDraft || CacheManager.shared.hasDraft(for: item.id))
        let isRecording = audioRecorder.isRecording && audioRecorder.currentCascadeId == item.id
        let isRecentlyReturned = !isInWorkspaceFolder && isRecentlyReturnedCard(item.id)

        if item.isSideQuestion {
            sideQuestionStandaloneCard(item: item, hasDraft: hasDraft, isRecentlyReturned: isRecentlyReturned)
        } else {
            standardConversationCard(
                for: item,
                hasDraft: hasDraft,
                isRecording: isRecording,
                isInWorkspaceFolder: isInWorkspaceFolder,
                isTooltipAnchorCard: isTooltipAnchorCard,
                isRecentlyReturned: isRecentlyReturned
            )
        }
    }

    @ViewBuilder
    private func sideQuestionStatusBadge(item: ConversationItem, hasDraft: Bool) -> some View {
        let hasPrimary = item.status.needsAction || item.status.isError || item.isWorking || item.status == .cancelled || item.isUnread
        HStack(spacing: 4) {
            if hasDraft && hasPrimary {
                Text(ConversationStatusBadgeStrings.draft)
                    .font(.system(size: 10, weight: .bold))
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
                    .foregroundColor(colorScheme == .dark ? .yellow : Color(red: 0.70, green: 0.43, blue: 0.0))
                    .padding(.horizontal, 5)
                    .padding(.vertical, 2)
                    .background(colorScheme == .dark ? Color.yellow.opacity(0.15) : Color.orange.opacity(0.14))
                    .cornerRadius(5)
            }
            if item.status.needsAction {
                Text(ConversationStatusBadgeStrings.actionLabel(for: item.actionKind, short: true))
                    .font(.system(size: 10.5, weight: .bold))
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
                    .foregroundColor(.blue)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2)
                    .background(Color.blue.opacity(0.15))
                    .cornerRadius(5)
            } else if item.status.isError {
                Text(ConversationStatusBadgeStrings.error)
                    .font(.system(size: 10.5, weight: .bold))
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
                    .foregroundColor(.red)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2)
                    .background(Color.red.opacity(0.15))
                    .cornerRadius(5)
            } else if item.isWorking {
                HStack(spacing: 4) {
                    ProgressView()
                        .controlSize(.mini)
                        .tint(.green)
                    Text(ConversationStatusBadgeStrings.working)
                        .lineLimit(1)
                }
                .fixedSize(horizontal: true, vertical: false)
                .font(.system(size: 10.5, weight: .bold))
                .foregroundColor(.green)
                .padding(.horizontal, 6)
                .padding(.vertical, 2)
                .background(Color.green.opacity(0.15))
                .cornerRadius(5)
            } else if item.status == .cancelled {
                Text(ConversationStatusBadgeStrings.cancelled)
                    .font(.system(size: 10, weight: .semibold))
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
                    .foregroundColor(.secondary)
                    .padding(.horizontal, 5.5)
                    .padding(.vertical, 2)
                    .background(Color.primary.opacity(0.07))
                    .cornerRadius(5)
            } else if item.isUnread {
                ZStack {
                    Circle()
                        .fill(Color.blue.opacity(0.16))
                        .frame(width: 12, height: 12)
                    Circle()
                        .fill(Color.blue)
                        .frame(width: 5.5, height: 5.5)
                }
                .frame(width: 14, height: 14)
            } else if hasDraft {
                Text(ConversationStatusBadgeStrings.draft)
                    .font(.system(size: 10, weight: .bold))
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
                    .foregroundColor(colorScheme == .dark ? .yellow : Color(red: 0.70, green: 0.43, blue: 0.0))
                    .padding(.horizontal, 5)
                    .padding(.vertical, 2)
                    .background(colorScheme == .dark ? Color.yellow.opacity(0.15) : Color.orange.opacity(0.14))
                    .cornerRadius(5)
            } else if item.attentionDismissed {
                Text(ConversationStatusBadgeStrings.ignored)
                    .font(.system(size: 10, weight: .semibold))
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
                    .foregroundColor(.secondary)
                    .padding(.horizontal, 5.5)
                    .padding(.vertical, 2)
                    .background(Color.primary.opacity(0.07))
                    .cornerRadius(5)
            }
        }
    }

    private func sideQuestionStandaloneCard(
        item: ConversationItem,
        hasDraft: Bool,
        isRecentlyReturned: Bool = false
    ) -> some View {
        VStack(alignment: .leading, spacing: 5) {
            HStack(alignment: .center, spacing: 6) {
                Image(systemName: "questionmark.bubble")
                    .font(.system(size: 11.5, weight: .semibold))
                    .foregroundColor(.indigo)

                Text("旁路")
                    .font(.system(size: 10, weight: .semibold))
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
                    .foregroundColor(.indigo)
                    .padding(.horizontal, 5)
                    .padding(.vertical, 1.5)
                    .background(Color.indigo.opacity(0.12))
                    .clipShape(Capsule())

                Text(item.title)
                    .font(.system(size: 14, weight: .semibold))
                    .lineLimit(1)
                    .truncationMode(.tail)
                    .foregroundColor(.primary)

                Spacer(minLength: 4)

                sideQuestionStatusBadge(item: item, hasDraft: hasDraft)
            }

            HStack(spacing: 6) {
                if let parentTitle = item.branchParentTitle?.trimmingCharacters(in: .whitespacesAndNewlines), !parentTitle.isEmpty {
                    if let pid = item.branchParentId?.trimmingCharacters(in: .whitespacesAndNewlines), !pid.isEmpty {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            NotificationCenter.default.post(name: .openConversationById, object: pid)
                        } label: {
                            HStack(spacing: 3) {
                                Image(systemName: "arrow.uturn.backward")
                                    .flipsForRightToLeftLayoutDirection(true)
                                    .font(.system(size: 9.5, weight: .semibold))
                                Text("来自「\(parentTitle)」")
                                    .font(.system(size: 11.5, weight: .medium))
                                    .lineLimit(1)
                            }
                            .foregroundColor(.indigo)
                        }
                        .buttonStyle(.plain)
                    } else {
                        Text("来自「\(parentTitle)」")
                            .font(.system(size: 11.5))
                            .foregroundColor(.secondary)
                            .lineLimit(1)
                    }
                } else {
                    HStack(spacing: 4) {
                        let wsLabel = item.isPureChat ? String(localized: "独立会话") : item.workspaceName
                        Text(wsLabel)
                            .font(.system(size: 11.5, design: workspaceDisplayFontDesign(for: wsLabel, preferDefault: item.isPureChat)))
                            .foregroundColor(.secondary)
                            .lineLimit(1)
                        if item.isScheduledTask && !item.isPureChat {
                            Image(systemName: "alarm")
                                .font(.system(size: 10, weight: .medium))
                                .foregroundColor(.secondary)
                                .fixedSize()
                                .accessibilityLabel(String(localized: "定时任务"))
                        }
                    }
                }

                Spacer(minLength: 4)

                if !item.relativeTimeString.isEmpty {
                    Text(item.relativeTimeString)
                        .font(.system(size: 11.5))
                        .foregroundColor(.secondary)
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                }
            }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
        .background {
            ZStack {
                Color(uiColor: .secondarySystemBackground).opacity(0.85)
                if isRecentlyReturned {
                    RecentlyReturnedCardStyle.surfaceOverlay(for: colorScheme)
                }
            }
        }
        .overlay(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .stroke(
                    isRecentlyReturned
                        ? RecentlyReturnedCardStyle.borderColor(for: colorScheme)
                        : Color.indigo.opacity(0.20),
                    lineWidth: 0.8
                )
        )
        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        .animation(.easeOut(duration: 0.18), value: isRecentlyReturned)
        .overlay {
            if usesSplitLayout && selectedConversationID == item.id {
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .fill(Color.accentColor.opacity(0.10))
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .stroke(Color.accentColor.opacity(0.55), lineWidth: 1.5)
            }
        }
        .contentShape(.hoverEffect, RoundedRectangle(cornerRadius: 12, style: .continuous))
        .hoverEffect(.highlight)
    }

    private func standardConversationCard(
        for item: ConversationItem,
        hasDraft: Bool,
        isRecording: Bool,
        isInWorkspaceFolder: Bool = false,
        isTooltipAnchorCard: Bool = false,
        isRecentlyReturned: Bool = false
    ) -> some View {
        let indent = CGFloat(min(item.nestingDepth, 3) * 14)
        
        return VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .center, spacing: 6) {
                if item.isPinned {
                    Image(systemName: "pin.fill")
                        .font(.system(size: 11, weight: .bold))
                        .foregroundColor(.orange)
                }
                
                if item.nestingDepth > 0 || (item.parentConversationId != nil && !item.parentConversationId!.isEmpty) {
                    Image(systemName: "arrow.turn.down.right")
                        .flipsForRightToLeftLayoutDirection(true)
                        .font(.system(size: 13, weight: .bold))
                        .foregroundColor(.indigo)
                }

                if item.hasSwarm {
                    SwarmPixelBeeSpriteView(
                        name: "coordinator",
                        pose: item.isSwarmWorking ? .working : .landed,
                        width: 22,
                        height: 18
                    )
                    .fixedSize()
                    .accessibilityLabel(String(localized: "蜂群会话"))
                }
                
                Text(item.title)
                    .font(.system(size: 15.5, weight: .semibold))
                    .lineLimit(1)
                    .truncationMode(.tail)
                    .foregroundColor(.primary)

                if item.isCloud {
                    Image(systemName: "cloud")
                        .font(.system(size: 13, weight: .medium))
                        .foregroundColor(.secondary)
                        .fixedSize()
                        .accessibilityLabel(String(localized: "云端对话"))
                }

                Spacer(minLength: 4)
                
                let hasPrimaryBadge = item.status.needsAction || item.status.isError || item.isWorking || isRecording || item.status == .cancelled || item.isUnread
                if hasDraft && hasPrimaryBadge {
                    Text(ConversationStatusBadgeStrings.draft)
                        .font(.system(size: 11, weight: .bold))
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                        .layoutPriority(1)
                        .foregroundColor(colorScheme == .dark ? .yellow : Color(red: 0.70, green: 0.43, blue: 0.0))
                        .padding(.horizontal, 7)
                        .padding(.vertical, 3)
                        .background(colorScheme == .dark ? Color.yellow.opacity(0.15) : Color.orange.opacity(0.14))
                        .cornerRadius(6)
                }

                if item.status.needsAction {
                    Text(ConversationStatusBadgeStrings.actionLabel(for: item.actionKind, short: false))
                        .font(.system(size: 11, weight: .bold))
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                        .layoutPriority(1)
                        .foregroundColor(.blue)
                        .padding(.horizontal, 7)
                        .padding(.vertical, 3)
                        .background(Color.blue.opacity(0.15))
                        .cornerRadius(6)
                } else if item.status.isError {
                    Text(ConversationStatusBadgeStrings.error)
                        .font(.system(size: 11, weight: .bold))
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                        .layoutPriority(1)
                        .foregroundColor(.red)
                        .padding(.horizontal, 7)
                        .padding(.vertical, 3)
                        .background(Color.red.opacity(0.15))
                        .cornerRadius(6)
                } else if item.isWorking {
                    let isTerminal = item.hasRunningTasks
                    let label = isTerminal ? ConversationStatusBadgeStrings.runningCommand : ConversationStatusBadgeStrings.working
                    HStack(spacing: 4) {
                        if isTerminal {
                            TerminalRunningIndicator(size: 12, color: .green)
                        } else {
                            ProgressView()
                                .controlSize(.mini)
                                .tint(.green)
                        }
                        Text(label)
                            .lineLimit(1)
                    }
                    .fixedSize(horizontal: true, vertical: false)
                    .layoutPriority(1)
                    .font(.system(size: 11, weight: .bold))
                    .foregroundColor(.green)
                    .padding(.horizontal, 7)
                    .padding(.vertical, 3)
                    .background(Color.green.opacity(0.15))
                    .cornerRadius(6)
                } else if isRecording {
                    HStack(spacing: 4) {
                        Circle()
                            .fill(Color.red)
                            .frame(width: 6, height: 6)
                        Text("录音中")
                            .lineLimit(1)
                    }
                    .fixedSize(horizontal: true, vertical: false)
                    .layoutPriority(1)
                    .font(.system(size: 11, weight: .bold))
                    .foregroundColor(.red)
                    .padding(.horizontal, 7)
                    .padding(.vertical, 3)
                    .background(Color.red.opacity(0.15))
                    .cornerRadius(6)
                } else if item.status == .cancelled {
                    Text(ConversationStatusBadgeStrings.cancelled)
                        .font(.system(size: 10.5, weight: .semibold))
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                        .layoutPriority(1)
                        .foregroundColor(.secondary)
                        .padding(.horizontal, 6.5)
                        .padding(.vertical, 2.5)
                        .background(Color.primary.opacity(0.07))
                        .cornerRadius(6)
                } else if item.isUnread {
                    ZStack {
                        Circle()
                            .fill(Color.blue.opacity(0.15))
                            .frame(width: 14, height: 14)
                        Circle()
                            .fill(Color.blue)
                            .frame(width: 6, height: 6)
                    }
                    .frame(width: 16, height: 16)
                } else if hasDraft {
                    Text(ConversationStatusBadgeStrings.draft)
                        .font(.system(size: 11, weight: .bold))
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                        .layoutPriority(1)
                        .foregroundColor(colorScheme == .dark ? .yellow : Color(red: 0.70, green: 0.43, blue: 0.0))
                        .padding(.horizontal, 7)
                        .padding(.vertical, 3)
                        .background(colorScheme == .dark ? Color.yellow.opacity(0.15) : Color.orange.opacity(0.14))
                        .cornerRadius(6)
                } else if item.attentionDismissed {
                    Text(ConversationStatusBadgeStrings.ignored)
                        .font(.system(size: 10.5, weight: .semibold))
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                        .layoutPriority(1)
                        .foregroundColor(.secondary)
                        .padding(.horizontal, 6.5)
                        .padding(.vertical, 2.5)
                        .background(Color.primary.opacity(0.07))
                        .cornerRadius(6)
                }
            }
            
            HStack {
                HStack(spacing: 4) {
                    if isInWorkspaceFolder && settings.conversationGroupBy == .project {
                        if let pr = item.pullRequest {
                            GitHubPRPillBadge(item: pr, compact: true)
                        } else if settings.showConversationBranchBadge, let branch = item.normalizedBranchName {
                            HStack(spacing: 3) {
                                Image(systemName: "arrow.triangle.branch")
                                    .font(.system(size: 9.5, weight: .semibold))
                                Text(branch)
                                    .font(.system(size: 11, weight: .medium, design: .monospaced))
                                    .lineLimit(1)
                                    .truncationMode(.middle)
                            }
                            .padding(.horizontal, 6)
                            .padding(.vertical, 2)
                            .background(Color.primary.opacity(0.06), in: Capsule())
                        } else if settings.conversationListOrder == .creationTime, !item.createdTimeDisplayString.isEmpty {
                            HStack(spacing: 3.5) {
                                Image(systemName: "calendar")
                                    .font(.system(size: 10))
                                Text(String(localized: "创建 \(item.createdTimeDisplayString)"))
                                    .font(.system(size: 11.5))
                                    .lineLimit(1)
                            }
                        } else if item.isScheduledTask && !item.isPureChat {
                            HStack(spacing: 3.5) {
                                Image(systemName: "alarm")
                                    .font(.system(size: 10.5, weight: .medium))
                                Text("定时任务")
                                    .font(.system(size: 11.5))
                                    .lineLimit(1)
                            }
                        }
                    } else {
                        let displayWs = item.isPureChat ? String(localized: "独立会话") : item.workspaceName
                        Button {
                            toggleWorkspaceFilter(for: item)
                        } label: {
                            Image(systemName: item.isPureChat ? "bubble.left" : "folder")
                                .font(.system(size: item.isPureChat ? 10.5 : 11))
                                .frame(width: 15, height: 14)
                                .padding(.vertical, 6)
                                .padding(.horizontal, 5)
                                .contentShape(Rectangle())
                                .modifier(OptionalGlobalRectReporter(isEnabled: isTooltipAnchorCard && navigationPath.isEmpty) { newRect in
                                    guard newRect.width > 0 else { return }
                                    if abs(firstCardWorkspaceIconRect.minY - newRect.minY) > 1 || abs(firstCardWorkspaceIconRect.minX - newRect.minX) > 1 {
                                        tooltipAnchorCoalescer.schedule {
                                            guard navigationPath.isEmpty else { return }
                                            if abs(firstCardWorkspaceIconRect.minY - newRect.minY) > 1 || abs(firstCardWorkspaceIconRect.minX - newRect.minX) > 1 {
                                                firstCardWorkspaceIconRect = newRect
                                                scheduleHomeDiscoveryTooltipIfNeeded()
                                            }
                                        }
                                    }
                                })
                        }
                        .buttonStyle(.borderless)
                        .padding(.vertical, -6)
                        .padding(.horizontal, -5)
                        .accessibilityLabel(String(localized: "筛选 \(displayWs) 的会话"))

                        Text(displayWs)
                            .font(.system(size: 12, design: workspaceDisplayFontDesign(for: displayWs, preferDefault: item.isPureChat)))
                            .lineLimit(1)
                            .allowsHitTesting(false)

                        if item.isScheduledTask && !item.isPureChat {
                            Image(systemName: "alarm")
                                .font(.system(size: 10.5, weight: .medium))
                                .fixedSize()
                                .allowsHitTesting(false)
                                .accessibilityLabel(String(localized: "定时任务"))
                        }

                        if let pr = item.pullRequest {
                            GitHubPRPillBadge(item: pr, compact: true)
                        } else if settings.showConversationBranchBadge, let branch = item.normalizedBranchName {
                            HStack(spacing: 2.5) {
                                Image(systemName: "arrow.triangle.branch")
                                    .font(.system(size: 9, weight: .semibold))
                                Text(branch)
                                    .font(.system(size: 10.5, weight: .medium, design: .monospaced))
                                    .lineLimit(1)
                                    .truncationMode(.middle)
                            }
                            .padding(.horizontal, 5)
                            .padding(.vertical, 1.5)
                            .background(Color.primary.opacity(0.06), in: Capsule())
                        }
                    }
                }
                .foregroundColor(.secondary)
                
                Spacer(minLength: 6)

                if item.queuedCount > 0 {
                    HStack(spacing: 3) {
                        Image(systemName: "text.line.first.and.arrowtriangle.forward")
                            .font(.system(size: 9, weight: .semibold))
                        Text(ConversationStatusBadgeStrings.queued(item.queuedCount))
                            .font(.system(size: 10.5, weight: .semibold))
                            .lineLimit(1)
                    }
                    .foregroundColor(.secondary)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2)
                    .background(Color.primary.opacity(0.06), in: Capsule())
                    .fixedSize(horizontal: true, vertical: false)
                }

                HStack(spacing: 4) {
                    if item.isMuted {
                        Image(systemName: "bell.slash.fill")
                            .font(.system(size: 10.5))
                            .foregroundColor(.secondary.opacity(0.75))
                            .fixedSize()
                            .accessibilityLabel(String(localized: "已静音"))
                    }
                    if item.isDraft || (item.stepCount == 0 && hasDraft) {
                        if !item.relativeTimeString.isEmpty {
                            Text("草稿 • \(item.relativeTimeString)")
                                .font(.system(size: 12))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .fixedSize(horizontal: true, vertical: false)
                        } else {
                            Text("草稿")
                                .font(.system(size: 12))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .fixedSize(horizontal: true, vertical: false)
                        }
                    } else {
                        if !item.relativeTimeString.isEmpty {
                            Text("\(item.stepCount) 步骤 • \(item.relativeTimeString)")
                                .font(.system(size: 12))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .fixedSize(horizontal: true, vertical: false)
                        } else {
                            Text("\(item.stepCount) 步骤")
                                .font(.system(size: 12))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .fixedSize(horizontal: true, vertical: false)
                        }
                    }
                }
            }
        }
        .padding(14)
        .background {
            ZStack {
                Color(uiColor: .secondarySystemBackground)
                if isRecentlyReturned {
                    RecentlyReturnedCardStyle.surfaceOverlay(for: colorScheme)
                }
            }
        }
        .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
        .modifier(RecentlyReturnedCardBorder(isActive: isRecentlyReturned, cornerRadius: 14))
        .animation(.easeOut(duration: 0.18), value: isRecentlyReturned)
        .padding(.leading, indent)
        .overlay {
            if usesSplitLayout && selectedConversationID == item.id {
                RoundedRectangle(cornerRadius: 14, style: .continuous)
                    .fill(Color.accentColor.opacity(0.10))
                RoundedRectangle(cornerRadius: 14, style: .continuous)
                    .stroke(Color.accentColor.opacity(0.55), lineWidth: 1.5)
            }
        }
        .contentShape(.hoverEffect, RoundedRectangle(cornerRadius: 14, style: .continuous))
        .hoverEffect(.highlight)
    }
    
    private static let trashActionImage: UIImage = {
        let size: CGFloat = 40
        let circleDiameter: CGFloat = 38
        
        let format = UIGraphicsImageRendererFormat()
        format.opaque = false
        let renderer = UIGraphicsImageRenderer(size: CGSize(width: size, height: size), format: format)
        
        let img = renderer.image { ctx in
            // 1. Draw solid red circle centered with 1pt inset for anti-aliasing
            let circleOffset = (size - circleDiameter) / 2
            let circleRect = CGRect(x: circleOffset, y: circleOffset, width: circleDiameter, height: circleDiameter)
            UIColor.systemRed.setFill()
            ctx.cgContext.fillEllipse(in: circleRect)
            
            // 2. Draw white trash icon centered inside the circle
            let config = UIImage.SymbolConfiguration(pointSize: 16, weight: .semibold)
            if let baseSymbol = UIImage(systemName: "trash", withConfiguration: config) {
                let symbol = baseSymbol.withTintColor(.white, renderingMode: .alwaysOriginal)
                let trashX = (size - symbol.size.width) / 2
                let trashY = (size - symbol.size.height) / 2
                symbol.draw(at: CGPoint(x: trashX, y: trashY))
            }
        }
        return img.withRenderingMode(.alwaysOriginal)
    }()

    private static func makeSwipeCircleImage(fill: UIColor, symbolName: String, pointSize: CGFloat = 15) -> UIImage {
        let size: CGFloat = 40
        let circleDiameter: CGFloat = 38
        let format = UIGraphicsImageRendererFormat()
        format.opaque = false
        let renderer = UIGraphicsImageRenderer(size: CGSize(width: size, height: size), format: format)
        let img = renderer.image { ctx in
            let circleOffset = (size - circleDiameter) / 2
            let circleRect = CGRect(x: circleOffset, y: circleOffset, width: circleDiameter, height: circleDiameter)
            fill.setFill()
            ctx.cgContext.fillEllipse(in: circleRect)
            let config = UIImage.SymbolConfiguration(pointSize: pointSize, weight: .semibold)
            if let baseSymbol = UIImage(systemName: symbolName, withConfiguration: config) {
                let symbol = baseSymbol.withTintColor(.white, renderingMode: .alwaysOriginal)
                let iconX = (size - symbol.size.width) / 2
                let iconY = (size - symbol.size.height) / 2
                symbol.draw(at: CGPoint(x: iconX, y: iconY))
            }
        }
        return img.withRenderingMode(.alwaysOriginal)
    }

    private static let pinActiveImage: UIImage = makeSwipeCircleImage(fill: .systemGray, symbolName: "pin.slash.fill")
    private static let pinInactiveImage: UIImage = makeSwipeCircleImage(fill: .systemOrange, symbolName: "pin.fill")
    private static let archiveActiveImage: UIImage = makeSwipeCircleImage(fill: .systemIndigo, symbolName: "tray.and.arrow.up.fill")
    private static let archiveInactiveImage: UIImage = makeSwipeCircleImage(fill: .systemSlateGrayCompatible, symbolName: "archivebox.fill")
    private static let ignoreMuteImage: UIImage = makeSwipeCircleImage(fill: .systemGray, symbolName: "bell.slash.fill")
    private static let ignoreRestoreImage: UIImage = makeSwipeCircleImage(fill: .systemTeal, symbolName: "bell.badge.fill")

    private static func pinActionImage(isPinned: Bool) -> UIImage {
        isPinned ? pinActiveImage : pinInactiveImage
    }

    private static func archiveActionImage(isArchived: Bool) -> UIImage {
        isArchived ? archiveActiveImage : archiveInactiveImage
    }

    private static func ignoreActionImage(isRestoring: Bool) -> UIImage {
        isRestoring ? ignoreRestoreImage : ignoreMuteImage
    }
}

private extension UIColor {
    static var systemSlateGrayCompatible: UIColor {
        UIColor(red: 0.39, green: 0.45, blue: 0.55, alpha: 1.0)
    }
}

private enum SwipeActionAdjuster {
    static let activateOnce: Void = {
        // Center swipe action button in card's vacated area by shifting 16pt (compensating for 16pt card margin).
        // Always add/replace `layoutSubviews` strictly on the target private swipe-action class via `class_addMethod`
        // so we NEVER mutate `UIButton.layoutSubviews` / `UIView.layoutSubviews` when the subclass inherits it
        // (on iOS 18, `UISwipeActionButton` inherits `layoutSubviews` directly from `UIButton`).
        if let dynamicCls = NSClassFromString("_UISwipeActionDynamicButtonView") {
            swizzleLayoutSubviews(on: dynamicCls)
        } else if let actionBtnCls = NSClassFromString("UISwipeActionButton") {
            swizzleLayoutSubviews(on: actionBtnCls)
        }
    }()

    private static func swizzleLayoutSubviews(on targetClass: AnyClass) {
        let selector = #selector(UIView.layoutSubviews)
        guard let existingMethod = class_getInstanceMethod(targetClass, selector) else { return }
        let originalIMP = method_getImplementation(existingMethod)
        let typeEncoding = method_getTypeEncoding(existingMethod)

        typealias LayoutSubviewsIMP = @convention(c) (AnyObject, Selector) -> Void
        let originalFunc = unsafeBitCast(originalIMP, to: LayoutSubviewsIMP.self)

        let block: @convention(block) (UIView) -> Void = { view in
            originalFunc(view, selector)
            MainActor.assumeIsolated {
                guard view.isKind(of: targetClass) else { return }
                let offset = view.agy_computeSwipeButtonOffset()
                guard offset != 0 else { return }
                let targetTransform = CGAffineTransform(translationX: offset, y: 0)
                if view.transform != targetTransform {
                    view.transform = targetTransform
                }
            }
        }
        let newIMP = imp_implementationWithBlock(block)

        if !class_addMethod(targetClass, selector, newIMP, typeEncoding) {
            method_setImplementation(existingMethod, newIMP)
        }
    }
}

private extension UIView {
    func agy_computeSwipeButtonOffset() -> CGFloat {
        // Find ancestor swipe PullView; never shift views outside a swipe-action container.
        var sawSwipeContainer = false
        var current: UIView? = self.superview
        while let v = current {
            // Layer 1: Check cellEdge property on pull view
            // UIRectEdge.left (2) -> leading (+16), UIRectEdge.right (8) -> trailing (-16)
            if v.responds(to: NSSelectorFromString("cellEdge")) {
                sawSwipeContainer = true
                if let edge = v.value(forKey: "cellEdge") as? UInt {
                    if edge == 2 {
                        return 16
                    } else if edge == 8 {
                        return -16
                    }
                }
            }
            
            // Layer 2: Check pull view frame relative to its superview / cell
            let className = String(describing: type(of: v))
            if className.contains("PullView") || className.contains("SwipeAction") {
                sawSwipeContainer = true
                if let parent = v.superview {
                    let midX = v.frame.midX
                    let parentMidX = parent.bounds.midX
                    if parentMidX > 0 {
                        return midX < parentMidX ? 16 : -16
                    }
                }
            }
            
            current = v.superview
        }
        
        // Layer 3: Window fallback only when confirmed inside a swipe-action container
        if sawSwipeContainer, let window = self.window {
            let midX = self.convert(self.bounds, to: window).midX
            let winMidX = window.bounds.midX
            if winMidX > 0 {
                return midX < winMidX ? 16 : -16
            }
        }
        
        return 0
    }
    
    var nearestNavigationController: UINavigationController? {
        var responder: UIResponder? = self
        while let next = responder?.next {
            if let nav = next as? UINavigationController {
                return nav
            }
            if let vc = next as? UIViewController, let nav = vc.navigationController {
                return nav
            }
            responder = next
        }
        return nil
    }

    var nearestViewController: UIViewController? {
        var responder: UIResponder? = self
        while let next = responder?.next {
            if let vc = next as? UIViewController {
                return vc
            }
            responder = next
        }
        return nil
    }
}

class NavigationBarTapGestureRecognizer: UITapGestureRecognizer {}
class NavigationBarLongPressGestureRecognizer: UILongPressGestureRecognizer {}
class NavigationBarHorizontalPanGestureRecognizer: UIPanGestureRecognizer {}

/// Dedicated touch target mounted directly inside the collapsed centered `[Host ▾]` principal title item.
/// On iOS 26/27 Liquid Glass navigation bars, empty/non-interactive bar areas pass touches through to the
/// underlying scroll view; hosting tap, 0.22s long-press-drag, and horizontal swipe recognizers directly
/// on an interactive UIView guarantees reliable hit-testing without interfering with expanded large titles.
private final class CollapsedHostTitleGestureView: UIView {
    var onPressChanged: ((Bool) -> Void)?

    override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent?) {
        super.touchesBegan(touches, with: event)
        onPressChanged?(true)
    }

    override func touchesEnded(_ touches: Set<UITouch>, with event: UIEvent?) {
        super.touchesEnded(touches, with: event)
        onPressChanged?(false)
    }

    override func touchesCancelled(_ touches: Set<UITouch>, with event: UIEvent?) {
        super.touchesCancelled(touches, with: event)
        onPressChanged?(false)
    }
}

private struct CollapsedHostTitleGestureOverlay: UIViewRepresentable {
    let isEnabled: Bool
    let onPressChanged: (Bool) -> Void
    let onTap: (CGRect, CGSize) -> Void
    let canBeginLongPress: () -> Bool
    let onLongPressBegan: (CGRect, CGSize) -> Void
    let onLongPressChanged: (CGPoint) -> Void
    let onLongPressEnded: () -> Void
    let onLongPressCancelled: () -> Void
    let canHorizontalSwipe: () -> Bool
    let onHorizontalSwipe: (Int) -> Void

    func makeCoordinator() -> Coordinator {
        Coordinator(
            onPressChanged: onPressChanged,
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

    func makeUIView(context: Context) -> CollapsedHostTitleGestureView {
        let view = CollapsedHostTitleGestureView()
        view.backgroundColor = .clear
        view.isUserInteractionEnabled = isEnabled
        view.onPressChanged = onPressChanged

        let coordinator = context.coordinator

        let tap = UITapGestureRecognizer(target: coordinator, action: #selector(Coordinator.handleTap(_:)))
        tap.cancelsTouchesInView = false
        tap.delegate = coordinator
        view.addGestureRecognizer(tap)

        let lp = UILongPressGestureRecognizer(target: coordinator, action: #selector(Coordinator.handleLongPress(_:)))
        lp.minimumPressDuration = 0.22
        lp.allowableMovement = 12
        lp.cancelsTouchesInView = true
        lp.delegate = coordinator
        view.addGestureRecognizer(lp)

        let pan = UIPanGestureRecognizer(target: coordinator, action: #selector(Coordinator.handleHorizontalPan(_:)))
        pan.maximumNumberOfTouches = 1
        pan.cancelsTouchesInView = true
        pan.delegate = coordinator
        view.addGestureRecognizer(pan)

        coordinator.tapGesture = tap
        coordinator.longPressGesture = lp
        coordinator.panGesture = pan

        return view
    }

    func updateUIView(_ uiView: CollapsedHostTitleGestureView, context: Context) {
        let wasEnabled = uiView.isUserInteractionEnabled
        if wasEnabled != isEnabled {
            uiView.isUserInteractionEnabled = isEnabled
            if !isEnabled {
                DispatchQueue.main.async {
                    onPressChanged(false)
                }
            }
        }
        uiView.onPressChanged = onPressChanged
        context.coordinator.onPressChanged = onPressChanged
        context.coordinator.onTap = onTap
        context.coordinator.canBeginLongPress = canBeginLongPress
        context.coordinator.onLongPressBegan = onLongPressBegan
        context.coordinator.onLongPressChanged = onLongPressChanged
        context.coordinator.onLongPressEnded = onLongPressEnded
        context.coordinator.onLongPressCancelled = onLongPressCancelled
        context.coordinator.canHorizontalSwipe = canHorizontalSwipe
        context.coordinator.onHorizontalSwipe = onHorizontalSwipe
    }

    final class Coordinator: NSObject, UIGestureRecognizerDelegate {
        weak var tapGesture: UITapGestureRecognizer?
        weak var longPressGesture: UILongPressGestureRecognizer?
        weak var panGesture: UIPanGestureRecognizer?

        var onPressChanged: (Bool) -> Void
        var onTap: (CGRect, CGSize) -> Void
        var canBeginLongPress: () -> Bool
        var onLongPressBegan: (CGRect, CGSize) -> Void
        var onLongPressChanged: (CGPoint) -> Void
        var onLongPressEnded: () -> Void
        var onLongPressCancelled: () -> Void
        var canHorizontalSwipe: () -> Bool
        var onHorizontalSwipe: (Int) -> Void

        private var suppressNextTap = false
        private var hasTriggeredHorizontalSwitch = false

        init(
            onPressChanged: @escaping (Bool) -> Void,
            onTap: @escaping (CGRect, CGSize) -> Void,
            canBeginLongPress: @escaping () -> Bool,
            onLongPressBegan: @escaping (CGRect, CGSize) -> Void,
            onLongPressChanged: @escaping (CGPoint) -> Void,
            onLongPressEnded: @escaping () -> Void,
            onLongPressCancelled: @escaping () -> Void,
            canHorizontalSwipe: @escaping () -> Bool,
            onHorizontalSwipe: @escaping (Int) -> Void
        ) {
            self.onPressChanged = onPressChanged
            self.onTap = onTap
            self.canBeginLongPress = canBeginLongPress
            self.onLongPressBegan = onLongPressBegan
            self.onLongPressChanged = onLongPressChanged
            self.onLongPressEnded = onLongPressEnded
            self.onLongPressCancelled = onLongPressCancelled
            self.canHorizontalSwipe = canHorizontalSwipe
            self.onHorizontalSwipe = onHorizontalSwipe
        }

        @objc func handleTap(_ gesture: UITapGestureRecognizer) {
            guard gesture.state == .ended else { return }
            onPressChanged(false)
            if suppressNextTap {
                suppressNextTap = false
                return
            }
            guard let view = gesture.view else { return }
            let window = view.window
            let windowSize = window?.bounds.size ?? view.bounds.size
            let anchorInWindow = view.convert(view.bounds, to: window)
            onTap(anchorInWindow, windowSize)
        }

        @objc func handleLongPress(_ gesture: UILongPressGestureRecognizer) {
            guard let view = gesture.view else { return }
            let window = view.window
            let pointInWindow = gesture.location(in: window)
            let windowSize = window?.bounds.size ?? view.bounds.size

            switch gesture.state {
            case .began:
                suppressNextTap = true
                onPressChanged(false)
                let anchorInWindow = view.convert(view.bounds, to: window)
                onLongPressBegan(anchorInWindow, windowSize)
            case .changed:
                onLongPressChanged(pointInWindow)
            case .ended:
                onLongPressEnded()
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.1) { [weak self] in
                    self?.suppressNextTap = false
                }
            case .cancelled, .failed:
                onPressChanged(false)
                onLongPressCancelled()
                suppressNextTap = false
            default:
                break
            }
        }

        @objc func handleHorizontalPan(_ gesture: UIPanGestureRecognizer) {
            guard let view = gesture.view else { return }
            let tx = gesture.translation(in: view).x
            let vx = gesture.velocity(in: view).x

            switch gesture.state {
            case .began:
                hasTriggeredHorizontalSwitch = false
                suppressNextTap = true
                onPressChanged(false)
            case .changed:
                if !hasTriggeredHorizontalSwitch && abs(tx) >= 36 {
                    hasTriggeredHorizontalSwitch = true
                    onHorizontalSwipe(tx < 0 ? 1 : -1)
                }
            case .ended:
                if !hasTriggeredHorizontalSwitch && abs(tx) >= 18 && abs(vx) >= 300 {
                    hasTriggeredHorizontalSwitch = true
                    onHorizontalSwipe(tx < 0 ? 1 : -1)
                }
                hasTriggeredHorizontalSwitch = false
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.1) { [weak self] in
                    self?.suppressNextTap = false
                }
            case .cancelled, .failed:
                hasTriggeredHorizontalSwitch = false
                suppressNextTap = false
                onPressChanged(false)
            default:
                break
            }
        }

        func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
            if gestureRecognizer === longPressGesture {
                return canBeginLongPress()
            }
            if gestureRecognizer === panGesture, let pan = gestureRecognizer as? UIPanGestureRecognizer {
                guard canHorizontalSwipe(), let view = pan.view else { return false }
                let vel = pan.velocity(in: view)
                let trans = pan.translation(in: view)
                let absVX = abs(vel.x)
                let absVY = abs(vel.y)
                if absVX > 10 || absVY > 10 {
                    return absVX > absVY * 1.4
                }
                return abs(trans.x) > abs(trans.y) * 1.4 && abs(trans.x) > 4
            }
            return true
        }

        func gestureRecognizer(_ gestureRecognizer: UIGestureRecognizer, shouldRecognizeSimultaneouslyWith otherGestureRecognizer: UIGestureRecognizer) -> Bool {
            if otherGestureRecognizer === tapGesture
                || otherGestureRecognizer === longPressGesture
                || otherGestureRecognizer === panGesture {
                return false
            }
            let otherName = String(describing: type(of: otherGestureRecognizer))
            if otherName.contains("ResponderGestureRecognizer") {
                return true
            }
            return false
        }
    }
}

private final class NavigationBarHookView: UIView {
    weak var coordinator: NavigationBarTapHelper.Coordinator?
    private weak var observedNavBar: UINavigationBar?
    private var boundsObservation: NSKeyValueObservation?
    private var lastReportedCollapsed: Bool? = nil
    private var isConfigureScheduled: Bool = false
    private let collapseCoalescer = NextFrameCoalescer(minInterval: 0.08)
    var lastHandledScrollToTopToken: Int = 0
    var lastHandledScrollToTopAnimatedToken: Int = 0
    var lastHandledScrollToBottomToken: Int = 0
    
    override func didMoveToWindow() {
        super.didMoveToWindow()
        if window != nil {
            configure()
        } else {
            collapseCoalescer.cancel()
            boundsObservation?.invalidate()
            boundsObservation = nil
            observedNavBar = nil
        }
    }
    
    override func didMoveToSuperview() {
        super.didMoveToSuperview()
        if superview != nil {
            configure()
        }
    }

    deinit {
        boundsObservation?.invalidate()
    }

    private func scheduleCollapseEvaluation(nav: UINavigationController, navBar: UINavigationBar) {
        // Frame-fence rapid UINavigationBar bounds changes (e.g. iOS 27 Liquid Glass `.searchable`
        // activation or slow TSan frames) via CADisplayLink so `.toolbar` / `glassEffect()` never
        // updates twice per frame.
        collapseCoalescer.schedule(debounce: 0.06) { [weak self, weak nav, weak navBar] in
            guard let self, let nav, let navBar else { return }
            self.evaluateCollapsedState(nav: nav, navBar: navBar)
        }
    }
    
    func configure() {
        if window != nil,
           let nav = nearestNavigationController,
           let coordinator = self.coordinator,
           observedNavBar === nav.navigationBar,
           boundsObservation != nil,
           coordinator.hookView === self,
           coordinator.navigationController === nav {
            let recognizers = nav.navigationBar.gestureRecognizers ?? []
            let hasTap = recognizers.contains { ($0 is NavigationBarTapGestureRecognizer) && $0.delegate === coordinator }
            let hasLP = recognizers.contains { ($0 is NavigationBarLongPressGestureRecognizer) && $0.delegate === coordinator }
            let hasPan = recognizers.contains { ($0 is NavigationBarHorizontalPanGestureRecognizer) && $0.delegate === coordinator }
            if hasTap && hasLP && hasPan {
                return
            }
        }
        guard !isConfigureScheduled else { return }
        isConfigureScheduled = true
        DispatchQueue.main.async { [weak self] in
            guard let self = self else { return }
            self.isConfigureScheduled = false
            guard let nav = self.nearestNavigationController else { return }
            let navBar = nav.navigationBar
            let recognizers = navBar.gestureRecognizers ?? []
            guard let coordinator = self.coordinator else { return }
            coordinator.hookView = self
            coordinator.navigationController = nav

            let existingTap = recognizers.first(where: { $0 is NavigationBarTapGestureRecognizer })
            if existingTap?.delegate !== coordinator {
                if let old = existingTap { navBar.removeGestureRecognizer(old) }
                let tap = NavigationBarTapGestureRecognizer(target: coordinator, action: #selector(NavigationBarTapHelper.Coordinator.handleTap))
                tap.cancelsTouchesInView = false
                tap.delegate = coordinator
                navBar.addGestureRecognizer(tap)
            }
            let existingLP = recognizers.first(where: { $0 is NavigationBarLongPressGestureRecognizer })
            if existingLP?.delegate !== coordinator {
                if let old = existingLP { navBar.removeGestureRecognizer(old) }
                let lp = NavigationBarLongPressGestureRecognizer(target: coordinator, action: #selector(NavigationBarTapHelper.Coordinator.handleLongPress))
                lp.minimumPressDuration = 0.22
                lp.allowableMovement = 12
                lp.cancelsTouchesInView = true
                lp.delegate = coordinator
                navBar.addGestureRecognizer(lp)
            }
            let existingPan = recognizers.first(where: { $0 is NavigationBarHorizontalPanGestureRecognizer })
            if existingPan?.delegate !== coordinator {
                if let old = existingPan { navBar.removeGestureRecognizer(old) }
                let pan = NavigationBarHorizontalPanGestureRecognizer(target: coordinator, action: #selector(NavigationBarTapHelper.Coordinator.handleHorizontalPan))
                pan.maximumNumberOfTouches = 1
                pan.cancelsTouchesInView = true
                pan.delegate = coordinator
                navBar.addGestureRecognizer(pan)
            }

            if self.observedNavBar !== navBar {
                self.boundsObservation?.invalidate()
                self.observedNavBar = navBar
                self.boundsObservation = navBar.observe(\.bounds, options: [.initial, .new]) { [weak self, weak nav] bar, _ in
                    guard let self, let nav else { return }
                    self.scheduleCollapseEvaluation(nav: nav, navBar: bar)
                }
            } else {
                self.scheduleCollapseEvaluation(nav: nav, navBar: navBar)
            }
        }
    }

    func scrollListToTopIfNeeded(token: Int, animated: Bool = false) {
        if animated {
            guard token != lastHandledScrollToTopAnimatedToken else { return }
            lastHandledScrollToTopAnimatedToken = token
        } else {
            guard token != lastHandledScrollToTopToken else { return }
            lastHandledScrollToTopToken = token
        }
        DispatchQueue.main.async { [weak self] in
            guard let self, let rootVC = self.nearestViewController else { return }
            guard let scrollView = Self.findPrimaryScrollView(in: rootVC.view) else { return }
            let targetY = -scrollView.adjustedContentInset.top
            if scrollView.contentOffset.y > targetY + 1 {
                scrollView.setContentOffset(CGPoint(x: scrollView.contentOffset.x, y: targetY), animated: animated)
            }
        }
    }

    func scrollListToBottomIfNeeded(token: Int) {
        guard token != lastHandledScrollToBottomToken else { return }
        lastHandledScrollToBottomToken = token
        DispatchQueue.main.async { [weak self] in
            guard let self, let rootVC = self.nearestViewController else { return }
            guard let scrollView = Self.findPrimaryScrollView(in: rootVC.view) else { return }
            let performJump: (Bool) -> Void = { animated in
                let minY = -scrollView.adjustedContentInset.top
                let maxY = max(minY, scrollView.contentSize.height + scrollView.adjustedContentInset.bottom - scrollView.bounds.height)
                if scrollView.contentOffset.y < maxY - 1 {
                    scrollView.setContentOffset(CGPoint(x: scrollView.contentOffset.x, y: maxY), animated: animated)
                }
            }
            performJump(true)
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.34) {
                performJump(false)
            }
        }
    }

    private func evaluateCollapsedState(nav: UINavigationController, navBar: UINavigationBar) {
        guard self.window != nil else { return }
        // Only track large-title collapse when the root list screen is the active top controller.
        let isRootTop = nav.viewControllers.count <= 1 || nav.topViewController === self.nearestViewController
        guard isRootTop else { return }
        // Do not flip toolbar `.principal` collapse state mid-push/pop animation while UIKit is
        // morphing the navigation bar between inline ChatView and large-title ConversationListView.
        if let tc = nav.transitionCoordinator {
            tc.animate(alongsideTransition: nil) { [weak self, weak nav, weak navBar] _ in
                guard let self, let nav, let navBar else { return }
                self.scheduleCollapseEvaluation(nav: nav, navBar: navBar)
            }
            return
        }
        // Do not flip toolbar `.principal` collapse state while `.searchable` is actively presenting
        // or editing; iOS 27 Liquid Glass already drives the search bar / navigation bar chrome.
        if nav.topViewController?.navigationItem.searchController?.isActive == true {
            return
        }

        let rawHeight = navBar.bounds.height
        guard rawHeight > 1 else { return }

        let contentRowMaxY = navBar.agy_topContentRowMaxY()
        let effectiveHeight = navBar.agy_effectiveTitleBarHeight()
        let collapseEnter = max(58, contentRowMaxY + 4)
        let collapseExit = max(64, contentRowMaxY + 10)

        // Hysteresis thresholds between inline bar (~44–54pt) and expanded large title (~96–106pt),
        // excluding any embedded iOS 18 UISearchBar below the title row.
        let nextCollapsed: Bool
        if let prev = lastReportedCollapsed {
            if prev {
                nextCollapsed = effectiveHeight < collapseExit
            } else {
                nextCollapsed = effectiveHeight <= collapseEnter
            }
        } else {
            nextCollapsed = effectiveHeight <= collapseEnter
        }

        if nextCollapsed != lastReportedCollapsed {
            lastReportedCollapsed = nextCollapsed
            coordinator?.onTitleCollapsedChanged(nextCollapsed)
        }
    }

    private static func findPrimaryScrollView(in view: UIView) -> UIScrollView? {
        if let scroll = view as? UIScrollView,
           scroll.isScrollEnabled,
           scroll.bounds.height > 120 {
            return scroll
        }
        for sub in view.subviews {
            if let found = findPrimaryScrollView(in: sub) {
                return found
            }
        }
        return nil
    }
}

private struct NavigationBarTapHelper: UIViewRepresentable {
    let expectedLargeTitle: String
    let scrollToTopToken: Int
    let scrollToTopAnimatedToken: Int
    let scrollToBottomToken: Int
    let onTap: () -> Void
    let canOpenCollapsedDropdown: () -> Bool
    let onCollapsedTitleTap: (CGRect, CGSize, CGRect) -> Void
    let canBeginLongPress: () -> Bool
    let onLongPressBegan: (CGRect, CGSize, CGRect, Bool) -> Void
    let onLongPressChanged: (CGPoint) -> Void
    let onLongPressEnded: () -> Void
    let onLongPressCancelled: () -> Void
    let canHorizontalSwipe: () -> Bool
    let onHorizontalSwipe: (Int) -> Void
    let onTitleCollapsedChanged: (Bool) -> Void
    
    func makeCoordinator() -> Coordinator {
        Coordinator(
            expectedLargeTitle: expectedLargeTitle,
            onTap: onTap,
            canOpenCollapsedDropdown: canOpenCollapsedDropdown,
            onCollapsedTitleTap: onCollapsedTitleTap,
            canBeginLongPress: canBeginLongPress,
            onLongPressBegan: onLongPressBegan,
            onLongPressChanged: onLongPressChanged,
            onLongPressEnded: onLongPressEnded,
            onLongPressCancelled: onLongPressCancelled,
            canHorizontalSwipe: canHorizontalSwipe,
            onHorizontalSwipe: onHorizontalSwipe,
            onTitleCollapsedChanged: onTitleCollapsedChanged
        )
    }
    
    func makeUIView(context: Context) -> NavigationBarHookView {
        let view = NavigationBarHookView()
        view.isUserInteractionEnabled = false
        view.backgroundColor = .clear
        view.coordinator = context.coordinator
        view.lastHandledScrollToTopToken = scrollToTopToken
        view.lastHandledScrollToTopAnimatedToken = scrollToTopAnimatedToken
        view.lastHandledScrollToBottomToken = scrollToBottomToken
        return view
    }
    
    func updateUIView(_ uiView: NavigationBarHookView, context: Context) {
        context.coordinator.expectedLargeTitle = expectedLargeTitle
        context.coordinator.onTap = onTap
        context.coordinator.canOpenCollapsedDropdown = canOpenCollapsedDropdown
        context.coordinator.onCollapsedTitleTap = onCollapsedTitleTap
        context.coordinator.canBeginLongPress = canBeginLongPress
        context.coordinator.onLongPressBegan = onLongPressBegan
        context.coordinator.onLongPressChanged = onLongPressChanged
        context.coordinator.onLongPressEnded = onLongPressEnded
        context.coordinator.onLongPressCancelled = onLongPressCancelled
        context.coordinator.canHorizontalSwipe = canHorizontalSwipe
        context.coordinator.onHorizontalSwipe = onHorizontalSwipe
        context.coordinator.onTitleCollapsedChanged = onTitleCollapsedChanged
        uiView.coordinator = context.coordinator
        uiView.configure()
        uiView.scrollListToTopIfNeeded(token: scrollToTopToken, animated: false)
        uiView.scrollListToTopIfNeeded(token: scrollToTopAnimatedToken, animated: true)
        uiView.scrollListToBottomIfNeeded(token: scrollToBottomToken)
    }
    
    class Coordinator: NSObject, UIGestureRecognizerDelegate {
        weak var hookView: NavigationBarHookView?
        weak var navigationController: UINavigationController?

        var expectedLargeTitle: String
        var onTap: () -> Void
        var canOpenCollapsedDropdown: () -> Bool
        var onCollapsedTitleTap: (CGRect, CGSize, CGRect) -> Void
        var canBeginLongPress: () -> Bool
        var onLongPressBegan: (CGRect, CGSize, CGRect, Bool) -> Void
        var onLongPressChanged: (CGPoint) -> Void
        var onLongPressEnded: () -> Void
        var onLongPressCancelled: () -> Void
        var canHorizontalSwipe: () -> Bool
        var onHorizontalSwipe: (Int) -> Void
        var onTitleCollapsedChanged: (Bool) -> Void

        private var suppressNextTap = false
        private var hasTriggeredHorizontalSwitch = false

        init(
            expectedLargeTitle: String,
            onTap: @escaping () -> Void,
            canOpenCollapsedDropdown: @escaping () -> Bool,
            onCollapsedTitleTap: @escaping (CGRect, CGSize, CGRect) -> Void,
            canBeginLongPress: @escaping () -> Bool,
            onLongPressBegan: @escaping (CGRect, CGSize, CGRect, Bool) -> Void,
            onLongPressChanged: @escaping (CGPoint) -> Void,
            onLongPressEnded: @escaping () -> Void,
            onLongPressCancelled: @escaping () -> Void,
            canHorizontalSwipe: @escaping () -> Bool,
            onHorizontalSwipe: @escaping (Int) -> Void,
            onTitleCollapsedChanged: @escaping (Bool) -> Void
        ) {
            self.expectedLargeTitle = expectedLargeTitle
            self.onTap = onTap
            self.canOpenCollapsedDropdown = canOpenCollapsedDropdown
            self.onCollapsedTitleTap = onCollapsedTitleTap
            self.canBeginLongPress = canBeginLongPress
            self.onLongPressBegan = onLongPressBegan
            self.onLongPressChanged = onLongPressChanged
            self.onLongPressEnded = onLongPressEnded
            self.onLongPressCancelled = onLongPressCancelled
            self.canHorizontalSwipe = canHorizontalSwipe
            self.onHorizontalSwipe = onHorizontalSwipe
            self.onTitleCollapsedChanged = onTitleCollapsedChanged
        }

        private func isRootHomeVisible() -> Bool {
            guard let hookView, hookView.window != nil,
                  let nav = navigationController ?? hookView.nearestNavigationController else {
                return false
            }
            if nav.viewControllers.count <= 1 {
                return true
            }
            return nav.topViewController === hookView.nearestViewController
        }
        
        @objc func handleTap(_ gesture: UITapGestureRecognizer) {
            guard gesture.state == .ended else { return }
            if suppressNextTap {
                suppressNextTap = false
                return
            }
            guard isRootHomeVisible(), let navBar = gesture.view as? UINavigationBar else { return }
            let point = gesture.location(in: navBar)
            guard let hit = titleHitTarget(for: point, in: navBar) else { return }

            if hit.isCollapsedInline && canOpenCollapsedDropdown() {
                let window = navBar.window
                let windowSize = window?.bounds.size ?? navBar.bounds.size
                let anchorInWindow = navBar.convert(hit.rect, to: window)
                let navBarFrameInWindow = navBar.convert(navBar.bounds, to: window)
                onCollapsedTitleTap(anchorInWindow, windowSize, navBarFrameInWindow)
            } else {
                onTap()
            }
        }

        @objc func handleLongPress(_ gesture: UILongPressGestureRecognizer) {
            guard let navBar = gesture.view as? UINavigationBar else { return }
            let window = navBar.window
            let pointInWindow = gesture.location(in: window)
            let windowSize = window?.bounds.size ?? navBar.bounds.size

            switch gesture.state {
            case .began:
                let pointInNav = gesture.location(in: navBar)
                guard isRootHomeVisible(),
                      canBeginLongPress(),
                      let hit = titleHitTarget(for: pointInNav, in: navBar) else {
                    gesture.isEnabled = false
                    gesture.isEnabled = true
                    return
                }
                suppressNextTap = true
                let anchorInWindow = navBar.convert(hit.rect, to: window)
                let navBarFrameInWindow = navBar.convert(navBar.bounds, to: window)
                onLongPressBegan(anchorInWindow, windowSize, navBarFrameInWindow, hit.isCollapsedInline)
            case .changed:
                onLongPressChanged(pointInWindow)
            case .ended:
                onLongPressEnded()
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.1) { [weak self] in
                    self?.suppressNextTap = false
                }
            case .cancelled, .failed:
                onLongPressCancelled()
                suppressNextTap = false
            default:
                break
            }
        }

        @objc func handleHorizontalPan(_ gesture: UIPanGestureRecognizer) {
            guard let navBar = gesture.view as? UINavigationBar else { return }
            let tx = gesture.translation(in: navBar).x
            let vx = gesture.velocity(in: navBar).x

            switch gesture.state {
            case .began:
                hasTriggeredHorizontalSwitch = false
                suppressNextTap = true
            case .changed:
                if !hasTriggeredHorizontalSwitch && abs(tx) >= 38 {
                    hasTriggeredHorizontalSwitch = true
                    onHorizontalSwipe(tx < 0 ? 1 : -1)
                }
            case .ended:
                if !hasTriggeredHorizontalSwitch && abs(tx) >= 20 && abs(vx) >= 320 {
                    hasTriggeredHorizontalSwitch = true
                    onHorizontalSwipe(tx < 0 ? 1 : -1)
                }
                hasTriggeredHorizontalSwitch = false
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.1) { [weak self] in
                    self?.suppressNextTap = false
                }
            case .cancelled, .failed:
                hasTriggeredHorizontalSwitch = false
                suppressNextTap = false
            default:
                break
            }
        }

        func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
            guard isRootHomeVisible() else { return false }
            if let pan = gestureRecognizer as? NavigationBarHorizontalPanGestureRecognizer {
                guard canHorizontalSwipe(), let navBar = pan.view as? UINavigationBar else {
                    return false
                }
                let vel = pan.velocity(in: navBar)
                let trans = pan.translation(in: navBar)
                let absVX = abs(vel.x)
                let absVY = abs(vel.y)
                if absVX > 10 || absVY > 10 {
                    return absVX > absVY * 1.4
                }
                return abs(trans.x) > abs(trans.y) * 1.4 && abs(trans.x) > 4
            }
            return true
        }
        
        func gestureRecognizer(_ gestureRecognizer: UIGestureRecognizer, shouldRecognizeSimultaneouslyWith otherGestureRecognizer: UIGestureRecognizer) -> Bool {
            if gestureRecognizer is NavigationBarLongPressGestureRecognizer
                || otherGestureRecognizer is NavigationBarLongPressGestureRecognizer
                || gestureRecognizer is NavigationBarHorizontalPanGestureRecognizer
                || otherGestureRecognizer is NavigationBarHorizontalPanGestureRecognizer {
                return false
            }
            return true
        }
        
        func gestureRecognizer(_ gestureRecognizer: UIGestureRecognizer, shouldReceive touch: UITouch) -> Bool {
            guard isRootHomeVisible(), let navBar = gestureRecognizer.view as? UINavigationBar else {
                return false
            }
            if gestureRecognizer is NavigationBarLongPressGestureRecognizer, !canBeginLongPress() {
                return false
            }
            if gestureRecognizer is NavigationBarHorizontalPanGestureRecognizer, !canHorizontalSwipe() {
                return false
            }
            
            // Check if touch is on the dedicated collapsed host title overlay or an interactive control (gear, plus, search, etc.)
            var current: UIView? = touch.view
            var sawBarItemHost = false
            var isInsideTitleControl = false
            while let v = current, v !== navBar {
                if v is CollapsedHostTitleGestureView {
                    return false
                }
                let clsName = NSStringFromClass(type(of: v))
                if clsName.contains("NavigationBarTitleControl") {
                    isInsideTitleControl = true
                }
                if v is UIControl && !(v is UILabel) && !clsName.contains("NavigationBarTitleControl") {
                    return false
                }
                if clsName.contains("ButtonBarButton")
                    || clsName.contains("ButtonBarStackView")
                    || clsName.contains("NavigationButtonBar")
                    || clsName.contains("UIPlatformGlassInteraction")
                    || clsName.contains("NavigationBarPlatter")
                    || clsName.contains("Search") {
                    return false
                }
                if clsName.contains("UIKitBarItemHost") {
                    sawBarItemHost = true
                }
                current = v.superview
            }
            // Reject SwiftUI bar-item hosts (leading/trailing toolbar buttons) while keeping
            // the centered `.principal` title control eligible when collapsed.
            if sawBarItemHost && !isInsideTitleControl {
                return false
            }
            
            let point = touch.location(in: navBar)
            return titleHitTarget(for: point, in: navBar) != nil
        }

        private func titleHitTarget(for point: CGPoint, in navBar: UINavigationBar) -> (rect: CGRect, isCollapsedInline: Bool)? {
            let width = navBar.bounds.width
            let height = navBar.bounds.height
            let contentRowMaxY = navBar.agy_topContentRowMaxY()
            let searchMinY = navBar.agy_visibleEmbeddedSearchBarMinY(minY: contentRowMaxY)
            let effectiveHeight = searchMinY.map { min(height, $0) } ?? height
            let largeTitleContainer = navBar.agy_visibleLargeTitleContainerFrame(minY: contentRowMaxY)
            let isCollapsed = (effectiveHeight <= max(60, contentRowMaxY + 6)) && (largeTitleContainer == nil)

            if !isCollapsed {
                // Keep expanded large-title hit testing strictly below the top bar button row
                // (`_UINavigationBarContentView` = 44pt on iOS 18, `UIKit.NavigationBarContentView` = 54pt on iOS 26/27)
                // and strictly above any embedded search bar (iOS 18 `.searchable` at y = 96..<148).
                let minLargeTitleY = max(contentRowMaxY, largeTitleContainer?.minY ?? contentRowMaxY)
                let rawMaxLargeTitleY: CGFloat
                if let container = largeTitleContainer {
                    rawMaxLargeTitleY = container.maxY
                } else if let searchMinY {
                    rawMaxLargeTitleY = searchMinY
                } else {
                    rawMaxLargeTitleY = height
                }
                let maxLargeTitleY = max(minLargeTitleY, rawMaxLargeTitleY)
                guard point.y >= minLargeTitleY && point.y <= maxLargeTitleY + 4 else { return nil }

                // 1. Expanded large title: search for visible large title UILabel
                let labels = findLargeTitleLabels(in: navBar)
                for label in labels where isEffectivelyVisible(label, inside: navBar) {
                    let frameInNavBar = label.convert(label.bounds, to: navBar)
                    guard frameInNavBar.minY >= minLargeTitleY - 6 && frameInNavBar.maxY <= maxLargeTitleY + 8 else { continue }
                    let expanded = frameInNavBar.insetBy(dx: -20, dy: -12)
                    let clampedMinY = max(minLargeTitleY, expanded.minY)
                    let clampedMaxY = min(maxLargeTitleY + 4, expanded.maxY)
                    let hitRect = CGRect(
                        x: expanded.minX,
                        y: clampedMinY,
                        width: expanded.width,
                        height: max(0, clampedMaxY - clampedMinY)
                    )
                    if hitRect.contains(point) {
                        return (frameInNavBar, false)
                    }
                }
                // 2. Fallback geometry for expanded large title area (also covers iOS 26/27 where
                // UIKit.NavigationBarLargeTitleView may not expose a direct UILabel child).
                let largeTitleRect = CGRect(
                    x: 16,
                    y: minLargeTitleY,
                    width: min(280, width * 0.76),
                    height: max(28, maxLargeTitleY - minLargeTitleY - 4)
                )
                if largeTitleRect.insetBy(dx: -8, dy: 0).contains(point) {
                    return (largeTitleRect, false)
                }
                return nil
            }

            // Collapsed inline title bar:
            // 1. Prefer custom principal titleView (multi-gateway centered host header)
            if let titleView = navBar.topItem?.titleView,
               !titleView.isHidden,
               titleView.alpha > 0.05,
               titleView.bounds.width > 8 {
                let frameInNavBar = titleView.convert(titleView.bounds, to: navBar)
                let hitRect = frameInNavBar.insetBy(dx: -20, dy: -12)
                if hitRect.contains(point) {
                    return (frameInNavBar, true)
                }
            }

            // 2. Search for visible inline UILabel (single-gateway "Multigravity" or host text)
            let labels = findVisibleInlineLabels(in: navBar)
            for label in labels {
                let frameInNavBar = label.convert(label.bounds, to: navBar)
                let hitRect = frameInNavBar.insetBy(dx: -20, dy: -12)
                if hitRect.contains(point) {
                    return (frameInNavBar, true)
                }
            }

            // 3. Fallback centered inline zone (strictly clear of leading/trailing bar buttons and any embedded search bar)
            let inlineTitleRect = CGRect(x: width * 0.22, y: 0, width: width * 0.56, height: effectiveHeight)
            if inlineTitleRect.contains(point) {
                return (inlineTitleRect, true)
            }
            return nil
        }

        private func isEffectivelyVisible(_ view: UIView, inside ancestor: UIView) -> Bool {
            var current: UIView? = view
            while let v = current, v !== ancestor {
                if v.isHidden || v.alpha <= 0.05 || v.bounds.height <= 4 {
                    return false
                }
                current = v.superview
            }
            return true
        }

        private func findLargeTitleLabels(in view: UIView, insideLargeTitleContainer: Bool = false) -> [UILabel] {
            var results: [UILabel] = []
            let clsName = NSStringFromClass(type(of: view))
            let inLargeTitle = insideLargeTitleContainer || clsName.contains("NavigationBarLargeTitleView")
            if let label = view as? UILabel,
               let rawText = label.text?.trimmingCharacters(in: .whitespacesAndNewlines),
               !rawText.isEmpty {
                let target = expectedLargeTitle.trimmingCharacters(in: .whitespacesAndNewlines)
                if inLargeTitle || (!target.isEmpty && rawText == target) || rawText.contains("Multigravity") {
                    results.append(label)
                }
            }
            for subview in view.subviews {
                results.append(contentsOf: findLargeTitleLabels(in: subview, insideLargeTitleContainer: inLargeTitle))
            }
            return results
        }

        private func findVisibleInlineLabels(in navBar: UINavigationBar) -> [UILabel] {
            var results: [UILabel] = []
            let barMidX = navBar.bounds.midX
            let maxOffset = navBar.bounds.width * 0.26
            func walk(_ view: UIView) {
                if let label = view as? UILabel,
                   !label.isHidden,
                   label.alpha > 0.05,
                   let text = label.text,
                   !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    let frame = label.convert(label.bounds, to: navBar)
                    if frame.height > 8 && frame.height < 36 && abs(frame.midX - barMidX) <= maxOffset {
                        results.append(label)
                    }
                }
                for sub in view.subviews {
                    walk(sub)
                }
            }
            walk(navBar)
            return results
        }
    }
}

private extension UINavigationBar {
    /// Bottom Y (in `self` coordinates) of the top bar-button content row
    /// (`_UINavigationBarContentView` = 44pt on iOS 18 portrait, `UIKit.NavigationBarContentView` = 54pt on iOS 26/27).
    func agy_topContentRowMaxY() -> CGFloat {
        for subview in subviews where !subview.isHidden && subview.alpha > 0.05 {
            let clsName = NSStringFromClass(type(of: subview))
            if clsName.contains("NavigationBarContentView") {
                let frame = subview.convert(subview.bounds, to: self)
                if frame.height >= 24 && frame.maxY > 0 {
                    return frame.maxY
                }
            }
        }
        if #available(iOS 26.0, *) {
            return min(54, bounds.height)
        }
        return min(44, bounds.height)
    }

    /// Visible expanded large-title container rect in `self` coordinates
    /// (`_UINavigationBarLargeTitleView` on iOS 18, `UIKit.NavigationBarLargeTitleView` on iOS 26/27).
    func agy_visibleLargeTitleContainerFrame(minY: CGFloat) -> CGRect? {
        func find(in view: UIView, depth: Int) -> CGRect? {
            for subview in view.subviews where !subview.isHidden && subview.alpha > 0.05 {
                let clsName = NSStringFromClass(type(of: subview))
                if clsName.contains("NavigationBarLargeTitleView") {
                    let frame = subview.convert(subview.bounds, to: self)
                    if frame.height > 16 && frame.maxY > minY + 12 {
                        return frame
                    }
                }
                if depth < 2, let nested = find(in: subview, depth: depth + 1) {
                    return nested
                }
            }
            return nil
        }
        return find(in: self, depth: 0)
    }

    /// Top Y (in `self` coordinates) of any visible embedded search bar (e.g. `SwiftUI.UIKitSearchBar` on iOS 18 iPhone).
    func agy_visibleEmbeddedSearchBarMinY(minY: CGFloat) -> CGFloat? {
        var earliest: CGFloat?
        for subview in subviews where !subview.isHidden && subview.alpha > 0.05 {
            let clsName = NSStringFromClass(type(of: subview))
            if clsName.contains("SearchBar") {
                let frame = subview.convert(subview.bounds, to: self)
                if frame.height > 8 && frame.minY >= minY - 4 {
                    earliest = earliest.map { min($0, frame.minY) } ?? frame.minY
                }
            }
        }
        return earliest
    }

    /// Non-search navigation bar height (excludes an embedded iOS 18 search bar below the title row).
    func agy_effectiveTitleBarHeight() -> CGFloat {
        let contentMaxY = agy_topContentRowMaxY()
        if let searchMinY = agy_visibleEmbeddedSearchBarMinY(minY: contentMaxY) {
            return min(bounds.height, searchMinY)
        }
        return bounds.height
    }
}




/// Quantized window geometry and optional active vertical fold division (iPhone Duo Book posture).
private nonisolated struct AdaptiveLayoutGeometry: Equatable, Sendable {
    var width: CGFloat = 0
    var height: CGFloat = 0
    var bottomSafeArea: CGFloat = 0
    var verticalDivision: CGRect? = nil

    static func measure(from proxy: GeometryProxy) -> AdaptiveLayoutGeometry {
        let w = proxy.size.width.rounded()
        let h = proxy.size.height.rounded()
        let bottomSafe = proxy.safeAreaInsets.bottom.rounded()
        let divisionRect: CGRect?
        #if compiler(>=6.4.1)
        if #available(iOS 27.1, *),
           let region = proxy.reservedRegions(kind: .division).first(where: { region in
               region.isActive
                   && region.frame.height > region.frame.width
                   && region.frame.minX >= 280
                   && (proxy.size.width - region.frame.maxX) >= 340
           }) {
            let f = region.frame
            divisionRect = CGRect(
                x: f.origin.x.rounded(),
                y: f.origin.y.rounded(),
                width: f.size.width.rounded(),
                height: f.size.height.rounded()
            )
        } else {
            divisionRect = nil
        }
        #else
        divisionRect = nil
        #endif
        return AdaptiveLayoutGeometry(width: w, height: h, bottomSafeArea: bottomSafe, verticalDivision: divisionRect)
    }
}

/// Disables the iOS 27.1+ side vertical toolbar in two-column split layout so both side-by-side
/// NavigationStacks share consistent horizontal top bars.
private struct DisableVerticalToolbarIfAvailable: ViewModifier {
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
private struct SharePendingDeliveryPill: View {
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
private struct SharePendingDeliveryPillV27: View {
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
#endif

/// Row interactions: long-press native context menu with Pin, Mute, Rename, Archive, Copy Session ID, and Delete.
private struct RowActions: ViewModifier {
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
                if let onToggleUnread {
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


/// Show/hide button for the conversation list column, placed in the chat column's toolbar.
private struct SidebarToggleToolbarItem: ToolbarContent {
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
/// the top toolbar, so the same bottom capsule is drawn by hand with the native glass effect.
private struct ConversationSearch: ViewModifier {
    @Binding var text: String
    let usesBottomCapsule: Bool
    let bottomSafeArea: CGFloat
    var filterName: String? = nil
    var isSearchFocused: FocusState<Bool>.Binding
    @Binding var isSearchPresented: Bool
    var onBottomCapsuleAppear: (() -> Void)? = nil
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
                    .mgyGlassCapsule()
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
        } else {
            content.searchable(text: $text, isPresented: $isSearchPresented, prompt: prompt)
        }
    }
}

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

/// Animatable top-anchored vertical reveal layout: expands strictly downward and collapses strictly upward
/// while keeping its top edge welded to the header above with zero vertical centering drift.
private struct VerticalRevealLayout: Layout, Animatable {
    var progress: CGFloat

    var animatableData: CGFloat {
        get { progress }
        set { progress = newValue }
    }

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        guard let child = subviews.first else {
            return CGSize(width: proposal.width ?? 0, height: 0)
        }
        let childSize = child.sizeThatFits(ProposedViewSize(width: proposal.width, height: nil))
        let clamped = max(0, min(1, progress))
        return CGSize(width: proposal.width ?? childSize.width, height: childSize.height * clamped)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        guard let child = subviews.first else { return }
        child.place(
            at: CGPoint(x: bounds.minX, y: bounds.minY),
            anchor: .topLeading,
            proposal: ProposedViewSize(width: bounds.width, height: nil)
        )
    }
}

/// Draws only the left, bottom (with smooth rounded corners), and right borders of the recessed branch drawer tray.
private struct DrawerTraySideBottomBorder: Shape {
    var bottomRadius: CGFloat = 12
    var inset: CGFloat = 0.375

    func path(in rect: CGRect) -> Path {
        let minX = rect.minX + inset
        let maxX = rect.maxX - inset
        let maxY = rect.maxY - inset
        let r = min(bottomRadius, (maxX - minX) / 2, maxY - rect.minY)
        var path = Path()
        path.move(to: CGPoint(x: minX, y: rect.minY))
        path.addLine(to: CGPoint(x: minX, y: maxY - r))
        path.addQuadCurve(
            to: CGPoint(x: minX + r, y: maxY),
            control: CGPoint(x: minX, y: maxY)
        )
        path.addLine(to: CGPoint(x: maxX - r, y: maxY))
        path.addQuadCurve(
            to: CGPoint(x: maxX, y: maxY - r),
            control: CGPoint(x: maxX, y: maxY)
        )
        path.addLine(to: CGPoint(x: maxX, y: rect.minY))
        return path
    }
}

/// Continuous unbroken internal tree connector drawn in the same coordinate space as each embedded child slot.
private struct BranchInternalTreeConnector: Shape {
    let continuesBelow: Bool
    let bottomPadding: CGFloat
    var spineX: CGFloat = 16
    var endX: CGFloat = 27
    var cornerRadius: CGFloat = 6

    func path(in rect: CGRect) -> Path {
        let cardHeight = max(rect.height - bottomPadding, 1)
        let midY = cardHeight / 2
        let r = min(cornerRadius, max(midY - 1, 0), max(endX - spineX, 0))
        var path = Path()

        // Unbroken vertical spine + smooth rounded elbow (no overlapping vertical double-stroke)
        if continuesBelow {
            path.move(to: CGPoint(x: spineX, y: -0.5))
            path.addLine(to: CGPoint(x: spineX, y: rect.height + 0.5))

            path.move(to: CGPoint(x: spineX, y: max(0, midY - r)))
            path.addQuadCurve(
                to: CGPoint(x: spineX + r, y: midY),
                control: CGPoint(x: spineX, y: midY)
            )
            path.addLine(to: CGPoint(x: endX, y: midY))
        } else {
            path.move(to: CGPoint(x: spineX, y: -0.5))
            path.addLine(to: CGPoint(x: spineX, y: max(0, midY - r)))
            path.addQuadCurve(
                to: CGPoint(x: spineX + r, y: midY),
                control: CGPoint(x: spineX, y: midY)
            )
            path.addLine(to: CGPoint(x: endX, y: midY))
        }
        return path
    }
}

/// Direction-gated UIKit pan recognizer for embedded swipe cards inside SwiftUI List so vertical scrolling stays 100% native.
@available(iOS 18.0, *)
private struct HorizontalSwipePanGesture: UIGestureRecognizerRepresentable {
    var canSwipeRight: () -> Bool = { true }
    var onBegan: () -> Void
    var onChanged: (CGFloat) -> Void
    var onEnded: (CGFloat, CGFloat) -> Void

    func makeCoordinator(converter: CoordinateSpaceConverter) -> Coordinator {
        Coordinator(canSwipeRight: canSwipeRight)
    }

    func makeUIGestureRecognizer(context: Context) -> UIPanGestureRecognizer {
        let pan = UIPanGestureRecognizer()
        pan.maximumNumberOfTouches = 1
        pan.cancelsTouchesInView = true
        pan.delegate = context.coordinator
        return pan
    }

    func updateUIGestureRecognizer(_ recognizer: UIPanGestureRecognizer, context: Context) {
        context.coordinator.canSwipeRight = canSwipeRight
    }

    func handleUIGestureRecognizerAction(_ recognizer: UIPanGestureRecognizer, context: Context) {
        let tx = recognizer.translation(in: recognizer.view).x
        let vx = recognizer.velocity(in: recognizer.view).x
        switch recognizer.state {
        case .began:
            onBegan()
        case .changed:
            onChanged(tx)
        case .ended, .cancelled, .failed:
            onEnded(tx, vx)
        default:
            break
        }
    }

    final class Coordinator: NSObject, UIGestureRecognizerDelegate {
        var canSwipeRight: () -> Bool

        init(canSwipeRight: @escaping () -> Bool) {
            self.canSwipeRight = canSwipeRight
        }

        func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
            guard let pan = gestureRecognizer as? UIPanGestureRecognizer, let view = pan.view else {
                return false
            }
            let vel = pan.velocity(in: view)
            let trans = pan.translation(in: view)
            let absVX = abs(vel.x)
            let absVY = abs(vel.y)
            let isHorizontal: Bool
            let isRightward: Bool
            if absVX > 10 || absVY > 10 {
                isHorizontal = absVX > absVY * 1.4
                isRightward = vel.x > 0
            } else {
                isHorizontal = abs(trans.x) > abs(trans.y) * 1.4 && abs(trans.x) > 4
                isRightward = trans.x > 0
            }
            guard isHorizontal else { return false }
            if isRightward && !canSwipeRight() {
                return false
            }
            return true
        }
    }
}

private struct BranchChildHorizontalSwipeModifier: ViewModifier {
    var canSwipeRight: () -> Bool
    var onBegan: () -> Void
    var onChanged: (CGFloat) -> Void
    var onEnded: (CGFloat, CGFloat) -> Void

    @State private var isHorizontalDrag: Bool? = nil

    func body(content: Content) -> some View {
        if #available(iOS 18.0, *) {
            content.gesture(
                HorizontalSwipePanGesture(
                    canSwipeRight: canSwipeRight,
                    onBegan: onBegan,
                    onChanged: onChanged,
                    onEnded: onEnded
                )
            )
        } else {
            content.simultaneousGesture(
                DragGesture(minimumDistance: 14, coordinateSpace: .local)
                    .onChanged { value in
                        let dx = value.translation.width
                        let dy = value.translation.height
                        if isHorizontalDrag == nil {
                            let isHoriz = abs(dx) > abs(dy) * 1.4 && abs(dx) > 4
                            if isHoriz && (dx < 0 || canSwipeRight()) {
                                isHorizontalDrag = true
                                onBegan()
                            } else if abs(dy) > 8 || abs(dx) > 12 {
                                isHorizontalDrag = false
                            }
                        }
                        if isHorizontalDrag == true {
                            onChanged(dx)
                        }
                    }
                    .onEnded { value in
                        let wasHorizontal = isHorizontalDrag == true
                        isHorizontalDrag = nil
                        guard wasHorizontal else { return }
                        let tx = value.translation.width
                        let estimatedVelocity = (value.predictedEndTranslation.width - tx) * 4.0
                        onEnded(tx, estimatedVelocity)
                    }
            )
        }
    }
}

/// Embedded child side-question card inside the recessed branch drawer with Tap, Long-Press Context Menu (Copy ID / Delete), and trailing Delete swipe.
private struct BranchChildSwipeRow<StatusBadge: View>: View {
    @Environment(\.colorScheme) private var colorScheme

    let item: ConversationItem
    let hasDraft: Bool
    let isSelected: Bool
    var isRecentlyReturned: Bool = false
    let isSwipedOpen: Bool
    let onSwipeStateChanged: (Bool) -> Void
    let onWillBeginSwipe: () -> Void
    let onTap: () -> Void
    let onCopyId: () -> Void
    let onDelete: () -> Void
    let isSplit: Bool
    @ViewBuilder let statusBadge: () -> StatusBadge

    @State private var offsetX: CGFloat = 0
    @State private var dragStartOffset: CGFloat = 0

    private let maxTrailingReveal: CGFloat = 52

    var body: some View {
        let cardShape = RoundedRectangle(cornerRadius: 10, style: .continuous)
        let cardBackground = colorScheme == .dark
            ? Color(uiColor: .tertiarySystemBackground)
            : Color(uiColor: .systemBackground)
        let cardBorder = colorScheme == .dark
            ? Color.white.opacity(0.08)
            : Color.black.opacity(0.065)

        ZStack {
            if offsetX < -0.5 {
                HStack(spacing: 0) {
                    Spacer(minLength: 0)
                    Button {
                        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                        closeSwipe()
                        onDelete()
                    } label: {
                        Image(systemName: "trash.fill")
                            .font(.system(size: 12.5, weight: .semibold))
                            .foregroundColor(.white)
                            .frame(width: 30, height: 30)
                            .background(Color.red)
                            .clipShape(Circle())
                    }
                    .buttonStyle(.plain)
                    .frame(width: maxTrailingReveal)
                }
            }

            HStack(alignment: .center, spacing: 5) {
                Text(item.title)
                    .font(.system(size: 13.5, weight: .medium))
                    .lineLimit(1)
                    .truncationMode(.tail)
                    .foregroundColor(.primary)

                Spacer(minLength: 4)

                if !item.relativeTimeString.isEmpty {
                    Text(item.relativeTimeString)
                        .font(.system(size: 11))
                        .foregroundColor(.secondary)
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                }

                statusBadge()
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 8.5)
            .background {
                ZStack {
                    cardBackground
                    if !isSelected && isRecentlyReturned {
                        RecentlyReturnedCardStyle.surfaceOverlay(for: colorScheme)
                    }
                }
            }
            .overlay(
                cardShape.strokeBorder(
                    (!isSelected && isRecentlyReturned)
                        ? RecentlyReturnedCardStyle.borderColor(for: colorScheme)
                        : cardBorder,
                    lineWidth: (!isSelected && isRecentlyReturned) ? 0.75 : 0.5
                )
            )
            .overlay {
                if isSelected {
                    cardShape.fill(Color.accentColor.opacity(0.10))
                    cardShape.stroke(Color.accentColor.opacity(0.55), lineWidth: 1.5)
                }
            }
            .clipShape(cardShape)
            .animation(.easeOut(duration: 0.18), value: isRecentlyReturned)
            .shadow(
                color: colorScheme == .dark ? .clear : Color.black.opacity(0.035),
                radius: 1.5,
                x: 0,
                y: 0.5
            )
            .contentShape(cardShape)
            .offset(x: offsetX)
            .onTapGesture {
                if abs(offsetX) > 1 {
                    closeSwipe()
                } else {
                    onTap()
                }
            }
            .modifier(
                BranchChildHorizontalSwipeModifier(
                    canSwipeRight: { offsetX < -0.5 },
                    onBegan: {
                        onWillBeginSwipe()
                        dragStartOffset = offsetX
                    },
                    onChanged: { tx in
                        let raw = dragStartOffset + tx
                        if raw > 0 {
                            offsetX = 0
                        } else if raw < -maxTrailingReveal {
                            offsetX = -maxTrailingReveal + (raw + maxTrailingReveal) * 0.22
                        } else {
                            offsetX = raw
                        }
                    },
                    onEnded: { _, vx in
                        let target: CGFloat
                        if vx < -420 || offsetX < -maxTrailingReveal * 0.45 {
                            target = -maxTrailingReveal
                        } else {
                            target = 0
                        }
                        if target != 0 && dragStartOffset == 0 {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        }
                        withAnimation(.snappy(duration: 0.24, extraBounce: 0)) {
                            offsetX = target
                        }
                        onSwipeStateChanged(target != 0)
                    }
                )
            )
            .modifier(RowActions(
                isSplit: isSplit,
                item: item,
                onCopyId: onCopyId,
                onDelete: onDelete
            ))
            .contentShape(.hoverEffect, cardShape)
            .hoverEffect(.highlight)
        }
        .clipShape(cardShape)
        .onChange(of: isSwipedOpen) { _, open in
            if !open && offsetX != 0 {
                withAnimation(.snappy(duration: 0.22, extraBounce: 0)) {
                    offsetX = 0
                }
            }
        }
    }

    private func closeSwipe() {
        withAnimation(.snappy(duration: 0.22, extraBounce: 0)) {
            offsetX = 0
        }
        onSwipeStateChanged(false)
    }
}

/// 扩展点击热区的导航栏原生按钮，兼顾 iOS 18 与 iOS 26/27 Liquid Glass 圆形胶囊点击体验。
private final class ToolbarHitExpandedButton: UIButton {
    override func point(inside point: CGPoint, with event: UIEvent?) -> Bool {
        bounds.insetBy(dx: -8, dy: -8).contains(point)
    }
}

/// 导航栏单点 + 长按原生按钮公共封装：
/// - 基于真实 UIButton（UIControl），天然避开 NavigationBarTapHelper 拦截并适配 Liquid Glass 药丸样式；
/// - 每次 .touchDown 自动重置长按抑制标志，长按触发后在下一轮主线程立即清除，避免吞掉紧随其后的正常单击。
private struct ToolbarIconActionControl: UIViewRepresentable {
    let systemImage: String
    let symbolWeight: UIImage.SymbolWeight
    let accessibilityLabel: String
    let accessibilityHint: String
    let onTap: () -> Void
    let onLongPress: () -> Void

    func makeCoordinator() -> Coordinator {
        Coordinator(onTap: onTap, onLongPress: onLongPress)
    }

    func makeUIView(context: Context) -> ToolbarHitExpandedButton {
        let button = ToolbarHitExpandedButton(type: .system)
        let config = UIImage.SymbolConfiguration(pointSize: 16, weight: symbolWeight)
        button.setImage(UIImage(systemName: systemImage, withConfiguration: config), for: .normal)
        button.tintColor = .systemIndigo
        button.backgroundColor = .clear
        button.isOpaque = false
        button.accessibilityLabel = accessibilityLabel
        button.accessibilityHint = accessibilityHint
        button.addTarget(context.coordinator, action: #selector(Coordinator.handleTouchDown), for: .touchDown)
        button.addTarget(context.coordinator, action: #selector(Coordinator.handleTap), for: .touchUpInside)

        let lp = UILongPressGestureRecognizer(target: context.coordinator, action: #selector(Coordinator.handleLongPress(_:)))
        lp.minimumPressDuration = 0.35
        lp.cancelsTouchesInView = true
        button.addGestureRecognizer(lp)
        return button
    }

    func updateUIView(_ uiView: ToolbarHitExpandedButton, context: Context) {
        context.coordinator.onTap = onTap
        context.coordinator.onLongPress = onLongPress
        if uiView.tintColor != .systemIndigo {
            uiView.tintColor = .systemIndigo
        }
        if uiView.accessibilityLabel != accessibilityLabel {
            uiView.accessibilityLabel = accessibilityLabel
        }
        if uiView.accessibilityHint != accessibilityHint {
            uiView.accessibilityHint = accessibilityHint
        }
    }

    final class Coordinator: NSObject {
        var onTap: () -> Void
        var onLongPress: () -> Void
        private var suppressNextTap = false

        init(onTap: @escaping () -> Void, onLongPress: @escaping () -> Void) {
            self.onTap = onTap
            self.onLongPress = onLongPress
        }

        @objc func handleTouchDown() {
            suppressNextTap = false
        }

        @objc func handleTap() {
            if suppressNextTap {
                suppressNextTap = false
                return
            }
            onTap()
        }

        @objc func handleLongPress(_ gesture: UILongPressGestureRecognizer) {
            switch gesture.state {
            case .began:
                suppressNextTap = true
                if let btn = gesture.view as? UIButton {
                    btn.isHighlighted = false
                    btn.cancelTracking(with: nil)
                }
                onLongPress()
            case .ended, .cancelled, .failed:
                DispatchQueue.main.async { [weak self] in
                    self?.suppressNextTap = false
                }
            default:
                break
            }
        }
    }
}

fileprivate func workspaceDisplayFontDesign(for text: String, preferDefault: Bool) -> Font.Design {
    if preferDefault { return .default }
    // iOS SF Mono lacks native Hebrew/Arabic glyphs and falls back to stretched wide cells.
    for scalar in text.unicodeScalars {
        let v = scalar.value
        if (v >= 0x0590 && v <= 0x05FF)
            || (v >= 0x0600 && v <= 0x06FF)
            || (v >= 0x0750 && v <= 0x077F)
            || (v >= 0xFB50 && v <= 0xFDFF)
            || (v >= 0xFE70 && v <= 0xFEFF) {
            return .default
        }
    }
    return .monospaced
}

fileprivate enum ConversationStatusBadgeStrings {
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
private struct ArchivedConversationsModalSheet: View {
    @Environment(\.dismiss) private var dismiss
    let viewModel: ConversationListViewModel
    let onOpenConversation: (ConversationItem) -> Void
    @State private var searchText = ""
    @State private var pendingDeleteItem: ConversationItem? = nil
    @State private var selectedTab: ArchivedTab = .conversations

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
                                                    .padding(.horizontal, 10)
                                                    .padding(.vertical, 5)
                                                    .background(Color(uiColor: .secondarySystemFill), in: Capsule())
                                            }
                                            .buttonStyle(.borderless)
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
                    List {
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
                        }
                        ForEach(filteredItems) { item in
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                onOpenConversation(item)
                            } label: {
                                HStack(alignment: .center, spacing: 10) {
                                    VStack(alignment: .leading, spacing: 4) {
                                        Text(item.title)
                                            .font(.system(size: 15, weight: .semibold))
                                            .foregroundStyle(.primary)
                                            .lineLimit(1)
                                        HStack(spacing: 6) {
                                            let wsArchived = item.isPureChat ? String(localized: "独立会话") : item.workspaceName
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
                                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                        viewModel.toggleArchive(item: item)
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
                                .padding(.vertical, 3)
                            }
                            .buttonStyle(.plain)
                            .swipeActions(edge: .trailing, allowsFullSwipe: false) {
                                Button(role: .destructive) {
                                    pendingDeleteItem = item
                                } label: {
                                    Label(String(localized: "删除"), systemImage: "trash")
                                }
                                Button {
                                    viewModel.toggleArchive(item: item)
                                } label: {
                                    Label(String(localized: "取消归档"), systemImage: "tray.and.arrow.up")
                                }
                                .tint(.indigo)
                            }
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
                            .listRowSeparator(.hidden)
                        }
                    }
                    .listStyle(.insetGrouped)
                }
            }
            }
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
                if newTab == .projects {
                    Task { await viewModel.loadArchivedProjects() }
                }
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
                String(localized: "确定永久删除此归档会话吗？"),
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
}

private enum ConversationRowConfirmation: Equatable {
    case pin(ConversationItem)
    case archive(ConversationItem)
    case delete(ConversationItem)

    var item: ConversationItem {
        switch self {
        case .pin(let item), .archive(let item), .delete(let item):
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
        case .delete(let item):
            return item.isDraft
                ? String(localized: "确定删除此草稿会话吗？\n此操作将删除本地临时会话且无法撤销。")
                : String(localized: "确定删除此会话吗？\n此操作将永久删除会话记录且无法撤销。")
        }
    }

    static func == (lhs: Self, rhs: Self) -> Bool {
        switch (lhs, rhs) {
        case (.pin(let a), .pin(let b)):
            return a.id == b.id && a.isPinned == b.isPinned
        case (.archive(let a), .archive(let b)):
            return a.id == b.id && a.isArchived == b.isArchived
        case (.delete(let a), .delete(let b)):
            return a.id == b.id && a.isDraft == b.isDraft
        default:
            return false
        }
    }
}

/// 行级统一确认弹窗修饰器：
/// - 挂载在具体会话卡片 / 旁路子行上，确保 iOS 26/27 Liquid Glass 与 iPad 气泡精准锚定在被操作行旁（避免挂在 List 容器级时飘到顶部）；
/// - 将置顶 / 归档 / 删除三类确认收敛为单一 `.confirmationDialog`，未激活行不触发本地化字符串查找，兼顾列表滚动性能。
private struct ConversationRowConfirmationDialogModifier: ViewModifier {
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
                case .delete(let target):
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

fileprivate typealias BranchAggregateStatus = ConversationListViewModel.BranchAggregateStatus

@Observable
@MainActor
private final class FirstCardPeekState {
    var offset: CGFloat = 0
}

private struct FirstCardPeekOffsetModifier: ViewModifier {
    let state: FirstCardPeekState
    let isEnabled: Bool

    func body(content: Content) -> some View {
        if isEnabled {
            content
                .offset(x: state.offset)
                .animation(.spring(response: 0.38, dampingFraction: 0.74), value: state.offset)
        } else {
            content
        }
    }
}

/// 隔离追踪「展开较早会话」行可见性：仅由底部悬浮条观察，绝不触发 `ConversationListView.body` 重绘，保持 120Hz 满帧滚动。
@Observable
@MainActor
private final class OverflowCollapseBarState {
    @ObservationIgnored private var visibleOverflowRows: [String: Set<String>] = [:]
    @ObservationIgnored private let coalescer = NextFrameCoalescer()
    private(set) var activeFolderID: String? = nil

    func rowAppeared(folderID: String, rowID: String) {
        var set = visibleOverflowRows[folderID] ?? []
        guard set.insert(rowID).inserted else { return }
        visibleOverflowRows[folderID] = set
        scheduleRecomputeActive()
    }

    func rowDisappeared(folderID: String, rowID: String) {
        guard var set = visibleOverflowRows[folderID] else { return }
        guard set.remove(rowID) != nil else { return }
        if set.isEmpty {
            visibleOverflowRows.removeValue(forKey: folderID)
        } else {
            visibleOverflowRows[folderID] = set
        }
        scheduleRecomputeActive()
    }

    func clear(folderID: String) {
        guard visibleOverflowRows.removeValue(forKey: folderID) != nil else { return }
        scheduleRecomputeActive()
    }

    func clearAll() {
        coalescer.cancel()
        guard !visibleOverflowRows.isEmpty || activeFolderID != nil else { return }
        visibleOverflowRows.removeAll()
        coalescer.schedule { [weak self] in
            guard let self, self.visibleOverflowRows.isEmpty, self.activeFolderID != nil else { return }
            self.activeFolderID = nil
        }
    }

    private func scheduleRecomputeActive() {
        coalescer.schedule { [weak self] in
            self?.recomputeActive()
        }
    }

    private func recomputeActive() {
        let next = visibleOverflowRows.first(where: { !$0.value.isEmpty })?.key
        if activeFolderID != next {
            activeFolderID = next
        }
    }
}

private struct OptionalOverflowVisibilityModifier: ViewModifier {
    let overflowFolderID: String?
    let rowID: String
    let tracker: OverflowCollapseBarState

    func body(content: Content) -> some View {
        content.background {
            if let folderID = overflowFolderID {
                Color.clear
                    .allowsHitTesting(false)
                    .onAppear { tracker.rowAppeared(folderID: folderID, rowID: rowID) }
                    .onDisappear { tracker.rowDisappeared(folderID: folderID, rowID: rowID) }
            }
        }
    }
}

private struct ListScrollMetrics: Equatable {
    let distFromTop: CGFloat
    let distFromBottom: CGFloat
    let maxScroll: CGFloat
}

/// UIKit `UIScrollView` KVO bridge for the sidebar/home `List`, replacing SwiftUI's
/// `.onScrollGeometryChange` so animated split-column resizes and collection-view self-sizing
/// never trigger `Geometry action is cycling between duplicate values.` or per-frame faults.
private struct ListScrollMetricsBridge: UIViewRepresentable {
    let state: ListEdgeJumpState
    let workbenchPinState: WorkbenchChromePinState
    let workbenchRowIndex: Int?

    func makeCoordinator() -> Coordinator {
        Coordinator(
            state: state,
            workbenchPinState: workbenchPinState,
            workbenchRowIndex: workbenchRowIndex
        )
    }

    func makeUIView(context: Context) -> BridgeView {
        let view = BridgeView()
        view.isUserInteractionEnabled = false
        view.backgroundColor = .clear
        view.coordinator = context.coordinator
        return view
    }

    func updateUIView(_ uiView: BridgeView, context: Context) {
        let rowIndexChanged = context.coordinator.workbenchRowIndex != workbenchRowIndex
        context.coordinator.state = state
        context.coordinator.workbenchPinState = workbenchPinState
        context.coordinator.workbenchRowIndex = workbenchRowIndex
        uiView.coordinator = context.coordinator
        uiView.scheduleAttachIfNeeded()
        if rowIndexChanged {
            context.coordinator.scheduleRecomputePinStateIfAttached()
        }
    }

    static func dismantleUIView(_ uiView: BridgeView, coordinator: Coordinator) {
        coordinator.detach()
    }

    final class BridgeView: UIView {
        weak var coordinator: Coordinator?
        private var isAttachScheduled = false

        override func didMoveToWindow() {
            super.didMoveToWindow()
            if window != nil {
                scheduleAttachIfNeeded()
            } else {
                coordinator?.detach()
            }
        }

        override func didMoveToSuperview() {
            super.didMoveToSuperview()
            if superview != nil && window != nil {
                scheduleAttachIfNeeded()
            }
        }

        override func layoutSubviews() {
            super.layoutSubviews()
            if coordinator?.needsAttach == true && window != nil {
                scheduleAttachIfNeeded()
            }
        }

        func scheduleAttachIfNeeded() {
            guard window != nil, coordinator?.needsAttach == true, !isAttachScheduled else { return }
            isAttachScheduled = true
            DispatchQueue.main.async { [weak self] in
                guard let self else { return }
                self.isAttachScheduled = false
                guard self.window != nil, let coordinator = self.coordinator else { return }
                if let sv = self.resolveListScrollView() {
                    coordinator.attach(to: sv)
                }
            }
        }

        private func resolveListScrollView() -> UIScrollView? {
            var cursor = superview
            while let current = cursor {
                if let sv = current as? UIScrollView, sv.isScrollEnabled, sv.bounds.height > 120 {
                    return sv
                }
                cursor = current.superview
            }
            guard let rootView = nearestViewController?.view else { return nil }
            if let cv = Self.findCollectionView(in: rootView) {
                return cv
            }
            return Self.findVerticalScrollView(in: rootView)
        }

        private static func findCollectionView(in view: UIView) -> UICollectionView? {
            if let cv = view as? UICollectionView, cv.isScrollEnabled, cv.bounds.height > 120 {
                return cv
            }
            for sub in view.subviews {
                if let found = findCollectionView(in: sub) {
                    return found
                }
            }
            return nil
        }

        private static func findVerticalScrollView(in view: UIView) -> UIScrollView? {
            if let sv = view as? UIScrollView, sv.isScrollEnabled, sv.bounds.height > 120 {
                return sv
            }
            for sub in view.subviews {
                if let found = findVerticalScrollView(in: sub) {
                    return found
                }
            }
            return nil
        }
    }

    @MainActor
    final class Coordinator {
        var state: ListEdgeJumpState
        var workbenchPinState: WorkbenchChromePinState
        var workbenchRowIndex: Int?
        private weak var scrollView: UIScrollView?
        private weak var observedNavBar: UINavigationBar?
        private var contentOffsetObs: NSKeyValueObservation?
        private var contentSizeObs: NSKeyValueObservation?
        private var boundsObs: NSKeyValueObservation?
        private var navBarBoundsObs: NSKeyValueObservation?
        private var lastMetrics: ListScrollMetrics? = nil
        private var lastPinned: Bool = false
        private let recomputeCoalescer = NextFrameCoalescer()

        init(state: ListEdgeJumpState, workbenchPinState: WorkbenchChromePinState, workbenchRowIndex: Int?) {
            self.state = state
            self.workbenchPinState = workbenchPinState
            self.workbenchRowIndex = workbenchRowIndex
        }

        func scheduleRecomputePinStateIfAttached() {
            recomputeCoalescer.schedule { [weak self] in
                self?.recomputePinStateIfAttached()
            }
        }

        private func recomputePinStateIfAttached() {
            if workbenchRowIndex == nil {
                if lastPinned {
                    lastPinned = false
                    workbenchPinState.update(isPinned: false)
                }
                return
            }
            guard let sv = scrollView, sv.window != nil else { return }
            emitMetrics(from: sv)
        }

        var needsAttach: Bool {
            scrollView == nil || scrollView?.window == nil
        }

        func attach(to sv: UIScrollView) {
            if scrollView === sv {
                attachNavBarIfNeeded(for: sv)
                emitMetrics(from: sv)
                return
            }
            detach()
            scrollView = sv
            contentOffsetObs = sv.observe(\.contentOffset, options: [.new]) { [weak self] scrollView, _ in
                guard Thread.isMainThread else { return }
                MainActor.assumeIsolated {
                    self?.emitMetrics(from: scrollView)
                }
            }
            contentSizeObs = sv.observe(\.contentSize, options: [.new]) { [weak self] scrollView, _ in
                guard Thread.isMainThread else { return }
                MainActor.assumeIsolated {
                    self?.emitMetrics(from: scrollView)
                }
            }
            boundsObs = sv.observe(\.bounds, options: [.new]) { [weak self] scrollView, _ in
                guard Thread.isMainThread else { return }
                MainActor.assumeIsolated {
                    self?.emitMetrics(from: scrollView)
                }
            }
            attachNavBarIfNeeded(for: sv)
            emitMetrics(from: sv)
        }

        private func attachNavBarIfNeeded(for sv: UIScrollView) {
            guard let navBar = sv.nearestViewController?.navigationController?.navigationBar else { return }
            guard observedNavBar !== navBar else { return }
            navBarBoundsObs?.invalidate()
            observedNavBar = navBar
            navBarBoundsObs = navBar.observe(\.bounds, options: [.new]) { [weak self] _, _ in
                guard Thread.isMainThread else { return }
                MainActor.assumeIsolated {
                    guard let self, let sv = self.scrollView else { return }
                    self.emitMetrics(from: sv)
                }
            }
        }

        func detach() {
            recomputeCoalescer.cancel()
            contentOffsetObs?.invalidate()
            contentSizeObs?.invalidate()
            boundsObs?.invalidate()
            navBarBoundsObs?.invalidate()
            contentOffsetObs = nil
            contentSizeObs = nil
            boundsObs = nil
            navBarBoundsObs = nil
            observedNavBar = nil
            scrollView = nil
            lastMetrics = nil
            lastPinned = false
            workbenchPinState.reset()
        }

        private func emitMetrics(from sv: UIScrollView) {
            let visibleH = sv.bounds.height
            guard visibleH > 1 else { return }
            let minY = -sv.adjustedContentInset.top
            let maxY = max(minY, sv.contentSize.height + sv.adjustedContentInset.bottom - visibleH)
            let rawY = sv.contentOffset.y

            updateWorkbenchPinState(for: sv, rawY: rawY, minY: minY)

            let distTop = max(0, ((rawY - minY) / 4).rounded() * 4)
            let distBottom = max(0, ((maxY - rawY) / 4).rounded() * 4)
            let maxS = max(0, ((maxY - minY) / 4).rounded() * 4)
            let next = ListScrollMetrics(distFromTop: distTop, distFromBottom: distBottom, maxScroll: maxS)
            if let prev = lastMetrics {
                guard prev != next else { return }
                lastMetrics = next
                state.update(oldMetrics: prev, newMetrics: next)
            } else {
                lastMetrics = next
                state.update(oldMetrics: next, newMetrics: next)
            }
        }

        private func updateWorkbenchPinState(for sv: UIScrollView, rawY: CGFloat, minY: CGFloat) {
            guard let rowIndex = workbenchRowIndex else {
                if lastPinned {
                    lastPinned = false
                    workbenchPinState.update(isPinned: false)
                }
                return
            }

            attachNavBarIfNeeded(for: sv)
            if let nav = sv.nearestViewController?.navigationController {
                let isRootTop = nav.viewControllers.count <= 1 || nav.topViewController === sv.nearestViewController
                guard isRootTop else { return }
                if let tc = nav.transitionCoordinator {
                    tc.animate(alongsideTransition: nil) { [weak self] _ in
                        self?.scheduleRecomputePinStateIfAttached()
                    }
                    return
                }
                if nav.topViewController?.navigationItem.searchController?.isActive == true {
                    return
                }
            }
            let isNavBarCollapsed: Bool
            if let navBar = observedNavBar ?? sv.nearestViewController?.navigationController?.navigationBar,
               navBar.bounds.height > 1 {
                let contentRowMaxY = navBar.agy_topContentRowMaxY()
                let effectiveHeight = navBar.agy_effectiveTitleBarHeight()
                let largeTitleVisible = navBar.agy_visibleLargeTitleContainerFrame(minY: contentRowMaxY) != nil
                isNavBarCollapsed = !largeTitleVisible && effectiveHeight <= contentRowMaxY + 6
            } else {
                isNavBarCollapsed = true
            }

            guard let cv = sv as? UICollectionView,
                  cv.numberOfSections > 0,
                  rowIndex >= 0,
                  rowIndex < cv.numberOfItems(inSection: 0),
                  let attrs = cv.layoutAttributesForItem(at: IndexPath(item: rowIndex, section: 0)) else {
                return
            }
            let inlineRowTopY = attrs.frame.minY

            // Position of the inline workbench chrome row relative to `sv`'s top safe area
            // (where the pinned overlay sits). Negative means the inline row has scrolled
            // above the collapsed navigation bar's bottom edge.
            let inlineTopRelativeToSafeTop = inlineRowTopY - (rawY - minY)
            let nextPinned: Bool
            if lastPinned {
                nextPinned = isNavBarCollapsed && inlineTopRelativeToSafeTop <= 0.5
            } else {
                nextPinned = isNavBarCollapsed && inlineTopRelativeToSafeTop < -0.5
            }

            if nextPinned != lastPinned {
                lastPinned = nextPinned
                workbenchPinState.update(isPinned: nextPinned)
            }
        }
    }
}

/// Coalesces UIKit/KVO/geometry-driven SwiftUI state mutations across CoreAnimation VSync
/// boundaries using `CADisplayLink`, ensuring at most ONE state write per rendered display
/// frame even when TSan or heavy layout stalls a frame beyond 50ms.
@MainActor
private final class NextFrameCoalescer {
    private final class WeakProxy: NSObject {
        weak var owner: NextFrameCoalescer?
        init(_ owner: NextFrameCoalescer) { self.owner = owner }
        @objc func handleVSync(_ link: CADisplayLink) {
            if let owner {
                MainActor.assumeIsolated { owner.onVSync(link) }
            } else {
                link.invalidate()
            }
        }
    }

    private nonisolated(unsafe) var displayLink: CADisplayLink?
    private nonisolated(unsafe) var delayWorkItem: DispatchWorkItem?
    private var pendingAction: (() -> Void)?
    private let minInterval: CFTimeInterval
    private var readyAt: CFTimeInterval = 0
    private var lastCommitAt: CFTimeInterval = 0
    private var lastAppearHandledAt: CFTimeInterval = 0

    init(minInterval: CFTimeInterval = 0) {
        self.minInterval = minInterval
    }

    func markAppearHandled() {
        lastAppearHandledAt = CACurrentMediaTime()
    }

    var elapsedSinceAppearHandled: CFTimeInterval {
        CACurrentMediaTime() - lastAppearHandledAt
    }

    deinit {
        delayWorkItem?.cancel()
        displayLink?.invalidate()
    }

    func schedule(debounce: CFTimeInterval = 0, _ action: @escaping () -> Void) {
        pendingAction = action
        let now = CACurrentMediaTime()
        let nextAllowed = minInterval > 0 ? (lastCommitAt + minInterval) : 0
        readyAt = max(now + debounce, nextAllowed)
        let remaining = readyAt - now
        if remaining > 0.12 {
            // Long settle delays (e.g. ~0.42s navigation pop transition): wait on a cancellable
            // GCD timer instead of waking CADisplayLink every VSync, then land on one final VSync.
            displayLink?.invalidate()
            displayLink = nil
            delayWorkItem?.cancel()
            let item = DispatchWorkItem { [weak self] in
                MainActor.assumeIsolated {
                    guard let self else { return }
                    self.delayWorkItem = nil
                    guard self.pendingAction != nil else { return }
                    self.armDisplayLinkIfNeeded()
                }
            }
            delayWorkItem = item
            DispatchQueue.main.asyncAfter(deadline: .now() + remaining, execute: item)
            return
        }
        delayWorkItem?.cancel()
        delayWorkItem = nil
        armDisplayLinkIfNeeded()
    }

    private func armDisplayLinkIfNeeded() {
        guard displayLink == nil else { return }
        let link = CADisplayLink(target: WeakProxy(self), selector: #selector(WeakProxy.handleVSync(_:)))
        link.add(to: .main, forMode: .common)
        displayLink = link
    }

    func cancel() {
        pendingAction = nil
        delayWorkItem?.cancel()
        delayWorkItem = nil
        displayLink?.invalidate()
        displayLink = nil
    }

    private func onVSync(_ link: CADisplayLink) {
        guard let action = pendingAction else {
            link.invalidate()
            if displayLink === link { displayLink = nil }
            return
        }
        let now = CACurrentMediaTime()
        if now + 0.001 < readyAt {
            return
        }
        pendingAction = nil
        lastCommitAt = now
        link.invalidate()
        if displayLink === link { displayLink = nil }
        action()
    }
}

/// Batches `layoutGeometry` and `homeOverlayGlobalOrigin` updates from separate `.onGeometryChange`
/// modifiers into a single next-VSync commit so root `NavigationStack` / `splitLayout` never
/// re-evaluates twice within the same frame.
@MainActor
private final class RootGeometryCoalescer {
    private let coalescer = NextFrameCoalescer()
    private var pendingGeometry: AdaptiveLayoutGeometry? = nil
    private var pendingOrigin: CGPoint? = nil

    func enqueueGeometry(
        _ geometry: AdaptiveLayoutGeometry,
        commit: @escaping (AdaptiveLayoutGeometry?, CGPoint?) -> Void
    ) {
        pendingGeometry = geometry
        scheduleCommit(commit)
    }

    func enqueueOrigin(
        _ origin: CGPoint,
        commit: @escaping (AdaptiveLayoutGeometry?, CGPoint?) -> Void
    ) {
        pendingOrigin = origin
        scheduleCommit(commit)
    }

    private func scheduleCommit(_ commit: @escaping (AdaptiveLayoutGeometry?, CGPoint?) -> Void) {
        coalescer.schedule { [weak self] in
            guard let self else { return }
            let geo = self.pendingGeometry
            let origin = self.pendingOrigin
            self.pendingGeometry = nil
            self.pendingOrigin = nil
            commit(geo, origin)
        }
    }
}

/// Isolated pin state for the home workbench chrome (workspace toolbar + optional status filter).
/// Only observed by `InlineWorkbenchChromeRow` and `PinnedWorkbenchChromeOverlay` so scrolling
/// never triggers `ConversationListView.body` recomputation.
@Observable
@MainActor
private final class WorkbenchChromePinState {
    private(set) var isPinned: Bool = false
    @ObservationIgnored private var pendingPinned: Bool? = nil
    @ObservationIgnored private let coalescer = NextFrameCoalescer(minInterval: 0.032)

    func update(isPinned next: Bool) {
        if pendingPinned == next { return }
        if pendingPinned == nil && isPinned == next { return }
        pendingPinned = next
        coalescer.schedule { [weak self] in
            guard let self, let target = self.pendingPinned else { return }
            self.pendingPinned = nil
            if self.isPinned != target {
                self.isPinned = target
            }
        }
    }

    func reset() {
        coalescer.cancel()
        pendingPinned = nil
        if isPinned {
            coalescer.schedule { [weak self] in
                guard let self, self.pendingPinned == nil else { return }
                if self.isPinned {
                    self.isPinned = false
                }
            }
        }
    }
}

private struct InlineWorkbenchChromeRow<Content: View>: View {
    let pinState: WorkbenchChromePinState
    @ViewBuilder let content: () -> Content

    var body: some View {
        content()
            .opacity(pinState.isPinned ? 0 : 1)
            .allowsHitTesting(!pinState.isPinned)
            .accessibilityHidden(pinState.isPinned)
    }
}

private struct PinnedWorkbenchChromeOverlay<Content: View>: View {
    let pinState: WorkbenchChromePinState
    @ViewBuilder let content: () -> Content

    var body: some View {
        if pinState.isPinned {
            content()
                // Safe to extend behind the collapsed navigation bar because this overlay only
                // mounts after the large title has collapsed (`pinState.isPinned == true`).
                // Extending `.top` prevents scrolled cards from bleeding behind iOS 26/27's
                // translucent Liquid Glass navigation buttons above the pinned bar.
                .background(Color(uiColor: .systemBackground), ignoresSafeAreaEdges: [.top, .horizontal])
                .overlay(alignment: .bottom) {
                    Rectangle()
                        .fill(Color.primary.opacity(0.08))
                        .frame(height: 0.5)
                }
        }
    }
}

/// 隔离追踪首页列表滚动距离与方向：仅由右下角「回到顶部/直达底部」悬浮按钮观察，
/// 绝不触发 `ConversationListView.body` 重绘，保持 120Hz 满帧滚动。
@Observable
@MainActor
private final class ListEdgeJumpState {
    private(set) var jumpToTopActive: Bool = false
    private(set) var opacity: Double = 0.0
    @ObservationIgnored private var pendingPair: (old: ListScrollMetrics, new: ListScrollMetrics)? = nil
    @ObservationIgnored private let coalescer = NextFrameCoalescer(minInterval: 0.05)

    func update(oldMetrics: ListScrollMetrics, newMetrics: ListScrollMetrics) {
        if let existing = pendingPair {
            pendingPair = (existing.old, newMetrics)
        } else {
            pendingPair = (oldMetrics, newMetrics)
        }
        coalescer.schedule { [weak self] in
            guard let self, let pair = self.pendingPair else { return }
            self.pendingPair = nil
            self.commit(oldMetrics: pair.old, newMetrics: pair.new)
        }
    }

    private func commit(oldMetrics: ListScrollMetrics, newMetrics: ListScrollMetrics) {
        let canScroll = newMetrics.maxScroll >= 140
        var nextJumpToTop = jumpToTopActive
        if newMetrics.distFromTop <= 24 {
            nextJumpToTop = false
        } else if newMetrics.distFromBottom <= 24 {
            nextJumpToTop = true
        } else if newMetrics.distFromTop > oldMetrics.distFromTop + 4 {
            nextJumpToTop = false
        } else if newMetrics.distFromTop < oldMetrics.distFromTop - 4 {
            nextJumpToTop = true
        }

        let distanceToTarget: CGFloat = nextJumpToTop ? newMetrics.distFromTop : newMetrics.distFromBottom
        let rawOpacity: Double = canScroll
            ? min(1.0, max(0.0, Double(distanceToTarget - 24) / 260.0))
            : 0.0
        let nextOpacity: Double = rawOpacity <= 0.02
            ? 0.0
            : (rawOpacity >= 0.99 ? 1.0 : (rawOpacity * 50).rounded() / 50)

        if jumpToTopActive != nextJumpToTop {
            jumpToTopActive = nextJumpToTop
        }
        if opacity != nextOpacity {
            opacity = nextOpacity
        }
    }
}

private struct ListEdgeJumpFloatingButtonView: View {
    let state: ListEdgeJumpState
    let isSuppressed: Bool
    let onJumpToTop: () -> Void
    let onJumpToBottom: () -> Void

    var body: some View {
        let computedOpacity: Double = isSuppressed ? 0.0 : state.opacity
        let showingTop = state.jumpToTopActive

        if computedOpacity > 0.02 {
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                if showingTop {
                    onJumpToTop()
                } else {
                    onJumpToBottom()
                }
            } label: {
                Image(systemName: showingTop ? MgySymbol.jumpToTop : MgySymbol.jumpToBottom)
                    .font(.system(size: 14, weight: .bold))
                    .foregroundColor(Color.accentColor)
                    .frame(width: 40, height: 40)
                    .background(.regularMaterial)
                    .clipShape(Circle())
                    .overlay(
                        Circle()
                            .stroke(Color.accentColor.opacity(0.36), lineWidth: 0.85)
                    )
                    .shadow(color: Color.black.opacity(0.18), radius: 6, x: 0, y: 2.5)
            }
            .buttonStyle(.plain)
            .opacity(computedOpacity)
            .allowsHitTesting(computedOpacity > 0.12)
            .padding(.trailing, 14)
            .padding(.bottom, 12)
            .accessibilityIdentifier(showingTop ? "mgy.listScrollToTopButton" : "mgy.listScrollToBottomButton")
            .accessibilityLabel(showingTop ? String(localized: "回到顶部") : String(localized: "直达底部"))
            .animation(.easeOut(duration: 0.14), value: showingTop)
        }
    }
}

/// 列表底部悬浮条（位于底部搜索栏正上方）：
/// - 列表同步中时显示轻量「同步中」胶囊（不降低列表透明度）；
/// - 仅当存在展开「较早会话」的文件夹在视口内时，显示「收起较早会话」胶囊。
private struct ListBottomFloatingOverlayView: View {
    let tracker: OverflowCollapseBarState
    let viewModel: ConversationListViewModel
    let validOverflowFolderIDs: Set<String>
    let onCollapseOverflow: (String) -> Void

    var body: some View {
        let showSync = viewModel.isSyncingLive && viewModel.syncWarningMessage == nil
        let showJustSynced = !showSync && viewModel.showJustSyncedPill && viewModel.syncWarningMessage == nil
        let activeOverflowID: String? = {
            guard viewModel.isGroupedByWorkspace,
                  let id = tracker.activeFolderID,
                  validOverflowFolderIDs.contains(id) else {
                return nil
            }
            return id
        }()

        ZStack {
            if showSync || showJustSynced || activeOverflowID != nil {
                HStack(spacing: 8) {
                    if showSync || showJustSynced {
                        ZStack {
                            if showSync {
                                ProgressView()
                                    .controlSize(.mini)
                                    .scaleEffect(0.82)
                                    .tint(.secondary)
                            } else {
                                Image(systemName: "checkmark.circle.fill")
                                    .font(.system(size: 13.5, weight: .semibold))
                                    .foregroundStyle(Color.green)
                            }
                        }
                        .frame(width: 26, height: 26)
                        .background(.ultraThinMaterial, in: Circle())
                        .overlay(
                            Circle()
                                .stroke(Color.primary.opacity(0.10), lineWidth: 0.7)
                        )
                        .shadow(color: Color.black.opacity(0.10), radius: 5, y: 2)
                        .accessibilityLabel(showSync ? (viewModel.isRetryingSync ? String(localized: "更新中…") : String(localized: "同步中")) : String(localized: "已同步"))
                        .transition(.move(edge: .bottom).combined(with: .opacity))
                    }

                    if let folderID = activeOverflowID {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            onCollapseOverflow(folderID)
                        } label: {
                            HStack(spacing: 5) {
                                Image(systemName: "chevron.up")
                                    .font(.system(size: 11, weight: .bold))
                                Text(String(localized: "收起较早会话"))
                                    .font(.system(size: 12, weight: .semibold))
                                    .lineLimit(1)
                            }
                            .foregroundStyle(.primary)
                            .padding(.horizontal, 12)
                            .padding(.vertical, 7)
                            .background(.ultraThinMaterial, in: Capsule())
                            .overlay(
                                Capsule()
                                    .stroke(Color.primary.opacity(0.12), lineWidth: 0.8)
                            )
                            .shadow(color: Color.black.opacity(0.12), radius: 6, y: 2)
                        }
                        .buttonStyle(.plain)
                        .transition(.move(edge: .bottom).combined(with: .opacity))
                    }
                }
                .padding(.horizontal, 16)
                .padding(.top, 4)
                .padding(.bottom, 8)
                .transition(.move(edge: .bottom).combined(with: .opacity))
            }
        }
        .animation(.snappy(duration: 0.24), value: showSync)
        .animation(.snappy(duration: 0.24), value: showJustSynced)
        .animation(.snappy(duration: 0.24), value: activeOverflowID)
    }
}

/// 隔离观察 WorkspaceDrawerController 的轻量毛玻璃抽屉宿主（对齐全局 Liquid Glass 暗色分层设计语言）：
/// - 抽屉拉出、滑动、收起过程中仅重绘本视图的 `.offset` 与遮罩透明度，`ConversationListView` 列表本体 0 次重绘；
/// - 打开时快照工作区列表，避免拖动过程中 120Hz 重复分组计算；
/// - 收起动画全程保持挂载直至完全归位后再释放。
private struct WorkspaceQuickDrawerHostView: View {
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

private struct WorkspaceDrawerPanelContent: View {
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

                Text("\(sections.count)")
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
                                                section.isPinned
                                                    ? Color.orange.opacity(0.15)
                                                    : Color.primary.opacity(colorScheme == .dark ? 0.08 : 0.06)
                                            )
                                            .frame(width: 30, height: 30)
                                        Image(systemName: section.groupBy == .project ? (section.isPureChat ? "bubble.left.and.bubble.right.fill" : "folder.fill") : section.iconName)
                                            .font(.system(size: 12.5, weight: .semibold))
                                            .foregroundStyle(section.isPinned ? Color.orange : Color.indigo)
                                    }

                                    VStack(alignment: .leading, spacing: 2) {
                                        HStack(spacing: 4) {
                                            if section.isPinned {
                                                Image(systemName: "pin.fill")
                                                    .font(.system(size: 9, weight: .bold))
                                                    .foregroundStyle(.orange)
                                            }
                                            Text(section.title)
                                                .font(.system(size: 14, weight: .semibold, design: workspaceDisplayFontDesign(for: section.title, preferDefault: section.isPureChat)))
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
private struct ToolbarSettingsControl: View {
    let accessibilityLabel: String
    let onTap: () -> Void
    let onLongPress: () -> Void

    var body: some View {
        ToolbarIconActionControl(
            systemImage: "gearshape",
            symbolWeight: .medium,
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
private struct ToolbarNewChatControl: View {
    let accessibilityLabel: String
    let onTap: () -> Void
    let onLongPress: () -> Void

    var body: some View {
        ToolbarIconActionControl(
            systemImage: "plus",
            symbolWeight: .semibold,
            accessibilityLabel: accessibilityLabel,
            accessibilityHint: String(localized: "轻点新建会话，长按直接发起纯对话"),
            onTap: onTap,
            onLongPress: onLongPress
        )
    }
}

/// 隔离大标题折叠与按压态：仅由工具栏中间 `CollapsedNavigationTitleView` 观察，
/// 避免列表上下滑过大标题折叠阈值时触发整个 `ConversationListView` / `List` 重绘。
@Observable
@MainActor
private final class NavTitleCollapseState {
    var isCollapsed: Bool = false
    var isPressed: Bool = false
}

private struct CollapsedNavigationTitleView: View {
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

private struct OptionalGlobalRectReporter: ViewModifier {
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

private enum RecentlyReturnedCardStyle {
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

private struct RecentlyReturnedCardBorder: ViewModifier {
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

private struct MoveConversationToProjectSheet: View {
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
                                    Text(String(localized: "转为不关联项目的独立会话"))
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
