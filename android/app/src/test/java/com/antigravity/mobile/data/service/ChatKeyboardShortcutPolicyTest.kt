package com.antigravity.mobile.data.service

import android.view.KeyEvent
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ChatKeyboardShortcutPolicyTest {

    @Test
    fun ctrlAndMetaEnterSendDefaultAndShiftTriggersAlternate() {
        // Ctrl+Enter -> default send
        assertEquals(
            ChatComposerKeyAction.SEND_DEFAULT,
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                action = KeyEvent.ACTION_DOWN,
                keyCode = KeyEvent.KEYCODE_ENTER,
                repeatCount = 0,
                isCtrlPressed = true,
                isMetaPressed = false,
                isAltPressed = false,
                isShiftPressed = false,
                isComposing = false,
                nowUptimeMs = 1000L,
                lastCompositionEndUptimeMs = 0L,
                isPickerOpen = false,
                canAlternateSend = true
            )
        )

        // Meta+NumpadEnter -> default send
        assertEquals(
            ChatComposerKeyAction.SEND_DEFAULT,
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                action = KeyEvent.ACTION_DOWN,
                keyCode = KeyEvent.KEYCODE_NUMPAD_ENTER,
                repeatCount = 0,
                isCtrlPressed = false,
                isMetaPressed = true,
                isAltPressed = false,
                isShiftPressed = false,
                isComposing = false,
                nowUptimeMs = 1000L,
                lastCompositionEndUptimeMs = 0L,
                isPickerOpen = false,
                canAlternateSend = false
            )
        )

        // Ctrl+Shift+Enter when alternate send is eligible -> alternate send
        assertEquals(
            ChatComposerKeyAction.SEND_ALTERNATE,
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                action = KeyEvent.ACTION_DOWN,
                keyCode = KeyEvent.KEYCODE_ENTER,
                repeatCount = 0,
                isCtrlPressed = true,
                isMetaPressed = false,
                isAltPressed = false,
                isShiftPressed = true,
                isComposing = false,
                nowUptimeMs = 1000L,
                lastCompositionEndUptimeMs = 0L,
                isPickerOpen = false,
                canAlternateSend = true
            )
        )

        // Ctrl+Shift+Enter when alternate send is unavailable -> falls back to default send
        assertEquals(
            ChatComposerKeyAction.SEND_DEFAULT,
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                action = KeyEvent.ACTION_DOWN,
                keyCode = KeyEvent.KEYCODE_ENTER,
                repeatCount = 0,
                isCtrlPressed = true,
                isMetaPressed = false,
                isAltPressed = false,
                isShiftPressed = true,
                isComposing = false,
                nowUptimeMs = 1000L,
                lastCompositionEndUptimeMs = 0L,
                isPickerOpen = false,
                canAlternateSend = false
            )
        )

        // Plain Enter without open picker MUST stay newline (returns null)
        assertNull(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                action = KeyEvent.ACTION_DOWN,
                keyCode = KeyEvent.KEYCODE_ENTER,
                repeatCount = 0,
                isCtrlPressed = false,
                isMetaPressed = false,
                isAltPressed = false,
                isShiftPressed = false,
                isComposing = false,
                nowUptimeMs = 1000L,
                lastCompositionEndUptimeMs = 0L,
                isPickerOpen = false,
                canAlternateSend = false
            )
        )
    }

    @Test
    fun guardsRejectKeyUpRepeatAltAndImeComposition() {
        // KeyUp must never trigger
        assertNull(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                action = KeyEvent.ACTION_UP,
                keyCode = KeyEvent.KEYCODE_ENTER,
                repeatCount = 0,
                isCtrlPressed = true,
                isMetaPressed = false,
                isAltPressed = false,
                isShiftPressed = false,
                isComposing = false,
                nowUptimeMs = 1000L,
                lastCompositionEndUptimeMs = 0L,
                isPickerOpen = false,
                canAlternateSend = false
            )
        )

        // Key repeat must never fire duplicate sends
        assertNull(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                action = KeyEvent.ACTION_DOWN,
                keyCode = KeyEvent.KEYCODE_ENTER,
                repeatCount = 1,
                isCtrlPressed = true,
                isMetaPressed = false,
                isAltPressed = false,
                isShiftPressed = false,
                isComposing = false,
                nowUptimeMs = 1000L,
                lastCompositionEndUptimeMs = 0L,
                isPickerOpen = false,
                canAlternateSend = false
            )
        )

        // Alt modifier must not fire send
        assertNull(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                action = KeyEvent.ACTION_DOWN,
                keyCode = KeyEvent.KEYCODE_ENTER,
                repeatCount = 0,
                isCtrlPressed = true,
                isMetaPressed = false,
                isAltPressed = true,
                isShiftPressed = false,
                isComposing = false,
                nowUptimeMs = 1000L,
                lastCompositionEndUptimeMs = 0L,
                isPickerOpen = false,
                canAlternateSend = false
            )
        )

        // Active IME composition blocks both send and picker navigation
        assertNull(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                action = KeyEvent.ACTION_DOWN,
                keyCode = KeyEvent.KEYCODE_ENTER,
                repeatCount = 0,
                isCtrlPressed = true,
                isMetaPressed = false,
                isAltPressed = false,
                isShiftPressed = false,
                isComposing = true,
                nowUptimeMs = 1000L,
                lastCompositionEndUptimeMs = 0L,
                isPickerOpen = true,
                canAlternateSend = false
            )
        )
        assertNull(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                action = KeyEvent.ACTION_DOWN,
                keyCode = KeyEvent.KEYCODE_DPAD_DOWN,
                repeatCount = 0,
                isCtrlPressed = false,
                isMetaPressed = false,
                isAltPressed = false,
                isShiftPressed = false,
                isComposing = true,
                nowUptimeMs = 1000L,
                lastCompositionEndUptimeMs = 0L,
                isPickerOpen = true,
                canAlternateSend = false
            )
        )

        // 80ms post-composition grace window blocks bare Enter / Tab / Escape on picker
        val commitAt = 5000L
        assertTrue(ChatKeyboardShortcutPolicy.isWithinCompositionGraceWindow(commitAt + 40L, commitAt))
        assertFalse(ChatKeyboardShortcutPolicy.isWithinCompositionGraceWindow(commitAt + 80L, commitAt))

        assertNull(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                action = KeyEvent.ACTION_DOWN,
                keyCode = KeyEvent.KEYCODE_ENTER,
                repeatCount = 0,
                isCtrlPressed = false,
                isMetaPressed = false,
                isAltPressed = false,
                isShiftPressed = false,
                isComposing = false,
                nowUptimeMs = commitAt + 50L,
                lastCompositionEndUptimeMs = commitAt,
                isPickerOpen = true,
                canAlternateSend = false
            )
        )
        assertNull(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                action = KeyEvent.ACTION_DOWN,
                keyCode = KeyEvent.KEYCODE_ESCAPE,
                repeatCount = 0,
                isCtrlPressed = false,
                isMetaPressed = false,
                isAltPressed = false,
                isShiftPressed = false,
                isComposing = false,
                nowUptimeMs = commitAt + 50L,
                lastCompositionEndUptimeMs = commitAt,
                isPickerOpen = true,
                canAlternateSend = false
            )
        )

        // Once grace window expires, picker Enter confirms cleanly
        assertEquals(
            ChatComposerKeyAction.PICKER_CONFIRM,
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                action = KeyEvent.ACTION_DOWN,
                keyCode = KeyEvent.KEYCODE_ENTER,
                repeatCount = 0,
                isCtrlPressed = false,
                isMetaPressed = false,
                isAltPressed = false,
                isShiftPressed = false,
                isComposing = false,
                nowUptimeMs = commitAt + 80L,
                lastCompositionEndUptimeMs = commitAt,
                isPickerOpen = true,
                canAlternateSend = false
            )
        )
    }

    @Test
    fun pickerNavigationAllowsArrowRepeatAndHandlesTabAndEsc() {
        // Arrows allow key repeat so users can hold Up/Down to scroll candidates
        assertEquals(
            ChatComposerKeyAction.PICKER_MOVE_NEXT,
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                action = KeyEvent.ACTION_DOWN,
                keyCode = KeyEvent.KEYCODE_DPAD_DOWN,
                repeatCount = 3,
                isCtrlPressed = false,
                isMetaPressed = false,
                isAltPressed = false,
                isShiftPressed = false,
                isComposing = false,
                nowUptimeMs = 1000L,
                lastCompositionEndUptimeMs = 0L,
                isPickerOpen = true,
                canAlternateSend = false
            )
        )
        assertEquals(
            ChatComposerKeyAction.PICKER_MOVE_PREV,
            ChatKeyboardShortcutPolicy.resolveMentionSearchKey(
                action = KeyEvent.ACTION_DOWN,
                keyCode = KeyEvent.KEYCODE_DPAD_UP,
                repeatCount = 2,
                isCtrlPressed = false,
                isMetaPressed = false,
                isAltPressed = false,
                isShiftPressed = false,
                isComposing = false,
                nowUptimeMs = 1000L,
                lastCompositionEndUptimeMs = 0L
            )
        )
        assertEquals(
            ChatComposerKeyAction.PICKER_CONFIRM,
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                action = KeyEvent.ACTION_DOWN,
                keyCode = KeyEvent.KEYCODE_TAB,
                repeatCount = 0,
                isCtrlPressed = false,
                isMetaPressed = false,
                isAltPressed = false,
                isShiftPressed = false,
                isComposing = false,
                nowUptimeMs = 1000L,
                lastCompositionEndUptimeMs = 0L,
                isPickerOpen = true,
                canAlternateSend = false
            )
        )
        assertEquals(
            ChatComposerKeyAction.PICKER_DISMISS,
            ChatKeyboardShortcutPolicy.resolveMentionSearchKey(
                action = KeyEvent.ACTION_DOWN,
                keyCode = KeyEvent.KEYCODE_ESCAPE,
                repeatCount = 0,
                isCtrlPressed = false,
                isMetaPressed = false,
                isAltPressed = false,
                isShiftPressed = false,
                isComposing = false,
                nowUptimeMs = 1000L,
                lastCompositionEndUptimeMs = 0L
            )
        )
        // Picker closed: arrows and Escape are NOT intercepted by composer key resolver
        assertNull(
            ChatKeyboardShortcutPolicy.resolveComposerKey(
                action = KeyEvent.ACTION_DOWN,
                keyCode = KeyEvent.KEYCODE_DPAD_DOWN,
                repeatCount = 0,
                isCtrlPressed = false,
                isMetaPressed = false,
                isAltPressed = false,
                isShiftPressed = false,
                isComposing = false,
                nowUptimeMs = 1000L,
                lastCompositionEndUptimeMs = 0L,
                isPickerOpen = false,
                canAlternateSend = false
            )
        )
    }

    @Test
    fun escapeStackPeelsTopmostLayerAndNeverTriggersDestructiveExit() {
        // IME composing / grace window yields null (never closes overlays while cancelling pinyin)
        assertNull(
            ChatKeyboardShortcutPolicy.resolveChatEscapeAction(
                isComposingOrGrace = true,
                hasActiveSlidePicker = true,
                isGlassAttachmentPopoverOpen = true,
                isOverviewHubExpanded = true,
                isMentionPickerOpen = true,
                isSlashPickerVisible = true,
                isInputExpanded = true,
                isInputFocused = true
            )
        )

        // Strict top-to-bottom peeling order
        assertEquals(
            ChatEscapeAction.DISMISS_SLIDE_PICKER,
            ChatKeyboardShortcutPolicy.resolveChatEscapeAction(
                isComposingOrGrace = false,
                hasActiveSlidePicker = true,
                isGlassAttachmentPopoverOpen = true,
                isOverviewHubExpanded = true,
                isMentionPickerOpen = true,
                isSlashPickerVisible = true,
                isInputExpanded = true,
                isInputFocused = true
            )
        )
        assertEquals(
            ChatEscapeAction.DISMISS_ATTACHMENT_POPOVER,
            ChatKeyboardShortcutPolicy.resolveChatEscapeAction(
                isComposingOrGrace = false,
                hasActiveSlidePicker = false,
                isGlassAttachmentPopoverOpen = true,
                isOverviewHubExpanded = true,
                isMentionPickerOpen = true,
                isSlashPickerVisible = true,
                isInputExpanded = true,
                isInputFocused = true
            )
        )
        assertEquals(
            ChatEscapeAction.DISMISS_OVERVIEW_HUB,
            ChatKeyboardShortcutPolicy.resolveChatEscapeAction(
                isComposingOrGrace = false,
                hasActiveSlidePicker = false,
                isGlassAttachmentPopoverOpen = false,
                isOverviewHubExpanded = true,
                isMentionPickerOpen = true,
                isSlashPickerVisible = true,
                isInputExpanded = true,
                isInputFocused = true
            )
        )
        assertEquals(
            ChatEscapeAction.DISMISS_MENTION_PICKER,
            ChatKeyboardShortcutPolicy.resolveChatEscapeAction(
                isComposingOrGrace = false,
                hasActiveSlidePicker = false,
                isGlassAttachmentPopoverOpen = false,
                isOverviewHubExpanded = false,
                isMentionPickerOpen = true,
                isSlashPickerVisible = true,
                isInputExpanded = true,
                isInputFocused = true
            )
        )
        assertEquals(
            ChatEscapeAction.DISMISS_SLASH_PICKER,
            ChatKeyboardShortcutPolicy.resolveChatEscapeAction(
                isComposingOrGrace = false,
                hasActiveSlidePicker = false,
                isGlassAttachmentPopoverOpen = false,
                isOverviewHubExpanded = false,
                isMentionPickerOpen = false,
                isSlashPickerVisible = true,
                isInputExpanded = true,
                isInputFocused = true
            )
        )
        assertEquals(
            ChatEscapeAction.COLLAPSE_EXPANDED_INPUT,
            ChatKeyboardShortcutPolicy.resolveChatEscapeAction(
                isComposingOrGrace = false,
                hasActiveSlidePicker = false,
                isGlassAttachmentPopoverOpen = false,
                isOverviewHubExpanded = false,
                isMentionPickerOpen = false,
                isSlashPickerVisible = false,
                isInputExpanded = true,
                isInputFocused = true
            )
        )
        assertEquals(
            ChatEscapeAction.CLEAR_INPUT_FOCUS,
            ChatKeyboardShortcutPolicy.resolveChatEscapeAction(
                isComposingOrGrace = false,
                hasActiveSlidePicker = false,
                isGlassAttachmentPopoverOpen = false,
                isOverviewHubExpanded = false,
                isMentionPickerOpen = false,
                isSlashPickerVisible = false,
                isInputExpanded = false,
                isInputFocused = true
            )
        )
        // With nothing dismissible open, consume as no-op so OEM ROMs do not exit ChatScreen
        assertEquals(
            ChatEscapeAction.CONSUME_NOOP,
            ChatKeyboardShortcutPolicy.resolveChatEscapeAction(
                isComposingOrGrace = false,
                hasActiveSlidePicker = false,
                isGlassAttachmentPopoverOpen = false,
                isOverviewHubExpanded = false,
                isMentionPickerOpen = false,
                isSlashPickerVisible = false,
                isInputExpanded = false,
                isInputFocused = false
            )
        )
    }

    @Test
    fun pickerNavigatorWrapsClampsAndDefaultsConfirmToFirstItem() {
        assertNull(PickerKeyboardNavigator.moveNext(null, 0))
        assertNull(PickerKeyboardNavigator.movePrevious(null, 0))
        assertNull(PickerKeyboardNavigator.resolvedConfirmIndex(null, 0))

        assertEquals(0, PickerKeyboardNavigator.moveNext(null, 3))
        assertEquals(1, PickerKeyboardNavigator.moveNext(0, 3))
        assertEquals(2, PickerKeyboardNavigator.moveNext(1, 3))
        assertEquals(0, PickerKeyboardNavigator.moveNext(2, 3))

        assertEquals(2, PickerKeyboardNavigator.movePrevious(null, 3))
        assertEquals(2, PickerKeyboardNavigator.movePrevious(0, 3))
        assertEquals(0, PickerKeyboardNavigator.movePrevious(1, 3))

        assertEquals(0, PickerKeyboardNavigator.resolvedConfirmIndex(null, 3))
        assertEquals(2, PickerKeyboardNavigator.resolvedConfirmIndex(2, 3))
        assertEquals(0, PickerKeyboardNavigator.resolvedConfirmIndex(5, 3))

        assertNull(PickerKeyboardNavigator.clampAfterListChange(null, 3))
        assertNull(PickerKeyboardNavigator.clampAfterListChange(1, 0))
        assertEquals(1, PickerKeyboardNavigator.clampAfterListChange(4, 2))
    }

    @Test
    fun hardwareKeyboardCoordinatorRespectsSplitPaneEscapeOrderAndOverlayBlocking() {
        val coordinator = com.antigravity.mobile.ui.util.HardwareKeyboardCoordinator()
        val events = mutableListOf<String>()
        var settingsOpen = true
        var chatHasTarget = true
        var homeHasTarget = true

        coordinator.settingsEscapeHandler = {
            if (settingsOpen) {
                settingsOpen = false
                events.add("settings")
                true
            } else {
                false
            }
        }
        coordinator.chatHasDismissibleEscapeTarget = { chatHasTarget }
        coordinator.chatEscapeHandler = {
            if (chatHasTarget) {
                chatHasTarget = false
                events.add("chat_dismiss")
            } else {
                events.add("chat_noop")
            }
            true
        }
        coordinator.homeEscapeHandler = {
            if (homeHasTarget) {
                homeHasTarget = false
                events.add("home_dismiss")
                true
            } else {
                false
            }
        }
        coordinator.chatOverlayBlockingProvider = { chatHasTarget }
        coordinator.homeOverlayBlockingProvider = { homeHasTarget }

        // 1. Settings wins over both chat and home
        assertTrue(coordinator.handleInWindowEscape())
        // 2. Chat dismissible target wins next
        assertTrue(coordinator.handleInWindowEscape())
        assertTrue(coordinator.isAnyChildOverlayBlockingGlobal())
        // 3. In split mode, once chat has no dismissible target, home overlay gets dismissed BEFORE chat no-op
        assertTrue(coordinator.handleInWindowEscape())
        assertFalse(coordinator.isAnyChildOverlayBlockingGlobal())
        // 4. Finally, bare Escape inside ChatScreen falls back to safe no-op
        assertTrue(coordinator.handleInWindowEscape())

        assertEquals(
            listOf("settings", "chat_dismiss", "home_dismiss", "chat_noop"),
            events
        )
    }
}
