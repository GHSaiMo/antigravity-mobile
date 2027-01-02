import Foundation
import Observation
import os
import UIKit
import SwiftUI

public struct MarkdownFileViewerData: Identifiable, Sendable, Equatable {
    public let id: String
    public var title: String
    public let uri: String
    public var content: String
    public var summary: String?
    public var isLoading: Bool
    public var isRefreshing: Bool
    public var errorMessage: String?
    public var canProceed: Bool
    public var cachedFileURL: URL?
    public var isCached: Bool
    
    public init(
        id: String,
        title: String,
        uri: String,
        content: String = "",
        summary: String? = nil,
        isLoading: Bool = false,
        isRefreshing: Bool = false,
        errorMessage: String? = nil,
        canProceed: Bool = false,
        cachedFileURL: URL? = nil,
        isCached: Bool = false
    ) {
        self.id = id
        self.title = title
        self.uri = uri
        self.content = content
        self.summary = summary
        self.isLoading = isLoading
        self.isRefreshing = isRefreshing
        self.errorMessage = errorMessage
        self.canProceed = canProceed
        self.cachedFileURL = cachedFileURL
        self.isCached = isCached
    }
}

public struct DocumentActionItem: Identifiable, Sendable, Equatable {
    public let id: String
    public let uri: String
    public let fileName: String
    public let isPresentation: Bool
    public let isSpreadsheet: Bool
    
    public init(uri: String, fileName: String) {
        self.id = uri
        self.uri = uri
        self.fileName = fileName
        let lower = fileName.lowercased()
        self.isPresentation = lower.hasSuffix(".pptx") || lower.hasSuffix(".ppt") || lower.hasSuffix(".key")
        self.isSpreadsheet = lower.hasSuffix(".xlsx") || lower.hasSuffix(".xls") || lower.hasSuffix(".numbers") || lower.hasSuffix(".csv")
    }
}

@Observable

@MainActor
public final class ChatViewModel {
    public static var activeCascadeId: String = ""

    public var cascadeId: String {
        didSet {
            if !cascadeId.isEmpty {
                Self.activeCascadeId = cascadeId
            }
        }
    }
    public let initialTitle: String
    public var currentTitle: String
    public var workspaceName: String = "Chat"
    public var workspaceUri: String? = nil
    public var isScheduledTask: Bool = false
    public var isNewConversation: Bool
    /// 仅当尚未在服务端创建真实 cascadeId（即本地未发送草稿）时为 true；服务端已有但 0 步的空会话仍需对齐桌面端模型。
    public var isDraftConversation: Bool {
        cascadeId.isEmpty || cascadeId.hasPrefix("local_draft_") || cascadeId.hasPrefix("draft_")
    }
    public var draftProject: ProjectItem?
    /// 草稿转正式会话后保留其落地时的真实工作区身份，避免导航闭包里残留的旧草稿 item 导致「在此工作区新开会话」跳回旧项目。
    public var materializedProject: ProjectItem? = nil
    public var activeWorkspaceProject: ProjectItem? {
        isDraftConversation ? (draftProject ?? materializedProject) : (materializedProject ?? draftProject)
    }
    public var draftSession: LocalDraftSession?
    public var originDraftId: String? = nil
    var isInitializing: Bool = true
    
    public var messages: [ChatMessage] = [] {
        didSet {
            messagesRevision &+= 1
            if isApplyingTailOnlyMutation {
                return
            }
            let sig = Self.computeStructuralSignature(for: messages)
            if sig != lastStructuralSignature {
                lastStructuralSignature = sig
                structuralMessagesRevision &+= 1
                syncTurnsCountIfNeeded()
            }
        }
    }
    public var turnOutline: [TurnOutlineItem] = [] {
        didSet {
            turnOutlineRevision &+= 1
            syncTurnsCountIfNeeded()
        }
    }
    /// Stored turn count updated only when the count actually changes so toolbar / HUD observers
    /// (e.g. `ChatToolbarPrincipalView` inside `.toolbar`) do not re-evaluate on every streaming token.
    public internal(set) var turnsCount: Int = 0
    @ObservationIgnored var latestTurnIndex: Int = 1
    @ObservationIgnored var isSuppressingTurnCountSync: Bool = false
    
    /// messages / turnOutline / chapterTitles 每次赋值（含整体替换与原地修改）都会递增的版本号，
    /// 用作 turns / chapters 缓存键：O(1) 比较，且不会漏掉列表中间消息或同名章节标题的变化。
    @ObservationIgnored var messagesRevision: UInt64 = 0
    @ObservationIgnored internal(set) var structuralMessagesRevision: UInt64 = 0
    @ObservationIgnored var lastStructuralSignature: Int = 0
    @ObservationIgnored var isApplyingTailOnlyMutation: Bool = false
    @ObservationIgnored var turnOutlineRevision: UInt64 = 0
    @ObservationIgnored var chapterTitlesRevision: UInt64 = 0
    @ObservationIgnored var _cachedTurnsKey: String = ""
    @ObservationIgnored var _cachedTurns: [ConversationTurn] = []
    @ObservationIgnored var _cachedChaptersKey: String = ""
    @ObservationIgnored var _cachedChapters: [ConversationChapter] = []

    public struct MessageTimestampDecoration {
        public let divider: String?
        public let prevTimestamp: String?
    }

    public struct CIRunTimelinePlacement: Equatable {
        public var leadingRuns: [CIRunItem] = []
        public var byMessageId: [String: [CIRunItem]] = [:]
    }

    @ObservationIgnored var _cachedSubagentGroupingRev: UInt64 = .max
    @ObservationIgnored var _cachedSubagentGrouping: (groupByHeadId: [String: [SubagentItem]], absorbedIds: Set<String>) = ([:], [])
    @ObservationIgnored var _cachedSideQuestionsRev: UInt64 = .max
    @ObservationIgnored var _cachedSideQuestionsInput: [SideQuestionCardItem] = []
    @ObservationIgnored var _cachedSideQuestionsMap: [String: [SideQuestionCardItem]] = [:]
    @ObservationIgnored var _cachedCIRunsRev: UInt64 = .max
    @ObservationIgnored var _cachedCIRunsInput: [CIRunItem] = []
    @ObservationIgnored var _cachedCIRunsHidden: Set<String> = []
    @ObservationIgnored var _cachedCIRunsHasMore: Bool = false
    @ObservationIgnored var _cachedCIRunsIsSideBranch: Bool = false
    @ObservationIgnored var _cachedCIRunsPlacement: CIRunTimelinePlacement = CIRunTimelinePlacement()
    @ObservationIgnored var _firstSeenCIRunAnchorById: [String: String] = [:]
    @ObservationIgnored var _cachedTimestampDecorationsBySlice: [String: (key: String, map: [String: MessageTimestampDecoration])] = [:]

    static func computeStructuralSignature(for messages: [ChatMessage]) -> Int {
        var hasher = Hasher()
        hasher.combine(messages.count)
        for msg in messages {
            hasher.combine(msg.id)
            hasher.combine(msg.effectiveStepIndex)
            hasher.combine(msg.timestamp)
            hasher.combine(msg.startedAt)
            switch msg.sender {
            case .user: hasher.combine(1)
            case .agent: hasher.combine(2)
            case .toolBatch: hasher.combine(3)
            case .error: hasher.combine(4)
            case .subagent:
                hasher.combine(5)
                hasher.combine(msg.subagent)
            case .workflow: hasher.combine(6)
            case .stepPlan: hasher.combine(7)
            case .answeredQuestion: hasher.combine(8)
            }
        }
        return hasher.finalize()
    }

    func cachedConsecutiveSubagentGrouping() -> (groupByHeadId: [String: [SubagentItem]], absorbedIds: Set<String>) {
        if _cachedSubagentGroupingRev == structuralMessagesRevision {
            return _cachedSubagentGrouping
        }
        var groupByHeadId: [String: [SubagentItem]] = [:]
        var absorbedIds: Set<String> = []
        var i = 0
        while i < messages.count {
            if messages[i].sender == .subagent, let firstSub = messages[i].subagent {
                var runSubs: [SubagentItem] = [firstSub]
                var j = i + 1
                while j < messages.count, messages[j].sender == .subagent, let nextSub = messages[j].subagent {
                    runSubs.append(nextSub)
                    j += 1
                }
                if runSubs.count >= 2 {
                    groupByHeadId[messages[i].id] = runSubs
                    for k in (i + 1)..<j {
                        absorbedIds.insert(messages[k].id)
                    }
                }
                i = j
            } else {
                i += 1
            }
        }
        _cachedSubagentGroupingRev = structuralMessagesRevision
        _cachedSubagentGrouping = (groupByHeadId, absorbedIds)
        return _cachedSubagentGrouping
    }

    func cachedSideQuestionsByAnchorMessageId() -> [String: [SideQuestionCardItem]] {
        guard !sideQuestions.isEmpty, !messages.isEmpty else { return [:] }
        if _cachedSideQuestionsRev == structuralMessagesRevision && _cachedSideQuestionsInput == sideQuestions {
            return _cachedSideQuestionsMap
        }
        let loadedIds = Set(messages.map(\.id))
        let firstLoadedStep = messages.compactMap(\.effectiveStepIndex).min() ?? 0
        var map: [String: [SideQuestionCardItem]] = [:]

        for item in sideQuestions {
            if let anchorId = item.anchorMessageId, !anchorId.isEmpty, loadedIds.contains(anchorId) {
                map[anchorId, default: []].append(item)
                continue
            }
            if let forkStep = item.forkStepIndex, forkStep >= firstLoadedStep {
                if let match = messages.last(where: { msg in
                    guard let si = msg.effectiveStepIndex else { return false }
                    return si <= forkStep && (msg.isAgent || msg.isUser)
                }) ?? messages.last(where: { ($0.effectiveStepIndex ?? Int.max) <= forkStep }) {
                    map[match.id, default: []].append(item)
                    continue
                }
            }
            if item.forkStepIndex == nil, let lastId = messages.last?.id {
                map[lastId, default: []].append(item)
            }
        }
        _cachedSideQuestionsRev = structuralMessagesRevision
        _cachedSideQuestionsInput = sideQuestions
        _cachedSideQuestionsMap = map
        return map
    }

    private static func timelineEpoch(for message: ChatMessage) -> Double? {
        let raw = message.isToolBatch
            ? (message.startedAt ?? message.timestamp)
            : (message.timestamp ?? message.startedAt)
        return MessageTimestampFormatter.parseDate(raw)?.timeIntervalSinceReferenceDate
    }

    private static func compareCIRunsChronologically(_ lhs: CIRunItem, _ rhs: CIRunItem) -> Bool {
        let ta = MessageTimestampFormatter.parseDate(lhs.startedAt ?? lhs.updatedAt)?.timeIntervalSinceReferenceDate
        let tb = MessageTimestampFormatter.parseDate(rhs.startedAt ?? rhs.updatedAt)?.timeIntervalSinceReferenceDate
        if let ta, let tb, abs(ta - tb) > 0.001 {
            return ta < tb
        }
        return lhs.runId < rhs.runId
    }

