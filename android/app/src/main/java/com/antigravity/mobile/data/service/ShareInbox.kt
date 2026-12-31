package com.antigravity.mobile.data.service

import android.content.Context
import android.net.Uri
import android.provider.OpenableColumns
import androidx.core.content.FileProvider
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.io.File
import java.util.UUID
import java.util.concurrent.ConcurrentHashMap

/** A file received from another app (WeChat, file manager, ...) that is waiting for a destination. */
data class SharedFile(
    val id: String,
    val name: String,
    val size: Long,
    val path: String,
    val isImage: Boolean,
    /** Non-null when the file cannot be attached; it is shown in the sheet but never delivered. */
    val rejectReason: String? = null,
    val isWeChatArchive: Boolean = false,
    val archiveEntryCount: Int = 0
) {
    val isDeliverable: Boolean get() = rejectReason == null
}

/**
 * Staging area for files shared into the app from outside.
 *
 * The incoming URI grant is only valid while the receiving activity is alive, so files are copied
 * into app cache right away. Once the user picks a destination they are handed to the chat's
 * normal attach pipeline (validation, draft copy, background upload).
 */
object ShareInbox {
    private const val DIR = "pending_share"
    private const val MAX_STAGED = 20
    private const val STALE_MS = 24L * 60 * 60 * 1000
    private val ioScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val activeStagingDirs = ConcurrentHashMap.newKeySet<String>()

    private val _files = MutableStateFlow<List<SharedFile>>(emptyList())
    val files: StateFlow<List<SharedFile>> = _files.asStateFlow()

    private val _sharedText = MutableStateFlow<String?>(null)
    val sharedText: StateFlow<String?> = _sharedText.asStateFlow()

    /** Whether the destination sheet is open (it can be dismissed while files stay staged). */
    private val _sheetVisible = MutableStateFlow(false)
    val sheetVisible: StateFlow<Boolean> = _sheetVisible.asStateFlow()

    fun showSheet() {
        if (_files.value.isNotEmpty() || !_sharedText.value.isNullOrBlank()) {
            _sheetVisible.value = true
        }
    }
    fun hideSheet() { _sheetVisible.value = false }

    fun stageText(text: String): Boolean {
        val trimmed = text.trim()
        if (trimmed.isEmpty()) return false
        _sharedText.value = trimmed
        _sheetVisible.value = true
        return true
    }

    fun clearText() {
        _sharedText.value = null
        if (_files.value.isEmpty()) {
            _sheetVisible.value = false
        }
    }

    private fun root(context: Context) = File(context.cacheDir, DIR).apply { mkdirs() }

    /** Drops staging leftovers from a previous process and anything older than a day. */
    fun cleanupStale(context: Context) {
        val now = System.currentTimeMillis()
        val keep = _files.value.map { File(it.path).parentFile?.name }.toSet()
        root(context).listFiles()?.forEach { dir ->
            if (dir.name !in keep && dir.name !in activeStagingDirs &&
                (now - dir.lastModified() > STALE_MS || _files.value.isEmpty())
            ) {
                dir.deleteRecursively()
            }
        }
    }

    private val UNSAFE_FILENAME_CHARS_REGEX = Regex("""[\\/:*?"<>|\u0000-\u001f]""")

    /**
     * Pure validation helper for incoming external share URIs.
     * Accepts only `content://` URIs whose authority is non-blank and does NOT belong to this app's
     * own FileProvider or any ContentProvider owned by [hostPackageName] (closing self-authority
     * `content://` bypasses where this app's own UID would bypass FileProvider permission checks).
     */
    internal fun isSafeExternalShareUri(
        scheme: String?,
        authority: String?,
        hostPackageName: String,
        resolvedProviderPackage: String? = null
    ): Boolean {
        if (!scheme.equals("content", ignoreCase = true)) return false
        val cleanAuthority = authority?.trim()?.substringAfterLast('@')?.lowercase().orEmpty()
        if (cleanAuthority.isEmpty()) return false
        val cleanPkg = hostPackageName.trim().lowercase()
        if (cleanPkg.isNotEmpty()) {
            if (cleanAuthority == cleanPkg ||
                cleanAuthority == "$cleanPkg.fileprovider" ||
                cleanAuthority.startsWith("$cleanPkg.")
            ) {
                return false
            }
            if (!resolvedProviderPackage.isNullOrBlank() &&
                resolvedProviderPackage.trim().equals(cleanPkg, ignoreCase = true)
            ) {
                return false
            }
        }
        return true
    }

