package com.antigravity.mobile.data.model

import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.ZoneId
import java.time.ZonedDateTime
import java.util.Locale

class MessageTimestampFormatterTest {
    private val zone = ZoneId.of("UTC")

    @Test
    fun dividerLabelShowsTodayCrossDayAndFiveMinuteGaps() {
        val now = ZonedDateTime.of(2026, 12, 6, 16, 30, 0, 0, zone)
        val t1 = ZonedDateTime.of(2026, 12, 6, 16, 20, 5, 0, zone)
        val t2 = ZonedDateTime.of(2026, 12, 6, 16, 21, 2, 0, zone)
        val t3 = ZonedDateTime.of(2026, 12, 6, 16, 27, 10, 0, zone)
        val yesterday = ZonedDateTime.of(2026, 12, 5, 9, 5, 3, 0, zone)

        assertEquals("16:20", MessageTimestampFormatter.dividerLabel(t1, null, now))
        assertEquals("16:20", MessageTimestampFormatter.dividerLabel(t1, yesterday, now))
        assertNull(MessageTimestampFormatter.dividerLabel(t2, t1, now))
        assertEquals("16:27", MessageTimestampFormatter.dividerLabel(t3, t2, now))
        assertTrue(MessageTimestampFormatter.dividerLabel(yesterday, null, now)?.endsWith("09:05") == true)
    }

    @Test
    fun durationLabelFormatsSubSecondSecondsMinutesHoursAndGuardsOutOfRange() {
        val subSec = MessageTimestampFormatter.durationLabel(400L, null, null)
        assertTrue("expected <1s, got $subSec", subSec != null && subSec.contains("<1s"))

        val secs = MessageTimestampFormatter.durationLabel(57_000L, null, null)
        assertTrue("expected 57s, got $secs", secs != null && secs.contains("57s"))

        val mins = MessageTimestampFormatter.durationLabel(72_000L, null, null)
        assertTrue("expected 1m12s, got $mins", mins != null && mins.contains("1m12s"))

        val hrs = MessageTimestampFormatter.durationLabel(3_900_000L, null, null)
        assertTrue("expected 1h5m, got $hrs", hrs != null && hrs.contains("1h5m"))

        assertNull(MessageTimestampFormatter.durationLabel(86_400_000L, null, null))
        assertNull(MessageTimestampFormatter.durationLabel(0L, null, null))
    }

    @Test
    fun fullMenuHeaderSuppressesDurationWhenIsAgentFalse() {
        val ts = "2026-12-06T08:25:49Z"
        val prev = "2026-12-06T08:24:52Z"
        val withDur = MessageTimestampFormatter.fullMenuHeader(ts, isAgent = true, durationMs = 57_000L, previousTimestamp = prev)
        val withoutDur = MessageTimestampFormatter.fullMenuHeader(ts, isAgent = false, durationMs = null, previousTimestamp = null)
        assertTrue(withDur != null && withDur.contains("·") && withDur.contains("57s"))
        assertTrue(withoutDur != null && !withoutDur.contains("·"))
        assertFalse(withoutDur!!.contains("57s"))
    }

    @Test
    fun schemeAPhrasingMatchesCanonicalEightLanguageTable() {
        val prevPref = L10n.getLanguagePreference()
        try {
            val expected = listOf(
                Triple("zh", "用时 12m34s", "复制时间"),
                Triple("zh-Hant", "耗時 12m34s", "複製時間"),
                Triple("en", "took 12m34s", "Copy time"),
                Triple("ja", "所要 12m34s", "時刻をコピー"),
                Triple("tr", "12m34s sürdü", "Zamanı kopyala"),
                Triple("vi", "mất 12m34s", "Sao chép thời gian"),
                Triple("ko", "소요 12m34s", "시간 복사"),
                Triple("pt-BR", "levou 12m34s", "Copiar horário"),
                Triple("ru", "заняло 12m34s", "Копировать время"),
                Triple("es", "tardó 12m34s", "Copiar hora"),
                Triple("de", "dauerte 12m34s", "Zeit kopieren"),
                Triple("fr", "durée 12m34s", "Copier l'heure"),
                Triple("id", "durasi 12m34s", "Salin waktu"),
                Triple("th", "ใช้เวลา 12m34s", "คัดลอกเวลา"),
                Triple("it", "durata 12m34s", "Copia orario"),
                Triple("pl", "zajęło 12m34s", "Kopiuj czas"),
                Triple("ar", "استغرق 12m34s", "نسخ الوقت"),
                Triple("uk", "зайняло 12m34s", "Копіювати час"),
                Triple("he", "ארך 12m34s", "העתקת זמן"),
                Triple("ms", "tempoh 12m34s", "Salin masa")
            )
            for ((lang, expectedDur, expectedCopy) in expected) {
                L10n.setLanguagePreference(lang)
                assertEquals(
                    "[$lang] duration phrasing mismatch",
                    expectedDur,
                    MessageTimestampFormatter.durationLabel(754_000L, null, null)
                )
                assertEquals(
                    "[$lang] copy time label mismatch",
                    expectedCopy,
                    "复制时间".loc
                )
            }
        } finally {
            L10n.setLanguagePreference(prevPref)
        }
    }

    @Test
    fun numericDateTimePatternsKeepAsciiDigitsOnNonLatinDigitLocales() {
        val prevLocale = Locale.getDefault()
        try {
            val now = ZonedDateTime.of(2026, 12, 6, 16, 30, 0, 0, zone)
            val prev = ZonedDateTime.of(2026, 12, 6, 16, 20, 0, 0, zone)
            val cur = ZonedDateTime.of(2026, 12, 6, 16, 27, 9, 0, zone)
            val priorYear = ZonedDateTime.of(2025, 11, 3, 8, 5, 0, 0, zone)

            for (tag in listOf("ar-EG-u-nu-arab", "he-IL")) {
                Locale.setDefault(Locale.forLanguageTag(tag))
                assertEquals("[$tag] dividerLabel", "16:27", MessageTimestampFormatter.dividerLabel(cur, prev, now))
                assertEquals("[$tag] priorYear dividerLabel", "2025-11-03 08:05", MessageTimestampFormatter.dividerLabel(priorYear, null, now))
                assertEquals("[$tag] outlineLabel", "2025-11-03", MessageTimestampFormatter.outlineLabel("2025-11-03T12:05:00Z", now))
                val rail = MessageTimestampFormatter.railTimeLabel("2026-12-06T08:25:49Z")
                assertTrue("[$tag] Expected ASCII HH:mm:ss, got $rail", rail != null && Regex("""^[0-9]{2}:[0-9]{2}:[0-9]{2}$""").matches(rail))
                val full = MessageTimestampFormatter.fullMenuHeader("2026-12-06T08:25:49Z", isAgent = false, durationMs = null, previousTimestamp = null)
                assertTrue("[$tag] Expected ASCII yyyy-MM-dd HH:mm:ss, got $full", full != null && Regex("""^[0-9]{4}-[0-9]{2}-[0-9]{2} [0-9]{2}:[0-9]{2}:[0-9]{2}$""").matches(full))
            }
        } finally {
            Locale.setDefault(prevLocale)
        }
    }
}
