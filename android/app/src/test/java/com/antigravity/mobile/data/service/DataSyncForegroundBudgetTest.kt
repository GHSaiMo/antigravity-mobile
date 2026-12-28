package com.antigravity.mobile.data.service

import android.content.Context
import android.content.ContextWrapper
import android.content.SharedPreferences
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.util.Collections
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit

class DataSyncForegroundBudgetTest {

    private val hourMs = 60L * 60L * 1000L
    private val minMs = 60L * 1000L

    @Before
    fun setUp() {
        DataSyncForegroundBudget.resetForTest()
    }

    @After
    fun tearDown() {
        DataSyncForegroundBudget.resetForTest()
    }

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

    @Test
    fun sharedPreferencesAccessNeverExecutesOnCallerThread() {
        val callerThread = Thread.currentThread().name
        val ctx = RecordingBudgetContext()
        val now = 1_700_000_000_000L

        DataSyncForegroundBudget.init(ctx)
        assertTrue(DataSyncForegroundBudget.canStartForeground(ctx, nowWallMs = now))
        assertTrue(DataSyncForegroundBudget.canContinueForeground(ctx, activeSessionElapsedMs = 10L * minMs, nowWallMs = now))
        DataSyncForegroundBudget.recordForegroundSession(ctx, durationMs = 20L * minMs, nowWallMs = now + 20L * minMs)
        DataSyncForegroundBudget.recordSystemTimeout(ctx, activeSessionDurationMs = 5L * minMs, nowWallMs = now + 30L * minMs)
        assertFalse(DataSyncForegroundBudget.canStartForeground(ctx, nowWallMs = now + 31L * minMs))
        DataSyncForegroundBudget.flushDiskForTest()

        assertTrue("Expected background SharedPreferences access", ctx.accessThreads.isNotEmpty())
        assertTrue(
            "SharedPreferences must never open on caller thread ($callerThread), saw: ${ctx.accessThreads}",
            ctx.accessThreads.none { it == callerThread }
        )
        assertTrue(
            "Expected dedicated budget IO thread (${DataSyncForegroundBudget.IO_THREAD_NAME}), saw: ${ctx.accessThreads}",
            ctx.accessThreads.all { it == DataSyncForegroundBudget.IO_THREAD_NAME }
        )
    }

    @Test
    fun recordedUsageAndTimeoutPersistOffMainThreadAndRestoreAfterRestart() {
        val ctx = RecordingBudgetContext()
        val now = 1_700_000_000_000L

        // Record 3.5h of cumulative usage across three sessions
        DataSyncForegroundBudget.recordForegroundSession(ctx, durationMs = 90L * minMs, nowWallMs = now - 6L * hourMs)
        DataSyncForegroundBudget.recordForegroundSession(ctx, durationMs = 90L * minMs, nowWallMs = now - 3L * hourMs)
        DataSyncForegroundBudget.recordForegroundSession(ctx, durationMs = 30L * minMs, nowWallMs = now - 1L * hourMs)
        assertTrue(DataSyncForegroundBudget.canStartForeground(ctx, nowWallMs = now))
        assertFalse(DataSyncForegroundBudget.canContinueForeground(ctx, activeSessionElapsedMs = 30L * minMs, nowWallMs = now))
        DataSyncForegroundBudget.flushDiskForTest()

        // Simulate cold process restart against the same SharedPreferences store
        DataSyncForegroundBudget.resetForTest()
        val restartedCtx = RecordingBudgetContext(stores = ctx.stores)
        DataSyncForegroundBudget.init(restartedCtx)
        DataSyncForegroundBudget.flushDiskForTest()

        assertTrue(DataSyncForegroundBudget.canStartForeground(restartedCtx, nowWallMs = now))
        assertFalse(DataSyncForegroundBudget.canContinueForeground(restartedCtx, activeSessionElapsedMs = 30L * minMs, nowWallMs = now))

        // Trigger OS timeout cooldown and verify persistence across restart
        DataSyncForegroundBudget.recordSystemTimeout(restartedCtx, activeSessionDurationMs = 5L * minMs, nowWallMs = now)
        assertFalse(DataSyncForegroundBudget.canStartForeground(restartedCtx, nowWallMs = now + 1L * hourMs))
        DataSyncForegroundBudget.flushDiskForTest()

        DataSyncForegroundBudget.resetForTest()
        val postTimeoutCtx = RecordingBudgetContext(stores = ctx.stores)
        DataSyncForegroundBudget.init(postTimeoutCtx)
        DataSyncForegroundBudget.flushDiskForTest()

        assertFalse(DataSyncForegroundBudget.canStartForeground(postTimeoutCtx, nowWallMs = now + 1L * hourMs))
        assertTrue(
            DataSyncForegroundBudget.canStartForeground(
                postTimeoutCtx,
                nowWallMs = now + DataSyncForegroundBudget.SYSTEM_TIMEOUT_COOLDOWN_MS
            )
        )
    }

