package com.antigravity.mobile.widget

import android.content.Context
import android.content.SharedPreferences
import android.util.Log
import com.antigravity.mobile.data.model.CockpitQuotaResponse
import com.antigravity.mobile.data.model.ConversationItem
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.ConnectionManager
import com.antigravity.mobile.data.service.GatewayProfileStore
import com.antigravity.mobile.data.service.JsonConfig
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.ui.util.L10n
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.serialization.encodeToString

/**
 * Local snapshot store and bounded gateway sync helper for Android Home Screen AppWidgets.
 *
 * Design principles:
 * - Fast-path renders immediately from cached snapshots in private SharedPreferences (0 ms I/O).
 * - Periodic system updates skip network fetches when a fresh sync already succeeded within 15 minutes.
 * - Network calls reuse the in-process [ApiClient] with an 8-second upper bound and preserve stale cache on failure.
 * - Multi-host badge is emitted only when the user has paired more than one gateway profile.
 */
object WidgetSnapshotStore {
    private const val TAG = "WidgetSnapshotStore"
    private const val PREFS_NAME = "mgy_widget_snapshots"
    private const val KEY_QUOTA_JSON = "quota_snapshot_v1"
    private const val KEY_CONVERSATIONS_JSON = "conversations_snapshot_v1"
    private const val KEY_LAST_QUOTA_SYNC_MS = "last_quota_sync_ms"
    private const val KEY_LAST_CONVERSATIONS_SYNC_MS = "last_conversations_sync_ms"

    const val FRESHNESS_FAST_PATH_MS = 15L * 60L * 1000L
    const val NETWORK_SYNC_TIMEOUT_MS = 8_000L

    private val json = JsonConfig.instance

    private fun storePrefs(context: Context): SharedPreferences =
        context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    fun loadQuotaSnapshot(context: Context): QuotaWidgetSnapshot {
        val raw = storePrefs(context).getString(KEY_QUOTA_JSON, null)
        if (!raw.isNullOrBlank()) {
            val decoded = runCatching { json.decodeFromString<QuotaWidgetSnapshot>(raw) }.getOrNull()
            if (decoded != null) return decoded
        }
        val prefs = PreferencesManager.shared(context.applicationContext)
        val hostInfo = resolveActiveHostInfo(context.applicationContext, prefs)
        return QuotaWidgetSnapshot(
            isPaired = prefs.isPaired(),
            isDemoMode = prefs.isDemoMode,
            activeHostLabel = hostInfo.label,
            activeGatewayId = hostInfo.gatewayId
        )
    }

    fun saveQuotaSnapshot(context: Context, snapshot: QuotaWidgetSnapshot) {
        val encoded = runCatching { json.encodeToString(snapshot) }.getOrNull() ?: return
        storePrefs(context).edit()
            .putString(KEY_QUOTA_JSON, encoded)
            .apply()
    }

    fun loadConversationsSnapshot(context: Context): AgentConversationsWidgetSnapshot {
        val raw = storePrefs(context).getString(KEY_CONVERSATIONS_JSON, null)
        if (!raw.isNullOrBlank()) {
            val decoded = runCatching { json.decodeFromString<AgentConversationsWidgetSnapshot>(raw) }.getOrNull()
            if (decoded != null) return decoded
        }
        val prefs = PreferencesManager.shared(context.applicationContext)
        val hostInfo = resolveActiveHostInfo(context.applicationContext, prefs)
        // Cold fallback: seed from existing cachedConversationsJson if already present on disk.
        if (prefs.isPaired()) {
            val cachedRaw = prefs.cachedConversationsJson
            if (!cachedRaw.isNullOrBlank()) {
                val decodedItems = runCatching {
                    json.decodeFromString<List<ConversationItem>>(cachedRaw)
                }.getOrNull()
                if (!decodedItems.isNullOrEmpty()) {
                    return WidgetSnapshotBuilder.fromConversations(
                        items = decodedItems,
                        isPaired = true,
                        isDemoMode = prefs.isDemoMode,
                        activeHostLabel = hostInfo.label,
                        activeGatewayId = hostInfo.gatewayId,
                        nowEpochMs = 0L // unknown exact sync timestamp until next sync
                    )
                }
            }
        }
        return AgentConversationsWidgetSnapshot(
            isPaired = prefs.isPaired(),
            isDemoMode = prefs.isDemoMode,
            activeHostLabel = hostInfo.label,
            activeGatewayId = hostInfo.gatewayId
        )
    }

