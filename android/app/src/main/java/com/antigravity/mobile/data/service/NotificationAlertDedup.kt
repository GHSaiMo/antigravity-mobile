package com.antigravity.mobile.data.service

import java.util.concurrent.ConcurrentHashMap

/**
 * Process-local deduplication guard shared between [AntigravityMessagingService] (FCM) and
 * [LiveActivityNotificationManager] (foreground-service / WebSocket polling) so the device
 * does not chime or stack duplicate banners when:
 *  - both FCM and local polling observe the same approval or completion event; or
 *  - multiple paired gateways observe the same globally unique `cascadeId` (e.g. shared Google
 *    Cloud conversations or an older peer gateway mirroring Antigravity Remote Control).
 */
object NotificationAlertDedup {
    internal const val DEFAULT_WINDOW_MS = 15_000L
    private const val MAX_ENTRIES = 128

    private val recentPosts = ConcurrentHashMap<String, Long>()
    private val postedNotifIdsByCascade = ConcurrentHashMap<String, MutableSet<Int>>()

    /**
     * Strips Antigravity Remote Control's `rc~<instanceId>~` prefix so alerts for the same
     * underlying cascade deduplicate across direct and Remote Control gateways.
     */
    internal fun canonicalCascadeId(cascadeId: String?): String {
        val trimmed = cascadeId?.trim().orEmpty()
        if (!trimmed.startsWith("rc~")) return trimmed
        val sep = trimmed.indexOf('~', startIndex = 3)
        if (sep <= 3 || sep + 1 >= trimmed.length) return trimmed
        val raw = trimmed.substring(sep + 1).trim()
        return if (raw.isEmpty()) trimmed else raw
    }

    /**
     * Records a notification post attempt and returns `true` if the alert should be posted, or
     * `false` if an equivalent alert for the same cascade/bucket/step was already posted within
     * [windowMs] (regardless of which paired gateway delivered it).
     */
    @Synchronized
    fun shouldPost(
        cascadeId: String?,
        @Suppress("UNUSED_PARAMETER") gatewayId: String?,
        bucket: String,
        stepIndex: Int? = null,
        nowMs: Long = System.currentTimeMillis(),
        windowMs: Long = DEFAULT_WINDOW_MS
    ): Boolean {
        val cid = canonicalCascadeId(cascadeId)
        if (cid.isEmpty()) return true
        val normBucket = bucket.trim().lowercase().ifEmpty { "alert" }
        val step = stepIndex?.takeIf { it >= 0 } ?: -1

        pruneExpiredLocked(nowMs, windowMs)

        val key = makeKey(cid, normBucket, step)
        if (isFreshLocked(key, nowMs, windowMs)) {
            return false
        }

        if (recentPosts.size >= MAX_ENTRIES) {
            val oldest = recentPosts.entries.minByOrNull { it.value }?.key
            if (oldest != null) {
                recentPosts.remove(oldest)
            }
        }
        recentPosts[key] = nowMs
        return true
    }

    /** Tracks a posted Android notification ID for [cascadeId] so cross-gateway dismissals cancel it. */
    @Synchronized
    fun recordPostedNotifId(cascadeId: String?, notifId: Int) {
        val cid = canonicalCascadeId(cascadeId)
        if (cid.isEmpty()) return
        if (postedNotifIdsByCascade.size >= MAX_ENTRIES && !postedNotifIdsByCascade.containsKey(cid)) {
            postedNotifIdsByCascade.keys.firstOrNull()?.let { postedNotifIdsByCascade.remove(it) }
        }
        val ids = postedNotifIdsByCascade.getOrPut(cid) { mutableSetOf() }
        ids.add(notifId)
    }

    /** Returns and clears all tracked notification IDs previously posted for [cascadeId]. */
    @Synchronized
    fun consumePostedNotifIds(cascadeId: String?): Set<Int> {
        val cid = canonicalCascadeId(cascadeId)
        if (cid.isEmpty()) return emptySet()
        return postedNotifIdsByCascade.remove(cid)?.toSet() ?: emptySet()
    }

    /** Clears dedup entries for a cascade (e.g., on dismiss_approval or manual clear). */
    @Synchronized
    fun clearCascade(cascadeId: String?) {
        val cid = canonicalCascadeId(cascadeId)
        if (cid.isEmpty()) return
        val prefix = "$cid|"
        recentPosts.keys.removeIf { it.startsWith(prefix) }
    }

    @Synchronized
    internal fun resetForTest() {
        recentPosts.clear()
        postedNotifIdsByCascade.clear()
    }

    private fun makeKey(cid: String, bucket: String, step: Int): String {
        return "$cid|$bucket|$step"
    }

    private fun isFreshLocked(key: String, nowMs: Long, windowMs: Long): Boolean {
        val prev = recentPosts[key] ?: return false
        return nowMs - prev < windowMs
    }

    private fun pruneExpiredLocked(nowMs: Long, windowMs: Long) {
        if (recentPosts.isEmpty()) return
        recentPosts.entries.removeIf { nowMs - it.value >= windowMs }
    }
}
