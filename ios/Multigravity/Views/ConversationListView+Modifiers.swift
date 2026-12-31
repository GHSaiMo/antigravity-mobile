import AVFoundation
import Observation
import QuartzCore
import SwiftUI


extension ConversationListView {
    func makeHomePrimarySheetsModifier() -> HomePrimarySheetsModifier {
        HomePrimarySheetsModifier(
            settings: settings,
            viewModel: viewModel,
            versionGuard: versionGuard,
            showManualInput: $showManualInput,
            showQRScanner: $showQRScanner,
            showAddHostOnboardingSheet: $showAddHostOnboardingSheet,
            pendingAddHostSheetAction: $pendingAddHostSheetAction,
            showDemoDesktopSetupSheet: $showDemoDesktopSetupSheet,
            showExitDemoAlert: $showExitDemoAlert,
            pendingMarkAllReadItems: $pendingMarkAllReadItems,
            showMarkAllReadConfirmation: $showMarkAllReadConfirmation,
            showSettings: $showSettings,
            settingsInitialDestination: $settingsInitialDestination,
            pendingAddGatewayAfterSettings: $pendingAddGatewayAfterSettings,
            showNewConversation: $showNewConversation,
            pendingCreatedConversation: $pendingCreatedConversation,
            navigationPath: $navigationPath,
            showAccountQuota: $showAccountQuota,
            accountQuotaInitialTab: accountQuotaInitialTab,
            showBackgroundTasksSheet: $showBackgroundTasksSheet,
            backgroundTasksInitialTab: backgroundTasksInitialTab,
            activeGlobalPluginTarget: $activeGlobalPluginTarget,
            activeHomeSidecarLaunch: $activeHomeSidecarLaunch,
            rebindPluginSlotContext: $rebindPluginSlotContext,
            hasBlockingModalPresented: { hasBlockingModalPresented },
            onStartPairing: { info in startPairing(info: info) },
            onOpenAddGatewayScannerOrManual: { openAddGatewayScannerOrManual() },
            onOpenAddGatewayFlow: { openAddGatewayFlow() },
            onPerformMarkAllUnreadAsRead: { items in performMarkAllUnreadAsRead(items) },
            onOpenConversationById: { targetId in openConversationById(targetId) }
        )
    }

    func makeHomeSecondarySheetsAndAlertsModifier() -> HomeSecondarySheetsAndAlertsModifier {
        HomeSecondarySheetsAndAlertsModifier(
            settings: settings,
            viewModel: viewModel,
            versionGuard: versionGuard,
            unavailablePluginPrompt: $unavailablePluginPrompt,
            rebindPluginSlotContext: $rebindPluginSlotContext,
            settingsInitialDestination: $settingsInitialDestination,
            showSettings: $showSettings,
            showArchivedModalSheet: $showArchivedModalSheet,
            showDuoNotificationCenter: $showDuoNotificationCenter,
            duoNotificationInitialFilter: duoNotificationInitialFilter,
            duoNotificationInitialHostGatewayId: duoNotificationInitialHostGatewayId,
            duoNotificationInitialHostLabel: duoNotificationInitialHostLabel,
            duoNotificationPresentationToken: duoNotificationPresentationToken,
            showSyncWarningTroubleshootSheet: $showSyncWarningTroubleshootSheet,
            syncWarningTroubleshootError: $syncWarningTroubleshootError,
            pendingOpenSettingsAfterSyncTroubleshoot: $pendingOpenSettingsAfterSyncTroubleshoot,
            showRenameAlert: $showRenameAlert,
            renameText: $renameText,
            conversationToRename: conversationToRename,
            showArchiveProjectAlert: $showArchiveProjectAlert,
            pendingArchiveProjectId: $pendingArchiveProjectId,
            conversationToMoveProject: $conversationToMoveProject,
            showGatewayRenameAlert: $showGatewayRenameAlert,
            gatewayRenameText: $gatewayRenameText,
            gatewayToRename: $gatewayToRename,
            showGatewayRemoveAlert: $showGatewayRemoveAlert,
            gatewayToRemove: $gatewayToRemove,
            showPairingConfirm: $showPairingConfirm,
            pendingPairing: $pendingPairing,
            pendingPairingConfirmText: pendingPairingConfirmText,
            pairingErrorMessage: $pairingErrorMessage,
            showQuickActionUnpairedAlert: $showQuickActionUnpairedAlert,
            showQRScanner: $showQRScanner,
            showManualInput: $showManualInput,
            onOpenHomePanelTab: { tab in openHomePanelTab(tab) },
            onOpenConversation: { item in openConversation(item) },
            onHandleDuoNotificationSelection: { notifItem in handleDuoNotificationSelection(notifItem) },
            onAllGatewaysCleared: { handleAllGatewaysCleared() },
            onConfirmPendingPairing: { await confirmPendingPairing() }
        )
    }

