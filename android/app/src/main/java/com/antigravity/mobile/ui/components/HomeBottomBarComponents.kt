package com.antigravity.mobile.ui.components

import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Alarm
import androidx.compose.material.icons.filled.AutoAwesome
import androidx.compose.material.icons.filled.BarChart
import androidx.compose.material.icons.filled.Block
import androidx.compose.material.icons.filled.Bolt
import androidx.compose.material.icons.filled.Build
import androidx.compose.material.icons.filled.CalendarMonth
import androidx.compose.material.icons.filled.CheckCircleOutline
import androidx.compose.material.icons.filled.Checklist
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Description
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.Extension
import androidx.compose.material.icons.filled.GridView
import androidx.compose.material.icons.filled.Hub
import androidx.compose.material.icons.filled.Inbox
import androidx.compose.material.icons.filled.Inventory2
import androidx.compose.material.icons.filled.Language
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.Storage
import androidx.compose.material.icons.filled.Sync
import androidx.compose.material.icons.filled.Terminal
import androidx.compose.material.icons.filled.Tune
import androidx.compose.material.icons.filled.WebAsset
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.TextFieldValue
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.antigravity.mobile.data.model.GatewayProfile
import com.antigravity.mobile.data.model.PluginUIEntrypointItem
import com.antigravity.mobile.data.service.ConversationGroupBy
import com.antigravity.mobile.data.service.HomeBottomBarSlots
import com.antigravity.mobile.data.service.HomeBottomCenterItem
import com.antigravity.mobile.data.service.HomeBottomPluginTarget
import com.antigravity.mobile.data.service.HomeBottomSideItem
import com.antigravity.mobile.data.service.HomeIconTheme
import com.antigravity.mobile.data.service.LinkHealth
import com.antigravity.mobile.data.service.LinkHealthState
import com.antigravity.mobile.data.service.LinkSnapshot
import com.antigravity.mobile.data.service.toHomeBottomPluginTarget
import com.antigravity.mobile.ui.screen.HomeQuickViewMenuButton
import com.antigravity.mobile.ui.theme.AntigravityTheme
import com.antigravity.mobile.ui.theme.AppColors
import com.antigravity.mobile.ui.util.loc
import com.antigravity.mobile.ui.util.rememberHaptic
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * Resolves the Home icon color according to the user's [HomeIconTheme] preference:
 * - [HomeIconTheme.INDIGO]: system Indigo accent
 * - [HomeIconTheme.MONOCHROME]: high-contrast monochrome (pure white on dark, pure black on light)
 */
fun HomeIconTheme.resolveColor(colors: AppColors): Color = when (this) {
    HomeIconTheme.INDIGO -> colors.accentIndigo
    HomeIconTheme.MONOCHROME -> colors.textPrimary
}

/**
 * Maps canonical cross-platform SF Symbol names (10 selectable plugin icons + side-slot defaults)
 * to crisp Material Icons.
 */
fun mapPluginSymbolToImageVector(symbolName: String): ImageVector = when (symbolName.trim()) {
    "tray.full" -> Icons.Default.Inbox
    "checklist" -> Icons.Default.Checklist
    "cylinder.split.1x2" -> Icons.Default.Storage
    "macwindow" -> Icons.Default.WebAsset
    "square.grid.2x2" -> Icons.Default.GridView
    "chart.bar" -> Icons.Default.BarChart
    "globe" -> Icons.Default.Language
    "bolt" -> Icons.Default.Bolt
    "doc.text" -> Icons.Default.Description
    "calendar" -> Icons.Default.CalendarMonth
    "nosign" -> Icons.Default.Block
    "slider.horizontal.3" -> Icons.Default.Tune
    "puzzlepiece.extension" -> Icons.Default.Extension
    "sparkles" -> Icons.Default.AutoAwesome
    "archivebox" -> Icons.Default.Inventory2
    "alarm" -> Icons.Default.Alarm
    "terminal" -> Icons.Default.Terminal
    "hammer" -> Icons.Default.Build
    "bell" -> Icons.Default.Notifications
    "network" -> Icons.Default.Hub
    "square.and.pencil" -> Icons.Default.Edit
    "magnifyingglass" -> Icons.Default.Search
    else -> Icons.Default.WebAsset
}

fun HomeBottomSideItem.iconVector(): ImageVector = mapPluginSymbolToImageVector(defaultSymbolName)

