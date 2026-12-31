// Run with:
// swiftc -parse-as-library ios/Multigravity/Views/ChatScrollBottomPolicy.swift ios/Tests/ChatScrollBottomPolicyTests.swift -o /tmp/chat-scroll-bottom-policy-tests && /tmp/chat-scroll-bottom-policy-tests && rm -f /tmp/chat-scroll-bottom-policy-tests

import CoreGraphics
import Foundation

private func assertTrue(_ cond: Bool, _ message: String, line: UInt = #line) {
    if !cond {
        fputs("FAIL (line \(line)): \(message)\n", stderr)
        exit(1)
    }
}

private func assertEqual(_ actual: Double, _ expected: Double, accuracy: Double = 1e-6, _ message: String, line: UInt = #line) {
    if abs(actual - expected) > accuracy {
        fputs("FAIL (line \(line)): \(message)\n  actual:   \(actual)\n  expected: \(expected)\n", stderr)
        exit(1)
    }
}

@main
enum ChatScrollBottomPolicyTests {
    static func main() {
        testNoGhostBookmarkDeadZoneOrZombieZone()
        testFormer25To64ptRegressionBands()
        testUpwardMicroScrollNearBottomDoesNotFightStreamingPause()
        testFlushBottomRecoversEvenIfBounceClearedDownwardFlag()
        testTailNotIncludedNeverTreatedAsAtBottom()
        testContentFittingAlwaysAtBottomAndClearsBookmark()
        testExpansionSnapGuardSurvivesMultiPassGrowthAndIsMonotonic()
        testWindowExpansionRetryIsBounded()
        testCircuitBreakerAllowsMonotonicExpansionAndSingleHostingRevert()
        testCircuitBreakerTripsOnRepeatedSameTargetTugOfWarAndRecoversAfterCooldown()
        testCircuitBreakerTripsOnAlternatingTargetOscillation()
        testCircuitBreakerResetsWindowAcrossFramesAndExplicitReset()
        testKnownStaleSnapshotAndPrefetchCooldownPolicy()
        testColdUnreadEntryDoesNotExposeOldRows()
        testUnreadEntrySyncOrderingAndFallback()
        testPostSyncBottomSnapRearmGuardForNewUnreadReply()
        testStatusBarScrollToTopDetectedFromFrameOneAndThroughTail()
        testExternalScrollFiltersGeometryClampsAndOverscrollBounces()
        testReadingAlignmentCompensatesReflowButRelinquishesOnExternalScroll()
        print("ChatScrollBottomPolicyTests passed")
    }

    static func testNoGhostBookmarkDeadZoneOrZombieZone() {
        // Hysteresis invariant: wake threshold strictly exceeds visual/logical bottom threshold.
        assertTrue(
            ChatScrollBottomPolicy.stepperWakeThreshold > ChatScrollBottomPolicy.atBottomThreshold,
            "stepperWakeThreshold must exceed atBottomThreshold for flicker-free hysteresis"
        )
        assertTrue(
            ChatScrollBottomPolicy.interruptRevealThreshold >= ChatScrollBottomPolicy.stepperWakeThreshold,
            "interruptRevealThreshold must be >= stepperWakeThreshold"
        )

        // Zero dead-zone / zero zombie-zone invariant across [0, 200]pt when tail is mounted:
        // Whenever the UI hides the back-to-bottom button (`isAtBottom == true`),
        // 1) bookmark capture MUST NOT preserve/save a bookmark (`shouldPreserveBookmark == false`), and
        // 2) scrolling downward into this zone MUST restore `.followingBottom`.
        for dist in stride(from: 0.0 as CGFloat, through: 200.0, by: 1.0) {
            let atBottom = ChatScrollBottomPolicy.isAtBottom(
                distanceFromBottom: dist,
                includesTail: true,
                isContentFitting: false
            )
            let preserveBookmark = ChatScrollBottomPolicy.shouldPreserveBookmark(
                distanceFromBottom: dist,
                includesTail: true,
                isContentFitting: false
            )
            let restoreOnScrollDown = ChatScrollBottomPolicy.shouldRestoreFollowingBottom(
                distanceFromBottom: dist,
                includesTail: true,
                isContentFitting: false,
                hasUserManuallyScrolledThisVisit: true,
                wasScrollingDownward: true,
                isAnchoringTarget: false
            )
            assertTrue(atBottom == !preserveBookmark, "atBottom and shouldPreserveBookmark must be exact complements at dist=\(dist)")
            assertTrue(atBottom == restoreOnScrollDown, "downward refollow must match visual atBottom at dist=\(dist)")
        }
    }

