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
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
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

import androidx.compose.runtime.MutableState

internal class McpSkillsSheetHost(
    val colors: com.antigravity.mobile.ui.theme.AntigravityColors,
    val context: android.content.Context,
    val haptic: com.antigravity.mobile.ui.util.HapticManager,
    val scope: kotlinx.coroutines.CoroutineScope,
    val prefs: PreferencesManager,
    val apiClient: ApiClient,
    val currentConversationId: String?,
    val rootConversationId: String? = null,
    val hasActiveSwarm: Boolean,
    val swarmBrief: SwarmBrief? = null,
    val isSwarmBannerVisible: Boolean = true,
    val confirmBeforeStop: Boolean,
    val onDismiss: () -> Unit,
    val onSelectConversation: ((cascadeId: String, title: String) -> Unit)?,
    val onTasksChanged: ((List<GlobalBackgroundTaskItem>) -> Unit)?,
    val onOpenSwarm: (() -> Unit)?,
    val onToggleSwarmBanner: (() -> Unit)? = null,
    val onOpenSidecarPanel: ((SidecarPanelLaunch) -> Unit)?,
    val onOpenGlobalMcpApp: ((PluginUIEntrypointItem) -> Unit)? = null,
    val globalUiEntrypoints: List<PluginUIEntrypointItem> = emptyList(),
    val refreshDevPreviewAction: (() -> Unit)? = null,
    val onCreateAutomationWithPrompt: (() -> Unit)?,
    val loadDataAction: () -> Unit,
    val fetchTaskLogAction: (GlobalBackgroundTaskItem) -> Unit,
    val stopSingleTaskAction: (GlobalBackgroundTaskItem) -> Unit,
    val stopAllTasksAction: (List<GlobalBackgroundTaskItem>) -> Unit,
    val handleMarketplaceFailureAction: (Throwable) -> Unit,
    val applyPluginsResponseAction: (CascadePluginsResponse) -> Unit,
    val loadMarketplaceAction: (query: String, clearDisabledState: Boolean) -> Unit,
    selectedTabState: MutableState<McpSkillsTab>,
    searchTextState: MutableState<String>,
    isLoadingState: MutableState<Boolean>,
    errorMessageState: MutableState<String?>,
    mcpServersState: MutableState<List<McpServerState>>,
    skillsState: MutableState<List<SkillInfo>>,
    pluginsState: MutableState<List<CascadePluginItem>>,
    pluginUpdatesState: MutableState<List<PluginUpdateItem>>,
    pluginProvidersState: MutableState<List<PluginAuthProviderItem>>,
    pluginPermissionGrantsState: MutableState<List<PluginPermissionGrantItem>>,
    val revokingGrantKeys: androidx.compose.runtime.snapshots.SnapshotStateList<String>,
    val upgradingPluginIds: androidx.compose.runtime.snapshots.SnapshotStateList<String>,
    val dismissingUpdateIds: androidx.compose.runtime.snapshots.SnapshotStateList<String>,
    automationsState: MutableState<List<AutomationSidecarItem>>,
    automationEventsState: MutableState<List<AutomationEventItem>>,
    backgroundTasksState: MutableState<List<GlobalBackgroundTaskItem>>,
    expandedServersState: MutableState<Set<String>>,
    expandedToolsState: MutableState<Set<String>>,
    viewingSkillState: MutableState<SkillInfo?>,
    val installingPluginIds: androidx.compose.runtime.snapshots.SnapshotStateList<String>,
    val managingAutomationNames: androidx.compose.runtime.snapshots.SnapshotStateList<String>,
    memoriesState: MutableState<List<MemoryRuleItem>>,
    showMemoriesPanelState: MutableState<Boolean>,
    editingMemoryState: MutableState<MemoryRuleItem?>,
    pendingDeleteMemoryState: MutableState<MemoryRuleItem?>,
    showNewAutomationDialogState: MutableState<Boolean>,
    selectedAutomationIdState: MutableState<String?>,
    selectedAutomationOpenPromptState: MutableState<Boolean>,
    pendingDeleteAutomationState: MutableState<AutomationSidecarItem?>,
    automationActionErrorState: MutableState<String?>,
    isRefreshingMcpState: MutableState<Boolean>,
    marketplaceItemsState: MutableState<List<MarketplaceItem>>,
    isLoadingMarketplaceState: MutableState<Boolean>,
    hasLoadedMarketplaceState: MutableState<Boolean>,
    lastMarketplaceQueryState: MutableState<String?>,
    marketplaceDisabledReasonState: MutableState<String?>,
    marketplaceErrorState: MutableState<String?>,
    pendingUninstallPluginState: MutableState<CascadePluginItem?>,
    oauthDialogTitleState: MutableState<String>,
    oauthDialogResponseState: MutableState<OAuthStartResponse?>,
    oauthDialogMcpServerState: MutableState<String?>,
    expandedLogTaskIdsState: MutableState<Set<String>>,
    taskLogsState: MutableState<Map<String, String>>,
    loadingLogTaskIdsState: MutableState<Set<String>>,
    stoppingTaskIdsState: MutableState<Set<String>>,
    copiedTaskIdState: MutableState<String?>,
    pendingStopTaskState: MutableState<GlobalBackgroundTaskItem?>,
    pendingStopAllTasksState: MutableState<List<GlobalBackgroundTaskItem>?>,
    devPreviewPortsState: MutableState<List<DevPreviewPortInfo>> = mutableStateOf(emptyList()),
    isLoadingDevPreviewPortsState: MutableState<Boolean> = mutableStateOf(false),
    manualPreviewPortInputState: MutableState<String> = mutableStateOf(""),
) {
    var selectedTab: McpSkillsTab by selectedTabState
    var searchText: String by searchTextState
    var isLoading: Boolean by isLoadingState
    var errorMessage: String? by errorMessageState
    var mcpServers: List<McpServerState> by mcpServersState
    var skills: List<SkillInfo> by skillsState
    var plugins: List<CascadePluginItem> by pluginsState
    var pluginUpdates: List<PluginUpdateItem> by pluginUpdatesState
    var pluginProviders: List<PluginAuthProviderItem> by pluginProvidersState
    var pluginPermissionGrants: List<PluginPermissionGrantItem> by pluginPermissionGrantsState
    var automations: List<AutomationSidecarItem> by automationsState
    var automationEvents: List<AutomationEventItem> by automationEventsState
    var backgroundTasks: List<GlobalBackgroundTaskItem> by backgroundTasksState
    var expandedServers: Set<String> by expandedServersState
    var expandedTools: Set<String> by expandedToolsState
    var viewingSkill: SkillInfo? by viewingSkillState
    var memories: List<MemoryRuleItem> by memoriesState
    var showMemoriesPanel: Boolean by showMemoriesPanelState
    var editingMemory: MemoryRuleItem? by editingMemoryState
    var pendingDeleteMemory: MemoryRuleItem? by pendingDeleteMemoryState
    var showNewAutomationDialog: Boolean by showNewAutomationDialogState
    var selectedAutomationId: String? by selectedAutomationIdState
    var selectedAutomationOpenPrompt: Boolean by selectedAutomationOpenPromptState
    var pendingDeleteAutomation: AutomationSidecarItem? by pendingDeleteAutomationState
    var automationActionError: String? by automationActionErrorState
    var isRefreshingMcp: Boolean by isRefreshingMcpState
    var marketplaceItems: List<MarketplaceItem> by marketplaceItemsState
    var isLoadingMarketplace: Boolean by isLoadingMarketplaceState
    var hasLoadedMarketplace: Boolean by hasLoadedMarketplaceState
    var lastMarketplaceQuery: String? by lastMarketplaceQueryState
    var marketplaceDisabledReason: String? by marketplaceDisabledReasonState
    var marketplaceError: String? by marketplaceErrorState
    var pendingUninstallPlugin: CascadePluginItem? by pendingUninstallPluginState
    var oauthDialogTitle: String by oauthDialogTitleState
    var oauthDialogResponse: OAuthStartResponse? by oauthDialogResponseState
    var oauthDialogMcpServer: String? by oauthDialogMcpServerState
    var expandedLogTaskIds: Set<String> by expandedLogTaskIdsState
    var taskLogs: Map<String, String> by taskLogsState
    var loadingLogTaskIds: Set<String> by loadingLogTaskIdsState
    var stoppingTaskIds: Set<String> by stoppingTaskIdsState
    var copiedTaskId: String? by copiedTaskIdState
    var pendingStopTask: GlobalBackgroundTaskItem? by pendingStopTaskState
    var pendingStopAllTasks: List<GlobalBackgroundTaskItem>? by pendingStopAllTasksState
    var devPreviewPorts: List<DevPreviewPortInfo> by devPreviewPortsState
    var isLoadingDevPreviewPorts: Boolean by isLoadingDevPreviewPortsState
    var manualPreviewPortInput: String by manualPreviewPortInputState

    fun loadData() = loadDataAction()
    fun fetchTaskLog(task: GlobalBackgroundTaskItem) = fetchTaskLogAction(task)
    fun stopSingleTask(task: GlobalBackgroundTaskItem) = stopSingleTaskAction(task)
    fun stopAllTasks(tasks: List<GlobalBackgroundTaskItem>) = stopAllTasksAction(tasks)
    fun handleMarketplaceFailure(err: Throwable) = handleMarketplaceFailureAction(err)
    fun applyPluginsResponse(resp: CascadePluginsResponse) = applyPluginsResponseAction(resp)
    fun loadMarketplace(query: String, clearDisabledState: Boolean = false) =
        loadMarketplaceAction(query, clearDisabledState)
}

