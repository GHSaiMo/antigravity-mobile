package com.antigravity.mobile.data.service

import com.antigravity.mobile.data.model.ModelDefaults
import com.antigravity.mobile.ui.util.loc
import android.content.Context
import android.content.SharedPreferences
import android.util.Log
import androidx.security.crypto.EncryptedSharedPreferences
import androidx.security.crypto.MasterKey
import com.antigravity.mobile.data.model.ConversationItem
import com.antigravity.mobile.data.model.LocalDraftSession
import com.antigravity.mobile.data.model.McpServerState
import com.antigravity.mobile.data.model.ModelsResponse
import com.antigravity.mobile.data.model.ProjectItem
import com.antigravity.mobile.data.model.SkillInfo
import com.antigravity.mobile.data.model.QuotaBucketKind
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json

import com.antigravity.mobile.data.service.PreferencesManager.Companion.CachedSecret
import com.antigravity.mobile.data.service.PreferencesManager.Companion.normalizeUrl
import com.antigravity.mobile.data.service.PreferencesManager.Companion.bodyScaleFactor
import com.antigravity.mobile.data.service.PreferencesManager.Companion.codeScaleFactor
import com.antigravity.mobile.data.service.PreferencesManager.Companion.sharedInstance
import com.antigravity.mobile.data.service.PreferencesManager.Companion.shared
import com.antigravity.mobile.data.service.PreferencesManager.Companion.SECURE_PREFS_NAME
import com.antigravity.mobile.data.service.PreferencesManager.Companion.isKeystoreOrAeadCorruption
import com.antigravity.mobile.data.service.PreferencesManager.Companion.createEncryptedPrefs
import com.antigravity.mobile.data.service.PreferencesManager.Companion.securePrefsInitLock
import com.antigravity.mobile.data.service.PreferencesManager.Companion.openSecurePrefs
import com.antigravity.mobile.data.service.PreferencesManager.Companion.memDeletedConversations
import com.antigravity.mobile.data.service.PreferencesManager.Companion.memMcpServers
import com.antigravity.mobile.data.service.PreferencesManager.Companion.memSkills
import com.antigravity.mobile.data.service.PreferencesManager.Companion.DRAFT_TEXT_FLUSH_DEBOUNCE_MS
import com.antigravity.mobile.data.service.PreferencesManager.Companion.JSON_CACHE_NULL_SENTINEL
import com.antigravity.mobile.data.service.PreferencesManager.Companion.JSON_CACHE_CONVERSATIONS
import com.antigravity.mobile.data.service.PreferencesManager.Companion.JSON_CACHE_PROJECTS
import com.antigravity.mobile.data.service.PreferencesManager.Companion.JSON_CACHE_MCP_SERVERS
import com.antigravity.mobile.data.service.PreferencesManager.Companion.JSON_CACHE_SKILLS
import com.antigravity.mobile.data.service.PreferencesManager.Companion.JSON_CACHE_MODEL_CATALOG
import com.antigravity.mobile.data.service.PreferencesManager.Companion.ALL_MIGRATED_JSON_CACHES
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_GATEWAY_PLATFORM
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_GATEWAY_URL
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_PRIMARY_CLOUD_URL
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_DEVICE_TOKEN
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_DEVICE_ID
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_E2EE_KEY_B64
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_CF_ACCESS_CLIENT_ID
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_CF_ACCESS_CLIENT_SECRET
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_THEME_MODE
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_APP_LANGUAGE
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_SHARE_CARD_SKIN_ID
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_DISPLAY_CURRENCY
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_TOKEN_HISTORY_CHART_TYPE
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_FONT_SIZE_SCALE
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_KNOWLEDGE_MODE
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_COMPACT_COLLAPSE_TOOLS
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_COMPACT_COLLAPSE_TASKS
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_COMPACT_HIDE_HEALTHY_CONTEXT
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_SHOW_TOOL_DETAILS
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_SHOW_RUNNING_TASKS_EXPANDED
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_SHOW_ALWAYS_CONTEXT_METER
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_DISPLAY_OPTIONS_MIGRATED_V1
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_TASK_ASSIST_COLLAPSE_MIGRATED_V1
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_NEW_CHAT_LAUNCHPAD_ENABLED
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_SHOW_INPUT_BAR_PERMISSION_CHIP
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_CONFIRM_BEFORE_STOP
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_GROUP_BY_WORKSPACE
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_GROUP_CONVERSATIONS_BY_WORKSPACE
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_SHOW_HOME_STATUS_FILTER_BAR
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_SHOW_CONVERSATION_BRANCH_BADGE
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_SHOW_ACTIVE_HOST_AS_HOME_TITLE
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_TASK_ASSIST_MODE
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_USE_FLOATING_OVERVIEW_HUB
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_USE_GLASS_ATTACHMENT_POPOVER
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_USE_FLOATING_COMPOSER
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_MANAGED_QUEUE_MERGE_ENABLED
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_MESSAGE_DELIVERY_STRATEGY
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_FAVORITE_MODEL_1
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_FAVORITE_MODEL_2
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_DEFAULT_GEMINI_MODEL
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_DEFAULT_CLAUDE_MODEL
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_DEFAULT_ORCHESTRATOR_MODEL
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_DEFAULT_NEW_SESSION_PROVIDER
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_LIVE_NOTIFICATIONS
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_PUSH_NOTIFICATIONS
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_LIVE_ACTIVITIES
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_NOTIFICATION_COMPLETE_SOUND
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_NOTIFICATION_ACTION_SOUND
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_NOTIFICATION_ERROR_SOUND
import com.antigravity.mobile.data.service.PreferencesManager.Companion.DEFAULT_COMPLETE_SOUND
import com.antigravity.mobile.data.service.PreferencesManager.Companion.DEFAULT_ACTION_SOUND
import com.antigravity.mobile.data.service.PreferencesManager.Companion.DEFAULT_ERROR_SOUND
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_LIVE_ACTIVITY_SUMMARY_VISIBILITY
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_LIVE_ACTIVITY_SHOW_STOP_BUTTON
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_LIVE_ACTIVITY_SHOW_APPROVAL_BUTTONS
import com.antigravity.mobile.data.service.PreferencesManager.Companion.SUMMARY_VISIBILITY_ALWAYS
import com.antigravity.mobile.data.service.PreferencesManager.Companion.SUMMARY_VISIBILITY_LOCK_SCREEN_HIDDEN
import com.antigravity.mobile.data.service.PreferencesManager.Companion.SUMMARY_VISIBILITY_NEVER
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_ENABLE_VOICE_MODE
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_VOICE_TROUBLESHOOT_BUBBLE_SHOWN
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_WEEKLY_PACE_CURSOR
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_MODEL_PICKER_QUOTA_ENABLED
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_MODEL_PICKER_QUOTA_WEEKLY
import com.antigravity.mobile.data.service.PreferencesManager.Companion.SORT_ORDER_RECENT
import com.antigravity.mobile.data.service.PreferencesManager.Companion.SORT_ORDER_CREATED
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_SELECTED_QUOTA_BUCKET
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_COCKPIT_EMAIL_MASKED
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_CONVERSATION_SORT_ORDER
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_FCM_PUSH_TOKEN
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_LAN_URL
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_RELAY_URL
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_CUSTOM_URL
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_LAST_VIEW_PREFIX
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_DRAFT_TEXT_PREFIX
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_DRAFT_IMAGE_METAS_PREFIX
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_DRAFT_SYNC_DEVICE_ID
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_DRAFT_SYNC_GLOBAL_REV
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_DRAFT_SCOPE_REVS
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_DRAFT_REMOVED_ATTACHMENT_IDS
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_DRAFT_RICH_TEXT_BY_SCOPE
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_DRAFT_KNOWN_ACTIVE_SCOPES
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_CACHED_PROJECTS
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_CACHED_CONVERSATIONS
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_DRAFT_SESSIONS
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_CACHED_MCP_SERVERS
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_CACHED_SKILLS
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_CACHED_MODEL_CATALOG
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_DELETED_CONVERSATIONS
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_PINNED_CONVERSATIONS
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_WS_NOTE_PREFIX
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_GATEWAY_PROFILES_V1
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_ACTIVE_GATEWAY_PROFILE_ID_V1
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_IS_DEMO_MODE
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_CACHE_RETENTION_DAYS
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_MEDIA_CACHE_MAX_MB
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_TABLET_SPLIT_LAYOUT_ENABLED
import com.antigravity.mobile.data.service.PreferencesManager.Companion.MAX_MEM_DRAFT_IMAGES_KB
import com.antigravity.mobile.data.service.PreferencesManager.Companion.SAFE_DRAFT_DIR_KEY_REGEX
import com.antigravity.mobile.data.service.PreferencesManager.Companion.DRAFT_IMG_INDEX_REGEX
import com.antigravity.mobile.data.service.PreferencesManager.Companion.sanitizeDraftDirKey
import com.antigravity.mobile.data.service.PreferencesManager.Companion.parseDraftImageSortIndex

