package com.antigravity.mobile.data.service

import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.util.Log
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.app.RemoteInput
import com.antigravity.mobile.MainActivity
import com.antigravity.mobile.R
import com.antigravity.mobile.ui.util.loc
import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

class AntigravityMessagingService : FirebaseMessagingService() {
    private val scope = CoroutineScope(Dispatchers.IO + SupervisorJob())

    override fun onNewToken(token: String) {
        super.onNewToken(token)
        val appCtx = applicationContext
        val prefs = PreferencesManager.shared(appCtx)
        prefs.fcmPushToken = token

        val store = GatewayProfileStore.getOrCreate(appCtx, prefs)
        if (prefs.isPaired() || store.profiles.isNotEmpty()) {
            val apiClient = ApiClient.defaultInstance
                ?: ApiClient(appCtx, prefs, store.runtimeConnectionManager() ?: ConnectionManager(appCtx))
            // Run on bounded process-lifetime appScope because FirebaseMessagingService may stop
            // and invoke onDestroy() immediately after onNewToken() returns, cancelling service scope.
            com.antigravity.mobile.MultigravityApplication.appScope.launch {
                kotlinx.coroutines.withTimeoutOrNull(10_000L) {
                    apiClient.syncPushTokenToAllGateways(token)
                }
            }
        }
    }