@Composable
internal fun BoxScope.McpSkillsMcpTabContent(host: McpSkillsSheetHost) = with(host) {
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
            itemsIndexed(
                filteredServers,
                key = { index, server -> "mcp_${index}_${server.spec.serverName}" }
            ) { _, server ->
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
}

@Composable
internal fun BoxScope.McpSkillsSkillsTabContent(host: McpSkillsSheetHost) = with(host) {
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
            itemsIndexed(
                filteredSkills,
                key = { index, skill -> "skill_${index}_${skill.name}" }
            ) { _, skill ->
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
}

@Composable
internal fun BoxScope.McpSkillsPluginsTabContent(host: McpSkillsSheetHost) = with(host) {
    // Plugins Tab
    val trimmedQuery = searchText.trim()
    val query = trimmedQuery.lowercase()
    val filteredPlugins = remember(plugins, query) {
        if (query.isEmpty()) plugins
        else plugins.filter { p ->
            p.name.lowercase().contains(query) ||
            p.effectiveId.lowercase().contains(query) ||
            p.description.lowercase().contains(query)
        }
    }
    val hasQueriedCurrentInput = hasLoadedMarketplace && lastMarketplaceQuery == trimmedQuery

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
                                        applyPluginsResponse(it)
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

            if (filteredPlugins.isEmpty()) {
                item(key = "plugins_empty_card") {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(10.dp))
                            .background(colors.surface)
                            .border(0.5.dp, colors.border, RoundedCornerShape(10.dp))
                            .padding(vertical = 22.dp, horizontal = 16.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.Extension,
                            contentDescription = null,
                            tint = colors.textSecondary,
                            modifier = Modifier.size(26.dp)
                        )
                        Text(
                            text = "暂无插件或未找到匹配项".loc,
                            fontSize = 13.5.sp,
                            color = colors.textSecondary
                        )
                    }
                }
            } else {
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
                    val matchingGlobalMcpApp = remember(plugin, globalUiEntrypoints) {
                        if (!isSwarmPlugin &&
                            plugin.installed &&
                            plugin.enabled &&
                            !plugin.blockedByOrgPolicy &&
                            !plugin.needsReview &&
                            plugin.webUiSidecarId.isNullOrBlank()
                        ) {
                            globalUiEntrypoints.firstOrNull { ep ->
                                !ep.isSidecarWebUi && (
                                    ep.pluginId.equals(pid, ignoreCase = true) ||
                                    ep.pluginId.equals(plugin.id, ignoreCase = true) ||
                                    ep.pluginName.equals(plugin.name, ignoreCase = true)
                                )
                            }
                        } else {
                            null
                        }
                    }
                    McpPluginCard(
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
                                    applyPluginsResponse(it)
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
                        onOpenWebPanel = when {
                            !isSwarmPlugin &&
                                plugin.installed &&
                                plugin.enabled &&
                                !plugin.blockedByOrgPolicy &&
                                !plugin.needsReview &&
                                !plugin.webUiSidecarId.isNullOrBlank() &&
                                onOpenSidecarPanel != null -> {
                                {
                                    val cid = currentConversationId?.trim()
                                    val isDraft = cid.isNullOrBlank() || cid.startsWith("local_draft_") || cid.startsWith("draft_")
                                    val launch = SidecarUrlHelper.buildLaunchForSidecarId(
                                        sidecarId = plugin.webUiSidecarId.trim(),
                                        title = plugin.webUiLabel?.trim()?.takeIf { it.isNotEmpty() } ?: plugin.name,
                                        cascadeId = cid,
                                        isDraft = isDraft,
                                        isDarkTheme = colors.isDark
                                    )
                                    if (launch != null) {
                                        haptic.light()
                                        onOpenSidecarPanel(launch)
                                    }
                                }
                            }
                            matchingGlobalMcpApp != null && onOpenGlobalMcpApp != null -> {
                                {
                                    haptic.light()
                                    onOpenGlobalMcpApp(matchingGlobalMcpApp)
                                }
                            }
                            else -> null
                        },
                        onUninstall = if (plugin.installed) {
                            { pendingUninstallPlugin = plugin }
                        } else null
                    )
                }
            }

            // Agent Marketplace Discovery & Search (always visible so empty/error states & manual search work)
            item(key = "marketplace_header") {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(top = 8.dp, bottom = 2.dp),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Text(
                        text = if (trimmedQuery.isEmpty()) "插件市场推荐".loc else "插件市场搜索结果".loc,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = colors.textSecondary
                    )
                    TextButton(
                        enabled = !isLoadingMarketplace,
                        onClick = {
                            haptic.light()
                            loadMarketplace(searchText, true)
                        },
                        contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp),
                        modifier = Modifier.heightIn(min = 26.dp)
                    ) {
                        if (isLoadingMarketplace) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(12.dp),
                                strokeWidth = 1.5.dp,
                                color = colors.accentIndigo
                            )
                            Spacer(modifier = Modifier.width(5.dp))
                        }
                        Text(
                            text = if (isLoadingMarketplace) "加载中...".loc else "搜索市场".loc,
                            fontSize = 11.5.sp,
                            fontWeight = FontWeight.Medium,
                            color = if (isLoadingMarketplace) colors.textMuted else colors.accentIndigo
                        )
                    }
                }
            }

            if (marketplaceDisabledReason != null) {
                item(key = "marketplace_disabled_banner") {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(10.dp))
                            .background(colors.accentOrange.copy(alpha = 0.10f))
                            .border(0.5.dp, colors.accentOrange.copy(alpha = 0.35f), RoundedCornerShape(10.dp))
                            .padding(horizontal = 12.dp, vertical = 9.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.Lock,
                            contentDescription = null,
                            tint = colors.accentOrange,
                            modifier = Modifier.size(16.dp)
                        )
                        Text(
                            text = marketplaceDisabledReason.orEmpty(),
                            color = colors.accentOrange,
                            fontSize = 12.sp,
                            lineHeight = 16.sp,
                            modifier = Modifier.weight(1f)
                        )
                        TextButton(
                            enabled = !isLoadingMarketplace,
                            onClick = {
                                haptic.light()
                                loadMarketplace(searchText, true)
                            },
                            contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp),
                            modifier = Modifier.heightIn(min = 28.dp)
                        ) {
                            Text(
                                text = "重试".loc,
                                fontSize = 11.5.sp,
                                fontWeight = FontWeight.Medium,
                                color = colors.accentIndigo
                            )
                        }
                    }
                }
            } else if (isLoadingMarketplace && marketplaceItems.isEmpty()) {
                item(key = "marketplace_loading_row") {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(10.dp))
                            .background(colors.surface)
                            .border(0.5.dp, colors.border, RoundedCornerShape(10.dp))
                            .padding(horizontal = 12.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(16.dp),
                            strokeWidth = 2.dp,
                            color = colors.accentIndigo
                        )
                        Text(
                            text = "正在查询官方插件市场...".loc,
                            color = colors.textSecondary,
                            fontSize = 13.sp
                        )
                    }
                }
            } else {
                if (marketplaceError != null) {
                    item(key = "marketplace_error_banner") {
                        val errMsg = marketplaceError.orEmpty()
                        val defaultTitle = "加载插件市场失败".loc
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(10.dp))
                                .background(colors.accentOrange.copy(alpha = 0.10f))
                                .border(0.5.dp, colors.accentOrange.copy(alpha = 0.35f), RoundedCornerShape(10.dp))
                                .padding(horizontal = 12.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.Warning,
                                contentDescription = null,
                                tint = colors.accentOrange,
                                modifier = Modifier.size(16.dp)
                            )
                            Column(
                                modifier = Modifier.weight(1f),
                                verticalArrangement = Arrangement.spacedBy(2.dp)
                            ) {
                                Text(
                                    text = defaultTitle,
                                    color = colors.textPrimary,
                                    fontSize = 12.5.sp,
                                    fontWeight = FontWeight.SemiBold
                                )
                                if (errMsg.isNotBlank() && errMsg != defaultTitle) {
                                    Text(
                                        text = errMsg,
                                        color = colors.textSecondary,
                                        fontSize = 11.5.sp,
                                        lineHeight = 15.sp
                                    )
                                }
                            }
                            OutlinedButton(
                                enabled = !isLoadingMarketplace,
                                onClick = {
                                    haptic.light()
                                    loadMarketplace(searchText, true)
                                },
                                contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                                modifier = Modifier.heightIn(min = 28.dp)
                            ) {
                                Text(
                                    text = "重试".loc,
                                    fontSize = 11.5.sp,
                                    fontWeight = FontWeight.Medium,
                                    color = colors.accentIndigo
                                )
                            }
                        }
                    }
                }

                if (marketplaceItems.isEmpty()) {
                    if (marketplaceError == null) {
                        item(key = "marketplace_empty_row") {
                            if (hasQueriedCurrentInput) {
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(RoundedCornerShape(10.dp))
                                        .background(colors.surface)
                                        .border(0.5.dp, colors.border, RoundedCornerShape(10.dp))
                                        .padding(horizontal = 12.dp, vertical = 11.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                                ) {
                                    Icon(
                                        imageVector = if (trimmedQuery.isEmpty()) Icons.Default.Storefront else Icons.Default.Search,
                                        contentDescription = null,
                                        tint = colors.textSecondary,
                                        modifier = Modifier.size(16.dp)
                                    )
                                    Column(
                                        modifier = Modifier.weight(1f),
                                        verticalArrangement = Arrangement.spacedBy(2.dp)
                                    ) {
                                        Text(
                                            text = "未找到市场插件".loc,
                                            color = colors.textSecondary,
                                            fontSize = 13.5.sp,
                                            fontWeight = FontWeight.Medium
                                        )
                                        if (trimmedQuery.isNotEmpty()) {
                                            Text(
                                                text = trimmedQuery,
                                                color = colors.textMuted,
                                                fontSize = 11.5.sp,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis
                                            )
                                        }
                                    }
                                    OutlinedButton(
                                        enabled = !isLoadingMarketplace,
                                        onClick = {
                                            haptic.light()
                                            loadMarketplace(searchText, true)
                                        },
                                        contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp),
                                        modifier = Modifier.heightIn(min = 28.dp)
                                    ) {
                                        Text(
                                            text = "重试".loc,
                                            fontSize = 11.5.sp,
                                            fontWeight = FontWeight.Medium,
                                            color = colors.accentIndigo
                                        )
                                    }
                                }
                            } else {
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(RoundedCornerShape(10.dp))
                                        .background(colors.surface)
                                        .border(0.5.dp, colors.border, RoundedCornerShape(10.dp))
                                        .clickable(enabled = !isLoadingMarketplace) {
                                            haptic.light()
                                            loadMarketplace(searchText, true)
                                        }
                                        .padding(horizontal = 12.dp, vertical = 12.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.Default.Storefront,
                                        contentDescription = null,
                                        tint = colors.accentIndigo,
                                        modifier = Modifier.size(16.dp)
                                    )
                                    Text(
                                        text = if (trimmedQuery.isEmpty()) {
                                            "点击浏览官方精选插件".loc
                                        } else {
                                            "在官方市场中搜索「%s」".loc(trimmedQuery)
                                        },
                                        color = colors.accentIndigo,
                                        fontSize = 13.5.sp,
                                        fontWeight = FontWeight.Medium
                                    )
                                }
                            }
                        }
                    }
                } else {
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
                                                    applyPluginsResponse(it)
                                                }
                                                if (marketplaceDisabledReason == null && (hasLoadedMarketplace || marketplaceItems.isNotEmpty())) {
                                                    loadMarketplace(searchText, false)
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
}

