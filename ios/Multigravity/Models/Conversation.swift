import Foundation

public nonisolated struct GetAllCascadeTrajectoriesResponse: Codable, Sendable {
    public let trajectorySummaries: [String: TrajectorySummary]?
    public let archivedCount: Int?

    public init(trajectorySummaries: [String: TrajectorySummary]?, archivedCount: Int? = nil) {
        self.trajectorySummaries = trajectorySummaries
        self.archivedCount = archivedCount
    }

    private enum CodingKeys: String, CodingKey {
        case trajectorySummaries
        case archivedCount
    }

    private struct DynamicCodingKey: CodingKey {
        var stringValue: String
        var intValue: Int? { nil }
        init?(stringValue: String) { self.stringValue = stringValue }
        init?(intValue: Int) { nil }
    }

    /// Fault-tolerant per-item decoding: a single malformed or schema-drifted conversation summary
    /// is skipped and logged rather than failing the entire conversation list decode.
    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        self.archivedCount = try? container.decodeIfPresent(Int.self, forKey: .archivedCount)
        guard container.contains(.trajectorySummaries) else {
            self.trajectorySummaries = nil
            return
        }
        if (try? container.decodeNil(forKey: .trajectorySummaries)) == true {
            self.trajectorySummaries = nil
            return
        }
        let nested = try container.nestedContainer(keyedBy: DynamicCodingKey.self, forKey: .trajectorySummaries)
        var parsed: [String: TrajectorySummary] = [:]
        parsed.reserveCapacity(nested.allKeys.count)
        var skippedCount = 0
        for key in nested.allKeys {
            do {
                let item = try nested.decode(TrajectorySummary.self, forKey: key)
                parsed[key.stringValue] = item
            } catch {
                skippedCount += 1
                print("[ConversationDecode] Skipped malformed summary for \(key.stringValue): \(error.localizedDescription)")
            }
        }
        if skippedCount > 0 {
            print("[ConversationDecode] Decoded \(parsed.count) summaries, skipped \(skippedCount) malformed item(s)")
        }
        self.trajectorySummaries = parsed
    }

    public func encode(to encoder: Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        try container.encodeIfPresent(trajectorySummaries, forKey: .trajectorySummaries)
        try container.encodeIfPresent(archivedCount, forKey: .archivedCount)
    }
}

public nonisolated struct ArchivedConversationsPageResponse: Codable, Sendable {
    public let trajectorySummaries: [String: TrajectorySummary]?
    public let orderedIds: [String]?
    public let total: Int
    public let offset: Int
    public let limit: Int
    public let hasMore: Bool
    public let nextOffset: Int

    private enum CodingKeys: String, CodingKey {
        case trajectorySummaries
        case orderedIds
        case total
        case offset
        case limit
        case hasMore
        case nextOffset
    }

    private struct DynamicCodingKey: CodingKey {
        var stringValue: String
        var intValue: Int? { nil }
        init?(stringValue: String) { self.stringValue = stringValue }
        init?(intValue: Int) { nil }
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        self.orderedIds = try? container.decodeIfPresent([String].self, forKey: .orderedIds)
        self.total = (try? container.decodeIfPresent(Int.self, forKey: .total)) ?? 0
        self.offset = (try? container.decodeIfPresent(Int.self, forKey: .offset)) ?? 0
        self.limit = (try? container.decodeIfPresent(Int.self, forKey: .limit)) ?? 50
        self.hasMore = (try? container.decodeIfPresent(Bool.self, forKey: .hasMore)) ?? false
        self.nextOffset = (try? container.decodeIfPresent(Int.self, forKey: .nextOffset)) ?? (self.offset + (self.orderedIds?.count ?? 0))

        guard container.contains(.trajectorySummaries),
              (try? container.decodeNil(forKey: .trajectorySummaries)) != true else {
            self.trajectorySummaries = nil
            return
        }
        let nested = try container.nestedContainer(keyedBy: DynamicCodingKey.self, forKey: .trajectorySummaries)
        var parsed: [String: TrajectorySummary] = [:]
        parsed.reserveCapacity(nested.allKeys.count)
        for key in nested.allKeys {
            if let item = try? nested.decode(TrajectorySummary.self, forKey: key) {
                parsed[key.stringValue] = item
            }
        }
        self.trajectorySummaries = parsed
    }
}

public nonisolated struct TrajectorySummary: Codable, Sendable {
    public let summary: String?
    public let stepCount: Int?
    public let createdTime: String?
    public let lastModifiedTime: String?
    public let lastUserInputTime: String?
    public let trajectoryId: String?
    public let status: String?
    public let workspaces: [WorkspaceItem]?
    public let annotations: Annotations?
    public let trajectoryMetadata: TrajectoryMetadata?
    public let needsInput: Bool?
    public let hasError: Bool?
    public let errorMessage: String?
    public let attentionDismissed: Bool?
    public let errorDismissed: Bool?
    public let interactionDismissed: Bool?
    public let proceedDismissed: Bool?
    public let latestExecutorTerminationReason: String?
    public let parentConversationId: String?
    public let nestingDepth: Int?
    public let hasRunningTasks: Bool?
    public let runningTaskCount: Int?
    public let hasRunningSubagents: Bool?
    public let hasSwarm: Bool?
    public let swarmWorkingCount: Int?
    public let swarmTotalMembers: Int?
    public let notFullyIdle: Bool?
    public let backgroundTaskCount: Int?
    public let workspaceName: String?
    public let repoName: String?
    public let environmentKind: String?
    public let environmentName: String?
    public let remoteControlHost: String?
    public let isScheduledTask: Bool?
    public let cloud: Bool?
    public let currentBranch: String?
    public let pullRequest: GitPullRequestItem?
    public let isSideQuestion: Bool?
    public let branchParentId: String?
    public let branchParentTitle: String?
    public let forkStepIndex: Int?
    public let resolvedStatus: String?
    public let actionKind: String?
    public let isWorking: Bool?
    public let isUnread: Bool?
    public let triageBucket: String?
    public let activeTier: Int?
    public let queuedCount: Int?
    public let scheduledCount: Int?
    public let scheduledNextAtMs: Int64?
    public let scheduledErrorCount: Int?
    public let scheduledErrorKind: String?
    public let scheduledErrorMessage: String?
    
    public var isSubagent: Bool {
        if isSideQuestion == true {
            return false
        }
        if let parent = parentConversationId, !parent.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            return true
        }
        if let depth = nestingDepth, depth > 0 {
            return true
        }
        if let meta = trajectoryMetadata {
            if let parent = meta.parentConversationId, !parent.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                return true
            }
            if meta.isBattleModeFork == true {
                return true
            }
            if let depth = meta.nestingDepth, depth > 0 {
                return true
            }
            if meta.hasSubagentSpec == true {
                return true
            }
        }
        return false
    }
}

public nonisolated struct WorkspaceItem: Codable, Sendable {
    public let workspaceFolderAbsoluteUri: String?
}

public nonisolated struct Annotations: Codable, Sendable {
    public let title: String?
    public let lastUserViewTime: String?
    public let markedAsUnread: Bool?
    public let archived: Bool?
    public let pinned: Bool?
    public let starred: Bool?
    public let muted: Bool?
    public let projectId: String?
}

public nonisolated struct TrajectoryMetadata: Codable, Sendable {
    public let workspaceUris: [String]?
    public let projectId: String?
    public let createdAt: String?
    public let parentConversationId: String?
    public let rootConversationId: String?
    public let nestingDepth: Int?
    public let hasSubagentSpec: Bool?
    public let isBattleModeFork: Bool?
    
    enum CodingKeys: String, CodingKey {
        case workspaceUris
        case projectId
        case createdAt
        case parentConversationId
        case rootConversationId
        case nestingDepth
        case subagentSpec
        case agentScript
        case isBattleModeFork
    }
    
    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        self.workspaceUris = try container.decodeIfPresent([String].self, forKey: .workspaceUris)
        self.projectId = try container.decodeIfPresent(String.self, forKey: .projectId)
        self.createdAt = try container.decodeIfPresent(String.self, forKey: .createdAt)
        self.parentConversationId = try container.decodeIfPresent(String.self, forKey: .parentConversationId)
        self.rootConversationId = try container.decodeIfPresent(String.self, forKey: .rootConversationId)
        self.nestingDepth = try container.decodeIfPresent(Int.self, forKey: .nestingDepth)
        self.isBattleModeFork = try container.decodeIfPresent(Bool.self, forKey: .isBattleModeFork)
        
        let hasSpec = container.contains(.subagentSpec)
        let scriptProbe = try? container.decodeIfPresent(AgentScriptSubagentProbe.self, forKey: .agentScript)
        let hasScript = (scriptProbe?.hidden == true) || (scriptProbe?.subagent == true)
        self.hasSubagentSpec = hasSpec || hasScript
    }

    private nonisolated struct AgentScriptSubagentProbe: Decodable {
        let hidden: Bool?
        let subagent: Bool?
    }
    
    public func encode(to encoder: Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        try container.encodeIfPresent(workspaceUris, forKey: .workspaceUris)
        try container.encodeIfPresent(projectId, forKey: .projectId)
        try container.encodeIfPresent(createdAt, forKey: .createdAt)
        try container.encodeIfPresent(parentConversationId, forKey: .parentConversationId)
        try container.encodeIfPresent(rootConversationId, forKey: .rootConversationId)
        try container.encodeIfPresent(nestingDepth, forKey: .nestingDepth)
        try container.encodeIfPresent(isBattleModeFork, forKey: .isBattleModeFork)
    }
    
    public init(
        workspaceUris: [String]? = nil,
        projectId: String? = nil,
        createdAt: String? = nil,
        parentConversationId: String? = nil,
        rootConversationId: String? = nil,
        nestingDepth: Int? = nil,
        hasSubagentSpec: Bool? = nil,
        isBattleModeFork: Bool? = nil
    ) {
        self.workspaceUris = workspaceUris
        self.projectId = projectId
        self.createdAt = createdAt
        self.parentConversationId = parentConversationId
        self.rootConversationId = rootConversationId
        self.nestingDepth = nestingDepth
        self.hasSubagentSpec = hasSubagentSpec
        self.isBattleModeFork = isBattleModeFork
    }
}

