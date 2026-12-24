import CoreGraphics

/// Pure layout & anchor math for the iOS home-list pull-to-refresh overlay (`AntigravityRefreshControl`).
/// Extracted into a UIKit-free module so continuity and coordinate invariants can be verified directly via `swiftc`.
enum PullRefreshGeometry {
    /// Resolves the signed vertical gap from the top toolbar row (`slotTop`) to the list's real visual top.
    ///
    /// - Positive: pulling down or holding refresh space (`UIRefreshControl` inset).
    /// - Zero: resting at the top of the list.
    /// - Negative: list has scrolled upward past the resting top (`M` tracks 1:1 upward into the top mist).
    ///
    /// Continuity guarantees:
    /// 1. When `signedScrollPull > 0` (active pull or refresh hold), sub-pixel jitter of `signedLargeTitleGap`
    ///    around `0pt` (e.g. `+0.33pt <-> 0.0pt <-> -0.33pt` on iOS 26 large-title nav bars) NEVER collapses
    ///    the refresh slot to `0pt`.
    /// 2. Any positive excess where `signedLargeTitleGap > signedScrollPull` blends out linearly over
    ///    `signedScrollPull in [0, 8]` so crossing `signedScrollPull == 0` during fast upward scrolls
    ///    remains strictly C0-continuous even if `UINavigationBar` layout lags `contentOffset` by a frame.
    /// 3. When `signedScrollPull <= 0` (at rest or scrolling upward), a UIKit-clamped `signedLargeTitleGap == 0`
    ///    never stalls upward dismissal: the negative scroll offset tracks 1:1 upward into the top mist.
    static func resolveSignedSlotGap(
        signedScrollPull: CGFloat,
        signedLargeTitleGap: CGFloat?,
        contentGap: CGFloat
    ) -> CGFloat {
        if let ltGap = signedLargeTitleGap {
            if signedScrollPull > 0 {
                let blend = min(1.0, signedScrollPull / 8.0)
                let positiveBoost = max(0, ltGap - signedScrollPull) * blend
                return signedScrollPull + positiveBoost
            }
            // Ignore sub-pixel / resting nav-bar noise in [-2, 0] while honoring genuine upward travel (< -2pt).
            let effectiveNegLtGap = min(0, ltGap + 2.0)
            return min(signedScrollPull, effectiveNegLtGap)
        }
        return min(signedScrollPull, contentGap)
    }

    /// Computes the top frosted-dissolve corridor height above `slotTopInHost`, staying 2pt clear of
    /// the status bar / Dynamic Island bottom converted into the host view's coordinate space.
    static func computeTopBleed(
        slotTopInHost: CGFloat,
        safeTopInHost: CGFloat,
        maxBleed: CGFloat = 46.0
    ) -> CGFloat {
        let clampedSafeTop = max(0, safeTopInHost)
        let maxSafeBleed = max(0, slotTopInHost - (clampedSafeTop + 2.0))
        return min(max(0, maxBleed), maxSafeBleed)
    }

    /// Base vertical offset of the hovering M center above the list top during `.converging` / `.refreshing`.
    /// Upper bound `38.0` covers `settleReferenceGap * 0.50` across its full `[56, 76]` clamp range (`[28, 38]`).
    static func refreshAnchorAboveList(settleReferenceGap: CGFloat) -> CGFloat {
        min(38.0, max(22.0, settleReferenceGap * 0.50))
    }

    /// Continuous anchor offset above the list top for `.converging`, `.refreshing`, and Reduce Motion.
    /// Strictly C0-continuous at `signedSlotGap == settleReferenceGap` for any `settleReferenceGap`.
    static func resolveRefreshAnchorAboveList(
        signedSlotGap: CGFloat,
        settleReferenceGap: CGFloat
    ) -> CGFloat {
        let baseAnchor = refreshAnchorAboveList(settleReferenceGap: settleReferenceGap)
        let excess = max(0, signedSlotGap - settleReferenceGap)
        return baseAnchor + excess * 0.50
    }

    /// Avoids redundant `UIView.frame` mutations (`contentMode = .redraw` + feather mask relayout)
    /// on sub-pixel KVO jitter while always applying exact transitions into or out of zero-size frames.
    static func shouldUpdateCanvasFrame(
        current: CGRect,
        target: CGRect,
        tolerance: CGFloat = 0.25
    ) -> Bool {
        if (current.height <= 0.5) != (target.height <= 0.5) {
            return true
        }
        if (current.width <= 0.5) != (target.width <= 0.5) {
            return true
        }
        return abs(current.origin.x - target.origin.x) > tolerance
            || abs(current.origin.y - target.origin.y) > tolerance
            || abs(current.size.width - target.size.width) > tolerance
            || abs(current.size.height - target.size.height) > tolerance
    }
}
