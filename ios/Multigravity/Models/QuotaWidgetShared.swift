import AppIntents
import Compression
import CryptoKit
import Darwin
import Foundation
import os
import Security
import WidgetKit

// MARK: - Shared Constants

nonisolated public enum QuotaWidgetConstants {
    public static let appGroupID: String = {
        if let configured = Bundle.main.object(forInfoDictionaryKey: "MGYAppGroupIdentifier") as? String,
           !configured.isEmpty,
           !configured.contains("$(") {
            return configured
        }
        return "group.com.ghsaimo.antigravity"
    }()
    public static let bundleIDBase: String = resolveBundleIDBase(
        bundleIdentifier: Bundle.main.bundleIdentifier,
        appGroupID: appGroupID
    )
    public static let sharedKeychainGroupSuffix = ".widget-shared"
    public static let sharedKeychainService = "com.multigravity.widget.secrets"
    public static let sharedKeychainAccount = "endpoint_secrets_v1"
    public static let widgetKind = "QuotaStatusWidget"
    public static let agentWidgetKind = "AgentStatusWidget"
    public static let controlPendingApprovalsKind = "MultigravityPendingApprovalsControl"
    public static let controlNewChatKind = "MultigravityNewChatControl"
    public static let controlActiveSessionKind = "MultigravityActiveSessionControl"
    public static let controlQuotaOverviewKind = "MultigravityQuotaOverviewControl"
    public static let controlNotificationCenterKind = "MultigravityNotificationCenterControl"
    public static let deepLinkURL = URL(string: "antigravity://quota")!
    public static let conversationsDeepLinkURL = URL(string: "antigravity://conversations")!
    public static let snapshotFileName = "quota_widget_snapshot.json"
    public static let conversationsSnapshotFileName = "agent_conversations_widget_snapshot.json"
    public static let configFileName = "quota_widget_config.json"
    public static let gatewayHostsFileName = "widget_gateway_hosts.json"
    public static let notificationCenterSummaryFileName = "notification_center_widget_summary.json"
    public static let liveActivitySummaryVisibilityKey = "antigravity.live_activity_summary_visibility"
    public static let liveActivitySummaryVisibilityFileName = "live_activity_summary_visibility.txt"
    public static let liveActivityShowStopButtonKey = "antigravity.live_activity_show_stop_button"
    public static let liveActivityShowStopButtonFileName = "live_activity_show_stop_button.txt"
    public static let liveActivityShowApprovalButtonsKey = "antigravity.live_activity_show_approval_buttons"
    public static let liveActivityShowApprovalButtonsFileName = "live_activity_show_approval_buttons.txt"
    public static let appThemeModeKey = "antigravity.app_theme_mode"
    public static let appThemeModeFileName = "app_theme_mode.txt"

    /// Derives `APP_BUNDLE_ID_BASE` from the runtime bundle identifier (stripping `.ActivityExtension` / `.ShareExtension`),
    /// falling back to `MGYAppGroupIdentifier` (without the `group.` prefix) so open-source forks and CLI test harnesses
    /// resolve identically without hardcoding a Team ID or fork-specific bundle ID.
    public static func resolveBundleIDBase(bundleIdentifier: String?, appGroupID: String) -> String {
        if let raw = bundleIdentifier?.trimmingCharacters(in: .whitespacesAndNewlines),
           !raw.isEmpty,
           !raw.contains("$(") {
            var candidate = raw
            for suffix in [".ActivityExtension", ".ShareExtension"] {
                if candidate.hasSuffix(suffix) {
                    candidate = String(candidate.dropLast(suffix.count))
                    break
                }
            }
            if !candidate.isEmpty {
                return candidate
            }
        }
        let trimmedGroup = appGroupID.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmedGroup.hasPrefix("group."), !trimmedGroup.contains("$(") {
            let stripped = String(trimmedGroup.dropFirst("group.".count))
            if !stripped.isEmpty {
                return stripped
            }
        }
        return "com.ghsaimo.antigravity"
    }

    private static let singlePathSegmentAllowed = CharacterSet.urlPathAllowed.subtracting(CharacterSet(charactersIn: "/"))

    public static func cascadeDeepLinkURL(id: String, gatewayId: String? = nil) -> URL {
        let trimmedId = id.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmedId.isEmpty,
              let encoded = trimmedId.addingPercentEncoding(withAllowedCharacters: singlePathSegmentAllowed),
              !encoded.isEmpty else {
            return conversationsDeepLinkURL(gatewayId: gatewayId)
        }
        var comps = URLComponents()
        comps.scheme = "antigravity"
        comps.host = "cascade"
        comps.percentEncodedPath = "/\(encoded)"
        if let cleanGw = gatewayId?.trimmingCharacters(in: .whitespacesAndNewlines), !cleanGw.isEmpty {
            comps.queryItems = [URLQueryItem(name: "gw", value: cleanGw)]
        }
        return comps.url ?? conversationsDeepLinkURL(gatewayId: gatewayId)
    }

    public static func quotaDeepLinkURL(gatewayId: String? = nil) -> URL {
        guard let cleanGw = gatewayId?.trimmingCharacters(in: .whitespacesAndNewlines), !cleanGw.isEmpty else {
            return deepLinkURL
        }
        var comps = URLComponents()
        comps.scheme = "antigravity"
        comps.host = "quota"
        comps.queryItems = [URLQueryItem(name: "gw", value: cleanGw)]
        return comps.url ?? deepLinkURL
    }

    public static func conversationsDeepLinkURL(gatewayId: String? = nil) -> URL {
        guard let cleanGw = gatewayId?.trimmingCharacters(in: .whitespacesAndNewlines), !cleanGw.isEmpty else {
            return conversationsDeepLinkURL
        }
        var comps = URLComponents()
        comps.scheme = "antigravity"
        comps.host = "conversations"
        comps.queryItems = [URLQueryItem(name: "gw", value: cleanGw)]
        return comps.url ?? conversationsDeepLinkURL
    }
}

/// Non-secret summary of a paired gateway host mirrored to the App Group container so
/// iOS 18+ Control Center / Lock Screen controls can target specific hosts via `?gw=<gw>`
/// without ever exposing credentials outside the shared Keychain.
nonisolated public struct WidgetGatewayHostSummary: Codable, Hashable, Identifiable, Sendable {
    public let id: String
    public let gatewayId: String
    public let displayName: String
    public let platform: String?
    public let isActive: Bool

    public init(
        id: String,
        gatewayId: String,
        displayName: String,
        platform: String? = nil,
        isActive: Bool = false
    ) {
        self.id = id
        self.gatewayId = gatewayId
        self.displayName = displayName
        self.platform = platform
        self.isActive = isActive
    }

    public var routingGatewayId: String {
        let trimmed = gatewayId.trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? id : trimmed
    }

    public var systemImageName: String {
        switch platform?.lowercased() {
        case "windows", "win":
            return "pc"
        case "linux":
            return "server.rack"
        case "darwin", "macos", "mac":
            return "desktopcomputer"
        default:
            return "laptopcomputer"
        }
    }
}

/// Non-secret per-host count breakdown mirrored to the App Group container so the iOS 18+
/// Notification Center `ControlWidget` can display live unread/approval counts even when pinned
/// to a specific host without exposing message content or credentials.
nonisolated public struct NotificationCenterWidgetHostSummary: Codable, Equatable, Hashable, Sendable {
    public let gatewayId: String
    public let hostLabel: String
    public let unreadCount: Int
    public let activeApprovalCount: Int

    public init(
        gatewayId: String,
        hostLabel: String,
        unreadCount: Int,
        activeApprovalCount: Int
    ) {
        self.gatewayId = gatewayId
        self.hostLabel = hostLabel
        self.unreadCount = unreadCount
        self.activeApprovalCount = activeApprovalCount
    }
}

/// Lightweight, non-secret Notification Center counters shared with the WidgetKit / Control Center extension.
nonisolated public struct NotificationCenterWidgetSummary: Codable, Equatable, Sendable {
    public let totalCount: Int
    public let unreadCount: Int
    public let activeApprovalCount: Int
    public let byHost: [NotificationCenterWidgetHostSummary]
    public let updatedAt: Date

    public init(
        totalCount: Int,
        unreadCount: Int,
        activeApprovalCount: Int,
        byHost: [NotificationCenterWidgetHostSummary] = [],
        updatedAt: Date = Date()
    ) {
        self.totalCount = totalCount
        self.unreadCount = unreadCount
        self.activeApprovalCount = activeApprovalCount
        self.byHost = byHost
        self.updatedAt = updatedAt
    }

    public func hasSameCounts(as other: NotificationCenterWidgetSummary) -> Bool {
        totalCount == other.totalCount
            && unreadCount == other.unreadCount
            && activeApprovalCount == other.activeApprovalCount
            && byHost == other.byHost
    }

    public func counts(forGatewayId gatewayId: String?, hostLabel: String?) -> (unreadCount: Int, activeApprovalCount: Int) {
        let cleanGw = gatewayId?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if cleanGw.isEmpty {
            return (unreadCount, activeApprovalCount)
        }
        if let matchedByGw = byHost.first(where: { $0.gatewayId == cleanGw }) {
            return (matchedByGw.unreadCount, matchedByGw.activeApprovalCount)
        }
        let cleanLabel = hostLabel?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if !cleanLabel.isEmpty,
           let matchedByLabel = byHost.first(where: {
               $0.hostLabel.compare(cleanLabel, options: [.caseInsensitive, .diacriticInsensitive]) == .orderedSame
           }) {
            return (matchedByLabel.unreadCount, matchedByLabel.activeApprovalCount)
        }
        return (0, 0)
    }
}

// MARK: - Live Activity & Dynamic Island Summary Visibility (Device-local)

nonisolated public enum LiveActivitySummaryVisibility: String, CaseIterable, Identifiable, Sendable {
    case always = "always"
    case lockScreenHidden = "lock_screen_hidden"
    case never = "never"

    public var id: String { rawValue }

    /// Parses stored preference values, smoothly migrating legacy Build 62 `"when_unlocked"` to `.lockScreenHidden`.
    public static func fromStored(_ raw: String?) -> LiveActivitySummaryVisibility? {
        guard let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines), !trimmed.isEmpty else {
            return nil
        }
        if let direct = LiveActivitySummaryVisibility(rawValue: trimmed) {
            return direct
        }
        if trimmed == "when_unlocked" {
            return .lockScreenHidden
        }
        return nil
    }

    public var hidesLockScreenDetails: Bool {
        self == .lockScreenHidden || self == .never
    }

    public var hidesDynamicIslandDetails: Bool {
        self == .never
    }
}

// MARK: - Live Activity Appearance Preference (Mirrors App themeMode: system / light / dark)

nonisolated public enum LiveActivityAppearancePreference: String, CaseIterable, Sendable {
    case system = "system"
    case light = "light"
    case dark = "dark"

    public static func fromStored(_ raw: String?) -> LiveActivityAppearancePreference? {
        guard let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased(),
              !trimmed.isEmpty else {
            return nil
        }
        if trimmed == "nord" {
            return .dark
        }
        return LiveActivityAppearancePreference(rawValue: trimmed)
    }
}

// MARK: - Widget Provider Preference (follows App selection in StaticConfiguration)

nonisolated public enum QuotaWidgetProviderPreference: String, Sendable, CaseIterable {
    case followApp = "follow_app"
    case gemini = "gemini"
    case claude = "claude"
}

// MARK: - Shared Quota Snapshot Models

nonisolated public struct QuotaWidgetPaceSummary: Hashable, Sendable {
    public let expectedRemainingPercent: Double
    public let deltaPercent: Double
    public let isOver: Bool
    public let isNormal: Bool

    public var formattedDelta: String {
        let absVal = Int(abs(deltaPercent).rounded())
        if isNormal {
            return "±\(absVal)%"
        }
        return isOver ? "-\(absVal)%" : "+\(absVal)%"
    }
}

nonisolated public struct QuotaWidgetBucketSnapshot: Codable, Hashable, Sendable {
    public let remainingPercent: Double
    public let resetAt: Date?
    public let resetFriendly: String?

    public init(remainingPercent: Double, resetAt: Date?, resetFriendly: String?) {
        self.remainingPercent = max(0, min(100, remainingPercent))
        self.resetAt = resetAt
        self.resetFriendly = resetFriendly
    }

    public var clampedFraction: Double {
        max(0, min(1, remainingPercent / 100.0))
    }

    public var intPercent: Int {
        Int(remainingPercent.rounded())
    }

    /// Evaluates current consumption pace against linear burn across the window (default 7d = 168h).
    public func evaluatePace(windowHours: Double = 168.0, now: Date = Date()) -> QuotaWidgetPaceSummary? {
        guard let resetAt else { return nil }
        let remainingSeconds = resetAt.timeIntervalSince(now)
        guard remainingSeconds > 0, windowHours > 0 else { return nil }
        let totalSeconds = windowHours * 3600.0
        let expectedRemaining = min(100.0, max(0.0, (remainingSeconds / totalSeconds) * 100.0))
        let delta = remainingPercent - expectedRemaining
        return QuotaWidgetPaceSummary(
            expectedRemainingPercent: expectedRemaining,
            deltaPercent: delta,
            isOver: delta < -1.0,
            isNormal: abs(delta) <= 1.0
        )
    }
}

nonisolated public struct ResolvedProviderQuota: Hashable, Sendable {
    public let providerTitle: String
    public let isClaude: Bool
    public let shortWindow: QuotaWidgetBucketSnapshot?
    public let weeklyWindow: QuotaWidgetBucketSnapshot?
    public let preferWeekly: Bool

    public init(
        providerTitle: String,
        isClaude: Bool,
        shortWindow: QuotaWidgetBucketSnapshot?,
        weeklyWindow: QuotaWidgetBucketSnapshot?,
        preferWeekly: Bool = false
    ) {
        self.providerTitle = providerTitle
        self.isClaude = isClaude
        self.shortWindow = shortWindow
        self.weeklyWindow = weeklyWindow
        self.preferWeekly = preferWeekly
    }

    public var primaryWindow: QuotaWidgetBucketSnapshot? {
        if preferWeekly {
            return weeklyWindow ?? shortWindow
        }
        return shortWindow ?? weeklyWindow
    }

    public var primaryWindowTag: String {
        if preferWeekly && weeklyWindow != nil {
            return "7d"
        }
        return shortWindow != nil ? "5h" : "7d"
    }
}

