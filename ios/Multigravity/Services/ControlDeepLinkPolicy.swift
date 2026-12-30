import Foundation

/// Canonical deep-link routing & target-selection policy shared between the main iOS app
/// and iOS 18+ Lock Screen / Control Center `ControlWidget` actions.
public nonisolated enum ControlRouteAction: String, Equatable, Hashable, Sendable {
    case pendingApproval = "pending-approval"
    case newChat = "new-chat"
    case activeSession = "active-session"
    case quotaOverview = "quota"
    case notificationCenter = "notification-center"
}

public nonisolated enum ControlNewChatTarget: String, Equatable, Hashable, Sendable {
    case defaultWorkspace = "default"
    case pureChat = "pure-chat"
    case picker = "picker"

    public static func parse(_ raw: String?) -> ControlNewChatTarget? {
        guard let normalized = raw?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased(),
              !normalized.isEmpty else {
            return nil
        }
        switch normalized {
        case "default", "workspace", "default-workspace":
            return .defaultWorkspace
        case "pure-chat", "purechat", "chat":
            return .pureChat
        case "picker", "choose", "select":
            return .picker
        default:
            return nil
        }
    }
}

public nonisolated enum ControlNewChatAction: String, Equatable, Hashable, Sendable {
    case dictate = "dictate"

    public static func parse(_ raw: String?) -> ControlNewChatAction? {
        guard let normalized = raw?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased(),
              !normalized.isEmpty else {
            return nil
        }
        switch normalized {
        case "dictate", "dictation", "voice":
            return .dictate
        default:
            return nil
        }
    }
}

public nonisolated enum ParsedControlRoute: Equatable, Hashable, Sendable {
    case pendingApproval(gatewayId: String?)
    case activeSession(gatewayId: String?)
    case notificationCenter(gatewayId: String?)
}

public nonisolated struct ControlSessionCandidate: Equatable, Hashable, Sendable {
    public let id: String
    public let needsAction: Bool
    public let isWorking: Bool
    public let isArchived: Bool
    public let isSubagent: Bool
    public let isSideQuestion: Bool
    public let isDraft: Bool
    public let lastModified: Date?

    public init(
        id: String,
        needsAction: Bool,
        isWorking: Bool,
        isArchived: Bool = false,
        isSubagent: Bool = false,
        isSideQuestion: Bool = false,
        isDraft: Bool = false,
        lastModified: Date? = nil
    ) {
        self.id = id
        self.needsAction = needsAction
        self.isWorking = isWorking
        self.isArchived = isArchived
        self.isSubagent = isSubagent
        self.isSideQuestion = isSideQuestion
        self.isDraft = isDraft
        self.lastModified = lastModified
    }

    public var isRoutable: Bool {
        let trimmed = id.trimmingCharacters(in: .whitespacesAndNewlines)
        return !trimmed.isEmpty
            && !isArchived
            && !isSubagent
            && !isSideQuestion
            && !isDraft
    }
}

public nonisolated enum ControlDeepLinkPolicy {
    public static let supportedSchemes: Set<String> = ["multigravity", "antigravity", "agy"]

    public static func normalizeGatewayId(_ raw: String?) -> String? {
        guard let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines),
              !trimmed.isEmpty else {
            return nil
        }
        return trimmed
    }

    /// Builds a canonical `multigravity://` URL for Control Center / Lock Screen controls and Shortcuts.
    public static func deepLinkURL(
        for action: ControlRouteAction,
        gatewayId: String? = nil,
        newChatTarget: ControlNewChatTarget? = nil,
        newChatAction: ControlNewChatAction? = nil
    ) -> URL {
        var components = URLComponents()
        components.scheme = "multigravity"
        components.host = action.rawValue

        var queryItems: [URLQueryItem] = []
        if action == .newChat, let newChatTarget {
            queryItems.append(URLQueryItem(name: "target", value: newChatTarget.rawValue))
        }
        if action == .newChat, let newChatAction {
            queryItems.append(URLQueryItem(name: "action", value: newChatAction.rawValue))
        }
        if let cleanGw = normalizeGatewayId(gatewayId) {
            queryItems.append(URLQueryItem(name: "gw", value: cleanGw))
        }
        if !queryItems.isEmpty {
            components.queryItems = queryItems
        }
        return components.url ?? URL(string: "multigravity://\(action.rawValue)")!
    }

    /// Parses semantic control routes (`pending-approval`, `active-session`) from incoming deep-link URLs.
    public static func parseControlRoute(from url: URL) -> ParsedControlRoute? {
        guard let scheme = url.scheme?.lowercased(),
              supportedSchemes.contains(scheme),
              let host = url.host?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased(),
              !host.isEmpty else {
            return nil
        }
        let gw = extractGatewayId(from: url)
        switch host {
        case "pending-approval", "pending-approvals", "approvals", "approval", "next-approval":
            return .pendingApproval(gatewayId: gw)
        case "active-session", "active", "latest-session", "current-session":
            return .activeSession(gatewayId: gw)
        case "notification-center", "notifications", "notification", "alerts", "inbox":
            return .notificationCenter(gatewayId: gw)
        default:
            return nil
        }
    }

    public static func extractGatewayId(from url: URL) -> String? {
        guard let items = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems else {
            return nil
        }
        let raw = items.first(where: { $0.name == "gw" || $0.name == "gatewayId" })?.value
        return normalizeGatewayId(raw)
    }

    public static func parseNewChatTarget(from url: URL) -> ControlNewChatTarget? {
        guard let items = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems else {
            return nil
        }
        let raw = items.first(where: { $0.name == "target" })?.value
        return ControlNewChatTarget.parse(raw)
    }

    public static func parseNewChatAction(from url: URL) -> ControlNewChatAction? {
        guard let items = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems else {
            return nil
        }
        let raw = items.first(where: { $0.name == "action" })?.value
        return ControlNewChatAction.parse(raw)
    }

    /// Picks the highest-priority waiting approval conversation (most recently modified first, stable ID tie-break).
    public static func selectNextPendingApprovalId(from candidates: [ControlSessionCandidate]) -> String? {
        candidates
            .filter { $0.isRoutable && $0.needsAction }
            .sorted { lhs, rhs in
                let lDate = lhs.lastModified ?? .distantPast
                let rDate = rhs.lastModified ?? .distantPast
                if lDate != rDate {
                    return lDate > rDate
                }
                return lhs.id < rhs.id
            }
            .first?
            .id
    }

    /// Picks the best active session to open:
    /// 1) Currently running / executing background tasks,
    /// 2) Waiting for user approval (still an active session),
    /// 3) Most recently modified non-archived conversation.
    public static func selectActiveSessionId(from candidates: [ControlSessionCandidate]) -> String? {
        candidates
            .filter(\.isRoutable)
            .sorted { lhs, rhs in
                let lRank = activeSessionRank(lhs)
                let rRank = activeSessionRank(rhs)
                if lRank != rRank {
                    return lRank < rRank
                }
                let lDate = lhs.lastModified ?? .distantPast
                let rDate = rhs.lastModified ?? .distantPast
                if lDate != rDate {
                    return lDate > rDate
                }
                return lhs.id < rhs.id
            }
            .first?
            .id
    }

    /// Returns true if the candidate list already contains an actively running or waiting-approval session.
    public static func hasLiveActiveSession(in candidates: [ControlSessionCandidate]) -> Bool {
        candidates.contains { $0.isRoutable && ($0.isWorking || $0.needsAction) }
    }

    private static func activeSessionRank(_ item: ControlSessionCandidate) -> Int {
        if item.isWorking { return 0 }
        if item.needsAction { return 1 }
        return 2
    }
}
