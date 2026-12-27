package com.antigravity.mobile.data.service

/**
 * High-value user delight moments that carry extra weight toward native review eligibility.
 */
enum class ReviewHighValueMoment(val rawValue: String, val score: Int = 3) {
    GIT_COMMIT_SUCCEEDED("git_commit_succeeded"),
    SHARE_CARD_EXPORTED("share_card_exported")
}

/**
 * Background / quick-action delight moments persisted for calm follow-up on next foreground open.
 */
enum class ReviewBackgroundDelightMoment(val rawValue: String, val score: Int = 2) {
    REMOTE_QUICK_APPROVAL("remote_quick_approval"),
    REMOTE_QUICK_PROCEED("remote_quick_proceed")
}

/**
 * Immutable state snapshot used by [AppReviewPolicy] to evaluate whether requesting
 * a native Google Play In-App Review sheet is appropriate.
 */
data class ReviewEligibilitySnapshot(
    val isRealPairedSession: Boolean,
    val hasRequestedInCurrentLaunch: Boolean,
    val lastFrictionAtMs: Long,
    val currentAppVersion: String,
    val lastPromptedVersion: String?,
    val lastPromptedAtMs: Long,
    val firstPairedUseAtMs: Long,
    val activeDaysCount: Int,
    val completedDelightLoops: Int,
    val delightScore: Int,
    val isRequestInFlight: Boolean = false
)

/**
 * Snapshot of foreground UI tranquility evaluated immediately before starting
 * and launching Google Play In-App Review, mirroring iOS `AppReviewManager.swift`.
 */
data class ReviewQuietState(
    val isActivityResumed: Boolean,
    val isActivityAlive: Boolean,
    val hasWindowFocus: Boolean,
    val isImeVisible: Boolean,
    val isInVoiceCall: Boolean,
    val isRecordingAudio: Boolean,
    val extraQuietCheckPassed: Boolean = true
)

/**
 * Pure, deterministic gating policy mirroring iOS `AppReviewManager.swift`.
 *
 * Kept dependency-free in `src/main` so both `direct` and `play` unit test suites
 * verify the exact thresholds and cooldown windows.
 */
object AppReviewPolicy {
    const val MIN_AGE_SINCE_FIRST_USE_MS: Long = 18L * 3600_000L
    const val MIN_ACTIVE_DAYS: Int = 2
    const val MIN_DELIGHT_LOOPS: Int = 2
    const val MIN_DELIGHT_SCORE: Int = 4
    const val PROMPT_COOLDOWN_MS: Long = 90L * 24L * 3600_000L
    const val FRICTION_COOLDOWN_MS: Long = 15L * 60_000L
    const val PENDING_MOMENT_TTL_MS: Long = 90_000L
    const val BACKGROUND_DELIGHT_TTL_MS: Long = 6L * 3600_000L
    const val TURN_COMPLETED_DELAY_MS: Long = 1_800L
    const val SHEET_DISMISS_DELAY_MS: Long = 900L
    const val BACKGROUND_FLUSH_DELAY_MS: Long = 1_200L
    const val MAX_TRACKED_ACTIVE_DAYS: Int = 30

    /**
     * Returns `null` when all gates pass, or a diagnostic reason string explaining why prompting is blocked.
     */
    fun eligibilityBlocker(snapshot: ReviewEligibilitySnapshot, nowMs: Long): String? {
        if (!snapshot.isRealPairedSession) return "not_paired_or_demo"
        if (snapshot.hasRequestedInCurrentLaunch) return "already_requested_this_launch"
        if (snapshot.isRequestInFlight) return "review_request_in_flight"

        if (snapshot.lastFrictionAtMs > 0L) {
            val sinceFriction = nowMs - snapshot.lastFrictionAtMs
            if (sinceFriction in 0 until FRICTION_COOLDOWN_MS) {
                val remSec = (FRICTION_COOLDOWN_MS - sinceFriction) / 1000L
                return "friction_cooldown(${remSec}s_left)"
            }
        }

        val version = snapshot.currentAppVersion.trim()
        val lastVersion = snapshot.lastPromptedVersion?.trim().orEmpty()
        if (version.isNotEmpty() && lastVersion.isNotEmpty() && lastVersion == version) {
            return "already_prompted_version($version)"
        }

        if (snapshot.lastPromptedAtMs > 0L) {
            val sincePrompt = nowMs - snapshot.lastPromptedAtMs
            if (sincePrompt in 0 until PROMPT_COOLDOWN_MS) {
                val remDays = (PROMPT_COOLDOWN_MS - sincePrompt) / (24L * 3600_000L)
                return "prompt_cooldown(${remDays}d_left)"
            }
        }

        if (snapshot.firstPairedUseAtMs <= 0L) return "no_first_use_timestamp"
        val ageMs = nowMs - snapshot.firstPairedUseAtMs
        if (ageMs < MIN_AGE_SINCE_FIRST_USE_MS) {
            return "age(${ageMs / 3600_000L}h<18h)"
        }

        if (snapshot.activeDaysCount < MIN_ACTIVE_DAYS) {
            return "active_days(${snapshot.activeDaysCount}<$MIN_ACTIVE_DAYS)"
        }
        if (snapshot.completedDelightLoops < MIN_DELIGHT_LOOPS) {
            return "delight_loops(${snapshot.completedDelightLoops}<$MIN_DELIGHT_LOOPS)"
        }
        if (snapshot.delightScore < MIN_DELIGHT_SCORE) {
            return "delight_score(${snapshot.delightScore}<$MIN_DELIGHT_SCORE)"
        }
        return null
    }

    fun quietStateBlocker(state: ReviewQuietState): String? {
        if (!state.isActivityResumed) return "activity_not_resumed"
        if (!state.isActivityAlive) return "no_live_activity"
        if (!state.hasWindowFocus) return "window_not_focused"
        if (state.isImeVisible) return "keyboard_visible"
        if (state.isInVoiceCall) return "in_voice_call"
        if (state.isRecordingAudio) return "recording_audio"
        if (!state.extraQuietCheckPassed) return "extra_quiet_check_false"
        return null
    }

    fun isWithinTtl(createdAtMs: Long, nowMs: Long, ttlMs: Long): Boolean {
        if (createdAtMs <= 0L) return false
        val age = nowMs - createdAtMs
        return age in 0..ttlMs
    }

    fun appendActiveDay(existingDays: List<String>, dayKey: String, maxKeep: Int = MAX_TRACKED_ACTIVE_DAYS): List<String> {
        val trimmed = dayKey.trim()
        if (trimmed.isEmpty()) return existingDays
        if (existingDays.contains(trimmed)) return existingDays
        val updated = existingDays + trimmed
        return if (updated.size > maxKeep) updated.takeLast(maxKeep) else updated
    }
}
