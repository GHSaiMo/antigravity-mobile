package com.antigravity.mobile.ui.viewmodel

import com.antigravity.mobile.ui.util.loc
import androidx.lifecycle.viewModelScope
import com.antigravity.mobile.data.model.*
import kotlinx.coroutines.launch
import kotlinx.coroutines.delay

internal fun ChatViewModel.isUserQueuedMessage(text: String): Boolean {
    val trimmed = text.trim()
    if (trimmed.isEmpty()) return false
    if (trimmed.startsWith("Task id \"") || trimmed.startsWith("Task \"") ||
        trimmed.contains("was canceled with result:") || trimmed.contains("completed with result:") ||
        trimmed.contains("Tool execution was canceled")) {
        return false
    }
    return true
}

internal fun ChatViewModel.isUserQueuedItem(item: QueuedMessageItem): Boolean {
    val trimmed = item.text.trim()
    if (trimmed.isEmpty() && !item.hasAttachments) return false
    if (trimmed.startsWith("Task id \"") || trimmed.startsWith("Task \"") ||
        trimmed.contains("was canceled with result:") || trimmed.contains("completed with result:") ||
        trimmed.contains("Tool execution was canceled")) {
        return false
    }
    return true
}

internal fun ChatViewModel.normalizeForComparison(text: String): String {
    return text.filter { c ->
        !c.isWhitespace() && !c.isISOControl() && c != '\u200B' && c != '\uFEFF' && c != '\u3000'
    }.lowercase()
}

internal fun ChatViewModel.isQueuedItemInMessages(
    text: String,
    media: List<String>?,
    imageUrls: List<String>?,
    enqueuedAfterMessageId: String? = null,
    clientMessageId: String? = null,
    userMessages: List<GatewayMessageItem>
): Boolean {
    val cleanClientId = clientMessageId?.trim().orEmpty()
    if (cleanClientId.isNotEmpty() && userMessages.any { it.clientMessageId == cleanClientId }) {
        return true
    }
    val normText = normalizeForComparison(text)
    val hasAttachments = !media.isNullOrEmpty() || !imageUrls.isNullOrEmpty()

    for (uMsg in userMessages.reversed()) {
        if (enqueuedAfterMessageId != null && uMsg.id == enqueuedAfterMessageId) {
            break
        }
        val uClientId = uMsg.clientMessageId?.trim().orEmpty()
        if (cleanClientId.isNotEmpty() && uClientId.isNotEmpty() && cleanClientId != uClientId) {
            // Provably distinct messages: never hide a live queued item just because a
            // different immediate/previous turn had identical text.
            continue
        }
        val normMsg = normalizeForComparison(uMsg.effectiveText)
        val msgHasAttachments = uMsg.imageDataList.isNotEmpty() || !uMsg.media.isNullOrEmpty() || !uMsg.imageUrls.isNullOrEmpty()

        if (normText.isNotEmpty()) {
            if (normText == normMsg) {
                return true
            }
            if (normText.length >= 6 && normMsg.length >= 6 && (normText.contains(normMsg) || normMsg.contains(normText))) {
                return true
            }
        } else if (hasAttachments && msgHasAttachments) {
            return true
        }
    }
    return false
}

