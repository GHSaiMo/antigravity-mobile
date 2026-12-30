import ActivityKit
import AudioToolbox
import AVFoundation
import Foundation
import Observation
import os
import UIKit
import UserNotifications

public struct GatewayAlertPreferences: Codable, Equatable, Sendable {
    public var taskApproval: Bool
    public var taskCompletion: Bool
    public var taskError: Bool
    public var taskStall: Bool
    public var cacheMiss: Bool
    public var cacheMissMode: String
    public var quotaLow: Bool
    public var quotaBonusReset: Bool
    public var quotaAnomaly: Bool
    public var stallMinutes: Int
    public var desktopActiveMute: Bool
    public var desktopIdleSeconds: Int
    public var desktopActiveMuteApprovals: Bool
    public var desktopApprovalDelaySeconds: Int
    public var supportsTaskApproval: Bool
    public var supportsTaskError: Bool
    public var supportsDesktopActiveMute: Bool
    public var supportsDesktopApprovalDelay: Bool
    public var desktopPresenceSupported: Bool
    public var desktopForegroundSupported: Bool
    public var muteAppPushWhenExternalActive: Bool
    public var supportsMuteAppPushWhenExternalActive: Bool
    public var quietHoursEnabled: Bool
    public var quietHoursStart: String
    public var quietHoursEnd: String
    public var quietHoursAllow: String
    public var quietHoursTZ: String
    public var supportsQuietHours: Bool

    public static let defaultValue = GatewayAlertPreferences(
        taskApproval: true,
        taskCompletion: true,
        taskError: true,
        taskStall: true,
        cacheMiss: true,
        cacheMissMode: "shadow",
        quotaLow: true,
        quotaBonusReset: true,
        quotaAnomaly: true,
        stallMinutes: 8,
        desktopActiveMute: false,
        desktopIdleSeconds: 60,
        desktopActiveMuteApprovals: false,
        desktopApprovalDelaySeconds: 30,
        supportsTaskApproval: true,
        supportsTaskError: true,
        supportsDesktopActiveMute: true,
        supportsDesktopApprovalDelay: true,
        desktopPresenceSupported: true,
        desktopForegroundSupported: true,
        muteAppPushWhenExternalActive: false,
        supportsMuteAppPushWhenExternalActive: false,
        quietHoursEnabled: false,
        quietHoursStart: "23:00",
        quietHoursEnd: "08:00",
        quietHoursAllow: "high_risk_only",
        quietHoursTZ: "",
        supportsQuietHours: true
    )

    public var isCacheMissLive: Bool {
        cacheMissMode.lowercased() == "live"
    }

    public var visibleTotalCount: Int {
        var total = 5
        if supportsTaskApproval { total += 1 }
        if supportsTaskError { total += 1 }
        if isCacheMissLive { total += 1 }
        return total
    }

    public var enabledCount: Int {
        var flags = [taskCompletion, taskStall, quotaLow, quotaBonusReset, quotaAnomaly]
        if supportsTaskApproval {
            flags.append(taskApproval)
        }
        if supportsTaskError {
            flags.append(taskError)
        }
        if isCacheMissLive {
            flags.append(cacheMiss)
        }
        return flags.filter { $0 }.count
    }

    public mutating func apply(key: String, value: Bool) {
        switch key {
        case "task_approval": taskApproval = value
        case "task_completion": taskCompletion = value
        case "task_error": taskError = value
        case "task_stall": taskStall = value
        case "cache_miss": cacheMiss = value
        case "quota_low": quotaLow = value
        case "quota_bonus_reset": quotaBonusReset = value
        case "quota_anomaly": quotaAnomaly = value
        case "desktop_active_mute": desktopActiveMute = value
        case "desktop_active_mute_approvals": desktopActiveMuteApprovals = value
        case "mute_app_push_when_external_active": muteAppPushWhenExternalActive = value
        default: break
        }
    }

    public mutating func apply(key: String, intValue: Int) {
        switch key {
        case "desktop_idle_seconds": desktopIdleSeconds = intValue
        case "desktop_approval_delay_seconds": desktopApprovalDelaySeconds = intValue
        default: break
        }
    }

    enum CodingKeys: String, CodingKey {
        case taskApproval = "task_approval"
        case taskCompletion = "task_completion"
        case taskError = "task_error"
        case taskStall = "task_stall"
        case cacheMiss = "cache_miss"
        case cacheMissMode = "cache_miss_mode"
        case quotaLow = "quota_low"
        case quotaBonusReset = "quota_bonus_reset"
        case quotaAnomaly = "quota_anomaly"
        case stallMinutes = "stall_minutes"
        case desktopActiveMute = "desktop_active_mute"
        case desktopIdleSeconds = "desktop_idle_seconds"
        case desktopActiveMuteApprovals = "desktop_active_mute_approvals"
        case desktopApprovalDelaySeconds = "desktop_approval_delay_seconds"
        case desktopPresenceSupported = "desktop_presence_supported"
        case desktopForegroundSupported = "desktop_foreground_supported"
        case muteAppPushWhenExternalActive = "mute_app_push_when_external_active"
        case quietHoursEnabled = "quiet_hours_enabled"
        case quietHoursStart = "quiet_hours_start"
        case quietHoursEnd = "quiet_hours_end"
        case quietHoursAllow = "quiet_hours_allow"
        case quietHoursTZ = "quiet_hours_tz"
    }