    func cachedCIRunsTimelinePlacement() -> CIRunTimelinePlacement {
        let isSideBranch = branchOrigin?.isSideQuestion == true
        let visibleRuns = ciRuns.filter { !hiddenCIRunKeys.contains($0.id) }
        guard !visibleRuns.isEmpty, !messages.isEmpty else {
            return CIRunTimelinePlacement()
        }
        if _cachedCIRunsRev == structuralMessagesRevision
            && _cachedCIRunsInput == ciRuns
            && _cachedCIRunsHidden == hiddenCIRunKeys
            && _cachedCIRunsHasMore == hasMore
            && _cachedCIRunsIsSideBranch == isSideBranch {
            return _cachedCIRunsPlacement
        }

        // Map any absorbed consecutive-subagent message ID onto its visible group head row.
        var visibleIdForMessageId: [String: String] = [:]
        if !isSideBranch {
            let grouping = cachedConsecutiveSubagentGrouping()
            if !grouping.absorbedIds.isEmpty {
                var currentHeadId: String? = nil
                for msg in messages {
                    if grouping.groupByHeadId[msg.id] != nil {
                        currentHeadId = msg.id
                    } else if grouping.absorbedIds.contains(msg.id), let headId = currentHeadId {
                        visibleIdForMessageId[msg.id] = headId
                    } else {
                        currentHeadId = nil
                    }
                }
            }
        }
        let resolveVisibleId: (String) -> String = { rawId in
            visibleIdForMessageId[rawId] ?? rawId
        }

        let loadedIds = Set(messages.map(\.id))
        let messageSteps: [Int?] = messages.map { msg in
            if let si = msg.effectiveStepIndex { return si }
            if let maxToolStep = msg.toolDetails?.compactMap(\.stepIndex).max() { return maxToolStep }
            if let planStep = msg.stepPlan?.anchorStepIndex { return planStep }
            return nil
        }
        let firstLoadedStep = messageSteps.compactMap { $0 }.min() ?? 0
        let messageEpochs: [Double?] = messages.map(Self.timelineEpoch(for:))
        let hasAnyMessageEpoch = messageEpochs.contains { $0 != nil }

        var leading: [CIRunItem] = []
        var byMessage: [String: [CIRunItem]] = [:]

        for run in visibleRuns {
            // 1. Explicit anchorMessageId present in loaded messages.
            if let anchorId = run.anchorMessageId, !anchorId.isEmpty, loadedIds.contains(anchorId) {
                byMessage[resolveVisibleId(anchorId), default: []].append(run)
                continue
            }
            // 2. Explicit anchorStepIndex matched onto loaded messages.
            if let anchorStep = run.anchorStepIndex {
                if anchorStep >= firstLoadedStep {
                    var matchedId: String? = nil
                    for (idx, msg) in messages.enumerated() {
                        if msg.effectiveStepIndex == anchorStep
                            || (msg.toolDetails?.contains(where: { $0.stepIndex == anchorStep }) == true) {
                            matchedId = msg.id
                            break
                        }
                        if let ms = messageSteps[idx], ms <= anchorStep {
                            matchedId = msg.id
                        }
                    }
                    if let matchedId {
                        byMessage[resolveVisibleId(matchedId), default: []].append(run)
                        continue
                    }
                } else {
                    if !hasMore || run.isActive {
                        leading.append(run)
                    }
                    continue
                }
            }
            // 3. Chronological placement by run.startedAt (or updatedAt) against message timestamps.
            if hasAnyMessageEpoch,
               let runEpoch = MessageTimestampFormatter.parseDate(run.startedAt ?? run.updatedAt)?.timeIntervalSinceReferenceDate {
                var matchedId: String? = nil
                for (idx, epoch) in messageEpochs.enumerated() {
                    if let epoch, epoch <= runEpoch {
                        matchedId = messages[idx].id
                    }
                }
                if let matchedId {
                    byMessage[resolveVisibleId(matchedId), default: []].append(run)
                    continue
                }
                // Run started before the earliest timestamped message in the loaded slice.
                if !hasMore || run.isActive {
                    leading.append(run)
                }
                continue
            }
            // 4. Fallback when neither explicit anchor nor timestamps exist: pin to the message
            //    that was at the tail when this CI card first appeared so newer bubbles render below it.
            if let stickyId = _firstSeenCIRunAnchorById[run.id], loadedIds.contains(stickyId) {
                byMessage[resolveVisibleId(stickyId), default: []].append(run)
            } else if let lastId = messages.last?.id {
                _firstSeenCIRunAnchorById[run.id] = lastId
                byMessage[resolveVisibleId(lastId), default: []].append(run)
            }
        }

        leading.sort(by: Self.compareCIRunsChronologically)
        for key in byMessage.keys {
            byMessage[key]?.sort(by: Self.compareCIRunsChronologically)
        }

        let placement = CIRunTimelinePlacement(leadingRuns: leading, byMessageId: byMessage)
        _cachedCIRunsRev = structuralMessagesRevision
        _cachedCIRunsInput = ciRuns
        _cachedCIRunsHidden = hiddenCIRunKeys
        _cachedCIRunsHasMore = hasMore
        _cachedCIRunsIsSideBranch = isSideBranch
        _cachedCIRunsPlacement = placement
        return placement
    }

    func cachedTimestampDecorations(
        for fullSlice: [ChatMessage],
        visibleSlice: ArraySlice<ChatMessage>? = nil,
        sliceKey: String
    ) -> [String: MessageTimestampDecoration] {
        let target: ArraySlice<ChatMessage>
        if let visibleSlice {
            guard !visibleSlice.isEmpty else { return [:] }
            target = visibleSlice
        } else {
            guard !fullSlice.isEmpty else { return [:] }
            target = fullSlice[...]
        }
        let now = Date()
        let dayBucket = Int(now.timeIntervalSince1970 / 3600.0)
        let cacheKey = "\(structuralMessagesRevision)|\(fullSlice.count)|\(target.count)|\(target.first?.id ?? "")|\(target.last?.id ?? "")|\(dayBucket)"
        if let hit = _cachedTimestampDecorationsBySlice[sliceKey], hit.key == cacheKey {
            return hit.map
        }

        var prevDate: Date? = nil
        var prevISO: String? = nil
        if let firstTargetId = target.first?.id,
           let firstFullIdx = fullSlice.lastIndex(where: { $0.id == firstTargetId }),
           firstFullIdx > 0 {
            var idx = firstFullIdx - 1
            while idx >= 0 {
                let candidate = fullSlice[idx]
                if (candidate.isUser || candidate.isAgent),
                   let date = MessageTimestampFormatter.parseDate(candidate.timestamp) {
                    prevDate = date
                    prevISO = candidate.timestamp
                    break
                }
                idx -= 1
            }
        }

        var map: [String: MessageTimestampDecoration] = [:]
        map.reserveCapacity(target.count)
        for msg in target {
            guard msg.isUser || msg.isAgent else { continue }
            guard let date = MessageTimestampFormatter.parseDate(msg.timestamp) else { continue }
            let divider = MessageTimestampFormatter.dividerLabel(for: date, previousDate: prevDate, now: now)
            map[msg.id] = MessageTimestampDecoration(divider: divider, prevTimestamp: prevISO)
            prevDate = date
            prevISO = msg.timestamp
        }
        _cachedTimestampDecorationsBySlice[sliceKey] = (cacheKey, map)
        return map
    }
    @ObservationIgnored nonisolated(unsafe) var draftSaveTask: Task<Void, Never>? = nil
    @ObservationIgnored nonisolated(unsafe) var draftRestoreTask: Task<Void, Never>? = nil
    @ObservationIgnored var draftMutationGeneration: UInt64 = 0
    @ObservationIgnored var isApplyingRemoteOrRestoringDraft: Bool = false
    @ObservationIgnored var lastLocalSendAt: Date = .distantPast
    @ObservationIgnored var revertedStepFloor: Int? = nil
    @ObservationIgnored var revertedStepFloorUntil: Date = .distantPast

    func filterActiveRevertFloor(_ incoming: [ChatMessage]) -> [ChatMessage] {
        guard let floor = revertedStepFloor else { return incoming }
        // Compare via timeIntervalSinceReferenceDate instead of `Date.>=` (see Conversation.swift:
        // avoids weak-linked `_$s10Foundation4DateV2geoiySbAC_ACtFZ` NULL jump on iOS 27.2.0).
        if Date().timeIntervalSinceReferenceDate >= revertedStepFloorUntil.timeIntervalSinceReferenceDate {
            revertedStepFloor = nil
            return incoming
        }
        return incoming.filter { msg in
            if let idx = msg.effectiveStepIndex ?? extractStepIndex(from: msg.id) ?? msg.stepPlan?.anchorStepIndex {
                return idx < floor
            }
            return true
        }
    }
    @ObservationIgnored var preSendMaxStepIndex: Int = -1

    /// 防止本地刚发送消息后，乱序到达的旧 HTTP/WebSocket 帧把已确认的新气泡（如 step-60）回退抹掉。
    /// 主动撤回（confirmUndo 会清空 lastLocalSendAt）与静默超过 8 秒后的桌面端回退不受影响。
    func shouldIgnoreStaleStepRegression(
        incomingMaxStep: Int,
        clientMaxStep: Int,
        allowExplicitReset: Bool = false
    ) -> Bool {
        guard incomingMaxStep < clientMaxStep else { return false }
        let recentlySent = Date().timeIntervalSince(lastLocalSendAt) < 8.0
        if allowExplicitReset && pendingOptimisticMessageId == nil && !recentlySent {
            return false
        }
        return pendingOptimisticMessageId != nil || isAwaitingResponse || recentlySent
    }
    
    /// 当前会话按问答轮次自动聚合的结构列表（融合服务端全量目录索引与本地已加载消息）
    public func isScheduledTaskPromptMessage(_ msg: ChatMessage, firstUserMessageId: String? = nil) -> Bool {
        guard msg.isUser else { return false }
        if msg.isScheduledTask == true { return true }
        guard isScheduledTask, !hasMore, !isSubagentSession else { return false }
        if let origin = branchOrigin, origin.isSideQuestion,
           let stepIdx = msg.effectiveStepIndex, stepIdx >= origin.forkStepIndex {
            return false
        }
        guard msg.clientMessageId == nil else { return false }
        let resolvedFirstId = firstUserMessageId ?? messages.first(where: { $0.isUser })?.id
        return resolvedFirstId == msg.id
    }

    func syncTurnsCountIfNeeded() {
        guard !isSuppressingTurnCountSync else { return }
        let metrics = ConversationTurnBuilder.turnMetrics(
            from: messages,
            outline: turnOutline.isEmpty ? nil : turnOutline
        )
        latestTurnIndex = metrics.lastTurnIndex
        if turnsCount != metrics.count {
            turnsCount = metrics.count
        }
    }