internal fun ChatViewModel.syncQueuedMessages(
    serverQueue: List<QueuedMessageItem>?,
    currentMessages: List<GatewayMessageItem>? = null
): List<QueuedMessageItem> {
    val now = System.currentTimeMillis()
    // 1. Expire stale optimistic items older than 15 seconds
    pendingOptimisticQueueItems.removeAll { now - it.createdAt > 15_000L }

    // 2. Expire stale tombstones older than 10 seconds
    deletedQueueTombstones.removeAll { now - it.deletedAt > 10_000L }
    val tombstoneIds = deletedQueueTombstones.mapNotNull { it.id }.toSet()
    val tombstoneTexts = deletedQueueTombstones.map { normalizeForComparison(it.text) }.toSet()

    // 3. Identify user messages in the active conversation
    val msgSource = currentMessages ?: _uiState.value.messages
    val userMessages = msgSource.filter { it.isUser }

    // Snapshot optimistic media by clientMessageId before clearing confirmed optimistic items so
    // server-confirmed queue rows preserve local image data when upstream omits inline media.
    val optimisticMediaByClientId = mutableMapOf<String, List<String>>()
    for (opt in pendingOptimisticQueueItems) {
        val cid = opt.clientMessageId
        val m = opt.media
        if (!cid.isNullOrEmpty() && !m.isNullOrEmpty()) {
            optimisticMediaByClientId[cid] = m
        }
    }
    for (existing in _uiState.value.queuedMessages) {
        val cid = existing.clientMessageId
        val m = existing.media
        if (!cid.isNullOrEmpty() && !m.isNullOrEmpty() && !optimisticMediaByClientId.containsKey(cid)) {
            optimisticMediaByClientId[cid] = m
        }
    }

    // 4. Clear optimistic items if server has incorporated them OR if entered chat OR if tombstoned
    pendingOptimisticQueueItems.removeAll { opt ->
        val trimmed = opt.text.trim()
        val normOpt = normalizeForComparison(opt.text)
        val inServer = serverQueue?.any { s ->
            when {
                // 网关把客户端 id 写进了消息 tags，服务端队列里能精确认出这一条
                !opt.clientMessageId.isNullOrEmpty() && s.clientMessageId == opt.clientMessageId -> true
                normOpt.isNotEmpty() -> normalizeForComparison(s.text) == normOpt
                else -> s.id == opt.id
            }
        } == true
        val inChat = isQueuedItemInMessages(
            text = opt.text,
            media = opt.media,
            imageUrls = opt.imageUrls,
            enqueuedAfterMessageId = opt.enqueuedAfterMessageId,
            clientMessageId = opt.clientMessageId,
            userMessages = userMessages
        )
        val isTombstoned = tombstoneIds.contains(opt.id) || (normOpt.isNotEmpty() && tombstoneTexts.contains(normOpt))
        if (inServer && !opt.clientMessageId.isNullOrEmpty() && _uiState.value.confirmingQueueClientIds.contains(opt.clientMessageId)) {
            markQueueItemDelivered(opt.clientMessageId)
        }
        if (inChat) {
            deletedQueueTombstones.add(QueuedMessageTombstone(id = opt.id, text = trimmed, deletedAt = now))
        }
        inServer || inChat || isTombstoned
    }

    // 5. Compute base queue from server if provided, otherwise filter existing queue
    val baseQueue: List<QueuedMessageItem> = if (serverQueue != null) {
        serverQueue.mapNotNull { rawItem ->
            val sItem = if (rawItem.media.isNullOrEmpty() && !rawItem.clientMessageId.isNullOrEmpty()) {
                val preserved = optimisticMediaByClientId[rawItem.clientMessageId]
                if (!preserved.isNullOrEmpty()) rawItem.copy(media = preserved) else rawItem
            } else {
                rawItem
            }
            val trimmed = sItem.text.trim()
            val normItem = normalizeForComparison(sItem.text)
            val inChat = isQueuedItemInMessages(
                text = sItem.text,
                media = sItem.media,
                imageUrls = sItem.imageUrls,
                enqueuedAfterMessageId = null,
                clientMessageId = sItem.clientMessageId,
                userMessages = userMessages
            )
            val isTombstoned = tombstoneIds.contains(sItem.id) || (normItem.isNotEmpty() && tombstoneTexts.contains(normItem))
            if (inChat) {
                deletedQueueTombstones.add(QueuedMessageTombstone(id = sItem.id, text = trimmed, deletedAt = now))
            }
            if (isUserQueuedItem(sItem) && !inChat && !isTombstoned) sItem else null
        }
    } else {
        _uiState.value.queuedMessages.filter { qm ->
            val trimmed = qm.text.trim()
            val normItem = normalizeForComparison(qm.text)
            val inChat = isQueuedItemInMessages(
                text = qm.text,
                media = qm.media,
                imageUrls = qm.imageUrls,
                enqueuedAfterMessageId = null,
                clientMessageId = qm.clientMessageId,
                userMessages = userMessages
            )
            val isTombstoned = tombstoneIds.contains(qm.id) || (normItem.isNotEmpty() && tombstoneTexts.contains(normItem))
            if (inChat) {
                deletedQueueTombstones.add(QueuedMessageTombstone(id = qm.id, text = trimmed, deletedAt = now))
            }
            isUserQueuedItem(qm) && !qm.id.startsWith("queue-") && !inChat && !isTombstoned
        }
    }

    // 6. Append unconfirmed optimistic items (not yet in server queue, not entered chat, not tombstoned)
    val remainingOptItems = pendingOptimisticQueueItems.mapNotNull { opt ->
        val normOpt = normalizeForComparison(opt.text)
        if (tombstoneIds.contains(opt.id) || (normOpt.isNotEmpty() && tombstoneTexts.contains(normOpt))) {
            return@mapNotNull null
        }
        if (baseQueue.any { b ->
            when {
                !opt.clientMessageId.isNullOrEmpty() && b.clientMessageId == opt.clientMessageId -> true
                normOpt.isNotEmpty() -> normalizeForComparison(b.text) == normOpt
                else -> b.id == opt.id
            }
        }) {
            return@mapNotNull null
        }
        val inChat = isQueuedItemInMessages(
            text = opt.text,
            media = opt.media,
            imageUrls = opt.imageUrls,
            enqueuedAfterMessageId = opt.enqueuedAfterMessageId,
            clientMessageId = opt.clientMessageId,
            userMessages = userMessages
        )
        if (inChat) {
            return@mapNotNull null
        }
        QueuedMessageItem(
            id = opt.id,
            text = opt.text,
            media = opt.media,
            imageUrls = opt.imageUrls,
            clientMessageId = opt.clientMessageId
        )
    }

    return baseQueue + remainingOptItems
}

