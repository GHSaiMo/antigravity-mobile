package com.antigravity.mobile.ui.viewmodel

import com.antigravity.mobile.ui.util.loc
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import androidx.lifecycle.viewModelScope
import com.antigravity.mobile.data.model.*
import com.antigravity.mobile.ui.components.ImageViewerItem
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File
import java.net.URLDecoder

private val SAFE_CACHE_LOCAL_PREVIEW_SUBDIRS = listOf(
    "draft_files",
    "AntigravityCache/media_cache",
    "antigravity_documents",
    "pending_share",
    "wechat_entries",
    "wechat_zips",
    "audio_records",
    "exports"
)

private val SAFE_FILES_LOCAL_PREVIEW_SUBDIRS = listOf(
    "draft_files",
    "antigravity_documents",
    "AntigravityCache/media_cache"
)

/**
 * Security boundary for local `file://` / `/` preview URIs coming from chat markdown or tool links.
 * Allows direct local opening ONLY for existing regular files strictly contained under the app's
 * known safe attachment/document/media subdirectories; rejects app-private roots (e.g. `shared_prefs`,
 * `files/gateway_profiles.json`, `AntigravityCache/sessions`, `json_cache`) and external paths (`/etc/...`).
 */
internal fun isAllowedLocalPreviewFile(
    candidate: File,
    cacheDir: File?,
    filesDir: File?
): Boolean {
    val canonical = try {
        candidate.canonicalFile
    } catch (_: Exception) {
        return false
    }
    if (!canonical.exists() || !canonical.isFile || canonical.length() <= 0L) {
        return false
    }
    val allowedRoots = buildList {
        if (cacheDir != null) {
            for (rel in SAFE_CACHE_LOCAL_PREVIEW_SUBDIRS) {
                runCatching { File(cacheDir, rel).canonicalFile }.getOrNull()?.let { add(it) }
            }
        }
        if (filesDir != null) {
            for (rel in SAFE_FILES_LOCAL_PREVIEW_SUBDIRS) {
                runCatching { File(filesDir, rel).canonicalFile }.getOrNull()?.let { add(it) }
            }
        }
    }
    if (allowedRoots.isEmpty()) return false
    val candidatePath = canonical.path
    return allowedRoots.any { root ->
        val rootPrefix = if (root.path.endsWith(File.separator)) root.path else "${root.path}${File.separator}"
        candidatePath.startsWith(rootPrefix)
    }
}

private fun stripLocalUriFragment(raw: String): String {
    val trimmed = raw.trim()
    val lower = trimmed.lowercase()
    if (lower.startsWith("http://") || lower.startsWith("https://") || lower.startsWith("ui://")) {
        return trimmed
    }
    return com.antigravity.mobile.data.service.LocalFileLinkRouter.stripTrailingLocalLocationSuffix(trimmed)
}

