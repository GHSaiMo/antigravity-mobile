import AVFoundation
import Observation
import QuartzCore
import SwiftUI


extension ConversationListView {
    @ViewBuilder
    func reorderableConversationCard(
        _ item: ConversationItem,
        isFirstPeekCard: Bool,
        isInWorkspaceFolder: Bool,
        hasDraft: Bool,
        peerIndex: Int,
        peerCount: Int
    ) -> some View {
        let canManualMove = !item.isSideQuestion && !item.isDraft && viewModel.canReorderConversation(item) && peerCount >= 2
        let card = conversationCard(for: item, isInWorkspaceFolder: isInWorkspaceFolder, precomputedHasDraft: hasDraft)
            .modifier(FirstCardPeekOffsetModifier(state: firstCardPeekState, isEnabled: isFirstPeekCard))
            .contentShape(Rectangle())
            .contentShape(.contextMenuPreview, RoundedRectangle(cornerRadius: 14, style: .continuous))
            .onTapGesture {
                branchSwipeCoordinator.closeAll()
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
                onToggleUnread: (!item.isDraft && !item.isSideQuestion && !item.isArchived && !item.status.needsAction && !item.status.isError && !item.isWorking) ? {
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
                    let impact = viewModel.deleteCascadeImpact(for: item)
                    presentRowConfirmation(
                        .delete(item, sideBranchCount: impact.totalCount, runningSideBranchCount: impact.runningCount)
                    )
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

    var hasBlockingModalPresented: Bool {
        showSettings
            || showAccountQuota
            || showBackgroundTasksSheet
            || showDuoNotificationCenter
            || showSyncWarningTroubleshootSheet
            || showNewConversation
            || showQRScanner
            || showManualInput
            || showAddHostOnboardingSheet
            || showDemoDesktopSetupSheet
            || shareInbox.showSheet
            || showEasterEgg
    }

    static func activeRootViewController() -> UIViewController? {
        UIApplication.shared.connectedScenes
            .compactMap { $0 as? UIWindowScene }
            .first(where: { $0.activationState == .foregroundActive })?
            .windows.first(where: \.isKeyWindow)?.rootViewController
        ?? UIApplication.shared.connectedScenes
            .compactMap { $0 as? UIWindowScene }
            .flatMap(\.windows)
            .first(where: \.isKeyWindow)?.rootViewController
    }

    static func activePresentedViewController() -> UIViewController? {
        guard let presented = activeRootViewController()?.presentedViewController,
              !presented.isBeingDismissed else { return nil }
        return presented
    }

    static func dismissRemainingPresentedViewControllerIfNeeded(matching target: UIViewController) {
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
    func dismissAllModals(
        excludingQuota: Bool = false,
        excludingNewConversation: Bool = false,
        excludingNotificationCenter: Bool = false
    ) -> Bool {
        var hadModal = false
        if showSettings { showSettings = false; hadModal = true }
        if !excludingQuota && showAccountQuota { showAccountQuota = false; hadModal = true }
        if showBackgroundTasksSheet { showBackgroundTasksSheet = false; hadModal = true }
        if !excludingNotificationCenter && showDuoNotificationCenter { showDuoNotificationCenter = false; hadModal = true }
        if showSyncWarningTroubleshootSheet {
            pendingOpenSettingsAfterSyncTroubleshoot = false
            syncWarningTroubleshootError = nil
            showSyncWarningTroubleshootSheet = false
            hadModal = true
        }
        if !excludingNewConversation && showNewConversation {
            pendingCreatedConversation = nil
            showNewConversation = false
            hadModal = true
        }
        if showQRScanner { showQRScanner = false; hadModal = true }
        if showManualInput { showManualInput = false; hadModal = true }
        if showAddHostOnboardingSheet {
            pendingAddHostSheetAction = nil
            showAddHostOnboardingSheet = false
            hadModal = true
        }
        if showDemoDesktopSetupSheet { showDemoDesktopSetupSheet = false; hadModal = true }
        showExitDemoAlert = false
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
        if quickNewChatPickerState.isPresented { quickNewChatPickerState.dismiss() }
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

    func switchGatewayIfNeeded(gatewayId: String?, fallbackCascadeId: String? = nil) {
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

    func handleNotificationRoute(_ route: PushNotificationManager.NotificationRoute) {
        PushNotificationManager.shared.clearPendingRouteIfMatching(route)
        switch route {
        case .cascade(let targetId, let gatewayId):
            switchGatewayIfNeeded(gatewayId: gatewayId, fallbackCascadeId: targetId)
            openConversationById(targetId)
        case .quota(let gatewayId):
            switchGatewayIfNeeded(gatewayId: gatewayId)
            openAccountQuotaSheet()
        case .notificationCenter:
            openDuoNotificationCenter(filter: .all)
        case .deepLink(let url):
            handleDeepLink(url)
        }
    }

    func openDuoNotificationCenter(
        filter: DuoNotificationFilter = .all,
        hostGatewayId: String? = nil
    ) {
        guard settings.isPaired else { return }
        dismissHomeDiscoveryTooltips()
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        let cleanGw = ControlDeepLinkPolicy.normalizeGatewayId(hostGatewayId)
        duoNotificationInitialFilter = filter
        duoNotificationInitialHostGatewayId = cleanGw
        duoNotificationInitialHostLabel = cleanGw.flatMap {
            GatewayProfileStore.shared.profile(matchingGatewayId: $0)?.resolvedDisplayName
        }
        duoNotificationPresentationToken = UUID()
        DuoNotificationStore.shared.reconcileConversations(viewModel.conversations)
        DuoNotificationStore.shared.syncDeliveredSystemNotifications()
        if showDuoNotificationCenter {
            return
        }
        let hadOtherModal = dismissAllModals(excludingNotificationCenter: true)
        if hadOtherModal {
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.32) {
                guard settings.isPaired else { return }
                showDuoNotificationCenter = true
            }
        } else {
            showDuoNotificationCenter = true
        }
    }

    func handleDuoNotificationSelection(_ item: DuoNotificationEntry) {
        if item.category == .quota {
            switchGatewayIfNeeded(gatewayId: item.gatewayId)
            openAccountQuotaSheet()
            return
        }
        guard let cid = item.cascadeId, !cid.isEmpty else { return }
        switchGatewayIfNeeded(gatewayId: item.gatewayId, fallbackCascadeId: cid)
        openConversationById(cid)
    }

    func openAccountQuotaSheet(initialTab: Int = 0) {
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

    func resolveParentConversationItem(for item: ConversationItem) -> ConversationItem? {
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

    func openConversation(_ item: ConversationItem, includeSideQuestionParent: Bool = false) {
        let openedConversationId = item.id
        DispatchQueue.main.async {
            if AppSettings.shared.isPaired {
                DuoNotificationStore.shared.markCascadeRead(openedConversationId)
            }
        }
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
            DiagnosticLogStore.shared.record(
                tag: "Nav",
                message: "push chat depth=\(navigationPath.count)->2 split=false sideQuestion=true"
            )
            navigationPath = [parentItem, item]
        } else {
            if navigationPath.last?.id == item.id {
                return
            }
            DiagnosticLogStore.shared.record(
                tag: "Nav",
                message: "push chat depth=\(navigationPath.count)->\(navigationPath.count + 1) split=false"
            )
            navigationPath.append(item)
        }
    }

    func popTopConversationSafely() {
        guard !navigationPath.isEmpty else { return }
        NavigationPopWorkaround.performPop(usesSplitLayout: usesSplitLayout) {
            navigationPath.removeLast()
        }
    }

    func clearNavigationPathSafely() {
        guard !navigationPath.isEmpty else { return }
        NavigationPopWorkaround.performPop(
            usesSplitLayout: usesSplitLayout,
            animateVisualFallback: false
        ) {
            navigationPath = []
        }
    }

    func handleDidSwitchGatewayProfile() {
        pendingControlDeepLinkTask?.cancel()
        pendingControlDeepLinkTask = nil
        dismissAllModals()
        conversationDragState.reset()
        if !navigationPath.isEmpty { suppressNextReturnedHighlight = true }
        lastReturnedConversationID = nil
        clearNavigationPathSafely()
        chatSessionStore.clearAll()
        AIAssistManager.shared.resetForGatewaySwitch()
        PluginUIEntrypointStore.shared.resetForGatewaySwitch()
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
            async let pluginEntrypoints: Void = PluginUIEntrypointStore.shared.forceRefresh()
            async let aiAssist: Void = AIAssistManager.shared.fetchStatus()
            async let drafts: Void = RoamingDraftSyncManager.shared.pullIncrementalIfPaired(force: true)
            _ = await (projects, workflows, launchpad, mcp, pluginEntrypoints, aiAssist, drafts)
            guard !Task.isCancelled,
                  GatewayRuntimeState.shared.epoch == switchEpoch,
                  GatewayProfileStore.shared.activeProfileId == switchProfileId else {
                return
            }
            versionGuard.checkIfNeeded(force: true, allowAlert: true)
        }
    }

    func openConversationById(_ targetId: String) {
        let trimmedId = targetId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmedId.isEmpty, settings.isPaired else { return }
        PushNotificationManager.shared.clearPendingRouteIfMatching(.cascade(cascadeId: trimmedId))
        dismissAllModals()

        if usesDesktopWorkbench {
            desktopWorkbenchTargetCascadeID = trimmedId
            return
        }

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


    func toggleWorkspaceFilter(for item: ConversationItem) {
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

    func selectConversationSortOrder(_ order: AppSettings.ConversationSortOrder) {
        dismissHomeDiscoveryTooltips()
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        guard settings.conversationSortOrder != order else { return }
        withAnimation(.snappy(duration: 0.26, extraBounce: 0)) {
            settings.conversationSortOrder = order
        }
        viewModel.handleLocalOrderModeChanged()
    }

    func dismissHomeDiscoveryTooltips() {
        if let task = homeTipTask {
            task.cancel()
            homeTipTask = nil
        }
        guard showWorkspaceFilterTip else { return }
        withAnimation(.easeOut(duration: 0.18)) {
            showWorkspaceFilterTip = false
        }
    }

    func scheduleHomeDiscoveryTooltipIfNeeded() {
        guard settings.isPaired,
              !settings.isDemoMode,
              settings.cardIconWorkspaceFilterEnabled,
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

    func selectWorkspaceFilter(_ filter: ConversationListViewModel.WorkspaceFilter) {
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

    func clearWorkspaceFilter() {
        guard viewModel.selectedWorkspaceFilter != nil else { return }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        withAnimation(.spring(response: 0.34, dampingFraction: 0.86)) {
            viewModel.selectedWorkspaceFilter = nil
        }
    }

    func startNewConversation(in section: ConversationListViewModel.WorkspaceSection) {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        viewModel.expandFolderIfCollapsed(section.id)
        if section.isPureChat {
            settings.recordLastUsedQuickNewWorkspace(.pureChat)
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
            settings.recordLastUsedQuickNewWorkspace(project)
            let session = CacheManager.shared.createLocalDraftSession(project: project)
            openConversation(session.toConversationItem())
        } else {
            showNewConversation = true
        }
    }

    func availableQuickNewChatProjects() -> [ProjectItem] {
        var result: [ProjectItem] = []
        var seenKeys = Set<String>()

        func appendIfUnique(_ project: ProjectItem) {
            guard !project.isPureChat && !project.isCloud && !project.archived else { return }
            let uriKey = project.uri.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            let idKey = (project.rawId ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            let nameKey = project.name.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            let dedupKey = !uriKey.isEmpty ? "uri:\(uriKey)" : (!idKey.isEmpty ? "id:\(idKey)" : "name:\(nameKey)")
            guard !dedupKey.isEmpty, seenKeys.insert(dedupKey).inserted else { return }
            result.append(project)
        }

        for cached in ProjectCacheManager.shared.loadProjects() {
            appendIfUnique(cached)
        }

        for item in viewModel.conversations {
            if let draftProj = item.draftProject, !draftProj.isPureChat {
                appendIfUnique(draftProj)
                continue
            }
            guard !item.isPureChat else { continue }
            let uri = item.workspaceURI?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            let pid = item.projectID?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            let hasURI = !uri.isEmpty
            let hasPID = !pid.isEmpty && pid != "outside-of-project"
            guard hasURI || hasPID else { continue }
            let synth = ProjectItem(
                rawId: hasPID ? pid : nil,
                name: item.workspaceName,
                uri: uri,
                path: hasURI ? (URL(string: uri)?.path(percentEncoded: false) ?? "") : "",
                isWorkspace: hasURI,
                isVirtual: !hasURI && hasPID
            )
            appendIfUnique(synth)
        }
        return result
    }

    func openQuickNewConversation(
        for project: ProjectItem,
        replaceStack: Bool = false,
        launchAction: HomeScreenQuickAction.ChatLaunchAction? = nil
    ) {
        dismissHomeDiscoveryTooltips()
        settings.recordLastUsedQuickNewWorkspace(project)
        let session = CacheManager.shared.createLocalDraftSession(project: project)
        let newItem = session.toConversationItem()
        if let launchAction {
            pendingChatLaunchActions[newItem.id] = launchAction
        }
        if replaceStack {
            navigationPath = [newItem]
        } else {
            openConversation(newItem)
        }
    }

    func handleFloatingQuickNewChatTapped() {
        dismissHomeDiscoveryTooltips()
        let projects = availableQuickNewChatProjects()
        guard let target = settings.resolveQuickNewChatProject(from: projects) else {
            showNewConversation = true
            return
        }
        openQuickNewConversation(for: target)
    }

    func buildQuickNewChatPickerOptions() -> [QuickNewChatPickerOption] {
        let projects = availableQuickNewChatProjects()
        let resolvedDefault = settings.resolveQuickNewChatProject(from: projects)
        let defaultWorkspaceID: String? = {
            guard let resolvedDefault, !resolvedDefault.isPureChat else { return nil }
            return resolvedDefault.id
        }()

        var orderedProjects: [ProjectItem] = []
        var usedIDs = Set<String>()

        func appendCandidate(_ project: ProjectItem) {
            guard !project.isPureChat && !project.isCloud else { return }
            guard usedIDs.insert(project.id).inserted else { return }
            orderedProjects.append(project)
        }

        if let resolvedDefault, !resolvedDefault.isPureChat {
            appendCandidate(resolvedDefault)
        }

        // 优先纳入首页工作区分组靠前（置顶/最近活跃）的项目，最多保留 5 个保持单手选单紧凑易滑。
        let sections = viewModel.makeWorkspaceSections(from: viewModel.visibleConversations)
        for section in sections where !section.isPureChat && section.supportsProjectActions {
            let sectionURI = section.workspaceURI?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            let sectionPID = section.projectID?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            if let matched = projects.first(where: { proj in
                (!sectionPID.isEmpty && proj.rawId == sectionPID)
                    || (!sectionURI.isEmpty && proj.uri == sectionURI)
                    || proj.name == section.workspaceName
                    || proj.displayName == section.workspaceName
            }) {
                appendCandidate(matched)
            }
            if orderedProjects.count >= 5 { break }
        }

        if orderedProjects.count < 5 {
            for proj in projects {
                appendCandidate(proj)
                if orderedProjects.count >= 5 { break }
            }
        }

        var options: [QuickNewChatPickerOption] = orderedProjects.enumerated().map { idx, proj in
            let isDefault = (defaultWorkspaceID == proj.id)
                && (settings.quickNewChatTargetMode == .workspace || settings.quickNewChatTargetMode == .lastUsed)
            return QuickNewChatPickerOption(
                id: "ws:\(proj.id)",
                title: proj.displayName,
                subtitle: isDefault ? String(localized: "默认") : nil,
                iconName: "folder.fill",
                accentColor: isDefault ? .indigo : (idx == 0 ? .blue : .teal),
                isDefault: isDefault,
                isGroupStart: false,
                action: .project(proj)
            )
        }

        let isPureChatDefault: Bool = {
            if settings.quickNewChatTargetMode == .pureChat { return true }
            if settings.quickNewChatTargetMode == .lastUsed,
               let resolvedDefault,
               resolvedDefault.isPureChat {
                return true
            }
            return false
        }()

        let hasWorkspaceGroup = !options.isEmpty
        options.append(
            QuickNewChatPickerOption(
                id: "action:pure-chat",
                title: String(localized: "独立对话"),
                subtitle: isPureChatDefault ? String(localized: "默认") : nil,
                iconName: "bubble.left.and.bubble.right.fill",
                accentColor: .indigo,
                isDefault: isPureChatDefault,
                isGroupStart: hasWorkspaceGroup,
                action: .pureChat
            )
        )
        options.append(
            QuickNewChatPickerOption(
                id: "action:all-workspaces",
                title: String(localized: "全部工作区…"),
                subtitle: nil,
                iconName: "square.grid.2x2",
                accentColor: .secondary,
                isDefault: false,
                isGroupStart: false,
                action: .openAllPicker
            )
        )
        return options
    }

    func handleQuickNewChatPickerSelect(_ option: QuickNewChatPickerOption) {
        switch option.action {
        case .project(let project):
            openQuickNewConversation(for: project)
        case .pureChat:
            openQuickNewConversation(for: .pureChat)
        case .openAllPicker:
            showNewConversation = true
        }
    }

    func startNewConversationInSameWorkspace(as item: ConversationItem, activeProject: ProjectItem? = nil) {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        if let activeProject {
            openQuickNewConversation(for: activeProject, replaceStack: true)
            return
        }
        if item.isCloud {
            openQuickNewConversation(for: .cloudChat(), replaceStack: true)
            return
        }
        if item.isPureChat {
            openQuickNewConversation(for: .pureChat, replaceStack: true)
            return
        }
        if let draftProj = item.draftProject {
            openQuickNewConversation(for: draftProj, replaceStack: true)
            return
        }
        let projects = availableQuickNewChatProjects()
        let itemURI = item.workspaceURI?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let itemPID = item.projectID?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let hasURI = !itemURI.isEmpty
        let hasPID = !itemPID.isEmpty && itemPID != "outside-of-project"

        if hasPID, let matchedByPID = projects.first(where: { $0.rawId == itemPID }) {
            openQuickNewConversation(for: matchedByPID, replaceStack: true)
            return
        }
        if hasURI, let matchedByURI = projects.first(where: { $0.uri == itemURI }) {
            openQuickNewConversation(for: matchedByURI, replaceStack: true)
            return
        }

        if hasURI || hasPID {
            let synth = ProjectItem(
                rawId: hasPID ? itemPID : nil,
                name: item.workspaceName,
                uri: itemURI,
                path: hasURI ? (URL(string: itemURI)?.path(percentEncoded: false) ?? "") : "",
                isWorkspace: hasURI,
                isVirtual: !hasURI && hasPID
            )
            openQuickNewConversation(for: synth, replaceStack: true)
            return
        }

        let nameMatches = projects.filter { proj in
            proj.name == item.workspaceName || proj.displayName == item.workspaceName
        }
        if nameMatches.count == 1, let matchedByName = nameMatches.first {
            openQuickNewConversation(for: matchedByName, replaceStack: true)
            return
        }

        showNewConversation = true
    }

    func handleDirectPureChatLongPress() {
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        settings.recordLastUsedQuickNewWorkspace(.pureChat)
        let session = CacheManager.shared.createLocalDraftSession(project: .pureChat)
        openConversation(session.toConversationItem())
    }

    func handleNewConversationTapped() {
        guard let filter = viewModel.selectedWorkspaceFilter else {
            showNewConversation = true
            return
        }
        switch filter {
        case .chat:
            settings.recordLastUsedQuickNewWorkspace(.pureChat)
            let session = CacheManager.shared.createLocalDraftSession(project: .pureChat)
            openConversation(session.toConversationItem())
        case .workspace(let wsName):
            let cachedProjects = ProjectCacheManager.shared.loadProjects()
            if let matched = cachedProjects.first(where: { !$0.isPureChat && !$0.archived && ($0.name == wsName || $0.displayName == wsName) }) {
                settings.recordLastUsedQuickNewWorkspace(matched)
                let session = CacheManager.shared.createLocalDraftSession(project: matched)
                openConversation(session.toConversationItem())
            } else if let draftProj = viewModel.workspaceFilteredConversations.compactMap(\.draftProject).first(where: { !$0.isPureChat }) {
                settings.recordLastUsedQuickNewWorkspace(draftProj)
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
                settings.recordLastUsedQuickNewWorkspace(synthProject)
                let session = CacheManager.shared.createLocalDraftSession(project: synthProject)
                openConversation(session.toConversationItem())
            } else {
                showNewConversation = true
            }
        case .archived, .starred:
            showNewConversation = true
        }
    }


    var isShortcutBlockedByModal: Bool {
        if hasBlockingModalPresented { return true }
        if let presented = Self.activePresentedViewController(), !(presented is UISearchController) {
            return true
        }
        return false
    }

    func dismissHomeOverlaysForShortcut() {
        dismissHomeDiscoveryTooltips()
        if gatewayPickerState.isPresented {
            gatewayPickerState.dismiss()
        }
        if quickNewChatPickerState.isPresented {
            quickNewChatPickerState.dismiss()
        }
        if workspaceDrawer.isPresented {
            workspaceDrawer.close(animated: false)
        }
    }

    func toggleSidebar() {
        guard usesSplitLayout else { return }
        dismissHomeOverlaysForShortcut()
        let willShow = !showSidebar
        if !willShow {
            pendingSplitSearchFocus = false
            splitSearchFocusTask?.cancel()
            splitSearchFocusTask = nil
            isSplitSearchFocused = false
            if viewModel.searchQuery.isEmpty {
                isCompactSearchPresented = false
            }
        }
        withAnimation(.easeInOut(duration: 0.25)) {
            showSidebar = willShow
        }
    }

    func dismissSplitCompactSearch() {
        splitSearchFocusTask?.cancel()
        splitSearchFocusTask = nil
        pendingSplitSearchFocus = false
        isSplitSearchFocused = false
        if !viewModel.searchQuery.isEmpty {
            viewModel.searchQuery = ""
        }
        isCompactSearchPresented = false
    }

    func handleOpenSettingsShortcut() {
        guard !isShortcutBlockedByModal else { return }
        dismissHomeOverlaysForShortcut()
        showSettings = true
    }

    func handleNewConversationShortcut() {
        guard !isShortcutBlockedByModal else { return }
        dismissHomeOverlaysForShortcut()
        handleNewConversationTapped()
    }

    func handleFocusSearchShortcut() {
        guard !isShortcutBlockedByModal else { return }
        dismissHomeOverlaysForShortcut()
        if usesSplitLayout {
            let needsCompactPresent = showsSplitCustomNewChatBottomBar
            if showSidebar {
                if needsCompactPresent {
                    pendingSplitSearchFocus = true
                    isCompactSearchPresented = true
                } else {
                    pendingSplitSearchFocus = false
                    splitSearchFocusTask?.cancel()
                    splitSearchFocusTask = nil
                    isSplitSearchFocused = true
                }
            } else {
                pendingSplitSearchFocus = true
                if needsCompactPresent {
                    isCompactSearchPresented = true
                }
                withAnimation(.easeInOut(duration: 0.25)) {
                    showSidebar = true
                }
            }
        } else if navigationPath.isEmpty && settings.homeBottomHasAnySearch {
            isCompactSearchPresented = true
        }
    }

    func handleSplitSearchFieldAppeared() {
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

    func handleListAppear() {
        viewModel.reloadFromCache()
        Task { await PluginUIEntrypointStore.shared.refreshIfNeeded() }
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
            DuoNotificationStore.shared.reconcileConversations(viewModel.conversations)
            DuoNotificationStore.shared.syncDeliveredSystemNotifications()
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

    func handleAppDidBecomeActive() {
        ActivityManager.shared.reconcileActiveActivities()
        handleShareExtensionHandoff()
        if AppSettings.shared.isPaired {
            DuoNotificationStore.shared.reconcileConversations(viewModel.conversations)
            DuoNotificationStore.shared.syncDeliveredSystemNotifications()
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

    func handleAllGatewaysCleared() {
        pendingControlDeepLinkTask?.cancel()
        pendingControlDeepLinkTask = nil
        isPairingInProgress = false
        navTitleState.isCollapsed = false
        navTitleState.isPressed = false
        workbenchChromePinState.reset()
        viewModel.stopAutoRefresh()
        viewModel.conversations.removeAll()
        DuoNotificationStore.shared.clearAllForUnpair()
        viewModel.clearWorkspaceFolderPreferencesInMemory()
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

    func handleTokenRevoked(_ notification: Notification) {
        if let notifEpoch = notification.userInfo?["epoch"] as? UInt64,
           notifEpoch != GatewayRuntimeState.shared.epoch {
            return
        }
        let hasRemaining = settings.unpairActiveProfile()
        if !hasRemaining {
            handleAllGatewaysCleared()
        }
    }
    
    func openAddGatewayFlow() {
        pendingAddHostSheetAction = nil
        showAddHostOnboardingSheet = true
    }

    func openAddGatewayScannerOrManual() {
        if AVCaptureDevice.authorizationStatus(for: .video) == .restricted {
            showManualInput = true
        } else {
            showQRScanner = true
        }
    }

    var pendingPairingConfirmText: String {
        guard let info = pendingPairing else {
            return String(localized: "请确认这是你自己的电脑网关，不要配对来历不明的链接。")
        }
        let scheme = info.ssl ? "HTTPS" : "HTTP"
        let gatewayName = info.gatewayDisplayName
        return String(localized: "目标 \(info.host):\(info.port)（\(scheme)）。请确认这是你自己的 \(gatewayName)，不要配对来历不明的链接。", locale: AppUILanguage.westernDigitLocale)
    }
    
    @MainActor
    func startPairing(info: PairingInfo) {
        let wasDemoMode = settings.isDemoMode
        let hadExistingGateway = settings.isPaired && !wasDemoMode && GatewayProfileStore.shared.activeProfile != nil
        showQRScanner = false
        showManualInput = false
        showAddHostOnboardingSheet = false
        pendingAddHostSheetAction = nil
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
                if wasDemoMode || !hadExistingGateway {
                    viewModel.loadWorkspaceFolderPreferences()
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
    func confirmPendingPairing() async {
        guard let info = pendingPairing else { return }
        startPairing(info: info)
    }

    @MainActor
    func presentPairingPromptAfterDismissingModals(_ action: @escaping @MainActor () -> Void) {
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
    func handleSharedFile(_ url: URL) {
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
    func handleShareExtensionHandoff(preferredBatchId: String? = nil) {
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

    func handleDeepLink(_ url: URL) {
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

        // Handle antigravity://quota deep link (from Lock Screen / Home Screen / CarPlay Quota Widget / Control Center / Quota Alert)
        if normalizedHost == "quota" {
            guard !isPairingInProgress else { return }
            guard settings.isPaired else {
                presentQuickActionUnpairedAlertIfNeeded()
                return
            }
            switchGatewayIfNeeded(gatewayId: gwParam)
            openAccountQuotaSheet()
            return
        }

        // Handle semantic iOS Control Center / Lock Screen deep links (pending-approval / active-session / notification-center)
        if let controlRoute = ControlDeepLinkPolicy.parseControlRoute(from: url) {
            switch controlRoute {
            case .pendingApproval(let routeGw):
                handlePendingApprovalDeepLink(gatewayId: routeGw)
            case .activeSession(let routeGw):
                handleActiveSessionDeepLink(gatewayId: routeGw)
            case .notificationCenter(let routeGw):
                handleNotificationCenterDeepLink(gatewayId: routeGw)
            }
            return
        }

        // Handle Home Screen Quick Actions, Control Center New Chat & Shortcuts URLs (new-chat / new-workspace / camera / scan)
        if let host = normalizedHost, let quickAction = HomeScreenQuickAction(urlHost: host) {
            guard !isPairingInProgress else { return }
            guard settings.isPaired else {
                presentQuickActionUnpairedAlertIfNeeded()
                return
            }
            switchGatewayIfNeeded(gatewayId: gwParam)
            handleQuickAction(
                quickAction,
                newChatTarget: quickAction == .newChat ? ControlDeepLinkPolicy.parseNewChatTarget(from: url) : nil,
                newChatAction: quickAction == .newChat ? ControlDeepLinkPolicy.parseNewChatAction(from: url) : nil
            )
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

    func presentQuickActionUnpairedAlertIfNeeded() {
        if showQRScanner || showAddHostOnboardingSheet { return }
        let hadOtherModal = dismissAllModals()
        if hadOtherModal {
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.38) {
                guard !settings.isPaired, !isPairingInProgress else { return }
                showQuickActionUnpairedAlert = true
            }
        } else {
            showQuickActionUnpairedAlert = true
        }
    }

    private func controlSessionCandidates(from items: [ConversationItem]) -> [ControlSessionCandidate] {
        items.map { item in
            ControlSessionCandidate(
                id: item.id,
                needsAction: item.status.needsAction,
                isWorking: item.isWorking,
                isArchived: item.isArchived,
                isSubagent: item.isSubagent,
                isSideQuestion: item.isSideQuestion,
                isDraft: item.isDraft,
                lastModified: item.lastModified
            )
        }
    }

    private func currentControlSessionCandidates() -> [ControlSessionCandidate] {
        let source = viewModel.conversations.isEmpty
            ? CacheManager.shared.loadConversations()
            : viewModel.conversations
        return controlSessionCandidates(from: source)
    }

    private func widgetSnapshotControlCandidates(matchingActiveGateway: Bool) -> [ControlSessionCandidate] {
        guard matchingActiveGateway,
              let snap = QuotaWidgetStore.shared.loadConversationsSnapshot(),
              Date().timeIntervalSince(snap.syncedAt) < 120 else {
            return []
        }
        let activeGw = GatewayRuntimeState.shared.activeGatewayId ?? GatewayRuntimeState.shared.activeProfileId
        if let snapGw = snap.gatewayId?.trimmingCharacters(in: .whitespacesAndNewlines),
           !snapGw.isEmpty,
           let activeGw,
           !activeGw.isEmpty,
           snapGw != activeGw {
            return []
        }
        return snap.items.map { item in
            ControlSessionCandidate(
                id: item.id,
                needsAction: item.needsAction,
                isWorking: item.isWorking,
                isArchived: false,
                isSubagent: false,
                isSideQuestion: false,
                isDraft: false,
                lastModified: item.lastModified
            )
        }
    }

    func handleNotificationCenterDeepLink(gatewayId: String?) {
        guard !isPairingInProgress else { return }
        guard settings.isPaired else {
            presentQuickActionUnpairedAlertIfNeeded()
            return
        }
        let cleanGw = ControlDeepLinkPolicy.normalizeGatewayId(gatewayId)
        if let cleanGw {
            switchGatewayIfNeeded(gatewayId: cleanGw)
        }
        openDuoNotificationCenter(filter: .all, hostGatewayId: cleanGw)
    }

    func handlePendingApprovalDeepLink(gatewayId: String?) {
        guard !isPairingInProgress else { return }
        guard settings.isPaired else {
            presentQuickActionUnpairedAlertIfNeeded()
            return
        }
        pendingControlDeepLinkTask?.cancel()
        pendingControlDeepLinkTask = nil

        let cleanGw = ControlDeepLinkPolicy.normalizeGatewayId(gatewayId)
        switchGatewayIfNeeded(gatewayId: cleanGw)

        let localCandidates = currentControlSessionCandidates()
        let localKnownIDs = Set(localCandidates.map(\.id))
        if let targetId = ControlDeepLinkPolicy.selectNextPendingApprovalId(from: localCandidates) {
            openConversationById(targetId)
            return
        }

        let unseenWidgetCandidates = widgetSnapshotControlCandidates(matchingActiveGateway: true)
            .filter { !localKnownIDs.contains($0.id) }
        if let widgetTargetId = ControlDeepLinkPolicy.selectNextPendingApprovalId(from: unseenWidgetCandidates) {
            openConversationById(widgetTargetId)
            return
        }

        // If no explicit host was requested and another paired host currently reports pending approvals, switch there.
        if cleanGw == nil, GatewayProfileStore.shared.hasMultipleGateways {
            let store = GatewayProfileStore.shared
            let activeId = store.activeProfileId
            let pendingOtherProfileId = store.summaries
                .filter { $0.key != activeId && $0.value.actionCount > 0 }
                .sorted { lhs, rhs in
                    if lhs.value.actionCount != rhs.value.actionCount {
                        return lhs.value.actionCount > rhs.value.actionCount
                    }
                    return lhs.value.updatedAt > rhs.value.updatedAt
                }
                .first?
                .key
            if let otherProfileId = pendingOtherProfileId,
               GatewaySwitcher.shared.switchTo(
                   profileId: otherProfileId,
                   currentConversations: viewModel.conversations,
                   showToast: true
               ) {
                let switchedCandidates = currentControlSessionCandidates()
                if let switchedTarget = ControlDeepLinkPolicy.selectNextPendingApprovalId(from: switchedCandidates) {
                    openConversationById(switchedTarget)
                    return
                }
            }
        }

        dismissAllModals()
        clearNavigationPathSafely()
        let epoch = GatewayRuntimeState.shared.epoch
        pendingControlDeepLinkTask = Task { @MainActor in
            await viewModel.fetchConversations(isBackgroundPoll: false, bypassETag: true)
            guard !Task.isCancelled,
                  GatewayRuntimeState.shared.epoch == epoch,
                  navigationPath.isEmpty,
                  !hasBlockingModalPresented else {
                return
            }
            pendingControlDeepLinkTask = nil
            let refreshedCandidates = currentControlSessionCandidates()
            if let targetId = ControlDeepLinkPolicy.selectNextPendingApprovalId(from: refreshedCandidates) {
                openConversationById(targetId)
                return
            }
            if settings.showHomeStatusFilterBar,
               viewModel.conversations.contains(where: {
                   ConversationListViewModel.StatusQuickFilter.needsAction.matches($0, hasLocalDraft: false)
               }) {
                viewModel.selectedStatusFilter = .needsAction
            }
            showCopyToast(String(localized: "当前暂无待审批操作"), isWarning: false, durationNs: 2_000_000_000)
        }
    }

    func handleActiveSessionDeepLink(gatewayId: String?) {
        guard !isPairingInProgress else { return }
        guard settings.isPaired else {
            presentQuickActionUnpairedAlertIfNeeded()
            return
        }
        pendingControlDeepLinkTask?.cancel()
        pendingControlDeepLinkTask = nil

        let cleanGw = ControlDeepLinkPolicy.normalizeGatewayId(gatewayId)
        switchGatewayIfNeeded(gatewayId: cleanGw)

        let localCandidates = currentControlSessionCandidates()
        let localKnownIDs = Set(localCandidates.map(\.id))
        if ControlDeepLinkPolicy.hasLiveActiveSession(in: localCandidates),
           let liveId = ControlDeepLinkPolicy.selectActiveSessionId(from: localCandidates) {
            openConversationById(liveId)
            return
        }

        let unseenWidgetCandidates = widgetSnapshotControlCandidates(matchingActiveGateway: true)
            .filter { !localKnownIDs.contains($0.id) }
        if ControlDeepLinkPolicy.hasLiveActiveSession(in: unseenWidgetCandidates),
           let widgetLiveId = ControlDeepLinkPolicy.selectActiveSessionId(from: unseenWidgetCandidates) {
            openConversationById(widgetLiveId)
            return
        }

        if let recentId = ControlDeepLinkPolicy.selectActiveSessionId(from: localCandidates) {
            openConversationById(recentId)
            return
        }

        dismissAllModals()
        clearNavigationPathSafely()
        let epoch = GatewayRuntimeState.shared.epoch
        pendingControlDeepLinkTask = Task { @MainActor in
            await viewModel.fetchConversations(isBackgroundPoll: false, bypassETag: true)
            guard !Task.isCancelled,
                  GatewayRuntimeState.shared.epoch == epoch,
                  navigationPath.isEmpty,
                  !hasBlockingModalPresented else {
                return
            }
            pendingControlDeepLinkTask = nil
            let refreshedCandidates = currentControlSessionCandidates()
            if let targetId = ControlDeepLinkPolicy.selectActiveSessionId(from: refreshedCandidates) {
                openConversationById(targetId)
                return
            }
            showCopyToast(String(localized: "当前暂无活跃会话"), isWarning: false, durationNs: 2_000_000_000)
        }
    }

    func handleQuickAction(
        _ action: HomeScreenQuickAction,
        newChatTarget: ControlNewChatTarget? = nil,
        newChatAction: ControlNewChatAction? = nil
    ) {
        guard !isPairingInProgress else { return }
        guard settings.isPaired else {
            presentQuickActionUnpairedAlertIfNeeded()
            return
        }

        switch action {
        case .newChat:
            let launchAction: HomeScreenQuickAction.ChatLaunchAction? = (newChatAction == .dictate) ? .dictate : nil
            switch newChatTarget {
            case .picker:
                handleQuickAction(.newWorkspace)
            case .defaultWorkspace:
                dismissAllModals()
                let projects = availableQuickNewChatProjects()
                let resolved = settings.resolveQuickNewChatProject(from: projects) ?? .pureChat
                openQuickNewConversation(for: resolved, replaceStack: true, launchAction: launchAction)
            case .pureChat, .none:
                dismissAllModals()
                let session = CacheManager.shared.createLocalDraftSession(project: .pureChat)
                let item = session.toConversationItem()
                if let launchAction {
                    pendingChatLaunchActions[item.id] = launchAction
                }
                navigationPath = [item]
            }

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
    
    typealias ConversationListRow = ConversationListViewModel.ListDisplayRow

    func aggregateFolderStatus(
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

    func handleDisplayRowMove(
        from source: IndexSet,
        to destination: Int,
        rows: [ConversationListRow],
        sections: [ConversationListViewModel.WorkspaceSection]
    ) {
        guard let fromIndex = source.first, rows.indices.contains(fromIndex) else { return }
        let epoch = GatewayRuntimeState.shared.epoch
        switch rows[fromIndex] {
        case .workspaceHeader(let draggedSection, _):
            guard viewModel.canDragReorderFolders, draggedSection.supportsProjectActions else { return }
            let peerHeaders: [(rowIdx: Int, section: ConversationListViewModel.WorkspaceSection)] = rows.enumerated().compactMap { idx, row in
                if case .workspaceHeader(let sec, _) = row, sec.supportsProjectActions, sec.isPinned == draggedSection.isPinned {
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
                   item.isPinned == draggedItem.isPinned,
                   (draggedItem.isPinned || item.manualFolderID == draggedItem.manualFolderID) {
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

}
