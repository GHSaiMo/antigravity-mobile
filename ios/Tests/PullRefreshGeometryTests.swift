// Run with:
// swiftc -parse-as-library ios/Multigravity/Views/PullRefreshGeometry.swift ios/Tests/PullRefreshGeometryTests.swift -o /tmp/pull-refresh-geometry-tests && /tmp/pull-refresh-geometry-tests && rm -f /tmp/pull-refresh-geometry-tests

import CoreGraphics
import Foundation

private func assertEqual(_ actual: CGFloat, _ expected: CGFloat, accuracy: CGFloat = 1e-4, _ message: String, line: UInt = #line) {
    if abs(actual - expected) > accuracy {
        fputs("FAIL (line \(line)): \(message)\n  actual:   \(actual)\n  expected: \(expected)\n", stderr)
        exit(1)
    }
}

private func assertTrue(_ cond: Bool, _ message: String, line: UInt = #line) {
    if !cond {
        fputs("FAIL (line \(line)): \(message)\n", stderr)
        exit(1)
    }
}

@main
enum PullRefreshGeometryTests {
    static func main() {
        testIOS26RefreshJitterAroundZeroDoesNotCollapseSlot()
        testUpwardScrollTracksOneToOneEvenWhenLargeTitleClampsAtZero()
        testContinuousCrossingAtZeroEvenWithNavBarLayoutLag()
        testRestingSubPixelNoiseStaysAtZero()
        testNilLargeTitleFallsBackToMinOfScrollAndContentGap()
        testTopBleedReachesHostTopEdgeWithoutMidAirCutoff()
        testUpwardScrollOpacityStaysFullAtRestAndDecaysSmoothlyOnScrollUp()
        testExitLiftDistanceAlwaysExceedsCollapseTravel()
        testRefreshAnchorContinuousAcrossSettleReferenceGap()
        testCanvasFrameUpdateDebouncePreservesZeroTransitions()
        print("PullRefreshGeometryTests passed")
    }

    static func testIOS26RefreshJitterAroundZeroDoesNotCollapseSlot() {
        // Issue #219 primary regression: during settled refresh (signedScrollPull = +60pt),
        // iOS 26 large-title gap oscillates across 0pt (+0.33 / 0.0 / -0.33 / -1.0pt).
        let jitters: [CGFloat] = [0.67, 0.33, 0.01, 0.0, -0.01, -0.33, -0.67, -1.5, -5.0]
        for ltGap in jitters {
            let gap = PullRefreshGeometry.resolveSignedSlotGap(
                signedScrollPull: 60.0,
                signedLargeTitleGap: ltGap,
                contentGap: 112.0
            )
            assertEqual(gap, 60.0, "ltGap=\(ltGap) must not collapse +60pt refresh slot")
        }

        // iOS 18 case where UIKit physically pushes large title further down than signedScrollPull.
        let pushedDown = PullRefreshGeometry.resolveSignedSlotGap(
            signedScrollPull: 60.0,
            signedLargeTitleGap: 66.0,
            contentGap: 112.0
        )
        assertEqual(pushedDown, 66.0, "positive large-title push above signedScrollPull should still apply")
    }

    static func testUpwardScrollTracksOneToOneEvenWhenLargeTitleClampsAtZero() {
        // Preserves 3018b23 upward-scroll anchoring: user scrolls up while refreshing
        // (+60 -> +20 -> 0 -> -20 -> -70), even if UIKit clamps NavigationBarLargeTitleView.minY at slotTop (ltGap == 0).
        let samples: [CGFloat] = [60, 40, 20, 8, 4, 1, 0, -1, -10, -30, -70]
        for s in samples {
            let gap = PullRefreshGeometry.resolveSignedSlotGap(
                signedScrollPull: s,
                signedLargeTitleGap: 0.0,
                contentGap: s + 52.0
            )
            assertEqual(gap, s, "upward scroll with clamped ltGap=0 must track 1:1 at s=\(s)")
        }

        // When large title genuinely moves far above slotTop (< -2pt) faster than scroll pull,
        // still allow negative offset (offset by 2pt deadband) to pull M upward.
        let deepNeg = PullRefreshGeometry.resolveSignedSlotGap(
            signedScrollPull: -5.0,
            signedLargeTitleGap: -20.0,
            contentGap: 30.0
        )
        assertEqual(deepNeg, -18.0, "deep negative large-title offset should pull gap negative past deadband")
    }

