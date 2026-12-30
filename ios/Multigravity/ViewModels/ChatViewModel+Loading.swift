import Foundation
import Observation
import os
import UIKit
import SwiftUI

extension ChatViewModel {
    @MainActor
    func rehydratePendingOptimisticSendIfNeeded(for targetCascadeId: String) {
        guard !targetCascadeId.isEmpty,
              let rec = PendingOptimisticSendStore.shared.activeRecord(for: targetCascadeId) else {
            return
        }
        let nonOptimistic = self.messages.filter { !$0.id.hasPrefix("optimistic-") }
        let confirmedMessage = nonOptimistic.last { msg in
            guard msg.sender == .user else { return false }
            if let optClientId = rec.message.clientMessageId, !optClientId.isEmpty,
               msg.clientMessageId == optClientId {
                return true
            }
            if !rec.knownServerMessageIds.contains(msg.id) {
                if let stepIdx = extractStepIndex(from: msg), rec.preSendMaxStepIndex >= 0 {
                    return stepIdx > rec.preSendMaxStepIndex
                }
                return true
            }
            return false
        }
        if let confirmedMessage {
            let elapsed = rec.deliveredAt.map { Date().timeIntervalSince($0) } ?? Date().timeIntervalSince(rec.sentAt)
            let hold = max(1.6, 3.5 - elapsed)
            setMessageDeliveryStatus(nil, forKeys: [rec.message.id])
            setMessageDeliveryStatus(.delivered, forKeys: deliveryKeys(for: confirmedMessage), autoClearAfter: hold)
            PendingOptimisticSendStore.shared.clear(cascadeId: targetCascadeId, messageId: rec.message.id)
            return
        }
        self.pendingOptimisticMessageId = rec.message.id
        self.preSendMaxStepIndex = rec.preSendMaxStepIndex
        self.knownServerMessageIds = rec.knownServerMessageIds
        self.isAwaitingResponse = (rec.deliveryStatus != .confirming)
        self.awaitingResponseSince = rec.sentAt
        self.isRunning = (rec.deliveryStatus != .confirming)
        self.lastLocalSendAt = rec.sentAt
        self.setMessageDeliveryStatus(rec.deliveryStatus, forKeys: deliveryKeys(for: rec.message))
        if !self.messages.contains(where: { $0.id == rec.message.id }) {
            self.messages.append(rec.message)
        }
    }

    /// Both init and performLoadMessages can win the asynchronous disk read.
    /// Publish freshness alongside the cached rows, before their first render.
    private func updateEntryCacheFreshness(_ cached: CachedChatSession) {
        guard !hasDeliveredFirstLiveSyncTick else { return }
        isEntryCacheKnownStale = !cached.messages.isEmpty && ChatScrollBottomPolicy.isCachedSnapshotKnownStale(
            expectedStepCount: expectedStepCountOnEntry,
            cachedStepCount: cached.stepCount,
            expectedIsRunning: initialConversationStatus?.isRunning == true,
            cachedIsRunning: Self.isRunningCascadeStatus(cached.status)
        )
    }

