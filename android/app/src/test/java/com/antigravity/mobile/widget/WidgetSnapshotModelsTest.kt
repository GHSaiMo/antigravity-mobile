package com.antigravity.mobile.widget

import com.antigravity.mobile.data.model.CockpitAccountQuota
import com.antigravity.mobile.data.model.CockpitQuotaBucket
import com.antigravity.mobile.data.model.CockpitQuotaResponse
import com.antigravity.mobile.data.model.ConversationItem
import com.antigravity.mobile.data.model.ConversationStatus
import com.antigravity.mobile.data.model.QuotaBucketKind
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class WidgetSnapshotModelsTest {

    private val json = Json { ignoreUnknownKeys = true }

    @Test
    fun resolveSizeTierCoversAllThreeElasticBands() {
        // 2x2 compact footprints
        assertEquals(WidgetSizeTier.COMPACT_2X2, WidgetSizeTier.resolve(110f, 110f))
        assertEquals(WidgetSizeTier.COMPACT_2X2, WidgetSizeTier.resolve(180f, 160f))
        assertEquals(WidgetSizeTier.COMPACT_2X2, WidgetSizeTier.resolve(214f, 250f))

        // 4x2 medium footprints
        assertEquals(WidgetSizeTier.MEDIUM_4X2, WidgetSizeTier.resolve(220f, 110f))
        assertEquals(WidgetSizeTier.MEDIUM_4X2, WidgetSizeTier.resolve(320f, 180f))
        assertEquals(WidgetSizeTier.MEDIUM_4X2, WidgetSizeTier.resolve(280f, 209f))

        // 4x4 large footprints
        assertEquals(WidgetSizeTier.LARGE_4X4, WidgetSizeTier.resolve(220f, 210f))
        assertEquals(WidgetSizeTier.LARGE_4X4, WidgetSizeTier.resolve(340f, 320f))
    }

    @Test
    fun quotaBucketPaceEvaluationAndCompactResetFormatting() {
        val now = 1_800_000_000_000L
        // 2.5h remaining out of 5h window => expected remaining = 50%
        val twoHalfHoursLater = now + (2.5 * 3_600_000L).toLong()

        val healthyBucket = QuotaWidgetBucketSnapshot(
            remainingPercent = 65.0,
            resetEpochMs = twoHalfHoursLater
        )
        val healthyPace = healthyBucket.evaluatePace(5.0, now)
        assertNotNull(healthyPace)
        assertEquals(50.0, healthyPace!!.expectedRemainingPercent, 0.2)
        assertFalse(healthyPace.isOverPacing)
        assertEquals("2h 30m", healthyBucket.formatCompactReset(now))

        val overPacingBucket = QuotaWidgetBucketSnapshot(
            remainingPercent = 30.0,
            resetEpochMs = twoHalfHoursLater
        )
        val overPace = overPacingBucket.evaluatePace(5.0, now)
        assertNotNull(overPace)
        assertTrue(overPace!!.isOverPacing)
        assertEquals(20.0, overPace.paceDeltaPercent, 0.2)

        // Past reset returns null pace and empty countdown
        val expiredBucket = QuotaWidgetBucketSnapshot(
            remainingPercent = 0.0,
            resetEpochMs = now - 60_000L,
            resetFriendly = "Ready"
        )
        assertNull(expiredBucket.evaluatePace(5.0, now))
        assertEquals("", expiredBucket.formatCompactReset(now))

        // 3 days 6 hours remaining
        val multiDay = QuotaWidgetBucketSnapshot(
            remainingPercent = 72.0,
            resetEpochMs = now + (3L * 86_400_000L) + (6L * 3_600_000L)
        )
        assertEquals("3d 6h", multiDay.formatCompactReset(now))

        // Less than 1 minute remaining
        val imminent = QuotaWidgetBucketSnapshot(
            remainingPercent = 12.0,
            resetEpochMs = now + 25_000L
        )
        assertEquals("<1m", imminent.formatCompactReset(now))
    }

    @Test
    fun quotaSnapshotPoolSelectionPrivacyAndStaleness() {
        val now = 1_800_000_000_000L
        val response = CockpitQuotaResponse(
            currentAccount = CockpitAccountQuota(
                id = "acc-1",
                email = "alice.dev@example.com",
                subscriptionTier = "GOOGLE_AI_ULTRA",
                gemini5h = CockpitQuotaBucket(remainingPercent = 82.0, resetFriendly = "2h 10m"),
                geminiWeekly = CockpitQuotaBucket(remainingPercent = 64.0, resetFriendly = "4d 2h"),
                claude5h = CockpitQuotaBucket(remainingPercent = 28.0, resetFriendly = "1h 05m"),
                claudeWeekly = CockpitQuotaBucket(remainingPercent = 55.0, resetFriendly = "5d")
            ),
            updatedAt = now / 1000L
        )

        val snap = WidgetSnapshotBuilder.fromQuotaResponse(
            response = response,
            isPaired = true,
            isDemoMode = false,
            activeHostLabel = "Mac Studio",
            activeGatewayId = "gw-studio",
            nowEpochMs = now
        )

        assertTrue(snap.hasQuotaData)
        assertEquals("Ultra", snap.shortTierLabel())
        assertEquals("Mac Studio", snap.activeHostLabel)
        assertEquals("alice.dev@example.com", snap.displayAccountEmail(masked = false))
        assertEquals("al***ev@example.com", snap.displayAccountEmail(masked = true))

        // Preferred Gemini -> Gemini primary, Claude secondary
        assertEquals("gemini", snap.resolvePreferredPool(QuotaBucketKind.GEMINI_5H)?.kindKey)
        assertEquals("claude", snap.resolveSecondaryPool(QuotaBucketKind.GEMINI_5H)?.kindKey)

        // Preferred Claude -> Claude primary, Gemini secondary
        assertEquals("claude", snap.resolvePreferredPool(QuotaBucketKind.CLAUDE_5H)?.kindKey)
        assertEquals("gemini", snap.resolveSecondaryPool(QuotaBucketKind.CLAUDE_5H)?.kindKey)

        // AUTO -> picks tighter pool (Claude 28% < Gemini 64%)
        assertEquals("claude", snap.resolvePreferredPool(QuotaBucketKind.AUTO)?.kindKey)

        // Staleness check at 29m vs 31m
        assertFalse(snap.isStale(now + 29L * 60L * 1000L))
        assertTrue(snap.isStale(now + 31L * 60L * 1000L))
    }

    @Test
    fun conversationsSnapshotFiltersPrioritizesAndCapsAtFive() {
        val items = listOf(
            ConversationItem(
                id = "idle-old",
                title = "Old idle chat",
                status = ConversationStatus.IDLE,
                lastModifiedTime = "2026-12-18T01:00:00Z"
            ),
            ConversationItem(
                id = "archived-action",
                title = "Should be ignored (archived)",
                status = ConversationStatus.ACTION,
                isArchived = true,
                lastModifiedTime = "2026-12-18T09:00:00Z"
            ),
            ConversationItem(
                id = "subagent-running",
                title = "Should be ignored (subagent)",
                status = ConversationStatus.RUNNING,
                isSubagent = true,
                lastModifiedTime = "2026-12-18T09:00:00Z"
            ),
            ConversationItem(
                id = "local_draft_1",
                title = "Should be ignored (draft)",
                status = ConversationStatus.IDLE,
                lastModifiedTime = "2026-12-18T09:00:00Z"
            ),
            ConversationItem(
                id = "side-q-ignored",
                title = "Should be ignored (side question)",
                status = ConversationStatus.IDLE,
                isSideQuestion = true,
                isUnread = true,
                lastModifiedTime = "2026-12-18T09:05:00Z"
            ),
            ConversationItem(
                id = "unread-1",
                title = "Unread summary",
                status = ConversationStatus.IDLE,
                isUnread = true,
                lastModifiedTime = "2026-12-18T07:00:00Z"
            ),
            ConversationItem(
                id = "error-1",
                title = "<b>Build failed</b>\nsecond line ignored",
                status = ConversationStatus.ERROR,
                workspaceName = "antigravity-mobile",
                stepCount = 14,
                lastModifiedTime = "2026-12-18T08:00:00Z"
            ),
            ConversationItem(
                id = "running-1",
                title = "Running tests",
                status = ConversationStatus.RUNNING,
                workspaceName = "gateway",
                stepCount = 9,
                lastModifiedTime = "2026-12-18T06:00:00Z"
            ),
            ConversationItem(
                id = "action-1",
                title = "Approve migration",
                status = ConversationStatus.ACTION,
                workspaceName = "db-ops",
                stepCount = 5,
                lastModifiedTime = "2026-12-18T05:00:00Z"
            ),
            ConversationItem(
                id = "idle-newer",
                title = "Newer idle chat",
                status = ConversationStatus.IDLE,
                lastModifiedTime = "2026-12-18T08:30:00Z"
            )
        )

        val snap = WidgetSnapshotBuilder.fromConversations(
            items = items,
            isPaired = true,
            isDemoMode = false,
            activeHostLabel = null,
            activeGatewayId = "gw-main",
            nowEpochMs = 1_800_000_000_000L
        )

        assertEquals(6, snap.totalCount)
        assertEquals(1, snap.actionCount)
        assertEquals(1, snap.runningCount)
        assertEquals(1, snap.errorCount)
        assertEquals(1, snap.unreadCount)
        assertEquals(3, snap.activeAttentionTotal)
        assertNull(snap.activeHostLabel)

        // Priority order: ACTION -> RUNNING -> ERROR -> UNREAD -> newest IDLE (capped at 5)
        assertEquals(5, snap.items.size)
        assertEquals(
            listOf("action-1", "running-1", "error-1", "unread-1", "idle-newer"),
            snap.items.map { it.id }
        )
        assertEquals("Build failed", snap.items[2].title)
        assertEquals("gw-main", snap.items[0].gatewayId)
    }

    @Test
    fun snapshotsRoundTripThroughJsonSerialization() {
        val quota = QuotaWidgetSnapshot(
            isPaired = true,
            isDemoMode = false,
            updatedAtEpochMs = 1_800_000_000_000L,
            accountEmail = "dev@multigravity.app",
            subscriptionTier = "PRO",
            activeHostLabel = "Office Mac",
            activeGatewayId = "gw-1",
            gemini = QuotaWidgetPoolSnapshot(
                kindKey = "gemini",
                label = "Gemini",
                fiveHour = QuotaWidgetBucketSnapshot(88.5, 1_800_005_000_000L, "1h 23m"),
                weekly = QuotaWidgetBucketSnapshot(61.0, 1_800_300_000_000L, "3d 11h")
            )
        )
        val decodedQuota = json.decodeFromString<QuotaWidgetSnapshot>(json.encodeToString(quota))
        assertEquals(quota, decodedQuota)

        val convs = AgentConversationsWidgetSnapshot(
            isPaired = true,
            updatedAtEpochMs = 1_800_000_000_000L,
            actionCount = 1,
            runningCount = 2,
            totalCount = 3,
            items = listOf(
                AgentWidgetConversationItem(
                    id = "cid-1",
                    title = "Deploy check",
                    workspaceName = "mgy",
                    status = AgentWidgetConversationStatus.ACTION,
                    stepCount = 7,
                    lastModifiedEpochMs = 1_799_999_000_000L,
                    gatewayId = "gw-1"
                )
            )
        )
        val decodedConvs = json.decodeFromString<AgentConversationsWidgetSnapshot>(json.encodeToString(convs))
        assertEquals(convs, decodedConvs)
    }

    @Test
    fun widgetPalettesContainZeroMagentaOrFuchsiaColors() {
        val forbidden = setOf(
            0xFFBF5AF2.toInt(),
            0xFF9333EA.toInt(),
            0xFFA855F7.toInt(),
            0xFFC026D3.toInt(),
            0xFFD946EF.toInt(),
            0xFFEC4899.toInt(),
            0xFFFF00FF.toInt()
        )
        for (p in listOf(WidgetPalette.LIGHT, WidgetPalette.DARK)) {
            val colors = listOf(
                p.textPrimary, p.textSecondary, p.textMuted, p.divider, p.trackBg,
                p.accentIndigo, p.accentBlue, p.accentTeal, p.accentGreen,
                p.accentAmber, p.accentRed, p.paceTickNormal, p.paceTickOver, p.iconTint
            )
            for (c in colors) {
                assertFalse("Forbidden magenta/fuchsia color detected: 0x${Integer.toHexString(c)}", c in forbidden)
            }
        }
    }

    @Test
    fun freeTierExcludesClaudePoolAndResolvesOnlyGeminiWeekly() {
        val now = 1_800_000_000_000L
        val freeAccount = CockpitAccountQuota(
            id = "acc-free-1",
            email = "hagimi@example.com",
            subscriptionTier = "FREE",
            geminiWeekly = CockpitQuotaBucket(remainingPercent = 0.0, resetFriendly = "1d 6h 36m"),
            claudeWeekly = CockpitQuotaBucket(remainingPercent = 100.0, resetFriendly = "Ready")
        )
        assertTrue(freeAccount.isFreeTier)
        assertEquals(QuotaBucketKind.GEMINI_WEEKLY, freeAccount.resolvedQuotaDisplay(QuotaBucketKind.AUTO)?.first)
        assertEquals(QuotaBucketKind.GEMINI_WEEKLY, freeAccount.resolvedQuotaDisplay(QuotaBucketKind.CLAUDE_WEEKLY)?.first)

        val snap = WidgetSnapshotBuilder.fromQuotaResponse(
            response = CockpitQuotaResponse(currentAccount = freeAccount, updatedAt = now / 1000L),
            isPaired = true,
            isDemoMode = false,
            activeHostLabel = "Mac",
            activeGatewayId = "gw-1",
            nowEpochMs = now
        )
        assertTrue(snap.isFreeTier)
        assertNotNull(snap.gemini?.weekly)
        assertNull(snap.claude)
    }
}
