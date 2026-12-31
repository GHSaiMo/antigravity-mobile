package com.antigravity.mobile.ui.screen

import com.antigravity.mobile.ui.util.L10n
import com.antigravity.mobile.ui.util.loc
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.PointerInputChange
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.input.pointer.util.VelocityTracker
import androidx.compose.ui.layout.LayoutCoordinates
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.layout
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalHapticFeedback
import com.antigravity.mobile.data.model.GatewayProfile
import com.antigravity.mobile.data.service.GatewayProfileStore
import com.antigravity.mobile.data.service.GatewaySwitcher
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.systemGestureExclusion
import androidx.compose.ui.res.painterResource
import com.antigravity.mobile.R
import com.antigravity.mobile.data.service.ApiClient
import com.antigravity.mobile.data.service.AppUpdateInstaller
import com.antigravity.mobile.data.service.AppUpdateState
import com.antigravity.mobile.data.service.cloneGitHubRepo
import com.antigravity.mobile.data.service.createProjectWorkspace
import com.antigravity.mobile.data.service.createWorktreeSession
import com.antigravity.mobile.ui.util.rememberHaptic
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.CallSplit
import androidx.compose.material.icons.automirrored.filled.NavigateNext
import androidx.compose.material.icons.automirrored.outlined.LiveHelp
import androidx.compose.material.icons.filled.*
import androidx.compose.material.icons.outlined.Cloud
import androidx.compose.material3.*
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.material3.pulltorefresh.rememberPullToRefreshState
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import kotlinx.coroutines.flow.distinctUntilChanged
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalTextToolbar
import androidx.compose.ui.text.PlatformTextStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.zIndex
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch
import kotlin.math.abs
import kotlin.math.roundToInt
import kotlin.math.sign
import com.antigravity.mobile.data.model.CockpitQuotaResponse
import com.antigravity.mobile.data.model.ConversationItem
import com.antigravity.mobile.data.model.ProjectItem
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.ui.components.*
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.viewmodel.ConversationListUiState
import com.antigravity.mobile.ui.viewmodel.ConversationListViewModel
import com.antigravity.mobile.ui.viewmodel.StatusFilterCounts
import com.antigravity.mobile.ui.viewmodel.StatusQuickFilter
import com.antigravity.mobile.ui.viewmodel.WorkspaceFilter
import com.antigravity.mobile.ui.viewmodel.WorkspaceFilterOption
import com.antigravity.mobile.ui.viewmodel.WorkspaceSection
import com.antigravity.mobile.ui.viewmodel.formatConversationDeleteConfirmBody

import androidx.compose.runtime.MutableIntState
import androidx.compose.runtime.MutableState

internal class ConversationListModalHost(
    val viewModel: ConversationListViewModel,
    val uiState: ConversationListUiState,
    val selectedWorkspaceFilter: com.antigravity.mobile.ui.viewmodel.WorkspaceFilter?,
    val archivedCount: Int,
    val conversationSortOrder: String,
    val groupConversationsByWorkspace: Boolean,
    val workspaceSections: List<WorkspaceSection>,
    val screenContext: android.content.Context,
    val p3Scope: kotlinx.coroutines.CoroutineScope,
    val haptic: com.antigravity.mobile.ui.util.HapticManager,
    val gwStore: GatewayProfileStore?,
    val colors: com.antigravity.mobile.ui.theme.AppColors,
    val isRefreshing: Boolean,
    val onSelectConversation: (cascadeId: String, title: String, isNew: Boolean, isUnread: Boolean, status: com.antigravity.mobile.data.model.ConversationStatus, lastModifiedTime: String?) -> Unit,
    val onNavigateToPair: () -> Unit,
    val openSettings: (Boolean, String?) -> Unit,
    val startNewConversationInSection: (WorkspaceSection) -> Unit,
    val showQuotaSheetState: MutableState<Boolean>,
    val showBackgroundTasksSheetState: MutableState<Boolean>,
    val mcpSkillsInitialTabState: MutableState<McpSkillsTab>,
    val showNewConvSheetState: MutableState<Boolean>,
    val pendingMarkAllReadItemsState: MutableState<List<ConversationItem>>,
    val showMarkAllReadConfirmationState: MutableState<Boolean>,
    val onConfirmMarkAllRead: (List<ConversationItem>) -> Unit,
    val activeGlobalPluginEntrypointState: MutableState<com.antigravity.mobile.data.model.PluginUIEntrypointItem?>,
    val unavailablePluginPromptState: MutableState<Pair<com.antigravity.mobile.data.service.HomeBottomPluginTarget, Boolean>?>,
    val rebindPluginSlotIsRightState: MutableState<Boolean?>,
    val onOpenHomePanelTab: (McpSkillsTab) -> Unit,
    val hasMultipleGateways: Boolean,
    val longPressedFolderSectionState: MutableState<WorkspaceSection?>,
    val showEasterEggState: MutableState<Boolean>,
    val renamingItemState: MutableState<ConversationItem?>,
    val renameTextState: MutableState<String>,
    val deletingItemState: MutableState<ConversationItem?>,
    val pinningItemState: MutableState<ConversationItem?>,
    val archivingItemState: MutableState<ConversationItem?>,
    val movingProjectConversationState: MutableState<ConversationItem?>,
    val archivingProjectTargetState: MutableState<Pair<String, String>?>,
    val longPressedItemState: MutableState<ConversationItem?>,
    val showArchivedModalState: MutableState<Boolean>,
    val editingAliasProjectState: MutableState<ProjectItem?>,
    val aliasInputTextState: MutableState<String>,
    val copyToastMessageState: MutableState<String?>,
    val copyToastTokenState: MutableIntState,
    val renamingGatewayState: MutableState<GatewayProfile?>,
    val renameGatewayTextState: MutableState<String>,
    val removingGatewayState: MutableState<GatewayProfile?>
) {
    var showQuotaSheet by showQuotaSheetState
    var showBackgroundTasksSheet by showBackgroundTasksSheetState
    var mcpSkillsInitialTab by mcpSkillsInitialTabState
    var showNewConvSheet by showNewConvSheetState
    var pendingMarkAllReadItems by pendingMarkAllReadItemsState
    var showMarkAllReadConfirmation by showMarkAllReadConfirmationState
    var activeGlobalPluginEntrypoint by activeGlobalPluginEntrypointState
    var unavailablePluginPrompt by unavailablePluginPromptState
    var rebindPluginSlotIsRight by rebindPluginSlotIsRightState
    var longPressedFolderSection by longPressedFolderSectionState
    var showEasterEgg by showEasterEggState
    var renamingItem by renamingItemState
    var renameText by renameTextState
    var deletingItem by deletingItemState
    var pinningItem by pinningItemState
    var archivingItem by archivingItemState
    var movingProjectConversation by movingProjectConversationState
    var archivingProjectTarget by archivingProjectTargetState
    var longPressedItem by longPressedItemState
    var showArchivedModal by showArchivedModalState
    var editingAliasProject by editingAliasProjectState
    var aliasInputText by aliasInputTextState
    var copyToastMessage by copyToastMessageState
    var copyToastToken by copyToastTokenState
    var renamingGateway by renamingGatewayState
    var renameGatewayText by renameGatewayTextState
    var removingGateway by removingGatewayState
}

