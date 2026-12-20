package com.antigravity.mobile.ui.viewmodel

import com.antigravity.mobile.ui.util.loc
import androidx.lifecycle.viewModelScope
import com.antigravity.mobile.data.model.AttachmentFile
import com.antigravity.mobile.data.model.ContextMentionItem
import com.antigravity.mobile.data.model.ConversationItem
import com.antigravity.mobile.data.model.ConversationStatus
import com.antigravity.mobile.data.model.SideQuestionCardItem
import com.antigravity.mobile.data.model.SlashCommandOption
import com.antigravity.mobile.data.model.UploadState
import com.antigravity.mobile.data.service.*
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

internal fun ChatViewModel.refreshPermissionSettings() {
    val curState = _uiState.value
    val queryCid = if (curState.isPermissionDraftSession) null else curState.cascadeId
    val gen = ++permissionRequestGen
    viewModelScope.launch {
        apiClient.fetchPermissionSettings(cascadeId = queryCid).onSuccess { st ->
            if (gen == permissionRequestGen) {
                lastConfirmedPermissionState = st
                _uiState.value = _uiState.value.copy(permissionState = st)
            }
        }
    }
}

internal fun ChatViewModel.refreshProjectTrust() {
    val cid = _uiState.value.cascadeId
    if (cid.isBlank() || cid.startsWith("local_draft_")) return
    viewModelScope.launch {
        apiClient.fetchProjectTrustStatus(cascadeId = cid).onSuccess { st ->
            if (_uiState.value.cascadeId == cid) {
                _uiState.value = _uiState.value.copy(trustStatus = st)
            }
        }
    }
}

internal fun ChatViewModel.trustCurrentProject(onDone: ((String) -> Unit)? = null) {
    val st = _uiState.value.trustStatus
    val cid = _uiState.value.cascadeId
    if (_uiState.value.isUpdatingTrust) return
    _uiState.value = _uiState.value.copy(isUpdatingTrust = true)
    viewModelScope.launch {
        apiClient.setWorkspaceTrust(
            cascadeId = cid.ifBlank { null },
            projectId = st?.projectId,
            trusted = true
        ).onSuccess { updated ->
            if (_uiState.value.cascadeId == cid) {
                _uiState.value = _uiState.value.copy(trustStatus = updated, isUpdatingTrust = false)
            }
            onDone?.invoke("已信任工作区".loc)
        }.onFailure { err ->
            if (_uiState.value.cascadeId == cid) {
                _uiState.value = _uiState.value.copy(
                    isUpdatingTrust = false,
                    attachmentNotice = "授予工作区信任失败: %s".loc(err.message.orEmpty())
                )
            }
        }
    }
}

