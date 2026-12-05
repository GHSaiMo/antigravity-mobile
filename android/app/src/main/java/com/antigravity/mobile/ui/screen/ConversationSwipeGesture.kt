package com.antigravity.mobile.ui.screen

import kotlin.math.abs
import kotlin.math.max
import kotlin.math.min

/**
 * Tuned gesture-gating and settle parameters for Android conversation list horizontal swipes.
 *
 * Replaces raw Compose `Modifier.draggable(Orientation.Horizontal)` — whose `TouchSlopDetector`
 * only checks `abs(dx) >= touchSlop` (~8dp) without comparing `abs(dy)` — so vertical scrolling
 * with natural thumb arc never hijacks card reveal actions or the left-edge workspace drawer.
 */
internal object ConversationSwipeGestureConfig {
    /** Minimum horizontal travel multiplier over the platform touchSlop before locking a swipe. */
    const val HORIZONTAL_SLOP_MULTIPLIER = 1.5f

    /** Absolute floor (dp) for horizontal activation distance before a card begins moving. */
    const val HORIZONTAL_SLOP_MIN_DP = 16f

    /** Required `abs(dx) / abs(dy)` ratio (~30 deg cone) to lock card horizontal swipe. */
    const val CARD_SLOPE_RATIO = 1.75f

    /** Required `dx / abs(dy)` ratio (~32 deg cone) to trigger the left-edge workspace drawer. */
    const val EDGE_DRAWER_SLOPE_RATIO = 1.6f

    /** Density-independent horizontal fling speed (dp/s) required to snap-open an action tray. */
    const val FLING_VELOCITY_DP_PER_SEC = 600f

    /** Minimum revealed offset (dp) required before a fling velocity may snap-open the tray. */
    const val FLING_MIN_OFFSET_DP = 24f

    /** Cap for narrow trays (e.g. embedded branch child rows) so flings stay reachable. */
    const val FLING_MIN_REVEAL_FRACTION = 0.35f

    /** Slow-drag reveal fraction required to snap-open from closed state. */
    const val OPEN_DISTANCE_FRACTION = 0.55f

    /** Pull-back fraction from an already-open tray required to snap-closed on slow release. */
    const val CLOSE_DISTANCE_FRACTION = 0.35f

    /** Minimum fraction of a tray width to treat a gesture as starting from an open side. */
    const val OPEN_STATE_THRESHOLD_FRACTION = 0.25f
}

internal enum class SwipeDirectionLock {
    UNDECIDED,
    LOCK_HORIZONTAL,
    YIELD_VERTICAL
}

internal fun computeSwipeHorizontalSlopPx(
    systemTouchSlopPx: Float,
    density: Float
): Float {
    val minSlopPx = ConversationSwipeGestureConfig.HORIZONTAL_SLOP_MIN_DP * density
    return max(systemTouchSlopPx * ConversationSwipeGestureConfig.HORIZONTAL_SLOP_MULTIPLIER, minSlopPx)
}

/**
 * Classifies cumulative pointer motion before drag lock:
 * - Locks horizontal only when `abs(totalDx) >= horizontalSlopPx` AND `abs(totalDx) > abs(totalDy) * slopeRatio`.
 * - Yields immediately once vertical travel hits `verticalSlopPx` (or when horizontal travel goes
 *   into a disallowed direction), handing the entire touch sequence back to parent `LazyColumn`.
 */
internal fun classifySwipeDirectionLock(
    totalDx: Float,
    totalDy: Float,
    horizontalSlopPx: Float,
    verticalSlopPx: Float,
    canSwipeRight: Boolean,
    canSwipeLeft: Boolean,
    slopeRatio: Float = ConversationSwipeGestureConfig.CARD_SLOPE_RATIO
): SwipeDirectionLock {
    val absDx = abs(totalDx)
    val absDy = abs(totalDy)

    if (absDx >= horizontalSlopPx && absDx > absDy * slopeRatio) {
        val directionAllowed = if (totalDx > 0f) canSwipeRight else canSwipeLeft
        return if (directionAllowed) {
            SwipeDirectionLock.LOCK_HORIZONTAL
        } else {
            SwipeDirectionLock.YIELD_VERTICAL
        }
    }

    if (absDy >= verticalSlopPx) {
        return SwipeDirectionLock.YIELD_VERTICAL
    }

    return SwipeDirectionLock.UNDECIDED
}

/**
 * Clamps horizontal drag range for a single gesture so closing an already-open side tray stops at
 * `0f` and never overshoots across zero to accidentally expose the opposite side's actions.
 */
