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

/** 升级自检提示条：当前 Antigravity 版本缺少基础接口，需要升级网关。 */
@Composable
internal fun CompatBanner(text: String, modifier: Modifier = Modifier) {
    val colors = AntigravityTheme.colors
    Row(
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(colors.accentRed.copy(alpha = 0.12f))
            .border(1.dp, colors.accentRed.copy(alpha = 0.35f), RoundedCornerShape(12.dp))
            .padding(horizontal = 14.dp, vertical = 12.dp),
        verticalAlignment = Alignment.Top,
        horizontalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        Icon(
            imageVector = Icons.Default.Warning,
            contentDescription = null,
            tint = colors.accentRed,
            modifier = Modifier.padding(top = 1.dp).size(18.dp)
        )
        Text(text = text, color = colors.textPrimary, fontSize = 13.5.sp, lineHeight = 19.sp)
    }
}

internal enum class BranchAggregateStatus {
    ACTION, ERROR, WORKING, DRAFT, UNREAD, NONE
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
internal fun ConversationListContent(
    conversations: List<ConversationItem>,
    expandedBranchParentIds: Set<String>,
    searchCollapsedBranchParentIds: Set<String>,
    manuallyCollapsedActionBranchParentIds: Set<String>,
    onToggleBranchGroup: (parentId: String, hasAction: Boolean) -> Unit,
    listState: LazyListState,
    hasQuotaBar: Boolean,
    quotaDataFlow: kotlinx.coroutines.flow.StateFlow<CockpitQuotaResponse?>,
    selectedQuotaBucketFlow: kotlinx.coroutines.flow.StateFlow<com.antigravity.mobile.data.model.QuotaBucketKind>,
    showWeeklyPaceCursorFlow: kotlinx.coroutines.flow.StateFlow<Boolean>,
    linkSnapshot: com.antigravity.mobile.data.service.LinkSnapshot?,
    globalBackgroundTasks: List<com.antigravity.mobile.data.model.GlobalBackgroundTaskItem>,
    compat: com.antigravity.mobile.data.model.GatewayCompat,
    searchQuery: String,
    selectedWorkspaceFilter: WorkspaceFilter?,
    workspaceFilterOptions: List<WorkspaceFilterOption>,
    totalVisibleCount: Int,
    archivedCount: Int = 0,
    workspaceTotalCount: Int,
    hiddenPendingApprovalCount: Int = 0,
    onWorkspaceTagTap: (ConversationItem) -> Unit,
    onSelectWorkspaceFilter: (WorkspaceFilter) -> Unit,
    onClearWorkspaceFilter: () -> Unit,
    conversationSortOrder: String = com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_RECENT,
    onSelectSortOrder: (String) -> Unit = {},
    groupConversationsByWorkspace: Boolean = false,
    onToggleGrouping: () -> Unit = {},
    conversationGroupBy: com.antigravity.mobile.data.service.ConversationGroupBy = if (groupConversationsByWorkspace) com.antigravity.mobile.data.service.ConversationGroupBy.PROJECT else com.antigravity.mobile.data.service.ConversationGroupBy.NONE,
    sortProjectFoldersByRecentActivity: Boolean = false,
    onSelectGroupBy: ((com.antigravity.mobile.data.service.ConversationGroupBy) -> Unit)? = null,
    onToggleSortProjectsByRecentActivity: (() -> Unit)? = null,
    showHomeStatusFilterBar: Boolean = false,
    showConversationBranchBadge: Boolean = false,
    cardIconWorkspaceFilterEnabled: Boolean = true,
    showActiveHostAsHomeTitle: Boolean = false,
    onToggleShowActiveHostAsHomeTitle: () -> Unit = {},
    onToggleWeeklyPaceCursor: () -> Unit = {},
    selectedStatusFilter: StatusQuickFilter = StatusQuickFilter.ALL,
    statusFilterCounts: StatusFilterCounts = StatusFilterCounts(),
    onSelectStatusFilter: (StatusQuickFilter) -> Unit = {},
    onClearStatusFilter: () -> Unit = {},
    isGroupedByWorkspace: Boolean = false,
    lastReturnedConversationId: String? = null,
    selectedConversationId: String? = null,
    workspaceSections: List<WorkspaceSection> = emptyList(),
    allWorkspaceSections: List<WorkspaceSection> = emptyList(),
    highlightedFolderId: String? = null,
    pendingScrollToFolderId: String? = null,
    onConsumePendingScrollToFolder: () -> Unit = {},
    onOpenWorkspaceDrawer: () -> Unit = {},
    onToggleAllFoldersCollapse: (List<WorkspaceSection>) -> Unit = {},
    onToggleFolderCollapse: (String) -> Unit = {},
    onLongPressFolder: (WorkspaceSection) -> Unit = {},
    onNewConversationInFolder: (WorkspaceSection) -> Unit = {},
    onToggleFolderOverflow: (String) -> Unit = {},
    syncWarningMessage: String? = null,
    syncWarningLaunchState: ConversationListViewModel.SyncWarningLaunchState = ConversationListViewModel.SyncWarningLaunchState(),
    onRetrySyncWarning: () -> Unit = {},
    onLaunchUpstreamFromSyncWarning: () -> Unit = {},
    onDismissSyncWarning: () -> Unit = {},
    onFirstCardWorkspaceIconBoundsChanged: (Rect) -> Unit = {},
    contentResults: List<com.antigravity.mobile.data.model.ConversationSearchResult>,
    isSearchingContent: Boolean,
    onSelectContentHit: (com.antigravity.mobile.data.model.ConversationSearchResult) -> Unit,
    largeTitleText: String = "Multigravity",
    largeTitleAlphaProvider: () -> Float,
    largeTitleDragOffsetX: Float = 0f,
    topPadding: Dp,
    onLargeTitleTap: () -> Unit,
    gatewayPickerState: GatewaySlidePickerState,
    largeTitleBoundsProvider: () -> Rect,
    onLargeTitleBoundsChanged: (Rect) -> Unit,
    gatewayProfilesProvider: () -> List<GatewayProfile>,
    onLargeTitleHorizontalDragOffsetChanged: (Float) -> Unit = {},
    onHorizontalCycleGateway: (Int) -> Unit = {},
    onHeroLongPressOpened: () -> Unit,
    onSelectGatewayProfile: (GatewayProfile) -> Unit,
    onAddGateway: () -> Unit,
    isDemoMode: Boolean = false,
    onDemoConnectScan: () -> Unit = {},
    onDemoOpenSetupGuide: () -> Unit = {},
    onDemoManualPair: () -> Unit = {},
    onDemoExit: () -> Unit = {},
    onQuotaTap: () -> Unit,
    onBackgroundTasksTap: () -> Unit,
    onRefresh: () -> Unit,
    hasDraftFor: (String) -> Boolean,
    onSelect: (cascadeId: String, title: String, isNew: Boolean, isUnread: Boolean, status: com.antigravity.mobile.data.model.ConversationStatus, lastModifiedTime: String?) -> Unit,
    onRename: (ConversationItem) -> Unit,
    onDelete: (ConversationItem) -> Unit,
    onPin: (ConversationItem) -> Unit,
    onArchive: (ConversationItem) -> Unit = {},
    swipedConversationId: String?,
    onSwipedConversationIdChange: (String?) -> Unit
) {
    val colors = AntigravityTheme.colors
    val hasGlobalTasks = globalBackgroundTasks.isNotEmpty()
    val globalTasksAppearAnim = remember { Animatable(if (hasGlobalTasks) 1f else 0f) }

    val context = androidx.compose.ui.platform.LocalContext.current
    var tipsPrefs by remember { mutableStateOf<android.content.SharedPreferences?>(null) }
    var firstCardPeekOffset by remember { mutableStateOf(0f) }

    LaunchedEffect(Unit) {
        val (loadedTipsPrefs, shouldPlayHint) = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
            val prefs = context.getSharedPreferences("antigravity_tips", android.content.Context.MODE_PRIVATE)
            val openCount = prefs.getInt("conversation_list_open_count", 0) + 1
            prefs.edit().putInt("conversation_list_open_count", openCount).apply()
            val hasSeenSwipe = prefs.getBoolean("has_seen_swipe_gesture_hint", false)
            prefs to (openCount >= 2 && !hasSeenSwipe)
        }
        tipsPrefs = loadedTipsPrefs
        if (shouldPlayHint) {
            kotlinx.coroutines.delay(700)
            if (conversations.isNotEmpty()) {
                com.antigravity.mobile.data.service.DiscoveryTooltipManager.noteHomeSwipeHintPlayedThisSession()
                androidx.compose.animation.core.animate(
                    initialValue = 0f,
                    targetValue = -60f,
                    animationSpec = androidx.compose.animation.core.spring(
                        dampingRatio = androidx.compose.animation.core.Spring.DampingRatioMediumBouncy,
                        stiffness = androidx.compose.animation.core.Spring.StiffnessMedium
                    )
                ) { value, _ -> firstCardPeekOffset = value }
                kotlinx.coroutines.delay(350)
                androidx.compose.animation.core.animate(
                    initialValue = -60f,
                    targetValue = 0f,
                    animationSpec = androidx.compose.animation.core.spring(
                        dampingRatio = androidx.compose.animation.core.Spring.DampingRatioMediumBouncy,
                        stiffness = androidx.compose.animation.core.Spring.StiffnessMedium
                    )
                ) { value, _ -> firstCardPeekOffset = value }
                tipsPrefs?.edit()?.putBoolean("has_seen_swipe_gesture_hint", true)?.apply()
            }
        }
    }

