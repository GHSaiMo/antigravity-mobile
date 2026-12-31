package com.antigravity.mobile.data.service

import com.antigravity.mobile.data.model.CascadePluginsResponse
import com.antigravity.mobile.data.model.PluginUIEntrypointItem
import com.antigravity.mobile.ui.util.loc
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import java.util.concurrent.atomic.AtomicLong

/**
 * Lightweight live store for Antigravity UI plugin entrypoints (`global` & `aux_pane` MCP Apps
 * plus enabled Web UI sidecars), scoped per active gateway host so switching hosts immediately
 * reflects availability without wiping user bottom-bar bindings.
 */
class PluginUIEntrypointStore {
    private val _allEntrypoints = MutableStateFlow<List<PluginUIEntrypointItem>>(emptyList())
    val allEntrypoints: StateFlow<List<PluginUIEntrypointItem>> = _allEntrypoints.asStateFlow()

    private val _globalEntrypoints = MutableStateFlow<List<PluginUIEntrypointItem>>(emptyList())
    val globalEntrypoints: StateFlow<List<PluginUIEntrypointItem>> = _globalEntrypoints.asStateFlow()

    private val _auxPaneOnlyEntrypoints = MutableStateFlow<List<PluginUIEntrypointItem>>(emptyList())
    val auxPaneOnlyEntrypoints: StateFlow<List<PluginUIEntrypointItem>> = _auxPaneOnlyEntrypoints.asStateFlow()

    private val _hasLoaded = MutableStateFlow(false)
    val hasLoaded: StateFlow<Boolean> = _hasLoaded.asStateFlow()

    private val _isLoading = MutableStateFlow(false)
    val isLoading: StateFlow<Boolean> = _isLoading.asStateFlow()

    private val _lastError = MutableStateFlow<String?>(null)
    val lastError: StateFlow<String?> = _lastError.asStateFlow()

    private val generation = AtomicLong(0L)
    private val refreshSeq = AtomicLong(0L)

    @Volatile
    private var lastLoadedScopeKey: String = ""

    @Volatile
    private var lastLoadedAtMs: Long = 0L

    fun resetForGatewaySwitch() {
        generation.incrementAndGet()
        refreshSeq.incrementAndGet()
        _allEntrypoints.value = emptyList()
        _globalEntrypoints.value = emptyList()
        _auxPaneOnlyEntrypoints.value = emptyList()
        _hasLoaded.value = false
        _isLoading.value = false
        _lastError.value = null
        lastLoadedScopeKey = ""
        lastLoadedAtMs = 0L
    }

    fun updateFromResponse(
        response: CascadePluginsResponse,
        scopeKey: String = ""
    ) {
        val combined = synthesizeEntrypoints(response)
        applyEntrypoints(combined, scopeKey = scopeKey)
    }

    suspend fun refreshIfNeeded(
        apiClient: ApiClient,
        isDemoMode: Boolean = false,
        minIntervalMs: Long = 30_000L
    ) {
        val scope = if (isDemoMode) "demo" else apiClient.currentBaseUrl.orEmpty()
        val now = System.currentTimeMillis()
        if (_hasLoaded.value && lastLoadedScopeKey == scope && (now - lastLoadedAtMs) < minIntervalMs) {
            return
        }
        refresh(apiClient = apiClient, isDemoMode = isDemoMode)
    }

    suspend fun refresh(apiClient: ApiClient, isDemoMode: Boolean = false) {
        if (isDemoMode) {
            generation.incrementAndGet()
            refreshSeq.incrementAndGet()
            _isLoading.value = false
            applyEntrypoints(demoEntrypoints(), scopeKey = "demo")
            return
        }
        val scope = apiClient.currentBaseUrl?.trim().orEmpty()
        if (scope.isEmpty()) {
            return
        }
        val gen = generation.get()
        val token = refreshSeq.incrementAndGet()
        _isLoading.value = true
        try {
            val result = apiClient.fetchPluginsCatalog()
            if (generation.get() != gen || refreshSeq.get() != token) return
            val currentScope = apiClient.currentBaseUrl?.trim().orEmpty()
            if (currentScope != scope) return
            result.onSuccess { resp ->
                updateFromResponse(resp, scopeKey = scope)
            }.onFailure { err ->
                _lastError.value = err.message
            }
        } catch (ce: CancellationException) {
            throw ce
        } finally {
            if (refreshSeq.get() == token) {
                _isLoading.value = false
            }
        }
    }

