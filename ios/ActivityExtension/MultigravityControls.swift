import AppIntents
import Foundation
import SwiftUI
import WidgetKit

// MARK: - Shared Host Resolution Helper (Zero Network I/O, Reads App Group Cache Only)

@available(iOS 18.0, *)
private struct ResolvedControlHostContext: Sendable {
    let gatewayId: String
    let pinnedHostLabel: String?
    let matchesActiveSnapshot: Bool
    let isPaired: Bool

    static func resolve(for configuration: ControlHostConfigurationIntent) -> ResolvedControlHostContext {
        let config = QuotaWidgetStore.shared.loadConfig()
        let hosts = QuotaWidgetStore.shared.loadGatewayHosts()
        let isPaired = (config?.isPaired ?? false) || !hosts.isEmpty

        guard let selected = configuration.host, !selected.isCurrentHost else {
            return ResolvedControlHostContext(
                gatewayId: "",
                pinnedHostLabel: nil,
                matchesActiveSnapshot: true,
                isPaired: isPaired
            )
        }

        let targetGw = selected.effectiveGatewayId
        let matchedHost = hosts.first(where: { $0.routingGatewayId == targetGw || $0.id == targetGw })
        let activeGw = config?.activeGatewayId?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let matchesActive = (matchedHost?.isActive == true)
            || (!activeGw.isEmpty && activeGw == targetGw)

        return ResolvedControlHostContext(
            gatewayId: targetGw,
            pinnedHostLabel: matchedHost?.displayName ?? selected.displayName,
            matchesActiveSnapshot: matchesActive,
            isPaired: isPaired
        )
    }
}

@available(iOS 18.0, *)
private func controlQuotaTintColor(percent: Int) -> Color {
    if percent < 20 { return .red }
    if percent < 50 { return .orange }
    return Color(red: 0.16, green: 0.76, blue: 0.42)
}

// MARK: - 1. Pending Approvals Control (Lock Screen & Control Center)

@available(iOS 18.0, *)
private struct PendingApprovalsControlValue: Sendable {
    let gatewayId: String
    let pinnedHostLabel: String?
    let matchesActiveSnapshot: Bool
    let pendingCount: Int
    let isPaired: Bool
}

@available(iOS 18.0, *)
private struct PendingApprovalsControlProvider: AppIntentControlValueProvider {
    func previewValue(configuration: ControlHostConfigurationIntent) -> PendingApprovalsControlValue {
        PendingApprovalsControlValue(
            gatewayId: "",
            pinnedHostLabel: nil,
            matchesActiveSnapshot: true,
            pendingCount: 1,
            isPaired: true
        )
    }

    func currentValue(configuration: ControlHostConfigurationIntent) async throws -> PendingApprovalsControlValue {
        let ctx = ResolvedControlHostContext.resolve(for: configuration)
        let pendingCount: Int
        if ctx.matchesActiveSnapshot, let snap = QuotaWidgetStore.shared.loadConversationsSnapshot() {
            pendingCount = snap.pendingActionCount
        } else {
            pendingCount = 0
        }
        return PendingApprovalsControlValue(
            gatewayId: ctx.gatewayId,
            pinnedHostLabel: ctx.pinnedHostLabel,
            matchesActiveSnapshot: ctx.matchesActiveSnapshot,
            pendingCount: pendingCount,
            isPaired: ctx.isPaired
        )
    }
}

@available(iOS 18.0, *)
public struct PendingApprovalsControlWidget: ControlWidget {
    public init() {}

    public var body: some ControlWidgetConfiguration {
        AppIntentControlConfiguration(
            kind: QuotaWidgetConstants.controlPendingApprovalsKind,
            provider: PendingApprovalsControlProvider()
        ) { value in
            ControlWidgetButton(action: OpenPendingApprovalsControlIntent(gatewayId: value.gatewayId)) {
                Text(String(localized: "待审批"))
            } actionLabel: { _ in
                Label(
                    subtitle(for: value),
                    systemImage: value.pendingCount > 0 ? "exclamationmark.circle.fill" : "checkmark.shield"
                )
            }
            .tint(value.pendingCount > 0 ? .orange : .indigo)
        }
        .displayName("待审批")
        .description("直达下一条等待确认的 Agent 审批操作。")
    }

