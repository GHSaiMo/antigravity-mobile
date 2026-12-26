package com.antigravity.mobile.data.service

import android.content.ComponentCallbacks2
import android.content.Context
import android.util.Log
import android.util.LruCache
import com.antigravity.mobile.data.model.CachedChatSession
import com.antigravity.mobile.data.model.ConversationItem
import com.antigravity.mobile.data.model.TokenHistoryResponse
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import java.io.File
import java.util.concurrent.ConcurrentHashMap

/**
 * CacheManager manages persistent and in-memory caching for chat sessions and conversations,
 * aligning with iOS CacheManager architecture.
 */
class CacheManager(context: Context) {

    private val appContext = context.applicationContext
    private val ioScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    private val json = JsonConfig.instance

    // Lazily resolved on background IO calls so constructing CacheManager on the main thread
    // never triggers synchronous ContextImpl.getCacheDir() / File.mkdirs() disk I/O.
    private val cacheDir: File by lazy { File(appContext.cacheDir, "AntigravityCache") }
    private val mediaCacheDir: File by lazy { File(cacheDir, "media_cache") }
    private val mediaAliasFile: File by lazy { File(mediaCacheDir, "aliases.json") }
    private val mediaAliasMap = ConcurrentHashMap<String, String>()
    @Volatile
    private var mediaAliasesLoaded = false
    @Volatile
    private var storageNamespace: String = ""
    @Volatile
    private var memTokenHistory: TokenHistoryResponse? = null
    private val sessionsDir: File
        get() = sessionsDirFor(storageNamespace)

    private fun namespaceRootDirFor(namespace: String): File {
        val clean = sanitizeStorageNamespace(namespace)
        return if (clean.isEmpty()) cacheDir else File(File(cacheDir, "profiles"), clean)
    }

    private fun tokenHistoryFileFor(namespace: String): File =
        File(namespaceRootDirFor(namespace), "token_history.json")

    private fun sessionsDirFor(namespace: String): File {
        val clean = sanitizeStorageNamespace(namespace)
        return if (clean.isEmpty()) {
            File(cacheDir, "sessions")
        } else {
            File(File(File(cacheDir, "profiles"), clean), "sessions")
        }
    }

    fun switchStorageNamespace(namespace: String) {
        val clean = sanitizeStorageNamespace(namespace)
        if (storageNamespace == clean) return
        val previousNamespace = storageNamespace
        val snapshot = if (pendingWrites.isNotEmpty()) pendingWrites.entries.map { it.key to it.value } else emptyList()
        storageNamespace = clean
        memTokenHistory = null
        memSessions.evictAll()
        clearSessionTitleCache()
        pendingWrites.clear()
        if (snapshot.isNotEmpty()) {
            ioScope.launch {
                fileMutex.withLock {
                    val dir = sessionsDirFor(previousNamespace).apply { if (!exists()) mkdirs() }
                    for ((cascadeId, entry) in snapshot) {
                        if (!isValidCascadeId(cascadeId)) continue
                        try {
                            val targetDir = if (entry.namespace == previousNamespace) {
                                dir
                            } else {
                                sessionsDirFor(entry.namespace).apply { if (!exists()) mkdirs() }
                            }
                            writeSessionAtomically(targetDir, cascadeId, entry.session)
                        } catch (ce: CancellationException) {
                            throw ce
                        } catch (_: Exception) {}
                    }
                }
            }
        }
    }

    fun clearStorageForNamespace(namespace: String) {
        val clean = sanitizeStorageNamespace(namespace)
        if (clean == storageNamespace) {
            memTokenHistory = null
            memSessions.evictAll()
            clearSessionTitleCache()
            pendingWrites.clear()
        }
        ioScope.launch {
            fileMutex.withLock {
                try {
                    if (clean.isEmpty()) {
                        val targetDir = File(cacheDir, "sessions")
                        targetDir.listFiles()?.forEach { it.delete() }
                        tokenHistoryFileFor(clean).delete()
                        clearJsonCacheForNamespace(appContext, clean)
                    } else {
                        val profilesDir = File(cacheDir, "profiles")
                        val targetDir = resolveContainedChild(profilesDir, clean)
                        if (targetDir != null) {
                            targetDir.deleteRecursively()
                        }
                        clearJsonCacheForNamespace(appContext, clean)
                    }
                } catch (ce: CancellationException) {
                    throw ce
                } catch (e: Exception) {
                    Log.w(TAG, "Failed to clear storage for namespace '$clean': ${e.message}")
                }
            }
        }
    }

    fun containsCachedSession(cascadeId: String, namespace: String): Boolean {
        if (!isValidCascadeId(cascadeId)) return false
        val cleanNs = sanitizeStorageNamespace(namespace)
        if (cleanNs == storageNamespace) {
            if (memSessions.get(cascadeId) != null || pendingWrites[cascadeId]?.namespace == cleanNs) {
                return true
            }
        }
        val file = File(sessionsDirFor(cleanNs), "$cascadeId.json")
        return file.exists() && file.length() > 0L
    }

    fun flushPendingSessionWritesSync() {
        val entries = pendingWrites.entries.toList()
        if (entries.isEmpty()) return
        for ((cascadeId, entry) in entries) {
            if (!pendingWrites.remove(cascadeId, entry)) continue
            if (!isValidCascadeId(cascadeId)) continue
            try {
                val dir = sessionsDirFor(entry.namespace).apply { if (!exists()) mkdirs() }
                writeSessionAtomically(dir, cascadeId, entry.session)
            } catch (_: Exception) {}
        }
    }