internal fun ChatViewModel.setConversationPermissionMode(
    mode: String,
    bypassShareRiskConfirm: Boolean = false,
    onDone: ((String) -> Unit)? = null
) {
    val norm = mode.trim().lowercase()
    val cur = _uiState.value
    if (cur.isPermissionDraftSession) {
        val nextDraft = if (norm.isEmpty() || norm == "inherit" || norm == "global") {
            null
        } else {
            com.antigravity.mobile.data.model.PermissionStateResponse.canonicalMode(norm)
        }
        _uiState.value = cur.copy(localDraftPermissionMode = nextDraft)
        val label = if (nextDraft == null) cur.permissionState.localizedGlobalLabel else com.antigravity.mobile.data.model.PermissionStateResponse.localizedLabel(nextDraft)
        onDone?.invoke("权限档位已切换为「%s」".loc(label))
        return
    }
    val cid = cur.cascadeId
    val rollbackState = lastConfirmedPermissionState ?: cur.permissionState
    val previousDraftMode = cur.localDraftPermissionMode
    val globalMode = rollbackState.effectiveGlobalMode
    val globalLabel = com.antigravity.mobile.data.model.PermissionStateResponse.localizedLabel(globalMode)
    val isInherit = norm.isEmpty() || norm == "inherit" || norm == "global"
    val targetMode = if (isInherit) globalMode else com.antigravity.mobile.data.model.PermissionStateResponse.canonicalMode(norm)

    // Mandatory share-mode risk confirmation gate (B4):
    // When a public share is active on this conversation, elevating effective permission to Auto or Turbo
    // (including via "inherit" when global is Auto/Turbo) MUST confirm via the dedicated share risk dialog.
    val activeShare = cur.activeGuestShare
    val isTargetElevated = targetMode == "auto" || targetMode == "turbo"
    val currentEffective = cur.effectiveConversationPermissionMode
    if (!bypassShareRiskConfirm && activeShare != null && activeShare.isActive && isTargetElevated && currentEffective != targetMode) {
        _uiState.value = cur.copy(
            guestShareRiskPrompt = com.antigravity.mobile.data.model.GuestShareElevatedRiskPrompt(
                targetPermission = targetMode,
                isFromReadOnlyResume = false,
                requestedRawMode = norm,
                shareId = activeShare.shareId
            )
        )
        return
    }

    val targetLabel = com.antigravity.mobile.data.model.PermissionStateResponse.localizedLabel(targetMode)
    val optimisticState = com.antigravity.mobile.data.model.PermissionStateResponse(
        ok = true,
        mode = targetMode,
        preset = when (targetMode) {
            "strict" -> "strict"
            "default" -> "sandbox"
            else -> "auto"
        },
        label = targetLabel,
        isUnlocked = targetMode != "strict",
        globalMode = globalMode,
        globalLabel = globalLabel,
        cascadeId = cid,
        cascadeMode = if (isInherit) null else targetMode,
        isCascadeOverride = !isInherit,
        consolidatedPresets = rollbackState.consolidatedPresets
    )

    val gen = ++permissionRequestGen
    _uiState.value = cur.copy(
        permissionState = optimisticState,
        localDraftPermissionMode = null,
        activeGuestShare = cur.activeGuestShare?.copy(permissionMode = targetMode)
    )
    viewModelScope.launch {
        apiClient.updateCascadePermissionPreset(cid, norm).onSuccess { st ->
            if (gen == permissionRequestGen) {
                lastConfirmedPermissionState = st
                val resolvedPerm = when (st.effectiveMode) {
                    "auto", "smart_auto" -> "auto"
                    "turbo" -> "turbo"
                    else -> "strict"
                }
                if (DemoGateway.isEnabled || prefs?.isDemoMode == true) {
                    DemoGuestShareStore.syncPermission(cid, resolvedPerm)
                }
                _uiState.value = _uiState.value.copy(
                    permissionState = st,
                    localDraftPermissionMode = null,
                    activeGuestShare = _uiState.value.activeGuestShare?.copy(permissionMode = resolvedPerm)
                )
            }
            onDone?.invoke("权限档位已切换为「%s」".loc(st.localizedEffectiveLabel))
        }.onFailure { err ->
            if (gen == permissionRequestGen) {
                val rollbackPerm = when (rollbackState.effectiveMode) {
                    "auto", "smart_auto" -> "auto"
                    "turbo" -> "turbo"
                    else -> "strict"
                }
                _uiState.value = _uiState.value.copy(
                    permissionState = rollbackState,
                    localDraftPermissionMode = previousDraftMode,
                    activeGuestShare = _uiState.value.activeGuestShare?.copy(permissionMode = rollbackPerm),
                    attachmentNotice = "单对话审核模式切换失败: %s".loc(err.message.orEmpty())
                )
            }
        }
    }
}

internal fun ChatViewModel.setPermissionPreset(preset: String, onDone: ((String) -> Unit)? = null) {
    val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    val gen = ++permissionRequestGen
    viewModelScope.launch {
        apiClient.updatePermissionPreset(preset).onSuccess { st ->
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch || gen != permissionRequestGen) return@onSuccess
            lastConfirmedPermissionState = st
            _uiState.value = _uiState.value.copy(permissionState = st)
            onDone?.invoke("权限档位已切换为「%s」".loc(st.localizedEffectiveLabel))
        }.onFailure { err ->
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch || gen != permissionRequestGen) return@onFailure
            _uiState.value = _uiState.value.copy(attachmentNotice = "切换权限失败: %s".loc(err.message.orEmpty()))
        }
    }
}

internal fun ChatViewModel.openMentionPicker(query: String = "", manual: Boolean = false) {
    isMentionPickerManual = manual
    isMentionPickerDismissedForCurrentAt = false
    _uiState.value = _uiState.value.copy(showMentionPicker = true, mentionQuery = query)
    searchContextMentions(query)
}

