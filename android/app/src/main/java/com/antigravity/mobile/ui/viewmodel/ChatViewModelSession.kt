package com.antigravity.mobile.ui.viewmodel

import com.antigravity.mobile.ui.util.loc
import android.net.Uri
import androidx.lifecycle.viewModelScope
import com.antigravity.mobile.data.model.*
import com.antigravity.mobile.data.service.ConnectionManager
import com.antigravity.mobile.data.service.ConnectionStatus
import com.antigravity.mobile.data.service.DemoGateway
import com.antigravity.mobile.data.service.LiveActivityStatusHelper
import com.antigravity.mobile.data.service.dismissAttention
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.util.Locale

internal object PendingOptimisticSendStore {
    data class Record(
        val cascadeId: String,
        val message: GatewayMessageItem,
        val preSendMaxStepIndex: Int,
        val knownServerMessageIds: Set<String>,
        val sentAtMs: Long,
        val isInFlight: Boolean = true,
        val deliveryStatus: MessageDeliveryStatus = MessageDeliveryStatus.SENDING,
        val deliveredAtMs: Long? = null
    )

    private const val RECORD_TTL_MS = 210_000L
    private const val MAX_RECORDS = 32
    private val records = java.util.concurrent.ConcurrentHashMap<String, Record>()

    fun trimExpired(nowMs: Long = System.currentTimeMillis()) {
        for ((k, rec) in records.entries) {
            if (!rec.isInFlight && nowMs - rec.sentAtMs > RECORD_TTL_MS) {
                records.remove(k, rec)
            }
        }
        if (records.size > MAX_RECORDS) {
            val evictable = records.entries
                .filter { !it.value.isInFlight }
                .sortedBy { it.value.sentAtMs }
            val excess = records.size - MAX_RECORDS
            for (entry in evictable.take(excess)) {
                records.remove(entry.key, entry.value)
            }
        }
    }

    fun record(
        cascadeId: String,
        message: GatewayMessageItem,
        preSendMaxStepIndex: Int,
        knownServerMessageIds: Set<String>
    ) {
        if (cascadeId.isBlank()) return
        val nowMs = System.currentTimeMillis()
        trimExpired(nowMs)
        records[cascadeId] = Record(
            cascadeId = cascadeId,
            message = message,
            preSendMaxStepIndex = preSendMaxStepIndex,
            knownServerMessageIds = knownServerMessageIds,
            sentAtMs = nowMs,
            isInFlight = true,
            deliveryStatus = MessageDeliveryStatus.SENDING,
            deliveredAtMs = null
        )
    }

    fun markDispatched(cascadeId: String, messageId: String) {
        if (cascadeId.isBlank()) return
        val existing = records[cascadeId] ?: return
        if (existing.message.id == messageId) {
            records[cascadeId] = existing.copy(
                isInFlight = false,
                deliveryStatus = MessageDeliveryStatus.DELIVERED,
                deliveredAtMs = existing.deliveredAtMs ?: System.currentTimeMillis()
            )
        }
    }

    fun markConfirming(cascadeId: String, messageId: String) {
        if (cascadeId.isBlank()) return
        val existing = records[cascadeId] ?: return
        if (existing.message.id == messageId) {
            records[cascadeId] = existing.copy(
                isInFlight = false,
                deliveryStatus = MessageDeliveryStatus.CONFIRMING
            )
        }
    }

    fun activeRecord(cascadeId: String, nowMs: Long = System.currentTimeMillis()): Record? {
        if (cascadeId.isBlank()) return null
        val rec = records[cascadeId] ?: return null
        if (!rec.isInFlight && nowMs - rec.sentAtMs > RECORD_TTL_MS) {
            records.remove(cascadeId, rec)
            return null
        }
        return rec
    }

    fun clear(cascadeId: String, messageId: String? = null) {
        if (cascadeId.isBlank()) return
        if (messageId != null && records[cascadeId]?.message?.id != messageId) return
        records.remove(cascadeId)
    }

    fun clearAll() {
        records.clear()
    }
}

internal fun ChatViewModel.rehydratePendingOptimisticSendIfNeeded(cascadeId: String) {
    if (cascadeId.isBlank() || cascadeId.startsWith("local_draft_") || cascadeId.startsWith("draft_")) return
    val rec = PendingOptimisticSendStore.activeRecord(cascadeId) ?: return
    val state = _uiState.value
    val nonOpt = state.messages.filterNot { isOptimisticMessageId(it.id) }
    val confirmedMsg = nonOpt.lastOrNull { msg ->
        if (!msg.isUser) return@lastOrNull false
        val optClientId = rec.message.clientMessageId
        if (!optClientId.isNullOrEmpty() && msg.clientMessageId == optClientId) return@lastOrNull true
        if (!rec.knownServerMessageIds.contains(msg.id)) {
            val stepIdx = msg.stepIndex ?: extractStepIndex(msg.id)
            if (stepIdx != null && rec.preSendMaxStepIndex >= 0) return@lastOrNull stepIdx > rec.preSendMaxStepIndex
            return@lastOrNull true
        }
        false
    }
    if (confirmedMsg != null) {
        val elapsed = System.currentTimeMillis() - (rec.deliveredAtMs ?: rec.sentAtMs)
        val holdMs = (3500L - elapsed).coerceAtLeast(1600L)
        setMessageDeliveryStatus(null, listOf(rec.message.id))
        setMessageDeliveryStatus(MessageDeliveryStatus.DELIVERED, deliveryKeysFor(confirmedMsg), autoClearAfterMs = holdMs)
        PendingOptimisticSendStore.clear(cascadeId, rec.message.id)
        return
    }
    pendingOptimisticMessageId = rec.message.id
    preSendMaxStepIndex = rec.preSendMaxStepIndex
    knownServerMessageIds = rec.knownServerMessageIds
    lastLocalSendAtMs = rec.sentAtMs
    awaitingStartedAtMs = rec.sentAtMs
    val isActiveRun = rec.deliveryStatus != MessageDeliveryStatus.CONFIRMING
    setMessageDeliveryStatus(rec.deliveryStatus, deliveryKeysFor(rec.message))
    val refreshedState = _uiState.value
    if (refreshedState.messages.none { it.id == rec.message.id }) {
        _uiState.value = refreshedState.copy(
            messages = refreshedState.messages + rec.message,
            isRunning = isActiveRun,
            isAwaitingResponse = isActiveRun,
            isShowingCachedMessages = false,
            isEntryCacheKnownStale = false,
            isSyncingLive = false,
            isLatestMessageError = false
        )
    } else if (refreshedState.isSyncingLive || refreshedState.isShowingCachedMessages || refreshedState.isEntryCacheKnownStale) {
        _uiState.value = refreshedState.copy(
            isShowingCachedMessages = false,
            isEntryCacheKnownStale = false,
            isSyncingLive = false
        )
    }
}

internal fun ChatViewModel.saveSessionToCache() {
    val state = _uiState.value
    val cid = state.cascadeId
    if (cid.isBlank() || cid.startsWith("local_draft_")) return
    val cm = cacheManager ?: return

    val toCache = state.messages.filterNot { isOptimisticMessageId(it.id) }
    val statusString = when {
        state.isLatestMessageError -> "CASCADE_RUN_STATUS_ERROR"
        state.isRunning -> "CASCADE_RUN_STATUS_RUNNING"
        else -> "CASCADE_RUN_STATUS_IDLE"
    }

    val session = CachedChatSession(
        cascadeId = cid,
        status = statusString,
        duration = state.duration,
        stepCount = if (state.stepCount > 0) state.stepCount else maxOf(0, state.messages.count { !it.isUser && !it.isTools && !it.isSubagent }),
        totalTools = state.totalTools,
        hasMore = state.hasMore,
        nextOffset = state.nextOffset,
        messages = toCache,
        turnOutline = state.turnOutline.takeIf { it.isNotEmpty() },
        title = state.title.takeIf { it.isNotBlank() && it != "会话详情".loc && it != "未命名会话".loc },
        workspaceName = state.workspaceName.takeIf { it.isNotBlank() && it != "Chat" },
        cascadeConfigRaw = state.cascadeConfigRaw,
        canProceed = state.canProceed,
        proceedArtifactUri = state.proceedArtifactUri,
        pendingInteraction = state.pendingInteraction,
        queuedMessages = state.queuedMessages,
        scheduledMessages = state.scheduledMessages.takeIf { it.isNotEmpty() },
        runningTasks = state.runningTasks,
        subagents = state.subagents,
        contextMeter = state.contextMeter,
        activeFocus = state.activeFocus,
        activeFocusStartedAt = state.activeFocusStartedAt,
        activePlan = state.activePlan,
        swarmBrief = state.swarmBrief,
        hasGitChanges = state.hasGitChanges,
        hasUncommittedFiles = state.hasUncommittedFiles,
        gitChipLabel = state.gitChipLabel,
        hasSessionChanges = state.hasSessionChanges,
        activeModel = state.activeModel,
        activeModelName = state.activeModelName,
        startedAt = state.startedAt,
        branchOrigin = state.branchOrigin,
        sideQuestions = state.sideQuestions.takeIf { it.isNotEmpty() },
        historyEpoch = state.historyEpoch
    )
    cm.saveSession(session)
}

internal fun ChatViewModel.currentConversationItem(): ConversationItem? {
    val state = _uiState.value
    if (state.cascadeId.isBlank()) return null
    if (state.cascadeId.startsWith("local_draft_")) {
        val draft = prefs?.getLocalDraftSession(state.cascadeId)
        val draftText = prefs?.getDraftText(state.cascadeId).orEmpty().ifBlank { _inputText.value }
        val hasImages = prefs?.hasDraftImages(state.cascadeId) == true || state.selectedImages.isNotEmpty()
        val hasFiles = prefs?.hasDraftFiles(state.cascadeId) == true || state.selectedFiles.isNotEmpty()
        if (draftText.isBlank() && !hasImages && !hasFiles) return null
        val sessionToUse = draft ?: currentDraftProject?.let {
            LocalDraftSession(id = state.cascadeId, project = it, draftText = draftText)
        }
        return sessionToUse?.copy(draftText = draftText)?.toConversationItem(
            hasImages = hasImages,
            isPinned = prefs?.isPinned(state.cascadeId) == true,
            hasFiles = hasFiles
        )
    }
    val hasRunningTasks = state.runningTasks.hasBlockingTasks
    val hasRunningSubagents = state.hasRunningSubagents || state.subagents.any { it.isRunning }
    val swarm = state.swarmBrief
    val hasSwarm = swarm?.active == true
    val swarmWorkingCount = if (hasSwarm) swarm.workingCount.coerceAtLeast(0) else 0
    val swarmTotalMembers = if (hasSwarm) swarm.totalMembers.coerceAtLeast(0) else 0
    val isWorking = state.isRunning ||
        state.isAwaitingResponse ||
        hasRunningTasks ||
        hasRunningSubagents ||
        swarmWorkingCount > 0
    val scheduledList = state.scheduledMessages
    val scheduledErrors = scheduledList.filter { it.isError }
    val scheduledErrorCount = scheduledErrors.size
    val primaryScheduledError = scheduledErrors.firstOrNull { it.isMissed } ?: scheduledErrors.firstOrNull()
    val scheduledNextAtMs = scheduledList.filter { !it.isError && it.deliverAtMs > 0L }.minOfOrNull { it.deliverAtMs }
    val status = when {
        state.pendingInteraction != null || state.canProceed -> ConversationStatus.ACTION
        isWorking -> ConversationStatus.RUNNING
        state.isLatestMessageError || scheduledErrorCount > 0 -> ConversationStatus.ERROR
        else -> ConversationStatus.IDLE
    }
    val actionKind = when {
        state.pendingInteraction != null -> {
            val interactionType = state.pendingInteraction.type.trim().lowercase(Locale.US)
            if (interactionType.contains("question") ||
                interactionType.contains("ask") ||
                interactionType.contains("elicitation") ||
                !state.pendingInteraction.questions.isNullOrEmpty()
            ) {
                "question"
            } else {
                "approval"
            }
        }
        state.canProceed -> "proceed"
        else -> null
    }
    val stepCount = maxOf(0, state.messages.count { !it.isUser && !it.isTools && !it.isSubagent })
    val wsName = state.workspaceName.takeIf { it.isNotBlank() && it != "Chat" }
        ?: state.workspaceFolder?.trimEnd('/')?.substringAfterLast('/')?.takeIf { it.isNotBlank() }
        ?: "Chat"

    val title = when {
        state.title.isNotBlank() && state.title != "会话详情".loc && state.title != "未命名会话".loc && !state.title.startsWith("会话 ".loc) ->
            state.title
        wsName != "Chat" -> wsName
        else -> "新对话".loc
    }

    return ConversationItem(
        id = state.cascadeId,
        title = title,
        status = status,
        stepCount = stepCount,
        workspaceName = wsName,
        lastModifiedTime = currentLastModifiedTime,
        isSubagent = false,
        isUnread = false,
        hasRunningTasks = hasRunningTasks,
        hasRunningSubagents = hasRunningSubagents,
        hasSwarm = hasSwarm,
        swarmWorkingCount = swarmWorkingCount,
        swarmTotalMembers = swarmTotalMembers,
        isSideQuestion = state.branchOrigin?.isSideQuestion == true,
        branchParentId = state.branchOrigin?.parentCascadeId?.takeIf { it.isNotBlank() },
        branchParentTitle = state.branchOrigin?.parentTitle,
        forkStepIndex = state.branchOrigin?.forkStepIndex,
        actionKind = actionKind,
        scheduledCount = scheduledList.size,
        scheduledNextAtMs = scheduledNextAtMs,
        scheduledErrorCount = scheduledErrorCount,
        scheduledErrorKind = primaryScheduledError?.status,
        scheduledErrorMessage = primaryScheduledError?.lastError?.trim()?.takeIf { it.isNotEmpty() }
    )
}

internal fun ChatViewModel.notifyConversationUpdated() {
    currentConversationItem()?.let { item ->
        onConversationUpdated?.invoke(item)
    }
}

internal fun ChatViewModel.clearBackgroundStateWithoutReconnect() {
    isAppInBackground = false
    backgroundDisconnectJob?.cancel()
    backgroundDisconnectJob = null
    foregroundResumeJob?.cancel()
    foregroundResumeJob = null
}

