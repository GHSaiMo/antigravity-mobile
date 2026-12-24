package com.antigravity.mobile.data.service

import android.app.Notification
import android.content.ContextWrapper
import androidx.core.app.NotificationCompat
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class LiveUpdateEndStateSyncTest {

    @Test
    fun silentLiveEndPush_recognizesActionAndCategoryCaseInsensitively() {
        assertTrue(AntigravityMessagingService.isSilentLiveEndPush("end_live_activity", ""))
        assertTrue(AntigravityMessagingService.isSilentLiveEndPush("END_LIVE_ACTIVITY", "live_activity_end"))
        assertTrue(AntigravityMessagingService.isSilentLiveEndPush("live_activity_end", ""))
        assertTrue(AntigravityMessagingService.isSilentLiveEndPush("", "live_activity_end"))

        assertFalse(AntigravityMessagingService.isSilentLiveEndPush("dismiss_approval", "dismiss_approval"))
        assertFalse(AntigravityMessagingService.isSilentLiveEndPush("", "antigravity_complete"))
        assertFalse(AntigravityMessagingService.isSilentLiveEndPush(null, null))
    }

    @Test
    fun terminalLiveEndCategory_coversCompletedFailedCancelledProceedAndExcludesNonTerminal() {
        assertTrue(AntigravityMessagingService.isTerminalLiveEndCategory("antigravity_complete"))
        assertTrue(AntigravityMessagingService.isTerminalLiveEndCategory("antigravity_error"))
        assertTrue(AntigravityMessagingService.isTerminalLiveEndCategory("antigravity_proceed"))
        assertTrue(AntigravityMessagingService.isTerminalLiveEndCategory("task_done"))
        assertTrue(AntigravityMessagingService.isTerminalLiveEndCategory("task_finished"))
        assertTrue(AntigravityMessagingService.isTerminalLiveEndCategory("task_failed"))
        assertTrue(AntigravityMessagingService.isTerminalLiveEndCategory("task_cancelled"))
        assertTrue(AntigravityMessagingService.isTerminalLiveEndCategory("task_canceled"))

        assertFalse(AntigravityMessagingService.isTerminalLiveEndCategory("antigravity_action"))
        assertFalse(AntigravityMessagingService.isTerminalLiveEndCategory("antigravity_action_high"))
        assertFalse(AntigravityMessagingService.isTerminalLiveEndCategory("antigravity_auto_compact"))
        assertFalse(AntigravityMessagingService.isTerminalLiveEndCategory("task_stall_alert"))
        assertFalse(AntigravityMessagingService.isTerminalLiveEndCategory("cache_miss_alert"))
        assertFalse(AntigravityMessagingService.isTerminalLiveEndCategory("quota_alert"))
        assertFalse(AntigravityMessagingService.isTerminalLiveEndCategory("cockpit_alert"))
        assertFalse(AntigravityMessagingService.isTerminalLiveEndCategory(""))
    }

    @Test
    fun resolveNotificationId_isDeterministicAndNonZero() {
        val cid = "51a44af8-e7dd-417a-a261-3e53c37c7219"
        val id1 = LiveActivityNotificationManager.resolveNotificationId(cid)
        val id2 = LiveActivityNotificationManager.resolveNotificationId(cid)
        assertEquals(id1, id2)
        assertTrue(id1 > 0)
        // Empty string hashes to 0 -> must map to fallback 1001.
        assertEquals(1001, LiveActivityNotificationManager.resolveNotificationId(""))
    }

    @Test
    fun processDeadRemoteEndCancellation_cancelsMatchingOngoingAndPromotedNotifications() {
        val cid = "cas_fluid_cloud_1"
        val notifId = LiveActivityNotificationManager.resolveNotificationId(cid)

        // 1. API 36 promoted ongoing notification matching cascadeId and gatewayId
        val promotedSnap = ActiveLiveNotificationSnapshot(
            id = notifId,
            tag = null,
            channelId = NotificationChannelManager.CHANNEL_LIVE_UPDATES,
            flags = Notification.FLAG_ONGOING_EVENT or Notification.FLAG_PROMOTED_ONGOING,
            postTimeMs = 1_800_000_000_000L,
            extraCascadeId = cid,
            extraGatewayId = "gw_win_1",
            extraLiveState = LiveActivityNotificationManager.LIVE_STATE_ONGOING
        )
        assertTrue(
            LiveActivityNotificationManager.shouldCancelLiveNotificationForRemoteEnd(
                snapshot = promotedSnap,
                targetCascadeId = cid,
                incomingGatewayId = "gw_win_1",
                sdkInt = 36
            )
        )

        // 2. Legacy ongoing notification posted without extras still cancels deterministically by ID
        val legacySnap = ActiveLiveNotificationSnapshot(
            id = notifId,
            tag = null,
            channelId = NotificationChannelManager.CHANNEL_LIVE_ACTIVITY,
            flags = Notification.FLAG_ONGOING_EVENT,
            postTimeMs = 1_800_000_000_000L,
            extraCascadeId = null,
            extraGatewayId = null,
            extraLiveState = null
        )
        assertTrue(
            LiveActivityNotificationManager.shouldCancelLiveNotificationForRemoteEnd(
                snapshot = legacySnap,
                targetCascadeId = cid,
                incomingGatewayId = "gw_win_1",
                sdkInt = 34
            )
        )

        // 3. Remote Control qualified cascadeId canonicalizes to match raw cascadeId on same gateway
        val rcSnap = promotedSnap.copy(extraCascadeId = "rc~inst-win~$cid")
        assertTrue(
            LiveActivityNotificationManager.shouldCancelLiveNotificationForRemoteEnd(
                snapshot = rcSnap,
                targetCascadeId = cid,
                incomingGatewayId = "gw_win_1",
                sdkInt = 36
            )
        )
    }

    @Test
    fun processDeadRemoteEndCancellation_guardsMismatchedGatewayAlreadyEndedAndAlertChannels() {
        val cid = "cas_guard_1"
        val notifId = LiveActivityNotificationManager.resolveNotificationId(cid)

        // 1. Mismatched gatewayId MUST NOT cancel the other gateway's ongoing notification
        val otherGatewaySnap = ActiveLiveNotificationSnapshot(
            id = notifId,
            tag = null,
            channelId = NotificationChannelManager.CHANNEL_LIVE_UPDATES,
            flags = Notification.FLAG_ONGOING_EVENT or Notification.FLAG_PROMOTED_ONGOING,
            postTimeMs = 1_800_000_000_000L,
            extraCascadeId = cid,
            extraGatewayId = "gw_mac_2",
            extraLiveState = LiveActivityNotificationManager.LIVE_STATE_ONGOING
        )
        assertFalse(
            LiveActivityNotificationManager.shouldCancelLiveNotificationForRemoteEnd(
                snapshot = otherGatewaySnap,
                targetCascadeId = cid,
                incomingGatewayId = "gw_win_1",
                sdkInt = 36
            )
        )

        // 2. Already-ended 4s summary card (marked ended OR non-ongoing flags) MUST NOT be yanked early
        val endedByExtra = otherGatewaySnap.copy(
            extraGatewayId = "gw_win_1",
            extraLiveState = LiveActivityNotificationManager.LIVE_STATE_ENDED
        )
        assertFalse(
            LiveActivityNotificationManager.shouldCancelLiveNotificationForRemoteEnd(
                snapshot = endedByExtra,
                targetCascadeId = cid,
                incomingGatewayId = "gw_win_1",
                sdkInt = 36
            )
        )
        val endedByFlags = otherGatewaySnap.copy(
            extraGatewayId = "gw_win_1",
            flags = 0,
            extraLiveState = null
        )
        assertFalse(
            LiveActivityNotificationManager.shouldCancelLiveNotificationForRemoteEnd(
                snapshot = endedByFlags,
                targetCascadeId = cid,
                incomingGatewayId = "gw_win_1",
                sdkInt = 36
            )
        )

        // 3. Non-live-activity alert channel MUST NOT be touched even on ID collision
        val alertChannelSnap = otherGatewaySnap.copy(
            extraGatewayId = "gw_win_1",
            channelId = NotificationChannelManager.CHANNEL_ALERTS
        )
        assertFalse(
            LiveActivityNotificationManager.shouldCancelLiveNotificationForRemoteEnd(
                snapshot = alertChannelSnap,
                targetCascadeId = cid,
                incomingGatewayId = "gw_win_1",
                sdkInt = 36
            )
        )

        // 4. Different extraCascadeId on hash-colliding notifId MUST NOT be cancelled
        val hashCollisionSnap = otherGatewaySnap.copy(
            extraGatewayId = "gw_win_1",
            extraCascadeId = "cas_different_session"
        )
        assertFalse(
            LiveActivityNotificationManager.shouldCancelLiveNotificationForRemoteEnd(
                snapshot = hashCollisionSnap,
                targetCascadeId = cid,
                incomingGatewayId = "gw_win_1",
                sdkInt = 36
            )
        )
    }

    @Test
    fun endedSummaryCard_configuresOsLevelSetTimeoutAfter4Seconds() {
        val builder = NotificationCompat.Builder(
            ContextWrapper(null),
            NotificationChannelManager.CHANNEL_LIVE_UPDATES
        )
        LiveActivityNotificationManager.applyEndedSummaryTimeout(builder)

        // NotificationCompat.Builder stores timeout in mTimeout (passed to Notification.Builder.setTimeoutAfter).
        val timeoutField = NotificationCompat.Builder::class.java.getDeclaredField("mTimeout").apply {
            isAccessible = true
        }
        val configuredTimeoutMs = timeoutField.getLong(builder)
        assertEquals(
            LiveActivityNotificationManager.ENDED_NOTIFICATION_TIMEOUT_MS,
            configuredTimeoutMs
        )
        assertEquals(4_000L, configuredTimeoutMs)
    }

    @Test
    fun orphanSweep_clearsZombieEndedCardsAndWeeksOldOrphansWhilePreservingActiveTasks() {
        val nowMs = 1_800_000_000_000L
        val cid = "cas_orphan_1"
        val notifId = LiveActivityNotificationManager.resolveNotificationId(cid)
        val allowedIds = setOf(notifId)

        // 1. Fresh tracked ongoing task in allowedIds -> preserved
        val activeOngoing = ActiveLiveNotificationSnapshot(
            id = notifId,
            tag = null,
            channelId = NotificationChannelManager.CHANNEL_LIVE_UPDATES,
            flags = Notification.FLAG_ONGOING_EVENT or Notification.FLAG_PROMOTED_ONGOING,
            postTimeMs = nowMs - 60_000L,
            extraCascadeId = cid,
            extraGatewayId = "gw_win_1",
            extraLiveState = LiveActivityNotificationManager.LIVE_STATE_ONGOING
        )
        assertFalse(
            LiveActivityNotificationManager.shouldSweepOrphanLiveNotification(
                snapshot = activeOngoing,
                allowedNotifIds = allowedIds,
                trackedNotifIds = setOf(notifId),
                isPendingDismissCard = false,
                isForegroundPinned = false,
                nowMs = nowMs,
                sdkInt = 36
            )
        )

        // 2. Zombie ended summary card left behind after process death (>10s old) -> swept even if cache still allows ID
        val zombieEnded = activeOngoing.copy(
            flags = 0,
            postTimeMs = nowMs - 30_000L,
            extraLiveState = LiveActivityNotificationManager.LIVE_STATE_ENDED
        )
        assertTrue(
            LiveActivityNotificationManager.shouldSweepOrphanLiveNotification(
                snapshot = zombieEnded,
                allowedNotifIds = allowedIds,
                trackedNotifIds = emptySet(),
                isPendingDismissCard = false,
                isForegroundPinned = false,
                nowMs = nowMs,
                sdkInt = 36
            )
        )

        // 3. Fresh in-process 4s dismiss card -> preserved while pending
        assertFalse(
            LiveActivityNotificationManager.shouldSweepOrphanLiveNotification(
                snapshot = zombieEnded.copy(postTimeMs = nowMs - 1_500L),
                allowedNotifIds = emptySet(),
                trackedNotifIds = emptySet(),
                isPendingDismissCard = true,
                isForegroundPinned = false,
                nowMs = nowMs,
                sdkInt = 36
            )
        )

        // 4. Weeks-old stale orphaned ongoing notification (14 days old) not tracked in memory -> swept even if stale cache still lists it
        val twoWeeksMs = 14L * 24L * 60L * 60L * 1000L
        val weeksOldOrphan = activeOngoing.copy(postTimeMs = nowMs - twoWeeksMs)
        assertTrue(
            LiveActivityNotificationManager.shouldSweepOrphanLiveNotification(
                snapshot = weeksOldOrphan,
                allowedNotifIds = allowedIds,
                trackedNotifIds = emptySet(),
                isPendingDismissCard = false,
                isForegroundPinned = false,
                nowMs = nowMs,
                sdkInt = 36
            )
        )

        // 5. Alert channel notifications are never touched by live orphan sweep
        val alertSnap = weeksOldOrphan.copy(channelId = NotificationChannelManager.CHANNEL_ALERTS)
        assertFalse(
            LiveActivityNotificationManager.shouldSweepOrphanLiveNotification(
                snapshot = alertSnap,
                allowedNotifIds = emptySet(),
                trackedNotifIds = emptySet(),
                isPendingDismissCard = false,
                isForegroundPinned = false,
                nowMs = nowMs,
                sdkInt = 36
            )
        )
    }

    @Test
    fun orphanReconcile_skipsUnresolvedForeignGatewayToAvoidWrong404Cancellation() {
        // Foreign gateway with no resolved request context MUST be skipped (never query active gateway).
        assertTrue(
            LiveActivityNotificationManager.shouldSkipOrphanReconcileForUnresolvedGateway(
                notifGatewayId = "gw_mac_other",
                activeGatewayId = "gw_win_active",
                hasResolvedTargetContext = false
            )
        )
        // Cold-start where activeGatewayId is not loaded yet and targetCtx is null MUST be skipped.
        assertTrue(
            LiveActivityNotificationManager.shouldSkipOrphanReconcileForUnresolvedGateway(
                notifGatewayId = "gw_mac_other",
                activeGatewayId = null,
                hasResolvedTargetContext = false
            )
        )
        // Resolved targetCtx for foreign gateway is safe to query.
        assertFalse(
            LiveActivityNotificationManager.shouldSkipOrphanReconcileForUnresolvedGateway(
                notifGatewayId = "gw_mac_other",
                activeGatewayId = "gw_win_active",
                hasResolvedTargetContext = true
            )
        )
        // Same gateway as activeGatewayId (or legacy notification without gatewayId) is safe to query.
        assertFalse(
            LiveActivityNotificationManager.shouldSkipOrphanReconcileForUnresolvedGateway(
                notifGatewayId = "gw_win_active",
                activeGatewayId = "gw_win_active",
                hasResolvedTargetContext = false
            )
        )
        assertFalse(
            LiveActivityNotificationManager.shouldSkipOrphanReconcileForUnresolvedGateway(
                notifGatewayId = null,
                activeGatewayId = "gw_win_active",
                hasResolvedTargetContext = false
            )
        )
    }

    @Test
    fun genericSilentPush_guardsFutureSilentActionsFromFallbackBanner() {
        assertTrue(AntigravityMessagingService.isGenericSilentPush("true"))
        assertTrue(AntigravityMessagingService.isGenericSilentPush(" TRUE "))
        assertTrue(AntigravityMessagingService.isGenericSilentPush("1"))
        assertFalse(AntigravityMessagingService.isGenericSilentPush("false"))
        assertFalse(AntigravityMessagingService.isGenericSilentPush("0"))
        assertFalse(AntigravityMessagingService.isGenericSilentPush(""))
        assertFalse(AntigravityMessagingService.isGenericSilentPush(null))
    }
}
