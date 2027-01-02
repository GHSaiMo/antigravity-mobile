package com.antigravity.mobile.ui.components

import android.widget.Toast
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.NavigateNext
import androidx.compose.material.icons.automirrored.filled.Subject
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.*
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.DemoGateway
import com.antigravity.mobile.data.service.ErrorCategory
import com.antigravity.mobile.data.service.ErrorDiagnostics
import com.antigravity.mobile.data.service.HttpStatusException
import com.antigravity.mobile.data.service.PluginUIEntrypointStore
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.createAutomation
import com.antigravity.mobile.data.service.deleteAutomation
import com.antigravity.mobile.data.service.deleteMemory
import com.antigravity.mobile.data.service.deletePlugin
import com.antigravity.mobile.data.service.disconnectMcpOAuth
import com.antigravity.mobile.data.service.fetchMarketplaceFeatured
import com.antigravity.mobile.data.service.fetchMemories
import com.antigravity.mobile.data.service.refreshMcpServers
import com.antigravity.mobile.data.service.searchMarketplace
import com.antigravity.mobile.data.service.setDefaultPluginAuthAccount
import com.antigravity.mobile.data.service.signOutPluginAuthProvider
import com.antigravity.mobile.data.service.startMcpOAuthSignIn
import com.antigravity.mobile.data.service.startPluginAuthSignIn
import com.antigravity.mobile.data.service.toggleMcpServer
import com.antigravity.mobile.data.service.fetchDevPreviewPorts
import com.antigravity.mobile.data.service.upsertMemory
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.ProvideCappedFontScale
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.async
import kotlinx.coroutines.launch
import java.util.Locale
import java.util.concurrent.atomic.AtomicLong

internal sealed interface MarketplaceFailureResult {
    data class PolicyDisabled(val reason: String) : MarketplaceFailureResult
    data class LoadError(val message: String) : MarketplaceFailureResult
}

internal object MarketplaceErrorClassifier {
    private val HTTP_403_REGEX = Regex("""(?i)(?:\bHTTP\s+403\b|\(403\)|status(?:Code)?[=:\s]+403\b|^403$)""")

    fun classify(err: Throwable): MarketplaceFailureResult {
        val httpErr = err as? HttpStatusException
        return classify(
            message = err.message,
            statusCode = httpErr?.statusCode,
            mgyErrorCode = httpErr?.mgyErrorCode
        )
    }

    fun classify(
        message: String?,
        statusCode: Int? = null,
        mgyErrorCode: String? = null
    ): MarketplaceFailureResult {
        val raw = message?.trim().orEmpty()
        val lower = raw.lowercase(Locale.ROOT)
        val codeLower = mgyErrorCode?.trim()?.lowercase(Locale.ROOT).orEmpty()

        val isPolicyCode = codeLower == "marketplace_disabled_by_admin" ||
            codeLower == "marketplace_disabled" ||
            codeLower == "admin_policy_blocked" ||
            codeLower == "policy_blocked"

        val isPolicyText = lower.contains("policy_blocked") ||
            lower.contains("admin_policy_blocked") ||
            lower.contains("marketplace_disabled_by_admin") ||
            lower.contains("marketplace_disabled") ||
            lower.contains("administrator") ||
            lower.contains("policy") ||
            lower.contains("禁用插件市场") ||
            lower.contains("组织管理员已禁用") ||
            lower.contains("组织策略禁用") ||
            lower.contains("組織管理員已停用") ||
            lower.contains("停用外掛市場") ||
            lower.contains("停用外掛市集")

        val guide = if (raw.isNotEmpty()) ErrorDiagnostics.diagnose(raw) else null
        val isDiagPolicy = guide != null &&
            guide.category == ErrorCategory.REQUEST_REJECTED &&
            guide.title == "插件市场或功能已被组织策略禁用".loc

        if (isPolicyCode || isPolicyText || isDiagPolicy) {
            val reason = when {
                isDiagPolicy && guide != null && guide.summary.isNotBlank() -> guide.summary
                raw.isNotEmpty() && !raw.startsWith("HTTP ", ignoreCase = true) && !raw.startsWith("{") -> raw
                else -> "管理员策略已禁用官方插件市场".loc
            }
            return MarketplaceFailureResult.PolicyDisabled(reason)
        }

        if (statusCode == 403 || HTTP_403_REGEX.containsMatchIn(raw)) {
            return MarketplaceFailureResult.PolicyDisabled("管理员策略已禁用官方插件市场".loc)
        }

        return MarketplaceFailureResult.LoadError(
            raw.ifBlank { "加载插件市场失败".loc }
        )
    }

    fun isPolicyResponse(resp: MarketplaceSearchResponse): Boolean {
        if (resp.marketplaceDisabled) return true
        val codeLower = resp.code?.trim()?.lowercase(Locale.ROOT).orEmpty()
        if (codeLower == "marketplace_disabled_by_admin" ||
            codeLower == "marketplace_disabled" ||
            codeLower == "admin_policy_blocked" ||
            codeLower == "policy_blocked"
        ) {
            return true
        }
        if (!resp.ok && !resp.error.isNullOrBlank()) {
            return classify(message = resp.error, mgyErrorCode = resp.code) is MarketplaceFailureResult.PolicyDisabled
        }
        return false
    }
}