internal fun PreferencesManager.getLastViewTimeImpl(cascadeId: String): Long {
    return prefs.getLong(scopedKey(KEY_LAST_VIEW_PREFIX + cascadeId), 0L)
}

internal fun PreferencesManager.setLastViewTimeImpl(cascadeId: String, time: Long = System.currentTimeMillis()) {
    prefs.edit().putLong(scopedKey(KEY_LAST_VIEW_PREFIX + cascadeId), time).apply()
}

internal fun PreferencesManager.clearLastViewTimeImpl(cascadeId: String) {
    prefs.edit().remove(scopedKey(KEY_LAST_VIEW_PREFIX + cascadeId)).apply()
}

internal fun PreferencesManager.getDraftTextImpl(cascadeId: String): String {
    val k = scopedKey(KEY_DRAFT_TEXT_PREFIX + cascadeId)
    memDraftTexts[k]?.let { return it }
    val stored = prefs.getString(k, "") ?: ""
    memDraftTexts[k] = stored
    return stored
}

internal fun PreferencesManager.setDraftTextImpl(cascadeId: String, text: String) {
    val k = scopedKey(KEY_DRAFT_TEXT_PREFIX + cascadeId)
    memDraftTexts[k] = if (text.isBlank()) "" else text
    pendingDraftTextKeys.add(k)
    if (cascadeId.startsWith("local_draft_")) {
        pendingDraftLocalSessions[cascadeId] = text to System.currentTimeMillis()
    }
    scheduleDraftTextFlush()
}

internal fun PreferencesManager.scheduleDraftTextFlush() {
    synchronized(draftTextFlushLock) {
        draftTextFlushJob?.cancel()
        draftTextFlushJob = roamingSyncScope.launch {
            kotlinx.coroutines.delay(DRAFT_TEXT_FLUSH_DEBOUNCE_MS)
            flushPendingDraftWrites()
        }
    }
}

