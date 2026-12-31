package com.antigravity.mobile.widget

import com.antigravity.mobile.data.model.CockpitQuotaBucket
import com.antigravity.mobile.data.model.CockpitQuotaResponse
import com.antigravity.mobile.data.model.ConversationItem
import com.antigravity.mobile.data.model.ConversationStatus
import com.antigravity.mobile.data.model.QuotaBucketKind
import kotlinx.serialization.Serializable
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale
import kotlin.math.roundToInt

/**
 * Three responsive layout tiers shared by both Multigravity Home Screen widgets:
 * - [COMPACT_2X2]: 2x2 cell footprint (compact glanceable view)
 * - [MEDIUM_4X2]: 4x2 cell footprint (full dual-window quota or 3 active chat rows)
 * - [LARGE_4X4]: 4x4 cell footprint (quota + active chats combined, or 5 active chat rows + summary pills)
 */
enum class WidgetSizeTier {
    COMPACT_2X2,
    MEDIUM_4X2,
    LARGE_4X4;

    companion object {
        const val MEDIUM_MIN_WIDTH_DP = 215f
        const val LARGE_MIN_HEIGHT_DP = 210f

        fun resolve(widthDp: Float, heightDp: Float): WidgetSizeTier = when {
            widthDp >= MEDIUM_MIN_WIDTH_DP && heightDp >= LARGE_MIN_HEIGHT_DP -> LARGE_4X4
            widthDp >= MEDIUM_MIN_WIDTH_DP -> MEDIUM_4X2
            else -> COMPACT_2X2
        }
    }
}

/**
 * Even-pace cursor evaluation for a 5-hour or 7-day quota window.
 */
data class QuotaPaceAssessment(
    val actualRemainingPercent: Double,
    val expectedRemainingPercent: Double,
    val paceDeltaPercent: Double,
    val isOverPacing: Boolean
)

@Serializable
data class QuotaWidgetBucketSnapshot(
    val remainingPercent: Double,
    val resetEpochMs: Long? = null,
    val resetFriendly: String? = null,
    val isAvailable: Boolean = true
) {
    val clampedFraction: Float
        get() = (remainingPercent / 100.0).coerceIn(0.0, 1.0).toFloat()

    val roundedPercent: Int
        get() = remainingPercent.roundToInt().coerceIn(0, 100)

    fun evaluatePace(totalWindowHours: Double, nowEpochMs: Long): QuotaPaceAssessment? {
        val resetMs = resetEpochMs ?: return null
        if (!isAvailable || totalWindowHours <= 0.0) return null
        val totalWindowMs = totalWindowHours * 3_600_000.0
        val remainingMs = (resetMs - nowEpochMs).toDouble()
        if (remainingMs <= 0.0 || remainingMs > totalWindowMs) return null

        val elapsedFraction = ((totalWindowMs - remainingMs) / totalWindowMs).coerceIn(0.0, 1.0)
        val expectedRemaining = ((1.0 - elapsedFraction) * 100.0).coerceIn(0.0, 100.0)
        val actualRemaining = remainingPercent.coerceIn(0.0, 100.0)
        val delta = expectedRemaining - actualRemaining
        return QuotaPaceAssessment(
            actualRemainingPercent = actualRemaining,
            expectedRemainingPercent = expectedRemaining,
            paceDeltaPercent = delta,
            isOverPacing = delta > 1.0
        )
    }

    fun formatCompactReset(nowEpochMs: Long): String {
        val resetMs = resetEpochMs
        if (resetMs != null && resetMs > 0L) {
            val remainingSec = ((resetMs - nowEpochMs) / 1000L)
            if (remainingSec <= 0L) return ""
            val days = remainingSec / 86_400L
            val hours = (remainingSec % 86_400L) / 3_600L
            val minutes = (remainingSec % 3_600L) / 60L
            return when {
                days > 0L && hours > 0L -> "${days}d ${hours}h"
                days > 0L -> "${days}d"
                hours > 0L && minutes > 0L -> "${hours}h ${minutes}m"
                hours > 0L -> "${hours}h"
                minutes > 0L -> "${minutes}m"
                else -> "<1m"
            }
        }
        return resetFriendly?.trim().orEmpty()
    }
}

@Serializable
data class QuotaWidgetPoolSnapshot(
    val kindKey: String,
    val label: String,
    val fiveHour: QuotaWidgetBucketSnapshot? = null,
    val weekly: QuotaWidgetBucketSnapshot? = null
) {
    val hasAnyBucket: Boolean
        get() = (fiveHour?.isAvailable == true) || (weekly?.isAvailable == true)
}