internal fun ChatViewModel.cancelActiveLoadMessages(expectedCascadeId: String? = null) {
    val state = _uiState.value
    if (!expectedCascadeId.isNullOrBlank() && state.cascadeId != expectedCascadeId) {
        return
    }
    sessionGeneration++
    fetchJob?.cancel()
    fetchJob = null
    refreshJob?.cancel()
    refreshJob = null
    coldSessionLoadJob?.cancel()
    coldSessionLoadJob = null
    _isRefreshing.value = false
    if (state.isLoading || state.isSyncingLive || state.isRetryingSync) {
        _uiState.update { cur ->
            if (!expectedCascadeId.isNullOrBlank() && cur.cascadeId != expectedCascadeId) {
                cur
            } else if (cur.isLoading || cur.isSyncingLive || cur.isRetryingSync) {
                cur.copy(isLoading = false, isSyncingLive = false, isRetryingSync = false)
            } else {
                cur
            }
        }
    }
}

/**
 * P3: When popping back / unmounting a chat whose initial messages have not arrived yet
 * and no optimistic/queued send is active, cancel the in-flight fetch immediately so
 * re-entering the same or another chat does not hang behind stale network work.
 */
internal fun ChatViewModel.cancelStaleFetchOnRoutePopIfEmpty(expectedCascadeId: String? = null) {
    val state = _uiState.value
    if (!expectedCascadeId.isNullOrBlank() && state.cascadeId != expectedCascadeId) {
        return
    }
    if (state.messages.isEmpty() && !state.hasActiveSendDelivery) {
        cancelActiveLoadMessages(expectedCascadeId = expectedCascadeId)
    }
}

internal fun ChatViewModel.detachActiveStreamForRouteExit(expectedCascadeId: String? = null) {
    if (!expectedCascadeId.isNullOrBlank() && _uiState.value.cascadeId != expectedCascadeId) {
        return
    }
    isStreamDetached = true
    clearBackgroundStateWithoutReconnect()
    cancelActiveLoadMessages(expectedCascadeId = expectedCascadeId)
    stopRunningFallbackPolling()
    wsJob?.cancel()
    wsJob = null
    wsClient.disconnect(intentional = true)
    wsClient.lastConnectedRouteKey = null
}

internal fun ChatViewModel.resetSession() {
    sessionGeneration++
    isStreamDetached = false
    clearBackgroundStateWithoutReconnect()
    fetchJob?.cancel()
    fetchJob = null
    refreshJob?.cancel()
    refreshJob = null
    _isRefreshing.value = false
    runningFallbackPollJob?.cancel()
    runningFallbackPollJob = null
    undoPreviewJob?.cancel()
    undoPreviewJob = null
    cancelTransientSessionJobs()
    cancelDocumentDownload()
    fileUploadJobs.values.forEach { it.cancel() }
    fileUploadJobs.clear()
    inFlightQueueUploadJobs.values.forEach { it.cancel() }
    inFlightQueueUploadJobs.clear()
    wsJob?.cancel()
    wsJob = null
    wsClient.disconnect()
    wsClient.lastConnectedRouteKey = null
    pendingOptimisticMessageId = null
    knownServerMessageIds = emptySet()
    preSendMaxStepIndex = -1
    lastLocalSendAtMs = 0L
    awaitingStartedAtMs = 0L
    revertedStepFloor = null
    revertedStepFloorUntilMs = 0L
    hasObservedServerRunningForAwaiting = false
    pendingOptimisticQueueItems.clear()
    deletedQueueTombstones.clear()
    inFlightDeletingQueueIds.clear()
    stoppedTaskKeys.clear()
    currentDraftProject = null
    draftSwitchProjectsFetchJob?.cancel()
    draftSwitchProjectsFetchJob = null
    _draftSwitchProjects.value = emptyList()
    _isLoadingDraftSwitchProjects.value = false
    lastDraftSwitchProjectsFetchAtMs = 0L
    lastDraftSwitchProjectsFetchEpoch = -1L
    currentLastModifiedTime = null
    hasUserManuallySelectedModel = false
    hasResolvedSessionModel = false
    draftSyncManager?.setActiveComposer(null)
    _inputText.value = ""
    _uiState.value = ChatUiState(activeModel = favoriteModel1)
    refreshActiveDraftConflict()
}

private fun buildRestoredDraftImages(
    bytesList: List<ByteArray>,
    metas: List<PersistedDraftImageMeta>
): List<AttachmentImage> = bytesList.mapIndexed { idx, bytes ->
    val meta = metas.getOrNull(idx)
    val attId = meta?.attachmentId?.trim()?.takeIf { it.isNotEmpty() }
    AttachmentImage(
        id = attId?.let { "remote_$it" } ?: java.util.UUID.randomUUID().toString(),
        uri = Uri.EMPTY,
        bitmap = null,
        byteArray = bytes,
        mimeType = meta?.mimeType?.takeIf { it.isNotBlank() } ?: "image/jpeg",
        attachmentId = attId,
        sha256 = meta?.sha256.orEmpty(),
        filename = meta?.filename.orEmpty(),
        gatewayPath = meta?.gatewayPath.orEmpty(),
        sizeBytes = meta?.sizeBytes?.takeIf { it > 0L } ?: bytes.size.toLong(),
        estimatedTokens = meta?.estimatedTokens ?: 0,
        isThumbOnly = meta?.isThumbOnly ?: false
    )
}

private fun ChatViewModel.buildStateFromCachedSession(
    cascadeId: String,
    cached: CachedChatSession,
    initialTitle: String?,
    defaultTitle: String,
    resolvedWs: String,
    isDraft: Boolean,
    attachments: List<AttachmentImage>,
    isScheduledTask: Boolean = false
): ChatUiState {
    val healed = sanitizeMessageOrder(cached.messages)
    if (healed.size != cached.messages.size) {
        cacheManager?.saveSession(cached.copy(messages = healed))
    }
    val hasEarliest = healed.any { (it.stepIndex ?: extractStepIndex(it.id)) == 0 }
    val hasMore = if (hasEarliest) false else cached.hasMore
    val nextOffset = if (hasEarliest) 0 else cached.nextOffset
    val isRunning = cached.status.equals("CASCADE_RUN_STATUS_RUNNING", ignoreCase = true) || cached.status.equals("RUNNING", ignoreCase = true)
    val resolvedTitle = cached.title?.takeIf { it.isNotBlank() && it != "未命名会话".loc && it != "会话详情".loc }
        ?: initialTitle?.takeIf { it.isNotBlank() }
        ?: defaultTitle

    return ChatUiState(
        cascadeId = cascadeId,
        title = resolvedTitle,
        workspaceName = cached.workspaceName?.takeIf { it.isNotBlank() } ?: resolvedWs,
        messages = healed,
        runningTasks = cached.runningTasks ?: emptyList(),
        subagents = cached.subagents ?: emptyList(),
        hasRunningSubagents = cached.subagents.orEmpty().any { it.isRunning },
        contextMeter = cached.contextMeter,
        activeFocus = cached.activeFocus,
        activeFocusStartedAt = cached.activeFocusStartedAt,
        activePlan = cached.activePlan,
        swarmBrief = cached.swarmBrief,
        hasGitChanges = cached.hasGitChanges ?: false,
        hasUncommittedFiles = cached.hasUncommittedFiles ?: false,
        gitChipLabel = cached.gitChipLabel?.takeIf { it.isNotBlank() } ?: "Commit",
        hasSessionChanges = cached.hasSessionChanges ?: false,
        queuedMessages = (cached.queuedMessages ?: emptyList()).filter { isUserQueuedItem(it) },
        scheduledMessages = ScheduledPromptItem.sortItems(cached.scheduledMessages.orEmpty()),
        isLoading = false,
        isNewConversation = false,
        isScheduledTask = isScheduledTask || healed.any { it.isScheduledTask },
        isRunning = isRunning,
        isAwaitingResponse = false,
        selectedImages = attachments,
        canProceed = cached.canProceed ?: false,
        proceedArtifactUri = cached.proceedArtifactUri,
        pendingInteraction = cached.pendingInteraction,
        activeModel = run {
            val catalog = currentModelCatalog
            val cachedModel = cached.activeModel?.takeIf { it.isNotBlank() }
            if (cachedModel != null) {
                ModelDefaults.resolveActive(cachedModel, favoriteModel1, favoriteModel1, favoriteModel2, catalog = catalog)
            } else if (!isDraft) {
                val desktop = catalog?.desktopActiveModel?.takeIf { it.isNotBlank() }
                ModelDefaults.resolveActive(desktop, favoriteModel1, favoriteModel1, favoriteModel2, catalog = catalog)
            } else {
                ModelDefaults.validatedActive(favoriteModel1, favoriteModel1, catalog)
            }
        },
        activeModelName = run {
            val catalog = currentModelCatalog
            val rawSource = cached.activeModel?.takeIf { it.isNotBlank() }
                ?: if (!isDraft) catalog?.desktopActiveModel?.takeIf { it.isNotBlank() } else null
            val resolved = ModelDefaults.resolveActive(rawSource, favoriteModel1, favoriteModel1, favoriteModel2, catalog = catalog)
            val downgraded = rawSource != null && !resolved.equals(rawSource, ignoreCase = true)
            if (downgraded) {
                null
            } else if (!cached.activeModel.isNullOrBlank()) {
                cached.activeModelName ?: _uiState.value.activeModelName
            } else if (!isDraft && !catalog?.desktopActiveModel.isNullOrBlank()) {
                catalog?.desktopActiveModelName ?: _uiState.value.activeModelName
            } else {
                cached.activeModelName ?: _uiState.value.activeModelName
            }
        },
        startedAt = cached.startedAt ?: _uiState.value.startedAt,
        errorMessage = null,
        isLatestMessageError = cached.status.equals("CASCADE_RUN_STATUS_ERROR", ignoreCase = true) || cached.status.equals("ERROR", ignoreCase = true),
        hasMore = hasMore,
        nextOffset = nextOffset,
        historyEpoch = cached.historyEpoch,
        turnOutline = cached.turnOutline.orEmpty(),
        stepCount = cached.stepCount,
        totalTools = cached.totalTools,
        duration = cached.duration,
        cascadeConfigRaw = cached.cascadeConfigRaw,
        branchOrigin = cached.branchOrigin,
        sideQuestions = cached.sideQuestions.orEmpty()
    )
}

