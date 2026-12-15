package com.antigravity.mobile.data.service

import android.app.Activity
import android.content.Context
import android.content.SharedPreferences
import android.util.Log
import com.antigravity.mobile.BuildConfig
import com.google.android.play.core.review.ReviewManagerFactory
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import java.lang.ref.WeakReference
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

/**
 * Google Play In-App Review manager (`play` flavor only).
 *
 * Design principles (aligned with iOS `AppReviewManager.swift` and Google Play policy):
 * 1. Zero UI intrusion: no custom pre-prompt dialogs, no "do you like this app?" gating,
 *    no visible buttons added to any screen.
 * 2. Delight-gated & calm timing: only triggers after real paired usage crosses >= 18h,
 *    >= 2 distinct active days, >= 2 completed delight loops, and delight score >= 4,
 *    strictly after a clean positive completion with a quiet pause.
 * 3. Strong friction protection: errors, cancellations, commit failures, or approvals failing
 *    trigger a 15-minute cooldown and cancel any pending review request.
 * 4. Quota-respectful & fail-silent: max once per version and >= 90 days between requests;
 *    gracefully no-ops when sideloaded or when Play Services declines to display the sheet.
 */
object AppReviewManager {
    const val isSupported: Boolean = true

    private const val TAG = "AppReviewManager"
    private const val PREFS_NAME = "antigravity_review_prefs"

    private const val KEY_FIRST_PAIRED_USE_AT = "first_paired_use_at_ms"
    private const val KEY_ACTIVE_DAYS = "active_days_csv"
    private const val KEY_DELIGHT_SCORE = "delight_score"
    private const val KEY_DELIGHT_LOOPS = "completed_delight_loops"
    private const val KEY_LAST_PROMPTED_AT = "last_prompted_at_ms"
    private const val KEY_LAST_PROMPTED_VERSION = "last_prompted_version"
    private const val KEY_BG_DELIGHT_AT = "bg_delight_at_ms"
    private const val KEY_BG_DELIGHT_REASON = "bg_delight_reason"

    private data class PendingMoment(val reason: String, val createdAtMs: Long)

    private val mainScope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private val scheduleLock = Any()
    @Volatile
    private var appContext: Context? = null
    @Volatile
    private var prefsManager: PreferencesManager? = null
    @Volatile
    private var activityRef: WeakReference<Activity>? = null
    @Volatile
    private var isActivityResumed: Boolean = false

    @Volatile
    private var lastFrictionAtMs: Long = 0L
    @Volatile
    private var hasRequestedInCurrentLaunch: Boolean = false
    @Volatile
    private var pendingMoment: PendingMoment? = null
    private var scheduledJob: Job? = null
    @Volatile
    private var lastTurnCompletionKey: String = ""
    @Volatile
    private var lastApprovalCascadeId: String = ""
    @Volatile
    private var lastApprovalAtMs: Long = 0L

    private fun reviewPrefs(context: Context? = appContext): SharedPreferences? {
        val ctx = context?.applicationContext ?: return null
        return ctx.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
    }

    private fun todayKey(nowMs: Long = System.currentTimeMillis()): String {
        return SimpleDateFormat("yyyy-MM-dd", Locale.US).format(Date(nowMs))
    }

    private fun isRealPairedSession(prefs: PreferencesManager? = prefsManager): Boolean {
        val pm = prefs ?: return false
        if (!pm.isPaired() || pm.isDemoMode || DemoGateway.isEnabled) return false
        val token = pm.deviceToken?.trim().orEmpty()
        val url = pm.gatewayBaseUrl?.trim().orEmpty()
        if (token.equals("demo", ignoreCase = true) || url.startsWith("demo://", ignoreCase = true)) {
            return false
        }
        return true
    }

    private fun readActiveDays(sp: SharedPreferences): List<String> {
        val raw = sp.getString(KEY_ACTIVE_DAYS, "").orEmpty()
        if (raw.isBlank()) return emptyList()
        return raw.split(',').map { it.trim() }.filter { it.isNotEmpty() }
    }

