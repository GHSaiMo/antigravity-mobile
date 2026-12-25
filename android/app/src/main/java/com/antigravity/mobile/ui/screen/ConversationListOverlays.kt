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

@OptIn(ExperimentalMaterial3Api::class, ExperimentalFoundationApi::class)

@Composable
internal fun ArchivedConversationsModalDialog(
    viewModel: ConversationListViewModel,
    archivedCount: Int,
    onDismiss: () -> Unit,
    onSelectConversation: (cascadeId: String, title: String, isNew: Boolean, isUnread: Boolean, status: com.antigravity.mobile.data.model.ConversationStatus, lastModifiedTime: String?) -> Unit
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    var activeTab by remember { mutableIntStateOf(0) } // 0 = 会话, 1 = 项目
    var archivedSearchQuery by remember { mutableStateOf("") }
    val archivedConversations by viewModel.archivedConversations.collectAsStateWithLifecycle()
    val archivedProjects by viewModel.archivedProjects.collectAsStateWithLifecycle()
    val isLoadingArchivedProjects by viewModel.isLoadingArchivedProjects.collectAsStateWithLifecycle()
    val archivedHasMore by viewModel.archivedHasMore.collectAsStateWithLifecycle()
    val isLoadingArchivedPage by viewModel.isLoadingArchivedPage.collectAsStateWithLifecycle()
    val usesServerArchivedPagination by viewModel.usesServerArchivedPagination.collectAsStateWithLifecycle()
    val archivedCompletedQuery by viewModel.archivedCompletedQuery.collectAsStateWithLifecycle()

    LaunchedEffect(Unit) {
        viewModel.loadArchivedProjects()
    }

    LaunchedEffect(archivedSearchQuery, usesServerArchivedPagination) {
        if (!usesServerArchivedPagination) return@LaunchedEffect
        if (archivedSearchQuery.isNotBlank()) {
            kotlinx.coroutines.delay(220)
        }
        viewModel.loadArchivedConversationsPage(reset = true, queryOverride = archivedSearchQuery)
    }

    val filteredArchived = remember(archivedConversations, archivedSearchQuery, usesServerArchivedPagination, archivedCompletedQuery) {
        val q = archivedSearchQuery.trim().lowercase()
        if (q.isEmpty()) archivedConversations
        else if (usesServerArchivedPagination && archivedCompletedQuery.equals(q, ignoreCase = true)) archivedConversations
        else archivedConversations.filter {
            it.displayTitle.lowercase().contains(q) ||
                it.workspaceName.lowercase().contains(q) ||
                it.id.lowercase().contains(q)
        }
    }

    val filteredArchivedProjects = remember(archivedProjects, archivedSearchQuery) {
        val q = archivedSearchQuery.trim().lowercase()
        if (q.isEmpty()) archivedProjects
        else archivedProjects.filter {
            it.displayName.lowercase().contains(q) ||
                it.name.lowercase().contains(q) ||
                it.path.lowercase().contains(q)
        }
    }

    AlertDialog(
        onDismissRequest = onDismiss,
        containerColor = colors.surface,
        title = {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Text(
                    text = if (activeTab == 1) {
                        "已归档项目 (%d)".loc(archivedProjects.size)
                    } else {
                        "已归档会话 (%d)".loc(maxOf(archivedCount, archivedConversations.size))
                    },
                    color = colors.textPrimary,
                    fontWeight = FontWeight.Bold,
                    fontSize = 16.sp
                )
                IconButton(
                    onClick = onDismiss,
                    modifier = Modifier.size(28.dp)
                ) {
                    Icon(Icons.Default.Close, contentDescription = "关闭".loc, tint = colors.textSecondary, modifier = Modifier.size(18.dp))
                }
            }
        },
        text = {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(min = 200.dp, max = 460.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(10.dp))
                        .background(colors.background)
                        .padding(3.dp),
                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    val convCount = maxOf(archivedCount, archivedConversations.size)
                    val projCount = archivedProjects.size
                    listOf(
                        0 to (if (convCount > 0) "${"会话".loc} ($convCount)" else "会话".loc),
                        1 to (if (projCount > 0) "${"项目".loc} ($projCount)" else "项目".loc)
                    ).forEach { (idx, label) ->
                        val selected = activeTab == idx
                        Box(
                            modifier = Modifier
                                .weight(1f)
                                .clip(RoundedCornerShape(8.dp))
                                .background(if (selected) colors.surface else Color.Transparent)
                                .clickable {
                                    activeTab = idx
                                    if (idx == 1) viewModel.loadArchivedProjects()
                                }
                                .padding(vertical = 6.dp),
                            contentAlignment = Alignment.Center
                        ) {
                            Text(
                                text = label,
                                fontSize = 12.5.sp,
                                fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                                color = if (selected) colors.textPrimary else colors.textSecondary,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }
                }
                OutlinedTextField(
                    value = archivedSearchQuery,
                    onValueChange = { archivedSearchQuery = it },
                    placeholder = { Text(if (activeTab == 1) "搜索已归档项目".loc else "搜索归档会话".loc, fontSize = 13.sp, color = colors.textMuted) },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                    colors = OutlinedTextFieldDefaults.colors(
                        focusedContainerColor = colors.background,
                        unfocusedContainerColor = colors.background,
                        focusedBorderColor = colors.accentIndigo,
                        unfocusedBorderColor = colors.border,
                        focusedTextColor = colors.textPrimary,
                        unfocusedTextColor = colors.textPrimary
                    )
                )
                if (activeTab == 1) {
                    when {
                        isLoadingArchivedProjects && archivedProjects.isEmpty() -> {
                            Box(modifier = Modifier.fillMaxWidth().padding(vertical = 32.dp), contentAlignment = Alignment.Center) {
                                CircularProgressIndicator(modifier = Modifier.size(22.dp), strokeWidth = 2.dp, color = colors.accentIndigo)
                            }
                        }
                        filteredArchivedProjects.isEmpty() -> {
                            Box(modifier = Modifier.fillMaxWidth().padding(vertical = 32.dp), contentAlignment = Alignment.Center) {
                                Text(
                                    text = if (archivedSearchQuery.isBlank()) "暂无已归档项目".loc else "未找到匹配的已归档项目".loc,
                                    color = colors.textSecondary,
                                    fontSize = 13.sp
                                )
                            }
                        }
                        else -> {
                            LazyColumn(
                                modifier = Modifier.fillMaxWidth().weight(1f, fill = false),
                                verticalArrangement = Arrangement.spacedBy(8.dp)
                            ) {
                                items(filteredArchivedProjects, key = { it.id }, contentType = { "archived_project_row" }) { proj ->
                                    val pid = (proj.rawId?.takeIf { it.isNotBlank() } ?: proj.id).trim()
                                    Row(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .clip(RoundedCornerShape(10.dp))
                                            .background(colors.background)
                                            .border(0.6.dp, colors.border, RoundedCornerShape(10.dp))
                                            .padding(horizontal = 11.dp, vertical = 9.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                                    ) {
                                        Icon(
                                            imageVector = if (proj.isCloud) Icons.Outlined.Cloud else Icons.Default.Folder,
                                            contentDescription = null,
                                            tint = colors.textSecondary,
                                            modifier = Modifier.size(18.dp)
                                        )
                                        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                            Text(
                                                text = proj.displayName,
                                                color = colors.textPrimary,
                                                fontSize = 13.5.sp,
                                                fontWeight = FontWeight.SemiBold,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis
                                            )
                                            val sub = proj.path.ifBlank { proj.uri }.ifBlank { if (proj.isCloud) "云端".loc else "" }
                                            if (sub.isNotBlank()) {
                                                Text(
                                                    text = sub,
                                                    color = colors.textSecondary,
                                                    fontSize = 11.5.sp,
                                                    maxLines = 1,
                                                    overflow = TextOverflow.Ellipsis
                                                )
                                            }
                                        }
                                        Text(
                                            text = "取消归档".loc,
                                            color = colors.textPrimary.copy(alpha = 0.82f),
                                            fontSize = 11.5.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            modifier = Modifier
                                                .clip(CircleShape)
                                                .background(colors.surfaceVariant)
                                                .clickable {
                                                    haptic.light()
                                                    viewModel.setProjectArchived(pid, archived = false)
                                                }
                                                .padding(horizontal = 9.dp, vertical = 4.5.dp)
                                        )
                                    }
                                }
                            }
                        }
                    }
                } else {
                when {
                    isLoadingArchivedPage && archivedConversations.isEmpty() -> {
                        Box(modifier = Modifier.fillMaxWidth().padding(vertical = 32.dp), contentAlignment = Alignment.Center) {
                            CircularProgressIndicator(modifier = Modifier.size(22.dp), strokeWidth = 2.dp, color = colors.accentIndigo)
                        }
                    }
                    filteredArchived.isEmpty() -> {
                        Box(modifier = Modifier.fillMaxWidth().padding(vertical = 32.dp), contentAlignment = Alignment.Center) {
                            Text(
                                text = if (archivedSearchQuery.isBlank()) "暂无归档会话".loc else "未找到匹配的归档会话".loc,
                                color = colors.textSecondary,
                                fontSize = 13.sp
                            )
                        }
                    }
                    else -> {
                        LazyColumn(
                            modifier = Modifier.fillMaxWidth().weight(1f, fill = false),
                            verticalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            items(filteredArchived, key = { it.id }, contentType = { "archived_row" }) { item ->
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(RoundedCornerShape(10.dp))
                                        .background(colors.background)
                                        .border(0.6.dp, colors.border, RoundedCornerShape(10.dp))
                                        .clickable {
                                            onDismiss()
                                            onSelectConversation(
                                                item.id,
                                                item.displayTitle,
                                                false,
                                                false,
                                                item.status,
                                                item.lastModifiedTime
                                            )
                                        }
                                        .padding(horizontal = 11.dp, vertical = 9.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                                ) {
                                    Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                        Text(
                                            text = item.displayTitle,
                                            color = colors.textPrimary,
                                            fontSize = 13.5.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                        val meta = buildString {
                                            append(if (item.isPureChat) "独立会话".loc else item.workspaceName)
                                            val rel = item.relativeTimeString
                                            if (rel.isNotBlank()) append(" · $rel")
                                        }
                                        Text(
                                            text = meta,
                                            color = colors.textSecondary,
                                            fontSize = 11.5.sp,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                    }
                                    Text(
                                        text = "取消归档".loc,
                                        color = colors.textPrimary.copy(alpha = 0.82f),
                                        fontSize = 11.5.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        modifier = Modifier
                                            .clip(CircleShape)
                                            .background(colors.surfaceVariant)
                                            .clickable {
                                                haptic.light()
                                                viewModel.toggleArchiveConversation(item.id)
                                            }
                                            .padding(horizontal = 9.dp, vertical = 4.5.dp)
                                    )
                                }
                            }
                            if (archivedHasMore || isLoadingArchivedPage) {
                                item(key = "archived_modal_load_more") {
                                    Box(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .clip(RoundedCornerShape(8.dp))
                                            .clickable(enabled = !isLoadingArchivedPage) {
                                                viewModel.loadArchivedConversationsPage(reset = false, queryOverride = archivedSearchQuery)
                                            }
                                            .padding(vertical = 10.dp),
                                        contentAlignment = Alignment.Center
                                    ) {
                                        if (isLoadingArchivedPage) {
                                            CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 1.8.dp, color = colors.textSecondary)
                                        } else {
                                            Text("加载更多".loc, color = colors.textSecondary, fontSize = 12.sp, fontWeight = FontWeight.Medium)
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
                }
            }
        },
        confirmButton = {
            TextButton(onClick = onDismiss) {
                Text("完成".loc, color = colors.accentIndigo, fontWeight = FontWeight.SemiBold)
            }
        }
    )
}

@Composable
internal fun AppUpdateBadgeDot(modifier: Modifier = Modifier) {
    if (!AppUpdateInstaller.isSupported) return
    val appUpdateState by AppUpdateInstaller.state.collectAsStateWithLifecycle()
    val hasPendingAppUpdate = appUpdateState is AppUpdateState.Available ||
        appUpdateState is AppUpdateState.ReadyToInstall ||
        appUpdateState is AppUpdateState.NeedsInstallPermission
    if (!hasPendingAppUpdate) return
    val colors = AntigravityTheme.colors
    Box(
        modifier = modifier
            .padding(top = 4.dp, end = 4.dp)
            .size(8.dp)
            .clip(CircleShape)
            .background(colors.accentIndigo)
            .border(1.5.dp, colors.background, CircleShape)
    )
}

@Composable
internal fun ConversationListQuotaHeaderSlot(
    quotaDataFlow: kotlinx.coroutines.flow.StateFlow<CockpitQuotaResponse?>,
    selectedQuotaBucketFlow: kotlinx.coroutines.flow.StateFlow<com.antigravity.mobile.data.model.QuotaBucketKind>,
    showWeeklyPaceCursorFlow: kotlinx.coroutines.flow.StateFlow<Boolean>,
    linkSnapshot: com.antigravity.mobile.data.service.LinkSnapshot?,
    showActiveHostAsHomeTitle: Boolean,
    onQuotaTap: () -> Unit,
    onToggleShowActiveHostAsHomeTitle: () -> Unit,
    onToggleWeeklyPaceCursor: () -> Unit
) {
    val quotaData by quotaDataFlow.collectAsStateWithLifecycle()
    val selectedQuotaBucket by selectedQuotaBucketFlow.collectAsStateWithLifecycle()
    val showWeeklyPaceCursor by showWeeklyPaceCursorFlow.collectAsStateWithLifecycle()
    val acc = quotaData?.currentAccount ?: return
    if (acc.resolvedQuotaDisplay(selectedQuotaBucket) == null) return

    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    var quickSettingsMenuExpanded by remember { mutableStateOf(false) }

    Box(modifier = Modifier.fillMaxWidth()) {
        QuotaStatusBar(
            account = acc,
            onTap = onQuotaTap,
            onLongPress = {
                haptic.medium()
                quickSettingsMenuExpanded = true
            },
            selectedBucket = selectedQuotaBucket,
            showPaceCursor = showWeeklyPaceCursor,
            linkSnapshot = linkSnapshot,
            modifier = Modifier
                .fillMaxWidth()
                .padding(top = 6.dp)
        )

        DropdownMenu(
            expanded = quickSettingsMenuExpanded,
            onDismissRequest = { quickSettingsMenuExpanded = false },
            containerColor = colors.surface,
            shape = RoundedCornerShape(12.dp)
        ) {
            DropdownMenuItem(
                text = {
                    Text(
                        text = "首页大标题显示当前主机名".loc,
                        color = if (showActiveHostAsHomeTitle) colors.accentIndigo else colors.textPrimary,
                        fontWeight = if (showActiveHostAsHomeTitle) FontWeight.SemiBold else FontWeight.Normal,
                        fontSize = 14.sp
                    )
                },
                leadingIcon = {
                    Icon(
                        imageVector = if (showActiveHostAsHomeTitle) Icons.Default.Check else Icons.Default.WebAsset,
                        contentDescription = null,
                        tint = if (showActiveHostAsHomeTitle) colors.accentIndigo else colors.textSecondary,
                        modifier = Modifier.size(17.dp)
                    )
                },
                onClick = {
                    quickSettingsMenuExpanded = false
                    onToggleShowActiveHostAsHomeTitle()
                }
            )
            DropdownMenuItem(
                text = {
                    Text(
                        text = "配额条匀速刻度针".loc,
                        color = if (showWeeklyPaceCursor) colors.accentIndigo else colors.textPrimary,
                        fontWeight = if (showWeeklyPaceCursor) FontWeight.SemiBold else FontWeight.Normal,
                        fontSize = 14.sp
                    )
                },
                leadingIcon = {
                    Icon(
                        imageVector = if (showWeeklyPaceCursor) Icons.Default.Check else Icons.Default.Speed,
                        contentDescription = null,
                        tint = if (showWeeklyPaceCursor) colors.accentIndigo else colors.textSecondary,
                        modifier = Modifier.size(17.dp)
                    )
                },
                onClick = {
                    quickSettingsMenuExpanded = false
                    onToggleWeeklyPaceCursor()
                }
            )
        }
    }
}

@Composable
internal fun HomeQuickViewMenuButton(
    groupConversationsByWorkspace: Boolean,
    conversationGroupBy: com.antigravity.mobile.data.service.ConversationGroupBy = if (groupConversationsByWorkspace) com.antigravity.mobile.data.service.ConversationGroupBy.PROJECT else com.antigravity.mobile.data.service.ConversationGroupBy.NONE,
    showHomeStatusFilterBar: Boolean,
    showConversationBranchBadge: Boolean,
    cardIconWorkspaceFilterEnabled: Boolean,
    showFloatingQuickNewChatButton: Boolean,
    archivedCount: Int,
    onToggleGrouping: () -> Unit,
    onToggleStatusFilterBar: () -> Unit,
    onToggleBranchBadge: () -> Unit,
    onToggleCardIconWorkspaceFilter: () -> Unit,
    onToggleFloatingQuickNewChat: () -> Unit,
    onOpenArchived: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    var menuExpanded by remember { mutableStateOf(false) }
    val hasActiveOption = groupConversationsByWorkspace || showHomeStatusFilterBar || showConversationBranchBadge || showFloatingQuickNewChatButton
    val archivedLabel = if (archivedCount > 0) "${"已归档".loc} ($archivedCount)" else "已归档".loc

    Box(modifier = modifier) {
        Box(
            modifier = Modifier
                .size(48.dp)
                .clip(CircleShape)
                .background(colors.surface)
                .border(
                    width = 0.8.dp,
                    color = if (hasActiveOption) colors.accentIndigo.copy(alpha = 0.35f) else colors.border,
                    shape = CircleShape
                )
                .clickable {
                    haptic.light()
                    menuExpanded = true
                },
            contentAlignment = Alignment.Center
        ) {
            Icon(
                imageVector = Icons.Default.FilterList,
                contentDescription = "列表展示".loc,
                tint = if (hasActiveOption) colors.accentIndigo else colors.textSecondary,
                modifier = Modifier.size(20.dp)
            )
        }

        DropdownMenu(
            expanded = menuExpanded,
            onDismissRequest = { menuExpanded = false },
            containerColor = colors.surface,
            shape = RoundedCornerShape(12.dp)
        ) {
            DropdownMenuItem(
                text = {
                    val label = if (groupConversationsByWorkspace && conversationGroupBy != com.antigravity.mobile.data.service.ConversationGroupBy.PROJECT) {
                        "${"列表分组".loc} · ${conversationGroupBy.displayName}"
                    } else {
                        "列表分组".loc
                    }
                    Text(
                        text = label,
                        color = if (groupConversationsByWorkspace) colors.accentIndigo else colors.textPrimary,
                        fontWeight = if (groupConversationsByWorkspace) FontWeight.SemiBold else FontWeight.Normal,
                        fontSize = 14.sp
                    )
                },
                leadingIcon = {
                    Icon(
                        imageVector = if (groupConversationsByWorkspace) Icons.Default.Check else Icons.Default.Folder,
                        contentDescription = null,
                        tint = if (groupConversationsByWorkspace) colors.accentIndigo else colors.textSecondary,
                        modifier = Modifier.size(17.dp)
                    )
                },
                onClick = {
                    menuExpanded = false
                    onToggleGrouping()
                }
            )
            DropdownMenuItem(
                text = {
                    Text(
                        text = "状态筛选".loc,
                        color = if (showHomeStatusFilterBar) colors.accentIndigo else colors.textPrimary,
                        fontWeight = if (showHomeStatusFilterBar) FontWeight.SemiBold else FontWeight.Normal,
                        fontSize = 14.sp
                    )
                },
                leadingIcon = {
                    Icon(
                        imageVector = if (showHomeStatusFilterBar) Icons.Default.Check else Icons.Default.FilterList,
                        contentDescription = null,
                        tint = if (showHomeStatusFilterBar) colors.accentIndigo else colors.textSecondary,
                        modifier = Modifier.size(17.dp)
                    )
                },
                onClick = {
                    menuExpanded = false
                    onToggleStatusFilterBar()
                }
            )
            DropdownMenuItem(
                text = {
                    Text(
                        text = "分支标签".loc,
                        color = if (showConversationBranchBadge) colors.accentIndigo else colors.textPrimary,
                        fontWeight = if (showConversationBranchBadge) FontWeight.SemiBold else FontWeight.Normal,
                        fontSize = 14.sp
                    )
                },
                leadingIcon = {
                    Icon(
                        imageVector = if (showConversationBranchBadge) Icons.Default.Check else Icons.AutoMirrored.Filled.CallSplit,
                        contentDescription = null,
                        tint = if (showConversationBranchBadge) colors.accentIndigo else colors.textSecondary,
                        modifier = Modifier.size(17.dp)
                    )
                },
                onClick = {
                    menuExpanded = false
                    onToggleBranchBadge()
                }
            )
            DropdownMenuItem(
                text = {
                    Text(
                        text = "项目聚合".loc,
                        color = if (cardIconWorkspaceFilterEnabled) colors.accentIndigo else colors.textPrimary,
                        fontWeight = if (cardIconWorkspaceFilterEnabled) FontWeight.SemiBold else FontWeight.Normal,
                        fontSize = 14.sp
                    )
                },
                leadingIcon = {
                    Icon(
                        imageVector = if (cardIconWorkspaceFilterEnabled) Icons.Default.Check else Icons.Default.FolderSpecial,
                        contentDescription = null,
                        tint = if (cardIconWorkspaceFilterEnabled) colors.accentIndigo else colors.textSecondary,
                        modifier = Modifier.size(17.dp)
                    )
                },
                onClick = {
                    menuExpanded = false
                    onToggleCardIconWorkspaceFilter()
                }
            )
            HorizontalDivider(
                thickness = 0.5.dp,
                color = colors.border,
                modifier = Modifier.padding(vertical = 2.dp)
            )
            DropdownMenuItem(
                text = {
                    Text(
                        text = "悬浮快捷新建按钮".loc,
                        color = if (showFloatingQuickNewChatButton) colors.accentIndigo else colors.textPrimary,
                        fontWeight = if (showFloatingQuickNewChatButton) FontWeight.SemiBold else FontWeight.Normal,
                        fontSize = 14.sp
                    )
                },
                leadingIcon = {
                    Icon(
                        imageVector = if (showFloatingQuickNewChatButton) Icons.Default.Check else Icons.Default.AddCircleOutline,
                        contentDescription = null,
                        tint = if (showFloatingQuickNewChatButton) colors.accentIndigo else colors.textSecondary,
                        modifier = Modifier.size(17.dp)
                    )
                },
                onClick = {
                    menuExpanded = false
                    onToggleFloatingQuickNewChat()
                }
            )
            HorizontalDivider(
                thickness = 0.5.dp,
                color = colors.border,
                modifier = Modifier.padding(vertical = 2.dp)
            )
            DropdownMenuItem(
                text = {
                    Text(
                        text = archivedLabel,
                        color = colors.textPrimary,
                        fontWeight = FontWeight.Normal,
                        fontSize = 14.sp
                    )
                },
                leadingIcon = {
                    Icon(
                        imageVector = Icons.Default.Inventory2,
                        contentDescription = null,
                        tint = colors.textSecondary,
                        modifier = Modifier.size(17.dp)
                    )
                },
                onClick = {
                    menuExpanded = false
                    onOpenArchived()
                }
            )
        }
    }
}
