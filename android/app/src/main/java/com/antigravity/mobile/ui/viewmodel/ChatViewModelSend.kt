package com.antigravity.mobile.ui.viewmodel

import com.antigravity.mobile.ui.util.loc
import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.Uri
import android.util.Base64
import android.util.Log
import androidx.lifecycle.viewModelScope
import com.antigravity.mobile.data.model.*
import com.antigravity.mobile.data.service.AttachmentRules
import com.antigravity.mobile.data.service.ErrorDiagnostics
import com.antigravity.mobile.data.service.detectImageMimeType
import com.antigravity.mobile.data.service.isMissingInboxAttachmentError
import com.antigravity.mobile.data.service.updateCascadePermissionPreset
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import java.io.ByteArrayOutputStream
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.TimeZone
import java.util.UUID
import kotlin.math.roundToInt

internal fun isTimeoutOrDispatchedMessage(msg: String): Boolean =
    ErrorDiagnostics.isTimeoutOrDispatchedMessage(msg)

internal fun ChatViewModel.decodeBase64ToAttachment(raw: String): AttachmentImage? {
    return try {
        val cleaned = if (raw.contains(",")) raw.substringAfter(",") else raw
        val bytes = Base64.decode(cleaned, Base64.DEFAULT)
        if (bytes.isEmpty()) return null
        AttachmentImage(
            uri = Uri.EMPTY,
            bitmap = null,
            byteArray = bytes
        )
    } catch (_: Exception) {
        null
    }
}

private const val MAX_IMAGE_INPUT_BYTES = 50 * 1024 * 1024 // 50 MiB ceiling per picked image

private fun readBoundedImageBytes(input: java.io.InputStream, maxBytes: Int = MAX_IMAGE_INPUT_BYTES): ByteArray? {
    val out = ByteArrayOutputStream()
    val buf = ByteArray(16 * 1024)
    var total = 0
    while (true) {
        val n = input.read(buf)
        if (n < 0) break
        if (n == 0) continue
        total += n
        if (total > maxBytes) return null
        out.write(buf, 0, n)
    }
    return out.toByteArray()
}

internal fun ChatViewModel.compressAndResizeImage(bytes: ByteArray, maxDim: Int = 2048): ByteArray? {
    var decodedBitmap: Bitmap? = null
    var finalBitmap: Bitmap? = null
    return try {
        val boundsOptions = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        BitmapFactory.decodeByteArray(bytes, 0, bytes.size, boundsOptions)
        val width = boundsOptions.outWidth
        val height = boundsOptions.outHeight
        if (width <= 0 || height <= 0) return null

        var sampleSize = 1
        val largest = maxOf(width, height)
        if (largest > maxDim) {
            while ((largest / (sampleSize * 2)) >= maxDim) {
                sampleSize *= 2
            }
        }

        val decodeOptions = BitmapFactory.Options().apply {
            inSampleSize = sampleSize
            inPreferredConfig = Bitmap.Config.ARGB_8888
        }
        decodedBitmap = BitmapFactory.decodeByteArray(bytes, 0, bytes.size, decodeOptions) ?: return null

        val currentLargest = maxOf(decodedBitmap.width, decodedBitmap.height)
        finalBitmap = if (currentLargest > maxDim) {
            val ratio = maxDim.toFloat() / currentLargest
            val targetWidth = (decodedBitmap.width * ratio).roundToInt().coerceAtLeast(1)
            val targetHeight = (decodedBitmap.height * ratio).roundToInt().coerceAtLeast(1)
            Bitmap.createScaledBitmap(decodedBitmap, targetWidth, targetHeight, true)
        } else {
            decodedBitmap
        }

        val outputStream = ByteArrayOutputStream()
        finalBitmap.compress(Bitmap.CompressFormat.JPEG, 85, outputStream)
        outputStream.toByteArray()
    } catch (_: OutOfMemoryError) {
        null
    } catch (_: Exception) {
        null
    } finally {
        if (finalBitmap != null && finalBitmap !== decodedBitmap && !finalBitmap.isRecycled) {
            finalBitmap.recycle()
        }
        if (decodedBitmap != null && !decodedBitmap.isRecycled) {
            decodedBitmap.recycle()
        }
    }
}

internal fun encodeBitmapToJpegBytes(
    bitmap: Bitmap,
    maxDim: Int = 2048,
    quality: Int = 85
): ByteArray? {
    return try {
        if (bitmap.isRecycled || bitmap.width <= 0 || bitmap.height <= 0) return null
        val largest = maxOf(bitmap.width, bitmap.height)
        val targetBitmap = if (largest > maxDim) {
            val ratio = maxDim.toFloat() / largest.toFloat()
            val targetW = (bitmap.width * ratio).roundToInt().coerceAtLeast(1)
            val targetH = (bitmap.height * ratio).roundToInt().coerceAtLeast(1)
            Bitmap.createScaledBitmap(bitmap, targetW, targetH, true)
        } else {
            bitmap
        }
        val outputStream = ByteArrayOutputStream()
        targetBitmap.compress(Bitmap.CompressFormat.JPEG, quality, outputStream)
        val bytes = outputStream.toByteArray()
        if (targetBitmap !== bitmap) {
            targetBitmap.recycle()
        }
        bytes.takeIf { it.isNotEmpty() }
    } catch (_: Exception) {
        null
    }
}

internal fun ChatViewModel.addEditedImage(bitmap: Bitmap) {
    val targetCid = _uiState.value.cascadeId
    viewModelScope.launch(Dispatchers.IO) {
        val processed = encodeBitmapToJpegBytes(bitmap) ?: return@launch
        val sha = DraftSyncHelpers.sha256Hex(processed)
        val attachment = AttachmentImage(
            uri = Uri.EMPTY,
            bitmap = null,
            byteArray = processed,
            mimeType = "image/jpeg",
            sha256 = sha,
            filename = "image_${sha.take(10)}.jpg",
            sizeBytes = processed.size.toLong(),
            isThumbOnly = false
        )
        var updatedImages: List<AttachmentImage> = emptyList()
        var added = false
        _uiState.update { cur ->
            if (cur.cascadeId != targetCid || cur.selectedImages.size >= ChatViewModel.MAX_DRAFT_IMAGES) {
                added = false
                updatedImages = cur.selectedImages
                cur
            } else {
                added = true
                updatedImages = (cur.selectedImages + attachment).take(ChatViewModel.MAX_DRAFT_IMAGES)
                cur.copy(selectedImages = updatedImages)
            }
        }
        if (!added) return@launch
        if (targetCid.isNotBlank()) {
            prefs?.saveDraftImages(targetCid, updatedImages.map { it.byteArray })
            prefs?.saveDraftImageMetas(targetCid, updatedImages.map { it.toPersistedMeta() })
            if (targetCid.startsWith("local_draft_")) {
                val existing = prefs?.getLocalDraftSession(targetCid)
                val project = currentDraftProject ?: existing?.project
                if (project != null) {
                    val session = existing ?: LocalDraftSession(id = targetCid, project = project)
                    session.draftText = _inputText.value
                    session.updatedAtEpochMs = System.currentTimeMillis()
                    prefs?.saveLocalDraftSession(session)
                }
            }
            draftSyncManager?.uploadDraftImageEagerly(
                localId = targetCid,
                bytes = attachment.byteArray,
                mimeType = attachment.mimeType,
                filename = attachment.filename
            )
        }
    }
}

