import CoreGraphics
import Foundation

/// Pure gesture arbitration and swipe-physics policy for `WorkflowTemplateSheet` rows.
/// Keeping the math and axis-gating decisions free of UIKit/SwiftUI allows standalone unit testing.
enum WorkflowSwipePolicy {
    static let maxRevealWidth: CGFloat = 68
    static let rubberBandFactor: CGFloat = 0.22
    static let horizontalAxisRatio: CGFloat = 1.4
    static let openVelocityThreshold: CGFloat = -420
    static let closeVelocityThreshold: CGFloat = 320
    static let openOffsetRatio: CGFloat = 0.45
    static let editHandleExclusionWidth: CGFloat = 48

    enum FallbackAxisLock: Equatable {
        case undecided
        case horizontal
        case vertical
    }

    /// Converts physical screen-space horizontal delta/velocity into layout-direction space where
    /// negative values always reveal the trailing delete action and positive values close it.
    static func effectiveHorizontalDelta(_ rawDelta: CGFloat, isRTL: Bool) -> CGFloat {
        isRTL ? -rawDelta : rawDelta
    }

    /// Vertical scrolling must NEVER be disabled by horizontal swipe tracking; only an active
    /// edit-mode reorder drag (`draggingId != nil`) may temporarily disable scroll.
    static func shouldScrollBeDisabled(draggingId: String?) -> Bool {
        draggingId != nil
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
        canSwipeToClose: Bool
    ) -> Bool {
        guard !isDragging else { return false }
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

    /// Axis lock helper for the iOS 17 `DragGesture` fallback (iOS 18+ uses `UIPanGestureRecognizer`).
    /// Locks decisively to `.vertical` as soon as vertical intent or invalid closing direction is detected
    /// so vertical thumb scrolling never flips into horizontal swipe mid-stroke.
    static func resolveFallbackAxis(
        dx: CGFloat,
        dy: CGFloat,
        isRTL: Bool,
        canSwipeToClose: Bool
    ) -> FallbackAxisLock {
        let absDX = abs(dx)
        let absDY = abs(dy)
        let effectiveDX = effectiveHorizontalDelta(dx, isRTL: isRTL)

        if absDX > 10 && absDX > absDY * horizontalAxisRatio {
            if effectiveDX < 0 || canSwipeToClose {
                return .horizontal
            }
            return .vertical
        }
        if absDY > 8 || absDX > 14 {
            return .vertical
        }
        return .undecided
    }
}
