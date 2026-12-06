package com.antigravity.mobile.ui.screen

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.delay

/**
 * Reference-counted guard for overlapping programmatic `LazyColumn` scroll coroutines.
 *
 * Replacing a single shared `Boolean` with an active-claim depth prevents concurrent scroll
 * producers (multi-stage adaptive scroll, IME inset tracking, viewport-resize anchoring,
 * streaming follow, turn jumps) from clearing the guard prematurely while a sibling scroll
 * is still in flight, and ensures cancelled coroutines always release their own claim
 * synchronously without leaking a stuck flag.
 */
internal class ProgrammaticScrollGuard {
    private var activeDepth by mutableIntStateOf(0)

    val depth: Int
        get() = activeDepth

    val isActive: Boolean
        get() = activeDepth > 0

    suspend fun <T> run(settleDelayMs: Long = 0L, block: suspend () -> T): T {
        activeDepth += 1
        try {
            return block()
        } finally {
            try {
                if (settleDelayMs > 0L) {
                    delay(settleDelayMs)
                }
            } finally {
                activeDepth = (activeDepth - 1).coerceAtLeast(0)
            }
        }
    }
}

/**
 * Determines whether a `PullToRefreshBox` viewport height reduction should launch a bottom-anchoring
 * scroll, suppressing duplicate work during frames already handled by `WindowInsets.ime` tracking.
 */
internal fun shouldTriggerViewportShrinkScroll(
    lastMeasuredHeightPx: Int,
    newHeightPx: Int,
    nowUptimeMs: Long,
    lastImeIncreaseUptimeMs: Long,
    imeCoalesceWindowMs: Long = 160L,
    minShrinkDeltaPx: Int = 2
): Boolean {
    if (lastMeasuredHeightPx <= 0 || newHeightPx <= 0) return false
    if (newHeightPx >= lastMeasuredHeightPx - minShrinkDeltaPx) return false
    if (lastImeIncreaseUptimeMs > 0L && (nowUptimeMs - lastImeIncreaseUptimeMs) in 0L until imeCoalesceWindowMs) {
        return false
    }
    return true
}

/**
 * Keyboard auto-dismissal is permitted ONLY on genuine user touch drags (e.g. `DragInteraction.Start`
 * from `LazyListState.interactionSource`), never from generic `LazyListState.isScrollInProgress`
 * transitions that can be caused by programmatic scrolls or layout relayouts.
 */
internal fun shouldDismissKeyboardOnListDrag(
    isUserDragStart: Boolean,
    isImeVisible: Boolean,
    isInputFocused: Boolean
): Boolean = isUserDragStart && (isImeVisible || isInputFocused)

/**
 * Determines whether an input-focus / IME visibility transition represents a newly opened composer
 * state that should anchor the chat list to the bottom.
 *
 * Explicitly returns `false` when `isInputFocused` transitions `true -> false` while `isImeVisible`
 * is still `true` (e.g. immediately after tapping Send -> `dismissKeyboard()`), preventing a
 * competing adaptive scroll from firing while the keyboard is actively dismissing. Keyboard hide
 * settlement is handled in a single place by the `WindowInsets.ime` `delta < 0` settle job.
 */
internal fun shouldTriggerFocusImeOpenScroll(
    prevInputFocused: Boolean,
    isInputFocused: Boolean,
    prevImeVisible: Boolean,
    isImeVisible: Boolean
): Boolean {
    val focusOpened = !prevInputFocused && isInputFocused
    val imeOpened = !prevImeVisible && isImeVisible
    return focusOpened || imeOpened
}

/**
 * Returns `true` when the chat `LazyColumn` actually needs a bottom-anchoring scroll:
 * either more content lies below the viewport (`canScrollForward`) or collapsing a bottom card /
 * dismissing the keyboard left a trailing blank gap below the last item while earlier items remain
 * scrolled off the top (`canScrollBackward && lastItemBottomPx < viewportEndPx - gapTolerancePx`).
 */
internal fun needsChatBottomAnchor(
    canScrollForward: Boolean,
    canScrollBackward: Boolean,
    lastItemBottomPx: Float,
    viewportEndPx: Float,
    gapTolerancePx: Float = 4f
): Boolean {
    if (canScrollForward) return true
    return canScrollBackward && lastItemBottomPx < (viewportEndPx - gapTolerancePx)
}