    @Test
    fun concurrentWriteBeforePreloadCompletesMergesDiskStateWithoutClobbering() {
        val gate = CountDownLatch(1)
        val now = 1_700_000_000_000L
        val diskSeg1 = DataSyncForegroundBudget.UsageSegment(now - 8L * hourMs, now - 8L * hourMs + 90L * minMs)
        val diskSeg2 = DataSyncForegroundBudget.UsageSegment(now - 5L * hourMs, now - 5L * hourMs + 90L * minMs)
        val ctx = RecordingBudgetContext(firstOpenGate = gate)
        ctx.seedPrefs(
            DataSyncForegroundBudget.PREFS_NAME,
            stringValues = mapOf(
                "usage_segments_v1" to DataSyncForegroundBudget.serializeSegments(listOf(diskSeg1, diskSeg2))
            )
        )

        DataSyncForegroundBudget.init(ctx)
        // Record an additional 1h session while initial disk load is still blocked on IO
        DataSyncForegroundBudget.recordForegroundSession(ctx, durationMs = 60L * minMs, nowWallMs = now)
        // Unblock disk load and wait for queued load + persist tasks to finish in FIFO order
        gate.countDown()
        DataSyncForegroundBudget.flushDiskForTest()

        // Total persisted usage is 1.5h + 1.5h + 1.0h = 4.0h -> budget exhausted immediately
        assertFalse(DataSyncForegroundBudget.canStartForeground(ctx, nowWallMs = now + 1_000L))

        // Verify merged segments were persisted to disk and survive restart
        DataSyncForegroundBudget.resetForTest()
        val reopenedCtx = RecordingBudgetContext(stores = ctx.stores)
        DataSyncForegroundBudget.init(reopenedCtx)
        DataSyncForegroundBudget.flushDiskForTest()
        assertFalse(DataSyncForegroundBudget.canStartForeground(reopenedCtx, nowWallMs = now + 1_000L))
    }

    private class RecordingBudgetContext(
        val stores: ConcurrentHashMap<String, InMemorySharedPreferences> = ConcurrentHashMap(),
        private val firstOpenGate: CountDownLatch? = null
    ) : ContextWrapper(null) {
        val accessThreads: MutableList<String> = Collections.synchronizedList(mutableListOf())

        @Volatile
        private var waitedOnce = false

        fun seedPrefs(
            name: String,
            stringValues: Map<String, String> = emptyMap(),
            longValues: Map<String, Long> = emptyMap()
        ) {
            val sp = stores.computeIfAbsent(name) { InMemorySharedPreferences() }
            val editor = sp.edit()
            stringValues.forEach { (k, v) -> editor.putString(k, v) }
            longValues.forEach { (k, v) -> editor.putLong(k, v) }
            editor.commit()
        }

        override fun getApplicationContext(): Context = this

        override fun getSharedPreferences(name: String?, mode: Int): SharedPreferences {
            accessThreads.add(Thread.currentThread().name)
            if (firstOpenGate != null && !waitedOnce) {
                waitedOnce = true
                firstOpenGate.await(5, TimeUnit.SECONDS)
            }
            return stores.computeIfAbsent(name ?: "default") { InMemorySharedPreferences() }
        }
    }

    private class InMemorySharedPreferences : SharedPreferences {
        private val data = ConcurrentHashMap<String, Any>()
        override fun getAll(): MutableMap<String, *> = HashMap(data)
        override fun getString(key: String?, defValue: String?): String? =
            if (key == null) defValue else (data[key] as? String) ?: defValue

        @Suppress("UNCHECKED_CAST")
        override fun getStringSet(key: String?, defValues: MutableSet<String>?): MutableSet<String>? =
            if (key == null) defValues else (data[key] as? Set<String>)?.toMutableSet() ?: defValues

        override fun getInt(key: String?, defValue: Int): Int =
            if (key == null) defValue else (data[key] as? Int) ?: defValue

        override fun getLong(key: String?, defValue: Long): Long =
            if (key == null) defValue else (data[key] as? Long) ?: defValue

        override fun getFloat(key: String?, defValue: Float): Float =
            if (key == null) defValue else (data[key] as? Float) ?: defValue

        override fun getBoolean(key: String?, defValue: Boolean): Boolean =
            if (key == null) defValue else (data[key] as? Boolean) ?: defValue

        override fun contains(key: String?): Boolean = key != null && data.containsKey(key)

        override fun edit(): SharedPreferences.Editor = object : SharedPreferences.Editor {
            private val pending = LinkedHashMap<String, Any?>()
            private var clearAll = false
            override fun putString(key: String?, value: String?) = apply { if (key != null) pending[key] = value }
            override fun putStringSet(key: String?, values: MutableSet<String>?) = apply { if (key != null) pending[key] = values?.toSet() }
            override fun putInt(key: String?, value: Int) = apply { if (key != null) pending[key] = value }
            override fun putLong(key: String?, value: Long) = apply { if (key != null) pending[key] = value }
            override fun putFloat(key: String?, value: Float) = apply { if (key != null) pending[key] = value }
            override fun putBoolean(key: String?, value: Boolean) = apply { if (key != null) pending[key] = value }
            override fun remove(key: String?) = apply { if (key != null) pending[key] = null }
            override fun clear() = apply { clearAll = true }
            override fun commit(): Boolean {
                apply()
                return true
            }

            override fun apply() {
                if (clearAll) data.clear()
                for ((k, v) in pending) {
                    if (v == null) data.remove(k) else data[k] = v
                }
            }
        }

        override fun registerOnSharedPreferenceChangeListener(listener: SharedPreferences.OnSharedPreferenceChangeListener?) {}
        override fun unregisterOnSharedPreferenceChangeListener(listener: SharedPreferences.OnSharedPreferenceChangeListener?) {}
    }
}
