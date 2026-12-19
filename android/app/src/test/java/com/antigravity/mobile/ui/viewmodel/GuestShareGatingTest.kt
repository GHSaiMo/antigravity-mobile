package com.antigravity.mobile.ui.viewmodel

import com.antigravity.mobile.data.model.GuestShareState
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class GuestShareGatingTest {

    @Test
    fun allowsShareFromMessageWhenNoShareActive() {
        val state = ChatUiState(
            cascadeId = "conv-123",
            parentConversationId = null,
            activeGuestShare = null
        )
        assertTrue(state.canShareFromMessage)
    }

    @Test
    fun hidesShareFromMessageWhileShareIsActiveInCollaborateOrReadOnlyMode() {
        val collabState = ChatUiState(
            cascadeId = "conv-123",
            activeGuestShare = GuestShareState(
                shareId = "sh-1",
                cascadeId = "conv-123",
                mode = "collaborate",
                status = "active",
                remainingSeconds = 105
            )
        )
        assertFalse(collabState.canShareFromMessage)

        val readOnlyState = collabState.copy(
            activeGuestShare = collabState.activeGuestShare?.copy(mode = "readonly")
        )
        assertFalse(readOnlyState.canShareFromMessage)
    }

    @Test
    fun restoresShareFromMessageWhenShareExpiredOrRevoked() {
        val expiredState = ChatUiState(
            cascadeId = "conv-123",
            activeGuestShare = GuestShareState(
                shareId = "sh-1",
                cascadeId = "conv-123",
                status = "expired",
                remainingSeconds = 0
            )
        )
        assertTrue(expiredState.canShareFromMessage)

        val revokedState = ChatUiState(
            cascadeId = "conv-123",
            activeGuestShare = GuestShareState(
                shareId = "sh-1",
                cascadeId = "conv-123",
                status = "revoked",
                remainingSeconds = 0
            )
        )
        assertTrue(revokedState.canShareFromMessage)
    }

    @Test
    fun keepsShareHiddenForDraftAndSubagentSessions() {
        assertFalse(ChatUiState(cascadeId = "draft_1").canShareFromMessage)
        assertFalse(ChatUiState(cascadeId = "conv-123", parentConversationId = "parent-1").canShareFromMessage)
    }
}
