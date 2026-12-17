package com.antigravity.mobile.data.service

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

class FcmTokenAndDedupTest {

    @Before
    fun setUp() {
        NotificationAlertDedup.resetForTest()
    }

    @Test
    fun dedupSuppressesDuplicateWithinWindowAcrossFcmAndLocalPoll() {
        val base = 1_800_000_000_000L

        // 1. FCM posts an approval alert with explicit gatewayId and stepIndex
        assertTrue(
            NotificationAlertDedup.shouldPost(
                cascadeId = "cas-1",
                gatewayId = "gw_mac1",
                bucket = "action",
                stepIndex = 4,
                nowMs = base
            )
        )

        // 2. Local FGS poll sees the exact same approval 3s later without gatewayId -> suppressed
        assertFalse(
            NotificationAlertDedup.shouldPost(
                cascadeId = "cas-1",
                gatewayId = null,
                bucket = "action",
                stepIndex = 4,
                nowMs = base + 3_000L
            )
        )

        // 3. Different stepIndex (step 6) on same cascade -> allowed immediately
        assertTrue(
            NotificationAlertDedup.shouldPost(
                cascadeId = "cas-1",
                gatewayId = "gw_mac1",
                bucket = "action",
                stepIndex = 6,
                nowMs = base + 4_000L
            )
        )

        // 4. Completion bucket on same cascade -> allowed immediately
        assertTrue(
            NotificationAlertDedup.shouldPost(
                cascadeId = "cas-1",
                gatewayId = "gw_mac1",
                bucket = "complete",
                stepIndex = null,
                nowMs = base + 5_000L
            )
        )

        // 5. Same completion event after 15s dedup window expires -> allowed again
        assertTrue(
            NotificationAlertDedup.shouldPost(
                cascadeId = "cas-1",
                gatewayId = "gw_mac1",
                bucket = "complete",
                stepIndex = null,
                nowMs = base + 21_000L
            )
        )
    }

    @Test
    fun dedupCrossMatchesLocalFirstThenFcmAndResetsOnClearCascade() {
        val base = 1_800_100_000_000L

        // Local poll posts first without gatewayId
        assertTrue(
            NotificationAlertDedup.shouldPost(
                cascadeId = "cas-2",
                gatewayId = null,
                bucket = "complete",
                stepIndex = null,
                nowMs = base
            )
        )

        // FCM arrives 2s later with gatewayId -> suppressed
        assertFalse(
            NotificationAlertDedup.shouldPost(
                cascadeId = "cas-2",
                gatewayId = "gw_mac2",
                bucket = "complete",
                stepIndex = null,
                nowMs = base + 2_000L
            )
        )

        // Clearing cascade resets dedup state (e.g., on dismiss_approval)
        NotificationAlertDedup.clearCascade("cas-2")
        assertTrue(
            NotificationAlertDedup.shouldPost(
                cascadeId = "cas-2",
                gatewayId = "gw_mac2",
                bucket = "complete",
                stepIndex = null,
                nowMs = base + 3_000L
            )
        )
    }

    @Test
    fun dedupAllowsBlankCascadeIdAlways() {
        val base = 1_800_200_000_000L
        assertTrue(NotificationAlertDedup.shouldPost(null, "gw_1", "quota", null, base))
        assertTrue(NotificationAlertDedup.shouldPost("", "gw_1", "quota", null, base + 100L))
    }

