package com.antigravity.mobile.ui.viewmodel

import androidx.lifecycle.viewModelScope
import com.antigravity.mobile.data.model.CockpitQuotaResponse
import com.antigravity.mobile.data.model.ModelDefaults
import com.antigravity.mobile.data.model.ProjectItem
import com.antigravity.mobile.data.model.ScheduledPromptItem
import com.antigravity.mobile.data.model.UploadState
import com.antigravity.mobile.data.service.updateCascadePermissionPreset
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale
import java.util.UUID

data class QuotaResetPresetInfo(
    val deliverAtMs: Long,
    val bucketLabel: String,
    val resetClockLabel: String,
    val isClaudePool: Boolean
)

private val QUOTA_RESET_CLOCK_FMT: DateTimeFormatter = DateTimeFormatter.ofPattern("HH:mm", Locale.US)
private const val QUOTA_CACHE_TTL_MS = 30_000L
private const val QUOTA_RESET_SAFETY_BUFFER_MS = 60_000L
private const val MIN_SCHEDULE_LEAD_MS = 35_000L
private val SCHEDULE_ATTACHMENT_ID_REGEX = Regex("/api/v1/attachments/([^/?#]+)", RegexOption.IGNORE_CASE)

/**
 * Resolves the next 5h quota reset time (`resetTime + 60s`) for [modelId] (`Gemini5h` vs `Claude5h`).
 * Returns `null` if no valid future 5h reset timestamp is available so the UI falls back to `3h`.
 */
internal fun resolveQuotaResetPresetFromResponse(
    quota: CockpitQuotaResponse?,
    modelId: String,
    nowMs: Long = System.currentTimeMillis(),
    zoneId: ZoneId = ZoneId.systemDefault()
): QuotaResetPresetInfo? {
    val account = quota?.currentAccount ?: return null
    val isClaude = ModelDefaults.isClaude(modelId)
    val bucket = if (isClaude) account.claude5h else account.gemini5h
    val resetMs = bucket?.resetEpochMs ?: return null
    val targetMs = resetMs + QUOTA_RESET_SAFETY_BUFFER_MS
    if (targetMs < nowMs + MIN_SCHEDULE_LEAD_MS) return null
    // Guard against unreasonable far-future values (> 30d)
    if (targetMs > nowMs + 30L * 24L * 3600L * 1000L) return null
    val clockLabel = runCatching {
        Instant.ofEpochMilli(targetMs).atZone(zoneId).format(QUOTA_RESET_CLOCK_FMT)
    }.getOrDefault("--:--")
    return QuotaResetPresetInfo(
        deliverAtMs = targetMs,
        bucketLabel = if (isClaude) "Claude 5h" else "Gemini 5h",
        resetClockLabel = clockLabel,
        isClaudePool = isClaude
    )
}

internal suspend fun ChatViewModel.resolveNextQuotaReset5h(
    modelId: String,
    forceRefresh: Boolean = false
): QuotaResetPresetInfo? {
    val nowMs = System.currentTimeMillis()
    val cached = cachedQuotaSnapshotForSchedule
    val quota = if (!forceRefresh && cached != null && (nowMs - cached.first) <= QUOTA_CACHE_TTL_MS) {
        cached.second
    } else {
        apiClient.fetchCockpitQuotas().getOrNull()?.also { fresh ->
            cachedQuotaSnapshotForSchedule = System.currentTimeMillis() to fresh
        } ?: cached?.second
    }
    return resolveQuotaResetPresetFromResponse(quota, modelId)
}

internal fun ChatViewModel.refreshScheduledPrompts() {
    val cid = _uiState.value.cascadeId
    if (cid.isBlank() || cid.startsWith("local_draft_") || cid.startsWith("draft_")) return
    val startGen = sessionGeneration
    viewModelScope.launch {
        apiClient.fetchScheduledPrompts(cid).onSuccess { resp ->
            if (sessionGeneration == startGen && _uiState.value.cascadeId == cid) {
                val sorted = ScheduledPromptItem.sortItems(resp.items)
                _uiState.update { state ->
                    state.copy(
                        scheduledMessages = sorted,
                        scheduledGraceWindowSec = resp.graceWindowSec.takeIf { it > 0 } ?: state.scheduledGraceWindowSec
                    )
                }
                saveSessionToCache()
                notifyConversationUpdated()
            }
        }
    }
}

