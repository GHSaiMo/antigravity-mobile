package com.antigravity.mobile.data.service

import android.content.Context
import android.util.Log
import com.antigravity.mobile.MultigravityApplication
import com.google.firebase.FirebaseApp
import com.google.firebase.messaging.FirebaseMessaging
import kotlinx.coroutines.launch
import java.util.concurrent.atomic.AtomicLong

/**
 * Coordinates active Firebase Cloud Messaging (FCM) registration token retrieval and
 * multi-gateway synchronization with full graceful degradation when `google-services.json`
 * is absent (open-source builds) or Google Play Services is unavailable (non-GMS devices).
 */
object FcmTokenManager {
    private const val TAG = "FcmTokenManager"
    private const val MIN_REFRESH_INTERVAL_MS = 5_000L

    @Volatile
    private var appContext: Context? = null
    private val lastRefreshAttemptMs = AtomicLong(0L)
    @Volatile
    private var lastObservedSystemNotificationsEnabled: Boolean? = null
    @Volatile
    private var lastObservedPromotedLiveUpdatesEnabled: Boolean? = null
    @Volatile
    private var lastSyncedPreferencesSignature: String? = null

    fun init(context: Context) {
        appContext = context.applicationContext
    }

    /**
     * Checks current Android system notification & Live Update promotion permission states and
     * syncs effective push preferences to all paired gateways whenever system authorization or
     * preference signature changes (e.g. after returning from Android system notification settings).
     */
    fun syncPermissionStateIfChanged(
        context: Context? = appContext,
        prefs: PreferencesManager? = null,
        apiClient: ApiClient? = ApiClient.defaultInstance,
        force: Boolean = false
    ) {
        val ctx = context?.applicationContext ?: appContext ?: return
        val resolvedPrefs = prefs ?: PreferencesManager.shared(ctx)
        if (DemoGateway.isEnabled || resolvedPrefs.isDemoMode) return
        val store = GatewayProfileStore.getOrCreate(ctx, resolvedPrefs)
        if (!resolvedPrefs.isPaired() && store.profiles.isEmpty()) return

        val systemNotifEnabled = PushPermissionSyncPolicy.isSystemNotificationsEnabled(ctx)
        val canPostPromoted = LiveUpdateSupport.canPostPromotedNotifications(ctx)
        val prevNotif = lastObservedSystemNotificationsEnabled
        val prevPromoted = lastObservedPromotedLiveUpdatesEnabled
        lastObservedSystemNotificationsEnabled = systemNotifEnabled
        lastObservedPromotedLiveUpdatesEnabled = canPostPromoted

        val effectiveNotif = PushPermissionSyncPolicy.effectiveNotificationsEnabled(
            userPreference = resolvedPrefs.enablePushNotifications,
            systemNotificationsEnabled = systemNotifEnabled
        )
        val effectiveLive = PushPermissionSyncPolicy.effectiveLiveActivitiesEnabled(
            userPreference = resolvedPrefs.enableLiveActivities,
            systemNotificationsEnabled = systemNotifEnabled
        )
        val newSig = PushPermissionSyncPolicy.buildPreferencesSignature(
            effectiveNotificationsEnabled = effectiveNotif,
            effectiveLiveActivitiesEnabled = effectiveLive,
            canPostPromoted = canPostPromoted,
            langCode = com.antigravity.mobile.ui.util.L10n.currentLang.name,
            soundComplete = NotificationSoundOption.wireSoundId(AlertSoundCategory.COMPLETE, resolvedPrefs.notificationCompleteSound),
            soundAction = NotificationSoundOption.wireSoundId(AlertSoundCategory.ACTION, resolvedPrefs.notificationActionSound),
            soundError = NotificationSoundOption.wireSoundId(AlertSoundCategory.ERROR, resolvedPrefs.notificationErrorSound)
        )

        val notifChanged = PushPermissionSyncPolicy.shouldSyncOnNotificationStatusChange(
            previousSystemEnabled = prevNotif,
            currentSystemEnabled = systemNotifEnabled,
            userNotificationPreference = resolvedPrefs.enablePushNotifications,
            userLiveActivityPreference = resolvedPrefs.enableLiveActivities
        )
        val promotedChanged = PushPermissionSyncPolicy.shouldSyncOnPromotedLiveUpdateChange(
            previousPromotedEnabled = prevPromoted,
            currentPromotedEnabled = canPostPromoted,
            userLiveActivityPreference = resolvedPrefs.enableLiveActivities,
            systemNotificationsEnabled = systemNotifEnabled
        )
        val sigChanged = PushPermissionSyncPolicy.shouldInvalidateTokenSignaturesAfterPreferencesSync(
            previousPreferencesSignature = lastSyncedPreferencesSignature,
            newPreferencesSignature = newSig
        )

        if (!force && !notifChanged && !promotedChanged && !sigChanged) return
        lastSyncedPreferencesSignature = newSig

        val resolvedClient = apiClient ?: ApiClient.defaultInstance
            ?: ApiClient(ctx, resolvedPrefs, store.runtimeConnectionManager() ?: ConnectionManager(ctx))

        if (systemNotifEnabled && prevNotif == false) {
            refreshAndSyncIfPaired(ctx, resolvedPrefs, resolvedClient, force = true)
        }
        MultigravityApplication.appScope.launch {
            runCatching {
                resolvedClient.syncPushPreferencesToAllGateways(resolvedPrefs)
            }.onFailure { err ->
                Log.w(TAG, "syncPermissionStateIfChanged failed: ${err.message}")
            }
        }
    }