    private fun writeSessionAtomically(dir: File, cascadeId: String, session: CachedChatSession) {
        val diskSession = trimmedForDiskPersistence(session)
        val dataStr = json.encodeToString(diskSession)
        val targetFile = File(dir, "$cascadeId.json")
        // Unique temp filename prevents collision when flushPendingSessionWritesSync runs
        // concurrently with an in-flight writePendingSession on Dispatchers.IO.
        val tempFile = File(dir, "$cascadeId.${java.util.UUID.randomUUID().toString().take(8)}.tmp")
        try {
            tempFile.writeText(dataStr, Charsets.UTF_8)
            if (tempFile.exists()) {
                if (!tempFile.renameTo(targetFile)) {
                    if (targetFile.exists()) targetFile.delete()
                    if (!tempFile.renameTo(targetFile)) {
                        targetFile.writeText(dataStr, Charsets.UTF_8)
                    }
                }
            }
        } finally {
            if (tempFile.exists()) {
                runCatching { tempFile.delete() }
            }
        }
    }

    private data class PendingSessionWrite(
        val namespace: String,
        val session: CachedChatSession
    )

    private val memSessions = LruCache<String, CachedChatSession>(MAX_MEM_SESSIONS)
    private val sessionTitleCacheLock = Any()
    private val sessionTitleCache = object : LinkedHashMap<String, String>(64, 0.75f, true) {
        override fun removeEldestEntry(eldest: MutableMap.MutableEntry<String, String>?): Boolean =
            size > MAX_TITLE_CACHE_ENTRIES
    }

    private fun getCachedTitle(cascadeId: String): String? =
        synchronized(sessionTitleCacheLock) { sessionTitleCache[cascadeId] }

    private fun putCachedTitle(cascadeId: String, title: String) {
        synchronized(sessionTitleCacheLock) { sessionTitleCache[cascadeId] = title }
    }

    private fun removeCachedTitle(cascadeId: String) {
        synchronized(sessionTitleCacheLock) { sessionTitleCache.remove(cascadeId) }
    }

    private fun clearSessionTitleCache() {
        synchronized(sessionTitleCacheLock) { sessionTitleCache.clear() }
    }

    internal fun sessionTitleCacheSize(): Int =
        synchronized(sessionTitleCacheLock) { sessionTitleCache.size }

    /**
     * Latest not-yet-written snapshot per session. The chat stream saves on every frame (several per
     * second while an agent runs); disk writes are coalesced to one per [SESSION_WRITE_INTERVAL_MS].
     */
    private val pendingWrites = ConcurrentHashMap<String, PendingSessionWrite>()

    /** Serialises session file operations so two writes never interleave on the same target file. */
    private val fileMutex = Mutex()

    private fun extractAndCacheTitle(session: CachedChatSession): String? {
        val cid = session.cascadeId
        if (!isValidCascadeId(cid)) return null
        val explicit = session.title?.trim()?.takeIf { it.isNotBlank() && it != "未命名会话" && it != "会话详情" }
        if (explicit != null) {
            putCachedTitle(cid, explicit)
            return explicit
        }
        val firstUserMsg = session.messages.firstOrNull { it.isUser }
        val prompt = firstUserMsg?.effectiveText?.trim()?.lines()?.firstOrNull { it.isNotBlank() }?.trim()
        if (!prompt.isNullOrBlank()) {
            val derived = if (prompt.length > 36) prompt.take(36) + "..." else prompt
            putCachedTitle(cid, derived)
            return derived
        }
        return null
    }

    /**
     * Persist chat session to memory immediately and to disk at most once per [SESSION_WRITE_INTERVAL_MS].
     */
    fun saveSession(session: CachedChatSession) {
        val cascadeId = session.cascadeId
        if (cascadeId.isBlank() || cascadeId.startsWith("local_draft_") || !isValidCascadeId(cascadeId)) return

        val ns = storageNamespace
        memSessions.put(cascadeId, session)
        extractAndCacheTitle(session)

        val alreadyScheduled = pendingWrites.put(cascadeId, PendingSessionWrite(ns, session)) != null
        if (!alreadyScheduled) {
            ioScope.launch {
                delay(SESSION_WRITE_INTERVAL_MS)
                writePendingSession(cascadeId)
            }
        }
    }

    /** Writes every pending session now (e.g. when the app leaves the foreground). */
    fun flushPendingSessionWrites() {
        val ids = pendingWrites.keys.toList()
        if (ids.isEmpty()) return
        ioScope.launch {
            ids.forEach { writePendingSession(it) }
        }
    }

    private fun trimmedForDiskPersistence(session: CachedChatSession): CachedChatSession =
        compactSessionForDiskPersistence(session)

    /** Persistent sent/viewed media cache keyed by attachmentId / URL / path (deduplicated 1x physical copy + alias index, rolling TTL + LRU cap). */
    private fun mediaKeyHash(key: String): String {
        val digest = java.security.MessageDigest.getInstance("SHA-256")
            .digest(key.trim().toByteArray(Charsets.UTF_8))
        return digest.joinToString("") { "%02x".format(it) }.take(32)
    }