    LaunchedEffect(hasGlobalTasks) {
        if (hasGlobalTasks) {
            if (globalTasksAppearAnim.value < 1f) {
                globalTasksAppearAnim.animateTo(
                    targetValue = 1f,
                    animationSpec = spring(
                        dampingRatio = Spring.DampingRatioMediumBouncy,
                        stiffness = Spring.StiffnessLow
                    )
                )
            }
        } else {
            globalTasksAppearAnim.snapTo(0f)
        }
    }

    LaunchedEffect(listState.isScrollInProgress) {
        if (listState.isScrollInProgress && swipedConversationId != null) {
            onSwipedConversationIdChange(null)
        }
    }

    val navBottomPadding = WindowInsets.navigationBars.asPaddingValues().calculateBottomPadding()
    val displayGroups = remember(conversations) {
        ConversationListViewModel.groupConversationsWithBranches(conversations)
    }
    val uniqueContentResults = remember(contentResults) {
        val seen = HashSet<String>(contentResults.size)
        contentResults.filter { hit ->
            val cid = hit.cascadeId.trim()
            cid.isNotEmpty() && seen.add(cid)
        }
    }
    val isSearchingBranches = searchQuery.trim().isNotEmpty()
    val hasSyncWarning = !syncWarningMessage.isNullOrBlank()
    val showWorkbenchToolbar = groupConversationsByWorkspace && selectedWorkspaceFilter == null
    val showStatusFilter = showHomeStatusFilterBar
    val showWorkbenchHeaderBlock = searchQuery.isBlank() &&
        (totalVisibleCount > 0 || conversations.isNotEmpty()) &&
        (showWorkbenchToolbar || showStatusFilter)
    val headerSections = if (allWorkspaceSections.isNotEmpty()) allWorkspaceSections else workspaceSections
    val firstConversationId = remember(isGroupedByWorkspace, workspaceSections, displayGroups) {
        if (isGroupedByWorkspace) {
            workspaceSections.firstOrNull { !it.isCollapsed }?.visibleGroups?.firstOrNull()?.root?.id
        } else {
            displayGroups.firstOrNull()?.root?.id
        }
    }

    val folderHeaderIndexById = remember(
        compat.isIncompatible,
        hasQuotaBar,
        hasSyncWarning,
        selectedWorkspaceFilter,
        hiddenPendingApprovalCount,
        showWorkbenchHeaderBlock,
        hasGlobalTasks,
        isGroupedByWorkspace,
        workspaceSections
    ) {
        if (!isGroupedByWorkspace) {
            emptyMap()
        } else {
            var idx = 1 // header_large_title
            if (compat.isIncompatible) idx++
            if (hasQuotaBar) idx++
            if (hasSyncWarning) idx++
            if (selectedWorkspaceFilter != null) {
                idx++
                if (hiddenPendingApprovalCount > 0) idx++
            }
            if (showWorkbenchHeaderBlock || hasGlobalTasks) idx++
            val map = HashMap<String, Int>(workspaceSections.size)
            for (sec in workspaceSections) {
                map[sec.folderId] = idx
                idx++ // folder_header
                if (!sec.isCollapsed) {
                    idx += sec.visibleGroups.size
                    if (sec.hiddenOverflowCount > 0 || sec.isExpandedOverflow) {
                        idx++ // folder_overflow
                    }
                }
            }
            map
        }
    }

    LaunchedEffect(pendingScrollToFolderId, folderHeaderIndexById) {
        val targetId = pendingScrollToFolderId ?: return@LaunchedEffect
        val targetIdx = folderHeaderIndexById[targetId]
        if (targetIdx != null) {
            onConsumePendingScrollToFolder()
            listState.animateScrollToItem(targetIdx)
        }
    }