    fun saveConversationsSnapshot(context: Context, snapshot: AgentConversationsWidgetSnapshot) {
        val encoded = runCatching { json.encodeToString(snapshot) }.getOrNull() ?: return
        storePrefs(context).edit()
            .putString(KEY_CONVERSATIONS_JSON, encoded)
            .apply()
    }

    fun recordQuotaResponse(
        context: Context,
        response: CockpitQuotaResponse,
        nowEpochMs: Long = System.currentTimeMillis()
    ): QuotaWidgetSnapshot {
        val appCtx = context.applicationContext
        val prefs = PreferencesManager.shared(appCtx)
        val hostInfo = resolveActiveHostInfo(appCtx, prefs)
        val snapshot = WidgetSnapshotBuilder.fromQuotaResponse(
            response = response,
            isPaired = prefs.isPaired(),
            isDemoMode = prefs.isDemoMode,
            activeHostLabel = hostInfo.label,
            activeGatewayId = hostInfo.gatewayId,
            nowEpochMs = nowEpochMs
        )
        val encoded = runCatching { json.encodeToString(snapshot) }.getOrNull()
        if (encoded != null) {
            storePrefs(appCtx).edit()
                .putString(KEY_QUOTA_JSON, encoded)
                .putLong(KEY_LAST_QUOTA_SYNC_MS, nowEpochMs)
                .apply()
        }
        return snapshot
    }

    fun recordConversations(
        context: Context,
        items: List<ConversationItem>,
        nowEpochMs: Long = System.currentTimeMillis()
    ): AgentConversationsWidgetSnapshot {
        val appCtx = context.applicationContext
        val prefs = PreferencesManager.shared(appCtx)
        val hostInfo = resolveActiveHostInfo(appCtx, prefs)
        val snapshot = WidgetSnapshotBuilder.fromConversations(
            items = items,
            isPaired = prefs.isPaired(),
            isDemoMode = prefs.isDemoMode,
            activeHostLabel = hostInfo.label,
            activeGatewayId = hostInfo.gatewayId,
            nowEpochMs = nowEpochMs
        )
        val encoded = runCatching { json.encodeToString(snapshot) }.getOrNull()
        if (encoded != null) {
            storePrefs(appCtx).edit()
                .putString(KEY_CONVERSATIONS_JSON, encoded)
                .putLong(KEY_LAST_CONVERSATIONS_SYNC_MS, nowEpochMs)
                .apply()
        }
        return snapshot
    }

    fun resetSnapshotsForStateChange(context: Context) {
        val appCtx = context.applicationContext
        val prefs = PreferencesManager.shared(appCtx)
        val paired = prefs.isPaired()
        val demo = prefs.isDemoMode
        val hostInfo = resolveActiveHostInfo(appCtx, prefs)
        val emptyQuota = QuotaWidgetSnapshot(
            isPaired = paired,
            isDemoMode = demo,
            updatedAtEpochMs = 0L,
            activeHostLabel = hostInfo.label,
            activeGatewayId = hostInfo.gatewayId
        )
        val emptyConvs = AgentConversationsWidgetSnapshot(
            isPaired = paired,
            isDemoMode = demo,
            updatedAtEpochMs = 0L,
            activeHostLabel = hostInfo.label,
            activeGatewayId = hostInfo.gatewayId
        )
        storePrefs(appCtx).edit()
            .putString(KEY_QUOTA_JSON, json.encodeToString(emptyQuota))
            .putString(KEY_CONVERSATIONS_JSON, json.encodeToString(emptyConvs))
            .putLong(KEY_LAST_QUOTA_SYNC_MS, 0L)
            .putLong(KEY_LAST_CONVERSATIONS_SYNC_MS, 0L)
            .apply()
    }

