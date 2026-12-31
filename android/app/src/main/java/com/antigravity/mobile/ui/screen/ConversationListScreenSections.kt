package com.antigravity.mobile.ui.screen

import android.content.Context
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.systemGestureExclusion
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.Sync
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.platform.LocalTextToolbar
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.TextRange
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.zIndex
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.antigravity.mobile.data.model.ConversationItem
import com.antigravity.mobile.data.model.ConversationStatus
import com.antigravity.mobile.data.model.GatewayProfile
import com.antigravity.mobile.data.model.GatewaySummarySnapshot
import com.antigravity.mobile.data.model.PluginUIEntrypointItem
import com.antigravity.mobile.data.model.ProjectItem
import com.antigravity.mobile.data.service.AppUpdateInstaller
import com.antigravity.mobile.data.service.ConversationGroupBy
import com.antigravity.mobile.data.service.GatewayProfileStore
import com.antigravity.mobile.data.service.GatewaySwitcher
import com.antigravity.mobile.data.service.HomeBottomBarSlots
import com.antigravity.mobile.data.service.HomeBottomCenterItem
import com.antigravity.mobile.data.service.HomeBottomPluginTarget
import com.antigravity.mobile.data.service.HomeIconTheme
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
import com.antigravity.mobile.ui.theme.AppColors
import com.antigravity.mobile.ui.util.HapticManager
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.viewmodel.ConversationListUiState
import com.antigravity.mobile.ui.viewmodel.ConversationListViewModel
import com.antigravity.mobile.ui.viewmodel.StatusFilterCounts
import com.antigravity.mobile.ui.viewmodel.StatusQuickFilter
import com.antigravity.mobile.ui.viewmodel.WorkspaceFilter
import com.antigravity.mobile.ui.viewmodel.WorkspaceSection
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.launch

/**
 * Cohesive transient UI state holder for [ConversationListScreen].
 *
 * Grouping Compose snapshot states into a single remembered object prevents
 * [ConversationListScreen] from keeping 40+ live local registers across its
 * full body, keeping R8 register allocation well below the DEX 256 boundary.
 */
@Stable
internal class ConversationListTransientState {
    val showQuotaSheetState = mutableStateOf(false)
    var showQuotaSheet by showQuotaSheetState

    var showDemoSetupSheet by mutableStateOf(false)
    var showExitDemoAlert by mutableStateOf(false)

    val showBackgroundTasksSheetState = mutableStateOf(false)
    var showBackgroundTasksSheet by showBackgroundTasksSheetState

    val mcpSkillsInitialTabState = mutableStateOf(McpSkillsTab.TASKS)
    var mcpSkillsInitialTab by mcpSkillsInitialTabState

    val pendingMarkAllReadItemsState = mutableStateOf<List<ConversationItem>>(emptyList())
    var pendingMarkAllReadItems by pendingMarkAllReadItemsState

    val showMarkAllReadConfirmationState = mutableStateOf(false)
    var showMarkAllReadConfirmation by showMarkAllReadConfirmationState

    val activeGlobalPluginEntrypointState = mutableStateOf<PluginUIEntrypointItem?>(null)
    var activeGlobalPluginEntrypoint by activeGlobalPluginEntrypointState

    val unavailablePluginPromptState = mutableStateOf<Pair<HomeBottomPluginTarget, Boolean>?>(null)
    var unavailablePluginPrompt by unavailablePluginPromptState

    val rebindPluginSlotIsRightState = mutableStateOf<Boolean?>(null)
    var rebindPluginSlotIsRight by rebindPluginSlotIsRightState

    var isCompactSearchExpanded by mutableStateOf(false)
    var isSearchFieldFocused by mutableStateOf(false)
    var copyToastIsWarning by mutableStateOf(false)

    val showNewConvSheetState = mutableStateOf(false)
    var showNewConvSheet by showNewConvSheetState

    var showSettingsSheet by mutableStateOf(false)
    var openSettingsHostUpdates by mutableStateOf(false)
    var openSettingsHostUpdatesProfileId by mutableStateOf<String?>(null)

    var showWorkspaceDrawer by mutableStateOf(false)
    var highlightedFolderId by mutableStateOf<String?>(null)
    var pendingScrollToFolderId by mutableStateOf<String?>(null)

    val longPressedFolderSectionState = mutableStateOf<WorkspaceSection?>(null)
    var longPressedFolderSection by longPressedFolderSectionState

    var firstCardWorkspaceIconBoundsInRoot by mutableStateOf(Rect.Zero)
    var showWorkspaceFilterTip by mutableStateOf(false)

    var easterEggTapCount by mutableIntStateOf(0)
    var lastEasterEggTapTime by mutableLongStateOf(0L)
    val showEasterEggState = mutableStateOf(false)
    var showEasterEgg by showEasterEggState

    val renamingItemState = mutableStateOf<ConversationItem?>(null)
    var renamingItem by renamingItemState

    val renameTextState = mutableStateOf("")
    var renameText by renameTextState

    val deletingItemState = mutableStateOf<ConversationItem?>(null)
    var deletingItem by deletingItemState

    val pinningItemState = mutableStateOf<ConversationItem?>(null)
    var pinningItem by pinningItemState

    val archivingItemState = mutableStateOf<ConversationItem?>(null)
    var archivingItem by archivingItemState

    val movingProjectConversationState = mutableStateOf<ConversationItem?>(null)
    var movingProjectConversation by movingProjectConversationState

    val archivingProjectTargetState = mutableStateOf<Pair<String, String>?>(null)
    var archivingProjectTarget by archivingProjectTargetState

    val longPressedItemState = mutableStateOf<ConversationItem?>(null)
    var longPressedItem by longPressedItemState

    val showArchivedModalState = mutableStateOf(false)
    var showArchivedModal by showArchivedModalState

    val swipeCoordinator = SwipedConversationCoordinator()

    val editingAliasProjectState = mutableStateOf<ProjectItem?>(null)
    var editingAliasProject by editingAliasProjectState

    val aliasInputTextState = mutableStateOf("")
    var aliasInputText by aliasInputTextState

    val copyToastMessageState = mutableStateOf<String?>(null)
    var copyToastMessage by copyToastMessageState

    val copyToastTokenState = mutableIntStateOf(0)
    var copyToastToken by copyToastTokenState

    val gatewayPickerState = GatewaySlidePickerState()
    val quickNewChatPickerState = QuickNewChatSlidePickerState()

    var inlineTitleBounds by mutableStateOf(Rect.Zero)
    var largeTitleBounds by mutableStateOf(Rect.Zero)
    var inlineTitleDragOffsetPx by mutableFloatStateOf(0f)
    var largeTitleDragOffsetPx by mutableFloatStateOf(0f)

    val renamingGatewayState = mutableStateOf<GatewayProfile?>(null)
    var renamingGateway by renamingGatewayState

    val renameGatewayTextState = mutableStateOf("")
    var renameGatewayText by renameGatewayTextState

    val removingGatewayState = mutableStateOf<GatewayProfile?>(null)
    var removingGateway by removingGatewayState

    var refreshTriggerToken by mutableIntStateOf(0)

    val hasBlockingHomeOverlay: Boolean
        get() = showSettingsSheet ||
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

    fun dismissHomeDiscoveryTooltips() {
        showWorkspaceFilterTip = false
    }

    fun resetEasterEggTapStreak() {
        easterEggTapCount = 0
        lastEasterEggTapTime = 0L
    }