    /** Context-aware guard checking both authority prefix and PackageManager provider ownership. */
    fun isSafeExternalShareUri(context: Context, uri: Uri): Boolean {
        val rawAuthority = uri.authority
        val cleanAuthority = rawAuthority?.trim()?.substringAfterLast('@').orEmpty()
        val ownerPkg = if (cleanAuthority.isNotEmpty()) {
            runCatching {
                context.packageManager.resolveContentProvider(cleanAuthority, 0)?.packageName
            }.getOrNull()
        } else {
            null
        }
        return isSafeExternalShareUri(
            scheme = uri.scheme,
            authority = rawAuthority,
            hostPackageName = context.packageName,
            resolvedProviderPackage = ownerPkg
        )
    }

    /** Sanitizes an untrusted external filename so `.` / `..` / path separators can never escape staging. */
    internal fun sanitizeSharedFileName(rawName: String?): String {
        val cleaned = rawName.orEmpty()
            .replace(UNSAFE_FILENAME_CHARS_REGEX, "_")
            .trim()
            .take(100)
            .trim('.', ' ')
        return if (cleaned.isEmpty() || cleaned == "." || cleaned == "..") "file" else cleaned
    }

    /** Copies [uris] into staging (blocking IO; call off the main thread). Returns how many were staged. */
    fun stage(context: Context, uris: List<Uri>): Int {
        var staged = 0
        for (uri in uris.distinct()) {
            if (_files.value.size >= MAX_STAGED) break
            if (!isSafeExternalShareUri(context, uri)) continue
            val (name, declared) = queryNameAndSize(context, uri)
            val mime = context.contentResolver.getType(uri).orEmpty()
            val isImage = AttachmentRules.isRasterImage(mime, name)
            val rawSafeName = sanitizeSharedFileName(name)
            val safeName = if (
                !isImage &&
                ShareZipArchiveValidator.isZipMimeType(mime) &&
                !rawSafeName.lowercase().endsWith(".zip")
            ) {
                "$rawSafeName.zip"
            } else {
                rawSafeName
            }
            val fileCap = if (isImage) AttachmentRules.MAX_FILE_BYTES
            else if (AttachmentRules.isLargeMediaName(safeName)) AttachmentRules.MAX_MEDIA_FILE_BYTES
            else AttachmentRules.MAX_FILE_BYTES

            // Cheap rejection before copying; the chat pipeline validates again against the draft.
            val reason = when {
                declared > fileCap -> "文件超过 %1\$dMB：%2\$s".loc(fileCap / 1024 / 1024, safeName)
                isImage -> if (declared == 0L) "文件为空：%s".loc(safeName) else null
                else -> com.antigravity.mobile.data.service.AttachmentRules.validate(
                    safeName,
                    if (declared >= 0) declared else 1,
                    emptyList()
                )
            }
            val dirId = UUID.randomUUID().toString()
            activeStagingDirs.add(dirId)
            try {
                val dir = File(root(context), dirId).apply { mkdirs() }
                if (reason != null) dir.delete()
                val target = File(dir, safeName)
                val isContained = runCatching {
                    target.canonicalFile.parentFile == dir.canonicalFile
                }.getOrDefault(false)
                if (!isContained) {
                    dir.deleteRecursively()
                    continue
                }
                var exceededCap = false
                val copied = if (reason != null) declared.coerceAtLeast(0) else try {
                    context.contentResolver.openInputStream(uri)?.use { input ->
                        target.outputStream().use { out ->
                            val buf = ByteArray(16 * 1024)
                            var total = 0L
                            while (true) {
                                val n = input.read(buf)
                                if (n <= 0) break
                                total += n
                                if (total > fileCap) {
                                    exceededCap = true
                                    break
                                }
                                out.write(buf, 0, n)
                            }
                            total
                        }
                    } ?: -1L
                } catch (_: Exception) {
                    -1L
                }
                var finalReason = when {
                    reason != null -> reason
                    exceededCap -> "文件超过 %1\$dMB：%2\$s".loc(fileCap / 1024 / 1024, safeName)
                    copied < 0 -> "无法读取文件：%s".loc(safeName)
                    copied == 0L -> "文件为空：%s".loc(safeName)
                    isImage -> if (copied > fileCap) "文件超过 %1\$dMB：%2\$s".loc(fileCap / 1024 / 1024, safeName) else null
                    else -> AttachmentRules.validate(safeName, copied, emptyList())
                }
                var isWeChatArchive = false
                var archiveEntryCount = 0
                if (finalReason == null && !isImage && safeName.lowercase().endsWith(".zip")) {
                    when (val inspection = ShareZipArchiveValidator.inspect(target, safeName)) {
                        is ShareZipArchiveValidator.InspectionResult.Valid -> {
                            isWeChatArchive = inspection.isWeChatChatArchive
                            archiveEntryCount = inspection.entryCount
                        }
                        is ShareZipArchiveValidator.InspectionResult.Rejected -> {
                            finalReason = inspection.reason
                        }
                    }
                }
                if (finalReason != null) {
                    target.delete()
                    dir.delete()
                }
                _files.update {
                    it + SharedFile(
                        id = UUID.randomUUID().toString(),
                        name = safeName,
                        size = copied.coerceAtLeast(0),
                        path = target.absolutePath,
                        isImage = isImage,
                        rejectReason = finalReason,
                        isWeChatArchive = isWeChatArchive,
                        archiveEntryCount = archiveEntryCount
                    )
                }
                staged++
            } finally {
                activeStagingDirs.remove(dirId)
            }
        }
        if (staged > 0) _sheetVisible.value = true
        return staged
    }

