package com.antigravity.mobile.ui.viewmodel

import com.antigravity.mobile.ui.util.loc
import android.content.Context
import android.net.Uri
import android.provider.OpenableColumns
import android.webkit.MimeTypeMap
import androidx.lifecycle.viewModelScope
import com.antigravity.mobile.data.model.AttachmentFile
import com.antigravity.mobile.data.model.PendingOversizedVideo
import com.antigravity.mobile.data.model.UploadState
import com.antigravity.mobile.data.service.AttachmentRules
import com.antigravity.mobile.data.service.VideoCompressor
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.io.File
import java.util.UUID
import kotlin.coroutines.coroutineContext

/**
 * Non-image attachments (documents, archives, audio/video, source files).
 *
 * Picking a file copies it into app-private storage, then uploads it to the gateway right away
 * so that "send" only has to reference the returned attachment id. Oversized videos are held for
 * user confirmation and hardware-compressed to fit the active transport ceiling (64 MB on relay,
 * 200 MB on direct connection). State is persisted per draft so it survives leaving the screen.
 */

private fun queryNameAndSize(context: Context, uri: Uri, mimeType: String?): Pair<String, Long> {
    var name: String? = null
    var size = -1L
    try {
        context.contentResolver.query(
            uri, arrayOf(OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE), null, null, null
        )?.use { c ->
            if (c.moveToFirst()) {
                val ni = c.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                val si = c.getColumnIndex(OpenableColumns.SIZE)
                if (ni >= 0 && !c.isNull(ni)) name = c.getString(ni)
                if (si >= 0 && !c.isNull(si)) size = c.getLong(si)
            }
        }
    } catch (_: Exception) {}
    var resolved = name?.takeIf { it.isNotBlank() } ?: uri.lastPathSegment?.substringAfterLast('/') ?: "file"
    if (!resolved.contains('.') && !mimeType.isNullOrBlank()) {
        val inferredExt = MimeTypeMap.getSingleton().getExtensionFromMimeType(mimeType.lowercase())
            ?: if (mimeType.lowercase().startsWith("video/")) "mp4" else null
        if (!inferredExt.isNullOrBlank()) {
            resolved = "$resolved.$inferredExt"
        }
    }
    return resolved to size
}

private val SAFE_LOCAL_NAME_REGEX = Regex("""[\\/:*?"<>|\u0000-\u001f]""")
private const val MAX_VIDEO_COPY_BYTES = 1024L * 1024L * 1024L // 1 GiB safety ceiling before video compression

private fun safeLocalName(name: String): String =
    name.replace(SAFE_LOCAL_NAME_REGEX, "_").trim(' ', '.').take(100).ifEmpty { "file" }

private suspend fun copyStreamBounded(
    input: java.io.InputStream,
    output: java.io.OutputStream,
    maxBytes: Long
): Long {
    val buffer = ByteArray(64 * 1024)
    var total = 0L
    while (true) {
        coroutineContext.ensureActive()
        val read = input.read(buffer)
        if (read < 0) break
        if (read == 0) continue
        total += read
        if (total > maxBytes) {
            return total
        }
        output.write(buffer, 0, read)
    }
    return total
}

/** Adds picked/shared URIs; raster images are routed to the image path, CAD/vector/videos/files to uploads. */
internal fun ChatViewModel.addAttachmentsFromUris(context: Context, uris: List<Uri>) {
    val (imageUris, fileUris) = uris.partition { uri ->
        val mime = runCatching { context.contentResolver.getType(uri) }.getOrNull()
        AttachmentRules.isRasterImage(mime, uri.lastPathSegment)
    }
    if (imageUris.isNotEmpty()) addImagesFromUris(context, imageUris)
    if (fileUris.isNotEmpty()) addFilesFromUris(context, fileUris)
}

