import Foundation
#if canImport(UIKit)
import UIKit
#endif

public nonisolated struct CachedChatSession: Codable, Sendable {
    public let cascadeId: String
    public let status: String
    public let duration: String
    public let stepCount: Int
    public let totalTools: Int
    public let hasMore: Bool
    public let nextOffset: Int
    public let messages: [ChatMessage]
    public let turnOutline: [TurnOutlineItem]?
    public let title: String?
    public let cascadeConfigRaw: String?
    public let canProceed: Bool?
    public let proceedArtifactUri: String?
    public let pendingInteraction: PendingInteraction?
    public let queuedMessages: [QueuedMessageItem]?
    public let runningTasks: [RunningTaskItem]?
    public let subagents: [SubagentItem]?
    public let contextMeter: ContextMeterItem?
    public let activeFocus: String?
    public let activeFocusStartedAt: String?
    public let activePlan: StepPlanItem?
    public let swarmBrief: SwarmBrief?
    public let hasGitChanges: Bool?
    public let hasUncommittedFiles: Bool?
    public let gitChipLabel: String?
    public let hasSessionChanges: Bool?
    public let workspaceName: String?
    public let branchOrigin: SideQuestionOrigin?
    public let sideQuestions: [SideQuestionCardItem]?
    public let historyEpoch: String?
    public let savedAt: Date
    
    public init(
        cascadeId: String,
        status: String,
        duration: String,
        stepCount: Int,
        totalTools: Int,
        hasMore: Bool,
        nextOffset: Int,
        messages: [ChatMessage],
        turnOutline: [TurnOutlineItem]? = nil,
        title: String? = nil,
        cascadeConfigRaw: String? = nil,
        canProceed: Bool? = nil,
        proceedArtifactUri: String? = nil,
        pendingInteraction: PendingInteraction? = nil,
        queuedMessages: [QueuedMessageItem]? = nil,
        runningTasks: [RunningTaskItem]? = nil,
        subagents: [SubagentItem]? = nil,
        contextMeter: ContextMeterItem? = nil,
        activeFocus: String? = nil,
        activeFocusStartedAt: String? = nil,
        activePlan: StepPlanItem? = nil,
        swarmBrief: SwarmBrief? = nil,
        hasGitChanges: Bool? = nil,
        hasUncommittedFiles: Bool? = nil,
        gitChipLabel: String? = nil,
        hasSessionChanges: Bool? = nil,
        workspaceName: String? = nil,
        branchOrigin: SideQuestionOrigin? = nil,
        sideQuestions: [SideQuestionCardItem]? = nil,
        historyEpoch: String? = nil,
        savedAt: Date = Date()
    ) {
        self.cascadeId = cascadeId
        self.status = status
        self.duration = duration
        self.stepCount = stepCount
        self.totalTools = totalTools
        self.hasMore = hasMore
        self.nextOffset = nextOffset
        self.messages = messages
        self.turnOutline = turnOutline
        self.title = title
        self.cascadeConfigRaw = cascadeConfigRaw
        self.canProceed = canProceed
        self.proceedArtifactUri = proceedArtifactUri
        self.pendingInteraction = pendingInteraction
        self.queuedMessages = queuedMessages
        self.runningTasks = runningTasks
        self.subagents = subagents
        self.contextMeter = contextMeter
        self.activeFocus = activeFocus
        self.activeFocusStartedAt = activeFocusStartedAt
        self.activePlan = activePlan
        self.swarmBrief = swarmBrief
        self.hasGitChanges = hasGitChanges
        self.hasUncommittedFiles = hasUncommittedFiles
        self.gitChipLabel = gitChipLabel
        self.hasSessionChanges = hasSessionChanges
        self.workspaceName = workspaceName
        self.branchOrigin = branchOrigin
        self.sideQuestions = sideQuestions
        self.historyEpoch = historyEpoch
        self.savedAt = savedAt
    }

    public func healingMisclassifiedTools() -> CachedChatSession {
        var didChange = false
        let repaired = messages.map { msg -> ChatMessage in
            let fixed = msg.repairedFromLegacyToolMisclassification()
            if fixed.sender != msg.sender { didChange = true }
            return fixed
        }
        guard didChange else { return self }
        return CachedChatSession(
            cascadeId: cascadeId,
            status: status,
            duration: duration,
            stepCount: stepCount,
            totalTools: totalTools,
            hasMore: hasMore,
            nextOffset: nextOffset,
            messages: repaired,
            turnOutline: turnOutline,
            title: title,
            cascadeConfigRaw: cascadeConfigRaw,
            canProceed: canProceed,
            proceedArtifactUri: proceedArtifactUri,
            pendingInteraction: pendingInteraction,
            queuedMessages: queuedMessages,
            runningTasks: runningTasks,
            subagents: subagents,
            contextMeter: contextMeter,
            activeFocus: activeFocus,
            activeFocusStartedAt: activeFocusStartedAt,
            activePlan: activePlan,
            swarmBrief: swarmBrief,
            hasGitChanges: hasGitChanges,
            hasUncommittedFiles: hasUncommittedFiles,
            gitChipLabel: gitChipLabel,
            hasSessionChanges: hasSessionChanges,
            workspaceName: workspaceName,
            branchOrigin: branchOrigin,
            sideQuestions: sideQuestions,
            historyEpoch: historyEpoch,
            savedAt: savedAt
        )
    }
}

public extension Notification.Name {
    static let conversationDraftChanged = Notification.Name("com.antigravity.mobile.draftChanged")
    static let conversationDraftDeleted = Notification.Name("com.antigravity.mobile.draftDeleted")
    static let conversationUpserted = Notification.Name("com.antigravity.mobile.conversationUpserted")
}

public final class CacheManager: @unchecked Sendable {
    public static let shared = CacheManager()
    
    private let baseCacheDir: URL
    private let lock = NSRecursiveLock()
    private let ioQueue = DispatchQueue(label: "com.antigravity.mobile.cache.io", qos: .utility)
    private static let decoder = JSONDecoder()
    private static let encoder = JSONEncoder()

    private var storageNamespace: String = ""

    private func directory(forNamespace ns: String) -> URL {
        if ns.isEmpty {
            return baseCacheDir
        }
        return baseCacheDir.appendingPathComponent("profiles", isDirectory: true).appendingPathComponent(ns, isDirectory: true)
    }

    private var cacheDir: URL {
        lock.lock()
        let ns = storageNamespace
        lock.unlock()
        return directory(forNamespace: ns)
    }

    private func defaultsKey(_ suffix: String) -> String {
        lock.lock()
        let ns = storageNamespace
        lock.unlock()
        return ns.isEmpty ? suffix : "p.\(ns).\(suffix)"
    }

    public func switchStorageNamespace(_ namespace: String) {
        flushPendingSessionWrites()
        lock.lock()
        storageNamespace = namespace
        memConversations = nil
        memMcpServers = nil
        memSkills = nil
        memSessions.removeAll()
        memSessionOrder.removeAll()
        memSessionTitles.removeAll()
        pendingSessionWrites.removeAll()
        memLastViewDates.removeAll()
        memDrafts.removeAll()
        knownNonEmptyDraftKeys = nil
        memDraftImages.removeAll()
        draftImagesExistingDirs = nil
        memLocalDraftSessions = nil
        memTouchDates.removeAll()
        memDraftDates.removeAll()
        memDeletedConversations.removeAll()
        hasLoadedDeletedConversations = false
        memPinnedConversations = nil
        let targetDir = directory(forNamespace: namespace)
        lock.unlock()

        let fm = FileManager.default
        try? fm.createDirectory(at: targetDir.appendingPathComponent("sessions", isDirectory: true), withIntermediateDirectories: true)
        try? fm.createDirectory(at: targetDir.appendingPathComponent("draft_images", isDirectory: true), withIntermediateDirectories: true)
    }

    public func clearStorage(forNamespace namespace: String) {
        lock.lock()
        let isCurrent = (storageNamespace == namespace)
        if isCurrent {
            memConversations = nil
            memMcpServers = nil
            memSkills = nil
            memSessions.removeAll()
            memSessionOrder.removeAll()
            memSessionTitles.removeAll()
            pendingSessionWrites.removeAll()
            memLastViewDates.removeAll()
            memDrafts.removeAll()
            memDraftImages.removeAll()
            draftImagesExistingDirs = nil
            memLocalDraftSessions = nil
            memTouchDates.removeAll()
            memDraftDates.removeAll()
            memDeletedConversations.removeAll()
            hasLoadedDeletedConversations = false
            memPinnedConversations = nil
        }
        lock.unlock()

        let prefix = namespace.isEmpty ? "" : "p.\(namespace)."
        let defaults = UserDefaults.standard
        defaults.removeObject(forKey: "\(prefix)ag_pinned_conversations")
        defaults.removeObject(forKey: "\(prefix)ag_deleted_conversations")
        if !namespace.isEmpty {
            for k in defaults.dictionaryRepresentation().keys where k.hasPrefix(prefix) {
                defaults.removeObject(forKey: k)
            }
        }

        let targetDir = directory(forNamespace: namespace)
        ioQueue.async {
            let fm = FileManager.default
            if namespace.isEmpty {
                if let items = try? fm.contentsOfDirectory(at: targetDir, includingPropertiesForKeys: nil) {
                    for item in items where item.lastPathComponent != "profiles" {
                        try? fm.removeItem(at: item)
                    }
                }
                try? fm.createDirectory(at: targetDir.appendingPathComponent("sessions", isDirectory: true), withIntermediateDirectories: true)
                try? fm.createDirectory(at: targetDir.appendingPathComponent("draft_images", isDirectory: true), withIntermediateDirectories: true)
            } else {
                try? fm.removeItem(at: targetDir)
            }
        }
    }