    static func testFormer25To64ptRegressionBands() {
        // Issue #221 root cause #2:
        // Previously 25..48pt failed to restore `.followingBottom` (<=24pt) and
        // 49..64pt hid the back-to-bottom button (<=64pt) yet saved a ghost bookmark (>48pt).
        for dist: CGFloat in [25, 32, 48, 49, 56, 64] {
            assertTrue(
                ChatScrollBottomPolicy.isAtBottom(distanceFromBottom: dist, includesTail: true, isContentFitting: false),
                "dist=\(dist) must be at bottom"
            )
            assertTrue(
                !ChatScrollBottomPolicy.shouldPreserveBookmark(distanceFromBottom: dist, includesTail: true, isContentFitting: false),
                "dist=\(dist) must never save a ghost bookmark"
            )
            assertTrue(
                ChatScrollBottomPolicy.shouldRestoreFollowingBottom(
                    distanceFromBottom: dist,
                    includesTail: true,
                    isContentFitting: false,
                    hasUserManuallyScrolledThisVisit: true,
                    wasScrollingDownward: true,
                    isAnchoringTarget: false
                ),
                "dist=\(dist) scrolling downward must restore followingBottom"
            )
        }

        // Just beyond threshold (65pt+): clearly browsing history and eligible for bookmarking.
        for dist: CGFloat in [65, 68, 72, 180] {
            assertTrue(
                !ChatScrollBottomPolicy.isAtBottom(distanceFromBottom: dist, includesTail: true, isContentFitting: false),
                "dist=\(dist) must not be at bottom"
            )
            assertTrue(
                ChatScrollBottomPolicy.shouldPreserveBookmark(distanceFromBottom: dist, includesTail: true, isContentFitting: false),
                "dist=\(dist) must preserve reading bookmark"
            )
            assertTrue(
                !ChatScrollBottomPolicy.shouldRestoreFollowingBottom(
                    distanceFromBottom: dist,
                    includesTail: true,
                    isContentFitting: false,
                    hasUserManuallyScrolledThisVisit: true,
                    wasScrollingDownward: true,
                    isAnchoringTarget: false
                ),
                "dist=\(dist) must not restore followingBottom"
            )
        }
    }

    static func testUpwardMicroScrollNearBottomDoesNotFightStreamingPause() {
        // User nudges upward by 20–50pt while an Agent streams (`wasScrollingDownward == false`):
        // should remain in `.userBrowsing` during the visit rather than snapping back to bottom,
        // while leaving the chat in this zone still does not save a ghost bookmark.
        for dist: CGFloat in [10, 24, 40, 60] {
            assertTrue(
                !ChatScrollBottomPolicy.shouldRestoreFollowingBottom(
                    distanceFromBottom: dist,
                    includesTail: true,
                    isContentFitting: false,
                    hasUserManuallyScrolledThisVisit: true,
                    wasScrollingDownward: false,
                    isAnchoringTarget: false
                ),
                "upward micro-scroll to dist=\(dist) must not immediately snap back to followingBottom"
            )
            assertTrue(
                !ChatScrollBottomPolicy.shouldPreserveBookmark(
                    distanceFromBottom: dist,
                    includesTail: true,
                    isContentFitting: false
                ),
                "leaving within atBottomThreshold (dist=\(dist)) must still clear bookmark"
            )
        }

        // Anchoring an explicit unread reply or bookmark must never be hijacked into followingBottom.
        assertTrue(
            !ChatScrollBottomPolicy.shouldRestoreFollowingBottom(
                distanceFromBottom: 0,
                includesTail: true,
                isContentFitting: false,
                hasUserManuallyScrolledThisVisit: true,
                wasScrollingDownward: true,
                isAnchoringTarget: true
            ),
            "anchoringTarget phase must never be hijacked into followingBottom"
        )
    }

    static func testFlushBottomRecoversEvenIfBounceClearedDownwardFlag() {
        // If bottom rubber-band bounce cleared `wasScrollingDownward`, settling flush at 0..2pt
        // after manual scrolling still cleanly restores `.followingBottom`.
        for dist: CGFloat in [0, 0.5, 1.5, 2.0] {
            assertTrue(
                ChatScrollBottomPolicy.shouldRestoreFollowingBottom(
                    distanceFromBottom: dist,
                    includesTail: true,
                    isContentFitting: false,
                    hasUserManuallyScrolledThisVisit: true,
                    wasScrollingDownward: false,
                    isAnchoringTarget: false
                ),
                "flush bottom dist=\(dist) must recover followingBottom even if bounce cleared wasScrollingDownward"
            )
        }

        // Rubber-band negative distance during live metrics stays inside refollow zone down to -32pt,
        // but extreme shrinkage overshoot (-80pt) does not.
        assertTrue(
            ChatScrollBottomPolicy.isWithinRefollowZone(distanceFromBottom: -16, includesTail: true, isContentFitting: false),
            "normal bottom overscroll (-16pt) is inside refollow zone"
        )
        assertTrue(
            !ChatScrollBottomPolicy.isWithinRefollowZone(distanceFromBottom: -80, includesTail: true, isContentFitting: false),
            "extreme negative overshoot (-80pt) must stay outside refollow zone"
        )
    }

    static func testTailNotIncludedNeverTreatedAsAtBottom() {
        // When browsing an upper historical slice (`includesTail == false`), distance-to-window-end == 0
        // is NOT the bottom of the conversation and must preserve the reading bookmark.
        assertTrue(
            !ChatScrollBottomPolicy.isAtBottom(distanceFromBottom: 0, includesTail: false, isContentFitting: false),
            "upper historical slice must never report isAtBottom"
        )
        assertTrue(
            ChatScrollBottomPolicy.shouldPreserveBookmark(distanceFromBottom: 0, includesTail: false, isContentFitting: false),
            "upper historical slice must preserve bookmark"
        )
        assertTrue(
            !ChatScrollBottomPolicy.shouldRestoreFollowingBottom(
                distanceFromBottom: 0,
                includesTail: false,
                isContentFitting: false,
                hasUserManuallyScrolledThisVisit: true,
                wasScrollingDownward: true,
                isAnchoringTarget: false
            ),
            "upper historical slice must never restore followingBottom"
        )
    }