internal fun ChatViewModel.replaceDraftImage(index: Int, bitmap: Bitmap) {
    val targetCid = _uiState.value.cascadeId
    viewModelScope.launch(Dispatchers.IO) {
        val processed = encodeBitmapToJpegBytes(bitmap) ?: return@launch
        val sha = DraftSyncHelpers.sha256Hex(processed)
        var replaced = false
        var previousAttachment: AttachmentImage? = null
        var updatedImages: List<AttachmentImage> = emptyList()
        val replacement = AttachmentImage(
            uri = Uri.EMPTY,
            bitmap = null,
            byteArray = processed,
            mimeType = "image/jpeg",
            sha256 = sha,
            filename = "image_${sha.take(10)}.jpg",
            sizeBytes = processed.size.toLong(),
            isThumbOnly = false
        )
        _uiState.update { cur ->
            if (cur.cascadeId != targetCid || index !in cur.selectedImages.indices) {
                replaced = false
                previousAttachment = null
                updatedImages = cur.selectedImages
                cur
            } else {
                previousAttachment = cur.selectedImages[index]
                val next = cur.selectedImages.toMutableList()
                next[index] = replacement
                replaced = true
                updatedImages = next
                cur.copy(selectedImages = next)
            }
        }
        if (!replaced) return@launch
        if (targetCid.isNotBlank()) {
            prefs?.saveDraftImages(targetCid, updatedImages.map { it.byteArray })
            prefs?.saveDraftImageMetas(targetCid, updatedImages.map { it.toPersistedMeta() })
            if (targetCid.startsWith("local_draft_")) {
                val existing = prefs?.getLocalDraftSession(targetCid)
                val project = currentDraftProject ?: existing?.project
                if (project != null) {
                    val session = existing ?: LocalDraftSession(id = targetCid, project = project)
                    session.draftText = _inputText.value
                    session.updatedAtEpochMs = System.currentTimeMillis()
                    prefs?.saveLocalDraftSession(session)
                }
            }
            val oldAttachmentId = previousAttachment?.attachmentId
            val oldSha = previousAttachment?.sha256.orEmpty()
            if (!oldAttachmentId.isNullOrBlank() && !oldSha.equals(sha, ignoreCase = true)) {
                draftSyncManager?.onLocalAttachmentChanged(targetCid, removedAttachmentId = oldAttachmentId)
            }
            draftSyncManager?.uploadDraftImageEagerly(
                localId = targetCid,
                bytes = replacement.byteArray,
                mimeType = replacement.mimeType,
                filename = replacement.filename
            )
        }
    }
}

internal fun ChatViewModel.addImagesFromUris(context: Context, uris: List<Uri>) {
    val appContext = context.applicationContext
    val targetCid = _uiState.value.cascadeId
    viewModelScope.launch(Dispatchers.IO) {
        val newAttachments = mutableListOf<AttachmentImage>()
        for (uri in uris) {
            try {
                val bytes = appContext.contentResolver.openInputStream(uri)?.use {
                    readBoundedImageBytes(it, MAX_IMAGE_INPUT_BYTES)
                } ?: continue
                val processed = compressAndResizeImage(bytes)
                if (processed != null) {
                    val sha = DraftSyncHelpers.sha256Hex(processed)
                    newAttachments.add(
                        AttachmentImage(
                            uri = uri,
                            bitmap = null,
                            byteArray = processed,
                            mimeType = "image/jpeg",
                            sha256 = sha,
                            filename = "image_${sha.take(10)}.jpg",
                            sizeBytes = processed.size.toLong()
                        )
                    )
                } else {
                    val mime = appContext.contentResolver.getType(uri) ?: "image/jpeg"
                    val sha = DraftSyncHelpers.sha256Hex(bytes)
                    val ext = when {
                        mime.contains("png", ignoreCase = true) -> "png"
                        mime.contains("webp", ignoreCase = true) -> "webp"
                        mime.contains("avif", ignoreCase = true) -> "avif"
                        mime.contains("gif", ignoreCase = true) -> "gif"
                        else -> "jpg"
                    }
                    newAttachments.add(
                        AttachmentImage(
                            uri = uri,
                            bitmap = null,
                            byteArray = bytes,
                            mimeType = mime,
                            sha256 = sha,
                            filename = "image_${sha.take(10)}.$ext",
                            sizeBytes = bytes.size.toLong()
                        )
                    )
                }
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                // Ignore unreadable image
            }
        }
        if (newAttachments.isNotEmpty()) {
            var updatedImages: List<AttachmentImage> = emptyList()
            var appliedToActiveUi = false
            _uiState.update { cur ->
                if (cur.cascadeId == targetCid) {
                    appliedToActiveUi = true
                    updatedImages = (cur.selectedImages + newAttachments).take(ChatViewModel.MAX_DRAFT_IMAGES)
                    cur.copy(selectedImages = updatedImages)
                } else {
                    appliedToActiveUi = false
                    cur
                }
            }
            if (appliedToActiveUi && targetCid.isNotBlank()) {
                prefs?.saveDraftImages(targetCid, updatedImages.map { it.byteArray })
                prefs?.saveDraftImageMetas(targetCid, updatedImages.map { it.toPersistedMeta() })
                if (targetCid.startsWith("local_draft_")) {
                    val existing = prefs?.getLocalDraftSession(targetCid)
                    val project = currentDraftProject ?: existing?.project
                    if (project != null) {
                        val session = existing ?: LocalDraftSession(id = targetCid, project = project)
                        session.draftText = _inputText.value
                        session.updatedAtEpochMs = System.currentTimeMillis()
                        prefs?.saveLocalDraftSession(session)
                    }
                }
                newAttachments.forEach { att ->
                    draftSyncManager?.uploadDraftImageEagerly(
                        localId = targetCid,
                        bytes = att.byteArray,
                        mimeType = att.mimeType,
                        filename = att.filename
                    )
                }
            }
        }
    }
}

internal fun ChatViewModel.removeImage(index: Int) {
    val current = _uiState.value.selectedImages.toMutableList()
    if (index in current.indices) {
        val removed = current.removeAt(index)
        _uiState.value = _uiState.value.copy(selectedImages = current)
        val cid = _uiState.value.cascadeId
        if (cid.isNotBlank()) {
            prefs?.saveDraftImages(cid, current.map { it.byteArray })
            prefs?.saveDraftImageMetas(cid, current.map { it.toPersistedMeta() })
            if (cid.startsWith("local_draft_")) {
                val existing = prefs?.getLocalDraftSession(cid)
                val project = currentDraftProject ?: existing?.project
                if (project != null) {
                    val session = existing ?: LocalDraftSession(id = cid, project = project)
                    session.draftText = _inputText.value
                    session.updatedAtEpochMs = System.currentTimeMillis()
                    prefs?.saveLocalDraftSession(session)
                }
            }
            draftSyncManager?.onLocalAttachmentChanged(cid, removedAttachmentId = removed.attachmentId)
        }
    }
}

internal fun ChatViewModel.saveDraftFor(
    targetCid: String,
    text: String,
    imageBytes: List<ByteArray>? = null,
    imageMetas: List<PersistedDraftImageMeta>? = null,
    flushRemote: Boolean = false
) {
    if (targetCid.isBlank()) return
    prefs?.let { p ->
        p.setDraftText(targetCid, text)
        if (flushRemote) {
            p.flushPendingDraftWrites()
        }
        if (imageBytes != null) {
            p.saveDraftImages(targetCid, imageBytes)
            if (imageMetas != null) {
                p.saveDraftImageMetas(targetCid, imageMetas)
            }
        }
        if (targetCid.startsWith("local_draft_")) {
            val slashes = if (targetCid == _uiState.value.cascadeId) _uiState.value.selectedSlashCommands else null
            val session = p.getLocalDraftSession(targetCid)
            if (session != null) {
                val updated = session.copy(
                    draftText = text,
                    draftSlashCommands = slashes ?: session.draftSlashCommands,
                    updatedAtEpochMs = System.currentTimeMillis()
                )
                p.saveLocalDraftSession(updated)
            } else {
                val project = currentDraftProject
                if (project != null) {
                    val newSession = LocalDraftSession(
                        id = targetCid,
                        project = project,
                        draftText = text,
                        draftSlashCommands = slashes.orEmpty(),
                        createdAtEpochMs = System.currentTimeMillis(),
                        updatedAtEpochMs = System.currentTimeMillis()
                    )
                    p.saveLocalDraftSession(newSession)
                }
            }
        }
    }
    if (flushRemote) {
        draftSyncManager?.flushScopeNow(targetCid)
    }
    if (!targetCid.startsWith("local_draft_") && targetCid == _uiState.value.cascadeId) {
        saveSessionToCache()
    }
}

