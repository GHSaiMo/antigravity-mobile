import CoreGraphics
import Foundation

/// Pure gesture arbitration, swipe-physics, and ordering policy for `WorkflowTemplateSheet`.
/// Keeping the math and policy decisions free of UIKit/SwiftUI allows standalone unit testing.
enum WorkflowSwipePolicy {
    static let maxRevealWidth: CGFloat = 68
    static let rubberBandFactor: CGFloat = 0.22
    static let horizontalAxisRatio: CGFloat = 1.4
    static let openVelocityThreshold: CGFloat = -420
    static let closeVelocityThreshold: CGFloat = 320
    static let openOffsetRatio: CGFloat = 0.45
    static let editHandleExclusionWidth: CGFloat = 48
    static let postSwipeTapSuppressionWindow: TimeInterval = 0.16

    /// Converts physical screen-space horizontal delta/velocity into layout-direction space where
    /// negative values always reveal the trailing delete action and positive values close it.
    static func effectiveHorizontalDelta(_ rawDelta: CGFloat, isRTL: Bool) -> CGFloat {
        isRTL ? -rawDelta : rawDelta
    }

    /// Vertical scrolling must NEVER be disabled by horizontal swipe tracking or stale drag state;
    /// only an actively-held edit-mode reorder drag (`draggingId != nil && isReorderGestureActive`)
    /// may temporarily disable scroll.
    static func shouldScrollBeDisabled(draggingId: String?, isReorderGestureActive: Bool = true) -> Bool {
        draggingId != nil && isReorderGestureActive
    }

    /// Fail-closed delegate guard for the scroll-attached `UIPanGestureRecognizer`.
    /// When `isOwnedSwipePan` is true (`gestureRecognizer === swipePan`), missing `scrollView` or
    /// `anchorView` references MUST return `false` so an unattached/partially detached recognizer
    /// can never hijack `UIScrollView.panGestureRecognizer` and freeze vertical scrolling.
    static func shouldAllowDelegateAction(
        isOwnedSwipePan: Bool,
        hasScrollView: Bool,
        hasAnchorView: Bool
    ) -> Bool {
        guard isOwnedSwipePan else { return true }
        return hasScrollView && hasAnchorView
    }

    /// Returns the row identifier whose content-space frame contains `point`, or `nil` when the
    /// touch landed on headers, banners, gaps, or footers.
    static func hitTestRow(at point: CGPoint, in rowFrames: [String: CGRect]) -> (id: String, frame: CGRect)? {
        for (id, frame) in rowFrames {
            if frame.contains(point) {
                return (id, frame)
            }
        }
        return nil
    }

    /// Checks whether a touch inside a row lies on the leading edit-mode reorder handle (`≡`).
    static func isInEditHandleZone(
        pointX: CGFloat,
        rowFrame: CGRect,
        isRTL: Bool,
        handleWidth: CGFloat = editHandleExclusionWidth
    ) -> Bool {
        guard rowFrame.width > 0 else { return false }
        let localX = pointX - rowFrame.minX
        if isRTL {
            return localX >= rowFrame.width - (handleWidth + 16) && localX <= rowFrame.width
        }
        return localX >= 0 && localX <= handleWidth
    }

    /// Touch-down filter (`shouldReceive`) for the single `UIScrollView`-attached swipe pan gesture.
    /// Rejects touches outside row cards, during active scroll/deceleration, during edit reorder,
    /// or inside the edit-mode drag handle zone so UIKit ignores the gesture with zero latency.
    static func shouldReceiveTouch(
        point: CGPoint,
        rowFrames: [String: CGRect],
        isRTL: Bool,
        isEditing: Bool,
        isDraggingReorder: Bool,
        isScrollViewDragging: Bool,
        isScrollViewDecelerating: Bool
    ) -> (id: String, frame: CGRect)? {
        guard !isDraggingReorder, !isScrollViewDragging, !isScrollViewDecelerating else {
            return nil
        }
        guard let hit = hitTestRow(at: point, in: rowFrames) else {
            return nil
        }
        if isEditing && isInEditHandleZone(pointX: point.x, rowFrame: hit.frame, isRTL: isRTL) {
            return nil
        }
        return hit
    }