    override fun onMessageReceived(remoteMessage: RemoteMessage) {
        super.onMessageReceived(remoteMessage)

        val data = remoteMessage.data
        val pushAction = data["action"] ?: ""
        val category = data["category"] ?: ""
        val rawDeeplink = sanitizePushDeeplink(
            rawDeeplink = data["deeplink"]?.takeIf { it.isNotBlank() } ?: data["url"]?.takeIf { it.isNotBlank() },
            category = category
        )
        val gatewayId = extractGatewayId(data, rawDeeplink)
        val gatewayLabel = data["gatewayLabel"]?.trim()?.takeIf { it.isNotBlank() }
            ?: data["gateway_label"]?.trim()?.takeIf { it.isNotBlank() }
        val deeplink = appendGatewayQueryParam(rawDeeplink, gatewayId)
        val cascadeId = extractCascadeId(data, deeplink)
        val expectedStepIndex = extractExpectedStepIndex(data, deeplink)

        if (pushAction.equals("dismiss_approval", ignoreCase = true) ||
            category.equals("dismiss_approval", ignoreCase = true)
        ) {
            if (!cascadeId.isNullOrBlank()) {
                NotificationAlertDedup.clearCascade(cascadeId)
                dismissAlertNotification(applicationContext, cascadeId, gatewayId)
            }
            com.antigravity.mobile.widget.WidgetUpdater.onPushReceived(applicationContext, category)
            return
        }

        if (isSilentLiveEndPush(pushAction, category)) {
            if (!cascadeId.isNullOrBlank()) {
                dismissLiveActivityForRemoteEnd(
                    context = applicationContext,
                    cascadeId = cascadeId,
                    gatewayId = gatewayId,
                    finalState = data["state"]
                )
            }
            com.antigravity.mobile.widget.WidgetUpdater.onPushReceived(applicationContext, category)
            return
        }

        if (isGenericSilentPush(data["silent"])) {
            com.antigravity.mobile.widget.WidgetUpdater.onPushReceived(applicationContext, category)
            return
        }

        if (isTerminalLiveEndCategory(category) && !cascadeId.isNullOrBlank()) {
            // Clear any stuck OS ongoing Live Update / Fluid Cloud notification deterministically,
            // even if the app process was killed/recreated or loud push alerts are disabled.
            dismissLiveActivityForRemoteEnd(
                context = applicationContext,
                cascadeId = cascadeId,
                gatewayId = gatewayId,
                finalState = inferFinalStateFromCategory(category)
            )
        }

        com.antigravity.mobile.widget.WidgetUpdater.onPushReceived(applicationContext, category)

        val prefs = PreferencesManager.shared(applicationContext)
        if (!prefs.enablePushNotifications) return

        NotificationChannelManager.syncSoundChannels(applicationContext, prefs)

        val title = remoteMessage.notification?.title ?: data["title"] ?: "Antigravity 任务通知".loc
        val body = remoteMessage.notification?.body ?: data["body"] ?: ""
        val level = data["level"] ?: "active"

        val lowerCatForChannel = category.lowercase()
        val explicitSoundCategory = AlertSoundCategory.fromWireKey(data["soundCategory"])
        val soundCategory = explicitSoundCategory
            ?: NotificationSoundOption.classifyAlertCategory(
                category = category,
                level = level,
                rawTitle = title
            )
        val isAction = soundCategory == AlertSoundCategory.ACTION ||
            level.equals("timeSensitive", ignoreCase = true) ||
            level.equals("time-sensitive", ignoreCase = true) ||
            lowerCatForChannel.contains("action") ||
            lowerCatForChannel.contains("proceed")
        val isError = soundCategory == AlertSoundCategory.ERROR ||
            lowerCatForChannel.contains("error") ||
            lowerCatForChannel.contains("fail") ||
            lowerCatForChannel.contains("stall") ||
            lowerCatForChannel.contains("cache_miss") ||
            lowerCatForChannel.contains("cockpit")
        val isAlertDelivery = isAction || isError || explicitSoundCategory != null || (
            !level.equals("passive", ignoreCase = true) && (
                lowerCatForChannel.contains("complete") ||
                    lowerCatForChannel.contains("done") ||
                    lowerCatForChannel.contains("quota")
                )
            )
        val channelId = if (isAlertDelivery) {
            NotificationChannelManager.channelIdForCategory(applicationContext, prefs, soundCategory)
        } else {
            NotificationChannelManager.liveActivityChannelId()
        }

        val intent = Intent(applicationContext, MainActivity::class.java).apply {
            action = Intent.ACTION_VIEW
            setData(Uri.parse(deeplink))
            if (!gatewayId.isNullOrBlank()) {
                putExtra(NotificationActionReceiver.EXTRA_GATEWAY_ID, gatewayId)
            }
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }

        val notifId = if (!cascadeId.isNullOrBlank()) {
            alertNotificationIdForCascade(cascadeId, gatewayId)
        } else {
            (deeplink.hashCode() and 0x7FFFFFFF)
        }
        val pendingIntent = PendingIntent.getActivity(
            applicationContext,
            notifId,
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )

        val lowerCat = category.lowercase()
        val interactionType = data["interactionType"]?.trim()?.lowercase().orEmpty()
        val isHighRiskApproval = lowerCat == "antigravity_action_high"
        val isQuickReplyQuestion = isQuickReplyQuestionCategory(lowerCat)
        val isAutoCompactSuggestion = isAutoCompactSuggestionCategory(lowerCat)
        val isReviewOnlyApproval = !isQuickReplyQuestion && isReviewOnlyNotificationCategory(lowerCat, interactionType)
        val isStandardApproval = !isReviewOnlyApproval && !isQuickReplyQuestion &&
            (lowerCat == "antigravity_action" || lowerCat == "antigravity_proceed")

        val publicNotif = NotificationCompat.Builder(applicationContext, channelId)
            .setContentTitle("Multigravity")
            .setContentText(if (isAction) "有任务等待确认".loc else "有新的任务进展通知".loc)
            .setSmallIcon(R.drawable.ic_stat_antigravity)
            .build()

        val accentColor = when {
            isHighRiskApproval || isError -> 0xFFEF4444.toInt()
            isAction -> 0xFFF59E0B.toInt()
            else -> 0xFF4F46E5.toInt()
        }

        val notifCategory = when {
            isAction -> NotificationCompat.CATEGORY_ALARM
            isError -> NotificationCompat.CATEGORY_ERROR
            else -> NotificationCompat.CATEGORY_EVENT
        }

        val builder = NotificationCompat.Builder(applicationContext, channelId)
            .setContentTitle(title)
            .setContentText(LiveActivityNotificationManager.redactNotificationSecrets(body))
            .setSmallIcon(R.drawable.ic_stat_antigravity)
            .setColor(accentColor)
            .setContentIntent(pendingIntent)
            .setAutoCancel(true)
            .setVisibility(NotificationCompat.VISIBILITY_PRIVATE)
            .setPublicVersion(publicNotif)
            .setPriority(if (isAlertDelivery) NotificationCompat.PRIORITY_HIGH else NotificationCompat.PRIORITY_DEFAULT)
            .setCategory(notifCategory)

        if (!gatewayLabel.isNullOrBlank()) {
            builder.setSubText(gatewayLabel)
        }

        val dedupBucket = when {
            isAction -> "action"
            isError -> "error"
            lowerCat.contains("quota") -> "quota"
            else -> "complete"
        }
        if (!NotificationAlertDedup.shouldPost(
                cascadeId = cascadeId,
                gatewayId = gatewayId,
                bucket = dedupBucket,
                stepIndex = expectedStepIndex
            )
        ) {
            return
        }
        if (isAction || isError) {
            DiagnosticLogStore.record(
                "Push",
                "fcm cat=${lowerCat.ifBlank { "-" }} type=${interactionType.ifBlank { "-" }} cid=${cascadeId?.take(8) ?: "-"} step=${expectedStepIndex ?: -1} reviewOnly=$isReviewOnlyApproval"
            )
        }
        if (!cascadeId.isNullOrBlank()) {
            if (isQuickReplyQuestion) {
                // Single-question AskQuestion exposes an authenticated RemoteInput quick reply alongside "Review in App".
                val remoteInput = RemoteInput.Builder(NotificationActionReceiver.KEY_TEXT_REPLY)
                    .setLabel("输入回复内容...".loc)
                    .build()
                val replyIntent = NotificationActionReceiver.buildMutableReplyPendingIntent(
                    applicationContext,
                    cascadeId = cascadeId,
                    alertNotifId = notifId,
                    gatewayId = gatewayId,
                    expectedStepIndex = expectedStepIndex
                )
                val replyAction = NotificationCompat.Action.Builder(0, "回复".loc, replyIntent)
                    .addRemoteInput(remoteInput)
                    .setAuthenticationRequired(true)
                    .setAllowGeneratedReplies(false)
                    .build()
                builder.addAction(replyAction)
                builder.addAction(0, "打开核验".loc, pendingIntent)
            } else if (isReviewOnlyApproval) {
                // Interactive questions / workflow reviews / elicitations must open the app;
                // never attach background Allow/Reject actions to the notification banner.
                builder.addAction(0, "打开核验".loc, pendingIntent)
            } else if (isStandardApproval) {
                builder.addAction(
                    NotificationActionReceiver.buildAuthenticatedAction(
                        title = "允许".loc,
                        pendingIntent = NotificationActionReceiver.buildPendingIntent(
                            applicationContext,
                            NotificationActionReceiver.ACTION_APPROVE,
                            cascadeId,
                            alertNotifId = notifId,
                            gatewayId = gatewayId,
                            expectedStepIndex = expectedStepIndex
                        )
                    )
                )
                builder.addAction(
                    NotificationActionReceiver.buildAuthenticatedAction(
                        title = "拒绝".loc,
                        pendingIntent = NotificationActionReceiver.buildPendingIntent(
                            applicationContext,
                            NotificationActionReceiver.ACTION_REJECT,
                            cascadeId,
                            alertNotifId = notifId,
                            gatewayId = gatewayId,
                            expectedStepIndex = expectedStepIndex
                        )
                    )
                )
            } else if (isHighRiskApproval) {
                // High-risk approvals never expose a blind lock-screen Allow button; open App to review first.
                builder.addAction(0, "打开核验".loc, pendingIntent)
                builder.addAction(
                    NotificationActionReceiver.buildAuthenticatedAction(
                        title = "拒绝".loc,
                        pendingIntent = NotificationActionReceiver.buildPendingIntent(
                            applicationContext,
                            NotificationActionReceiver.ACTION_REJECT,
                            cascadeId,
                            alertNotifId = notifId,
                            gatewayId = gatewayId,
                            expectedStepIndex = expectedStepIndex
                        )
                    )
                )
            } else if (isAutoCompactSuggestion) {
                builder.addAction(
                    NotificationActionReceiver.buildAuthenticatedAction(
                        title = "立即压缩".loc,
                        pendingIntent = NotificationActionReceiver.buildPendingIntent(
                            applicationContext,
                            NotificationActionReceiver.ACTION_COMPACT_NOW,
                            cascadeId,
                            alertNotifId = notifId,
                            gatewayId = gatewayId
                        )
                    )
                )
            }
        }

        try {
            NotificationManagerCompat.from(applicationContext).notify(notifId, builder.build())
            if (!cascadeId.isNullOrBlank()) {
                NotificationAlertDedup.recordPostedNotifId(cascadeId, notifId)
            }
        } catch (e: SecurityException) {
            Log.w("FCM", "Cannot post notification: permission not granted: ${e.message}")
        }
    }