internal data class ResolvedSendImages(
    val inlineImages: List<Pair<ByteArray, String>>,
    val mediaAttachmentIds: List<String>
)

/**
 * Resolves draft images for sending: any image already eagerly uploaded to Gateway Inbox
 * (`attachmentId` present) travels as a lightweight 16-byte ID in `mediaAttachmentIds` so the
 * gateway hydrates it from SSD in ~1ms instead of re-uploading megabytes of duplicate base64.
 */
internal suspend fun ChatViewModel.resolveImagePayloadsForSend(
    attachments: List<AttachmentImage>,
    forBtw: Boolean = false
): ResolvedSendImages = withContext(Dispatchers.IO) {
    val inline = mutableListOf<Pair<ByteArray, String>>()
    val mediaIds = mutableListOf<String>()
    val canUseMediaIds = if (forBtw) {
        draftSyncManager?.supportsBtwMediaAttachmentIds == true
    } else {
        draftSyncManager?.supportsCloudDraftSend == true
    }
    for (img in attachments) {
        var attId = img.attachmentId?.trim()?.lowercase()?.takeIf { it.isNotEmpty() }
        if (canUseMediaIds && attId == null && img.sha256.isNotBlank()) {
            attId = draftSyncManager?.awaitInFlightImageUpload(img.sha256, timeoutMs = 12_000L)
        }
        if (canUseMediaIds && attId != null && mediaIds.size < 24) {
            mediaIds.add(attId)
            continue
        }
        val resolvedBytes = if (img.isThumbOnly && !img.attachmentId.isNullOrBlank()) {
            apiClient.fetchAttachmentBytes(img.attachmentId, previewThumb = false)
                .getOrNull()
                ?.takeIf { it.isNotEmpty() }
                ?: img.byteArray
        } else {
            img.byteArray
        }
        if (resolvedBytes.isNotEmpty()) {
            inline.add(Pair(resolvedBytes, detectImageMimeType(resolvedBytes, img.mimeType)))
        }
    }
    ResolvedSendImages(inlineImages = inline, mediaAttachmentIds = mediaIds)
}

private suspend fun ChatViewModel.sendMessageWithStaleMediaFallback(
    localDraftId: String,
    cascadeId: String,
    text: String,
    model: String?,
    attachments: List<AttachmentImage>,
    resolvedImages: ResolvedSendImages,
    deliveryStrategy: Int? = null,
    clientMessageId: String? = null,
    supersedesClientMessageId: String? = null,
    supersedesMessageId: String? = null,
    attachmentIds: List<String> = emptyList(),
    slashCommands: List<String> = emptyList(),
    contextItems: List<ContextMentionItem> = emptyList(),
    draftScopeKey: String? = null,
    cloudDraft: com.antigravity.mobile.data.service.DraftSyncManager.CloudDraftSendDescriptor? = null
): Result<Unit> {
    val first = apiClient.sendMessage(
        cascadeId = cascadeId,
        text = text,
        model = model,
        images = resolvedImages.inlineImages,
        deliveryStrategy = deliveryStrategy,
        clientMessageId = clientMessageId,
        supersedesClientMessageId = supersedesClientMessageId,
        supersedesMessageId = supersedesMessageId,
        attachmentIds = attachmentIds,
        mediaAttachmentIds = resolvedImages.mediaAttachmentIds,
        slashCommands = slashCommands,
        contextItems = contextItems,
        draftScopeKey = draftScopeKey,
        useCloudDraft = cloudDraft != null,
        draftRev = cloudDraft?.rev
    )
    if (first.isSuccess) return first
    val err = first.exceptionOrNull()
    val canRetryInline = (resolvedImages.mediaAttachmentIds.isNotEmpty() || cloudDraft != null) &&
        attachments.any { it.byteArray.isNotEmpty() } &&
        isMissingInboxAttachmentError(err)
    if (!canRetryInline) return first

    val staleIds = resolvedImages.mediaAttachmentIds.toSet()
    val localShas = attachments.mapNotNull { it.sha256.takeIf(String::isNotBlank) }.toSet()
    draftSyncManager?.evictStaleAttachmentIds(localDraftId, staleIds, localShas)
    val fallbackInline = attachments.mapNotNull { img ->
        img.byteArray.takeIf { it.isNotEmpty() }?.let { bytes ->
            Pair(bytes, detectImageMimeType(bytes, img.mimeType))
        }
    }
    if (fallbackInline.isEmpty()) return first
    return apiClient.sendMessage(
        cascadeId = cascadeId,
        text = text,
        model = model,
        images = fallbackInline,
        deliveryStrategy = deliveryStrategy,
        clientMessageId = clientMessageId,
        supersedesClientMessageId = supersedesClientMessageId,
        supersedesMessageId = supersedesMessageId,
        attachmentIds = attachmentIds,
        mediaAttachmentIds = emptyList(),
        slashCommands = slashCommands,
        contextItems = contextItems,
        draftScopeKey = draftScopeKey,
        useCloudDraft = false,
        draftRev = null
    )
}

fun ChatViewModel.toggleQueueDeliveryMode() {
    val nextMode = if (_uiState.value.queueDeliveryMode == "sequential") "merge" else "sequential"
    setQueueDeliveryMode(nextMode)
}

fun ChatViewModel.setQueueDeliveryMode(mode: String) {
    val normalized = if (mode == "sequential") "sequential" else "merge"
    val previous = _uiState.value.queueDeliveryMode
    if (previous == normalized) return
    _uiState.value = _uiState.value.copy(queueDeliveryMode = normalized)
    val cid = _uiState.value.cascadeId
    if (cid.isBlank() || cid.startsWith("local_draft_")) return
    viewModelScope.launch {
        apiClient.setQueueMode(cid, normalized).onSuccess { confirmed ->
            if (_uiState.value.cascadeId == cid) {
                _uiState.value = _uiState.value.copy(queueDeliveryMode = confirmed)
            }
        }.onFailure {
            if (_uiState.value.cascadeId == cid) {
                _uiState.value = _uiState.value.copy(queueDeliveryMode = previous)
            }
        }
    }
}

enum class SendDeliveryOverride {
    AUTO,
    QUEUE,
    IMMEDIATE
}

