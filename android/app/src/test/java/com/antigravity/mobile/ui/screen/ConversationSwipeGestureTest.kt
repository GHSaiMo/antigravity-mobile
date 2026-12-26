package com.antigravity.mobile.ui.screen

import org.junit.Assert.assertEquals
import org.junit.Test

class ConversationSwipeGestureTest {

    private val density = 3.0f // 480dpi / xxhdpi
    private val systemTouchSlopPx = 8f * density // 24px
    private val horizontalSlopPx = computeSwipeHorizontalSlopPx(systemTouchSlopPx, density) // 48px (16dp)
    private val pinRevealPx = 72f * density // 216px
    private val archiveDeleteRevealPx = 124f * density // 372px
    private val branchChildDeleteRevealPx = 54f * density // 162px

    @Test
    fun horizontalSlopEnforces16dpFloorAndRespectsLargerSystemSlop() {
        assertEquals(48f, computeSwipeHorizontalSlopPx(24f, 3.0f), 0.01f)
        // Larger accessibility touch slop (14dp = 42px -> 1.5x = 63px > 48px)
        assertEquals(63f, computeSwipeHorizontalSlopPx(42f, 3.0f), 0.01f)
    }

    @Test
    fun diagonalAndArcedVerticalScrollingYieldsImmediatelyToLazyColumn() {
        // Natural thumb arc while scrolling down: 12dp horizontal + 8dp vertical
        assertEquals(
            SwipeDirectionLock.YIELD_VERTICAL,
            classifySwipeDirectionLock(
                totalDx = 12f * density,
                totalDy = 8f * density,
                horizontalSlopPx = horizontalSlopPx,
                verticalSlopPx = systemTouchSlopPx,
                canSwipeRight = true,
                canSwipeLeft = true
            )
        )

        // Steep 45-degree diagonal flick even beyond 16dp horizontal must still yield
        assertEquals(
            SwipeDirectionLock.YIELD_VERTICAL,
            classifySwipeDirectionLock(
                totalDx = -20f * density,
                totalDy = 20f * density,
                horizontalSlopPx = horizontalSlopPx,
                verticalSlopPx = systemTouchSlopPx,
                canSwipeRight = true,
                canSwipeLeft = true
            )
        )

        // Tiny sub-slop jitter stays undecided so taps and long-press remain intact
        assertEquals(
            SwipeDirectionLock.UNDECIDED,
            classifySwipeDirectionLock(
                totalDx = 6f * density,
                totalDy = 4f * density,
                horizontalSlopPx = horizontalSlopPx,
                verticalSlopPx = systemTouchSlopPx,
                canSwipeRight = true,
                canSwipeLeft = true
            )
        )
    }

    @Test
    fun deliberateHorizontalSwipeLocksOnlyWhenDirectionIsAllowed() {
        // Deliberate left swipe (~14 deg off horizontal, >= 16dp)
        assertEquals(
            SwipeDirectionLock.LOCK_HORIZONTAL,
            classifySwipeDirectionLock(
                totalDx = -18f * density,
                totalDy = 5f * density,
                horizontalSlopPx = horizontalSlopPx,
                verticalSlopPx = systemTouchSlopPx,
                canSwipeRight = true,
                canSwipeLeft = true
            )
        )

        // Side-question child card (canSwipeRight = false) must not consume rightward swipes
        assertEquals(
            SwipeDirectionLock.YIELD_VERTICAL,
            classifySwipeDirectionLock(
                totalDx = 24f * density,
                totalDy = 2f * density,
                horizontalSlopPx = horizontalSlopPx,
                verticalSlopPx = systemTouchSlopPx,
                canSwipeRight = false,
                canSwipeLeft = true
            )
        )
    }

    @Test
    fun flingRequiresDpiScaledVelocityAndMinimumRevealDistance() {
        // Legacy 500 px/s (~167 dp/s on 3x screen) must NOT snap-open
        assertEquals(
            0f,
            resolveConversationSwipeTargetOffset(
                startOffsetPx = 0f,
                currentOffsetPx = -30f * density,
                velocityPxPerSec = -500f,
                canPin = true,
                maxLeftRevealPx = pinRevealPx,
                maxRightRevealPx = archiveDeleteRevealPx,
                density = density
            ),
            0.01f
        )

        // High speed with tiny reveal (10dp < 24dp floor) must NOT snap-open
        assertEquals(
            0f,
            resolveConversationSwipeTargetOffset(
                startOffsetPx = 0f,
                currentOffsetPx = -10f * density,
                velocityPxPerSec = -2500f,
                canPin = true,
                maxLeftRevealPx = pinRevealPx,
                maxRightRevealPx = archiveDeleteRevealPx,
                density = density
            ),
            0.01f
        )

        // Deliberate left fling (>= 24dp & >= 600dp/s = 1800px/s) snaps open
        assertEquals(
            -archiveDeleteRevealPx,
            resolveConversationSwipeTargetOffset(
                startOffsetPx = 0f,
                currentOffsetPx = -26f * density,
                velocityPxPerSec = -1900f,
                canPin = true,
                maxLeftRevealPx = pinRevealPx,
                maxRightRevealPx = archiveDeleteRevealPx,
                density = density
            ),
            0.01f
        )

        // Narrow embedded branch child tray (54dp) uses capped min offset (18.9dp) so quick fling stays reachable
        assertEquals(
            -branchChildDeleteRevealPx,
            resolveConversationSwipeTargetOffset(
                startOffsetPx = 0f,
                currentOffsetPx = -20f * density,
                velocityPxPerSec = -1900f,
                canPin = false,
                maxLeftRevealPx = 0f,
                maxRightRevealPx = branchChildDeleteRevealPx,
                density = density
            ),
            0.01f
        )
    }