    /// Checks whether a given `cascadeId` exists in a profile's disk cache (fallback for legacy notifications without `gatewayId`).
    public func containsCachedCascade(_ cascadeId: String, storageNamespace ns: String) -> Bool {
        guard Self.isValidCascadeId(cascadeId) else { return false }
        let dir = directory(forNamespace: ns)
        let sessionFile = dir.appendingPathComponent("sessions/\(cascadeId).json")
        if FileManager.default.fileExists(atPath: sessionFile.path) {
            return true
        }
        let listFile = dir.appendingPathComponent("conversations.json")
        if let data = try? Data(contentsOf: listFile),
           let items = try? Self.decoder.decode([ConversationItem].self, from: data),
           items.contains(where: { $0.id == cascadeId }) {
            return true
        }
        return false
    }
    
    private var memConversations: [ConversationItem]?
    private var memMcpServers: [McpServerState]?
    private var memSkills: [SkillInfo]?
    private var memSessions: [String: CachedChatSession] = [:]
    private var memSessionOrder: [String] = []
    private var memSessionTitles: [String: String] = [:]
    private static let maxMemSessions = 15
    private static let maxDiskSessions = 100
    private static let safeCascadeIDRegex = try! NSRegularExpression(
        pattern: #"^(?:local_draft_|draft_)?[A-Za-z0-9][A-Za-z0-9_-]{0,127}$"#
    )

    public static func isValidCascadeId(_ raw: String) -> Bool {
        guard !raw.isEmpty, raw.utf8.count <= 145 else { return false }
        let range = NSRange(raw.startIndex..<raw.endIndex, in: raw)
        return safeCascadeIDRegex.firstMatch(in: raw, options: [], range: range) != nil
    }

    private func insertMemSessionLocked(_ session: CachedChatSession) {
        let id = session.cascadeId
        if let existingIdx = memSessionOrder.firstIndex(of: id) {
            memSessionOrder.remove(at: existingIdx)
        } else if memSessions[id] == nil && memSessions.count >= Self.maxMemSessions {
            if let oldestId = memSessionOrder.first {
                memSessionOrder.removeFirst()
                memSessions.removeValue(forKey: oldestId)
            } else if let anyKey = memSessions.keys.first {
                memSessions.removeValue(forKey: anyKey)
            }
        }
        memSessions[id] = session
        memSessionOrder.append(id)
        if let derived = Self.deriveTitle(from: session) {
            memSessionTitles[id] = derived
        }
    }

    private static func deriveTitle(from session: CachedChatSession) -> String? {
        if let t = session.title?.trimmingCharacters(in: .whitespacesAndNewlines),
           !t.isEmpty, t != "未命名会话", t != "会话详情" {
            return t
        }
        if let firstUserMsg = session.messages.first(where: { $0.isUser }),
           let prompt = firstUserMsg.content
               .trimmingCharacters(in: .whitespacesAndNewlines)
               .components(separatedBy: .newlines)
               .first(where: { !$0.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }) {
            let trimmed = String(prompt.trimmingCharacters(in: .whitespacesAndNewlines).prefix(36))
            if !trimmed.isEmpty { return trimmed }
        }
        return nil
    }

    public func cachedSessionTitle(for cascadeId: String) -> String? {
        guard Self.isValidCascadeId(cascadeId) else { return nil }
        lock.lock()
        if let hit = memSessionTitles[cascadeId] {
            lock.unlock()
            return hit
        }
        if let mem = memSessions[cascadeId] ?? pendingSessionWrites[cascadeId],
           let derived = Self.deriveTitle(from: mem) {
            memSessionTitles[cascadeId] = derived
            lock.unlock()
            return derived
        }
        lock.unlock()
        if Thread.isMainThread {
            prewarmSessions(for: [cascadeId])
            return nil
        }
        if let disk = loadSession(for: cascadeId) {
            return Self.deriveTitle(from: disk)
        }
        return nil
    }
    /// Latest not-yet-written snapshot per session. The chat stream saves on every frame (several per
    /// second while an agent runs); disk writes are coalesced to one per `sessionWriteInterval`.
    private var pendingSessionWrites: [String: CachedChatSession] = [:]
    private static let sessionWriteInterval: TimeInterval = 1.5
    private enum CachedDateEntry {
        case missing
        case present(Date)

        var date: Date? {
            switch self {
            case .missing: return nil
            case .present(let d): return d
            }
        }
    }

    private var memLastViewDates: [String: CachedDateEntry] = [:]
    private var memDrafts: [String: String] = [:]
    private var knownNonEmptyDraftKeys: Set<String>? = nil
    private var memDraftImages: [String: [Data]] = [:]
    private var draftImagesExistingDirs: Set<String>? = nil
    private var pendingSaveConversationsWorkItem: DispatchWorkItem? = nil
    private var memLocalDraftSessions: [String: LocalDraftSession]?
    private var memTouchDates: [String: CachedDateEntry] = [:]
    private var memDraftDates: [String: CachedDateEntry] = [:]
    private var memDeletedConversations: [String: Date] = [:]
    private var hasLoadedDeletedConversations: Bool = false
    private let deletedTombstoneTTL: TimeInterval = 600.0 // 10 minutes
    private var memPinnedConversations: Set<String>?

    public func getPinnedConversationIDs() -> Set<String> {
        lock.lock()
        defer { lock.unlock() }
        if let mem = memPinnedConversations {
            return mem
        }
        let arr = UserDefaults.standard.stringArray(forKey: defaultsKey("ag_pinned_conversations")) ?? []
        let set = Set(arr)
        memPinnedConversations = set
        return set
    }

    public func isPinned(cascadeId: String) -> Bool {
        guard !cascadeId.isEmpty else { return false }
        return getPinnedConversationIDs().contains(cascadeId)
    }

    public func setPinned(cascadeId: String, pinned: Bool) {
        guard !cascadeId.isEmpty else { return }
        lock.lock()
        var set = getPinnedConversationIDs()
        if set.contains(cascadeId) == pinned {
            lock.unlock()
            return
        }
        if pinned {
            set.insert(cascadeId)
        } else {
            set.remove(cascadeId)
        }
        memPinnedConversations = set
        UserDefaults.standard.set(Array(set), forKey: defaultsKey("ag_pinned_conversations"))
        lock.unlock()
    }

    /// Reconciles local pinned ID cache in a single lock/write per conversation list fetch.
    public func reconcilePinnedConversations(from items: [ConversationItem]) {
        lock.lock()
        var set = getPinnedConversationIDs()
        let original = set
        for item in items where !item.isSideQuestion && !item.isDraft {
            if item.isPinned {
                set.insert(item.id)
            } else {
                set.remove(item.id)
            }
        }
        if set != original {
            memPinnedConversations = set
            UserDefaults.standard.set(Array(set), forKey: defaultsKey("ag_pinned_conversations"))
        }
        lock.unlock()
    }

    @discardableResult
    public func togglePin(cascadeId: String) -> Bool {
        guard !cascadeId.isEmpty else { return false }
        lock.lock()
        var set = getPinnedConversationIDs()
        let willPin = !set.contains(cascadeId)
        if willPin {
            set.insert(cascadeId)
        } else {
            set.remove(cascadeId)
        }
        memPinnedConversations = set
        UserDefaults.standard.set(Array(set), forKey: defaultsKey("ag_pinned_conversations"))
        lock.unlock()
        return willPin
    }

