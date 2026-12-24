package com.antigravity.mobile.data.service

import android.app.Activity
import android.app.Notification
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.provider.Settings
import android.util.Log
import androidx.annotation.RequiresApi
import com.antigravity.mobile.R
import com.antigravity.mobile.ui.util.loc

/**
 * Standard Android 16 (API 36+) Live Updates (Promoted Ongoing Notifications) helper.
 *
 * Uses strictly AOSP-standard Android 16 APIs (`POST_PROMOTED_NOTIFICATIONS`,
 * `android.requestPromotedOngoing`, `setShortCriticalText`, `Notification.ProgressStyle`,
 * `canPostPromotedNotifications`, and `ACTION_APP_NOTIFICATION_PROMOTION_SETTINGS`) so
 * Android 16+ ROMs (Pixel, ColorOS 16 Fluid Cloud, HyperOS 3.0.300+ Hyper Island,
 * MagicOS 10 Magic Capsule, One UI 8 Now Bar, etc.) automatically render ongoing Agent tasks
 * into their native status-bar capsule / island surfaces without vendor-private SDKs.
 */
object LiveUpdateSupport {
    private const val TAG = "LiveUpdateSupport"

    const val MIN_LIVE_UPDATE_SDK = 36
    const val EXTRA_REQUEST_PROMOTED_ONGOING = "android.requestPromotedOngoing"
    const val PROMOTION_CHECK_DELAY_MS = 600L
    const val MAX_SHORT_CRITICAL_TEXT_LEN = 14

    // Approved non-magenta palette colors matching Multigravity's visual system.
    internal const val COLOR_INDIGO = 0xFF4F46E5.toInt()
    internal const val COLOR_AMBER = 0xFFF59E0B.toInt()
    internal const val COLOR_RED = 0xFFEF4444.toInt()

    data class DiagnosticSnapshot(
        val lastCanPostPromoted: Boolean? = null,
        val lastHasPromotableCharacteristics: Boolean? = null,
        val lastPromotedOngoingFlag: Boolean? = null,
        val lastShortCriticalText: String = "",
        val lastUpdatedAtMs: Long = 0L
    )

    @Volatile
    private var diagnosticSnapshot: DiagnosticSnapshot = DiagnosticSnapshot()

    fun isSupported(sdkInt: Int = Build.VERSION.SDK_INT): Boolean = sdkInt >= MIN_LIVE_UPDATE_SDK

    /**
     * Pure gate deciding whether Settings → Notifications & Live Updates should show the
     * conditional "Enable Live Updates" system permission guidance row.
     *
     * Remains completely hidden on Android 15 and below, when standard notifications are not yet
     * granted (avoiding stacked warnings), when Live Updates are toggled off, or once promoted
     * notifications are already allowed.
     */
    fun shouldShowPromotionPermissionBanner(
        sdkInt: Int,
        notificationsGranted: Boolean,
        liveActivitiesEnabled: Boolean,
        canPostPromoted: Boolean
    ): Boolean {
        return sdkInt >= MIN_LIVE_UPDATE_SDK &&
            notificationsGranted &&
            liveActivitiesEnabled &&
            !canPostPromoted
    }

    /**
     * Returns true when the device runs Android 16+ and the user/system currently allows this
     * app to post promoted Live Update notifications.
     */
    fun canPostPromotedNotifications(context: Context): Boolean {
        if (!isSupported()) return false
        return try {
            val nm = context.getSystemService(Context.NOTIFICATION_SERVICE) as? NotificationManager
            nm?.canPostPromotedNotifications() == true
        } catch (e: Throwable) {
            Log.w(TAG, "canPostPromotedNotifications failed: ${e.message}")
            false
        }
    }

