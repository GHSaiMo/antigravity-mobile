package com.antigravity.mobile.ui.screen

import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.focus.FocusRequester
import com.antigravity.mobile.ui.util.requestFocusSafely
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ChatComposerFocusSafetyTest {

    @OptIn(ExperimentalComposeUiApi::class)
    @Test
    fun uninitializedFocusRequesterDoesNotThrowWithRequestFocusSafely() {
        val requester = FocusRequester()
        assertFalse(
            "Uninitialized FocusRequester (e.g. BasicTextField unmounted under WeChat voice bar) must return false instead of throwing IllegalStateException",
            requester.requestFocusSafely()
        )
        assertFalse(FocusRequester.Default.requestFocusSafely())
        assertFalse(FocusRequester.Cancel.requestFocusSafely())
    }

    @Test
    fun deferredInlineFocusWaitsForMountAndSupportsRevealTextEditor() {
        val state = ChatComposerState("")
        state.suppressDraftTextBox = true
        assertFalse(state.isInlineInputMounted)
        assertFalse(state.hasPendingInlineFocus)
        assertEquals(0, state.pendingInlineFocusNonce)

        // Simulates tapping a suggestion chip / workflow template / quote while WeChat voice bar is visible
        state.requestInlineInputFocus(showKeyboard = true, revealTextEditor = true)
        assertFalse(state.suppressDraftTextBox)
        assertTrue(state.stayInTextEditor)
        assertTrue(state.hasPendingInlineFocus)
        assertTrue(state.pendingInlineFocusShowKeyboard)
        assertEquals(1, state.pendingInlineFocusNonce)

        // With revealTextEditor applied, the voice bar yields to BasicTextField even if draft text is still empty
        assertFalse(
            shouldShowWeChatVoiceBar(
                isWeChatFeatureEnabled = true,
                isInVoiceCall = false,
                wechatVoiceBarActive = true,
                isDictatingFromInputBox = false,
                isDictationFinalizing = false,
                dictationHoldToTalkAutoSend = false,
                suppressDraftTextBox = state.suppressDraftTextBox,
                stayInTextEditor = state.stayInTextEditor,
                inputText = ""
            )
        )

        // Consuming with the matching nonce clears pending state
        state.consumePendingInlineInputFocus(1)
        assertFalse(state.hasPendingInlineFocus)
        assertFalse(state.pendingInlineFocusShowKeyboard)
        assertEquals(1, state.pendingInlineFocusNonce)
    }

    @Test
    fun staleNonceConsumptionDoesNotClobberNewerFocusRequest() {
        val state = ChatComposerState("")
        state.requestInlineInputFocus(showKeyboard = false)
        val firstNonce = state.pendingInlineFocusNonce
        assertEquals(1, firstNonce)

        state.requestInlineInputFocus(showKeyboard = true)
        val secondNonce = state.pendingInlineFocusNonce
        assertEquals(2, secondNonce)

        state.consumePendingInlineInputFocus(firstNonce)
        assertTrue("Stale nonce must not clear a newer focus request", state.hasPendingInlineFocus)
        assertTrue(state.pendingInlineFocusShowKeyboard)

        state.cancelPendingInlineInputFocus()
        assertFalse(state.hasPendingInlineFocus)
        assertFalse(state.pendingInlineFocusShowKeyboard)
    }

    @Test
    fun weChatVoiceBarVisibilityTracksKeyboardToggleAndDraftState() {
        // Default WeChat voice bar visible when enabled, active, and draft is empty
        assertTrue(
            shouldShowWeChatVoiceBar(
                isWeChatFeatureEnabled = true,
                isInVoiceCall = false,
                wechatVoiceBarActive = true,
                isDictatingFromInputBox = false,
                isDictationFinalizing = false,
                dictationHoldToTalkAutoSend = false,
                suppressDraftTextBox = false,
                stayInTextEditor = false,
                inputText = ""
            )
        )

        // Toggling keyboard button sets wechatVoiceBarActive = false -> BasicTextField mounts on next frame
        assertFalse(
            shouldShowWeChatVoiceBar(
                isWeChatFeatureEnabled = true,
                isInVoiceCall = false,
                wechatVoiceBarActive = false,
                isDictatingFromInputBox = false,
                isDictationFinalizing = false,
                dictationHoldToTalkAutoSend = false,
                suppressDraftTextBox = false,
                stayInTextEditor = false,
                inputText = ""
            )
        )

        // User switched to voice bar while holding draft text -> suppressDraftTextBox keeps voice bar visible
        assertTrue(
            shouldShowWeChatVoiceBar(
                isWeChatFeatureEnabled = true,
                isInVoiceCall = false,
                wechatVoiceBarActive = true,
                isDictatingFromInputBox = false,
                isDictationFinalizing = false,
                dictationHoldToTalkAutoSend = false,
                suppressDraftTextBox = true,
                stayInTextEditor = false,
                inputText = "unfinished draft"
            )
        )

        // Non-empty draft without suppressDraftTextBox reveals BasicTextField
        assertFalse(
            shouldShowWeChatVoiceBar(
                isWeChatFeatureEnabled = true,
                isInVoiceCall = false,
                wechatVoiceBarActive = true,
                isDictatingFromInputBox = false,
                isDictationFinalizing = false,
                dictationHoldToTalkAutoSend = false,
                suppressDraftTextBox = false,
                stayInTextEditor = false,
                inputText = "hello"
            )
        )
    }
}
