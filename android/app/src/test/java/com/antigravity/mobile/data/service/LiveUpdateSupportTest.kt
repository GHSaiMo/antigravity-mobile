package com.antigravity.mobile.data.service

import com.antigravity.mobile.ui.util.L10n
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class LiveUpdateSupportTest {

    @After
    fun tearDown() {
        L10n.setLanguagePreference("system")
        LiveUpdateSupport.resetDiagnosticSnapshotForTest()
    }

    @Test
    fun isSupported_requiresApi36OrHigher() {
        assertFalse(LiveUpdateSupport.isSupported(26))
        assertFalse(LiveUpdateSupport.isSupported(34))
        assertFalse(LiveUpdateSupport.isSupported(35))
        assertTrue(LiveUpdateSupport.isSupported(36))
        assertTrue(LiveUpdateSupport.isSupported(37))
    }

    @Test
    fun channelRouting_switchesToSilentDefaultChannelOnApi36AndPreservesLegacyOnOlderSdk() {
        assertEquals(
            NotificationChannelManager.CHANNEL_LIVE_ACTIVITY,
            NotificationChannelManager.liveActivityChannelId(35)
        )
        assertEquals(
            NotificationChannelManager.CHANNEL_LIVE_UPDATES,
            NotificationChannelManager.liveActivityChannelId(36)
        )
        assertTrue(NotificationChannelManager.isLiveActivityChannelId(NotificationChannelManager.CHANNEL_LIVE_ACTIVITY))
        assertTrue(NotificationChannelManager.isLiveActivityChannelId(NotificationChannelManager.CHANNEL_LIVE_UPDATES))
        assertFalse(NotificationChannelManager.isLiveActivityChannelId(NotificationChannelManager.CHANNEL_ALERTS))
        assertFalse(NotificationSoundOption.isSoundChannelId(NotificationChannelManager.CHANNEL_LIVE_UPDATES))
    }

    @Test
    fun shouldShowPromotionPermissionBanner_onlyAppearsOnApi36WhenLiveEnabledAndUnpromoted() {
        // Hidden on Android 15 and below regardless of state
        assertFalse(
            LiveUpdateSupport.shouldShowPromotionPermissionBanner(
                sdkInt = 35,
                notificationsGranted = true,
                liveActivitiesEnabled = true,
                canPostPromoted = false
            )
        )
        // Hidden if standard notification permission is still off (avoid stacked warning banners)
        assertFalse(
            LiveUpdateSupport.shouldShowPromotionPermissionBanner(
                sdkInt = 36,
                notificationsGranted = false,
                liveActivitiesEnabled = true,
                canPostPromoted = false
            )
        )
        // Hidden if user disabled live notifications in app settings
        assertFalse(
            LiveUpdateSupport.shouldShowPromotionPermissionBanner(
                sdkInt = 36,
                notificationsGranted = true,
                liveActivitiesEnabled = false,
                canPostPromoted = false
            )
        )
        // Hidden once system promoted notifications are already allowed
        assertFalse(
            LiveUpdateSupport.shouldShowPromotionPermissionBanner(
                sdkInt = 36,
                notificationsGranted = true,
                liveActivitiesEnabled = true,
                canPostPromoted = true
            )
        )
        // Shown only on Android 16+ when notifications + live toggle are on but system promotion is off
        assertTrue(
            LiveUpdateSupport.shouldShowPromotionPermissionBanner(
                sdkInt = 36,
                notificationsGranted = true,
                liveActivitiesEnabled = true,
                canPostPromoted = false
            )
        )
    }

    @Test
    fun formatShortCriticalText_producesCompactPrivacySafeChipLabels() {
        L10n.setLanguagePreference("zh")
        assertEquals(
            "高危审批",
            LiveUpdateSupport.formatShortCriticalText(
                hasPendingAction = true,
                isHighRiskAction = true,
                stepCount = 5,
                runningTaskCount = 0,
                status = "WAITING_APPROVAL"
            )
        )
        assertEquals(
            "待审批",
            LiveUpdateSupport.formatShortCriticalText(
                hasPendingAction = true,
                isHighRiskAction = false,
                stepCount = 4,
                runningTaskCount = 0,
                status = "WAITING_APPROVAL"
            )
        )
        assertEquals(
            "第 3 步",
            LiveUpdateSupport.formatShortCriticalText(
                hasPendingAction = false,
                isHighRiskAction = false,
                stepCount = 3,
                runningTaskCount = 1,
                status = "RUNNING"
            )
        )
        assertEquals(
            "运行中",
            LiveUpdateSupport.formatShortCriticalText(
                hasPendingAction = false,
                isHighRiskAction = false,
                stepCount = 0,
                runningTaskCount = 1,
                status = "RUNNING"
            )
        )

        L10n.setLanguagePreference("en")
        assertEquals(
            "Review",
            LiveUpdateSupport.formatShortCriticalText(
                hasPendingAction = true,
                isHighRiskAction = true,
                stepCount = 5,
                runningTaskCount = 0,
                status = "WAITING_APPROVAL"
            )
        )
        assertEquals(
            "Approval",
            LiveUpdateSupport.formatShortCriticalText(
                hasPendingAction = true,
                isHighRiskAction = false,
                stepCount = 4,
                runningTaskCount = 0,
                status = "WAITING_APPROVAL"
            )
        )
        assertEquals(
            "Step 3",
            LiveUpdateSupport.formatShortCriticalText(
                hasPendingAction = false,
                isHighRiskAction = false,
                stepCount = 3,
                runningTaskCount = 1,
                status = "RUNNING"
            )
        )
        assertEquals(
            "Running",
            LiveUpdateSupport.formatShortCriticalText(
                hasPendingAction = false,
                isHighRiskAction = false,
                stepCount = 0,
                runningTaskCount = 0,
                status = "RUNNING"
            )
        )
    }

    @Test
    fun segmentColors_useApprovedNonMagentaPalette() {
        assertEquals(LiveUpdateSupport.COLOR_INDIGO, LiveUpdateSupport.runningSegmentColor())

        val (stdBase, stdPending) = LiveUpdateSupport.approvalSegmentColors(isHighRiskAction = false)
        assertEquals(LiveUpdateSupport.COLOR_INDIGO, stdBase)
        assertEquals(LiveUpdateSupport.COLOR_AMBER, stdPending)

        val (highBase, highPending) = LiveUpdateSupport.approvalSegmentColors(isHighRiskAction = true)
        assertEquals(LiveUpdateSupport.COLOR_INDIGO, highBase)
        assertEquals(LiveUpdateSupport.COLOR_RED, highPending)
        assertNotEquals(stdPending, highPending)
    }

    @Test
    fun promotionConstants_matchAndroid16PlatformSpecification() {
        assertEquals(36, LiveUpdateSupport.MIN_LIVE_UPDATE_SDK)
        assertEquals("android.requestPromotedOngoing", LiveUpdateSupport.EXTRA_REQUEST_PROMOTED_ONGOING)
    }

    @Test
    fun selectPromotedCascadeId_electsSingleStickyIslandAndEscalatesApprovals() {
        val runningA = LiveUpdateSupport.PromotableActivityCandidate(
            cascadeId = "c-a",
            hasPendingAction = false,
            isHighRiskAction = false,
            updatedAtMs = 1_000L
        )
        val runningB = LiveUpdateSupport.PromotableActivityCandidate(
            cascadeId = "c-b",
            hasPendingAction = false,
            isHighRiskAction = false,
            updatedAtMs = 2_000L
        )
        val runningC = LiveUpdateSupport.PromotableActivityCandidate(
            cascadeId = "c-c",
            hasPendingAction = false,
            isHighRiskAction = false,
            updatedAtMs = 3_000L
        )

        // Empty set returns null
        assertEquals(null, LiveUpdateSupport.selectPromotedCascadeId(emptyList(), null, null))

        // Three concurrent running tasks: keeps existing island owner sticky to avoid flicker
        assertEquals(
            "c-a",
            LiveUpdateSupport.selectPromotedCascadeId(
                candidates = listOf(runningA, runningB, runningC),
                currentPromotedCascadeId = "c-a",
                preferredCascadeId = "c-c"
            )
        )

        // When current owner finishes, hands off to actively open preferred conversation
        assertEquals(
            "c-b",
            LiveUpdateSupport.selectPromotedCascadeId(
                candidates = listOf(runningB, runningC),
                currentPromotedCascadeId = "c-a",
                preferredCascadeId = "c-b"
            )
        )

        // When no current owner or preferred match, picks most recently updated candidate
        assertEquals(
            "c-c",
            LiveUpdateSupport.selectPromotedCascadeId(
                candidates = listOf(runningB, runningC),
                currentPromotedCascadeId = null,
                preferredCascadeId = null
            )
        )

        // Pending approval preempts running task
        val approvalB = runningB.copy(hasPendingAction = true)
        assertEquals(
            "c-b",
            LiveUpdateSupport.selectPromotedCascadeId(
                candidates = listOf(runningA, approvalB, runningC),
                currentPromotedCascadeId = "c-a",
                preferredCascadeId = "c-a"
            )
        )

        // High-risk approval preempts standard approval
        val highRiskC = runningC.copy(hasPendingAction = true, isHighRiskAction = true)
        assertEquals(
            "c-c",
            LiveUpdateSupport.selectPromotedCascadeId(
                candidates = listOf(runningA, approvalB, highRiskC),
                currentPromotedCascadeId = "c-b",
                preferredCascadeId = "c-b"
            )
        )
    }
}