    static func testContentFittingAlwaysAtBottomAndClearsBookmark() {
        assertTrue(
            ChatScrollBottomPolicy.isAtBottom(distanceFromBottom: 200, includesTail: true, isContentFitting: true),
            "content fitting viewport is always at bottom"
        )
        assertTrue(
            !ChatScrollBottomPolicy.shouldPreserveBookmark(distanceFromBottom: 200, includesTail: true, isContentFitting: true),
            "content fitting viewport must never save a bookmark"
        )
        assertTrue(
            ChatScrollBottomPolicy.shouldRestoreFollowingBottom(
                distanceFromBottom: 0,
                includesTail: true,
                isContentFitting: true,
                hasUserManuallyScrolledThisVisit: false,
                wasScrollingDownward: false,
                isAnchoringTarget: false
            ),
            "content fitting viewport restores followingBottom when not anchoring"
        )
    }

    static func testExpansionSnapGuardSurvivesMultiPassGrowthAndIsMonotonic() {
        var guardState = ChatBottomSnapGuard()
        assertTrue(!guardState.isArmed(now: 10.0), "fresh guard starts disarmed")

        // Issue #221 root cause #1: arming for bootstrap-to-full expansion stays active across
        // multiple layout passes (1800 -> 11500 -> 13200 -> 13450pt) and HostingScrollView offset
        // rewrites throughout the window instead of self-disarming on the first height tick.
        guardState.arm(now: 10.0, duration: ChatScrollBottomPolicy.expansionSnapWindowDuration)
        assertEqual(guardState.deadline, 10.75, "expansion guard arms for 0.75s")
        for sampleTime in [10.0, 10.016, 10.12, 10.35, 10.74] {
            assertTrue(guardState.isArmed(now: sampleTime), "guard must remain armed at t=\(sampleTime)")
        }

        // Shorter follow-up arm (e.g. post-network refresh 0.45s at t=10.10 -> 10.55) MUST NOT
        // shorten the already-active 10.75 deadline.
        guardState.arm(now: 10.10, duration: ChatScrollBottomPolicy.entryBottomSnapWindowDuration)
        assertEqual(guardState.deadline, 10.75, "shorter follow-up arm must not truncate active expansion window")

        // Later arm that extends beyond 10.75 DOES extend monotonically.
        guardState.arm(now: 10.50, duration: ChatScrollBottomPolicy.entryBottomSnapWindowDuration)
        assertEqual(guardState.deadline, 10.95, "later arm extending deadline must advance monotonically")

        // Expires cleanly after deadline.
        assertTrue(!guardState.isArmed(now: 10.96), "guard expires cleanly after deadline")

        // Re-arm and verify user touch (`clear()`) disarms immediately at 0ms latency.
        guardState.arm(now: 20.0, duration: 0.75)
        assertTrue(guardState.isArmed(now: 20.01), "guard active before touch")
        guardState.clear()
        assertTrue(!guardState.isArmed(now: 20.01), "clear() must disarm immediately on user touch")
    }

    static func testWindowExpansionRetryIsBounded() {
        assertTrue(
            !ChatScrollBottomPolicy.shouldRetryWindowExpansion(isScrollingNow: false, busyRetryCount: 0),
            "must not retry when not scrolling"
        )
        for attempt in 0..<ChatScrollBottomPolicy.maxExpansionBusyRetries {
            assertTrue(
                ChatScrollBottomPolicy.shouldRetryWindowExpansion(isScrollingNow: true, busyRetryCount: attempt),
                "must retry while scrolling for attempt \(attempt)"
            )
        }
        assertTrue(
            !ChatScrollBottomPolicy.shouldRetryWindowExpansion(
                isScrollingNow: true,
                busyRetryCount: ChatScrollBottomPolicy.maxExpansionBusyRetries
            ),
            "must stop retrying once maxExpansionBusyRetries cap is reached"
        )
    }

    static func testCircuitBreakerAllowsMonotonicExpansionAndSingleHostingRevert() {
        var breaker = ChatSyncOffsetCircuitBreaker()

        // 4 distinct monotonic expansion passes inside 10ms (Issue #221 bootstrap -> full history)
        // must all pass synchronously without tripping.
        let passes: [(Double, CGFloat, CGFloat)] = [
            (10.000, 0, 1800),
            (10.002, 1800, 11500),
            (10.005, 11500, 13200),
            (10.009, 13200, 13450),
        ]
        for (t, curY, targetY) in passes {
            let decision = breaker.evaluateSyncWrite(now: t, currentOffsetY: curY, targetY: targetY)
            assertTrue(decision == .allow, "monotonic expansion pass target=\(targetY) must be allowed")
        }

        // One genuine iOS 26 HostingScrollView.updateContext revert back to 9000pt is absorbed once.
        let singleRevert = breaker.evaluateSyncWrite(now: 10.011, currentOffsetY: 9000, targetY: 13450)
        assertTrue(singleRevert == .allow, "single HostingScrollView revert must be absorbed once")
        assertTrue(!breaker.isInCooldown(now: 10.012), "breaker must not enter cooldown on single revert")
    }