    private func subtitle(for value: PendingApprovalsControlValue) -> String {
        if !value.matchesActiveSnapshot, let host = value.pinnedHostLabel, !host.isEmpty {
            return host
        }
        if !value.isPaired {
            return String(localized: "未配对")
        }
        if value.pendingCount > 0 {
            return String(localized: "\(value.pendingCount) 项待确认", locale: widgetWesternDigitLocale())
        }
        if let host = value.pinnedHostLabel, !host.isEmpty {
            return host
        }
        return String(localized: "暂无待审批")
    }
}

// MARK: - 2. New Chat / Quick Prompt Control (Lock Screen & Control Center)

@available(iOS 18.0, *)
private struct NewChatControlValue: Sendable {
    let gatewayId: String
    let pinnedHostLabel: String?
    let isPaired: Bool
}

@available(iOS 18.0, *)
private struct NewChatControlProvider: AppIntentControlValueProvider {
    func previewValue(configuration: ControlHostConfigurationIntent) -> NewChatControlValue {
        NewChatControlValue(gatewayId: "", pinnedHostLabel: nil, isPaired: true)
    }

    func currentValue(configuration: ControlHostConfigurationIntent) async throws -> NewChatControlValue {
        let ctx = ResolvedControlHostContext.resolve(for: configuration)
        return NewChatControlValue(
            gatewayId: ctx.gatewayId,
            pinnedHostLabel: ctx.pinnedHostLabel,
            isPaired: ctx.isPaired
        )
    }
}

@available(iOS 18.0, *)
public struct NewChatControlWidget: ControlWidget {
    public init() {}

    public var body: some ControlWidgetConfiguration {
        AppIntentControlConfiguration(
            kind: QuotaWidgetConstants.controlNewChatKind,
            provider: NewChatControlProvider()
        ) { value in
            ControlWidgetButton(action: NewChatControlIntent(gatewayId: value.gatewayId, useDefaultWorkspace: true)) {
                Text(String(localized: "新建对话"))
            } actionLabel: { _ in
                Label(subtitle(for: value), systemImage: "square.and.pencil")
            }
            .tint(.indigo)
        }
        .displayName("新建对话")
        .description("直接打开 Multigravity 输入框，快速发起新对话或任务。")
    }

    private func subtitle(for value: NewChatControlValue) -> String {
        if let host = value.pinnedHostLabel, !host.isEmpty {
            return host
        }
        if !value.isPaired {
            return String(localized: "未配对")
        }
        return String(localized: "快速输入")
    }
}

// MARK: - 3. Open Active Session Control (Lock Screen & Control Center)

@available(iOS 18.0, *)
private struct ActiveSessionControlValue: Sendable {
    let gatewayId: String
    let pinnedHostLabel: String?
    let matchesActiveSnapshot: Bool
    let runningCount: Int
    let pendingCount: Int
    let topTitle: String?
    let isPaired: Bool
}

@available(iOS 18.0, *)
private struct ActiveSessionControlProvider: AppIntentControlValueProvider {
    func previewValue(configuration: ControlHostConfigurationIntent) -> ActiveSessionControlValue {
        ActiveSessionControlValue(
            gatewayId: "",
            pinnedHostLabel: nil,
            matchesActiveSnapshot: true,
            runningCount: 1,
            pendingCount: 0,
            topTitle: nil,
            isPaired: true
        )
    }

    func currentValue(configuration: ControlHostConfigurationIntent) async throws -> ActiveSessionControlValue {
        let ctx = ResolvedControlHostContext.resolve(for: configuration)
        let runningCount: Int
        let pendingCount: Int
        let topTitle: String?
        if ctx.matchesActiveSnapshot, let snap = QuotaWidgetStore.shared.loadConversationsSnapshot() {
            runningCount = snap.runningCount
            pendingCount = snap.pendingActionCount
            topTitle = snap.topItem?.title
        } else {
            runningCount = 0
            pendingCount = 0
            topTitle = nil
        }
        return ActiveSessionControlValue(
            gatewayId: ctx.gatewayId,
            pinnedHostLabel: ctx.pinnedHostLabel,
            matchesActiveSnapshot: ctx.matchesActiveSnapshot,
            runningCount: runningCount,
            pendingCount: pendingCount,
            topTitle: topTitle,
            isPaired: ctx.isPaired
        )
    }
}

@available(iOS 18.0, *)
public struct ActiveSessionControlWidget: ControlWidget {
    public init() {}

