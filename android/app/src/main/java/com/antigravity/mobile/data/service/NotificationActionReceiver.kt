package com.antigravity.mobile.data.service

import android.app.Notification
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.graphics.drawable.Icon
import android.os.Build
import android.util.Log
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.app.RemoteInput
import com.antigravity.mobile.data.model.QuestionResponse
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.TimeoutCancellationException
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeout

/**
 * Handles Lock Screen / Notification Shade action buttons ("允许" / "拒绝" / "停止")
 * directly in the background without forcing the user to unlock and open MainActivity.
 */
class NotificationActionReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val action = intent.action ?: return
        val cascadeId = intent.getStringExtra(EXTRA_CASCADE_ID)?.trim().orEmpty()
        if (!CacheManager.isValidCascadeId(cascadeId)) return

        val alertNotifId = intent.getIntExtra(EXTRA_ALERT_NOTIFICATION_ID, 0)
        val gatewayId = intent.getStringExtra(EXTRA_GATEWAY_ID)?.trim()?.takeIf { it.isNotBlank() }
        val expectedStepIndex = intent.getIntExtra(EXTRA_EXPECTED_STEP_INDEX, UNSET_STEP_INDEX).takeIf { it >= 0 }
        val appContext = context.applicationContext
        DiagnosticLogStore.record(
            "NotifAction",
            "onReceive action=${action.substringAfterLast('.')} cid=${cascadeId.take(8)} alertId=$alertNotifId expectedStep=${expectedStepIndex ?: -1}"
        )
        val pendingResult = goAsync()

        com.antigravity.mobile.MultigravityApplication.appScope.launch {
            try {
                withTimeout(BROADCAST_ACTION_TIMEOUT_MS) {
                    if (alertNotifId != 0) {
                        try {
                            NotificationManagerCompat.from(appContext).cancel(alertNotifId)
                        } catch (_: Exception) {}
                    }

                    val prefs = PreferencesManager.shared(appContext)
                    val store = GatewayProfileStore.getOrCreate(appContext, prefs)
                    val apiClient = ApiClient.defaultInstance
                        ?: ApiClient(appContext, prefs, store.runtimeConnectionManager() ?: ConnectionManager(appContext))
                    val liveMgr = LiveActivityNotificationManager.getOrCreate(appContext, prefs, apiClient)

                    val targetCtx = gatewayId?.let { store.profileMatchingGatewayId(it)?.id }?.let { store.requestContext(it) }
                        ?: store.profileIdContainingCachedCascade(cascadeId)?.let { store.requestContext(it) }
                        ?: store.activeProfileId?.let { store.requestContext(it) }

                    when (action) {
                        ACTION_APPROVE -> {
                            if (alertNotifId == 0 && !prefs.liveActivityShowApprovalButtons) {
                                liveMgr.refreshActiveActivitiesForDisplayPreference()
                                return@withTimeout
                            }
                            val snap = (if (targetCtx != null) {
                                apiClient.fetchMessages(cascadeId, limit = 5, context = targetCtx)
                            } else {
                                apiClient.fetchMessages(cascadeId, limit = 5)
                            }).getOrNull() ?: return@withTimeout
                        val interaction = snap.pendingInteraction
                        if (interaction != null) {
                            // Guard against TOCTOU step drift between notification delivery and lock-screen action tap.
                            if (isExpectedStepMismatch(expectedStepIndex, interaction.stepIndex)) {
                                notifyStepChangedReviewRequired(
                                    liveMgr = liveMgr,
                                    title = snap.title.orEmpty(),
                                    cascadeId = cascadeId,
                                    gatewayId = gatewayId,
                                    totalSteps = snap.totalSteps,
                                    actualStepIndex = interaction.stepIndex
                                )
                                return@withTimeout
                            }
                            val kind = interaction.type.lowercase()
                            val isHighRisk = interaction.isHighRiskApproval
                            if (isHighRisk || requiresInAppReview(kind, !interaction.questions.isNullOrEmpty())) {
                                DiagnosticLogStore.record(
                                    "NotifAction",
                                    "blocked_approve cid=${cascadeId.take(8)} step=${interaction.stepIndex} kind=$kind highRisk=$isHighRisk"
                                )
                                val promptMsg = if (isHighRisk) {
                                    "高危操作，请打开 App 核验后再允许".loc
                                } else {
                                    "请打开 App 查看完整详情并确认".loc
                                }
                                liveMgr.startOrUpdateActivity(
                                    title = snap.title.orEmpty(),
                                    cascadeId = cascadeId,
                                    status = "WAITING_APPROVAL",
                                    stepCount = snap.totalSteps.coerceAtLeast(1),
                                    latestAction = promptMsg,
                                    hasPendingAction = true,
                                    isOptimisticStart = false,
                                    baselineStepCount = snap.totalSteps,
                                    isHighRiskAction = isHighRisk,
                                    pendingStepIndex = interaction.stepIndex,
                                    pendingActionKind = interaction.type
                                )
                                if (isHighRisk) {
                                    val reviewLink = AntigravityMessagingService.appendGatewayQueryParam(
                                        "antigravity://cascade/$cascadeId?action=review&step=${interaction.stepIndex}",
                                        gatewayId
                                    )
                                    liveMgr.notifyAlert(
                                        title = "🚨 高危操作审批".loc,
                                        body = promptMsg,
                                        deeplink = reviewLink,
                                        isAction = true,
                                        cascadeId = cascadeId,
                                        isHighRisk = true,
                                        soundCategory = AlertSoundCategory.ACTION,
                                        expectedStepIndex = interaction.stepIndex,
                                        gatewayId = gatewayId
                                    )
                                }
                                return@withTimeout
                            }
                            val approveOpt = interaction.options.firstOrNull {
                                it.isDeny != true && it.id != "5" && it.id != "__write_in__"
                            } ?: interaction.options.firstOrNull()
                            val optId = approveOpt?.id ?: interaction.defaultOptionId ?: "1"
                            val scopeVal = approveOpt?.scope ?: 1
                            DiagnosticLogStore.record(
                                "NotifAction",
                                "submit_approve cid=${cascadeId.take(8)} step=${interaction.stepIndex} kind=$kind opt=$optId"
                            )
                            val submitRes = if (targetCtx != null) {
                                apiClient.submitInteraction(
                                    cascadeId = cascadeId,
                                    sourceCascadeId = interaction.sourceCascadeId,
                                    trajectoryId = interaction.trajectoryId,
                                    stepIndex = interaction.stepIndex,
                                    type = interaction.type,
                                    optionId = optId,
                                    scope = scopeVal,
                                    allow = true,
                                    writeInResponse = "",
                                    skipped = false,
                                    target = interaction.target,
                                    questionResponses = null,
                                    expectedStepIndex = expectedStepIndex,
                                    source = "android_notif_approve",
                                    context = targetCtx
                                )
                            } else {
                                apiClient.submitInteraction(
                                    cascadeId = cascadeId,
                                    sourceCascadeId = interaction.sourceCascadeId,
                                    trajectoryId = interaction.trajectoryId,
                                    stepIndex = interaction.stepIndex,
                                    type = interaction.type,
                                    optionId = optId,
                                    scope = scopeVal,
                                    allow = true,
                                    writeInResponse = "",
                                    skipped = false,
                                    target = interaction.target,
                                    questionResponses = null,
                                    expectedStepIndex = expectedStepIndex,
                                    source = "android_notif_approve"
                                )
                            }
                            if (submitRes.isSuccess) {
                                AppReviewManager.recordBackgroundDelight(
                                    moment = ReviewBackgroundDelightMoment.REMOTE_QUICK_APPROVAL,
                                    cascadeId = cascadeId,
                                    context = appContext,
                                    prefs = prefs
                                )
                                AntigravityMessagingService.dismissAlertNotification(appContext, cascadeId, gatewayId)
                                liveMgr.startOrUpdateActivity(
                                    title = snap.title.orEmpty(),
                                    cascadeId = cascadeId,
                                    status = "RUNNING",
                                    stepCount = snap.totalSteps.coerceAtLeast(1),
                                    latestAction = "已允许，继续执行中...".loc,
                                    hasPendingAction = false,
                                    isOptimisticStart = true,
                                    baselineStepCount = snap.totalSteps
                                )
                            } else {
                                AppReviewManager.recordFriction()
                                liveMgr.startOrUpdateActivity(
                                    title = snap.title.orEmpty(),
                                    cascadeId = cascadeId,
                                    status = "WAITING_APPROVAL",
                                    stepCount = snap.totalSteps.coerceAtLeast(1),
                                    latestAction = "操作失败，请重试".loc,
                                    hasPendingAction = true,
                                    isOptimisticStart = false,
                                    baselineStepCount = snap.totalSteps,
                                    pendingStepIndex = interaction.stepIndex
                                )
                            }
                        } else if (snap.canProceed) {
                            // Refuse cross-state TOCTOU fallthrough when this action was bound to a specific interaction step.
                            if (shouldBlockProceedFallthrough(expectedStepIndex)) {
                                notifyStepChangedReviewRequired(
                                    liveMgr = liveMgr,
                                    title = snap.title.orEmpty(),
                                    cascadeId = cascadeId,
                                    gatewayId = gatewayId,
                                    totalSteps = snap.totalSteps,
                                    actualStepIndex = null
                                )
                                return@withTimeout
                            }
                            val uri = snap.proceedArtifactUri?.takeIf { it.isNotBlank() } ?: "implementation_plan.md"
                            val procRes = if (targetCtx != null) {
                                apiClient.proceedArtifact(cascadeId, uri, snap.activeModel, targetCtx)
                            } else {
                                apiClient.proceedArtifact(cascadeId, uri, snap.activeModel)
                            }
                            if (procRes.isSuccess) {
                                AppReviewManager.recordBackgroundDelight(
                                    moment = ReviewBackgroundDelightMoment.REMOTE_QUICK_PROCEED,
                                    cascadeId = cascadeId,
                                    context = appContext,
                                    prefs = prefs
                                )
                                AntigravityMessagingService.dismissAlertNotification(appContext, cascadeId, gatewayId)
                                liveMgr.startOrUpdateActivity(
                                    title = snap.title.orEmpty(),
                                    cascadeId = cascadeId,
                                    status = "RUNNING",
                                    stepCount = snap.totalSteps.coerceAtLeast(1),
                                    latestAction = "已允许，继续执行中...".loc,
                                    hasPendingAction = false,
                                    isOptimisticStart = true,
                                    baselineStepCount = snap.totalSteps
                                )
                            } else {
                                AppReviewManager.recordFriction()
                                liveMgr.startOrUpdateActivity(
                                    title = snap.title.orEmpty(),
                                    cascadeId = cascadeId,
                                    status = "WAITING_APPROVAL",
                                    stepCount = snap.totalSteps.coerceAtLeast(1),
                                    latestAction = "操作失败，请重试".loc,
                                    hasPendingAction = true,
                                    isOptimisticStart = false,
                                    baselineStepCount = snap.totalSteps
                                )
                            }
                        } else {
                            reconcileStaleActivity(appContext, liveMgr, cascadeId, gatewayId, snap)
                        }
                    }

                    ACTION_REJECT -> {
                        if (alertNotifId == 0 && !prefs.liveActivityShowApprovalButtons) {
                            liveMgr.refreshActiveActivitiesForDisplayPreference()
                            return@withTimeout
                        }
                        val snap = (if (targetCtx != null) {
                            apiClient.fetchMessages(cascadeId, limit = 5, context = targetCtx)
                        } else {
                            apiClient.fetchMessages(cascadeId, limit = 5)
                        }).getOrNull() ?: return@withTimeout
                        val interaction = snap.pendingInteraction
                        if (interaction != null) {
                            // Guard against TOCTOU step drift before blindly denying a newer step.
                            if (isExpectedStepMismatch(expectedStepIndex, interaction.stepIndex)) {
                                notifyStepChangedReviewRequired(
                                    liveMgr = liveMgr,
                                    title = snap.title.orEmpty(),
                                    cascadeId = cascadeId,
                                    gatewayId = gatewayId,
                                    totalSteps = snap.totalSteps,
                                    actualStepIndex = interaction.stepIndex
                                )
                                return@withTimeout
                            }
                            val kind = interaction.type.lowercase()
                            if (shouldBlockBackgroundReject(kind, !interaction.questions.isNullOrEmpty())) {
                                DiagnosticLogStore.record(
                                    "NotifAction",
                                    "blocked_reject cid=${cascadeId.take(8)} step=${interaction.stepIndex} kind=$kind"
                                )
                                liveMgr.startOrUpdateActivity(
                                    title = snap.title.orEmpty(),
                                    cascadeId = cascadeId,
                                    status = "WAITING_APPROVAL",
                                    stepCount = snap.totalSteps.coerceAtLeast(1),
                                    latestAction = "请打开 App 查看完整详情并确认".loc,
                                    hasPendingAction = true,
                                    isOptimisticStart = false,
                                    baselineStepCount = snap.totalSteps,
                                    isHighRiskAction = false,
                                    pendingStepIndex = interaction.stepIndex,
                                    pendingActionKind = interaction.type
                                )
                                return@withTimeout
                            }
                            val denyOpt = interaction.options.firstOrNull { it.isDeny == true || it.id == "5" }
                            DiagnosticLogStore.record(
                                "NotifAction",
                                "submit_reject cid=${cascadeId.take(8)} step=${interaction.stepIndex} kind=$kind opt=${denyOpt?.id ?: ""} skipped=${denyOpt == null}"
                            )
                            val submitRes = if (targetCtx != null) {
                                apiClient.submitInteraction(
                                    cascadeId = cascadeId,
                                    sourceCascadeId = interaction.sourceCascadeId,
                                    trajectoryId = interaction.trajectoryId,
                                    stepIndex = interaction.stepIndex,
                                    type = interaction.type,
                                    optionId = denyOpt?.id ?: "",
                                    scope = denyOpt?.scope ?: 1,
                                    allow = false,
                                    writeInResponse = "",
                                    skipped = denyOpt == null,
                                    target = interaction.target,
                                    questionResponses = null,
                                    expectedStepIndex = expectedStepIndex,
                                    source = "android_notif_reject",
                                    context = targetCtx
                                )
                            } else {
                                apiClient.submitInteraction(
                                    cascadeId = cascadeId,
                                    sourceCascadeId = interaction.sourceCascadeId,
                                    trajectoryId = interaction.trajectoryId,
                                    stepIndex = interaction.stepIndex,
                                    type = interaction.type,
                                    optionId = denyOpt?.id ?: "",
                                    scope = denyOpt?.scope ?: 1,
                                    allow = false,
                                    writeInResponse = "",
                                    skipped = denyOpt == null,
                                    target = interaction.target,
                                    questionResponses = null,
                                    expectedStepIndex = expectedStepIndex,
                                    source = "android_notif_reject"
                                )
                            }
                            if (submitRes.isSuccess) {
                                AntigravityMessagingService.dismissAlertNotification(appContext, cascadeId, gatewayId)
                                liveMgr.startOrUpdateActivity(
                                    title = snap.title.orEmpty(),
                                    cascadeId = cascadeId,
                                    status = "RUNNING",
                                    stepCount = snap.totalSteps.coerceAtLeast(1),
                                    latestAction = "已拒绝该操作".loc,
                                    hasPendingAction = false,
                                    isOptimisticStart = true,
                                    baselineStepCount = snap.totalSteps
                                )
                            } else {
                                AppReviewManager.recordFriction()
                                liveMgr.startOrUpdateActivity(
                                    title = snap.title.orEmpty(),
                                    cascadeId = cascadeId,
                                    status = "WAITING_APPROVAL",
                                    stepCount = snap.totalSteps.coerceAtLeast(1),
                                    latestAction = "操作失败，请重试".loc,
                                    hasPendingAction = true,
                                    isOptimisticStart = false,
                                    baselineStepCount = snap.totalSteps,
                                    pendingStepIndex = interaction.stepIndex
                                )
                            }
                        } else if (snap.canProceed) {
                            // Refuse cross-state TOCTOU fallthrough when this action was bound to a specific interaction step.
                            if (shouldBlockProceedFallthrough(expectedStepIndex)) {
                                notifyStepChangedReviewRequired(
                                    liveMgr = liveMgr,
                                    title = snap.title.orEmpty(),
                                    cascadeId = cascadeId,
                                    gatewayId = gatewayId,
                                    totalSteps = snap.totalSteps,
                                    actualStepIndex = null
                                )
                                return@withTimeout
                            }
                            if (targetCtx != null) {
                                apiClient.dismissProceed(cascadeId, snap.totalSteps, targetCtx)
                            } else {
                                apiClient.dismissProceed(cascadeId, snap.totalSteps)
                            }
                            AntigravityMessagingService.dismissAlertNotification(appContext, cascadeId, gatewayId)
                            liveMgr.endActivity(cascadeId = cascadeId, finalStatus = "COMPLETED", title = snap.title)
                        } else {
                            reconcileStaleActivity(appContext, liveMgr, cascadeId, gatewayId, snap)
                        }
                    }

                        ACTION_STOP -> {
                            if (alertNotifId == 0 && !prefs.liveActivityShowStopButton) {
                                liveMgr.refreshActiveActivitiesForDisplayPreference()
                                return@withTimeout
                            }
                            AppReviewManager.recordFriction()
                            if (targetCtx != null) {
                                apiClient.cancelInvocation(cascadeId, killBackgroundTasks = true, context = targetCtx)
                            } else {
                                apiClient.cancelInvocation(cascadeId, killBackgroundTasks = true)
                            }
                            AntigravityMessagingService.dismissAlertNotification(appContext, cascadeId, gatewayId)
                            liveMgr.endActivity(cascadeId = cascadeId, finalStatus = "CANCELLED")
                        }
                        ACTION_COMPACT_NOW -> {
                            val res = if (targetCtx != null) {
                                apiClient.triggerAutoCompact(cascadeId, source = "android_notif_compact", context = targetCtx)
                            } else {
                                apiClient.triggerAutoCompact(cascadeId, source = "android_notif_compact")
                            }
                            if (res.isFailure) {
                                AppReviewManager.recordFriction()
                                val fallbackLink = AntigravityMessagingService.appendGatewayQueryParam(
                                    "antigravity://cascade/$cascadeId",
                                    gatewayId
                                )
                                liveMgr.notifyAlert(
                                    title = "压缩上下文失败".loc,
                                    body = "请打开 App 确认当前会话状态".loc,
                                    deeplink = fallbackLink,
                                    isAction = false,
                                    cascadeId = cascadeId,
                                    isHighRisk = false,
                                    soundCategory = AlertSoundCategory.COMPLETE,
                                    gatewayId = gatewayId
                                )
                            } else {
                                AntigravityMessagingService.dismissAlertNotification(appContext, cascadeId, gatewayId)
                            }
                        }
                        ACTION_REPLY_QUESTION -> {
                            val replyText = RemoteInput.getResultsFromIntent(intent)
                                ?.getCharSequence(KEY_TEXT_REPLY)
                                ?.toString()
                                ?.trim()
                                .orEmpty()
                            if (replyText.isEmpty()) {
                                return@withTimeout
                            }
                            val snap = (if (targetCtx != null) {
                                apiClient.fetchMessages(cascadeId, limit = 5, context = targetCtx)
                            } else {
                                apiClient.fetchMessages(cascadeId, limit = 5)
                            }).getOrNull() ?: return@withTimeout
                            val interaction = snap.pendingInteraction
                            if (interaction == null) {
                                AntigravityMessagingService.dismissAlertNotification(appContext, cascadeId, gatewayId)
                                return@withTimeout
                            }
                            if (isExpectedStepMismatch(expectedStepIndex, interaction.stepIndex)) {
                                notifyStepChangedReviewRequired(
                                    liveMgr = liveMgr,
                                    title = snap.title.orEmpty(),
                                    cascadeId = cascadeId,
                                    gatewayId = gatewayId,
                                    totalSteps = snap.totalSteps,
                                    actualStepIndex = interaction.stepIndex
                                )
                                return@withTimeout
                            }
                            val questionCount = interaction.questions?.size ?: 0
                            if (!canQuickReplyAskQuestion(interaction.type, questionCount)) {
                                val reviewLink = AntigravityMessagingService.appendGatewayQueryParam(
                                    "antigravity://cascade/$cascadeId?action=review&step=${interaction.stepIndex}",
                                    gatewayId
                                )
                                liveMgr.notifyAlert(
                                    title = "⚠️ Antigravity 需要审批".loc,
                                    body = "请打开 App 查看完整详情并确认".loc,
                                    deeplink = reviewLink,
                                    isAction = true,
                                    cascadeId = cascadeId,
                                    isHighRisk = false,
                                    soundCategory = AlertSoundCategory.ACTION,
                                    expectedStepIndex = interaction.stepIndex,
                                    gatewayId = gatewayId
                                )
                                return@withTimeout
                            }
                            val responses = if (questionCount == 1) {
                                listOf(
                                    QuestionResponse(
                                        questionIndex = 0,
                                        selectedOptionIds = emptyList(),
                                        writeInResponse = replyText,
                                        skipped = false
                                    )
                                )
                            } else {
                                null
                            }
                            val submitRes = if (targetCtx != null) {
                                apiClient.submitInteraction(
                                    cascadeId = cascadeId,
                                    sourceCascadeId = interaction.sourceCascadeId,
                                    trajectoryId = interaction.trajectoryId,
                                    stepIndex = interaction.stepIndex,
                                    type = interaction.type,
                                    optionId = "__write_in__",
                                    scope = 1,
                                    allow = true,
                                    writeInResponse = replyText,
                                    skipped = false,
                                    target = interaction.target,
                                    questionResponses = responses,
                                    expectedStepIndex = expectedStepIndex,
                                    source = "android_notif_reply",
                                    context = targetCtx
                                )
                            } else {
                                apiClient.submitInteraction(
                                    cascadeId = cascadeId,
                                    sourceCascadeId = interaction.sourceCascadeId,
                                    trajectoryId = interaction.trajectoryId,
                                    stepIndex = interaction.stepIndex,
                                    type = interaction.type,
                                    optionId = "__write_in__",
                                    scope = 1,
                                    allow = true,
                                    writeInResponse = replyText,
                                    skipped = false,
                                    target = interaction.target,
                                    questionResponses = responses,
                                    expectedStepIndex = expectedStepIndex,
                                    source = "android_notif_reply"
                                )
                            }
                            if (submitRes.isSuccess) {
                                AppReviewManager.recordBackgroundDelight(
                                    moment = ReviewBackgroundDelightMoment.REMOTE_QUICK_APPROVAL,
                                    cascadeId = cascadeId,
                                    context = appContext,
                                    prefs = prefs
                                )
                                AntigravityMessagingService.dismissAlertNotification(appContext, cascadeId, gatewayId)
                                liveMgr.startOrUpdateActivity(
                                    title = snap.title.orEmpty(),
                                    cascadeId = cascadeId,
                                    status = "RUNNING",
                                    stepCount = snap.totalSteps.coerceAtLeast(1),
                                    latestAction = "已回复，继续执行中...".loc,
                                    hasPendingAction = false,
                                    isOptimisticStart = false,
                                    baselineStepCount = snap.totalSteps
                                )
                            } else {
                                AppReviewManager.recordFriction()
                                val reviewLink = AntigravityMessagingService.appendGatewayQueryParam(
                                    "antigravity://cascade/$cascadeId?action=review&step=${interaction.stepIndex}",
                                    gatewayId
                                )
                                liveMgr.notifyAlert(
                                    title = "锁屏回复失败".loc,
                                    body = "请打开 App 确认当前操作".loc,
                                    deeplink = reviewLink,
                                    isAction = true,
                                    cascadeId = cascadeId,
                                    isHighRisk = false,
                                    soundCategory = AlertSoundCategory.ACTION,
                                    expectedStepIndex = interaction.stepIndex,
                                    gatewayId = gatewayId
                                )
                            }
                        }
                    }
                }
            } catch (te: TimeoutCancellationException) {
                AppReviewManager.recordFriction()
                Log.w("NotifAction", "Notification action $action timed out before BroadcastReceiver ANR window")
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                AppReviewManager.recordFriction()
                Log.w("NotifAction", "Notification action $action failed: ${e.message}")
            } finally {
                pendingResult.finish()
            }
        }
    }

    private fun notifyStepChangedReviewRequired(
        liveMgr: LiveActivityNotificationManager,
        title: String,
        cascadeId: String,
        gatewayId: String?,
        totalSteps: Int,
        actualStepIndex: Int?
    ) {
        val promptMsg = "审批内容已更新，请重新确认".loc
        val validStepIndex = actualStepIndex?.takeIf { it >= 0 }
        liveMgr.startOrUpdateActivity(
            title = title,
            cascadeId = cascadeId,
            status = "WAITING_APPROVAL",
            stepCount = totalSteps.coerceAtLeast(1),
            latestAction = promptMsg,
            hasPendingAction = true,
            isOptimisticStart = false,
            baselineStepCount = totalSteps,
            isHighRiskAction = true,
            pendingStepIndex = validStepIndex ?: UNSET_STEP_INDEX
        )
        val baseReviewLink = if (validStepIndex != null) {
            "antigravity://cascade/$cascadeId?action=review&step=$validStepIndex"
        } else {
            "antigravity://cascade/$cascadeId?action=review"
        }
        val reviewLink = AntigravityMessagingService.appendGatewayQueryParam(
            baseReviewLink,
            gatewayId
        )
        liveMgr.notifyAlert(
            title = "⚠️ Antigravity 需要审批".loc,
            body = promptMsg,
            deeplink = reviewLink,
            isAction = true,
            cascadeId = cascadeId,
            isHighRisk = true,
            soundCategory = AlertSoundCategory.ACTION,
            expectedStepIndex = validStepIndex,
            gatewayId = gatewayId
        )
    }

    private fun reconcileStaleActivity(
        appContext: Context,
        liveMgr: LiveActivityNotificationManager,
        cascadeId: String,
        gatewayId: String?,
        snap: com.antigravity.mobile.data.model.StreamUpdatePayload
    ) {
        AntigravityMessagingService.dismissAlertNotification(appContext, cascadeId, gatewayId)
        val isStillRunning = LiveActivityStatusHelper.isStatusRunning(snap.status) || !snap.runningTasks.isNullOrEmpty()
        if (isStillRunning) {
            liveMgr.startOrUpdateActivity(
                title = snap.title.orEmpty(),
                cascadeId = cascadeId,
                status = "RUNNING",
                stepCount = snap.totalSteps.coerceAtLeast(1),
                latestAction = "已在其他设备处理，继续执行中".loc,
                hasPendingAction = false,
                isOptimisticStart = false,
                baselineStepCount = snap.totalSteps
            )
        } else {
            val upper = snap.status.uppercase()
            val finalStatus = when {
                snap.hasError || LiveActivityStatusHelper.isStatusError(snap.status) -> "FAILED"
                upper.contains("CANCEL") -> "CANCELLED"
                else -> "COMPLETED"
            }
            liveMgr.endActivity(cascadeId = cascadeId, finalStatus = finalStatus, title = snap.title)
        }
    }

    companion object {
        private const val BROADCAST_ACTION_TIMEOUT_MS = 8_500L
        const val ACTION_APPROVE = "com.antigravity.mobile.ACTION_APPROVE_AGENT"
        const val ACTION_REJECT = "com.antigravity.mobile.ACTION_REJECT_AGENT"
        const val ACTION_STOP = "com.antigravity.mobile.ACTION_STOP_AGENT"
        const val ACTION_REPLY_QUESTION = "com.antigravity.mobile.ACTION_REPLY_QUESTION"
        const val ACTION_COMPACT_NOW = "com.antigravity.mobile.ACTION_COMPACT_NOW"
        const val KEY_TEXT_REPLY = "key_text_reply"
        const val EXTRA_CASCADE_ID = "extra_cascade_id"
        const val EXTRA_ALERT_NOTIFICATION_ID = "extra_alert_notification_id"
        const val EXTRA_GATEWAY_ID = "extra_gateway_id"
        const val EXTRA_EXPECTED_STEP_INDEX = "extra_expected_step_index"
        const val UNSET_STEP_INDEX = -1

        /**
         * Returns true when a pending interaction is a single-question `ask_question` that can
         * safely accept a free-text reply from a notification RemoteInput action.
         */
        internal fun canQuickReplyAskQuestion(kind: String?, questionCount: Int): Boolean {
            return kind?.trim()?.equals("ask_question", ignoreCase = true) == true && questionCount <= 1
        }

        /**
         * Returns true when a pending interaction requires in-app review (multi-choice questions,
         * dynamic workflow script review, or MCP form elicitation) and therefore must never
         * expose or execute lock-screen quick Allow actions.
         */
        internal fun requiresInAppReview(kind: String?, hasQuestions: Boolean = false): Boolean {
            if (hasQuestions) return true
            return when (kind?.trim()?.lowercase()) {
                "ask_question", "workflow_approval", "elicitation" -> true
                else -> false
            }
        }

        /**
         * Returns true when a pending interaction has no binary Reject/Deny semantics
         * (e.g. ask_question / elicitation) and must not be silently cancelled/skipped
         * from a notification shade Reject action.
         */
        internal fun shouldBlockBackgroundReject(kind: String?, hasQuestions: Boolean = false): Boolean {
            if (hasQuestions) return true
            return when (kind?.trim()?.lowercase()) {
                "ask_question", "elicitation" -> true
                else -> false
            }
        }

        /**
         * Returns true when a notification action was bound to a specific [expectedStepIndex]
         * (`>= 0`) and the gateway's current pending interaction has advanced to a different step.
         */
        internal fun isExpectedStepMismatch(expectedStepIndex: Int?, actualStepIndex: Int): Boolean {
            return expectedStepIndex != null && expectedStepIndex >= 0 && actualStepIndex != expectedStepIndex
        }

        /**
         * Returns true when a notification action was bound to a specific pending interaction step
         * (`>= 0`), so it must not fall through to approving or dismissing a subsequent plan-proceed
         * (`canProceed`) state after that interaction has already resolved.
         */
        internal fun shouldBlockProceedFallthrough(expectedStepIndex: Int?): Boolean {
            return expectedStepIndex != null && expectedStepIndex >= 0
        }

        /**
         * Builds a notification action requiring device unlock (Android 12+ / API 31+) before
         * dispatching sensitive background actions such as Approve, Reject, or Stop.
         */
        fun buildAuthenticatedAction(
            title: CharSequence,
            pendingIntent: PendingIntent?
        ): NotificationCompat.Action {
            return NotificationCompat.Action.Builder(0, title, pendingIntent)
                .setAuthenticationRequired(true)
                .build()
        }

        /**
         * Builds a platform [Notification.Action] for Android 16+ [Notification.Builder]
         * promoted Live Updates, preserving the exact same lock-screen authentication guard
         * as [buildAuthenticatedAction].
         */
        fun buildPlatformAuthenticatedAction(
            title: CharSequence,
            pendingIntent: PendingIntent?,
            requireAuthentication: Boolean = true
        ): Notification.Action {
            val builder = Notification.Action.Builder(null as Icon?, title, pendingIntent)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                builder.setAuthenticationRequired(requireAuthentication)
            }
            return builder.build()
        }

        fun buildMutableReplyPendingIntent(
            context: Context,
            cascadeId: String,
            alertNotifId: Int = 0,
            gatewayId: String? = null,
            expectedStepIndex: Int? = null
        ): PendingIntent {
            val intent = Intent(context, NotificationActionReceiver::class.java).apply {
                this.action = ACTION_REPLY_QUESTION
                putExtra(EXTRA_CASCADE_ID, cascadeId)
                if (alertNotifId != 0) {
                    putExtra(EXTRA_ALERT_NOTIFICATION_ID, alertNotifId)
                }
                if (!gatewayId.isNullOrBlank()) {
                    putExtra(EXTRA_GATEWAY_ID, gatewayId)
                }
                if (expectedStepIndex != null && expectedStepIndex >= 0) {
                    putExtra(EXTRA_EXPECTED_STEP_INDEX, expectedStepIndex)
                }
            }
            val requestCode = "${gatewayId.orEmpty()}:$cascadeId:$ACTION_REPLY_QUESTION:$alertNotifId".hashCode() and 0x7FFFFFFF
            val mutabilityFlag = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                PendingIntent.FLAG_MUTABLE
            } else {
                0
            }
            return PendingIntent.getBroadcast(
                context,
                requestCode,
                intent,
                PendingIntent.FLAG_UPDATE_CURRENT or mutabilityFlag
            )
        }

        fun buildPendingIntent(
            context: Context,
            action: String,
            cascadeId: String,
            alertNotifId: Int = 0,
            gatewayId: String? = null,
            expectedStepIndex: Int? = null
        ): PendingIntent {
            val intent = Intent(context, NotificationActionReceiver::class.java).apply {
                this.action = action
                putExtra(EXTRA_CASCADE_ID, cascadeId)
                if (alertNotifId != 0) {
                    putExtra(EXTRA_ALERT_NOTIFICATION_ID, alertNotifId)
                }
                if (!gatewayId.isNullOrBlank()) {
                    putExtra(EXTRA_GATEWAY_ID, gatewayId)
                }
                if (expectedStepIndex != null && expectedStepIndex >= 0) {
                    putExtra(EXTRA_EXPECTED_STEP_INDEX, expectedStepIndex)
                }
            }
            val requestCode = "${gatewayId.orEmpty()}:$cascadeId:$action:$alertNotifId".hashCode() and 0x7FFFFFFF
            return PendingIntent.getBroadcast(
                context,
                requestCode,
                intent,
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
            )
        }
    }
}