    @Test
    fun slowDragUses55PercentRevealThreshold() {
        // Below 55% of 72dp (39.6dp) snaps back closed
        assertEquals(
            0f,
            resolveConversationSwipeTargetOffset(
                startOffsetPx = 0f,
                currentOffsetPx = 38f * density,
                velocityPxPerSec = 0f,
                canPin = true,
                maxLeftRevealPx = pinRevealPx,
                maxRightRevealPx = archiveDeleteRevealPx,
                density = density
            ),
            0.01f
        )

        // Past 55% snaps open to pin tray
        assertEquals(
            pinRevealPx,
            resolveConversationSwipeTargetOffset(
                startOffsetPx = 0f,
                currentOffsetPx = 41f * density,
                velocityPxPerSec = 0f,
                canPin = true,
                maxLeftRevealPx = pinRevealPx,
                maxRightRevealPx = archiveDeleteRevealPx,
                density = density
            ),
            0.01f
        )
    }

    @Test
    fun closingAnOpenTrayCannotCrossZeroIntoOppositeSide() {
        // Bounds prevent dragging past 0 while closing an open side
        assertEquals(
            0f to pinRevealPx,
            resolveConversationSwipeDragBounds(
                startOffsetPx = pinRevealPx,
                canPin = true,
                maxLeftRevealPx = pinRevealPx,
                maxRightRevealPx = archiveDeleteRevealPx
            )
        )
        assertEquals(
            -archiveDeleteRevealPx to 0f,
            resolveConversationSwipeDragBounds(
                startOffsetPx = -archiveDeleteRevealPx,
                canPin = true,
                maxLeftRevealPx = pinRevealPx,
                maxRightRevealPx = archiveDeleteRevealPx
            )
        )

        // Fast leftward push from open pin tray settles cleanly at 0 (never opens right delete tray)
        assertEquals(
            0f,
            resolveConversationSwipeTargetOffset(
                startOffsetPx = pinRevealPx,
                currentOffsetPx = 20f * density,
                velocityPxPerSec = -3000f,
                canPin = true,
                maxLeftRevealPx = pinRevealPx,
                maxRightRevealPx = archiveDeleteRevealPx,
                density = density
            ),
            0.01f
        )

        // Fast rightward push from open delete tray settles cleanly at 0 (never opens left pin tray)
        assertEquals(
            0f,
            resolveConversationSwipeTargetOffset(
                startOffsetPx = -archiveDeleteRevealPx,
                currentOffsetPx = -20f * density,
                velocityPxPerSec = 3000f,
                canPin = true,
                maxLeftRevealPx = pinRevealPx,
                maxRightRevealPx = archiveDeleteRevealPx,
                density = density
            ),
            0.01f
        )

        // Small accidental nudge on open tray (< 35% pull-back, low velocity) stays open
        assertEquals(
            -archiveDeleteRevealPx,
            resolveConversationSwipeTargetOffset(
                startOffsetPx = -archiveDeleteRevealPx,
                currentOffsetPx = -95f * density,
                velocityPxPerSec = 100f,
                canPin = true,
                maxLeftRevealPx = pinRevealPx,
                maxRightRevealPx = archiveDeleteRevealPx,
                density = density
            ),
            0.01f
        )
    }

    @Test
    fun archivedRowOnlyAllowsLeftSwipeToDeleteTray() {
        val archivedDeleteRevealPx = 64f * density // 192px

        // Bounds disallow any rightward reveal (no pin/unarchive swipe tray)
        assertEquals(
            -archivedDeleteRevealPx to 0f,
            resolveConversationSwipeDragBounds(
                startOffsetPx = 0f,
                canPin = false,
                maxLeftRevealPx = 0f,
                maxRightRevealPx = archivedDeleteRevealPx
            )
        )

        // Deliberate leftward drag past 55% opens the single delete tray
        assertEquals(
            -archivedDeleteRevealPx,
            resolveConversationSwipeTargetOffset(
                startOffsetPx = 0f,
                currentOffsetPx = -40f * density,
                velocityPxPerSec = -200f,
                canPin = false,
                maxLeftRevealPx = 0f,
                maxRightRevealPx = archivedDeleteRevealPx,
                density = density
            ),
            0.01f
        )

        // Rightward fling from open delete tray settles cleanly at 0
        assertEquals(
            0f,
            resolveConversationSwipeTargetOffset(
                startOffsetPx = -archivedDeleteRevealPx,
                currentOffsetPx = -40f * density,
                velocityPxPerSec = 2200f,
                canPin = false,
                maxLeftRevealPx = 0f,
                maxRightRevealPx = archivedDeleteRevealPx,
                density = density
            ),
            0.01f
        )
    }
}
