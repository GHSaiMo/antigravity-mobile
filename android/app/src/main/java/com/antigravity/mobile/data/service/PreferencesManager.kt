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

enum class ConversationGroupBy(val key: String) {
    PROJECT("project"),
    REPO("repo"),
    ENVIRONMENT("environment"),
    STATUS("status"),
    NONE("none");

    val displayName: String
        get() = when (this) {
            PROJECT -> "项目".loc
            REPO -> "Repo"
            ENVIRONMENT -> "环境".loc
            STATUS -> "状态".loc
            NONE -> "无".loc
        }

    companion object {
        fun fromKey(raw: String?): ConversationGroupBy = when (raw?.trim()?.lowercase()) {
            PROJECT.key -> PROJECT
            REPO.key -> REPO
            ENVIRONMENT.key -> ENVIRONMENT
            STATUS.key -> STATUS
            NONE.key -> NONE
            else -> NONE
        }
    }
}

enum class QuickNewChatTargetMode(val key: String) {
    WORKSPACE("workspace"),
    LAST_USED("last_used"),
    PURE_CHAT("pure_chat"),
    PICKER("picker");

    val displayName: String
        get() = when (this) {
            WORKSPACE -> "指定默认工作区".loc
            LAST_USED -> "记住上次使用的工作区".loc
            PURE_CHAT -> "独立对话".loc
            PICKER -> "每次弹出工作区列表".loc
        }