    val listDensity = LocalDensity.current
    val searchBarClearance = if (listDensity.fontScale >= 1.35f) 114.dp else 92.dp
    LazyColumn(
        state = listState,
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(
            top = topPadding + 4.dp,
            bottom = navBottomPadding + searchBarClearance,
            start = 16.dp,
            end = 16.dp
        ),
        verticalArrangement = Arrangement.spacedBy(4.dp)
    ) {
        // Large Title Header (matches iOS large title below settings button)
        item(key = "header_large_title", contentType = "header_large_title") {
            val titleDensity = LocalDensity.current
            val titleHaptic = LocalHapticFeedback.current
            val largeTitleGestureEnabled by remember(largeTitleAlphaProvider) {
                derivedStateOf { largeTitleAlphaProvider() > 0.5f }
            }
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = 2.dp, bottom = 2.dp)
                    .graphicsLayer {
                        alpha = largeTitleAlphaProvider()
                    }
            ) {
                Text(
                    text = largeTitleText,
                    fontSize = 34.sp,
                    fontWeight = FontWeight.Bold,
                    letterSpacing = (-0.5).sp,
                    color = colors.textPrimary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier
                        .onGloballyPositioned { onLargeTitleBoundsChanged(it.boundsInRoot()) }
                        .graphicsLayer {
                            translationX = largeTitleDragOffsetX
                        }
                        .clip(RoundedCornerShape(8.dp))
                        .heroGatewayLongPressGesture(
                            enabled = largeTitleGestureEnabled,
                            pickerState = gatewayPickerState,
                            anchorRectProvider = largeTitleBoundsProvider,
                            profileCountProvider = { gatewayProfilesProvider().size },
                            profilesProvider = gatewayProfilesProvider,
                            density = titleDensity,
                            haptic = titleHaptic,
                            centeredAnchor = false,
                            canHorizontalSwipe = { gatewayProfilesProvider().size > 1 },
                            onHorizontalDragOffsetChanged = onLargeTitleHorizontalDragOffsetChanged,
                            onHorizontalSwipe = onHorizontalCycleGateway,
                            onShortTap = onLargeTitleTap,
                            onLongPressOpened = onHeroLongPressOpened,
                            onSelectProfile = onSelectGatewayProfile,
                            onAddGateway = onAddGateway
                        )
                )
            }
        }

        // 升级自检：基础能力缺失时在首页顶部提示（可选功能缺失只会隐藏对应入口，不打扰）
        if (compat.isIncompatible) {
            item(key = "header_compat_banner") {
                CompatBanner(
                    text = compat.bannerText,
                    modifier = Modifier.padding(top = 6.dp)
                )
            }
        }

        // Demo Mode Ribbon (zero UI footprint for real paired users; gives Demo users a clear exit & pairing menu)
        if (isDemoMode) {
            item(key = "header_demo_ribbon", contentType = "header_demo_ribbon") {
                DemoModeRibbonRow(
                    onScan = onDemoConnectScan,
                    onOpenSetupGuide = onDemoOpenSetupGuide,
                    onManualPair = onDemoManualPair,
                    onExitDemo = onDemoExit,
                    modifier = Modifier.padding(bottom = 6.dp)
                )
            }
        }

        // Quota Status Bar (scoped collector inside header item so quota refreshes never recompose home list)
        if (hasQuotaBar) {
            item(key = "header_quota", contentType = "header_quota") {
                ConversationListQuotaHeaderSlot(
                    quotaDataFlow = quotaDataFlow,
                    selectedQuotaBucketFlow = selectedQuotaBucketFlow,
                    showWeeklyPaceCursorFlow = showWeeklyPaceCursorFlow,
                    linkSnapshot = linkSnapshot,
                    showActiveHostAsHomeTitle = showActiveHostAsHomeTitle,
                    onQuotaTap = onQuotaTap,
                    onToggleShowActiveHostAsHomeTitle = onToggleShowActiveHostAsHomeTitle,
                    onToggleWeeklyPaceCursor = onToggleWeeklyPaceCursor
                )
            }
        }

        // G8: Dismissible sync warning banner (partial hub nodes or fallback to local cache)
        if (hasSyncWarning) {
            item(key = "header_sync_warning") {
                SyncWarningBanner(
                    message = syncWarningMessage.orEmpty(),
                    onRetry = onRetrySyncWarning,
                    onDismiss = onDismissSyncWarning,
                    launchState = syncWarningLaunchState,
                    onLaunchUpstream = onLaunchUpstreamFromSyncWarning,
                    modifier = Modifier.padding(top = 6.dp)
                )
            }
        }

        // Workspace Filter Capsule (appears below quota when filtering by project or Chat)
        selectedWorkspaceFilter?.let { activeFilter ->
            item(key = "header_workspace_filter") {
                WorkspaceFilterCapsule(
                    activeFilter = activeFilter,
                    options = workspaceFilterOptions,
                    totalVisibleCount = totalVisibleCount,
                    workspaceTotalCount = workspaceTotalCount,
                    conversationSortOrder = conversationSortOrder,
                    onSelectSortOrder = onSelectSortOrder,
                    onSelectFilter = onSelectWorkspaceFilter,
                    onClear = onClearWorkspaceFilter,
                    modifier = Modifier
                        .padding(top = 6.dp)
                        .animateItem(
                            fadeInSpec = null,
                            fadeOutSpec = null,
                            placementSpec = spring(
                                dampingRatio = Spring.DampingRatioMediumBouncy,
                                stiffness = Spring.StiffnessLow
                            )
                        )
                )
            }
            if (hiddenPendingApprovalCount > 0) {
                item(key = "header_hidden_pending_approvals") {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(top = 6.dp)
                            .animateItem(
                                fadeInSpec = null,
                                fadeOutSpec = null,
                                placementSpec = spring(
                                    dampingRatio = Spring.DampingRatioMediumBouncy,
                                    stiffness = Spring.StiffnessLow
                                )
                            )
                            .clip(CircleShape)
                            .background(colors.accentOrange.copy(alpha = if (colors.isDark) 0.14f else 0.10f))
                            .border(0.8.dp, colors.accentOrange.copy(alpha = 0.34f), CircleShape)
                            .clickable { onClearWorkspaceFilter() }
                            .padding(horizontal = 12.dp, vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Icon(
                            imageVector = Icons.Default.Warning,
                            contentDescription = null,
                            tint = colors.accentOrange,
                            modifier = Modifier.size(14.dp)
                        )
                        Text(
                            text = when (L10n.currentLang) {
                                L10n.AppLang.EN -> if (hiddenPendingApprovalCount == 1) "1 approval waiting in other workspaces" else "$hiddenPendingApprovalCount approvals waiting in other workspaces"
                                L10n.AppLang.JA -> "他ワークスペースに承認待ち ${hiddenPendingApprovalCount} 件"
                                L10n.AppLang.TR -> "Diğer çalışma alanlarında $hiddenPendingApprovalCount onay bekliyor"
                                L10n.AppLang.VI -> "$hiddenPendingApprovalCount phê duyệt đang chờ ở Workspace khác"
                                L10n.AppLang.KO -> "다른 워크스페이스에 승인 대기 ${hiddenPendingApprovalCount}건"
                                L10n.AppLang.PT_BR -> if (hiddenPendingApprovalCount == 1) "1 aprovação pendente em outros workspaces" else "$hiddenPendingApprovalCount aprovações pendentes em outros workspaces"
                                L10n.AppLang.RU -> if (hiddenPendingApprovalCount == 1) "1 запрос на одобрение в других проектах" else "Ожидают одобрения в других проектах: $hiddenPendingApprovalCount"
                                L10n.AppLang.ES -> if (hiddenPendingApprovalCount == 1) "1 aprobación pendiente en otros workspaces" else "$hiddenPendingApprovalCount aprobaciones pendientes en otros workspaces"
                                L10n.AppLang.DE -> if (hiddenPendingApprovalCount == 1) "1 Freigabe in anderen Workspaces" else "$hiddenPendingApprovalCount Freigaben in anderen Workspaces"
                                L10n.AppLang.FR -> if (hiddenPendingApprovalCount == 1) "1 approbation en attente ailleurs" else "$hiddenPendingApprovalCount approbations en attente ailleurs"
                                L10n.AppLang.ID -> "$hiddenPendingApprovalCount persetujuan tertunda di Workspace lain"
                                L10n.AppLang.TH -> "รออนุมัติ $hiddenPendingApprovalCount รายการในเวิร์กสเปซอื่น"
                                L10n.AppLang.IT -> if (hiddenPendingApprovalCount == 1) "1 approvazione in attesa altrove" else "$hiddenPendingApprovalCount approvazioni in attesa altrove"
                                L10n.AppLang.PL -> "${L10n.plPlural(hiddenPendingApprovalCount, "zatwierdzenie oczekuje", "zatwierdzenia oczekują", "zatwierdzeń oczekuje")} w innych obszarach"
                                L10n.AppLang.AR -> "${L10n.arPlural(hiddenPendingApprovalCount, "0 موافقات معلقة", "موافقة واحدة معلقة", "موافقتان معلقتان", "$hiddenPendingApprovalCount موافقات معلقة", "$hiddenPendingApprovalCount موافقة معلقة", "$hiddenPendingApprovalCount موافقة معلقة")} في مساحات عمل أخرى"
                                L10n.AppLang.UK -> "${L10n.ukPlural(hiddenPendingApprovalCount, "схвалення очікує", "схвалення очікують", "схвалень очікує")} в інших просторах"
                                L10n.AppLang.HE -> "${L10n.hePlural(hiddenPendingApprovalCount, "אישור אחד ממתין", "2 אישורים ממתינים", "$hiddenPendingApprovalCount אישורים ממתינים")} בסביבות עבודה אחרות"
                                L10n.AppLang.MS -> "$hiddenPendingApprovalCount kelulusan tertunda di ruang kerja lain"
                                L10n.AppLang.ZH_HANT -> "其他工作區有 $hiddenPendingApprovalCount 個待審核"
                                L10n.AppLang.ZH -> "其他工作区有 $hiddenPendingApprovalCount 个待审批"
                            },
                            fontSize = 12.sp,
                            fontWeight = FontWeight.Medium,
                            color = colors.textPrimary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f)
                        )
                        Text(
                            text = when (L10n.currentLang) {
                                L10n.AppLang.EN -> "Show ›"
                                L10n.AppLang.JA -> "表示 ›"
                                L10n.AppLang.TR -> "Göster ›"
                                L10n.AppLang.VI -> "Xem ›"
                                L10n.AppLang.KO -> "보기 ›"
                                L10n.AppLang.PT_BR -> "Ver ›"
                                L10n.AppLang.RU -> "Открыть ›"
                                L10n.AppLang.ES -> "Ver ›"
                                L10n.AppLang.DE -> "Zeigen ›"
                                L10n.AppLang.FR -> "Voir ›"
                                L10n.AppLang.ID -> "Lihat ›"
                                L10n.AppLang.TH -> "ดู ›"
                                L10n.AppLang.IT -> "Mostra ›"
                                L10n.AppLang.PL -> "Pokaż ›"
                                L10n.AppLang.AR -> "عرض ›"
                                L10n.AppLang.UK -> "Переглянути ›"
                                L10n.AppLang.HE -> "הצג ›"
                                L10n.AppLang.MS -> "Lihat ›"
                                L10n.AppLang.ZH_HANT -> "檢視 ›"
                                L10n.AppLang.ZH -> "查看 ›"
                            },
                            fontSize = 11.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = colors.accentOrange,
                            maxLines = 1,
                            softWrap = false
                        )
                    }
                }
            }
        }

        // G2 & G3: Sticky Workbench toolbar + Status quick filter bar (Quota bar above scrolls away cleanly!)
        if (showWorkbenchHeaderBlock) {
            stickyHeader(key = "header_workbench_bar") {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(colors.background)
                        .padding(top = 6.dp, bottom = 6.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    if (showWorkbenchToolbar) {
                        WorkspaceSectionsToolbar(
                            sectionCount = headerSections.size,
                            isGroupedByWorkspace = isGroupedByWorkspace,
                            allCollapsed = headerSections.isNotEmpty() && headerSections.all { it.isCollapsed },
                            conversationSortOrder = conversationSortOrder,
                            showCollapseToggle = isGroupedByWorkspace && headerSections.size > 1 && selectedStatusFilter == StatusQuickFilter.ALL,
                            backgroundTaskCount = globalBackgroundTasks.size,
                            onOpenDrawer = onOpenWorkspaceDrawer,
                            onBackgroundTasksTap = onBackgroundTasksTap,
                            onToggleAllCollapse = { onToggleAllFoldersCollapse(headerSections) },
                            onSelectSortOrder = onSelectSortOrder,
                            onToggleGrouping = onToggleGrouping,
                            conversationGroupBy = conversationGroupBy,
                            sortProjectFoldersByRecentActivity = sortProjectFoldersByRecentActivity,
                            onSelectGroupBy = onSelectGroupBy,
                            onToggleSortProjectsByRecentActivity = onToggleSortProjectsByRecentActivity
                        )
                    } else if (hasGlobalTasks) {
                        if (groupConversationsByWorkspace) {
                            CompactBackgroundTasksPill(
                                count = globalBackgroundTasks.size,
                                onClick = onBackgroundTasksTap
                            )
                        } else {
                            GlobalBackgroundTasksCapsuleRow(
                                globalBackgroundTasks = globalBackgroundTasks,
                                appearProgress = globalTasksAppearAnim.value,
                                onBackgroundTasksTap = onBackgroundTasksTap
                            )
                        }
                    }
                    if (showStatusFilter) {
                        StatusQuickFilterBar(
                            selectedFilter = selectedStatusFilter,
                            counts = statusFilterCounts,
                            onSelectFilter = onSelectStatusFilter
                        )
                    }
                }
            }
        } else if (hasGlobalTasks) {
            item(key = "header_global_tasks") {
                if (groupConversationsByWorkspace) {
                    Box(modifier = Modifier.padding(top = 6.dp)) {
                        CompactBackgroundTasksPill(
                            count = globalBackgroundTasks.size,
                            onClick = onBackgroundTasksTap
                        )
                    }
                } else {
                    GlobalBackgroundTasksCapsuleRow(
                        globalBackgroundTasks = globalBackgroundTasks,
                        appearProgress = globalTasksAppearAnim.value,
                        onBackgroundTasksTap = onBackgroundTasksTap,
                        modifier = Modifier
                            .padding(top = 6.dp)
                            .zIndex(-1f)
                            .animateItem(
                                fadeInSpec = null,
                                placementSpec = spring(
                                    dampingRatio = Spring.DampingRatioMediumBouncy,
                                    stiffness = Spring.StiffnessLow
                                ),
                                fadeOutSpec = spring(
                                    dampingRatio = Spring.DampingRatioNoBouncy,
                                    stiffness = Spring.StiffnessMediumLow
                                )
                            )
                    )
                }
            }
        }

        if (conversations.isEmpty() && uniqueContentResults.isEmpty() && !isSearchingContent) {
            item(key = "empty_placeholder") {
                val activeFilter = selectedWorkspaceFilter
                val hasStatusFilter = selectedStatusFilter != StatusQuickFilter.ALL
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(vertical = 48.dp, horizontal = 16.dp),
                    verticalArrangement = Arrangement.Center,
                    horizontalAlignment = Alignment.CenterHorizontally
                ) {
                    Icon(
                        imageVector = when {
                            searchQuery.isNotEmpty() -> Icons.Default.Search
                            hasStatusFilter -> Icons.Default.FilterList
                            activeFilter != null && !activeFilter.isPureChat -> Icons.Default.Folder
                            else -> Icons.Default.ChatBubbleOutline
                        },
                        contentDescription = "Empty",
                        tint = colors.textMuted,
                        modifier = Modifier.size(44.dp)
                    )
                    Spacer(modifier = Modifier.height(12.dp))
                    Text(
                        text = when {
                            activeFilter != null && searchQuery.isNotEmpty() -> "在「%s」中未找到匹配会话".loc(activeFilter.displayName)
                            activeFilter != null && hasStatusFilter -> "「%s」暂无%s会话".loc(activeFilter.displayName, selectedStatusFilter.title)
                            activeFilter != null -> "「%s」暂无会话".loc(activeFilter.displayName)
                            hasStatusFilter -> "暂无「%s」状态的会话".loc(selectedStatusFilter.title)
                            searchQuery.isEmpty() -> "暂无会话".loc
                            else -> "未找到匹配会话".loc
                        },
                        color = colors.textPrimary,
                        fontSize = 17.sp,
                        fontWeight = FontWeight.SemiBold,
                        textAlign = TextAlign.Center
                    )
                    Spacer(modifier = Modifier.height(4.dp))
                    Text(
                        text = when {
                            hasStatusFilter -> "可切换其他状态胶囊，或清除状态筛选查看全部会话".loc
                            activeFilter != null -> "可点击右上角 + 新建会话，或返回全部会话".loc
                            searchQuery.isEmpty() -> "可点击右上角 + 开启新会话，或下拉刷新同步".loc
                            else -> "请尝试其他关键词搜索".loc
                        },
                        color = colors.textSecondary,
                        fontSize = 13.sp,
                        textAlign = TextAlign.Center
                    )
                    if (hasStatusFilter) {
                        Spacer(modifier = Modifier.height(16.dp))
                        Button(
                            onClick = onClearStatusFilter,
                            colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo)
                        ) {
                            Text("清除状态筛选".loc)
                        }
                    } else if (activeFilter != null) {
                        Spacer(modifier = Modifier.height(16.dp))
                        Button(
                            onClick = onClearWorkspaceFilter,
                            colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo)
                        ) {
                            Text("查看全部会话".loc)
                        }
                    } else if (searchQuery.isEmpty()) {
                        Spacer(modifier = Modifier.height(16.dp))
                        Button(
                            onClick = onRefresh,
                            colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo)
                        ) {
                            Text("刷新列表".loc)
                        }
                    }
                }
            }
        } else if (isGroupedByWorkspace) {
            workspaceSections.forEachIndexed { secIdx, section ->
                item(key = "folder_header_${section.folderId}", contentType = "folder_header") {
                    WorkspaceFolderHeaderRow(
                        section = section,
                        isHighlighted = highlightedFolderId == section.folderId,
                        onToggleCollapse = { onToggleFolderCollapse(section.folderId) },
                        onLongPress = { onLongPressFolder(section) },
                        onNewConversation = { onNewConversationInFolder(section) },
                        modifier = Modifier
                            .padding(top = if (secIdx == 0) 6.dp else 10.dp, bottom = 2.dp)
                            .animateItem(
                                fadeInSpec = null,
                                fadeOutSpec = null,
                                placementSpec = spring(
                                    dampingRatio = Spring.DampingRatioNoBouncy,
                                    stiffness = Spring.StiffnessMediumLow
                                )
                            )
                    )
                }

                if (!section.isCollapsed) {
                    items(
                        section.visibleGroups,
                        key = { it.root.id },
                        contentType = { if (it.branches.isNotEmpty()) "conv_group_branches" else "conv_row" }
                    ) { group ->
                        val conversation = group.root
                        val hasDraft = conversation.isDraft || hasDraftFor(conversation.id)
                        val isFirst = conversation.id == firstConversationId
                        val hasBranches = group.branches.isNotEmpty()

                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(top = 4.dp)
                                .animateItem(
                                    fadeInSpec = null,
                                    fadeOutSpec = null,
                                    placementSpec = spring(
                                        dampingRatio = Spring.DampingRatioNoBouncy,
                                        stiffness = Spring.StiffnessMediumLow
                                    )
                                )
                        ) {
                            SwipeableConversationCard(
                                modifier = Modifier
                                    .offset { androidx.compose.ui.unit.IntOffset(if (isFirst) firstCardPeekOffset.toInt() else 0, 0) },
                                conversation = conversation,
                                hasDraft = hasDraft,
                                isEmbeddedBranchChild = false,
                                isInWorkspaceFolder = true,
                                isRecentlyReturned = (lastReturnedConversationId == conversation.id),
                                isSelectedInSplit = (selectedConversationId != null && selectedConversationId == conversation.id),
                                showConversationBranchBadge = showConversationBranchBadge,
                                conversationSortOrder = conversationSortOrder,
                                isSwiped = (swipedConversationId == conversation.id),
                                onSwipeOpened = {
                                    tipsPrefs?.edit()?.putBoolean("has_seen_swipe_gesture_hint", true)?.apply()
                                    onSwipedConversationIdChange(conversation.id)
                                },
                                onSwipeClosed = {
                                    if (swipedConversationId == conversation.id) {
                                        onSwipedConversationIdChange(null)
                                    }
                                },
                                onStartDrag = {
                                    if (swipedConversationId != null && swipedConversationId != conversation.id) {
                                        onSwipedConversationIdChange(null)
                                    }
                                },
                                onClick = {
                                    if (swipedConversationId != null) {
                                        onSwipedConversationIdChange(null)
                                    } else {
                                        onSelect(
                                            conversation.id,
                                            conversation.displayTitle,
                                            false,
                                            conversation.isUnread,
                                            conversation.status,
                                            conversation.lastModifiedTime
                                        )
                                    }
                                },
                                onWorkspaceTap = if (cardIconWorkspaceFilterEnabled) {
                                    {
                                        if (swipedConversationId != null) {
                                            onSwipedConversationIdChange(null)
                                        } else {
                                            onWorkspaceTagTap(conversation)
                                        }
                                    }
                                } else {
                                    null
                                },
                                onWorkspaceIconBoundsChanged = null,
                                onLongClick = { onRename(conversation) },
                                onDelete = {
                                    onSwipedConversationIdChange(null)
                                    onDelete(conversation)
                                },
                                onPin = {
                                    onSwipedConversationIdChange(null)
                                    onPin(conversation)
                                },
                                onArchive = {
                                    onSwipedConversationIdChange(null)
                                    onArchive(conversation)
                                }
                            )

                            if (hasBranches) {
                                val hasAction = group.branches.any { it.status.needsAction }
                                val isExpanded = when {
                                    isSearchingBranches -> conversation.id !in searchCollapsedBranchParentIds
                                    hasAction -> conversation.id !in manuallyCollapsedActionBranchParentIds
                                    else -> conversation.id in expandedBranchParentIds
                                }
                                val aggStatus = when {
                                    hasAction -> BranchAggregateStatus.ACTION
                                    group.branches.any { it.status.isError } -> BranchAggregateStatus.ERROR
                                    group.branches.any { it.isWorking } -> BranchAggregateStatus.WORKING
                                    group.branches.any { it.isDraft || hasDraftFor(it.id) } -> BranchAggregateStatus.DRAFT
                                    group.branches.any { it.isUnread } -> BranchAggregateStatus.UNREAD
                                    else -> BranchAggregateStatus.NONE
                                }

                                BranchGroupDrawer(
                                    branches = group.branches,
                                    isExpanded = isExpanded,
                                    aggregateStatus = aggStatus,
                                    hasDraftFor = hasDraftFor,
                                    lastReturnedConversationId = lastReturnedConversationId,
                                    selectedConversationId = selectedConversationId,
                                    swipedConversationId = swipedConversationId,
                                    onSwipedConversationIdChange = { id ->
                                        if (id != null) {
                                            tipsPrefs?.edit()?.putBoolean("has_seen_swipe_gesture_hint", true)?.apply()
                                        }
                                        onSwipedConversationIdChange(id)
                                    },
                                    onToggle = {
                                        onSwipedConversationIdChange(null)
                                        onToggleBranchGroup(conversation.id, hasAction)
                                    },
                                    onSelectChild = { child ->
                                        if (swipedConversationId != null) {
                                            onSwipedConversationIdChange(null)
                                        } else {
                                            onSelect(
                                                child.id,
                                                child.displayTitle,
                                                false,
                                                child.isUnread,
                                                child.status,
                                                child.lastModifiedTime
                                            )
                                        }
                                    },
                                    onLongClickChild = { child -> onRename(child) },
                                    onDeleteChild = { child ->
                                        onSwipedConversationIdChange(null)
                                        onDelete(child)
                                    }
                                )
                            }
                        }
                    }

                    if (section.hiddenOverflowCount > 0 || section.isExpandedOverflow) {
                        item(key = "folder_overflow_${section.folderId}", contentType = "folder_overflow") {
                            WorkspaceOverflowRow(
                                section = section,
                                hasLocalDraft = hasDraftFor,
                                onToggleOverflow = { onToggleFolderOverflow(section.folderId) },
                                modifier = Modifier
                                    .padding(
                                        top = if (section.isExpandedOverflow) 4.dp else 0.dp,
                                        bottom = if (section.isExpandedOverflow) 4.dp else 6.dp
                                    )
                                    .animateItem(
                                        fadeInSpec = null,
                                        fadeOutSpec = null,
                                        placementSpec = spring(
                                            dampingRatio = Spring.DampingRatioNoBouncy,
                                            stiffness = Spring.StiffnessMediumLow
                                        )
                                    )
                            )
                        }
                    }
                }
            }
        } else {
            items(
                displayGroups,
                key = { it.root.id },
                contentType = { if (it.branches.isNotEmpty()) "conv_group_branches" else "conv_row" }
            ) { group ->
                val conversation = group.root
                val hasDraft = conversation.isDraft || hasDraftFor(conversation.id)
                val isFirst = conversation.id == firstConversationId
                val hasBranches = group.branches.isNotEmpty()

                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(top = if (isFirst) 6.dp else 4.5.dp)
                        .animateItem(
                            fadeInSpec = null,
                            fadeOutSpec = null,
                            placementSpec = spring(
                                dampingRatio = Spring.DampingRatioNoBouncy,
                                stiffness = Spring.StiffnessMediumLow
                            )
                        )
                ) {
                    SwipeableConversationCard(
                        modifier = Modifier
                            .offset { androidx.compose.ui.unit.IntOffset(if (isFirst) firstCardPeekOffset.toInt() else 0, 0) },
                        conversation = conversation,
                        hasDraft = hasDraft,
                        isEmbeddedBranchChild = false,
                        isInWorkspaceFolder = false,
                        isRecentlyReturned = (lastReturnedConversationId == conversation.id),
                        isSelectedInSplit = (selectedConversationId != null && selectedConversationId == conversation.id),
                        showConversationBranchBadge = showConversationBranchBadge,
                        conversationSortOrder = conversationSortOrder,
                        isSwiped = (swipedConversationId == conversation.id),
                        onSwipeOpened = {
                            tipsPrefs?.edit()?.putBoolean("has_seen_swipe_gesture_hint", true)?.apply()
                            onSwipedConversationIdChange(conversation.id)
                        },
                        onSwipeClosed = {
                            if (swipedConversationId == conversation.id) {
                                onSwipedConversationIdChange(null)
                            }
                        },
                        onStartDrag = {
                            if (swipedConversationId != null && swipedConversationId != conversation.id) {
                                onSwipedConversationIdChange(null)
                            }
                        },
                        onClick = {
                            if (swipedConversationId != null) {
                                onSwipedConversationIdChange(null)
                            } else {
                                onSelect(
                                    conversation.id,
                                    conversation.displayTitle,
                                    false,
                                    conversation.isUnread,
                                    conversation.status,
                                    conversation.lastModifiedTime
                                )
                            }
                        },
                        onWorkspaceTap = if (cardIconWorkspaceFilterEnabled) {
                            {
                                if (swipedConversationId != null) {
                                    onSwipedConversationIdChange(null)
                                } else {
                                    onWorkspaceTagTap(conversation)
                                }
                            }
                        } else {
                            null
                        },
                        onWorkspaceIconBoundsChanged = if (isFirst && cardIconWorkspaceFilterEnabled) onFirstCardWorkspaceIconBoundsChanged else null,
                        onLongClick = { onRename(conversation) },
                        onDelete = {
                            onSwipedConversationIdChange(null)
                            onDelete(conversation)
                        },
                        onPin = {
                            onSwipedConversationIdChange(null)
                            onPin(conversation)
                        },
                        onArchive = {
                            onSwipedConversationIdChange(null)
                            onArchive(conversation)
                        }
                    )

                    if (hasBranches) {
                        val hasAction = group.branches.any { it.status.needsAction }
                        val isExpanded = when {
                            isSearchingBranches -> conversation.id !in searchCollapsedBranchParentIds
                            hasAction -> conversation.id !in manuallyCollapsedActionBranchParentIds
                            else -> conversation.id in expandedBranchParentIds
                        }
                        val aggStatus = when {
                            hasAction -> BranchAggregateStatus.ACTION
                            group.branches.any { it.status.isError } -> BranchAggregateStatus.ERROR
                            group.branches.any { it.isWorking } -> BranchAggregateStatus.WORKING
                            group.branches.any { it.isDraft || hasDraftFor(it.id) } -> BranchAggregateStatus.DRAFT
                            group.branches.any { it.isUnread } -> BranchAggregateStatus.UNREAD
                            else -> BranchAggregateStatus.NONE
                        }

                        BranchGroupDrawer(
                            branches = group.branches,
                            isExpanded = isExpanded,
                            aggregateStatus = aggStatus,
                            hasDraftFor = hasDraftFor,
                            lastReturnedConversationId = lastReturnedConversationId,
                            selectedConversationId = selectedConversationId,
                            swipedConversationId = swipedConversationId,
                            onSwipedConversationIdChange = { id ->
                                if (id != null) {
                                    tipsPrefs?.edit()?.putBoolean("has_seen_swipe_gesture_hint", true)?.apply()
                                }
                                onSwipedConversationIdChange(id)
                            },
                            onToggle = {
                                onSwipedConversationIdChange(null)
                                onToggleBranchGroup(conversation.id, hasAction)
                            },
                            onSelectChild = { child ->
                                if (swipedConversationId != null) {
                                    onSwipedConversationIdChange(null)
                                } else {
                                    onSelect(
                                        child.id,
                                        child.displayTitle,
                                        false,
                                        child.isUnread,
                                        child.status,
                                        child.lastModifiedTime
                                    )
                                }
                            },
                            onLongClickChild = { child -> onRename(child) },
                            onDeleteChild = { child ->
                                onSwipedConversationIdChange(null)
                                onDelete(child)
                            }
                        )
                    }
                }
            }
        }

        if (selectedWorkspaceFilter == null && searchQuery.isBlank() && archivedCount > 0) {
            item(key = "archived_conversations_footer") {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(top = 6.dp)
                        .clip(RoundedCornerShape(12.dp))
                        .clickable { onSelectWorkspaceFilter(WorkspaceFilter.Archived) }
                        .padding(vertical = 10.dp),
                    horizontalArrangement = Arrangement.Center,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Icon(
                        imageVector = Icons.Default.Inventory2,
                        contentDescription = null,
                        tint = colors.textSecondary,
                        modifier = Modifier.size(14.dp)
                    )
                    Spacer(modifier = Modifier.width(6.dp))
                    Text(
                        text = "已归档会话 (%d)".loc(archivedCount),
                        color = colors.textSecondary,
                        fontSize = 12.5.sp,
                        fontWeight = FontWeight.Medium
                    )
                    Spacer(modifier = Modifier.width(4.dp))
                    Icon(
                        imageVector = Icons.AutoMirrored.Filled.NavigateNext,
                        contentDescription = null,
                        tint = colors.textMuted,
                        modifier = Modifier.size(14.dp)
                    )
                }
            }
        }

        // 对话内容命中（language_server 全文搜索），与上面的标题/工作区匹配并列
        if (searchQuery.isNotBlank() && (uniqueContentResults.isNotEmpty() || isSearchingContent)) {
            item(key = "content_hits_header", contentType = "content_hits_header") {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(top = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Text(
                        text = "对话内容匹配".loc,
                        color = colors.textSecondary,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold
                    )
                    if (isSearchingContent) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(12.dp),
                            strokeWidth = 1.5.dp,
                            color = colors.textMuted
                        )
                    }
                }
            }
            items(
                uniqueContentResults,
                key = { "hit_${it.cascadeId.trim()}" },
                contentType = { "content_hit" }
            ) { hit ->
                ContentHitCard(
                    hit = hit,
                    onClick = {
                        if (swipedConversationId != null) {
                            onSwipedConversationIdChange(null)
                        } else {
                            onSelectContentHit(hit)
                        }
                    }
                )
            }
        }
    }
}