internal fun PreferencesManager.flushPendingDraftWritesImpl() {
    synchronized(draftTextFlushLock) {
        draftTextFlushJob?.cancel()
        draftTextFlushJob = null
    }
    val keysToFlush = ArrayList<String>()
    val it = pendingDraftTextKeys.iterator()
    while (it.hasNext()) {
        val k = it.next()
        it.remove()
        keysToFlush.add(k)
    }
    if (keysToFlush.isNotEmpty()) {
        val editor = prefs.edit()
        for (k in keysToFlush) {
            val text = memDraftTexts[k].orEmpty()
            if (text.isBlank()) {
                editor.remove(k)
            } else {
                editor.putString(k, text)
            }
        }
        editor.apply()
    }
    if (pendingDraftLocalSessions.isNotEmpty()) {
        val updates = HashMap<String, Pair<String, Long>>()
        val sit = pendingDraftLocalSessions.entries.iterator()
        while (sit.hasNext()) {
            val e = sit.next()
            sit.remove()
            updates[e.key] = e.value
        }
        if (updates.isNotEmpty()) {
            val sessions = getLocalDraftSessions().toMutableList()
            var changed = false
            for (i in sessions.indices) {
                val upd = updates[sessions[i].id] ?: continue
                sessions[i].draftText = upd.first
                sessions[i].updatedAtEpochMs = upd.second
                changed = true
            }
            if (changed) {
                saveLocalDraftSessions(sessions)
            }
        }
    }
}

internal fun PreferencesManager.clearDraftTextImpl(cascadeId: String) {
    val k = scopedKey(KEY_DRAFT_TEXT_PREFIX + cascadeId)
    memDraftTexts[k] = ""
    pendingDraftTextKeys.remove(k)
    pendingDraftLocalSessions.remove(cascadeId)
    prefs.edit().remove(k).apply()
}

internal fun PreferencesManager.hasDraftImpl(cascadeId: String): Boolean {
    if (cascadeId.isBlank()) return false
    return getDraftText(cascadeId).isNotBlank() || hasDraftImages(cascadeId) || hasDraftFiles(cascadeId)
}

// MARK: - Draft file attachments (documents / archives / source files)
internal fun PreferencesManager.draftFilesKey(cascadeId: String) = scopedKey("draft_files_" + sanitizeDraftDirKey(cascadeId))

internal fun PreferencesManager.draftFilesBaseDir(namespace: String = currentNamespace()): java.io.File {
    val ns = CacheManager.sanitizeStorageNamespace(namespace)
    return if (ns.isEmpty()) {
        java.io.File(appContext.filesDir, "draft_files")
    } else {
        java.io.File(java.io.File(appContext.filesDir, "draft_files/profiles"), ns)
    }
}

internal fun PreferencesManager.draftImagesBaseDir(namespace: String = currentNamespace()): java.io.File {
    val ns = CacheManager.sanitizeStorageNamespace(namespace)
    return if (ns.isEmpty()) {
        java.io.File(appContext.cacheDir, "draft_images")
    } else {
        java.io.File(java.io.File(appContext.cacheDir, "draft_images/profiles"), ns)
    }
}

internal fun PreferencesManager.scanDraftImageKeysOnDisk(namespace: String): MutableSet<String> {
    val found = mutableSetOf<String>()
    try {
        val baseDir = draftImagesBaseDir(namespace)
        val dirs = baseDir.listFiles() ?: return found
        for (d in dirs) {
            if (d.isDirectory && d.name != "profiles" && (d.listFiles()?.isNotEmpty() == true)) {
                found.add(d.name)
            }
        }
    } catch (_: Exception) {}
    return found
}

internal fun PreferencesManager.invalidateAndWarmDraftImageIndex(namespace: String) {
    synchronized(draftImageIndexLock) {
        draftImageIndexNamespace = null
        draftImageIndexedSafeKeys = null
    }
    scheduleDraftImageIndexWarmup(namespace)
}

internal fun PreferencesManager.scheduleDraftImageIndexWarmup(namespace: String) {
    val targetNs = namespace.trim()
    draftImageDiskExecutor.execute {
        val scanned = scanDraftImageKeysOnDisk(targetNs)
        synchronized(draftImageIndexLock) {
            if (currentNamespace() == targetNs && draftImageIndexedSafeKeys == null) {
                draftImageIndexNamespace = targetNs
                draftImageIndexedSafeKeys = scanned
            }
        }
    }
}

internal fun PreferencesManager.updateDraftImageIndexKey(namespace: String, safeKey: String, hasImages: Boolean) {
    synchronized(draftImageIndexLock) {
        if (draftImageIndexNamespace == namespace) {
            val set = draftImageIndexedSafeKeys
            if (set != null) {
                if (hasImages) set.add(safeKey) else set.remove(safeKey)
            }
        }
    }
}

internal fun PreferencesManager.scanDraftFileKeys(namespace: String): MutableSet<String> {
    val found = mutableSetOf<String>()
    try {
        val prefix = scopedKey("draft_files_", namespace)
        for ((k, rawVal) in prefs.all) {
            if (!k.startsWith(prefix)) continue
            val raw = rawVal as? String ?: continue
            val list = runCatching {
                JsonConfig.instance.decodeFromString<List<com.antigravity.mobile.data.model.AttachmentFile>>(raw)
            }.getOrNull() ?: continue
            val hasValid = list.any {
                it.isUploaded || (it.localPath.isNotBlank() && java.io.File(it.localPath).exists())
            }
            if (hasValid) {
                found.add(k.removePrefix(prefix))
            }
        }
    } catch (_: Exception) {}
    return found
}

internal fun PreferencesManager.invalidateAndWarmDraftFileIndex(namespace: String) {
    synchronized(draftFileIndexLock) {
        draftFileIndexNamespace = null
        draftFileIndexedSafeKeys = null
    }
    scheduleDraftFileIndexWarmup(namespace)
}