nonisolated public struct QuotaWidgetSnapshot: Codable, Hashable, Sendable {
    public let providerTitle: String
    public let isClaude: Bool
    public let accountLabel: String
    public let subscriptionTier: String?
    public let isFreeTier: Bool
    public let isDemo: Bool
    public let shortWindow: QuotaWidgetBucketSnapshot?
    public let weeklyWindow: QuotaWidgetBucketSnapshot?
    public let geminiShort: QuotaWidgetBucketSnapshot?
    public let geminiWeekly: QuotaWidgetBucketSnapshot?
    public let claudeShort: QuotaWidgetBucketSnapshot?
    public let claudeWeekly: QuotaWidgetBucketSnapshot?
    public let selectedBucketRaw: String?
    public let paceCursorEnabled: Bool
    public let isEmailMasked: Bool
    public let gatewayId: String?
    public let syncedAt: Date

    public init(
        providerTitle: String,
        isClaude: Bool,
        accountLabel: String,
        subscriptionTier: String? = nil,
        isFreeTier: Bool,
        isDemo: Bool,
        shortWindow: QuotaWidgetBucketSnapshot?,
        weeklyWindow: QuotaWidgetBucketSnapshot?,
        geminiShort: QuotaWidgetBucketSnapshot? = nil,
        geminiWeekly: QuotaWidgetBucketSnapshot? = nil,
        claudeShort: QuotaWidgetBucketSnapshot? = nil,
        claudeWeekly: QuotaWidgetBucketSnapshot? = nil,
        selectedBucketRaw: String? = nil,
        paceCursorEnabled: Bool = true,
        isEmailMasked: Bool = false,
        gatewayId: String? = nil,
        syncedAt: Date
    ) {
        self.providerTitle = providerTitle
        self.isClaude = isClaude
        self.accountLabel = accountLabel
        self.subscriptionTier = subscriptionTier
        self.isFreeTier = isFreeTier
        self.isDemo = isDemo
        self.shortWindow = shortWindow
        self.weeklyWindow = weeklyWindow
        self.geminiShort = geminiShort ?? (!isClaude ? shortWindow : nil)
        self.geminiWeekly = geminiWeekly ?? (!isClaude ? weeklyWindow : nil)
        self.claudeShort = claudeShort ?? (isClaude ? shortWindow : nil)
        self.claudeWeekly = claudeWeekly ?? (isClaude ? weeklyWindow : nil)
        self.selectedBucketRaw = selectedBucketRaw
        self.paceCursorEnabled = paceCursorEnabled
        self.isEmailMasked = isEmailMasked
        self.gatewayId = gatewayId
        self.syncedAt = syncedAt
    }

    enum CodingKeys: String, CodingKey {
        case providerTitle, isClaude, accountLabel, subscriptionTier, isFreeTier, isDemo
        case shortWindow, weeklyWindow
        case geminiShort, geminiWeekly, claudeShort, claudeWeekly
        case selectedBucketRaw, paceCursorEnabled, isEmailMasked, gatewayId
        case syncedAt
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        let providerTitle = try c.decode(String.self, forKey: .providerTitle)
        let isClaude = try c.decode(Bool.self, forKey: .isClaude)
        let accountLabel = try c.decodeIfPresent(String.self, forKey: .accountLabel) ?? ""
        let subscriptionTier = try c.decodeIfPresent(String.self, forKey: .subscriptionTier)
        let isFreeTier = try c.decodeIfPresent(Bool.self, forKey: .isFreeTier) ?? false
        let isDemo = try c.decodeIfPresent(Bool.self, forKey: .isDemo) ?? false
        let shortWindow = try c.decodeIfPresent(QuotaWidgetBucketSnapshot.self, forKey: .shortWindow)
        let weeklyWindow = try c.decodeIfPresent(QuotaWidgetBucketSnapshot.self, forKey: .weeklyWindow)
        let geminiShort = try c.decodeIfPresent(QuotaWidgetBucketSnapshot.self, forKey: .geminiShort)
        let geminiWeekly = try c.decodeIfPresent(QuotaWidgetBucketSnapshot.self, forKey: .geminiWeekly)
        let claudeShort = try c.decodeIfPresent(QuotaWidgetBucketSnapshot.self, forKey: .claudeShort)
        let claudeWeekly = try c.decodeIfPresent(QuotaWidgetBucketSnapshot.self, forKey: .claudeWeekly)
        let selectedBucketRaw = try c.decodeIfPresent(String.self, forKey: .selectedBucketRaw)
        let paceCursorEnabled = try c.decodeIfPresent(Bool.self, forKey: .paceCursorEnabled) ?? true
        let isEmailMasked = try c.decodeIfPresent(Bool.self, forKey: .isEmailMasked) ?? false
        let gatewayId = try c.decodeIfPresent(String.self, forKey: .gatewayId)
        let syncedAt = try c.decode(Date.self, forKey: .syncedAt)

        self.init(
            providerTitle: providerTitle,
            isClaude: isClaude,
            accountLabel: accountLabel,
            subscriptionTier: subscriptionTier,
            isFreeTier: isFreeTier,
            isDemo: isDemo,
            shortWindow: shortWindow,
            weeklyWindow: weeklyWindow,
            geminiShort: geminiShort,
            geminiWeekly: geminiWeekly,
            claudeShort: claudeShort,
            claudeWeekly: claudeWeekly,
            selectedBucketRaw: selectedBucketRaw,
            paceCursorEnabled: paceCursorEnabled,
            isEmailMasked: isEmailMasked,
            gatewayId: gatewayId,
            syncedAt: syncedAt
        )
    }

    /// Applies the latest app-side display preferences (`selectedBucketRaw`, `paceCursorEnabled`, `isEmailMasked`)
    /// from `QuotaWidgetEndpointConfig` so toggling settings in the app immediately updates cached timelines.
    public func applying(config: QuotaWidgetEndpointConfig?) -> QuotaWidgetSnapshot {
        guard let config else { return self }
        let nextBucket = config.selectedBucketRaw ?? selectedBucketRaw
        let nextClaude = config.preferClaude
        return QuotaWidgetSnapshot(
            providerTitle: nextClaude ? "Claude" : "Gemini",
            isClaude: nextClaude,
            accountLabel: accountLabel,
            subscriptionTier: subscriptionTier,
            isFreeTier: isFreeTier,
            isDemo: isDemo,
            shortWindow: nextClaude ? (claudeShort ?? geminiShort) : (geminiShort ?? claudeShort),
            weeklyWindow: nextClaude ? (claudeWeekly ?? geminiWeekly) : (geminiWeekly ?? claudeWeekly),
            geminiShort: geminiShort,
            geminiWeekly: geminiWeekly,
            claudeShort: claudeShort,
            claudeWeekly: claudeWeekly,
            selectedBucketRaw: nextBucket,
            paceCursorEnabled: config.paceCursorEnabled,
            isEmailMasked: config.isEmailMasked,
            gatewayId: gatewayId ?? config.activeGatewayId,
            syncedAt: syncedAt
        )
    }

    public var primaryWindow: QuotaWidgetBucketSnapshot? {
        shortWindow ?? weeklyWindow
    }

    public var primaryWindowTag: String {
        shortWindow != nil ? "5h" : "7d"
    }

    private var prefersWeeklyInApp: Bool {
        selectedBucketRaw?.hasSuffix("_weekly") == true
    }

    /// Resolves the effective highlighted bucket key matching `AccountQuotaSheet`'s selection logic.
    public var resolvedSelectedBucketRaw: String? {
        let preferred = selectedBucketRaw ?? (isClaude ? "claude_5h" : "gemini_5h")
        let hasBucket: (String) -> Bool = { key in
            switch key {
            case "gemini_5h": return !isFreeTier && geminiShort != nil
            case "gemini_weekly": return geminiWeekly != nil
            case "claude_5h": return !isFreeTier && claudeShort != nil
            case "claude_weekly": return claudeWeekly != nil
            default: return false
            }
        }
        if hasBucket(preferred) {
            return preferred
        }
        let fallbackOrder = isFreeTier
            ? ["gemini_weekly", "claude_weekly"]
            : ["gemini_5h", "gemini_weekly", "claude_5h", "claude_weekly"]
        return fallbackOrder.first(where: hasBucket)
    }

    public var geminiBundle: ResolvedProviderQuota? {
        guard geminiShort != nil || geminiWeekly != nil else { return nil }
        return ResolvedProviderQuota(
            providerTitle: "Gemini",
            isClaude: false,
            shortWindow: geminiShort,
            weeklyWindow: geminiWeekly,
            preferWeekly: selectedBucketRaw == "gemini_weekly"
        )
    }

    public var claudeBundle: ResolvedProviderQuota? {
        guard claudeShort != nil || claudeWeekly != nil else { return nil }
        return ResolvedProviderQuota(
            providerTitle: "Claude",
            isClaude: true,
            shortWindow: claudeShort,
            weeklyWindow: claudeWeekly,
            preferWeekly: selectedBucketRaw == "claude_weekly"
        )
    }

    public var hasBothProviders: Bool {
        geminiBundle != nil && claudeBundle != nil
    }

    public var tierBadgeLabel: String? {
        let trimmed = subscriptionTier?.trimmingCharacters(in: .whitespacesAndNewlines).uppercased() ?? ""
        if trimmed.isEmpty {
            return isFreeTier ? "FREE" : nil
        }
        if trimmed.contains("ULTRA") { return "ULTRA" }
        if trimmed.contains("PRO") { return "PRO" }
        if trimmed.contains("FREE") { return "FREE" }
        return trimmed
    }

    public var displayAccountTitle: String {
        let trimmed = accountLabel.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.isEmpty { return "Multigravity" }
        if isEmailMasked, trimmed.contains("@") {
            return Self.maskEmail(trimmed)
        }
        if trimmed.count > 22, let atIdx = trimmed.firstIndex(of: "@") {
            let prefix = String(trimmed[..<atIdx])
            if !prefix.isEmpty { return prefix }
        }
        return trimmed
    }

    private static func maskEmail(_ email: String) -> String {
        let parts = email.split(separator: "@", maxSplits: 1, omittingEmptySubsequences: false)
        guard parts.count == 2 else { return email }
        let local = String(parts[0])
        let domain = String(parts[1])

        func maskPart(_ str: String) -> String {
            let chars = Array(str)
            guard !chars.isEmpty else { return "" }
            if chars.count == 1 { return String(chars[0]) + "*" }
            if chars.count == 2 { return String(chars[0]) + "*" + String(chars[1]) }
            return String(chars[0]) + String(repeating: "*", count: chars.count - 2) + String(chars[chars.count - 1])
        }

        if let dotIdx = domain.lastIndex(of: ".") {
            let domainName = String(domain[..<dotIdx])
            let domainExt = String(domain[dotIdx...])
            return "\(maskPart(local))@\(maskPart(domainName))\(domainExt)"
        }
        return "\(maskPart(local))@\(maskPart(domain))"
    }

    /// Resolves which single provider to display given the user's per-widget configuration.
    public func resolvedProvider(for preference: QuotaWidgetProviderPreference) -> ResolvedProviderQuota? {
        switch preference {
        case .gemini:
            if let g = geminiBundle {
                return ResolvedProviderQuota(
                    providerTitle: g.providerTitle,
                    isClaude: false,
                    shortWindow: g.shortWindow,
                    weeklyWindow: g.weeklyWindow,
                    preferWeekly: false
                )
            }
            return claudeBundle
        case .claude:
            if let c = claudeBundle {
                return ResolvedProviderQuota(
                    providerTitle: c.providerTitle,
                    isClaude: true,
                    shortWindow: c.shortWindow,
                    weeklyWindow: c.weeklyWindow,
                    preferWeekly: false
                )
            }
            return geminiBundle
        case .followApp:
            if isClaude {
                return claudeBundle ?? geminiBundle
            }
            return geminiBundle ?? claudeBundle
        }
    }

    public static func demoPlaceholder(now: Date = Date()) -> QuotaWidgetSnapshot {
        let gShort = QuotaWidgetBucketSnapshot(
            remainingPercent: 76.4,
            resetAt: now.addingTimeInterval(3 * 3600 + 48 * 60),
            resetFriendly: "3h 48m"
        )
        let gWeekly = QuotaWidgetBucketSnapshot(
            remainingPercent: 89.2,
            resetAt: now.addingTimeInterval(5 * 86400 + 14 * 3600),
            resetFriendly: "5d 14h"
        )
        let cShort = QuotaWidgetBucketSnapshot(
            remainingPercent: 84.6,
            resetAt: now.addingTimeInterval(4 * 3600 + 12 * 60),
            resetFriendly: "4h 12m"
        )
        let cWeekly = QuotaWidgetBucketSnapshot(
            remainingPercent: 91.5,
            resetAt: now.addingTimeInterval(6 * 86400 + 3 * 3600),
            resetFriendly: "6d 3h"
        )
        return QuotaWidgetSnapshot(
            providerTitle: "Gemini",
            isClaude: false,
            accountLabel: "alex@antigravity.dev",
            subscriptionTier: "ULTRA",
            isFreeTier: false,
            isDemo: true,
            shortWindow: gShort,
            weeklyWindow: gWeekly,
            geminiShort: gShort,
            geminiWeekly: gWeekly,
            claudeShort: cShort,
            claudeWeekly: cWeekly,
            selectedBucketRaw: "gemini_5h",
            paceCursorEnabled: true,
            isEmailMasked: false,
            syncedAt: now
        )
    }
}

// MARK: - Shared Active Conversations Snapshot Models

nonisolated public enum AgentWidgetConversationStatus: String, Codable, Hashable, Sendable {
    case action = "ACTION"
    case running = "RUNNING"
    case error = "ERROR"
    case idle = "IDLE"
    case unknown = "UNKNOWN"
}

nonisolated public struct AgentWidgetConversationItem: Codable, Hashable, Identifiable, Sendable {
    public let id: String
    public let title: String
    public let workspaceName: String
    public let isScheduledTask: Bool
    public let status: AgentWidgetConversationStatus
    public let stepCount: Int
    public let lastModified: Date?
    public let isUnread: Bool
    public let hasRunningTasks: Bool
    public let isPinned: Bool

    public init(
        id: String,
        title: String,
        workspaceName: String,
        isScheduledTask: Bool = false,
        status: AgentWidgetConversationStatus,
        stepCount: Int,
        lastModified: Date?,
        isUnread: Bool,
        hasRunningTasks: Bool,
        isPinned: Bool
    ) {
        self.id = id
        self.title = title
        self.workspaceName = workspaceName
        self.isScheduledTask = isScheduledTask
        self.status = status
        self.stepCount = stepCount
        self.lastModified = lastModified
        self.isUnread = isUnread
        self.hasRunningTasks = hasRunningTasks
        self.isPinned = isPinned
    }

    enum CodingKeys: String, CodingKey {
        case id, title, workspaceName, isScheduledTask, status, stepCount, lastModified, isUnread, hasRunningTasks, isPinned
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        title = try c.decode(String.self, forKey: .title)
        workspaceName = try c.decode(String.self, forKey: .workspaceName)
        isScheduledTask = try c.decodeIfPresent(Bool.self, forKey: .isScheduledTask) ?? false
        status = try c.decode(AgentWidgetConversationStatus.self, forKey: .status)
        stepCount = try c.decode(Int.self, forKey: .stepCount)
        lastModified = try c.decodeIfPresent(Date.self, forKey: .lastModified)
        isUnread = try c.decode(Bool.self, forKey: .isUnread)
        hasRunningTasks = try c.decode(Bool.self, forKey: .hasRunningTasks)
        isPinned = try c.decode(Bool.self, forKey: .isPinned)
    }

    public var isWorking: Bool {
        status == .running || hasRunningTasks
    }

    public var needsAction: Bool {
        status == .action
    }

    /// Priority ordering for desktop / CarPlay glanceability:
    /// Pending approval > Actively running > Error > Unread > Recent idle.
    public var priorityRank: Int {
        if needsAction { return 0 }
        if isWorking { return 1 }
        if status == .error { return 2 }
        if isUnread { return 3 }
        return 4
    }

    public var displayWorkspace: String {
        let trimmed = workspaceName.trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? "Chat" : trimmed
    }
}

