import ActivityKit
import Foundation
import Observation
import QuartzCore
import SwiftUI

extension ConversationListViewModel {
    public func startAutoRefresh() {
        guard settings.isPaired else { return }
        guard pollTask == nil else { return }
        ConnectionManager.shared.ensureStarted()
        eventsClient.onChange = { [weak self] in
            guard let self else { return }
            Task { await self.fetchConversations(isBackgroundPoll: true) }
        }
        eventsClient.onSummariesDelta = { [weak self] delta in
            guard let self else { return }
            self.enqueueSummariesDelta(delta)
        }
        eventsClient.onAccountSwitched = { [weak self] event in
            guard let self else { return }
            Task { @MainActor in
                let startEpoch = GatewayRuntimeState.shared.epoch
                self.rebaselineQuotaEpochIfRegressed(to: event.epoch)
                self.lastCompatRefresh = .distantPast
                await self.fetchQuotas(force: true)
                if let url = self.settings.serverURL, GatewayRuntimeState.shared.epoch == startEpoch {
                    await ModelCatalogStore.shared.refresh(settings: self.settings, baseURL: url, force: true)
                    self.accountSwitchCompatTask?.cancel()
                    self.accountSwitchCompatTask = Task { @MainActor [weak self] in
                        guard let self else { return }
                        let connected = await self.apiClient.refreshGatewayCompat(baseURL: url)
                        if connected && GatewayRuntimeState.shared.epoch == startEpoch {
                            self.lastCompatRefresh = Date()
                        }
                        guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else { return }
                        try? await Task.sleep(nanoseconds: 900_000_000)
                        guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch else { return }
                        let rechecked = await self.apiClient.refreshGatewayCompat(baseURL: url)
                        if rechecked && GatewayRuntimeState.shared.epoch == startEpoch {
                            self.lastCompatRefresh = Date()
                        }
                    }
                }
            }
        }
        eventsClient.onQuotaChanged = { [weak self] event in
            guard let self else { return }
            Task { @MainActor in
                self.rebaselineQuotaEpochIfRegressed(to: event.epoch)
                await self.fetchQuotas(force: true)
            }
        }
        eventsClient.onAlert = { alert in
            guard NavigationPopWorkaround.isPhoneDuoHardware || NavigationPopWorkaround.hasActivePortraitVerticalBarSafeAreaInset() else {
                return
            }
            DuoNotificationStore.shared.ingestGatewayAlert(alert)
        }
        eventsClient.onUIPreferencesChange = { [weak self] in
            guard let self, let url = self.settings.serverURL else { return }
            Task { await self.settings.syncUIPreferencesFromGateway(baseURL: url) }
        }
        eventsClient.onConversationOrderChange = { [weak self] in
            guard let self, let url = self.settings.serverURL else { return }
            Task { await self.syncConversationOrderPrefsFromGateway(baseURL: url) }
        }
        eventsClient.onConnectionStateChange = { [weak self] _ in
            guard let self, self.pollTask != nil else { return }
            self.restartPollLoop()
        }
        eventsClient.onNeedRouteProbe = { [weak self] in
            guard let self, self.settings.isPaired, !self.settings.isDemoMode else { return }
            Task {
                await ConnectionManager.shared.probeEndpoints()
            }
        }
        eventsClient.start(baseURL: { [weak self] in self?.settings.serverURL })
        restartPollLoop()
    }

    func restartPollLoop() {
        pollTask?.cancel()
        pollTask = Task { [weak self] in
            while !Task.isCancelled {
                guard let self else { break }
                let connectedAtStart = self.eventsClient.isConnected
                let hasRunning = self.conversations.contains(where: { $0.status.isRunning || $0.status.needsAction })
                let waitSeconds = connectedAtStart ? Self.eventsSafetyPollSeconds : (hasRunning ? 4 : 10)
                try? await Task.sleep(nanoseconds: UInt64(waitSeconds) * 1_000_000_000)
                guard !Task.isCancelled else { break }
                guard self.settings.isPaired else { break }
                await self.fetchConversations(isBackgroundPoll: true)
            }
        }
    }
    
    public func stopAutoRefresh() {
        pollTask?.cancel()
        pollTask = nil
        pendingReorderTask?.cancel()
        pendingReorderTask = nil
        pendingSummariesDelta = nil
        deltaDisplayLink?.invalidate()
        deltaDisplayLink = nil
        eventsClient.onConnectionStateChange = nil
        eventsClient.onNeedRouteProbe = nil
        eventsClient.onUIPreferencesChange = nil
        eventsClient.onConversationOrderChange = nil
        eventsClient.onSummariesDelta = nil
        eventsClient.onAccountSwitched = nil
        eventsClient.onQuotaChanged = nil
        eventsClient.onAlert = nil
        eventsClient.stop()
        eventsClient.onChange = nil
    }