    func makeHomeLifecycleModifier() -> HomeLifecycleModifier {
        HomeLifecycleModifier(
            settings: settings,
            viewModel: viewModel,
            navigationPath: navigationPath,
            hasBlockingModalPresented: hasBlockingModalPresented,
            onAppearAction: {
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
            },
            onNavigationPathChange: { oldPath, newPath in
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
            },
            onConversationsCountChange: { newCount in
                if newCount > 0 {
                    scheduleHomeDiscoveryTooltipIfNeeded()
                }
            },
            onBlockingModalChange: { oldBlocked, isBlocked in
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
            },
            onDisappearAction: {
                viewModel.stopAutoRefresh()
            },
            onScenePhaseChange: { newPhase in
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
            },
            onTokenRevoked: { notif in handleTokenRevoked(notif) },
            onDidSwitchGatewayProfile: { handleDidSwitchGatewayProfile() },
            onConversationDraftChanged: { draftsVersion += 1 },
            onConversationDraftDeleted: { notif in
                draftsVersion += 1
                if let draftId = notif.object as? String {
                    viewModel.conversations.removeAll(where: { $0.id == draftId })
                }
                viewModel.reloadFromCache()
            },
            onOpenNotificationRoute: { notif in
                if let route = notif.object as? PushNotificationManager.NotificationRoute {
                    handleNotificationRoute(route)
                }
            },
            onOpenConversationById: { targetId in openConversationById(targetId) },
            onStartNewSessionForWorkspace: { notif in
                dismissAllModals()
                let wsName = (notif.object as? String) ?? ""
                let cachedProjects = ProjectCacheManager.shared.loadProjects()
                let project = cachedProjects.first(where: { !$0.isPureChat && !$0.archived && ($0.name == wsName || $0.displayName == wsName) }) ?? ProjectItem.pureChat
                settings.recordLastUsedQuickNewWorkspace(project)
                let session = CacheManager.shared.createLocalDraftSession(project: project)
                navigationPath = [session.toConversationItem()]
            }
        )
    }