internal suspend fun ChatViewModel.schedulePrompt(
    text: String,
    deliverAtMs: Long,
    triggerKind: String,
    model: String?,
    targetModelName: String?,
    consumeComposerDraft: Boolean = true
): Result<ScheduledPromptItem> {
    val state = _uiState.value
    val cid = state.cascadeId
    if (!state.parentConversationId.isNullOrBlank()) {
        return Result.failure(IllegalStateException("请先在当前对话发送首条消息后再预约定时发送".loc))
    }
    val isNewChat = cid.isBlank() || cid.startsWith("local_draft_") || cid.startsWith("draft_")
    val draftSession = if (isNewChat) prefs?.getLocalDraftSession(cid) else null
    val project = if (isNewChat) (currentDraftProject ?: draftSession?.project ?: ProjectItem.PURE_CHAT) else null
    val isPure = project?.isPureChat ?: true
    val targetProjectId = if (isNewChat && project != null) {
        if (isPure) "outside-of-project" else (project.rawId ?: (if (project.id != project.uri) project.id else null))
    } else null
    val targetWorkspaceUri = if (isNewChat && project != null) {
        if (isPure) "" else project.uri
    } else null
    val capturedDraftPermMode = if (isNewChat) state.localDraftPermissionMode?.takeIf { it.isNotBlank() } else null

    val images = if (consumeComposerDraft) state.selectedImages else emptyList()
    val files = if (consumeComposerDraft) state.selectedFiles else emptyList()
    val slashes = if (consumeComposerDraft) state.selectedSlashCommands else emptyList()
    val ctxItems = if (consumeComposerDraft) state.selectedContextItems else emptyList()
    val trimmed = text.trim()

    if (trimmed.isEmpty() && images.isEmpty() && files.isEmpty() && slashes.isEmpty() && ctxItems.isEmpty()) {
        return Result.failure(IllegalArgumentException("请输入要定时发送的提示词或添加附件".loc))
    }
    if (files.any { it.state == UploadState.FAILED }) {
        return Result.failure(IllegalStateException("有文件上传失败，请重试或移除后再预约".loc))
    }
    if (files.any { !it.isUploaded }) {
        return Result.failure(IllegalStateException("文件仍在上传，请稍候".loc))
    }

    val startGen = sessionGeneration
    val resolvedImages = resolveImagePayloadsForSend(images)
    val attachmentIds = files.mapNotNull { it.attachmentId }
    val draftScopeKey = if (consumeComposerDraft && cid.isNotBlank()) draftSyncManager?.scopeKeyFor(cid) else null
    val clientMsgId = "mgy-sched-${UUID.randomUUID()}"
    val resolvedModel = model?.trim()?.takeIf { it.isNotEmpty() }
    val resolvedModelName = targetModelName?.trim()?.takeIf { it.isNotEmpty() }
        ?: resolvedModel?.let { ModelDefaults.displayName(it, currentModelCatalog?.models.orEmpty()) }

    val result = apiClient.createScheduledPrompt(
        cascadeId = if (isNewChat) "" else cid,
        deliverAtMs = deliverAtMs,
        triggerKind = triggerKind,
        text = trimmed,
        model = resolvedModel,
        targetModelName = resolvedModelName,
        images = resolvedImages.inlineImages,
        attachmentIds = attachmentIds,
        mediaAttachmentIds = resolvedImages.mediaAttachmentIds,
        slashCommands = slashes.map { it.name },
        contextItems = ctxItems,
        draftScopeKey = draftScopeKey,
        clientMessageId = clientMsgId,
        createNew = isNewChat,
        workspaceUri = targetWorkspaceUri,
        projectId = targetProjectId,
        cloud = isNewChat && (project?.isCloud == true),
        backend = if (isNewChat) project?.backend else null
    )

    return result.mapCatching { resp ->
        val created = resp.item ?: throw IllegalStateException(resp.error?.ifBlank { null } ?: "定时发送预约失败".loc)
        val materializedCid = resp.cascadeId?.trim()?.takeIf { it.isNotEmpty() }
            ?: created.cascadeId.trim().ifEmpty { cid }
        val updatedPerm = if (isNewChat && capturedDraftPermMode != null && materializedCid.isNotEmpty()) {
            apiClient.updateCascadePermissionPreset(materializedCid, capturedDraftPermMode).getOrNull()
        } else null

        withContext(Dispatchers.Main.immediate) {
            if (sessionGeneration == startGen && _uiState.value.cascadeId == cid) {
                val submittedAttIds = if (consumeComposerDraft) {
                    buildSet {
                        images.mapNotNull { it.attachmentId?.trim()?.lowercase()?.takeIf { id -> id.isNotEmpty() } }
                            .forEach { add(it) }
                        files.mapNotNull { it.attachmentId?.trim()?.lowercase()?.takeIf { id -> id.isNotEmpty() } }
                            .forEach { add(it) }
                    }
                } else emptySet()

                if (isNewChat && materializedCid.isNotEmpty()) {
                    materializedProject = currentDraftProject ?: project
                    currentDraftProject = null
                    prefs?.let { p ->
                        if (cid.isNotBlank()) {
                            p.deleteLocalDraftSession(cid)
                            p.clearDraftText(cid)
                            p.clearDraftImages(cid)
                            p.clearDraftFiles(cid)
                        }
                        p.clearDraftText(materializedCid)
                        p.clearDraftImages(materializedCid)
                        p.clearDraftFiles(materializedCid)
                        p.setLastViewTime(materializedCid, System.currentTimeMillis())
                    }
                    draftSyncManager?.onLocalDraftSent(
                        scopeKey = draftScopeKey,
                        newCascadeId = materializedCid,
                        sendRemoteTombstone = cid.startsWith("local_draft_"),
                        submittedText = if (consumeComposerDraft) trimmed else null,
                        submittedAttachmentIds = if (consumeComposerDraft) submittedAttIds else null
                    )
                    ChatScrollBookmarkStore.clear(materializedCid)
                    if (consumeComposerDraft) {
                        _inputText.value = ""
                    }
                    val previewTitle = if (trimmed.isNotEmpty()) {
                        if (trimmed.length > 48) trimmed.take(45) + "..." else trimmed
                    } else if (isPure) {
                        if (project?.isCloud == true) "云端对话".loc else "新对话".loc
                    } else {
                        project?.name ?: "新对话".loc
                    }
                    val wsName = if (isPure) "Chat" else (project?.name ?: "Chat")
                    _uiState.update { cur ->
                        val merged = ScheduledPromptItem.sortItems(
                            cur.scheduledMessages.filterNot { it.id == created.id } + created
                        )
                        cur.copy(
                            cascadeId = materializedCid,
                            title = previewTitle,
                            workspaceName = wsName,
                            isNewConversation = false,
                            permissionState = updatedPerm ?: cur.permissionState,
                            localDraftPermissionMode = if (updatedPerm != null) null else cur.localDraftPermissionMode,
                            scheduledMessages = merged,
                            scheduledGraceWindowSec = resp.graceWindowSec.takeIf { it > 0 } ?: cur.scheduledGraceWindowSec,
                            selectedImages = if (consumeComposerDraft) emptyList() else cur.selectedImages,
                            selectedFiles = if (consumeComposerDraft) emptyList() else cur.selectedFiles,
                            selectedSlashCommands = if (consumeComposerDraft) emptyList() else cur.selectedSlashCommands,
                            selectedContextItems = if (consumeComposerDraft) emptyList() else cur.selectedContextItems
                        )
                    }
                    draftSyncManager?.setActiveComposer(materializedCid)
                    refreshActiveDraftConflict()
                    wsClient.connect(materializedCid)
                    ensureWebSocketObserving()
                } else {
                    if (consumeComposerDraft) {
                        prefs?.clearDraftText(cid)
                        prefs?.clearDraftImages(cid)
                        prefs?.clearDraftFiles(cid)
                        draftSyncManager?.onLocalDraftSent(
                            draftScopeKey,
                            newCascadeId = cid,
                            submittedText = trimmed,
                            submittedAttachmentIds = submittedAttIds
                        )
                        _inputText.value = ""
                    }
                    _uiState.update { cur ->
                        val merged = ScheduledPromptItem.sortItems(
                            cur.scheduledMessages.filterNot { it.id == created.id } + created
                        )
                        cur.copy(
                            scheduledMessages = merged,
                            scheduledGraceWindowSec = resp.graceWindowSec.takeIf { it > 0 } ?: cur.scheduledGraceWindowSec,
                            selectedImages = if (consumeComposerDraft) emptyList() else cur.selectedImages,
                            selectedFiles = if (consumeComposerDraft) emptyList() else cur.selectedFiles,
                            selectedSlashCommands = if (consumeComposerDraft) emptyList() else cur.selectedSlashCommands,
                            selectedContextItems = if (consumeComposerDraft) emptyList() else cur.selectedContextItems
                        )
                    }
                }
                saveSessionToCache()
                notifyConversationUpdated()
            }
        }
        created
    }
}

