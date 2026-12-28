package com.antigravity.mobile.ui.util

import androidx.compose.runtime.staticCompositionLocalOf

/**
 * Lightweight Activity-scoped coordinator bridging Compose in-window overlays (`SettingsSheet`,
 * `ChatScreen`, `ConversationListScreen`) with `MainActivity.dispatchKeyEvent`.
 *
 * Separate Android `Window`s (`ModalBottomSheet`, `AlertDialog`, `Dialog`) receive their own key
 * events directly and never reach `MainActivity.dispatchKeyEvent`; this coordinator strictly tracks
 * in-window Compose overlays so global shortcuts do not leak behind them and `Esc` peels one
 * topmost layer at a time (including across tablet split panes) without touching `InteractionCard`
 * approvals or popping `ChatScreen`.
 */
class HardwareKeyboardCoordinator {
    internal var settingsEscapeHandler: (() -> Boolean)? = null
    internal var chatEscapeHandler: (() -> Boolean)? = null
    internal var chatHasDismissibleEscapeTarget: (() -> Boolean)? = null
    internal var chatOverlayBlockingProvider: (() -> Boolean)? = null
    internal var chatComposingOrGraceProvider: ((Long) -> Boolean)? = null
    internal var homeEscapeHandler: (() -> Boolean)? = null
    internal var homeOverlayBlockingProvider: (() -> Boolean)? = null

    fun isAnyChildOverlayBlockingGlobal(): Boolean {
        return (chatOverlayBlockingProvider?.invoke() == true) ||
            (homeOverlayBlockingProvider?.invoke() == true)
    }

    fun isActiveComposerComposingOrGrace(nowUptimeMs: Long): Boolean {
        return chatComposingOrGraceProvider?.invoke(nowUptimeMs) == true
    }

    fun handleInWindowEscape(): Boolean {
        settingsEscapeHandler?.let { handler ->
            if (handler()) return true
        }
        val chatHandler = chatEscapeHandler
        if (chatHandler != null && chatHasDismissibleEscapeTarget?.invoke() == true) {
            if (chatHandler()) return true
        }
        homeEscapeHandler?.let { handler ->
            if (handler()) return true
        }
        // Inside an active ChatScreen with no remaining dismissible layer on either pane,
        // swallow bare Escape as a safe no-op so OEM Android ROMs never synthesize a Back exit.
        if (chatHandler != null) {
            return chatHandler()
        }
        return false
    }
}

val LocalHardwareKeyboardCoordinator = staticCompositionLocalOf<HardwareKeyboardCoordinator?> { null }