    private fun ensureMediaAliasesLoaded() {
        if (mediaAliasesLoaded) return
        synchronized(mediaAliasMap) {
            if (mediaAliasesLoaded) return
            try {
                if (mediaAliasFile.isFile) {
                    val obj = org.json.JSONObject(mediaAliasFile.readText(Charsets.UTF_8))
                    val iter = obj.keys()
                    while (iter.hasNext()) {
                        val k = iter.next()
                        val v = obj.optString(k, "").trim()
                        if (k.isNotBlank() && v.isNotBlank()) mediaAliasMap[k] = v
                    }
                }
            } catch (_: Exception) {}
            mediaAliasesLoaded = true
        }
    }

    private fun persistMediaAliasesLocked() {
        try {
            if (!mediaCacheDir.exists()) mediaCacheDir.mkdirs()
            val obj = org.json.JSONObject()
            for ((k, v) in mediaAliasMap) {
                obj.put(k, v)
            }
            val tmp = File(mediaCacheDir, "aliases.json.tmp")
            tmp.writeText(obj.toString(), Charsets.UTF_8)
            if (tmp.exists()) {
                if (mediaAliasFile.exists()) mediaAliasFile.delete()
                tmp.renameTo(mediaAliasFile)
            }
        } catch (_: Exception) {}
    }

    fun getCachedMediaFile(key: String, extHint: String? = null): File? {
        if (key.isBlank()) return null
        ensureMediaAliasesLoaded()
        val hash = mediaKeyHash(key)
        mediaAliasMap[hash]?.let { targetName ->
            val aliased = resolveContainedChild(mediaCacheDir, targetName)
            if (aliased != null && aliased.isFile && aliased.length() > 0L) {
                aliased.setLastModified(System.currentTimeMillis())
                return aliased
            } else {
                mediaAliasMap.remove(hash)
            }
        }
        val cleanExt = sanitizeMediaExtOrNull(extHint)
        if (cleanExt != null) {
            val exact = resolveContainedChild(mediaCacheDir, "$hash.$cleanExt")
            if (exact != null && exact.isFile && exact.length() > 0L) {
                exact.setLastModified(System.currentTimeMillis())
                return exact
            }
        }
        val match = mediaCacheDir.listFiles { f -> f.isFile && f.name.startsWith("$hash.") }?.firstOrNull()
        if (match != null && match.length() > 0L) {
            match.setLastModified(System.currentTimeMillis())
            return match
        }
        return null
    }

    fun storeMediaFile(source: File, keys: List<String>, extHint: String? = null) {
        if (!source.isFile || source.length() <= 0L) return
        val validKeys = keys.map { it.trim() }.filter { it.isNotEmpty() }.distinct()
        if (validKeys.isEmpty()) return
        val ext = sanitizeMediaExt(extHint ?: source.extension)
        ioScope.launch {
            storeMediaFileSync(source, validKeys, ext)
        }
    }

    suspend fun storeMediaFileSync(source: File, keys: List<String>, extHint: String? = null): File? {
        if (!source.isFile || source.length() <= 0L) return null
        val validKeys = keys.map { it.trim() }.filter { it.isNotEmpty() }.distinct()
        if (validKeys.isEmpty()) return null
        val ext = sanitizeMediaExt(extHint ?: source.extension)
        return fileMutex.withLock {
            try {
                ensureMediaAliasesLoaded()
                if (!mediaCacheDir.exists()) mediaCacheDir.mkdirs()
                val primaryHash = mediaKeyHash(validKeys.first())
                val primaryName = "$primaryHash.$ext"
                val dest = resolveContainedChild(mediaCacheDir, primaryName) ?: return@withLock null
                val now = System.currentTimeMillis()
                if (source.canonicalPath != dest.canonicalPath && (!dest.exists() || dest.length() != source.length())) {
                    val tmp = resolveContainedChild(mediaCacheDir, "$primaryName.tmp") ?: return@withLock null
                    source.copyTo(tmp, overwrite = true)
                    if (dest.exists()) dest.delete()
                    tmp.renameTo(dest)
                }
                dest.setLastModified(now)
                for (k in validKeys) {
                    mediaAliasMap[mediaKeyHash(k)] = primaryName
                }
                persistMediaAliasesLocked()
                enforceMediaCacheCapLocked(maxMediaMB = PreferencesManager.shared(appContext).mediaCacheMaxMB)
                dest
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                Log.w(TAG, "storeMediaFile failed: ${e.message}")
                null
            }
        }
    }

    fun storeMediaBytes(bytes: ByteArray, keys: List<String>, extHint: String = "bin") {
        if (bytes.isEmpty()) return
        val validKeys = keys.map { it.trim() }.filter { it.isNotEmpty() }.distinct()
        if (validKeys.isEmpty()) return
        val ext = sanitizeMediaExt(extHint)
        ioScope.launch {
            fileMutex.withLock {
                try {
                    ensureMediaAliasesLoaded()
                    if (!mediaCacheDir.exists()) mediaCacheDir.mkdirs()
                    val primaryHash = mediaKeyHash(validKeys.first())
                    val primaryName = "$primaryHash.$ext"
                    val dest = resolveContainedChild(mediaCacheDir, primaryName) ?: return@withLock
                    val tmp = resolveContainedChild(mediaCacheDir, "$primaryName.tmp") ?: return@withLock
                    tmp.writeBytes(bytes)
                    if (dest.exists()) dest.delete()
                    tmp.renameTo(dest)
                    dest.setLastModified(System.currentTimeMillis())
                    for (k in validKeys) {
                        mediaAliasMap[mediaKeyHash(k)] = primaryName
                    }
                    persistMediaAliasesLocked()
                    enforceMediaCacheCapLocked(maxMediaMB = PreferencesManager.shared(appContext).mediaCacheMaxMB)
                } catch (e: Exception) {
                    Log.w(TAG, "storeMediaBytes failed: ${e.message}")
                }
            }
        }
    }