@Composable
internal fun ContentHitCard(
    hit: com.antigravity.mobile.data.model.ConversationSearchResult,
    onClick: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val highlight = colors.accentOrange.copy(alpha = 0.28f)
    val annotated = remember(hit.snippet, hit.snippetMatchRanges, highlight) {
        androidx.compose.ui.text.buildAnnotatedString {
            append(hit.snippet)
            com.antigravity.mobile.ui.util.highlightRanges(hit.snippet, hit.snippetMatchRanges).forEach { r ->
                addStyle(
                    androidx.compose.ui.text.SpanStyle(background = highlight, fontWeight = FontWeight.SemiBold),
                    r.first,
                    r.last + 1
                )
            }
        }
    }
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(top = 6.dp)
            .clip(RoundedCornerShape(14.dp))
            .background(colors.surface)
            .border(0.5.dp, colors.border, RoundedCornerShape(14.dp))
            .clickable(onClick = onClick)
            .padding(horizontal = 14.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(6.dp)
    ) {
        Text(
            text = hit.title.ifBlank { "未命名会话".loc },
            color = colors.textPrimary,
            fontSize = 15.sp,
            fontWeight = FontWeight.SemiBold,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis
        )
        if (hit.snippet.isNotBlank()) {
            Text(
                text = annotated,
                color = colors.textSecondary,
                fontSize = 13.sp,
                lineHeight = 18.sp,
                maxLines = 3,
                overflow = TextOverflow.Ellipsis
            )
        }
        val wsName = hit.workspaceName?.trim().orEmpty()
        val metaText = when {
            hit.isSideQuestion && wsName.isNotEmpty() -> "↳ /btw · $wsName"
            hit.isSideQuestion -> "↳ /btw"
            else -> wsName
        }
        if (metaText.isNotEmpty()) {
            Text(text = metaText, color = colors.textMuted, fontSize = 11.5.sp, maxLines = 1)
        }
    }
}

