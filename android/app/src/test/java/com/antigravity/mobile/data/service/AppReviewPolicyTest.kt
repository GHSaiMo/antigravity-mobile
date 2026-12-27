package com.antigravity.mobile.data.service

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AppReviewPolicyTest {

    private val nowMs = 1_800_000_000_000L

    private fun eligibleSnapshot() = ReviewEligibilitySnapshot(
        isRealPairedSession = true,
        hasRequestedInCurrentLaunch = false,
        lastFrictionAtMs = 0L,
        currentAppVersion = "1.3.1",
        lastPromptedVersion = "1.2.9",
        lastPromptedAtMs = nowMs - AppReviewPolicy.PROMPT_COOLDOWN_MS - 1_000L,
        firstPairedUseAtMs = nowMs - AppReviewPolicy.MIN_AGE_SINCE_FIRST_USE_MS - 1_000L,
        activeDaysCount = AppReviewPolicy.MIN_ACTIVE_DAYS,
        completedDelightLoops = AppReviewPolicy.MIN_DELIGHT_LOOPS,
        delightScore = AppReviewPolicy.MIN_DELIGHT_SCORE
    )

    @Test
    fun passesWhenAllCriteriaMet() {
        assertNull(AppReviewPolicy.eligibilityBlocker(eligibleSnapshot(), nowMs))
    }

    @Test
    fun blocksWhenNotPairedOrDemo() {
        val blocker = AppReviewPolicy.eligibilityBlocker(
            eligibleSnapshot().copy(isRealPairedSession = false),
            nowMs
        )
        assertEquals("not_paired_or_demo", blocker)
    }

    @Test
    fun blocksDuringFrictionCooldownAndClearsAfterward() {
        val inside = AppReviewPolicy.eligibilityBlocker(
            eligibleSnapshot().copy(lastFrictionAtMs = nowMs - AppReviewPolicy.FRICTION_COOLDOWN_MS + 5_000L),
            nowMs
        )
        assertNotNull(inside)
        assertTrue(inside!!.startsWith("friction_cooldown"))

        val after = AppReviewPolicy.eligibilityBlocker(
            eligibleSnapshot().copy(lastFrictionAtMs = nowMs - AppReviewPolicy.FRICTION_COOLDOWN_MS),
            nowMs
        )
        assertNull(after)
    }

    @Test
    fun blocksSameVersionAnd90DayCooldown() {
        val sameVer = AppReviewPolicy.eligibilityBlocker(
            eligibleSnapshot().copy(lastPromptedVersion = "1.3.1"),
            nowMs
        )
        assertEquals("already_prompted_version(1.3.1)", sameVer)

        val withinCooldown = AppReviewPolicy.eligibilityBlocker(
            eligibleSnapshot().copy(lastPromptedAtMs = nowMs - AppReviewPolicy.PROMPT_COOLDOWN_MS + 60_000L),
            nowMs
        )
        assertNotNull(withinCooldown)
        assertTrue(withinCooldown!!.startsWith("prompt_cooldown"))
    }

    @Test
    fun enforcesNewUserTrustThresholds() {
        assertNotNull(
            AppReviewPolicy.eligibilityBlocker(
                eligibleSnapshot().copy(firstPairedUseAtMs = nowMs - AppReviewPolicy.MIN_AGE_SINCE_FIRST_USE_MS + 60_000L),
                nowMs
            )
        )
        assertNotNull(
            AppReviewPolicy.eligibilityBlocker(
                eligibleSnapshot().copy(activeDaysCount = 1),
                nowMs
            )
        )
        assertNotNull(
            AppReviewPolicy.eligibilityBlocker(
                eligibleSnapshot().copy(completedDelightLoops = 1),
                nowMs
            )
        )
        assertNotNull(
            AppReviewPolicy.eligibilityBlocker(
                eligibleSnapshot().copy(delightScore = 3),
                nowMs
            )
        )
    }

    @Test
    fun appendsAndCapsActiveDaysWithoutDuplicates() {
        val seed = (1..30).map { "2026-11-%02d".format(it) }
        assertEquals(seed, AppReviewPolicy.appendActiveDay(seed, "2026-11-30"))
        val next = AppReviewPolicy.appendActiveDay(seed, "2026-12-01")
        assertEquals(30, next.size)
        assertEquals("2026-11-02", next.first())
        assertEquals("2026-12-01", next.last())
    }

    @Test
    fun validatesTtlWindows() {
        assertTrue(AppReviewPolicy.isWithinTtl(nowMs - 30_000L, nowMs, AppReviewPolicy.PENDING_MOMENT_TTL_MS))
        assertFalse(AppReviewPolicy.isWithinTtl(nowMs - 91_000L, nowMs, AppReviewPolicy.PENDING_MOMENT_TTL_MS))
        assertFalse(AppReviewPolicy.isWithinTtl(0L, nowMs, AppReviewPolicy.PENDING_MOMENT_TTL_MS))
    }

    @Test
    fun blocksDuplicateInFlightReviewRequest() {
        val blocker = AppReviewPolicy.eligibilityBlocker(
            eligibleSnapshot().copy(isRequestInFlight = true),
            nowMs
        )
        assertEquals("review_request_in_flight", blocker)
    }

    @Test
    fun enforcesQuietStateGuards() {
        val quiet = ReviewQuietState(
            isActivityResumed = true,
            isActivityAlive = true,
            hasWindowFocus = true,
            isImeVisible = false,
            isInVoiceCall = false,
            isRecordingAudio = false,
            extraQuietCheckPassed = true
        )
        assertNull(AppReviewPolicy.quietStateBlocker(quiet))
        assertEquals("activity_not_resumed", AppReviewPolicy.quietStateBlocker(quiet.copy(isActivityResumed = false)))
        assertEquals("no_live_activity", AppReviewPolicy.quietStateBlocker(quiet.copy(isActivityAlive = false)))
        assertEquals("window_not_focused", AppReviewPolicy.quietStateBlocker(quiet.copy(hasWindowFocus = false)))
        assertEquals("keyboard_visible", AppReviewPolicy.quietStateBlocker(quiet.copy(isImeVisible = true)))
        assertEquals("in_voice_call", AppReviewPolicy.quietStateBlocker(quiet.copy(isInVoiceCall = true)))
        assertEquals("recording_audio", AppReviewPolicy.quietStateBlocker(quiet.copy(isRecordingAudio = true)))
        assertEquals("extra_quiet_check_false", AppReviewPolicy.quietStateBlocker(quiet.copy(extraQuietCheckPassed = false)))
    }
}