    static func testCircuitBreakerTripsOnRepeatedSameTargetTugOfWarAndRecoversAfterCooldown() {
        var breaker = ChatSyncOffsetCircuitBreaker()

        // Initial write + 1st revert allowed; 2nd consecutive revert on the same target trips immediately.
        assertTrue(
            breaker.evaluateSyncWrite(now: 20.000, currentOffsetY: 0, targetY: 5000) == .allow,
            "initial sync write must be allowed"
        )
        assertTrue(
            breaker.evaluateSyncWrite(now: 20.001, currentOffsetY: 0, targetY: 5000) == .allow,
            "first same-target revert replay must be allowed"
        )
        let third = breaker.evaluateSyncWrite(now: 20.002, currentOffsetY: 0, targetY: 5000)
        assertTrue(
            third == .tripped(reason: "same_target_revert", writesInBurst: 3, sameTargetReplays: 2),
            "second consecutive same-target revert must trip circuit breaker immediately"
        )

        // Subsequent writes during 0.25s cooldown are suppressed silently.
        assertTrue(breaker.isInCooldown(now: 20.100), "breaker must stay in cooldown at +0.10s")
        assertTrue(
            breaker.evaluateSyncWrite(now: 20.100, currentOffsetY: 0, targetY: 5000) == .suppressedInCooldown,
            "writes during cooldown must be suppressed"
        )

        // After cooldown elapses, breaker recovers cleanly.
        assertTrue(!breaker.isInCooldown(now: 20.260), "breaker must exit cooldown after 0.25s")
        assertTrue(
            breaker.evaluateSyncWrite(now: 20.260, currentOffsetY: 0, targetY: 5000) == .allow,
            "sync writes must be allowed again after cooldown expires"
        )
    }

    static func testCircuitBreakerTripsOnAlternatingTargetOscillation() {
        var breaker = ChatSyncOffsetCircuitBreaker()

        // Alternating 5000 <-> 5100 inside a single 32ms window bypasses same-target detection
        // but must still trip on the burst cap (maxWritesPerBurst = 6 -> 7th write trips).
        for step in 0..<6 {
            let cur: CGFloat = (step % 2 == 0) ? 5100 : 5000
            let target: CGFloat = (step % 2 == 0) ? 5000 : 5100
            let d = breaker.evaluateSyncWrite(now: 30.0 + Double(step) * 0.001, currentOffsetY: cur, targetY: target)
            assertTrue(d == .allow, "step \(step) within burst cap must be allowed")
        }
        let seventh = breaker.evaluateSyncWrite(now: 30.006, currentOffsetY: 5100, targetY: 5000)
        assertTrue(
            seventh == .tripped(reason: "burst_limit", writesInBurst: 7, sameTargetReplays: 0),
            "7th oscillating sync write inside 32ms must trip burst_limit"
        )
    }

    static func testCircuitBreakerResetsWindowAcrossFramesAndExplicitReset() {
        var breaker = ChatSyncOffsetCircuitBreaker()

        // Writes spaced 40ms apart (> 32ms burstWindow) start fresh windows and never trip.
        for i in 0..<20 {
            let t = 40.0 + Double(i) * 0.040
            let d = breaker.evaluateSyncWrite(now: t, currentOffsetY: 0, targetY: 5000)
            assertTrue(d == .allow, "writes spaced across frames must never spuriously trip (i=\(i))")
        }

        // Force a trip, then verify explicit reset() clears cooldown immediately (e.g. user touch / fresh visit).
        _ = breaker.evaluateSyncWrite(now: 50.000, currentOffsetY: 0, targetY: 5000)
        _ = breaker.evaluateSyncWrite(now: 50.001, currentOffsetY: 0, targetY: 5000)
        let tripped = breaker.evaluateSyncWrite(now: 50.002, currentOffsetY: 0, targetY: 5000)
        assertTrue(
            tripped == .tripped(reason: "same_target_revert", writesInBurst: 3, sameTargetReplays: 2),
            "precondition trip"
        )
        breaker.reset()
        assertTrue(!breaker.isInCooldown(now: 50.003), "reset() must clear cooldown immediately")
        assertTrue(
            breaker.evaluateSyncWrite(now: 50.003, currentOffsetY: 0, targetY: 5000) == .allow,
            "writes must resume immediately after reset()"
        )
    }