internal fun PreferencesManager.scheduleDraftFileIndexWarmup(namespace: String) {
    val targetNs = namespace.trim()
    draftImageDiskExecutor.execute {
        val scanned = scanDraftFileKeys(targetNs)
        synchronized(draftFileIndexLock) {
            if (currentNamespace() == targetNs && draftFileIndexedSafeKeys == null) {
                draftFileIndexNamespace = targetNs
                draftFileIndexedSafeKeys = scanned
            }
        }
    }
}

internal fun PreferencesManager.updateDraftFileIndexKey(namespace: String, safeKey: String, hasFiles: Boolean) {
    synchronized(draftFileIndexLock) {
        if (draftFileIndexNamespace == namespace) {
            val set = draftFileIndexedSafeKeys
            if (set != null) {
                if (hasFiles) set.add(safeKey) else set.remove(safeKey)
            }
        }
    }
}

internal fun PreferencesManager.draftFilesDirImpl(cascadeId: String): java.io.File {
    val baseDir = draftFilesBaseDir().apply { mkdirs() }
    val safeKey = sanitizeDraftDirKey(cascadeId)
    val resolved = CacheManager.resolveContainedChild(baseDir, safeKey)
        ?: java.io.File(baseDir, sanitizeDraftDirKey("fallback_${cascadeId.hashCode()}"))
    return resolved.apply { mkdirs() }
}

internal fun PreferencesManager.saveDraftFilesImpl(cascadeId: String, files: List<com.antigravity.mobile.data.model.AttachmentFile>) {
    if (cascadeId.isBlank()) return
    val ns = currentNamespace()
    val safeKey = sanitizeDraftDirKey(cascadeId)
    updateDraftFileIndexKey(ns, safeKey, files.isNotEmpty())
    try {
        if (files.isEmpty()) {
            prefs.edit().remove(draftFilesKey(cascadeId)).apply()
        } else {
            prefs.edit().putString(
                draftFilesKey(cascadeId),
                JsonConfig.instance.encodeToString(files)
            ).apply()
        }
    } catch (_: Exception) {}
}

internal fun PreferencesManager.loadDraftFilesImpl(cascadeId: String): List<com.antigravity.mobile.data.model.AttachmentFile> {
    if (cascadeId.isBlank()) return emptyList()
    val safeKey = sanitizeDraftDirKey(cascadeId)
    val ns = currentNamespace()
    val loaded = try {
        val raw = prefs.getString(draftFilesKey(cascadeId), null) ?: return emptyList()
        JsonConfig.instance.decodeFromString<List<com.antigravity.mobile.data.model.AttachmentFile>>(raw)
            .filter { it.isUploaded || (it.localPath.isNotBlank() && java.io.File(it.localPath).exists()) }
    } catch (_: Exception) {
        emptyList()
    }
    updateDraftFileIndexKey(ns, safeKey, loaded.isNotEmpty())
    return loaded
}

internal fun PreferencesManager.hasDraftFilesImpl(cascadeId: String): Boolean {
    if (cascadeId.isBlank()) return false
    val ns = currentNamespace()
    val safeKey = sanitizeDraftDirKey(cascadeId)
    val indexedResult: Boolean? = synchronized(draftFileIndexLock) {
        if (draftFileIndexNamespace == ns) {
            draftFileIndexedSafeKeys?.contains(safeKey)
        } else {
            null
        }
    }
    if (indexedResult != null) return indexedResult

    // Avoid blocking Compose UI thread on JSON decode + File.exists() before background warmup completes.
    val isMainThread = runCatching {
        android.os.Looper.getMainLooper()?.isCurrentThread == true
    }.getOrDefault(false)
    if (isMainThread) {
        scheduleDraftFileIndexWarmup(ns)
        return prefs.contains(draftFilesKey(cascadeId))
    }

    val scanned = scanDraftFileKeys(ns)
    synchronized(draftFileIndexLock) {
        if (currentNamespace() == ns) {
            draftFileIndexNamespace = ns
            draftFileIndexedSafeKeys = scanned
        }
    }
    return scanned.contains(safeKey)
}

internal fun PreferencesManager.clearDraftFilesImpl(cascadeId: String) {
    if (cascadeId.isBlank()) return
    val ns = currentNamespace()
    val safeKey = sanitizeDraftDirKey(cascadeId)
    updateDraftFileIndexKey(ns, safeKey, false)
    try {
        prefs.edit().remove(draftFilesKey(cascadeId)).apply()
        draftImageDiskExecutor.execute {
            try {
                val baseDir = draftFilesBaseDir(ns)
                CacheManager.resolveContainedChild(baseDir, safeKey)?.deleteRecursively()
            } catch (_: Exception) {}
        }
    } catch (_: Exception) {}
}

internal fun PreferencesManager.getMemoryDraftImagesImpl(cascadeId: String): List<ByteArray>? {
    if (cascadeId.isBlank()) return emptyList()
    return memDraftImages.get(cascadeId)
}

internal fun PreferencesManager.saveDraftImagesImpl(cascadeId: String, images: List<ByteArray>) {
    if (cascadeId.isBlank()) return
    val snapshot = images.toList()
    val ns = currentNamespace()
    val safeKey = sanitizeDraftDirKey(cascadeId)
    memDraftImages.put(cascadeId, snapshot)
    updateDraftImageIndexKey(ns, safeKey, snapshot.isNotEmpty())
    if (snapshot.isEmpty()) {
        clearDraftImageMetas(cascadeId)
    }
    draftImageDiskExecutor.execute {
        try {
            val baseDir = draftImagesBaseDir(ns)
            val dir = CacheManager.resolveContainedChild(baseDir, safeKey) ?: return@execute
            if (snapshot.isEmpty()) {
                if (dir.exists()) {
                    dir.deleteRecursively()
                }
                return@execute
            }
            dir.mkdirs()
            dir.listFiles()?.forEach { it.delete() }
            snapshot.forEachIndexed { index, bytes ->
                val file = java.io.File(dir, "draft_${index}.png")
                file.writeBytes(bytes)
            }
        } catch (_: Exception) {}
    }
}