    public init(
        taskApproval: Bool = true,
        taskCompletion: Bool,
        taskError: Bool = true,
        taskStall: Bool,
        cacheMiss: Bool,
        cacheMissMode: String = "shadow",
        quotaLow: Bool,
        quotaBonusReset: Bool,
        quotaAnomaly: Bool,
        stallMinutes: Int = 8,
        desktopActiveMute: Bool = false,
        desktopIdleSeconds: Int = 60,
        desktopActiveMuteApprovals: Bool = false,
        desktopApprovalDelaySeconds: Int = 30,
        supportsTaskApproval: Bool = true,
        supportsTaskError: Bool = true,
        supportsDesktopActiveMute: Bool = true,
        supportsDesktopApprovalDelay: Bool = true,
        desktopPresenceSupported: Bool = true,
        desktopForegroundSupported: Bool = true,
        muteAppPushWhenExternalActive: Bool = false,
        supportsMuteAppPushWhenExternalActive: Bool = false,
        quietHoursEnabled: Bool = false,
        quietHoursStart: String = "23:00",
        quietHoursEnd: String = "08:00",
        quietHoursAllow: String = "high_risk_only",
        quietHoursTZ: String = "",
        supportsQuietHours: Bool = true
    ) {
        self.taskApproval = taskApproval
        self.taskCompletion = taskCompletion
        self.taskError = taskError
        self.taskStall = taskStall
        self.cacheMiss = cacheMiss
        self.cacheMissMode = cacheMissMode
        self.quotaLow = quotaLow
        self.quotaBonusReset = quotaBonusReset
        self.quotaAnomaly = quotaAnomaly
        self.stallMinutes = stallMinutes
        self.desktopActiveMute = desktopActiveMute
        self.desktopIdleSeconds = desktopIdleSeconds
        self.desktopActiveMuteApprovals = desktopActiveMuteApprovals
        self.desktopApprovalDelaySeconds = desktopApprovalDelaySeconds
        self.supportsTaskApproval = supportsTaskApproval
        self.supportsTaskError = supportsTaskError
        self.supportsDesktopActiveMute = supportsDesktopActiveMute
        self.supportsDesktopApprovalDelay = supportsDesktopApprovalDelay
        self.desktopPresenceSupported = desktopPresenceSupported
        self.desktopForegroundSupported = desktopForegroundSupported
        self.muteAppPushWhenExternalActive = muteAppPushWhenExternalActive
        self.supportsMuteAppPushWhenExternalActive = supportsMuteAppPushWhenExternalActive
        self.quietHoursEnabled = quietHoursEnabled
        self.quietHoursStart = quietHoursStart
        self.quietHoursEnd = quietHoursEnd
        self.quietHoursAllow = quietHoursAllow
        self.quietHoursTZ = quietHoursTZ
        self.supportsQuietHours = supportsQuietHours
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        let hasTaskApprovalKey = c.contains(.taskApproval)
        let hasTaskErrorKey = c.contains(.taskError)
        self.supportsTaskApproval = hasTaskApprovalKey
        self.supportsTaskError = hasTaskErrorKey
        self.taskApproval = try c.decodeIfPresent(Bool.self, forKey: .taskApproval) ?? true
        self.taskCompletion = try c.decodeIfPresent(Bool.self, forKey: .taskCompletion) ?? true
        self.taskError = try c.decodeIfPresent(Bool.self, forKey: .taskError) ?? self.taskCompletion
        self.taskStall = try c.decodeIfPresent(Bool.self, forKey: .taskStall) ?? true
        self.cacheMiss = try c.decodeIfPresent(Bool.self, forKey: .cacheMiss) ?? true
        self.cacheMissMode = try c.decodeIfPresent(String.self, forKey: .cacheMissMode) ?? "shadow"
        self.quotaLow = try c.decodeIfPresent(Bool.self, forKey: .quotaLow) ?? true
        self.quotaBonusReset = try c.decodeIfPresent(Bool.self, forKey: .quotaBonusReset) ?? true
        self.quotaAnomaly = try c.decodeIfPresent(Bool.self, forKey: .quotaAnomaly) ?? true
        self.stallMinutes = try c.decodeIfPresent(Int.self, forKey: .stallMinutes) ?? 8
        let hasDesktopMuteKey = c.contains(.desktopActiveMute)
        let hasDesktopApprovalDelayKey = c.contains(.desktopApprovalDelaySeconds)
        let hasMuteAppPushWhenExternalActiveKey = c.contains(.muteAppPushWhenExternalActive)
        let hasQuietHoursKey = c.contains(.quietHoursEnabled)
        self.supportsDesktopActiveMute = hasDesktopMuteKey
        self.supportsDesktopApprovalDelay = hasDesktopApprovalDelayKey
        self.supportsMuteAppPushWhenExternalActive = hasMuteAppPushWhenExternalActiveKey
        self.supportsQuietHours = hasQuietHoursKey
        self.desktopActiveMute = try c.decodeIfPresent(Bool.self, forKey: .desktopActiveMute) ?? false
        self.desktopIdleSeconds = try c.decodeIfPresent(Int.self, forKey: .desktopIdleSeconds) ?? 60
        self.desktopActiveMuteApprovals = try c.decodeIfPresent(Bool.self, forKey: .desktopActiveMuteApprovals) ?? false
        self.desktopApprovalDelaySeconds = try c.decodeIfPresent(Int.self, forKey: .desktopApprovalDelaySeconds) ?? 30
        self.desktopPresenceSupported = try c.decodeIfPresent(Bool.self, forKey: .desktopPresenceSupported) ?? hasDesktopMuteKey
        self.desktopForegroundSupported = try c.decodeIfPresent(Bool.self, forKey: .desktopForegroundSupported) ?? hasDesktopApprovalDelayKey
        self.muteAppPushWhenExternalActive = try c.decodeIfPresent(Bool.self, forKey: .muteAppPushWhenExternalActive) ?? false
        self.quietHoursEnabled = try c.decodeIfPresent(Bool.self, forKey: .quietHoursEnabled) ?? false
        let rawStart = (try c.decodeIfPresent(String.self, forKey: .quietHoursStart) ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        self.quietHoursStart = rawStart.isEmpty ? "23:00" : rawStart
        let rawEnd = (try c.decodeIfPresent(String.self, forKey: .quietHoursEnd) ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        self.quietHoursEnd = rawEnd.isEmpty ? "08:00" : rawEnd
        let rawAllow = (try c.decodeIfPresent(String.self, forKey: .quietHoursAllow) ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        self.quietHoursAllow = (rawAllow == "approvals" || rawAllow == "none") ? rawAllow : "high_risk_only"
        self.quietHoursTZ = try c.decodeIfPresent(String.self, forKey: .quietHoursTZ) ?? ""
    }

    public func encode(to encoder: Encoder) throws {
        var c = encoder.container(keyedBy: CodingKeys.self)
        try c.encode(taskApproval, forKey: .taskApproval)
        try c.encode(taskCompletion, forKey: .taskCompletion)
        try c.encode(taskError, forKey: .taskError)
        try c.encode(taskStall, forKey: .taskStall)
        try c.encode(cacheMiss, forKey: .cacheMiss)
        try c.encode(cacheMissMode, forKey: .cacheMissMode)
        try c.encode(quotaLow, forKey: .quotaLow)
        try c.encode(quotaBonusReset, forKey: .quotaBonusReset)
        try c.encode(quotaAnomaly, forKey: .quotaAnomaly)
        try c.encode(stallMinutes, forKey: .stallMinutes)
        try c.encode(desktopActiveMute, forKey: .desktopActiveMute)
        try c.encode(desktopIdleSeconds, forKey: .desktopIdleSeconds)
        try c.encode(desktopActiveMuteApprovals, forKey: .desktopActiveMuteApprovals)
        try c.encode(desktopApprovalDelaySeconds, forKey: .desktopApprovalDelaySeconds)
        try c.encode(desktopPresenceSupported, forKey: .desktopPresenceSupported)
        try c.encode(desktopForegroundSupported, forKey: .desktopForegroundSupported)
        try c.encode(muteAppPushWhenExternalActive, forKey: .muteAppPushWhenExternalActive)
        try c.encode(quietHoursEnabled, forKey: .quietHoursEnabled)
        try c.encode(quietHoursStart, forKey: .quietHoursStart)
        try c.encode(quietHoursEnd, forKey: .quietHoursEnd)
        try c.encode(quietHoursAllow, forKey: .quietHoursAllow)
        try c.encode(quietHoursTZ, forKey: .quietHoursTZ)
    }
}

/// UIApplicationDelegate bridge for receiving APNs device token callbacks in SwiftUI.
public final class MultigravityAppDelegate: NSObject, UIApplicationDelegate {
    public func application(
        _ application: UIApplication,
        didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]? = nil
    ) -> Bool {
        ConnectionManager.shared.ensureStarted()
        PushNotificationManager.shared.configureDelegate()
        ActivityManager.shared.startRemoteTokenObservers()
        WatchPairingBridge.shared.activate()
        return true
    }

    public func application(
        _ application: UIApplication,
        configurationForConnecting connectingSceneSession: UISceneSession,
        options: UIScene.ConnectionOptions
    ) -> UISceneConfiguration {
        let config = UISceneConfiguration(name: nil, sessionRole: connectingSceneSession.role)
        config.delegateClass = MultigravitySceneDelegate.self
        return config
    }

    public func application(
        _ application: UIApplication,
        didRegisterForRemoteNotificationsWithDeviceToken deviceToken: Data
    ) {
        let hex = deviceToken.map { String(format: "%02x", $0) }.joined()
        Task { @MainActor in
            PushNotificationManager.shared.handleDidRegisterRemoteToken(hex)
        }
    }

    public func application(
        _ application: UIApplication,
        didFailToRegisterForRemoteNotificationsWithError error: Error
    ) {
        print("[APNs] Failed to register for remote notifications: \(error.localizedDescription)")
    }

    public func application(
        _ application: UIApplication,
        didReceiveRemoteNotification userInfo: [AnyHashable: Any],
        fetchCompletionHandler completionHandler: @escaping (UIBackgroundFetchResult) -> Void
    ) {
        Task { @MainActor in
            let result = await PushNotificationManager.shared.handleSilentRemoteNotification(userInfo)
            completionHandler(result)
        }
    }
}

/// Manages native iOS APNs notification authorization, token synchronization with the paired gateway,
/// Live Activity push token syncing, and notification tap routing.
@Observable
@MainActor
public final class PushNotificationManager: NSObject {
    public static let shared = PushNotificationManager()

    public enum NotificationRoute: Equatable, Sendable {
        case cascade(cascadeId: String, gatewayId: String? = nil)
        case quota(gatewayId: String? = nil)
        case notificationCenter(highlightCascadeId: String? = nil, gatewayId: String? = nil)
        case deepLink(URL)
    }

    public private(set) var authorizationStatus: UNAuthorizationStatus = .notDetermined
    /// Cached iOS system Live Activity authorization (`nil` until initial off-MainActor hydration).
    /// Updated strictly via `ActivityManager` callbacks so `@MainActor` never calls ActivityKit APIs.
    public private(set) var liveActivityAuthorizationEnabled: Bool? = nil
    public private(set) var deviceTokenHex: String?
    public private(set) var liveActivityStartTokenHex: String?
    public private(set) var alertPreferences: GatewayAlertPreferences = .defaultValue
    public private(set) var isLoadingAlertPreferences: Bool = false
    public private(set) var alertPreferencesSyncError: String? = nil

    private static func mapNotificationAuthorization(_ status: UNAuthorizationStatus) -> SystemNotificationAuthorization {
        switch status {
        case .notDetermined:
            return .notDetermined
        case .denied:
            return .denied
        case .authorized:
            return .authorized
        case .provisional:
            return .provisional
        case .ephemeral:
            return .ephemeral
        @unknown default:
            return .authorized
        }
    }

    public var effectiveNotificationsEnabled: Bool {
        PushPermissionSyncPolicy.effectiveNotificationsEnabled(
            userPreference: AppSettings.shared.enablePushNotifications,
            systemStatus: Self.mapNotificationAuthorization(authorizationStatus)
        )
    }

    public var effectiveLiveActivitiesEnabled: Bool {
        PushPermissionSyncPolicy.effectiveLiveActivitiesEnabled(
            userPreference: AppSettings.shared.enableLiveActivities,
            systemEnabled: liveActivityAuthorizationEnabled
        )
    }

    public var alertPreferencesSummary: String {
        let count = alertPreferences.enabledCount
        let total = alertPreferences.visibleTotalCount
        if count == total {
            return String(localized: "全部开启")
        }
        if count == 0 {
            return String(localized: "全部关闭")
        }
        return String(localized: "已开 \(count)/\(total)", locale: AppUILanguage.westernDigitLocale)
    }

    /// Cascade currently visible on screen; foreground notifications for this exact cascade are suppressed
    /// unless a blocking modal sheet (e.g. Account Quota or Settings) is covering the screen.
    public var activeViewingCascadeId: String?
    public var hasBlockingModalPresented: Bool = false

    private struct InFlightTokenRequest {
        let id: UInt64
        let signature: String
    }

    /// Buffers a tapped notification's destination during cold launch until ConversationListView mounts.
    private var pendingRoute: NotificationRoute?
    private var activeLiveActivityTokens: [String: (token: String, gatewayId: String?)] = [:] // cascadeId -> (tokenHex, gatewayId)
    private var lastSyncedAlertSignaturesByProfile: [String: String] = [:]
    private var lastSyncedStartSignaturesByProfile: [String: String] = [:]
    private var lastSyncedPreferencesSignaturesByProfile: [String: String] = [:]
    private var lastSyncedActivitySignatures: [String: String] = [:]
    private var inFlightTokenRequests: [String: InFlightTokenRequest] = [:]
    private var nextPushTokenRequestID: UInt64 = 0
    private var previewPlayer: AVAudioPlayer?
    @ObservationIgnored private var lastForegroundHapticByCascade: [String: (date: Date, stepCount: Int, type: UINotificationFeedbackGenerator.FeedbackType)] = [:]
    private static let foregroundHapticDedupWindow: TimeInterval = 12.0

    /// Fires a subtle native haptic cue when the active foreground conversation finishes a turn
    /// or needs user attention (works in iOS silent mode when System Haptics is enabled).
    /// Deduplicates per cascade across WebSocket stream completion, HTTP polling, and suppressed
    /// foreground APNs `willPresent` callbacks so the user never feels a double buzz.
    public func triggerForegroundCompletionHapticIfNeeded(
        cascadeId: String,
        stepCount: Int = 0,
        type: UINotificationFeedbackGenerator.FeedbackType = .success
    ) {
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cid.isEmpty else { return }
        guard UIApplication.shared.applicationState == .active else { return }
        guard !VoiceCallManager.shared.isInCall, !AudioRecorderManager.shared.isRecording else { return }

        let now = Date()
        if let prev = lastForegroundHapticByCascade[cid], prev.type == type {
            if stepCount > 0 && prev.stepCount == stepCount {
                return
            }
            if now.timeIntervalSince(prev.date) < Self.foregroundHapticDedupWindow
                && (stepCount == 0 || prev.stepCount == 0 || stepCount <= prev.stepCount) {
                return
            }
        }

        if lastForegroundHapticByCascade.count > 64 {
            let keepKeys = lastForegroundHapticByCascade
                .sorted { $0.value.date.timeIntervalSinceReferenceDate > $1.value.date.timeIntervalSinceReferenceDate }
                .prefix(32)
                .map(\.key)
            let keepSet = Set(keepKeys)
            lastForegroundHapticByCascade = lastForegroundHapticByCascade.filter { keepSet.contains($0.key) }
        }
        let recordedSteps = max(stepCount, lastForegroundHapticByCascade[cid]?.stepCount ?? 0)
        lastForegroundHapticByCascade[cid] = (date: now, stepCount: recordedSteps, type: type)

        let generator = UINotificationFeedbackGenerator()
        generator.prepare()
        generator.notificationOccurred(type)
    }

    private nonisolated static func foregroundHapticType(for rawCategory: String) -> UINotificationFeedbackGenerator.FeedbackType? {
        switch rawCategory.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "antigravity_complete":
            return .success
        case "antigravity_error", "task_stall_alert":
            return .error
        case "antigravity_action", "antigravity_action_high", "antigravity_action_review", "antigravity_action_question", "antigravity_proceed":
            return .warning
        default:
            return nil
        }
    }

    /// Resolves the actual APNs environment from `embedded.mobileprovision`'s
    /// `Entitlements["aps-environment"]` so local Release/Profile or self-signed builds
    /// signed with a Development profile report `"sandbox"` instead of falsely claiming
    /// `"production"`. App Store builds omit `embedded.mobileprovision` and fall back to `#if DEBUG`.
    private static let resolvedAPNsEnvironment: String = {
        if let profileURL = Bundle.main.url(forResource: "embedded", withExtension: "mobileprovision"),
           let data = try? Data(contentsOf: profileURL),
           let env = parseAPNsEnvironment(fromMobileProvisionData: data) {
            return env
        }
        #if DEBUG
        return "sandbox"
        #else
        return "production"
        #endif
    }()

    private static var apnsEnvironment: String {
        resolvedAPNsEnvironment
    }

    nonisolated static func parseAPNsEnvironment(fromMobileProvisionData data: Data) -> String? {
        guard !data.isEmpty, data.count <= 2 * 1024 * 1024 else { return nil }
        let startMarker = Data("<plist".utf8)
        let endMarker = Data("</plist>".utf8)
        guard let startRange = data.range(of: startMarker),
              let endRange = data.range(of: endMarker, options: .backwards, in: startRange.lowerBound..<data.endIndex) else {
            return nil
        }
        let plistData = Data(data[startRange.lowerBound..<endRange.upperBound])
        guard let plist = try? PropertyListSerialization.propertyList(from: plistData, options: [], format: nil) as? [String: Any],
              let entitlements = plist["Entitlements"] as? [String: Any],
              let raw = entitlements["aps-environment"] as? String else {
            return nil
        }
        switch raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "development":
            return "sandbox"
        case "production":
            return "production"
        default:
            return nil
        }
    }

