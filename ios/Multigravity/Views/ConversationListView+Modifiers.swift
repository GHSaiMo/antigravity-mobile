import AVFoundation
import Observation
import QuartzCore
import SwiftUI


extension ConversationListView {
    func applySheetAndAlertModifiers<Content: View>(_ content: Content) -> some View {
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
        .sheet(isPresented: $showAddHostOnboardingSheet, onDismiss: {
            guard let action = pendingAddHostSheetAction else { return }
            pendingAddHostSheetAction = nil
            switch action {
            case .scan:
                openAddGatewayScannerOrManual()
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
                performMarkAllUnreadAsRead(itemsToRead)
            }
            Button(String(localized: "取消"), role: .cancel) {
                pendingMarkAllReadItems = []
            }
        } message: {
            Text(String(localized: "仅清理空闲未读提醒，不会影响待确认审批项。"))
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
                    rebindPluginSlotContext = RebindPluginSlotContext(isRightSlot: isRight)
                }
                Button(String(localized: "前往插件管理")) {
                    unavailablePluginPrompt = nil
                    openHomePanelTab(.plugins)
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
                        openConversation(item)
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
                        handleDuoNotificationSelection(notifItem)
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
    func applyLifecycleAndRoutingModifiers<Content: View>(_ content: Content) -> some View {
        applyHomeStateObserverModifiers(
            applyShareAndRoutingModifiers(applyLifecycleModifiers(content))
        )
    }

    @ViewBuilder
    func applyLifecycleModifiers<Content: View>(_ content: Content) -> some View {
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
            let project = cachedProjects.first(where: { !$0.isPureChat && !$0.archived && ($0.name == wsName || $0.displayName == wsName) }) ?? ProjectItem.pureChat
            settings.recordLastUsedQuickNewWorkspace(project)
            let session = CacheManager.shared.createLocalDraftSession(project: project)
            navigationPath = [session.toConversationItem()]
        }
    }

    @ViewBuilder
    func applyShareAndRoutingModifiers<Content: View>(_ content: Content) -> some View {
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
    }

    @ViewBuilder
    func applyHomeStateObserverModifiers<Content: View>(_ content: Content) -> some View {
        content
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
        }
        .onChange(of: settings.showFloatingQuickNewChatButton) { _, isEnabled in
            if !isEnabled && quickNewChatPickerState.isPresented {
                quickNewChatPickerState.dismiss()
            }
        }
        .onChange(of: isCompactSearchPresented) { _, presented in
            if presented && quickNewChatPickerState.isPresented {
                quickNewChatPickerState.dismiss()
            }
        }
        .onChange(of: isSplitSearchFocused) { _, focused in
            if focused && quickNewChatPickerState.isPresented {
                quickNewChatPickerState.dismiss()
            }
        }
        .onChange(of: settings.homeBottomCenter) { _, newCenter in
            if quickNewChatPickerState.isPresented {
                quickNewChatPickerState.dismiss()
            }
            if newCenter == .searchBar && isCompactSearchPresented {
                isCompactSearchPresented = false
            }
        }
        .onChange(of: scenePhase) { _, phase in
            if phase != .active && quickNewChatPickerState.isPresented {
                quickNewChatPickerState.dismiss()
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
        .onChange(of: viewModel.syncRetryFailureFeedback) { _, feedback in
            guard let feedback else { return }
            UINotificationFeedbackGenerator().notificationOccurred(.error)
            showCopyToast(
                String(localized: "刷新失败：\(feedback.detail)"),
                isWarning: true,
                durationNs: 2_600_000_000
            )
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