internal fun PreferencesManager.loadDraftImagesImpl(cascadeId: String): List<ByteArray> {
    if (cascadeId.isBlank()) return emptyList()
    memDraftImages.get(cascadeId)?.let { return it }
    return try {
        val ns = currentNamespace()
        val safeKey = sanitizeDraftDirKey(cascadeId)
        val baseDir = draftImagesBaseDir(ns)
        val dir = CacheManager.resolveContainedChild(baseDir, safeKey) ?: return emptyList()
        if (!dir.exists()) {
            memDraftImages.put(cascadeId, emptyList())
            updateDraftImageIndexKey(ns, safeKey, false)
            return emptyList()
        }
        val files = dir.listFiles()
            ?.filter { it.isFile }
            ?.sortedWith(compareBy<java.io.File>({ parseDraftImageSortIndex(it.name) }, { it.name }))
            ?: run {
                memDraftImages.put(cascadeId, emptyList())
                updateDraftImageIndexKey(ns, safeKey, false)
                return emptyList()
            }
        val loaded = files.mapNotNull {
            try { it.readBytes() } catch (_: Exception) { null }
        }
        memDraftImages.put(cascadeId, loaded)
        updateDraftImageIndexKey(ns, safeKey, loaded.isNotEmpty())
        loaded
    } catch (_: Exception) {
        emptyList()
    }
}

internal fun PreferencesManager.clearDraftImagesImpl(cascadeId: String) {
    if (cascadeId.isBlank()) return
    // Store emptyList() in memory immediately so hasDraftImages/loadDraftImages never read
    // stale on-disk files before the queued FIFO background deletion completes.
    val ns = currentNamespace()
    val safeKey = sanitizeDraftDirKey(cascadeId)
    memDraftImages.put(cascadeId, emptyList())
    updateDraftImageIndexKey(ns, safeKey, false)
    clearDraftImageMetas(cascadeId)
    draftImageDiskExecutor.execute {
        try {
            val baseDir = draftImagesBaseDir(ns)
            val dir = CacheManager.resolveContainedChild(baseDir, safeKey) ?: return@execute
            if (dir.exists()) {
                dir.deleteRecursively()
            }
        } catch (_: Exception) {}
    }
}

internal fun PreferencesManager.draftImageMetasKey(cascadeId: String) =
    scopedKey(KEY_DRAFT_IMAGE_METAS_PREFIX + sanitizeDraftDirKey(cascadeId))

internal fun PreferencesManager.saveDraftImageMetasImpl(
    cascadeId: String,
    metas: List<com.antigravity.mobile.data.model.PersistedDraftImageMeta>
) {
    if (cascadeId.isBlank()) return
    try {
        if (metas.isEmpty()) {
            prefs.edit().remove(draftImageMetasKey(cascadeId)).apply()
        } else {
            prefs.edit().putString(
                draftImageMetasKey(cascadeId),
                JsonConfig.instance.encodeToString(metas)
            ).apply()
        }
    } catch (_: Exception) {}
}

internal fun PreferencesManager.loadDraftImageMetasImpl(cascadeId: String): List<com.antigravity.mobile.data.model.PersistedDraftImageMeta> {
    if (cascadeId.isBlank()) return emptyList()
    return try {
        val raw = prefs.getString(draftImageMetasKey(cascadeId), null) ?: return emptyList()
        JsonConfig.instance.decodeFromString<List<com.antigravity.mobile.data.model.PersistedDraftImageMeta>>(raw)
    } catch (_: Exception) {
        emptyList()
    }
}

internal fun PreferencesManager.clearDraftImageMetasImpl(cascadeId: String) {
    if (cascadeId.isBlank()) return
    prefs.edit().remove(draftImageMetasKey(cascadeId)).apply()
}

internal fun PreferencesManager.loadDraftScopeRevsImpl(): Map<String, Long> {
    val raw = prefs.getString(scopedKey(KEY_DRAFT_SCOPE_REVS), null) ?: return emptyMap()
    return try {
        draftJson.decodeFromString<Map<String, Long>>(raw)
    } catch (_: Exception) {
        emptyMap()
    }
}

internal fun PreferencesManager.saveDraftScopeRevsImpl(revs: Map<String, Long>) {
    try {
        val key = scopedKey(KEY_DRAFT_SCOPE_REVS)
        if (revs.isEmpty()) {
            prefs.edit().remove(key).apply()
        } else {
            prefs.edit().putString(key, draftJson.encodeToString(revs)).apply()
        }
    } catch (_: Exception) {}
}

internal fun PreferencesManager.loadDraftRemovedAttachmentIdsImpl(): Map<String, List<String>> {
    val raw = prefs.getString(scopedKey(KEY_DRAFT_REMOVED_ATTACHMENT_IDS), null) ?: return emptyMap()
    return try {
        draftJson.decodeFromString<Map<String, List<String>>>(raw)
    } catch (_: Exception) {
        emptyMap()
    }
}

internal fun PreferencesManager.saveDraftRemovedAttachmentIdsImpl(map: Map<String, List<String>>) {
    try {
        val key = scopedKey(KEY_DRAFT_REMOVED_ATTACHMENT_IDS)
        val cleaned = map.filterValues { it.isNotEmpty() }
        if (cleaned.isEmpty()) {
            prefs.edit().remove(key).apply()
        } else {
            prefs.edit().putString(key, draftJson.encodeToString(cleaned)).apply()
        }
    } catch (_: Exception) {}
}

