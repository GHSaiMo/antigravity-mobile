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

    var hasBlockingModalPresented: Bool {
        showSettings
            || showAccountQuota
            || showBackgroundTasksSheet
            || showNewConversation
            || showQRScanner
            || showManualInput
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
    func dismissAllModals(excludingQuota: Bool = false, excludingNewConversation: Bool = false) -> Bool {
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
        case .deepLink(let url):
            handleDeepLink(url)
        }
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
        settings.conversationSortOrder = order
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

    func handleDirectPureChatLongPress() {
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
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
        }
        withAnimation(.easeInOut(duration: 0.25)) {
            showSidebar = willShow
        }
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

    func handleAppDidBecomeActive() {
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

    func handleAllGatewaysCleared() {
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

    func handleQuickAction(_ action: HomeScreenQuickAction) {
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

}