internal fun ChatViewModel.openMarkdownViewer(
    uri: String,
    title: String,
    cascadeIdOverride: String? = null
) {
    val cleanUri = stripLocalUriFragment(uri)
    val cleanCascadeOverride = cascadeIdOverride?.trim().takeUnless { it.isNullOrBlank() }
    val isPlan = cleanUri.contains("implementation_plan", ignoreCase = true) || title.contains("implementation_plan", ignoreCase = true)
    val targetUri = if (isPlan && cleanCascadeOverride == null && !_uiState.value.proceedArtifactUri.isNullOrBlank()) {
        stripLocalUriFragment(_uiState.value.proceedArtifactUri!!)
    } else {
        cleanUri
    }

    val rawFilename = com.antigravity.mobile.data.service.FileIconResolver.extractFileNameFromUri(targetUri)
        .ifBlank { targetUri.substringAfterLast('/').substringAfterLast('\\') }
    val decodedFilename = try { URLDecoder.decode(rawFilename.replace("+", "%2B"), "UTF-8") } catch (_: Exception) { rawFilename }
    val decodedTitle = try { URLDecoder.decode(title.replace("+", "%2B"), "UTF-8") } catch (_: Exception) { title }
    val initialTitle = when {
        isPlan -> "Implementation Plan"
        decodedTitle.isNotBlank() -> decodedTitle
        else -> decodedFilename
    }

    val isProceedActive = _uiState.value.canProceed && isPlan && cleanCascadeOverride == null
    val openedCascadeId = _uiState.value.cascadeId
    val requestCascadeId = cleanCascadeOverride ?: openedCascadeId

    _uiState.value = _uiState.value.copy(
        markdownViewerData = MarkdownFileViewerData(
            uri = targetUri,
            title = initialTitle,
            filename = decodedFilename,
            content = "",
            summary = null,
            canProceed = isProceedActive,
            isLoading = true
        )
    )

    viewModelScope.launch {
        val res = apiClient.fetchFileContent(targetUri, requestCascadeId)
        if (_uiState.value.cascadeId != openedCascadeId || _uiState.value.markdownViewerData?.uri != targetUri) {
            return@launch
        }
        res.onSuccess { resp ->
            val serverFilename = try { URLDecoder.decode(resp.filename, "UTF-8") } catch (_: Exception) { resp.filename }
            val resolvedFilename = serverFilename.ifBlank { decodedFilename }
            val resolvedTitle = if (isPlan) {
                "Implementation Plan"
            } else if (initialTitle.isBlank() || initialTitle == rawFilename || initialTitle.contains("%")) {
                resolvedFilename
            } else {
                initialTitle
            }

            val canProceedFromResp = isProceedActive || (resp.requestFeedback == true && _uiState.value.canProceed)

            _uiState.update { state ->
                if (state.cascadeId != openedCascadeId || state.markdownViewerData?.uri != targetUri) {
                    state
                } else {
                    state.copy(
                        markdownViewerData = state.markdownViewerData.copy(
                            title = resolvedTitle,
                            filename = resolvedFilename,
                            content = resp.content,
                            summary = resp.summary,
                            canProceed = canProceedFromResp,
                            isLoading = false
                        )
                    )
                }
            }
        }.onFailure { err ->
            val typedHttpErr = err as? com.antigravity.mobile.data.service.HttpStatusException
            val isBinaryNotPreviewable = typedHttpErr?.statusCode == 415 ||
                typedHttpErr?.mgyErrorCode == "binary_file_not_previewable"
            if (isBinaryNotPreviewable &&
                com.antigravity.mobile.data.service.LocalFileLinkRouter.route(targetUri, initialTitle) !is com.antigravity.mobile.data.service.LocalFileLinkRoute.BlockedOrIgnored
            ) {
                _uiState.update { state ->
                    if (state.cascadeId != openedCascadeId || state.markdownViewerData?.uri != targetUri) {
                        state
                    } else {
                        state.copy(markdownViewerData = null)
                    }
                }
                downloadAndPreviewDocument(
                    uri = targetUri,
                    fileName = decodedFilename.ifBlank { initialTitle },
                    displayTitle = initialTitle.ifBlank { decodedFilename },
                    cascadeIdOverride = cleanCascadeOverride
                )
                return@launch
            }
            _uiState.update { state ->
                if (state.cascadeId != openedCascadeId || state.markdownViewerData?.uri != targetUri) {
                    state
                } else {
                    state.copy(
                        markdownViewerData = state.markdownViewerData.copy(
                            errorMessage = err.message ?: "无法加载文档内容".loc,
                            isLoading = false
                        )
                    )
                }
            }
        }
    }
}

internal fun ChatViewModel.openAttachmentImageViewer(attachment: AttachmentImage) {
    val selected = _uiState.value.selectedImages
    val index = selected.indexOf(attachment).coerceAtLeast(0)
    fun toViewerItem(img: AttachmentImage): ImageViewerItem {
        val fullUrl = if (img.isThumbOnly && !img.attachmentId.isNullOrBlank()) {
            apiClient.attachmentPreviewUrl(img.attachmentId, previewThumb = false)
        } else null
        return ImageViewerItem(
            bitmap = img.bitmap,
            url = fullUrl,
            bytes = img.byteArray.takeIf { it.isNotEmpty() && fullUrl == null }
        )
    }
    val items = if (selected.isNotEmpty()) {
        selected.map { toViewerItem(it) }
    } else {
        listOf(toViewerItem(attachment))
    }
    openImageViewer(items = items, initialIndex = index, isEditableDraft = true)

    if (attachment.byteArray.isEmpty() || (attachment.isThumbOnly && !attachment.attachmentId.isNullOrBlank())) {
        return
    }

    viewModelScope.launch(Dispatchers.IO) {
        try {
            val highRes = com.antigravity.mobile.ui.util.ImageDecodeSafety.safeDecodeBitmapBytes(
                bytes = attachment.byteArray,
                maxDimension = com.antigravity.mobile.ui.util.ImageDecodeSafety.DEFAULT_PREVIEW_MAX_DIM
            )
            if (highRes != null) {
                withContext(Dispatchers.Main) {
                    _uiState.value.imageViewerData?.let { current ->
                        val updatedItems = current.items.toMutableList()
                        if (index in updatedItems.indices) {
                            updatedItems[index] = updatedItems[index].copy(bitmap = highRes)
                            _uiState.value = _uiState.value.copy(
                                imageViewerData = current.copy(items = updatedItems)
                            )
                        }
                    }
                }
            }
        } catch (ce: CancellationException) {
            throw ce
        } catch (t: Throwable) {
            com.antigravity.mobile.data.service.DiagnosticLogStore.recordError(
                "ImageViewer",
                "High-res attachment decode failed",
                t
            )
        }
    }
}

