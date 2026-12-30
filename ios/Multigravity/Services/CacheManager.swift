import Foundation
import CryptoKit
import os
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
    
    nonisolated let baseCacheDir: URL
    nonisolated let lock = NSRecursiveLock()
    nonisolated let ioQueue = DispatchQueue(label: "com.antigravity.mobile.cache.io", qos: .utility)
    nonisolated static let decoder = JSONDecoder()
    nonisolated static let encoder = JSONEncoder()
    nonisolated static let deterministicEncoder: JSONEncoder = {
        let enc = JSONEncoder()
        enc.outputFormatting = [.sortedKeys]
        return enc
    }()

    nonisolated(unsafe) var storageNamespace: String = ""

    nonisolated func directory(forNamespace ns: String) -> URL {
        if ns.isEmpty {
            return baseCacheDir
        }
        return baseCacheDir.appendingPathComponent("profiles", isDirectory: true).appendingPathComponent(ns, isDirectory: true)
    }

    nonisolated var cacheDir: URL {
        lock.lock()
        let ns = storageNamespace
        lock.unlock()
        return directory(forNamespace: ns)
    }

    func defaultsKey(_ suffix: String) -> String {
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
        recentlySavedMediaUntil.removeAll()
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
            recentlySavedMediaUntil.removeAll()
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
    
    nonisolated(unsafe) var memConversations: [ConversationItem]?
    var memMcpServers: [McpServerState]?
    var memSkills: [SkillInfo]?
    var memTokenHistory: TokenHistoryResponse?
    nonisolated(unsafe) var memSessions: [String: CachedChatSession] = [:]
    nonisolated(unsafe) var memSessionOrder: [String] = []
    nonisolated(unsafe) var memSessionTitles: [String: String] = [:]
    nonisolated static let maxMemSessions = 15
    nonisolated static let maxDiskSessions = 100
    nonisolated static let safeCascadeIDRegex = try! NSRegularExpression(
        pattern: #"^(?:local_draft_|draft_)?[A-Za-z0-9][A-Za-z0-9_-]{0,127}$"#
    )

    public nonisolated static func isValidCascadeId(_ raw: String) -> Bool {
        guard !raw.isEmpty, raw.utf8.count <= 145 else { return false }
        let range = NSRange(raw.startIndex..<raw.endIndex, in: raw)
        return safeCascadeIDRegex.firstMatch(in: raw, options: [], range: range) != nil
    }

    nonisolated func insertMemSessionLocked(_ session: CachedChatSession) {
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

    nonisolated static func deriveTitle(from session: CachedChatSession) -> String? {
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
    nonisolated(unsafe) var pendingSessionWrites: [String: CachedChatSession] = [:]
    nonisolated(unsafe) var pendingSessionWriteWorkItems: [String: (workItem: DispatchWorkItem, isStreamingDelay: Bool)] = [:]
    nonisolated static let idleSessionWriteInterval: TimeInterval = 3.0
    nonisolated static let streamingSessionWriteInterval: TimeInterval = 15.0
    nonisolated static let conversationsWriteInterval: TimeInterval = 3.0
    nonisolated static let sessionPruneMinInterval: TimeInterval = 60.0
    nonisolated(unsafe) var lastWrittenFileDigests: [String: Data] = [:]
    nonisolated(unsafe) var lastPersistedSessionSavedAt: [String: Date] = [:]
    nonisolated(unsafe) var lastSessionPruneAt: Date = .distantPast
    nonisolated(unsafe) var pendingConversationsWrite: (items: [ConversationItem], fileURL: URL)? = nil

    nonisolated static func isStreamingSessionStatus(_ status: String) -> Bool {
        let upper = status.uppercased()
        return upper.contains("RUNNING")
            || upper.contains("IN_PROGRESS")
            || upper.contains("GENERATING")
            || upper.contains("STREAMING")
    }

    @discardableResult
    nonisolated func writeDataIfChangedOnIOQueue(_ data: Data, to fileURL: URL) -> Bool {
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
            if lastWrittenFileDigests.count >= 512 && lastWrittenFileDigests[key] == nil {
                lastWrittenFileDigests.removeAll(keepingCapacity: true)
            }
            lastWrittenFileDigests[key] = digest
            lock.unlock()
            return true
        } catch {
            return false
        }
    }
    enum CachedDateEntry {
        case missing
        case present(Date)

        var date: Date? {
            switch self {
            case .missing: return nil
            case .present(let d): return d
            }
        }
    }

    var memLastViewDates: [String: CachedDateEntry] = [:]
    var memDrafts: [String: String] = [:]
    var knownNonEmptyDraftKeys: Set<String>? = nil
    var memDraftImages: [String: [Data]] = [:]
    var draftImagesExistingDirs: Set<String>? = nil
    nonisolated(unsafe) var pendingSaveConversationsWorkItem: DispatchWorkItem? = nil
    var memLocalDraftSessions: [String: LocalDraftSession]?
    var memTouchDates: [String: CachedDateEntry] = [:]
    var memDraftDates: [String: CachedDateEntry] = [:]
    var memDeletedConversations: [String: Date] = [:]
    var hasLoadedDeletedConversations: Bool = false
    nonisolated(unsafe) var _deletedTombstonesRevision: UInt64 = 0
    let deletedTombstoneTTL: TimeInterval = 600.0 // 10 minutes
    var memPinnedConversations: Set<String>?
    nonisolated(unsafe) var memMediaAliases: [String: String]?
    nonisolated(unsafe) var memMediaStemIndex: [String: String]?
    nonisolated(unsafe) var lastMediaMtimeTouchByPath: [String: Date] = [:]
    nonisolated(unsafe) var recentlySavedMediaUntil: [String: Date] = [:]
    nonisolated(unsafe) var lastRollingCachePruneAt: Date = .distantPast
    nonisolated static let mediaAliasesFilename = "aliases.json"
    nonisolated static let mediaMtimeTouchMinInterval: TimeInterval = 3600.0
    nonisolated static let rollingCachePruneMinInterval: TimeInterval = 60.0
    nonisolated static let recentMediaSaveGraceSeconds: TimeInterval = 300.0
    nonisolated static let maxSessionDiskBytes: Int64 = 128 * 1024 * 1024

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
                    forkStepIndex: old.forkStepIndex,
                    repoName: old.repoName,
                    environmentKind: old.environmentKind,
                    environmentName: old.environmentName,
                    remoteControlHost: old.remoteControlHost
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
                    forkStepIndex: old.forkStepIndex,
                    repoName: old.repoName,
                    environmentKind: old.environmentKind,
                    environmentName: old.environmentName,
                    remoteControlHost: old.remoteControlHost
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

    func ensureDeletedConversationsLoadedLocked() {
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
        if let items = memConversations,
           let existing = items.first(where: { $0.id == cascadeId }),
           existing.isSideQuestion {
            lock.unlock()
            return
        }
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
                activeTier: old.activeTier,
                repoName: old.repoName,
                environmentKind: old.environmentKind,
                environmentName: old.environmentName,
                remoteControlHost: old.remoteControlHost
            )
            memConversations = items
        }
        lock.unlock()
    }

    public func markConversationsAsRead(_ entries: [ConversationBatchReadPolicy.LocalReadEntry]) {
        guard !entries.isEmpty else { return }
        var idSet = Set<String>()
        idSet.reserveCapacity(entries.count)
        lock.lock()
        for entry in entries where !entry.cascadeId.isEmpty {
            let cascadeId = entry.cascadeId
            idSet.insert(cascadeId)
            let effectiveDate: Date
            if let existing = memLastViewDates[cascadeId]?.date,
               existing.timeIntervalSinceReferenceDate > entry.viewDate.timeIntervalSinceReferenceDate {
                effectiveDate = existing
            } else {
                effectiveDate = entry.viewDate
            }
            memLastViewDates[cascadeId] = .present(effectiveDate)
            UserDefaults.standard.set(effectiveDate, forKey: defaultsKey("ag_last_view_\(cascadeId)"))
        }
        if !idSet.isEmpty, var items = memConversations {
            var changed = false
            for idx in items.indices where idSet.contains(items[idx].id) && items[idx].isUnread {
                items[idx] = items[idx].withUnread(false)
                changed = true
            }
            if changed {
                memConversations = items
            }
        }
        lock.unlock()
    }

    public func markConversationsAsRead(cascadeIds: [String], at date: Date = Date()) {
        guard !cascadeIds.isEmpty else { return }
        let entries = cascadeIds.compactMap { cid -> ConversationBatchReadPolicy.LocalReadEntry? in
            cid.isEmpty ? nil : ConversationBatchReadPolicy.LocalReadEntry(cascadeId: cid, viewDate: date)
        }
        markConversationsAsRead(entries)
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
                let bgBox = OSAllocatedUnfairLock<UIBackgroundTaskIdentifier>(initialState: .invalid)
                let endLockedTask: @Sendable () -> Void = {
                    let idToEnd = bgBox.withLock { current -> UIBackgroundTaskIdentifier in
                        let prev = current
                        current = .invalid
                        return prev
                    }
                    guard idToEnd != .invalid else { return }
                    if Thread.isMainThread {
                        MainActor.assumeIsolated {
                            UIApplication.shared.endBackgroundTask(idToEnd)
                        }
                    } else {
                        DispatchQueue.main.async {
                            MainActor.assumeIsolated {
                                UIApplication.shared.endBackgroundTask(idToEnd)
                            }
                        }
                    }
                }
                let taskId = UIApplication.shared.beginBackgroundTask(withName: "MultigravityCacheFlush") {
                    endLockedTask()
                }
                bgBox.withLock { $0 = taskId }
                self.flushPendingSessionWrites {
                    endLockedTask()
                }
            }
        }
        #endif
    }
    
    public func handleMemoryWarning() {
        lock.lock()
        memSessions.removeAll()
        memSessionOrder.removeAll()
        memSessionTitles.removeAll()
        memDraftImages.removeAll()
        memLastViewDates.removeAll()
        memTouchDates.removeAll()
        memDraftDates.removeAll()
        lastWrittenFileDigests.removeAll()
        lastPersistedSessionSavedAt.removeAll()
        lastMediaMtimeTouchByPath.removeAll()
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

    private func deriveTitleFromSession(_ session: CachedChatSession) -> String? {
        if let st = session.title?.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines), !st.isEmpty && st != "未命名会话" {
            return st
        } else if let firstUserMsg = session.messages.first(where: { $0.isUser }),
                  let prompt = firstUserMsg.content.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).components(separatedBy: CharacterSet.newlines).first(where: { !$0.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).isEmpty }) {
            let trimmed = prompt.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines)
            let derived = String(trimmed.prefix(36))
            if !derived.isEmpty {
                return derived
            }
        }
        return nil
    }

    private func healConversationTitleFromSession(_ item: ConversationItem, session: CachedChatSession) -> ConversationItem {
        if let derived = deriveTitleFromSession(session) {
            return item.withTitle(derived)
        }
        return item
    }

    private func loadMemoryCachedSessionLocked(for cascadeId: String) -> CachedChatSession? {
        if let pending = pendingSessionWrites[cascadeId] {
            return pending
        }
        return memSessions[cascadeId]
    }

    private func scheduleAsyncTitleHealingOnIOQueue(cascadeIDs: [String], targetNS: String) {
        guard !cascadeIDs.isEmpty else { return }
        ioQueue.async { [weak self] in
            guard let self else { return }
            var healedTitles: [String: String] = [:]
            for id in cascadeIDs {
                self.lock.lock()
                let stillSameNS = (self.storageNamespace == targetNS)
                self.lock.unlock()
                guard stillSameNS else { return }
                guard let session = self.loadSession(for: id),
                      let derived = self.deriveTitleFromSession(session) else { continue }
                healedTitles[id] = derived
            }
            guard !healedTitles.isEmpty else { return }
            self.lock.lock()
            guard self.storageNamespace == targetNS, var current = self.memConversations else {
                self.lock.unlock()
                return
            }
            var changed = false
            for idx in current.indices {
                let t = current[idx].title.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines)
                if (t.isEmpty || t == "未命名会话"), let newTitle = healedTitles[current[idx].id] {
                    current[idx] = current[idx].withTitle(newTitle)
                    changed = true
                }
            }
            if changed {
                self.memConversations = current
                let fileURL = self.directory(forNamespace: targetNS).appendingPathComponent("conversations.json")
                self.lock.unlock()
                if let cleanData = try? Self.deterministicEncoder.encode(current) {
                    self.writeDataIfChangedOnIOQueue(cleanData, to: fileURL)
                }
            } else {
                self.lock.unlock()
            }
        }
    }
    
    public func healConversationTitleIfNeeded(_ item: ConversationItem, allowDiskRead: Bool = !Thread.isMainThread) -> ConversationItem {
        let t = item.title.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines)
        guard t.isEmpty || t == "未命名会话" else { return item }
        let session: CachedChatSession?
        if allowDiskRead {
            session = loadSession(for: item.id)
        } else {
            lock.lock()
            session = loadMemoryCachedSessionLocked(for: item.id)
            lock.unlock()
        }
        if let session {
            return healConversationTitleFromSession(item, session: session)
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

    func writeConversationsSnapshotOnIOQueue(_ items: [ConversationItem], to fileURL: URL) {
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
        let allowDiskHeal = !Thread.isMainThread
        lock.lock()
        let targetNS = storageNamespace
        if let mem = memConversations {
            var unhealedIDs: [String] = []
            let filtered = mem.filter { !$0.isSubagent && !$0.isDraft && !deletedIDs.contains($0.id) }.map { item -> ConversationItem in
                let t = item.title.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines)
                guard t.isEmpty || t == "未命名会话" else { return item }
                if let session = loadMemoryCachedSessionLocked(for: item.id) {
                    return healConversationTitleFromSession(item, session: session)
                }
                unhealedIDs.append(item.id)
                return item
            }
            memConversations = filtered
            lock.unlock()
            if !unhealedIDs.isEmpty {
                scheduleAsyncTitleHealingOnIOQueue(cascadeIDs: unhealedIDs, targetNS: targetNS)
            }
            return filtered
        }
        let fileURL = directory(forNamespace: targetNS).appendingPathComponent("conversations.json")
        lock.unlock()
        
        guard let data = try? Data(contentsOf: fileURL),
              let items = try? Self.decoder.decode([ConversationItem].self, from: data) else {
            return []
        }
        
        var hasChanges = false
        var unhealedIDs: [String] = []
        let filtered = items.filter { !$0.isSubagent && !$0.isDraft && !deletedIDs.contains($0.id) }.map { item -> ConversationItem in
            let healed = healConversationTitleIfNeeded(item, allowDiskRead: allowDiskHeal)
            if healed.title != item.title {
                hasChanges = true
            } else if !allowDiskHeal {
                let t = healed.title.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines)
                if t.isEmpty || t == "未命名会话" {
                    unhealedIDs.append(healed.id)
                }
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
        if !unhealedIDs.isEmpty {
            scheduleAsyncTitleHealingOnIOQueue(cascadeIDs: unhealedIDs, targetNS: targetNS)
        }
        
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

    nonisolated static func conversationItem(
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
            forkStepIndex: old.forkStepIndex,
            repoName: old.repoName,
            environmentKind: old.environmentKind,
            environmentName: old.environmentName,
            remoteControlHost: old.remoteControlHost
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
    
}