    func makeHomeShareAndRoutingModifier() -> HomeShareAndRoutingModifier {
        HomeShareAndRoutingModifier(
            onRequestAddGatewayFromSettings: {
                guard settings.isPaired && !settings.isDemoMode else { return }
                openAddGatewayFlow()
            },
            onStartAutomationPromptSession: {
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
            },
            onGatewaySelfUpdateReconnected: {
                guard AppSettings.shared.isPaired, !AppSettings.shared.isDemoMode else { return }
                Task {
                    await viewModel.retrySync()
                }
            },
            onStartGatewayUpgradeAgentSession: { notif in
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
            },
            onOpenAccountQuotaSheet: { notif in
                let tab = (notif.userInfo?["tab"] as? Int) ?? 0
                openAccountQuotaSheet(initialTab: tab)
            },
            onOpenArchivedConversationsFromSettings: {
                showSettings = false
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.25) {
                    showArchivedModalSheet = true
                }
            },
            onProjectArchiveStateChanged: {
                guard AppSettings.shared.isPaired else { return }
                Task {
                    await viewModel.loadArchivedProjects()
                    _ = await ProjectCacheManager.shared.fetchAndCacheProjects()
                    await viewModel.fetchConversations(isBackgroundPoll: false)
                }
            },
            onOpenURL: { url in
                if url.isFileURL {
                    handleSharedFile(url)
                } else {
                    handleDeepLink(url)
                }
            }
        )
    }

    func makeHomeStateObserversModifier() -> HomeStateObserversModifier {
        HomeStateObserversModifier(
            settings: settings,
            viewModel: viewModel,
            shareInbox: shareInbox,
            usesSplitLayout: usesSplitLayout,
            isCompactSearchPresented: isCompactSearchPresented,
            isSplitSearchFocused: isSplitSearchFocused,
            navigationPath: $navigationPath,
            pendingShareItem: $pendingShareItem,
            onConversationListOrderChange: {
                conversationDragState.reset()
                viewModel.refreshConversationOrder()
                viewModel.handleLocalOrderModeChanged()
            },
            onGroupByWorkspaceChange: { newValue in
                conversationDragState.reset()
                if newValue {
                    lastReturnedConversationID = nil
                }
                if !newValue && workspaceDrawer.isPresented {
                    workspaceDrawer.close(animated: false)
                }
            },
            onUsesSplitLayoutChange: { isSplit in
                NavigationPopWorkaround.cancelActiveTransition()
                if quickNewChatPickerState.isPresented {
                    quickNewChatPickerState.dismiss()
                }
                splitSearchFocusTask?.cancel()
                splitSearchFocusTask = nil
                pendingSplitSearchFocus = false
                if isSplit {
                    lastReturnedConversationID = nil
                    isCompactSearchPresented = false
                } else {
                    isSplitSearchFocused = false
                }
            },
            onFloatingQuickNewChatChange: { isEnabled in
                if !isEnabled && quickNewChatPickerState.isPresented {
                    quickNewChatPickerState.dismiss()
                }
            },
            onCompactSearchPresentedChange: { presented in
                if presented && quickNewChatPickerState.isPresented {
                    quickNewChatPickerState.dismiss()
                }
            },
            onSplitSearchFocusedChange: { focused in
                if focused && quickNewChatPickerState.isPresented {
                    quickNewChatPickerState.dismiss()
                }
            },
            onHomeBottomCenterChange: { newCenter in
                if quickNewChatPickerState.isPresented {
                    quickNewChatPickerState.dismiss()
                }
                if newCenter == .searchBar && isCompactSearchPresented {
                    isCompactSearchPresented = false
                }
            },
            onScenePhaseChange: { phase in
                if phase != .active && quickNewChatPickerState.isPresented {
                    quickNewChatPickerState.dismiss()
                }
            },
            onShowHomeStatusFilterBarChange: { newValue in
                if !newValue && viewModel.selectedStatusFilter != .all {
                    viewModel.selectedStatusFilter = .all
                }
            },
            onSelectedQuotaBucketChange: {
                viewModel.publishQuotaToWidget()
            },
            onSyncRetryFailureFeedbackChange: { feedback in
                guard let feedback else { return }
                UINotificationFeedbackGenerator().notificationOccurred(.error)
                showCopyToast(
                    String(localized: "刷新失败：\(feedback.detail)"),
                    isWarning: true,
                    durationNs: 2_600_000_000
                )
            }
        )
    }
}

// MARK: - Concrete Non-Generic ViewModifiers for ConversationListView (Breaks Swift TypeDecoder Recursion Depth)