    fun findGlobalEntrypoint(targetId: String): PluginUIEntrypointItem? {
        val clean = targetId.trim()
        if (clean.isEmpty()) return null
        val globals = _globalEntrypoints.value
        globals.firstOrNull { it.id == clean }?.let { return it }
        if (clean.startsWith("sidecar:")) {
            val sid = clean.removePrefix("sidecar:").trim()
            if (sid.isNotEmpty()) {
                globals.firstOrNull { it.isSidecarWebUi && it.sidecarId == sid }?.let { return it }
            }
        } else if (clean.startsWith("mcp:")) {
            val rest = clean.removePrefix("mcp:")
            val sepIdx = rest.indexOf(':')
            if (sepIdx > 0 && sepIdx + 1 < rest.length) {
                val server = rest.substring(0, sepIdx)
                val tool = rest.substring(sepIdx + 1)
                globals.firstOrNull {
                    it.isMcpApp && it.serverName == server && it.toolName == tool
                }?.let { return it }
            }
        }
        return null
    }

    /**
     * Returns whether a previously bound bottom-bar plugin target is live on the current host.
     * Before the first network probe finishes (`!hasLoaded`), returns `true` for non-blank IDs
     * so bound buttons render cleanly without false warning flashes during cold launch.
     */
    fun isTargetAvailable(targetId: String): Boolean {
        if (targetId.isBlank()) return false
        if (!_hasLoaded.value) return true
        return findGlobalEntrypoint(targetId) != null
    }

    private fun applyEntrypoints(items: List<PluginUIEntrypointItem>, scopeKey: String) {
        _allEntrypoints.value = items
        _globalEntrypoints.value = items.filter { it.hasGlobal }
        _auxPaneOnlyEntrypoints.value = items.filter { !it.hasGlobal && it.hasAuxPane }
        _hasLoaded.value = true
        _lastError.value = null
        lastLoadedScopeKey = scopeKey
        lastLoadedAtMs = System.currentTimeMillis()
    }

    companion object {
        val shared: PluginUIEntrypointStore by lazy { PluginUIEntrypointStore() }

        /**
         * Combines server-reported `uiEntrypoints` with backward-compatible `sidecar_web_ui`
         * synthesis from `plugins[].webUiSidecarId` for gateways older than `uiEntrypoints`.
         */
        fun synthesizeEntrypoints(response: CascadePluginsResponse): List<PluginUIEntrypointItem> {
            val combined = ArrayList<PluginUIEntrypointItem>(response.uiEntrypoints.size + 4)
            val seen = HashSet<String>()
            for (ep in response.uiEntrypoints) {
                val cleanId = ep.id.trim()
                if (cleanId.isNotEmpty() && seen.add(cleanId)) {
                    combined.add(ep)
                }
            }
            for (pl in response.plugins) {
                if (!pl.enabled || pl.blockedByOrgPolicy || pl.needsReview) continue
                val sid = pl.webUiSidecarId?.trim().orEmpty()
                if (sid.isEmpty()) continue
                val id = "sidecar:$sid"
                if (!seen.add(id)) continue
                val title = pl.webUiLabel?.trim()?.takeIf { it.isNotEmpty() }
                    ?: pl.name.trim().ifBlank { sid }
                combined.add(
                    PluginUIEntrypointItem(
                        id = id,
                        kind = "sidecar_web_ui",
                        pluginId = pl.effectiveId,
                        pluginName = pl.name,
                        sidecarId = sid,
                        title = title,
                        description = pl.description,
                        hasGlobal = true,
                        hasAuxPane = true,
                        globalTitle = title,
                    )
                )
            }
            return combined
        }

        fun demoEntrypoints(): List<PluginUIEntrypointItem> = listOf(
            PluginUIEntrypointItem(
                id = "mcp:demo_tasks:open_tasks",
                kind = "mcp_app",
                pluginId = "tasks",
                pluginName = "Tasks",
                serverName = "demo_tasks",
                toolName = "open_tasks",
                resourceUri = "ui://tasks/app.html",
                title = "任务看板".loc,
                description = "全局待办与迭代追踪面板".loc,
                hasGlobal = true,
                hasAuxPane = true,
                globalTitle = "任务看板".loc,
                auxPaneTitle = "任务辅助栏".loc,
            ),
            PluginUIEntrypointItem(
                id = "mcp:demo_triage:open_triage",
                kind = "mcp_app",
                pluginId = "triage-desk",
                pluginName = "Triage Desk",
                serverName = "demo_triage",
                toolName = "open_triage",
                resourceUri = "ui://triage/board.html",
                title = "工单分诊台".loc,
                description = "独立全局工单与告警处理面板".loc,
                hasGlobal = true,
                hasAuxPane = false,
                globalTitle = "工单分诊台".loc,
            ),
            PluginUIEntrypointItem(
                id = "mcp:demo_ppt:open_confirm_ui",
                kind = "mcp_app",
                pluginId = "ppt-master-app",
                pluginName = "PPT Master",
                serverName = "demo_ppt",
                toolName = "open_confirm_ui",
                resourceUri = "ui://ppt-master/confirm.html",
                title = "PPT 方案确认".loc,
                description = "依赖当前对话上下文，请在对话辅助栏打开".loc,
                hasGlobal = false,
                hasAuxPane = true,
                auxPaneTitle = "PPT 方案确认".loc,
            )
        )
    }
}
