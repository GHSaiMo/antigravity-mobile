package com.antigravity.mobile.data.service

import java.util.concurrent.ConcurrentHashMap

/**
 * Process-local deduplication guard shared between [AntigravityMessagingService] (FCM) and
 * [LiveActivityNotificationManager] (foreground-service / WebSocket polling) so the `direct`
 * flavor does not chime twice when both FCM and local polling observe the exact same approval
 * or terminal completion event within a few seconds.
 */
object NotificationAlertDedup {
    internal const val DEFAULT_WINDOW_MS = 15_000L
    private const val MAX_ENTRIES = 128

    private val recentPosts = ConcurrentHashMap<String, Long>()

    /**
     * Records a notification post attempt and returns `true` if the alert should be posted, or
     * `false` if an equivalent alert for the same cascade/bucket/step was already posted within
     * [windowMs].
     */
    @Synchronized
    fun shouldPost(
        cascadeId: String?,
        gatewayId: String?,
        bucket: String,
        stepIndex: Int? = null,
        nowMs: Long = System.currentTimeMillis(),
        windowMs: Long = DEFAULT_WINDOW_MS
    ): Boolean {
        val cid = cascadeId?.trim().orEmpty()
        if (cid.isEmpty()) return true
        val normBucket = bucket.trim().lowercase().ifEmpty { "alert" }
        val gw = gatewayId?.trim().orEmpty()
        val step = stepIndex?.takeIf { it >= 0 } ?: -1

        pruneExpiredLocked(nowMs, windowMs)

        val exactKey = makeKey(gw, cid, normBucket, step)
        if (isFreshLocked(exactKey, nowMs, windowMs)) {
            return false
        }

        // Cross-match when one producer knows gatewayId (FCM) and the other omitted it (local poll),
        // or when one carries stepIndex and the other is a terminal completion/error without stepIndex.
        val wildcardGwKey = makeKey("", cid, normBucket, step)
        if (gw.isNotEmpty() && isFreshLocked(wildcardGwKey, nowMs, windowMs)) {
            recentPosts[exactKey] = nowMs
            return false
        }
        if (gw.isEmpty()) {
            val suffix = "|$cid|$normBucket|$step"
            for ((k, ts) in recentPosts) {
                if (k.endsWith(suffix) && nowMs - ts < windowMs) {
                    recentPosts[exactKey] = nowMs
                    return false
                }
            }
        }

        if (recentPosts.size >= MAX_ENTRIES) {
            val oldest = recentPosts.entries.minByOrNull { it.value }?.key
            if (oldest != null) {
                recentPosts.remove(oldest)
            }
        }
        recentPosts[exactKey] = nowMs
        return true
    }

    /** Clears dedup entries for a cascade (e.g., on dismiss_approval or manual clear). */
    @Synchronized
    fun clearCascade(cascadeId: String?) {
        val cid = cascadeId?.trim().orEmpty()
        if (cid.isEmpty()) return
        val needle = "|$cid|"
        recentPosts.keys.removeIf { it.contains(needle) }
    }

    @Synchronized
    internal fun resetForTest() {
        recentPosts.clear()
    }

    private fun makeKey(gw: String, cid: String, bucket: String, step: Int): String {
        return "$gw|$cid|$bucket|$step"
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