    static func testContinuousCrossingAtZeroEvenWithNavBarLayoutLag() {
        // Fast upward flick: contentOffset crosses 0 while UINavigationBar layout lags 1 frame at ltGap = +24pt.
        let laggedLtGap: CGFloat = 24.0
        var prev = PullRefreshGeometry.resolveSignedSlotGap(
            signedScrollPull: 12.0,
            signedLargeTitleGap: laggedLtGap,
            contentGap: 64.0
        )
        for step in stride(from: 11.5 as CGFloat, through: -4.0 as CGFloat, by: -0.5) {
            let cur = PullRefreshGeometry.resolveSignedSlotGap(
                signedScrollPull: step,
                signedLargeTitleGap: laggedLtGap,
                contentGap: step + 52.0
            )
            assertTrue(abs(cur - prev) <= 2.5, "C0 continuity failed near s=\(step): prev=\(prev), cur=\(cur)")
            assertTrue(cur <= prev + 1e-4, "must stay monotonically non-increasing on upward scroll at s=\(step)")
            prev = cur
        }
    }

    static func testRestingSubPixelNoiseStaysAtZero() {
        for noise in [-1.5 as CGFloat, -0.33, 0.0, 0.33, 1.5] {
            let gap = PullRefreshGeometry.resolveSignedSlotGap(
                signedScrollPull: 0.0,
                signedLargeTitleGap: noise,
                contentGap: 52.0
            )
            assertEqual(gap, 0.0, "resting noise ltGap=\(noise) must resolve to 0")
        }
    }

    static func testNilLargeTitleFallsBackToMinOfScrollAndContentGap() {
        assertEqual(
            PullRefreshGeometry.resolveSignedSlotGap(signedScrollPull: 60.0, signedLargeTitleGap: nil, contentGap: 60.0),
            60.0,
            "inline bar refresh gap"
        )
        assertEqual(
            PullRefreshGeometry.resolveSignedSlotGap(signedScrollPull: -45.0, signedLargeTitleGap: nil, contentGap: -10.0),
            -45.0,
            "collapsed large title upward scroll"
        )
    }

    static func testTopBleedReachesHostTopEdgeWithoutMidAirCutoff() {
        // Canvas must extend all the way to y=0 (host top edge) on every device so there is never an invisible mid-air clipping edge.
        assertEqual(
            PullRefreshGeometry.computeTopBleed(slotTopInHost: 116.0, safeTopInHost: 62.0),
            116.0,
            "iPhone iOS 26 Dynamic Island should extend full 116pt to host top"
        )
        assertEqual(
            PullRefreshGeometry.computeTopBleed(slotTopInHost: 103.0, safeTopInHost: 59.0),
            103.0,
            "iPhone iOS 18 Dynamic Island should extend full 103pt to host top"
        )
        assertEqual(
            PullRefreshGeometry.computeTopBleed(slotTopInHost: 64.0, safeTopInHost: 20.0),
            64.0,
            "iPhone SE should extend full 64pt to host top"
        )
        assertEqual(
            PullRefreshGeometry.computeTopBleed(slotTopInHost: 54.0, safeTopInHost: -20.0),
            54.0,
            "offset container should extend full 54pt to host top"
        )
        assertEqual(
            PullRefreshGeometry.computeTopBleed(slotTopInHost: 0.0, safeTopInHost: 54.0),
            0.0,
            "zero slotTop must yield zero bleed"
        )
        assertEqual(
            PullRefreshGeometry.computeTopBleed(slotTopInHost: -12.0),
            0.0,
            "negative slotTop must clamp to zero"
        )
    }

