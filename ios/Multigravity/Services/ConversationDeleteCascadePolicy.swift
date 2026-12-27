import Foundation

/// Lightweight snapshot of a conversation node used to compute `/btw` cascade-delete impact.
public nonisolated struct ConversationDeleteCascadeNode: Equatable, Sendable {
    public let id: String
    public let isSideQuestion: Bool
    public let branchParentId: String?
    public let isWorking: Bool

    public init(id: String, isSideQuestion: Bool, branchParentId: String?, isWorking: Bool) {
        self.id = id
        self.isSideQuestion = isSideQuestion
        self.branchParentId = branchParentId
        self.isWorking = isWorking
    }
}

/// Summary of `/btw` side-question branches that upstream Antigravity LS will cascade-delete
/// when their ancestor conversation is deleted.
public nonisolated struct ConversationDeleteCascadeImpact: Equatable, Sendable {
    public let descendantIds: [String]
    public let runningCount: Int

    public var totalCount: Int { descendantIds.count }
    public var hasSideBranches: Bool { !descendantIds.isEmpty }

    public static let none = ConversationDeleteCascadeImpact(descendantIds: [], runningCount: 0)

    public init(descendantIds: [String], runningCount: Int) {
        self.descendantIds = descendantIds
        self.runningCount = runningCount
    }
}

/// Computes direct and nested `/btw` side-question descendants attached to a target conversation.
public nonisolated enum ConversationDeleteCascadePolicy {
    public static func impact(
        for targetId: String,
        in nodes: [ConversationDeleteCascadeNode]
    ) -> ConversationDeleteCascadeImpact {
        let rootId = targetId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !rootId.isEmpty, !nodes.isEmpty else { return .none }

        var childrenByParent: [String: [ConversationDeleteCascadeNode]] = [:]
        for node in nodes {
            guard node.isSideQuestion else { continue }
            let nodeId = node.id.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !nodeId.isEmpty, nodeId != rootId else { continue }
            let parentId = (node.branchParentId ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            guard !parentId.isEmpty else { continue }
            childrenByParent[parentId, default: []].append(node)
        }

        guard childrenByParent[rootId] != nil else { return .none }

        var visited: Set<String> = [rootId]
        var queue: [String] = [rootId]
        var cursor = 0
        var descendantIds: [String] = []
        var runningCount = 0

        while cursor < queue.count {
            let current = queue[cursor]
            cursor += 1
            guard let children = childrenByParent[current] else { continue }
            for child in children {
                let childId = child.id.trimmingCharacters(in: .whitespacesAndNewlines)
                guard !childId.isEmpty, visited.insert(childId).inserted else { continue }
                descendantIds.append(childId)
                if child.isWorking {
                    runningCount += 1
                }
                queue.append(childId)
            }
        }

        return ConversationDeleteCascadeImpact(
            descendantIds: descendantIds,
            runningCount: runningCount
        )
    }
}