public struct ConversationItem: Identifiable, Hashable, Sendable, Codable {
    public let id: String
    public let title: String
    public let status: ConversationStatus
    public let stepCount: Int
    public let workspaceName: String
    public private(set) var projectID: String?
    public private(set) var workspaceURI: String?
    public private(set) var repoName: String?
    public private(set) var environmentKind: String?
    public private(set) var environmentName: String?
    public private(set) var remoteControlHost: String?
    public let isScheduledTask: Bool
    public let isCloud: Bool
    public private(set) var createdAt: Date?
    public let lastModified: Date?
    public private(set) var lastUserInputAt: Date?
    public let lastUserViewDate: Date?
    public let isSubagent: Bool
    public let isUnread: Bool
    public let draftProject: ProjectItem?
    public let parentConversationId: String?
    public let nestingDepth: Int
    public let isPinned: Bool
    public let isArchived: Bool
    public let isStarred: Bool
    public let isMuted: Bool
    public let hasRunningTasks: Bool
    public let hasRunningSubagents: Bool
    public let hasSwarm: Bool
    public let swarmWorkingCount: Int
    public let swarmTotalMembers: Int
    public let currentBranch: String?
    public let pullRequest: GitPullRequestItem?
    public let isSideQuestion: Bool
    public let branchParentId: String?
    public let branchParentTitle: String?
    public let forkStepIndex: Int?
    public let attentionDismissed: Bool
    public let errorDismissed: Bool
    public let interactionDismissed: Bool
    public let proceedDismissed: Bool
    public let actionKind: String?
    public let queuedCount: Int
    public let scheduledCount: Int
    public let scheduledNextAtMs: Int64?
    public let scheduledErrorCount: Int
    public let scheduledErrorKind: String?
    public let scheduledErrorMessage: String?
    public let activeTier: Int
    
    public var isDraft: Bool {
        id.hasPrefix("local_draft_") || id.hasPrefix("draft_") || draftProject != nil
    }
    
    public var isPureChat: Bool {
        workspaceName == "Chat" || workspaceName.isEmpty || draftProject?.isPureChat == true
    }

    static let manualChatFolderID = "chat"

    var manualFolderID: String {
        if let projectID, !projectID.isEmpty {
            return projectID == "outside-of-project" ? Self.manualChatFolderID : "project:\(projectID)"
        }
        if let workspaceURI, !workspaceURI.isEmpty { return "folder:\(workspaceURI)" }
        return isPureChat ? Self.manualChatFolderID : "name:\(workspaceName)"
    }

    public var isWorking: Bool {
        status.isRunning || hasRunningTasks || hasRunningSubagents || swarmWorkingCount > 0
    }

    public var isSwarmWorking: Bool {
        hasSwarm && (swarmWorkingCount > 0 || status.isRunning)
    }
    