struct HomePrimarySheetsModifier: ViewModifier {
    let settings: AppSettings
    @Bindable var viewModel: ConversationListViewModel
    let versionGuard: GatewayVersionGuard
    @Binding var showManualInput: Bool
    @Binding var showQRScanner: Bool
    @Binding var showAddHostOnboardingSheet: Bool
    @Binding var pendingAddHostSheetAction: ConversationListView.AddHostSheetDismissAction?
    @Binding var showDemoDesktopSetupSheet: Bool
    @Binding var showExitDemoAlert: Bool
    @Binding var pendingMarkAllReadItems: [ConversationItem]
    @Binding var showMarkAllReadConfirmation: Bool
    @Binding var showSettings: Bool
    @Binding var settingsInitialDestination: SettingsInitialDestination?
    @Binding var pendingAddGatewayAfterSettings: Bool
    @Binding var showNewConversation: Bool
    @Binding var pendingCreatedConversation: ConversationItem?
    @Binding var navigationPath: [ConversationItem]
    @Binding var showAccountQuota: Bool
    let accountQuotaInitialTab: Int
    @Binding var showBackgroundTasksSheet: Bool
    let backgroundTasksInitialTab: McpSkillsSheet.Tab
    @Binding var activeGlobalPluginTarget: HomeBottomPluginTarget?
    @Binding var activeHomeSidecarLaunch: SidecarPanelLaunch?
    @Binding var rebindPluginSlotContext: ConversationListView.RebindPluginSlotContext?
    let hasBlockingModalPresented: () -> Bool
    let onStartPairing: (PairingInfo) -> Void
    let onOpenAddGatewayScannerOrManual: () -> Void
    let onOpenAddGatewayFlow: () -> Void
    let onPerformMarkAllUnreadAsRead: ([ConversationItem]) -> Void
    let onOpenConversationById: (String) -> Void

