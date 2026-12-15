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
fun ConversationListScreen(
    viewModel: ConversationListViewModel,
    onSelectConversation: (cascadeId: String, title: String, isNew: Boolean, isUnread: Boolean, status: com.antigravity.mobile.data.model.ConversationStatus, lastModifiedTime: String?) -> Unit,
    onNavigateToPair: () -> Unit,
    modifier: Modifier = Modifier,
    dismissModalsTrigger: Int = 0,
    openQuotaRequested: Boolean = false,
    onConsumeOpenQuota: () -> Unit = {},
    openNewWorkspaceRequested: Boolean = false,
    onConsumeOpenNewWorkspace: () -> Unit = {},
    onSelectSideQuestionFromSearch: ((parentId: String, sideId: String, sideTitle: String, lastModifiedTime: String?) -> Unit)? = null,
    onAddGateway: () -> Unit = {},
    isInSplitLayout: Boolean = false,
    selectedConversationId: String? = null,
    externalListState: LazyListState? = null,
    onOpenSettingsExternal: ((openHostUpdates: Boolean, targetProfileId: String?) -> Unit)? = null
) {
    val uiState by viewModel.uiState.collectAsStateWithLifecycle()
    val searchQuery by viewModel.searchQuery.collectAsStateWithLifecycle()
    val expandedBranchParentIds by viewModel.expandedBranchParentIds.collectAsStateWithLifecycle()
    val searchCollapsedBranchParentIds by viewModel.searchCollapsedBranchParentIds.collectAsStateWithLifecycle()
    val manuallyCollapsedActionBranchParentIds by viewModel.manuallyCollapsedActionBranchParentIds.collectAsStateWithLifecycle()
    val selectedWorkspaceFilter by viewModel.selectedWorkspaceFilter.collectAsStateWithLifecycle()
    val workspaceFilterOptions by viewModel.workspaceFilterOptions.collectAsStateWithLifecycle()
    val totalVisibleCount by viewModel.totalVisibleCount.collectAsStateWithLifecycle()
    val archivedCount by viewModel.archivedCount.collectAsStateWithLifecycle()
    val workspaceTotalCount by viewModel.workspaceTotalCount.collectAsStateWithLifecycle()
    val hiddenPendingApprovalCount by viewModel.hiddenPendingApprovalCount.collectAsStateWithLifecycle()
    val contentResults by viewModel.contentResults.collectAsStateWithLifecycle()
    val compat by com.antigravity.mobile.data.model.GatewayCompatStore.state.collectAsStateWithLifecycle()
    val linkSnapshot by viewModel.linkSnapshot.collectAsStateWithLifecycle()
    val isSearchingContent by viewModel.isSearchingContent.collectAsStateWithLifecycle()
    val globalBackgroundTasks by viewModel.globalBackgroundTasks.collectAsStateWithLifecycle()
    // 1-bit distinctUntilChanged gate so periodic 30s quota updates only recompose QuotaStatusBar, never root/list.
    val hasQuotaBar by remember(viewModel) {
        kotlinx.coroutines.flow.combine(
            viewModel.quotaData,
            viewModel.prefs.selectedQuotaBucketFlow
        ) { q, bucket ->
            q?.currentAccount?.resolvedQuotaDisplay(bucket) != null
        }.distinctUntilChanged()
    }.collectAsStateWithLifecycle(
        initialValue = viewModel.quotaData.value?.currentAccount?.resolvedQuotaDisplay(
            viewModel.prefs.selectedQuotaBucketFlow.value
        ) != null
    )
    val conversationSortOrder by viewModel.prefs.conversationSortOrderFlow.collectAsStateWithLifecycle()
    val groupConversationsByWorkspace by viewModel.prefs.groupConversationsByWorkspaceFlow.collectAsStateWithLifecycle()
    val showHomeStatusFilterBar by viewModel.prefs.showHomeStatusFilterBarFlow.collectAsStateWithLifecycle()
    val showConversationBranchBadge by viewModel.prefs.showConversationBranchBadgeFlow.collectAsStateWithLifecycle()
    val showActiveHostAsHomeTitle by viewModel.prefs.showActiveHostAsHomeTitleFlow.collectAsStateWithLifecycle()
    val isDemoMode by viewModel.prefs.isDemoModeFlow.collectAsStateWithLifecycle()
    val selectedStatusFilter by viewModel.selectedStatusFilter.collectAsStateWithLifecycle()
    val statusFilterCounts by viewModel.statusFilterCounts.collectAsStateWithLifecycle()
    val isGroupedByWorkspace by viewModel.isGroupedByWorkspace.collectAsStateWithLifecycle()
    val lastReturnedConversationId by viewModel.lastReturnedConversationId.collectAsStateWithLifecycle()
    val workspaceSections by viewModel.workspaceSections.collectAsStateWithLifecycle()
    val allWorkspaceSections by viewModel.allWorkspaceSections.collectAsStateWithLifecycle()
    val syncWarningMessage by viewModel.syncWarningMessage.collectAsStateWithLifecycle()
    val syncWarningLaunchState by viewModel.syncWarningLaunchState.collectAsStateWithLifecycle()
    val textToolbar = LocalTextToolbar.current
    val screenContext = LocalContext.current
    LaunchedEffect(Unit) {
        com.antigravity.mobile.data.service.DiagnosticLogStore.setCurrentScreen("ConversationList")
        textToolbar.hide()
        kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
            com.antigravity.mobile.data.service.DiscoveryTooltipManager.ensureFirstLaunchRecorded(screenContext)
        }
        if (AppUpdateInstaller.isSupported) {
            AppUpdateInstaller.checkInBackgroundIfNeeded(screenContext)
        }
    }

    var showQuotaSheet by remember { mutableStateOf(false) }
    var showBackgroundTasksSheet by remember { mutableStateOf(false) }
    var showNewConvSheet by remember { mutableStateOf(false) }
    var showSettingsSheet by remember { mutableStateOf(false) }
    var openSettingsHostUpdates by remember { mutableStateOf(false) }
    var openSettingsHostUpdatesProfileId by remember { mutableStateOf<String?>(null) }
    val openSettings: (Boolean, String?) -> Unit = { hostUpdates, profileId ->
        if (onOpenSettingsExternal != null) {
            onOpenSettingsExternal(hostUpdates, profileId)
        } else {
            openSettingsHostUpdates = hostUpdates
            openSettingsHostUpdatesProfileId = profileId
            showSettingsSheet = true
        }
    }
    val gwVersionMismatch by com.antigravity.mobile.data.service.GatewayVersionGuard.activeMismatch.collectAsState()
    val showGwVersionMismatchAlert by com.antigravity.mobile.data.service.GatewayVersionGuard.shouldPresentAlert.collectAsState()
    var showWorkspaceDrawer by remember { mutableStateOf(false) }
    var highlightedFolderId by remember { mutableStateOf<String?>(null) }
    var pendingScrollToFolderId by remember { mutableStateOf<String?>(null) }
    var longPressedFolderSection by remember { mutableStateOf<WorkspaceSection?>(null) }
    var firstCardWorkspaceIconBoundsInRoot by remember { mutableStateOf(Rect.Zero) }
    var showWorkspaceFilterTip by remember { mutableStateOf(false) }
    val p3Scope = rememberCoroutineScope()

    var easterEggTapCount by remember { mutableIntStateOf(0) }
    var lastEasterEggTapTime by remember { mutableLongStateOf(0L) }
    var showEasterEgg by remember { mutableStateOf(false) }
    val haptic = rememberHaptic()

    val handleEasterEggTap: () -> Unit = {
        if (!showEasterEgg) {
            val now = System.currentTimeMillis()
            if (now - lastEasterEggTapTime > 2000L) {
                easterEggTapCount = 1
            } else {
                easterEggTapCount++
            }
            lastEasterEggTapTime = now
            haptic.light()

            if (easterEggTapCount >= 10) {
                easterEggTapCount = 0
                haptic.success()
                showEasterEgg = true
            }
        }
    }

    var renamingItem by remember { mutableStateOf<ConversationItem?>(null) }
    var renameText by remember { mutableStateOf("") }
    var deletingItem by remember { mutableStateOf<ConversationItem?>(null) }
    var pinningItem by remember { mutableStateOf<ConversationItem?>(null) }
    var archivingItem by remember { mutableStateOf<ConversationItem?>(null) }
    var movingProjectConversation by remember { mutableStateOf<ConversationItem?>(null) }
    var archivingProjectTarget by remember { mutableStateOf<Pair<String, String>?>(null) }
    var longPressedItem by remember { mutableStateOf<ConversationItem?>(null) }
    var showArchivedModal by remember { mutableStateOf(false) }
    var swipedConversationId by remember { mutableStateOf<String?>(null) }
    var editingAliasProject by remember { mutableStateOf<ProjectItem?>(null) }
    var aliasInputText by remember { mutableStateOf("") }

    val gwStore = remember { GatewayProfileStore.sharedOrNull() }
    val emptyProfilesFlow = remember { kotlinx.coroutines.flow.MutableStateFlow<List<GatewayProfile>>(emptyList()) }
    val emptyActiveIdFlow = remember { kotlinx.coroutines.flow.MutableStateFlow<String?>(null) }
    val emptySummariesFlow = remember { kotlinx.coroutines.flow.MutableStateFlow<Map<String, com.antigravity.mobile.data.model.GatewaySummarySnapshot>>(emptyMap()) }
    val gatewayProfiles by (gwStore?.profilesFlow ?: emptyProfilesFlow).collectAsStateWithLifecycle()
    val activeGatewayId by (gwStore?.activeProfileIdFlow ?: emptyActiveIdFlow).collectAsStateWithLifecycle()
    val gatewaySummaries by (gwStore?.summariesFlow ?: emptySummariesFlow).collectAsStateWithLifecycle()
    val draftSyncRevision by viewModel.draftSyncRevision.collectAsStateWithLifecycle()
    val switchBannerText by GatewaySwitcher.switchBannerText.collectAsStateWithLifecycle()
    var copyToastMessage by remember { mutableStateOf<String?>(null) }
    var copyToastToken by remember { mutableIntStateOf(0) }
    LaunchedEffect(copyToastToken) {
        if (copyToastToken > 0) {
            kotlinx.coroutines.delay(1600L)
            copyToastMessage = null
        }
    }
    val gatewayPickerState = remember { GatewaySlidePickerState() }
    val composeHaptic = LocalHapticFeedback.current
    var inlineTitleBounds by remember { mutableStateOf(Rect.Zero) }
    var largeTitleBounds by remember { mutableStateOf(Rect.Zero) }
    var inlineTitleDragOffsetPx by remember { mutableFloatStateOf(0f) }
    var largeTitleDragOffsetPx by remember { mutableFloatStateOf(0f) }
    val animatedInlineDragX by animateFloatAsState(
        targetValue = inlineTitleDragOffsetPx,
        animationSpec = spring(dampingRatio = 0.72f, stiffness = Spring.StiffnessMedium),
        label = "inlineTitleDragX"
    )
    val animatedLargeDragX by animateFloatAsState(
        targetValue = largeTitleDragOffsetPx,
        animationSpec = spring(dampingRatio = 0.72f, stiffness = Spring.StiffnessMedium),
        label = "largeTitleDragX"
    )
    var renamingGateway by remember { mutableStateOf<GatewayProfile?>(null) }
    var renameGatewayText by remember { mutableStateOf("") }
    var removingGateway by remember { mutableStateOf<GatewayProfile?>(null) }

    val activeGateway = remember(gatewayProfiles, activeGatewayId) {
        gatewayProfiles.firstOrNull { it.id == activeGatewayId } ?: gatewayProfiles.firstOrNull()
    }
    val hasMultipleGateways = gatewayProfiles.size > 1
    val resolvedHomeLargeTitle = remember(
        showActiveHostAsHomeTitle,
        isDemoMode,
        hasMultipleGateways,
        activeGateway?.resolvedDisplayName
    ) {
        if (showActiveHostAsHomeTitle && !isDemoMode && hasMultipleGateways) {
            activeGateway?.resolvedDisplayName?.trim()?.takeIf { it.isNotEmpty() } ?: "Multigravity"
        } else {
            "Multigravity"
        }
    }
    val hasInactivePendingAction = remember(gatewayProfiles, activeGatewayId, gatewaySummaries) {
        val aid = activeGateway?.id
        gatewayProfiles.size > 1 && gatewaySummaries.any { (pid, snap) ->
            pid != aid && snap.actionCount > 0
        }
    }

    val handleSelectGatewayProfile: (GatewayProfile) -> Unit = { profile ->
        val convs = (uiState as? ConversationListUiState.Success)?.conversations
        GatewaySwitcher.switchTo(
            profileId = profile.id,
            currentConversations = convs,
            showToast = true
        )
    }

    val handleHorizontalCycleGateway: (Int) -> Unit = { step ->
        swipedConversationId = null
        val convs = (uiState as? ConversationListUiState.Success)?.conversations
        GatewaySwitcher.cycle(
            step = step,
            currentConversations = convs,
            showToast = true
        )
    }

    val handleHeroLongPressOpened: () -> Unit = {
        swipedConversationId = null
        val convs = (uiState as? ConversationListUiState.Success)?.conversations
        if (convs != null) {
            gwStore?.updateActiveSummary(convs)
        }
        gwStore?.refreshInactiveSummaries(force = false, minIntervalMs = 8_000L)
    }

    val density = LocalDensity.current
    val handleCollapsedTitleTap: () -> Unit = {
        if (hasMultipleGateways && viewModel.prefs.isPaired()) {
            if (gatewayPickerState.isPresented) {
                gatewayPickerState.dismiss()
            } else {
                haptic.light()
                handleHeroLongPressOpened()
                val anchor = if (inlineTitleBounds != Rect.Zero) {
                    inlineTitleBounds
                } else {
                    val cx = gatewayPickerState.containerSize.width / 2f
                    val topPx = with(density) { 52.dp.toPx() }
                    Rect(cx - 80f, topPx - 32f, cx + 80f, topPx)
                }
                gatewayPickerState.openInteractive(anchor, centered = true)
            }
        } else {
            handleEasterEggTap()
        }
    }

    var lastSeenDismissTrigger by remember { mutableIntStateOf(dismissModalsTrigger) }
    val dismissHomeDiscoveryTooltips: () -> Unit = {
        showWorkspaceFilterTip = false
    }
    val selectConversationSortOrder: (String) -> Unit = { targetOrder ->
        dismissHomeDiscoveryTooltips()
        if (viewModel.prefs.conversationSortOrder != targetOrder) {
            haptic.light()
            viewModel.prefs.conversationSortOrder = targetOrder
        }
    }
    val hasBlockingHomeOverlay = showSettingsSheet ||
        showWorkspaceDrawer ||
        showNewConvSheet ||
        showQuotaSheet ||
        showBackgroundTasksSheet ||
        showEasterEgg ||
        gatewayPickerState.isPresented ||
        renamingItem != null ||
        deletingItem != null ||
        pinningItem != null ||
        archivingItem != null ||
        longPressedItem != null ||
        longPressedFolderSection != null
    val successConversationCount = (uiState as? ConversationListUiState.Success)?.conversations?.size ?: 0
    DisposableEffect(hasBlockingHomeOverlay) {
        com.antigravity.mobile.data.service.GatewayVersionGuard.canPresentAlertProvider = { !hasBlockingHomeOverlay }
        onDispose {}
    }
    LaunchedEffect(
        successConversationCount > 0,
        searchQuery.isEmpty(),
        selectedWorkspaceFilter == null,
        hasBlockingHomeOverlay,
        firstCardWorkspaceIconBoundsInRoot.width > 0f
    ) {
        if (hasBlockingHomeOverlay || searchQuery.isNotEmpty() || selectedWorkspaceFilter != null) {
            dismissHomeDiscoveryTooltips()
            return@LaunchedEffect
        }
        if (successConversationCount <= 0 || !viewModel.prefs.isPaired()) return@LaunchedEffect
        // 晚于首卡滑动提示动画（700ms）触发，确保单次会话严格错峰不重叠
        kotlinx.coroutines.delay(950L)
        if (hasBlockingHomeOverlay || searchQuery.isNotEmpty() || selectedWorkspaceFilter != null) {
            return@LaunchedEffect
        }
        val canShowWs = firstCardWorkspaceIconBoundsInRoot.width > 0f &&
            firstCardWorkspaceIconBoundsInRoot.top > 120f &&
            kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
                com.antigravity.mobile.data.service.DiscoveryTooltipManager.canShowWorkspaceFilterTip(screenContext)
            }
        if (canShowWs) {
            kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
                com.antigravity.mobile.data.service.DiscoveryTooltipManager.markWorkspaceFilterTipSeen(
                    context = screenContext,
                    markSessionShown = true
                )
            }
            showWorkspaceFilterTip = true
            kotlinx.coroutines.delay(5500L)
            showWorkspaceFilterTip = false
        }
    }
    LaunchedEffect(dismissModalsTrigger) {
        if (dismissModalsTrigger != lastSeenDismissTrigger) {
            lastSeenDismissTrigger = dismissModalsTrigger
            dismissHomeDiscoveryTooltips()
            gatewayPickerState.dismiss()
            renamingGateway = null
            removingGateway = null
            showQuotaSheet = false
            showBackgroundTasksSheet = false
            showNewConvSheet = false
            showSettingsSheet = false
            showWorkspaceDrawer = false
            showEasterEgg = false
            renamingItem = null
            deletingItem = null
            pinningItem = null
            archivingItem = null
            longPressedItem = null
            longPressedFolderSection = null
            editingAliasProject = null
        }
    }
    LaunchedEffect(openQuotaRequested) {
        if (openQuotaRequested) {
            onConsumeOpenQuota()
            showBackgroundTasksSheet = false
            showNewConvSheet = false
            showSettingsSheet = false
            showWorkspaceDrawer = false
            showEasterEgg = false
            renamingItem = null
            deletingItem = null
            pinningItem = null
            archivingItem = null
            longPressedItem = null
            longPressedFolderSection = null
            editingAliasProject = null
            showQuotaSheet = true
            viewModel.loadQuotas()
        }
    }
    LaunchedEffect(openNewWorkspaceRequested) {
        if (openNewWorkspaceRequested) {
            onConsumeOpenNewWorkspace()
            dismissHomeDiscoveryTooltips()
            gatewayPickerState.dismiss()
            renamingGateway = null
            removingGateway = null
            showQuotaSheet = false
            showBackgroundTasksSheet = false
            showSettingsSheet = false
            showWorkspaceDrawer = false
            showEasterEgg = false
            renamingItem = null
            deletingItem = null
            pinningItem = null
            archivingItem = null
            longPressedItem = null
            longPressedFolderSection = null
            editingAliasProject = null
            showNewConvSheet = true
            viewModel.loadProjects()
        }
    }

    val colors = AntigravityTheme.colors
    val isRefreshing by viewModel.isRefreshing.collectAsStateWithLifecycle()
    val pullRefreshState = rememberPullToRefreshState()
    var refreshTriggerToken by remember { mutableIntStateOf(0) }
    val internalListState = rememberLazyListState()
    val listState = externalListState ?: internalListState
    val coroutineScope = rememberCoroutineScope()
    var previousSearchQuery by rememberSaveable { mutableStateOf(searchQuery) }
    var previousFilterKey by rememberSaveable { mutableStateOf(selectedWorkspaceFilter?.let { when { it.isPureChat -> "__chat__"; it.isStarred -> "__starred__"; it.isArchived -> "__archived__"; else -> "ws:${it.displayName}" } }) }

    // 仅在搜索词真正发生变化时回到顶部，避免从详情页返回重建组合后把已恢复的列表滚动位置重置回 0
    LaunchedEffect(searchQuery) {
        swipedConversationId = null
        if (searchQuery != previousSearchQuery) {
            previousSearchQuery = searchQuery
            if (listState.firstVisibleItemIndex > 0 || listState.firstVisibleItemScrollOffset > 0) {
                listState.scrollToItem(0)
            }
        }
    }

    LaunchedEffect(selectedWorkspaceFilter) {
        swipedConversationId = null
        val currentKey = selectedWorkspaceFilter?.let { when { it.isPureChat -> "__chat__"; it.isStarred -> "__starred__"; it.isArchived -> "__archived__"; else -> "ws:${it.displayName}" } }
        if (currentKey != previousFilterKey) {
            previousFilterKey = currentKey
            if (listState.firstVisibleItemIndex > 0 || listState.firstVisibleItemScrollOffset > 0) {
                listState.scrollToItem(0)
            }
        }
    }

    LaunchedEffect(uiState) {
        swipedConversationId = null
    }

    LaunchedEffect(highlightedFolderId) {
        val target = highlightedFolderId
        if (target != null) {
            kotlinx.coroutines.delay(1250L)
            if (highlightedFolderId == target) {
                highlightedFolderId = null
            }
        }
    }

    val startNewConversationInSection: (WorkspaceSection) -> Unit = { section ->
        dismissHomeDiscoveryTooltips()
        swipedConversationId = null
        showWorkspaceDrawer = false
        haptic.light()
        val project = viewModel.resolveProjectForSection(section)
        val draftSession = viewModel.createLocalDraftSession(project)
        val title = if (project.isPureChat) "新对话".loc else project.displayName
        onSelectConversation(
            draftSession.id,
            title,
            true,
            false,
            com.antigravity.mobile.data.model.ConversationStatus.IDLE,
            null
        )
    }

    val jumpToWorkspaceFolder: (WorkspaceSection) -> Unit = { section ->
        dismissHomeDiscoveryTooltips()
        swipedConversationId = null
        haptic.medium()
        if (selectedWorkspaceFilter != null) {
            viewModel.clearWorkspaceFilter()
        }
        if (!viewModel.prefs.groupConversationsByWorkspace) {
            viewModel.prefs.groupConversationsByWorkspace = true
        }
        viewModel.expandFolderIfCollapsed(section.folderId)
        showWorkspaceDrawer = false
        pendingScrollToFolderId = section.folderId
        highlightedFolderId = section.folderId
    }

    var previousActiveGatewayId by rememberSaveable { mutableStateOf(activeGatewayId) }
    LaunchedEffect(activeGatewayId) {
        if (activeGatewayId != previousActiveGatewayId) {
            val hadPrevious = previousActiveGatewayId != null
            previousActiveGatewayId = activeGatewayId
            if (hadPrevious && (listState.firstVisibleItemIndex > 0 || listState.firstVisibleItemScrollOffset > 0)) {
                listState.scrollToItem(0)
            }
        }
    }

    val lifecycleOwner = androidx.lifecycle.compose.LocalLifecycleOwner.current
    DisposableEffect(lifecycleOwner) {
        val observer = androidx.lifecycle.LifecycleEventObserver { _, event ->
            when (event) {
                androidx.lifecycle.Lifecycle.Event.ON_START, androidx.lifecycle.Lifecycle.Event.ON_RESUME -> {
                    viewModel.startAutoRefresh()
                    // Don't trust an old green dot after the app was suspended.
                    viewModel.reconnectEventsIfStale()
                    gwStore?.refreshInactiveSummaries(force = false, minIntervalMs = 45_000L)
                    com.antigravity.mobile.data.service.GatewayVersionGuard.checkIfNeeded(
                        context = screenContext,
                        prefs = viewModel.prefs,
                        force = false,
                        allowAlert = true
                    )
                }
                androidx.lifecycle.Lifecycle.Event.ON_STOP, androidx.lifecycle.Lifecycle.Event.ON_PAUSE -> {
                    viewModel.stopAutoRefresh()
                }
                else -> {}
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose {
            lifecycleOwner.lifecycle.removeObserver(observer)
            viewModel.stopAutoRefresh()
        }
    }

    LaunchedEffect(Unit) {
        if (viewModel.projects.value.isEmpty()) {
            viewModel.loadProjects()
        }
    }

    LaunchedEffect(activeGatewayId) {
        if (!activeGatewayId.isNullOrBlank()) {
            com.antigravity.mobile.data.service.GatewayVersionGuard.checkIfNeeded(
                context = screenContext,
                prefs = viewModel.prefs,
                force = true,
                allowAlert = true
            )
        }
    }



    val statusBarTop = WindowInsets.statusBars.asPaddingValues().calculateTopPadding()
    val topBarHeight = statusBarTop + 52.dp
    val scrollThresholdPx = with(density) { 48.dp.toPx() }

    // Isolated scroll progress lambdas: read ONLY inside graphicsLayer / narrow derivedStateOf scopes,
    // preventing ConversationListScreen root recompositions during scroll.
    val scrollProgressProvider: () -> Float = remember(listState, scrollThresholdPx) {
        {
            if (listState.firstVisibleItemIndex > 0) {
                1f
            } else {
                (listState.firstVisibleItemScrollOffset / scrollThresholdPx).coerceIn(0f, 1f)
            }
        }
    }
    val inlineTitleAlphaProvider: () -> Float = remember(scrollProgressProvider) {
        {
            val p = scrollProgressProvider()
            if (p < 0.25f) 0f else ((p - 0.25f) / 0.75f).coerceIn(0f, 1f)
        }
    }
    val largeTitleAlphaProvider: () -> Float = remember(scrollProgressProvider) {
        {
            (1f - scrollProgressProvider() * 1.5f).coerceIn(0f, 1f)
        }
    }
    val topBarDividerAlphaProvider: () -> Float = remember(scrollProgressProvider) {
        {
            (scrollProgressProvider() * 1.2f).coerceIn(0f, 1f)
        }
    }

    Box(
        modifier = modifier
            .fillMaxSize()
            .background(colors.background)
            .onSizeChanged { gatewayPickerState.containerSize = it }
    ) {
        // Content Area with PullToRefresh and Bottom Floating Search Bar
        PullToRefreshBox(
            isRefreshing = isRefreshing,
            onRefresh = {
                refreshTriggerToken++
                viewModel.refresh()
            },
            modifier = Modifier
                .fillMaxSize()
                .clipToBounds(),
            state = pullRefreshState,
            indicator = {
                MgyPullToRefreshIndicator(
                    state = pullRefreshState,
                    isRefreshing = isRefreshing,
                    refreshTriggerToken = refreshTriggerToken,
                    modifier = Modifier
                        .align(Alignment.TopCenter)
                        .padding(top = topBarHeight),
                    containerColor = colors.surface,
                    color = colors.accentIndigo
                )
            }
        ) {
            when (val state = uiState) {
                is ConversationListUiState.Loading -> {
                    Box(
                        modifier = Modifier
                            .fillMaxSize()
                            .padding(top = topBarHeight),
                        contentAlignment = Alignment.Center
                    ) {
                        CircularProgressIndicator(color = colors.accentIndigo)
                    }
                }
                is ConversationListUiState.Error -> {
                    if (!viewModel.prefs.isPaired()) {
                        LaunchedEffect(Unit) {
                            onNavigateToPair()
                        }
                    } else {
                        Column(
                            modifier = Modifier
                                .fillMaxSize()
                                .padding(top = topBarHeight),
                            verticalArrangement = Arrangement.Center,
                            horizontalAlignment = Alignment.CenterHorizontally
                        ) {
                            if (compat.isIncompatible) {
                                Box(modifier = Modifier.padding(horizontal = 20.dp, vertical = 12.dp)) {
                                    CompatBanner(text = compat.bannerText)
                                }
                            }
                            ErrorDiagnosticStateView(
                                rawError = state.message,
                                headerOverride = if (hasMultipleGateways && activeGateway != null) {
                                    "无法连接「%s」".loc(activeGateway.resolvedDisplayName)
                                } else {
                                    null
                                },
                                actionContext = "fetchConversations",
                                onRetry = { viewModel.loadConversations() },
                                onSmartProbe = { viewModel.smartProbeAndReload() },
                                onOpenSettings = { openSettings(false, null) },
                                onSwitchGateway = if (hasMultipleGateways) {
                                    {
                                        haptic.light()
                                        handleHeroLongPressOpened()
                                        val cx = gatewayPickerState.containerSize.width / 2f
                                        val topPx = with(density) { (topBarHeight + 48.dp).toPx() }
                                        val anchor = Rect(cx - 120f, topPx - 36f, cx + 120f, topPx)
                                        gatewayPickerState.openInteractive(anchor, centered = true)
                                    }
                                } else null,
                                onRunLinkProbe = { viewModel.runLinkProbe() },
                                onProbeUpstreamLaunch = { viewModel.probeUpstreamLaunchCapability() },
                                onLaunchUpstream = { targetHint, onStatus ->
                                    viewModel.launchUpstreamAndWait(targetHint, onStatus)
                                },
                                modifier = Modifier.weight(1f)
                            )
                        }
                    }
                }
                is ConversationListUiState.Success -> {
                    if (!viewModel.prefs.isPaired()) {
                        LaunchedEffect(Unit) {
                            onNavigateToPair()
                        }
                    } else {
                        ConversationListContent(
                            conversations = state.conversations,
                            expandedBranchParentIds = expandedBranchParentIds,
                            searchCollapsedBranchParentIds = searchCollapsedBranchParentIds,
                            manuallyCollapsedActionBranchParentIds = manuallyCollapsedActionBranchParentIds,
                            onToggleBranchGroup = { parentId, hasAction ->
                                swipedConversationId = null
                                haptic.light()
                                viewModel.toggleBranchGroup(parentId, hasAction)
                            },
                            listState = listState,
                            hasQuotaBar = hasQuotaBar,
                            quotaDataFlow = viewModel.quotaData,
                            selectedQuotaBucketFlow = viewModel.prefs.selectedQuotaBucketFlow,
                            showWeeklyPaceCursorFlow = viewModel.prefs.weeklyPaceCursorFlow,
                            linkSnapshot = linkSnapshot,
                            globalBackgroundTasks = globalBackgroundTasks,
                            compat = compat,
                            searchQuery = searchQuery,
                            selectedWorkspaceFilter = selectedWorkspaceFilter,
                            workspaceFilterOptions = workspaceFilterOptions,
                            totalVisibleCount = totalVisibleCount,
                            archivedCount = archivedCount,
                            workspaceTotalCount = workspaceTotalCount,
                            hiddenPendingApprovalCount = hiddenPendingApprovalCount,
                            onWorkspaceTagTap = { item ->
                                dismissHomeDiscoveryTooltips()
                                com.antigravity.mobile.data.service.DiscoveryTooltipManager.markWorkspaceFilterTipSeen(screenContext)
                                swipedConversationId = null
                                haptic.light()
                                viewModel.toggleWorkspaceFilter(item)
                            },
                            onSelectWorkspaceFilter = { filter ->
                                dismissHomeDiscoveryTooltips()
                                com.antigravity.mobile.data.service.DiscoveryTooltipManager.markWorkspaceFilterTipSeen(screenContext)
                                swipedConversationId = null
                                haptic.light()
                                if (filter == WorkspaceFilter.Archived) {
                                    showArchivedModal = true
                                } else {
                                    viewModel.selectWorkspaceFilter(filter)
                                }
                            },
                            onClearWorkspaceFilter = {
                                dismissHomeDiscoveryTooltips()
                                swipedConversationId = null
                                haptic.light()
                                viewModel.clearWorkspaceFilter()
                            },
                            conversationSortOrder = conversationSortOrder,
                            onSelectSortOrder = selectConversationSortOrder,
                            groupConversationsByWorkspace = groupConversationsByWorkspace,
                            onToggleGrouping = {
                                dismissHomeDiscoveryTooltips()
                                swipedConversationId = null
                                haptic.light()
                                val nextGrouped = !groupConversationsByWorkspace
                                if (nextGrouped && selectedWorkspaceFilter != null && selectedWorkspaceFilter != WorkspaceFilter.Archived) {
                                    viewModel.clearWorkspaceFilter()
                                }
                                viewModel.prefs.groupConversationsByWorkspace = nextGrouped
                            },
                            showHomeStatusFilterBar = showHomeStatusFilterBar,
                            onToggleStatusFilterBar = {
                                dismissHomeDiscoveryTooltips()
                                swipedConversationId = null
                                haptic.light()
                                viewModel.prefs.showHomeStatusFilterBar = !showHomeStatusFilterBar
                            },
                            showConversationBranchBadge = showConversationBranchBadge,
                            onToggleBranchBadge = {
                                dismissHomeDiscoveryTooltips()
                                swipedConversationId = null
                                haptic.light()
                                viewModel.prefs.showConversationBranchBadge = !showConversationBranchBadge
                            },
                            selectedStatusFilter = selectedStatusFilter,
                            statusFilterCounts = statusFilterCounts,
                            onSelectStatusFilter = { filter ->
                                dismissHomeDiscoveryTooltips()
                                swipedConversationId = null
                                haptic.light()
                                viewModel.selectStatusFilter(filter)
                            },
                            onClearStatusFilter = {
                                swipedConversationId = null
                                haptic.light()
                                viewModel.clearStatusFilter()
                            },
                            isGroupedByWorkspace = isGroupedByWorkspace,
                            lastReturnedConversationId = lastReturnedConversationId,
                            selectedConversationId = selectedConversationId,
                            workspaceSections = workspaceSections,
                            allWorkspaceSections = allWorkspaceSections,
                            highlightedFolderId = highlightedFolderId,
                            pendingScrollToFolderId = pendingScrollToFolderId,
                            onConsumePendingScrollToFolder = { pendingScrollToFolderId = null },
                            onOpenWorkspaceDrawer = {
                                dismissHomeDiscoveryTooltips()
                                swipedConversationId = null
                                haptic.light()
                                showWorkspaceDrawer = true
                            },
                            onToggleAllFoldersCollapse = { sections ->
                                swipedConversationId = null
                                haptic.light()
                                viewModel.toggleAllFoldersCollapse(sections)
                            },
                            onToggleFolderCollapse = { folderId ->
                                swipedConversationId = null
                                haptic.light()
                                viewModel.toggleFolderCollapse(folderId)
                            },
                            onLongPressFolder = { section ->
                                swipedConversationId = null
                                haptic.longPress()
                                longPressedFolderSection = section
                            },
                            onNewConversationInFolder = startNewConversationInSection,
                            onToggleFolderOverflow = { folderId ->
                                swipedConversationId = null
                                haptic.light()
                                viewModel.toggleFolderOverflow(folderId)
                            },
                            syncWarningMessage = syncWarningMessage,
                            syncWarningLaunchState = syncWarningLaunchState,
                            onRetrySyncWarning = { viewModel.loadConversations(force = true) },
                            onLaunchUpstreamFromSyncWarning = { viewModel.launchUpstreamFromSyncWarning() },
                            onDismissSyncWarning = { viewModel.dismissSyncWarning() },
                            onFirstCardWorkspaceIconBoundsChanged = { rect ->
                                if (rect.width > 0f && (kotlin.math.abs(firstCardWorkspaceIconBoundsInRoot.top - rect.top) > 1f || kotlin.math.abs(firstCardWorkspaceIconBoundsInRoot.left - rect.left) > 1f)) {
                                    firstCardWorkspaceIconBoundsInRoot = rect
                                }
                            },
                            contentResults = run {
                                val visibleIds = state.conversations.mapTo(HashSet(state.conversations.size)) { it.id }
                                val seenHitIds = HashSet<String>(contentResults.size)
                                contentResults.filter { hit ->
                                    val cid = hit.cascadeId.trim()
                                    if (cid.isEmpty() || !seenHitIds.add(cid) || cid in visibleIds) {
                                        return@filter false
                                    }
                                    selectedWorkspaceFilter?.let { filter ->
                                        val known = viewModel.getConversation(cid)
                                            ?: hit.parentConversationId?.trim()?.takeIf { it.isNotEmpty() }?.let { viewModel.getConversation(it) }
                                        known != null && filter.matches(known)
                                    } ?: true
                                }
                            },
                            isSearchingContent = isSearchingContent,
                            onSelectContentHit = { hit ->
                                val known = viewModel.getConversation(hit.cascadeId)
                                val resolvedTitle = known?.displayTitle ?: hit.title.ifBlank { "未命名会话".loc }
                                val parentId = (hit.parentConversationId ?: known?.branchParentId)?.trim().orEmpty()
                                val isSide = hit.isSideQuestion || known?.isSideQuestion == true
                                if (isSide && parentId.isNotEmpty() && parentId != hit.cascadeId && onSelectSideQuestionFromSearch != null) {
                                    onSelectSideQuestionFromSearch(
                                        parentId,
                                        hit.cascadeId,
                                        resolvedTitle,
                                        known?.lastModifiedTime ?: hit.lastModifiedTime
                                    )
                                } else {
                                    onSelectConversation(
                                        hit.cascadeId,
                                        resolvedTitle,
                                        false,
                                        known?.isUnread ?: false,
                                        known?.status ?: com.antigravity.mobile.data.model.ConversationStatus.UNKNOWN,
                                        known?.lastModifiedTime ?: hit.lastModifiedTime
                                    )
                                }
                            },
                            largeTitleText = resolvedHomeLargeTitle,
                            largeTitleAlphaProvider = largeTitleAlphaProvider,
                            largeTitleDragOffsetX = animatedLargeDragX,
                            topPadding = topBarHeight,
                            onEasterEggTap = handleEasterEggTap,
                            gatewayPickerState = gatewayPickerState,
                            largeTitleBoundsProvider = { largeTitleBounds },
                            onLargeTitleBoundsChanged = { largeTitleBounds = it },
                            gatewayProfilesProvider = { gatewayProfiles },
                            onLargeTitleHorizontalDragOffsetChanged = { largeTitleDragOffsetPx = it },
                            onHorizontalCycleGateway = handleHorizontalCycleGateway,
                            onHeroLongPressOpened = handleHeroLongPressOpened,
                            onSelectGatewayProfile = handleSelectGatewayProfile,
                            onAddGateway = onAddGateway,
                            onQuotaTap = {
                                swipedConversationId = null
                                showQuotaSheet = true
                                viewModel.loadQuotas()
                            },
                            onBackgroundTasksTap = {
                                swipedConversationId = null
                                showBackgroundTasksSheet = true
                            },
                            onRefresh = { viewModel.loadConversations() },
                            hasDraftFor = { id ->
                                // Read draftSyncRevision so Compose recomposes [Draft] badges on remote sync updates.
                                if (draftSyncRevision >= 0L) viewModel.prefs.hasDraft(id) else viewModel.prefs.hasDraft(id)
                            },
                            onSelect = onSelectConversation,
                            onRename = { item ->
                                swipedConversationId = null
                                if (!item.isDraft) {
                                    longPressedItem = item
                                }
                            },
                            onDelete = { item ->
                                swipedConversationId = null
                                deletingItem = item
                            },
                            onPin = { item ->
                                swipedConversationId = null
                                if (!item.isSideQuestion) {
                                    pinningItem = item
                                }
                            },
                            onArchive = { item ->
                                swipedConversationId = null
                                if (!item.isDraft && !item.isSideQuestion) {
                                    archivingItem = item
                                }
                            },
                            swipedConversationId = swipedConversationId,
                            onSwipedConversationIdChange = { swipedConversationId = it }
                        )
                    }
                }
            }


            // Mutually-exclusive distance-faded Scroll-to-Top / Scroll-to-Bottom floating button (PromptJumpStepper language)
            if (uiState is ConversationListUiState.Success && searchQuery.isBlank() && !hasBlockingHomeOverlay) {
                ListEdgeJumpFloatingButton(listState = listState)
            }

            // iOS-Style Floating Bottom Search Bar (as specified in session_list.jpg)
            // In tablet split mode, only lift with the software keyboard when the sidebar search
            // field itself holds focus so typing in the right-pane chat keeps this bar anchored.
            var isSearchFieldFocused by remember { mutableStateOf(false) }
            val searchBarInsets = if (isInSplitLayout && !isSearchFieldFocused) {
                WindowInsets.navigationBars
            } else {
                WindowInsets.navigationBars.union(WindowInsets.ime)
            }
            Box(
                modifier = Modifier
                    .align(Alignment.BottomCenter)
                    .fillMaxWidth()
                    .windowInsetsPadding(searchBarInsets)
                    .padding(horizontal = if (isInSplitLayout) 14.dp else 24.dp, vertical = 14.dp)
                    .clip(RoundedCornerShape(26.dp))
                    .background(colors.surface)
                    .border(0.8.dp, colors.border, RoundedCornerShape(26.dp))
                    .padding(horizontal = 16.dp, vertical = 12.dp)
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
                        value = searchQuery,
                        onValueChange = {
                            swipedConversationId = null
                            viewModel.onSearchQueryChanged(it)
                        },
                        singleLine = true,
                        textStyle = TextStyle(
                            color = colors.textPrimary,
                            fontSize = 15.sp
                        ),
                        cursorBrush = SolidColor(colors.accentIndigo),
                        decorationBox = { innerTextField ->
                            if (searchQuery.isEmpty()) {
                                val placeholderText = selectedWorkspaceFilter?.let {
                                    "在「%s」中搜索...".loc(it.displayName)
                                } ?: "搜索会话或工作区...".loc
                                Text(
                                    text = placeholderText,
                                    color = colors.textSecondary,
                                    fontSize = 15.sp,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                            innerTextField()
                        },
                        modifier = Modifier
                            .weight(1f)
                            .onFocusChanged { state ->
                                isSearchFieldFocused = state.isFocused
                            }
                    )
                    if (searchQuery.isNotEmpty()) {
                        Icon(
                            imageVector = Icons.Default.Close,
                            contentDescription = "Clear",
                            tint = colors.textMuted,
                            modifier = Modifier
                                .size(18.dp)
                                .clip(CircleShape)
                                .combinedClickable(onClick = {
                                    swipedConversationId = null
                                    viewModel.onSearchQueryChanged("")
                                })
                        )
                    }
                }
            }
        }

        // 2. Sticky iOS-Style Top Bar (Header)
        Box(
            modifier = Modifier
                .align(Alignment.TopCenter)
                .fillMaxWidth()
                .background(colors.background)
                .statusBarsPadding()
                .heightIn(min = 52.dp)
        ) {
            // Settings Button (Left — tap opens Settings, long-press copies field diagnostic logs)
            Box(
                modifier = Modifier
                    .align(Alignment.CenterStart)
                    .padding(start = 12.dp)
                    .size(44.dp)
                    .combinedClickable(
                        interactionSource = remember { MutableInteractionSource() },
                        indication = null,
                        onClick = {
                            dismissHomeDiscoveryTooltips()
                            swipedConversationId = null
                            openSettings(false, null)
                        },
                        onLongClick = {
                            dismissHomeDiscoveryTooltips()
                            swipedConversationId = null
                            haptic.light()
                            android.widget.Toast.makeText(
                                screenContext,
                                "正在生成诊断报告...".loc,
                                android.widget.Toast.LENGTH_SHORT
                            ).show()
                            p3Scope.launch {
                                val res = viewModel.exportFieldDiagnosticMarkdown(screenContext)
                                haptic.success()
                                com.antigravity.mobile.data.service.DiagnosticLogStore.shareDiagnosticMarkdownFile(
                                    context = screenContext,
                                    file = res.file,
                                    chooserTitle = "导出诊断报告 (.md)".loc
                                )
                            }
                        }
                    ),
                contentAlignment = Alignment.Center
            ) {
                Box(
                    modifier = Modifier
                        .size(38.dp)
                        .clip(CircleShape)
                        .background(colors.surface)
                        .border(0.8.dp, colors.border, CircleShape),
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        imageVector = Icons.Default.Settings,
                        contentDescription = "设置".loc,
                        tint = colors.accentIndigo,
                        modifier = Modifier.size(20.dp)
                    )
                }
                AppUpdateBadgeDot(
                    modifier = Modifier.align(Alignment.TopEnd)
                )
            }

            if (showWorkspaceFilterTip && firstCardWorkspaceIconBoundsInRoot.width > 0f && firstCardWorkspaceIconBoundsInRoot.top > 120f) {
                com.antigravity.mobile.ui.components.DiscoveryTooltipBubble(
                    anchorBoundsInRoot = firstCardWorkspaceIconBoundsInRoot,
                    icon = Icons.Default.Folder,
                    text = "轻点图标按项目筛选".loc,
                    arrowEdge = com.antigravity.mobile.ui.components.TooltipArrowEdge.BOTTOM,
                    onDismiss = dismissHomeDiscoveryTooltips
                )
            }

            // Centered Title (Transitions in when scrolling up; isolated from root composition)
            val chevronRotation by animateFloatAsState(
                targetValue = if (gatewayPickerState.isPresented) 180f else 0f,
                animationSpec = spring(dampingRatio = 0.82f, stiffness = Spring.StiffnessMediumLow),
                label = "inlineHostChevronRotation"
            )
            val inlineTitleGestureEnabled by remember(inlineTitleAlphaProvider) {
                derivedStateOf { inlineTitleAlphaProvider() > 0.5f }
            }
            Box(
                modifier = Modifier
                    .align(Alignment.Center)
                    .padding(horizontal = 66.dp)
                    .onGloballyPositioned { inlineTitleBounds = it.boundsInRoot() }
                    .graphicsLayer {
                        val a = inlineTitleAlphaProvider()
                        alpha = a
                        translationX = animatedInlineDragX
                        translationY = (1f - a) * 8.dp.toPx()
                    }
                    .clip(RoundedCornerShape(10.dp))
                    .heroGatewayLongPressGesture(
                        enabled = inlineTitleGestureEnabled && viewModel.prefs.isPaired(),
                        pickerState = gatewayPickerState,
                        anchorRectProvider = { inlineTitleBounds },
                        profileCountProvider = { gatewayProfiles.size },
                        profilesProvider = { gatewayProfiles },
                        density = density,
                        haptic = composeHaptic,
                        centeredAnchor = true,
                        canHorizontalSwipe = { gatewayProfiles.size > 1 && viewModel.prefs.isPaired() },
                        onHorizontalDragOffsetChanged = { inlineTitleDragOffsetPx = it },
                        onHorizontalSwipe = handleHorizontalCycleGateway,
                        onShortTap = handleCollapsedTitleTap,
                        onLongPressOpened = handleHeroLongPressOpened,
                        onSelectProfile = handleSelectGatewayProfile,
                        onAddGateway = onAddGateway
                    )
                    .padding(horizontal = 8.dp, vertical = 5.dp),
                contentAlignment = Alignment.Center
            ) {
                if (hasMultipleGateways && activeGateway != null) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(3.dp)
                    ) {
                        Text(
                            text = activeGateway.resolvedDisplayName,
                            fontWeight = FontWeight.Bold,
                            fontSize = 17.sp,
                            color = colors.textPrimary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false)
                        )
                        Icon(
                            imageVector = Icons.Default.KeyboardArrowDown,
                            contentDescription = "切换主机".loc,
                            tint = colors.textSecondary,
                            modifier = Modifier
                                .size(17.dp)
                                .graphicsLayer { rotationZ = chevronRotation }
                        )
                        if (hasInactivePendingAction) {
                            Box(
                                modifier = Modifier
                                    .padding(start = 1.dp)
                                    .size(5.5.dp)
                                    .clip(CircleShape)
                                    .background(colors.accentOrange)
                            )
                        }
                    }
                } else {
                    Text(
                        text = "Multigravity",
                        fontWeight = FontWeight.Bold,
                        fontSize = 18.sp,
                        color = colors.textPrimary,
                        textAlign = TextAlign.Center,
                        maxLines = 1
                    )
                }
            }

            // New Conversation Button (Right): tap = workspace picker/active filter; long-press = direct Pure Chat + auto-keyboard
            Box(
                modifier = Modifier
                    .align(Alignment.CenterEnd)
                    .padding(end = 12.dp)
                    .size(44.dp)
                    .combinedClickable(
                        interactionSource = remember { MutableInteractionSource() },
                        indication = null,
                        onClick = {
                            swipedConversationId = null
                            val activeFilter = selectedWorkspaceFilter
                            val directProject = activeFilter?.let { viewModel.resolveProjectForFilter(it) }
                            if (directProject != null) {
                                haptic.light()
                                val draftSession = viewModel.createLocalDraftSession(directProject)
                                val title = if (directProject.isPureChat) "新对话".loc else directProject.displayName
                                onSelectConversation(draftSession.id, title, true, false, com.antigravity.mobile.data.model.ConversationStatus.IDLE, null)
                            } else {
                                viewModel.loadProjects()
                                showNewConvSheet = true
                            }
                        },
                        onLongClick = {
                            swipedConversationId = null
                            haptic.medium()
                            val draftSession = viewModel.createLocalDraftSession(ProjectItem.PURE_CHAT)
                            onSelectConversation(draftSession.id, "新对话".loc, true, false, com.antigravity.mobile.data.model.ConversationStatus.IDLE, null)
                        }
                    ),
                contentAlignment = Alignment.Center
            ) {
                Box(
                    modifier = Modifier
                        .size(38.dp)
                        .clip(CircleShape)
                        .background(colors.surface)
                        .border(0.8.dp, colors.border, CircleShape),
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        imageVector = Icons.Default.Add,
                        contentDescription = "新建会话".loc,
                        tint = colors.accentIndigo,
                        modifier = Modifier.size(20.dp)
                    )
                }
            }

            // Bottom hairline border when scrolled (pure draw-phase alpha via graphicsLayer)
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(0.6.dp)
                    .align(Alignment.BottomCenter)
                    .graphicsLayer { alpha = topBarDividerAlphaProvider() }
                    .background(colors.border)
            )
        }

        // 3. Hidden Hero Long-Press Multi-Gateway Switcher Overlay (mirrored to bottom model picker)
        GatewaySlidePickerOverlay(
            state = gatewayPickerState,
            profiles = gatewayProfiles,
            activeProfileId = activeGatewayId,
            summaries = gatewaySummaries,
            onSelectProfile = handleSelectGatewayProfile,
            onAddGateway = onAddGateway,
            onRenameProfile = { profile ->
                renamingGateway = profile
                renameGatewayText = profile.resolvedDisplayName
            },
            onRemoveProfile = { profile ->
                removingGateway = profile
            }
        )

        // 4. Subtle 1.5s switch toast banner at top
        AnimatedVisibility(
            visible = !switchBannerText.isNullOrBlank(),
            enter = slideInVertically { -it } + fadeIn(),
            exit = slideOutVertically { -it } + fadeOut(),
            modifier = Modifier
                .align(Alignment.TopCenter)
                .statusBarsPadding()
                .padding(top = 10.dp)
                .zIndex(600f)
        ) {
            Surface(
                shape = CircleShape,
                color = colors.surface.copy(alpha = 0.94f),
                shadowElevation = 8.dp,
                tonalElevation = 2.dp
            ) {
                Row(
                    modifier = Modifier
                        .border(0.8.dp, colors.border.copy(alpha = 0.85f), CircleShape)
                        .padding(horizontal = 14.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Icon(
                        imageVector = Icons.Default.Sync,
                        contentDescription = null,
                        tint = colors.accentIndigo,
                        modifier = Modifier.size(14.dp)
                    )
                    Text(
                        text = switchBannerText.orEmpty(),
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = colors.textPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
        }

        // 5. Subtle 1.6s copy confirmation toast banner at top
        AnimatedVisibility(
            visible = !copyToastMessage.isNullOrBlank() && switchBannerText.isNullOrBlank(),
            enter = slideInVertically { -it } + fadeIn(),
            exit = slideOutVertically { -it } + fadeOut(),
            modifier = Modifier
                .align(Alignment.TopCenter)
                .statusBarsPadding()
                .padding(top = 10.dp)
                .zIndex(601f)
        ) {
            Surface(
                shape = CircleShape,
                color = colors.surface.copy(alpha = 0.94f),
                shadowElevation = 8.dp,
                tonalElevation = 2.dp
            ) {
                Row(
                    modifier = Modifier
                        .border(0.8.dp, colors.border.copy(alpha = 0.85f), CircleShape)
                        .padding(horizontal = 14.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp)
                ) {
                    Icon(
                        imageVector = Icons.Default.CheckCircle,
                        contentDescription = null,
                        tint = colors.accentGreen,
                        modifier = Modifier.size(14.dp)
                    )
                    Text(
                        text = copyToastMessage.orEmpty(),
                        fontSize = 13.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = colors.textPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
        }

        // 6. Left-edge swipe gesture strip to open Workspace Quick Drawer (only when Workbench grouping is active & no blocking overlay is shown)
        val drawerSections = if (allWorkspaceSections.isNotEmpty()) allWorkspaceSections else workspaceSections
        if (groupConversationsByWorkspace &&
            !hasBlockingHomeOverlay &&
            searchQuery.isBlank() &&
            drawerSections.size > 1
        ) {
            val latestShowWorkspaceDrawer by rememberUpdatedState(showWorkspaceDrawer)
            val edgeTriggerPx = with(density) { 28.dp.toPx() }
            val maxExclusionHeightPx = with(density) { 200.dp.toPx() }
            val edgeIsRtl = androidx.compose.ui.platform.LocalLayoutDirection.current == androidx.compose.ui.unit.LayoutDirection.Rtl
            Box(
                modifier = Modifier
                    .align(Alignment.CenterStart)
                    .fillMaxHeight()
                    .padding(top = topBarHeight, bottom = 84.dp)
                    .width(20.dp)
                    .systemGestureExclusion { coords ->
                        // Bounded <=200dp vertical band centered on the thumb zone per Android 10+ gesture policy.
                        val w = coords.size.width.toFloat()
                        val h = coords.size.height.toFloat()
                        val bandH = minOf(h, maxExclusionHeightPx)
                        val centerY = h * 0.58f
                        val top = (centerY - bandH / 2f).coerceIn(0f, (h - bandH).coerceAtLeast(0f))
                        Rect(0f, top, w, top + bandH)
                    }
                    .zIndex(500f)
                    .pointerInput(edgeTriggerPx, edgeIsRtl) {
                        val horizontalSlopPx = computeSwipeHorizontalSlopPx(viewConfiguration.touchSlop, density.density)
                        val verticalSlopPx = viewConfiguration.touchSlop
                        val edgeDirSign = if (edgeIsRtl) -1f else 1f
                        awaitEachGesture {
                            val down = awaitFirstDown(requireUnconsumed = false)
                            val downPos = down.position
                            var locked = false
                            var triggered = false

                            fun maybeOpenDrawer(signedDx: Float) {
                                if (!triggered && signedDx >= edgeTriggerPx && !latestShowWorkspaceDrawer) {
                                    triggered = true
                                    dismissHomeDiscoveryTooltips()
                                    swipedConversationId = null
                                    haptic.light()
                                    showWorkspaceDrawer = true
                                }
                            }

                            while (true) {
                                val event = awaitPointerEvent(PointerEventPass.Main)
                                val change = event.changes.firstOrNull { it.id == down.id } ?: return@awaitEachGesture
                                if (!change.pressed || change.isConsumed) {
                                    return@awaitEachGesture
                                }
                                val signedDx = (change.position.x - downPos.x) * edgeDirSign
                                val totalDy = change.position.y - downPos.y
                                when (
                                    classifySwipeDirectionLock(
                                        totalDx = signedDx,
                                        totalDy = totalDy,
                                        horizontalSlopPx = horizontalSlopPx,
                                        verticalSlopPx = verticalSlopPx,
                                        canSwipeRight = true,
                                        canSwipeLeft = false,
                                        slopeRatio = ConversationSwipeGestureConfig.EDGE_DRAWER_SLOPE_RATIO
                                    )
                                ) {
                                    SwipeDirectionLock.LOCK_HORIZONTAL -> {
                                        locked = true
                                        change.consume()
                                        maybeOpenDrawer(signedDx)
                                        break
                                    }
                                    SwipeDirectionLock.YIELD_VERTICAL -> return@awaitEachGesture
                                    SwipeDirectionLock.UNDECIDED -> Unit
                                }
                            }

                            if (!locked || triggered) return@awaitEachGesture

                            while (true) {
                                val event = awaitPointerEvent(PointerEventPass.Main)
                                val change = event.changes.firstOrNull { it.id == down.id } ?: break
                                if (!change.pressed) {
                                    change.consume()
                                    break
                                }
                                val totalDx = change.position.x - downPos.x
                                change.consume()
                                maybeOpenDrawer(totalDx)
                                if (triggered) break
                            }
                        }
                    }
            )
        }

        // 7. Workspace Quick Drawer Overlay (G2)
        WorkspaceQuickDrawerOverlay(
            isOpen = showWorkspaceDrawer,
            sections = drawerSections,
            totalVisibleCount = totalVisibleCount,
            isGroupedByWorkspace = isGroupedByWorkspace,
            allCollapsed = viewModel.areAllFoldersCollapsed(drawerSections),
            onClose = { showWorkspaceDrawer = false },
            onSelectAllWorkspaces = {
                showWorkspaceDrawer = false
                haptic.light()
                if (selectedWorkspaceFilter != null) {
                    viewModel.clearWorkspaceFilter()
                }
                if (selectedStatusFilter != StatusQuickFilter.ALL) {
                    viewModel.clearStatusFilter()
                }
                coroutineScope.launch {
                    listState.animateScrollToItem(0)
                }
            },
            onToggleAllCollapse = {
                haptic.light()
                viewModel.toggleAllFoldersCollapse(drawerSections)
            },
            onJumpToFolder = jumpToWorkspaceFolder,
            onStartNewConversation = startNewConversationInSection,
            modifier = Modifier
                .fillMaxSize()
                .zIndex(850f)
        )

        // 8. In-Window Full-Screen Settings Overlay (shares MainActivity Window & OnBackPressedDispatcher cleanly)
        if (showSettingsSheet) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .zIndex(900f)
            ) {
                SettingsSheet(
                    prefs = viewModel.prefs,
                    connectionManager = viewModel.connectionManager,
                    linkSnapshot = linkSnapshot,
                    onReconnectEvents = { viewModel.reconnectEvents() },
                    onRunLinkProbe = { viewModel.runLinkProbe() },
                    onProbeUpstreamLaunch = { viewModel.probeUpstreamLaunchCapability() },
                    onLaunchUpstream = { targetHint, onStatus ->
                        viewModel.launchUpstreamAndWait(targetHint, onStatus)
                    },
                    onUpstreamLaunched = { viewModel.loadConversations(force = true) },
                    onThemeModeChange = { viewModel.prefs.themeMode = it },
                    openHostUpdatesDirectly = openSettingsHostUpdates,
                    initialHostUpdatesProfileId = openSettingsHostUpdatesProfileId,
                    onCreateAutomationWithPrompt = {
                        showSettingsSheet = false
                        openSettingsHostUpdates = false
                        openSettingsHostUpdatesProfileId = null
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
                    onHandoffGatewayUpgradeToAgent = { promptText ->
                        showSettingsSheet = false
                        openSettingsHostUpdates = false
                        openSettingsHostUpdatesProfileId = null
                        val draftSession = viewModel.createLocalDraftSession(
                            project = ProjectItem.PURE_CHAT,
                            draftText = promptText
                        )
                        onSelectConversation(draftSession.id, "新对话".loc, true, false, com.antigravity.mobile.data.model.ConversationStatus.IDLE, null)
                    },
                    onUnpair = {
                        showSettingsSheet = false
                        openSettingsHostUpdates = false
                        openSettingsHostUpdatesProfileId = null
                        onNavigateToPair()
                    },
                    onAddGateway = {
                        showSettingsSheet = false
                        openSettingsHostUpdates = false
                        openSettingsHostUpdatesProfileId = null
                        onAddGateway()
                    },
                    onDismiss = {
                        showSettingsSheet = false
                        openSettingsHostUpdates = false
                        openSettingsHostUpdatesProfileId = null
                        com.antigravity.mobile.data.service.GatewayVersionGuard.checkIfNeeded(
                            context = screenContext,
                            prefs = viewModel.prefs,
                            force = false,
                            allowAlert = false
                        )
                    },
                    onLoadModels = { viewModel.loadModelCatalog(force = true) },
                    onSaveFavoriteModels = { f1, f2 -> viewModel.saveFavoriteModels(f1, f2) },
                    onSaveOrchestratorExecutorModel = { id -> viewModel.saveOrchestratorExecutorModel(id) }
                )
            }
        }

        val activeMismatch = gwVersionMismatch
        if (showGwVersionMismatchAlert && activeMismatch != null) {
            val hostPrefix = if (activeMismatch.gatewayName.isNotBlank()) "${activeMismatch.gatewayName} · " else ""
            AlertDialog(
                onDismissRequest = {
                    com.antigravity.mobile.data.service.GatewayVersionGuard.snooze24Hours(screenContext)
                },
                containerColor = colors.surface,
                title = {
                    Text(
                        text = "电脑端网关版本落后".loc,
                        fontSize = 16.5.sp,
                        fontWeight = FontWeight.Bold,
                        color = colors.textPrimary
                    )
                },
                text = {
                    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        Text(
                            text = "%s当前网关 v%s 低于手机端 v%s。版本不匹配可能导致部分新功能缺失或接口异常，建议升级电脑端 mgy 网关。".loc(
                                hostPrefix,
                                activeMismatch.gatewayVersion,
                                activeMismatch.clientVersion
                            ),
                            fontSize = 13.5.sp,
                            lineHeight = 19.sp,
                            color = colors.textSecondary
                        )
                    }
                },
                confirmButton = {
                    Column(
                        modifier = Modifier.fillMaxWidth(),
                        verticalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        Button(
                            onClick = {
                                val targetProfileId = activeMismatch.profileId
                                    ?: gwStore?.profileMatchingGatewayId(activeMismatch.gatewayId)?.id
                                    ?: gwStore?.activeProfileId
                                com.antigravity.mobile.data.service.GatewayVersionGuard.dismissAlertForNavigation()
                                if (targetProfileId != null && targetProfileId != gwStore?.activeProfileId) {
                                    val convs = (uiState as? ConversationListUiState.Success)?.conversations
                                    com.antigravity.mobile.data.service.GatewaySwitcher.switchTo(
                                        profileId = targetProfileId,
                                        currentConversations = convs,
                                        showToast = true
                                    )
                                }
                                openSettings(true, targetProfileId)
                            },
                            modifier = Modifier.fillMaxWidth(),
                            shape = RoundedCornerShape(11.dp),
                            colors = ButtonDefaults.buttonColors(containerColor = colors.accentIndigo)
                        ) {
                            Text("前往升级".loc, fontWeight = FontWeight.SemiBold)
                        }
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            TextButton(
                                onClick = {
                                    com.antigravity.mobile.data.service.GatewayVersionGuard.muteCurrentMismatch(screenContext)
                                }
                            ) {
                                Text("此版本不再提醒".loc, fontSize = 12.5.sp, color = colors.textMuted)
                            }
                            TextButton(
                                onClick = {
                                    com.antigravity.mobile.data.service.GatewayVersionGuard.snooze24Hours(screenContext)
                                }
                            ) {
                                Text("稍后再说（24小时后提醒）".loc, fontSize = 12.5.sp, color = colors.textSecondary)
                            }
                        }
                    }
                }
            )
        }
    }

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
            initialTab = McpSkillsTab.TASKS,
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
                                text = if (allCollapsedNow) "展开全部工作区".loc else "折叠全部工作区".loc,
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
                    if (!item.isDraft && !item.isArchived && !item.status.needsAction && !item.status.isError && !item.isWorking) {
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
                                Text("转为不关联项目的独立会话".loc, fontSize = 11.5.sp, color = colors.textSecondary, maxLines = 1, overflow = TextOverflow.Ellipsis)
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
        AlertDialog(
            onDismissRequest = { deletingItem = null },
            title = { Text("确认删除此会话吗？".loc, color = colors.textPrimary, fontWeight = FontWeight.Bold) },
            text = { Text("此操作将永久删除会话记录且无法撤销。".loc, color = colors.textSecondary) },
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

/** 升级自检提示条：当前 Antigravity 版本缺少基础接口，需要升级网关。 */
@Composable
private fun CompatBanner(text: String, modifier: Modifier = Modifier) {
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

private enum class BranchAggregateStatus {
    ACTION, ERROR, WORKING, DRAFT, UNREAD, NONE
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun ConversationListContent(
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
    showHomeStatusFilterBar: Boolean = false,
    onToggleStatusFilterBar: () -> Unit = {},
    showConversationBranchBadge: Boolean = false,
    onToggleBranchBadge: () -> Unit = {},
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
    onEasterEggTap: () -> Unit,
    gatewayPickerState: GatewaySlidePickerState,
    largeTitleBoundsProvider: () -> Rect,
    onLargeTitleBoundsChanged: (Rect) -> Unit,
    gatewayProfilesProvider: () -> List<GatewayProfile>,
    onLargeTitleHorizontalDragOffsetChanged: (Float) -> Unit = {},
    onHorizontalCycleGateway: (Int) -> Unit = {},
    onHeroLongPressOpened: () -> Unit,
    onSelectGatewayProfile: (GatewayProfile) -> Unit,
    onAddGateway: () -> Unit,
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
                            onShortTap = onEasterEggTap,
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

        // Quota Status Bar (scoped collector inside header item so quota refreshes never recompose home list)
        if (hasQuotaBar) {
            item(key = "header_quota", contentType = "header_quota") {
                ConversationListQuotaHeaderSlot(
                    quotaDataFlow = quotaDataFlow,
                    selectedQuotaBucketFlow = selectedQuotaBucketFlow,
                    showWeeklyPaceCursorFlow = showWeeklyPaceCursorFlow,
                    linkSnapshot = linkSnapshot,
                    showHomeStatusFilterBar = showHomeStatusFilterBar,
                    groupConversationsByWorkspace = groupConversationsByWorkspace,
                    showConversationBranchBadge = showConversationBranchBadge,
                    onQuotaTap = onQuotaTap,
                    onToggleStatusFilterBar = onToggleStatusFilterBar,
                    onToggleGrouping = onToggleGrouping,
                    onToggleBranchBadge = onToggleBranchBadge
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
                            onToggleGrouping = onToggleGrouping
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
                                onWorkspaceTap = {
                                    if (swipedConversationId != null) {
                                        onSwipedConversationIdChange(null)
                                    } else {
                                        onWorkspaceTagTap(conversation)
                                    }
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
                        onWorkspaceTap = {
                            if (swipedConversationId != null) {
                                onSwipedConversationIdChange(null)
                            } else {
                                onWorkspaceTagTap(conversation)
                            }
                        },
                        onWorkspaceIconBoundsChanged = if (isFirst) onFirstCardWorkspaceIconBoundsChanged else null,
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
private fun ContentHitCard(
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
private fun WorkspaceFilterCapsule(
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
private fun BranchGroupDrawer(
    branches: List<ConversationItem>,
    isExpanded: Boolean,
    aggregateStatus: BranchAggregateStatus,
    hasDraftFor: (String) -> Boolean,
    lastReturnedConversationId: String? = null,
    selectedConversationId: String? = null,
    swipedConversationId: String?,
    onSwipedConversationIdChange: (String?) -> Unit,
    onToggle: () -> Unit,
    onSelectChild: (ConversationItem) -> Unit,
    onLongClickChild: (ConversationItem) -> Unit,
    onDeleteChild: (ConversationItem) -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val countLabel = if (branches.size == 1) "1 个旁路".loc else "%d 个旁路".loc(branches.size)
    val previewTitle = branches.firstOrNull()?.displayTitle?.trim().orEmpty()
    val chevronRotation by animateFloatAsState(
        targetValue = if (isExpanded) 180f else 0f,
        animationSpec = tween(durationMillis = 240, easing = FastOutSlowInEasing),
        label = "BranchDrawerChevron"
    )
    val stemAlpha by animateFloatAsState(
        targetValue = if (isExpanded) 1f else 0f,
        animationSpec = tween(durationMillis = 200, easing = FastOutSlowInEasing),
        label = "BranchDrawerStemAlpha"
    )
    val drawerShape = RoundedCornerShape(
        topStart = 0.dp,
        topEnd = 0.dp,
        bottomStart = 12.dp,
        bottomEnd = 12.dp
    )
    val trayBg = when {
        colors.useNord -> Color(0xFF333947)
        colors.isDark -> Color(0xFF151519)
        else -> Color(0xFFECEDF4)
    }
    val borderColor = colors.accentIndigo.copy(alpha = if (colors.isDark) 0.24f else 0.17f)
    // Opaque pre-blended connector tone eliminates any alpha double-compositing at T-junctions
    val connectorColor = when {
        colors.useNord -> Color(0xFF577281)
        colors.isDark -> Color(0xFF3A3A73)
        else -> Color(0xFFB8B8E6)
    }
    val topHairlineColor = if (colors.isDark) Color.White.copy(alpha = 0.08f) else Color.Black.copy(alpha = 0.07f)
    val topShadowColor = Color.Black.copy(alpha = if (colors.isDark) 0.28f else 0.055f)

    Box(
        modifier = modifier
            .fillMaxWidth()
            .padding(horizontal = 12.dp)
            .clip(drawerShape)
            .background(trayBg)
            .drawWithContent {
                drawContent()
                val strokePx = 0.75.dp.toPx()
                val inset = strokePx / 2f
                val r = 12.dp.toPx().coerceAtMost((size.width - strokePx) / 2f).coerceAtMost(size.height - inset)
                val borderPath = Path().apply {
                    moveTo(inset, 0f)
                    lineTo(inset, size.height - inset - r)
                    quadraticTo(inset, size.height - inset, inset + r, size.height - inset)
                    lineTo(size.width - inset - r, size.height - inset)
                    quadraticTo(size.width - inset, size.height - inset, size.width - inset, size.height - inset - r)
                    lineTo(size.width - inset, 0f)
                }
                drawPath(
                    path = borderPath,
                    color = borderColor,
                    style = Stroke(width = strokePx, cap = StrokeCap.Butt, join = StrokeJoin.Round)
                )
            }
    ) {
        Column(modifier = Modifier.fillMaxWidth()) {
            // Adaptive min-height header row (prevents vertical jitter while avoiding large-font clipping)
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(min = 35.dp)
                    .clickable(onClick = onToggle)
                    .drawBehind {
                        if (stemAlpha > 0.01f) {
                            val spineX = if (layoutDirection == androidx.compose.ui.unit.LayoutDirection.Rtl) {
                                size.width - 16.dp.toPx()
                            } else {
                                16.dp.toPx()
                            }
                            val stemH = 7.dp.toPx()
                            drawLine(
                                color = connectorColor.copy(alpha = stemAlpha),
                                start = androidx.compose.ui.geometry.Offset(spineX, size.height - stemH),
                                end = androidx.compose.ui.geometry.Offset(spineX, size.height + 1f),
                                strokeWidth = 1.5.dp.toPx(),
                                cap = StrokeCap.Round
                            )
                        }
                    },
                contentAlignment = Alignment.CenterStart
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 10.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(5.dp)
                ) {
                    Icon(
                        imageVector = Icons.AutoMirrored.Outlined.LiveHelp,
                        contentDescription = null,
                        tint = colors.accentIndigo,
                        modifier = Modifier.size(12.dp)
                    )
                    Text(
                        text = countLabel,
                        color = colors.accentIndigo,
                        fontSize = 11.5.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        softWrap = false
                    )
                    if (!isExpanded && previewTitle.isNotEmpty()) {
                        Text(
                            text = "·",
                            color = colors.textSecondary.copy(alpha = 0.75f),
                            fontSize = 11.5.sp
                        )
                        Text(
                            text = previewTitle,
                            color = colors.textSecondary,
                            fontSize = 12.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f)
                        )
                    } else {
                        Spacer(modifier = Modifier.weight(1f))
                    }

                    if (!isExpanded) {
                        when (aggregateStatus) {
                            BranchAggregateStatus.ACTION -> {
                                Text(
                                    text = "待审批".loc,
                                    color = colors.accentBlue,
                                    fontSize = 10.sp,
                                    fontWeight = FontWeight.Bold,
                                    maxLines = 1,
                                    softWrap = false,
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(5.dp))
                                        .background(colors.accentBlue.copy(alpha = 0.15f))
                                        .padding(horizontal = 5.5.dp, vertical = 1.5.dp)
                                )
                            }
                            BranchAggregateStatus.ERROR -> {
                                Text(
                                    text = "错误".loc,
                                    color = colors.accentRed,
                                    fontSize = 10.sp,
                                    fontWeight = FontWeight.Bold,
                                    maxLines = 1,
                                    softWrap = false,
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(5.dp))
                                        .background(colors.accentRed.copy(alpha = 0.15f))
                                        .padding(horizontal = 5.5.dp, vertical = 1.5.dp)
                                )
                            }
                            BranchAggregateStatus.WORKING -> {
                                Row(
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(5.dp))
                                        .background(colors.accentGreen.copy(alpha = 0.15f))
                                        .padding(horizontal = 5.5.dp, vertical = 1.5.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(3.5.dp)
                                ) {
                                    CircularProgressIndicator(
                                        modifier = Modifier.size(9.dp),
                                        strokeWidth = 1.4.dp,
                                        color = colors.accentGreen
                                    )
                                    Text(
                                        text = "工作中".loc,
                                        color = colors.accentGreen,
                                        fontSize = 10.sp,
                                        fontWeight = FontWeight.Bold,
                                        maxLines = 1,
                                        softWrap = false
                                    )
                                }
                            }
                            BranchAggregateStatus.DRAFT -> {
                                Text(
                                    text = "草稿".loc,
                                    color = colors.accentYellow,
                                    fontSize = 10.sp,
                                    fontWeight = FontWeight.Bold,
                                    maxLines = 1,
                                    softWrap = false,
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(5.dp))
                                        .background(colors.accentYellow.copy(alpha = 0.15f))
                                        .padding(horizontal = 5.dp, vertical = 1.5.dp)
                                )
                            }
                            BranchAggregateStatus.UNREAD -> {
                                UnreadDot(modifier = Modifier.size(14.dp))
                            }
                            BranchAggregateStatus.NONE -> Unit
                        }
                    } else {
                        Text(
                            text = "收起".loc,
                            color = colors.textSecondary,
                            fontSize = 11.sp,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            softWrap = false
                        )
                    }

                    Icon(
                        imageVector = Icons.Default.KeyboardArrowDown,
                        contentDescription = null,
                        tint = colors.textSecondary.copy(alpha = 0.85f),
                        modifier = Modifier
                            .size(15.dp)
                            .graphicsLayer { rotationZ = chevronRotation }
                    )
                }
            }

            AnimatedVisibility(
                visible = isExpanded,
                enter = expandVertically(
                    animationSpec = tween(durationMillis = 260, easing = FastOutSlowInEasing),
                    expandFrom = Alignment.Top
                ) + fadeIn(animationSpec = tween(durationMillis = 200)),
                exit = shrinkVertically(
                    animationSpec = tween(durationMillis = 220, easing = FastOutSlowInEasing),
                    shrinkTowards = Alignment.Top
                ) + fadeOut(animationSpec = tween(durationMillis = 150))
            ) {
                Column(modifier = Modifier.fillMaxWidth()) {
                    branches.forEachIndexed { idx, child ->
                        val isLast = idx == branches.lastIndex
                        val bottomPad = if (isLast) 8.dp else 6.dp
                        val childHasDraft = child.isDraft || hasDraftFor(child.id)

                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .drawBehind {
                                    val isRtlBranch = layoutDirection == androidx.compose.ui.unit.LayoutDirection.Rtl
                                    val spineX = if (isRtlBranch) size.width - 16.dp.toPx() else 16.dp.toPx()
                                    val endX = if (isRtlBranch) size.width - 27.dp.toPx() else 27.dp.toPx()
                                    val strokePx = 1.5.dp.toPx()
                                    val bottomPadPx = bottomPad.toPx()
                                    val cardHeight = (size.height - bottomPadPx).coerceAtLeast(1f)
                                    val midY = cardHeight / 2f
                                    val r = 6.dp.toPx().coerceAtMost((midY - 1f).coerceAtLeast(0f)).coerceAtMost(kotlin.math.abs(endX - spineX))
                                    val elbowTargetX = if (isRtlBranch) spineX - r else spineX + r

                                    val elbowPath = Path().apply {
                                        if (!isLast) {
                                            moveTo(spineX, (midY - r).coerceAtLeast(0f))
                                            quadraticTo(spineX, midY, elbowTargetX, midY)
                                            lineTo(endX, midY)
                                        } else {
                                            moveTo(spineX, -0.5f)
                                            lineTo(spineX, (midY - r).coerceAtLeast(0f))
                                            quadraticTo(spineX, midY, elbowTargetX, midY)
                                            lineTo(endX, midY)
                                        }
                                    }
                                    if (!isLast) {
                                        drawLine(
                                            color = connectorColor,
                                            start = androidx.compose.ui.geometry.Offset(spineX, -0.5f),
                                            end = androidx.compose.ui.geometry.Offset(spineX, size.height + 0.5f),
                                            strokeWidth = strokePx,
                                            cap = StrokeCap.Butt
                                        )
                                    }
                                    drawPath(
                                        path = elbowPath,
                                        color = connectorColor,
                                        style = Stroke(width = strokePx, cap = StrokeCap.Round, join = StrokeJoin.Round)
                                    )
                                }
                                .padding(start = 28.dp, end = 8.dp, bottom = bottomPad)
                        ) {
                            SwipeableConversationCard(
                                conversation = child,
                                hasDraft = childHasDraft,
                                isEmbeddedBranchChild = true,
                                isRecentlyReturned = (lastReturnedConversationId == child.id),
                                isSelectedInSplit = (selectedConversationId != null && selectedConversationId == child.id),
                                isSwiped = (swipedConversationId == child.id),
                                onSwipeOpened = { onSwipedConversationIdChange(child.id) },
                                onSwipeClosed = {
                                    if (swipedConversationId == child.id) {
                                        onSwipedConversationIdChange(null)
                                    }
                                },
                                onStartDrag = {
                                    if (swipedConversationId != null && swipedConversationId != child.id) {
                                        onSwipedConversationIdChange(null)
                                    }
                                },
                                onClick = { onSelectChild(child) },
                                onWorkspaceTap = { onSelectChild(child) },
                                onLongClick = { onLongClickChild(child) },
                                onDelete = { onDeleteChild(child) }
                            )
                        }
                    }
                }
            }
        }

        // Top tucked lip hairline + subtle recess shadow directly beneath the parent card
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .align(Alignment.TopCenter)
        ) {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(0.5.dp)
                    .background(topHairlineColor)
            )
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(3.5.dp)
                    .background(
                        Brush.verticalGradient(
                            colors = listOf(topShadowColor, Color.Transparent)
                        )
                    )
            )
        }
    }
}

@Composable
private fun GlobalBackgroundTasksCapsuleRow(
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

@Composable
private fun SwipeableConversationCard(
    conversation: ConversationItem,
    hasDraft: Boolean,
    isEmbeddedBranchChild: Boolean = false,
    isInWorkspaceFolder: Boolean = false,
    isRecentlyReturned: Boolean = false,
    isSelectedInSplit: Boolean = false,
    showConversationBranchBadge: Boolean = false,
    conversationSortOrder: String = PreferencesManager.SORT_ORDER_RECENT,
    isSwiped: Boolean,
    onSwipeOpened: () -> Unit,
    onSwipeClosed: () -> Unit,
    onStartDrag: () -> Unit,
    onClick: () -> Unit,
    onWorkspaceTap: () -> Unit,
    onWorkspaceIconBoundsChanged: ((Rect) -> Unit)? = null,
    onLongClick: () -> Unit,
    onDelete: () -> Unit,
    onPin: () -> Unit = {},
    onArchive: () -> Unit = {},
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val density = LocalDensity.current
    val coroutineScope = rememberCoroutineScope()
    val canPin = !conversation.isSideQuestion
    val canArchive = !conversation.isDraft && !conversation.isSideQuestion
    val leadingWidthDp = if (!canPin) 0.dp else if (isEmbeddedBranchChild) 54.dp else 72.dp
    val trailingWidthDp = if (isEmbeddedBranchChild) {
        if (canArchive) 96.dp else 54.dp
    } else {
        if (canArchive) 124.dp else 72.dp
    }
    val actionCircleSize = if (isEmbeddedBranchChild) 30.dp else 40.dp
    val actionIconSize = if (isEmbeddedBranchChild) 15.dp else 20.dp
    val clipShape = RoundedCornerShape(if (isEmbeddedBranchChild) 10.dp else 14.dp)
    val maxLeftRevealPx = if (canPin) with(density) { leadingWidthDp.toPx() } else 0f
    val maxRightRevealPx = with(density) { trailingWidthDp.toPx() }
    val offsetX = remember { Animatable(0f) }
    val showLeftAction by remember(canPin) {
        derivedStateOf { canPin && offsetX.value > 0.5f }
    }
    val showRightActions by remember {
        derivedStateOf { offsetX.value < -0.5f }
    }
    val haptic = com.antigravity.mobile.ui.util.rememberHaptic()
    val latestOnStartDrag by rememberUpdatedState(onStartDrag)
    val latestOnSwipeOpened by rememberUpdatedState(onSwipeOpened)
    val latestOnSwipeClosed by rememberUpdatedState(onSwipeClosed)
    var cardCoordinates by remember { mutableStateOf<LayoutCoordinates?>(null) }

    LaunchedEffect(isSwiped) {
        if (!isSwiped && offsetX.value != 0f) {
            offsetX.animateTo(0f, spring(stiffness = Spring.StiffnessMediumLow))
        }
    }

    Box(
        modifier = modifier
            .fillMaxWidth()
            .clip(clipShape),
        contentAlignment = Alignment.Center
    ) {
        // Background Left: iOS-style circular orange pin button (only composed while swiping right)
        if (showLeftAction) {
            Box(
                modifier = Modifier.matchParentSize(),
                contentAlignment = Alignment.CenterStart
            ) {
                Box(
                    modifier = Modifier
                        .width(leadingWidthDp)
                        .fillMaxHeight(),
                    contentAlignment = Alignment.Center
                ) {
                    Box(
                        modifier = Modifier
                            .size(actionCircleSize)
                            .clip(CircleShape)
                            .background(if (conversation.isPinned) colors.textMuted else colors.accentOrange)
                            .clickable {
                                haptic.medium()
                                onSwipeClosed()
                                coroutineScope.launch {
                                    offsetX.animateTo(0f, spring(stiffness = Spring.StiffnessMediumLow))
                                }
                                onPin()
                            },
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            imageVector = Icons.Default.PushPin,
                            contentDescription = if (conversation.isPinned) "取消置顶".loc else "置顶".loc,
                            tint = Color.White,
                            modifier = Modifier.size(actionIconSize)
                        )
                    }
                }
            }
        }

        // Background Right: archive + delete circular buttons (only composed while swiping left)
        if (showRightActions) {
            Box(
                modifier = Modifier.matchParentSize(),
                contentAlignment = Alignment.CenterEnd
            ) {
                Row(
                    modifier = Modifier
                        .width(trailingWidthDp)
                        .fillMaxHeight()
                        .padding(horizontal = if (isEmbeddedBranchChild) 6.dp else 10.dp),
                    horizontalArrangement = Arrangement.spacedBy(if (isEmbeddedBranchChild) 8.dp else 10.dp, Alignment.CenterHorizontally),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    if (canArchive) {
                        Box(
                            modifier = Modifier
                                .size(actionCircleSize)
                                .clip(CircleShape)
                                .background(if (conversation.isArchived) colors.accentIndigo else Color(0xFF64748B))
                                .clickable {
                                    haptic.medium()
                                    onSwipeClosed()
                                    coroutineScope.launch {
                                        offsetX.animateTo(0f, spring(stiffness = Spring.StiffnessMediumLow))
                                    }
                                    onArchive()
                                },
                            contentAlignment = Alignment.Center
                        ) {
                            Icon(
                                imageVector = if (conversation.isArchived) Icons.Default.Unarchive else Icons.Default.Archive,
                                contentDescription = if (conversation.isArchived) "取消归档".loc else "归档".loc,
                                tint = Color.White,
                                modifier = Modifier.size(if (isEmbeddedBranchChild) 15.dp else 19.dp)
                            )
                        }
                    }
                    Box(
                        modifier = Modifier
                            .size(actionCircleSize)
                            .clip(CircleShape)
                            .background(colors.accentRed)
                            .clickable {
                                haptic.medium()
                                onSwipeClosed()
                                coroutineScope.launch {
                                    offsetX.animateTo(0f, spring(stiffness = Spring.StiffnessMediumLow))
                                }
                                onDelete()
                            },
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(
                            imageVector = Icons.Default.Delete,
                            contentDescription = "删除".loc,
                            tint = Color.White,
                            modifier = Modifier.size(actionIconSize)
                        )
                    }
                }
            }
        }

        // Foreground Card
        val swipeIsRtl = androidx.compose.ui.platform.LocalLayoutDirection.current == androidx.compose.ui.unit.LayoutDirection.Rtl
        val swipeDirSign = if (swipeIsRtl) -1f else 1f
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .offset { IntOffset(offsetX.value.roundToInt(), 0) }
                .onGloballyPositioned { cardCoordinates = it }
                .pointerInput(canPin, maxLeftRevealPx, maxRightRevealPx, swipeIsRtl) {
                    fun PointerInputChange.rootPosition(): Offset {
                        val coords = cardCoordinates
                        return if (coords != null && coords.isAttached) {
                            coords.localToRoot(position)
                        } else {
                            position
                        }
                    }

                    val horizontalSlopPx = computeSwipeHorizontalSlopPx(viewConfiguration.touchSlop, density.density)
                    val verticalSlopPx = viewConfiguration.touchSlop

                    awaitEachGesture {
                        val down = awaitFirstDown(requireUnconsumed = false)
                        val downRoot = down.rootPosition()
                        val startOffsetPx = offsetX.value
                        val (minOffsetPx, maxOffsetPx) = resolveConversationSwipeDragBounds(
                            startOffsetPx = startOffsetPx,
                            canPin = canPin,
                            maxLeftRevealPx = maxLeftRevealPx,
                            maxRightRevealPx = maxRightRevealPx
                        )
                        val velocityTracker = VelocityTracker()
                        velocityTracker.addPosition(down.uptimeMillis, downRoot)

                        var locked = false
                        var lockOriginRootX = downRoot.x
                        var initialClamped = startOffsetPx

                        while (true) {
                            val event = awaitPointerEvent(PointerEventPass.Main)
                            val change = event.changes.firstOrNull { it.id == down.id } ?: return@awaitEachGesture
                            if (!change.pressed || change.isConsumed) {
                                return@awaitEachGesture
                            }
                            val curRoot = change.rootPosition()
                            velocityTracker.addPosition(change.uptimeMillis, curRoot)
                            val totalDx = (curRoot.x - downRoot.x) * swipeDirSign
                            val totalDy = curRoot.y - downRoot.y
                            when (
                                classifySwipeDirectionLock(
                                    totalDx = totalDx,
                                    totalDy = totalDy,
                                    horizontalSlopPx = horizontalSlopPx,
                                    verticalSlopPx = verticalSlopPx,
                                    canSwipeRight = maxOffsetPx > startOffsetPx + 0.5f,
                                    canSwipeLeft = minOffsetPx < startOffsetPx - 0.5f
                                )
                            ) {
                                SwipeDirectionLock.LOCK_HORIZONTAL -> {
                                    locked = true
                                    val rawDx = curRoot.x - downRoot.x
                                    lockOriginRootX = downRoot.x + sign(rawDx) * horizontalSlopPx
                                    initialClamped = (startOffsetPx + (curRoot.x - lockOriginRootX) * swipeDirSign)
                                        .coerceIn(minOffsetPx, maxOffsetPx)
                                    change.consume()
                                    break
                                }
                                SwipeDirectionLock.YIELD_VERTICAL -> return@awaitEachGesture
                                SwipeDirectionLock.UNDECIDED -> Unit
                            }
                        }

                        if (!locked) return@awaitEachGesture

                        latestOnStartDrag()
                        var latestTargetOffset = initialClamped
                        coroutineScope.launch {
                            offsetX.snapTo(initialClamped)
                        }

                        var cancelled = false
                        try {
                            while (true) {
                                val event = awaitPointerEvent(PointerEventPass.Main)
                                val change = event.changes.firstOrNull { it.id == down.id }
                                if (change == null) {
                                    cancelled = true
                                    break
                                }
                                if (!change.pressed) {
                                    change.consume()
                                    break
                                }
                                val curRoot = change.rootPosition()
                                velocityTracker.addPosition(change.uptimeMillis, curRoot)
                                val clamped = (startOffsetPx + (curRoot.x - lockOriginRootX) * swipeDirSign)
                                    .coerceIn(minOffsetPx, maxOffsetPx)
                                latestTargetOffset = clamped
                                change.consume()
                                coroutineScope.launch {
                                    offsetX.snapTo(clamped)
                                }
                            }
                        } catch (e: CancellationException) {
                            cancelled = true
                            throw e
                        } finally {
                            val velocityX = if (cancelled) 0f else velocityTracker.calculateVelocity().x * swipeDirSign
                            val targetOffset = resolveConversationSwipeTargetOffset(
                                startOffsetPx = startOffsetPx,
                                currentOffsetPx = latestTargetOffset,
                                velocityPxPerSec = velocityX,
                                canPin = canPin,
                                maxLeftRevealPx = maxLeftRevealPx,
                                maxRightRevealPx = maxRightRevealPx,
                                density = density.density
                            )
                            val wasClosed = abs(startOffsetPx) <= 1f
                            coroutineScope.launch {
                                if (targetOffset != 0f) {
                                    if (wasClosed) {
                                        haptic.light()
                                    }
                                    latestOnSwipeOpened()
                                } else {
                                    latestOnSwipeClosed()
                                }
                                offsetX.animateTo(targetOffset, spring(stiffness = Spring.StiffnessMediumLow))
                            }
                        }
                    }
                }
        ) {
            ConversationCard(
                conversation = conversation,
                hasDraft = hasDraft,
                isEmbeddedBranchChild = isEmbeddedBranchChild,
                isInWorkspaceFolder = isInWorkspaceFolder,
                isRecentlyReturned = isRecentlyReturned,
                isSelectedInSplit = isSelectedInSplit,
                showConversationBranchBadge = showConversationBranchBadge,
                conversationSortOrder = conversationSortOrder,
                onClick = {
                    if (offsetX.value != 0f) {
                        onSwipeClosed()
                        coroutineScope.launch {
                            offsetX.animateTo(0f, spring(stiffness = Spring.StiffnessMediumLow))
                        }
                    } else {
                        onClick()
                    }
                },
                onWorkspaceTap = {
                    if (offsetX.value != 0f) {
                        onSwipeClosed()
                        coroutineScope.launch {
                            offsetX.animateTo(0f, spring(stiffness = Spring.StiffnessMediumLow))
                        }
                    } else {
                        onWorkspaceTap()
                    }
                },
                onWorkspaceIconBoundsChanged = onWorkspaceIconBoundsChanged,
                onLongClick = {
                    if (offsetX.value != 0f) {
                        onSwipeClosed()
                        coroutineScope.launch {
                            offsetX.animateTo(0f, spring(stiffness = Spring.StiffnessMediumLow))
                        }
                    } else if (!conversation.isDraft) {
                        haptic.longPress()
                        onLongClick()
                    }
                }
            )
        }
    }
}

private val ConversationCardCompactTextStyle = TextStyle(
    platformStyle = PlatformTextStyle(includeFontPadding = false)
)

private fun recentlyReturnedCardSurface(base: Color, isDark: Boolean): Color =
    if (isDark) lerp(base, Color.White, 0.075f) else lerp(base, Color.Black, 0.075f)

private fun recentlyReturnedCardBorder(isDark: Boolean): Color =
    if (isDark) Color.White.copy(alpha = 0.16f) else Color.Black.copy(alpha = 0.14f)

private fun splitSelectedCardSurface(base: Color, accent: Color, isDark: Boolean): Color =
    lerp(base, accent, if (isDark) 0.18f else 0.10f)

private fun splitSelectedCardBorder(accent: Color, isDark: Boolean): Color =
    accent.copy(alpha = if (isDark) 0.55f else 0.42f)

@OptIn(ExperimentalFoundationApi::class)
@Composable
fun ConversationCard(
    conversation: ConversationItem,
    hasDraft: Boolean = false,
    isEmbeddedBranchChild: Boolean = false,
    isInWorkspaceFolder: Boolean = false,
    isRecentlyReturned: Boolean = false,
    isSelectedInSplit: Boolean = false,
    showConversationBranchBadge: Boolean = false,
    conversationSortOrder: String = PreferencesManager.SORT_ORDER_RECENT,
    onClick: () -> Unit,
    onWorkspaceTap: (() -> Unit)? = null,
    onWorkspaceIconBoundsChanged: ((Rect) -> Unit)? = null,
    onLongClick: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors

    if (conversation.isSideQuestion) {
        if (isEmbeddedBranchChild) {
            val baseBg = if (colors.isDark) colors.surfaceVariant else colors.surface
            val innerCardBg = when {
                isSelectedInSplit -> splitSelectedCardSurface(baseBg, colors.accentIndigo, colors.isDark)
                isRecentlyReturned -> recentlyReturnedCardSurface(baseBg, colors.isDark)
                else -> baseBg
            }
            val innerCardBorder = when {
                isSelectedInSplit -> splitSelectedCardBorder(colors.accentIndigo, colors.isDark)
                isRecentlyReturned -> recentlyReturnedCardBorder(colors.isDark)
                colors.isDark -> Color.White.copy(alpha = 0.08f)
                else -> colors.border.copy(alpha = 0.45f)
            }
            val innerBorderWidth = when {
                isSelectedInSplit -> 1.1.dp
                isRecentlyReturned -> 0.8.dp
                else -> 0.5.dp
            }
            Card(
                modifier = modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(10.dp))
                    .border(innerBorderWidth, innerCardBorder, RoundedCornerShape(10.dp))
                    .combinedClickable(
                        onClick = onClick,
                        onLongClick = onLongClick
                    ),
                shape = RoundedCornerShape(10.dp),
                colors = CardDefaults.cardColors(containerColor = innerCardBg),
                elevation = CardDefaults.cardElevation(defaultElevation = if (colors.isDark) 0.dp else 0.5.dp)
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 10.dp, vertical = 8.5.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(5.dp)
                ) {
                    Text(
                        text = conversation.displayTitle,
                        color = colors.textPrimary,
                        fontSize = 13.5.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f)
                    )
                    val timeStr = conversation.relativeTimeString
                    if (timeStr.isNotBlank()) {
                        Text(
                            text = timeStr,
                            color = colors.textSecondary,
                            fontSize = 11.sp,
                            maxLines = 1,
                            softWrap = false
                        )
                    }
                    val hasPrimarySide = conversation.isWorking || conversation.status.needsAction || conversation.status.isError || conversation.status.isCancelled || conversation.isUnread
                    if (hasPrimarySide) {
                        if (hasDraft || conversation.isDraft) {
                            DraftBadge()
                        }
                        if (conversation.isWorking || conversation.status.needsAction || conversation.status.isError || conversation.status.isCancelled) {
                            StatusBadge(
                                status = conversation.status,
                                hasRunningTasks = conversation.hasRunningTasks,
                                isWorking = conversation.isWorking,
                                actionKind = conversation.actionKind
                            )
                        } else if (conversation.isUnread) {
                            UnreadDot(modifier = Modifier.size(14.dp))
                        }
                    } else if (hasDraft || conversation.isDraft) {
                        DraftBadge()
                    } else if (conversation.attentionDismissed) {
                        val neutralBadge = neutralBadgeColors(colors)
                        Text(
                            text = "已忽略".loc,
                            color = neutralBadge.content,
                            fontSize = 10.sp,
                            lineHeight = 13.sp,
                            style = ConversationCardCompactTextStyle,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            softWrap = false,
                            modifier = Modifier
                                .clip(RoundedCornerShape(5.dp))
                                .background(neutralBadge.background)
                                .padding(horizontal = 5.dp, vertical = 2.dp)
                        )
                    }
                }
            }
            return
        }

        val standaloneBg = when {
            isSelectedInSplit -> splitSelectedCardSurface(colors.surface, colors.accentIndigo, colors.isDark)
            isRecentlyReturned -> recentlyReturnedCardSurface(colors.surface, colors.isDark)
            else -> colors.surface
        }
        val standaloneBorder = when {
            isSelectedInSplit -> splitSelectedCardBorder(colors.accentIndigo, colors.isDark)
            isRecentlyReturned -> recentlyReturnedCardBorder(colors.isDark)
            else -> colors.accentIndigo.copy(alpha = 0.24f)
        }
        val standaloneBorderWidth = if (isSelectedInSplit) 1.2.dp else 0.8.dp
        Card(
            modifier = modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(12.dp))
                .border(standaloneBorderWidth, standaloneBorder, RoundedCornerShape(12.dp))
                .combinedClickable(
                    onClick = onClick,
                    onLongClick = onLongClick
                ),
            shape = RoundedCornerShape(12.dp),
            colors = CardDefaults.cardColors(containerColor = standaloneBg)
        ) {
            Column(
                modifier = Modifier.padding(horizontal = 12.dp, vertical = 9.5.dp),
                verticalArrangement = Arrangement.spacedBy(4.5.dp)
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Row(
                        modifier = Modifier.weight(1f).padding(end = 6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(5.dp)
                    ) {
                        Icon(
                            imageVector = Icons.AutoMirrored.Outlined.LiveHelp,
                            contentDescription = "旁路提问".loc,
                            tint = colors.accentIndigo,
                            modifier = Modifier.size(13.dp)
                        )
                        Text(
                            text = "旁路".loc,
                            color = colors.accentIndigo,
                            fontSize = 10.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            softWrap = false,
                            modifier = Modifier
                                .clip(RoundedCornerShape(999.dp))
                                .background(colors.accentIndigo.copy(alpha = 0.12f))
                                .padding(horizontal = 5.dp, vertical = 1.dp)
                        )
                        Text(
                            text = conversation.displayTitle,
                            color = colors.textPrimary,
                            fontSize = 14.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                    val hasPrimarySideStandalone = conversation.isWorking || conversation.status.needsAction || conversation.status.isError || conversation.status.isCancelled || conversation.isUnread
                    if (hasPrimarySideStandalone) {
                        Row(
                            horizontalArrangement = Arrangement.spacedBy(4.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            if (hasDraft || conversation.isDraft) {
                                DraftBadge()
                            }
                            if (conversation.isWorking || conversation.status.needsAction || conversation.status.isError || conversation.status.isCancelled) {
                                StatusBadge(
                                    status = conversation.status,
                                    hasRunningTasks = conversation.hasRunningTasks,
                                    isWorking = conversation.isWorking,
                                    actionKind = conversation.actionKind
                                )
                            } else if (conversation.isUnread) {
                                UnreadDot()
                            }
                        }
                    } else if (hasDraft || conversation.isDraft) {
                        DraftBadge()
                    } else if (conversation.attentionDismissed) {
                        val neutralBadge = neutralBadgeColors(colors)
                        Text(
                            text = "已忽略".loc,
                            color = neutralBadge.content,
                            fontSize = 10.sp,
                            lineHeight = 13.sp,
                            style = ConversationCardCompactTextStyle,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            softWrap = false,
                            modifier = Modifier
                                .clip(RoundedCornerShape(5.dp))
                                .background(neutralBadge.background)
                                .padding(horizontal = 5.dp, vertical = 2.dp)
                        )
                    }
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    val subLabel = if (!conversation.branchParentTitle.isNullOrBlank()) {
                        "来自「%s」".loc(conversation.branchParentTitle)
                    } else {
                        conversation.workspaceName
                    }
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp),
                        modifier = Modifier.weight(1f, fill = false)
                    ) {
                        Text(
                            text = subLabel,
                            color = colors.textSecondary,
                            fontSize = 11.5.sp,
                            fontFamily = FontFamily.Default,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false)
                        )
                        if (conversation.branchParentTitle.isNullOrBlank() && conversation.isScheduledTask && !conversation.isPureChat) {
                            Icon(
                                imageVector = Icons.Default.Alarm,
                                contentDescription = "定时任务".loc,
                                tint = colors.textMuted,
                                modifier = Modifier.size(12.dp)
                            )
                        }
                    }
                    val timeStr = conversation.relativeTimeString
                    if (timeStr.isNotBlank()) {
                        Text(
                            text = timeStr,
                            color = colors.textSecondary,
                            fontSize = 11.5.sp
                        )
                    }
                }
            }
        }
        return
    }

    val indentPadding = (conversation.nestingDepth.coerceAtMost(3) * 14).dp
    val cardContainerColor = when {
        isSelectedInSplit -> splitSelectedCardSurface(colors.surface, colors.accentIndigo, colors.isDark)
        isRecentlyReturned -> recentlyReturnedCardSurface(colors.surface, colors.isDark)
        else -> colors.surface
    }
    val cardBorderColor = when {
        isSelectedInSplit -> splitSelectedCardBorder(colors.accentIndigo, colors.isDark)
        isRecentlyReturned -> recentlyReturnedCardBorder(colors.isDark)
        else -> colors.border
    }
    val cardBorderWidth = when {
        isSelectedInSplit -> 1.2.dp
        isRecentlyReturned -> 0.85.dp
        else -> 0.5.dp
    }

    Card(
        modifier = modifier
            .fillMaxWidth()
            .padding(start = indentPadding)
            .shadow(
                elevation = 1.5.dp,
                shape = RoundedCornerShape(14.dp),
                ambientColor = Color.Black.copy(alpha = 0.04f),
                spotColor = Color.Black.copy(alpha = 0.08f)
            )
            .clip(RoundedCornerShape(14.dp))
            .border(cardBorderWidth, cardBorderColor, RoundedCornerShape(14.dp))
            .combinedClickable(
                onClick = onClick,
                onLongClick = onLongClick
            ),
        shape = RoundedCornerShape(14.dp),
        colors = CardDefaults.cardColors(containerColor = cardContainerColor)
    ) {
        Column(
            modifier = Modifier.padding(horizontal = 14.dp, vertical = 13.dp),
            verticalArrangement = Arrangement.spacedBy(7.dp)
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Row(
                    modifier = Modifier.weight(1f).padding(end = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(4.dp)
                ) {
                    if (conversation.isPinned) {
                        Icon(
                            imageVector = Icons.Default.PushPin,
                            contentDescription = "已置顶".loc,
                            tint = colors.accentOrange,
                            modifier = Modifier.size(14.dp)
                        )
                    }
                    if (conversation.nestingDepth > 0 || !conversation.parentConversationId.isNullOrBlank()) {
                        val isRtlNested = androidx.compose.ui.platform.LocalLayoutDirection.current == androidx.compose.ui.unit.LayoutDirection.Rtl
                        Icon(
                            imageVector = if (isRtlNested) Icons.Default.SubdirectoryArrowLeft else Icons.Default.SubdirectoryArrowRight,
                            contentDescription = "子代理".loc,
                            tint = colors.accentIndigo,
                            modifier = Modifier.size(15.dp)
                        )
                    }
                    if (conversation.hasSwarm) {
                        SwarmPixelBeeSprite(
                            name = "coordinator",
                            pose = if (conversation.isSwarmWorking) SwarmBeePose.WORKING else SwarmBeePose.LANDED,
                            width = 22.dp,
                            height = 18.dp,
                            contentDescription = "蜂群会话".loc
                        )
                    }
                    Text(
                        text = conversation.displayTitle,
                        modifier = Modifier.weight(1f, fill = false),
                        color = colors.textPrimary,
                        fontSize = 15.5.sp,
                        lineHeight = 21.sp,
                        style = ConversationCardCompactTextStyle,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                    if (conversation.isCloud) {
                        Icon(
                            imageVector = Icons.Outlined.Cloud,
                            contentDescription = "云端对话".loc,
                            tint = colors.textMuted,
                            modifier = Modifier.size(14.dp)
                        )
                    }
                }

                val hasPrimaryMain = conversation.isWorking || conversation.status.needsAction || conversation.status.isError || conversation.status.isCancelled || conversation.isUnread
                if (hasPrimaryMain || hasDraft || conversation.isDraft || conversation.attentionDismissed) {
                    Row(
                        horizontalArrangement = Arrangement.spacedBy(5.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        if (hasPrimaryMain) {
                            if (hasDraft || conversation.isDraft) {
                                DraftBadge()
                            }
                            if (conversation.isWorking || conversation.status.needsAction || conversation.status.isError || conversation.status.isCancelled) {
                                StatusBadge(
                                    status = conversation.status,
                                    hasRunningTasks = conversation.hasRunningTasks,
                                    isWorking = conversation.isWorking,
                                    actionKind = conversation.actionKind
                                )
                            } else if (conversation.isUnread) {
                                UnreadDot()
                            }
                        } else if (hasDraft || conversation.isDraft) {
                            DraftBadge()
                        } else if (conversation.attentionDismissed) {
                            val neutralBadge = neutralBadgeColors(colors)
                            Text(
                                text = "已忽略".loc,
                                color = neutralBadge.content,
                                fontSize = 10.5.sp,
                                lineHeight = 14.sp,
                                style = ConversationCardCompactTextStyle,
                                fontWeight = FontWeight.SemiBold,
                                maxLines = 1,
                                softWrap = false,
                                modifier = Modifier
                                    .clip(RoundedCornerShape(6.dp))
                                    .background(neutralBadge.background)
                                    .padding(horizontal = 6.dp, vertical = 2.dp)
                            )
                        }
                    }
                }
            }

            // Workspace & Step counts & Relative Time
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(5.dp),
                    modifier = Modifier.weight(1f, fill = false).padding(end = 8.dp)
                ) {
                    if (isInWorkspaceFolder) {
                        val pr = conversation.pullRequest
                        val branch = conversation.normalizedBranchName
                        when {
                            pr != null -> {
                                GitHubPRPillBadge(item = pr, compact = true)
                            }
                            showConversationBranchBadge && branch != null -> {
                                ConversationBranchBadgePill(branchName = branch, compact = false)
                            }
                            conversationSortOrder == PreferencesManager.SORT_ORDER_CREATED &&
                                conversation.createdTimeDisplayString.isNotBlank() -> {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(3.5.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.Default.CalendarToday,
                                        contentDescription = null,
                                        tint = colors.textMuted,
                                        modifier = Modifier.size(11.dp)
                                    )
                                    Text(
                                        text = "创建 %s".loc(conversation.createdTimeDisplayString),
                                        color = colors.textSecondary,
                                        fontSize = 11.5.sp,
                                        lineHeight = 17.sp,
                                        style = ConversationCardCompactTextStyle,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                            }
                            conversation.isScheduledTask && !conversation.isPureChat -> {
                                Row(
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(3.5.dp)
                                ) {
                                    Icon(
                                        imageVector = Icons.Default.Alarm,
                                        contentDescription = "定时任务".loc,
                                        tint = colors.textMuted,
                                        modifier = Modifier.size(12.dp)
                                    )
                                    Text(
                                        text = "定时任务".loc,
                                        color = colors.textSecondary,
                                        fontSize = 11.5.sp,
                                        lineHeight = 17.sp,
                                        style = ConversationCardCompactTextStyle,
                                        maxLines = 1
                                    )
                                }
                            }
                        }
                    } else {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(4.dp),
                            modifier = Modifier.weight(1f, fill = false)
                        ) {
                            // Preserve 24dp touch target without inflating the 17dp metadata row height.
                            Box(
                                modifier = Modifier
                                    .layout { measurable, constraints ->
                                        val hitPx = 24.dp.roundToPx()
                                        val placeable = measurable.measure(
                                            constraints.copy(
                                                minWidth = hitPx,
                                                maxWidth = hitPx,
                                                minHeight = hitPx,
                                                maxHeight = hitPx
                                            )
                                        )
                                        val layoutSize = 17.dp.roundToPx()
                                        layout(layoutSize, layoutSize) {
                                            placeable.placeRelative(
                                                x = (layoutSize - placeable.width) / 2,
                                                y = (layoutSize - placeable.height) / 2
                                            )
                                        }
                                    }
                                    .then(
                                        if (onWorkspaceIconBoundsChanged != null) {
                                            Modifier.onGloballyPositioned { coords ->
                                                onWorkspaceIconBoundsChanged(coords.boundsInRoot())
                                            }
                                        } else {
                                            Modifier
                                        }
                                    )
                                    .then(
                                        if (onWorkspaceTap != null) {
                                            Modifier.clickable(
                                                interactionSource = remember { MutableInteractionSource() },
                                                indication = null,
                                                onClick = onWorkspaceTap
                                            )
                                        } else {
                                            Modifier
                                        }
                                    ),
                                contentAlignment = Alignment.Center
                            ) {
                                Icon(
                                    imageVector = if (conversation.isPureChat) Icons.Default.ChatBubbleOutline else Icons.Default.Folder,
                                    contentDescription = "工作区".loc,
                                    tint = colors.textMuted,
                                    modifier = Modifier.size(13.dp)
                                )
                            }
                            Text(
                                text = conversation.workspaceName,
                                color = colors.textSecondary,
                                fontSize = 12.sp,
                                lineHeight = 17.sp,
                                style = ConversationCardCompactTextStyle,
                                fontFamily = FontFamily.Monospace,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f, fill = false)
                            )
                            if (conversation.isScheduledTask && !conversation.isPureChat) {
                                Icon(
                                    imageVector = Icons.Default.Alarm,
                                    contentDescription = "定时任务".loc,
                                    tint = colors.textMuted,
                                    modifier = Modifier.size(12.5.dp)
                                )
                            }
                        }
                        val pr = conversation.pullRequest
                        if (pr != null) {
                            GitHubPRPillBadge(item = pr, compact = true)
                        } else if (showConversationBranchBadge) {
                            conversation.normalizedBranchName?.let { branch ->
                                ConversationBranchBadgePill(branchName = branch, compact = true)
                            }
                        }
                    }
                }

                val timeStr = conversation.relativeTimeString
                val metaText = if (conversation.isDraft) {
                    if (timeStr.isNotBlank()) "草稿 · %s".loc(timeStr) else "草稿".loc
                } else {
                    if (timeStr.isNotBlank()) "${conversation.stepCount} 步骤 · $timeStr".loc else "${conversation.stepCount} 步骤".loc
                }

                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(5.dp)
                ) {
                    if (conversation.queuedCount > 0) {
                        val neutralBadge = neutralBadgeColors(colors)
                        Text(
                            text = "队列 %d".loc(conversation.queuedCount),
                            color = neutralBadge.content,
                            fontSize = 10.5.sp,
                            lineHeight = 14.sp,
                            style = ConversationCardCompactTextStyle,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            softWrap = false,
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(neutralBadge.background)
                                .padding(horizontal = 6.dp, vertical = 2.dp)
                        )
                    }
                    if (conversation.isMuted) {
                        Icon(
                            imageVector = Icons.Default.NotificationsOff,
                            contentDescription = "已静音".loc,
                            tint = colors.textMuted,
                            modifier = Modifier.size(12.dp)
                        )
                    }
                    Text(
                        text = metaText,
                        color = colors.textSecondary,
                        fontSize = 12.sp,
                        lineHeight = 17.sp,
                        style = ConversationCardCompactTextStyle,
                        maxLines = 1,
                        softWrap = false
                    )
                }
            }
        }
    }
}

