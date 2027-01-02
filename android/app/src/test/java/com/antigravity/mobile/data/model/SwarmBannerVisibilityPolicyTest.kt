package com.antigravity.mobile.data.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class SwarmBannerVisibilityPolicyTest {

    private val idle11 = SwarmBrief(
        active = true,
        coordinatorId = "c1",
        title = "Squad",
        workingCount = 0,
        totalMembers = 3,
        latestSeq = 11,
        attentionCount = 0
    )

    private val active11 = idle11.copy(workingCount = 2)
    private val attention11 = idle11.copy(attentionCount = 1)
    private val idle12 = idle11.copy(latestSeq = 12)

    @Test
    fun idleBannerIsNeverAutoHiddenByDefault() {
        assertTrue(idle11.isIdle)
        assertFalse(idle11.isLive)
        assertFalse(SwarmBannerVisibilityPolicy.isHidden(null, idle11))
    }

    @Test
    fun manualHideOnIdlePersistsAndAutoWakesOnActivityOrSeqBump() {
        val rec = SwarmBannerVisibilityPolicy.makeHideRecord(idle11, nowMs = 1000L)
        assertTrue(rec.allowAutoWakeOnActive)
        assertTrue(SwarmBannerVisibilityPolicy.isHidden(rec, idle11))

        assertTrue(SwarmBannerVisibilityPolicy.shouldAutoWake(rec, active11))
        assertFalse(SwarmBannerVisibilityPolicy.isHidden(rec, active11))

        assertTrue(SwarmBannerVisibilityPolicy.shouldAutoWake(rec, attention11))
        assertTrue(SwarmBannerVisibilityPolicy.shouldAutoWake(rec, idle12))
    }

    @Test
    fun manualHideWhileActiveStaysHiddenUntilUserShows() {
        val rec = SwarmBannerVisibilityPolicy.makeHideRecord(active11, nowMs = 2000L)
        assertFalse(rec.allowAutoWakeOnActive)
        assertFalse(SwarmBannerVisibilityPolicy.shouldAutoWake(rec, active11))
        assertTrue(SwarmBannerVisibilityPolicy.isHidden(rec, active11))
        assertTrue(SwarmBannerVisibilityPolicy.isHidden(rec, idle12))
    }

    @Test
    fun prunedKeepsNewestEntriesUpToLimit() {
        val map = (0 until 140).associate { i ->
            "c-$i" to SwarmBannerHideRecord(hiddenAtSeq = i, allowAutoWakeOnActive = true, updatedAt = i.toLong())
        }
        val kept = SwarmBannerVisibilityPolicy.pruned(map, limit = 128)
        assertEquals(128, kept.size)
        assertTrue(kept.containsKey("c-139"))
        assertFalse(kept.containsKey("c-0"))
    }
}