internal fun ChatViewModel.prepareSession(
    cascadeId: String,
    initialTitle: String? = null,
    isNewConversation: Boolean = false,
    workspaceName: String? = null,
    isUnread: Boolean = false,
    conversationStatus: ConversationStatus? = null,
    draftProject: ProjectItem? = null,
    lastModifiedTime: String? = null,
    isScheduledTask: Boolean = false,
    expectedStepCount: Int = 0
) {
    com.antigravity.mobile.data.service.ApiClient.currentCascadeId = cascadeId
    this.currentLastModifiedTime = lastModifiedTime
    this.isUnreadOnEntry = isUnread
    this.initialConversationStatus = conversationStatus
    this.expectedStepCountOnEntry = expectedStepCount
    this.hasDeliveredFirstLiveSyncTick = false
    val isDraftEntry = cascadeId.isBlank() || cascadeId.startsWith("local_draft_") || cascadeId.startsWith("draft_")
    val localViewed = if (!isDraftEntry) (prefs?.getLastViewTime(cascadeId) ?: 0L) else 0L
    this.localViewTimeOnEntry = localViewed
    this.hasVisitedLocallyOnEntry = localViewed > 0L
    this.initialBookmarkOnEntry = if (!isDraftEntry) ChatScrollBookmarkStore.get(cascadeId) else null

    sessionGeneration++
    val startGen = sessionGeneration
    isStreamDetached = false
    clearBackgroundStateWithoutReconnect()
    fetchJob?.cancel()
    fetchJob = null
    refreshJob?.cancel()
    refreshJob = null
    _isRefreshing.value = false
    runningFallbackPollJob?.cancel()
    runningFallbackPollJob = null
    undoPreviewJob?.cancel()
    undoPreviewJob = null
    cancelTransientSessionJobs()
    cancelDocumentDownload()
    wsJob?.cancel()
    wsJob = null
    wsClient.disconnect()
    wsClient.lastConnectedRouteKey = null
    pendingOptimisticMessageId = null
    knownServerMessageIds = emptySet()
    preSendMaxStepIndex = -1
    lastLocalSendAtMs = 0L
    awaitingStartedAtMs = 0L
    revertedStepFloor = null
    revertedStepFloorUntilMs = 0L
    hasObservedServerRunningForAwaiting = false
    pendingOptimisticQueueItems.clear()
    deletedQueueTombstones.clear()
    inFlightDeletingQueueIds.clear()
    stoppedTaskKeys.clear()
    hasUserManuallySelectedModel = false
    hasResolvedSessionModel = false

    val isDraft = cascadeId.isBlank() || cascadeId.startsWith("local_draft_") || cascadeId.startsWith("draft_")
    val localDraftSession = if (isDraft) prefs?.getLocalDraftSession(cascadeId) else null
    val resolvedDraftProject = draftProject ?: localDraftSession?.project
    this.currentDraftProject = resolvedDraftProject
    this.materializedProject = null
    this.lastAttentionRev = 0L
    this.attentionDismissInFlightCount = 0
    this.slashCommandsLoadedScopeKey = ""
    this.slashCommandsInFlightScopeKey = ""

    val resolvedWs = workspaceName?.takeIf { it.isNotBlank() }
        ?: (if (resolvedDraftProject?.isPureChat == true) "Chat" else resolvedDraftProject?.name.orEmpty())
    val defaultTitle = if (isDraft) {
        when {
            resolvedDraftProject?.isCloud == true && resolvedDraftProject.isPureChat -> "云端对话".loc
            resolvedDraftProject != null && !resolvedDraftProject.isPureChat -> resolvedDraftProject.displayName
            resolvedWs.isNotBlank() && resolvedWs != "Chat" -> resolvedWs
            else -> "新对话".loc
        }
    } else {
        "会话 %s".loc(cascadeId)
    }

    // Restore draft text and warm memory images immediately (zero disk I/O on Main)
    val savedDraftText = prefs?.getDraftText(cascadeId).orEmpty().ifBlank { localDraftSession?.draftText.orEmpty() }
    _inputText.value = savedDraftText
    val initialSlashCommands = localDraftSession?.draftSlashCommands.orEmpty()

    val memDraftImages = prefs?.getMemoryDraftImages(cascadeId)
    val savedImageMetas = prefs?.loadDraftImageMetas(cascadeId).orEmpty()
    val attachments = if (!memDraftImages.isNullOrEmpty()) {
        buildRestoredDraftImages(memDraftImages, savedImageMetas)
    } else emptyList()

    // Restore instant memory cache if warm; hydrate cold disk session/images on Dispatchers.IO
    val hasPendingSendOnPrepare = !isDraft && (PendingOptimisticSendStore.activeRecord(cascadeId) != null)
    val memCached = if (!isDraft) cacheManager?.getMemoryCachedSession(cascadeId) else null
    if (memCached != null) {
        if (!memCached.activeModel.isNullOrBlank()) {
            hasResolvedSessionModel = true
        }
        val staleCache = !hasPendingSendOnPrepare && memCached.messages.isNotEmpty() &&
            com.antigravity.mobile.ui.screen.isCachedSnapshotKnownStale(
                expectedStepCount = expectedStepCount,
                cachedStepCount = memCached.stepCount,
                expectedIsRunning = conversationStatus?.isRunning == true,
                cachedIsRunning = LiveActivityStatusHelper.isStatusRunning(memCached.status)
            )
        _uiState.value = buildStateFromCachedSession(
            cascadeId = cascadeId,
            cached = memCached,
            initialTitle = initialTitle,
            defaultTitle = defaultTitle,
            resolvedWs = resolvedWs,
            isDraft = isDraft,
            attachments = attachments,
            isScheduledTask = isScheduledTask
        ).copy(
            isEntryCacheKnownStale = staleCache
        )
    } else {
        _uiState.value = ChatUiState(
            cascadeId = cascadeId,
            title = initialTitle?.takeIf { it.isNotBlank() } ?: defaultTitle,
            workspaceName = resolvedWs,
            draftProject = resolvedDraftProject,
            messages = emptyList(),
            runningTasks = emptyList(),
            queuedMessages = emptyList(),
            isLoading = !isNewConversation && !isDraft,
            isNewConversation = isNewConversation,
            isScheduledTask = isScheduledTask,
            isRunning = false,
            isAwaitingResponse = false,
            selectedImages = attachments,
            selectedSlashCommands = initialSlashCommands,
            canProceed = false,
            proceedArtifactUri = null,
            pendingInteraction = null,
            activeModel = if (!isDraft) {
                val catalog = currentModelCatalog
                val desktop = catalog?.desktopActiveModel?.takeIf { it.isNotBlank() }
                ModelDefaults.resolveActive(desktop, favoriteModel1, favoriteModel1, favoriteModel2, catalog = catalog)
            } else {
                ModelDefaults.validatedActive(favoriteModel1, favoriteModel1, currentModelCatalog)
            },
            activeModelName = run {
                val catalog = currentModelCatalog
                val desktop = if (!isDraft) catalog?.desktopActiveModel?.takeIf { it.isNotBlank() } else null
                if (desktop != null) {
                    val resolved = ModelDefaults.resolveActive(desktop, favoriteModel1, favoriteModel1, favoriteModel2, catalog = catalog)
                    if (resolved.equals(desktop, ignoreCase = true)) catalog?.desktopActiveModelName else null
                } else null
            },
            errorMessage = null,
            isLatestMessageError = false,
            markdownViewerData = null
        )
    }
    if (!isDraft) {
        rehydratePendingOptimisticSendIfNeeded(cascadeId)
    }

    val needsColdSessionLoad = !isDraft && !isNewConversation && memCached == null
    val needsColdDraftImages = memDraftImages == null && cascadeId.isNotBlank()
    draftSyncManager?.setActiveComposer(cascadeId)
    refreshActiveDraftConflict()
    if (needsColdSessionLoad || needsColdDraftImages) {
        coldSessionLoadJob?.cancel()
        coldSessionLoadJob = viewModelScope.launch {
            val (coldSession, coldDraftImgs) = withContext(Dispatchers.IO) {
                val s = if (needsColdSessionLoad) cacheManager?.loadSession(cascadeId) else null
                val imgs = if (needsColdDraftImages) prefs?.loadDraftImages(cascadeId).orEmpty() else emptyList()
                s to imgs
            }
            if (sessionGeneration != startGen || _uiState.value.cascadeId != cascadeId) return@launch
            val resolvedAttachments = if (coldDraftImgs.isNotEmpty() && _uiState.value.selectedImages.isEmpty()) {
                buildRestoredDraftImages(coldDraftImgs, prefs?.loadDraftImageMetas(cascadeId).orEmpty())
            } else {
                _uiState.value.selectedImages
            }
            if (coldSession != null && _uiState.value.messages.all { it.id.startsWith("opt_") || it.id.startsWith("optimistic-") }) {
                if (!coldSession.activeModel.isNullOrBlank()) {
                    hasResolvedSessionModel = true
                }
                val cur = _uiState.value
                val coldStale = !hasDeliveredFirstLiveSyncTick &&
                    !hasPendingSendOnPrepare &&
                    coldSession.messages.isNotEmpty() &&
                    com.antigravity.mobile.ui.screen.isCachedSnapshotKnownStale(
                        expectedStepCount = expectedStepCountOnEntry,
                        cachedStepCount = coldSession.stepCount,
                        expectedIsRunning = initialConversationStatus?.isRunning == true,
                        cachedIsRunning = LiveActivityStatusHelper.isStatusRunning(coldSession.status)
                    )
                _uiState.value = buildStateFromCachedSession(
                    cascadeId = cascadeId,
                    cached = coldSession,
                    initialTitle = initialTitle,
                    defaultTitle = defaultTitle,
                    resolvedWs = resolvedWs,
                    isDraft = isDraft,
                    attachments = resolvedAttachments,
                    isScheduledTask = isScheduledTask
                ).copy(
                    isEntryCacheKnownStale = coldStale,
                    selectedFiles = cur.selectedFiles,
                    selectedSlashCommands = cur.selectedSlashCommands,
                    selectedContextItems = cur.selectedContextItems,
                    pendingOversizedVideos = cur.pendingOversizedVideos,
                    attachmentNotice = cur.attachmentNotice,
                    permissionState = cur.permissionState,
                    localDraftPermissionMode = if (isDraft) cur.localDraftPermissionMode else null
                )
                if (!isDraft) {
                    rehydratePendingOptimisticSendIfNeeded(cascadeId)
                }
            } else if (resolvedAttachments !== _uiState.value.selectedImages) {
                _uiState.update { it.copy(selectedImages = resolvedAttachments) }
            }
        }
    }
}