    func body(content: Content) -> some View {
        content
            .sheet(isPresented: $showManualInput) {
                ManualPairingSheet { info in
                    onStartPairing(info)
                }
            }
            .sheet(isPresented: $showQRScanner) {
                QRScannerView { info in
                    onStartPairing(info)
                }
            }
            .sheet(isPresented: $showAddHostOnboardingSheet, onDismiss: {
                guard let action = pendingAddHostSheetAction else { return }
                pendingAddHostSheetAction = nil
                switch action {
                case .scan:
                    onOpenAddGatewayScannerOrManual()
                case .manual:
                    showManualInput = true
                }
            }) {
                OnboardingGuideView(
                    mode: .addHost,
                    onScanTapped: {
                        pendingAddHostSheetAction = .scan
                        showAddHostOnboardingSheet = false
                    },
                    onManualInputTapped: {
                        pendingAddHostSheetAction = .manual
                        showAddHostOnboardingSheet = false
                    },
                    onDemoTapped: nil,
                    onDismiss: {
                        pendingAddHostSheetAction = nil
                        showAddHostOnboardingSheet = false
                    }
                )
                .presentationDetents([.large])
                .presentationDragIndicator(.visible)
                .presentationCornerRadius(26)
            }
            .sheet(isPresented: $showDemoDesktopSetupSheet) {
                DesktopGatewaySetupSheet(showAIPromptSection: true) {
                    showDemoDesktopSetupSheet = false
                    DispatchQueue.main.asyncAfter(deadline: .now() + 0.25) {
                        showQRScanner = true
                    }
                }
            }
            .alert(String(localized: "确定退出演示模式？"), isPresented: $showExitDemoAlert) {
                Button(String(localized: "取消"), role: .cancel) {}
                Button(String(localized: "退出演示"), role: .destructive) {
                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                    settings.unpair()
                    CacheManager.shared.clearCache()
                    DocumentCacheManager.shared.clearCache()
                    NotificationCenter.default.post(
                        name: .deviceTokenRevoked,
                        object: nil,
                        userInfo: ["epoch": GatewayRuntimeState.shared.epoch]
                    )
                }
            } message: {
                Text(String(localized: "将退出演示模式并回到欢迎页，演示数据会被清除。"))
            }
            .confirmationDialog(
                String(localized: "将 \(pendingMarkAllReadItems.count) 条未读会话全部标为已读？", locale: AppUILanguage.westernDigitLocale),
                isPresented: $showMarkAllReadConfirmation,
                titleVisibility: .visible
            ) {
                Button(
                    String(localized: "全部标为已读 (\(pendingMarkAllReadItems.count))", locale: AppUILanguage.westernDigitLocale)
                ) {
                    let itemsToRead = pendingMarkAllReadItems
                    pendingMarkAllReadItems = []
                    onPerformMarkAllUnreadAsRead(itemsToRead)
                }
                Button(String(localized: "取消"), role: .cancel) {
                    pendingMarkAllReadItems = []
                }
            } message: {
                Text(String(localized: "仅清理空闲未读提醒，不会影响待确认审批项。"))
            }
            .sheet(isPresented: $showSettings, onDismiss: {
                settingsInitialDestination = nil
                if !hasBlockingModalPresented() && navigationPath.isEmpty {
                    DiagnosticLogStore.shared.setCurrentScreen("ConversationList")
                }
                if pendingAddGatewayAfterSettings {
                    pendingAddGatewayAfterSettings = false
                    onOpenAddGatewayFlow()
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
                        Task { await viewModel.fetchConversations(isBackgroundPoll: false, bypassETag: true) }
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
                    settings.recordLastUsedQuickNewWorkspace(project)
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
                    initialTab: backgroundTasksInitialTab,
                    currentConversationId: navigationPath.last?.id,
                    onSelectConversation: onOpenConversationById,
                    onTasksChanged: { updated in
                        viewModel.updateGlobalBackgroundTasks(updated)
                    }
                )
                .presentationDetents([.large])
                .presentationDragIndicator(.visible)
            }
            .mgyPresentPluginBoard(item: $activeGlobalPluginTarget) { target in
                GlobalMcpAppSheet(target: target)
            }
            .mgyPresentPluginBoard(item: $activeHomeSidecarLaunch) { launch in
                SidecarBrowserSheet(launch: launch)
            }
            .sheet(item: $rebindPluginSlotContext) { ctx in
                NavigationStack {
                    HomeBottomPluginEntrypointPickerView(
                        slotTitle: ctx.isRightSlot ? String(localized: "右侧槽位") : String(localized: "左侧槽位"),
                        isRightSlot: ctx.isRightSlot
                    )
                    .toolbar {
                        ToolbarItem(placement: .topBarTrailing) {
                            Button(String(localized: "完成")) {
                                rebindPluginSlotContext = nil
                            }
                        }
                    }
                }
                .tint(.indigo)
                .presentationDetents([.large])
                .presentationDragIndicator(.visible)
            }
    }
}

struct HomeSecondarySheetsAndAlertsModifier: ViewModifier {
    let settings: AppSettings
    let viewModel: ConversationListViewModel
    let versionGuard: GatewayVersionGuard
    @Binding var unavailablePluginPrompt: ConversationListView.UnavailablePluginPrompt?
    @Binding var rebindPluginSlotContext: ConversationListView.RebindPluginSlotContext?
    @Binding var settingsInitialDestination: SettingsInitialDestination?
    @Binding var showSettings: Bool
    @Binding var showArchivedModalSheet: Bool
    @Binding var showDuoNotificationCenter: Bool
    let duoNotificationInitialFilter: DuoNotificationFilter
    let duoNotificationInitialHostGatewayId: String?
    let duoNotificationInitialHostLabel: String?
    let duoNotificationPresentationToken: UUID
    @Binding var showSyncWarningTroubleshootSheet: Bool
    @Binding var syncWarningTroubleshootError: String?
    @Binding var pendingOpenSettingsAfterSyncTroubleshoot: Bool
    @Binding var showRenameAlert: Bool
    @Binding var renameText: String
    let conversationToRename: ConversationItem?
    @Binding var showArchiveProjectAlert: Bool
    @Binding var pendingArchiveProjectId: String?
    @Binding var conversationToMoveProject: ConversationItem?
    @Binding var showGatewayRenameAlert: Bool
    @Binding var gatewayRenameText: String
    @Binding var gatewayToRename: GatewayProfile?
    @Binding var showGatewayRemoveAlert: Bool
    @Binding var gatewayToRemove: GatewayProfile?
    @Binding var showPairingConfirm: Bool
    @Binding var pendingPairing: PairingInfo?
    let pendingPairingConfirmText: String
    @Binding var pairingErrorMessage: String?
    @Binding var showQuickActionUnpairedAlert: Bool
    @Binding var showQRScanner: Bool
    @Binding var showManualInput: Bool
    let onOpenHomePanelTab: (McpSkillsSheet.Tab) -> Void
    let onOpenConversation: (ConversationItem) -> Void
    let onHandleDuoNotificationSelection: (DuoNotificationEntry) -> Void
    let onAllGatewaysCleared: () -> Void
    let onConfirmPendingPairing: () async -> Void

