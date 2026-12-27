import Foundation
import Observation
import os
import QuartzCore
import UIKit
import SwiftUI

/// Frame-fenced coalescer backed by `CADisplayLink` so `ChatViewModel` applies at most ONE
/// streaming WebSocket snapshot per rendered display frame (and at most ~20Hz for routine deltas),
/// even when keyboard input, scrolling, or XCTest AX queries stall the main thread past 50ms.
@MainActor
final class StreamDisplayLinkFence {
    private final class WeakProxy: NSObject {
        weak var owner: StreamDisplayLinkFence?
        init(_ owner: StreamDisplayLinkFence) { self.owner = owner }
        @objc func handleVSync(_ link: CADisplayLink) {
            if let owner {
                MainActor.assumeIsolated {
                    owner.onVSync(link)
                }
            } else {
                link.invalidate()
            }
        }
    }

    private var displayLink: CADisplayLink?
    private var isFrameLocked: Bool = false
    private var lastApplyAt: CFTimeInterval = 0
    private var pendingPayload: StreamUpdatePayload?
    private var pendingUrgent: Bool = false
    private let coalesceInterval: CFTimeInterval = 0.05
    var onApply: ((StreamUpdatePayload) -> Void)?

    func enqueue(_ payload: StreamUpdatePayload, isUrgent: Bool) {
        var merged = payload
        if merged.messages == nil, let prevMessages = pendingPayload?.messages {
            merged.messages = prevMessages
        }
        let now = CACurrentMediaTime()
        if !isFrameLocked && pendingPayload == nil && (isUrgent || (now - lastApplyAt) >= coalesceInterval) {
            applyLocked(merged, now: now)
            return
        }
        pendingPayload = merged
        pendingUrgent = pendingUrgent || isUrgent
        ensureDisplayLink()
    }

    func reset() {
        displayLink?.invalidate()
        displayLink = nil
        isFrameLocked = false
        pendingPayload = nil
        pendingUrgent = false
    }

    deinit {
        displayLink?.invalidate()
    }

    private func applyLocked(_ payload: StreamUpdatePayload, now: CFTimeInterval) {
        isFrameLocked = true
        lastApplyAt = now
        ensureDisplayLink()
        onApply?(payload)
    }

    private func ensureDisplayLink() {
        guard displayLink == nil else { return }
        let proxy = WeakProxy(self)
        let link = CADisplayLink(target: proxy, selector: #selector(WeakProxy.handleVSync(_:)))
        if #available(iOS 15.0, *) {
            link.preferredFrameRateRange = CAFrameRateRange(minimum: 20, maximum: 60, preferred: 60)
        }
        link.add(to: .main, forMode: .common)
        displayLink = link
    }

    private func onVSync(_ link: CADisplayLink) {
        isFrameLocked = false
        guard let next = pendingPayload else {
            link.invalidate()
            if displayLink === link {
                displayLink = nil
            }
            return
        }
        let now = CACurrentMediaTime()
        if pendingUrgent || (now - lastApplyAt) >= coalesceInterval {
            pendingPayload = nil
            pendingUrgent = false
            applyLocked(next, now: now)
        }
    }
}

extension ChatViewModel {
    // MARK: - WebSocket Stream Integration
    
    func setupStreamClient() {
        streamFrameFence.onApply = { [weak self] payload in
            self?.handleStreamPayload(payload)
        }
        streamClient.onUpdate = { [weak self] payload in
            guard let self else { return }
            self.enqueueStreamPayload(payload)
        }
        
        streamClient.onProgress = { [weak self] payload in
            guard let self else { return }
            self.handleStreamProgress(payload)
        }
        
        streamClient.onStatusChange = { [weak self] status in
            guard let self else { return }
            self.handleStreamStatusChange(status)
        }
        
        if let existing = networkRoutingObserver {
            NotificationCenter.default.removeObserver(existing)
            networkRoutingObserver = nil
        }
        networkRoutingObserver = NotificationCenter.default.addObserver(
            forName: .networkRoutingPreferenceChanged,
            object: nil,
            queue: .main
        ) { [weak self] _ in
            Task { @MainActor [weak self] in
                guard let self = self, !self.cascadeId.isEmpty else { return }
                let newRoute = NetworkStatus.normalizedEndpointKey(self.settings.serverURL?.absoluteString)
                guard newRoute != self.lastConnectedRouteURL else { return }
                self.lastConnectedRouteURL = newRoute
                print("[ChatViewModel] Network routing preference changed, reconnecting stream...")
                self.connectStream(force: false)
                await self.loadMessages(isBackgroundPoll: true)
            }
        }
    }
    
    func handleStreamStatusChange(_ status: StreamConnectionStatus) {
        switch status {
        case .connected:
            stopPollingFallback()
        case .failed, .disconnected, .connecting:
            if pollTask == nil {
                startPollingFallback()
            }
        }
    }
    
    func handleStreamProgress(_ payload: StreamUpdatePayload) {
        if let pct = payload.progressPercent {
            self.loadingProgressPercent = max(self.loadingProgressPercent, min(99, pct))
        }
        switch payload.progressStage {
        case "connecting":
            self.loadingStageLabel = String(localized: "正在连接网关…")
        case "loading_trajectory":
            self.loadingStageLabel = String(localized: "正在读取会话历史…")
        case "paging_steps":
            self.loadingStageLabel = String(localized: "正在加载会话步骤…")
        case "parsing":
            self.loadingStageLabel = String(localized: "正在解析对话内容…")
        case "syncing_meta":
            self.loadingStageLabel = String(localized: "正在同步上下文信息…")
        default:
            self.loadingStageLabel = String(localized: "正在同步会话历史与步骤...")
        }
        if let loaded = payload.loadedSteps, let expected = payload.expectedSteps, loaded > 0, expected > 0 {
            self.loadingStepDetail = "\(loaded) / \(expected)"
        } else if let bytes = payload.bytesLoaded, bytes >= 512 * 1024 {
            let mb = Double(bytes) / (1024.0 * 1024.0)
            self.loadingStepDetail = String(format: "%.1f MB", mb)
        }
    }