internal fun PreferencesManager.loadDraftRichTextByScopeImpl(): Map<String, com.antigravity.mobile.data.model.RoamingDraftRichText> {
    val raw = prefs.getString(scopedKey(KEY_DRAFT_RICH_TEXT_BY_SCOPE), null) ?: return emptyMap()
    return try {
        draftJson.decodeFromString<Map<String, com.antigravity.mobile.data.model.RoamingDraftRichText>>(raw)
    } catch (_: Exception) {
        emptyMap()
    }
}

internal fun PreferencesManager.saveDraftRichTextByScopeImpl(map: Map<String, com.antigravity.mobile.data.model.RoamingDraftRichText>) {
    try {
        val key = scopedKey(KEY_DRAFT_RICH_TEXT_BY_SCOPE)
        if (map.isEmpty()) {
            prefs.edit().remove(key).apply()
        } else {
            prefs.edit().putString(key, draftJson.encodeToString(map)).apply()
        }
    } catch (_: Exception) {}
}

internal fun PreferencesManager.loadDraftKnownActiveScopesImpl(): Set<String>? {
    val key = scopedKey(KEY_DRAFT_KNOWN_ACTIVE_SCOPES)
    if (!prefs.contains(key)) return null
    val raw = prefs.getString(key, null) ?: return emptySet()
    return try {
        draftJson.decodeFromString<Set<String>>(raw)
    } catch (_: Exception) {
        emptySet()
    }
}

internal fun PreferencesManager.saveDraftKnownActiveScopesImpl(scopes: Set<String>) {
    try {
        val key = scopedKey(KEY_DRAFT_KNOWN_ACTIVE_SCOPES)
        prefs.edit().putString(key, draftJson.encodeToString(scopes)).apply()
    } catch (_: Exception) {}
}

internal fun PreferencesManager.hasDraftImagesImpl(cascadeId: String): Boolean {
    if (cascadeId.isBlank()) return false
    memDraftImages.get(cascadeId)?.let { return it.isNotEmpty() }
    val ns = currentNamespace()
    val safeKey = sanitizeDraftDirKey(cascadeId)
    val indexedResult: Boolean? = synchronized(draftImageIndexLock) {
        if (draftImageIndexNamespace == ns) {
            draftImageIndexedSafeKeys?.contains(safeKey)
        } else {
            null
        }
    }
    if (indexedResult != null) return indexedResult

    // Avoid blocking the Compose UI thread on disk stat/listFiles during the first milliseconds
    // before the background index scan finishes; trigger warmup and use SharedPreferences fallback.
    val isMainThread = runCatching {
        android.os.Looper.getMainLooper()?.isCurrentThread == true
    }.getOrDefault(false)
    if (isMainThread) {
        scheduleDraftImageIndexWarmup(ns)
        return prefs.contains(draftImageMetasKey(cascadeId))
    }

    // Off-main-thread callers (background sync / JVM tests) get exact synchronous truth and populate the index.
    val scanned = scanDraftImageKeysOnDisk(ns)
    synchronized(draftImageIndexLock) {
        if (currentNamespace() == ns) {
            draftImageIndexNamespace = ns
            draftImageIndexedSafeKeys = scanned
        }
    }
    return scanned.contains(safeKey)
}

internal fun PreferencesManager.getLocalDraftSessionsImpl(): List<LocalDraftSession> {
    val jsonStr = cachedDraftSessionsJson ?: return emptyList()
    return try {
        draftJson.decodeFromString<List<LocalDraftSession>>(jsonStr)
    } catch (e: Exception) {
        emptyList()
    }
}

internal fun PreferencesManager.saveLocalDraftSessionsImpl(sessions: List<LocalDraftSession>) {
    try {
        cachedDraftSessionsJson = draftJson.encodeToString(sessions)
    } catch (e: Exception) {
        Log.w("PreferencesManager", "Failed to save draft sessions: ${e.message}")
    }
}

internal fun PreferencesManager.createLocalDraftSessionImpl(
    project: ProjectItem,
    draftText: String = "",
    draftSlashCommands: List<com.antigravity.mobile.data.model.SlashCommandOption> = emptyList()
): LocalDraftSession {
    val session = LocalDraftSession(
        id = "local_draft_${java.util.UUID.randomUUID()}",
        project = project,
        draftText = draftText,
        draftSlashCommands = draftSlashCommands
    )
    val current = getLocalDraftSessions().filter { it.id != session.id }
    saveLocalDraftSessions(listOf(session) + current)
    if (draftText.isNotEmpty()) {
        setDraftText(session.id, draftText)
    }
    return session
}

internal fun PreferencesManager.getLocalDraftSessionImpl(id: String): LocalDraftSession? {
    val session = getLocalDraftSessions().find { it.id == id } ?: return null
    val text = getDraftText(id).ifBlank { session.draftText }
    return session.copy(draftText = text)
}

internal fun PreferencesManager.saveLocalDraftSessionImpl(session: LocalDraftSession) {
    val currentList = getLocalDraftSessions().filter { it.id != session.id }
    saveLocalDraftSessions(listOf(session) + currentList)
}

internal fun PreferencesManager.deleteLocalDraftSessionImpl(id: String) {
    val currentList = getLocalDraftSessions().filter { it.id != id }
    saveLocalDraftSessions(currentList)
    clearDraftText(id)
    clearDraftImages(id)
    clearDraftFiles(id)
}