    public var body: some ControlWidgetConfiguration {
        AppIntentControlConfiguration(
            kind: QuotaWidgetConstants.controlActiveSessionKind,
            provider: ActiveSessionControlProvider()
        ) { value in
            ControlWidgetButton(action: OpenActiveSessionControlIntent(gatewayId: value.gatewayId)) {
                Text(String(localized: "活跃会话"))
            } actionLabel: { _ in
                Label(subtitle(for: value), systemImage: iconName(for: value))
            }
            .tint(tintColor(for: value))
        }
        .displayName("活跃会话")
        .description("直达当前运行中或最近活跃的 Agent 会话。")
    }

    private func iconName(for value: ActiveSessionControlValue) -> String {
        if value.runningCount > 0 { return "bolt.circle.fill" }
        if value.pendingCount > 0 { return "exclamationmark.circle.fill" }
        return "bubble.left.and.text.bubble.right"
    }

    private func tintColor(for value: ActiveSessionControlValue) -> Color {
        if value.runningCount > 0 { return Color(red: 0.20, green: 0.58, blue: 1.0) }
        if value.pendingCount > 0 { return .orange }
        return .indigo
    }

    private func subtitle(for value: ActiveSessionControlValue) -> String {
        if !value.matchesActiveSnapshot, let host = value.pinnedHostLabel, !host.isEmpty {
            return host
        }
        if !value.isPaired {
            return String(localized: "未配对")
        }
        if value.runningCount > 0 {
            return String(localized: "\(value.runningCount) 个运行中", locale: widgetWesternDigitLocale())
        }
        if value.pendingCount > 0 {
            return String(localized: "\(value.pendingCount) 项待确认", locale: widgetWesternDigitLocale())
        }
        if let title = value.topTitle?.trimmingCharacters(in: .whitespacesAndNewlines), !title.isEmpty {
            return title
        }
        if let host = value.pinnedHostLabel, !host.isEmpty {
            return host
        }
        return String(localized: "打开对话")
    }
}

// MARK: - 4. Quota / Status Overview Control (Control Center & Lock Screen)

@available(iOS 18.0, *)
private struct QuotaOverviewControlValue: Sendable {
    let gatewayId: String
    let pinnedHostLabel: String?
    let matchesActiveSnapshot: Bool
    let primaryPercent: Int?
    let primaryWindowTag: String?
    let isPaired: Bool
}

@available(iOS 18.0, *)
private struct QuotaOverviewControlProvider: AppIntentControlValueProvider {
    func previewValue(configuration: ControlHostConfigurationIntent) -> QuotaOverviewControlValue {
        QuotaOverviewControlValue(
            gatewayId: "",
            pinnedHostLabel: nil,
            matchesActiveSnapshot: true,
            primaryPercent: 76,
            primaryWindowTag: "5h",
            isPaired: true
        )
    }

    func currentValue(configuration: ControlHostConfigurationIntent) async throws -> QuotaOverviewControlValue {
        let ctx = ResolvedControlHostContext.resolve(for: configuration)
        let config = QuotaWidgetStore.shared.loadConfig()
        var percent: Int? = nil
        var windowTag: String? = nil
        if ctx.matchesActiveSnapshot,
           let snap = QuotaWidgetStore.shared.loadSnapshot()?.applying(config: config),
           let resolved = snap.resolvedProvider(for: .followApp),
           let primary = resolved.primaryWindow {
            percent = primary.intPercent
            windowTag = resolved.primaryWindowTag
        }
        return QuotaOverviewControlValue(
            gatewayId: ctx.gatewayId,
            pinnedHostLabel: ctx.pinnedHostLabel,
            matchesActiveSnapshot: ctx.matchesActiveSnapshot,
            primaryPercent: percent,
            primaryWindowTag: windowTag,
            isPaired: ctx.isPaired
        )
    }
}

@available(iOS 18.0, *)
public struct QuotaOverviewControlWidget: ControlWidget {
    public init() {}

    public var body: some ControlWidgetConfiguration {
        AppIntentControlConfiguration(
            kind: QuotaWidgetConstants.controlQuotaOverviewKind,
            provider: QuotaOverviewControlProvider()
        ) { value in
            ControlWidgetButton(action: OpenQuotaOverviewControlIntent(gatewayId: value.gatewayId)) {
                Text(String(localized: "额度概览"))
            } actionLabel: { _ in
                Label(subtitle(for: value), systemImage: "bolt.fill")
            }
            .tint(value.primaryPercent.map(controlQuotaTintColor(percent:)) ?? .indigo)
        }
        .displayName("额度概览")
        .description("查看当前 5h / 7d 额度状态并快速打开账户额度面板。")
    }

