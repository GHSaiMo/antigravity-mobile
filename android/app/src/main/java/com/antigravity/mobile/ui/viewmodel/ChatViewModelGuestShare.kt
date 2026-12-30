package com.antigravity.mobile.ui.viewmodel

import android.content.ClipData
import android.content.ClipDescription
import android.content.ClipboardManager
import android.content.Context
import android.os.Build
import android.os.PersistableBundle
import androidx.lifecycle.viewModelScope
import com.antigravity.mobile.data.model.GatewayMessageItem
import com.antigravity.mobile.data.model.GuestShareCreatePrompt
import com.antigravity.mobile.data.model.GuestShareElevatedRiskPrompt
import com.antigravity.mobile.data.service.GuestSharePatchResult
import com.antigravity.mobile.data.service.createGuestShare
import com.antigravity.mobile.data.service.fetchGuestShare
import com.antigravity.mobile.data.service.renewGuestShare
import com.antigravity.mobile.data.service.revokeGuestShare
import com.antigravity.mobile.data.service.updateGuestShareMode
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.launch

internal fun ChatViewModel.refreshGuestShare() {
    val cur = _uiState.value
    val cid = cur.cascadeId.trim()
    if (cid.isEmpty() || cid.startsWith("local_draft_") || cid.startsWith("draft_") || cur.parentConversationId != null) {
        _uiState.value = cur.copy(activeGuestShare = null)
        return
    }
    viewModelScope.launch {
        apiClient.fetchGuestShare(cid).onSuccess { share ->
            if (_uiState.value.cascadeId == cid) {
                _uiState.value = _uiState.value.copy(
                    activeGuestShare = share?.takeIf { !it.isRevoked }
                )
            }
        }
    }
}

internal val ChatUiState.canShareFromMessage: Boolean
    get() = parentConversationId == null &&
        !isPermissionDraftSession &&
        activeGuestShare?.isActive != true

internal fun ChatViewModel.presentGuestShareCreatePrompt(message: GatewayMessageItem) {
    val cur = _uiState.value
    if (!cur.canShareFromMessage) return
    val cid = cur.cascadeId.trim()

    val stepIdx = (message.effectiveStepIndex ?: 0).coerceAtLeast(0)
    val outlineTurn = cur.turnOutline.firstOrNull {
        it.firstMessageId == message.id || it.startStepIndex == stepIdx
    }?.turnIndex ?: 0
    val userMessages = cur.messages.filter { it.isUser }
    val matchIdx = userMessages.indexOfFirst { it.id == message.id }
    val fallbackTurn = if (matchIdx >= 0) matchIdx + 1 else 0
    val turnNum = if (outlineTurn > 0) outlineTurn else fallbackTurn
    val preview = message.text.trim().replace("\n", " ").take(80)

    _uiState.value = cur.copy(
        guestShareCreatePrompt = GuestShareCreatePrompt(
            cascadeId = cid,
            fromStepIndex = stepIdx,
            fromTurnNumber = turnNum,
            messagePreview = preview
        )
    )
}

internal fun ChatViewModel.dismissGuestShareCreatePrompt() {
    _uiState.value = _uiState.value.copy(guestShareCreatePrompt = null)
}