internal fun ChatViewModel.initSession(
    cascadeId: String,
    initialTitle: String? = null,
    isNewConversation: Boolean = false,
    workspaceName: String? = null,
    isUnread: Boolean = false,
    conversationStatus: ConversationStatus? = null,
    draftProject: ProjectItem? = null,
    expectedStepCount: Int = 0
) {
    val isDifferentSession = _uiState.value.cascadeId != cascadeId
    val isDraft = cascadeId.isBlank() || cascadeId.startsWith("local_draft_") || cascadeId.startsWith("draft_")
    if (isDifferentSession) {
        sessionGeneration++
        this.expectedStepCountOnEntry = expectedStepCount
        this.hasDeliveredFirstLiveSyncTick = false
    } else if (expectedStepCount > 0 && this.expectedStepCountOnEntry <= 0) {
        this.expectedStepCountOnEntry = expectedStepCount
    }
    isStreamDetached = false
    clearBackgroundStateWithoutReconnect()
    if (isDifferentSession) {
        this.isUnreadOnEntry = isUnread
        this.initialConversationStatus = conversationStatus
        val localViewed = if (!isDraft) (prefs?.getLastViewTime(cascadeId) ?: 0L) else 0L
        this.localViewTimeOnEntry = localViewed
        this.hasVisitedLocallyOnEntry = localViewed > 0L
        this.initialBookmarkOnEntry = if (!isDraft) ChatScrollBookmarkStore.get(cascadeId) else null
    } else if (isUnread) {
        this.isUnreadOnEntry = true
    }
    if (!isDraft) {
        liveActivityManager?.dismissAlert(cascadeId)
    }
    val resolvedDraftProject = if (!isDifferentSession && isDraft && this.currentDraftProject != null) {
        this.currentDraftProject
    } else {
        draftProject ?: this.currentDraftProject ?: (if (isDraft) prefs?.getLocalDraftSession(cascadeId)?.project else null)
    }
    this.currentDraftProject = resolvedDraftProject

    val shouldLoad = !isNewConversation && !isDraft
    val fallbackWs = (if (resolvedDraftProject?.isPureChat == true) "Chat" else resolvedDraftProject?.name) ?: _uiState.value.workspaceName
    val resolvedWs = workspaceName?.takeIf { it.isNotBlank() } ?: fallbackWs
    val defaultTitle = if (isDraft) {
        when {
            resolvedDraftProject?.isCloud == true && resolvedDraftProject.isPureChat -> "云端对话".loc
            resolvedDraftProject != null && !resolvedDraftProject.isPureChat -> resolvedDraftProject.displayName
            resolvedWs.isNotBlank() && resolvedWs != "Chat" -> resolvedWs
            else -> "新对话".loc
        }
    } else {
        "会话 %s".loc(cascadeId)
    }

    if (isDifferentSession) {
        fetchJob?.cancel()
        fetchJob = null
        refreshJob?.cancel()
        refreshJob = null
        _isRefreshing.value = false
        runningFallbackPollJob?.cancel()
        runningFallbackPollJob = null
        undoPreviewJob?.cancel()
        undoPreviewJob = null
        cancelTransientSessionJobs()
        wsClient.disconnect()
        wsClient.lastConnectedRouteKey = null
        pendingOptimisticMessageId = null
        knownServerMessageIds = emptySet()
        preSendMaxStepIndex = -1
        lastLocalSendAtMs = 0L
        awaitingStartedAtMs = 0L
        revertedStepFloor = null
        revertedStepFloorUntilMs = 0L
        hasObservedServerRunningForAwaiting = false
        pendingOptimisticQueueItems.clear()
        deletedQueueTombstones.clear()
        inFlightDeletingQueueIds.clear()
        stoppedTaskKeys.clear()
        hasUserManuallySelectedModel = false
        hasResolvedSessionModel = false

        val savedDraftText = prefs?.getDraftText(cascadeId).orEmpty()
        _inputText.value = savedDraftText

        val memDraftImages = prefs?.getMemoryDraftImages(cascadeId)
        val savedImageMetas = prefs?.loadDraftImageMetas(cascadeId).orEmpty()
        val attachments = if (!memDraftImages.isNullOrEmpty()) {
            buildRestoredDraftImages(memDraftImages, savedImageMetas)
        } else emptyList()

        val hasPendingSend = !isDraft && (PendingOptimisticSendStore.activeRecord(cascadeId) != null || _uiState.value.hasActiveSendDelivery)
        val memCached = if (!isDraft) cacheManager?.getMemoryCachedSession(cascadeId) else null
        if (memCached != null) {
            if (!memCached.activeModel.isNullOrBlank()) {
                hasResolvedSessionModel = true
            }
            val staleCache = !hasPendingSend && memCached.messages.isNotEmpty() &&
                com.antigravity.mobile.ui.screen.isCachedSnapshotKnownStale(
                    expectedStepCount = expectedStepCountOnEntry,
                    cachedStepCount = memCached.stepCount,
                    expectedIsRunning = conversationStatus?.isRunning == true,
                    cachedIsRunning = LiveActivityStatusHelper.isStatusRunning(memCached.status)
                )
            _uiState.value = buildStateFromCachedSession(
                cascadeId = cascadeId,
                cached = memCached,
                initialTitle = initialTitle,
                defaultTitle = defaultTitle,
                resolvedWs = resolvedWs,
                isDraft = isDraft,
                attachments = attachments
            ).copy(
                isShowingCachedMessages = !hasPendingSend,
                isEntryCacheKnownStale = staleCache,
                isSyncingLive = !hasPendingSend,
                syncFailureWhileCached = null
            )
        } else {
            _uiState.value = ChatUiState(
                cascadeId = cascadeId,
                title = initialTitle?.takeIf { it.isNotBlank() } ?: defaultTitle,
                workspaceName = resolvedWs,
                draftProject = resolvedDraftProject,
                messages = emptyList(),
                runningTasks = emptyList(),
                queuedMessages = emptyList(),
                isLoading = shouldLoad,
                loadingProgressPercent = if (shouldLoad) 8 else 0,
                loadingStageLabel = if (shouldLoad) "正在连接网关…".loc else "",
                isSyncingLive = shouldLoad,
                isNewConversation = isNewConversation,
                isRunning = false,
                isAwaitingResponse = false,
                selectedImages = attachments,
                canProceed = false,
                proceedArtifactUri = null,
                pendingInteraction = null,
                activeModel = if (!isDraft) {
                    val catalog = currentModelCatalog
                    val desktop = catalog?.desktopActiveModel?.takeIf { it.isNotBlank() }
                    ModelDefaults.resolveActive(desktop, favoriteModel1, favoriteModel1, favoriteModel2, catalog = catalog)
                } else {
                    ModelDefaults.validatedActive(favoriteModel1, favoriteModel1, currentModelCatalog)
                },
                activeModelName = run {
                    val catalog = currentModelCatalog
                    val desktop = if (!isDraft) catalog?.desktopActiveModel?.takeIf { it.isNotBlank() } else null
                    if (desktop != null) {
                        val resolved = ModelDefaults.resolveActive(desktop, favoriteModel1, favoriteModel1, favoriteModel2, catalog = catalog)
                        if (resolved.equals(desktop, ignoreCase = true)) catalog?.desktopActiveModelName else null
                    } else null
                },
                errorMessage = null,
                isLatestMessageError = false,
                markdownViewerData = null
            )
        }
    } else {
        val catalog = currentModelCatalog
        val desktop = if (!isDraft) catalog?.desktopActiveModel?.takeIf { it.isNotBlank() } else null
        val shouldAdoptDesktop = !hasUserManuallySelectedModel && !hasResolvedSessionModel && desktop != null
        val syncedModel = if (shouldAdoptDesktop) {
            ModelDefaults.resolveActive(desktop, _uiState.value.activeModel, favoriteModel1, favoriteModel2, catalog = catalog)
        } else {
            ModelDefaults.validatedActive(_uiState.value.activeModel, favoriteModel1, catalog)
        }
        val desktopDowngraded = shouldAdoptDesktop && !syncedModel.equals(desktop, ignoreCase = true)
        val syncedName = if (shouldAdoptDesktop) {
            if (desktopDowngraded) null else (catalog?.desktopActiveModelName ?: _uiState.value.activeModelName)
        } else if (!syncedModel.equals(_uiState.value.activeModel, ignoreCase = true)) {
            null
        } else {
            _uiState.value.activeModelName
        }
        _uiState.value = _uiState.value.copy(
            title = if (isDraft && this.currentDraftProject != null) {
                _uiState.value.title
            } else {
                initialTitle?.takeIf { it.isNotBlank() } ?: _uiState.value.title
            },
            workspaceName = if (isDraft && this.currentDraftProject != null) {
                _uiState.value.workspaceName
            } else if (resolvedWs.isNotBlank()) {
                resolvedWs
            } else {
                _uiState.value.workspaceName
            },
            draftProject = resolvedDraftProject ?: _uiState.value.draftProject,
            isNewConversation = isNewConversation,
            isLoading = if (_uiState.value.messages.isEmpty() && !isNewConversation && !isDraft) true else false,
            activeModel = syncedModel,
            activeModelName = syncedName
        )
    }

    restoreDraftFiles(cascadeId)
    draftSyncManager?.setActiveComposer(cascadeId)
    refreshActiveDraftConflict()

    // Restore draft text synchronously (SharedPreferences memory map) and draft images off Main thread
    prefs?.let { p ->
        val draftText = p.getDraftText(cascadeId)
        if (draftText.isNotBlank() && _inputText.value.isBlank()) {
            _inputText.value = draftText
        }
        val memDraftImgs = p.getMemoryDraftImages(cascadeId)
        if (memDraftImgs != null) {
            if (memDraftImgs.isNotEmpty() && _uiState.value.selectedImages.isEmpty()) {
                _uiState.value = _uiState.value.copy(
                    selectedImages = buildRestoredDraftImages(memDraftImgs, p.loadDraftImageMetas(cascadeId))
                )
            }
        } else if (cascadeId.isNotBlank()) {
            val initGen = sessionGeneration
            coldSessionLoadJob?.cancel()
            coldSessionLoadJob = viewModelScope.launch {
                val diskImgs = withContext(Dispatchers.IO) { p.loadDraftImages(cascadeId) }
                val diskMetas = withContext(Dispatchers.IO) { p.loadDraftImageMetas(cascadeId) }
                if (sessionGeneration == initGen && _uiState.value.cascadeId == cascadeId && diskImgs.isNotEmpty() && _uiState.value.selectedImages.isEmpty()) {
                    _uiState.value = _uiState.value.copy(
                        selectedImages = buildRestoredDraftImages(diskImgs, diskMetas)
                    )
                }
            }
        }
    }

    if (isDraft) {
        return
    }

    // Connect stream immediately so live progress frames arrive during cold trajectory fetches.
    wsClient.connect(cascadeId)
    ensureWebSocketObserving()

    apiClient.notifySessionFocus(cascadeId)

    if (_uiState.value.branchOrigin?.isSideQuestion != true) {
        viewModelScope.launch {
            apiClient.markConversationAsRead(cascadeId)
        }
    }

    // Hydrate cold disk cache on Dispatchers.IO first, then fetch latest messages via HTTP
    val expectedGeneration = sessionGeneration
    fetchJob?.cancel()
    val nextFetchJob = viewModelScope.launch(start = CoroutineStart.LAZY) {
        val selfJob = coroutineContext[Job]
        if (!isNewConversation && _uiState.value.messages.isEmpty()) {
            val coldCached = withContext(Dispatchers.IO) { cacheManager?.loadSession(cascadeId) }
            if (coldCached != null &&
                fetchJob === selfJob &&
                sessionGeneration == expectedGeneration &&
                !isStreamDetached &&
                _uiState.value.cascadeId == cascadeId &&
                _uiState.value.messages.isEmpty()
            ) {
                if (!coldCached.activeModel.isNullOrBlank()) {
                    hasResolvedSessionModel = true
                }
                val coldPendingSend = PendingOptimisticSendStore.activeRecord(cascadeId) != null || _uiState.value.hasActiveSendDelivery
                val coldStale = !hasDeliveredFirstLiveSyncTick &&
                    !coldPendingSend &&
                    coldCached.messages.isNotEmpty() &&
                    com.antigravity.mobile.ui.screen.isCachedSnapshotKnownStale(
                        expectedStepCount = expectedStepCountOnEntry,
                        cachedStepCount = coldCached.stepCount,
                        expectedIsRunning = initialConversationStatus?.isRunning == true,
                        cachedIsRunning = LiveActivityStatusHelper.isStatusRunning(coldCached.status)
                    )
                _uiState.value = buildStateFromCachedSession(
                    cascadeId = cascadeId,
                    cached = coldCached,
                    initialTitle = initialTitle,
                    defaultTitle = defaultTitle,
                    resolvedWs = resolvedWs,
                    isDraft = isDraft,
                    attachments = _uiState.value.selectedImages
                ).copy(
                    isShowingCachedMessages = !coldPendingSend,
                    isEntryCacheKnownStale = coldStale,
                    isSyncingLive = !coldPendingSend,
                    syncFailureWhileCached = null
                )
            }
        }
        val hasPendingSendForLoad = PendingOptimisticSendStore.activeRecord(cascadeId) != null || _uiState.value.hasActiveSendDelivery
        if (!isNewConversation && _uiState.value.messages.isEmpty()) {
            _uiState.value = _uiState.value.copy(
                isLoading = true,
                isSyncingLive = true,
                loadingProgressPercent = maxOf(_uiState.value.loadingProgressPercent, 10),
                loadingStageLabel = _uiState.value.loadingStageLabel.ifBlank { "正在连接网关…".loc },
                errorMessage = null
            )
        } else if (!isNewConversation && !hasPendingSendForLoad) {
            _uiState.value = _uiState.value.copy(isSyncingLive = true, syncFailureWhileCached = null)
        } else if (hasPendingSendForLoad) {
            _uiState.value = _uiState.value.copy(isSyncingLive = false, isShowingCachedMessages = false, syncFailureWhileCached = null)
        }
        val existingMsgs = _uiState.value.messages.filterNot { isOptimisticMessageId(it.id) }
        val knownEpoch = _uiState.value.historyEpoch?.takeIf { it.isNotBlank() }
        val deltaAfterOffset: Int? = if (existingMsgs.isNotEmpty() && knownEpoch != null) {
            maxOf(0, _uiState.value.nextOffset) + existingMsgs.size
        } else {
            null
        }
        val deltaLastMessageId: String? = if (deltaAfterOffset != null) {
            existingMsgs.lastOrNull()?.id?.takeIf { it.isNotBlank() }
        } else {
            null
        }
        apiClient.fetchMessages(
            cascadeId = cascadeId,
            limit = 15,
            afterOffset = deltaAfterOffset,
            knownEpoch = knownEpoch,
            lastMessageId = deltaLastMessageId
        )
            .onSuccess { payload ->
                if (isActive &&
                    fetchJob === selfJob &&
                    sessionGeneration == expectedGeneration &&
                    !isStreamDetached &&
                    _uiState.value.cascadeId == cascadeId
                ) {
                    val incoming = payload.messages ?: emptyList()
                    val isIncrementalDelta = payload.incremental && !payload.truncated && deltaAfterOffset != null
                    val currentClientMaxStep = maxStepIndexOf(_uiState.value.messages)
                    val incomingMaxStep = maxStepIndexOf(incoming)
                    if (!isIncrementalDelta && _uiState.value.messages.isNotEmpty() && shouldIgnoreStaleStepRegression(incomingMaxStep, currentClientMaxStep)) {
                        _uiState.value = _uiState.value.copy(isLoading = false, isEntryCacheKnownStale = false)
                        return@onSuccess
                    }
                    prefs?.updateDesktopActiveModel(payload.desktopActiveModel, payload.desktopActiveModelName)
                    val mergedMsgs = when {
                        isIncrementalDelta && incoming.isEmpty() -> _uiState.value.messages
                        payload.truncated && incoming.isNotEmpty() -> sanitizeMessageOrder(incoming)
                        _uiState.value.messages.isNotEmpty() -> mergeIncomingMessages(incoming)
                        else -> sanitizeMessageOrder(incoming)
                    }

                    val lastMsg = mergedMsgs.lastOrNull()
                    val resolvedAttention = resolveIncomingAttentionFlags(
                        incomingErrorDismissed = payload.errorDismissed,
                        incomingInteractionDismissed = payload.interactionDismissed,
                        incomingProceedDismissed = payload.proceedDismissed,
                        incomingRev = payload.attentionRev
                    )
                    val isErrorRaw = lastMsg?.status.equals("error", ignoreCase = true) ||
                        payload.hasError ||
                        LiveActivityStatusHelper.isStatusError(payload.status)
                    val isError = isErrorRaw && !resolvedAttention.errorDismissed
                    val effectiveInteraction = if (resolvedAttention.interactionDismissed) null else payload.pendingInteraction
                    val effectiveCanProceed = payload.canProceed && !resolvedAttention.proceedDismissed
                    val wsFromPayload = payload.workspaceUri?.trimEnd('/')?.substringAfterLast('/')?.takeIf { it.isNotBlank() }

                    val hasEarliest = mergedMsgs.any { (it.stepIndex ?: extractStepIndex(it.id)) == 0 }
                    val hasExpandedHistory = !payload.truncated && mergedMsgs.size > incoming.size && (incoming.isNotEmpty() || isIncrementalDelta)
                    val hasMore = if (hasEarliest) false else if (hasExpandedHistory) _uiState.value.hasMore else payload.hasMore
                    val nextOffset = if (hasEarliest) 0 else if (hasExpandedHistory) _uiState.value.nextOffset else payload.nextOffset
                    val resolvedOutline = if (mergedMsgs.isEmpty()) emptyList() else (payload.turnOutline ?: _uiState.value.turnOutline)

                    val resolvedTitle = payload.title?.takeIf { it.isNotBlank() && it != "未命名会话".loc && it != "会话详情".loc }
                        ?: _uiState.value.title

                    val statusRunning = isStatusRunning(payload.status)
                    val awaiting = resolveAwaitingForPayload(mergedMsgs, statusRunning, isError)
                    val isRunning = statusRunning || awaiting
                    val wasRunning = _uiState.value.isRunning
                    val prevInteraction = _uiState.value.pendingInteraction
                    val prevCanProceed = _uiState.value.canProceed
                    val wasSyncVisible = _uiState.value.isSyncingLive || _uiState.value.isShowingCachedMessages || _uiState.value.syncFailureWhileCached != null || _uiState.value.isRetryingSync
                    val activeRunningTasks = filterRunningTasks(payload.runningTasks)
                    _uiState.value = _uiState.value.copy(
                        isLoading = false,
                        loadingProgressPercent = 100,
                        isShowingCachedMessages = false,
                        isEntryCacheKnownStale = false,
                        isSyncingLive = false,
                        syncFailureWhileCached = null,
                        isRetryingSync = false,
                        errorDismissed = resolvedAttention.errorDismissed,
                        interactionDismissed = resolvedAttention.interactionDismissed,
                        proceedDismissed = resolvedAttention.proceedDismissed,
                        title = resolvedTitle,
                        workspaceName = wsFromPayload ?: _uiState.value.workspaceName,
                        messages = mergedMsgs,
                        runningTasks = activeRunningTasks,
                        subagents = payload.subagents.orEmpty(),
                        hasRunningSubagents = payload.hasRunningSubagents || payload.subagents.orEmpty().any { it.isRunning || it.isWaiting },
                        swarmBrief = payload.swarm ?: _uiState.value.swarmBrief,
                        activeGuestShare = if (com.antigravity.mobile.data.service.DemoGateway.isEnabled) _uiState.value.activeGuestShare else payload.guestShare?.takeIf { !it.isRevoked },
                        parentConversationId = payload.parentConversationId?.takeIf { it.isNotBlank() },
                        subagentRole = payload.subagentRole,
                        subagentModel = payload.subagentModel?.takeIf { it.isNotBlank() }
                            ?: if (payload.parentConversationId.isNullOrBlank()) null else _uiState.value.subagentModel,
                        queuedMessages = syncQueuedMessages(payload.queuedMessages, mergedMsgs),
                        scheduledMessages = ScheduledPromptItem.sortItems(payload.scheduledMessages.orEmpty()),
                        queueDeliveryMode = payload.queueMode?.takeIf { it.isNotBlank() } ?: _uiState.value.queueDeliveryMode,
                        managedQueueEnabled = payload.managedQueueEnabled?.also { prefs?.managedQueueMergeEnabled = it } ?: (prefs?.managedQueueMergeEnabled ?: _uiState.value.managedQueueEnabled),
                        deliveryStrategy = payload.deliveryStrategy?.takeIf { it.isNotBlank() }?.let { raw ->
                            val norm = if (raw == "immediate") "immediate" else "queue"
                            prefs?.messageDeliveryStrategy = norm
                            norm
                        } ?: (prefs?.messageDeliveryStrategy ?: _uiState.value.deliveryStrategy),
                        isRunning = isRunning,
                        isAwaitingResponse = awaiting,
                        canProceed = effectiveCanProceed,
                        proceedArtifactUri = payload.proceedArtifactUri,
                        pendingInteraction = effectiveInteraction,
                        activeModel = run {
                            val catalog = currentModelCatalog
                            val sessionModel = payload.activeModel?.takeIf { it.isNotBlank() }
                            if (sessionModel != null) {
                                hasResolvedSessionModel = true
                            }
                            if (hasUserManuallySelectedModel) {
                                ModelDefaults.validatedActive(_uiState.value.activeModel, favoriteModel1, catalog)
                            } else {
                                val serverModel = sessionModel
                                    ?: (if (!isDraft && !hasResolvedSessionModel) payload.desktopActiveModel?.takeIf { it.isNotBlank() } else null)
                                ModelDefaults.resolveActive(serverModel, _uiState.value.activeModel, favoriteModel1, favoriteModel2, catalog = catalog)
                            }
                        },
                        activeModelName = run {
                            val catalog = currentModelCatalog
                            if (hasUserManuallySelectedModel) {
                                val validated = ModelDefaults.validatedActive(_uiState.value.activeModel, favoriteModel1, catalog)
                                if (validated.equals(_uiState.value.activeModel, ignoreCase = true)) _uiState.value.activeModelName else null
                            } else {
                                val sessionModel = payload.activeModel?.takeIf { it.isNotBlank() }
                                val useDesktopFallback = sessionModel == null && !isDraft && !hasResolvedSessionModel
                                val serverModel = sessionModel
                                    ?: (if (useDesktopFallback) payload.desktopActiveModel?.takeIf { it.isNotBlank() } else null)
                                val resolved = ModelDefaults.resolveActive(serverModel, _uiState.value.activeModel, favoriteModel1, favoriteModel2, catalog = catalog)
                                if (serverModel != null && !resolved.equals(serverModel, ignoreCase = true)) {
                                    null
                                } else {
                                    val serverName = if (sessionModel != null) {
                                        payload.activeModelName
                                    } else if (useDesktopFallback) {
                                        payload.desktopActiveModelName
                                    } else {
                                        null
                                    }
                                    serverName ?: _uiState.value.activeModelName
                                }
                            }
                        },
                        startedAt = payload.startedAt ?: _uiState.value.startedAt,
                        errorMessage = if (payload.hasError && _uiState.value.messages.isEmpty()) payload.errorMessage else null,
                        trajectoryErrorSourceMessage = if (payload.hasError && _uiState.value.messages.isEmpty()) payload.errorMessage?.takeIf { it.isNotBlank() } else null,
                        trajectoryErrorKind = if (payload.hasError && _uiState.value.messages.isEmpty()) mergedMsgs.lastOrNull { it.isError }?.errorKind else null,
                        isLatestMessageError = isError,
                        hasMore = hasMore,
                        nextOffset = nextOffset,
                        historyEpoch = payload.historyEpoch?.takeIf { it.isNotBlank() } ?: _uiState.value.historyEpoch,
                        turnOutline = resolvedOutline,
                        stepCount = payload.totalSteps,
                        totalTools = payload.totalTools,
                        duration = payload.duration ?: _uiState.value.duration,
                        cascadeConfigRaw = payload.cascadeConfigRaw ?: _uiState.value.cascadeConfigRaw,
                        contextMeter = payload.contextMeter ?: _uiState.value.contextMeter,
                        suggestedResponses = if (!isRunning) payload.suggestedResponses.orEmpty() else emptyList(),
                        suggestedResponseSource = if (!isRunning && !payload.suggestedResponses.isNullOrEmpty()) (payload.suggestedResponseSource ?: "native") else "",
                        dismissedPredictedSuggestion = if (!isRunning && payload.suggestedResponses?.firstOrNull() == _uiState.value.dismissedPredictedSuggestion) _uiState.value.dismissedPredictedSuggestion else null,
                        activeFocus = payload.activeFocus,
                        activeFocusStartedAt = payload.activeFocusStartedAt,
                        activePlan = payload.activePlan,
                        branchOrigin = payload.branchOrigin ?: if (payload.totalSteps > 0 || mergedMsgs.isNotEmpty()) null else _uiState.value.branchOrigin,
                        sideQuestions = payload.sideQuestions.orEmpty(),
                        ciRuns = payload.ciRuns.orEmpty(),
                        isScheduledTask = payload.isScheduledTask || _uiState.value.isScheduledTask
                    )

                    if (isRunning) {
                        val stepCount = mergedMsgs.count { !it.isUser }
                        val planFocusSummary = buildPlanOrFocusAction(payload.activePlan, payload.activeFocus)
                        val pi = payload.pendingInteraction
                        val latestAction = when {
                            pi != null -> pi.notificationSummaryText
                                ?: if (pi.type.equals("ask_question", ignoreCase = true)) "询问用户".loc else "需要审批操作".loc
                            activeRunningTasks.hasBlockingTasks -> activeRunningTasks.blockingTasks.firstOrNull()?.displayCommand?.ifBlank { "正在执行后台任务...".loc } ?: "正在执行后台任务...".loc
                            !planFocusSummary.isNullOrBlank() -> planFocusSummary
                            lastMsg?.toolCalls?.isNotEmpty() == true -> "正在执行: ".loc + com.antigravity.mobile.ui.util.ToolLocalization.localizedName(lastMsg.toolCalls.lastOrNull()?.name ?: "操作".loc)
                            else -> "正在执行任务...".loc
                        }
                        liveActivityManager?.startOrUpdateActivity(
                            title = resolvedTitle,
                            cascadeId = cascadeId,
                            status = payload.status.ifBlank { "RUNNING" },
                            stepCount = maxOf(1, stepCount),
                            latestAction = latestAction,
                            runningTaskCount = activeRunningTasks.blockingTasks.size,
                            hasPendingAction = pi != null,
                            isOptimisticStart = !statusRunning,
                            isHighRiskAction = pi?.isHighRiskApproval == true,
                            pendingStepIndex = pi?.stepIndex,
                            pendingActionKind = pi?.type
                        )
                        ensureRunningFallbackPolling()
                    } else if (wasRunning || liveActivityManager?.hasNotification(cascadeId) == true) {
                        val finalStatus = LiveActivityStatusHelper.resolveFinalStatus(isError, payload.canProceed)
                        liveActivityManager?.endActivity(cascadeId = cascadeId, finalStatus = finalStatus, title = resolvedTitle)
                        stopRunningFallbackPolling()
                        if (isError) {
                            com.antigravity.mobile.data.service.AppReviewManager.recordFriction()
                            if (wasRunning && payload.parentConversationId.isNullOrBlank()) {
                                com.antigravity.mobile.ui.util.ForegroundCompletionHaptic.triggerIfNeeded(
                                    context = prefs?.appContext,
                                    cascadeId = cascadeId,
                                    stepCount = payload.totalSteps,
                                    kind = com.antigravity.mobile.ui.util.ForegroundHapticKind.ERROR
                                )
                            }
                        } else if (wasRunning && lastMsg != null && !lastMsg.isUser) {
                            if (payload.parentConversationId.isNullOrBlank()) {
                                com.antigravity.mobile.ui.util.ForegroundCompletionHaptic.triggerIfNeeded(
                                    context = prefs?.appContext,
                                    cascadeId = cascadeId,
                                    stepCount = payload.totalSteps,
                                    kind = com.antigravity.mobile.ui.util.ForegroundHapticKind.COMPLETED
                                )
                            }
                            com.antigravity.mobile.data.service.AppReviewManager.recordTurnCompleted(
                                cascadeId = cascadeId,
                                anchorMessageId = lastMsg.id,
                                usedTools = payload.totalTools > 0 || lastMsg.toolCalls?.isNotEmpty() == true,
                                isQuietCheck = { !_uiState.value.isRunning && _uiState.value.pendingInteraction == null && _inputText.value.isBlank() }
                            )
                        }
                    } else {
                        stopRunningFallbackPolling()
                    }

                    notifyConversationUpdated()
                    saveSessionToCache()
                    triggerJustSyncedPillIfNeeded(wasSyncVisible)
                    hasDeliveredFirstLiveSyncTick = true
                    _entryLoadCompletedTick.value++
                }
            }
            .onFailure { error ->
                if (isActive &&
                    fetchJob === selfJob &&
                    sessionGeneration == expectedGeneration &&
                    !isStreamDetached &&
                    _uiState.value.cascadeId == cascadeId
                ) {
                    if (isCancellationThrowable(error)) {
                        _uiState.value = _uiState.value.copy(
                            isLoading = false,
                            isEntryCacheKnownStale = false,
                            isSyncingLive = false,
                            isRetryingSync = false
                        )
                        return@onFailure
                    }
                    val hasCached = _uiState.value.messages.isNotEmpty()
                    val msg = error.localizedMessage ?: "同步会话历史失败".loc
                    if (!hasCached) {
                        _uiState.value = _uiState.value.copy(
                            isLoading = false,
                            isEntryCacheKnownStale = false,
                            isSyncingLive = false,
                            isRetryingSync = false,
                            errorMessage = msg,
                            syncFailureWhileCached = null
                        )
                    } else {
                        _uiState.value = _uiState.value.copy(
                            isLoading = false,
                            isEntryCacheKnownStale = false,
                            isSyncingLive = false,
                            isRetryingSync = false
                        )
                        deferredCachedPillJob?.cancel()
                        deferredCachedPillJob = viewModelScope.launch {
                            kotlinx.coroutines.delay(750L)
                            if (sessionGeneration == expectedGeneration &&
                                !isStreamDetached &&
                                _uiState.value.cascadeId == cascadeId &&
                                !_uiState.value.isSyncingLive &&
                                _uiState.value.messages.isNotEmpty()
                            ) {
                                _uiState.value = _uiState.value.copy(syncFailureWhileCached = "已显示缓存".loc)
                            }
                        }
                    }
                }
            }
    }
    fetchJob = nextFetchJob
    nextFetchJob.invokeOnCompletion {
        if (fetchJob === nextFetchJob) {
            fetchJob = null
        }
    }
    nextFetchJob.start()

    wsClient.lastConnectedRouteKey = wsClient.currentEffectiveRouteKey()
    wsClient.connect(cascadeId)
    ensureWebSocketObserving()
}

