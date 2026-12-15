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
import com.antigravity.mobile.data.service.upsertMemory
import kotlinx.coroutines.delay
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.ProvideCappedFontScale
import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.async
import kotlinx.coroutines.launch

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
    hasActiveSwarm: Boolean = false,
    onSelectConversation: ((cascadeId: String, title: String) -> Unit)? = null,
    onTasksChanged: ((List<GlobalBackgroundTaskItem>) -> Unit)? = null,
    onOpenSwarm: (() -> Unit)? = null,
    onCreateAutomationWithPrompt: (() -> Unit)? = null,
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

    var selectedTab by remember(initialTab) { mutableStateOf(initialTab) }
    var searchText by remember { mutableStateOf("") }
    var isLoading by remember { mutableStateOf(false) }
    var errorMessage by remember { mutableStateOf<String?>(null) }

    var mcpServers by remember { mutableStateOf(prefs.loadCachedMcpServers()) }
    var skills by remember { mutableStateOf(prefs.loadCachedSkills()) }
    var plugins by remember { mutableStateOf<List<CascadePluginItem>>(emptyList()) }
    var pluginUpdates by remember { mutableStateOf<List<PluginUpdateItem>>(emptyList()) }
    var pluginProviders by remember { mutableStateOf<List<PluginAuthProviderItem>>(emptyList()) }
    var pluginPermissionGrants by remember { mutableStateOf<List<PluginPermissionGrantItem>>(emptyList()) }
    val revokingGrantKeys = remember { mutableStateListOf<String>() }
    val upgradingPluginIds = remember { mutableStateListOf<String>() }
    val dismissingUpdateIds = remember { mutableStateListOf<String>() }
    var automations by remember { mutableStateOf<List<AutomationSidecarItem>>(emptyList()) }
    var automationEvents by remember { mutableStateOf<List<AutomationEventItem>>(emptyList()) }
    var backgroundTasks by remember { mutableStateOf<List<GlobalBackgroundTaskItem>>(emptyList()) }
    var expandedServers by remember { mutableStateOf<Set<String>>(emptySet()) }
    var expandedTools by remember { mutableStateOf<Set<String>>(emptySet()) }
    var viewingSkill by remember { mutableStateOf<SkillInfo?>(null) }
    val installingPluginIds = remember { mutableStateListOf<String>() }
    val managingAutomationNames = remember { mutableStateListOf<String>() }

    // Phase 3: Memories CRUD, Automation Create dialog, MCP refresh state
    var memories by remember { mutableStateOf<List<MemoryRuleItem>>(emptyList()) }
    var showMemoriesPanel by remember { mutableStateOf(false) }
    var editingMemory by remember { mutableStateOf<MemoryRuleItem?>(null) }
    var pendingDeleteMemory by remember { mutableStateOf<MemoryRuleItem?>(null) }
    var showNewAutomationDialog by remember { mutableStateOf(false) }
    var selectedAutomationId by remember { mutableStateOf<String?>(null) }
    var selectedAutomationOpenPrompt by remember { mutableStateOf(false) }
    var pendingDeleteAutomation by remember { mutableStateOf<AutomationSidecarItem?>(null) }
    var automationActionError by remember { mutableStateOf<String?>(null) }
    var isRefreshingMcp by remember { mutableStateOf(false) }

    // Phase 4: Marketplace, Plugin Uninstall, Plugin & MCP OAuth Hybrid Closure
    var marketplaceItems by remember { mutableStateOf<List<MarketplaceItem>>(emptyList()) }
    var isLoadingMarketplace by remember { mutableStateOf(false) }
    var marketplaceDisabledReason by remember { mutableStateOf<String?>(null) }
    var marketplaceError by remember { mutableStateOf<String?>(null) }
    var pendingUninstallPlugin by remember { mutableStateOf<CascadePluginItem?>(null) }
    var oauthDialogTitle by remember { mutableStateOf("") }
    var oauthDialogResponse by remember { mutableStateOf<OAuthStartResponse?>(null) }
    var oauthDialogMcpServer by remember { mutableStateOf<String?>(null) }

    var expandedLogTaskIds by remember { mutableStateOf<Set<String>>(emptySet()) }
    var taskLogs by remember { mutableStateOf<Map<String, String>>(emptyMap()) }
    var loadingLogTaskIds by remember { mutableStateOf<Set<String>>(emptySet()) }
    var stoppingTaskIds by remember { mutableStateOf<Set<String>>(emptySet()) }
    var copiedTaskId by remember { mutableStateOf<String?>(null) }
    val confirmBeforeStop by prefs.confirmBeforeStopFlow.collectAsState()
    var pendingStopTask by remember { mutableStateOf<GlobalBackgroundTaskItem?>(null) }
    var pendingStopAllTasks by remember { mutableStateOf<List<GlobalBackgroundTaskItem>?>(null) }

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

    fun loadData() {
        scope.launch {
            isLoading = true
            errorMessage = null
            try {
                val tasksDeferred = async { apiClient.fetchGlobalBackgroundTasks() }
                val mcpDeferred = async { apiClient.fetchMcpServerStates() }
                val skillsDeferred = async { apiClient.fetchAllSkills() }
                val pluginsDeferred = async { apiClient.fetchPluginsCatalog() }
                val automationsDeferred = async { apiClient.fetchAutomationsData() }
                val memoriesDeferred = async { apiClient.fetchMemories() }

                tasksDeferred.await().onSuccess {
                    backgroundTasks = it
                    onTasksChanged?.invoke(it)
                }
                pluginsDeferred.await().onSuccess {
                    plugins = it.plugins
                    pluginUpdates = it.updates
                    pluginProviders = it.providers
                    pluginPermissionGrants = it.permissionGrants
                    if (it.marketplaceDisabled) {
                        marketplaceDisabledReason = "该组织管理员已禁用插件市场".loc
                        marketplaceItems = emptyList()
                    } else if (marketplaceDisabledReason != null) {
                        marketplaceDisabledReason = null
                    }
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
                    prefs.saveCachedSkills(it)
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
        val msg = err.message.orEmpty()
        if (msg.contains("MARKETPLACE_DISABLED_BY_ADMIN", ignoreCase = true) ||
            msg.contains("403") ||
            msg.contains("组织管理员已禁用")
        ) {
            marketplaceDisabledReason = "该组织管理员已禁用插件市场".loc
            marketplaceItems = emptyList()
            marketplaceError = null
        } else {
            marketplaceError = msg.ifBlank { "加载插件市场失败".loc }
        }
    }

    LaunchedEffect(Unit) {
        loadData()
        if (marketplaceDisabledReason == null) {
            isLoadingMarketplace = true
            apiClient.fetchMarketplaceFeatured()
                .onSuccess { resp ->
                    if (resp.marketplaceDisabled || resp.code == "MARKETPLACE_DISABLED_BY_ADMIN") {
                        marketplaceDisabledReason = resp.error?.takeIf { it.isNotBlank() } ?: "该组织管理员已禁用插件市场".loc
                        marketplaceItems = emptyList()
                        marketplaceError = null
                    } else {
                        marketplaceItems = resp.items
                        marketplaceError = null
                    }
                }
                .onFailure { handleMarketplaceFailure(it) }
            isLoadingMarketplace = false
        }
    }

    LaunchedEffect(selectedTab, searchText) {
        if (selectedTab != McpSkillsTab.PLUGINS) return@LaunchedEffect
        if (marketplaceDisabledReason != null) return@LaunchedEffect
        val q = searchText.trim()
        delay(280)
        isLoadingMarketplace = true
        val res = if (q.isEmpty()) apiClient.fetchMarketplaceFeatured() else apiClient.searchMarketplace(q)
        res.onSuccess { resp ->
            if (resp.marketplaceDisabled || resp.code == "MARKETPLACE_DISABLED_BY_ADMIN") {
                marketplaceDisabledReason = resp.error?.takeIf { it.isNotBlank() } ?: "该组织管理员已禁用插件市场".loc
                marketplaceItems = emptyList()
                marketplaceError = null
            } else {
                marketplaceItems = resp.items
                marketplaceError = null
            }
        }.onFailure { handleMarketplaceFailure(it) }
        isLoadingMarketplace = false
    }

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
                // MCP Tab
                val query = searchText.trim().lowercase()
                val filteredServers = remember(mcpServers, query) {
                    if (query.isEmpty()) mcpServers
                    else mcpServers.filter { s ->
                        s.spec.serverName.lowercase().contains(query) ||
                        (s.spec.pluginName?.lowercase()?.contains(query) == true) ||
                        (s.spec.serverUrl?.lowercase()?.contains(query) == true) ||
                        (s.primaryErrorText?.lowercase()?.contains(query) == true) ||
                        (s.serverInfo?.name?.lowercase()?.contains(query) == true) ||
                        (s.instructions?.lowercase()?.contains(query) == true) ||
                        (s.tools?.any { t ->
                            t.name.lowercase().contains(query) ||
                            (t.description?.lowercase()?.contains(query) == true)
                        } == true)
                    }
                }

                if (filteredServers.isEmpty()) {
                    Column(
                        modifier = Modifier.fillMaxSize(),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.Center
                    ) {
                        Text(
                            text = "未找到匹配的 MCP 服务或工具".loc,
                            fontSize = 14.sp,
                            color = colors.textSecondary
                        )
                        Spacer(Modifier.height(10.dp))
                        OutlinedButton(
                            onClick = {
                                scope.launch {
                                    isRefreshingMcp = true
                                    apiClient.refreshMcpServers()
                                    loadData()
                                    isRefreshingMcp = false
                                }
                            },
                            enabled = !isRefreshingMcp
                        ) {
                            Text(if (isRefreshingMcp) "正在刷新...".loc else "刷新 MCP 状态".loc, fontSize = 13.sp)
                        }
                    }
                } else {
                    LazyColumn(
                        modifier = Modifier.fillMaxSize(),
                        verticalArrangement = Arrangement.spacedBy(10.dp),
                        contentPadding = PaddingValues(top = 4.dp, bottom = 84.dp)
                    ) {
                        item(key = "mcp_refresh_bar") {
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Text(
                                    text = "已配置 %d 个服务".loc(filteredServers.size),
                                    fontSize = 12.sp,
                                    color = colors.textMuted
                                )
                                TextButton(
                                    enabled = !isRefreshingMcp,
                                    onClick = {
                                        scope.launch {
                                            isRefreshingMcp = true
                                            apiClient.refreshMcpServers()
                                            loadData()
                                            isRefreshingMcp = false
                                        }
                                    },
                                    contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp)
                                ) {
                                    Text(if (isRefreshingMcp) "刷新中...".loc else "↻ 刷新 MCP".loc, fontSize = 12.sp, color = colors.accentIndigo)
                                }
                            }
                        }
                        items(filteredServers, key = { it.spec.serverName }) { server ->
                            McpServerCard(
                                server = server,
                                isExpanded = expandedServers.contains(server.spec.serverName) || query.isNotEmpty(),
                                onToggleExpand = {
                                    haptic.light()
                                    expandedServers = if (expandedServers.contains(server.spec.serverName)) {
                                        expandedServers - server.spec.serverName
                                    } else {
                                        expandedServers + server.spec.serverName
                                    }
                                },
                                expandedTools = expandedTools,
                                onToggleTool = { toolId ->
                                    haptic.light()
                                    expandedTools = if (expandedTools.contains(toolId)) {
                                        expandedTools - toolId
                                    } else {
                                        expandedTools + toolId
                                    }
                                },
                                onToggleEnabled = { enabled ->
                                    haptic.light()
                                    scope.launch {
                                        apiClient.toggleMcpServer(server.spec.serverName, enabled)
                                            .onFailure { err ->
                                                Toast.makeText(context, err.message ?: "切换 MCP 失败".loc, Toast.LENGTH_SHORT).show()
                                            }
                                        loadData()
                                    }
                                },
                                onOpenPluginsTab = {
                                    haptic.light()
                                    selectedTab = McpSkillsTab.PLUGINS
                                },
                                onStartOAuth = {
                                    scope.launch {
                                        apiClient.startMcpOAuthSignIn(server.spec.serverName)
                                            .onSuccess { resp ->
                                                if (!resp.authUrl.isNullOrBlank()) {
                                                    oauthDialogTitle = "MCP OAuth · ${server.spec.serverName}"
                                                    oauthDialogMcpServer = server.spec.serverName
                                                    oauthDialogResponse = resp
                                                } else {
                                                    Toast.makeText(context, resp.error ?: "服务器未返回授权链接，请稍后重试".loc, Toast.LENGTH_SHORT).show()
                                                }
                                            }
                                            .onFailure {
                                                Toast.makeText(context, it.message ?: "发起 OAuth 失败".loc, Toast.LENGTH_SHORT).show()
                                            }
                                    }
                                },
                                onDisconnectOAuth = {
                                    scope.launch {
                                        apiClient.disconnectMcpOAuth(server.spec.serverName).onSuccess {
                                            Toast.makeText(context, "已断开 MCP OAuth 认证".loc, Toast.LENGTH_SHORT).show()
                                            loadData()
                                        }
                                    }
                                }
                            )
                        }
                    }
                }
            } else if (selectedTab == McpSkillsTab.SKILLS) {
                // Skills Tab + embedded Agent Memories accordion
                val query = searchText.trim().lowercase()
                val filteredSkills = remember(skills, query) {
                    if (query.isEmpty()) skills
                    else skills.filter { sk ->
                        sk.name.lowercase().contains(query) ||
                        (sk.description?.lowercase()?.contains(query) == true)
                    }
                }
                val filteredMemories = remember(memories, query) {
                    if (query.isEmpty()) memories
                    else memories.filter { m ->
                        m.title.lowercase().contains(query) || m.content.lowercase().contains(query)
                    }
                }

                LazyColumn(
                    modifier = Modifier.fillMaxSize(),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                    contentPadding = PaddingValues(top = 4.dp, bottom = 84.dp)
                ) {
                    item(key = "agent_memories_accordion") {
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(12.dp))
                                .background(colors.surface)
                                .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                                .padding(12.dp),
                            verticalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable { haptic.light(); showMemoriesPanel = !showMemoriesPanel },
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Text(
                                    text = "🧠 Agent 记忆库与规则 (%d)".loc(filteredMemories.size),
                                    fontSize = 14.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = colors.textPrimary,
                                    modifier = Modifier.weight(1f)
                                )
                                TextButton(
                                    onClick = { editingMemory = MemoryRuleItem(id = "", scope = "memory", title = "", content = "") },
                                    contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp)
                                ) {
                                    Text("+ 新增".loc, fontSize = 12.sp, color = colors.accentIndigo)
                                }
                                Icon(
                                    imageVector = if (showMemoriesPanel) Icons.Default.KeyboardArrowUp else Icons.Default.KeyboardArrowDown,
                                    contentDescription = null,
                                    tint = colors.textMuted,
                                    modifier = Modifier.size(18.dp)
                                )
                            }
                            if (showMemoriesPanel) {
                                if (filteredMemories.isEmpty()) {
                                    Text("暂无记忆或规则条目".loc, fontSize = 12.5.sp, color = colors.textMuted)
                                } else {
                                    filteredMemories.forEach { mem ->
                                        Row(
                                            modifier = Modifier
                                                .fillMaxWidth()
                                                .clip(RoundedCornerShape(8.dp))
                                                .background(colors.surfaceVariant.copy(alpha = 0.5f))
                                                .clickable { editingMemory = mem }
                                                .padding(horizontal = 10.dp, vertical = 8.dp),
                                            verticalAlignment = Alignment.CenterVertically
                                        ) {
                                            Column(modifier = Modifier.weight(1f)) {
                                                Text(
                                                    text = mem.title.ifBlank { mem.id },
                                                    fontSize = 13.sp,
                                                    fontWeight = FontWeight.Medium,
                                                    color = colors.textPrimary,
                                                    maxLines = 1,
                                                    overflow = TextOverflow.Ellipsis
                                                )
                                                Text(
                                                    text = mem.content,
                                                    fontSize = 11.5.sp,
                                                    color = colors.textSecondary,
                                                    maxLines = 2,
                                                    overflow = TextOverflow.Ellipsis
                                                )
                                            }
                                            if (!mem.readOnly) {
                                                IconButton(
                                                    onClick = { pendingDeleteMemory = mem },
                                                    modifier = Modifier.size(28.dp)
                                                ) {
                                                    Icon(Icons.Default.Delete, contentDescription = "删除记忆".loc, tint = Color(0xFFF44336), modifier = Modifier.size(16.dp))
                                                }
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }

                    if (filteredSkills.isEmpty()) {
                        item(key = "skills_empty") {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(vertical = 40.dp),
                                contentAlignment = Alignment.Center
                            ) {
                                Text(
                                    text = "未找到匹配的技能".loc,
                                    fontSize = 14.sp,
                                    color = colors.textSecondary
                                )
                            }
                        }
                    } else {
                        items(filteredSkills, key = { it.name }) { skill ->
                            SkillCard(
                                skill = skill,
                                onClick = {
                                    haptic.light()
                                    viewingSkill = skill
                                }
                            )
                        }
                    }
                }
            } else if (selectedTab == McpSkillsTab.PLUGINS) {
                // Plugins Tab
                val query = searchText.trim().lowercase()
                val filteredPlugins = remember(plugins, query) {
                    if (query.isEmpty()) plugins
                    else plugins.filter { p ->
                        p.name.lowercase().contains(query) ||
                        p.effectiveId.lowercase().contains(query) ||
                        p.description.lowercase().contains(query)
                    }
                }

                if (filteredPlugins.isEmpty() && pluginUpdates.isEmpty() && pluginProviders.isEmpty() && pluginPermissionGrants.isEmpty() && marketplaceItems.isEmpty() && marketplaceDisabledReason == null && marketplaceError == null) {
                    Box(
                        modifier = Modifier.fillMaxSize(),
                        contentAlignment = Alignment.Center
                    ) {
                        Text(
                            text = "暂无插件或未找到匹配项".loc,
                            fontSize = 14.sp,
                            color = colors.textSecondary
                        )
                    }
                } else {
                    LazyColumn(
                        modifier = Modifier.fillMaxSize(),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                        contentPadding = PaddingValues(top = 4.dp, bottom = 84.dp)
                    ) {
                        if (pluginUpdates.isNotEmpty()) {
                            item(key = "plugin_updates_header") {
                                Text(
                                    text = "可用插件更新 (%d)".loc(pluginUpdates.size),
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = colors.textSecondary,
                                    modifier = Modifier.padding(top = 2.dp, bottom = 2.dp)
                                )
                            }
                            itemsIndexed(pluginUpdates, key = { index, it -> "upd_${index}_${it.effectiveId}" }) { _, upd ->
                                val updId = upd.effectiveId
                                PluginUpdateCard(
                                    update = upd,
                                    isUpgrading = upgradingPluginIds.contains(updId),
                                    isDismissing = dismissingUpdateIds.contains(updId),
                                    onUpgrade = {
                                        scope.launch {
                                            upgradingPluginIds.add(updId)
                                            apiClient.installPlugin(upd.upgradeTargetId, null, autoResume = false, isUpgrade = true)
                                                .onSuccess {
                                                    PluginCardCatalogCache.invalidate()
                                                    Toast.makeText(context, "插件已更新".loc, Toast.LENGTH_SHORT).show()
                                                    apiClient.fetchPluginsCatalog().onSuccess {
                                                        plugins = it.plugins
                                                        pluginUpdates = it.updates
                                                        pluginProviders = it.providers
                                                        pluginPermissionGrants = it.permissionGrants
                                                    }.onFailure {
                                                        pluginUpdates = pluginUpdates.filterNot { it.effectiveId == updId }
                                                    }
                                                }
                                                .onFailure {
                                                    Toast.makeText(context, it.message ?: "更新失败".loc, Toast.LENGTH_SHORT).show()
                                                }
                                            upgradingPluginIds.remove(updId)
                                        }
                                    },
                                    onDismissUpdate = {
                                        scope.launch {
                                            dismissingUpdateIds.add(updId)
                                            apiClient.dismissPluginUpdates(listOf(updId))
                                                .onSuccess {
                                                    pluginUpdates = pluginUpdates.filterNot { it.effectiveId == updId }
                                                    Toast.makeText(context, "已忽略此更新".loc, Toast.LENGTH_SHORT).show()
                                                }
                                                .onFailure {
                                                    Toast.makeText(context, it.message ?: "操作失败".loc, Toast.LENGTH_SHORT).show()
                                                }
                                            dismissingUpdateIds.remove(updId)
                                        }
                                    }
                                )
                            }
                        }

                        if (pluginProviders.isNotEmpty()) {
                            item(key = "plugin_providers_header") {
                                Text(
                                    text = "插件账号与认证状态 (%d)".loc(pluginProviders.size),
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = colors.textSecondary,
                                    modifier = Modifier.padding(top = 2.dp, bottom = 2.dp)
                                )
                            }
                            itemsIndexed(pluginProviders, key = { index, it -> "prov_${index}_${it.id}_${it.name}" }) { _, prov ->
                                Column(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(RoundedCornerShape(10.dp))
                                        .background(colors.surface)
                                        .border(0.5.dp, colors.border, RoundedCornerShape(10.dp))
                                        .padding(horizontal = 12.dp, vertical = 9.dp),
                                    verticalArrangement = Arrangement.spacedBy(6.dp)
                                ) {
                                    Row(
                                        modifier = Modifier.fillMaxWidth(),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.SpaceBetween
                                    ) {
                                        Column(modifier = Modifier.weight(1f).padding(end = 8.dp)) {
                                            Text(
                                                text = prov.name.ifBlank { prov.effectiveProvider },
                                                color = colors.textPrimary,
                                                fontSize = 13.5.sp,
                                                fontWeight = FontWeight.Medium,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis
                                            )
                                            prov.identity?.takeIf { it.isNotBlank() }?.let { ident ->
                                                Text(
                                                    text = ident,
                                                    color = colors.textSecondary,
                                                    fontSize = 11.sp,
                                                    maxLines = 1,
                                                    overflow = TextOverflow.Ellipsis
                                                )
                                            }
                                            prov.needsAuthReason?.takeIf { it.isNotBlank() }?.let { reason ->
                                                Text(
                                                    text = reason,
                                                    color = colors.accentOrange,
                                                    fontSize = 11.sp,
                                                    maxLines = 2,
                                                    overflow = TextOverflow.Ellipsis
                                                )
                                            }
                                        }
                                        Row(horizontalArrangement = Arrangement.spacedBy(4.dp), verticalAlignment = Alignment.CenterVertically) {
                                            if (prov.signedIn) {
                                                TextButton(
                                                    onClick = {
                                                        scope.launch {
                                                            apiClient.signOutPluginAuthProvider(prov.effectivePlugin, prov.effectiveProvider)
                                                                .onSuccess {
                                                                    PluginCardCatalogCache.invalidate()
                                                                    loadData()
                                                                }
                                                        }
                                                    },
                                                    contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp)
                                                ) {
                                                    Text("退出登录".loc, color = colors.accentRed, fontSize = 11.5.sp)
                                                }
                                            } else {
                                                FilledTonalButton(
                                                    onClick = {
                                                        scope.launch {
                                                            apiClient.startPluginAuthSignIn(prov.effectivePlugin, prov.effectiveProvider)
                                                                .onSuccess { resp ->
                                                                    if (!resp.authUrl.isNullOrBlank()) {
                                                                        oauthDialogTitle = "%s 登录".loc(prov.name.ifBlank { prov.effectiveProvider })
                                                                        oauthDialogMcpServer = null
                                                                        oauthDialogResponse = resp
                                                                    } else {
                                                                        Toast.makeText(context, resp.error ?: "服务器未返回授权链接，请稍后重试".loc, Toast.LENGTH_SHORT).show()
                                                                    }
                                                                }
                                                                .onFailure {
                                                                    Toast.makeText(context, it.message ?: "发起登录失败".loc, Toast.LENGTH_SHORT).show()
                                                                }
                                                        }
                                                    },
                                                    contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                                                    modifier = Modifier.heightIn(min = 28.dp)
                                                ) {
                                                    Text("登录".loc, fontSize = 11.5.sp)
                                                }
                                            }
                                        }
                                    }
                                    if (prov.accounts.size > 1) {
                                        Row(
                                            modifier = Modifier.fillMaxWidth(),
                                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                                        ) {
                                            prov.accounts.take(4).forEach { acc ->
                                                FilterChip(
                                                    selected = acc.isDefault,
                                                    onClick = {
                                                        if (!acc.isDefault) {
                                                            scope.launch {
                                                                apiClient.setDefaultPluginAuthAccount(prov.effectivePlugin, prov.effectiveProvider, acc.accountId)
                                                                    .onSuccess { loadData() }
                                                            }
                                                        }
                                                    },
                                                    label = { Text(acc.displayLabel, fontSize = 11.sp, maxLines = 1) }
                                                )
                                            }
                                        }
                                    }
                                }
                            }
                        }

                        if (pluginPermissionGrants.isNotEmpty()) {
                            item(key = "plugin_grants_header") {
                                Text(
                                    text = "已授权插件权限 (%d)".loc(pluginPermissionGrants.size),
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = colors.textSecondary,
                                    modifier = Modifier.padding(top = 6.dp, bottom = 2.dp)
                                )
                            }
                            itemsIndexed(pluginPermissionGrants, key = { index, it -> "grant_${index}_${it.uniqueKey}" }) { _, item ->
                                val isRevoking = revokingGrantKeys.contains(item.uniqueKey)
                                val scopeLabel = when (item.scope) {
                                    "PLUGIN_PERMISSION_GRANT_SCOPE_GLOBAL" -> "全局".loc
                                    "PLUGIN_PERMISSION_GRANT_SCOPE_PROJECT" -> item.projectName?.takeIf { it.isNotBlank() } ?: "项目".loc
                                    "PLUGIN_PERMISSION_GRANT_SCOPE_DEFAULT" -> "默认".loc
                                    else -> "已授权".loc
                                }
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(RoundedCornerShape(10.dp))
                                        .background(colors.surface)
                                        .border(0.5.dp, colors.border, RoundedCornerShape(10.dp))
                                        .padding(horizontal = 12.dp, vertical = 9.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                                ) {
                                    Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
                                        Row(
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                                        ) {
                                            Text(
                                                text = item.displayTitle,
                                                color = colors.textPrimary,
                                                fontSize = 13.sp,
                                                fontWeight = FontWeight.SemiBold,
                                                maxLines = 2,
                                                overflow = TextOverflow.Ellipsis,
                                                modifier = Modifier.weight(1f, fill = false)
                                            )
                                            Box(
                                                modifier = Modifier
                                                    .clip(RoundedCornerShape(6.dp))
                                                    .background(colors.accentIndigo.copy(alpha = 0.12f))
                                                    .padding(horizontal = 6.dp, vertical = 2.dp)
                                            ) {
                                                Text(
                                                    text = scopeLabel,
                                                    color = colors.accentIndigo,
                                                    fontSize = 10.5.sp,
                                                    fontWeight = FontWeight.Medium
                                                )
                                            }
                                        }
                                        val resLabel = item.resourceName?.takeIf { it.isNotBlank() }
                                            ?: if (item.anyResource) "全部资源".loc else ""
                                        if (resLabel.isNotBlank()) {
                                            Text(
                                                text = resLabel,
                                                color = colors.textSecondary,
                                                fontSize = 11.sp,
                                                fontFamily = FontFamily.Monospace,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis
                                            )
                                        }
                                    }
                                    TextButton(
                                        enabled = !isRevoking,
                                        onClick = {
                                            scope.launch {
                                                revokingGrantKeys.add(item.uniqueKey)
                                                apiClient.revokePluginPermissionGrant(item).onSuccess {
                                                    pluginPermissionGrants = pluginPermissionGrants.filterNot { it.uniqueKey == item.uniqueKey }
                                                }
                                                revokingGrantKeys.remove(item.uniqueKey)
                                            }
                                        },
                                        contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp)
                                    ) {
                                        if (isRevoking) {
                                            CircularProgressIndicator(modifier = Modifier.size(14.dp), strokeWidth = 1.8.dp)
                                        } else {
                                            Text("撤销".loc, color = colors.accentRed, fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
                                        }
                                    }
                                }
                            }
                        }

                        if (filteredPlugins.isNotEmpty()) {
                            item(key = "plugins_header") {
                                Text(
                                    text = "已安装 / 可用插件 (%d)".loc(filteredPlugins.size),
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = colors.textSecondary,
                                    modifier = Modifier.padding(top = 6.dp, bottom = 2.dp)
                                )
                            }
                            itemsIndexed(filteredPlugins, key = { index, it -> "plugin_${index}_${it.effectiveId}" }) { _, plugin ->
                                val pid = plugin.effectiveId
                                val isSwarmPlugin = pid.equals("swarm", ignoreCase = true) || plugin.name.equals("swarm", ignoreCase = true)
                                PluginCard(
                                    plugin = plugin,
                                    isInstalling = installingPluginIds.contains(pid),
                                    onInstall = {
                                        scope.launch {
                                            installingPluginIds.add(pid)
                                            apiClient.installPlugin(pid, currentConversationId, autoResume = true)
                                                .onSuccess { PluginCardCatalogCache.invalidate() }
                                                .onFailure {
                                                    Toast.makeText(context, it.message ?: "安装插件失败".loc, Toast.LENGTH_SHORT).show()
                                                }
                                            apiClient.fetchPluginsCatalog().onSuccess {
                                                plugins = it.plugins
                                                pluginUpdates = it.updates
                                                pluginProviders = it.providers
                                                pluginPermissionGrants = it.permissionGrants
                                            }
                                            installingPluginIds.remove(pid)
                                        }
                                    },
                                    onOpenSwarm = if (isSwarmPlugin && hasActiveSwarm && onOpenSwarm != null) {
                                        {
                                            onDismiss()
                                            onOpenSwarm()
                                        }
                                    } else null,
                                    onUninstall = if (plugin.installed) {
                                        { pendingUninstallPlugin = plugin }
                                    } else null
                                )
                            }
                        }

                        if (marketplaceDisabledReason != null || marketplaceError != null) {
                            item(key = "marketplace_status_banner") {
                                val noticeText = marketplaceDisabledReason ?: marketplaceError.orEmpty()
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .padding(top = 6.dp)
                                        .clip(RoundedCornerShape(10.dp))
                                        .background(colors.accentOrange.copy(alpha = 0.10f))
                                        .border(0.5.dp, colors.accentOrange.copy(alpha = 0.35f), RoundedCornerShape(10.dp))
                                        .padding(horizontal = 12.dp, vertical = 9.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                                ) {
                                    Text(
                                        text = noticeText,
                                        color = colors.accentOrange,
                                        fontSize = 12.sp,
                                        lineHeight = 16.sp
                                    )
                                }
                            }
                        }

                        if (marketplaceItems.isNotEmpty() || isLoadingMarketplace) {
                            item(key = "marketplace_header") {
                                Row(
                                    modifier = Modifier.fillMaxWidth().padding(top = 8.dp, bottom = 2.dp),
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    Text(
                                        text = if (query.isEmpty()) "精选插件市场".loc else "市场搜索结果 (%d)".loc(marketplaceItems.size),
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        color = colors.textSecondary
                                    )
                                    if (isLoadingMarketplace) {
                                        CircularProgressIndicator(modifier = Modifier.size(12.dp), strokeWidth = 1.5.dp, color = colors.accentIndigo)
                                    }
                                }
                            }
                            val installedIds = buildSet {
                                plugins.filter { it.installed }.forEach { pl ->
                                    add(pl.effectiveId)
                                    pl.catalogId?.takeIf { it.isNotBlank() }?.let { add(it) }
                                }
                            }
                            itemsIndexed(marketplaceItems, key = { index, it -> "mkt_${index}_${it.id}" }) { _, item ->
                                val alreadyInstalled = item.installed || installedIds.contains(item.id)
                                val isInstalling = installingPluginIds.contains(item.id)
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(RoundedCornerShape(10.dp))
                                        .background(colors.surface)
                                        .border(0.5.dp, colors.border, RoundedCornerShape(10.dp))
                                        .padding(12.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                                ) {
                                    Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
                                        Text(
                                            text = item.name.ifBlank { item.id },
                                            color = colors.textPrimary,
                                            fontSize = 14.sp,
                                            fontWeight = FontWeight.Bold,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                        item.description?.takeIf { it.isNotBlank() }?.let { desc ->
                                            Text(
                                                text = desc,
                                                color = colors.textSecondary,
                                                fontSize = 12.sp,
                                                maxLines = 2,
                                                overflow = TextOverflow.Ellipsis
                                            )
                                        }
                                        val meta = listOfNotNull(
                                            item.author?.takeIf { it.isNotBlank() },
                                            item.version?.takeIf { it.isNotBlank() }?.let { "v$it" }
                                        ).joinToString(" · ")
                                        if (meta.isNotBlank()) {
                                            Text(meta, color = colors.textMuted, fontSize = 10.5.sp, maxLines = 1)
                                        }
                                    }
                                    if (alreadyInstalled) {
                                        Text("已安装".loc, fontSize = 11.5.sp, color = colors.accentGreen, fontWeight = FontWeight.Medium)
                                    } else {
                                        FilledTonalButton(
                                            enabled = !isInstalling,
                                            onClick = {
                                                scope.launch {
                                                    installingPluginIds.add(item.id)
                                                    val res = apiClient.installPlugin(item.id, null, autoResume = false)
                                                    res.onSuccess {
                                                        PluginCardCatalogCache.invalidate()
                                                        Toast.makeText(context, "插件安装成功。".loc, Toast.LENGTH_SHORT).show()
                                                        apiClient.fetchPluginsCatalog().onSuccess {
                                                            plugins = it.plugins
                                                            pluginUpdates = it.updates
                                                            pluginProviders = it.providers
                                                            pluginPermissionGrants = it.permissionGrants
                                                        }
                                                        val rawQuery = searchText.trim()
                                                        val mktRes = if (rawQuery.isEmpty()) apiClient.fetchMarketplaceFeatured() else apiClient.searchMarketplace(rawQuery)
                                                        mktRes.onSuccess { resp ->
                                                            if (!resp.marketplaceDisabled && resp.code != "MARKETPLACE_DISABLED_BY_ADMIN") {
                                                                marketplaceItems = resp.items
                                                            }
                                                        }
                                                    }.onFailure {
                                                        Toast.makeText(context, it.message ?: "安装插件失败".loc, Toast.LENGTH_SHORT).show()
                                                    }
                                                    installingPluginIds.remove(item.id)
                                                }
                                            },
                                            contentPadding = PaddingValues(horizontal = 12.dp, vertical = 4.dp),
                                            modifier = Modifier.heightIn(min = 28.dp)
                                        ) {
                                            if (isInstalling) {
                                                CircularProgressIndicator(modifier = Modifier.size(12.dp), strokeWidth = 1.5.dp)
                                            } else {
                                                Text("安装".loc, fontSize = 11.5.sp)
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            } else if (selectedTab == McpSkillsTab.AUTOMATIONS) {
                // Automations Tab
                val query = searchText.trim().lowercase()
                val filteredAutomations = remember(automations, query) {
                    if (query.isEmpty()) automations
                    else automations.filter { a ->
                        a.name.lowercase().contains(query) ||
                        (a.description?.lowercase()?.contains(query) == true) ||
                        (a.cronExpression?.lowercase()?.contains(query) == true) ||
                        (a.prompt?.lowercase()?.contains(query) == true)
                    }
                }
                val filteredEvents = remember(automationEvents, query) {
                    if (query.isEmpty()) automationEvents
                    else automationEvents.filter { ev ->
                        ev.scheduleId.lowercase().contains(query) ||
                        (ev.conversationTitle?.lowercase()?.contains(query) == true) ||
                        (ev.message?.lowercase()?.contains(query) == true)
                    }
                }
                val scheduledAutomations = remember(filteredAutomations) {
                    filteredAutomations
                        .filter { it.isRunning }
                        .sortedWith(
                            compareBy<AutomationSidecarItem> { AutomationCronHelper.parseSortMillis(it.nextRunAt) }
                                .thenBy { it.name.lowercase() }
                        )
                }
                val pausedAutomations = remember(filteredAutomations) {
                    filteredAutomations
                        .filter { !it.isRunning }
                        .sortedBy { it.name.lowercase() }
                }

                val renderActionBar: @Composable () -> Unit = {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        if (onCreateAutomationWithPrompt != null) {
                            Button(
                                onClick = {
                                    haptic.light()
                                    onDismiss()
                                    onCreateAutomationWithPrompt.invoke()
                                },
                                modifier = Modifier.weight(1f).heightIn(min = 38.dp),
                                contentPadding = PaddingValues(horizontal = 10.dp, vertical = 6.dp),
                                shape = RoundedCornerShape(10.dp),
                                colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo)
                            ) {
                                Icon(
                                    imageVector = Icons.Default.AutoAwesome,
                                    contentDescription = null,
                                    modifier = Modifier.size(15.dp)
                                )
                                Spacer(modifier = Modifier.width(5.dp))
                                Text(
                                    text = "通过提示词创建".loc,
                                    fontSize = 12.5.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                        }
                        FilledTonalButton(
                            onClick = { showNewAutomationDialog = true },
                            modifier = Modifier
                                .then(if (onCreateAutomationWithPrompt != null) Modifier else Modifier.fillMaxWidth())
                                .heightIn(min = 38.dp),
                            contentPadding = PaddingValues(horizontal = 12.dp, vertical = 6.dp),
                            shape = RoundedCornerShape(10.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.Add,
                                contentDescription = null,
                                modifier = Modifier.size(15.dp)
                            )
                            Spacer(modifier = Modifier.width(3.dp))
                            Text(
                                text = "手动新建".loc,
                                fontSize = 12.5.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                                softWrap = false
                            )
                        }
                    }
                }

                if (filteredAutomations.isEmpty() && filteredEvents.isEmpty()) {
                    Column(
                        modifier = Modifier.fillMaxSize(),
                        verticalArrangement = Arrangement.spacedBy(12.dp)
                    ) {
                        renderActionBar()
                        Box(
                            modifier = Modifier.weight(1f).fillMaxWidth(),
                            contentAlignment = Alignment.Center
                        ) {
                            Column(
                                horizontalAlignment = Alignment.CenterHorizontally,
                                verticalArrangement = Arrangement.spacedBy(8.dp),
                                modifier = Modifier.padding(horizontal = 24.dp)
                            ) {
                                Icon(
                                    imageVector = Icons.Default.Schedule,
                                    contentDescription = null,
                                    tint = colors.textSecondary,
                                    modifier = Modifier.size(34.dp)
                                )
                                Text(
                                    text = "暂无定时自动化任务或未找到匹配项".loc,
                                    fontSize = 14.sp,
                                    fontWeight = FontWeight.Medium,
                                    color = colors.textPrimary,
                                    textAlign = TextAlign.Center
                                )
                                Text(
                                    text = "描述你想自动化的事项让 AI 帮你设计，或手动配置 Cron 计划".loc,
                                    fontSize = 12.5.sp,
                                    color = colors.textSecondary,
                                    textAlign = TextAlign.Center
                                )
                            }
                        }
                    }
                } else {
                    LazyColumn(
                        modifier = Modifier.fillMaxSize(),
                        verticalArrangement = Arrangement.spacedBy(10.dp),
                        contentPadding = PaddingValues(top = 4.dp, bottom = 84.dp)
                    ) {
                        item(key = "automations_action_bar") {
                            renderActionBar()
                        }

                        if (scheduledAutomations.isNotEmpty()) {
                            item(key = "automations_scheduled_header") {
                                Text(
                                    text = "计划运行 (%d)".loc(scheduledAutomations.size),
                                    fontSize = 13.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = colors.textSecondary,
                                    modifier = Modifier.padding(top = 4.dp, start = 2.dp)
                                )
                            }
                            items(scheduledAutomations, key = { "sched_${it.targetSidecarId}" }) { sidecar ->
                                val sid = sidecar.targetSidecarId
                                AutomationCard(
                                    sidecar = sidecar,
                                    isManaging = managingAutomationNames.contains(sid),
                                    onOpenDetail = {
                                        selectedAutomationOpenPrompt = false
                                        selectedAutomationId = sid
                                    },
                                    onEditPrompt = {
                                        selectedAutomationOpenPrompt = true
                                        selectedAutomationId = sid
                                    },
                                    onDelete = { pendingDeleteAutomation = sidecar },
                                    onToggle = {
                                        scope.launch {
                                            managingAutomationNames.add(sid)
                                            apiClient.manageAutomation("stop", sid)
                                                .onFailure { automationActionError = it.message }
                                            apiClient.fetchAutomationsData().onSuccess {
                                                automations = it.automations
                                                automationEvents = it.events
                                            }
                                            managingAutomationNames.remove(sid)
                                        }
                                    },
                                    onRunNow = {
                                        scope.launch {
                                            managingAutomationNames.add(sid)
                                            apiClient.manageAutomation("run_now", sid)
                                                .onFailure { automationActionError = it.message }
                                            apiClient.fetchAutomationsData().onSuccess {
                                                automations = it.automations
                                                automationEvents = it.events
                                            }
                                            managingAutomationNames.remove(sid)
                                        }
                                    }
                                )
                            }
                        }

                        if (pausedAutomations.isNotEmpty()) {
                            item(key = "automations_paused_header") {
                                Text(
                                    text = "已暂停 (%d)".loc(pausedAutomations.size),
                                    fontSize = 13.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = colors.textSecondary,
                                    modifier = Modifier.padding(top = if (scheduledAutomations.isNotEmpty()) 10.dp else 4.dp, start = 2.dp)
                                )
                            }
                            items(pausedAutomations, key = { "paused_${it.targetSidecarId}" }) { sidecar ->
                                val sid = sidecar.targetSidecarId
                                AutomationCard(
                                    sidecar = sidecar,
                                    isManaging = managingAutomationNames.contains(sid),
                                    onOpenDetail = {
                                        selectedAutomationOpenPrompt = false
                                        selectedAutomationId = sid
                                    },
                                    onEditPrompt = {
                                        selectedAutomationOpenPrompt = true
                                        selectedAutomationId = sid
                                    },
                                    onDelete = { pendingDeleteAutomation = sidecar },
                                    onToggle = {
                                        scope.launch {
                                            managingAutomationNames.add(sid)
                                            apiClient.manageAutomation("start", sid)
                                                .onFailure { automationActionError = it.message }
                                            apiClient.fetchAutomationsData().onSuccess {
                                                automations = it.automations
                                                automationEvents = it.events
                                            }
                                            managingAutomationNames.remove(sid)
                                        }
                                    },
                                    onRunNow = null
                                )
                            }
                        }

                        if (filteredEvents.isNotEmpty()) {
                            item(key = "automation_events_header") {
                                Text(
                                    text = "最近触发记录".loc,
                                    fontSize = 13.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = colors.textSecondary,
                                    modifier = Modifier.padding(top = 12.dp, bottom = 2.dp, start = 2.dp)
                                )
                            }
                            item(key = "automation_events_group") {
                                Column(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(RoundedCornerShape(14.dp))
                                        .background(colors.surface)
                                        .border(0.5.dp, colors.border, RoundedCornerShape(14.dp))
                                ) {
                                    filteredEvents.forEachIndexed { index, ev ->
                                        if (index > 0) {
                                            HorizontalDivider(thickness = 0.5.dp, color = colors.border.copy(alpha = 0.6f))
                                        }
                                        val dotColor = when (ev.effectiveRunStatus) {
                                            "running" -> colors.accentIndigo
                                            "needs_input" -> Color(0xFFFF9800)
                                            "failed" -> Color(0xFFF44336)
                                            else -> colors.accentGreen
                                        }
                                        val displayTitle = ev.conversationTitle?.takeIf { it.isNotBlank() }
                                            ?: ev.scheduleId.ifBlank { "自动化执行".loc }
                                        Column(
                                            modifier = Modifier
                                                .fillMaxWidth()
                                                .clickable(enabled = !ev.conversationId.isNullOrBlank()) {
                                                    val cid = ev.conversationId
                                                    if (!cid.isNullOrBlank()) {
                                                        if (ev.conversationExists == false) {
                                                            haptic.light()
                                                            Toast.makeText(context, "该触发记录对应的会话已删除".loc, Toast.LENGTH_SHORT).show()
                                                        } else {
                                                            onDismiss()
                                                            onSelectConversation?.invoke(cid, displayTitle)
                                                        }
                                                    }
                                                }
                                                .padding(horizontal = 14.dp, vertical = 11.dp),
                                            verticalArrangement = Arrangement.spacedBy(4.dp)
                                        ) {
                                            Row(
                                                verticalAlignment = Alignment.CenterVertically,
                                                horizontalArrangement = Arrangement.SpaceBetween,
                                                modifier = Modifier.fillMaxWidth()
                                            ) {
                                                Row(
                                                    verticalAlignment = Alignment.CenterVertically,
                                                    horizontalArrangement = Arrangement.spacedBy(7.dp),
                                                    modifier = Modifier.weight(1f)
                                                ) {
                                                    Box(
                                                        modifier = Modifier
                                                            .size(8.dp)
                                                            .clip(CircleShape)
                                                            .background(dotColor)
                                                    )
                                                    Text(
                                                        text = displayTitle,
                                                        color = colors.textPrimary,
                                                        fontSize = 13.5.sp,
                                                        fontWeight = FontWeight.SemiBold,
                                                        maxLines = 1,
                                                        overflow = TextOverflow.Ellipsis
                                                    )
                                                }
                                                if (ev.timestamp.isNotBlank()) {
                                                    Spacer(modifier = Modifier.width(8.dp))
                                                    Text(
                                                        text = ev.timestamp,
                                                        color = colors.textSecondary,
                                                        fontSize = 11.sp
                                                    )
                                                }
                                            }
                                            val subtitle = listOfNotNull(
                                                ev.scheduleId.takeIf { it.isNotBlank() && it != displayTitle },
                                                ev.message?.takeIf { it.isNotBlank() }
                                            ).joinToString(" · ")
                                            if (subtitle.isNotBlank()) {
                                                Text(
                                                    text = subtitle,
                                                    color = colors.textSecondary,
                                                    fontSize = 12.sp,
                                                    lineHeight = 16.sp,
                                                    maxLines = 2,
                                                    overflow = TextOverflow.Ellipsis,
                                                    modifier = Modifier.padding(start = 15.dp)
                                                )
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
                    } else {
                // Background Tasks Tab (McpSkillsTab.TASKS)
                val query = searchText.trim().lowercase()
                val filteredTasks = remember(backgroundTasks, query) {
                    if (query.isEmpty()) backgroundTasks
                    else backgroundTasks.filter { t ->
                        t.displayTitle.lowercase().contains(query) ||
                        t.commandLine.lowercase().contains(query) ||
                        t.conversationTitle.lowercase().contains(query) ||
                        (t.workspaceName?.lowercase()?.contains(query) == true)
                    }
                }

                if (isLoading && backgroundTasks.isEmpty()) {
                    Box(
                        modifier = Modifier.fillMaxSize(),
                        contentAlignment = Alignment.Center
                    ) {
                        CircularProgressIndicator(
                            color = colors.accentIndigo,
                            modifier = Modifier.size(32.dp)
                        )
                    }
                } else if (filteredTasks.isEmpty()) {
                    Column(
                        modifier = Modifier
                            .fillMaxSize()
                            .padding(horizontal = 24.dp),
                        verticalArrangement = Arrangement.Center,
                        horizontalAlignment = Alignment.CenterHorizontally
                    ) {
                        Text(
                            text = ">_",
                            fontSize = 26.sp,
                            fontFamily = FontFamily.Monospace,
                            fontWeight = FontWeight.Bold,
                            color = colors.textMuted
                        )
                        Spacer(modifier = Modifier.height(10.dp))
                        Text(
                            text = if (query.isEmpty()) "当前没有正在运行的后台任务".loc else "未找到匹配的后台任务".loc,
                            fontSize = 14.sp,
                            fontWeight = FontWeight.Medium,
                            color = colors.textSecondary
                        )
                        if (query.isEmpty()) {
                            Spacer(modifier = Modifier.height(4.dp))
                            Text(
                                text = "各会话中执行的后台终端命令、常驻开发服务器与定时任务会实时汇总在此处".loc,
                                fontSize = 12.sp,
                                color = colors.textMuted,
                                textAlign = TextAlign.Center
                            )
                        }
                    }
                } else {
                    val currentTasks = remember(filteredTasks, currentConversationId) {
                        filteredTasks.filter { it.conversationId == currentConversationId }
                    }
                    val otherTasks = remember(filteredTasks, currentConversationId) {
                        filteredTasks.filter { it.conversationId != currentConversationId }
                    }

                    LazyColumn(
                        modifier = Modifier.fillMaxSize(),
                        verticalArrangement = Arrangement.spacedBy(10.dp),
                        contentPadding = PaddingValues(top = 4.dp, bottom = 84.dp)
                    ) {
                        if (filteredTasks.size > 1) {
                            item(key = "stop_all_tasks") {
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(RoundedCornerShape(10.dp))
                                        .background(colors.accentRed.copy(alpha = 0.12f))
                                        .border(0.8.dp, colors.accentRed.copy(alpha = 0.35f), RoundedCornerShape(10.dp))
                                        .clickable {
                                            haptic.medium()
                                            if (confirmBeforeStop) {
                                                pendingStopAllTasks = filteredTasks
                                            } else {
                                                stopAllTasks(filteredTasks)
                                            }
                                        }
                                        .padding(horizontal = 12.dp, vertical = 10.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.Default.StopCircle,
                                        contentDescription = null,
                                        tint = colors.accentRed,
                                        modifier = Modifier.size(18.dp)
                                    )
                                    Text(
                                        text = "一键停止全部后台任务 (%d)".loc(filteredTasks.size),
                                        fontSize = 13.5.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        color = colors.accentRed
                                    )
                                }
                            }
                        }

                        if (currentTasks.isNotEmpty()) {
                            item(key = "header_current_tasks") {
                                Text(
                                    text = "当前会话任务 (${currentTasks.size})".loc,
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = colors.textSecondary,
                                    modifier = Modifier.padding(top = 4.dp, bottom = 2.dp)
                                )
                            }
                            items(currentTasks, key = { it.uniqueId }) { task ->
                                GlobalBackgroundTaskCard(
                                    task = task,
                                    isCurrentSession = true,
                                    isStopping = stoppingTaskIds.contains(task.uniqueId),
                                    isLogExpanded = expandedLogTaskIds.contains(task.uniqueId),
                                    isLoadingLog = loadingLogTaskIds.contains(task.uniqueId),
                                    logContent = taskLogs[task.uniqueId],
                                    isCopied = copiedTaskId == task.uniqueId,
                                    onCopyCommand = {
                                        val cm = context.getSystemService(android.content.Context.CLIPBOARD_SERVICE) as? android.content.ClipboardManager
                                        cm?.setPrimaryClip(android.content.ClipData.newPlainText("Command", task.commandLine))
                                        haptic.light()
                                        copiedTaskId = task.uniqueId
                                    },
                                    onToggleLog = {
                                        haptic.light()
                                        if (expandedLogTaskIds.contains(task.uniqueId)) {
                                            expandedLogTaskIds = expandedLogTaskIds - task.uniqueId
                                        } else {
                                            expandedLogTaskIds = expandedLogTaskIds + task.uniqueId
                                            fetchTaskLog(task)
                                        }
                                    },
                                    onRefreshLog = {
                                        haptic.light()
                                        fetchTaskLog(task)
                                    },
                                    onStop = {
                                        haptic.medium()
                                        if (confirmBeforeStop) {
                                            pendingStopTask = task
                                        } else {
                                            stopSingleTask(task)
                                        }
                                    },
                                    onSelectSession = null
                                )
                            }
                        }

                        if (otherTasks.isNotEmpty()) {
                            item(key = "header_other_tasks") {
                                Text(
                                    text = if (currentConversationId != null) "其他会话任务 (${otherTasks.size})".loc else "正在运行的后台任务 (%d)".loc(otherTasks.size),
                                    fontSize = 12.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = colors.textSecondary,
                                    modifier = Modifier.padding(top = 4.dp, bottom = 2.dp)
                                )
                            }
                            items(otherTasks, key = { it.uniqueId }) { task ->
                                GlobalBackgroundTaskCard(
                                    task = task,
                                    isCurrentSession = false,
                                    isStopping = stoppingTaskIds.contains(task.uniqueId),
                                    isLogExpanded = expandedLogTaskIds.contains(task.uniqueId),
                                    isLoadingLog = loadingLogTaskIds.contains(task.uniqueId),
                                    logContent = taskLogs[task.uniqueId],
                                    isCopied = copiedTaskId == task.uniqueId,
                                    onCopyCommand = {
                                        val cm = context.getSystemService(android.content.Context.CLIPBOARD_SERVICE) as? android.content.ClipboardManager
                                        cm?.setPrimaryClip(android.content.ClipData.newPlainText("Command", task.commandLine))
                                        haptic.light()
                                        copiedTaskId = task.uniqueId
                                    },
                                    onToggleLog = {
                                        haptic.light()
                                        if (expandedLogTaskIds.contains(task.uniqueId)) {
                                            expandedLogTaskIds = expandedLogTaskIds - task.uniqueId
                                        } else {
                                            expandedLogTaskIds = expandedLogTaskIds + task.uniqueId
                                            fetchTaskLog(task)
                                        }
                                    },
                                    onRefreshLog = {
                                        haptic.light()
                                        fetchTaskLog(task)
                                    },
                                    onStop = {
                                        haptic.medium()
                                        if (confirmBeforeStop) {
                                            pendingStopTask = task
                                        } else {
                                            stopSingleTask(task)
                                        }
                                    },
                                    onSelectSession = onSelectConversation?.takeIf { task.conversationId.isNotBlank() }?.let { cb ->
                                        {
                                            haptic.light()
                                            onDismiss()
                                            cb(task.conversationId, task.conversationTitle)
                                        }
                                    }
                                )
                            }
                        }
                    }
                }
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
                            contentDescription = "Clear",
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

    // Skill detail dialog
    viewingSkill?.let { skill ->
        AlertDialog(
            onDismissRequest = { viewingSkill = null },
            containerColor = colors.surface,
            confirmButton = {
                TextButton(onClick = { viewingSkill = null }) {
                    Text("关闭".loc, color = colors.accentIndigo)
                }
            },
            title = {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Text(
                        text = skill.name,
                        fontSize = 17.sp,
                        fontWeight = FontWeight.Bold,
                        color = colors.textPrimary,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false)
                    )
                    Text(
                        text = skill.locationCategory,
                        fontSize = 10.5.sp,
                        color = if (skill.isBuiltin) colors.textSecondary else colors.accentIndigo,
                        maxLines = 1,
                        softWrap = false,
                        modifier = Modifier
                            .clip(RoundedCornerShape(4.dp))
                            .background(if (skill.isBuiltin) colors.surfaceVariant else colors.accentIndigo.copy(alpha = 0.12f))
                            .padding(horizontal = 5.dp, vertical = 2.dp)
                    )
                }
            },
            text = {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .verticalScroll(rememberScrollState()),
                    verticalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    if (!skill.description.isNullOrEmpty()) {
                        Text(
                            text = skill.description,
                            fontSize = 13.5.sp,
                            color = colors.textPrimary
                        )
                    }
                    if (!skill.path.isNullOrEmpty()) {
                        Text(
                            text = skill.path,
                            fontSize = 11.sp,
                            fontFamily = FontFamily.Monospace,
                            color = colors.textMuted
                        )
                    }
                    if (!skill.content.isNullOrEmpty()) {
                        HorizontalDivider(color = colors.border)
                        Text(
                            text = "规则定义 (SKILL.md)：".loc,
                            fontSize = 12.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = colors.textSecondary
                        )
                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(8.dp))
                                .background(colors.codeBlockBg)
                                .padding(10.dp)
                        ) {
                            Text(
                                text = skill.content,
                                fontSize = 11.5.sp,
                                fontFamily = FontFamily.Monospace,
                                color = colors.textPrimary
                            )
                        }
                    }
                }
            }
        )
    }

    editingMemory?.let { initialMem ->
        var memTitle by remember(initialMem) { mutableStateOf(initialMem.title) }
        var memContent by remember(initialMem) { mutableStateOf(initialMem.content) }
        AlertDialog(
            onDismissRequest = { editingMemory = null },
            title = { Text(if (initialMem.id.isBlank()) "新增 Agent 记忆".loc else "编辑记忆 / 规则".loc, fontSize = 16.sp, fontWeight = FontWeight.SemiBold) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(
                        value = memTitle,
                        onValueChange = { memTitle = it },
                        label = { Text("标题".loc) },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                    OutlinedTextField(
                        value = memContent,
                        onValueChange = { memContent = it },
                        label = { Text("内容".loc) },
                        minLines = 3,
                        maxLines = 8,
                        modifier = Modifier.fillMaxWidth()
                    )
                }
            },
            confirmButton = {
                TextButton(
                    enabled = memContent.isNotBlank() && !initialMem.readOnly,
                    onClick = {
                        val t = memTitle.trim().ifBlank { "未命名记忆".loc }
                        val c = memContent.trim()
                        editingMemory = null
                        scope.launch {
                            apiClient.upsertMemory(
                                scope = initialMem.scope.ifBlank { "memory" },
                                title = t,
                                content = c,
                                path = initialMem.path.ifBlank { null },
                                existingItem = initialMem
                            )
                            apiClient.fetchMemories().onSuccess { memories = it }
                        }
                    }
                ) { Text("保存".loc) }
            },
            dismissButton = {
                TextButton(onClick = { editingMemory = null }) { Text("关闭".loc) }
            },
            containerColor = colors.surface
        )
    }

    pendingDeleteMemory?.let { targetMem ->
        AlertDialog(
            onDismissRequest = { pendingDeleteMemory = null },
            title = { Text("确认删除记忆条目？".loc, fontSize = 16.sp, fontWeight = FontWeight.SemiBold) },
            text = {
                Text(
                    text = "确定要删除「%s」吗？这会移除对应的本地规则/记忆文件（并在 ~/.gemini/backups/deleted_memories 保留备份）。".loc(targetMem.title.ifBlank { targetMem.id }),
                    fontSize = 13.5.sp,
                    color = colors.textSecondary
                )
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        pendingDeleteMemory = null
                        scope.launch {
                            apiClient.deleteMemory(targetMem.path, item = targetMem)
                            apiClient.fetchMemories().onSuccess { memories = it }
                        }
                    }
                ) { Text("删除".loc, color = Color(0xFFF44336)) }
            },
            dismissButton = {
                TextButton(onClick = { pendingDeleteMemory = null }) { Text("取消".loc) }
            },
            containerColor = colors.surface
        )
    }

    if (showNewAutomationDialog) {
        CreateAutomationDialog(
            existingIds = automations.map { it.targetSidecarId }.toSet(),
            apiClient = apiClient,
            prefs = prefs,
            onCreated = {
                apiClient.fetchAutomationsData().onSuccess {
                    automations = it.automations
                    automationEvents = it.events
                }
            },
            onDismiss = { showNewAutomationDialog = false }
        )
    }

    pendingDeleteAutomation?.let { item ->
        AlertDialog(
            onDismissRequest = { pendingDeleteAutomation = null },
            containerColor = colors.surface,
            title = { Text("确认删除定时任务？".loc) },
            text = { Text("确定要删除定时任务「%s」吗？删除后将停止调度并移除该任务配置。".loc(item.name.ifBlank { item.targetSidecarId })) },
            confirmButton = {
                TextButton(
                    onClick = {
                        val targetId = item.targetSidecarId
                        pendingDeleteAutomation = null
                        scope.launch {
                            managingAutomationNames.add(targetId)
                            apiClient.deleteAutomation(targetId)
                                .onFailure { automationActionError = it.message }
                            apiClient.fetchAutomationsData().onSuccess {
                                automations = it.automations
                                automationEvents = it.events
                            }
                            managingAutomationNames.remove(targetId)
                        }
                    }
                ) { Text("删除".loc, color = Color(0xFFF44336)) }
            },
            dismissButton = {
                TextButton(onClick = { pendingDeleteAutomation = null }) { Text("取消".loc) }
            }
        )
    }

    pendingStopTask?.let { task ->
        AlertDialog(
            onDismissRequest = { pendingStopTask = null },
            containerColor = colors.surface,
            title = {
                Text(
                    text = if (task.isDaemon) "停止常驻服务？".loc else "停止后台任务？".loc,
                    fontWeight = FontWeight.Bold
                )
            },
            text = {
                Text(
                    text = if (task.isDaemon) {
                        "「%s」为常驻服务任务，终止后对应本地端口或开发服务将下线。".loc(task.displayTitle)
                    } else {
                        "确定要终止「%s」吗？".loc(task.displayTitle)
                    },
                    fontSize = 13.5.sp,
                    color = colors.textSecondary
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        pendingStopTask = null
                        stopSingleTask(task)
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentRed)
                ) {
                    Text(if (task.isDaemon) "停止服务".loc else "确认停止".loc)
                }
            },
            dismissButton = {
                TextButton(onClick = { pendingStopTask = null }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }

    pendingStopAllTasks?.let { tasksToStop ->
        AlertDialog(
            onDismissRequest = { pendingStopAllTasks = null },
            containerColor = colors.surface,
            title = { Text("停止全部后台任务？".loc, fontWeight = FontWeight.Bold) },
            text = {
                Text(
                    "将终止当前列表中所有会话的运行命令与常驻守护进程，未保存的运行状态可能会中断。".loc,
                    fontSize = 13.5.sp,
                    color = colors.textSecondary
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        pendingStopAllTasks = null
                        stopAllTasks(tasksToStop)
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentRed)
                ) { Text("全部停止".loc) }
            },
            dismissButton = {
                TextButton(onClick = { pendingStopAllTasks = null }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }

    val selectedAuto = selectedAutomationId?.let { id ->
        automations.firstOrNull { it.targetSidecarId == id }
    }
    if (selectedAuto != null) {
        AutomationDetailDialog(
            sidecar = selectedAuto,
            allEvents = automationEvents,
            apiClient = apiClient,
            prefs = prefs,
            initialEditPrompt = selectedAutomationOpenPrompt,
            onRefresh = {
                apiClient.fetchAutomationsData().onSuccess {
                    automations = it.automations
                    automationEvents = it.events
                }
            },
            onDismiss = {
                selectedAutomationId = null
                selectedAutomationOpenPrompt = false
            },
            onSelectConversation = { cid, title ->
                selectedAutomationId = null
                selectedAutomationOpenPrompt = false
                onDismiss()
                onSelectConversation?.invoke(cid, title)
            }
        )
    }

    if (automationActionError != null) {
        AlertDialog(
            onDismissRequest = { automationActionError = null },
            title = { Text("操作失败".loc) },
            text = { Text(automationActionError.orEmpty()) },
            confirmButton = {
                TextButton(onClick = { automationActionError = null }) { Text("确定".loc) }
            },
            containerColor = colors.surface
        )
    }

    pendingUninstallPlugin?.let { plugin ->
        AlertDialog(
            onDismissRequest = { pendingUninstallPlugin = null },
            containerColor = colors.surface,
            title = { Text("卸载插件".loc, fontWeight = FontWeight.Bold) },
            text = { Text("确定卸载「%s」吗？卸载后将从桌面端移除该插件。".loc(plugin.name.ifBlank { plugin.effectiveId }), fontSize = 13.5.sp) },
            confirmButton = {
                Button(
                    onClick = {
                        val pid = plugin.effectiveId
                        pendingUninstallPlugin = null
                        scope.launch {
                            apiClient.deletePlugin(pid).onSuccess {
                                PluginCardCatalogCache.invalidate()
                                Toast.makeText(context, "插件已卸载".loc, Toast.LENGTH_SHORT).show()
                                loadData()
                                val q = searchText.trim()
                                val mktRes = if (q.isEmpty()) apiClient.fetchMarketplaceFeatured() else apiClient.searchMarketplace(q)
                                mktRes.onSuccess { resp ->
                                    if (!resp.marketplaceDisabled && resp.code != "MARKETPLACE_DISABLED_BY_ADMIN") {
                                        marketplaceItems = resp.items
                                    }
                                }
                            }.onFailure {
                                Toast.makeText(context, "卸载失败: %s".loc(it.message.orEmpty()), Toast.LENGTH_SHORT).show()
                            }
                        }
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentRed)
                ) { Text("卸载".loc) }
            },
            dismissButton = {
                TextButton(onClick = { pendingUninstallPlugin = null }) { Text("取消".loc, color = colors.textSecondary) }
            }
        )
    }

    oauthDialogResponse?.let { startResp ->
        OAuthHybridDialog(
            title = oauthDialogTitle,
            startResponse = startResp,
            mcpServerName = oauthDialogMcpServer,
            onDismiss = {
                oauthDialogResponse = null
                oauthDialogMcpServer = null
            },
            onCompleted = {
                PluginCardCatalogCache.invalidate()
                loadData()
            }
        )
    }
}

@Composable
private fun McpServerCard(
    server: McpServerState,
    isExpanded: Boolean,
    onToggleExpand: () -> Unit,
    expandedTools: Set<String>,
    onToggleTool: (String) -> Unit,
    onToggleEnabled: ((Boolean) -> Unit)? = null,
    onOpenPluginsTab: (() -> Unit)? = null,
    onStartOAuth: (() -> Unit)? = null,
    onDisconnectOAuth: (() -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    var showOverflow by remember { mutableStateOf(false) }
    var isErrorExpanded by remember(server.spec.serverName) { mutableStateOf(false) }
    val badgeColor = when (server.healthKind) {
        McpServerHealthKind.READY -> colors.accentGreen
        McpServerHealthKind.PENDING -> colors.accentIndigo
        McpServerHealthKind.NEEDS_AUTH, McpServerHealthKind.ERROR -> colors.accentOrange
        McpServerHealthKind.DISABLED, McpServerHealthKind.DISABLED_BY_ADMIN -> colors.textMuted
    }
    val hasTools = !server.tools.isNullOrEmpty()

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(colors.surface)
            .border(1.dp, colors.border, RoundedCornerShape(12.dp))
            .padding(12.dp)
    ) {
        // Server header
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clickable(enabled = hasTools) { onToggleExpand() },
            verticalAlignment = Alignment.CenterVertically
        ) {
            Column(
                modifier = Modifier
                    .weight(1f)
                    .padding(end = 8.dp)
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Text(
                        text = server.spec.serverName,
                        fontSize = 15.5.sp,
                        fontWeight = FontWeight.Bold,
                        color = colors.textPrimary,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false)
                    )
                    server.serverInfo?.version?.takeIf { it.isNotBlank() }?.let { ver ->
                        Text(
                            text = "v$ver",
                            fontSize = 10.5.sp,
                            fontFamily = FontFamily.Monospace,
                            color = colors.textSecondary,
                            maxLines = 1,
                            modifier = Modifier
                                .clip(RoundedCornerShape(4.dp))
                                .background(colors.surfaceVariant)
                                .padding(horizontal = 4.dp, vertical = 1.dp)
                        )
                    }
                }
            }
            // Status badge
            Row(
                verticalAlignment = Alignment.CenterVertically,
                modifier = Modifier
                    .clip(RoundedCornerShape(10.dp))
                    .background(badgeColor.copy(alpha = 0.12f))
                    .padding(horizontal = 6.dp, vertical = 2.dp)
            ) {
                Box(
                    modifier = Modifier
                        .size(6.dp)
                        .clip(CircleShape)
                        .background(badgeColor)
                )
                Spacer(modifier = Modifier.width(4.dp))
                Text(
                    text = server.statusTitle,
                    fontSize = 11.sp,
                    fontWeight = FontWeight.Medium,
                    maxLines = 1,
                    color = badgeColor
                )
            }
            if (onToggleEnabled != null && server.canToggle) {
                Spacer(modifier = Modifier.width(6.dp))
                Switch(
                    checked = !server.isDisabled,
                    onCheckedChange = { onToggleEnabled(it) },
                    modifier = Modifier.padding(end = 4.dp)
                )
            }
            if (onStartOAuth != null || onDisconnectOAuth != null || (onOpenPluginsTab != null && (server.spec.isPluginManaged || server.needsPluginSignIn == true))) {
                Box {
                    IconButton(onClick = { showOverflow = true }, modifier = Modifier.size(26.dp)) {
                        Icon(
                            imageVector = Icons.Default.MoreVert,
                            contentDescription = "更多操作".loc,
                            tint = colors.textMuted,
                            modifier = Modifier.size(16.dp)
                        )
                    }
                    DropdownMenu(
                        expanded = showOverflow,
                        onDismissRequest = { showOverflow = false },
                        containerColor = colors.surface
                    ) {
                        if (onOpenPluginsTab != null && (server.spec.isPluginManaged || server.needsPluginSignIn == true)) {
                            DropdownMenuItem(
                                text = {
                                    Text(
                                        if (server.needsPluginSignIn == true) "前往插件登录".loc else "前往插件管理".loc,
                                        fontSize = 13.5.sp
                                    )
                                },
                                onClick = { showOverflow = false; onOpenPluginsTab() }
                            )
                        }
                        if (onStartOAuth != null) {
                            DropdownMenuItem(
                                text = { Text("OAuth 登录认证".loc, fontSize = 13.5.sp) },
                                onClick = { showOverflow = false; onStartOAuth() }
                            )
                        }
                        if (onDisconnectOAuth != null) {
                            DropdownMenuItem(
                                text = { Text("断开 OAuth 认证".loc, fontSize = 13.5.sp, color = colors.accentRed) },
                                onClick = { showOverflow = false; onDisconnectOAuth() }
                            )
                        }
                    }
                }
            }
            if (hasTools) {
                Icon(
                    imageVector = if (isExpanded) Icons.Default.KeyboardArrowUp else Icons.Default.KeyboardArrowDown,
                    contentDescription = null,
                    tint = colors.textMuted,
                    modifier = Modifier.size(18.dp)
                )
            }
        }

        if (!server.instructions.isNullOrEmpty()) {
            Spacer(modifier = Modifier.height(4.dp))
            Text(
                text = server.instructions,
                fontSize = 12.5.sp,
                color = colors.textSecondary,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis
            )
        }

        val pluginLabel = server.spec.pluginName?.trim().orEmpty()
        val endpointLabel = server.spec.displayEndpoint?.trim().orEmpty()
        val pluginSingular = when (L10n.currentLang) {
            L10n.AppLang.ZH, L10n.AppLang.ZH_HANT -> "插件"
            L10n.AppLang.JA -> "プラグイン"
            L10n.AppLang.TR -> "Eklenti"
            L10n.AppLang.VI -> "Plugin"
            L10n.AppLang.KO -> "플러그인"
            L10n.AppLang.RU -> "Плагин"
            L10n.AppLang.TH -> "ปลั๊กอิน"
            L10n.AppLang.PL -> "Wtyczka"
            L10n.AppLang.AR -> "إضافة"
            L10n.AppLang.UK -> "Плагін"
            L10n.AppLang.HE -> "תוסף"
            L10n.AppLang.MS -> "Pemalam"
            L10n.AppLang.PT_BR, L10n.AppLang.ES, L10n.AppLang.DE, L10n.AppLang.FR, L10n.AppLang.ID, L10n.AppLang.IT, L10n.AppLang.EN -> "Plugin"
        }
        val subtitleLine = when {
            pluginLabel.isNotEmpty() && endpointLabel.isNotEmpty() -> "$pluginSingular · $pluginLabel · $endpointLabel"
            pluginLabel.isNotEmpty() -> "$pluginSingular · $pluginLabel"
            endpointLabel.isNotEmpty() -> endpointLabel
            else -> ""
        }
        if (subtitleLine.isNotEmpty()) {
            Spacer(modifier = Modifier.height(3.dp))
            Text(
                text = subtitleLine,
                fontSize = 11.sp,
                fontFamily = FontFamily.Monospace,
                color = colors.textMuted,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
        }

        if (!server.isDisabled && !server.isDisabledByAdmin && (server.healthKind == McpServerHealthKind.NEEDS_AUTH || server.primaryErrorText != null)) {
            val detailText = server.primaryErrorText
                ?: if (server.needsPluginSignIn == true) "需要插件账号登录后才能加载工具".loc
                else "需要完成 OAuth 授权后才能加载工具".loc
            Spacer(modifier = Modifier.height(6.dp))
            Text(
                text = detailText,
                fontSize = 12.sp,
                color = colors.accentOrange,
                maxLines = if (isErrorExpanded) Int.MAX_VALUE else 3,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.clickable { isErrorExpanded = !isErrorExpanded }
            )
            if (server.needsPluginSignIn == true && onOpenPluginsTab != null) {
                Spacer(modifier = Modifier.height(6.dp))
                OutlinedButton(
                    onClick = onOpenPluginsTab,
                    contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                    modifier = Modifier.heightIn(min = 30.dp)
                ) {
                    Text("前往插件登录".loc, fontSize = 12.sp, color = colors.accentIndigo)
                }
            } else if (!server.authUrl.isNullOrBlank() && onStartOAuth != null) {
                Spacer(modifier = Modifier.height(6.dp))
                OutlinedButton(
                    onClick = onStartOAuth,
                    contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                    modifier = Modifier.heightIn(min = 30.dp)
                ) {
                    Text("OAuth 授权".loc, fontSize = 12.sp, color = colors.accentIndigo)
                }
            }
        } else if (!hasTools) {
            val emptyHint = when {
                server.isDisabledByAdmin -> "管理员策略已禁用此 MCP 服务".loc
                server.isDisabled -> "服务已停用".loc
                server.healthKind == McpServerHealthKind.PENDING -> "正在连接服务并加载工具…".loc
                else -> "暂无注册工具".loc
            }
            Spacer(modifier = Modifier.height(6.dp))
            Text(
                text = emptyHint,
                fontSize = 12.sp,
                color = colors.textMuted
            )
        }

        // Tools list
        AnimatedVisibility(visible = hasTools && isExpanded) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = 10.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                HorizontalDivider(color = colors.border.copy(alpha = 0.5f))
                Text(
                    text = "可用工具清单 (%d)".loc(server.toolCount),
                    fontSize = 12.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = colors.accentIndigo
                )

                server.tools?.forEach { tool ->
                    McpToolItem(
                        tool = tool,
                        isExpanded = expandedTools.contains(tool.id),
                        onToggle = { onToggleTool(tool.id) }
                    )
                }
            }
        }
    }
}

@Composable
private fun McpToolItem(
    tool: McpToolDefinition,
    isExpanded: Boolean,
    onToggle: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val params = remember(tool) { tool.parseParameters() }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(8.dp))
            .background(colors.surfaceVariant.copy(alpha = 0.5f))
            .clickable { onToggle() }
            .padding(8.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Text(
                text = tool.name,
                fontSize = 13.sp,
                fontWeight = FontWeight.SemiBold,
                fontFamily = FontFamily.Monospace,
                color = colors.textPrimary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f, fill = false)
            )
            if (params.isNotEmpty()) {
                Spacer(modifier = Modifier.width(6.dp))
                Text(
                    text = "${params.size} 参数".loc,
                    fontSize = 10.sp,
                    color = colors.accentIndigo,
                    maxLines = 1,
                    softWrap = false,
                    modifier = Modifier
                        .clip(RoundedCornerShape(4.dp))
                        .background(colors.accentIndigo.copy(alpha = 0.12f))
                        .padding(horizontal = 4.dp, vertical = 1.dp)
                )
            }
            Spacer(modifier = Modifier.weight(1f))
            Icon(
                imageVector = if (isExpanded) Icons.Default.ExpandLess else Icons.Default.ExpandMore,
                contentDescription = null,
                tint = colors.textMuted,
                modifier = Modifier.size(16.dp)
            )
        }

        if (!tool.description.isNullOrEmpty()) {
            Spacer(modifier = Modifier.height(2.dp))
            Text(
                text = tool.description,
                fontSize = 11.5.sp,
                color = colors.textSecondary,
                maxLines = if (isExpanded) Int.MAX_VALUE else 2,
                overflow = TextOverflow.Ellipsis
            )
        }

        // Expanded parameters
        if (isExpanded) {
            Spacer(modifier = Modifier.height(6.dp))
            if (params.isEmpty()) {
                Text(
                    text = "无输入参数（直接调用）".loc,
                    fontSize = 11.sp,
                    color = colors.textMuted
                )
            } else {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(6.dp))
                        .background(colors.surface)
                        .padding(8.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Text(
                        text = "参数定义：".loc,
                        fontSize = 11.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = colors.textSecondary
                    )
                    params.forEach { param ->
                        Column(modifier = Modifier.fillMaxWidth()) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Text(
                                    text = param.name,
                                    fontSize = 11.5.sp,
                                    fontFamily = FontFamily.Monospace,
                                    fontWeight = FontWeight.Medium,
                                    color = colors.textPrimary
                                )
                                if (param.isRequired) {
                                    Spacer(modifier = Modifier.width(4.dp))
                                    Text(
                                        text = "必填".loc,
                                        fontSize = 9.sp,
                                        fontWeight = FontWeight.Bold,
                                        color = colors.accentRed,
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(3.dp))
                                            .background(colors.accentRed.copy(alpha = 0.12f))
                                            .padding(horizontal = 3.dp, vertical = 0.5.dp)
                                    )
                                }
                                Spacer(modifier = Modifier.width(4.dp))
                                Text(
                                    text = "(${param.type})",
                                    fontSize = 10.5.sp,
                                    fontFamily = FontFamily.Monospace,
                                    color = colors.textSecondary
                                )
                                param.defaultValue?.let { def ->
                                    Spacer(modifier = Modifier.weight(1f))
                                    Text(
                                        text = "默认: %s".loc(def),
                                        fontSize = 10.sp,
                                        color = colors.textMuted,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                            }
                            if (param.description.isNotEmpty()) {
                                Text(
                                    text = param.description,
                                    fontSize = 11.sp,
                                    color = colors.textSecondary,
                                    modifier = Modifier.padding(start = 6.dp, top = 1.dp)
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun SkillCard(
    skill: SkillInfo,
    onClick: () -> Unit
) {
    val colors = AntigravityTheme.colors
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .background(colors.surface)
            .border(1.dp, colors.border, RoundedCornerShape(10.dp))
            .clickable { onClick() }
            .padding(12.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Text(
                text = skill.name,
                fontSize = 14.5.sp,
                fontWeight = FontWeight.Bold,
                color = colors.textPrimary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f, fill = false)
            )
            Spacer(modifier = Modifier.width(6.dp))
            Text(
                text = skill.locationCategory,
                fontSize = 10.sp,
                color = if (skill.isBuiltin) colors.textSecondary else colors.accentIndigo,
                maxLines = 1,
                softWrap = false,
                modifier = Modifier
                    .clip(RoundedCornerShape(4.dp))
                    .background(if (skill.isBuiltin) colors.surfaceVariant else colors.accentIndigo.copy(alpha = 0.12f))
                    .padding(horizontal = 4.dp, vertical = 1.5.dp)
            )
            Spacer(modifier = Modifier.weight(1f))
            Icon(
                imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                contentDescription = null,
                tint = colors.textMuted,
                modifier = Modifier.size(16.dp)
            )
        }

        if (!skill.description.isNullOrEmpty()) {
            Spacer(modifier = Modifier.height(3.dp))
            Text(
                text = skill.description,
                fontSize = 12.sp,
                color = colors.textSecondary,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis
            )
        }

        if (!skill.path.isNullOrEmpty()) {
            Spacer(modifier = Modifier.height(2.dp))
            Text(
                text = skill.path,
                fontSize = 10.sp,
                fontFamily = FontFamily.Monospace,
                color = colors.textMuted,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
        }
    }
}

@Composable
private fun GlobalBackgroundTaskCard(
    task: GlobalBackgroundTaskItem,
    isCurrentSession: Boolean,
    isStopping: Boolean,
    isLogExpanded: Boolean,
    isLoadingLog: Boolean,
    logContent: String?,
    isCopied: Boolean,
    onCopyCommand: () -> Unit,
    onToggleLog: () -> Unit,
    onRefreshLog: () -> Unit,
    onStop: () -> Unit,
    onSelectSession: (() -> Unit)?
) {
    val colors = AntigravityTheme.colors
    val badgeTitle = when {
        task.isDaemon -> "常驻守护".loc
        task.toolName == "schedule" -> "定时任务".loc
        else -> "后台命令".loc
    }
    val badgeColor = when {
        task.isDaemon -> colors.accentBlue
        task.toolName == "schedule" -> colors.accentOrange
        else -> colors.accentIndigo
    }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(colors.surface)
            .border(1.dp, colors.border, RoundedCornerShape(12.dp))
            .padding(12.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        // 1. Header Row: Badge + Title + Elapsed + Stop Button
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            Text(
                text = badgeTitle,
                fontSize = 10.5.sp,
                fontWeight = FontWeight.SemiBold,
                color = badgeColor,
                maxLines = 1,
                softWrap = false,
                modifier = Modifier
                    .clip(CircleShape)
                    .background(badgeColor.copy(alpha = 0.14f))
                    .padding(horizontal = 7.dp, vertical = 2.dp)
            )
            Text(
                text = task.displayTitle,
                fontSize = 14.sp,
                fontWeight = FontWeight.SemiBold,
                color = colors.textPrimary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f)
            )
            task.elapsedText?.let { elapsed ->
                Text(
                    text = elapsed,
                    fontSize = 11.sp,
                    fontFamily = FontFamily.Monospace,
                    color = colors.textSecondary,
                    modifier = Modifier
                        .clip(CircleShape)
                        .background(colors.surfaceVariant)
                        .padding(horizontal = 6.dp, vertical = 2.dp)
                )
            }
            if (isStopping) {
                CircularProgressIndicator(
                    color = colors.accentRed,
                    strokeWidth = 2.dp,
                    modifier = Modifier.size(18.dp)
                )
            } else {
                Icon(
                    imageVector = Icons.Default.StopCircle,
                    contentDescription = "停止任务".loc,
                    tint = colors.accentRed,
                    modifier = Modifier
                        .size(22.dp)
                        .clip(CircleShape)
                        .clickable { onStop() }
                )
            }
        }

        // 2. Session & Workspace Row
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(8.dp))
                .background(colors.surfaceVariant.copy(alpha = 0.7f))
                .let { mod ->
                    if (!isCurrentSession && onSelectSession != null) {
                        mod.clickable { onSelectSession() }
                    } else mod
                }
                .padding(horizontal = 8.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(5.dp)
        ) {
            Icon(
                imageVector = if (isCurrentSession) Icons.Default.ChatBubble else Icons.Default.Folder,
                contentDescription = null,
                tint = colors.accentIndigo,
                modifier = Modifier.size(13.dp)
            )
            if (!task.workspaceName.isNullOrBlank()) {
                Text(
                    text = task.workspaceName,
                    fontSize = 11.5.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = colors.accentIndigo,
                    maxLines = 1
                )
                Text(
                    text = "·",
                    fontSize = 11.5.sp,
                    color = colors.textMuted
                )
            }
            Text(
                text = task.conversationTitle,
                fontSize = 12.sp,
                color = colors.textSecondary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f)
            )
            if (!isCurrentSession && onSelectSession != null) {
                Text(
                    text = "跳转会话 ›".loc,
                    fontSize = 11.sp,
                    fontWeight = FontWeight.Medium,
                    color = colors.accentIndigo,
                    maxLines = 1,
                    softWrap = false
                )
            }
        }

        // 3. Command Line + Action Buttons
        if (task.commandLine.isNotBlank()) {
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(8.dp))
                        .background(colors.codeBlockBg)
                        .padding(8.dp)
                ) {
                    Text(
                        text = task.commandLine,
                        fontSize = 11.5.sp,
                        fontFamily = FontFamily.Monospace,
                        color = colors.textPrimary,
                        maxLines = 3,
                        overflow = TextOverflow.Ellipsis
                    )
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(14.dp)
                ) {
                    Row(
                        modifier = Modifier
                            .clip(RoundedCornerShape(4.dp))
                            .clickable { onCopyCommand() }
                            .padding(vertical = 2.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp)
                    ) {
                        Icon(
                            imageVector = if (isCopied) Icons.Default.Check else Icons.Default.ContentCopy,
                            contentDescription = null,
                            tint = if (isCopied) colors.accentGreen else colors.textSecondary,
                            modifier = Modifier.size(13.dp)
                        )
                        Text(
                            text = if (isCopied) "已复制命令".loc else "复制命令".loc,
                            fontSize = 11.5.sp,
                            fontWeight = FontWeight.Medium,
                            color = if (isCopied) colors.accentGreen else colors.textSecondary
                        )
                    }

                    if (!task.logUri.isNullOrBlank()) {
                        Row(
                            modifier = Modifier
                                .clip(RoundedCornerShape(4.dp))
                                .clickable { onToggleLog() }
                                .padding(vertical = 2.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp)
                        ) {
                            Icon(
                                imageVector = Icons.AutoMirrored.Filled.Subject,
                                contentDescription = null,
                                tint = colors.accentIndigo,
                                modifier = Modifier.size(13.dp)
                            )
                            Text(
                                text = if (isLogExpanded) "收起终端日志".loc else "查看最新终端日志".loc,
                                fontSize = 11.5.sp,
                                fontWeight = FontWeight.Medium,
                                color = colors.accentIndigo
                            )
                        }
                    }

                    if (isLogExpanded) {
                        Spacer(modifier = Modifier.weight(1f))
                        Row(
                            modifier = Modifier
                                .clip(RoundedCornerShape(4.dp))
                                .clickable { onRefreshLog() }
                                .padding(vertical = 2.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(3.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.Refresh,
                                contentDescription = null,
                                tint = colors.textSecondary,
                                modifier = Modifier.size(12.dp)
                            )
                            Text(
                                text = "刷新".loc,
                                fontSize = 11.sp,
                                color = colors.textSecondary
                            )
                        }
                    }
                }
            }
        }

        // 4. Expanded Log Output Tail
        if (isLogExpanded) {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(max = 160.dp)
                    .clip(RoundedCornerShape(8.dp))
                    .background(colors.codeBlockBg)
                    .padding(8.dp)
            ) {
                if (isLoadingLog && logContent == null) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        CircularProgressIndicator(
                            color = colors.accentIndigo,
                            strokeWidth = 1.8.dp,
                            modifier = Modifier.size(14.dp)
                        )
                        Text(
                            text = "正在读取日志尾部...".loc,
                            fontSize = 11.5.sp,
                            color = colors.textSecondary
                        )
                    }
                } else {
                    val trimmed = logContent?.trim().orEmpty()
                    Text(
                        text = trimmed.ifEmpty { "（暂无终端日志输出）".loc },
                        fontSize = 11.sp,
                        fontFamily = FontFamily.Monospace,
                        color = colors.textPrimary,
                        modifier = Modifier.verticalScroll(rememberScrollState())
                    )
                }
            }
        }
    }
}

@Composable
private fun PluginUpdateCard(
    update: PluginUpdateItem,
    isUpgrading: Boolean,
    isDismissing: Boolean,
    onUpgrade: () -> Unit,
    onDismissUpdate: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val versionText = listOfNotNull(
        update.installedVersion?.takeIf { it.isNotBlank() }?.let { "v$it" },
        update.availableVersion?.takeIf { it.isNotBlank() }?.let { "v$it" }
    ).joinToString(" → ")

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .background(colors.surface)
            .border(0.5.dp, colors.border, RoundedCornerShape(10.dp))
            .padding(horizontal = 12.dp, vertical = 9.dp),
        verticalArrangement = Arrangement.spacedBy(6.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Column(modifier = Modifier.weight(1f).padding(end = 8.dp)) {
                Text(
                    text = update.name.ifBlank { update.pluginId },
                    color = colors.textPrimary,
                    fontSize = 13.5.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
                if (versionText.isNotEmpty()) {
                    Text(
                        text = versionText,
                        color = colors.accentIndigo,
                        fontSize = 11.sp,
                        fontFamily = FontFamily.Monospace,
                        maxLines = 1
                    )
                }
            }
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                Button(
                    enabled = !isUpgrading && !isDismissing,
                    onClick = onUpgrade,
                    contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                    modifier = Modifier.heightIn(min = 28.dp)
                ) {
                    if (isUpgrading) {
                        CircularProgressIndicator(modifier = Modifier.size(12.dp), strokeWidth = 1.5.dp)
                    } else {
                        Text("更新".loc, fontSize = 11.5.sp, maxLines = 1, softWrap = false)
                    }
                }
                OutlinedButton(
                    enabled = !isUpgrading && !isDismissing,
                    onClick = onDismissUpdate,
                    contentPadding = PaddingValues(horizontal = 8.dp, vertical = 4.dp),
                    modifier = Modifier.heightIn(min = 28.dp)
                ) {
                    if (isDismissing) {
                        CircularProgressIndicator(modifier = Modifier.size(12.dp), strokeWidth = 1.5.dp)
                    } else {
                        Text("忽略".loc, fontSize = 11.5.sp, color = colors.textSecondary, maxLines = 1, softWrap = false)
                    }
                }
            }
        }
        if (update.description.isNotBlank()) {
            Text(
                text = update.description,
                color = colors.textSecondary,
                fontSize = 12.sp,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis
            )
        }
    }
}