internal fun ChatViewModel.createGuestShareFromPrompt(
    context: Context,
    ttlSeconds: Int,
    onDone: ((String) -> Unit)? = null
) {
    val prompt = _uiState.value.guestShareCreatePrompt ?: return
    if (_uiState.value.isGuestShareBusy) return
    _uiState.value = _uiState.value.copy(
        guestShareCreatePrompt = null,
        isGuestShareBusy = true
    )
    viewModelScope.launch {
        apiClient.createGuestShare(
            cascadeId = prompt.cascadeId,
            fromStepIndex = prompt.fromStepIndex,
            fromTurnNumber = prompt.fromTurnNumber,
            ttlSeconds = ttlSeconds
        ).onSuccess { share ->
            if (_uiState.value.cascadeId == prompt.cascadeId) {
                _uiState.value = _uiState.value.copy(
                    activeGuestShare = share,
                    isGuestShareBusy = false
                )
            } else {
                _uiState.value = _uiState.value.copy(isGuestShareBusy = false)
            }
            share.shareUrl?.takeIf { it.isNotBlank() }?.let { url ->
                copyTextToClipboard(context, url)
            }
            refreshPermissionSettings()
            val notice = if (share.relayWebDisabled == true) {
                "已创建分享链接（仅限同局域网访问）".loc
            } else {
                "已创建并复制分享链接".loc
            }
            onDone?.invoke(notice)
        }.onFailure { err ->
            _uiState.value = _uiState.value.copy(
                isGuestShareBusy = false,
                attachmentNotice = "创建分享失败: %s".loc(err.message.orEmpty())
            )
        }
    }
}

internal fun ChatViewModel.switchGuestShareMode(
    targetMode: String,
    confirmElevated: Boolean = false,
    fallbackToStrict: Boolean = false,
    onDone: ((String) -> Unit)? = null
) {
    val share = _uiState.value.activeGuestShare ?: return
    if (share.isEffectivelyExpired() || share.isRevoked) return
    if (share.mode == targetMode && !confirmElevated && !fallbackToStrict) return
    if (_uiState.value.isGuestShareBusy) return

    val targetCid = _uiState.value.cascadeId
    val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    _uiState.value = _uiState.value.copy(isGuestShareBusy = true)
    viewModelScope.launch {
        apiClient.updateGuestShareMode(
            shareId = share.shareId,
            mode = targetMode,
            confirmElevatedPermission = confirmElevated,
            fallbackToStrict = fallbackToStrict
        ).onSuccess { result ->
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch || _uiState.value.cascadeId != targetCid) return@onSuccess
            when (result) {
                is GuestSharePatchResult.Updated -> {
                    _uiState.value = _uiState.value.copy(
                        activeGuestShare = result.share,
                        isGuestShareBusy = false
                    )
                    if (fallbackToStrict) {
                        refreshPermissionSettings()
                        onDone?.invoke("已切回请求审批并恢复协作".loc)
                    } else if (targetMode == "readonly") {
                        onDone?.invoke("已切换为仅围观模式".loc)
                    } else {
                        onDone?.invoke("已恢复访客协作模式".loc)
                    }
                }
                is GuestSharePatchResult.ElevatedConfirmationRequired -> {
                    _uiState.value = _uiState.value.copy(
                        isGuestShareBusy = false,
                        guestShareRiskPrompt = GuestShareElevatedRiskPrompt(
                            targetPermission = result.permissionMode,
                            isFromReadOnlyResume = true,
                            requestedRawMode = null,
                            shareId = share.shareId
                        )
                    )
                }
            }
        }.onFailure { err ->
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch || _uiState.value.cascadeId != targetCid) return@onFailure
            _uiState.value = _uiState.value.copy(
                isGuestShareBusy = false,
                attachmentNotice = "切换分享模式失败: %s".loc(err.message.orEmpty())
            )
        }
    }
}

internal fun ChatViewModel.confirmGuestShareElevatedRisk(onDone: ((String) -> Unit)? = null) {
    val prompt = _uiState.value.guestShareRiskPrompt ?: return
    _uiState.value = _uiState.value.copy(guestShareRiskPrompt = null)
    if (prompt.isFromReadOnlyResume) {
        switchGuestShareMode(
            targetMode = "collaborate",
            confirmElevated = true,
            fallbackToStrict = false,
            onDone = onDone
        )
    } else {
        val rawMode = prompt.requestedRawMode ?: prompt.targetPermission
        setConversationPermissionMode(
            mode = rawMode,
            bypassShareRiskConfirm = true,
            onDone = onDone
        )
    }
}