private fun computeEdgeJumpAlpha(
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
private fun BoxScope.ListEdgeJumpFloatingButton(listState: LazyListState) {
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

@Composable
private fun ArchivedConversationsModalDialog(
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
private fun AppUpdateBadgeDot(modifier: Modifier = Modifier) {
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
private fun ConversationListQuotaHeaderSlot(
    quotaDataFlow: kotlinx.coroutines.flow.StateFlow<CockpitQuotaResponse?>,
    selectedQuotaBucketFlow: kotlinx.coroutines.flow.StateFlow<com.antigravity.mobile.data.model.QuotaBucketKind>,
    showWeeklyPaceCursorFlow: kotlinx.coroutines.flow.StateFlow<Boolean>,
    linkSnapshot: com.antigravity.mobile.data.service.LinkSnapshot?,
    showHomeStatusFilterBar: Boolean,
    groupConversationsByWorkspace: Boolean,
    showConversationBranchBadge: Boolean,
    onQuotaTap: () -> Unit,
    onToggleStatusFilterBar: () -> Unit,
    onToggleGrouping: () -> Unit,
    onToggleBranchBadge: () -> Unit
) {
    val quotaData by quotaDataFlow.collectAsStateWithLifecycle()
    val selectedQuotaBucket by selectedQuotaBucketFlow.collectAsStateWithLifecycle()
    val showWeeklyPaceCursor by showWeeklyPaceCursorFlow.collectAsStateWithLifecycle()
    val acc = quotaData?.currentAccount ?: return
    if (acc.resolvedQuotaDisplay(selectedQuotaBucket) == null) return
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    var quickFilterMenuExpanded by remember { mutableStateOf(false) }

    Box(modifier = Modifier.fillMaxWidth()) {
        QuotaStatusBar(
            account = acc,
            onTap = onQuotaTap,
            onLongPress = {
                haptic.medium()
                quickFilterMenuExpanded = true
            },
            selectedBucket = selectedQuotaBucket,
            showPaceCursor = showWeeklyPaceCursor,
            linkSnapshot = linkSnapshot,
            modifier = Modifier
                .fillMaxWidth()
                .padding(top = 6.dp)
        )
        DropdownMenu(
            expanded = quickFilterMenuExpanded,
            onDismissRequest = { quickFilterMenuExpanded = false },
            containerColor = colors.surface,
            shape = RoundedCornerShape(12.dp)
        ) {
            DropdownMenuItem(
                text = {
                    Text(
                        text = "列表分组".loc,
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
                    quickFilterMenuExpanded = false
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
                    quickFilterMenuExpanded = false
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
                    quickFilterMenuExpanded = false
                    onToggleBranchBadge()
                }
            )
        }
    }
}