    private override init() {
        super.init()
    }

    public static let categoryAction = "antigravity_action"
    public static let categoryActionHigh = "antigravity_action_high"
    public static let categoryActionReview = "antigravity_action_review"
    public static let categoryActionQuestion = "antigravity_action_question"
    public static let categoryProceed = "antigravity_proceed"
    public static let categoryAutoCompact = "antigravity_auto_compact"
    public static let categoryComplete = "antigravity_complete"
    public static let categoryError = "antigravity_error"
    public static let actionApproveId = "MULTIGRAVITY_APPROVE"
    public static let actionDenyId = "MULTIGRAVITY_DENY"
    public static let actionReviewId = "MULTIGRAVITY_REVIEW"
    public static let actionReplyQuestionId = "MULTIGRAVITY_REPLY_QUESTION"
    nonisolated public static let actionQuickReplyId = "MULTIGRAVITY_QUICK_REPLY"
    public static let actionCompactNowId = "MULTIGRAVITY_COMPACT_NOW"

    public func configureDelegate() {
        UNUserNotificationCenter.current().delegate = self
        registerNotificationCategories()
        Task {
            await refreshAuthorizationStatus()
        }
    }

    public func registerNotificationCategories() {
        let approveAction = UNNotificationAction(
            identifier: Self.actionApproveId,
            title: String(localized: "允许"),
            options: [.authenticationRequired]
        )
        let denyAction = UNNotificationAction(
            identifier: Self.actionDenyId,
            title: String(localized: "拒绝"),
            options: [.destructive, .authenticationRequired]
        )
        let reviewAction = UNNotificationAction(
            identifier: Self.actionReviewId,
            title: String(localized: "打开核验"),
            options: [.foreground]
        )
        let proceedAction = UNNotificationAction(
            identifier: Self.actionApproveId,
            title: String(localized: "继续执行"),
            options: [.authenticationRequired]
        )
        let viewPlanAction = UNNotificationAction(
            identifier: Self.actionReviewId,
            title: String(localized: "查看方案"),
            options: [.foreground]
        )

        let standardApprovalCategory = UNNotificationCategory(
            identifier: Self.categoryAction,
            actions: [approveAction, denyAction],
            intentIdentifiers: [],
            options: []
        )
        // High-risk approvals intentionally omit a blind background Allow action on the lock screen.
        let highRiskApprovalCategory = UNNotificationCategory(
            identifier: Self.categoryActionHigh,
            actions: [reviewAction, denyAction],
            intentIdentifiers: [],
            options: []
        )
        // Interactive questions / workflow reviews / elicitations must be handled inside the app:
        // expose only a foreground "Review in App" action with zero Allow/Deny buttons.
        let reviewOnlyApprovalCategory = UNNotificationCategory(
            identifier: Self.categoryActionReview,
            actions: [reviewAction],
            intentIdentifiers: [],
            options: []
        )
        // Single-question AskQuestion allows authenticated lock-screen quick text reply alongside "Review in App".
        let replyQuestionAction = UNTextInputNotificationAction(
            identifier: Self.actionReplyQuestionId,
            title: String(localized: "回复"),
            options: [.authenticationRequired],
            textInputButtonTitle: String(localized: "发送"),
            textInputPlaceholder: String(localized: "输入回复内容...")
        )
        let questionCategory = UNNotificationCategory(
            identifier: Self.categoryActionQuestion,
            actions: [replyQuestionAction, reviewAction],
            intentIdentifiers: [],
            options: []
        )
        let proceedCategory = UNNotificationCategory(
            identifier: Self.categoryProceed,
            actions: [proceedAction, viewPlanAction],
            intentIdentifiers: [],
            options: []
        )
        let compactNowAction = UNNotificationAction(
            identifier: Self.actionCompactNowId,
            title: String(localized: "立即压缩"),
            options: [.authenticationRequired]
        )
        let autoCompactCategory = UNNotificationCategory(
            identifier: Self.categoryAutoCompact,
            actions: [compactNowAction],
            intentIdentifiers: [],
            options: []
        )
        let quickReplyAction = UNTextInputNotificationAction(
            identifier: Self.actionQuickReplyId,
            title: String(localized: "快捷回复"),
            options: [.authenticationRequired],
            textInputButtonTitle: String(localized: "发送"),
            textInputPlaceholder: String(localized: "输入后续指令...")
        )
        let completeCategory = UNNotificationCategory(
            identifier: Self.categoryComplete,
            actions: [quickReplyAction],
            intentIdentifiers: [],
            options: []
        )

        UNUserNotificationCenter.current().setNotificationCategories([
            standardApprovalCategory,
            highRiskApprovalCategory,
            reviewOnlyApprovalCategory,
            questionCategory,
            proceedCategory,
            autoCompactCategory,
            completeCategory,
        ])
    }

    public func handleLiveActivityAuthorizationChange(_ enabled: Bool) {
        let previous = self.liveActivityAuthorizationEnabled
        guard previous != enabled else { return }
        self.liveActivityAuthorizationEnabled = enabled

        let settings = AppSettings.shared
        guard settings.isPaired, !settings.isDemoMode else { return }
        if PushPermissionSyncPolicy.shouldSyncOnLiveActivityAuthChange(
            previous: previous,
            current: enabled,
            userPreference: settings.enableLiveActivities
        ) {
            Task {
                await syncTokensAndPreferencesToPairedGateways(force: false)
            }
        }
    }

    public func refreshAuthorizationStatus(syncIfChanged: Bool = true) async {
        let settings = await UNUserNotificationCenter.current().notificationSettings()
        let previousStatus = self.authorizationStatus
        let newStatus = settings.authorizationStatus
        if previousStatus != newStatus {
            self.authorizationStatus = newStatus
        }
        let appSettings = AppSettings.shared
        // If already authorized and paired (outside Demo Mode), ensure APNs token is fresh.
        if (newStatus == .authorized || newStatus == .provisional),
           appSettings.isPaired,
           !appSettings.isDemoMode {
            UIApplication.shared.registerForRemoteNotifications()
        }
        if syncIfChanged,
           appSettings.isPaired,
           !appSettings.isDemoMode,
           PushPermissionSyncPolicy.shouldSyncOnNotificationStatusChange(
               previous: Self.mapNotificationAuthorization(previousStatus),
               current: Self.mapNotificationAuthorization(newStatus),
               userPreference: appSettings.enablePushNotifications
           ) {
            await syncTokensAndPreferencesToPairedGateways(force: false)
        }
    }

    /// Requests iOS notification authorization on explicit user action (or right after live pairing).
    /// Strictly no-ops in Demo Mode to keep App Review offline flow clean.
    public func requestAuthorizationAndRegister() async -> Bool {
        guard !AppSettings.shared.isDemoMode else { return false }
        do {
            let granted = try await UNUserNotificationCenter.current().requestAuthorization(
                options: [.alert, .sound, .badge]
            )
            await refreshAuthorizationStatus()
            if granted {
                AppSettings.shared.enablePushNotifications = true
                UIApplication.shared.registerForRemoteNotifications()
            }
            return granted
        } catch {
            print("[APNs] requestAuthorization failed: \(error.localizedDescription)")
            await refreshAuthorizationStatus()
            return false
        }
    }

    /// Called after pairing completes or when returning to foreground.
    /// Does not trigger permission popups unexpectedly; syncs tokens & multi-host labels to ALL paired gateways.
    public func syncAllTokensIfPaired(force: Bool = false) {
        let settings = AppSettings.shared
        guard settings.isPaired, !settings.isDemoMode else { return }

        Task {
            await refreshAuthorizationStatus(syncIfChanged: false)
            await syncTokensAndPreferencesToPairedGateways(force: force)
        }
    }

    private func syncTokensAndPreferencesToPairedGateways(force: Bool) async {
        let contexts = GatewayProfileStore.shared.allRequestContexts()
        let showLabel = contexts.count > 1

        for ctx in contexts {
            if let alertTok = deviceTokenHex {
                await uploadToken(
                    context: ctx,
                    tokenType: "alert",
                    token: alertTok,
                    cascadeId: nil,
                    showGatewayLabel: showLabel,
                    force: force
                )
            } else {
                // When Notifications are denied on cold start, registerForRemoteNotifications()
                // is skipped so deviceTokenHex is nil; still sync effective preferences so the
                // gateway suppresses wasted APNs alert/Live Activity pushes for any stored token.
                await uploadPreferences(
                    context: ctx,
                    showGatewayLabel: showLabel,
                    force: force
                )
            }
            if let startTok = liveActivityStartTokenHex {
                await uploadToken(
                    context: ctx,
                    tokenType: "live_activity_start",
                    token: startTok,
                    cascadeId: nil,
                    showGatewayLabel: showLabel,
                    force: force
                )
            }
        }
        for (cid, entry) in activeLiveActivityTokens {
            let targetCtx = resolveContext(forGatewayId: entry.gatewayId) ?? GatewayProfileStore.shared.activeProfileId.flatMap { GatewayProfileStore.shared.requestContext(for: $0) }
            if let targetCtx {
                await uploadToken(
                    context: targetCtx,
                    tokenType: "live_activity_update",
                    token: entry.token,
                    cascadeId: cid,
                    showGatewayLabel: showLabel,
                    force: force
                )
            }
        }
    }

    public func syncPreferencesWithGateway() {
        let settings = AppSettings.shared
        guard settings.isPaired, !settings.isDemoMode else { return }
        let contexts = GatewayProfileStore.shared.allRequestContexts()
        let showLabel = contexts.count > 1
        Task {
            for ctx in contexts {
                await uploadPreferences(
                    context: ctx,
                    showGatewayLabel: showLabel,
                    force: true
                )
            }
        }
    }

    /// Syncs multi-gateway display label preferences for a single gateway profile (e.g. after rename or removing a sibling host).
    public func syncGatewayLabel(for context: GatewayRequestContext, showLabel: Bool, label: String) async {
        let settings = AppSettings.shared
        guard !settings.isDemoMode else { return }
        _ = await sendPushTokenRequest(
            context: context,
            body: [
                "platform": "ios",
                "token_type": "preferences",
                "notifications_enabled": effectiveNotificationsEnabled,
                "live_activities_enabled": effectiveLiveActivitiesEnabled,
                "lang": Self.currentLanguageCode,
                "device_id": context.deviceID ?? "",
                "show_gateway_label": showLabel,
                "gateway_label": label
            ]
        )
    }