internal fun ChatViewModel.addFilesFromUris(context: Context, uris: List<Uri>) {
    val cid = _uiState.value.cascadeId
    if (cid.isBlank() || uris.isEmpty()) return
    val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    val appContext = context.applicationContext
    viewModelScope.launch(Dispatchers.IO) {
        val dir = prefs?.draftFilesDir(cid) ?: File(appContext.cacheDir, "draft_files").apply { mkdirs() }
        val isRelay = apiClient.isRelayUploadActive()
        val accepted = mutableListOf<AttachmentFile>()
        val rejected = mutableListOf<String>()
        val oversizedVideos = mutableListOf<PendingOversizedVideo>()

        for (uri in uris) {
            val mimeType = runCatching { appContext.contentResolver.getType(uri) }.getOrNull()
            val (name, declaredSize) = queryNameAndSize(appContext, uri, mimeType)
            val existing = currentDraftFiles(cid) + accepted
            val pendingSlotCount = existing.size + oversizedVideos.size

            if (pendingSlotCount >= AttachmentRules.MAX_FILES_PER_MESSAGE) {
                rejected.add("一条消息最多附带 %d 个文件".loc(AttachmentRules.MAX_FILES_PER_MESSAGE))
                continue
            }

            // Cheap pre-check on the declared size/type before copying potentially huge videos.
            when (val preCheck = AttachmentRules.checkFile(
                name = name,
                size = if (declaredSize >= 0) declaredSize else 1L,
                existing = existing,
                isRelay = isRelay,
                mimeType = mimeType
            )) {
                is AttachmentRules.ValidationOutcome.Rejected -> {
                    rejected.add(preCheck.reason)
                    continue
                }
                is AttachmentRules.ValidationOutcome.OversizedVideo -> {
                    oversizedVideos.add(
                        PendingOversizedVideo(
                            sourceUri = uri,
                            name = name,
                            sizeBytes = declaredSize,
                            maxBytes = preCheck.maxBytes,
                            isRelay = preCheck.isRelay
                        )
                    )
                    continue
                }
                AttachmentRules.ValidationOutcome.Allowed -> {}
            }

            val target = com.antigravity.mobile.data.service.CacheManager.resolveContainedChild(
                dir,
                "${UUID.randomUUID()}-${safeLocalName(name)}"
            )
            if (target == null) {
                rejected.add("无法读取文件：%s".loc(name))
                continue
            }
            val isVideoCandidate = AttachmentRules.isVideoName(name) || AttachmentRules.isVideoMime(mimeType)
            val videoCopyCap = maxOf(MAX_VIDEO_COPY_BYTES, AttachmentRules.configuredMaxUploadBytes() + 1L)
            val copyCapBytes = if (isVideoCandidate) {
                videoCopyCap
            } else {
                AttachmentRules.maxFileBytesFor(name, isRelay) + 1L
            }
            val copied = try {
                appContext.contentResolver.openInputStream(uri)?.use { input ->
                    target.outputStream().use { out -> copyStreamBounded(input, out, copyCapBytes) }
                } ?: -1L
            } catch (ce: CancellationException) {
                target.delete()
                throw ce
            } catch (_: Exception) {
                -1L
            }
            if (copied < 0 || (isVideoCandidate && copied > videoCopyCap)) {
                target.delete()
                rejected.add("无法读取文件：%s".loc(name))
                continue
            }

            // Re-validate with the real size (the provider's declared size may be missing).
            when (val realCheck = AttachmentRules.checkFile(
                name = name,
                size = copied,
                existing = existing,
                isRelay = isRelay,
                mimeType = mimeType
            )) {
                is AttachmentRules.ValidationOutcome.Rejected -> {
                    target.delete()
                    rejected.add(realCheck.reason)
                    continue
                }
                is AttachmentRules.ValidationOutcome.OversizedVideo -> {
                    oversizedVideos.add(
                        PendingOversizedVideo(
                            sourceUri = Uri.fromFile(target),
                            localPath = target.absolutePath,
                            name = name,
                            sizeBytes = copied,
                            maxBytes = realCheck.maxBytes,
                            isRelay = realCheck.isRelay
                        )
                    )
                    continue
                }
                AttachmentRules.ValidationOutcome.Allowed -> {}
            }
            accepted.add(AttachmentFile(name = name, size = copied, localPath = target.absolutePath))
        }

        if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) {
            accepted.forEach { f -> runCatching { File(f.localPath).delete() } }
            oversizedVideos.forEach { v -> v.localPath?.let { p -> runCatching { File(p).delete() } } }
            return@launch
        }
        if (accepted.isNotEmpty()) {
            // Hydrate any previously persisted draft files before appending so shared deliveries
            // occurring before `initSession` never overwrite existing draft attachments.
            val persisted = prefs?.loadDraftFiles(cid).orEmpty()
            updateDraftFiles(cid, persist = true) { current ->
                val existingIds = current.map { it.id }.toSet()
                val hydrated = persisted.filterNot { it.id in existingIds }
                hydrated + current + accepted
            }
            touchLocalDraftSessionForFiles(cid)
            draftSyncManager?.onLocalFilesPendingUpload(cid)
            accepted.forEach { startUpload(cid, it.id) }
        }
        if (oversizedVideos.isNotEmpty()) {
            if (_uiState.value.cascadeId == cid) {
                _uiState.update { state ->
                    if (state.cascadeId == cid) state.copy(pendingOversizedVideos = state.pendingOversizedVideos + oversizedVideos) else state
                }
            } else {
                oversizedVideos.forEach { v -> v.localPath?.let { p -> runCatching { File(p).delete() } } }
            }
        }
        if (rejected.isNotEmpty() && _uiState.value.cascadeId == cid) {
            val notice = rejected.distinct().joinToString("\n")
            _uiState.update { state ->
                if (state.cascadeId == cid) state.copy(attachmentNotice = notice) else state
            }
        }
    }
}