internal fun ChatViewModel.closeMentionPicker(userDismissed: Boolean = false) {
    mentionSearchJob?.cancel()
    mentionSearchJob = null
    isMentionPickerManual = false
    if (userDismissed) {
        isMentionPickerDismissedForCurrentAt = true
    }
    _uiState.value = _uiState.value.copy(showMentionPicker = false, isLoadingMentions = false)
}

internal fun ChatViewModel.searchContextMentions(query: String) {
    val cid = _uiState.value.cascadeId
    val wsFolder = _uiState.value.workspaceFolder
    val wsUri = wsFolder?.takeIf { it.isNotBlank() }?.let { if (it.startsWith("file://")) it else "file://$it" }
    _uiState.value = _uiState.value.copy(mentionQuery = query, isLoadingMentions = true)
    mentionSearchJob?.cancel()
    mentionSearchJob = viewModelScope.launch {
        delay(150L)
        apiClient.fetchContextMentions(query, cid, wsUri)
            .onSuccess { items ->
                if (_uiState.value.cascadeId == cid) {
                    _uiState.value = _uiState.value.copy(mentionCandidates = items, isLoadingMentions = false)
                }
            }
            .onFailure {
                if (_uiState.value.cascadeId == cid) {
                    _uiState.value = _uiState.value.copy(mentionCandidates = emptyList(), isLoadingMentions = false)
                }
            }
    }
}

internal fun ChatViewModel.addContextMention(item: ContextMentionItem) {
    isMentionPickerManual = false
    isMentionPickerDismissedForCurrentAt = false
    val cur = _uiState.value.selectedContextItems
    if (cur.none { it.id == item.id }) {
        _uiState.value = _uiState.value.copy(
            selectedContextItems = cur + item,
            showMentionPicker = false
        )
    } else {
        _uiState.value = _uiState.value.copy(showMentionPicker = false)
    }
}

internal fun ChatViewModel.removeContextMention(id: String) {
    _uiState.value = _uiState.value.copy(
        selectedContextItems = _uiState.value.selectedContextItems.filterNot { it.id == id }
    )
}

internal fun ChatViewModel.addQuote(rawText: String) {
    val normalized = rawText.trim()
    if (normalized.isEmpty()) return
    isMentionPickerManual = false
    isMentionPickerDismissedForCurrentAt = false
    val cur = _uiState.value.selectedContextItems
    if (cur.none { it.isQuote && it.quoteText == normalized }) {
        _uiState.value = _uiState.value.copy(
            selectedContextItems = cur + ContextMentionItem.quote(normalized),
            showMentionPicker = false,
            focusInputTrigger = _uiState.value.focusInputTrigger + 1
        )
    } else {
        _uiState.value = _uiState.value.copy(
            showMentionPicker = false,
            focusInputTrigger = _uiState.value.focusInputTrigger + 1
        )
    }
}

internal fun ChatViewModel.forkConversationAt(
    stepIndex: Int,
    createWorktree: Boolean,
    onForked: (String) -> Unit
) {
    val cid = _uiState.value.cascadeId
    if (cid.isBlank() || cid.startsWith("local_draft_")) return
    val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    viewModelScope.launch {
        apiClient.forkConversation(cid, stepIndex, createWorktree).onSuccess { resp ->
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch || _uiState.value.cascadeId != cid) return@onSuccess
            val newId = resp.cascadeId
            if (!newId.isNullOrBlank()) {
                onForked(newId)
            } else {
                _uiState.value = _uiState.value.copy(attachmentNotice = resp.error ?: "分叉未返回新会话".loc)
            }
        }.onFailure { err ->
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch || _uiState.value.cascadeId != cid) return@onFailure
            _uiState.value = _uiState.value.copy(attachmentNotice = "分叉失败: %s".loc(err.message.orEmpty()))
        }
    }
}

internal fun ChatViewModel.sendTaskToBackground(stepIndex: Int, onNotice: (String) -> Unit) {
    val cid = _uiState.value.cascadeId
    if (cid.isBlank()) return
    viewModelScope.launch {
        apiClient.sendStepsToBackground(cid, listOf(stepIndex)).onSuccess { ok ->
            onNotice(if (ok) "已转入后台执行".loc else "当前上游版本暂不支持步骤级转后台".loc)
        }.onFailure { err ->
            onNotice("转后台失败: %s".loc(err.message.orEmpty()))
        }
    }
}

