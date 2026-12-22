package com.antigravity.mobile.data.service

import android.content.Context
import android.os.Looper
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import java.io.File
import java.security.MessageDigest

/**
 * 1:1 Kotlin port of iOS DocumentCacheManager.swift.
 * Deterministic on-disk caching of previewed documents, PDFs, presentations, and HTML files,
 * paired with lightweight ETag sidecar metadata for conditional revalidation.
 */
class DocumentCacheManager(private val context: Context) {
    data class CachedDocumentEntry(
        val file: File,
        val etag: String?
    )

    private val appContext = context.applicationContext
    private val ioScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    @Volatile
    private var storageNamespace: String = ""

    private fun dirForNamespace(ns: String): File {
        val base = File(appContext.cacheDir, "antigravity_documents")
        val clean = CacheManager.sanitizeStorageNamespace(ns)
        val dir = if (clean.isEmpty()) base else File(File(base, "profiles"), clean)
        if (!dir.exists()) dir.mkdirs()
        return dir
    }

    private val cacheDir: File
        get() = dirForNamespace(storageNamespace)

    fun switchStorageNamespace(namespace: String) {
        storageNamespace = CacheManager.sanitizeStorageNamespace(namespace)
    }

    fun clearStorageForNamespace(namespace: String) {
        val clean = CacheManager.sanitizeStorageNamespace(namespace)
        val doDelete = {
            runCatching {
                if (clean.isEmpty()) {
                    val base = File(appContext.cacheDir, "antigravity_documents")
                    base.listFiles()?.forEach { f ->
                        if (f.name != "profiles") {
                            f.deleteRecursively()
                        }
                    }
                } else {
                    val profilesDir = File(File(appContext.cacheDir, "antigravity_documents"), "profiles")
                    CacheManager.resolveContainedChild(profilesDir, clean)?.deleteRecursively()
                }
            }
        }
        val onMainThread = runCatching {
            Looper.myLooper() != null && Looper.myLooper() == Looper.getMainLooper()
        }.getOrDefault(false)
        if (onMainThread) {
            ioScope.launch { doDelete() }
        } else {
            doDelete()
        }
    }

    /**
     * Deterministic file location in cache directory.
     */
    fun cacheFile(uri: String, fileName: String, cascadeId: String? = null): File {
        val finalName = buildCacheFileName(uri = uri, fileName = fileName, cascadeId = cascadeId)
        return File(cacheDir, finalName)
    }

    /**
     * Checks if a valid non-empty cached document exists and returns its file + stored ETag.
     */
    fun getCachedDocument(uri: String, fileName: String, cascadeId: String? = null): CachedDocumentEntry? {
        val file = cacheFile(uri, fileName, cascadeId)
        if (file.exists() && file.length() > 0) {
            return CachedDocumentEntry(file = file, etag = readETag(file))
        }
        if (!cascadeId.isNullOrBlank() && isExplicitAbsoluteFileUri(uri)) {
            val unscoped = cacheFile(uri, fileName, null)
            if (unscoped != file && unscoped.exists() && unscoped.length() > 0) {
                return CachedDocumentEntry(file = unscoped, etag = readETag(unscoped))
            }
        }
        return null
    }

    /**
     * Checks if a valid non-empty cached file exists.
     */
    fun getCachedFile(uri: String, fileName: String, cascadeId: String? = null): File? {
        return getCachedDocument(uri, fileName, cascadeId)?.file
    }

    fun readETag(file: File): String? = readETagFromSidecar(file)

    fun writeETag(file: File, etag: String?) {
        writeETagToSidecar(file, etag)
    }

    /**
     * Removes any superseded legacy unscoped copy for an explicit absolute URI once a scoped
     * copy has been written.
     */
    fun cleanupLegacyUnscoped(uri: String, fileName: String, cascadeId: String?) {
        if (cascadeId.isNullOrBlank() || !isExplicitAbsoluteFileUri(uri)) return
        val scoped = cacheFile(uri, fileName, cascadeId)
        val legacy = cacheFile(uri, fileName, null)
        if (legacy != scoped) {
            runCatching { legacy.delete() }
            runCatching { etagSidecarFile(legacy).delete() }
        }
    }