internal fun ChatViewModel.dismissOversizedVideos() {
    val pending = _uiState.value.pendingOversizedVideos
    _uiState.update { it.copy(pendingOversizedVideos = emptyList()) }
    pending.forEach { item ->
        if (item.existingFileId == null && !item.localPath.isNullOrBlank()) {
            runCatching { File(item.localPath).delete() }
        }
    }
}

internal fun ChatViewModel.confirmCompressOversizedVideos(context: Context) {
    val cid = _uiState.value.cascadeId
    val pending = _uiState.value.pendingOversizedVideos
    if (cid.isBlank() || pending.isEmpty()) {
        _uiState.update { it.copy(pendingOversizedVideos = emptyList()) }
        return
    }
    _uiState.update { it.copy(pendingOversizedVideos = emptyList()) }

    val appContext = context.applicationContext
    val dir = prefs?.draftFilesDir(cid) ?: File(appContext.cacheDir, "draft_files").apply { mkdirs() }
    val rejected = mutableListOf<String>()

    for (item in pending) {
        val currentList = currentDraftFiles(cid)
        val existingId = item.existingFileId
        if (existingId == null && currentList.size >= AttachmentRules.MAX_FILES_PER_MESSAGE) {
            if (!item.localPath.isNullOrBlank()) {
                runCatching { File(item.localPath).delete() }
            }
            rejected.add("一条消息最多附带 %d 个文件".loc(AttachmentRules.MAX_FILES_PER_MESSAGE))
            continue
        }

        val srcUri = item.sourceUri
            ?: item.localPath?.let { Uri.fromFile(File(it)) }
        if (srcUri == null) {
            rejected.add("无法读取文件：%s".loc(item.name))
            continue
        }

        val compressedName = VideoCompressor.compressedDisplayName(item.name)
        val outFile = File(dir, "${UUID.randomUUID()}-${safeLocalName(compressedName)}")
        val targetFileId = existingId ?: UUID.randomUUID().toString()
        val oldLocalPath = if (existingId != null) {
            currentList.firstOrNull { it.id == existingId }?.localPath
        } else {
            item.localPath
        }

        if (existingId != null) {
            updateDraftFiles(cid, persist = true) { list ->
                list.mapById(existingId) { f ->
                    f.copy(
                        name = compressedName,
                        state = UploadState.COMPRESSING,
                        progress = 0f,
                        error = null
                    )
                }
            }
        } else {
            val placeholder = AttachmentFile(
                id = targetFileId,
                name = compressedName,
                size = item.sizeBytes,
                localPath = outFile.absolutePath,
                state = UploadState.COMPRESSING,
                progress = 0f
            )
            updateDraftFiles(cid, persist = true) { it + placeholder }
        }
        touchLocalDraftSessionForFiles(cid)
        draftSyncManager?.onLocalFilesPendingUpload(cid)

        val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
        fileUploadJobs[targetFileId]?.cancel()
        fileUploadJobs[targetFileId] = viewModelScope.launch(Dispatchers.IO) {
            val selfJob = coroutineContext[Job]
            var lastPct = -1
            var shouldStartUpload = false
            try {
                val compressed = VideoCompressor.compressToFit(
                    context = appContext,
                    sourceUri = srcUri,
                    outputFile = outFile,
                    maxAllowedBytes = item.maxBytes
                ) { p ->
                    if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@compressToFit
                    val pct = (p * 100f).toInt()
                    if (pct != lastPct) {
                        lastPct = pct
                        updateDraftFiles(cid, persist = false) { list ->
                            list.mapById(targetFileId) { f ->
                                if (f.state == UploadState.COMPRESSING) f.copy(progress = p) else f
                            }
                        }
                    }
                }
                coroutineContext.ensureActive()
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) {
                    runCatching { compressed.delete() }
                    return@launch
                }
                if (!oldLocalPath.isNullOrBlank() && oldLocalPath != compressed.absolutePath) {
                    runCatching { File(oldLocalPath).delete() }
                }
                updateDraftFiles(cid, persist = true) { list ->
                    list.mapById(targetFileId) { f ->
                        f.copy(
                            name = compressedName,
                            size = compressed.length(),
                            localPath = compressed.absolutePath,
                            state = UploadState.PENDING,
                            progress = 0f,
                            error = null
                        )
                    }
                }
                shouldStartUpload = true
            } catch (ce: CancellationException) {
                runCatching { outFile.delete() }
                throw ce
            } catch (t: Throwable) {
                runCatching { outFile.delete() }
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
                if (existingId == null) {
                    if (!oldLocalPath.isNullOrBlank()) {
                        runCatching { File(oldLocalPath).delete() }
                    }
                    updateDraftFiles(cid, persist = true) { list -> list.filterNot { it.id == targetFileId } }
                } else {
                    updateDraftFiles(cid, persist = true) { list ->
                        list.mapById(targetFileId) { f ->
                            f.copy(state = UploadState.FAILED, progress = 0f, error = t.message ?: "视频压缩失败".loc)
                        }
                    }
                }
                val errMsg = t.message ?: "视频压缩失败：%s".loc(item.name)
                _uiState.update { state ->
                    if (state.cascadeId == cid) state.copy(attachmentNotice = errMsg) else state
                }
            } finally {
                if (selfJob != null) {
                    fileUploadJobs.remove(targetFileId, selfJob)
                }
            }
            if (shouldStartUpload && com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch) {
                startUpload(cid, targetFileId)
            }
        }
    }

    if (rejected.isNotEmpty()) {
        _uiState.update { it.copy(attachmentNotice = rejected.distinct().joinToString("\n")) }
    }
}

