package com.antigravity.mobile.ui.viewmodel

import com.antigravity.mobile.ui.util.loc
import android.net.Uri
import androidx.lifecycle.viewModelScope
import com.antigravity.mobile.data.model.*
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import java.util.UUID

internal fun isOptimisticMessageId(id: String): Boolean {
    return id.startsWith("opt_") || id.startsWith("optimistic-")
}

private data class AndroidUndoPriorContext(
    val hasPriorServerMessages: Boolean,
    val minAllowedStep: Int
)

private fun ChatViewModel.captureUndoPriorContext(message: GatewayMessageItem): AndroidUndoPriorContext {
    val all = _uiState.value.messages
    val idx = all.indexOfFirst { it.id == message.id }
    val preceding = if (idx >= 0) all.subList(0, idx) else all.filter { it.id != message.id }
    val priorServer = preceding.filterNot { isOptimisticMessageId(it.id) }
    val maxPriorStep = priorServer.mapNotNull { it.stepIndex ?: extractStepIndex(it.id) }.maxOrNull()
    return AndroidUndoPriorContext(
        hasPriorServerMessages = priorServer.isNotEmpty(),
        minAllowedStep = (maxPriorStep ?: -1) + 1
    )
}

private suspend fun ChatViewModel.waitForReadyCascadeId(maxWaitMs: Long = 6000L): String? {
    var waited = 0L
    while (waited < maxWaitMs) {
        val cid = _uiState.value.cascadeId
        if (cid.isNotBlank() && !cid.startsWith("local_draft_") && !cid.startsWith("draft_")) {
            return cid
        }
        if (!_uiState.value.isRunning && !_uiState.value.isAwaitingResponse) {
            break
        }
        delay(100L)
        waited += 100L
    }
    val finalCid = _uiState.value.cascadeId
    return if (finalCid.isNotBlank() && !finalCid.startsWith("local_draft_") && !finalCid.startsWith("draft_")) finalCid else null
}

private suspend fun ChatViewModel.resolveUndoStepIndex(
    message: GatewayMessageItem,
    prior: AndroidUndoPriorContext,
    cascadeId: String,
    allowReload: Boolean
): Pair<Int?, GatewayMessageItem?> {
    if (!isOptimisticMessageId(message.id)) {
        val direct = message.stepIndex ?: extractStepIndex(message.id)
        if (direct != null) return direct to message
    }

    val targetText = message.effectiveText.trim()
    val targetClientId = message.clientMessageId?.trim().orEmpty()

    fun findIn(list: List<GatewayMessageItem>): Pair<Int, GatewayMessageItem>? {
        val serverUsers = list.filter { !isOptimisticMessageId(it.id) && it.isUser }
        if (targetClientId.isNotEmpty() && !isOptimisticMessageId(targetClientId)) {
            val byCid = serverUsers.lastOrNull { it.clientMessageId == targetClientId }
            val step = byCid?.let { it.stepIndex ?: extractStepIndex(it.id) }
            if (byCid != null && step != null) return step to byCid
        }
        val byTail = serverUsers.lastOrNull { cand ->
            val step = cand.stepIndex ?: extractStepIndex(cand.id)
            step != null && step >= prior.minAllowedStep && cand.effectiveText.trim() == targetText
        }
        val tailStep = byTail?.let { it.stepIndex ?: extractStepIndex(it.id) }
        if (byTail != null && tailStep != null) return tailStep to byTail
        return null
    }

    findIn(_uiState.value.messages)?.let { return it.first to it.second }

    if (allowReload && cascadeId.isNotBlank()) {
        apiClient.fetchMessages(cascadeId, limit = 15).onSuccess { payload ->
            val incoming = sanitizeMessageOrder(payload.messages ?: emptyList())
            if (_uiState.value.cascadeId == cascadeId && incoming.isNotEmpty()) {
                _uiState.value = _uiState.value.copy(
                    messages = incoming,
                    stepCount = payload.totalSteps,
                    totalTools = payload.totalTools,
                    duration = payload.duration ?: _uiState.value.duration
                )
            }
            findIn(incoming)?.let { return it.first to it.second }
        }
    }

    if (!prior.hasPriorServerMessages) {
        return 0 to null
    }
    return null to null
}

