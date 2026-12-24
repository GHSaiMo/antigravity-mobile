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
}