    enum CodingKeys: String, CodingKey {
        case id
        case title
        case status
        case stepCount
        case workspaceName
        case projectID
        case workspaceURI
        case repoName
        case environmentKind
        case environmentName
        case remoteControlHost
        case isScheduledTask
        case isCloud
        case createdAt
        case lastModified
        case lastUserInputAt
        case lastUserViewDate
        case isSubagent
        case isUnread
        case draftProject
        case parentConversationId
        case nestingDepth
        case isPinned
        case isArchived
        case isStarred
        case isMuted
        case hasRunningTasks
        case hasRunningSubagents
        case hasSwarm
        case swarmWorkingCount
        case swarmTotalMembers
        case currentBranch
        case pullRequest
        case isSideQuestion
        case branchParentId
        case branchParentTitle
        case forkStepIndex
        case attentionDismissed
        case errorDismissed
        case interactionDismissed
        case proceedDismissed
        case actionKind
        case queuedCount
        case scheduledCount
        case scheduledNextAtMs
        case scheduledErrorCount
        case scheduledErrorKind
        case scheduledErrorMessage
        case activeTier
    }
    
    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        self.id = try container.decode(String.self, forKey: .id)
        self.title = try container.decode(String.self, forKey: .title)
        self.status = try container.decodeIfPresent(ConversationStatus.self, forKey: .status) ?? .unknown
        self.stepCount = try container.decodeIfPresent(Int.self, forKey: .stepCount) ?? 0
        self.workspaceName = try container.decodeIfPresent(String.self, forKey: .workspaceName) ?? "Chat"
        self.projectID = try container.decodeIfPresent(String.self, forKey: .projectID)
        self.workspaceURI = try container.decodeIfPresent(String.self, forKey: .workspaceURI)
        self.repoName = try container.decodeIfPresent(String.self, forKey: .repoName)
        self.environmentKind = try container.decodeIfPresent(String.self, forKey: .environmentKind)
        self.environmentName = try container.decodeIfPresent(String.self, forKey: .environmentName)
        self.remoteControlHost = try container.decodeIfPresent(String.self, forKey: .remoteControlHost)
        self.isScheduledTask = try container.decodeIfPresent(Bool.self, forKey: .isScheduledTask) ?? false
        self.isCloud = try container.decodeIfPresent(Bool.self, forKey: .isCloud) ?? false
        self.createdAt = try container.decodeIfPresent(Date.self, forKey: .createdAt)
        self.lastModified = try container.decodeIfPresent(Date.self, forKey: .lastModified)
        self.lastUserInputAt = try container.decodeIfPresent(Date.self, forKey: .lastUserInputAt)
        self.lastUserViewDate = try container.decodeIfPresent(Date.self, forKey: .lastUserViewDate)
        let decodedSideQuestion = try container.decodeIfPresent(Bool.self, forKey: .isSideQuestion) ?? false
        self.isSubagent = try container.decodeIfPresent(Bool.self, forKey: .isSubagent) ?? false
        self.isUnread = decodedSideQuestion ? false : (try container.decodeIfPresent(Bool.self, forKey: .isUnread) ?? false)
        self.draftProject = try container.decodeIfPresent(ProjectItem.self, forKey: .draftProject)
        self.parentConversationId = try container.decodeIfPresent(String.self, forKey: .parentConversationId)
        self.nestingDepth = try container.decodeIfPresent(Int.self, forKey: .nestingDepth) ?? 0
        self.isPinned = decodedSideQuestion ? false : (try container.decodeIfPresent(Bool.self, forKey: .isPinned) ?? false)
        self.isArchived = decodedSideQuestion ? false : (try container.decodeIfPresent(Bool.self, forKey: .isArchived) ?? false)
        self.isStarred = try container.decodeIfPresent(Bool.self, forKey: .isStarred) ?? false
        self.isMuted = decodedSideQuestion ? false : (try container.decodeIfPresent(Bool.self, forKey: .isMuted) ?? false)
        self.hasRunningTasks = try container.decodeIfPresent(Bool.self, forKey: .hasRunningTasks) ?? false
        self.hasRunningSubagents = try container.decodeIfPresent(Bool.self, forKey: .hasRunningSubagents) ?? false
        self.hasSwarm = try container.decodeIfPresent(Bool.self, forKey: .hasSwarm) ?? false
        self.swarmWorkingCount = try container.decodeIfPresent(Int.self, forKey: .swarmWorkingCount) ?? 0
        self.swarmTotalMembers = try container.decodeIfPresent(Int.self, forKey: .swarmTotalMembers) ?? 0
        self.currentBranch = try container.decodeIfPresent(String.self, forKey: .currentBranch)
        self.pullRequest = try container.decodeIfPresent(GitPullRequestItem.self, forKey: .pullRequest)
        self.isSideQuestion = decodedSideQuestion
        self.branchParentId = try container.decodeIfPresent(String.self, forKey: .branchParentId)
        self.branchParentTitle = try container.decodeIfPresent(String.self, forKey: .branchParentTitle)
        self.forkStepIndex = try container.decodeIfPresent(Int.self, forKey: .forkStepIndex)
        self.attentionDismissed = try container.decodeIfPresent(Bool.self, forKey: .attentionDismissed) ?? false
        self.errorDismissed = try container.decodeIfPresent(Bool.self, forKey: .errorDismissed) ?? false
        self.interactionDismissed = try container.decodeIfPresent(Bool.self, forKey: .interactionDismissed) ?? false
        self.proceedDismissed = try container.decodeIfPresent(Bool.self, forKey: .proceedDismissed) ?? false
        self.actionKind = try container.decodeIfPresent(String.self, forKey: .actionKind)
        let decodedQueuedCount = try container.decodeIfPresent(Int.self, forKey: .queuedCount) ?? 0
        self.queuedCount = decodedQueuedCount
        self.scheduledCount = try container.decodeIfPresent(Int.self, forKey: .scheduledCount) ?? 0
        self.scheduledNextAtMs = try container.decodeIfPresent(Int64.self, forKey: .scheduledNextAtMs)
        self.scheduledErrorCount = try container.decodeIfPresent(Int.self, forKey: .scheduledErrorCount) ?? 0
        self.scheduledErrorKind = try container.decodeIfPresent(String.self, forKey: .scheduledErrorKind)
        self.scheduledErrorMessage = try container.decodeIfPresent(String.self, forKey: .scheduledErrorMessage)
        let decodedActiveTier = try container.decodeIfPresent(Int.self, forKey: .activeTier) ?? -1
        self.activeTier = (decodedSideQuestion && decodedActiveTier == 3)
            ? (decodedQueuedCount > 0 ? 4 : -1)
            : decodedActiveTier
    }
    
    public func encode(to encoder: Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        try container.encode(id, forKey: .id)
        try container.encode(title, forKey: .title)
        try container.encode(status, forKey: .status)
        try container.encode(stepCount, forKey: .stepCount)
        try container.encode(workspaceName, forKey: .workspaceName)
        try container.encodeIfPresent(projectID, forKey: .projectID)
        try container.encodeIfPresent(workspaceURI, forKey: .workspaceURI)
        try container.encodeIfPresent(repoName, forKey: .repoName)
        try container.encodeIfPresent(environmentKind, forKey: .environmentKind)
        try container.encodeIfPresent(environmentName, forKey: .environmentName)
        try container.encodeIfPresent(remoteControlHost, forKey: .remoteControlHost)
        if isScheduledTask { try container.encode(isScheduledTask, forKey: .isScheduledTask) }
        if isCloud { try container.encode(isCloud, forKey: .isCloud) }
        try container.encodeIfPresent(createdAt, forKey: .createdAt)
        try container.encodeIfPresent(lastModified, forKey: .lastModified)
        try container.encodeIfPresent(lastUserInputAt, forKey: .lastUserInputAt)
        try container.encodeIfPresent(lastUserViewDate, forKey: .lastUserViewDate)
        try container.encode(isSubagent, forKey: .isSubagent)
        try container.encode(isUnread, forKey: .isUnread)
        try container.encodeIfPresent(draftProject, forKey: .draftProject)
        try container.encodeIfPresent(parentConversationId, forKey: .parentConversationId)
        try container.encode(nestingDepth, forKey: .nestingDepth)
        try container.encode(isPinned, forKey: .isPinned)
        if isArchived { try container.encode(isArchived, forKey: .isArchived) }
        if isStarred { try container.encode(isStarred, forKey: .isStarred) }
        if isMuted { try container.encode(isMuted, forKey: .isMuted) }
        try container.encode(hasRunningTasks, forKey: .hasRunningTasks)
        try container.encode(hasRunningSubagents, forKey: .hasRunningSubagents)
        if hasSwarm { try container.encode(hasSwarm, forKey: .hasSwarm) }
        if swarmWorkingCount > 0 { try container.encode(swarmWorkingCount, forKey: .swarmWorkingCount) }
        if swarmTotalMembers > 0 { try container.encode(swarmTotalMembers, forKey: .swarmTotalMembers) }
        try container.encodeIfPresent(currentBranch, forKey: .currentBranch)
        try container.encodeIfPresent(pullRequest, forKey: .pullRequest)
        if isSideQuestion { try container.encode(isSideQuestion, forKey: .isSideQuestion) }
        try container.encodeIfPresent(branchParentId, forKey: .branchParentId)
        try container.encodeIfPresent(branchParentTitle, forKey: .branchParentTitle)
        try container.encodeIfPresent(forkStepIndex, forKey: .forkStepIndex)
        if attentionDismissed { try container.encode(attentionDismissed, forKey: .attentionDismissed) }
        if errorDismissed { try container.encode(errorDismissed, forKey: .errorDismissed) }
        if interactionDismissed { try container.encode(interactionDismissed, forKey: .interactionDismissed) }
        if proceedDismissed { try container.encode(proceedDismissed, forKey: .proceedDismissed) }
        try container.encodeIfPresent(actionKind, forKey: .actionKind)
        if queuedCount > 0 { try container.encode(queuedCount, forKey: .queuedCount) }
        if scheduledCount > 0 { try container.encode(scheduledCount, forKey: .scheduledCount) }
        try container.encodeIfPresent(scheduledNextAtMs, forKey: .scheduledNextAtMs)
        if scheduledErrorCount > 0 { try container.encode(scheduledErrorCount, forKey: .scheduledErrorCount) }
        try container.encodeIfPresent(scheduledErrorKind, forKey: .scheduledErrorKind)
        try container.encodeIfPresent(scheduledErrorMessage, forKey: .scheduledErrorMessage)
        if activeTier >= 0 { try container.encode(activeTier, forKey: .activeTier) }
    }
    
    public enum ConversationStatus: String, Sendable, Codable {
        case running = "RUNNING"
        case action = "ACTION"
        case idle = "IDLE"
        case unknown = "UNKNOWN"
        case error = "ERROR"
        case cancelled = "CANCELLED"
        
        public var isRunning: Bool {
            self == .running
        }
        
        public var needsAction: Bool {
            self == .action
        }
        
        public var isError: Bool {
            self == .error
        }

        public var isCancelled: Bool {
            self == .cancelled
        }
    }
    
    public nonisolated func withTitle(_ newTitle: String) -> ConversationItem {
        ConversationItem(
            id: self.id,
            title: newTitle,
            status: self.status,
            stepCount: self.stepCount,
            workspaceName: self.workspaceName,
            projectID: self.projectID,
            workspaceURI: self.workspaceURI,
            isScheduledTask: self.isScheduledTask,
            isCloud: self.isCloud,
            createdAt: self.createdAt,
            lastModified: self.lastModified,
            lastUserInputAt: self.lastUserInputAt,
            lastUserViewDate: self.lastUserViewDate,
            isSubagent: self.isSubagent,
            isUnread: self.isUnread,
            draftProject: self.draftProject,
            parentConversationId: self.parentConversationId,
            nestingDepth: self.nestingDepth,
            isPinned: self.isPinned,
            isArchived: self.isArchived,
            isStarred: self.isStarred,
            isMuted: self.isMuted,
            hasRunningTasks: self.hasRunningTasks,
            hasRunningSubagents: self.hasRunningSubagents,
            hasSwarm: self.hasSwarm,
            swarmWorkingCount: self.swarmWorkingCount,
            swarmTotalMembers: self.swarmTotalMembers,
            currentBranch: self.currentBranch,
            pullRequest: self.pullRequest,
            isSideQuestion: self.isSideQuestion,
            branchParentId: self.branchParentId,
            branchParentTitle: self.branchParentTitle,
            forkStepIndex: self.forkStepIndex,
            attentionDismissed: self.attentionDismissed,
            errorDismissed: self.errorDismissed,
            interactionDismissed: self.interactionDismissed,
            proceedDismissed: self.proceedDismissed,
            actionKind: self.actionKind,
            queuedCount: self.queuedCount,
            scheduledCount: self.scheduledCount,
            scheduledNextAtMs: self.scheduledNextAtMs,
            scheduledErrorCount: self.scheduledErrorCount,
            scheduledErrorKind: self.scheduledErrorKind,
            scheduledErrorMessage: self.scheduledErrorMessage,
            activeTier: self.activeTier,
            repoName: self.repoName,
            environmentKind: self.environmentKind,
            environmentName: self.environmentName,
            remoteControlHost: self.remoteControlHost
        )
    }

    public func withPinned(_ pinned: Bool) -> ConversationItem {
        ConversationItem(
            id: self.id,
            title: self.title,
            status: self.status,
            stepCount: self.stepCount,
            workspaceName: self.workspaceName,
            projectID: self.projectID,
            workspaceURI: self.workspaceURI,
            isScheduledTask: self.isScheduledTask,
            isCloud: self.isCloud,
            createdAt: self.createdAt,
            lastModified: self.lastModified,
            lastUserInputAt: self.lastUserInputAt,
            lastUserViewDate: self.lastUserViewDate,
            isSubagent: self.isSubagent,
            isUnread: self.isUnread,
            draftProject: self.draftProject,
            parentConversationId: self.parentConversationId,
            nestingDepth: self.nestingDepth,
            isPinned: self.isSideQuestion ? false : pinned,
            isArchived: self.isArchived,
            isStarred: self.isStarred,
            isMuted: self.isMuted,
            hasRunningTasks: self.hasRunningTasks,
            hasRunningSubagents: self.hasRunningSubagents,
            hasSwarm: self.hasSwarm,
            swarmWorkingCount: self.swarmWorkingCount,
            swarmTotalMembers: self.swarmTotalMembers,
            currentBranch: self.currentBranch,
            pullRequest: self.pullRequest,
            isSideQuestion: self.isSideQuestion,
            branchParentId: self.branchParentId,
            branchParentTitle: self.branchParentTitle,
            forkStepIndex: self.forkStepIndex,
            attentionDismissed: self.attentionDismissed,
            errorDismissed: self.errorDismissed,
            interactionDismissed: self.interactionDismissed,
            proceedDismissed: self.proceedDismissed,
            actionKind: self.actionKind,
            queuedCount: self.queuedCount,
            scheduledCount: self.scheduledCount,
            scheduledNextAtMs: self.scheduledNextAtMs,
            scheduledErrorCount: self.scheduledErrorCount,
            scheduledErrorKind: self.scheduledErrorKind,
            scheduledErrorMessage: self.scheduledErrorMessage,
            activeTier: self.activeTier,
            repoName: self.repoName,
            environmentKind: self.environmentKind,
            environmentName: self.environmentName,
            remoteControlHost: self.remoteControlHost
        )
    }

    public func withArchived(_ archived: Bool) -> ConversationItem {
        let effectiveArchived = self.isSideQuestion ? false : archived
        return ConversationItem(
            id: self.id,
            title: self.title,
            status: self.status,
            stepCount: self.stepCount,
            workspaceName: self.workspaceName,
            projectID: self.projectID,
            workspaceURI: self.workspaceURI,
            isScheduledTask: self.isScheduledTask,
            isCloud: self.isCloud,
            createdAt: self.createdAt,
            lastModified: self.lastModified,
            lastUserInputAt: self.lastUserInputAt,
            lastUserViewDate: self.lastUserViewDate,
            isSubagent: self.isSubagent,
            isUnread: effectiveArchived ? false : self.isUnread,
            draftProject: self.draftProject,
            parentConversationId: self.parentConversationId,
            nestingDepth: self.nestingDepth,
            isPinned: self.isPinned,
            isArchived: effectiveArchived,
            isStarred: self.isStarred,
            isMuted: self.isMuted,
            hasRunningTasks: self.hasRunningTasks,
            hasRunningSubagents: self.hasRunningSubagents,
            hasSwarm: self.hasSwarm,
            swarmWorkingCount: self.swarmWorkingCount,
            swarmTotalMembers: self.swarmTotalMembers,
            currentBranch: self.currentBranch,
            pullRequest: self.pullRequest,
            isSideQuestion: self.isSideQuestion,
            branchParentId: self.branchParentId,
            branchParentTitle: self.branchParentTitle,
            forkStepIndex: self.forkStepIndex,
            attentionDismissed: self.attentionDismissed,
            errorDismissed: self.errorDismissed,
            interactionDismissed: self.interactionDismissed,
            proceedDismissed: self.proceedDismissed,
            actionKind: self.actionKind,
            queuedCount: self.queuedCount,
            scheduledCount: self.scheduledCount,
            scheduledNextAtMs: self.scheduledNextAtMs,
            scheduledErrorCount: self.scheduledErrorCount,
            scheduledErrorKind: self.scheduledErrorKind,
            scheduledErrorMessage: self.scheduledErrorMessage,
            activeTier: self.activeTier,
            repoName: self.repoName,
            environmentKind: self.environmentKind,
            environmentName: self.environmentName,
            remoteControlHost: self.remoteControlHost
        )
    }

    public func withUnread(_ unread: Bool) -> ConversationItem {
        ConversationItem(
            id: self.id,
            title: self.title,
            status: self.status,
            stepCount: self.stepCount,
            workspaceName: self.workspaceName,
            projectID: self.projectID,
            workspaceURI: self.workspaceURI,
            isScheduledTask: self.isScheduledTask,
            isCloud: self.isCloud,
            createdAt: self.createdAt,
            lastModified: self.lastModified,
            lastUserInputAt: self.lastUserInputAt,
            lastUserViewDate: self.lastUserViewDate,
            isSubagent: self.isSubagent,
            isUnread: (self.isSideQuestion || self.isArchived || self.isWorking || self.status.needsAction || self.status.isError) ? false : unread,
            draftProject: self.draftProject,
            parentConversationId: self.parentConversationId,
            nestingDepth: self.nestingDepth,
            isPinned: self.isPinned,
            isArchived: self.isArchived,
            isStarred: self.isStarred,
            isMuted: self.isMuted,
            hasRunningTasks: self.hasRunningTasks,
            hasRunningSubagents: self.hasRunningSubagents,
            hasSwarm: self.hasSwarm,
            swarmWorkingCount: self.swarmWorkingCount,
            swarmTotalMembers: self.swarmTotalMembers,
            currentBranch: self.currentBranch,
            pullRequest: self.pullRequest,
            isSideQuestion: self.isSideQuestion,
            branchParentId: self.branchParentId,
            branchParentTitle: self.branchParentTitle,
            forkStepIndex: self.forkStepIndex,
            attentionDismissed: self.attentionDismissed,
            errorDismissed: self.errorDismissed,
            interactionDismissed: self.interactionDismissed,
            proceedDismissed: self.proceedDismissed,
            actionKind: self.actionKind,
            queuedCount: self.queuedCount,
            scheduledCount: self.scheduledCount,
            scheduledNextAtMs: self.scheduledNextAtMs,
            scheduledErrorCount: self.scheduledErrorCount,
            scheduledErrorKind: self.scheduledErrorKind,
            scheduledErrorMessage: self.scheduledErrorMessage,
            activeTier: self.activeTier,
            repoName: self.repoName,
            environmentKind: self.environmentKind,
            environmentName: self.environmentName,
            remoteControlHost: self.remoteControlHost
        )
    }

    public func withStarred(_ starred: Bool) -> ConversationItem {
        ConversationItem(
            id: self.id,
            title: self.title,
            status: self.status,
            stepCount: self.stepCount,
            workspaceName: self.workspaceName,
            projectID: self.projectID,
            workspaceURI: self.workspaceURI,
            isScheduledTask: self.isScheduledTask,
            isCloud: self.isCloud,
            createdAt: self.createdAt,
            lastModified: self.lastModified,
            lastUserInputAt: self.lastUserInputAt,
            lastUserViewDate: self.lastUserViewDate,
            isSubagent: self.isSubagent,
            isUnread: self.isUnread,
            draftProject: self.draftProject,
            parentConversationId: self.parentConversationId,
            nestingDepth: self.nestingDepth,
            isPinned: self.isPinned,
            isArchived: self.isArchived,
            isStarred: starred,
            isMuted: self.isMuted,
            hasRunningTasks: self.hasRunningTasks,
            hasRunningSubagents: self.hasRunningSubagents,
            hasSwarm: self.hasSwarm,
            swarmWorkingCount: self.swarmWorkingCount,
            swarmTotalMembers: self.swarmTotalMembers,
            currentBranch: self.currentBranch,
            pullRequest: self.pullRequest,
            isSideQuestion: self.isSideQuestion,
            branchParentId: self.branchParentId,
            branchParentTitle: self.branchParentTitle,
            forkStepIndex: self.forkStepIndex,
            attentionDismissed: self.attentionDismissed,
            errorDismissed: self.errorDismissed,
            interactionDismissed: self.interactionDismissed,
            proceedDismissed: self.proceedDismissed,
            actionKind: self.actionKind,
            queuedCount: self.queuedCount,
            scheduledCount: self.scheduledCount,
            scheduledNextAtMs: self.scheduledNextAtMs,
            scheduledErrorCount: self.scheduledErrorCount,
            scheduledErrorKind: self.scheduledErrorKind,
            scheduledErrorMessage: self.scheduledErrorMessage,
            activeTier: self.activeTier,
            repoName: self.repoName,
            environmentKind: self.environmentKind,
            environmentName: self.environmentName,
            remoteControlHost: self.remoteControlHost
        )
    }

    public func withMuted(_ muted: Bool) -> ConversationItem {
        ConversationItem(
            id: self.id,
            title: self.title,
            status: self.status,
            stepCount: self.stepCount,
            workspaceName: self.workspaceName,
            projectID: self.projectID,
            workspaceURI: self.workspaceURI,
            isScheduledTask: self.isScheduledTask,
            isCloud: self.isCloud,
            createdAt: self.createdAt,
            lastModified: self.lastModified,
            lastUserInputAt: self.lastUserInputAt,
            lastUserViewDate: self.lastUserViewDate,
            isSubagent: self.isSubagent,
            isUnread: self.isUnread,
            draftProject: self.draftProject,
            parentConversationId: self.parentConversationId,
            nestingDepth: self.nestingDepth,
            isPinned: self.isPinned,
            isArchived: self.isArchived,
            isStarred: self.isStarred,
            isMuted: self.isSideQuestion ? false : muted,
            hasRunningTasks: self.hasRunningTasks,
            hasRunningSubagents: self.hasRunningSubagents,
            hasSwarm: self.hasSwarm,
            swarmWorkingCount: self.swarmWorkingCount,
            swarmTotalMembers: self.swarmTotalMembers,
            currentBranch: self.currentBranch,
            pullRequest: self.pullRequest,
            isSideQuestion: self.isSideQuestion,
            branchParentId: self.branchParentId,
            branchParentTitle: self.branchParentTitle,
            forkStepIndex: self.forkStepIndex,
            attentionDismissed: self.attentionDismissed,
            errorDismissed: self.errorDismissed,
            interactionDismissed: self.interactionDismissed,
            proceedDismissed: self.proceedDismissed,
            actionKind: self.actionKind,
            queuedCount: self.queuedCount,
            scheduledCount: self.scheduledCount,
            scheduledNextAtMs: self.scheduledNextAtMs,
            scheduledErrorCount: self.scheduledErrorCount,
            scheduledErrorKind: self.scheduledErrorKind,
            scheduledErrorMessage: self.scheduledErrorMessage,
            activeTier: self.activeTier,
            repoName: self.repoName,
            environmentKind: self.environmentKind,
            environmentName: self.environmentName,
            remoteControlHost: self.remoteControlHost
        )
    }
    
    private final class ISO8601Parser: @unchecked Sendable {
        static let shared = ISO8601Parser()
        private let lock = NSLock()
        private let withFractional: ISO8601DateFormatter
        private let basic: ISO8601DateFormatter

        private init() {
            let f1 = ISO8601DateFormatter()
            f1.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
            self.withFractional = f1
            let f2 = ISO8601DateFormatter()
            f2.formatOptions = [.withInternetDateTime]
            self.basic = f2
        }

        /// Fast-path pure-ASCII RFC3339 UTC parser (`YYYY-MM-DDTHH:MM:SS[.fffffffff]Z`),
        /// avoiding Foundation ISO8601DateFormatter overhead across 2,000+ conversation summaries.
        private static func parseFastUTC(_ string: String) -> Date? {
            let bytes = Array(string.utf8)
            let n = bytes.count
            guard n >= 20,
                  bytes[4] == 0x2D, // -
                  bytes[7] == 0x2D, // -
                  (bytes[10] == 0x54 || bytes[10] == 0x74), // T / t
                  bytes[13] == 0x3A, // :
                  bytes[16] == 0x3A, // :
                  (bytes[n - 1] == 0x5A || bytes[n - 1] == 0x7A) // Z / z
            else {
                return nil
            }
            @inline(__always)
            func digit(_ idx: Int) -> Int? {
                let c = bytes[idx]
                guard c >= 0x30 && c <= 0x39 else { return nil }
                return Int(c - 0x30)
            }
            guard let y0 = digit(0), let y1 = digit(1), let y2 = digit(2), let y3 = digit(3),
                  let m0 = digit(5), let m1 = digit(6),
                  let d0 = digit(8), let d1 = digit(9),
                  let h0 = digit(11), let h1 = digit(12),
                  let min0 = digit(14), let min1 = digit(15),
                  let s0 = digit(17), let s1 = digit(18)
            else {
                return nil
            }
            let year = y0 * 1000 + y1 * 100 + y2 * 10 + y3
            let month = m0 * 10 + m1
            let day = d0 * 10 + d1
            let hour = h0 * 10 + h1
            let minute = min0 * 10 + min1
            let second = s0 * 10 + s1
            guard (1...12).contains(month), (1...31).contains(day),
                  (0...23).contains(hour), (0...59).contains(minute), (0...60).contains(second)
            else {
                return nil
            }

            var fracSeconds = 0.0
            if n > 20 {
                guard bytes[19] == 0x2E else { return nil } // '.'
                var scale = 0.1
                var i = 20
                let end = n - 1
                guard i < end else { return nil }
                while i < end {
                    guard let d = digit(i) else { return nil }
                    fracSeconds += Double(d) * scale
                    scale *= 0.1
                    i += 1
                }
            }

            // Howard Hinnant days-from-civil algorithm (exact Gregorian days since 1970-01-01).
            let yAdj = year - (month <= 2 ? 1 : 0)
            let era = (yAdj >= 0 ? yAdj : yAdj - 399) / 400
            let yoe = yAdj - era * 400
            let doy = (153 * (month + (month > 2 ? -3 : 9)) + 2) / 5 + day - 1
            let doe = yoe * 365 + yoe / 4 - yoe / 100 + doy
            let daysSinceEpoch = era * 146097 + doe - 719468
            let unixSeconds = Double(daysSinceEpoch * 86400 + hour * 3600 + minute * 60 + second) + fracSeconds
            return Date(timeIntervalSince1970: unixSeconds)
        }

        func parse(_ string: String) -> Date? {
            guard !string.isEmpty else { return nil }
            if let fast = Self.parseFastUTC(string) {
                return fast
            }
            lock.lock()
            defer { lock.unlock() }
            return withFractional.date(from: string) ?? basic.date(from: string)
        }
    }

    public static func sanitizeTitle(_ raw: String) -> String {
        let stripped = raw.contains("<")
            ? raw.replacingOccurrences(of: "<[^>]+>", with: "", options: .regularExpression)
            : raw
        let s = stripped.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines)
        if let firstLine = s.components(separatedBy: CharacterSet.newlines).first(where: { !$0.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).isEmpty }) {
            let trimmed = firstLine.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines)
            if trimmed.count > 36 {
                return String(trimmed.prefix(36)) + "..."
            }
            return trimmed
        }
        return String(localized: "未命名会话")
    }

    public init(id: String, summary: TrajectorySummary) {
        self.id = id
        self.draftProject = nil
        
        var resolvedTitle = ""
        if let t = summary.annotations?.title?.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines), !t.isEmpty && t != "未命名会话" {
            resolvedTitle = ConversationItem.sanitizeTitle(t)
        } else if let s = summary.summary?.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines), !s.isEmpty && s != "未命名会话" {
            resolvedTitle = ConversationItem.sanitizeTitle(s)
        } else {
            if let cached = CacheManager.shared.loadSession(for: id) {
                if let t = cached.title?.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines), !t.isEmpty && t != "未命名会话" {
                    resolvedTitle = ConversationItem.sanitizeTitle(t)
                } else if let firstUserMsg = cached.messages.first(where: { $0.isUser }),
                          let prompt = firstUserMsg.content.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).components(separatedBy: CharacterSet.newlines).first(where: { !$0.trimmingCharacters(in: CharacterSet.whitespacesAndNewlines).isEmpty }) {
                    resolvedTitle = ConversationItem.sanitizeTitle(prompt)
                }
            }
        }
        let untitledLocalized = String(localized: "未命名会话")
        self.title = (resolvedTitle.isEmpty || resolvedTitle == untitledLocalized) ? untitledLocalized : resolvedTitle
        
        if let explicitHasRunning = summary.hasRunningTasks {
            self.hasRunningTasks = explicitHasRunning
        } else {
            self.hasRunningTasks = (summary.backgroundTaskCount ?? 0) > 0 ||
                summary.notFullyIdle == true
        }
        self.hasRunningSubagents = summary.hasRunningSubagents == true
        self.hasSwarm = summary.hasSwarm == true
        self.isCloud = summary.cloud == true
        self.swarmWorkingCount = max(0, summary.swarmWorkingCount ?? 0)
        self.swarmTotalMembers = max(0, summary.swarmTotalMembers ?? 0)
        
        let errDismissed = summary.errorDismissed == true
        let interDismissed = summary.interactionDismissed == true
        let procDismissed = summary.proceedDismissed == true
        let anyDismissed = summary.attentionDismissed == true || errDismissed || interDismissed || procDismissed
        self.errorDismissed = errDismissed
        self.interactionDismissed = interDismissed
        self.proceedDismissed = procDismissed
        self.attentionDismissed = anyDismissed

        let rawUp = (summary.status ?? "").trimmingCharacters(in: .whitespacesAndNewlines).uppercased()
        let termUp = (summary.latestExecutorTerminationReason ?? "").trimmingCharacters(in: .whitespacesAndNewlines).uppercased()
        if let resolved = summary.resolvedStatus?.uppercased(), let mapped = ConversationStatus(rawValue: resolved) {
            self.status = mapped
        } else if summary.needsInput == true || rawUp.contains("WAITING") {
            self.status = .action
        } else if rawUp == "CASCADE_RUN_STATUS_RUNNING" || rawUp == "RUNNING" || self.hasRunningTasks || self.hasRunningSubagents || self.swarmWorkingCount > 0 {
            self.status = .running
        } else if !errDismissed && (summary.hasError == true
            || rawUp == "CASCADE_RUN_STATUS_ERROR"
            || rawUp == "CASCADE_RUN_STATUS_FAILED"
            || termUp == "EXECUTOR_TERMINATION_REASON_ERROR") {
            self.status = .error
        } else if rawUp == "CASCADE_RUN_STATUS_CANCELLED" || rawUp == "CASCADE_RUN_STATUS_CANCELED" || termUp == "EXECUTOR_TERMINATION_REASON_CANCELLED" {
            self.status = .cancelled
        } else if rawUp == "CASCADE_RUN_STATUS_IDLE" || errDismissed {
            self.status = .idle
        } else {
            self.status = .unknown
        }
        self.actionKind = (self.status == .action) ? summary.actionKind : nil
        self.queuedCount = max(0, summary.queuedCount ?? 0)
        self.scheduledCount = max(0, summary.scheduledCount ?? 0)
        self.scheduledNextAtMs = summary.scheduledNextAtMs
        self.scheduledErrorCount = max(0, summary.scheduledErrorCount ?? 0)
        self.scheduledErrorKind = summary.scheduledErrorKind
        self.scheduledErrorMessage = summary.scheduledErrorMessage
        
        self.stepCount = summary.stepCount ?? 0
        
        let wsUri = summary.trajectoryMetadata?.workspaceUris?.first
            ?? summary.workspaces?.first?.workspaceFolderAbsoluteUri
            ?? ""
        let parts = wsUri.split(separator: "/").filter { !$0.isEmpty }
        if let explicitWsName = summary.workspaceName?.trimmingCharacters(in: .whitespacesAndNewlines),
           !explicitWsName.isEmpty {
            self.workspaceName = explicitWsName
        } else {
            self.workspaceName = parts.last.map(String.init) ?? "Chat"
        }
        self.isScheduledTask = summary.isScheduledTask == true
        let annProjectID = summary.annotations?.projectId?.trimmingCharacters(in: .whitespacesAndNewlines)
        self.projectID = (annProjectID?.isEmpty == false ? annProjectID : summary.trajectoryMetadata?.projectId)
        self.workspaceURI = wsUri.isEmpty ? nil : wsUri
        let trimmedRepo = summary.repoName?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        self.repoName = trimmedRepo.isEmpty ? nil : trimmedRepo
        let trimmedEnvKind = summary.environmentKind?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        self.environmentKind = trimmedEnvKind.isEmpty ? nil : trimmedEnvKind
        let trimmedEnvName = summary.environmentName?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        self.environmentName = trimmedEnvName.isEmpty ? nil : trimmedEnvName
        let trimmedRemoteHost = summary.remoteControlHost?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        self.remoteControlHost = trimmedRemoteHost.isEmpty ? nil : trimmedRemoteHost
        
        if let timeStr = summary.lastModifiedTime {
            self.lastModified = Self.ISO8601Parser.shared.parse(timeStr)
        } else {
            self.lastModified = nil
        }
        if let promptStr = summary.lastUserInputTime, !promptStr.isEmpty {
            self.lastUserInputAt = Self.ISO8601Parser.shared.parse(promptStr)
        } else {
            self.lastUserInputAt = nil
        }
        let rawCreated = summary.createdTime ?? summary.trajectoryMetadata?.createdAt
        if let createdStr = rawCreated, !createdStr.isEmpty {
            self.createdAt = Self.ISO8601Parser.shared.parse(createdStr)
        } else {
            self.createdAt = nil
        }
        
        self.isSubagent = summary.isSubagent
        
        let isSideQ = summary.isSideQuestion == true
        let effectiveArchived = isSideQ ? false : (summary.annotations?.archived == true)
        
        let parsedServerViewDate: Date? = {
            guard let uvStr = summary.annotations?.lastUserViewTime, !uvStr.isEmpty else { return nil }
            return Self.ISO8601Parser.shared.parse(uvStr)
        }()
        self.lastUserViewDate = parsedServerViewDate

        // Canonical unread calculation (aligned with Go gateway + 14-day cold-start window):
        // Side questions never display unread state (aligned with Antigravity Desktop semantics).
        let isWorkingNow = self.status.isRunning || self.hasRunningTasks || self.hasRunningSubagents || self.swarmWorkingCount > 0
        var unread = false
        if !isSideQ && !isWorkingNow && self.status != .action && self.status != .error && !effectiveArchived && !self.isSubagent {
            let localViewDate = CacheManager.shared.getLastViewDate(for: id)
            if summary.annotations?.markedAsUnread == true {
                unread = true
            } else if let serverUnread = summary.isUnread {
                // Compare via timeIntervalSinceReferenceDate instead of `Date.>=` to avoid Xcode 27.2 SDK's
                // `@backDeployed(before: iOS 27.2)` weak-linked `_$s10Foundation4DateV2geoiySbAC_ACtFZ` stub,
                // which resolves to NULL (0x0) and crashes with SIGKILL / CODESIGNING 0x2 on iOS 27.2.0.
                if serverUnread,
                   let modDate = self.lastModified,
                   let localV = localViewDate,
                   localV.timeIntervalSinceReferenceDate >= modDate.timeIntervalSinceReferenceDate {
                    unread = false
                } else {
                    unread = serverUnread
                }
            } else if let modDate = self.lastModified {
                let effectiveDate = [parsedServerViewDate, localViewDate].compactMap { $0 }.max()
                if let eff = effectiveDate {
                    unread = modDate > eff
                } else if self.stepCount > 0 {
                    unread = Date().timeIntervalSince(modDate) <= 14.0 * 86400.0
                }
            }
        }
        self.isUnread = unread
        if let tier = summary.activeTier, !(isSideQ && tier == 3) {
            self.activeTier = tier
        } else if effectiveArchived || self.isSubagent {
            self.activeTier = -1
        } else if self.status == .action {
            self.activeTier = 0
        } else if isWorkingNow {
            self.activeTier = 1
        } else if self.status == .error {
            self.activeTier = 2
        } else if unread {
            self.activeTier = 3
        } else if self.queuedCount > 0 {
            self.activeTier = 4
        } else {
            self.activeTier = -1
        }
        self.parentConversationId = summary.parentConversationId ?? summary.trajectoryMetadata?.parentConversationId
        self.nestingDepth = summary.nestingDepth ?? summary.trajectoryMetadata?.nestingDepth ?? 0
        if isSideQ {
            self.isPinned = false
        } else {
            // Proto3 JSON omits default false booleans; treat server annotations.pinned == true as authoritative.
            // Batch reconciliation into CacheManager happens once per list fetch rather than per-item lock.
            self.isPinned = summary.annotations?.pinned == true
        }
        self.isArchived = effectiveArchived
        self.isStarred = summary.annotations?.starred == true
        self.isMuted = isSideQ ? false : (summary.annotations?.muted == true)
        self.currentBranch = summary.currentBranch
        self.pullRequest = summary.pullRequest
        self.isSideQuestion = isSideQ
        self.branchParentId = summary.branchParentId
        self.branchParentTitle = summary.branchParentTitle
        self.forkStepIndex = summary.forkStepIndex
    }
    
    public nonisolated init(
        id: String,
        title: String,
        status: ConversationStatus = .idle,
        stepCount: Int = 0,
        workspaceName: String = "workspace",
        projectID: String? = nil,
        workspaceURI: String? = nil,
        isScheduledTask: Bool = false,
        isCloud: Bool = false,
        createdAt: Date? = nil,
        lastModified: Date? = Date(),
        lastUserInputAt: Date? = nil,
        lastUserViewDate: Date? = nil,
        isSubagent: Bool = false,
        isUnread: Bool = false,
        draftProject: ProjectItem? = nil,
        parentConversationId: String? = nil,
        nestingDepth: Int = 0,
        isPinned: Bool = false,
        isArchived: Bool = false,
        isStarred: Bool = false,
        isMuted: Bool = false,
        hasRunningTasks: Bool = false,
        hasRunningSubagents: Bool = false,
        hasSwarm: Bool = false,
        swarmWorkingCount: Int = 0,
        swarmTotalMembers: Int = 0,
        currentBranch: String? = nil,
        pullRequest: GitPullRequestItem? = nil,
        isSideQuestion: Bool = false,
        branchParentId: String? = nil,
        branchParentTitle: String? = nil,
        forkStepIndex: Int? = nil,
        attentionDismissed: Bool = false,
        errorDismissed: Bool = false,
        interactionDismissed: Bool = false,
        proceedDismissed: Bool = false,
        actionKind: String? = nil,
        queuedCount: Int = 0,
        scheduledCount: Int = 0,
        scheduledNextAtMs: Int64? = nil,
        scheduledErrorCount: Int = 0,
        scheduledErrorKind: String? = nil,
        scheduledErrorMessage: String? = nil,
        activeTier: Int = -1,
        repoName: String? = nil,
        environmentKind: String? = nil,
        environmentName: String? = nil,
        remoteControlHost: String? = nil
    ) {
        self.id = id
        self.title = title
        self.status = status
        self.stepCount = stepCount
        self.workspaceName = workspaceName
        self.projectID = projectID ?? draftProject?.rawId
        self.workspaceURI = workspaceURI ?? draftProject?.uri
        self.isScheduledTask = isScheduledTask
        self.isCloud = isCloud || (draftProject?.isCloud == true)
        self.createdAt = createdAt
        self.lastModified = lastModified
        self.lastUserInputAt = lastUserInputAt
        self.lastUserViewDate = lastUserViewDate
        self.isSubagent = isSubagent
        self.isUnread = isSideQuestion ? false : isUnread
        self.draftProject = draftProject
        self.parentConversationId = parentConversationId
        self.nestingDepth = nestingDepth
        self.isPinned = isPinned
        self.isArchived = isArchived
        self.isStarred = isStarred
        self.isMuted = isMuted
        self.hasRunningTasks = hasRunningTasks
        self.hasRunningSubagents = hasRunningSubagents
        self.hasSwarm = hasSwarm
        self.swarmWorkingCount = swarmWorkingCount
        self.swarmTotalMembers = swarmTotalMembers
        self.currentBranch = currentBranch
        self.pullRequest = pullRequest
        self.isSideQuestion = isSideQuestion
        self.branchParentId = branchParentId
        self.branchParentTitle = branchParentTitle
        self.forkStepIndex = forkStepIndex
        self.attentionDismissed = attentionDismissed
        self.errorDismissed = errorDismissed
        self.interactionDismissed = interactionDismissed
        self.proceedDismissed = proceedDismissed
        self.actionKind = actionKind
        self.queuedCount = queuedCount
        self.scheduledCount = scheduledCount
        self.scheduledNextAtMs = scheduledNextAtMs
        self.scheduledErrorCount = scheduledErrorCount
        self.scheduledErrorKind = scheduledErrorKind
        self.scheduledErrorMessage = scheduledErrorMessage
        self.activeTier = (isSideQuestion && activeTier == 3)
            ? (queuedCount > 0 ? 4 : -1)
            : activeTier
        self.repoName = repoName
        self.environmentKind = environmentKind
        self.environmentName = environmentName
        self.remoteControlHost = remoteControlHost
    }
    
    public var effectiveCreatedAt: Date {
        createdAt ?? effectiveLastModified
    }

    /// Authoritative server-side activity timestamp matching Desktop/Web `to(summary)` (`lastModifiedTime ?? createdTime`).
    public var serverLastModified: Date {
        if isDraft { return effectiveLastModified }
        return lastModified ?? createdAt ?? .distantPast
    }

    /// Authoritative server-side last user prompt timestamp matching Desktop/Web `Last Prompt` (`lastUserInputTime ?? lastModifiedTime ?? createdTime`).
    public var serverLastUserInputAt: Date {
        if isDraft { return effectiveLastModified }
        return lastUserInputAt ?? lastModified ?? createdAt ?? .distantPast
    }

    /// Authoritative server-side creation timestamp matching Desktop/Web `creationTime(summary)`.
    public var serverCreatedAt: Date {
        if isDraft { return effectiveCreatedAt }
        return createdAt ?? lastModified ?? .distantPast
    }

    func withFallbackOrderingMetadata(from previous: ConversationItem?) -> ConversationItem {
        guard let previous else { return self }
        var updated = self
        updated.createdAt = createdAt ?? previous.createdAt
        updated.lastUserInputAt = lastUserInputAt ?? previous.lastUserInputAt
        updated.projectID = projectID ?? previous.projectID
        updated.workspaceURI = workspaceURI ?? previous.workspaceURI
        updated.repoName = repoName ?? previous.repoName
        updated.environmentKind = environmentKind ?? previous.environmentKind
        updated.environmentName = environmentName ?? previous.environmentName
        updated.remoteControlHost = remoteControlHost ?? previous.remoteControlHost
        return updated
    }

    public var createdTimeDisplayString: String {
        guard let createdAt, createdAt != .distantPast else { return "" }
        let calendar = Calendar.current
        let loc = AppUILanguage.westernDigitLocale
        if calendar.isDateInToday(createdAt) {
            return createdAt.formatted(Date.FormatStyle(date: .omitted, time: .shortened, locale: loc))
        }
        if calendar.isDate(createdAt, equalTo: Date(), toGranularity: .year) {
            return createdAt.formatted(.dateTime.month(.defaultDigits).day(.defaultDigits).locale(loc))
        }
        return createdAt.formatted(.dateTime.year().month(.defaultDigits).day(.defaultDigits).locale(loc))
    }

    public var effectiveLastModified: Date {
        var newest = lastModified ?? .distantPast
        if let touch = CacheManager.shared.getTouchDate(for: id), touch > newest {
            newest = touch
        }
        if CacheManager.shared.hasDraft(for: id), let draftDate = CacheManager.shared.getDraftDate(for: id), draftDate > newest {
            newest = draftDate
        }
        return newest
    }
    
    public var relativeTimeString: String {
        let date = effectiveLastModified
        guard date != .distantPast else { return "" }
        let diff = Date().timeIntervalSince(date)
        if diff < 60 { return String(localized: "刚刚") }
        if diff < 3600 { return String(localized: "\(Int(diff / 60))分钟前", locale: AppUILanguage.westernDigitLocale) }
        if diff < 86400 { return String(localized: "\(Int(diff / 3600))小时前", locale: AppUILanguage.westernDigitLocale) }
        return String(localized: "\(Int(diff / 86400))天前", locale: AppUILanguage.westernDigitLocale)
    }

    public var normalizedBranchName: String? {
        guard let raw = currentBranch?.trimmingCharacters(in: .whitespacesAndNewlines),
              !raw.isEmpty,
              raw != "HEAD" else {
            return nil
        }
        return raw
    }

    /// Trimmed Remote Control peer machine display name (e.g. "Googlebook"), or nil for local sessions.
    public var normalizedRemoteControlHost: String? {
        guard let raw = remoteControlHost?.trimmingCharacters(in: .whitespacesAndNewlines),
              !raw.isEmpty else {
            return nil
        }
        return raw
    }

    public struct GroupingBucket: Equatable, Sendable {
        public let id: String
        public let title: String
        public let iconName: String
        public let sortRank: Int
    }

    /// Best-effort Git repository name for Desktop-style "Repo" grouping.
    /// Prefers gateway-enriched `repoName` and falls back to parsing `workspaceURI`
    /// (collapsing `<repo>_worktrees/<branch>` to `<repo>` and ignoring cloud sandbox paths).
    public var resolvedRepoName: String? {
        if let explicit = repoName?.trimmingCharacters(in: .whitespacesAndNewlines), !explicit.isEmpty {
            return explicit
        }
        guard let rawURI = workspaceURI?.trimmingCharacters(in: .whitespacesAndNewlines), !rawURI.isEmpty else {
            return nil
        }
        let path: String
        if let parsed = URL(string: rawURI), !parsed.path.isEmpty {
            path = parsed.path(percentEncoded: false)
        } else if rawURI.hasPrefix("file://") {
            path = String(rawURI.dropFirst("file://".count))
        } else {
            path = rawURI
        }
        let trimmedPath = path.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        guard !trimmedPath.isEmpty else { return nil }
        if trimmedPath.hasPrefix("home/antigravity") || trimmedPath.hasPrefix("tmp/") || trimmedPath == "tmp" {
            return nil
        }
        let segments = trimmedPath.split(separator: "/").map(String.init)
        guard let last = segments.last, !last.isEmpty else { return nil }
        if segments.count >= 2 {
            let parent = segments[segments.count - 2]
            if parent.hasSuffix("_worktrees"), parent.count > "_worktrees".count {
                return String(parent.dropLast("_worktrees".count))
            }
        }
        return last
    }

    public var resolvedRepoBucket: GroupingBucket {
        if let repo = resolvedRepoName {
            return GroupingBucket(
                id: "repo:\(repo.lowercased())",
                title: repo,
                iconName: "arrow.triangle.branch",
                sortRank: 0
            )
        }
        return GroupingBucket(
            id: "repo:__none__",
            title: String(localized: "无关联仓库"),
            iconName: "bubble.left",
            sortRank: 1
        )
    }

    public var resolvedEnvironmentBucket: GroupingBucket {
        let kind = environmentKind?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() ?? ""
        let explicitName = environmentName?.trimmingCharacters(in: .whitespacesAndNewlines)
        let nonEmptyName = (explicitName?.isEmpty == false) ? explicitName : nil

        if !kind.isEmpty {
            switch kind {
            case "local":
                let localized = (nonEmptyName == nil || nonEmptyName?.caseInsensitiveCompare("local") == .orderedSame)
                    ? String(localized: "本地")
                    : nonEmptyName!
                return GroupingBucket(
                    id: "env:local",
                    title: localized,
                    iconName: "desktopcomputer",
                    sortRank: 0
                )
            case "worktree":
                let localized = (nonEmptyName == nil || nonEmptyName?.caseInsensitiveCompare("worktree") == .orderedSame)
                    ? String(localized: "Worktree")
                    : nonEmptyName!
                return GroupingBucket(
                    id: "env:worktree",
                    title: localized,
                    iconName: "arrow.triangle.branch",
                    sortRank: 1
                )
            case "cloud":
                let localized = (nonEmptyName == nil || nonEmptyName?.caseInsensitiveCompare("cloud") == .orderedSame)
                    ? String(localized: "云端")
                    : nonEmptyName!
                return GroupingBucket(
                    id: "env:cloud",
                    title: localized,
                    iconName: "icloud",
                    sortRank: 2
                )
            case "remote":
                let label = nonEmptyName ?? String(localized: "远程")
                return GroupingBucket(
                    id: "env:remote:\(label.lowercased())",
                    title: label,
                    iconName: "server.rack",
                    sortRank: 3
                )
            case "remote_control":
                let label = nonEmptyName ?? normalizedRemoteControlHost ?? String(localized: "远程")
                return GroupingBucket(
                    id: "env:remote_control:\(label.lowercased())",
                    title: label,
                    iconName: "laptopcomputer",
                    sortRank: 3
                )
            case "scheduled":
                let localized = (nonEmptyName == nil || nonEmptyName?.caseInsensitiveCompare("scheduled") == .orderedSame)
                    ? String(localized: "定时任务")
                    : nonEmptyName!
                return GroupingBucket(
                    id: "env:scheduled",
                    title: localized,
                    iconName: "clock.arrow.circlepath",
                    sortRank: 4
                )
            default:
                let label = nonEmptyName ?? kind
                return GroupingBucket(
                    id: "env:\(kind):\(label.lowercased())",
                    title: label,
                    iconName: "terminal",
                    sortRank: 5
                )
            }
        }

        // Backward-compatible fallback when connected to older gateways.
        if isScheduledTask {
            return GroupingBucket(
                id: "env:scheduled",
                title: String(localized: "定时任务"),
                iconName: "clock.arrow.circlepath",
                sortRank: 4
            )
        }
        if isCloud {
            return GroupingBucket(
                id: "env:cloud",
                title: String(localized: "云端"),
                iconName: "icloud",
                sortRank: 2
            )
        }
        if let uri = workspaceURI {
            let lowerURI = uri.lowercased()
            if lowerURI.hasPrefix("vscode-remote://") {
                let stripped = String(uri.dropFirst("vscode-remote://".count))
                let authority = stripped.split(separator: "/").first.map(String.init) ?? ""
                let decoded = authority.removingPercentEncoding ?? authority
                let host = decoded.components(separatedBy: "+").last?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
                let label = host.isEmpty ? String(localized: "远程") : host
                return GroupingBucket(
                    id: "env:remote:\(label.lowercased())",
                    title: label,
                    iconName: "server.rack",
                    sortRank: 3
                )
            }
            if lowerURI.hasPrefix("ssh://") {
                let stripped = String(uri.dropFirst("ssh://".count))
                let authority = stripped.split(separator: "/").first.map(String.init) ?? ""
                let host = authority.components(separatedBy: "@").last?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
                let label = host.isEmpty ? String(localized: "远程") : host
                return GroupingBucket(
                    id: "env:remote:\(label.lowercased())",
                    title: label,
                    iconName: "server.rack",
                    sortRank: 3
                )
            }
        }
        return GroupingBucket(
            id: "env:local",
            title: String(localized: "本地"),
            iconName: "desktopcomputer",
            sortRank: 0
        )
    }

    public var resolvedStatusBucket: GroupingBucket {
        if status.needsAction {
            return GroupingBucket(
                id: "status:action",
                title: String(localized: "待处理"),
                iconName: "hand.raised.fill",
                sortRank: 0
            )
        }
        if isWorking {
            return GroupingBucket(
                id: "status:running",
                title: String(localized: "运行中"),
                iconName: "bolt.circle.fill",
                sortRank: 1
            )
        }
        if status.isError {
            return GroupingBucket(
                id: "status:error",
                title: String(localized: "异常"),
                iconName: "exclamationmark.triangle.fill",
                sortRank: 2
            )
        }
        if isUnread {
            return GroupingBucket(
                id: "status:unread",
                title: String(localized: "未读"),
                iconName: "circle.fill",
                sortRank: 3
            )
        }
        if status.isCancelled {
            return GroupingBucket(
                id: "status:cancelled",
                title: String(localized: "已取消"),
                iconName: "stop.circle",
                sortRank: 4
            )
        }
        return GroupingBucket(
            id: "status:completed",
            title: String(localized: "已完成"),
            iconName: "checkmark.circle",
            sortRank: 5
        )
    }
}