    public func recordConversationTouch(cascadeId: String, at date: Date = Date()) {
        guard !cascadeId.isEmpty else { return }
        lock.lock()
        memTouchDates[cascadeId] = .present(date)
        UserDefaults.standard.set(date, forKey: defaultsKey("ag_touch_\(cascadeId)"))
        
        if var items = memConversations, !items.isEmpty {
            if let idx = items.firstIndex(where: { $0.id == cascadeId }) {
                let old = items.remove(at: idx)
                let updated = ConversationItem(
                    id: old.id,
                    title: old.title,
                    status: old.status,
                    stepCount: old.stepCount,
                    workspaceName: old.workspaceName,
                    projectID: old.projectID,
                    workspaceURI: old.workspaceURI,
                    isScheduledTask: old.isScheduledTask,
                    createdAt: old.createdAt,
                    lastModified: date,
                    isSubagent: old.isSubagent,
                    isUnread: false,
                    draftProject: old.draftProject,
                    parentConversationId: old.parentConversationId,
                    nestingDepth: old.nestingDepth,
                    isPinned: old.isPinned,
                    isArchived: old.isArchived,
                    isStarred: old.isStarred,
                    isMuted: old.isMuted,
                    hasRunningTasks: old.hasRunningTasks,
                    hasRunningSubagents: old.hasRunningSubagents,
                    hasSwarm: old.hasSwarm,
                    swarmWorkingCount: old.swarmWorkingCount,
                    swarmTotalMembers: old.swarmTotalMembers,
                    currentBranch: old.currentBranch,
                    pullRequest: old.pullRequest,
                    isSideQuestion: old.isSideQuestion,
                    branchParentId: old.branchParentId,
                    branchParentTitle: old.branchParentTitle,
                    forkStepIndex: old.forkStepIndex
                )
                items.insert(updated, at: 0)
                memConversations = items
                if let data = try? Self.encoder.encode(items) {
                    let fileURL = cacheDir.appendingPathComponent("conversations.json")
                    ioQueue.async {
                        try? data.write(to: fileURL, options: .atomic)
                    }
                }
            }
            lock.unlock()
            return
        }
        lock.unlock()
        
        ioQueue.async { [weak self] in
            guard let self = self else { return }
            let fileURL = self.cacheDir.appendingPathComponent("conversations.json")
            guard let data = try? Data(contentsOf: fileURL),
                  var items = try? Self.decoder.decode([ConversationItem].self, from: data) else {
                return
            }
            if let idx = items.firstIndex(where: { $0.id == cascadeId }) {
                let old = items.remove(at: idx)
                let updated = ConversationItem(
                    id: old.id,
                    title: old.title,
                    status: old.status,
                    stepCount: old.stepCount,
                    workspaceName: old.workspaceName,
                    projectID: old.projectID,
                    workspaceURI: old.workspaceURI,
                    isScheduledTask: old.isScheduledTask,
                    createdAt: old.createdAt,
                    lastModified: date,
                    isSubagent: old.isSubagent,
                    isUnread: false,
                    draftProject: old.draftProject,
                    parentConversationId: old.parentConversationId,
                    nestingDepth: old.nestingDepth,
                    isPinned: old.isPinned,
                    isArchived: old.isArchived,
                    isStarred: old.isStarred,
                    isMuted: old.isMuted,
                    hasRunningTasks: old.hasRunningTasks,
                    hasRunningSubagents: old.hasRunningSubagents,
                    hasSwarm: old.hasSwarm,
                    swarmWorkingCount: old.swarmWorkingCount,
                    swarmTotalMembers: old.swarmTotalMembers,
                    currentBranch: old.currentBranch,
                    pullRequest: old.pullRequest,
                    isSideQuestion: old.isSideQuestion,
                    branchParentId: old.branchParentId,
                    branchParentTitle: old.branchParentTitle,
                    forkStepIndex: old.forkStepIndex
                )
                items.insert(updated, at: 0)
                self.lock.lock()
                self.memConversations = items
                self.lock.unlock()
                if let out = try? Self.encoder.encode(items) {
                    try? out.write(to: fileURL, options: .atomic)
                }
            }
        }
    }
    
    public func getTouchDate(for cascadeId: String) -> Date? {
        lock.lock()
        defer { lock.unlock() }
        if let cached = memTouchDates[cascadeId] {
            return cached.date
        }
        if let ts = UserDefaults.standard.object(forKey: defaultsKey("ag_touch_\(cascadeId)")) as? Date {
            memTouchDates[cascadeId] = .present(ts)
            return ts
        }
        memTouchDates[cascadeId] = .missing
        return nil
    }
    
    public func recordDraftDate(key: String, date: Date = Date()) {
        guard !key.isEmpty else { return }
        lock.lock()
        memDraftDates[key] = .present(date)
        UserDefaults.standard.set(date, forKey: defaultsKey("ag_draft_date_\(key)"))
        lock.unlock()
    }
    
    public func getDraftDate(for key: String) -> Date? {
        lock.lock()
        defer { lock.unlock() }
        if let cached = memDraftDates[key] {
            return cached.date
        }
        if let ts = UserDefaults.standard.object(forKey: defaultsKey("ag_draft_date_\(key)")) as? Date {
            memDraftDates[key] = .present(ts)
            return ts
        }
        memDraftDates[key] = .missing
        return nil
    }

    private func ensureDeletedConversationsLoadedLocked() {
        guard !hasLoadedDeletedConversations else { return }
        hasLoadedDeletedConversations = true
        let now = Date().timeIntervalSince1970
        if let dict = UserDefaults.standard.dictionary(forKey: defaultsKey("ag_deleted_conversations")) as? [String: Double] {
            for (cid, ts) in dict where now - ts < deletedTombstoneTTL {
                memDeletedConversations[cid] = Date(timeIntervalSince1970: ts)
            }
        }
    }

    public func recordDeletedConversation(cascadeId: String) {
        guard !cascadeId.isEmpty else { return }
        lock.lock()
        ensureDeletedConversationsLoadedLocked()
        let nowDate = Date()
        memDeletedConversations[cascadeId] = nowDate
        if var set = memPinnedConversations, set.contains(cascadeId) {
            set.remove(cascadeId)
            memPinnedConversations = set
            UserDefaults.standard.set(Array(set), forKey: defaultsKey("ag_pinned_conversations"))
        }
        let deletedKey = defaultsKey("ag_deleted_conversations")
        let nowTs = nowDate.timeIntervalSince1970
        var dict: [String: Double] = [:]
        for (cid, date) in memDeletedConversations {
            let ts = date.timeIntervalSince1970
            if nowTs - ts < deletedTombstoneTTL {
                dict[cid] = ts
            } else {
                memDeletedConversations.removeValue(forKey: cid)
            }
        }
        lock.unlock()

        UserDefaults.standard.set(dict, forKey: deletedKey)
    }

    public func isDeletedConversation(cascadeId: String) -> Bool {
        guard !cascadeId.isEmpty else { return false }
        lock.lock()
        defer { lock.unlock() }

        ensureDeletedConversationsLoadedLocked()
        guard let deletedAt = memDeletedConversations[cascadeId] else {
            return false
        }
        if Date().timeIntervalSince(deletedAt) < deletedTombstoneTTL {
            return true
        }
        memDeletedConversations.removeValue(forKey: cascadeId)
        return false
    }
    
    public func getLastViewDate(for cascadeId: String) -> Date? {
        lock.lock()
        defer { lock.unlock() }
        if let cached = memLastViewDates[cascadeId] {
            return cached.date
        }
        if let ts = UserDefaults.standard.object(forKey: defaultsKey("ag_last_view_\(cascadeId)")) as? Date {
            memLastViewDates[cascadeId] = .present(ts)
            return ts
        }
        memLastViewDates[cascadeId] = .missing
        return nil
    }
    
    public func markConversationAsUnread(cascadeId: String) {
        lock.lock()
        memLastViewDates[cascadeId] = .missing
        UserDefaults.standard.removeObject(forKey: defaultsKey("ag_last_view_\(cascadeId)"))
        if var items = memConversations, let idx = items.firstIndex(where: { $0.id == cascadeId }) {
            items[idx] = items[idx].withUnread(true)
            memConversations = items
        }
        lock.unlock()
    }

    public func markConversationAsRead(cascadeId: String) {
        lock.lock()
        let now = Date()
        memLastViewDates[cascadeId] = .present(now)
        UserDefaults.standard.set(now, forKey: defaultsKey("ag_last_view_\(cascadeId)"))
        
        if var items = memConversations, let idx = items.firstIndex(where: { $0.id == cascadeId }) {
            let old = items[idx]
            items[idx] = ConversationItem(
                id: old.id,
                title: old.title,
                status: old.status,
                stepCount: old.stepCount,
                workspaceName: old.workspaceName,
                projectID: old.projectID,
                workspaceURI: old.workspaceURI,
                isScheduledTask: old.isScheduledTask,
                createdAt: old.createdAt,
                lastModified: old.lastModified,
                isSubagent: old.isSubagent,
                isUnread: false,
                draftProject: old.draftProject,
                parentConversationId: old.parentConversationId,
                nestingDepth: old.nestingDepth,
                isPinned: old.isPinned,
                isArchived: old.isArchived,
                isStarred: old.isStarred,
                isMuted: old.isMuted,
                hasRunningTasks: old.hasRunningTasks,
                hasRunningSubagents: old.hasRunningSubagents,
                hasSwarm: old.hasSwarm,
                swarmWorkingCount: old.swarmWorkingCount,
                swarmTotalMembers: old.swarmTotalMembers,
                currentBranch: old.currentBranch,
                pullRequest: old.pullRequest,
                isSideQuestion: old.isSideQuestion,
                branchParentId: old.branchParentId,
                branchParentTitle: old.branchParentTitle,
                forkStepIndex: old.forkStepIndex
            )
            memConversations = items
        }
        lock.unlock()
    }
    
    private init() {
        let fm = FileManager.default
        let base = fm.urls(for: .cachesDirectory, in: .userDomainMask).first ?? fm.temporaryDirectory
        let dir = base.appendingPathComponent("AntigravityCache", isDirectory: true)
        self.baseCacheDir = dir
        try? fm.createDirectory(at: dir.appendingPathComponent("sessions", isDirectory: true), withIntermediateDirectories: true)
        
        #if canImport(UIKit)
        NotificationCenter.default.addObserver(
            forName: UIApplication.didReceiveMemoryWarningNotification,
            object: nil,
            queue: nil
        ) { [weak self] _ in
            self?.handleMemoryWarning()
        }
        NotificationCenter.default.addObserver(
            forName: UIApplication.didEnterBackgroundNotification,
            object: nil,
            queue: nil
        ) { [weak self] _ in
            self?.flushPendingSessionWrites()
        }
        #endif
    }
    
