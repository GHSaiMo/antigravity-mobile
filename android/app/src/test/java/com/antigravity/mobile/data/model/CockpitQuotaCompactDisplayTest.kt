package com.antigravity.mobile.data.model

import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import java.util.Locale
import java.util.TimeZone
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class CockpitQuotaCompactDisplayTest {

    @Test
    fun compactResetCountdownKeepsCompactUnitsAcrossAllLanguages() {
        val originalLocale = Locale.getDefault()
        val originalTz = TimeZone.getDefault()
        try {
            TimeZone.setDefault(TimeZone.getTimeZone("Asia/Shanghai"))
            val bucket = CockpitQuotaBucket(
                remainingPercent = 87.0,
                resetTime = "2026-12-06T12:58:00Z",
                resetFriendly = "1h 36m"
            )
            val allLangs = listOf("zh", "zh-Hant", "en", "ja", "ko", "de", "tr", "vi", "ru", "es", "pt-BR", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms")
            for (lang in allLangs) {
                L10n.setLanguagePreference(lang)
                assertEquals(
                    "Top quota bar countdown must stay compact for lang=$lang",
                    "1h 36m (12/06 20:58)",
                    bucket.compactResetCountdownDisplay
                )
            }
            L10n.setLanguagePreference("zh")
            assertEquals("<1m (12/06 20:58)", bucket.copy(resetFriendly = "<1m").compactResetCountdownDisplay)
            assertEquals("42m", bucket.copy(resetTime = null, resetFriendly = "42m").compactResetCountdownDisplay)
            assertNull(bucket.copy(resetFriendly = null).compactResetCountdownDisplay)
            assertNull(bucket.copy(resetFriendly = "   ").compactResetCountdownDisplay)
        } finally {
            TimeZone.setDefault(originalTz)
            Locale.setDefault(originalLocale)
            L10n.setLanguagePreference("system")
        }
    }

    @Test
    fun compactResetCountdownStillLocalizesStatusWordsWithoutClockSuffix() {
        val originalLocale = Locale.getDefault()
        try {
            val readyBucket = CockpitQuotaBucket(
                remainingPercent = 100.0,
                resetTime = "2026-12-06T12:58:00Z",
                resetFriendly = "已就绪"
            )
            val unknownBucket = CockpitQuotaBucket(
                remainingPercent = 100.0,
                resetTime = "2026-12-06T12:58:00Z",
                resetFriendly = "未知"
            )
            L10n.setLanguagePreference("en")
            assertEquals("Ready", readyBucket.compactResetCountdownDisplay)
            assertEquals("Ready", readyBucket.copy(resetFriendly = "Ready").compactResetCountdownDisplay)
            assertEquals("Unknown", unknownBucket.compactResetCountdownDisplay)

            L10n.setLanguagePreference("de")
            assertEquals("已就绪".loc, readyBucket.compactResetCountdownDisplay)
            assertEquals("已就绪".loc, readyBucket.copy(resetFriendly = "已就绪".loc).compactResetCountdownDisplay)

            for (lang in listOf("fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms")) {
                L10n.setLanguagePreference(lang)
                assertEquals("已就绪".loc, readyBucket.compactResetCountdownDisplay)
                assertEquals("已就绪".loc, readyBucket.copy(resetFriendly = "已就绪".loc).compactResetCountdownDisplay)
            }

            L10n.setLanguagePreference("zh")
            assertEquals("已就绪", readyBucket.compactResetCountdownDisplay)
            assertEquals("配额充足", readyBucket.copy(resetFriendly = "配额充足").compactResetCountdownDisplay)
            // Detail-sheet full countdown still localizes duration units in zh
            assertTrue(
                readyBucket.copy(resetFriendly = "1h 36m").resetCountdownDisplay.orEmpty().startsWith("1小时 36分")
            )
        } finally {
            Locale.setDefault(originalLocale)
            L10n.setLanguagePreference("system")
        }
    }
}