    /**
     * Bounds on-disk cached documents across all namespaces by TTL and LRU total size cap
     * so `antigravity_documents/` never grows without bound on repeated PDF/Office previews.
     */
    fun pruneRollingCache(
        retentionDays: Int = 7,
        maxBytes: Long = 128L * 1024L * 1024L
    ) {
        val capBytes = maxBytes.coerceAtLeast(16L * 1024L * 1024L)
        ioScope.launch {
            pruneRollingCacheNow(retentionDays = retentionDays, maxBytes = capBytes)
        }
    }

    internal fun pruneRollingCacheNow(
        retentionDays: Int = 7,
        maxBytes: Long = 128L * 1024L * 1024L
    ) {
        val days = retentionDays.coerceIn(1, 30)
        val capBytes = maxBytes.coerceAtLeast(1L)
        val cutoffMs = System.currentTimeMillis() - days.toLong() * 24L * 3600L * 1000L
        runCatching {
            val base = File(appContext.cacheDir, "antigravity_documents")
            if (!base.isDirectory) return@runCatching
            val allDocFiles = mutableListOf<File>()
            fun collectDocs(dir: File) {
                dir.listFiles()?.forEach { f ->
                    when {
                        f.isDirectory -> collectDocs(f)
                        f.isFile && !f.name.endsWith(".etag") -> allDocFiles.add(f)
                    }
                }
            }
            collectDocs(base)

            val remaining = mutableListOf<File>()
            var totalBytes = 0L
            for (f in allDocFiles) {
                if (f.lastModified() in 1 until cutoffMs) {
                    f.delete()
                    etagSidecarFile(f).delete()
                } else {
                    remaining.add(f)
                    totalBytes += f.length()
                }
            }
            if (totalBytes > capBytes) {
                remaining.sortBy { it.lastModified() }
                for (f in remaining) {
                    if (totalBytes <= capBytes) break
                    val sz = f.length()
                    if (f.delete()) {
                        totalBytes -= sz
                        etagSidecarFile(f).delete()
                    }
                }
            }
        }
    }

    /**
     * Clears all cached documents for the currently active storage namespace.
     */
    fun clearCache() {
        clearStorageForNamespace(storageNamespace)
        dirForNamespace(storageNamespace)
    }

    fun close() {
        ioScope.cancel()
    }