    /// Plays a short audio preview for the selected notification sound in Settings.
    public func previewNotificationSound(_ soundId: String) {
        let clean = soundId.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        previewPlayer?.stop()
        previewPlayer = nil

        if clean == "silence" || clean == "none" || clean.isEmpty {
            return
        }
        if clean == "default" {
            AudioServicesPlaySystemSound(1007)
            return
        }

        let fileURL = Bundle.main.url(forResource: clean, withExtension: "caf")
            ?? Bundle.main.url(forResource: clean, withExtension: "caf", subdirectory: "Sounds")
        guard let url = fileURL else {
            AudioServicesPlaySystemSound(1007)
            return
        }

        do {
            let session = AVAudioSession.sharedInstance()
            let hasActiveCaptureSession = VoiceCallManager.shared.isInCall
                || AudioRecorderManager.shared.isRecordingOrStarting
                || session.category == .playAndRecord
                || session.category == .record
            var ownedAmbientSession = false
            if !hasActiveCaptureSession {
                try session.setCategory(.ambient, options: [.mixWithOthers])
                try session.setActive(true)
                ownedAmbientSession = true
            }
            let player = try AVAudioPlayer(contentsOf: url)
            player.prepareToPlay()
            player.play()
            self.previewPlayer = player
            let releaseDelayNs = UInt64(max(0.5, player.duration + 0.35) * 1_000_000_000)
            Task { @MainActor [weak self, weak player, ownedAmbientSession] in
                try? await Task.sleep(nanoseconds: releaseDelayNs)
                guard let self, let player, self.previewPlayer === player else { return }
                self.previewPlayer = nil
                guard ownedAmbientSession else { return }
                DispatchQueue.global(qos: .utility).async {
                    let s = AVAudioSession.sharedInstance()
                    if s.category == .ambient {
                        try? s.setActive(false, options: .notifyOthersOnDeactivation)
                    }
                }
            }
        } catch {
            print("[APNs] Failed to preview sound \(clean): \(error.localizedDescription)")
        }
    }

    public func handleDidRegisterRemoteToken(_ hex: String) {
        let clean = hex.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty else { return }
        self.deviceTokenHex = clean

        let settings = AppSettings.shared
        guard settings.isPaired, !settings.isDemoMode else { return }
        let contexts = GatewayProfileStore.shared.allRequestContexts()
        let showLabel = contexts.count > 1
        Task {
            for ctx in contexts {
                await uploadToken(context: ctx, tokenType: "alert", token: clean, cascadeId: nil, showGatewayLabel: showLabel, force: false)
            }
        }
    }

    public func updateLiveActivityStartToken(_ hex: String) {
        let clean = hex.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty else { return }
        self.liveActivityStartTokenHex = clean

        let settings = AppSettings.shared
        guard settings.isPaired, !settings.isDemoMode else { return }
        let contexts = GatewayProfileStore.shared.allRequestContexts()
        let showLabel = contexts.count > 1
        Task {
            for ctx in contexts {
                await uploadToken(context: ctx, tokenType: "live_activity_start", token: clean, cascadeId: nil, showGatewayLabel: showLabel, force: false)
            }
        }
    }

    private func uploadLiveActivityTokenWithBackgroundProtection(
        context: GatewayRequestContext,
        token: String,
        cascadeId: String,
        showGatewayLabel: Bool
    ) async {
        let app = UIApplication.shared
        let bgState = OSAllocatedUnfairLock<(id: UIBackgroundTaskIdentifier, expired: Bool)>(initialState: (.invalid, false))
        let endBgTaskOnce: @Sendable () -> Void = {
            let id = bgState.withLock { state -> UIBackgroundTaskIdentifier in
                let prev = state.id
                state.id = .invalid
                return prev
            }
            guard id != .invalid else { return }
            if Thread.isMainThread {
                MainActor.assumeIsolated {
                    UIApplication.shared.endBackgroundTask(id)
                }
            } else {
                Task { @MainActor in
                    UIApplication.shared.endBackgroundTask(id)
                }
            }
        }
        let startedId = app.beginBackgroundTask(withName: "multigravity.liveActivityTokenUpload") {
            bgState.withLock { $0.expired = true }
            endBgTaskOnce()
        }
        let alreadyExpired = bgState.withLock { state -> Bool in
            if state.expired {
                return true
            }
            state.id = startedId
            return false
        }
        if alreadyExpired && startedId != .invalid {
            app.endBackgroundTask(startedId)
        }
        defer { endBgTaskOnce() }

        let maxAttempts = 2
        for attempt in 1...maxAttempts {
            let synced = await uploadToken(
                context: context,
                tokenType: "live_activity_update",
                token: token,
                cascadeId: cascadeId,
                showGatewayLabel: showGatewayLabel,
                force: false
            )
            if synced {
                return
            }
            guard let delayNs = LiveActivityUploadPolicy.retryDelayNanoseconds(attempt: attempt, maxAttempts: maxAttempts) else {
                return
            }
            guard !bgState.withLock({ $0.expired }),
                  activeLiveActivityTokens[cascadeId]?.token == token else {
                return
            }
            try? await Task.sleep(nanoseconds: delayNs)
            guard !bgState.withLock({ $0.expired }),
                  AppSettings.shared.isPaired,
                  !AppSettings.shared.isDemoMode,
                  activeLiveActivityTokens[cascadeId]?.token == token else {
                return
            }
        }
    }

    public func updateLiveActivityToken(cascadeId: String, tokenHex: String, gatewayId: String? = nil) {
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        let tok = tokenHex.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cid.isEmpty, !tok.isEmpty else { return }
        activeLiveActivityTokens[cid] = (token: tok, gatewayId: gatewayId)

        let settings = AppSettings.shared
        guard settings.isPaired, !settings.isDemoMode else { return }
        let targetCtx = resolveContext(forGatewayId: gatewayId)
            ?? GatewayProfileStore.shared.activeProfileId.flatMap { GatewayProfileStore.shared.requestContext(for: $0) }
        guard let targetCtx else { return }
        let showLabel = GatewayProfileStore.shared.hasMultipleGateways
        Task {
            await uploadLiveActivityTokenWithBackgroundProtection(
                context: targetCtx,
                token: tok,
                cascadeId: cid,
                showGatewayLabel: showLabel
            )
        }
    }

    private func removeSyncedActivitySignatures(forCascadeId cid: String) {
        let activitySuffix = ":\(cid)"
        lastSyncedActivitySignatures = lastSyncedActivitySignatures.filter { key, _ in
            key != cid && !key.hasSuffix(activitySuffix)
        }
        let inFlightSuffix = "|live_activity_update|\(cid)"
        inFlightTokenRequests = inFlightTokenRequests.filter { key, _ in
            !key.hasSuffix(inFlightSuffix)
        }
    }

    public func dropCachedLiveActivityToken(cascadeId: String) {
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cid.isEmpty else { return }
        activeLiveActivityTokens.removeValue(forKey: cid)
        removeSyncedActivitySignatures(forCascadeId: cid)
    }

    public func clearLiveActivityToken(cascadeId: String, gatewayId: String? = nil) {
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cid.isEmpty else { return }
        let prevGw = gatewayId ?? activeLiveActivityTokens[cid]?.gatewayId
        activeLiveActivityTokens.removeValue(forKey: cid)
        removeSyncedActivitySignatures(forCascadeId: cid)

        let settings = AppSettings.shared
        guard settings.isPaired, !settings.isDemoMode else { return }
        let targetCtx = resolveContext(forGatewayId: prevGw)
            ?? GatewayProfileStore.shared.activeProfileId.flatMap { GatewayProfileStore.shared.requestContext(for: $0) }
        guard let targetCtx else { return }
        Task {
            await sendDeletePushToken(context: targetCtx, tokenType: "live_activity_update", cascadeId: cid)
        }
    }

    public func unregisterFromGateway(context: GatewayRequestContext) async {
        lastSyncedAlertSignaturesByProfile.removeValue(forKey: context.profileId)
        lastSyncedStartSignaturesByProfile.removeValue(forKey: context.profileId)
        lastSyncedPreferencesSignaturesByProfile.removeValue(forKey: context.profileId)
        let profilePrefix = "\(context.profileId):"
        lastSyncedActivitySignatures = lastSyncedActivitySignatures.filter { key, _ in
            !key.hasPrefix(profilePrefix)
        }
        let inFlightPrefix = "\(context.profileId)|"
        inFlightTokenRequests = inFlightTokenRequests.filter { key, _ in
            !key.hasPrefix(inFlightPrefix)
        }
        await sendDeletePushToken(context: context, tokenType: nil, cascadeId: nil)
    }

    public func unregisterFromGateway(baseURL: URL?, authToken: String?, deviceId: String?) async {
        lastSyncedAlertSignaturesByProfile.removeAll()
        lastSyncedStartSignaturesByProfile.removeAll()
        lastSyncedPreferencesSignaturesByProfile.removeAll()
        lastSyncedActivitySignatures.removeAll()
        inFlightTokenRequests.removeAll()
        activeLiveActivityTokens.removeAll()
        guard let baseURL else { return }
        await sendDeletePushToken(baseURL: baseURL, tokenType: nil, cascadeId: nil, authToken: authToken, deviceId: deviceId)
    }

    private func resolveContext(forGatewayId rawGwId: String?, cascadeId: String? = nil) -> GatewayRequestContext? {
        let store = GatewayProfileStore.shared
        if let profile = store.profile(matchingGatewayId: rawGwId) {
            return store.requestContext(for: profile.id)
        }
        if let cid = cascadeId, !cid.isEmpty, let pid = store.profileId(containingCachedCascade: cid) {
            return store.requestContext(for: pid)
        }
        return nil
    }

    public func consumePendingRoute() -> NotificationRoute? {
        defer { pendingRoute = nil }
        return pendingRoute
    }

    public func clearPendingRouteIfMatching(_ route: NotificationRoute) {
        if pendingRoute == route {
            pendingRoute = nil
        }
    }

    public func consumePendingCascadeId() -> String? {
        guard case .cascade(let cid, _) = pendingRoute else { return nil }
        pendingRoute = nil
        return cid
    }

    public func route(_ route: NotificationRoute) {
        pendingRoute = route
        NotificationCenter.default.post(name: .openNotificationRoute, object: route)
    }

    public func routeToCascade(_ cascadeId: String, gatewayId: String? = nil) {
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cid.isEmpty else { return }
        route(.cascade(cascadeId: cid, gatewayId: gatewayId))
    }

    /// Removes delivered notifications for a given cascade from iOS Notification Center.
    /// When `approvalOnly` is true, only stale approval/proceed banners are cleared.
    public func clearDeliveredNotifications(for cascadeId: String, approvalOnly: Bool = false) {
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cid.isEmpty else { return }
        Task {
            await clearDeliveredNotificationsAsync(for: cid, approvalOnly: approvalOnly)
        }
    }

    @discardableResult
    public func clearDeliveredNotificationsAsync(for cascadeId: String, approvalOnly: Bool = false) async -> Int {
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cid.isEmpty else { return 0 }
        let center = UNUserNotificationCenter.current()
        let delivered = await center.deliveredNotifications()
        let matchingIDs = delivered.compactMap { notif -> String? in
            let content = notif.request.content
            guard Self.extractCascadeId(from: content.userInfo) == cid else { return nil }
            if approvalOnly {
                let rawCat = !content.categoryIdentifier.isEmpty
                    ? content.categoryIdentifier
                    : ((content.userInfo["category"] as? String)
                        ?? ((content.userInfo["aps"] as? [AnyHashable: Any])?["category"] as? String)
                        ?? "")
                let lower = rawCat.lowercased()
                guard lower == Self.categoryAction
                    || lower == Self.categoryActionHigh
                    || lower == Self.categoryActionReview
                    || lower == Self.categoryActionQuestion
                    || lower == Self.categoryProceed else {
                    return nil
                }
            }
            return notif.request.identifier
        }
        if !matchingIDs.isEmpty {
            center.removeDeliveredNotifications(withIdentifiers: matchingIDs)
        }
        return matchingIDs.count
    }

