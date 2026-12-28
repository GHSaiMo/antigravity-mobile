package com.antigravity.mobile.ui.components

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class SettingsSwipeBackGestureTest {

    private val density = 3.0f // 480dpi / xxhdpi
    private val systemTouchSlopPx = 8f * density // 24px (8dp)

    @Test
    fun tipsSubpageUsesStricterWebViewHorizontalGateThanStandardSubpages() {
        val tipsPolicy = resolveSettingsSwipeBackPolicy(
            page = SettingsSubpage.TIPS,
            systemTouchSlopPx = systemTouchSlopPx,
            density = density
        )
        val generalPolicy = resolveSettingsSwipeBackPolicy(
            page = SettingsSubpage.HOME_LIST,
            systemTouchSlopPx = systemTouchSlopPx,
            density = density
        )

        assertEquals(24f * density, tipsPolicy.horizontalSlopPx, 0.01f)
        assertEquals(2.5f, tipsPolicy.slopeRatio, 0.01f)
        assertEquals(8f * density, tipsPolicy.verticalSlopPx, 0.01f)
        assertEquals(6f * density, tipsPolicy.earlyVerticalSlopPx, 0.01f)

        assertEquals(18f * density, generalPolicy.horizontalSlopPx, 0.01f)
        assertEquals(2.0f, generalPolicy.slopeRatio, 0.01f)

        // Larger accessibility touchSlop scales proportionally above the dp floor
        val accessibleTips = resolveSettingsSwipeBackPolicy(
            page = SettingsSubpage.TIPS,
            systemTouchSlopPx = 12f * density,
            density = density
        )
        assertEquals(36f * density, accessibleTips.horizontalSlopPx, 0.01f)
    }

    @Test
    fun tipsSubpageYieldsAggressivelyToVerticalAndDiagonalScrolling() {
        val tipsPolicy = resolveSettingsSwipeBackPolicy(
            page = SettingsSubpage.TIPS,
            systemTouchSlopPx = systemTouchSlopPx,
            density = density
        )

        // Early vertical-dominant movement (6.5dp Y, 2dp X) yields before WebView touchSlop
        assertEquals(
            SettingsSwipeBackLock.YIELD,
            classifySettingsSwipeBackLock(
                signedDx = 2f * density,
                totalDy = -6.5f * density,
                policy = tipsPolicy
            )
        )

        // Natural thumb-arc vertical scroll (14dp X, 8.5dp Y -> ~31 deg off X-axis) yields
        assertEquals(
            SettingsSwipeBackLock.YIELD,
            classifySettingsSwipeBackLock(
                signedDx = 14f * density,
                totalDy = -8.5f * density,
                policy = tipsPolicy
            )
        )

        // Fast single-frame diagonal scroll (30dp X, 14dp Y -> ~25 deg off X-axis) yields on TIPS
        assertEquals(
            SettingsSwipeBackLock.YIELD,
            classifySettingsSwipeBackLock(
                signedDx = 30f * density,
                totalDy = -14f * density,
                policy = tipsPolicy
            )
        )

        // Small sub-slop jitter stays undecided so WebView clicks and taps are unaffected
        assertEquals(
            SettingsSwipeBackLock.UNDECIDED,
            classifySettingsSwipeBackLock(
                signedDx = 5f * density,
                totalDy = 4f * density,
                policy = tipsPolicy
            )
        )
    }

    @Test
    fun oppositeDirectionHorizontalDriftYieldsImmediately() {
        val tipsPolicy = resolveSettingsSwipeBackPolicy(
            page = SettingsSubpage.TIPS,
            systemTouchSlopPx = systemTouchSlopPx,
            density = density
        )

        assertEquals(
            SettingsSwipeBackLock.YIELD,
            classifySettingsSwipeBackLock(
                signedDx = -8.5f * density,
                totalDy = 1f * density,
                policy = tipsPolicy
            )
        )
    }

    @Test
    fun deliberateHorizontalSwipeBackLocksCleanlyOnTipsAndGeneralSubpages() {
        val tipsPolicy = resolveSettingsSwipeBackPolicy(
            page = SettingsSubpage.TIPS,
            systemTouchSlopPx = systemTouchSlopPx,
            density = density
        )
        val generalPolicy = resolveSettingsSwipeBackPolicy(
            page = SettingsSubpage.CHAT_INTERFACE,
            systemTouchSlopPx = systemTouchSlopPx,
            density = density
        )

        // Clear X-axis swipe on TIPS: 25dp right, 4dp vertical (~9 deg off X-axis)
        assertEquals(
            SettingsSwipeBackLock.LOCK_BACK,
            classifySettingsSwipeBackLock(
                signedDx = 25f * density,
                totalDy = 4f * density,
                policy = tipsPolicy
            )
        )

        // Fast deliberate X-axis flick on TIPS: 36dp right, 10dp vertical (~15.5 deg off X-axis)
        assertEquals(
            SettingsSwipeBackLock.LOCK_BACK,
            classifySettingsSwipeBackLock(
                signedDx = 36f * density,
                totalDy = -10f * density,
                policy = tipsPolicy
            )
        )

        // Clear X-axis swipe on standard subpage: 20dp right, 4dp vertical
        assertEquals(
            SettingsSwipeBackLock.LOCK_BACK,
            classifySettingsSwipeBackLock(
                signedDx = 20f * density,
                totalDy = 4f * density,
                policy = generalPolicy
            )
        )
    }

    @Test
    fun fontSizeBottomSliderDockStillBlocksSwipeBackStart() {
        assertTrue(isSettingsSwipeBackStartAllowed(SettingsSubpage.FONT_SIZE, startY = 400f, heightPx = 1000f))
        assertFalse(isSettingsSwipeBackStartAllowed(SettingsSubpage.FONT_SIZE, startY = 620f, heightPx = 1000f))
        assertTrue(isSettingsSwipeBackStartAllowed(SettingsSubpage.TIPS, startY = 900f, heightPx = 1000f))
    }

    @Test
    fun commitThresholdMatches28PercentWidthBoundary() {
        val policy = resolveSettingsSwipeBackPolicy(
            page = SettingsSubpage.TIPS,
            systemTouchSlopPx = systemTouchSlopPx,
            density = density
        )

        assertFalse(shouldCommitSettingsSwipeBack(dragPx = 280f, widthPx = 1000f, policy = policy))
        assertTrue(shouldCommitSettingsSwipeBack(dragPx = 281f, widthPx = 1000f, policy = policy))
        assertFalse(shouldCommitSettingsSwipeBack(dragPx = 300f, widthPx = 0f, policy = policy))
    }
}