internal fun ChatViewModel.sendMessage(
    text: String,
    attachments: List<AttachmentImage> = emptyList(),
    forceImmediate: Boolean = false,
    deliveryOverride: SendDeliveryOverride = SendDeliveryOverride.AUTO,
    files: List<AttachmentFile> = emptyList(),
    slashCommands: List<String> = emptyList(),
    slashOptions: List<SlashCommandOption> = emptyList(),
    consumeDraftContextItems: Boolean = true,
    supersedesClientMessageId: String? = null,
    supersedesMessageId: String? = null,
    draftScopeKey: String? = null
) {
    val cascadeId = _uiState.value.cascadeId
    if (!_uiState.value.isPostSendStopGuarded) {
        armPostSendStopGuard(650L)
    }
    // The gateway appends the attachment block to the text; mirror it locally so optimistic
    // bubbles and queued items match what the server will echo back.
    val bodyText = AttachmentRules.appendBlock(text, files)
    val cleanSlashes = slashCommands.map { it.trim() }.filter { it.isNotEmpty() }
    // language_server 把斜杠命令的显示文本生成为 "/name1 /name2 内容"，本地气泡与队列条目保持一致
    val displayText = SlashCommandFilter.displayText(cleanSlashes, bodyText)
    val attachmentIds = files.mapNotNull { it.attachmentId }
    val ctxItems = if (consumeDraftContextItems) _uiState.value.selectedContextItems else emptyList()
    if ((consumeDraftContextItems && ctxItems.isNotEmpty()) || _uiState.value.suggestedResponses.isNotEmpty()) {
        _uiState.value = _uiState.value.copy(
            selectedContextItems = if (consumeDraftContextItems) emptyList() else _uiState.value.selectedContextItems,
            suggestedResponses = emptyList(),
            suggestedResponseSource = "",
            dismissedPredictedSuggestion = null
        )
    }
    val model = _uiState.value.activeModel

    val stateNow = _uiState.value
    val effectiveDeliveryStrategy = prefs?.messageDeliveryStrategy ?: stateNow.deliveryStrategy
    val isImmediateStrategy = effectiveDeliveryStrategy == "immediate"
    val isBusyOrQueued = stateNow.isRunning
        || stateNow.isAwaitingResponse
        || stateNow.runningTasks.hasBlockingTasks
        || stateNow.subagents.any { it.isRunning }
        || stateNow.queuedMessages.isNotEmpty()
    val effectiveOverride = if (forceImmediate) SendDeliveryOverride.IMMEDIATE else deliveryOverride
    val canQueue = when (effectiveOverride) {
        SendDeliveryOverride.IMMEDIATE -> false
        SendDeliveryOverride.QUEUE -> isBusyOrQueued && cascadeId.isNotBlank() && !cascadeId.startsWith("local_draft_")
        SendDeliveryOverride.AUTO -> !isImmediateStrategy && isBusyOrQueued && cascadeId.isNotBlank() && !cascadeId.startsWith("local_draft_")
    }

    if (canQueue) {
        val queueDisplayText = displayText.ifBlank {
            ctxItems.firstOrNull { it.isQuote }?.let { "“${it.quoteCompactPreview}”" } ?: displayText
        }
        if (queueDisplayText.isNotBlank()) {
            disarmMatchingTextTombstones(deletedQueueTombstones, queueDisplayText)
        }
        val mediaBase64 = attachments.map { att ->
            Base64.encodeToString(att.byteArray, Base64.NO_WRAP)
        }.takeIf { it.isNotEmpty() }
        // 同一个 uuid 既做本地乐观条目的 id，也随消息发给网关（写进 tags），之后在服务端队列里按它精确对应
        val queueClientMsgId = UUID.randomUUID().toString()
        val queueItem = QueuedMessageItem(
            id = "queue-$queueClientMsgId",
            text = queueDisplayText,
            media = mediaBase64,
            clientMessageId = queueClientMsgId
        )
        val lastUserMsgId = _uiState.value.messages.lastOrNull { it.isUser }?.id
        pendingOptimisticQueueItems.add(
            PendingOptimisticQueueItem(
                id = queueItem.id,
                text = queueDisplayText,
                media = mediaBase64,
                imageUrls = null,
                createdAt = System.currentTimeMillis(),
                enqueuedAfterMessageId = lastUserMsgId,
                clientMessageId = queueClientMsgId
            )
        )
        _uiState.value = _uiState.value.copy(
            queuedMessages = syncQueuedMessages(_uiState.value.queuedMessages)
        )
        _scrollToBottomTrigger.value++
        saveSessionToCache()
        notifyConversationUpdated()

        val targetCascadeId = cascadeId
        val queueSendGen = sessionGeneration
        markQueueItemInFlight(queueClientMsgId, true)
        val uploadJob = viewModelScope.launch {
            fun isSupersededOrCancelled(): Boolean =
                !isActive || cancelledQueueClientIds.contains(queueClientMsgId)

            if (isSupersededOrCancelled()) return@launch
            val resolvedImages = resolveImagePayloadsForSend(attachments)
            if (isSupersededOrCancelled()) return@launch
            val cloudDraft = if (cleanSlashes.isEmpty()) {
                draftSyncManager?.resolveCloudDraftSend(
                    scopeKey = draftScopeKey,
                    text = text,
                    mediaAttachmentIds = resolvedImages.mediaAttachmentIds,
                    attachmentIds = attachmentIds,
                    hasInlineImages = resolvedImages.inlineImages.isNotEmpty(),
                    allFilesUploaded = files.all { !it.attachmentId.isNullOrBlank() }
                )
            } else {
                null
            }

            suspend fun attemptSend(): Result<Unit> = sendMessageWithStaleMediaFallback(
                localDraftId = targetCascadeId,
                cascadeId = targetCascadeId,
                text = text,
                model = model,
                attachments = attachments,
                resolvedImages = resolvedImages,
                deliveryStrategy = 2,
                clientMessageId = queueClientMsgId,
                attachmentIds = attachmentIds,
                slashCommands = cleanSlashes,
                contextItems = ctxItems,
                draftScopeKey = draftScopeKey,
                cloudDraft = cloudDraft
            )

            var result = attemptSend()
            if (isSupersededOrCancelled()) return@launch
            if (result.isFailure) {
                if (!ErrorDiagnostics.isTimeoutOrDispatchedError(result.exceptionOrNull())) {
                    delay(800L)
                    if (isSupersededOrCancelled()) return@launch
                    result = attemptSend()
                }
            }

            if (isSupersededOrCancelled()) return@launch

            result.onSuccess {
                if (sessionGeneration == queueSendGen && _uiState.value.cascadeId == targetCascadeId) {
                    markQueueItemDelivered(queueClientMsgId)
                }
            }.onFailure { err ->
                if (isSupersededOrCancelled()) return@onFailure
                val errMsg = err.message.orEmpty()
                Log.w("ChatViewModel", "Failed to deliver queued message upstream: $errMsg", err)
                if (ErrorDiagnostics.isTimeoutOrDispatchedError(err)) {
                    if (sessionGeneration == queueSendGen && _uiState.value.cascadeId == targetCascadeId) {
                        markQueueItemConfirming(queueClientMsgId)
                    }
                    // Server may have received the queued message; reconcile after a short delay without duplicating draft.
                    delay(2000L)
                    if (isSupersededOrCancelled()) return@onFailure
                    if (sessionGeneration == queueSendGen && _uiState.value.cascadeId == targetCascadeId) {
                        apiClient.fetchMessages(targetCascadeId, limit = 15).onSuccess { payload ->
                            if (sessionGeneration == queueSendGen && _uiState.value.cascadeId == targetCascadeId) {
                                val msgs = payload.messages?.let { mergeIncomingMessages(it) } ?: _uiState.value.messages
                                _uiState.value = _uiState.value.copy(
                                    queuedMessages = syncQueuedMessages(payload.queuedMessages, msgs)
                                )
                            }
                        }
                    }
                    return@onFailure
                }

                // Hard delivery failure: remove unconfirmed optimistic card & restore unsent text into input/draft.
                pendingOptimisticQueueItems.removeAll { it.id == queueItem.id }
                if (_uiState.value.cascadeId == targetCascadeId) {
                    val remainingQueue = _uiState.value.queuedMessages.filterNot { it.id == queueItem.id }
                    val restoredText = if (text.isNotBlank()) {
                        val existing = _inputText.value
                        if (existing.isBlank()) text else "$existing\n$text"
                    } else {
                        _inputText.value
                    }
                    if (text.isNotBlank()) {
                        _inputText.value = restoredText
                        prefs?.setDraftText(targetCascadeId, restoredText)
                    }
                    val restoredCtx = if (_uiState.value.selectedContextItems.isEmpty() && ctxItems.isNotEmpty()) {
                        ctxItems
                    } else {
                        _uiState.value.selectedContextItems
                    }
                    val restoredSlashes = if (_uiState.value.selectedSlashCommands.isEmpty() && slashOptions.isNotEmpty()) {
                        slashOptions
                    } else {
                        _uiState.value.selectedSlashCommands
                    }
                    _uiState.value = _uiState.value.copy(
                        queuedMessages = remainingQueue,
                        selectedContextItems = restoredCtx,
                        selectedSlashCommands = restoredSlashes,
                        errorMessage = "排队消息发送失败，已恢复到输入框".loc
                    )
                    saveSessionToCache()
                    notifyConversationUpdated()
                } else if (text.isNotBlank()) {
                    val saved = prefs?.getDraftText(targetCascadeId).orEmpty()
                    val merged = if (saved.isBlank()) text else "$saved\n$text"
                    prefs?.setDraftText(targetCascadeId, merged)
                }
            }
        }
        inFlightQueueUploadJobs[queueClientMsgId] = uploadJob
        uploadJob.invokeOnCompletion {
            inFlightQueueUploadJobs.remove(queueClientMsgId, uploadJob)
            if (sessionGeneration == queueSendGen && _uiState.value.cascadeId == targetCascadeId) {
                markQueueItemInFlight(queueClientMsgId, false)
            }
        }
        return
    }

    val imageBytesList = attachments.map { it.byteArray }

    // Snapshot known server message IDs & max step before appending the optimistic user bubble
    val confirmedMessages = _uiState.value.messages.filterNot {
        it.id == pendingOptimisticMessageId || it.id.startsWith("opt_") || it.id.startsWith("optimistic-")
    }
    knownServerMessageIds = confirmedMessages.map { it.id }.toSet()
    preSendMaxStepIndex = maxStepIndexOf(confirmedMessages)
    lastLocalSendAtMs = System.currentTimeMillis()
    revertedStepFloor = null
    revertedStepFloorUntilMs = 0L
    if (cascadeId.isNotBlank() && !cascadeId.startsWith("local_draft_") && !cascadeId.startsWith("draft_")) {
        prefs?.setLastViewTime(cascadeId, System.currentTimeMillis())
        ChatScrollBookmarkStore.clear(cascadeId)
    }

    // Optimistically add user bubble (append random suffix to avoid same-millisecond collisions)
    val optId = "opt_${System.currentTimeMillis()}_${UUID.randomUUID().toString().take(6)}"
    pendingOptimisticMessageId = optId
    val optSlashMentions = if (cleanSlashes.isNotEmpty()) {
        cleanSlashes.map { cmdName ->
            val matched = slashOptions.firstOrNull { it.name == cmdName }
                ?: _uiState.value.slashCommands.firstOrNull { it.name == cmdName }
            val kind = matched?.kind ?: if (com.antigravity.mobile.data.model.SlashCommandIconCatalog.defaultSystemIcons.containsKey(cmdName)) "system" else "skill"
            val icon = com.antigravity.mobile.data.model.SlashCommandIconCatalog.resolveIcon(cmdName, matched?.icon, kind)
            com.antigravity.mobile.data.model.SlashCommandMention(name = cmdName, icon = icon, kind = kind, definitionPath = matched?.definitionPath)
        }
    } else null
    val optQuotes = ctxItems
        .filter { it.isQuote && it.quoteText.isNotEmpty() }
        .map { com.antigravity.mobile.data.model.QuotedTextItem(content = it.quoteText, label = "Quote") }
        .takeIf { it.isNotEmpty() }
    val optimisticUserMsg = GatewayMessageItem(
        id = optId,
        type = "user",
        role = "user",
        text = displayText,
        content = displayText,
        timestamp = com.antigravity.mobile.data.model.MessageTimestampFormatter.isoNow(),
        imageDataList = imageBytesList,
        slashCommands = optSlashMentions,
        quotes = optQuotes,
        clientMessageId = optId
    )
    awaitingStartedAtMs = System.currentTimeMillis()
    hasObservedServerRunningForAwaiting = false
    val baselineStepCount = _uiState.value.stepCount
    _uiState.value = _uiState.value.copy(
        messages = _uiState.value.messages + optimisticUserMsg,
        isRunning = true,
        isAwaitingResponse = true,
        isShowingCachedMessages = false,
        isSyncingLive = false,
        showJustSyncedPill = false,
        isLatestMessageError = false
    )
    setMessageDeliveryStatus(MessageDeliveryStatus.SENDING, deliveryKeysFor(optimisticUserMsg))
    if (cascadeId.isNotBlank() && !cascadeId.startsWith("local_draft_") && !cascadeId.startsWith("draft_")) {
        PendingOptimisticSendStore.record(
            cascadeId = cascadeId,
            message = optimisticUserMsg,
            preSendMaxStepIndex = preSendMaxStepIndex,
            knownServerMessageIds = knownServerMessageIds
        )
    }
    _scrollToBottomTrigger.value++
    notifyConversationUpdated()
    saveSessionToCache()

    if (cascadeId.startsWith("local_draft_")) {
        val draftSession = prefs?.getLocalDraftSession(cascadeId)
        val project = currentDraftProject ?: draftSession?.project ?: ProjectItem.PURE_CHAT
        val isPure = project.isPureChat
        val pid = if (isPure) "outside-of-project" else (project.rawId ?: (if (project.id != project.uri) project.id else null))
        val wsUri = if (isPure) "" else project.uri
        val capturedDraftPermMode = _uiState.value.localDraftPermissionMode?.takeIf { it.isNotBlank() }
        val needsSeparateSend = attachments.isNotEmpty() || files.isNotEmpty() || cleanSlashes.isNotEmpty() || ctxItems.isNotEmpty() || capturedDraftPermMode != null
        val initialPrompt = if (needsSeparateSend) "" else text

        viewModelScope.launch {
            val createRes = apiClient.createCascade(
                workspaceUri = wsUri,
                prompt = initialPrompt,
                model = model,
                projectId = pid,
                cloud = project.isCloud,
                backend = project.backend
            )
            createRes.onSuccess { newCascadeId ->
                val oldDraftId = cascadeId
                if (capturedDraftPermMode != null) {
                    // Fail-closed: apply pre-selected per-conversation permission in Desktop before sending the first prompt.
                    val permRes = apiClient.updateCascadePermissionPreset(newCascadeId, capturedDraftPermMode)
                    if (permRes.isFailure) {
                        val err = permRes.exceptionOrNull()
                        if (_uiState.value.cascadeId == oldDraftId) {
                            setMessageDeliveryStatus(null, deliveryKeysFor(optimisticUserMsg))
                            if (pendingOptimisticMessageId == optId) {
                                pendingOptimisticMessageId = null
                            }
                            clearPostSendStopGuard()
                            awaitingStartedAtMs = 0L
                            lastLocalSendAtMs = 0L
                            hasObservedServerRunningForAwaiting = false
                            stopRunningFallbackPolling()
                            if (text.isNotBlank()) {
                                _inputText.value = text
                            }
                            _uiState.value = _uiState.value.copy(
                                messages = _uiState.value.messages.filterNot { it.id == optId },
                                errorMessage = "单对话审核模式切换失败: %s".loc(err?.message.orEmpty()),
                                isRunning = false,
                                isAwaitingResponse = false
                            )
                        }
                        return@onSuccess
                    }
                    permRes.getOrNull()?.let { updatedPerm ->
                        if (_uiState.value.cascadeId == oldDraftId) {
                            _uiState.value = _uiState.value.copy(
                                permissionState = updatedPerm,
                                localDraftPermissionMode = null
                            )
                        }
                    }
                }

                val isStillOnDraft = (_uiState.value.cascadeId == oldDraftId)
                val effectiveDraftScopeKey = draftScopeKey ?: draftSyncManager?.scopeKeyFor(oldDraftId)
                if (isStillOnDraft) {
                    materializedProject = currentDraftProject ?: project
                    currentDraftProject = null
                }
                prefs?.let { p ->
                    p.deleteLocalDraftSession(oldDraftId)
                    p.clearDraftText(oldDraftId)
                    p.clearDraftImages(oldDraftId)
                    p.clearDraftFiles(oldDraftId)
                    p.clearDraftText(newCascadeId)
                    p.clearDraftImages(newCascadeId)
                    p.clearDraftFiles(newCascadeId)
                    p.setLastViewTime(newCascadeId, System.currentTimeMillis())
                }
                ChatScrollBookmarkStore.clear(newCascadeId)

                val title = if (isPure) (if (project.isCloud) "云端对话".loc else "新对话".loc) else project.name
                val wsName = if (isPure) "Chat" else project.name
                if (isStillOnDraft) {
                    _uiState.value = _uiState.value.copy(
                        cascadeId = newCascadeId,
                        title = title,
                        workspaceName = wsName,
                        isNewConversation = false
                    )
                    draftSyncManager?.setActiveComposer(newCascadeId)
                    refreshActiveDraftConflict()
                }

                val nowIso = java.time.Instant.now()
                    .truncatedTo(java.time.temporal.ChronoUnit.SECONDS)
                    .toString()

                val newConv = ConversationItem(
                    id = newCascadeId,
                    title = title,
                    status = ConversationStatus.RUNNING,
                    stepCount = 1,
                    workspaceName = wsName,
                    lastModifiedTime = nowIso,
                    isSubagent = false,
                    isUnread = false,
                    isCloud = project.isCloud
                )
                onConversationUpdated?.invoke(newConv)

                liveActivityManager?.startOrUpdateActivity(
                    title = title,
                    cascadeId = newCascadeId,
                    status = "RUNNING",
                    stepCount = 1,
                    latestAction = "开始执行任务...".loc,
                    isOptimisticStart = true,
                    baselineStepCount = 0
                )

                PendingOptimisticSendStore.record(
                    cascadeId = newCascadeId,
                    message = optimisticUserMsg,
                    preSendMaxStepIndex = preSendMaxStepIndex,
                    knownServerMessageIds = knownServerMessageIds
                )
                if (isStillOnDraft && _uiState.value.cascadeId == newCascadeId) {
                    wsClient.connect(newCascadeId)
                    ensureWebSocketObserving()
                    ensureRunningFallbackPolling()
                }

                if (needsSeparateSend) {
                    val resolvedImages = resolveImagePayloadsForSend(attachments)
                    val cloudDraft = if (cleanSlashes.isEmpty()) {
                        draftSyncManager?.resolveCloudDraftSend(
                            scopeKey = effectiveDraftScopeKey,
                            text = text,
                            mediaAttachmentIds = resolvedImages.mediaAttachmentIds,
                            attachmentIds = attachmentIds,
                            hasInlineImages = resolvedImages.inlineImages.isNotEmpty(),
                            allFilesUploaded = files.all { !it.attachmentId.isNullOrBlank() }
                        )
                    } else {
                        null
                    }
                    val sendResult = sendMessageWithStaleMediaFallback(
                        localDraftId = cascadeId,
                        cascadeId = newCascadeId,
                        text = text,
                        model = model,
                        attachments = attachments,
                        resolvedImages = resolvedImages,
                        clientMessageId = optId,
                        attachmentIds = attachmentIds,
                        slashCommands = cleanSlashes,
                        contextItems = ctxItems,
                        draftScopeKey = effectiveDraftScopeKey,
                        cloudDraft = cloudDraft
                    )
                    draftSyncManager?.onLocalDraftSent(
                        scopeKey = effectiveDraftScopeKey,
                        newCascadeId = newCascadeId,
                        sendRemoteTombstone = false
                    )
                    sendResult.onSuccess {
                        PendingOptimisticSendStore.markDispatched(newCascadeId, optId)
                        if (_uiState.value.cascadeId == newCascadeId && pendingOptimisticMessageId == optId) {
                            setMessageDeliveryStatus(MessageDeliveryStatus.DELIVERED, deliveryKeysFor(optimisticUserMsg))
                        }
                    }.onFailure { err ->
                        val errMsg = err.message.orEmpty()
                        val isTimeoutOrDispatched = ErrorDiagnostics.isTimeoutOrDispatchedError(err)
                        val stillActive = (_uiState.value.cascadeId == newCascadeId)
                        if (isTimeoutOrDispatched) {
                            PendingOptimisticSendStore.markConfirming(newCascadeId, optId)
                            if (stillActive) {
                                setMessageDeliveryStatus(MessageDeliveryStatus.CONFIRMING, deliveryKeysFor(optimisticUserMsg))
                                clearPostSendStopGuard()
                                awaitingStartedAtMs = 0L
                                _uiState.value = _uiState.value.copy(isRunning = false, isAwaitingResponse = false, errorMessage = null)
                                viewModelScope.launch {
                                    delay(2000L)
                                    if (_uiState.value.cascadeId == newCascadeId) refresh()
                                }
                            }
                        } else {
                            PendingOptimisticSendStore.clear(newCascadeId, optId)
                            liveActivityManager?.endActivity(cascadeId = newCascadeId, finalStatus = "FAILED", title = title)
                            if (stillActive) {
                                setMessageDeliveryStatus(null, deliveryKeysFor(optimisticUserMsg))
                                clearPostSendStopGuard()
                                awaitingStartedAtMs = 0L
                                lastLocalSendAtMs = 0L
                                hasObservedServerRunningForAwaiting = false
                                stopRunningFallbackPolling()
                                _uiState.value = _uiState.value.copy(
                                    errorMessage = "发送失败: %s".loc(errMsg),
                                    isRunning = false,
                                    isAwaitingResponse = false
                                )
                                notifyConversationUpdated()
                                saveSessionToCache()
                            }
                        }
                    }
                } else {
                    // Plain-text createCascade bypassed SendUserCascadeMessage; mark source draft scope sent authoritatively.
                    draftSyncManager?.onLocalDraftSent(
                        scopeKey = effectiveDraftScopeKey,
                        newCascadeId = newCascadeId,
                        sendRemoteTombstone = true
                    )
                    PendingOptimisticSendStore.markDispatched(newCascadeId, optId)
                    if (_uiState.value.cascadeId == newCascadeId && pendingOptimisticMessageId == optId) {
                        setMessageDeliveryStatus(MessageDeliveryStatus.DELIVERED, deliveryKeysFor(optimisticUserMsg))
                    }
                }

                delay(250)
                apiClient.fetchMessages(newCascadeId, limit = 15).onSuccess { payload ->
                    if (_uiState.value.cascadeId == newCascadeId) {
                        val incoming = payload.messages ?: emptyList()
                        val msgs = if (incoming.isNotEmpty()) {
                            mergeIncomingMessages(incoming)
                        } else {
                            _uiState.value.messages
                        }
                        val lastMsg = msgs.lastOrNull()
                        val isError = lastMsg?.status.equals("error", ignoreCase = true) ||
                            payload.hasError ||
                            com.antigravity.mobile.data.service.LiveActivityStatusHelper.isStatusError(payload.status)
                        val statusRunning = isStatusRunning(payload.status)
                        val awaiting = resolveAwaitingForPayload(msgs, statusRunning, isError)
                        val isRunning = statusRunning || awaiting
                        val resolvedTitle = payload.title?.takeIf { it.isNotBlank() } ?: _uiState.value.title
                        _uiState.value = _uiState.value.copy(
                            title = resolvedTitle,
                            workspaceName = payload.workspaceUri?.trimEnd('/')?.substringAfterLast('/')?.takeIf { it.isNotBlank() } ?: _uiState.value.workspaceName,
                            messages = msgs,
                            runningTasks = filterRunningTasks(payload.runningTasks),
                            subagents = payload.subagents.orEmpty(),
                            hasRunningSubagents = payload.hasRunningSubagents || payload.subagents.orEmpty().any { it.isRunning },
                            swarmBrief = payload.swarm ?: _uiState.value.swarmBrief,
                            activeGuestShare = if (com.antigravity.mobile.data.service.DemoGateway.isEnabled) _uiState.value.activeGuestShare else payload.guestShare?.takeIf { !it.isRevoked },
                            parentConversationId = payload.parentConversationId?.takeIf { it.isNotBlank() },
                            subagentRole = payload.subagentRole,
                            subagentModel = payload.subagentModel?.takeIf { it.isNotBlank() }
                                ?: if (payload.parentConversationId.isNullOrBlank()) null else _uiState.value.subagentModel,
                            queuedMessages = syncQueuedMessages(payload.queuedMessages, msgs),
                            isRunning = isRunning,
                            isAwaitingResponse = awaiting,
                            canProceed = payload.canProceed,
                            proceedArtifactUri = payload.proceedArtifactUri,
                            pendingInteraction = payload.pendingInteraction,
                            errorMessage = if (payload.hasError) payload.errorMessage else null,
                            trajectoryErrorSourceMessage = if (payload.hasError) payload.errorMessage?.takeIf { it.isNotBlank() } else null,
                            trajectoryErrorKind = if (payload.hasError) msgs.lastOrNull { it.isError }?.errorKind else null,
                            isLatestMessageError = isError,
                            hasMore = payload.hasMore,
                            nextOffset = payload.nextOffset,
                            stepCount = payload.totalSteps,
                            totalTools = payload.totalTools,
                            duration = payload.duration ?: _uiState.value.duration,
                            contextMeter = payload.contextMeter ?: _uiState.value.contextMeter
                        )
                        if (!isRunning && liveActivityManager?.hasNotification(newCascadeId) == true) {
                            val finalStatus = com.antigravity.mobile.data.service.LiveActivityStatusHelper.resolveFinalStatus(
                                isError = isError,
                                canProceed = payload.canProceed
                            )
                            liveActivityManager?.endActivity(cascadeId = newCascadeId, finalStatus = finalStatus, title = resolvedTitle)
                            stopRunningFallbackPolling()
                        }
                        notifyConversationUpdated()
                        saveSessionToCache()
                    }
                }
            }.onFailure { err ->
                liveActivityManager?.endActivity(cascadeId = cascadeId, finalStatus = "FAILED")
                if (_uiState.value.cascadeId == cascadeId) {
                    setMessageDeliveryStatus(null, deliveryKeysFor(optimisticUserMsg))
                    if (pendingOptimisticMessageId == optId) {
                        pendingOptimisticMessageId = null
                    }
                    clearPostSendStopGuard()
                    awaitingStartedAtMs = 0L
                    lastLocalSendAtMs = 0L
                    hasObservedServerRunningForAwaiting = false
                    stopRunningFallbackPolling()
                    _uiState.value = _uiState.value.copy(
                        errorMessage = "创建会话失败: %s".loc(err.message.orEmpty()),
                        isRunning = false,
                        isAwaitingResponse = false
                    )
                    notifyConversationUpdated()
                }
            }
        }
        return
    }

    val capturedTitle = _uiState.value.title
    liveActivityManager?.startOrUpdateActivity(
        title = capturedTitle,
        cascadeId = cascadeId,
        status = "RUNNING",
        stepCount = maxOf(1, _uiState.value.messages.count { !it.isUser } + 1),
        latestAction = "开始执行任务...".loc,
        isOptimisticStart = true,
        baselineStepCount = baselineStepCount
    )
    ensureRunningFallbackPolling()

    val deliveryStrategy = if (effectiveOverride == SendDeliveryOverride.IMMEDIATE || (isImmediateStrategy && isBusyOrQueued)) 1 else null

    viewModelScope.launch {
        val resolvedImages = resolveImagePayloadsForSend(attachments)
        val cloudDraft = if (cleanSlashes.isEmpty()) {
            draftSyncManager?.resolveCloudDraftSend(
                scopeKey = draftScopeKey,
                text = text,
                mediaAttachmentIds = resolvedImages.mediaAttachmentIds,
                attachmentIds = attachmentIds,
                hasInlineImages = resolvedImages.inlineImages.isNotEmpty(),
                allFilesUploaded = files.all { !it.attachmentId.isNullOrBlank() }
            )
        } else {
            null
        }
        val result = sendMessageWithStaleMediaFallback(
            localDraftId = cascadeId,
            cascadeId = cascadeId,
            text = text,
            model = model,
            attachments = attachments,
            resolvedImages = resolvedImages,
            deliveryStrategy = deliveryStrategy,
            clientMessageId = optId,
            supersedesClientMessageId = supersedesClientMessageId,
            supersedesMessageId = supersedesMessageId,
            attachmentIds = attachmentIds,
            slashCommands = cleanSlashes,
            contextItems = ctxItems,
            draftScopeKey = draftScopeKey,
            cloudDraft = cloudDraft
        )
        result.onSuccess {
            PendingOptimisticSendStore.markDispatched(cascadeId, optId)
            if (_uiState.value.cascadeId == cascadeId && pendingOptimisticMessageId == optId) {
                setMessageDeliveryStatus(MessageDeliveryStatus.DELIVERED, deliveryKeysFor(optimisticUserMsg))
            }
        }.onFailure { err ->
            val errMsg = err.message.orEmpty()
            val isTimeoutOrDispatched = ErrorDiagnostics.isTimeoutOrDispatchedError(err)
            val stillActive = (_uiState.value.cascadeId == cascadeId)
            if (isTimeoutOrDispatched) {
                PendingOptimisticSendStore.markConfirming(cascadeId, optId)
                if (stillActive) {
                    clearPostSendStopGuard()
                    setMessageDeliveryStatus(MessageDeliveryStatus.CONFIRMING, deliveryKeysFor(optimisticUserMsg))
                    awaitingStartedAtMs = 0L
                    _uiState.value = _uiState.value.copy(
                        errorMessage = null,
                        isRunning = false,
                        isAwaitingResponse = false
                    )
                    viewModelScope.launch {
                        for (delayMs in longArrayOf(2000L, 6000L, 14000L)) {
                            delay(delayMs)
                            if (_uiState.value.cascadeId != cascadeId || pendingOptimisticMessageId != optId) {
                                break
                            }
                            refresh()
                        }
                    }
                }
            } else {
                PendingOptimisticSendStore.clear(cascadeId, optId)
                liveActivityManager?.endActivity(cascadeId = cascadeId, finalStatus = "FAILED", title = capturedTitle)
                if (stillActive) {
                    clearPostSendStopGuard()
                    setMessageDeliveryStatus(null, deliveryKeysFor(optimisticUserMsg))
                    awaitingStartedAtMs = 0L
                    lastLocalSendAtMs = 0L
                    hasObservedServerRunningForAwaiting = false
                    stopRunningFallbackPolling()
                    _uiState.value = _uiState.value.copy(
                        errorMessage = "发送失败: %s".loc(errMsg),
                        isRunning = false,
                        isAwaitingResponse = false
                    )
                    notifyConversationUpdated()
                    saveSessionToCache()
                }
            }
        }
    }
}