internal fun ChatViewModel.currentDraftFiles(cid: String): List<AttachmentFile> =
    if (_uiState.value.cascadeId == cid) _uiState.value.selectedFiles else prefs?.loadDraftFiles(cid).orEmpty()

/** Applies [transform] to a draft's file list, in the UI state when it is the open draft. */
internal fun ChatViewModel.updateDraftFiles(
    cid: String,
    persist: Boolean,
    transform: (List<AttachmentFile>) -> List<AttachmentFile>
) {
    var matchedUi = false
    var updatedForPersist: List<AttachmentFile>? = null
    _uiState.update { state ->
        if (state.cascadeId == cid) {
            matchedUi = true
            val next = transform(state.selectedFiles)
            updatedForPersist = next
            state.copy(selectedFiles = next)
        } else {
            matchedUi = false
            updatedForPersist = null
            state
        }
    }
    if (persist) {
        val toSave = if (matchedUi) {
            updatedForPersist
        } else {
            prefs?.loadDraftFiles(cid)?.let(transform)
        }
        if (toSave != null) {
            prefs?.saveDraftFiles(cid, toSave)
        }
    }
}

private fun List<AttachmentFile>.mapById(id: String, f: (AttachmentFile) -> AttachmentFile) =
    map { if (it.id == id) f(it) else it }

