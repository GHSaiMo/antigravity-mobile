import Foundation
import UserNotifications
import WatchKit

/// Handles standalone Apple Watch APNs token registration (`platform="watchos"`, topic `*.watchkitapp`)
/// and interactive wrist notification actions when operating over Wi-Fi / Cellular without iPhone.
public final class WatchAppDelegate: NSObject, WKApplicationDelegate {
    public func applicationDidFinishLaunching() {
        WatchConnectivityClient.shared.activate()
        WatchPushManager.shared.configure()
    }

    public func handle(_ userActivity: NSUserActivity) {
        Task { @MainActor in
            WatchAppModel.shared.handleUserActivity(userActivity)
        }
    }

    public func didRegisterForRemoteNotifications(withDeviceToken deviceToken: Data) {
        let hex = deviceToken.map { String(format: "%02x", $0) }.joined()
        Task { @MainActor in
            WatchAppModel.shared.updateWatchAPNsToken(hex)
        }
    }

    public func didFailToRegisterForRemoteNotificationsWithError(_ error: Error) {
        // Gracefully ignore in Simulator or when push entitlement is unavailable.
    }

    public func didReceiveRemoteNotification(
        _ userInfo: [AnyHashable: Any],
        fetchCompletionHandler completionHandler: @escaping (WKBackgroundFetchResult) -> Void
    ) {
        let action = (userInfo["action"] as? String) ?? ""
        let rawCascadeId = ((userInfo["cascadeId"] as? String) ?? (userInfo["cascade_id"] as? String) ?? "")
            .trimmingCharacters(in: .whitespacesAndNewlines)
        let cascadeId = WatchDeepLinkParser.isValidCascadeId(rawCascadeId) ? rawCascadeId : ""
        if action == "dismiss_approval", !cascadeId.isEmpty {
            UNUserNotificationCenter.current().getDeliveredNotifications { delivered in
                let toRemove = delivered
                    .filter {
                        let deliveredInfo = $0.request.content.userInfo
                        let cid = (deliveredInfo["cascadeId"] as? String) ?? (deliveredInfo["cascade_id"] as? String) ?? ""
                        return cid == cascadeId
                    }
                    .map(\.request.identifier)
                if !toRemove.isEmpty {
                    UNUserNotificationCenter.current().removeDeliveredNotifications(withIdentifiers: toRemove)
                }
                completionHandler(.newData)
            }
            return
        }
        Task { @MainActor in
            await WatchAppModel.shared.refreshDashboard()
            completionHandler(.newData)
        }
    }
}

@MainActor
public final class WatchPushManager: NSObject {
    public static let shared = WatchPushManager()

    public static let actionApproveId = "MULTIGRAVITY_APPROVE"
    public static let actionDenyId = "MULTIGRAVITY_DENY"
    public static let actionReviewId = "MULTIGRAVITY_REVIEW"
    public static let actionReplyId = "MULTIGRAVITY_QUICK_REPLY"
    public static let actionReplyQuestionId = "MULTIGRAVITY_REPLY_QUESTION"

    private override init() {
        super.init()
    }

    public func configure() {
        let center = UNUserNotificationCenter.current()
        center.delegate = self
        registerCategories(center: center)
        guard WatchAppModel.shared.forcedScreenArg == nil,
              !WatchAppModel.shared.isDemoMode,
              WatchAppModel.shared.activeProfile != nil else {
            return
        }
        Task {
            await requestAuthorizationIfNeeded()
        }
    }

    /// Requests notification authorization only after the user pairs a host (or toggles standalone push),
    /// preventing cold-launch permission prompts from interrupting onboarding or offline Demo Mode.
    public func requestAuthorizationIfNeeded() async {
        guard WatchAppModel.shared.forcedScreenArg == nil, !WatchAppModel.shared.isDemoMode else { return }
        let center = UNUserNotificationCenter.current()
        let settings = await center.notificationSettings()
        if settings.authorizationStatus == .notDetermined {
            _ = try? await center.requestAuthorization(options: [.alert, .sound, .badge])
        }
        WKApplication.shared().registerForRemoteNotifications()
    }

    public func refreshLocalizedCategories() {
        registerCategories(center: UNUserNotificationCenter.current())
    }

