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

    /// Covers a normal push transition. Offline entries fall back to cache at this point.
    static let staleEntryRevealGraceDuration: Double = 0.45

    /// A slow initial request may still be fetching the unread reply over a relay.
    /// Bound the wait to the existing initial-sync settle window, even if the request stalls.
    static let initialSyncSettleDuration: Double = 1.8

    /// Short safety cap (s) while waiting for Frame-0 unread/bookmark anchor measurement on a fresh cache.
    static let anchorEntryRevealGraceDuration: Double = 0.12

    enum EntryWait: Equatable {
        case snapshot
        case anchor

        var timeout: Double {
            self == .snapshot ? staleEntryRevealGraceDuration : anchorEntryRevealGraceDuration
        }

        func shouldWaitForUnreadSync(isUnread: Bool, isSyncing: Bool, isConnected: Bool) -> Bool {
            self == .snapshot && isUnread && isSyncing && isConnected
        }
    }

    /// Derive this during render. A disk restore or WS snapshot can arrive before
    /// the ScrollView exists, so an onChange handler cannot protect its first frame.
    static func entryWait(
        hasRevealed: Bool,
        hasMessages: Bool,
        cacheIsStale: Bool,
        needsAnchor: Bool
    ) -> EntryWait? {
        guard !hasRevealed, hasMessages else { return nil }
        if cacheIsStale { return .snapshot }
        return needsAnchor ? .anchor : nil
    }

    /// HTTP and WS race on entry. An older snapshot can populate the offline
    /// fallback but cannot identify the start of a reply it doesn't contain.
    static func isBehindUnreadEntry(
        isUnread: Bool, expectedSteps: Int, incomingSteps: Int?, isReset: Bool
    ) -> Bool {
        guard isUnread, !isReset, let incomingSteps, incomingSteps > 0 else { return false }
        return incomingSteps < expectedSteps
    }

    /// Grace delay (s) before visually dimming cached messages to 0.62 opacity while live sync is
    /// in flight, preventing abrupt 1.0 -> 0.62 -> 1.0 flashes on fast LAN/Wi-Fi re-entries.
    static let cachedSyncDimDelay: Double = 0.28

    /// Anti-storm floor (s) for background active-task prefetch when the list summary proves local
    /// cache is already stale (stepCount grew or conversation just transitioned from running to idle).
    static let urgentPrefetchCooldown: Double = 0.6

    /// Returns `true` when the conversation list metadata proves a locally cached session snapshot
    /// is already behind the server (newer stepCount or just finished running).
    static func isCachedSnapshotKnownStale(
        expectedStepCount: Int,
        cachedStepCount: Int,
        expectedIsRunning: Bool,
        cachedIsRunning: Bool
    ) -> Bool {
        if expectedStepCount > 0 && cachedStepCount > 0 && expectedStepCount > cachedStepCount {
            return true
        }
        if !expectedIsRunning && cachedIsRunning {
            return true
        }
        return false
    }

    /// Computes the effective cooldown for background active-task prefetch: bypasses the multi-second
    /// idle/running cooldown down to `urgentPrefetchCooldown` whenever local cache is known stale.
    static func effectivePrefetchCooldown(
        isWorking: Bool,
        baseRunningCooldown: Double,
        baseIdleCooldown: Double,
        isCacheKnownStale: Bool
    ) -> Double {
        if isCacheKnownStale {
            return urgentPrefetchCooldown
        }
        return isWorking ? baseRunningCooldown : baseIdleCooldown
    }

    /// Guards post-sync bottom-snap re-arming so an unread entry whose fresh snapshot delivers a
    /// NEW unread Agent reply never snaps to the bottom before jumping back up to the reply start.
    static func shouldRearmBottomSnapOnSyncEnd(
        hasBookmark: Bool,
        isUnreadEntry: Bool,
        targetIsBottom: Bool,
        targetUnreadAgentId: String?,
        lastAppliedEntryAnchorId: String?,
        isAutoFollowing: Bool
    ) -> Bool {
        guard !hasBookmark else { return false }
        if targetIsBottom { return true }
        if isUnreadEntry,
           let targetUnreadAgentId,
           !targetUnreadAgentId.isEmpty,
           targetUnreadAgentId == lastAppliedEntryAnchorId,
           isAutoFollowing {
            return true
        }
        return false
    }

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

    /// Grace window (s) after a `contentSize` / `bounds` / `adjustedContentInset` mutation
    /// during which an offset clamp to `maxY` or downward offset adjustment is attributed to
    /// geometry reflow rather than an external scroll.
    static let externalScrollGeometryGraceDuration: Double = 0.05

    /// Idle debounce (s) after the last `contentOffset` tick of an external (non-pan) scroll
    /// such as UIKit's status-bar scroll-to-top before settling HUD/window state.
    static let externalScrollIdleSettleDelay: Double = 0.14

    /// Grace window (s) after an explicit programmatic jump (e.g. turn navigator) during which
    /// layout convergence keeps aligning to the requested target before switching to reflow-only mode.
    static let explicitJumpAlignmentGraceDuration: Double = 0.35

    /// Returns `true` when deferred window expansion should schedule a bounded short retry
    /// instead of dropping the expansion task permanently.
    static func shouldRetryWindowExpansion(
        isScrollingNow: Bool,
        busyRetryCount: Int
    ) -> Bool {
        isScrollingNow && busyRetryCount >= 0 && busyRetryCount < maxExpansionBusyRetries
    }

    /// Classifies a non-dragging, non-programmatic `UIScrollView.contentOffset.y` change so
    /// UIKit's native status-bar scroll-to-top (which bypasses `panGestureRecognizer` and on
    /// iOS 18+/26+/27+ can animate without holding SwiftUI's `onScrollPhaseChange` in `.animating`)
    /// immediately relinquishes stale reading anchors and exits auto-follow on frame 1.
    static func evaluateExternalOffsetChange(
        oldOffsetY: CGFloat,
        newOffsetY: CGFloat,
        minOffsetY: CGFloat,
        maxOffsetY: CGFloat,
        oldContentHeight: CGFloat,
        newContentHeight: CGFloat,
        oldBoundsHeight: CGFloat,
        newBoundsHeight: CGFloat,
        oldTopInset: CGFloat,
        newTopInset: CGFloat,
        oldBottomInset: CGFloat,
        newBottomInset: CGFloat,
        isSettled: Bool,
        isAlreadyExternalScrolling: Bool,
        isAnimatingFollow: Bool,
        isAnimatedProgrammaticScrolling: Bool,
        secondsSinceLastGeometryChange: Double
    ) -> ChatExternalOffsetChangeDecision {
        guard isSettled,
              !isAnimatedProgrammaticScrolling,
              oldBoundsHeight > 1,
              newBoundsHeight > 1,
              oldContentHeight > 0,
              newContentHeight > 0 else {
            return .ignore
        }

        let delta = newOffsetY - oldOffsetY
        if isAlreadyExternalScrolling {
            guard abs(delta) > 0.01 else { return .ignore }
            if delta < -0.5 { return .externalScrollUp }
            if delta > 0.5 { return .externalScrollDown }
            return .continueExternalScroll
        }

        guard maxOffsetY > minOffsetY + 1 else { return .ignore }

        let boundsStable = abs(newBoundsHeight - oldBoundsHeight) < 0.5
        let insetsStable = abs(newTopInset - oldTopInset) < 0.5
            && abs(newBottomInset - oldBottomInset) < 0.5
        guard boundsStable && insetsStable else { return .ignore }

        if delta < -0.5 {
            // Bottom overscroll bounce-back returning toward maxOffsetY is not a scroll-to-top.
            if oldOffsetY > maxOffsetY + 0.5 && newOffsetY >= maxOffsetY - 2.0 {
                return .ignore
            }
            if isAnimatingFollow && delta > -4.0 {
                return .ignore
            }
            let contentShrank = newContentHeight < oldContentHeight - 0.5
            let clampedAtMaxY = abs(newOffsetY - maxOffsetY) <= 2.0
            if clampedAtMaxY && (contentShrank || secondsSinceLastGeometryChange < externalScrollGeometryGraceDuration) {
                return .ignore
            }
            return .externalScrollUp
        }

        if delta > 0.5 {
            // Top overscroll bounce-back (e.g. pull-to-refresh release) returning toward minOffsetY
            // is not an external downward scroll.
            if oldOffsetY < minOffsetY - 0.5 && newOffsetY <= minOffsetY + 2.0 {
                return .ignore
            }
            guard !isAnimatingFollow else { return .ignore }
            let contentStable = abs(newContentHeight - oldContentHeight) < 0.5
            guard contentStable && secondsSinceLastGeometryChange >= externalScrollGeometryGraceDuration else {
                return .ignore
            }
            return .externalScrollDown
        }

        return .ignore
    }

    /// Determines whether `alignReadingPosition` should apply `clampedDesiredY` to compensate
    /// layout reflow above the reader, do nothing, or relinquish a stale reading anchor when
    /// `currentOffsetY` moved away externally while the anchor row itself did not move.
    static func evaluateReadingAlignment(
        currentOffsetY: CGFloat,
        clampedDesiredY: CGFloat,
        lastAlignedTargetOffsetY: CGFloat?,
        needsInitialAlignment: Bool,
        isEntryAnchoring: Bool,
        hasPendingRefillCompensation: Bool,
        isWithinExplicitJumpGrace: Bool
    ) -> ChatReadingAlignmentAction {
        if needsInitialAlignment || isEntryAnchoring || hasPendingRefillCompensation || isWithinExplicitJumpGrace {
            return abs(currentOffsetY - clampedDesiredY) < 0.5 ? .alreadyAligned : .align
        }

        if abs(currentOffsetY - clampedDesiredY) < 0.5 {
            return .alreadyAligned
        }

        guard let baseline = lastAlignedTargetOffsetY else {
            return abs(currentOffsetY - clampedDesiredY) >= 4.0 ? .relinquishStaleAnchor : .alreadyAligned
        }

        let reflowDelta = clampedDesiredY - baseline
        let scrollDelta = currentOffsetY - baseline

        if abs(reflowDelta) >= 0.5 {
            if abs(scrollDelta) <= 24 {
                return .align
            }
            let sameDirection = (scrollDelta > 0 && reflowDelta > 0) || (scrollDelta < 0 && reflowDelta < 0)
            if sameDirection && abs(scrollDelta) <= abs(reflowDelta) + 24 {
                return .align
            }
            return .relinquishStaleAnchor
        }

        if abs(currentOffsetY - clampedDesiredY) >= 4.0 {
            return .relinquishStaleAnchor
        }
        return .alreadyAligned
    }
}