    static func testUpwardScrollOpacityStaysFullAtRestAndDecaysSmoothlyOnScrollUp() {
        // Active pull, refresh hold, and resting top must stay 1.0 (no spatial curtain).
        for gap in [90.0 as CGFloat, 62.0, 20.0, 0.5, 0.0] {
            assertEqual(
                PullRefreshGeometry.upwardScrollOpacity(signedSlotGap: gap, topBleed: 116.0),
                1.0,
                "signedSlotGap=\(gap) must remain fully opaque"
            )
        }
        // Manual upward scroll fades monotonically from 1.0 down to 0.0.
        var prev: CGFloat = 1.0
        for gap in stride(from: -1.0 as CGFloat, through: -80.0, by: -4.0) {
            let cur = PullRefreshGeometry.upwardScrollOpacity(signedSlotGap: gap, topBleed: 116.0)
            assertTrue(cur <= prev + 1e-4, "upward scroll fade must be monotonic at gap=\(gap)")
            assertTrue(cur >= 0.0 && cur <= 1.0, "opacity out of bounds at gap=\(gap)")
            prev = cur
        }
        assertEqual(
            PullRefreshGeometry.upwardScrollOpacity(signedSlotGap: -80.0, topBleed: 116.0),
            0.0,
            "deep upward scroll should fade completely to 0"
        )
    }

    static func testExitLiftDistanceAlwaysExceedsCollapseTravel() {
        for gap in [0.0 as CGFloat, 30.0, 62.0, 74.0] {
            let lift = PullRefreshGeometry.resolveExitLiftDistance(signedSlotGap: gap)
            assertTrue(lift >= gap + 40.0, "exit lift (\(lift)) must exceed collapse gap (\(gap)) by >= 40pt so M keeps rising")
            assertTrue(lift <= 128.0, "exit lift must stay bounded")
        }
    }

    static func testRefreshAnchorContinuousAcrossSettleReferenceGap() {
        // Issue #219 #3: when settleReferenceGap > 64 (range is [56, 76]), previously refreshAnchorAboveList
        // capped at 32pt while signedSlotGap >= settleReferenceGap jumped to signedSlotGap * 0.50 (36–38pt).
        for refGap in stride(from: 56.0 as CGFloat, through: 84.0 as CGFloat, by: 2.0) {
            let below = PullRefreshGeometry.resolveRefreshAnchorAboveList(
                signedSlotGap: refGap - 0.01,
                settleReferenceGap: refGap
            )
            let atRef = PullRefreshGeometry.resolveRefreshAnchorAboveList(
                signedSlotGap: refGap,
                settleReferenceGap: refGap
            )
            let above = PullRefreshGeometry.resolveRefreshAnchorAboveList(
                signedSlotGap: refGap + 0.01,
                settleReferenceGap: refGap
            )
            assertEqual(below, atRef, accuracy: 0.02, "left continuity at refGap=\(refGap)")
            assertEqual(above, atRef, accuracy: 0.02, "right continuity at refGap=\(refGap)")
        }

        // At settled refresh within [56, 76], M stays vertically centered (gap * 0.50).
        assertEqual(PullRefreshGeometry.resolveRefreshAnchorAboveList(signedSlotGap: 60.0, settleReferenceGap: 60.0), 30.0, "centered at 60pt")
        assertEqual(PullRefreshGeometry.resolveRefreshAnchorAboveList(signedSlotGap: 72.0, settleReferenceGap: 72.0), 36.0, "centered at 72pt")
        assertEqual(PullRefreshGeometry.resolveRefreshAnchorAboveList(signedSlotGap: 76.0, settleReferenceGap: 76.0), 38.0, "centered at 76pt")
        assertEqual(PullRefreshGeometry.resolveRefreshAnchorAboveList(signedSlotGap: 92.0, settleReferenceGap: 72.0), 46.0, "over-pull grows at 0.5x")
    }

    static func testCanvasFrameUpdateDebouncePreservesZeroTransitions() {
        let base = CGRect(x: 0, y: 70, width: 393, height: 106)
        assertTrue(
            !PullRefreshGeometry.shouldUpdateCanvasFrame(
                current: base,
                target: CGRect(x: 0, y: 70.12, width: 393, height: 105.88)
            ),
            "sub-0.25pt jitter should not trigger redraw"
        )
        assertTrue(
            PullRefreshGeometry.shouldUpdateCanvasFrame(
                current: base,
                target: CGRect(x: 0, y: 70, width: 393, height: 105.5)
            ),
            ">0.25pt height change must update frame"
        )
        assertTrue(
            PullRefreshGeometry.shouldUpdateCanvasFrame(
                current: CGRect(x: 0, y: 70, width: 393, height: 0.4),
                target: CGRect(x: 0, y: 70, width: 393, height: 0.6)
            ),
            "crossing zero-height boundary must always update"
        )
    }
}