internal fun ChatViewModel.retryLiveSync() {
    val cid = _uiState.value.cascadeId
    if (cid.isBlank() || cid.startsWith("local_draft_") || cid.startsWith("draft_")) return
    if (_uiState.value.isRetryingSync) return
    deferredCachedPillJob?.cancel()
    deferredCachedPillJob = null
    justSyncedDismissJob?.cancel()
    _uiState.value = _uiState.value.copy(
        isRetryingSync = true,
        isSyncingLive = true,
        syncFailureWhileCached = null,
        showJustSyncedPill = false
    )
    wsClient.reconnect(force = true)
    refresh {
        if (_uiState.value.cascadeId == cid) {
            _uiState.value = _uiState.value.copy(
                isRetryingSync = false,
                isSyncingLive = false
            )
        }
    }
}

internal fun ChatViewModel.dismissCurrentAttention(kind: String) {
    val state = _uiState.value
    val cid = state.cascadeId
    if (cid.isBlank() || cid.startsWith("local_draft_") || cid.startsWith("draft_")) return
    attentionDismissInFlightCount++
    _uiState.value = when (kind) {
        "error" -> state.copy(isLatestMessageError = false, errorDismissed = true)
        "interaction", "waiting" -> state.copy(pendingInteraction = null, interactionDismissed = true)
        "proceed" -> state.copy(canProceed = false, proceedDismissed = true)
        else -> state.copy(
            isLatestMessageError = false,
            pendingInteraction = null,
            canProceed = false,
            errorDismissed = true,
            interactionDismissed = true,
            proceedDismissed = true
        )
    }
    viewModelScope.launch {
        try {
            val res = apiClient.dismissAttention(
                cascadeId = cid,
                kind = kind,
                totalSteps = state.stepCount,
                restore = false
            )
            if (_uiState.value.cascadeId == cid) {
                val rev = res.getOrNull() ?: 0L
                if (rev > lastAttentionRev) {
                    lastAttentionRev = rev
                }
            }
            notifyConversationUpdated()
        } finally {
            attentionDismissInFlightCount = (attentionDismissInFlightCount - 1).coerceAtLeast(0)
        }
    }
}

internal fun ChatViewModel.retryLoadMessages() {
    val cascadeId = _uiState.value.cascadeId
    if (cascadeId.isBlank()) return
    initSession(
        cascadeId = cascadeId,
        initialTitle = _uiState.value.title,
        isNewConversation = _uiState.value.isNewConversation,
        workspaceName = _uiState.value.workspaceName,
        isUnread = isUnreadOnEntry,
        conversationStatus = initialConversationStatus
    )
}

internal fun ChatViewModel.resolveAwaitingForPayload(
    msgs: List<GatewayMessageItem>,
    statusRunning: Boolean,
    isError: Boolean
): Boolean {
    if (statusRunning) {
        hasObservedServerRunningForAwaiting = true
    }
    val wasAwaiting = _uiState.value.isAwaitingResponse
    if (!wasAwaiting) return false

    val lastUserIdx = msgs.indexOfLast { it.isUser }
    val hasSubsequentNonUser = if (lastUserIdx >= 0) {
        msgs.subList(lastUserIdx + 1, msgs.size).any { !it.isUser }
    } else {
        false
    }
    val hasPendingOptimistic = pendingOptimisticMessageId != null &&
        msgs.any { it.id == pendingOptimisticMessageId }
    val elapsedMs = if (awaitingStartedAtMs > 0L) {
        (System.currentTimeMillis() - awaitingStartedAtMs).coerceAtLeast(0L)
    } else {
        LiveActivityStatusHelper.DEFAULT_AWAITING_TIMEOUT_MS
    }

    val stillAwaiting = LiveActivityStatusHelper.resolveAwaitingResponse(
        wasAwaiting = true,
        statusRunning = statusRunning,
        isError = isError,
        hasObservedServerRunning = hasObservedServerRunningForAwaiting,
        hasSubsequentNonUserMessage = hasSubsequentNonUser,
        hasPendingOptimisticMessage = hasPendingOptimistic,
        awaitingElapsedMs = elapsedMs
    )
    if (!stillAwaiting) {
        awaitingStartedAtMs = 0L
    }
    return stillAwaiting
}

internal fun ChatViewModel.handleAppBackgrounded(graceMsOverride: Long? = null) {
    isAppInBackground = true
    foregroundResumeJob?.cancel()
    foregroundResumeJob = null
    backgroundDisconnectJob?.cancel()
    val state = _uiState.value
    val targetCascadeId = state.cascadeId
    val expectedGeneration = sessionGeneration
    val graceMs = graceMsOverride ?: if (state.isRunning || state.isAwaitingResponse) 25_000L else 8_000L
    val job = viewModelScope.launch(start = CoroutineStart.LAZY) {
        val selfJob = coroutineContext[Job]
        try {
            backgroundGraceDelay(graceMs)
            if (isAppInBackground &&
                !isStreamDetached &&
                sessionGeneration == expectedGeneration &&
                _uiState.value.cascadeId == targetCascadeId
            ) {
                wsClient.disconnect(intentional = true)
                stopRunningFallbackPolling()
            }
        } finally {
            if (backgroundDisconnectJob === selfJob) {
                backgroundDisconnectJob = null
            }
        }
    }
    backgroundDisconnectJob = job
    job.start()
}