    fun remove(context: Context, id: String) {
        val dirToDelete = _files.value.firstOrNull { it.id == id }?.let { File(it.path).parentFile }
        _files.update { list -> list.filterNot { it.id == id } }
        if (_files.value.isEmpty() && _sharedText.value.isNullOrBlank()) _sheetVisible.value = false
        if (dirToDelete != null) {
            ioScope.launch { runCatching { dirToDelete.deleteRecursively() } }
        }
    }

    /**
     * Forgets the staged files after they were handed to a chat. The staged copies stay on disk
     * until [cleanupStale] runs: the chat pipeline copies them on a background thread.
     */
    fun release() {
        _files.value = emptyList()
        _sharedText.value = null
        _sheetVisible.value = false
    }

    fun clear(context: Context) {
        _files.value = emptyList()
        _sharedText.value = null
        _sheetVisible.value = false
        val appCtx = context.applicationContext
        ioScope.launch { runCatching { root(appCtx).deleteRecursively() } }
    }

    /** content:// URIs of the deliverable files, for the chat attach pipeline. */
    fun deliverableUris(context: Context): List<Uri> =
        _files.value.filter { it.isDeliverable }.map {
            FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", File(it.path))
        }

    private fun queryNameAndSize(context: Context, uri: Uri): Pair<String, Long> {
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
        val resolved = name?.takeIf { it.isNotBlank() } ?: uri.lastPathSegment?.substringAfterLast('/') ?: "file"
        return resolved to size
    }
}