internal fun ChatViewModel.downloadAndPreviewDocument(
    uri: String,
    fileName: String,
    displayTitle: String = fileName,
    cascadeIdOverride: String? = null
) {
    val sessionId = ++documentDownloadSessionId
    documentDownloadJob?.cancel()
    _documentDownloadProgress.value = 0f

    val targetUri = stripLocalUriFragment(uri)
    val decodedFileName = try { URLDecoder.decode(fileName.replace("+", "%2B"), "UTF-8") } catch (_: Exception) { fileName }.trim()
    val decodedDisplayTitle = try { URLDecoder.decode(displayTitle.replace("+", "%2B"), "UTF-8") } catch (_: Exception) { displayTitle }.trim()
    val cacheFileName = com.antigravity.mobile.data.service.FileIconResolver.extractFileNameFromUri(targetUri)
        .ifBlank { decodedFileName }
    val resolvedTitle = decodedDisplayTitle.ifBlank { cacheFileName }
    val activeCascadeId = _uiState.value.cascadeId
    val cleanCascadeOverride = cascadeIdOverride?.trim().takeUnless { it.isNullOrBlank() }
    val requestCascadeId = cleanCascadeOverride ?: activeCascadeId
    val startEpoch = com.antigravity.mobile.data.model.GatewayRuntimeState.epoch

    fun isDownloadStillActive(): Boolean =
        documentDownloadSessionId == sessionId &&
            com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch &&
            _uiState.value.cascadeId == activeCascadeId

    documentDownloadJob = viewModelScope.launch {
        val localExisting = withContext(Dispatchers.IO) {
            runCatching {
                val appCacheDir = prefs?.appCacheDir()
                val appFilesDir = prefs?.appFilesDir()
                if (appCacheDir == null && appFilesDir == null) return@runCatching null
                val localCandidate = when {
                    targetUri.startsWith("file://") -> File(targetUri.removePrefix("file://").substringBefore('?'))
                    targetUri.startsWith("/") -> File(targetUri.substringBefore('?'))
                    else -> null
                }
                localCandidate?.takeIf { isAllowedLocalPreviewFile(it, appCacheDir, appFilesDir) }
            }.getOrNull()
        }
        if (!isDownloadStillActive()) return@launch
        if (localExisting != null) {
            _uiState.update {
                it.copy(
                    isDownloadingDocument = false,
                    downloadProgress = 0f,
                    failedDocumentDownload = null,
                    previewDocumentFile = localExisting,
                    previewDocumentTitle = resolvedTitle.ifEmpty { localExisting.name }
                )
            }
            return@launch
        }

        // 1. Check local cache & prepare target file off the main thread
        val prepResult = withContext(Dispatchers.IO) {
            runCatching {
                val cachedEntry = documentCacheManager?.getCachedDocument(targetUri, cacheFileName, requestCascadeId)
                val safeTempExt = com.antigravity.mobile.data.service.FileIconResolver.extractSafeExtension(targetUri)
                    .ifEmpty { com.antigravity.mobile.data.service.FileIconResolver.extractSafeExtension(cacheFileName) }
                val target = documentCacheManager?.cacheFile(targetUri, cacheFileName, requestCascadeId)
                    ?: java.io.File.createTempFile("doc_", if (safeTempExt.isNotEmpty()) ".$safeTempExt" else ".tmp")
                Pair(cachedEntry, target)
            }
        }
        if (!isDownloadStillActive()) return@launch
        val (cachedEntry, target) = prepResult.getOrElse { err ->
            com.antigravity.mobile.data.service.DiagnosticLogStore.recordError(
                "DocumentDownload",
                "Failed to prepare cache target for $resolvedTitle",
                err
            )
            _uiState.update {
                it.copy(
                    isDownloadingDocument = false,
                    downloadProgress = 0f,
                    failedDocumentDownload = FailedDocumentDownload(
                        uri = uri,
                        fileName = fileName,
                        displayTitle = displayTitle,
                        cascadeIdOverride = cleanCascadeOverride
                    ),
                    errorMessage = "下载文档失败: %s".loc(err.message.orEmpty())
                )
            }
            return@launch
        }

        // Cold cache shows the download sheet immediately; warm cache delays it briefly so fast 304
        // revalidation opens directly without flashing a progress overlay.
        _uiState.update {
            it.copy(
                isDownloadingDocument = cachedEntry == null,
                downloadingDocumentName = resolvedTitle,
                downloadProgress = 0f,
                failedDocumentDownload = null,
                errorMessage = if (it.failedDocumentDownload != null) null else it.errorMessage
            )
        }

        val revealOverlayJob = if (cachedEntry != null) {
            launch {
                delay(250L)
                if (isDownloadStillActive() && !_uiState.value.isDownloadingDocument) {
                    _uiState.update { state ->
                        if (state.isDownloadingDocument) state else state.copy(
                            isDownloadingDocument = true,
                            downloadingDocumentName = resolvedTitle
                        )
                    }
                }
            }
        } else {
            null
        }

        val progressCallback: (Float, Long, Long) -> Unit = { progress, written, _ ->
            if (isDownloadStillActive()) {
                if (written > 0L && !_uiState.value.isDownloadingDocument) {
                    _uiState.update { state ->
                        if (state.isDownloadingDocument) state else state.copy(
                            isDownloadingDocument = true,
                            downloadingDocumentName = resolvedTitle
                        )
                    }
                }
                val clamped = progress.coerceIn(0f, 1f)
                _documentDownloadProgress.update { current -> maxOf(current, clamped) }
            }
        }

        var res = try {
            apiClient.downloadFileConditional(
                uri = targetUri,
                targetFile = target,
                cascadeId = requestCascadeId,
                ifNoneMatch = cachedEntry?.etag,
                onProgress = progressCallback
            )
        } catch (e: CancellationException) {
            revealOverlayJob?.cancel()
            throw e
        }

        // Defensive retry if server replied 304 while the cached file was evicted mid-flight
        val dlHit = res.getOrNull()
        if (dlHit != null && dlHit.notModified) {
            val reusable = withContext(Dispatchers.IO) {
                cachedEntry?.file?.takeIf { it.exists() && it.length() > 0 }
                    ?: target.takeIf { it.exists() && it.length() > 0 }
            }
            if (reusable == null) {
                res = try {
                    apiClient.downloadFileConditional(
                        uri = targetUri,
                        targetFile = target,
                        cascadeId = requestCascadeId,
                        ifNoneMatch = null,
                        onProgress = progressCallback
                    )
                } catch (e: CancellationException) {
                    revealOverlayJob?.cancel()
                    throw e
                }
            }
        }

        revealOverlayJob?.cancel()
        if (!isDownloadStillActive()) return@launch

        _documentDownloadProgress.value = 0f

        res.onSuccess { downloaded ->
            val previewFile = withContext(Dispatchers.IO) {
                val resolved = if (downloaded.notModified && cachedEntry != null && cachedEntry.file.exists() && cachedEntry.file.length() > 0) {
                    cachedEntry.file
                } else {
                    downloaded.file
                }
                if (com.antigravity.mobile.data.model.GatewayRuntimeState.epoch == startEpoch) {
                    documentCacheManager?.writeETag(resolved, downloaded.etag)
                    if (!downloaded.notModified) {
                        documentCacheManager?.cleanupLegacyUnscoped(targetUri, cacheFileName, requestCascadeId)
                    }
                }
                resolved
            }
            if (!isDownloadStillActive()) return@launch
            _uiState.update {
                it.copy(
                    isDownloadingDocument = false,
                    downloadProgress = 0f,
                    failedDocumentDownload = null,
                    previewDocumentFile = previewFile,
                    previewDocumentTitle = resolvedTitle
                )
            }
        }.onFailure { err ->
            val httpCode = (err as? com.antigravity.mobile.data.service.ApiClient.HttpStatusException)?.statusCode
            val fallbackFile = withContext(Dispatchers.IO) {
                if (cachedEntry != null &&
                    cachedEntry.file.exists() &&
                    cachedEntry.file.length() > 0 &&
                    (httpCode == null || httpCode in 502..504)
                ) {
                    cachedEntry.file
                } else {
                    null
                }
            }
            if (!isDownloadStillActive()) return@launch
            if (fallbackFile != null) {
                _uiState.update {
                    it.copy(
                        isDownloadingDocument = false,
                        downloadProgress = 0f,
                        failedDocumentDownload = null,
                        previewDocumentFile = fallbackFile,
                        previewDocumentTitle = resolvedTitle
                    )
                }
            } else {
                _uiState.update {
                    it.copy(
                        isDownloadingDocument = false,
                        downloadProgress = 0f,
                        failedDocumentDownload = FailedDocumentDownload(
                            uri = uri,
                            fileName = fileName,
                            displayTitle = displayTitle,
                            cascadeIdOverride = cleanCascadeOverride
                        ),
                        errorMessage = "下载文档失败: %s".loc(err.message.orEmpty())
                    )
                }
            }
        }
    }
}
