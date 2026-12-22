package com.antigravity.mobile.ui.util

import androidx.compose.ui.focus.FocusRequester

/**
 * Safely invokes [FocusRequester.requestFocus] without crashing when the target composable
 * is not currently attached to the composition tree (for example, when the inline
 * BasicTextField is swapped out by the WeChat hold-to-talk bar or read-only subagent bar,
 * or during rapid screen/dialog dismissal).
 */
internal fun FocusRequester.requestFocusSafely(): Boolean =
    try {
        requestFocus()
        true
    } catch (_: IllegalStateException) {
        false
    } catch (_: Exception) {
        false
    }