    private fun enforceMediaCacheCapLocked(maxMediaMB: Int) {
        val maxBytes = maxMediaMB.coerceIn(100, 4096).toLong() * 1024L * 1024L
        val mediaFiles = mediaCacheDir.listFiles { f -> f.isFile && f.name != "aliases.json" && !f.name.endsWith(".tmp") }?.toMutableList() ?: return
        var total = mediaFiles.sumOf { it.length() }
        if (total <= maxBytes) return
        mediaFiles.sortBy { it.lastModified() }
        val deletedNames = HashSet<String>()
        for (f in mediaFiles) {
            if (total <= maxBytes) break
            val sz = f.length()
            if (f.delete()) {
                total -= sz
                deletedNames.add(f.name)
            }
        }
        if (deletedNames.isNotEmpty()) {
            mediaAliasMap.entries.removeIf { deletedNames.contains(it.value) }
            persistMediaAliasesLocked()
        }
    }

    fun totalLocalCacheBytes(): Long {
        var total = 0L
        fun sumDir(dir: File?) {
            if (dir == null || !dir.exists()) return
            dir.listFiles()?.forEach { f ->
                if (f.isDirectory) sumDir(f) else total += f.length()
            }
        }
        sumDir(cacheDir)
        return total
    }

    fun pruneRollingCaches(retentionDays: Int = 2, maxMediaMB: Int = 1024) {
        val days = retentionDays.coerceIn(1, 30)
        val maxBytes = maxMediaMB.coerceIn(100, 4096).toLong() * 1024L * 1024L
        val cutoffMs = System.currentTimeMillis() - days.toLong() * 24L * 3600L * 1000L
        ioScope.launch {
            fileMutex.withLock {
                try {
                    // 1. Time-based rolling expiration for on-disk sessions across all namespaces
                    val sessionFiles = mutableListOf<File>()
                    fun collectSessions(dir: File) {
                        dir.listFiles()?.forEach { f ->
                            if (f.isDirectory) {
                                if (f.name != "media_cache") collectSessions(f)
                            } else if (f.name.endsWith(".json")) {
                                sessionFiles.add(f)
                            }
                        }
                    }
                    collectSessions(cacheDir)
                    for (f in sessionFiles) {
                        if (f.lastModified() in 1 until cutoffMs) {
                            f.delete()
                        }
                    }

                    // 2. Time + LRU size cap for persistent sent/viewed media cache
                    ensureMediaAliasesLoaded()
                    val mediaFiles = mediaCacheDir.listFiles { f -> f.isFile && f.name != "aliases.json" && !f.name.endsWith(".tmp") }?.toMutableList() ?: mutableListOf()
                    var mediaBytes = 0L
                    val remaining = mutableListOf<File>()
                    val deletedNames = HashSet<String>()
                    for (f in mediaFiles) {
                        if (f.lastModified() in 1 until cutoffMs) {
                            if (f.delete()) deletedNames.add(f.name)
                        } else {
                            remaining.add(f)
                            mediaBytes += f.length()
                        }
                    }
                    if (mediaBytes > maxBytes) {
                        remaining.sortBy { it.lastModified() }
                        for (f in remaining) {
                            if (mediaBytes <= maxBytes) break
                            val sz = f.length()
                            if (f.delete()) {
                                mediaBytes -= sz
                                deletedNames.add(f.name)
                            }
                        }
                    }
                    if (deletedNames.isNotEmpty()) {
                        mediaAliasMap.entries.removeIf { deletedNames.contains(it.value) }
                        persistMediaAliasesLocked()
                    }

                    // 3. Time-based expiration for auxiliary preview/recording temp caches
                    for (auxName in listOf("wechat_entries", "wechat_zips", "audio_records", "images")) {
                        val auxDir = File(appContext.cacheDir, auxName)
                        if (auxDir.isDirectory) {
                            auxDir.listFiles()?.forEach { f ->
                                if (f.isFile && f.lastModified() in 1 until cutoffMs) {
                                    f.delete()
                                }
                            }
                        }
                    }
                } catch (ce: CancellationException) {
                    throw ce
                } catch (e: Exception) {
                    Log.w(TAG, "pruneRollingCaches failed: ${e.message}")
                }
            }
        }
    }

    private suspend fun writePendingSession(cascadeId: String) {
        if (!isValidCascadeId(cascadeId)) {
            pendingWrites.remove(cascadeId)
            return
        }
        fileMutex.withLock {
            val entry = pendingWrites.remove(cascadeId) ?: return
            try {
                val dir = sessionsDirFor(entry.namespace).apply { if (!exists()) mkdirs() }
                writeSessionAtomically(dir, cascadeId, entry.session)
                pruneSessionFiles(dir)
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                Log.w(TAG, "Failed to persist session $cascadeId to disk: ${e.message}")
            }
        }
    }

    /**
     * Bound on-disk session cache growth: keep only the most recently written sessions.
     * filesDir is never reclaimed by the OS, so without this the cache grows forever.
     */
    private fun pruneSessionFiles(dir: File = sessionsDir) {
        val files = dir.listFiles { f -> f.isFile && f.name.endsWith(".json") } ?: return
        if (files.size <= MAX_CACHED_SESSIONS) return
        files.sortedBy { it.lastModified() }
            .take(files.size - MAX_CACHED_SESSIONS)
            .forEach { it.delete() }
    }