    private func subtitle(for value: QuotaOverviewControlValue) -> String {
        if !value.matchesActiveSnapshot, let host = value.pinnedHostLabel, !host.isEmpty {
            return host
        }
        if !value.isPaired {
            return String(localized: "未配对")
        }
        if let pct = value.primaryPercent, let tag = value.primaryWindowTag {
            return "\(pct)% · \(tag)"
        }
        if let host = value.pinnedHostLabel, !host.isEmpty {
            return host
        }
        return "5h / 7d"
    }
}

// MARK: - 5. Notification Center Control (Control Center & Lock Screen)

@available(iOS 18.0, *)
private struct NotificationCenterControlValue: Sendable {
    let gatewayId: String
    let pinnedHostLabel: String?
    let unreadCount: Int
    let activeApprovalCount: Int
    let isPaired: Bool
}

@available(iOS 18.0, *)
private struct NotificationCenterControlProvider: AppIntentControlValueProvider {
    func previewValue(configuration: ControlHostConfigurationIntent) -> NotificationCenterControlValue {
        NotificationCenterControlValue(
            gatewayId: "",
            pinnedHostLabel: nil,
            unreadCount: 3,
            activeApprovalCount: 1,
            isPaired: true
        )
    }

    func currentValue(configuration: ControlHostConfigurationIntent) async throws -> NotificationCenterControlValue {
        let ctx = ResolvedControlHostContext.resolve(for: configuration)
        let unreadCount: Int
        let activeApprovalCount: Int
        if let summary = QuotaWidgetStore.shared.loadNotificationCenterSummary() {
            let scoped = summary.counts(forGatewayId: ctx.gatewayId, hostLabel: ctx.pinnedHostLabel)
            unreadCount = scoped.unreadCount
            activeApprovalCount = scoped.activeApprovalCount
        } else if ctx.matchesActiveSnapshot, let snap = QuotaWidgetStore.shared.loadConversationsSnapshot() {
            unreadCount = snap.pendingActionCount
            activeApprovalCount = snap.pendingActionCount
        } else {
            unreadCount = 0
            activeApprovalCount = 0
        }
        return NotificationCenterControlValue(
            gatewayId: ctx.gatewayId,
            pinnedHostLabel: ctx.pinnedHostLabel,
            unreadCount: unreadCount,
            activeApprovalCount: activeApprovalCount,
            isPaired: ctx.isPaired
        )
    }
}

@available(iOS 18.0, *)
public struct NotificationCenterControlWidget: ControlWidget {
    public init() {}

    public var body: some ControlWidgetConfiguration {
        AppIntentControlConfiguration(
            kind: QuotaWidgetConstants.controlNotificationCenterKind,
            provider: NotificationCenterControlProvider()
        ) { value in
            ControlWidgetButton(action: OpenNotificationCenterControlIntent(gatewayId: value.gatewayId)) {
                Text(String(localized: "通知中心"))
            } actionLabel: { _ in
                Label(subtitle(for: value), systemImage: iconName(for: value))
            }
            .tint(tintColor(for: value))
        }
        .displayName("通知中心")
        .description("查看未读提醒并快速打开 Multigravity 通知中心。")
    }

    private func iconName(for value: NotificationCenterControlValue) -> String {
        if value.unreadCount > 0 || value.activeApprovalCount > 0 {
            return "bell.badge.fill"
        }
        return "bell.fill"
    }

    private func tintColor(for value: NotificationCenterControlValue) -> Color {
        if value.activeApprovalCount > 0 {
            return .orange
        }
        return .indigo
    }

    private func subtitle(for value: NotificationCenterControlValue) -> String {
        if !value.isPaired {
            return String(localized: "未配对")
        }
        if value.unreadCount > 0 {
            return String(localized: "\(value.unreadCount) 条未读", locale: widgetWesternDigitLocale())
        }
        if value.activeApprovalCount > 0 {
            return String(localized: "\(value.activeApprovalCount) 项待确认", locale: widgetWesternDigitLocale())
        }
        if let host = value.pinnedHostLabel, !host.isEmpty {
            return host
        }
        return String(localized: "暂无未读")
    }
}
