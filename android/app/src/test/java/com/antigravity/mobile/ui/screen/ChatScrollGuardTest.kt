package com.antigravity.mobile.ui.screen

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.async
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ChatScrollGuardTest {

    @Test
    fun overlappingProgrammaticScrollsKeepGuardActiveUntilLastCompletes() = runBlocking {
        val guard = ProgrammaticScrollGuard()
        assertFalse(guard.isActive)
        assertEquals(0, guard.depth)

        val stage1Entered = CompletableDeferred<Unit>()
        val allowStage2 = CompletableDeferred<Unit>()

        // Simulates performAdaptiveCardScroll holding the guard across multi-stage delays
        val adaptiveJob = launch {
            guard.run(settleDelayMs = 20L) {
                stage1Entered.complete(Unit)
                allowStage2.await()
            }
        }
        stage1Entered.await()
        assertTrue(guard.isActive)
        assertEquals(1, guard.depth)

        // Simulates IME snapshotFlow + PullToRefreshBox.onGloballyPositioned finishing with 0ms settle
        // while performAdaptiveCardScroll is still in flight
        val imeJob = async {
            guard.run(settleDelayMs = 0L) {
                assertEquals(2, guard.depth)
            }
        }
        imeJob.await()

        // Regression check (#75): the short scroll MUST NOT clear the guard for adaptiveJob
        assertTrue("Guard must remain active while outer adaptive scroll is in progress", guard.isActive)
        assertEquals(1, guard.depth)

        allowStage2.complete(Unit)
        adaptiveJob.join()
        assertFalse(guard.isActive)
        assertEquals(0, guard.depth)
    }

    @Test
    fun cancelledScrollDuringBlockOrSettleReleasesDepthWithoutLeak() = runBlocking {
        val guard = ProgrammaticScrollGuard()

        val enteredBlock = CompletableDeferred<Unit>()
        val job1 = launch {
            guard.run(settleDelayMs = 200L) {
                enteredBlock.complete(Unit)
                delay(10_000L)
            }
        }
        enteredBlock.await()
        assertEquals(1, guard.depth)
        job1.cancelAndJoin()
        assertEquals(0, guard.depth)
        assertFalse(guard.isActive)

        // Cancel during settleDelayMs window
        val finishedBlock = CompletableDeferred<Unit>()
        val job2 = launch {
            guard.run(settleDelayMs = 10_000L) {
                finishedBlock.complete(Unit)
            }
        }
        finishedBlock.await()
        assertEquals(1, guard.depth)
        job2.cancelAndJoin()
        assertEquals(0, guard.depth)
        assertFalse(guard.isActive)
    }

    @Test
    fun throwingBlockStillReleasesGuard() = runBlocking {
        val guard = ProgrammaticScrollGuard()
        var threw = false
        try {
            guard.run(settleDelayMs = 0L) {
                assertTrue(guard.isActive)
                throw IllegalStateException("simulated scroll error")
            }
        } catch (_: IllegalStateException) {
            threw = true
        }
        assertTrue(threw)
        assertFalse(guard.isActive)
        assertEquals(0, guard.depth)
    }

    @Test
    fun viewportShrinkScrollSuppressesDuplicateFramesDuringImeRise() {
        // Active IME animation frame (32ms after last IME inset growth): suppressed
        assertFalse(
            shouldTriggerViewportShrinkScroll(
                lastMeasuredHeightPx = 1800,
                newHeightPx = 1500,
                nowUptimeMs = 1_032L,
                lastImeIncreaseUptimeMs = 1_000L
            )
        )

        // Non-IME shrink (e.g. multiline input wrap 400ms after IME settled): allowed
        assertTrue(
            shouldTriggerViewportShrinkScroll(
                lastMeasuredHeightPx = 1500,
                newHeightPx = 1440,
                nowUptimeMs = 1_400L,
                lastImeIncreaseUptimeMs = 1_000L
            )
        )

        // First measurement or tiny <=2px jitter or viewport growth: ignored
        assertFalse(
            shouldTriggerViewportShrinkScroll(
                lastMeasuredHeightPx = 0,
                newHeightPx = 1800,
                nowUptimeMs = 2_000L,
                lastImeIncreaseUptimeMs = 0L
            )
        )
        assertFalse(
            shouldTriggerViewportShrinkScroll(
                lastMeasuredHeightPx = 1500,
                newHeightPx = 1498,
                nowUptimeMs = 2_000L,
                lastImeIncreaseUptimeMs = 0L
            )
        )
        assertFalse(
            shouldTriggerViewportShrinkScroll(
                lastMeasuredHeightPx = 1500,
                newHeightPx = 1800,
                nowUptimeMs = 2_000L,
                lastImeIncreaseUptimeMs = 0L
            )
        )
    }

    @Test
    fun keyboardDismissRequiresGenuineUserDragStart() {
        assertFalse(
            shouldDismissKeyboardOnListDrag(
                isUserDragStart = false,
                isImeVisible = true,
                isInputFocused = true
            )
        )
        assertFalse(
            shouldDismissKeyboardOnListDrag(
                isUserDragStart = true,
                isImeVisible = false,
                isInputFocused = false
            )
        )
        assertTrue(
            shouldDismissKeyboardOnListDrag(
                isUserDragStart = true,
                isImeVisible = true,
                isInputFocused = false
            )
        )
        assertTrue(
            shouldDismissKeyboardOnListDrag(
                isUserDragStart = true,
                isImeVisible = false,
                isInputFocused = true
            )
        )
    }

    @Test
    fun focusImeOpenScrollIgnoresPostSendFocusClearWhileImeStillClosing() {
        // Post-send dismissKeyboard(): focus clears true -> false while IME is still visible
        assertFalse(
            shouldTriggerFocusImeOpenScroll(
                prevInputFocused = true,
                isInputFocused = false,
                prevImeVisible = true,
                isImeVisible = true
            )
        )
        // IME finishes closing (handled by WindowInsets.ime delta < 0 settle job, not duplicated here)
        assertFalse(
            shouldTriggerFocusImeOpenScroll(
                prevInputFocused = false,
                isInputFocused = false,
                prevImeVisible = true,
                isImeVisible = false
            )
        )
        // Steady open state
        assertFalse(
            shouldTriggerFocusImeOpenScroll(
                prevInputFocused = true,
                isInputFocused = true,
                prevImeVisible = true,
                isImeVisible = true
            )
        )
        // Newly focused input or newly raised keyboard: should anchor bottom
        assertTrue(
            shouldTriggerFocusImeOpenScroll(
                prevInputFocused = false,
                isInputFocused = true,
                prevImeVisible = false,
                isImeVisible = false
            )
        )
        assertTrue(
            shouldTriggerFocusImeOpenScroll(
                prevInputFocused = true,
                isInputFocused = true,
                prevImeVisible = false,
                isImeVisible = true
            )
        )
    }

    @Test
    fun needsChatBottomAnchorDetectsForwardContentAndCollapsedCardGapOnly() {
        // Already flush at bottom of a long list
        assertFalse(
            needsChatBottomAnchor(
                canScrollForward = false,
                canScrollBackward = true,
                lastItemBottomPx = 1800f,
                viewportEndPx = 1800f
            )
        )
        // Short conversation that fits within viewport (cannot scroll backward or forward)
        assertFalse(
            needsChatBottomAnchor(
                canScrollForward = false,
                canScrollBackward = false,
                lastItemBottomPx = 600f,
                viewportEndPx = 1800f
            )
        )
        // Content below viewport: needs bottom anchor
        assertTrue(
            needsChatBottomAnchor(
                canScrollForward = true,
                canScrollBackward = true,
                lastItemBottomPx = 1950f,
                viewportEndPx = 1800f
            )
        )
        // Trailing gap after keyboard/card collapse while earlier messages are scrolled off top
        assertTrue(
            needsChatBottomAnchor(
                canScrollForward = false,
                canScrollBackward = true,
                lastItemBottomPx = 1520f,
                viewportEndPx = 1800f
            )
        )
    }
}