public struct LocalDraftSession: Codable, Sendable, Identifiable, Hashable {
    public let id: String
    public let project: ProjectItem
    public var draftText: String
    public var draftImages: [Data]
    public var draftSlashCommands: [SlashCommandOption]
    public var createdAt: Date
    public var updatedAt: Date
    
    enum CodingKeys: String, CodingKey {
        case id
        case project
        case draftText
        case draftImages
        case draftSlashCommands
        case createdAt
        case updatedAt
    }
    
    public init(
        id: String = "local_draft_\(UUID().uuidString)",
        project: ProjectItem,
        draftText: String = "",
        draftImages: [Data] = [],
        draftSlashCommands: [SlashCommandOption] = [],
        createdAt: Date = Date(),
        updatedAt: Date = Date()
    ) {
        self.id = id
        self.project = project
        self.draftText = draftText
        self.draftImages = draftImages
        self.draftSlashCommands = draftSlashCommands
        self.createdAt = createdAt
        self.updatedAt = updatedAt
    }
    
    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        self.id = try container.decode(String.self, forKey: .id)
        self.project = try container.decode(ProjectItem.self, forKey: .project)
        self.draftText = try container.decodeIfPresent(String.self, forKey: .draftText) ?? ""
        self.draftImages = try container.decodeIfPresent([Data].self, forKey: .draftImages) ?? []
        self.draftSlashCommands = try container.decodeIfPresent([SlashCommandOption].self, forKey: .draftSlashCommands) ?? []
        self.createdAt = try container.decodeIfPresent(Date.self, forKey: .createdAt) ?? Date()
        self.updatedAt = try container.decodeIfPresent(Date.self, forKey: .updatedAt) ?? Date()
    }
    
    public func encode(to encoder: Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        try container.encode(id, forKey: .id)
        try container.encode(project, forKey: .project)
        try container.encode(draftText, forKey: .draftText)
        try container.encode(draftImages, forKey: .draftImages)
        if !draftSlashCommands.isEmpty {
            try container.encode(draftSlashCommands, forKey: .draftSlashCommands)
        }
        try container.encode(createdAt, forKey: .createdAt)
        try container.encode(updatedAt, forKey: .updatedAt)
    }
    
    /// Strips raw internal Antigravity Lexical mention sentinel tokens (`@contextScopeItemMention`)
    /// and returns the first non-empty cleaned line suitable for a draft title.
    public nonisolated static func sanitizedDraftTitleLine(from rawText: String) -> String {
        let normalized = rawText.replacingOccurrences(of: "\r\n", with: "\n")
        for rawLine in normalized.components(separatedBy: .newlines) {
            let cleaned = stripRawContextMentionTokens(from: rawLine)
            if !cleaned.isEmpty {
                return cleaned
            }
        }
        return ""
    }

    private nonisolated static func stripRawContextMentionTokens(from line: String) -> String {
        let needle = "@contextscopeitemmention"
        guard line.lowercased().contains(needle) else {
            return line.trimmingCharacters(in: .whitespacesAndNewlines)
        }
        let scalars = Array(line.unicodeScalars)
        let lowerScalars = Array(line.lowercased().unicodeScalars)
        let needleScalars = Array(needle.unicodeScalars)
        guard scalars.count == lowerScalars.count else {
            let stripped = line.replacingOccurrences(
                of: #"(?i)(?<![A-Za-z0-9_])@contextScopeItemMention(?![A-Za-z0-9_-])"#,
                with: "",
                options: .regularExpression
            )
            return stripped
                .components(separatedBy: .whitespacesAndNewlines)
                .filter { !$0.isEmpty }
                .joined(separator: " ")
        }
        func isWordASCII(_ s: UnicodeScalar) -> Bool {
            let v = s.value
            return (v >= 97 && v <= 122) || (v >= 65 && v <= 90) || (v >= 48 && v <= 57) || v == 95
        }
        var kept: [UnicodeScalar] = []
        kept.reserveCapacity(scalars.count)
        var i = 0
        let n = scalars.count
        let m = needleScalars.count
        while i < n {
            if i + m <= n {
                var matched = true
                for j in 0..<m where lowerScalars[i + j] != needleScalars[j] {
                    matched = false
                    break
                }
                if matched {
                    let leadOK = (i == 0) || !isWordASCII(scalars[i - 1])
                    let trailOK = (i + m == n) || !(isWordASCII(scalars[i + m]) || scalars[i + m].value == 45)
                    if leadOK && trailOK {
                        i += m
                        continue
                    }
                }
            }
            kept.append(scalars[i])
            i += 1
        }
        let rebuilt = String(String.UnicodeScalarView(kept))
        return rebuilt
            .components(separatedBy: .whitespacesAndNewlines)
            .filter { !$0.isEmpty }
            .joined(separator: " ")
    }

    public func toConversationItem() -> ConversationItem {
        let firstLine = Self.sanitizedDraftTitleLine(from: draftText)
        let hasImages = !draftImages.isEmpty || CacheManager.shared.hasDraftImages(for: id)
        let hasFiles = DraftFileStore.shared.hasFiles(for: id)
        let isRecording = AudioRecorderManager.shared.isRecording && AudioRecorderManager.shared.currentCascadeId == id
        let isPure = project.isPureChat
        let displayTitle: String
        if !firstLine.isEmpty {
            displayTitle = firstLine
        } else if isRecording {
            displayTitle = isPure ? String(localized: "[录音中] 新对话") : String(localized: "[录音中] \(project.name)")
        } else if hasImages {
            displayTitle = isPure ? String(localized: "[图片] 新对话") : String(localized: "[图片] \(project.name)")
        } else if hasFiles {
            displayTitle = isPure ? String(localized: "[文件] 新对话") : String(localized: "[文件] \(project.name)")
        } else {
            displayTitle = isPure ? (project.isCloud ? String(localized: "云端对话") : String(localized: "新对话")) : project.name
        }
        return ConversationItem(
            id: id,
            title: displayTitle,
            status: .idle,
            stepCount: 0,
            workspaceName: isPure ? "Chat" : project.name,
            isCloud: project.isCloud,
            createdAt: createdAt,
            lastModified: updatedAt,
            isSubagent: false,
            isUnread: false,
            draftProject: project
        )
    }
}