    public func handleMemoryWarning() {
        lock.lock()
        memSessions.removeAll()
        memSessionOrder.removeAll()
        memDraftImages.removeAll()
        memConversations = nil
        memMcpServers = nil
        memSkills = nil
        lock.unlock()
    }
    
    // MARK: - MCP & Skills Cache
    
    public func saveMcpServers(_ items: [McpServerState]) {
        lock.lock()
        memMcpServers = items
        lock.unlock()
        
        guard let data = try? Self.encoder.encode(items) else { return }
        let fileURL = cacheDir.appendingPathComponent("mcp_servers.json")
        ioQueue.async {
            try? data.write(to: fileURL, options: .atomic)
        }
    }
    
    public func loadMcpServers() -> [McpServerState] {
        lock.lock()
        if let mem = memMcpServers, !mem.isEmpty {
            lock.unlock()
            return mem
        }
        lock.unlock()
        
        let fileURL = cacheDir.appendingPathComponent("mcp_servers.json")
        guard let data = try? Data(contentsOf: fileURL),
              let items = try? Self.decoder.decode([McpServerState].self, from: data),
              !items.isEmpty else {
            return []
        }
        lock.lock()
        memMcpServers = items
        lock.unlock()
        return items
    }
    
    public func saveSkills(_ items: [SkillInfo]) {
        lock.lock()
        memSkills = items
        lock.unlock()
        
        guard let data = try? Self.encoder.encode(items) else { return }
        let fileURL = cacheDir.appendingPathComponent("skills.json")
        ioQueue.async {
            try? data.write(to: fileURL, options: .atomic)
        }
    }
    
    public func loadSkills() -> [SkillInfo] {
        lock.lock()
        if let mem = memSkills, !mem.isEmpty {
            lock.unlock()
            return mem
        }
        lock.unlock()
        
        let fileURL = cacheDir.appendingPathComponent("skills.json")
        guard let data = try? Data(contentsOf: fileURL),
              let items = try? Self.decoder.decode([SkillInfo].self, from: data),
              !items.isEmpty else {
            return []
        }
        lock.lock()
        memSkills = items
        lock.unlock()
        return items
    }
    
    public func fetchAndCacheMcpAndSkills(baseURL: URL? = nil) async {
        guard AppSettings.shared.isPaired else { return }
        guard let url = baseURL ?? AppSettings.shared.gatewayURL else { return }
        
        async let mcpTask: Void = {
            if let mcp = try? await APIClient.shared.fetchMcpServerStates(baseURL: url) {
                self.saveMcpServers(mcp)
            }
        }()
        async let skillsTask: Void = {
            if let skills = try? await APIClient.shared.fetchAllSkills(baseURL: url) {
                self.saveSkills(skills)
            }
        }()
        _ = await (mcpTask, skillsTask)
    }
    
    // MARK: - Conversations List Cache
    