    func computeCachedTurns() -> [ConversationTurn] {
        let key = "\(messagesRevision)|\(turnOutlineRevision)|\(isRunning)|\(isAwaitingResponse)"
        if key == _cachedTurnsKey {
            return _cachedTurns
        }
        let built = ConversationTurnBuilder.buildTurns(
            from: messages,
            outline: turnOutline.isEmpty ? nil : turnOutline,
            isRunning: isRunning,
            isAwaitingResponse: isAwaitingResponse
        )
        _cachedTurnsKey = key
        _cachedTurns = built
        return built
    }

    public var turns: [ConversationTurn] {
        // 读取 messages 与 turnOutline 以保留 Observation 依赖追踪，版本号本身不被观察
        _ = messages
        _ = turnOutline
        return computeCachedTurns()
    }
    
    /// 超长会话自动拆分的章节列表（合并 Antigravity 2.30.0 GetChapterTitles 语义标题）
    public var chapters: [ConversationChapter] {
        let currentTurns = turns
        let titles = chapterTitles
        let key = "\(_cachedTurnsKey)|\(chapterTitlesRevision)"
        if key == _cachedChaptersKey {
            return _cachedChapters
        }
        let built = ConversationTurnBuilder.buildChapters(from: currentTurns, aiTitles: titles)
        _cachedChaptersKey = key
        _cachedChapters = built
        return built
    }
    
    public var selectedImageData: [Data] = []
    /// Non-image attachments (documents, archives, source files) of the current draft.
    public var selectedFiles: [DraftFile] = []
    /// One-shot message about rejected / failed attachments, shown as an alert by the view.
    public var attachmentNotice: String?
    /// Oversized videos awaiting user confirmation to hardware-compress into MP4 before uploading.
    public var pendingOversizedVideos: [PendingOversizedVideo] = []
    @ObservationIgnored var fileUploadTasks: [String: Task<Void, Never>] = [:]
    @ObservationIgnored nonisolated(unsafe) var networkRoutingObserver: NSObjectProtocol?

    deinit {
        if let observer = networkRoutingObserver {
            NotificationCenter.default.removeObserver(observer)
            networkRoutingObserver = nil
        }
        pollTask?.cancel()
        backgroundDisconnectTask?.cancel()
        draftSaveTask?.cancel()
        draftRestoreTask?.cancel()
        postSendSyncTask?.cancel()
        postTurnRefreshTask?.cancel()
        documentDownloadTask?.cancel()
        activeLoadMessagesTask?.cancel()
        postSendStopGuardTask?.cancel()
        mentionSearchTask?.cancel()
        undoPreviewTask?.cancel()
        justSyncedDismissTask?.cancel()
        deferredCachedPillTask?.cancel()
        for task in deliveryClearTasks.values { task.cancel() }
        for task in queueDeliveryClearTasks.values { task.cancel() }
        if let box = activeBackgroundTaskBox {
            let pendingId = box.withLock { current -> UIBackgroundTaskIdentifier in
                let prev = current
                current = .invalid
                return prev
            }
            if pendingId != .invalid {
                if Thread.isMainThread {
                    MainActor.assumeIsolated {
                        UIApplication.shared.endBackgroundTask(pendingId)
                    }
                } else {
                    DispatchQueue.main.async {
                        UIApplication.shared.endBackgroundTask(pendingId)
                    }
                }
            }
        }
    }
    /// One-shot flag to select the first `[placeholder]` after inserting a workflow template.
    public var pendingSelectFirstPlaceholder: Bool = false
    /// UTF-16 lower bound for searching `[placeholder]` so appended templates don't jump back to pre-existing brackets.
    public var pendingPlaceholderSearchStartUTF16: Int = 0
    /// Current UTF-16 selection range in the chat text input (only observed by child input/slash views).
    public var inputSelectionUTF16: NSRange = NSRange(location: 0, length: 0)
    /// True while an IME composition (marked text) is active in the chat text input.
    public var isInputMarkedTextActive: Bool = false
    /// One-shot target UTF-16 cursor offset applied after stripping a mid/leading slash command token.
    public var pendingCursorUTF16Offset: Int? = nil
    public var inputText: String = "" {
        didSet {
            guard !isInitializing, !isApplyingRemoteOrRestoringDraft else { return }
            markDraftMutated()
            scheduleDebouncedDraftSave()
            let key = draftKey
            if !key.isEmpty {
                RoamingDraftSyncManager.shared.noteLocalTextChanged(localKey: key, text: inputText)
            }
        }
    }
    
    public var draftKey: String {
        if !cascadeId.isEmpty {
            return cascadeId
        } else if let draftSession {
            return draftSession.id
        } else if let draftProject {
            return "draft_project_\(draftProject.id)"
        } else if let originDraftId {
            return originDraftId
        }
        return ""
    }
    
    public var emptyConversationTitle: String {
        if isPureChat {
            return String(localized: "新对话")
        }
        if !workspaceName.isEmpty && workspaceName != "Chat" {
            return workspaceName
        }
        if let draftProject, !draftProject.isPureChat {
            return draftProject.name
        }
        if let draftSession, !draftSession.project.isPureChat {
            return draftSession.project.name
        }
        return String(localized: "新对话")
    }
    
    public var isPureChat: Bool {
        if let draftProject {
            return draftProject.isPureChat
        }
        if let draftSession {
            return draftSession.project.isPureChat
        }
        if !workspaceName.isEmpty && workspaceName != "Chat" {
            return false
        }
        return true
    }
    
    @MainActor
    func markDraftMutated() {
        draftMutationGeneration &+= 1
        draftRestoreTask?.cancel()
        draftRestoreTask = nil
    }

    public func updateDraftImages(_ images: [Data]) {
        markDraftMutated()
        self.selectedImageData = images
        if var updated = draftSession {
            updated.draftImages = images
            updated.updatedAt = Date()
            self.draftSession = updated
            cacheManager.saveLocalDraftSession(updated)
        }
        saveCurrentDraft()
        let key = draftKey
        if !key.isEmpty && !isApplyingRemoteOrRestoringDraft {
            RoamingDraftSyncManager.shared.noteLocalImagesChanged(localKey: key, images: selectedImageData)
        }
    }
    
    public static let maxDraftImages = 10

    public func appendDraftImages(_ newImages: [Data]) {
        guard !newImages.isEmpty else { return }
        markDraftMutated()
        var current = self.selectedImageData
        current.append(contentsOf: newImages)
        if current.count > Self.maxDraftImages {
            current = Array(current.prefix(Self.maxDraftImages))
        }
        self.selectedImageData = current
        if var updated = draftSession {
            updated.draftImages = current
            updated.updatedAt = Date()
            self.draftSession = updated
            cacheManager.saveLocalDraftSession(updated)
        }
        saveCurrentDraft()
        let key = draftKey
        if !key.isEmpty && !isApplyingRemoteOrRestoringDraft {
            RoamingDraftSyncManager.shared.noteLocalImagesChanged(localKey: key, images: selectedImageData)
        }
    }
    
    public func removeDraftImage(at index: Int) {
        guard index >= 0, index < selectedImageData.count else { return }
        markDraftMutated()
        selectedImageData.remove(at: index)
        if var updated = draftSession {
            updated.draftImages = selectedImageData
            updated.updatedAt = Date()
            self.draftSession = updated
            cacheManager.saveLocalDraftSession(updated)
        }
        saveCurrentDraft()
        let key = draftKey
        if !key.isEmpty && !isApplyingRemoteOrRestoringDraft {
            RoamingDraftSyncManager.shared.noteLocalImagesChanged(localKey: key, images: selectedImageData)
        }
    }

    public func replaceDraftImage(at index: Int, with data: Data) {
        guard index >= 0, index < selectedImageData.count else { return }
        markDraftMutated()
        selectedImageData[index] = data
        if var updated = draftSession {
            updated.draftImages = selectedImageData
            updated.updatedAt = Date()
            self.draftSession = updated
            cacheManager.saveLocalDraftSession(updated)
        }
        saveCurrentDraft()
        let key = draftKey
        if !key.isEmpty && !isApplyingRemoteOrRestoringDraft {
            RoamingDraftSyncManager.shared.noteLocalImagesChanged(localKey: key, images: selectedImageData)
        }
    }
    