@Composable
private fun PluginCard(
    plugin: CascadePluginItem,
    isInstalling: Boolean,
    onInstall: () -> Unit,
    onOpenSwarm: (() -> Unit)? = null,
    onUninstall: (() -> Unit)? = null
) {
    val colors = AntigravityTheme.colors

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .background(colors.surface)
            .border(0.5.dp, colors.border, RoundedCornerShape(10.dp))
            .padding(12.dp),
        verticalArrangement = Arrangement.spacedBy(6.dp)
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
            modifier = Modifier.fillMaxWidth()
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                modifier = Modifier.weight(1f)
            ) {
                Text(
                    text = plugin.name,
                    color = colors.textPrimary,
                    fontSize = 14.5.sp,
                    fontWeight = FontWeight.Bold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false)
                )
                if (plugin.installed) {
                    Box(
                        modifier = Modifier
                            .clip(CircleShape)
                            .background(if (plugin.enabled) colors.accentGreen.copy(alpha = 0.12f) else colors.surfaceVariant)
                            .padding(horizontal = 6.dp, vertical = 2.dp)
                    ) {
                        Text(
                            text = if (plugin.enabled) "已启用".loc else "已停用".loc,
                            color = if (plugin.enabled) colors.accentGreen else colors.textSecondary,
                            fontSize = 10.5.sp,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            softWrap = false
                        )
                    }
                    if (!plugin.updateAvailableVersion.isNullOrBlank()) {
                        Box(
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(colors.accentIndigo.copy(alpha = 0.14f))
                                .padding(horizontal = 6.dp, vertical = 2.dp)
                        ) {
                            Text(
                                text = "${"有更新".loc} v${plugin.updateAvailableVersion}",
                                color = colors.accentIndigo,
                                fontSize = 10.5.sp,
                                fontWeight = FontWeight.Medium,
                                maxLines = 1,
                                softWrap = false
                            )
                        }
                    }
                }
            }

            if (!plugin.installed) {
                Button(
                    onClick = onInstall,
                    enabled = !isInstalling,
                    contentPadding = PaddingValues(horizontal = 12.dp, vertical = 4.dp),
                    modifier = Modifier.heightIn(min = 28.dp)
                ) {
                    if (isInstalling) {
                        CircularProgressIndicator(modifier = Modifier.size(12.dp), strokeWidth = 1.5.dp)
                    } else {
                        Text("安装".loc, fontSize = 11.5.sp, maxLines = 1, softWrap = false)
                    }
                }
            } else if (onOpenSwarm != null) {
                Row(horizontalArrangement = Arrangement.spacedBy(4.dp), verticalAlignment = Alignment.CenterVertically) {
                    Button(
                        onClick = onOpenSwarm,
                        contentPadding = PaddingValues(horizontal = 12.dp, vertical = 4.dp),
                        modifier = Modifier.heightIn(min = 28.dp)
                    ) {
                        Text("打开看板".loc, fontSize = 11.5.sp, maxLines = 1, softWrap = false)
                    }
                    if (onUninstall != null) {
                        IconButton(onClick = onUninstall, modifier = Modifier.size(28.dp)) {
                            Icon(Icons.Default.DeleteOutline, contentDescription = "卸载插件".loc, tint = colors.accentRed, modifier = Modifier.size(17.dp))
                        }
                    }
                }
            } else if (onUninstall != null) {
                IconButton(onClick = onUninstall, modifier = Modifier.size(28.dp)) {
                    Icon(Icons.Default.DeleteOutline, contentDescription = "卸载插件".loc, tint = colors.accentRed, modifier = Modifier.size(17.dp))
                }
            }
        }

        Text(
            text = plugin.effectiveId,
            color = colors.textSecondary,
            fontSize = 11.sp,
            fontFamily = FontFamily.Monospace
        )

        if (plugin.description.isNotBlank()) {
            Text(
                text = plugin.description,
                color = colors.textSecondary,
                fontSize = 12.5.sp,
                maxLines = 3,
                overflow = TextOverflow.Ellipsis
            )
        }
    }
}