    public func healConversationTitleIfNeeded(_ item: ConversationItem) -> ConversationItem {
        let t = item.title.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines)
        guard t.isEmpty || t == "未命名会话" else { return item }
        if let session = loadSession(for: item.id) {
            if let st = session.title?.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines), !st.isEmpty && st != "未命名会话" {
                return item.withTitle(st)
            } else if let firstUserMsg = session.messages.first(where: { $0.isUser }),
                      let prompt = firstUserMsg.content.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).components(separatedBy: CharacterSet.newlines).first(where: { !$0.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).isEmpty }) {
                let trimmed = prompt.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines)
                let derived = String(trimmed.prefix(36))
                if !derived.isEmpty {
                    return item.withTitle(derived)
                }
            }
        }
        return item
    }
    
    public func saveConversations(_ items: [ConversationItem]) {
        // Persist active non-archived conversations only so large 2,000+ archives never bloat disk writes.
        let snapshot = items.filter { !$0.isSubagent && !$0.isDraft && !$0.isArchived && !isDeletedConversation(cascadeId: $0.id) }
        lock.lock()
        let existingMap = Dictionary((memConversations ?? []).map { ($0.id, $0.title) }, uniquingKeysWith: { _, new in new })
        let protected = snapshot.map { item -> ConversationItem in
            let t = item.title.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines)
            if t.isEmpty || t == "未命名会话" {
                if let existingT = existingMap[item.id], !existingT.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).isEmpty && existingT != "未命名会话" {
                    return item.withTitle(existingT)
                }
            }
            return item
        }
        memConversations = protected
        let fileURL = cacheDir.appendingPathComponent("conversations.json")
        pendingSaveConversationsWorkItem?.cancel()
        let workItem = DispatchWorkItem { [weak self] in
            guard let self else { return }
            let healed = protected.map { item -> ConversationItem in
                let t = item.title.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines)
                if t.isEmpty || t == "未命名会话" {
                    return self.healConversationTitleIfNeeded(item)
                }
                return item
            }
            self.lock.lock()
            if self.memConversations?.count == healed.count {
                self.memConversations = healed
            }
            self.lock.unlock()
            guard let data = try? Self.encoder.encode(healed) else { return }
            try? data.write(to: fileURL, options: .atomic)
        }
        pendingSaveConversationsWorkItem = workItem
        lock.unlock()

        // Coalesce bursty delta/poll updates into a single background disk write (1.5s trailing edge).
        ioQueue.asyncAfter(deadline: .now() + 1.5, execute: workItem)
    }
    
    public func loadConversations() -> [ConversationItem] {
        lock.lock()
        if let mem = memConversations {
            let filtered = mem.filter { !$0.isSubagent && !$0.isDraft && !isDeletedConversation(cascadeId: $0.id) }.map { healConversationTitleIfNeeded($0) }
            memConversations = filtered
            lock.unlock()
            return filtered
        }
        lock.unlock()
        
        let fileURL = cacheDir.appendingPathComponent("conversations.json")
        guard let data = try? Data(contentsOf: fileURL),
              let items = try? Self.decoder.decode([ConversationItem].self, from: data) else {
            return []
        }
        
        var hasChanges = false
        let filtered = items.filter { !$0.isSubagent && !$0.isDraft && !isDeletedConversation(cascadeId: $0.id) }.map { item -> ConversationItem in
            let healed = healConversationTitleIfNeeded(item)
            if healed.title != item.title {
                hasChanges = true
            }
            return healed
        }
        if filtered.count != items.count {
            hasChanges = true
        }
        
        lock.lock()
        memConversations = filtered
        lock.unlock()
        
        // If legacy subagents/drafts were pruned or titles were healed, rewrite clean data to disk asynchronously
        if hasChanges {
            if let cleanData = try? Self.encoder.encode(filtered) {
                ioQueue.async {
                    try? cleanData.write(to: fileURL, options: .atomic)
                }
            }
        }
        
        return filtered
    }
    
    public func loadConversationsAsync() async -> [ConversationItem] {
        lock.lock()
        if let mem = memConversations {
            lock.unlock()
            return mem
        }
        lock.unlock()
        return await withCheckedContinuation { continuation in
            ioQueue.async { [weak self] in
                guard let self = self else {
                    continuation.resume(returning: [])
                    return
                }
                let items = self.loadConversations()
                continuation.resume(returning: items)
            }
        }
    }
    
    public func updateConversationTitle(cascadeId: String, newTitle: String) {
        let trimmed = newTitle.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, trimmed != "未命名会话" else { return }
        lock.lock()
        defer { lock.unlock() }
        
        var items = memConversations ?? []
        if items.isEmpty {
            let fileURL = cacheDir.appendingPathComponent("conversations.json")
            if let data = try? Data(contentsOf: fileURL),
               let loaded = try? Self.decoder.decode([ConversationItem].self, from: data) {
                items = loaded
            }
        }
        
        if let idx = items.firstIndex(where: { $0.id == cascadeId }) {
            let old = items[idx]
            if old.title != trimmed {
                items[idx] = old.withTitle(trimmed)
                memConversations = items
                if let data = try? Self.encoder.encode(items) {
                    let fileURL = cacheDir.appendingPathComponent("conversations.json")
                    ioQueue.async {
                        try? data.write(to: fileURL, options: .atomic)
                    }
                }
            }
        }
    }
    
    public func updateConversationStatus(cascadeId: String, status: ConversationItem.ConversationStatus) {
        lock.lock()
        defer { lock.unlock() }
        
        var items = memConversations ?? []
        if items.isEmpty {
            let fileURL = cacheDir.appendingPathComponent("conversations.json")
            if let data = try? Data(contentsOf: fileURL),
               let loaded = try? Self.decoder.decode([ConversationItem].self, from: data) {
                items = loaded
            }
        }
        
        if let idx = items.firstIndex(where: { $0.id == cascadeId }) {
            let old = items[idx]
            if old.status != status {
                items[idx] = ConversationItem(
                    id: old.id,
                    title: old.title,
                    status: status,
                    stepCount: old.stepCount,
                    workspaceName: old.workspaceName,
                    projectID: old.projectID,
                    workspaceURI: old.workspaceURI,
                    isScheduledTask: old.isScheduledTask,
                    createdAt: old.createdAt,
                    lastModified: old.lastModified,
                    isSubagent: old.isSubagent,
                    isUnread: old.isUnread,
                    draftProject: old.draftProject,
                    parentConversationId: old.parentConversationId,
                    nestingDepth: old.nestingDepth,
                    isPinned: old.isPinned,
                    isArchived: old.isArchived,
                    isStarred: old.isStarred,
                    isMuted: old.isMuted,
                    hasRunningTasks: old.hasRunningTasks,
                    hasRunningSubagents: old.hasRunningSubagents,
                    hasSwarm: old.hasSwarm,
                    swarmWorkingCount: old.swarmWorkingCount,
                    swarmTotalMembers: old.swarmTotalMembers,
                    currentBranch: old.currentBranch,
                    pullRequest: old.pullRequest,
                    isSideQuestion: old.isSideQuestion,
                    branchParentId: old.branchParentId,
                    branchParentTitle: old.branchParentTitle,
                    forkStepIndex: old.forkStepIndex
                )
                memConversations = items
                if let data = try? Self.encoder.encode(items) {
                    let fileURL = cacheDir.appendingPathComponent("conversations.json")
                    ioQueue.async {
                        try? data.write(to: fileURL, options: .atomic)
                    }
                }
            }
        }
    }
    
    public func upsertConversation(_ item: ConversationItem) {
        if item.isSubagent || item.isDraft {
            return
        }
        lock.lock()
        var items = memConversations ?? []
        if items.isEmpty {
            let fileURL = cacheDir.appendingPathComponent("conversations.json")
            if let data = try? Data(contentsOf: fileURL),
               let loaded = try? Self.decoder.decode([ConversationItem].self, from: data) {
                items = loaded.filter { !$0.isDraft && !$0.isSubagent }
            }
        }
        
        if let idx = items.firstIndex(where: { $0.id == item.id }) {
            items.remove(at: idx)
        }
        items.insert(item, at: 0)
        memConversations = items
        lock.unlock()
        
        if let data = try? Self.encoder.encode(items) {
            let fileURL = cacheDir.appendingPathComponent("conversations.json")
            ioQueue.async {
                try? data.write(to: fileURL, options: .atomic)
            }
        }
        
        DispatchQueue.main.async {
            NotificationCenter.default.post(name: .conversationUpserted, object: item)
        }
    }
    
    public func deleteConversation(cascadeId: String) {
        recordDeletedConversation(cascadeId: cascadeId)
        lock.lock()
        defer { lock.unlock() }
        
        var items = memConversations ?? []
        if items.isEmpty {
            let fileURL = cacheDir.appendingPathComponent("conversations.json")
            if let data = try? Data(contentsOf: fileURL),
               let loaded = try? Self.decoder.decode([ConversationItem].self, from: data) {
                items = loaded
            }
        }
        
        items.removeAll(where: { $0.id == cascadeId })
        memConversations = items
        memSessions.removeValue(forKey: cascadeId)
        memSessionOrder.removeAll { $0 == cascadeId }
        memSessionTitles.removeValue(forKey: cascadeId)
        pendingSessionWrites.removeValue(forKey: cascadeId)
        memLastViewDates[cascadeId] = .missing
        UserDefaults.standard.removeObject(forKey: defaultsKey("ag_last_view_\(cascadeId)"))
        clearDraft(key: cascadeId)
        
        let convFileURL = cacheDir.appendingPathComponent("conversations.json")
        let sessionFileURL: URL? = Self.isValidCascadeId(cascadeId)
            ? cacheDir.appendingPathComponent("sessions/\(cascadeId).json")
            : nil
        
        if let data = try? Self.encoder.encode(items) {
            ioQueue.async {
                try? data.write(to: convFileURL, options: .atomic)
                if let sessionFileURL {
                    try? FileManager.default.removeItem(at: sessionFileURL)
                }
            }
        } else if let sessionFileURL {
            ioQueue.async {
                try? FileManager.default.removeItem(at: sessionFileURL)
            }
        }
    }
    
    // MARK: - Chat Session Cache
    
    public func saveSession(_ session: CachedChatSession) {
        guard Self.isValidCascadeId(session.cascadeId) else { return }
        lock.lock()
        insertMemSessionLocked(session)
        lock.unlock()
        
        if let t = session.title?.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines), !t.isEmpty, t != "未命名会话" {
            updateConversationTitle(cascadeId: session.cascadeId, newTitle: t)
        } else if let firstUserMsg = session.messages.first(where: { $0.isUser }),
                  let prompt = firstUserMsg.content.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).components(separatedBy: CharacterSet.newlines).first(where: { !$0.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).isEmpty }) {
            let derived = String(prompt.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).prefix(36))
            if !derived.isEmpty {
                updateConversationTitle(cascadeId: session.cascadeId, newTitle: derived)
            }
        }
        
        let cascadeId = session.cascadeId
        lock.lock()
        let alreadyScheduled = pendingSessionWrites[cascadeId] != nil
        pendingSessionWrites[cascadeId] = session
        lock.unlock()
        if !alreadyScheduled {
            ioQueue.asyncAfter(deadline: .now() + Self.sessionWriteInterval) { [weak self] in
                self?.writePendingSession(cascadeId)
            }
        }
    }

    /// Keep full loaded conversation history on disk (up to configurable retention days & 1 GB cap)
    /// so jumping to previous turns hits local cache with 0 network latency; only strip huge inline
    /// base64 blobs when remote image URLs are already available.
    private static let maxDiskCachedMessages = 10_000

    /// Returns a disk-safe copy preserving full loaded history (no 40-message truncation) while
    /// keeping `turnOutline` and `historyEpoch` intact for incremental tail catch-up on reopen.
    private static func trimmedForDiskPersistence(_ session: CachedChatSession) -> CachedChatSession {
        guard session.messages.count > maxDiskCachedMessages else { return session }
        let dropped = session.messages.count - maxDiskCachedMessages
        let tail = Array(session.messages.suffix(maxDiskCachedMessages))
        let adjustedOffset = max(0, session.nextOffset) + dropped
        return CachedChatSession(
            cascadeId: session.cascadeId,
            status: session.status,
            duration: session.duration,
            stepCount: session.stepCount,
            totalTools: session.totalTools,
            hasMore: true,
            nextOffset: adjustedOffset,
            messages: tail,
            turnOutline: session.turnOutline,
            title: session.title,
            cascadeConfigRaw: session.cascadeConfigRaw,
            canProceed: session.canProceed,
            proceedArtifactUri: session.proceedArtifactUri,
            pendingInteraction: session.pendingInteraction,
            queuedMessages: session.queuedMessages,
            runningTasks: session.runningTasks,
            workspaceName: session.workspaceName,
            branchOrigin: session.branchOrigin,
            sideQuestions: session.sideQuestions,
            historyEpoch: session.historyEpoch,
            savedAt: session.savedAt
        )
    }

    private func rollingRetentionSeconds() -> TimeInterval {
        let days = UserDefaults.standard.integer(forKey: "antigravity.cache_retention_days")
        let effectiveDays = (days >= 1 && days <= 30) ? days : 2
        return TimeInterval(effectiveDays) * 86400.0
    }

    private func rollingTotalBudgetBytes() -> Int64 {
        let mb = UserDefaults.standard.integer(forKey: "antigravity.media_cache_max_mb")
        let effectiveMB = (mb >= 100 && mb <= 4096) ? mb : 1024
        return Int64(effectiveMB) * 1024 * 1024
    }

    /// Runs on `ioQueue`: encodes and writes the latest pending snapshot of one session.
    private func writePendingSession(_ cascadeId: String) {
        lock.lock()
        let session = pendingSessionWrites.removeValue(forKey: cascadeId)
        lock.unlock()
        guard Self.isValidCascadeId(cascadeId),
              let session else { return }
        let diskSession = Self.trimmedForDiskPersistence(session)
        guard let data = try? Self.encoder.encode(diskSession) else { return }
        try? data.write(to: cacheDir.appendingPathComponent("sessions/\(cascadeId).json"), options: .atomic)
        pruneSessionFiles(maxCount: Self.maxDiskSessions)
    }

    private func pruneSessionFiles(maxCount: Int = 200) {
        let sessionsDir = cacheDir.appendingPathComponent("sessions", isDirectory: true)
        let fm = FileManager.default
        guard let urls = try? fm.contentsOfDirectory(
            at: sessionsDir,
            includingPropertiesForKeys: [.contentModificationDateKey, .fileSizeKey],
            options: [.skipsHiddenFiles]
        ) else { return }
        let jsonFiles = urls.filter { $0.pathExtension == "json" }
        let now = Date()
        let cutoff = now.addingTimeInterval(-rollingRetentionSeconds())
        var alive: [(url: URL, date: Date, size: Int64)] = []
        for u in jsonFiles {
            let rv = try? u.resourceValues(forKeys: [.contentModificationDateKey, .fileSizeKey])
            let d = rv?.contentModificationDate ?? .distantPast
            let sz = Int64(rv?.fileSize ?? 0)
            if d < cutoff {
                try? fm.removeItem(at: u)
            } else {
                alive.append((u, d, sz))
            }
        }
        guard alive.count > maxCount else { return }
        let sorted = alive.sorted { $0.date < $1.date }
        for stale in sorted.prefix(alive.count - maxCount) {
            try? fm.removeItem(at: stale.url)
        }
    }

    // MARK: - Persistent Media Cache (Sent & Viewed Images / Videos, default 2d / 1GB rolling LRU)

    public var mediaCacheDirectory: URL {
        let dir = cacheDir.appendingPathComponent("media_cache", isDirectory: true)
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        return dir
    }

    private static func stableMediaHash(_ key: String) -> String {
        var hash: UInt64 = 14695981039346656037
        for b in key.utf8 {
            hash ^= UInt64(b)
            hash = hash &* 1099511628211
        }
        return String(format: "%016llx", hash)
    }

    public func cachedMediaFileURL(forKey key: String, preferredExtension: String = "bin") -> URL? {
        let trimmed = key.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return nil }
        let stem = Self.stableMediaHash(trimmed)
        let ext = preferredExtension.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let direct = mediaCacheDirectory.appendingPathComponent(ext.isEmpty ? stem : "\(stem).\(ext)")
        let fm = FileManager.default
        if fm.fileExists(atPath: direct.path) {
            let cutoff = Date().addingTimeInterval(-rollingRetentionSeconds())
            if let mdate = (try? direct.resourceValues(forKeys: [.contentModificationDateKey]).contentModificationDate), mdate < cutoff {
                try? fm.removeItem(at: direct)
                return nil
            }
            try? fm.setAttributes([.modificationDate: Date()], ofItemAtPath: direct.path)
            return direct
        }
        if let matches = try? fm.contentsOfDirectory(at: mediaCacheDirectory, includingPropertiesForKeys: nil),
           let hit = matches.first(where: { $0.deletingPathExtension().lastPathComponent == stem }) {
            let cutoff = Date().addingTimeInterval(-rollingRetentionSeconds())
            if let mdate = (try? hit.resourceValues(forKeys: [.contentModificationDateKey]).contentModificationDate), mdate < cutoff {
                try? fm.removeItem(at: hit)
                return nil
            }
            try? fm.setAttributes([.modificationDate: Date()], ofItemAtPath: hit.path)
            return hit
        }
        return nil
    }

    @discardableResult
    public func storeMediaFile(from sourceURL: URL, forKeys keys: [String], preferredExtension: String) -> URL? {
        guard FileManager.default.fileExists(atPath: sourceURL.path) else { return nil }
        let ext = preferredExtension.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        var firstDest: URL? = nil
        let fm = FileManager.default
        for rawKey in keys {
            let key = rawKey.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !key.isEmpty else { continue }
            let stem = Self.stableMediaHash(key)
            let dest = mediaCacheDirectory.appendingPathComponent(ext.isEmpty ? stem : "\(stem).\(ext)")
            try? fm.removeItem(at: dest)
            do {
                try fm.copyItem(at: sourceURL, to: dest)
                if firstDest == nil { firstDest = dest }
            } catch {}
        }
        ioQueue.async { [weak self] in
            self?.pruneRollingCaches()
        }
        return firstDest
    }

    @discardableResult
    public func storeMediaData(_ data: Data, forKeys keys: [String], preferredExtension: String) -> URL? {
        guard !data.isEmpty else { return nil }
        let ext = preferredExtension.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        var firstDest: URL? = nil
        for rawKey in keys {
            let key = rawKey.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !key.isEmpty else { continue }
            let stem = Self.stableMediaHash(key)
            let dest = mediaCacheDirectory.appendingPathComponent(ext.isEmpty ? stem : "\(stem).\(ext)")
            do {
                try data.write(to: dest, options: .atomic)
                if firstDest == nil { firstDest = dest }
            } catch {}
        }
        ioQueue.async { [weak self] in
            self?.pruneRollingCaches()
        }
        return firstDest
    }

    public func pruneRollingCaches() {
        pruneSessionFiles(maxCount: 200)
        let fm = FileManager.default
        let dir = mediaCacheDirectory
        guard let urls = try? fm.contentsOfDirectory(
            at: dir,
            includingPropertiesForKeys: [.contentModificationDateKey, .fileSizeKey],
            options: [.skipsHiddenFiles]
        ) else { return }
        let cutoff = Date().addingTimeInterval(-rollingRetentionSeconds())
        var alive: [(url: URL, date: Date, size: Int64)] = []
        var totalBytes: Int64 = 0
        for u in urls {
            let rv = try? u.resourceValues(forKeys: [.contentModificationDateKey, .fileSizeKey])
            let d = rv?.contentModificationDate ?? .distantPast
            let sz = Int64(rv?.fileSize ?? 0)
            if d < cutoff {
                try? fm.removeItem(at: u)
            } else {
                alive.append((u, d, sz))
                totalBytes += sz
            }
        }
        let budget = rollingTotalBudgetBytes()
        if totalBytes > budget {
            let sorted = alive.sorted { $0.date < $1.date }
            for item in sorted {
                guard totalBytes > budget else { break }
                try? fm.removeItem(at: item.url)
                totalBytes -= item.size
            }
        }
    }

    public func totalLocalCacheBytes() -> Int64 {
        let fm = FileManager.default
        var total: Int64 = 0
        for sub in [cacheDir.appendingPathComponent("sessions", isDirectory: true), mediaCacheDirectory] {
            if let urls = try? fm.contentsOfDirectory(at: sub, includingPropertiesForKeys: [.fileSizeKey], options: [.skipsHiddenFiles]) {
                for u in urls {
                    total += Int64((try? u.resourceValues(forKeys: [.fileSizeKey]).fileSize) ?? 0)
                }
            }
        }
        return total
    }

    /// Writes every pending session now (e.g. when the app moves to the background).
    public func flushPendingSessionWrites() {
        lock.lock()
        let ids = Array(pendingSessionWrites.keys)
        lock.unlock()
        guard !ids.isEmpty else { return }
        ioQueue.async { [weak self] in
            for id in ids {
                self?.writePendingSession(id)
            }
        }
    }
    
    public func loadMemoryCachedSession(for cascadeId: String) -> CachedChatSession? {
        guard Self.isValidCascadeId(cascadeId) else { return nil }
        lock.lock()
        defer { lock.unlock() }
        if let mem = memSessions[cascadeId] ?? pendingSessionWrites[cascadeId] {
            if let existingIdx = memSessionOrder.firstIndex(of: cascadeId) {
                memSessionOrder.remove(at: existingIdx)
                memSessionOrder.append(cascadeId)
            }
            return mem
        }
        return nil
    }

    public func loadSession(for cascadeId: String) -> CachedChatSession? {
        guard Self.isValidCascadeId(cascadeId) else { return nil }
        if let mem = loadMemoryCachedSession(for: cascadeId) {
            return mem
        }
        
        let fileURL = cacheDir.appendingPathComponent("sessions/\(cascadeId).json")
        guard let data = try? Data(contentsOf: fileURL),
              let decoded = try? Self.decoder.decode(CachedChatSession.self, from: data) else {
            return nil
        }
        let session = decoded.healingMisclassifiedTools()
        
        lock.lock()
        insertMemSessionLocked(session)
        lock.unlock()
        return session
    }
    
    public func loadSessionAsync(for cascadeId: String) async -> CachedChatSession? {
        guard Self.isValidCascadeId(cascadeId) else { return nil }
        lock.lock()
        if let mem = memSessions[cascadeId] ?? pendingSessionWrites[cascadeId] {
            lock.unlock()
            return mem
        }
        lock.unlock()
        return await withCheckedContinuation { continuation in
            ioQueue.async { [weak self] in
                guard let self = self else {
                    continuation.resume(returning: nil)
                    return
                }
                let session = self.loadSession(for: cascadeId)
                continuation.resume(returning: session)
            }
        }
    }
    
    public func prewarmSessions(for cascadeIds: [String]) {
        guard !cascadeIds.isEmpty else { return }
        let boundedIds = Array(cascadeIds.filter { Self.isValidCascadeId($0) && !$0.hasPrefix("local_draft_") }.prefix(Self.maxMemSessions))
        guard !boundedIds.isEmpty else { return }
        ioQueue.async { [weak self] in
            guard let self = self else { return }
            for cid in boundedIds {
                self.lock.lock()
                let exists = self.memSessions[cid] != nil
                self.lock.unlock()
                if exists { continue }
                
                let fileURL = self.cacheDir.appendingPathComponent("sessions/\(cid).json")
                if let data = try? Data(contentsOf: fileURL),
                   let decoded = try? Self.decoder.decode(CachedChatSession.self, from: data) {
                    let session = decoded.healingMisclassifiedTools()
                    self.lock.lock()
                    self.insertMemSessionLocked(session)
                    self.lock.unlock()
                }
            }
        }
    }
    
    public func clearCache() {
        lock.lock()
        let ns = storageNamespace
        lock.unlock()
        clearStorage(forNamespace: ns)
    }
    
    // MARK: - Drafts Cache
    
    public func getDraft(for key: String) -> String {
        guard !key.isEmpty else { return "" }
        lock.lock()
        defer { lock.unlock() }
        if let draft = memDrafts[key] {
            return draft
        }
        if let saved = UserDefaults.standard.string(forKey: defaultsKey("ag_draft_\(key)")) {
            memDrafts[key] = saved
            return saved
        }
        memDrafts[key] = ""
        return ""
    }
    
    public func hasDraft(for key: String) -> Bool {
        let hasText = !getDraft(for: key).trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        let hasImgs = hasDraftImages(for: key)
        let hasFiles = DraftFileStore.shared.hasFiles(for: key)
        let isRecording = AudioRecorderManager.shared.isRecording && AudioRecorderManager.shared.currentCascadeId == key
        return hasText || hasImgs || hasFiles || isRecording
    }

    /// O(|activeDrafts|) lookup of all conversation/draft keys that currently hold text, images, files,
    /// or an active voice recording — avoids O(N) mutex scans across large conversation lists on Main Thread.
    public func activeDraftKeys() -> Set<String> {
        lock.lock()
        if knownNonEmptyDraftKeys == nil {
            let prefix = defaultsKey("ag_draft_")
            let datePrefix = defaultsKey("ag_draft_date_")
            var discovered = Set<String>()
            for (k, v) in UserDefaults.standard.dictionaryRepresentation() {
                guard k.hasPrefix(prefix), !k.hasPrefix(datePrefix) else { continue }
                if let str = v as? String, !str.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    let rawKey = String(k.dropFirst(prefix.count))
                    if !rawKey.isEmpty {
                        discovered.insert(rawKey)
                        memDrafts[rawKey] = str
                    }
                }
            }
            knownNonEmptyDraftKeys = discovered
        }
        var result = knownNonEmptyDraftKeys ?? []
        for (k, imgs) in memDraftImages where !imgs.isEmpty {
            result.insert(k)
        }
        let imgDirs = ensureDraftImagesDirIndexLoadedLocked()
        for dirName in imgDirs {
            result.insert(dirName)
        }
        lock.unlock()

        for fileKey in DraftFileStore.shared.activeDraftKeys() {
            result.insert(fileKey)
        }
        if AudioRecorderManager.shared.isRecording {
            let recId = AudioRecorderManager.shared.currentCascadeId
            if !recId.isEmpty {
                result.insert(recId)
            }
        }
        return result
    }
    
    public func saveDraft(key: String, text: String) {
        guard !key.isEmpty else { return }
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.isEmpty {
            clearTextDraft(key: key)
            return
        }
        
        lock.lock()
        let old = memDrafts[key]
        memDrafts[key] = text
        knownNonEmptyDraftKeys?.insert(key)
        UserDefaults.standard.set(text, forKey: defaultsKey("ag_draft_\(key)"))
        let now = Date()
        memDraftDates[key] = .present(now)
        UserDefaults.standard.set(now, forKey: defaultsKey("ag_draft_date_\(key)"))
        
        if key.hasPrefix("local_draft_") {
            ensureLocalDraftSessionsLoaded()
            if var session = memLocalDraftSessions?[key] {
                session.draftText = text
                session.updatedAt = now
                memLocalDraftSessions?[key] = session
                persistDraftSessionsToDisk()
            }
        }
        lock.unlock()
        
        let wasEmpty = (old ?? "").trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        if old != text && (wasEmpty || key.hasPrefix("local_draft_")) {
            DispatchQueue.main.async {
                NotificationCenter.default.post(name: .conversationDraftChanged, object: key)
            }
        }
    }
    
    public func clearTextDraft(key: String) {
        guard !key.isEmpty else { return }
        lock.lock()
        let draftK = defaultsKey("ag_draft_\(key)")
        let dateK = defaultsKey("ag_draft_date_\(key)")
        let hadValue = (memDrafts[key] != nil) || (UserDefaults.standard.object(forKey: draftK) != nil)
        memDrafts.removeValue(forKey: key)
        knownNonEmptyDraftKeys?.remove(key)
        UserDefaults.standard.removeObject(forKey: draftK)
        memDraftDates[key] = .missing
        UserDefaults.standard.removeObject(forKey: dateK)
        if key.hasPrefix("local_draft_") {
            ensureLocalDraftSessionsLoaded()
            let hasSlashCommands = !(memLocalDraftSessions?[key]?.draftSlashCommands.isEmpty ?? true)
            if !hasDraftImages(for: key) && !DraftFileStore.shared.hasFiles(for: key) && !hasSlashCommands {
                memLocalDraftSessions?.removeValue(forKey: key)
                persistDraftSessionsToDisk()
            } else if var session = memLocalDraftSessions?[key] {
                session.draftText = ""
                session.updatedAt = Date()
                memLocalDraftSessions?[key] = session
                persistDraftSessionsToDisk()
            }
        }
        lock.unlock()
        
        if hadValue {
            DispatchQueue.main.async {
                NotificationCenter.default.post(name: .conversationDraftChanged, object: key)
            }
        }
    }
    
    public func clearDraft(key: String) {
        guard !key.isEmpty else { return }
        let hadFiles = DraftFileStore.shared.hasFiles(for: key)
        lock.lock()
        let draftK = defaultsKey("ag_draft_\(key)")
        let dateK = defaultsKey("ag_draft_date_\(key)")
        let hadValue = (memDrafts[key] != nil)
            || (UserDefaults.standard.object(forKey: draftK) != nil)
            || hasDraftImages(for: key)
            || hadFiles
        memDrafts.removeValue(forKey: key)
        knownNonEmptyDraftKeys?.remove(key)
        UserDefaults.standard.removeObject(forKey: draftK)
        memDraftDates[key] = .missing
        UserDefaults.standard.removeObject(forKey: dateK)
        if key.hasPrefix("local_draft_") {
            ensureLocalDraftSessionsLoaded()
            memLocalDraftSessions?.removeValue(forKey: key)
            persistDraftSessionsToDisk()
        }
        lock.unlock()
        
        clearDraftImages(key: key)
        DraftFileStore.shared.clear(key: key)
        
        if hadValue {
            DispatchQueue.main.async {
                NotificationCenter.default.post(name: .conversationDraftChanged, object: key)
            }
        }
    }
    
    // MARK: - Draft Images Cache
    
    private func safeDraftImageKey(_ key: String) -> String {
        key.replacingOccurrences(of: "/", with: "_").replacingOccurrences(of: ":", with: "_")
    }

    private func draftImagesDir(for key: String) -> URL {
        cacheDir.appendingPathComponent("draft_images/\(safeDraftImageKey(key))", isDirectory: true)
    }

    /// 一次性扫描当前命名空间下的 `draft_images/` 目录索引，避免列表首帧对每个会话逐一触发磁盘系统调用。
    private func ensureDraftImagesDirIndexLoadedLocked() -> Set<String> {
        if let existing = draftImagesExistingDirs {
            return existing
        }
        let root = directory(forNamespace: storageNamespace).appendingPathComponent("draft_images", isDirectory: true)
        let names = (try? FileManager.default.contentsOfDirectory(atPath: root.path)) ?? []
        let set = Set(names)
        draftImagesExistingDirs = set
        return set
    }
    
    public func saveDraftImages(key: String, images: [Data]) {
        guard !key.isEmpty else { return }
        let safeKey = safeDraftImageKey(key)
        lock.lock()
        let oldImages = memDraftImages[key] ?? []
        memDraftImages[key] = images
        if draftImagesExistingDirs != nil {
            if images.isEmpty {
                draftImagesExistingDirs?.remove(safeKey)
            } else {
                draftImagesExistingDirs?.insert(safeKey)
            }
        }
        if key.hasPrefix("local_draft_") {
            ensureLocalDraftSessionsLoaded()
            if var session = memLocalDraftSessions?[key] {
                session.draftImages = images
                session.updatedAt = Date()
                memLocalDraftSessions?[key] = session
                persistDraftSessionsToDisk()
            }
        }
        lock.unlock()
        
        let dir = draftImagesDir(for: key)
        ioQueue.async {
            let fm = FileManager.default
            if images.isEmpty {
                try? fm.removeItem(at: dir)
            } else {
                try? fm.createDirectory(at: dir, withIntermediateDirectories: true)
                if let existing = try? fm.contentsOfDirectory(at: dir, includingPropertiesForKeys: nil) {
                    for file in existing {
                        try? fm.removeItem(at: file)
                    }
                }
                for (i, data) in images.enumerated() {
                    let file = dir.appendingPathComponent("\(i).jpg")
                    try? data.write(to: file, options: .atomic)
                }
            }
        }
        
        if oldImages.count != images.count {
            DispatchQueue.main.async {
                NotificationCenter.default.post(name: .conversationDraftChanged, object: key)
            }
        }
    }
    
    public func getMemoryDraftImages(for key: String) -> [Data]? {
        guard !key.isEmpty else { return [] }
        lock.lock()
        defer { lock.unlock() }
        return memDraftImages[key]
    }

    public func getDraftImages(for key: String) -> [Data] {
        guard !key.isEmpty else { return [] }
        lock.lock()
        if let mem = memDraftImages[key] {
            lock.unlock()
            return mem
        }
        if key.hasPrefix("local_draft_") {
            ensureLocalDraftSessionsLoaded()
            if let session = memLocalDraftSessions?[key], !session.draftImages.isEmpty {
                let imgs = session.draftImages
                memDraftImages[key] = imgs
                lock.unlock()
                return imgs
            }
        }
        lock.unlock()
        
        let dir = draftImagesDir(for: key)
        let fm = FileManager.default
        guard let files = try? fm.contentsOfDirectory(at: dir, includingPropertiesForKeys: nil) else {
            lock.lock()
            memDraftImages[key] = []
            lock.unlock()
            return []
        }
        let validFiles = files.filter { ["jpg", "jpeg", "png"].contains($0.pathExtension.lowercased()) }
        let sorted = validFiles.sorted {
            let n1 = Int($0.deletingPathExtension().lastPathComponent) ?? 0
            let n2 = Int($1.deletingPathExtension().lastPathComponent) ?? 0
            return n1 < n2
        }
        var loaded: [Data] = []
        for file in sorted {
            if let d = try? Data(contentsOf: file) {
                loaded.append(d)
            }
        }
        lock.lock()
        memDraftImages[key] = loaded
        if key.hasPrefix("local_draft_") && !loaded.isEmpty {
            ensureLocalDraftSessionsLoaded()
            if var session = memLocalDraftSessions?[key], session.draftImages.isEmpty {
                session.draftImages = loaded
                memLocalDraftSessions?[key] = session
                persistDraftSessionsToDisk()
            }
        }
        lock.unlock()
        return loaded
    }
    
    public func getDraftImagesAsync(for key: String) async -> [Data] {
        lock.lock()
        if let mem = memDraftImages[key] {
            lock.unlock()
            return mem
        }
        lock.unlock()
        return await withCheckedContinuation { continuation in
            ioQueue.async { [weak self] in
                guard let self = self else {
                    continuation.resume(returning: [])
                    return
                }
                let images = self.getDraftImages(for: key)
                continuation.resume(returning: images)
            }
        }
    }
    
    public func hasDraftImages(for key: String) -> Bool {
        guard !key.isEmpty else { return false }
        lock.lock()
        if let mem = memDraftImages[key] {
            if !mem.isEmpty {
                lock.unlock()
                return true
            }
            if key.hasPrefix("local_draft_") {
                ensureLocalDraftSessionsLoaded()
                let hasSessionImages = !(memLocalDraftSessions?[key]?.draftImages.isEmpty ?? true)
                lock.unlock()
                return hasSessionImages
            }
            lock.unlock()
            return false
        }
        if key.hasPrefix("local_draft_") {
            ensureLocalDraftSessionsLoaded()
            if let session = memLocalDraftSessions?[key], !session.draftImages.isEmpty {
                lock.unlock()
                return true
            }
        }
        let safeKey = safeDraftImageKey(key)
        let existingDirs = ensureDraftImagesDirIndexLoadedLocked()
        if !existingDirs.contains(safeKey) {
            memDraftImages[key] = []
            lock.unlock()
            return false
        }
        lock.unlock()
        
        let dir = draftImagesDir(for: key)
        let fm = FileManager.default
        if let files = try? fm.contentsOfDirectory(at: dir, includingPropertiesForKeys: nil) {
            let valid = files.filter { ["jpg", "jpeg", "png"].contains($0.pathExtension.lowercased()) }
            if valid.isEmpty {
                lock.lock()
                if memDraftImages[key] == nil {
                    memDraftImages[key] = []
                }
                lock.unlock()
            }
            return !valid.isEmpty
        }
        lock.lock()
        if memDraftImages[key] == nil {
            memDraftImages[key] = []
        }
        lock.unlock()
        return false
    }
    
    public func clearDraftImages(key: String) {
        guard !key.isEmpty else { return }
        let safeKey = safeDraftImageKey(key)
        lock.lock()
        let hadImages = !(memDraftImages[key]?.isEmpty ?? true)
        memDraftImages[key] = []
        draftImagesExistingDirs?.remove(safeKey)
        if key.hasPrefix("local_draft_") {
            ensureLocalDraftSessionsLoaded()
            if var session = memLocalDraftSessions?[key] {
                session.draftImages = []
                memLocalDraftSessions?[key] = session
                persistDraftSessionsToDisk()
            }
        }
        lock.unlock()
        
        let dir = draftImagesDir(for: key)
        ioQueue.async {
            try? FileManager.default.removeItem(at: dir)
        }
        
        if hadImages {
            DispatchQueue.main.async {
                NotificationCenter.default.post(name: .conversationDraftChanged, object: key)
            }
        }
    }
    
    // MARK: - Local Draft Sessions Cache
    
    private func ensureLocalDraftSessionsLoaded() {
        if memLocalDraftSessions != nil { return }
        let fileURL = cacheDir.appendingPathComponent("draft_sessions.json")
        guard let data = try? Data(contentsOf: fileURL),
              let items = try? Self.decoder.decode([LocalDraftSession].self, from: data) else {
            memLocalDraftSessions = [:]
            return
        }
        var dict: [String: LocalDraftSession] = [:]
        for item in items {
            dict[item.id] = item
        }
        memLocalDraftSessions = dict
    }
    
    private func persistDraftSessionsToDisk() {
        guard let dict = memLocalDraftSessions else { return }
        let list = Array(dict.values)
        guard let data = try? Self.encoder.encode(list) else { return }
        let fileURL = cacheDir.appendingPathComponent("draft_sessions.json")
        ioQueue.async {
            try? data.write(to: fileURL, options: .atomic)
        }
    }
    
    public func createLocalDraftSession(
        project: ProjectItem,
        draftText: String = "",
        draftSlashCommands: [SlashCommandOption] = []
    ) -> LocalDraftSession {
        let session = LocalDraftSession(
            project: project,
            draftText: draftText,
            draftSlashCommands: draftSlashCommands
        )
        lock.lock()
        ensureLocalDraftSessionsLoaded()
        memLocalDraftSessions?[session.id] = session
        // 空白新建草稿仅驻留内存，避免点击“新建对话”瞬间的同步磁盘写入卡住推入转场首帧；
        // 一旦用户输入文本、附件或斜杠命令，saveLocalDraftSession 会立即持久化。
        if !draftText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || !draftSlashCommands.isEmpty {
            persistDraftSessionsToDisk()
        }
        lock.unlock()
        if !draftText.isEmpty {
            saveDraft(key: session.id, text: draftText)
        }
        return session
    }
    
    public func saveLocalDraftSession(_ session: LocalDraftSession) {
        lock.lock()
        ensureLocalDraftSessionsLoaded()
        let trimmed = session.draftText.trimmingCharacters(in: .whitespacesAndNewlines)
        let hasImages = !session.draftImages.isEmpty || hasDraftImages(for: session.id)
        let hasFiles = DraftFileStore.shared.hasFiles(for: session.id)
        let hasSlashCommands = !session.draftSlashCommands.isEmpty
        let isRecording = AudioRecorderManager.shared.isRecording && AudioRecorderManager.shared.currentCascadeId == session.id
        if trimmed.isEmpty && !hasImages && !hasFiles && !hasSlashCommands && !isRecording {
            memLocalDraftSessions?.removeValue(forKey: session.id)
        } else {
            var toSave = session
            if toSave.draftImages.isEmpty, let mem = memDraftImages[session.id], !mem.isEmpty {
                toSave.draftImages = mem
            }
            memLocalDraftSessions?[session.id] = toSave
        }
        persistDraftSessionsToDisk()
        lock.unlock()
    }
    
    public func getLocalDraftSession(id: String) -> LocalDraftSession? {
        lock.lock()
        defer { lock.unlock() }
        ensureLocalDraftSessionsLoaded()
        guard var session = memLocalDraftSessions?[id] else { return nil }
        if session.draftImages.isEmpty {
            let imgs = memDraftImages[id] ?? []
            if !imgs.isEmpty {
                session.draftImages = imgs
            }
        }
        return session
    }
    
    public func loadLocalDraftSessions() -> [LocalDraftSession] {
        lock.lock()
        defer { lock.unlock() }
        ensureLocalDraftSessionsLoaded()
        guard let dict = memLocalDraftSessions else { return [] }
        return dict.values.filter { session in
            let text = memDrafts[session.id] ?? UserDefaults.standard.string(forKey: defaultsKey("ag_draft_\(session.id)")) ?? session.draftText
            let hasImages = !session.draftImages.isEmpty || hasDraftImages(for: session.id)
            let hasFiles = DraftFileStore.shared.hasFiles(for: session.id)
            let hasSlashCommands = !session.draftSlashCommands.isEmpty
            let isRecording = AudioRecorderManager.shared.isRecording && AudioRecorderManager.shared.currentCascadeId == session.id
            return !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || hasImages || hasFiles || hasSlashCommands || isRecording
        }.sorted { $0.updatedAt > $1.updatedAt }
    }
    
    public func loadLocalDraftConversations() -> [ConversationItem] {
        let active = loadLocalDraftSessions()
        return active.map { session in
            var s = session
            let text = getDraft(for: session.id)
            if !text.isEmpty {
                s.draftText = text
            }
            if s.draftImages.isEmpty {
                s.draftImages = getDraftImages(for: session.id)
            }
            return s.toConversationItem()
        }
    }
    
    public func deleteLocalDraftSession(id: String) {
        DraftFileStore.shared.clear(key: id)
        lock.lock()
        ensureLocalDraftSessionsLoaded()
        memLocalDraftSessions?.removeValue(forKey: id)
        persistDraftSessionsToDisk()
        
        var hadConv = false
        if var convs = memConversations {
            let countBefore = convs.count
            convs.removeAll(where: { $0.id == id })
            if convs.count != countBefore {
                hadConv = true
                memConversations = convs
            }
        }
        lock.unlock()
        
        if hadConv, let convs = memConversations, let data = try? Self.encoder.encode(convs) {
            let fileURL = cacheDir.appendingPathComponent("conversations.json")
            ioQueue.async {
                try? data.write(to: fileURL, options: .atomic)
            }
        }
        
        clearDraft(key: id)
        clearDraftImages(key: id)
        
        DispatchQueue.main.async {
            NotificationCenter.default.post(name: .conversationDraftDeleted, object: id)
            NotificationCenter.default.post(name: .conversationDraftChanged, object: id)
        }
    }
}