internal fun PreferencesManager.loadLocalDraftConversationsImpl(): List<ConversationItem> {
    val sessions = getLocalDraftSessions()
    return sessions.mapNotNull { session ->
        val text = getDraftText(session.id).ifBlank { session.draftText }
        val hasImages = hasDraftImages(session.id)
        val hasFiles = hasDraftFiles(session.id)
        val hasSlashCommands = session.draftSlashCommands.isNotEmpty()
        if (text.isBlank() && !hasImages && !hasFiles && !hasSlashCommands) return@mapNotNull null
        session.copy(draftText = text).toConversationItem(
            hasImages = hasImages,
            isPinned = isPinned(session.id),
            hasFiles = hasFiles
        )
    }.sortedByDescending { it.lastModifiedEpochMs }
}

internal fun PreferencesManager.loadDeletedConversationsMap(): Map<String, Long> {
    memDeletedConversations?.let { return it }
    val raw = prefs.getString(scopedKey(KEY_DELETED_CONVERSATIONS), null)
    val parsed: Map<String, Long> = if (raw.isNullOrBlank()) {
        emptyMap()
    } else {
        try {
            draftJson.decodeFromString<Map<String, Long>>(raw)
        } catch (_: Exception) {
            emptyMap()
        }
    }
    memDeletedConversations = parsed
    return parsed
}

internal fun PreferencesManager.recordDeletedConversationImpl(cascadeId: String) {
    if (cascadeId.isBlank()) return
    val now = System.currentTimeMillis()
    val map = loadDeletedConversationsMap().toMutableMap()
    map[cascadeId] = now
    val cleaned = map.filter { now - it.value < deletedTombstoneTTL }
    memDeletedConversations = cleaned
    prefs.edit().putString(scopedKey(KEY_DELETED_CONVERSATIONS), draftJson.encodeToString(cleaned)).apply()

    val pinned = getPinnedConversationIds()
    if (pinned.contains(cascadeId)) {
        val updated = pinned.toMutableSet()
        updated.remove(cascadeId)
        prefs.edit().putStringSet(scopedKey(KEY_PINNED_CONVERSATIONS), updated).apply()
    }
}

internal fun PreferencesManager.getWorkspaceNoteImpl(key: String): String? {
    if (key.isBlank()) return null
    return prefs.getString(scopedKey("$KEY_WS_NOTE_PREFIX$key"), null)?.takeIf { it.isNotBlank() }
}

internal fun PreferencesManager.setWorkspaceNoteImpl(key: String, note: String?) {
    if (key.isBlank()) return
    val trimmed = note?.trim().orEmpty()
    val k = scopedKey("$KEY_WS_NOTE_PREFIX$key")
    if (trimmed.isEmpty()) prefs.edit().remove(k).apply()
    else prefs.edit().putString(k, trimmed).apply()
}

internal fun PreferencesManager.getPinnedConversationIdsImpl(): Set<String> {
    return prefs.getStringSet(scopedKey(KEY_PINNED_CONVERSATIONS), emptySet()) ?: emptySet()
}

internal fun PreferencesManager.isPinnedImpl(cascadeId: String): Boolean {
    if (cascadeId.isBlank()) return false
    return getPinnedConversationIds().contains(cascadeId)
}

internal fun PreferencesManager.setPinnedImpl(cascadeId: String, pinned: Boolean) {
    if (cascadeId.isBlank()) return
    val current = getPinnedConversationIds().toMutableSet()
    val changed = if (pinned) current.add(cascadeId) else current.remove(cascadeId)
    if (changed) {
        prefs.edit().putStringSet(scopedKey(KEY_PINNED_CONVERSATIONS), current).apply()
    }
}

internal fun PreferencesManager.togglePinImpl(cascadeId: String): Boolean {
    if (cascadeId.isBlank()) return false
    val current = getPinnedConversationIds().toMutableSet()
    val willPin = !current.contains(cascadeId)
    if (willPin) {
        current.add(cascadeId)
    } else {
        current.remove(cascadeId)
    }
    prefs.edit().putStringSet(scopedKey(KEY_PINNED_CONVERSATIONS), current).apply()
    return willPin
}

internal fun PreferencesManager.isDeletedConversationImpl(cascadeId: String): Boolean {
    if (cascadeId.isBlank()) return false
    val now = System.currentTimeMillis()
    val map = loadDeletedConversationsMap()
    val ts = map[cascadeId] ?: return false
    return now - ts < deletedTombstoneTTL
}

internal fun PreferencesManager.purgeExpiredTombstonesImpl() {
    val now = System.currentTimeMillis()
    val map = loadDeletedConversationsMap()
    if (map.isEmpty()) return
    val cleaned = map.filter { now - it.value < deletedTombstoneTTL }
    if (cleaned.size != map.size) {
        memDeletedConversations = cleaned
        prefs.edit().putString(scopedKey(KEY_DELETED_CONVERSATIONS), draftJson.encodeToString(cleaned)).apply()
    }
}