    @Test
    fun dedupSuppressesSameCascadeAcrossDifferentGateways() {
        val base = 1_800_300_000_000L

        // Host B (Windows) pushes completion for a shared/mirrored cascadeId
        assertTrue(
            NotificationAlertDedup.shouldPost(
                cascadeId = "51a44af8-e7dd-417a-a261-3e53c37c7219",
                gatewayId = "gw_windows",
                bucket = "complete",
                stepIndex = null,
                nowMs = base
            )
        )

        // Peer A (Mac) pushes completion for the exact same cascadeId 600ms later -> suppressed
        assertFalse(
            NotificationAlertDedup.shouldPost(
                cascadeId = "51a44af8-e7dd-417a-a261-3e53c37c7219",
                gatewayId = "gw_macmini",
                bucket = "complete",
                stepIndex = null,
                nowMs = base + 600L
            )
        )

        // Same cascade action step across different gateways -> suppressed
        assertTrue(
            NotificationAlertDedup.shouldPost(
                cascadeId = "51a44af8-e7dd-417a-a261-3e53c37c7219",
                gatewayId = "gw_windows",
                bucket = "action",
                stepIndex = 2,
                nowMs = base + 1_000L
            )
        )
        assertFalse(
            NotificationAlertDedup.shouldPost(
                cascadeId = "51a44af8-e7dd-417a-a261-3e53c37c7219",
                gatewayId = "gw_macmini",
                bucket = "action",
                stepIndex = 2,
                nowMs = base + 1_500L
            )
        )

        // Distinct cascadeId on peer A -> still allowed
        assertTrue(
            NotificationAlertDedup.shouldPost(
                cascadeId = "99999999-e7dd-417a-a261-3e53c37c7219",
                gatewayId = "gw_macmini",
                bucket = "complete",
                stepIndex = null,
                nowMs = base + 1_600L
            )
        )

        // Posted notification IDs are tracked and consumed per cascadeId for cross-gateway dismissal
        NotificationAlertDedup.recordPostedNotifId("51a44af8-e7dd-417a-a261-3e53c37c7219", 101)
        NotificationAlertDedup.recordPostedNotifId("51a44af8-e7dd-417a-a261-3e53c37c7219", 202)
        val consumed = NotificationAlertDedup.consumePostedNotifIds("51a44af8-e7dd-417a-a261-3e53c37c7219")
        assertTrue(consumed.contains(101) && consumed.contains(202))
        assertTrue(NotificationAlertDedup.consumePostedNotifIds("51a44af8-e7dd-417a-a261-3e53c37c7219").isEmpty())
    }

    @Test
    fun dedupCanonicalizesRemoteControlQualifiedCascadeIds() {
        val base = 1_800_400_000_000L
        val rawId = "51a44af8-e7dd-417a-a261-3e53c37c7219"
        val rcId = "rc~inst-googlebook-1~$rawId"

        assertEquals(rawId, NotificationAlertDedup.canonicalCascadeId(rcId))
        assertEquals(rawId, NotificationAlertDedup.canonicalCascadeId(rawId))
        assertEquals("rc~malformed", NotificationAlertDedup.canonicalCascadeId("rc~malformed"))
        assertEquals("rc~~emptyInst", NotificationAlertDedup.canonicalCascadeId("rc~~emptyInst"))

        // Remote Control host gateway posts action alert with rc~ qualified ID
        assertTrue(
            NotificationAlertDedup.shouldPost(
                cascadeId = rcId,
                gatewayId = "gw_mac",
                bucket = "action",
                stepIndex = 7,
                nowMs = base
            )
        )

        // Direct gateway on the peer machine posts the same action step with raw UUID -> suppressed
        assertFalse(
            NotificationAlertDedup.shouldPost(
                cascadeId = rawId,
                gatewayId = "gw_peer",
                bucket = "action",
                stepIndex = 7,
                nowMs = base + 800L
            )
        )

        // Posted notification IDs recorded under rc~ ID can be dismissed via raw UUID and vice versa
        NotificationAlertDedup.recordPostedNotifId(rcId, 303)
        val consumed = NotificationAlertDedup.consumePostedNotifIds(rawId)
        assertTrue(consumed.contains(303))

        // Clearing via raw UUID clears dedup entry recorded under rc~ ID
        NotificationAlertDedup.clearCascade(rawId)
        assertTrue(
            NotificationAlertDedup.shouldPost(
                cascadeId = rcId,
                gatewayId = "gw_mac",
                bucket = "action",
                stepIndex = 7,
                nowMs = base + 1_200L
            )
        )
    }
}