enum class McpSkillsTab(val index: Int) {
    MCP(0),
    SKILLS(1),
    PLUGINS(2),
    AUTOMATIONS(3),
    TASKS(4);

    val label: String
        get() = when (this) {
            MCP -> "MCP"
            SKILLS -> "技能".loc
            PLUGINS -> "插件".loc
            AUTOMATIONS -> "定时".loc
            TASKS -> "任务".loc
        }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun McpSkillsSheet(
    onDismiss: () -> Unit,
    initialTab: McpSkillsTab = McpSkillsTab.MCP,
    currentConversationId: String? = null,
    rootConversationId: String? = null,
    hasActiveSwarm: Boolean = false,
    swarmBrief: SwarmBrief? = null,
    isSwarmBannerVisible: Boolean = true,
    onSelectConversation: ((cascadeId: String, title: String) -> Unit)? = null,
    onTasksChanged: ((List<GlobalBackgroundTaskItem>) -> Unit)? = null,
    onOpenSwarm: (() -> Unit)? = null,
    onToggleSwarmBanner: (() -> Unit)? = null,
    onCreateAutomationWithPrompt: (() -> Unit)? = null,
    onAddElementQuote: ((String) -> Unit)? = null,
    entrypointStore: PluginUIEntrypointStore = PluginUIEntrypointStore.shared,
    modifier: Modifier = Modifier
) {
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val colors = AntigravityTheme.colors
    val context = LocalContext.current
    val haptic = rememberHaptic()
    val scope = rememberCoroutineScope()
    val prefs = remember { PreferencesManager.shared(context.applicationContext) }
    val apiClient = remember {
        ApiClient.defaultInstance ?: ApiClient(
            context.applicationContext,
            prefs
        )
    }

    val selectedTabState = remember(initialTab) { mutableStateOf(initialTab) }
    var selectedTab by selectedTabState
    val searchTextState = remember { mutableStateOf("") }
    var searchText by searchTextState
    val isLoadingState = remember { mutableStateOf(false) }
    var isLoading by isLoadingState
    val errorMessageState = remember { mutableStateOf<String?>(null) }
    var errorMessage by errorMessageState

    val mcpServersState = remember { mutableStateOf(prefs.loadCachedMcpServers()) }
    var mcpServers by mcpServersState
    val skillsState = remember { mutableStateOf(prefs.loadCachedSkills()) }
    var skills by skillsState
    val pluginsState = remember { mutableStateOf<List<CascadePluginItem>>(emptyList()) }
    var plugins by pluginsState
    val pluginUpdatesState = remember { mutableStateOf<List<PluginUpdateItem>>(emptyList()) }
    var pluginUpdates by pluginUpdatesState
    val pluginProvidersState = remember { mutableStateOf<List<PluginAuthProviderItem>>(emptyList()) }
    var pluginProviders by pluginProvidersState
    val pluginPermissionGrantsState = remember { mutableStateOf<List<PluginPermissionGrantItem>>(emptyList()) }
    var pluginPermissionGrants by pluginPermissionGrantsState
    val revokingGrantKeys = remember { mutableStateListOf<String>() }
    val upgradingPluginIds = remember { mutableStateListOf<String>() }
    val dismissingUpdateIds = remember { mutableStateListOf<String>() }
    val automationsState = remember { mutableStateOf<List<AutomationSidecarItem>>(emptyList()) }
    var automations by automationsState
    val automationEventsState = remember { mutableStateOf<List<AutomationEventItem>>(emptyList()) }
    var automationEvents by automationEventsState
    val backgroundTasksState = remember { mutableStateOf<List<GlobalBackgroundTaskItem>>(emptyList()) }
    var backgroundTasks by backgroundTasksState
    val expandedServersState = remember { mutableStateOf<Set<String>>(emptySet()) }
    var expandedServers by expandedServersState
    val expandedToolsState = remember { mutableStateOf<Set<String>>(emptySet()) }
    var expandedTools by expandedToolsState
    val viewingSkillState = remember { mutableStateOf<SkillInfo?>(null) }
    var viewingSkill by viewingSkillState
    var activeSidecarLaunch by remember { mutableStateOf<SidecarPanelLaunch?>(null) }
    var activeGlobalMcpApp by remember { mutableStateOf<PluginUIEntrypointItem?>(null) }
    val isDemoMode = prefs.isDemoMode || DemoGateway.isEnabled
    val globalUiEntrypoints by entrypointStore.globalEntrypoints.collectAsState()
    val devPreviewPortsState = remember { mutableStateOf<List<DevPreviewPortInfo>>(emptyList()) }
    var devPreviewPorts by devPreviewPortsState
    val isLoadingDevPreviewPortsState = remember { mutableStateOf(false) }
    var isLoadingDevPreviewPorts by isLoadingDevPreviewPortsState
    val manualPreviewPortInputState = remember { mutableStateOf("") }
    val installingPluginIds = remember { mutableStateListOf<String>() }
    val managingAutomationNames = remember { mutableStateListOf<String>() }

    // Phase 3: Memories CRUD, Automation Create dialog, MCP refresh state
    val memoriesState = remember { mutableStateOf<List<MemoryRuleItem>>(emptyList()) }
    var memories by memoriesState
    val showMemoriesPanelState = remember { mutableStateOf(false) }
    var showMemoriesPanel by showMemoriesPanelState
    val editingMemoryState = remember { mutableStateOf<MemoryRuleItem?>(null) }
    var editingMemory by editingMemoryState
    val pendingDeleteMemoryState = remember { mutableStateOf<MemoryRuleItem?>(null) }
    var pendingDeleteMemory by pendingDeleteMemoryState
    val showNewAutomationDialogState = remember { mutableStateOf(false) }
    var showNewAutomationDialog by showNewAutomationDialogState
    val selectedAutomationIdState = remember { mutableStateOf<String?>(null) }
    var selectedAutomationId by selectedAutomationIdState
    val selectedAutomationOpenPromptState = remember { mutableStateOf(false) }
    var selectedAutomationOpenPrompt by selectedAutomationOpenPromptState
    val pendingDeleteAutomationState = remember { mutableStateOf<AutomationSidecarItem?>(null) }
    var pendingDeleteAutomation by pendingDeleteAutomationState
    val automationActionErrorState = remember { mutableStateOf<String?>(null) }
    var automationActionError by automationActionErrorState
    val isRefreshingMcpState = remember { mutableStateOf(false) }
    var isRefreshingMcp by isRefreshingMcpState

    // Phase 4: Marketplace, Plugin Uninstall, Plugin & MCP OAuth Hybrid Closure
    val marketplaceItemsState = remember { mutableStateOf<List<MarketplaceItem>>(emptyList()) }
    var marketplaceItems by marketplaceItemsState
    val isLoadingMarketplaceState = remember { mutableStateOf(false) }
    var isLoadingMarketplace by isLoadingMarketplaceState
    val hasLoadedMarketplaceState = remember { mutableStateOf(false) }
    var hasLoadedMarketplace by hasLoadedMarketplaceState
    val lastMarketplaceQueryState = remember { mutableStateOf<String?>(null) }
    var lastMarketplaceQuery by lastMarketplaceQueryState
    val marketplaceDisabledReasonState = remember { mutableStateOf<String?>(null) }
    var marketplaceDisabledReason by marketplaceDisabledReasonState
    var marketplaceDisabledFromPlugins by remember { mutableStateOf(false) }
    val marketplaceErrorState = remember { mutableStateOf<String?>(null) }
    var marketplaceError by marketplaceErrorState
    val marketplaceRequestSeq = remember { AtomicLong(0L) }
    val pendingUninstallPluginState = remember { mutableStateOf<CascadePluginItem?>(null) }
    var pendingUninstallPlugin by pendingUninstallPluginState
    val oauthDialogTitleState = remember { mutableStateOf("") }
    var oauthDialogTitle by oauthDialogTitleState
    val oauthDialogResponseState = remember { mutableStateOf<OAuthStartResponse?>(null) }
    var oauthDialogResponse by oauthDialogResponseState
    val oauthDialogMcpServerState = remember { mutableStateOf<String?>(null) }
    var oauthDialogMcpServer by oauthDialogMcpServerState

    val expandedLogTaskIdsState = remember { mutableStateOf<Set<String>>(emptySet()) }
    var expandedLogTaskIds by expandedLogTaskIdsState
    val taskLogsState = remember { mutableStateOf<Map<String, String>>(emptyMap()) }
    var taskLogs by taskLogsState
    val loadingLogTaskIdsState = remember { mutableStateOf<Set<String>>(emptySet()) }
    var loadingLogTaskIds by loadingLogTaskIdsState
    val stoppingTaskIdsState = remember { mutableStateOf<Set<String>>(emptySet()) }
    var stoppingTaskIds by stoppingTaskIdsState
    val copiedTaskIdState = remember { mutableStateOf<String?>(null) }
    var copiedTaskId by copiedTaskIdState
    val confirmBeforeStop by prefs.confirmBeforeStopFlow.collectAsState()
    val pendingStopTaskState = remember { mutableStateOf<GlobalBackgroundTaskItem?>(null) }
    var pendingStopTask by pendingStopTaskState
    val pendingStopAllTasksState = remember { mutableStateOf<List<GlobalBackgroundTaskItem>?>(null) }
    var pendingStopAllTasks by pendingStopAllTasksState

    fun applyDemoData() {
        mcpServers = listOf(
            McpServerState(
                spec = McpServerSpec(serverName = "ifind", command = "python3 -m ifind_mcp.server run"),
                status = "MCP_SERVER_STATUS_READY",
                tools = listOf(
                    McpToolDefinition(
                        name = "get_realtime_quotation",
                        description = "查询证券实时行情、最新价、涨跌幅、盘口及资金流".loc,
                        serverName = "ifind",
                        jsonSchemaString = "{\"properties\":{\"codes\":{\"type\":\"string\",\"description\":\"证券代码，如 600519.SH\"}},\"required\":[\"codes\"]}".loc
                    ),
                    McpToolDefinition(
                        name = "get_history_quotation",
                        description = "查询历史K线行情与序列数据".loc,
                        serverName = "ifind",
                        jsonSchemaString = "{\"properties\":{\"codes\":{\"type\":\"string\"},\"period\":{\"type\":\"string\",\"default\":\"D\"}},\"required\":[\"codes\"]}"
                    )
                ),
                serverInfo = McpServerInfoDetail(name = "ifind-mcp", version = "4.0.0"),
                instructions = "iFinD 金融数据终端服务接口".loc
            ),
            McpServerState(
                spec = McpServerSpec(serverName = "weather", command = "uv run weather-server"),
                status = "MCP_SERVER_STATUS_READY",
                tools = listOf(
                    McpToolDefinition(
                        name = "get_current_weather",
                        description = "获取指定城市的当前实时天气情况".loc,
                        serverName = "weather",
                        jsonSchemaString = "{\"properties\":{\"city\":{\"type\":\"string\",\"description\":\"城市名称\"}},\"required\":[\"city\"]}".loc
                    )
                ),
                serverInfo = McpServerInfoDetail(name = "weather-service", version = "1.2.0"),
                instructions = "全球实时与未来天气查询".loc
            ),
            McpServerState(
                spec = McpServerSpec(serverName = "message_hub", command = "node message_hub.js"),
                status = "MCP_SERVER_STATUS_READY",
                tools = listOf(
                    McpToolDefinition(
                        name = "send_message",
                        description = "统一向微信或元宝渠道发送通知与长图".loc,
                        serverName = "message_hub",
                        jsonSchemaString = "{\"properties\":{\"target\":{\"type\":\"string\"},\"text\":{\"type\":\"string\"}},\"required\":[\"target\",\"text\"]}"
                    )
                ),
                serverInfo = McpServerInfoDetail(name = "message-hub", version = "2.1.0"),
                instructions = "统一消息与多端通信路由".loc
            )
        )
        skills = listOf(
            SkillInfo(name = "chart-generator", description = "自动化图表生成与多维度可视化分析".loc, path = "builtin/skills/chart-generator/SKILL.md", content = "# Chart Generator\n自动根据输入数据渲染交互图表".loc),
            SkillInfo(name = "sql-inspector", description = "SQL 查询调优与执行计划诊断".loc, path = "builtin/skills/sql-inspector/SKILL.md", content = "# SQL Inspector\n分析 SQL 慢查询并提出索引优化方案".loc),
            SkillInfo(name = "jiuge-market-analysis", description = "首席宏观研判与市场逻辑观点体系".loc, path = "config/skills/jiuge-market-analysis/SKILL.md", content = "# Jiuge Market Analysis\n宏观与大宗商品核心驱动逻辑".loc)
        )
    }

    fun applyPluginsResponse(resp: CascadePluginsResponse) {
        plugins = resp.plugins
        pluginUpdates = resp.updates
        pluginProviders = resp.providers
        pluginPermissionGrants = resp.permissionGrants
        val scopeKey = if (isDemoMode) "demo" else apiClient.currentBaseUrl.orEmpty()
        entrypointStore.updateFromResponse(resp, scopeKey = scopeKey)
        if (entrypointStore !== PluginUIEntrypointStore.shared) {
            PluginUIEntrypointStore.shared.updateFromResponse(resp, scopeKey = scopeKey)
        }
        if (resp.marketplaceDisabled) {
            marketplaceDisabledReason = "管理员策略已禁用官方插件市场".loc
            marketplaceDisabledFromPlugins = true
            marketplaceItems = emptyList()
            marketplaceError = null
        } else if (marketplaceDisabledFromPlugins) {
            marketplaceDisabledReason = null
            marketplaceDisabledFromPlugins = false
        }
    }

    fun loadData() {
        scope.launch {
            isLoading = true
            errorMessage = null
            try {
                if (isDemoMode) {
                    entrypointStore.refresh(apiClient, isDemoMode = true)
                    if (entrypointStore !== PluginUIEntrypointStore.shared) {
                        PluginUIEntrypointStore.shared.refresh(apiClient, isDemoMode = true)
                    }
                }
                val tasksDeferred = async { apiClient.fetchGlobalBackgroundTasks() }
                val mcpDeferred = async { apiClient.fetchMcpServerStates() }
                val scopedCid = currentConversationId?.trim()?.takeIf {
                    it.isNotEmpty() && !it.startsWith("local_draft_") && !it.startsWith("draft_")
                }
                val skillsDeferred = async { apiClient.fetchAllSkills(cascadeId = scopedCid) }
                val pluginsDeferred = async { apiClient.fetchPluginsCatalog() }
                val automationsDeferred = async { apiClient.fetchAutomationsData() }
                val memoriesDeferred = async { apiClient.fetchMemories() }

                var latestTasks = backgroundTasks
                tasksDeferred.await().onSuccess {
                    latestTasks = it
                    backgroundTasks = it
                    onTasksChanged?.invoke(it)
                }
                scope.launch {
                    isLoadingDevPreviewPorts = true
                    try {
                        val extras = DevPreviewUrlHelper.extractPorts(latestTasks.map { "${it.commandLine} ${it.toolSummary.orEmpty()}" })
                        apiClient.fetchDevPreviewPorts(extraPorts = extras, refresh = true).onSuccess { res ->
                            devPreviewPorts = res.ports
                        }
                    } finally {
                        isLoadingDevPreviewPorts = false
                    }
                }
                pluginsDeferred.await().onSuccess {
                    applyPluginsResponse(it)
                }
                automationsDeferred.await().onSuccess {
                    automations = it.automations
                    automationEvents = it.events
                }
                memoriesDeferred.await().onSuccess {
                    memories = it
                }
                val mcpRes = mcpDeferred.await()
                val skillsRes = skillsDeferred.await()

                mcpRes.onSuccess {
                    mcpServers = it
                    prefs.saveCachedMcpServers(it)
                }
                skillsRes.onSuccess {
                    skills = it
                    if (scopedCid == null) {
                        prefs.saveCachedSkills(it)
                    }
                }
                if (mcpRes.isFailure && skillsRes.isFailure && mcpServers.isEmpty() && skills.isEmpty()) {
                    applyDemoData()
                }
            } catch (_: Exception) {
                if (mcpServers.isEmpty() && skills.isEmpty()) {
                    applyDemoData()
                }
            } finally {
                isLoading = false
            }
        }
    }

    fun fetchTaskLog(task: GlobalBackgroundTaskItem) {
        scope.launch {
            loadingLogTaskIds = loadingLogTaskIds + task.uniqueId
            apiClient.fetchBackgroundTaskLog(
                conversationId = task.conversationId,
                taskId = task.taskId,
                logUri = task.logUri
            ).onSuccess { resp ->
                taskLogs = taskLogs + (task.uniqueId to resp.content)
            }
            loadingLogTaskIds = loadingLogTaskIds - task.uniqueId
        }
    }

    fun stopSingleTask(task: GlobalBackgroundTaskItem) {
        scope.launch {
            stoppingTaskIds = stoppingTaskIds + task.uniqueId
            apiClient.stopTask(task.conversationId, task.taskId, task.stepIndex)
            stoppingTaskIds = stoppingTaskIds - task.uniqueId
            val updated = backgroundTasks.filterNot { it.uniqueId == task.uniqueId }
            backgroundTasks = updated
            onTasksChanged?.invoke(updated)
            apiClient.fetchGlobalBackgroundTasks().onSuccess {
                backgroundTasks = it
                onTasksChanged?.invoke(it)
            }
        }
    }

    fun stopAllTasks(tasks: List<GlobalBackgroundTaskItem>) {
        scope.launch {
            stoppingTaskIds = stoppingTaskIds + tasks.map { it.uniqueId }
            for (t in tasks) {
                apiClient.stopTask(t.conversationId, t.taskId, t.stepIndex)
            }
            stoppingTaskIds = emptySet()
            backgroundTasks = emptyList()
            onTasksChanged?.invoke(emptyList())
            apiClient.fetchGlobalBackgroundTasks().onSuccess {
                backgroundTasks = it
                onTasksChanged?.invoke(it)
            }
        }
    }

    fun handleMarketplaceFailure(err: Throwable) {
        when (val classified = MarketplaceErrorClassifier.classify(err)) {
            is MarketplaceFailureResult.PolicyDisabled -> {
                marketplaceDisabledReason = classified.reason
                marketplaceDisabledFromPlugins = false
                marketplaceItems = emptyList()
                marketplaceError = null
            }
            is MarketplaceFailureResult.LoadError -> {
                marketplaceError = classified.message
            }
        }
    }

    suspend fun loadMarketplace(query: String, clearDisabledState: Boolean = false) {
        val trimmedQuery = query.trim()
        if (apiClient.currentBaseUrl.isNullOrBlank() && !isDemoMode) {
            hasLoadedMarketplace = true
            lastMarketplaceQuery = trimmedQuery
            marketplaceItems = emptyList()
            marketplaceError = "未连接网关".loc
            return
        }
        val reqSeq = marketplaceRequestSeq.incrementAndGet()
        if (clearDisabledState) {
            marketplaceDisabledReason = null
            marketplaceDisabledFromPlugins = false
        }
        isLoadingMarketplace = true
        marketplaceError = null
        try {
            val res = if (trimmedQuery.isEmpty()) {
                apiClient.fetchMarketplaceFeatured()
            } else {
                apiClient.searchMarketplace(trimmedQuery)
            }
            if (reqSeq != marketplaceRequestSeq.get()) return
            res.onSuccess { resp ->
                if (MarketplaceErrorClassifier.isPolicyResponse(resp)) {
                    marketplaceDisabledReason = resp.error?.takeIf { it.isNotBlank() }
                        ?: "管理员策略已禁用官方插件市场".loc
                    marketplaceDisabledFromPlugins = false
                    marketplaceItems = emptyList()
                    marketplaceError = null
                } else if (!resp.ok && !resp.error.isNullOrBlank() && resp.items.isEmpty()) {
                    handleMarketplaceFailure(RuntimeException(resp.error))
                } else {
                    marketplaceItems = resp.items
                    marketplaceError = null
                }
                lastMarketplaceQuery = trimmedQuery
                hasLoadedMarketplace = true
            }.onFailure { err ->
                if (err is CancellationException) throw err
                if (reqSeq != marketplaceRequestSeq.get()) return@onFailure
                handleMarketplaceFailure(err)
                lastMarketplaceQuery = trimmedQuery
                hasLoadedMarketplace = true
            }
        } finally {
            if (reqSeq == marketplaceRequestSeq.get()) {
                isLoadingMarketplace = false
            }
        }
    }

    LaunchedEffect(Unit) {
        loadData()
    }

    LaunchedEffect(selectedTab) {
        if (selectedTab == McpSkillsTab.TASKS) {
            isLoadingDevPreviewPorts = true
            try {
                val extras = DevPreviewUrlHelper.extractPorts(backgroundTasks.map { "${it.commandLine} ${it.toolSummary.orEmpty()}" })
                apiClient.fetchDevPreviewPorts(extraPorts = extras, refresh = false).onSuccess { res ->
                    devPreviewPorts = res.ports
                }
            } finally {
                isLoadingDevPreviewPorts = false
            }
        }
    }

    LaunchedEffect(selectedTab, searchText) {
        if (selectedTab != McpSkillsTab.PLUGINS) return@LaunchedEffect
        if (marketplaceDisabledReason != null) return@LaunchedEffect
        val q = searchText.trim()
        if (hasLoadedMarketplace && lastMarketplaceQuery == q) return@LaunchedEffect
        if (hasLoadedMarketplace) {
            delay(280)
        }
        loadMarketplace(q, clearDisabledState = false)
    }

    val sheetHost = McpSkillsSheetHost(
        colors = colors,
        context = context,
        haptic = haptic,
        scope = scope,
        prefs = prefs,
        apiClient = apiClient,
        currentConversationId = currentConversationId,
        rootConversationId = rootConversationId,
        hasActiveSwarm = hasActiveSwarm,
        swarmBrief = swarmBrief,
        isSwarmBannerVisible = isSwarmBannerVisible,
        confirmBeforeStop = confirmBeforeStop,
        onDismiss = onDismiss,
        onSelectConversation = onSelectConversation,
        onTasksChanged = onTasksChanged,
        onOpenSwarm = onOpenSwarm,
        onToggleSwarmBanner = onToggleSwarmBanner,
        onOpenSidecarPanel = { launch -> activeSidecarLaunch = launch },
        onOpenGlobalMcpApp = { entrypoint -> activeGlobalMcpApp = entrypoint },
        globalUiEntrypoints = globalUiEntrypoints,
        refreshDevPreviewAction = {
            scope.launch {
                isLoadingDevPreviewPorts = true
                try {
                    val extras = DevPreviewUrlHelper.extractPorts(backgroundTasks.map { "${it.commandLine} ${it.toolSummary.orEmpty()}" })
                    apiClient.fetchDevPreviewPorts(extraPorts = extras, refresh = true).onSuccess { devPreviewPorts = it.ports }
                } finally {
                    isLoadingDevPreviewPorts = false
                }
            }
        },
        onCreateAutomationWithPrompt = onCreateAutomationWithPrompt,
        loadDataAction = ::loadData,
        fetchTaskLogAction = ::fetchTaskLog,
        stopSingleTaskAction = ::stopSingleTask,
        stopAllTasksAction = ::stopAllTasks,
        handleMarketplaceFailureAction = ::handleMarketplaceFailure,
        applyPluginsResponseAction = ::applyPluginsResponse,
        loadMarketplaceAction = { q, clearDisabled ->
            scope.launch { loadMarketplace(q, clearDisabledState = clearDisabled) }
        },
        selectedTabState = selectedTabState,
        searchTextState = searchTextState,
        isLoadingState = isLoadingState,
        errorMessageState = errorMessageState,
        mcpServersState = mcpServersState,
        skillsState = skillsState,
        pluginsState = pluginsState,
        pluginUpdatesState = pluginUpdatesState,
        pluginProvidersState = pluginProvidersState,
        pluginPermissionGrantsState = pluginPermissionGrantsState,
        revokingGrantKeys = revokingGrantKeys,
        upgradingPluginIds = upgradingPluginIds,
        dismissingUpdateIds = dismissingUpdateIds,
        automationsState = automationsState,
        automationEventsState = automationEventsState,
        backgroundTasksState = backgroundTasksState,
        expandedServersState = expandedServersState,
        expandedToolsState = expandedToolsState,
        viewingSkillState = viewingSkillState,
        installingPluginIds = installingPluginIds,
        managingAutomationNames = managingAutomationNames,
        memoriesState = memoriesState,
        showMemoriesPanelState = showMemoriesPanelState,
        editingMemoryState = editingMemoryState,
        pendingDeleteMemoryState = pendingDeleteMemoryState,
        showNewAutomationDialogState = showNewAutomationDialogState,
        selectedAutomationIdState = selectedAutomationIdState,
        selectedAutomationOpenPromptState = selectedAutomationOpenPromptState,
        pendingDeleteAutomationState = pendingDeleteAutomationState,
        automationActionErrorState = automationActionErrorState,
        isRefreshingMcpState = isRefreshingMcpState,
        marketplaceItemsState = marketplaceItemsState,
        isLoadingMarketplaceState = isLoadingMarketplaceState,
        hasLoadedMarketplaceState = hasLoadedMarketplaceState,
        lastMarketplaceQueryState = lastMarketplaceQueryState,
        marketplaceDisabledReasonState = marketplaceDisabledReasonState,
        marketplaceErrorState = marketplaceErrorState,
        pendingUninstallPluginState = pendingUninstallPluginState,
        oauthDialogTitleState = oauthDialogTitleState,
        oauthDialogResponseState = oauthDialogResponseState,
        oauthDialogMcpServerState = oauthDialogMcpServerState,
        expandedLogTaskIdsState = expandedLogTaskIdsState,
        taskLogsState = taskLogsState,
        loadingLogTaskIdsState = loadingLogTaskIdsState,
        stoppingTaskIdsState = stoppingTaskIdsState,
        copiedTaskIdState = copiedTaskIdState,
        pendingStopTaskState = pendingStopTaskState,
        pendingStopAllTasksState = pendingStopAllTasksState,
        devPreviewPortsState = devPreviewPortsState,
        isLoadingDevPreviewPortsState = isLoadingDevPreviewPortsState,
        manualPreviewPortInputState = manualPreviewPortInputState,
    )

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        sheetMaxWidth = Dp.Unspecified,
        containerColor = Color.Transparent,
        shape = RectangleShape,
        tonalElevation = 0.dp,
        dragHandle = null,
        contentWindowInsets = { WindowInsets(0, 0, 0, 0) },
        modifier = modifier
            .fillMaxWidth()
            .fillMaxHeight()
    ) {
        TallSheetBody(containerColor = colors.background, onDismiss = onDismiss) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .fillMaxHeight()
            ) {
                // Floating grab handle hinting pull-down dismissal (matching iOS Capsule 38x5 / NewConversationSheet)
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(top = 10.dp, bottom = 18.dp),
                    contentAlignment = Alignment.Center
                ) {
                    Box(
                        modifier = Modifier
                            .size(width = 38.dp, height = 5.dp)
                            .clip(CircleShape)
                            .background(colors.textMuted.copy(alpha = 0.35f))
                    )
                }