/** 发起旁路提问分支（可选 stepIndex 精准继承至该条消息及之前上下文、可选 model 仅作用于本条旁路不改主会话模型），支持附带图片、文件与 @ 上下文，成功后立即进入完整分支会话。 */
internal suspend fun ChatViewModel.startBtwAndOpen(
    question: String,
    stepIndex: Int? = null,
    quote: String? = null,
    model: String? = null,
    images: List<AttachmentImage> = emptyList(),
    files: List<AttachmentFile> = emptyList(),
    contextItems: List<ContextMentionItem> = emptyList(),
    onOpened: (cascadeId: String, title: String) -> Unit
): Boolean {
    val trimmedQ = question.trim()
    val trimmedQuote = quote?.trim().orEmpty()
    if (files.any { it.state == UploadState.FAILED }) {
        _uiState.value = _uiState.value.copy(attachmentNotice = "有文件上传失败，请重试或移除后再发送".loc)
        return false
    }
    if (files.any { !it.isUploaded }) {
        _uiState.value = _uiState.value.copy(attachmentNotice = "文件仍在上传，请稍候".loc)
        return false
    }
    val attachmentIds = files.mapNotNull { it.attachmentId }
    val hasExtras = images.isNotEmpty() || attachmentIds.isNotEmpty() || contextItems.isNotEmpty()
    if (trimmedQ.isEmpty() && trimmedQuote.isEmpty() && !hasExtras) return false
    val state = _uiState.value
    val parentId = state.cascadeId
    if (parentId.isBlank() || parentId.startsWith("local_draft_") || parentId.startsWith("draft_")) {
        _uiState.value = state.copy(attachmentNotice = "请先在主会话发送至少一条消息后再发起旁路提问".loc)
        return false
    }
    if (state.isStartingBtw) return false
    val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    _uiState.value = state.copy(isStartingBtw = true)
    return try {
        val resolvedImages = resolveImagePayloadsForSend(images, forBtw = true)
        val requestedModel = model?.trim()?.takeIf { it.isNotEmpty() } ?: state.activeModel
        val res = apiClient.startBtwSideQuestion(
            parentCascadeId = parentId,
            question = trimmedQ,
            quote = trimmedQuote.ifEmpty { null },
            stepIndex = stepIndex,
            model = requestedModel,
            images = resolvedImages.inlineImages,
            mediaAttachmentIds = resolvedImages.mediaAttachmentIds,
            attachmentIds = attachmentIds,
            contextItems = contextItems
        ).getOrElse { err ->
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch && _uiState.value.cascadeId == parentId) {
                _uiState.value = _uiState.value.copy(
                    isStartingBtw = false,
                    attachmentNotice = "发起旁路提问失败: %s".loc(err.message.orEmpty())
                )
            } else {
                _uiState.value = _uiState.value.copy(isStartingBtw = false)
            }
            return false
        }
        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) {
            _uiState.value = _uiState.value.copy(isStartingBtw = false)
            return false
        }
        val fallbackTitle = when {
            trimmedQ.isNotEmpty() -> trimmedQ
            trimmedQuote.isNotEmpty() -> trimmedQuote
            contextItems.firstOrNull()?.label?.isNotBlank() == true -> "@${contextItems.first().label}"
            else -> "旁路提问".loc
        }
        val resolvedTitle = res.title?.trim()?.takeIf { it.isNotEmpty() }
            ?: ConversationItem.sanitizeTitle(fallbackTitle)
        val effectiveForkStep = res.forkStepIndex ?: stepIndex ?: maxOf(0, state.stepCount - 1)
        val newItem = ConversationItem(
            id = res.cascadeId,
            title = resolvedTitle,
            status = ConversationStatus.RUNNING,
            stepCount = 1,
            workspaceName = state.workspaceName.ifBlank { "Chat" },
            lastModifiedTime = res.createdAt,
            isSubagent = false,
            isUnread = false,
            isSideQuestion = true,
            branchParentId = parentId,
            branchParentTitle = state.title,
            forkStepIndex = effectiveForkStep
        )
        onConversationUpdated?.invoke(newItem)

        val targetAnchorStep = res.forkStepIndex ?: stepIndex
        val anchorId = if (targetAnchorStep != null) {
            state.messages.lastOrNull { m ->
                val si = m.effectiveStepIndex
                si != null && si <= targetAnchorStep && (m.isAgent || m.isUser)
            }?.id ?: state.messages.lastOrNull { m ->
                val si = m.effectiveStepIndex
                si != null && si <= targetAnchorStep
            }?.id ?: state.messages.lastOrNull { it.isAgent || it.isUser }?.id
                ?: state.messages.lastOrNull()?.id
        } else {
            state.messages.lastOrNull { it.isAgent || it.isUser }?.id ?: state.messages.lastOrNull()?.id
        }
        val optimisticCard = SideQuestionCardItem(
            cascadeId = res.cascadeId,
            parentCascadeId = parentId,
            title = resolvedTitle,
            question = trimmedQ,
            answerPreview = null,
            status = "CASCADE_RUN_STATUS_RUNNING",
            forkStepIndex = effectiveForkStep,
            anchorMessageId = anchorId,
            turnCount = 1,
            createdAt = res.createdAt
        )
        val updatedCards = if (_uiState.value.sideQuestions.any { it.cascadeId == res.cascadeId }) {
            _uiState.value.sideQuestions
        } else {
            _uiState.value.sideQuestions + optimisticCard
        }
        if (_uiState.value.cascadeId == parentId) {
            _uiState.value = _uiState.value.copy(
                isStartingBtw = false,
                sideQuestions = updatedCards
            )
            onOpened(res.cascadeId, resolvedTitle)
        } else {
            _uiState.value = _uiState.value.copy(isStartingBtw = false)
        }
        true
    } catch (ce: kotlinx.coroutines.CancellationException) {
        _uiState.value = _uiState.value.copy(isStartingBtw = false)
        throw ce
    } catch (e: Exception) {
        _uiState.value = _uiState.value.copy(
            isStartingBtw = false,
            attachmentNotice = "发起旁路提问失败: %s".loc(e.message.orEmpty())
        )
        false
    }
}