internal suspend fun ChatViewModel.updateScheduledPrompt(
    item: ScheduledPromptItem,
    text: String,
    deliverAtMs: Long,
    triggerKind: String,
    model: String?,
    targetModelName: String?
): Result<ScheduledPromptItem> {
    val cid = _uiState.value.cascadeId.ifBlank { item.cascadeId }
    if (cid.isBlank()) return Result.failure(IllegalStateException("无效的会话 ID".loc))
    val trimmed = text.trim()
    if (trimmed.isEmpty() && item.effectiveAttachmentCount <= 0) {
        return Result.failure(IllegalArgumentException("请输入要定时发送的提示词".loc))
    }
    val startGen = sessionGeneration
    val resolvedModel = model?.trim()
    val resolvedModelName = targetModelName?.trim()?.takeIf { it.isNotEmpty() }
        ?: resolvedModel?.takeIf { it.isNotEmpty() }?.let {
            ModelDefaults.displayName(it, currentModelCatalog?.models.orEmpty())
        }

    val result = apiClient.updateScheduledPrompt(
        id = item.id,
        cascadeId = cid,
        text = trimmed,
        deliverAtMs = deliverAtMs,
        triggerKind = triggerKind,
        model = resolvedModel,
        targetModelName = resolvedModelName
    )

    return result.mapCatching { resp ->
        val updated = resp.item ?: throw IllegalStateException(resp.error?.ifBlank { null } ?: "更新定时发送失败".loc)
        withContext(Dispatchers.Main.immediate) {
            if (sessionGeneration == startGen && _uiState.value.cascadeId == cid) {
                _uiState.update { cur ->
                    val next = ScheduledPromptItem.sortItems(
                        cur.scheduledMessages.map { if (it.id == updated.id) updated else it }
                    )
                    cur.copy(scheduledMessages = next)
                }
                saveSessionToCache()
                notifyConversationUpdated()
            }
        }
        updated
    }
}

