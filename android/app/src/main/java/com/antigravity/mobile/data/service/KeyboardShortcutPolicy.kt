package com.antigravity.mobile.data.service

import android.view.KeyEvent

enum class AppKeyboardShortcut {
    NEW_CONVERSATION,
    OPEN_SETTINGS,
    TOGGLE_SIDEBAR,
    FOCUS_SEARCH
}

/**
 * Pure hardware keyboard shortcut matcher for tablets, foldables, Chromebooks, and external
 * Bluetooth keyboards. Avoids hijacking shortcuts while unpaired, while an in-window modal or
 * overlay is blocking the underlying screen, or inside the embedded Desktop WebView workbench.
 */
object KeyboardShortcutPolicy {
    fun resolve(
        action: Int,
        keyCode: Int,
        repeatCount: Int,
        isCtrlOrMetaPressed: Boolean,
        isAltPressed: Boolean,
        isShiftPressed: Boolean,
        isPaired: Boolean,
        isSplitLayoutActive: Boolean,
        isDesktopWorkbenchActive: Boolean,
        isBlockedByOverlay: Boolean = false
    ): AppKeyboardShortcut? {
        if (action != KeyEvent.ACTION_DOWN || repeatCount != 0) return null
        if (!isCtrlOrMetaPressed || isAltPressed || isShiftPressed) return null
        if (!isPaired || isDesktopWorkbenchActive || isBlockedByOverlay) return null

        return when (keyCode) {
            KeyEvent.KEYCODE_N -> AppKeyboardShortcut.NEW_CONVERSATION
            KeyEvent.KEYCODE_COMMA -> AppKeyboardShortcut.OPEN_SETTINGS
            KeyEvent.KEYCODE_B -> if (isSplitLayoutActive) AppKeyboardShortcut.TOGGLE_SIDEBAR else null
            KeyEvent.KEYCODE_F -> AppKeyboardShortcut.FOCUS_SEARCH
            else -> null
        }
    }
}