internal fun ChatViewModel.handleAppForegrounded() {
    val hadActiveGraceWindow = backgroundDisconnectJob?.isActive == true
    isStreamDetached = false
    isAppInBackground = false
    backgroundDisconnectJob?.cancel()
    backgroundDisconnectJob = null
    foregroundResumeJob?.cancel()
    foregroundResumeJob = null

    val nowMs = System.currentTimeMillis()
    if (nowMs - wsClient.lastResumeAtMs <= 1_000L) return
    wsClient.lastResumeAtMs = nowMs

    draftSyncManager?.pullAllOrIncremental()
    val activeCid = _uiState.value.cascadeId
    val isDraftCid = activeCid.isBlank() || activeCid.startsWith("local_draft_") || activeCid.startsWith("draft_")
    if (!isDraftCid) {
        liveActivityManager?.dismissAlert(activeCid)
    }

    val expectedGeneration = sessionGeneration
    val job = viewModelScope.launch(start = CoroutineStart.LAZY) {
        val selfJob = coroutineContext[Job]
        try {
            val cm = wsClient.connectionManager
            val p = prefs
            cm?.noteForegroundResume()
            var switchedToLan = false
            if (cm != null && p != null && p.isPaired() && !p.isDemoMode && !DemoGateway.isEnabled) {
                switchedToLan = cm.probeLanFastIfNeeded(p, force = false)
                if (!switchedToLan) {
                    val lastProbe = cm.lastProbeTime.value
                    val probeStale = lastProbe == null || (System.currentTimeMillis() - lastProbe) > 15_000L
                    val hasDirectCandidate = ConnectionManager.normalizedEndpointKey(p.lanServerUrl) != null ||
                        (!p.customServerUrl.isNullOrBlank() && ConnectionManager.isPrivateOrTailscaleHost(ConnectionManager.extractHost(p.customServerUrl!!)))
                    val activeIsPrivateDirect = !p.gatewayBaseUrl.isNullOrBlank() &&
                        ConnectionManager.isPrivateOrTailscaleHost(ConnectionManager.extractHost(p.gatewayBaseUrl!!))
                    val needsVpnLanCheck = cm.isVpnActive && !cm.isDirectWifi && hasDirectCandidate && !activeIsPrivateDirect
                    val streamNotConnected = !isDraftCid && wsClient.connectionStatus.value != ConnectionStatus.CONNECTED
                    if (probeStale || needsVpnLanCheck || streamNotConnected) {
                        launch(Dispatchers.IO) {
                            cm.probeEndpoints(p)
                        }
                    }
                }
            }

            if (isDraftCid ||
                sessionGeneration != expectedGeneration ||
                _uiState.value.cascadeId != activeCid ||
                isAppInBackground ||
                isStreamDetached
            ) {
                return@launch
            }

            val currentRouteKey = wsClient.currentEffectiveRouteKey()
            val routeChanged = currentRouteKey != null && currentRouteKey != wsClient.lastConnectedRouteKey
            wsClient.lastConnectedRouteKey = currentRouteKey

            val healthy = hadActiveGraceWindow && wsClient.connectionStatus.value == ConnectionStatus.CONNECTED
            val shouldForceReconnect = switchedToLan || routeChanged || !healthy
            if (shouldForceReconnect) {
                wsClient.connect(activeCid, force = true)
            } else {
                reconnectWebSocketIfDisconnected()
            }
            ensureWebSocketObserving()
            ensureRunningFallbackPolling()
            refresh()
        } finally {
            if (foregroundResumeJob === selfJob) {
                foregroundResumeJob = null
            }
        }
    }
    foregroundResumeJob = job
    job.start()
}

internal fun ChatViewModel.ensureRunningFallbackPolling() {
    if (isAppInBackground || isStreamDetached) return
    val initialState = _uiState.value
    val cid = initialState.cascadeId
    if (cid.isBlank() || cid.startsWith("local_draft_") || cid.startsWith("draft_")) return
    val shouldStart = initialState.isRunning ||
        initialState.isAwaitingResponse ||
        (liveActivityManager?.hasNotification(cid) == true)
    if (!shouldStart) return
    if (runningFallbackPollJob?.isActive == true) return

    val expectedGeneration = sessionGeneration
    val job = viewModelScope.launch(start = CoroutineStart.LAZY) {
        val selfJob = coroutineContext[Job]
        try {
            while (isActive && !isAppInBackground && !isStreamDetached && sessionGeneration == expectedGeneration) {
                val state = _uiState.value
                val currentCid = state.cascadeId
                if (currentCid.isBlank() || currentCid.startsWith("local_draft_") || currentCid.startsWith("draft_")) {
                    break
                }
                val shouldPoll = state.isRunning ||
                    state.isAwaitingResponse ||
                    (liveActivityManager?.hasNotification(currentCid) == true)
                if (!shouldPoll) {
                    break
                }
                val wsConnected = wsClient.connectionStatus.value == ConnectionStatus.CONNECTED
                delay(if (wsConnected) 10_000L else 3_500L)
                if (isAppInBackground || isStreamDetached || sessionGeneration != expectedGeneration) break
                val afterDelayState = _uiState.value
                if (afterDelayState.cascadeId != currentCid) break
                val stillShouldPoll = afterDelayState.isRunning ||
                    afterDelayState.isAwaitingResponse ||
                    (liveActivityManager?.hasNotification(currentCid) == true)
                if (!stillShouldPoll) break
                // Suspend redundant HTTP fetchMessages polling while the WebSocket stream is actively delivering frames.
                if (wsClient.hasRecentFrame(withinMs = 20_000L)) {
                    continue
                }
                if (!_isRefreshing.value) {
                    refresh()
                }
            }
        } finally {
            if (runningFallbackPollJob === selfJob) {
                runningFallbackPollJob = null
            }
        }
    }
    runningFallbackPollJob = job
    job.start()
}

internal fun ChatViewModel.stopRunningFallbackPolling() {
    runningFallbackPollJob?.cancel()
    runningFallbackPollJob = null
}