@OptIn(ExperimentalFoundationApi::class)
@Composable
internal fun HomeBottom3SlotBar(
    slots: HomeBottomBarSlots,
    homeIconTheme: HomeIconTheme,
    isInSplitLayout: Boolean,
    // Search state
    searchQuery: String,
    searchFieldValue: TextFieldValue,
    searchPlaceholder: String,
    searchFocusRequester: FocusRequester,
    isCompactSearchExpanded: Boolean,
    onSearchFieldValueChange: (TextFieldValue) -> Unit,
    onSearchFocusChanged: (Boolean) -> Unit,
    onSearchEscape: () -> Boolean,
    onClearSearch: () -> Unit,
    onExpandCompactSearch: () -> Unit,
    onDismissCompactSearch: () -> Unit,
    // New Chat capsule + slide picker state
    newChatTargetSubtitle: String?,
    newChatAccessibilityTargetName: String,
    quickNewChatPickerState: QuickNewChatSlidePickerState,
    buildQuickNewChatOptions: () -> List<QuickNewChatPickerOption>,
    onTapNewChatDefault: () -> Unit,
    onSelectQuickNewChatOption: (QuickNewChatPickerOption) -> Unit,
    // Home View menu props
    showActiveHostAsHomeTitle: Boolean,
    weeklyPaceCursorEnabled: Boolean,
    groupConversationsByWorkspace: Boolean,
    conversationGroupBy: ConversationGroupBy,
    showHomeStatusFilterBar: Boolean,
    showConversationBranchBadge: Boolean,
    cardIconWorkspaceFilterEnabled: Boolean,
    archivedCount: Int,
    onToggleShowActiveHostAsHomeTitle: () -> Unit,
    onToggleWeeklyPaceCursor: () -> Unit,
    onToggleGrouping: () -> Unit,
    onToggleStatusFilterBar: () -> Unit,
    onToggleBranchBadge: () -> Unit,
    onToggleCardIconWorkspaceFilter: () -> Unit,
    onOpenArchived: () -> Unit,
    // Panels & custom plugins
    globalPluginEntrypoints: List<PluginUIEntrypointItem>,
    isPluginTargetAvailable: (String) -> Boolean,
    onOpenHomePanelTab: (McpSkillsTab) -> Unit,
    onLaunchCustomPlugin: (HomeBottomPluginTarget, Boolean) -> Unit,
    onRebindPluginSlot: (Boolean) -> Unit,
    // Notification & Host/Network shortcuts
    pendingActionCount: Int,
    markablePendingUnreadCount: Int,
    onOpenNotificationQuickAction: () -> Unit,
    onRequestMarkAllPendingRead: () -> Unit,
    linkSnapshot: LinkSnapshot?,
    isDemoMode: Boolean,
    isPaired: Boolean,
    gatewayProfiles: List<GatewayProfile>,
    activeGatewayId: String?,
    onSelectGatewayProfile: (GatewayProfile) -> Unit,
    onOpenHostQuickPicker: (Rect) -> Unit,
    onOpenSettings: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val iconColor = homeIconTheme.resolveColor(colors)
    val itemSpacing = if (isInSplitLayout) 10.dp else 12.dp
    val effectiveRight = slots.effectiveRight
    val showInPlaceCompactSearch =
        slots.center == HomeBottomCenterItem.NEW_CHAT && (isCompactSearchExpanded || searchQuery.isNotEmpty())

    LaunchedEffect(showInPlaceCompactSearch) {
        if (showInPlaceCompactSearch && isCompactSearchExpanded) {
            runCatching { searchFocusRequester.requestFocus() }
        }
    }

    Row(
        modifier = modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(itemSpacing)
    ) {
        if (showInPlaceCompactSearch) {
            HomeBottomSearchFieldCapsule(
                searchQuery = searchQuery,
                searchFieldValue = searchFieldValue,
                placeholderText = searchPlaceholder,
                focusRequester = searchFocusRequester,
                onValueChange = onSearchFieldValueChange,
                onFocusChanged = onSearchFocusChanged,
                onEscape = onSearchEscape,
                onClear = onClearSearch,
                modifier = Modifier.weight(1f)
            )
            Box(
                modifier = Modifier
                    .size(48.dp)
                    .clip(CircleShape)
                    .background(colors.surface)
                    .border(0.8.dp, colors.border, CircleShape)
                    .clickable {
                        haptic.light()
                        onDismissCompactSearch()
                    }
                    .semantics {
                        role = Role.Button
                        contentDescription = "关闭".loc
                    },
                contentAlignment = Alignment.Center
            ) {
                Icon(
                    imageVector = Icons.Default.Close,
                    contentDescription = "关闭".loc,
                    tint = iconColor,
                    modifier = Modifier.size(20.dp)
                )
            }
        } else {
            if (slots.left != HomeBottomSideItem.NONE) {
            HomeBottomSideSlotButton(
                item = slots.left,
                isRightSlot = false,
                boundPluginTarget = slots.leftPluginTarget,
                homeIconTheme = homeIconTheme,
                showActiveHostAsHomeTitle = showActiveHostAsHomeTitle,
                weeklyPaceCursorEnabled = weeklyPaceCursorEnabled,
                groupConversationsByWorkspace = groupConversationsByWorkspace,
                conversationGroupBy = conversationGroupBy,
                showHomeStatusFilterBar = showHomeStatusFilterBar,
                showConversationBranchBadge = showConversationBranchBadge,
                cardIconWorkspaceFilterEnabled = cardIconWorkspaceFilterEnabled,
                archivedCount = archivedCount,
                onToggleShowActiveHostAsHomeTitle = onToggleShowActiveHostAsHomeTitle,
                onToggleWeeklyPaceCursor = onToggleWeeklyPaceCursor,
                onToggleGrouping = onToggleGrouping,
                onToggleStatusFilterBar = onToggleStatusFilterBar,
                onToggleBranchBadge = onToggleBranchBadge,
                onToggleCardIconWorkspaceFilter = onToggleCardIconWorkspaceFilter,
                onOpenArchived = onOpenArchived,
                globalPluginEntrypoints = globalPluginEntrypoints,
                isPluginTargetAvailable = isPluginTargetAvailable,
                onOpenHomePanelTab = onOpenHomePanelTab,
                onLaunchCustomPlugin = onLaunchCustomPlugin,
                onRebindPluginSlot = onRebindPluginSlot,
                pendingActionCount = pendingActionCount,
                markablePendingUnreadCount = markablePendingUnreadCount,
                onOpenNotificationQuickAction = onOpenNotificationQuickAction,
                onRequestMarkAllPendingRead = onRequestMarkAllPendingRead,
                linkSnapshot = linkSnapshot,
                isDemoMode = isDemoMode,
                isPaired = isPaired,
                gatewayProfiles = gatewayProfiles,
                activeGatewayId = activeGatewayId,
                onSelectGatewayProfile = onSelectGatewayProfile,
                onOpenHostQuickPicker = onOpenHostQuickPicker,
                onOpenSettings = onOpenSettings,
                newChatAccessibilityTargetName = newChatAccessibilityTargetName,
                quickNewChatPickerState = quickNewChatPickerState,
                buildQuickNewChatOptions = buildQuickNewChatOptions,
                onTapNewChatDefault = onTapNewChatDefault,
                onSelectQuickNewChatOption = onSelectQuickNewChatOption,
                onExpandCompactSearch = onExpandCompactSearch
            )
        }

        if (slots.center == HomeBottomCenterItem.SEARCH_BAR) {
            HomeBottomSearchFieldCapsule(
                searchQuery = searchQuery,
                searchFieldValue = searchFieldValue,
                placeholderText = searchPlaceholder,
                focusRequester = searchFocusRequester,
                onValueChange = onSearchFieldValueChange,
                onFocusChanged = onSearchFocusChanged,
                onEscape = onSearchEscape,
                onClear = onClearSearch,
                modifier = Modifier.weight(1f)
            )
        } else {
            HomeBottomNewChatCapsule(
                targetSubtitle = newChatTargetSubtitle,
                accessibilityTargetName = newChatAccessibilityTargetName,
                homeIconTheme = homeIconTheme,
                pickerState = quickNewChatPickerState,
                buildOptions = buildQuickNewChatOptions,
                onTap = onTapNewChatDefault,
                onSelectOption = onSelectQuickNewChatOption,
                modifier = Modifier.weight(1f)
            )
        }

        if (slots.left != HomeBottomSideItem.NONE && effectiveRight != HomeBottomSideItem.NONE) {
            HomeBottomSideSlotButton(
                item = effectiveRight,
                isRightSlot = true,
                boundPluginTarget = slots.rightPluginTarget,
                homeIconTheme = homeIconTheme,
                showActiveHostAsHomeTitle = showActiveHostAsHomeTitle,
                weeklyPaceCursorEnabled = weeklyPaceCursorEnabled,
                groupConversationsByWorkspace = groupConversationsByWorkspace,
                conversationGroupBy = conversationGroupBy,
                showHomeStatusFilterBar = showHomeStatusFilterBar,
                showConversationBranchBadge = showConversationBranchBadge,
                cardIconWorkspaceFilterEnabled = cardIconWorkspaceFilterEnabled,
                archivedCount = archivedCount,
                onToggleShowActiveHostAsHomeTitle = onToggleShowActiveHostAsHomeTitle,
                onToggleWeeklyPaceCursor = onToggleWeeklyPaceCursor,
                onToggleGrouping = onToggleGrouping,
                onToggleStatusFilterBar = onToggleStatusFilterBar,
                onToggleBranchBadge = onToggleBranchBadge,
                onToggleCardIconWorkspaceFilter = onToggleCardIconWorkspaceFilter,
                onOpenArchived = onOpenArchived,
                globalPluginEntrypoints = globalPluginEntrypoints,
                isPluginTargetAvailable = isPluginTargetAvailable,
                onOpenHomePanelTab = onOpenHomePanelTab,
                onLaunchCustomPlugin = onLaunchCustomPlugin,
                onRebindPluginSlot = onRebindPluginSlot,
                pendingActionCount = pendingActionCount,
                markablePendingUnreadCount = markablePendingUnreadCount,
                onOpenNotificationQuickAction = onOpenNotificationQuickAction,
                onRequestMarkAllPendingRead = onRequestMarkAllPendingRead,
                linkSnapshot = linkSnapshot,
                isDemoMode = isDemoMode,
                isPaired = isPaired,
                gatewayProfiles = gatewayProfiles,
                activeGatewayId = activeGatewayId,
                onSelectGatewayProfile = onSelectGatewayProfile,
                onOpenHostQuickPicker = onOpenHostQuickPicker,
                onOpenSettings = onOpenSettings,
                newChatAccessibilityTargetName = newChatAccessibilityTargetName,
                quickNewChatPickerState = quickNewChatPickerState,
                buildQuickNewChatOptions = buildQuickNewChatOptions,
                onTapNewChatDefault = onTapNewChatDefault,
                onSelectQuickNewChatOption = onSelectQuickNewChatOption,
                onExpandCompactSearch = onExpandCompactSearch
            )
        }
        }
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun HomeBottomSearchFieldCapsule(
    searchQuery: String,
    searchFieldValue: TextFieldValue,
    placeholderText: String,
    focusRequester: FocusRequester,
    onValueChange: (TextFieldValue) -> Unit,
    onFocusChanged: (Boolean) -> Unit,
    onEscape: () -> Boolean,
    onClear: () -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    Box(
        modifier = modifier
            .heightIn(min = 48.dp)
            .clip(RoundedCornerShape(26.dp))
            .background(colors.surface)
            .border(0.8.dp, colors.border, RoundedCornerShape(26.dp))
            .padding(horizontal = 16.dp, vertical = 12.dp),
        contentAlignment = Alignment.CenterStart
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
                value = searchFieldValue,
                onValueChange = onValueChange,
                singleLine = true,
                textStyle = TextStyle(
                    color = colors.textPrimary,
                    fontSize = 15.sp
                ),
                cursorBrush = SolidColor(colors.accentIndigo),
                decorationBox = { innerTextField ->
                    if (searchQuery.isEmpty()) {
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
                    .focusRequester(focusRequester)
                    .onFocusChanged { onFocusChanged(it.isFocused) }
                    .onPreviewKeyEvent { keyEvent ->
                        val native = keyEvent.nativeKeyEvent
                        if (native.action == android.view.KeyEvent.ACTION_DOWN &&
                            native.keyCode == android.view.KeyEvent.KEYCODE_ESCAPE &&
                            native.repeatCount == 0 &&
                            !native.isCtrlPressed &&
                            !native.isMetaPressed &&
                            !native.isAltPressed &&
                            !native.isShiftPressed
                        ) {
                            onEscape()
                        } else {
                            false
                        }
                    }
            )
            if (searchQuery.isNotEmpty()) {
                Icon(
                    imageVector = Icons.Default.Close,
                    contentDescription = "清除".loc,
                    tint = colors.textMuted,
                    modifier = Modifier
                        .size(18.dp)
                        .clip(CircleShape)
                        .combinedClickable(onClick = onClear)
                )
            }
        }
    }
}

/**
 * Strictly single-line Home bottom New Chat capsule matching iOS `51815b0d6`:
 * prioritizes the `"新对话"` title, tail-truncates long workspace subtitles cleanly on 1 line,
 * opens Default Target on tap, and opens instant 0ms [QuickNewChatSlidePickerOverlay] on hold-and-slide.
 */
@Composable
private fun HomeBottomNewChatCapsule(
    targetSubtitle: String?,
    accessibilityTargetName: String,
    homeIconTheme: HomeIconTheme,
    pickerState: QuickNewChatSlidePickerState,
    buildOptions: () -> List<QuickNewChatPickerOption>,
    onTap: () -> Unit,
    onSelectOption: (QuickNewChatPickerOption) -> Unit,
    modifier: Modifier = Modifier
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val hapticFeedback = LocalHapticFeedback.current
    val density = LocalDensity.current
    val scope = rememberCoroutineScope()
    val iconColor = homeIconTheme.resolveColor(colors)

    val latestBuildOptions by rememberUpdatedState(buildOptions)
    val latestOnTap by rememberUpdatedState(onTap)
    val latestOnSelectOption by rememberUpdatedState(onSelectOption)

    var selfBoundsInRoot by remember { mutableStateOf(Rect.Zero) }
    var isPressing by remember { mutableStateOf(false) }

    val scale by animateFloatAsState(
        targetValue = if (isPressing) 0.97f else 1f,
        animationSpec = spring(dampingRatio = 0.78f, stiffness = Spring.StiffnessMedium),
        label = "home_bottom_new_chat_capsule_scale"
    )

    Box(
        modifier = modifier
            .height(48.dp)
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
            }
            .onGloballyPositioned { coords ->
                selfBoundsInRoot = coords.boundsInRoot()
            }
            .clip(CircleShape)
            .background(colors.surface)
            .border(0.8.dp, colors.border, CircleShape)
            .semantics {
                role = Role.Button
                contentDescription = "快捷新建会话（默认：%s）".loc(accessibilityTargetName)
            }
            .pointerInput(pickerState) {
                val touchSlop = viewConfiguration.touchSlop
                awaitEachGesture {
                    val down = awaitFirstDown(requireUnconsumed = false)
                    val downLocal = down.position
                    var mode = 0 // 0 = tap candidate, 1 = cancelled drag, 2 = slide picker active
                    var totalDx = 0f
                    var totalDy = 0f
                    isPressing = true

                    val holdJob = scope.launch {
                        delay(220L)
                        if (mode == 0) {
                            mode = 2
                            isPressing = false
                            haptic.medium()
                            val opts = latestBuildOptions()
                            if (opts.isNotEmpty()) {
                                if (selfBoundsInRoot.width > 0f) {
                                    pickerState.anchorRectInRoot = selfBoundsInRoot
                                }
                                pickerState.open(opts)
                                val anchor = pickerState.anchorRectInRoot
                                pickerState.updateDrag(
                                    Offset(anchor.left + downLocal.x, anchor.top + downLocal.y),
                                    density,
                                    hapticFeedback
                                )
                            }
                        }
                    }

                    try {
                        while (true) {
                            val event = awaitPointerEvent(PointerEventPass.Main)
                            val change = event.changes.firstOrNull { it.id == down.id } ?: break
                            if (!change.pressed) {
                                change.consume()
                                break
                            }
                            val delta = change.position - change.previousPosition
                            totalDx += delta.x
                            totalDy += delta.y
                            val dist = kotlin.math.hypot(totalDx.toDouble(), totalDy.toDouble()).toFloat()

                            when (mode) {
                                0 -> {
                                    if (dist > touchSlop * 1.5f) {
                                        holdJob.cancel()
                                        mode = 1
                                        isPressing = false
                                    }
                                }
                                2 -> {
                                    val anchor = pickerState.anchorRectInRoot
                                    val rootPt = Offset(anchor.left + change.position.x, anchor.top + change.position.y)
                                    pickerState.updateDrag(rootPt, density, hapticFeedback)
                                    change.consume()
                                }
                            }
                        }
                    } finally {
                        holdJob.cancel()
                        isPressing = false
                    }

                    when (mode) {
                        0 -> {
                            if (pickerState.isPresented) {
                                pickerState.dismiss()
                            } else {
                                haptic.light()
                                latestOnTap()
                            }
                        }
                        2 -> {
                            pickerState.endDrag(onSelect = { chosen ->
                                haptic.light()
                                latestOnSelectOption(chosen)
                            })
                        }
                    }
                }
            }
            .padding(horizontal = 14.dp),
        contentAlignment = Alignment.Center
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            Icon(
                imageVector = Icons.Default.Edit,
                contentDescription = null,
                tint = iconColor,
                modifier = Modifier.size(16.dp)
            )
            Row(
                modifier = Modifier.weight(1f, fill = false),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.5.dp)
            ) {
                Text(
                    text = "新对话".loc,
                    color = colors.textPrimary,
                    fontSize = 14.5.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    softWrap = false
                )
                val cleanSubtitle = targetSubtitle?.trim().orEmpty()
                if (cleanSubtitle.isNotEmpty()) {
                    Text(
                        text = "·",
                        color = colors.textMuted,
                        fontSize = 13.5.sp,
                        fontWeight = FontWeight.Bold,
                        maxLines = 1,
                        softWrap = false
                    )
                    Text(
                        text = cleanSubtitle,
                        color = colors.textSecondary,
                        fontSize = 13.5.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false)
                    )
                }
            }
        }
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun HomeBottomSideSlotButton(
    item: HomeBottomSideItem,
    isRightSlot: Boolean,
    boundPluginTarget: HomeBottomPluginTarget?,
    homeIconTheme: HomeIconTheme,
    showActiveHostAsHomeTitle: Boolean,
    weeklyPaceCursorEnabled: Boolean,
    groupConversationsByWorkspace: Boolean,
    conversationGroupBy: ConversationGroupBy,
    showHomeStatusFilterBar: Boolean,
    showConversationBranchBadge: Boolean,
    cardIconWorkspaceFilterEnabled: Boolean,
    archivedCount: Int,
    onToggleShowActiveHostAsHomeTitle: () -> Unit,
    onToggleWeeklyPaceCursor: () -> Unit,
    onToggleGrouping: () -> Unit,
    onToggleStatusFilterBar: () -> Unit,
    onToggleBranchBadge: () -> Unit,
    onToggleCardIconWorkspaceFilter: () -> Unit,
    onOpenArchived: () -> Unit,
    globalPluginEntrypoints: List<PluginUIEntrypointItem>,
    isPluginTargetAvailable: (String) -> Boolean,
    onOpenHomePanelTab: (McpSkillsTab) -> Unit,
    onLaunchCustomPlugin: (HomeBottomPluginTarget, Boolean) -> Unit,
    onRebindPluginSlot: (Boolean) -> Unit,
    pendingActionCount: Int,
    markablePendingUnreadCount: Int,
    onOpenNotificationQuickAction: () -> Unit,
    onRequestMarkAllPendingRead: () -> Unit,
    linkSnapshot: LinkSnapshot?,
    isDemoMode: Boolean,
    isPaired: Boolean,
    gatewayProfiles: List<GatewayProfile>,
    activeGatewayId: String?,
    onSelectGatewayProfile: (GatewayProfile) -> Unit,
    onOpenHostQuickPicker: (Rect) -> Unit,
    onOpenSettings: () -> Unit,
    newChatAccessibilityTargetName: String,
    quickNewChatPickerState: QuickNewChatSlidePickerState,
    buildQuickNewChatOptions: () -> List<QuickNewChatPickerOption>,
    onTapNewChatDefault: () -> Unit,
    onSelectQuickNewChatOption: (QuickNewChatPickerOption) -> Unit,
    onExpandCompactSearch: () -> Unit
) {
    val colors = AntigravityTheme.colors
    val haptic = rememberHaptic()
    val hapticFeedback = LocalHapticFeedback.current
    val density = LocalDensity.current
    val scope = rememberCoroutineScope()
    val iconColor = homeIconTheme.resolveColor(colors)

    when (item) {
        HomeBottomSideItem.NONE -> Unit

        HomeBottomSideItem.HOME_MENU -> {
            HomeQuickViewMenuButton(
                showActiveHostAsHomeTitle = showActiveHostAsHomeTitle,
                weeklyPaceCursorEnabled = weeklyPaceCursorEnabled,
                groupConversationsByWorkspace = groupConversationsByWorkspace,
                conversationGroupBy = conversationGroupBy,
                showHomeStatusFilterBar = showHomeStatusFilterBar,
                showConversationBranchBadge = showConversationBranchBadge,
                cardIconWorkspaceFilterEnabled = cardIconWorkspaceFilterEnabled,
                archivedCount = archivedCount,
                homeIconTheme = homeIconTheme,
                onToggleShowActiveHostAsHomeTitle = onToggleShowActiveHostAsHomeTitle,
                onToggleWeeklyPaceCursor = onToggleWeeklyPaceCursor,
                onToggleGrouping = onToggleGrouping,
                onToggleStatusFilterBar = onToggleStatusFilterBar,
                onToggleBranchBadge = onToggleBranchBadge,
                onToggleCardIconWorkspaceFilter = onToggleCardIconWorkspaceFilter,
                onOpenArchived = onOpenArchived
            )
        }

        HomeBottomSideItem.COMPACT_SEARCH -> {
            HomeBottomCircleButtonFrame(
                icon = Icons.Default.Search,
                contentDescription = "搜索".loc,
                tint = iconColor,
                onClick = {
                    haptic.light()
                    onExpandCompactSearch()
                }
            )
        }

        HomeBottomSideItem.COMPACT_NEW_CHAT -> {
            val latestBuildOptions by rememberUpdatedState(buildQuickNewChatOptions)
            val latestOnTap by rememberUpdatedState(onTapNewChatDefault)
            val latestOnSelectOption by rememberUpdatedState(onSelectQuickNewChatOption)
            var selfBounds by remember { mutableStateOf(Rect.Zero) }
            var isPressing by remember { mutableStateOf(false) }
            val scale by animateFloatAsState(
                targetValue = if (isPressing) 0.92f else 1f,
                animationSpec = spring(dampingRatio = 0.78f, stiffness = Spring.StiffnessMedium),
                label = "compact_new_chat_scale"
            )
            Box(
                modifier = Modifier
                    .size(48.dp)
                    .graphicsLayer {
                        scaleX = scale
                        scaleY = scale
                    }
                    .onGloballyPositioned { selfBounds = it.boundsInRoot() }
                    .clip(CircleShape)
                    .background(colors.surface)
                    .border(0.8.dp, colors.border, CircleShape)
                    .semantics {
                        role = Role.Button
                        contentDescription = "快捷新建会话（默认：%s）".loc(newChatAccessibilityTargetName)
                    }
                    .pointerInput(quickNewChatPickerState) {
                        val touchSlop = viewConfiguration.touchSlop
                        awaitEachGesture {
                            val down = awaitFirstDown(requireUnconsumed = false)
                            val downLocal = down.position
                            var mode = 0
                            var totalDx = 0f
                            var totalDy = 0f
                            isPressing = true

                            val holdJob = scope.launch {
                                delay(220L)
                                if (mode == 0) {
                                    mode = 2
                                    isPressing = false
                                    haptic.medium()
                                    val opts = latestBuildOptions()
                                    if (opts.isNotEmpty()) {
                                        if (selfBounds.width > 0f) {
                                            quickNewChatPickerState.anchorRectInRoot = selfBounds
                                        }
                                        quickNewChatPickerState.open(opts)
                                        val anchor = quickNewChatPickerState.anchorRectInRoot
                                        quickNewChatPickerState.updateDrag(
                                            Offset(anchor.left + downLocal.x, anchor.top + downLocal.y),
                                            density,
                                            hapticFeedback
                                        )
                                    }
                                }
                            }

                            try {
                                while (true) {
                                    val event = awaitPointerEvent(PointerEventPass.Main)
                                    val change = event.changes.firstOrNull { it.id == down.id } ?: break
                                    if (!change.pressed) {
                                        change.consume()
                                        break
                                    }
                                    val delta = change.position - change.previousPosition
                                    totalDx += delta.x
                                    totalDy += delta.y
                                    val dist = kotlin.math.hypot(totalDx.toDouble(), totalDy.toDouble()).toFloat()
                                    if (mode == 0 && dist > touchSlop * 1.5f) {
                                        holdJob.cancel()
                                        mode = 1
                                        isPressing = false
                                    } else if (mode == 2) {
                                        val anchor = quickNewChatPickerState.anchorRectInRoot
                                        val rootPt = Offset(anchor.left + change.position.x, anchor.top + change.position.y)
                                        quickNewChatPickerState.updateDrag(rootPt, density, hapticFeedback)
                                        change.consume()
                                    }
                                }
                            } finally {
                                holdJob.cancel()
                                isPressing = false
                            }

                            when (mode) {
                                0 -> {
                                    if (quickNewChatPickerState.isPresented) {
                                        quickNewChatPickerState.dismiss()
                                    } else {
                                        haptic.light()
                                        latestOnTap()
                                    }
                                }
                                2 -> {
                                    quickNewChatPickerState.endDrag(onSelect = { chosen ->
                                        haptic.light()
                                        latestOnSelectOption(chosen)
                                    })
                                }
                            }
                        }
                    },
                contentAlignment = Alignment.Center
            ) {
                Icon(
                    imageVector = Icons.Default.Edit,
                    contentDescription = null,
                    tint = iconColor,
                    modifier = Modifier.size(19.dp)
                )
            }
        }

        HomeBottomSideItem.PLUGINS -> {
            var menuExpanded by remember { mutableStateOf(false) }
            Box {
                HomeBottomCircleButtonFrame(
                    icon = Icons.Default.Extension,
                    contentDescription = "插件".loc,
                    tint = iconColor,
                    onClick = {
                        haptic.light()
                        onOpenHomePanelTab(McpSkillsTab.PLUGINS)
                    },
                    onLongClick = {
                        haptic.medium()
                        menuExpanded = true
                    }
                )
                DropdownMenu(
                    expanded = menuExpanded,
                    onDismissRequest = { menuExpanded = false },
                    containerColor = colors.surface,
                    shape = RoundedCornerShape(12.dp)
                ) {
                    DropdownMenuItem(
                        text = { Text("全部插件".loc, color = colors.textPrimary, fontSize = 14.sp) },
                        leadingIcon = {
                            Icon(Icons.Default.Extension, contentDescription = null, tint = colors.textSecondary, modifier = Modifier.size(17.dp))
                        },
                        onClick = {
                            menuExpanded = false
                            onOpenHomePanelTab(McpSkillsTab.PLUGINS)
                        }
                    )
                    if (globalPluginEntrypoints.isNotEmpty()) {
                        HorizontalDivider(thickness = 0.5.dp, color = colors.border, modifier = Modifier.padding(vertical = 2.dp))
                        globalPluginEntrypoints.forEach { ep ->
                            val target = ep.toHomeBottomPluginTarget()
                            if (target != null) {
                                DropdownMenuItem(
                                    text = {
                                        Text(
                                            text = target.title,
                                            color = colors.textPrimary,
                                            fontSize = 14.sp,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                    },
                                    leadingIcon = {
                                        Icon(
                                            imageVector = mapPluginSymbolToImageVector(target.symbolName),
                                            contentDescription = null,
                                            tint = colors.accentIndigo,
                                            modifier = Modifier.size(17.dp)
                                        )
                                    },
                                    onClick = {
                                        menuExpanded = false
                                        onLaunchCustomPlugin(target, isRightSlot)
                                    }
                                )
                            }
                        }
                    }
                }
            }
        }

        HomeBottomSideItem.SKILLS -> {
            var menuExpanded by remember { mutableStateOf(false) }
            Box {
                HomeBottomCircleButtonFrame(
                    icon = Icons.Default.AutoAwesome,
                    contentDescription = "技能".loc,
                    tint = iconColor,
                    onClick = {
                        haptic.light()
                        onOpenHomePanelTab(McpSkillsTab.SKILLS)
                    },
                    onLongClick = {
                        haptic.medium()
                        menuExpanded = true
                    }
                )
                DropdownMenu(
                    expanded = menuExpanded,
                    onDismissRequest = { menuExpanded = false },
                    containerColor = colors.surface,
                    shape = RoundedCornerShape(12.dp)
                ) {
                    DropdownMenuItem(
                        text = { Text("技能".loc, color = colors.textPrimary, fontSize = 14.sp) },
                        leadingIcon = { Icon(Icons.Default.AutoAwesome, null, tint = colors.textSecondary, modifier = Modifier.size(17.dp)) },
                        onClick = {
                            menuExpanded = false
                            onOpenHomePanelTab(McpSkillsTab.SKILLS)
                        }
                    )
                    HorizontalDivider(thickness = 0.5.dp, color = colors.border, modifier = Modifier.padding(vertical = 2.dp))
                    listOf(
                        Triple(McpSkillsTab.MCP, "MCP", Icons.Default.Build),
                        Triple(McpSkillsTab.PLUGINS, "插件".loc, Icons.Default.Extension),
                        Triple(McpSkillsTab.AUTOMATIONS, "定时".loc, Icons.Default.Alarm),
                        Triple(McpSkillsTab.TASKS, "任务".loc, Icons.Default.Terminal)
                    ).forEach { (tab, title, icon) ->
                        DropdownMenuItem(
                            text = { Text(title, color = colors.textPrimary, fontSize = 14.sp) },
                            leadingIcon = { Icon(icon, null, tint = colors.textSecondary, modifier = Modifier.size(17.dp)) },
                            onClick = {
                                menuExpanded = false
                                onOpenHomePanelTab(tab)
                            }
                        )
                    }
                }
            }
        }

        HomeBottomSideItem.AUTOMATIONS -> {
            HomeBottomCircleButtonFrame(
                icon = Icons.Default.Alarm,
                contentDescription = "定时".loc,
                tint = iconColor,
                onClick = {
                    haptic.light()
                    onOpenHomePanelTab(McpSkillsTab.AUTOMATIONS)
                }
            )
        }

        HomeBottomSideItem.TASKS -> {
            HomeBottomCircleButtonFrame(
                icon = Icons.Default.Terminal,
                contentDescription = "任务".loc,
                tint = iconColor,
                onClick = {
                    haptic.light()
                    onOpenHomePanelTab(McpSkillsTab.TASKS)
                }
            )
        }

        HomeBottomSideItem.MCP -> {
            HomeBottomCircleButtonFrame(
                icon = Icons.Default.Build,
                contentDescription = "MCP",
                tint = iconColor,
                onClick = {
                    haptic.light()
                    onOpenHomePanelTab(McpSkillsTab.MCP)
                }
            )
        }

        HomeBottomSideItem.ARCHIVED -> {
            var menuExpanded by remember { mutableStateOf(false) }
            val archivedLabel = if (archivedCount > 0) "已归档会话 (%d)".loc(archivedCount) else "查看已归档会话".loc
            Box {
                HomeBottomCircleButtonFrame(
                    icon = Icons.Default.Inventory2,
                    contentDescription = "已归档".loc,
                    tint = iconColor,
                    onClick = {
                        haptic.light()
                        onOpenArchived()
                    },
                    onLongClick = {
                        haptic.medium()
                        menuExpanded = true
                    }
                )
                DropdownMenu(
                    expanded = menuExpanded,
                    onDismissRequest = { menuExpanded = false },
                    containerColor = colors.surface,
                    shape = RoundedCornerShape(12.dp)
                ) {
                    DropdownMenuItem(
                        text = { Text(archivedLabel, color = colors.textPrimary, fontSize = 14.sp) },
                        leadingIcon = { Icon(Icons.Default.Inventory2, null, tint = colors.textSecondary, modifier = Modifier.size(17.dp)) },
                        onClick = {
                            menuExpanded = false
                            onOpenArchived()
                        }
                    )
                }
            }
        }

        HomeBottomSideItem.CUSTOM_PLUGIN -> {
            var menuExpanded by remember { mutableStateOf(false) }
            val isAvailable = boundPluginTarget != null && isPluginTargetAvailable(boundPluginTarget.id)
            val showAmberDot = boundPluginTarget == null || !isAvailable
            val glyph = mapPluginSymbolToImageVector(boundPluginTarget?.symbolName ?: "macwindow")
            Box {
                HomeBottomCircleButtonFrame(
                    icon = glyph,
                    contentDescription = boundPluginTarget?.title ?: "自定义插件入口".loc,
                    tint = if (showAmberDot) iconColor.copy(alpha = 0.45f) else iconColor,
                    badgeDotColor = if (showAmberDot) colors.accentOrange else null,
                    onClick = {
                        haptic.light()
                        if (boundPluginTarget != null) {
                            onLaunchCustomPlugin(boundPluginTarget, isRightSlot)
                        } else {
                            onRebindPluginSlot(isRightSlot)
                        }
                    },
                    onLongClick = {
                        haptic.medium()
                        menuExpanded = true
                    }
                )
                DropdownMenu(
                    expanded = menuExpanded,
                    onDismissRequest = { menuExpanded = false },
                    containerColor = colors.surface,
                    shape = RoundedCornerShape(12.dp)
                ) {
                    if (boundPluginTarget != null && isAvailable) {
                        DropdownMenuItem(
                            text = {
                                Text(
                                    text = "打开 %s".loc(boundPluginTarget.title),
                                    color = colors.textPrimary,
                                    fontSize = 14.sp,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            },
                            leadingIcon = { Icon(glyph, null, tint = colors.accentIndigo, modifier = Modifier.size(17.dp)) },
                            onClick = {
                                menuExpanded = false
                                onLaunchCustomPlugin(boundPluginTarget, isRightSlot)
                            }
                        )
                        HorizontalDivider(thickness = 0.5.dp, color = colors.border, modifier = Modifier.padding(vertical = 2.dp))
                    }
                    DropdownMenuItem(
                        text = { Text("更换此槽位插件…".loc, color = colors.textPrimary, fontSize = 14.sp) },
                        leadingIcon = { Icon(Icons.Default.Sync, null, tint = colors.textSecondary, modifier = Modifier.size(17.dp)) },
                        onClick = {
                            menuExpanded = false
                            onRebindPluginSlot(isRightSlot)
                        }
                    )
                    DropdownMenuItem(
                        text = { Text("前往插件管理".loc, color = colors.textPrimary, fontSize = 14.sp) },
                        leadingIcon = { Icon(Icons.Default.Extension, null, tint = colors.textSecondary, modifier = Modifier.size(17.dp)) },
                        onClick = {
                            menuExpanded = false
                            onOpenHomePanelTab(McpSkillsTab.PLUGINS)
                        }
                    )
                }
            }
        }

        HomeBottomSideItem.NOTIFICATION_CENTER -> {
            var menuExpanded by remember { mutableStateOf(false) }
            Box {
                HomeBottomCircleButtonFrame(
                    icon = Icons.Default.Notifications,
                    contentDescription = "通知中心".loc,
                    tint = iconColor,
                    badgeDotColor = if (pendingActionCount > 0) colors.accentRed else null,
                    onClick = {
                        haptic.light()
                        onOpenNotificationQuickAction()
                    },
                    onLongClick = {
                        haptic.medium()
                        menuExpanded = true
                    }
                )
                DropdownMenu(
                    expanded = menuExpanded,
                    onDismissRequest = { menuExpanded = false },
                    containerColor = colors.surface,
                    shape = RoundedCornerShape(12.dp)
                ) {
                    DropdownMenuItem(
                        text = { Text("待处理".loc, color = colors.textPrimary, fontSize = 14.sp) },
                        leadingIcon = { Icon(Icons.Default.Notifications, null, tint = colors.accentIndigo, modifier = Modifier.size(17.dp)) },
                        onClick = {
                            menuExpanded = false
                            onOpenNotificationQuickAction()
                        }
                    )
                    if (markablePendingUnreadCount > 0) {
                        DropdownMenuItem(
                            text = { Text("全部标为已读 (%d)".loc(markablePendingUnreadCount), color = colors.textPrimary, fontSize = 14.sp) },
                            leadingIcon = { Icon(Icons.Default.CheckCircleOutline, null, tint = colors.accentIndigo, modifier = Modifier.size(17.dp)) },
                            onClick = {
                                menuExpanded = false
                                onRequestMarkAllPendingRead()
                            }
                        )
                    }
                    HorizontalDivider(thickness = 0.5.dp, color = colors.border, modifier = Modifier.padding(vertical = 2.dp))
                    DropdownMenuItem(
                        text = { Text("提醒内容".loc, color = colors.textPrimary, fontSize = 14.sp) },
                        leadingIcon = { Icon(Icons.Default.Settings, null, tint = colors.textSecondary, modifier = Modifier.size(17.dp)) },
                        onClick = {
                            menuExpanded = false
                            onOpenSettings()
                        }
                    )
                }
            }
        }

        HomeBottomSideItem.HOST_NETWORK -> {
            var menuExpanded by remember { mutableStateOf(false) }
            var bounds by remember { mutableStateOf(Rect.Zero) }
            val dotColor = if (isDemoMode || !isPaired) {
                null
            } else {
                val health = linkSnapshot?.let { LinkHealth.evaluate(it, System.currentTimeMillis()) }
                when (health) {
                    LinkHealthState.CONNECTED -> colors.accentGreen
                    LinkHealthState.ATTENTION -> colors.accentOrange
                    LinkHealthState.DISCONNECTED -> colors.accentRed
                    LinkHealthState.UNKNOWN, null -> null
                }
            }
            Box(modifier = Modifier.onGloballyPositioned { bounds = it.boundsInRoot() }) {
                HomeBottomCircleButtonFrame(
                    icon = Icons.Default.Hub,
                    contentDescription = "主机与网络".loc,
                    tint = iconColor,
                    badgeDotColor = dotColor,
                    onClick = {
                        haptic.light()
                        if (gatewayProfiles.size > 1 && isPaired && !isDemoMode) {
                            onOpenHostQuickPicker(bounds)
                        } else {
                            onOpenSettings()
                        }
                    },
                    onLongClick = {
                        haptic.medium()
                        menuExpanded = true
                    }
                )
                DropdownMenu(
                    expanded = menuExpanded,
                    onDismissRequest = { menuExpanded = false },
                    containerColor = colors.surface,
                    shape = RoundedCornerShape(12.dp)
                ) {
                    if (gatewayProfiles.size > 1 && isPaired && !isDemoMode) {
                        gatewayProfiles.forEach { profile ->
                            val isActive = profile.id == activeGatewayId
                            DropdownMenuItem(
                                text = {
                                    Text(
                                        text = profile.resolvedDisplayName,
                                        color = if (isActive) colors.accentIndigo else colors.textPrimary,
                                        fontWeight = if (isActive) FontWeight.SemiBold else FontWeight.Normal,
                                        fontSize = 14.sp,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                },
                                leadingIcon = {
                                    Icon(
                                        imageVector = Icons.Default.Hub,
                                        contentDescription = null,
                                        tint = if (isActive) colors.accentIndigo else colors.textSecondary,
                                        modifier = Modifier.size(17.dp)
                                    )
                                },
                                onClick = {
                                    menuExpanded = false
                                    if (!isActive) onSelectGatewayProfile(profile)
                                }
                            )
                        }
                        HorizontalDivider(thickness = 0.5.dp, color = colors.border, modifier = Modifier.padding(vertical = 2.dp))
                    }
                    DropdownMenuItem(
                        text = { Text("已配对主机".loc, color = colors.textPrimary, fontSize = 14.sp) },
                        leadingIcon = { Icon(Icons.Default.Settings, null, tint = colors.textSecondary, modifier = Modifier.size(17.dp)) },
                        onClick = {
                            menuExpanded = false
                            onOpenSettings()
                        }
                    )
                }
            }
        }
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun HomeBottomCircleButtonFrame(
    icon: ImageVector,
    contentDescription: String,
    tint: Color,
    badgeDotColor: Color? = null,
    onClick: () -> Unit,
    onLongClick: (() -> Unit)? = null
) {
    val colors = AntigravityTheme.colors
    Box(
        modifier = Modifier
            .size(48.dp)
            .clip(CircleShape)
            .background(colors.surface)
            .border(0.8.dp, colors.border, CircleShape)
            .then(
                if (onLongClick != null) {
                    Modifier.combinedClickable(
                        role = Role.Button,
                        onClick = onClick,
                        onLongClick = onLongClick
                    )
                } else {
                    Modifier.clickable(role = Role.Button, onClick = onClick)
                }
            ),
        contentAlignment = Alignment.Center
    ) {
        Icon(
            imageVector = icon,
            contentDescription = contentDescription,
            tint = tint,
            modifier = Modifier.size(20.dp)
        )
        if (badgeDotColor != null) {
            Box(
                modifier = Modifier
                    .align(Alignment.TopEnd)
                    .padding(top = 9.dp, end = 9.dp)
                    .size(8.dp)
                    .clip(CircleShape)
                    .background(badgeDotColor)
                    .border(1.2.dp, colors.background, CircleShape)
            )
        }
    }
}