    private fun currentSnapshot(sp: SharedPreferences, prefs: PreferencesManager?): ReviewEligibilitySnapshot {
        return ReviewEligibilitySnapshot(
            isRealPairedSession = isRealPairedSession(prefs),
            hasRequestedInCurrentLaunch = hasRequestedInCurrentLaunch,
            lastFrictionAtMs = lastFrictionAtMs,
            currentAppVersion = BuildConfig.VERSION_NAME,
            lastPromptedVersion = sp.getString(KEY_LAST_PROMPTED_VERSION, null),
            lastPromptedAtMs = sp.getLong(KEY_LAST_PROMPTED_AT, 0L),
            firstPairedUseAtMs = sp.getLong(KEY_FIRST_PAIRED_USE_AT, 0L),
            activeDaysCount = readActiveDays(sp).size,
            completedDelightLoops = sp.getInt(KEY_DELIGHT_LOOPS, 0),
            delightScore = sp.getInt(KEY_DELIGHT_SCORE, 0)
        )
    }

    private fun persistBackgroundDelight(sp: SharedPreferences, reason: String, nowMs: Long) {
        sp.edit()
            .putLong(KEY_BG_DELIGHT_AT, nowMs)
            .putString(KEY_BG_DELIGHT_REASON, reason)
            .apply()
    }

    private fun clearBackgroundDelight(sp: SharedPreferences?) {
        sp?.edit()
            ?.remove(KEY_BG_DELIGHT_AT)
            ?.remove(KEY_BG_DELIGHT_REASON)
            ?.apply()
    }

    fun attachActivity(activity: Activity, prefs: PreferencesManager) {
        appContext = activity.applicationContext
        prefsManager = prefs
        activityRef = WeakReference(activity)
        isActivityResumed = true
    }

    fun detachActivity(activity: Activity) {
        if (activityRef?.get() === activity) {
            isActivityResumed = false
            cancelScheduledPrompt()
        }
    }

    fun recordActiveDayIfEligible(context: Context? = null, prefs: PreferencesManager? = null) {
        val effectivePrefs = prefs ?: prefsManager
        if (context != null) appContext = context.applicationContext
        if (prefs != null) prefsManager = prefs
        if (!isRealPairedSession(effectivePrefs)) return
        val sp = reviewPrefs(context ?: appContext) ?: return
        val nowMs = System.currentTimeMillis()
        val editor = sp.edit()
        if (sp.getLong(KEY_FIRST_PAIRED_USE_AT, 0L) <= 0L) {
            editor.putLong(KEY_FIRST_PAIRED_USE_AT, nowMs)
        }
        val existing = readActiveDays(sp)
        val updated = AppReviewPolicy.appendActiveDay(existing, todayKey(nowMs))
        if (updated != existing) {
            editor.putString(KEY_ACTIVE_DAYS, updated.joinToString(","))
        }
        editor.apply()
    }

    fun recordFriction() {
        lastFrictionAtMs = System.currentTimeMillis()
        pendingMoment = null
        clearBackgroundDelight(reviewPrefs())
        cancelScheduledPrompt()
        debugLog("recordFriction -> cleared pending/bg delight, cooldown 15m")
    }

    fun cancelScheduledPrompt() {
        val jobToCancel = synchronized(scheduleLock) {
            val prev = scheduledJob
            scheduledJob = null
            prev
        }
        jobToCancel?.cancel()
    }

    fun recordInAppApprovalSucceeded(cascadeId: String) {
        if (!isRealPairedSession()) return
        val cid = cascadeId.trim()
        val nowMs = System.currentTimeMillis()
        if (cid == lastApprovalCascadeId && nowMs - lastApprovalAtMs in 0 until 10_000L) {
            return
        }
        lastApprovalCascadeId = cid
        lastApprovalAtMs = nowMs

        recordActiveDayIfEligible()
        val sp = reviewPrefs() ?: return
        val nextScore = sp.getInt(KEY_DELIGHT_SCORE, 0) + 1
        val nextLoops = sp.getInt(KEY_DELIGHT_LOOPS, 0) + 1
        sp.edit()
            .putInt(KEY_DELIGHT_SCORE, nextScore)
            .putInt(KEY_DELIGHT_LOOPS, nextLoops)
            .apply()
        persistBackgroundDelight(sp, "in_app_approval", nowMs)
        debugLog("recordInAppApprovalSucceeded -> score=$nextScore, loops=$nextLoops")
    }