    /// Handles APNs silent background pushes (`content-available: 1`), e.g. clearing stale approval
    /// banners after an approval was resolved on desktop or another device.
    public func handleSilentRemoteNotification(_ userInfo: [AnyHashable: Any]) async -> UIBackgroundFetchResult {
        let action = ((userInfo["action"] as? String)
            ?? (userInfo["category"] as? String)
            ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard action == "dismiss_approval" else {
            return .noData
        }
        guard let cid = Self.extractCascadeId(from: userInfo), !cid.isEmpty else {
            return .noData
        }
        let removed = await clearDeliveredNotificationsAsync(for: cid, approvalOnly: true)
        return removed > 0 ? .newData : .noData
    }

    // MARK: - Networking Helpers

    private static var currentLanguageCode: String {
        DeviceTitleTargetLanguage.current().bcp47Tag
    }

    private func preferencesSignature(
        context: GatewayRequestContext,
        showGatewayLabel: Bool
    ) -> String {
        let settings = AppSettings.shared
        let langCode = Self.currentLanguageCode
        return "\(context.profileId)|preferences|\(effectiveNotificationsEnabled)|\(effectiveLiveActivitiesEnabled)|\(settings.notificationCompleteSound)|\(settings.notificationActionSound)|\(settings.notificationErrorSound)|\(langCode)|\(showGatewayLabel)|\(context.displayName)"
    }

    private func uploadPreferences(
        context: GatewayRequestContext,
        showGatewayLabel: Bool,
        force: Bool
    ) async {
        let settings = AppSettings.shared
        let langCode = Self.currentLanguageCode
        let notifEnabled = effectiveNotificationsEnabled
        let liveEnabled = effectiveLiveActivitiesEnabled
        let signature = preferencesSignature(context: context, showGatewayLabel: showGatewayLabel)
        let inFlightKey = "\(context.profileId)|preferences|"

        if !force {
            if inFlightTokenRequests[inFlightKey]?.signature == signature { return }
            if lastSyncedPreferencesSignaturesByProfile[context.profileId] == signature { return }
        }

        nextPushTokenRequestID &+= 1
        let requestID = nextPushTokenRequestID
        inFlightTokenRequests[inFlightKey] = InFlightTokenRequest(id: requestID, signature: signature)
        defer {
            if inFlightTokenRequests[inFlightKey]?.id == requestID {
                inFlightTokenRequests.removeValue(forKey: inFlightKey)
            }
        }

        let body: [String: Any] = [
            "platform": "ios",
            "token_type": "preferences",
            "notifications_enabled": notifEnabled,
            "live_activities_enabled": liveEnabled,
            "sound_complete": settings.notificationCompleteSound,
            "sound_action": settings.notificationActionSound,
            "sound_error": settings.notificationErrorSound,
            "lang": langCode,
            "device_id": context.deviceID ?? "",
            "show_gateway_label": showGatewayLabel,
            "gateway_label": context.displayName
        ]

        let ok = await sendPushTokenRequest(context: context, body: body)
        if ok && inFlightTokenRequests[inFlightKey]?.id == requestID {
            let previousSignature = lastSyncedPreferencesSignaturesByProfile[context.profileId]
            lastSyncedPreferencesSignaturesByProfile[context.profileId] = signature
            if PushPermissionSyncPolicy.shouldInvalidateTokenSignaturesAfterPreferencesSync(
                previousPreferencesSignature: previousSignature,
                newPreferencesSignature: signature
            ) {
                // Gateway preferences changed via token_type="preferences"; invalidate cached
                // alert / push-to-start token signatures so a subsequent offline toggle-back
                // still retries on foreground resume instead of matching a stale pre-toggle cache.
                lastSyncedAlertSignaturesByProfile.removeValue(forKey: context.profileId)
                lastSyncedStartSignaturesByProfile.removeValue(forKey: context.profileId)
            }
        }
    }

    @discardableResult
    private func uploadToken(
        context: GatewayRequestContext,
        tokenType: String,
        token: String,
        cascadeId: String?,
        showGatewayLabel: Bool,
        force: Bool
    ) async -> Bool {
        let settings = AppSettings.shared
        let langCode = Self.currentLanguageCode
        let notifEnabled = effectiveNotificationsEnabled
        let liveEnabled = effectiveLiveActivitiesEnabled
        let signature = "\(context.profileId)|\(tokenType)|\(token)|\(Self.apnsEnvironment)|\(notifEnabled)|\(liveEnabled)|\(settings.notificationCompleteSound)|\(settings.notificationActionSound)|\(settings.notificationErrorSound)|\(langCode)|\(showGatewayLabel)|\(context.displayName)"
        let prefSignature = preferencesSignature(context: context, showGatewayLabel: showGatewayLabel)

        let inFlightKey = "\(context.profileId)|\(tokenType)|\(cascadeId ?? "")"

        if !force {
            if inFlightTokenRequests[inFlightKey]?.signature == signature { return false }
            switch tokenType {
            case "alert":
                if lastSyncedAlertSignaturesByProfile[context.profileId] == signature { return true }
            case "live_activity_start":
                if lastSyncedStartSignaturesByProfile[context.profileId] == signature { return true }
            case "live_activity_update":
                if let cid = cascadeId, lastSyncedActivitySignatures["\(context.profileId):\(cid)"] == signature { return true }
            default:
                break
            }
        }

        nextPushTokenRequestID &+= 1
        let requestID = nextPushTokenRequestID
        inFlightTokenRequests[inFlightKey] = InFlightTokenRequest(id: requestID, signature: signature)
        defer {
            if inFlightTokenRequests[inFlightKey]?.id == requestID {
                inFlightTokenRequests.removeValue(forKey: inFlightKey)
            }
        }

        var body: [String: Any] = [
            "platform": "ios",
            "token_type": tokenType,
            "token": token,
            "apns_env": Self.apnsEnvironment,
            "notifications_enabled": notifEnabled,
            "live_activities_enabled": liveEnabled,
            "lang": langCode,
            "show_gateway_label": showGatewayLabel,
            "gateway_label": context.displayName
        ]
        if tokenType == "alert" {
            body["sound_complete"] = settings.notificationCompleteSound
            body["sound_action"] = settings.notificationActionSound
            body["sound_error"] = settings.notificationErrorSound
        }
        if let cid = cascadeId, !cid.isEmpty {
            body["cascade_id"] = cid
        }
        if let did = context.deviceID, !did.isEmpty {
            body["device_id"] = did
        }

        let ok = await sendPushTokenRequest(context: context, body: body)
        if ok && inFlightTokenRequests[inFlightKey]?.id == requestID {
            switch tokenType {
            case "alert":
                lastSyncedAlertSignaturesByProfile[context.profileId] = signature
                lastSyncedPreferencesSignaturesByProfile[context.profileId] = prefSignature
            case "live_activity_start":
                lastSyncedStartSignaturesByProfile[context.profileId] = signature
            case "live_activity_update":
                if let cid = cascadeId {
                    lastSyncedActivitySignatures["\(context.profileId):\(cid)"] = signature
                }
            default:
                break
            }
            return true
        }
        return false
    }

    @discardableResult
    private func sendPushTokenRequest(context: GatewayRequestContext, body: [String: Any]) async -> Bool {
        guard let data = try? JSONSerialization.data(withJSONObject: body) else { return false }
        let isCell = !NetworkStatus.shared.isDirectWifi
        let allowVpnLan = NetworkStatus.shared.isVpnActive
        let isBackground = UIApplication.shared.applicationState == .background
        let activeKey = NetworkStatus.normalizedEndpointKey(context.activeURL?.absoluteString)
        let rawCandidates = context.candidateURLs(isCellular: isCell, allowVpnLan: allowVpnLan).map { url in
            let isLanOnly = NetworkTransport.isLanOnlyHost(url.host ?? "")
            let isVerifiedLan = isLanOnly && NetworkStatus.shared.isVerifiedLanEndpoint(url.absoluteString)
            let isActiveURL: Bool = {
                guard let activeKey,
                      let candidateKey = NetworkStatus.normalizedEndpointKey(url.absoluteString) else {
                    return false
                }
                return candidateKey == activeKey
            }()
            return PushEndpointCandidate(
                url: url,
                isLanOnly: isLanOnly,
                isVerifiedLan: isVerifiedLan,
                isActiveURL: isActiveURL
            )
        }
        let orderedCandidates = LiveActivityUploadPolicy.prioritizeCandidates(rawCandidates, isBackground: isBackground)
        for candidate in orderedCandidates {
            let baseURL = candidate.url
            let endpoint = baseURL.appendingPathComponent("api/v1/device/push-token")
            var request = URLRequest(url: endpoint)
            request.httpMethod = "POST"
            request.timeoutInterval = LiveActivityUploadPolicy.requestTimeout(
                isLanOnly: candidate.isLanOnly,
                isBackground: isBackground
            )
            request.setValue("application/json", forHTTPHeaderField: "Content-Type")
            if let authTok = context.deviceToken, !authTok.isEmpty {
                request.setValue("Bearer \(authTok)", forHTTPHeaderField: "Authorization")
                request.setValue(authTok, forHTTPHeaderField: "x-device-token")
            }
            request.httpBody = data
            do {
                let (_, response) = try await NetworkTransport.shared.send(request: request, context: context)
                if let httpResp = response as? HTTPURLResponse, (200...299).contains(httpResp.statusCode) {
                    return true
                }
            } catch {
                continue
            }
        }
        return false
    }

    private func sendDeletePushToken(
        context: GatewayRequestContext,
        tokenType: String?,
        cascadeId: String?
    ) async {
        let isCell = !NetworkStatus.shared.isDirectWifi
        let allowVpnLan = NetworkStatus.shared.isVpnActive
        for baseURL in context.candidateURLs(isCellular: isCell, allowVpnLan: allowVpnLan) {
            var comps = URLComponents(url: baseURL.appendingPathComponent("api/v1/device/push-token"), resolvingAgainstBaseURL: false)
            var queryItems: [URLQueryItem] = []
            if let tokenType, !tokenType.isEmpty {
                queryItems.append(URLQueryItem(name: "token_type", value: tokenType))
            }
            if let cascadeId, !cascadeId.isEmpty {
                queryItems.append(URLQueryItem(name: "cascade_id", value: cascadeId))
            }
            if let did = context.deviceID, !did.isEmpty {
                queryItems.append(URLQueryItem(name: "device_id", value: did))
            }
            if !queryItems.isEmpty {
                comps?.queryItems = queryItems
            }
            guard let url = comps?.url else { continue }
            var request = URLRequest(url: url)
            request.httpMethod = "DELETE"
            request.timeoutInterval = NetworkTransport.isLanOnlyHost(baseURL.host ?? "") ? 2.0 : 8.0
            if let authTok = context.deviceToken, !authTok.isEmpty {
                request.setValue("Bearer \(authTok)", forHTTPHeaderField: "Authorization")
                request.setValue(authTok, forHTTPHeaderField: "x-device-token")
            }
            if let (_, resp) = try? await NetworkTransport.shared.send(request: request, context: context),
               let http = resp as? HTTPURLResponse, (200...299).contains(http.statusCode) {
                return
            }
        }
    }

    // MARK: - Gateway Alert Category Preferences

    public func fetchAlertPreferences() async {
        let settings = AppSettings.shared
        guard settings.isPaired, !settings.isDemoMode, let baseURL = settings.serverURL else { return }
        isLoadingAlertPreferences = true
        alertPreferencesSyncError = nil
        defer { isLoadingAlertPreferences = false }

        var request = URLRequest(url: baseURL.appendingPathComponent("api/v1/push/preferences"))
        request.httpMethod = "GET"
        request.timeoutInterval = 8.0
        if let authTok = KeychainHelper.shared.read(key: .deviceToken) ?? settings.deviceToken, !authTok.isEmpty {
            request.setValue("Bearer \(authTok)", forHTTPHeaderField: "Authorization")
            request.setValue(authTok, forHTTPHeaderField: "x-device-token")
        }

        do {
            let (data, response) = try await NetworkTransport.shared.send(request: request)
            if let httpResp = response as? HTTPURLResponse, (200...299).contains(httpResp.statusCode) {
                let decoded = try JSONDecoder().decode(GatewayAlertPreferences.self, from: data)
                if self.alertPreferences != decoded {
                    self.alertPreferences = decoded
                }
            }
        } catch {
            // Older gateways without /api/v1/push/preferences keep local defaults silently.
        }
    }

    public func updateAlertPreference(key: String, value: Bool) async {
        await postAlertPreferenceFields([key: value]) { prefs in
            prefs.apply(key: key, value: value)
        }
    }

    public func updateAlertPreference(key: String, intValue: Int) async {
        await postAlertPreferenceFields([key: intValue]) { prefs in
            prefs.apply(key: key, intValue: intValue)
        }
    }

    public func updateDesktopApprovalStrategy(muteApprovals: Bool, delaySeconds: Int?) async {
        var fields: [String: Any] = ["desktop_active_mute_approvals": muteApprovals]
        if let delaySeconds {
            fields["desktop_approval_delay_seconds"] = delaySeconds
        }
        await postAlertPreferenceFields(fields) { prefs in
            prefs.desktopActiveMuteApprovals = muteApprovals
            if let delaySeconds {
                prefs.desktopApprovalDelaySeconds = delaySeconds
            }
        }
    }

    public func updateQuietHours(
        enabled: Bool? = nil,
        start: String? = nil,
        end: String? = nil,
        allow: String? = nil
    ) async {
        var fields: [String: Any] = [:]
        if let enabled { fields["quiet_hours_enabled"] = enabled }
        if let start { fields["quiet_hours_start"] = start }
        if let end { fields["quiet_hours_end"] = end }
        if let allow { fields["quiet_hours_allow"] = allow }
        let tz = TimeZone.current.identifier
        if !tz.isEmpty && (enabled == true || start != nil || end != nil) {
            fields["quiet_hours_tz"] = tz
        }
        guard !fields.isEmpty else { return }
        await postAlertPreferenceFields(fields) { prefs in
            if let enabled { prefs.quietHoursEnabled = enabled }
            if let start { prefs.quietHoursStart = start }
            if let end { prefs.quietHoursEnd = end }
            if let allow { prefs.quietHoursAllow = allow }
            if let tzVal = fields["quiet_hours_tz"] as? String {
                prefs.quietHoursTZ = tzVal
            }
        }
    }

    private func postAlertPreferenceFields(
        _ fields: [String: Any],
        apply: (inout GatewayAlertPreferences) -> Void
    ) async {
        let previous = self.alertPreferences
        var optimistic = previous
        apply(&optimistic)
        self.alertPreferences = optimistic
        self.alertPreferencesSyncError = nil

        let settings = AppSettings.shared
        guard settings.isPaired, !settings.isDemoMode, let baseURL = settings.serverURL else { return }

        guard let data = try? JSONSerialization.data(withJSONObject: fields) else { return }
        var request = URLRequest(url: baseURL.appendingPathComponent("api/v1/push/preferences"))
        request.httpMethod = "POST"
        request.timeoutInterval = 8.0
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        if let authTok = KeychainHelper.shared.read(key: .deviceToken) ?? settings.deviceToken, !authTok.isEmpty {
            request.setValue("Bearer \(authTok)", forHTTPHeaderField: "Authorization")
            request.setValue(authTok, forHTTPHeaderField: "x-device-token")
        }
        request.httpBody = data

        do {
            let (respData, response) = try await NetworkTransport.shared.send(request: request)
            if let httpResp = response as? HTTPURLResponse, (200...299).contains(httpResp.statusCode) {
                if let decoded = try? JSONDecoder().decode(GatewayAlertPreferences.self, from: respData) {
                    let hasTaskApprovalKey = fields["task_approval"] != nil
                    let hasTaskErrorKey = fields["task_error"] != nil
                    let hasDesktopKey = fields.keys.contains { $0.hasPrefix("desktop_") }
                    let hasDelayKey = fields["desktop_approval_delay_seconds"] != nil
                    let hasMuteExternalKey = fields["mute_app_push_when_external_active"] != nil
                    let hasQuietHoursKey = fields.keys.contains { $0.hasPrefix("quiet_hours_") }
                    if (hasTaskApprovalKey && !decoded.supportsTaskApproval) || (hasTaskErrorKey && !decoded.supportsTaskError) {
                        self.alertPreferences = previous
                        self.alertPreferencesSyncError = String(localized: "当前网关版本暂不支持此选项，请升级网关")
                        return
                    }
                    if hasDesktopKey && !decoded.supportsDesktopActiveMute {
                        self.alertPreferences = previous
                        self.alertPreferencesSyncError = String(localized: "当前网关版本暂不支持此选项，请升级网关")
                        return
                    }
                    if hasDelayKey && !decoded.supportsDesktopApprovalDelay {
                        self.alertPreferences = decoded
                        self.alertPreferencesSyncError = String(localized: "当前网关版本暂不支持延时补推，请升级网关")
                        return
                    }
                    if hasMuteExternalKey && !decoded.supportsMuteAppPushWhenExternalActive {
                        self.alertPreferences = previous
                        self.alertPreferencesSyncError = String(localized: "当前网关版本暂不支持此选项，请升级网关")
                        return
                    }
                    if hasQuietHoursKey && !decoded.supportsQuietHours {
                        self.alertPreferences = previous
                        self.alertPreferencesSyncError = String(localized: "当前网关版本暂不支持此选项，请升级网关")
                        return
                    }
                    self.alertPreferences = decoded
                }
            } else {
                self.alertPreferences = previous
                self.alertPreferencesSyncError = String(localized: "同步失败，请稍后重试")
            }
        } catch {
            self.alertPreferences = previous
            self.alertPreferencesSyncError = String(localized: "同步失败，请检查网关连接")
        }
    }

    private func sendDeletePushToken(
        baseURL: URL,
        tokenType: String?,
        cascadeId: String?,
        authToken: String?,
        deviceId: String?
    ) async {
        var comps = URLComponents(url: baseURL.appendingPathComponent("api/v1/device/push-token"), resolvingAgainstBaseURL: false)
        var queryItems: [URLQueryItem] = []
        if let tokenType, !tokenType.isEmpty {
            queryItems.append(URLQueryItem(name: "token_type", value: tokenType))
        }
        if let cascadeId, !cascadeId.isEmpty {
            queryItems.append(URLQueryItem(name: "cascade_id", value: cascadeId))
        }
        if let deviceId, !deviceId.isEmpty {
            queryItems.append(URLQueryItem(name: "device_id", value: deviceId))
        }
        if !queryItems.isEmpty {
            comps?.queryItems = queryItems
        }
        guard let url = comps?.url else { return }

        var request = URLRequest(url: url)
        request.httpMethod = "DELETE"
        request.timeoutInterval = 8.0
        if let authToken, !authToken.isEmpty {
            request.setValue("Bearer \(authToken)", forHTTPHeaderField: "Authorization")
            request.setValue(authToken, forHTTPHeaderField: "x-device-token")
        }
        _ = try? await NetworkTransport.shared.send(request: request)
    }

    nonisolated public static func extractCascadeId(from userInfo: [AnyHashable: Any]) -> String? {
        if let raw = userInfo["cascadeId"] as? String {
            let cid = raw.trimmingCharacters(in: .whitespacesAndNewlines)
            if CacheManager.isValidCascadeId(cid) {
                return cid
            }
        }
        if let raw = userInfo["cascade_id"] as? String {
            let cid = raw.trimmingCharacters(in: .whitespacesAndNewlines)
            if CacheManager.isValidCascadeId(cid) {
                return cid
            }
        }
        if let urlStr = userInfo["url"] as? String,
           let url = URL(string: urlStr.trimmingCharacters(in: .whitespacesAndNewlines)),
           url.host?.lowercased() == "cascade" {
            let trimmed = url.path.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            if CacheManager.isValidCascadeId(trimmed) { return trimmed }
        }
        return nil
    }

    nonisolated public static func extractGatewayId(from userInfo: [AnyHashable: Any]) -> String? {
        if let gw = (userInfo["gatewayId"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines), !gw.isEmpty {
            return gw
        }
        if let gw = (userInfo["gateway_id"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines), !gw.isEmpty {
            return gw
        }
        if let urlStr = userInfo["url"] as? String,
           let url = URL(string: urlStr.trimmingCharacters(in: .whitespacesAndNewlines)),
           let comps = URLComponents(url: url, resolvingAgainstBaseURL: false),
           let gw = comps.queryItems?.first(where: { $0.name == "gw" || $0.name == "gatewayId" })?.value?.trimmingCharacters(in: .whitespacesAndNewlines),
           !gw.isEmpty {
            return gw
        }
        return nil
    }

    nonisolated private static func parseNonNegativeStepIndex(_ raw: Any?) -> Int? {
        guard let raw else { return nil }
        if raw is Bool { return nil }
        if let intVal = raw as? Int {
            return intVal >= 0 ? intVal : nil
        }
        if let numVal = raw as? NSNumber {
            if CFGetTypeID(numVal) == CFBooleanGetTypeID() { return nil }
            let intVal = numVal.intValue
            guard numVal.doubleValue == Double(intVal), intVal >= 0 else { return nil }
            return intVal
        }
        if let strVal = raw as? String {
            let trimmed = strVal.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !trimmed.isEmpty, let intVal = Int(trimmed), intVal >= 0 else { return nil }
            return intVal
        }
        return nil
    }

    nonisolated public static func extractExpectedStepIndex(from userInfo: [AnyHashable: Any]) -> Int? {
        for key in ["expectedStepIndex", "stepIndex", "step_index", "step"] {
            if let parsed = parseNonNegativeStepIndex(userInfo[key]) {
                return parsed
            }
        }
        for urlKey in ["url", "deeplink"] {
            if let urlStr = userInfo[urlKey] as? String,
               let url = URL(string: urlStr.trimmingCharacters(in: .whitespacesAndNewlines)),
               let comps = URLComponents(url: url, resolvingAgainstBaseURL: false),
               let item = comps.queryItems?.first(where: {
                   $0.name == "step" || $0.name == "stepIndex" || $0.name == "expectedStepIndex" || $0.name == "step_index"
               }),
               let parsed = parseNonNegativeStepIndex(item.value) {
                return parsed
            }
        }
        return nil
    }

    nonisolated private static func extractNotificationRoute(
        from userInfo: [AnyHashable: Any],
        categoryIdentifier: String
    ) -> NotificationRoute? {
        let gwId = extractGatewayId(from: userInfo)
        if let cid = extractCascadeId(from: userInfo) {
            return .cascade(cascadeId: cid, gatewayId: gwId)
        }
        let rawCategory = !categoryIdentifier.isEmpty
            ? categoryIdentifier
            : ((userInfo["category"] as? String)
                ?? ((userInfo["aps"] as? [AnyHashable: Any])?["category"] as? String)
                ?? "")
        if rawCategory.lowercased() == "quota_alert" {
            return .quota(gatewayId: gwId)
        }
        if let urlStr = userInfo["url"] as? String,
           let url = URL(string: urlStr.trimmingCharacters(in: .whitespacesAndNewlines)),
           let scheme = url.scheme?.lowercased(),
           scheme == "antigravity" || scheme == "agy" || scheme == "multigravity" {
            let host = url.host?.lowercased() ?? ""
            if host == "quota" {
                return .quota(gatewayId: gwId)
            }
            // Only allow safe navigation deep links from remote push payloads; never allow
            // push notifications to trigger pairing, share handoffs, recording stop/send, or quick actions.
            if host == "cascade" {
                let cid = url.path.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
                if CacheManager.isValidCascadeId(cid) {
                    return .cascade(cascadeId: cid, gatewayId: gwId)
                }
                return nil
            }
            if host == "conversations" || host == "home" {
                return .deepLink(url)
            }
            if let rawHost = url.host, CacheManager.isValidCascadeId(rawHost) {
                return .cascade(cascadeId: rawHost, gatewayId: gwId)
            }
        }
        return nil
    }
    @MainActor
    fileprivate func handleQuickAction(
        actionIdentifier: String,
        cascadeId: String,
        gatewayId: String? = nil,
        expectedStepIndex: Int? = nil,
        replyText: String? = nil
    ) async {
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cid.isEmpty else { return }
        guard !AppSettings.shared.isDemoMode else {
            route(.cascade(cascadeId: cid, gatewayId: gatewayId))
            return
        }
        let targetCtx = resolveContext(forGatewayId: gatewayId, cascadeId: cid)
            ?? GatewayProfileStore.shared.activeProfileId.flatMap { GatewayProfileStore.shared.requestContext(for: $0) }
        guard let targetCtx else {
            route(.cascade(cascadeId: cid, gatewayId: gatewayId))
            return
        }

        let app = UIApplication.shared
        let bgState = OSAllocatedUnfairLock<(id: UIBackgroundTaskIdentifier, expired: Bool)>(initialState: (.invalid, false))
        let endBgTaskOnce: @Sendable () -> Void = {
            let id = bgState.withLock { state -> UIBackgroundTaskIdentifier in
                let prev = state.id
                state.id = .invalid
                return prev
            }
            guard id != .invalid else { return }
            if Thread.isMainThread {
                MainActor.assumeIsolated {
                    UIApplication.shared.endBackgroundTask(id)
                }
            } else {
                Task { @MainActor in
                    UIApplication.shared.endBackgroundTask(id)
                }
            }
        }
        let startedId = app.beginBackgroundTask(withName: "multigravity.quickApproval") {
            bgState.withLock { $0.expired = true }
            endBgTaskOnce()
        }
        let alreadyExpired = bgState.withLock { state -> Bool in
            if state.expired {
                return true
            }
            state.id = startedId
            return false
        }
        if alreadyExpired && startedId != .invalid {
            app.endBackgroundTask(startedId)
        }
        defer { endBgTaskOnce() }

        let api = APIClient()
        if actionIdentifier == Self.actionCompactNowId {
            do {
                try await api.triggerAutoCompact(
                    cascadeId: cid,
                    source: "ios_notif_compact",
                    context: targetCtx
                )
            } catch {
                print("[APNs] Quick compact action failed for \(cid): \(error.localizedDescription)")
                await postLocalQuickActionNotice(
                    cascadeId: cid,
                    gatewayId: targetCtx.gatewayId ?? targetCtx.profileId,
                    title: String(localized: "压缩上下文失败"),
                    body: String(localized: "请打开 App 确认当前会话状态"),
                    categoryIdentifier: Self.categoryComplete
                )
            }
            return
        }
        do {
            let snap = try await api.fetchMessages(cascadeId: cid, limit: 5, context: targetCtx)
            if actionIdentifier == Self.actionApproveId {
                if let interaction = snap.pendingInteraction {
                    // Guard against TOCTOU step drift between push dispatch and lock-screen action tap.
                    if let expected = expectedStepIndex, interaction.stepIndex != expected {
                        await clearDeliveredNotificationsAsync(for: cid, approvalOnly: true)
                        await postLocalQuickActionNotice(
                            cascadeId: cid,
                            gatewayId: targetCtx.gatewayId ?? targetCtx.profileId,
                            expectedStepIndex: interaction.stepIndex,
                            title: String(localized: "⚠️ Antigravity 需要审批"),
                            body: String(localized: "审批内容已更新，请重新确认"),
                            categoryIdentifier: Self.categoryActionHigh
                        )
                        return
                    }
                    let kind = interaction.type.lowercased()
                    let isHighRisk = interaction.approvalPreview?.riskLevel?.lowercased() == "high"
                    let requiresInAppReview = isHighRisk
                        || kind == "ask_question"
                        || kind == "workflow_approval"
                        || kind == "elicitation"
                        || !(interaction.questions ?? []).isEmpty
                    if requiresInAppReview {
                        await postLocalQuickActionNotice(
                            cascadeId: cid,
                            gatewayId: targetCtx.gatewayId ?? targetCtx.profileId,
                            expectedStepIndex: interaction.stepIndex,
                            title: isHighRisk ? String(localized: "🚨 高危操作审批") : String(localized: "⚠️ Antigravity 需要审批"),
                            body: isHighRisk ? String(localized: "高危操作，请打开 App 核验后再允许") : String(localized: "请打开 App 查看完整详情并确认"),
                            categoryIdentifier: isHighRisk ? Self.categoryActionHigh : Self.categoryActionReview
                        )
                        return
                    }
                    let approveOpt = interaction.options.first(where: {
                        $0.isDeny != true && $0.id != "5" && $0.id != "__write_in__"
                    }) ?? interaction.options.first
                    let optId = approveOpt?.id ?? interaction.defaultOptionId ?? "1"
                    let scopeVal = approveOpt?.scope ?? 1
                    try await api.submitInteraction(
                        cascadeId: cid,
                        trajectoryId: interaction.trajectoryId,
                        stepIndex: interaction.stepIndex,
                        expectedStepIndex: expectedStepIndex,
                        type: interaction.type,
                        optionId: optId,
                        scope: scopeVal,
                        allow: true,
                        writeInResponse: "",
                        skipped: false,
                        target: interaction.target,
                        questionResponses: nil,
                        source: "ios_notif_approve",
                        context: targetCtx
                    )
                    AppReviewManager.shared.recordBackgroundDelight(.remoteQuickApproval, cascadeId: cid)
                    await clearDeliveredNotificationsAsync(for: cid, approvalOnly: true)
                } else if snap.canProceed {
                    // Guard against cross-state TOCTOU: an action bound to a specific interaction step
                    // must not silently proceed a subsequent implementation plan after that step resolved.
                    if let expected = expectedStepIndex, expected >= 0 {
                        await clearDeliveredNotificationsAsync(for: cid, approvalOnly: true)
                        await postLocalQuickActionNotice(
                            cascadeId: cid,
                            gatewayId: targetCtx.gatewayId ?? targetCtx.profileId,
                            expectedStepIndex: nil,
                            title: String(localized: "⚠️ Antigravity 需要审批"),
                            body: String(localized: "审批内容已更新，请重新确认"),
                            categoryIdentifier: Self.categoryActionHigh
                        )
                        return
                    }
                    let uri = (snap.proceedArtifactUri?.isEmpty == false) ? snap.proceedArtifactUri! : "implementation_plan.md"
                    try await api.proceedArtifact(
                        cascadeId: cid,
                        artifactUri: uri,
                        model: snap.activeModel,
                        context: targetCtx
                    )
                    AppReviewManager.shared.recordBackgroundDelight(.remoteQuickProceed, cascadeId: cid)
                    await clearDeliveredNotificationsAsync(for: cid, approvalOnly: true)
                } else {
                    await clearDeliveredNotificationsAsync(for: cid, approvalOnly: true)
                }
            } else if actionIdentifier == Self.actionDenyId {
                if let interaction = snap.pendingInteraction {
                    // Guard against TOCTOU step drift before blindly denying a newer step.
                    if let expected = expectedStepIndex, interaction.stepIndex != expected {
                        await clearDeliveredNotificationsAsync(for: cid, approvalOnly: true)
                        await postLocalQuickActionNotice(
                            cascadeId: cid,
                            gatewayId: targetCtx.gatewayId ?? targetCtx.profileId,
                            expectedStepIndex: interaction.stepIndex,
                            title: String(localized: "⚠️ Antigravity 需要审批"),
                            body: String(localized: "审批内容已更新，请重新确认"),
                            categoryIdentifier: Self.categoryActionHigh
                        )
                        return
                    }
                    // Interactive questions / forms have no binary Deny semantics; never silently cancel/skip them from a notification action.
                    let kind = interaction.type.lowercased()
                    if kind == "ask_question" || kind == "elicitation" || !(interaction.questions ?? []).isEmpty {
                        await postLocalQuickActionNotice(
                            cascadeId: cid,
                            gatewayId: targetCtx.gatewayId ?? targetCtx.profileId,
                            expectedStepIndex: interaction.stepIndex,
                            title: String(localized: "⚠️ Antigravity 需要审批"),
                            body: String(localized: "请打开 App 查看完整详情并确认"),
                            categoryIdentifier: Self.categoryActionReview
                        )
                        return
                    }
                    let denyOpt = interaction.options.first(where: { $0.isDeny == true || $0.id == "5" })
                    try await api.submitInteraction(
                        cascadeId: cid,
                        trajectoryId: interaction.trajectoryId,
                        stepIndex: interaction.stepIndex,
                        expectedStepIndex: expectedStepIndex,
                        type: interaction.type,
                        optionId: denyOpt?.id ?? "",
                        scope: denyOpt?.scope ?? 1,
                        allow: false,
                        writeInResponse: "",
                        skipped: denyOpt == nil,
                        target: interaction.target,
                        questionResponses: nil,
                        source: "ios_notif_reject",
                        context: targetCtx
                    )
                } else if snap.canProceed {
                    // Guard against cross-state TOCTOU before blindly dismissing a newer proceed prompt.
                    if let expected = expectedStepIndex, expected >= 0 {
                        await clearDeliveredNotificationsAsync(for: cid, approvalOnly: true)
                        await postLocalQuickActionNotice(
                            cascadeId: cid,
                            gatewayId: targetCtx.gatewayId ?? targetCtx.profileId,
                            expectedStepIndex: nil,
                            title: String(localized: "⚠️ Antigravity 需要审批"),
                            body: String(localized: "审批内容已更新，请重新确认"),
                            categoryIdentifier: Self.categoryActionHigh
                        )
                        return
                    }
                    await api.dismissProceed(
                        cascadeId: cid,
                        totalSteps: snap.totalSteps,
                        context: targetCtx
                    )
                    ActivityManager.shared.markProceedDismissed(cascadeId: cid, stepCount: snap.totalSteps)
                    ActivityManager.shared.endActivity(
                        for: cid,
                        finalStatus: "COMPLETED",
                        dismissalPolicy: .immediate,
                        suppressAutoRestart: true
                    )
                }
                await clearDeliveredNotificationsAsync(for: cid, approvalOnly: true)
            } else if actionIdentifier == Self.actionReplyQuestionId {
                let trimmedReply = (replyText ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                guard !trimmedReply.isEmpty else {
                    route(.cascade(cascadeId: cid, gatewayId: gatewayId))
                    return
                }
                guard let interaction = snap.pendingInteraction else {
                    await clearDeliveredNotificationsAsync(for: cid, approvalOnly: true)
                    return
                }
                // Guard against TOCTOU step drift between push dispatch and lock-screen reply submit.
                if let expected = expectedStepIndex, interaction.stepIndex != expected {
                    await clearDeliveredNotificationsAsync(for: cid, approvalOnly: true)
                    await postLocalQuickActionNotice(
                        cascadeId: cid,
                        gatewayId: targetCtx.gatewayId ?? targetCtx.profileId,
                        expectedStepIndex: interaction.stepIndex,
                        title: String(localized: "⚠️ Antigravity 需要审批"),
                        body: String(localized: "审批内容已更新，请重新确认"),
                        categoryIdentifier: Self.categoryActionReview
                    )
                    return
                }
                let kind = interaction.type.lowercased()
                let questionCount = interaction.questions?.count ?? 0
                guard kind == "ask_question", questionCount <= 1 else {
                    await postLocalQuickActionNotice(
                        cascadeId: cid,
                        gatewayId: targetCtx.gatewayId ?? targetCtx.profileId,
                        expectedStepIndex: interaction.stepIndex,
                        title: String(localized: "⚠️ Antigravity 需要审批"),
                        body: String(localized: "请打开 App 查看完整详情并确认"),
                        categoryIdentifier: Self.categoryActionReview
                    )
                    return
                }
                let responses: [QuestionResponse]? = questionCount == 1
                    ? [QuestionResponse(questionIndex: 0, selectedOptionIds: [], writeInResponse: trimmedReply, skipped: false)]
                    : nil
                try await api.submitInteraction(
                    cascadeId: cid,
                    trajectoryId: interaction.trajectoryId,
                    stepIndex: interaction.stepIndex,
                    expectedStepIndex: expectedStepIndex,
                    type: interaction.type,
                    optionId: "__write_in__",
                    scope: 1,
                    allow: true,
                    writeInResponse: trimmedReply,
                    skipped: false,
                    target: interaction.target,
                    questionResponses: responses,
                    source: "ios_notif_reply",
                    context: targetCtx
                )
                AppReviewManager.shared.recordBackgroundDelight(.remoteQuickApproval, cascadeId: cid)
                await clearDeliveredNotificationsAsync(for: cid, approvalOnly: true)
            } else if actionIdentifier == Self.actionQuickReplyId {
                let trimmedReply = (replyText ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                guard !trimmedReply.isEmpty else {
                    route(.cascade(cascadeId: cid, gatewayId: gatewayId))
                    return
                }
                try await api.sendQuickReplyMessage(
                    cascadeId: cid,
                    text: trimmedReply,
                    model: snap.activeModel,
                    cascadeConfigRaw: snap.cascadeConfigRaw,
                    context: targetCtx
                )
                AppReviewManager.shared.recordBackgroundDelight(.remoteQuickApproval, cascadeId: cid)
                await clearDeliveredNotificationsAsync(for: cid, approvalOnly: false)
            }
        } catch {
            print("[APNs] Quick approval action \(actionIdentifier) failed for \(cid): \(error.localizedDescription)")
            AppReviewManager.shared.recordFriction()
            let isReply = (actionIdentifier == Self.actionReplyQuestionId || actionIdentifier == Self.actionQuickReplyId)
            await postLocalQuickActionNotice(
                cascadeId: cid,
                gatewayId: targetCtx.gatewayId ?? targetCtx.profileId,
                title: isReply ? String(localized: "锁屏回复失败") : String(localized: "锁屏审批失败"),
                body: String(localized: "请打开 App 确认当前操作"),
                categoryIdentifier: isReply ? Self.categoryActionReview : Self.categoryActionHigh
            )
        }
    }

    private func postLocalQuickActionNotice(
        cascadeId: String,
        gatewayId: String? = nil,
        expectedStepIndex: Int? = nil,
        title: String,
        body: String,
        categoryIdentifier: String
    ) async {
        let content = UNMutableNotificationContent()
        content.title = title
        content.body = body
        content.sound = .default
        content.categoryIdentifier = categoryIdentifier
        var comps = URLComponents()
        comps.scheme = "antigravity"
        comps.host = "cascade"
        comps.path = "/\(cascadeId)"
        var queryItems: [URLQueryItem] = [URLQueryItem(name: "action", value: "review")]
        var info: [String: Any] = [
            "cascadeId": cascadeId,
            "category": categoryIdentifier,
        ]
        if let step = expectedStepIndex, step >= 0 {
            queryItems.append(URLQueryItem(name: "step", value: "\(step)"))
            info["stepIndex"] = step
        }
        if let gw = gatewayId, !gw.isEmpty {
            queryItems.append(URLQueryItem(name: "gw", value: gw))
            info["gatewayId"] = gw
        }
        comps.queryItems = queryItems
        if let targetURL = comps.url?.absoluteString {
            info["url"] = targetURL
        }
        content.userInfo = info
        let req = UNNotificationRequest(
            identifier: "mgy.quick.feedback.\(cascadeId)",
            content: content,
            trigger: nil
        )
        try? await UNUserNotificationCenter.current().add(req)
    }
}

extension Notification.Name {
    public static let openNotificationRoute = Notification.Name("multigravity.openNotificationRoute")
    public static let dismissAllPresentedModals = Notification.Name("multigravity.dismissAllPresentedModals")
}

extension PushNotificationManager: UNUserNotificationCenterDelegate {
    nonisolated public func userNotificationCenter(
        _ center: UNUserNotificationCenter,
        willPresent notification: UNNotification,
        withCompletionHandler completionHandler: @escaping (UNNotificationPresentationOptions) -> Void
    ) {
        let content = notification.request.content
        let userInfo = content.userInfo
        let cid = Self.extractCascadeId(from: userInfo)
        let gwId = Self.extractGatewayId(from: userInfo)
        let rawCategory = !content.categoryIdentifier.isEmpty
            ? content.categoryIdentifier
            : ((userInfo["category"] as? String)
                ?? ((userInfo["aps"] as? [AnyHashable: Any])?["category"] as? String)
                ?? "")
        let notifTitle = content.title
        let notifSubtitle = content.subtitle
        let notifBody = content.body
        let notifDate = notification.date

        DispatchQueue.main.async {
            let activeProfile = GatewayProfileStore.shared.activeProfile
            let sameGateway: Bool
            if let gwId, !gwId.isEmpty {
                sameGateway = (activeProfile?.gatewayId == gwId || activeProfile?.id == gwId)
            } else {
                sameGateway = true
            }
            let isViewingSame = NotificationPresentationPolicy.shouldSuppressForegroundBanner(
                isAppActive: UIApplication.shared.applicationState == .active,
                sameGateway: sameGateway,
                cascadeId: cid,
                activeViewingCascadeId: PushNotificationManager.shared.activeViewingCascadeId,
                hasBlockingModalPresented: PushNotificationManager.shared.hasBlockingModalPresented
            )
            if AppSettings.shared.isPaired {
                DuoNotificationStore.shared.ingestRemotePush(
                    title: notifTitle,
                    subtitle: notifSubtitle,
                    body: notifBody,
                    categoryIdentifier: rawCategory,
                    cascadeId: cid,
                    gatewayId: gwId,
                    timestamp: notifDate,
                    isRead: isViewingSame
                )
            }
            if isViewingSame {
                if let cid, let hapticType = Self.foregroundHapticType(for: rawCategory) {
                    PushNotificationManager.shared.triggerForegroundCompletionHapticIfNeeded(
                        cascadeId: cid,
                        type: hapticType
                    )
                }
                completionHandler([])
            } else {
                completionHandler([.banner, .list, .sound])
            }
        }
    }

    nonisolated public func userNotificationCenter(
        _ center: UNUserNotificationCenter,
        didReceive response: UNNotificationResponse,
        withCompletionHandler completionHandler: @escaping () -> Void
    ) {
        let content = response.notification.request.content
        let actionId = response.actionIdentifier
        let gwId = Self.extractGatewayId(from: content.userInfo)
        let expectedStepIndex = Self.extractExpectedStepIndex(from: content.userInfo)
        if (actionId == Self.actionApproveId || actionId == Self.actionDenyId || actionId == Self.actionReplyQuestionId || actionId == Self.actionQuickReplyId || actionId == Self.actionCompactNowId),
           let cid = Self.extractCascadeId(from: content.userInfo) {
            let replyText = (response as? UNTextInputNotificationResponse)?.userText
            DispatchQueue.main.async {
                Task { @MainActor in
                    await PushNotificationManager.shared.handleQuickAction(
                        actionIdentifier: actionId,
                        cascadeId: cid,
                        gatewayId: gwId,
                        expectedStepIndex: expectedStepIndex,
                        replyText: replyText
                    )
                    completionHandler()
                }
            }
            return
        }

        let rawCategory = (!content.categoryIdentifier.isEmpty
            ? content.categoryIdentifier
            : ((content.userInfo["category"] as? String)
                ?? ((content.userInfo["aps"] as? [AnyHashable: Any])?["category"] as? String)
                ?? "")).lowercased()

        let route = Self.extractNotificationRoute(
            from: content.userInfo,
            categoryIdentifier: content.categoryIdentifier
        )
        let tappedCascadeId = Self.extractCascadeId(from: content.userInfo)
        let tappedTitle = content.title
        let tappedSubtitle = content.subtitle
        let tappedBody = content.body
        let tappedDate = response.notification.date

        DispatchQueue.main.async {
            let shouldOpenNotifCenter = DuoNotificationFeedEngine.shouldRoutePushTapToNotificationCenter(
                isPhoneDuoHardware: NavigationPopWorkaround.isPhoneDuoHardware,
                hasVerticalEdge: NavigationPopWorkaround.hasActivePortraitVerticalBarSafeAreaInset(),
                tapBehavior: AppSettings.shared.duoNotificationTapBehavior,
                isQuickAction: false
            )
            if AppSettings.shared.isPaired {
                DuoNotificationStore.shared.ingestRemotePush(
                    title: tappedTitle,
                    subtitle: tappedSubtitle,
                    body: tappedBody,
                    categoryIdentifier: rawCategory,
                    cascadeId: tappedCascadeId,
                    gatewayId: gwId,
                    timestamp: tappedDate,
                    isRead: !shouldOpenNotifCenter
                )
            }
            if shouldOpenNotifCenter {
                PushNotificationManager.shared.route(
                    .notificationCenter(highlightCascadeId: tappedCascadeId, gatewayId: gwId)
                )
                completionHandler()
                return
            }
            if rawCategory == Self.categoryError {
                AppReviewManager.shared.recordFriction()
            } else if rawCategory == Self.categoryComplete,
                      case .cascade(let cid, _) = route {
                AppReviewManager.shared.markOpenedFromCompletionPush(cascadeId: cid)
            }
            if let route {
                PushNotificationManager.shared.route(route)
            }
            completionHandler()
        }
    }
}