internal fun ChatViewModel.sendQueuedMessageNow(item: QueuedMessageItem) {
    if (!inFlightSendingQueueIds.add(item.id)) return
    cancelInFlightQueueUpload(item.clientMessageId)

    val cascadeId = _uiState.value.cascadeId
    val trimmedText = item.text.trim()
    val now = System.currentTimeMillis()
    val knownServerMsgId = item.id.takeUnless { it.startsWith("queue-") }

    deletedQueueTombstones.add(QueuedMessageTombstone(id = item.id, text = trimmedText, deletedAt = now))
    pendingOptimisticQueueItems.removeAll { it.id == item.id || (trimmedText.isNotEmpty() && normalizeForComparison(it.text) == normalizeForComparison(trimmedText)) }
    _uiState.value = _uiState.value.copy(
        queuedMessages = _uiState.value.queuedMessages.filter { it.id != item.id }
    )

    val attachments = item.media?.mapNotNull { decodeBase64ToAttachment(it) } ?: emptyList()
    // 队列里显示的是 "/cmd1 /cmd2 内容"：还原成「多命令 + 文本」再发，否则会变成普通文字
    val (slashes, rest) = SlashCommandFilter.splitLeadingCommands(item.text, _uiState.value.slashCommands)
    sendMessage(
        rest,
        attachments,
        forceImmediate = true,
        slashCommands = slashes.map { it.name },
        slashOptions = slashes,
        supersedesClientMessageId = item.clientMessageId,
        supersedesMessageId = knownServerMsgId
    )

    // Backward-compatibility cleanup for older gateways that do not yet process
    // X-Supersedes-* headers (harmless no-op on updated gateways).
    viewModelScope.launch {
        try {
            var targetMsgId: String? = knownServerMsgId
            if (targetMsgId == null) {
                for (waitMs in longArrayOf(350L, 1000L)) {
                    delay(waitMs)
                    apiClient.fetchMessages(cascadeId, limit = 15).onSuccess { res ->
                        val match = findServerQueueItem(res.queuedMessages, item, trimmedText)
                        if (match != null) {
                            targetMsgId = match.id
                        }
                    }
                    if (!targetMsgId.isNullOrBlank()) break
                }
            }
            val msgId = targetMsgId
            if (!msgId.isNullOrBlank() && !msgId.startsWith("queue-")) {
                for (attempt in 0..1) {
                    val res = apiClient.deleteAgentMessage(cascadeId, msgId, supersedesClientMessageId = item.clientMessageId)
                    if (res.isSuccess) break
                    if (attempt == 0) delay(500L)
                }
            }
        } finally {
            inFlightSendingQueueIds.remove(item.id)
        }
    }
}

