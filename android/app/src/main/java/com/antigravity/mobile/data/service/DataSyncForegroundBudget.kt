package com.antigravity.mobile.data.service

import android.content.Context
import android.content.SharedPreferences
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicBoolean

/**
 * Tracks cumulative `FOREGROUND_SERVICE_TYPE_DATA_SYNC` runtime over a rolling 24-hour window
 * and enforces cooldown circuit breakers after single-session caps or OS `onTimeout()` callbacks.
 *
 * Android 15+ (API 35+) enforces a hard 6-hour cumulative `dataSync` FGS limit per rolling 24h
 * window across all starts and process restarts, throwing `ForegroundServiceDidNotStopInTimeException`
 * if a service fails to stop or is immediately restarted once quota is exhausted.
 *
 * All [SharedPreferences] opens, reads, and writes are strictly offloaded to a single-threaded
 * daemon IO executor backed by an in-memory mirror so main-thread lifecycle hooks
 * (`ChatViewModelSession`, `LiveActivityNotificationManager`, `AgentTaskForegroundService`)
 * never trigger StrictMode `DiskReadViolation` / `DiskWriteViolation` or `QueuedWork` stalls.
 */
internal object DataSyncForegroundBudget {
    internal const val PREFS_NAME = "mgy_fgs_data_sync_budget"
    internal const val IO_THREAD_NAME = "mgy-fgs-budget-io"
    private const val KEY_SEGMENTS = "usage_segments_v1"
    private const val KEY_COOLDOWN_UNTIL_MS = "cooldown_until_wall_ms_v1"

    internal const val ROLLING_WINDOW_MS = 24L * 60L * 60L * 1000L
    // Cap well below Android 15+'s 6h/24h dataSync hard limit (2h safety buffer).
    internal const val MAX_CUMULATIVE_24H_BUDGET_MS = 4L * 60L * 60L * 1000L
    // Prevent a single long/stuck overnight task from consuming the entire 24h budget at once.
    internal const val MAX_SINGLE_SESSION_MS = 90L * 60L * 1000L
    // Cooldown after hitting MAX_SINGLE_SESSION_MS so stuck tasks cannot bounce FGS in a tight loop.
    internal const val SINGLE_SESSION_COOLDOWN_MS = 15L * 60L * 1000L
    // Cooldown after Android invokes Service.onTimeout(startId, fgsType).
    internal const val SYSTEM_TIMEOUT_COOLDOWN_MS = 6L * 60L * 60L * 1000L

    private const val MAX_STORED_SEGMENTS = 32
    private const val MAX_FUTURE_SKEW_MS = 5L * 60L * 1000L

    internal data class UsageSegment(val startWallMs: Long, val endWallMs: Long)

    private val diskExecutor = Executors.newSingleThreadExecutor { runnable ->
        Thread(runnable, IO_THREAD_NAME).apply { isDaemon = true }
    }
    private val lock = Any()
    private val preloadStarted = AtomicBoolean(false)

    @Volatile
    private var appContext: Context? = null

    @Volatile
    private var appPrefs: SharedPreferences? = null

    @Volatile
    private var persistenceLoaded: Boolean = false

    private val memSegments = ArrayList<UsageSegment>()
    private var memCooldownUntilMs: Long = 0L
    private var lastMutationNowWallMs: Long = 0L

    /**
     * Captures the ApplicationContext and starts a non-blocking background preload of persisted
     * 24h usage segments and cooldown state so main-thread callers never perform disk I/O.
     */
    fun init(context: Context) {
        ensurePreloadStarted(context)
    }

    private fun resolveContext(context: Context?): Context? {
        val candidate = context?.applicationContext ?: context
        if (candidate != null && appContext == null) {
            appContext = candidate
        }
        return appContext ?: candidate
    }

    private fun ensurePreloadStarted(context: Context?) {
        val ctx = resolveContext(context) ?: return
        if (persistenceLoaded) return
        if (preloadStarted.compareAndSet(false, true)) {
            diskExecutor.execute {
                loadFromDiskOnIoThread(ctx)
            }
        }
    }