    /**
     * Safely reports whether FirebaseApp is initialized (i.e. `google-services.json` resources
     * were compiled into this APK/AAB). Never throws on open-source builds or non-GMS ROMs.
     */
    fun isFirebaseConfigured(context: Context): Boolean {
        val ctx = context.applicationContext
        return runCatching {
            FirebaseApp.getApps(ctx).isNotEmpty() || FirebaseApp.initializeApp(ctx) != null
        }.getOrElse { false }
    }

    /**
     * Fetches the current FCM registration token (when GMS + Firebase are available), saves it to
     * [PreferencesManager.fcmPushToken], and syncs it to all paired gateways. Falls back silently
     * to syncing any previously cached token when GMS is temporarily unreachable.
     */
    fun refreshAndSyncIfPaired(
        context: Context? = appContext,
        prefs: PreferencesManager? = null,
        apiClient: ApiClient? = ApiClient.defaultInstance,
        force: Boolean = false
    ) {
        val ctx = context?.applicationContext ?: appContext ?: return
        val resolvedPrefs = prefs ?: PreferencesManager.shared(ctx)
        val store = GatewayProfileStore.getOrCreate(ctx, resolvedPrefs)
        if (!resolvedPrefs.isPaired() && store.profiles.isEmpty()) return

        val now = System.currentTimeMillis()
        if (!force) {
            val prev = lastRefreshAttemptMs.get()
            if (prev > 0L && now - prev < MIN_REFRESH_INTERVAL_MS) return
            if (!lastRefreshAttemptMs.compareAndSet(prev, now)) return
        } else {
            lastRefreshAttemptMs.set(now)
        }

        val resolvedClient = apiClient ?: ApiClient.defaultInstance
            ?: ApiClient(ctx, resolvedPrefs, store.runtimeConnectionManager() ?: ConnectionManager(ctx))

        if (!isFirebaseConfigured(ctx)) {
            syncCachedTokenFallback(resolvedPrefs, resolvedClient)
            return
        }

        runCatching {
            FirebaseMessaging.getInstance().token.addOnCompleteListener { task ->
                if (task.isSuccessful) {
                    val freshToken = task.result?.trim().orEmpty()
                    if (freshToken.isNotEmpty()) {
                        resolvedPrefs.fcmPushToken = freshToken
                        MultigravityApplication.appScope.launch {
                            runCatching {
                                resolvedClient.syncPushTokenToAllGateways(freshToken)
                            }.onFailure { err ->
                                Log.w(TAG, "syncPushTokenToAllGateways failed: ${err.message}")
                            }
                        }
                        return@addOnCompleteListener
                    }
                } else {
                    Log.d(TAG, "FCM token fetch unavailable (GMS offline or unsupported): ${task.exception?.message}")
                }
                syncCachedTokenFallback(resolvedPrefs, resolvedClient)
            }
        }.onFailure { err ->
            Log.d(TAG, "FirebaseMessaging unavailable on this device: ${err.message}")
            syncCachedTokenFallback(resolvedPrefs, resolvedClient)
        }
    }

    private fun syncCachedTokenFallback(prefs: PreferencesManager, apiClient: ApiClient) {
        val cached = prefs.fcmPushToken?.trim().orEmpty()
        MultigravityApplication.appScope.launch {
            runCatching {
                if (cached.isNotEmpty()) {
                    apiClient.syncPushTokenToAllGateways(cached)
                } else {
                    apiClient.syncPushPreferencesToAllGateways(prefs)
                }
            }.onFailure { err ->
                Log.w(TAG, "fallback cached FCM token/preferences sync failed: ${err.message}")
            }
        }
    }
}