@Serializable
data class QuotaWidgetSnapshot(
    val isPaired: Boolean = false,
    val isDemoMode: Boolean = false,
    val updatedAtEpochMs: Long = 0L,
    val accountEmail: String? = null,
    val subscriptionTier: String? = null,
    val isFreeTier: Boolean = false,
    val activeHostLabel: String? = null,
    val activeGatewayId: String? = null,
    val gemini: QuotaWidgetPoolSnapshot? = null,
    val claude: QuotaWidgetPoolSnapshot? = null
) {
    val hasQuotaData: Boolean
        get() = (gemini?.hasAnyBucket == true) || (claude?.hasAnyBucket == true)

    fun resolvePreferredPool(preferredKind: QuotaBucketKind): QuotaWidgetPoolSnapshot? {
        return when (preferredKind) {
            QuotaBucketKind.CLAUDE_5H,
            QuotaBucketKind.CLAUDE_WEEKLY -> {
                claude?.takeIf { it.hasAnyBucket } ?: gemini?.takeIf { it.hasAnyBucket }
            }
            QuotaBucketKind.GEMINI_5H,
            QuotaBucketKind.GEMINI_WEEKLY -> {
                gemini?.takeIf { it.hasAnyBucket } ?: claude?.takeIf { it.hasAnyBucket }
            }
            QuotaBucketKind.AUTO -> {
                val g = gemini?.takeIf { it.hasAnyBucket }
                val c = claude?.takeIf { it.hasAnyBucket }
                when {
                    g == null -> c
                    c == null -> g
                    else -> {
                        val gMin = minOf(
                            g.fiveHour?.takeIf { it.isAvailable }?.remainingPercent ?: Double.MAX_VALUE,
                            g.weekly?.takeIf { it.isAvailable }?.remainingPercent ?: Double.MAX_VALUE
                        )
                        val cMin = minOf(
                            c.fiveHour?.takeIf { it.isAvailable }?.remainingPercent ?: Double.MAX_VALUE,
                            c.weekly?.takeIf { it.isAvailable }?.remainingPercent ?: Double.MAX_VALUE
                        )
                        if (cMin < gMin) c else g
                    }
                }
            }
        }
    }

    fun resolveSecondaryPool(preferredKind: QuotaBucketKind): QuotaWidgetPoolSnapshot? {
        val primary = resolvePreferredPool(preferredKind) ?: return null
        val other = if (primary.kindKey == POOL_CLAUDE) gemini else claude
        return other?.takeIf { it.hasAnyBucket && it.kindKey != primary.kindKey }
    }

    fun displayAccountEmail(masked: Boolean): String? {
        val raw = accountEmail?.trim()?.takeIf { it.isNotEmpty() } ?: return null
        return if (masked) WidgetSnapshotBuilder.maskEmail(raw) else raw
    }

    fun shortTierLabel(): String? {
        val raw = subscriptionTier?.trim().orEmpty()
        if (raw.isEmpty()) return if (isFreeTier) "Free" else null
        val upper = raw.uppercase(Locale.US)
        return when {
            upper.contains("ULTRA") -> "Ultra"
            upper.contains("PRO") -> "Pro"
            upper.contains("ENTERPRISE") -> "Enterprise"
            upper.contains("TEAM") -> "Team"
            upper.contains("FREE") -> "Free"
            else -> raw.take(12)
        }
    }

    fun isStale(nowEpochMs: Long, thresholdMs: Long = WidgetSnapshotBuilder.STALE_THRESHOLD_MS): Boolean {
        return updatedAtEpochMs > 0L && (nowEpochMs - updatedAtEpochMs) > thresholdMs
    }

    companion object {
        const val POOL_GEMINI = "gemini"
        const val POOL_CLAUDE = "claude"
    }
}

@Serializable
enum class AgentWidgetConversationStatus {
    ACTION,
    RUNNING,
    ERROR,
    UNREAD,
    IDLE,
    CANCELLED;

    val sortPriority: Int
        get() = when (this) {
            ACTION -> 0
            RUNNING -> 1
            ERROR -> 2
            UNREAD -> 3
            IDLE -> 4
            CANCELLED -> 5
        }
}

@Serializable
data class AgentWidgetConversationItem(
    val id: String,
    val title: String,
    val workspaceName: String = "Chat",
    val status: AgentWidgetConversationStatus = AgentWidgetConversationStatus.IDLE,
    val stepCount: Int = 0,
    val isUnread: Boolean = false,
    val hasSwarm: Boolean = false,
    val swarmWorkingCount: Int = 0,
    val lastModifiedEpochMs: Long = 0L,
    val gatewayId: String? = null
)