    private fun openPrefsOnIoThread(ctx: Context): SharedPreferences {
        return appPrefs ?: ctx.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE).also {
            appPrefs = it
        }
    }

    private fun loadFromDiskOnIoThread(ctx: Context) {
        try {
            val sp = openPrefsOnIoThread(ctx)
            val diskSegments = parseSegments(sp.getString(KEY_SEGMENTS, null))
            val diskCooldown = sp.getLong(KEY_COOLDOWN_UNTIL_MS, 0L)
            synchronized(lock) {
                if (diskSegments.isNotEmpty()) {
                    val merged = ArrayList<UsageSegment>(diskSegments.size + memSegments.size)
                    merged.addAll(diskSegments)
                    merged.addAll(memSegments)
                    merged.sortWith(compareBy<UsageSegment>({ it.startWallMs }, { it.endWallMs }))
                    memSegments.clear()
                    memSegments.addAll(
                        if (merged.size > MAX_STORED_SEGMENTS) {
                            merged.takeLast(MAX_STORED_SEGMENTS)
                        } else {
                            merged
                        }
                    )
                }
                if (diskCooldown > memCooldownUntilMs) {
                    memCooldownUntilMs = diskCooldown
                }
                persistenceLoaded = true
            }
        } catch (_: Throwable) {
            synchronized(lock) {
                persistenceLoaded = true
            }
        }
    }

    private fun persistOnIoThread(ctx: Context) {
        try {
            val sp = openPrefsOnIoThread(ctx)
            val serializedSegments: String
            val cooldownToPersist: Long
            synchronized(lock) {
                val snapshotNow = lastMutationNowWallMs
                if (snapshotNow > 0L) {
                    val (pruned, _) = pruneAndComputeUsedMs(memSegments, snapshotNow)
                    memSegments.clear()
                    memSegments.addAll(pruned)
                    memCooldownUntilMs = effectiveCooldownUntilMs(memCooldownUntilMs, snapshotNow)
                }
                serializedSegments = serializeSegments(memSegments)
                cooldownToPersist = memCooldownUntilMs
            }
            sp.edit()
                .putString(KEY_SEGMENTS, serializedSegments)
                .putLong(KEY_COOLDOWN_UNTIL_MS, cooldownToPersist)
                .commit()
        } catch (_: Throwable) {
            // Preserve in-memory budget tracking even if disk persistence fails.
        }
    }

    internal fun parseSegments(raw: String?): List<UsageSegment> {
        if (raw.isNullOrBlank()) return emptyList()
        val out = ArrayList<UsageSegment>()
        for (token in raw.split(',')) {
            val trimmed = token.trim()
            if (trimmed.isEmpty()) continue
            val sep = trimmed.indexOf(':')
            if (sep <= 0 || sep >= trimmed.lastIndex) continue
            val start = trimmed.substring(0, sep).toLongOrNull() ?: continue
            val end = trimmed.substring(sep + 1).toLongOrNull() ?: continue
            if (start > 0L && end > start) {
                out.add(UsageSegment(start, end))
            }
        }
        return out
    }

    internal fun serializeSegments(segments: List<UsageSegment>): String {
        if (segments.isEmpty()) return ""
        return segments.takeLast(MAX_STORED_SEGMENTS).joinToString(",") { "${it.startWallMs}:${it.endWallMs}" }
    }

    internal fun pruneAndComputeUsedMs(
        segments: List<UsageSegment>,
        nowWallMs: Long
    ): Pair<List<UsageSegment>, Long> {
        if (segments.isEmpty()) return emptyList<UsageSegment>() to 0L
        val windowStart = (nowWallMs - ROLLING_WINDOW_MS).coerceAtLeast(0L)
        val maxReasonableWallMs = nowWallMs + MAX_FUTURE_SKEW_MS
        val kept = ArrayList<UsageSegment>(segments.size)
        var totalMs = 0L
        for (seg in segments) {
            if (seg.startWallMs <= 0L || seg.endWallMs <= seg.startWallMs) continue
            // Discard entries corrupted by a major backward clock jump.
            if (seg.startWallMs > maxReasonableWallMs) continue
            val clippedEnd = seg.endWallMs.coerceAtMost(nowWallMs)
            if (clippedEnd <= windowStart) continue
            val clippedStart = seg.startWallMs.coerceAtLeast(windowStart)
            if (clippedEnd <= clippedStart) continue
            val clipped = UsageSegment(clippedStart, clippedEnd)
            kept.add(clipped)
            totalMs += (clippedEnd - clippedStart)
        }
        val bounded = if (kept.size > MAX_STORED_SEGMENTS) kept.takeLast(MAX_STORED_SEGMENTS) else kept
        return bounded to totalMs
    }

    internal fun effectiveCooldownUntilMs(storedCooldownUntilMs: Long, nowWallMs: Long): Long {
        if (storedCooldownUntilMs <= nowWallMs) return 0L
        // Clamp against huge backward clock jumps so cooldown can never exceed SYSTEM_TIMEOUT_COOLDOWN_MS.
        val maxAllowed = nowWallMs + SYSTEM_TIMEOUT_COOLDOWN_MS
        return storedCooldownUntilMs.coerceAtMost(maxAllowed)
    }

    internal fun canStartOrContinue(
        segments: List<UsageSegment>,
        activeSessionElapsedMs: Long,
        cooldownUntilWallMs: Long,
        nowWallMs: Long
    ): Boolean {
        if (activeSessionElapsedMs >= MAX_SINGLE_SESSION_MS) return false
        val effectiveCooldown = effectiveCooldownUntilMs(cooldownUntilWallMs, nowWallMs)
        if (effectiveCooldown > nowWallMs) return false
        val (_, usedPersistedMs) = pruneAndComputeUsedMs(segments, nowWallMs)
        val totalUsedMs = usedPersistedMs + activeSessionElapsedMs.coerceAtLeast(0L)
        return totalUsedMs < MAX_CUMULATIVE_24H_BUDGET_MS
    }

    fun canStartForeground(context: Context, nowWallMs: Long = System.currentTimeMillis()): Boolean {
        ensurePreloadStarted(context)
        val segmentsSnapshot: List<UsageSegment>
        val cooldownSnapshot: Long
        synchronized(lock) {
            segmentsSnapshot = ArrayList(memSegments)
            cooldownSnapshot = memCooldownUntilMs
        }
        return canStartOrContinue(
            segments = segmentsSnapshot,
            activeSessionElapsedMs = 0L,
            cooldownUntilWallMs = cooldownSnapshot,
            nowWallMs = nowWallMs
        )
    }

    fun canContinueForeground(
        context: Context,
        activeSessionElapsedMs: Long,
        nowWallMs: Long = System.currentTimeMillis()
    ): Boolean {
        ensurePreloadStarted(context)
        val segmentsSnapshot: List<UsageSegment>
        val cooldownSnapshot: Long
        synchronized(lock) {
            segmentsSnapshot = ArrayList(memSegments)
            cooldownSnapshot = memCooldownUntilMs
        }
        return canStartOrContinue(
            segments = segmentsSnapshot,
            activeSessionElapsedMs = activeSessionElapsedMs,
            cooldownUntilWallMs = cooldownSnapshot,
            nowWallMs = nowWallMs
        )
    }

    fun recordForegroundSession(
        context: Context,
        durationMs: Long,
        nowWallMs: Long = System.currentTimeMillis(),
        cooldownMs: Long = 0L
    ) {
        val ctx = resolveContext(context)
        ensurePreloadStarted(ctx)
        val clampedDuration = durationMs.coerceIn(0L, ROLLING_WINDOW_MS)
        synchronized(lock) {
            lastMutationNowWallMs = nowWallMs
            val (pruned, _) = pruneAndComputeUsedMs(memSegments, nowWallMs)
            val updated = if (clampedDuration >= 1_000L) {
                val start = (nowWallMs - clampedDuration).coerceAtLeast(1L)
                val end = nowWallMs.coerceAtLeast(start + 1L)
                (pruned + UsageSegment(start, end)).takeLast(MAX_STORED_SEGMENTS)
            } else {
                pruned
            }
            memSegments.clear()
            memSegments.addAll(updated)
            val currentCooldown = effectiveCooldownUntilMs(memCooldownUntilMs, nowWallMs)
            memCooldownUntilMs = if (cooldownMs > 0L) {
                maxOf(currentCooldown, nowWallMs + cooldownMs)
            } else {
                currentCooldown
            }
        }
        if (ctx != null) {
            diskExecutor.execute {
                persistOnIoThread(ctx)
            }
        }
    }

    fun recordSystemTimeout(
        context: Context,
        activeSessionDurationMs: Long = 0L,
        nowWallMs: Long = System.currentTimeMillis()
    ) {
        recordForegroundSession(
            context = context,
            durationMs = activeSessionDurationMs,
            nowWallMs = nowWallMs,
            cooldownMs = SYSTEM_TIMEOUT_COOLDOWN_MS
        )
    }

    internal fun flushDiskForTest() {
        diskExecutor.submit {}.get()
    }

    internal fun resetForTest() {
        flushDiskForTest()
        synchronized(lock) {
            appContext = null
            appPrefs = null
            preloadStarted.set(false)
            persistenceLoaded = false
            memSegments.clear()
            memCooldownUntilMs = 0L
            lastMutationNowWallMs = 0L
        }
    }
}