    func body(content: Content) -> some View {
        content
            .confirmationDialog(
                unavailablePluginPrompt.map { String(localized: "当前主机未启用「\($0.target.title)」") } ?? "",
                isPresented: Binding(
                    get: { unavailablePluginPrompt != nil },
                    set: { if !$0 { unavailablePluginPrompt = nil } }
                ),
                titleVisibility: .visible
            ) {
                if let prompt = unavailablePluginPrompt {
                    Button(String(localized: "更换此槽位插件")) {
                        let isRight = prompt.isRightSlot
                        unavailablePluginPrompt = nil
                        rebindPluginSlotContext = ConversationListView.RebindPluginSlotContext(isRightSlot: isRight)
                    }
                    Button(String(localized: "前往插件管理")) {
                        unavailablePluginPrompt = nil
                        onOpenHomePanelTab(.plugins)
                    }
                    if GatewayProfileStore.shared.hasMultipleGateways {
                        Button(String(localized: "切换主机")) {
                            unavailablePluginPrompt = nil
                            settingsInitialDestination = .pairedHosts
                            showSettings = true
                        }
                    }
                    Button(String(localized: "取消"), role: .cancel) {
                        unavailablePluginPrompt = nil
                    }
                }
            } message: {
                Text(String(localized: "你的底栏绑定配置已保留，切回已启用该插件的主机后将自动恢复；也可以现在更换此槽位插件。"))
            }
            .sheet(isPresented: $showArchivedModalSheet) {
                ArchivedConversationsModalSheet(
                    viewModel: viewModel,
                    onOpenConversation: { item in
                        showArchivedModalSheet = false
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.12) {
                            onOpenConversation(item)
                        }
                    }
                )
                .presentationDetents([.large])
                .presentationDragIndicator(.visible)
            }
            .sheet(isPresented: $showDuoNotificationCenter) {
                DuoNotificationCenterSheet(
                    store: DuoNotificationStore.shared,
                    viewModel: viewModel,
                    initialFilter: duoNotificationInitialFilter,
                    initialHostGatewayId: duoNotificationInitialHostGatewayId,
                    initialHostLabel: duoNotificationInitialHostLabel,
                    presentationToken: duoNotificationPresentationToken,
                    onOpenItem: { notifItem in
                        showDuoNotificationCenter = false
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.16) {
                            onHandleDuoNotificationSelection(notifItem)
                        }
                    },
                    onOpenNotificationSettings: {
                        settingsInitialDestination = .notificationAlerts
                        showSettings = true
                    }
                )
                .presentationDetents([.medium, .large])
                .presentationDragIndicator(.visible)
            }
            .sheet(isPresented: $showSyncWarningTroubleshootSheet, onDismiss: {
                syncWarningTroubleshootError = nil
                if pendingOpenSettingsAfterSyncTroubleshoot {
                    pendingOpenSettingsAfterSyncTroubleshoot = false
                    showSettings = true
                }
            }) {
                let resolvedRawErr = syncWarningTroubleshootError ?? viewModel.syncWarningRawError ?? ""
                if !resolvedRawErr.isEmpty {
                    ErrorTroubleshootSheet(
                        rawError: resolvedRawErr,
                        onRetry: {
                            Task { await viewModel.retrySync() }
                        },
                        onOpenSettings: {
                            pendingOpenSettingsAfterSyncTroubleshoot = true
                        }
                    )
                    .presentationDetents([.medium, .large])
                    .presentationDragIndicator(.visible)
                }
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
                                onAllGatewaysCleared()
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
                    Task { await onConfirmPendingPairing() }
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
}

struct HomeLifecycleModifier: ViewModifier {
    @Environment(\.scenePhase) private var scenePhase
    let settings: AppSettings
    let viewModel: ConversationListViewModel
    let navigationPath: [ConversationItem]
    let hasBlockingModalPresented: Bool
    let onAppearAction: () -> Void
    let onNavigationPathChange: ([ConversationItem], [ConversationItem]) -> Void
    let onConversationsCountChange: (Int) -> Void
    let onBlockingModalChange: (Bool, Bool) -> Void
    let onDisappearAction: () -> Void
    let onScenePhaseChange: (ScenePhase) -> Void
    let onTokenRevoked: (Notification) -> Void
    let onDidSwitchGatewayProfile: () -> Void
    let onConversationDraftChanged: () -> Void
    let onConversationDraftDeleted: (Notification) -> Void
    let onOpenNotificationRoute: (Notification) -> Void
    let onOpenConversationById: (String) -> Void
    let onStartNewSessionForWorkspace: (Notification) -> Void