    /// Direction-gated decision for `UIPanGestureRecognizer.gestureRecognizerShouldBegin`.
    /// Vertical and steep-diagonal thumb scrolls fail immediately so `UIScrollView` runs natively.
    static func shouldBeginHorizontalPan(
        velocity: CGPoint,
        translation: CGPoint,
        isRTL: Bool,
        isEditing: Bool,
        isInEditHandleZone: Bool,
        isDragging: Bool,
        canSwipeToClose: Bool,
        isScrollViewDragging: Bool = false,
        isScrollViewDecelerating: Bool = false
    ) -> Bool {
        guard !isDragging, !isScrollViewDragging, !isScrollViewDecelerating else { return false }
        if isEditing && isInEditHandleZone {
            return false
        }

        let absVX = abs(velocity.x)
        let absVY = abs(velocity.y)
        let isHorizontal: Bool
        let effectiveDir: CGFloat

        if absVX > 10 || absVY > 10 {
            isHorizontal = absVX > absVY * horizontalAxisRatio
            effectiveDir = effectiveHorizontalDelta(velocity.x, isRTL: isRTL)
        } else {
            let absTX = abs(translation.x)
            let absTY = abs(translation.y)
            isHorizontal = absTX > absTY * horizontalAxisRatio && absTX > 4
            effectiveDir = effectiveHorizontalDelta(translation.x, isRTL: isRTL)
        }

        guard isHorizontal else { return false }

        // Positive effective direction moves toward closed (rightward in LTR, leftward in RTL).
        // Ignore when the row is already closed so slight rightward drift never hijacks touches.
        if effectiveDir > 0 && !canSwipeToClose {
            return false
        }
        return true
    }

    /// Simultaneous-recognition contract for the scroll-attached row swipe pan recognizer:
    /// - Never recognize simultaneously with any `UIPanGestureRecognizer` (scroll view pan or
    ///   sheet pull-to-dismiss pan) or `UITapGestureRecognizer`.
    /// - Allow SwiftUI's internal touch/responder recognizers (notably iOS 26/27
    ///   `UIKitResponderGestureRecognizer`) so touch-down never blocks horizontal swipe.
    static func shouldRecognizeSimultaneously(
        isOtherPanGesture: Bool,
        isOtherTapGesture: Bool
    ) -> Bool {
        if isOtherPanGesture || isOtherTapGesture {
            return false
        }
        return true
    }

    /// Computes smooth continuous row offset during drag with rubber-band damping past full reveal.
    static func clampedOffset(
        dragStartOffset: CGFloat,
        effectiveTranslationX: CGFloat,
        maxRevealWidth: CGFloat = maxRevealWidth
    ) -> CGFloat {
        let raw = dragStartOffset + effectiveTranslationX
        if raw > 0 {
            return 0
        }
        if raw < -maxRevealWidth {
            return -maxRevealWidth + (raw + maxRevealWidth) * rubberBandFactor
        }
        return raw
    }

    /// Resolves final resting offset (`-maxRevealWidth` or `0`) when the pan ends or cancels.
    static func resolvedTargetOffset(
        currentOffsetX: CGFloat,
        effectiveVelocityX: CGFloat,
        maxRevealWidth: CGFloat = maxRevealWidth
    ) -> CGFloat {
        if effectiveVelocityX < openVelocityThreshold {
            return -maxRevealWidth
        }
        if effectiveVelocityX > closeVelocityThreshold {
            return 0
        }
        return currentOffsetX < -maxRevealWidth * openOffsetRatio ? -maxRevealWidth : 0
    }

    /// Smooth fade/scale progress `[0, 1]` for the trailing circular delete button.
    static func deleteRevealProgress(offsetX: CGFloat) -> CGFloat {
        min(1, max(0, (-offsetX - 6) / 36))
    }

    /// Inserts a newly created template at the top of its target section (`inQuickMenu` or "More"),
    /// while updating an existing template in place and keeping sections cleanly partitioned.
    static func upserted<Item>(
        _ list: [Item],
        item: Item,
        id: (Item) -> String,
        inQuickMenu: (Item) -> Bool
    ) -> [Item] {
        var next = list
        if let idx = next.firstIndex(where: { id($0) == id(item) }) {
            next[idx] = item
        } else {
            next.insert(item, at: 0)
        }
        let quick = next.filter(inQuickMenu)
        let more = next.filter { !inQuickMenu($0) }
        return quick + more
    }
}