    private func registerCategories(center: UNUserNotificationCenter) {
        let approve = UNNotificationAction(identifier: Self.actionApproveId, title: WatchL10n.tr("允许本次"), options: [.authenticationRequired])
        let deny = UNNotificationAction(identifier: Self.actionDenyId, title: WatchL10n.tr("拒绝"), options: [.destructive, .authenticationRequired])
        let review = UNNotificationAction(identifier: Self.actionReviewId, title: WatchL10n.tr("查看详情"), options: [.foreground])
        let reply = UNTextInputNotificationAction(
            identifier: Self.actionReplyId,
            title: WatchL10n.tr("快捷回复"),
            options: [.authenticationRequired],
            textInputButtonTitle: WatchL10n.tr("发送"),
            textInputPlaceholder: WatchL10n.tr("听写或输入回复...")
        )
        let replyQuestion = UNTextInputNotificationAction(
            identifier: Self.actionReplyQuestionId,
            title: WatchL10n.tr("回复"),
            options: [.authenticationRequired],
            textInputButtonTitle: WatchL10n.tr("发送"),
            textInputPlaceholder: WatchL10n.tr("输入回答...")
        )

        center.setNotificationCategories([
            UNNotificationCategory(identifier: "antigravity_action", actions: [approve, deny], intentIdentifiers: []),
            // High-risk intentionally routes into Watch's 2-step confirmation screen (never blind-approves from banner).
            UNNotificationCategory(identifier: "antigravity_action_high", actions: [review, deny], intentIdentifiers: []),
            UNNotificationCategory(identifier: "antigravity_action_review", actions: [review], intentIdentifiers: []),
            UNNotificationCategory(identifier: "antigravity_action_question", actions: [replyQuestion, review], intentIdentifiers: []),
            UNNotificationCategory(identifier: "antigravity_proceed", actions: [approve, review], intentIdentifiers: []),
            UNNotificationCategory(identifier: "antigravity_complete", actions: [reply], intentIdentifiers: []),
        ])
    }
}

extension WatchPushManager: UNUserNotificationCenterDelegate {
    nonisolated public func userNotificationCenter(
        _ center: UNUserNotificationCenter,
        willPresent notification: UNNotification,
        withCompletionHandler completionHandler: @escaping (UNNotificationPresentationOptions) -> Void
    ) {
        completionHandler([.banner, .sound, .list])
    }

    private nonisolated static func parseNonNegativeStepIndex(_ raw: Any?) -> Int? {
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

    nonisolated public func userNotificationCenter(
        _ center: UNUserNotificationCenter,
        didReceive response: UNNotificationResponse,
        withCompletionHandler completionHandler: @escaping () -> Void
    ) {
        let info = response.notification.request.content.userInfo
        let rawCascadeId = ((info["cascadeId"] as? String) ?? (info["cascade_id"] as? String) ?? "")
            .trimmingCharacters(in: .whitespacesAndNewlines)
        let cascadeId = WatchDeepLinkParser.isValidCascadeId(rawCascadeId) ? rawCascadeId : ""
        let expectedStepIndex: Int? = {
            for key in ["expectedStepIndex", "stepIndex", "step_index", "step"] {
                if let parsed = Self.parseNonNegativeStepIndex(info[key]) {
                    return parsed
                }
            }
            return nil
        }()
        let category = response.notification.request.content.categoryIdentifier
        let actionId = response.actionIdentifier
        let replyText = (response as? UNTextInputNotificationResponse)?.userText

        Task { @MainActor in
            if !cascadeId.isEmpty {
                switch actionId {
                case Self.actionApproveId:
                    let ok = await WatchAppModel.shared.submitApproval(
                        cascadeId: cascadeId,
                        allow: true,
                        expectedStepIndex: expectedStepIndex,
                        fromNotificationBanner: true
                    )
                    if !ok {
                        WatchAppModel.shared.routeFromNotification(cascadeId: cascadeId, category: category)
                    }
                case Self.actionDenyId:
                    _ = await WatchAppModel.shared.submitApproval(
                        cascadeId: cascadeId,
                        allow: false,
                        expectedStepIndex: expectedStepIndex,
                        fromNotificationBanner: true
                    )
                case Self.actionReplyQuestionId:
                    if let text = replyText, !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                        let ok = await WatchAppModel.shared.sendQuickReply(
                            cascadeId: cascadeId,
                            text: text,
                            expectedStepIndex: expectedStepIndex,
                            questionOnly: true
                        )
                        if !ok {
                            WatchAppModel.shared.routeFromNotification(cascadeId: cascadeId, category: category)
                        }
                    } else {
                        WatchAppModel.shared.routeFromNotification(cascadeId: cascadeId, category: category)
                    }
                case Self.actionReplyId:
                    if let text = replyText, !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                        _ = await WatchAppModel.shared.sendQuickReply(cascadeId: cascadeId, text: text)
                    } else {
                        WatchAppModel.shared.routeFromNotification(cascadeId: cascadeId, category: category)
                    }
                default:
                    WatchAppModel.shared.routeFromNotification(cascadeId: cascadeId, category: category)
                }
            }
            completionHandler()
        }
    }
}
