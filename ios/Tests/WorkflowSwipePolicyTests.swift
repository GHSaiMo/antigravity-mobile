// Run with:
// swiftc -parse-as-library ios/Multigravity/Views/WorkflowSwipePolicy.swift ios/Tests/WorkflowSwipePolicyTests.swift -o /tmp/workflow-swipe-policy-tests && /tmp/workflow-swipe-policy-tests && rm -f /tmp/workflow-swipe-policy-tests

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

private func assertFalse(_ cond: Bool, _ message: String, line: UInt = #line) {
    if cond {
        fputs("FAIL (line \(line)): \(message)\n", stderr)
        exit(1)
    }
}

@main
enum WorkflowSwipePolicyTests {
    static func main() {
        testVerticalAndDiagonalThumbScrollNeverClaimsHorizontalPan()
        testRightwardSwipeOnClosedRowIsRejected()
        testLeftwardOpenAndRightwardCloseAcceptedInLTR()
        testRTLSymmetryForOpenAndClose()
        testEditHandleZoneAndActiveReorderBlockHorizontalPan()
        testRubberBandClampingAndBounds()
        testVelocityAwareSnapTargetResolution()
        testDeleteRevealProgressStartsAtZeroWithoutPopIn()
        testScrollDisabledOnlyDuringReorderDrag()
        testIOS17FallbackAxisLocksVerticalDecisively()
        print("WorkflowSwipePolicyTests passed")
    }

    static func testVerticalAndDiagonalThumbScrollNeverClaimsHorizontalPan() {
        // Pure vertical scroll
        assertFalse(
            WorkflowSwipePolicy.shouldBeginHorizontalPan(
                velocity: CGPoint(x: 0, y: -620),
                translation: CGPoint(x: 0, y: -14),
                isRTL: false,
                isEditing: false,
                isInEditHandleZone: false,
                isDragging: false,
                canSwipeToClose: false
            ),
            "Pure vertical scroll must never begin horizontal swipe"
        )

        // Realistic one-handed thumb arc (~28 degrees off vertical)
        assertFalse(
            WorkflowSwipePolicy.shouldBeginHorizontalPan(
                velocity: CGPoint(x: -180, y: -340),
                translation: CGPoint(x: -8, y: -15),
                isRTL: false,
                isEditing: false,
                isInEditHandleZone: false,
                isDragging: false,
                canSwipeToClose: false
            ),
            "Slightly diagonal vertical thumb scroll must yield to UIScrollView"
        )

        // Near-45-degree diagonal drag (ratio 1.1 < 1.4)
        assertFalse(
            WorkflowSwipePolicy.shouldBeginHorizontalPan(
                velocity: CGPoint(x: -220, y: -200),
                translation: CGPoint(x: -11, y: -10),
                isRTL: false,
                isEditing: false,
                isInEditHandleZone: false,
                isDragging: false,
                canSwipeToClose: false
            ),
            "Ambiguous diagonal drag must yield to vertical scrolling"
        )
    }

    static func testRightwardSwipeOnClosedRowIsRejected() {
        assertFalse(
            WorkflowSwipePolicy.shouldBeginHorizontalPan(
                velocity: CGPoint(x: 420, y: 20),
                translation: CGPoint(x: 18, y: 1),
                isRTL: false,
                isEditing: false,
                isInEditHandleZone: false,
                isDragging: false,
                canSwipeToClose: false
            ),
            "Rightward drag on already-closed LTR row must be rejected"
        )
    }