internal fun ChatViewModel.ensureWebSocketObserving() {
    if (wsJob?.isActive == true) return

    wsJob = viewModelScope.launch {
        launch {
            wsClient.connectionStatus.collect { status ->
                _uiState.update { it.copy(connectionStatus = status) }
            }
        }

        launch {
            wsClient.progressUpdates.collect { progress ->
                if (progress == null) return@collect
                if (progress.cascadeId.isNotBlank() && progress.cascadeId != _uiState.value.cascadeId) return@collect
                if (!_uiState.value.isLoading && !_uiState.value.isSyncingLive) return@collect
                val pct = (progress.progressPercent ?: 0).coerceIn(0, 99)
                val stageText = when (progress.progressStage) {
                    "connecting" -> "正在连接网关…".loc
                    "loading_disk", "fetching_trajectory" -> "正在读取会话历史…".loc
                    "fetching_steps" -> "正在加载会话步骤…".loc
                    "parsing" -> "正在解析对话内容…".loc
                    "hydrating_metadata" -> "正在同步上下文信息…".loc
                    else -> "正在同步会话历史与步骤...".loc
                }
                val loaded = progress.loadedSteps ?: 0
                val expected = progress.expectedSteps ?: 0
                val bytes = progress.bytesLoaded ?: 0L
                val detail = when {
                    expected > 0 && loaded > 0 -> "$loaded / $expected"
                    loaded > 0 -> "$loaded steps"
                    bytes >= 1024 * 1024 -> String.format(java.util.Locale.US, "%.1f MB", bytes / (1024.0 * 1024.0))
                    bytes >= 1024 -> "${bytes / 1024} KB"
                    else -> ""
                }
                _uiState.value = _uiState.value.copy(
                    loadingProgressPercent = maxOf(_uiState.value.loadingProgressPercent, pct),
                    loadingStageLabel = stageText,
                    loadingStepDetail = detail
                )
            }
        }

        launch {
            wsClient.streamUpdates.collect { payload ->
                if (payload == null) return@collect
                if (payload.type == "retry") return@collect
                if (payload.cascadeId != _uiState.value.cascadeId) return@collect
                val currentClientMaxStep = maxStepIndexOf(_uiState.value.messages)
                if (_uiState.value.messages.isNotEmpty()) {
                    val rawMsgsCheck = payload.messages
                    if (rawMsgsCheck != null) {
                        val incomingMaxStep = maxStepIndexOf(rawMsgsCheck)
                        if (shouldIgnoreStaleStepRegression(incomingMaxStep, currentClientMaxStep)) {
                            return@collect
                        }
                    } else if (payload.totalSteps > 0 && shouldIgnoreStaleStepRegression(payload.totalSteps - 1, currentClientMaxStep)) {
                        return@collect
                    }
                }
                prefs?.updateDesktopActiveModel(payload.desktopActiveModel, payload.desktopActiveModelName)
                val isCurrentDraft = _uiState.value.cascadeId.let {
                    it.isBlank() || it.startsWith("local_draft_") || it.startsWith("draft_")
                }

                val rawMsgs = payload.messages
                val msgs = if (rawMsgs != null) {
                    mergeIncomingMessages(rawMsgs)
                } else {
                    _uiState.value.messages
                }
                val lastMsg = msgs.lastOrNull()
                val resolvedAttention = resolveIncomingAttentionFlags(
                    incomingErrorDismissed = payload.errorDismissed,
                    incomingInteractionDismissed = payload.interactionDismissed,
                    incomingProceedDismissed = payload.proceedDismissed,
                    incomingRev = payload.attentionRev
                )
                val isErrorRaw = lastMsg?.status.equals("error", ignoreCase = true) ||
                    payload.hasError ||
                    LiveActivityStatusHelper.isStatusError(payload.status)
                val isError = isErrorRaw && !resolvedAttention.errorDismissed
                val effectiveInteraction = if (resolvedAttention.interactionDismissed) null else payload.pendingInteraction
                val effectiveCanProceed = payload.canProceed && !resolvedAttention.proceedDismissed

                val statusRunning = isStatusRunning(payload.status)
                val awaiting = resolveAwaitingForPayload(msgs, statusRunning, isError)
                val isRunning = statusRunning || awaiting
                val wasRunning = _uiState.value.isRunning
                val prevInteraction = _uiState.value.pendingInteraction
                val prevCanProceed = _uiState.value.canProceed
                val previousMsgCount = _uiState.value.messages.size
                val wsFromPayload = payload.workspaceUri?.trimEnd('/')?.substringAfterLast('/')?.takeIf { it.isNotBlank() }

                val hasEarliest = msgs.any { (it.stepIndex ?: extractStepIndex(it.id)) == 0 }
                val hasExpandedHistory = rawMsgs != null && rawMsgs.isNotEmpty() && msgs.size > rawMsgs.size
                val hasMore = if (hasEarliest) false else if (hasExpandedHistory) _uiState.value.hasMore else (if (payload.hasMore) true else _uiState.value.hasMore)
                val nextOffset = if (hasEarliest) 0 else if (hasExpandedHistory) _uiState.value.nextOffset else (if (payload.nextOffset > 0) payload.nextOffset else _uiState.value.nextOffset)
                val resolvedOutline = if (msgs.isEmpty()) emptyList() else (payload.turnOutline ?: _uiState.value.turnOutline)

                val wasKnownStale = _uiState.value.isEntryCacheKnownStale
                val wasSyncVisible = _uiState.value.isSyncingLive || _uiState.value.isShowingCachedMessages || _uiState.value.syncFailureWhileCached != null || _uiState.value.isRetryingSync
                val activeRunningTasks = filterRunningTasks(payload.runningTasks)
                _uiState.value = _uiState.value.copy(
                    isLoading = false,
                    loadingProgressPercent = 100,
                    isShowingCachedMessages = false,
                    isEntryCacheKnownStale = false,
                    isSyncingLive = false,
                    syncFailureWhileCached = null,
                    isRetryingSync = false,
                    errorDismissed = resolvedAttention.errorDismissed,
                    interactionDismissed = resolvedAttention.interactionDismissed,
                    proceedDismissed = resolvedAttention.proceedDismissed,
                    title = payload.title?.takeIf { it.isNotBlank() } ?: _uiState.value.title,
                    workspaceName = wsFromPayload ?: _uiState.value.workspaceName,
                    messages = msgs,
                    runningTasks = activeRunningTasks,
                    subagents = payload.subagents.orEmpty(),
                    hasRunningSubagents = payload.hasRunningSubagents || payload.subagents.orEmpty().any { it.isRunning || it.isWaiting },
                    swarmBrief = payload.swarm ?: (if (payload.isFullSnapshot) null else _uiState.value.swarmBrief),
                    activeGuestShare = if (com.antigravity.mobile.data.service.DemoGateway.isEnabled) _uiState.value.activeGuestShare else payload.guestShare?.takeIf { !it.isRevoked },
                    parentConversationId = payload.parentConversationId?.takeIf { it.isNotBlank() },
                    subagentRole = payload.subagentRole,
                    subagentModel = payload.subagentModel?.takeIf { it.isNotBlank() }
                        ?: if (payload.parentConversationId.isNullOrBlank()) null else _uiState.value.subagentModel,
                    queuedMessages = syncQueuedMessages(payload.queuedMessages, msgs),
                    scheduledMessages = ScheduledPromptItem.sortItems(payload.scheduledMessages.orEmpty()),
                    queueDeliveryMode = payload.queueMode?.takeIf { it.isNotBlank() } ?: _uiState.value.queueDeliveryMode,
                    managedQueueEnabled = payload.managedQueueEnabled?.also { prefs?.managedQueueMergeEnabled = it } ?: (prefs?.managedQueueMergeEnabled ?: _uiState.value.managedQueueEnabled),
                    deliveryStrategy = payload.deliveryStrategy?.takeIf { it.isNotBlank() }?.let { raw ->
                        val norm = if (raw == "immediate") "immediate" else "queue"
                        prefs?.messageDeliveryStrategy = norm
                        norm
                    } ?: (prefs?.messageDeliveryStrategy ?: _uiState.value.deliveryStrategy),
                    isRunning = isRunning,
                    isAwaitingResponse = awaiting,
                    canProceed = effectiveCanProceed,
                    proceedArtifactUri = payload.proceedArtifactUri,
                    pendingInteraction = effectiveInteraction,
                    activeModel = run {
                        val catalog = currentModelCatalog
                        val sessionModel = payload.activeModel?.takeIf { it.isNotBlank() }
                        if (sessionModel != null) {
                            hasResolvedSessionModel = true
                        }
                        if (hasUserManuallySelectedModel) {
                            ModelDefaults.validatedActive(_uiState.value.activeModel, favoriteModel1, catalog)
                        } else {
                            val serverModel = sessionModel
                                ?: (if (!isCurrentDraft && !hasResolvedSessionModel) payload.desktopActiveModel?.takeIf { it.isNotBlank() } else null)
                            ModelDefaults.resolveActive(serverModel, _uiState.value.activeModel, favoriteModel1, favoriteModel2, catalog = catalog)
                        }
                    },
                    activeModelName = run {
                        val catalog = currentModelCatalog
                        if (hasUserManuallySelectedModel) {
                            val validated = ModelDefaults.validatedActive(_uiState.value.activeModel, favoriteModel1, catalog)
                            if (validated.equals(_uiState.value.activeModel, ignoreCase = true)) _uiState.value.activeModelName else null
                        } else {
                            val sessionModel = payload.activeModel?.takeIf { it.isNotBlank() }
                            val useDesktopFallback = sessionModel == null && !isCurrentDraft && !hasResolvedSessionModel
                            val serverModel = sessionModel
                                ?: (if (useDesktopFallback) payload.desktopActiveModel?.takeIf { it.isNotBlank() } else null)
                            val resolved = ModelDefaults.resolveActive(serverModel, _uiState.value.activeModel, favoriteModel1, favoriteModel2, catalog = catalog)
                            if (serverModel != null && !resolved.equals(serverModel, ignoreCase = true)) {
                                null
                            } else {
                                val serverName = if (sessionModel != null) {
                                    payload.activeModelName
                                } else if (useDesktopFallback) {
                                    payload.desktopActiveModelName
                                } else {
                                    null
                                }
                                serverName ?: _uiState.value.activeModelName
                            }
                        }
                    },
                    startedAt = payload.startedAt ?: _uiState.value.startedAt,
                    errorMessage = if (payload.hasError) payload.errorMessage else null,
                    trajectoryErrorSourceMessage = if (payload.hasError) payload.errorMessage?.takeIf { it.isNotBlank() } else null,
                    trajectoryErrorKind = if (payload.hasError) msgs.lastOrNull { it.isError }?.errorKind else null,
                    isLatestMessageError = isError,
                    hasMore = hasMore,
                    nextOffset = nextOffset,
                    turnOutline = resolvedOutline,
                    stepCount = if (payload.totalSteps > 0) payload.totalSteps else _uiState.value.stepCount,
                    totalTools = if (payload.totalTools > 0) payload.totalTools else _uiState.value.totalTools,
                    duration = payload.duration ?: _uiState.value.duration,
                    cascadeConfigRaw = payload.cascadeConfigRaw ?: _uiState.value.cascadeConfigRaw,
                    contextMeter = payload.contextMeter ?: _uiState.value.contextMeter,
                    suggestedResponses = if (!isRunning) payload.suggestedResponses.orEmpty() else emptyList(),
                    suggestedResponseSource = if (!isRunning && !payload.suggestedResponses.isNullOrEmpty()) (payload.suggestedResponseSource ?: "native") else "",
                    dismissedPredictedSuggestion = if (!isRunning && payload.suggestedResponses?.firstOrNull() == _uiState.value.dismissedPredictedSuggestion) _uiState.value.dismissedPredictedSuggestion else null,
                    activeFocus = payload.activeFocus,
                    activeFocusStartedAt = payload.activeFocusStartedAt,
                    activePlan = payload.activePlan,
                    branchOrigin = payload.branchOrigin ?: if (payload.totalSteps > 0 || msgs.isNotEmpty()) null else _uiState.value.branchOrigin,
                    sideQuestions = payload.sideQuestions.orEmpty(),
                    ciRuns = payload.ciRuns.orEmpty(),
                    isScheduledTask = payload.isScheduledTask || _uiState.value.isScheduledTask
                )
                if (wasSyncVisible) {
                    triggerJustSyncedPillIfNeeded(true)
                }
                if (!hasDeliveredFirstLiveSyncTick || wasKnownStale) {
                    hasDeliveredFirstLiveSyncTick = true
                    _entryLoadCompletedTick.value++
                }
                if (payload.parentConversationId.isNullOrBlank()) {
                    val interactionChanged = effectiveInteraction != null && (
                        prevInteraction?.stepIndex != effectiveInteraction.stepIndex ||
                            prevInteraction.type != effectiveInteraction.type ||
                            prevInteraction.sourceCascadeId != effectiveInteraction.sourceCascadeId
                    )
                    if (interactionChanged || (!prevCanProceed && effectiveCanProceed)) {
                        com.antigravity.mobile.ui.util.ForegroundCompletionHaptic.triggerIfNeeded(
                            context = prefs?.appContext,
                            cascadeId = _uiState.value.cascadeId,
                            stepCount = _uiState.value.stepCount,
                            kind = com.antigravity.mobile.ui.util.ForegroundHapticKind.ACTION_REQUIRED
                        )
                    }
                }

                if (isRunning) {
                    val stepCount = msgs.count { !it.isUser }
                    val planFocusSummary = buildPlanOrFocusAction(payload.activePlan, payload.activeFocus)
                    val pi = payload.pendingInteraction
                    val latestAction = when {
                        pi != null -> pi.notificationSummaryText
                            ?: if (pi.type.equals("ask_question", ignoreCase = true)) "询问用户".loc else "需要审批操作".loc
                        activeRunningTasks.hasBlockingTasks -> activeRunningTasks.blockingTasks.firstOrNull()?.displayCommand?.ifBlank { "正在执行后台任务...".loc } ?: "正在执行后台任务...".loc
                        !planFocusSummary.isNullOrBlank() -> planFocusSummary
                        lastMsg?.toolCalls?.isNotEmpty() == true -> "正在执行: ".loc + com.antigravity.mobile.ui.util.ToolLocalization.localizedName(lastMsg.toolCalls.lastOrNull()?.name ?: "操作".loc)
                        awaiting || lastMsg?.isUser == true -> "正在思考并组织回复...".loc
                        else -> "正在执行任务...".loc
                    }
                    liveActivityManager?.startOrUpdateActivity(
                        title = _uiState.value.title,
                        cascadeId = _uiState.value.cascadeId,
                        status = payload.status.ifBlank { "RUNNING" },
                        stepCount = maxOf(1, stepCount),
                        latestAction = latestAction,
                        runningTaskCount = activeRunningTasks.blockingTasks.size,
                        hasPendingAction = pi != null,
                        isOptimisticStart = !statusRunning,
                        isHighRiskAction = pi?.isHighRiskApproval == true,
                        pendingStepIndex = pi?.stepIndex,
                        pendingActionKind = pi?.type
                    )
                    ensureRunningFallbackPolling()
                } else if (wasRunning || liveActivityManager?.hasNotification(_uiState.value.cascadeId) == true) {
                    val finalStatus = LiveActivityStatusHelper.resolveFinalStatus(isError, payload.canProceed)
                    liveActivityManager?.endActivity(
                        cascadeId = _uiState.value.cascadeId,
                        finalStatus = finalStatus,
                        title = _uiState.value.title
                    )
                    stopRunningFallbackPolling()
                    if (isError) {
                        com.antigravity.mobile.data.service.AppReviewManager.recordFriction()
                        if (wasRunning && payload.parentConversationId.isNullOrBlank()) {
                            com.antigravity.mobile.ui.util.ForegroundCompletionHaptic.triggerIfNeeded(
                                context = prefs?.appContext,
                                cascadeId = _uiState.value.cascadeId,
                                stepCount = _uiState.value.stepCount,
                                kind = com.antigravity.mobile.ui.util.ForegroundHapticKind.ERROR
                            )
                        }
                    } else if (wasRunning && lastMsg != null && !lastMsg.isUser) {
                        if (payload.parentConversationId.isNullOrBlank()) {
                            com.antigravity.mobile.ui.util.ForegroundCompletionHaptic.triggerIfNeeded(
                                context = prefs?.appContext,
                                cascadeId = _uiState.value.cascadeId,
                                stepCount = _uiState.value.stepCount,
                                kind = com.antigravity.mobile.ui.util.ForegroundHapticKind.COMPLETED
                            )
                        }
                        com.antigravity.mobile.data.service.AppReviewManager.recordTurnCompleted(
                            cascadeId = _uiState.value.cascadeId,
                            anchorMessageId = lastMsg.id,
                            usedTools = payload.totalTools > 0 || lastMsg.toolCalls?.isNotEmpty() == true,
                            isQuietCheck = { !_uiState.value.isRunning && _uiState.value.pendingInteraction == null && _inputText.value.isBlank() }
                        )
                    }
                } else {
                    stopRunningFallbackPolling()
                }

                // 不再在流式 WebSocket 每帧更新时强推 _scrollToBottomTrigger，
                // 避免覆盖用户手动上滑中断自动跟底的锁定状态；增量跟底由 ChatScreen 在 !hasUserInteracted 时驱动。
                notifyConversationUpdated()
                saveSessionToCache()
            }
        }
    }
}