internal fun ChatViewModel.startUpload(cid: String, fileId: String) {
    val file = currentDraftFiles(cid).firstOrNull { it.id == fileId } ?: return
    val isRelay = apiClient.isRelayUploadActive()
    val localFile = File(file.localPath)
    val actualSize = if (localFile.exists()) localFile.length() else file.size
    val directCap = AttachmentRules.configuredMaxUploadBytes()
    val activeCap = AttachmentRules.maxFileBytesFor(file.name, isRelay)
    if (actualSize > activeCap) {
        val capMB = activeCap / 1024 / 1024
        val relayCapped = isRelay && directCap > activeCap
        val msg = if (relayCapped) {
            "当前通过中继连接，单文件上限 %1\$dMB（局域网直连最高 %2\$dMB）".loc(capMB, AttachmentRules.configuredMaxUploadMB)
        } else {
            "文件超过 %1\$dMB：%2\$s".loc(capMB, file.name)
        }
        updateDraftFiles(cid, persist = true) {
            it.mapById(fileId) { f -> f.copy(state = UploadState.FAILED, progress = 0f, error = msg) }
        }
        if (AttachmentRules.isVideoName(file.name) && localFile.exists()) {
            _uiState.update { state ->
                val alreadyQueued = state.pendingOversizedVideos.any { it.existingFileId == fileId }
                if (alreadyQueued) state else state.copy(
                    pendingOversizedVideos = state.pendingOversizedVideos + PendingOversizedVideo(
                        sourceUri = Uri.fromFile(localFile),
                        localPath = localFile.absolutePath,
                        existingFileId = fileId,
                        name = file.name,
                        sizeBytes = actualSize,
                        maxBytes = activeCap,
                        isRelay = isRelay
                    )
                )
            }
        } else {
            _uiState.update { it.copy(attachmentNotice = msg) }
        }
        return
    }

    val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch
    fileUploadJobs[fileId]?.cancel()
    fileUploadJobs[fileId] = viewModelScope.launch(Dispatchers.IO) {
        val selfJob = coroutineContext[Job]
        try {
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
            updateDraftFiles(cid, persist = true) {
                it.mapById(fileId) { f -> f.copy(state = UploadState.UPLOADING, progress = 0f, error = null) }
            }
            var lastPercent = -1
            val result = apiClient.uploadAttachment(localFile, file.name) { p ->
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@uploadAttachment
                val percent = (p * 100).toInt()
                if (percent != lastPercent) {
                    lastPercent = percent
                    updateDraftFiles(cid, persist = false) { it.mapById(fileId) { f -> f.copy(progress = p) } }
                }
            }
            coroutineContext.ensureActive()
            if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@launch
            result.onSuccess { up ->
                cacheManager?.storeMediaFile(
                    source = localFile,
                    keys = listOfNotNull(
                        up.id.takeIf { it.isNotBlank() },
                        up.id.takeIf { it.isNotBlank() }?.let { "/api/v1/attachments/$it" },
                        up.path?.takeIf { it.isNotBlank() }
                    ),
                    extHint = file.name.substringAfterLast('.', "").takeIf { it.isNotBlank() }
                )
                updateDraftFiles(cid, persist = true) {
                    it.mapById(fileId) { f ->
                        f.copy(
                            state = UploadState.DONE,
                            progress = 1f,
                            attachmentId = up.id,
                            line = up.line,
                            estimatedTokens = up.estimatedTokens,
                            sha256 = up.sha256,
                            mimeType = up.mime,
                            gatewayPath = up.path,
                            kind = up.kind,
                            error = null
                        )
                    }
                }
                touchLocalDraftSessionForFiles(cid)
                draftSyncManager?.onLocalAttachmentChanged(cid)
            }.onFailure { e ->
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch != startEpoch) return@onFailure
                updateDraftFiles(cid, persist = true) {
                    it.mapById(fileId) { f ->
                        f.copy(state = UploadState.FAILED, error = e.message ?: "上传失败".loc)
                    }
                }
            }
        } finally {
            if (selfJob != null) {
                fileUploadJobs.remove(fileId, selfJob)
            }
        }
    }
}

