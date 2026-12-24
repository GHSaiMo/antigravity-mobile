import Foundation

/// Pure mirror of `UNAuthorizationStatus` so permission sync policy stays decoupled from UIKit /
/// UserNotifications and can be unit-tested via standalone `swiftc`.
public enum SystemNotificationAuthorization: Equatable, Sendable {
    case notDetermined
    case denied
    case authorized
    case provisional
    case ephemeral
}

/// Pure permission synchronization policy combining user-persisted AppSettings toggles with iOS
/// system authorization states for APNs Notifications and ActivityKit Live Activities.
///
/// Cold-start safety: `.notDetermined` (notifications) and `nil` (Live Activities before initial
/// off-MainActor ActivityKit hydration completes) are treated as non-denied so we never falsely
/// report `false` to the gateway before iOS system state is resolved.
public enum PushPermissionSyncPolicy {
    public static func effectiveNotificationsEnabled(
        userPreference: Bool,
        systemStatus: SystemNotificationAuthorization
    ) -> Bool {
        userPreference && (systemStatus != .denied)
    }

    public static func effectiveLiveActivitiesEnabled(
        userPreference: Bool,
        systemEnabled: Bool?
    ) -> Bool {
        userPreference && (systemEnabled != false)
    }

    public static func shouldSyncOnNotificationStatusChange(
        previous: SystemNotificationAuthorization,
        current: SystemNotificationAuthorization,
        userPreference: Bool
    ) -> Bool {
        effectiveNotificationsEnabled(userPreference: userPreference, systemStatus: previous)
            != effectiveNotificationsEnabled(userPreference: userPreference, systemStatus: current)
    }

    public static func shouldSyncOnLiveActivityAuthChange(
        previous: Bool?,
        current: Bool,
        userPreference: Bool
    ) -> Bool {
        effectiveLiveActivitiesEnabled(userPreference: userPreference, systemEnabled: previous)
            != effectiveLiveActivitiesEnabled(userPreference: userPreference, systemEnabled: current)
    }

    public static func shouldShowLiveActivitySystemSettingsPrompt(
        isDemoMode: Bool,
        systemEnabled: Bool?
    ) -> Bool {
        !isDemoMode && systemEnabled == false
    }

    public static func shouldInvalidateTokenSignaturesAfterPreferencesSync(
        previousPreferencesSignature: String?,
        newPreferencesSignature: String
    ) -> Bool {
        previousPreferencesSignature != newPreferencesSignature
    }
}
