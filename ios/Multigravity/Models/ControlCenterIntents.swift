import AppIntents
import Foundation

// MARK: - Multi-Host Entity for iOS 18+ Control Center & Lock Screen Controls

/// Lightweight, non-secret host selector backed by `QuotaWidgetStore.shared.loadGatewayHosts()`.
/// Allows users with multiple paired Multigravity gateways to optionally pin a Lock Screen or
/// Control Center button to a specific host (`?gw=<gw>`) while defaulting to the currently active host.
@available(iOS 18.0, *)
nonisolated public struct ControlGatewayHostEntity: AppEntity, Hashable, Sendable {
    public static let currentHostID = "__current__"

    public static var typeDisplayRepresentation: TypeDisplayRepresentation {
        TypeDisplayRepresentation(name: "主机")
    }

    public static var defaultQuery = ControlGatewayHostQuery()

    public let id: String
    public let gatewayId: String
    public let displayName: String
    public let platform: String?

    public init(id: String, gatewayId: String, displayName: String, platform: String? = nil) {
        self.id = id
        self.gatewayId = gatewayId
        self.displayName = displayName
        self.platform = platform
    }

    public static var currentHost: ControlGatewayHostEntity {
        ControlGatewayHostEntity(
            id: currentHostID,
            gatewayId: "",
            displayName: String(localized: "当前主机"),
            platform: nil
        )
    }

    public var isCurrentHost: Bool {
        id == Self.currentHostID || gatewayId.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    public var effectiveGatewayId: String {
        isCurrentHost ? "" : gatewayId.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    public var displayRepresentation: DisplayRepresentation {
        if isCurrentHost {
            return DisplayRepresentation(
                title: LocalizedStringResource("当前主机"),
                image: .init(systemName: "arrow.trianglehead.2.clockwise")
            )
        }
        let icon: String
        switch platform?.lowercased() {
        case "windows", "win":
            icon = "pc"
        case "linux":
            icon = "server.rack"
        case "darwin", "macos", "mac":
            icon = "desktopcomputer"
        default:
            icon = "laptopcomputer"
        }
        return DisplayRepresentation(
            title: "\(displayName)",
            image: .init(systemName: icon)
        )
    }
}

@available(iOS 18.0, *)
nonisolated public struct ControlGatewayHostQuery: EntityQuery {
    public init() {}

    public func entities(for identifiers: [ControlGatewayHostEntity.ID]) async throws -> [ControlGatewayHostEntity] {
        let hosts = QuotaWidgetStore.shared.loadGatewayHosts()
        let byRoutingId = Dictionary(uniqueKeysWithValues: hosts.map { ($0.routingGatewayId, $0) })
        let byProfileId = Dictionary(uniqueKeysWithValues: hosts.map { ($0.id, $0) })

        return identifiers.compactMap { identifier in
            if identifier == ControlGatewayHostEntity.currentHostID {
                return .currentHost
            }
            if let matched = byRoutingId[identifier] ?? byProfileId[identifier] {
                return ControlGatewayHostEntity(
                    id: matched.routingGatewayId,
                    gatewayId: matched.routingGatewayId,
                    displayName: matched.displayName,
                    platform: matched.platform
                )
            }
            return nil
        }
    }

    public func suggestedEntities() async throws -> [ControlGatewayHostEntity] {
        let hosts = QuotaWidgetStore.shared.loadGatewayHosts()
        var out: [ControlGatewayHostEntity] = [.currentHost]
        for host in hosts {
            out.append(
                ControlGatewayHostEntity(
                    id: host.routingGatewayId,
                    gatewayId: host.routingGatewayId,
                    displayName: host.displayName,
                    platform: host.platform
                )
            )
        }
        return out
    }

    public func defaultResult() async -> ControlGatewayHostEntity? {
        .currentHost
    }
}

@available(iOS 18.0, *)
nonisolated public struct ControlHostConfigurationIntent: ControlConfigurationIntent {
    public static let title: LocalizedStringResource = "选择目标主机"
    public static let description = IntentDescription("指定控制按钮要切换的目标主机，默认跟随当前活跃主机。")

    @Parameter(title: "主机")
    public var host: ControlGatewayHostEntity?

    public init() {
        self.host = .currentHost
    }

    public init(host: ControlGatewayHostEntity?) {
        self.host = host
    }
}

// MARK: - Foreground Action Intents (Shared between Multigravity and ActivityExtension)

nonisolated public struct OpenPendingApprovalsControlIntent: AppIntent {
    public static let title: LocalizedStringResource = "打开待审批"
    public static let description = IntentDescription("打开 Multigravity 并直达下一条等待确认的 Agent 审批操作。")
    public static let openAppWhenRun: Bool = true
    public static var authenticationPolicy: IntentAuthenticationPolicy { .requiresAuthentication }

    @Parameter(title: "Gateway ID", default: "")
    public var gatewayId: String

    public init() {
        self.gatewayId = ""
    }

    public init(gatewayId: String = "") {
        self.gatewayId = gatewayId
    }

    @MainActor
    public func perform() async throws -> some IntentResult {
        #if !ACTIVITY_EXTENSION
        let url = ControlDeepLinkPolicy.deepLinkURL(
            for: .pendingApproval,
            gatewayId: gatewayId
        )
        PushNotificationManager.shared.route(.deepLink(url))
        #endif
        return .result()
    }
}

nonisolated public struct NewChatControlIntent: AppIntent {
    public static let title: LocalizedStringResource = "快速新建对话"
    public static let description = IntentDescription("打开 Multigravity 输入框，按默认工作区发起新对话或快捷指令。")
    public static let openAppWhenRun: Bool = true
    public static var authenticationPolicy: IntentAuthenticationPolicy { .requiresAuthentication }

    @Parameter(title: "Gateway ID", default: "")
    public var gatewayId: String

    @Parameter(title: "使用默认工作区", default: true)
    public var useDefaultWorkspace: Bool

    @Parameter(title: "打开后直接开始听写", default: false)
    public var startDictation: Bool

    public init() {
        self.gatewayId = ""
        self.useDefaultWorkspace = true
        self.startDictation = false
    }

    public init(gatewayId: String = "", useDefaultWorkspace: Bool = true, startDictation: Bool = false) {
        self.gatewayId = gatewayId
        self.useDefaultWorkspace = useDefaultWorkspace
        self.startDictation = startDictation
    }

    @MainActor
    public func perform() async throws -> some IntentResult {
        #if !ACTIVITY_EXTENSION
        let url = ControlDeepLinkPolicy.deepLinkURL(
            for: .newChat,
            gatewayId: gatewayId,
            newChatTarget: useDefaultWorkspace ? .defaultWorkspace : .pureChat,
            newChatAction: startDictation ? .dictate : nil
        )
        PushNotificationManager.shared.route(.deepLink(url))
        #endif
        return .result()
    }
}

nonisolated public struct OpenActiveSessionControlIntent: AppIntent {
    public static let title: LocalizedStringResource = "打开活跃会话"
    public static let description = IntentDescription("打开 Multigravity 并直达当前运行中或最近活跃的 Agent 会话。")
    public static let openAppWhenRun: Bool = true
    public static var authenticationPolicy: IntentAuthenticationPolicy { .requiresAuthentication }

    @Parameter(title: "Gateway ID", default: "")
    public var gatewayId: String

    public init() {
        self.gatewayId = ""
    }

    public init(gatewayId: String = "") {
        self.gatewayId = gatewayId
    }

    @MainActor
    public func perform() async throws -> some IntentResult {
        #if !ACTIVITY_EXTENSION
        let url = ControlDeepLinkPolicy.deepLinkURL(
            for: .activeSession,
            gatewayId: gatewayId
        )
        PushNotificationManager.shared.route(.deepLink(url))
        #endif
        return .result()
    }
}

nonisolated public struct OpenQuotaOverviewControlIntent: AppIntent {
    public static let title: LocalizedStringResource = "查看额度概览"
    public static let description = IntentDescription("打开 Multigravity 账户与 5 小时 / 7 天额度监控面板。")
    public static let openAppWhenRun: Bool = true
    public static var authenticationPolicy: IntentAuthenticationPolicy { .requiresAuthentication }

    @Parameter(title: "Gateway ID", default: "")
    public var gatewayId: String

    public init() {
        self.gatewayId = ""
    }

    public init(gatewayId: String = "") {
        self.gatewayId = gatewayId
    }

    @MainActor
    public func perform() async throws -> some IntentResult {
        #if !ACTIVITY_EXTENSION
        let url = ControlDeepLinkPolicy.deepLinkURL(
            for: .quotaOverview,
            gatewayId: gatewayId
        )
        PushNotificationManager.shared.route(.deepLink(url))
        #endif
        return .result()
    }
}

nonisolated public struct OpenNotificationCenterControlIntent: AppIntent {
    public static let title: LocalizedStringResource = "打开通知中心"
    public static let description = IntentDescription("打开 Multigravity 并直达通知中心查看最新未读提醒。")
    public static let openAppWhenRun: Bool = true
    public static var authenticationPolicy: IntentAuthenticationPolicy { .requiresAuthentication }

    @Parameter(title: "Gateway ID", default: "")
    public var gatewayId: String

    public init() {
        self.gatewayId = ""
    }

    public init(gatewayId: String = "") {
        self.gatewayId = gatewayId
    }

    @MainActor
    public func perform() async throws -> some IntentResult {
        #if !ACTIVITY_EXTENSION
        let url = ControlDeepLinkPolicy.deepLinkURL(
            for: .notificationCenter,
            gatewayId: gatewayId
        )
        PushNotificationManager.shared.route(.deepLink(url))
        #endif
        return .result()
    }
}