internal fun PreferencesManager.clearImpl() {
    val keptVoiceTroubleshootShown = hasShownVoiceTroubleshootBubble
    val keptDraftSyncDeviceId = prefs.getString(KEY_DRAFT_SYNC_DEVICE_ID, null)
    securePrefsClearGeneration.incrementAndGet()
    memDeviceTokenCache = CachedSecret(null)
    memDeviceIdCache = CachedSecret(null)
    memE2eeKeyCache = CachedSecret(null)
    memCfAccessClientIdCache = CachedSecret(null)
    memCfAccessClientSecretCache = CachedSecret(null)
    memProfileCredentials.clear()
    CloudflareAccessAuth.clearAll()
    enqueueSecurePrefsEdit(markPendingClear = true) { it.clear() }
    prefs.edit().clear().apply()
    val editor = prefs.edit()
    // Persist fresh-install default explicitly so re-pairing in the same install never triggers legacy downgrade
    editor.putBoolean(KEY_USE_FLOATING_OVERVIEW_HUB, true)
    editor.putBoolean(KEY_SHOW_RUNNING_TASKS_EXPANDED, true)
    editor.putBoolean(KEY_TASK_ASSIST_COLLAPSE_MIGRATED_V1, true)
    if (keptVoiceTroubleshootShown) {
        editor.putBoolean(KEY_VOICE_TROUBLESHOOT_BUBBLE_SHOWN, true)
    }
    if (!keptDraftSyncDeviceId.isNullOrBlank()) {
        editor.putString(KEY_DRAFT_SYNC_DEVICE_ID, keptDraftSyncDeviceId)
    }
    editor.apply()
    memDeletedConversations = null
    memMcpServers = null
    memSkills = null
    memDraftImages.evictAll()
    jsonCacheGeneration.incrementAndGet()
    memJsonCache.clear()
    memDraftTexts.clear()
    pendingDraftTextKeys.clear()
    pendingDraftLocalSessions.clear()
    synchronized(draftTextFlushLock) {
        draftTextFlushJob?.cancel()
        draftTextFlushJob = null
    }
    val activeNs = currentNamespace()
    for (cacheName in ALL_MIGRATED_JSON_CACHES) {
        memJsonCache["$activeNs:$cacheName"] = JSON_CACHE_NULL_SENTINEL
    }
    if (activeNs.isNotEmpty()) {
        for (cacheName in ALL_MIGRATED_JSON_CACHES) {
            memJsonCache[":$cacheName"] = JSON_CACHE_NULL_SENTINEL
        }
    }
    draftImageDiskExecutor.execute {
        CacheManager.clearJsonCacheForNamespace(appContext, activeNs)
        if (activeNs.isNotEmpty()) {
            CacheManager.clearJsonCacheForNamespace(appContext, "")
        }
    }
    synchronized(draftImageIndexLock) {
        draftImageIndexNamespace = activeNs
        draftImageIndexedSafeKeys = mutableSetOf()
    }
    synchronized(draftFileIndexLock) {
        draftFileIndexNamespace = activeNs
        draftFileIndexedSafeKeys = mutableSetOf()
    }
    lastRemoteUIPrefsUpdatedAtMs = 0L
    com.antigravity.mobile.ui.util.L10n.setLanguagePreference("system")
    _themeModeFlow.value = "system"
    _userBubbleStyleFlow.value = "indigo"
    _fontSizeScaleFlow.value = "standard"
    _enableVoiceModeFlow.value = false
    _enableWeChatHoldToTalkFlow.value = true
    _dictationHoldToTalkAutoSendFlow.value = false
    _wechatVoiceBarActiveFlow.value = false
    refreshVoiceDictationModeFlow()
    refreshQuotaSummaryFlows()
    refreshHomeCustomizationFlows()
    refreshTextSelectionModeFlow()
    _showToolDetailsFlow.value = true
    _showRunningTasksExpandedFlow.value = true
    _showAlwaysContextMeterFlow.value = true
    _newChatLaunchpadEnabledFlow.value = false
    _weeklyPaceCursorFlow.value = true
    _modelPickerQuotaEnabledFlow.value = true
    ModelPickerQuotaCache.enabled.value = true
    ModelPickerQuotaCache.weekly.value = false
    _selectedQuotaBucketFlow.value = QuotaBucketKind.GEMINI_5H
    _cockpitEmailMaskedFlow.value = false
    _showInputBarPermissionChipFlow.value = false
    _confirmBeforeStopFlow.value = false
    _groupByWorkspaceFlow.value = true
    _groupConversationsByWorkspaceFlow.value = false
    _showHomeStatusFilterBarFlow.value = false
    _tabletSplitLayoutEnabledFlow.value = true
    _tabletDesktopWorkbenchEnabledFlow.value = false
    _showConversationBranchBadgeFlow.value = false
    _cardIconWorkspaceFilterEnabledFlow.value = true
    _showActiveHostAsHomeTitleFlow.value = false
    _taskAssistModeFlow.value = TaskAssistMode.TOP_BAR
    _useFloatingOverviewHubFlow.value = true
    _useGlassAttachmentPopoverFlow.value = false
    _useFloatingComposerFlow.value = false
    _managedQueueMergeEnabledFlow.value = false
    _messageDeliveryStrategyFlow.value = "queue"
    _enablePushNotificationsFlow.value = true
    _enableLiveActivitiesFlow.value = true
    _notificationCompleteSoundFlow.value = DEFAULT_COMPLETE_SOUND
    _notificationActionSoundFlow.value = DEFAULT_ACTION_SOUND
    _notificationErrorSoundFlow.value = DEFAULT_ERROR_SOUND
    _notificationCompleteSystemSoundUriFlow.value = null
    _notificationActionSystemSoundUriFlow.value = null
    _notificationErrorSystemSoundUriFlow.value = null
    _notificationCompleteSystemSoundTitleFlow.value = null
    _notificationActionSystemSoundTitleFlow.value = null
    _notificationErrorSystemSoundTitleFlow.value = null
    _liveActivitySummaryVisibilityFlow.value = SUMMARY_VISIBILITY_LOCK_SCREEN_HIDDEN
    _liveActivityShowStopButtonFlow.value = true
    _liveActivityShowApprovalButtonsFlow.value = true
    _conversationSortOrderFlow.value = SORT_ORDER_RECENT
    _gatewayPlatformFlow.value = null
    _gatewayBaseUrlFlow.value = null
    _isDemoModeFlow.value = false
    DemoGateway.isEnabled = false
    _modelCatalogFlow.value = null
    _favoriteModel1Flow.value = ModelDefaults.FALLBACK_GEMINI
    _favoriteModel2Flow.value = ModelDefaults.FALLBACK_CLAUDE
}
