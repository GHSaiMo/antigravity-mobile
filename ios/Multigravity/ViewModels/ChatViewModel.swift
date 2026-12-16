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
    public private(set) var turnsCount: Int = 0
    
    /// messages / turnOutline / chapterTitles 每次赋值（含整体替换与原地修改）都会递增的版本号，
    /// 用作 turns / chapters 缓存键：O(1) 比较，且不会漏掉列表中间消息或同名章节标题的变化。
    @ObservationIgnored private var messagesRevision: UInt64 = 0
    @ObservationIgnored private(set) var structuralMessagesRevision: UInt64 = 0
    @ObservationIgnored private var lastStructuralSignature: Int = 0
    @ObservationIgnored var isApplyingTailOnlyMutation: Bool = false
    @ObservationIgnored private var turnOutlineRevision: UInt64 = 0
    @ObservationIgnored private var chapterTitlesRevision: UInt64 = 0
    @ObservationIgnored private var _cachedTurnsKey: String = ""
    @ObservationIgnored private var _cachedTurns: [ConversationTurn] = []
    @ObservationIgnored private var _cachedChaptersKey: String = ""
    @ObservationIgnored private var _cachedChapters: [ConversationChapter] = []

    public struct MessageTimestampDecoration {
        public let divider: String?
        public let prevTimestamp: String?
    }

    @ObservationIgnored private var _cachedSubagentGroupingRev: UInt64 = .max
    @ObservationIgnored private var _cachedSubagentGrouping: (groupByHeadId: [String: [SubagentItem]], absorbedIds: Set<String>) = ([:], [])
    @ObservationIgnored private var _cachedSideQuestionsRev: UInt64 = .max
    @ObservationIgnored private var _cachedSideQuestionsInput: [SideQuestionCardItem] = []
    @ObservationIgnored private var _cachedSideQuestionsMap: [String: [SideQuestionCardItem]] = [:]
    @ObservationIgnored private var _cachedTimestampDecorationsBySlice: [String: (key: String, map: [String: MessageTimestampDecoration])] = [:]

    private static func computeStructuralSignature(for messages: [ChatMessage]) -> Int {
        var hasher = Hasher()
        hasher.combine(messages.count)
        for msg in messages {
            hasher.combine(msg.id)
            hasher.combine(msg.effectiveStepIndex)
            hasher.combine(msg.timestamp)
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

    func cachedTimestampDecorations(for slice: [ChatMessage], sliceKey: String) -> [String: MessageTimestampDecoration] {
        guard !slice.isEmpty else { return [:] }
        let now = Date()
        let dayBucket = Int(now.timeIntervalSince1970 / 3600.0)
        let cacheKey = "\(structuralMessagesRevision)|\(slice.count)|\(slice.first?.id ?? "")|\(slice.last?.id ?? "")|\(dayBucket)"
        if let hit = _cachedTimestampDecorationsBySlice[sliceKey], hit.key == cacheKey {
            return hit.map
        }
        var map: [String: MessageTimestampDecoration] = [:]
        map.reserveCapacity(slice.count)
        var prevDate: Date? = nil
        var prevISO: String? = nil
        for msg in slice {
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
    @ObservationIgnored private nonisolated(unsafe) var draftSaveTask: Task<Void, Never>? = nil
    @ObservationIgnored private nonisolated(unsafe) var draftRestoreTask: Task<Void, Never>? = nil
    @ObservationIgnored private var draftMutationGeneration: UInt64 = 0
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
            if let idx = msg.effectiveStepIndex ?? extractStepIndex(from: msg.id) {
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

    private func syncTurnsCountIfNeeded() {
        let count = computeCachedTurns().count
        if turnsCount != count {
            turnsCount = count
        }
    }

    private func computeCachedTurns() -> [ConversationTurn] {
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
    
    private func scheduleDebouncedDraftSave() {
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
                self.currentTitle = isPure ? String(localized: "新对话") : updatedSession.project.displayName
            } else if !workspaceName.isEmpty && workspaceName != "Chat" {
                self.workspaceName = workspaceName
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
    /// 非空说明当前会话本身就是子代理，界面只读。
    public var parentConversationId: String? = nil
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
    public var isDownloadingDocument: Bool = false
    public var downloadingDocumentName: String = ""
    public var downloadProgress: Double = 0.0
    public var downloadBytesWritten: Int64 = 0
    public var downloadBytesTotal: Int64 = 0
    var documentDownloadTask: Task<Void, Never>? = nil
    var activeDocumentDownloadID: UUID? = nil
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
    public var isStartingBtw: Bool = false
    public var isPromotingSideQuestion: Bool = false
    public var isSideQuestionSession: Bool { branchOrigin?.isSideQuestion == true }
    public var activeTerminals: [TerminalItem] = []
    public var isForkingConversation: Bool = false
    /// 发送消息后的短暂防误触保护期（防止手指连点两下把刚发出的消息直接点成停止）
    public var isPostSendStopGuarded: Bool = false
    @ObservationIgnored var postSendStopGuardTask: Task<Void, Never>? = nil
    @ObservationIgnored nonisolated(unsafe) var postSendSyncTask: Task<Void, Never>? = nil
    @ObservationIgnored var mentionSearchTask: Task<Void, Never>? = nil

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
    @ObservationIgnored var undoPreviewTask: Task<Void, Never>? = nil
    public var focusInputTrigger: Int = 0

    // 本会话改动 / Git 提交 / Markdown 导出
    /// 进程内按网关与作用域缓存的斜杠命令列表：新建草稿首帧即可复用，切会话后按目标节点作用域刷新。
    static var cachedSlashCommandsByServer: [String: [SlashCommandOption]] = [:]
    @ObservationIgnored var slashCommandsLoadedScopeKey: String = ""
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
    /// True while showing cached messages before the first live server snapshot confirms freshness.
    public var isShowingCachedMessages: Bool = false
    /// True while fetching live updates on top of cached messages (drives subtle animated sync pill).
    public var isSyncingLive: Bool = false
    /// Non-nil when refreshing cached messages could not complete (drives calm cached refresh pill without wiping messages).
    public var syncFailureWhileCached: Bool = false
    public var isRetryingSync: Bool = false
    /// Briefly true (~1.1s) after a visible syncing/cached pill transitions cleanly to synced (drives green "已同步" pill).
    public var showJustSyncedPill: Bool = false
    @ObservationIgnored private var justSyncedDismissTask: Task<Void, Never>? = nil
    @ObservationIgnored private var deferredCachedPillTask: Task<Void, Never>? = nil

    static func isCancellationError(_ error: Error) -> Bool {
        if Task.isCancelled || error is CancellationError { return true }
        if let urlErr = error as? URLError, urlErr.code == .cancelled { return true }
        let nsErr = error as NSError
        if nsErr.domain == NSURLErrorDomain && nsErr.code == NSURLErrorCancelled { return true }
        let desc = error.localizedDescription.lowercased()
        return desc.contains("cancelled") || desc.contains("canceled") || desc.contains("已取消")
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
    /// Short guard window after a local dismiss tap so an in-flight pre-RPC WS frame (which omits `false` via Go `omitempty`) does not briefly resurrect the banner.
    @ObservationIgnored var localAttentionDismissedAt: Date = .distantPast
    @ObservationIgnored var localAttentionDismissedStepCount: Int = -1

    @MainActor
    public func dismissCurrentAttention(kind: String) async {
        guard !cascadeId.isEmpty, let url = settings.serverURL else { return }
        self.localAttentionDismissedAt = Date()
        self.localAttentionDismissedStepCount = self.stepCount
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
        _ = await apiClient.dismissAttention(
            cascadeId: cascadeId,
            kind: kind,
            totalSteps: stepCount,
            restore: false,
            baseURL: url
        )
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
        let target = ModelDefaultsLogic.resolveActive(
            raw: raw,
            current: activeModel,
            geminiDefault: settings.favoriteModel1,
            claudeDefault: settings.favoriteModel2
        )
        if activeModel != target {
            activeModel = target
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
    @ObservationIgnored private var deliveryClearTasks: [String: Task<Void, Never>] = [:]
    @ObservationIgnored private var queueDeliveryClearTasks: [String: Task<Void, Never>] = [:]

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
    public private(set) var streamClient: StreamWebSocketClient
    let apiClient: APIClient
    let settings: AppSettings
    let activityManager: ActivityManager
    let cacheManager: CacheManager
    var lastResumeTime: Date = .distantPast
    @ObservationIgnored private var activeLoadMessagesTask: Task<Void, Never>? = nil
    @ObservationIgnored private var activeLoadMessagesCascadeId: String? = nil
    @ObservationIgnored private var activeLoadMessagesIsPoll: Bool = false
    @ObservationIgnored private var activeLoadMessagesStartedAt: TimeInterval = 0
    @ObservationIgnored private var activeLoadMessagesSeq: UInt64 = 0
    @ObservationIgnored private var pendingLoadMessagesFollowUp: (cascadeId: String, isPoll: Bool)? = nil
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
                guard self.cascadeId == cascadeId,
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

    private func applyCachedSessionSnapshot(
        _ cached: CachedChatSession,
        cascadeId: String,
        resolvedCacheManager: CacheManager
    ) {
        if let ws = cached.workspaceName, !ws.isEmpty, ws != "Chat" {
            self.workspaceName = ws
        }
        let healed = self.sanitizeMessageOrder(cached.messages)
        self.messages = healed
        if !healed.isEmpty {
            self.isLoading = false
        }
        if let outline = cached.turnOutline, !outline.isEmpty {
            self.turnOutline = outline
        }
        self.duration = cached.duration
        self.stepCount = cached.stepCount
        self.totalTools = cached.totalTools
        let hasEarliest = healed.contains(where: { self.extractStepIndex(from: $0) == 0 })
        self.hasMore = hasEarliest ? false : cached.hasMore
        self.nextOffset = hasEarliest ? 0 : cached.nextOffset
        self.isRunning = (cached.status == "CASCADE_RUN_STATUS_RUNNING")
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
        if healed.count != cached.messages.count {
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
    
    public init(
        draftProject: ProjectItem,
        apiClient: APIClient? = nil,
        settings: AppSettings? = nil,
        cacheManager: CacheManager? = nil
    ) {
        self.cascadeId = ""
        let isPure = draftProject.isPureChat
        let title = isPure ? String(localized: "新对话") : draftProject.name
        self.initialTitle = title
        self.currentTitle = title
        self.workspaceName = isPure ? "Chat" : draftProject.name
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
        let title = isPure ? String(localized: "新对话") : draftSession.project.name
        self.initialTitle = title
        self.currentTitle = title
        self.workspaceName = isPure ? "Chat" : draftSession.project.name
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
        if let serverKey = resolvedSettings.serverURL?.absoluteString,
           let cachedSlashes = Self.cachedSlashCommandsByServer[serverKey],
           !cachedSlashes.isEmpty {
            self.slashCommands = cachedSlashes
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
    private func performLoadMessages(isBackgroundPoll: Bool) async {
        guard !cascadeId.isEmpty else { return }
        if (self.workspaceName.isEmpty || self.workspaceName == "Chat") && !cascadeId.isEmpty {
            if let conv = cacheManager.loadConversations().first(where: { $0.id == cascadeId }),
               !conv.workspaceName.isEmpty, conv.workspaceName != "Chat" {
                self.workspaceName = conv.workspaceName
            }
        }
        // Fallback to cache if messages empty (loaded off MainActor via ioQueue)
        if messages.isEmpty,
           let cached = await cacheManager.loadSessionAsync(for: cascadeId),
           messages.isEmpty {
            if let ws = cached.workspaceName, !ws.isEmpty, ws != "Chat" {
                self.workspaceName = ws
            }
            let healed = self.sanitizeMessageOrder(cached.messages)
            self.messages = healed
            if let outline = cached.turnOutline, !outline.isEmpty {
                self.turnOutline = outline
            }
            self.duration = cached.duration
            self.stepCount = cached.stepCount
            self.totalTools = cached.totalTools
            let hasEarliest = healed.contains(where: { self.extractStepIndex(from: $0) == 0 })
            self.hasMore = hasEarliest ? false : cached.hasMore
            self.nextOffset = hasEarliest ? 0 : cached.nextOffset
            self.isRunning = (cached.status == "CASCADE_RUN_STATUS_RUNNING")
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
            if healed.count != cached.messages.count {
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
            // historyEpoch, request only the delta after our known message count to save bandwidth.
            let nonOptimisticCount = self.messages.filter { $0.id != self.pendingOptimisticMessageId && !$0.id.hasPrefix("optimistic-") }.count
            let useIncremental = !self.hasMore && nonOptimisticCount > 0 && self.historyEpoch != nil && self.pendingOptimisticMessageId == nil
            let result = try await apiClient.fetchMessages(
                cascadeId: targetCascadeId,
                limit: 15,
                offset: nil,
                afterOffset: useIncremental ? nonOptimisticCount : nil,
                knownEpoch: useIncremental ? self.historyEpoch : nil,
                baseURL: url
            )
            guard GatewayRuntimeState.shared.epoch == startEpoch, self.cascadeId == targetCascadeId else {
                self.isLoading = false
                self.isSyncingLive = false
                return
            }
            if let ep = result.historyEpoch, !ep.isEmpty {
                self.historyEpoch = ep
            }
            let wasSyncPillVisible = self.isSyncingLive || self.isShowingCachedMessages || self.syncFailureWhileCached || self.isRetryingSync
            self.markLiveSyncCompleted(wasVisible: wasSyncPillVisible)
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
            if !self.hasUserManuallySelectedModel && !isBackgroundPoll, let name = alignedName, !name.isEmpty { self.activeModelName = name }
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
                
                if result.incremental && !result.truncated && !self.messages.isEmpty {
                    self.mergeIncomingMessages(result.messages)
                    if self.messages.contains(where: { self.extractStepIndex(from: $0) == 0 }) {
                        self.hasMore = false
                        self.nextOffset = 0
                    }
                } else if (isBackgroundPoll || self.pendingOptimisticMessageId != nil) && !self.messages.isEmpty && !isTruncatedOrReverted {
                    self.mergeIncomingMessages(result.messages)
                    if self.messages.contains(where: { self.extractStepIndex(from: $0) == 0 }) {
                        self.hasMore = false
                        self.nextOffset = 0
                    }
                } else if !self.messages.isEmpty && self.messages.count > result.messages.count && !isTruncatedOrReverted {
                    // Preserves cached/expanded history rather than truncating all older messages
                    self.mergeIncomingMessages(result.messages)
                    if self.messages.contains(where: { self.extractStepIndex(from: $0) == 0 }) {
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
            if result.status == "CASCADE_RUN_STATUS_RUNNING" {
                self.isRunning = true
                self.hasError = false
                self.trajectoryErrorMessage = nil
                isTrajectoryError = false
            } else {
                isTrajectoryError = result.hasError || result.status == "CASCADE_RUN_STATUS_ERROR" || latestEndedInError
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
            
            if !self.isRunning && !self.isAwaitingResponse {
                self.proceedDismissed = result.proceedDismissed || activityManager.isProceedDismissed(cascadeId: cascadeId, stepCount: result.totalSteps)
                self.updateProceedState(canProceed: result.canProceed, artifactUri: result.proceedArtifactUri)
            } else {
                self.proceedDismissed = false
                self.updateProceedState(canProceed: false, artifactUri: nil)
            }
            
            if self.isRunning {
                self.pendingInteraction = result.pendingInteraction
            } else {
                self.pendingInteraction = nil
            }
            
            self.syncQueuedMessages(serverQueue: result.queuedMessages)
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
                        if result.status != "CASCADE_RUN_STATUS_RUNNING" {
                            self.isRunning = false
                            self.updateProceedState(canProceed: result.canProceed, artifactUri: result.proceedArtifactUri)
                            self.pendingInteraction = nil
                        }
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    } else if result.status != "CASCADE_RUN_STATUS_RUNNING" && !subsequent.isEmpty {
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
                Task { [weak self] in
                    try? await Task.sleep(nanoseconds: 1_200_000_000)
                    guard let self else { return }
                    await self.loadMessages(isBackgroundPoll: true)
                    await self.checkAndRefreshTitle()
                    
                    try? await Task.sleep(nanoseconds: 2_000_000_000)
                    await self.loadMessages(isBackgroundPoll: true)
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
            guard GatewayRuntimeState.shared.epoch == startEpoch, self.cascadeId == targetCascadeId else {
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
