package com.antigravity.mobile.ui.viewmodel

import com.antigravity.mobile.data.model.CockpitAccountQuota
import com.antigravity.mobile.data.model.CockpitQuotaBucket
import com.antigravity.mobile.data.model.CockpitQuotaResponse
import com.antigravity.mobile.data.model.ConversationItem
import com.antigravity.mobile.data.model.ConversationStatus
import com.antigravity.mobile.data.model.ScheduledPromptItem
import com.antigravity.mobile.data.model.ScheduledPromptMutationResponse
import com.antigravity.mobile.data.model.StreamUpdatePayload
import com.antigravity.mobile.data.model.TrajectorySummary
import com.antigravity.mobile.data.service.JsonConfig
import com.antigravity.mobile.ui.components.formatRelativeCountdownLabel
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.Instant
import java.time.ZoneOffset
import java.util.Locale

class ScheduledPromptsTest {

    @Test
    fun `ScheduledPromptItem sorting pins missed and failed entries before upcoming entries`() {
        val items = listOf(
            ScheduledPromptItem(id = "s-later", deliverAtMs = 3000L, status = "scheduled"),
            ScheduledPromptItem(id = "s-sooner", deliverAtMs = 2000L, status = "scheduled"),
            ScheduledPromptItem(id = "s-missed", deliverAtMs = 1500L, status = "missed"),
            ScheduledPromptItem(id = "s-failed", deliverAtMs = 1000L, status = "failed")
        )
        val sorted = ScheduledPromptItem.sortItems(items)
        assertEquals(listOf("s-failed", "s-missed", "s-sooner", "s-later"), sorted.map { it.id })
    }

    @Test
    fun `ScheduledPromptItem keeps gateway attachment URLs in filteredImageUrls`() {
        val item = ScheduledPromptItem(
            id = "sched-1",
            imageUrls = listOf("/api/v1/attachments/abc123def456", "https://example.com/photo.png", "  ")
        )
        assertEquals(
            listOf("/api/v1/attachments/abc123def456", "https://example.com/photo.png"),
            item.filteredImageUrls
        )
    }

    @Test
    fun `StreamUpdatePayload decodes scheduledMessages without setting hasError`() {
        val raw = """
            {
              "type": "update",
              "cascadeId": "cid-1",
              "status": "CASCADE_RUN_STATUS_IDLE",
              "hasError": false,
              "scheduledMessages": [
                {
                  "id": "sched-01",
                  "cascadeId": "cid-1",
                  "text": "Run nightly checks",
                  "deliverAtMs": 1800000000000,
                  "status": "missed",
                  "triggerKind": "quota_reset_5h",
                  "lastError": "Missed scheduled prompt (09:00)",
                  "attachmentCount": 2
                }
              ]
            }
        """.trimIndent()
        val payload = JsonConfig.instance.decodeFromString<StreamUpdatePayload>(raw)
        assertFalse(payload.hasError)
        assertEquals(1, payload.scheduledMessages?.size)
        val item = payload.scheduledMessages!!.first()
        assertTrue(item.isMissed)
        assertTrue(item.isError)
        assertEquals(2, item.effectiveAttachmentCount)
    }

    @Test
    fun `ConversationItem fromSummary maps scheduled fields and flags ERROR on scheduledErrorCount`() {
        val summary = TrajectorySummary(
            summary = "Release prep",
            status = "CASCADE_RUN_STATUS_IDLE",
            resolvedStatus = "error",
            scheduledCount = 2,
            scheduledNextAtMs = 1800001000000L,
            scheduledErrorCount = 1,
            scheduledErrorKind = "missed",
            scheduledErrorMessage = "定时发送已错过（原定 09:00）"
        )
        val conv = ConversationItem.fromSummary("cid-release", summary)
        assertEquals(ConversationStatus.ERROR, conv.status)
        assertEquals(2, conv.scheduledCount)
        assertEquals(1800001000000L, conv.scheduledNextAtMs)
        assertEquals(1, conv.scheduledErrorCount)
        assertEquals("missed", conv.scheduledErrorKind)
        assertEquals("定时发送已错过（原定 09:00）", conv.scheduledErrorMessage)
    }

    @Test
    fun `ScheduledPromptMutationResponse decodes top-level materialized cascadeId for new chats`() {
        val raw = """
            {
              "ok": true,
              "cascadeId": "cccccccc-1111-2222-3333-444444444455",
              "graceWindowSec": 1200,
              "item": {
                "id": "sched-new-99",
                "cascadeId": "cccccccc-1111-2222-3333-444444444455",
                "text": "Start fresh project task after reset",
                "deliverAtMs": 1800002000000,
                "status": "scheduled",
                "triggerKind": "quota_reset_5h"
              }
            }
        """.trimIndent()
        val resp = JsonConfig.instance.decodeFromString<ScheduledPromptMutationResponse>(raw)
        assertTrue(resp.ok)
        assertEquals("cccccccc-1111-2222-3333-444444444455", resp.cascadeId)
        assertEquals("sched-new-99", resp.item?.id)
        assertEquals("cccccccc-1111-2222-3333-444444444455", resp.item?.cascadeId)
    }