internal fun ChatViewModel.sendScheduledPromptNow(
    item: ScheduledPromptItem,
    onFeedback: ((String) -> Unit)? = null
) {
    val cid = _uiState.value.cascadeId.ifBlank { item.cascadeId }
    if (cid.isBlank()) return
    if (!inFlightScheduledActionIds.add(item.id)) return
    val startGen = sessionGeneration

    _uiState.update { cur ->
        cur.copy(
            scheduledMessages = cur.scheduledMessages.map {
                if (it.id == item.id) it.copy(status = ScheduledPromptItem.STATUS_DISPATCHING) else it
            }
        )
    }

    viewModelScope.launch {
        try {
            val res = apiClient.sendScheduledPromptNow(id = item.id, cascadeId = cid)
            if (sessionGeneration != startGen || _uiState.value.cascadeId != cid) return@launch
            res.onSuccess { resp ->
                val resolvedCid = resp.cascadeId?.trim()?.takeIf { it.isNotEmpty() } ?: cid
                val switched = resolvedCid != cid
                _uiState.update { cur ->
                    cur.copy(
                        cascadeId = resolvedCid,
                        scheduledMessages = cur.scheduledMessages.filterNot { it.id == item.id },
                        isRunning = true,
                        isAwaitingResponse = true
                    )
                }
                if (switched) {
                    wsClient.connect(resolvedCid)
                    ensureWebSocketObserving()
                }
                awaitingStartedAtMs = System.currentTimeMillis()
                hasObservedServerRunningForAwaiting = false
                ensureRunningFallbackPolling()
                apiClient.invalidateMessagesEtagCache(resolvedCid)
                saveSessionToCache()
                notifyConversationUpdated()
                onFeedback?.invoke("已立即发送".loc)
                refreshMessages()
            }.onFailure { err ->
                refreshScheduledPrompts()
                val msg = err.message?.takeIf { it.isNotBlank() } ?: "发送失败".loc
                onFeedback?.invoke("立即发送失败: %s".loc(msg))
            }
        } finally {
            inFlightScheduledActionIds.remove(item.id)
        }
    }
}