@Composable
internal fun WorkspaceFilterCapsule(
    activeFilter: WorkspaceFilter,
    options: List<WorkspaceFilterOption>,
    totalVisibleCount: Int,
    archivedCount: Int = 0,
    workspaceTotalCount: Int,
    hiddenPendingApprovalCount: Int = 0,
    conversationSortOrder: String = com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_RECENT,
    onSelectSortOrder: (String) -> Unit = {},
    onSelectFilter: (WorkspaceFilter) -> Unit,
    onClear: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    var menuExpanded by remember { mutableStateOf(false) }
    val isActiveScheduled = options.firstOrNull { it.filter == activeFilter }?.isScheduledTask == true

    Row(
        modifier = modifier
            .fillMaxWidth()
            .clip(CircleShape)
            .background(colors.surface)
            .border(0.8.dp, colors.accentIndigo.copy(alpha = 0.28f), CircleShape)
            .padding(horizontal = 12.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        Box(modifier = Modifier.weight(1f)) {
            Row(
                modifier = Modifier
                    .clip(RoundedCornerShape(8.dp))
                    .clickable(
                        interactionSource = remember { MutableInteractionSource() },
                        indication = null
                    ) { menuExpanded = true }
                    .padding(vertical = 1.dp, horizontal = 2.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(5.dp)
            ) {
                Icon(
                    imageVector = when {
                        activeFilter.isStarred -> Icons.Default.Star
                        activeFilter.isArchived -> Icons.Default.Inventory2
                        activeFilter.isPureChat -> Icons.Default.ChatBubbleOutline
                        else -> Icons.Default.Folder
                    },
                    contentDescription = null,
                    tint = if (activeFilter.isStarred) Color(0xFFF59E0B) else colors.accentIndigo,
                    modifier = Modifier.size(14.dp)
                )
                Text(
                    text = activeFilter.displayName,
                    fontSize = 12.5.sp,
                    fontWeight = FontWeight.SemiBold,
                    fontFamily = if (activeFilter.isPureChat || activeFilter.isArchived || activeFilter.isStarred) FontFamily.Default else FontFamily.Monospace,
                    color = colors.textPrimary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false)
                )
                if (isActiveScheduled) {
                    Icon(
                        imageVector = Icons.Default.Alarm,
                        contentDescription = "定时任务".loc,
                        tint = colors.textSecondary,
                        modifier = Modifier.size(13.dp)
                    )
                }
                Icon(
                    imageVector = Icons.Default.KeyboardArrowDown,
                    contentDescription = "切换工作区".loc,
                    tint = colors.textSecondary,
                    modifier = Modifier.size(16.dp)
                )
            }

            DropdownMenu(
                expanded = menuExpanded,
                onDismissRequest = { menuExpanded = false },
                containerColor = colors.surface
            ) {
                DropdownMenuItem(
                    text = {
                        Text(
                            text = "全部会话 (%d)".loc(totalVisibleCount),
                            color = colors.textPrimary,
                            fontSize = 14.sp
                        )
                    },
                    leadingIcon = {
                        Icon(
                            imageVector = Icons.Default.Inbox,
                            contentDescription = null,
                            tint = colors.textSecondary,
                            modifier = Modifier.size(18.dp)
                        )
                    },
                    onClick = {
                        menuExpanded = false
                        onClear()
                    }
                )
                if (options.isNotEmpty()) {
                    HorizontalDivider(thickness = 0.5.dp, color = colors.border)
                    options.forEach { opt ->
                        val isCurrent = opt.filter == activeFilter
                        DropdownMenuItem(
                            text = {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(5.dp)
                                ) {
                                    Text(
                                        text = "${opt.filter.displayName} (${opt.count})",
                                        color = if (isCurrent) colors.accentIndigo else colors.textPrimary,
                                        fontWeight = if (isCurrent) FontWeight.SemiBold else FontWeight.Normal,
                                        fontSize = 14.sp,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f, fill = false)
                                    )
                                    if (opt.isScheduledTask) {
                                        Icon(
                                            imageVector = Icons.Default.Alarm,
                                            contentDescription = "定时任务".loc,
                                            tint = if (isCurrent) colors.accentIndigo else colors.textMuted,
                                            modifier = Modifier.size(14.dp)
                                        )
                                    }
                                }
                            },
                            leadingIcon = {
                                Icon(
                                    imageVector = when {
                                        opt.filter.isStarred -> Icons.Default.Star
                                        opt.filter.isArchived -> Icons.Default.Inventory2
                                        opt.filter.isPureChat -> Icons.Default.ChatBubbleOutline
                                        else -> Icons.Default.Folder
                                    },
                                    contentDescription = null,
                                    tint = when {
                                        opt.filter.isStarred -> Color(0xFFF59E0B)
                                        isCurrent -> colors.accentIndigo
                                        else -> colors.textSecondary
                                    },
                                    modifier = Modifier.size(18.dp)
                                )
                            },
                            trailingIcon = if (isCurrent) {
                                {
                                    Icon(
                                        imageVector = Icons.Default.Check,
                                        contentDescription = null,
                                        tint = colors.accentIndigo,
                                        modifier = Modifier.size(17.dp)
                                    )
                                }
                            } else null,
                            onClick = {
                                menuExpanded = false
                                onSelectFilter(opt.filter)
                            }
                        )
                    }
                }
                HorizontalDivider(thickness = 0.5.dp, color = colors.border)
                DropdownMenuItem(
                    text = {
                        Text(
                            text = "会话排序".loc,
                            fontSize = 11.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = colors.textSecondary
                        )
                    },
                    enabled = false,
                    onClick = {}
                )
                val isRecentSort = conversationSortOrder != com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_CREATED
                DropdownMenuItem(
                    text = {
                        Text(
                            text = "最近活跃".loc,
                            color = if (isRecentSort) colors.accentIndigo else colors.textPrimary,
                            fontWeight = if (isRecentSort) FontWeight.SemiBold else FontWeight.Normal,
                            fontSize = 14.sp
                        )
                    },
                    leadingIcon = {
                        Icon(
                            imageVector = Icons.Default.Schedule,
                            contentDescription = null,
                            tint = if (isRecentSort) colors.accentIndigo else colors.textSecondary,
                            modifier = Modifier.size(18.dp)
                        )
                    },
                    trailingIcon = if (isRecentSort) {
                        {
                            Icon(
                                imageVector = Icons.Default.Check,
                                contentDescription = null,
                                tint = colors.accentIndigo,
                                modifier = Modifier.size(17.dp)
                            )
                        }
                    } else null,
                    onClick = {
                        menuExpanded = false
                        onSelectSortOrder(com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_RECENT)
                    }
                )
                DropdownMenuItem(
                    text = {
                        Text(
                            text = "创建时间".loc,
                            color = if (!isRecentSort) colors.accentIndigo else colors.textPrimary,
                            fontWeight = if (!isRecentSort) FontWeight.SemiBold else FontWeight.Normal,
                            fontSize = 14.sp
                        )
                    },
                    leadingIcon = {
                        Icon(
                            imageVector = Icons.Default.CalendarToday,
                            contentDescription = null,
                            tint = if (!isRecentSort) colors.accentIndigo else colors.textSecondary,
                            modifier = Modifier.size(18.dp)
                        )
                    },
                    trailingIcon = if (!isRecentSort) {
                        {
                            Icon(
                                imageVector = Icons.Default.Check,
                                contentDescription = null,
                                tint = colors.accentIndigo,
                                modifier = Modifier.size(17.dp)
                            )
                        }
                    } else null,
                    onClick = {
                        menuExpanded = false
                        onSelectSortOrder(com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_CREATED)
                    }
                )
            }
        }

        Text(
            text = if (workspaceTotalCount == 1) "1 个会话".loc else "%d 个会话".loc(workspaceTotalCount),
            fontSize = 11.5.sp,
            fontWeight = FontWeight.Medium,
            color = colors.textSecondary,
            maxLines = 1,
            softWrap = false
        )

        Icon(
            imageVector = Icons.Default.Cancel,
            contentDescription = "退出项目筛选".loc,
            tint = colors.textMuted,
            modifier = Modifier
                .size(18.dp)
                .clip(CircleShape)
                .clickable(onClick = onClear)
        )
    }
}