    companion object {
        private val unsafeFileCharsRegex = Regex("""[/\\:?*"<>|&#\u0000-\u001f]""")

        internal fun etagSidecarFile(file: File): File = File(file.parentFile, "${file.name}.etag")

        internal fun readETagFromSidecar(file: File): String? {
            val sidecar = etagSidecarFile(file)
            if (!sidecar.exists()) return null
            return runCatching {
                sidecar.readText(Charsets.UTF_8).trim().takeIf { it.isNotEmpty() }
            }.getOrNull()
        }

        internal fun writeETagToSidecar(file: File, etag: String?) {
            val sidecar = etagSidecarFile(file)
            val clean = etag?.trim().orEmpty()
            if (clean.isEmpty()) {
                runCatching { if (sidecar.exists()) sidecar.delete() }
                return
            }
            runCatching {
                sidecar.parentFile?.mkdirs()
                val tmp = File(sidecar.parentFile, "${sidecar.name}.${System.nanoTime()}.tmp")
                tmp.writeText(clean, Charsets.UTF_8)
                if (sidecar.exists()) sidecar.delete()
                if (!tmp.renameTo(sidecar)) {
                    tmp.copyTo(sidecar, overwrite = true)
                    tmp.delete()
                }
            }
        }

        /**
         * Returns true only when [raw] points to an explicit absolute path or remote URL
         * (e.g. `file:///Users/...`, `/Users/...`, `~/...`, `C:\...`, `https://...`),
         * and false for relative paths, bare filenames, or single-segment repo-root shortcuts
         * such as `/AGENTS.md` whose resolution depends on `cascadeId`.
         */
        internal fun isExplicitAbsoluteFileUri(raw: String): Boolean {
            var candidate = raw.trim()
            val lowerRaw = candidate.lowercase()
            if (lowerRaw.contains("/api/v1/files/raw") && candidate.contains("uri=")) {
                val query = candidate.substringAfter('?', "").substringBefore('#')
                val uriParam = query.split('&')
                    .firstOrNull { it.startsWith("uri=") }
                    ?.substringAfter("uri=")
                if (!uriParam.isNullOrBlank()) {
                    candidate = try {
                        java.net.URLDecoder.decode(uriParam.replace("+", "%2B"), "UTF-8")
                    } catch (_: Exception) {
                        uriParam
                    }
                }
            }
            candidate = LocalFileLinkRouter.stripTrailingLocalLocationSuffix(candidate)
            if (candidate.startsWith("MEDIA:", ignoreCase = true)) {
                candidate = candidate.substring(6).trim()
            }
            candidate = candidate.trim('`', '"', '\'', '(', ')', '[', ']', '<', '>')
            val lower = candidate.lowercase()
            if (lower.startsWith("http://") || lower.startsWith("https://")) {
                return true
            }
            if (lower.startsWith("file://~/") || candidate.startsWith("~/") || candidate.startsWith("~\\")) {
                return true
            }
            if (lower.startsWith("file://")) {
                candidate = candidate.substring(7)
            }
            if (candidate.length >= 3) {
                val c0 = candidate[0]
                val c1 = candidate[1]
                val c2 = candidate[2]
                if (((c0 in 'a'..'z') || (c0 in 'A'..'Z')) && c1 == ':' && (c2 == '/' || c2 == '\\')) {
                    return true
                }
                if (candidate.length >= 4 && (c0 == '/' || c0 == '\\') &&
                    ((c1 in 'a'..'z') || (c1 in 'A'..'Z')) && c2 == ':' && (candidate[3] == '/' || candidate[3] == '\\')
                ) {
                    return true
                }
            }
            if (candidate.startsWith("/")) {
                val segments = candidate.split('/').filter { it.isNotEmpty() }
                return segments.size >= 2
            }
            return false
        }

        /**
         * Builds a deterministic, filesystem-safe cache filename with a validated extension.
         * Prefers the real extension from [uri] over descriptive display text in [fileName],
         * preventing Markdown link titles like `面板 (relay_pool_dashboard.html)` or `v1.7 报告`
         * from corrupting the cached file's extension (e.g. `.html)`).
         */
        internal fun buildCacheFileName(uri: String, fileName: String, cascadeId: String? = null): String {
            val cleanUri = uri.trim()
            val scopeKey = if (!cascadeId.isNullOrBlank() && !cleanUri.contains(cascadeId)) {
                "${cascadeId}_$cleanUri"
            } else {
                cleanUri
            }
            val hash = sha256Prefix(scopeKey)
            val uriFileName = FileIconResolver.extractFileNameFromUri(cleanUri)
            val uriExt = FileIconResolver.extractSafeExtension(cleanUri)
            val fileExt = FileIconResolver.extractSafeExtension(fileName)
            val ext = uriExt.ifEmpty { fileExt }

            val trimmedName = fileName.trim()
            val candidateName = when {
                trimmedName.isEmpty() -> uriFileName
                uriExt.isNotEmpty() && !trimmedName.endsWith(".$uriExt", ignoreCase = true) && uriFileName.isNotEmpty() -> uriFileName
                else -> trimmedName
            }
            val rawBase = if (ext.isNotEmpty() && candidateName.endsWith(".$ext", ignoreCase = true)) {
                candidateName.dropLast(ext.length + 1)
            } else {
                candidateName
            }
            val base = rawBase
                .replace(unsafeFileCharsRegex, "_")
                .trim(' ', '.')
                .take(80)
                .ifBlank { "document" }

            return if (ext.isNotEmpty()) "${base}_$hash.$ext" else "${base}_$hash"
        }

        private fun sha256Prefix(input: String): String {
            val md = MessageDigest.getInstance("SHA-256")
            val digest = md.digest(input.toByteArray(Charsets.UTF_8))
            return digest.take(4).joinToString("") { "%02x".format(it) }
        }
    }
}