    /**
     * Fetches fresh quota and/or conversations from the active gateway (or DemoGateway when in demo mode).
     * Returns true if at least one snapshot was updated.
     */
    suspend fun syncFromGateway(
        context: Context,
        force: Boolean = false,
        syncQuota: Boolean = true,
        syncConversations: Boolean = true
    ): Boolean = withContext(Dispatchers.IO) {
        val appCtx = context.applicationContext
        L10n.init(appCtx)
        val prefs = PreferencesManager.shared(appCtx)
        if (!prefs.isPaired()) {
            val currentQuota = loadQuotaSnapshot(appCtx)
            val currentConvs = loadConversationsSnapshot(appCtx)
            if (currentQuota.isPaired || currentConvs.isPaired) {
                resetSnapshotsForStateChange(appCtx)
                return@withContext true
            }
            return@withContext false
        }

        val now = System.currentTimeMillis()
        val sp = storePrefs(appCtx)
        val hostInfo = resolveActiveHostInfo(appCtx, prefs)

        val currentQuota = loadQuotaSnapshot(appCtx)
        val currentConvs = loadConversationsSnapshot(appCtx)
        val hostMismatchQuota = currentQuota.activeGatewayId != hostInfo.gatewayId ||
            currentQuota.isDemoMode != prefs.isDemoMode
        val hostMismatchConvs = currentConvs.activeGatewayId != hostInfo.gatewayId ||
            currentConvs.isDemoMode != prefs.isDemoMode

        val needQuota = syncQuota && (
            force ||
                hostMismatchQuota ||
                !currentQuota.hasQuotaData ||
                (now - sp.getLong(KEY_LAST_QUOTA_SYNC_MS, 0L)) >= FRESHNESS_FAST_PATH_MS
            )
        val needConvs = syncConversations && (
            force ||
                hostMismatchConvs ||
                currentConvs.updatedAtEpochMs == 0L ||
                (now - sp.getLong(KEY_LAST_CONVERSATIONS_SYNC_MS, 0L)) >= FRESHNESS_FAST_PATH_MS
            )

        if (!needQuota && !needConvs) {
            return@withContext false
        }

        val client = ApiClient.defaultInstance
            ?: ApiClient(
                appCtx,
                prefs,
                GatewayProfileStore.sharedOrNull()?.runtimeConnectionManager() ?: ConnectionManager(appCtx)
            )

        var updatedAny = false
        val completed = withTimeoutOrNull(NETWORK_SYNC_TIMEOUT_MS) {
            coroutineScope {
                val quotaDeferred = if (needQuota) {
                    async { runCatching { client.fetchCockpitQuotas() }.getOrNull() }
                } else null
                val convsDeferred = if (needConvs) {
                    async { runCatching { client.fetchConversations() }.getOrNull() }
                } else null

                val quotaRes = quotaDeferred?.await()
                if (quotaRes != null && quotaRes.isSuccess) {
                    quotaRes.getOrNull()?.let { resp ->
                        recordQuotaResponse(appCtx, resp, System.currentTimeMillis())
                        updatedAny = true
                    }
                } else if (quotaRes?.isFailure == true) {
                    Log.d(TAG, "Quota widget sync kept cached snapshot: ${quotaRes.exceptionOrNull()?.message}")
                }

                val convsRes = convsDeferred?.await()
                if (convsRes != null && convsRes.isSuccess) {
                    convsRes.getOrNull()?.let { items ->
                        recordConversations(appCtx, items, System.currentTimeMillis())
                        updatedAny = true
                    }
                } else if (convsRes?.isFailure == true) {
                    Log.d(TAG, "Conversations widget sync kept cached snapshot: ${convsRes.exceptionOrNull()?.message}")
                }
            }
            true
        }
        if (completed == null) {
            Log.d(TAG, "Widget gateway sync timed out after ${NETWORK_SYNC_TIMEOUT_MS}ms; preserving cache")
        }
        updatedAny
    }

    internal data class ActiveHostInfo(
        val label: String?,
        val gatewayId: String?
    )

    internal fun resolveActiveHostInfo(context: Context, prefs: PreferencesManager): ActiveHostInfo {
        if (prefs.isDemoMode) {
            return ActiveHostInfo(label = null, gatewayId = "demo")
        }
        val store = runCatching { GatewayProfileStore.getOrCreate(context, prefs) }.getOrNull()
        val active = store?.activeProfile
        val showHostBadge = store?.hasMultipleGateways == true
        val label = if (showHostBadge) {
            active?.resolvedDisplayName?.trim()?.takeIf { it.isNotEmpty() }
        } else {
            null
        }
        val gwId = active?.gatewayId?.trim()?.takeIf { it.isNotEmpty() }
            ?: active?.id?.trim()?.takeIf { it.isNotEmpty() }
        return ActiveHostInfo(label = label, gatewayId = gwId)
    }
}
