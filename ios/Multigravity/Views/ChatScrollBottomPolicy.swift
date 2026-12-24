import CoreGraphics

/// Pure scroll bottom-proximity and window-expansion bottom-snap policy for `ChatView`.
/// Extracted into a UIKit/SwiftUI-free module so threshold invariants and snap-guard
/// state transitions can be verified directly via standalone `swiftc` tests.
nonisolated enum ChatScrollBottomPolicy {
    /// Unified distance-from-bottom threshold (pt) for treating the viewport as "at bottom":
    /// - Visual at-bottom state (`isNearBottom` / hiding the jump stepper)
    /// - Bookmark clearing and ghost-bookmark suppression (`captureLiveBookmarkIfNeeded` / `peekLiveBookmark`)
    /// - Re-entering `.followingBottom` when scrolling downward back to the tail
    ///
    /// Keeping all three aligned eliminates both the 49–64pt ghost-bookmark blind spot
    /// (button hidden yet bookmark saved) and the 25–48pt zombie browsing zone.
    static let atBottomThreshold: CGFloat = 64

    /// Hysteresis threshold (pt) to reveal the floating stepper after moving away from bottom.
    /// Strictly greater than `atBottomThreshold` so jitter around 64pt never flickers the stepper.
    static let stepperWakeThreshold: CGFloat = 68

    /// Distance threshold (pt) on user follow-interrupt before immediately revealing the stepper.
    static let interruptRevealThreshold: CGFloat = 72

    /// Lower bound (pt) for rubber-band bottom overscroll during live metrics evaluation.
    static let bottomOverscrollFloor: CGFloat = -32

    /// Flush-bottom tolerance (pt): if a user settles within 2pt of `maxY` after a manual scroll
    /// (for instance, after a bottom rubber-band bounce cleared `wasScrollingDownward`),
    /// treat the viewport as flush at the bottom and restore `.followingBottom`.
    static let flushBottomThreshold: CGFloat = 2

    /// Tighter threshold (pt) for promoting a brand-new unread Agent reply directly to
    /// `.followingBottom` when aligning to its top already leaves the tail flush at the bottom.
    static let unreadShortReplyBottomThreshold: CGFloat = 24

    /// Duration (s) to keep the synchronous bottom-snap guard armed across multi-pass
    /// bootstrap-to-full window expansion (Markdown, code blocks, collapsible cards, images,
    /// and iOS 26 `HostingScrollView.updateContext` offset commits).
    static let expansionSnapWindowDuration: Double = 0.75

    /// Shorter duration (s) to keep the synchronous bottom-snap guard armed for direct
    /// `.bottom` entry commits (e.g., cold network load when bootstrap already expanded).
    static let entryBottomSnapWindowDuration: Double = 0.45

    /// Retry interval (s) and upper bound when `expandInitialMessageWindowIfNeeded` defers
    /// because the scroll view reports transient tracking/motion (`isScrollingNow`).
    static let expansionBusyRetryDelay: Double = 0.12
    static let maxExpansionBusyRetries: Int = 12

    /// Returns `true` when the viewport is considered visually and logically at the bottom.
    static func isAtBottom(
        distanceFromBottom: CGFloat,
        includesTail: Bool,
        isContentFitting: Bool
    ) -> Bool {
        if isContentFitting { return true }
        return includesTail && distanceFromBottom <= atBottomThreshold
    }

    /// Returns `true` when live scroll metrics lie inside the bottom refollow zone
    /// (allowing normal rubber-band bottom bounce down to `bottomOverscrollFloor`
    /// while excluding extreme negative overshoot from content shrinkage).
    static func isWithinRefollowZone(
        distanceFromBottom: CGFloat,
        includesTail: Bool,
        isContentFitting: Bool
    ) -> Bool {
        if isContentFitting { return true }
        return includesTail
            && distanceFromBottom >= bottomOverscrollFloor
            && distanceFromBottom <= atBottomThreshold
    }

    /// Returns `true` when settling at `distanceFromBottom` should restore `.followingBottom`
    /// and clear any saved reading bookmark.
    ///
    /// Preserves intentional upward micro-scrolling near the bottom (e.g. pausing an active stream
    /// 30pt above the tail with `wasScrollingDownward == false`), while restoring `.followingBottom`
    /// whenever the user scrolls downward back into `<= atBottomThreshold` or rests flush at `<= 2pt`.
    static func shouldRestoreFollowingBottom(
        distanceFromBottom: CGFloat,
        includesTail: Bool,
        isContentFitting: Bool,
        hasUserManuallyScrolledThisVisit: Bool,
        wasScrollingDownward: Bool,
        isAnchoringTarget: Bool
    ) -> Bool {
        guard !isAnchoringTarget else { return false }
        if isContentFitting { return true }
        guard includesTail, hasUserManuallyScrolledThisVisit else { return false }
        guard isWithinRefollowZone(
            distanceFromBottom: distanceFromBottom,
            includesTail: includesTail,
            isContentFitting: false
        ) else {
            return false
        }
        return wasScrollingDownward || distanceFromBottom <= flushBottomThreshold
    }

    /// Returns `true` when a user-browsing viewport is far enough from the bottom
    /// to record or preserve a reading bookmark. Always the strict complement of `isAtBottom`.
    static func shouldPreserveBookmark(
        distanceFromBottom: CGFloat,
        includesTail: Bool,
        isContentFitting: Bool
    ) -> Bool {
        !isAtBottom(
            distanceFromBottom: distanceFromBottom,
            includesTail: includesTail,
            isContentFitting: isContentFitting
        )
    }

    /// Returns `true` when deferred window expansion should schedule a bounded short retry
    /// instead of dropping the expansion task permanently.
    static func shouldRetryWindowExpansion(
        isScrollingNow: Bool,
        busyRetryCount: Int
    ) -> Bool {
        isScrollingNow && busyRetryCount >= 0 && busyRetryCount < maxExpansionBusyRetries
    }
}

/// Time-bounded, monotonic synchronous bottom-snap guard for bootstrap window expansion and
/// initial `.bottom` entry commits.
///
/// Unlike a one-shot latch that disarms on the first `contentSize` increase (Issue #221),
/// this guard stays armed across multi-pass layout convergence and iOS 26 `HostingScrollView`
/// `contentOffset` overwrites until either its deadline elapses or the user touches the screen.
nonisolated struct ChatBottomSnapGuard: Equatable, Sendable {
    private(set) var deadline: Double = 0

    /// Monotonically extends the active snap window so a shorter follow-up call
    /// (e.g. post-sync alignment) never truncates an active window-expansion guard.
    mutating func arm(now: Double, duration: Double = ChatScrollBottomPolicy.expansionSnapWindowDuration) {
        let candidate = now + max(0, duration)
        if candidate > deadline {
            deadline = candidate
        }
    }

    func isArmed(now: Double) -> Bool {
        deadline > 0 && now <= deadline
    }

    /// Disarms immediately on user touch, manual mode switch, entry completion, or unmount.
    mutating func clear() {
        deadline = 0
    }
}