    static func isRunningCascadeStatus(_ status: String?) -> Bool {
        status == "CASCADE_RUN_STATUS_RUNNING" || status == "CASCADE_RUN_STATUS_BUSY"
    }

    /// Coalesce high-frequency streaming `update` frames to at most once per 50ms (~20Hz; `PacedAgentRow`
    /// already interpolates text at 60Hz via CADisplayLink) and strictly at most once per CoreAnimation
    /// VSync display frame via `StreamDisplayLinkFence`, preventing multiple `messages` mutations in one
    /// frame (which triggers SwiftUI `onChange(of: Int)` / `NavigationRequestObserver` re-entrancy faults).
    func enqueueStreamPayload(_ payload: StreamUpdatePayload) {
        if streamFrameFence.onApply == nil {
            streamFrameFence.onApply = { [weak self] latest in
                self?.handleStreamPayload(latest)
            }
        }
        let isUrgent = payload.type != "update"
            || payload.hasError == true
            || payload.status == "CASCADE_RUN_STATUS_ERROR"
            || payload.pendingInteraction != nil
            || !Self.isRunningCascadeStatus(payload.status)
            || self.messages.isEmpty
        streamFrameFence.enqueue(payload, isUrgent: isUrgent)
    }

    func handleStreamPayload(_ payload: StreamUpdatePayload) {
        if payload.type == "retry" {
            // Non-destructive transient retry frame: preserve existing messages, baseline, and disk cache.
            return
        }
        let hasTransientErrorSignal = payload.hasError == true ||
            !(payload.error?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ?? true) ||
            !(payload.errorMessage?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ?? true) ||
            payload.status == "CASCADE_RUN_STATUS_ERROR"
        let isAuthoritativeEmptyPayload = !hasTransientErrorSignal &&
            (payload.totalSteps ?? 0) == 0 &&
            (payload.type != "init" || payload.isFullSnapshot == true)
        if payload.type == "init",
           (payload.messages?.isEmpty ?? true),
           !isAuthoritativeEmptyPayload {
            // Transient or incomplete empty init (e.g. legacy gateway fetch error without ?retry=1):
            // return early before mutating stepCount/metadata/disk cache.
            return
        }
        let isLagging = !hasDeliveredFirstLiveSyncTick && ChatScrollBottomPolicy.isBehindUnreadEntry(
            isUnread: isUnreadOnEntry, expectedSteps: expectedStepCountOnEntry,
            incomingSteps: payload.totalSteps, isReset: false
        )
        if !isLagging {
            let wasSyncPillVisible = self.isSyncingLive || self.isShowingCachedMessages || self.syncFailureWhileCached || self.isRetryingSync
            self.markLiveSyncCompleted(wasVisible: wasSyncPillVisible)
        }
        let staleAttentionFrame = self.shouldIgnoreStaleAttentionFrame(
            incomingRev: payload.attentionRev ?? 0,
            incomingSteps: payload.totalSteps ?? self.stepCount
        )
        let incomingErrorDismissed = payload.errorDismissed ?? false
        if incomingErrorDismissed || !staleAttentionFrame {
            if self.errorDismissed != incomingErrorDismissed {
                self.errorDismissed = incomingErrorDismissed
            }
        }
        let incomingInteractionDismissed = payload.interactionDismissed ?? false
        if incomingInteractionDismissed || !staleAttentionFrame || payload.pendingInteraction == nil {
            if self.interactionDismissed != incomingInteractionDismissed {
                self.interactionDismissed = incomingInteractionDismissed
            }
        }
        if !self.messages.isEmpty {
            var existingClientMaxStep = -1
            for msg in self.messages {
                if let idx = self.extractStepIndex(from: msg), idx > existingClientMaxStep {
                    existingClientMaxStep = idx
                }
            }
            if let rawMessages = payload.messages {
                var incomingMaxStep = -1
                for item in rawMessages {
                    let step = item.stepIndex ?? (item.id.hasPrefix("step-") ? Int(item.id.dropFirst(5)) : nil)
                    if let step, step > incomingMaxStep {
                        incomingMaxStep = step
                    }
                }
                if self.shouldIgnoreStaleStepRegression(
                    incomingMaxStep: incomingMaxStep,
                    clientMaxStep: existingClientMaxStep
                ) {
                    return
                }
            } else if let incomingTotalSteps = payload.totalSteps,
                      self.shouldIgnoreStaleStepRegression(
                        incomingMaxStep: incomingTotalSteps - 1,
                        clientMaxStep: existingClientMaxStep
                      ) {
                return
            }
        }

        if let steps = payload.totalSteps, self.stepCount != steps {
            self.stepCount = steps
        }
        if let tools = payload.totalTools, self.totalTools != tools {
            self.totalTools = tools
        }
        if let dur = payload.duration, self.duration != dur {
            self.duration = dur
        }
        if let cfg = payload.cascadeConfigRaw, !cfg.isEmpty {
            if self.cascadeConfigRaw != cfg {
                self.cascadeConfigRaw = cfg
            }
            if self.hasUserManuallySelectedModel {
                self.updateCascadeConfigRawModel(self.activeModelEnum, modelName: self.activeModel)
            }
        }
        ModelCatalogStore.shared.updateDesktopActiveModel(payload.desktopActiveModel, name: payload.desktopActiveModelName)
        let isDraft = self.isDraftConversation
        let hasSessionModel = payload.activeModel?.isEmpty == false
        if hasSessionModel && !self.hasResolvedSessionModel {
            self.hasResolvedSessionModel = true
        }
        let alignedModel = hasSessionModel
            ? payload.activeModel
            : (!isDraft ? payload.desktopActiveModel : nil)
        let alignedName = hasSessionModel
            ? payload.activeModelName
            : (!isDraft ? payload.desktopActiveModelName : nil)
        if let alignedModel, !alignedModel.isEmpty {
            // Streaming updates occur during execution; do not override user manual model selection
            if !self.hasUserManuallySelectedModel {
                self.syncModel(from: alignedModel)
            }
        }
        if !self.hasUserManuallySelectedModel,
           let name = alignedName, !name.isEmpty,
           alignedModel == nil || self.activeModel.caseInsensitiveCompare(alignedModel!) == .orderedSame,
           self.activeModelName != name {
            self.activeModelName = name
        }
        if let started = payload.startedAt, !started.isEmpty, self.startedAt != started {
            self.startedAt = started
        }
        if let cm = payload.contextMeter, self.contextMeter != cm {
            self.contextMeter = cm
        }
        if let ws = payload.workspaceUri, !ws.isEmpty, self.workspaceUri != ws {
            self.workspaceUri = ws
        }
        let incomingSuggestions = payload.suggestedResponses ?? []
        if self.suggestedResponses != incomingSuggestions {
            self.suggestedResponses = incomingSuggestions
            if self.dismissedPredictedSuggestion != incomingSuggestions.first {
                self.dismissedPredictedSuggestion = nil
            }
        }
        let incomingSource = payload.suggestedResponseSource ?? (incomingSuggestions.isEmpty ? "" : "native")
        if self.suggestedResponseSource != incomingSource {
            self.suggestedResponseSource = incomingSource
        }
        if self.activeFocus != payload.activeFocus {
            self.activeFocus = payload.activeFocus
        }
        if self.activeFocusStartedAt != payload.activeFocusStartedAt {
            self.activeFocusStartedAt = payload.activeFocusStartedAt
        }
        if self.activePlan != payload.activePlan {
            self.activePlan = payload.activePlan
        }
        if let origin = payload.branchOrigin {
            if self.branchOrigin != origin {
                self.branchOrigin = origin
            }
        } else if (payload.totalSteps ?? 0) > 0 || (payload.messages?.isEmpty == false) {
            if self.branchOrigin != nil {
                self.branchOrigin = nil
            }
        }
        let incomingSides = payload.sideQuestions ?? []
        if self.sideQuestions != incomingSides {
            self.sideQuestions = incomingSides
        }
        let incomingCIRuns = payload.ciRuns ?? []
        if self.ciRuns != incomingCIRuns {
            self.ciRuns = incomingCIRuns
        }
        
        if let title = payload.title?.trimmingCharacters(in: .whitespacesAndNewlines),
           !title.isEmpty, title != "未命名会话" {
            if self.currentTitle != title && !(payload.messages?.isEmpty == true) {
                self.currentTitle = title
                self.cacheManager.updateConversationTitle(cascadeId: self.cascadeId, newTitle: title)
            }
        }
        
        if let outline = payload.turnOutline {
            if self.turnOutline != outline {
                self.turnOutline = outline
            }
        }
        if payload.isScheduledTask == true && !self.isScheduledTask {
            self.isScheduledTask = true
        }
        
        var didUseTailFastPath = false
        if let rawMessages = payload.messages {
            // O(1) tail-only fast path: during 20Hz streaming, if the preceding window is structurally
            // unchanged and ONLY the last agent message mutated in place, map and patch just that 1 message.
            let didApplyTailFastPath: Bool = {
                guard !rawMessages.isEmpty,
                      !self.messages.isEmpty,
                      self.pendingOptimisticMessageId == nil,
                      self.revertedStepFloor == nil,
                      let lastRaw = rawMessages.last,
                      let lastMsg = self.messages.last,
                      lastMsg.id == lastRaw.id,
                      lastMsg.isAgent else {
                    return false
                }
                if let serverTotal = payload.totalMessages, serverTotal > 0 {
                    let errorCount = self.messages.reduce(0) { $0 + ($1.isError ? 1 : 0) }
                    if ChatMessageMergePolicy.shouldResetCorruptedCache(
                        confirmedCount: self.messages.count,
                        hasMore: self.hasMore,
                        nextOffset: self.nextOffset,
                        serverTotalMessages: serverTotal,
                        errorMessageCount: errorCount,
                        hasActiveRevertFloor: false,
                        hasPendingOptimistic: false,
                        isLoadingOlder: self.isLoadingOlder
                    ) {
                        return false
                    }
                }
                let lastSender = ChatMessage.MessageSender.resolve(
                    type: lastRaw.type,
                    text: lastRaw.text,
                    artifacts: lastRaw.artifacts,
                    toolCount: lastRaw.toolCount,
                    toolNames: lastRaw.toolNames,
                    toolDetails: lastRaw.toolDetails
                )
                guard lastSender == lastMsg.sender,
                      lastRaw.timestamp == lastMsg.timestamp else {
                    return false
                }
                let offset = self.messages.count - rawMessages.count
                guard offset >= 0 else { return false }
                for idx in 0..<(rawMessages.count - 1) {
                    let cur = self.messages[offset + idx]
                    let inc = rawMessages[idx]
                    if cur.id != inc.id
                        || cur.content != inc.text
                        || cur.thinking != inc.thinking
                        || cur.toolCount != (inc.toolCount ?? 0)
                        || cur.toolNames != (inc.toolNames ?? [])
                        || cur.artifacts != (inc.artifacts ?? [])
                        || cur.toolDetails != inc.toolDetails
                        || cur.thinkingBlocks != inc.thinkingBlocks
                        || cur.subagent != inc.subagent
                        || cur.workflow != inc.workflow
                        || cur.stepPlan != inc.stepPlan
                        || cur.answeredQuestion != inc.answeredQuestion
                        || cur.focusText != inc.focusText
                        || cur.startedAt != inc.startedAt
                        || cur.timestamp != inc.timestamp
                        || cur.durationMs != inc.durationMs
                        || cur.model != inc.model
                        || cur.modelName != inc.modelName
                        || cur.errorKind != inc.errorKind
                        || cur.isOverflow != inc.isOverflow
                        || cur.isScheduledTask != inc.isScheduledTask
                        || cur.voiceChat != inc.voiceChat
                        || cur.attemptCount != inc.attemptCount
                        || cur.maxAttempts != inc.maxAttempts
                        || cur.thinkingDuration != inc.thinkingDuration
                        || cur.slashCommands != inc.slashCommands
                        || cur.quotes != inc.quotes
                        || cur.imageUrls.count != (inc.imageUrls?.count ?? 0)
                        || cur.imageDataList.count != (inc.media?.count ?? 0) {
                        return false
                    }
                    let incSender = ChatMessage.MessageSender.resolve(
                        type: inc.type,
                        text: inc.text,
                        artifacts: inc.artifacts,
                        toolCount: inc.toolCount,
                        toolNames: inc.toolNames,
                        toolDetails: inc.toolDetails
                    )
                    if cur.sender != incSender {
                        return false
                    }
                }
                let imgDataList: [Data] = {
                    guard let media = lastRaw.media, !media.isEmpty else { return [] }
                    if !lastRaw.id.isEmpty,
                       let cachedMedia = self.decodedStreamMediaCache[lastRaw.id],
                       cachedMedia.rawMedia == media {
                        return cachedMedia.decoded
                    }
                    let decoded = media.compactMap { Data(base64Encoded: $0, options: .ignoreUnknownCharacters) }
                    if !lastRaw.id.isEmpty {
                        if self.decodedStreamMediaCache.count >= 32 {
                            self.decodedStreamMediaCache.removeAll(keepingCapacity: true)
                        }
                        self.decodedStreamMediaCache[lastRaw.id] = (media, decoded)
                    }
                    return decoded
                }()
                let resolvedImageUrls: [String] = {
                    let rawList = lastRaw.imageUrls ?? []
                    if rawList.isEmpty { return [] }
                    guard let baseURL = self.settings.gatewayURL else { return rawList }
                    return rawList.map { self.apiClient.resolveMediaURL($0, baseURL: baseURL, cascadeId: self.cascadeId) }
                }()
                let updatedLast = ChatMessage(
                    id: lastRaw.id,
                    sender: lastSender,
                    content: lastRaw.text,
                    thinking: lastRaw.thinking,
                    toolCount: lastRaw.toolCount ?? 0,
                    toolNames: lastRaw.toolNames ?? [],
                    imageDataList: imgDataList,
                    imageUrls: resolvedImageUrls,
                    artifacts: lastRaw.artifacts ?? [],
                    stepIndex: lastRaw.stepIndex ?? (lastRaw.id.hasPrefix("step-") ? Int(lastRaw.id.dropFirst(5)) : nil),
                    attemptCount: lastRaw.attemptCount,
                    maxAttempts: lastRaw.maxAttempts,
                    model: lastRaw.model,
                    modelName: lastRaw.modelName,
                    subagent: lastRaw.subagent,
                    workflow: lastRaw.workflow,
                    stepPlan: lastRaw.stepPlan,
                    answeredQuestion: lastRaw.answeredQuestion,
                    focusText: lastRaw.focusText,
                    startedAt: lastRaw.startedAt,
                    timestamp: lastRaw.timestamp,
                    durationMs: lastRaw.durationMs,
                    slashCommands: lastRaw.slashCommands,
                    quotes: lastRaw.quotes,
                    clientMessageId: lastRaw.clientMessageId,
                    errorKind: lastRaw.errorKind,
                    isOverflow: lastRaw.isOverflow,
                    thinkingDuration: lastRaw.thinkingDuration,
                    thinkingBlocks: lastRaw.thinkingBlocks,
                    toolDetails: lastRaw.toolDetails,
                    isScheduledTask: lastRaw.isScheduledTask,
                    voiceChat: lastRaw.voiceChat
                )
                if updatedLast != lastMsg {
                    self.isApplyingTailOnlyMutation = true
                    defer { self.isApplyingTailOnlyMutation = false }
                    self.messages[self.messages.count - 1] = updatedLast
                }
                return true
            }()
            didUseTailFastPath = didApplyTailFastPath

            if !didApplyTailFastPath {
            let parsedMessages = rawMessages.map { item -> ChatMessage in
                let sender = ChatMessage.MessageSender.resolve(
                    type: item.type,
                    text: item.text,
                    artifacts: item.artifacts,
                    toolCount: item.toolCount,
                    toolNames: item.toolNames,
                    toolDetails: item.toolDetails
                )
                let imgDataList: [Data] = {
                    guard let media = item.media, !media.isEmpty else { return [] }
                    if !item.id.isEmpty,
                       let cachedMedia = self.decodedStreamMediaCache[item.id],
                       cachedMedia.rawMedia == media {
                        return cachedMedia.decoded
                    }
                    let decoded = media.compactMap { Data(base64Encoded: $0, options: .ignoreUnknownCharacters) }
                    if !item.id.isEmpty {
                        if self.decodedStreamMediaCache.count >= 32 {
                            self.decodedStreamMediaCache.removeAll(keepingCapacity: true)
                        }
                        self.decodedStreamMediaCache[item.id] = (media, decoded)
                    }
                    return decoded
                }()
                let resolvedImageUrls: [String] = {
                    let rawList = item.imageUrls ?? []
                    guard let baseURL = self.settings.gatewayURL else { return rawList }
                    return rawList.map { self.apiClient.resolveMediaURL($0, baseURL: baseURL, cascadeId: self.cascadeId) }
                }()
                return ChatMessage(
                    id: item.id,
                    sender: sender,
                    content: item.text,
                    thinking: item.thinking,
                    toolCount: item.toolCount ?? 0,
                    toolNames: item.toolNames ?? [],
                    imageDataList: imgDataList,
                    imageUrls: resolvedImageUrls,
                    artifacts: item.artifacts ?? [],
                    stepIndex: item.stepIndex ?? (item.id.hasPrefix("step-") ? Int(item.id.dropFirst(5)) : nil),
                    attemptCount: item.attemptCount,
                    maxAttempts: item.maxAttempts,
                    model: item.model,
                    modelName: item.modelName,
                    subagent: item.subagent,
                    workflow: item.workflow,
                    stepPlan: item.stepPlan,
                    answeredQuestion: item.answeredQuestion,
                    focusText: item.focusText,
                    startedAt: item.startedAt,
                    timestamp: item.timestamp,
                    durationMs: item.durationMs,
                    slashCommands: item.slashCommands,
                    quotes: item.quotes,
                    clientMessageId: item.clientMessageId,
                    errorKind: item.errorKind,
                    isOverflow: item.isOverflow,
                    thinkingDuration: item.thinkingDuration,
                    thinkingBlocks: item.thinkingBlocks,
                    toolDetails: item.toolDetails,
                    isScheduledTask: item.isScheduledTask,
                    voiceChat: item.voiceChat
                )
            }
            var mergedParsedMessages: [ChatMessage] = []
            for msg in parsedMessages {
                if msg.isError, let last = mergedParsedMessages.last, last.isError {
                    let parsed = APIClient.parseAttemptError(msg.content)
                    let prevParsed = APIClient.parseAttemptError(last.content)
                    if parsed.isAttempt && prevParsed.isAttempt && APIClient.normalizeErrKey(prevParsed.baseError) == APIClient.normalizeErrKey(parsed.baseError) {
                        let newAttempt = max(parsed.attempt, (last.attemptCount ?? prevParsed.attempt) + 1)
                        let maxAttempts = parsed.maxAttempts > 0 ? parsed.maxAttempts : (last.maxAttempts ?? 9)
                        let retried = String(localized: "已重试 \(newAttempt) 次", locale: AppUILanguage.westernDigitLocale)
                        let formatted = "\(parsed.prefix) (attempt \(newAttempt)/\(maxAttempts) · \(retried)): \(parsed.baseError)"
                        mergedParsedMessages[mergedParsedMessages.count - 1] = ChatMessage(
                            id: last.id,
                            sender: .error,
                            content: formatted,
                            stepIndex: last.stepIndex,
                            attemptCount: newAttempt,
                            maxAttempts: maxAttempts
                        )
                        continue
                    }
                }
                mergedParsedMessages.append(msg)
            }
            let clientMaxStep = self.messages.compactMap { self.extractStepIndex(from: $0) }.max() ?? -1
            let serverMaxStep = mergedParsedMessages.compactMap { self.extractStepIndex(from: $0) }.max() ?? -1
            let isTruncatedOrReverted = serverMaxStep < clientMaxStep || mergedParsedMessages.isEmpty
            let hasExpandedHistory = self.messages.count > mergedParsedMessages.count && !isTruncatedOrReverted
            
            if mergedParsedMessages.isEmpty {
                if self.pendingOptimisticMessageId == nil && isAuthoritativeEmptyPayload {
                    withAnimation(.easeInOut(duration: 0.2)) {
                        self.messages = []
                        self.turnOutline = []
                        self.knownServerMessageIds = []
                        self.hasMore = false
                        self.nextOffset = 0
                        self.stepCount = 0
                        self.totalTools = 0
                        self.duration = String(localized: "0秒")
                        self.hasError = false
                        self.trajectoryErrorMessage = nil
                        self.isNewConversation = true
                        self.currentTitle = self.emptyConversationTitle
                    }
                    self.saveEmptySessionToCache(force: true)
                }
            } else if (payload.isFullSnapshot == true || isTruncatedOrReverted) && !hasExpandedHistory {
                if self.isNewConversation { self.isNewConversation = false }
                self.applySnapshotMessages(
                    mergedParsedMessages,
                    hasMore: payload.hasMore ?? false,
                    nextOffset: payload.nextOffset ?? 0
                )
            } else {
                if self.isNewConversation { self.isNewConversation = false }
                let didDisjointReset = self.mergeIncomingMessages(mergedParsedMessages)
                let confirmedAfterMerge = self.messages.filter { $0.id != self.pendingOptimisticMessageId && !$0.id.hasPrefix("optimistic-") }
                let errorCountAfterMerge = confirmedAfterMerge.filter(\.isError).count
                let serverTotal = payload.totalMessages ?? 0
                let isCorruptedCache = didDisjointReset || ChatMessageMergePolicy.shouldResetCorruptedCache(
                    confirmedCount: confirmedAfterMerge.count,
                    hasMore: didDisjointReset ? (payload.hasMore ?? (serverTotal > mergedParsedMessages.count)) : self.hasMore,
                    nextOffset: didDisjointReset ? (payload.nextOffset ?? max(0, serverTotal - mergedParsedMessages.count)) : self.nextOffset,
                    serverTotalMessages: serverTotal,
                    errorMessageCount: errorCountAfterMerge,
                    hasActiveRevertFloor: self.revertedStepFloor != nil,
                    hasPendingOptimistic: self.pendingOptimisticMessageId != nil,
                    isLoadingOlder: self.isLoadingOlder
                )
                if isCorruptedCache {
                    let resolvedHasMore = payload.hasMore ?? (serverTotal > mergedParsedMessages.count)
                    let resolvedNextOffset = payload.nextOffset ?? max(0, serverTotal - mergedParsedMessages.count)
                    self.applySnapshotMessages(
                        mergedParsedMessages,
                        hasMore: resolvedHasMore,
                        nextOffset: resolvedNextOffset
                    )
                } else if ChatMessageMergePolicy.shouldClearHasMoreForEarliestStep(
                    containsStepZero: confirmedAfterMerge.contains(where: { self.extractStepIndex(from: $0) == 0 }),
                    confirmedCount: confirmedAfterMerge.count,
                    serverTotalMessages: payload.totalMessages,
                    errorMessageCount: errorCountAfterMerge
                ) {
                    if self.hasMore { self.hasMore = false }
                    if self.nextOffset != 0 { self.nextOffset = 0 }
                } else if let hm = payload.hasMore, !self.isLoadingOlder && !hasExpandedHistory {
                    if self.hasMore != hm { self.hasMore = hm }
                    if let no = payload.nextOffset, self.nextOffset != no {
                        self.nextOffset = no
                    }
                }
            }
            }
        }
        recordEntrySnapshot(isLagging: isLagging, isForegroundFetch: false)
        
        let previouslyRunning = self.isRunning
        let wasAwaiting = self.isAwaitingResponse
        let lastUserIdx = self.messages.lastIndex(where: { $0.isUser }) ?? -1
        let latestTurn = lastUserIdx >= 0 ? self.messages.suffix(from: lastUserIdx + 1) : self.messages[...]
        let latestEndedInError = latestTurn.last?.isError == true
        
        let statusString: String
        let isStreamError: Bool
        let hasActiveIncomingInteraction = (payload.pendingInteraction != nil) && !self.interactionDismissed
        if Self.isRunningCascadeStatus(payload.status) {
            if !self.isRunning { self.isRunning = true }
            if self.hasError { self.hasError = false }
            if self.trajectoryErrorMessage != nil { self.trajectoryErrorMessage = nil }
            isStreamError = false
            statusString = payload.status ?? "CASCADE_RUN_STATUS_RUNNING"
        } else {
            isStreamError = payload.hasError == true || payload.status == "CASCADE_RUN_STATUS_ERROR" || (latestEndedInError && !hasActiveIncomingInteraction)
            if self.hasError != isStreamError { self.hasError = isStreamError }
            if isStreamError {
                let errMsg = payload.errorMessage ?? latestTurn.last(where: { $0.isError })?.content
                if self.trajectoryErrorMessage != errMsg { self.trajectoryErrorMessage = errMsg }
                if self.isRunning { self.isRunning = false }
                if self.isAwaitingResponse { self.isAwaitingResponse = false }
                self.awaitingResponseSince = nil
                statusString = "CASCADE_RUN_STATUS_ERROR"
            } else {
                statusString = payload.status ?? (previouslyRunning ? "CASCADE_RUN_STATUS_RUNNING" : "CASCADE_RUN_STATUS_DONE")
                if Self.isRunningCascadeStatus(statusString) {
                    if !self.isRunning { self.isRunning = true }
                } else if !self.isAwaitingResponse {
                    if self.isRunning { self.isRunning = false }
                }
            }
        }
        
        if let cp = payload.canProceed {
            if !self.isRunning && !self.isAwaitingResponse {
                let incomingProceedDismissed = (payload.proceedDismissed ?? false) || activityManager.isProceedDismissed(cascadeId: cascadeId, stepCount: self.stepCount)
                if incomingProceedDismissed || !staleAttentionFrame {
                    self.proceedDismissed = incomingProceedDismissed
                }
                self.updateProceedState(canProceed: cp && !self.proceedDismissed, artifactUri: payload.proceedArtifactUri)
            } else {
                self.proceedDismissed = false
                self.updateProceedState(canProceed: false, artifactUri: nil)
            }
        }
        
        if self.isAwaitingResponse && !isStreamError {
            if self.pendingOptimisticMessageId != nil {
                // Keep awaiting until server acknowledges the user message
            } else if let lastUserIdx = self.messages.lastIndex(where: { $0.sender == .user }) {
                let subsequent = self.messages.suffix(from: lastUserIdx + 1)
                let hasAgentResponse = subsequent.contains(where: { $0.sender == .agent })
                let hasErrorResponse = subsequent.contains(where: { $0.isError })
                if hasAgentResponse || hasErrorResponse {
                    self.isAwaitingResponse = false
                    self.awaitingResponseSince = nil
                    if !Self.isRunningCascadeStatus(statusString) {
                        if self.isRunning { self.isRunning = false }
                        if let cp = payload.canProceed {
                            self.updateProceedState(canProceed: cp && !self.proceedDismissed, artifactUri: payload.proceedArtifactUri)
                        }
                    }
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                } else if !Self.isRunningCascadeStatus(statusString) && !subsequent.isEmpty {
                    self.isAwaitingResponse = false
                    self.awaitingResponseSince = nil
                    if self.isRunning { self.isRunning = false }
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
        
        // Trust gateway-filtered pendingInteraction independently of isRunning so
        // WAITING_FOR_USER / BUSY / non-RUNNING waiting frames never wipe active approval cards.
        if !self.interactionDismissed && !isStreamError {
            let prevInteraction = self.pendingInteraction
            if prevInteraction != payload.pendingInteraction {
                self.pendingInteraction = payload.pendingInteraction
                if let incoming = payload.pendingInteraction,
                   prevInteraction?.stepIndex != incoming.stepIndex || prevInteraction?.type != incoming.type || prevInteraction?.sourceCascadeId != incoming.sourceCascadeId,
                   self.parentConversationId == nil,
                   !self.cascadeId.isEmpty,
                   Self.activeCascadeId == self.cascadeId {
                    PushNotificationManager.shared.triggerForegroundCompletionHapticIfNeeded(
                        cascadeId: self.cascadeId,
                        stepCount: incoming.stepIndex,
                        type: .warning
                    )
                }
            }
        } else if self.pendingInteraction != nil {
            self.pendingInteraction = nil
        }
        
        self.syncQueuedMessages(serverQueue: payload.queuedMessages)
        if let sched = payload.scheduledMessages {
            self.syncScheduledMessages(sched)
        } else if payload.isFullSnapshot == true, !self.scheduledMessages.isEmpty {
            self.syncScheduledMessages([])
        }
        if let ds = payload.deliveryStrategy, !ds.isEmpty {
            let norm = (ds == "immediate") ? "immediate" : "queue"
            self.serverMessageDeliveryStrategy = norm
            if settings.messageDeliveryStrategy != norm {
                settings.messageDeliveryStrategy = norm
            }
        }
        if let mqe = payload.managedQueueEnabled {
            self.serverManagedQueueEnabled = mqe
            if settings.managedQueueMergeEnabled != mqe {
                settings.managedQueueMergeEnabled = mqe
            }
        }
        if let qm = payload.queueMode, !qm.isEmpty, self.queueDeliveryMode != qm {
            self.queueDeliveryMode = qm
        }
        
        let newSubagents = payload.subagents ?? []
        if newSubagents != self.subagents { self.subagents = newSubagents }
        if let swarm = payload.swarm {
            if self.swarmBrief != swarm { self.swarmBrief = swarm }
        } else if payload.isFullSnapshot == true, self.swarmBrief != nil {
            self.swarmBrief = nil
        }
        if let gs = payload.guestShare {
            if self.activeGuestShare != gs { self.activeGuestShare = gs }
        } else if !AppSettings.shared.isDemoMode, payload.isFullSnapshot == true, self.activeGuestShare != nil {
            self.activeGuestShare = nil
        }
        let newParent = payload.parentConversationId?.trimmingCharacters(in: .whitespacesAndNewlines)
        let normalizedParent = (newParent?.isEmpty == false) ? newParent : nil
        if self.parentConversationId != normalizedParent {
            self.parentConversationId = normalizedParent
        }
        if self.subagentRole != payload.subagentRole {
            self.subagentRole = payload.subagentRole
        }
        let incomingSubModel = payload.subagentModel?.trimmingCharacters(in: .whitespacesAndNewlines)
        let normalizedSubModel = (incomingSubModel?.isEmpty == false) ? incomingSubModel : nil
        if self.subagentModel != normalizedSubModel {
            self.subagentModel = normalizedSubModel
        }
        
        let newRunningTasks = payload.runningTasks ?? []
        if self.runningTasks != newRunningTasks {
            self.runningTasks = newRunningTasks
        }
        
        syncLiveActivity()
        evaluateTurnDelightTransition(
            previouslyRunning: previouslyRunning,
            wasAwaiting: wasAwaiting,
            isError: isStreamError
        )
        
        let isAllKnownServerTailFastPath = didUseTailFastPath
            && self.pendingOptimisticMessageId == nil
            && self.knownServerMessageIds.count == self.messages.count
        let toCache: [ChatMessage] = isAllKnownServerTailFastPath
            ? self.messages
            : self.messages.filter { $0.id != self.pendingOptimisticMessageId && !$0.id.hasPrefix("optimistic-") }
        cacheManager.saveSession(CachedChatSession(
            cascadeId: cascadeId,
            status: statusString,
            duration: self.duration,
            stepCount: self.stepCount,
            totalTools: self.totalTools,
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
        if self.pendingOptimisticMessageId == nil && !isAllKnownServerTailFastPath && !(didUseTailFastPath && self.knownServerMessageIds.count == toCache.count) {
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
        if self.initialConversationStatus != convStatus {
            self.initialConversationStatus = convStatus
        }
        cacheManager.updateConversationStatus(cascadeId: cascadeId, status: convStatus)
    }
    
    // Submit user decision on a pending interaction
    @MainActor
    public func submitInteraction(
        optionId: String,
        writeInText: String? = nil,
        target: String? = nil,
        questionResponses: [QuestionResponse]? = nil
    ) async {
        guard let interaction = pendingInteraction, let url = settings.serverURL else { return }
        
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        isSubmittingInteraction = true
        errorMessage = nil
        
        let selectedOpt = interaction.options.first(where: { $0.id == optionId })
        let scope = selectedOpt?.scope ?? 1
        let isPermission = interaction.type == "permission" || interaction.type == "file_permission"
        let isDeny = (selectedOpt?.isDeny == true) || (isPermission && (optionId == "5" || optionId == "__write_in__"))
        let allow = !isDeny
        let writeIn = writeInText?.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines) ?? ""
        
        do {
            try await apiClient.submitInteraction(
                cascadeId: cascadeId,
                sourceCascadeId: interaction.sourceCascadeId,
                trajectoryId: interaction.trajectoryId,
                stepIndex: interaction.stepIndex,
                type: interaction.type,
                optionId: optionId,
                scope: scope,
                allow: allow,
                writeInResponse: writeIn,
                skipped: false,
                target: target ?? interaction.target,
                questionResponses: questionResponses,
                source: "ios_card_submit",
                baseURL: url
            )
            
            withAnimation(.spring(response: 0.35, dampingFraction: 0.8)) {
                self.pendingInteraction = nil
            }
            self.isSubmittingInteraction = false
            PushNotificationManager.shared.clearDeliveredNotifications(for: cascadeId, approvalOnly: true)
            if allow {
                self.currentTurnHadRemoteApproval = true
                AppReviewManager.shared.recordInAppApprovalSucceeded(cascadeId: cascadeId)
            }
            
            try? await Task.sleep(nanoseconds: 250_000_000)
            await self.loadMessages(isBackgroundPoll: true)
        } catch {
            isSubmittingInteraction = false
            errorMessage = String(localized: "提交失败: \(error.localizedDescription)")
            AppReviewManager.shared.recordFriction()
        }
    }
    
    // Skip the current interaction
    @MainActor
    public func skipInteraction(questionResponses: [QuestionResponse]? = nil) async {
        guard let interaction = pendingInteraction, let url = settings.serverURL else { return }
        
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        isSubmittingInteraction = true
        errorMessage = nil
        
        do {
            try await apiClient.submitInteraction(
                cascadeId: cascadeId,
                sourceCascadeId: interaction.sourceCascadeId,
                trajectoryId: interaction.trajectoryId,
                stepIndex: interaction.stepIndex,
                type: interaction.type,
                optionId: "",
                scope: 1,
                allow: false,
                writeInResponse: "",
                skipped: true,
                target: interaction.target,
                questionResponses: questionResponses,
                source: "ios_card_skip",
                baseURL: url
            )
            
            withAnimation(.spring(response: 0.35, dampingFraction: 0.8)) {
                self.pendingInteraction = nil
            }
            self.isSubmittingInteraction = false
            PushNotificationManager.shared.clearDeliveredNotifications(for: cascadeId, approvalOnly: true)
            
            try? await Task.sleep(nanoseconds: 250_000_000)
            await self.loadMessages(isBackgroundPoll: true)
        } catch {
            isSubmittingInteraction = false
            errorMessage = String(localized: "跳过失败: \(error.localizedDescription)")
        }
    }
    
    public func connectStream(force: Bool = false) {
        guard !cascadeId.isEmpty, let url = settings.serverURL else { return }
        lastConnectedRouteURL = NetworkStatus.normalizedEndpointKey(url.absoluteString)
        if DemoGateway.isEnabled {
            // The demo gateway has no WebSocket; poll over HTTP instead.
            startPollingFallback()
            return
        }
        streamClient.connect(baseURL: url, cascadeId: cascadeId, force: force)
    }
    
    
    @MainActor
    public func resumeActiveSession() async {
        let hadActiveGraceWindow = (backgroundTaskId != .invalid || backgroundDisconnectTask != nil)
        endBackgroundGraceTask()

        let now = Date()
        guard now.timeIntervalSince(lastResumeTime) > 1.0 else { return }
        lastResumeTime = now

        ConnectionManager.shared.ensureStarted()
        ConnectionManager.shared.noteForegroundResume()
        var switchedToLan = false
        if settings.isPaired && !settings.isDemoMode {
            switchedToLan = await ConnectionManager.shared.probeLanFastIfNeeded(timeout: 0.65)
            if !switchedToLan {
                let probeStale = ConnectionManager.shared.lastProbeDate.map { Date().timeIntervalSince($0) > 15 } ?? true
                let needsVpnLanCheck: Bool = {
                    guard ConnectionManager.shared.isVpnActive, !ConnectionManager.shared.isDirectWifi else {
                        return false
                    }
                    let hasDirectCandidate = (NetworkStatus.normalizedEndpointKey(settings.lanServerURL) != nil)
                        || (settings.customServerURL.map { NetworkTransport.isLocalOrPrivateHost($0) } ?? false)
                    guard hasDirectCandidate else {
                        return false
                    }
                    let activeIsPrivateDirect = settings.activeServerURL.map { NetworkTransport.isLocalOrPrivateHost($0) } ?? false
                    return !activeIsPrivateDirect
                }()
                if probeStale || needsVpnLanCheck || (!cascadeId.isEmpty && streamClient.status != .connected) {
                    Task {
                        await ConnectionManager.shared.probeEndpoints()
                    }
                }
            }
        }

        guard !cascadeId.isEmpty else { return }

        let currentRouteKey = NetworkStatus.normalizedEndpointKey(settings.serverURL?.absoluteString)
        let routeChanged = (currentRouteKey != lastConnectedRouteURL)
        lastConnectedRouteURL = currentRouteKey

        // 1. If the WebSocket stayed healthy inside our background grace window and the active route
        //    did not change, keep it open without tearing down; otherwise force reconnect to discard
        //    stale/suspended sockets or migrate onto newly promoted LAN and receive a fresh snapshot.
        let shouldForceReconnect = switchedToLan || routeChanged || !(hadActiveGraceWindow && streamClient.status == .connected)
        connectStream(force: shouldForceReconnect)
        
        // 2. Concurrently fetch latest trajectory and Desktop permission state for instantaneous UI refresh
        await loadMessages(isBackgroundPoll: true)
        await refreshPermissionSettings()
        await checkAndRefreshTitle()
    }
    
    @MainActor
    public func handleAppBackground() {
        lastResumeTime = .distantPast
        guard !cascadeId.isEmpty else {
            disconnectStream()
            return
        }
        // Avoid duplicate registration when both scenePhase and UIApplication notification fire together
        guard backgroundTaskId == .invalid else { return }

        let shouldHoldGrace = isActivelyRunning || isAwaitingResponse || pendingInteraction != nil || canProceed
        guard shouldHoldGrace else {
            // Idle conversations disconnect immediately (0s background activity) and rely on APNs.
            disconnectStream()
            return
        }
        let graceSeconds: UInt64 = 3

        let bgBox = OSAllocatedUnfairLock<UIBackgroundTaskIdentifier>(initialState: .invalid)
        let taskId = UIApplication.shared.beginBackgroundTask(withName: "MultigravityStreamGrace") { [weak self] in
            let idToEnd = bgBox.withLock { current -> UIBackgroundTaskIdentifier in
                let prev = current
                current = .invalid
                return prev
            }
            let finishOnMain: @MainActor () -> Void = {
                if let self {
                    if self.backgroundTaskId == idToEnd {
                        self.backgroundTaskId = .invalid
                        self.activeBackgroundTaskBox = nil
                    }
                    self.disconnectStream()
                }
                if idToEnd != .invalid {
                    UIApplication.shared.endBackgroundTask(idToEnd)
                }
            }
            if Thread.isMainThread {
                MainActor.assumeIsolated {
                    finishOnMain()
                }
            } else {
                Task { @MainActor in
                    finishOnMain()
                }
            }
        }
        guard taskId != .invalid else {
            disconnectStream()
            return
        }
        bgBox.withLock { $0 = taskId }
        activeBackgroundTaskBox = bgBox
        backgroundTaskId = taskId
        backgroundDisconnectTask?.cancel()
        backgroundDisconnectTask = Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: graceSeconds * 1_000_000_000)
            guard !Task.isCancelled else { return }
            self?.disconnectStream()
        }
    }
    
}