    func body(content: Content) -> some View {
        content
            .onAppear {
                onAppearAction()
            }
            .onChange(of: navigationPath) { oldPath, newPath in
                onNavigationPathChange(oldPath, newPath)
            }
            .onChange(of: viewModel.conversations.count) { _, newCount in
                onConversationsCountChange(newCount)
            }
            .onChange(of: hasBlockingModalPresented) { oldBlocked, isBlocked in
                onBlockingModalChange(oldBlocked, isBlocked)
            }
            .onDisappear {
                onDisappearAction()
            }
            .onChange(of: scenePhase) { _, newPhase in
                onScenePhaseChange(newPhase)
            }
            .onReceive(NotificationCenter.default.publisher(for: .deviceTokenRevoked)) { notif in
                onTokenRevoked(notif)
            }
            .onReceive(NotificationCenter.default.publisher(for: .didSwitchGatewayProfile)) { _ in
                onDidSwitchGatewayProfile()
            }
            .onReceive(NotificationCenter.default.publisher(for: .conversationDraftChanged)) { _ in
                onConversationDraftChanged()
            }
            .onReceive(NotificationCenter.default.publisher(for: .conversationDraftDeleted)) { notif in
                onConversationDraftDeleted(notif)
            }
            .onReceive(NotificationCenter.default.publisher(for: .openNotificationRoute)) { notif in
                onOpenNotificationRoute(notif)
            }
            .onReceive(NotificationCenter.default.publisher(for: .openConversationFromTaskCenter)) { notif in
                if let targetId = notif.object as? String {
                    onOpenConversationById(targetId)
                }
            }
            .onReceive(NotificationCenter.default.publisher(for: .openConversationById)) { notif in
                if let targetId = notif.object as? String, !targetId.isEmpty {
                    onOpenConversationById(targetId)
                }
            }
            .onReceive(NotificationCenter.default.publisher(for: .startNewSessionForWorkspace)) { notif in
                onStartNewSessionForWorkspace(notif)
            }
    }
}

struct HomeShareAndRoutingModifier: ViewModifier {
    let onRequestAddGatewayFromSettings: () -> Void
    let onStartAutomationPromptSession: () -> Void
    let onGatewaySelfUpdateReconnected: () -> Void
    let onStartGatewayUpgradeAgentSession: (Notification) -> Void
    let onOpenAccountQuotaSheet: (Notification) -> Void
    let onOpenArchivedConversationsFromSettings: () -> Void
    let onProjectArchiveStateChanged: () -> Void
    let onOpenURL: (URL) -> Void