    static func testKnownStaleSnapshotAndPrefetchCooldownPolicy() {
        // Step count grew on server -> known stale
        assertTrue(
            ChatScrollBottomPolicy.isCachedSnapshotKnownStale(
                expectedStepCount: 44,
                cachedStepCount: 34,
                expectedIsRunning: false,
                cachedIsRunning: false
            ),
            "higher server stepCount must mark cached snapshot stale"
        )
        // Running -> idle transition -> known stale even if stepCount unchanged/unknown
        assertTrue(
            ChatScrollBottomPolicy.isCachedSnapshotKnownStale(
                expectedStepCount: 0,
                cachedStepCount: 0,
                expectedIsRunning: false,
                cachedIsRunning: true
            ),
            "running -> idle transition must mark cached snapshot stale"
        )
        // Equal stepCount & same idle state -> fresh
        assertTrue(
            !ChatScrollBottomPolicy.isCachedSnapshotKnownStale(
                expectedStepCount: 44,
                cachedStepCount: 44,
                expectedIsRunning: false,
                cachedIsRunning: false
            ),
            "matching stepCount and idle status must be treated as fresh"
        )
        // Unknown expected stepCount (0) with matching idle status -> fresh (never false-positive hide offline cache)
        assertTrue(
            !ChatScrollBottomPolicy.isCachedSnapshotKnownStale(
                expectedStepCount: 0,
                cachedStepCount: 34,
                expectedIsRunning: false,
                cachedIsRunning: false
            ),
            "unknown expectedStepCount (0) must not false-positive mark cache stale"
        )

        // Prefetch cooldown bypasses 5.0s / 3.5s down to 0.6s when cache is known stale.
        assertEqual(
            ChatScrollBottomPolicy.effectivePrefetchCooldown(
                isWorking: false,
                baseRunningCooldown: 3.5,
                baseIdleCooldown: 5.0,
                isCacheKnownStale: true
            ),
            ChatScrollBottomPolicy.urgentPrefetchCooldown,
            "known-stale idle conversation must use urgent prefetch cooldown"
        )
        assertEqual(
            ChatScrollBottomPolicy.effectivePrefetchCooldown(
                isWorking: true,
                baseRunningCooldown: 3.5,
                baseIdleCooldown: 5.0,
                isCacheKnownStale: false
            ),
            3.5,
            "up-to-date running conversation keeps running cooldown"
        )
        assertEqual(
            ChatScrollBottomPolicy.effectivePrefetchCooldown(
                isWorking: false,
                baseRunningCooldown: 3.5,
                baseIdleCooldown: 5.0,
                isCacheKnownStale: false
            ),
            5.0,
            "up-to-date idle conversation keeps idle cooldown"
        )
    }

    static func testColdUnreadEntryDoesNotExposeOldRows() {
        // When the loader is replaced by a ScrollView its first observation can
        // already be either the disk cache or the live snapshot.
        func wait(_ messages: Int, stale: Bool = false, anchor: Bool = true,
                  revealed: Bool = false) -> ChatScrollBottomPolicy.EntryWait? {
            ChatScrollBottomPolicy.entryWait(
                hasRevealed: revealed, hasMessages: messages > 0,
                cacheIsStale: stale, needsAnchor: anchor
            )
        }
        assertTrue(wait(0) == nil, "network loading must not consume the anchor timeout")
        assertTrue(wait(22, stale: true) == .snapshot, "first mounted disk rows must stay hidden")
        assertTrue(wait(24) == .anchor, "live data must wait for the new reply's layout")
        assertTrue(wait(24, revealed: true) == nil, "measured replies stay visible")
        assertTrue(wait(22, stale: true, revealed: true) == nil, "offline fallback must not re-hide")
        assertTrue(wait(24, anchor: false) == nil, "normal read entries display immediately")
        assertTrue(wait(22, stale: true, anchor: false) == .snapshot,
                   "stale bottom entries also need the snapshot")
    }

    static func testUnreadEntrySyncOrderingAndFallback() {
        func behind(_ steps: Int?, unread: Bool = true, reset: Bool = false) -> Bool {
            ChatScrollBottomPolicy.isBehindUnreadEntry(
                isUnread: unread, expectedSteps: 24, incomingSteps: steps, isReset: reset
            )
        }
        assertTrue(behind(22), "neither WS nor HTTP may reveal the previous turn as the unread reply")
        assertTrue(!behind(24) && !behind(25), "a current or newer snapshot can select the reply")
        assertTrue(!behind(22, reset: true) && !behind(0), "explicit truncation and empty resets must work")
        assertTrue(!behind(nil) && !behind(22, unread: false), "legacy and read snapshots remain usable")

        typealias Wait = ChatScrollBottomPolicy.EntryWait
        assertTrue(Wait.snapshot.shouldWaitForUnreadSync(isUnread: true, isSyncing: true, isConnected: true),
                   "a slow unread fetch must not expose stale rows at the normal timeout")
        assertTrue(!Wait.snapshot.shouldWaitForUnreadSync(isUnread: true, isSyncing: true, isConnected: false),
                   "offline cache must be available without the extended delay")
        assertTrue(!Wait.snapshot.shouldWaitForUnreadSync(isUnread: true, isSyncing: false, isConnected: true),
                   "a failed fetch must not extend the wait")
        assertTrue(!Wait.anchor.shouldWaitForUnreadSync(isUnread: true, isSyncing: true, isConnected: true),
                   "layout must never inherit the network deadline")
        assertTrue(ChatScrollBottomPolicy.initialSyncSettleDuration > Wait.snapshot.timeout,
                   "the extra network wait must have a positive duration")
    }