internal fun ChatViewModel.requestUndo(message: GatewayMessageItem) {
    val rawCid = _uiState.value.cascadeId
    val isPendingDraftSend = (rawCid.startsWith("local_draft_") || rawCid.startsWith("draft_")) && _uiState.value.isRunning
    if (rawCid.isBlank() || ((rawCid.startsWith("local_draft_") || rawCid.startsWith("draft_")) && !isPendingDraftSend)) return

    undoPreviewJob?.cancel()
    val prior = captureUndoPriorContext(message)

    _uiState.value = _uiState.value.copy(
        activeUndoMessage = message,
        showConfirmUndoSheet = true,
        isLoadingRevertPreview = true,
        revertPreview = null,
        undoErrorMessage = null
    )

    val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    val startGen = sessionGeneration

    undoPreviewJob = viewModelScope.launch {
        fun isStillOwner(expectedCid: String? = null): Boolean {
            if (!isActive) return false
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return false
            if (sessionGeneration != startGen) return false
            if (expectedCid != null && _uiState.value.cascadeId != expectedCid) return false
            return true
        }
        val activeCid = waitForReadyCascadeId()
        if (!isStillOwner()) return@launch
        if (activeCid == null) {
            if (_uiState.value.cascadeId != rawCid) return@launch
            _uiState.value = _uiState.value.copy(
                isLoadingRevertPreview = false,
                revertPreview = RevertPreviewResponse(
                    cascadeId = rawCid,
                    stepIndex = 0,
                    targetStepIndex = -1,
                    files = emptyList(),
                    hasCodeChanges = false
                )
            )
            return@launch
        }
        if (!isStillOwner(activeCid)) return@launch

        val (resolvedStep, matchedMsg) = resolveUndoStepIndex(
            message = message,
            prior = prior,
            cascadeId = activeCid,
            allowReload = true
        )
        if (!isStillOwner(activeCid)) return@launch

        if (resolvedStep == null) {
            _uiState.value = _uiState.value.copy(
                isLoadingRevertPreview = false,
                revertPreview = RevertPreviewResponse(
                    cascadeId = activeCid,
                    stepIndex = prior.minAllowedStep.coerceAtLeast(0),
                    targetStepIndex = (prior.minAllowedStep - 1).coerceAtLeast(-1),
                    files = emptyList(),
                    hasCodeChanges = false
                )
            )
            return@launch
        }

        val updatedTarget = matchedMsg ?: message.copy(stepIndex = resolvedStep)
        _uiState.value = _uiState.value.copy(activeUndoMessage = updatedTarget)

        val res = apiClient.getRevertPreview(cascadeId = activeCid, stepIndex = resolvedStep)
        if (!isStillOwner(activeCid)) return@launch
        res.onSuccess { preview ->
            if (!isStillOwner(activeCid)) return@onSuccess
            _uiState.value = _uiState.value.copy(
                revertPreview = preview,
                isLoadingRevertPreview = false
            )
        }.onFailure {
            if (!isStillOwner(activeCid)) return@onFailure
            _uiState.value = _uiState.value.copy(
                isLoadingRevertPreview = false,
                revertPreview = RevertPreviewResponse(
                    cascadeId = activeCid,
                    stepIndex = resolvedStep,
                    targetStepIndex = (resolvedStep - 1).coerceAtLeast(-1),
                    files = emptyList(),
                    hasCodeChanges = false
                )
            )
        }
    }
}