internal fun ChatViewModel.cancelOrFallbackGuestShareElevatedRisk(onDone: ((String) -> Unit)? = null) {
    val prompt = _uiState.value.guestShareRiskPrompt ?: return
    _uiState.value = _uiState.value.copy(guestShareRiskPrompt = null)
    if (prompt.isFromReadOnlyResume) {
        // B3: safe fallback to REQUEST_REVIEW and resume collaboration
        switchGuestShareMode(
            targetMode = "collaborate",
            confirmElevated = false,
            fallbackToStrict = true,
            onDone = onDone
        )
    }
}

internal fun ChatViewModel.dismissGuestShareElevatedRiskOnly() {
    _uiState.value = _uiState.value.copy(guestShareRiskPrompt = null)
}

internal fun ChatViewModel.renewGuestShare(
    ttlSeconds: Int = 7200,
    onDone: ((String) -> Unit)? = null
) {
    val share = _uiState.value.activeGuestShare ?: return
    if (_uiState.value.isGuestShareBusy) return
    val targetCid = _uiState.value.cascadeId
    val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    _uiState.value = _uiState.value.copy(isGuestShareBusy = true)
    viewModelScope.launch {
        apiClient.renewGuestShare(shareId = share.shareId, ttlSeconds = ttlSeconds)
            .onSuccess { res ->
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch || _uiState.value.cascadeId != targetCid) return@onSuccess
                _uiState.value = _uiState.value.copy(
                    activeGuestShare = res.share,
                    isGuestShareBusy = false
                )
                refreshPermissionSettings()
                val msg = if (res.resetToStrict) {
                    "已延续 +2 小时，权限已自动回落为「请求审批」".loc
                } else {
                    "已延续 +2 小时，原链接继续有效".loc
                }
                onDone?.invoke(msg)
            }
            .onFailure { err ->
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch || _uiState.value.cascadeId != targetCid) return@onFailure
                _uiState.value = _uiState.value.copy(
                    isGuestShareBusy = false,
                    attachmentNotice = "延续分享失败: %s".loc(err.message.orEmpty())
                )
            }
    }
}

internal fun ChatViewModel.revokeGuestShare(onDone: ((String) -> Unit)? = null) {
    val share = _uiState.value.activeGuestShare ?: return
    if (_uiState.value.isGuestShareBusy) return
    val targetCid = _uiState.value.cascadeId
    val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    _uiState.value = _uiState.value.copy(isGuestShareBusy = true)
    viewModelScope.launch {
        apiClient.revokeGuestShare(share.shareId)
            .onSuccess {
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch || _uiState.value.cascadeId != targetCid) return@onSuccess
                _uiState.value = _uiState.value.copy(
                    activeGuestShare = null,
                    isGuestShareBusy = false
                )
                refreshPermissionSettings()
                onDone?.invoke("已撤销外链，访客访问立即终止".loc)
            }
            .onFailure { err ->
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch || _uiState.value.cascadeId != targetCid) return@onFailure
                _uiState.value = _uiState.value.copy(
                    isGuestShareBusy = false,
                    attachmentNotice = "撤销分享失败: %s".loc(err.message.orEmpty())
                )
            }
    }
}

internal fun ChatViewModel.copyActiveGuestShareUrl(
    context: Context,
    onDone: ((String) -> Unit)? = null
) {
    val url = _uiState.value.activeGuestShare?.shareUrl?.takeIf { it.isNotBlank() } ?: return
    copyTextToClipboard(context, url)
    onDone?.invoke("已复制分享链接".loc)
}

private fun copyTextToClipboard(context: Context, text: String) {
    val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
    val clip = ClipData.newPlainText("Multigravity Share Link", text)
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
        clip.description.extras = PersistableBundle().apply {
            putBoolean(ClipDescription.EXTRA_IS_SENSITIVE, true)
        }
    }
    cm?.setPrimaryClip(clip)
}
