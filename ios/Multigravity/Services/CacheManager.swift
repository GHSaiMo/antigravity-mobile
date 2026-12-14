import Foundation
import CryptoKit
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

    public func withSavedAt(_ newSavedAt: Date) -> CachedChatSession {
        guard newSavedAt != savedAt else { return self }
        return CachedChatSession(
            cascadeId: cascadeId,
            status: status,
            duration: duration,
            stepCount: stepCount,
            totalTools: totalTools,
            hasMore: hasMore,
            nextOffset: nextOffset,
            messages: messages,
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
            savedAt: newSavedAt
        )
    }
}

public extension Notification.Name {
    static let conversationDraftChanged = Notification.Name("com.antigravity.mobile.draftChanged")
    static let conversationDraftDeleted = Notification.Name("com.antigravity.mobile.draftDeleted")
    static let conversationUpserted = Notification.Name("com.antigravity.mobile.conversationUpserted")
    static let conversationDeleted = Notification.Name("com.antigravity.mobile.conversationDeleted")
}

public final class CacheManager: @unchecked Sendable {
    public nonisolated static let shared = CacheManager()
    
    private nonisolated let baseCacheDir: URL
    private nonisolated let lock = NSRecursiveLock()
    private nonisolated let ioQueue = DispatchQueue(label: "com.antigravity.mobile.cache.io", qos: .utility)
    private nonisolated static let decoder = JSONDecoder()
    private nonisolated static let encoder = JSONEncoder()
    private nonisolated static let deterministicEncoder: JSONEncoder = {
        let enc = JSONEncoder()
        enc.outputFormatting = [.sortedKeys]
        return enc
    }()

    private nonisolated(unsafe) var storageNamespace: String = ""

    private nonisolated func directory(forNamespace ns: String) -> URL {
        if ns.isEmpty {
            return baseCacheDir
        }
        return baseCacheDir.appendingPathComponent("profiles", isDirectory: true).appendingPathComponent(ns, isDirectory: true)
    }

    private nonisolated var cacheDir: URL {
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
        memTokenHistory = nil
        memSessions.removeAll()
        memSessionOrder.removeAll()
        memSessionTitles.removeAll()
        for entry in pendingSessionWriteWorkItems.values {
            entry.workItem.cancel()
        }
        pendingSessionWriteWorkItems.removeAll()
        pendingSessionWrites.removeAll()
        pendingSaveConversationsWorkItem?.cancel()
        pendingSaveConversationsWorkItem = nil
        pendingConversationsWrite = nil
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
        _deletedTombstonesRevision &+= 1
        memPinnedConversations = nil
        memMediaAliases = nil
        memMediaStemIndex = nil
        lastMediaMtimeTouchByPath.removeAll()
        lastRollingCachePruneAt = .distantPast
        let targetDir = directory(forNamespace: namespace)
        lock.unlock()

        let fm = FileManager.default
        try? fm.createDirectory(at: targetDir.appendingPathComponent("sessions", isDirectory: true), withIntermediateDirectories: true)
        try? fm.createDirectory(at: targetDir.appendingPathComponent("draft_images", isDirectory: true), withIntermediateDirectories: true)
    }

