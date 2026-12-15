package com.antigravity.mobile.ui.viewmodel

import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import androidx.lifecycle.viewModelScope
import com.antigravity.mobile.data.model.*
import kotlinx.coroutines.launch
import kotlinx.coroutines.delay

internal data class MergedQueueAttachmentLabels(
    val image: String,
    val video: String,
    val audio: String,
    val document: String,
    val joiner: String,
    val spaceBeforeIndex: Boolean
)

internal fun mergedQueueAttachmentLabels(lang: L10n.AppLang = L10n.currentLang): MergedQueueAttachmentLabels =
    when (lang) {
        L10n.AppLang.ZH -> MergedQueueAttachmentLabels("图片", "视频", "音频", "文档", "、", false)
        L10n.AppLang.ZH_HANT -> MergedQueueAttachmentLabels("圖片", "影片", "音訊", "文件", "、", false)
        L10n.AppLang.JA -> MergedQueueAttachmentLabels("画像", "動画", "音声", "ドキュメント", "、", false)
        L10n.AppLang.TR -> MergedQueueAttachmentLabels("Görsel", "Video", "Ses", "Belge", ", ", true)
        L10n.AppLang.VI -> MergedQueueAttachmentLabels("Ảnh", "Video", "Âm thanh", "Tài liệu", ", ", true)
        L10n.AppLang.KO -> MergedQueueAttachmentLabels("이미지", "동영상", "오디오", "문서", ", ", true)
        L10n.AppLang.PT_BR -> MergedQueueAttachmentLabels("Imagem", "Vídeo", "Áudio", "Documento", ", ", true)
        L10n.AppLang.RU -> MergedQueueAttachmentLabels("Изображение", "Видео", "Аудио", "Документ", ", ", true)
        L10n.AppLang.ES -> MergedQueueAttachmentLabels("Imagen", "Video", "Audio", "Documento", ", ", true)
        L10n.AppLang.DE -> MergedQueueAttachmentLabels("Bild", "Video", "Audio", "Dokument", ", ", true)
        L10n.AppLang.FR -> MergedQueueAttachmentLabels("Image", "Vidéo", "Audio", "Document", ", ", true)
        L10n.AppLang.ID -> MergedQueueAttachmentLabels("Gambar", "Video", "Audio", "Dokumen", ", ", true)
        L10n.AppLang.TH -> MergedQueueAttachmentLabels("รูปภาพ", "วิดีโอ", "เสียง", "เอกสาร", ", ", true)
        L10n.AppLang.IT -> MergedQueueAttachmentLabels("Immagine", "Video", "Audio", "Documento", ", ", true)
        L10n.AppLang.PL -> MergedQueueAttachmentLabels("Obraz", "Wideo", "Audio", "Dokument", ", ", true)
        L10n.AppLang.AR -> MergedQueueAttachmentLabels("صورة", "فيديو", "صوت", "مستند", "، ", true)
        L10n.AppLang.UK -> MergedQueueAttachmentLabels("Зображення", "Відео", "Аудіо", "Документ", ", ", true)
        L10n.AppLang.HE -> MergedQueueAttachmentLabels("תמונה", "וידאו", "אודיו", "מסמך", ", ", true)
        L10n.AppLang.MS -> MergedQueueAttachmentLabels("Imej", "Video", "Audio", "Dokumen", ", ", true)
        L10n.AppLang.EN -> MergedQueueAttachmentLabels("Image", "Video", "Audio", "Document", ", ", true)
    }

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
    val parsedQm = com.antigravity.mobile.data.service.AttachmentRules.parseBlock(text)
    val bodyOnly = parsedQm.first.trim()
    val normText = normalizeForComparison(bodyOnly.ifEmpty { text })
    val hasAttachments = !media.isNullOrEmpty() || !imageUrls.isNullOrEmpty() || parsedQm.second.isNotEmpty()

    for (uMsg in userMessages.reversed()) {
        if (enqueuedAfterMessageId != null && uMsg.id == enqueuedAfterMessageId) {
            break
        }
        val trimmedU = uMsg.effectiveText.trim()
        val isMergedUserTurn = trimmedU.startsWith("[1] ") && trimmedU.contains("\n\n[2] ")
        val uClientId = uMsg.clientMessageId?.trim().orEmpty()
        if (cleanClientId.isNotEmpty() && uClientId.isNotEmpty() && cleanClientId != uClientId && !isMergedUserTurn) {
            // Provably distinct non-merged messages: never hide a live queued item just because a
            // different immediate/previous turn had identical text.
            continue
        }
        val normMsg = normalizeForComparison(uMsg.effectiveText)
        val msgHasAttachments = uMsg.imageDataList.isNotEmpty() || !uMsg.media.isNullOrEmpty() || !uMsg.imageUrls.isNullOrEmpty()

        if (normText.isNotEmpty()) {
            if (normText == normMsg) {
                return true
            }
            if (isMergedUserTurn && normText.length >= 4 && normMsg.contains(normText)) {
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

    val originalQueued = _uiState.value.queuedMessages
    val prevIsRunning = _uiState.value.isRunning
    val prevIsAwaiting = _uiState.value.isAwaitingResponse
    val prevAwaitingStartedAtMs = awaitingStartedAtMs
    val tombstone = QueuedMessageTombstone(id = item.id, text = trimmedText, deletedAt = now)
    deletedQueueTombstones.add(tombstone)
    pendingOptimisticQueueItems.removeAll { it.id == item.id || (trimmedText.isNotEmpty() && normalizeForComparison(it.text) == normalizeForComparison(trimmedText)) }
    _uiState.value = _uiState.value.copy(
        queuedMessages = _uiState.value.queuedMessages.filter { it.id != item.id }
    )

    val attachments = item.media?.mapNotNull { decodeBase64ToAttachment(it) } ?: emptyList()
    val cleanImageUrls = item.filteredImageUrls
    val (slashes, rest) = SlashCommandFilter.splitLeadingCommands(item.text, _uiState.value.slashCommands)
    val useManagedQueue = _uiState.value.managedQueueEnabled || (prefs?.managedQueueMergeEnabled == true)

    if (cascadeId.isBlank() || cascadeId.startsWith("local_draft_") || !useManagedQueue) {
        inFlightSendingQueueIds.remove(item.id)
        sendMessage(
            rest,
            attachments,
            forceImmediate = true,
            slashCommands = slashes.map { it.name },
            slashOptions = slashes,
            supersedesClientMessageId = item.clientMessageId,
            supersedesMessageId = knownServerMsgId
        )
        if (!cascadeId.isBlank() && !cascadeId.startsWith("local_draft_")) {
            viewModelScope.launch {
                var targetMsgId: String? = knownServerMsgId
                if (targetMsgId == null) {
                    for (waitMs in longArrayOf(350L, 1000L)) {
                        delay(waitMs)
                        apiClient.fetchMessages(cascadeId, limit = 15).onSuccess { res ->
                            val match = findServerQueueItem(res.queuedMessages, item, trimmedText)
                            if (match != null) targetMsgId = match.id
                        }
                        if (!targetMsgId.isNullOrBlank()) break
                    }
                }
                val msgId = targetMsgId
                if (!msgId.isNullOrBlank() && !msgId.startsWith("queue-")) {
                    apiClient.deleteAgentMessage(cascadeId, msgId, supersedesClientMessageId = item.clientMessageId)
                }
            }
        }
        return
    }

    val dispatchClientMessageId = java.util.UUID.randomUUID().toString()
    val optId = "optimistic-$dispatchClientMessageId"
    val confirmedMessages = _uiState.value.messages.filter { it.id != pendingOptimisticMessageId && !isOptimisticMessageId(it.id) }
    knownServerMessageIds = confirmedMessages.mapTo(HashSet()) { it.id }
    preSendMaxStepIndex = confirmedMessages.mapNotNull { extractStepIndex(it.id) }.maxOrNull() ?: -1
    lastLocalSendAtMs = now
    apiClient.invalidateMessagesEtagCache(cascadeId)

    val optMsg = GatewayMessageItem(
        id = optId,
        type = "user",
        role = "user",
        text = item.text,
        content = item.text,
        imageUrls = cleanImageUrls.takeIf { it.isNotEmpty() },
        clientMessageId = dispatchClientMessageId,
        imageDataList = attachments.map { it.byteArray }
    )
    pendingOptimisticMessageId = optId
    awaitingStartedAtMs = now
    _uiState.value = _uiState.value.copy(
        messages = _uiState.value.messages + optMsg,
        isRunning = true,
        isAwaitingResponse = true,
        isShowingCachedMessages = false,
        isSyncingLive = false,
        showJustSyncedPill = false,
        isLatestMessageError = false
    )
    setMessageDeliveryStatus(MessageDeliveryStatus.SENDING, deliveryKeysFor(optMsg))
    _scrollToBottomTrigger.value++
    saveSessionToCache()

    val capturedModel = _uiState.value.activeModel
    viewModelScope.launch {
        try {
            val fastRes = apiClient.dispatchManagedQueue(
                cascadeId = cascadeId,
                scope = "item",
                itemId = knownServerMsgId,
                clientMessageId = item.clientMessageId,
                dispatchClientMessageId = dispatchClientMessageId
            )
            val fastVal = fastRes.getOrNull()
            if (fastRes.isSuccess && fastVal?.ok == true) {
                if (_uiState.value.cascadeId == cascadeId) {
                    setMessageDeliveryStatus(MessageDeliveryStatus.DELIVERED, deliveryKeysFor(optMsg), autoClearAfterMs = 2800L)
                }
                return@launch
            }
            if (fastRes.isFailure) {
                // Roll back optimistic bubble, tombstones, delivery status, and running state only if still viewing the same chat
                if (_uiState.value.cascadeId == cascadeId) {
                    deletedQueueTombstones.remove(tombstone)
                    if (pendingOptimisticMessageId == optId) pendingOptimisticMessageId = null
                    awaitingStartedAtMs = prevAwaitingStartedAtMs
                    val keys = deliveryKeysFor(optMsg).toSet()
                    _uiState.value = _uiState.value.copy(
                        messages = _uiState.value.messages.filterNot { it.id == optId },
                        queuedMessages = originalQueued,
                        messageDeliveryStates = _uiState.value.messageDeliveryStates - keys,
                        isRunning = prevIsRunning,
                        isAwaitingResponse = prevIsAwaiting,
                        errorMessage = "发送队列消息失败: %s".loc(fastRes.exceptionOrNull()?.message.orEmpty())
                    )
                    saveSessionToCache()
                }
                return@launch
            }
            // HTTP 404: item is upstream-native (not in gateway managed queue) -> fall back to legacy send + delete
            if (_uiState.value.cascadeId == cascadeId) {
                if (pendingOptimisticMessageId == optId) pendingOptimisticMessageId = null
                setMessageDeliveryStatus(null, deliveryKeysFor(optMsg))
                _uiState.value = _uiState.value.copy(
                    messages = _uiState.value.messages.filterNot { it.id == optId }
                )
                sendMessage(
                    rest,
                    attachments,
                    forceImmediate = true,
                    slashCommands = slashes.map { it.name },
                    slashOptions = slashes,
                    supersedesClientMessageId = item.clientMessageId,
                    supersedesMessageId = knownServerMsgId
                )
            } else {
                // User already switched chats: send directly to the original cascadeId without touching the new chat's UI.
                val resolvedImages = resolveImagePayloadsForSend(attachments)
                apiClient.sendMessage(
                    cascadeId = cascadeId,
                    text = rest,
                    model = capturedModel,
                    images = resolvedImages.inlineImages,
                    deliveryStrategy = 1,
                    clientMessageId = dispatchClientMessageId,
                    supersedesClientMessageId = item.clientMessageId,
                    supersedesMessageId = knownServerMsgId,
                    mediaAttachmentIds = resolvedImages.mediaAttachmentIds,
                    slashCommands = slashes.map { it.name }
                )
            }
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

/**
 * Merge all currently queued items into ONE numbered message with explicit per-entry image mapping
 * and dispatch immediately via gateway `/gateway/queue-mode/dispatch` (scope = "all").
 */
internal fun ChatViewModel.sendAllQueuedMergedNow() {
    val items = _uiState.value.queuedMessages
    if (items.isEmpty()) return
    if (items.size == 1) {
        sendQueuedMessageNow(items.first())
        return
    }
    if (isDispatchingMergedQueue) return
    isDispatchingMergedQueue = true

    val cascadeId = _uiState.value.cascadeId
    val now = System.currentTimeMillis()
    val originalQueued = items
    val prevIsRunning = _uiState.value.isRunning
    val prevIsAwaiting = _uiState.value.isAwaitingResponse
    val prevAwaitingStartedAtMs = awaitingStartedAtMs
    val addedTombstones = mutableListOf<QueuedMessageTombstone>()

    items.forEach { it ->
        cancelInFlightQueueUpload(it.clientMessageId)
        val trimmed = it.text.trim()
        val tb = QueuedMessageTombstone(id = it.id, text = trimmed, deletedAt = now)
        addedTombstones.add(tb)
        deletedQueueTombstones.add(tb)
        pendingOptimisticQueueItems.removeAll { opt ->
            opt.id == it.id || (trimmed.isNotEmpty() && normalizeForComparison(opt.text) == normalizeForComparison(trimmed))
        }
    }
    _uiState.value = _uiState.value.copy(queuedMessages = emptyList())

    val allImageBytes = mutableListOf<ByteArray>()
    val allImageUrls = mutableListOf<String>()
    val consolidatedFileLines = mutableListOf<String>()
    val seenFileKeys = mutableSetOf<String>()
    var imgCursor = 1
    var vidCursor = 1
    var audCursor = 1
    var docCursor = 1

    val mergedLines = items.mapIndexed { idx, it ->
        val num = idx + 1
        val (cleanBodyRaw, parsedFiles) = com.antigravity.mobile.data.service.AttachmentRules.parseBlock(it.text)
        val body = cleanBodyRaw.trim()
        val decoded = it.media?.mapNotNull { b64 -> decodeBase64ToAttachment(b64)?.byteArray }.orEmpty()
        val urls = it.filteredImageUrls
        allImageBytes.addAll(decoded)
        allImageUrls.addAll(urls)
        val imgCount = maxOf(decoded.size, urls.size)

        val labels = mergedQueueAttachmentLabels()
        val badgeParts = mutableListOf<String>()
        if (imgCount > 0) {
            val start = imgCursor
            val end = imgCursor + imgCount - 1
            imgCursor += imgCount
            val prefix = if (labels.spaceBeforeIndex) "${labels.image} " else labels.image
            when {
                imgCount == 1 -> badgeParts.add("$prefix$start")
                imgCount == 2 -> badgeParts.add("$prefix$start${labels.joiner}$prefix$end")
                else -> badgeParts.add("$prefix$start-$end")
            }
        }
        for (f in parsedFiles) {
            val key = f.path.takeIf { it.isNotBlank() } ?: f.name
            if (seenFileKeys.add(key)) {
                consolidatedFileLines.add("- ${f.path} (${f.ext}, ${f.sizeLabel})")
            }
            val ext = f.name.substringAfterLast('.', "").lowercase()
            val sep = if (labels.spaceBeforeIndex) " " else ""
            when {
                com.antigravity.mobile.data.service.AttachmentRules.isVideoName(f.name) -> {
                    badgeParts.add("${labels.video}$sep$vidCursor: ${f.name}")
                    vidCursor++
                }
                ext in setOf("mp3", "m4a", "wav", "aac", "flac", "ogg", "opus", "caf") -> {
                    badgeParts.add("${labels.audio}$sep$audCursor: ${f.name}")
                    audCursor++
                }
                else -> {
                    badgeParts.add("${labels.document}$sep$docCursor: ${f.name}")
                    docCursor++
                }
            }
        }

        val assetTag = if (badgeParts.isNotEmpty()) "(${badgeParts.joinToString(labels.joiner)})" else ""
        when {
            assetTag.isNotEmpty() && body.isNotEmpty() -> "[$num] $assetTag $body"
            assetTag.isNotEmpty() -> "[$num] $assetTag"
            body.isNotEmpty() -> "[$num] $body"
            else -> ""
        }
    }.filter { it.isNotEmpty() }
    val joinedBody = mergedLines.joinToString("\n\n")
    val mergedText = if (consolidatedFileLines.isEmpty()) {
        joinedBody
    } else {
        val block = com.antigravity.mobile.data.service.AttachmentRules.BLOCK_HEADER + "\n" + consolidatedFileLines.joinToString("\n")
        if (joinedBody.isBlank()) block else "$joinedBody\n\n$block"
    }

    val dispatchClientMessageId = java.util.UUID.randomUUID().toString()
    val optId = "optimistic-$dispatchClientMessageId"
    val confirmedMessages = _uiState.value.messages.filter { it.id != pendingOptimisticMessageId && !isOptimisticMessageId(it.id) }
    knownServerMessageIds = confirmedMessages.mapTo(HashSet()) { it.id }
    preSendMaxStepIndex = confirmedMessages.mapNotNull { extractStepIndex(it.id) }.maxOrNull() ?: -1
    lastLocalSendAtMs = now
    apiClient.invalidateMessagesEtagCache(cascadeId)

    val optMsg = GatewayMessageItem(
        id = optId,
        type = "user",
        role = "user",
        text = mergedText,
        content = mergedText,
        imageUrls = allImageUrls.takeIf { it.isNotEmpty() },
        clientMessageId = dispatchClientMessageId,
        imageDataList = allImageBytes
    )
    pendingOptimisticMessageId = optId
    awaitingStartedAtMs = now
    _uiState.value = _uiState.value.copy(
        messages = _uiState.value.messages + optMsg,
        isRunning = true,
        isAwaitingResponse = true,
        isShowingCachedMessages = false,
        isSyncingLive = false,
        showJustSyncedPill = false,
        isLatestMessageError = false
    )
    setMessageDeliveryStatus(MessageDeliveryStatus.SENDING, deliveryKeysFor(optMsg))
    _scrollToBottomTrigger.value++
    saveSessionToCache()

    val capturedModel = _uiState.value.activeModel
    viewModelScope.launch {
        try {
            val fastRes = apiClient.dispatchManagedQueue(
                cascadeId = cascadeId,
                scope = "all",
                dispatchClientMessageId = dispatchClientMessageId
            )
            val fastVal = fastRes.getOrNull()
            if (fastRes.isSuccess && fastVal?.ok == true) {
                if (_uiState.value.cascadeId == cascadeId) {
                    setMessageDeliveryStatus(MessageDeliveryStatus.DELIVERED, deliveryKeysFor(optMsg), autoClearAfterMs = 2800L)
                }
                return@launch
            }
            if (fastRes.isFailure) {
                if (_uiState.value.cascadeId == cascadeId) {
                    deletedQueueTombstones.removeAll(addedTombstones.toSet())
                    if (pendingOptimisticMessageId == optId) pendingOptimisticMessageId = null
                    awaitingStartedAtMs = prevAwaitingStartedAtMs
                    val keys = deliveryKeysFor(optMsg).toSet()
                    _uiState.value = _uiState.value.copy(
                        messages = _uiState.value.messages.filterNot { it.id == optId },
                        queuedMessages = originalQueued,
                        messageDeliveryStates = _uiState.value.messageDeliveryStates - keys,
                        isRunning = prevIsRunning,
                        isAwaitingResponse = prevIsAwaiting,
                        errorMessage = "合并发送队列失败: %s".loc(fastRes.exceptionOrNull()?.message.orEmpty())
                    )
                    saveSessionToCache()
                }
                return@launch
            }
            // HTTP 404 fallback: send merged text + delete legacy upstream queue entries
            val mergedAttachments = items.flatMap { it.media?.mapNotNull { b64 -> decodeBase64ToAttachment(b64) }.orEmpty() }
            if (_uiState.value.cascadeId == cascadeId) {
                if (pendingOptimisticMessageId == optId) pendingOptimisticMessageId = null
                setMessageDeliveryStatus(null, deliveryKeysFor(optMsg))
                _uiState.value = _uiState.value.copy(
                    messages = _uiState.value.messages.filterNot { it.id == optId }
                )
                sendMessage(
                    mergedText,
                    mergedAttachments,
                    forceImmediate = true
                )
            } else {
                val resolvedImages = resolveImagePayloadsForSend(mergedAttachments)
                apiClient.sendMessage(
                    cascadeId = cascadeId,
                    text = mergedText,
                    model = capturedModel,
                    images = resolvedImages.inlineImages,
                    deliveryStrategy = 1,
                    clientMessageId = dispatchClientMessageId,
                    mediaAttachmentIds = resolvedImages.mediaAttachmentIds
                )
            }
            items.forEach { it ->
                val msgId = it.id.takeUnless { id -> id.startsWith("queue-") }
                if (!msgId.isNullOrBlank()) {
                    apiClient.deleteAgentMessage(cascadeId, msgId, supersedesClientMessageId = it.clientMessageId)
                }
            }
        } finally {
            isDispatchingMergedQueue = false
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
            var targetMsgId: String? = null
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
                }
            } finally {
                targetMsgId?.let { inFlightDeletingQueueIds.remove(it) }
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
            var targetMsgId: String? = null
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
                }
            } finally {
                targetMsgId?.let { inFlightDeletingQueueIds.remove(it) }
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