    companion object {
        fun fromKey(raw: String?): QuickNewChatTargetMode = when (raw) {
            WORKSPACE.key -> WORKSPACE
            LAST_USED.key -> LAST_USED
            PURE_CHAT.key -> PURE_CHAT
            PICKER.key -> PICKER
            else -> LAST_USED
        }
    }
}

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
    internal val securePrefs: SharedPreferences?
) {
    constructor(context: Context) : this(
        context,
        openSecurePrefs(context.applicationContext ?: context)
    )

    internal val appContext = context.applicationContext ?: context

    internal fun appCacheDir(): java.io.File = appContext.cacheDir
    internal fun appFilesDir(): java.io.File = appContext.filesDir

    internal val prefs: SharedPreferences =
        appContext.getSharedPreferences("agy_standard_prefs", Context.MODE_PRIVATE)

    // Keep backing helpers initialized before any StateFlow initializers or init blocks read them.
    internal val draftJson = JsonConfig.instance
    // Byte-budgeted LRU (16 MiB cap measured in KiB) so cached draft image byte arrays stay bounded in heap.
    internal val memDraftImages = object : android.util.LruCache<String, List<ByteArray>>(MAX_MEM_DRAFT_IMAGES_KB) {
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
    internal val draftImageDiskExecutor = java.util.concurrent.Executors.newSingleThreadExecutor { runnable ->
        Thread(runnable, "mgy-draft-img-io").apply { isDaemon = true }
    }
    // In-memory index of non-empty draft-image safeKeys for the active storage namespace so
    // Compose list rows calling hasDraftImages() never touch cacheDir / File.exists() on the UI thread.
    internal val draftImageIndexLock = Any()
    internal var draftImageIndexNamespace: String? = null
    internal var draftImageIndexedSafeKeys: MutableSet<String>? = null
    // In-memory index of non-empty draft-file safeKeys for the active storage namespace so
    // Compose list rows calling hasDraftFiles() never decode JSON or call File.exists() on the UI thread.
    internal val draftFileIndexLock = Any()
    internal var draftFileIndexNamespace: String? = null
    internal var draftFileIndexedSafeKeys: MutableSet<String>? = null
    // In-memory cache for large JSON blobs migrated out of agy_standard_prefs.xml into CacheManager files.
    internal val memJsonCache = java.util.concurrent.ConcurrentHashMap<String, String>()
    internal val jsonCacheGeneration = java.util.concurrent.atomic.AtomicLong(0L)
    // Instance-scoped in-memory caches for EncryptedSharedPreferences secrets (shared app-wide via
    // PreferencesManager.shared(), while keeping unit-test instances fully isolated).
    @Volatile
    internal var memDeviceTokenCache: CachedSecret? = null
    @Volatile
    internal var memDeviceIdCache: CachedSecret? = null
    @Volatile
    internal var memE2eeKeyCache: CachedSecret? = null
    @Volatile
    internal var memCfAccessClientIdCache: CachedSecret? = null
    @Volatile
    internal var memCfAccessClientSecretCache: CachedSecret? = null
    internal val memProfileCredentials = java.util.concurrent.ConcurrentHashMap<String, CachedSecret>()
    internal val pendingSecurePrefsClears = java.util.concurrent.atomic.AtomicInteger(0)
    internal val securePrefsClearGeneration = java.util.concurrent.atomic.AtomicLong(0L)
    // In-memory draft text cache + debounced flush queue to avoid full XML rewrites on every keystroke.
    internal val memDraftTexts = java.util.concurrent.ConcurrentHashMap<String, String>()
    internal val pendingDraftTextKeys = java.util.concurrent.ConcurrentHashMap.newKeySet<String>()
    internal val pendingDraftLocalSessions = java.util.concurrent.ConcurrentHashMap<String, Pair<String, Long>>()
    internal val draftTextFlushLock = Any()
    internal var draftTextFlushJob: kotlinx.coroutines.Job? = null
    internal val deletedTombstoneTTL = 600_000L
    internal val roamingSyncScope = kotlinx.coroutines.CoroutineScope(
        kotlinx.coroutines.Dispatchers.IO + kotlinx.coroutines.SupervisorJob()
    )
    @Volatile internal var isApplyingRemoteUIPrefs: Boolean = false
    @Volatile internal var lastRemoteUIPrefsUpdatedAtMs: Long = 0L

    init {
        AttachmentRules.setConfiguredMaxUploadMB(maxUploadMB)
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

    internal fun currentNamespace(): String =
        com.antigravity.mobile.data.model.GatewayRuntimeState.activeStorageNamespace.trim()

    internal fun scopedKey(baseKey: String, namespace: String = currentNamespace()): String {
        val ns = namespace.trim()
        return if (ns.isEmpty()) baseKey else "p_${ns}_$baseKey"
    }

    internal fun notifyActiveProfileMutatedIfNeeded() {
        if (!isApplyingGatewayProfile) {
            onActiveProfileMutated?.invoke()
        }
    }

    fun switchStorageNamespace(namespace: String, preserveCredentialCache: Boolean = false) = switchStorageNamespaceImpl(namespace, preserveCredentialCache)



    // MARK: - Per-Profile Secure Credentials & Profile Registry

    fun readLegacyDeviceToken(): String? = readLegacyDeviceTokenImpl()

    fun readLegacyDeviceId(): String? = readLegacyDeviceIdImpl()

    fun readLegacyE2eeKeyB64(): String? = readLegacyE2eeKeyB64Impl()


    fun clearLegacyCredentials() = clearLegacyCredentialsImpl()



    fun readProfileDeviceToken(profileId: String): String? = readProfileDeviceTokenImpl(profileId)


    fun readProfileDeviceId(profileId: String): String? = readProfileDeviceIdImpl(profileId)


    fun readProfileE2eeKeyB64(profileId: String): String? = readProfileE2eeKeyB64Impl(profileId)


    fun readProfileCfAccessClientId(profileId: String): String? = readProfileCfAccessClientIdImpl(profileId)


    fun readProfileCfAccessClientSecret(profileId: String): String? = readProfileCfAccessClientSecretImpl(profileId)


    fun writeProfileCfAccessCredentials(
        profileId: String,
        clientId: String?,
        clientSecret: String?
    ) = writeProfileCfAccessCredentialsImpl(profileId, clientId, clientSecret)


    fun writeProfileCredentials(
        profileId: String,
        deviceToken: String?,
        deviceId: String?,
        e2eeKeyB64: String?
    ) = writeProfileCredentialsImpl(profileId, deviceToken, deviceId, e2eeKeyB64)


    fun clearProfileCredentials(profileId: String) = clearProfileCredentialsImpl(profileId)


    fun loadGatewayProfilesJson(): String? = loadGatewayProfilesJsonImpl()


    fun saveGatewayProfilesJson(jsonStr: String) = saveGatewayProfilesJsonImpl(jsonStr)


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
    ) = applyProfileImpl(profile, profileDeviceToken, profileDeviceId, profileE2eeKeyB64, profileCfAccessClientId, profileCfAccessClientSecret)


    fun clearActiveGatewayEndpointsOnly() = clearActiveGatewayEndpointsOnlyImpl()


    fun clearStorageForNamespace(namespace: String) = clearStorageForNamespaceImpl(namespace)


    fun containsCachedCascade(cascadeId: String, namespace: String): Boolean = containsCachedCascadeImpl(cascadeId, namespace)


    internal val _themeModeFlow = MutableStateFlow(themeMode)
    val themeModeFlow: StateFlow<String> = _themeModeFlow.asStateFlow()

    internal val _userBubbleStyleFlow = MutableStateFlow(userBubbleStyle)
    val userBubbleStyleFlow: StateFlow<String> = _userBubbleStyleFlow.asStateFlow()

    internal val _gatewayPlatformFlow = MutableStateFlow(gatewayPlatform)
    val gatewayPlatformFlow: StateFlow<String?> = _gatewayPlatformFlow.asStateFlow()

    internal val _gatewayBaseUrlFlow = MutableStateFlow(gatewayBaseUrl)
    val gatewayBaseUrlFlow: StateFlow<String?> = _gatewayBaseUrlFlow.asStateFlow()

    var isDemoMode: Boolean
        get() = prefs.getBoolean(KEY_IS_DEMO_MODE, false)
        internal set(value) {
            prefs.edit().putBoolean(KEY_IS_DEMO_MODE, value).apply()
            _isDemoModeFlow.value = value
        }

    internal val _isDemoModeFlow = MutableStateFlow(prefs.getBoolean(KEY_IS_DEMO_MODE, false))
    val isDemoModeFlow: StateFlow<Boolean> = _isDemoModeFlow.asStateFlow()

    fun enterDemoMode() {
        isDemoMode = true
        DemoGateway.isEnabled = true
        DemoGateway.reset()
        tabletDesktopWorkbenchEnabled = false
        _gatewayPlatformFlow.value = "macos"
        _gatewayBaseUrlFlow.value = DemoGateway.BASE_URL
        _quickNewChatTargetVersionFlow.value = _quickNewChatTargetVersionFlow.value + 1
        com.antigravity.mobile.widget.WidgetUpdater.onGatewayOrPairingChanged(appContext, fetchImmediately = true)
    }

    fun exitDemoMode() {
        isDemoMode = false
        DemoGateway.isEnabled = false
        DemoGateway.reset()
        _gatewayPlatformFlow.value = gatewayPlatform
        _gatewayBaseUrlFlow.value = gatewayBaseUrl
        _quickNewChatTargetVersionFlow.value = _quickNewChatTargetVersionFlow.value + 1
        com.antigravity.mobile.widget.WidgetUpdater.onGatewayOrPairingChanged(appContext, fetchImmediately = false)
    }

    /** 建议提示词胶囊是否支持轻点直接发送上屏（默认关闭；开启后轻点直接发送，关闭时轻点填框、长按 1.2 秒发送） */
    var suggestedReplyTapToSend: Boolean
        get() = prefs.getBoolean(KEY_SUGGESTED_REPLY_TAP_TO_SEND, false)
        set(value) {
            prefs.edit().putBoolean(KEY_SUGGESTED_REPLY_TAP_TO_SEND, value).apply()
            _suggestedReplyTapToSendFlow.value = value
        }

    internal val _suggestedReplyTapToSendFlow = MutableStateFlow(prefs.getBoolean(KEY_SUGGESTED_REPLY_TAP_TO_SEND, false))
    val suggestedReplyTapToSendFlow: StateFlow<Boolean> = _suggestedReplyTapToSendFlow.asStateFlow()

    /** 首页悬浮快捷新建按钮（默认关闭；开启后在首页拇指区悬浮「+」按钮，支持拖拽吸边与原地长按滑选工作区） */
    var showFloatingQuickNewChatButton: Boolean
        get() = prefs.getBoolean(KEY_SHOW_FLOATING_QUICK_NEW_CHAT_BUTTON, false)
        set(value) {
            prefs.edit().putBoolean(KEY_SHOW_FLOATING_QUICK_NEW_CHAT_BUTTON, value).apply()
            _showFloatingQuickNewChatButtonFlow.value = value
        }

    internal val _showFloatingQuickNewChatButtonFlow = MutableStateFlow(prefs.getBoolean(KEY_SHOW_FLOATING_QUICK_NEW_CHAT_BUTTON, false))
    val showFloatingQuickNewChatButtonFlow: StateFlow<Boolean> = _showFloatingQuickNewChatButtonFlow.asStateFlow()

    /** 首页悬浮快捷新建按钮垂直位置比例（0.12..0.88，默认 0.64） */
    var floatingQuickNewChatVerticalRatio: Float
        get() = prefs.getFloat(KEY_FLOATING_QUICK_NEW_CHAT_VERTICAL_RATIO, 0.64f).coerceIn(0.12f, 0.88f)
        set(value) {
            val clamped = value.coerceIn(0.12f, 0.88f)
            prefs.edit().putFloat(KEY_FLOATING_QUICK_NEW_CHAT_VERTICAL_RATIO, clamped).apply()
            _floatingQuickNewChatVerticalRatioFlow.value = clamped
        }

    internal val _floatingQuickNewChatVerticalRatioFlow = MutableStateFlow(
        prefs.getFloat(KEY_FLOATING_QUICK_NEW_CHAT_VERTICAL_RATIO, 0.64f).coerceIn(0.12f, 0.88f)
    )
    val floatingQuickNewChatVerticalRatioFlow: StateFlow<Float> = _floatingQuickNewChatVerticalRatioFlow.asStateFlow()

    /** 首页悬浮快捷新建按钮吸附边缘：false = 右侧（默认），true = 左侧 */
    var floatingQuickNewChatOnLeadingEdge: Boolean
        get() = prefs.getBoolean(KEY_FLOATING_QUICK_NEW_CHAT_ON_LEADING_EDGE, false)
        set(value) {
            prefs.edit().putBoolean(KEY_FLOATING_QUICK_NEW_CHAT_ON_LEADING_EDGE, value).apply()
            _floatingQuickNewChatOnLeadingEdgeFlow.value = value
        }

    internal val _floatingQuickNewChatOnLeadingEdgeFlow = MutableStateFlow(
        prefs.getBoolean(KEY_FLOATING_QUICK_NEW_CHAT_ON_LEADING_EDGE, false)
    )
    val floatingQuickNewChatOnLeadingEdgeFlow: StateFlow<Boolean> = _floatingQuickNewChatOnLeadingEdgeFlow.asStateFlow()

    var quickNewChatTargetMode: QuickNewChatTargetMode
        get() = QuickNewChatTargetMode.fromKey(prefs.getString(KEY_QUICK_NEW_CHAT_TARGET_MODE, QuickNewChatTargetMode.LAST_USED.key))
        set(value) {
            prefs.edit().putString(KEY_QUICK_NEW_CHAT_TARGET_MODE, value.key).apply()
            _quickNewChatTargetModeFlow.value = value
            _quickNewChatTargetVersionFlow.value = _quickNewChatTargetVersionFlow.value + 1
        }

    internal val _quickNewChatTargetModeFlow = MutableStateFlow(
        QuickNewChatTargetMode.fromKey(prefs.getString(KEY_QUICK_NEW_CHAT_TARGET_MODE, QuickNewChatTargetMode.LAST_USED.key))
    )
    val quickNewChatTargetModeFlow: StateFlow<QuickNewChatTargetMode> = _quickNewChatTargetModeFlow.asStateFlow()

    internal val _quickNewChatTargetVersionFlow = MutableStateFlow(0)
    val quickNewChatTargetVersionFlow: StateFlow<Int> = _quickNewChatTargetVersionFlow.asStateFlow()

    private fun quickNewChatScopePrefix(): String =
        if (isDemoMode) "demo_" else scopedKey("")

    var quickNewChatWorkspaceUri: String
        get() = prefs.getString("${quickNewChatScopePrefix()}$KEY_QUICK_NEW_CHAT_WORKSPACE_URI", "").orEmpty()
        set(value) {
            prefs.edit().putString("${quickNewChatScopePrefix()}$KEY_QUICK_NEW_CHAT_WORKSPACE_URI", value).apply()
            _quickNewChatTargetVersionFlow.value = _quickNewChatTargetVersionFlow.value + 1
        }

    var quickNewChatWorkspaceName: String
        get() = prefs.getString("${quickNewChatScopePrefix()}$KEY_QUICK_NEW_CHAT_WORKSPACE_NAME", "").orEmpty()
        set(value) {
            prefs.edit().putString("${quickNewChatScopePrefix()}$KEY_QUICK_NEW_CHAT_WORKSPACE_NAME", value).apply()
            _quickNewChatTargetVersionFlow.value = _quickNewChatTargetVersionFlow.value + 1
        }

    var lastUsedQuickNewWorkspaceUri: String
        get() = prefs.getString("${quickNewChatScopePrefix()}$KEY_LAST_USED_QUICK_NEW_WORKSPACE_URI", "").orEmpty()
        set(value) {
            prefs.edit().putString("${quickNewChatScopePrefix()}$KEY_LAST_USED_QUICK_NEW_WORKSPACE_URI", value).apply()
            _quickNewChatTargetVersionFlow.value = _quickNewChatTargetVersionFlow.value + 1
        }

    var lastUsedQuickNewWorkspaceName: String
        get() = prefs.getString("${quickNewChatScopePrefix()}$KEY_LAST_USED_QUICK_NEW_WORKSPACE_NAME", "").orEmpty()
        set(value) {
            prefs.edit().putString("${quickNewChatScopePrefix()}$KEY_LAST_USED_QUICK_NEW_WORKSPACE_NAME", value).apply()
            _quickNewChatTargetVersionFlow.value = _quickNewChatTargetVersionFlow.value + 1
        }

    fun selectQuickNewChatDefaultWorkspace(project: ProjectItem) {
        if (project.isPureChat || project.isCloud || project.archived) return
        val key = project.uri.ifBlank { project.rawId.orEmpty() }
        quickNewChatWorkspaceUri = key
        quickNewChatWorkspaceName = project.name
        quickNewChatTargetMode = QuickNewChatTargetMode.WORKSPACE
    }

    fun recordLastUsedQuickNewWorkspace(project: ProjectItem) {
        if (project.isPureChat) {
            lastUsedQuickNewWorkspaceUri = QUICK_NEW_CHAT_PURE_CHAT_SENTINEL
            lastUsedQuickNewWorkspaceName = ""
            return
        }
        if (project.isCloud || project.archived) return
        val key = project.uri.ifBlank { project.rawId.orEmpty() }
        if (key.isNotBlank()) lastUsedQuickNewWorkspaceUri = key
        if (project.name.isNotBlank()) lastUsedQuickNewWorkspaceName = project.name
    }

    private fun matchQuickNewChatWorkspace(
        uriOrId: String,
        name: String,
        projects: List<ProjectItem>
    ): ProjectItem? {
        val cleanKey = uriOrId.trim()
        if (cleanKey == QUICK_NEW_CHAT_PURE_CHAT_SENTINEL) return null
        val cleanName = name.trim()
        val workspaceOnly = projects.filter { !it.isPureChat && !it.isCloud && !it.archived }
        if (cleanKey.isNotEmpty()) {
            workspaceOnly.firstOrNull {
                it.uri == cleanKey || it.rawId == cleanKey || it.id == cleanKey
            }?.let { return it }
        }
        if (cleanName.isNotEmpty()) {
            val matches = workspaceOnly.filter {
                it.name.equals(cleanName, ignoreCase = true) || it.displayName.equals(cleanName, ignoreCase = true)
            }
            if (matches.size == 1) return matches.first()
        }
        return null
    }

    fun selectedQuickNewChatWorkspace(projects: List<ProjectItem>): ProjectItem? {
        if (quickNewChatTargetMode != QuickNewChatTargetMode.WORKSPACE) return null
        return matchQuickNewChatWorkspace(quickNewChatWorkspaceUri, quickNewChatWorkspaceName, projects)
    }

    fun resolveQuickNewChatProject(projects: List<ProjectItem>): ProjectItem? {
        val workspaceOnly = projects.filter { !it.isPureChat && !it.isCloud && !it.archived }
        return when (quickNewChatTargetMode) {
            QuickNewChatTargetMode.PICKER -> null
            QuickNewChatTargetMode.PURE_CHAT -> ProjectItem.PURE_CHAT
            QuickNewChatTargetMode.LAST_USED ->
                if (lastUsedQuickNewWorkspaceUri.trim() == QUICK_NEW_CHAT_PURE_CHAT_SENTINEL) {
                    ProjectItem.PURE_CHAT
                } else {
                    matchQuickNewChatWorkspace(lastUsedQuickNewWorkspaceUri, lastUsedQuickNewWorkspaceName, workspaceOnly)
                        ?: workspaceOnly.firstOrNull()
                }
            QuickNewChatTargetMode.WORKSPACE ->
                matchQuickNewChatWorkspace(quickNewChatWorkspaceUri, quickNewChatWorkspaceName, workspaceOnly)
                    ?: matchQuickNewChatWorkspace(lastUsedQuickNewWorkspaceUri, lastUsedQuickNewWorkspaceName, workspaceOnly)
                    ?: workspaceOnly.firstOrNull()
        }
    }

    fun quickNewChatTargetSummary(projects: List<ProjectItem>): String {
        val workspaceOnly = projects.filter { !it.isPureChat && !it.isCloud && !it.archived }
        return when (quickNewChatTargetMode) {
            QuickNewChatTargetMode.WORKSPACE -> {
                val matched = matchQuickNewChatWorkspace(quickNewChatWorkspaceUri, quickNewChatWorkspaceName, workspaceOnly)
                matched?.displayName ?: "未指定工作区".loc
            }
            QuickNewChatTargetMode.LAST_USED -> {
                val resolved = resolveQuickNewChatProject(workspaceOnly)
                if (resolved != null) {
                    val label = if (resolved.isPureChat) "独立对话".loc else resolved.displayName
                    "${"上次".loc} · $label"
                } else {
                    "记住上次工作区".loc
                }
            }
            QuickNewChatTargetMode.PURE_CHAT -> "独立对话".loc
            QuickNewChatTargetMode.PICKER -> "每次弹出工作区列表".loc
        }
    }

    internal val _enableVoiceModeFlow = MutableStateFlow(prefs.getBoolean(KEY_ENABLE_VOICE_MODE, false))
    val enableVoiceModeFlow: StateFlow<Boolean> = _enableVoiceModeFlow.asStateFlow()

    internal val _enableWeChatHoldToTalkFlow = MutableStateFlow(prefs.getBoolean(KEY_ENABLE_WECHAT_HOLD_TO_TALK, true))
    val enableWeChatHoldToTalkFlow: StateFlow<Boolean> = _enableWeChatHoldToTalkFlow.asStateFlow()

    internal val _dictationHoldToTalkAutoSendFlow = MutableStateFlow(prefs.getBoolean(KEY_DICTATION_HOLD_TO_TALK_AUTO_SEND, false))
    val dictationHoldToTalkAutoSendFlow: StateFlow<Boolean> = _dictationHoldToTalkAutoSendFlow.asStateFlow()

    internal val _wechatVoiceBarActiveFlow = MutableStateFlow(prefs.getBoolean(KEY_WECHAT_VOICE_BAR_ACTIVE, false))
    val wechatVoiceBarActiveFlow: StateFlow<Boolean> = _wechatVoiceBarActiveFlow.asStateFlow()

    internal val _voiceNameFlow = MutableStateFlow(
        prefs.getString(KEY_VOICE_NAME, DEFAULT_VOICE_NAME)?.trim().orEmpty().ifEmpty { DEFAULT_VOICE_NAME }
    )
    val voiceNameFlow: StateFlow<String> = _voiceNameFlow.asStateFlow()

    internal val _voiceSpeakerAudioModeFlow = MutableStateFlow(
        normalizeVoiceSpeakerAudioMode(prefs.getString(KEY_VOICE_SPEAKER_AUDIO_MODE, VOICE_SPEAKER_MODE_CALL))
    )
    val voiceSpeakerAudioModeFlow: StateFlow<String> = _voiceSpeakerAudioModeFlow.asStateFlow()

    internal val _availableVoicesFlow = MutableStateFlow(DEFAULT_AVAILABLE_VOICES)
    val availableVoicesFlow: StateFlow<List<String>> = _availableVoicesFlow.asStateFlow()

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
            com.antigravity.mobile.widget.WidgetUpdater.onAppearanceOrPrefsChanged(appContext)
        }

    internal val _weeklyPaceCursorFlow = MutableStateFlow(weeklyPaceCursorEnabled)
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

    internal val _modelPickerQuotaEnabledFlow = MutableStateFlow(modelPickerQuotaEnabled)
    val modelPickerQuotaEnabledFlow: StateFlow<Boolean> = _modelPickerQuotaEnabledFlow.asStateFlow()

    /** 模型选择器余量窗口：false = 5h（默认），true = Weekly */
    var modelPickerQuotaWeekly: Boolean
        get() = prefs.getBoolean(KEY_MODEL_PICKER_QUOTA_WEEKLY, false)
        set(value) {
            prefs.edit().putBoolean(KEY_MODEL_PICKER_QUOTA_WEEKLY, value).apply()
            ModelPickerQuotaCache.weekly.value = value
            pushRoamingPref { it.updateUIPreferences(modelPickerQuotaWindow = if (value) "weekly" else "5h") }
        }

    internal val modelPickerQuotaPrefsSynced: Unit = run {
        ModelPickerQuotaCache.enabled.value = modelPickerQuotaEnabled
        ModelPickerQuotaCache.weekly.value = modelPickerQuotaWeekly
    }

    var selectedQuotaBucket: QuotaBucketKind
        get() = QuotaBucketKind.fromKey(prefs.getString(KEY_SELECTED_QUOTA_BUCKET, QuotaBucketKind.GEMINI_5H.key))
        set(value) {
            prefs.edit().putString(KEY_SELECTED_QUOTA_BUCKET, value.key).apply()
            _selectedQuotaBucketFlow.value = value
            pushRoamingPref { it.updateUIPreferences(selectedQuotaBucket = value.key) }
            com.antigravity.mobile.widget.WidgetUpdater.onAppearanceOrPrefsChanged(appContext)
        }

    internal val _selectedQuotaBucketFlow = MutableStateFlow(selectedQuotaBucket)
    val selectedQuotaBucketFlow: StateFlow<QuotaBucketKind> = _selectedQuotaBucketFlow.asStateFlow()

    /** 新建对话页是否展示快捷启动台（默认关闭；开启后展示快捷指令与常用模板，关闭后切回纯空白态并自动拉起键盘） */
    var newChatLaunchpadEnabled: Boolean
        get() = prefs.getBoolean(KEY_NEW_CHAT_LAUNCHPAD_ENABLED, false)
        set(value) {
            prefs.edit().putBoolean(KEY_NEW_CHAT_LAUNCHPAD_ENABLED, value).apply()
            _newChatLaunchpadEnabledFlow.value = value
            pushRoamingPref { it.updateUIPreferences(newChatLaunchpadEnabled = value) }
        }

    internal val _newChatLaunchpadEnabledFlow = MutableStateFlow(newChatLaunchpadEnabled)
    val newChatLaunchpadEnabledFlow: StateFlow<Boolean> = _newChatLaunchpadEnabledFlow.asStateFlow()

    /** 是否在聊天底边栏显示单会话权限胶囊（默认关闭；关闭时仍可长按右上角工具按钮修改当前会话权限） */
    var showInputBarPermissionChip: Boolean
        get() = prefs.getBoolean(KEY_SHOW_INPUT_BAR_PERMISSION_CHIP, false)
        set(value) {
            prefs.edit().putBoolean(KEY_SHOW_INPUT_BAR_PERMISSION_CHIP, value).apply()
            _showInputBarPermissionChipFlow.value = value
            pushRoamingPref { it.updateUIPreferences(showInputBarPermissionChip = value) }
        }

    internal val _showInputBarPermissionChipFlow = MutableStateFlow(showInputBarPermissionChip)
    val showInputBarPermissionChipFlow: StateFlow<Boolean> = _showInputBarPermissionChipFlow.asStateFlow()

    /** 点击停止按钮时是否弹窗进行二次确认（默认关闭；开启后所有停止按钮均先弹窗确认，防止误触中断任务） */
    var confirmBeforeStop: Boolean
        get() = prefs.getBoolean(KEY_CONFIRM_BEFORE_STOP, false)
        set(value) {
            prefs.edit().putBoolean(KEY_CONFIRM_BEFORE_STOP, value).apply()
            _confirmBeforeStopFlow.value = value
            pushRoamingPref { it.updateUIPreferences(confirmBeforeStop = value) }
        }

    internal val _confirmBeforeStopFlow = MutableStateFlow(confirmBeforeStop)
    val confirmBeforeStopFlow: StateFlow<Boolean> = _confirmBeforeStopFlow.asStateFlow()

    /** 是否将首页会话按工作区折叠为文件夹分组（与 Gateway / iOS / Web 漫游偏好对齐，默认开启） */
    var groupByWorkspace: Boolean
        get() = prefs.getBoolean(KEY_GROUP_BY_WORKSPACE, true)
        set(value) {
            prefs.edit().putBoolean(KEY_GROUP_BY_WORKSPACE, value).apply()
            _groupByWorkspaceFlow.value = value
            pushRoamingPref { it.updateUIPreferences(groupByWorkspace = value) }
        }

    internal val _groupByWorkspaceFlow = MutableStateFlow(groupByWorkspace)
    val groupByWorkspaceFlow: StateFlow<Boolean> = _groupByWorkspaceFlow.asStateFlow()

    // MARK: - Home & Chat Interface Preferences (设备本地独立可控)

    /** 上一次启用的非「无」分组依据，关闭后再开启时原样恢复（默认「项目」） */
    var lastActiveConversationGroupBy: ConversationGroupBy
        get() {
            val parsed = ConversationGroupBy.fromKey(prefs.getString(KEY_LAST_ACTIVE_CONVERSATION_GROUP_BY, ConversationGroupBy.PROJECT.key))
            return if (parsed == ConversationGroupBy.NONE) ConversationGroupBy.PROJECT else parsed
        }
        set(value) {
            val resolved = if (value == ConversationGroupBy.NONE) ConversationGroupBy.PROJECT else value
            prefs.edit().putString(KEY_LAST_ACTIVE_CONVERSATION_GROUP_BY, resolved.key).apply()
        }

    /** 首页 5 维列表分组依据（项目 / Repo / 环境 / 状态 / 无，设备本地） */
    var conversationGroupBy: ConversationGroupBy
        get() {
            val stored = prefs.getString(KEY_CONVERSATION_GROUP_BY, null)
            if (stored != null) return ConversationGroupBy.fromKey(stored)
            return if (prefs.getBoolean(KEY_GROUP_CONVERSATIONS_BY_WORKSPACE, false)) {
                ConversationGroupBy.PROJECT
            } else {
                ConversationGroupBy.NONE
            }
        }
        set(value) {
            val editor = prefs.edit().putString(KEY_CONVERSATION_GROUP_BY, value.key)
            val grouped = value != ConversationGroupBy.NONE
            editor.putBoolean(KEY_GROUP_CONVERSATIONS_BY_WORKSPACE, grouped)
            if (grouped) {
                editor.putString(KEY_LAST_ACTIVE_CONVERSATION_GROUP_BY, value.key)
            }
            editor.apply()
            _conversationGroupByFlow.value = value
            _groupConversationsByWorkspaceFlow.value = grouped
        }

    internal val _conversationGroupByFlow = MutableStateFlow(conversationGroupBy)
    val conversationGroupByFlow: StateFlow<ConversationGroupBy> = _conversationGroupByFlow.asStateFlow()

    /** 按项目分组且「最近活动」排序时，允许解除项目顺序锁定并按最近活动动态排序（默认开启，手动拖动项目后自动关闭以锁定顺序） */
    var sortProjectFoldersByRecentActivity: Boolean
        get() = prefs.getBoolean(KEY_SORT_PROJECT_FOLDERS_BY_RECENT_ACTIVITY, true)
        set(value) {
            prefs.edit().putBoolean(KEY_SORT_PROJECT_FOLDERS_BY_RECENT_ACTIVITY, value).apply()
            _sortProjectFoldersByRecentActivityFlow.value = value
        }

    internal val _sortProjectFoldersByRecentActivityFlow = MutableStateFlow(sortProjectFoldersByRecentActivity)
    val sortProjectFoldersByRecentActivityFlow: StateFlow<Boolean> = _sortProjectFoldersByRecentActivityFlow.asStateFlow()

    /** 首页：工作区折叠分组与抽屉（设备本地兼容布尔开关；开启恢复上次分组依据，关闭切为「无」） */
    var groupConversationsByWorkspace: Boolean
        get() = conversationGroupBy != ConversationGroupBy.NONE
        set(value) {
            conversationGroupBy = if (value) lastActiveConversationGroupBy else ConversationGroupBy.NONE
        }

    internal val _groupConversationsByWorkspaceFlow = MutableStateFlow(groupConversationsByWorkspace)
    val groupConversationsByWorkspaceFlow: StateFlow<Boolean> = _groupConversationsByWorkspaceFlow.asStateFlow()

    /** 首页：状态快捷筛选条（设备本地，默认关闭） */
    var showHomeStatusFilterBar: Boolean
        get() = prefs.getBoolean(KEY_SHOW_HOME_STATUS_FILTER_BAR, false)
        set(value) {
            prefs.edit().putBoolean(KEY_SHOW_HOME_STATUS_FILTER_BAR, value).apply()
            _showHomeStatusFilterBarFlow.value = value
        }

    internal val _showHomeStatusFilterBarFlow = MutableStateFlow(showHomeStatusFilterBar)
    val showHomeStatusFilterBarFlow: StateFlow<Boolean> = _showHomeStatusFilterBarFlow.asStateFlow()

    /** 平板/宽屏：大屏左右双栏分屏布局（设备本地，默认开启；关闭后大屏也保持单栏导航） */
    var tabletSplitLayoutEnabled: Boolean
        get() = prefs.getBoolean(KEY_TABLET_SPLIT_LAYOUT_ENABLED, true)
        set(value) {
            prefs.edit().putBoolean(KEY_TABLET_SPLIT_LAYOUT_ENABLED, value).apply()
            _tabletSplitLayoutEnabledFlow.value = value
        }

    internal val _tabletSplitLayoutEnabledFlow = MutableStateFlow(tabletSplitLayoutEnabled)
    val tabletSplitLayoutEnabledFlow: StateFlow<Boolean> = _tabletSplitLayoutEnabledFlow.asStateFlow()

    /** 平板/宽屏：可选内嵌电脑端桌面工作台模式（默认关闭，仅已配对非演示模式可用） */
    var tabletDesktopWorkbenchEnabled: Boolean
        get() = prefs.getBoolean(KEY_TABLET_DESKTOP_WORKBENCH_ENABLED, false)
        set(value) {
            prefs.edit().putBoolean(KEY_TABLET_DESKTOP_WORKBENCH_ENABLED, value).apply()
            _tabletDesktopWorkbenchEnabledFlow.value = value
        }

    internal val _tabletDesktopWorkbenchEnabledFlow = MutableStateFlow(tabletDesktopWorkbenchEnabled)
    val tabletDesktopWorkbenchEnabledFlow: StateFlow<Boolean> = _tabletDesktopWorkbenchEnabledFlow.asStateFlow()

    /** 本地历史对话与媒体缓存保留天数（默认 2 天，按时间自动滚动清理） */
    var cacheRetentionDays: Int
        get() = prefs.getInt(KEY_CACHE_RETENTION_DAYS, 2).coerceIn(1, 30)
        set(value) {
            val clamped = value.coerceIn(1, 30)
            prefs.edit().putInt(KEY_CACHE_RETENTION_DAYS, clamped).apply()
            _cacheRetentionDaysFlow.value = clamped
        }

    internal val _cacheRetentionDaysFlow = MutableStateFlow(cacheRetentionDays)
    val cacheRetentionDaysFlow: StateFlow<Int> = _cacheRetentionDaysFlow.asStateFlow()

    /** 本地发送/查看媒体缓存上限 MB（默认 1024 MB = 1 GB） */
    var mediaCacheMaxMB: Int
        get() = prefs.getInt(KEY_MEDIA_CACHE_MAX_MB, 1024).coerceIn(100, 4096)
        set(value) {
            val clamped = value.coerceIn(100, 4096)
            prefs.edit().putInt(KEY_MEDIA_CACHE_MAX_MB, clamped).apply()
            _mediaCacheMaxMBFlow.value = clamped
        }

    internal val _mediaCacheMaxMBFlow = MutableStateFlow(mediaCacheMaxMB)
    val mediaCacheMaxMBFlow: StateFlow<Int> = _mediaCacheMaxMBFlow.asStateFlow()

    /** 网关同步的单文件直连上传上限 MB（默认 200 MB，范围 10..4096 MB） */
    var maxUploadMB: Int
        get() = AttachmentRules.normalizeMaxUploadMB(
            prefs.getInt(KEY_MAX_UPLOAD_MB, AttachmentRules.DEFAULT_MAX_UPLOAD_MB)
        )
        set(value) {
            val clamped = AttachmentRules.setConfiguredMaxUploadMB(value)
            prefs.edit().putInt(KEY_MAX_UPLOAD_MB, clamped).apply()
            _maxUploadMBFlow.value = clamped
        }

    internal val _maxUploadMBFlow = MutableStateFlow(maxUploadMB)
    val maxUploadMBFlow: StateFlow<Int> = _maxUploadMBFlow.asStateFlow()

    /** 首页：会话卡片 Git 分支标签（设备本地，默认关闭） */
    var showConversationBranchBadge: Boolean
        get() = prefs.getBoolean(KEY_SHOW_CONVERSATION_BRANCH_BADGE, false)
        set(value) {
            prefs.edit().putBoolean(KEY_SHOW_CONVERSATION_BRANCH_BADGE, value).apply()
            _showConversationBranchBadgeFlow.value = value
        }

    internal val _showConversationBranchBadgeFlow = MutableStateFlow(showConversationBranchBadge)
    val showConversationBranchBadgeFlow: StateFlow<Boolean> = _showConversationBranchBadgeFlow.asStateFlow()

    /** 首页：会话卡片左下角项目图标点击聚合筛选（设备本地，默认开启；关闭后图标仅作展示，避免打开会话时误触） */
    var cardIconWorkspaceFilterEnabled: Boolean
        get() = prefs.getBoolean(KEY_CARD_ICON_WORKSPACE_FILTER_ENABLED, true)
        set(value) {
            prefs.edit().putBoolean(KEY_CARD_ICON_WORKSPACE_FILTER_ENABLED, value).apply()
            _cardIconWorkspaceFilterEnabledFlow.value = value
        }

    internal val _cardIconWorkspaceFilterEnabledFlow = MutableStateFlow(cardIconWorkspaceFilterEnabled)
    val cardIconWorkspaceFilterEnabledFlow: StateFlow<Boolean> = _cardIconWorkspaceFilterEnabledFlow.asStateFlow()

    /** 首页大标题显示当前主机名（设备本地，默认关闭；开启后首页大标题直接显示当前已连接主机名称） */
    var showActiveHostAsHomeTitle: Boolean
        get() = prefs.getBoolean(KEY_SHOW_ACTIVE_HOST_AS_HOME_TITLE, false)
        set(value) {
            prefs.edit().putBoolean(KEY_SHOW_ACTIVE_HOST_AS_HOME_TITLE, value).apply()
            _showActiveHostAsHomeTitleFlow.value = value
        }

    internal val _showActiveHostAsHomeTitleFlow = MutableStateFlow(showActiveHostAsHomeTitle)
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

    internal val _taskAssistModeFlow = MutableStateFlow(taskAssistMode)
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

    internal val _useFloatingOverviewHubFlow = MutableStateFlow(useFloatingOverviewHub)
    val useFloatingOverviewHubFlow: StateFlow<Boolean> = _useFloatingOverviewHubFlow.asStateFlow()

    /** 对话界面：轻量气泡附件菜单（设备本地，默认关闭） */
    var useGlassAttachmentPopover: Boolean
        get() = prefs.getBoolean(KEY_USE_GLASS_ATTACHMENT_POPOVER, false)
        set(value) {
            prefs.edit().putBoolean(KEY_USE_GLASS_ATTACHMENT_POPOVER, value).apply()
            _useGlassAttachmentPopoverFlow.value = value
        }

    internal val _useGlassAttachmentPopoverFlow = MutableStateFlow(useGlassAttachmentPopover)
    val useGlassAttachmentPopoverFlow: StateFlow<Boolean> = _useGlassAttachmentPopoverFlow.asStateFlow()

    /** 对话界面：底部 24pt 悬浮输入框与快捷「忽略」操作（工作台子选项，默认关闭，须手动单独开启） */
    var useFloatingComposer: Boolean
        get() = prefs.getBoolean(KEY_USE_FLOATING_COMPOSER, false)
        set(value) {
            prefs.edit().putBoolean(KEY_USE_FLOATING_COMPOSER, value).apply()
            _useFloatingComposerFlow.value = value
        }

    internal val _useFloatingComposerFlow = MutableStateFlow(useFloatingComposer)
    val useFloatingComposerFlow: StateFlow<Boolean> = _useFloatingComposerFlow.asStateFlow()

    /** 显示设置：队列合并发送（默认关闭，关闭保持经典上游队列直通；开启同步至网关 /gateway/queue-mode） */
    var managedQueueMergeEnabled: Boolean
        get() = prefs.getBoolean(KEY_MANAGED_QUEUE_MERGE_ENABLED, false)
        set(value) {
            prefs.edit().putBoolean(KEY_MANAGED_QUEUE_MERGE_ENABLED, value).apply()
            _managedQueueMergeEnabledFlow.value = value
        }

    internal val _managedQueueMergeEnabledFlow = MutableStateFlow(managedQueueMergeEnabled)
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

    internal val _messageDeliveryStrategyFlow = MutableStateFlow(messageDeliveryStrategy)
    val messageDeliveryStrategyFlow: StateFlow<String> = _messageDeliveryStrategyFlow.asStateFlow()

    var cockpitEmailMasked: Boolean
        get() = prefs.getBoolean(KEY_COCKPIT_EMAIL_MASKED, false)
        set(value) {
            prefs.edit().putBoolean(KEY_COCKPIT_EMAIL_MASKED, value).apply()
            _cockpitEmailMaskedFlow.value = value
            pushRoamingPref { it.updateUIPreferences(cockpitEmailMasked = value) }
            com.antigravity.mobile.widget.WidgetUpdater.onAppearanceOrPrefsChanged(appContext)
        }

    internal val _cockpitEmailMaskedFlow = MutableStateFlow(cockpitEmailMasked)
    val cockpitEmailMaskedFlow: StateFlow<Boolean> = _cockpitEmailMaskedFlow.asStateFlow()

    /** 首页会话列表排序方式："recent"（最近更新，默认）、"last_prompt"（最近提问）或 "created"（手动排序）。 */
    var conversationSortOrder: String
        get() = when (prefs.getString(KEY_CONVERSATION_SORT_ORDER, SORT_ORDER_RECENT)) {
            SORT_ORDER_CREATED -> SORT_ORDER_CREATED
            SORT_ORDER_LAST_PROMPT -> SORT_ORDER_LAST_PROMPT
            else -> SORT_ORDER_RECENT
        }
        set(value) {
            val normalized = when (value) {
                SORT_ORDER_CREATED -> SORT_ORDER_CREATED
                SORT_ORDER_LAST_PROMPT -> SORT_ORDER_LAST_PROMPT
                else -> SORT_ORDER_RECENT
            }
            prefs.edit().putString(KEY_CONVERSATION_SORT_ORDER, normalized).apply()
            _conversationSortOrderFlow.value = normalized
        }

    internal val _conversationSortOrderFlow = MutableStateFlow(conversationSortOrder)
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
            com.antigravity.mobile.widget.WidgetUpdater.onAppearanceOrPrefsChanged(appContext)
        }

    var userBubbleStyle: String
        get() = com.antigravity.mobile.ui.theme.UserBubbleStyle.fromId(
            prefs.getString(KEY_USER_BUBBLE_STYLE, "indigo")
        ).id
        set(value) {
            val normalized = com.antigravity.mobile.ui.theme.UserBubbleStyle.fromId(value).id
            prefs.edit().putString(KEY_USER_BUBBLE_STYLE, normalized).apply()
            _userBubbleStyleFlow.value = normalized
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

    internal val _displayCurrencyFlow = MutableStateFlow(displayCurrency)
    val displayCurrencyFlow: StateFlow<String> = _displayCurrencyFlow.asStateFlow()

    /** Token 历史页用户手动选择过的图表类型（空字符串表示自动按活跃天数决定） */
    var tokenHistoryChartType: String
        get() = prefs.getString(KEY_TOKEN_HISTORY_CHART_TYPE, "") ?: ""
        set(value) {
            prefs.edit().putString(KEY_TOKEN_HISTORY_CHART_TYPE, value).apply()
        }

    fun resolvedShareCardSkin(isSystemDark: Boolean): com.antigravity.mobile.ui.theme.ThemePreset = resolvedShareCardSkinImpl(isSystemDark)


    var fontSizeScale: String
        get() = normalizeFontSizeScale(prefs.getString(KEY_FONT_SIZE_SCALE, "standard"))
        set(value) {
            val normalized = normalizeFontSizeScale(value)
            prefs.edit().putString(KEY_FONT_SIZE_SCALE, normalized).apply()
            _fontSizeScaleFlow.value = normalized
        }

    internal val _fontSizeScaleFlow = MutableStateFlow(fontSizeScale)
    val fontSizeScaleFlow: StateFlow<String> = _fontSizeScaleFlow.asStateFlow()

    /** 对话界面：展开工具执行详情（默认开启；关闭后收起为单行摘要） */
    var showToolDetails: Boolean
        get() = prefs.getBoolean(KEY_SHOW_TOOL_DETAILS, true)
        set(value) {
            prefs.edit().putBoolean(KEY_SHOW_TOOL_DETAILS, value).apply()
            _showToolDetailsFlow.value = value
            pushRoamingPref { it.updateUIPreferences(showToolDetails = value) }
        }

    internal val _showToolDetailsFlow = MutableStateFlow(showToolDetails)
    val showToolDetailsFlow: StateFlow<Boolean> = _showToolDetailsFlow.asStateFlow()

    /** 对话界面：完整展示底部运行任务辅助栏（默认开启；关闭后单行折叠并保留终止按钮） */
    var showRunningTasksExpanded: Boolean
        get() = prefs.getBoolean(KEY_SHOW_RUNNING_TASKS_EXPANDED, true)
        set(value) {
            prefs.edit().putBoolean(KEY_SHOW_RUNNING_TASKS_EXPANDED, value).apply()
            _showRunningTasksExpandedFlow.value = value
            pushRoamingPref { it.updateUIPreferences(showRunningTasksExpanded = value) }
        }

    internal val _showRunningTasksExpandedFlow = MutableStateFlow(showRunningTasksExpanded)
    val showRunningTasksExpandedFlow: StateFlow<Boolean> = _showRunningTasksExpandedFlow.asStateFlow()

    /** 对话界面：顶栏常驻上下文胶囊（默认开启；关闭后仅在 ≥ 70% 或预警时显示） */
    var showAlwaysContextMeter: Boolean
        get() = prefs.getBoolean(KEY_SHOW_ALWAYS_CONTEXT_METER, true)
        set(value) {
            prefs.edit().putBoolean(KEY_SHOW_ALWAYS_CONTEXT_METER, value).apply()
            _showAlwaysContextMeterFlow.value = value
            pushRoamingPref { it.updateUIPreferences(showAlwaysContextMeter = value) }
        }

    internal val _showAlwaysContextMeterFlow = MutableStateFlow(showAlwaysContextMeter)
    val showAlwaysContextMeterFlow: StateFlow<Boolean> = _showAlwaysContextMeterFlow.asStateFlow()


    suspend fun syncUIPreferencesFromGateway() = syncUIPreferencesFromGatewayImpl()


    internal fun applyRemoteUIPreferences(remote: com.antigravity.mobile.data.model.RoamingUIPreferences) = applyRemoteUIPreferencesImpl(remote)




    /** 「常用模型 1」（全模型全思考强度可选；进入新会话首选模型）。 */
    var favoriteModel1: String
        get() = prefs.getString(KEY_FAVORITE_MODEL_1, null)?.takeIf { it.isNotBlank() } ?: legacyFavorite1Seed()
        set(value) {
            val trimmed = value.trim()
            prefs.edit().putString(KEY_FAVORITE_MODEL_1, trimmed).apply()
            _favoriteModel1Flow.value = trimmed.ifBlank { ModelDefaults.FALLBACK_GEMINI }
        }

    internal val _favoriteModel1Flow = MutableStateFlow(favoriteModel1)
    val favoriteModel1Flow: StateFlow<String> = _favoriteModel1Flow.asStateFlow()

    /** 「常用模型 2」（全模型全思考强度可选；单击胶囊与常用模型 1 快速切换）。 */
    var favoriteModel2: String
        get() = prefs.getString(KEY_FAVORITE_MODEL_2, null)?.takeIf { it.isNotBlank() } ?: legacyFavorite2Seed()
        set(value) {
            val trimmed = value.trim()
            prefs.edit().putString(KEY_FAVORITE_MODEL_2, trimmed).apply()
            _favoriteModel2Flow.value = trimmed.ifBlank { ModelDefaults.FALLBACK_CLAUDE }
        }

    internal val _favoriteModel2Flow = MutableStateFlow(favoriteModel2)
    val favoriteModel2Flow: StateFlow<String> = _favoriteModel2Flow.asStateFlow()

    val defaultNewSessionModel: String
        get() = favoriteModel1

    val cachedModelCatalog: ModelsResponse?
        get() {
            val raw = readMigratedJsonCache(KEY_CACHED_MODEL_CATALOG, JSON_CACHE_MODEL_CATALOG) ?: return null
            return runCatching { draftJson.decodeFromString<ModelsResponse>(raw) }.getOrNull()
        }

    internal val _modelCatalogFlow = MutableStateFlow(cachedModelCatalog)
    val modelCatalogFlow: StateFlow<ModelsResponse?> = _modelCatalogFlow.asStateFlow()

    fun updateModelCatalog(catalog: ModelsResponse, allowAdoptRemote: Boolean = true) = updateModelCatalogImpl(catalog, allowAdoptRemote)


    /** 升级过渡：网关尚无任何已保存常用模型，但本机已有用户自定义的首选/次选模型时返回 true，供一次性静默迁移（ifUnset）。 */
    fun shouldSeedModelPreferencesToGateway(catalog: ModelsResponse): Boolean = shouldSeedModelPreferencesToGatewayImpl(catalog)


    fun updateDesktopActiveModel(model: String?, name: String? = null) = updateDesktopActiveModelImpl(model, name)


    fun updateOrchestratorExecutorModel(modelId: String) = updateOrchestratorExecutorModelImpl(modelId)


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

    internal val _enablePushNotificationsFlow = MutableStateFlow(enablePushNotifications)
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

    internal val _enableLiveActivitiesFlow = MutableStateFlow(enableLiveActivities)
    val enableLiveActivitiesFlow: StateFlow<Boolean> = _enableLiveActivitiesFlow.asStateFlow()

    // MARK: - Notification Sounds (通知提示音，与 iOS AppSettings 保持一致)


    /** 任务完成提示音（默认 "glass"） */
    var notificationCompleteSound: String
        get() = normalizeSoundPref(prefs.getString(KEY_NOTIFICATION_COMPLETE_SOUND, DEFAULT_COMPLETE_SOUND), DEFAULT_COMPLETE_SOUND)
        set(value) {
            val normalized = normalizeSoundPref(value, DEFAULT_COMPLETE_SOUND)
            prefs.edit().putString(KEY_NOTIFICATION_COMPLETE_SOUND, normalized).apply()
            _notificationCompleteSoundFlow.value = normalized
        }

    internal val _notificationCompleteSoundFlow = MutableStateFlow(notificationCompleteSound)
    val notificationCompleteSoundFlow: StateFlow<String> = _notificationCompleteSoundFlow.asStateFlow()

    /** 需要确认提示音（默认 "alarm"） */
    var notificationActionSound: String
        get() = normalizeSoundPref(prefs.getString(KEY_NOTIFICATION_ACTION_SOUND, DEFAULT_ACTION_SOUND), DEFAULT_ACTION_SOUND)
        set(value) {
            val normalized = normalizeSoundPref(value, DEFAULT_ACTION_SOUND)
            prefs.edit().putString(KEY_NOTIFICATION_ACTION_SOUND, normalized).apply()
            _notificationActionSoundFlow.value = normalized
        }

    internal val _notificationActionSoundFlow = MutableStateFlow(notificationActionSound)
    val notificationActionSoundFlow: StateFlow<String> = _notificationActionSoundFlow.asStateFlow()

    /** 失败与异常提示音（默认 "suspense"） */
    var notificationErrorSound: String
        get() = normalizeSoundPref(prefs.getString(KEY_NOTIFICATION_ERROR_SOUND, DEFAULT_ERROR_SOUND), DEFAULT_ERROR_SOUND)
        set(value) {
            val normalized = normalizeSoundPref(value, DEFAULT_ERROR_SOUND)
            prefs.edit().putString(KEY_NOTIFICATION_ERROR_SOUND, normalized).apply()
            _notificationErrorSoundFlow.value = normalized
        }

    internal val _notificationErrorSoundFlow = MutableStateFlow(notificationErrorSound)
    val notificationErrorSoundFlow: StateFlow<String> = _notificationErrorSoundFlow.asStateFlow()

    internal val _notificationCompleteSystemSoundUriFlow = MutableStateFlow(
        prefs.getString(KEY_NOTIFICATION_COMPLETE_SYSTEM_SOUND_URI, null)?.trim()?.takeIf { it.isNotEmpty() }
    )
    val notificationCompleteSystemSoundUriFlow: StateFlow<String?> = _notificationCompleteSystemSoundUriFlow.asStateFlow()

    internal val _notificationActionSystemSoundUriFlow = MutableStateFlow(
        prefs.getString(KEY_NOTIFICATION_ACTION_SYSTEM_SOUND_URI, null)?.trim()?.takeIf { it.isNotEmpty() }
    )
    val notificationActionSystemSoundUriFlow: StateFlow<String?> = _notificationActionSystemSoundUriFlow.asStateFlow()

    internal val _notificationErrorSystemSoundUriFlow = MutableStateFlow(
        prefs.getString(KEY_NOTIFICATION_ERROR_SYSTEM_SOUND_URI, null)?.trim()?.takeIf { it.isNotEmpty() }
    )
    val notificationErrorSystemSoundUriFlow: StateFlow<String?> = _notificationErrorSystemSoundUriFlow.asStateFlow()

    internal val _notificationCompleteSystemSoundTitleFlow = MutableStateFlow(
        prefs.getString(KEY_NOTIFICATION_COMPLETE_SYSTEM_SOUND_TITLE, null)?.trim()?.takeIf { it.isNotEmpty() }
    )
    val notificationCompleteSystemSoundTitleFlow: StateFlow<String?> = _notificationCompleteSystemSoundTitleFlow.asStateFlow()

    internal val _notificationActionSystemSoundTitleFlow = MutableStateFlow(
        prefs.getString(KEY_NOTIFICATION_ACTION_SYSTEM_SOUND_TITLE, null)?.trim()?.takeIf { it.isNotEmpty() }
    )
    val notificationActionSystemSoundTitleFlow: StateFlow<String?> = _notificationActionSystemSoundTitleFlow.asStateFlow()

    internal val _notificationErrorSystemSoundTitleFlow = MutableStateFlow(
        prefs.getString(KEY_NOTIFICATION_ERROR_SYSTEM_SOUND_TITLE, null)?.trim()?.takeIf { it.isNotEmpty() }
    )
    val notificationErrorSystemSoundTitleFlow: StateFlow<String?> = _notificationErrorSystemSoundTitleFlow.asStateFlow()

    fun systemSoundUriFor(category: AlertSoundCategory): String? {
        val key = when (category) {
            AlertSoundCategory.COMPLETE -> KEY_NOTIFICATION_COMPLETE_SYSTEM_SOUND_URI
            AlertSoundCategory.ACTION -> KEY_NOTIFICATION_ACTION_SYSTEM_SOUND_URI
            AlertSoundCategory.ERROR -> KEY_NOTIFICATION_ERROR_SYSTEM_SOUND_URI
        }
        return prefs.getString(key, null)?.trim()?.takeIf { it.isNotEmpty() }
    }

    fun systemSoundTitleFor(category: AlertSoundCategory): String? {
        val key = when (category) {
            AlertSoundCategory.COMPLETE -> KEY_NOTIFICATION_COMPLETE_SYSTEM_SOUND_TITLE
            AlertSoundCategory.ACTION -> KEY_NOTIFICATION_ACTION_SYSTEM_SOUND_TITLE
            AlertSoundCategory.ERROR -> KEY_NOTIFICATION_ERROR_SYSTEM_SOUND_TITLE
        }
        return prefs.getString(key, null)?.trim()?.takeIf { it.isNotEmpty() }
    }

    fun systemSoundGenFor(category: AlertSoundCategory): Int {
        val key = when (category) {
            AlertSoundCategory.COMPLETE -> KEY_NOTIFICATION_COMPLETE_SYSTEM_SOUND_GEN
            AlertSoundCategory.ACTION -> KEY_NOTIFICATION_ACTION_SYSTEM_SOUND_GEN
            AlertSoundCategory.ERROR -> KEY_NOTIFICATION_ERROR_SYSTEM_SOUND_GEN
        }
        return prefs.getInt(key, 0).coerceAtLeast(0)
    }

    /**
     * Persists a system ringtone URI selected via `RingtoneManager.ACTION_RINGTONE_PICKER` for the
     * given alert category, monotonically incrementing the category's channel generation counter so
     * Android O+ always creates a fresh NotificationChannel with the newly picked sound.
     */
    fun setSystemPickedNotificationSound(
        category: AlertSoundCategory,
        uri: String,
        title: String?
    ) = setSystemPickedNotificationSoundImpl(category, uri, title)

    /** 恢复默认提示音（完成=glass，需确认=alarm，失败与异常=suspense） */
    fun resetNotificationSoundsToDefault() = resetNotificationSoundsToDefaultImpl()


    internal val _liveActivitySummaryVisibilityFlow = MutableStateFlow(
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

    internal val _liveActivityShowStopButtonFlow = MutableStateFlow(liveActivityShowStopButton)
    val liveActivityShowStopButtonFlow: StateFlow<Boolean> = _liveActivityShowStopButtonFlow.asStateFlow()

    /** 实时活动通知与胶囊是否显示审批按钮（默认开启；关闭后不显示也无法快捷操作） */
    var liveActivityShowApprovalButtons: Boolean
        get() = prefs.getBoolean(KEY_LIVE_ACTIVITY_SHOW_APPROVAL_BUTTONS, true)
        set(value) {
            prefs.edit().putBoolean(KEY_LIVE_ACTIVITY_SHOW_APPROVAL_BUTTONS, value).apply()
            _liveActivityShowApprovalButtonsFlow.value = value
        }

    internal val _liveActivityShowApprovalButtonsFlow = MutableStateFlow(liveActivityShowApprovalButtons)
    val liveActivityShowApprovalButtonsFlow: StateFlow<Boolean> = _liveActivityShowApprovalButtonsFlow.asStateFlow()

    var enableVoiceMode: Boolean
        get() = prefs.getBoolean(KEY_ENABLE_VOICE_MODE, false)
        set(value) {
            prefs.edit().putBoolean(KEY_ENABLE_VOICE_MODE, value).apply()
            _enableVoiceModeFlow.value = value
        }

    var enableWeChatHoldToTalk: Boolean
        get() = prefs.getBoolean(KEY_ENABLE_WECHAT_HOLD_TO_TALK, true)
        set(value) {
            prefs.edit().putBoolean(KEY_ENABLE_WECHAT_HOLD_TO_TALK, value).apply()
            _enableWeChatHoldToTalkFlow.value = value
        }

    var dictationHoldToTalkAutoSend: Boolean
        get() = prefs.getBoolean(KEY_DICTATION_HOLD_TO_TALK_AUTO_SEND, false)
        set(value) {
            prefs.edit().putBoolean(KEY_DICTATION_HOLD_TO_TALK_AUTO_SEND, value).apply()
            _dictationHoldToTalkAutoSendFlow.value = value
        }

    var wechatVoiceBarActive: Boolean
        get() = prefs.getBoolean(KEY_WECHAT_VOICE_BAR_ACTIVE, false)
        set(value) {
            prefs.edit().putBoolean(KEY_WECHAT_VOICE_BAR_ACTIVE, value).apply()
            _wechatVoiceBarActiveFlow.value = value
        }

    var voiceName: String
        get() = prefs.getString(KEY_VOICE_NAME, DEFAULT_VOICE_NAME)?.trim().orEmpty().ifEmpty { DEFAULT_VOICE_NAME }
        set(value) {
            val clean = value.trim().ifEmpty { DEFAULT_VOICE_NAME }
            prefs.edit().putString(KEY_VOICE_NAME, clean).apply()
            _voiceNameFlow.value = clean
        }

    var voiceSpeakerAudioMode: String
        get() = normalizeVoiceSpeakerAudioMode(prefs.getString(KEY_VOICE_SPEAKER_AUDIO_MODE, VOICE_SPEAKER_MODE_CALL))
        set(value) {
            val clean = normalizeVoiceSpeakerAudioMode(value)
            prefs.edit().putString(KEY_VOICE_SPEAKER_AUDIO_MODE, clean).apply()
            _voiceSpeakerAudioModeFlow.value = clean
        }

    fun updateAvailableVoices(voices: List<String>) {
        val cleaned = voices.map { it.trim() }.filter { it.isNotEmpty() }.distinct()
        if (cleaned.isNotEmpty()) {
            _availableVoicesFlow.value = cleaned
        }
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
            val normalized = normalizeUrl(value)
            val editor = prefs.edit()
            if (normalized.isNullOrBlank()) {
                editor.remove(KEY_LAN_URL)
                if (!isApplyingGatewayProfile) {
                    editor.putBoolean(KEY_LAN_URL_PINNED, false)
                }
            } else {
                editor.putString(KEY_LAN_URL, normalized)
            }
            editor.apply()
            notifyActiveProfileMutatedIfNeeded()
        }

    var lanServerUrlPinned: Boolean
        get() = !lanServerUrl.isNullOrBlank() && prefs.getBoolean(KEY_LAN_URL_PINNED, false)
        set(value) {
            val effective = value && !lanServerUrl.isNullOrBlank()
            prefs.edit().putBoolean(KEY_LAN_URL_PINNED, effective).apply()
            notifyActiveProfileMutatedIfNeeded()
        }

    /**
     * Persists a user-entered LAN address from Settings, pinning it against automatic
     * `/api/v1/auth/endpoints` or `X-Antigravity-Lan-URL` overwrites when non-empty,
     * or clearing the pin when emptied.
     */
    fun setUserLanServerUrl(raw: String?) {
        val clean = raw?.trim()?.trimEnd('/')
        val normalized = if (clean.isNullOrBlank()) null else (normalizeUrl(clean) ?: clean)
        val editor = prefs.edit()
        if (normalized.isNullOrBlank()) {
            editor.remove(KEY_LAN_URL)
            editor.putBoolean(KEY_LAN_URL_PINNED, false)
        } else {
            editor.putString(KEY_LAN_URL, normalized)
            editor.putBoolean(KEY_LAN_URL_PINNED, true)
        }
        editor.apply()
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
        internal set(value) {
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
        internal set(value) {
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

    fun hasCloudflareAccessCredentials(): Boolean = hasCloudflareAccessCredentialsImpl()


    fun saveCloudflareAccessCredentials(clientId: String, clientSecret: String) = saveCloudflareAccessCredentialsImpl(clientId, clientSecret)


    fun clearCloudflareAccessCredentials() = clearCloudflareAccessCredentialsImpl()


    fun syncActiveCloudflareAccessRuntime() = syncActiveCloudflareAccessRuntimeImpl()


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




    var cachedProjectsJson: String?
        get() = readMigratedJsonCache(KEY_CACHED_PROJECTS, JSON_CACHE_PROJECTS)
        set(value) = writeMigratedJsonCache(KEY_CACHED_PROJECTS, JSON_CACHE_PROJECTS, value)

    /**
     * Zero-disk-I/O peek for cached conversations JSON: returns an already-warm in-memory entry
     * or legacy SharedPreferences value without touching `cacheDir` on the Main Thread.
     * Returns null when the JSON must be read from CacheManager on Dispatchers.IO.
     */
    fun peekCachedConversationsJson(namespace: String = currentNamespace()): String? = peekCachedConversationsJsonImpl(namespace)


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

    fun loadCachedMcpServers(): List<McpServerState> = loadCachedMcpServersImpl()


    fun saveCachedMcpServers(list: List<McpServerState>) = saveCachedMcpServersImpl(list)


    fun loadCachedSkills(): List<SkillInfo> = loadCachedSkillsImpl()


    fun saveCachedSkills(list: List<SkillInfo>) = saveCachedSkillsImpl(list)


    fun updateEndpoints(
        lan: String? = null,
        relay: String? = null,
        custom: String? = null,
        active: String? = null,
        primaryCloud: String? = null
    ) = updateEndpointsImpl(lan, relay, custom, active, primaryCloud)


    val candidateEndpoints: List<String>
        get() = listOfNotNull(
            lanServerUrl?.takeIf { it.isNotBlank() },
            customServerUrl?.takeIf { it.isNotBlank() },
            primaryCloudUrl?.takeIf { it.isNotBlank() },
            gatewayBaseUrl?.takeIf { it.isNotBlank() }
        ).distinct()

    fun getEffectiveGatewayUrl(isCellular: Boolean, connectionManager: ConnectionManager? = null): String? = getEffectiveGatewayUrlImpl(isCellular, connectionManager)


    fun isPaired(): Boolean = isPairedImpl()


    fun getLastViewTime(cascadeId: String): Long = getLastViewTimeImpl(cascadeId)


    fun setLastViewTime(cascadeId: String, time: Long = System.currentTimeMillis()) = setLastViewTimeImpl(cascadeId, time)


    fun clearLastViewTime(cascadeId: String) = clearLastViewTimeImpl(cascadeId)


    // MARK: - Draft Persistence
    fun getDraftText(cascadeId: String): String = getDraftTextImpl(cascadeId)


    fun setDraftText(cascadeId: String, text: String) = setDraftTextImpl(cascadeId, text)



    fun flushPendingDraftWrites() = flushPendingDraftWritesImpl()


    fun clearDraftText(cascadeId: String) = clearDraftTextImpl(cascadeId)


    fun hasDraft(cascadeId: String): Boolean = hasDraftImpl(cascadeId)













    /** App-private directory holding local copies of files attached to a draft. */
    fun draftFilesDir(cascadeId: String): java.io.File = draftFilesDirImpl(cascadeId)


    fun saveDraftFiles(cascadeId: String, files: List<com.antigravity.mobile.data.model.AttachmentFile>) = saveDraftFilesImpl(cascadeId, files)


    fun loadDraftFiles(cascadeId: String): List<com.antigravity.mobile.data.model.AttachmentFile> = loadDraftFilesImpl(cascadeId)


    fun hasDraftFiles(cascadeId: String): Boolean = hasDraftFilesImpl(cascadeId)


    /** Removes the persisted metadata and the local copies of a draft's files. */
    fun clearDraftFiles(cascadeId: String) = clearDraftFilesImpl(cascadeId)


    fun getMemoryDraftImages(cascadeId: String): List<ByteArray>? = getMemoryDraftImagesImpl(cascadeId)


    fun saveDraftImages(cascadeId: String, images: List<ByteArray>) = saveDraftImagesImpl(cascadeId, images)


    fun loadDraftImages(cascadeId: String): List<ByteArray> = loadDraftImagesImpl(cascadeId)


    fun clearDraftImages(cascadeId: String) = clearDraftImagesImpl(cascadeId)



    fun saveDraftImageMetas(
        cascadeId: String,
        metas: List<com.antigravity.mobile.data.model.PersistedDraftImageMeta>
    ) = saveDraftImageMetasImpl(cascadeId, metas)


    fun loadDraftImageMetas(cascadeId: String): List<com.antigravity.mobile.data.model.PersistedDraftImageMeta> = loadDraftImageMetasImpl(cascadeId)


    fun clearDraftImageMetas(cascadeId: String) = clearDraftImageMetasImpl(cascadeId)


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

    fun loadDraftScopeRevs(): Map<String, Long> = loadDraftScopeRevsImpl()


    fun saveDraftScopeRevs(revs: Map<String, Long>) = saveDraftScopeRevsImpl(revs)


    fun loadDraftRemovedAttachmentIds(): Map<String, List<String>> = loadDraftRemovedAttachmentIdsImpl()


    fun saveDraftRemovedAttachmentIds(map: Map<String, List<String>>) = saveDraftRemovedAttachmentIdsImpl(map)


    fun loadDraftRichTextByScope(): Map<String, com.antigravity.mobile.data.model.RoamingDraftRichText> = loadDraftRichTextByScopeImpl()


    fun saveDraftRichTextByScope(map: Map<String, com.antigravity.mobile.data.model.RoamingDraftRichText>) = saveDraftRichTextByScopeImpl(map)


    fun loadDraftKnownActiveScopes(): Set<String>? = loadDraftKnownActiveScopesImpl()


    fun saveDraftKnownActiveScopes(scopes: Set<String>) = saveDraftKnownActiveScopesImpl(scopes)


    fun hasDraftImages(cascadeId: String): Boolean = hasDraftImagesImpl(cascadeId)


    fun getLocalDraftSessions(): List<LocalDraftSession> = getLocalDraftSessionsImpl()


    fun saveLocalDraftSessions(sessions: List<LocalDraftSession>) = saveLocalDraftSessionsImpl(sessions)


    fun createLocalDraftSession(
        project: ProjectItem,
        draftText: String = "",
        draftSlashCommands: List<com.antigravity.mobile.data.model.SlashCommandOption> = emptyList()
    ): LocalDraftSession = createLocalDraftSessionImpl(project, draftText, draftSlashCommands)


    fun getLocalDraftSession(id: String): LocalDraftSession? = getLocalDraftSessionImpl(id)


    fun saveLocalDraftSession(session: LocalDraftSession) = saveLocalDraftSessionImpl(session)


    fun deleteLocalDraftSession(id: String) = deleteLocalDraftSessionImpl(id)


    fun loadLocalDraftConversations(): List<ConversationItem> = loadLocalDraftConversationsImpl()


    // MARK: - Deletion Tombstone Persistence (TTL 10 min, aligned with iOS CacheManager)


    fun recordDeletedConversation(cascadeId: String) = recordDeletedConversationImpl(cascadeId)


    fun getWorkspaceNote(key: String): String? = getWorkspaceNoteImpl(key)


    fun setWorkspaceNote(key: String, note: String?) = setWorkspaceNoteImpl(key, note)


    fun getPinnedConversationIds(): Set<String> = getPinnedConversationIdsImpl()


    fun isPinned(cascadeId: String): Boolean = isPinnedImpl(cascadeId)


    fun setPinned(cascadeId: String, pinned: Boolean) = setPinnedImpl(cascadeId, pinned)


    fun togglePin(cascadeId: String): Boolean = togglePinImpl(cascadeId)


    fun isDeletedConversation(cascadeId: String): Boolean = isDeletedConversationImpl(cascadeId)


    fun purgeExpiredTombstones() = purgeExpiredTombstonesImpl()


    fun clear() {
        clearImpl()
        com.antigravity.mobile.widget.WidgetUpdater.onGatewayOrPairingChanged(appContext, fetchImmediately = false)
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

        data class FontScaleStep(
            val key: String,
            val percent: Int,
            val bodyScale: Float,
            val codeScale: Float
        )

        val FONT_SIZE_SCALE_STEPS: List<FontScaleStep> = listOf(
            FontScaleStep("compact", 90, 0.90f, 0.88f),
            FontScaleStep("scale95", 95, 0.95f, 0.94f),
            FontScaleStep("standard", 100, 1.00f, 1.00f),
            FontScaleStep("scale105", 105, 1.05f, 1.04f),
            FontScaleStep("scale110", 110, 1.10f, 1.08f),
            FontScaleStep("comfortable", 115, 1.15f, 1.12f),
            FontScaleStep("scale120", 120, 1.20f, 1.16f),
            FontScaleStep("scale125", 125, 1.25f, 1.20f),
            FontScaleStep("large", 130, 1.30f, 1.24f),
            FontScaleStep("scale150", 150, 1.50f, 1.40f),
            FontScaleStep("scale175", 175, 1.75f, 1.60f)
        )

        const val FONT_SIZE_BASELINE_INDEX: Int = 2

        fun normalizeFontSizeScale(scale: String?): String {
            val trimmed = scale?.trim().orEmpty()
            if (trimmed.isEmpty() || trimmed == "default") return "standard"
            return if (FONT_SIZE_SCALE_STEPS.any { it.key == trimmed }) trimmed else "standard"
        }

        fun fontScaleStep(scale: String): FontScaleStep {
            val normalized = normalizeFontSizeScale(scale)
            return FONT_SIZE_SCALE_STEPS.firstOrNull { it.key == normalized }
                ?: FONT_SIZE_SCALE_STEPS[FONT_SIZE_BASELINE_INDEX]
        }

        fun fontScaleIndex(scale: String): Int {
            val normalized = normalizeFontSizeScale(scale)
            val idx = FONT_SIZE_SCALE_STEPS.indexOfFirst { it.key == normalized }
            return if (idx >= 0) idx else FONT_SIZE_BASELINE_INDEX
        }

        fun fontScaleKeyForIndex(index: Int): String {
            return FONT_SIZE_SCALE_STEPS[index.coerceIn(0, FONT_SIZE_SCALE_STEPS.lastIndex)].key
        }

        fun bodyScaleFactor(scale: String): Float = fontScaleStep(scale).bodyScale

        fun codeScaleFactor(scale: String): Float = fontScaleStep(scale).codeScale

        @Volatile
        internal var sharedInstance: PreferencesManager? = null

        fun shared(context: Context): PreferencesManager {
            sharedInstance?.let { return it }
            val appCtx = context.applicationContext ?: context
            return synchronized(this) {
                sharedInstance ?: PreferencesManager(appCtx).also { sharedInstance = it }
            }
        }

        internal class CachedSecret(val value: String?)

        internal const val SECURE_PREFS_NAME = "agy_secure_prefs"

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

        internal fun createEncryptedPrefs(appContext: Context): SharedPreferences {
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

        internal val securePrefsInitLock = Any()

        internal fun openSecurePrefs(appContext: Context): SharedPreferences? {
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
        internal var memDeletedConversations: Map<String, Long>? = null
        @Volatile
        internal var memMcpServers: List<McpServerState>? = null
        @Volatile
        internal var memSkills: List<SkillInfo>? = null

        internal const val DRAFT_TEXT_FLUSH_DEBOUNCE_MS = 450L
        internal const val JSON_CACHE_NULL_SENTINEL = "\u0000__NULL__"
        internal const val JSON_CACHE_CONVERSATIONS = "conversations"
        internal const val JSON_CACHE_PROJECTS = "projects"
        internal const val JSON_CACHE_MCP_SERVERS = "mcp_servers"
        internal const val JSON_CACHE_SKILLS = "skills"
        internal const val JSON_CACHE_MODEL_CATALOG = "model_catalog"
        internal val ALL_MIGRATED_JSON_CACHES = listOf(
            JSON_CACHE_CONVERSATIONS,
            JSON_CACHE_PROJECTS,
            JSON_CACHE_MCP_SERVERS,
            JSON_CACHE_SKILLS,
            JSON_CACHE_MODEL_CATALOG
        )

        internal const val KEY_GATEWAY_PLATFORM = "gateway_platform"
        internal const val KEY_GATEWAY_URL = "gateway_base_url"
        internal const val KEY_PRIMARY_CLOUD_URL = "primary_cloud_url"
        internal const val KEY_DEVICE_TOKEN = "device_token"
        internal const val KEY_DEVICE_ID = "device_id"
        internal const val KEY_E2EE_KEY_B64 = "e2ee_key_b64"
        internal const val KEY_CF_ACCESS_CLIENT_ID = "cf_access_client_id"
        internal const val KEY_CF_ACCESS_CLIENT_SECRET = "cf_access_client_secret"
        internal const val KEY_THEME_MODE = "theme_mode"
        internal const val KEY_APP_LANGUAGE = "app_language"
        internal const val KEY_SHARE_CARD_SKIN_ID = "share_card_skin_id"
        internal const val KEY_DISPLAY_CURRENCY = "display_currency"
        internal const val KEY_TOKEN_HISTORY_CHART_TYPE = "token_history_chart_type"
        internal const val KEY_FONT_SIZE_SCALE = "font_size_scale"
        internal const val KEY_KNOWLEDGE_MODE = "knowledge_mode_enabled"
        internal const val KEY_COMPACT_COLLAPSE_TOOLS = "compact_collapse_tools"
        internal const val KEY_COMPACT_COLLAPSE_TASKS = "compact_collapse_tasks"
        internal const val KEY_COMPACT_HIDE_HEALTHY_CONTEXT = "compact_hide_healthy_context"
        internal const val KEY_SHOW_TOOL_DETAILS = "show_tool_details"
        internal const val KEY_SHOW_RUNNING_TASKS_EXPANDED = "show_running_tasks_expanded"
        internal const val KEY_SHOW_ALWAYS_CONTEXT_METER = "show_always_context_meter"
        internal const val KEY_DISPLAY_OPTIONS_MIGRATED_V1 = "display_options_migrated_v1"
        internal const val KEY_TASK_ASSIST_COLLAPSE_MIGRATED_V1 = "task_assist_collapse_migrated_v1"
        internal const val KEY_NEW_CHAT_LAUNCHPAD_ENABLED = "new_chat_launchpad_enabled"
        internal const val KEY_SHOW_INPUT_BAR_PERMISSION_CHIP = "show_input_bar_permission_chip"
        internal const val KEY_CONFIRM_BEFORE_STOP = "confirm_before_stop"
        internal const val KEY_GROUP_BY_WORKSPACE = "group_by_workspace"
        const val KEY_GROUP_CONVERSATIONS_BY_WORKSPACE = "group_conversations_by_workspace"
        const val KEY_CONVERSATION_GROUP_BY = "conversation_group_by"
        const val KEY_LAST_ACTIVE_CONVERSATION_GROUP_BY = "last_active_conversation_group_by"
        const val KEY_SORT_PROJECT_FOLDERS_BY_RECENT_ACTIVITY = "sort_project_folders_by_recent_activity"
        const val KEY_SHOW_HOME_STATUS_FILTER_BAR = "show_home_status_filter_bar"
        const val KEY_SHOW_CONVERSATION_BRANCH_BADGE = "show_conversation_branch_badge"
        const val KEY_CARD_ICON_WORKSPACE_FILTER_ENABLED = "card_icon_workspace_filter_enabled"
        const val KEY_SHOW_ACTIVE_HOST_AS_HOME_TITLE = "show_active_host_as_home_title"
        const val KEY_TASK_ASSIST_MODE = "task_assist_mode"
        const val KEY_USE_FLOATING_OVERVIEW_HUB = "use_floating_overview_hub"
        const val KEY_USE_GLASS_ATTACHMENT_POPOVER = "use_glass_attachment_popover"
        const val KEY_USE_FLOATING_COMPOSER = "use_floating_composer"
        const val KEY_MANAGED_QUEUE_MERGE_ENABLED = "managed_queue_merge_enabled"
        const val KEY_MESSAGE_DELIVERY_STRATEGY = "message_delivery_strategy"
        internal const val KEY_FAVORITE_MODEL_1 = "favorite_model_1"
        internal const val KEY_FAVORITE_MODEL_2 = "favorite_model_2"
        internal const val KEY_DEFAULT_GEMINI_MODEL = "default_gemini_model"
        internal const val KEY_DEFAULT_CLAUDE_MODEL = "default_claude_model"
        internal const val KEY_DEFAULT_ORCHESTRATOR_MODEL = "default_orchestrator_model"
        internal const val KEY_DEFAULT_NEW_SESSION_PROVIDER = "default_new_session_provider"
        const val KEY_LIVE_NOTIFICATIONS = "live_notifications"
        const val KEY_PUSH_NOTIFICATIONS = "push_notifications"
        const val KEY_LIVE_ACTIVITIES = "live_activities"
        const val KEY_NOTIFICATION_COMPLETE_SOUND = "notification_complete_sound"
        const val KEY_NOTIFICATION_ACTION_SOUND = "notification_action_sound"
        const val KEY_NOTIFICATION_ERROR_SOUND = "notification_error_sound"
        const val KEY_NOTIFICATION_COMPLETE_SYSTEM_SOUND_URI = "notification_complete_system_sound_uri"
        const val KEY_NOTIFICATION_ACTION_SYSTEM_SOUND_URI = "notification_action_system_sound_uri"
        const val KEY_NOTIFICATION_ERROR_SYSTEM_SOUND_URI = "notification_error_system_sound_uri"
        const val KEY_NOTIFICATION_COMPLETE_SYSTEM_SOUND_TITLE = "notification_complete_system_sound_title"
        const val KEY_NOTIFICATION_ACTION_SYSTEM_SOUND_TITLE = "notification_action_system_sound_title"
        const val KEY_NOTIFICATION_ERROR_SYSTEM_SOUND_TITLE = "notification_error_system_sound_title"
        const val KEY_NOTIFICATION_COMPLETE_SYSTEM_SOUND_GEN = "notification_complete_system_sound_gen"
        const val KEY_NOTIFICATION_ACTION_SYSTEM_SOUND_GEN = "notification_action_system_sound_gen"
        const val KEY_NOTIFICATION_ERROR_SYSTEM_SOUND_GEN = "notification_error_system_sound_gen"
        const val DEFAULT_COMPLETE_SOUND = "glass"
        const val DEFAULT_ACTION_SOUND = "alarm"
        const val DEFAULT_ERROR_SOUND = "suspense"
        internal const val KEY_LIVE_ACTIVITY_SUMMARY_VISIBILITY = "live_activity_summary_visibility"
        const val KEY_LIVE_ACTIVITY_SHOW_STOP_BUTTON = "live_activity_show_stop_button"
        const val KEY_LIVE_ACTIVITY_SHOW_APPROVAL_BUTTONS = "live_activity_show_approval_buttons"
        const val SUMMARY_VISIBILITY_ALWAYS = "always"
        const val SUMMARY_VISIBILITY_LOCK_SCREEN_HIDDEN = "lockScreenHidden"
        const val SUMMARY_VISIBILITY_NEVER = "never"
        internal const val KEY_ENABLE_VOICE_MODE = "enable_voice_mode"
        internal const val KEY_SUGGESTED_REPLY_TAP_TO_SEND = "suggested_reply_tap_to_send"
        internal const val KEY_SHOW_FLOATING_QUICK_NEW_CHAT_BUTTON = "show_floating_quick_new_chat_button"
        internal const val KEY_FLOATING_QUICK_NEW_CHAT_VERTICAL_RATIO = "floating_quick_new_chat_vertical_ratio"
        internal const val KEY_FLOATING_QUICK_NEW_CHAT_ON_LEADING_EDGE = "floating_quick_new_chat_on_leading_edge"
        internal const val KEY_QUICK_NEW_CHAT_TARGET_MODE = "quick_new_chat_target_mode"
        internal const val KEY_QUICK_NEW_CHAT_WORKSPACE_URI = "quick_new_chat_workspace_uri"
        internal const val KEY_QUICK_NEW_CHAT_WORKSPACE_NAME = "quick_new_chat_workspace_name"
        internal const val KEY_LAST_USED_QUICK_NEW_WORKSPACE_URI = "last_used_quick_new_workspace_uri"
        internal const val KEY_LAST_USED_QUICK_NEW_WORKSPACE_NAME = "last_used_quick_new_workspace_name"
        internal const val KEY_ENABLE_WECHAT_HOLD_TO_TALK = "enable_wechat_hold_to_talk"
        internal const val KEY_DICTATION_HOLD_TO_TALK_AUTO_SEND = "dictation_hold_to_talk_auto_send"
        internal const val KEY_WECHAT_VOICE_BAR_ACTIVE = "wechat_voice_bar_active"
        internal const val KEY_VOICE_NAME = "antigravity_voice_name"
        const val DEFAULT_VOICE_NAME = "Fola"
        internal const val KEY_VOICE_SPEAKER_AUDIO_MODE = "voice_speaker_audio_mode"
        const val VOICE_SPEAKER_MODE_CALL = "call"
        const val VOICE_SPEAKER_MODE_MEDIA = "media"
        fun normalizeVoiceSpeakerAudioMode(raw: String?): String =
            if (raw.equals(VOICE_SPEAKER_MODE_MEDIA, ignoreCase = true)) VOICE_SPEAKER_MODE_MEDIA else VOICE_SPEAKER_MODE_CALL
        val DEFAULT_AVAILABLE_VOICES = listOf("Arlo", "Cleo", "Finn", "Fola", "Gero", "Lora", "Neno", "Olin", "Tari")
        internal const val KEY_VOICE_TROUBLESHOOT_BUBBLE_SHOWN = "voice_troubleshoot_bubble_shown"
        internal const val KEY_WEEKLY_PACE_CURSOR = "weekly_pace_cursor"
        internal const val KEY_MODEL_PICKER_QUOTA_ENABLED = "model_picker_quota_enabled"
        internal const val KEY_MODEL_PICKER_QUOTA_WEEKLY = "model_picker_quota_weekly"
        const val SORT_ORDER_RECENT = "recent"
        const val SORT_ORDER_LAST_PROMPT = "last_prompt"
        const val SORT_ORDER_CREATED = "created"

        internal const val KEY_SELECTED_QUOTA_BUCKET = "selected_quota_bucket"
        internal const val KEY_COCKPIT_EMAIL_MASKED = "cockpit_email_masked"
        internal const val KEY_CONVERSATION_SORT_ORDER = "conversation_sort_order"
        internal const val KEY_FCM_PUSH_TOKEN = "fcm_push_token"
        internal const val KEY_LAN_URL = "lan_server_url"
        internal const val KEY_LAN_URL_PINNED = "lan_server_url_pinned"
        internal const val KEY_RELAY_URL = "relay_server_url"
        internal const val KEY_CUSTOM_URL = "custom_server_url"
        internal const val KEY_LAST_VIEW_PREFIX = "ag_last_view_"
        internal const val KEY_DRAFT_TEXT_PREFIX = "ag_draft_text_"
        internal const val KEY_DRAFT_IMAGE_METAS_PREFIX = "draft_image_metas_"
        internal const val KEY_DRAFT_SYNC_DEVICE_ID = "draft_sync_device_id"
        internal const val KEY_DRAFT_SYNC_GLOBAL_REV = "draft_sync_global_rev"
        internal const val KEY_DRAFT_SCOPE_REVS = "draft_sync_scope_revs_json"
        internal const val KEY_DRAFT_REMOVED_ATTACHMENT_IDS = "draft_sync_removed_attachments_json"
        internal const val KEY_DRAFT_RICH_TEXT_BY_SCOPE = "draft_sync_rich_text_json"
        internal const val KEY_DRAFT_KNOWN_ACTIVE_SCOPES = "draft_sync_known_active_scopes_json"
        internal const val KEY_CACHED_PROJECTS = "cached_projects_json"
        internal const val KEY_CACHED_CONVERSATIONS = "cached_conversations_json"
        internal const val KEY_DRAFT_SESSIONS = "cached_draft_sessions_json"
        internal const val KEY_CACHED_MCP_SERVERS = "cached_mcp_servers_json"
        internal const val KEY_CACHED_SKILLS = "cached_skills_json"
        internal const val KEY_CACHED_MODEL_CATALOG = "cached_model_catalog_json"
        internal const val KEY_DELETED_CONVERSATIONS = "ag_deleted_conversations"
        internal const val KEY_PINNED_CONVERSATIONS = "ag_pinned_conversations"
        internal const val KEY_WS_NOTE_PREFIX = "p3_ws_note_"
        internal const val KEY_GATEWAY_PROFILES_V1 = "antigravity_gateway_profiles_v1"
        internal const val KEY_ACTIVE_GATEWAY_PROFILE_ID_V1 = "antigravity_active_gateway_profile_id_v1"
        internal const val KEY_IS_DEMO_MODE = "is_demo_mode"
        internal const val KEY_CACHE_RETENTION_DAYS = "cache_retention_days_v1"
        internal const val KEY_MEDIA_CACHE_MAX_MB = "media_cache_max_mb_v1"
        internal const val KEY_MAX_UPLOAD_MB = "max_upload_mb_v1"
        internal const val KEY_TABLET_SPLIT_LAYOUT_ENABLED = "tablet_split_layout_enabled"
        internal const val KEY_TABLET_DESKTOP_WORKBENCH_ENABLED = "tablet_desktop_workbench_enabled"
        internal const val KEY_USER_BUBBLE_STYLE = "user_bubble_style"
        internal const val MAX_MEM_DRAFT_IMAGES_KB = 16 * 1024
        internal val SAFE_DRAFT_DIR_KEY_REGEX = Regex("^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$")
        internal val DRAFT_IMG_INDEX_REGEX = Regex("^draft_(\\d+)\\.png$")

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