    fun handleEasterEggTap(haptic: HapticManager) {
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

    fun handleGatewayPickerScrimDismiss(hitAnchor: Boolean, haptic: HapticManager) {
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

    fun dismissAllModals() {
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

    fun prepareOpenQuotaSheet() {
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
    }

    fun prepareOpenNewWorkspaceSheet() {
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
    }

    fun prepareOpenArchivedModal() {
        dismissHomeDiscoveryTooltips()
        gatewayPickerState.dismiss()
        showSettingsSheet = false
        showWorkspaceDrawer = false
        showArchivedModal = true
    }

    fun openHomePanelTab(tab: McpSkillsTab) {
        dismissHomeDiscoveryTooltips()
        swipeCoordinator.closeAll()
        mcpSkillsInitialTab = tab
        showBackgroundTasksSheet = true
    }
}

@Stable
internal data class ConversationListPrefsSnapshot(
    val conversationSortOrder: String,
    val groupConversationsByWorkspace: Boolean,
    val conversationGroupBy: ConversationGroupBy,
    val showHomeStatusFilterBar: Boolean,
    val showConversationBranchBadge: Boolean,
    val cardIconWorkspaceFilterEnabled: Boolean,
    val showActiveHostAsHomeTitle: Boolean,
    val weeklyPaceCursorEnabled: Boolean,
    val homeIconTheme: HomeIconTheme,
    val isDemoMode: Boolean
)

@Composable
internal fun rememberConversationListPrefsSnapshot(
    prefs: PreferencesManager
): ConversationListPrefsSnapshot {
    val conversationSortOrder by prefs.conversationSortOrderFlow.collectAsStateWithLifecycle()
    val groupConversationsByWorkspace by prefs.groupConversationsByWorkspaceFlow.collectAsStateWithLifecycle()
    val conversationGroupBy by prefs.conversationGroupByFlow.collectAsStateWithLifecycle()
    val showHomeStatusFilterBar by prefs.showHomeStatusFilterBarFlow.collectAsStateWithLifecycle()
    val showConversationBranchBadge by prefs.showConversationBranchBadgeFlow.collectAsStateWithLifecycle()
    val cardIconWorkspaceFilterEnabled by prefs.cardIconWorkspaceFilterEnabledFlow.collectAsStateWithLifecycle()
    val showActiveHostAsHomeTitle by prefs.showActiveHostAsHomeTitleFlow.collectAsStateWithLifecycle()
    val weeklyPaceCursorEnabled by prefs.weeklyPaceCursorFlow.collectAsStateWithLifecycle()
    val homeIconTheme by prefs.homeIconThemeFlow.collectAsStateWithLifecycle()
    val isDemoMode by prefs.isDemoModeFlow.collectAsStateWithLifecycle()
    return ConversationListPrefsSnapshot(
        conversationSortOrder = conversationSortOrder,
        groupConversationsByWorkspace = groupConversationsByWorkspace,
        conversationGroupBy = conversationGroupBy,
        showHomeStatusFilterBar = showHomeStatusFilterBar,
        showConversationBranchBadge = showConversationBranchBadge,
        cardIconWorkspaceFilterEnabled = cardIconWorkspaceFilterEnabled,
        showActiveHostAsHomeTitle = showActiveHostAsHomeTitle,
        weeklyPaceCursorEnabled = weeklyPaceCursorEnabled,
        homeIconTheme = homeIconTheme,
        isDemoMode = isDemoMode
    )
}

@Stable
internal class ConversationListScrollProviders(
    val inlineTitleAlphaProvider: () -> Float,
    val largeTitleAlphaProvider: () -> Float,
    val topBarDividerAlphaProvider: () -> Float,
    val listScrollOffsetPxProvider: () -> Float
)

@Composable
internal fun rememberConversationListScrollProviders(
    listState: LazyListState
): ConversationListScrollProviders {
    val density = LocalDensity.current
    val scrollThresholdPx = with(density) { 48.dp.toPx() }
    val listItemHeightCache = remember { FloatArray(3) }
    return remember(listState, density, scrollThresholdPx) {
        val scrollProgressProvider: () -> Float = {
            if (listState.firstVisibleItemIndex > 0) {
                1f
            } else {
                (listState.firstVisibleItemScrollOffset / scrollThresholdPx).coerceIn(0f, 1f)
            }
        }
        val inlineTitleAlphaProvider: () -> Float = {
            val p = scrollProgressProvider()
            if (p < 0.25f) 0f else ((p - 0.25f) / 0.75f).coerceIn(0f, 1f)
        }
        val largeTitleAlphaProvider: () -> Float = {
            (1f - scrollProgressProvider() * 1.5f).coerceIn(0f, 1f)
        }
        val topBarDividerAlphaProvider: () -> Float = {
            (scrollProgressProvider() * 1.2f).coerceIn(0f, 1f)
        }
        val listScrollOffsetPxProvider: () -> Float = {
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
        ConversationListScrollProviders(
            inlineTitleAlphaProvider = inlineTitleAlphaProvider,
            largeTitleAlphaProvider = largeTitleAlphaProvider,
            topBarDividerAlphaProvider = topBarDividerAlphaProvider,
            listScrollOffsetPxProvider = listScrollOffsetPxProvider
        )
    }
}

@Stable
internal class HomeGatewayHostBindings(
    val gwStore: GatewayProfileStore?,
    val gatewayProfiles: List<GatewayProfile>,
    val activeGatewayId: String?,
    val gatewaySummaries: Map<String, GatewaySummarySnapshot>,
    val activeGateway: GatewayProfile?,
    val hasMultipleGateways: Boolean,
    val resolvedHomeLargeTitle: String,
    val hasInactivePendingAction: Boolean,
    val handleSelectGatewayProfile: (GatewayProfile) -> Unit,
    val handleHorizontalCycleGateway: (Int) -> Unit,
    val refreshGatewaySummariesForPicker: () -> Unit,
    val handleHeroLongPressOpened: () -> Unit,
    val handleGatewayPickerScrimDismiss: (Boolean) -> Unit,
    val handleCollapsedTitleTap: () -> Unit,
    val handleLargeTitleTap: () -> Unit
)

@Composable
internal fun rememberHomeGatewayHostBindings(
    viewModel: ConversationListViewModel,
    uiState: ConversationListUiState,
    transient: ConversationListTransientState,
    prefsSnapshot: ConversationListPrefsSnapshot,
    haptic: HapticManager
): HomeGatewayHostBindings {
    val gwStore = remember { GatewayProfileStore.sharedOrNull() }
    val emptyProfilesFlow = remember { kotlinx.coroutines.flow.MutableStateFlow<List<GatewayProfile>>(emptyList()) }
    val emptyActiveIdFlow = remember { kotlinx.coroutines.flow.MutableStateFlow<String?>(null) }
    val emptySummariesFlow = remember { kotlinx.coroutines.flow.MutableStateFlow<Map<String, GatewaySummarySnapshot>>(emptyMap()) }
    val gatewayProfiles by (gwStore?.profilesFlow ?: emptyProfilesFlow).collectAsStateWithLifecycle()
    val activeGatewayId by (gwStore?.activeProfileIdFlow ?: emptyActiveIdFlow).collectAsStateWithLifecycle()
    val gatewaySummaries by (gwStore?.summariesFlow ?: emptySummariesFlow).collectAsStateWithLifecycle()
    val density = LocalDensity.current

    val activeGateway = remember(gatewayProfiles, activeGatewayId) {
        gatewayProfiles.firstOrNull { it.id == activeGatewayId } ?: gatewayProfiles.firstOrNull()
    }
    val hasMultipleGateways = gatewayProfiles.size > 1
    val resolvedHomeLargeTitle = remember(
        prefsSnapshot.showActiveHostAsHomeTitle,
        prefsSnapshot.isDemoMode,
        activeGateway?.resolvedDisplayName
    ) {
        if (prefsSnapshot.showActiveHostAsHomeTitle && !prefsSnapshot.isDemoMode && viewModel.prefs.isPaired()) {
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
        transient.resetEasterEggTapStreak()
        val convs = (uiState as? ConversationListUiState.Success)?.conversations
        GatewaySwitcher.switchTo(
            profileId = profile.id,
            currentConversations = convs,
            showToast = true
        )
    }

    val handleHorizontalCycleGateway: (Int) -> Unit = { step ->
        transient.resetEasterEggTapStreak()
        transient.swipeCoordinator.closeAll()
        val convs = (uiState as? ConversationListUiState.Success)?.conversations
        GatewaySwitcher.cycle(
            step = step,
            currentConversations = convs,
            showToast = true
        )
    }

    val refreshGatewaySummariesForPicker: () -> Unit = {
        transient.swipeCoordinator.closeAll()
        val convs = (uiState as? ConversationListUiState.Success)?.conversations
        if (convs != null) {
            gwStore?.updateActiveSummary(convs)
        }
        gwStore?.refreshInactiveSummaries(force = false, minIntervalMs = 8_000L)
    }

    val handleHeroLongPressOpened: () -> Unit = {
        transient.resetEasterEggTapStreak()
        refreshGatewaySummariesForPicker()
    }

    val handleGatewayPickerScrimDismiss: (Boolean) -> Unit = { hitAnchor ->
        transient.handleGatewayPickerScrimDismiss(hitAnchor, haptic)
    }

    val handleMultiHostTitleTap: (Rect, Boolean) -> Unit = { anchor, centered ->
        if (transient.gatewayPickerState.isPresented) {
            transient.gatewayPickerState.dismiss()
            handleGatewayPickerScrimDismiss(true)
        } else {
            var suppressedForRapidStreak = false
            if (!transient.showEasterEgg) {
                val now = System.currentTimeMillis()
                val elapsed = now - transient.lastEasterEggTapTime
                val inRapidStreak = (transient.easterEggTapCount == 2 && elapsed <= 550L) ||
                    (transient.easterEggTapCount >= 3 && elapsed <= 1500L)
                if (inRapidStreak) {
                    suppressedForRapidStreak = true
                    transient.easterEggTapCount++
                    transient.lastEasterEggTapTime = now
                    if (transient.easterEggTapCount >= 10) {
                        transient.resetEasterEggTapStreak()
                        haptic.success()
                        transient.showEasterEgg = true
                    } else {
                        haptic.light()
                    }
                } else {
                    transient.easterEggTapCount = 1
                    transient.lastEasterEggTapTime = now
                }
            }
            if (!suppressedForRapidStreak) {
                haptic.light()
                refreshGatewaySummariesForPicker()
                transient.gatewayPickerState.openInteractive(anchor, centered = centered)
            }
        }
    }

    val handleCollapsedTitleTap: () -> Unit = {
        if (hasMultipleGateways && !prefsSnapshot.isDemoMode && viewModel.prefs.isPaired()) {
            val anchor = if (transient.inlineTitleBounds != Rect.Zero) {
                transient.inlineTitleBounds
            } else {
                val cx = transient.gatewayPickerState.containerSize.width / 2f
                val topPx = with(density) { 52.dp.toPx() }
                Rect(cx - 80f, topPx - 32f, cx + 80f, topPx)
            }
            handleMultiHostTitleTap(anchor, true)
        } else {
            transient.handleEasterEggTap(haptic)
        }
    }

    val handleLargeTitleTap: () -> Unit = {
        if (hasMultipleGateways && !prefsSnapshot.isDemoMode && viewModel.prefs.isPaired()) {
            val anchor = if (transient.largeTitleBounds != Rect.Zero) {
                transient.largeTitleBounds
            } else {
                val leftPx = with(density) { 16.dp.toPx() }
                val topPx = with(density) { 104.dp.toPx() }
                val widthPx = with(density) { 220.dp.toPx() }
                val heightPx = with(density) { 42.dp.toPx() }
                Rect(leftPx, topPx, leftPx + widthPx, topPx + heightPx)
            }
            handleMultiHostTitleTap(anchor, false)
        } else {
            transient.handleEasterEggTap(haptic)
        }
    }

    return HomeGatewayHostBindings(
        gwStore = gwStore,
        gatewayProfiles = gatewayProfiles,
        activeGatewayId = activeGatewayId,
        gatewaySummaries = gatewaySummaries,
        activeGateway = activeGateway,
        hasMultipleGateways = hasMultipleGateways,
        resolvedHomeLargeTitle = resolvedHomeLargeTitle,
        hasInactivePendingAction = hasInactivePendingAction,
        handleSelectGatewayProfile = handleSelectGatewayProfile,
        handleHorizontalCycleGateway = handleHorizontalCycleGateway,
        refreshGatewaySummariesForPicker = refreshGatewaySummariesForPicker,
        handleHeroLongPressOpened = handleHeroLongPressOpened,
        handleGatewayPickerScrimDismiss = handleGatewayPickerScrimDismiss,
        handleCollapsedTitleTap = handleCollapsedTitleTap,
        handleLargeTitleTap = handleLargeTitleTap
    )
}

@Stable
internal class HomeQuickNewChatBindings(
    val targetNameSummary: String,
    val capsuleSubtitle: String?,
    val buildOptions: () -> List<QuickNewChatPickerOption>,
    val onTapDefault: () -> Unit,
    val onSelectOption: (QuickNewChatPickerOption) -> Unit
)

@Composable
internal fun rememberHomeQuickNewChatBindings(
    viewModel: ConversationListViewModel,
    transient: ConversationListTransientState,
    workspaceSections: List<WorkspaceSection>,
    allWorkspaceSections: List<WorkspaceSection>,
    colors: AppColors,
    onSelectConversation: (cascadeId: String, title: String, isNew: Boolean, isUnread: Boolean, status: ConversationStatus, lastModifiedTime: String?) -> Unit
): HomeQuickNewChatBindings {
    val quickNewChatTargetVersion by viewModel.prefs.quickNewChatTargetVersionFlow.collectAsStateWithLifecycle()
    val cachedAndLoadedProjects by viewModel.projects.collectAsStateWithLifecycle()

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
            ConversationStatus.IDLE,
            null
        )
    }
    val handleQuickNewChatPickerOption: (QuickNewChatPickerOption) -> Unit = { option ->
        when (val act = option.action) {
            is QuickNewChatPickerAction.Project -> openQuickNewChatTarget(act.project)
            QuickNewChatPickerAction.PureChat -> openQuickNewChatTarget(ProjectItem.PURE_CHAT)
            QuickNewChatPickerAction.OpenAllPicker -> {
                viewModel.loadProjects()
                transient.showNewConvSheet = true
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
        transient.dismissHomeDiscoveryTooltips()
        transient.swipeCoordinator.closeAll()
        val target = viewModel.prefs.resolveQuickNewChatProject(resolvedQuickNewChatProjects)
        if (target != null) {
            openQuickNewChatTarget(target)
        } else {
            viewModel.loadProjects()
            transient.showNewConvSheet = true
        }
    }
    val quickNewChatTargetNameSummary = remember(resolvedQuickNewChatProjects, quickNewChatTargetVersion) {
        viewModel.prefs.quickNewChatTargetSummary(resolvedQuickNewChatProjects)
    }
    val quickNewChatCapsuleSubtitle = remember(resolvedQuickNewChatProjects, quickNewChatTargetVersion) {
        viewModel.prefs.quickNewChatBottomSubtitle(resolvedQuickNewChatProjects)
    }

    return HomeQuickNewChatBindings(
        targetNameSummary = quickNewChatTargetNameSummary,
        capsuleSubtitle = quickNewChatCapsuleSubtitle,
        buildOptions = buildQuickNewChatOptionsForHome,
        onTapDefault = handleQuickNewChatDefaultTap,
        onSelectOption = handleQuickNewChatPickerOption
    )
}

@Composable
internal fun ConversationListLifecycleEffects(
    viewModel: ConversationListViewModel,
    uiState: ConversationListUiState,
    searchQuery: String,
    selectedWorkspaceFilter: WorkspaceFilter?,
    cardIconWorkspaceFilterEnabled: Boolean,
    listState: LazyListState,
    transient: ConversationListTransientState,
    gwStore: GatewayProfileStore?,
    activeGatewayId: String?,
    screenContext: Context,
    dismissModalsTrigger: Int,
    openQuotaRequested: Boolean,
    onConsumeOpenQuota: () -> Unit,
    openNewWorkspaceRequested: Boolean,
    onConsumeOpenNewWorkspace: () -> Unit,
    openArchivedRequested: Boolean,
    onConsumeOpenArchived: () -> Unit
) {
    val textToolbar = LocalTextToolbar.current
    val homeFocusManager = LocalFocusManager.current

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

    LaunchedEffect(transient.copyToastToken) {
        if (transient.copyToastToken > 0) {
            kotlinx.coroutines.delay(if (transient.copyToastIsWarning) 2400L else 1600L)
            transient.copyToastMessage = null
            transient.copyToastIsWarning = false
        }
    }

    val hasBlockingHomeOverlay = transient.hasBlockingHomeOverlay
    val keyboardCoordinator = com.antigravity.mobile.ui.util.LocalHardwareKeyboardCoordinator.current
    val latestHomeBlocking by rememberUpdatedState(
        hasBlockingHomeOverlay || transient.quickNewChatPickerState.isPresented || transient.showArchivedModal
    )
    val latestShowWorkspaceDrawerForEsc by rememberUpdatedState(transient.showWorkspaceDrawer)
    val latestIsSearchFocusedForEsc by rememberUpdatedState(transient.isSearchFieldFocused)
    val latestSearchQueryForEsc by rememberUpdatedState(searchQuery)
    val latestCompactSearchExpandedForEsc by rememberUpdatedState(transient.isCompactSearchExpanded)
    DisposableEffect(keyboardCoordinator) {
        if (keyboardCoordinator == null) {
            onDispose {}
        } else {
            val blockingProvider: () -> Boolean = { latestHomeBlocking }
            val escapeHandler: () -> Boolean = {
                when {
                    transient.gatewayPickerState.isPresented -> {
                        transient.gatewayPickerState.dismiss()
                        true
                    }
                    transient.quickNewChatPickerState.isPresented -> {
                        transient.quickNewChatPickerState.dismiss()
                        true
                    }
                    latestShowWorkspaceDrawerForEsc -> {
                        transient.showWorkspaceDrawer = false
                        true
                    }
                    latestIsSearchFocusedForEsc || latestCompactSearchExpandedForEsc -> {
                        if (latestSearchQueryForEsc.isNotEmpty()) {
                            transient.swipeCoordinator.closeAll()
                            viewModel.onSearchQueryChanged("")
                        } else {
                            homeFocusManager.clearFocus()
                            transient.isCompactSearchExpanded = false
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
        transient.firstCardWorkspaceIconBoundsInRoot.width > 0f
    ) {
        if (hasBlockingHomeOverlay || !cardIconWorkspaceFilterEnabled || searchQuery.isNotEmpty() || selectedWorkspaceFilter != null) {
            transient.dismissHomeDiscoveryTooltips()
            return@LaunchedEffect
        }
        if (successConversationCount <= 0 || !viewModel.prefs.isPaired()) return@LaunchedEffect
        // 晚于首卡滑动提示动画（700ms）触发，确保单次会话严格错峰不重叠
        kotlinx.coroutines.delay(950L)
        if (hasBlockingHomeOverlay || searchQuery.isNotEmpty() || selectedWorkspaceFilter != null) {
            return@LaunchedEffect
        }
        val canShowWs = transient.firstCardWorkspaceIconBoundsInRoot.width > 0f &&
            transient.firstCardWorkspaceIconBoundsInRoot.top > 120f &&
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
            transient.showWorkspaceFilterTip = true
            kotlinx.coroutines.delay(5500L)
            transient.showWorkspaceFilterTip = false
        }
    }

    var lastSeenDismissTrigger by remember { mutableIntStateOf(dismissModalsTrigger) }
    LaunchedEffect(dismissModalsTrigger) {
        if (dismissModalsTrigger != lastSeenDismissTrigger) {
            lastSeenDismissTrigger = dismissModalsTrigger
            transient.dismissAllModals()
        }
    }
    LaunchedEffect(openQuotaRequested) {
        if (openQuotaRequested) {
            onConsumeOpenQuota()
            transient.prepareOpenQuotaSheet()
            viewModel.loadQuotas()
        }
    }
    LaunchedEffect(openNewWorkspaceRequested) {
        if (openNewWorkspaceRequested) {
            onConsumeOpenNewWorkspace()
            transient.prepareOpenNewWorkspaceSheet()
            viewModel.loadProjects()
        }
    }
    LaunchedEffect(openArchivedRequested) {
        if (openArchivedRequested) {
            onConsumeOpenArchived()
            transient.prepareOpenArchivedModal()
        }
    }

    var previousSearchQuery by rememberSaveable { mutableStateOf(searchQuery) }
    var previousFilterKey by rememberSaveable {
        mutableStateOf(
            selectedWorkspaceFilter?.let {
                when {
                    it.isPureChat -> "__chat__"
                    it.isStarred -> "__starred__"
                    it.isArchived -> "__archived__"
                    else -> "ws:${it.displayName}"
                }
            }
        )
    }

    // 仅在搜索词真正发生变化时回到顶部，避免从详情页返回重建组合后把已恢复的列表滚动位置重置回 0
    LaunchedEffect(searchQuery) {
        transient.swipeCoordinator.closeAll()
        if (searchQuery != previousSearchQuery) {
            previousSearchQuery = searchQuery
            if (listState.firstVisibleItemIndex > 0 || listState.firstVisibleItemScrollOffset > 0) {
                listState.scrollToItem(0)
            }
        }
    }

    LaunchedEffect(selectedWorkspaceFilter) {
        transient.swipeCoordinator.closeAll()
        val currentKey = selectedWorkspaceFilter?.let {
            when {
                it.isPureChat -> "__chat__"
                it.isStarred -> "__starred__"
                it.isArchived -> "__archived__"
                else -> "ws:${it.displayName}"
            }
        }
        if (currentKey != previousFilterKey) {
            previousFilterKey = currentKey
            if (listState.firstVisibleItemIndex > 0 || listState.firstVisibleItemScrollOffset > 0) {
                listState.scrollToItem(0)
            }
        }
    }

    LaunchedEffect(uiState) {
        transient.swipeCoordinator.closeAll()
    }

    LaunchedEffect(transient.highlightedFolderId) {
        val target = transient.highlightedFolderId
        if (target != null) {
            kotlinx.coroutines.delay(1250L)
            if (transient.highlightedFolderId == target) {
                transient.highlightedFolderId = null
            }
        }
    }

    var previousActiveGatewayId by rememberSaveable { mutableStateOf(activeGatewayId) }
    LaunchedEffect(activeGatewayId) {
        if (activeGatewayId != previousActiveGatewayId) {
            val hadPrevious = previousActiveGatewayId != null
            previousActiveGatewayId = activeGatewayId
            transient.isCompactSearchExpanded = false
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
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
internal fun BoxScope.ConversationListTopBarOverlay(
    viewModel: ConversationListViewModel,
    transient: ConversationListTransientState,
    prefsSnapshot: ConversationListPrefsSnapshot,
    gatewayHost: HomeGatewayHostBindings,
    scrollProviders: ConversationListScrollProviders,
    selectedWorkspaceFilter: WorkspaceFilter?,
    screenContext: Context,
    p3Scope: CoroutineScope,
    haptic: HapticManager,
    openSettings: (Boolean, String?) -> Unit,
    onAddGateway: () -> Unit,
    onSelectConversation: (cascadeId: String, title: String, isNew: Boolean, isUnread: Boolean, status: ConversationStatus, lastModifiedTime: String?) -> Unit
) {
    val colors = AntigravityTheme.colors
    val homeIconColor = prefsSnapshot.homeIconTheme.resolveColor(colors)
    val density = LocalDensity.current
    val composeHaptic = LocalHapticFeedback.current
    val animatedInlineDragX by animateFloatAsState(
        targetValue = transient.inlineTitleDragOffsetPx,
        animationSpec = spring(dampingRatio = 0.72f, stiffness = Spring.StiffnessMedium),
        label = "inlineTitleDragX"
    )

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
                        transient.dismissHomeDiscoveryTooltips()
                        transient.swipeCoordinator.closeAll()
                        openSettings(false, null)
                    },
                    onLongClick = {
                        transient.dismissHomeDiscoveryTooltips()
                        transient.swipeCoordinator.closeAll()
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

        if (prefsSnapshot.cardIconWorkspaceFilterEnabled &&
            transient.showWorkspaceFilterTip &&
            transient.firstCardWorkspaceIconBoundsInRoot.width > 0f &&
            transient.firstCardWorkspaceIconBoundsInRoot.top > 120f
        ) {
            DiscoveryTooltipBubble(
                anchorBoundsInRoot = transient.firstCardWorkspaceIconBoundsInRoot,
                icon = Icons.Default.Folder,
                text = "轻点图标按项目筛选".loc,
                arrowEdge = TooltipArrowEdge.BOTTOM,
                onDismiss = transient::dismissHomeDiscoveryTooltips
            )
        }

        // Centered Title (Transitions in when scrolling up; isolated from root composition)
        val chevronRotation by animateFloatAsState(
            targetValue = if (transient.gatewayPickerState.isPresented) 180f else 0f,
            animationSpec = spring(dampingRatio = 0.82f, stiffness = Spring.StiffnessMediumLow),
            label = "inlineHostChevronRotation"
        )
        val inlineTitleGestureEnabled by remember(scrollProviders.inlineTitleAlphaProvider) {
            derivedStateOf { scrollProviders.inlineTitleAlphaProvider() > 0.5f }
        }
        Box(
            modifier = Modifier
                .align(Alignment.Center)
                .padding(horizontal = 66.dp)
                .onGloballyPositioned { transient.inlineTitleBounds = it.boundsInRoot() }
                .graphicsLayer {
                    val a = scrollProviders.inlineTitleAlphaProvider()
                    alpha = a
                    translationX = animatedInlineDragX
                    translationY = (1f - a) * 8.dp.toPx()
                }
                .clip(RoundedCornerShape(10.dp))
                .heroGatewayLongPressGesture(
                    enabled = inlineTitleGestureEnabled && viewModel.prefs.isPaired(),
                    pickerState = transient.gatewayPickerState,
                    anchorRectProvider = { transient.inlineTitleBounds },
                    profileCountProvider = { gatewayHost.gatewayProfiles.size },
                    profilesProvider = { gatewayHost.gatewayProfiles },
                    density = density,
                    haptic = composeHaptic,
                    centeredAnchor = true,
                    canHorizontalSwipe = { gatewayHost.gatewayProfiles.size > 1 && viewModel.prefs.isPaired() },
                    onHorizontalDragOffsetChanged = { transient.inlineTitleDragOffsetPx = it },
                    onHorizontalSwipe = gatewayHost.handleHorizontalCycleGateway,
                    onShortTap = gatewayHost.handleCollapsedTitleTap,
                    onLongPressOpened = gatewayHost.handleHeroLongPressOpened,
                    onSelectProfile = gatewayHost.handleSelectGatewayProfile,
                    onAddGateway = onAddGateway
                )
                .padding(horizontal = 8.dp, vertical = 5.dp),
            contentAlignment = Alignment.Center
        ) {
            val activeGateway = gatewayHost.activeGateway
            if (gatewayHost.hasMultipleGateways && activeGateway != null) {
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
                    if (gatewayHost.hasInactivePendingAction) {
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
                    text = gatewayHost.resolvedHomeLargeTitle,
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
                        transient.swipeCoordinator.closeAll()
                        val activeFilter = selectedWorkspaceFilter
                        val directProject = activeFilter?.let { viewModel.resolveProjectForFilter(it) }
                        if (directProject != null) {
                            haptic.light()
                            viewModel.prefs.recordLastUsedQuickNewWorkspace(directProject)
                            val draftSession = viewModel.createLocalDraftSession(directProject)
                            val title = if (directProject.isPureChat) "新对话".loc else directProject.displayName
                            onSelectConversation(draftSession.id, title, true, false, ConversationStatus.IDLE, null)
                        } else {
                            viewModel.loadProjects()
                            transient.showNewConvSheet = true
                        }
                    },
                    onLongClick = {
                        transient.swipeCoordinator.closeAll()
                        haptic.medium()
                        viewModel.prefs.recordLastUsedQuickNewWorkspace(ProjectItem.PURE_CHAT)
                        val draftSession = viewModel.createLocalDraftSession(ProjectItem.PURE_CHAT)
                        onSelectConversation(draftSession.id, "新对话".loc, true, false, ConversationStatus.IDLE, null)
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
                .graphicsLayer { alpha = scrollProviders.topBarDividerAlphaProvider() }
                .background(colors.border)
        )
    }
}

@Composable
internal fun ConversationListMainBody(
    viewModel: ConversationListViewModel,
    uiState: ConversationListUiState,
    transient: ConversationListTransientState,
    prefsSnapshot: ConversationListPrefsSnapshot,
    gatewayHost: HomeGatewayHostBindings,
    scrollProviders: ConversationListScrollProviders,
    listState: LazyListState,
    topBarHeight: Dp,
    searchQuery: String,
    selectedWorkspaceFilter: WorkspaceFilter?,
    totalVisibleCount: Int,
    archivedCount: Int,
    selectedStatusFilter: StatusQuickFilter,
    statusFilterCounts: StatusFilterCounts,
    markablePendingUnreadCount: Int,
    isMarkingAllRead: Boolean,
    isGroupedByWorkspace: Boolean,
    selectedConversationId: String?,
    workspaceSections: List<WorkspaceSection>,
    allWorkspaceSections: List<WorkspaceSection>,
    linkSnapshot: com.antigravity.mobile.data.service.LinkSnapshot,
    screenContext: Context,
    haptic: HapticManager,
    onNavigateToPair: () -> Unit,
    openSettings: (Boolean, String?) -> Unit,
    onSelectConversation: (cascadeId: String, title: String, isNew: Boolean, isUnread: Boolean, status: ConversationStatus, lastModifiedTime: String?) -> Unit,
    onSelectSideQuestionFromSearch: ((parentId: String, sideId: String, sideTitle: String, lastModifiedTime: String?) -> Unit)?,
    onAddGateway: () -> Unit,
    onDirectScan: () -> Unit,
    onManualPair: () -> Unit,
    selectConversationSortOrder: (String) -> Unit,
    requestMarkAllUnreadAsRead: () -> Unit,
    startNewConversationInSection: (WorkspaceSection) -> Unit
) {
    val colors = AntigravityTheme.colors
    val density = LocalDensity.current
    val compat by com.antigravity.mobile.data.model.GatewayCompatStore.state.collectAsStateWithLifecycle()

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
                    val activeGateway = gatewayHost.activeGateway
                    ErrorDiagnosticStateView(
                        rawError = state.message,
                        headerOverride = if (gatewayHost.hasMultipleGateways && activeGateway != null) {
                            "无法连接「%s」".loc(activeGateway.resolvedDisplayName)
                        } else {
                            null
                        },
                        actionContext = "fetchConversations",
                        onRetry = { viewModel.loadConversations() },
                        onSmartProbe = { viewModel.smartProbeAndReload() },
                        onOpenSettings = { openSettings(false, null) },
                        onSwitchGateway = if (gatewayHost.hasMultipleGateways) {
                            {
                                haptic.light()
                                gatewayHost.handleHeroLongPressOpened()
                                val cx = transient.gatewayPickerState.containerSize.width / 2f
                                val topPx = with(density) { (topBarHeight + 48.dp).toPx() }
                                val anchor = Rect(cx - 120f, topPx - 36f, cx + 120f, topPx)
                                transient.gatewayPickerState.openInteractive(anchor, centered = true)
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
                val expandedBranchParentIds by viewModel.expandedBranchParentIds.collectAsStateWithLifecycle()
                val searchCollapsedBranchParentIds by viewModel.searchCollapsedBranchParentIds.collectAsStateWithLifecycle()
                val manuallyCollapsedActionBranchParentIds by viewModel.manuallyCollapsedActionBranchParentIds.collectAsStateWithLifecycle()
                val workspaceFilterOptions by viewModel.workspaceFilterOptions.collectAsStateWithLifecycle()
                val workspaceTotalCount by viewModel.workspaceTotalCount.collectAsStateWithLifecycle()
                val hiddenPendingApprovalCount by viewModel.hiddenPendingApprovalCount.collectAsStateWithLifecycle()
                val contentResults by viewModel.contentResults.collectAsStateWithLifecycle()
                val isSearchingContent by viewModel.isSearchingContent.collectAsStateWithLifecycle()
                val globalBackgroundTasks by viewModel.globalBackgroundTasks.collectAsStateWithLifecycle()
                val sortProjectFoldersByRecentActivity by viewModel.prefs.sortProjectFoldersByRecentActivityFlow.collectAsStateWithLifecycle()
                val lastReturnedConversationId by viewModel.lastReturnedConversationId.collectAsStateWithLifecycle()
                val syncWarningMessage by viewModel.syncWarningMessage.collectAsStateWithLifecycle()
                val syncWarningLaunchState by viewModel.syncWarningLaunchState.collectAsStateWithLifecycle()
                val draftSyncRevision by viewModel.draftSyncRevision.collectAsStateWithLifecycle()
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
                val animatedLargeDragX by animateFloatAsState(
                    targetValue = transient.largeTitleDragOffsetPx,
                    animationSpec = spring(dampingRatio = 0.72f, stiffness = Spring.StiffnessMedium),
                    label = "largeTitleDragX"
                )

                ConversationListContent(
                    conversations = state.conversations,
                    expandedBranchParentIds = expandedBranchParentIds,
                    searchCollapsedBranchParentIds = searchCollapsedBranchParentIds,
                    manuallyCollapsedActionBranchParentIds = manuallyCollapsedActionBranchParentIds,
                    onToggleBranchGroup = { parentId, hasAction ->
                        transient.swipeCoordinator.closeAll()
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
                        transient.dismissHomeDiscoveryTooltips()
                        com.antigravity.mobile.data.service.DiscoveryTooltipManager.markWorkspaceFilterTipSeen(screenContext)
                        transient.swipeCoordinator.closeAll()
                        haptic.light()
                        viewModel.toggleWorkspaceFilter(item)
                    },
                    onSelectWorkspaceFilter = { filter ->
                        transient.dismissHomeDiscoveryTooltips()
                        com.antigravity.mobile.data.service.DiscoveryTooltipManager.markWorkspaceFilterTipSeen(screenContext)
                        transient.swipeCoordinator.closeAll()
                        haptic.light()
                        if (filter == WorkspaceFilter.Archived) {
                            transient.showArchivedModal = true
                        } else {
                            viewModel.selectWorkspaceFilter(filter)
                        }
                    },
                    onClearWorkspaceFilter = {
                        transient.dismissHomeDiscoveryTooltips()
                        transient.swipeCoordinator.closeAll()
                        haptic.light()
                        viewModel.clearWorkspaceFilter()
                    },
                    conversationSortOrder = prefsSnapshot.conversationSortOrder,
                    onSelectSortOrder = selectConversationSortOrder,
                    groupConversationsByWorkspace = prefsSnapshot.groupConversationsByWorkspace,
                    onToggleGrouping = {
                        transient.dismissHomeDiscoveryTooltips()
                        transient.swipeCoordinator.closeAll()
                        haptic.light()
                        val nextGrouped = !prefsSnapshot.groupConversationsByWorkspace
                        if (nextGrouped && selectedWorkspaceFilter != null && selectedWorkspaceFilter != WorkspaceFilter.Archived) {
                            viewModel.clearWorkspaceFilter()
                        }
                        viewModel.prefs.groupConversationsByWorkspace = nextGrouped
                    },
                    conversationGroupBy = prefsSnapshot.conversationGroupBy,
                    sortProjectFoldersByRecentActivity = sortProjectFoldersByRecentActivity,
                    onSelectGroupBy = { mode ->
                        transient.dismissHomeDiscoveryTooltips()
                        transient.swipeCoordinator.closeAll()
                        haptic.light()
                        if (mode != ConversationGroupBy.NONE &&
                            selectedWorkspaceFilter != null &&
                            selectedWorkspaceFilter != WorkspaceFilter.Archived
                        ) {
                            viewModel.clearWorkspaceFilter()
                        }
                        viewModel.prefs.conversationGroupBy = mode
                    },
                    onToggleSortProjectsByRecentActivity = {
                        transient.dismissHomeDiscoveryTooltips()
                        transient.swipeCoordinator.closeAll()
                        haptic.light()
                        viewModel.prefs.sortProjectFoldersByRecentActivity = !sortProjectFoldersByRecentActivity
                    },
                    showHomeStatusFilterBar = prefsSnapshot.showHomeStatusFilterBar,
                    showConversationBranchBadge = prefsSnapshot.showConversationBranchBadge,
                    cardIconWorkspaceFilterEnabled = prefsSnapshot.cardIconWorkspaceFilterEnabled,
                    showActiveHostAsHomeTitle = prefsSnapshot.showActiveHostAsHomeTitle,
                    onToggleShowActiveHostAsHomeTitle = {
                        transient.dismissHomeDiscoveryTooltips()
                        transient.swipeCoordinator.closeAll()
                        haptic.light()
                        viewModel.prefs.showActiveHostAsHomeTitle = !prefsSnapshot.showActiveHostAsHomeTitle
                    },
                    onToggleWeeklyPaceCursor = {
                        transient.dismissHomeDiscoveryTooltips()
                        transient.swipeCoordinator.closeAll()
                        haptic.light()
                        viewModel.prefs.weeklyPaceCursorEnabled = !prefsSnapshot.weeklyPaceCursorEnabled
                    },
                    selectedStatusFilter = selectedStatusFilter,
                    statusFilterCounts = statusFilterCounts,
                    markablePendingUnreadCount = markablePendingUnreadCount,
                    isMarkingAllRead = isMarkingAllRead,
                    onRequestMarkAllPendingRead = requestMarkAllUnreadAsRead,
                    onSelectStatusFilter = { filter ->
                        transient.dismissHomeDiscoveryTooltips()
                        transient.swipeCoordinator.closeAll()
                        haptic.light()
                        viewModel.selectStatusFilter(filter)
                    },
                    onClearStatusFilter = {
                        transient.swipeCoordinator.closeAll()
                        haptic.light()
                        viewModel.clearStatusFilter()
                    },
                    isGroupedByWorkspace = isGroupedByWorkspace,
                    lastReturnedConversationId = lastReturnedConversationId,
                    selectedConversationId = selectedConversationId,
                    workspaceSections = workspaceSections,
                    allWorkspaceSections = allWorkspaceSections,
                    highlightedFolderId = transient.highlightedFolderId,
                    pendingScrollToFolderId = transient.pendingScrollToFolderId,
                    onConsumePendingScrollToFolder = { transient.pendingScrollToFolderId = null },
                    onOpenWorkspaceDrawer = {
                        transient.dismissHomeDiscoveryTooltips()
                        transient.swipeCoordinator.closeAll()
                        haptic.light()
                        transient.showWorkspaceDrawer = true
                    },
                    onToggleAllFoldersCollapse = { sections ->
                        transient.swipeCoordinator.closeAll()
                        haptic.light()
                        viewModel.toggleAllFoldersCollapse(sections)
                    },
                    onToggleFolderCollapse = { folderId ->
                        transient.swipeCoordinator.closeAll()
                        haptic.light()
                        viewModel.toggleFolderCollapse(folderId)
                    },
                    onLongPressFolder = { section ->
                        transient.swipeCoordinator.closeAll()
                        haptic.longPress()
                        transient.longPressedFolderSection = section
                    },
                    onNewConversationInFolder = startNewConversationInSection,
                    onToggleFolderOverflow = { folderId ->
                        transient.swipeCoordinator.closeAll()
                        haptic.light()
                        viewModel.toggleFolderOverflow(folderId)
                    },
                    syncWarningMessage = syncWarningMessage,
                    syncWarningLaunchState = syncWarningLaunchState,
                    onRetrySyncWarning = { viewModel.loadConversations(force = true) },
                    onLaunchUpstreamFromSyncWarning = { viewModel.launchUpstreamFromSyncWarning() },
                    onDismissSyncWarning = { viewModel.dismissSyncWarning() },
                    onFirstCardWorkspaceIconBoundsChanged = { rect ->
                        if (rect.width > 0f && (kotlin.math.abs(transient.firstCardWorkspaceIconBoundsInRoot.top - rect.top) > 1f || kotlin.math.abs(transient.firstCardWorkspaceIconBoundsInRoot.left - rect.left) > 1f)) {
                            transient.firstCardWorkspaceIconBoundsInRoot = rect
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
                                known?.status ?: ConversationStatus.UNKNOWN,
                                known?.lastModifiedTime ?: hit.lastModifiedTime
                            )
                        }
                    },
                    largeTitleText = gatewayHost.resolvedHomeLargeTitle,
                    largeTitleAlphaProvider = scrollProviders.largeTitleAlphaProvider,
                    largeTitleDragOffsetX = animatedLargeDragX,
                    topPadding = topBarHeight,
                    onLargeTitleTap = gatewayHost.handleLargeTitleTap,
                    gatewayPickerState = transient.gatewayPickerState,
                    largeTitleBoundsProvider = { transient.largeTitleBounds },
                    onLargeTitleBoundsChanged = { transient.largeTitleBounds = it },
                    gatewayProfilesProvider = { gatewayHost.gatewayProfiles },
                    onLargeTitleHorizontalDragOffsetChanged = { transient.largeTitleDragOffsetPx = it },
                    onHorizontalCycleGateway = gatewayHost.handleHorizontalCycleGateway,
                    onHeroLongPressOpened = gatewayHost.handleHeroLongPressOpened,
                    onSelectGatewayProfile = gatewayHost.handleSelectGatewayProfile,
                    onAddGateway = onAddGateway,
                    isDemoMode = prefsSnapshot.isDemoMode,
                    onDemoConnectScan = onDirectScan,
                    onDemoOpenSetupGuide = { transient.showDemoSetupSheet = true },
                    onDemoManualPair = onManualPair,
                    onDemoExit = { transient.showExitDemoAlert = true },
                    onQuotaTap = {
                        transient.swipeCoordinator.closeAll()
                        transient.showQuotaSheet = true
                        viewModel.loadQuotas()
                    },
                    onBackgroundTasksTap = {
                        transient.openHomePanelTab(McpSkillsTab.TASKS)
                    },
                    onRefresh = { viewModel.loadConversations() },
                    hasDraftFor = { id ->
                        // Read draftSyncRevision so Compose recomposes [Draft] badges on remote sync updates.
                        if (draftSyncRevision >= 0L) viewModel.prefs.hasDraft(id) else viewModel.prefs.hasDraft(id)
                    },
                    onSelect = onSelectConversation,
                    onRename = { item ->
                        transient.swipeCoordinator.closeAll()
                        if (!item.isDraft) {
                            transient.longPressedItem = item
                        }
                    },
                    onDelete = { item ->
                        transient.swipeCoordinator.closeAll()
                        transient.deletingItem = item
                    },
                    onPin = { item ->
                        transient.swipeCoordinator.closeAll()
                        if (!item.isSideQuestion) {
                            transient.pinningItem = item
                        }
                    },
                    onArchive = { item ->
                        transient.swipeCoordinator.closeAll()
                        if (!item.isDraft && !item.isSideQuestion) {
                            transient.archivingItem = item
                        }
                    },
                    swipeCoordinator = transient.swipeCoordinator
                )
            }
        }
    }
}

@Composable
internal fun BoxScope.ConversationListBottomBarSection(
    viewModel: ConversationListViewModel,
    uiState: ConversationListUiState,
    transient: ConversationListTransientState,
    prefsSnapshot: ConversationListPrefsSnapshot,
    gatewayHost: HomeGatewayHostBindings,
    quickNewChat: HomeQuickNewChatBindings,
    listState: LazyListState,
    isInSplitLayout: Boolean,
    focusSearchSignal: Int,
    searchQuery: String,
    selectedWorkspaceFilter: WorkspaceFilter?,
    archivedCount: Int,
    selectedStatusFilter: StatusQuickFilter,
    statusFilterCounts: StatusFilterCounts,
    markablePendingUnreadCount: Int,
    linkSnapshot: com.antigravity.mobile.data.service.LinkSnapshot,
    haptic: HapticManager,
    openSettings: (Boolean, String?) -> Unit,
    requestMarkAllUnreadAsRead: () -> Unit
) {
    val homeFocusManager = LocalFocusManager.current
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

    LaunchedEffect(homeBottomCenter) {
        if (homeBottomCenter == HomeBottomCenterItem.SEARCH_BAR) {
            transient.isCompactSearchExpanded = false
        }
    }

    // Mutually-exclusive distance-faded Scroll-to-Top / Scroll-to-Bottom floating button (PromptJumpStepper language)
    if (uiState is ConversationListUiState.Success && searchQuery.isBlank() && !transient.hasBlockingHomeOverlay) {
        ListEdgeJumpFloatingButton(
            listState = listState,
            homeIconTheme = prefsSnapshot.homeIconTheme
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
                transient.isCompactSearchExpanded = true
            }
            runCatching { searchFocusRequester.requestFocus() }
        }
    }
    val searchBarInsets = if (isInSplitLayout && !transient.isSearchFieldFocused && !transient.isCompactSearchExpanded) {
        WindowInsets.navigationBars
    } else {
        WindowInsets.navigationBars.union(WindowInsets.ime)
    }
    val searchPlaceholderText = selectedWorkspaceFilter?.let {
        "在「%s」中搜索...".loc(it.displayName)
    } ?: "搜索会话或工作区...".loc

    val launchCustomPluginTarget: (HomeBottomPluginTarget, Boolean) -> Unit = { target, isRightSlot ->
        transient.dismissHomeDiscoveryTooltips()
        transient.swipeCoordinator.closeAll()
        val store = viewModel.pluginUIEntrypointStore
        val isAvail = store.isTargetAvailable(target.id)
        val liveEntrypoint = store.findGlobalEntrypoint(target.id)
            ?: if (!pluginEntrypointsHasLoaded) target.toFallbackEntrypointItem() else null
        if (isAvail && liveEntrypoint != null) {
            transient.activeGlobalPluginEntrypoint = liveEntrypoint
        } else {
            transient.unavailablePluginPrompt = target to isRightSlot
        }
    }

    HomeBottom3SlotBar(
        slots = homeBottomSlots,
        homeIconTheme = prefsSnapshot.homeIconTheme,
        isInSplitLayout = isInSplitLayout,
        searchQuery = searchQuery,
        searchFieldValue = searchFieldValue,
        searchPlaceholder = searchPlaceholderText,
        searchFocusRequester = searchFocusRequester,
        isCompactSearchExpanded = transient.isCompactSearchExpanded,
        onSearchFieldValueChange = { next ->
            val nowComposing = next.composition != null
            if (wasHomeSearchComposing && !nowComposing) {
                lastHomeSearchCompEndMs = android.os.SystemClock.uptimeMillis()
            }
            wasHomeSearchComposing = nowComposing
            searchFieldValue = next
            if (next.text != searchQuery) {
                transient.swipeCoordinator.closeAll()
                viewModel.onSearchQueryChanged(next.text)
            }
        },
        onSearchFocusChanged = { focused ->
            transient.isSearchFieldFocused = focused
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
                    transient.swipeCoordinator.closeAll()
                    viewModel.onSearchQueryChanged("")
                } else {
                    homeFocusManager.clearFocus()
                    transient.isCompactSearchExpanded = false
                }
                true
            }
        },
        onClearSearch = {
            transient.swipeCoordinator.closeAll()
            viewModel.onSearchQueryChanged("")
        },
        onExpandCompactSearch = {
            transient.dismissHomeDiscoveryTooltips()
            transient.swipeCoordinator.closeAll()
            transient.isCompactSearchExpanded = true
        },
        onDismissCompactSearch = {
            transient.swipeCoordinator.closeAll()
            if (searchQuery.isNotEmpty()) {
                viewModel.onSearchQueryChanged("")
            }
            homeFocusManager.clearFocus()
            transient.isCompactSearchExpanded = false
        },
        newChatTargetSubtitle = quickNewChat.capsuleSubtitle,
        newChatAccessibilityTargetName = quickNewChat.targetNameSummary,
        quickNewChatPickerState = transient.quickNewChatPickerState,
        buildQuickNewChatOptions = quickNewChat.buildOptions,
        onTapNewChatDefault = quickNewChat.onTapDefault,
        onSelectQuickNewChatOption = quickNewChat.onSelectOption,
        showActiveHostAsHomeTitle = prefsSnapshot.showActiveHostAsHomeTitle,
        weeklyPaceCursorEnabled = prefsSnapshot.weeklyPaceCursorEnabled,
        groupConversationsByWorkspace = prefsSnapshot.groupConversationsByWorkspace,
        conversationGroupBy = prefsSnapshot.conversationGroupBy,
        showHomeStatusFilterBar = prefsSnapshot.showHomeStatusFilterBar,
        showConversationBranchBadge = prefsSnapshot.showConversationBranchBadge,
        cardIconWorkspaceFilterEnabled = prefsSnapshot.cardIconWorkspaceFilterEnabled,
        archivedCount = archivedCount,
        onToggleShowActiveHostAsHomeTitle = {
            transient.dismissHomeDiscoveryTooltips()
            transient.swipeCoordinator.closeAll()
            haptic.light()
            viewModel.prefs.showActiveHostAsHomeTitle = !prefsSnapshot.showActiveHostAsHomeTitle
        },
        onToggleWeeklyPaceCursor = {
            transient.dismissHomeDiscoveryTooltips()
            transient.swipeCoordinator.closeAll()
            haptic.light()
            viewModel.prefs.weeklyPaceCursorEnabled = !prefsSnapshot.weeklyPaceCursorEnabled
        },
        onToggleGrouping = {
            transient.dismissHomeDiscoveryTooltips()
            transient.swipeCoordinator.closeAll()
            haptic.light()
            val nextGrouped = !prefsSnapshot.groupConversationsByWorkspace
            if (nextGrouped && selectedWorkspaceFilter != null && selectedWorkspaceFilter != WorkspaceFilter.Archived) {
                viewModel.clearWorkspaceFilter()
            }
            viewModel.prefs.groupConversationsByWorkspace = nextGrouped
        },
        onToggleStatusFilterBar = {
            transient.dismissHomeDiscoveryTooltips()
            transient.swipeCoordinator.closeAll()
            haptic.light()
            viewModel.prefs.showHomeStatusFilterBar = !prefsSnapshot.showHomeStatusFilterBar
        },
        onToggleBranchBadge = {
            transient.dismissHomeDiscoveryTooltips()
            transient.swipeCoordinator.closeAll()
            haptic.light()
            viewModel.prefs.showConversationBranchBadge = !prefsSnapshot.showConversationBranchBadge
        },
        onToggleCardIconWorkspaceFilter = {
            transient.dismissHomeDiscoveryTooltips()
            transient.swipeCoordinator.closeAll()
            haptic.light()
            viewModel.prefs.cardIconWorkspaceFilterEnabled = !prefsSnapshot.cardIconWorkspaceFilterEnabled
        },
        onOpenArchived = {
            transient.dismissHomeDiscoveryTooltips()
            transient.swipeCoordinator.closeAll()
            haptic.light()
            transient.showArchivedModal = true
        },
        globalPluginEntrypoints = globalPluginEntrypoints,
        isPluginTargetAvailable = { targetId ->
            if (!pluginEntrypointsHasLoaded) {
                targetId.isNotBlank()
            } else {
                viewModel.pluginUIEntrypointStore.isTargetAvailable(targetId)
            }
        },
        onOpenHomePanelTab = transient::openHomePanelTab,
        onLaunchCustomPlugin = launchCustomPluginTarget,
        onRebindPluginSlot = { isRightSlot ->
            transient.dismissHomeDiscoveryTooltips()
            transient.swipeCoordinator.closeAll()
            transient.rebindPluginSlotIsRight = isRightSlot
        },
        pendingActionCount = statusFilterCounts.needsAction,
        markablePendingUnreadCount = markablePendingUnreadCount,
        onOpenNotificationQuickAction = {
            transient.dismissHomeDiscoveryTooltips()
            transient.swipeCoordinator.closeAll()
            if (!prefsSnapshot.showHomeStatusFilterBar) {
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
        isDemoMode = prefsSnapshot.isDemoMode,
        isPaired = viewModel.prefs.isPaired(),
        gatewayProfiles = gatewayHost.gatewayProfiles,
        activeGatewayId = gatewayHost.activeGatewayId,
        onSelectGatewayProfile = gatewayHost.handleSelectGatewayProfile,
        onOpenHostQuickPicker = { anchor ->
            transient.dismissHomeDiscoveryTooltips()
            gatewayHost.refreshGatewaySummariesForPicker()
            transient.gatewayPickerState.openInteractive(anchor, centered = false)
        },
        onOpenSettings = {
            transient.dismissHomeDiscoveryTooltips()
            transient.swipeCoordinator.closeAll()
            openSettings(false, null)
        },
        modifier = Modifier
            .align(Alignment.BottomCenter)
            .windowInsetsPadding(searchBarInsets)
            .padding(horizontal = if (isInSplitLayout) 14.dp else 20.dp, vertical = 14.dp)
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun BoxScope.ConversationListOverlaysAndDialogs(
    viewModel: ConversationListViewModel,
    uiState: ConversationListUiState,
    transient: ConversationListTransientState,
    prefsSnapshot: ConversationListPrefsSnapshot,
    gatewayHost: HomeGatewayHostBindings,
    quickNewChat: HomeQuickNewChatBindings,
    listState: LazyListState,
    topBarHeight: Dp,
    searchQuery: String,
    selectedWorkspaceFilter: WorkspaceFilter?,
    totalVisibleCount: Int,
    selectedStatusFilter: StatusQuickFilter,
    isGroupedByWorkspace: Boolean,
    workspaceSections: List<WorkspaceSection>,
    allWorkspaceSections: List<WorkspaceSection>,
    linkSnapshot: com.antigravity.mobile.data.service.LinkSnapshot,
    screenContext: Context,
    coroutineScope: CoroutineScope,
    haptic: HapticManager,
    onSelectConversation: (cascadeId: String, title: String, isNew: Boolean, isUnread: Boolean, status: ConversationStatus, lastModifiedTime: String?) -> Unit,
    onNavigateToPair: () -> Unit,
    onAddGateway: () -> Unit,
    onDirectScan: () -> Unit,
    openSettings: (Boolean, String?) -> Unit,
    startNewConversationInSection: (WorkspaceSection) -> Unit,
    jumpToWorkspaceFolder: (WorkspaceSection) -> Unit
) {
    val colors = AntigravityTheme.colors
    val density = LocalDensity.current
    val switchBannerText by GatewaySwitcher.switchBannerText.collectAsStateWithLifecycle()
    val showFloatingQuickNewChatButton by viewModel.prefs.showFloatingQuickNewChatButtonFlow.collectAsStateWithLifecycle()
    val floatingQuickNewChatVerticalRatio by viewModel.prefs.floatingQuickNewChatVerticalRatioFlow.collectAsStateWithLifecycle()
    val floatingQuickNewChatOnLeadingEdge by viewModel.prefs.floatingQuickNewChatOnLeadingEdgeFlow.collectAsStateWithLifecycle()
    val gwVersionMismatch by com.antigravity.mobile.data.service.GatewayVersionGuard.activeMismatch.collectAsState()
    val showGwVersionMismatchAlert by com.antigravity.mobile.data.service.GatewayVersionGuard.shouldPresentAlert.collectAsState()

    val hasBlockingHomeOverlay = transient.hasBlockingHomeOverlay

    // 3. Hidden Hero Long-Press Multi-Gateway Switcher Overlay (mirrored to bottom model picker)
    GatewaySlidePickerOverlay(
        state = transient.gatewayPickerState,
        profiles = gatewayHost.gatewayProfiles,
        activeProfileId = gatewayHost.activeGatewayId,
        summaries = gatewayHost.gatewaySummaries,
        onSelectProfile = gatewayHost.handleSelectGatewayProfile,
        onAddGateway = {
            transient.resetEasterEggTapStreak()
            onAddGateway()
        },
        onRenameProfile = { profile ->
            transient.resetEasterEggTapStreak()
            transient.renamingGateway = profile
            transient.renameGatewayText = profile.resolvedDisplayName
        },
        onRemoveProfile = { profile ->
            transient.resetEasterEggTapStreak()
            transient.removingGateway = profile
        },
        onScrimDismiss = gatewayHost.handleGatewayPickerScrimDismiss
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
        visible = !transient.copyToastMessage.isNullOrBlank() && switchBannerText.isNullOrBlank(),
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
                    imageVector = if (transient.copyToastIsWarning) Icons.Default.Warning else Icons.Default.CheckCircle,
                    contentDescription = null,
                    tint = if (transient.copyToastIsWarning) colors.accentOrange else colors.accentGreen,
                    modifier = Modifier.size(14.dp)
                )
                Text(
                    text = transient.copyToastMessage.orEmpty(),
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
    LaunchedEffect(hasBlockingHomeOverlay, transient.showWorkspaceDrawer) {
        if ((hasBlockingHomeOverlay || transient.showWorkspaceDrawer) && transient.quickNewChatPickerState.isPresented) {
            transient.quickNewChatPickerState.dismiss()
        }
    }
    if (showFloatingQuickNewChatButton && !hasBlockingHomeOverlay && !transient.showWorkspaceDrawer) {
        FloatingQuickNewChatButton(
            pickerState = transient.quickNewChatPickerState,
            verticalRatio = floatingQuickNewChatVerticalRatio,
            onLeadingEdge = floatingQuickNewChatOnLeadingEdge,
            accessibilityTargetName = quickNewChat.targetNameSummary,
            bottomAvoidanceDp = 96f,
            topAvoidanceDp = topBarHeight.value + 16f,
            onPositionCommitted = { nextRatio, snapLeading ->
                viewModel.prefs.floatingQuickNewChatVerticalRatio = nextRatio
                viewModel.prefs.floatingQuickNewChatOnLeadingEdge = snapLeading
            },
            buildOptions = quickNewChat.buildOptions,
            onTap = quickNewChat.onTapDefault,
            onSelectOption = quickNewChat.onSelectOption,
            modifier = Modifier
                .fillMaxSize()
                .zIndex(510f)
        )
    }
    if (!hasBlockingHomeOverlay && !transient.showWorkspaceDrawer) {
        QuickNewChatSlidePickerOverlay(
            state = transient.quickNewChatPickerState,
            onSelect = quickNewChat.onSelectOption
        )
    }

    // 6. Left-edge swipe gesture strip to open Workspace Quick Drawer (only when Workbench grouping is active & no blocking overlay is shown)
    val drawerSections = if (allWorkspaceSections.isNotEmpty()) allWorkspaceSections else workspaceSections
    if (prefsSnapshot.groupConversationsByWorkspace &&
        !hasBlockingHomeOverlay &&
        searchQuery.isBlank() &&
        drawerSections.size > 1
    ) {
        val latestShowWorkspaceDrawer by rememberUpdatedState(transient.showWorkspaceDrawer)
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
                                transient.dismissHomeDiscoveryTooltips()
                                transient.swipeCoordinator.closeAll()
                                haptic.light()
                                transient.showWorkspaceDrawer = true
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
        isOpen = transient.showWorkspaceDrawer,
        sections = drawerSections,
        totalVisibleCount = totalVisibleCount,
        isGroupedByWorkspace = isGroupedByWorkspace,
        allCollapsed = viewModel.areAllFoldersCollapsed(drawerSections),
        onClose = { transient.showWorkspaceDrawer = false },
        onSelectAllWorkspaces = {
            transient.showWorkspaceDrawer = false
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
    if (transient.showSettingsSheet) {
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
                openHostUpdatesDirectly = transient.openSettingsHostUpdates,
                initialHostUpdatesProfileId = transient.openSettingsHostUpdatesProfileId,
                onCreateAutomationWithPrompt = {
                    transient.showSettingsSheet = false
                    transient.openSettingsHostUpdates = false
                    transient.openSettingsHostUpdatesProfileId = null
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
                    onSelectConversation(draftSession.id, "新对话".loc, true, false, ConversationStatus.IDLE, null)
                },
                onHandoffGatewayUpgradeToAgent = { promptText ->
                    transient.showSettingsSheet = false
                    transient.openSettingsHostUpdates = false
                    transient.openSettingsHostUpdatesProfileId = null
                    val draftSession = viewModel.createLocalDraftSession(
                        project = ProjectItem.PURE_CHAT,
                        draftText = promptText
                    )
                    onSelectConversation(draftSession.id, "新对话".loc, true, false, ConversationStatus.IDLE, null)
                },
                onUnpair = {
                    transient.showSettingsSheet = false
                    transient.openSettingsHostUpdates = false
                    transient.openSettingsHostUpdatesProfileId = null
                    onNavigateToPair()
                },
                onAddGateway = {
                    transient.showSettingsSheet = false
                    transient.openSettingsHostUpdates = false
                    transient.openSettingsHostUpdatesProfileId = null
                    onAddGateway()
                },
                onDismiss = {
                    transient.showSettingsSheet = false
                    transient.openSettingsHostUpdates = false
                    transient.openSettingsHostUpdatesProfileId = null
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
                    transient.showSettingsSheet = false
                    transient.openSettingsHostUpdates = false
                    transient.openSettingsHostUpdatesProfileId = null
                    transient.showArchivedModal = true
                }
            )
        }
    }

    if (transient.showDemoSetupSheet) {
        DesktopGatewaySetupBottomSheet(
            showAIPromptSection = true,
            onDismiss = { transient.showDemoSetupSheet = false },
            onReadyToScan = {
                transient.showDemoSetupSheet = false
                onDirectScan()
            }
        )
    }

    if (transient.showExitDemoAlert) {
        AlertDialog(
            onDismissRequest = { transient.showExitDemoAlert = false },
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
                        transient.showExitDemoAlert = false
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
                TextButton(onClick = { transient.showExitDemoAlert = false }) {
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
                                ?: gatewayHost.gwStore?.profileMatchingGatewayId(activeMismatch.gatewayId)?.id
                                ?: gatewayHost.gwStore?.activeProfileId
                            com.antigravity.mobile.data.service.GatewayVersionGuard.dismissAlertForNavigation()
                            if (targetProfileId != null && targetProfileId != gatewayHost.gwStore?.activeProfileId) {
                                val convs = (uiState as? ConversationListUiState.Success)?.conversations
                                GatewaySwitcher.switchTo(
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
                                textAlign = TextAlign.Center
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
                                textAlign = TextAlign.Center
                            )
                        }
                    }
                }
            }
        )
    }
}