/// Classification of a non-dragging, non-programmatic `UIScrollView.contentOffset.y` change
/// (e.g. iOS status-bar scroll-to-top, hardware keyboard PageUp/Home, trackpad, or VoiceOver scroll).
nonisolated enum ChatExternalOffsetChangeDecision: Equatable, Sendable {
    case ignore
    case externalScrollUp
    case externalScrollDown
    case continueExternalScroll
}

/// Decision for `ChatScrollBottomPinner.Coordinator.alignReadingPosition`.
nonisolated enum ChatReadingAlignmentAction: Equatable, Sendable {
    case align
    case alreadyAligned
    case relinquishStaleAnchor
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

/// Outcome of requesting a synchronous `UIScrollView.contentOffset` write from a layout or KVO pass.
nonisolated enum ChatSyncOffsetWriteDecision: Equatable, Sendable {
    /// Allowed to apply `contentOffset` synchronously in the current layout/KVO pass.
    case allow
    /// Circuit breaker just tripped on this attempt; caller must abort the synchronous write,
    /// disarm synchronous snaps, and fall back to a single deferred async RunLoop turn.
    case tripped(reason: String, writesInBurst: Int, sameTargetReplays: Int)
    /// Breaker is currently in cooldown; caller must suppress synchronous writes until cooldown expires.
    case suppressedInCooldown
}

/// Re-entrancy and layout-fight circuit breaker for synchronous `UIScrollView.contentOffset` writes
/// triggered from `layoutSubviews`, `Layout.placeSubviews`, `contentOffset` KVO, or `contentSize` KVO.
///
/// Prevents infinite `CA::Layer::layout_if_needed` 100%-CPU spins (iOS Watchdog `0x8BADF00D`) when
/// SwiftUI's `HostingScrollView` repeatedly reverts `contentOffset` within the same layout transaction,
/// while preserving legitimate multi-pass bootstrap expansions (`1800 -> 11500 -> 13200 -> 13450pt`)
/// and single-shot `HostingScrollView.updateContext` offset resets (Issues #218 / #221).
nonisolated struct ChatSyncOffsetCircuitBreaker: Equatable, Sendable {
    static let defaultBurstWindow: Double = 0.032
    static let defaultMaxWritesPerBurst: Int = 6
    static let defaultMaxSameTargetReplays: Int = 2
    static let defaultCooldownDuration: Double = 0.25
    static let targetMatchTolerance: CGFloat = 1.0
    static let revertDeltaThreshold: CGFloat = 0.5

    let burstWindow: Double
    let maxWritesPerBurst: Int
    let maxSameTargetReplays: Int
    let cooldownDuration: Double

    private(set) var burstStartTime: Double = 0
    private(set) var writesInBurst: Int = 0
    private(set) var sameTargetReplays: Int = 0
    private(set) var lastWrittenTargetY: CGFloat? = nil
    private(set) var cooldownUntil: Double = 0

    init(
        burstWindow: Double = defaultBurstWindow,
        maxWritesPerBurst: Int = defaultMaxWritesPerBurst,
        maxSameTargetReplays: Int = defaultMaxSameTargetReplays,
        cooldownDuration: Double = defaultCooldownDuration
    ) {
        self.burstWindow = burstWindow
        self.maxWritesPerBurst = max(1, maxWritesPerBurst)
        self.maxSameTargetReplays = max(1, maxSameTargetReplays)
        self.cooldownDuration = max(0, cooldownDuration)
    }

    func isInCooldown(now: Double) -> Bool {
        cooldownUntil > 0 && now < cooldownUntil
    }

    /// Evaluates whether a synchronous `contentOffset.y = targetY` write from `currentOffsetY`
    /// may execute inside the active layout/KVO pass.
    mutating func evaluateSyncWrite(
        now: Double,
        currentOffsetY: CGFloat,
        targetY: CGFloat
    ) -> ChatSyncOffsetWriteDecision {
        if isInCooldown(now: now) {
            return .suppressedInCooldown
        }

        if burstStartTime <= 0 || (now - burstStartTime) > burstWindow {
            burstStartTime = now
            writesInBurst = 0
            sameTargetReplays = 0
            lastWrittenTargetY = nil
        }

        let isSameTargetRevert: Bool
        if let prevTarget = lastWrittenTargetY,
           abs(targetY - prevTarget) <= Self.targetMatchTolerance,
           abs(currentOffsetY - prevTarget) >= Self.revertDeltaThreshold {
            isSameTargetRevert = true
        } else {
            isSameTargetRevert = false
        }

        if isSameTargetRevert {
            sameTargetReplays += 1
        } else {
            sameTargetReplays = 0
        }

        writesInBurst += 1

        if sameTargetReplays >= maxSameTargetReplays {
            cooldownUntil = now + cooldownDuration
            return .tripped(
                reason: "same_target_revert",
                writesInBurst: writesInBurst,
                sameTargetReplays: sameTargetReplays
            )
        }

        if writesInBurst > maxWritesPerBurst {
            cooldownUntil = now + cooldownDuration
            return .tripped(
                reason: "burst_limit",
                writesInBurst: writesInBurst,
                sameTargetReplays: sameTargetReplays
            )
        }

        lastWrittenTargetY = targetY
        return .allow
    }

    mutating func reset() {
        burstStartTime = 0
        writesInBurst = 0
        sameTargetReplays = 0
        lastWrittenTargetY = nil
        cooldownUntil = 0
    }
}