internal fun ChatViewModel.cancelExecution() {
    if (_uiState.value.isPostSendStopGuarded) return
    val cascadeId = _uiState.value.cascadeId
    // 只停止阻塞回合的任务；常驻守护任务（IsDaemon=true）保持运行并留在浮层中供手动停止。
    val hasDaemon = _uiState.value.runningTasks.any { it.isDaemon }
    val tasksToStop = _uiState.value.runningTasks.blockingTasks
    tasksToStop.forEach { task ->
        stoppedTaskKeys.add("${task.id}:${task.stepIndex}")
        if (task.id.isNotBlank()) stoppedTaskKeys.add(task.id)
    }
    awaitingStartedAtMs = 0L
    hasObservedServerRunningForAwaiting = false
    stopRunningFallbackPolling()
    _uiState.value = _uiState.value.copy(
        isRunning = false,
        isAwaitingResponse = false,
        runningTasks = _uiState.value.runningTasks.filter { !it.blocksTurn }
    )
    pendingOptimisticMessageId?.let { optId ->
        val optMsg = _uiState.value.messages.firstOrNull { it.id == optId }
            ?: PendingOptimisticSendStore.activeRecord(cascadeId)?.message
        val currentStatus = optMsg?.let { _uiState.value.deliveryStatusFor(it) }
            ?: _uiState.value.messageDeliveryStates[optId]
        if (currentStatus == MessageDeliveryStatus.SENDING) {
            PendingOptimisticSendStore.markConfirming(cascadeId, optId)
            val keys = optMsg?.let { deliveryKeysFor(it) } ?: listOf(optId)
            setMessageDeliveryStatus(MessageDeliveryStatus.CONFIRMING, keys)
        }
    }
    liveActivityManager?.endActivity(cascadeId = cascadeId, finalStatus = "CANCELLED", title = _uiState.value.title)
    com.antigravity.mobile.data.service.AppReviewManager.recordFriction()
    notifyConversationUpdated()
    saveSessionToCache()
    viewModelScope.launch {
        apiClient.cancelInvocation(cascadeId, killBackgroundTasks = !hasDaemon)
        tasksToStop.forEach { task ->
            apiClient.stopTask(cascadeId, task.id, task.stepIndex)
        }
    }
}

