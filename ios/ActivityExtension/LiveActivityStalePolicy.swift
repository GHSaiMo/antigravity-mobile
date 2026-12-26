import Foundation

/// Pure state-degradation policy for Live Activity widgets when ActivityKit transitions
/// a card past `staleDate` (`context.isStale == true`).
///
/// Kept free of WidgetKit/UIKit imports so standalone `swiftc` regression tests can verify
/// every transition without requiring a simulator or UI host.
public nonisolated enum LiveActivityStalePolicy {
    public static func isTerminalStatus(_ status: String) -> Bool {
        switch status.trimmingCharacters(in: .whitespacesAndNewlines).uppercased() {
        case "COMPLETED", "FAILED", "CANCELLED":
            return true
        default:
            return false
        }
    }

    /// True when the system has marked the Live Activity stale while its last known status
    /// was still non-terminal (`RUNNING`, `TASK_RUNNING`, `WAITING_APPROVAL`, etc.).
    /// Terminal cards (`COMPLETED`/`FAILED`/`CANCELLED`) are never downgraded.
    public static func isStaleNonTerminal(isStale: Bool, status: String) -> Bool {
        isStale && !isTerminalStatus(status)
    }

    /// Only allow the ticking `Text(startDate, style: .timer)` while the card is fresh and active.
    /// Once `isStale` is true, freeze the timer so an orphaned card never ticks for up to 12 hours.
    public static func shouldShowLiveTimer(isStale: Bool, isActiveRunningState: Bool) -> Bool {
        !isStale && isActiveRunningState
    }

    /// Hide interactive approval and Stop buttons on stale non-terminal cards so users are not
    /// offered actions for an out-of-sync session snapshot.
    public static func shouldShowInteractiveActions(isStale: Bool, status: String) -> Bool {
        !isStaleNonTerminal(isStale: isStale, status: status)
    }

    /// Replace stale non-terminal action/task lines with the neutral sync prompt so an orphaned
    /// card never keeps showing outdated "Running step N" or "Waiting for approval" wording.
    public static func shouldShowStaleSyncPrompt(isStale: Bool, status: String) -> Bool {
        isStaleNonTerminal(isStale: isStale, status: status)
    }
}

/// Canonical status classification shared by compact Dynamic Island views (standard horizontal
/// and iOS 27 limited-width vertical pills on iPhone Duo / landscape / dual Live Activities)
/// as well as full-state `keylineTint` styling.
public nonisolated enum DynamicIslandCompactStatus: Equatable, Sendable {
    case stale
    case pendingApproval
    case failed
    case cancelled
    case completed
    case runningTasks(count: Int)
    case running(stepCount: Int)

    public static func resolve(
        isStale: Bool,
        status: String,
        hasPendingAction: Bool,
        runningTaskCount: Int,
        stepCount: Int
    ) -> DynamicIslandCompactStatus {
        if LiveActivityStalePolicy.isStaleNonTerminal(isStale: isStale, status: status) {
            return .stale
        }
        let normalized = status.trimmingCharacters(in: .whitespacesAndNewlines).uppercased()
        switch normalized {
        case "FAILED":
            return .failed
        case "CANCELLED":
            return .cancelled
        case "COMPLETED":
            return .completed
        default:
            break
        }
        if hasPendingAction || normalized == "WAITING_APPROVAL" {
            return .pendingApproval
        }
        if runningTaskCount > 0 {
            return .runningTasks(count: runningTaskCount)
        }
        return .running(stepCount: max(1, stepCount))
    }
}