@OptIn(ExperimentalMaterial3Api::class, ExperimentalFoundationApi::class)
@Composable
internal fun ConversationListModalHost.ConversationListModals() {
    // Rename Gateway Dialog
    renamingGateway?.let { target ->
        AlertDialog(
            onDismissRequest = { renamingGateway = null },
            title = { Text("重命名主机".loc, color = colors.textPrimary, fontWeight = FontWeight.Bold) },
            text = {
                OutlinedTextField(
                    value = renameGatewayText,
                    onValueChange = { renameGatewayText = it },
                    placeholder = { Text("输入主机名称".loc, color = colors.textSecondary) },
                    singleLine = true,
                    colors = OutlinedTextFieldDefaults.colors(
                        focusedContainerColor = colors.surface,
                        unfocusedContainerColor = colors.surface,
                        focusedBorderColor = colors.accentIndigo,
                        unfocusedBorderColor = colors.border,
                        focusedTextColor = colors.textPrimary,
                        unfocusedTextColor = colors.textPrimary
                    ),
                    modifier = Modifier.fillMaxWidth()
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        if (renameGatewayText.isNotBlank()) {
                            gwStore?.renameProfile(target.id, renameGatewayText)
                        }
                        renamingGateway = null
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo)
                ) {
                    Text("保存".loc)
                }
            },
            dismissButton = {
                TextButton(
                    onClick = { renamingGateway = null },
                    colors = ButtonDefaults.textButtonColors(contentColor = colors.textSecondary)
                ) {
                    Text("取消".loc)
                }
            },
            containerColor = colors.surface
        )
    }

    // Remove Gateway Confirmation Dialog
    removingGateway?.let { target ->
        AlertDialog(
            onDismissRequest = { removingGateway = null },
            title = { Text("移除主机".loc, color = colors.textPrimary, fontWeight = FontWeight.Bold) },
            text = {
                Text(
                    text = "确定移除「%s」吗？将通知该网关解绑此设备并清除该主机的本地缓存。".loc(target.resolvedDisplayName),
                    color = colors.textSecondary,
                    fontSize = 14.sp
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        removingGateway = null
                        if (target.id == gwStore?.activeProfileId) {
                            onNavigateToPair()
                        } else {
                            gwStore?.removeProfile(target.id)
                        }
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentRed)
                ) {
                    Text("移除".loc)
                }
            },
            dismissButton = {
                TextButton(
                    onClick = { removingGateway = null },
                    colors = ButtonDefaults.textButtonColors(contentColor = colors.textSecondary)
                ) {
                    Text("取消".loc)
                }
            },
            containerColor = colors.surface
        )
    }

    // Sheets & Dialogs
    if (showEasterEgg) {
        EasterEggDialog(
            onDismiss = { showEasterEgg = false }
        )
    }

    if (showQuotaSheet) {
        val sheetQuotaData by viewModel.quotaData.collectAsStateWithLifecycle()
        val sheetIsRefreshingQuota by viewModel.isRefreshingQuota.collectAsStateWithLifecycle()
        val sheetShowWeeklyPaceCursor by viewModel.prefs.weeklyPaceCursorFlow.collectAsStateWithLifecycle()
        val sheetSelectedQuotaBucket by viewModel.prefs.selectedQuotaBucketFlow.collectAsStateWithLifecycle()
        val sheetIsEmailMasked by viewModel.prefs.cockpitEmailMaskedFlow.collectAsStateWithLifecycle()
        val sheetTokenHistory by viewModel.tokenHistory.collectAsStateWithLifecycle()
        val sheetIsLoadingTokenHistory by viewModel.isLoadingTokenHistory.collectAsStateWithLifecycle()
        val sheetSwitchingAccountId by viewModel.switchingAccountId.collectAsStateWithLifecycle()
        val sheetSwitchAccountError by viewModel.switchAccountError.collectAsStateWithLifecycle()
        AccountQuotaSheet(
            quotaData = sheetQuotaData,
            isRefreshing = sheetIsRefreshingQuota,
            showWeeklyPaceCursor = sheetShowWeeklyPaceCursor,
            selectedQuotaBucket = sheetSelectedQuotaBucket,
            onSelectQuotaBucket = { viewModel.prefs.selectedQuotaBucket = it },
            isMasked = sheetIsEmailMasked,
            onToggleMask = { viewModel.prefs.cockpitEmailMasked = !sheetIsEmailMasked },
            tokenHistory = sheetTokenHistory,
            isLoadingTokenHistory = sheetIsLoadingTokenHistory,
            onLoadTokenHistory = { force -> viewModel.loadTokenHistory(force) },
            onLazyRefresh = { viewModel.refreshQuotas(lazy = true) },
            onRefresh = { viewModel.refreshQuotas(lazy = false) },
            onSwitchAccount = { viewModel.switchCockpitAccount(it) },
            onClaimBankedReset = { resetId, requestId -> viewModel.claimBankedQuotaReset(resetId, requestId) },
            switchingAccountId = sheetSwitchingAccountId,
            switchAccountError = sheetSwitchAccountError,
            onDismissSwitchError = { viewModel.clearSwitchAccountError() },
            onDismiss = { showQuotaSheet = false }
        )
    }

    if (showBackgroundTasksSheet) {
        McpSkillsSheet(
            initialTab = mcpSkillsInitialTab,
            entrypointStore = viewModel.pluginUIEntrypointStore,
            onSelectConversation = { cascadeId, title ->
                val known = viewModel.getConversation(cascadeId)
                onSelectConversation(
                    cascadeId,
                    known?.displayTitle ?: title.ifBlank { "会话详情".loc },
                    false,
                    known?.isUnread ?: false,
                    known?.status ?: com.antigravity.mobile.data.model.ConversationStatus.RUNNING,
                    known?.lastModifiedTime
                )
            },
            onTasksChanged = { viewModel.updateGlobalBackgroundTasks(it) },
            onCreateAutomationWithPrompt = {
                showBackgroundTasksSheet = false
                val automationCmd = com.antigravity.mobile.data.model.SlashCommandOption(
                    name = "automation",
                    title = "automation",
                    description = "交互式创建定时自动化任务".loc,
                    icon = "schedule",
                    kind = "skill"
                )
                val draftSession = viewModel.createLocalDraftSession(
                    project = ProjectItem.PURE_CHAT,
                    draftText = "引导我创建一个定时自动化任务".loc,
                    draftSlashCommands = listOf(automationCmd)
                )
                onSelectConversation(draftSession.id, "新对话".loc, true, false, com.antigravity.mobile.data.model.ConversationStatus.IDLE, null)
            },
            onDismiss = { showBackgroundTasksSheet = false }
        )
    }

    if (showNewConvSheet) {
        val sheetProjects by viewModel.projects.collectAsStateWithLifecycle()
        val sheetIsLoadingProjects by viewModel.isLoadingProjects.collectAsStateWithLifecycle()
        val sheetProjectsError by viewModel.projectsError.collectAsStateWithLifecycle()
        NewConversationSheet(
            projects = sheetProjects,
            isLoading = sheetIsLoadingProjects,
            errorMessage = sheetProjectsError,
            onRefreshProjects = { viewModel.loadProjects() },
            onSelectProject = { project ->
                showNewConvSheet = false
                viewModel.prefs.recordLastUsedQuickNewWorkspace(project)
                val draftSession = viewModel.createLocalDraftSession(project)
                val title = if (project.isPureChat) (if (project.isCloud) "云端对话".loc else "新对话".loc) else project.displayName
                onSelectConversation(draftSession.id, title, true, false, com.antigravity.mobile.data.model.ConversationStatus.IDLE, null)
            },
            onEditProjectAlias = { project ->
                editingAliasProject = project
                aliasInputText = project.alias ?: ""
            },
            onArchiveProject = { project ->
                val pid = project.rawId?.trim().orEmpty()
                if (pid.isNotEmpty() && pid != "outside-of-project") {
                    archivingProjectTarget = pid to project.displayName
                }
            },
            onStartWorktreeSession = { project ->
                showNewConvSheet = false
                p3Scope.launch {
                    val resp = ApiClient.defaultInstance?.createWorktreeSession(
                        repoUri = project.uri,
                        workspacePath = project.path
                    )?.getOrNull()
                    if (resp?.ok == true && !resp.cascadeId.isNullOrBlank()) {
                        viewModel.refresh()
                        onSelectConversation(
                            resp.cascadeId,
                            "${project.displayName} (Worktree)",
                            false,
                            false,
                            com.antigravity.mobile.data.model.ConversationStatus.IDLE,
                            null
                        )
                    } else {
                        val draftSession = viewModel.createLocalDraftSession(project)
                        onSelectConversation(draftSession.id, project.displayName, true, false, com.antigravity.mobile.data.model.ConversationStatus.IDLE, null)
                    }
                }
            },
            onDismiss = { showNewConvSheet = false }
        )
    }

    // Long-Press Workspace Folder Context Dialog (G2: New / Filter / Pin / Move / Reset / Collapse All)
    longPressedFolderSection?.let { section ->
        val sectionsSnapshot = workspaceSections
        val allCollapsedNow = viewModel.areAllFoldersCollapsed(sectionsSnapshot)
        val canMoveUp = viewModel.canMoveFolder(section.folderId, down = false, sections = sectionsSnapshot)
        val canMoveDown = viewModel.canMoveFolder(section.folderId, down = true, sections = sectionsSnapshot)
        AlertDialog(
            onDismissRequest = { longPressedFolderSection = null },
            containerColor = colors.surface,
            title = {
                Text(
                    text = section.displayName,
                    color = colors.textPrimary,
                    fontWeight = FontWeight.Bold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    fontSize = 16.sp
                )
            },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                    if (section.supportsProjectActions) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(8.dp))
                                .clickable {
                                    longPressedFolderSection = null
                                    startNewConversationInSection(section)
                                }
                                .padding(horizontal = 8.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            Icon(Icons.Default.Add, contentDescription = null, tint = colors.accentIndigo, modifier = Modifier.size(18.dp))
                            Text("在此工作区新建会话".loc, fontSize = 14.5.sp, color = colors.textPrimary)
                        }
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(8.dp))
                                .clickable {
                                    longPressedFolderSection = null
                                    haptic.light()
                                    val targetFilter = if (section.isPureChat) {
                                        WorkspaceFilter.Chat
                                    } else {
                                        WorkspaceFilter.Workspace(section.workspaceName)
                                    }
                                    viewModel.selectWorkspaceFilter(targetFilter)
                                }
                                .padding(horizontal = 8.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            Icon(Icons.Default.FilterList, contentDescription = null, tint = colors.textSecondary, modifier = Modifier.size(18.dp))
                            Text("仅看此工作区".loc, fontSize = 14.5.sp, color = colors.textPrimary)
                        }
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(8.dp))
                                .clickable {
                                    longPressedFolderSection = null
                                    haptic.light()
                                    viewModel.togglePinFolder(section.folderId)
                                }
                                .padding(horizontal = 8.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.PushPin,
                                contentDescription = null,
                                tint = if (section.isPinned) colors.accentOrange else colors.textSecondary,
                                modifier = Modifier.size(18.dp)
                            )
                            Text(
                                text = if (section.isPinned) "取消置顶工作区".loc else "置顶工作区".loc,
                                fontSize = 14.5.sp,
                                color = colors.textPrimary
                            )
                        }
                        if (canMoveUp) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(8.dp))
                                    .clickable {
                                        longPressedFolderSection = null
                                        haptic.light()
                                        viewModel.moveFolder(section.folderId, down = false, sections = sectionsSnapshot)
                                    }
                                    .padding(horizontal = 8.dp, vertical = 10.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(10.dp)
                            ) {
                                Icon(Icons.Default.ArrowUpward, contentDescription = null, tint = colors.textSecondary, modifier = Modifier.size(18.dp))
                                Text("上移工作区".loc, fontSize = 14.5.sp, color = colors.textPrimary)
                            }
                        }
                        if (canMoveDown) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(8.dp))
                                    .clickable {
                                        longPressedFolderSection = null
                                        haptic.light()
                                        viewModel.moveFolder(section.folderId, down = true, sections = sectionsSnapshot)
                                    }
                                    .padding(horizontal = 8.dp, vertical = 10.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(10.dp)
                            ) {
                                Icon(Icons.Default.ArrowDownward, contentDescription = null, tint = colors.textSecondary, modifier = Modifier.size(18.dp))
                                Text("下移工作区".loc, fontSize = 14.5.sp, color = colors.textPrimary)
                            }
                        }
                        if (viewModel.hasCustomFolderOrder) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(8.dp))
                                    .clickable {
                                        longPressedFolderSection = null
                                        haptic.light()
                                        viewModel.resetCustomFolderOrder()
                                    }
                                    .padding(horizontal = 8.dp, vertical = 10.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(10.dp)
                            ) {
                                Icon(Icons.Default.Refresh, contentDescription = null, tint = colors.textSecondary, modifier = Modifier.size(18.dp))
                                Text("恢复默认工作区顺序".loc, fontSize = 14.5.sp, color = colors.textPrimary)
                            }
                        }
                        if (conversationSortOrder == PreferencesManager.SORT_ORDER_CREATED && section.hasCustomOrder) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(8.dp))
                                    .clickable {
                                        longPressedFolderSection = null
                                        haptic.light()
                                        viewModel.resetManualOrderForFolder(section.folderId)
                                    }
                                    .padding(horizontal = 8.dp, vertical = 10.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(10.dp)
                            ) {
                                Icon(Icons.Default.Refresh, contentDescription = null, tint = colors.textSecondary, modifier = Modifier.size(18.dp))
                                Text("恢复默认创建时间顺序".loc, fontSize = 14.5.sp, color = colors.textPrimary)
                            }
                        }
                    }
                    if (sectionsSnapshot.size > 1) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(8.dp))
                                .clickable {
                                    longPressedFolderSection = null
                                    haptic.light()
                                    viewModel.toggleAllFoldersCollapse(sectionsSnapshot)
                                }
                                .padding(horizontal = 8.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            Icon(
                                imageVector = if (allCollapsedNow) Icons.Default.UnfoldMore else Icons.Default.UnfoldLess,
                                contentDescription = null,
                                tint = colors.textSecondary,
                                modifier = Modifier.size(18.dp)
                            )
                            Text(
                                text = when {
                                    section.supportsProjectActions && allCollapsedNow -> "展开全部工作区".loc
                                    section.supportsProjectActions -> "折叠全部工作区".loc
                                    allCollapsedNow -> "全部展开".loc
                                    else -> "全部收起".loc
                                },
                                fontSize = 14.5.sp,
                                color = colors.textPrimary
                            )
                        }
                    }
                    val folderProjectId = section.projectId?.trim()?.takeIf { it.isNotEmpty() && it != "outside-of-project" }
                    if (!section.isPureChat && folderProjectId != null) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(8.dp))
                                .clickable {
                                    longPressedFolderSection = null
                                    haptic.light()
                                    archivingProjectTarget = folderProjectId to section.displayName
                                }
                                .padding(horizontal = 8.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            Icon(Icons.Default.Inventory2, contentDescription = null, tint = colors.textSecondary, modifier = Modifier.size(18.dp))
                            Text("归档项目".loc, fontSize = 14.5.sp, color = colors.textPrimary)
                        }
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { longPressedFolderSection = null }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }

    // Unified Long-Press Conversation Context Dialog (Rename / Pin / Mute / Reorder / Archive / Delete)
    longPressedItem?.let { item ->
        AlertDialog(
            onDismissRequest = { longPressedItem = null },
            containerColor = colors.surface,
            title = {
                Text(
                    text = item.displayTitle,
                    color = colors.textPrimary,
                    fontWeight = FontWeight.Bold,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    fontSize = 16.sp
                )
            },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                    if (!item.isSideQuestion) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(8.dp))
                                .clickable {
                                    val target = item
                                    longPressedItem = null
                                    renamingItem = target
                                    renameText = target.title
                                }
                                .padding(horizontal = 8.dp, vertical = 11.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            Icon(Icons.Default.Edit, contentDescription = null, tint = colors.textSecondary, modifier = Modifier.size(18.dp))
                            Text("重命名会话".loc, fontSize = 14.5.sp, color = colors.textPrimary)
                        }
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(8.dp))
                                .clickable {
                                    val target = item
                                    longPressedItem = null
                                    haptic.light()
                                    viewModel.togglePinConversation(target.id)
                                }
                                .padding(horizontal = 8.dp, vertical = 11.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            Icon(
                                imageVector = Icons.Default.PushPin,
                                contentDescription = null,
                                tint = if (item.isPinned) colors.accentOrange else colors.textSecondary,
                                modifier = Modifier.size(18.dp)
                            )
                            Text(if (item.isPinned) "取消置顶".loc else "置顶会话".loc, fontSize = 14.5.sp, color = colors.textPrimary)
                        }
                        if (!item.isDraft) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(8.dp))
                                    .clickable {
                                        val target = item
                                        longPressedItem = null
                                        haptic.light()
                                        viewModel.toggleMuteConversation(target.id)
                                    }
                                    .padding(horizontal = 8.dp, vertical = 11.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(10.dp)
                            ) {
                                Icon(
                                    imageVector = if (item.isMuted) Icons.Default.NotificationsActive else Icons.Default.NotificationsOff,
                                    contentDescription = null,
                                    tint = colors.textSecondary,
                                    modifier = Modifier.size(18.dp)
                                )
                                Text(if (item.isMuted) "取消静音".loc else "静音通知".loc, fontSize = 14.5.sp, color = colors.textPrimary)
                            }
                        }
                        if (groupConversationsByWorkspace || selectedWorkspaceFilter != null) {
                            if (viewModel.canMoveConversationInFolder(item, down = false)) {
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(RoundedCornerShape(8.dp))
                                        .clickable {
                                            val target = item
                                            longPressedItem = null
                                            haptic.light()
                                            viewModel.moveConversationInFolder(target, down = false)
                                        }
                                        .padding(horizontal = 8.dp, vertical = 11.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                                ) {
                                    Icon(Icons.Default.ArrowUpward, contentDescription = null, tint = colors.textSecondary, modifier = Modifier.size(18.dp))
                                    Text("上移会话".loc, fontSize = 14.5.sp, color = colors.textPrimary)
                                }
                            }
                            if (viewModel.canMoveConversationInFolder(item, down = true)) {
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(RoundedCornerShape(8.dp))
                                        .clickable {
                                            val target = item
                                            longPressedItem = null
                                            haptic.light()
                                            viewModel.moveConversationInFolder(target, down = true)
                                        }
                                        .padding(horizontal = 8.dp, vertical = 11.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(10.dp)
                                ) {
                                    Icon(Icons.Default.ArrowDownward, contentDescription = null, tint = colors.textSecondary, modifier = Modifier.size(18.dp))
                                    Text("下移会话".loc, fontSize = 14.5.sp, color = colors.textPrimary)
                                }
                            }
                        }
                        if (!item.isDraft) {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(8.dp))
                                    .clickable {
                                        val target = item
                                        longPressedItem = null
                                        haptic.light()
                                        viewModel.loadProjects()
                                        movingProjectConversation = target
                                    }
                                    .padding(horizontal = 8.dp, vertical = 11.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(10.dp)
                            ) {
                                Icon(Icons.Default.Folder, contentDescription = null, tint = colors.textSecondary, modifier = Modifier.size(18.dp))
                                Text("移至项目".loc, fontSize = 14.5.sp, color = colors.textPrimary)
                            }
                        }
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(8.dp))
                                .clickable {
                                    val target = item
                                    longPressedItem = null
                                    archivingItem = target
                                }
                                .padding(horizontal = 8.dp, vertical = 11.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            Icon(Icons.Default.Inventory2, contentDescription = null, tint = colors.textSecondary, modifier = Modifier.size(18.dp))
                            Text(if (item.isArchived) "取消归档".loc else "归档会话".loc, fontSize = 14.5.sp, color = colors.textPrimary)
                        }
                    }
                    if (!item.isDraft && !item.isSideQuestion && !item.isArchived && !item.status.needsAction && !item.status.isError && !item.isWorking) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(8.dp))
                                .clickable {
                                    val target = item
                                    longPressedItem = null
                                    haptic.light()
                                    viewModel.setConversationUnread(target.id, !target.isUnread)
                                }
                                .padding(horizontal = 8.dp, vertical = 11.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            Icon(
                                imageVector = if (item.isUnread) Icons.Default.MarkEmailRead else Icons.Default.MarkEmailUnread,
                                contentDescription = null,
                                tint = colors.textSecondary,
                                modifier = Modifier.size(18.dp)
                            )
                            Text(if (item.isUnread) "标为已读".loc else "标为未读".loc, fontSize = 14.5.sp, color = colors.textPrimary)
                        }
                    }
                    if (!item.isDraft && item.id.isNotBlank()) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(8.dp))
                                .clickable {
                                    val targetId = item.id.trim()
                                    longPressedItem = null
                                    if (targetId.isNotEmpty()) {
                                        val cm = screenContext.getSystemService(android.content.Context.CLIPBOARD_SERVICE) as? android.content.ClipboardManager
                                        cm?.setPrimaryClip(android.content.ClipData.newPlainText("Conversation ID", targetId))
                                        haptic.light()
                                        copyToastMessage = "已复制会话 ID".loc
                                        copyToastToken++
                                    }
                                }
                                .padding(horizontal = 8.dp, vertical = 11.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            Icon(Icons.Default.ContentCopy, contentDescription = null, tint = colors.textSecondary, modifier = Modifier.size(18.dp))
                            Text("复制会话 ID".loc, fontSize = 14.5.sp, color = colors.textPrimary)
                        }
                    }
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(8.dp))
                            .clickable {
                                val target = item
                                longPressedItem = null
                                deletingItem = target
                            }
                            .padding(horizontal = 8.dp, vertical = 11.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        Icon(Icons.Default.Delete, contentDescription = null, tint = colors.accentRed, modifier = Modifier.size(18.dp))
                        Text("删除".loc, fontSize = 14.5.sp, color = colors.accentRed)
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { longPressedItem = null }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }

    // Dedicated Modal Sheet for Archived Conversations (prevents in-place main list context switch)
    if (showArchivedModal) {
        ArchivedConversationsModalDialog(
            viewModel = viewModel,
            archivedCount = archivedCount,
            onDismiss = { showArchivedModal = false },
            onSelectConversation = onSelectConversation
        )
    }

    // Confirm Archive Project Dialog (Antigravity 2.40.0 SetProjectArchived)
    archivingProjectTarget?.let { (pid, name) ->
        AlertDialog(
            onDismissRequest = { archivingProjectTarget = null },
            containerColor = colors.surface,
            title = {
                Text(
                    text = "确认归档项目「%s」？".loc(name),
                    color = colors.textPrimary,
                    fontWeight = FontWeight.Bold,
                    fontSize = 16.sp
                )
            },
            text = {
                Text(
                    text = "归档后该项目将移入「已归档项目」，随时可取消归档恢复。".loc,
                    color = colors.textSecondary,
                    fontSize = 13.5.sp
                )
            },
            confirmButton = {
                TextButton(onClick = {
                    val targetId = pid
                    archivingProjectTarget = null
                    haptic.light()
                    viewModel.setProjectArchived(targetId, archived = true) { ok ->
                        copyToastMessage = if (ok) "已归档项目".loc else "归档项目失败".loc
                        copyToastToken++
                    }
                }) {
                    Text("归档项目".loc, color = colors.accentIndigo, fontWeight = FontWeight.SemiBold)
                }
            },
            dismissButton = {
                TextButton(onClick = { archivingProjectTarget = null }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }

    // Move Conversation to Project Picker Dialog (Antigravity 2.40.0)
    movingProjectConversation?.let { target ->
        val allProjects by viewModel.projects.collectAsStateWithLifecycle()
        val isLoadingProjs by viewModel.isLoadingProjects.collectAsStateWithLifecycle()
        val currentPid = target.projectId?.trim().orEmpty()
        val selectableProjects = remember(allProjects) {
            allProjects.filter { p ->
                val rid = p.rawId?.trim().orEmpty()
                rid.isNotEmpty() && rid != "outside-of-project" && !p.archived
            }
        }
        AlertDialog(
            onDismissRequest = { movingProjectConversation = null },
            containerColor = colors.surface,
            title = {
                Text(
                    text = "移至项目".loc,
                    color = colors.textPrimary,
                    fontWeight = FontWeight.Bold,
                    fontSize = 16.sp
                )
            },
            text = {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(max = 380.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    if (currentPid.isNotEmpty() && currentPid != "outside-of-project") {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(10.dp))
                                .background(colors.background)
                                .border(0.6.dp, colors.border, RoundedCornerShape(10.dp))
                                .clickable {
                                    movingProjectConversation = null
                                    haptic.light()
                                    viewModel.moveConversationToProject(target, "outside-of-project") { ok ->
                                        copyToastMessage = if (ok) "已移出项目".loc else "移动会话到项目失败".loc
                                        copyToastToken++
                                    }
                                }
                                .padding(horizontal = 11.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            Icon(Icons.Default.ChatBubbleOutline, contentDescription = null, tint = colors.textSecondary, modifier = Modifier.size(18.dp))
                            Column(modifier = Modifier.weight(1f)) {
                                Text("移出项目".loc, fontSize = 14.sp, fontWeight = FontWeight.SemiBold, color = colors.textPrimary)
                                Text("转为不关联项目的独立对话".loc, fontSize = 11.5.sp, color = colors.textSecondary, maxLines = 1, overflow = TextOverflow.Ellipsis)
                            }
                        }
                    }
                    when {
                        isLoadingProjs && selectableProjects.isEmpty() -> {
                            Box(modifier = Modifier.fillMaxWidth().padding(vertical = 24.dp), contentAlignment = Alignment.Center) {
                                CircularProgressIndicator(modifier = Modifier.size(20.dp), strokeWidth = 2.dp, color = colors.accentIndigo)
                            }
                        }
                        selectableProjects.isEmpty() -> {
                            Box(modifier = Modifier.fillMaxWidth().padding(vertical = 24.dp), contentAlignment = Alignment.Center) {
                                Text("暂无可移入的项目".loc, color = colors.textSecondary, fontSize = 13.sp)
                            }
                        }
                        else -> {
                            LazyColumn(
                                modifier = Modifier.fillMaxWidth().weight(1f, fill = false),
                                verticalArrangement = Arrangement.spacedBy(6.dp)
                            ) {
                                items(selectableProjects, key = { it.id }) { proj ->
                                    val pid = proj.rawId?.trim().orEmpty()
                                    val isCurrent = currentPid.isNotEmpty() && currentPid == pid
                                    Row(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .clip(RoundedCornerShape(10.dp))
                                            .background(colors.background)
                                            .border(0.6.dp, if (isCurrent) colors.accentIndigo.copy(alpha = 0.6f) else colors.border, RoundedCornerShape(10.dp))
                                            .clickable {
                                                movingProjectConversation = null
                                                if (!isCurrent) {
                                                    haptic.light()
                                                    viewModel.moveConversationToProject(target, pid) { ok ->
                                                        copyToastMessage = if (ok) "已移至「%s」".loc(proj.displayName) else "移动会话到项目失败".loc
                                                        copyToastToken++
                                                    }
                                                }
                                            }
                                            .padding(horizontal = 11.dp, vertical = 9.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                                    ) {
                                        Icon(
                                            imageVector = if (proj.isCloud) Icons.Outlined.Cloud else Icons.Default.Folder,
                                            contentDescription = null,
                                            tint = if (isCurrent) colors.accentIndigo else colors.textSecondary,
                                            modifier = Modifier.size(18.dp)
                                        )
                                        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(1.dp)) {
                                            Text(
                                                text = proj.displayName,
                                                fontSize = 14.sp,
                                                fontWeight = if (isCurrent) FontWeight.SemiBold else FontWeight.Medium,
                                                color = colors.textPrimary,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis
                                            )
                                            val sub = proj.path.ifBlank { proj.uri }
                                            if (sub.isNotBlank()) {
                                                Text(
                                                    text = sub,
                                                    fontSize = 11.sp,
                                                    color = colors.textSecondary,
                                                    maxLines = 1,
                                                    overflow = TextOverflow.Ellipsis
                                                )
                                            }
                                        }
                                        if (isCurrent) {
                                            Icon(Icons.Default.Check, contentDescription = null, tint = colors.accentIndigo, modifier = Modifier.size(16.dp))
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { movingProjectConversation = null }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }

    // Rename Conversation Dialog
    renamingItem?.let { item ->
        AlertDialog(
            onDismissRequest = { renamingItem = null },
            title = { Text("重命名会话".loc, color = colors.textPrimary, fontWeight = FontWeight.Bold) },
            text = {
                OutlinedTextField(
                    value = renameText,
                    onValueChange = { renameText = it },
                    singleLine = true,
                    colors = OutlinedTextFieldDefaults.colors(
                        focusedContainerColor = colors.surface,
                        unfocusedContainerColor = colors.surface,
                        focusedBorderColor = colors.accentIndigo,
                        unfocusedBorderColor = colors.border,
                        focusedTextColor = colors.textPrimary,
                        unfocusedTextColor = colors.textPrimary
                    ),
                    modifier = Modifier.fillMaxWidth()
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        if (renameText.isNotBlank()) {
                            viewModel.renameConversation(item.id, renameText)
                        }
                        renamingItem = null
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo)
                ) {
                    Text("保存".loc)
                }
            },
            dismissButton = {
                TextButton(
                    onClick = { renamingItem = null },
                    colors = ButtonDefaults.textButtonColors(contentColor = colors.textSecondary)
                ) {
                    Text("取消".loc)
                }
            },
            containerColor = colors.surface
        )
    }

    // Workspace Alias Dialog (matches rename conversation dialog structure)
    editingAliasProject?.let { project ->
        AlertDialog(
            onDismissRequest = { editingAliasProject = null },
            title = { Text("设置工作区备注".loc, color = colors.textPrimary, fontWeight = FontWeight.Bold) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        text = "原文件夹：%s".loc(project.name),
                        fontSize = 12.5.sp,
                        color = colors.textSecondary
                    )
                    OutlinedTextField(
                        value = aliasInputText,
                        onValueChange = { aliasInputText = it },
                        placeholder = { Text("输入中文备注（留空恢复默认）".loc, color = colors.textMuted) },
                        singleLine = true,
                        colors = OutlinedTextFieldDefaults.colors(
                            focusedContainerColor = colors.surface,
                            unfocusedContainerColor = colors.surface,
                            focusedBorderColor = colors.accentIndigo,
                            unfocusedBorderColor = colors.border,
                            focusedTextColor = colors.textPrimary,
                            unfocusedTextColor = colors.textPrimary
                        ),
                        modifier = Modifier.fillMaxWidth()
                    )
                }
            },
            confirmButton = {
                Button(
                    onClick = {
                        viewModel.updateProjectAlias(project, aliasInputText)
                        editingAliasProject = null
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo)
                ) {
                    Text("保存".loc)
                }
            },
            dismissButton = {
                TextButton(
                    onClick = { editingAliasProject = null },
                    colors = ButtonDefaults.textButtonColors(contentColor = colors.textSecondary)
                ) {
                    Text("取消".loc)
                }
            },
            containerColor = colors.surface
        )
    }

    // Delete Confirmation Dialog
    deletingItem?.let { item ->
        val deleteImpact = viewModel.deleteCascadeImpact(item.id)
        val deleteMessage = formatConversationDeleteConfirmBody(deleteImpact)
        AlertDialog(
            onDismissRequest = { deletingItem = null },
            title = { Text("确认删除此会话吗？".loc, color = colors.textPrimary, fontWeight = FontWeight.Bold) },
            text = {
                Text(
                    deleteMessage,
                    color = if (deleteImpact.hasSideBranches) colors.textPrimary else colors.textSecondary
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        viewModel.deleteConversation(item.id)
                        deletingItem = null
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentRed)
                ) {
                    Text("删除".loc)
                }
            },
            dismissButton = {
                TextButton(onClick = { deletingItem = null }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            },
            containerColor = colors.surface
        )
    }

    // Pin / Unpin Confirmation Dialog
    pinningItem?.let { item ->
        val isCurrentlyPinned = item.isPinned
        val pinTitle = if (isCurrentlyPinned) "取消置顶".loc else "置顶会话".loc
        val pinMessage = if (isCurrentlyPinned) {
            "确定取消置顶此会话吗？".loc
        } else {
            "确定置顶此会话吗？\n置顶后该会话将固定显示在会话列表顶部。".loc
        }
        AlertDialog(
            onDismissRequest = { pinningItem = null },
            title = { Text(pinTitle, color = colors.textPrimary, fontWeight = FontWeight.Bold) },
            text = { Text(pinMessage, color = colors.textSecondary) },
            confirmButton = {
                Button(
                    onClick = {
                        haptic.medium()
                        viewModel.togglePinConversation(item.id)
                        pinningItem = null
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentOrange)
                ) {
                    Text(if (isCurrentlyPinned) "取消置顶".loc else "置顶".loc)
                }
            },
            dismissButton = {
                TextButton(onClick = { pinningItem = null }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            },
            containerColor = colors.surface
        )
    }

    // M2: Confirmation dialog when marking >= 5 pending unread conversations as read
    if (showMarkAllReadConfirmation && pendingMarkAllReadItems.isNotEmpty()) {
        val count = pendingMarkAllReadItems.size
        AlertDialog(
            onDismissRequest = {
                showMarkAllReadConfirmation = false
                pendingMarkAllReadItems = emptyList()
            },
            containerColor = colors.surface,
            title = {
                Text(
                    text = "将 %d 条未读会话全部标为已读？".loc(count),
                    color = colors.textPrimary,
                    fontWeight = FontWeight.Bold,
                    fontSize = 16.sp
                )
            },
            text = {
                Text(
                    text = "仅清理空闲未读提醒，不会影响待确认审批项。".loc,
                    color = colors.textSecondary,
                    fontSize = 14.sp
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        val targets = pendingMarkAllReadItems
                        showMarkAllReadConfirmation = false
                        pendingMarkAllReadItems = emptyList()
                        onConfirmMarkAllRead(targets)
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo)
                ) {
                    Text("全部标为已读 (%d)".loc(count))
                }
            },
            dismissButton = {
                TextButton(
                    onClick = {
                        showMarkAllReadConfirmation = false
                        pendingMarkAllReadItems = emptyList()
                    }
                ) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }

    // M4: Standalone Global MCP App / Sidecar Web UI Sheet
    activeGlobalPluginEntrypoint?.let { ep ->
        GlobalMcpAppSheet(
            entrypoint = ep,
            apiClient = viewModel.apiClient,
            isDemoMode = viewModel.prefs.isDemoMode,
            onDismiss = { activeGlobalPluginEntrypoint = null }
        )
    }

    // M3/M4: Unavailable custom plugin prompt when switching hosts or plugin disabled
    unavailablePluginPrompt?.let { (target, isRightSlot) ->
        AlertDialog(
            onDismissRequest = { unavailablePluginPrompt = null },
            containerColor = colors.surface,
            title = {
                Text(
                    text = "当前主机未启用「%s」".loc(target.title),
                    color = colors.textPrimary,
                    fontWeight = FontWeight.Bold,
                    fontSize = 16.sp
                )
            },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    Text(
                        text = "你的底栏绑定配置已保留，切回已启用该插件的主机后将自动恢复；也可以现在更换此槽位插件。".loc,
                        color = colors.textSecondary,
                        fontSize = 13.5.sp,
                        lineHeight = 19.sp
                    )
                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Button(
                            onClick = {
                                unavailablePluginPrompt = null
                                rebindPluginSlotIsRight = isRightSlot
                            },
                            modifier = Modifier.fillMaxWidth(),
                            shape = RoundedCornerShape(10.dp),
                            colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo)
                        ) {
                            Text("更换此槽位插件".loc, fontWeight = FontWeight.SemiBold)
                        }
                        TextButton(
                            onClick = {
                                unavailablePluginPrompt = null
                                onOpenHomePanelTab(McpSkillsTab.PLUGINS)
                            },
                            modifier = Modifier.fillMaxWidth()
                        ) {
                            Text("前往插件管理".loc, color = colors.accentIndigo, fontWeight = FontWeight.Medium)
                        }
                        if (hasMultipleGateways) {
                            TextButton(
                                onClick = {
                                    unavailablePluginPrompt = null
                                    openSettings(false, null)
                                },
                                modifier = Modifier.fillMaxWidth()
                            ) {
                                Text("切换主机".loc, color = colors.textPrimary, fontWeight = FontWeight.Medium)
                            }
                        }
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { unavailablePluginPrompt = null }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            }
        )
    }

    // M3/M4: Direct plugin rebind picker sheet from Home bottom bar
    rebindPluginSlotIsRight?.let { isRight ->
        HomeBottomPluginEntrypointPickerSheet(
            isRightSlot = isRight,
            prefs = viewModel.prefs,
            apiClient = viewModel.apiClient,
            pluginUIEntrypointStore = viewModel.pluginUIEntrypointStore,
            onOpenPluginsManagement = {
                rebindPluginSlotIsRight = null
                onOpenHomePanelTab(McpSkillsTab.PLUGINS)
            },
            onDismiss = { rebindPluginSlotIsRight = null }
        )
    }

    // Archive / Unarchive Confirmation Dialog
    archivingItem?.let { item ->
        val isCurrentlyArchived = item.isArchived
        val archiveTitle = if (isCurrentlyArchived) "取消归档".loc else "归档会话".loc
        val archiveMessage = if (isCurrentlyArchived) {
            "确定取消归档此会话吗？".loc
        } else {
            "确定归档此会话吗？\n归档后该会话将移入「已归档」，随时可查看或恢复。".loc
        }
        AlertDialog(
            onDismissRequest = { archivingItem = null },
            title = { Text(archiveTitle, color = colors.textPrimary, fontWeight = FontWeight.Bold) },
            text = { Text(archiveMessage, color = colors.textSecondary) },
            confirmButton = {
                Button(
                    onClick = {
                        haptic.medium()
                        viewModel.toggleArchiveConversation(item.id)
                        archivingItem = null
                    },
                    colors = ButtonDefaults.buttonColors(
                        containerColor = if (isCurrentlyArchived) colors.accentIndigo else Color(0xFF64748B),
                        contentColor = Color.White
                    )
                ) {
                    Text(if (isCurrentlyArchived) "取消归档".loc else "归档".loc)
                }
            },
            dismissButton = {
                TextButton(onClick = { archivingItem = null }) {
                    Text("取消".loc, color = colors.textSecondary)
                }
            },
            containerColor = colors.surface
        )
    }
}