/** 关停一个子代理：先乐观标成「已结束」，失败则恢复并提示；成功后以网关随后推送的状态为准。 */
internal fun ChatViewModel.stopSubagent(conversationId: String) {
    val targetCid = _uiState.value.cascadeId
    val previous = _uiState.value.subagents
    val previousHasRunningSubagents = _uiState.value.hasRunningSubagents
    val updatedSubagents = previous.map { if (it.conversationId == conversationId) it.copy(status = "done") else it }
    _uiState.value = _uiState.value.copy(
        subagents = updatedSubagents,
        hasRunningSubagents = updatedSubagents.any { it.isRunning }
    )
    notifyConversationUpdated()
    viewModelScope.launch {
        val result = apiClient.stopSubagent(conversationId)
        if (result.isFailure) {
            Log.e("ChatViewModel", "stopSubagent failed for $conversationId: ${result.exceptionOrNull()?.message}")
            if (_uiState.value.cascadeId == targetCid) {
                _uiState.value = _uiState.value.copy(
                    subagents = previous,
                    hasRunningSubagents = previousHasRunningSubagents || previous.any { it.isRunning },
                    attachmentNotice = "关停子代理失败，请稍后重试".loc
                )
                notifyConversationUpdated()
            }
        }
    }
}

internal fun ChatViewModel.stopTask(task: RunningTaskItem) {
    val cascadeId = _uiState.value.cascadeId
    val taskKey = "${task.id}:${task.stepIndex}"
    stoppedTaskKeys.add(taskKey)
    if (task.id.isNotBlank()) {
        stoppedTaskKeys.add(task.id)
    }
    // 乐观从 UI 移除该任务，带来即时反馈（对齐 iOS 与 Web）
    _uiState.value = _uiState.value.copy(
        runningTasks = _uiState.value.runningTasks.filterNot {
            (it.id == task.id && it.stepIndex == task.stepIndex) ||
            (task.id.isNotBlank() && it.id == task.id)
        }
    )
    notifyConversationUpdated()
    viewModelScope.launch {
        val result = apiClient.stopTask(cascadeId, task.id, task.stepIndex)
        if (result.isFailure) {
            Log.e("ChatViewModel", "stopTask failed for task ${task.id} (step ${task.stepIndex}): ${result.exceptionOrNull()?.message}")
        }
    }
}

