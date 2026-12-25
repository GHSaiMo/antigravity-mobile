package com.antigravity.mobile.data.service

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.os.Build
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat

/**
 * Pure synchronization policy combining user-persisted notification toggles with Android
 * system permission states (App notifications + Android 16+ Live Updates promotion).
 *
 * Cold-start safety: `null` system states are treated as non-denied so we never falsely report
 * `false` to the gateway before OS permission state is inspected.
 */
object PushPermissionSyncPolicy {

    enum class LiveActivitySettingsPrompt {
        NONE,
        NOTIFICATIONS_DISABLED,
        PROMOTION_DISABLED
    }

    fun effectiveNotificationsEnabled(
        userPreference: Boolean,
        systemNotificationsEnabled: Boolean?
    ): Boolean = userPreference && (systemNotificationsEnabled != false)

    fun effectiveLiveActivitiesEnabled(
        userPreference: Boolean,
        systemNotificationsEnabled: Boolean?
    ): Boolean = userPreference && (systemNotificationsEnabled != false)

    fun shouldSyncOnNotificationStatusChange(
        previousSystemEnabled: Boolean?,
        currentSystemEnabled: Boolean,
        userNotificationPreference: Boolean,
        userLiveActivityPreference: Boolean
    ): Boolean {
        val prevNotif = effectiveNotificationsEnabled(userNotificationPreference, previousSystemEnabled)
        val curNotif = effectiveNotificationsEnabled(userNotificationPreference, currentSystemEnabled)
        if (prevNotif != curNotif) return true

        val prevLive = effectiveLiveActivitiesEnabled(userLiveActivityPreference, previousSystemEnabled)
        val curLive = effectiveLiveActivitiesEnabled(userLiveActivityPreference, currentSystemEnabled)
        return prevLive != curLive
    }

    fun shouldSyncOnPromotedLiveUpdateChange(
        previousPromotedEnabled: Boolean?,
        currentPromotedEnabled: Boolean,
        userLiveActivityPreference: Boolean,
        systemNotificationsEnabled: Boolean
    ): Boolean {
        if (!userLiveActivityPreference || !systemNotificationsEnabled) return false
        return previousPromotedEnabled != null && previousPromotedEnabled != currentPromotedEnabled
    }

    fun resolveLiveActivitySystemSettingsPrompt(
        isDemoMode: Boolean,
        sdkInt: Int,
        systemNotificationsEnabled: Boolean,
        liveActivitiesEnabled: Boolean,
        canPostPromoted: Boolean
    ): LiveActivitySettingsPrompt {
        if (isDemoMode) return LiveActivitySettingsPrompt.NONE
        if (!systemNotificationsEnabled) return LiveActivitySettingsPrompt.NOTIFICATIONS_DISABLED
        if (LiveUpdateSupport.shouldShowPromotionPermissionBanner(
                sdkInt = sdkInt,
                notificationsGranted = systemNotificationsEnabled,
                liveActivitiesEnabled = liveActivitiesEnabled,
                canPostPromoted = canPostPromoted
            )
        ) {
            return LiveActivitySettingsPrompt.PROMOTION_DISABLED
        }
        return LiveActivitySettingsPrompt.NONE
    }

    fun buildPreferencesSignature(
        effectiveNotificationsEnabled: Boolean,
        effectiveLiveActivitiesEnabled: Boolean,
        canPostPromoted: Boolean,
        langCode: String,
        soundComplete: String,
        soundAction: String,
        soundError: String
    ): String {
        return listOf(
            effectiveNotificationsEnabled.toString(),
            effectiveLiveActivitiesEnabled.toString(),
            canPostPromoted.toString(),
            langCode.trim(),
            soundComplete.trim(),
            soundAction.trim(),
            soundError.trim()
        ).joinToString("|")
    }

    fun shouldInvalidateTokenSignaturesAfterPreferencesSync(
        previousPreferencesSignature: String?,
        newPreferencesSignature: String
    ): Boolean = previousPreferencesSignature != newPreferencesSignature

    /**
     * Authoritative Android system notification check: validates both the app-level notification
     * toggle (`areNotificationsEnabled`) AND runtime `POST_NOTIFICATIONS` on Android 13+.
     */
    fun isSystemNotificationsEnabled(context: Context): Boolean {
        val appNotificationsEnabled = runCatching {
            NotificationManagerCompat.from(context.applicationContext).areNotificationsEnabled()
        }.getOrDefault(true)
        if (!appNotificationsEnabled) return false
        return if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            ContextCompat.checkSelfPermission(
                context.applicationContext,
                Manifest.permission.POST_NOTIFICATIONS
            ) == PackageManager.PERMISSION_GRANTED
        } else {
            true
        }
    }
}
