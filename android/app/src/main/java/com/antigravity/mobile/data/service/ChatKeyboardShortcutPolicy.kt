package com.antigravity.mobile.data.service

import android.view.KeyEvent

enum class ChatComposerKeyAction {
    SEND_DEFAULT,
    SEND_ALTERNATE,
    PICKER_MOVE_PREV,
    PICKER_MOVE_NEXT,
    PICKER_CONFIRM,
    PICKER_DISMISS
}

enum class ChatEscapeAction {
    DISMISS_SLIDE_PICKER,
    DISMISS_ATTACHMENT_POPOVER,
    DISMISS_OVERVIEW_HUB,
    DISMISS_MENTION_PICKER,
    DISMISS_SLASH_PICKER,
    COLLAPSE_EXPANDED_INPUT,
    CLEAR_INPUT_FOCUS,
    CONSUME_NOOP
}

/**
 * Pure hardware-keyboard policy for chat composers (`BasicTextField`), floating `/` & `@` pickers,
 * and layered `Esc` dismissal. Kept free of Compose/Android-runtime state so every branch and
 * safety invariant (IME composition guard, post-composition grace window, repeat debounce, and
 * non-destructive `Esc`) is covered by fast JVM unit tests.
 */
object ChatKeyboardShortcutPolicy {
    /**
     * Grace window after an IME composition commits (`composition` transitions from non-null to
     * null) during which bare `Enter` / `Tab` / `Escape` keys are ignored so OEM CJK IMEs that
     * commit text and forward the confirming keystroke in the same frame cannot trigger picker
     * confirmation or accidental dismissal.
     */
    const val COMPOSITION_GRACE_WINDOW_MS: Long = 80L

    fun isWithinCompositionGraceWindow(
        nowUptimeMs: Long,
        lastCompositionEndUptimeMs: Long
    ): Boolean {
        if (lastCompositionEndUptimeMs <= 0L) return false
        val elapsed = nowUptimeMs - lastCompositionEndUptimeMs
        return elapsed in 0L until COMPOSITION_GRACE_WINDOW_MS
    }

    fun isComposingOrRecentlyEnded(
        isComposing: Boolean,
        nowUptimeMs: Long,
        lastCompositionEndUptimeMs: Long
    ): Boolean {
        return isComposing || isWithinCompositionGraceWindow(nowUptimeMs, lastCompositionEndUptimeMs)
    }

    private fun isEnterKey(keyCode: Int): Boolean {
        return keyCode == KeyEvent.KEYCODE_ENTER || keyCode == KeyEvent.KEYCODE_NUMPAD_ENTER
    }

    fun resolveComposerKey(
        action: Int,
        keyCode: Int,
        repeatCount: Int,
        isCtrlPressed: Boolean,
        isMetaPressed: Boolean,
        isAltPressed: Boolean,
        isShiftPressed: Boolean,
        isComposing: Boolean,
        nowUptimeMs: Long,
        lastCompositionEndUptimeMs: Long,
        isPickerOpen: Boolean,
        canAlternateSend: Boolean
    ): ChatComposerKeyAction? {
        if (action != KeyEvent.ACTION_DOWN) return null
        if (isComposing) return null

        val hasCtrlOrMeta = isCtrlPressed || isMetaPressed
        val withinGrace = isWithinCompositionGraceWindow(nowUptimeMs, lastCompositionEndUptimeMs)

        // Ctrl/Meta + Enter (and Shift variant for alternate delivery strategy)
        if (isEnterKey(keyCode) && hasCtrlOrMeta && !isAltPressed) {
            if (repeatCount != 0) return null
            return if (isShiftPressed && canAlternateSend) {
                ChatComposerKeyAction.SEND_ALTERNATE
            } else {
                ChatComposerKeyAction.SEND_DEFAULT
            }
        }

        // Floating `/` or `@` picker keyboard navigation while composer holds focus
        if (!isPickerOpen || hasCtrlOrMeta || isAltPressed || isShiftPressed) {
            return null
        }

        return when (keyCode) {
            KeyEvent.KEYCODE_DPAD_UP -> ChatComposerKeyAction.PICKER_MOVE_PREV
            KeyEvent.KEYCODE_DPAD_DOWN -> ChatComposerKeyAction.PICKER_MOVE_NEXT
            KeyEvent.KEYCODE_ENTER,
            KeyEvent.KEYCODE_NUMPAD_ENTER,
            KeyEvent.KEYCODE_TAB -> {
                if (repeatCount != 0 || withinGrace) null else ChatComposerKeyAction.PICKER_CONFIRM
            }
            KeyEvent.KEYCODE_ESCAPE -> {
                if (repeatCount != 0 || withinGrace) null else ChatComposerKeyAction.PICKER_DISMISS
            }
            else -> null
        }
    }