internal fun ChatViewModel.ensureCascadeForVoiceCall(onReady: (String, String?, String?) -> Unit) {
    val currentCid = _uiState.value.cascadeId
    val baseUrl = prefs?.getEffectiveGatewayUrl(false, null) ?: prefs?.gatewayBaseUrl
    val token = prefs?.deviceToken

    if (currentCid.isNotBlank() && !currentCid.startsWith("local_draft_") && !currentCid.startsWith("draft_")) {
        onReady(currentCid, baseUrl, token)
        return
    }

    val draftSession = prefs?.getLocalDraftSession(currentCid)
    val project = currentDraftProject ?: draftSession?.project ?: ProjectItem.PURE_CHAT
    val isPure = project.isPureChat
    val pid = if (isPure) "outside-of-project" else (project.rawId ?: (if (project.id != project.uri) project.id else null))
    val wsUri = if (isPure) "" else project.uri

    viewModelScope.launch {
        val createRes = apiClient.createCascade(
            workspaceUri = wsUri,
            prompt = "",
            model = _uiState.value.activeModel,
            projectId = pid,
            cloud = project.isCloud,
            backend = project.backend
        )
        createRes.onSuccess { newCascadeId ->
            if (_uiState.value.cascadeId != currentCid) return@onSuccess
            bindVoiceCascadeId(newCascadeId, project)
            onReady(newCascadeId, baseUrl, token)
        }.onFailure { err ->
            if (_uiState.value.cascadeId != currentCid) return@onFailure
            _uiState.value = _uiState.value.copy(
                errorMessage = "无法启动实时语音会话：%s".loc(err.message ?: "网络异常".loc)
            )
        }
    }
}