nonisolated public struct AgentConversationsWidgetSnapshot: Codable, Hashable, Sendable {
    public let items: [AgentWidgetConversationItem]
    public let runningCount: Int
    public let pendingActionCount: Int
    public let totalCount: Int
    public let isDemo: Bool
    public let gatewayId: String?
    public let syncedAt: Date

    public init(
        items: [AgentWidgetConversationItem],
        runningCount: Int,
        pendingActionCount: Int,
        totalCount: Int,
        isDemo: Bool,
        gatewayId: String? = nil,
        syncedAt: Date
    ) {
        self.items = items
        self.runningCount = runningCount
        self.pendingActionCount = pendingActionCount
        self.totalCount = totalCount
        self.isDemo = isDemo
        self.gatewayId = gatewayId
        self.syncedAt = syncedAt
    }

    enum CodingKeys: String, CodingKey {
        case items, runningCount, pendingActionCount, totalCount, isDemo, gatewayId, syncedAt
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        items = try c.decode([AgentWidgetConversationItem].self, forKey: .items)
        runningCount = try c.decode(Int.self, forKey: .runningCount)
        pendingActionCount = try c.decode(Int.self, forKey: .pendingActionCount)
        totalCount = try c.decode(Int.self, forKey: .totalCount)
        isDemo = try c.decodeIfPresent(Bool.self, forKey: .isDemo) ?? false
        gatewayId = try c.decodeIfPresent(String.self, forKey: .gatewayId)
        syncedAt = try c.decode(Date.self, forKey: .syncedAt)
    }

    public var topItem: AgentWidgetConversationItem? {
        items.first
    }

    public func isSemanticallyEqual(to other: AgentConversationsWidgetSnapshot) -> Bool {
        items == other.items
            && runningCount == other.runningCount
            && pendingActionCount == other.pendingActionCount
            && totalCount == other.totalCount
            && isDemo == other.isDemo
            && gatewayId == other.gatewayId
    }

    /// Compares visible conversation structure & status while ignoring per-step `stepCount` / `lastModified` ticks,
    /// preventing WidgetKit `reloadTimelines` storms during multi-step Agent execution.
    public func isStructurallyEqual(to other: AgentConversationsWidgetSnapshot) -> Bool {
        guard runningCount == other.runningCount,
              pendingActionCount == other.pendingActionCount,
              isDemo == other.isDemo,
              gatewayId == other.gatewayId,
              items.count == other.items.count else {
            return false
        }
        for (lhs, rhs) in zip(items, other.items) {
            if lhs.id != rhs.id
                || lhs.title != rhs.title
                || lhs.workspaceName != rhs.workspaceName
                || lhs.isScheduledTask != rhs.isScheduledTask
                || lhs.status != rhs.status
                || lhs.isUnread != rhs.isUnread
                || lhs.hasRunningTasks != rhs.hasRunningTasks {
                return false
            }
        }
        return true
    }

    public static func demoPlaceholder(now: Date = Date()) -> AgentConversationsWidgetSnapshot {
        let demoItems: [AgentWidgetConversationItem] = [
            AgentWidgetConversationItem(
                id: "demo-0017-cmd-approval",
                title: String(localized: "生产集群灰度发布与缓存清理"),
                workspaceName: "deploy-scripts",
                status: .action,
                stepCount: 12,
                lastModified: now.addingTimeInterval(-60),
                isUnread: false,
                hasRunningTasks: false,
                isPinned: true
            ),
            AgentWidgetConversationItem(
                id: "demo-0012-swarm",
                title: String(localized: "离线草稿冲突三路合并"),
                workspaceName: "antigravity-mobile",
                status: .running,
                stepCount: 18,
                lastModified: now.addingTimeInterval(-35),
                isUnread: false,
                hasRunningTasks: true,
                isPinned: false
            ),
            AgentWidgetConversationItem(
                id: "demo-0001-upload",
                title: String(localized: "附件流式上传与 SHA-256 校验"),
                workspaceName: "antigravity-mobile",
                status: .running,
                stepCount: 9,
                lastModified: now.addingTimeInterval(-120),
                isUnread: false,
                hasRunningTasks: true,
                isPinned: true
            ),
            AgentWidgetConversationItem(
                id: "demo-0005-redesign",
                title: String(localized: "边缘网关缓存与 SSR 架构重构"),
                workspaceName: "antigravity-mobile",
                status: .idle,
                stepCount: 7,
                lastModified: now.addingTimeInterval(-14 * 60),
                isUnread: true,
                hasRunningTasks: false,
                isPinned: false
            ),
            AgentWidgetConversationItem(
                id: "demo-0003-migration",
                title: String(localized: "订单表无锁复合索引迁移评审"),
                workspaceName: "risk-engine",
                status: .idle,
                stepCount: 11,
                lastModified: now.addingTimeInterval(-38 * 60),
                isUnread: false,
                hasRunningTasks: false,
                isPinned: false
            ),
        ]
        return AgentConversationsWidgetSnapshot(
            items: demoItems,
            runningCount: 2,
            pendingActionCount: 1,
            totalCount: demoItems.count,
            isDemo: true,
            syncedAt: now
        )
    }
}

// MARK: - Shared Endpoint Config

nonisolated public struct QuotaWidgetEndpointConfig: Codable, Sendable {
    public let candidateBaseURLs: [String]
    public let deviceToken: String?
    public let deviceID: String?
    public let e2eeKeyB64: String?
    public let e2eeRequiredHosts: [String]
    public let cfAccessOrigin: String?
    public let cfAccessClientId: String?
    public let cfAccessClientSecret: String?
    public let preferClaude: Bool
    public let selectedBucketRaw: String?
    public let paceCursorEnabled: Bool
    public let isEmailMasked: Bool
    public let isDemoMode: Bool
    public let isPaired: Bool
    public let activeGatewayId: String?
    public let updatedAt: Date

    public init(
        candidateBaseURLs: [String],
        deviceToken: String?,
        deviceID: String? = nil,
        e2eeKeyB64: String? = nil,
        e2eeRequiredHosts: [String] = [],
        cfAccessOrigin: String? = nil,
        cfAccessClientId: String? = nil,
        cfAccessClientSecret: String? = nil,
        preferClaude: Bool,
        selectedBucketRaw: String? = nil,
        paceCursorEnabled: Bool = true,
        isEmailMasked: Bool = false,
        isDemoMode: Bool,
        isPaired: Bool,
        activeGatewayId: String? = nil,
        updatedAt: Date = Date()
    ) {
        self.candidateBaseURLs = candidateBaseURLs
        self.deviceToken = deviceToken
        self.deviceID = deviceID
        self.e2eeKeyB64 = e2eeKeyB64
        self.e2eeRequiredHosts = e2eeRequiredHosts
        self.cfAccessOrigin = cfAccessOrigin
        self.cfAccessClientId = cfAccessClientId
        self.cfAccessClientSecret = cfAccessClientSecret
        self.preferClaude = preferClaude
        self.selectedBucketRaw = selectedBucketRaw
        self.paceCursorEnabled = paceCursorEnabled
        self.isEmailMasked = isEmailMasked
        self.isDemoMode = isDemoMode
        self.isPaired = isPaired
        self.activeGatewayId = activeGatewayId
        self.updatedAt = updatedAt
    }

    enum CodingKeys: String, CodingKey {
        case candidateBaseURLs, deviceToken, deviceID, e2eeKeyB64, e2eeRequiredHosts
        case cfAccessOrigin, cfAccessClientId, cfAccessClientSecret
        case preferClaude
        case selectedBucketRaw, paceCursorEnabled, isEmailMasked
        case isDemoMode, isPaired, activeGatewayId, updatedAt
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        candidateBaseURLs = try c.decode([String].self, forKey: .candidateBaseURLs)
        deviceToken = try c.decodeIfPresent(String.self, forKey: .deviceToken)
        deviceID = try c.decodeIfPresent(String.self, forKey: .deviceID)
        e2eeKeyB64 = try c.decodeIfPresent(String.self, forKey: .e2eeKeyB64)
        e2eeRequiredHosts = try c.decodeIfPresent([String].self, forKey: .e2eeRequiredHosts) ?? []
        cfAccessOrigin = try c.decodeIfPresent(String.self, forKey: .cfAccessOrigin)
        cfAccessClientId = try c.decodeIfPresent(String.self, forKey: .cfAccessClientId)
        cfAccessClientSecret = try c.decodeIfPresent(String.self, forKey: .cfAccessClientSecret)
        preferClaude = try c.decodeIfPresent(Bool.self, forKey: .preferClaude) ?? false
        selectedBucketRaw = try c.decodeIfPresent(String.self, forKey: .selectedBucketRaw)
        paceCursorEnabled = try c.decodeIfPresent(Bool.self, forKey: .paceCursorEnabled) ?? true
        isEmailMasked = try c.decodeIfPresent(Bool.self, forKey: .isEmailMasked) ?? false
        isDemoMode = try c.decodeIfPresent(Bool.self, forKey: .isDemoMode) ?? false
        isPaired = try c.decodeIfPresent(Bool.self, forKey: .isPaired) ?? false
        activeGatewayId = try c.decodeIfPresent(String.self, forKey: .activeGatewayId)
        updatedAt = try c.decodeIfPresent(Date.self, forKey: .updatedAt) ?? Date()
    }

    public var extractedSecrets: QuotaWidgetSecrets {
        QuotaWidgetSecrets(
            deviceToken: deviceToken,
            e2eeKeyB64: e2eeKeyB64,
            cfAccessClientId: cfAccessClientId,
            cfAccessClientSecret: cfAccessClientSecret
        ).normalized
    }

    public func replacingSecrets(_ secrets: QuotaWidgetSecrets) -> QuotaWidgetEndpointConfig {
        QuotaWidgetEndpointConfig(
            candidateBaseURLs: candidateBaseURLs,
            deviceToken: secrets.deviceToken,
            deviceID: deviceID,
            e2eeKeyB64: secrets.e2eeKeyB64,
            e2eeRequiredHosts: e2eeRequiredHosts,
            cfAccessOrigin: cfAccessOrigin,
            cfAccessClientId: secrets.cfAccessClientId,
            cfAccessClientSecret: secrets.cfAccessClientSecret,
            preferClaude: preferClaude,
            selectedBucketRaw: selectedBucketRaw,
            paceCursorEnabled: paceCursorEnabled,
            isEmailMasked: isEmailMasked,
            isDemoMode: isDemoMode,
            isPaired: isPaired,
            activeGatewayId: activeGatewayId,
            updatedAt: updatedAt
        )
    }

    public func scrubbingSecrets() -> QuotaWidgetEndpointConfig {
        replacingSecrets(QuotaWidgetSecrets())
    }
}

// MARK: - Shared Widget Keychain Secrets (Isolated from ShareExtension)

nonisolated public struct QuotaWidgetSecrets: Codable, Equatable, Sendable {
    public let deviceToken: String?
    public let e2eeKeyB64: String?
    public let cfAccessClientId: String?
    public let cfAccessClientSecret: String?

    public init(
        deviceToken: String? = nil,
        e2eeKeyB64: String? = nil,
        cfAccessClientId: String? = nil,
        cfAccessClientSecret: String? = nil
    ) {
        self.deviceToken = deviceToken
        self.e2eeKeyB64 = e2eeKeyB64
        self.cfAccessClientId = cfAccessClientId
        self.cfAccessClientSecret = cfAccessClientSecret
    }

    public static func nonEmpty(_ value: String?) -> String? {
        guard let value else { return nil }
        let trimmed = value.trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? nil : value
    }

    public var normalized: QuotaWidgetSecrets {
        QuotaWidgetSecrets(
            deviceToken: Self.nonEmpty(deviceToken),
            e2eeKeyB64: Self.nonEmpty(e2eeKeyB64),
            cfAccessClientId: Self.nonEmpty(cfAccessClientId),
            cfAccessClientSecret: Self.nonEmpty(cfAccessClientSecret)
        )
    }

    public var isEmpty: Bool {
        let n = normalized
        return n.deviceToken == nil
            && n.e2eeKeyB64 == nil
            && n.cfAccessClientId == nil
            && n.cfAccessClientSecret == nil
    }
}

nonisolated public enum QuotaWidgetSecretReadResult: Equatable, Sendable {
    case found(QuotaWidgetSecrets)
    case notFound
    case missingEntitlement
    case transientFailure(OSStatus)
}

nonisolated public enum QuotaWidgetSecretWriteResult: Equatable, Sendable {
    case success
    case missingEntitlement
    case transientFailure(OSStatus)
}

nonisolated public protocol QuotaWidgetSecretStore: Sendable {
    func loadSecrets() -> QuotaWidgetSecretReadResult
    func saveSecrets(_ secrets: QuotaWidgetSecrets) -> QuotaWidgetSecretWriteResult
    func deleteSecrets() -> QuotaWidgetSecretWriteResult
}