    @MainActor
    func enqueueSummariesDelta(_ delta: SummariesDeltaEvent) {
        if let existing = pendingSummariesDelta {
            var mergedUpserted = existing.upsertedRaw
            var mergedRemoved = Set(existing.removed)
            for cid in delta.removed {
                mergedUpserted.removeValue(forKey: cid)
                mergedRemoved.insert(cid)
            }
            for (cid, raw) in delta.upsertedRaw {
                mergedRemoved.remove(cid)
                mergedUpserted[cid] = raw
            }
            pendingSummariesDelta = SummariesDeltaEvent(
                baseRev: delta.baseRev,
                upsertedRaw: mergedUpserted,
                removed: Array(mergedRemoved),
                archivedCount: delta.archivedCount ?? existing.archivedCount
            )
        } else {
            pendingSummariesDelta = delta
        }
        guard deltaDisplayLink == nil else { return }
        let link = CADisplayLink(target: DeltaDisplayLinkProxy(self), selector: #selector(DeltaDisplayLinkProxy.onTick(_:)))
        link.add(to: .main, forMode: .common)
        deltaDisplayLink = link
    }

    @MainActor
    func handleDeltaVSync(_ link: CADisplayLink) {
        guard let next = pendingSummariesDelta else {
            link.invalidate()
            if deltaDisplayLink === link { deltaDisplayLink = nil }
            return
        }
        let now = CACurrentMediaTime()
        if now - lastDeltaCommitAt < 0.08 {
            return
        }
        pendingSummariesDelta = nil
        lastDeltaCommitAt = now
        link.invalidate()
        if deltaDisplayLink === link { deltaDisplayLink = nil }
        applySummariesDelta(next)
    }

    @MainActor
    func applySummariesDelta(_ delta: SummariesDeltaEvent) {
        var didMutateAuxiliaryState = false
        if let archivedCount = delta.archivedCount, self.serverArchivedCount != archivedCount {
            self.serverArchivedCount = archivedCount
            didMutateAuxiliaryState = true
        }
        guard !conversations.isEmpty else {
            Task { await fetchConversations(isBackgroundPoll: true) }
            return
        }
        var byID = Dictionary(conversations.map { ($0.id, $0) }, uniquingKeysWith: { _, new in new })
        var mutated = false
        for cid in delta.removed {
            if byID.removeValue(forKey: cid) != nil {
                mutated = true
            }
        }
        let decoder = APIClient.sharedDecoder
        let now = Date()
        for (cid, rawData) in delta.upsertedRaw {
            guard !pendingDeleteCascadeIDs.contains(cid),
                  recentlyDeletedIDs[cid] == nil,
                  !cacheManager.isDeletedConversation(cascadeId: cid) else {
                continue
            }
            guard let summary = try? decoder.decode(TrajectorySummary.self, from: rawData) else {
                continue
            }
            if summary.isSubagent {
                if byID.removeValue(forKey: cid) != nil { mutated = true }
                continue
            }
            var item = ConversationItem(id: cid, summary: summary)
            if item.isSubagent {
                if byID.removeValue(forKey: cid) != nil { mutated = true }
                continue
            }
            let existing = byID[cid]
            item = item.withFallbackOrderingMetadata(from: existing)
            let currentT = item.title.trimmingCharacters(in: .whitespacesAndNewlines)
            if currentT.isEmpty || currentT == "未命名会话" {
                if let knownTitle = existing?.title, !knownTitle.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty, knownTitle != "未命名会话" {
                    item = item.withTitle(knownTitle)
                } else if let cachedTitle = cacheManager.cachedSessionTitle(for: cid), !cachedTitle.isEmpty {
                    item = item.withTitle(cachedTitle)
                }
            }
            byID[cid] = item
            mutated = true
        }
        guard mutated else { return }
        conversationsListETag = nil
        if syncWarningMessage != nil { clearSyncWarning(); didMutateAuxiliaryState = true }
        if errorMessage != nil { errorMessage = nil; didMutateAuxiliaryState = true }
        if isSyncingLive && !fetchCoordinator.hasActiveFetch && !fetchCoordinator.isManualRetryActive {
            isSyncingLive = false
            didMutateAuxiliaryState = true
        }
        let drafts = cacheManager.loadLocalDraftConversations()
        let draftIDs = Set(drafts.map(\.id))
        let nonDraft = applyMuteOverrides(
            applyPinOverrides(
                applyArchiveOverrides(
                    Array(byID.values).filter { !$0.isDraft && !draftIDs.contains($0.id) && !$0.isSubagent },
                    fetchedAt: now
                )
            )
        )
        if anchorAndRegisterVisibleFolders(from: nonDraft) { didMutateAuxiliaryState = true }
        if GatewayProfileStore.shared.updateActiveSummary(from: nonDraft) { didMutateAuxiliaryState = true }
        let sorted = sortItems(drafts + nonDraft)
        let buffered = applyReorderBuffer(sorted: sorted, forceReorder: false)
        // Avoid mixing `withAnimation` with non-animated auxiliary `@Observable` writes in the same frame.
        updateConversationsWithAnimation(buffered, allowAnimation: !didMutateAuxiliaryState)
        lastNetworkFetchCommitAt = CACurrentMediaTime()
        cacheManager.saveConversations(nonDraft)
        ActivityManager.shared.syncWithConversations(nonDraft)
        QuotaWidgetStore.shared.publishConversationsFromApp(items: nonDraft, isDemo: settings.isDemoMode)
        scheduleActiveTasksAutoPrefetch(from: nonDraft)
    }

    /// Event-driven, rate-limited Top-10 active-task background prefetch:
    /// Keeps active (unread / running / needs-action / error, non-archived) conversations warm
    /// in local CacheManager so opening any active task shows the latest messages immediately
    /// without manual pull-to-refresh or a loading spinner.
    @MainActor
    func scheduleActiveTasksAutoPrefetch(from items: [ConversationItem]) {
        guard !settings.isDemoMode,
              let baseURL = settings.serverURL,
              !items.isEmpty else {
            return
        }
        let openKeys = ChatSessionStore.shared.activeMountedSessionKeys
        let now = Date()

        // Filter to active non-archived, non-draft, non-subagent tasks using canonical activeTier/isWorking
        let ranked = items
            .filter { item in
                !item.isArchived
                    && !item.isDraft
                    && !item.isSubagent
                    && !openKeys.contains(item.id)
                    && (item.activeTier >= 0 || item.isUnread || item.isWorking || item.status.needsAction || item.status.isError || item.queuedCount > 0)
            }
            .sorted { (a: ConversationItem, b: ConversationItem) -> Bool in
                let pa = Self.prefetchPriority(for: a)
                let pb = Self.prefetchPriority(for: b)
                if pa != pb { return pa > pb }
                return (a.lastModified ?? .distantPast) > (b.lastModified ?? .distantPast)
            }
            .prefix(Self.activePrefetchTopN)

        var candidates: [(item: ConversationItem, sig: String)] = []
        for item in ranked {
            let modStamp = Int((item.lastModified ?? .distantPast).timeIntervalSince1970)
            let sig = "\(item.status.rawValue)|\(item.stepCount)|\(modStamp)|\(item.isUnread ? 1 : 0)|\(item.isWorking ? 1 : 0)|\(item.queuedCount)"
            if activePrefetchLastSig[item.id] == sig {
                continue
            }
            let cached = cacheManager.loadMemoryCachedSession(for: item.id)
            let cachedIsRunning = cached.map { ChatViewModel.isRunningCascadeStatus($0.status) } ?? false
            if let cached,
               !item.isWorking,
               cached.stepCount >= item.stepCount,
               cached.stepCount > 0,
               !cached.messages.isEmpty,
               cachedIsRunning == item.isWorking {
                activePrefetchLastSig[item.id] = sig
                continue
            }
            let cacheKnownStale = cached.map {
                ChatScrollBottomPolicy.isCachedSnapshotKnownStale(
                    expectedStepCount: item.stepCount,
                    cachedStepCount: $0.stepCount,
                    expectedIsRunning: item.isWorking,
                    cachedIsRunning: cachedIsRunning
                )
            } ?? (item.stepCount > 0)
            let cooldown = ChatScrollBottomPolicy.effectivePrefetchCooldown(
                isWorking: item.isWorking,
                baseRunningCooldown: Self.activePrefetchCooldownRunning,
                baseIdleCooldown: Self.activePrefetchCooldownIdle,
                isCacheKnownStale: cacheKnownStale
            )
            if let prev = activePrefetchLastAt[item.id], now.timeIntervalSince(prev) < cooldown {
                continue
            }
            candidates.append((item, sig))
        }

        guard !candidates.isEmpty else { return }

        // Enqueue without cancelling other cascades' in-flight prefetches so high-frequency events on
        // one running chat never starve or kill background pre-warming of the other Top-10 active chats.
        for entry in candidates {
            if activePrefetchTasksById[entry.item.id] != nil { continue }
            if let existingIdx = activePrefetchQueue.firstIndex(where: { $0.item.id == entry.item.id }) {
                activePrefetchQueue[existingIdx] = entry
            } else {
                activePrefetchQueue.append(entry)
            }
        }
        // Keep queue bounded to current Top-10 priority order
        let candidateRank = Dictionary(uniqueKeysWithValues: candidates.enumerated().map { ($0.element.item.id, $0.offset) })
        activePrefetchQueue.sort { a, b in
            (candidateRank[a.item.id] ?? Int.max) < (candidateRank[b.item.id] ?? Int.max)
        }
        if activePrefetchQueue.count > Self.activePrefetchTopN {
            activePrefetchQueue = Array(activePrefetchQueue.prefix(Self.activePrefetchTopN))
        }

        pumpActivePrefetchQueue(baseURL: baseURL, startEpoch: GatewayRuntimeState.shared.epoch)
    }

    @MainActor
    func pumpActivePrefetchQueue(baseURL: URL, startEpoch: UInt64) {
        guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
        while activePrefetchTasksById.count < Self.activePrefetchMaxConcurrency,
              !activePrefetchQueue.isEmpty {
            let entry = activePrefetchQueue.removeFirst()
            let cid = entry.item.id
            if activePrefetchTasksById[cid] != nil { continue }
            if ChatSessionStore.shared.activeMountedSessionKeys.contains(cid) { continue }

            let apiClient = self.apiClient
            let cacheManager = self.cacheManager
            let task = Task.detached(priority: .utility) { [weak self, apiClient, cacheManager] in
                guard self != nil else { return }
                defer {
                    Task { @MainActor [weak self] in
                        guard let self else { return }
                        self.activePrefetchTasksById.removeValue(forKey: cid)
                        if let nextURL = self.settings.serverURL,
                           GatewayRuntimeState.shared.epoch == startEpoch {
                            self.pumpActivePrefetchQueue(baseURL: nextURL, startEpoch: startEpoch)
                        }
                    }
                }
                if Task.isCancelled { return }
                let stillOpen = await MainActor.run { ChatSessionStore.shared.activeMountedSessionKeys.contains(cid) }
                if stillOpen { return }

                let existingCached = cacheManager.loadMemoryCachedSession(for: cid)
                let useIncremental = existingCached.map {
                    !$0.hasMore && !$0.messages.isEmpty && ($0.historyEpoch?.isEmpty == false)
                } ?? false

                do {
                    let result = try await apiClient.fetchMessages(
                        cascadeId: cid,
                        limit: 15,
                        offset: nil,
                        afterOffset: useIncremental ? existingCached?.messages.count : nil,
                        knownEpoch: useIncremental ? existingCached?.historyEpoch : nil,
                        baseURL: baseURL
                    )
                    guard !Task.isCancelled else { return }
                    guard GatewayRuntimeState.shared.epoch == startEpoch else { return }

                    var mergedMessages = result.messages
                    var mergedHasMore = result.hasMore
                    var mergedNextOffset = result.nextOffset
                    if result.incremental, !result.truncated, let existing = existingCached, !existing.messages.isEmpty {
                        var combined = existing.messages
                        var indexById: [String: Int] = [:]
                        for (i, m) in combined.enumerated() { indexById[m.id] = i }
                        for incoming in result.messages {
                            if let idx = indexById[incoming.id] {
                                combined[idx] = incoming
                            } else {
                                indexById[incoming.id] = combined.count
                                combined.append(incoming)
                            }
                        }
                        mergedMessages = combined
                        mergedHasMore = existing.hasMore
                        mergedNextOffset = existing.nextOffset
                    } else if let existing = existingCached,
                              !result.truncated,
                              existing.messages.count > result.messages.count,
                              !result.messages.isEmpty {
                        var combined = existing.messages
                        var indexById: [String: Int] = [:]
                        for (i, m) in combined.enumerated() { indexById[m.id] = i }
                        for incoming in result.messages {
                            if let idx = indexById[incoming.id] {
                                combined[idx] = incoming
                            } else {
                                indexById[incoming.id] = combined.count
                                combined.append(incoming)
                            }
                        }
                        mergedMessages = combined
                        mergedHasMore = existing.hasMore
                        mergedNextOffset = existing.nextOffset
                    }

                    let session = CachedChatSession(
                        cascadeId: cid,
                        status: result.status,
                        duration: result.duration,
                        stepCount: result.totalSteps,
                        totalTools: result.totalTools,
                        hasMore: mergedHasMore,
                        nextOffset: mergedNextOffset,
                        messages: mergedMessages,
                        turnOutline: result.turnOutline ?? existingCached?.turnOutline,
                        title: result.title ?? entry.item.title,
                        cascadeConfigRaw: result.cascadeConfigRaw ?? existingCached?.cascadeConfigRaw,
                        canProceed: result.canProceed,
                        proceedArtifactUri: result.proceedArtifactUri,
                        pendingInteraction: result.pendingInteraction,
                        queuedMessages: result.queuedMessages,
                        runningTasks: result.runningTasks,
                        subagents: result.subagents ?? existingCached?.subagents,
                        contextMeter: result.contextMeter ?? existingCached?.contextMeter,
                        activeFocus: result.activeFocus,
                        activeFocusStartedAt: result.activeFocusStartedAt,
                        activePlan: result.activePlan,
                        swarmBrief: result.swarm,
                        hasGitChanges: existingCached?.hasGitChanges,
                        hasUncommittedFiles: existingCached?.hasUncommittedFiles,
                        gitChipLabel: existingCached?.gitChipLabel,
                        hasSessionChanges: existingCached?.hasSessionChanges,
                        workspaceName: entry.item.workspaceName,
                        branchOrigin: result.branchOrigin ?? ((result.totalSteps > 0 || !result.messages.isEmpty) ? nil : existingCached?.branchOrigin),
                        sideQuestions: result.sideQuestions ?? existingCached?.sideQuestions,
                        historyEpoch: result.historyEpoch ?? existingCached?.historyEpoch,
                        savedAt: Date()
                    )
                    cacheManager.saveSession(session)
                    await MainActor.run { [weak self] in
                        self?.activePrefetchLastAt[cid] = Date()
                        self?.activePrefetchLastSig[cid] = entry.sig
                    }
                } catch {
                    await MainActor.run { [weak self] in
                        self?.activePrefetchLastAt[cid] = Date()
                    }
                }
            }
            activePrefetchTasksById[cid] = task
        }
    }

    static func prefetchPriority(for item: ConversationItem) -> Int {
        if item.activeTier >= 0 {
            return max(1, 5 - item.activeTier)
        }
        if item.status.needsAction { return 5 }
        if item.isWorking { return 4 }
        if item.status.isError { return 3 }
        if item.isUnread { return 2 }
        if item.queuedCount > 0 { return 1 }
        return 0
    }

    @MainActor
    public func resetForGatewaySwitch() {
        stopAutoRefresh()
        for task in activePrefetchTasksById.values { task.cancel() }
        activePrefetchTasksById.removeAll()
        activePrefetchQueue.removeAll()
        activePrefetchLastAt.removeAll()
        activePrefetchLastSig.removeAll()
        contentSearchTask?.cancel()
        contentSearchTask = nil
        cancelArchiveAutoExit()

        conversations = []
        conversationsListETag = nil
        fetchCoordinator.reset()
        lastNetworkFetchCommitAt = 0
        serverArchivedCount = nil
        archivedPageItems = []
        archivedTotalCount = 0
        archivedHasMore = false
        archivedNextOffset = 0
        archivedLoadedQuery = ""
        archivedCompletedQuery = ""
        isLoadingArchivedPage = false
        archivedErrorMessage = nil
        archivedFetchTask?.cancel()
        archivedFetchTask = nil
        archivedSearchDebounceTask?.cancel()
        archivedSearchDebounceTask = nil
        lastAuxPrefsSyncAt = .distantPast
        clearSyncWarning()
        searchQuery = ""
        contentHits = []
        isSearchingContent = false
        selectedWorkspaceFilter = nil
        expandedBranchParentIDs.removeAll()
        searchCollapsedBranchParentIDs.removeAll()
        manuallyCollapsedActionBranchParentIDs.removeAll()
        loadWorkspaceFolderPreferences()
        pendingDeleteCascadeIDs.removeAll()
        recentlyDeletedIDs.removeAll()
        pendingArchiveStates.removeAll()
        recentlyArchivedStates.removeAll()
        pendingPinStates.removeAll()
        pendingMuteStates.removeAll()

        errorMessage = nil
        isLoading = false
        isSyncingLive = false
        isRetryingSync = false
        syncRetryFailureFeedback = nil
        quotaResponse = nil
        tokenHistory = nil
        TokenHistoryCache.shared.clear()
        isLoadingTokenHistory = false
        globalBackgroundTasks = []
        lastCompatRefresh = .distantPast
        isRefreshingCompat = false
        accountSwitchCompatTask?.cancel()
        accountSwitchCompatTask = nil
        lastQuotaFetchTime = .distantPast
        lastEmptyQuotaFetchTime = .distantPast
        quotaStateApplySeq = 0
        lastObservedAccountEmail = nil
        lastTokenHistoryFetchTime = .distantPast
        lastTokenHistorySessionKey = nil
        lastResumeTime = .distantPast
        lastNotifiedRouteURL = normalizedCurrentRouteURL()
        ModelCatalogStore.shared.resetForGatewaySwitch()

        reloadFromCache()
        if settings.isPaired {
            startAutoRefresh()
            Task { @MainActor [weak self] in
                guard let self else { return }
                let epoch = GatewayRuntimeState.shared.epoch
                await ConnectionManager.shared.probeEndpoints()
                guard GatewayRuntimeState.shared.epoch == epoch else { return }
                await self.fetchConversations(isBackgroundPoll: !self.conversations.isEmpty)
                guard GatewayRuntimeState.shared.epoch == epoch else { return }
                await self.fetchQuotas(force: true)
            }
        }
    }
    
    @MainActor
    public func dismissAttention(for item: ConversationItem, kind: String? = nil, restore: Bool = false) async {
        guard settings.isPaired, let url = settings.serverURL else { return }
        let resolvedKind = kind ?? (item.status.isError ? "error" : "all")
        let ok = await apiClient.dismissAttention(
            cascadeId: item.id,
            kind: resolvedKind,
            totalSteps: item.stepCount,
            restore: restore,
            baseURL: url
        )
        if ok {
            conversationsListETag = nil
            await fetchConversations(isBackgroundPoll: true)
        }
    }

    @MainActor
    public func retrySync() async {
        guard settings.isPaired else { return }
        guard let retryToken = fetchCoordinator.beginManualRetry() else { return }
        isRetryingSync = true
        isSyncingLive = true
        let startEpoch = GatewayRuntimeState.shared.epoch
        defer {
            let end = fetchCoordinator.endManualRetry(token: retryToken)
            if end.shouldClearRetrying {
                isRetryingSync = false
            }
            if end.shouldClearSyncingLive {
                isSyncingLive = false
            }
        }
        if !settings.isDemoMode {
            let before = normalizedCurrentRouteURL()
            _ = await ConnectionManager.shared.probeEndpoints()
            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
            let after = normalizedCurrentRouteURL()
            if after != before {
                lastNotifiedRouteURL = after
                eventsClient.reconnect(onlyIfStarted: true)
            } else {
                eventsClient.reconnectIfStale()
            }
        }
        conversationsListETag = nil
        await fetchConversationsInternal(
            isBackgroundPoll: false,
            bypassETag: true,
            isUserInitiated: true,
            retryToken: retryToken
        )
    }

    @MainActor
    public func refreshAfterReturningFromChat(cascadeId: String?) async {
        guard settings.isPaired else { return }
        let targetId = cascadeId?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let missingTarget = !targetId.isEmpty && !conversations.contains(where: { $0.id == targetId })
        // When the app woke directly into ChatView from a Dynamic Island / notification deep link,
        // `resumeActive()` was skipped while `navigationPath` was non-empty; re-probe LAN/route
        // before refreshing the list so a background-staled socket cannot drop the new session.
        if !settings.isDemoMode && (missingTarget || Date().timeIntervalSince(lastResumeTime) > 15.0) {
            lastResumeTime = Date()
            ConnectionManager.shared.ensureStarted()
            ConnectionManager.shared.noteForegroundResume()
            let switchedToLan = await ConnectionManager.shared.probeLanFastIfNeeded(timeout: 0.65)
            if switchedToLan {
                lastNotifiedRouteURL = normalizedCurrentRouteURL()
                eventsClient.reconnect(onlyIfStarted: true)
            }
        }
        await fetchConversations(isBackgroundPoll: true, bypassETag: missingTarget)
    }

    @MainActor
    public func fetchConversations(isBackgroundPoll: Bool = false, bypassETag: Bool = false) async {
        await fetchConversationsInternal(
            isBackgroundPoll: isBackgroundPoll,
            bypassETag: bypassETag,
            isUserInitiated: false,
            retryToken: nil
        )
    }

    @MainActor
    func fetchConversationsInternal(
        isBackgroundPoll: Bool = false,
        bypassETag: Bool = false,
        isUserInitiated: Bool = false,
        retryToken: UInt64? = nil
    ) async {
        if conversations.isEmpty {
            let drafts = cacheManager.loadLocalDraftConversations()
            let cached = cacheManager.loadConversations().filter { !$0.isSubagent && !$0.isDraft }
            let draftIds = Set(drafts.map(\.id))
            let nonDraftCached = cached.filter { !draftIds.contains($0.id) }
            if !nonDraftCached.isEmpty || !drafts.isEmpty {
                self.conversations = sortItems(drafts + nonDraftCached)
                self.cacheManager.prewarmSessions(for: nonDraftCached.prefix(15).map(\.id))
            }
        }
        
        guard settings.isPaired else {
            return
        }
        
        guard let url = settings.serverURL else {
            if conversations.isEmpty {
                self.errorMessage = String(localized: "请在设置中配置有效的服务器地址")
            } else if isUserInitiated {
                self.handleCachedSyncFailure(
                    error: APIError.invalidURL,
                    startEpoch: GatewayRuntimeState.shared.epoch,
                    isUserInitiated: true
                )
            }
            return
        }
        
        if !isBackgroundPoll && conversations.isEmpty {
            self.isLoading = true
        } else if !conversations.isEmpty {
            self.isSyncingLive = true
        }
        if !isBackgroundPoll {
            self.errorMessage = nil
        }
        
        // 升级自检与云端会话开关随列表刷新（仅在 HTTP 200 且上游已连接后才进入 30 秒冷却，避免启动空窗/抖动锁死状态）
        if !isRefreshingCompat && Date().timeIntervalSince(lastCompatRefresh) > 30 {
            isRefreshingCompat = true
            let compatEpoch = GatewayRuntimeState.shared.epoch
            Task { @MainActor [weak self] in
                guard let self else { return }
                defer { self.isRefreshingCompat = false }
                let connected = await self.apiClient.refreshGatewayCompat(baseURL: url)
                if connected && GatewayRuntimeState.shared.epoch == compatEpoch {
                    self.lastCompatRefresh = Date()
                }
            }
        }
        
        let startEpoch = GatewayRuntimeState.shared.epoch
        let fetchSeq = fetchCoordinator.beginFetch()
        let fetchStartedAt = Date()
        let shouldSyncAuxPrefs = !isBackgroundPoll
            || Date().timeIntervalSince(lastAuxPrefsSyncAt) >= Self.backgroundAuxSyncMinInterval
        do {
            // Sync order prefs only on foreground/explicit refresh or every 5 min during silent background polls.
            if shouldSyncAuxPrefs {
                lastAuxPrefsSyncAt = fetchStartedAt
                Task { @MainActor [weak self] in
                    await self?.syncConversationOrderPrefsFromGateway(baseURL: url)
                }
            }
            let ifNoneMatch = ConversationListSyncPolicy.resolvedIfNoneMatch(
                currentETag: conversationsListETag,
                bypassETag: bypassETag,
                hasCachedConversations: !conversations.isEmpty
            )
            let fetchResult = try await apiClient.fetchConversationsConditional(
                baseURL: url,
                ifNoneMatch: ifNoneMatch,
                excludeArchived: !settings.isDemoMode
            )
            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
            let isNotModified: Bool = {
                if case .notModified = fetchResult { return true }
                return false
            }()
            let decision = fetchCoordinator.completeSuccess(
                seq: fetchSeq,
                isNotModified: isNotModified,
                retryToken: retryToken
            )
            guard decision.shouldApply else {
                if decision.shouldClearSyncingLive && self.isSyncingLive { self.isSyncingLive = false }
                if decision.shouldClearRetrying && self.isRetryingSync { self.isRetryingSync = false }
                if decision.shouldClearLoading && self.isLoading { self.isLoading = false }
                return
            }
            var didMutateAuxiliaryState = false
            let wasSyncVisible = self.isSyncingLive || self.isRetryingSync || self.syncWarningMessage != nil
            if decision.shouldClearSyncingLive && self.isSyncingLive { self.isSyncingLive = false; didMutateAuxiliaryState = true }
            if decision.shouldClearRetrying && self.isRetryingSync { self.isRetryingSync = false; didMutateAuxiliaryState = true }
            let items: [ConversationItem]
            switch fetchResult {
            case .notModified(let etag, let archivedCount):
                if let etag { conversationsListETag = etag }
                if let archivedCount, self.serverArchivedCount != archivedCount { self.serverArchivedCount = archivedCount }
                if self.syncWarningMessage != nil { self.clearSyncWarning() }
                if self.errorMessage != nil { self.errorMessage = nil }
                if decision.shouldClearLoading && self.isLoading { self.isLoading = false }
                self.triggerJustSyncedPillIfNeeded(wasVisible: wasSyncVisible)
                if shouldSyncAuxPrefs {
                    refreshAuxiliaryHomeData(baseURL: settings.serverURL ?? url)
                }
                return
            case .loaded(let loadedItems, let etag, let partialNodes, let archivedCount):
                conversationsListETag = etag
                if let archivedCount {
                    if self.serverArchivedCount != archivedCount {
                        self.serverArchivedCount = archivedCount
                        didMutateAuxiliaryState = true
                    }
                } else {
                    // Full 200 payload without archivedCount means Demo Mode or legacy gateway (<= v1.3.2).
                    if self.serverArchivedCount != nil { self.serverArchivedCount = nil; didMutateAuxiliaryState = true }
                    if self.archivedErrorMessage != nil { self.archivedErrorMessage = nil }
                    if self.archivedHasMore { self.archivedHasMore = false }
                    if !self.archivedCompletedQuery.isEmpty { self.archivedCompletedQuery = "" }
                }
                items = loadedItems
                if !partialNodes.isEmpty {
                    let msg = String(localized: "部分节点响应较慢（\(partialNodes.joined(separator: ", "))），列表可能不完整")
                    self.resetSyncWarningLaunchOnly()
                    if self.syncWarningDetail != nil { self.syncWarningDetail = nil; didMutateAuxiliaryState = true }
                    if self.syncWarningRawError != nil { self.syncWarningRawError = nil; didMutateAuxiliaryState = true }
                    if self.syncWarningUpdatedAtText != nil { self.syncWarningUpdatedAtText = nil; didMutateAuxiliaryState = true }
                    if self.syncWarningMessage != msg { self.syncWarningMessage = msg; didMutateAuxiliaryState = true }
                } else {
                    if self.syncWarningMessage != nil { self.clearSyncWarning(); didMutateAuxiliaryState = true }
                    if wasSyncVisible { didMutateAuxiliaryState = true }
                    self.triggerJustSyncedPillIfNeeded(wasVisible: wasSyncVisible)
                }
            }
            purgeExpiredTombstones()
            let deletedIDs = self.cacheManager.deletedConversationIDsSnapshot()
            let cleaned = items.filter { item in
                !item.isSubagent &&
                !item.isDraft &&
                !self.pendingDeleteCascadeIDs.contains(item.id) &&
                (self.recentlyDeletedIDs[item.id] == nil) &&
                !deletedIDs.contains(item.id)
            }
            let existingMap = Dictionary(self.conversations.map { ($0.id, $0) }, uniquingKeysWith: { _, new in new })
            let enriched = cleaned.map { summary -> ConversationItem in
                let existing = existingMap[summary.id]
                let item = summary.withFallbackOrderingMetadata(from: existing)
                let currentT = item.title.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines)
                if currentT.isEmpty || currentT == "未命名会话" {
                    if let knownTitle = existing?.title, !knownTitle.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).isEmpty, knownTitle != "未命名会话" {
                        return item.withTitle(knownTitle)
                    }
                    if let cachedTitle = self.cacheManager.cachedSessionTitle(for: item.id), !cachedTitle.isEmpty {
                        return item.withTitle(cachedTitle)
                    }
                }
                return item
            }
            let drafts = cacheManager.loadLocalDraftConversations()
            let draftIds = Set(drafts.map(\.id))
            let nonDraftEnriched = applyMuteOverrides(
                applyPinOverrides(
                    applyArchiveOverrides(
                        enriched.filter { !draftIds.contains($0.id) && !$0.isDraft },
                        fetchedAt: fetchStartedAt
                    )
                )
            )
            if anchorAndRegisterVisibleFolders(from: nonDraftEnriched) { didMutateAuxiliaryState = true }
            if GatewayProfileStore.shared.updateActiveSummary(from: nonDraftEnriched) { didMutateAuxiliaryState = true }
            cacheManager.reconcilePinnedConversations(from: nonDraftEnriched)
            let sorted = sortItems(drafts + nonDraftEnriched)
            let all = applyReorderBuffer(sorted: sorted, forceReorder: !isBackgroundPoll || bypassETag)
            let wasLoading = self.isLoading
            if decision.shouldClearLoading && self.isLoading { self.isLoading = false }
            // Keep `conversations` in the same non-animated transaction when loading/sync/summary flags also changed
            // so `ConversationListView`'s NavigationStack never processes split animated + non-animated passes.
            updateConversationsWithAnimation(all, allowAnimation: !didMutateAuxiliaryState && !wasLoading)
            lastNetworkFetchCommitAt = CACurrentMediaTime()
            cacheManager.saveConversations(nonDraftEnriched)
            cacheManager.prewarmSessions(for: all.prefix(15).map(\.id))
            ActivityManager.shared.syncWithConversations(nonDraftEnriched)
            QuotaWidgetStore.shared.publishConversationsFromApp(items: nonDraftEnriched, isDemo: settings.isDemoMode)
            scheduleActiveTasksAutoPrefetch(from: nonDraftEnriched)
            if self.selectedWorkspaceFilter == .archived && self.serverArchivedCount != nil && !isBackgroundPoll {
                Task { @MainActor [weak self] in
                    await self?.loadArchivedConversationsPage(reset: true)
                }
            }
        } catch {
            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
            if ChatViewModel.isCancellationError(error) {
                let decision = fetchCoordinator.completeCancellation(seq: fetchSeq, retryToken: retryToken)
                if decision.shouldClearLoading { self.isLoading = false }
                if decision.shouldClearSyncingLive { self.isSyncingLive = false }
                if decision.shouldClearRetrying { self.isRetryingSync = false }
                return
            }
            var effectiveError: Error = error
            // Auto-failover: if current endpoint failed for the latest fetch, probe candidate endpoints and retry once
            if !settings.isDemoMode,
               fetchCoordinator.shouldAttemptFailover(seq: fetchSeq),
               let elected = await ConnectionManager.shared.probeEndpoints(),
               GatewayRuntimeState.shared.epoch == startEpoch,
               fetchCoordinator.shouldAttemptFailover(seq: fetchSeq),
               let retryURL = URL(string: elected), retryURL != url {
                do {
                    let retryStartedAt = Date()
                    let retryResult = try await apiClient.fetchConversationsConditional(
                        baseURL: retryURL,
                        ifNoneMatch: nil,
                        excludeArchived: !settings.isDemoMode
                    )
                    guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
                    let retryIsNotModified: Bool = {
                        if case .notModified = retryResult { return true }
                        return false
                    }()
                    let decision = fetchCoordinator.completeSuccess(
                        seq: fetchSeq,
                        isNotModified: retryIsNotModified,
                        retryToken: retryToken
                    )
                    guard decision.shouldApply else {
                        if decision.shouldClearSyncingLive && self.isSyncingLive { self.isSyncingLive = false }
                        if decision.shouldClearRetrying && self.isRetryingSync { self.isRetryingSync = false }
                        if decision.shouldClearLoading && self.isLoading { self.isLoading = false }
                        return
                    }
                    let items: [ConversationItem]
                    var retryPartialNodes: [String] = []
                    switch retryResult {
                    case .loaded(let loadedItems, let etag, let partialNodes, let archivedCount):
                        self.conversationsListETag = etag
                        retryPartialNodes = partialNodes
                        if let archivedCount {
                            self.serverArchivedCount = archivedCount
                        } else {
                            self.serverArchivedCount = nil
                            self.archivedErrorMessage = nil
                            self.archivedHasMore = false
                            self.archivedCompletedQuery = ""
                        }
                        items = loadedItems
                    case .notModified(let etag, let archivedCount):
                        if let etag { self.conversationsListETag = etag }
                        if let archivedCount { self.serverArchivedCount = archivedCount }
                        items = self.conversations
                    }
                    purgeExpiredTombstones()
                    let retryDeletedIDs = self.cacheManager.deletedConversationIDsSnapshot()
                    let cleaned = items.filter { item in
                        !item.isSubagent &&
                        !item.isDraft &&
                        !self.pendingDeleteCascadeIDs.contains(item.id) &&
                        (self.recentlyDeletedIDs[item.id] == nil) &&
                        !retryDeletedIDs.contains(item.id)
                    }
                    let existingMap = Dictionary(self.conversations.map { ($0.id, $0) }, uniquingKeysWith: { _, new in new })
                    let enriched = cleaned.map { summary -> ConversationItem in
                        let existing = existingMap[summary.id]
                        let item = summary.withFallbackOrderingMetadata(from: existing)
                        let currentT = item.title.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines)
                        if currentT.isEmpty || currentT == "未命名会话" {
                            if let knownTitle = existing?.title, !knownTitle.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).isEmpty, knownTitle != "未命名会话" {
                                return item.withTitle(knownTitle)
                            }
                            if let cachedTitle = self.cacheManager.cachedSessionTitle(for: item.id), !cachedTitle.isEmpty {
                                return item.withTitle(cachedTitle)
                            }
                        }
                        return item
                    }
                    let drafts = cacheManager.loadLocalDraftConversations()
                    let draftIds = Set(drafts.map(\.id))
                    let nonDraftEnriched = applyMuteOverrides(
                        applyPinOverrides(
                            applyArchiveOverrides(
                                enriched.filter { !draftIds.contains($0.id) && !$0.isDraft },
                                fetchedAt: retryStartedAt
                            )
                        )
                    )
                    anchorAndRegisterVisibleFolders(from: nonDraftEnriched)
                    GatewayProfileStore.shared.updateActiveSummary(from: nonDraftEnriched)
                    let all = drafts + nonDraftEnriched
                    let buffered = applyReorderBuffer(sorted: sortItems(all), forceReorder: !isBackgroundPoll || bypassETag)
                    let wasRetryVisible = self.isSyncingLive || self.isRetryingSync || self.syncWarningMessage != nil
                    if decision.shouldClearLoading { self.isLoading = false }
                    if decision.shouldClearSyncingLive { self.isSyncingLive = false }
                    if decision.shouldClearRetrying { self.isRetryingSync = false }
                    self.errorMessage = nil
                    if !retryPartialNodes.isEmpty {
                        self.resetSyncWarningLaunchOnly()
                        self.syncWarningDetail = nil
                        self.syncWarningRawError = nil
                        self.syncWarningUpdatedAtText = nil
                        self.syncWarningMessage = String(localized: "部分节点响应较慢（\(retryPartialNodes.joined(separator: ", "))），列表可能不完整")
                    } else {
                        self.clearSyncWarning()
                        self.triggerJustSyncedPillIfNeeded(wasVisible: wasRetryVisible)
                    }
                    // Keep failover retry commits in a single non-animated transaction alongside loading/sync flag updates.
                    updateConversationsWithAnimation(buffered, allowAnimation: false)
                    lastNetworkFetchCommitAt = CACurrentMediaTime()
                    cacheManager.saveConversations(nonDraftEnriched)
                    cacheManager.prewarmSessions(for: all.prefix(15).map(\.id))
                    ActivityManager.shared.syncWithConversations(nonDraftEnriched)
                    QuotaWidgetStore.shared.publishConversationsFromApp(items: nonDraftEnriched, isDemo: settings.isDemoMode)
                    scheduleActiveTasksAutoPrefetch(from: nonDraftEnriched)
                    self.lastNotifiedRouteURL = self.normalizedCurrentRouteURL()
                    self.eventsClient.reconnect(onlyIfStarted: true)
                    self.refreshAuxiliaryHomeData(baseURL: retryURL)
                    return
                } catch {
                    effectiveError = error
                }
            }
            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
            if ChatViewModel.isCancellationError(effectiveError) {
                let decision = fetchCoordinator.completeCancellation(seq: fetchSeq, retryToken: retryToken)
                if decision.shouldClearLoading { self.isLoading = false }
                if decision.shouldClearSyncingLive { self.isSyncingLive = false }
                if decision.shouldClearRetrying { self.isRetryingSync = false }
                return
            }
            let decision = fetchCoordinator.completeFailure(
                seq: fetchSeq,
                isBackgroundPoll: isBackgroundPoll,
                retryToken: retryToken
            )
            if decision.shouldSurfaceFailure {
                if conversations.isEmpty {
                    self.errorMessage = effectiveError.localizedDescription
                } else {
                    self.handleCachedSyncFailure(
                        error: effectiveError,
                        startEpoch: startEpoch,
                        isUserInitiated: isUserInitiated
                    )
                }
            }
            if decision.shouldClearLoading { self.isLoading = false }
            if decision.shouldClearSyncingLive { self.isSyncingLive = false }
            if decision.shouldClearRetrying { self.isRetryingSync = false }
            return
        }
        
        refreshAuxiliaryHomeData(baseURL: settings.serverURL ?? url)
    }

    /// Concurrently refreshes secondary home bar data (quota, background tasks, model catalog) without
    /// blocking pull-to-refresh retraction after the conversation list has already updated.
    @MainActor
    func refreshAuxiliaryHomeData(baseURL: URL) {
        Task { @MainActor [weak self] in
            guard let self else { return }
            async let quotas: Void = self.fetchQuotas()
            async let tasks: Void = self.fetchGlobalBackgroundTasks()
            async let catalog: Void = ModelCatalogStore.shared.refreshIfNeeded(settings: self.settings, baseURL: baseURL)
            _ = await (quotas, tasks, catalog)
        }
    }

    @MainActor
    public func updateGlobalBackgroundTasks(_ tasks: [GlobalBackgroundTaskItem], allowAnimation: Bool = true) {
        guard self.globalBackgroundTasks != tasks else { return }
        let wasEmpty = self.globalBackgroundTasks.isEmpty
        let isNowEmpty = tasks.isEmpty
        if allowAnimation && wasEmpty != isNowEmpty {
            withAnimation(.spring(response: 0.42, dampingFraction: 0.72)) {
                self.globalBackgroundTasks = tasks
            }
        } else {
            self.globalBackgroundTasks = tasks
        }
    }

    @MainActor
    public func fetchGlobalBackgroundTasks() async {
        guard settings.isPaired, let url = settings.serverURL else { return }
        let startEpoch = GatewayRuntimeState.shared.epoch
        if let tasks = try? await apiClient.fetchGlobalBackgroundTasks(baseURL: url),
           GatewayRuntimeState.shared.epoch == startEpoch {
            // Avoid starting a `withAnimation` transaction during concurrent `refreshAuxiliaryHomeData`
            // alongside non-animated `fetchQuotas()` writes inside `ConversationListView`'s `NavigationStack`.
            updateGlobalBackgroundTasks(tasks, allowAnimation: false)
        }
    }
    
    @MainActor
    func observeQuotaAccountChange(_ response: CockpitQuotaResponse?, baseURL: URL) {
        let email = response?.currentAccount?.email.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() ?? ""
        guard !email.isEmpty else { return }
        let prev = lastObservedAccountEmail
        lastObservedAccountEmail = email
        if let prev, prev != email {
            Task { @MainActor [weak self] in
                guard let self else { return }
                await ModelCatalogStore.shared.refresh(settings: self.settings, baseURL: baseURL, force: true)
            }
        }
    }
    
    @MainActor
    func rebaselineQuotaEpochIfRegressed(to incomingEpoch: Int64) {
        guard incomingEpoch > 0 else { return }
        let normalized = UInt64(incomingEpoch)
        guard let existing = self.quotaResponse,
              let existingEpoch = existing.accountEpoch,
              normalized < existingEpoch else { return }
        self.quotaResponse = existing.withAccountEpoch(normalized)
        self.quotaStateApplySeq &+= 1
    }

    @MainActor
    @discardableResult
    func applyFetchedQuotaResponse(
        _ fetched: CockpitQuotaResponse,
        fetchedAt: Date = Date(),
        baseURL: URL? = nil,
        allowEpochReset: Bool = false
    ) -> CockpitQuotaResponse {
        let previousEpoch = self.quotaResponse?.accountEpoch
        let outcome = CockpitQuotaResponse.mergeIncoming(
            existing: self.quotaResponse,
            incoming: fetched,
            allowEpochReset: allowEpochReset
        )
        guard outcome.accepted else {
            return outcome.response
        }
        self.quotaResponse = outcome.response
        if !outcome.preservedExistingCurrentAccount || outcome.response.accountEpoch != previousEpoch {
            self.quotaStateApplySeq &+= 1
        }
        if outcome.response.hasDisplayableCurrentAccountQuota && !outcome.preservedExistingCurrentAccount {
            self.lastQuotaFetchTime = fetchedAt
            self.lastEmptyQuotaFetchTime = .distantPast
        } else {
            if !outcome.response.hasDisplayableCurrentAccountQuota {
                self.lastQuotaFetchTime = .distantPast
            }
            self.lastEmptyQuotaFetchTime = fetchedAt
        }
        publishQuotaToWidget()
        if let baseURL, outcome.response.hasDisplayableCurrentAccountQuota && !outcome.preservedExistingCurrentAccount {
            observeQuotaAccountChange(outcome.response, baseURL: baseURL)
        }
        return outcome.response
    }

    @MainActor
    public func fetchQuotas(force: Bool = false) async {
        guard settings.isPaired else { return }
        let now = Date()
        if CockpitQuotaResponse.shouldThrottleQuotaFetch(
            force: force,
            now: now,
            lastValidFetchTime: lastQuotaFetchTime,
            lastEmptyAttemptTime: lastEmptyQuotaFetchTime,
            currentResponse: quotaResponse,
            refreshInterval: quotaRefreshInterval,
            emptyRetryInterval: quotaEmptyRetryInterval
        ) {
            return
        }
        guard let url = settings.serverURL else { return }
        let startEpoch = GatewayRuntimeState.shared.epoch
        let reqApplySeq = self.quotaStateApplySeq
        do {
            let fetched = try await apiClient.fetchCockpitQuotas(baseURL: url)
            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
            applyFetchedQuotaResponse(
                fetched,
                fetchedAt: Date(),
                baseURL: url,
                allowEpochReset: reqApplySeq >= self.quotaStateApplySeq
            )
        } catch {
            // Silently ignore quota fetch error to not disturb chat list
        }
    }

    @MainActor
    public func publishQuotaToWidget() {
        ModelPickerQuotaCache.shared.account = quotaResponse?.currentAccount
        settings.syncWidgetConfiguration(reloadWidget: false)
        let emailMasked = UserDefaults.standard.bool(forKey: "cockpit_email_masked")
        QuotaWidgetStore.shared.publishFromApp(
            response: quotaResponse,
            preferredBucket: settings.selectedQuotaBucket,
            paceCursorEnabled: settings.shouldShowWeeklyPaceCursor,
            isEmailMasked: emailMasked,
            isDemo: settings.isDemoMode
        )
    }

    @MainActor
    public func fetchTokenHistory(force: Bool = false) async {
        guard settings.isPaired else { return }
        guard !isLoadingTokenHistory else { return }
        guard let url = settings.serverURL else { return }
        let startEpoch = GatewayRuntimeState.shared.epoch
        let sessionKey = settings.isDemoMode ? "demo" : (settings.deviceToken ?? "")
        let now = Date()

        // Hydrate cached snapshot on cold start so numbers appear immediately and roll once fresh data arrives.
        var didHydrateFromCache = false
        if tokenHistory == nil && !settings.isDemoMode {
            if let memCached = TokenHistoryCache.shared.history,
               TokenHistoryCache.shared.matchesSessionKey(url.absoluteString) {
                self.tokenHistory = memCached
                didHydrateFromCache = true
            } else if let diskCached = CacheManager.shared.loadTokenHistory() {
                self.tokenHistory = diskCached
                TokenHistoryCache.shared.update(diskCached, sessionKey: url.absoluteString)
                didHydrateFromCache = true
            }
        }

        if !force && tokenHistory != nil && lastTokenHistorySessionKey == sessionKey {
            let elapsed = now.timeIntervalSince(lastTokenHistoryFetchTime)
            if elapsed >= 0 && elapsed < tokenHistoryRefreshInterval {
                return
            }
        }
        isLoadingTokenHistory = true
        defer { isLoadingTokenHistory = false }
        if didHydrateFromCache {
            // Allow SwiftUI to commit the hydrated baseline frame before applying fresh values so odometer rolls cleanly.
            try? await Task.sleep(nanoseconds: 60_000_000)
            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
        }
        do {
            let fetched = try await apiClient.fetchTokenHistory(baseURL: url, force: force)
            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
            self.tokenHistory = fetched
            TokenHistoryCache.shared.update(fetched, sessionKey: url.absoluteString)
            if !settings.isDemoMode {
                CacheManager.shared.saveTokenHistory(fetched)
            }
            self.lastTokenHistoryFetchTime = Date()
            self.lastTokenHistorySessionKey = sessionKey
        } catch {
            // Silently ignore token history error
        }
    }
    
    @MainActor
    public func switchCockpitAccount(id: String) async throws {
        guard let url = settings.serverURL else { return }
        try await apiClient.switchCockpitAccount(baseURL: url, accountId: id)
        await fetchQuotas(force: true)
        Task { @MainActor [weak self] in
            await self?.lazyRefreshCockpitQuotas()
        }
        await ModelCatalogStore.shared.refresh(settings: settings, baseURL: url, force: true)
    }

    @MainActor
    public func claimBankedQuotaReset(resetId: String, requestId: String) async throws -> CockpitQuotaResponse {
        guard let url = settings.serverURL else {
            throw APIError.invalidURL
        }
        let reqApplySeq = self.quotaStateApplySeq
        let updated = try await apiClient.claimBankedQuotaReset(baseURL: url, resetId: resetId, requestId: requestId)
        let applied = applyFetchedQuotaResponse(
            updated,
            baseURL: url,
            allowEpochReset: reqApplySeq >= self.quotaStateApplySeq
        )
        Task {
            await ModelCatalogStore.shared.refresh(settings: settings, baseURL: url, force: true)
        }
        return applied
    }
    
    @MainActor
    public func lazyRefreshCockpitQuotas() async {
        guard !isLazyRefreshingQuotas else { return }
        isLazyRefreshingQuotas = true
        defer { isLazyRefreshingQuotas = false }
        try? await refreshCockpitQuotas(lazy: true)
    }

    @MainActor
    public func refreshCockpitQuotas(lazy: Bool = false) async throws {
        guard let url = settings.serverURL else { return }
        let startEpoch = GatewayRuntimeState.shared.epoch
        let initialUpdatedAt = self.quotaResponse?.updatedAt ?? 0
        
        // 1. Trigger backup refresh on gateway (lazy respects 10-min cooldown; manual runs immediately)
        let reqApplySeq = self.quotaStateApplySeq
        let directRes = try? await apiClient.refreshCockpitQuotas(baseURL: url, lazy: lazy)
        guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
        if let direct = directRes {
            let applied = applyFetchedQuotaResponse(
                direct,
                baseURL: url,
                allowEpochReset: reqApplySeq >= self.quotaStateApplySeq
            )
            // New gateways explicitly return refresh_status; stop immediately unless still in flight.
            if let status = applied.refreshStatus {
                if status != "in_flight" {
                    return
                }
            } else if applied.updatedAt > initialUpdatedAt {
                return
            }
        } else if lazy {
            return
        }
        
        // 2. Poll for updated data if background serial refresh across backup accounts takes > 10s
        let startTime = Date()
        let maxPollSec: TimeInterval = lazy ? 35 : 90
        while Date().timeIntervalSince(startTime) < maxPollSec {
            try await Task.sleep(nanoseconds: 1_500_000_000)
            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
            let pollApplySeq = self.quotaStateApplySeq
            if let res = try? await apiClient.fetchCockpitQuotas(baseURL: url) {
                guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
                if res.updatedAt > initialUpdatedAt &&
                    (res.hasDisplayableCurrentAccountQuota || self.quotaResponse?.hasDisplayableCurrentAccountQuota != true) {
                    applyFetchedQuotaResponse(
                        res,
                        baseURL: url,
                        allowEpochReset: pollApplySeq >= self.quotaStateApplySeq
                    )
                    return
                }
            }
        }
        
        // Final fallback fetch
        guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
        let fallbackApplySeq = self.quotaStateApplySeq
        if let res = try? await apiClient.fetchCockpitQuotas(baseURL: url) {
            guard GatewayRuntimeState.shared.epoch == startEpoch else { return }
            applyFetchedQuotaResponse(
                res,
                baseURL: url,
                allowEpochReset: fallbackApplySeq >= self.quotaStateApplySeq
            )
        }
    }
    
    func markReorderedNow() {
        lastReorderUptime = ProcessInfo.processInfo.systemUptime
        pendingReorderTask?.cancel()
        pendingReorderTask = nil
    }

    static func hasNewUrgentConversationOrGroup(
        previous: [ConversationItem],
        sorted: [ConversationItem]
    ) -> Bool {
        let prevActionIDs = Set(previous.filter { $0.status.needsAction }.map(\.id))
        if sorted.contains(where: { $0.status.needsAction && !prevActionIDs.contains($0.id) }) {
            return true
        }
        let prevWorkingIDs = Set(previous.filter { isActivelyWorking($0) }.map(\.id))
        if sorted.contains(where: { isActivelyWorking($0) && !prevWorkingIDs.contains($0.id) }) {
            return true
        }
        let prevGroups = groupForSorting(previous)
        let prevActionRoots = Set(
            prevGroups
                .filter { $0.root.status.needsAction || $0.branches.contains(where: { $0.status.needsAction }) }
                .map(\.root.id)
        )
        let prevWorkingRoots = Set(
            prevGroups
                .filter { isActivelyWorking($0.root) || $0.branches.contains(where: { isActivelyWorking($0) }) }
                .map(\.root.id)
        )
        let sortedGroups = groupForSorting(sorted)
        return sortedGroups.contains { g in
            let hasAction = g.root.status.needsAction || g.branches.contains(where: { $0.status.needsAction })
            let isWorking = isActivelyWorking(g.root) || g.branches.contains(where: { isActivelyWorking($0) })
            return (hasAction && !prevActionRoots.contains(g.root.id))
                || (isWorking && !prevWorkingRoots.contains(g.root.id))
        }
    }

    static func bufferGroupReorderDuringCooldown(
        previous: [ConversationItem],
        sorted: [ConversationItem]
    ) -> [ConversationItem] {
        let sortedGroups = groupForSorting(sorted)
        let sortedByRootID = Dictionary(sortedGroups.map { ($0.root.id, $0) }, uniquingKeysWith: { first, _ in first })
        let prevRootIDs = groupForSorting(previous).map(\.root.id)
        let prevRootIDSet = Set(prevRootIDs)
        let preserved = prevRootIDs.compactMap { sortedByRootID[$0] }
        let added = sortedGroups.filter { !prevRootIDSet.contains($0.root.id) }

        func groupHasAction(_ g: BranchGroup) -> Bool {
            g.root.status.needsAction || g.branches.contains(where: { $0.status.needsAction })
        }

        func groupIsWorking(_ g: BranchGroup) -> Bool {
            !groupHasAction(g) && (isActivelyWorking(g.root) || g.branches.contains(where: { isActivelyWorking($0) }))
        }

        let orderedGroups =
            (added.filter { $0.root.isPinned } + preserved.filter { $0.root.isPinned }) +
            (added.filter { !$0.root.isPinned && groupHasAction($0) } + preserved.filter { !$0.root.isPinned && groupHasAction($0) }) +
            (added.filter { !$0.root.isPinned && groupIsWorking($0) } + preserved.filter { !$0.root.isPinned && groupIsWorking($0) }) +
            (added.filter { !$0.root.isPinned && !groupHasAction($0) && !groupIsWorking($0) } +
                preserved.filter { !$0.root.isPinned && !groupHasAction($0) && !groupIsWorking($0) })

        var result: [ConversationItem] = []
        result.reserveCapacity(sorted.count)
        for group in orderedGroups {
            result.append(group.root)
            result.append(contentsOf: group.branches)
        }
        return result
    }

    func applyReorderBuffer(sorted: [ConversationItem], forceReorder: Bool) -> [ConversationItem] {
        if settings.conversationListOrder != .recentActivity {
            markReorderedNow()
            return sorted
        }
        let now = ProcessInfo.processInfo.systemUptime
        let hasNewUrgent = Self.hasNewUrgentConversationOrGroup(previous: conversations, sorted: sorted)
        if forceReorder || hasNewUrgent || conversations.isEmpty || lastReorderUptime == 0 || (now - lastReorderUptime) >= Self.reorderCooldownSeconds {
            markReorderedNow()
            return sorted
        }

        let buffered = Self.bufferGroupReorderDuringCooldown(previous: conversations, sorted: sorted)

        let orderChanged = buffered.map(\.id) != sorted.map(\.id)
        if orderChanged {
            if pendingReorderTask == nil {
                let remaining = max(0.05, Self.reorderCooldownSeconds - (now - lastReorderUptime))
                pendingReorderTask = Task { [weak self] in
                    try? await Task.sleep(nanoseconds: UInt64(remaining * 1_000_000_000))
                    guard !Task.isCancelled else { return }
                    self?.flushPendingReorder()
                }
            }
        } else {
            pendingReorderTask?.cancel()
            pendingReorderTask = nil
        }
        return buffered
    }

    public func refreshConversationOrder() {
        pendingReorderTask?.cancel()
        flushPendingReorder()
    }

    func flushPendingReorder() {
        pendingReorderTask = nil
        guard !conversations.isEmpty else { return }
        let sorted = sortItems(conversations)
        lastReorderUptime = ProcessInfo.processInfo.systemUptime
        if sorted.map(\.id) != conversations.map(\.id) {
            updateConversationsWithAnimation(sorted)
            cacheManager.saveConversations(sorted.filter { !$0.isDraft && !$0.isSubagent })
        }
    }

    func updateConversationsWithAnimation(_ newItems: [ConversationItem], allowAnimation: Bool = true) {
        guard self.conversations != newItems else { return }
        let oldIDs = self.conversations.map(\.id)
        let newIDs = newItems.map(\.id)
        if allowAnimation && oldIDs != newIDs && !oldIDs.isEmpty {
            withAnimation(.spring(response: 0.42, dampingFraction: 0.72)) {
                self.conversations = newItems
            }
        } else {
            self.conversations = newItems
        }
    }

}