internal fun ChatViewModel.editQueuedMessage(item: QueuedMessageItem) {
    if (inFlightDeletingQueueIds.contains(item.id)) return
    inFlightDeletingQueueIds.add(item.id)
    cancelInFlightQueueUpload(item.clientMessageId)

    val cascadeId = _uiState.value.cascadeId
    val trimmedText = item.text.trim()
    val now = System.currentTimeMillis()

    deletedQueueTombstones.add(QueuedMessageTombstone(id = item.id, text = trimmedText, deletedAt = now))
    pendingOptimisticQueueItems.removeAll { it.id == item.id || (trimmedText.isNotEmpty() && normalizeForComparison(it.text) == normalizeForComparison(trimmedText)) }
    _uiState.value = _uiState.value.copy(
        queuedMessages = _uiState.value.queuedMessages.filter { it.id != item.id }
    )
    _scrollToBottomTrigger.value++
    saveSessionToCache()

    val (slashes, rest) = SlashCommandFilter.splitLeadingCommands(item.text, _uiState.value.slashCommands)
    onInputTextChanged(rest)
    if (slashes.isNotEmpty()) {
        _uiState.value = _uiState.value.copy(selectedSlashCommands = slashes)
    }
    if (!item.media.isNullOrEmpty()) {
        val attachments = item.media.mapNotNull { decodeBase64ToAttachment(it) }
        if (attachments.isNotEmpty()) {
            _uiState.value = _uiState.value.copy(selectedImages = attachments)
            if (cascadeId.isNotBlank()) {
                prefs?.saveDraftImages(cascadeId, attachments.map { it.byteArray })
                prefs?.saveDraftImageMetas(cascadeId, attachments.map { it.toPersistedMeta() })
                attachments.forEach { att ->
                    draftSyncManager?.uploadDraftImageEagerly(cascadeId, att.byteArray, att.mimeType)
                }
            }
        }
    }

    if (cascadeId.isNotBlank() && !cascadeId.startsWith("local_draft_")) {
        viewModelScope.launch {
            try {
                val knownMsgId = item.id.takeUnless { it.startsWith("queue-") }
                if (!knownMsgId.isNullOrBlank()) {
                    apiClient.deleteAgentMessage(cascadeId, knownMsgId, supersedesClientMessageId = item.clientMessageId)
                    return@launch
                }
                val cid = item.clientMessageId
                if (!cid.isNullOrBlank()) {
                    val res = apiClient.deleteAgentMessage(cascadeId, "", supersedesClientMessageId = cid)
                    if (res.isSuccess) return@launch
                }
                delay(350)
                var targetMsgId: String? = null
                apiClient.fetchMessages(cascadeId, limit = 15).onSuccess { res ->
                    val match = findServerQueueItem(res.queuedMessages, item, trimmedText)
                    if (match != null) {
                        targetMsgId = match.id
                        deletedQueueTombstones.add(QueuedMessageTombstone(id = match.id, text = trimmedText, deletedAt = System.currentTimeMillis()))
                        inFlightDeletingQueueIds.add(match.id)
                    }
                }
                val msgId = targetMsgId
                if (!msgId.isNullOrBlank() && !msgId.startsWith("queue-")) {
                    apiClient.deleteAgentMessage(cascadeId, msgId, supersedesClientMessageId = item.clientMessageId)
                    inFlightDeletingQueueIds.remove(msgId)
                }
            } finally {
                inFlightDeletingQueueIds.remove(item.id)
            }
        }
    } else {
        inFlightDeletingQueueIds.remove(item.id)
    }
}