    static func testLeftwardOpenAndRightwardCloseAcceptedInLTR() {
        assertTrue(
            WorkflowSwipePolicy.shouldBeginHorizontalPan(
                velocity: CGPoint(x: -360, y: 30),
                translation: CGPoint(x: -16, y: 2),
                isRTL: false,
                isEditing: false,
                isInEditHandleZone: false,
                isDragging: false,
                canSwipeToClose: false
            ),
            "Horizontal leftward swipe should open delete action in LTR"
        )

        assertTrue(
            WorkflowSwipePolicy.shouldBeginHorizontalPan(
                velocity: CGPoint(x: 340, y: -20),
                translation: CGPoint(x: 14, y: -1),
                isRTL: false,
                isEditing: false,
                isInEditHandleZone: false,
                isDragging: false,
                canSwipeToClose: true
            ),
            "Horizontal rightward swipe should close an open row in LTR"
        )

        // Low-velocity translation fallback
        assertTrue(
            WorkflowSwipePolicy.shouldBeginHorizontalPan(
                velocity: CGPoint(x: -4, y: 0),
                translation: CGPoint(x: -9, y: 2),
                isRTL: false,
                isEditing: false,
                isInEditHandleZone: false,
                isDragging: false,
                canSwipeToClose: false
            ),
            "Slow horizontal translation fallback should still begin"
        )
    }

    static func testRTLSymmetryForOpenAndClose() {
        // In RTL, swiping physically right (+x) reveals trailing delete action
        assertTrue(
            WorkflowSwipePolicy.shouldBeginHorizontalPan(
                velocity: CGPoint(x: 320, y: 15),
                translation: CGPoint(x: 14, y: 1),
                isRTL: true,
                isEditing: false,
                isInEditHandleZone: false,
                isDragging: false,
                canSwipeToClose: false
            ),
            "Physical rightward swipe should reveal trailing action in RTL"
        )

        // In RTL, swiping physically left (-x) on a closed row must be rejected
        assertFalse(
            WorkflowSwipePolicy.shouldBeginHorizontalPan(
                velocity: CGPoint(x: -320, y: 15),
                translation: CGPoint(x: -14, y: 1),
                isRTL: true,
                isEditing: false,
                isInEditHandleZone: false,
                isDragging: false,
                canSwipeToClose: false
            ),
            "Physical leftward swipe on closed RTL row must be rejected"
        )

        // In RTL, swiping physically left (-x) closes an open row
        assertTrue(
            WorkflowSwipePolicy.shouldBeginHorizontalPan(
                velocity: CGPoint(x: -320, y: 15),
                translation: CGPoint(x: -14, y: 1),
                isRTL: true,
                isEditing: false,
                isInEditHandleZone: false,
                isDragging: false,
                canSwipeToClose: true
            ),
            "Physical leftward swipe should close an open RTL row"
        )
    }

    static func testEditHandleZoneAndActiveReorderBlockHorizontalPan() {
        assertFalse(
            WorkflowSwipePolicy.shouldBeginHorizontalPan(
                velocity: CGPoint(x: -300, y: 10),
                translation: CGPoint(x: -15, y: 1),
                isRTL: false,
                isEditing: true,
                isInEditHandleZone: true,
                isDragging: false,
                canSwipeToClose: false
            ),
            "Touches starting on edit-mode reorder handle must never trigger horizontal swipe"
        )

        assertFalse(
            WorkflowSwipePolicy.shouldBeginHorizontalPan(
                velocity: CGPoint(x: -300, y: 10),
                translation: CGPoint(x: -15, y: 1),
                isRTL: false,
                isEditing: true,
                isInEditHandleZone: false,
                isDragging: true,
                canSwipeToClose: false
            ),
            "Active reorder drag must block horizontal swipe"
        )

        // Non-handle area in edit mode should still allow swipe-to-delete
        assertTrue(
            WorkflowSwipePolicy.shouldBeginHorizontalPan(
                velocity: CGPoint(x: -300, y: 10),
                translation: CGPoint(x: -15, y: 1),
                isRTL: false,
                isEditing: true,
                isInEditHandleZone: false,
                isDragging: false,
                canSwipeToClose: false
            ),
            "Swiping card body outside reorder handle in edit mode should still work"
        )
    }