    /**
     * Non-blocking memory-only lookup for hot/prewarmed sessions (never touches disk).
     */
    fun getMemoryCachedSession(cascadeId: String): CachedChatSession? {
        if (cascadeId.isBlank() || cascadeId.startsWith("local_draft_") || !isValidCascadeId(cascadeId)) return null
        memSessions.get(cascadeId)?.let { return it }
        val pending = pendingWrites[cascadeId]
        return if (pending != null && pending.namespace == storageNamespace) pending.session else null
    }

    /**
     * Load session from memory cache or disk.
     * Returns null if no cache is found.
     */
    fun loadSession(cascadeId: String): CachedChatSession? {
        if (cascadeId.isBlank() || cascadeId.startsWith("local_draft_") || !isValidCascadeId(cascadeId)) return null

        val expectedNs = storageNamespace
        // 1. Memory cache hit
        memSessions.get(cascadeId)?.let { return it }
        pendingWrites[cascadeId]?.takeIf { it.namespace == expectedNs }?.let { return it.session }

        // 2. Disk cache lookup
        return try {
            val file = File(sessionsDirFor(expectedNs), "$cascadeId.json")
            if (file.exists() && file.length() > 0) {
                if (file.length() > MAX_LOADABLE_DISK_SESSION_BYTES) {
                    Log.w(TAG, "Skipping oversized session cache $cascadeId (${file.length()} bytes)")
                    runCatching { file.delete() }
                    return null
                }
                val content = file.readText(Charsets.UTF_8)
                val session = json.decodeFromString<CachedChatSession>(content)
                if (storageNamespace == expectedNs) {
                    memSessions.put(cascadeId, session)
                    extractAndCacheTitle(session)
                }
                session
            } else {
                null
            }
        } catch (e: Exception) {
            Log.w(TAG, "Failed to load session $cascadeId from disk: ${e.message}")
            null
        }
    }

    /**
     * Prewarm session caches into memory asynchronously.
     * Aligns with iOS prewarmSessions(for:).
     */
    fun prewarmSessions(cascadeIds: List<String>) {
        if (cascadeIds.isEmpty()) return
        val expectedNs = storageNamespace
        val targetDir = sessionsDirFor(expectedNs)
        ioScope.launch {
            for (cid in cascadeIds.take(MAX_MEM_SESSIONS)) {
                if (storageNamespace != expectedNs) break
                if (cid.isBlank() || cid.startsWith("local_draft_") || !isValidCascadeId(cid)) continue
                if (memSessions.get(cid) != null) continue

                try {
                    val file = File(targetDir, "$cid.json")
                    if (file.exists() && file.length() > 0) {
                        if (file.length() > MAX_LOADABLE_DISK_SESSION_BYTES) {
                            Log.w(TAG, "Skipping oversized prewarm session $cid (${file.length()} bytes)")
                            runCatching { file.delete() }
                            continue
                        }
                        val content = file.readText(Charsets.UTF_8)
                        val session = json.decodeFromString<CachedChatSession>(content)
                        if (storageNamespace != expectedNs) break
                        memSessions.put(cid, session)
                        extractAndCacheTitle(session)
                    }
                } catch (ce: CancellationException) {
                    throw ce
                } catch (e: Exception) {
                    Log.w(TAG, "Prewarm failed for session $cid: ${e.message}")
                }
            }
        }
    }

    /**
     * Delete session from memory and disk.
     */
    fun deleteSession(cascadeId: String) {
        if (cascadeId.isBlank() || !isValidCascadeId(cascadeId)) return
        val expectedNs = storageNamespace
        val targetDir = sessionsDirFor(expectedNs)
        memSessions.remove(cascadeId)
        removeCachedTitle(cascadeId)
        pendingWrites.remove(cascadeId)

        ioScope.launch {
            fileMutex.withLock {
                try {
                    val file = File(targetDir, "$cascadeId.json")
                    if (file.exists()) {
                        file.delete()
                    }
                    val tmpFile = File(targetDir, "$cascadeId.json.tmp")
                    if (tmpFile.exists()) {
                        tmpFile.delete()
                    }
                } catch (ce: CancellationException) {
                    throw ce
                } catch (e: Exception) {
                    Log.w(TAG, "Failed to delete session file $cascadeId: ${e.message}")
                }
            }
        }
    }

    /**
     * Update session title in cached session if present.
     */
    fun updateSessionTitle(cascadeId: String, newTitle: String) {
        val trimmed = newTitle.trim()
        if (cascadeId.isBlank() || trimmed.isBlank() || trimmed == "未命名会话") return

        val existing = memSessions.get(cascadeId) ?: loadSession(cascadeId)
        if (existing != null && existing.title != trimmed) {
            val updated = existing.copy(title = trimmed)
            saveSession(updated)
        }
    }