    static func testPostSyncBottomSnapRearmGuardForNewUnreadReply() {
        // When an unread conversation arrives with a NEW latest agent message ID (different from
        // the old cached anchor), MUST NOT re-arm bottom snap before jumping to the new reply start.
        assertTrue(
            !ChatScrollBottomPolicy.shouldRearmBottomSnapOnSyncEnd(
                hasBookmark: false,
                isUnreadEntry: true,
                targetIsBottom: false,
                targetUnreadAgentId: "agent-new-turn",
                lastAppliedEntryAnchorId: "agent-old-turn",
                isAutoFollowing: true
            ),
            "new unread reply must not re-arm bottom snap even if old short reply had entered followingBottom"
        )
        // When the unread reply is the SAME short reply already anchored and followingBottom, re-arm is allowed.
        assertTrue(
            ChatScrollBottomPolicy.shouldRearmBottomSnapOnSyncEnd(
                hasBookmark: false,
                isUnreadEntry: true,
                targetIsBottom: false,
                targetUnreadAgentId: "agent-same-short",
                lastAppliedEntryAnchorId: "agent-same-short",
                isAutoFollowing: true
            ),
            "same short unread reply already in followingBottom may keep bottom snap"
        )
        // Regular bottom-targeted entry without bookmark re-arms bottom snap.
        assertTrue(
            ChatScrollBottomPolicy.shouldRearmBottomSnapOnSyncEnd(
                hasBookmark: false,
                isUnreadEntry: false,
                targetIsBottom: true,
                targetUnreadAgentId: nil,
                lastAppliedEntryAnchorId: nil,
                isAutoFollowing: true
            ),
            "regular bottom-targeted entry re-arms bottom snap"
        )
        // Bookmarked entry never re-arms bottom snap.
        assertTrue(
            !ChatScrollBottomPolicy.shouldRearmBottomSnapOnSyncEnd(
                hasBookmark: true,
                isUnreadEntry: false,
                targetIsBottom: true,
                targetUnreadAgentId: nil,
                lastAppliedEntryAnchorId: nil,
                isAutoFollowing: true
            ),
            "bookmarked entry must never re-arm bottom snap"
        )
    }

    static func testStatusBarScrollToTopDetectedFromFrameOneAndThroughTail() {
        // Reproduces the diagnostic log sequence after expanding a long user bubble:
        // minY = -113 (iPhone nav bar + status bar inset), maxY = 29700, starting at 28631.
        let frames: [(CGFloat, CGFloat)] = [
            (28631, 21063),
            (21063, 8796),
            (8796, 700),
            (700, -41),
            (-41, -107),
            (-107, -112),
            (-112, -112.95),
        ]
        var active = false
        for (oldY, newY) in frames {
            let decision = ChatScrollBottomPolicy.evaluateExternalOffsetChange(
                oldOffsetY: oldY,
                newOffsetY: newY,
                minOffsetY: -113,
                maxOffsetY: 29700,
                oldContentHeight: 30500,
                newContentHeight: 30500,
                oldBoundsHeight: 800,
                newBoundsHeight: 800,
                oldTopInset: 113,
                newTopInset: 113,
                oldBottomInset: 113,
                newBottomInset: 113,
                isSettled: true,
                isAlreadyExternalScrolling: active,
                isAnimatingFollow: false,
                isAnimatedProgrammaticScrolling: false,
                secondsSinceLastGeometryChange: 5.0
            )
            assertTrue(
                decision == .externalScrollUp,
                "status-bar scroll-to-top \(oldY) -> \(newY) must classify as externalScrollUp"
            )
            active = true
        }

        // Sub-pixel ease-out tail (-112.95 -> -113.0) keeps extending external-scroll settle timer.
        let tail = ChatScrollBottomPolicy.evaluateExternalOffsetChange(
            oldOffsetY: -112.95,
            newOffsetY: -113.0,
            minOffsetY: -113,
            maxOffsetY: 29700,
            oldContentHeight: 30500,
            newContentHeight: 30500,
            oldBoundsHeight: 800,
            newBoundsHeight: 800,
            oldTopInset: 113,
            newTopInset: 113,
            oldBottomInset: 113,
            newBottomInset: 113,
            isSettled: true,
            isAlreadyExternalScrolling: true,
            isAnimatingFollow: false,
            isAnimatedProgrammaticScrolling: false,
            secondsSinceLastGeometryChange: 5.0
        )
        assertTrue(tail == .continueExternalScroll, "sub-pixel ease-out tail must keep external scroll active")

        // Status-bar tap while streaming follow displayLink is active and contentSize just grew
        // still interrupts follow immediately on frame 1.
        let duringStream = ChatScrollBottomPolicy.evaluateExternalOffsetChange(
            oldOffsetY: 29700,
            newOffsetY: 28900,
            minOffsetY: -113,
            maxOffsetY: 29720,
            oldContentHeight: 30500,
            newContentHeight: 30520,
            oldBoundsHeight: 800,
            newBoundsHeight: 800,
            oldTopInset: 113,
            newTopInset: 113,
            oldBottomInset: 113,
            newBottomInset: 113,
            isSettled: true,
            isAlreadyExternalScrolling: false,
            isAnimatingFollow: true,
            isAnimatedProgrammaticScrolling: false,
            secondsSinceLastGeometryChange: 0.0
        )
        assertTrue(
            duringStream == .externalScrollUp,
            "status-bar scroll-to-top during active streaming growth must interrupt follow"
        )
    }