internal fun ChatViewModel.refresh(onComplete: (() -> Unit)? = null) {
    val cid = _uiState.value.cascadeId
    if (cid.isBlank() || cid.startsWith("local_draft_") || cid.startsWith("draft_")) {
        onComplete?.invoke()
        return
    }
    val expectedGeneration = sessionGeneration
    refreshJob?.cancel()
    _isRefreshing.value = true
    val job = viewModelScope.launch(start = CoroutineStart.LAZY) {
        val selfJob = coroutineContext[Job]
        try {
            apiClient.fetchMessages(cid, limit = 25)
                .onSuccess { payload ->
                    if (refreshJob === selfJob &&
                        sessionGeneration == expectedGeneration &&
                        !isStreamDetached &&
                        _uiState.value.cascadeId == cid
                    ) {
                        val incoming = payload.messages ?: emptyList()
                        val currentClientMaxStep = maxStepIndexOf(_uiState.value.messages)
                        val incomingMaxStep = maxStepIndexOf(incoming)
                        if (_uiState.value.messages.isNotEmpty() && shouldIgnoreStaleStepRegression(incomingMaxStep, currentClientMaxStep, allowExplicitReset = true)) {
                            return@onSuccess
                        }
                        val msgs = if (_uiState.value.messages.isNotEmpty()) {
                            mergeIncomingMessages(incoming)
                        } else {
                            sanitizeMessageOrder(incoming)
                        }
                        val lastMsg = msgs.lastOrNull()
                        val resolvedAttention = resolveIncomingAttentionFlags(
                            incomingErrorDismissed = payload.errorDismissed,
                            incomingInteractionDismissed = payload.interactionDismissed,
                            incomingProceedDismissed = payload.proceedDismissed,
                            incomingRev = payload.attentionRev
                        )
                        val isErrorRaw = lastMsg?.status.equals("error", ignoreCase = true) ||
                            payload.hasError ||
                            LiveActivityStatusHelper.isStatusError(payload.status)
                        val isError = isErrorRaw && !resolvedAttention.errorDismissed
                        val effectiveInteraction = if (resolvedAttention.interactionDismissed) null else payload.pendingInteraction
                        val effectiveCanProceed = payload.canProceed && !resolvedAttention.proceedDismissed
                        val wsFromPayload = payload.workspaceUri?.trimEnd('/')?.substringAfterLast('/')?.takeIf { it.isNotBlank() }

                        val hasEarliest = msgs.any { (it.stepIndex ?: extractStepIndex(it.id)) == 0 }
                        val hasExpandedHistory = incoming.isNotEmpty() && msgs.size > incoming.size
                        val hasMore = if (hasEarliest) false else if (hasExpandedHistory) _uiState.value.hasMore else payload.hasMore
                        val nextOffset = if (hasEarliest) 0 else if (hasExpandedHistory) _uiState.value.nextOffset else payload.nextOffset
                        val resolvedOutline = if (msgs.isEmpty()) emptyList() else (payload.turnOutline ?: _uiState.value.turnOutline)

                        val resolvedTitle = payload.title?.takeIf { it.isNotBlank() && it != "未命名会话".loc && it != "会话详情".loc }
                            ?: _uiState.value.title
                        val statusRunning = isStatusRunning(payload.status)
                        val awaiting = resolveAwaitingForPayload(msgs, statusRunning, isError)
                        val isRunning = statusRunning || awaiting
                        val wasRunning = _uiState.value.isRunning
                        val prevInteraction = _uiState.value.pendingInteraction
                        val prevCanProceed = _uiState.value.canProceed
                        val wasSyncVisible = _uiState.value.isSyncingLive || _uiState.value.isShowingCachedMessages || _uiState.value.syncFailureWhileCached != null || _uiState.value.isRetryingSync
                        val activeRunningTasks = filterRunningTasks(payload.runningTasks)

                        _uiState.value = _uiState.value.copy(
                            isLoading = false,
                            isShowingCachedMessages = false,
                            isSyncingLive = false,
                            syncFailureWhileCached = null,
                            isRetryingSync = false,
                            errorDismissed = resolvedAttention.errorDismissed,
                            interactionDismissed = resolvedAttention.interactionDismissed,
                            proceedDismissed = resolvedAttention.proceedDismissed,
                            title = resolvedTitle,
                            workspaceName = wsFromPayload ?: _uiState.value.workspaceName,
                            messages = msgs,
                            runningTasks = activeRunningTasks,
                            subagents = payload.subagents.orEmpty(),
                            hasRunningSubagents = payload.hasRunningSubagents || payload.subagents.orEmpty().any { it.isRunning || it.isWaiting },
                            swarmBrief = payload.swarm ?: _uiState.value.swarmBrief,
                            activeGuestShare = if (com.antigravity.mobile.data.service.DemoGateway.isEnabled) _uiState.value.activeGuestShare else payload.guestShare?.takeIf { !it.isRevoked },
                            parentConversationId = payload.parentConversationId?.takeIf { it.isNotBlank() },
                            subagentRole = payload.subagentRole,
                            subagentModel = payload.subagentModel?.takeIf { it.isNotBlank() }
                            ?: if (payload.parentConversationId.isNullOrBlank()) null else _uiState.value.subagentModel,
                            queuedMessages = syncQueuedMessages(payload.queuedMessages, msgs),
                            scheduledMessages = ScheduledPromptItem.sortItems(payload.scheduledMessages.orEmpty()),
                    queueDeliveryMode = payload.queueMode?.takeIf { it.isNotBlank() } ?: _uiState.value.queueDeliveryMode,
                    managedQueueEnabled = payload.managedQueueEnabled?.also { prefs?.managedQueueMergeEnabled = it } ?: (prefs?.managedQueueMergeEnabled ?: _uiState.value.managedQueueEnabled),
                    deliveryStrategy = payload.deliveryStrategy?.takeIf { it.isNotBlank() }?.let { raw ->
                        val norm = if (raw == "immediate") "immediate" else "queue"
                        prefs?.messageDeliveryStrategy = norm
                        norm
                    } ?: (prefs?.messageDeliveryStrategy ?: _uiState.value.deliveryStrategy),
                            isRunning = isRunning,
                            isAwaitingResponse = awaiting,
                            canProceed = effectiveCanProceed,
                            proceedArtifactUri = payload.proceedArtifactUri,
                            pendingInteraction = effectiveInteraction,
                            isLatestMessageError = isError,
                            hasMore = hasMore,
                            nextOffset = nextOffset,
                            turnOutline = resolvedOutline,
                            stepCount = payload.totalSteps,
                            totalTools = payload.totalTools,
                            duration = payload.duration ?: _uiState.value.duration,
                            cascadeConfigRaw = payload.cascadeConfigRaw ?: _uiState.value.cascadeConfigRaw,
                            suggestedResponses = if (!isRunning) payload.suggestedResponses.orEmpty() else emptyList(),
                            suggestedResponseSource = if (!isRunning && !payload.suggestedResponses.isNullOrEmpty()) (payload.suggestedResponseSource ?: "native") else "",
                            dismissedPredictedSuggestion = if (!isRunning && payload.suggestedResponses?.firstOrNull() == _uiState.value.dismissedPredictedSuggestion) _uiState.value.dismissedPredictedSuggestion else null,
                            activeFocus = payload.activeFocus,
                            activeFocusStartedAt = payload.activeFocusStartedAt,
                            activePlan = payload.activePlan,
                            branchOrigin = payload.branchOrigin ?: if (payload.totalSteps > 0 || msgs.isNotEmpty()) null else _uiState.value.branchOrigin,
                            sideQuestions = payload.sideQuestions.orEmpty(),
                            ciRuns = payload.ciRuns.orEmpty(),
                            isScheduledTask = payload.isScheduledTask || _uiState.value.isScheduledTask
                        )
                        if (wasSyncVisible) {
                            triggerJustSyncedPillIfNeeded(true)
                        }
                        if (payload.parentConversationId.isNullOrBlank()) {
                            val interactionChanged = effectiveInteraction != null && (
                                prevInteraction?.stepIndex != effectiveInteraction.stepIndex ||
                                    prevInteraction.type != effectiveInteraction.type ||
                                    prevInteraction.sourceCascadeId != effectiveInteraction.sourceCascadeId
                            )
                            if (interactionChanged || (!prevCanProceed && effectiveCanProceed)) {
                                com.antigravity.mobile.ui.util.ForegroundCompletionHaptic.triggerIfNeeded(
                                    context = prefs?.appContext,
                                    cascadeId = cid,
                                    stepCount = payload.totalSteps,
                                    kind = com.antigravity.mobile.ui.util.ForegroundHapticKind.ACTION_REQUIRED
                                )
                            }
                        }
                        if (isRunning) {
                            val stepCount = msgs.count { !it.isUser }
                            val planFocusSummary = buildPlanOrFocusAction(payload.activePlan, payload.activeFocus)
                            val pi = payload.pendingInteraction
                            val latestAction = when {
                                pi != null -> pi.notificationSummaryText
                                    ?: if (pi.type.equals("ask_question", ignoreCase = true)) "询问用户".loc else "需要审批操作".loc
                                activeRunningTasks.hasBlockingTasks -> activeRunningTasks.blockingTasks.firstOrNull()?.displayCommand?.ifBlank { "正在执行后台任务...".loc } ?: "正在执行后台任务...".loc
                                !planFocusSummary.isNullOrBlank() -> planFocusSummary
                                lastMsg?.toolCalls?.isNotEmpty() == true -> "正在执行: ".loc + com.antigravity.mobile.ui.util.ToolLocalization.localizedName(lastMsg.toolCalls.lastOrNull()?.name ?: "操作".loc)
                                awaiting || lastMsg?.isUser == true -> "正在思考并组织回复...".loc
                                else -> "正在执行任务...".loc
                            }
                            liveActivityManager?.startOrUpdateActivity(
                                title = resolvedTitle,
                                cascadeId = cid,
                                status = payload.status.ifBlank { "RUNNING" },
                                stepCount = maxOf(1, stepCount),
                                latestAction = latestAction,
                                runningTaskCount = activeRunningTasks.blockingTasks.size,
                                hasPendingAction = pi != null,
                                isOptimisticStart = !statusRunning,
                                isHighRiskAction = pi?.isHighRiskApproval == true,
                                pendingStepIndex = pi?.stepIndex,
                                pendingActionKind = pi?.type
                            )
                            ensureRunningFallbackPolling()
                        } else if (wasRunning || liveActivityManager?.hasNotification(cid) == true) {
                            val finalStatus = LiveActivityStatusHelper.resolveFinalStatus(isError, payload.canProceed)
                            liveActivityManager?.endActivity(cascadeId = cid, finalStatus = finalStatus, title = resolvedTitle)
                            stopRunningFallbackPolling()
                            if (isError) {
                                com.antigravity.mobile.data.service.AppReviewManager.recordFriction()
                                if (wasRunning && payload.parentConversationId.isNullOrBlank()) {
                                    com.antigravity.mobile.ui.util.ForegroundCompletionHaptic.triggerIfNeeded(
                                        context = prefs?.appContext,
                                        cascadeId = cid,
                                        stepCount = payload.totalSteps,
                                        kind = com.antigravity.mobile.ui.util.ForegroundHapticKind.ERROR
                                    )
                                }
                            } else if (wasRunning && lastMsg != null && !lastMsg.isUser) {
                                if (payload.parentConversationId.isNullOrBlank()) {
                                    com.antigravity.mobile.ui.util.ForegroundCompletionHaptic.triggerIfNeeded(
                                        context = prefs?.appContext,
                                        cascadeId = cid,
                                        stepCount = payload.totalSteps,
                                        kind = com.antigravity.mobile.ui.util.ForegroundHapticKind.COMPLETED
                                    )
                                }
                                com.antigravity.mobile.data.service.AppReviewManager.recordTurnCompleted(
                                    cascadeId = cid,
                                    anchorMessageId = lastMsg.id,
                                    usedTools = payload.totalTools > 0 || lastMsg.toolCalls?.isNotEmpty() == true,
                                    isQuietCheck = { !_uiState.value.isRunning && _uiState.value.pendingInteraction == null && _inputText.value.isBlank() }
                                )
                            }
                        } else {
                            stopRunningFallbackPolling()
                        }
                        notifyConversationUpdated()
                        saveSessionToCache()
                    }
                }
        } finally {
            if (refreshJob === selfJob) {
                refreshJob = null
                _isRefreshing.value = false
            }
            onComplete?.invoke()
        }
    }
    refreshJob = job
    job.start()
}

internal fun ChatViewModel.loadOlderMessages() {
    val state = _uiState.value
    val cascadeId = state.cascadeId
    if (cascadeId.isBlank() || !state.hasMore || state.isLoadingOlder) return

    val hasEarliest = state.messages.any { (it.stepIndex ?: extractStepIndex(it.id)) == 0 }
    if (hasEarliest) {
        _uiState.value = state.copy(hasMore = false, nextOffset = 0)
        return
    }

    _uiState.value = state.copy(isLoadingOlder = true)
    val startGen = sessionGeneration

    loadOlderJob?.cancel()
    loadOlderJob = viewModelScope.launch {
        apiClient.fetchMessages(cascadeId, limit = 15, offset = state.nextOffset)
            .onSuccess { payload ->
                if (sessionGeneration == startGen && _uiState.value.cascadeId == cascadeId) {
                    prefs?.updateDesktopActiveModel(payload.desktopActiveModel, payload.desktopActiveModelName)
                    val incoming = payload.messages ?: emptyList()
                    val existingIds = _uiState.value.messages.map { it.id }.toSet()
                    val uniqueOlder = incoming.filter { !existingIds.contains(it.id) }
                    val combined = sanitizeMessageOrder(uniqueOlder + _uiState.value.messages)

                    val containsEarliest = combined.any { (it.stepIndex ?: extractStepIndex(it.id)) == 0 }
                    val newHasMore = if (!payload.hasMore || uniqueOlder.isEmpty() || payload.nextOffset <= 0 || containsEarliest) {
                        false
                    } else {
                        payload.hasMore
                    }
                    val newNextOffset = if (!newHasMore) 0 else payload.nextOffset

                    _uiState.value = _uiState.value.copy(
                        messages = combined,
                        isLoadingOlder = false,
                        hasMore = newHasMore,
                        nextOffset = newNextOffset,
                        turnOutline = payload.turnOutline?.takeIf { it.isNotEmpty() } ?: _uiState.value.turnOutline,
                        stepCount = maxOf(_uiState.value.stepCount, payload.totalSteps),
                        totalTools = maxOf(_uiState.value.totalTools, payload.totalTools)
                    )
                    saveSessionToCache()
                }
            }
            .onFailure {
                if (sessionGeneration == startGen && _uiState.value.cascadeId == cascadeId) {
                    _uiState.value = _uiState.value.copy(isLoadingOlder = false)
                }
            }
    }
}

/**
 * 按需一次性补齐历史消息直至覆盖目标锚点（支持新网关 `fromOffset` 单请求直达，并向下兼容旧网关分页循环）。
 */
internal suspend fun ChatViewModel.loadMessagesThrough(
    targetMessageId: String,
    targetOffset: Int?
): Boolean {
    val initialState = _uiState.value
    val cascadeId = initialState.cascadeId
    val startGen = sessionGeneration
    if (cascadeId.isBlank()) return false
    if (initialState.messages.any { it.id == targetMessageId }) return true
    if (!initialState.hasMore) return false

    // 等待可能正在进行中的单页加载收尾，避免并发重复拉取
    var waitTries = 0
    while (_uiState.value.isLoadingOlder && waitTries < 25) {
        delay(40L)
        waitTries++
    }
    if (sessionGeneration != startGen || _uiState.value.cascadeId != cascadeId) return false
    if (_uiState.value.messages.any { it.id == targetMessageId }) return true
    if (!_uiState.value.hasMore || _uiState.value.isLoadingOlder) {
        return _uiState.value.messages.any { it.id == targetMessageId }
    }

    val hasEarliestNow = _uiState.value.messages.any { (it.stepIndex ?: extractStepIndex(it.id)) == 0 }
    if (hasEarliestNow) {
        _uiState.value = _uiState.value.copy(hasMore = false, nextOffset = 0)
        return _uiState.value.messages.any { it.id == targetMessageId }
    }

    // 目标靠近会话起点（≤ 15 条）时直接对齐到 0，避免顶部残留极短的「查看更早的消息」按钮
    val rawTarget = (targetOffset ?: 0).coerceAtLeast(0)
    val desiredStart = if (rawTarget <= 15) 0 else rawTarget

    _uiState.value = _uiState.value.copy(isLoadingOlder = true)
    var fetchedAny = false
    try {
        for (attempt in 0 until 12) {
            val cur = _uiState.value
            if (sessionGeneration != startGen || cur.cascadeId != cascadeId || !cur.hasMore) break
            if (cur.messages.any { it.id == targetMessageId }) break

            val effectiveFrom = if (cur.nextOffset <= desiredStart) 0 else desiredStart
            val result = apiClient.fetchMessages(
                cascadeId = cascadeId,
                limit = 50,
                offset = cur.nextOffset,
                fromOffset = effectiveFrom
            )
            val payload = result.getOrNull() ?: break
            if (sessionGeneration != startGen || _uiState.value.cascadeId != cascadeId) return false

            prefs?.updateDesktopActiveModel(payload.desktopActiveModel, payload.desktopActiveModelName)
            val incoming = payload.messages ?: emptyList()
            val latest = _uiState.value
            val existingIds = latest.messages.map { it.id }.toSet()
            val uniqueOlder = incoming.filter { !existingIds.contains(it.id) }
            val combined = if (uniqueOlder.isNotEmpty()) {
                fetchedAny = true
                sanitizeMessageOrder(uniqueOlder + latest.messages)
            } else {
                latest.messages
            }

            val containsEarliest = combined.any { (it.stepIndex ?: extractStepIndex(it.id)) == 0 }
            val newHasMore = if (!payload.hasMore || uniqueOlder.isEmpty() || payload.nextOffset <= 0 || containsEarliest) {
                false
            } else {
                payload.hasMore
            }
            val newNextOffset = if (!newHasMore) 0 else payload.nextOffset

            _uiState.value = latest.copy(
                messages = combined,
                hasMore = newHasMore,
                nextOffset = newNextOffset,
                turnOutline = payload.turnOutline?.takeIf { it.isNotEmpty() } ?: latest.turnOutline,
                stepCount = maxOf(latest.stepCount, payload.totalSteps),
                totalTools = maxOf(latest.totalTools, payload.totalTools)
            )

            if (!newHasMore || uniqueOlder.isEmpty()) break
        }
    } finally {
        if (_uiState.value.cascadeId == cascadeId) {
            _uiState.value = _uiState.value.copy(isLoadingOlder = false)
            if (fetchedAny) {
                saveSessionToCache()
            }
        }
    }

    val finalState = _uiState.value
    return finalState.messages.any { it.id == targetMessageId } || !finalState.hasMore
}

internal fun buildPlanOrFocusAction(plan: StepPlanItem?, focus: String?): String? {
    val cleanFocus = focus?.trim().orEmpty()
    if (plan != null && plan.items.isNotEmpty()) {
        val total = plan.effectiveTotalCount
        val prefix = if (total > 0) "${plan.effectiveDoneCount}/$total" else ""
        if (cleanFocus.isNotEmpty()) {
            return if (prefix.isNotEmpty()) "$prefix · $cleanFocus" else cleanFocus
        }
        val activeTitle = plan.items.firstOrNull { it.status == "in_progress" }?.title?.trim().orEmpty()
        if (activeTitle.isNotEmpty()) {
            return if (prefix.isNotEmpty()) "$prefix · $activeTitle" else activeTitle
        }
    }
    return cleanFocus.ifEmpty { null }
}
