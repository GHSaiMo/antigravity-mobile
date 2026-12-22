import Foundation

/// Pure foreground banner suppression policy for `UNUserNotificationCenterDelegate.userNotificationCenter(_:willPresent:)`.
/// Suppresses a duplicate push banner only when the app is actively on screen (`.active`),
/// viewing the exact same `(gateway, cascadeId)` with no blocking modal covering the chat.
/// Never suppresses notifications during `.inactive` / `.background` transitions (e.g. lock screen,
/// Notification Center pull-down, app switcher, or suspension handoff).
public enum NotificationPresentationPolicy {
    public static func shouldSuppressForegroundBanner(
        isAppActive: Bool,
        sameGateway: Bool,
        cascadeId: String?,
        activeViewingCascadeId: String?,
        hasBlockingModalPresented: Bool
    ) -> Bool {
        guard isAppActive,
              sameGateway,
              let cid = cascadeId?.trimmingCharacters(in: .whitespacesAndNewlines),
              !cid.isEmpty,
              let viewing = activeViewingCascadeId?.trimmingCharacters(in: .whitespacesAndNewlines),
              cid == viewing,
              !hasBlockingModalPresented else {
            return false
        }
        return true
    }
}