    func scheduleDebouncedDraftSave() {
        draftSaveTask?.cancel()
        if inputText.isEmpty {
            saveCurrentDraft(includeImages: false)
            return
        }
        draftSaveTask = Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: 350_000_000)
            guard !Task.isCancelled else { return }
            self?.saveCurrentDraft(includeImages: false)
        }
    }

    public func saveCurrentDraft(includeImages: Bool = true) {
        draftSaveTask?.cancel()
        draftSaveTask = nil
        guard !isInitializing else { return }
        let key = draftKey
        guard !key.isEmpty else { return }
        if includeImages {
            cacheManager.saveDraftImages(key: key, images: selectedImageData)
        }
        cacheManager.saveDraft(key: key, text: inputText)
        cacheManager.recordDraftDate(key: key)
        if !cascadeId.isEmpty && (messages.isEmpty || isNewConversation) {
            cacheManager.recordConversationTouch(cascadeId: cascadeId)
        }
        if let draftSession, key == draftSession.id {
            var updated = draftSession
            updated.draftText = inputText
            updated.draftImages = selectedImageData
            updated.draftSlashCommands = selectedSlashCommands
            updated.updatedAt = Date()
            self.draftSession = updated
            cacheManager.saveLocalDraftSession(updated)
        }
    }
    
    @MainActor
    public func restoreDraftsIfNeeded() {
        guard !isSending else { return }
        let key = draftKey
        guard !key.isEmpty else { return }
        let currentDraftSession = self.draftSession
        let capturedGen = self.draftMutationGeneration
        draftRestoreTask?.cancel()
        draftRestoreTask = Task { [weak self, key, currentDraftSession, capturedGen] in
            let restored = await Task.detached(priority: .userInitiated) { () -> (images: [Data], draft: String, files: [DraftFile], slashCommands: [SlashCommandOption]) in
                var cachedImages = await CacheManager.shared.getDraftImagesAsync(for: key)
                if cachedImages.isEmpty, let dSession = currentDraftSession, !dSession.draftImages.isEmpty {
                    cachedImages = dSession.draftImages
                    CacheManager.shared.saveDraftImages(key: key, images: cachedImages)
                }
                let cachedDraft = CacheManager.shared.getDraft(for: key)
                let resolvedDraft = !cachedDraft.isEmpty ? cachedDraft : (currentDraftSession?.draftText ?? "")
                let savedFiles = DraftFileStore.shared.load(key: key)
                let savedSlashes: [SlashCommandOption] = {
                    if let dSession = currentDraftSession, !dSession.draftSlashCommands.isEmpty {
                        return dSession.draftSlashCommands
                    }
                    return CacheManager.shared.getLocalDraftSession(id: key)?.draftSlashCommands ?? []
                }()
                return (cachedImages, resolvedDraft, savedFiles, savedSlashes)
            }.value
            guard !Task.isCancelled, let self else { return }
            guard !self.isSending, self.draftKey == key, self.draftMutationGeneration == capturedGen else { return }
            self.isApplyingRemoteOrRestoringDraft = true
            defer { self.isApplyingRemoteOrRestoringDraft = false }
            if !restored.images.isEmpty && self.selectedImageData.isEmpty {
                self.selectedImageData = restored.images
            }
            if !restored.files.isEmpty {
                self.applyRestoredDraftFiles(restored.files)
            }
            if !restored.draft.isEmpty && self.inputText.isEmpty {
                self.inputText = restored.draft
            }
            if !restored.slashCommands.isEmpty && self.selectedSlashCommands.isEmpty {
                self.selectedSlashCommands = restored.slashCommands
            }
        }
    }

    /// Seamlessly adopts a remote roaming draft update without echoing a local dirty edit back to the server.
    @MainActor
    public func applyRemoteDraft(
        text: String,
        images: [Data],
        files: [DraftFile],
        workspaceUri: String,
        workspaceName: String
    ) {
        guard !isSending else { return }
        draftSaveTask?.cancel()
        draftSaveTask = nil
        draftRestoreTask?.cancel()
        draftRestoreTask = nil
        isApplyingRemoteOrRestoringDraft = true
        defer { isApplyingRemoteOrRestoringDraft = false }

        if self.inputText != text {
            self.inputText = text
        }
        if self.selectedImageData != images {
            self.selectedImageData = images
        }
        if self.selectedFiles != files {
            self.selectedFiles = files
        }
        if isDraftConversation {
            let key = draftKey
            if !key.isEmpty, let updatedSession = cacheManager.getLocalDraftSession(id: key) {
                self.draftSession = updatedSession
                self.draftProject = updatedSession.project
                let isPure = updatedSession.project.isPureChat
                self.workspaceName = isPure ? "Chat" : updatedSession.project.name
                self.workspaceUri = isPure ? nil : (updatedSession.project.uri.isEmpty ? nil : updatedSession.project.uri)
                self.currentTitle = isPure ? String(localized: "新对话") : updatedSession.project.displayName
            } else {
                let trimmedUri = workspaceUri.trimmingCharacters(in: .whitespacesAndNewlines)
                if !trimmedUri.isEmpty {
                    self.workspaceUri = trimmedUri
                } else if workspaceName == "Chat" {
                    self.workspaceUri = nil
                }
                if !workspaceName.isEmpty && workspaceName != "Chat" {
                    self.workspaceName = workspaceName
                }
            }
        }
    }

    /// Clears composer state immediately when an authoritative remote tombstone (`sent` / `deleted` / `cleared`) arrives.
    /// Non-authoritative `"cleared"` tombstones only clear gateway-synced content (text/images/files) and preserve local-only composer chips.
    @MainActor
    public func clearFromRemoteTombstone(clearComposerTokens: Bool = true) {
        draftSaveTask?.cancel()
        draftSaveTask = nil
        draftRestoreTask?.cancel()
        draftRestoreTask = nil
        for task in fileUploadTasks.values {
            task.cancel()
        }
        fileUploadTasks.removeAll()
        let activeDraftKey = draftKey
        if !activeDraftKey.isEmpty {
            DraftFileUploadManager.shared.cancelAll(draftKey: activeDraftKey)
        }

        isApplyingRemoteOrRestoringDraft = true
        defer { isApplyingRemoteOrRestoringDraft = false }
        if !self.inputText.isEmpty {
            self.inputText = ""
        }
        if !self.selectedImageData.isEmpty {
            self.selectedImageData = []
        }
        if !self.selectedFiles.isEmpty {
            self.selectedFiles = []
        }
        if clearComposerTokens {
            if !self.selectedSlashCommands.isEmpty {
                self.selectedSlashCommands = []
            }
            if !self.selectedContextItems.isEmpty {
                self.selectedContextItems = []
            }
        }
    }
    
    public var isLoading: Bool = false
    public var isRunning: Bool = false
    public var stepCount: Int = 0
    public var totalTools: Int = 0
    public var duration: String = String(localized: "0秒")
    public var hasMore: Bool = false
    public var nextOffset: Int = 0
    public var isLoadingOlder: Bool = false
    public var errorMessage: String? = nil
    public var hasError: Bool = false
    public var trajectoryErrorMessage: String? = nil
    public var cascadeConfigRaw: String? = nil
    public var contextMeter: ContextMeterItem? = nil
    public var isAwaitingResponse: Bool = false
    public var scrollToTurnStartTrigger: Int = 0
    public var scrollToBottomTrigger: Int = 0
    
    public func triggerScrollToBottom() {
        scrollToBottomTrigger &+= 1
    }
    
    public var canProceed: Bool = false
    public var proceedDismissed: Bool = false
    public var proceedArtifactUri: String? = nil
    public var pendingInteraction: PendingInteraction? = nil
    public var isSubmittingInteraction: Bool = false
    public var queuedMessages: [QueuedMessageItem] = []
    public var scheduledMessages: [ScheduledPromptItem] = []
    public var queueDeliveryMode: String = "merge"
    public var serverManagedQueueEnabled: Bool? = nil
    public var serverMessageDeliveryStrategy: String? = nil
    public var effectiveManagedQueueEnabled: Bool {
        serverManagedQueueEnabled ?? settings.managedQueueMergeEnabled
    }
    public var effectiveMessageDeliveryStrategy: String {
        serverMessageDeliveryStrategy ?? settings.messageDeliveryStrategy
    }
    public var isImmediateDeliveryStrategy: Bool {
        effectiveMessageDeliveryStrategy == "immediate"
    }
    public var runningTasks: [RunningTaskItem] = []

    @MainActor
    public func setQueueDeliveryMode(_ rawMode: String) {
        let nextMode = (rawMode == "sequential") ? "sequential" : "merge"
        let previousMode = queueDeliveryMode
        guard nextMode != previousMode else { return }
        queueDeliveryMode = nextMode
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        guard !cascadeId.isEmpty, let baseURL = settings.serverURL else { return }
        let cid = cascadeId
        Task { @MainActor [weak self] in
            guard let self else { return }
            do {
                let confirmed = try await self.apiClient.setQueueMode(cascadeId: cid, mode: nextMode, baseURL: baseURL)
                if self.cascadeId == cid {
                    self.queueDeliveryMode = confirmed
                }
            } catch {
                print("⚠️ Failed to persist queue mode: \(error)")
                if self.cascadeId == cid && self.queueDeliveryMode == nextMode {
                    self.queueDeliveryMode = previousMode
                }
            }
        }
    }

    @MainActor
    public func toggleQueueDeliveryMode() {
        setQueueDeliveryMode(queueDeliveryMode == "sequential" ? "merge" : "sequential")
    }
    public var globalBackgroundTasks: [GlobalBackgroundTaskItem] = []
    public var hasAnyBackgroundTasks: Bool { !runningTasks.isEmpty || !globalBackgroundTasks.isEmpty }
    /// 本会话派发的子代理（来自 stream，不入缓存）。
    public var subagents: [SubagentItem] = []
    /// 本会话关联的 Swarm 蜂群状态（来自 stream）。
    public var swarmBrief: SwarmBrief? = nil
    public var isSwarmActive: Bool { swarmBrief?.active == true }
    /// 本会话关联的单对话受限外链分享状态（来自 stream 或 /api/v1/shares）。
    public var activeGuestShare: GuestShareState? = nil
    public var isGuestShareBusy: Bool = false
    public var guestShareCreatePrompt: GuestShareCreatePrompt? = nil
    public var guestShareRiskPrompt: GuestShareElevatedRiskPrompt? = nil
    public var guestShareBannerNotice: String? = nil
    /// 非空说明当前会话本身就是子代理，界面只读。
    public var parentConversationId: String? = nil
    public var rootBrowserCascadeId: String {
        let parent = parentConversationId?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        return parent.isEmpty ? cascadeId : parent
    }
    public var subagentRole: String? = nil
    public var subagentModel: String? = nil
    public var isSubagentSession: Bool { !(parentConversationId ?? "").isEmpty }
    public var effectiveSubagentModel: String? {
        if let m = subagentModel?.trimmingCharacters(in: .whitespacesAndNewlines), !m.isEmpty { return m }
        if let m = contextMeter?.modelName?.trimmingCharacters(in: .whitespacesAndNewlines), !m.isEmpty { return m }
        if let m = activeModelName?.trimmingCharacters(in: .whitespacesAndNewlines), !m.isEmpty { return m }
        return nil
    }
    public var isSending: Bool = false
    public var viewingMarkdownFile: MarkdownFileViewerData? = nil
    public struct FailedDocumentDownload: Equatable, Sendable {
        public let uri: String
        public let fileName: String
        public let isHTML: Bool
    }

    public var isDownloadingDocument: Bool = false
    public var downloadingDocumentName: String = ""
    public var downloadProgress: Double = 0.0
    public var downloadBytesWritten: Int64 = 0
    public var downloadBytesTotal: Int64 = 0
    public var failedDocumentDownload: FailedDocumentDownload? = nil
    @ObservationIgnored nonisolated(unsafe) var documentDownloadTask: Task<Void, Never>? = nil
    @ObservationIgnored var activeDocumentDownloadID: UUID? = nil
    public var quickLookURL: URL? = nil
    public var quickLookTitle: String = ""
    public var htmlPreviewURL: URL? = nil
    public var htmlPreviewTitle: String = ""
    public var weChatArchiveItem: WeChatArchiveSessionItem? = nil
    /// 应用内沉浸式安全浏览器 URL (SFSafariViewController)
    public var inAppBrowserURL: URL? = nil

    // MARK: - Phase 3 State
    public var suggestedResponses: [String] = []
    public var suggestedResponseSource: String = ""
    public var dismissedPredictedSuggestion: String? = nil
    public var isPredictedSuggestion: Bool { suggestedResponseSource == "predicted" }
    public var activeFocus: String? = nil
    public var activeFocusStartedAt: String? = nil
    public var activePlan: StepPlanItem? = nil
    public var selectedContextItems: [ContextMentionItem] = []
    public var mentionCandidates: [ContextMentionItem] = []
    public var isLoadingMentions: Bool = false
    public var showMentionPicker: Bool = false
    public var mentionQuery: String = ""
    /// 外接键盘在 `/` 或 `@` 浮层中的当前高亮行（默认 nil 保持纯触屏零视觉噪音，按方向键出现淡靛蓝高亮；直接按 Tab/Return 默认确认索引 0）
    public var slashHighlightedIndex: Int? = nil
    public var mentionHighlightedIndex: Int? = nil
    /// 硬件键盘发送快捷键（`UIKeyCommand` / `pressesBegan`）共享去重时间戳，防双发
    @ObservationIgnored public var lastHardwareSendTriggerTime: TimeInterval = 0
    /// 通过长按 `+` 手动打开的 @ 引用浮窗，输入光标或文本变化不应意外关闭。
    @ObservationIgnored public var isMentionPickerManual: Bool = false
    /// 用户主动点关闭后，对当前正在编辑的 `@xxx` 片段保持静音，避免继续敲字时反复弹回。
    @ObservationIgnored public var isMentionPickerDismissedForCurrentAt: Bool = false
    public var permissionState: PermissionStateResponse = {
        let cached = PermissionStateResponse.canonicalMode(from: AppSettings.shared.cachedPermissionPreset)
        let label = PermissionStateResponse.localizedLabel(forMode: cached)
        return PermissionStateResponse(
            ok: true,
            preset: cached == "strict" ? "strict" : (cached == "default" ? "sandbox" : "auto"),
            mode: cached,
            label: label,
            isUnlocked: cached != "strict",
            globalMode: cached,
            globalLabel: label
        )
    }()
    /// 本地草稿会话在首轮发送前预设的本对话独立审核模式（nil 表示跟随全局默认）
    public var localDraftPermissionMode: String? = nil
    @ObservationIgnored var permissionRequestGen: Int = 0
    @ObservationIgnored var lastConfirmedPermissionState: PermissionStateResponse? = nil
    public var trustStatus: ProjectTrustStatusResponse? = nil
    public var isUpdatingTrust: Bool = false
    public var btwEntries: [BtwSideQuestionEntry] = []
    public var branchOrigin: SideQuestionOrigin? = nil
    public var sideQuestions: [SideQuestionCardItem] = []
    public var ciRuns: [CIRunItem] = []
    public var hiddenCIRunKeys: Set<String> = []

    @MainActor
    public func refreshCIRun(_ run: CIRunItem) async {
        guard let baseURL = AppSettings.shared.gatewayURL else { return }
        if let updated = try? await APIClient.shared.fetchGitHubActionsRuns(
            cascadeId: cascadeId,
            urls: run.url.isEmpty ? [] : [run.url],
            refresh: true,
            baseURL: baseURL
        ) {
            self.ciRuns = updated
        }
    }

    @MainActor
    public func toggleCIWatch(_ run: CIRunItem, enabled: Bool? = nil, autoWatchRepo: Bool? = nil) async {
        guard let baseURL = AppSettings.shared.gatewayURL else { return }
        if let res = try? await APIClient.shared.toggleGitHubActionsWatch(
            run: run,
            cascadeId: cascadeId,
            enabled: enabled,
            autoWatchRepo: autoWatchRepo,
            baseURL: baseURL
        ) {
            self.ciRuns = self.ciRuns.map { item in
                guard item.id == run.id else { return item }
                return CIRunItem(
                    host: item.host,
                    owner: item.owner,
                    repo: item.repo,
                    runId: item.runId,
                    runAttempt: item.runAttempt,
                    workflowName: item.workflowName,
                    displayTitle: item.displayTitle,
                    event: item.event,
                    headBranch: item.headBranch,
                    headSha: item.headSha,
                    url: item.url,
                    status: item.status,
                    conclusion: item.conclusion,
                    startedAt: item.startedAt,
                    updatedAt: item.updatedAt,
                    primaryJobIndex: item.primaryJobIndex,
                    completedJobs: item.completedJobs,
                    totalJobs: item.totalJobs,
                    jobs: item.jobs,
                    watching: res.watching ?? item.watching,
                    autoWatchRepo: res.autoWatchRepo ?? item.autoWatchRepo,
                    source: item.source,
                    anchorMessageId: item.anchorMessageId,
                    anchorStepIndex: item.anchorStepIndex
                )
            }
        }
    }

    @MainActor
    public func hideCIRun(_ run: CIRunItem) {
        hiddenCIRunKeys.insert(run.id)
    }
    public var isStartingBtw: Bool = false
    public var isPromotingSideQuestion: Bool = false
    public var isSideQuestionSession: Bool { branchOrigin?.isSideQuestion == true }
    public var activeTerminals: [TerminalItem] = []
    public var isForkingConversation: Bool = false
    /// 发送消息后的短暂防误触保护期（防止手指连点两下把刚发出的消息直接点成停止）
    public var isPostSendStopGuarded: Bool = false
    @ObservationIgnored nonisolated(unsafe) var postSendStopGuardTask: Task<Void, Never>? = nil
    @ObservationIgnored nonisolated(unsafe) var postSendSyncTask: Task<Void, Never>? = nil
    @ObservationIgnored nonisolated(unsafe) var postTurnRefreshTask: Task<Void, Never>? = nil
    @ObservationIgnored nonisolated(unsafe) var mentionSearchTask: Task<Void, Never>? = nil

    @MainActor
    public func armPostSendStopGuard(duration: TimeInterval = 0.65) {
        isPostSendStopGuarded = true
        postSendStopGuardTask?.cancel()
        postSendStopGuardTask = Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: UInt64(duration * 1_000_000_000))
            guard let self, !Task.isCancelled else { return }
            while self.isSending && !Task.isCancelled {
                try? await Task.sleep(nanoseconds: 100_000_000)
            }
            guard !Task.isCancelled else { return }
            withAnimation(.easeOut(duration: 0.16)) {
                self.isPostSendStopGuarded = false
            }
        }
    }

    @MainActor
    public func clearPostSendStopGuard() {
        postSendStopGuardTask?.cancel()
        postSendStopGuardTask = nil
        isPostSendStopGuarded = false
    }
    
    @MainActor
    public func openInAppBrowser(url: URL) {
        self.inAppBrowserURL = url
    }
    
    @MainActor
    public func closeInAppBrowser() {
        self.inAppBrowserURL = nil
    }
    
    // Revert / Undo State
    public var revertPreview: RevertPreviewResponse? = nil
    public var activeUndoMessage: ChatMessage? = nil
    public var showConfirmUndoSheet: Bool = false
    public var isReverting: Bool = false
    public var isLoadingRevertPreview: Bool = false
    public var undoErrorMessage: String? = nil
    @ObservationIgnored nonisolated(unsafe) var undoPreviewTask: Task<Void, Never>? = nil
    public var focusInputTrigger: Int = 0

    // 本会话改动 / Git 提交 / Markdown 导出
    /// 进程内按网关与作用域缓存的斜杠命令列表：新建草稿首帧即可复用，切会话后按目标节点作用域刷新。
    static var cachedSlashCommandsByServer: [String: [SlashCommandOption]] = [:]
    @ObservationIgnored var slashCommandsLoadedScopeKey: String = ""
    @ObservationIgnored var slashCommandsInFlightScopeKey: String = ""
    /// 斜杠命令菜单（首次键入 "/" 时懒加载）与输入框里已选中的命令标签列表（有序去重）。
    public var slashCommands: [SlashCommandOption] = []
    public var isLoadingSlashCommands: Bool = false
    public var selectedSlashCommands: [SlashCommandOption] = []

    public var changesSheet: ChangesSheetState? = nil
    public var gitSheet: GitSheetState? = nil
    /// Commit / Changes 快捷按钮的动态可见性：会话没有 Git 工作区、或没有文件变动及 PR 时不显示。
    public var hasGitChanges: Bool = false
    public var hasUncommittedFiles: Bool = false
    public var gitBranch: String? = nil
    public var uncommittedFileCount: Int = 0
    public var gitChipLabel: String = {
        switch AppUILanguage.current {
        case .zhHans, .zhHant: return "提交"
        case .ja: return "コミット"
        case .ko: return "커밋"
        case .ru: return "Коммит"
        case .uk: return "Коміт"
        case .en, .tr, .vi, .ptBR, .es, .de, .fr, .id, .th, .it, .pl, .ar, .he, .ms: return "Commit"
        }
    }()
    public var hasSessionChanges: Bool = false
    public var exportedMarkdownFile: ExportedMarkdownFile? = nil
    /// Antigravity 2.30.0 GetChapterTitles 生成的章节标题缓存（key: "start:end" 或 "start:s"）
    public var chapterTitles: [String: String] = [:] {
        didSet { chapterTitlesRevision &+= 1 }
    }
    public var isLoadingChapterTitles: Bool = false
    
    /// ID of the first message of the latest response turn (e.g., tool batch or agent response following the last user message)
    public var latestTurnStartMessageId: String? {
        guard let lastUserIdx = messages.lastIndex(where: { $0.sender == .user }) else {
            return messages.first(where: { $0.sender != .user })?.id ?? messages.first?.id
        }
        let subsequent = messages.suffix(from: lastUserIdx + 1)
        return subsequent.first?.id
    }
    
    public var isUnreadOnEntry: Bool = false
    public var initialConversationStatus: ConversationItem.ConversationStatus? = nil
    /// True when local cached messages are known from the list summary to be behind the server
    /// (newer `stepCount` or conversation just finished running) until the first live WS/HTTP frame lands.
    public var isEntryCacheKnownStale: Bool = false
    /// Incremented immediately after the first live WS or HTTP snapshot finishes updating `messages`.
    public var liveSyncCompletedTick: Int = 0
    @ObservationIgnored var hasDeliveredFirstLiveSyncTick: Bool = false
    @ObservationIgnored var expectedStepCountOnEntry: Int = 0

    func recordEntrySnapshot(isLagging: Bool, isForegroundFetch: Bool) {
        if isLagging {
            isEntryCacheKnownStale = true
            return
        }
        if isEntryCacheKnownStale { isEntryCacheKnownStale = false }
        if !hasDeliveredFirstLiveSyncTick || isForegroundFetch {
            hasDeliveredFirstLiveSyncTick = true
            liveSyncCompletedTick &+= 1
        }
    }

    /// True while showing cached messages before the first live server snapshot confirms freshness.
    public var isShowingCachedMessages: Bool = false
    /// True while fetching live updates on top of cached messages (drives subtle animated sync pill).
    public var isSyncingLive: Bool = false
    /// Non-nil when refreshing cached messages could not complete (drives calm cached refresh pill without wiping messages).
    public var syncFailureWhileCached: Bool = false
    public var isRetryingSync: Bool = false
    /// Briefly true (~1.1s) after a visible syncing/cached pill transitions cleanly to synced (drives green "已同步" pill).
    public var showJustSyncedPill: Bool = false
    @ObservationIgnored nonisolated(unsafe) var justSyncedDismissTask: Task<Void, Never>? = nil
    @ObservationIgnored nonisolated(unsafe) var deferredCachedPillTask: Task<Void, Never>? = nil

    static func isCancellationError(_ error: Error) -> Bool {
        let isURLCancelled: Bool = {
            if let urlErr = error as? URLError, urlErr.code == .cancelled { return true }
            let nsErr = error as NSError
            return nsErr.domain == NSURLErrorDomain && nsErr.code == NSURLErrorCancelled
        }()
        let isServerOrAppError: Bool
        let rawNetworkMsg: String?
        if let apiError = error as? APIError {
            switch apiError {
            case .networkError(let msg):
                isServerOrAppError = false
                rawNetworkMsg = msg
            case .serverError, .upstreamNotConnected, .decodingError, .invalidURL:
                isServerOrAppError = true
                rawNetworkMsg = nil
            }
        } else {
            isServerOrAppError = false
            rawNetworkMsg = error.localizedDescription
        }
        return ConversationListSyncPolicy.isLocalCancellation(
            taskCancelled: Task.isCancelled,
            isCancellationErrorType: error is CancellationError,
            isURLCancelledError: isURLCancelled,
            isServerOrApplicationError: isServerOrAppError,
            rawNetworkMessage: rawNetworkMsg
        )
    }

    @MainActor
    func markLiveSyncCompleted(wasVisible: Bool) {
        deferredCachedPillTask?.cancel()
        deferredCachedPillTask = nil
        self.isShowingCachedMessages = false
        self.isSyncingLive = false
        self.syncFailureWhileCached = false
        self.isRetryingSync = false
        self.errorMessage = nil
        guard wasVisible, !messages.isEmpty, !isDraftConversation, !hasActiveSendDelivery else { return }
        justSyncedDismissTask?.cancel()
        showJustSyncedPill = true
        justSyncedDismissTask = Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: 550_000_000)
            guard !Task.isCancelled, let self else { return }
            self.showJustSyncedPill = false
        }
    }
    /// Real-time staged entry loading progress (from WS `type == "progress"` frames).
    public var loadingProgressPercent: Int = 8
    public var loadingStageLabel: String = String(localized: "正在连接网关…")
    public var loadingStepDetail: String? = nil
    /// Attention dismissal flags synced from gateway.
    public var errorDismissed: Bool = false
    public var interactionDismissed: Bool = false
    /// Monotonic gateway causal revision for attention dismissals, with 2s wall-clock fallback for older gateways.
    @ObservationIgnored var ackedAttentionRev: Int64 = 0
    @ObservationIgnored var attentionDismissInFlight: Int = 0
    @ObservationIgnored var localAttentionDismissedAt: Date = .distantPast
    @ObservationIgnored var localAttentionDismissedStepCount: Int = -1

    @MainActor
    func shouldIgnoreStaleAttentionFrame(incomingRev: Int64, incomingSteps: Int) -> Bool {
        if incomingRev > self.ackedAttentionRev {
            self.ackedAttentionRev = incomingRev
        }
        if self.attentionDismissInFlight > 0 {
            return true
        }
        if self.ackedAttentionRev > 0 {
            return incomingRev < self.ackedAttentionRev
        }
        return incomingSteps == self.localAttentionDismissedStepCount
            && Date().timeIntervalSince(self.localAttentionDismissedAt) < 2.0
    }

    @MainActor
    public func dismissCurrentAttention(kind: String) async {
        guard !cascadeId.isEmpty, let url = settings.serverURL else { return }
        self.localAttentionDismissedAt = Date()
        self.localAttentionDismissedStepCount = self.stepCount
        self.attentionDismissInFlight += 1
        defer { self.attentionDismissInFlight = max(0, self.attentionDismissInFlight - 1) }
        if kind == "error" || kind == "all" {
            self.errorDismissed = true
        }
        if kind == "interaction" || kind == "all" {
            self.interactionDismissed = true
            self.pendingInteraction = nil
        }
        if kind == "proceed" || kind == "all" {
            self.proceedDismissed = true
            self.canProceed = false
        }
        if let rev = await apiClient.dismissAttentionWithRev(
            cascadeId: cascadeId,
            kind: kind,
            totalSteps: stepCount,
            restore: false,
            baseURL: url
        ) {
            if rev > 0 {
                if rev > self.ackedAttentionRev {
                    self.ackedAttentionRev = rev
                }
                self.localAttentionDismissedAt = .distantPast
            }
        }
    }

    @MainActor
    public func retryLiveSync() async {
        guard !isRetryingSync else { return }
        deferredCachedPillTask?.cancel()
        deferredCachedPillTask = nil
        justSyncedDismissTask?.cancel()
        showJustSyncedPill = false
        isRetryingSync = true
        isSyncingLive = true
        syncFailureWhileCached = false
        errorMessage = nil
        defer { isRetryingSync = false }
        _ = await ConnectionManager.shared.probeEndpoints()
        connectStream(force: true)
        await loadMessages(isBackgroundPoll: false)
    }
    
    /// Whether this conversation has an error (trajectory error, error status, or latest turn error)
    public var hasErrorState: Bool {
        guard !errorDismissed else { return false }
        return hasError || (initialConversationStatus?.isError == true) || (messages.last?.isError == true)
    }
    
    /// Whether the latest message from the Agent in this conversation is an unrecovered error message
    public var isLatestMessageError: Bool {
        // Hide Continue button while actively running, sending, awaiting response, or ignored
        guard !isActivelyRunning, !isSending, !errorDismissed else { return false }
        
        // 1. Direct check: if the very last message in the chat is an error
        if let last = messages.last {
            return last.isError
        }
        
        // 2. Turn check: in the latest turn (after the last user message),
        // check if the latest event was an unrecovered error
        if let lastUserIdx = messages.lastIndex(where: { $0.isUser }) {
            let subsequent = messages.suffix(from: lastUserIdx + 1)
            if let lastTurnMsg = subsequent.last {
                return lastTurnMsg.isError
            }
        } else if let lastMsg = messages.last {
            return lastMsg.isError
        }
        
        return false
    }
    
    /// Whether this conversation has an action requiring user input/interaction
    public var hasActionState: Bool {
        canProceed || pendingInteraction != nil || (initialConversationStatus?.needsAction == true)
    }
    
    /// Whether the conversation is currently actively running, executing tasks, or awaiting responses
    public var isActivelyRunning: Bool {
        isRunning
            || isAwaitingResponse
            || runningTasks.hasBlockingTasks
            || subagents.contains(where: \.isRunning)
            || (initialConversationStatus?.isRunning == true)
    }

    /// Whether a newly submitted user prompt must enter the managed queue rather than jumping ahead
    /// directly (false when Desktop strategy is "immediate"; otherwise true while running, awaiting
    /// background work, or whenever earlier items are already queued).
    public var shouldQueueNewMessage: Bool {
        guard !isImmediateDeliveryStrategy else { return false }
        return isActivelyRunning || !queuedMessages.isEmpty
    }
    
    /// Whether this conversation on entry has unread messages, error messages, or action messages
    public var shouldScrollToTurnStartOnEntry: Bool {
        guard !isActivelyRunning else { return false }
        if messages.last?.sender == .user { return false }
        if turnStartAnchorMessageId(in: messages) == nil { return false }
        return isUnreadOnEntry || hasErrorState || hasActionState
    }

    /// 后台新回复进入时的阅读起点锚点（规则 3 + 边界 3）：
    /// 1. 若最新一轮中存在用户刚刚发送的消息且其后已有新回复/结果，定位到该用户消息顶部；
    /// 2. 若最新一轮消息超过默认尾窗（15 条）导致用户消息不在当前列表，绝不回退到窗口第一条，
    ///    改为降级定位到本轮最后一条 Agent 文本结论开头；若仍无则返回 nil（由调用方安全落最底部）。
    public func turnStartAnchorMessageId(in visibleMessages: [ChatMessage]) -> String? {
        guard !visibleMessages.isEmpty else { return nil }
        guard visibleMessages.last?.sender != .user else { return nil }
        if let lastUserIdx = visibleMessages.lastIndex(where: { $0.sender == .user }) {
            if lastUserIdx < visibleMessages.count - 1 {
                return visibleMessages[lastUserIdx].id
            }
            return nil
        }
        return visibleMessages.last(where: { $0.sender == .agent })?.id
    }

    /// 当前会话已确认服务端消息中的最大步骤号（排除本地乐观气泡）。
    public var confirmedMaxStepIndex: Int {
        messages
            .filter { $0.id != pendingOptimisticMessageId && !$0.id.hasPrefix("optimistic-") }
            .compactMap { extractStepIndex(from: $0) }
            .max() ?? -1
    }

    /// 当前会话最后一条已确认服务端消息的 ID（排除本地乐观气泡）。
    public var lastConfirmedMessageId: String? {
        messages
            .last(where: { $0.id != pendingOptimisticMessageId && !$0.id.hasPrefix("optimistic-") })?
            .id
    }

    /// ID of the latest agent response message (the actual text bubble from the agent, not tool batches).
    /// Strictly checks AFTER the latest user message, or falls back to the latest agent bubble (never the oldest).
    public var latestAgentMessageId: String? {
        latestAgentMessageId(in: messages)
    }

    /// 返回指定渲染切片内最新一轮 Agent 回复的起始消息 ID（最后一条用户消息之后的首条 Agent 气泡）。
    /// 若最后一条本身就是用户消息（Agent 尚未产出回复），返回 nil；若最后一条用户消息已滚出尾窗，退回尾窗内最后一条 Agent 气泡。
    public func latestAgentMessageId(in rendered: [ChatMessage]) -> String? {
        guard !rendered.isEmpty, rendered.last?.sender != .user else { return nil }
        if let lastUserIdx = rendered.lastIndex(where: { $0.sender == .user }) {
            let subsequent = rendered.suffix(from: lastUserIdx + 1)
            return subsequent.first(where: { $0.sender == .agent })?.id
        }
        return rendered.last(where: { $0.sender == .agent })?.id
    }
    
    public var activeModel: String {
        didSet {
            settings.activeModel = activeModel
        }
    }
    
    /// 网关给出的模型完整展示名（如 "Gemini 3.8 Flash (High)"）；为空时界面回退到由 id 推断的名称。
    public var activeModelName: String? = nil
    /// 会话发起时间（ISO-8601），用于长图分享等场景。
    public var startedAt: String? = nil

    public var isClaudeActive: Bool {
        ModelDefaultsLogic.isClaude(activeModel)
    }
    
    /// 发给需要底层枚举的场景（网关 API 优先直接传 `activeModel` 规范/合成 ID）：
    /// 优先用模型目录里的枚举，合成 Orchestrator 回溯到对应 planner 枚举，最后再回退到内置枚举。
    public var activeModelEnum: String {
        if let known = ModelCatalogStore.shared.modelEnum(forID: activeModel) { return known }
        if let plannerID = ModelDefaultsLogic.resolvedPlannerModelID(forOrchestratorID: activeModel),
           let knownPlanner = ModelCatalogStore.shared.modelEnum(forID: plannerID) {
            return knownPlanner
        }
        if let staticPlanner = ModelDefaultsLogic.resolvedPlannerEnum(forID: activeModel) {
            return staticPlanner
        }
        switch activeModelProviderKind {
        case .claude: return "MODEL_PLACEHOLDER_M26"
        case .orchestrator: return "MODEL_PLACEHOLDER_M537"
        case .gemini, .other: return "MODEL_PLACEHOLDER_M532"
        }
    }
    
    /// 输入框上方胶囊的文字：紧凑短名展示（如 Carbon · High、Opus 5.5 · High 等）。
    public var activeModelDisplayName: String {
        ModelCatalogStore.shared.compactDisplayName(forID: activeModel)
    }

    public var activeModelProviderKind: ModelProviderKind {
        ModelDefaultsLogic.providerKind(forID: activeModel)
    }
    
    public func syncModel(from raw: String?) {
        guard !hasUserManuallySelectedModel else { return }
        guard let raw = raw, !raw.isEmpty else { return }
        let catalog = ModelCatalogStore.shared.catalog
        let target = ModelDefaultsLogic.resolveActive(
            raw: raw,
            current: activeModel,
            geminiDefault: settings.favoriteModel1,
            claudeDefault: settings.favoriteModel2,
            catalog: catalog
        )
        if activeModel != target {
            activeModel = target
            if target.caseInsensitiveCompare(raw.trimmingCharacters(in: .whitespacesAndNewlines)) != .orderedSame {
                activeModelName = nil
            }
        }
    }

    /// 实时模型目录刷新后（如切号或同账号 Pro 降级 Free）重新校验当前已打开会话的选中模型，
    /// 若已不在可用目录内则自动平滑回落，避免老会话沿用过期高级模型持续报错。
    public func revalidateActiveModelAgainstCatalog() {
        guard let catalog = ModelCatalogStore.shared.catalog, catalog.isLive else { return }
        let validated = ModelDefaultsLogic.validatedActive(
            activeModel,
            favorite1: settings.favoriteModel1,
            catalog: catalog
        )
        if validated.caseInsensitiveCompare(activeModel) != .orderedSame {
            activeModel = validated
            activeModelName = nil
            hasUserManuallySelectedModel = false
        }
    }
    
    var awaitingResponseSince: Date? = nil
    var pendingOptimisticMessageId: String? = nil
    /// Per-user-message server delivery receipt status keyed by message.id and/or "cid:<clientMessageId>".
    public var messageDeliveryStatusByKey: [String: MessageDeliveryStatus] = [:]
    /// Per-queued-item upload / delivery confirmation tracking keyed by clientMessageId.
    public var inFlightQueueClientIds: Set<String> = []
    public var recentlyDeliveredQueueClientIds: Set<String> = []
    public var confirmingQueueClientIds: Set<String> = []
    @ObservationIgnored nonisolated(unsafe) var deliveryClearTasks: [String: Task<Void, Never>] = [:]
    @ObservationIgnored nonisolated(unsafe) var queueDeliveryClearTasks: [String: Task<Void, Never>] = [:]

    public var hasPendingOrInFlightSend: Bool {
        if pendingOptimisticMessageId != nil { return true }
        if !cascadeId.isEmpty, PendingOptimisticSendStore.shared.activeRecord(for: cascadeId) != nil {
            return true
        }
        return false
    }

    /// True while a newly sent message or queued follow-up is actively showing delivery status.
    /// Suppresses generic "同步中" pills and cached-chat dimming so delivery feedback stays crystal clear.
    public var hasActiveSendDelivery: Bool {
        if hasPendingOrInFlightSend { return true }
        if !inFlightQueueClientIds.isEmpty || !confirmingQueueClientIds.isEmpty || !recentlyDeliveredQueueClientIds.isEmpty {
            return true
        }
        if !messageDeliveryStatusByKey.isEmpty { return true }
        return false
    }

    func deliveryKeys(for message: ChatMessage) -> [String] {
        var keys = [message.id]
        if let cid = message.clientMessageId?.trimmingCharacters(in: .whitespacesAndNewlines), !cid.isEmpty {
            keys.append("cid:\(cid)")
        }
        return keys
    }

    public func deliveryStatus(for message: ChatMessage) -> MessageDeliveryStatus? {
        guard message.isUser else { return nil }
        _ = PendingOptimisticSendStore.shared.revision
        if !cascadeId.isEmpty, let rec = PendingOptimisticSendStore.shared.activeRecord(for: cascadeId) {
            if rec.message.id == message.id {
                return rec.deliveryStatus
            }
            if let recCid = rec.message.clientMessageId, !recCid.isEmpty, recCid == message.clientMessageId {
                return rec.deliveryStatus
            }
        }
        if let direct = messageDeliveryStatusByKey[message.id] {
            return direct
        }
        if let cid = message.clientMessageId?.trimmingCharacters(in: .whitespacesAndNewlines), !cid.isEmpty,
           let byCid = messageDeliveryStatusByKey["cid:\(cid)"] {
            return byCid
        }
        return nil
    }

    public func queueDeliveryStatus(for item: QueuedMessageItem) -> MessageDeliveryStatus? {
        guard let cid = item.clientMessageId?.trimmingCharacters(in: .whitespacesAndNewlines), !cid.isEmpty else {
            return nil
        }
        if inFlightQueueClientIds.contains(cid) { return .sending }
        if confirmingQueueClientIds.contains(cid) { return .confirming }
        if recentlyDeliveredQueueClientIds.contains(cid) { return .delivered }
        return nil
    }

    @MainActor
    func setMessageDeliveryStatus(
        _ status: MessageDeliveryStatus?,
        forKeys keys: [String],
        autoClearAfter seconds: TimeInterval? = nil
    ) {
        let cleanKeys = keys.filter { !$0.isEmpty }
        for key in cleanKeys {
            deliveryClearTasks.removeValue(forKey: key)?.cancel()
            if let status {
                messageDeliveryStatusByKey[key] = status
                if let seconds, seconds > 0 {
                    let nanos = UInt64(seconds * 1_000_000_000)
                    deliveryClearTasks[key] = Task { @MainActor [weak self] in
                        try? await Task.sleep(nanoseconds: nanos)
                        guard !Task.isCancelled, let self else { return }
                        self.deliveryClearTasks.removeValue(forKey: key)
                        self.messageDeliveryStatusByKey.removeValue(forKey: key)
                    }
                }
            } else {
                messageDeliveryStatusByKey.removeValue(forKey: key)
            }
        }
    }

    @MainActor
    func markQueueItemDelivered(clientMessageId cid: String, holdSeconds: TimeInterval = 3.5) {
        guard !cid.isEmpty else { return }
        inFlightQueueClientIds.remove(cid)
        confirmingQueueClientIds.remove(cid)
        recentlyDeliveredQueueClientIds.insert(cid)
        queueDeliveryClearTasks.removeValue(forKey: cid)?.cancel()
        let nanos = UInt64(holdSeconds * 1_000_000_000)
        queueDeliveryClearTasks[cid] = Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: nanos)
            guard !Task.isCancelled, let self else { return }
            self.queueDeliveryClearTasks.removeValue(forKey: cid)
            self.recentlyDeliveredQueueClientIds.remove(cid)
        }
    }
    struct PendingOptimisticQueueItem {
        let id: String
        let text: String
        let media: [String]?
        let imageUrls: [String]?
        let createdAt: Date
        let enqueuedAfterMessageId: String?
        /// 随消息发给网关的客户端 id，用来在服务端队列里精确认出这一条。
        var clientMessageId: String? = nil
    }
    var pendingOptimisticQueueItems: [PendingOptimisticQueueItem] = []
    
    struct QueuedMessageTombstone: Equatable, Sendable {
        let id: String?
        let clientMessageId: String?
        let text: String
        let deletedAt: Date

        init(id: String?, clientMessageId: String? = nil, text: String, deletedAt: Date) {
            self.id = id
            self.clientMessageId = clientMessageId
            self.text = text
            self.deletedAt = deletedAt
        }
    }
    var deletedQueueItemTombstones: [QueuedMessageTombstone] = []
    var inFlightDeletingQueueIds: Set<String> = []
    var inFlightSendingQueueIds: Set<String> = []
    var isDispatchingMergedQueue: Bool = false
    @ObservationIgnored var inFlightQueueUploadTasks: [String: Task<Void, Never>] = [:]
    @ObservationIgnored var cancelledQueueClientIds: Set<String> = []
    var knownServerMessageIds: Set<String> = []

    @MainActor
    func cancelInFlightQueueUpload(clientMessageId: String?) {
        guard let cid = clientMessageId?.trimmingCharacters(in: .whitespacesAndNewlines), !cid.isEmpty else { return }
        if cancelledQueueClientIds.count > 128 {
            cancelledQueueClientIds.removeAll(keepingCapacity: true)
        }
        cancelledQueueClientIds.insert(cid)
        if let task = inFlightQueueUploadTasks.removeValue(forKey: cid) {
            task.cancel()
        }
        inFlightQueueClientIds.remove(cid)
        confirmingQueueClientIds.remove(cid)
        recentlyDeliveredQueueClientIds.remove(cid)
        queueDeliveryClearTasks.removeValue(forKey: cid)?.cancel()
    }
    @ObservationIgnored nonisolated(unsafe) var pollTask: Task<Void, Never>?
    var hasUserManuallySelectedModel: Bool = false
    var hasResolvedSessionModel: Bool = false
    public internal(set) var streamClient: StreamWebSocketClient
    let apiClient: APIClient
    let settings: AppSettings
    let activityManager: ActivityManager
    let cacheManager: CacheManager
    var lastResumeTime: Date = .distantPast
    @ObservationIgnored nonisolated(unsafe) var activeLoadMessagesTask: Task<Void, Never>? = nil
    @ObservationIgnored var activeLoadMessagesCascadeId: String? = nil
    @ObservationIgnored var activeLoadMessagesIsPoll: Bool = false
    @ObservationIgnored var activeLoadMessagesStartedAt: TimeInterval = 0
    @ObservationIgnored var activeLoadMessagesSeq: UInt64 = 0
    @ObservationIgnored var pendingLoadMessagesFollowUp: (cascadeId: String, isPoll: Bool)? = nil
    @ObservationIgnored var lastConnectedRouteURL: String? = nil
    @ObservationIgnored var backgroundTaskId: UIBackgroundTaskIdentifier = .invalid
    @ObservationIgnored nonisolated(unsafe) var activeBackgroundTaskBox: OSAllocatedUnfairLock<UIBackgroundTaskIdentifier>? = nil
    @ObservationIgnored nonisolated(unsafe) var backgroundDisconnectTask: Task<Void, Never>? = nil
    @ObservationIgnored let streamFrameFence = StreamDisplayLinkFence()
    @ObservationIgnored var decodedStreamMediaCache: [String: (rawMedia: [String], decoded: [Data])] = [:]
    @ObservationIgnored var lastUserCancelledAt: Date = .distantPast
    @ObservationIgnored var currentTurnHadRemoteApproval: Bool = false
    @ObservationIgnored public var historyEpoch: String? = nil
    
    public init(
        cascadeId: String,
        initialTitle: String,
        workspaceName: String = "Chat",
        isScheduledTask: Bool = false,
        isNewConversation: Bool = false,
        apiClient: APIClient? = nil,
        settings: AppSettings? = nil,
        cacheManager: CacheManager? = nil,
        isUnread: Bool = false,
        conversationStatus: ConversationItem.ConversationStatus? = nil,
        expectedStepCount: Int = 0,
        initialBranchOrigin: SideQuestionOrigin? = nil
    ) {
        self.cascadeId = cascadeId
        self.initialTitle = initialTitle
        self.currentTitle = initialTitle
        self.workspaceName = workspaceName
        self.isScheduledTask = isScheduledTask
        self.isNewConversation = isNewConversation
        self.isUnreadOnEntry = isUnread
        self.initialConversationStatus = conversationStatus
        self.expectedStepCountOnEntry = expectedStepCount
        self.branchOrigin = initialBranchOrigin
        let resolvedApiClient = apiClient ?? .shared
        let resolvedSettings = settings ?? .shared
        let resolvedCacheManager = cacheManager ?? .shared
        self.apiClient = resolvedApiClient
        self.settings = resolvedSettings
        self.activityManager = ActivityManager.shared
        self.cacheManager = resolvedCacheManager
        self.streamClient = StreamWebSocketClient()
        
        let isDraftCascade = cascadeId.hasPrefix("local_draft_") || cascadeId.hasPrefix("draft_")
        if isDraftCascade {
            self.originDraftId = cascadeId
            if let session = resolvedCacheManager.getLocalDraftSession(id: cascadeId) {
                self.draftSession = session
                self.draftProject = session.project
                self.workspaceUri = session.project.isPureChat ? nil : (session.project.uri.isEmpty ? nil : session.project.uri)
            }
            self.cascadeId = ""
            self.isNewConversation = true
        }
        
        let memCachedSession: CachedChatSession? = (!cascadeId.isEmpty && !isDraftCascade)
            ? resolvedCacheManager.loadMemoryCachedSession(for: cascadeId)
            : nil

        var initialModel = resolvedSettings.favoriteModel1
        var initialModelName: String? = nil
        var resolvedFromSessionCache = false
        if !cascadeId.isEmpty && !isDraftCascade {
            if let cached = memCachedSession,
               let cfg = cached.cascadeConfigRaw {
                if let enumName = ModelDefaultsLogic.extractModelEnum(fromConfig: cfg),
                   let knownID = ModelCatalogStore.shared.id(forEnum: enumName) {
                    initialModel = knownID
                    resolvedFromSessionCache = true
                } else {
                    let lower = cfg.lowercased()
                    if ModelDefaultsLogic.isClaude(lower) {
                        initialModel = ModelDefaultsLogic.providerKind(forID: resolvedSettings.favoriteModel2) == .claude
                            ? resolvedSettings.favoriteModel2
                            : ModelDefaultsLogic.fallbackClaude
                        resolvedFromSessionCache = true
                    } else if lower.contains("m667") || lower.contains("m681") || lower.contains("orch") {
                        initialModel = ModelDefaultsLogic.providerKind(forID: resolvedSettings.favoriteModel2) == .orchestrator
                            ? resolvedSettings.favoriteModel2
                            : ModelDefaultsLogic.fallbackOrchestrator
                        resolvedFromSessionCache = true
                    } else if lower.contains("m318") || lower.contains("m417") || lower.contains("m418") || lower.contains("m419") || lower.contains("gemini") {
                        initialModel = ModelDefaultsLogic.providerKind(forID: resolvedSettings.favoriteModel1) == .gemini
                            ? resolvedSettings.favoriteModel1
                            : ModelDefaultsLogic.fallbackGemini
                        resolvedFromSessionCache = true
                    }
                }
            }
            if !resolvedFromSessionCache,
               let desktopModel = ModelCatalogStore.shared.catalog?.desktopActiveModel, !desktopModel.isEmpty {
                initialModel = ModelDefaultsLogic.resolveActive(
                    raw: desktopModel,
                    current: initialModel,
                    geminiDefault: resolvedSettings.favoriteModel1,
                    claudeDefault: resolvedSettings.favoriteModel2
                )
                if let dName = ModelCatalogStore.shared.catalog?.desktopActiveModelName, !dName.isEmpty {
                    initialModelName = dName
                }
            }
        }
        self.hasResolvedSessionModel = resolvedFromSessionCache
        self.activeModel = initialModel
        self.activeModelName = initialModelName
        self.revalidateActiveModelAgainstCatalog()
        
        self.setupStreamClient()
        
        // Restore draft from memory cache without blocking @MainActor on disk I/O
        if let memDraftImgs = resolvedCacheManager.getMemoryDraftImages(for: cascadeId) {
            self.selectedImageData = memDraftImgs
        } else {
            self.selectedImageData = []
        }
        self.inputText = resolvedCacheManager.getDraft(for: cascadeId)
        self.isInitializing = false
        RoamingDraftSyncManager.shared.register(viewModel: self)
        self.restoreDraftsIfNeeded()
        
        // Instant restore from memory cache if warm; otherwise hydrate off-main-thread
        if let cached = memCachedSession {
            self.applyCachedSessionSnapshot(cached, cascadeId: cascadeId, resolvedCacheManager: resolvedCacheManager)
        } else if !cascadeId.isEmpty && !isDraftCascade && !isNewConversation {
            // 首帧即进入加载态，避免无内存缓存时先闪出空 ScrollView 消耗掉 .defaultScrollAnchor(.bottom)
            self.isLoading = true
            Task { @MainActor [weak self] in
                guard let self else { return }
                guard let coldCached = await resolvedCacheManager.loadSessionAsync(for: cascadeId) else { return }
                guard self.cascadeId == cascadeId, !self.hasDeliveredFirstLiveSyncTick,
                      self.messages.allSatisfy({ $0.id.hasPrefix("optimistic-") }) else { return }
                self.applyCachedSessionSnapshot(coldCached, cascadeId: cascadeId, resolvedCacheManager: resolvedCacheManager)
                if !self.hasUserManuallySelectedModel, !self.hasResolvedSessionModel, let cfg = coldCached.cascadeConfigRaw {
                    self.syncModel(from: ModelDefaultsLogic.extractModelEnum(fromConfig: cfg) ?? cfg)
                    self.hasResolvedSessionModel = true
                }
            }
        }
        if !cascadeId.isEmpty && !isDraftCascade {
            self.rehydratePendingOptimisticSendIfNeeded(for: cascadeId)
        }
    }


    public init(
        draftProject: ProjectItem,
        apiClient: APIClient? = nil,
        settings: AppSettings? = nil,
        cacheManager: CacheManager? = nil
    ) {
        self.cascadeId = ""
        let isPure = draftProject.isPureChat
        let title = isPure
            ? (draftProject.isCloud ? String(localized: "云端对话") : String(localized: "新对话"))
            : draftProject.displayName
        self.initialTitle = title
        self.currentTitle = title
        self.workspaceName = isPure ? "Chat" : draftProject.name
        self.workspaceUri = isPure ? nil : (draftProject.uri.isEmpty ? nil : draftProject.uri)
        self.isNewConversation = true
        self.draftProject = draftProject
        self.originDraftId = "draft_project_\(draftProject.id)"
        let resolvedCacheManager = cacheManager ?? .shared
        let resolvedSettings = settings ?? .shared
        self.apiClient = apiClient ?? .shared
        self.settings = resolvedSettings
        self.activityManager = ActivityManager.shared
        self.cacheManager = resolvedCacheManager
        self.streamClient = StreamWebSocketClient()
        self.activeModel = resolvedSettings.favoriteModel1
        let draftKey = "draft_project_\(draftProject.id)"
        let memImgs = resolvedCacheManager.getMemoryDraftImages(for: draftKey)
        self.selectedImageData = memImgs ?? []
        self.inputText = resolvedCacheManager.getDraft(for: draftKey)
        
        self.setupStreamClient()
        self.isInitializing = false
        RoamingDraftSyncManager.shared.register(viewModel: self)
        self.restoreDraftsIfNeeded()
    }
    
    public init(
        draftSession: LocalDraftSession,
        apiClient: APIClient? = nil,
        settings: AppSettings? = nil,
        cacheManager: CacheManager? = nil
    ) {
        self.cascadeId = ""
        let isPure = draftSession.project.isPureChat
        let title = isPure
            ? (draftSession.project.isCloud ? String(localized: "云端对话") : String(localized: "新对话"))
            : draftSession.project.displayName
        self.initialTitle = title
        self.currentTitle = title
        self.workspaceName = isPure ? "Chat" : draftSession.project.name
        self.workspaceUri = isPure ? nil : (draftSession.project.uri.isEmpty ? nil : draftSession.project.uri)
        self.isNewConversation = true
        self.draftSession = draftSession
        self.draftProject = draftSession.project
        self.originDraftId = draftSession.id
        let resolvedCacheManager = cacheManager ?? .shared
        let resolvedSettings = settings ?? .shared
        self.apiClient = apiClient ?? .shared
        self.settings = resolvedSettings
        self.activityManager = ActivityManager.shared
        self.cacheManager = resolvedCacheManager
        self.streamClient = StreamWebSocketClient()
        self.activeModel = resolvedSettings.favoriteModel1
        if let serverKey = resolvedSettings.serverURL?.absoluteString {
            let draftScopeSuffix: String = {
                if !isPure {
                    let pid = (draftSession.project.rawId?.isEmpty == false) ? draftSession.project.rawId : nil
                    let uri = draftSession.project.uri.isEmpty ? nil : draftSession.project.uri
                    if let key = pid ?? uri {
                        return "d:\(key)"
                    }
                }
                return "global"
            }()
            let scopedKey = "\(serverKey)|\(draftScopeSuffix)"
            if let scopedSlashes = Self.cachedSlashCommandsByServer[scopedKey], !scopedSlashes.isEmpty {
                self.slashCommands = scopedSlashes
                self.slashCommandsLoadedScopeKey = scopedKey
            } else if let cachedSlashes = Self.cachedSlashCommandsByServer[serverKey], !cachedSlashes.isEmpty {
                self.slashCommands = cachedSlashes
            }
        }
        let memImgs = resolvedCacheManager.getMemoryDraftImages(for: draftSession.id)
        let sessionImages = !draftSession.draftImages.isEmpty ? draftSession.draftImages : (memImgs ?? [])
        self.selectedImageData = sessionImages
        if !sessionImages.isEmpty {
            resolvedCacheManager.saveDraftImages(key: draftSession.id, images: sessionImages)
        }
        let existingDraft = resolvedCacheManager.getDraft(for: draftSession.id)
        self.inputText = existingDraft.isEmpty ? draftSession.draftText : existingDraft
        if !draftSession.draftSlashCommands.isEmpty {
            self.selectedSlashCommands = draftSession.draftSlashCommands
            self.focusInputTrigger &+= 1
        }
        
        self.setupStreamClient()
        self.isInitializing = false
        RoamingDraftSyncManager.shared.register(viewModel: self)
        let isBrandNewEmptyDraft = draftSession.draftText.isEmpty
            && sessionImages.isEmpty
            && draftSession.draftSlashCommands.isEmpty
            && existingDraft.isEmpty
            && Date().timeIntervalSince(draftSession.createdAt) < 2.0
        if !isBrandNewEmptyDraft {
            self.restoreDraftsIfNeeded()
        }
    }
    
}