    fun recordBackgroundDelight(
        moment: ReviewBackgroundDelightMoment,
        cascadeId: String,
        context: Context? = null,
        prefs: PreferencesManager? = null
    ) {
        val effectivePrefs = prefs ?: prefsManager
        if (!isRealPairedSession(effectivePrefs)) return
        recordActiveDayIfEligible(context, effectivePrefs)
        val sp = reviewPrefs(context ?: appContext) ?: return
        val nowMs = System.currentTimeMillis()
        val nextScore = sp.getInt(KEY_DELIGHT_SCORE, 0) + moment.score
        val nextLoops = sp.getInt(KEY_DELIGHT_LOOPS, 0) + 1
        sp.edit()
            .putInt(KEY_DELIGHT_SCORE, nextScore)
            .putInt(KEY_DELIGHT_LOOPS, nextLoops)
            .apply()
        persistBackgroundDelight(sp, moment.rawValue, nowMs)
        debugLog("recordBackgroundDelight(${moment.rawValue}) -> score=$nextScore, loops=$nextLoops")
    }

    fun recordTurnCompleted(
        cascadeId: String,
        anchorMessageId: String,
        usedTools: Boolean,
        afterRemoteApproval: Boolean = false,
        reason: String = "turn_completed",
        bonusOverride: Int? = null,
        isQuietCheck: (() -> Boolean)? = null
    ) {
        if (!isRealPairedSession()) return
        if (cascadeId.isBlank() || anchorMessageId.isBlank()) return
        val dedupKey = "$cascadeId|$anchorMessageId"
        if (dedupKey == lastTurnCompletionKey) return
        lastTurnCompletionKey = dedupKey

        recordActiveDayIfEligible()
        val sp = reviewPrefs() ?: return
        val bonus = bonusOverride ?: if (usedTools || afterRemoteApproval) 2 else 1
        val nextScore = sp.getInt(KEY_DELIGHT_SCORE, 0) + bonus
        val nextLoops = sp.getInt(KEY_DELIGHT_LOOPS, 0) + 1
        sp.edit()
            .putInt(KEY_DELIGHT_SCORE, nextScore)
            .putInt(KEY_DELIGHT_LOOPS, nextLoops)
            .apply()

        val nowMs = System.currentTimeMillis()
        val blocker = AppReviewPolicy.eligibilityBlocker(currentSnapshot(sp, prefsManager), nowMs)
        if (blocker != null) {
            debugLog("recordTurnCompleted($reason) score=$nextScore, loops=$nextLoops -> blocked: $blocker")
            return
        }

        pendingMoment = PendingMoment(reason = reason, createdAtMs = nowMs)
        schedulePrompt(AppReviewPolicy.TURN_COMPLETED_DELAY_MS, reason, isQuietCheck)
    }

    fun recordHighValueDelight(
        moment: ReviewHighValueMoment,
        deferUntilDismiss: Boolean = true
    ) {
        if (!isRealPairedSession()) return
        recordActiveDayIfEligible()
        val sp = reviewPrefs() ?: return
        val nextScore = sp.getInt(KEY_DELIGHT_SCORE, 0) + moment.score
        val nextLoops = sp.getInt(KEY_DELIGHT_LOOPS, 0) + 1
        sp.edit()
            .putInt(KEY_DELIGHT_SCORE, nextScore)
            .putInt(KEY_DELIGHT_LOOPS, nextLoops)
            .apply()

        val nowMs = System.currentTimeMillis()
        val blocker = AppReviewPolicy.eligibilityBlocker(currentSnapshot(sp, prefsManager), nowMs)
        if (blocker != null) {
            debugLog("recordHighValueDelight(${moment.rawValue}) score=$nextScore, loops=$nextLoops -> blocked: $blocker")
            return
        }

        pendingMoment = PendingMoment(reason = moment.rawValue, createdAtMs = nowMs)
        if (!deferUntilDismiss) {
            schedulePrompt(AppReviewPolicy.BACKGROUND_FLUSH_DELAY_MS, moment.rawValue, null)
        }
    }

    fun flushPendingPromptIfReady(
        delayMs: Long = AppReviewPolicy.SHEET_DISMISS_DELAY_MS,
        isQuietCheck: (() -> Boolean)? = null
    ) {
        val sp = reviewPrefs() ?: return
        val nowMs = System.currentTimeMillis()
        val pending = pendingMoment
        if (pending != null) {
            if (AppReviewPolicy.isWithinTtl(pending.createdAtMs, nowMs, AppReviewPolicy.PENDING_MOMENT_TTL_MS)) {
                val blocker = AppReviewPolicy.eligibilityBlocker(currentSnapshot(sp, prefsManager), nowMs)
                if (blocker != null) {
                    debugLog("flushPendingPromptIfReady(${pending.reason}) -> blocked: $blocker")
                    pendingMoment = null
                    return
                }
                schedulePrompt(delayMs, pending.reason, isQuietCheck)
                return
            } else {
                pendingMoment = null
            }
        }
        flushBackgroundDelightIfReady(maxOf(delayMs, AppReviewPolicy.BACKGROUND_FLUSH_DELAY_MS), isQuietCheck)
    }