internal fun restoreDeletedScheduledPrompt(
    current: List<ScheduledPromptItem>,
    failedItem: ScheduledPromptItem
): List<ScheduledPromptItem> {
    val merged = if (current.any { it.id == failedItem.id }) current else current + failedItem
    return ScheduledPromptItem.sortItems(merged)
}

internal fun ChatViewModel.deleteScheduledPrompt(
    item: ScheduledPromptItem,
    onFeedback: ((String) -> Unit)? = null
) {
    val cid = _uiState.value.cascadeId.ifBlank { item.cascadeId }
    if (cid.isBlank()) return
    if (!inFlightScheduledActionIds.add(item.id)) return
    val startGen = sessionGeneration

    _uiState.update { cur ->
        cur.copy(scheduledMessages = cur.scheduledMessages.filterNot { it.id == item.id })
    }

    viewModelScope.launch {
        try {
            val res = apiClient.deleteScheduledPrompt(id = item.id, cascadeId = cid)
            if (sessionGeneration != startGen || _uiState.value.cascadeId != cid) return@launch
            res.onSuccess {
                saveSessionToCache()
                notifyConversationUpdated()
            }.onFailure { err ->
                _uiState.update { cur ->
                    cur.copy(scheduledMessages = restoreDeletedScheduledPrompt(cur.scheduledMessages, item))
                }
                val msg = err.message?.takeIf { it.isNotBlank() } ?: "删除失败".loc
                onFeedback?.invoke("删除定时发送失败: %s".loc(msg))
            }
        } finally {
            inFlightScheduledActionIds.remove(item.id)
        }
    }
}

/**
 * Resolves thumbnail / full image URLs attached to a [ScheduledPromptItem], supporting
 * gateway `/api/v1/attachments/{id}` endpoints as well as standard media paths.
 */
internal fun ChatViewModel.resolveScheduledMediaUrl(raw: String, thumb: Boolean = true): String? {
    val clean = raw.trim()
    if (clean.isEmpty()) return null
    val match = SCHEDULE_ATTACHMENT_ID_REGEX.find(clean)
    if (match != null) {
        val attId = match.groupValues.getOrNull(1)?.trim().orEmpty()
        if (attId.isNotEmpty()) {
            return apiClient.attachmentPreviewUrl(attId, previewThumb = thumb)
        }
    }
    return resolveMediaUrl(clean)
}