    override fun onDestroy() {
        scope.cancel()
        super.onDestroy()
    }

    internal fun isScopeActiveForTest(): Boolean = scope.isActive

    companion object {
        private val ALLOWED_PUSH_DEEPLINK_SCHEMES = setOf("antigravity", "multigravity")
        private val ALLOWED_PUSH_DEEPLINK_HOSTS = setOf("cascade", "session", "quota", "conversations", "home")

        /**
         * Returns true when a push notification represents a single-question AskQuestion
         * eligible for authenticated lock-screen RemoteInput quick reply.
         */
        internal fun isQuickReplyQuestionCategory(category: String?): Boolean {
            return category?.trim()?.equals("antigravity_action_question", ignoreCase = true) == true
        }

        internal fun isAutoCompactSuggestionCategory(category: String?): Boolean {
            return category?.trim()?.equals("antigravity_auto_compact", ignoreCase = true) == true
        }

        /**
         * Returns true when a push notification represents an interaction that must be reviewed
         * inside the app (e.g. ask_question / workflow_approval / elicitation) and must never
         * attach quick Allow/Reject notification action buttons.
         */
        internal fun isReviewOnlyNotificationCategory(
            category: String?,
            interactionType: String? = null
        ): Boolean {
            if (category?.trim()?.equals("antigravity_action_review", ignoreCase = true) == true) {
                return true
            }
            return NotificationActionReceiver.requiresInAppReview(interactionType)
        }

        /**
         * Restricts untrusted remote FCM `deeplink` / `url` values strictly to internal navigation
         * schemes/hosts, preventing push relays from triggering `content://`, `file://`, `http(s)://`,
         * or `agy://pair` flows via `MainActivity` `ACTION_VIEW`.
         */
        internal fun sanitizePushDeeplink(rawDeeplink: String?, category: String): String {
            val fallback = if (category.equals("quota_alert", ignoreCase = true)) {
                "antigravity://quota"
            } else {
                "antigravity://cascade/"
            }
            val clean = rawDeeplink?.trim().orEmpty()
            if (clean.isEmpty() || clean.any { it.isISOControl() }) return fallback
            val parsed = runCatching { java.net.URI(clean) }.getOrNull() ?: return fallback
            val scheme = parsed.scheme?.lowercase().orEmpty()
            val host = parsed.host?.lowercase().orEmpty()
            if (scheme !in ALLOWED_PUSH_DEEPLINK_SCHEMES || host !in ALLOWED_PUSH_DEEPLINK_HOSTS) {
                return fallback
            }
            return clean
        }

        fun alertNotificationIdForCascade(cascadeId: String, gatewayId: String? = null): Int {
            val gw = gatewayId?.trim().orEmpty()
            val key = if (gw.isNotEmpty()) "cascade_alert:$gw:${cascadeId.trim()}" else "cascade_alert:${cascadeId.trim()}"
            return (key.hashCode() and 0x7FFFFFFF)
        }

        fun extractGatewayId(data: Map<String, String>, deeplink: String): String? {
            data["gatewayId"]?.trim()?.takeIf { it.isNotBlank() }?.let { return it }
            data["gateway_id"]?.trim()?.takeIf { it.isNotBlank() }?.let { return it }
            val query = deeplink.substringAfter('?', "").substringBefore('#')
            if (query.isEmpty()) return null
            val targetKeys = setOf("gw", "gatewayid", "gateway_id")
            for (segment in query.split('&')) {
                if (segment.isEmpty()) continue
                val eq = segment.indexOf('=')
                if (eq <= 0) continue
                val key = segment.substring(0, eq).trim().lowercase()
                if (key !in targetKeys) continue
                val rawVal = runCatching {
                    java.net.URLDecoder.decode(segment.substring(eq + 1), "UTF-8")
                }.getOrDefault(segment.substring(eq + 1))
                val cleaned = rawVal.trim()
                if (cleaned.isNotEmpty()) return cleaned
            }
            return null
        }

        fun appendGatewayQueryParam(deeplink: String, gatewayId: String?): String {
            val gw = gatewayId?.trim()?.takeIf { it.isNotBlank() } ?: return deeplink
            val parsed = runCatching { Uri.parse(deeplink) }.getOrNull() ?: return deeplink
            if (!parsed.getQueryParameter("gw").isNullOrBlank()) return deeplink
            return parsed.buildUpon().appendQueryParameter("gw", gw).build().toString()
        }

        fun extractExpectedStepIndex(data: Map<String, String>, deeplink: String): Int? {
            for (key in listOf("expectedStepIndex", "stepIndex", "step_index", "step")) {
                val parsed = data[key]?.trim()?.toIntOrNull()
                if (parsed != null && parsed >= 0) {
                    return parsed
                }
            }
            val query = deeplink.substringAfter('?', "").substringBefore('#')
            if (query.isEmpty()) return null
            val targetKeys = setOf("step", "stepindex", "expectedstepindex", "step_index")
            for (segment in query.split('&')) {
                if (segment.isEmpty()) continue
                val eq = segment.indexOf('=')
                if (eq <= 0) continue
                val key = segment.substring(0, eq).trim().lowercase()
                if (key !in targetKeys) continue
                val rawVal = runCatching {
                    java.net.URLDecoder.decode(segment.substring(eq + 1), "UTF-8")
                }.getOrDefault(segment.substring(eq + 1))
                val parsed = rawVal.trim().toIntOrNull()
                if (parsed != null && parsed >= 0) {
                    return parsed
                }
            }
            return null
        }

        fun extractCascadeId(data: Map<String, String>, deeplink: String): String? {
            data["cascadeId"]?.trim()?.takeIf { CacheManager.isValidCascadeId(it) }?.let { return it }
            data["cascade_id"]?.trim()?.takeIf { CacheManager.isValidCascadeId(it) }?.let { return it }
            val parsed = runCatching { java.net.URI(deeplink.trim()) }.getOrNull() ?: return null
            if (!parsed.host.equals("cascade", ignoreCase = true)) return null
            val rawSeg = parsed.rawPath?.removePrefix("/")?.trim().orEmpty()
            if (rawSeg.isEmpty() || rawSeg.contains('/')) return null
            val decoded = runCatching { java.net.URLDecoder.decode(rawSeg, "UTF-8") }.getOrDefault(rawSeg).trim()
            return decoded.takeIf { it != "cascade" && CacheManager.isValidCascadeId(it) }
        }

        fun dismissAlertNotification(context: Context, cascadeId: String, gatewayId: String? = null) {
            val cid = cascadeId.trim()
            if (cid.isEmpty()) return
            val nm = NotificationManagerCompat.from(context.applicationContext)
            val ids = mutableSetOf(
                alertNotificationIdForCascade(cid, null),
                ("antigravity://cascade/$cid?action=review".hashCode() and 0x7FFFFFFF),
                ("antigravity://cascade/$cid".hashCode() and 0x7FFFFFFF)
            )
            if (!gatewayId.isNullOrBlank()) {
                ids.add(alertNotificationIdForCascade(cid, gatewayId))
            }
            ids.addAll(NotificationAlertDedup.consumePostedNotifIds(cid))
            ids.forEach { id ->
                try {
                    nm.cancel(id)
                } catch (_: Exception) {}
            }
        }

        internal fun isSilentLiveEndPush(action: String?, category: String?): Boolean {
            val a = action?.trim().orEmpty()
            val c = category?.trim().orEmpty()
            return a.equals("end_live_activity", ignoreCase = true) ||
                a.equals("live_activity_end", ignoreCase = true) ||
                c.equals("live_activity_end", ignoreCase = true)
        }

        internal fun isGenericSilentPush(rawSilent: String?): Boolean {
            val v = rawSilent?.trim().orEmpty()
            return v.equals("true", ignoreCase = true) || v == "1"
        }

        internal fun isTerminalLiveEndCategory(category: String?): Boolean {
            val lower = category?.trim()?.lowercase().orEmpty()
            if (lower.isEmpty()) return false
            if (lower == "antigravity_auto_compact" ||
                lower == "quota_alert" ||
                lower == "cockpit_alert" ||
                lower.contains("stall") ||
                lower.contains("cache_miss")
            ) {
                return false
            }
            return lower.contains("complete") ||
                lower.contains("done") ||
                lower.contains("finish") ||
                lower.contains("error") ||
                lower.contains("fail") ||
                lower.contains("cancel") ||
                lower.contains("proceed")
        }

        internal fun inferFinalStateFromCategory(category: String?): String {
            val lower = category?.trim()?.lowercase().orEmpty()
            return when {
                lower.contains("cancel") -> "CANCELLED"
                lower.contains("error") || lower.contains("fail") -> "FAILED"
                lower.contains("proceed") -> "PROCEED"
                else -> "COMPLETED"
            }
        }

        /**
         * Cancels any ongoing Live Update / Fluid Cloud notification for [cascadeId] even when
         * the process was killed and recreated by FCM (where [LiveActivityNotificationManager.sharedInstanceOrNull]
         * is null), while guarding against mismatched gateways and already-ended summary cards.
         */
        fun dismissLiveActivityForRemoteEnd(
            context: Context,
            cascadeId: String,
            gatewayId: String? = null,
            finalState: String? = null
        ): Boolean {
            val cid = cascadeId.trim()
            if (cid.isEmpty()) return false
            val liveMgr = LiveActivityNotificationManager.sharedInstanceOrNull()
            if (liveMgr != null) {
                return liveMgr.dismissActivityForRemoteEnd(cid, gatewayId, finalState)
            }
            return LiveActivityNotificationManager.cancelOngoingSystemLiveNotifications(
                context = context.applicationContext,
                cascadeId = cid,
                gatewayId = gatewayId
            )
        }
    }
}