    /**
     * Opens the Android 16 system promotion settings screen for this app, falling back cleanly
     * to app notification settings or app details if an OEM lacks the promotion settings activity.
     */
    fun openPromotionSettings(context: Context): Boolean {
        val candidates = mutableListOf<Intent>()
        if (isSupported()) {
            candidates.add(
                Intent(Settings.ACTION_APP_NOTIFICATION_PROMOTION_SETTINGS).apply {
                    putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName)
                }
            )
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            candidates.add(
                Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).apply {
                    putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName)
                }
            )
        }
        candidates.add(
            Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS).apply {
                data = Uri.fromParts("package", context.packageName, null)
            }
        )

        for (intent in candidates) {
            if (context !is Activity) {
                intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            }
            try {
                context.startActivity(intent)
                return true
            } catch (_: ActivityNotFoundException) {
                // Try next fallback
            } catch (e: SecurityException) {
                Log.w(TAG, "Failed to launch ${intent.action}: ${e.message}")
            }
        }
        return false
    }

    /**
     * Produces a short, privacy-safe status bar chip label (never includes conversation titles,
     * prompts, or command arguments) sized to fit Android 16's 96dp status chip cleanly.
     */
    fun formatShortCriticalText(
        hasPendingAction: Boolean,
        isHighRiskAction: Boolean,
        stepCount: Int,
        runningTaskCount: Int,
        status: String
    ): String {
        val raw = when {
            hasPendingAction && isHighRiskAction -> "高危审批".loc
            hasPendingAction -> "待审批".loc
            stepCount > 0 -> "第 $stepCount 步".loc
            runningTaskCount > 0 || LiveActivityStatusHelper.isStatusRunning(status) -> "运行中".loc
            else -> "运行中".loc
        }.trim()
        return if (raw.length <= MAX_SHORT_CRITICAL_TEXT_LEN) {
            raw
        } else {
            raw.take(MAX_SHORT_CRITICAL_TEXT_LEN).trimEnd()
        }
    }

    internal data class PromotableActivityCandidate(
        val cascadeId: String,
        val hasPendingAction: Boolean,
        val isHighRiskAction: Boolean,
        val updatedAtMs: Long
    )

    internal fun runningSegmentColor(): Int = COLOR_INDIGO

    internal fun approvalSegmentColors(isHighRiskAction: Boolean): Pair<Int, Int> {
        return COLOR_INDIGO to (if (isHighRiskAction) COLOR_RED else COLOR_AMBER)
    }

    /**
     * Elects at most ONE active conversation to request Android 16 status-bar island promotion
     * (`EXTRA_REQUEST_PROMOTED_ONGOING`).
     *
     * Posting multiple simultaneous promoted notifications from one app overflows 2-slot OEM
     * islands (such as Xiaomi HyperOS 3 Super Island) into AOSP's native status-bar Live Update
     * chip, causing overlapping duplicate pills and hogging side island slots.
     *
     * Priority order:
     * 1. High-risk pending approval (`hasPendingAction && isHighRiskAction`)
     * 2. Standard pending approval (`hasPendingAction`)
     * 3. Ongoing task — sticky to [currentPromotedCascadeId] when tied in urgency so concurrently
     *    ticking tasks never bounce on the status bar; otherwise prefers [preferredCascadeId]
     *    (active open conversation) and then the most recently updated candidate.
     */
    internal fun selectPromotedCascadeId(
        candidates: Collection<PromotableActivityCandidate>,
        currentPromotedCascadeId: String?,
        preferredCascadeId: String?
    ): String? {
        if (candidates.isEmpty()) return null

        fun urgencyRank(c: PromotableActivityCandidate): Int = when {
            c.hasPendingAction && c.isHighRiskAction -> 2
            c.hasPendingAction -> 1
            else -> 0
        }

        val maxUrgency = candidates.maxOf { urgencyRank(it) }
        val topTier = candidates.filter { urgencyRank(it) == maxUrgency }

        if (!currentPromotedCascadeId.isNullOrBlank()) {
            topTier.firstOrNull { it.cascadeId == currentPromotedCascadeId }?.let { return it.cascadeId }
        }
        if (!preferredCascadeId.isNullOrBlank()) {
            topTier.firstOrNull { it.cascadeId == preferredCascadeId }?.let { return it.cascadeId }
        }
        return topTier.sortedWith(
            compareByDescending<PromotableActivityCandidate> { it.updatedAtMs }
                .thenBy { it.cascadeId }
        ).first().cascadeId
    }

    /**
     * Builds an Android 16 standard Live Update (promoted ongoing) notification.
     *
     * Strictly follows Android 16 promotion rules:
     * - Ongoing (`setOngoing(true)`)
     * - Standard `Notification.ProgressStyle` template (no custom `RemoteViews`)
     * - Non-colorized (`setColorized` not enabled), non-group-summary
     * - Non-MIN channel (`CHANNEL_LIVE_UPDATES`, silent `IMPORTANCE_DEFAULT`)
     * - Explicit `EXTRA_REQUEST_PROMOTED_ONGOING = true` and compact `setShortCriticalText`
     */
    @RequiresApi(MIN_LIVE_UPDATE_SDK)
    fun buildPromotedOngoingNotification(
        context: Context,
        channelId: String,
        displayTitle: String,
        displayBody: String,
        subText: String,
        accentColor: Int,
        contentIntent: PendingIntent,
        visibility: Int,
        publicVersion: Notification?,
        status: String,
        stepCount: Int,
        runningTaskCount: Int,
        hasPendingAction: Boolean,
        isHighRiskAction: Boolean,
        cascadeId: String,
        pendingStepIndex: Int?,
        pendingActionKind: String? = null,
        showStopButton: Boolean = true,
        showApprovalButtons: Boolean = true,
        gatewayId: String? = null
    ): Notification {
        val shortChipText = formatShortCriticalText(
            hasPendingAction = hasPendingAction,
            isHighRiskAction = isHighRiskAction,
            stepCount = stepCount,
            runningTaskCount = runningTaskCount,
            status = status
        )

        val progressStyle = if (hasPendingAction) {
            val (completedColor, pendingColor) = approvalSegmentColors(isHighRiskAction)
            Notification.ProgressStyle()
                .setStyledByProgress(true)
                .setProgressIndeterminate(false)
                .addProgressSegment(Notification.ProgressStyle.Segment(75).setColor(completedColor))
                .addProgressSegment(Notification.ProgressStyle.Segment(25).setColor(pendingColor))
                .setProgress(75)
        } else {
            // Per AOSP ProgressStyle contract, providing one explicit Segment styles the
            // indeterminate bar with our brand Indigo instead of falling back to wallpaper-derived
            // Material You accent tints (which can wash out on light notification cards).
            Notification.ProgressStyle()
                .setProgressIndeterminate(true)
                .addProgressSegment(Notification.ProgressStyle.Segment(100).setColor(runningSegmentColor()))
        }

        val promotionExtras = Bundle().apply {
            putBoolean(EXTRA_REQUEST_PROMOTED_ONGOING, true)
            putString(LiveActivityNotificationManager.EXTRA_LIVE_CASCADE_ID, cascadeId)
            putString(
                LiveActivityNotificationManager.EXTRA_LIVE_STATE,
                LiveActivityNotificationManager.LIVE_STATE_ONGOING
            )
            gatewayId?.trim()?.takeIf { it.isNotEmpty() }?.let {
                putString(LiveActivityNotificationManager.EXTRA_LIVE_GATEWAY_ID, it)
            }
        }

        val builder = Notification.Builder(context, channelId)
            .setContentTitle(displayTitle)
            .setContentText(displayBody)
            .setSubText(subText)
            .setSmallIcon(R.drawable.ic_stat_antigravity)
            .setColor(accentColor)
            .setContentIntent(contentIntent)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setVisibility(visibility)
            .setCategory(Notification.CATEGORY_PROGRESS)
            .setShortCriticalText(shortChipText)
            .setStyle(progressStyle)
            .addExtras(promotionExtras)

        if (visibility == Notification.VISIBILITY_PRIVATE && publicVersion != null) {
            builder.setPublicVersion(publicVersion)
        }

        val isReviewOnlyAction = NotificationActionReceiver.requiresInAppReview(pendingActionKind)
        if (hasPendingAction) {
            if (isReviewOnlyAction && !isHighRiskAction) {
                // Multi-choice questions / workflow reviews / elicitations must open the app;
                // never expose background Allow/Reject actions on promoted Live Updates / Now Bar.
                builder.addAction(
                    NotificationActionReceiver.buildPlatformAuthenticatedAction(
                        title = "打开核验".loc,
                        pendingIntent = contentIntent,
                        requireAuthentication = false
                    )
                )
            } else if (showApprovalButtons) {
                if (isHighRiskAction) {
                    builder.addAction(
                        NotificationActionReceiver.buildPlatformAuthenticatedAction(
                            title = "打开核验".loc,
                            pendingIntent = contentIntent,
                            requireAuthentication = false
                        )
                    )
                } else {
                    builder.addAction(
                        NotificationActionReceiver.buildPlatformAuthenticatedAction(
                            title = "允许".loc,
                            pendingIntent = NotificationActionReceiver.buildPendingIntent(
                                context,
                                NotificationActionReceiver.ACTION_APPROVE,
                                cascadeId,
                                expectedStepIndex = pendingStepIndex
                            ),
                            requireAuthentication = true
                        )
                    )
                }
                builder.addAction(
                    NotificationActionReceiver.buildPlatformAuthenticatedAction(
                        title = "拒绝".loc,
                        pendingIntent = NotificationActionReceiver.buildPendingIntent(
                            context,
                            NotificationActionReceiver.ACTION_REJECT,
                            cascadeId,
                            expectedStepIndex = pendingStepIndex
                        ),
                        requireAuthentication = true
                    )
                )
            }
        } else if (LiveActivityStatusHelper.isStatusRunning(status)) {
            if (showStopButton) {
                builder.addAction(
                    NotificationActionReceiver.buildPlatformAuthenticatedAction(
                        title = "停止".loc,
                        pendingIntent = NotificationActionReceiver.buildPendingIntent(
                            context,
                            NotificationActionReceiver.ACTION_STOP,
                            cascadeId
                        ),
                        requireAuthentication = true
                    )
                )
            }
        }

        val notification = builder.build()
        val canPost = canPostPromotedNotifications(context)
        val hasCharacteristics = try {
            notification.hasPromotableCharacteristics()
        } catch (_: Throwable) {
            null
        }
        diagnosticSnapshot = diagnosticSnapshot.copy(
            lastCanPostPromoted = canPost,
            lastHasPromotableCharacteristics = hasCharacteristics,
            lastShortCriticalText = shortChipText,
            lastUpdatedAtMs = System.currentTimeMillis()
        )
        return notification
    }

    /**
     * Reads Android's active notification flags shortly after posting to verify whether the
     * system actually elevated the notification with [Notification.FLAG_PROMOTED_ONGOING].
     */
    fun inspectPostedPromotionFlag(context: Context, notifId: Int): Boolean? {
        if (!isSupported()) return null
        return try {
            val nm = context.getSystemService(Context.NOTIFICATION_SERVICE) as? NotificationManager
                ?: return null
            val active = nm.activeNotifications.firstOrNull { it.id == notifId } ?: return null
            val promoted = (active.notification.flags and Notification.FLAG_PROMOTED_ONGOING) != 0
            diagnosticSnapshot = diagnosticSnapshot.copy(
                lastCanPostPromoted = nm.canPostPromotedNotifications(),
                lastPromotedOngoingFlag = promoted,
                lastUpdatedAtMs = System.currentTimeMillis()
            )
            promoted
        } catch (e: Throwable) {
            Log.w(TAG, "inspectPostedPromotionFlag failed: ${e.message}")
            null
        }
    }

    internal fun currentDiagnosticSnapshot(): DiagnosticSnapshot = diagnosticSnapshot

    internal fun resetDiagnosticSnapshotForTest() {
        diagnosticSnapshot = DiagnosticSnapshot()
    }

    /**
     * Compact, privacy-safe diagnostic summary for `DiagnosticLogStore` field reports.
     */
    fun formatDiagnosticSummary(context: Context): String {
        val sdkInt = Build.VERSION.SDK_INT
        if (!isSupported(sdkInt)) {
            return "fallback (API $sdkInt < 36)"
        }
        val canPostNow = canPostPromotedNotifications(context)
        val snap = diagnosticSnapshot
        val parts = mutableListOf(
            "API $sdkInt",
            "channel=${NotificationChannelManager.liveActivityChannelId(sdkInt)}",
            "canPost=$canPostNow"
        )
        snap.lastHasPromotableCharacteristics?.let { parts.add("characteristics=$it") }
        snap.lastPromotedOngoingFlag?.let { parts.add("promotedFlag=$it") }
        if (snap.lastShortCriticalText.isNotBlank()) {
            parts.add("chip=\"${snap.lastShortCriticalText}\"")
        }
        return parts.joinToString(" · ")
    }
}