/// Stores the 4 widget credentials (`deviceToken`, `e2eeKeyB64`, `cfAccessClientId`, `cfAccessClientSecret`)
/// in a shared Keychain access group (`<AppIdentifierPrefix><APP_BUNDLE_ID_BASE>.widget-shared`) accessible
/// only to `Multigravity` and `ActivityExtension`, keeping them isolated from `ShareExtension`.
/// Resolves `<AppIdentifierPrefix>` dynamically via the Keychain attribute API with zero hardcoded Team IDs.
nonisolated public final class KeychainQuotaWidgetSecretStore: QuotaWidgetSecretStore, Sendable {
    public static let shared = KeychainQuotaWidgetSecretStore()

    private static let logger = Logger(
        subsystem: QuotaWidgetConstants.bundleIDBase,
        category: "QuotaWidgetKeychain"
    )
    private static let prefixProbeService = "com.multigravity.keychain.prefix_probe"

    private let serviceName: String
    private let accountName: String
    private let bundleIDBase: String
    private let bundleIdentifier: String?
    private let ioLock = NSLock()
    private let cachedPrefixLock = OSAllocatedUnfairLock<String?>(initialState: nil)
    private let loggedMissingEntitlementLock = OSAllocatedUnfairLock<Bool>(initialState: false)

    public init(
        serviceName: String = QuotaWidgetConstants.sharedKeychainService,
        accountName: String = QuotaWidgetConstants.sharedKeychainAccount,
        bundleIDBase: String = QuotaWidgetConstants.bundleIDBase,
        bundleIdentifier: String? = Bundle.main.bundleIdentifier
    ) {
        self.serviceName = serviceName
        self.accountName = accountName
        self.bundleIDBase = bundleIDBase
        self.bundleIdentifier = bundleIdentifier
    }

    private enum PrefixResolution: Sendable {
        case resolved(String)
        case missingEntitlement
        case transientFailure(OSStatus)
    }

    /// Extracts `<AppIdentifierPrefix>` (including trailing `.`, or `""` on ad-hoc builds without a team prefix)
    /// from a Keychain `kSecAttrAccessGroup` attribute string without hardcoding any Team ID.
    public static func extractAppIdentifierPrefix(
        fromAccessGroup rawAccessGroup: String,
        bundleIdentifier: String?,
        bundleIDBase: String
    ) -> String? {
        let accessGroup = rawAccessGroup.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !accessGroup.isEmpty else { return nil }

        if let bid = bundleIdentifier?.trimmingCharacters(in: .whitespacesAndNewlines), !bid.isEmpty {
            if accessGroup == bid {
                return ""
            }
            let dotBid = "." + bid
            if accessGroup.hasSuffix(dotBid) {
                let prefix = String(accessGroup.dropLast(bid.count))
                if prefix.count >= 2, prefix.hasSuffix(".") {
                    return prefix
                }
            }
        }

        let sharedNoPrefix = bundleIDBase + QuotaWidgetConstants.sharedKeychainGroupSuffix
        if accessGroup == sharedNoPrefix {
            return ""
        }
        if accessGroup.hasSuffix("." + sharedNoPrefix) {
            let prefix = String(accessGroup.dropLast(sharedNoPrefix.count))
            if prefix.count >= 2, prefix.hasSuffix(".") {
                return prefix
            }
        }

        if accessGroup == bundleIDBase || accessGroup.hasPrefix(bundleIDBase + ".") {
            return ""
        }
        if accessGroup.hasSuffix("." + bundleIDBase) {
            let prefix = String(accessGroup.dropLast(bundleIDBase.count))
            if prefix.count >= 2, prefix.hasSuffix(".") {
                return prefix
            }
        }

        // Generic fallback for standard 10-character Apple Team / App ID prefixes (`<TEAMID>.<reverse-dns>`).
        if let dotIdx = accessGroup.firstIndex(of: ".") {
            let team = accessGroup[..<dotIdx]
            let rest = accessGroup[accessGroup.index(after: dotIdx)...]
            if team.count == 10,
               team.allSatisfy({ $0.isASCII && ($0.isLetter || $0.isNumber) }),
               rest.contains(".") {
                return String(team) + "."
            }
        }

        return nil
    }

    private func baseDataProtectionQuery(_ extra: [String: Any]) -> [String: Any] {
        var query = extra
        #if os(macOS)
        // On macOS (e.g. unsigned `swiftc` test binaries), opt into the Data Protection keychain so unsigned
        // processes fail cleanly with `errSecMissingEntitlement` (-34018) instead of touching the login keychain.
        query[kSecUseDataProtectionKeychain as String] = true
        #endif
        return query
    }

    private func resolveSharedAccessGroupLocked() -> PrefixResolution {
        if let cachedPrefix = cachedPrefixLock.withLock({ $0 }) {
            return .resolved(cachedPrefix + bundleIDBase + QuotaWidgetConstants.sharedKeychainGroupSuffix)
        }

        let probeAccount = "app_identifier_prefix_probe.\(bundleIdentifier ?? bundleIDBase)"
        let lookupQuery = baseDataProtectionQuery([
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: Self.prefixProbeService,
            kSecAttrAccount as String: probeAccount,
            kSecReturnAttributes as String: true,
            kSecMatchLimit as String: kSecMatchLimitOne
        ])
        let deleteProbeQuery = baseDataProtectionQuery([
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: Self.prefixProbeService,
            kSecAttrAccount as String: probeAccount
        ])

        var lookupResult: AnyObject?
        let lookupStatus = SecItemCopyMatching(lookupQuery as CFDictionary, &lookupResult)

        if lookupStatus == errSecSuccess {
            if let attrs = lookupResult as? [String: Any],
               let group = attrs[kSecAttrAccessGroup as String] as? String,
               let prefix = Self.extractAppIdentifierPrefix(
                   fromAccessGroup: group,
                   bundleIdentifier: bundleIdentifier,
                   bundleIDBase: bundleIDBase
               ) {
                cachedPrefixLock.withLock { $0 = prefix }
                return .resolved(prefix + bundleIDBase + QuotaWidgetConstants.sharedKeychainGroupSuffix)
            }
            return .missingEntitlement
        }

        if lookupStatus == errSecMissingEntitlement {
            return .missingEntitlement
        }

        if lookupStatus != errSecItemNotFound {
            return .transientFailure(lookupStatus)
        }

        // Probe item does not exist yet in this target's default (first) access group; insert an empty marker
        // so iOS stamps `kSecAttrAccessGroup` with `<AppIdentifierPrefix><PRODUCT_BUNDLE_IDENTIFIER>`.
        let addQuery = baseDataProtectionQuery([
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: Self.prefixProbeService,
            kSecAttrAccount as String: probeAccount,
            kSecValueData as String: Data(),
            kSecAttrAccessible as String: kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly,
            kSecReturnAttributes as String: true
        ])

        var addResult: AnyObject?
        let addStatus = SecItemAdd(addQuery as CFDictionary, &addResult)

        if addStatus == errSecSuccess {
            if let attrs = addResult as? [String: Any],
               let group = attrs[kSecAttrAccessGroup as String] as? String {
                if let prefix = Self.extractAppIdentifierPrefix(
                    fromAccessGroup: group,
                    bundleIdentifier: bundleIdentifier,
                    bundleIDBase: bundleIDBase
                ) {
                    cachedPrefixLock.withLock { $0 = prefix }
                    return .resolved(prefix + bundleIDBase + QuotaWidgetConstants.sharedKeychainGroupSuffix)
                }
                _ = SecItemDelete(deleteProbeQuery as CFDictionary)
                return .missingEntitlement
            }
            var retryResult: AnyObject?
            let retryStatus = SecItemCopyMatching(lookupQuery as CFDictionary, &retryResult)
            if retryStatus == errSecSuccess,
               let attrs = retryResult as? [String: Any],
               let group = attrs[kSecAttrAccessGroup as String] as? String {
                if let prefix = Self.extractAppIdentifierPrefix(
                    fromAccessGroup: group,
                    bundleIdentifier: bundleIdentifier,
                    bundleIDBase: bundleIDBase
                ) {
                    cachedPrefixLock.withLock { $0 = prefix }
                    return .resolved(prefix + bundleIDBase + QuotaWidgetConstants.sharedKeychainGroupSuffix)
                }
                _ = SecItemDelete(deleteProbeQuery as CFDictionary)
                return .missingEntitlement
            }
            if retryStatus == errSecSuccess {
                _ = SecItemDelete(deleteProbeQuery as CFDictionary)
                return .missingEntitlement
            }
            return retryStatus == errSecMissingEntitlement ? .missingEntitlement : .transientFailure(retryStatus)
        }

        if addStatus == errSecDuplicateItem {
            var retryResult: AnyObject?
            let retryStatus = SecItemCopyMatching(lookupQuery as CFDictionary, &retryResult)
            if retryStatus == errSecSuccess,
               let attrs = retryResult as? [String: Any],
               let group = attrs[kSecAttrAccessGroup as String] as? String,
               let prefix = Self.extractAppIdentifierPrefix(
                   fromAccessGroup: group,
                   bundleIdentifier: bundleIdentifier,
                   bundleIDBase: bundleIDBase
               ) {
                cachedPrefixLock.withLock { $0 = prefix }
                return .resolved(prefix + bundleIDBase + QuotaWidgetConstants.sharedKeychainGroupSuffix)
            }
            if retryStatus == errSecSuccess {
                return .missingEntitlement
            }
            return retryStatus == errSecMissingEntitlement ? .missingEntitlement : .transientFailure(retryStatus)
        }

        if addStatus == errSecMissingEntitlement {
            return .missingEntitlement
        }

        return .transientFailure(addStatus)
    }

    public func loadSecrets() -> QuotaWidgetSecretReadResult {
        ioLock.lock()
        defer { ioLock.unlock() }

        let accessGroup: String
        switch resolveSharedAccessGroupLocked() {
        case .resolved(let group):
            accessGroup = group
        case .missingEntitlement:
            logMissingEntitlementOnce(operation: "load")
            return .missingEntitlement
        case .transientFailure(let status):
            Self.logger.warning("Shared widget keychain prefix probe failed during load (OSStatus=\(status, privacy: .public))")
            return .transientFailure(status)
        }

        let query = baseDataProtectionQuery([
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: serviceName,
            kSecAttrAccount as String: accountName,
            kSecAttrAccessGroup as String: accessGroup,
            kSecReturnData as String: true,
            kSecMatchLimit as String: kSecMatchLimitOne
        ])

        var result: AnyObject?
        let status = SecItemCopyMatching(query as CFDictionary, &result)
        if status == errSecSuccess {
            if let data = result as? Data,
               let decoded = try? JSONDecoder().decode(QuotaWidgetSecrets.self, from: data) {
                return .found(decoded.normalized)
            }
            Self.logger.error("Failed to decode shared widget keychain secrets payload")
            return .transientFailure(errSecDecode)
        }
        if status == errSecItemNotFound {
            return .notFound
        }
        if status == errSecMissingEntitlement {
            logMissingEntitlementOnce(operation: "load")
            return .missingEntitlement
        }
        Self.logger.warning("Shared widget keychain load failed (OSStatus=\(status, privacy: .public))")
        return .transientFailure(status)
    }

    public func saveSecrets(_ secrets: QuotaWidgetSecrets) -> QuotaWidgetSecretWriteResult {
        let normalized = secrets.normalized
        guard !normalized.isEmpty else {
            return deleteSecrets()
        }
        guard let data = try? JSONEncoder().encode(normalized) else {
            return .transientFailure(errSecParam)
        }

        ioLock.lock()
        defer { ioLock.unlock() }

        let accessGroup: String
        switch resolveSharedAccessGroupLocked() {
        case .resolved(let group):
            accessGroup = group
        case .missingEntitlement:
            logMissingEntitlementOnce(operation: "save")
            return .missingEntitlement
        case .transientFailure(let status):
            Self.logger.warning("Shared widget keychain prefix probe failed during save (OSStatus=\(status, privacy: .public))")
            return .transientFailure(status)
        }

        let query = baseDataProtectionQuery([
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: serviceName,
            kSecAttrAccount as String: accountName,
            kSecAttrAccessGroup as String: accessGroup
        ])
        let attributesToUpdate: [String: Any] = [
            kSecValueData as String: data,
            kSecAttrAccessible as String: kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
        ]

        let updateStatus = SecItemUpdate(query as CFDictionary, attributesToUpdate as CFDictionary)
        if updateStatus == errSecSuccess {
            return .success
        }
        if updateStatus == errSecItemNotFound {
            var insertQuery = query
            insertQuery[kSecValueData as String] = data
            insertQuery[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
            let addStatus = SecItemAdd(insertQuery as CFDictionary, nil)
            if addStatus == errSecSuccess {
                return .success
            }
            if addStatus == errSecDuplicateItem {
                let retryStatus = SecItemUpdate(query as CFDictionary, attributesToUpdate as CFDictionary)
                return classifyWriteStatus(retryStatus, operation: "save")
            }
            return classifyWriteStatus(addStatus, operation: "save")
        }
        // Never delete existing shared credentials on transient lock/interaction/entitlement errors.
        return classifyWriteStatus(updateStatus, operation: "save")
    }

    public func deleteSecrets() -> QuotaWidgetSecretWriteResult {
        ioLock.lock()
        defer { ioLock.unlock() }

        let accessGroup: String
        switch resolveSharedAccessGroupLocked() {
        case .resolved(let group):
            accessGroup = group
        case .missingEntitlement:
            logMissingEntitlementOnce(operation: "delete")
            return .missingEntitlement
        case .transientFailure(let status):
            Self.logger.warning("Shared widget keychain prefix probe failed during delete (OSStatus=\(status, privacy: .public))")
            return .transientFailure(status)
        }

        let query = baseDataProtectionQuery([
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: serviceName,
            kSecAttrAccount as String: accountName,
            kSecAttrAccessGroup as String: accessGroup
        ])
        let status = SecItemDelete(query as CFDictionary)
        if status == errSecSuccess || status == errSecItemNotFound {
            return .success
        }
        return classifyWriteStatus(status, operation: "delete")
    }

    private func classifyWriteStatus(_ status: OSStatus, operation: String) -> QuotaWidgetSecretWriteResult {
        if status == errSecSuccess {
            return .success
        }
        if status == errSecMissingEntitlement {
            logMissingEntitlementOnce(operation: operation)
            return .missingEntitlement
        }
        Self.logger.warning("Shared widget keychain \(operation, privacy: .public) failed (OSStatus=\(status, privacy: .public))")
        return .transientFailure(status)
    }

    private func logMissingEntitlementOnce(operation: String) {
        let shouldLog = loggedMissingEntitlementLock.withLock { logged -> Bool in
            if logged { return false }
            logged = true
            return true
        }
        if shouldLog {
            Self.logger.warning("Shared widget keychain \(operation, privacy: .public) unavailable (errSecMissingEntitlement -34018); verify keychain-access-groups entitlement on signed builds.")
        }
    }
}

// MARK: - Lightweight Wire DTOs (decoded by both Main App and ActivityExtension)

nonisolated private struct QuotaWireResponse: Decodable, Sendable {
    let currentAccount: QuotaWireAccount?
    let updatedAt: Int64?

    enum CodingKeys: String, CodingKey {
        case currentAccount = "current_account"
        case updatedAt = "updated_at"
    }
}

nonisolated private struct QuotaWireAccount: Decodable, Sendable {
    let email: String?
    let name: String?
    let subscriptionTier: String?
    let claude5h: QuotaWireBucket?
    let claudeWeekly: QuotaWireBucket?
    let gemini5h: QuotaWireBucket?
    let geminiWeekly: QuotaWireBucket?

    enum CodingKeys: String, CodingKey {
        case email, name
        case subscriptionTier = "subscription_tier"
        case claude5h = "claude_5h"
        case claudeWeekly = "claude_weekly"
        case gemini5h = "gemini_5h"
        case geminiWeekly = "gemini_weekly"
    }
}

nonisolated private struct QuotaWireBucket: Decodable, Sendable {
    let remainingFraction: Double?
    let remainingPercent: Double?
    let resetTime: String?
    let resetFriendly: String?

    enum CodingKeys: String, CodingKey {
        case remainingFraction = "remaining_fraction"
        case remainingPercent = "remaining_percent"
        case resetTime = "reset_time"
        case resetFriendly = "reset_friendly"
    }

    var resolvedPercent: Double {
        if let p = remainingPercent {
            return p
        }
        if let f = remainingFraction {
            return f * 100.0
        }
        return 0
    }
}

nonisolated private struct TrajectoriesWireResponse: Decodable, Sendable {
    let trajectorySummaries: [String: TrajectoryWireSummary]?
}

nonisolated private struct TrajectoryWireSummary: Decodable, Sendable {
    let summary: String?
    let stepCount: Int?
    let lastModifiedTime: String?
    let status: String?
    let workspaces: [TrajectoryWireWorkspace]?
    let annotations: TrajectoryWireAnnotations?
    let trajectoryMetadata: TrajectoryWireMetadata?
    let needsInput: Bool?
    let hasError: Bool?
    let parentConversationId: String?
    let nestingDepth: Int?
    let hasRunningTasks: Bool?
    let runningTaskCount: Int?
    let hasRunningSubagents: Bool?
    let notFullyIdle: Bool?
    let backgroundTaskCount: Int?
    let workspaceName: String?
    let isScheduledTask: Bool?
    let resolvedStatus: String?
    let isWorking: Bool?
    let isUnread: Bool?
    let isSideQuestion: Bool?

    var isSubagent: Bool {
        if let parent = parentConversationId?.trimmingCharacters(in: .whitespacesAndNewlines), !parent.isEmpty {
            return true
        }
        if let depth = nestingDepth, depth > 0 {
            return true
        }
        if let meta = trajectoryMetadata {
            if let parent = meta.parentConversationId?.trimmingCharacters(in: .whitespacesAndNewlines), !parent.isEmpty {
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

nonisolated private struct TrajectoryWireWorkspace: Decodable, Sendable {
    let workspaceFolderAbsoluteUri: String?
}

nonisolated private struct TrajectoryWireAnnotations: Decodable, Sendable {
    let title: String?
    let lastUserViewTime: String?
    let markedAsUnread: Bool?
    let archived: Bool?
    let pinned: Bool?
}

nonisolated private struct TrajectoryWireMetadata: Decodable, Sendable {
    let workspaceUris: [String]?
    let parentConversationId: String?
    let nestingDepth: Int?
    let isBattleModeFork: Bool?
    let hasSubagentSpec: Bool?

    enum CodingKeys: String, CodingKey {
        case workspaceUris, parentConversationId, nestingDepth, isBattleModeFork
        case subagentSpec, agentScript
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        workspaceUris = try c.decodeIfPresent([String].self, forKey: .workspaceUris)
        parentConversationId = try c.decodeIfPresent(String.self, forKey: .parentConversationId)
        nestingDepth = try c.decodeIfPresent(Int.self, forKey: .nestingDepth)
        isBattleModeFork = try c.decodeIfPresent(Bool.self, forKey: .isBattleModeFork)
        let scriptProbe = try? c.decodeIfPresent(AgentScriptSubagentProbe.self, forKey: .agentScript)
        hasSubagentSpec = c.contains(.subagentSpec) || (scriptProbe?.hidden == true) || (scriptProbe?.subagent == true)
    }

    private nonisolated struct AgentScriptSubagentProbe: Decodable {
        let hidden: Bool?
        let subagent: Bool?
    }
}

// MARK: - Shared App Group Store & Background Fetcher

nonisolated public final class QuotaWidgetStore: Sendable {
    public static let shared = QuotaWidgetStore()

    private static let logger = Logger(
        subsystem: QuotaWidgetConstants.bundleIDBase,
        category: "QuotaWidgetStore"
    )

    private let containerURLProvider: @Sendable () -> URL?
    private let secretStore: any QuotaWidgetSecretStore
    private let configIOLock = NSLock()
    private let lastConversationsReloadLock = OSAllocatedUnfairLock<Date?>(initialState: nil)
    private let containerBackupExcludedLock = OSAllocatedUnfairLock<Bool>(initialState: false)
    private let quotaPublishGenerationLock = OSAllocatedUnfairLock<UInt64>(initialState: 0)
    private let conversationsPublishGenerationLock = OSAllocatedUnfairLock<UInt64>(initialState: 0)
    private let widgetPublishQueue = DispatchQueue(label: "com.multigravity.widget_snapshot_publish", qos: .utility)
    private static let clockSkewOffsetsLock = OSAllocatedUnfairLock<[String: Int64]>(initialState: [:])

    private convenience init() {
        self.init(
            containerURLProvider: {
                FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: QuotaWidgetConstants.appGroupID)
            },
            secretStore: KeychainQuotaWidgetSecretStore.shared
        )
    }

    public init(
        containerURLProvider: @escaping @Sendable () -> URL?,
        secretStore: any QuotaWidgetSecretStore
    ) {
        self.containerURLProvider = containerURLProvider
        self.secretStore = secretStore
    }

    private var containerURL: URL? {
        containerURLProvider()
    }

    private var snapshotURL: URL? {
        containerURL?.appendingPathComponent(QuotaWidgetConstants.snapshotFileName)
    }

    private var conversationsSnapshotURL: URL? {
        containerURL?.appendingPathComponent(QuotaWidgetConstants.conversationsSnapshotFileName)
    }

    private var configURL: URL? {
        containerURL?.appendingPathComponent(QuotaWidgetConstants.configFileName)
    }

    private var gatewayHostsURL: URL? {
        containerURL?.appendingPathComponent(QuotaWidgetConstants.gatewayHostsFileName)
    }

    private var notificationCenterSummaryURL: URL? {
        containerURL?.appendingPathComponent(QuotaWidgetConstants.notificationCenterSummaryFileName)
    }

    private var liveActivitySummaryVisibilityURL: URL? {
        containerURL?.appendingPathComponent(QuotaWidgetConstants.liveActivitySummaryVisibilityFileName)
    }

    private var liveActivityShowStopButtonURL: URL? {
        containerURL?.appendingPathComponent(QuotaWidgetConstants.liveActivityShowStopButtonFileName)
    }

    private var liveActivityShowApprovalButtonsURL: URL? {
        containerURL?.appendingPathComponent(QuotaWidgetConstants.liveActivityShowApprovalButtonsFileName)
    }

    private var appThemeModeURL: URL? {
        containerURL?.appendingPathComponent(QuotaWidgetConstants.appThemeModeFileName)
    }

    // MARK: Quota Snapshot Persistence

    public func loadSnapshot() -> QuotaWidgetSnapshot? {
        guard let url = snapshotURL,
              let data = try? Data(contentsOf: url) else {
            return nil
        }
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .iso8601
        return try? decoder.decode(QuotaWidgetSnapshot.self, from: data)
    }

    private static func markExcludedFromBackup(_ url: URL) {
        var mutableURL = url
        var values = URLResourceValues()
        values.isExcludedFromBackup = true
        try? mutableURL.setResourceValues(values)
    }

    /// Marks the App Group container directory as excluded from iCloud/iTunes backup before writing
    /// files so atomic temporary files inherit backup exclusion from creation.
    private func ensureParentDirectoryExcludedFromBackup(for fileURL: URL) {
        let shouldMark = containerBackupExcludedLock.withLock { marked -> Bool in
            if marked { return false }
            marked = true
            return true
        }
        if shouldMark {
            Self.markExcludedFromBackup(fileURL.deletingLastPathComponent())
        }
    }

    public func saveSnapshot(_ snapshot: QuotaWidgetSnapshot) {
        guard let url = snapshotURL else { return }
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        guard let data = try? encoder.encode(snapshot) else { return }
        ensureParentDirectoryExcludedFromBackup(for: url)
        try? data.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        Self.markExcludedFromBackup(url)
    }

    public func clearSnapshot() {
        guard let url = snapshotURL else { return }
        try? FileManager.default.removeItem(at: url)
    }

    // MARK: Conversations Snapshot Persistence

    public func loadConversationsSnapshot() -> AgentConversationsWidgetSnapshot? {
        guard let url = conversationsSnapshotURL,
              let data = try? Data(contentsOf: url) else {
            return nil
        }
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .iso8601
        return try? decoder.decode(AgentConversationsWidgetSnapshot.self, from: data)
    }

    public func saveConversationsSnapshot(_ snapshot: AgentConversationsWidgetSnapshot) {
        guard let url = conversationsSnapshotURL else { return }
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        guard let data = try? encoder.encode(snapshot) else { return }
        ensureParentDirectoryExcludedFromBackup(for: url)
        try? data.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        Self.markExcludedFromBackup(url)
    }

    public func clearConversationsSnapshot() {
        guard let url = conversationsSnapshotURL else { return }
        try? FileManager.default.removeItem(at: url)
    }

    // MARK: Non-Secret Gateway Host List Persistence (for iOS 18+ ControlWidget host routing)

    public func loadGatewayHosts() -> [WidgetGatewayHostSummary] {
        guard let url = gatewayHostsURL,
              let data = try? Data(contentsOf: url) else {
            return []
        }
        return (try? JSONDecoder().decode([WidgetGatewayHostSummary].self, from: data)) ?? []
    }

    public func saveGatewayHosts(_ hosts: [WidgetGatewayHostSummary]) {
        guard let url = gatewayHostsURL else { return }
        guard let data = try? JSONEncoder().encode(hosts) else { return }
        ensureParentDirectoryExcludedFromBackup(for: url)
        try? data.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        Self.markExcludedFromBackup(url)
    }

    public func clearGatewayHosts() {
        guard let url = gatewayHostsURL else { return }
        try? FileManager.default.removeItem(at: url)
    }

    // MARK: Non-Secret Notification Center Counters Persistence (for iOS 18+ ControlWidget)

    public func loadNotificationCenterSummary() -> NotificationCenterWidgetSummary? {
        guard let url = notificationCenterSummaryURL,
              let data = try? Data(contentsOf: url) else {
            return nil
        }
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .iso8601
        return try? decoder.decode(NotificationCenterWidgetSummary.self, from: data)
    }

    public func saveNotificationCenterSummary(_ summary: NotificationCenterWidgetSummary) {
        guard let url = notificationCenterSummaryURL else { return }
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        guard let data = try? encoder.encode(summary) else { return }
        ensureParentDirectoryExcludedFromBackup(for: url)
        try? data.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        Self.markExcludedFromBackup(url)
    }

    public func clearNotificationCenterSummary() {
        guard let url = notificationCenterSummaryURL else { return }
        try? FileManager.default.removeItem(at: url)
    }

    // MARK: Endpoint Config Persistence

    private func loadRawDiskConfigLocked() -> QuotaWidgetEndpointConfig? {
        guard let url = configURL,
              let data = try? Data(contentsOf: url) else {
            return nil
        }
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .iso8601
        return try? decoder.decode(QuotaWidgetEndpointConfig.self, from: data)
    }

    public func loadConfig() -> QuotaWidgetEndpointConfig? {
        configIOLock.lock()
        defer { configIOLock.unlock() }

        guard let diskConfig = loadRawDiskConfigLocked() else {
            return nil
        }

        let keychainSecrets: QuotaWidgetSecrets?
        switch secretStore.loadSecrets() {
        case .found(let secrets):
            keychainSecrets = secrets
        case .notFound, .missingEntitlement, .transientFailure:
            keychainSecrets = nil
        }

        let mergedSecrets = QuotaWidgetSecrets(
            deviceToken: QuotaWidgetSecrets.nonEmpty(keychainSecrets?.deviceToken)
                ?? QuotaWidgetSecrets.nonEmpty(diskConfig.deviceToken),
            e2eeKeyB64: QuotaWidgetSecrets.nonEmpty(keychainSecrets?.e2eeKeyB64)
                ?? QuotaWidgetSecrets.nonEmpty(diskConfig.e2eeKeyB64),
            cfAccessClientId: QuotaWidgetSecrets.nonEmpty(keychainSecrets?.cfAccessClientId)
                ?? QuotaWidgetSecrets.nonEmpty(diskConfig.cfAccessClientId),
            cfAccessClientSecret: QuotaWidgetSecrets.nonEmpty(keychainSecrets?.cfAccessClientSecret)
                ?? QuotaWidgetSecrets.nonEmpty(diskConfig.cfAccessClientSecret)
        )
        return diskConfig.replacingSecrets(mergedSecrets)
    }

    public func saveConfig(_ config: QuotaWidgetEndpointConfig) {
        configIOLock.lock()
        defer { configIOLock.unlock() }

        guard let url = configURL else { return }

        let secrets = config.extractedSecrets
        let configToWrite: QuotaWidgetEndpointConfig

        if secrets.isEmpty {
            let deleteResult = secretStore.deleteSecrets()
            switch deleteResult {
            case .success:
                break
            case .missingEntitlement:
                Self.logger.warning("Shared widget keychain delete skipped (missing entitlement); writing scrubbed config.")
            case .transientFailure(let status):
                Self.logger.warning("Shared widget keychain delete failed transiently (OSStatus=\(status, privacy: .public)); writing scrubbed config.")
            }
            configToWrite = config.scrubbingSecrets()
        } else {
            let writeResult = secretStore.saveSecrets(secrets)
            switch writeResult {
            case .success:
                configToWrite = config.scrubbingSecrets()
            case .missingEntitlement:
                // Unsigned / CLI environments without keychain-access-groups entitlement:
                // retain credentials in JSON so unsigned dev/test harnesses do not silently drop them.
                Self.logger.warning("Shared widget keychain save unavailable (missing entitlement); retaining credentials in widget config JSON for unsigned environment.")
                configToWrite = config
            case .transientFailure(let status):
                // Signed build hit a transient Keychain error (e.g. errSecInteractionNotAllowed before first unlock):
                // 1) Existing Keychain secrets remain intact (never deleted/poisoned).
                // 2) Do NOT leak new plaintext secrets onto disk if disk is already scrubbed/new.
                // 3) Preserve any unmigrated legacy disk secrets until Keychain write succeeds.
                Self.logger.warning("Shared widget keychain save failed transiently (OSStatus=\(status, privacy: .public)); preserving existing secret storage state without writing new plaintext secrets to disk.")
                let existingDiskSecrets = loadRawDiskConfigLocked()?.extractedSecrets ?? QuotaWidgetSecrets()
                configToWrite = config.replacingSecrets(existingDiskSecrets)
            }
        }

        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        guard let data = try? encoder.encode(configToWrite) else { return }
        ensureParentDirectoryExcludedFromBackup(for: url)
        try? data.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        Self.markExcludedFromBackup(url)
    }

    public func clearAll() {
        configIOLock.lock()
        defer { configIOLock.unlock() }

        let deleteResult = secretStore.deleteSecrets()
        switch deleteResult {
        case .success:
            break
        case .missingEntitlement:
            Self.logger.warning("Shared widget keychain clear skipped (missing entitlement).")
        case .transientFailure(let status):
            Self.logger.warning("Shared widget keychain clear failed (OSStatus=\(status, privacy: .public)).")
        }

        clearSnapshot()
        clearConversationsSnapshot()
        clearGatewayHosts()
        clearNotificationCenterSummary()
        if let url = configURL {
            try? FileManager.default.removeItem(at: url)
        }
    }

    // MARK: Live Activity Summary Visibility Persistence (Device-local, survives unpair)

    public func loadLiveActivitySummaryVisibility() -> LiveActivitySummaryVisibility {
        if let url = liveActivitySummaryVisibilityURL,
           let raw = try? String(contentsOf: url, encoding: .utf8),
           let parsed = LiveActivitySummaryVisibility.fromStored(raw) {
            return parsed
        }
        if let sharedDefaults = UserDefaults(suiteName: QuotaWidgetConstants.appGroupID),
           let raw = sharedDefaults.string(forKey: QuotaWidgetConstants.liveActivitySummaryVisibilityKey),
           let parsed = LiveActivitySummaryVisibility.fromStored(raw) {
            return parsed
        }
        return .always
    }

    public func saveLiveActivitySummaryVisibility(_ visibility: LiveActivitySummaryVisibility) {
        if let sharedDefaults = UserDefaults(suiteName: QuotaWidgetConstants.appGroupID) {
            sharedDefaults.set(visibility.rawValue, forKey: QuotaWidgetConstants.liveActivitySummaryVisibilityKey)
        }
        if let url = liveActivitySummaryVisibilityURL,
           let data = visibility.rawValue.data(using: .utf8) {
            try? data.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
            Self.markExcludedFromBackup(url)
        }
    }

    // MARK: Live Activity Interactive Action Button Preferences (Device-local, survives unpair)

    private static func parseStoredBool(_ raw: String?) -> Bool? {
        switch raw?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "1", "true", "yes":
            return true
        case "0", "false", "no":
            return false
        default:
            return nil
        }
    }

    public func loadLiveActivityShowStopButton() -> Bool {
        if let url = liveActivityShowStopButtonURL,
           let raw = try? String(contentsOf: url, encoding: .utf8),
           let parsed = Self.parseStoredBool(raw) {
            return parsed
        }
        if let sharedDefaults = UserDefaults(suiteName: QuotaWidgetConstants.appGroupID),
           let saved = sharedDefaults.object(forKey: QuotaWidgetConstants.liveActivityShowStopButtonKey) as? Bool {
            return saved
        }
        return true
    }

    public func saveLiveActivityShowStopButton(_ enabled: Bool) {
        if let sharedDefaults = UserDefaults(suiteName: QuotaWidgetConstants.appGroupID) {
            sharedDefaults.set(enabled, forKey: QuotaWidgetConstants.liveActivityShowStopButtonKey)
        }
        if let url = liveActivityShowStopButtonURL,
           let data = (enabled ? "1" : "0").data(using: .utf8) {
            try? data.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
            Self.markExcludedFromBackup(url)
        }
    }

    public func loadLiveActivityShowApprovalButtons() -> Bool {
        if let url = liveActivityShowApprovalButtonsURL,
           let raw = try? String(contentsOf: url, encoding: .utf8),
           let parsed = Self.parseStoredBool(raw) {
            return parsed
        }
        if let sharedDefaults = UserDefaults(suiteName: QuotaWidgetConstants.appGroupID),
           let saved = sharedDefaults.object(forKey: QuotaWidgetConstants.liveActivityShowApprovalButtonsKey) as? Bool {
            return saved
        }
        return true
    }

    public func saveLiveActivityShowApprovalButtons(_ enabled: Bool) {
        if let sharedDefaults = UserDefaults(suiteName: QuotaWidgetConstants.appGroupID) {
            sharedDefaults.set(enabled, forKey: QuotaWidgetConstants.liveActivityShowApprovalButtonsKey)
        }
        if let url = liveActivityShowApprovalButtonsURL,
           let data = (enabled ? "1" : "0").data(using: .utf8) {
            try? data.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
            Self.markExcludedFromBackup(url)
        }
    }

    // MARK: App Appearance / Theme Mode Persistence (Device-local, survives unpair)

    public func loadAppThemeMode() -> LiveActivityAppearancePreference {
        if let url = appThemeModeURL,
           let raw = try? String(contentsOf: url, encoding: .utf8),
           let parsed = LiveActivityAppearancePreference.fromStored(raw) {
            return parsed
        }
        if let sharedDefaults = UserDefaults(suiteName: QuotaWidgetConstants.appGroupID),
           let raw = sharedDefaults.string(forKey: QuotaWidgetConstants.appThemeModeKey),
           let parsed = LiveActivityAppearancePreference.fromStored(raw) {
            return parsed
        }
        return .system
    }

    public func saveAppThemeMode(_ mode: LiveActivityAppearancePreference) {
        if let sharedDefaults = UserDefaults(suiteName: QuotaWidgetConstants.appGroupID) {
            sharedDefaults.set(mode.rawValue, forKey: QuotaWidgetConstants.appThemeModeKey)
        }
        if let url = appThemeModeURL,
           let data = mode.rawValue.data(using: .utf8) {
            try? data.write(to: url, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
            Self.markExcludedFromBackup(url)
        }
    }

    public func saveAppThemeMode(rawValue: String) {
        saveAppThemeMode(LiveActivityAppearancePreference.fromStored(rawValue) ?? .system)
    }

    public func reloadWidgetTimelines() {
        WidgetCenter.shared.reloadTimelines(ofKind: QuotaWidgetConstants.widgetKind)
        WidgetCenter.shared.reloadTimelines(ofKind: QuotaWidgetConstants.agentWidgetKind)
        reloadControlCenterControls()
    }

    public func reloadControlCenterControls() {
        #if os(iOS)
        if #available(iOS 18.0, *) {
            ControlCenter.shared.reloadAllControls()
        }
        #endif
    }

    public func reloadControlCenterControl(ofKind kind: String) {
        #if os(iOS)
        if #available(iOS 18.0, *) {
            ControlCenter.shared.reloadControls(ofKind: kind)
        }
        #endif
    }

    private nonisolated struct ResetDateFormatters: @unchecked Sendable {
        let frac: ISO8601DateFormatter
        let std: ISO8601DateFormatter
        let fallback: DateFormatter

        init() {
            let fFrac = ISO8601DateFormatter()
            fFrac.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
            self.frac = fFrac

            let fStd = ISO8601DateFormatter()
            fStd.formatOptions = [.withInternetDateTime]
            self.std = fStd

            let df = DateFormatter()
            df.locale = Locale(identifier: "en_US_POSIX")
            df.timeZone = TimeZone(secondsFromGMT: 0)
            df.dateFormat = "yyyy-MM-dd'T'HH:mm:ss"
            self.fallback = df
        }
    }

    private static let resetDateFormattersLock = OSAllocatedUnfairLock(initialState: ResetDateFormatters())

    /// Parses gateway ISO8601 timestamps into a `Date` for native WidgetKit ticking countdowns.
    public static func parseResetDate(_ raw: String?) -> Date? {
        guard let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines), !trimmed.isEmpty else {
            return nil
        }
        return resetDateFormattersLock.withLock { fmts in
            if let d = fmts.frac.date(from: trimmed) {
                return d
            }
            if let d = fmts.std.date(from: trimmed) {
                return d
            }
            let clean = trimmed.components(separatedBy: ".").first ?? trimmed
            return fmts.fallback.date(from: clean)
        }
    }

    // MARK: Background Network Fetchers (Widget Extension)

    /// Max raw response size (2.5 MB) decoded inside `ActivityExtension` to stay safely below iOS's ~30 MB Jetsam ceiling.
    private static let maxExtensionPayloadBytes = 2_500_000

    private static func isPrivateWidgetIPv4(_ addr: in_addr) -> Bool {
        let ip = UInt32(bigEndian: addr.s_addr)
        let a = (ip >> 24) & 0xFF
        let b = (ip >> 16) & 0xFF
        if a == 10 || a == 127 || a == 0 { return true }
        if a == 172 && (16...31).contains(b) { return true }
        if a == 192 && b == 168 { return true }
        if a == 100 && (64...127).contains(b) { return true }
        if a == 169 && b == 254 { return true }
        return false
    }

    private static func isLocalOrPrivateWidgetHost(_ rawHost: String) -> Bool {
        var host = rawHost
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
            .lowercased()
        while host.hasSuffix(".") { host.removeLast() }
        guard !host.isEmpty else { return false }
        if host == "localhost" || host.hasSuffix(".local") || host.hasSuffix(".internal") || host.hasSuffix(".ts.net") {
            return true
        }
        var v4 = in_addr()
        if host.withCString({ inet_pton(AF_INET, $0, &v4) }) == 1 {
            return isPrivateWidgetIPv4(v4)
        }
        var v6 = in6_addr()
        if host.withCString({ inet_pton(AF_INET6, $0, &v6) }) == 1 {
            return withUnsafeBytes(of: &v6) { raw -> Bool in
                guard raw.count == 16 else { return false }
                let bytes = Array(raw)
                if bytes[0..<15].allSatisfy({ $0 == 0 }) && (bytes[15] == 0 || bytes[15] == 1) {
                    return true
                }
                if (bytes[0] & 0xFE) == 0xFC { return true }
                if bytes[0] == 0xFE && (bytes[1] & 0xC0) == 0x80 { return true }
                if bytes[0..<10].allSatisfy({ $0 == 0 }) && bytes[10] == 0xFF && bytes[11] == 0xFF {
                    var mapped = in_addr()
                    let rawIP = (UInt32(bytes[12]) << 24)
                        | (UInt32(bytes[13]) << 16)
                        | (UInt32(bytes[14]) << 8)
                        | UInt32(bytes[15])
                    mapped.s_addr = rawIP.bigEndian
                    return isPrivateWidgetIPv4(mapped)
                }
                return false
            }
        }
        return false
    }

    private static func inflateRawBounded(_ data: Data, maxBytes: Int) -> Data? {
        guard !data.isEmpty else { return Data() }
        guard maxBytes > 0 else { return nil }
        let dummy = UnsafeMutablePointer<UInt8>.allocate(capacity: 1)
        dummy.initialize(to: 0)
        defer { dummy.deallocate() }
        var stream = compression_stream(
            dst_ptr: dummy,
            dst_size: 0,
            src_ptr: UnsafePointer(dummy),
            src_size: 0,
            state: nil
        )
        guard compression_stream_init(&stream, COMPRESSION_STREAM_DECODE, COMPRESSION_ZLIB) == COMPRESSION_STATUS_OK else {
            return nil
        }
        defer { compression_stream_destroy(&stream) }

        let chunkSize = 32 * 1024
        var dstBuffer = [UInt8](repeating: 0, count: chunkSize)
        var output = Data()
        output.reserveCapacity(min(data.count * 2, min(maxBytes, 128 * 1024)))

        let ok: Bool = data.withUnsafeBytes { rawSrc in
            guard let srcBase = rawSrc.bindMemory(to: UInt8.self).baseAddress else { return false }
            stream.src_ptr = srcBase
            stream.src_size = rawSrc.count
            while true {
                let status: compression_status = dstBuffer.withUnsafeMutableBufferPointer { dstBuf in
                    stream.dst_ptr = dstBuf.baseAddress!
                    stream.dst_size = dstBuf.count
                    return compression_stream_process(&stream, Int32(COMPRESSION_STREAM_FINALIZE.rawValue))
                }
                let produced = chunkSize - stream.dst_size
                if produced > 0 {
                    if output.count + produced > maxBytes {
                        return false
                    }
                    output.append(dstBuffer, count: produced)
                }
                switch status {
                case COMPRESSION_STATUS_END:
                    return true
                case COMPRESSION_STATUS_OK:
                    if produced == 0 && stream.src_size == 0 {
                        return false
                    }
                default:
                    return false
                }
            }
        }
        return ok ? output : nil
    }

    private nonisolated final class WidgetRedirectGuardDelegate: NSObject, URLSessionTaskDelegate, @unchecked Sendable {
        func urlSession(
            _ session: URLSession,
            task: URLSessionTask,
            willPerformHTTPRedirection response: HTTPURLResponse,
            newRequest request: URLRequest,
            completionHandler: @escaping (URLRequest?) -> Void
        ) {
            guard let origURL = task.originalRequest?.url ?? response.url,
                  let nextURL = request.url,
                  let s1 = origURL.scheme?.lowercased(),
                  let s2 = nextURL.scheme?.lowercased(),
                  s1 == s2,
                  let h1 = origURL.host?.lowercased(),
                  let h2 = nextURL.host?.lowercased(),
                  !h1.isEmpty, h1 == h2,
                  nextURL.user == nil,
                  nextURL.password == nil else {
                completionHandler(nil)
                return
            }
            let defaultPort = (s1 == "https") ? 443 : 80
            guard (origURL.port ?? defaultPort) == (nextURL.port ?? defaultPort) else {
                completionHandler(nil)
                return
            }
            completionHandler(request)
        }
    }

    private static func decodeBase64Flexible(_ raw: String) -> Data? {
        var s = raw.trimmingCharacters(in: .whitespacesAndNewlines)
            .replacingOccurrences(of: "-", with: "+")
            .replacingOccurrences(of: "_", with: "/")
        guard !s.isEmpty else { return nil }
        let rem = s.count % 4
        if rem > 0 { s += String(repeating: "=", count: 4 - rem) }
        return Data(base64Encoded: s)
    }

    /// Executes a widget HTTP request, automatically encrypting via `POST /api/v1/e2ee/rpc` when
    /// talking to a `r-*` relay host (or retrying encrypted if the gateway replies HTTP 426).
    private static func sendWidgetRequest(
        session: URLSession,
        baseURL: URL,
        method: String,
        path: String,
        headers: [String: String],
        body: Data?,
        config: QuotaWidgetEndpointConfig
    ) async -> Data? {
        let scheme = baseURL.scheme?.lowercased() ?? ""
        let host = (baseURL.host ?? "").trimmingCharacters(in: CharacterSet(charactersIn: "[]")).lowercased()
        let isPrivateHost = isLocalOrPrivateWidgetHost(host)
        guard !host.isEmpty,
              baseURL.user == nil,
              baseURL.password == nil,
              (scheme == "https" || (scheme == "http" && isPrivateHost)) else {
            return nil
        }
        let cfAccessPair: (clientId: String, clientSecret: String)? = {
            guard scheme == "https", !isPrivateHost,
                  let allowedOrigin = config.cfAccessOrigin?.trimmingCharacters(in: .whitespacesAndNewlines),
                  !allowedOrigin.isEmpty,
                  let cid = config.cfAccessClientId?.trimmingCharacters(in: .whitespacesAndNewlines),
                  !cid.isEmpty,
                  let csec = config.cfAccessClientSecret?.trimmingCharacters(in: .whitespacesAndNewlines),
                  !csec.isEmpty else {
                return nil
            }
            let currentOrigin = "https://\(host):\(baseURL.port ?? 443)"
            return currentOrigin == allowedOrigin ? (cid, csec) : nil
        }()

        let hasE2EE: (deviceID: String, key: Data)? = {
            guard let devID = config.deviceID?.trimmingCharacters(in: .whitespacesAndNewlines), !devID.isEmpty,
                  let keyB64 = config.e2eeKeyB64,
                  let rawKey = decodeBase64Flexible(keyB64), rawKey.count == 32 else {
                return nil
            }
            return (devID, rawKey)
        }()

        func generateWidgetRequestID() -> String {
            var bytes = [UInt8](repeating: 0, count: 16)
            if SecRandomCopyBytes(kSecRandomDefault, bytes.count, &bytes) == errSecSuccess {
                return bytes.map { String(format: "%02x", $0) }.joined()
            }
            return UUID().uuidString.replacingOccurrences(of: "-", with: "").lowercased()
        }

        func parseClockSkewServerTsMs(statusCode: Int, data: Data) -> Int64? {
            guard statusCode == 401,
                  let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
                  let errCode = obj["error"] as? String,
                  errCode == "e2ee_replay_clock_skew" else {
                return nil
            }
            if let ts = obj["server_ts_ms"] as? Int64 { return ts }
            if let ts = obj["server_ts_ms"] as? Int { return Int64(ts) }
            if let ts = obj["server_ts_ms"] as? Double { return Int64(ts) }
            return nil
        }

        func sendEncrypted(deviceID: String, key: Data) async -> Data? {
            struct InnerReq: Encodable {
                let m: String
                let p: String
                let h: [String: String]?
                let b: String?
                let ts: Int64
                let id: String
            }
            struct InnerResp: Decodable {
                let s: Int
                let b: String?
            }
            let normalizedPath = path.hasPrefix("/") ? path : "/\(path)"
            let rpcURL = baseURL.appendingPathComponent("api/v1/e2ee/rpc")
            let symKey = SymmetricKey(data: key)
            let c2sAAD = Data("mgy-e2ee-v1:\(deviceID):c2s".utf8)
            let s2cAAD = Data("mgy-e2ee-v1:\(deviceID):s2c".utf8)

            var encResp = Data()
            var succeeded = false
            for attempt in 0..<2 {
                let offsetMs = Self.clockSkewOffsetsLock.withLock { $0[host] ?? 0 }
                let nowMs = Int64((Date().timeIntervalSince1970 * 1000.0).rounded())
                let inner = InnerReq(
                    m: method,
                    p: normalizedPath,
                    h: headers.isEmpty ? nil : headers,
                    b: body.flatMap { $0.isEmpty ? nil : $0.base64EncodedString() },
                    ts: nowMs + offsetMs,
                    id: generateWidgetRequestID()
                )
                guard let plain = try? JSONEncoder().encode(inner),
                      let sealed = try? AES.GCM.seal(plain, using: symKey, authenticating: c2sAAD),
                      let combined = sealed.combined else {
                    return nil
                }
                var req = URLRequest(url: rpcURL)
                req.httpMethod = "POST"
                req.timeoutInterval = 2.8
                req.setValue("application/octet-stream", forHTTPHeaderField: "Content-Type")
                req.setValue(deviceID, forHTTPHeaderField: "X-Mgy-E2EE-Device")
                req.setValue("bin2,flate", forHTTPHeaderField: "X-Mgy-E2EE-Enc")
                if let cf = cfAccessPair {
                    req.setValue(cf.clientId, forHTTPHeaderField: "CF-Access-Client-Id")
                    req.setValue(cf.clientSecret, forHTTPHeaderField: "CF-Access-Client-Secret")
                }
                req.httpBody = combined

                guard let (respData, resp) = try? await session.data(for: req),
                      let http = resp as? HTTPURLResponse else {
                    return nil
                }
                if attempt == 0, let serverTsMs = parseClockSkewServerTsMs(statusCode: http.statusCode, data: respData) {
                    let localMs = Int64((Date().timeIntervalSince1970 * 1000.0).rounded())
                    Self.clockSkewOffsetsLock.withLock { $0[host] = serverTsMs - localMs }
                    continue
                }
                guard http.statusCode == 200 else {
                    return nil
                }
                encResp = respData
                succeeded = true
                break
            }

            guard succeeded,
                  encResp.count >= 28,
                  let box = try? AES.GCM.SealedBox(combined: encResp),
                  let respPlain = try? AES.GCM.open(
                      box,
                      using: symKey,
                      authenticating: s2cAAD
                  ),
                  let firstByte = respPlain.first else {
                return nil
            }
            let status: Int
            let data: Data
            if firstByte == 0x01 || firstByte == 0x02 {
                let unpacked: Data
                if firstByte == 0x02 {
                    guard let inflated = inflateRawBounded(Data(respPlain.dropFirst()), maxBytes: maxExtensionPayloadBytes + 65_536) else {
                        return nil
                    }
                    unpacked = inflated
                } else {
                    unpacked = Data(respPlain.dropFirst())
                }
                guard unpacked.count >= 4 else { return nil }
                let b = [UInt8](unpacked.prefix(4))
                let metaLen = (Int(b[0]) << 24) | (Int(b[1]) << 16) | (Int(b[2]) << 8) | Int(b[3])
                guard metaLen >= 2, 4 + metaLen <= unpacked.count,
                      let meta = try? JSONDecoder().decode(InnerResp.self, from: unpacked.subdata(in: 4..<(4 + metaLen))) else {
                    return nil
                }
                status = meta.s
                data = unpacked.subdata(in: (4 + metaLen)..<unpacked.count)
            } else {
                guard let decoded = try? JSONDecoder().decode(InnerResp.self, from: respPlain) else {
                    return nil
                }
                status = decoded.s
                data = decoded.b.flatMap { Data(base64Encoded: $0) } ?? Data()
            }
            guard (200...299).contains(status) else { return nil }
            return data.count <= maxExtensionPayloadBytes ? data : nil
        }

        let requiredHosts = Set(
            config.e2eeRequiredHosts
                .map { $0.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() }
                .filter { !$0.isEmpty }
        )
        let requiresE2EE = (scheme == "https") && !isPrivateHost && (host.hasPrefix("r-") || requiredHosts.contains(host))
        if requiresE2EE {
            guard let creds = hasE2EE else {
                return nil
            }
            return await sendEncrypted(deviceID: creds.deviceID, key: creds.key)
        }

        let trimmedPath = path.hasPrefix("/") ? String(path.dropFirst()) : path
        let endpoint = baseURL.appendingPathComponent(trimmedPath)
        var req = URLRequest(url: endpoint)
        req.httpMethod = method
        req.timeoutInterval = 2.8
        for (k, v) in headers {
            req.setValue(v, forHTTPHeaderField: k)
        }
        if let cf = cfAccessPair {
            req.setValue(cf.clientId, forHTTPHeaderField: "CF-Access-Client-Id")
            req.setValue(cf.clientSecret, forHTTPHeaderField: "CF-Access-Client-Secret")
        }
        req.httpBody = body

        guard let (data, response) = try? await session.data(for: req),
              let http = response as? HTTPURLResponse else {
            return nil
        }
        if http.statusCode == 426, let creds = hasE2EE {
            return await sendEncrypted(deviceID: creds.deviceID, key: creds.key)
        }
        guard (200...299).contains(http.statusCode), data.count <= maxExtensionPayloadBytes else {
            return nil
        }
        return data
    }

    /// Lightweight background quota fetch used by WidgetKit timelines inside `ActivityExtension`.
    /// Races all candidate URLs concurrently with a short 3.2s ceiling so unreachable LAN/tunnel URLs never stall WidgetKit.
    public func fetchLatestQuotaFromGateway() async -> QuotaWidgetSnapshot? {
        guard let config = loadConfig() else {
            return nil
        }
        if config.isDemoMode {
            let demo = QuotaWidgetSnapshot.demoPlaceholder(now: Date())
            saveSnapshot(demo)
            return demo
        }
        let validURLs = config.candidateBaseURLs.compactMap { URL(string: $0) }
        guard config.isPaired, !validURLs.isEmpty else {
            return nil
        }

        let sessionConfig = URLSessionConfiguration.ephemeral
        sessionConfig.timeoutIntervalForRequest = 2.8
        sessionConfig.timeoutIntervalForResource = 3.2
        sessionConfig.waitsForConnectivity = false
        sessionConfig.httpShouldSetCookies = false
        sessionConfig.httpCookieAcceptPolicy = .never
        sessionConfig.httpCookieStorage = nil
        let redirectGuard = WidgetRedirectGuardDelegate()
        let session = URLSession(configuration: sessionConfig, delegate: redirectGuard, delegateQueue: nil)
        defer { session.invalidateAndCancel() }

        let token = config.deviceToken
        let winner: QuotaWidgetSnapshot? = await withTaskGroup(of: QuotaWidgetSnapshot?.self) { group in
            for baseURL in validURLs {
                group.addTask {
                    var headers: [String: String] = [:]
                    if let token, !token.isEmpty {
                        headers["Authorization"] = "Bearer \(token)"
                    }
                    guard let data = await Self.sendWidgetRequest(
                        session: session,
                        baseURL: baseURL,
                        method: "GET",
                        path: "/api/v1/cockpit/quotas",
                        headers: headers,
                        body: nil,
                        config: config
                    ) else {
                        return nil
                    }
                    guard let wire = try? JSONDecoder().decode(QuotaWireResponse.self, from: data) else {
                        return nil
                    }
                    return Self.buildSnapshot(from: wire, config: config, isDemo: false)
                }
            }

            for await candidate in group {
                if let snap = candidate {
                    group.cancelAll()
                    return snap
                }
            }
            return nil
        }

        if let winner {
            saveSnapshot(winner)
        }
        return winner
    }

    /// Lightweight background conversations fetch used by WidgetKit timelines inside `ActivityExtension`.
    /// Sends `X-Widget-Lite: 1` and races candidate URLs concurrently within 3.2s to avoid timeouts & 30 MB Jetsam kills.
    public func fetchLatestConversationsFromGateway() async -> AgentConversationsWidgetSnapshot? {
        guard let config = loadConfig() else {
            return nil
        }
        if config.isDemoMode {
            let demo = AgentConversationsWidgetSnapshot.demoPlaceholder(now: Date())
            saveConversationsSnapshot(demo)
            return demo
        }
        let validURLs = config.candidateBaseURLs.compactMap { URL(string: $0) }
        guard config.isPaired, !validURLs.isEmpty else {
            return nil
        }

        let sessionConfig = URLSessionConfiguration.ephemeral
        sessionConfig.timeoutIntervalForRequest = 2.8
        sessionConfig.timeoutIntervalForResource = 3.2
        sessionConfig.waitsForConnectivity = false
        sessionConfig.httpShouldSetCookies = false
        sessionConfig.httpCookieAcceptPolicy = .never
        sessionConfig.httpCookieStorage = nil
        let redirectGuard = WidgetRedirectGuardDelegate()
        let session = URLSession(configuration: sessionConfig, delegate: redirectGuard, delegateQueue: nil)
        defer { session.invalidateAndCancel() }

        let token = config.deviceToken
        let winner: AgentConversationsWidgetSnapshot? = await withTaskGroup(of: AgentConversationsWidgetSnapshot?.self) { group in
            for baseURL in validURLs {
                group.addTask {
                    var headers: [String: String] = [
                        "Content-Type": "application/json",
                        "Connect-Protocol-Version": "1",
                        "X-Widget-Lite": "1"
                    ]
                    if let token, !token.isEmpty {
                        headers["Authorization"] = "Bearer \(token)"
                    }
                    guard let data = await Self.sendWidgetRequest(
                        session: session,
                        baseURL: baseURL,
                        method: "POST",
                        path: "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories",
                        headers: headers,
                        body: Data("{}".utf8),
                        config: config
                    ) else {
                        return nil
                    }
                    guard let wire = try? JSONDecoder().decode(TrajectoriesWireResponse.self, from: data) else {
                        return nil
                    }
                    return Self.buildConversationsSnapshot(from: wire, isDemo: false, gatewayId: config.activeGatewayId)
                }
            }

            for await candidate in group {
                if let snap = candidate {
                    group.cancelAll()
                    return snap
                }
            }
            return nil
        }

        if let winner {
            saveConversationsSnapshot(winner)
        }
        return winner
    }

    private static func buildSnapshot(
        from wire: QuotaWireResponse,
        config: QuotaWidgetEndpointConfig,
        isDemo: Bool
    ) -> QuotaWidgetSnapshot? {
        guard let acc = wire.currentAccount else { return nil }
        let isFree = acc.subscriptionTier?.trimmingCharacters(in: .whitespacesAndNewlines).uppercased() == "FREE"
            || (acc.gemini5h == nil && acc.claude5h == nil)

        let gShort = acc.gemini5h.map {
            QuotaWidgetBucketSnapshot(
                remainingPercent: $0.resolvedPercent,
                resetAt: parseResetDate($0.resetTime),
                resetFriendly: $0.resetFriendly
            )
        }
        let gWeekly = acc.geminiWeekly.map {
            QuotaWidgetBucketSnapshot(
                remainingPercent: $0.resolvedPercent,
                resetAt: parseResetDate($0.resetTime),
                resetFriendly: $0.resetFriendly
            )
        }
        let cShort: QuotaWidgetBucketSnapshot? = isFree ? nil : acc.claude5h.map {
            QuotaWidgetBucketSnapshot(
                remainingPercent: $0.resolvedPercent,
                resetAt: parseResetDate($0.resetTime),
                resetFriendly: $0.resetFriendly
            )
        }
        let cWeekly: QuotaWidgetBucketSnapshot? = isFree ? nil : acc.claudeWeekly.map {
            QuotaWidgetBucketSnapshot(
                remainingPercent: $0.resolvedPercent,
                resetAt: parseResetDate($0.resetTime),
                resetFriendly: $0.resetFriendly
            )
        }

        let hasClaude = cShort != nil || cWeekly != nil
        let hasGemini = gShort != nil || gWeekly != nil
        guard hasClaude || hasGemini else { return nil }

        let useClaude = config.preferClaude ? hasClaude : !hasGemini && hasClaude
        let shortSnap = useClaude ? cShort : gShort
        let weeklySnap = useClaude ? cWeekly : gWeekly

        let name = (acc.name ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let email = (acc.email ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let label = !name.isEmpty ? name : email

        return QuotaWidgetSnapshot(
            providerTitle: useClaude ? "Claude" : "Gemini",
            isClaude: useClaude,
            accountLabel: label,
            subscriptionTier: acc.subscriptionTier,
            isFreeTier: isFree,
            isDemo: isDemo,
            shortWindow: shortSnap,
            weeklyWindow: weeklySnap,
            geminiShort: gShort,
            geminiWeekly: gWeekly,
            claudeShort: cShort,
            claudeWeekly: cWeekly,
            selectedBucketRaw: config.selectedBucketRaw,
            paceCursorEnabled: config.paceCursorEnabled,
            isEmailMasked: config.isEmailMasked,
            gatewayId: config.activeGatewayId,
            syncedAt: Date()
        )
    }

    private static func sanitizeWireTitle(_ raw: String?) -> String {
        guard let raw else { return "" }
        let stripped = raw
            .replacingOccurrences(of: "<[^>]+>", with: "", options: .regularExpression)
            .trimmingCharacters(in: .whitespacesAndNewlines)
        guard let firstLine = stripped
            .components(separatedBy: .newlines)
            .first(where: { !$0.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }) else {
            return ""
        }
        let trimmed = firstLine.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.count > 44 {
            return String(trimmed.prefix(44)) + "…"
        }
        return trimmed
    }

    private static func buildConversationsSnapshot(
        from wire: TrajectoriesWireResponse,
        isDemo: Bool,
        gatewayId: String? = nil
    ) -> AgentConversationsWidgetSnapshot {
        let summaries = wire.trajectorySummaries ?? [:]
        var mapped: [AgentWidgetConversationItem] = []
        mapped.reserveCapacity(summaries.count)

        let untitled = String(localized: "未命名会话")

        for (id, summary) in summaries {
            if summary.isSubagent || summary.isSideQuestion == true || summary.annotations?.archived == true {
                continue
            }

            let annotTitle = sanitizeWireTitle(summary.annotations?.title)
            let sumTitle = sanitizeWireTitle(summary.summary)
            let resolvedTitle: String
            if !annotTitle.isEmpty && annotTitle != "未命名会话" {
                resolvedTitle = annotTitle
            } else if !sumTitle.isEmpty && sumTitle != "未命名会话" {
                resolvedTitle = sumTitle
            } else {
                resolvedTitle = untitled
            }

            let hasRunningTasks = summary.hasRunningTasks == true
                || (summary.backgroundTaskCount ?? 0) > 0
                || summary.notFullyIdle == true
            let hasRunningSubagents = summary.hasRunningSubagents == true
            let isWorkingSummary = summary.isWorking == true || hasRunningTasks || hasRunningSubagents

            let status: AgentWidgetConversationStatus
            if let resolved = summary.resolvedStatus?.uppercased() {
                switch resolved {
                case "ACTION": status = .action
                case "RUNNING": status = .running
                case "ERROR": status = .error
                case "IDLE", "CANCELLED": status = .idle
                default: status = .unknown
                }
            } else if summary.needsInput == true {
                status = .action
            } else if summary.status == "CASCADE_RUN_STATUS_RUNNING" || isWorkingSummary {
                status = .running
            } else if summary.hasError == true || summary.status == "CASCADE_RUN_STATUS_ERROR" {
                status = .error
            } else if summary.status == "CASCADE_RUN_STATUS_IDLE" {
                status = .idle
            } else {
                status = .unknown
            }

            let wsUri = summary.trajectoryMetadata?.workspaceUris?.first
                ?? summary.workspaces?.first?.workspaceFolderAbsoluteUri
                ?? ""
            let wsParts = wsUri.split(separator: "/").filter { !$0.isEmpty }
            let workspaceName: String
            if let explicit = summary.workspaceName?.trimmingCharacters(in: .whitespacesAndNewlines),
               !explicit.isEmpty {
                workspaceName = explicit
            } else {
                workspaceName = wsParts.last.map(String.init) ?? "Chat"
            }

            let modDate = parseResetDate(summary.lastModifiedTime)
            let isUnread: Bool = {
                if status == .running || status == .action || status == .error { return false }
                if let serverUnread = summary.isUnread { return serverUnread }
                if summary.annotations?.markedAsUnread == true { return true }
                guard let modDate else { return false }
                if let viewDate = parseResetDate(summary.annotations?.lastUserViewTime) {
                    return modDate > viewDate
                }
                return (summary.stepCount ?? 0) > 0 && Date().timeIntervalSince(modDate) <= 14.0 * 86400.0
            }()

            mapped.append(
                AgentWidgetConversationItem(
                    id: id,
                    title: resolvedTitle,
                    workspaceName: workspaceName,
                    isScheduledTask: summary.isScheduledTask == true,
                    status: status,
                    stepCount: summary.stepCount ?? 0,
                    lastModified: parseResetDate(summary.lastModifiedTime),
                    isUnread: isUnread,
                    hasRunningTasks: hasRunningTasks,
                    isPinned: summary.annotations?.pinned == true
                )
            )
        }

        return finalizeConversationsSnapshot(mapped, isDemo: isDemo, gatewayId: gatewayId)
    }

    public static func finalizeConversationsSnapshot(
        _ items: [AgentWidgetConversationItem],
        isDemo: Bool,
        gatewayId: String? = nil,
        now: Date = Date()
    ) -> AgentConversationsWidgetSnapshot {
        let sorted = items.sorted { a, b in
            if a.priorityRank != b.priorityRank {
                return a.priorityRank < b.priorityRank
            }
            let dateA = a.lastModified ?? .distantPast
            let dateB = b.lastModified ?? .distantPast
            if dateA != dateB {
                return dateA > dateB
            }
            return a.id < b.id
        }
        let runningCount = items.filter { $0.isWorking && !$0.needsAction }.count
        let pendingCount = items.filter { $0.needsAction }.count
        return AgentConversationsWidgetSnapshot(
            items: Array(sorted.prefix(8)),
            runningCount: runningCount,
            pendingActionCount: pendingCount,
            totalCount: items.count,
            isDemo: isDemo,
            gatewayId: gatewayId,
            syncedAt: now
        )
    }

    #if !ACTIVITY_EXTENSION
    /// Converts a main-app `CockpitQuotaResponse` directly into a shared widget snapshot and triggers reload.
    public func publishFromApp(
        response: CockpitQuotaResponse?,
        preferredBucket: QuotaBucketKind,
        paceCursorEnabled: Bool = true,
        isEmailMasked: Bool = false,
        isDemo: Bool
    ) {
        guard let acc = response?.currentAccount else { return }
        let isFree = acc.subscriptionTier?.trimmingCharacters(in: .whitespacesAndNewlines).uppercased() == "FREE"
            || (acc.gemini5h == nil && acc.claude5h == nil)

        let gShort = acc.gemini5h.map {
            QuotaWidgetBucketSnapshot(
                remainingPercent: $0.remainingPercent,
                resetAt: Self.parseResetDate($0.resetTime),
                resetFriendly: $0.resetFriendly
            )
        }
        let gWeekly = acc.geminiWeekly.map {
            QuotaWidgetBucketSnapshot(
                remainingPercent: $0.remainingPercent,
                resetAt: Self.parseResetDate($0.resetTime),
                resetFriendly: $0.resetFriendly
            )
        }
        let cShort: QuotaWidgetBucketSnapshot? = isFree ? nil : acc.claude5h.map {
            QuotaWidgetBucketSnapshot(
                remainingPercent: $0.remainingPercent,
                resetAt: Self.parseResetDate($0.resetTime),
                resetFriendly: $0.resetFriendly
            )
        }
        let cWeekly: QuotaWidgetBucketSnapshot? = isFree ? nil : acc.claudeWeekly.map {
            QuotaWidgetBucketSnapshot(
                remainingPercent: $0.remainingPercent,
                resetAt: Self.parseResetDate($0.resetTime),
                resetFriendly: $0.resetFriendly
            )
        }

        let hasClaude = cShort != nil || cWeekly != nil
        let hasGemini = gShort != nil || gWeekly != nil
        guard hasClaude || hasGemini else { return }

        let resolvedKind = acc.resolvedQuotaDisplay(preferred: preferredBucket)?.kind ?? preferredBucket
        let preferClaude = (resolvedKind == .claude5h || resolvedKind == .claudeWeekly)
        let useClaude = preferClaude ? hasClaude : !hasGemini && hasClaude
        let shortSnap = useClaude ? cShort : gShort
        let weeklySnap = useClaude ? cWeekly : gWeekly

        let name = acc.name.trimmingCharacters(in: .whitespacesAndNewlines)
        let label = !name.isEmpty ? name : acc.email

        let snap = QuotaWidgetSnapshot(
            providerTitle: useClaude ? "Claude" : "Gemini",
            isClaude: useClaude,
            accountLabel: label,
            subscriptionTier: acc.subscriptionTier,
            isFreeTier: isFree,
            isDemo: isDemo,
            shortWindow: shortSnap,
            weeklyWindow: weeklySnap,
            geminiShort: gShort,
            geminiWeekly: gWeekly,
            claudeShort: cShort,
            claudeWeekly: cWeekly,
            selectedBucketRaw: preferredBucket.rawValue,
            paceCursorEnabled: paceCursorEnabled,
            isEmailMasked: isEmailMasked,
            gatewayId: isDemo ? nil : (GatewayRuntimeState.shared.activeGatewayId ?? GatewayRuntimeState.shared.activeProfileId),
            syncedAt: Date()
        )
        let generation = quotaPublishGenerationLock.withLock { gen -> UInt64 in
            gen &+= 1
            return gen
        }
        widgetPublishQueue.async {
            guard self.quotaPublishGenerationLock.withLock({ $0 }) == generation else { return }
            self.saveSnapshot(snap)
            self.reloadWidgetTimelines()
        }
    }

    /// Converts live main-app `ConversationItem` list into a shared widget snapshot on a background serial queue.
    /// Avoids main-thread App Group / disk I/O and excessive WidgetKit timeline reloads when unchanged.
    public func publishConversationsFromApp(items: [ConversationItem], isDemo: Bool) {
        let generation = conversationsPublishGenerationLock.withLock { gen -> UInt64 in
            gen &+= 1
            return gen
        }
        widgetPublishQueue.async {
            guard self.conversationsPublishGenerationLock.withLock({ $0 }) == generation else { return }
            if isDemo {
                let demo = AgentConversationsWidgetSnapshot.demoPlaceholder()
                self.saveConversationsSnapshot(demo)
                self.reloadWidgetTimelines()
                return
            }

            let mapped: [AgentWidgetConversationItem] = items.compactMap { item in
                let isDraft = item.id.hasPrefix("local_draft_") || item.id.hasPrefix("draft_") || item.draftProject != nil
                guard !item.isSubagent, !item.isSideQuestion, !item.isArchived, !isDraft else { return nil }
                let mappedStatus: AgentWidgetConversationStatus
                switch item.status {
                case .action: mappedStatus = .action
                case .running: mappedStatus = .running
                case .error: mappedStatus = .error
                case .idle, .cancelled: mappedStatus = .idle
                case .unknown: mappedStatus = .unknown
                }
                return AgentWidgetConversationItem(
                    id: item.id,
                    title: item.title,
                    workspaceName: item.workspaceName,
                    isScheduledTask: item.isScheduledTask,
                    status: mappedStatus,
                    stepCount: item.stepCount,
                    lastModified: item.lastModified,
                    isUnread: item.isUnread,
                    hasRunningTasks: item.hasRunningTasks,
                    isPinned: item.isPinned
                )
            }

            guard self.conversationsPublishGenerationLock.withLock({ $0 }) == generation else { return }
            let now = Date()
            let activeGw = GatewayRuntimeState.shared.activeGatewayId ?? GatewayRuntimeState.shared.activeProfileId
            let nextSnap = Self.finalizeConversationsSnapshot(mapped, isDemo: false, gatewayId: activeGw, now: now)
            let prev = self.loadConversationsSnapshot()
            let structurallyUnchanged = prev.map { $0.isStructurallyEqual(to: nextSnap) } ?? false

            self.saveConversationsSnapshot(nextSnap)

            let shouldReload = self.lastConversationsReloadLock.withLock { lastReload -> Bool in
                let elapsed = lastReload.map { now.timeIntervalSince($0) } ?? .greatestFiniteMagnitude
                if !structurallyUnchanged && elapsed >= 6 {
                    lastReload = now
                    return true
                }
                if elapsed >= 120 {
                    lastReload = now
                    return true
                }
                return false
            }
            if shouldReload {
                self.reloadWidgetTimelines()
            }
        }
    }
    #endif
}

// MARK: - Interactive Widget Refresh Intents (Extension-Only so taps execute directly inside ActivityExtension)

#if ACTIVITY_EXTENSION
nonisolated public struct RefreshQuotaWidgetIntent: AppIntent {
    public static let title: LocalizedStringResource = "刷新额度"
    public static let description = IntentDescription("从本地 Multigravity 网关拉取最新 5 小时与 7 天额度。")
    public static let openAppWhenRun: Bool = false

    public init() {}

    public func perform() async throws -> some IntentResult {
        async let quotaTask = QuotaWidgetStore.shared.fetchLatestQuotaFromGateway()
        async let convTask = QuotaWidgetStore.shared.fetchLatestConversationsFromGateway()
        _ = await (quotaTask, convTask)
        QuotaWidgetStore.shared.reloadWidgetTimelines()
        return .result()
    }
}

nonisolated public struct RefreshAgentStatusWidgetIntent: AppIntent {
    public static let title: LocalizedStringResource = "刷新活跃对话"
    public static let description = IntentDescription("从本地 Multigravity 网关拉取最新活跃对话与 Agent 状态。")
    public static let openAppWhenRun: Bool = false

    public init() {}

    public func perform() async throws -> some IntentResult {
        _ = await QuotaWidgetStore.shared.fetchLatestConversationsFromGateway()
        WidgetCenter.shared.reloadTimelines(ofKind: QuotaWidgetConstants.agentWidgetKind)
        return .result()
    }
}
#endif