internal fun resolveConversationSwipeDragBounds(
    startOffsetPx: Float,
    canPin: Boolean,
    maxLeftRevealPx: Float,
    maxRightRevealPx: Float
): Pair<Float, Float> {
    val effectiveLeftMax = if (canPin) maxLeftRevealPx.coerceAtLeast(0f) else 0f
    val effectiveRightMax = maxRightRevealPx.coerceAtLeast(0f)

    val startedLeftOpen = effectiveLeftMax > 0f &&
        startOffsetPx >= effectiveLeftMax * ConversationSwipeGestureConfig.OPEN_STATE_THRESHOLD_FRACTION
    val startedRightOpen = effectiveRightMax > 0f &&
        startOffsetPx <= -effectiveRightMax * ConversationSwipeGestureConfig.OPEN_STATE_THRESHOLD_FRACTION

    return when {
        startedLeftOpen -> 0f to effectiveLeftMax
        startedRightOpen -> -effectiveRightMax to 0f
        else -> -effectiveRightMax to effectiveLeftMax
    }
}

/**
 * Resolves the final resting offset (`-maxRightRevealPx`, `0f`, or `maxLeftRevealPx`) on pointer up.
 * Enforces DPI-scaled fling velocity, minimum reveal travel for flings, and zero-crossing protection.
 */
internal fun resolveConversationSwipeTargetOffset(
    startOffsetPx: Float,
    currentOffsetPx: Float,
    velocityPxPerSec: Float,
    canPin: Boolean,
    maxLeftRevealPx: Float,
    maxRightRevealPx: Float,
    density: Float
): Float {
    val effectiveLeftMax = if (canPin) maxLeftRevealPx.coerceAtLeast(0f) else 0f
    val effectiveRightMax = maxRightRevealPx.coerceAtLeast(0f)
    val flingVelocityPx = ConversationSwipeGestureConfig.FLING_VELOCITY_DP_PER_SEC * density
    val flingMinOffsetPx = ConversationSwipeGestureConfig.FLING_MIN_OFFSET_DP * density

    val startedLeftOpen = effectiveLeftMax > 0f &&
        startOffsetPx >= effectiveLeftMax * ConversationSwipeGestureConfig.OPEN_STATE_THRESHOLD_FRACTION
    if (startedLeftOpen) {
        val stayOpenThreshold = effectiveLeftMax * (1f - ConversationSwipeGestureConfig.CLOSE_DISTANCE_FRACTION)
        val shouldClose = velocityPxPerSec <= -flingVelocityPx || currentOffsetPx < stayOpenThreshold
        return if (shouldClose) 0f else effectiveLeftMax
    }

    val startedRightOpen = effectiveRightMax > 0f &&
        startOffsetPx <= -effectiveRightMax * ConversationSwipeGestureConfig.OPEN_STATE_THRESHOLD_FRACTION
    if (startedRightOpen) {
        val stayOpenThreshold = -effectiveRightMax * (1f - ConversationSwipeGestureConfig.CLOSE_DISTANCE_FRACTION)
        val shouldClose = velocityPxPerSec >= flingVelocityPx || currentOffsetPx > stayOpenThreshold
        return if (shouldClose) 0f else -effectiveRightMax
    }

    if (currentOffsetPx < 0f && effectiveRightMax > 0f) {
        val minRightFlingOffset = min(
            flingMinOffsetPx,
            effectiveRightMax * ConversationSwipeGestureConfig.FLING_MIN_REVEAL_FRACTION
        )
        val openedByDistance = currentOffsetPx <= -effectiveRightMax * ConversationSwipeGestureConfig.OPEN_DISTANCE_FRACTION
        val openedByFling = velocityPxPerSec <= -flingVelocityPx && currentOffsetPx <= -minRightFlingOffset
        return if (openedByDistance || openedByFling) -effectiveRightMax else 0f
    }

    if (currentOffsetPx > 0f && effectiveLeftMax > 0f) {
        val minLeftFlingOffset = min(
            flingMinOffsetPx,
            effectiveLeftMax * ConversationSwipeGestureConfig.FLING_MIN_REVEAL_FRACTION
        )
        val openedByDistance = currentOffsetPx >= effectiveLeftMax * ConversationSwipeGestureConfig.OPEN_DISTANCE_FRACTION
        val openedByFling = velocityPxPerSec >= flingVelocityPx && currentOffsetPx >= minLeftFlingOffset
        return if (openedByDistance || openedByFling) effectiveLeftMax else 0f
    }

    return 0f
}
