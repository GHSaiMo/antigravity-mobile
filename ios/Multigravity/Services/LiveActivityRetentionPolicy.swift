import Foundation

/// Pure completed/failed Live Activity retention, zombie-expiry, and cross-device read-sync
/// policy shared between `ActivityManager` and `ActivityKitBridge`.
///
/// Kept free of UIKit/ActivityKit imports so standalone `swiftc` regression tests can verify
/// every transition without requiring a simulator or UI host.
///
/// NOTE: Avoid `Date.>=` / `Date.<=` comparisons; compare `.timeIntervalSinceReferenceDate` or
/// `timeIntervalSince(_:)` instead to avoid Xcode 27.2 SDK's weak-linked `@backDeployed` stub crash.
public nonisolated enum LiveActivityRetentionPolicy {
    /// Default retention window for COMPLETED and FAILED Live Activities so Dynamic Island
    /// (including iPhone Duo vertical pills) and Lock Screen show the terminal checkmark/error badge.
    public static let completedRetentionSeconds: TimeInterval = 60.0

    /// Extra grace period beyond `completedRetentionSeconds` before treating an active terminal
    /// card as an orphaned zombie (mirrors gateway `stale_date = now + retention + 15s`).
    public static let terminalZombieGraceSeconds: TimeInterval = 15.0

    /// User-initiated cancellations are dismissed immediately and never retained.
    public static let cancelledZombieMaxAgeSeconds: TimeInterval = 15.0

    /// Clock-skew & whole-second truncation tolerance when comparing `lastUserViewDate` against
    /// completion time (matches Desktop / gateway same-second read semantics).
    public static let readSyncClockSkewToleranceSeconds: TimeInterval = 2.0

    public static func shouldRetainTerminalStatus(_ status: String) -> Bool {
        switch status.trimmingCharacters(in: .whitespacesAndNewlines).uppercased() {
        case "COMPLETED", "FAILED":
            return true
        default:
            return false
        }
    }

    public static func terminalZombieMaxAge(for status: String) -> TimeInterval {
        if shouldRetainTerminalStatus(status) {
            return completedRetentionSeconds + terminalZombieGraceSeconds
        }
        return cancelledZombieMaxAgeSeconds
    }

    public static func isExpiredTerminalZombie(
        status: String,
        lastUpdated: Date,
        now: Date = Date()
    ) -> Bool {
        let normalized = status.trimmingCharacters(in: .whitespacesAndNewlines).uppercased()
        guard normalized == "COMPLETED" || normalized == "FAILED" || normalized == "CANCELLED" else {
            return false
        }
        return now.timeIntervalSince(lastUpdated) > terminalZombieMaxAge(for: normalized)
    }

    /// Returns the remaining retention duration (in seconds) for a retained terminal activity,
    /// or `0` once expired.
    public static func remainingRetentionSeconds(
        completedAt: Date,
        now: Date = Date(),
        retentionSeconds: TimeInterval = completedRetentionSeconds
    ) -> TimeInterval {
        let elapsed = max(0, now.timeIntervalSince(completedAt))
        return max(0, retentionSeconds - elapsed)
    }

    /// Returns true if a read timestamp (`lastUserViewDate`) occurred at or after `referenceDate`
    /// (allowing for whole-second truncation / slight clock skew).
    public static func isReadAtOrAfter(
        lastUserViewDate: Date?,
        referenceDate: Date
    ) -> Bool {
        guard let viewDate = lastUserViewDate else { return false }
        return viewDate.timeIntervalSinceReferenceDate >= referenceDate.timeIntervalSinceReferenceDate - readSyncClockSkewToleranceSeconds
    }

    /// Evaluates whether a retained completed/failed conversation should be dismissed immediately
    /// based on foreground view state, canonical unread flag, and server `lastUserViewDate`.
    public static func shouldDismissRetainedForReadSync(
        isError: Bool,
        isUnread: Bool,
        lastUserViewDate: Date?,
        retainedAt: Date,
        isViewedInForeground: Bool
    ) -> Bool {
        if isViewedInForeground {
            return true
        }
        if !isError && !isUnread {
            return true
        }
        return isReadAtOrAfter(lastUserViewDate: lastUserViewDate, referenceDate: retainedAt)
    }
}