                // Header title: Centered, no icon, aligned with NewConversationSheet
                Text(
                    text = "工具与任务看板".loc,
                    fontSize = 18.sp,
                    fontWeight = FontWeight.Bold,
                    color = colors.textPrimary,
                    textAlign = TextAlign.Center,
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(bottom = 12.dp)
                )

                HorizontalDivider(thickness = 0.5.dp, color = colors.border)

                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .weight(1f)
                        .padding(horizontal = 16.dp)
                        .padding(top = 12.dp)
                ) {

            // Compact 5-Tab Row (avoids Material3 Tab's 16dp horizontal padding clipping EN/JA labels)
            ProvideCappedFontScale(maxFontScale = 1.3f) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(bottom = 8.dp)
                    .clip(RoundedCornerShape(8.dp))
                    .background(colors.surface),
                verticalAlignment = Alignment.CenterVertically
            ) {
                McpSkillsTab.entries.forEach { tab ->
                    val isSelected = selectedTab == tab
                    val tabText = if (tab == McpSkillsTab.TASKS && backgroundTasks.isNotEmpty()) {
                        "${tab.label}(${backgroundTasks.size})"
                    } else {
                        tab.label
                    }
                    Column(
                        modifier = Modifier
                            .weight(tabText.length.coerceIn(4, 12).toFloat())
                            .clickable {
                                haptic.light()
                                selectedTab = tab
                            },
                        horizontalAlignment = Alignment.CenterHorizontally
                    ) {
                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .heightIn(min = 42.dp)
                                .padding(horizontal = 3.dp, vertical = 6.dp),
                            contentAlignment = Alignment.Center
                        ) {
                            Text(
                                text = tabText,
                                color = if (isSelected) colors.accentIndigo else colors.textSecondary,
                                fontWeight = if (isSelected) FontWeight.Bold else FontWeight.Normal,
                                fontSize = 11.5.sp,
                                maxLines = 1,
                                softWrap = false,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .height(2.5.dp)
                                .background(if (isSelected) colors.accentIndigo else Color.Transparent)
                        )
                    }
                }
            }
            }

            // Content Area with Bottom Floating Search Bar
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .weight(1f)
            ) {
                // Content List
            if (isLoading && mcpServers.isEmpty() && skills.isEmpty()) {
                Box(
                    modifier = Modifier.fillMaxSize(),
                    contentAlignment = Alignment.Center
                ) {
                    CircularProgressIndicator(
                        color = colors.accentIndigo,
                        modifier = Modifier.size(32.dp)
                    )
                }
            } else if (selectedTab == McpSkillsTab.MCP) {
                McpSkillsMcpTabContent(sheetHost)
            } else if (selectedTab == McpSkillsTab.SKILLS) {
                McpSkillsSkillsTabContent(sheetHost)
            } else if (selectedTab == McpSkillsTab.PLUGINS) {
                McpSkillsPluginsTabContent(sheetHost)
            } else if (selectedTab == McpSkillsTab.AUTOMATIONS) {
                McpSkillsAutomationsTabContent(sheetHost)
            } else {
                McpSkillsTasksTabContent(sheetHost)
            }

            // iOS-Style Floating Bottom Search Bar
            Box(
                modifier = Modifier
                    .align(Alignment.BottomCenter)
                    .fillMaxWidth()
                    .windowInsetsPadding(WindowInsets.navigationBars.union(WindowInsets.ime))
                    .padding(bottom = 12.dp)
                    .shadow(
                        elevation = 6.dp,
                        shape = RoundedCornerShape(26.dp),
                        spotColor = Color.Black.copy(alpha = 0.2f)
                    )
                    .clip(RoundedCornerShape(26.dp))
                    .background(colors.surface)
                    .border(0.8.dp, colors.border, RoundedCornerShape(26.dp))
                    .padding(horizontal = 16.dp, vertical = 11.dp)
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Icon(
                        imageVector = Icons.Default.Search,
                        contentDescription = "搜索".loc,
                        tint = colors.textSecondary,
                        modifier = Modifier.size(18.dp)
                    )
                    BasicTextField(
                        value = searchText,
                        onValueChange = { searchText = it },
                        singleLine = true,
                        textStyle = TextStyle(
                            color = colors.textPrimary,
                            fontSize = 14.5.sp
                        ),
                        cursorBrush = SolidColor(colors.accentIndigo),
                        decorationBox = { innerTextField ->
                            if (searchText.isEmpty()) {
                                Text(
                                    text = when (selectedTab) {
                                        McpSkillsTab.MCP -> "搜索 MCP 服务或工具名称".loc
                                        McpSkillsTab.SKILLS -> "搜索技能名称或描述".loc
                                        McpSkillsTab.PLUGINS -> "搜索插件名称或描述".loc
                                        McpSkillsTab.AUTOMATIONS -> "搜索定时任务或表达式".loc
                                        McpSkillsTab.TASKS -> "搜索命令、会话标题或工作区".loc
                                    },
                                    color = colors.textMuted,
                                    fontSize = 14.5.sp,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                            innerTextField()
                        },
                        modifier = Modifier.weight(1f)
                    )
                    if (searchText.isNotEmpty()) {
                        Icon(
                            imageVector = Icons.Default.Close,
                            contentDescription = "清除".loc,
                            tint = colors.textMuted,
                            modifier = Modifier
                                .size(18.dp)
                                .clip(CircleShape)
                                .clickable { searchText = "" }
                        )
                    }
                }
            }
        } // Close Content Area Box
        }
    }
}
}

    sheetHost.McpSkillsSheetDialogs()
    activeSidecarLaunch?.let { launch ->
        SidecarBrowserDialog(
            launch = launch,
            apiClient = apiClient,
            onDismiss = {
                val shouldRefreshDevPreview = launch.isDevPreview
                activeSidecarLaunch = null
                if (shouldRefreshDevPreview) {
                    sheetHost.refreshDevPreviewAction?.invoke()
                }
            },
            onAddElementQuote = onAddElementQuote?.let { cb ->
                { snippet ->
                    activeSidecarLaunch = null
                    onDismiss()
                    cb(snippet)
                }
            }
        )
    }
    activeGlobalMcpApp?.let { entrypoint ->
        GlobalMcpAppSheet(
            entrypoint = entrypoint,
            apiClient = apiClient,
            isDemoMode = isDemoMode,
            onDismiss = { activeGlobalMcpApp = null }
        )
    }
}