    /**
     * Heal conversation title from memory-cached title/session, or load on calling IO thread without blocking Main.
     */
    fun healConversationTitleIfNeeded(item: ConversationItem): ConversationItem {
        val t = item.title.trim()
        if (t.isNotEmpty() && t != "未命名会话" && t != "会话详情") return item
        if (!isValidCascadeId(item.id)) return item

        getCachedTitle(item.id)?.let { cachedTitle ->
            return item.copy(title = cachedTitle)
        }
        memSessions.get(item.id)?.let { memSession ->
            extractAndCacheTitle(memSession)?.let { return item.copy(title = it) }
            return item
        }
        if (android.os.Looper.myLooper() == android.os.Looper.getMainLooper()) {
            // Never perform synchronous JSON disk reads on Main thread; prewarm in background for next refresh.
            prewarmSessions(listOf(item.id))
            return item
        }

        val session = loadSession(item.id) ?: return item
        val derived = extractAndCacheTitle(session)
        return if (!derived.isNullOrBlank()) item.copy(title = derived) else item
    }

    fun saveTokenHistory(history: TokenHistoryResponse) {
        val ns = storageNamespace
        memTokenHistory = history
        ioScope.launch {
            fileMutex.withLock {
                try {
                    val file = tokenHistoryFileFor(ns)
                    file.parentFile?.let { if (!it.exists()) it.mkdirs() }
                    val payload = json.encodeToString(history)
                    val temp = File(file.parentFile, "${file.name}.tmp")
                    temp.writeText(payload, Charsets.UTF_8)
                    if (temp.exists()) {
                        if (file.exists()) file.delete()
                        temp.renameTo(file)
                    }
                } catch (ce: CancellationException) {
                    throw ce
                } catch (e: Exception) {
                    Log.w(TAG, "Failed to save token history cache: ${e.message}")
                }
            }
        }
    }

    fun loadTokenHistory(): TokenHistoryResponse? {
        memTokenHistory?.let { return it }
        val ns = storageNamespace
        return try {
            val file = tokenHistoryFileFor(ns)
            if (!file.exists() || file.length() == 0L) return null
            val decoded = json.decodeFromString<TokenHistoryResponse>(file.readText(Charsets.UTF_8))
            if (ns == storageNamespace) {
                memTokenHistory = decoded
            }
            decoded
        } catch (e: Exception) {
            Log.w(TAG, "Failed to load token history cache: ${e.message}")
            null
        }
    }

    /**
     * Clear all cached sessions from memory and disk.
     */
    fun clearAllSessions() {
        val targetSessionsDir = sessionsDir
        memTokenHistory = null
        memSessions.evictAll()
        clearSessionTitleCache()
        pendingWrites.clear()
        com.antigravity.mobile.ui.viewmodel.ChatScrollBookmarkStore.clearAll()
        ioScope.launch {
            fileMutex.withLock {
                try {
                    targetSessionsDir.listFiles()?.forEach { it.delete() }
                    mediaCacheDir.listFiles()?.forEach { it.delete() }
                    mediaAliasMap.clear()
                } catch (ce: CancellationException) {
                    throw ce
                } catch (e: Exception) {
                    Log.w(TAG, "Failed to clear sessions directory: ${e.message}")
                }
            }
        }
    }

    fun trimMemory(level: Int) {
        @Suppress("DEPRECATION")
        when {
            level >= ComponentCallbacks2.TRIM_MEMORY_COMPLETE ||
                level == ComponentCallbacks2.TRIM_MEMORY_RUNNING_CRITICAL -> {
                memSessions.evictAll()
                clearSessionTitleCache()
            }
            level >= ComponentCallbacks2.TRIM_MEMORY_BACKGROUND ||
                level >= ComponentCallbacks2.TRIM_MEMORY_RUNNING_LOW -> memSessions.trimToSize(6)
        }
    }