/** 清空当前输入栏草稿（供 /btw 附带图片/文件/@上下文发送时复用），并返回快照以便失败回滚。 */
internal data class BtwDraftSnapshot(
    val text: String,
    val images: List<AttachmentImage>,
    val files: List<AttachmentFile>,
    val slashes: List<SlashCommandOption>,
    val contextItems: List<ContextMentionItem>
)

internal fun ChatViewModel.checkFilesReadyForBtw(): Boolean {
    val files = _uiState.value.selectedFiles
    if (files.any { it.state == UploadState.FAILED }) {
        _uiState.value = _uiState.value.copy(attachmentNotice = "有文件上传失败，请重试或移除后再发送".loc)
        return false
    }
    if (files.any { !it.isUploaded }) {
        _uiState.value = _uiState.value.copy(attachmentNotice = "文件仍在上传，请稍候".loc)
        return false
    }
    return true
}

internal fun ChatViewModel.consumeDraftForBtw(effectiveText: String): BtwDraftSnapshot {
    val st = _uiState.value
    val snap = BtwDraftSnapshot(
        text = effectiveText,
        images = st.selectedImages,
        files = st.selectedFiles,
        slashes = st.selectedSlashCommands,
        contextItems = st.selectedContextItems
    )
    val cid = st.cascadeId
    if (cid.isNotBlank() && !cid.startsWith("local_draft_") && !cid.startsWith("draft_")) {
        prefs?.clearDraftText(cid)
        prefs?.clearDraftImages(cid)
        prefs?.clearDraftFiles(cid)
    }
    _inputText.value = ""
    _uiState.value = st.copy(
        selectedImages = emptyList(),
        selectedFiles = emptyList(),
        selectedSlashCommands = emptyList(),
        selectedContextItems = emptyList()
    )
    return snap
}

internal fun ChatViewModel.restoreDraftForBtw(snap: BtwDraftSnapshot) {
    if (_inputText.value.isEmpty() && snap.text.isNotEmpty()) {
        _inputText.value = snap.text
    }
    val st = _uiState.value
    _uiState.value = st.copy(
        selectedImages = if (st.selectedImages.isEmpty()) snap.images else st.selectedImages,
        selectedFiles = if (st.selectedFiles.isEmpty()) snap.files else st.selectedFiles,
        selectedSlashCommands = if (st.selectedSlashCommands.isEmpty()) snap.slashes else st.selectedSlashCommands,
        selectedContextItems = if (st.selectedContextItems.isEmpty()) snap.contextItems else st.selectedContextItems
    )
}

