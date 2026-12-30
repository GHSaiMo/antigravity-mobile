package com.antigravity.mobile.ui.components

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.hapticfeedback.HapticFeedback
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.IntSize
import com.antigravity.mobile.ui.util.L10n
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class SendSlidePickerStateTest {

    private val density = Density(1f)
    private val noopHaptic = object : HapticFeedback {
        var count = 0
        override fun performHapticFeedback(hapticFeedbackType: HapticFeedbackType) {
            count++
        }
    }

    @Test
    fun actionOrderIsFixedImmediateThenQueueThenSchedule() {
        assertEquals(
            listOf(SendSlideAction.IMMEDIATE, SendSlideAction.QUEUE, SendSlideAction.SCHEDULE),
            SendSlideAction.entries
        )
    }

    @Test
    fun optionsReflectIdleBusyAndBtwAvailability() {
        val original = L10n.getLanguagePreference()
        try {
            L10n.setLanguagePreference("en")
            val idle = SendSlidePickerOptions(
                canQueue = false,
                canSchedule = true,
                isImmediateDeliveryStrategy = false
            )
            assertTrue(idle.isEnabled(SendSlideAction.IMMEDIATE))
            assertFalse(idle.isEnabled(SendSlideAction.QUEUE))
            assertTrue(idle.isEnabled(SendSlideAction.SCHEDULE))
            assertEquals(SendSlideAction.IMMEDIATE, idle.defaultAction)
            assertEquals("While running", idle.disabledHint(SendSlideAction.QUEUE))
            assertNull(idle.disabledHint(SendSlideAction.SCHEDULE))

            val busyQueueDefault = SendSlidePickerOptions(
                canQueue = true,
                canSchedule = true,
                isImmediateDeliveryStrategy = false
            )
            assertEquals(SendSlideAction.QUEUE, busyQueueDefault.defaultAction)
            assertNull(busyQueueDefault.disabledHint(SendSlideAction.QUEUE))

            val busyImmediateDefault = SendSlidePickerOptions(
                canQueue = true,
                canSchedule = false,
                isImmediateDeliveryStrategy = true
            )
            assertEquals(SendSlideAction.IMMEDIATE, busyImmediateDefault.defaultAction)
            assertEquals("Unavailable", busyImmediateDefault.disabledHint(SendSlideAction.SCHEDULE))
        } finally {
            L10n.setLanguagePreference(original)
        }
    }

    @Test
    fun dragSelectsEnabledRowSkipsDisabledQueueAndSupportsTapModeFallback() {
        val state = SendSlidePickerState()
        state.containerSize = IntSize(390, 844)
        val anchor = Rect(330f, 760f, 374f, 804f)
        state.open(
            options = SendSlidePickerOptions(
                canQueue = false,
                canSchedule = true,
                isImmediateDeliveryStrategy = false
            ),
            anchorRect = anchor
        )

        val card = state.cardRectPx(density, isRtl = false)
        // LTR card aligns right edge with send button right edge (374)
        assertEquals(374f, card.right, 0.5f)
        assertTrue(card.bottom < anchor.top)

        // Release without entering menu -> enters interactive tap mode
        var selected: SendSlideAction? = null
        state.endDrag { selected = it }
        assertNull(selected)
        assertTrue(state.isPresented)
        assertTrue(state.isInteractiveTapMode)

        // Hover over middle disabled row (QUEUE) -> hoveredAction stays null
        val midY = card.top + 6f + 42f + 4f + 20f
        state.updateDrag(Offset(card.left + 80f, midY), density, isRtl = false, haptic = noopHaptic)
        assertTrue(state.hasEnteredMenu)
        assertNull(state.hoveredAction)

        // Release on disabled row after entering menu -> dismisses without selecting
        state.endDrag { selected = it }
        assertNull(selected)
        assertFalse(state.isPresented)

        // Re-open and slide onto bottom row (SCHEDULE) -> selects SCHEDULE
        state.open(
            options = SendSlidePickerOptions(
                canQueue = false,
                canSchedule = true,
                isImmediateDeliveryStrategy = false
            ),
            anchorRect = anchor
        )
        val bottomY = card.top + 6f + (42f + 4f) * 2f + 20f
        state.updateDrag(Offset(card.left + 80f, bottomY), density, isRtl = false, haptic = noopHaptic)
        assertEquals(SendSlideAction.SCHEDULE, state.hoveredAction)
        state.endDrag { selected = it }
        assertEquals(SendSlideAction.SCHEDULE, selected)
        assertFalse(state.isPresented)
    }

    @Test
    fun rtlCardAlignsLeftEdgeWithAnchor() {
        val state = SendSlidePickerState()
        state.containerSize = IntSize(390, 844)
        val anchor = Rect(16f, 760f, 60f, 804f)
        state.open(SendSlidePickerOptions.IdleDefault, anchorRect = anchor)

        val card = state.cardRectPx(density, isRtl = true)
        assertEquals(16f, card.left, 0.5f)
    }
}