    func body(content: Content) -> some View {
        content
            .onReceive(NotificationCenter.default.publisher(for: .requestAddGatewayFromSettings)) { _ in
                onRequestAddGatewayFromSettings()
            }
            .onReceive(NotificationCenter.default.publisher(for: .startAutomationPromptSession)) { _ in
                onStartAutomationPromptSession()
            }
            .onReceive(NotificationCenter.default.publisher(for: .gatewaySelfUpdateReconnected)) { _ in
                onGatewaySelfUpdateReconnected()
            }
            .onReceive(NotificationCenter.default.publisher(for: .startGatewayUpgradeAgentSession)) { notif in
                onStartGatewayUpgradeAgentSession(notif)
            }
            .onReceive(NotificationCenter.default.publisher(for: .openAccountQuotaSheet)) { notif in
                onOpenAccountQuotaSheet(notif)
            }
            .onReceive(NotificationCenter.default.publisher(for: .openArchivedConversationsFromSettings)) { _ in
                onOpenArchivedConversationsFromSettings()
            }
            .onReceive(NotificationCenter.default.publisher(for: .projectArchiveStateChanged)) { _ in
                onProjectArchiveStateChanged()
            }
            .onOpenURL { url in
                onOpenURL(url)
            }
    }
}

struct HomeStateObserversModifier: ViewModifier {
    @Environment(\.scenePhase) private var scenePhase
    let settings: AppSettings
    let viewModel: ConversationListViewModel
    @Bindable var shareInbox: ShareInbox
    let usesSplitLayout: Bool
    let isCompactSearchPresented: Bool
    let isSplitSearchFocused: Bool
    @Binding var navigationPath: [ConversationItem]
    @Binding var pendingShareItem: ConversationItem?
    let onConversationListOrderChange: () -> Void
    let onGroupByWorkspaceChange: (Bool) -> Void
    let onUsesSplitLayoutChange: (Bool) -> Void
    let onFloatingQuickNewChatChange: (Bool) -> Void
    let onCompactSearchPresentedChange: (Bool) -> Void
    let onSplitSearchFocusedChange: (Bool) -> Void
    let onHomeBottomCenterChange: (HomeBottomCenterItem) -> Void
    let onScenePhaseChange: (ScenePhase) -> Void
    let onShowHomeStatusFilterBarChange: (Bool) -> Void
    let onSelectedQuotaBucketChange: () -> Void
    let onSyncRetryFailureFeedbackChange: (ConversationListViewModel.SyncRetryFailureFeedback?) -> Void

    func body(content: Content) -> some View {
        content
            .onChange(of: settings.conversationListOrder) { _, _ in
                onConversationListOrderChange()
            }
            .onChange(of: settings.groupConversationsByWorkspace) { _, newValue in
                onGroupByWorkspaceChange(newValue)
            }
            .onChange(of: usesSplitLayout) { _, isSplit in
                onUsesSplitLayoutChange(isSplit)
            }
            .onChange(of: settings.showFloatingQuickNewChatButton) { _, isEnabled in
                onFloatingQuickNewChatChange(isEnabled)
            }
            .onChange(of: isCompactSearchPresented) { _, presented in
                onCompactSearchPresentedChange(presented)
            }
            .onChange(of: isSplitSearchFocused) { _, focused in
                onSplitSearchFocusedChange(focused)
            }
            .onChange(of: settings.homeBottomCenter) { _, newCenter in
                onHomeBottomCenterChange(newCenter)
            }
            .onChange(of: scenePhase) { _, phase in
                onScenePhaseChange(phase)
            }
            .onChange(of: settings.showHomeStatusFilterBar) { _, newValue in
                onShowHomeStatusFilterBarChange(newValue)
            }
            .onChange(of: settings.selectedQuotaBucket) { _, _ in
                onSelectedQuotaBucketChange()
            }
            .onChange(of: viewModel.syncRetryFailureFeedback) { _, feedback in
                onSyncRetryFailureFeedbackChange(feedback)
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
}
