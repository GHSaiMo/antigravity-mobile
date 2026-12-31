package com.antigravity.mobile.ui.screen

import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.pulltorefresh.rememberPullToRefreshState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.antigravity.mobile.data.model.ConversationItem
import com.antigravity.mobile.data.model.ConversationStatus
import com.antigravity.mobile.data.service.ConversationBatchReadPolicy
import com.antigravity.mobile.ui.components.AntigravityPullToRefreshBox
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic
import com.antigravity.mobile.ui.viewmodel.ConversationListViewModel
import com.antigravity.mobile.ui.viewmodel.WorkspaceSection
import kotlinx.coroutines.launch

@OptIn(ExperimentalMaterial3Api::class, ExperimentalFoundationApi::class)
@Composable
fun ConversationListScreen(
    viewModel: ConversationListViewModel,
    onSelectConversation: (cascadeId: String, title: String, isNew: Boolean, isUnread: Boolean, status: ConversationStatus, lastModifiedTime: String?) -> Unit,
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
    val selectedWorkspaceFilter by viewModel.selectedWorkspaceFilter.collectAsStateWithLifecycle()
    val totalVisibleCount by viewModel.totalVisibleCount.collectAsStateWithLifecycle()
    val archivedCount by viewModel.archivedCount.collectAsStateWithLifecycle()
    val linkSnapshot by viewModel.linkSnapshot.collectAsStateWithLifecycle()
    val isMarkingAllRead by viewModel.isMarkingAllRead.collectAsStateWithLifecycle()
    val selectedStatusFilter by viewModel.selectedStatusFilter.collectAsStateWithLifecycle()
    val statusFilterCounts by viewModel.statusFilterCounts.collectAsStateWithLifecycle()
    val isGroupedByWorkspace by viewModel.isGroupedByWorkspace.collectAsStateWithLifecycle()
    val workspaceSections by viewModel.workspaceSections.collectAsStateWithLifecycle()
    val allWorkspaceSections by viewModel.allWorkspaceSections.collectAsStateWithLifecycle()
    val isRefreshing by viewModel.isRefreshing.collectAsStateWithLifecycle()

    val screenContext = LocalContext.current
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val p3Scope = rememberCoroutineScope()
    val transient = remember { ConversationListTransientState() }
    val prefsSnapshot = rememberConversationListPrefsSnapshot(viewModel.prefs)
    val gatewayHost = rememberHomeGatewayHostBindings(
        viewModel = viewModel,
        uiState = uiState,
        transient = transient,
        prefsSnapshot = prefsSnapshot,
        haptic = haptic
    )
    val quickNewChat = rememberHomeQuickNewChatBindings(
        viewModel = viewModel,
        transient = transient,
        workspaceSections = workspaceSections,
        allWorkspaceSections = allWorkspaceSections,
        colors = colors,
        onSelectConversation = onSelectConversation
    )

    val pullRefreshState = rememberPullToRefreshState()
    val internalListState = rememberLazyListState()
    val listState = externalListState ?: internalListState
    val scrollProviders = rememberConversationListScrollProviders(listState)
    val topBarHeight = WindowInsets.statusBars.asPaddingValues().calculateTopPadding() + 52.dp

    val openSettings: (Boolean, String?) -> Unit = { hostUpdates, profileId ->
        if (onOpenSettingsExternal != null) {
            onOpenSettingsExternal(hostUpdates, profileId)
        } else {
            transient.openSettingsHostUpdates = hostUpdates
            transient.openSettingsHostUpdatesProfileId = profileId
            transient.showSettingsSheet = true
        }
    }

    val selectConversationSortOrder: (String) -> Unit = { targetOrder ->
        transient.dismissHomeDiscoveryTooltips()
        if (viewModel.prefs.conversationSortOrder != targetOrder) {
            haptic.light()
            viewModel.prefs.conversationSortOrder = targetOrder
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
                    transient.copyToastIsWarning = true
                    transient.copyToastMessage = "部分会话未读状态同步失败，请稍后重试".loc
                    transient.copyToastToken++
                }
            }
        }
    }

    val requestMarkAllUnreadAsRead: () -> Unit = {
        val items = markablePendingUnreadItems
        if (!isMarkingAllRead && items.isNotEmpty()) {
            haptic.medium()
            if (ConversationBatchReadPolicy.requiresConfirmation(items.size)) {
                transient.pendingMarkAllReadItems = items
                transient.showMarkAllReadConfirmation = true
            } else {
                performMarkAllUnreadAsRead(items)
            }
        }
    }

    val startNewConversationInSection: (WorkspaceSection) -> Unit = { section ->
        transient.dismissHomeDiscoveryTooltips()
        transient.swipeCoordinator.closeAll()
        transient.showWorkspaceDrawer = false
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
            ConversationStatus.IDLE,
            null
        )
    }

    val jumpToWorkspaceFolder: (WorkspaceSection) -> Unit = { section ->
        transient.dismissHomeDiscoveryTooltips()
        transient.swipeCoordinator.closeAll()
        haptic.medium()
        if (selectedWorkspaceFilter != null) {
            viewModel.clearWorkspaceFilter()
        }
        if (!viewModel.prefs.groupConversationsByWorkspace) {
            viewModel.prefs.groupConversationsByWorkspace = true
        }
        viewModel.expandFolderIfCollapsed(section.folderId)
        transient.showWorkspaceDrawer = false
        transient.pendingScrollToFolderId = section.folderId
        transient.highlightedFolderId = section.folderId
    }

    ConversationListLifecycleEffects(
        viewModel = viewModel,
        uiState = uiState,
        searchQuery = searchQuery,
        selectedWorkspaceFilter = selectedWorkspaceFilter,
        cardIconWorkspaceFilterEnabled = prefsSnapshot.cardIconWorkspaceFilterEnabled,
        listState = listState,
        transient = transient,
        gwStore = gatewayHost.gwStore,
        activeGatewayId = gatewayHost.activeGatewayId,
        screenContext = screenContext,
        dismissModalsTrigger = dismissModalsTrigger,
        openQuotaRequested = openQuotaRequested,
        onConsumeOpenQuota = onConsumeOpenQuota,
        openNewWorkspaceRequested = openNewWorkspaceRequested,
        onConsumeOpenNewWorkspace = onConsumeOpenNewWorkspace,
        openArchivedRequested = openArchivedRequested,
        onConsumeOpenArchived = onConsumeOpenArchived
    )

    Box(
        modifier = modifier
            .fillMaxSize()
            .background(colors.background)
            .onSizeChanged { transient.gatewayPickerState.containerSize = it }
            .onGloballyPositioned { transient.quickNewChatPickerState.containerRectInRoot = it.boundsInRoot() }
    ) {
        AntigravityPullToRefreshBox(
            isRefreshing = isRefreshing,
            onRefresh = {
                transient.refreshTriggerToken++
                viewModel.refresh()
            },
            state = pullRefreshState,
            refreshTriggerToken = transient.refreshTriggerToken,
            topBarHeight = topBarHeight,
            isDark = colors.isDark,
            listScrollOffsetPxProvider = scrollProviders.listScrollOffsetPxProvider,
            modifier = Modifier.fillMaxSize(),
            topBarOverlay = {
                ConversationListTopBarOverlay(
                    viewModel = viewModel,
                    transient = transient,
                    prefsSnapshot = prefsSnapshot,
                    gatewayHost = gatewayHost,
                    scrollProviders = scrollProviders,
                    selectedWorkspaceFilter = selectedWorkspaceFilter,
                    screenContext = screenContext,
                    p3Scope = p3Scope,
                    haptic = haptic,
                    openSettings = openSettings,
                    onAddGateway = onAddGateway,
                    onSelectConversation = onSelectConversation
                )
            }
        ) {
            ConversationListMainBody(
                viewModel = viewModel,
                uiState = uiState,
                transient = transient,
                prefsSnapshot = prefsSnapshot,
                gatewayHost = gatewayHost,
                scrollProviders = scrollProviders,
                listState = listState,
                topBarHeight = topBarHeight,
                searchQuery = searchQuery,
                selectedWorkspaceFilter = selectedWorkspaceFilter,
                totalVisibleCount = totalVisibleCount,
                archivedCount = archivedCount,
                selectedStatusFilter = selectedStatusFilter,
                statusFilterCounts = statusFilterCounts,
                markablePendingUnreadCount = markablePendingUnreadItems.size,
                isMarkingAllRead = isMarkingAllRead,
                isGroupedByWorkspace = isGroupedByWorkspace,
                selectedConversationId = selectedConversationId,
                workspaceSections = workspaceSections,
                allWorkspaceSections = allWorkspaceSections,
                linkSnapshot = linkSnapshot,
                screenContext = screenContext,
                haptic = haptic,
                onNavigateToPair = onNavigateToPair,
                openSettings = openSettings,
                onSelectConversation = onSelectConversation,
                onSelectSideQuestionFromSearch = onSelectSideQuestionFromSearch,
                onAddGateway = onAddGateway,
                onDirectScan = onDirectScan,
                onManualPair = onManualPair,
                selectConversationSortOrder = selectConversationSortOrder,
                requestMarkAllUnreadAsRead = requestMarkAllUnreadAsRead,
                startNewConversationInSection = startNewConversationInSection
            )

            ConversationListBottomBarSection(
                viewModel = viewModel,
                uiState = uiState,
                transient = transient,
                prefsSnapshot = prefsSnapshot,
                gatewayHost = gatewayHost,
                quickNewChat = quickNewChat,
                listState = listState,
                isInSplitLayout = isInSplitLayout,
                focusSearchSignal = focusSearchSignal,
                searchQuery = searchQuery,
                selectedWorkspaceFilter = selectedWorkspaceFilter,
                archivedCount = archivedCount,
                selectedStatusFilter = selectedStatusFilter,
                statusFilterCounts = statusFilterCounts,
                markablePendingUnreadCount = markablePendingUnreadItems.size,
                linkSnapshot = linkSnapshot,
                haptic = haptic,
                openSettings = openSettings,
                requestMarkAllUnreadAsRead = requestMarkAllUnreadAsRead
            )
        }

        ConversationListOverlaysAndDialogs(
            viewModel = viewModel,
            uiState = uiState,
            transient = transient,
            prefsSnapshot = prefsSnapshot,
            gatewayHost = gatewayHost,
            quickNewChat = quickNewChat,
            listState = listState,
            topBarHeight = topBarHeight,
            searchQuery = searchQuery,
            selectedWorkspaceFilter = selectedWorkspaceFilter,
            totalVisibleCount = totalVisibleCount,
            selectedStatusFilter = selectedStatusFilter,
            isGroupedByWorkspace = isGroupedByWorkspace,
            workspaceSections = workspaceSections,
            allWorkspaceSections = allWorkspaceSections,
            linkSnapshot = linkSnapshot,
            screenContext = screenContext,
            coroutineScope = p3Scope,
            haptic = haptic,
            onSelectConversation = onSelectConversation,
            onNavigateToPair = onNavigateToPair,
            onAddGateway = onAddGateway,
            onDirectScan = onDirectScan,
            openSettings = openSettings,
            startNewConversationInSection = startNewConversationInSection,
            jumpToWorkspaceFolder = jumpToWorkspaceFolder
        )
    }

    ConversationListModalHost(
        viewModel = viewModel,
        uiState = uiState,
        selectedWorkspaceFilter = selectedWorkspaceFilter,
        archivedCount = archivedCount,
        conversationSortOrder = prefsSnapshot.conversationSortOrder,
        groupConversationsByWorkspace = prefsSnapshot.groupConversationsByWorkspace,
        workspaceSections = workspaceSections,
        screenContext = screenContext,
        p3Scope = p3Scope,
        haptic = haptic,
        gwStore = gatewayHost.gwStore,
        colors = colors,
        isRefreshing = isRefreshing,
        onSelectConversation = onSelectConversation,
        onNavigateToPair = onNavigateToPair,
        openSettings = openSettings,
        startNewConversationInSection = startNewConversationInSection,
        showQuotaSheetState = transient.showQuotaSheetState,
        showBackgroundTasksSheetState = transient.showBackgroundTasksSheetState,
        mcpSkillsInitialTabState = transient.mcpSkillsInitialTabState,
        showNewConvSheetState = transient.showNewConvSheetState,
        pendingMarkAllReadItemsState = transient.pendingMarkAllReadItemsState,
        showMarkAllReadConfirmationState = transient.showMarkAllReadConfirmationState,
        onConfirmMarkAllRead = performMarkAllUnreadAsRead,
        activeGlobalPluginEntrypointState = transient.activeGlobalPluginEntrypointState,
        unavailablePluginPromptState = transient.unavailablePluginPromptState,
        rebindPluginSlotIsRightState = transient.rebindPluginSlotIsRightState,
        onOpenHomePanelTab = transient::openHomePanelTab,
        hasMultipleGateways = gatewayHost.hasMultipleGateways,
        longPressedFolderSectionState = transient.longPressedFolderSectionState,
        showEasterEggState = transient.showEasterEggState,
        renamingItemState = transient.renamingItemState,
        renameTextState = transient.renameTextState,
        deletingItemState = transient.deletingItemState,
        pinningItemState = transient.pinningItemState,
        archivingItemState = transient.archivingItemState,
        movingProjectConversationState = transient.movingProjectConversationState,
        archivingProjectTargetState = transient.archivingProjectTargetState,
        longPressedItemState = transient.longPressedItemState,
        showArchivedModalState = transient.showArchivedModalState,
        editingAliasProjectState = transient.editingAliasProjectState,
        aliasInputTextState = transient.aliasInputTextState,
        copyToastMessageState = transient.copyToastMessageState,
        copyToastTokenState = transient.copyToastTokenState,
        renamingGatewayState = transient.renamingGatewayState,
        renameGatewayTextState = transient.renameGatewayTextState,
        removingGatewayState = transient.removingGatewayState
    ).ConversationListModals()
}
