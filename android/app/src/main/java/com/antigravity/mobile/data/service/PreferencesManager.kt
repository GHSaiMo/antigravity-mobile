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

enum class TaskAssistMode(val key: String) {
    /** 方案 A：运行态收纳至顶栏右侧「概览」动态紧凑徽标，正文零遮挡，点击展开概览浮层 */
    TOP_BAR("top_bar"),
    /** 经典概览浮层：正文右上角悬浮运行状态胶囊，点击展开概览浮层 */
    FLOATING_PILL("floating_pill"),
    /** 经典底部任务栏：输入框上方完整展示运行中任务与子代理卡片 */
    BOTTOM_BAR("bottom_bar");

    val usesOverviewHub: Boolean
        get() = this != BOTTOM_BAR

    companion object {
        fun fromKey(raw: String?): TaskAssistMode = when (raw) {
            TOP_BAR.key -> TOP_BAR
            FLOATING_PILL.key -> FLOATING_PILL
            BOTTOM_BAR.key -> BOTTOM_BAR
            else -> TOP_BAR
        }
    }
}

class PreferencesManager internal constructor(
    context: Context,
    private val securePrefs: SharedPreferences?
) {
    constructor(context: Context) : this(
        context,
        openSecurePrefs(context.applicationContext ?: context)
    )

    private val appContext = context.applicationContext ?: context

    internal fun appCacheDir(): java.io.File = appContext.cacheDir
    internal fun appFilesDir(): java.io.File = appContext.filesDir

    private val prefs: SharedPreferences =
        appContext.getSharedPreferences("agy_standard_prefs", Context.MODE_PRIVATE)

    // Keep backing helpers initialized before any StateFlow initializers or init blocks read them.
    private val draftJson = JsonConfig.instance
    // Byte-budgeted LRU (16 MiB cap measured in KiB) so cached draft image byte arrays stay bounded in heap.
    private val memDraftImages = object : android.util.LruCache<String, List<ByteArray>>(MAX_MEM_DRAFT_IMAGES_KB) {
        override fun sizeOf(key: String, value: List<ByteArray>): Int {
            var totalBytes = 0L
            for (arr in value) totalBytes += arr.size.toLong()
            return ((totalBytes + 1023L) / 1024L).coerceIn(1L, MAX_MEM_DRAFT_IMAGES_KB.toLong()).toInt()
        }
    }

    fun trimMemory(level: Int) {
        @Suppress("DEPRECATION")
        if (level >= android.content.ComponentCallbacks2.TRIM_MEMORY_RUNNING_LOW ||
            level >= android.content.ComponentCallbacks2.TRIM_MEMORY_UI_HIDDEN
        ) {
            memDraftImages.evictAll()
        }
    }
    // Serializes draft image file writes/deletes off the main thread in strict FIFO order.
    private val draftImageDiskExecutor = java.util.concurrent.Executors.newSingleThreadExecutor { runnable ->
        Thread(runnable, "mgy-draft-img-io").apply { isDaemon = true }
    }
    // In-memory index of non-empty draft-image safeKeys for the active storage namespace so
    // Compose list rows calling hasDraftImages() never touch cacheDir / File.exists() on the UI thread.
    private val draftImageIndexLock = Any()
    private var draftImageIndexNamespace: String? = null
    private var draftImageIndexedSafeKeys: MutableSet<String>? = null
    // In-memory index of non-empty draft-file safeKeys for the active storage namespace so
    // Compose list rows calling hasDraftFiles() never decode JSON or call File.exists() on the UI thread.
    private val draftFileIndexLock = Any()
    private var draftFileIndexNamespace: String? = null
    private var draftFileIndexedSafeKeys: MutableSet<String>? = null
    // In-memory cache for large JSON blobs migrated out of agy_standard_prefs.xml into CacheManager files.
    private val memJsonCache = java.util.concurrent.ConcurrentHashMap<String, String>()
    private val jsonCacheGeneration = java.util.concurrent.atomic.AtomicLong(0L)
    // Instance-scoped in-memory caches for EncryptedSharedPreferences secrets (shared app-wide via
    // PreferencesManager.shared(), while keeping unit-test instances fully isolated).
    @Volatile
    private var memDeviceTokenCache: CachedSecret? = null
    @Volatile
    private var memDeviceIdCache: CachedSecret? = null
    @Volatile
    private var memE2eeKeyCache: CachedSecret? = null
    @Volatile
    private var memCfAccessClientIdCache: CachedSecret? = null
    @Volatile
    private var memCfAccessClientSecretCache: CachedSecret? = null
    private val memProfileCredentials = java.util.concurrent.ConcurrentHashMap<String, CachedSecret>()
    private val pendingSecurePrefsClears = java.util.concurrent.atomic.AtomicInteger(0)
    private val securePrefsClearGeneration = java.util.concurrent.atomic.AtomicLong(0L)
    // In-memory draft text cache + debounced flush queue to avoid full XML rewrites on every keystroke.
    private val memDraftTexts = java.util.concurrent.ConcurrentHashMap<String, String>()
    private val pendingDraftTextKeys = java.util.concurrent.ConcurrentHashMap.newKeySet<String>()
    private val pendingDraftLocalSessions = java.util.concurrent.ConcurrentHashMap<String, Pair<String, Long>>()
    private val draftTextFlushLock = Any()
    private var draftTextFlushJob: kotlinx.coroutines.Job? = null
    private val deletedTombstoneTTL = 600_000L
    private val roamingSyncScope = kotlinx.coroutines.CoroutineScope(
        kotlinx.coroutines.Dispatchers.IO + kotlinx.coroutines.SupervisorJob()
    )
    @Volatile private var isApplyingRemoteUIPrefs: Boolean = false
    @Volatile private var lastRemoteUIPrefsUpdatedAtMs: Long = 0L

    init {
        val hadDisplayOptionsMigratedV1 = prefs.getBoolean(KEY_DISPLAY_OPTIONS_MIGRATED_V1, false)
        if (!prefs.contains(KEY_USE_FLOATING_OVERVIEW_HUB)) {
            val hasExistingInstallSignals = hadDisplayOptionsMigratedV1 ||
                !prefs.getString(KEY_GATEWAY_URL, null).isNullOrBlank() ||
                !prefs.getString(KEY_GATEWAY_PROFILES_V1, null).isNullOrBlank() ||
                !prefs.getString(KEY_ACTIVE_GATEWAY_PROFILE_ID_V1, null).isNullOrBlank() ||
                !readLegacyDeviceToken().isNullOrBlank() ||
                prefs.getBoolean(KEY_IS_DEMO_MODE, false)
            prefs.edit()
                .putBoolean(KEY_USE_FLOATING_OVERVIEW_HUB, !hasExistingInstallSignals)
                .apply()
        }
        if (!hadDisplayOptionsMigratedV1) {
            val legacyCompact = prefs.getBoolean(KEY_KNOWLEDGE_MODE, false)
            val legacyCollapseTools = prefs.getBoolean(KEY_COMPACT_COLLAPSE_TOOLS, true)
            val legacyCollapseTasks = prefs.getBoolean(KEY_COMPACT_COLLAPSE_TASKS, true)
            val legacyHideHealthyCtx = prefs.getBoolean(KEY_COMPACT_HIDE_HEALTHY_CONTEXT, false)
            prefs.edit()
                .putBoolean(KEY_SHOW_TOOL_DETAILS, !(legacyCompact && legacyCollapseTools))
                .putBoolean(KEY_SHOW_RUNNING_TASKS_EXPANDED, !(legacyCompact && legacyCollapseTasks))
                .putBoolean(KEY_SHOW_ALWAYS_CONTEXT_METER, !(legacyCompact && legacyHideHealthyCtx))
                .putBoolean(KEY_DISPLAY_OPTIONS_MIGRATED_V1, true)
                .apply()
        }
        // One-time migration: single-line task-bar collapse is retired.
        // Existing users who had bottom task bar collapsed migrate to Floating Overview Hub;
        // users with expanded bottom task bar stay on bottom task bar (always expanded).
        if (!prefs.getBoolean(KEY_TASK_ASSIST_COLLAPSE_MIGRATED_V1, false)) {
            val currentOverviewHub = prefs.getBoolean(KEY_USE_FLOATING_OVERVIEW_HUB, true)
            val savedExpanded = prefs.getBoolean(KEY_SHOW_RUNNING_TASKS_EXPANDED, true)
            val editor = prefs.edit()
                .putBoolean(KEY_SHOW_RUNNING_TASKS_EXPANDED, true)
                .putBoolean(KEY_TASK_ASSIST_COLLAPSE_MIGRATED_V1, true)
            if (!currentOverviewHub && !savedExpanded) {
                editor.putBoolean(KEY_USE_FLOATING_OVERVIEW_HUB, true)
            }
            editor.apply()
        }
        if (!prefs.contains(KEY_TASK_ASSIST_MODE)) {
            val migratedMode = if (prefs.getBoolean(KEY_USE_FLOATING_OVERVIEW_HUB, true)) {
                TaskAssistMode.TOP_BAR
            } else {
                TaskAssistMode.BOTTOM_BAR
            }
            prefs.edit()
                .putString(KEY_TASK_ASSIST_MODE, migratedMode.key)
                .apply()
        }
        scheduleDraftImageIndexWarmup(currentNamespace())
        scheduleDraftFileIndexWarmup(currentNamespace())
    }

    @Volatile
    var isApplyingGatewayProfile: Boolean = false

    @Volatile
    var onActiveProfileMutated: (() -> Unit)? = null

    private fun currentNamespace(): String =
        com.antigravity.mobile.data.model.GatewayRuntimeState.activeStorageNamespace.trim()

    private fun scopedKey(baseKey: String, namespace: String = currentNamespace()): String {
        val ns = namespace.trim()
        return if (ns.isEmpty()) baseKey else "p_${ns}_$baseKey"
    }

    private fun notifyActiveProfileMutatedIfNeeded() {
        if (!isApplyingGatewayProfile) {
            onActiveProfileMutated?.invoke()
        }
    }

    fun switchStorageNamespace(namespace: String, preserveCredentialCache: Boolean = false) {
        val cleanNs = namespace.trim()
        if (!preserveCredentialCache) {
            memDeviceTokenCache = null
            memDeviceIdCache = null
            memE2eeKeyCache = null
            memCfAccessClientIdCache = null
            memCfAccessClientSecretCache = null
        }
        memDeletedConversations = null
        memMcpServers = null
        memSkills = null
        memDraftImages.evictAll()
        invalidateAndWarmDraftImageIndex(cleanNs)
        invalidateAndWarmDraftFileIndex(cleanNs)
        lastRemoteUIPrefsUpdatedAtMs = 0L
        // Avoid synchronous File.readText() + JSON decode on the Main Thread during gateway switch:
        // hydrate immediately if already warm in memJsonCache, otherwise load on the background IO executor.
        val memCatalogRaw = peekMigratedJsonCache(JSON_CACHE_MODEL_CATALOG, cleanNs)
        if (memCatalogRaw != null) {
            _modelCatalogFlow.value = if (memCatalogRaw === JSON_CACHE_NULL_SENTINEL || memCatalogRaw == JSON_CACHE_NULL_SENTINEL) {
                null
            } else {
                runCatching { draftJson.decodeFromString<ModelsResponse>(memCatalogRaw) }.getOrNull()
            }
        } else {
            _modelCatalogFlow.value = null
            draftImageDiskExecutor.execute {
                val raw = readMigratedJsonCache(KEY_CACHED_MODEL_CATALOG, JSON_CACHE_MODEL_CATALOG, cleanNs)
                val decoded = raw?.let { runCatching { draftJson.decodeFromString<ModelsResponse>(it) }.getOrNull() }
                if (currentNamespace() == cleanNs) {
                    _modelCatalogFlow.value = decoded
                }
            }
        }
        _gatewayPlatformFlow.value = resolveGatewayPlatformFromMemory(cleanNs)
        hydrateGatewayPlatformFromCacheAsync(cleanNs)
        _gatewayBaseUrlFlow.value = gatewayBaseUrl
    }

    private fun enqueueSecurePrefsEdit(
        markPendingClear: Boolean = false,
        block: (SharedPreferences.Editor) -> Unit
    ) {
        val sp = securePrefs ?: return
        if (markPendingClear) {
            pendingSecurePrefsClears.incrementAndGet()
        }
        try {
            draftImageDiskExecutor.execute {
                try {
                    runCatching {
                        val editor = sp.edit()
                        block(editor)
                        editor.apply()
                    }
                } finally {
                    if (markPendingClear) {
                        pendingSecurePrefsClears.decrementAndGet()
                    }
                }
            }
        } catch (t: Throwable) {
            if (markPendingClear) {
                pendingSecurePrefsClears.decrementAndGet()
            }
            throw t
        }
    }

    // MARK: - Per-Profile Secure Credentials & Profile Registry

    fun readLegacyDeviceToken(): String? = deviceToken
    fun readLegacyDeviceId(): String? = deviceId
    fun readLegacyE2eeKeyB64(): String? = e2eeKeyB64

    fun clearLegacyCredentials() {
        securePrefsClearGeneration.incrementAndGet()
        memDeviceTokenCache = CachedSecret(null)
        memDeviceIdCache = CachedSecret(null)
        memE2eeKeyCache = CachedSecret(null)
        memCfAccessClientIdCache = CachedSecret(null)
        memCfAccessClientSecretCache = CachedSecret(null)
        CloudflareAccessAuth.syncActive(null, null, null)
        enqueueSecurePrefsEdit { editor ->
            editor.remove(KEY_DEVICE_TOKEN)
            editor.remove(KEY_DEVICE_ID)
            editor.remove(KEY_E2EE_KEY_B64)
            editor.remove(KEY_CF_ACCESS_CLIENT_ID)
            editor.remove(KEY_CF_ACCESS_CLIENT_SECRET)
        }
    }

    private fun readProfileSecret(profileId: String, key: String): String? {
        val sp = securePrefs ?: return null
        val fullKey = "p_${profileId}_$key"
        memProfileCredentials[fullKey]?.let { return it.value }
        val genBefore = securePrefsClearGeneration.get()
        if (pendingSecurePrefsClears.get() > 0) return null
        val loaded = sp.getString(fullKey, null)
        if (securePrefsClearGeneration.get() != genBefore || pendingSecurePrefsClears.get() > 0) {
            return memProfileCredentials[fullKey]?.value
        }
        memProfileCredentials[fullKey] = CachedSecret(loaded)
        return loaded
    }

    fun readProfileDeviceToken(profileId: String): String? =
        readProfileSecret(profileId, KEY_DEVICE_TOKEN)

    fun readProfileDeviceId(profileId: String): String? =
        readProfileSecret(profileId, KEY_DEVICE_ID)

    fun readProfileE2eeKeyB64(profileId: String): String? =
        readProfileSecret(profileId, KEY_E2EE_KEY_B64)

    fun readProfileCfAccessClientId(profileId: String): String? =
        readProfileSecret(profileId, KEY_CF_ACCESS_CLIENT_ID)

    fun readProfileCfAccessClientSecret(profileId: String): String? =
        readProfileSecret(profileId, KEY_CF_ACCESS_CLIENT_SECRET)

    fun writeProfileCfAccessCredentials(
        profileId: String,
        clientId: String?,
        clientSecret: String?
    ) {
        if (securePrefs == null) return
        val cleanId = CloudflareAccessAuth.sanitizeHeaderValue(clientId)
        val cleanSecret = CloudflareAccessAuth.sanitizeHeaderValue(clientSecret)
        if (cleanId != null && cleanSecret != null) {
            memProfileCredentials["p_${profileId}_$KEY_CF_ACCESS_CLIENT_ID"] = CachedSecret(cleanId)
            memProfileCredentials["p_${profileId}_$KEY_CF_ACCESS_CLIENT_SECRET"] = CachedSecret(cleanSecret)
            enqueueSecurePrefsEdit { editor ->
                editor.putString("p_${profileId}_$KEY_CF_ACCESS_CLIENT_ID", cleanId)
                editor.putString("p_${profileId}_$KEY_CF_ACCESS_CLIENT_SECRET", cleanSecret)
            }
        } else {
            memProfileCredentials["p_${profileId}_$KEY_CF_ACCESS_CLIENT_ID"] = CachedSecret(null)
            memProfileCredentials["p_${profileId}_$KEY_CF_ACCESS_CLIENT_SECRET"] = CachedSecret(null)
            enqueueSecurePrefsEdit { editor ->
                editor.remove("p_${profileId}_$KEY_CF_ACCESS_CLIENT_ID")
                editor.remove("p_${profileId}_$KEY_CF_ACCESS_CLIENT_SECRET")
            }
        }
    }

    fun writeProfileCredentials(
        profileId: String,
        deviceToken: String?,
        deviceId: String?,
        e2eeKeyB64: String?
    ) {
        if (securePrefs == null) return
        if (!deviceToken.isNullOrBlank()) {
            memProfileCredentials["p_${profileId}_$KEY_DEVICE_TOKEN"] = CachedSecret(deviceToken)
        }
        if (!deviceId.isNullOrBlank()) {
            memProfileCredentials["p_${profileId}_$KEY_DEVICE_ID"] = CachedSecret(deviceId)
        }
        if (!e2eeKeyB64.isNullOrBlank()) {
            memProfileCredentials["p_${profileId}_$KEY_E2EE_KEY_B64"] = CachedSecret(e2eeKeyB64)
        }
        enqueueSecurePrefsEdit { editor ->
            if (!deviceToken.isNullOrBlank()) editor.putString("p_${profileId}_$KEY_DEVICE_TOKEN", deviceToken)
            if (!deviceId.isNullOrBlank()) editor.putString("p_${profileId}_$KEY_DEVICE_ID", deviceId)
            if (!e2eeKeyB64.isNullOrBlank()) editor.putString("p_${profileId}_$KEY_E2EE_KEY_B64", e2eeKeyB64)
        }
    }

    fun clearProfileCredentials(profileId: String) {
        securePrefsClearGeneration.incrementAndGet()
        memProfileCredentials["p_${profileId}_$KEY_DEVICE_TOKEN"] = CachedSecret(null)
        memProfileCredentials["p_${profileId}_$KEY_DEVICE_ID"] = CachedSecret(null)
        memProfileCredentials["p_${profileId}_$KEY_E2EE_KEY_B64"] = CachedSecret(null)
        memProfileCredentials["p_${profileId}_$KEY_CF_ACCESS_CLIENT_ID"] = CachedSecret(null)
        memProfileCredentials["p_${profileId}_$KEY_CF_ACCESS_CLIENT_SECRET"] = CachedSecret(null)
        CloudflareAccessAuth.clearProfile(profileId)
        enqueueSecurePrefsEdit { editor ->
            editor.remove("p_${profileId}_$KEY_DEVICE_TOKEN")
            editor.remove("p_${profileId}_$KEY_DEVICE_ID")
            editor.remove("p_${profileId}_$KEY_E2EE_KEY_B64")
            editor.remove("p_${profileId}_$KEY_CF_ACCESS_CLIENT_ID")
            editor.remove("p_${profileId}_$KEY_CF_ACCESS_CLIENT_SECRET")
        }
    }

    fun loadGatewayProfilesJson(): String? = prefs.getString(KEY_GATEWAY_PROFILES_V1, null)

    fun saveGatewayProfilesJson(jsonStr: String) {
        prefs.edit().putString(KEY_GATEWAY_PROFILES_V1, jsonStr).apply()
    }

    var savedActiveProfileId: String?
        get() = prefs.getString(KEY_ACTIVE_GATEWAY_PROFILE_ID_V1, null)
        set(value) {
            if (value.isNullOrBlank()) {
                prefs.edit().remove(KEY_ACTIVE_GATEWAY_PROFILE_ID_V1).apply()
            } else {
                prefs.edit().putString(KEY_ACTIVE_GATEWAY_PROFILE_ID_V1, value).apply()
            }
        }

    fun applyProfile(
        profile: com.antigravity.mobile.data.model.GatewayProfile,
        profileDeviceToken: String?,
        profileDeviceId: String?,
        profileE2eeKeyB64: String?,
        profileCfAccessClientId: String? = readProfileCfAccessClientId(profile.id),
        profileCfAccessClientSecret: String? = readProfileCfAccessClientSecret(profile.id)
    ) {
        isApplyingGatewayProfile = true
        try {
            if (isDemoMode) {
                prefs.edit().putBoolean(KEY_IS_DEMO_MODE, false).apply()
                _isDemoModeFlow.value = false
                DemoGateway.isEnabled = false
            }
            val cleanCfId = CloudflareAccessAuth.sanitizeHeaderValue(profileCfAccessClientId)
            val cleanCfSecret = CloudflareAccessAuth.sanitizeHeaderValue(profileCfAccessClientSecret)
            val effectiveCfId = if (cleanCfId != null && cleanCfSecret != null) cleanCfId else null
            val effectiveCfSecret = if (cleanCfId != null && cleanCfSecret != null) cleanCfSecret else null
            if (securePrefs != null) {
                memDeviceTokenCache = CachedSecret(profileDeviceToken)
                memDeviceIdCache = CachedSecret(profileDeviceId)
                memE2eeKeyCache = CachedSecret(profileE2eeKeyB64)
                memCfAccessClientIdCache = CachedSecret(effectiveCfId)
                memCfAccessClientSecretCache = CachedSecret(effectiveCfSecret)
                enqueueSecurePrefsEdit { secEditor ->
                    if (profileDeviceToken != null) secEditor.putString(KEY_DEVICE_TOKEN, profileDeviceToken) else secEditor.remove(KEY_DEVICE_TOKEN)
                    if (profileDeviceId != null) secEditor.putString(KEY_DEVICE_ID, profileDeviceId) else secEditor.remove(KEY_DEVICE_ID)
                    if (profileE2eeKeyB64 != null) secEditor.putString(KEY_E2EE_KEY_B64, profileE2eeKeyB64) else secEditor.remove(KEY_E2EE_KEY_B64)
                    if (effectiveCfId != null) secEditor.putString(KEY_CF_ACCESS_CLIENT_ID, effectiveCfId) else secEditor.remove(KEY_CF_ACCESS_CLIENT_ID)
                    if (effectiveCfSecret != null) secEditor.putString(KEY_CF_ACCESS_CLIENT_SECRET, effectiveCfSecret) else secEditor.remove(KEY_CF_ACCESS_CLIENT_SECRET)
                }
            } else {
                Log.e("PreferencesManager", "Cannot store profile credentials: EncryptedSharedPreferences unavailable.")
            }
            val cfOrigin = CloudflareAccessAuth.eligibleCustomOrigin(profile)
            CloudflareAccessAuth.syncProfile(profile.id, cfOrigin, effectiveCfId, effectiveCfSecret)
            CloudflareAccessAuth.syncActive(cfOrigin, effectiveCfId, effectiveCfSecret)

            val editor = prefs.edit()
            fun putOrRemove(key: String, v: String?) {
                val clean = v?.trim()?.trimEnd('/')
                if (clean.isNullOrBlank()) editor.remove(key) else editor.putString(key, clean)
            }
            putOrRemove(KEY_GATEWAY_URL, profile.gatewayBaseUrl)
            putOrRemove(KEY_PRIMARY_CLOUD_URL, profile.primaryCloudUrl)
            putOrRemove(KEY_LAN_URL, profile.lanServerUrl)
            putOrRemove(KEY_RELAY_URL, profile.relayServerUrl)
            putOrRemove(KEY_CUSTOM_URL, profile.customServerUrl)
            val plat = profile.platform?.trim()?.lowercase()
            if (plat.isNullOrBlank()) editor.remove(KEY_GATEWAY_PLATFORM) else editor.putString(KEY_GATEWAY_PLATFORM, plat)
            editor.apply()

            _gatewayBaseUrlFlow.value = profile.gatewayBaseUrl?.trim()?.trimEnd('/')?.takeIf { it.isNotBlank() }
            _gatewayPlatformFlow.value = plat?.takeIf { it.isNotBlank() }

            switchStorageNamespace(profile.storageNamespace, preserveCredentialCache = true)
        } finally {
            isApplyingGatewayProfile = false
        }
    }

    fun clearActiveGatewayEndpointsOnly() {
        isApplyingGatewayProfile = true
        try {
            clearLegacyCredentials()
            prefs.edit()
                .remove(KEY_GATEWAY_URL)
                .remove(KEY_PRIMARY_CLOUD_URL)
                .remove(KEY_LAN_URL)
                .remove(KEY_RELAY_URL)
                .remove(KEY_CUSTOM_URL)
                .remove(KEY_GATEWAY_PLATFORM)
                .apply()
            _gatewayPlatformFlow.value = null
            _gatewayBaseUrlFlow.value = null
            _modelCatalogFlow.value = null
        } finally {
            isApplyingGatewayProfile = false
        }
    }

    fun clearStorageForNamespace(namespace: String) {
        val ns = namespace.trim()
        val editor = prefs.edit()
        if (ns.isEmpty()) {
            val allKeys = prefs.all.keys.toList()
            for (k in allKeys) {
                if (k == KEY_CACHED_PROJECTS ||
                    k == KEY_CACHED_CONVERSATIONS ||
                    k == KEY_DRAFT_SESSIONS ||
                    k == KEY_CACHED_MCP_SERVERS ||
                    k == KEY_CACHED_SKILLS ||
                    k == KEY_CACHED_MODEL_CATALOG ||
                    k == KEY_DELETED_CONVERSATIONS ||
                    k == KEY_PINNED_CONVERSATIONS ||
                    k.startsWith(KEY_LAST_VIEW_PREFIX) ||
                    k.startsWith(KEY_DRAFT_TEXT_PREFIX) ||
                    k.startsWith("draft_files_") ||
                    k.startsWith(KEY_DRAFT_IMAGE_METAS_PREFIX) ||
                    k == KEY_DRAFT_SYNC_GLOBAL_REV ||
                    k == KEY_DRAFT_SCOPE_REVS ||
                    k == KEY_DRAFT_REMOVED_ATTACHMENT_IDS ||
                    k == KEY_DRAFT_RICH_TEXT_BY_SCOPE ||
                    k == KEY_DRAFT_KNOWN_ACTIVE_SCOPES ||
                    k.startsWith(KEY_WS_NOTE_PREFIX)
                ) {
                    editor.remove(k)
                }
            }
            draftImageDiskExecutor.execute {
                try {
                    java.io.File(appContext.filesDir, "draft_files").listFiles()?.forEach { f ->
                        if (f.name != "profiles") f.deleteRecursively()
                    }
                    java.io.File(appContext.cacheDir, "draft_images").listFiles()?.forEach { f ->
                        if (f.name != "profiles") f.deleteRecursively()
                    }
                } catch (_: Exception) {}
            }
        } else {
            val safeNs = CacheManager.sanitizeStorageNamespace(ns)
            val prefix = "p_${ns}_"
            for (k in prefs.all.keys.toList()) {
                if (k.startsWith(prefix)) {
                    editor.remove(k)
                }
            }
            draftImageDiskExecutor.execute {
                try {
                    if (safeNs.isNotEmpty()) {
                        CacheManager.resolveContainedChild(
                            java.io.File(appContext.filesDir, "draft_files/profiles"),
                            safeNs
                        )?.deleteRecursively()
                        CacheManager.resolveContainedChild(
                            java.io.File(appContext.cacheDir, "draft_images/profiles"),
                            safeNs
                        )?.deleteRecursively()
                    }
                } catch (_: Exception) {}
            }
        }
        editor.apply()
        jsonCacheGeneration.incrementAndGet()
        val nsPrefix = "$ns:"
        memJsonCache.keys.removeIf { it.startsWith(nsPrefix) }
        for (cacheName in ALL_MIGRATED_JSON_CACHES) {
            memJsonCache["$ns:$cacheName"] = JSON_CACHE_NULL_SENTINEL
        }
        draftImageDiskExecutor.execute {
            CacheManager.clearJsonCacheForNamespace(appContext, ns)
        }
        if (ns == currentNamespace()) {
            memDeletedConversations = null
            memMcpServers = null
            memSkills = null
            memDraftImages.evictAll()
            memDraftTexts.clear()
            pendingDraftTextKeys.clear()
            pendingDraftLocalSessions.clear()
            synchronized(draftImageIndexLock) {
                draftImageIndexNamespace = ns
                draftImageIndexedSafeKeys = mutableSetOf()
            }
            synchronized(draftFileIndexLock) {
                draftFileIndexNamespace = ns
                draftFileIndexedSafeKeys = mutableSetOf()
            }
            _modelCatalogFlow.value = null
        }
    }

    fun containsCachedCascade(cascadeId: String, namespace: String): Boolean {
        if (cascadeId.isBlank()) return false
        val raw = readMigratedJsonCache(KEY_CACHED_CONVERSATIONS, JSON_CACHE_CONVERSATIONS, namespace)
        if (!raw.isNullOrBlank() && raw.contains("\"$cascadeId\"")) {
            return true
        }
        return false
    }

    private val _themeModeFlow = MutableStateFlow(themeMode)
    val themeModeFlow: StateFlow<String> = _themeModeFlow.asStateFlow()

    private val _gatewayPlatformFlow = MutableStateFlow(gatewayPlatform)
    val gatewayPlatformFlow: StateFlow<String?> = _gatewayPlatformFlow.asStateFlow()

    private val _gatewayBaseUrlFlow = MutableStateFlow(gatewayBaseUrl)
    val gatewayBaseUrlFlow: StateFlow<String?> = _gatewayBaseUrlFlow.asStateFlow()

    var isDemoMode: Boolean
        get() = prefs.getBoolean(KEY_IS_DEMO_MODE, false)
        private set(value) {
            prefs.edit().putBoolean(KEY_IS_DEMO_MODE, value).apply()
            _isDemoModeFlow.value = value
        }

    private val _isDemoModeFlow = MutableStateFlow(prefs.getBoolean(KEY_IS_DEMO_MODE, false))
    val isDemoModeFlow: StateFlow<Boolean> = _isDemoModeFlow.asStateFlow()

    fun enterDemoMode() {
        isDemoMode = true
        DemoGateway.isEnabled = true
        DemoGateway.reset()
        _gatewayPlatformFlow.value = "macos"
        _gatewayBaseUrlFlow.value = DemoGateway.BASE_URL
    }

    fun exitDemoMode() {
        isDemoMode = false
        DemoGateway.isEnabled = false
        DemoGateway.reset()
        _gatewayPlatformFlow.value = gatewayPlatform
        _gatewayBaseUrlFlow.value = gatewayBaseUrl
    }

    private val _enableVoiceModeFlow = MutableStateFlow(prefs.getBoolean(KEY_ENABLE_VOICE_MODE, false))
    val enableVoiceModeFlow: StateFlow<Boolean> = _enableVoiceModeFlow.asStateFlow()

    /** 语音连接失败排查气泡是否已展示过（安装后永久只弹一次，解除配对不重置） */
    var hasShownVoiceTroubleshootBubble: Boolean
        get() = prefs.getBoolean(KEY_VOICE_TROUBLESHOOT_BUBBLE_SHOWN, false)
        set(value) {
            prefs.edit().putBoolean(KEY_VOICE_TROUBLESHOOT_BUBBLE_SHOWN, value).apply()
        }

    var weeklyPaceCursorEnabled: Boolean
        get() = prefs.getBoolean(KEY_WEEKLY_PACE_CURSOR, true)
        set(value) {
            prefs.edit().putBoolean(KEY_WEEKLY_PACE_CURSOR, value).apply()
            _weeklyPaceCursorFlow.value = value
            pushRoamingPref { it.updateUIPreferences(weeklyPaceCursor = value) }
        }

    private val _weeklyPaceCursorFlow = MutableStateFlow(weeklyPaceCursorEnabled)
    val weeklyPaceCursorFlow: StateFlow<Boolean> = _weeklyPaceCursorFlow.asStateFlow()

    /** 长按模型选择器的行内是否显示对应额度池剩余百分比（默认开启） */
    var modelPickerQuotaEnabled: Boolean
        get() = prefs.getBoolean(KEY_MODEL_PICKER_QUOTA_ENABLED, true)
        set(value) {
            prefs.edit().putBoolean(KEY_MODEL_PICKER_QUOTA_ENABLED, value).apply()
            _modelPickerQuotaEnabledFlow.value = value
            ModelPickerQuotaCache.enabled.value = value
            pushRoamingPref { it.updateUIPreferences(modelPickerQuotaEnabled = value) }
        }

    private val _modelPickerQuotaEnabledFlow = MutableStateFlow(modelPickerQuotaEnabled)
    val modelPickerQuotaEnabledFlow: StateFlow<Boolean> = _modelPickerQuotaEnabledFlow.asStateFlow()

    /** 模型选择器余量窗口：false = 5h（默认），true = Weekly */
    var modelPickerQuotaWeekly: Boolean
        get() = prefs.getBoolean(KEY_MODEL_PICKER_QUOTA_WEEKLY, false)
        set(value) {
            prefs.edit().putBoolean(KEY_MODEL_PICKER_QUOTA_WEEKLY, value).apply()
            ModelPickerQuotaCache.weekly.value = value
            pushRoamingPref { it.updateUIPreferences(modelPickerQuotaWindow = if (value) "weekly" else "5h") }
        }

    private val modelPickerQuotaPrefsSynced: Unit = run {
        ModelPickerQuotaCache.enabled.value = modelPickerQuotaEnabled
        ModelPickerQuotaCache.weekly.value = modelPickerQuotaWeekly
    }

    var selectedQuotaBucket: QuotaBucketKind
        get() = QuotaBucketKind.fromKey(prefs.getString(KEY_SELECTED_QUOTA_BUCKET, QuotaBucketKind.GEMINI_5H.key))
        set(value) {
            prefs.edit().putString(KEY_SELECTED_QUOTA_BUCKET, value.key).apply()
            _selectedQuotaBucketFlow.value = value
            pushRoamingPref { it.updateUIPreferences(selectedQuotaBucket = value.key) }
        }

    private val _selectedQuotaBucketFlow = MutableStateFlow(selectedQuotaBucket)
    val selectedQuotaBucketFlow: StateFlow<QuotaBucketKind> = _selectedQuotaBucketFlow.asStateFlow()

    /** 新建对话页是否展示快捷启动台（默认关闭；开启后展示快捷指令与常用模板，关闭后切回纯空白态并自动拉起键盘） */
    var newChatLaunchpadEnabled: Boolean
        get() = prefs.getBoolean(KEY_NEW_CHAT_LAUNCHPAD_ENABLED, false)
        set(value) {
            prefs.edit().putBoolean(KEY_NEW_CHAT_LAUNCHPAD_ENABLED, value).apply()
            _newChatLaunchpadEnabledFlow.value = value
            pushRoamingPref { it.updateUIPreferences(newChatLaunchpadEnabled = value) }
        }

    private val _newChatLaunchpadEnabledFlow = MutableStateFlow(newChatLaunchpadEnabled)
    val newChatLaunchpadEnabledFlow: StateFlow<Boolean> = _newChatLaunchpadEnabledFlow.asStateFlow()

    /** 是否在聊天底边栏显示单会话权限胶囊（默认关闭；关闭时仍可长按右上角工具按钮修改当前会话权限） */
    var showInputBarPermissionChip: Boolean
        get() = prefs.getBoolean(KEY_SHOW_INPUT_BAR_PERMISSION_CHIP, false)
        set(value) {
            prefs.edit().putBoolean(KEY_SHOW_INPUT_BAR_PERMISSION_CHIP, value).apply()
            _showInputBarPermissionChipFlow.value = value
            pushRoamingPref { it.updateUIPreferences(showInputBarPermissionChip = value) }
        }

    private val _showInputBarPermissionChipFlow = MutableStateFlow(showInputBarPermissionChip)
    val showInputBarPermissionChipFlow: StateFlow<Boolean> = _showInputBarPermissionChipFlow.asStateFlow()

    /** 点击停止按钮时是否弹窗进行二次确认（默认关闭；开启后所有停止按钮均先弹窗确认，防止误触中断任务） */
    var confirmBeforeStop: Boolean
        get() = prefs.getBoolean(KEY_CONFIRM_BEFORE_STOP, false)
        set(value) {
            prefs.edit().putBoolean(KEY_CONFIRM_BEFORE_STOP, value).apply()
            _confirmBeforeStopFlow.value = value
            pushRoamingPref { it.updateUIPreferences(confirmBeforeStop = value) }
        }

    private val _confirmBeforeStopFlow = MutableStateFlow(confirmBeforeStop)
    val confirmBeforeStopFlow: StateFlow<Boolean> = _confirmBeforeStopFlow.asStateFlow()

    /** 是否将首页会话按工作区折叠为文件夹分组（与 Gateway / iOS / Web 漫游偏好对齐，默认开启） */
    var groupByWorkspace: Boolean
        get() = prefs.getBoolean(KEY_GROUP_BY_WORKSPACE, true)
        set(value) {
            prefs.edit().putBoolean(KEY_GROUP_BY_WORKSPACE, value).apply()
            _groupByWorkspaceFlow.value = value
            pushRoamingPref { it.updateUIPreferences(groupByWorkspace = value) }
        }

    private val _groupByWorkspaceFlow = MutableStateFlow(groupByWorkspace)
    val groupByWorkspaceFlow: StateFlow<Boolean> = _groupByWorkspaceFlow.asStateFlow()

    // MARK: - Home & Chat Interface Preferences (设备本地独立可控)

    /** 首页：工作区折叠分组与抽屉（设备本地，默认关闭） */
    var groupConversationsByWorkspace: Boolean
        get() = prefs.getBoolean(KEY_GROUP_CONVERSATIONS_BY_WORKSPACE, false)
        set(value) {
            prefs.edit().putBoolean(KEY_GROUP_CONVERSATIONS_BY_WORKSPACE, value).apply()
            _groupConversationsByWorkspaceFlow.value = value
        }

    private val _groupConversationsByWorkspaceFlow = MutableStateFlow(groupConversationsByWorkspace)
    val groupConversationsByWorkspaceFlow: StateFlow<Boolean> = _groupConversationsByWorkspaceFlow.asStateFlow()

    /** 首页：状态快捷筛选条（设备本地，默认关闭） */
    var showHomeStatusFilterBar: Boolean
        get() = prefs.getBoolean(KEY_SHOW_HOME_STATUS_FILTER_BAR, false)
        set(value) {
            prefs.edit().putBoolean(KEY_SHOW_HOME_STATUS_FILTER_BAR, value).apply()
            _showHomeStatusFilterBarFlow.value = value
        }

    private val _showHomeStatusFilterBarFlow = MutableStateFlow(showHomeStatusFilterBar)
    val showHomeStatusFilterBarFlow: StateFlow<Boolean> = _showHomeStatusFilterBarFlow.asStateFlow()

    /** 平板/宽屏：大屏左右双栏分屏布局（设备本地，默认开启；关闭后大屏也保持单栏导航） */
    var tabletSplitLayoutEnabled: Boolean
        get() = prefs.getBoolean(KEY_TABLET_SPLIT_LAYOUT_ENABLED, true)
        set(value) {
            prefs.edit().putBoolean(KEY_TABLET_SPLIT_LAYOUT_ENABLED, value).apply()
            _tabletSplitLayoutEnabledFlow.value = value
        }

    private val _tabletSplitLayoutEnabledFlow = MutableStateFlow(tabletSplitLayoutEnabled)
    val tabletSplitLayoutEnabledFlow: StateFlow<Boolean> = _tabletSplitLayoutEnabledFlow.asStateFlow()

    /** 本地历史对话与媒体缓存保留天数（默认 2 天，按时间自动滚动清理） */
    var cacheRetentionDays: Int
        get() = prefs.getInt(KEY_CACHE_RETENTION_DAYS, 2).coerceIn(1, 30)
        set(value) {
            val clamped = value.coerceIn(1, 30)
            prefs.edit().putInt(KEY_CACHE_RETENTION_DAYS, clamped).apply()
            _cacheRetentionDaysFlow.value = clamped
        }

    private val _cacheRetentionDaysFlow = MutableStateFlow(cacheRetentionDays)
    val cacheRetentionDaysFlow: StateFlow<Int> = _cacheRetentionDaysFlow.asStateFlow()

    /** 本地发送/查看媒体缓存上限 MB（默认 1024 MB = 1 GB） */
    var mediaCacheMaxMB: Int
        get() = prefs.getInt(KEY_MEDIA_CACHE_MAX_MB, 1024).coerceIn(100, 4096)
        set(value) {
            val clamped = value.coerceIn(100, 4096)
            prefs.edit().putInt(KEY_MEDIA_CACHE_MAX_MB, clamped).apply()
            _mediaCacheMaxMBFlow.value = clamped
        }

    private val _mediaCacheMaxMBFlow = MutableStateFlow(mediaCacheMaxMB)
    val mediaCacheMaxMBFlow: StateFlow<Int> = _mediaCacheMaxMBFlow.asStateFlow()

    /** 首页：会话卡片 Git 分支标签（设备本地，默认关闭） */
    var showConversationBranchBadge: Boolean
        get() = prefs.getBoolean(KEY_SHOW_CONVERSATION_BRANCH_BADGE, false)
        set(value) {
            prefs.edit().putBoolean(KEY_SHOW_CONVERSATION_BRANCH_BADGE, value).apply()
            _showConversationBranchBadgeFlow.value = value
        }

    private val _showConversationBranchBadgeFlow = MutableStateFlow(showConversationBranchBadge)
    val showConversationBranchBadgeFlow: StateFlow<Boolean> = _showConversationBranchBadgeFlow.asStateFlow()

    /** 多主机首页大标题显示当前活跃主机名（设备本地，默认关闭；仅在已配对 ≥ 2 台主机且非演示模式时生效） */
    var showActiveHostAsHomeTitle: Boolean
        get() = prefs.getBoolean(KEY_SHOW_ACTIVE_HOST_AS_HOME_TITLE, false)
        set(value) {
            prefs.edit().putBoolean(KEY_SHOW_ACTIVE_HOST_AS_HOME_TITLE, value).apply()
            _showActiveHostAsHomeTitleFlow.value = value
        }

    private val _showActiveHostAsHomeTitleFlow = MutableStateFlow(showActiveHostAsHomeTitle)
    val showActiveHostAsHomeTitleFlow: StateFlow<Boolean> = _showActiveHostAsHomeTitleFlow.asStateFlow()

    /** 对话界面：任务辅助形态（顶栏徽标 / 悬浮胶囊 / 底部任务栏；设备本地，新装与原概览浮层默认升级为顶栏徽标） */
    var taskAssistMode: TaskAssistMode
        get() {
            val stored = prefs.getString(KEY_TASK_ASSIST_MODE, null)
            if (stored != null) return TaskAssistMode.fromKey(stored)
            return if (prefs.getBoolean(KEY_USE_FLOATING_OVERVIEW_HUB, true)) {
                TaskAssistMode.TOP_BAR
            } else {
                TaskAssistMode.BOTTOM_BAR
            }
        }
        set(value) {
            prefs.edit()
                .putString(KEY_TASK_ASSIST_MODE, value.key)
                .putBoolean(KEY_USE_FLOATING_OVERVIEW_HUB, value.usesOverviewHub)
                .apply()
            _taskAssistModeFlow.value = value
            _useFloatingOverviewHubFlow.value = value.usesOverviewHub
        }

    private val _taskAssistModeFlow = MutableStateFlow(taskAssistMode)
    val taskAssistModeFlow: StateFlow<TaskAssistMode> = _taskAssistModeFlow.asStateFlow()

    /** 对话界面：是否启用右上角「概览」浮层体系（兼容派生属性，与 taskAssistMode 双向同步） */
    var useFloatingOverviewHub: Boolean
        get() = taskAssistMode.usesOverviewHub
        set(value) {
            val nextMode = when {
                !value -> TaskAssistMode.BOTTOM_BAR
                taskAssistMode == TaskAssistMode.BOTTOM_BAR -> TaskAssistMode.TOP_BAR
                else -> taskAssistMode
            }
            taskAssistMode = nextMode
        }

    private val _useFloatingOverviewHubFlow = MutableStateFlow(useFloatingOverviewHub)
    val useFloatingOverviewHubFlow: StateFlow<Boolean> = _useFloatingOverviewHubFlow.asStateFlow()

    /** 对话界面：轻量气泡附件菜单（设备本地，默认关闭） */
    var useGlassAttachmentPopover: Boolean
        get() = prefs.getBoolean(KEY_USE_GLASS_ATTACHMENT_POPOVER, false)
        set(value) {
            prefs.edit().putBoolean(KEY_USE_GLASS_ATTACHMENT_POPOVER, value).apply()
            _useGlassAttachmentPopoverFlow.value = value
        }

    private val _useGlassAttachmentPopoverFlow = MutableStateFlow(useGlassAttachmentPopover)
    val useGlassAttachmentPopoverFlow: StateFlow<Boolean> = _useGlassAttachmentPopoverFlow.asStateFlow()

    /** 对话界面：底部 24pt 悬浮输入框与快捷「忽略」操作（工作台子选项，默认关闭，须手动单独开启） */
    var useFloatingComposer: Boolean
        get() = prefs.getBoolean(KEY_USE_FLOATING_COMPOSER, false)
        set(value) {
            prefs.edit().putBoolean(KEY_USE_FLOATING_COMPOSER, value).apply()
            _useFloatingComposerFlow.value = value
        }

    private val _useFloatingComposerFlow = MutableStateFlow(useFloatingComposer)
    val useFloatingComposerFlow: StateFlow<Boolean> = _useFloatingComposerFlow.asStateFlow()

    /** 显示设置：队列合并发送（默认关闭，关闭保持经典上游队列直通；开启同步至网关 /gateway/queue-mode） */
    var managedQueueMergeEnabled: Boolean
        get() = prefs.getBoolean(KEY_MANAGED_QUEUE_MERGE_ENABLED, false)
        set(value) {
            prefs.edit().putBoolean(KEY_MANAGED_QUEUE_MERGE_ENABLED, value).apply()
            _managedQueueMergeEnabledFlow.value = value
        }

    private val _managedQueueMergeEnabledFlow = MutableStateFlow(managedQueueMergeEnabled)
    val managedQueueMergeEnabledFlow: StateFlow<Boolean> = _managedQueueMergeEnabledFlow.asStateFlow()

    /** 运行中发送消息策略（与桌面端 queuedMessageDeliveryStrategy 双向同步："immediate" | "queue"） */
    var messageDeliveryStrategy: String
        get() = when (prefs.getString(KEY_MESSAGE_DELIVERY_STRATEGY, "queue")) {
            "immediate" -> "immediate"
            else -> "queue"
        }
        set(value) {
            val norm = if (value == "immediate") "immediate" else "queue"
            prefs.edit().putString(KEY_MESSAGE_DELIVERY_STRATEGY, norm).apply()
            _messageDeliveryStrategyFlow.value = norm
        }

    private val _messageDeliveryStrategyFlow = MutableStateFlow(messageDeliveryStrategy)
    val messageDeliveryStrategyFlow: StateFlow<String> = _messageDeliveryStrategyFlow.asStateFlow()

    var cockpitEmailMasked: Boolean
        get() = prefs.getBoolean(KEY_COCKPIT_EMAIL_MASKED, false)
        set(value) {
            prefs.edit().putBoolean(KEY_COCKPIT_EMAIL_MASKED, value).apply()
            _cockpitEmailMaskedFlow.value = value
            pushRoamingPref { it.updateUIPreferences(cockpitEmailMasked = value) }
        }

    private val _cockpitEmailMaskedFlow = MutableStateFlow(cockpitEmailMasked)
    val cockpitEmailMaskedFlow: StateFlow<Boolean> = _cockpitEmailMaskedFlow.asStateFlow()

    /** 首页会话列表排序方式："recent"（最近活跃，默认）或 "created"（创建时间，不因运行态跳动）。 */
    var conversationSortOrder: String
        get() = when (prefs.getString(KEY_CONVERSATION_SORT_ORDER, SORT_ORDER_RECENT)) {
            SORT_ORDER_CREATED -> SORT_ORDER_CREATED
            else -> SORT_ORDER_RECENT
        }
        set(value) {
            val normalized = if (value == SORT_ORDER_CREATED) SORT_ORDER_CREATED else SORT_ORDER_RECENT
            prefs.edit().putString(KEY_CONVERSATION_SORT_ORDER, normalized).apply()
            _conversationSortOrderFlow.value = normalized
        }

    private val _conversationSortOrderFlow = MutableStateFlow(conversationSortOrder)
    val conversationSortOrderFlow: StateFlow<String> = _conversationSortOrderFlow.asStateFlow()

    init {
        // H-2: If legacy plaintext preferences held credentials, migrate to securePrefs and purge from plaintext
        val legacyToken = prefs.getString(KEY_DEVICE_TOKEN, null)
        if (!legacyToken.isNullOrBlank()) {
            if (securePrefs != null) {
                enqueueSecurePrefsEdit { it.putString(KEY_DEVICE_TOKEN, legacyToken) }
                memDeviceTokenCache = CachedSecret(legacyToken)
            } else {
                memDeviceTokenCache = null
            }
            prefs.edit().remove(KEY_DEVICE_TOKEN).apply()
        }
        val legacyId = prefs.getString(KEY_DEVICE_ID, null)
        if (!legacyId.isNullOrBlank()) {
            if (securePrefs != null) {
                enqueueSecurePrefsEdit { it.putString(KEY_DEVICE_ID, legacyId) }
                memDeviceIdCache = CachedSecret(legacyId)
            } else {
                memDeviceIdCache = null
            }
            prefs.edit().remove(KEY_DEVICE_ID).apply()
        }

        // Purge legacy customServerUrl if it was erroneously populated with LAN or cloud/gateway URLs
        val legacyCustom = prefs.getString(KEY_CUSTOM_URL, null)?.trim()?.trimEnd('/')
        if (!legacyCustom.isNullOrBlank()) {
            val lan = prefs.getString(KEY_LAN_URL, null)?.trim()?.trimEnd('/')
            val cloud = prefs.getString(KEY_PRIMARY_CLOUD_URL, null)?.trim()?.trimEnd('/')
            if (legacyCustom.equals(lan, ignoreCase = true) ||
                (!cloud.isNullOrBlank() && legacyCustom.equals(cloud, ignoreCase = true)) ||
                legacyCustom.endsWith(".mgy.jiuge.space", ignoreCase = true)) {
                prefs.edit().remove(KEY_CUSTOM_URL).apply()
            }
        }
        _gatewayPlatformFlow.value = gatewayPlatform
        hydrateGatewayPlatformFromCacheAsync(currentNamespace())
        _gatewayBaseUrlFlow.value = gatewayBaseUrl
        // Android always follows the system language (matching iOS); clear any legacy manual
        // override so upgraded installs immediately track system locale without getting stuck.
        if (prefs.contains(KEY_APP_LANGUAGE)) {
            prefs.edit().remove(KEY_APP_LANGUAGE).apply()
        }
        com.antigravity.mobile.ui.util.L10n.setLanguagePreference("system")
    }

    private fun inferPlatformFromProjectsJson(projects: String?): String? {
        if (projects.isNullOrBlank()) return null
        return when {
            projects.contains(":\\\\") || projects.contains(":/") || projects.contains(":\\") -> "windows"
            projects.contains("/Users/") -> "darwin"
            projects.contains("/home/") -> "linux"
            else -> null
        }
    }

    private fun hydrateGatewayPlatformFromCacheAsync(namespace: String = currentNamespace()) {
        if (!prefs.getString(KEY_GATEWAY_PLATFORM, null).isNullOrBlank()) return
        val cleanNs = namespace.trim()
        val memProjects = peekMigratedJsonCache(JSON_CACHE_PROJECTS, cleanNs)
        if (memProjects != null) {
            if (memProjects !== JSON_CACHE_NULL_SENTINEL && memProjects != JSON_CACHE_NULL_SENTINEL) {
                inferPlatformFromProjectsJson(memProjects)?.let { inferred ->
                    if (currentNamespace() == cleanNs && _gatewayPlatformFlow.value.isNullOrBlank()) {
                        _gatewayPlatformFlow.value = inferred
                    }
                }
            }
            return
        }
        val genBefore = jsonCacheGeneration.get()
        draftImageDiskExecutor.execute {
            if (jsonCacheGeneration.get() != genBefore) return@execute
            if (currentNamespace() != cleanNs) return@execute
            if (!prefs.getString(KEY_GATEWAY_PLATFORM, null).isNullOrBlank()) return@execute
            val raw = readMigratedJsonCache(KEY_CACHED_PROJECTS, JSON_CACHE_PROJECTS, cleanNs)
            if (jsonCacheGeneration.get() != genBefore) return@execute
            val inferred = inferPlatformFromProjectsJson(raw)
            if (inferred != null && currentNamespace() == cleanNs && _gatewayPlatformFlow.value.isNullOrBlank()) {
                _gatewayPlatformFlow.value = inferred
            }
        }
    }

    private fun resolveGatewayPlatformFromMemory(namespace: String = currentNamespace()): String? {
        val saved = prefs.getString(KEY_GATEWAY_PLATFORM, null)
        if (!saved.isNullOrBlank()) return saved
        // Heuristic fallback without synchronous disk I/O (safe on Main Thread / StrictMode):
        // only inspect the warm in-memory projects cache; disk-backed cold hydration runs async.
        val memProjects = peekMigratedJsonCache(JSON_CACHE_PROJECTS, namespace)
        if (memProjects != null &&
            memProjects !== JSON_CACHE_NULL_SENTINEL &&
            memProjects != JSON_CACHE_NULL_SENTINEL
        ) {
            return inferPlatformFromProjectsJson(memProjects)
        }
        return null
    }

    var gatewayPlatform: String?
        get() = resolveGatewayPlatformFromMemory()
        set(value) {
            val clean = value?.trim()?.lowercase()
            if (clean.isNullOrBlank()) {
                prefs.edit().remove(KEY_GATEWAY_PLATFORM).apply()
            } else {
                val normalized = when (clean) {
                    "darwin", "macos", "mac" -> "darwin"
                    "windows", "win" -> "windows"
                    "linux" -> "linux"
                    else -> clean
                }
                prefs.edit().putString(KEY_GATEWAY_PLATFORM, normalized).apply()
            }
            _gatewayPlatformFlow.value = gatewayPlatform
            notifyActiveProfileMutatedIfNeeded()
        }

    val gatewayPlatformDisplayName: String
        get() = when (gatewayPlatform?.lowercase()) {
            "windows", "win" -> "Windows 网关".loc
            "darwin", "macos", "mac" -> "Mac 网关".loc
            "linux" -> "Linux 网关".loc
            else -> "电脑网关".loc
        }

    var gatewayBaseUrl: String?
        get() = if (isDemoMode) DemoGateway.BASE_URL else prefs.getString(KEY_GATEWAY_URL, null)
        set(value) {
            val clean = value?.trimEnd('/')
            if (!clean.isNullOrBlank() && !DemoGateway.isDemoBaseUrl(clean) && isDemoMode) {
                isDemoMode = false
                DemoGateway.isEnabled = false
            }
            prefs.edit().putString(KEY_GATEWAY_URL, clean).apply()
            _gatewayBaseUrlFlow.value = clean
            notifyActiveProfileMutatedIfNeeded()
        }

    var deviceToken: String?
        get() {
            val sp = securePrefs ?: return null
            memDeviceTokenCache?.let { return it.value }
            val genBefore = securePrefsClearGeneration.get()
            if (pendingSecurePrefsClears.get() > 0) return null
            val loaded = sp.getString(KEY_DEVICE_TOKEN, null)
            if (securePrefsClearGeneration.get() != genBefore || pendingSecurePrefsClears.get() > 0) {
                return memDeviceTokenCache?.value
            }
            memDeviceTokenCache = CachedSecret(loaded)
            return loaded
        }
        set(value) {
            if (securePrefs != null) {
                memDeviceTokenCache = CachedSecret(value)
                enqueueSecurePrefsEdit { editor ->
                    if (value != null) editor.putString(KEY_DEVICE_TOKEN, value) else editor.remove(KEY_DEVICE_TOKEN)
                }
            } else {
                Log.e("PreferencesManager", "Cannot store deviceToken: EncryptedSharedPreferences unavailable. Refusing plain storage.")
            }
        }

    var deviceId: String?
        get() {
            val sp = securePrefs ?: return null
            memDeviceIdCache?.let { return it.value }
            val genBefore = securePrefsClearGeneration.get()
            if (pendingSecurePrefsClears.get() > 0) return null
            val loaded = sp.getString(KEY_DEVICE_ID, null)
            if (securePrefsClearGeneration.get() != genBefore || pendingSecurePrefsClears.get() > 0) {
                return memDeviceIdCache?.value
            }
            memDeviceIdCache = CachedSecret(loaded)
            return loaded
        }
        set(value) {
            if (securePrefs != null) {
                memDeviceIdCache = CachedSecret(value)
                enqueueSecurePrefsEdit { editor ->
                    if (value != null) editor.putString(KEY_DEVICE_ID, value) else editor.remove(KEY_DEVICE_ID)
                }
            } else {
                Log.e("PreferencesManager", "Cannot store deviceId: EncryptedSharedPreferences unavailable.")
            }
        }

    var e2eeKeyB64: String?
        get() {
            val sp = securePrefs ?: return null
            memE2eeKeyCache?.let { return it.value }
            val genBefore = securePrefsClearGeneration.get()
            if (pendingSecurePrefsClears.get() > 0) return null
            val loaded = sp.getString(KEY_E2EE_KEY_B64, null)
            if (securePrefsClearGeneration.get() != genBefore || pendingSecurePrefsClears.get() > 0) {
                return memE2eeKeyCache?.value
            }
            memE2eeKeyCache = CachedSecret(loaded)
            return loaded
        }
        set(value) {
            if (securePrefs != null) {
                memE2eeKeyCache = CachedSecret(value)
                enqueueSecurePrefsEdit { editor ->
                    if (value != null) editor.putString(KEY_E2EE_KEY_B64, value) else editor.remove(KEY_E2EE_KEY_B64)
                }
            } else {
                Log.e("PreferencesManager", "Cannot store e2eeKeyB64: EncryptedSharedPreferences unavailable.")
            }
        }

    var themeMode: String
        get() {
            val raw = prefs.getString(KEY_THEME_MODE, "system") ?: "system"
            return if (raw == "nord") "dark" else raw
        }
        set(value) {
            val normalized = if (value == "nord") "dark" else value
            prefs.edit().putString(KEY_THEME_MODE, normalized).apply()
            _themeModeFlow.value = normalized
        }

    var shareCardSkinId: String
        get() = prefs.getString(KEY_SHARE_CARD_SKIN_ID, "auto") ?: "auto"
        set(value) {
            prefs.edit().putString(KEY_SHARE_CARD_SKIN_ID, value).apply()
            pushRoamingPref { it.updateUIPreferences(shareCardSkinId = value) }
        }

    var displayCurrency: String
        get() = com.antigravity.mobile.data.model.DisplayCurrencyFormatter.normalize(
            prefs.getString(KEY_DISPLAY_CURRENCY, "auto")
        )
        set(value) {
            val norm = com.antigravity.mobile.data.model.DisplayCurrencyFormatter.normalize(value)
            prefs.edit().putString(KEY_DISPLAY_CURRENCY, norm).apply()
            _displayCurrencyFlow.value = norm
            pushRoamingPref { it.updateUIPreferences(displayCurrency = norm) }
        }

    private val _displayCurrencyFlow = MutableStateFlow(displayCurrency)
    val displayCurrencyFlow: StateFlow<String> = _displayCurrencyFlow.asStateFlow()

    /** Token 历史页用户手动选择过的图表类型（空字符串表示自动按活跃天数决定） */
    var tokenHistoryChartType: String
        get() = prefs.getString(KEY_TOKEN_HISTORY_CHART_TYPE, "") ?: ""
        set(value) {
            prefs.edit().putString(KEY_TOKEN_HISTORY_CHART_TYPE, value).apply()
        }

    fun resolvedShareCardSkin(isSystemDark: Boolean): com.antigravity.mobile.ui.theme.ThemePreset {
        val saved = shareCardSkinId
        if (saved != "auto") {
            com.antigravity.mobile.ui.theme.ThemePresetCatalog.curatedSkins
                .firstOrNull { it.id == saved }
                ?.let { return it }
        }
        val followDark = when (themeMode.lowercase()) {
            "dark" -> true
            "light" -> false
            else -> isSystemDark
        }
        return if (followDark) {
            com.antigravity.mobile.ui.theme.ThemePresetCatalog.defaultDark
        } else {
            com.antigravity.mobile.ui.theme.ThemePresetCatalog.defaultLight
        }
    }

    var fontSizeScale: String
        get() = prefs.getString(KEY_FONT_SIZE_SCALE, "standard") ?: "standard"
        set(value) {
            prefs.edit().putString(KEY_FONT_SIZE_SCALE, value).apply()
            _fontSizeScaleFlow.value = value
        }

    private val _fontSizeScaleFlow = MutableStateFlow(fontSizeScale)
    val fontSizeScaleFlow: StateFlow<String> = _fontSizeScaleFlow.asStateFlow()

    /** 对话界面：展开工具执行详情（默认开启；关闭后收起为单行摘要） */
    var showToolDetails: Boolean
        get() = prefs.getBoolean(KEY_SHOW_TOOL_DETAILS, true)
        set(value) {
            prefs.edit().putBoolean(KEY_SHOW_TOOL_DETAILS, value).apply()
            _showToolDetailsFlow.value = value
            pushRoamingPref { it.updateUIPreferences(showToolDetails = value) }
        }

    private val _showToolDetailsFlow = MutableStateFlow(showToolDetails)
    val showToolDetailsFlow: StateFlow<Boolean> = _showToolDetailsFlow.asStateFlow()

    /** 对话界面：完整展示底部运行任务辅助栏（默认开启；关闭后单行折叠并保留终止按钮） */
    var showRunningTasksExpanded: Boolean
        get() = prefs.getBoolean(KEY_SHOW_RUNNING_TASKS_EXPANDED, true)
        set(value) {
            prefs.edit().putBoolean(KEY_SHOW_RUNNING_TASKS_EXPANDED, value).apply()
            _showRunningTasksExpandedFlow.value = value
            pushRoamingPref { it.updateUIPreferences(showRunningTasksExpanded = value) }
        }

    private val _showRunningTasksExpandedFlow = MutableStateFlow(showRunningTasksExpanded)
    val showRunningTasksExpandedFlow: StateFlow<Boolean> = _showRunningTasksExpandedFlow.asStateFlow()

    /** 对话界面：顶栏常驻上下文胶囊（默认开启；关闭后仅在 ≥ 70% 或预警时显示） */
    var showAlwaysContextMeter: Boolean
        get() = prefs.getBoolean(KEY_SHOW_ALWAYS_CONTEXT_METER, true)
        set(value) {
            prefs.edit().putBoolean(KEY_SHOW_ALWAYS_CONTEXT_METER, value).apply()
            _showAlwaysContextMeterFlow.value = value
            pushRoamingPref { it.updateUIPreferences(showAlwaysContextMeter = value) }
        }

    private val _showAlwaysContextMeterFlow = MutableStateFlow(showAlwaysContextMeter)
    val showAlwaysContextMeterFlow: StateFlow<Boolean> = _showAlwaysContextMeterFlow.asStateFlow()

    private fun pushRoamingPref(call: suspend (ApiClient) -> Result<com.antigravity.mobile.data.model.RoamingUIPreferences>) {
        if (isApplyingRemoteUIPrefs || !isPaired() || isDemoMode || DemoGateway.isEnabled) return
        val client = ApiClient.defaultInstance ?: return
        roamingSyncScope.launch {
            call(client).onSuccess { resp ->
                if (resp.updatedAtMs > lastRemoteUIPrefsUpdatedAtMs) {
                    lastRemoteUIPrefsUpdatedAtMs = resp.updatedAtMs
                }
            }
        }
    }

    suspend fun syncUIPreferencesFromGateway() {
        if (!isPaired() || isDemoMode || DemoGateway.isEnabled) return
        val client = ApiClient.defaultInstance ?: return
        client.fetchQueueModeState().onSuccess { qState ->
            if (messageDeliveryStrategy != qState.deliveryStrategy) {
                messageDeliveryStrategy = qState.deliveryStrategy
            }
            if (managedQueueMergeEnabled != qState.enabled) {
                managedQueueMergeEnabled = qState.enabled
            }
        }
        client.fetchUIPreferences().onSuccess { remote ->
            if (remote.updatedAtMs == 0L) {
                client.updateUIPreferences(
                    showToolDetails = showToolDetails,
                    showRunningTasksExpanded = showRunningTasksExpanded,
                    showAlwaysContextMeter = showAlwaysContextMeter,
                    newChatLaunchpadEnabled = newChatLaunchpadEnabled,
                    weeklyPaceCursor = weeklyPaceCursorEnabled,
                    modelPickerQuotaEnabled = modelPickerQuotaEnabled,
                    modelPickerQuotaWindow = if (modelPickerQuotaWeekly) "weekly" else "5h",
                    showInputBarPermissionChip = showInputBarPermissionChip,
                    confirmBeforeStop = confirmBeforeStop,
                    selectedQuotaBucket = selectedQuotaBucket.key,
                    cockpitEmailMasked = cockpitEmailMasked,
                    shareCardSkinId = shareCardSkinId,
                    displayCurrency = displayCurrency,
                    ifUnsetOnly = true
                ).onSuccess { seeded ->
                    if (seeded.updatedAtMs > 0L) {
                        if (seeded.updatedAtMs > lastRemoteUIPrefsUpdatedAtMs) {
                            lastRemoteUIPrefsUpdatedAtMs = seeded.updatedAtMs
                        }
                        // Always reconcile against returned server snapshot so losing a first-seed race converges immediately.
                        applyRemoteUIPreferences(seeded)
                    }
                }
                return
            }
            if (remote.updatedAtMs <= lastRemoteUIPrefsUpdatedAtMs) return
            lastRemoteUIPrefsUpdatedAtMs = remote.updatedAtMs
            applyRemoteUIPreferences(remote)
        }
    }

    internal fun applyRemoteUIPreferences(remote: com.antigravity.mobile.data.model.RoamingUIPreferences) {
        isApplyingRemoteUIPrefs = true
        try {
            if (showToolDetails != remote.showToolDetails) showToolDetails = remote.showToolDetails
            // Retired single-line collapse preference: keep bottom task bar expanded regardless of stale remote false.
            if (!showRunningTasksExpanded) showRunningTasksExpanded = true
            if (showAlwaysContextMeter != remote.showAlwaysContextMeter) showAlwaysContextMeter = remote.showAlwaysContextMeter
            if (newChatLaunchpadEnabled != remote.newChatLaunchpadEnabled) newChatLaunchpadEnabled = remote.newChatLaunchpadEnabled
            if (weeklyPaceCursorEnabled != remote.weeklyPaceCursor) weeklyPaceCursorEnabled = remote.weeklyPaceCursor
            if (modelPickerQuotaEnabled != remote.modelPickerQuotaEnabled) modelPickerQuotaEnabled = remote.modelPickerQuotaEnabled
            val remoteWeekly = remote.modelPickerQuotaWindow.equals("weekly", ignoreCase = true)
            if (modelPickerQuotaWeekly != remoteWeekly) modelPickerQuotaWeekly = remoteWeekly
            if (showInputBarPermissionChip != remote.showInputBarPermissionChip) showInputBarPermissionChip = remote.showInputBarPermissionChip
            remote.confirmBeforeStop?.let { if (confirmBeforeStop != it) confirmBeforeStop = it }
            // Workbench Mode toggles (including groupConversationsByWorkspace) are strictly device-local
            // and must never be overwritten by remote Desktop ui-prefs.
            val bucket = QuotaBucketKind.fromKey(remote.selectedQuotaBucket)
            if (selectedQuotaBucket != bucket) selectedQuotaBucket = bucket
            if (cockpitEmailMasked != remote.cockpitEmailMasked) cockpitEmailMasked = remote.cockpitEmailMasked
            if (remote.shareCardSkinId.isNotBlank() && shareCardSkinId != remote.shareCardSkinId) {
                shareCardSkinId = remote.shareCardSkinId
            }
            if (remote.displayCurrency.isNotBlank()) {
                val normCur = com.antigravity.mobile.data.model.DisplayCurrencyFormatter.normalize(remote.displayCurrency)
                if (displayCurrency != normCur) {
                    displayCurrency = normCur
                }
            }
            // App language on Android always follows the system locale (matching iOS) and must
            // never be overridden by cross-client roaming remote.appLanguage.
        } finally {
            isApplyingRemoteUIPrefs = false
        }
    }

    private fun legacyFavorite1Seed(): String {
        val g = prefs.getString(KEY_DEFAULT_GEMINI_MODEL, null)?.takeIf { it.isNotBlank() } ?: ModelDefaults.FALLBACK_GEMINI
        val c = prefs.getString(KEY_DEFAULT_CLAUDE_MODEL, null)?.takeIf { it.isNotBlank() } ?: ModelDefaults.FALLBACK_CLAUDE
        val o = prefs.getString(KEY_DEFAULT_ORCHESTRATOR_MODEL, null)?.takeIf { it.isNotBlank() } ?: ModelDefaults.FALLBACK_ORCHESTRATOR
        return when (prefs.getString(KEY_DEFAULT_NEW_SESSION_PROVIDER, "gemini")) {
            "claude" -> c
            "orchestrator" -> o
            else -> g
        }
    }

    private fun legacyFavorite2Seed(): String {
        val g = prefs.getString(KEY_DEFAULT_GEMINI_MODEL, null)?.takeIf { it.isNotBlank() } ?: ModelDefaults.FALLBACK_GEMINI
        val c = prefs.getString(KEY_DEFAULT_CLAUDE_MODEL, null)?.takeIf { it.isNotBlank() } ?: ModelDefaults.FALLBACK_CLAUDE
        return if (legacyFavorite1Seed().equals(c, ignoreCase = true)) g else c
    }

    /** 「常用模型 1」（全模型全思考强度可选；进入新会话首选模型）。 */
    var favoriteModel1: String
        get() = prefs.getString(KEY_FAVORITE_MODEL_1, null)?.takeIf { it.isNotBlank() } ?: legacyFavorite1Seed()
        set(value) {
            val trimmed = value.trim()
            prefs.edit().putString(KEY_FAVORITE_MODEL_1, trimmed).apply()
            _favoriteModel1Flow.value = trimmed.ifBlank { ModelDefaults.FALLBACK_GEMINI }
        }

    private val _favoriteModel1Flow = MutableStateFlow(favoriteModel1)
    val favoriteModel1Flow: StateFlow<String> = _favoriteModel1Flow.asStateFlow()

    /** 「常用模型 2」（全模型全思考强度可选；单击胶囊与常用模型 1 快速切换）。 */
    var favoriteModel2: String
        get() = prefs.getString(KEY_FAVORITE_MODEL_2, null)?.takeIf { it.isNotBlank() } ?: legacyFavorite2Seed()
        set(value) {
            val trimmed = value.trim()
            prefs.edit().putString(KEY_FAVORITE_MODEL_2, trimmed).apply()
            _favoriteModel2Flow.value = trimmed.ifBlank { ModelDefaults.FALLBACK_CLAUDE }
        }

    private val _favoriteModel2Flow = MutableStateFlow(favoriteModel2)
    val favoriteModel2Flow: StateFlow<String> = _favoriteModel2Flow.asStateFlow()

    val defaultNewSessionModel: String
        get() = favoriteModel1

    val cachedModelCatalog: ModelsResponse?
        get() {
            val raw = readMigratedJsonCache(KEY_CACHED_MODEL_CATALOG, JSON_CACHE_MODEL_CATALOG) ?: return null
            return runCatching { draftJson.decodeFromString<ModelsResponse>(raw) }.getOrNull()
        }

    private val _modelCatalogFlow = MutableStateFlow(cachedModelCatalog)
    val modelCatalogFlow: StateFlow<ModelsResponse?> = _modelCatalogFlow.asStateFlow()

    fun updateModelCatalog(catalog: ModelsResponse, allowAdoptRemote: Boolean = true) {
        _modelCatalogFlow.value = catalog
        runCatching { draftJson.encodeToString(catalog) }.getOrNull()?.let { encoded ->
            writeMigratedJsonCache(KEY_CACHED_MODEL_CATALOG, JSON_CACHE_MODEL_CATALOG, encoded)
        }
        if (!allowAdoptRemote) return
        val remote = catalog.modelPreferences
        if (remote?.customized == true) {
            DiscoveryTooltipManager.markFavoriteModelsTipSeen(appContext)
        }
        val candidate1 = if (remote?.customized == true && remote.favoriteModel1.isNotBlank()) {
            remote.favoriteModel1.trim()
        } else {
            favoriteModel1
        }
        val candidate2 = if (remote?.customized == true && remote.favoriteModel2.isNotBlank()) {
            remote.favoriteModel2.trim()
        } else {
            favoriteModel2
        }
        val fav1 = ModelDefaults.validatedFavorite(
            saved = candidate1,
            fallback = ModelDefaults.FALLBACK_GEMINI,
            avoid = null,
            catalog = catalog
        )
        if (fav1 != favoriteModel1) favoriteModel1 = fav1
        val fav2 = ModelDefaults.validatedFavorite(
            saved = candidate2,
            fallback = ModelDefaults.FALLBACK_CLAUDE,
            avoid = fav1,
            catalog = catalog
        )
        if (fav2 != favoriteModel2) favoriteModel2 = fav2
    }

    /** 升级过渡：网关尚无任何已保存常用模型，但本机已有用户自定义的首选/次选模型时返回 true，供一次性静默迁移（ifUnset）。 */
    fun shouldSeedModelPreferencesToGateway(catalog: ModelsResponse): Boolean {
        val remote = catalog.modelPreferences ?: return false
        if (!catalog.live || remote.customized) return false
        val default1 = catalog.defaults["gemini"] ?: ModelDefaults.FALLBACK_GEMINI
        val default2 = catalog.defaults["claude"] ?: ModelDefaults.FALLBACK_CLAUDE
        val cur1 = favoriteModel1
        val cur2 = favoriteModel2
        val isCustom1 = !cur1.equals(ModelDefaults.FALLBACK_GEMINI, ignoreCase = true) &&
            !cur1.equals(default1, ignoreCase = true)
        val isCustom2 = !cur2.equals(ModelDefaults.FALLBACK_CLAUDE, ignoreCase = true) &&
            !cur2.equals(default2, ignoreCase = true)
        if (isCustom1 || isCustom2) {
            DiscoveryTooltipManager.markFavoriteModelsTipSeen(appContext)
        }
        return isCustom1 || isCustom2
    }

    fun updateDesktopActiveModel(model: String?, name: String? = null) {
        val cleanModel = model?.takeIf { it.isNotBlank() } ?: return
        val cleanName = name?.takeIf { it.isNotBlank() }
        val current = _modelCatalogFlow.value ?: cachedModelCatalog
        if (current != null &&
            current.desktopActiveModel == cleanModel &&
            (cleanName == null || current.desktopActiveModelName == cleanName)
        ) {
            return
        }
        val updated = (current ?: ModelsResponse()).copy(
            desktopActiveModel = cleanModel,
            desktopActiveModelName = cleanName ?: current?.desktopActiveModelName
        )
        _modelCatalogFlow.value = updated
        runCatching { draftJson.encodeToString(updated) }.getOrNull()?.let { encoded ->
            writeMigratedJsonCache(KEY_CACHED_MODEL_CATALOG, JSON_CACHE_MODEL_CATALOG, encoded)
        }
    }

    fun updateOrchestratorExecutorModel(modelId: String) {
        val clean = modelId.trim()
        val current = _modelCatalogFlow.value ?: cachedModelCatalog ?: return
        val normalizedOpt = clean.ifEmpty { null }
        val updatedPrefs = current.modelPreferences?.copy(orchestratorExecutorModel = clean)
        val updated = current.copy(
            orchestratorExecutorModel = normalizedOpt,
            modelPreferences = updatedPrefs
        )
        _modelCatalogFlow.value = updated
        runCatching { draftJson.encodeToString(updated) }.getOrNull()?.let { encoded ->
            writeMigratedJsonCache(KEY_CACHED_MODEL_CATALOG, JSON_CACHE_MODEL_CATALOG, encoded)
        }
    }

    /** 推送通知总开关（FCM 远程推送与审批/完成高优提醒，默认开启；升级时继承旧版 live_notifications） */
    var enablePushNotifications: Boolean
        get() = if (prefs.contains(KEY_PUSH_NOTIFICATIONS)) {
            prefs.getBoolean(KEY_PUSH_NOTIFICATIONS, true)
        } else {
            prefs.getBoolean(KEY_LIVE_NOTIFICATIONS, true)
        }
        set(value) {
            prefs.edit().putBoolean(KEY_PUSH_NOTIFICATIONS, value).apply()
            _enablePushNotificationsFlow.value = value
        }

    private val _enablePushNotificationsFlow = MutableStateFlow(enablePushNotifications)
    val enablePushNotificationsFlow: StateFlow<Boolean> = _enablePushNotificationsFlow.asStateFlow()

    /** 实时活动开关（锁屏/通知栏任务进展与 Android 16 实时更新胶囊，默认开启；升级时继承旧版 live_notifications） */
    var enableLiveActivities: Boolean
        get() = if (prefs.contains(KEY_LIVE_ACTIVITIES)) {
            prefs.getBoolean(KEY_LIVE_ACTIVITIES, true)
        } else {
            prefs.getBoolean(KEY_LIVE_NOTIFICATIONS, true)
        }
        set(value) {
            prefs.edit().putBoolean(KEY_LIVE_ACTIVITIES, value).apply()
            _enableLiveActivitiesFlow.value = value
        }

    private val _enableLiveActivitiesFlow = MutableStateFlow(enableLiveActivities)
    val enableLiveActivitiesFlow: StateFlow<Boolean> = _enableLiveActivitiesFlow.asStateFlow()

    // MARK: - Notification Sounds (通知提示音，与 iOS AppSettings 保持一致)

    private fun normalizeSoundPref(raw: String?, fallback: String): String {
        val clean = raw?.trim()?.lowercase(java.util.Locale.ROOT).orEmpty()
        return when {
            clean.isEmpty() -> fallback
            clean == "none" -> "silence"
            else -> clean
        }
    }

    /** 任务完成提示音（默认 "glass"） */
    var notificationCompleteSound: String
        get() = normalizeSoundPref(prefs.getString(KEY_NOTIFICATION_COMPLETE_SOUND, DEFAULT_COMPLETE_SOUND), DEFAULT_COMPLETE_SOUND)
        set(value) {
            val normalized = normalizeSoundPref(value, DEFAULT_COMPLETE_SOUND)
            prefs.edit().putString(KEY_NOTIFICATION_COMPLETE_SOUND, normalized).apply()
            _notificationCompleteSoundFlow.value = normalized
        }

    private val _notificationCompleteSoundFlow = MutableStateFlow(notificationCompleteSound)
    val notificationCompleteSoundFlow: StateFlow<String> = _notificationCompleteSoundFlow.asStateFlow()

    /** 需要确认提示音（默认 "alarm"） */
    var notificationActionSound: String
        get() = normalizeSoundPref(prefs.getString(KEY_NOTIFICATION_ACTION_SOUND, DEFAULT_ACTION_SOUND), DEFAULT_ACTION_SOUND)
        set(value) {
            val normalized = normalizeSoundPref(value, DEFAULT_ACTION_SOUND)
            prefs.edit().putString(KEY_NOTIFICATION_ACTION_SOUND, normalized).apply()
            _notificationActionSoundFlow.value = normalized
        }

    private val _notificationActionSoundFlow = MutableStateFlow(notificationActionSound)
    val notificationActionSoundFlow: StateFlow<String> = _notificationActionSoundFlow.asStateFlow()

    /** 失败与异常提示音（默认 "suspense"） */
    var notificationErrorSound: String
        get() = normalizeSoundPref(prefs.getString(KEY_NOTIFICATION_ERROR_SOUND, DEFAULT_ERROR_SOUND), DEFAULT_ERROR_SOUND)
        set(value) {
            val normalized = normalizeSoundPref(value, DEFAULT_ERROR_SOUND)
            prefs.edit().putString(KEY_NOTIFICATION_ERROR_SOUND, normalized).apply()
            _notificationErrorSoundFlow.value = normalized
        }

    private val _notificationErrorSoundFlow = MutableStateFlow(notificationErrorSound)
    val notificationErrorSoundFlow: StateFlow<String> = _notificationErrorSoundFlow.asStateFlow()

    /** 恢复默认提示音（完成=glass，需确认=alarm，失败与异常=suspense） */
    fun resetNotificationSoundsToDefault() {
        prefs.edit()
            .putString(KEY_NOTIFICATION_COMPLETE_SOUND, DEFAULT_COMPLETE_SOUND)
            .putString(KEY_NOTIFICATION_ACTION_SOUND, DEFAULT_ACTION_SOUND)
            .putString(KEY_NOTIFICATION_ERROR_SOUND, DEFAULT_ERROR_SOUND)
            .apply()
        _notificationCompleteSoundFlow.value = DEFAULT_COMPLETE_SOUND
        _notificationActionSoundFlow.value = DEFAULT_ACTION_SOUND
        _notificationErrorSoundFlow.value = DEFAULT_ERROR_SOUND
    }

    private val _liveActivitySummaryVisibilityFlow = MutableStateFlow(
        prefs.getString(KEY_LIVE_ACTIVITY_SUMMARY_VISIBILITY, SUMMARY_VISIBILITY_LOCK_SCREEN_HIDDEN)
            ?: SUMMARY_VISIBILITY_LOCK_SCREEN_HIDDEN
    )
    val liveActivitySummaryVisibilityFlow: StateFlow<String> = _liveActivitySummaryVisibilityFlow.asStateFlow()

    var liveActivitySummaryVisibility: String
        get() = prefs.getString(KEY_LIVE_ACTIVITY_SUMMARY_VISIBILITY, SUMMARY_VISIBILITY_LOCK_SCREEN_HIDDEN)
            ?: SUMMARY_VISIBILITY_LOCK_SCREEN_HIDDEN
        set(value) {
            val normalized = when (value) {
                SUMMARY_VISIBILITY_ALWAYS, SUMMARY_VISIBILITY_NEVER -> value
                else -> SUMMARY_VISIBILITY_LOCK_SCREEN_HIDDEN
            }
            prefs.edit().putString(KEY_LIVE_ACTIVITY_SUMMARY_VISIBILITY, normalized).apply()
            _liveActivitySummaryVisibilityFlow.value = normalized
        }

    /** 实时活动通知与胶囊是否显示停止按钮（默认开启；关闭后不显示也无法快捷操作） */
    var liveActivityShowStopButton: Boolean
        get() = prefs.getBoolean(KEY_LIVE_ACTIVITY_SHOW_STOP_BUTTON, true)
        set(value) {
            prefs.edit().putBoolean(KEY_LIVE_ACTIVITY_SHOW_STOP_BUTTON, value).apply()
            _liveActivityShowStopButtonFlow.value = value
        }

    private val _liveActivityShowStopButtonFlow = MutableStateFlow(liveActivityShowStopButton)
    val liveActivityShowStopButtonFlow: StateFlow<Boolean> = _liveActivityShowStopButtonFlow.asStateFlow()

    /** 实时活动通知与胶囊是否显示审批按钮（默认开启；关闭后不显示也无法快捷操作） */
    var liveActivityShowApprovalButtons: Boolean
        get() = prefs.getBoolean(KEY_LIVE_ACTIVITY_SHOW_APPROVAL_BUTTONS, true)
        set(value) {
            prefs.edit().putBoolean(KEY_LIVE_ACTIVITY_SHOW_APPROVAL_BUTTONS, value).apply()
            _liveActivityShowApprovalButtonsFlow.value = value
        }

    private val _liveActivityShowApprovalButtonsFlow = MutableStateFlow(liveActivityShowApprovalButtons)
    val liveActivityShowApprovalButtonsFlow: StateFlow<Boolean> = _liveActivityShowApprovalButtonsFlow.asStateFlow()

    var enableVoiceMode: Boolean
        get() = prefs.getBoolean(KEY_ENABLE_VOICE_MODE, false)
        set(value) {
            prefs.edit().putBoolean(KEY_ENABLE_VOICE_MODE, value).apply()
            _enableVoiceModeFlow.value = value
        }

    var fcmPushToken: String?
        get() = prefs.getString(KEY_FCM_PUSH_TOKEN, null)
        set(value) = prefs.edit().putString(KEY_FCM_PUSH_TOKEN, value?.trim()).apply()

    var primaryCloudUrl: String?
        get() {
            val saved = prefs.getString(KEY_PRIMARY_CLOUD_URL, null)
            if (!saved.isNullOrBlank()) return saved
            val active = gatewayBaseUrl
            if (!active.isNullOrBlank() && !ConnectionManager.isLanHost(ConnectionManager.extractHost(active))) {
                return active
            }
            return null
        }
        set(value) {
            prefs.edit().putString(KEY_PRIMARY_CLOUD_URL, value?.trimEnd('/')).apply()
            notifyActiveProfileMutatedIfNeeded()
        }

    var lanServerUrl: String?
        get() = prefs.getString(KEY_LAN_URL, null)
        set(value) {
            prefs.edit().putString(KEY_LAN_URL, normalizeUrl(value)).apply()
            notifyActiveProfileMutatedIfNeeded()
        }

    var relayServerUrl: String?
        get() = prefs.getString(KEY_RELAY_URL, null)
        set(value) {
            prefs.edit().putString(KEY_RELAY_URL, value?.trimEnd('/')).apply()
            notifyActiveProfileMutatedIfNeeded()
        }

    var cfAccessClientId: String?
        get() {
            if (isDemoMode) return null
            val sp = securePrefs ?: return null
            memCfAccessClientIdCache?.let { return CloudflareAccessAuth.sanitizeHeaderValue(it.value) }
            val genBefore = securePrefsClearGeneration.get()
            if (pendingSecurePrefsClears.get() > 0) return null
            val loaded = sp.getString(KEY_CF_ACCESS_CLIENT_ID, null)
            if (securePrefsClearGeneration.get() != genBefore || pendingSecurePrefsClears.get() > 0) {
                return CloudflareAccessAuth.sanitizeHeaderValue(memCfAccessClientIdCache?.value)
            }
            memCfAccessClientIdCache = CachedSecret(loaded)
            return CloudflareAccessAuth.sanitizeHeaderValue(loaded)
        }
        private set(value) {
            if (securePrefs != null) {
                val clean = CloudflareAccessAuth.sanitizeHeaderValue(value)
                memCfAccessClientIdCache = CachedSecret(clean)
                enqueueSecurePrefsEdit { editor ->
                    if (clean != null) editor.putString(KEY_CF_ACCESS_CLIENT_ID, clean) else editor.remove(KEY_CF_ACCESS_CLIENT_ID)
                }
            } else {
                Log.e("PreferencesManager", "Cannot store cfAccessClientId: EncryptedSharedPreferences unavailable.")
            }
        }

    var cfAccessClientSecret: String?
        get() {
            if (isDemoMode) return null
            val sp = securePrefs ?: return null
            memCfAccessClientSecretCache?.let { return CloudflareAccessAuth.sanitizeHeaderValue(it.value) }
            val genBefore = securePrefsClearGeneration.get()
            if (pendingSecurePrefsClears.get() > 0) return null
            val loaded = sp.getString(KEY_CF_ACCESS_CLIENT_SECRET, null)
            if (securePrefsClearGeneration.get() != genBefore || pendingSecurePrefsClears.get() > 0) {
                return CloudflareAccessAuth.sanitizeHeaderValue(memCfAccessClientSecretCache?.value)
            }
            memCfAccessClientSecretCache = CachedSecret(loaded)
            return CloudflareAccessAuth.sanitizeHeaderValue(loaded)
        }
        private set(value) {
            if (securePrefs != null) {
                val clean = CloudflareAccessAuth.sanitizeHeaderValue(value)
                memCfAccessClientSecretCache = CachedSecret(clean)
                enqueueSecurePrefsEdit { editor ->
                    if (clean != null) editor.putString(KEY_CF_ACCESS_CLIENT_SECRET, clean) else editor.remove(KEY_CF_ACCESS_CLIENT_SECRET)
                }
            } else {
                Log.e("PreferencesManager", "Cannot store cfAccessClientSecret: EncryptedSharedPreferences unavailable.")
            }
        }

    fun hasCloudflareAccessCredentials(): Boolean =
        !isDemoMode && cfAccessClientId != null && cfAccessClientSecret != null

    fun saveCloudflareAccessCredentials(clientId: String, clientSecret: String) {
        if (isDemoMode) return
        val cleanId = CloudflareAccessAuth.sanitizeHeaderValue(clientId) ?: return
        val cleanSecret = CloudflareAccessAuth.sanitizeHeaderValue(clientSecret) ?: return
        cfAccessClientId = cleanId
        cfAccessClientSecret = cleanSecret
        val activeId = com.antigravity.mobile.data.model.GatewayRuntimeState.activeProfileId
        if (!activeId.isNullOrBlank()) {
            writeProfileCfAccessCredentials(activeId, cleanId, cleanSecret)
        }
        syncActiveCloudflareAccessRuntime()
    }

    fun clearCloudflareAccessCredentials() {
        if (isDemoMode) return
        cfAccessClientId = null
        cfAccessClientSecret = null
        val activeId = com.antigravity.mobile.data.model.GatewayRuntimeState.activeProfileId
        if (!activeId.isNullOrBlank()) {
            writeProfileCfAccessCredentials(activeId, null, null)
        }
        syncActiveCloudflareAccessRuntime()
    }

    fun syncActiveCloudflareAccessRuntime() {
        if (isDemoMode) {
            CloudflareAccessAuth.syncActive(null, null, null)
            return
        }
        val origin = CloudflareAccessAuth.normalizedCustomOrigin(customServerUrl)
            ?: CloudflareAccessAuth.normalizedCustomOrigin(primaryCloudUrl)
        val cid = cfAccessClientId
        val csec = cfAccessClientSecret
        CloudflareAccessAuth.syncActive(origin, cid, csec)
        val activeId = com.antigravity.mobile.data.model.GatewayRuntimeState.activeProfileId
        if (!activeId.isNullOrBlank()) {
            CloudflareAccessAuth.syncProfile(activeId, origin, cid, csec)
        }
    }

    var customServerUrl: String?
        get() {
            val saved = prefs.getString(KEY_CUSTOM_URL, null)?.trim()?.trimEnd('/')
            if (saved.isNullOrBlank()) return null
            val lan = prefs.getString(KEY_LAN_URL, null)?.trim()?.trimEnd('/')
            val cloud = prefs.getString(KEY_PRIMARY_CLOUD_URL, null)?.trim()?.trimEnd('/')
            val redundantCloud = !cloud.isNullOrBlank() &&
                saved.equals(cloud, ignoreCase = true) &&
                CloudflareAccessAuth.isOfficialOrQuickTunnelHost(saved)
            if (saved.equals(lan, ignoreCase = true) ||
                redundantCloud ||
                saved.endsWith(".mgy.jiuge.space", ignoreCase = true)) {
                prefs.edit().remove(KEY_CUSTOM_URL).apply()
                return null
            }
            return saved
        }
        set(value) {
            val clean = normalizeUrl(value)
            val lan = prefs.getString(KEY_LAN_URL, null)?.trim()?.trimEnd('/')
            val cloud = prefs.getString(KEY_PRIMARY_CLOUD_URL, null)?.trim()?.trimEnd('/')
            val redundantCloud = !clean.isNullOrBlank() &&
                clean.equals(cloud, ignoreCase = true) &&
                CloudflareAccessAuth.isOfficialOrQuickTunnelHost(clean)
            if (clean.isNullOrBlank() || clean.equals(lan, ignoreCase = true) || redundantCloud) {
                prefs.edit().remove(KEY_CUSTOM_URL).apply()
            } else {
                prefs.edit().putString(KEY_CUSTOM_URL, clean).apply()
            }
            notifyActiveProfileMutatedIfNeeded()
            syncActiveCloudflareAccessRuntime()
        }

    private fun peekMigratedJsonCache(
        cacheName: String,
        namespace: String = currentNamespace()
    ): String? = memJsonCache["${namespace.trim()}:$cacheName"]

    private fun readMigratedJsonCache(
        prefBaseKey: String,
        cacheName: String,
        namespace: String = currentNamespace()
    ): String? {
        val ns = namespace.trim()
        val memKey = "$ns:$cacheName"
        memJsonCache[memKey]?.let { cached ->
            return if (cached === JSON_CACHE_NULL_SENTINEL || cached == JSON_CACHE_NULL_SENTINEL) null else cached
        }
        val genBefore = jsonCacheGeneration.get()
        val fromFile = CacheManager.readJsonCacheFile(appContext, ns, cacheName)
        if (jsonCacheGeneration.get() != genBefore) {
            val latest = memJsonCache[memKey]
            return if (latest == null || latest === JSON_CACHE_NULL_SENTINEL || latest == JSON_CACHE_NULL_SENTINEL) null else latest
        }
        if (fromFile != null) {
            memJsonCache[memKey] = fromFile
            return fromFile
        }
        // Transparent one-time migration from legacy SharedPreferences XML into dedicated CacheManager file.
        val legacyKey = scopedKey(prefBaseKey, ns)
        val legacy = prefs.getString(legacyKey, null)
        if (jsonCacheGeneration.get() != genBefore) {
            val latest = memJsonCache[memKey]
            return if (latest == null || latest === JSON_CACHE_NULL_SENTINEL || latest == JSON_CACHE_NULL_SENTINEL) null else latest
        }
        if (legacy != null) {
            memJsonCache[memKey] = legacy
            draftImageDiskExecutor.execute {
                if (jsonCacheGeneration.get() == genBefore && CacheManager.writeJsonCacheFile(appContext, ns, cacheName, legacy)) {
                    prefs.edit().remove(legacyKey).apply()
                }
            }
            return legacy
        }
        memJsonCache[memKey] = JSON_CACHE_NULL_SENTINEL
        return null
    }

    private fun writeMigratedJsonCache(
        prefBaseKey: String,
        cacheName: String,
        value: String?,
        namespace: String = currentNamespace()
    ) {
        val ns = namespace.trim()
        val memKey = "$ns:$cacheName"
        memJsonCache[memKey] = value ?: JSON_CACHE_NULL_SENTINEL
        val legacyKey = scopedKey(prefBaseKey, ns)
        draftImageDiskExecutor.execute {
            CacheManager.writeJsonCacheFile(appContext, ns, cacheName, value)
            if (prefs.contains(legacyKey)) {
                prefs.edit().remove(legacyKey).apply()
            }
        }
    }

    var cachedProjectsJson: String?
        get() = readMigratedJsonCache(KEY_CACHED_PROJECTS, JSON_CACHE_PROJECTS)
        set(value) = writeMigratedJsonCache(KEY_CACHED_PROJECTS, JSON_CACHE_PROJECTS, value)

    /**
     * Zero-disk-I/O peek for cached conversations JSON: returns an already-warm in-memory entry
     * or legacy SharedPreferences value without touching `cacheDir` on the Main Thread.
     * Returns null when the JSON must be read from CacheManager on Dispatchers.IO.
     */
    fun peekCachedConversationsJson(namespace: String = currentNamespace()): String? {
        val ns = namespace.trim()
        peekMigratedJsonCache(JSON_CACHE_CONVERSATIONS, ns)?.let { cached ->
            return if (cached === JSON_CACHE_NULL_SENTINEL || cached == JSON_CACHE_NULL_SENTINEL) null else cached
        }
        return prefs.getString(scopedKey(KEY_CACHED_CONVERSATIONS, ns), null)
    }

    var cachedConversationsJson: String?
        get() = readMigratedJsonCache(KEY_CACHED_CONVERSATIONS, JSON_CACHE_CONVERSATIONS)
        set(value) = writeMigratedJsonCache(KEY_CACHED_CONVERSATIONS, JSON_CACHE_CONVERSATIONS, value)

    var cachedDraftSessionsJson: String?
        get() = prefs.getString(scopedKey(KEY_DRAFT_SESSIONS), null)
        set(value) = prefs.edit().putString(scopedKey(KEY_DRAFT_SESSIONS), value).apply()

    var cachedMcpServersJson: String?
        get() = readMigratedJsonCache(KEY_CACHED_MCP_SERVERS, JSON_CACHE_MCP_SERVERS)
        set(value) = writeMigratedJsonCache(KEY_CACHED_MCP_SERVERS, JSON_CACHE_MCP_SERVERS, value)

    var cachedSkillsJson: String?
        get() = readMigratedJsonCache(KEY_CACHED_SKILLS, JSON_CACHE_SKILLS)
        set(value) = writeMigratedJsonCache(KEY_CACHED_SKILLS, JSON_CACHE_SKILLS, value)

    fun loadCachedMcpServers(): List<McpServerState> {
        memMcpServers?.let { if (it.isNotEmpty()) return it }
        val raw = cachedMcpServersJson
        if (!raw.isNullOrBlank()) {
            try {
                val list = draftJson.decodeFromString<List<McpServerState>>(raw)
                if (list.isNotEmpty()) {
                    memMcpServers = list
                }
                return list
            } catch (e: Exception) {
                Log.w("PreferencesManager", "Failed to decode cached MCP servers: ${e.message}")
            }
        }
        return emptyList()
    }

    fun saveCachedMcpServers(list: List<McpServerState>) {
        memMcpServers = list
        try {
            cachedMcpServersJson = draftJson.encodeToString(list)
        } catch (e: Exception) {
            Log.w("PreferencesManager", "Failed to encode cached MCP servers: ${e.message}")
        }
    }

    fun loadCachedSkills(): List<SkillInfo> {
        memSkills?.let { if (it.isNotEmpty()) return it }
        val raw = cachedSkillsJson
        if (!raw.isNullOrBlank()) {
            try {
                val list = draftJson.decodeFromString<List<SkillInfo>>(raw)
                if (list.isNotEmpty()) {
                    memSkills = list
                }
                return list
            } catch (e: Exception) {
                Log.w("PreferencesManager", "Failed to decode cached skills: ${e.message}")
            }
        }
        return emptyList()
    }

    fun saveCachedSkills(list: List<SkillInfo>) {
        memSkills = list
        try {
            cachedSkillsJson = draftJson.encodeToString(list)
        } catch (e: Exception) {
            Log.w("PreferencesManager", "Failed to encode cached skills: ${e.message}")
        }
    }

    fun updateEndpoints(
        lan: String? = null,
        relay: String? = null,
        custom: String? = null,
        active: String? = null,
        primaryCloud: String? = null
    ) {
        val editor = prefs.edit()
        if (!lan.isNullOrBlank()) {
            editor.putString(KEY_LAN_URL, lan.trimEnd('/'))
        }
        if (!relay.isNullOrBlank()) {
            editor.putString(KEY_RELAY_URL, relay.trimEnd('/'))
            editor.putString(KEY_PRIMARY_CLOUD_URL, relay.trimEnd('/'))
        }
        if (!primaryCloud.isNullOrBlank()) {
            editor.putString(KEY_PRIMARY_CLOUD_URL, primaryCloud.trimEnd('/'))
        }
        if (!custom.isNullOrBlank()) {
            val cleanCustom = custom.trimEnd('/')
            val cleanLan = lan?.trimEnd('/') ?: prefs.getString(KEY_LAN_URL, null)?.trimEnd('/')
            val cleanCloud = primaryCloud?.trimEnd('/') ?: prefs.getString(KEY_PRIMARY_CLOUD_URL, null)?.trimEnd('/')
            if (!cleanCustom.equals(cleanLan, ignoreCase = true) && !cleanCustom.equals(cleanCloud, ignoreCase = true)) {
                editor.putString(KEY_CUSTOM_URL, cleanCustom)
            }
        }
        if (!active.isNullOrBlank()) {
            val clean = active.trimEnd('/')
            editor.putString(KEY_GATEWAY_URL, clean)
            if (!ConnectionManager.isLanHost(ConnectionManager.extractHost(clean))) {
                editor.putString(KEY_PRIMARY_CLOUD_URL, clean)
            }
        }
        editor.apply()
        notifyActiveProfileMutatedIfNeeded()
    }

    val candidateEndpoints: List<String>
        get() = listOfNotNull(
            lanServerUrl?.takeIf { it.isNotBlank() },
            customServerUrl?.takeIf { it.isNotBlank() },
            primaryCloudUrl?.takeIf { it.isNotBlank() },
            gatewayBaseUrl?.takeIf { it.isNotBlank() }
        ).distinct()

    fun getEffectiveGatewayUrl(isCellular: Boolean, connectionManager: ConnectionManager? = null): String? {
        if (isDemoMode) return DemoGateway.BASE_URL
        val active = gatewayBaseUrl?.trim()?.trimEnd('/')
        val lan = lanServerUrl?.trim()?.trimEnd('/')?.takeIf { it.isNotBlank() }
        val custom = customServerUrl?.trim()?.trimEnd('/')?.takeIf { it.isNotBlank() }
        val cloud = primaryCloudUrl?.trim()?.trimEnd('/')?.takeIf { it.isNotBlank() }

        val isDirectWifi = if (connectionManager != null) connectionManager.isDirectWifi else !isCellular

        if (!isDirectWifi) {
            // Cellular / non-direct-Wi-Fi mode:
            // - Plain cellular (no VPN): skip unverified RFC1918 LAN IPs to avoid connection timeouts.
            // - Cellular + active VPN (e.g. Tailscale Subnet Router / WireGuard) or explicitly verified LAN
            //   (e.g. travel router running Tailscale): allow LAN IPs ONLY after `/healthz` + `gateway_id`
            //   confirmed reachability under the current path (cleared on any network change).
            // - Tailscale virtual IPs (100.64/10, *.ts.net) and public hosts are allowed in any slot.
            fun canUseOnCellular(url: String): Boolean {
                if (!ConnectionManager.isLanHost(ConnectionManager.extractHost(url))) {
                    return true
                }
                return connectionManager?.isVerifiedLanEndpoint(url) == true
            }

            if (!active.isNullOrBlank() && canUseOnCellular(active)) {
                return active
            }
            if (custom != null && canUseOnCellular(custom)) {
                return custom
            }
            if (lan != null && canUseOnCellular(lan)) {
                return lan
            }
            if (cloud != null && canUseOnCellular(cloud)) {
                return cloud
            }
            return if (!active.isNullOrBlank() && canUseOnCellular(active)) active else cloud
        } else {
            // When on Wi-Fi:
            // Priority 1: Dynamic active/elected gateway (from ConnectionManager)
            if (!active.isNullOrBlank()) {
                val isLan = ConnectionManager.isLanHost(ConnectionManager.extractHost(active))
                val isKnownUnhealthy = connectionManager?.isEndpointHealthy(active) == false
                if (!isLan || !isKnownUnhealthy) {
                    return active
                }
            }
            // Priority 2: LAN (local direct connection for lowest latency, if not known unreachable)
            if (lan != null && connectionManager?.isEndpointHealthy(lan) != false) {
                return lan
            }
            // Priority 3: Custom
            if (custom != null && connectionManager?.isEndpointHealthy(custom) != false) {
                return custom
            }
            // Priority 4: Primary Cloud domain (Cloudflare HTTPS - ultimate fallback for external Wi-Fi)
            if (cloud != null) {
                return cloud
            }
            // Priority 5: Fallback to custom/lan/active
            if (custom != null) {
                return custom
            }
            if (lan != null) {
                return lan
            }
        }
        return active ?: cloud ?: lan
    }

    fun isPaired(): Boolean {
        if (isDemoMode) return true
        return (!gatewayBaseUrl.isNullOrBlank() || !primaryCloudUrl.isNullOrBlank()) && !deviceToken.isNullOrBlank()
    }

    fun getLastViewTime(cascadeId: String): Long {
        return prefs.getLong(scopedKey(KEY_LAST_VIEW_PREFIX + cascadeId), 0L)
    }

    fun setLastViewTime(cascadeId: String, time: Long = System.currentTimeMillis()) {
        prefs.edit().putLong(scopedKey(KEY_LAST_VIEW_PREFIX + cascadeId), time).apply()
    }

    fun clearLastViewTime(cascadeId: String) {
        prefs.edit().remove(scopedKey(KEY_LAST_VIEW_PREFIX + cascadeId)).apply()
    }

    // MARK: - Draft Persistence
    fun getDraftText(cascadeId: String): String {
        val k = scopedKey(KEY_DRAFT_TEXT_PREFIX + cascadeId)
        memDraftTexts[k]?.let { return it }
        val stored = prefs.getString(k, "") ?: ""
        memDraftTexts[k] = stored
        return stored
    }

    fun setDraftText(cascadeId: String, text: String) {
        val k = scopedKey(KEY_DRAFT_TEXT_PREFIX + cascadeId)
        memDraftTexts[k] = if (text.isBlank()) "" else text
        pendingDraftTextKeys.add(k)
        if (cascadeId.startsWith("local_draft_")) {
            pendingDraftLocalSessions[cascadeId] = text to System.currentTimeMillis()
        }
        scheduleDraftTextFlush()
    }

    private fun scheduleDraftTextFlush() {
        synchronized(draftTextFlushLock) {
            draftTextFlushJob?.cancel()
            draftTextFlushJob = roamingSyncScope.launch {
                kotlinx.coroutines.delay(DRAFT_TEXT_FLUSH_DEBOUNCE_MS)
                flushPendingDraftWrites()
            }
        }
    }

    fun flushPendingDraftWrites() {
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

    fun clearDraftText(cascadeId: String) {
        val k = scopedKey(KEY_DRAFT_TEXT_PREFIX + cascadeId)
        memDraftTexts[k] = ""
        pendingDraftTextKeys.remove(k)
        pendingDraftLocalSessions.remove(cascadeId)
        prefs.edit().remove(k).apply()
    }

    fun hasDraft(cascadeId: String): Boolean {
        if (cascadeId.isBlank()) return false
        return getDraftText(cascadeId).isNotBlank() || hasDraftImages(cascadeId) || hasDraftFiles(cascadeId)
    }

    // MARK: - Draft file attachments (documents / archives / source files)
    private fun draftFilesKey(cascadeId: String) = scopedKey("draft_files_" + sanitizeDraftDirKey(cascadeId))

    private fun draftFilesBaseDir(): java.io.File {
        val ns = CacheManager.sanitizeStorageNamespace(currentNamespace())
        return if (ns.isEmpty()) {
            java.io.File(appContext.filesDir, "draft_files")
        } else {
            java.io.File(java.io.File(appContext.filesDir, "draft_files/profiles"), ns)
        }
    }

    private fun draftImagesBaseDir(namespace: String = currentNamespace()): java.io.File {
        val ns = CacheManager.sanitizeStorageNamespace(namespace)
        return if (ns.isEmpty()) {
            java.io.File(appContext.cacheDir, "draft_images")
        } else {
            java.io.File(java.io.File(appContext.cacheDir, "draft_images/profiles"), ns)
        }
    }

    private fun scanDraftImageKeysOnDisk(namespace: String): MutableSet<String> {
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

    private fun invalidateAndWarmDraftImageIndex(namespace: String) {
        synchronized(draftImageIndexLock) {
            draftImageIndexNamespace = null
            draftImageIndexedSafeKeys = null
        }
        scheduleDraftImageIndexWarmup(namespace)
    }

    private fun scheduleDraftImageIndexWarmup(namespace: String) {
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

    private fun updateDraftImageIndexKey(namespace: String, safeKey: String, hasImages: Boolean) {
        synchronized(draftImageIndexLock) {
            if (draftImageIndexNamespace == namespace) {
                val set = draftImageIndexedSafeKeys
                if (set != null) {
                    if (hasImages) set.add(safeKey) else set.remove(safeKey)
                }
            }
        }
    }

    private fun scanDraftFileKeys(namespace: String): MutableSet<String> {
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

    private fun invalidateAndWarmDraftFileIndex(namespace: String) {
        synchronized(draftFileIndexLock) {
            draftFileIndexNamespace = null
            draftFileIndexedSafeKeys = null
        }
        scheduleDraftFileIndexWarmup(namespace)
    }

    private fun scheduleDraftFileIndexWarmup(namespace: String) {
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

    private fun updateDraftFileIndexKey(namespace: String, safeKey: String, hasFiles: Boolean) {
        synchronized(draftFileIndexLock) {
            if (draftFileIndexNamespace == namespace) {
                val set = draftFileIndexedSafeKeys
                if (set != null) {
                    if (hasFiles) set.add(safeKey) else set.remove(safeKey)
                }
            }
        }
    }

    /** App-private directory holding local copies of files attached to a draft. */
    fun draftFilesDir(cascadeId: String): java.io.File {
        val baseDir = draftFilesBaseDir().apply { mkdirs() }
        val safeKey = sanitizeDraftDirKey(cascadeId)
        val resolved = CacheManager.resolveContainedChild(baseDir, safeKey)
            ?: java.io.File(baseDir, sanitizeDraftDirKey("fallback_${cascadeId.hashCode()}"))
        return resolved.apply { mkdirs() }
    }

    fun saveDraftFiles(cascadeId: String, files: List<com.antigravity.mobile.data.model.AttachmentFile>) {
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

    fun loadDraftFiles(cascadeId: String): List<com.antigravity.mobile.data.model.AttachmentFile> {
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

    fun hasDraftFiles(cascadeId: String): Boolean {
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

    /** Removes the persisted metadata and the local copies of a draft's files. */
    fun clearDraftFiles(cascadeId: String) {
        if (cascadeId.isBlank()) return
        val ns = currentNamespace()
        val safeKey = sanitizeDraftDirKey(cascadeId)
        updateDraftFileIndexKey(ns, safeKey, false)
        try {
            prefs.edit().remove(draftFilesKey(cascadeId)).apply()
            val baseDir = draftFilesBaseDir()
            draftImageDiskExecutor.execute {
                try {
                    CacheManager.resolveContainedChild(baseDir, safeKey)?.deleteRecursively()
                } catch (_: Exception) {}
            }
        } catch (_: Exception) {}
    }

    fun getMemoryDraftImages(cascadeId: String): List<ByteArray>? {
        if (cascadeId.isBlank()) return emptyList()
        return memDraftImages.get(cascadeId)
    }

    fun saveDraftImages(cascadeId: String, images: List<ByteArray>) {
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

    fun loadDraftImages(cascadeId: String): List<ByteArray> {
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

    fun clearDraftImages(cascadeId: String) {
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

    private fun draftImageMetasKey(cascadeId: String) =
        scopedKey(KEY_DRAFT_IMAGE_METAS_PREFIX + sanitizeDraftDirKey(cascadeId))

    fun saveDraftImageMetas(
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

    fun loadDraftImageMetas(cascadeId: String): List<com.antigravity.mobile.data.model.PersistedDraftImageMeta> {
        if (cascadeId.isBlank()) return emptyList()
        return try {
            val raw = prefs.getString(draftImageMetasKey(cascadeId), null) ?: return emptyList()
            JsonConfig.instance.decodeFromString<List<com.antigravity.mobile.data.model.PersistedDraftImageMeta>>(raw)
        } catch (_: Exception) {
            emptyList()
        }
    }

    fun clearDraftImageMetas(cascadeId: String) {
        if (cascadeId.isBlank()) return
        prefs.edit().remove(draftImageMetasKey(cascadeId)).apply()
    }

    /** Persistent client UUID for cross-device Roaming Drafts attribution & self-echo filtering. */
    val draftSyncDeviceId: String
        get() {
            val existing = prefs.getString(KEY_DRAFT_SYNC_DEVICE_ID, null)?.trim()
            if (!existing.isNullOrEmpty()) return existing
            val created = java.util.UUID.randomUUID().toString()
            prefs.edit().putString(KEY_DRAFT_SYNC_DEVICE_ID, created).apply()
            return created
        }

    var draftSyncGlobalRev: Long
        get() = prefs.getLong(scopedKey(KEY_DRAFT_SYNC_GLOBAL_REV), 0L)
        set(value) {
            prefs.edit().putLong(scopedKey(KEY_DRAFT_SYNC_GLOBAL_REV), value.coerceAtLeast(0L)).apply()
        }

    fun loadDraftScopeRevs(): Map<String, Long> {
        val raw = prefs.getString(scopedKey(KEY_DRAFT_SCOPE_REVS), null) ?: return emptyMap()
        return try {
            draftJson.decodeFromString<Map<String, Long>>(raw)
        } catch (_: Exception) {
            emptyMap()
        }
    }

    fun saveDraftScopeRevs(revs: Map<String, Long>) {
        try {
            val key = scopedKey(KEY_DRAFT_SCOPE_REVS)
            if (revs.isEmpty()) {
                prefs.edit().remove(key).apply()
            } else {
                prefs.edit().putString(key, draftJson.encodeToString(revs)).apply()
            }
        } catch (_: Exception) {}
    }

    fun loadDraftRemovedAttachmentIds(): Map<String, List<String>> {
        val raw = prefs.getString(scopedKey(KEY_DRAFT_REMOVED_ATTACHMENT_IDS), null) ?: return emptyMap()
        return try {
            draftJson.decodeFromString<Map<String, List<String>>>(raw)
        } catch (_: Exception) {
            emptyMap()
        }
    }

    fun saveDraftRemovedAttachmentIds(map: Map<String, List<String>>) {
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

    fun loadDraftRichTextByScope(): Map<String, com.antigravity.mobile.data.model.RoamingDraftRichText> {
        val raw = prefs.getString(scopedKey(KEY_DRAFT_RICH_TEXT_BY_SCOPE), null) ?: return emptyMap()
        return try {
            draftJson.decodeFromString<Map<String, com.antigravity.mobile.data.model.RoamingDraftRichText>>(raw)
        } catch (_: Exception) {
            emptyMap()
        }
    }

    fun saveDraftRichTextByScope(map: Map<String, com.antigravity.mobile.data.model.RoamingDraftRichText>) {
        try {
            val key = scopedKey(KEY_DRAFT_RICH_TEXT_BY_SCOPE)
            if (map.isEmpty()) {
                prefs.edit().remove(key).apply()
            } else {
                prefs.edit().putString(key, draftJson.encodeToString(map)).apply()
            }
        } catch (_: Exception) {}
    }

    fun loadDraftKnownActiveScopes(): Set<String>? {
        val key = scopedKey(KEY_DRAFT_KNOWN_ACTIVE_SCOPES)
        if (!prefs.contains(key)) return null
        val raw = prefs.getString(key, null) ?: return emptySet()
        return try {
            draftJson.decodeFromString<Set<String>>(raw)
        } catch (_: Exception) {
            emptySet()
        }
    }

    fun saveDraftKnownActiveScopes(scopes: Set<String>) {
        try {
            val key = scopedKey(KEY_DRAFT_KNOWN_ACTIVE_SCOPES)
            prefs.edit().putString(key, draftJson.encodeToString(scopes)).apply()
        } catch (_: Exception) {}
    }

    fun hasDraftImages(cascadeId: String): Boolean {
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

    fun getLocalDraftSessions(): List<LocalDraftSession> {
        val jsonStr = cachedDraftSessionsJson ?: return emptyList()
        return try {
            draftJson.decodeFromString<List<LocalDraftSession>>(jsonStr)
        } catch (e: Exception) {
            emptyList()
        }
    }

    fun saveLocalDraftSessions(sessions: List<LocalDraftSession>) {
        try {
            cachedDraftSessionsJson = draftJson.encodeToString(sessions)
        } catch (e: Exception) {
            Log.w("PreferencesManager", "Failed to save draft sessions: ${e.message}")
        }
    }

    fun createLocalDraftSession(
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

    fun getLocalDraftSession(id: String): LocalDraftSession? {
        val session = getLocalDraftSessions().find { it.id == id } ?: return null
        val text = getDraftText(id).ifBlank { session.draftText }
        return session.copy(draftText = text)
    }

    fun saveLocalDraftSession(session: LocalDraftSession) {
        val currentList = getLocalDraftSessions().filter { it.id != session.id }
        saveLocalDraftSessions(listOf(session) + currentList)
    }

    fun deleteLocalDraftSession(id: String) {
        val currentList = getLocalDraftSessions().filter { it.id != id }
        saveLocalDraftSessions(currentList)
        clearDraftText(id)
        clearDraftImages(id)
        clearDraftFiles(id)
    }

    fun loadLocalDraftConversations(): List<ConversationItem> {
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

    // MARK: - Deletion Tombstone Persistence (TTL 10 min, aligned with iOS CacheManager)

    private fun loadDeletedConversationsMap(): Map<String, Long> {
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

    fun recordDeletedConversation(cascadeId: String) {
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

    fun getWorkspaceNote(key: String): String? {
        if (key.isBlank()) return null
        return prefs.getString(scopedKey("$KEY_WS_NOTE_PREFIX$key"), null)?.takeIf { it.isNotBlank() }
    }

    fun setWorkspaceNote(key: String, note: String?) {
        if (key.isBlank()) return
        val trimmed = note?.trim().orEmpty()
        val k = scopedKey("$KEY_WS_NOTE_PREFIX$key")
        if (trimmed.isEmpty()) prefs.edit().remove(k).apply()
        else prefs.edit().putString(k, trimmed).apply()
    }

    fun getPinnedConversationIds(): Set<String> {
        return prefs.getStringSet(scopedKey(KEY_PINNED_CONVERSATIONS), emptySet()) ?: emptySet()
    }

    fun isPinned(cascadeId: String): Boolean {
        if (cascadeId.isBlank()) return false
        return getPinnedConversationIds().contains(cascadeId)
    }

    fun setPinned(cascadeId: String, pinned: Boolean) {
        if (cascadeId.isBlank()) return
        val current = getPinnedConversationIds().toMutableSet()
        val changed = if (pinned) current.add(cascadeId) else current.remove(cascadeId)
        if (changed) {
            prefs.edit().putStringSet(scopedKey(KEY_PINNED_CONVERSATIONS), current).apply()
        }
    }

    fun togglePin(cascadeId: String): Boolean {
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

    fun isDeletedConversation(cascadeId: String): Boolean {
        if (cascadeId.isBlank()) return false
        val now = System.currentTimeMillis()
        val map = loadDeletedConversationsMap()
        val ts = map[cascadeId] ?: return false
        return now - ts < deletedTombstoneTTL
    }

    fun purgeExpiredTombstones() {
        val now = System.currentTimeMillis()
        val map = loadDeletedConversationsMap()
        if (map.isEmpty()) return
        val cleaned = map.filter { now - it.value < deletedTombstoneTTL }
        if (cleaned.size != map.size) {
            memDeletedConversations = cleaned
            prefs.edit().putString(scopedKey(KEY_DELETED_CONVERSATIONS), draftJson.encodeToString(cleaned)).apply()
        }
    }

    fun clear() {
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
        _fontSizeScaleFlow.value = "standard"
        _enableVoiceModeFlow.value = false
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
        _showConversationBranchBadgeFlow.value = false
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

    companion object {
        fun normalizeUrl(raw: String?): String? {
            if (raw.isNullOrBlank()) return null
            val trimmed = raw.trim().trimEnd('/')
            if (trimmed.isBlank()) return null
            val schemeIdx = trimmed.indexOf("://")
            if (schemeIdx >= 0) {
                val scheme = trimmed.substring(0, schemeIdx).lowercase()
                if (scheme != "http" && scheme != "https") return null
                return "$scheme://${trimmed.substring(schemeIdx + 3)}"
            }
            val host = ConnectionManager.extractHost(trimmed)
            val scheme = if (ConnectionManager.isPrivateOrTailscaleHost(host)) "http://" else "https://"
            val authority = if (!trimmed.startsWith("[") && trimmed.count { it == ':' } >= 2) {
                "[$trimmed]"
            } else {
                trimmed
            }
            return "$scheme$authority"
        }

        fun bodyScaleFactor(scale: String): Float = when (scale) {
            "compact" -> 0.90f
            "comfortable" -> 1.15f
            "large" -> 1.30f
            else -> 1.0f
        }

        fun codeScaleFactor(scale: String): Float = when (scale) {
            "compact" -> 0.88f
            "comfortable" -> 1.12f
            "large" -> 1.24f
            else -> 1.0f
        }

        @Volatile
        private var sharedInstance: PreferencesManager? = null

        fun shared(context: Context): PreferencesManager {
            sharedInstance?.let { return it }
            val appCtx = context.applicationContext ?: context
            return synchronized(this) {
                sharedInstance ?: PreferencesManager(appCtx).also { sharedInstance = it }
            }
        }

        private class CachedSecret(val value: String?)

        private const val SECURE_PREFS_NAME = "agy_secure_prefs"

        internal fun isKeystoreOrAeadCorruption(t: Throwable): Boolean {
            var cur: Throwable? = t
            var depth = 0
            while (cur != null && depth < 8) {
                if (cur is javax.crypto.AEADBadTagException ||
                    cur is java.security.GeneralSecurityException
                ) {
                    return true
                }
                cur = cur.cause
                depth++
            }
            return false
        }

        private fun createEncryptedPrefs(appContext: Context): SharedPreferences {
            val masterKey = MasterKey.Builder(appContext)
                .setKeyScheme(MasterKey.KeyScheme.AES256_GCM)
                .build()
            return EncryptedSharedPreferences.create(
                appContext,
                SECURE_PREFS_NAME,
                masterKey,
                EncryptedSharedPreferences.PrefKeyEncryptionScheme.AES256_SIV,
                EncryptedSharedPreferences.PrefValueEncryptionScheme.AES256_GCM
            )
        }

        private val securePrefsInitLock = Any()

        private fun openSecurePrefs(appContext: Context): SharedPreferences? {
            return synchronized(securePrefsInitLock) {
                try {
                    createEncryptedPrefs(appContext)
                } catch (e: Exception) {
                    if (!isKeystoreOrAeadCorruption(e)) {
                        Log.e("PreferencesManager", "Failed to init EncryptedSharedPreferences (transient): ${e.message}")
                        return@synchronized null
                    }
                    Log.w("PreferencesManager", "EncryptedSharedPreferences Keystore/AEAD corruption detected; resetting corrupted store: ${e.message}")
                    runCatching { appContext.deleteSharedPreferences(SECURE_PREFS_NAME) }
                    runCatching {
                        val ks = java.security.KeyStore.getInstance("AndroidKeyStore")
                        ks.load(null)
                        if (ks.containsAlias(MasterKey.DEFAULT_MASTER_KEY_ALIAS)) {
                            ks.deleteEntry(MasterKey.DEFAULT_MASTER_KEY_ALIAS)
                        }
                    }
                    try {
                        createEncryptedPrefs(appContext)
                    } catch (retryErr: Exception) {
                        Log.e("PreferencesManager", "Failed to re-init EncryptedSharedPreferences after corruption reset: ${retryErr.message}")
                        null
                    }
                }
            }
        }

        @Volatile
        private var memDeletedConversations: Map<String, Long>? = null
        @Volatile
        private var memMcpServers: List<McpServerState>? = null
        @Volatile
        private var memSkills: List<SkillInfo>? = null

        private const val DRAFT_TEXT_FLUSH_DEBOUNCE_MS = 450L
        private const val JSON_CACHE_NULL_SENTINEL = "\u0000__NULL__"
        private const val JSON_CACHE_CONVERSATIONS = "conversations"
        private const val JSON_CACHE_PROJECTS = "projects"
        private const val JSON_CACHE_MCP_SERVERS = "mcp_servers"
        private const val JSON_CACHE_SKILLS = "skills"
        private const val JSON_CACHE_MODEL_CATALOG = "model_catalog"
        private val ALL_MIGRATED_JSON_CACHES = listOf(
            JSON_CACHE_CONVERSATIONS,
            JSON_CACHE_PROJECTS,
            JSON_CACHE_MCP_SERVERS,
            JSON_CACHE_SKILLS,
            JSON_CACHE_MODEL_CATALOG
        )

        private const val KEY_GATEWAY_PLATFORM = "gateway_platform"
        private const val KEY_GATEWAY_URL = "gateway_base_url"
        private const val KEY_PRIMARY_CLOUD_URL = "primary_cloud_url"
        private const val KEY_DEVICE_TOKEN = "device_token"
        private const val KEY_DEVICE_ID = "device_id"
        private const val KEY_E2EE_KEY_B64 = "e2ee_key_b64"
        private const val KEY_CF_ACCESS_CLIENT_ID = "cf_access_client_id"
        private const val KEY_CF_ACCESS_CLIENT_SECRET = "cf_access_client_secret"
        private const val KEY_THEME_MODE = "theme_mode"
        private const val KEY_APP_LANGUAGE = "app_language"
        private const val KEY_SHARE_CARD_SKIN_ID = "share_card_skin_id"
        private const val KEY_DISPLAY_CURRENCY = "display_currency"
        private const val KEY_TOKEN_HISTORY_CHART_TYPE = "token_history_chart_type"
        private const val KEY_FONT_SIZE_SCALE = "font_size_scale"
        private const val KEY_KNOWLEDGE_MODE = "knowledge_mode_enabled"
        private const val KEY_COMPACT_COLLAPSE_TOOLS = "compact_collapse_tools"
        private const val KEY_COMPACT_COLLAPSE_TASKS = "compact_collapse_tasks"
        private const val KEY_COMPACT_HIDE_HEALTHY_CONTEXT = "compact_hide_healthy_context"
        private const val KEY_SHOW_TOOL_DETAILS = "show_tool_details"
        private const val KEY_SHOW_RUNNING_TASKS_EXPANDED = "show_running_tasks_expanded"
        private const val KEY_SHOW_ALWAYS_CONTEXT_METER = "show_always_context_meter"
        private const val KEY_DISPLAY_OPTIONS_MIGRATED_V1 = "display_options_migrated_v1"
        private const val KEY_TASK_ASSIST_COLLAPSE_MIGRATED_V1 = "task_assist_collapse_migrated_v1"
        private const val KEY_NEW_CHAT_LAUNCHPAD_ENABLED = "new_chat_launchpad_enabled"
        private const val KEY_SHOW_INPUT_BAR_PERMISSION_CHIP = "show_input_bar_permission_chip"
        private const val KEY_CONFIRM_BEFORE_STOP = "confirm_before_stop"
        private const val KEY_GROUP_BY_WORKSPACE = "group_by_workspace"
        const val KEY_GROUP_CONVERSATIONS_BY_WORKSPACE = "group_conversations_by_workspace"
        const val KEY_SHOW_HOME_STATUS_FILTER_BAR = "show_home_status_filter_bar"
        const val KEY_SHOW_CONVERSATION_BRANCH_BADGE = "show_conversation_branch_badge"
        const val KEY_SHOW_ACTIVE_HOST_AS_HOME_TITLE = "show_active_host_as_home_title"
        const val KEY_TASK_ASSIST_MODE = "task_assist_mode"
        const val KEY_USE_FLOATING_OVERVIEW_HUB = "use_floating_overview_hub"
        const val KEY_USE_GLASS_ATTACHMENT_POPOVER = "use_glass_attachment_popover"
        const val KEY_USE_FLOATING_COMPOSER = "use_floating_composer"
        const val KEY_MANAGED_QUEUE_MERGE_ENABLED = "managed_queue_merge_enabled"
        const val KEY_MESSAGE_DELIVERY_STRATEGY = "message_delivery_strategy"
        private const val KEY_FAVORITE_MODEL_1 = "favorite_model_1"
        private const val KEY_FAVORITE_MODEL_2 = "favorite_model_2"
        private const val KEY_DEFAULT_GEMINI_MODEL = "default_gemini_model"
        private const val KEY_DEFAULT_CLAUDE_MODEL = "default_claude_model"
        private const val KEY_DEFAULT_ORCHESTRATOR_MODEL = "default_orchestrator_model"
        private const val KEY_DEFAULT_NEW_SESSION_PROVIDER = "default_new_session_provider"
        const val KEY_LIVE_NOTIFICATIONS = "live_notifications"
        const val KEY_PUSH_NOTIFICATIONS = "push_notifications"
        const val KEY_LIVE_ACTIVITIES = "live_activities"
        const val KEY_NOTIFICATION_COMPLETE_SOUND = "notification_complete_sound"
        const val KEY_NOTIFICATION_ACTION_SOUND = "notification_action_sound"
        const val KEY_NOTIFICATION_ERROR_SOUND = "notification_error_sound"
        const val DEFAULT_COMPLETE_SOUND = "glass"
        const val DEFAULT_ACTION_SOUND = "alarm"
        const val DEFAULT_ERROR_SOUND = "suspense"
        private const val KEY_LIVE_ACTIVITY_SUMMARY_VISIBILITY = "live_activity_summary_visibility"
        const val KEY_LIVE_ACTIVITY_SHOW_STOP_BUTTON = "live_activity_show_stop_button"
        const val KEY_LIVE_ACTIVITY_SHOW_APPROVAL_BUTTONS = "live_activity_show_approval_buttons"
        const val SUMMARY_VISIBILITY_ALWAYS = "always"
        const val SUMMARY_VISIBILITY_LOCK_SCREEN_HIDDEN = "lockScreenHidden"
        const val SUMMARY_VISIBILITY_NEVER = "never"
        private const val KEY_ENABLE_VOICE_MODE = "enable_voice_mode"
        private const val KEY_VOICE_TROUBLESHOOT_BUBBLE_SHOWN = "voice_troubleshoot_bubble_shown"
        private const val KEY_WEEKLY_PACE_CURSOR = "weekly_pace_cursor"
        private const val KEY_MODEL_PICKER_QUOTA_ENABLED = "model_picker_quota_enabled"
        private const val KEY_MODEL_PICKER_QUOTA_WEEKLY = "model_picker_quota_weekly"
        const val SORT_ORDER_RECENT = "recent"
        const val SORT_ORDER_CREATED = "created"

        private const val KEY_SELECTED_QUOTA_BUCKET = "selected_quota_bucket"
        private const val KEY_COCKPIT_EMAIL_MASKED = "cockpit_email_masked"
        private const val KEY_CONVERSATION_SORT_ORDER = "conversation_sort_order"
        private const val KEY_FCM_PUSH_TOKEN = "fcm_push_token"
        private const val KEY_LAN_URL = "lan_server_url"
        private const val KEY_RELAY_URL = "relay_server_url"
        private const val KEY_CUSTOM_URL = "custom_server_url"
        private const val KEY_LAST_VIEW_PREFIX = "ag_last_view_"
        private const val KEY_DRAFT_TEXT_PREFIX = "ag_draft_text_"
        private const val KEY_DRAFT_IMAGE_METAS_PREFIX = "draft_image_metas_"
        private const val KEY_DRAFT_SYNC_DEVICE_ID = "draft_sync_device_id"
        private const val KEY_DRAFT_SYNC_GLOBAL_REV = "draft_sync_global_rev"
        private const val KEY_DRAFT_SCOPE_REVS = "draft_sync_scope_revs_json"
        private const val KEY_DRAFT_REMOVED_ATTACHMENT_IDS = "draft_sync_removed_attachments_json"
        private const val KEY_DRAFT_RICH_TEXT_BY_SCOPE = "draft_sync_rich_text_json"
        private const val KEY_DRAFT_KNOWN_ACTIVE_SCOPES = "draft_sync_known_active_scopes_json"
        private const val KEY_CACHED_PROJECTS = "cached_projects_json"
        private const val KEY_CACHED_CONVERSATIONS = "cached_conversations_json"
        private const val KEY_DRAFT_SESSIONS = "cached_draft_sessions_json"
        private const val KEY_CACHED_MCP_SERVERS = "cached_mcp_servers_json"
        private const val KEY_CACHED_SKILLS = "cached_skills_json"
        private const val KEY_CACHED_MODEL_CATALOG = "cached_model_catalog_json"
        private const val KEY_DELETED_CONVERSATIONS = "ag_deleted_conversations"
        private const val KEY_PINNED_CONVERSATIONS = "ag_pinned_conversations"
        private const val KEY_WS_NOTE_PREFIX = "p3_ws_note_"
        private const val KEY_GATEWAY_PROFILES_V1 = "antigravity_gateway_profiles_v1"
        private const val KEY_ACTIVE_GATEWAY_PROFILE_ID_V1 = "antigravity_active_gateway_profile_id_v1"
        private const val KEY_IS_DEMO_MODE = "is_demo_mode"
        private const val KEY_CACHE_RETENTION_DAYS = "cache_retention_days_v1"
        private const val KEY_MEDIA_CACHE_MAX_MB = "media_cache_max_mb_v1"
        private const val KEY_TABLET_SPLIT_LAYOUT_ENABLED = "tablet_split_layout_enabled"
        private const val MAX_MEM_DRAFT_IMAGES_KB = 16 * 1024
        private val SAFE_DRAFT_DIR_KEY_REGEX = Regex("^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$")
        private val DRAFT_IMG_INDEX_REGEX = Regex("^draft_(\\d+)\\.png$")

        /**
         * Produces a strictly flat, filesystem-safe directory key for draft attachments and images.
         * Preserves backward compatibility for standard cascade IDs (including `/` and `:` normalized to `_`),
         * while deterministically hashing `.` / `..` / `profiles` / backslash / traversal / control inputs
         * so `clearDraftFiles` / `clearDraftImages` can never escape or wipe sibling namespaces.
         */
        internal fun sanitizeDraftDirKey(cascadeId: String): String {
            val normalized = cascadeId.trim().replace('/', '_').replace(':', '_')
            if (normalized.isNotEmpty() &&
                !normalized.equals("profiles", ignoreCase = true) &&
                !normalized.contains("..") &&
                SAFE_DRAFT_DIR_KEY_REGEX.matches(normalized)
            ) {
                return normalized
            }
            val digest = java.security.MessageDigest.getInstance("SHA-256")
                .digest(cascadeId.toByteArray(Charsets.UTF_8))
                .joinToString("") { "%02x".format(it) }
                .take(24)
            return "k_$digest"
        }

        internal fun parseDraftImageSortIndex(fileName: String): Int {
            return DRAFT_IMG_INDEX_REGEX.matchEntire(fileName)?.groupValues?.getOrNull(1)?.toIntOrNull()
                ?: Int.MAX_VALUE
        }
    }
}