@Serializable
data class AgentConversationsWidgetSnapshot(
    val isPaired: Boolean = false,
    val isDemoMode: Boolean = false,
    val updatedAtEpochMs: Long = 0L,
    val activeHostLabel: String? = null,
    val activeGatewayId: String? = null,
    val actionCount: Int = 0,
    val runningCount: Int = 0,
    val errorCount: Int = 0,
    val unreadCount: Int = 0,
    val totalCount: Int = 0,
    val items: List<AgentWidgetConversationItem> = emptyList()
) {
    val activeAttentionTotal: Int
        get() = actionCount + runningCount + errorCount

    fun isStale(nowEpochMs: Long, thresholdMs: Long = WidgetSnapshotBuilder.STALE_THRESHOLD_MS): Boolean {
        return updatedAtEpochMs > 0L && (nowEpochMs - updatedAtEpochMs) > thresholdMs
    }
}

object WidgetSnapshotBuilder {
    const val FIVE_HOUR_WINDOW_HOURS = 5.0
    const val WEEKLY_WINDOW_HOURS = 168.0
    const val STALE_THRESHOLD_MS = 30L * 60L * 1000L
    const val MAX_WIDGET_CONVERSATIONS = 5

    private val CLOCK_FMT: DateTimeFormatter = DateTimeFormatter.ofPattern("HH:mm", Locale.US)

    fun maskEmail(email: String): String {
        val atIdx = email.indexOf('@')
        if (atIdx <= 0) return "***"
        val user = email.substring(0, atIdx)
        val domain = email.substring(atIdx)
        val maskedUser = when {
            user.length <= 2 -> "${user.first()}***"
            user.length <= 5 -> "${user.take(2)}***"
            else -> "${user.take(2)}***${user.takeLast(2)}"
        }
        return "$maskedUser$domain"
    }

    fun formatUpdatedClock(
        updatedAtEpochMs: Long,
        zoneId: ZoneId = ZoneId.systemDefault()
    ): String {
        if (updatedAtEpochMs <= 0L) return ""
        return runCatching {
            Instant.ofEpochMilli(updatedAtEpochMs).atZone(zoneId).format(CLOCK_FMT)
        }.getOrDefault("")
    }

    fun formatCompactAge(
        epochMs: Long,
        nowEpochMs: Long,
        justNowLabel: String
    ): String {
        if (epochMs <= 0L) return ""
        val diffSec = ((nowEpochMs - epochMs) / 1000L).coerceAtLeast(0L)
        return when {
            diffSec < 60L -> justNowLabel
            diffSec < 3_600L -> "${diffSec / 60L}m"
            diffSec < 86_400L -> "${diffSec / 3_600L}h"
            else -> "${diffSec / 86_400L}d"
        }
    }

    fun fromQuotaResponse(
        response: CockpitQuotaResponse,
        isPaired: Boolean,
        isDemoMode: Boolean,
        activeHostLabel: String?,
        activeGatewayId: String?,
        nowEpochMs: Long = System.currentTimeMillis()
    ): QuotaWidgetSnapshot {
        val account = response.currentAccount
        val geminiPool = account?.let { acc ->
            val fiveH = acc.gemini5h?.toWidgetBucket()
            val weekly = acc.geminiWeekly?.toWidgetBucket()
            if (fiveH != null || weekly != null) {
                QuotaWidgetPoolSnapshot(
                    kindKey = QuotaWidgetSnapshot.POOL_GEMINI,
                    label = "Gemini",
                    fiveHour = fiveH,
                    weekly = weekly
                )
            } else null
        }
        val claudePool = account?.takeUnless { it.isFreeTier }?.let { acc ->
            val fiveH = acc.claude5h?.toWidgetBucket()
            val weekly = acc.claudeWeekly?.toWidgetBucket()
            if (fiveH != null || weekly != null) {
                QuotaWidgetPoolSnapshot(
                    kindKey = QuotaWidgetSnapshot.POOL_CLAUDE,
                    label = "Claude",
                    fiveHour = fiveH,
                    weekly = weekly
                )
            } else null
        }
        val responseUpdatedMs = if (response.updatedAt > 0L) {
            if (response.updatedAt < 10_000_000_000L) response.updatedAt * 1000L else response.updatedAt
        } else {
            nowEpochMs
        }
        val effectiveUpdatedMs = maxOf(responseUpdatedMs, nowEpochMs)
        return QuotaWidgetSnapshot(
            isPaired = isPaired,
            isDemoMode = isDemoMode,
            updatedAtEpochMs = effectiveUpdatedMs,
            accountEmail = account?.email?.trim()?.takeIf { it.isNotEmpty() },
            subscriptionTier = account?.subscriptionTier?.trim()?.takeIf { it.isNotEmpty() },
            isFreeTier = account?.isFreeTier == true,
            activeHostLabel = activeHostLabel?.trim()?.takeIf { it.isNotEmpty() },
            activeGatewayId = activeGatewayId?.trim()?.takeIf { it.isNotEmpty() },
            gemini = geminiPool,
            claude = claudePool
        )
    }

