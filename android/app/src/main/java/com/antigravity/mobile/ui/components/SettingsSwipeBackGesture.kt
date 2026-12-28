package com.antigravity.mobile.ui.components

import kotlin.math.abs
import kotlin.math.max

/**
 * Axis-locking decision for Settings subpage horizontal swipe-back before drag begins.
 */
internal enum class SettingsSwipeBackLock {
    UNDECIDED,
    LOCK_BACK,
    YIELD
}

internal data class SettingsSwipeBackPolicy(
    val horizontalSlopPx: Float,
    val verticalSlopPx: Float,
    val earlyVerticalSlopPx: Float,
    val oppositeSlopPx: Float,
    val slopeRatio: Float,
    val commitDistanceFraction: Float
)

/**
 * Tuned gesture-gating parameters for Settings subpage swipe-back.
 *
 * Replaces raw Compose `detectHorizontalDragGestures` — whose `TouchSlopDetector(Orientation.Horizontal)`
 * only checks `abs(dx) >= touchSlop` (~8dp) without comparing `abs(dy)`. That is especially
 * destructive on `SettingsSubpage.TIPS`, which hosts an `AndroidView(WebView)`: Compose's
 * `PointerInteropFilter` dispatches `ACTION_MOVE` to the `WebView` during `PointerEventPass.Final`
 * (after `Main`), so vertical scrolling inside `WebView` leaves `Main`-pass changes unconsumed and
 * lets raw horizontal drag detection hijack vertical scrolling on minor thumb arc drift.
 */
internal object SettingsSwipeBackGestureConfig {
    // Standard Compose-scrolled Settings subpages
    const val DEFAULT_HORIZONTAL_SLOP_MULTIPLIER = 2.0f
    const val DEFAULT_HORIZONTAL_SLOP_MIN_DP = 18f
    const val DEFAULT_SLOPE_RATIO = 2.0f

    // WebView-backed vertical reading subpages (TIPS):
    // prioritize Y-axis vertical scrolling and only lock swipe-back on unmistakable X-axis intent.
    const val WEBVIEW_HORIZONTAL_SLOP_MULTIPLIER = 3.0f
    const val WEBVIEW_HORIZONTAL_SLOP_MIN_DP = 24f
    const val WEBVIEW_SLOPE_RATIO = 2.5f

    // Yield immediately once Y travel dominates X travel beyond 75% of touchSlop (~6dp)
    const val EARLY_VERTICAL_SLOP_FACTOR = 0.75f

    // Drag distance fraction (after lock origin) required to commit pop on release
    const val COMMIT_DISTANCE_FRACTION = 0.28f

    // FONT_SIZE bottom slider dock protection boundary
    const val FONT_SIZE_MAX_START_Y_FRACTION = 0.58f
}

internal fun resolveSettingsSwipeBackPolicy(
    page: SettingsSubpage,
    systemTouchSlopPx: Float,
    density: Float
): SettingsSwipeBackPolicy {
    val safeTouchSlop = systemTouchSlopPx.coerceAtLeast(1f)
    val safeDensity = density.coerceAtLeast(0.5f)
    val isWebViewSubpage = page == SettingsSubpage.TIPS
    val horizontalMultiplier = if (isWebViewSubpage) {
        SettingsSwipeBackGestureConfig.WEBVIEW_HORIZONTAL_SLOP_MULTIPLIER
    } else {
        SettingsSwipeBackGestureConfig.DEFAULT_HORIZONTAL_SLOP_MULTIPLIER
    }
    val horizontalMinDp = if (isWebViewSubpage) {
        SettingsSwipeBackGestureConfig.WEBVIEW_HORIZONTAL_SLOP_MIN_DP
    } else {
        SettingsSwipeBackGestureConfig.DEFAULT_HORIZONTAL_SLOP_MIN_DP
    }
    val slopeRatio = if (isWebViewSubpage) {
        SettingsSwipeBackGestureConfig.WEBVIEW_SLOPE_RATIO
    } else {
        SettingsSwipeBackGestureConfig.DEFAULT_SLOPE_RATIO
    }
    return SettingsSwipeBackPolicy(
        horizontalSlopPx = max(safeTouchSlop * horizontalMultiplier, horizontalMinDp * safeDensity),
        verticalSlopPx = safeTouchSlop,
        earlyVerticalSlopPx = safeTouchSlop * SettingsSwipeBackGestureConfig.EARLY_VERTICAL_SLOP_FACTOR,
        oppositeSlopPx = safeTouchSlop,
        slopeRatio = slopeRatio,
        commitDistanceFraction = SettingsSwipeBackGestureConfig.COMMIT_DISTANCE_FRACTION
    )
}

internal fun isSettingsSwipeBackStartAllowed(
    page: SettingsSubpage,
    startY: Float,
    heightPx: Float
): Boolean {
    if (page == SettingsSubpage.FONT_SIZE && heightPx > 0f) {
        return startY < heightPx * SettingsSwipeBackGestureConfig.FONT_SIZE_MAX_START_Y_FRACTION
    }
    return true
}

/**
 * Classifies cumulative pointer displacement from touch-down before swipe-back locks.
 *
 * [signedDx] is positive in the back-swipe direction (rightward in LTR, leftward in RTL).
 *
 * Decision rules:
 * 1. Lock horizontal swipe-back ONLY when [signedDx] >= [policy.horizontalSlopPx] AND
 *    [signedDx] > abs([totalDy]) * [policy.slopeRatio] (clear X-axis intent).
 * 2. Yield immediately to Y-axis scrolling / child views when:
 *    - horizontal drift goes in the opposite direction ([signedDx] <= -[policy.oppositeSlopPx]), OR
 *    - vertical movement hits [policy.verticalSlopPx] without qualifying as X-axis swipe-back, OR
 *    - vertical movement hits [policy.earlyVerticalSlopPx] and dominates horizontal movement
 *      (`absDy >= absDx`).
 * 3. Otherwise stay [SettingsSwipeBackLock.UNDECIDED] so taps and tiny jitter stay untouched.
 */
internal fun classifySettingsSwipeBackLock(
    signedDx: Float,
    totalDy: Float,
    policy: SettingsSwipeBackPolicy
): SettingsSwipeBackLock {
    val absDx = abs(signedDx)
    val absDy = abs(totalDy)

    if (signedDx >= policy.horizontalSlopPx && signedDx > absDy * policy.slopeRatio) {
        return SettingsSwipeBackLock.LOCK_BACK
    }

    if (signedDx <= -policy.oppositeSlopPx) {
        return SettingsSwipeBackLock.YIELD
    }

    if (absDy >= policy.verticalSlopPx) {
        return SettingsSwipeBackLock.YIELD
    }

    if (absDy >= policy.earlyVerticalSlopPx && absDy >= absDx) {
        return SettingsSwipeBackLock.YIELD
    }

    return SettingsSwipeBackLock.UNDECIDED
}

internal fun shouldCommitSettingsSwipeBack(
    dragPx: Float,
    widthPx: Float,
    policy: SettingsSwipeBackPolicy
): Boolean = widthPx > 0f && dragPx > widthPx * policy.commitDistanceFraction
