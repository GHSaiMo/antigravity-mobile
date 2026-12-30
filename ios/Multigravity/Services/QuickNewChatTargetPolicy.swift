import Foundation

/// Pure resolution policy for Home Quick New Chat default targets (shared by the
/// Home bottom-bar New Chat capsule, the optional floating `+` button, and Settings).
public enum QuickNewChatTargetPolicy {
    /// Sentinel persisted into `lastUsedQuickNewWorkspaceURI` when the user most recently
    /// started a Pure Chat (standalone) session under `.lastUsed` mode.
    public static let pureChatSentinel = "__pure_chat__"

    public enum Mode: String, Sendable, Equatable {
        case workspace = "workspace"
        case lastUsed = "last_used"
        case pureChat = "pure_chat"
        case picker = "picker"
    }

    public struct Candidate: Sendable, Equatable {
        public let id: String
        public let uri: String
        public let rawId: String?
        public let name: String
        public let displayName: String
        public let isPureChat: Bool
        public let isCloud: Bool
        public let archived: Bool

        public init(
            id: String,
            uri: String,
            rawId: String? = nil,
            name: String,
            displayName: String? = nil,
            isPureChat: Bool = false,
            isCloud: Bool = false,
            archived: Bool = false
        ) {
            self.id = id
            self.uri = uri
            self.rawId = rawId
            self.name = name
            self.displayName = displayName ?? name
            self.isPureChat = isPureChat
            self.isCloud = isCloud
            self.archived = archived
        }
    }

    public enum ResolvedTarget: Sendable, Equatable {
        case picker
        case pureChat
        case workspace(id: String, displayName: String)
        case none
    }

    public struct RecordedLastUsed: Sendable, Equatable {
        public let uri: String
        public let name: String
    }

    /// Computes what to persist when a user starts or switches a draft into `candidate`.
    /// Returns `nil` for cloud or archived entries which should not overwrite last-used memory.
    public static func recordLastUsed(for candidate: Candidate) -> RecordedLastUsed? {
        if candidate.isPureChat {
            return RecordedLastUsed(uri: pureChatSentinel, name: "")
        }
        guard !candidate.isCloud && !candidate.archived else { return nil }
        let key = !candidate.uri.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            ? candidate.uri
            : (candidate.rawId ?? "")
        let cleanName = candidate.name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !key.isEmpty || !cleanName.isEmpty else { return nil }
        return RecordedLastUsed(uri: key, name: cleanName)
    }

    public static func matchWorkspace(
        uriOrId: String,
        name: String,
        in candidates: [Candidate]
    ) -> Candidate? {
        let cleanKey = uriOrId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard cleanKey != pureChatSentinel else { return nil }
        let cleanName = name.trimmingCharacters(in: .whitespacesAndNewlines)
        let workspaceOnly = candidates.filter { !$0.isPureChat && !$0.isCloud && !$0.archived }
        if !cleanKey.isEmpty {
            if let exact = workspaceOnly.first(where: {
                $0.uri == cleanKey || $0.rawId == cleanKey || $0.id == cleanKey
            }) {
                return exact
            }
        }
        if !cleanName.isEmpty {
            let nameMatches = workspaceOnly.filter {
                $0.name.caseInsensitiveCompare(cleanName) == .orderedSame
                    || $0.displayName.caseInsensitiveCompare(cleanName) == .orderedSame
            }
            if nameMatches.count == 1, let unique = nameMatches.first {
                return unique
            }
        }
        return nil
    }

    public static func resolveTarget(
        mode: Mode,
        selectedWorkspaceURI: String,
        selectedWorkspaceName: String,
        lastUsedURI: String,
        lastUsedName: String,
        candidates: [Candidate]
    ) -> ResolvedTarget {
        let workspaceOnly = candidates.filter { !$0.isPureChat && !$0.isCloud && !$0.archived }
        switch mode {
        case .picker:
            return .picker
        case .pureChat:
            return .pureChat
        case .lastUsed:
            if lastUsedURI.trimmingCharacters(in: .whitespacesAndNewlines) == pureChatSentinel {
                return .pureChat
            }
            if let matched = matchWorkspace(uriOrId: lastUsedURI, name: lastUsedName, in: workspaceOnly) {
                return .workspace(id: matched.id, displayName: matched.displayName)
            }
            if let first = workspaceOnly.first {
                return .workspace(id: first.id, displayName: first.displayName)
            }
            return .none
        case .workspace:
            let savedKey = selectedWorkspaceURI.trimmingCharacters(in: .whitespacesAndNewlines)
            let savedName = selectedWorkspaceName.trimmingCharacters(in: .whitespacesAndNewlines)
            if !savedKey.isEmpty || !savedName.isEmpty {
                if let matched = matchWorkspace(uriOrId: savedKey, name: savedName, in: workspaceOnly) {
                    return .workspace(id: matched.id, displayName: matched.displayName)
                }
            }
            if let last = matchWorkspace(uriOrId: lastUsedURI, name: lastUsedName, in: workspaceOnly) {
                return .workspace(id: last.id, displayName: last.displayName)
            }
            if let first = workspaceOnly.first {
                return .workspace(id: first.id, displayName: first.displayName)
            }
            return .none
        }
    }

    /// Subtitle displayed on the second line of the Home bottom-center New Chat capsule.
    /// Returns `nil` when mode is `.picker` or no target is available (collapses cleanly to 1 line).
    public static func bottomButtonSubtitle(
        resolved: ResolvedTarget,
        pureChatLabel: String
    ) -> String? {
        switch resolved {
        case .picker, .none:
            return nil
        case .pureChat:
            return pureChatLabel
        case .workspace(_, let displayName):
            let trimmed = displayName.trimmingCharacters(in: .whitespacesAndNewlines)
            return trimmed.isEmpty ? nil : trimmed
        }
    }
}