internal fun ChatViewModel.bindVoiceCascadeId(newCascadeId: String, projectOverride: ProjectItem? = null) {
    if (newCascadeId.isBlank() || _uiState.value.cascadeId == newCascadeId) return
    val oldDraftId = _uiState.value.cascadeId
    val oldDraftScopeKey = draftSyncManager?.scopeKeyFor(oldDraftId)
    val draftSession = prefs?.getLocalDraftSession(oldDraftId)
    val project = projectOverride ?: currentDraftProject ?: draftSession?.project ?: ProjectItem.PURE_CHAT
    val isPure = project.isPureChat
    currentDraftProject = null
    prefs?.let { p ->
        p.deleteLocalDraftSession(oldDraftId)
        p.clearDraftText(oldDraftId)
        p.clearDraftImages(oldDraftId)
        p.clearDraftFiles(oldDraftId)
        p.setLastViewTime(newCascadeId, System.currentTimeMillis())
    }
    draftSyncManager?.onLocalDraftSent(oldDraftScopeKey, newCascadeId = newCascadeId, sendRemoteTombstone = oldDraftId.startsWith("local_draft_"))
    ChatScrollBookmarkStore.clear(newCascadeId)
    val title = if (isPure) (if (project.isCloud) "云端对话".loc else "新对话".loc) else project.name
    val wsName = if (isPure) "Chat" else project.name
    _uiState.value = _uiState.value.copy(
        cascadeId = newCascadeId,
        title = title,
        workspaceName = wsName,
        isNewConversation = false
    )
    draftSyncManager?.setActiveComposer(newCascadeId)
    refreshActiveDraftConflict()
    wsClient.connect(newCascadeId)
    ensureWebSocketObserving()
}

internal fun ChatViewModel.refreshAfterVoiceCall() {
    val cid = _uiState.value.cascadeId
    if (cid.isBlank() || cid.startsWith("local_draft_") || cid.startsWith("draft_")) return
    wsClient.connect(cid)
    ensureWebSocketObserving()
    refreshMessages()
    viewModelScope.launch {
        kotlinx.coroutines.delay(1800L)
        if (_uiState.value.cascadeId == cid) {
            refreshMessages()
        }
        kotlinx.coroutines.delay(3000L)
        if (_uiState.value.cascadeId == cid &&
            (_uiState.value.messages.any { it.voiceChat?.summaryPending == true } || _uiState.value.messages.isEmpty())
        ) {
            refreshMessages()
        }
    }
}