@Composable
internal fun GlobalBackgroundTasksCapsuleRow(
    globalBackgroundTasks: List<com.antigravity.mobile.data.model.GlobalBackgroundTaskItem>,
    appearProgress: Float,
    onBackgroundTasksTap: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val count = globalBackgroundTasks.size
    val daemonCount = globalBackgroundTasks.count { it.isDaemon }
    Row(
        modifier = modifier
            .fillMaxWidth()
            .graphicsLayer {
                val p = appearProgress
                val scale = 0.92f + 0.08f * p
                scaleX = scale
                scaleY = scale
                translationY = -12.dp.toPx() * (1f - p)
                alpha = p.coerceIn(0f, 1f)
            }
            .clip(CircleShape)
            .background(colors.surface)
            .border(0.8.dp, colors.accentIndigo.copy(alpha = 0.28f), CircleShape)
            .clickable { onBackgroundTasksTap() }
            .padding(horizontal = 12.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        androidx.compose.runtime.CompositionLocalProvider(
            androidx.compose.ui.platform.LocalLayoutDirection provides androidx.compose.ui.unit.LayoutDirection.Ltr
        ) {
            Text(
                text = ">_",
                fontSize = 11.sp,
                fontFamily = FontFamily.Monospace,
                fontWeight = FontWeight.Bold,
                color = colors.accentIndigo
            )
        }
        Text(
            text = if (daemonCount > 0) "${count} 个后台任务运行中（${daemonCount} 个常驻）".loc else "${count} 个后台任务运行中".loc,
            fontSize = 12.sp,
            fontWeight = FontWeight.Medium,
            color = colors.textPrimary,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.weight(1f)
        )
        Text(
            text = "管理 ›".loc,
            fontSize = 11.5.sp,
            fontWeight = FontWeight.SemiBold,
            color = colors.accentIndigo,
            maxLines = 1,
            softWrap = false
        )
    }
}


internal fun computeEdgeJumpAlpha(
    listState: LazyListState,
    jumpToTopActive: Boolean
): Float {
    val info = listState.layoutInfo
    val total = info.totalItemsCount
    val visible = info.visibleItemsInfo
    if (total <= 3 || visible.isEmpty() || (!listState.canScrollBackward && !listState.canScrollForward)) {
        return 0f
    }
    var sumHeight = 0
    for (i in visible.indices) {
        sumHeight += visible[i].size
    }
    val avgH = (sumHeight.toFloat() / visible.size).coerceAtLeast(120f)
    return if (jumpToTopActive) {
        if (!listState.canScrollBackward) {
            0f
        } else {
            val distPx = listState.firstVisibleItemIndex * avgH + listState.firstVisibleItemScrollOffset
            ((distPx - 60f) / 680f).coerceIn(0f, 1f)
        }
    } else {
        if (!listState.canScrollForward) {
            0f
        } else {
            val lastVis = visible.last()
            val remainingItems = (total - 1 - lastVis.index).coerceAtLeast(0)
            val tailOverflow = (lastVis.offset + lastVis.size - info.viewportEndOffset).coerceAtLeast(0)
            val distPx = remainingItems * avgH + tailOverflow
            ((distPx - 60f) / 680f).coerceIn(0f, 1f)
        }
    }
}

/**
 * Isolated recompose scope for the home list Scroll-to-Top / Scroll-to-Bottom floating button:
 * continuous fade alpha is read inside [graphicsLayer] (draw phase) so scrolling never triggers
 * parent [ConversationListScreen] recompositions.
 */
@Composable
internal fun BoxScope.ListEdgeJumpFloatingButton(listState: LazyListState) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val coroutineScope = rememberCoroutineScope()
    var listJumpToTopActive by remember { mutableStateOf(false) }

    LaunchedEffect(listState) {
        var prevFirst = 0
        var prevOffset = 0
        snapshotFlow {
            Triple(
                listState.firstVisibleItemIndex to listState.firstVisibleItemScrollOffset,
                listState.canScrollBackward,
                listState.canScrollForward
            )
        }.collect { (pos, canBack, canFwd) ->
            when {
                !canBack -> listJumpToTopActive = false
                !canFwd -> listJumpToTopActive = true
                pos.first > prevFirst || (pos.first == prevFirst && pos.second > prevOffset + 12) -> {
                    listJumpToTopActive = false
                }
                pos.first < prevFirst || (pos.first == prevFirst && pos.second < prevOffset - 12) -> {
                    listJumpToTopActive = true
                }
            }
            prevFirst = pos.first
            prevOffset = pos.second
        }
    }

    val isVisible by remember(listState, listJumpToTopActive) {
        derivedStateOf { computeEdgeJumpAlpha(listState, listJumpToTopActive) > 0.02f }
    }
    val isClickable by remember(listState, listJumpToTopActive) {
        derivedStateOf { computeEdgeJumpAlpha(listState, listJumpToTopActive) > 0.12f }
    }

    if (isVisible) {
        Box(
            modifier = Modifier
                .align(Alignment.BottomEnd)
                .windowInsetsPadding(WindowInsets.navigationBars.union(WindowInsets.ime))
                .padding(end = 16.dp, bottom = 82.dp)
                .zIndex(220f)
                .graphicsLayer { alpha = computeEdgeJumpAlpha(listState, listJumpToTopActive) }
                .size(40.dp)
                .shadow(elevation = 4.dp, shape = CircleShape)
                .clip(CircleShape)
                .background(colors.surfaceVariant.copy(alpha = 0.90f))
                .border(width = 0.7.dp, color = colors.accentIndigo.copy(alpha = 0.28f), shape = CircleShape)
                .clickable(enabled = isClickable) {
                    haptic.light()
                    coroutineScope.launch {
                        if (listJumpToTopActive) {
                            listState.animateScrollToItem(0)
                        } else {
                            val lastIdx = (listState.layoutInfo.totalItemsCount - 1).coerceAtLeast(0)
                            listState.animateScrollToItem(lastIdx)
                        }
                    }
                },
            contentAlignment = Alignment.Center
        ) {
            Icon(
                imageVector = if (listJumpToTopActive) Icons.Default.KeyboardDoubleArrowUp else Icons.Default.KeyboardDoubleArrowDown,
                contentDescription = if (listJumpToTopActive) "回到顶部".loc else "直达底部".loc,
                modifier = Modifier.size(19.dp),
                tint = colors.accentIndigo
            )
        }
    }
}