    public func clearStorage(forNamespace namespace: String) {
        let targetDir = directory(forNamespace: namespace)
        let targetPrefix = targetDir.standardizedFileURL.path
        lock.lock()
        let isCurrent = (storageNamespace == namespace)
        if isCurrent {
            memConversations = nil
            memMcpServers = nil
            memSkills = nil
            memTokenHistory = nil
            memSessions.removeAll()
            memSessionOrder.removeAll()
            memSessionTitles.removeAll()
            for entry in pendingSessionWriteWorkItems.values {
                entry.workItem.cancel()
            }
            pendingSessionWriteWorkItems.removeAll()
            pendingSessionWrites.removeAll()
            pendingSaveConversationsWorkItem?.cancel()
            pendingSaveConversationsWorkItem = nil
            pendingConversationsWrite = nil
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
            _deletedTombstonesRevision &+= 1
            memPinnedConversations = nil
            memMediaAliases = nil
            memMediaStemIndex = nil
            lastMediaMtimeTouchByPath.removeAll()
            lastRollingCachePruneAt = .distantPast
        }
        lastWrittenFileDigests = lastWrittenFileDigests.filter { !$0.key.hasPrefix(targetPrefix) }
        lastPersistedSessionSavedAt = lastPersistedSessionSavedAt.filter { !$0.key.hasPrefix(targetPrefix) }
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
    
    private nonisolated(unsafe) var memConversations: [ConversationItem]?
    private var memMcpServers: [McpServerState]?
    private var memSkills: [SkillInfo]?
    private var memTokenHistory: TokenHistoryResponse?
    private nonisolated(unsafe) var memSessions: [String: CachedChatSession] = [:]
    private nonisolated(unsafe) var memSessionOrder: [String] = []
    private nonisolated(unsafe) var memSessionTitles: [String: String] = [:]
    private nonisolated static let maxMemSessions = 15
    private nonisolated static let maxDiskSessions = 100
    private nonisolated static let safeCascadeIDRegex = try! NSRegularExpression(
        pattern: #"^(?:local_draft_|draft_)?[A-Za-z0-9][A-Za-z0-9_-]{0,127}$"#
    )

    public nonisolated static func isValidCascadeId(_ raw: String) -> Bool {
        guard !raw.isEmpty, raw.utf8.count <= 145 else { return false }
        let range = NSRange(raw.startIndex..<raw.endIndex, in: raw)
        return safeCascadeIDRegex.firstMatch(in: raw, options: [], range: range) != nil
    }

    private nonisolated func insertMemSessionLocked(_ session: CachedChatSession) {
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

    private nonisolated static func deriveTitle(from session: CachedChatSession) -> String? {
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
    /// second while an agent runs); disk writes use adaptive coalescing (`15s` while streaming, `3s` when
    /// idle/finished) plus SHA-256 content deduplication so multi-MB sessions do not exhaust iOS's 24h
    /// `diskwrites_resource` budget, while `memSessions` stays live in RAM and `didEnterBackground` flushes immediately.
    private nonisolated(unsafe) var pendingSessionWrites: [String: CachedChatSession] = [:]
    private nonisolated(unsafe) var pendingSessionWriteWorkItems: [String: (workItem: DispatchWorkItem, isStreamingDelay: Bool)] = [:]
    private nonisolated static let idleSessionWriteInterval: TimeInterval = 3.0
    private nonisolated static let streamingSessionWriteInterval: TimeInterval = 15.0
    private nonisolated static let conversationsWriteInterval: TimeInterval = 3.0
    private nonisolated static let sessionPruneMinInterval: TimeInterval = 60.0
    private nonisolated(unsafe) var lastWrittenFileDigests: [String: Data] = [:]
    private nonisolated(unsafe) var lastPersistedSessionSavedAt: [String: Date] = [:]
    private nonisolated(unsafe) var lastSessionPruneAt: Date = .distantPast
    private nonisolated(unsafe) var pendingConversationsWrite: (items: [ConversationItem], fileURL: URL)? = nil

    private nonisolated static func isStreamingSessionStatus(_ status: String) -> Bool {
        let upper = status.uppercased()
        return upper.contains("RUNNING")
            || upper.contains("IN_PROGRESS")
            || upper.contains("GENERATING")
            || upper.contains("STREAMING")
    }

    @discardableResult
    private nonisolated func writeDataIfChangedOnIOQueue(_ data: Data, to fileURL: URL) -> Bool {
        let digest = Data(SHA256.hash(data: data))
        let key = fileURL.standardizedFileURL.path
        lock.lock()
        let previousDigest = lastWrittenFileDigests[key]
        lock.unlock()
        if previousDigest == digest && FileManager.default.fileExists(atPath: fileURL.path) {
            return false
        }
        do {
            try data.write(to: fileURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
            lock.lock()
            lastWrittenFileDigests[key] = digest
            lock.unlock()
            return true
        } catch {
            return false
        }
    }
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
    private nonisolated(unsafe) var pendingSaveConversationsWorkItem: DispatchWorkItem? = nil
    private var memLocalDraftSessions: [String: LocalDraftSession]?
    private var memTouchDates: [String: CachedDateEntry] = [:]
    private var memDraftDates: [String: CachedDateEntry] = [:]
    private var memDeletedConversations: [String: Date] = [:]
    private var hasLoadedDeletedConversations: Bool = false
    private nonisolated(unsafe) var _deletedTombstonesRevision: UInt64 = 0
    private let deletedTombstoneTTL: TimeInterval = 600.0 // 10 minutes
    private var memPinnedConversations: Set<String>?
    private nonisolated(unsafe) var memMediaAliases: [String: String]?
    private nonisolated(unsafe) var memMediaStemIndex: [String: String]?
    private nonisolated(unsafe) var lastMediaMtimeTouchByPath: [String: Date] = [:]
    private nonisolated(unsafe) var lastRollingCachePruneAt: Date = .distantPast
    private nonisolated static let mediaAliasesFilename = "aliases.json"
    private nonisolated static let mediaMtimeTouchMinInterval: TimeInterval = 3600.0
    private nonisolated static let rollingCachePruneMinInterval: TimeInterval = 60.0
    private nonisolated static let maxSessionDiskBytes: Int64 = 128 * 1024 * 1024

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
                    isCloud: old.isCloud,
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
                pendingSaveConversationsWorkItem?.cancel()
                pendingSaveConversationsWorkItem = nil
                pendingConversationsWrite = nil
                let fileURL = cacheDir.appendingPathComponent("conversations.json")
                let snapshotItems = items
                ioQueue.async { [weak self] in
                    guard let self, let data = try? Self.deterministicEncoder.encode(snapshotItems) else { return }
                    self.writeDataIfChangedOnIOQueue(data, to: fileURL)
                }
            }
            lock.unlock()
            return
        }
        let targetNS = storageNamespace
        let fileURL = directory(forNamespace: targetNS).appendingPathComponent("conversations.json")
        lock.unlock()
        
        ioQueue.async { [weak self] in
            guard let self = self else { return }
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
                    isCloud: old.isCloud,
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
                if self.storageNamespace == targetNS {
                    self.memConversations = items
                }
                self.lock.unlock()
                if let out = try? Self.deterministicEncoder.encode(items) {
                    self.writeDataIfChangedOnIOQueue(out, to: fileURL)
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
        _deletedTombstonesRevision &+= 1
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
        _deletedTombstonesRevision &+= 1
        return false
    }

    public var deletedTombstonesRevision: UInt64 {
        lock.lock()
        defer { lock.unlock() }
        ensureDeletedConversationsLoadedLocked()
        if !memDeletedConversations.isEmpty {
            let now = Date()
            var removedAny = false
            for (cid, deletedAt) in memDeletedConversations {
                if now.timeIntervalSince(deletedAt) >= deletedTombstoneTTL {
                    memDeletedConversations.removeValue(forKey: cid)
                    removedAny = true
                }
            }
            if removedAny {
                _deletedTombstonesRevision &+= 1
            }
        }
        return _deletedTombstonesRevision
    }

    public func deletedConversationIDsSnapshot() -> Set<String> {
        lock.lock()
        defer { lock.unlock() }
        ensureDeletedConversationsLoadedLocked()
        guard !memDeletedConversations.isEmpty else { return [] }
        let now = Date()
        var active: Set<String> = []
        active.reserveCapacity(memDeletedConversations.count)
        var removedAny = false
        for (cid, deletedAt) in memDeletedConversations {
            if now.timeIntervalSince(deletedAt) < deletedTombstoneTTL {
                active.insert(cid)
            } else {
                memDeletedConversations.removeValue(forKey: cid)
                removedAny = true
            }
        }
        if removedAny {
            _deletedTombstonesRevision &+= 1
        }
        return active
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

    public func markConversationAsRead(cascadeId: String, at date: Date = Date()) {
        lock.lock()
        let effectiveDate: Date
        if let existing = memLastViewDates[cascadeId]?.date,
           existing.timeIntervalSinceReferenceDate > date.timeIntervalSinceReferenceDate {
            effectiveDate = existing
        } else {
            effectiveDate = date
        }
        memLastViewDates[cascadeId] = .present(effectiveDate)
        UserDefaults.standard.set(effectiveDate, forKey: defaultsKey("ag_last_view_\(cascadeId)"))
        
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
                isCloud: old.isCloud,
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
                forkStepIndex: old.forkStepIndex,
                attentionDismissed: old.attentionDismissed,
                errorDismissed: old.errorDismissed,
                interactionDismissed: old.interactionDismissed,
                proceedDismissed: old.proceedDismissed,
                actionKind: old.actionKind,
                queuedCount: old.queuedCount,
                activeTier: old.activeTier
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
            queue: .main
        ) { [weak self] _ in
            MainActor.assumeIsolated {
                guard let self else { return }
                final class BackgroundTaskBox: @unchecked Sendable {
                    var id: UIBackgroundTaskIdentifier = .invalid
                }
                let box = BackgroundTaskBox()
                box.id = UIApplication.shared.beginBackgroundTask(withName: "MultigravityCacheFlush") {
                    MainActor.assumeIsolated {
                        if box.id != .invalid {
                            UIApplication.shared.endBackgroundTask(box.id)
                            box.id = .invalid
                        }
                    }
                }
                self.flushPendingSessionWrites {
                    DispatchQueue.main.async {
                        MainActor.assumeIsolated {
                            if box.id != .invalid {
                                UIApplication.shared.endBackgroundTask(box.id)
                                box.id = .invalid
                            }
                        }
                    }
                }
            }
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
        memTokenHistory = nil
        lock.unlock()
    }
    
    public func saveTokenHistory(_ history: TokenHistoryResponse) {
        lock.lock()
        memTokenHistory = history
        let fileURL = directory(forNamespace: storageNamespace).appendingPathComponent("token_history.json")
        lock.unlock()

        ioQueue.async { [weak self] in
            guard let self, let data = try? Self.deterministicEncoder.encode(history) else { return }
            self.writeDataIfChangedOnIOQueue(data, to: fileURL)
        }
    }

    public func loadTokenHistory() -> TokenHistoryResponse? {
        lock.lock()
        if let mem = memTokenHistory {
            lock.unlock()
            return mem
        }
        let targetNS = storageNamespace
        let fileURL = directory(forNamespace: targetNS).appendingPathComponent("token_history.json")
        lock.unlock()

        guard let data = try? Data(contentsOf: fileURL),
              let decoded = try? Self.decoder.decode(TokenHistoryResponse.self, from: data) else {
            return nil
        }
        lock.lock()
        if storageNamespace == targetNS {
            memTokenHistory = decoded
        }
        lock.unlock()
        return decoded
    }

    // MARK: - MCP & Skills Cache
    
    public func saveMcpServers(_ items: [McpServerState]) {
        lock.lock()
        memMcpServers = items
        let fileURL = directory(forNamespace: storageNamespace).appendingPathComponent("mcp_servers.json")
        lock.unlock()

        ioQueue.async { [weak self] in
            guard let self, let data = try? Self.deterministicEncoder.encode(items) else { return }
            self.writeDataIfChangedOnIOQueue(data, to: fileURL)
        }
    }
    
    public func loadMcpServers() -> [McpServerState] {
        lock.lock()
        if let mem = memMcpServers, !mem.isEmpty {
            lock.unlock()
            return mem
        }
        let targetNS = storageNamespace
        let fileURL = directory(forNamespace: targetNS).appendingPathComponent("mcp_servers.json")
        lock.unlock()
        
        guard let data = try? Data(contentsOf: fileURL),
              let items = try? Self.decoder.decode([McpServerState].self, from: data),
              !items.isEmpty else {
            return []
        }
        lock.lock()
        if storageNamespace == targetNS {
            memMcpServers = items
        }
        lock.unlock()
        return items
    }
    
    public func saveSkills(_ items: [SkillInfo]) {
        lock.lock()
        memSkills = items
        let fileURL = directory(forNamespace: storageNamespace).appendingPathComponent("skills.json")
        lock.unlock()

        ioQueue.async { [weak self] in
            guard let self, let data = try? Self.deterministicEncoder.encode(items) else { return }
            self.writeDataIfChangedOnIOQueue(data, to: fileURL)
        }
    }
    
    public func loadSkills() -> [SkillInfo] {
        lock.lock()
        if let mem = memSkills, !mem.isEmpty {
            lock.unlock()
            return mem
        }
        let targetNS = storageNamespace
        let fileURL = directory(forNamespace: targetNS).appendingPathComponent("skills.json")
        lock.unlock()
        
        guard let data = try? Data(contentsOf: fileURL),
              let items = try? Self.decoder.decode([SkillInfo].self, from: data),
              !items.isEmpty else {
            return []
        }
        lock.lock()
        if storageNamespace == targetNS {
            memSkills = items
        }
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
        let deletedIDs = deletedConversationIDsSnapshot()
        let snapshot = items.filter { !$0.isSubagent && !$0.isDraft && !$0.isArchived && !deletedIDs.contains($0.id) }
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
        let fileURL = directory(forNamespace: storageNamespace).appendingPathComponent("conversations.json")
        pendingConversationsWrite = (items: protected, fileURL: fileURL)
        pendingSaveConversationsWorkItem?.cancel()
        let workItem = DispatchWorkItem { [weak self] in
            guard let self else { return }
            self.lock.lock()
            let pending = self.pendingConversationsWrite
            self.pendingConversationsWrite = nil
            self.pendingSaveConversationsWorkItem = nil
            self.lock.unlock()
            guard let pending else { return }
            self.writeConversationsSnapshotOnIOQueue(pending.items, to: pending.fileURL)
        }
        pendingSaveConversationsWorkItem = workItem
        lock.unlock()

        // Coalesce bursty delta/poll updates into a single deduplicated background disk write.
        ioQueue.asyncAfter(deadline: .now() + Self.conversationsWriteInterval, execute: workItem)
    }

    private func writeConversationsSnapshotOnIOQueue(_ items: [ConversationItem], to fileURL: URL) {
        let healed = items.map { item -> ConversationItem in
            let t = item.title.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines)
            if t.isEmpty || t == "未命名会话" {
                return self.healConversationTitleIfNeeded(item)
            }
            return item
        }
        lock.lock()
        let currentURL = directory(forNamespace: storageNamespace).appendingPathComponent("conversations.json")
        if currentURL.standardizedFileURL == fileURL.standardizedFileURL,
           memConversations?.count == healed.count {
            memConversations = healed
        }
        lock.unlock()
        guard let data = try? Self.deterministicEncoder.encode(healed) else { return }
        writeDataIfChangedOnIOQueue(data, to: fileURL)
    }
    
    public func loadConversations() -> [ConversationItem] {
        let deletedIDs = deletedConversationIDsSnapshot()
        lock.lock()
        if let mem = memConversations {
            let filtered = mem.filter { !$0.isSubagent && !$0.isDraft && !deletedIDs.contains($0.id) }.map { healConversationTitleIfNeeded($0) }
            memConversations = filtered
            lock.unlock()
            return filtered
        }
        let targetNS = storageNamespace
        let fileURL = directory(forNamespace: targetNS).appendingPathComponent("conversations.json")
        lock.unlock()
        
        guard let data = try? Data(contentsOf: fileURL),
              let items = try? Self.decoder.decode([ConversationItem].self, from: data) else {
            return []
        }
        
        var hasChanges = false
        let filtered = items.filter { !$0.isSubagent && !$0.isDraft && !deletedIDs.contains($0.id) }.map { item -> ConversationItem in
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
        if storageNamespace == targetNS {
            memConversations = filtered
        }
        lock.unlock()
        
        // If legacy subagents/drafts were pruned or titles were healed, rewrite clean data to disk asynchronously
        if hasChanges {
            let snapshotFiltered = filtered
            ioQueue.async { [weak self] in
                guard let self, let cleanData = try? Self.deterministicEncoder.encode(snapshotFiltered) else { return }
                self.writeDataIfChangedOnIOQueue(cleanData, to: fileURL)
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
    
    public nonisolated func updateConversationTitle(cascadeId: String, newTitle: String) {
        let trimmed = newTitle.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, trimmed != "未命名会话" else { return }
        lock.lock()
        if var items = memConversations {
            if let idx = items.firstIndex(where: { $0.id == cascadeId }) {
                let old = items[idx]
                if old.title != trimmed {
                    items[idx] = old.withTitle(trimmed)
                    memConversations = items
                    pendingSaveConversationsWorkItem?.cancel()
                    pendingSaveConversationsWorkItem = nil
                    pendingConversationsWrite = nil
                    let snapshotItems = items
                    let fileURL = directory(forNamespace: storageNamespace).appendingPathComponent("conversations.json")
                    lock.unlock()
                    ioQueue.async { [weak self] in
                        guard let self, let data = try? Self.deterministicEncoder.encode(snapshotItems) else { return }
                        self.writeDataIfChangedOnIOQueue(data, to: fileURL)
                    }
                    return
                }
            }
            lock.unlock()
            return
        }
        let targetNS = storageNamespace
        let fileURL = directory(forNamespace: targetNS).appendingPathComponent("conversations.json")
        lock.unlock()

        ioQueue.async { [weak self] in
            guard let self else { return }
            self.lock.lock()
            guard self.storageNamespace == targetNS else {
                self.lock.unlock()
                return
            }
            var items: [ConversationItem]
            if let cached = self.memConversations {
                items = cached
            } else {
                self.lock.unlock()
                let loaded: [ConversationItem]
                if let data = try? Data(contentsOf: fileURL),
                   let decoded = try? Self.decoder.decode([ConversationItem].self, from: data) {
                    loaded = decoded
                } else {
                    loaded = []
                }
                self.lock.lock()
                guard self.storageNamespace == targetNS else {
                    self.lock.unlock()
                    return
                }
                if let newer = self.memConversations {
                    items = newer
                } else {
                    // Unconditionally retain decoded list in memory to avoid repeated disk decodes after memory warnings.
                    self.memConversations = loaded
                    items = loaded
                }
            }
            guard let idx = items.firstIndex(where: { $0.id == cascadeId }),
                  items[idx].title != trimmed else {
                self.lock.unlock()
                return
            }
            items[idx] = items[idx].withTitle(trimmed)
            self.memConversations = items
            self.pendingSaveConversationsWorkItem?.cancel()
            self.pendingSaveConversationsWorkItem = nil
            self.pendingConversationsWrite = nil
            let snapshotItems = items
            self.lock.unlock()
            if let data = try? Self.deterministicEncoder.encode(snapshotItems) {
                self.writeDataIfChangedOnIOQueue(data, to: fileURL)
            }
        }
    }
    
    public func updateConversationStatus(cascadeId: String, status: ConversationItem.ConversationStatus) {
        lock.lock()
        if var items = memConversations {
            if let idx = items.firstIndex(where: { $0.id == cascadeId }) {
                let old = items[idx]
                if old.status != status {
                    items[idx] = Self.conversationItem(old, withStatus: status)
                    memConversations = items
                    pendingSaveConversationsWorkItem?.cancel()
                    pendingSaveConversationsWorkItem = nil
                    pendingConversationsWrite = nil
                    let snapshotItems = items
                    let fileURL = directory(forNamespace: storageNamespace).appendingPathComponent("conversations.json")
                    lock.unlock()
                    ioQueue.async { [weak self] in
                        guard let self, let data = try? Self.deterministicEncoder.encode(snapshotItems) else { return }
                        self.writeDataIfChangedOnIOQueue(data, to: fileURL)
                    }
                    return
                }
            }
            lock.unlock()
            return
        }
        let targetNS = storageNamespace
        let fileURL = directory(forNamespace: targetNS).appendingPathComponent("conversations.json")
        lock.unlock()

        ioQueue.async { [weak self] in
            guard let self else { return }
            self.lock.lock()
            guard self.storageNamespace == targetNS else {
                self.lock.unlock()
                return
            }
            var items: [ConversationItem]
            if let cached = self.memConversations {
                items = cached
            } else {
                self.lock.unlock()
                let loaded: [ConversationItem]
                if let data = try? Data(contentsOf: fileURL),
                   let decoded = try? Self.decoder.decode([ConversationItem].self, from: data) {
                    loaded = decoded
                } else {
                    loaded = []
                }
                self.lock.lock()
                guard self.storageNamespace == targetNS else {
                    self.lock.unlock()
                    return
                }
                if let newer = self.memConversations {
                    items = newer
                } else {
                    // Unconditionally retain decoded list in memory to avoid repeated disk decodes after memory warnings.
                    self.memConversations = loaded
                    items = loaded
                }
            }
            guard let idx = items.firstIndex(where: { $0.id == cascadeId }),
                  items[idx].status != status else {
                self.lock.unlock()
                return
            }
            items[idx] = Self.conversationItem(items[idx], withStatus: status)
            self.memConversations = items
            self.pendingSaveConversationsWorkItem?.cancel()
            self.pendingSaveConversationsWorkItem = nil
            self.pendingConversationsWrite = nil
            let snapshotItems = items
            self.lock.unlock()
            if let data = try? Self.deterministicEncoder.encode(snapshotItems) {
                self.writeDataIfChangedOnIOQueue(data, to: fileURL)
            }
        }
    }

    private nonisolated static func conversationItem(
        _ old: ConversationItem,
        withStatus status: ConversationItem.ConversationStatus
    ) -> ConversationItem {
        ConversationItem(
            id: old.id,
            title: old.title,
            status: status,
            stepCount: old.stepCount,
            workspaceName: old.workspaceName,
            projectID: old.projectID,
            workspaceURI: old.workspaceURI,
            isScheduledTask: old.isScheduledTask,
            isCloud: old.isCloud,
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
        pendingSaveConversationsWorkItem?.cancel()
        pendingSaveConversationsWorkItem = nil
        pendingConversationsWrite = nil
        let snapshotItems = items
        let fileURL = directory(forNamespace: storageNamespace).appendingPathComponent("conversations.json")
        lock.unlock()
        
        ioQueue.async { [weak self] in
            guard let self, let data = try? Self.deterministicEncoder.encode(snapshotItems) else { return }
            self.writeDataIfChangedOnIOQueue(data, to: fileURL)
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
        pendingSessionWriteWorkItems.removeValue(forKey: cascadeId)?.workItem.cancel()
        pendingSessionWrites.removeValue(forKey: cascadeId)
        pendingSaveConversationsWorkItem?.cancel()
        pendingSaveConversationsWorkItem = nil
        pendingConversationsWrite = nil
        memLastViewDates[cascadeId] = .missing
        UserDefaults.standard.removeObject(forKey: defaultsKey("ag_last_view_\(cascadeId)"))
        clearDraft(key: cascadeId)
        
        let currentDir = directory(forNamespace: storageNamespace)
        let convFileURL = currentDir.appendingPathComponent("conversations.json")
        let sessionFileURL: URL? = Self.isValidCascadeId(cascadeId)
            ? currentDir.appendingPathComponent("sessions/\(cascadeId).json")
            : nil
        if let sessionFileURL {
            let key = sessionFileURL.standardizedFileURL.path
            lastWrittenFileDigests.removeValue(forKey: key)
            lastPersistedSessionSavedAt.removeValue(forKey: key)
        }
        let snapshotItems = items
        
        ioQueue.async { [weak self] in
            if let self, let data = try? Self.deterministicEncoder.encode(snapshotItems) {
                self.writeDataIfChangedOnIOQueue(data, to: convFileURL)
            }
            if let sessionFileURL {
                try? FileManager.default.removeItem(at: sessionFileURL)
            }
        }
    }
    
    // MARK: - Chat Session Cache
    
    public nonisolated func saveSession(_ session: CachedChatSession) {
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
        let isStreaming = Self.isStreamingSessionStatus(session.status)
        lock.lock()
        pendingSessionWrites[cascadeId] = session
        let targetDir = directory(forNamespace: storageNamespace)
        let existing = pendingSessionWriteWorkItems[cascadeId]
        let shouldSchedule: Bool
        if let existing {
            if existing.isStreamingDelay && !isStreaming {
                // Session just finished/became idle: cancel the slower 15s streaming timer
                // and reschedule on the faster 3s idle cadence so completed turns persist promptly.
                existing.workItem.cancel()
                pendingSessionWriteWorkItems.removeValue(forKey: cascadeId)
                shouldSchedule = true
            } else {
                shouldSchedule = false
            }
        } else {
            shouldSchedule = true
        }
        var scheduledWorkItem: DispatchWorkItem?
        let delay = isStreaming ? Self.streamingSessionWriteInterval : Self.idleSessionWriteInterval
        if shouldSchedule {
            let workItem = DispatchWorkItem { [weak self] in
                self?.writePendingSession(cascadeId, targetDir: targetDir)
            }
            pendingSessionWriteWorkItems[cascadeId] = (workItem: workItem, isStreamingDelay: isStreaming)
            scheduledWorkItem = workItem
        }
        lock.unlock()
        if let scheduledWorkItem {
            ioQueue.asyncAfter(deadline: .now() + delay, execute: scheduledWorkItem)
        }
    }

    /// Keep full loaded conversation history on disk (up to configurable retention days & 1 GB cap)
    /// so jumping to previous turns hits local cache with 0 network latency; only strip huge inline
    /// base64 blobs when remote image URLs are already available.
    private nonisolated static let maxDiskCachedMessages = 10_000

    /// Returns a disk-safe copy preserving full loaded history (no 40-message truncation) while
    /// keeping `turnOutline` and `historyEpoch` intact for incremental tail catch-up on reopen.
    private nonisolated static func trimmedForDiskPersistence(_ session: CachedChatSession) -> CachedChatSession {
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
            subagents: session.subagents,
            contextMeter: session.contextMeter,
            activeFocus: session.activeFocus,
            activeFocusStartedAt: session.activeFocusStartedAt,
            activePlan: session.activePlan,
            swarmBrief: session.swarmBrief,
            hasGitChanges: session.hasGitChanges,
            hasUncommittedFiles: session.hasUncommittedFiles,
            gitChipLabel: session.gitChipLabel,
            hasSessionChanges: session.hasSessionChanges,
            workspaceName: session.workspaceName,
            branchOrigin: session.branchOrigin,
            sideQuestions: session.sideQuestions,
            historyEpoch: session.historyEpoch,
            savedAt: session.savedAt
        )
    }

    private nonisolated func rollingRetentionSeconds() -> TimeInterval {
        let days = UserDefaults.standard.integer(forKey: "antigravity.cache_retention_days")
        let effectiveDays = (days >= 1 && days <= 30) ? days : 2
        return TimeInterval(effectiveDays) * 86400.0
    }

    private nonisolated func rollingTotalBudgetBytes() -> Int64 {
        let mb = UserDefaults.standard.integer(forKey: "antigravity.media_cache_max_mb")
        let effectiveMB = (mb >= 100 && mb <= 4096) ? mb : 1024
        return Int64(effectiveMB) * 1024 * 1024
    }

    /// Runs on `ioQueue`: encodes and writes the latest pending snapshot of one session.
    private nonisolated func writePendingSession(_ cascadeId: String, targetDir: URL? = nil) {
        lock.lock()
        let session = pendingSessionWrites.removeValue(forKey: cascadeId)
        pendingSessionWriteWorkItems.removeValue(forKey: cascadeId)
        let resolvedDir = targetDir ?? directory(forNamespace: storageNamespace)
        lock.unlock()
        guard Self.isValidCascadeId(cascadeId),
              let session else { return }
        writeSessionSnapshotOnIOQueue(cascadeId: cascadeId, session: session, targetDir: resolvedDir)
    }

    /// Runs on `ioQueue`: skips identical session rewrites via SHA-256 deduplication (with stabilized `savedAt`)
    /// and rate-limits directory pruning to avoid excessive disk I/O.
    private nonisolated func writeSessionSnapshotOnIOQueue(cascadeId: String, session: CachedChatSession, targetDir: URL) {
        guard Self.isValidCascadeId(cascadeId) else { return }
        let fileURL = targetDir.appendingPathComponent("sessions/\(cascadeId).json")
        let fileKey = fileURL.standardizedFileURL.path
        lock.lock()
        let canonicalSavedAt = lastPersistedSessionSavedAt[fileKey] ?? session.savedAt
        lock.unlock()
        let diskSession = Self.trimmedForDiskPersistence(session).withSavedAt(canonicalSavedAt)
        guard let data = try? Self.deterministicEncoder.encode(diskSession) else { return }
        let didWrite = writeDataIfChangedOnIOQueue(data, to: fileURL)
        guard didWrite else { return }

        lock.lock()
        lastPersistedSessionSavedAt[fileKey] = canonicalSavedAt
        let now = Date()
        let shouldPrune = now.timeIntervalSince(lastSessionPruneAt) >= Self.sessionPruneMinInterval
        if shouldPrune {
            lastSessionPruneAt = now
        }
        lock.unlock()

        if shouldPrune {
            pruneSessionFiles(in: targetDir, maxCount: Self.maxDiskSessions)
        }
    }

    private nonisolated func pruneSessionFiles(in targetDir: URL? = nil, maxCount: Int = 200) {
        let baseDir = targetDir ?? cacheDir
        let sessionsDir = baseDir.appendingPathComponent("sessions", isDirectory: true)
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
        var totalBytes: Int64 = 0
        var removedKeys: [String] = []
        for u in jsonFiles {
            let rv = try? u.resourceValues(forKeys: [.contentModificationDateKey, .fileSizeKey])
            let d = rv?.contentModificationDate ?? .distantPast
            let sz = Int64(rv?.fileSize ?? 0)
            if d < cutoff {
                try? fm.removeItem(at: u)
                removedKeys.append(u.standardizedFileURL.path)
            } else {
                alive.append((u, d, sz))
                totalBytes += sz
            }
        }
        if alive.count > maxCount || totalBytes > Self.maxSessionDiskBytes {
            let sorted = alive.sorted { $0.date < $1.date }
            var remainingCount = alive.count
            for stale in sorted {
                guard remainingCount > maxCount || totalBytes > Self.maxSessionDiskBytes else { break }
                try? fm.removeItem(at: stale.url)
                removedKeys.append(stale.url.standardizedFileURL.path)
                remainingCount -= 1
                totalBytes -= stale.size
            }
        }
        if !removedKeys.isEmpty {
            lock.lock()
            for key in removedKeys {
                lastWrittenFileDigests.removeValue(forKey: key)
                lastPersistedSessionSavedAt.removeValue(forKey: key)
            }
            lock.unlock()
        }
    }

    // MARK: - Persistent Media Cache (1x Physical Dedupe via Alias Map, default 2d / 1GB rolling LRU)

    public nonisolated var mediaCacheDirectory: URL {
        let dir = cacheDir.appendingPathComponent("media_cache", isDirectory: true)
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        return dir
    }

    private nonisolated func loadMediaAliasesLocked(in dir: URL) -> [String: String] {
        if let cached = memMediaAliases {
            return cached
        }
        let aliasFile = dir.appendingPathComponent(Self.mediaAliasesFilename)
        if let data = try? Data(contentsOf: aliasFile),
           let decoded = try? Self.decoder.decode([String: String].self, from: data) {
            memMediaAliases = decoded
            return decoded
        }
        memMediaAliases = [:]
        return [:]
    }

    private nonisolated func persistMediaAliasesLocked(_ aliases: [String: String], in dir: URL) {
        memMediaAliases = aliases
        guard let data = try? Self.encoder.encode(aliases) else { return }
        let aliasFile = dir.appendingPathComponent(Self.mediaAliasesFilename)
        ioQueue.async {
            try? data.write(to: aliasFile, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        }
    }

    private nonisolated static func stableMediaHash(_ key: String) -> String {
        var hash: UInt64 = 14695981039346656037
        for b in key.utf8 {
            hash ^= UInt64(b)
            hash = hash &* 1099511628211
        }
        return String(format: "%016llx", hash)
    }

    private nonisolated func loadMediaStemIndexLocked(in dir: URL) -> [String: String] {
        if let cached = memMediaStemIndex {
            return cached
        }
        var index: [String: String] = [:]
        if let urls = try? FileManager.default.contentsOfDirectory(
            at: dir,
            includingPropertiesForKeys: nil,
            options: [.skipsHiddenFiles]
        ) {
            index.reserveCapacity(urls.count)
            for url in urls {
                let name = url.lastPathComponent
                guard name != Self.mediaAliasesFilename else { continue }
                let stem = url.deletingPathExtension().lastPathComponent
                if !stem.isEmpty {
                    index[stem] = name
                }
            }
        }
        memMediaStemIndex = index
        return index
    }

    private nonisolated func scheduleRollingCachePruneIfNeeded() {
        let now = Date()
        lock.lock()
        guard now.timeIntervalSince(lastRollingCachePruneAt) >= Self.rollingCachePruneMinInterval else {
            lock.unlock()
            return
        }
        lastRollingCachePruneAt = now
        lock.unlock()
        ioQueue.async { [weak self] in
            self?.pruneRollingCaches()
        }
    }

    private nonisolated func validateCachedMediaURL(_ fileURL: URL) -> URL? {
        let fm = FileManager.default
        guard fm.fileExists(atPath: fileURL.path) else { return nil }
        let now = Date()
        let cutoff = now.addingTimeInterval(-rollingRetentionSeconds())
        let mdate = try? fileURL.resourceValues(forKeys: [.contentModificationDateKey]).contentModificationDate
        if let mdate, mdate < cutoff {
            try? fm.removeItem(at: fileURL)
            let stem = fileURL.deletingPathExtension().lastPathComponent
            let stdPath = fileURL.standardizedFileURL.path
            lock.lock()
            if memMediaStemIndex?[stem] == fileURL.lastPathComponent {
                memMediaStemIndex?.removeValue(forKey: stem)
            }
            lastMediaMtimeTouchByPath.removeValue(forKey: stdPath)
            lock.unlock()
            return nil
        }
        let stdPath = fileURL.standardizedFileURL.path
        let shouldTouch: Bool = {
            if let mdate, now.timeIntervalSince(mdate) < Self.mediaMtimeTouchMinInterval {
                return false
            }
            lock.lock()
            defer { lock.unlock() }
            if let lastTouch = lastMediaMtimeTouchByPath[stdPath],
               now.timeIntervalSince(lastTouch) < Self.mediaMtimeTouchMinInterval {
                return false
            }
            lastMediaMtimeTouchByPath[stdPath] = now
            return true
        }()
        if shouldTouch {
            try? fm.setAttributes([.modificationDate: now], ofItemAtPath: fileURL.path)
        }
        return fileURL
    }

    public nonisolated func cachedMediaFileURL(forKey key: String, preferredExtension: String = "bin") -> URL? {
        let trimmed = key.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return nil }
        let stem = Self.stableMediaHash(trimmed)
        let dir = mediaCacheDirectory
        // 1. O(1) alias map lookup (deduped multi-key assets point to 1 canonical physical file)
        lock.lock()
        let aliases = loadMediaAliasesLocked(in: dir)
        let aliasedFilename = aliases[stem]
        let indexedFilename = loadMediaStemIndexLocked(in: dir)[stem]
        lock.unlock()
        if let filename = aliasedFilename, !filename.isEmpty, filename != Self.mediaAliasesFilename {
            let candidate = dir.appendingPathComponent(filename)
            if let valid = validateCachedMediaURL(candidate) {
                return valid
            }
        }
        // 2. Direct canonical file lookup
        let ext = preferredExtension.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let directFilename = ext.isEmpty ? stem : "\(stem).\(ext)"
        let direct = dir.appendingPathComponent(directFilename)
        if let valid = validateCachedMediaURL(direct) {
            lock.lock()
            memMediaStemIndex?[stem] = directFilename
            lock.unlock()
            return valid
        }
        // 3. O(1) in-memory stem index lookup for legacy files saved with a different extension
        if let filename = indexedFilename, filename != directFilename {
            let candidate = dir.appendingPathComponent(filename)
            if let valid = validateCachedMediaURL(candidate) {
                return valid
            }
            lock.lock()
            if memMediaStemIndex?[stem] == filename {
                memMediaStemIndex?.removeValue(forKey: stem)
            }
            lock.unlock()
        }
        return nil
    }

    @discardableResult
    public nonisolated func storeMediaFile(from sourceURL: URL, forKeys keys: [String], preferredExtension: String) -> URL? {
        let fm = FileManager.default
        guard fm.fileExists(atPath: sourceURL.path) else { return nil }
        let cleanedKeys = keys
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }
        guard let canonicalKey = cleanedKeys.first else { return nil }
        let ext = preferredExtension.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let dir = mediaCacheDirectory
        let canonicalStem = Self.stableMediaHash(canonicalKey)
        let canonicalFilename = ext.isEmpty ? canonicalStem : "\(canonicalStem).\(ext)"
        let dest = dir.appendingPathComponent(canonicalFilename)

        // Write ONE physical file on disk; map all keys to this single canonical file via aliases.json.
        if sourceURL.standardizedFileURL != dest.standardizedFileURL {
            let tmpDest = dir.appendingPathComponent(".\(canonicalFilename).\(UUID().uuidString).tmp")
            do {
                try fm.copyItem(at: sourceURL, to: tmpDest)
                try? fm.setAttributes(
                    [.protectionKey: FileProtectionType.completeUntilFirstUserAuthentication],
                    ofItemAtPath: tmpDest.path
                )
                if fm.fileExists(atPath: dest.path) {
                    _ = try? fm.replaceItemAt(dest, withItemAt: tmpDest)
                } else {
                    try fm.moveItem(at: tmpDest, to: dest)
                }
            } catch {
                try? fm.removeItem(at: tmpDest)
                return nil
            }
        }

        lock.lock()
        var aliases = loadMediaAliasesLocked(in: dir)
        for key in cleanedKeys {
            aliases[Self.stableMediaHash(key)] = canonicalFilename
        }
        persistMediaAliasesLocked(aliases, in: dir)
        memMediaStemIndex?[canonicalStem] = canonicalFilename
        lastMediaMtimeTouchByPath[dest.standardizedFileURL.path] = Date()
        lock.unlock()

        scheduleRollingCachePruneIfNeeded()
        return dest
    }

    @discardableResult
    public nonisolated func storeMediaData(_ data: Data, forKeys keys: [String], preferredExtension: String) -> URL? {
        guard !data.isEmpty else { return nil }
        let cleanedKeys = keys
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }
        guard let canonicalKey = cleanedKeys.first else { return nil }
        let ext = preferredExtension.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let dir = mediaCacheDirectory
        let canonicalStem = Self.stableMediaHash(canonicalKey)
        let canonicalFilename = ext.isEmpty ? canonicalStem : "\(canonicalStem).\(ext)"
        let dest = dir.appendingPathComponent(canonicalFilename)

        // Write ONE physical copy atomically and register all alias keys.
        do {
            try data.write(to: dest, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        } catch {
            return nil
        }

        lock.lock()
        var aliases = loadMediaAliasesLocked(in: dir)
        for key in cleanedKeys {
            aliases[Self.stableMediaHash(key)] = canonicalFilename
        }
        persistMediaAliasesLocked(aliases, in: dir)
        memMediaStemIndex?[canonicalStem] = canonicalFilename
        lastMediaMtimeTouchByPath[dest.standardizedFileURL.path] = Date()
        lock.unlock()

        scheduleRollingCachePruneIfNeeded()
        return dest
    }

    public nonisolated func pruneRollingCaches() {
        lock.lock()
        lastRollingCachePruneAt = Date()
        lock.unlock()
        pruneSessionFiles(maxCount: Self.maxDiskSessions)
        Task { @MainActor in
            DocumentCacheManager.shared.pruneDiskCache()
        }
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
        for u in urls where u.lastPathComponent != Self.mediaAliasesFilename {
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
        var survivingNames = Set(alive.map { $0.url.lastPathComponent })
        if totalBytes > budget {
            let sorted = alive.sorted { $0.date < $1.date }
            for item in sorted {
                guard totalBytes > budget else { break }
                try? fm.removeItem(at: item.url)
                survivingNames.remove(item.url.lastPathComponent)
                totalBytes -= item.size
            }
        }
        // Clean dangling alias entries and refresh in-memory stem index to surviving files
        var rebuiltIndex: [String: String] = [:]
        rebuiltIndex.reserveCapacity(survivingNames.count)
        var survivingPaths = Set<String>()
        survivingPaths.reserveCapacity(survivingNames.count)
        for name in survivingNames {
            let u = dir.appendingPathComponent(name)
            let stem = u.deletingPathExtension().lastPathComponent
            if !stem.isEmpty {
                rebuiltIndex[stem] = name
            }
            survivingPaths.insert(u.standardizedFileURL.path)
        }
        lock.lock()
        memMediaStemIndex = rebuiltIndex
        lastMediaMtimeTouchByPath = lastMediaMtimeTouchByPath.filter { survivingPaths.contains($0.key) }
        var aliases = loadMediaAliasesLocked(in: dir)
        let beforeCount = aliases.count
        aliases = aliases.filter { survivingNames.contains($0.value) }
        if aliases.count != beforeCount {
            persistMediaAliasesLocked(aliases, in: dir)
        }
        lock.unlock()
    }

    public nonisolated func totalLocalCacheBytes() -> Int64 {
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

    /// Writes every pending session and pending conversation-list snapshot now
    /// (e.g. when the app moves to the background or switches gateway storage namespace).
    public func flushPendingSessionWrites(completion: (@Sendable () -> Void)? = nil) {
        lock.lock()
        let sessionsToFlush = pendingSessionWrites
        pendingSessionWrites.removeAll()
        for entry in pendingSessionWriteWorkItems.values {
            entry.workItem.cancel()
        }
        pendingSessionWriteWorkItems.removeAll()
        let targetDir = directory(forNamespace: storageNamespace)

        let conversationsToFlush = pendingConversationsWrite
        pendingConversationsWrite = nil
        pendingSaveConversationsWorkItem?.cancel()
        pendingSaveConversationsWorkItem = nil
        lock.unlock()

        guard !sessionsToFlush.isEmpty || conversationsToFlush != nil else {
            completion?()
            return
        }
        ioQueue.async { [weak self] in
            if let self {
                if let conversationsToFlush {
                    self.writeConversationsSnapshotOnIOQueue(conversationsToFlush.items, to: conversationsToFlush.fileURL)
                }
                for (id, session) in sessionsToFlush {
                    self.writeSessionSnapshotOnIOQueue(cascadeId: id, session: session, targetDir: targetDir)
                }
            }
            completion?()
        }
    }
    
    public nonisolated func loadMemoryCachedSession(for cascadeId: String) -> CachedChatSession? {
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
        lock.lock()
        let targetNS = storageNamespace
        let fileURL = directory(forNamespace: targetNS).appendingPathComponent("sessions/\(cascadeId).json")
        lock.unlock()
        
        guard let data = try? Data(contentsOf: fileURL),
              let decoded = try? Self.decoder.decode(CachedChatSession.self, from: data) else {
            return nil
        }
        let session = decoded.healingMisclassifiedTools()
        
        lock.lock()
        if storageNamespace == targetNS {
            insertMemSessionLocked(session)
            let fileKey = fileURL.standardizedFileURL.path
            if lastPersistedSessionSavedAt[fileKey] == nil {
                lastPersistedSessionSavedAt[fileKey] = session.savedAt
            }
        }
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
                let targetNS = self.storageNamespace
                let exists = self.memSessions[cid] != nil
                let fileURL = self.directory(forNamespace: targetNS).appendingPathComponent("sessions/\(cid).json")
                self.lock.unlock()
                if exists { continue }
                
                if let data = try? Data(contentsOf: fileURL),
                   let decoded = try? Self.decoder.decode(CachedChatSession.self, from: data) {
                    let session = decoded.healingMisclassifiedTools()
                    self.lock.lock()
                    if self.storageNamespace == targetNS {
                        self.insertMemSessionLocked(session)
                    }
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
        let cleaned = key
            .replacingOccurrences(of: "/", with: "_")
            .replacingOccurrences(of: "\\", with: "_")
            .replacingOccurrences(of: ":", with: "_")
            .replacingOccurrences(of: "\0", with: "")
            .replacingOccurrences(of: "\r", with: "_")
            .replacingOccurrences(of: "\n", with: "_")
            .trimmingCharacters(in: .whitespacesAndNewlines)
        if cleaned.isEmpty || cleaned == "." || cleaned == ".." || cleaned.contains("..") || cleaned.hasPrefix(".") {
            return "draft_\(Self.stableMediaHash(key))"
        }
        return cleaned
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
                    try? data.write(to: file, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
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
            try? data.write(to: fileURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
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
        
        var snapshotConvs: [ConversationItem]? = nil
        var convFileURL: URL? = nil
        if var convs = memConversations {
            let countBefore = convs.count
            convs.removeAll(where: { $0.id == id })
            if convs.count != countBefore {
                memConversations = convs
                snapshotConvs = convs
                convFileURL = directory(forNamespace: storageNamespace).appendingPathComponent("conversations.json")
            }
        }
        lock.unlock()
        
        if let convs = snapshotConvs, let fileURL = convFileURL {
            ioQueue.async { [weak self] in
                guard let self, let data = try? Self.deterministicEncoder.encode(convs) else { return }
                self.writeDataIfChangedOnIOQueue(data, to: fileURL)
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
