package com.antigravity.mobile.data.service

import android.app.Notification
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.util.Log
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import com.antigravity.mobile.MainActivity
import com.antigravity.mobile.R
import com.antigravity.mobile.data.model.ConversationItem
import com.antigravity.mobile.data.model.ConversationStatus
import com.antigravity.mobile.data.model.StreamUpdatePayload
import com.antigravity.mobile.data.model.blockingTasks
import com.antigravity.mobile.data.model.hasBlockingTasks
import com.antigravity.mobile.ui.util.ToolLocalization
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.serialization.encodeToString
import java.util.concurrent.ConcurrentHashMap

internal data class ForegroundNotificationBinding(
    val cascadeId: String,
    val notifId: Int,
    val notification: Notification
)

internal data class ActiveLiveNotificationSnapshot(
    val id: Int,
    val tag: String?,
    val channelId: String?,
    val flags: Int,
    val postTimeMs: Long,
    val extraCascadeId: String?,
    val extraGatewayId: String?,
    val extraLiveState: String?
)

class LiveActivityNotificationManager(
    context: Context,
    private val prefs: PreferencesManager? = null,
    @Volatile private var apiClient: ApiClient? = null
) {
    private val context: Context = context.applicationContext
    private val notificationManager = this.context.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
    private val handler = Handler(Looper.getMainLooper())
    private val scope = CoroutineScope(Dispatchers.IO + SupervisorJob())
    private val dismissRunnables = ConcurrentHashMap<Int, Runnable>()
    private val promotionCheckRunnables = ConcurrentHashMap<Int, Runnable>()

    // Track active cascade IDs that currently have a running notification
    private val activeStateLock = Any()
    private val activeCascadeIds = ConcurrentHashMap.newKeySet<String>()
    private val cascadeTitles = ConcurrentHashMap<String, String>()
    private val cascadeGatewayIds = ConcurrentHashMap<String, String>()
    private val activityStartedAtMs = ConcurrentHashMap<String, Long>()
    private val activityBaselineSteps = ConcurrentHashMap<String, Int>()
    private val activePendingStepIndices = ConcurrentHashMap<String, Int>()
    private val observedServerRunningIds = ConcurrentHashMap.newKeySet<String>()
    private val lastBuiltNotifications = ConcurrentHashMap<String, Notification>()
    private val recentlyEndedAtMs = ConcurrentHashMap<String, Long>()
    private val consecutivePollFailures = ConcurrentHashMap<String, Int>()
    private val lastPublishedSignatures = ConcurrentHashMap<String, ActivityNotificationSignature>()
    private val lastPublishedAtMs = ConcurrentHashMap<String, Long>()
    private val latestRenderStates = ConcurrentHashMap<String, ActivityRenderState>()

    private data class ActivityRenderState(
        val title: String,
        val status: String,
        val stepCount: Int,
        val latestAction: String,
        val runningTaskCount: Int,
        val hasPendingAction: Boolean,
        val isHighRiskAction: Boolean,
        val pendingStepIndex: Int?,
        val pendingActionKind: String? = null,
        val updatedAtMs: Long
    )

    private data class ActivityNotificationSignature(
        val title: String,
        val status: String,
        val stepCount: Int,
        val latestAction: String,
        val runningTaskCount: Int,
        val hasPendingAction: Boolean,
        val isHighRiskAction: Boolean,
        val pendingStepIndex: Int?,
        val pendingActionKind: String? = null,
        val isPromoted: Boolean = false,
        val privacyMode: String = PreferencesManager.SUMMARY_VISIBILITY_LOCK_SCREEN_HIDDEN,
        val showStopButton: Boolean = true,
        val showApprovalButtons: Boolean = true
    )

    @Volatile private var activeCascadeId: String? = null
    @Volatile private var promotedCascadeId: String? = null
    @Volatile private var isNotificationActive: Boolean = false
    private val actionNotifiedCascades = ConcurrentHashMap.newKeySet<String>()
    @Volatile private var isAppInForeground: Boolean = true
    private var fallbackWatcherJob: Job? = null

    /**
     * Optional callback invoked on Dispatchers.IO when the background status watcher
     * observes a tracked task reach a terminal state, so in-memory ViewModels can refresh.
     */
    @Volatile
    var onBackgroundTaskEnded: ((cascadeId: String, payload: StreamUpdatePayload) -> Unit)? = null

    init {
        val initialPrefs = prefs
        if (initialPrefs != null) {
            NotificationChannelManager.syncSoundChannels(this.context, initialPrefs)
        } else {
            NotificationChannelManager.createNotificationChannels(this.context)
        }
        synchronized(companionLock) {
            if (sharedInstance == null || apiClient != null) {
                sharedInstance = this
            }
        }
        cleanUpOrphanedActivitiesAsync()
    }

    fun setAppForeground(inForeground: Boolean) {
        isAppInForeground = inForeground
    }

    fun cleanUpOrphanedActivitiesAsync(
        keepingCascadeId: String? = null,
        runningCascadeIds: Set<String>? = null
    ) {
        val snapshotAtMs = System.currentTimeMillis()
        scope.launch {
            cleanUpOrphanedActivities(
                keepingCascadeId = keepingCascadeId,
                runningCascadeIds = runningCascadeIds,
                snapshotAtMs = snapshotAtMs
            )
        }
    }

    fun attachApiClient(client: ApiClient) {
        apiClient = client
    }

    private fun resolveApiClient(): ApiClient? {
        apiClient?.let { return it }
        ApiClient.defaultInstance?.let { shared ->
            apiClient = shared
            return shared
        }
        val p = prefs ?: PreferencesManager.shared(context)
        if (!p.isPaired()) return null
        val connMgr = GatewayProfileStore.sharedOrNull()?.runtimeConnectionManager() ?: ConnectionManager(context)
        return ApiClient(context, p, connMgr).also { apiClient = it }
    }

    fun hasActiveActivities(): Boolean = activeCascadeIds.isNotEmpty()

    private fun resolveNotificationId(cascadeId: String): Int {
        return LiveActivityNotificationManager.resolveNotificationId(cascadeId)
    }

    private fun resolveCurrentGatewayId(): String? {
        val activeProfId = com.antigravity.mobile.data.model.GatewayRuntimeState.activeProfileId
        val fromRuntime = activeProfId?.let {
            com.antigravity.mobile.data.model.GatewayRuntimeState.profile(it)?.gatewayId
        }?.trim()?.takeIf { it.isNotEmpty() }
        if (fromRuntime != null) return fromRuntime
        return GatewayProfileStore.sharedOrNull()?.activeProfile?.gatewayId
            ?.trim()?.takeIf { it.isNotEmpty() }
    }

    private fun resolveAlertNotificationId(cascadeId: String): Int {
        val hash = (cascadeId + "_alert").hashCode() and 0x7FFFFFFF
        return if (hash == 0) 2001 else hash
    }

    private fun hasSystemNotification(notifId: Int): Boolean {
        return try {
            notificationManager.activeNotifications.any { it.id == notifId }
        } catch (_: Exception) {
            false
        }
    }

    fun hasNotification(cascadeId: String): Boolean {
        val notifId = resolveNotificationId(cascadeId)
        if (activeCascadeIds.contains(cascadeId)) return true
        return hasSystemNotification(notifId)
    }

    private fun electPromotedCascadeIdLocked(): String? {
        if (!LiveUpdateSupport.isSupported() || activeCascadeIds.isEmpty()) {
            promotedCascadeId = null
            return null
        }
        val candidates = activeCascadeIds.map { cid ->
            val st = latestRenderStates[cid]
            LiveUpdateSupport.PromotableActivityCandidate(
                cascadeId = cid,
                hasPendingAction = st?.hasPendingAction == true,
                isHighRiskAction = st?.isHighRiskAction == true,
                updatedAtMs = st?.updatedAtMs ?: activityStartedAtMs[cid] ?: 0L
            )
        }
        val preferred = com.antigravity.mobile.ui.viewmodel.ChatViewModel.activeOpenCascadeId
            ?.takeIf { activeCascadeIds.contains(it) }
            ?: activeCascadeId?.takeIf { activeCascadeIds.contains(it) }
        val elected = LiveUpdateSupport.selectPromotedCascadeId(
            candidates = candidates,
            currentPromotedCascadeId = promotedCascadeId,
            preferredCascadeId = preferred
        )
        promotedCascadeId = elected
        return elected
    }

    private fun republishCachedActivity(
        cascadeId: String,
        state: ActivityRenderState,
        requestPromoted: Boolean
    ) {
        if (!activeCascadeIds.contains(cascadeId)) return
        val notifId = resolveNotificationId(cascadeId)
        dismissRunnables[notifId]?.let { handler.removeCallbacks(it) }
        dismissRunnables.remove(notifId)

        val effectivePromoted = requestPromoted && LiveUpdateSupport.isSupported()
        val notification = buildOngoingNotification(
            title = state.title,
            cascadeId = cascadeId,
            status = state.status,
            stepCount = state.stepCount,
            latestAction = state.latestAction,
            runningTaskCount = state.runningTaskCount,
            hasPendingAction = state.hasPendingAction,
            isHighRiskAction = state.isHighRiskAction,
            pendingStepIndex = state.pendingStepIndex,
            pendingActionKind = state.pendingActionKind,
            requestPromoted = effectivePromoted
        )
        lastBuiltNotifications[cascadeId] = notification
        val currentPrivacyMode = prefs?.liveActivitySummaryVisibility
            ?: PreferencesManager.SUMMARY_VISIBILITY_LOCK_SCREEN_HIDDEN
        val currentShowStop = prefs?.liveActivityShowStopButton ?: true
        val currentShowApproval = prefs?.liveActivityShowApprovalButtons ?: true
        lastPublishedSignatures[cascadeId] = ActivityNotificationSignature(
            title = state.title,
            status = state.status,
            stepCount = state.stepCount,
            latestAction = state.latestAction,
            runningTaskCount = state.runningTaskCount,
            hasPendingAction = state.hasPendingAction,
            isHighRiskAction = state.isHighRiskAction,
            pendingStepIndex = state.pendingStepIndex,
            pendingActionKind = state.pendingActionKind,
            isPromoted = effectivePromoted,
            privacyMode = currentPrivacyMode,
            showStopButton = currentShowStop,
            showApprovalButtons = currentShowApproval
        )
        lastPublishedAtMs[cascadeId] = System.currentTimeMillis()
        try {
            NotificationManagerCompat.from(context).notify(notifId, notification)
            if (effectivePromoted) {
                schedulePromotionInspection(notifId)
            } else {
                promotionCheckRunnables.remove(notifId)?.let { handler.removeCallbacks(it) }
            }
        } catch (_: SecurityException) {}
    }

    /**
     * Immediately republishes all active Live Activity notifications after local display
     * preferences (summary visibility or quick-action button toggles) change.
     */
    fun refreshActiveActivitiesForDisplayPreference() {
        val snapshot: List<Triple<String, ActivityRenderState, Boolean>>
        synchronized(activeStateLock) {
            if (activeCascadeIds.isEmpty()) return
            val promoted = promotedCascadeId
            snapshot = activeCascadeIds.mapNotNull { cid ->
                val state = latestRenderStates[cid] ?: return@mapNotNull null
                Triple(cid, state, promoted == cid)
            }
        }
        for ((cid, state, requestPromoted) in snapshot) {
            republishCachedActivity(cid, state, requestPromoted = requestPromoted)
        }
    }

    private fun schedulePromotionInspection(notifId: Int) {
        if (!LiveUpdateSupport.isSupported()) return
        promotionCheckRunnables.remove(notifId)?.let { handler.removeCallbacks(it) }
        val checkTask = Runnable {
            promotionCheckRunnables.remove(notifId)
            LiveUpdateSupport.inspectPostedPromotionFlag(context, notifId)
        }
        promotionCheckRunnables[notifId] = checkTask
        handler.postDelayed(checkTask, LiveUpdateSupport.PROMOTION_CHECK_DELAY_MS)
    }

    internal fun resolveForegroundBinding(preferredCascadeId: String? = null): ForegroundNotificationBinding? {
        val currentActive = activeCascadeId
        val targetCid = when {
            !preferredCascadeId.isNullOrBlank() && activeCascadeIds.contains(preferredCascadeId) -> preferredCascadeId
            currentActive != null && activeCascadeIds.contains(currentActive) -> currentActive
            else -> activeCascadeIds.firstOrNull()
        } ?: return null

        val notifId = resolveNotificationId(targetCid)
        val notif = lastBuiltNotifications[targetCid] ?: buildOngoingNotification(
            title = cascadeTitles[targetCid].orEmpty(),
            cascadeId = targetCid,
            status = "RUNNING",
            stepCount = 1,
            latestAction = "正在执行任务...".loc,
            runningTaskCount = 0,
            hasPendingAction = false,
            requestPromoted = LiveUpdateSupport.isSupported() && promotedCascadeId == targetCid
        ).also { lastBuiltNotifications[targetCid] = it }

        return ForegroundNotificationBinding(
            cascadeId = targetCid,
            notifId = notifId,
            notification = notif
        )
    }

    private fun getRunningCascadeIdsFromCache(): Set<String> {
        val jsonStr = prefs?.cachedConversationsJson ?: return emptySet()
        return try {
            val items = JsonConfig.instance.decodeFromString<List<ConversationItem>>(jsonStr)
            items.filter { it.isWorking || it.status.needsAction }.map { it.id }.toSet()
        } catch (_: Exception) {
            emptySet()
        }
    }

    private fun updateCachedConversationStatus(cascadeId: String, finalStatus: String) {
        val p = prefs ?: return
        scope.launch {
            try {
                val jsonStr = p.cachedConversationsJson ?: return@launch
                val items = JsonConfig.instance.decodeFromString<List<ConversationItem>>(jsonStr)
                val targetStatus = when (finalStatus) {
                    "FAILED" -> ConversationStatus.ERROR
                    "PROCEED" -> ConversationStatus.ACTION
                    else -> ConversationStatus.IDLE
                }
                var changed = false
                val updated = items.map { item ->
                    if (item.id == cascadeId && item.status != targetStatus) {
                        changed = true
                        item.copy(status = targetStatus)
                    } else {
                        item
                    }
                }
                if (changed) {
                    p.cachedConversationsJson = JsonConfig.instance.encodeToString(updated)
                }
            } catch (_: Exception) {}
        }
    }

    /**
     * Clean up any zombie/orphaned Live Activity notifications for cascades that are not actively running.
     * Matches iOS ActivityManager.cleanUpOrphanedActivities behavior.
     */
    fun cleanUpOrphanedActivities(
        keepingCascadeId: String? = null,
        runningCascadeIds: Set<String>? = null,
        snapshotAtMs: Long = System.currentTimeMillis()
    ) {
        val cachedRunningIds = if (runningCascadeIds == null) {
            getRunningCascadeIdsFromCache()
        } else {
            emptySet()
        }
        val allowedRunningIds: Set<String>
        val shouldStopService: Boolean
        var promoteHandoff: Pair<String, ActivityRenderState>? = null
        synchronized(activeStateLock) {
            val allowed = mutableSetOf<String>()
            if (runningCascadeIds != null) {
                allowed.addAll(runningCascadeIds)
                // Preserve tasks started concurrently after the caller's snapshot was captured.
                for (cid in activeCascadeIds) {
                    val startedAt = activityStartedAtMs[cid] ?: 0L
                    if (startedAt >= snapshotAtMs) {
                        allowed.add(cid)
                    }
                }
            } else {
                allowed.addAll(cachedRunningIds)
                // Keep currently tracked active tasks when running without an authoritative server list,
                // so newly started tasks whose status hasn't persisted to cache yet are never wiped out.
                allowed.addAll(activeCascadeIds)
            }
            if (keepingCascadeId != null) {
                allowed.add(keepingCascadeId)
            }
            allowedRunningIds = allowed

            // Clean up internal tracking set atomically under activeStateLock
            val toRemove = activeCascadeIds.filterNot { allowed.contains(it) }
            activeCascadeIds.removeAll(toRemove.toSet())
            toRemove.forEach { latestRenderStates.remove(it) }
            if (activeCascadeId != null && !allowed.contains(activeCascadeId)) {
                activeCascadeId = activeCascadeIds.firstOrNull()
                isNotificationActive = activeCascadeId != null
            }
            val prevPromoted = promotedCascadeId
            val newPromoted = electPromotedCascadeIdLocked()
            if (newPromoted != null && newPromoted != prevPromoted) {
                latestRenderStates[newPromoted]?.let { promoteHandoff = newPromoted to it }
            }
            shouldStopService = activeCascadeIds.isEmpty()
        }

        val allowedNotifIds = allowedRunningIds.map { resolveNotificationId(it) }.toSet()
        val trackedNotifIds = activeCascadeIds.map { resolveNotificationId(it) }.toSet()
        val nowMs = System.currentTimeMillis()

        if (shouldStopService) {
            stopFallbackWatcher()
            AgentTaskForegroundService.detachAndStop(context, removeNotification = false)
        }

        // Clean up actual system notifications in Android notification drawer (including zombie
        // ended cards and stale orphaned notifications that survived process death).
        try {
            val activeNotifs = notificationManager.activeNotifications
            for (sbn in activeNotifs) {
                val snapshot = snapshotFromStatusBarNotification(sbn)
                val isPendingDismissCard = dismissRunnables.containsKey(sbn.id)
                val isForegroundPinned = AgentTaskForegroundService.isForegroundFor(sbn.id)
                if (shouldSweepOrphanLiveNotification(
                        snapshot = snapshot,
                        allowedNotifIds = allowedNotifIds,
                        trackedNotifIds = trackedNotifIds,
                        isPendingDismissCard = isPendingDismissCard,
                        isForegroundPinned = isForegroundPinned,
                        nowMs = nowMs
                    )
                ) {
                    dismissRunnables[sbn.id]?.let { handler.removeCallbacks(it) }
                    dismissRunnables.remove(sbn.id)
                    promotionCheckRunnables.remove(sbn.id)?.let { handler.removeCallbacks(it) }
                    notificationManager.cancel(sbn.tag, sbn.id)
                }
            }
        } catch (_: Exception) {}

        promoteHandoff?.let { (cid, state) ->
            republishCachedActivity(cid, state, requestPromoted = true)
        }
    }

    /**
     * Synchronize live activity notifications with the latest authoritative list of conversations.
     * Transitions finished tasks cleanly via [endActivity] instead of silently cancelling them.
     */
    fun syncWithConversations(conversations: List<ConversationItem>) {
        val convById = conversations.associateBy { it.id }
        val nowMs = System.currentTimeMillis()

        for (cid in activeCascadeIds.toList()) {
            val item = convById[cid] ?: continue
            if (item.title.isNotBlank()) {
                cascadeTitles[cid] = item.title
            }
            if (item.isArchived) {
                endActivity(cascadeId = cid, finalStatus = "COMPLETED", title = item.displayTitle)
                continue
            }
            if (item.status.isRunning) {
                observedServerRunningIds.add(cid)
            } else if (!item.status.needsAction) {
                val startedAt = activityStartedAtMs[cid] ?: 0L
                val baselineSteps = activityBaselineSteps[cid] ?: -1
                val shouldFinish = LiveActivityStatusHelper.shouldFinishTrackedActivity(
                    statusRunning = false,
                    isError = item.status.isError,
                    canProceed = false,
                    hasObservedServerRunning = observedServerRunningIds.contains(cid),
                    baselineStepCount = baselineSteps,
                    currentStepCount = item.stepCount,
                    elapsedSinceStartMs = if (startedAt > 0L) (nowMs - startedAt) else Long.MAX_VALUE
                )
                if (shouldFinish) {
                    val finalStatus = if (item.status.isError) "FAILED" else "COMPLETED"
                    endActivity(cascadeId = cid, finalStatus = finalStatus, title = item.displayTitle)
                }
            }
        }

        val runningIds = conversations
            .filter { !it.isArchived && (it.status.isRunning || it.status.needsAction) }
            .map { it.id }
            .toMutableSet()
        // Keep still-grace-protected active tasks from being silently cancelled before server catches up.
        runningIds.addAll(activeCascadeIds)
        cleanUpOrphanedActivitiesAsync(runningCascadeIds = runningIds)
    }

    private fun buildOngoingNotification(
        title: String,
        cascadeId: String,
        status: String,
        stepCount: Int,
        latestAction: String,
        runningTaskCount: Int,
        hasPendingAction: Boolean,
        isHighRiskAction: Boolean = false,
        pendingStepIndex: Int? = null,
        pendingActionKind: String? = null,
        requestPromoted: Boolean = false
    ): Notification {
        val notifId = resolveNotificationId(cascadeId)
        val intent = Intent(context, MainActivity::class.java).apply {
            action = Intent.ACTION_VIEW
            data = Uri.parse("antigravity://cascade/$cascadeId")
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }

        val pendingIntent = PendingIntent.getActivity(
            context,
            notifId,
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )

        val resolvedTitle = title.ifBlank { cascadeTitles[cascadeId].orEmpty().ifBlank { "Agent 任务执行中".loc } }
        val actionText = when {
            latestAction.isNotBlank() -> latestAction.loc
            runningTaskCount > 0 -> "正在执行后台任务 ($runningTaskCount)...".loc
            stepCount > 0 -> "正在执行第 $stepCount 步...".loc
            else -> "正在执行...".loc
        }

        val isQuestionAction = pendingActionKind.equals("ask_question", ignoreCase = true)
        val isReviewOnlyAction = NotificationActionReceiver.requiresInAppReview(pendingActionKind)
        val redactedActionText = redactNotificationSecrets(actionText)
        val subText = when {
            hasPendingAction && isHighRiskAction -> "🚨 高危操作审批".loc
            hasPendingAction && isQuestionAction -> "询问用户".loc
            hasPendingAction -> "需要用户审批".loc
            else -> "Antigravity Agent"
        }

        val privacyMode = prefs?.liveActivitySummaryVisibility
            ?: PreferencesManager.SUMMARY_VISIBILITY_LOCK_SCREEN_HIDDEN
        val hideAllSummary = privacyMode == PreferencesManager.SUMMARY_VISIBILITY_NEVER
        val notifVisibility = if (privacyMode == PreferencesManager.SUMMARY_VISIBILITY_ALWAYS) {
            NotificationCompat.VISIBILITY_PUBLIC
        } else {
            NotificationCompat.VISIBILITY_PRIVATE
        }

        val liveChannelId = NotificationChannelManager.liveActivityChannelId()
        val accentColor = if (hasPendingAction && isHighRiskAction) 0xFFEF4444.toInt() else 0xFF4F46E5.toInt()

        val publicOngoing = NotificationCompat.Builder(context, liveChannelId)
            .setContentTitle("Multigravity")
            .setContentText(if (hasPendingAction) "需要用户审批".loc else "Agent 任务执行中".loc)
            .setSmallIcon(R.drawable.ic_stat_antigravity)
            .build()

        val displayTitle = if (hideAllSummary) "Multigravity" else resolvedTitle
        val displayBody = if (hideAllSummary) {
            if (hasPendingAction) "需要用户审批".loc else "Agent 任务执行中".loc
        } else {
            redactedActionText
        }

        val showStopButton = prefs?.liveActivityShowStopButton ?: true
        val showApprovalButtons = prefs?.liveActivityShowApprovalButtons ?: true
        val effectiveGatewayId = cascadeGatewayIds[cascadeId] ?: resolveCurrentGatewayId()

        if (requestPromoted && Build.VERSION.SDK_INT >= LiveUpdateSupport.MIN_LIVE_UPDATE_SDK) {
            return LiveUpdateSupport.buildPromotedOngoingNotification(
                context = context,
                channelId = liveChannelId,
                displayTitle = displayTitle,
                displayBody = displayBody,
                subText = subText,
                accentColor = accentColor,
                contentIntent = pendingIntent,
                visibility = notifVisibility,
                publicVersion = publicOngoing,
                status = status,
                stepCount = stepCount,
                runningTaskCount = runningTaskCount,
                hasPendingAction = hasPendingAction,
                isHighRiskAction = isHighRiskAction,
                cascadeId = cascadeId,
                pendingStepIndex = pendingStepIndex,
                pendingActionKind = pendingActionKind,
                showStopButton = showStopButton,
                showApprovalButtons = showApprovalButtons,
                gatewayId = effectiveGatewayId
            )
        }

        val builder = NotificationCompat.Builder(context, liveChannelId)
            .setContentTitle(displayTitle)
            .setContentText(displayBody)
            .setSubText(subText)
            .setSmallIcon(R.drawable.ic_stat_antigravity)
            .setColor(accentColor)
            .setContentIntent(pendingIntent)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setVisibility(notifVisibility)
            .apply {
                if (notifVisibility == NotificationCompat.VISIBILITY_PRIVATE) {
                    setPublicVersion(publicOngoing)
                }
            }
            .setProgress(0, 0, true)
            .setCategory(NotificationCompat.CATEGORY_PROGRESS)
            .setPriority(NotificationCompat.PRIORITY_LOW)
            .addExtras(buildLiveMetadataExtras(cascadeId, effectiveGatewayId, LIVE_STATE_ONGOING))

        if (hasPendingAction) {
            if (isReviewOnlyAction && !isHighRiskAction) {
                builder.addAction(0, "打开核验".loc, pendingIntent)
            } else if (showApprovalButtons) {
                if (isHighRiskAction) {
                    builder.addAction(0, "打开核验".loc, pendingIntent)
                } else {
                    builder.addAction(
                        NotificationActionReceiver.buildAuthenticatedAction(
                            title = "允许".loc,
                            pendingIntent = NotificationActionReceiver.buildPendingIntent(
                                context,
                                NotificationActionReceiver.ACTION_APPROVE,
                                cascadeId,
                                expectedStepIndex = pendingStepIndex
                            )
                        )
                    )
                }
                builder.addAction(
                    NotificationActionReceiver.buildAuthenticatedAction(
                        title = "拒绝".loc,
                        pendingIntent = NotificationActionReceiver.buildPendingIntent(
                            context,
                            NotificationActionReceiver.ACTION_REJECT,
                            cascadeId,
                            expectedStepIndex = pendingStepIndex
                        )
                    )
                )
            }
        } else if (LiveActivityStatusHelper.isStatusRunning(status)) {
            if (showStopButton) {
                builder.addAction(
                    NotificationActionReceiver.buildAuthenticatedAction(
                        title = "停止".loc,
                        pendingIntent = NotificationActionReceiver.buildPendingIntent(
                            context,
                            NotificationActionReceiver.ACTION_STOP,
                            cascadeId
                        )
                    )
                )
            }
        }

        return builder.build()
    }

    fun startOrUpdateActivity(
        title: String,
        cascadeId: String,
        status: String = "RUNNING",
        stepCount: Int = 1,
        latestAction: String = "正在执行任务...".loc,
        runningTaskCount: Int = 0,
        hasPendingAction: Boolean = false,
        isOptimisticStart: Boolean = false,
        baselineStepCount: Int = -1,
        isHighRiskAction: Boolean = false,
        pendingStepIndex: Int? = null,
        pendingActionKind: String? = null
    ) {
        if (cascadeId.isBlank() || cascadeId.startsWith("local_draft_") || cascadeId.startsWith("draft_")) {
            return
        }
        val effectivePendingActionKind = if (hasPendingAction) {
            pendingActionKind?.trim()?.lowercase()?.takeIf { it.isNotEmpty() }
        } else {
            null
        }
        val effectiveHighRiskAction = isHighRiskAction && effectivePendingActionKind != "ask_question"
        if (prefs?.enableLiveActivities == false) {
            if (activeCascadeIds.isNotEmpty() || isNotificationActive) {
                cancelActivity()
            }
            val cleanedTitle = title.trim().takeIf {
                it.isNotBlank() && it != "未命名会话" && it != "未命名会话".loc && it != "会话详情" && it != "会话详情".loc
            }
            val resolvedTitle = cleanedTitle ?: cascadeTitles[cascadeId].orEmpty().ifBlank { "Agent 任务执行中".loc }
            val effectivePendingStepIndex = if (hasPendingAction && pendingStepIndex != null && pendingStepIndex >= 0) {
                pendingStepIndex
            } else {
                null
            }
            maybePostOrDismissApprovalAlert(
                cascadeId = cascadeId,
                resolvedTitle = resolvedTitle,
                latestAction = latestAction,
                runningTaskCount = runningTaskCount,
                stepCount = stepCount,
                hasPendingAction = hasPendingAction,
                isHighRiskAction = effectiveHighRiskAction,
                effectivePendingStepIndex = effectivePendingStepIndex,
                pendingActionKind = effectivePendingActionKind
            )
            return
        }

        recentlyEndedAtMs.remove(cascadeId)
        consecutivePollFailures.remove(cascadeId)
        resolveCurrentGatewayId()?.let { cascadeGatewayIds[cascadeId] = it }

        val cleanedTitle = title.trim().takeIf {
            it.isNotBlank() && it != "未命名会话" && it != "未命名会话".loc && it != "会话详情" && it != "会话详情".loc
        }
        if (cleanedTitle != null) {
            cascadeTitles[cascadeId] = cleanedTitle
        }
        if (!isOptimisticStart && LiveActivityStatusHelper.isStatusRunning(status)) {
            observedServerRunningIds.add(cascadeId)
        }

        val effectivePendingStepIndex = if (hasPendingAction) {
            when {
                pendingStepIndex != null && pendingStepIndex >= 0 -> {
                    activePendingStepIndices[cascadeId] = pendingStepIndex
                    pendingStepIndex
                }
                pendingStepIndex != null -> {
                    activePendingStepIndices.remove(cascadeId)
                    null
                }
                else -> activePendingStepIndices[cascadeId]
            }
        } else {
            activePendingStepIndices.remove(cascadeId)
            null
        }

        val resolvedNotifTitle = cleanedTitle ?: cascadeTitles[cascadeId].orEmpty()
        val nowMs = System.currentTimeMillis()
        val renderState = ActivityRenderState(
            title = resolvedNotifTitle,
            status = status,
            stepCount = stepCount,
            latestAction = latestAction,
            runningTaskCount = runningTaskCount,
            hasPendingAction = hasPendingAction,
            isHighRiskAction = effectiveHighRiskAction,
            pendingStepIndex = effectivePendingStepIndex,
            pendingActionKind = effectivePendingActionKind,
            updatedAtMs = nowMs
        )

        val wasAlreadyTracked: Boolean
        val isPromoted: Boolean
        var demoteHandoff: Pair<String, ActivityRenderState>? = null
        var promoteHandoff: Pair<String, ActivityRenderState>? = null
        synchronized(activeStateLock) {
            wasAlreadyTracked = activeCascadeIds.contains(cascadeId)
            activeCascadeId = cascadeId
            isNotificationActive = true
            activeCascadeIds.add(cascadeId)
            latestRenderStates[cascadeId] = renderState
            if (!wasAlreadyTracked) {
                activityStartedAtMs[cascadeId] = nowMs
                if (baselineStepCount >= 0) {
                    activityBaselineSteps[cascadeId] = baselineStepCount
                }
            } else {
                activityStartedAtMs.putIfAbsent(cascadeId, nowMs)
                if (baselineStepCount >= 0) {
                    activityBaselineSteps.putIfAbsent(cascadeId, baselineStepCount)
                }
            }
            val prevPromoted = promotedCascadeId
            val newPromoted = electPromotedCascadeIdLocked()
            isPromoted = LiveUpdateSupport.isSupported() && newPromoted == cascadeId
            if (prevPromoted != null && prevPromoted != newPromoted && prevPromoted != cascadeId && activeCascadeIds.contains(prevPromoted)) {
                latestRenderStates[prevPromoted]?.let { demoteHandoff = prevPromoted to it }
            }
            if (newPromoted != null && newPromoted != prevPromoted && newPromoted != cascadeId && activeCascadeIds.contains(newPromoted)) {
                latestRenderStates[newPromoted]?.let { promoteHandoff = newPromoted to it }
            }
        }

        // Demote the previous island owner BEFORE promoting the new one so Android never sees
        // two simultaneous promoted ongoing notifications from this app.
        demoteHandoff?.let { (oldCid, oldState) ->
            republishCachedActivity(oldCid, oldState, requestPromoted = false)
        }

        val currentPrivacyMode = prefs?.liveActivitySummaryVisibility
            ?: PreferencesManager.SUMMARY_VISIBILITY_LOCK_SCREEN_HIDDEN
        val currentShowStop = prefs?.liveActivityShowStopButton ?: true
        val currentShowApproval = prefs?.liveActivityShowApprovalButtons ?: true
        val signature = ActivityNotificationSignature(
            title = resolvedNotifTitle,
            status = status,
            stepCount = stepCount,
            latestAction = latestAction,
            runningTaskCount = runningTaskCount,
            hasPendingAction = hasPendingAction,
            isHighRiskAction = effectiveHighRiskAction,
            pendingStepIndex = effectivePendingStepIndex,
            pendingActionKind = effectivePendingActionKind,
            isPromoted = isPromoted,
            privacyMode = currentPrivacyMode,
            showStopButton = currentShowStop,
            showApprovalButtons = currentShowApproval
        )
        val prevSignature = lastPublishedSignatures[cascadeId]
        val prevPublishedAt = lastPublishedAtMs[cascadeId] ?: 0L
        val isFirstStart = !wasAlreadyTracked || prevSignature == null
        val isApprovalTransition = prevSignature != null && (
            prevSignature.hasPendingAction != hasPendingAction ||
                prevSignature.pendingStepIndex != effectivePendingStepIndex ||
                prevSignature.isHighRiskAction != effectiveHighRiskAction ||
                prevSignature.pendingActionKind != effectivePendingActionKind
            )
        val isStatusTransition = prevSignature != null && prevSignature.status != status
        val isPromotionTransition = prevSignature != null && prevSignature.isPromoted != isPromoted
        val isPreferenceTransition = prevSignature != null && (
            prevSignature.privacyMode != currentPrivacyMode ||
                prevSignature.showStopButton != currentShowStop ||
                prevSignature.showApprovalButtons != currentShowApproval
            )
        val isDuplicate = !isFirstStart && prevSignature == signature
        val isThrottled = !isFirstStart &&
            !isApprovalTransition &&
            !isStatusTransition &&
            !isPromotionTransition &&
            !isPreferenceTransition &&
            (nowMs - prevPublishedAt) < NOTIFICATION_UPDATE_MIN_INTERVAL_MS

        if (isDuplicate || isThrottled) {
            if (!AgentTaskForegroundService.isRunning && fallbackWatcherJob?.isActive != true) {
                val cachedNotif = lastBuiltNotifications[cascadeId]
                if (cachedNotif != null) {
                    val fgsStarted = AgentTaskForegroundService.startOrEnsure(
                        context = context,
                        cascadeId = cascadeId,
                        notifId = resolveNotificationId(cascadeId),
                        notification = cachedNotif
                    )
                    if (fgsStarted) {
                        stopFallbackWatcher()
                    } else {
                        ensureFallbackWatcherRunning()
                    }
                } else {
                    ensureFallbackWatcherRunning()
                }
            }
            return
        }

        val notifId = resolveNotificationId(cascadeId)
        dismissRunnables[notifId]?.let { handler.removeCallbacks(it) }
        dismissRunnables.remove(notifId)

        val notification = buildOngoingNotification(
            title = resolvedNotifTitle,
            cascadeId = cascadeId,
            status = status,
            stepCount = stepCount,
            latestAction = latestAction,
            runningTaskCount = runningTaskCount,
            hasPendingAction = hasPendingAction,
            isHighRiskAction = effectiveHighRiskAction,
            pendingStepIndex = effectivePendingStepIndex,
            pendingActionKind = effectivePendingActionKind,
            requestPromoted = isPromoted
        )
        lastBuiltNotifications[cascadeId] = notification
        lastPublishedSignatures[cascadeId] = signature
        lastPublishedAtMs[cascadeId] = nowMs

        // 1. Update persistent Live Activity progress notification
        try {
            NotificationManagerCompat.from(context).notify(notifId, notification)
            if (isPromoted) {
                schedulePromotionInspection(notifId)
            } else {
                promotionCheckRunnables.remove(notifId)?.let { handler.removeCallbacks(it) }
            }
        } catch (_: SecurityException) {
            // Handled on Android 13+ when permission not yet granted
        }

        // If this cascade stepped down from a higher urgency tier (e.g. approval resolved) and
        // another waiting cascade won the single island slot, promote it now that this one is demoted.
        promoteHandoff?.let { (nextCid, nextState) ->
            republishCachedActivity(nextCid, nextState, requestPromoted = true)
        }

        // 2. Keep active status sync alive in the background via our dataSync Foreground Service
        val fgsStarted = AgentTaskForegroundService.startOrEnsure(
            context = context,
            cascadeId = cascadeId,
            notifId = notifId,
            notification = notification
        )
        if (fgsStarted) {
            stopFallbackWatcher()
        } else {
            ensureFallbackWatcherRunning()
        }

        // 3. If user interaction / approval is required, post a high-priority heads-up alert with sound & vibration
        val resolvedTitle = cleanedTitle ?: cascadeTitles[cascadeId].orEmpty().ifBlank { "Agent 任务执行中".loc }
        maybePostOrDismissApprovalAlert(
            cascadeId = cascadeId,
            resolvedTitle = resolvedTitle,
            latestAction = latestAction,
            runningTaskCount = runningTaskCount,
            stepCount = stepCount,
            hasPendingAction = hasPendingAction,
            isHighRiskAction = effectiveHighRiskAction,
            effectivePendingStepIndex = effectivePendingStepIndex,
            pendingActionKind = effectivePendingActionKind
        )
    }

    private fun maybePostOrDismissApprovalAlert(
        cascadeId: String,
        resolvedTitle: String,
        latestAction: String,
        runningTaskCount: Int,
        stepCount: Int,
        hasPendingAction: Boolean,
        isHighRiskAction: Boolean,
        effectivePendingStepIndex: Int?,
        pendingActionKind: String? = null
    ) {
        val actionText = when {
            latestAction.isNotBlank() -> latestAction.loc
            runningTaskCount > 0 -> "正在执行后台任务 ($runningTaskCount)...".loc
            stepCount > 0 -> "正在执行第 $stepCount 步...".loc
            else -> "正在执行...".loc
        }
        val pushEnabled = (prefs ?: PreferencesManager.shared(context.applicationContext)).enablePushNotifications
        if (hasPendingAction && !actionNotifiedCascades.contains(cascadeId)) {
            if (!pushEnabled) return
            if (!actionNotifiedCascades.add(cascadeId)) return
            val reviewLink = if (effectivePendingStepIndex != null) {
                "antigravity://cascade/$cascadeId?action=review&step=$effectivePendingStepIndex"
            } else {
                "antigravity://cascade/$cascadeId?action=review"
            }
            val requiresReview = NotificationActionReceiver.requiresInAppReview(pendingActionKind)
            val isQuestion = pendingActionKind.equals("ask_question", ignoreCase = true)
            val alertTitle = when {
                isHighRiskAction -> "🚨 高危操作审批".loc
                isQuestion -> "❓ Antigravity 提问".loc
                else -> "⚠️ Antigravity 需要审批".loc
            }
            notifyAlert(
                title = alertTitle,
                body = "【%1\$s】%2\$s".loc(resolvedTitle, actionText),
                deeplink = reviewLink,
                isAction = true,
                cascadeId = cascadeId,
                isHighRisk = isHighRiskAction,
                requiresInAppReview = requiresReview,
                soundCategory = AlertSoundCategory.ACTION,
                expectedStepIndex = effectivePendingStepIndex
            )
        } else if (!hasPendingAction && actionNotifiedCascades.remove(cascadeId)) {
            dismissAlert(cascadeId)
        }
    }

    private fun pruneExpiredRecentlyEndedLocked(nowMs: Long) {
        pruneExpiredEndedTimestamps(recentlyEndedAtMs, nowMs, ENDED_DEDUP_RETENTION_MS)
    }

    fun dismissAlert(cascadeId: String) {
        if (cascadeId.isBlank()) return
        AntigravityMessagingService.dismissAlertNotification(context, cascadeId)
    }

    fun endActivity(
        cascadeId: String? = null,
        finalStatus: String = "COMPLETED",
        title: String? = null
    ) {
        val targetCascadeId = cascadeId ?: activeCascadeId ?: return
        val notifId = resolveNotificationId(targetCascadeId)

        val hadSystemNotif = hasSystemNotification(notifId)
        val nowMs = System.currentTimeMillis()
        val wasTracked: Boolean
        val shouldStopService: Boolean
        val shouldAbortDuplicate: Boolean
        var promoteHandoff: Pair<String, ActivityRenderState>? = null
        synchronized(activeStateLock) {
            wasTracked = activeCascadeIds.remove(targetCascadeId)
            latestRenderStates.remove(targetCascadeId)
            val lastEnded = recentlyEndedAtMs[targetCascadeId] ?: 0L
            if (!wasTracked && !hadSystemNotif && (nowMs - lastEnded) < 5_000L) {
                shouldAbortDuplicate = true
                shouldStopService = false
            } else {
                shouldAbortDuplicate = false
                recentlyEndedAtMs[targetCascadeId] = nowMs
                pruneExpiredRecentlyEndedLocked(nowMs)
                if (activeCascadeId == targetCascadeId) {
                    activeCascadeId = activeCascadeIds.firstOrNull()
                    isNotificationActive = activeCascadeId != null
                }
                val prevPromoted = promotedCascadeId
                val newPromoted = electPromotedCascadeIdLocked()
                if (newPromoted != null && newPromoted != prevPromoted) {
                    latestRenderStates[newPromoted]?.let { promoteHandoff = newPromoted to it }
                }
                shouldStopService = activeCascadeIds.isEmpty()
            }
        }
        if (shouldAbortDuplicate) return

        observedServerRunningIds.remove(targetCascadeId)
        activityStartedAtMs.remove(targetCascadeId)
        activityBaselineSteps.remove(targetCascadeId)
        activePendingStepIndices.remove(targetCascadeId)
        lastBuiltNotifications.remove(targetCascadeId)
        lastPublishedSignatures.remove(targetCascadeId)
        lastPublishedAtMs.remove(targetCascadeId)
        consecutivePollFailures.remove(targetCascadeId)
        val cachedTitle = cascadeTitles.remove(targetCascadeId).orEmpty()
        val recordedGatewayId = cascadeGatewayIds.remove(targetCascadeId) ?: resolveCurrentGatewayId()
        val resolvedTitle = title?.trim()?.takeIf {
            it.isNotBlank() && it != "未命名会话" && it != "未命名会话".loc && it != "会话详情" && it != "会话详情".loc
        }
            ?: cachedTitle

        // Release foreground service binding BEFORE posting the non-ongoing finished notification;
        // otherwise Android keeps FLAG_FOREGROUND_SERVICE / FLAG_ONGOING_EVENT locked on notifId.
        if (shouldStopService) {
            stopFallbackWatcher()
            AgentTaskForegroundService.detachAndStop(context, removeNotification = false)
        } else if (AgentTaskForegroundService.isForegroundFor(notifId)) {
            val nextBinding = resolveForegroundBinding()
            if (nextBinding != null) {
                AgentTaskForegroundService.rebindForeground(
                    cascadeId = nextBinding.cascadeId,
                    notifId = nextBinding.notifId,
                    notification = nextBinding.notification
                )
            } else {
                AgentTaskForegroundService.detachAndStop(context, removeNotification = false)
            }
        }

        updateCachedConversationStatus(targetCascadeId, finalStatus)

        val showLiveEndCard = (prefs?.enableLiveActivities != false) || wasTracked || hadSystemNotif
        promotionCheckRunnables.remove(notifId)?.let { handler.removeCallbacks(it) }

        if (showLiveEndCard) {
            val summary = LiveActivityStatusHelper.formatEndedSummary(finalStatus)
            val contentTitle = if (resolvedTitle.isNotBlank()) resolvedTitle else "任务已结束".loc
            val intent = Intent(context, MainActivity::class.java).apply {
                action = Intent.ACTION_VIEW
                data = Uri.parse("antigravity://cascade/$targetCascadeId")
                flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP
            }
            val pendingIntent = PendingIntent.getActivity(
                context,
                notifId,
                intent,
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
            )

            val accentColor = when (finalStatus) {
                "COMPLETED" -> 0xFF10B981.toInt()
                "PROCEED" -> 0xFFF59E0B.toInt()
                "FAILED" -> 0xFFEF4444.toInt()
                else -> 0xFF6B7280.toInt()
            }

            val liveChannelId = NotificationChannelManager.liveActivityChannelId()
            val privacyMode = prefs?.liveActivitySummaryVisibility
                ?: PreferencesManager.SUMMARY_VISIBILITY_LOCK_SCREEN_HIDDEN
            val hideAllSummary = privacyMode == PreferencesManager.SUMMARY_VISIBILITY_NEVER
            val endVisibility = if (privacyMode == PreferencesManager.SUMMARY_VISIBILITY_ALWAYS) {
                NotificationCompat.VISIBILITY_PUBLIC
            } else {
                NotificationCompat.VISIBILITY_PRIVATE
            }
            val publicEnded = NotificationCompat.Builder(context, liveChannelId)
                .setContentTitle("Multigravity")
                .setContentText("任务已结束".loc)
                .setSmallIcon(R.drawable.ic_stat_antigravity)
                .build()

            val builder = applyEndedSummaryTimeout(
                NotificationCompat.Builder(context, liveChannelId)
                    .setContentTitle(if (hideAllSummary) "Multigravity" else contentTitle)
                    .setContentText(if (hideAllSummary) "任务已结束".loc else redactNotificationSecrets(summary))
                    .setSubText("Antigravity Agent")
                    .setSmallIcon(R.drawable.ic_stat_antigravity)
                    .setColor(accentColor)
                    .setContentIntent(pendingIntent)
                    .setOngoing(false)
                    .setAutoCancel(true)
                    .setVisibility(endVisibility)
                    .apply {
                        if (endVisibility == NotificationCompat.VISIBILITY_PRIVATE) {
                            setPublicVersion(publicEnded)
                        }
                    }
                    .setProgress(0, 0, false)
                    .setOnlyAlertOnce(true)
                    .setPriority(NotificationCompat.PRIORITY_LOW)
                    .addExtras(buildLiveMetadataExtras(targetCascadeId, recordedGatewayId, LIVE_STATE_ENDED))
            )

            try {
                NotificationManagerCompat.from(context).notify(notifId, builder.build())
            } catch (_: SecurityException) {}
        }

        // Hand off the single status-bar island slot to the next active task once the finished
        // notification has dropped its ongoing/promoted status.
        promoteHandoff?.let { (nextCid, nextState) ->
            republishCachedActivity(nextCid, nextState, requestPromoted = true)
        }

        // Post a persistent completion / approval / failure alert to the active category channel so the user is informed
        if (prefs?.enablePushNotifications != false) {
            LiveActivityStatusHelper.formatCompletionAlert(finalStatus, resolvedTitle)?.let { (alertTitle, alertBody) ->
                val soundCategory = when (finalStatus.uppercase()) {
                    "PROCEED" -> AlertSoundCategory.ACTION
                    "FAILED", "ERROR" -> AlertSoundCategory.ERROR
                    else -> AlertSoundCategory.COMPLETE
                }
                notifyAlert(
                    title = alertTitle,
                    body = alertBody,
                    deeplink = "antigravity://cascade/$targetCascadeId",
                    isAction = finalStatus == "PROCEED",
                    cascadeId = targetCascadeId,
                    soundCategory = soundCategory
                )
            }
        }

        actionNotifiedCascades.remove(targetCascadeId)
        if (activeCascadeId == null) {
            actionNotifiedCascades.clear()
        }

        if (showLiveEndCard) {
            // Backup in-process dismissal alongside OS-level setTimeoutAfter(ENDED_NOTIFICATION_TIMEOUT_MS).
            dismissRunnables[notifId]?.let { handler.removeCallbacks(it) }
            val run = Runnable {
                try {
                    notificationManager.cancel(notifId)
                } catch (_: Exception) {}
                dismissRunnables.remove(notifId)
            }
            dismissRunnables[notifId] = run
            handler.postDelayed(run, ENDED_NOTIFICATION_TIMEOUT_MS)
        }
    }

    /**
     * Polls every currently active tracked cascade once via HTTP and synchronizes its notification
     * state (updating progress/approval or transitioning to completed/failed).
     *
     * Suppresses redundant HTTP polling for the actively open foreground cascade when its live
     * foreground WebSocket stream has received a frame within [FOREGROUND_WS_FRESHNESS_MS].
     */
    suspend fun pollActiveActivitiesOnce(forcePollActiveOpen: Boolean = false) {
        val ids = activeCascadeIds.toList()
        if (ids.isEmpty()) {
            stopFallbackWatcher()
            AgentTaskForegroundService.detachAndStop(context, removeNotification = false)
            return
        }

        val activeOpenId = com.antigravity.mobile.ui.viewmodel.ChatViewModel.activeOpenCascadeId
        val idsToPoll = if (forcePollActiveOpen) {
            ids
        } else {
            ids.filterNot { cid ->
                cid == activeOpenId &&
                    StreamWebSocketClient.hasLiveForegroundStream(cid, FOREGROUND_WS_FRESHNESS_MS)
            }
        }
        if (idsToPoll.isEmpty()) return

        val client = resolveApiClient() ?: return
        val nowMs = System.currentTimeMillis()

        for (cid in idsToPoll) {
            if (!activeCascadeIds.contains(cid)) continue
            client.fetchMessages(cid, limit = 5)
                .onSuccess { payload ->
                    consecutivePollFailures.remove(cid)
                    if (!activeCascadeIds.contains(cid)) return@onSuccess

                    val statusRunning = LiveActivityStatusHelper.isStatusRunning(payload.status)
                    val msgs = payload.messages.orEmpty()
                    val lastMsg = msgs.lastOrNull()
                    val isError = lastMsg?.status.equals("error", ignoreCase = true) ||
                        payload.hasError ||
                        LiveActivityStatusHelper.isStatusError(payload.status)
                    val resolvedTitle = payload.title?.takeIf {
                        it.isNotBlank() && it != "未命名会话" && it != "未命名会话".loc && it != "会话详情" && it != "会话详情".loc
                    } ?: cascadeTitles[cid].orEmpty()

                    if (statusRunning) {
                        observedServerRunningIds.add(cid)
                        val runningTasks = payload.runningTasks.orEmpty()
                        val pi = payload.pendingInteraction
                        val latestAction = when {
                            pi != null -> pi.notificationSummaryText
                                ?: if (pi.type.equals("ask_question", ignoreCase = true)) "询问用户".loc else "需要审批操作".loc
                            runningTasks.hasBlockingTasks -> runningTasks.blockingTasks.firstOrNull()?.displayCommand?.ifBlank { "正在执行后台任务...".loc } ?: "正在执行后台任务...".loc
                            lastMsg?.toolCalls?.isNotEmpty() == true -> "正在执行: ".loc + ToolLocalization.localizedName(lastMsg.toolCalls.lastOrNull()?.name ?: "操作".loc)
                            else -> "正在执行任务...".loc
                        }
                        val stepCount = maxOf(1, payload.totalSteps, msgs.count { !it.isUser })
                        startOrUpdateActivity(
                            title = resolvedTitle,
                            cascadeId = cid,
                            status = payload.status,
                            stepCount = stepCount,
                            latestAction = latestAction,
                            runningTaskCount = runningTasks.blockingTasks.size,
                            hasPendingAction = pi != null,
                            isOptimisticStart = false,
                            isHighRiskAction = pi?.isHighRiskApproval == true,
                            pendingStepIndex = pi?.stepIndex,
                            pendingActionKind = pi?.type
                        )
                    } else {
                        val startedAt = activityStartedAtMs[cid] ?: 0L
                        val baselineSteps = activityBaselineSteps[cid] ?: -1
                        val currentSteps = maxOf(payload.totalSteps, msgs.size)
                        val shouldFinish = LiveActivityStatusHelper.shouldFinishTrackedActivity(
                            statusRunning = false,
                            isError = isError,
                            canProceed = payload.canProceed,
                            hasObservedServerRunning = observedServerRunningIds.contains(cid),
                            baselineStepCount = baselineSteps,
                            currentStepCount = currentSteps,
                            elapsedSinceStartMs = if (startedAt > 0L) (nowMs - startedAt) else Long.MAX_VALUE
                        )
                        if (shouldFinish) {
                            val finalStatus = LiveActivityStatusHelper.resolveFinalStatus(
                                isError = isError,
                                canProceed = payload.canProceed
                            )
                            endActivity(
                                cascadeId = cid,
                                finalStatus = finalStatus,
                                title = resolvedTitle
                            )
                            onBackgroundTaskEnded?.invoke(cid, payload)
                        }
                    }
                }
                .onFailure { err ->
                    val failCount = (consecutivePollFailures[cid] ?: 0) + 1
                    consecutivePollFailures[cid] = failCount
                    if (failCount == 1 || failCount % 10 == 0) {
                        Log.w(TAG, "Background poll failed for $cid (#$failCount): ${err.message}")
                    }
                    if (failCount >= MAX_CONSECUTIVE_POLL_FAILURES) {
                        Log.w(TAG, "Giving up background poll for unreachable task $cid")
                        cancelActivity(cid)
                    }
                }
        }
    }

    /**
     * Triggers an immediate asynchronous status check for all active live activities
     * and reconciles any orphaned ongoing system notifications that survived process death
     * (e.g., when MainActivity returns to foreground or cold-starts).
     */
    fun refreshActiveActivitiesNow() {
        val orphaned = findOrphanedOngoingSystemActivities()
        if (activeCascadeIds.isEmpty() && orphaned.isEmpty()) return
        scope.launch {
            try {
                if (activeCascadeIds.isNotEmpty()) {
                    pollActiveActivitiesOnce(forcePollActiveOpen = true)
                }
                if (orphaned.isNotEmpty()) {
                    reconcileOrphanedSystemActivities(orphaned)
                }
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                Log.w(TAG, "Immediate active activity refresh failed: ${e.message}")
            }
        }
    }

    private fun findOrphanedOngoingSystemActivities(): List<ActiveLiveNotificationSnapshot> {
        return try {
            val trackedIds = activeCascadeIds.map { resolveNotificationId(it) }.toSet()
            notificationManager.activeNotifications
                .map { snapshotFromStatusBarNotification(it) }
                .filter { snap ->
                    val isLiveChannel = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                        NotificationChannelManager.isLiveActivityChannelId(snap.channelId)
                    } else {
                        true
                    }
                    isLiveChannel &&
                        !trackedIds.contains(snap.id) &&
                        !snap.extraCascadeId.isNullOrBlank() &&
                        CacheManager.isValidCascadeId(snap.extraCascadeId) &&
                        isOngoingLiveSnapshot(snap.flags, snap.extraLiveState)
                }
        } catch (_: Exception) {
            emptyList()
        }
    }

    private suspend fun reconcileOrphanedSystemActivities(orphaned: List<ActiveLiveNotificationSnapshot>) {
        val client = resolveApiClient() ?: return
        val nowMs = System.currentTimeMillis()
        val store = GatewayProfileStore.sharedOrNull()
        val activeGatewayId = resolveCurrentGatewayId()

        for (snap in orphaned) {
            val cid = snap.extraCascadeId?.trim().orEmpty()
            if (cid.isEmpty() || activeCascadeIds.contains(cid)) continue

            val ageMs = if (snap.postTimeMs > 0L) (nowMs - snap.postTimeMs) else 0L
            if (ageMs >= MAX_ORPHAN_LIVE_NOTIFICATION_AGE_MS) {
                try {
                    notificationManager.cancel(snap.tag, snap.id)
                } catch (_: Exception) {}
                continue
            }

            val gw = snap.extraGatewayId?.trim()?.takeIf { it.isNotEmpty() }
            val targetCtx = gw?.let { store?.profileMatchingGatewayId(it)?.id }?.let { store?.requestContext(it) }
            if (shouldSkipOrphanReconcileForUnresolvedGateway(
                    notifGatewayId = gw,
                    activeGatewayId = activeGatewayId,
                    hasResolvedTargetContext = targetCtx != null
                )
            ) {
                continue
            }
            val result = if (targetCtx != null) {
                client.fetchMessages(cid, limit = 5, context = targetCtx)
            } else {
                client.fetchMessages(cid, limit = 5)
            }
            result.onSuccess { payload ->
                if (activeCascadeIds.contains(cid)) return@onSuccess
                val statusRunning = LiveActivityStatusHelper.isStatusRunning(payload.status)
                val pi = payload.pendingInteraction
                if (statusRunning || pi != null) {
                    if (gw == null || activeGatewayId == null || gw == activeGatewayId) {
                        val msgs = payload.messages.orEmpty()
                        val lastMsg = msgs.lastOrNull()
                        val runningTasks = payload.runningTasks.orEmpty()
                        val latestAction = when {
                            pi != null -> pi.notificationSummaryText
                                ?: if (pi.type.equals("ask_question", ignoreCase = true)) "询问用户".loc else "需要审批操作".loc
                            runningTasks.hasBlockingTasks -> runningTasks.blockingTasks.firstOrNull()?.displayCommand?.ifBlank { "正在执行后台任务...".loc } ?: "正在执行后台任务...".loc
                            lastMsg?.toolCalls?.isNotEmpty() == true -> "正在执行: ".loc + ToolLocalization.localizedName(lastMsg.toolCalls.lastOrNull()?.name ?: "操作".loc)
                            else -> "正在执行任务...".loc
                        }
                        val resolvedTitle = payload.title?.takeIf {
                            it.isNotBlank() && it != "未命名会话" && it != "未命名会话".loc && it != "会话详情" && it != "会话详情".loc
                        }.orEmpty()
                        val stepCount = maxOf(1, payload.totalSteps, msgs.count { !it.isUser })
                        startOrUpdateActivity(
                            title = resolvedTitle,
                            cascadeId = cid,
                            status = payload.status.ifBlank { if (pi != null) "WAITING_APPROVAL" else "RUNNING" },
                            stepCount = stepCount,
                            latestAction = latestAction,
                            runningTaskCount = runningTasks.blockingTasks.size,
                            hasPendingAction = pi != null,
                            isOptimisticStart = false,
                            isHighRiskAction = pi?.isHighRiskApproval == true,
                            pendingStepIndex = pi?.stepIndex,
                            pendingActionKind = pi?.type
                        )
                    }
                } else {
                    try {
                        notificationManager.cancel(snap.tag, snap.id)
                    } catch (_: Exception) {}
                    if (gw == null || activeGatewayId == null || gw == activeGatewayId) {
                        val isError = payload.hasError || LiveActivityStatusHelper.isStatusError(payload.status)
                        val finalStatus = LiveActivityStatusHelper.resolveFinalStatus(isError, payload.canProceed)
                        updateCachedConversationStatus(cid, finalStatus)
                    }
                }
            }.onFailure { err ->
                val msg = err.message.orEmpty()
                if (msg.contains("404") || msg.contains("not found", ignoreCase = true)) {
                    try {
                        notificationManager.cancel(snap.tag, snap.id)
                    } catch (_: Exception) {}
                }
            }
        }
    }

    /**
     * Dismisses an ongoing live-activity notification when a remote terminal or silent live-end
     * FCM push arrives while this manager is alive in memory.
     *
     * Guardrails:
     * - Never cancels an ongoing notification belonging to a different gatewayId.
     * - Never yanks an already-ended 4-second summary card.
     * - Also clears any orphaned ongoing OS notification matching cascadeId that survived an earlier process death.
     */
    fun dismissActivityForRemoteEnd(
        cascadeId: String,
        gatewayId: String? = null,
        finalState: String? = null
    ): Boolean {
        val cid = cascadeId.trim()
        if (cid.isEmpty()) return false
        val canonicalTarget = NotificationAlertDedup.canonicalCascadeId(cid)
        val normalizedFinal = normalizeRemoteFinalState(finalState)
        val activeGatewayId = resolveCurrentGatewayId()

        val matchedTrackedCid = synchronized(activeStateLock) {
            when {
                activeCascadeIds.contains(cid) -> cid
                else -> activeCascadeIds.firstOrNull {
                    NotificationAlertDedup.canonicalCascadeId(it) == canonicalTarget
                }
            }
        }

        if (matchedTrackedCid != null) {
            val recordedGw = cascadeGatewayIds[matchedTrackedCid]
            if (isGatewayMismatch(recordedGw, gatewayId)) {
                return false
            }
            cancelActivity(matchedTrackedCid)
            // Also sweep any matching OS notification posted under an alias/raw ID.
            cancelOngoingSystemLiveNotifications(context, cid, gatewayId)
            if (!isGatewayMismatch(activeGatewayId, gatewayId)) {
                updateCachedConversationStatus(matchedTrackedCid, normalizedFinal)
            }
            return true
        }

        val cancelledOrphan = cancelOngoingSystemLiveNotifications(context, cid, gatewayId)
        if (cancelledOrphan && !isGatewayMismatch(activeGatewayId, gatewayId)) {
            updateCachedConversationStatus(cid, normalizedFinal)
        }
        return cancelledOrphan
    }

    internal fun onForegroundServiceYielded() {
        if (activeCascadeIds.isNotEmpty()) {
            ensureFallbackWatcherRunning()
        }
    }

    private fun ensureFallbackWatcherRunning() {
        if (fallbackWatcherJob?.isActive == true) return
        fallbackWatcherJob = scope.launch {
            val startedAtMs = System.currentTimeMillis()
            var backgroundPollStep = 0
            delay(2_000L)
            while (isActive && activeCascadeIds.isNotEmpty() && !AgentTaskForegroundService.isRunning) {
                if (System.currentTimeMillis() - startedAtMs >= MAX_FALLBACK_WATCHER_DURATION_MS) {
                    Log.w(TAG, "Fallback watcher reached max safety duration; stopping")
                    break
                }
                try {
                    pollActiveActivitiesOnce(forcePollActiveOpen = false)
                } catch (ce: CancellationException) {
                    throw ce
                } catch (_: Exception) {}
                if (activeCascadeIds.isEmpty() || AgentTaskForegroundService.isRunning) break
                val nextDelayMs = if (isAppInForeground) {
                    backgroundPollStep = 0
                    FOREGROUND_WATCHER_POLL_INTERVAL_MS
                } else {
                    val idx = backgroundPollStep.coerceAtMost(BACKGROUND_WATCHER_BACKOFF_MS.lastIndex)
                    backgroundPollStep++
                    BACKGROUND_WATCHER_BACKOFF_MS[idx]
                }
                delay(nextDelayMs)
            }
        }
    }

    private fun stopFallbackWatcher() {
        fallbackWatcherJob?.cancel()
        fallbackWatcherJob = null
    }

    fun notifyAlert(
        title: String,
        body: String,
        deeplink: String,
        isAction: Boolean = false,
        cascadeId: String? = null,
        isHighRisk: Boolean = false,
        requiresInAppReview: Boolean = false,
        soundCategory: AlertSoundCategory = if (isAction) AlertSoundCategory.ACTION else AlertSoundCategory.COMPLETE,
        expectedStepIndex: Int? = null,
        gatewayId: String? = null
    ) {
        val resolvedPrefs = prefs ?: PreferencesManager.shared(context.applicationContext)
        if (!resolvedPrefs.enablePushNotifications) return

        val effectiveGatewayId = resolveAlertGatewayId(gatewayId, deeplink)
        val effectiveStepForDedup = expectedStepIndex?.takeIf { it >= 0 }
            ?: AntigravityMessagingService.extractExpectedStepIndex(emptyMap(), deeplink)
        val dedupBucket = when {
            isAction || soundCategory == AlertSoundCategory.ACTION -> "action"
            soundCategory == AlertSoundCategory.ERROR -> "error"
            else -> "complete"
        }
        if (!NotificationAlertDedup.shouldPost(
                cascadeId = cascadeId,
                gatewayId = effectiveGatewayId,
                bucket = dedupBucket,
                stepIndex = effectiveStepForDedup
            )
        ) {
            return
        }
        val channelId = NotificationChannelManager.channelIdForCategory(context, resolvedPrefs, soundCategory)

        val intent = Intent(context, MainActivity::class.java).apply {
            action = Intent.ACTION_VIEW
            data = Uri.parse(deeplink)
            if (!effectiveGatewayId.isNullOrBlank()) {
                putExtra(NotificationActionReceiver.EXTRA_GATEWAY_ID, effectiveGatewayId)
            }
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }

        val alertNotifId = if (!cascadeId.isNullOrBlank()) {
            AntigravityMessagingService.alertNotificationIdForCascade(cascadeId, effectiveGatewayId)
        } else {
            (deeplink.hashCode() and 0x7FFFFFFF)
        }

        val pendingIntent = PendingIntent.getActivity(
            context,
            alertNotifId,
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )

        val alertPrivacyMode = resolvedPrefs.liveActivitySummaryVisibility
        val hideAlertSummary = alertPrivacyMode == PreferencesManager.SUMMARY_VISIBILITY_NEVER
        val alertVisibility = if (alertPrivacyMode == PreferencesManager.SUMMARY_VISIBILITY_ALWAYS) {
            NotificationCompat.VISIBILITY_PUBLIC
        } else {
            NotificationCompat.VISIBILITY_PRIVATE
        }

        val publicAlert = NotificationCompat.Builder(context, channelId)
            .setContentTitle("Multigravity")
            .setContentText(if (isAction) "需要用户审批".loc else "有新的任务进展通知".loc)
            .setSmallIcon(R.drawable.ic_stat_antigravity)
            .build()

        val alertColor = when {
            isHighRisk || soundCategory == AlertSoundCategory.ERROR -> 0xFFEF4444.toInt()
            isAction || soundCategory == AlertSoundCategory.ACTION -> 0xFFF59E0B.toInt()
            else -> 0xFF4F46E5.toInt()
        }

        val notifCategory = when {
            isAction || soundCategory == AlertSoundCategory.ACTION -> NotificationCompat.CATEGORY_ALARM
            soundCategory == AlertSoundCategory.ERROR -> NotificationCompat.CATEGORY_ERROR
            else -> NotificationCompat.CATEGORY_EVENT
        }

        val alertBuilder = NotificationCompat.Builder(context, channelId)
            .setContentTitle(if (hideAlertSummary) "Multigravity" else title)
            .setContentText(if (hideAlertSummary) (if (isAction) "需要用户审批".loc else "有新的任务进展通知".loc) else redactNotificationSecrets(body))
            .setSmallIcon(R.drawable.ic_stat_antigravity)
            .setColor(alertColor)
            .setContentIntent(pendingIntent)
            .setAutoCancel(true)
            .setVisibility(alertVisibility)
            .apply {
                if (alertVisibility == NotificationCompat.VISIBILITY_PRIVATE) {
                    setPublicVersion(publicAlert)
                }
            }
            .setPriority(NotificationCompat.PRIORITY_HIGH)
            .setCategory(notifCategory)

        if (isAction && !cascadeId.isNullOrBlank()) {
            val effectiveStepIndex = expectedStepIndex?.takeIf { it >= 0 }
                ?: AntigravityMessagingService.extractExpectedStepIndex(emptyMap(), deeplink)
            if (requiresInAppReview && !isHighRisk) {
                alertBuilder.addAction(0, "打开核验".loc, pendingIntent)
            } else {
                if (isHighRisk) {
                    alertBuilder.addAction(0, "打开核验".loc, pendingIntent)
                } else {
                    alertBuilder.addAction(
                        NotificationActionReceiver.buildAuthenticatedAction(
                            title = "允许".loc,
                            pendingIntent = NotificationActionReceiver.buildPendingIntent(
                                context,
                                NotificationActionReceiver.ACTION_APPROVE,
                                cascadeId,
                                alertNotifId = alertNotifId,
                                gatewayId = effectiveGatewayId,
                                expectedStepIndex = effectiveStepIndex
                            )
                        )
                    )
                }
                alertBuilder.addAction(
                    NotificationActionReceiver.buildAuthenticatedAction(
                        title = "拒绝".loc,
                        pendingIntent = NotificationActionReceiver.buildPendingIntent(
                            context,
                            NotificationActionReceiver.ACTION_REJECT,
                            cascadeId,
                            alertNotifId = alertNotifId,
                            gatewayId = effectiveGatewayId,
                            expectedStepIndex = effectiveStepIndex
                        )
                    )
                )
            }
        }

        try {
            NotificationManagerCompat.from(context).notify(alertNotifId, alertBuilder.build())
            if (!cascadeId.isNullOrBlank()) {
                NotificationAlertDedup.recordPostedNotifId(cascadeId, alertNotifId)
            }
        } catch (_: SecurityException) {}
    }

    fun cancelActivity(cascadeId: String? = null) {
        if (cascadeId != null) {
            val shouldStopService: Boolean
            var promoteHandoff: Pair<String, ActivityRenderState>? = null
            synchronized(activeStateLock) {
                activeCascadeIds.remove(cascadeId)
                latestRenderStates.remove(cascadeId)
                if (activeCascadeId == cascadeId) {
                    activeCascadeId = activeCascadeIds.firstOrNull()
                    isNotificationActive = activeCascadeId != null
                }
                val prevPromoted = promotedCascadeId
                val newPromoted = electPromotedCascadeIdLocked()
                if (newPromoted != null && newPromoted != prevPromoted) {
                    latestRenderStates[newPromoted]?.let { promoteHandoff = newPromoted to it }
                }
                shouldStopService = activeCascadeIds.isEmpty()
            }
            cascadeTitles.remove(cascadeId)
            cascadeGatewayIds.remove(cascadeId)
            actionNotifiedCascades.remove(cascadeId)
            activityStartedAtMs.remove(cascadeId)
            activityBaselineSteps.remove(cascadeId)
            activePendingStepIndices.remove(cascadeId)
            observedServerRunningIds.remove(cascadeId)
            lastBuiltNotifications.remove(cascadeId)
            lastPublishedSignatures.remove(cascadeId)
            lastPublishedAtMs.remove(cascadeId)
            consecutivePollFailures.remove(cascadeId)
            val notifId = resolveNotificationId(cascadeId)
            if (shouldStopService) {
                stopFallbackWatcher()
                AgentTaskForegroundService.detachAndStop(context, removeNotification = true)
            } else if (AgentTaskForegroundService.isForegroundFor(notifId)) {
                val nextBinding = resolveForegroundBinding()
                if (nextBinding != null) {
                    AgentTaskForegroundService.rebindForeground(
                        cascadeId = nextBinding.cascadeId,
                        notifId = nextBinding.notifId,
                        notification = nextBinding.notification
                    )
                } else {
                    AgentTaskForegroundService.detachAndStop(context, removeNotification = true)
                }
            }
            dismissRunnables[notifId]?.let { handler.removeCallbacks(it) }
            dismissRunnables.remove(notifId)
            promotionCheckRunnables.remove(notifId)?.let { handler.removeCallbacks(it) }
            try {
                notificationManager.cancel(notifId)
            } catch (_: Exception) {}
            promoteHandoff?.let { (nextCid, nextState) ->
                republishCachedActivity(nextCid, nextState, requestPromoted = true)
            }
        } else {
            val idsSnapshot: List<String>
            synchronized(activeStateLock) {
                idsSnapshot = activeCascadeIds.toList()
                activeCascadeIds.clear()
                latestRenderStates.clear()
                activeCascadeId = null
                promotedCascadeId = null
                isNotificationActive = false
                actionNotifiedCascades.clear()
            }
            stopFallbackWatcher()
            AgentTaskForegroundService.detachAndStop(context, removeNotification = true)
            for (cid in idsSnapshot) {
                val nid = resolveNotificationId(cid)
                dismissRunnables[nid]?.let { handler.removeCallbacks(it) }
                promotionCheckRunnables.remove(nid)?.let { handler.removeCallbacks(it) }
                try {
                    notificationManager.cancel(nid)
                } catch (_: Exception) {}
            }
            cascadeTitles.clear()
            cascadeGatewayIds.clear()
            activityStartedAtMs.clear()
            activityBaselineSteps.clear()
            activePendingStepIndices.clear()
            observedServerRunningIds.clear()
            lastBuiltNotifications.clear()
            lastPublishedSignatures.clear()
            lastPublishedAtMs.clear()
            recentlyEndedAtMs.clear()
            consecutivePollFailures.clear()
            dismissRunnables.clear()
            promotionCheckRunnables.values.forEach { handler.removeCallbacks(it) }
            promotionCheckRunnables.clear()
            try {
                val activeNotifs = notificationManager.activeNotifications
                for (sbn in activeNotifs) {
                    val isLiveActivityChannel = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                        NotificationChannelManager.isLiveActivityChannelId(sbn.notification.channelId)
                    } else {
                        true
                    }
                    if (isLiveActivityChannel) {
                        notificationManager.cancel(sbn.tag, sbn.id)
                    }
                }
            } catch (_: Exception) {}
        }
    }

    companion object {
        private const val TAG = "LiveActivityNotif"
        private const val ENDED_DEDUP_RETENTION_MS = 60_000L
        private const val MAX_CONSECUTIVE_POLL_FAILURES = 60
        private const val NOTIFICATION_UPDATE_MIN_INTERVAL_MS = 1_500L
        private const val FOREGROUND_WS_FRESHNESS_MS = 15_000L
        private const val FOREGROUND_WATCHER_POLL_INTERVAL_MS = 3_000L
        private const val MAX_FALLBACK_WATCHER_DURATION_MS = 2L * 60L * 60L * 1000L
        private val BACKGROUND_WATCHER_BACKOFF_MS = longArrayOf(5_000L, 8_000L, 12_000L, 15_000L, 20_000L, 30_000L)
        const val CHANNEL_ID = NotificationChannelManager.CHANNEL_LIVE_ACTIVITY
        const val NOTIFICATION_ID = 1001
        const val EXTRA_LIVE_CASCADE_ID = "com.antigravity.mobile.extra.LIVE_CASCADE_ID"
        const val EXTRA_LIVE_GATEWAY_ID = "com.antigravity.mobile.extra.LIVE_GATEWAY_ID"
        const val EXTRA_LIVE_STATE = "com.antigravity.mobile.extra.LIVE_STATE"
        const val LIVE_STATE_ONGOING = "ongoing"
        const val LIVE_STATE_ENDED = "ended"
        internal const val ENDED_NOTIFICATION_TIMEOUT_MS = 4_000L
        internal const val ZOMBIE_ENDED_CARD_GRACE_MS = 10_000L
        internal const val MAX_ORPHAN_LIVE_NOTIFICATION_AGE_MS = 6L * 60L * 60L * 1000L

        fun resolveNotificationId(cascadeId: String): Int {
            val hash = cascadeId.hashCode() and 0x7FFFFFFF
            return if (hash == 0) 1001 else hash
        }

        internal fun applyEndedSummaryTimeout(builder: NotificationCompat.Builder): NotificationCompat.Builder {
            return builder.setTimeoutAfter(ENDED_NOTIFICATION_TIMEOUT_MS)
        }

        internal fun buildLiveMetadataExtras(
            cascadeId: String,
            gatewayId: String?,
            liveState: String
        ): Bundle {
            return Bundle().apply {
                putString(EXTRA_LIVE_CASCADE_ID, cascadeId)
                putString(EXTRA_LIVE_STATE, liveState)
                gatewayId?.trim()?.takeIf { it.isNotEmpty() }?.let {
                    putString(EXTRA_LIVE_GATEWAY_ID, it)
                }
            }
        }

        internal fun isGatewayMismatch(postedGatewayId: String?, incomingGatewayId: String?): Boolean {
            val posted = postedGatewayId?.trim()?.takeIf { it.isNotEmpty() } ?: return false
            val incoming = incomingGatewayId?.trim()?.takeIf { it.isNotEmpty() } ?: return false
            return posted != incoming
        }

        internal fun shouldSkipOrphanReconcileForUnresolvedGateway(
            notifGatewayId: String?,
            activeGatewayId: String?,
            hasResolvedTargetContext: Boolean
        ): Boolean {
            val gw = notifGatewayId?.trim()?.takeIf { it.isNotEmpty() } ?: return false
            if (hasResolvedTargetContext) return false
            val active = activeGatewayId?.trim()?.takeIf { it.isNotEmpty() }
            return active == null || gw != active
        }

        internal fun isOngoingLiveSnapshot(
            flags: Int,
            extraLiveState: String?,
            sdkInt: Int = Build.VERSION.SDK_INT
        ): Boolean {
            if (extraLiveState.equals(LIVE_STATE_ENDED, ignoreCase = true)) {
                return false
            }
            val hasOngoing = (flags and Notification.FLAG_ONGOING_EVENT) != 0
            val hasPromoted = sdkInt >= LiveUpdateSupport.MIN_LIVE_UPDATE_SDK &&
                (flags and Notification.FLAG_PROMOTED_ONGOING) != 0
            return hasOngoing || hasPromoted
        }

        internal fun shouldCancelLiveNotificationForRemoteEnd(
            snapshot: ActiveLiveNotificationSnapshot,
            targetCascadeId: String,
            incomingGatewayId: String?,
            sdkInt: Int = Build.VERSION.SDK_INT
        ): Boolean {
            val cid = targetCascadeId.trim()
            if (cid.isEmpty()) return false
            if (sdkInt >= Build.VERSION_CODES.O && !NotificationChannelManager.isLiveActivityChannelId(snapshot.channelId)) {
                return false
            }
            if (!isOngoingLiveSnapshot(snapshot.flags, snapshot.extraLiveState, sdkInt)) {
                return false
            }
            if (isGatewayMismatch(snapshot.extraGatewayId, incomingGatewayId)) {
                return false
            }
            val canonicalTarget = NotificationAlertDedup.canonicalCascadeId(cid)
            val extraCid = snapshot.extraCascadeId?.trim()?.takeIf { it.isNotEmpty() }
            if (extraCid != null) {
                return extraCid == cid || NotificationAlertDedup.canonicalCascadeId(extraCid) == canonicalTarget
            }
            val expectedNotifId = resolveNotificationId(cid)
            val canonicalNotifId = resolveNotificationId(canonicalTarget)
            return snapshot.id == expectedNotifId || snapshot.id == canonicalNotifId
        }

        internal fun selectLiveNotificationsToCancelForRemoteEnd(
            activeSnapshots: List<ActiveLiveNotificationSnapshot>,
            targetCascadeId: String,
            incomingGatewayId: String?,
            sdkInt: Int = Build.VERSION.SDK_INT
        ): List<ActiveLiveNotificationSnapshot> {
            return activeSnapshots.filter { snap ->
                shouldCancelLiveNotificationForRemoteEnd(
                    snapshot = snap,
                    targetCascadeId = targetCascadeId,
                    incomingGatewayId = incomingGatewayId,
                    sdkInt = sdkInt
                )
            }
        }

        internal fun shouldSweepOrphanLiveNotification(
            snapshot: ActiveLiveNotificationSnapshot,
            allowedNotifIds: Set<Int>,
            trackedNotifIds: Set<Int>,
            isPendingDismissCard: Boolean,
            isForegroundPinned: Boolean,
            nowMs: Long,
            sdkInt: Int = Build.VERSION.SDK_INT
        ): Boolean {
            if (sdkInt >= Build.VERSION_CODES.O && !NotificationChannelManager.isLiveActivityChannelId(snapshot.channelId)) {
                return false
            }
            if (isPendingDismissCard || isForegroundPinned) {
                return false
            }
            val ongoing = isOngoingLiveSnapshot(snapshot.flags, snapshot.extraLiveState, sdkInt)
            val ageMs = if (snapshot.postTimeMs > 0L) (nowMs - snapshot.postTimeMs) else 0L

            // 1. Sweep zombie ended/non-ongoing cards left behind after process death past the 4s window.
            if (!ongoing && ageMs >= ZOMBIE_ENDED_CARD_GRACE_MS) {
                return true
            }
            // 2. Sweep stale orphaned ongoing notifications surviving process death past max age
            //    (e.g., hours/weeks old) even if stale disk cache still lists the cascade as running.
            if (!trackedNotifIds.contains(snapshot.id) && ageMs >= MAX_ORPHAN_LIVE_NOTIFICATION_AGE_MS) {
                return true
            }
            return !allowedNotifIds.contains(snapshot.id)
        }

        private fun snapshotFromStatusBarNotification(
            sbn: android.service.notification.StatusBarNotification
        ): ActiveLiveNotificationSnapshot {
            val notif = sbn.notification
            val extras = notif?.extras
            return ActiveLiveNotificationSnapshot(
                id = sbn.id,
                tag = sbn.tag,
                channelId = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) notif?.channelId else null,
                flags = notif?.flags ?: 0,
                postTimeMs = sbn.postTime,
                extraCascadeId = extras?.getString(EXTRA_LIVE_CASCADE_ID),
                extraGatewayId = extras?.getString(EXTRA_LIVE_GATEWAY_ID),
                extraLiveState = extras?.getString(EXTRA_LIVE_STATE)
            )
        }

        private fun normalizeRemoteFinalState(raw: String?): String {
            return when (raw?.trim()?.uppercase().orEmpty()) {
                "FAILED", "ERROR" -> "FAILED"
                "PROCEED" -> "PROCEED"
                "CANCELLED", "CANCELED" -> "CANCELLED"
                else -> "COMPLETED"
            }
        }

        /**
         * Deterministically cancels matching ongoing OS live-activity notifications by cascadeId
         * directly through [NotificationManager] without requiring an in-memory manager instance.
         */
        fun cancelOngoingSystemLiveNotifications(
            context: Context,
            cascadeId: String,
            gatewayId: String? = null
        ): Boolean {
            val cid = cascadeId.trim()
            if (cid.isEmpty()) return false
            val appCtx = context.applicationContext
            val nm = appCtx.getSystemService(Context.NOTIFICATION_SERVICE) as? NotificationManager
            val snapshots = try {
                nm?.activeNotifications?.map { snapshotFromStatusBarNotification(it) }
            } catch (_: Exception) {
                null
            }

            if (snapshots != null) {
                val matching = selectLiveNotificationsToCancelForRemoteEnd(
                    activeSnapshots = snapshots,
                    targetCascadeId = cid,
                    incomingGatewayId = gatewayId
                )
                var cancelledAny = false
                for (snap in matching) {
                    try {
                        nm?.cancel(snap.tag, snap.id)
                        cancelledAny = true
                    } catch (_: Exception) {}
                }
                return cancelledAny
            }

            // Fallback only if OS denied inspecting activeNotifications: deterministically cancel by ID.
            val notifId = resolveNotificationId(cid)
            return try {
                NotificationManagerCompat.from(appCtx).cancel(notifId)
                true
            } catch (_: Exception) {
                false
            }
        }

        private val companionLock = Any()

        @Volatile
        private var sharedInstance: LiveActivityNotificationManager? = null

        private val BEARER_SECRET_REGEX = Regex("(?i)(Bearer\\s+)[A-Za-z0-9._\\-~+/=]+")
        private val KV_SECRET_REGEX = Regex("(?i)((?:token|api[_-]?key|password|passwd|secret|auth_token)=)[^\\s&\"']+")
        private val FLAG_SECRET_REGEX = Regex("(-w\\s+)[^\\s\"']+")

        fun redactNotificationSecrets(raw: String): String {
            if (raw.isEmpty()) return raw
            var out = BEARER_SECRET_REGEX.replace(raw, "$1***")
            out = KV_SECRET_REGEX.replace(out, "$1***")
            out = FLAG_SECRET_REGEX.replace(out, "$1***")
            return out
        }

        internal fun pruneExpiredEndedTimestamps(
            map: MutableMap<String, Long>,
            nowMs: Long,
            retentionMs: Long = ENDED_DEDUP_RETENTION_MS
        ) {
            val iter = map.entries.iterator()
            while (iter.hasNext()) {
                val entry = iter.next()
                val age = nowMs - entry.value
                if (age >= retentionMs || age < -retentionMs) {
                    iter.remove()
                }
            }
        }

        internal fun resolveAlertGatewayId(explicitGatewayId: String?, deeplink: String): String? {
            return explicitGatewayId?.trim()?.takeIf { it.isNotBlank() }
                ?: AntigravityMessagingService.extractGatewayId(emptyMap(), deeplink)
        }

        fun sharedInstanceOrNull(): LiveActivityNotificationManager? = sharedInstance

        fun getOrCreate(
            context: Context,
            prefs: PreferencesManager? = null,
            apiClient: ApiClient? = null
        ): LiveActivityNotificationManager {
            sharedInstance?.let { existing ->
                if (apiClient != null) {
                    existing.attachApiClient(apiClient)
                }
                return existing
            }
            return synchronized(companionLock) {
                sharedInstance?.let { existing ->
                    if (apiClient != null) {
                        existing.attachApiClient(apiClient)
                    }
                    existing
                } ?: LiveActivityNotificationManager(
                    context = context.applicationContext,
                    prefs = prefs ?: PreferencesManager.shared(context.applicationContext),
                    apiClient = apiClient
                ).also { sharedInstance = it }
            }
        }
    }
}