    static func testExternalScrollFiltersGeometryClampsAndOverscrollBounces() {
        // 1. Content shrink clamping offset to the new maxY is NOT a status-bar scroll-to-top.
        assertTrue(
            ChatScrollBottomPolicy.evaluateExternalOffsetChange(
                oldOffsetY: 28000,
                newOffsetY: 23000,
                minOffsetY: -113,
                maxOffsetY: 23000,
                oldContentHeight: 28800,
                newContentHeight: 23800,
                oldBoundsHeight: 800,
                newBoundsHeight: 800,
                oldTopInset: 113,
                newTopInset: 113,
                oldBottomInset: 0,
                newBottomInset: 0,
                isSettled: true,
                isAlreadyExternalScrolling: false,
                isAnimatingFollow: false,
                isAnimatedProgrammaticScrolling: false,
                secondsSinceLastGeometryChange: 0.0
            ) == .ignore,
            "content-shrink clamp to maxY must be ignored"
        )

        // 2. KVO ordering case: contentSize KVO already updated oldContentHeight 1ms before UIKit clamped offset to maxY.
        assertTrue(
            ChatScrollBottomPolicy.evaluateExternalOffsetChange(
                oldOffsetY: 28000,
                newOffsetY: 23000,
                minOffsetY: -113,
                maxOffsetY: 23000,
                oldContentHeight: 23800,
                newContentHeight: 23800,
                oldBoundsHeight: 800,
                newBoundsHeight: 800,
                oldTopInset: 113,
                newTopInset: 113,
                oldBottomInset: 0,
                newBottomInset: 0,
                isSettled: true,
                isAlreadyExternalScrolling: false,
                isAnimatingFollow: false,
                isAnimatedProgrammaticScrolling: false,
                secondsSinceLastGeometryChange: 0.002
            ) == .ignore,
            "recent geometry-change clamp to maxY must be ignored"
        )

        // 3. Bottom overscroll bounce-back (> maxY returning to maxY) must be ignored.
        assertTrue(
            ChatScrollBottomPolicy.evaluateExternalOffsetChange(
                oldOffsetY: 29900,
                newOffsetY: 29700,
                minOffsetY: -113,
                maxOffsetY: 29700,
                oldContentHeight: 30500,
                newContentHeight: 30500,
                oldBoundsHeight: 800,
                newBoundsHeight: 800,
                oldTopInset: 113,
                newTopInset: 113,
                oldBottomInset: 0,
                newBottomInset: 0,
                isSettled: true,
                isAlreadyExternalScrolling: false,
                isAnimatingFollow: false,
                isAnimatedProgrammaticScrolling: false,
                secondsSinceLastGeometryChange: 5.0
            ) == .ignore,
            "bottom overscroll bounce-back must be ignored"
        )

        // 4. Top overscroll bounce-back (pull-to-refresh release from -173 back to -113) must be ignored.
        assertTrue(
            ChatScrollBottomPolicy.evaluateExternalOffsetChange(
                oldOffsetY: -173,
                newOffsetY: -113,
                minOffsetY: -113,
                maxOffsetY: 29700,
                oldContentHeight: 30500,
                newContentHeight: 30500,
                oldBoundsHeight: 800,
                newBoundsHeight: 800,
                oldTopInset: 113,
                newTopInset: 113,
                oldBottomInset: 0,
                newBottomInset: 0,
                isSettled: true,
                isAlreadyExternalScrolling: false,
                isAnimatingFollow: false,
                isAnimatedProgrammaticScrolling: false,
                secondsSinceLastGeometryChange: 5.0
            ) == .ignore,
            "pull-to-refresh top overscroll release must be ignored"
        )

        // 5. Inset or bounds changes, animated programmatic scrolls (fast collapse), and unsettled entry are ignored.
        assertTrue(
            ChatScrollBottomPolicy.evaluateExternalOffsetChange(
                oldOffsetY: -103,
                newOffsetY: -113,
                minOffsetY: -113,
                maxOffsetY: 29700,
                oldContentHeight: 30500,
                newContentHeight: 30500,
                oldBoundsHeight: 800,
                newBoundsHeight: 800,
                oldTopInset: 103,
                newTopInset: 113,
                oldBottomInset: 0,
                newBottomInset: 0,
                isSettled: true,
                isAlreadyExternalScrolling: false,
                isAnimatingFollow: false,
                isAnimatedProgrammaticScrolling: false,
                secondsSinceLastGeometryChange: 5.0
            ) == .ignore,
            "adjustedContentInset change must be ignored"
        )
        assertTrue(
            ChatScrollBottomPolicy.evaluateExternalOffsetChange(
                oldOffsetY: 28631,
                newOffsetY: 12000,
                minOffsetY: -113,
                maxOffsetY: 29700,
                oldContentHeight: 30500,
                newContentHeight: 30500,
                oldBoundsHeight: 800,
                newBoundsHeight: 800,
                oldTopInset: 113,
                newTopInset: 113,
                oldBottomInset: 0,
                newBottomInset: 0,
                isSettled: true,
                isAlreadyExternalScrolling: false,
                isAnimatingFollow: false,
                isAnimatedProgrammaticScrolling: true,
                secondsSinceLastGeometryChange: 5.0
            ) == .ignore,
            "animated programmatic scroll (e.g. proxy.scrollTo in fast collapse) must be ignored"
        )
        assertTrue(
            ChatScrollBottomPolicy.evaluateExternalOffsetChange(
                oldOffsetY: 28631,
                newOffsetY: 0,
                minOffsetY: -113,
                maxOffsetY: 29700,
                oldContentHeight: 30500,
                newContentHeight: 30500,
                oldBoundsHeight: 800,
                newBoundsHeight: 800,
                oldTopInset: 113,
                newTopInset: 113,
                oldBottomInset: 0,
                newBottomInset: 0,
                isSettled: false,
                isAlreadyExternalScrolling: false,
                isAnimatingFollow: false,
                isAnimatedProgrammaticScrolling: false,
                secondsSinceLastGeometryChange: 5.0
            ) == .ignore,
            "unsettled entry phase must be ignored"
        )
    }