    static func testRubberBandClampingAndBounds() {
        assertEqual(
            WorkflowSwipePolicy.clampedOffset(dragStartOffset: 0, effectiveTranslationX: 25),
            0,
            "Positive translation past rest must clamp to 0"
        )
        assertEqual(
            WorkflowSwipePolicy.clampedOffset(dragStartOffset: 0, effectiveTranslationX: -40),
            -40,
            "Within reveal range must track 1:1"
        )
        // Overshoot by -50pt past -68 => -68 + (-50 * 0.22) = -79
        assertEqual(
            WorkflowSwipePolicy.clampedOffset(dragStartOffset: 0, effectiveTranslationX: -118),
            -79,
            "Overshoot past maxRevealWidth must apply rubber-band damping"
        )
    }

    static func testVelocityAwareSnapTargetResolution() {
        // Fast flick left opens even at shallow offset
        assertEqual(
            WorkflowSwipePolicy.resolvedTargetOffset(currentOffsetX: -18, effectiveVelocityX: -500),
            -WorkflowSwipePolicy.maxRevealWidth,
            "Fast flick left must snap open"
        )
        // Fast flick right closes even if still past midpoint
        assertEqual(
            WorkflowSwipePolicy.resolvedTargetOffset(currentOffsetX: -52, effectiveVelocityX: 400),
            0,
            "Fast flick right must snap closed"
        )
        // Slow release past 45% threshold opens
        assertEqual(
            WorkflowSwipePolicy.resolvedTargetOffset(currentOffsetX: -35, effectiveVelocityX: -40),
            -WorkflowSwipePolicy.maxRevealWidth,
            "Slow release past 45% must snap open"
        )
        // Slow release before 45% threshold closes
        assertEqual(
            WorkflowSwipePolicy.resolvedTargetOffset(currentOffsetX: -20, effectiveVelocityX: -40),
            0,
            "Slow release before 45% must snap closed"
        )
    }

    static func testDeleteRevealProgressStartsAtZeroWithoutPopIn() {
        assertEqual(WorkflowSwipePolicy.deleteRevealProgress(offsetX: 0), 0, "Closed progress must be 0")
        assertEqual(WorkflowSwipePolicy.deleteRevealProgress(offsetX: -0.6), 0, "Mount threshold must start at opacity 0")
        assertEqual(WorkflowSwipePolicy.deleteRevealProgress(offsetX: -6), 0, "Opacity ramp starts at -6pt")
        assertEqual(WorkflowSwipePolicy.deleteRevealProgress(offsetX: -24), 0.5, "Midpoint opacity should be 0.5")
        assertEqual(WorkflowSwipePolicy.deleteRevealProgress(offsetX: -68), 1.0, "Full reveal opacity should be 1.0")
    }

    static func testScrollDisabledOnlyDuringReorderDrag() {
        assertFalse(WorkflowSwipePolicy.shouldScrollBeDisabled(draggingId: nil), "Scroll must remain enabled when not reordering")
        assertTrue(WorkflowSwipePolicy.shouldScrollBeDisabled(draggingId: "wf_1"), "Scroll disables only during active reorder drag")
    }

    static func testIOS17FallbackAxisLocksVerticalDecisively() {
        assertTrue(
            WorkflowSwipePolicy.resolveFallbackAxis(dx: -5, dy: -12, isRTL: false, canSwipeToClose: false) == .vertical,
            "Vertical drag must lock to .vertical"
        )
        assertTrue(
            WorkflowSwipePolicy.resolveFallbackAxis(dx: 16, dy: 2, isRTL: false, canSwipeToClose: false) == .vertical,
            "Rightward drag on closed row must lock to .vertical so it cannot hijack later"
        )
        assertTrue(
            WorkflowSwipePolicy.resolveFallbackAxis(dx: -16, dy: 2, isRTL: false, canSwipeToClose: false) == .horizontal,
            "Leftward drag must lock to .horizontal"
        )
        assertTrue(
            WorkflowSwipePolicy.resolveFallbackAxis(dx: 16, dy: 2, isRTL: false, canSwipeToClose: true) == .horizontal,
            "Rightward drag on open row must lock to .horizontal"
        )
    }
}
