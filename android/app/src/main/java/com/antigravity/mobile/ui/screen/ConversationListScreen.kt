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
import androidx.compose.ui.semantics.Role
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
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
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
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalTextToolbar
import androidx.compose.ui.text.PlatformTextStyle
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.input.TextFieldValue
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
import com.antigravity.mobile.data.model.PluginUIEntrypointItem
import com.antigravity.mobile.data.model.ProjectItem
import com.antigravity.mobile.data.service.ConversationBatchReadPolicy
import com.antigravity.mobile.data.service.HomeBottomBarSlots
import com.antigravity.mobile.data.service.HomeBottomCenterItem
import com.antigravity.mobile.data.service.HomeBottomPluginTarget
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.data.service.homeBottomCenterFlow
import com.antigravity.mobile.data.service.homeBottomLeftFlow
import com.antigravity.mobile.data.service.homeBottomLeftPluginTargetFlow
import com.antigravity.mobile.data.service.homeBottomRightFlow
import com.antigravity.mobile.data.service.homeBottomRightPluginTargetFlow
import com.antigravity.mobile.data.service.homeIconThemeFlow
import com.antigravity.mobile.data.service.quickNewChatBottomSubtitle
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
    openArchivedRequested: Boolean = false,
    onConsumeOpenArchived: () -> Unit = {},
    onSelectSideQuestionFromSearch: ((parentId: String, sideId: String, sideTitle: String, lastModifiedTime: String?) -> Unit)? = null,
    onAddGateway: () -> Unit = {},
    onDirectScan: () -> Unit = onAddGateway,
    onManualPair: () -> Unit = {},
    isInSplitLayout: Boolean = false,
    selectedConversationId: String? = null,
    externalListState: LazyListState? = null,
    onOpenSettingsExternal: ((openHostUpdates: Boolean, targetProfileId: String?) -> Unit)? = null,
    focusSearchSignal: Int = 0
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
    val conversationGroupBy by viewModel.prefs.conversationGroupByFlow.collectAsStateWithLifecycle()
    val sortProjectFoldersByRecentActivity by viewModel.prefs.sortProjectFoldersByRecentActivityFlow.collectAsStateWithLifecycle()
    val showHomeStatusFilterBar by viewModel.prefs.showHomeStatusFilterBarFlow.collectAsStateWithLifecycle()
    val showConversationBranchBadge by viewModel.prefs.showConversationBranchBadgeFlow.collectAsStateWithLifecycle()
    val cardIconWorkspaceFilterEnabled by viewModel.prefs.cardIconWorkspaceFilterEnabledFlow.collectAsStateWithLifecycle()
    val showActiveHostAsHomeTitle by viewModel.prefs.showActiveHostAsHomeTitleFlow.collectAsStateWithLifecycle()
    val weeklyPaceCursorEnabled by viewModel.prefs.weeklyPaceCursorFlow.collectAsStateWithLifecycle()
    val homeIconTheme by viewModel.prefs.homeIconThemeFlow.collectAsStateWithLifecycle()
    val homeBottomLeft by viewModel.prefs.homeBottomLeftFlow.collectAsStateWithLifecycle()
    val homeBottomCenter by viewModel.prefs.homeBottomCenterFlow.collectAsStateWithLifecycle()
    val homeBottomRight by viewModel.prefs.homeBottomRightFlow.collectAsStateWithLifecycle()
    val homeBottomLeftPluginTarget by viewModel.prefs.homeBottomLeftPluginTargetFlow.collectAsStateWithLifecycle()
    val homeBottomRightPluginTarget by viewModel.prefs.homeBottomRightPluginTargetFlow.collectAsStateWithLifecycle()
    val homeBottomSlots = remember(
        homeBottomLeft,
        homeBottomCenter,
        homeBottomRight,
        homeBottomLeftPluginTarget,
        homeBottomRightPluginTarget
    ) {
        HomeBottomBarSlots(
            left = homeBottomLeft,
            center = homeBottomCenter,
            right = homeBottomRight,
            leftPluginTarget = homeBottomLeftPluginTarget,
            rightPluginTarget = homeBottomRightPluginTarget
        )
    }
    val globalPluginEntrypoints by viewModel.pluginUIEntrypointStore.globalEntrypoints.collectAsStateWithLifecycle()
    val pluginEntrypointsHasLoaded by viewModel.pluginUIEntrypointStore.hasLoaded.collectAsStateWithLifecycle()
    val isMarkingAllRead by viewModel.isMarkingAllRead.collectAsStateWithLifecycle()
    val showFloatingQuickNewChatButton by viewModel.prefs.showFloatingQuickNewChatButtonFlow.collectAsStateWithLifecycle()
    val floatingQuickNewChatVerticalRatio by viewModel.prefs.floatingQuickNewChatVerticalRatioFlow.collectAsStateWithLifecycle()
    val floatingQuickNewChatOnLeadingEdge by viewModel.prefs.floatingQuickNewChatOnLeadingEdgeFlow.collectAsStateWithLifecycle()
    val quickNewChatTargetVersion by viewModel.prefs.quickNewChatTargetVersionFlow.collectAsStateWithLifecycle()
    val cachedAndLoadedProjects by viewModel.projects.collectAsStateWithLifecycle()
    val quickNewChatPickerState = remember { QuickNewChatSlidePickerState() }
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
    val homeFocusManager = LocalFocusManager.current
    val screenContext = LocalContext.current
    var isSearchFieldFocused by remember { mutableStateOf(false) }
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

    val showQuotaSheetState = remember { mutableStateOf(false) }
    var showQuotaSheet by showQuotaSheetState
    var showDemoSetupSheet by remember { mutableStateOf(false) }
    var showExitDemoAlert by remember { mutableStateOf(false) }
    val showBackgroundTasksSheetState = remember { mutableStateOf(false) }
    var showBackgroundTasksSheet by showBackgroundTasksSheetState
    val mcpSkillsInitialTabState = remember { mutableStateOf(McpSkillsTab.TASKS) }
    var mcpSkillsInitialTab by mcpSkillsInitialTabState
    val pendingMarkAllReadItemsState = remember { mutableStateOf<List<ConversationItem>>(emptyList()) }
    var pendingMarkAllReadItems by pendingMarkAllReadItemsState
    val showMarkAllReadConfirmationState = remember { mutableStateOf(false) }
    var showMarkAllReadConfirmation by showMarkAllReadConfirmationState
    val activeGlobalPluginEntrypointState = remember { mutableStateOf<PluginUIEntrypointItem?>(null) }
    var activeGlobalPluginEntrypoint by activeGlobalPluginEntrypointState
    val unavailablePluginPromptState = remember { mutableStateOf<Pair<HomeBottomPluginTarget, Boolean>?>(null) }
    var unavailablePluginPrompt by unavailablePluginPromptState
    val rebindPluginSlotIsRightState = remember { mutableStateOf<Boolean?>(null) }
    var rebindPluginSlotIsRight by rebindPluginSlotIsRightState
    var isCompactSearchExpanded by remember { mutableStateOf(false) }
    var copyToastIsWarning by remember { mutableStateOf(false) }
    val showNewConvSheetState = remember { mutableStateOf(false) }
    var showNewConvSheet by showNewConvSheetState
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
    val longPressedFolderSectionState = remember { mutableStateOf<WorkspaceSection?>(null) }
    var longPressedFolderSection by longPressedFolderSectionState
    var firstCardWorkspaceIconBoundsInRoot by remember { mutableStateOf(Rect.Zero) }
    var showWorkspaceFilterTip by remember { mutableStateOf(false) }
    val p3Scope = rememberCoroutineScope()

    var easterEggTapCount by remember { mutableIntStateOf(0) }
    var lastEasterEggTapTime by remember { mutableLongStateOf(0L) }
    val showEasterEggState = remember { mutableStateOf(false) }
    var showEasterEgg by showEasterEggState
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

    val renamingItemState = remember { mutableStateOf<ConversationItem?>(null) }
    var renamingItem by renamingItemState
    val renameTextState = remember { mutableStateOf("") }
    var renameText by renameTextState
    val deletingItemState = remember { mutableStateOf<ConversationItem?>(null) }
    var deletingItem by deletingItemState
    val pinningItemState = remember { mutableStateOf<ConversationItem?>(null) }
    var pinningItem by pinningItemState
    val archivingItemState = remember { mutableStateOf<ConversationItem?>(null) }
    var archivingItem by archivingItemState
    val movingProjectConversationState = remember { mutableStateOf<ConversationItem?>(null) }
    var movingProjectConversation by movingProjectConversationState
    val archivingProjectTargetState = remember { mutableStateOf<Pair<String, String>?>(null) }
    var archivingProjectTarget by archivingProjectTargetState
    val longPressedItemState = remember { mutableStateOf<ConversationItem?>(null) }
    var longPressedItem by longPressedItemState
    val showArchivedModalState = remember { mutableStateOf(false) }
    var showArchivedModal by showArchivedModalState
    val swipeCoordinator = remember { SwipedConversationCoordinator() }
    val editingAliasProjectState = remember { mutableStateOf<ProjectItem?>(null) }
    var editingAliasProject by editingAliasProjectState
    val aliasInputTextState = remember { mutableStateOf("") }
    var aliasInputText by aliasInputTextState

    val gwStore = remember { GatewayProfileStore.sharedOrNull() }
    val emptyProfilesFlow = remember { kotlinx.coroutines.flow.MutableStateFlow<List<GatewayProfile>>(emptyList()) }
    val emptyActiveIdFlow = remember { kotlinx.coroutines.flow.MutableStateFlow<String?>(null) }
    val emptySummariesFlow = remember { kotlinx.coroutines.flow.MutableStateFlow<Map<String, com.antigravity.mobile.data.model.GatewaySummarySnapshot>>(emptyMap()) }
    val gatewayProfiles by (gwStore?.profilesFlow ?: emptyProfilesFlow).collectAsStateWithLifecycle()
    val activeGatewayId by (gwStore?.activeProfileIdFlow ?: emptyActiveIdFlow).collectAsStateWithLifecycle()
    val gatewaySummaries by (gwStore?.summariesFlow ?: emptySummariesFlow).collectAsStateWithLifecycle()
    val draftSyncRevision by viewModel.draftSyncRevision.collectAsStateWithLifecycle()
    val switchBannerText by GatewaySwitcher.switchBannerText.collectAsStateWithLifecycle()
    val copyToastMessageState = remember { mutableStateOf<String?>(null) }
    var copyToastMessage by copyToastMessageState
    val copyToastTokenState = remember { mutableIntStateOf(0) }
    var copyToastToken by copyToastTokenState
    LaunchedEffect(copyToastToken) {
        if (copyToastToken > 0) {
            kotlinx.coroutines.delay(if (copyToastIsWarning) 2400L else 1600L)
            copyToastMessage = null
            copyToastIsWarning = false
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
    val renamingGatewayState = remember { mutableStateOf<GatewayProfile?>(null) }
    var renamingGateway by renamingGatewayState
    val renameGatewayTextState = remember { mutableStateOf("") }
    var renameGatewayText by renameGatewayTextState
    val removingGatewayState = remember { mutableStateOf<GatewayProfile?>(null) }
    var removingGateway by removingGatewayState

    val activeGateway = remember(gatewayProfiles, activeGatewayId) {
        gatewayProfiles.firstOrNull { it.id == activeGatewayId } ?: gatewayProfiles.firstOrNull()
    }
    val hasMultipleGateways = gatewayProfiles.size > 1
    val resolvedHomeLargeTitle = remember(
        showActiveHostAsHomeTitle,
        isDemoMode,
        activeGateway?.resolvedDisplayName
    ) {
        if (showActiveHostAsHomeTitle && !isDemoMode && viewModel.prefs.isPaired()) {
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

    val resetEasterEggTapStreak: () -> Unit = {
        easterEggTapCount = 0
        lastEasterEggTapTime = 0L
    }

    val handleSelectGatewayProfile: (GatewayProfile) -> Unit = { profile ->
        resetEasterEggTapStreak()
        val convs = (uiState as? ConversationListUiState.Success)?.conversations
        GatewaySwitcher.switchTo(
            profileId = profile.id,
            currentConversations = convs,
            showToast = true
        )
    }

    val handleHorizontalCycleGateway: (Int) -> Unit = { step ->
        resetEasterEggTapStreak()
        swipeCoordinator.closeAll()
        val convs = (uiState as? ConversationListUiState.Success)?.conversations
        GatewaySwitcher.cycle(
            step = step,
            currentConversations = convs,
            showToast = true
        )
    }

    val refreshGatewaySummariesForPicker: () -> Unit = {
        swipeCoordinator.closeAll()
        val convs = (uiState as? ConversationListUiState.Success)?.conversations
        if (convs != null) {
            gwStore?.updateActiveSummary(convs)
        }
        gwStore?.refreshInactiveSummaries(force = false, minIntervalMs = 8_000L)
    }

    val handleHeroLongPressOpened: () -> Unit = {
        resetEasterEggTapStreak()
        refreshGatewaySummariesForPicker()
    }

    val handleGatewayPickerScrimDismiss: (Boolean) -> Unit = { hitAnchor ->
        if (!hitAnchor || showEasterEgg) {
            resetEasterEggTapStreak()
        } else {
            val now = System.currentTimeMillis()
            if (easterEggTapCount >= 1 && now - lastEasterEggTapTime <= 550L) {
                easterEggTapCount++
                lastEasterEggTapTime = now
                if (easterEggTapCount >= 10) {
                    resetEasterEggTapStreak()
                    haptic.success()
                    showEasterEgg = true
                } else {
                    haptic.light()
                }
            } else {
                resetEasterEggTapStreak()
            }
        }
    }

    val handleMultiHostTitleTap: (Rect, Boolean) -> Unit = { anchor, centered ->
        if (gatewayPickerState.isPresented) {
            gatewayPickerState.dismiss()
            handleGatewayPickerScrimDismiss(true)
        } else {
            var suppressedForRapidStreak = false
            if (!showEasterEgg) {
                val now = System.currentTimeMillis()
                val elapsed = now - lastEasterEggTapTime
                val inRapidStreak = (easterEggTapCount == 2 && elapsed <= 550L) ||
                    (easterEggTapCount >= 3 && elapsed <= 1500L)
                if (inRapidStreak) {
                    suppressedForRapidStreak = true
                    easterEggTapCount++
                    lastEasterEggTapTime = now
                    if (easterEggTapCount >= 10) {
                        resetEasterEggTapStreak()
                        haptic.success()
                        showEasterEgg = true
                    } else {
                        haptic.light()
                    }
                } else {
                    easterEggTapCount = 1
                    lastEasterEggTapTime = now
                }
            }
            if (!suppressedForRapidStreak) {
                haptic.light()
                refreshGatewaySummariesForPicker()
                gatewayPickerState.openInteractive(anchor, centered = centered)
            }
        }
    }

    val density = LocalDensity.current
    val handleCollapsedTitleTap: () -> Unit = {
        if (hasMultipleGateways && !isDemoMode && viewModel.prefs.isPaired()) {
            val anchor = if (inlineTitleBounds != Rect.Zero) {
                inlineTitleBounds
            } else {
                val cx = gatewayPickerState.containerSize.width / 2f
                val topPx = with(density) { 52.dp.toPx() }
                Rect(cx - 80f, topPx - 32f, cx + 80f, topPx)
            }
            handleMultiHostTitleTap(anchor, true)
        } else {
            handleEasterEggTap()
        }
    }

    val handleLargeTitleTap: () -> Unit = {
        if (hasMultipleGateways && !isDemoMode && viewModel.prefs.isPaired()) {
            val anchor = if (largeTitleBounds != Rect.Zero) {
                largeTitleBounds
            } else {
                val leftPx = with(density) { 16.dp.toPx() }
                val topPx = with(density) { 104.dp.toPx() }
                val widthPx = with(density) { 220.dp.toPx() }
                val heightPx = with(density) { 42.dp.toPx() }
                Rect(leftPx, topPx, leftPx + widthPx, topPx + heightPx)
            }
            handleMultiHostTitleTap(anchor, false)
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
        showDemoSetupSheet ||
        showExitDemoAlert ||
        showBackgroundTasksSheet ||
        showMarkAllReadConfirmation ||
        activeGlobalPluginEntrypoint != null ||
        unavailablePluginPrompt != null ||
        rebindPluginSlotIsRight != null ||
        showEasterEgg ||
        gatewayPickerState.isPresented ||
        renamingItem != null ||
        deletingItem != null ||
        pinningItem != null ||
        archivingItem != null ||
        longPressedItem != null ||
        longPressedFolderSection != null
    val keyboardCoordinator = com.antigravity.mobile.ui.util.LocalHardwareKeyboardCoordinator.current
    val latestHomeBlocking by rememberUpdatedState(
        hasBlockingHomeOverlay || quickNewChatPickerState.isPresented || showArchivedModal
    )
    val latestShowWorkspaceDrawerForEsc by rememberUpdatedState(showWorkspaceDrawer)
    val latestIsSearchFocusedForEsc by rememberUpdatedState(isSearchFieldFocused)
    val latestSearchQueryForEsc by rememberUpdatedState(searchQuery)
    val latestCompactSearchExpandedForEsc by rememberUpdatedState(isCompactSearchExpanded)
    DisposableEffect(keyboardCoordinator) {
        if (keyboardCoordinator == null) {
            onDispose {}
        } else {
            val blockingProvider: () -> Boolean = { latestHomeBlocking }
            val escapeHandler: () -> Boolean = {
                when {
                    gatewayPickerState.isPresented -> {
                        gatewayPickerState.dismiss()
                        true
                    }
                    quickNewChatPickerState.isPresented -> {
                        quickNewChatPickerState.dismiss()
                        true
                    }
                    latestShowWorkspaceDrawerForEsc -> {
                        showWorkspaceDrawer = false
                        true
                    }
                    latestIsSearchFocusedForEsc || latestCompactSearchExpandedForEsc -> {
                        if (latestSearchQueryForEsc.isNotEmpty()) {
                            swipeCoordinator.closeAll()
                            viewModel.onSearchQueryChanged("")
                        } else {
                            homeFocusManager.clearFocus()
                            isCompactSearchExpanded = false
                        }
                        true
                    }
                    else -> false
                }
            }
            keyboardCoordinator.homeOverlayBlockingProvider = blockingProvider
            keyboardCoordinator.homeEscapeHandler = escapeHandler
            onDispose {
                if (keyboardCoordinator.homeOverlayBlockingProvider === blockingProvider) {
                    keyboardCoordinator.homeOverlayBlockingProvider = null
                }
                if (keyboardCoordinator.homeEscapeHandler === escapeHandler) {
                    keyboardCoordinator.homeEscapeHandler = null
                }
            }
        }
    }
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
        cardIconWorkspaceFilterEnabled,
        firstCardWorkspaceIconBoundsInRoot.width > 0f
    ) {
        if (hasBlockingHomeOverlay || !cardIconWorkspaceFilterEnabled || searchQuery.isNotEmpty() || selectedWorkspaceFilter != null) {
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
            showDemoSetupSheet = false
            showExitDemoAlert = false
            showBackgroundTasksSheet = false
            showMarkAllReadConfirmation = false
            pendingMarkAllReadItems = emptyList()
            activeGlobalPluginEntrypoint = null
            unavailablePluginPrompt = null
            rebindPluginSlotIsRight = null
            isCompactSearchExpanded = false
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
            showDemoSetupSheet = false
            showExitDemoAlert = false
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
    LaunchedEffect(openArchivedRequested) {
        if (openArchivedRequested) {
            onConsumeOpenArchived()
            dismissHomeDiscoveryTooltips()
            gatewayPickerState.dismiss()
            showSettingsSheet = false
            showWorkspaceDrawer = false
            showArchivedModal = true
        }
    }

    val colors = AntigravityTheme.colors
    val homeIconColor = homeIconTheme.resolveColor(colors)
    val isRefreshing by viewModel.isRefreshing.collectAsStateWithLifecycle()

    LaunchedEffect(homeBottomCenter) {
        if (homeBottomCenter == HomeBottomCenterItem.SEARCH_BAR) {
            isCompactSearchExpanded = false
        }
    }

    val openHomePanelTab: (McpSkillsTab) -> Unit = { tab ->
        dismissHomeDiscoveryTooltips()
        swipeCoordinator.closeAll()
        mcpSkillsInitialTab = tab
        showBackgroundTasksSheet = true
    }

    val launchCustomPluginTarget: (HomeBottomPluginTarget, Boolean) -> Unit = { target, isRightSlot ->
        dismissHomeDiscoveryTooltips()
        swipeCoordinator.closeAll()
        val store = viewModel.pluginUIEntrypointStore
        val isAvail = store.isTargetAvailable(target.id)
        val liveEntrypoint = store.findGlobalEntrypoint(target.id)
            ?: if (!pluginEntrypointsHasLoaded) target.toFallbackEntrypointItem() else null
        if (isAvail && liveEntrypoint != null) {
            activeGlobalPluginEntrypoint = liveEntrypoint
        } else {
            unavailablePluginPrompt = target to isRightSlot
        }
    }

    val markablePendingUnreadItems = remember(uiState, selectedWorkspaceFilter, statusFilterCounts) {
        viewModel.markablePendingUnreadConversations()
    }

    val performMarkAllUnreadAsRead: (List<ConversationItem>) -> Unit = { items ->
        if (items.isNotEmpty()) {
            p3Scope.launch {
                val failedCount = viewModel.markAllPendingUnreadAsRead(items)
                if (failedCount > 0) {
                    haptic.heavy()
                    copyToastIsWarning = true
                    copyToastMessage = "部分会话未读状态同步失败，请稍后重试".loc
                    copyToastToken++
                }
            }
        }
    }

    val requestMarkAllUnreadAsRead: () -> Unit = {
        val items = markablePendingUnreadItems
        if (!isMarkingAllRead && items.isNotEmpty()) {
            haptic.medium()
            if (ConversationBatchReadPolicy.requiresConfirmation(items.size)) {
                pendingMarkAllReadItems = items
                showMarkAllReadConfirmation = true
            } else {
                performMarkAllUnreadAsRead(items)
            }
        }
    }

    val resolvedQuickNewChatProjects = remember(cachedAndLoadedProjects, quickNewChatTargetVersion) {
        if (cachedAndLoadedProjects.isNotEmpty()) {
            cachedAndLoadedProjects
        } else {
            viewModel.prefs.cachedProjectsJson?.let { raw ->
                runCatching {
                    com.antigravity.mobile.data.service.JsonConfig.instance.decodeFromString<List<ProjectItem>>(raw)
                }.getOrNull()
            }.orEmpty()
        }
    }
    val openQuickNewChatTarget: (ProjectItem) -> Unit = { target ->
        viewModel.prefs.recordLastUsedQuickNewWorkspace(target)
        val draftSession = viewModel.createLocalDraftSession(target)
        val title = if (target.isPureChat) {
            if (target.isCloud) "云端对话".loc else "新对话".loc
        } else {
            target.displayName
        }
        onSelectConversation(
            draftSession.id,
            title,
            true,
            false,
            com.antigravity.mobile.data.model.ConversationStatus.IDLE,
            null
        )
    }
    val handleQuickNewChatPickerOption: (QuickNewChatPickerOption) -> Unit = { option ->
        when (val act = option.action) {
            is QuickNewChatPickerAction.Project -> openQuickNewChatTarget(act.project)
            QuickNewChatPickerAction.PureChat -> openQuickNewChatTarget(ProjectItem.PURE_CHAT)
            QuickNewChatPickerAction.OpenAllPicker -> {
                viewModel.loadProjects()
                showNewConvSheet = true
            }
        }
    }
    val buildQuickNewChatOptionsForHome: () -> List<QuickNewChatPickerOption> = {
        val sectionKeys = (if (allWorkspaceSections.isNotEmpty()) allWorkspaceSections else workspaceSections)
            .filter { !it.isPureChat }
            .map { Triple(it.projectId, it.workspaceUri, it.workspaceName) }
        buildQuickNewChatPickerOptions(
            projects = resolvedQuickNewChatProjects,
            sectionWorkspaceKeys = sectionKeys,
            prefs = viewModel.prefs,
            colors = colors
        )
    }
    val handleQuickNewChatDefaultTap: () -> Unit = {
        dismissHomeDiscoveryTooltips()
        swipeCoordinator.closeAll()
        val target = viewModel.prefs.resolveQuickNewChatProject(resolvedQuickNewChatProjects)
        if (target != null) {
            openQuickNewChatTarget(target)
        } else {
            viewModel.loadProjects()
            showNewConvSheet = true
        }
    }
    val quickNewChatTargetNameSummary = remember(resolvedQuickNewChatProjects, quickNewChatTargetVersion) {
        viewModel.prefs.quickNewChatTargetSummary(resolvedQuickNewChatProjects)
    }
    val quickNewChatCapsuleSubtitle = remember(resolvedQuickNewChatProjects, quickNewChatTargetVersion) {
        viewModel.prefs.quickNewChatBottomSubtitle(resolvedQuickNewChatProjects)
    }
    val pullRefreshState = rememberPullToRefreshState()
    var refreshTriggerToken by remember { mutableIntStateOf(0) }
    val internalListState = rememberLazyListState()
    val listState = externalListState ?: internalListState
    val coroutineScope = rememberCoroutineScope()
    var previousSearchQuery by rememberSaveable { mutableStateOf(searchQuery) }
    var previousFilterKey by rememberSaveable { mutableStateOf(selectedWorkspaceFilter?.let { when { it.isPureChat -> "__chat__"; it.isStarred -> "__starred__"; it.isArchived -> "__archived__"; else -> "ws:${it.displayName}" } }) }

    // 仅在搜索词真正发生变化时回到顶部，避免从详情页返回重建组合后把已恢复的列表滚动位置重置回 0
    LaunchedEffect(searchQuery) {
        swipeCoordinator.closeAll()
        if (searchQuery != previousSearchQuery) {
            previousSearchQuery = searchQuery
            if (listState.firstVisibleItemIndex > 0 || listState.firstVisibleItemScrollOffset > 0) {
                listState.scrollToItem(0)
            }
        }
    }

    LaunchedEffect(selectedWorkspaceFilter) {
        swipeCoordinator.closeAll()
        val currentKey = selectedWorkspaceFilter?.let { when { it.isPureChat -> "__chat__"; it.isStarred -> "__starred__"; it.isArchived -> "__archived__"; else -> "ws:${it.displayName}" } }
        if (currentKey != previousFilterKey) {
            previousFilterKey = currentKey
            if (listState.firstVisibleItemIndex > 0 || listState.firstVisibleItemScrollOffset > 0) {
                listState.scrollToItem(0)
            }
        }
    }

    LaunchedEffect(uiState) {
        swipeCoordinator.closeAll()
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
        swipeCoordinator.closeAll()
        showWorkspaceDrawer = false
        haptic.light()
        val project = viewModel.resolveProjectForSection(section)
        viewModel.prefs.recordLastUsedQuickNewWorkspace(project)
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
        swipeCoordinator.closeAll()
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
            isCompactSearchExpanded = false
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
    val listItemHeightCache = remember { FloatArray(3) }
    val listScrollOffsetPxProvider: () -> Float = remember(listState, density) {
        {
            val visible = listState.layoutInfo.visibleItemsInfo
            for (info in visible) {
                val idx = info.index
                if (idx in 0..2 && info.size > 0) {
                    listItemHeightCache[idx] = info.size.toFloat()
                }
            }
            val fallbackItemPx = with(density) { 64.dp.toPx() }
            val h0 = if (listItemHeightCache[0] > 0f) listItemHeightCache[0] else with(density) { 52.dp.toPx() }
            val h1 = if (listItemHeightCache[1] > 0f) listItemHeightCache[1] else fallbackItemPx
            val h2 = if (listItemHeightCache[2] > 0f) listItemHeightCache[2] else fallbackItemPx
            when (val idx = listState.firstVisibleItemIndex) {
                0 -> listState.firstVisibleItemScrollOffset.toFloat()
                1 -> h0 + listState.firstVisibleItemScrollOffset.toFloat()
                2 -> h0 + h1 + listState.firstVisibleItemScrollOffset.toFloat()
                else -> h0 + h1 + h2 + (idx - 2).coerceAtLeast(1) * fallbackItemPx +
                    listState.firstVisibleItemScrollOffset.toFloat()
            }
        }
    }

    Box(
        modifier = modifier
            .fillMaxSize()
            .background(colors.background)
            .onSizeChanged { gatewayPickerState.containerSize = it }
            .onGloballyPositioned { quickNewChatPickerState.containerRectInRoot = it.boundsInRoot() }
    ) {
        // Content Area with Antigravity M PullToRefresh and Bottom Floating Search Bar
        AntigravityPullToRefreshBox(
            isRefreshing = isRefreshing,
            onRefresh = {
                refreshTriggerToken++
                viewModel.refresh()
            },
            state = pullRefreshState,
            refreshTriggerToken = refreshTriggerToken,
            topBarHeight = topBarHeight,
            isDark = colors.isDark,
            listScrollOffsetPxProvider = listScrollOffsetPxProvider,
            modifier = Modifier.fillMaxSize(),
            topBarOverlay = {
                // 2. Sticky iOS-Style Top Bar (Header) — hosted below the Rainbow M canvas so
                // scrolled list cards hide cleanly behind the Top Bar while the lifting brand M
                // floats freely upward without getting sliced off by the Top Bar's opaque background.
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
                                role = Role.Button,
                                onLongClickLabel = "导出诊断报告 (.md)".loc,
                                onClick = {
                                    dismissHomeDiscoveryTooltips()
                                    swipeCoordinator.closeAll()
                                    openSettings(false, null)
                                },
                                onLongClick = {
                                    dismissHomeDiscoveryTooltips()
                                    swipeCoordinator.closeAll()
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
                                tint = homeIconColor,
                                modifier = Modifier.size(20.dp)
                            )
                        }
                        AppUpdateBadgeDot(
                            modifier = Modifier.align(Alignment.TopEnd)
                        )
                    }

                    if (cardIconWorkspaceFilterEnabled && showWorkspaceFilterTip && firstCardWorkspaceIconBoundsInRoot.width > 0f && firstCardWorkspaceIconBoundsInRoot.top > 120f) {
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
                                text = resolvedHomeLargeTitle,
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
                                role = Role.Button,
                                onLongClickLabel = "新对话 · 不关联任何工作区".loc,
                                onClick = {
                                    swipeCoordinator.closeAll()
                                    val activeFilter = selectedWorkspaceFilter
                                    val directProject = activeFilter?.let { viewModel.resolveProjectForFilter(it) }
                                    if (directProject != null) {
                                        haptic.light()
                                        viewModel.prefs.recordLastUsedQuickNewWorkspace(directProject)
                                        val draftSession = viewModel.createLocalDraftSession(directProject)
                                        val title = if (directProject.isPureChat) "新对话".loc else directProject.displayName
                                        onSelectConversation(draftSession.id, title, true, false, com.antigravity.mobile.data.model.ConversationStatus.IDLE, null)
                                    } else {
                                        viewModel.loadProjects()
                                        showNewConvSheet = true
                                    }
                                },
                                onLongClick = {
                                    swipeCoordinator.closeAll()
                                    haptic.medium()
                                    viewModel.prefs.recordLastUsedQuickNewWorkspace(ProjectItem.PURE_CHAT)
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
                                tint = homeIconColor,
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
                                swipeCoordinator.closeAll()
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
                                swipeCoordinator.closeAll()
                                haptic.light()
                                viewModel.toggleWorkspaceFilter(item)
                            },
                            onSelectWorkspaceFilter = { filter ->
                                dismissHomeDiscoveryTooltips()
                                com.antigravity.mobile.data.service.DiscoveryTooltipManager.markWorkspaceFilterTipSeen(screenContext)
                                swipeCoordinator.closeAll()
                                haptic.light()
                                if (filter == WorkspaceFilter.Archived) {
                                    showArchivedModal = true
                                } else {
                                    viewModel.selectWorkspaceFilter(filter)
                                }
                            },
                            onClearWorkspaceFilter = {
                                dismissHomeDiscoveryTooltips()
                                swipeCoordinator.closeAll()
                                haptic.light()
                                viewModel.clearWorkspaceFilter()
                            },
                            conversationSortOrder = conversationSortOrder,
                            onSelectSortOrder = selectConversationSortOrder,
                            groupConversationsByWorkspace = groupConversationsByWorkspace,
                            onToggleGrouping = {
                                dismissHomeDiscoveryTooltips()
                                swipeCoordinator.closeAll()
                                haptic.light()
                                val nextGrouped = !groupConversationsByWorkspace
                                if (nextGrouped && selectedWorkspaceFilter != null && selectedWorkspaceFilter != WorkspaceFilter.Archived) {
                                    viewModel.clearWorkspaceFilter()
                                }
                                viewModel.prefs.groupConversationsByWorkspace = nextGrouped
                            },
                            conversationGroupBy = conversationGroupBy,
                            sortProjectFoldersByRecentActivity = sortProjectFoldersByRecentActivity,
                            onSelectGroupBy = { mode ->
                                dismissHomeDiscoveryTooltips()
                                swipeCoordinator.closeAll()
                                haptic.light()
                                if (mode != com.antigravity.mobile.data.service.ConversationGroupBy.NONE &&
                                    selectedWorkspaceFilter != null &&
                                    selectedWorkspaceFilter != WorkspaceFilter.Archived
                                ) {
                                    viewModel.clearWorkspaceFilter()
                                }
                                viewModel.prefs.conversationGroupBy = mode
                            },
                            onToggleSortProjectsByRecentActivity = {
                                dismissHomeDiscoveryTooltips()
                                swipeCoordinator.closeAll()
                                haptic.light()
                                viewModel.prefs.sortProjectFoldersByRecentActivity = !sortProjectFoldersByRecentActivity
                            },
                            showHomeStatusFilterBar = showHomeStatusFilterBar,
                            showConversationBranchBadge = showConversationBranchBadge,
                            cardIconWorkspaceFilterEnabled = cardIconWorkspaceFilterEnabled,
                            showActiveHostAsHomeTitle = showActiveHostAsHomeTitle,
                            onToggleShowActiveHostAsHomeTitle = {
                                dismissHomeDiscoveryTooltips()
                                swipeCoordinator.closeAll()
                                haptic.light()
                                viewModel.prefs.showActiveHostAsHomeTitle = !showActiveHostAsHomeTitle
                            },
                            onToggleWeeklyPaceCursor = {
                                dismissHomeDiscoveryTooltips()
                                swipeCoordinator.closeAll()
                                haptic.light()
                                viewModel.prefs.weeklyPaceCursorEnabled = !viewModel.prefs.weeklyPaceCursorEnabled
                            },
                            selectedStatusFilter = selectedStatusFilter,
                            statusFilterCounts = statusFilterCounts,
                            markablePendingUnreadCount = markablePendingUnreadItems.size,
                            isMarkingAllRead = isMarkingAllRead,
                            onRequestMarkAllPendingRead = requestMarkAllUnreadAsRead,
                            onSelectStatusFilter = { filter ->
                                dismissHomeDiscoveryTooltips()
                                swipeCoordinator.closeAll()
                                haptic.light()
                                viewModel.selectStatusFilter(filter)
                            },
                            onClearStatusFilter = {
                                swipeCoordinator.closeAll()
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
                                swipeCoordinator.closeAll()
                                haptic.light()
                                showWorkspaceDrawer = true
                            },
                            onToggleAllFoldersCollapse = { sections ->
                                swipeCoordinator.closeAll()
                                haptic.light()
                                viewModel.toggleAllFoldersCollapse(sections)
                            },
                            onToggleFolderCollapse = { folderId ->
                                swipeCoordinator.closeAll()
                                haptic.light()
                                viewModel.toggleFolderCollapse(folderId)
                            },
                            onLongPressFolder = { section ->
                                swipeCoordinator.closeAll()
                                haptic.longPress()
                                longPressedFolderSection = section
                            },
                            onNewConversationInFolder = startNewConversationInSection,
                            onToggleFolderOverflow = { folderId ->
                                swipeCoordinator.closeAll()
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
                            contentResults = if (contentResults.isEmpty()) {
                                emptyList()
                            } else {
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
                            onLargeTitleTap = handleLargeTitleTap,
                            gatewayPickerState = gatewayPickerState,
                            largeTitleBoundsProvider = { largeTitleBounds },
                            onLargeTitleBoundsChanged = { largeTitleBounds = it },
                            gatewayProfilesProvider = { gatewayProfiles },
                            onLargeTitleHorizontalDragOffsetChanged = { largeTitleDragOffsetPx = it },
                            onHorizontalCycleGateway = handleHorizontalCycleGateway,
                            onHeroLongPressOpened = handleHeroLongPressOpened,
                            onSelectGatewayProfile = handleSelectGatewayProfile,
                            onAddGateway = onAddGateway,
                            isDemoMode = isDemoMode,
                            onDemoConnectScan = onDirectScan,
                            onDemoOpenSetupGuide = { showDemoSetupSheet = true },
                            onDemoManualPair = onManualPair,
                            onDemoExit = { showExitDemoAlert = true },
                            onQuotaTap = {
                                swipeCoordinator.closeAll()
                                showQuotaSheet = true
                                viewModel.loadQuotas()
                            },
                            onBackgroundTasksTap = {
                                openHomePanelTab(McpSkillsTab.TASKS)
                            },
                            onRefresh = { viewModel.loadConversations() },
                            hasDraftFor = { id ->
                                // Read draftSyncRevision so Compose recomposes [Draft] badges on remote sync updates.
                                if (draftSyncRevision >= 0L) viewModel.prefs.hasDraft(id) else viewModel.prefs.hasDraft(id)
                            },
                            onSelect = onSelectConversation,
                            onRename = { item ->
                                swipeCoordinator.closeAll()
                                if (!item.isDraft) {
                                    longPressedItem = item
                                }
                            },
                            onDelete = { item ->
                                swipeCoordinator.closeAll()
                                deletingItem = item
                            },
                            onPin = { item ->
                                swipeCoordinator.closeAll()
                                if (!item.isSideQuestion) {
                                    pinningItem = item
                                }
                            },
                            onArchive = { item ->
                                swipeCoordinator.closeAll()
                                if (!item.isDraft && !item.isSideQuestion) {
                                    archivingItem = item
                                }
                            },
                            swipeCoordinator = swipeCoordinator
                        )
                    }
                }
            }


            // Mutually-exclusive distance-faded Scroll-to-Top / Scroll-to-Bottom floating button (PromptJumpStepper language)
            if (uiState is ConversationListUiState.Success && searchQuery.isBlank() && !hasBlockingHomeOverlay) {
                ListEdgeJumpFloatingButton(
                    listState = listState,
                    homeIconTheme = homeIconTheme
                )
            }

            // M3: Customizable 3-Slot Floating Home Bottom Bar (shared by Phone & Tablet Split Sidebar)
            val searchFocusRequester = remember { FocusRequester() }
            var searchFieldValue by remember { mutableStateOf(TextFieldValue(searchQuery, selection = TextRange(searchQuery.length))) }
            var wasHomeSearchComposing by remember { mutableStateOf(false) }
            var lastHomeSearchCompEndMs by remember { mutableLongStateOf(0L) }
            LaunchedEffect(searchQuery) {
                if (searchFieldValue.text != searchQuery) {
                    searchFieldValue = TextFieldValue(searchQuery, selection = TextRange(searchQuery.length))
                    wasHomeSearchComposing = false
                }
            }
            LaunchedEffect(focusSearchSignal) {
                if (focusSearchSignal > 0) {
                    if (homeBottomCenter == HomeBottomCenterItem.NEW_CHAT) {
                        isCompactSearchExpanded = true
                    }
                    runCatching { searchFocusRequester.requestFocus() }
                }
            }
            val searchBarInsets = if (isInSplitLayout && !isSearchFieldFocused && !isCompactSearchExpanded) {
                WindowInsets.navigationBars
            } else {
                WindowInsets.navigationBars.union(WindowInsets.ime)
            }
            val searchPlaceholderText = selectedWorkspaceFilter?.let {
                "在「%s」中搜索...".loc(it.displayName)
            } ?: "搜索会话或工作区...".loc
            HomeBottom3SlotBar(
                slots = homeBottomSlots,
                homeIconTheme = homeIconTheme,
                isInSplitLayout = isInSplitLayout,
                searchQuery = searchQuery,
                searchFieldValue = searchFieldValue,
                searchPlaceholder = searchPlaceholderText,
                searchFocusRequester = searchFocusRequester,
                isCompactSearchExpanded = isCompactSearchExpanded,
                onSearchFieldValueChange = { next ->
                    val nowComposing = next.composition != null
                    if (wasHomeSearchComposing && !nowComposing) {
                        lastHomeSearchCompEndMs = android.os.SystemClock.uptimeMillis()
                    }
                    wasHomeSearchComposing = nowComposing
                    searchFieldValue = next
                    if (next.text != searchQuery) {
                        swipeCoordinator.closeAll()
                        viewModel.onSearchQueryChanged(next.text)
                    }
                },
                onSearchFocusChanged = { focused ->
                    isSearchFieldFocused = focused
                },
                onSearchEscape = {
                    val nowUptime = android.os.SystemClock.uptimeMillis()
                    if (com.antigravity.mobile.data.service.ChatKeyboardShortcutPolicy.isComposingOrRecentlyEnded(
                            isComposing = searchFieldValue.composition != null,
                            nowUptimeMs = nowUptime,
                            lastCompositionEndUptimeMs = lastHomeSearchCompEndMs
                        )
                    ) {
                        false
                    } else {
                        if (searchQuery.isNotEmpty()) {
                            swipeCoordinator.closeAll()
                            viewModel.onSearchQueryChanged("")
                        } else {
                            homeFocusManager.clearFocus()
                            isCompactSearchExpanded = false
                        }
                        true
                    }
                },
                onClearSearch = {
                    swipeCoordinator.closeAll()
                    viewModel.onSearchQueryChanged("")
                },
                onExpandCompactSearch = {
                    dismissHomeDiscoveryTooltips()
                    swipeCoordinator.closeAll()
                    isCompactSearchExpanded = true
                },
                onDismissCompactSearch = {
                    swipeCoordinator.closeAll()
                    if (searchQuery.isNotEmpty()) {
                        viewModel.onSearchQueryChanged("")
                    }
                    homeFocusManager.clearFocus()
                    isCompactSearchExpanded = false
                },
                newChatTargetSubtitle = quickNewChatCapsuleSubtitle,
                newChatAccessibilityTargetName = quickNewChatTargetNameSummary,
                quickNewChatPickerState = quickNewChatPickerState,
                buildQuickNewChatOptions = buildQuickNewChatOptionsForHome,
                onTapNewChatDefault = handleQuickNewChatDefaultTap,
                onSelectQuickNewChatOption = handleQuickNewChatPickerOption,
                showActiveHostAsHomeTitle = showActiveHostAsHomeTitle,
                weeklyPaceCursorEnabled = weeklyPaceCursorEnabled,
                groupConversationsByWorkspace = groupConversationsByWorkspace,
                conversationGroupBy = conversationGroupBy,
                showHomeStatusFilterBar = showHomeStatusFilterBar,
                showConversationBranchBadge = showConversationBranchBadge,
                cardIconWorkspaceFilterEnabled = cardIconWorkspaceFilterEnabled,
                archivedCount = archivedCount,
                onToggleShowActiveHostAsHomeTitle = {
                    dismissHomeDiscoveryTooltips()
                    swipeCoordinator.closeAll()
                    haptic.light()
                    viewModel.prefs.showActiveHostAsHomeTitle = !showActiveHostAsHomeTitle
                },
                onToggleWeeklyPaceCursor = {
                    dismissHomeDiscoveryTooltips()
                    swipeCoordinator.closeAll()
                    haptic.light()
                    viewModel.prefs.weeklyPaceCursorEnabled = !weeklyPaceCursorEnabled
                },
                onToggleGrouping = {
                    dismissHomeDiscoveryTooltips()
                    swipeCoordinator.closeAll()
                    haptic.light()
                    val nextGrouped = !groupConversationsByWorkspace
                    if (nextGrouped && selectedWorkspaceFilter != null && selectedWorkspaceFilter != WorkspaceFilter.Archived) {
                        viewModel.clearWorkspaceFilter()
                    }
                    viewModel.prefs.groupConversationsByWorkspace = nextGrouped
                },
                onToggleStatusFilterBar = {
                    dismissHomeDiscoveryTooltips()
                    swipeCoordinator.closeAll()
                    haptic.light()
                    viewModel.prefs.showHomeStatusFilterBar = !showHomeStatusFilterBar
                },
                onToggleBranchBadge = {
                    dismissHomeDiscoveryTooltips()
                    swipeCoordinator.closeAll()
                    haptic.light()
                    viewModel.prefs.showConversationBranchBadge = !showConversationBranchBadge
                },
                onToggleCardIconWorkspaceFilter = {
                    dismissHomeDiscoveryTooltips()
                    swipeCoordinator.closeAll()
                    haptic.light()
                    viewModel.prefs.cardIconWorkspaceFilterEnabled = !cardIconWorkspaceFilterEnabled
                },
                onOpenArchived = {
                    dismissHomeDiscoveryTooltips()
                    swipeCoordinator.closeAll()
                    haptic.light()
                    showArchivedModal = true
                },
                globalPluginEntrypoints = globalPluginEntrypoints,
                isPluginTargetAvailable = { targetId ->
                    if (!pluginEntrypointsHasLoaded) {
                        targetId.isNotBlank()
                    } else {
                        viewModel.pluginUIEntrypointStore.isTargetAvailable(targetId)
                    }
                },
                onOpenHomePanelTab = openHomePanelTab,
                onLaunchCustomPlugin = launchCustomPluginTarget,
                onRebindPluginSlot = { isRightSlot ->
                    dismissHomeDiscoveryTooltips()
                    swipeCoordinator.closeAll()
                    rebindPluginSlotIsRight = isRightSlot
                },
                pendingActionCount = statusFilterCounts.needsAction,
                markablePendingUnreadCount = markablePendingUnreadItems.size,
                onOpenNotificationQuickAction = {
                    dismissHomeDiscoveryTooltips()
                    swipeCoordinator.closeAll()
                    if (!showHomeStatusFilterBar) {
                        viewModel.prefs.showHomeStatusFilterBar = true
                    }
                    val nextFilter = if (selectedStatusFilter == StatusQuickFilter.NEEDS_ACTION) {
                        StatusQuickFilter.ALL
                    } else {
                        StatusQuickFilter.NEEDS_ACTION
                    }
                    viewModel.selectStatusFilter(nextFilter)
                },
                onRequestMarkAllPendingRead = requestMarkAllUnreadAsRead,
                linkSnapshot = linkSnapshot,
                isDemoMode = isDemoMode,
                isPaired = viewModel.prefs.isPaired(),
                gatewayProfiles = gatewayProfiles,
                activeGatewayId = activeGatewayId,
                onSelectGatewayProfile = handleSelectGatewayProfile,
                onOpenHostQuickPicker = { anchor ->
                    dismissHomeDiscoveryTooltips()
                    refreshGatewaySummariesForPicker()
                    gatewayPickerState.openInteractive(anchor, centered = false)
                },
                onOpenSettings = {
                    dismissHomeDiscoveryTooltips()
                    swipeCoordinator.closeAll()
                    openSettings(false, null)
                },
                modifier = Modifier
                    .align(Alignment.BottomCenter)
                    .windowInsetsPadding(searchBarInsets)
                    .padding(horizontal = if (isInSplitLayout) 14.dp else 20.dp, vertical = 14.dp)
            )
        }

        // 3. Hidden Hero Long-Press Multi-Gateway Switcher Overlay (mirrored to bottom model picker)
        GatewaySlidePickerOverlay(
            state = gatewayPickerState,
            profiles = gatewayProfiles,
            activeProfileId = activeGatewayId,
            summaries = gatewaySummaries,
            onSelectProfile = handleSelectGatewayProfile,
            onAddGateway = {
                resetEasterEggTapStreak()
                onAddGateway()
            },
            onRenameProfile = { profile ->
                resetEasterEggTapStreak()
                renamingGateway = profile
                renameGatewayText = profile.resolvedDisplayName
            },
            onRemoveProfile = { profile ->
                resetEasterEggTapStreak()
                removingGateway = profile
            },
            onScrimDismiss = handleGatewayPickerScrimDismiss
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
                        imageVector = if (copyToastIsWarning) Icons.Default.Warning else Icons.Default.CheckCircle,
                        contentDescription = null,
                        tint = if (copyToastIsWarning) colors.accentOrange else colors.accentGreen,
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

        // 5.5 Floating Quick New Chat (+) button & shared 0ms slide-up workspace picker (iOS #193/#301 parity)
        LaunchedEffect(hasBlockingHomeOverlay, showWorkspaceDrawer) {
            if ((hasBlockingHomeOverlay || showWorkspaceDrawer) && quickNewChatPickerState.isPresented) {
                quickNewChatPickerState.dismiss()
            }
        }
        if (showFloatingQuickNewChatButton && !hasBlockingHomeOverlay && !showWorkspaceDrawer) {
            FloatingQuickNewChatButton(
                pickerState = quickNewChatPickerState,
                verticalRatio = floatingQuickNewChatVerticalRatio,
                onLeadingEdge = floatingQuickNewChatOnLeadingEdge,
                accessibilityTargetName = quickNewChatTargetNameSummary,
                bottomAvoidanceDp = 96f,
                topAvoidanceDp = topBarHeight.value + 16f,
                onPositionCommitted = { nextRatio, snapLeading ->
                    viewModel.prefs.floatingQuickNewChatVerticalRatio = nextRatio
                    viewModel.prefs.floatingQuickNewChatOnLeadingEdge = snapLeading
                },
                buildOptions = buildQuickNewChatOptionsForHome,
                onTap = handleQuickNewChatDefaultTap,
                onSelectOption = handleQuickNewChatPickerOption,
                modifier = Modifier
                    .fillMaxSize()
                    .zIndex(510f)
            )
        }
        if (!hasBlockingHomeOverlay && !showWorkspaceDrawer) {
            QuickNewChatSlidePickerOverlay(
                state = quickNewChatPickerState,
                onSelect = handleQuickNewChatPickerOption
            )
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
                                    swipeCoordinator.closeAll()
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
                    onSaveOrchestratorExecutorModel = { id -> viewModel.saveOrchestratorExecutorModel(id) },
                    pluginUIEntrypointStore = viewModel.pluginUIEntrypointStore,
                    onOpenArchivedConversations = {
                        showSettingsSheet = false
                        openSettingsHostUpdates = false
                        openSettingsHostUpdatesProfileId = null
                        showArchivedModal = true
                    }
                )
            }
        }

        if (showDemoSetupSheet) {
            DesktopGatewaySetupBottomSheet(
                showAIPromptSection = true,
                onDismiss = { showDemoSetupSheet = false },
                onReadyToScan = {
                    showDemoSetupSheet = false
                    onDirectScan()
                }
            )
        }

        if (showExitDemoAlert) {
            AlertDialog(
                onDismissRequest = { showExitDemoAlert = false },
                containerColor = colors.surface,
                title = {
                    Text(
                        text = "确定退出演示模式？".loc,
                        color = colors.textPrimary,
                        fontWeight = FontWeight.SemiBold
                    )
                },
                text = {
                    Text(
                        text = "将退出演示模式并回到欢迎页，演示数据会被清除。".loc,
                        color = colors.textSecondary
                    )
                },
                confirmButton = {
                    TextButton(
                        onClick = {
                            showExitDemoAlert = false
                            onNavigateToPair()
                        }
                    ) {
                        Text(
                            text = "退出演示".loc,
                            color = colors.accentRed,
                            fontWeight = FontWeight.SemiBold
                        )
                    }
                },
                dismissButton = {
                    TextButton(onClick = { showExitDemoAlert = false }) {
                        Text(text = "取消".loc, color = colors.textSecondary)
                    }
                }
            )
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
                        Column(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.spacedBy(2.dp)
                        ) {
                            TextButton(
                                onClick = {
                                    com.antigravity.mobile.data.service.GatewayVersionGuard.snooze24Hours(screenContext)
                                },
                                modifier = Modifier.fillMaxWidth(),
                                contentPadding = PaddingValues(horizontal = 8.dp, vertical = 6.dp)
                            ) {
                                Text(
                                    text = "稍后再说（24小时后提醒）".loc,
                                    fontSize = 13.sp,
                                    color = colors.textSecondary,
                                    textAlign = androidx.compose.ui.text.style.TextAlign.Center
                                )
                            }
                            TextButton(
                                onClick = {
                                    com.antigravity.mobile.data.service.GatewayVersionGuard.muteCurrentMismatch(screenContext)
                                },
                                modifier = Modifier.fillMaxWidth(),
                                contentPadding = PaddingValues(horizontal = 8.dp, vertical = 4.dp)
                            ) {
                                Text(
                                    text = "此版本不再提醒".loc,
                                    fontSize = 12.5.sp,
                                    color = colors.textMuted,
                                    textAlign = androidx.compose.ui.text.style.TextAlign.Center
                                )
                            }
                        }
                    }
                }
            )
        }
    }


    ConversationListModalHost(
        viewModel = viewModel,
        uiState = uiState,
        selectedWorkspaceFilter = selectedWorkspaceFilter,
        archivedCount = archivedCount,
        conversationSortOrder = conversationSortOrder,
        groupConversationsByWorkspace = groupConversationsByWorkspace,
        workspaceSections = workspaceSections,
        screenContext = screenContext,
        p3Scope = p3Scope,
        haptic = haptic,
        gwStore = gwStore,
        colors = colors,
        isRefreshing = isRefreshing,
        onSelectConversation = onSelectConversation,
        onNavigateToPair = onNavigateToPair,
        openSettings = openSettings,
        startNewConversationInSection = startNewConversationInSection,
        showQuotaSheetState = showQuotaSheetState,
        showBackgroundTasksSheetState = showBackgroundTasksSheetState,
        mcpSkillsInitialTabState = mcpSkillsInitialTabState,
        showNewConvSheetState = showNewConvSheetState,
        pendingMarkAllReadItemsState = pendingMarkAllReadItemsState,
        showMarkAllReadConfirmationState = showMarkAllReadConfirmationState,
        onConfirmMarkAllRead = performMarkAllUnreadAsRead,
        activeGlobalPluginEntrypointState = activeGlobalPluginEntrypointState,
        unavailablePluginPromptState = unavailablePluginPromptState,
        rebindPluginSlotIsRightState = rebindPluginSlotIsRightState,
        onOpenHomePanelTab = openHomePanelTab,
        hasMultipleGateways = hasMultipleGateways,
        longPressedFolderSectionState = longPressedFolderSectionState,
        showEasterEggState = showEasterEggState,
        renamingItemState = renamingItemState,
        renameTextState = renameTextState,
        deletingItemState = deletingItemState,
        pinningItemState = pinningItemState,
        archivingItemState = archivingItemState,
        movingProjectConversationState = movingProjectConversationState,
        archivingProjectTargetState = archivingProjectTargetState,
        longPressedItemState = longPressedItemState,
        showArchivedModalState = showArchivedModalState,
        editingAliasProjectState = editingAliasProjectState,
        aliasInputTextState = aliasInputTextState,
        copyToastMessageState = copyToastMessageState,
        copyToastTokenState = copyToastTokenState,
        renamingGatewayState = renamingGatewayState,
        renameGatewayTextState = renameGatewayTextState,
        removingGatewayState = removingGatewayState
    ).ConversationListModals()
}