    static func testReadingAlignmentCompensatesReflowButRelinquishesOnExternalScroll() {
        // 1. Exact bug reproduction: settled anchor at 28631 whose content Y did NOT change (desiredY == 28631),
        //    while status-bar scroll-to-top moved currentOffsetY to 8796 / 700 / -113.
        //    MUST relinquish stale anchor rather than yanking back to 28631 and flashing.
        for curY: CGFloat in [28000, 8796, 700, -41, -113] {
            let action = ChatScrollBottomPolicy.evaluateReadingAlignment(
                currentOffsetY: curY,
                clampedDesiredY: 28631,
                lastAlignedTargetOffsetY: 28631,
                needsInitialAlignment: false,
                isEntryAnchoring: false,
                hasPendingRefillCompensation: false,
                isWithinExplicitJumpGrace: false
            )
            assertTrue(
                action == .relinquishStaleAnchor,
                "unmoved anchor must relinquish when viewport externally scrolled to \(curY)"
            )
        }

        // 2. Even if a small +30pt reflow coincided with status-bar scroll-to-top, viewport jumped -19835pt away -> relinquish.
        assertTrue(
            ChatScrollBottomPolicy.evaluateReadingAlignment(
                currentOffsetY: 8796,
                clampedDesiredY: 28661,
                lastAlignedTargetOffsetY: 28631,
                needsInitialAlignment: false,
                isEntryAnchoring: false,
                hasPendingRefillCompensation: false,
                isWithinExplicitJumpGrace: false
            ) == .relinquishStaleAnchor,
            "status-bar scroll-to-top coinciding with a small resize must still relinquish stale anchor"
        )

        // 3. Genuine image/embed/streaming reflow above reader (+320pt): viewport stayed at 28631 -> MUST align!
        assertTrue(
            ChatScrollBottomPolicy.evaluateReadingAlignment(
                currentOffsetY: 28631,
                clampedDesiredY: 28951,
                lastAlignedTargetOffsetY: 28631,
                needsInitialAlignment: false,
                isEntryAnchoring: false,
                hasPendingRefillCompensation: false,
                isWithinExplicitJumpGrace: false
            ) == .align,
            "genuine layout growth above reader must align to keep reading position stable"
        )

        // 4. Genuine reflow partially compensated by SwiftUI (+120pt out of +320pt) -> MUST finish aligning!
        assertTrue(
            ChatScrollBottomPolicy.evaluateReadingAlignment(
                currentOffsetY: 28751,
                clampedDesiredY: 28951,
                lastAlignedTargetOffsetY: 28631,
                needsInitialAlignment: false,
                isEntryAnchoring: false,
                hasPendingRefillCompensation: false,
                isWithinExplicitJumpGrace: false
            ) == .align,
            "partially compensated reflow must finish aligning"
        )

        // 5. Genuine shrink above reader (-400pt) -> MUST align!
        assertTrue(
            ChatScrollBottomPolicy.evaluateReadingAlignment(
                currentOffsetY: 28631,
                clampedDesiredY: 28231,
                lastAlignedTargetOffsetY: 28631,
                needsInitialAlignment: false,
                isEntryAnchoring: false,
                hasPendingRefillCompensation: false,
                isWithinExplicitJumpGrace: false
            ) == .align,
            "genuine layout shrink above reader must align"
        )

        // 6. Explicit turn jump, entry anchoring, and active window refill always align.
        assertTrue(
            ChatScrollBottomPolicy.evaluateReadingAlignment(
                currentOffsetY: 28631,
                clampedDesiredY: 1200,
                lastAlignedTargetOffsetY: nil,
                needsInitialAlignment: true,
                isEntryAnchoring: false,
                hasPendingRefillCompensation: false,
                isWithinExplicitJumpGrace: false
            ) == .align,
            "explicit turn jump must align"
        )
        assertTrue(
            ChatScrollBottomPolicy.evaluateReadingAlignment(
                currentOffsetY: 0,
                clampedDesiredY: 14500,
                lastAlignedTargetOffsetY: 14500,
                needsInitialAlignment: false,
                isEntryAnchoring: true,
                hasPendingRefillCompensation: false,
                isWithinExplicitJumpGrace: false
            ) == .align,
            "entry anchoring window must absorb HostingScrollView reset"
        )
        assertTrue(
            ChatScrollBottomPolicy.evaluateReadingAlignment(
                currentOffsetY: 0,
                clampedDesiredY: 14500,
                lastAlignedTargetOffsetY: 14500,
                needsInitialAlignment: false,
                isEntryAnchoring: false,
                hasPendingRefillCompensation: true,
                isWithinExplicitJumpGrace: false
            ) == .align,
            "active refill compensation must absorb HostingScrollView reset"
        )

        // 7. Tiny sub-4pt rounding drift when anchor did not move neither fights nor drops anchor.
        assertTrue(
            ChatScrollBottomPolicy.evaluateReadingAlignment(
                currentOffsetY: 28630,
                clampedDesiredY: 28631,
                lastAlignedTargetOffsetY: 28631,
                needsInitialAlignment: false,
                isEntryAnchoring: false,
                hasPendingRefillCompensation: false,
                isWithinExplicitJumpGrace: false
            ) == .alreadyAligned,
            "tiny sub-4pt rounding noise must be treated as alreadyAligned"
        )
    }
}