/** 合并已有父会话草稿与旁路回复结论（保留完整内容，不做字数截断）。 */
internal fun mergeConclusionIntoParentDraft(existing: String?, conclusion: String): String? {
    val trimmed = conclusion.trim()
    if (trimmed.isEmpty()) return null
    val existingTrimmed = existing?.trim().orEmpty()
    return if (existingTrimmed.isEmpty()) trimmed else "$existingTrimmed\n\n$trimmed"
}

/** 在旁路分支内一键将回复结论插入父会话草稿，并切回父会话。 */
internal fun ChatViewModel.insertConclusionIntoParent(
    text: String,
    onOpenParent: (parentId: String, parentTitle: String) -> Unit
) {
    val origin = _uiState.value.branchOrigin ?: return
    val parentId = origin.parentCascadeId.trim()
    if (parentId.isEmpty()) return
    val merged = mergeConclusionIntoParentDraft(prefs?.getDraftText(parentId), text) ?: return
    prefs?.setDraftText(parentId, merged)
    draftSyncManager?.onLocalTextEdited(parentId)
    onOpenParent(parentId, origin.parentTitle.orEmpty())
}

/** 将当前 `/btw` 旁路会话升级为独立会话并清理原旁路记录（对齐 Antigravity 2.39+ 桌面端 Promote 流程）。 */
internal fun ChatViewModel.promoteSideQuestionToStandalone(
    createWorktree: Boolean,
    onPromoted: (cascadeId: String, title: String) -> Unit
) {
    val state = _uiState.value
    val oldSideId = state.cascadeId.trim()
    if (oldSideId.isEmpty() ||
        oldSideId.startsWith("local_draft_") ||
        oldSideId.startsWith("draft_") ||
        state.isPromotingSideQuestion ||
        state.isRunning ||
        state.isAwaitingResponse
    ) {
        return
    }
    val parentId = state.branchOrigin?.parentCascadeId?.trim()?.takeIf { it.isNotEmpty() }
    val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    _uiState.value = state.copy(isPromotingSideQuestion = true)
    viewModelScope.launch {
        apiClient.promoteBtwSideQuestion(
            cascadeId = oldSideId,
            parentCascadeId = parentId,
            createWorktree = createWorktree
        ).onSuccess { resp ->
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) {
                _uiState.value = _uiState.value.copy(isPromotingSideQuestion = false)
                return@onSuccess
            }
            val newId = resp.cascadeId?.trim().orEmpty()
            if (resp.ok == false || newId.isEmpty()) {
                if (_uiState.value.cascadeId == oldSideId) {
                    _uiState.value = _uiState.value.copy(
                        isPromotingSideQuestion = false,
                        attachmentNotice = resp.error ?: "转为独立对话失败".loc
                    )
                } else {
                    _uiState.value = _uiState.value.copy(isPromotingSideQuestion = false)
                }
                return@onSuccess
            }
            val resolvedTitle = resp.title?.trim()?.takeIf { it.isNotEmpty() }
                ?: state.title.trim().takeIf { it.isNotEmpty() }
                ?: "会话详情".loc
            val resolvedParentId = resp.parentCascadeId?.trim()?.takeIf { it.isNotEmpty() }
            val resolvedParentTitle = resp.parentTitle?.trim()?.takeIf { it.isNotEmpty() }
            val promotedItem = ConversationItem(
                id = newId,
                title = resolvedTitle,
                status = ConversationStatus.IDLE,
                stepCount = maxOf(1, state.messages.size),
                workspaceName = state.workspaceName.ifBlank { "Chat" },
                isSubagent = false,
                isUnread = false,
                isSideQuestion = false,
                branchParentId = resolvedParentId,
                branchParentTitle = resolvedParentTitle,
                forkStepIndex = -1
            )
            onConversationUpdated?.invoke(promotedItem)
            onConversationDeleted?.invoke(oldSideId)
            val stillViewingOldSide = _uiState.value.cascadeId == oldSideId
            _uiState.value = _uiState.value.copy(isPromotingSideQuestion = false)
            if (stillViewingOldSide) {
                onPromoted(newId, resolvedTitle)
            }
        }.onFailure { err ->
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch && _uiState.value.cascadeId == oldSideId) {
                _uiState.value = _uiState.value.copy(
                    isPromotingSideQuestion = false,
                    attachmentNotice = "转为独立对话失败: %s".loc(err.message.orEmpty())
                )
            } else {
                _uiState.value = _uiState.value.copy(isPromotingSideQuestion = false)
            }
        }
    }
}