    @Test
    fun `resolveQuotaResetPresetFromResponse picks Gemini5h vs Claude5h and adds 60 seconds`() {
        val nowMs = Instant.parse("2026-12-27T10:00:00Z").toEpochMilli()
        val geminiReset = "2026-12-27T12:30:00Z"
        val claudeReset = "2026-12-27T14:15:00Z"
        val quota = CockpitQuotaResponse(
            currentAccount = CockpitAccountQuota(
                id = "acct-1",
                gemini5h = CockpitQuotaBucket(remainingPercent = 12.0, resetTime = geminiReset),
                claude5h = CockpitQuotaBucket(remainingPercent = 5.0, resetTime = claudeReset)
            )
        )

        val geminiPreset = resolveQuotaResetPresetFromResponse(
            quota = quota,
            modelId = "gemini-4-neon-high",
            nowMs = nowMs,
            zoneId = ZoneOffset.UTC
        )
        assertNotNull(geminiPreset)
        assertFalse(geminiPreset!!.isClaudePool)
        assertEquals("Gemini 5h", geminiPreset.bucketLabel)
        assertEquals(Instant.parse("2026-12-27T12:31:00Z").toEpochMilli(), geminiPreset.deliverAtMs)
        assertEquals("12:31", geminiPreset.resetClockLabel)

        val claudePreset = resolveQuotaResetPresetFromResponse(
            quota = quota,
            modelId = "claude-opus-5-5-high",
            nowMs = nowMs,
            zoneId = ZoneOffset.UTC
        )
        assertNotNull(claudePreset)
        assertTrue(claudePreset!!.isClaudePool)
        assertEquals("Claude 5h", claudePreset.bucketLabel)
        assertEquals(Instant.parse("2026-12-27T14:16:00Z").toEpochMilli(), claudePreset.deliverAtMs)
        assertEquals("14:16", claudePreset.resetClockLabel)

        // Past reset time falls back to null (triggers 3h preset fallback)
        val expiredQuota = CockpitQuotaResponse(
            currentAccount = CockpitAccountQuota(
                id = "acct-1",
                gemini5h = CockpitQuotaBucket(remainingPercent = 100.0, resetTime = "2026-12-27T09:50:00Z")
            )
        )
        assertNull(resolveQuotaResetPresetFromResponse(expiredQuota, "gemini-4-neon-high", nowMs, ZoneOffset.UTC))
    }

    @Test
    fun `formatRelativeCountdownLabel validates 30s lead and 30d horizon boundaries`() {
        val prev = L10n.getLanguagePreference()
        try {
            L10n.setLanguagePreference("en")
            val now = 1_800_000_000_000L
            assertTrue(formatRelativeCountdownLabel(now + 10_000L, now).second)
            assertFalse(formatRelativeCountdownLabel(now + 15L * 60_000L, now).second)
            assertEquals("In ~15 min", formatRelativeCountdownLabel(now + 15L * 60_000L, now).first)
            assertEquals("In ~1h 30m", formatRelativeCountdownLabel(now + 90L * 60_000L, now).first)
            assertTrue(formatRelativeCountdownLabel(now + 31L * 24L * 3600L * 1000L, now).second)
        } finally {
            L10n.setLanguagePreference(prev)
        }
    }

    @Test
    fun `scheduled prompt localization keys exist and avoid CJK leaks across all 20 locales`() {
        val prevLocale = Locale.getDefault()
        val prevPref = L10n.getLanguagePreference()
        val cjkRegex = Regex("[\\u4E00-\\u9FFF]")
        val keys = listOf(
            "定时发送",
            "编辑定时发送",
            "预约",
            "15 分钟后",
            "1 小时后",
            "3 小时后",
            "下次 5h 重置 +1m",
            "明早 09:00",
            "当前对话单次定时",
            "电脑休眠与延迟容错",
            "编辑与重排"
        )
        val allPrefs = listOf(
            "zh", "zh-Hant", "en", "ja", "tr", "vi", "ko", "pt-BR", "ru", "es",
            "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms"
        )
        try {
            for (pref in allPrefs) {
                L10n.setLanguagePreference(pref)
                for (key in keys) {
                    val value = key.loc
                    assertTrue("Blank localization for $pref/$key", value.isNotBlank())
                    if (pref != "zh" && pref != "zh-Hant" && pref != "ja") {
                        assertFalse("CJK leak in $pref/$key -> $value", cjkRegex.containsMatchIn(value))
                    }
                }
            }
        } finally {
            Locale.setDefault(prevLocale)
            L10n.setLanguagePreference(prevPref)
        }
    }
}