    func applyCachedSessionSnapshot(
        _ cached: CachedChatSession,
        cascadeId: String,
        resolvedCacheManager: CacheManager
    ) {
        updateEntryCacheFreshness(cached)
        if let ws = cached.workspaceName, !ws.isEmpty, ws != "Chat" {
            self.workspaceName = ws
        }
        let healed = self.sanitizeMessageOrder(cached.messages)
        self.isSuppressingTurnCountSync = true
        if let outline = cached.turnOutline, !outline.isEmpty {
            self.turnOutline = outline
        }
        self.messages = healed
        self.isSuppressingTurnCountSync = false
        self.syncTurnsCountIfNeeded()
        if !healed.isEmpty {
            self.isLoading = false
        }
        self.duration = cached.duration
        self.stepCount = cached.stepCount
        self.totalTools = cached.totalTools
        let hasEarliest = healed.contains(where: { self.extractStepIndex(from: $0) == 0 })
        self.hasMore = hasEarliest ? false : cached.hasMore
        self.nextOffset = hasEarliest ? 0 : cached.nextOffset
        self.isRunning = Self.isRunningCascadeStatus(cached.status)
        let lastUserIdx = healed.lastIndex(where: { $0.isUser }) ?? -1
        let latestTurn = lastUserIdx >= 0 ? healed.suffix(from: lastUserIdx + 1) : healed[...]
        let latestEndedInError = latestTurn.last?.isError == true
        self.hasError = (cached.status == "CASCADE_RUN_STATUS_ERROR" || (!self.isRunning && latestEndedInError))
        if self.hasError {
            self.trajectoryErrorMessage = latestTurn.last(where: { $0.isError })?.content
        }
        self.cascadeConfigRaw = cached.cascadeConfigRaw
        self.canProceed = cached.canProceed ?? false
        self.proceedArtifactUri = cached.proceedArtifactUri
        self.pendingInteraction = cached.pendingInteraction
        self.runningTasks = cached.runningTasks ?? []
        if let subs = cached.subagents {
            self.subagents = subs
        }
        if let cm = cached.contextMeter {
            self.contextMeter = cm
        }
        self.activeFocus = cached.activeFocus
        self.activeFocusStartedAt = cached.activeFocusStartedAt
        self.activePlan = cached.activePlan
        if let swarm = cached.swarmBrief {
            self.swarmBrief = swarm
        }
        if let hasGit = cached.hasGitChanges {
            self.hasGitChanges = hasGit
        }
        if let hasUncommitted = cached.hasUncommittedFiles {
            self.hasUncommittedFiles = hasUncommitted
        }
        if let chipLabel = cached.gitChipLabel, !chipLabel.isEmpty {
            self.gitChipLabel = chipLabel
        }
        if let hasSess = cached.hasSessionChanges {
            self.hasSessionChanges = hasSess
        }
        if let ep = cached.historyEpoch, !ep.isEmpty {
            self.historyEpoch = ep
        }
        if let origin = cached.branchOrigin {
            self.branchOrigin = origin
        }
        if let sides = cached.sideQuestions {
            self.sideQuestions = sides
        }
        let userMsgs = healed.filter { $0.isUser }
        self.queuedMessages = (cached.queuedMessages ?? []).filter { qm in
            Self.isUserQueuedItem(qm) && !Self.isQueuedItemInMessages(qm, userMessages: userMsgs)
        }
        self.knownServerMessageIds = Set(healed.map(\.id))
        self.rehydratePendingOptimisticSendIfNeeded(for: cascadeId)
        if let cachedTitle = cached.title?.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines), !cachedTitle.isEmpty, cachedTitle != "未命名会话" {
            self.currentTitle = cachedTitle
            resolvedCacheManager.updateConversationTitle(cascadeId: cascadeId, newTitle: cachedTitle)
        } else if self.currentTitle == "未命名会话" || self.currentTitle.isEmpty {
            if let firstUserMsg = healed.first(where: { $0.isUser }),
               let prompt = firstUserMsg.content.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).components(separatedBy: CharacterSet.newlines).first(where: { !$0.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).isEmpty }) {
                let derived = String(prompt.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).prefix(36))
                if !derived.isEmpty {
                    self.currentTitle = derived
                    resolvedCacheManager.updateConversationTitle(cascadeId: cascadeId, newTitle: derived)
                }
            }
        }
        if healed.count != cached.messages.count || healed.map(\.id) != cached.messages.map(\.id) {
            resolvedCacheManager.saveSession(CachedChatSession(
                cascadeId: cached.cascadeId,
                status: cached.status,
                duration: cached.duration,
                stepCount: cached.stepCount,
                totalTools: cached.totalTools,
                hasMore: self.hasMore,
                nextOffset: self.nextOffset,
                messages: healed,
                turnOutline: self.turnOutline.isEmpty ? cached.turnOutline : self.turnOutline,
                title: self.currentTitle,
                cascadeConfigRaw: cached.cascadeConfigRaw,
                canProceed: cached.canProceed,
                proceedArtifactUri: cached.proceedArtifactUri,
                pendingInteraction: cached.pendingInteraction,
                queuedMessages: cached.queuedMessages,
                runningTasks: cached.runningTasks,
                workspaceName: cached.workspaceName,
                savedAt: cached.savedAt
            ))
        }
    }
    
    @MainActor
    func saveEmptySessionToCache(force: Bool = false) {
        guard !self.cascadeId.isEmpty else { return }
        if !force {
            // Guard against transient empty init/error/reconnect wiping previously loaded messages from disk cache.
            if self.hasError || self.trajectoryErrorMessage != nil || self.isSyncingLive || self.isRetryingSync {
                return
            }
            if !self.messages.isEmpty || self.stepCount > 0 {
                return
            }
            if let existing = self.cacheManager.loadMemoryCachedSession(for: self.cascadeId),
               !existing.messages.isEmpty,
               !self.isNewConversation {
                return
            }
        }
        let emptyTitle = self.emptyConversationTitle
        self.cacheManager.recordConversationTouch(cascadeId: self.cascadeId)
        self.cacheManager.updateConversationTitle(cascadeId: self.cascadeId, newTitle: emptyTitle)
        self.cacheManager.upsertConversation(ConversationItem(
            id: self.cascadeId,
            title: emptyTitle,
            status: .idle,
            stepCount: 0,
            workspaceName: self.workspaceName,
            lastModified: Date()
        ))
        self.cacheManager.saveSession(CachedChatSession(
            cascadeId: self.cascadeId,
            status: "CASCADE_RUN_STATUS_IDLE",
            duration: String(localized: "0秒"),
            stepCount: 0,
            totalTools: 0,
            hasMore: false,
            nextOffset: 0,
            messages: [],
            title: emptyTitle,
            cascadeConfigRaw: self.cascadeConfigRaw,
            canProceed: false,
            proceedArtifactUri: nil,
            pendingInteraction: nil,
            queuedMessages: [],
            runningTasks: [],
            workspaceName: self.workspaceName
        ))
    }
    
    @MainActor
    func cancelActiveLoadMessages() {
        activeLoadMessagesSeq &+= 1
        activeLoadMessagesTask?.cancel()
        activeLoadMessagesTask = nil
        activeLoadMessagesCascadeId = nil
        activeLoadMessagesStartedAt = 0
        pendingLoadMessagesFollowUp = nil
        if isLoading {
            isLoading = false
        }
        if isSyncingLive {
            isSyncingLive = false
        }
    }

    @MainActor
    public func loadMessages(isBackgroundPoll: Bool = false) async {
        guard !cascadeId.isEmpty else { return }
        let targetCascadeId = cascadeId
        let coalesceWindowSec: TimeInterval = 0.35

        while let existing = activeLoadMessagesTask, activeLoadMessagesCascadeId == targetCascadeId {
            let elapsed = ProcessInfo.processInfo.systemUptime - activeLoadMessagesStartedAt
            // Coalesce overlapping entry/activation fetches launched within a brief window
            // when the in-flight request already satisfies our foreground/background priority.
            if elapsed < coalesceWindowSec && (isBackgroundPoll || !activeLoadMessagesIsPoll) {
                await existing.value
                return
            }
            // Otherwise record a single trailing refresh so post-mutation or pull-to-refresh
            // callers never settle for an older in-flight snapshot.
            if let queued = pendingLoadMessagesFollowUp, queued.cascadeId == targetCascadeId {
                pendingLoadMessagesFollowUp = (cascadeId: targetCascadeId, isPoll: queued.isPoll && isBackgroundPoll)
            } else {
                pendingLoadMessagesFollowUp = (cascadeId: targetCascadeId, isPoll: isBackgroundPoll)
            }
            let awaitedSeq = activeLoadMessagesSeq
            await existing.value
            guard !Task.isCancelled, cascadeId == targetCascadeId else { return }
            // Defensive guard: never spin synchronously on an already-completed Task.value if the
            // slot somehow still references `existing`.
            if activeLoadMessagesSeq == awaitedSeq, activeLoadMessagesTask == existing {
                activeLoadMessagesTask = nil
                activeLoadMessagesCascadeId = nil
                activeLoadMessagesStartedAt = 0
                break
            }
        }

        guard !Task.isCancelled, cascadeId == targetCascadeId else { return }
        let effectiveIsPoll: Bool
        if let queued = pendingLoadMessagesFollowUp, queued.cascadeId == targetCascadeId {
            pendingLoadMessagesFollowUp = nil
            effectiveIsPoll = queued.isPoll && isBackgroundPoll
        } else {
            effectiveIsPoll = isBackgroundPoll
        }

        activeLoadMessagesSeq &+= 1
        let seq = activeLoadMessagesSeq
        activeLoadMessagesCascadeId = targetCascadeId
        activeLoadMessagesIsPoll = effectiveIsPoll
        activeLoadMessagesStartedAt = ProcessInfo.processInfo.systemUptime
        let task: Task<Void, Never> = Task { @MainActor [weak self] in
            guard let self else { return }
            // Clear the active slot *inside* `task` before it completes and wakes waiters.
            // Swift Task completion wakes waiters in LIFO order, so clearing in the outer
            // caller's defer lets a trailing waiter resume first and busy-spin on `existing.value`
            // (which returns without suspending once completed), starving the MainActor into 0x8BADF00D.
            defer {
                if self.activeLoadMessagesSeq == seq {
                    self.activeLoadMessagesTask = nil
                    self.activeLoadMessagesCascadeId = nil
                    self.activeLoadMessagesStartedAt = 0
                }
            }
            await self.performLoadMessages(isBackgroundPoll: effectiveIsPoll)
        }
        activeLoadMessagesTask = task
        await task.value
    }

    @MainActor
    func performLoadMessages(isBackgroundPoll: Bool) async {
        guard !cascadeId.isEmpty else { return }
        if (self.workspaceName.isEmpty || self.workspaceName == "Chat") && !cascadeId.isEmpty {
            if let conv = cacheManager.loadConversations().first(where: { $0.id == cascadeId }),
               !conv.workspaceName.isEmpty, conv.workspaceName != "Chat" {
                self.workspaceName = conv.workspaceName
            }
        }
        // Fallback to cache if messages empty (loaded off MainActor via ioQueue)
        if messages.isEmpty, !hasDeliveredFirstLiveSyncTick,
           let cached = await cacheManager.loadSessionAsync(for: cascadeId),
           cached.cascadeId == cascadeId, messages.isEmpty, !hasDeliveredFirstLiveSyncTick {
            updateEntryCacheFreshness(cached)
            if let ws = cached.workspaceName, !ws.isEmpty, ws != "Chat" {
                self.workspaceName = ws
            }
            let healed = self.sanitizeMessageOrder(cached.messages)
            self.isSuppressingTurnCountSync = true
            if let outline = cached.turnOutline, !outline.isEmpty {
                self.turnOutline = outline
            }
            self.messages = healed
            self.isSuppressingTurnCountSync = false
            self.syncTurnsCountIfNeeded()
            self.duration = cached.duration
            self.stepCount = cached.stepCount
            self.totalTools = cached.totalTools
            let hasEarliest = healed.contains(where: { self.extractStepIndex(from: $0) == 0 })
            self.hasMore = hasEarliest ? false : cached.hasMore
            self.nextOffset = hasEarliest ? 0 : cached.nextOffset
            self.isRunning = Self.isRunningCascadeStatus(cached.status)
            self.cascadeConfigRaw = cached.cascadeConfigRaw
            self.canProceed = false
            self.proceedArtifactUri = nil
            self.pendingInteraction = cached.pendingInteraction
            if let origin = cached.branchOrigin {
                self.branchOrigin = origin
            }
            if let sides = cached.sideQuestions {
                self.sideQuestions = sides
            }
            let userMsgs = healed.filter { $0.isUser }
            self.queuedMessages = (cached.queuedMessages ?? []).filter { qm in
                Self.isUserQueuedItem(qm) && !Self.isQueuedItemInMessages(qm, userMessages: userMsgs)
            }
            self.runningTasks = cached.runningTasks ?? []
            self.historyEpoch = cached.historyEpoch
            self.knownServerMessageIds = Set(healed.map(\.id))
            if healed.count != cached.messages.count || healed.map(\.id) != cached.messages.map(\.id) {
                self.cacheManager.saveSession(CachedChatSession(
                    cascadeId: cached.cascadeId,
                    status: cached.status,
                    duration: cached.duration,
                    stepCount: cached.stepCount,
                    totalTools: cached.totalTools,
                    hasMore: self.hasMore,
                    nextOffset: self.nextOffset,
                    messages: healed,
                    title: cached.title,
                    cascadeConfigRaw: cached.cascadeConfigRaw,
                    canProceed: cached.canProceed,
                    proceedArtifactUri: cached.proceedArtifactUri,
                    pendingInteraction: cached.pendingInteraction,
                    queuedMessages: cached.queuedMessages,
                    runningTasks: cached.runningTasks,
                    workspaceName: cached.workspaceName,
                    savedAt: cached.savedAt
                ))
            }
        }
        
        guard let url = settings.serverURL else {
            self.isLoading = false
            if messages.isEmpty {
                errorMessage = String(localized: "未配置服务器地址")
            }
            return
        }
        
        if !isBackgroundPoll && messages.isEmpty && !isNewConversation {
            isLoading = true
            loadingProgressPercent = max(loadingProgressPercent, 14)
        } else if !messages.isEmpty && !isNewConversation && !hasActiveSendDelivery && (!isBackgroundPoll || isShowingCachedMessages || syncFailureWhileCached) {
            isShowingCachedMessages = true
            isSyncingLive = true
        } else if hasActiveSendDelivery {
            isShowingCachedMessages = false
            isSyncingLive = false
        }
        deferredCachedPillTask?.cancel()
        deferredCachedPillTask = nil
        errorMessage = nil
        syncFailureWhileCached = false
        
        let startEpoch = GatewayRuntimeState.shared.epoch
        let targetCascadeId = self.cascadeId
        do {
            // Incremental tail catch-up: when full history prefix is already cached locally with a valid
            // historyEpoch, request only the delta after our known message count + tail anchor ID.
            let nonOptimisticMessages = self.messages.filter { $0.id != self.pendingOptimisticMessageId && !$0.id.hasPrefix("optimistic-") }
            let nonOptimisticCount = nonOptimisticMessages.count
            let lastConfirmedId = nonOptimisticMessages.last?.id
            let useIncremental = !self.hasMore && nonOptimisticCount > 0 && self.historyEpoch != nil && self.pendingOptimisticMessageId == nil
            let startedDuringEntry = !hasDeliveredFirstLiveSyncTick
            var result = try await apiClient.fetchMessages(
                cascadeId: targetCascadeId,
                limit: 15,
                offset: nil,
                afterOffset: useIncremental ? nonOptimisticCount : nil,
                knownEpoch: useIncremental ? self.historyEpoch : nil,
                lastMessageId: useIncremental ? lastConfirmedId : nil,
                baseURL: url
            )
            guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch, self.cascadeId == targetCascadeId else {
                self.isLoading = false
                self.isSyncingLive = false
                return
            }
            let isLagging = startedDuringEntry && ChatScrollBottomPolicy.isBehindUnreadEntry(
                isUnread: isUnreadOnEntry, expectedSteps: expectedStepCountOnEntry,
                incomingSteps: result.totalSteps, isReset: result.truncated
            )
            if isLagging && hasDeliveredFirstLiveSyncTick && stepCount >= expectedStepCountOnEntry {
                // The concurrent WS already delivered the reply. Don't let an
                // older HTTP request replace it or roll back its history epoch.
                isLoading = false
                return
            }
            if let ep = result.historyEpoch, !ep.isEmpty {
                self.historyEpoch = ep
            }
            let wasSyncPillVisible = self.isSyncingLive || self.isShowingCachedMessages || self.syncFailureWhileCached || self.isRetryingSync
            self.markLiveSyncCompleted(wasVisible: wasSyncPillVisible && !isLagging)
            let clientMaxStep = self.messages.compactMap { self.extractStepIndex(from: $0) }.max() ?? -1
            let serverMaxStep = result.messages.compactMap { self.extractStepIndex(from: $0) }.max() ?? -1
            if !self.messages.isEmpty && self.shouldIgnoreStaleStepRegression(
                incomingMaxStep: serverMaxStep,
                clientMaxStep: clientMaxStep,
                allowExplicitReset: !isBackgroundPoll
            ) {
                self.isLoading = false
                return
            }
            if let configRaw = result.cascadeConfigRaw, !configRaw.isEmpty {
                self.cascadeConfigRaw = configRaw
                if self.hasUserManuallySelectedModel {
                    self.updateCascadeConfigRawModel(self.activeModelEnum, modelName: self.activeModel)
                }
            }
            ModelCatalogStore.shared.updateDesktopActiveModel(result.desktopActiveModel, name: result.desktopActiveModelName)
            let isDraft = self.isDraftConversation
            let hasSessionModel = result.activeModel?.isEmpty == false
            if hasSessionModel {
                self.hasResolvedSessionModel = true
            }
            let alignedModel = hasSessionModel
                ? result.activeModel
                : (!isDraft ? result.desktopActiveModel : nil)
            let alignedName = hasSessionModel
                ? result.activeModelName
                : (!isDraft ? result.desktopActiveModelName : nil)
            if let alignedModel, !alignedModel.isEmpty {
                // User manual model selection is authoritative and must not be overwritten by background polling
                if !self.hasUserManuallySelectedModel && !isBackgroundPoll {
                    self.syncModel(from: alignedModel)
                }
            }
            if !self.hasUserManuallySelectedModel && !isBackgroundPoll,
               let name = alignedName, !name.isEmpty,
               alignedModel == nil || self.activeModel.caseInsensitiveCompare(alignedModel!) == .orderedSame {
                self.activeModelName = name
            }
            if let started = result.startedAt, !started.isEmpty { self.startedAt = started }
            if let cm = result.contextMeter { self.contextMeter = cm }
            if let swarm = result.swarm {
                self.swarmBrief = swarm
            } else if !isBackgroundPoll {
                self.swarmBrief = nil
            }
            if let subagents = result.subagents {
                if self.subagents != subagents { self.subagents = subagents }
            }
            let newParent = result.parentConversationId?.trimmingCharacters(in: .whitespacesAndNewlines)
            if let newParent, !newParent.isEmpty {
                self.parentConversationId = newParent
            } else if !isBackgroundPoll && result.parentConversationId != nil {
                self.parentConversationId = nil
            }
            if let role = result.subagentRole {
                self.subagentRole = role
            }
            if let model = result.subagentModel?.trimmingCharacters(in: .whitespacesAndNewlines), !model.isEmpty {
                if self.subagentModel != model { self.subagentModel = model }
            }
            let incomingSuggestions = result.suggestedResponses ?? []
            if self.suggestedResponses != incomingSuggestions {
                self.suggestedResponses = incomingSuggestions
                if self.dismissedPredictedSuggestion != incomingSuggestions.first {
                    self.dismissedPredictedSuggestion = nil
                }
            }
            self.suggestedResponseSource = result.suggestedResponseSource ?? (incomingSuggestions.isEmpty ? "" : "native")
            self.activeFocus = result.activeFocus
            self.activeFocusStartedAt = result.activeFocusStartedAt
            self.activePlan = result.activePlan
            if let origin = result.branchOrigin {
                if self.branchOrigin != origin {
                    self.branchOrigin = origin
                }
            } else if result.totalSteps > 0 || !result.messages.isEmpty {
                if self.branchOrigin != nil {
                    self.branchOrigin = nil
                }
            }
            let incomingSides = result.sideQuestions ?? []
            if self.sideQuestions != incomingSides {
                self.sideQuestions = incomingSides
            }
            let incomingCIRuns = result.ciRuns ?? []
            if self.ciRuns != incomingCIRuns {
                self.ciRuns = incomingCIRuns
            }
            
            if let outline = result.turnOutline {
                if self.turnOutline != outline {
                    self.turnOutline = outline
                }
            }
            if result.isScheduledTask == true && !self.isScheduledTask {
                self.isScheduledTask = true
            }
            
            if result.messages.isEmpty {
                if self.pendingOptimisticMessageId == nil {
                    withAnimation(.easeInOut(duration: 0.2)) {
                        self.messages = []
                        self.turnOutline = []
                        self.knownServerMessageIds = []
                        self.hasMore = false
                        self.nextOffset = 0
                        self.stepCount = 0
                        self.totalTools = 0
                        self.duration = String(localized: "0秒")
                        self.isNewConversation = true
                        self.currentTitle = self.emptyConversationTitle
                    }
                    self.saveEmptySessionToCache()
                }
            } else {
                if let title = result.title?.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines), !title.isEmpty, title != "未命名会话" {
                    if self.currentTitle != title {
                        withAnimation(.easeInOut(duration: 0.25)) {
                            self.currentTitle = title
                        }
                        self.cacheManager.updateConversationTitle(cascadeId: self.cascadeId, newTitle: title)
                    }
                }
                
                let isTruncatedOrReverted = result.truncated || (serverMaxStep < clientMaxStep && !result.incremental)
                
                let shouldMergePath =
                    (result.incremental && !result.truncated && !self.messages.isEmpty)
                    || ((isBackgroundPoll || self.pendingOptimisticMessageId != nil) && !self.messages.isEmpty && !isTruncatedOrReverted)
                    || (!self.messages.isEmpty && self.messages.count > result.messages.count && !isTruncatedOrReverted)
                
                if shouldMergePath {
                    let didDisjointReset = self.mergeIncomingMessages(result.messages)
                    let confirmedAfterMerge = self.messages.filter { $0.id != self.pendingOptimisticMessageId && !$0.id.hasPrefix("optimistic-") }
                    let errorCountAfterMerge = confirmedAfterMerge.filter(\.isError).count
                    let hasStepZero = confirmedAfterMerge.contains(where: { self.extractStepIndex(from: $0) == 0 })
                    let isCorruptedCache = didDisjointReset || ChatMessageMergePolicy.shouldResetCorruptedCache(
                        confirmedCount: confirmedAfterMerge.count,
                        hasMore: didDisjointReset ? result.hasMore : self.hasMore,
                        nextOffset: didDisjointReset ? result.nextOffset : self.nextOffset,
                        serverTotalMessages: result.totalMessages,
                        errorMessageCount: errorCountAfterMerge,
                        hasActiveRevertFloor: self.revertedStepFloor != nil,
                        hasPendingOptimistic: self.pendingOptimisticMessageId != nil,
                        isLoadingOlder: self.isLoadingOlder
                    )
                    if isCorruptedCache {
                        if result.incremental && result.messages.count < min(15, result.totalMessages) {
                            // Older gateway without `lastMessageId` returned a tiny incremental slice on a drifted cache:
                            // perform one clean non-incremental tail fetch to self-heal without clearing cache manually.
                            if let fresh = try? await apiClient.fetchMessages(
                                cascadeId: targetCascadeId,
                                limit: 15,
                                offset: nil,
                                afterOffset: nil,
                                knownEpoch: nil,
                                lastMessageId: nil,
                                baseURL: url
                            ), GatewayRuntimeState.shared.epoch == startEpoch, self.cascadeId == targetCascadeId, !fresh.messages.isEmpty {
                                result = fresh
                                if let ep = fresh.historyEpoch, !ep.isEmpty {
                                    self.historyEpoch = ep
                                }
                                if let outline = fresh.turnOutline, self.turnOutline != outline {
                                    self.turnOutline = outline
                                }
                                self.applySnapshotMessages(
                                    fresh.messages,
                                    hasMore: fresh.hasMore,
                                    nextOffset: fresh.nextOffset
                                )
                            } else {
                                self.applySnapshotMessages(
                                    result.messages,
                                    hasMore: result.hasMore,
                                    nextOffset: result.nextOffset
                                )
                            }
                        } else {
                            self.applySnapshotMessages(
                                result.messages,
                                hasMore: result.hasMore,
                                nextOffset: result.nextOffset
                            )
                        }
                    } else if ChatMessageMergePolicy.shouldClearHasMoreForEarliestStep(
                        containsStepZero: hasStepZero,
                        confirmedCount: confirmedAfterMerge.count,
                        serverTotalMessages: result.totalMessages,
                        errorMessageCount: errorCountAfterMerge
                    ) {
                        self.hasMore = false
                        self.nextOffset = 0
                    }
                } else {
                    self.applySnapshotMessages(
                        result.messages,
                        hasMore: result.hasMore,
                        nextOffset: result.nextOffset
                    )
                }
            }
            
            if self.currentTitle == "未命名会话" || self.currentTitle.isEmpty {
                if let firstUserMsg = self.messages.first(where: { $0.isUser }),
                   let prompt = firstUserMsg.content.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).components(separatedBy: CharacterSet.newlines).first(where: { !$0.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).isEmpty }) {
                    let derived = String(prompt.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).prefix(36))
                    if !derived.isEmpty {
                        withAnimation(.easeInOut(duration: 0.25)) {
                            self.currentTitle = derived
                        }
                        self.cacheManager.updateConversationTitle(cascadeId: self.cascadeId, newTitle: derived)
                    }
                }
            }
            
            self.stepCount = result.totalSteps
            self.totalTools = result.totalTools
            self.duration = result.duration
            self.isLoading = false
            
            let previouslyRunning = self.isRunning
            let wasAwaiting = self.isAwaitingResponse
            let lastUserIdx = self.messages.lastIndex(where: { $0.isUser }) ?? -1
            let latestTurn = lastUserIdx >= 0 ? self.messages.suffix(from: lastUserIdx + 1) : self.messages[...]
            let latestEndedInError = latestTurn.last?.isError == true
            
            let isTrajectoryError: Bool
            let hasActiveIncomingInteraction = (result.pendingInteraction != nil) && !result.interactionDismissed
            if Self.isRunningCascadeStatus(result.status) {
                self.isRunning = true
                self.hasError = false
                self.trajectoryErrorMessage = nil
                isTrajectoryError = false
            } else {
                isTrajectoryError = result.hasError || result.status == "CASCADE_RUN_STATUS_ERROR" || (latestEndedInError && !hasActiveIncomingInteraction)
                self.hasError = isTrajectoryError
                if isTrajectoryError {
                    self.trajectoryErrorMessage = result.errorMessage ?? latestTurn.last(where: { $0.isError })?.content
                    self.isRunning = false
                    self.isAwaitingResponse = false
                    self.awaitingResponseSince = nil
                } else if !self.isAwaitingResponse {
                    self.isRunning = false
                }
            }
            
            let staleAttentionFrame = self.shouldIgnoreStaleAttentionFrame(
                incomingRev: result.attentionRev,
                incomingSteps: result.totalSteps
            )
            if result.errorDismissed || !staleAttentionFrame {
                if self.errorDismissed != result.errorDismissed {
                    self.errorDismissed = result.errorDismissed
                }
            }
            if result.interactionDismissed || !staleAttentionFrame || result.pendingInteraction == nil {
                if self.interactionDismissed != result.interactionDismissed {
                    self.interactionDismissed = result.interactionDismissed
                }
            }

            if !self.isRunning && !self.isAwaitingResponse {
                let incomingProceedDismissed = result.proceedDismissed || activityManager.isProceedDismissed(cascadeId: cascadeId, stepCount: result.totalSteps)
                if incomingProceedDismissed || !staleAttentionFrame {
                    self.proceedDismissed = incomingProceedDismissed
                }
                self.updateProceedState(canProceed: result.canProceed && !self.proceedDismissed, artifactUri: result.proceedArtifactUri)
            } else {
                self.proceedDismissed = false
                self.updateProceedState(canProceed: false, artifactUri: nil)
            }
            
            // Trust gateway-filtered pendingInteraction independently of isRunning so
            // WAITING_FOR_USER / BUSY / non-RUNNING waiting frames never wipe active approval cards.
            if !self.interactionDismissed && !isTrajectoryError {
                self.pendingInteraction = result.pendingInteraction
            } else {
                self.pendingInteraction = nil
            }
            
            self.syncQueuedMessages(serverQueue: result.queuedMessages)
            self.syncScheduledMessages(result.scheduledMessages)
            if let ds = result.deliveryStrategy, !ds.isEmpty {
                let norm = (ds == "immediate") ? "immediate" : "queue"
                self.serverMessageDeliveryStrategy = norm
                if settings.messageDeliveryStrategy != norm {
                    settings.messageDeliveryStrategy = norm
                }
            }
            if let mqe = result.managedQueueEnabled {
                self.serverManagedQueueEnabled = mqe
                if settings.managedQueueMergeEnabled != mqe {
                    settings.managedQueueMergeEnabled = mqe
                }
            }
            if let qm = result.queueMode, !qm.isEmpty, self.queueDeliveryMode != qm {
                self.queueDeliveryMode = qm
            }
            
            self.runningTasks = result.runningTasks
            
            // Persist latest state to cache (excluding temporary optimistic message)
            let toCache = self.messages.filter { $0.id != self.pendingOptimisticMessageId && !$0.id.hasPrefix("optimistic-") }
            cacheManager.saveSession(CachedChatSession(
                cascadeId: cascadeId,
                status: isTrajectoryError ? "CASCADE_RUN_STATUS_ERROR" : result.status,
                duration: result.duration,
                stepCount: result.totalSteps,
                totalTools: result.totalTools,
                hasMore: self.hasMore,
                nextOffset: self.nextOffset,
                messages: toCache,
                turnOutline: self.turnOutline.isEmpty ? nil : self.turnOutline,
                title: self.currentTitle,
                cascadeConfigRaw: self.cascadeConfigRaw,
                canProceed: self.canProceed,
                proceedArtifactUri: self.proceedArtifactUri,
                pendingInteraction: self.pendingInteraction,
                queuedMessages: self.queuedMessages,
                runningTasks: self.runningTasks,
                subagents: self.subagents,
                contextMeter: self.contextMeter,
                activeFocus: self.activeFocus,
                activeFocusStartedAt: self.activeFocusStartedAt,
                activePlan: self.activePlan,
                swarmBrief: self.swarmBrief,
                hasGitChanges: self.hasGitChanges,
                hasUncommittedFiles: self.hasUncommittedFiles,
                gitChipLabel: self.gitChipLabel,
                hasSessionChanges: self.hasSessionChanges,
                workspaceName: self.workspaceName,
                branchOrigin: self.branchOrigin,
                sideQuestions: self.sideQuestions.isEmpty ? nil : self.sideQuestions,
                historyEpoch: self.historyEpoch
            ))
            if self.pendingOptimisticMessageId == nil {
                self.knownServerMessageIds = Set(toCache.map(\.id))
            }
            
            let convStatus: ConversationItem.ConversationStatus = {
                if self.hasError {
                    return .error
                } else if (self.canProceed && !self.proceedDismissed) || self.pendingInteraction != nil {
                    return .action
                } else if self.isRunning || self.runningTasks.hasBlockingTasks {
                    return .running
                } else {
                    return .idle
                }
            }()
            self.initialConversationStatus = convStatus
            cacheManager.updateConversationStatus(cascadeId: cascadeId, status: convStatus)
            recordEntrySnapshot(isLagging: isLagging, isForegroundFetch: !isBackgroundPoll)
            
            // If awaiting response, check if agent has completed response
            if self.isAwaitingResponse && !isTrajectoryError {
                // If optimistic user message has not been incorporated by server yet, keep awaiting!
                if self.pendingOptimisticMessageId != nil {
                    // Server has not acknowledged user message yet; keep awaiting
                } else if let lastUserIdx = self.messages.lastIndex(where: { $0.sender == .user }) {
                    // Check if an agent response exists strictly AFTER the latest user message
                    let subsequent = self.messages.suffix(from: lastUserIdx + 1)
                    let hasAgentResponse = subsequent.contains(where: { $0.sender == .agent })
                    let hasErrorResponse = subsequent.contains(where: { $0.isError })
                    
                    if hasAgentResponse || hasErrorResponse {
                        self.isAwaitingResponse = false
                        self.awaitingResponseSince = nil
                        if !Self.isRunningCascadeStatus(result.status) {
                            self.isRunning = false
                            self.updateProceedState(canProceed: result.canProceed, artifactUri: result.proceedArtifactUri)
                            if self.interactionDismissed || result.pendingInteraction == nil {
                                self.pendingInteraction = nil
                            }
                        }
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    } else if !Self.isRunningCascadeStatus(result.status) && !subsequent.isEmpty {
                        // Upstream has stopped running and subsequent steps exist; clear awaiting
                        self.isAwaitingResponse = false
                        self.awaitingResponseSince = nil
                        self.isRunning = false
                    } else if !self.isRunning && previouslyRunning {
                        if let since = awaitingResponseSince {
                            let elapsed = Date().timeIntervalSince(since)
                            if elapsed > 15.0 {
                                self.isAwaitingResponse = false
                                self.awaitingResponseSince = nil
                            }
                        }
                    }
                }
            }
            
            // Manage Live Activity
            syncLiveActivity()
            evaluateTurnDelightTransition(
                previouslyRunning: previouslyRunning,
                wasAwaiting: wasAwaiting,
                isError: isTrajectoryError
            )
            
            if !self.isRunning && previouslyRunning {
                // Agent just finished turn; schedule post-turn title verification tasks
                let refreshEpoch = startEpoch
                let refreshCascadeId = targetCascadeId
                postTurnRefreshTask?.cancel()
                postTurnRefreshTask = Task { [weak self] in
                    try? await Task.sleep(nanoseconds: 1_200_000_000)
                    guard !Task.isCancelled,
                          GatewayRuntimeState.shared.epoch == refreshEpoch,
                          let self,
                          self.cascadeId == refreshCascadeId else { return }
                    await self.loadMessages(isBackgroundPoll: true)
                    guard !Task.isCancelled,
                          GatewayRuntimeState.shared.epoch == refreshEpoch,
                          self.cascadeId == refreshCascadeId else { return }
                    await self.checkAndRefreshTitle()
                    
                    try? await Task.sleep(nanoseconds: 2_000_000_000)
                    guard !Task.isCancelled,
                          GatewayRuntimeState.shared.epoch == refreshEpoch,
                          self.cascadeId == refreshCascadeId else { return }
                    await self.loadMessages(isBackgroundPoll: true)
                    guard !Task.isCancelled,
                          GatewayRuntimeState.shared.epoch == refreshEpoch,
                          self.cascadeId == refreshCascadeId else { return }
                    await self.checkAndRefreshTitle()
                }
            }
            
            // Connect to WebSocket stream for real-time updates (only during initial/user-initiated load, not background polling ticks)
            if !isBackgroundPoll {
                connectStream()
                
                // If stream is not yet connected, initiate fallback polling until stream connects
                if streamClient.status != .connected && pollTask == nil {
                    startPollingFallback()
                }
            }
        } catch {
            guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch, self.cascadeId == targetCascadeId else {
                self.isLoading = false
                self.isSyncingLive = false
                return
            }
            self.isSyncingLive = false
            self.isRetryingSync = false
            // 返回主页再快速重进对话时，旧请求被取消绝不应闪现缓存/重试提示
            if Self.isCancellationError(error) {
                isLoading = false
                return
            }
            if self.isEntryCacheKnownStale {
                self.isEntryCacheKnownStale = false
            }
            if messages.isEmpty {
                if !isBackgroundPoll {
                    errorMessage = error.localizedDescription
                }
            } else if !isBackgroundPoll || isShowingCachedMessages {
                // 若实时 WebSocket 正在连接或已连上，延迟短暂宽限后再显示温和的缓存刷新胶囊，避免刚返回对话闪现后立刻消失
                if streamClient.status == .connected {
                    self.markLiveSyncCompleted(wasVisible: self.isShowingCachedMessages)
                } else {
                    deferredCachedPillTask?.cancel()
                    deferredCachedPillTask = Task { @MainActor [weak self] in
                        try? await Task.sleep(nanoseconds: 750_000_000)
                        guard !Task.isCancelled, let self else { return }
                        guard !self.isSyncingLive, self.streamClient.status != .connected, !self.messages.isEmpty else { return }
                        self.syncFailureWhileCached = true
                    }
                }
            }
            isLoading = false
        }
    }
    
    @MainActor
    public func loadOlderMessages(beforeApplyPrepend: (@MainActor () -> Void)? = nil) async {
        guard hasMore, !isLoadingOlder, let url = settings.serverURL else { return }
        if messages.contains(where: { extractStepIndex(from: $0) == 0 }) {
            self.hasMore = false
            self.nextOffset = 0
            return
        }
        let startEpoch = GatewayRuntimeState.shared.epoch
        let targetCascadeId = self.cascadeId
        isLoadingOlder = true
        do {
            let result = try await apiClient.fetchMessages(
                cascadeId: targetCascadeId,
                limit: 15,
                offset: nextOffset,
                baseURL: url
            )
            guard GatewayRuntimeState.shared.epoch == startEpoch, self.cascadeId == targetCascadeId else {
                self.isLoadingOlder = false
                return
            }
            if let configRaw = result.cascadeConfigRaw, !configRaw.isEmpty {
                self.cascadeConfigRaw = configRaw
            }
            if let title = result.title?.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines), !title.isEmpty, title != "未命名会话" {
                if self.currentTitle != title {
                    self.currentTitle = title
                    self.cacheManager.updateConversationTitle(cascadeId: self.cascadeId, newTitle: title)
                }
            }
            if let outline = result.turnOutline, !outline.isEmpty, self.turnOutline != outline {
                self.turnOutline = outline
            }
            let existingIds = Set(self.messages.map(\.id))
            let uniqueOlder = result.messages.filter { !existingIds.contains($0.id) }
            let combined = uniqueOlder + self.messages
            if !uniqueOlder.isEmpty {
                beforeApplyPrepend?()
            }
            self.messages = sanitizeMessageOrder(combined)
            
            let hasEarliest = self.messages.contains(where: { self.extractStepIndex(from: $0) == 0 })
            if !result.hasMore || uniqueOlder.isEmpty || result.nextOffset <= 0 || hasEarliest {
                self.hasMore = false
                self.nextOffset = 0
            } else {
                self.hasMore = result.hasMore
                self.nextOffset = result.nextOffset
            }
            self.isLoadingOlder = false
            
            // Persist expanded message stream to cache
            cacheManager.saveSession(CachedChatSession(
                cascadeId: cascadeId,
                status: result.status,
                duration: result.duration,
                stepCount: result.totalSteps,
                totalTools: result.totalTools,
                hasMore: self.hasMore,
                nextOffset: self.nextOffset,
                messages: self.messages,
                turnOutline: self.turnOutline.isEmpty ? nil : self.turnOutline,
                title: self.currentTitle,
                cascadeConfigRaw: self.cascadeConfigRaw,
                canProceed: self.canProceed,
                proceedArtifactUri: self.proceedArtifactUri,
                pendingInteraction: self.pendingInteraction,
                queuedMessages: self.queuedMessages,
                runningTasks: self.runningTasks,
                subagents: self.subagents,
                contextMeter: self.contextMeter,
                activeFocus: self.activeFocus,
                activeFocusStartedAt: self.activeFocusStartedAt,
                activePlan: self.activePlan,
                swarmBrief: self.swarmBrief,
                hasGitChanges: self.hasGitChanges,
                hasUncommittedFiles: self.hasUncommittedFiles,
                gitChipLabel: self.gitChipLabel,
                hasSessionChanges: self.hasSessionChanges,
                workspaceName: self.workspaceName,
                branchOrigin: self.branchOrigin,
                sideQuestions: self.sideQuestions.isEmpty ? nil : self.sideQuestions,
                historyEpoch: self.historyEpoch
            ))
            
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
        } catch {
            self.isLoadingOlder = false
        }
    }

    /// 按需一次性补齐历史消息直至覆盖目标锚点（支持新网关 `fromOffset` 单请求直达，并自动向下兼容旧网关分页循环）。
    @MainActor
    @discardableResult
    public func loadMessagesThrough(targetMessageId: String, targetOffset: Int?) async -> Bool {
        if messages.contains(where: { $0.id == targetMessageId }) {
            return true
        }
        guard hasMore, let url = settings.serverURL else {
            return messages.contains(where: { $0.id == targetMessageId })
        }
        // 等待可能正在进行中的单页加载收尾，避免并发重复拉取
        let startEpoch = GatewayRuntimeState.shared.epoch
        let targetCascadeId = self.cascadeId
        while isLoadingOlder {
            guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch,
                  self.cascadeId == targetCascadeId else { return false }
            try? await Task.sleep(nanoseconds: 40_000_000)
        }
        guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch,
              self.cascadeId == targetCascadeId else { return false }
        if messages.contains(where: { $0.id == targetMessageId }) {
            return true
        }
        guard hasMore, !isLoadingOlder else {
            return messages.contains(where: { $0.id == targetMessageId })
        }
        if messages.contains(where: { extractStepIndex(from: $0) == 0 }) {
            self.hasMore = false
            self.nextOffset = 0
            return messages.contains(where: { $0.id == targetMessageId })
        }

        // 目标靠近会话起点（≤ 15 条）时直接对齐到 0，避免顶部残留极短的「查看更早的消息」按钮
        let rawTarget = max(0, targetOffset ?? 0)
        let desiredStart = rawTarget <= 15 ? 0 : rawTarget

        isLoadingOlder = true
        defer { isLoadingOlder = false }

        var lastResult: FetchMessagesResult? = nil
        do {
            // Older gateways may only return 50 messages per page. The offset
            // must strictly decrease, so even 1000+ messages can be traversed.
            while hasMore {
                let previousOffset = nextOffset
                guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch, self.cascadeId == targetCascadeId else {
                    return false
                }
                if messages.contains(where: { $0.id == targetMessageId }) { break }
                let effectiveFrom = (nextOffset <= desiredStart) ? 0 : desiredStart

                let result = try await apiClient.fetchMessages(
                    cascadeId: targetCascadeId,
                    limit: 50,
                    offset: nextOffset,
                    fromOffset: effectiveFrom,
                    baseURL: url
                )
                guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == startEpoch, self.cascadeId == targetCascadeId else {
                    return false
                }
                lastResult = result

                if let configRaw = result.cascadeConfigRaw, !configRaw.isEmpty {
                    self.cascadeConfigRaw = configRaw
                }
                if let title = result.title?.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines),
                   !title.isEmpty, title != "未命名会话" {
                    if self.currentTitle != title {
                        self.currentTitle = title
                        self.cacheManager.updateConversationTitle(cascadeId: self.cascadeId, newTitle: title)
                    }
                }
                if let outline = result.turnOutline, !outline.isEmpty, self.turnOutline != outline {
                    self.turnOutline = outline
                }

                let existingIds = Set(self.messages.map(\.id))
                let uniqueOlder = result.messages.filter { !existingIds.contains($0.id) }
                if !uniqueOlder.isEmpty {
                    self.messages = sanitizeMessageOrder(uniqueOlder + self.messages)
                }

                let hasEarliest = self.messages.contains(where: { self.extractStepIndex(from: $0) == 0 })
                if !result.hasMore || result.nextOffset <= 0 || hasEarliest {
                    self.hasMore = false
                    self.nextOffset = 0
                    break
                } else {
                    guard result.nextOffset < previousOffset else { break }
                    self.hasMore = result.hasMore
                    self.nextOffset = result.nextOffset
                }
            }

            if let res = lastResult {
                let toCache = self.messages.filter { $0.id != self.pendingOptimisticMessageId && !$0.id.hasPrefix("optimistic-") }
                cacheManager.saveSession(CachedChatSession(
                    cascadeId: cascadeId,
                    status: res.status,
                    duration: res.duration,
                    stepCount: res.totalSteps,
                    totalTools: res.totalTools,
                    hasMore: self.hasMore,
                    nextOffset: self.nextOffset,
                    messages: toCache,
                    turnOutline: self.turnOutline.isEmpty ? nil : self.turnOutline,
                    title: self.currentTitle,
                    cascadeConfigRaw: self.cascadeConfigRaw,
                    canProceed: self.canProceed,
                    proceedArtifactUri: self.proceedArtifactUri,
                    pendingInteraction: self.pendingInteraction,
                    queuedMessages: self.queuedMessages,
                    runningTasks: self.runningTasks
                ))
            }
        } catch {
            // 保留已成功补齐的部分历史，静默退出加载态
        }

        return messages.contains(where: { $0.id == targetMessageId })
    }

    /// 评估本轮会话状态翻转是否构成「前台亲眼见证 Agent 顺利交付」或「点开完成推送验收结果」的正向爽点，
    /// 或新发生的报错摩擦。WebSocket 流式推送与 HTTP 轮询共用此判定，避免重复计分。
    @MainActor
    func evaluateTurnDelightTransition(previouslyRunning: Bool, wasAwaiting: Bool, isError: Bool) {
        let wasActiveTurn = previouslyRunning || wasAwaiting
        if isError {
            if wasActiveTurn,
               parentConversationId == nil,
               !cascadeId.isEmpty,
               Self.activeCascadeId == cascadeId,
               Date().timeIntervalSince(lastUserCancelledAt) > 10 {
                PushNotificationManager.shared.triggerForegroundCompletionHapticIfNeeded(
                    cascadeId: cascadeId,
                    stepCount: stepCount,
                    type: .error
                )
            }
            let openedFromCompletion = AppReviewManager.shared.consumeCompletionPushIfMatching(cascadeId: cascadeId)
            if wasActiveTurn || openedFromCompletion {
                currentTurnHadRemoteApproval = false
                AppReviewManager.shared.recordFriction()
            }
            return
        }

        guard !isRunning, !isAwaitingResponse, !hasError, errorMessage == nil else { return }
        guard pendingInteraction == nil, runningTasks.blockingTasks.isEmpty else { return }
        guard Date().timeIntervalSince(lastUserCancelledAt) > 10 else { return }
        guard !cascadeId.isEmpty, Self.activeCascadeId == cascadeId else { return }

        let lastUserIdx = messages.lastIndex(where: { $0.isUser }) ?? -1
        let latestTurn = lastUserIdx >= 0 ? messages.suffix(from: lastUserIdx + 1) : messages[...]
        guard !latestTurn.contains(where: { $0.isError }) else { return }

        let meaningfulAgentMsg = latestTurn.last(where: { msg in
            guard msg.sender == .agent else { return false }
            return !msg.content.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                || !msg.imageUrls.isEmpty
                || !msg.imageDataList.isEmpty
                || !msg.artifacts.isEmpty
        })

        // Trigger a gentle silent-mode-friendly haptic when the foreground conversation completes a turn
        // (including plan-ready `canProceed` handoffs), deduplicated against suppressed foreground APNs.
        if wasActiveTurn, parentConversationId == nil {
            if canProceed && !proceedDismissed {
                PushNotificationManager.shared.triggerForegroundCompletionHapticIfNeeded(
                    cascadeId: cascadeId,
                    stepCount: stepCount,
                    type: .warning
                )
            } else if meaningfulAgentMsg != nil {
                PushNotificationManager.shared.triggerForegroundCompletionHapticIfNeeded(
                    cascadeId: cascadeId,
                    stepCount: stepCount,
                    type: .success
                )
            }
        }

        guard !canProceed else { return }
        guard let anchorMsg = meaningfulAgentMsg else { return }

        let openedFromCompletionPush = AppReviewManager.shared.consumeCompletionPushIfMatching(cascadeId: cascadeId)
        guard wasActiveTurn || openedFromCompletionPush else { return }

        let usedTools = latestTurn.contains { msg in
            if case .toolBatch = msg.sender { return true }
            return msg.toolCount > 0 || msg.sender == .subagent || msg.sender == .workflow
        }
        let afterApproval = currentTurnHadRemoteApproval
        currentTurnHadRemoteApproval = false

        let reason = (!wasActiveTurn && openedFromCompletionPush) ? "completion_push_viewed" : "turn_completed"
        let bonusOverride: Int? = (!wasActiveTurn && openedFromCompletionPush) ? 2 : nil

        AppReviewManager.shared.recordTurnCompleted(
            cascadeId: cascadeId,
            anchorMessageId: anchorMsg.id,
            usedTools: usedTools,
            afterRemoteApproval: afterApproval,
            reason: reason,
            bonusOverride: bonusOverride
        ) { [weak self] in
            guard let self else { return false }
            return Self.activeCascadeId == self.cascadeId
                && !self.isRunning
                && !self.isAwaitingResponse
                && !self.isSending
                && !self.isSubmittingInteraction
                && !self.hasError
                && self.errorMessage == nil
                && self.pendingInteraction == nil
                && !self.canProceed
                && self.runningTasks.blockingTasks.isEmpty
                && self.inputText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        }
    }
    
}