    fun fromConversations(
        items: List<ConversationItem>,
        isPaired: Boolean,
        isDemoMode: Boolean,
        activeHostLabel: String?,
        activeGatewayId: String?,
        nowEpochMs: Long = System.currentTimeMillis(),
        maxItems: Int = MAX_WIDGET_CONVERSATIONS
    ): AgentConversationsWidgetSnapshot {
        val visible = items.filter { !it.isArchived && !it.isSubagent && !it.isSideQuestion && !it.isDraft }
        var actionCount = 0
        var runningCount = 0
        var errorCount = 0
        var unreadCount = 0

        val mapped = visible.map { item ->
            val widgetStatus = classifyConversationStatus(item)
            when (widgetStatus) {
                AgentWidgetConversationStatus.ACTION -> actionCount++
                AgentWidgetConversationStatus.RUNNING -> runningCount++
                AgentWidgetConversationStatus.ERROR -> errorCount++
                AgentWidgetConversationStatus.UNREAD -> unreadCount++
                else -> Unit
            }
            val cleanTitle = sanitizeWidgetTitle(item.title)
            val cleanWorkspace = item.workspaceName.trim().ifEmpty { "Chat" }
            AgentWidgetConversationItem(
                id = item.id,
                title = cleanTitle,
                workspaceName = cleanWorkspace,
                status = widgetStatus,
                stepCount = item.stepCount.coerceAtLeast(0),
                isUnread = item.isUnread,
                hasSwarm = item.hasSwarm,
                swarmWorkingCount = item.swarmWorkingCount.coerceAtLeast(0),
                lastModifiedEpochMs = item.lastModifiedEpochMs,
                gatewayId = activeGatewayId?.trim()?.takeIf { it.isNotEmpty() }
            )
        }

        val ranked = mapped.sortedWith(
            compareBy<AgentWidgetConversationItem> { it.status.sortPriority }
                .thenByDescending { it.lastModifiedEpochMs }
                .thenBy { it.id }
        ).take(maxItems.coerceAtLeast(1))

        return AgentConversationsWidgetSnapshot(
            isPaired = isPaired,
            isDemoMode = isDemoMode,
            updatedAtEpochMs = nowEpochMs,
            activeHostLabel = activeHostLabel?.trim()?.takeIf { it.isNotEmpty() },
            activeGatewayId = activeGatewayId?.trim()?.takeIf { it.isNotEmpty() },
            actionCount = actionCount,
            runningCount = runningCount,
            errorCount = errorCount,
            unreadCount = unreadCount,
            totalCount = visible.size,
            items = ranked
        )
    }

    internal fun classifyConversationStatus(item: ConversationItem): AgentWidgetConversationStatus = when {
        item.status.needsAction -> AgentWidgetConversationStatus.ACTION
        item.isWorking -> AgentWidgetConversationStatus.RUNNING
        item.status.isError -> AgentWidgetConversationStatus.ERROR
        !item.isSideQuestion && item.isUnread -> AgentWidgetConversationStatus.UNREAD
        item.status == ConversationStatus.CANCELLED -> AgentWidgetConversationStatus.CANCELLED
        else -> AgentWidgetConversationStatus.IDLE
    }

    internal fun sanitizeWidgetTitle(raw: String): String {
        val stripped = if (raw.contains('<')) raw.replace(Regex("<[^>]+>"), "") else raw
        val firstLine = stripped.lineSequence()
            .map { it.trim() }
            .firstOrNull { it.isNotEmpty() }
            .orEmpty()
        return if (firstLine.length > 48) firstLine.take(47) + "…" else firstLine
    }

    private fun CockpitQuotaBucket.toWidgetBucket(): QuotaWidgetBucketSnapshot {
        val resetMs = resetTime?.let { ConversationItem.parseIsoDate(it) }?.takeIf { it > 0L }
        val pct = if (remainingPercent > 0.0 || remainingFraction <= 0.0) {
            remainingPercent
        } else {
            remainingFraction * 100.0
        }
        return QuotaWidgetBucketSnapshot(
            remainingPercent = pct.coerceIn(0.0, 100.0),
            resetEpochMs = resetMs,
            resetFriendly = resetFriendly?.trim()?.takeIf { it.isNotEmpty() },
            isAvailable = true
        )
    }
}