private fun ChatViewModel.touchLocalDraftSessionForFiles(cid: String) {
    if (!cid.startsWith("local_draft_")) return
    val existing = prefs?.getLocalDraftSession(cid)
    val project = currentDraftProject ?: existing?.project ?: return
    val session = existing ?: com.antigravity.mobile.data.model.LocalDraftSession(id = cid, project = project)
    session.draftText = prefs?.getDraftText(cid).orEmpty().ifBlank { _inputText.value }
    session.updatedAtEpochMs = System.currentTimeMillis()
    prefs?.saveLocalDraftSession(session)
}

internal fun ChatViewModel.retryFileUpload(fileId: String) {
    val cid = _uiState.value.cascadeId
    startUpload(cid, fileId)
}

internal fun ChatViewModel.removeFile(fileId: String) {
    val cid = _uiState.value.cascadeId
    fileUploadJobs.remove(fileId)?.cancel()
    val file = _uiState.value.selectedFiles.firstOrNull { it.id == fileId }
    updateDraftFiles(cid, persist = true) { list -> list.filterNot { it.id == fileId } }
    file?.let {
        if (it.localPath.isNotBlank()) {
            runCatching { File(it.localPath).delete() }
        }
    }
    touchLocalDraftSessionForFiles(cid)
    draftSyncManager?.onLocalAttachmentChanged(cid, removedAttachmentId = file?.attachmentId)
}

internal fun ChatViewModel.consumeAttachmentNotice() {
    _uiState.update { it.copy(attachmentNotice = null) }
}

/** Reloads a draft's files from storage and resumes any upload that is not already running. */
internal fun ChatViewModel.restoreDraftFiles(cascadeId: String) {
    val saved = prefs?.loadDraftFiles(cascadeId).orEmpty()
    if (saved.isEmpty()) return
    val currentMem = _uiState.value.selectedFiles
    val inMemory = currentMem.associateBy { it.id }
    val mergedFromSaved = saved.mapNotNull { f ->
        val running = fileUploadJobs[f.id]?.isActive == true
        val mem = inMemory[f.id]
        when {
            running -> mem ?: f
            mem != null && mem.isUploaded -> mem
            f.state == UploadState.DONE -> f
            f.state == UploadState.COMPRESSING -> {
                // Interrupted compression from a previous process: drop unfinished temp file cleanly.
                runCatching { File(f.localPath).delete() }
                null
            }
            else -> f.copy(state = UploadState.PENDING, progress = 0f, error = null)
        }
    }
    val mergedIds = mergedFromSaved.map { it.id }.toSet()
    val extraInMemory = currentMem.filter { f ->
        f.id !in mergedIds && (
            fileUploadJobs[f.id]?.isActive == true ||
                f.isUploaded ||
                f.state == UploadState.PENDING ||
                f.state == UploadState.UPLOADING ||
                f.state == UploadState.COMPRESSING
            )
    }
    val merged = mergedFromSaved + extraInMemory
    _uiState.update { it.copy(selectedFiles = merged) }
    if (merged.size != saved.size) {
        prefs?.saveDraftFiles(cascadeId, merged)
    }
    merged.filter { it.state == UploadState.PENDING && fileUploadJobs[it.id]?.isActive != true }
        .forEach { startUpload(cascadeId, it.id) }
}