    companion object {
        private const val TAG = "CacheManager"
        private const val MAX_MEM_SESSIONS = 24
        internal const val MAX_TITLE_CACHE_ENTRIES = 512
        private const val MAX_CACHED_SESSIONS = 200
        internal const val MAX_DISK_CACHED_MESSAGES = 10_000
        internal const val MAX_DISK_SESSION_BYTES = 6L * 1024L * 1024L
        internal const val MAX_LOADABLE_DISK_SESSION_BYTES = 24L * 1024L * 1024L
        internal const val MAX_DISK_TOOL_DETAILS_PER_MESSAGE = 120
        internal const val MAX_DISK_TOOL_NAMES_PER_MESSAGE = 120
        internal const val MAX_DISK_THINKING_BLOCKS_PER_MESSAGE = 60
        internal const val MAX_DISK_THINKING_BYTES = 32 * 1024
        internal const val MAX_DISK_THINKING_DUP_BYTES = 8 * 1024
        private const val SESSION_WRITE_INTERVAL_MS = 1500L

        private fun isPriorityToolStatus(status: String): Boolean {
            return when (status.trim().lowercase()) {
                "running", "waiting", "error" -> true
                else -> false
            }
        }

        private fun selectPriorityAndTailToolDetails(
            details: List<com.antigravity.mobile.data.model.ToolDetailItem>,
            limit: Int
        ): List<com.antigravity.mobile.data.model.ToolDetailItem> {
            if (details.size <= limit) return details
            val keep = BooleanArray(details.size)
            var kept = 0
            val maxPriority = maxOf(1, limit / 4)
            var idx = details.size - 1
            while (idx >= 0 && kept < maxPriority) {
                if (isPriorityToolStatus(details[idx].status)) {
                    keep[idx] = true
                    kept++
                }
                idx--
            }
            idx = details.size - 1
            while (idx >= 0 && kept < limit) {
                if (!keep[idx]) {
                    keep[idx] = true
                    kept++
                }
                idx--
            }
            val out = ArrayList<com.antigravity.mobile.data.model.ToolDetailItem>(kept)
            for (i in details.indices) {
                if (keep[i]) out.add(details[i])
            }
            return out
        }

        private fun tailTruncateChars(s: String, maxChars: Int): String {
            if (s.length <= maxChars) return s
            val prefix = "…\n"
            val keepLen = maxOf(0, maxChars - prefix.length)
            var start = maxOf(0, s.length - keepLen)
            if (start < s.length && Character.isLowSurrogate(s[start])) {
                start++
            }
            return prefix + s.substring(start)
        }

        private fun estimatedDiskBytes(msg: com.antigravity.mobile.data.model.GatewayMessageItem): Long {
            var total = 256L + msg.id.length + msg.text.length + msg.content.length +
                (msg.thinking?.length ?: 0)
            msg.toolNames?.forEach { total += it.length + 4 }
            msg.media?.forEach { total += it.length + 4 }
            msg.imageUrls?.forEach { total += it.length + 4 }
            msg.toolDetails?.forEach { td ->
                total += 160L + td.name.length + td.summary.length + td.detail.length +
                    (td.title?.length ?: 0) + (td.command?.length ?: 0) +
                    (td.output?.length ?: 0) + (td.markdown?.length ?: 0) +
                    (td.errorText?.length ?: 0)
            }
            msg.thinkingBlocks?.forEach { tb ->
                total += 72L + tb.text.length
            }
            msg.workflow?.let { wf ->
                total += 256L + (wf.script?.length ?: 0) + (wf.output?.length ?: 0) + (wf.resultJson?.length ?: 0)
            }
            return total
        }

        private fun messageNeedsDiskCompaction(msg: com.antigravity.mobile.data.model.GatewayMessageItem): Boolean {
            if ((msg.toolDetails?.size ?: 0) > MAX_DISK_TOOL_DETAILS_PER_MESSAGE) return true
            if ((msg.toolNames?.size ?: 0) > MAX_DISK_TOOL_NAMES_PER_MESSAGE) return true
            if ((msg.thinkingBlocks?.size ?: 0) > MAX_DISK_THINKING_BLOCKS_PER_MESSAGE) return true
            val thinkingLen = msg.thinking?.length ?: 0
            if (!msg.thinkingBlocks.isNullOrEmpty() && thinkingLen > MAX_DISK_THINKING_DUP_BYTES) return true
            if (thinkingLen > MAX_DISK_THINKING_BYTES) return true
            if (!msg.imageUrls.isNullOrEmpty() && !msg.media.isNullOrEmpty()) return true
            return false
        }

        private fun compactMessageForDisk(
            msg: com.antigravity.mobile.data.model.GatewayMessageItem
        ): com.antigravity.mobile.data.model.GatewayMessageItem {
            if (!messageNeedsDiskCompaction(msg)) return msg
            val preservedCount = maxOf(
                msg.toolCount ?: 0,
                maxOf(msg.toolDetails?.size ?: 0, msg.toolNames?.size ?: 0)
            )
            val compactedDetails = msg.toolDetails?.let {
                selectPriorityAndTailToolDetails(it, MAX_DISK_TOOL_DETAILS_PER_MESSAGE)
            }
            val compactedNames = msg.toolNames?.let {
                if (it.size > MAX_DISK_TOOL_NAMES_PER_MESSAGE) it.takeLast(MAX_DISK_TOOL_NAMES_PER_MESSAGE) else it
            }
            val compactedBlocks = msg.thinkingBlocks?.let {
                if (it.size > MAX_DISK_THINKING_BLOCKS_PER_MESSAGE) it.takeLast(MAX_DISK_THINKING_BLOCKS_PER_MESSAGE) else it
            }
            val compactedThinking = msg.thinking?.let { t ->
                val cap = if (!compactedBlocks.isNullOrEmpty()) MAX_DISK_THINKING_DUP_BYTES else MAX_DISK_THINKING_BYTES
                if (t.length > cap) tailTruncateChars(t, cap) else t
            }
            val compactedMedia = if (!msg.imageUrls.isNullOrEmpty()) null else msg.media
            return msg.copy(
                toolCount = if (preservedCount > 0) preservedCount else msg.toolCount,
                toolNames = compactedNames,
                toolDetails = compactedDetails,
                thinkingBlocks = compactedBlocks,
                thinking = compactedThinking,
                media = compactedMedia
            )
        }

        internal fun compactSessionForDiskPersistence(session: CachedChatSession): CachedChatSession {
            var needsWork = session.messages.size > MAX_DISK_CACHED_MESSAGES
            var estimatedTotal = 0L
            for (msg in session.messages) {
                estimatedTotal += estimatedDiskBytes(msg)
                if (!needsWork && messageNeedsDiskCompaction(msg)) {
                    needsWork = true
                }
            }
            if (!needsWork && estimatedTotal <= MAX_DISK_SESSION_BYTES) {
                return session
            }

            var dropped = 0
            val working = if (session.messages.size > MAX_DISK_CACHED_MESSAGES) {
                dropped = session.messages.size - MAX_DISK_CACHED_MESSAGES
                session.messages.takeLast(MAX_DISK_CACHED_MESSAGES).toMutableList()
            } else {
                session.messages.toMutableList()
            }

            val sizes = LongArray(working.size)
            var totalBytes = 0L
            for (i in working.indices) {
                working[i] = compactMessageForDisk(working[i])
                val sz = estimatedDiskBytes(working[i])
                sizes[i] = sz
                totalBytes += sz
            }

            var trimStart = 0
            if (totalBytes > MAX_DISK_SESSION_BYTES && working.size > 1) {
                while (trimStart < working.size - 1 && totalBytes > MAX_DISK_SESSION_BYTES) {
                    totalBytes -= sizes[trimStart]
                    trimStart++
                }
            }
            val finalMessages = if (trimStart > 0) {
                dropped += trimStart
                working.subList(trimStart, working.size).toList()
            } else {
                working.toList()
            }

            val adjustedOffset = if (dropped > 0) maxOf(0, session.nextOffset) + dropped else session.nextOffset
            val adjustedHasMore = if (dropped > 0) true else session.hasMore
            return session.copy(
                hasMore = adjustedHasMore,
                nextOffset = adjustedOffset,
                messages = finalMessages
            )
        }
        private val SAFE_CASCADE_ID_REGEX = Regex("^(?:local_draft_|draft_)?[A-Za-z0-9][A-Za-z0-9_-]{0,127}$")
        private val SAFE_STORAGE_NAMESPACE_REGEX = Regex("^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$")
        private val SAFE_MEDIA_EXT_REGEX = Regex("^[a-z0-9]{1,16}$")

        @Volatile
        private var sharedInstance: CacheManager? = null

        fun shared(context: Context): CacheManager {
            return sharedInstance ?: synchronized(this) {
                sharedInstance ?: CacheManager(context.applicationContext).also { sharedInstance = it }
            }
        }

        fun isValidCascadeId(id: String?): Boolean {
            if (id.isNullOrBlank()) return false
            return SAFE_CASCADE_ID_REGEX.matches(id)
        }

        /**
         * Normalizes an untrusted storage namespace (such as a server-supplied `gateway_id`) into
         * a strictly flat, filesystem-safe single path segment under `profiles/`.
         * Blank inputs preserve the legacy root namespace `""`. Valid `[A-Za-z0-9][A-Za-z0-9_-]{0,63}`
         * IDs pass through unchanged; any traversal or special characters are hashed deterministically.
         */
        internal fun sanitizeStorageNamespace(raw: String?): String {
            val trimmed = raw?.trim().orEmpty()
            if (trimmed.isEmpty()) return ""
            if (SAFE_STORAGE_NAMESPACE_REGEX.matches(trimmed) && !trimmed.equals("profiles", ignoreCase = true)) {
                return trimmed
            }
            val digest = java.security.MessageDigest.getInstance("SHA-256")
                .digest(trimmed.toByteArray(Charsets.UTF_8))
                .joinToString("") { "%02x".format(it) }
                .take(20)
            return "gw_$digest"
        }

        internal fun sanitizeMediaExtOrNull(raw: String?): String? {
            val cleaned = raw?.trim()?.trimStart('.')?.lowercase().orEmpty()
            return cleaned.takeIf { SAFE_MEDIA_EXT_REGEX.matches(it) }
        }

        internal fun sanitizeMediaExt(raw: String?): String =
            sanitizeMediaExtOrNull(raw) ?: "bin"

        internal fun resolveContainedChild(parentDir: File, childName: String): File? {
            val trimmed = childName.trim()
            if (trimmed.isEmpty() ||
                trimmed == "." ||
                trimmed == ".." ||
                trimmed.contains('/') ||
                trimmed.contains('\\') ||
                trimmed.any { it.isISOControl() }
            ) {
                return null
            }
            return runCatching {
                val parentCanon = parentDir.canonicalFile
                val candidate = File(parentCanon, trimmed).canonicalFile
                if (candidate.parentFile == parentCanon) candidate else null
            }.getOrNull()
        }

        internal fun jsonCacheDirFor(appContext: Context, namespace: String): File {
            val root = File(appContext.cacheDir, "AntigravityCache")
            val clean = sanitizeStorageNamespace(namespace)
            val nsRoot = if (clean.isEmpty()) root else File(File(root, "profiles"), clean)
            return File(nsRoot, "json_cache")
        }

        internal fun readJsonCacheFile(appContext: Context, namespace: String, name: String): String? {
            return try {
                val file = File(jsonCacheDirFor(appContext, namespace), "$name.json")
                if (!file.isFile) return null
                file.readText(Charsets.UTF_8)
            } catch (e: Exception) {
                Log.w(TAG, "Failed to read json cache '$name': ${e.message}")
                null
            }
        }

        internal fun writeJsonCacheFile(appContext: Context, namespace: String, name: String, value: String?): Boolean {
            return try {
                val dir = jsonCacheDirFor(appContext, namespace)
                val target = File(dir, "$name.json")
                if (value == null) {
                    if (target.exists()) target.delete()
                    return true
                }
                if (!dir.exists()) dir.mkdirs()
                val tmp = File(dir, "$name.json.tmp")
                tmp.writeText(value, Charsets.UTF_8)
                if (tmp.exists()) {
                    if (target.exists()) target.delete()
                    if (!tmp.renameTo(target)) {
                        target.writeText(value, Charsets.UTF_8)
                        tmp.delete()
                    }
                }
                true
            } catch (e: Exception) {
                Log.w(TAG, "Failed to write json cache '$name': ${e.message}")
                false
            }
        }

        internal fun clearJsonCacheForNamespace(appContext: Context, namespace: String) {
            try {
                jsonCacheDirFor(appContext, namespace).deleteRecursively()
            } catch (e: Exception) {
                Log.w(TAG, "Failed to clear json cache for '$namespace': ${e.message}")
            }
        }
    }
}