@Composable
private fun AutomationCard(
    sidecar: AutomationSidecarItem,
    isManaging: Boolean,
    onOpenDetail: () -> Unit,
    onEditPrompt: () -> Unit,
    onDelete: () -> Unit,
    onToggle: () -> Unit,
    onRunNow: (() -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    val isRunning = sidecar.isRunning
    val hasError = sidecar.status.equals("ERROR", ignoreCase = true) || !sidecar.lastError.isNullOrBlank()
    var menuExpanded by remember { mutableStateOf(false) }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(14.dp))
            .background(colors.surface)
            .border(0.5.dp, colors.border, RoundedCornerShape(14.dp))
            .clickable { onOpenDetail() }
            .padding(14.dp),
        verticalArrangement = Arrangement.spacedBy(7.dp)
    ) {
        // Line 1: Title + Error badge + Run Now + Switch + Quick Overflow Menu
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
            modifier = Modifier.fillMaxWidth()
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                modifier = Modifier.weight(1f)
            ) {
                Text(
                    text = sidecar.name.ifBlank { sidecar.targetSidecarId },
                    color = colors.textPrimary,
                    fontSize = 15.sp,
                    fontWeight = FontWeight.Bold,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false)
                )
                if (hasError) {
                    Icon(
                        imageVector = Icons.Default.Error,
                        contentDescription = null,
                        tint = Color(0xFFF44336),
                        modifier = Modifier.size(15.dp)
                    )
                }
            }

            Spacer(modifier = Modifier.width(6.dp))

            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                if (isRunning && onRunNow != null) {
                    Box(
                        modifier = Modifier
                            .size(28.dp)
                            .clip(CircleShape)
                            .background(colors.accentIndigo.copy(alpha = 0.12f))
                            .clickable(enabled = !isManaging, onClick = onRunNow),
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            imageVector = Icons.Default.PlayArrow,
                            contentDescription = "立即运行".loc,
                            tint = colors.accentIndigo,
                            modifier = Modifier.size(16.dp)
                        )
                    }
                }
                if (isManaging) {
                    CircularProgressIndicator(
                        modifier = Modifier.size(18.dp).padding(2.dp),
                        strokeWidth = 2.dp,
                        color = colors.accentIndigo
                    )
                } else {
                    Switch(
                        checked = isRunning,
                        onCheckedChange = { onToggle() },
                        modifier = Modifier.height(28.dp)
                    )
                }
                Box {
                    IconButton(
                        onClick = { menuExpanded = true },
                        modifier = Modifier.size(28.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.MoreVert,
                            contentDescription = "更多操作".loc,
                            tint = colors.textSecondary,
                            modifier = Modifier.size(17.dp)
                        )
                    }
                    DropdownMenu(
                        expanded = menuExpanded,
                        onDismissRequest = { menuExpanded = false },
                        containerColor = colors.surface
                    ) {
                        DropdownMenuItem(
                            text = { Text("编辑执行指令".loc) },
                            leadingIcon = { Icon(Icons.Default.Edit, contentDescription = null) },
                            onClick = {
                                menuExpanded = false
                                onEditPrompt()
                            }
                        )
                        DropdownMenuItem(
                            text = { Text("任务详情".loc) },
                            leadingIcon = { Icon(Icons.Default.Info, contentDescription = null) },
                            onClick = {
                                menuExpanded = false
                                onOpenDetail()
                            }
                        )
                        if (isRunning && onRunNow != null) {
                            DropdownMenuItem(
                                text = { Text("立即运行".loc) },
                                leadingIcon = { Icon(Icons.Default.PlayArrow, contentDescription = null) },
                                onClick = {
                                    menuExpanded = false
                                    onRunNow()
                                }
                            )
                        }
                        HorizontalDivider()
                        DropdownMenuItem(
                            text = { Text("删除任务".loc, color = Color(0xFFF44336)) },
                            leadingIcon = { Icon(Icons.Default.Delete, contentDescription = null, tint = Color(0xFFF44336)) },
                            onClick = {
                                menuExpanded = false
                                onDelete()
                            }
                        )
                    }
                }
            }
        }

        // Line 2: Schedule summary + Project tag
        if (!sidecar.cronExpression.isNullOrBlank() || !sidecar.projectName.isNullOrBlank()) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp)
            ) {
                if (!sidecar.cronExpression.isNullOrBlank()) {
                    Icon(
                        imageVector = Icons.Default.Schedule,
                        contentDescription = null,
                        tint = colors.textSecondary,
                        modifier = Modifier.size(11.dp)
                    )
                    Text(
                        text = AutomationCronHelper.humanSummary(sidecar.cronExpression),
                        color = colors.textSecondary,
                        fontSize = 11.5.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
                if (!sidecar.projectName.isNullOrBlank()) {
                    Text(
                        text = "· ${sidecar.projectName}",
                        color = colors.textSecondary,
                        fontSize = 11.5.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
        }

        // Line 2.5: Active startup / runtime error message (Antigravity 2.41 parity)
        val errText = sidecar.lastError?.trim().orEmpty()
        if (errText.isNotEmpty()) {
            Text(
                text = errText,
                color = colors.accentRed,
                fontSize = 11.5.sp,
                lineHeight = 16.sp,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis
            )
        }

        // Line 3: Next & Last Run Times (hide misleading nextRunAt when automation has active error)
        if ((!hasError && isRunning && !sidecar.nextRunAt.isNullOrBlank()) || !sidecar.lastRunAt.isNullOrBlank()) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(10.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                if (!hasError && isRunning && !sidecar.nextRunAt.isNullOrBlank()) {
                    Text(
                        text = "下次: %s".loc(sidecar.nextRunAt),
                        color = colors.textSecondary,
                        fontSize = 11.sp,
                        fontFamily = FontFamily.Monospace,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
                if (!sidecar.lastRunAt.isNullOrBlank()) {
                    Text(
                        text = "上次: %s".loc(sidecar.lastRunAt),
                        color = colors.textMuted,
                        fontSize = 11.sp,
                        fontFamily = FontFamily.Monospace,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
        }

        // Line 4: Prompt / Description preview
        val desc = sidecar.description.takeIf { !it.isNullOrBlank() } ?: sidecar.prompt
        if (!desc.isNullOrBlank()) {
            Text(
                text = desc,
                color = colors.textSecondary,
                fontSize = 12.5.sp,
                lineHeight = 17.sp,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis
            )
        }
    }
}