internal fun ChatViewModel.deleteQueuedMessage(item: QueuedMessageItem) {
    if (inFlightDeletingQueueIds.contains(item.id)) return
    inFlightDeletingQueueIds.add(item.id)
    cancelInFlightQueueUpload(item.clientMessageId)

    val cascadeId = _uiState.value.cascadeId
    val trimmedText = item.text.trim()
    val now = System.currentTimeMillis()

    deletedQueueTombstones.add(QueuedMessageTombstone(id = item.id, text = trimmedText, deletedAt = now))
    pendingOptimisticQueueItems.removeAll { it.id == item.id || (trimmedText.isNotEmpty() && normalizeForComparison(it.text) == normalizeForComparison(trimmedText)) }
    _uiState.value = _uiState.value.copy(
        queuedMessages = _uiState.value.queuedMessages.filter { it.id != item.id }
    )
    _scrollToBottomTrigger.value++
    saveSessionToCache()

    if (cascadeId.isNotBlank() && !cascadeId.startsWith("local_draft_")) {
        viewModelScope.launch {
            try {
                val knownMsgId = item.id.takeUnless { it.startsWith("queue-") }
                if (!knownMsgId.isNullOrBlank()) {
                    apiClient.deleteAgentMessage(cascadeId, knownMsgId, supersedesClientMessageId = item.clientMessageId)
                    return@launch
                }
                val cid = item.clientMessageId
                if (!cid.isNullOrBlank()) {
                    val res = apiClient.deleteAgentMessage(cascadeId, "", supersedesClientMessageId = cid)
                    if (res.isSuccess) return@launch
                }
                delay(350)
                var targetMsgId: String? = null
                apiClient.fetchMessages(cascadeId, limit = 15).onSuccess { res ->
                    val match = findServerQueueItem(res.queuedMessages, item, trimmedText)
                    if (match != null) {
                        targetMsgId = match.id
                        deletedQueueTombstones.add(QueuedMessageTombstone(id = match.id, text = trimmedText, deletedAt = System.currentTimeMillis()))
                        inFlightDeletingQueueIds.add(match.id)
                    }
                }
                val msgId = targetMsgId
                if (!msgId.isNullOrBlank() && !msgId.startsWith("queue-")) {
                    apiClient.deleteAgentMessage(cascadeId, msgId, supersedesClientMessageId = item.clientMessageId)
                    inFlightDeletingQueueIds.remove(msgId)
                }
            } finally {
                inFlightDeletingQueueIds.remove(item.id)
            }
        }
    } else {
        inFlightDeletingQueueIds.remove(item.id)
    }
}

/**
 * 在服务端队列里找到与本地条目对应的那一条：优先按客户端 id（精确），没有 id（旧网关、非本机发出）再按文字。
 */
internal fun findServerQueueItem(
    serverQueue: List<QueuedMessageItem>?,
    item: QueuedMessageItem,
    trimmedText: String
): QueuedMessageItem? {
    if (serverQueue.isNullOrEmpty()) return null
    val cid = item.clientMessageId
    if (!cid.isNullOrEmpty()) {
        serverQueue.firstOrNull { it.clientMessageId == cid }?.let { return it }
        // 网关已支持 id 标注（队列里有带 id 的条目）却找不到：说明服务端还没收到这一条，
        // 此时按文字回退可能误删另一条同文字消息，宁可返回空让调用方稍后重试
        if (serverQueue.any { !it.clientMessageId.isNullOrEmpty() }) return null
    }
    return serverQueue.firstOrNull { it.text.trim() == trimmedText }
}