@Composable
internal fun BoxScope.McpSkillsAutomationsTabContent(host: McpSkillsSheetHost) = with(host) {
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
                itemsIndexed(
                    scheduledAutomations,
                    key = { index, sidecar -> "sched_${index}_${sidecar.targetSidecarId}" }
                ) { _, sidecar ->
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
                itemsIndexed(
                    pausedAutomations,
                    key = { index, sidecar -> "paused_${index}_${sidecar.targetSidecarId}" }
                ) { _, sidecar ->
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
}

@Composable
internal fun BoxScope.McpSkillsTasksTabContent(host: McpSkillsSheetHost) = with(host) {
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

    if (isLoading && backgroundTasks.isEmpty() && devPreviewPorts.isEmpty()) {
        Box(
            modifier = Modifier.fillMaxSize(),
            contentAlignment = Alignment.Center
        ) {
            CircularProgressIndicator(
                color = colors.accentIndigo,
                modifier = Modifier.size(32.dp)
            )
        }
    } else {
        val currentTasks = remember(filteredTasks, currentConversationId) {
            filteredTasks.filter { it.conversationId == currentConversationId }
        }
        val otherTasks = remember(filteredTasks, currentConversationId) {
            filteredTasks.filter { it.conversationId != currentConversationId }
        }

        fun submitManualPort() {
            val port = manualPreviewPortInput.trim().toIntOrNull()
            val launch = port?.let { DevPreviewUrlHelper.buildLaunchForPort(it) }
            if (launch == null) {
                Toast.makeText(
                    context,
                    "请输入有效的白名单开发端口（如 3000、5173、8080）".loc,
                    Toast.LENGTH_SHORT
                ).show()
                return
            }
            haptic.light()
            manualPreviewPortInput = ""
            onOpenSidecarPanel?.invoke(launch)
        }

        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            verticalArrangement = Arrangement.spacedBy(10.dp),
            contentPadding = PaddingValues(top = 4.dp, bottom = 84.dp)
        ) {
            if (query.isEmpty()) {
                val brief = swarmBrief
                if (hasActiveSwarm && brief != null && brief.active) {
                    item(key = "current_session_swarm_section") {
                        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            Text(
                                text = "当前会话蜂群".loc,
                                fontSize = 12.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = colors.textMuted,
                                modifier = Modifier.padding(horizontal = 4.dp)
                            )
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(14.dp))
                                    .background(colors.surface)
                                    .border(0.8.dp, colors.border.copy(alpha = 0.65f), RoundedCornerShape(14.dp))
                                    .padding(horizontal = 12.dp, vertical = 10.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(10.dp)
                            ) {
                                SwarmPixelBee(
                                    name = "coordinator",
                                    pose = if (brief.workingCount > 0) SwarmBeePose.WORKING else SwarmBeePose.LANDED,
                                    size = 32.dp
                                )
                                Column(
                                    modifier = Modifier.weight(1f),
                                    verticalArrangement = Arrangement.spacedBy(2.dp)
                                ) {
                                    Text(
                                        text = brief.title.ifBlank { "蜂群协作".loc },
                                        fontSize = 13.5.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        color = colors.textPrimary,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                    val statusText = when {
                                        brief.isLive -> "${brief.workingCount}/${brief.totalMembers} ${"活跃".loc} · #${brief.latestSeq}"
                                        brief.totalMembers > 0 -> "${"已静默".loc} · ${brief.totalMembers} · #${brief.latestSeq}"
                                        else -> "${"已静默".loc} · #${brief.latestSeq}"
                                    }
                                    Text(
                                        text = statusText,
                                        fontSize = 11.5.sp,
                                        color = colors.textSecondary,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        style = TextStyle(fontFeatureSettings = "tnum")
                                    )
                                }
                                if (onToggleSwarmBanner != null) {
                                    Box(
                                        modifier = Modifier
                                            .clip(CircleShape)
                                            .background(
                                                if (isSwarmBannerVisible) colors.surfaceVariant
                                                else colors.accentIndigo.copy(alpha = 0.12f)
                                            )
                                            .clickable {
                                                haptic.light()
                                                onToggleSwarmBanner.invoke()
                                                onDismiss()
                                            }
                                            .padding(horizontal = 9.dp, vertical = 5.dp)
                                    ) {
                                        Text(
                                            text = if (isSwarmBannerVisible) "藏横幅".loc else "显横幅".loc,
                                            fontSize = 11.5.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            color = if (isSwarmBannerVisible) colors.textSecondary else colors.accentIndigo,
                                            maxLines = 1,
                                            softWrap = false
                                        )
                                    }
                                }
                                if (onOpenSwarm != null) {
                                    Button(
                                        onClick = {
                                            haptic.light()
                                            onDismiss()
                                            onOpenSwarm.invoke()
                                        },
                                        contentPadding = PaddingValues(horizontal = 11.dp, vertical = 4.dp),
                                        colors = ButtonDefaults.buttonColors(
                                            containerColor = colors.accentIndigo,
                                            contentColor = Color.White
                                        ),
                                        modifier = Modifier.heightIn(min = 28.dp)
                                    ) {
                                        Text(
                                            text = "打开看板".loc,
                                            fontSize = 11.5.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            maxLines = 1,
                                            softWrap = false
                                        )
                                    }
                                }
                            }
                        }
                    }
                }
                item(key = "local_dev_preview_section") {
                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 4.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Text(
                                text = "本地预览".loc,
                                fontSize = 12.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = colors.textMuted,
                                modifier = Modifier.weight(1f)
                            )
                            if (isLoadingDevPreviewPorts) {
                                CircularProgressIndicator(
                                    color = colors.accentIndigo,
                                    strokeWidth = 1.6.dp,
                                    modifier = Modifier.size(14.dp)
                                )
                            } else {
                                Icon(
                                    imageVector = Icons.Default.Refresh,
                                    contentDescription = "刷新".loc,
                                    tint = colors.textMuted,
                                    modifier = Modifier
                                        .size(16.dp)
                                        .clip(CircleShape)
                                        .clickable {
                                            haptic.light()
                                            refreshDevPreviewAction?.invoke()
                                        }
                                )
                            }
                        }

                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(12.dp))
                                .background(colors.surface)
                                .border(0.5.dp, colors.border, RoundedCornerShape(12.dp))
                        ) {
                            // 1. Auto-detected live dev server ports
                            devPreviewPorts.forEach { item ->
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .padding(horizontal = 12.dp, vertical = 10.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                                ) {
                                    Box(
                                        modifier = Modifier
                                            .size(32.dp)
                                            .clip(RoundedCornerShape(8.dp))
                                            .background(colors.accentIndigo.copy(alpha = 0.14f)),
                                        contentAlignment = Alignment.Center
                                    ) {
                                        Icon(
                                            imageVector = Icons.Default.Computer,
                                            contentDescription = null,
                                            tint = colors.accentIndigo,
                                            modifier = Modifier.size(16.dp)
                                        )
                                    }
                                    Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                        Row(
                                            verticalAlignment = Alignment.CenterVertically,
                                            horizontalArrangement = Arrangement.spacedBy(6.dp)
                                        ) {
                                            Text(
                                                text = item.displayHost,
                                                color = colors.textPrimary,
                                                fontSize = 13.5.sp,
                                                fontWeight = FontWeight.SemiBold,
                                                fontFamily = FontFamily.Monospace,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis,
                                                modifier = Modifier.weight(1f, fill = false)
                                            )
                                            if (item.hmrLikely) {
                                                Text(
                                                    text = "HMR",
                                                    color = Color(0xFF14B8A6),
                                                    fontSize = 9.5.sp,
                                                    fontWeight = FontWeight.Bold,
                                                    fontFamily = FontFamily.Monospace,
                                                    modifier = Modifier
                                                        .clip(RoundedCornerShape(99.dp))
                                                        .background(Color(0xFF14B8A6).copy(alpha = 0.14f))
                                                        .padding(horizontal = 5.dp, vertical = 1.dp)
                                                )
                                            }
                                        }
                                        Text(
                                            text = "${item.framework} · ${item.title}",
                                            color = colors.textSecondary,
                                            fontSize = 11.5.sp,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                    }
                                    Box(
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(99.dp))
                                            .background(colors.accentIndigo)
                                            .clickable {
                                                haptic.light()
                                                DevPreviewUrlHelper.buildLaunchForPort(
                                                    port = item.port,
                                                    title = item.title
                                                )?.let { onOpenSidecarPanel?.invoke(it) }
                                            }
                                            .padding(horizontal = 12.dp, vertical = 5.dp)
                                    ) {
                                        Text(
                                            text = "预览".loc,
                                            color = Color.White,
                                            fontSize = 12.sp,
                                            fontWeight = FontWeight.SemiBold
                                        )
                                    }
                                }
                                HorizontalDivider(thickness = 0.5.dp, color = colors.separator.copy(alpha = 0.5f))
                            }

                            // 2. Manual local port entry
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .padding(horizontal = 12.dp, vertical = 9.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                            ) {
                                Text(
                                    text = "#",
                                    color = colors.textMuted,
                                    fontSize = 14.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    fontFamily = FontFamily.Monospace,
                                    modifier = Modifier.width(20.dp),
                                    textAlign = TextAlign.Center
                                )
                                BasicTextField(
                                    value = manualPreviewPortInput,
                                    onValueChange = { next ->
                                        manualPreviewPortInput = next.filter { it.isDigit() }.take(5)
                                    },
                                    singleLine = true,
                                    textStyle = TextStyle(
                                        color = colors.textPrimary,
                                        fontSize = 13.5.sp,
                                        fontFamily = FontFamily.Monospace
                                    ),
                                    cursorBrush = SolidColor(colors.accentIndigo),
                                    keyboardOptions = KeyboardOptions(
                                        keyboardType = KeyboardType.Number,
                                        imeAction = ImeAction.Go
                                    ),
                                    keyboardActions = KeyboardActions(onGo = { submitManualPort() }),
                                    decorationBox = { inner ->
                                        if (manualPreviewPortInput.isEmpty()) {
                                            Text(
                                                text = "输入本地端口，如 3000 / 5173".loc,
                                                color = colors.textMuted,
                                                fontSize = 13.sp,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis
                                            )
                                        }
                                        inner()
                                    },
                                    modifier = Modifier.weight(1f)
                                )
                                Box(
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(99.dp))
                                        .background(colors.accentIndigo.copy(alpha = 0.14f))
                                        .clickable { submitManualPort() }
                                        .padding(horizontal = 11.dp, vertical = 5.dp)
                                ) {
                                    Text(
                                        text = "打开".loc,
                                        color = colors.accentIndigo,
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.SemiBold
                                    )
                                }
                            }
                        }

                        Text(
                            text = "仅代理电脑端白名单 localhost 开发端口（经既有 E2EE 隧道加密）。".loc,
                            color = colors.textMuted,
                            fontSize = 11.sp,
                            lineHeight = 15.sp,
                            modifier = Modifier.padding(horizontal = 4.dp)
                        )
                    }
                }
            }

            if (filteredTasks.isEmpty()) {
                item(key = "empty_background_tasks") {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 24.dp, vertical = 28.dp),
                        horizontalAlignment = Alignment.CenterHorizontally
                    ) {
                        Text(
                            text = ">_",
                            fontSize = 22.sp,
                            fontFamily = FontFamily.Monospace,
                            fontWeight = FontWeight.Bold,
                            color = colors.textMuted
                        )
                        Spacer(modifier = Modifier.height(8.dp))
                        Text(
                            text = if (query.isEmpty()) "当前没有正在运行的后台任务".loc else "未找到匹配的后台任务".loc,
                            fontSize = 13.5.sp,
                            fontWeight = FontWeight.Medium,
                            color = colors.textSecondary
                        )
                        if (query.isEmpty()) {
                            Spacer(modifier = Modifier.height(4.dp))
                            Text(
                                text = "各会话中执行的后台终端命令、常驻开发服务器与定时任务会实时汇总在此处".loc,
                                fontSize = 11.5.sp,
                                color = colors.textMuted,
                                textAlign = TextAlign.Center
                            )
                        }
                    }
                }
            }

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
                itemsIndexed(
                    currentTasks,
                    key = { index, task -> "cur_task_${index}_${task.uniqueId}" }
                ) { _, task ->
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
                itemsIndexed(
                    otherTasks,
                    key = { index, task -> "other_task_${index}_${task.uniqueId}" }
                ) { _, task ->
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

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun McpSkillsSheetHost.McpSkillsSheetDialogs() {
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
                                if (marketplaceDisabledReason == null && (hasLoadedMarketplace || marketplaceItems.isNotEmpty())) {
                                    loadMarketplace(searchText, false)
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
            cascadeId = rootConversationId?.takeIf { it.isNotBlank() } ?: currentConversationId,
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
