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

    /// Computes the upward canvas headroom above `slotTopInHost` all the way to the top edge (`y = 0`)
    /// of the host container so the floating M is never clipped or masked in mid-air before reaching
    /// the top edge of the screen.
    static func computeTopBleed(
        slotTopInHost: CGFloat,
        safeTopInHost: CGFloat = 0,
        maxBleed: CGFloat = .greatestFiniteMagnitude
    ) -> CGFloat {
        _ = safeTopInHost
        let available = max(0, slotTopInHost)
        return min(max(0, maxBleed), available)
    }

    /// Whole-logo uniform fade applied ONLY when the user manually scrolls the list upward past the
    /// resting top (`signedSlotGap < 0`). Returns `1.0` for all `signedSlotGap >= 0` so active refresh
    /// and normal upward lift-off never encounter a mid-air opacity curtain.
    static func upwardScrollOpacity(
        signedSlotGap: CGFloat,
        topBleed: CGFloat
    ) -> CGFloat {
        guard signedSlotGap < 0 else { return 1.0 }
        let fadeDistance = max(44.0, topBleed * 0.58)
        let t = min(1.0, max(0.0, -signedSlotGap / fadeDistance))
        let smooth = t * t * (3.0 - 2.0 * t)
        return 1.0 - smooth
    }

    /// Continuous upward float distance during `.completing` exit. Always exceeds the open refresh slot
    /// height by a generous margin so the M keeps floating upward smoothly even after UIKit collapses
    /// the refresh inset back to `0pt`, dissolving cleanly without stalling at the nav bar edge.
    static func resolveExitLiftDistance(signedSlotGap: CGFloat) -> CGFloat {
        let base = max(96.0, max(0, signedSlotGap) + 46.0)
        return min(128.0, base)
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
