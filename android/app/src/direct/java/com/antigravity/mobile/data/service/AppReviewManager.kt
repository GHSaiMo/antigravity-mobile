package com.antigravity.mobile.data.service

import android.app.Activity
import android.content.Context

/**
 * Direct-distribution flavor no-op stub.
 *
 * Keeps the GitHub / website sideload APK (`direct` flavor) completely free of
 * Google Play Core In-App Review dependencies while sharing identical call sites.
 */
object AppReviewManager {
    const val isSupported: Boolean = false

    fun attachActivity(activity: Activity, prefs: PreferencesManager) = Unit

    fun detachActivity(activity: Activity) = Unit

    fun recordActiveDayIfEligible(context: Context? = null, prefs: PreferencesManager? = null) = Unit

    fun recordFriction() = Unit

    fun cancelScheduledPrompt() = Unit

    fun recordInAppApprovalSucceeded(cascadeId: String) = Unit

    fun recordBackgroundDelight(
        moment: ReviewBackgroundDelightMoment,
        cascadeId: String,
        context: Context? = null,
        prefs: PreferencesManager? = null
    ) = Unit

    fun recordTurnCompleted(
        cascadeId: String,
        anchorMessageId: String,
        usedTools: Boolean,
        afterRemoteApproval: Boolean = false,
        reason: String = "turn_completed",
        bonusOverride: Int? = null,
        isQuietCheck: (() -> Boolean)? = null
    ) = Unit

    fun recordHighValueDelight(
        moment: ReviewHighValueMoment,
        deferUntilDismiss: Boolean = true
    ) = Unit

    fun flushPendingPromptIfReady(
        delayMs: Long = AppReviewPolicy.SHEET_DISMISS_DELAY_MS,
        isQuietCheck: (() -> Boolean)? = null
    ) = Unit

    fun flushBackgroundDelightIfReady(
        delayMs: Long = AppReviewPolicy.BACKGROUND_FLUSH_DELAY_MS,
        isQuietCheck: (() -> Boolean)? = null
    ) = Unit
}
