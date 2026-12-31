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
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_NOTIFICATION_COMPLETE_SYSTEM_SOUND_URI
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_NOTIFICATION_ACTION_SYSTEM_SOUND_URI
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_NOTIFICATION_ERROR_SYSTEM_SOUND_URI
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_NOTIFICATION_COMPLETE_SYSTEM_SOUND_TITLE
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_NOTIFICATION_ACTION_SYSTEM_SOUND_TITLE
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_NOTIFICATION_ERROR_SYSTEM_SOUND_TITLE
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_NOTIFICATION_COMPLETE_SYSTEM_SOUND_GEN
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_NOTIFICATION_ACTION_SYSTEM_SOUND_GEN
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_NOTIFICATION_ERROR_SYSTEM_SOUND_GEN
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
import com.antigravity.mobile.data.service.PreferencesManager.Companion.KEY_LAN_URL_PINNED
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

internal fun PreferencesManager.switchStorageNamespaceImpl(namespace: String, preserveCredentialCache: Boolean = false) {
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
    _quickNewChatTargetVersionFlow.value = _quickNewChatTargetVersionFlow.value + 1
}

internal fun PreferencesManager.enqueueSecurePrefsEdit(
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

internal fun PreferencesManager.readLegacyDeviceTokenImpl(): String? = deviceToken

internal fun PreferencesManager.readLegacyDeviceIdImpl(): String? = deviceId

internal fun PreferencesManager.readLegacyE2eeKeyB64Impl(): String? = e2eeKeyB64

internal fun PreferencesManager.clearLegacyCredentialsImpl() {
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

internal fun PreferencesManager.readProfileSecret(profileId: String, key: String): String? {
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

internal fun PreferencesManager.readProfileDeviceTokenImpl(profileId: String): String? =
    readProfileSecret(profileId, KEY_DEVICE_TOKEN)

internal fun PreferencesManager.readProfileDeviceIdImpl(profileId: String): String? =
    readProfileSecret(profileId, KEY_DEVICE_ID)

internal fun PreferencesManager.readProfileE2eeKeyB64Impl(profileId: String): String? =
    readProfileSecret(profileId, KEY_E2EE_KEY_B64)

internal fun PreferencesManager.readProfileCfAccessClientIdImpl(profileId: String): String? =
    readProfileSecret(profileId, KEY_CF_ACCESS_CLIENT_ID)

internal fun PreferencesManager.readProfileCfAccessClientSecretImpl(profileId: String): String? =
    readProfileSecret(profileId, KEY_CF_ACCESS_CLIENT_SECRET)

internal fun PreferencesManager.writeProfileCfAccessCredentialsImpl(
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

internal fun PreferencesManager.writeProfileCredentialsImpl(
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

internal fun PreferencesManager.clearProfileCredentialsImpl(profileId: String) {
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

internal fun PreferencesManager.loadGatewayProfilesJsonImpl(): String? = prefs.getString(KEY_GATEWAY_PROFILES_V1, null)

internal fun PreferencesManager.saveGatewayProfilesJsonImpl(jsonStr: String) {
    prefs.edit().putString(KEY_GATEWAY_PROFILES_V1, jsonStr).apply()
}

internal fun PreferencesManager.applyProfileImpl(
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
        val nextLanPinned = !profile.lanServerUrl.isNullOrBlank() && profile.lanServerUrlPinned
        editor.putBoolean(KEY_LAN_URL_PINNED, nextLanPinned)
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

internal fun PreferencesManager.clearActiveGatewayEndpointsOnlyImpl() {
    isApplyingGatewayProfile = true
    try {
        clearLegacyCredentials()
        prefs.edit()
            .remove(KEY_GATEWAY_URL)
            .remove(KEY_PRIMARY_CLOUD_URL)
            .remove(KEY_LAN_URL)
            .remove(KEY_LAN_URL_PINNED)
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

internal fun PreferencesManager.clearStorageForNamespaceImpl(namespace: String) {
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

internal fun PreferencesManager.containsCachedCascadeImpl(cascadeId: String, namespace: String): Boolean {
    if (cascadeId.isBlank()) return false
    val raw = readMigratedJsonCache(KEY_CACHED_CONVERSATIONS, JSON_CACHE_CONVERSATIONS, namespace)
    if (!raw.isNullOrBlank() && raw.contains("\"$cascadeId\"")) {
        return true
    }
    return false
}

internal fun PreferencesManager.inferPlatformFromProjectsJson(projects: String?): String? {
    if (projects.isNullOrBlank()) return null
    return when {
        projects.contains(":\\\\") || projects.contains(":/") || projects.contains(":\\") -> "windows"
        projects.contains("/Users/") -> "darwin"
        projects.contains("/home/") -> "linux"
        else -> null
    }
}

internal fun PreferencesManager.hydrateGatewayPlatformFromCacheAsync(namespace: String = currentNamespace()) {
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

internal fun PreferencesManager.resolveGatewayPlatformFromMemory(namespace: String = currentNamespace()): String? {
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

internal fun PreferencesManager.resolvedShareCardSkinImpl(isSystemDark: Boolean): com.antigravity.mobile.ui.theme.ThemePreset {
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

internal fun PreferencesManager.pushRoamingPref(call: suspend (ApiClient) -> Result<com.antigravity.mobile.data.model.RoamingUIPreferences>) {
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

internal suspend fun PreferencesManager.syncUIPreferencesFromGatewayImpl() {
    if (!isPaired() || isDemoMode || DemoGateway.isEnabled) return
    val client = ApiClient.defaultInstance ?: return
    client.fetchFileTransferLimits()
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

internal fun PreferencesManager.applyRemoteUIPreferencesImpl(remote: com.antigravity.mobile.data.model.RoamingUIPreferences) {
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

internal fun PreferencesManager.legacyFavorite1Seed(): String {
    val g = prefs.getString(KEY_DEFAULT_GEMINI_MODEL, null)?.takeIf { it.isNotBlank() } ?: ModelDefaults.FALLBACK_GEMINI
    val c = prefs.getString(KEY_DEFAULT_CLAUDE_MODEL, null)?.takeIf { it.isNotBlank() } ?: ModelDefaults.FALLBACK_CLAUDE
    val o = prefs.getString(KEY_DEFAULT_ORCHESTRATOR_MODEL, null)?.takeIf { it.isNotBlank() } ?: ModelDefaults.FALLBACK_ORCHESTRATOR
    return when (prefs.getString(KEY_DEFAULT_NEW_SESSION_PROVIDER, "gemini")) {
        "claude" -> c
        "orchestrator" -> o
        else -> g
    }
}

internal fun PreferencesManager.legacyFavorite2Seed(): String {
    val g = prefs.getString(KEY_DEFAULT_GEMINI_MODEL, null)?.takeIf { it.isNotBlank() } ?: ModelDefaults.FALLBACK_GEMINI
    val c = prefs.getString(KEY_DEFAULT_CLAUDE_MODEL, null)?.takeIf { it.isNotBlank() } ?: ModelDefaults.FALLBACK_CLAUDE
    return if (legacyFavorite1Seed().equals(c, ignoreCase = true)) g else c
}

internal fun PreferencesManager.updateModelCatalogImpl(catalog: ModelsResponse, allowAdoptRemote: Boolean = true) {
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

internal fun PreferencesManager.shouldSeedModelPreferencesToGatewayImpl(catalog: ModelsResponse): Boolean {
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

internal fun PreferencesManager.updateDesktopActiveModelImpl(model: String?, name: String? = null) {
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

internal fun PreferencesManager.updateOrchestratorExecutorModelImpl(modelId: String) {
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

internal fun PreferencesManager.normalizeSoundPref(raw: String?, fallback: String): String {
    val clean = raw?.trim()?.lowercase(java.util.Locale.ROOT).orEmpty()
    return when {
        clean.isEmpty() -> fallback
        clean == "none" -> "silence"
        else -> clean
    }
}

internal fun PreferencesManager.setSystemPickedNotificationSoundImpl(
    category: AlertSoundCategory,
    uri: String,
    title: String?
) {
    val cleanUri = uri.trim()
    if (cleanUri.isEmpty()) return
    val cleanTitle = title?.trim()?.takeIf { it.isNotEmpty() }
    val nextGen = systemSoundGenFor(category) + 1
    when (category) {
        AlertSoundCategory.COMPLETE -> {
            prefs.edit()
                .putString(KEY_NOTIFICATION_COMPLETE_SOUND, NotificationSoundOption.SOUND_SYSTEM_PICKED)
                .putString(KEY_NOTIFICATION_COMPLETE_SYSTEM_SOUND_URI, cleanUri)
                .apply {
                    if (cleanTitle != null) putString(KEY_NOTIFICATION_COMPLETE_SYSTEM_SOUND_TITLE, cleanTitle)
                    else remove(KEY_NOTIFICATION_COMPLETE_SYSTEM_SOUND_TITLE)
                }
                .putInt(KEY_NOTIFICATION_COMPLETE_SYSTEM_SOUND_GEN, nextGen)
                .apply()
            _notificationCompleteSystemSoundUriFlow.value = cleanUri
            _notificationCompleteSystemSoundTitleFlow.value = cleanTitle
            _notificationCompleteSoundFlow.value = NotificationSoundOption.SOUND_SYSTEM_PICKED
        }
        AlertSoundCategory.ACTION -> {
            prefs.edit()
                .putString(KEY_NOTIFICATION_ACTION_SOUND, NotificationSoundOption.SOUND_SYSTEM_PICKED)
                .putString(KEY_NOTIFICATION_ACTION_SYSTEM_SOUND_URI, cleanUri)
                .apply {
                    if (cleanTitle != null) putString(KEY_NOTIFICATION_ACTION_SYSTEM_SOUND_TITLE, cleanTitle)
                    else remove(KEY_NOTIFICATION_ACTION_SYSTEM_SOUND_TITLE)
                }
                .putInt(KEY_NOTIFICATION_ACTION_SYSTEM_SOUND_GEN, nextGen)
                .apply()
            _notificationActionSystemSoundUriFlow.value = cleanUri
            _notificationActionSystemSoundTitleFlow.value = cleanTitle
            _notificationActionSoundFlow.value = NotificationSoundOption.SOUND_SYSTEM_PICKED
        }
        AlertSoundCategory.ERROR -> {
            prefs.edit()
                .putString(KEY_NOTIFICATION_ERROR_SOUND, NotificationSoundOption.SOUND_SYSTEM_PICKED)
                .putString(KEY_NOTIFICATION_ERROR_SYSTEM_SOUND_URI, cleanUri)
                .apply {
                    if (cleanTitle != null) putString(KEY_NOTIFICATION_ERROR_SYSTEM_SOUND_TITLE, cleanTitle)
                    else remove(KEY_NOTIFICATION_ERROR_SYSTEM_SOUND_TITLE)
                }
                .putInt(KEY_NOTIFICATION_ERROR_SYSTEM_SOUND_GEN, nextGen)
                .apply()
            _notificationErrorSystemSoundUriFlow.value = cleanUri
            _notificationErrorSystemSoundTitleFlow.value = cleanTitle
            _notificationErrorSoundFlow.value = NotificationSoundOption.SOUND_SYSTEM_PICKED
        }
    }
}

internal fun PreferencesManager.resetNotificationSoundsToDefaultImpl() {
    // Keep monotonic KEY_NOTIFICATION_*_SYSTEM_SOUND_GEN intact so future system-picked
    // channels never reuse an old deleted Android O+ NotificationChannel ID.
    prefs.edit()
        .putString(KEY_NOTIFICATION_COMPLETE_SOUND, DEFAULT_COMPLETE_SOUND)
        .putString(KEY_NOTIFICATION_ACTION_SOUND, DEFAULT_ACTION_SOUND)
        .putString(KEY_NOTIFICATION_ERROR_SOUND, DEFAULT_ERROR_SOUND)
        .remove(KEY_NOTIFICATION_COMPLETE_SYSTEM_SOUND_URI)
        .remove(KEY_NOTIFICATION_ACTION_SYSTEM_SOUND_URI)
        .remove(KEY_NOTIFICATION_ERROR_SYSTEM_SOUND_URI)
        .remove(KEY_NOTIFICATION_COMPLETE_SYSTEM_SOUND_TITLE)
        .remove(KEY_NOTIFICATION_ACTION_SYSTEM_SOUND_TITLE)
        .remove(KEY_NOTIFICATION_ERROR_SYSTEM_SOUND_TITLE)
        .apply()
    _notificationCompleteSystemSoundUriFlow.value = null
    _notificationActionSystemSoundUriFlow.value = null
    _notificationErrorSystemSoundUriFlow.value = null
    _notificationCompleteSystemSoundTitleFlow.value = null
    _notificationActionSystemSoundTitleFlow.value = null
    _notificationErrorSystemSoundTitleFlow.value = null
    _notificationCompleteSoundFlow.value = DEFAULT_COMPLETE_SOUND
    _notificationActionSoundFlow.value = DEFAULT_ACTION_SOUND
    _notificationErrorSoundFlow.value = DEFAULT_ERROR_SOUND
}

internal fun PreferencesManager.hasCloudflareAccessCredentialsImpl(): Boolean =
    !isDemoMode && cfAccessClientId != null && cfAccessClientSecret != null

internal fun PreferencesManager.saveCloudflareAccessCredentialsImpl(clientId: String, clientSecret: String) {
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

internal fun PreferencesManager.clearCloudflareAccessCredentialsImpl() {
    if (isDemoMode) return
    cfAccessClientId = null
    cfAccessClientSecret = null
    val activeId = com.antigravity.mobile.data.model.GatewayRuntimeState.activeProfileId
    if (!activeId.isNullOrBlank()) {
        writeProfileCfAccessCredentials(activeId, null, null)
    }
    syncActiveCloudflareAccessRuntime()
}

internal fun PreferencesManager.syncActiveCloudflareAccessRuntimeImpl() {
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

internal fun PreferencesManager.peekMigratedJsonCache(
    cacheName: String,
    namespace: String = currentNamespace()
): String? = memJsonCache["${namespace.trim()}:$cacheName"]

internal fun PreferencesManager.readMigratedJsonCache(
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

internal fun PreferencesManager.writeMigratedJsonCache(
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

internal fun PreferencesManager.peekCachedConversationsJsonImpl(namespace: String = currentNamespace()): String? {
    val ns = namespace.trim()
    peekMigratedJsonCache(JSON_CACHE_CONVERSATIONS, ns)?.let { cached ->
        return if (cached === JSON_CACHE_NULL_SENTINEL || cached == JSON_CACHE_NULL_SENTINEL) null else cached
    }
    return prefs.getString(scopedKey(KEY_CACHED_CONVERSATIONS, ns), null)
}

internal fun PreferencesManager.loadCachedMcpServersImpl(): List<McpServerState> {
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

internal fun PreferencesManager.saveCachedMcpServersImpl(list: List<McpServerState>) {
    memMcpServers = list
    try {
        cachedMcpServersJson = draftJson.encodeToString(list)
    } catch (e: Exception) {
        Log.w("PreferencesManager", "Failed to encode cached MCP servers: ${e.message}")
    }
}

internal fun PreferencesManager.loadCachedSkillsImpl(): List<SkillInfo> {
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

internal fun PreferencesManager.saveCachedSkillsImpl(list: List<SkillInfo>) {
    memSkills = list
    try {
        cachedSkillsJson = draftJson.encodeToString(list)
    } catch (e: Exception) {
        Log.w("PreferencesManager", "Failed to encode cached skills: ${e.message}")
    }
}

internal fun PreferencesManager.updateEndpointsImpl(
    lan: String? = null,
    relay: String? = null,
    custom: String? = null,
    active: String? = null,
    primaryCloud: String? = null
) {
    val editor = prefs.edit()
    if (!lan.isNullOrBlank()) {
        editor.putString(KEY_LAN_URL, lan.trimEnd('/'))
        editor.putBoolean(KEY_LAN_URL_PINNED, false)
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

internal fun PreferencesManager.getEffectiveGatewayUrlImpl(isCellular: Boolean, connectionManager: ConnectionManager? = null): String? {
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

internal fun PreferencesManager.isPairedImpl(): Boolean {
    if (isDemoMode) return true
    return (!gatewayBaseUrl.isNullOrBlank() || !primaryCloudUrl.isNullOrBlank()) && !deviceToken.isNullOrBlank()
}
