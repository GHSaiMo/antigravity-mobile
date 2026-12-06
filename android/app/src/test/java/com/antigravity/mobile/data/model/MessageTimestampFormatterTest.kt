package com.antigravity.mobile.data.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.ZoneId
import java.time.ZonedDateTime

class MessageTimestampFormatterTest {
    private val zone = ZoneId.of("UTC")

    @Test
    fun dividerLabelShowsTodayCrossDayAndFiveMinuteGaps() {
        val now = ZonedDateTime.of(2026, 12, 6, 16, 30, 0, 0, zone)
        val t1 = ZonedDateTime.of(2026, 12, 6, 16, 20, 5, 0, zone)
        val t2 = ZonedDateTime.of(2026, 12, 6, 16, 21, 2, 0, zone)
        val t3 = ZonedDateTime.of(2026, 12, 6, 16, 27, 10, 0, zone)
        val yesterday = ZonedDateTime.of(2026, 12, 5, 9, 5, 3, 0, zone)

        assertTrue(MessageTimestampFormatter.dividerLabel(t1, null, now)?.endsWith("16:20") == true)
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
}