    fun flushBackgroundDelightIfReady(
        delayMs: Long = AppReviewPolicy.BACKGROUND_FLUSH_DELAY_MS,
        isQuietCheck: (() -> Boolean)? = null
    ) {
        val sp = reviewPrefs() ?: return
        val bgAt = sp.getLong(KEY_BG_DELIGHT_AT, 0L)
        if (bgAt <= 0L) return
        val nowMs = System.currentTimeMillis()
        if (!AppReviewPolicy.isWithinTtl(bgAt, nowMs, AppReviewPolicy.BACKGROUND_DELIGHT_TTL_MS)) {
            clearBackgroundDelight(sp)
            return
        }
        val reason = sp.getString(KEY_BG_DELIGHT_REASON, "background_delight") ?: "background_delight"
        val blocker = AppReviewPolicy.eligibilityBlocker(currentSnapshot(sp, prefsManager), nowMs)
        if (blocker != null) {
            debugLog("flushBackgroundDelightIfReady($reason) -> blocked: $blocker")
            return
        }
        schedulePrompt(delayMs, reason, isQuietCheck)
    }

    private fun schedulePrompt(
        delayMs: Long,
        reason: String,
        extraQuietCheck: (() -> Boolean)?
    ) {
        val clamped = maxOf(300L, delayMs)
        val prevJob: Job?
        synchronized(scheduleLock) {
            prevJob = scheduledJob
            scheduledJob = mainScope.launch {
                val selfJob = coroutineContext[Job]
                delay(clamped)
                synchronized(scheduleLock) {
                    if (scheduledJob === selfJob) {
                        scheduledJob = null
                    }
                }
                attemptPresentReviewIfQuiet(reason, extraQuietCheck)
            }
        }
        prevJob?.cancel()
    }

    private fun attemptPresentReviewIfQuiet(
        reason: String,
        extraQuietCheck: (() -> Boolean)?
    ) {
        val sp = reviewPrefs() ?: return
        val nowMs = System.currentTimeMillis()
        val blocker = AppReviewPolicy.eligibilityBlocker(currentSnapshot(sp, prefsManager), nowMs)
        if (blocker != null) {
            debugLog("attemptPresent($reason) skipped -> $blocker")
            return
        }
        if (!isActivityResumed) {
            debugLog("attemptPresent($reason) skipped -> activity_not_resumed")
            return
        }
        val activity = activityRef?.get()
        if (activity == null || activity.isFinishing || activity.isDestroyed) {
            debugLog("attemptPresent($reason) skipped -> no_live_activity")
            return
        }
        if (extraQuietCheck != null && !extraQuietCheck()) {
            debugLog("attemptPresent($reason) skipped -> extra_quiet_check_false")
            return
        }

        // Consume pending state and persist frequency-cap markers before requesting Play flow.
        pendingMoment = null
        clearBackgroundDelight(sp)
        hasRequestedInCurrentLaunch = true
        sp.edit()
            .putLong(KEY_LAST_PROMPTED_AT, nowMs)
            .putString(KEY_LAST_PROMPTED_VERSION, BuildConfig.VERSION_NAME)
            .apply()

        try {
            val reviewManager = ReviewManagerFactory.create(activity)
            reviewManager.requestReviewFlow().addOnCompleteListener { task ->
                if (!task.isSuccessful) {
                    debugLog("requestReviewFlow unsuccessful: ${task.exception?.message}")
                    return@addOnCompleteListener
                }
                val liveActivity = activityRef?.get() ?: return@addOnCompleteListener
                if (!isActivityResumed || liveActivity.isFinishing || liveActivity.isDestroyed) {
                    return@addOnCompleteListener
                }
                try {
                    reviewManager.launchReviewFlow(liveActivity, task.result)
                    debugLog("Launched Google Play In-App Review flow (reason=$reason)")
                } catch (e: Throwable) {
                    debugLog("launchReviewFlow ignored error: ${e.message}")
                }
            }
        } catch (e: Throwable) {
            debugLog("ReviewManagerFactory ignored error: ${e.message}")
        }
    }

    private fun debugLog(message: String) {
        if (BuildConfig.DEBUG) {
            Log.d(TAG, message)
        }
    }
}
