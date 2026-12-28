package com.antigravity.mobile.data.service

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class DataSyncForegroundBudgetTest {

    private val hourMs = 60L * 60L * 1000L
    private val minMs = 60L * 1000L

    @Test
    fun segmentSerializationRoundTripsAndIgnoresMalformedTokens() {
        val segments = listOf(
            DataSyncForegroundBudget.UsageSegment(1_000L, 5_000L),
            DataSyncForegroundBudget.UsageSegment(10_000L, 90_000L)
        )
        val encoded = DataSyncForegroundBudget.serializeSegments(segments)
        assertEquals(segments, DataSyncForegroundBudget.parseSegments(encoded))
        assertEquals(
            segments,
            DataSyncForegroundBudget.parseSegments("bad,100:50,0:20,$encoded,abc:def")
        )
    }

    @Test
    fun rolling24hWindowPrunesExpiredSegmentsAndClipsPartialBoundary() {
        val now = 48L * hourMs
        val segments = listOf(
            // Fully expired (> 24h ago)
            DataSyncForegroundBudget.UsageSegment(10L * hourMs, 12L * hourMs),
            // Straddles the 24h boundary (23h..25h -> only 24h..25h = 1h counts)
            DataSyncForegroundBudget.UsageSegment(23L * hourMs, 25L * hourMs),
            // Entirely inside window (1.5h)
            DataSyncForegroundBudget.UsageSegment(40L * hourMs, 40L * hourMs + 90L * minMs),
            // Future-corrupted entry (> now + 5m) must be dropped
            DataSyncForegroundBudget.UsageSegment(now + 2L * hourMs, now + 3L * hourMs)
        )
        val (pruned, usedMs) = DataSyncForegroundBudget.pruneAndComputeUsedMs(segments, now)
        assertEquals(2, pruned.size)
        assertEquals(150L * minMs, usedMs)
    }

    @Test
    fun blocksStartOrContinueOnceSingleSessionOrCumulative4hCapReached() {
        val now = 30L * hourMs
        // Single session cap (90m) blocks continuation immediately even with zero prior usage
        assertFalse(
            DataSyncForegroundBudget.canStartOrContinue(
                segments = emptyList(),
                activeSessionElapsedMs = DataSyncForegroundBudget.MAX_SINGLE_SESSION_MS,
                cooldownUntilWallMs = 0L,
                nowWallMs = now
            )
        )

        // Three prior sessions totaling 3.5h -> allowed to start, blocks after 30m active (= 4h total)
        val priorSegments = listOf(
            DataSyncForegroundBudget.UsageSegment(now - 10L * hourMs, now - 10L * hourMs + 90L * minMs),
            DataSyncForegroundBudget.UsageSegment(now - 6L * hourMs, now - 6L * hourMs + 90L * minMs),
            DataSyncForegroundBudget.UsageSegment(now - 2L * hourMs, now - 2L * hourMs + 30L * minMs)
        )
        assertTrue(
            DataSyncForegroundBudget.canStartOrContinue(
                segments = priorSegments,
                activeSessionElapsedMs = 0L,
                cooldownUntilWallMs = 0L,
                nowWallMs = now
            )
        )
        assertFalse(
            DataSyncForegroundBudget.canStartOrContinue(
                segments = priorSegments,
                activeSessionElapsedMs = 30L * minMs,
                cooldownUntilWallMs = 0L,
                nowWallMs = now
            )
        )

        // Once the earliest 90m segment ages past 24h, budget recovers cleanly
        val later = now + 15L * hourMs
        assertTrue(
            DataSyncForegroundBudget.canStartOrContinue(
                segments = priorSegments,
                activeSessionElapsedMs = 0L,
                cooldownUntilWallMs = 0L,
                nowWallMs = later
            )
        )
    }

    @Test
    fun systemTimeoutCooldownBlocksRestartAndClampsAgainstBackwardClockJump() {
        val now = 100L * hourMs
        val timeoutUntil = now + DataSyncForegroundBudget.SYSTEM_TIMEOUT_COOLDOWN_MS

        assertFalse(
            DataSyncForegroundBudget.canStartOrContinue(
                segments = emptyList(),
                activeSessionElapsedMs = 0L,
                cooldownUntilWallMs = timeoutUntil,
                nowWallMs = now + 1L * hourMs
            )
        )
        assertTrue(
            DataSyncForegroundBudget.canStartOrContinue(
                segments = emptyList(),
                activeSessionElapsedMs = 0L,
                cooldownUntilWallMs = timeoutUntil,
                nowWallMs = timeoutUntil
            )
        )

        // If wall clock jumps backward by 10 days, effective cooldown is clamped to SYSTEM_TIMEOUT_COOLDOWN_MS
        val farFutureStored = now + 10L * 24L * hourMs
        assertEquals(
            now + DataSyncForegroundBudget.SYSTEM_TIMEOUT_COOLDOWN_MS,
            DataSyncForegroundBudget.effectiveCooldownUntilMs(farFutureStored, now)
        )
    }
}
