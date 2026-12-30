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

private func assertEqual<T: Equatable>(_ actual: T, _ expected: T, _ message: String, line: UInt = #line) {
    if actual != expected {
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

private struct MockTemplate: Equatable {
    let id: String
    let title: String
    let inQuickMenu: Bool
}

@main
enum WorkflowSwipePolicyTests {
    static func main() {
        testTouchReceiveFiltersHeadersGapsScrollingAndEditHandles()
        testVerticalAndDiagonalThumbScrollNeverClaimsHorizontalPan()
        testRightwardSwipeOnClosedRowIsRejected()
        testLeftwardOpenAndRightwardCloseAcceptedInLTR()
        testRTLSymmetryForOpenAndClose()
        testEditHandleZoneAndActiveReorderBlockHorizontalPan()
        testSimultaneousRecognitionAllowsSwiftUIResponderButNotScrollOrTap()
        testRubberBandClampingAndBounds()
        testVelocityAwareSnapTargetResolution()
        testDeleteRevealProgressStartsAtZeroWithoutPopIn()
        testScrollDisabledOnlyDuringReorderDrag()
        testDelegateGuardFailsClosedWhenScrollViewOrAnchorMissing()
        testUpsertPrependsNewItemsToTopOfTargetSectionAndKeepsEditsInPlace()
        print("WorkflowSwipePolicyTests passed")
    }

    static func testTouchReceiveFiltersHeadersGapsScrollingAndEditHandles() {
        let frames: [String: CGRect] = [
            "quick_1": CGRect(x: 16, y: 60, width: 360, height: 68),
            "more_1": CGRect(x: 16, y: 180, width: 360, height: 68),
        ]

        // Touch in section header / gap returns nil
        assertTrue(
            WorkflowSwipePolicy.shouldReceiveTouch(
                point: CGPoint(x: 120, y: 24),
                rowFrames: frames,
                isRTL: false,
                isEditing: false,
                isDraggingReorder: false,
                isScrollViewDragging: false,
                isScrollViewDecelerating: false
            ) == nil,
            "Header touch must not activate row swipe"
        )
        assertTrue(
            WorkflowSwipePolicy.shouldReceiveTouch(
                point: CGPoint(x: 120, y: 150),
                rowFrames: frames,
                isRTL: false,
                isEditing: false,
                isDraggingReorder: false,
                isScrollViewDragging: false,
                isScrollViewDecelerating: false
            ) == nil,
            "Inter-section gap touch must not activate row swipe"
        )

        // Touch on a row in idle state hits that row
        let hit = WorkflowSwipePolicy.shouldReceiveTouch(
            point: CGPoint(x: 180, y: 205),
            rowFrames: frames,
            isRTL: false,
            isEditing: false,
            isDraggingReorder: false,
            isScrollViewDragging: false,
            isScrollViewDecelerating: false
        )
        assertEqual(hit?.id, "more_1", "Row body touch must hit matching row")

        // Active scroll or deceleration rejects touch immediately
        assertTrue(
            WorkflowSwipePolicy.shouldReceiveTouch(
                point: CGPoint(x: 180, y: 205),
                rowFrames: frames,
                isRTL: false,
                isEditing: false,
                isDraggingReorder: false,
                isScrollViewDragging: true,
                isScrollViewDecelerating: false
            ) == nil,
            "Dragging scroll view must reject row swipe touch"
        )
        assertTrue(
            WorkflowSwipePolicy.shouldReceiveTouch(
                point: CGPoint(x: 180, y: 205),
                rowFrames: frames,
                isRTL: false,
                isEditing: false,
                isDraggingReorder: false,
                isScrollViewDragging: false,
                isScrollViewDecelerating: true
            ) == nil,
            "Decelerating scroll view must reject row swipe touch"
        )

        // Edit-mode handle zone rejected in LTR (leading left edge) and RTL (leading right edge)
        assertTrue(
            WorkflowSwipePolicy.shouldReceiveTouch(
                point: CGPoint(x: 34, y: 205),
                rowFrames: frames,
                isRTL: false,
                isEditing: true,
                isDraggingReorder: false,
                isScrollViewDragging: false,
                isScrollViewDecelerating: false
            ) == nil,
            "LTR edit-mode drag handle zone must reject horizontal swipe"
        )
        assertEqual(
            WorkflowSwipePolicy.shouldReceiveTouch(
                point: CGPoint(x: 200, y: 205),
                rowFrames: frames,
                isRTL: false,
                isEditing: true,
                isDraggingReorder: false,
                isScrollViewDragging: false,
                isScrollViewDecelerating: false
            )?.id,
            "more_1",
            "LTR edit-mode card body outside handle must still receive swipe"
        )
        assertTrue(
            WorkflowSwipePolicy.shouldReceiveTouch(
                point: CGPoint(x: 350, y: 205),
                rowFrames: frames,
                isRTL: true,
                isEditing: true,
                isDraggingReorder: false,
                isScrollViewDragging: false,
                isScrollViewDecelerating: false
            ) == nil,
            "RTL edit-mode drag handle zone on right edge must reject horizontal swipe"
        )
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

        // Active scroll view dragging/decelerating must reject even horizontal velocity
        assertFalse(
            WorkflowSwipePolicy.shouldBeginHorizontalPan(
                velocity: CGPoint(x: -400, y: 0),
                translation: CGPoint(x: -20, y: 0),
                isRTL: false,
                isEditing: false,
                isInEditHandleZone: false,
                isDragging: false,
                canSwipeToClose: false,
                isScrollViewDragging: true
            ),
            "Horizontal swipe must not begin while UIScrollView is dragging"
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

    static func testSimultaneousRecognitionAllowsSwiftUIResponderButNotScrollOrTap() {
        assertFalse(
            WorkflowSwipePolicy.shouldRecognizeSimultaneously(isOtherPanGesture: true, isOtherTapGesture: false),
            "Must never recognize simultaneously with UIScrollView or sheet UIPanGestureRecognizer"
        )
        assertFalse(
            WorkflowSwipePolicy.shouldRecognizeSimultaneously(isOtherPanGesture: false, isOtherTapGesture: true),
            "Must never recognize simultaneously with UITapGestureRecognizer"
        )
        assertTrue(
            WorkflowSwipePolicy.shouldRecognizeSimultaneously(isOtherPanGesture: false, isOtherTapGesture: false),
            "Must allow SwiftUI internal responder recognizers (e.g. UIKitResponderGestureRecognizer on iOS 26/27)"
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
        assertFalse(
            WorkflowSwipePolicy.shouldScrollBeDisabled(draggingId: nil, isReorderGestureActive: false),
            "Scroll must remain enabled when not reordering"
        )
        assertFalse(
            WorkflowSwipePolicy.shouldScrollBeDisabled(draggingId: nil, isReorderGestureActive: true),
            "Scroll must remain enabled without an active dragged row"
        )
        assertFalse(
            WorkflowSwipePolicy.shouldScrollBeDisabled(draggingId: "wf_1", isReorderGestureActive: false),
            "Stale draggingId after gesture cancellation must NEVER disable vertical scrolling"
        )
        assertTrue(
            WorkflowSwipePolicy.shouldScrollBeDisabled(draggingId: "wf_1", isReorderGestureActive: true),
            "Scroll disables only while both draggingId and active reorder gesture are live"
        )
    }

    static func testDelegateGuardFailsClosedWhenScrollViewOrAnchorMissing() {
        assertFalse(
            WorkflowSwipePolicy.shouldAllowDelegateAction(isOwnedSwipePan: true, hasScrollView: true, hasAnchorView: false),
            "Owned swipePan must fail closed when anchorView is nil so it never hijacks vertical scroll"
        )
        assertFalse(
            WorkflowSwipePolicy.shouldAllowDelegateAction(isOwnedSwipePan: true, hasScrollView: false, hasAnchorView: true),
            "Owned swipePan must fail closed when scrollView is nil"
        )
        assertFalse(
            WorkflowSwipePolicy.shouldAllowDelegateAction(isOwnedSwipePan: true, hasScrollView: false, hasAnchorView: false),
            "Owned swipePan must fail closed when both references are nil"
        )
        assertTrue(
            WorkflowSwipePolicy.shouldAllowDelegateAction(isOwnedSwipePan: true, hasScrollView: true, hasAnchorView: true),
            "Owned swipePan proceeds only when both scrollView and anchorView are attached"
        )
        assertTrue(
            WorkflowSwipePolicy.shouldAllowDelegateAction(isOwnedSwipePan: false, hasScrollView: false, hasAnchorView: false),
            "Unrelated recognizers must not be rejected by swipePan delegate guard"
        )
    }

    static func testUpsertPrependsNewItemsToTopOfTargetSectionAndKeepsEditsInPlace() {
        let initial = [
            MockTemplate(id: "q1", title: "Quick 1", inQuickMenu: true),
            MockTemplate(id: "q2", title: "Quick 2", inQuickMenu: true),
            MockTemplate(id: "b1", title: "Builtin 1", inQuickMenu: false),
            MockTemplate(id: "b2", title: "Builtin 2", inQuickMenu: false),
        ]

        // New non-quick item must land at the TOP of the "More" section (right after quick items, before built-ins)
        let afterNewMore = WorkflowSwipePolicy.upserted(
            initial,
            item: MockTemplate(id: "new_more", title: "Custom More", inQuickMenu: false),
            id: \.id,
            inQuickMenu: \.inQuickMenu
        )
        assertEqual(
            afterNewMore.map(\.id),
            ["q1", "q2", "new_more", "b1", "b2"],
            "Newly created non-quick template must appear at the top of More Templates"
        )

        // New quick-menu item must land at index 0 (very top of Quick Menu)
        let afterNewQuick = WorkflowSwipePolicy.upserted(
            initial,
            item: MockTemplate(id: "new_quick", title: "Custom Quick", inQuickMenu: true),
            id: \.id,
            inQuickMenu: \.inQuickMenu
        )
        assertEqual(
            afterNewQuick.map(\.id),
            ["new_quick", "q1", "q2", "b1", "b2"],
            "Newly created quick-menu template must appear at the top of Quick Menu"
        )

        // Editing an existing item keeps its relative position
        let afterEdit = WorkflowSwipePolicy.upserted(
            afterNewMore,
            item: MockTemplate(id: "b1", title: "Builtin 1 Edited", inQuickMenu: false),
            id: \.id,
            inQuickMenu: \.inQuickMenu
        )
        assertEqual(
            afterEdit.map(\.id),
            ["q1", "q2", "new_more", "b1", "b2"],
            "Editing an existing template must keep its position"
        )
        assertEqual(afterEdit[3].title, "Builtin 1 Edited", "Edited fields must be updated")
    }
}