    /**
     * Key resolver for `ContextMentionPicker`'s internal search `BasicTextField` when focus is
     * inside the picker search bar rather than the main chat composer.
     */
    fun resolveMentionSearchKey(
        action: Int,
        keyCode: Int,
        repeatCount: Int,
        isCtrlPressed: Boolean,
        isMetaPressed: Boolean,
        isAltPressed: Boolean,
        isShiftPressed: Boolean,
        isComposing: Boolean,
        nowUptimeMs: Long,
        lastCompositionEndUptimeMs: Long
    ): ChatComposerKeyAction? {
        if (action != KeyEvent.ACTION_DOWN) return null
        if (isComposing) return null
        if (isCtrlPressed || isMetaPressed || isAltPressed || isShiftPressed) return null

        val withinGrace = isWithinCompositionGraceWindow(nowUptimeMs, lastCompositionEndUptimeMs)

        return when (keyCode) {
            KeyEvent.KEYCODE_DPAD_UP -> ChatComposerKeyAction.PICKER_MOVE_PREV
            KeyEvent.KEYCODE_DPAD_DOWN -> ChatComposerKeyAction.PICKER_MOVE_NEXT
            KeyEvent.KEYCODE_ENTER,
            KeyEvent.KEYCODE_NUMPAD_ENTER,
            KeyEvent.KEYCODE_TAB -> {
                if (repeatCount != 0 || withinGrace) null else ChatComposerKeyAction.PICKER_CONFIRM
            }
            KeyEvent.KEYCODE_ESCAPE -> {
                if (repeatCount != 0 || withinGrace) null else ChatComposerKeyAction.PICKER_DISMISS
            }
            else -> null
        }
    }

    /**
     * Deterministic single-layer `Esc` resolution inside `ChatScreen`.
     *
     * Safety invariant: `Esc` NEVER skips/ignores an active approval (`InteractionCard`), NEVER
     * cancels a running Agent execution, and NEVER pops out of `ChatScreen`. When no dismissible
     * overlay or text focus is active, it returns [ChatEscapeAction.CONSUME_NOOP] so OEM Android
     * ROMs do not synthesize a `Back` navigation exit from an unhandled `KEYCODE_ESCAPE`.
     */
    fun resolveChatEscapeAction(
        isComposingOrGrace: Boolean,
        hasActiveSlidePicker: Boolean,
        isGlassAttachmentPopoverOpen: Boolean,
        isOverviewHubExpanded: Boolean,
        isMentionPickerOpen: Boolean,
        isSlashPickerVisible: Boolean,
        isInputExpanded: Boolean,
        isInputFocused: Boolean
    ): ChatEscapeAction? {
        if (isComposingOrGrace) return null
        return when {
            hasActiveSlidePicker -> ChatEscapeAction.DISMISS_SLIDE_PICKER
            isGlassAttachmentPopoverOpen -> ChatEscapeAction.DISMISS_ATTACHMENT_POPOVER
            isOverviewHubExpanded -> ChatEscapeAction.DISMISS_OVERVIEW_HUB
            isMentionPickerOpen -> ChatEscapeAction.DISMISS_MENTION_PICKER
            isSlashPickerVisible -> ChatEscapeAction.DISMISS_SLASH_PICKER
            isInputExpanded -> ChatEscapeAction.COLLAPSE_EXPANDED_INPUT
            isInputFocused -> ChatEscapeAction.CLEAR_INPUT_FOCUS
            else -> ChatEscapeAction.CONSUME_NOOP
        }
    }
}

object PickerKeyboardNavigator {
    fun movePrevious(current: Int?, itemCount: Int): Int? {
        if (itemCount <= 0) return null
        if (current == null || current !in 0 until itemCount) return itemCount - 1
        return if (current <= 0) itemCount - 1 else current - 1
    }

    fun moveNext(current: Int?, itemCount: Int): Int? {
        if (itemCount <= 0) return null
        if (current == null || current !in 0 until itemCount) return 0
        return (current + 1) % itemCount
    }

    fun resolvedConfirmIndex(current: Int?, itemCount: Int): Int? {
        if (itemCount <= 0) return null
        return current?.takeIf { it in 0 until itemCount } ?: 0
    }

    fun clampAfterListChange(current: Int?, itemCount: Int): Int? {
        if (itemCount <= 0 || current == null) return null
        return current.coerceIn(0, itemCount - 1)
    }
}