internal fun ChatViewModel.confirmUndo(
    conversationOnly: Boolean = false,
    editedResendText: String? = null
) {
    val message = _uiState.value.activeUndoMessage ?: return
    if (_uiState.value.isReverting) return

    val trimmedEdited = editedResendText?.trim().orEmpty()
    val shouldResend = trimmedEdited.isNotEmpty()
    val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    val startGen = sessionGeneration
    val initialCid = _uiState.value.cascadeId

    undoPreviewJob?.cancel()
    undoPreviewJob = null
    val prior = captureUndoPriorContext(message)

    _uiState.value = _uiState.value.copy(
        isReverting = true,
        isLoadingRevertPreview = false,
        undoErrorMessage = null
    )

    viewModelScope.launch {
        fun isStillOwner(expectedCid: String? = null): Boolean {
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return false
            if (sessionGeneration != startGen) return false
            if (expectedCid != null && _uiState.value.cascadeId != expectedCid) return false
            return true
        }

        val activeCid = waitForReadyCascadeId()
        if (!isStillOwner()) return@launch
        if (activeCid == null) {
            if (_uiState.value.cascadeId != initialCid) return@launch
            if (!_uiState.value.isRunning && !_uiState.value.isAwaitingResponse) {
                if (!shouldResend) {
                    _inputText.value = message.effectiveText
                }
                pendingOptimisticMessageId = null
                _uiState.value = _uiState.value.copy(
                    messages = _uiState.value.messages.filterNot { it.id == message.id || isOptimisticMessageId(it.id) },
                    showConfirmUndoSheet = false,
                    isReverting = false,
                    activeUndoMessage = null,
                    revertPreview = null,
                    undoErrorMessage = null,
                    focusInputTrigger = if (shouldResend) _uiState.value.focusInputTrigger else _uiState.value.focusInputTrigger + 1
                )
                if (shouldResend) {
                    val restoredAttachments = message.effectiveImageDataList.map { bytes ->
                        AttachmentImage(
                            id = UUID.randomUUID().toString(),
                            uri = Uri.EMPTY,
                            bitmap = null,
                            byteArray = bytes,
                            mimeType = "image/jpeg"
                        )
                    }
                    sendMessage(
                        text = trimmedEdited,
                        attachments = restoredAttachments,
                        forceImmediate = true,
                        consumeDraftContextItems = false
                    )
                }
            } else {
                _uiState.value = _uiState.value.copy(
                    isReverting = false,
                    undoErrorMessage = "会话仍在创建中，请稍等片刻再试".loc
                )
            }
            return@launch
        }
        if (!isStillOwner(activeCid)) return@launch

        var (stepIndex, _) = resolveUndoStepIndex(
            message = message,
            prior = prior,
            cascadeId = activeCid,
            allowReload = true
        )
        if (!isStillOwner(activeCid)) return@launch
        if (stepIndex == null && (_uiState.value.isRunning || isOptimisticMessageId(message.id))) {
            delay(400L)
            if (!isStillOwner(activeCid)) return@launch
            stepIndex = resolveUndoStepIndex(
                message = message,
                prior = prior,
                cascadeId = activeCid,
                allowReload = true
            ).first
            if (!isStillOwner(activeCid)) return@launch
        }

        if (stepIndex == null) {
            _uiState.value = _uiState.value.copy(
                isReverting = false,
                undoErrorMessage = "消息刚发出尚未同步步骤编号，请稍等 1 秒后重试".loc
            )
            return@launch
        }

        val isFirstUserMessage = !prior.hasPriorServerMessages && stepIndex <= 0

        val res = apiClient.executeRevert(
            cascadeId = activeCid,
            stepIndex = stepIndex,
            conversationOnly = conversationOnly
        )
        res.onSuccess {
            if (!isStillOwner(activeCid)) {
                // User already switched chats or gateways while revert was in flight: never mutate the
                // newly active conversation's composer, messages, or send edited text into the wrong chat.
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch) {
                    viewModelScope.launch(kotlinx.coroutines.Dispatchers.IO) {
                        cacheManager?.deleteSession(activeCid)
                    }
                }
                return@onSuccess
            }
            lastLocalSendAtMs = 0L
            preSendMaxStepIndex = -1
            knownServerMessageIds = emptySet()
            revertedStepFloor = stepIndex
            revertedStepFloorUntilMs = System.currentTimeMillis() + 4_000L
            pendingOptimisticMessageId = null

            val restoredAttachments = message.effectiveImageDataList.map { bytes ->
                AttachmentImage(
                    id = UUID.randomUUID().toString(),
                    uri = Uri.EMPTY,
                    bitmap = null,
                    byteArray = bytes,
                    mimeType = "image/jpeg"
                )
            }

            if (!shouldResend) {
                draftSyncManager?.markRestoredFromUndo(activeCid)
                onInputTextChanged(message.effectiveText)
                val restoredQuotes = message.quotes.orEmpty()
                    .mapNotNull { q -> q.content.trim().takeIf { it.isNotEmpty() } }
                    .map { com.antigravity.mobile.data.model.ContextMentionItem.quote(it) }
                if (restoredQuotes.isNotEmpty()) {
                    val existing = _uiState.value.selectedContextItems
                    val merged = existing + restoredQuotes.filter { rq -> existing.none { it.isQuote && it.quoteText == rq.quoteText } }
                    _uiState.value = _uiState.value.copy(selectedContextItems = merged)
                }
                if (restoredAttachments.isNotEmpty()) {
                    _uiState.value = _uiState.value.copy(selectedImages = restoredAttachments)
                    prefs?.saveDraftImages(activeCid, restoredAttachments.map { it.byteArray })
                    prefs?.saveDraftImageMetas(activeCid, restoredAttachments.map { it.toPersistedMeta() })
                    restoredAttachments.forEach { att ->
                        draftSyncManager?.uploadDraftImageEagerly(activeCid, att.byteArray, att.mimeType)
                    }
                }
                draftSyncManager?.forcePushRestoredDraft(activeCid)
            }

            _uiState.value = _uiState.value.copy(
                showConfirmUndoSheet = false,
                isReverting = false,
                isRunning = false,
                isAwaitingResponse = false,
                activeUndoMessage = null,
                revertPreview = null,
                undoErrorMessage = null,
                focusInputTrigger = if (shouldResend) _uiState.value.focusInputTrigger else _uiState.value.focusInputTrigger + 1
            )

            if (isFirstUserMessage) {
                val emptyTitle = if (_uiState.value.workspaceName.isNotBlank() && _uiState.value.workspaceName != "Chat") {
                    _uiState.value.workspaceName
                } else {
                    "新对话".loc
                }
                _uiState.value = _uiState.value.copy(
                    messages = emptyList(),
                    stepCount = 0,
                    totalTools = 0,
                    duration = "0秒".loc,
                    isNewConversation = !shouldResend,
                    title = if (shouldResend) _uiState.value.title else emptyTitle
                )
                if (!shouldResend) {
                    viewModelScope.launch(kotlinx.coroutines.Dispatchers.IO) {
                        cacheManager?.updateSessionTitle(activeCid, emptyTitle)
                    }
                }
            } else {
                val filtered = _uiState.value.messages.filterNot { msg ->
                    if (msg.id == message.id || isOptimisticMessageId(msg.id)) {
                        true
                    } else {
                        val idx = msg.stepIndex ?: extractStepIndex(msg.id)
                        idx != null && idx >= stepIndex
                    }
                }
                _uiState.value = _uiState.value.copy(messages = filtered)
            }

            if (shouldResend) {
                sendMessage(
                    text = trimmedEdited,
                    attachments = restoredAttachments,
                    forceImmediate = true,
                    consumeDraftContextItems = false
                )
            } else {
                refreshMessages()
            }
        }.onFailure { err ->
            if (!isStillOwner(activeCid)) return@onFailure
            _uiState.value = _uiState.value.copy(
                isReverting = false,
                undoErrorMessage = "撤回失败: %s".loc(err.message.orEmpty())
            )
        }
    }
}
